package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omamx/care-service/internal/domain"
	careReturns "github.com/omamx/care-service/internal/returns"
	"github.com/omamx/care-service/internal/shipping"
	"github.com/omamx/care-service/migrations"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func returnTestPool(t *testing.T) (context.Context, *pgxpool.Pool) {
	return returnTestPoolWithTimeout(t, 45*time.Second)
}

func returnTestPoolWithTimeout(t *testing.T, timeout time.Duration) (context.Context, *pgxpool.Pool) {
	t.Helper()
	dsn := os.Getenv("CARE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set CARE_TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	t.Cleanup(cancel)
	admin, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(admin.Close)
	schema := "care_return_it_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err = admin.Exec(ctx, "CREATE SCHEMA "+schema)
	require.NoError(t, err)
	t.Cleanup(func() {
		cleanup, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		_, err := admin.Exec(cleanup, "DROP SCHEMA "+schema+" CASCADE")
		if err != nil {
			t.Errorf("drop test schema: %v", err)
		}
	})
	cfg, err := pgxpool.ParseConfig(dsn)
	require.NoError(t, err)
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	_, err = migrations.Apply(ctx, pool)
	require.NoError(t, err)
	return ctx, pool
}

type returnOrderFixture struct{ value careReturns.OrderContext }

func (f returnOrderFixture) GetReturnContext(context.Context, string) (careReturns.OrderContext, error) {
	return f.value, nil
}

func returnFixture() (returnOrderFixture, careReturns.CreateInput) {
	actor := uuid.New()
	now := time.Now().UTC().Add(-time.Second)
	address := careReturns.Address{Name: "Test", Phone: "0900000000", Street: "1 Test", Ward: "Test ward", Province: "Test province"}
	order := careReturns.OrderContext{
		OrderID: uuid.NewString(), OrderNumber: "ORD-TEST", CustomerID: actor, Channel: "D2C_WEB", Status: "DELIVERED",
		ContractVersion: "care-return-context.v1", CapturedAt: now, ReturnEligibleAt: now.Add(-time.Hour), EligibilityExpiresAt: now.Add(time.Hour),
		PickupAddress: address, Destination: address, Parcel: careReturns.Parcel{WeightGrams: 500, LengthCM: 20, WidthCM: 15, HeightCM: 10},
		Lines: []careReturns.OrderLine{{OrderLineID: uuid.NewString(), ProductID: "product", SKU: "SKU", ProductName: "Test product", PurchasedQuantity: 1, RefundableUnitCeilingMinor: 50000, Currency: "VND"}},
	}
	return returnOrderFixture{order}, careReturns.CreateInput{ActorID: actor, OrderID: order.OrderID, Resolution: "RETURN_AND_REFUND", ReasonCode: "DAMAGED", Lines: []careReturns.RequestedLine{{OrderLineID: order.Lines[0].OrderLineID, Quantity: 1}}, IdempotencyKey: uuid.NewString()}
}

func seedReturnEvidence(t *testing.T, ctx context.Context, pool *pgxpool.Pool, owner uuid.UUID) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := pool.Exec(ctx, `INSERT INTO media_files(id,owner_id,purpose,bucket,object_key,original_filename,declared_mime_type,declared_size_bytes,status,scan_status,expires_at) VALUES($1,$2,'RETURN_EVIDENCE','care-private',$3,'proof.png','image/png',10,'READY','CLEAN',now()+interval '1 day')`, id, owner, "proof/"+id.String())
	require.NoError(t, err)
	return id
}

func TestReturnEvidenceAndReplayAreAtomic(t *testing.T) {
	ctx, pool := returnTestPool(t)
	order, input := returnFixture()
	file := seedReturnEvidence(t, ctx, pool, input.ActorID)
	other := seedReturnEvidence(t, ctx, pool, uuid.New())
	input.EvidenceFileIDs = []uuid.UUID{file, other}
	repo := NewReturnRepository(pool)
	service := careReturns.NewService(repo, order, nil)
	_, _, err := service.Create(ctx, input)
	require.ErrorIs(t, err, domain.ErrMediaNotReady)
	for _, table := range []string{"return_cases", "return_case_lines", "return_evidence", "media_references", "idempotency_records", "audit_logs"} {
		assertRowCount(t, ctx, pool, table, 0)
	}
	var status string
	require.NoError(t, pool.QueryRow(ctx, "SELECT status FROM media_files WHERE id=$1", file).Scan(&status))
	require.Equal(t, "READY", status)
	input.EvidenceFileIDs = []uuid.UUID{file}
	created, applied, err := service.Create(ctx, input)
	require.NoError(t, err)
	require.True(t, applied)
	input.RequestID = "retry-request"
	replayed, applied, err := service.Create(ctx, input)
	require.NoError(t, err)
	require.False(t, applied)
	require.Equal(t, created.ID, replayed.ID)
	require.Equal(t, []uuid.UUID{file}, replayed.EvidenceFileIDs)
	for _, table := range []string{"return_cases", "return_case_lines", "return_evidence", "media_references", "idempotency_records", "audit_logs"} {
		assertRowCount(t, ctx, pool, table, 1)
	}
	_, err = repo.GetOwned(ctx, uuid.New(), created.ID)
	require.ErrorIs(t, err, domain.ErrNotFound)
	input.CustomerNote = "changed request"
	_, _, err = service.Create(ctx, input)
	require.ErrorIs(t, err, domain.ErrIdempotencyConflict)
}

func TestReturnConcurrentQuantityRequestsCannotOverbook(t *testing.T) {
	ctx, pool := returnTestPool(t)
	order, input := returnFixture()
	service := careReturns.NewService(NewReturnRepository(pool), order, nil)
	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			request := input
			request.IdempotencyKey = uuid.NewString()
			<-start
			_, _, err := service.Create(ctx, request)
			results <- err
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	successes := 0
	for err := range results {
		if err == nil {
			successes++
		} else {
			require.ErrorIs(t, err, domain.ErrConflict)
		}
	}
	require.Equal(t, 1, successes)
	assertRowCount(t, ctx, pool, "return_cases", 1)
	assertRowCount(t, ctx, pool, "idempotency_records", 1)
}

func TestReturnConcurrentCreateWithSameKeyReplays(t *testing.T) {
	ctx, pool := returnTestPool(t)
	order, input := returnFixture()
	service := careReturns.NewService(NewReturnRepository(pool), order, nil)
	type result struct {
		value   careReturns.Case
		applied bool
		err     error
	}
	results := make(chan result, 2)
	start := make(chan struct{})
	for range 2 {
		go func() {
			<-start
			value, applied, err := service.Create(ctx, input)
			results <- result{value, applied, err}
		}()
	}
	close(start)
	first, second := <-results, <-results
	require.NoError(t, first.err)
	require.NoError(t, second.err)
	require.Equal(t, first.value.ID, second.value.ID)
	require.NotEqual(t, first.applied, second.applied)
	assertRowCount(t, ctx, pool, "return_cases", 1)
	assertRowCount(t, ctx, pool, "audit_logs", 1)
	assertRowCount(t, ctx, pool, "idempotency_records", 1)
}

func approveReturn(t *testing.T, ctx context.Context, service *careReturns.Service, input careReturns.CreateInput, physical bool) (careReturns.Case, careReturns.ActionInput) {
	t.Helper()
	created, _, err := service.Create(ctx, input)
	require.NoError(t, err)
	staff := uuid.New()
	reviewed, _, err := service.Action(ctx, careReturns.ActionInput{ActorID: staff, CaseID: created.ID, ExpectedVersion: 1, Action: "START_REVIEW", Note: "Review evidence", IdempotencyKey: uuid.NewString()})
	require.NoError(t, err)
	return reviewed, careReturns.ActionInput{ActorID: staff, CaseID: created.ID, ExpectedVersion: reviewed.Version, Action: "DECIDE", ReasonCode: "DAMAGED", Note: "Verified evidence", ReturnRequired: physical, IdempotencyKey: uuid.NewString(), Lines: []careReturns.DecisionLineInput{{ReturnCaseLineID: reviewed.Lines[0].ID, ApprovedQuantity: 1, ApprovedAmountMinor: 45000}}}
}

func TestReturnDecisionRetryRecoversShippingWithoutDuplicateDecision(t *testing.T) {
	ctx, pool := returnTestPool(t)
	order, input := returnFixture()
	repo := NewReturnRepository(pool)
	calls := 0
	key := ""
	var callMu sync.Mutex
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callMu.Lock()
		defer callMu.Unlock()
		calls++
		if calls == 1 {
			key = r.Header.Get("Idempotency-Key")
		} else {
			assert.Equal(t, key, r.Header.Get("Idempotency-Key"))
		}
		var payload map[string]any
		if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&payload)) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		// The immutable decision must already be committed before Shipping is called.
		var decisions int
		assert.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM return_decisions").Scan(&decisions))
		assert.Equal(t, 1, decisions)
		if calls == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"return_shipment_id": "reverse-1", "return_case_id": payload["return_case_id"], "order_id": payload["order_id"], "package_id": payload["package_id"], "status": "CREATED", "cod_amount_vnd": 0, "fee_payer": "SHOP"})
	}))
	defer server.Close()
	client, err := shipping.NewClient(server.URL, "test-secret", server.Client())
	require.NoError(t, err)
	service := careReturns.NewService(repo, order, client)
	reviewed, action := approveReturn(t, ctx, service, input, true)
	_, _, err = service.Action(ctx, action)
	require.ErrorIs(t, err, domain.ErrDependencyUnavailable)
	persisted, err := repo.Get(ctx, reviewed.ID)
	require.NoError(t, err)
	require.Equal(t, domain.ReturnCaseApproved, persisted.Status)
	require.Empty(t, persisted.ReverseShipmentID)
	result, applied, err := service.Action(ctx, action)
	require.NoError(t, err)
	require.False(t, applied)
	require.Equal(t, domain.ReturnCaseInFulfillment, result.Status)
	require.Equal(t, "reverse-1", result.ReverseShipmentID)
	_, _, err = service.Action(ctx, action)
	require.NoError(t, err)
	callMu.Lock()
	observedCalls := calls
	callMu.Unlock()
	require.Equal(t, 2, observedCalls)
	assertRowCount(t, ctx, pool, "return_decisions", 1)
	assertRowCount(t, ctx, pool, "return_decision_lines", 1)
	assertRowCount(t, ctx, pool, "returned_goods_tracking", 1)
	assertRowCount(t, ctx, pool, "return_status_history", 4)
	assertRowCount(t, ctx, pool, "refund_obligations", 0)
	_, err = repo.AttachReverseShipment(ctx, result.ID, result.Decision.ID, "reverse-1", time.Now())
	require.NoError(t, err)
	_, err = repo.AttachReverseShipment(ctx, result.ID, result.Decision.ID, "different-shipment", time.Now())
	require.ErrorIs(t, err, domain.ErrConflict)
	assertRowCount(t, ctx, pool, "return_status_history", 4)
}

func TestReturnWithoutPhysicalGoodsCannotAttachShipment(t *testing.T) {
	ctx, pool := returnTestPool(t)
	order, input := returnFixture()
	repo := NewReturnRepository(pool)
	service := careReturns.NewService(repo, order, nil)
	_, action := approveReturn(t, ctx, service, input, false)
	result, _, err := service.Action(ctx, action)
	require.NoError(t, err)
	for _, shipment := range []string{"reverse-not-required", "", strings.Repeat("s", 101)} {
		_, err = repo.AttachReverseShipment(ctx, result.ID, result.Decision.ID, shipment, time.Now())
		require.Error(t, err, fmt.Sprintf("shipment %q must not attach", shipment))
	}
	persisted, err := repo.Get(ctx, result.ID)
	require.NoError(t, err)
	require.Equal(t, domain.ReturnCaseApproved, persisted.Status)
	require.Empty(t, persisted.ReverseShipmentID)
	assertRowCount(t, ctx, pool, "return_pickup_jobs", 0)
}

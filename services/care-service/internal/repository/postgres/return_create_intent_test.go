package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	careReturns "github.com/omamx/care-service/internal/returns"
	"github.com/stretchr/testify/require"
)

type faultCreateRepository struct {
	*ReturnRepository
	fault string
}

func (r *faultCreateRepository) Create(ctx context.Context, record careReturns.CreateRecord) (careReturns.Case, bool, error) {
	fault := r.fault
	r.fault = ""
	if fault == "before" {
		return careReturns.Case{}, false, errors.New("injected Care transaction failure")
	}
	value, created, err := r.ReturnRepository.Create(ctx, record)
	if err == nil && fault == "after" {
		return careReturns.Case{}, false, errors.New("injected lost Care commit response")
	}
	return value, created, err
}

func TestReturnCreateIntentRecoversUncertainWrites(t *testing.T) {
	for _, fault := range []string{"order-response", "before", "after", "sql"} {
		t.Run(fault, func(t *testing.T) {
			ctx, pool := returnTestPool(t)
			fixture, input := returnFixture()
			input.EvidenceFileIDs = []uuid.UUID{seedReturnEvidence(t, ctx, pool, input.ActorID)}
			var caseID, key, hash string
			var calls int
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				require.Equal(t, "POST", r.Method)
				require.Equal(t, strings.Repeat("w", 32), r.Header.Get("X-Internal-Token"))
				var body map[string]string
				require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
				calls++
				if caseID == "" {
					caseID = body["case_id"]
					key = r.Header.Get("Idempotency-Key")
					hash = body["request_hash"]
				}
				require.Equal(t, caseID, body["case_id"])
				require.Equal(t, key, r.Header.Get("Idempotency-Key"))
				require.Equal(t, hash, body["request_hash"])
				require.NotEqual(t, input.IdempotencyKey, key)
				if calls == 1 && fault == "order-response" {
					w.WriteHeader(503)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"contract_version": "care-return-admission.v1", "case_id": caseID, "order_id": input.OrderID, "created_at": time.Now().UTC()}})
			}))
			defer server.Close()
			client, err := careReturns.NewHTTPOrderAdmissionClient(server.URL, strings.Repeat("w", 32), nil)
			require.NoError(t, err)
			repo := &faultCreateRepository{ReturnRepository: NewReturnRepository(pool), fault: fault}
			service := careReturns.NewService(repo, fixture, nil).WithAdmission(client)
			if fault == "sql" {
				_, err = pool.Exec(ctx, `CREATE FUNCTION fail_intake_outbox() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected outbox failure'; END $$; CREATE TRIGGER fail_intake_outbox BEFORE INSERT ON outbox_events FOR EACH ROW EXECUTE FUNCTION fail_intake_outbox()`)
				require.NoError(t, err)
			}
			_, _, err = service.CreateAdmitted(ctx, input)
			require.Error(t, err)
			assertRowCount(t, ctx, pool, "return_create_intents", 1)
			observed, readErr := repo.CustomerIntakeHistory(ctx, input.ActorID, input.OrderID, uuid.Nil)
			require.NoError(t, readErr)
			require.Len(t, observed.Items, 1)
			require.Equal(t, "NOT_QUERIED", observed.OrderAdmissionState)
			if fault == "after" {
				require.Equal(t, "CASE_COMMITTED", observed.Items[0].LocalState)
			} else {
				require.Equal(t, "PENDING_LOCAL", observed.Items[0].LocalState)
			}
			if fault != "after" {
				assertRowCount(t, ctx, pool, "return_cases", 0)
				assertRowCount(t, ctx, pool, "outbox_events", 0)
			}
			var payload string
			require.NoError(t, pool.QueryRow(ctx, `SELECT payload::text FROM return_create_intents`).Scan(&payload))
			require.NotContains(t, payload, input.IdempotencyKey)
			if fault == "sql" {
				_, err = pool.Exec(ctx, `DROP TRIGGER fail_intake_outbox ON outbox_events; DROP FUNCTION fail_intake_outbox()`)
				require.NoError(t, err)
				var status string
				require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM media_files WHERE id=$1`, input.EvidenceFileIDs[0]).Scan(&status))
				require.Equal(t, "READY", status)
				assertRowCount(t, ctx, pool, "return_evidence", 0)
				assertRowCount(t, ctx, pool, "audit_logs", 0)
			}
			// Recreate the service without any context reader, simulating a restart
			// after Order's barrier now prevents fresh context reads.
			service = careReturns.NewService(repo, nil, nil).WithAdmission(client)
			created, _, err := service.Create(ctx, input)
			require.NoError(t, err)
			require.Equal(t, caseID, created.ID.String())
			assertRowCount(t, ctx, pool, "return_cases", 1)
			assertRowCount(t, ctx, pool, "return_evidence", 1)
			assertRowCount(t, ctx, pool, "outbox_events", 1)
			// Ordinary idempotency retention must not permit a new identity.
			_, err = pool.Exec(ctx, `DELETE FROM idempotency_records`)
			require.NoError(t, err)
			callsBefore := calls
			replay, applied, err := careReturns.NewService(repo, nil, nil).Create(ctx, input)
			require.NoError(t, err)
			require.False(t, applied)
			require.Equal(t, created.ID, replay.ID)
			require.Equal(t, callsBefore, calls)
			receipt, receiptCreated, receiptErr := service.CreateAdmitted(ctx, input)
			require.NoError(t, receiptErr)
			require.False(t, receiptCreated)
			require.Equal(t, created.ID, receipt.CaseID)
			require.Equal(t, created.OrderID, receipt.OrderID)
			require.Equal(t, callsBefore, calls)
			input.CustomerNote = "different request"
			_, _, err = service.Create(ctx, input)
			require.ErrorIs(t, err, domain.ErrIdempotencyConflict)
			// A terminal case is replayed, never reopened or admitted a second time.
			staff := uuid.New()
			_, _, err = service.Action(ctx, careReturns.ActionInput{ActorID: staff, CaseID: created.ID, ExpectedVersion: 1, Action: "START_REVIEW", Note: "Review", IdempotencyKey: uuid.NewString()})
			require.NoError(t, err)
			_, _, err = service.Action(ctx, careReturns.ActionInput{ActorID: staff, CaseID: created.ID, ExpectedVersion: 2, Action: "DECIDE", Note: "Rejected", ReasonCode: "NOT_ELIGIBLE", Lines: []careReturns.DecisionLineInput{{ReturnCaseLineID: created.Lines[0].ID}}, IdempotencyKey: uuid.NewString()})
			require.NoError(t, err)
			_, _, err = service.Action(ctx, careReturns.ActionInput{ActorID: staff, CaseID: created.ID, ExpectedVersion: 3, Action: "CLOSE_REJECTED", Note: "Closure confirmed", IdempotencyKey: uuid.NewString()})
			require.NoError(t, err)
			input.CustomerNote = ""
			replay, applied, err = service.Create(ctx, input)
			require.NoError(t, err)
			require.False(t, applied)
			require.Equal(t, domain.ReturnCaseClosed, replay.Status)
			require.Equal(t, callsBefore, calls)
			for _, sql := range []string{`DELETE FROM return_create_intents`, `UPDATE return_create_intents SET request_hash=repeat('f',64)`, `TRUNCATE return_create_intents`} {
				_, err = pool.Exec(ctx, sql)
				require.Error(t, err)
			}
			down, err := os.ReadFile("../../../migrations/000008_return_create_intents.down.sql")
			require.NoError(t, err)
			conn, err := pool.Acquire(ctx)
			require.NoError(t, err)
			_, err = conn.Exec(ctx, string(down))
			require.ErrorContains(t, err, "Cannot roll back retained Return create intents")
			_, err = conn.Exec(ctx, "ROLLBACK")
			require.NoError(t, err)
			conn.Release()
		})
	}
}

type synchronizedAdmission struct{}

func (synchronizedAdmission) AdmitReturn(context.Context, careReturns.CreateRecord) error { return nil }

func TestReturnCreateIntentConcurrentRequests(t *testing.T) {
	ctx, pool := returnTestPool(t)
	fixture, input := returnFixture()
	input.EvidenceFileIDs = []uuid.UUID{seedReturnEvidence(t, ctx, pool, input.ActorID)}
	service := careReturns.NewService(NewReturnRepository(pool), fixture, nil).WithAdmission(synchronizedAdmission{})
	var wait sync.WaitGroup
	type result struct {
		value careReturns.Case
		err   error
	}
	results := make(chan result, 2)
	for range 2 {
		wait.Add(1)
		go func() { defer wait.Done(); v, _, err := service.Create(ctx, input); results <- result{v, err} }()
	}
	wait.Wait()
	close(results)
	var id uuid.UUID
	for result := range results {
		require.NoError(t, result.err)
		if id == uuid.Nil {
			id = result.value.ID
		}
		require.Equal(t, id, result.value.ID)
	}
	assertRowCount(t, ctx, pool, "return_create_intents", 1)
	assertRowCount(t, ctx, pool, "return_cases", 1)
	assertRowCount(t, ctx, pool, "outbox_events", 1)
	// Turning off admission cannot fall back to the legacy path for a pending intent.
	otherFixture, otherInput := returnFixture()
	repo := &faultCreateRepository{ReturnRepository: NewReturnRepository(pool), fault: "before"}
	_, _, err := careReturns.NewService(repo, otherFixture, nil).WithAdmission(synchronizedAdmission{}).Create(ctx, otherInput)
	require.Error(t, err)
	_, _, err = careReturns.NewService(repo, otherFixture, nil).Create(ctx, otherInput)
	require.ErrorIs(t, err, domain.ErrDependencyUnavailable)
	assertRowCount(t, ctx, pool, "return_cases", 1)
}

func TestReturnCreateIntentRejectsInvalidEvidenceBeforeAdmission(t *testing.T) {
	ctx, pool := returnTestPool(t)
	fixture, input := returnFixture()
	input.EvidenceFileIDs = []uuid.UUID{seedReturnEvidence(t, ctx, pool, uuid.New())}
	_, _, err := careReturns.NewService(NewReturnRepository(pool), fixture, nil).WithAdmission(synchronizedAdmission{}).Create(ctx, input)
	require.ErrorIs(t, err, domain.ErrMediaNotReady)
	assertRowCount(t, ctx, pool, "return_create_intents", 0)
}

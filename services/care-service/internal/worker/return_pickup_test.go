package worker

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/repository/postgres"
	"github.com/omamx/care-service/internal/returns"
	"github.com/omamx/care-service/internal/shipping"
	"github.com/omamx/care-service/migrations"
	"github.com/stretchr/testify/require"
)

type pickupOrderFixture struct{ value returns.OrderContext }

func (f pickupOrderFixture) GetReturnContext(context.Context, string) (returns.OrderContext, error) {
	return f.value, nil
}

func TestReturnPickupWorkerResumesPersistedDecision(t *testing.T) {
	for _, scenario := range []string{"lost_ack", "business_conflict"} {
		t.Run(scenario, func(t *testing.T) {
			dsn := os.Getenv("CARE_TEST_DATABASE_URL")
			if dsn == "" {
				t.Skip("CARE_TEST_DATABASE_URL required")
			}
			ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
			defer cancel()
			admin, err := pgxpool.New(ctx, dsn)
			require.NoError(t, err)
			defer admin.Close()
			schema := "care_pickup_" + strings.ReplaceAll(uuid.NewString(), "-", "")
			_, err = admin.Exec(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize())
			require.NoError(t, err)
			defer func() {
				cleanup, done := context.WithTimeout(context.Background(), 5*time.Second)
				defer done()
				_, err := admin.Exec(cleanup, "DROP SCHEMA "+pgx.Identifier{schema}.Sanitize()+" CASCADE")
				require.NoError(t, err)
			}()
			cfg, err := pgxpool.ParseConfig(dsn)
			require.NoError(t, err)
			cfg.ConnConfig.RuntimeParams["search_path"] = schema
			pool, err := pgxpool.NewWithConfig(ctx, cfg)
			require.NoError(t, err)
			defer pool.Close()
			_, err = migrations.Apply(ctx, pool)
			require.NoError(t, err)
			now := time.Now().UTC().Add(-time.Second)
			customer, staff := uuid.New(), uuid.New()
			address := returns.Address{Name: "Test", Phone: "0900000000", Street: "Test street", Ward: "Test ward", Province: "Test province"}
			order := pickupOrderFixture{returns.OrderContext{OrderID: uuid.NewString(), CustomerID: customer, ContractVersion: "care-return-context.v1", Channel: "D2C_WEB", Status: "DELIVERED", CapturedAt: now, ReturnEligibleAt: now.Add(-time.Hour), EligibilityExpiresAt: now.Add(time.Hour), PickupAddress: address, Destination: address, Parcel: returns.Parcel{WeightGrams: 500, LengthCM: 20, WidthCM: 15, HeightCM: 10}, Lines: []returns.OrderLine{{OrderLineID: uuid.NewString(), ProductID: "product", SKU: "SKU", ProductName: "Product", PurchasedQuantity: 1, RefundableUnitCeilingMinor: 50000, Currency: "VND"}}}}
			repo := postgres.NewReturnRepository(pool)
			service := returns.NewService(repo, order, nil)
			created, _, err := service.Create(ctx, returns.CreateInput{ActorID: customer, OrderID: order.value.OrderID, Resolution: "RETURN_AND_REFUND", ReasonCode: "DAMAGED", IdempotencyKey: uuid.NewString(), Lines: []returns.RequestedLine{{OrderLineID: order.value.Lines[0].OrderLineID, Quantity: 1}}})
			require.NoError(t, err)
			reviewed, _, err := service.Action(ctx, returns.ActionInput{ActorID: staff, CaseID: created.ID, ExpectedVersion: created.Version, Action: "START_REVIEW", Note: "Review", IdempotencyKey: uuid.NewString()})
			require.NoError(t, err)
			_, _, err = service.Action(ctx, returns.ActionInput{ActorID: staff, CaseID: created.ID, ExpectedVersion: reviewed.Version, Action: "DECIDE", Note: "Verified damage", ReasonCode: "DAMAGED", ReturnRequired: true, IdempotencyKey: uuid.NewString(), Lines: []returns.DecisionLineInput{{ReturnCaseLineID: reviewed.Lines[0].ID, ApprovedQuantity: 1, ApprovedAmountMinor: 45000}}})
			require.ErrorIs(t, err, domain.ErrDependencyUnavailable)
			var mu sync.Mutex
			keys := []string{}
			bodies := []string{}
			effects := map[string]bool{}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				if r.Header.Get("Authorization") != "Bearer "+strings.Repeat("s", 32) {
					t.Error("missing service credential")
				}
				var payload map[string]any
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
					t.Error(err)
					w.WriteHeader(400)
					return
				}
				body, _ := json.Marshal(payload)
				key := r.Header.Get("Idempotency-Key")
				keys = append(keys, key)
				bodies = append(bodies, string(body))
				if scenario == "business_conflict" {
					w.WriteHeader(409)
					_, _ = w.Write([]byte(`{"error":{"code":"private-detail-not-retained"}}`))
					return
				}
				effects[key] = true
				w.WriteHeader(201)
				if len(keys) == 1 {
					_, _ = w.Write([]byte(`{"return_shipment_id":`))
					return
				} // committed provider effect, lost receipt
				_ = json.NewEncoder(w).Encode(map[string]any{"return_shipment_id": "reverse-test", "return_case_id": payload["return_case_id"], "order_id": payload["order_id"], "package_id": payload["package_id"], "status": "CREATED", "cod_amount_vnd": 0, "fee_payer": "SHOP"})
			}))
			defer server.Close()
			client, err := shipping.NewClient(server.URL, strings.Repeat("s", 32), nil)
			require.NoError(t, err)
			ProcessReturnPickups(ctx, repo, returns.NewService(repo, nil, client))
			var status, code string
			require.NoError(t, pool.QueryRow(ctx, `SELECT status,COALESCE(failure_code,'') FROM return_pickup_jobs`).Scan(&status, &code))
			if scenario == "business_conflict" {
				require.Equal(t, "REVIEW_REQUIRED", status)
				require.Equal(t, "SHIPPING_CONFLICT", code)
				ProcessReturnPickups(ctx, repo, returns.NewService(repo, nil, client))
				mu.Lock()
				calls := len(keys)
				mu.Unlock()
				require.Equal(t, 1, calls)
			} else {
				require.Equal(t, "PENDING", status)
				require.Equal(t, "SHIPPING_UNAVAILABLE", code)
				persisted, err := repo.Get(ctx, created.ID)
				require.NoError(t, err)
				require.Empty(t, persisted.ReverseShipmentID)
				_, err = pool.Exec(ctx, `UPDATE return_pickup_jobs SET next_attempt_at=clock_timestamp(),version=version+1`)
				require.NoError(t, err)
				// New repository and service: recovery needs no original browser command.
				restarted := postgres.NewReturnRepository(pool)
				ProcessReturnPickups(ctx, restarted, returns.NewService(restarted, nil, client))
				persisted, err = restarted.Get(ctx, created.ID)
				require.NoError(t, err)
				require.Equal(t, "reverse-test", persisted.ReverseShipmentID)
				require.Equal(t, domain.ReturnCaseInFulfillment, persisted.Status)
				ProcessReturnPickups(ctx, restarted, returns.NewService(restarted, nil, client))
				require.NoError(t, pool.QueryRow(ctx, `SELECT status,COALESCE(failure_code,'') FROM return_pickup_jobs`).Scan(&status, &code))
				require.Equal(t, "CONFIRMED", status)
				require.Empty(t, code)
				mu.Lock()
				observedKeys := append([]string(nil), keys...)
				observedBodies := append([]string(nil), bodies...)
				count := len(effects)
				mu.Unlock()
				require.Len(t, observedKeys, 2)
				require.Equal(t, observedKeys[0], observedKeys[1])
				require.Equal(t, observedBodies[0], observedBodies[1])
				require.Equal(t, 1, count)
			}
			var decisions, refunds int
			require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM return_decisions`).Scan(&decisions))
			require.Equal(t, 1, decisions)
			require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM refund_obligations`).Scan(&refunds))
			require.Equal(t, 1, refunds)
			require.NoError(t, NewBusinessMetrics(pool, time.Second).collect(ctx))
		})
	}
}

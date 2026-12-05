package postgres

import (
	"context"
	"encoding/json"
	"fmt"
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
	"github.com/omamx/care-service/internal/transport/httpapi"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func pickupReviewFixture(t *testing.T) (context.Context, *pgxpool.Pool, *ReturnRepository, domain.PickupRecoveryStatus) {
	t.Helper()
	ctx, pool := returnTestPool(t)
	order, input := returnFixture()
	repo := NewReturnRepository(pool)
	service := careReturns.NewService(repo, order, nil)
	reviewed, action := approveReturn(t, ctx, service, input, true)
	_, _, err := service.Action(ctx, action)
	require.ErrorIs(t, err, domain.ErrDependencyUnavailable)
	leases, err := repo.ClaimReturnPickups(ctx)
	require.NoError(t, err)
	require.Len(t, leases, 1)
	require.NoError(t, repo.FailReturnPickup(ctx, leases[0], true))
	s, err := repo.ReturnPickupStatus(ctx, reviewed.ID, uuid.New())
	require.NoError(t, err)
	require.Equal(t, "REVIEW_REQUIRED", s.Status)
	return ctx, pool, repo, s
}

func TestPickupReviewedRetryIsAtomicIdempotentAndTerminal(t *testing.T) {
	ctx, pool, repo, prior := pickupReviewFixture(t)
	actor, key := uuid.New(), uuid.NewString()
	_, err := pool.Exec(ctx, `CREATE FUNCTION fail_pickup_retry_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='RETURN_PICKUP_RETRY' THEN RAISE EXCEPTION 'private audit failure'; END IF; RETURN NEW; END $$; CREATE TRIGGER fail_pickup_retry_audit BEFORE INSERT ON audit_logs FOR EACH ROW EXECUTE FUNCTION fail_pickup_retry_audit()`)
	require.NoError(t, err)
	_, err = repo.RetryReturnPickup(ctx, prior.CaseID, actor, prior.Revision, "Shipping configuration repaired", key)
	require.Error(t, err)
	s, err := repo.ReturnPickupStatus(ctx, prior.CaseID, actor)
	require.NoError(t, err)
	require.Equal(t, prior.Revision, s.Revision)
	require.Equal(t, prior.Status, s.Status)
	var commands int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM idempotency_records WHERE operation LIKE 'return.pickup.retry:%'`).Scan(&commands))
	require.Zero(t, commands)
	_, err = pool.Exec(ctx, `DROP TRIGGER fail_pickup_retry_audit ON audit_logs; DROP FUNCTION fail_pickup_retry_audit()`)
	require.NoError(t, err)
	s, err = repo.RetryReturnPickup(ctx, prior.CaseID, actor, prior.Revision, "Shipping configuration repaired", key)
	require.NoError(t, err)
	require.Equal(t, "PENDING", s.Status)
	require.Zero(t, s.Attempts)
	require.Equal(t, prior.Revision+1, s.Revision)
	require.Equal(t, prior.DecisionID, s.DecisionID)
	replay, err := NewReturnRepository(pool).RetryReturnPickup(ctx, prior.CaseID, actor, prior.Revision, "Shipping configuration repaired", key)
	require.NoError(t, err)
	require.Equal(t, s.Revision, replay.Revision)
	_, err = repo.RetryReturnPickup(ctx, prior.CaseID, actor, prior.Revision, "Changed reason", key)
	require.ErrorIs(t, err, domain.ErrIdempotencyConflict)
	_, err = repo.RetryReturnPickup(ctx, prior.CaseID, actor, prior.Revision, "Shipping configuration repaired", uuid.NewString())
	require.ErrorIs(t, err, domain.ErrConflict)
	var audits int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE action='RETURN_PICKUP_RETRY'`).Scan(&audits))
	require.Equal(t, 1, audits)
	var storedKey string
	require.NoError(t, pool.QueryRow(ctx, `SELECT idempotency_key FROM idempotency_records WHERE operation LIKE 'return.pickup.retry:%'`).Scan(&storedKey))
	require.NotEqual(t, key, storedKey)
	require.Len(t, storedKey, 64)
	// A synchronous success can finish a manually resumed job; retained replay must
	// project its terminal receipt without resetting the budget or decision.
	_, err = repo.AttachReverseShipment(ctx, prior.CaseID, prior.DecisionID, "reverse-reviewed", time.Now())
	require.NoError(t, err)
	replay, err = repo.RetryReturnPickup(ctx, prior.CaseID, actor, prior.Revision, "Shipping configuration repaired", key)
	require.NoError(t, err)
	require.Equal(t, "CONFIRMED", replay.Status)
	_, err = repo.RetryReturnPickup(ctx, prior.CaseID, actor, replay.Revision, "Try again", uuid.NewString())
	require.ErrorIs(t, err, domain.ErrConflict)
	_, err = pool.Exec(ctx, `DELETE FROM idempotency_records WHERE operation LIKE 'return.pickup.retry:%'`)
	require.NoError(t, err)
	_, err = repo.RetryReturnPickup(ctx, prior.CaseID, actor, prior.Revision, "Shipping configuration repaired", key)
	require.ErrorIs(t, err, domain.ErrConflict)
	assertRowCount(t, ctx, pool, "return_decisions", 1)
	assertRowCount(t, ctx, pool, "refund_obligations", 0)
}

func TestPickupRetryConcurrentCommandsAndConfirmation(t *testing.T) {
	for _, confirm := range []bool{false, true} {
		t.Run(fmt.Sprint(confirm), func(t *testing.T) {
			ctx, pool, repo, prior := pickupReviewFixture(t)
			start := make(chan struct{})
			results := make(chan error, 2)
			var wg sync.WaitGroup
			for index := 0; index < 2; index++ {
				wg.Add(1)
				go func(i int) {
					defer wg.Done()
					<-start
					var err error
					if confirm && i == 1 {
						_, err = repo.AttachReverseShipment(ctx, prior.CaseID, prior.DecisionID, "concurrent-reference", time.Now())
					} else {
						_, err = repo.RetryReturnPickup(ctx, prior.CaseID, uuid.New(), prior.Revision, "Provider checked", uuid.NewString())
					}
					results <- err
				}(index)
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
			if confirm {
				require.GreaterOrEqual(t, successes, 1)
			} else {
				require.Equal(t, 1, successes)
			}
			final, err := repo.ReturnPickupStatus(ctx, prior.CaseID, uuid.New())
			require.NoError(t, err)
			if confirm {
				require.Equal(t, "CONFIRMED", final.Status)
			} else {
				require.Equal(t, "PENDING", final.Status)
			}
			var audits int
			require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE action='RETURN_PICKUP_RETRY'`).Scan(&audits))
			require.LessOrEqual(t, audits, 1)
			assertRowCount(t, ctx, pool, "return_decisions", 1)
		})
	}
}

func TestPickupRetryExpiredIdentityCannotResetAnotherReviewCycle(t *testing.T) {
	ctx, pool, repo, prior := pickupReviewFixture(t)
	actor, key := uuid.New(), uuid.NewString()
	_, err := repo.RetryReturnPickup(ctx, prior.CaseID, actor, prior.Revision, "Provider checked", key)
	require.NoError(t, err)
	leases, err := repo.ClaimReturnPickups(ctx)
	require.NoError(t, err)
	require.Len(t, leases, 1)
	require.NoError(t, repo.FailReturnPickup(ctx, leases[0], true))
	current, err := repo.ReturnPickupStatus(ctx, prior.CaseID, actor)
	require.NoError(t, err)
	require.Equal(t, "REVIEW_REQUIRED", current.Status)
	replay, err := repo.RetryReturnPickup(ctx, prior.CaseID, actor, prior.Revision, "Provider checked", key)
	require.NoError(t, err)
	require.Equal(t, current.Revision, replay.Revision)
	require.Equal(t, current.Attempts, replay.Attempts)
	_, err = pool.Exec(ctx, `UPDATE idempotency_records SET expires_at=clock_timestamp()-interval '1 second' WHERE operation LIKE 'return.pickup.retry:%'`)
	require.NoError(t, err)
	_, err = repo.RetryReturnPickup(ctx, prior.CaseID, actor, prior.Revision, "Provider checked", key)
	require.ErrorIs(t, err, domain.ErrConflict)
	unchanged, err := repo.ReturnPickupStatus(ctx, prior.CaseID, actor)
	require.NoError(t, err)
	require.Equal(t, current.Revision, unchanged.Revision)
	var audits int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE action='RETURN_PICKUP_RETRY'`).Scan(&audits))
	require.Equal(t, 1, audits)
}

func TestPickupOperationsHTTPAuthorizationValidationAndReceipt(t *testing.T) {
	ctx, pool, repo, prior := pickupReviewFixture(t)
	staff := &intakeStaff{actor: httpapi.Actor{ID: uuid.New(), PrincipalType: "EMPLOYEE", Permissions: map[string]struct{}{"RETURN_CASE_VIEW": {}, "RETURN_CASE_DECIDE": {}}}}
	cfg := httpapi.RouterConfig{StaffAuthenticator: staff, InternalToken: "trusted-gateway-only"}
	path := "/api/v1/admin/returns/cases/" + prior.CaseID.String() + "/pickup-recovery"
	key := uuid.NewString()
	body := fmt.Sprintf(`{"reason":"Provider configuration reviewed","expected_revision":%d}`, prior.Revision)
	call := func(method, url, body, auth, contentType, key string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, url, strings.NewReader(body))
		r.Header.Set("Content-Type", contentType)
		if key != "" {
			r.Header.Set("Idempotency-Key", key)
		}
		if auth != "" {
			r.Header.Set("Authorization", auth)
		}
		r.Header.Set("X-Request-ID", "pickup-ops-http")
		r.Header.Set("X-Internal-Token", "trusted-gateway-only")
		r.Header.Set("X-User-ID", staff.actor.ID.String())
		r.Header.Set("X-Permissions", "RETURN_CASE_VIEW,RETURN_CASE_DECIDE")
		w := httptest.NewRecorder()
		httpapi.NewRouter(cfg).ServeHTTP(w, r)
		return w
	}
	require.Equal(t, 404, call("GET", path, "", "Bearer test", "application/json", "").Code)
	cfg.ReturnPickupHandler = &httpapi.ReturnPickupHandler{Repository: repo}
	unknown := "/api/v1/admin/returns/cases/" + uuid.NewString() + "/pickup-recovery"
	require.Equal(t, 404, call("GET", unknown, "", "Bearer test", "application/json", "").Code)
	missing := httptest.NewRecorder()
	httpapi.NewRouter(cfg).ServeHTTP(missing, httptest.NewRequest("GET", path, nil))
	require.Equal(t, 401, missing.Code)
	// Valid trusted gateway headers alone cannot manufacture an EMPLOYEE JWT.
	require.Equal(t, 403, call("GET", path, "", "", "application/json", "").Code)
	require.Equal(t, 401, call("GET", path, "", "Bearer invalid", "application/json", "").Code)
	staff.actor.PrincipalType = "CUSTOMER"
	require.Equal(t, 403, call("GET", path, "", "Bearer test", "application/json", "").Code)
	staff.actor.PrincipalType = "EMPLOYEE"
	delete(staff.actor.Permissions, "RETURN_CASE_DECIDE")
	require.Equal(t, 200, call("GET", path, "", "Bearer test", "application/json", "").Code)
	require.Equal(t, 403, call("POST", path+"/retry", body, "Bearer test", "application/json", key).Code)
	staff.actor.Permissions["RETURN_CASE_DECIDE"] = struct{}{}
	delete(staff.actor.Permissions, "RETURN_CASE_VIEW")
	require.Equal(t, 403, call("POST", path+"/retry", body, "Bearer test", "application/json", key).Code)
	staff.actor.Permissions["RETURN_CASE_VIEW"] = struct{}{}
	duplicate := httptest.NewRequest("POST", path+"/retry", strings.NewReader(body))
	duplicate.Header.Set("Authorization", "Bearer test")
	duplicate.Header.Set("Content-Type", "application/json")
	duplicate.Header.Add("Idempotency-Key", key)
	duplicate.Header.Add("Idempotency-Key", uuid.NewString())
	duplicateOut := httptest.NewRecorder()
	httpapi.NewRouter(cfg).ServeHTTP(duplicateOut, duplicate)
	require.Equal(t, 400, duplicateOut.Code)
	for _, invalid := range []string{`{}`, `{"reason":null,"expected_revision":1}`, `{"reason":"a","reason":"b","expected_revision":1}`, `{"reason":"a","expected_revision":1,"extra":true}`, body + `{}`, `{"reason":"a","expected_revision":0}`, `{"reason":"a","expected_revision":2147483647}`, `{"reason":" ","expected_revision":1}`, `{"reason":"` + strings.Repeat("x", 8200) + `","expected_revision":1}`} {
		require.Equal(t, 400, call("POST", path+"/retry", invalid, "Bearer test", "application/json", key).Code)
	}
	require.Equal(t, 400, call("GET", path+"?extra=1", "", "Bearer test", "application/json", "").Code)
	require.Equal(t, 400, call("GET", path, `{}`, "Bearer test", "application/json", "").Code)
	require.Equal(t, 400, call("POST", path+"/retry", body, "Bearer test", "text/plain", key).Code)
	require.Equal(t, 400, call("POST", path+"/retry", body, "Bearer test", "application/json", "").Code)
	require.Equal(t, 400, call("POST", path+"/retry", body, "Bearer test", "application/json", "short").Code)
	out := call("POST", path+"/retry", body, "Bearer test", "application/json", key)
	require.Equal(t, 202, out.Code, out.Body.String())
	require.Equal(t, "no-store", out.Header().Get("Cache-Control"))
	require.Equal(t, 202, call("POST", path+"/retry", body, "Bearer test", "application/json", key).Code)
	var projection struct {
		Data domain.PickupRecoveryStatus `json:"data"`
	}
	require.NoError(t, json.Unmarshal(out.Body.Bytes(), &projection))
	require.Equal(t, "PENDING", projection.Data.Status)
	assertPickupReceiptContract(t, out)
	for _, secret := range []string{key, "Provider configuration reviewed", "lease_id", "lease_until", "customer_id", "pickup_address", staff.actor.ID.String()} {
		require.NotContains(t, out.Body.String(), secret)
	}
	var audits int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE action='RETURN_PICKUP_RETRY' AND request_id='pickup-ops-http'`).Scan(&audits))
	require.Equal(t, 1, audits)
	_, err := repo.AttachReverseShipment(ctx, prior.CaseID, prior.DecisionID, "http-reconciled-reference", time.Now())
	require.NoError(t, err)
	terminal := call("POST", path+"/retry", body, "Bearer test", "application/json", key)
	require.Equal(t, 200, terminal.Code, terminal.Body.String())
	assertPickupReceiptContract(t, terminal)
	_, err = pool.Exec(ctx, `CREATE FUNCTION fail_pickup_read_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'private-storage-detail'; END $$; CREATE TRIGGER fail_pickup_read_audit BEFORE INSERT ON audit_logs FOR EACH ROW EXECUTE FUNCTION fail_pickup_read_audit()`)
	require.NoError(t, err)
	out = call("GET", path, "", "Bearer test", "application/json", "")
	require.Equal(t, 500, out.Code)
	require.NotContains(t, out.Body.String(), "private-storage-detail")
	require.NotContains(t, out.Body.String(), prior.DecisionID.String())
}

func assertPickupReceiptContract(t *testing.T, response *httptest.ResponseRecorder) {
	t.Helper()
	var contract struct {
		Components struct {
			Schemas map[string]struct {
				Properties           map[string]any `yaml:"properties"`
				Required             []string       `yaml:"required"`
				AdditionalProperties bool           `yaml:"additionalProperties"`
			} `yaml:"schemas"`
		} `yaml:"components"`
	}
	contents, err := os.ReadFile("../../../../../docs/03_api_specs/care-service.openapi.yaml")
	require.NoError(t, err)
	require.NoError(t, yaml.Unmarshal(contents, &contract))
	schema, present := contract.Components.Schemas["PickupRecoveryStatus"]
	require.True(t, present)
	require.False(t, schema.AdditionalProperties)
	var live map[string]map[string]any
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &live))
	require.Len(t, live, 1)
	for _, field := range schema.Required {
		require.Contains(t, live["data"], field)
	}
	for field := range live["data"] {
		require.Contains(t, schema.Properties, field)
	}
	require.Contains(t, response.Header().Get("Content-Type"), "application/json")
	require.Equal(t, "no-store", response.Header().Get("Cache-Control"))
}

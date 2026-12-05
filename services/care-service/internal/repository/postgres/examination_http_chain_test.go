package postgres

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/inspection"
	careReturns "github.com/omamx/care-service/internal/returns"
	"github.com/omamx/care-service/internal/transport/httpapi"
	"github.com/stretchr/testify/require"
)

// Opt-in loopback fixture only: real router/repository/audit/inbox, synthetic
// Order/Shipping facts and staff authenticator. No production control routes.
func TestCareExaminationHTTPChainFixture(t *testing.T) {
	dir := os.Getenv("CARE_EXAMINATION_CHAIN_DIR")
	if dir == "" {
		t.Skip("requires the isolated HTTP-chain runner")
	}
	ctx, pool := returnTestPoolWithTimeout(t, 12*time.Minute)
	repo := NewReturnRepository(pool)
	order, input := returnFixture()
	service := careReturns.NewService(repo, order, nil)
	value, action := approveReturn(t, ctx, service, input, true)
	_, _, err := service.Action(ctx, action)
	require.ErrorIs(t, err, domain.ErrDependencyUnavailable)
	value, err = repo.Get(ctx, value.ID)
	require.NoError(t, err)
	value, err = repo.AttachReverseShipment(ctx, value.ID, value.Decision.ID, uuid.NewString(), value.UpdatedAt)
	require.NoError(t, err)
	before := value
	var financialBefore int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM refund_obligations`).Scan(&financialBefore))
	event := examinationForCase(t, value)
	eventRaw, err := json.Marshal(event)
	require.NoError(t, err)
	actor, key := uuid.New(), uuid.NewString()
	config := httpapi.RouterConfig{ReturnExaminationReadEnabled: true, StaffAuthenticator: inspectionStaffFixture{actor}, ReturnHandler: httpapi.NewReturnHandler(service), RateLimitBurst: 1000}
	router := httpapi.NewRouter(config)
	var mu sync.Mutex
	observed, auditFail := false, false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path == "/fixture/control" {
			if r.Method != "POST" || r.Header.Get("X-Fixture-Key") != key {
				w.WriteHeader(403)
				return
			}
			var failure error
			switch r.URL.Query().Get("mode") {
			case "observe":
				if !observed {
					failure = repo.ReceiveExamination(ctx, inspection.ExaminationTopic, 0, 1, []byte(event.Data.CaseID), eventRaw)
					if failure == nil {
						_, failure = repo.ProjectOneExamination(ctx)
					}
					observed = failure == nil
				}
			case "audit-fail":
				if !auditFail {
					_, failure = pool.Exec(ctx, `ALTER TABLE audit_logs ADD CONSTRAINT chain_reject_read CHECK(action<>'RETURN_EXAMINATION_READ') NOT VALID`)
					auditFail = failure == nil
				}
			case "audit-ok":
				if auditFail {
					_, failure = pool.Exec(ctx, `ALTER TABLE audit_logs DROP CONSTRAINT chain_reject_read`)
					auditFail = failure != nil
				}
			case "off", "on":
				config.ReturnExaminationReadEnabled = r.URL.Query().Get("mode") == "on"
				router = httpapi.NewRouter(config)
			case "stats":
			default:
				w.WriteHeader(400)
				return
			}
			if failure != nil {
				w.WriteHeader(500)
				return
			}
			var audits int
			if pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE action='RETURN_EXAMINATION_READ' AND actor_id=$1`, actor).Scan(&audits) != nil {
				w.WriteHeader(500)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"audits": audits, "observed": observed})
			return
		}
		// Assert trusted forwarding without testing private header values in logs.
		if r.Header.Get("Authorization") != "Bearer view" {
			w.WriteHeader(401)
			return
		}
		for _, name := range []string{"Cookie", "X-User-Id", "X-Internal-Token", "Idempotency-Key", "Traceparent"} {
			if r.Header.Get(name) != "" {
				w.WriteHeader(400)
				return
			}
		}
		router.ServeHTTP(w, r)
	}))
	defer server.Close()
	metadata, err := json.Marshal(map[string]string{"care": server.URL, "caseID": value.ID.String(), "actor": actor.String(), "key": key})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "care-ready.tmp"), metadata, 0600))
	require.NoError(t, os.Rename(filepath.Join(dir, "care-ready.tmp"), filepath.Join(dir, "care-ready.json")))
	deadline := time.NewTimer(11 * time.Minute)
	defer deadline.Stop()
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-deadline.C:
			t.Fatal("HTTP-chain runner did not stop the fixture")
		case <-ticker.C:
			if _, err := os.Stat(filepath.Join(dir, "stop")); err == nil {
				after, getErr := repo.Get(ctx, value.ID)
				require.NoError(t, getErr)
				require.Equal(t, before, after, "reads must not transition the case or financial state")
				var financialAfter int
				require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM refund_obligations`).Scan(&financialAfter))
				require.Equal(t, financialBefore, financialAfter, "reads must not create a refund obligation")
				return
			}
		}
	}
}

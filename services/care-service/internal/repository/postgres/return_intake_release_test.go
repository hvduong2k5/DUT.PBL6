package postgres

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/transport/httpapi"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"strings"
	"testing"
)

type intakeStaff struct{ actor httpapi.Actor }

func (s *intakeStaff) Authenticate(_ context.Context, token string) (httpapi.Actor, error) {
	if token != "Bearer test" {
		return httpapi.Actor{}, errors.New("invalid")
	}
	return s.actor, nil
}

func TestIntakeReleaseHTTPPermissionsAndDurability(t *testing.T) {
	ctx, pool := returnTestPool(t)
	repo, record, input := pendingIntake(t, ctx, pool)
	staff := &intakeStaff{actor: httpapi.Actor{ID: uuid.New(), PrincipalType: "EMPLOYEE", Permissions: map[string]struct{}{"RETURN_CASE_VIEW": {}, "RETURN_CASE_REVIEW": {}}}}
	cfg := httpapi.RouterConfig{StaffAuthenticator: staff}
	key := uuid.NewString()
	call := func(method, body, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/api/v1/admin/returns/intakes/"+record.Case.ID.String()+"/cancellation", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", key)
		r.Header.Set("X-Request-ID", "intake-request-test")
		if token != "" {
			r.Header.Set("Authorization", token)
		}
		w := httptest.NewRecorder()
		httpapi.NewRouter(cfg).ServeHTTP(w, r)
		return w
	}
	require.Equal(t, 404, call("POST", `{"reason":"Evidence expired"}`, "Bearer test").Code)
	cfg.IntakeCancellationHandler = &httpapi.IntakeCancellationHandler{Repository: repo}
	require.Equal(t, 401, call("POST", `{"reason":"Evidence expired"}`, "").Code)
	staff.actor.PrincipalType = "CUSTOMER"
	require.Equal(t, 403, call("POST", `{"reason":"Evidence expired"}`, "Bearer test").Code)
	staff.actor.PrincipalType = "EMPLOYEE"
	delete(staff.actor.Permissions, "RETURN_CASE_REVIEW")
	require.Equal(t, 403, call("POST", `{"reason":"Evidence expired"}`, "Bearer test").Code)
	staff.actor.Permissions["RETURN_CASE_REVIEW"] = struct{}{}
	for _, body := range []string{`{}`, `{"reason":null}`, `{"reason":"a","reason":"b"}`, `{"reason":"a","extra":1}`, `{"reason":"a"}{}`} {
		require.Equal(t, 400, call("POST", body, "Bearer test").Code)
	}
	out := call("POST", `{"reason":"Evidence expired"}`, "Bearer test")
	require.Equal(t, 202, out.Code, out.Body.String())
	require.Equal(t, "no-store", out.Header().Get("Cache-Control"))
	require.Equal(t, 202, call("POST", `{"reason":"Evidence expired"}`, "Bearer test").Code)
	require.Equal(t, 409, call("POST", `{"reason":"Changed reason"}`, "Bearer test").Code)
	require.Equal(t, 200, call("GET", "", "Bearer test").Code)
	var jobs, audits int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM return_intake_release_jobs`).Scan(&jobs))
	require.Equal(t, 1, jobs)
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE request_id='intake-request-test'`).Scan(&audits))
	require.Equal(t, 1, audits)
	_, _, err := repo.Create(ctx, record)
	require.ErrorIs(t, err, domain.ErrConflict)
	// Neither the response nor the job contains customer or original retry identity.
	for _, private := range []string{input.ActorID.String(), input.IdempotencyKey, "Evidence expired"} {
		require.NotContains(t, out.Body.String(), private)
	}
}

func TestIntakeReleaseLeasesExhaustionAndManualRetry(t *testing.T) {
	ctx, pool := returnTestPool(t)
	repo, record, _ := pendingIntake(t, ctx, pool)
	actor := uuid.New()
	s, err := repo.RequestIntakeRelease(ctx, record.Case.ID, actor, "Evidence expired", uuid.NewString())
	require.NoError(t, err)
	require.Equal(t, "PENDING", s.Status)
	var old ReleaseLease
	for attempt := 1; attempt <= 8; attempt++ {
		_, err = pool.Exec(ctx, `UPDATE return_intake_release_jobs SET next_attempt_at=clock_timestamp(),version=version+1`)
		require.NoError(t, err)
		leases, e := repo.ClaimIntakeReleases(ctx)
		require.NoError(t, e)
		require.Len(t, leases, 1)
		require.Equal(t, attempt, leases[0].Attempts)
		busy, e := repo.ClaimIntakeReleases(ctx)
		require.NoError(t, e)
		require.Empty(t, busy)
		if attempt == 1 {
			old = leases[0]
		}
		require.NoError(t, repo.FinishIntakeRelease(ctx, leases[0], "RETRYABLE"))
	}
	s, err = repo.IntakeReleaseStatus(ctx, record.Case.ID)
	require.NoError(t, err)
	require.Equal(t, "REVIEW_REQUIRED", s.Status)
	require.Equal(t, 8, s.Attempts)
	require.ErrorIs(t, repo.FinishIntakeRelease(ctx, old, "CONFIRMED"), domain.ErrConflict)
	key := uuid.NewString()
	prior := s.Revision
	_, err = pool.Exec(ctx, `CREATE FUNCTION fail_retry_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected retry audit failure'; END $$; CREATE TRIGGER fail_retry_audit BEFORE INSERT ON audit_logs FOR EACH ROW EXECUTE FUNCTION fail_retry_audit()`)
	require.NoError(t, err)
	_, err = repo.RetryIntakeRelease(ctx, record.Case.ID, actor, prior, "Dependency repaired", key)
	require.Error(t, err)
	unchanged, e := repo.IntakeReleaseStatus(ctx, record.Case.ID)
	require.NoError(t, e)
	require.Equal(t, prior, unchanged.Revision)
	require.Equal(t, "REVIEW_REQUIRED", unchanged.Status)
	_, err = pool.Exec(ctx, `DROP TRIGGER fail_retry_audit ON audit_logs; DROP FUNCTION fail_retry_audit()`)
	require.NoError(t, err)
	s, err = repo.RetryIntakeRelease(ctx, record.Case.ID, actor, prior, "Dependency repaired", key)
	require.NoError(t, err)
	require.Equal(t, 0, s.Attempts)
	_, err = repo.RetryIntakeRelease(ctx, record.Case.ID, actor, prior, "Dependency repaired", key)
	require.NoError(t, err)
	_, err = repo.RetryIntakeRelease(ctx, record.Case.ID, actor, prior, "Dependency repaired", uuid.NewString())
	require.ErrorIs(t, err, domain.ErrConflict)
	_, err = pool.Exec(ctx, `DELETE FROM idempotency_records`)
	require.NoError(t, err)
	_, err = repo.RetryIntakeRelease(ctx, record.Case.ID, actor, prior, "Dependency repaired", key)
	require.ErrorIs(t, err, domain.ErrConflict)
	leases, err := repo.ClaimIntakeReleases(ctx)
	require.NoError(t, err)
	require.Len(t, leases, 1)
	require.NoError(t, repo.FinishIntakeRelease(ctx, leases[0], "CONFIRMED"))
	s, err = repo.IntakeReleaseStatus(ctx, record.Case.ID)
	require.NoError(t, err)
	require.Equal(t, "CONFIRMED", s.Status)
	require.NotNil(t, s.ConfirmedAt)
	_, err = repo.RetryIntakeRelease(ctx, record.Case.ID, actor, s.Revision, "Try again", uuid.NewString())
	require.ErrorIs(t, err, domain.ErrConflict)
	_, err = pool.Exec(ctx, `DELETE FROM return_intake_release_jobs`)
	require.Error(t, err)
}

func TestIntakeReleaseAtomicQueueAndHistoricalFences(t *testing.T) {
	ctx, pool := returnTestPool(t)
	repo, record, _ := pendingIntake(t, ctx, pool)
	actor, key := uuid.New(), uuid.NewString()
	_, err := pool.Exec(ctx, `CREATE FUNCTION fail_release_job() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected queue failure'; END $$; CREATE TRIGGER fail_release_job BEFORE INSERT ON return_intake_release_jobs FOR EACH ROW EXECUTE FUNCTION fail_release_job()`)
	require.NoError(t, err)
	_, err = repo.RequestIntakeRelease(ctx, record.Case.ID, actor, "Evidence expired", key)
	require.Error(t, err)
	var count int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM return_intake_cancellations`).Scan(&count))
	require.Zero(t, count)
	assertRowCount(t, ctx, pool, "audit_logs", 0)
	_, err = pool.Exec(ctx, `DROP TRIGGER fail_release_job ON return_intake_release_jobs; DROP FUNCTION fail_release_job()`)
	require.NoError(t, err)
	_, err = repo.FenceReturnIntakeCancellation(ctx, record.Case.ID, actor, "Evidence expired", key)
	require.NoError(t, err)
	leases, err := repo.ClaimIntakeReleases(ctx)
	require.NoError(t, err)
	require.Empty(t, leases, "historical local fence must not auto-enqueue")
	_, err = repo.RequestIntakeRelease(ctx, record.Case.ID, actor, "Evidence expired", key)
	require.NoError(t, err)
	leases, err = repo.ClaimIntakeReleases(ctx)
	require.NoError(t, err)
	require.Len(t, leases, 1)
	_, err = pool.Exec(ctx, `UPDATE return_intake_release_jobs SET lease_until=clock_timestamp()-interval '1 second',version=version+1`)
	require.NoError(t, err)
	newLease, err := repo.ClaimIntakeReleases(ctx)
	require.NoError(t, err)
	require.Len(t, newLease, 1)
	require.ErrorIs(t, repo.FinishIntakeRelease(ctx, leases[0], "CONFIRMED"), domain.ErrConflict)
	require.NoError(t, repo.FinishIntakeRelease(ctx, newLease[0], "CONFLICT"))
	s, err := repo.IntakeReleaseStatus(ctx, record.Case.ID)
	require.NoError(t, err)
	require.Equal(t, "REVIEW_REQUIRED", s.Status)
	require.Equal(t, "ORDER_CONFLICT", *s.FailureCode)
}

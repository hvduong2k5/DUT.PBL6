package postgres

import (
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	careReturns "github.com/omamx/care-service/internal/returns"
	"github.com/omamx/care-service/migrations"
	"github.com/stretchr/testify/require"
)

func TestReturnPickupQueueIsAtomicBoundedAndLeaseFenced(t *testing.T) {
	ctx, pool := returnTestPool(t)
	order, input := returnFixture()
	repo := NewReturnRepository(pool)
	service := careReturns.NewService(repo, order, nil)
	reviewed, action := approveReturn(t, ctx, service, input, true)
	_, err := pool.Exec(ctx, `CREATE FUNCTION fail_pickup_job() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'queue unavailable'; END $$;
 CREATE TRIGGER fail_pickup_job BEFORE INSERT ON return_pickup_jobs FOR EACH ROW EXECUTE FUNCTION fail_pickup_job()`)
	require.NoError(t, err)
	_, _, err = service.Action(ctx, action)
	require.Error(t, err)
	value, err := repo.Get(ctx, reviewed.ID)
	require.NoError(t, err)
	require.Equal(t, domain.ReturnCaseReviewing, value.Status)
	assertRowCount(t, ctx, pool, "return_decisions", 0)
	assertRowCount(t, ctx, pool, "return_pickup_jobs", 0)
	_, err = pool.Exec(ctx, `DROP TRIGGER fail_pickup_job ON return_pickup_jobs; DROP FUNCTION fail_pickup_job()`)
	require.NoError(t, err)
	_, _, err = service.Action(ctx, action)
	require.ErrorIs(t, err, domain.ErrDependencyUnavailable)
	assertRowCount(t, ctx, pool, "return_pickup_jobs", 1)
	require.NoError(t, migrations.Verify(ctx, pool))
	first, err := repo.ClaimReturnPickups(ctx)
	require.NoError(t, err)
	require.Len(t, first, 1)
	other, err := NewReturnRepository(pool).ClaimReturnPickups(ctx)
	require.NoError(t, err)
	require.Empty(t, other)
	// Simulate a crashed worker. A different process claims an expired lease.
	_, err = pool.Exec(ctx, `UPDATE return_pickup_jobs SET lease_until=clock_timestamp()-interval '1 second',version=version+1`)
	require.NoError(t, err)
	next, err := repo.ClaimReturnPickups(ctx)
	require.NoError(t, err)
	require.Len(t, next, 1)
	require.NotEqual(t, first[0].LeaseID, next[0].LeaseID)
	require.ErrorIs(t, repo.FailReturnPickup(ctx, first[0], false), domain.ErrConflict)
	require.NoError(t, repo.FailReturnPickup(ctx, next[0], false))
	var status, code string
	var due time.Time
	require.NoError(t, pool.QueryRow(ctx, `SELECT status,failure_code,next_attempt_at FROM return_pickup_jobs`).Scan(&status, &code, &due))
	require.Equal(t, "PENDING", status)
	require.Equal(t, "SHIPPING_UNAVAILABLE", code)
	require.True(t, due.After(time.Now()))
	for attempt := 3; attempt <= 8; attempt++ {
		_, err = pool.Exec(ctx, `UPDATE return_pickup_jobs SET next_attempt_at=clock_timestamp(),version=version+1`)
		require.NoError(t, err)
		items, err := repo.ClaimReturnPickups(ctx)
		require.NoError(t, err)
		require.Len(t, items, 1)
		require.Equal(t, attempt, items[0].Attempts)
		require.NoError(t, repo.FailReturnPickup(ctx, items[0], false))
	}
	require.NoError(t, pool.QueryRow(ctx, `SELECT status,failure_code FROM return_pickup_jobs`).Scan(&status, &code))
	require.Equal(t, "REVIEW_REQUIRED", status)
	require.Equal(t, "RETRY_EXHAUSTED", code)
	items, err := repo.ClaimReturnPickups(ctx)
	require.NoError(t, err)
	require.Empty(t, items)
	for _, sql := range []string{`DELETE FROM return_pickup_jobs`, `TRUNCATE return_pickup_jobs`, `UPDATE return_pickup_jobs SET created_at=created_at+interval '1 second',version=version+1`} {
		_, err = pool.Exec(ctx, sql)
		require.Error(t, err)
	}
	down, err := os.ReadFile("../../../migrations/000011_return_pickup_jobs.down.sql")
	require.NoError(t, err)
	conn, err := pool.Acquire(ctx)
	require.NoError(t, err)
	_, err = conn.Exec(ctx, string(down))
	require.Error(t, err)
	_, rollbackErr := conn.Exec(ctx, "ROLLBACK")
	require.NoError(t, rollbackErr)
	conn.Release()
	assertRowCount(t, ctx, pool, "refund_obligations", 0)
}

func TestReturnPickupConfirmationIsAtomicAndTerminal(t *testing.T) {
	ctx, pool := returnTestPool(t)
	order, input := returnFixture()
	repo := NewReturnRepository(pool)
	service := careReturns.NewService(repo, order, nil)
	reviewed, action := approveReturn(t, ctx, service, input, true)
	_, _, err := service.Action(ctx, action)
	require.ErrorIs(t, err, domain.ErrDependencyUnavailable)
	job, err := repo.ClaimReturnPickups(ctx)
	require.NoError(t, err)
	require.Len(t, job, 1)
	require.ErrorIs(t, service.RecoverReversePickup(ctx, reviewed.ID, uuid.New()), domain.ErrConflict)
	_, err = pool.Exec(ctx, `CREATE FUNCTION fail_pickup_confirm() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.status='CONFIRMED' THEN RAISE EXCEPTION 'confirmation unavailable'; END IF; RETURN NEW; END $$;
 CREATE TRIGGER fail_pickup_confirm BEFORE UPDATE ON return_pickup_jobs FOR EACH ROW EXECUTE FUNCTION fail_pickup_confirm()`)
	require.NoError(t, err)
	_, err = repo.AttachReverseShipment(ctx, reviewed.ID, job[0].DecisionID, "reverse-test", time.Now())
	require.Error(t, err)
	value, err := repo.Get(ctx, reviewed.ID)
	require.NoError(t, err)
	require.Empty(t, value.ReverseShipmentID)
	require.Equal(t, domain.ReturnCaseApproved, value.Status)
	_, err = pool.Exec(ctx, `DROP TRIGGER fail_pickup_confirm ON return_pickup_jobs; DROP FUNCTION fail_pickup_confirm()`)
	require.NoError(t, err)
	_, err = repo.AttachReverseShipment(ctx, reviewed.ID, job[0].DecisionID, "reverse-test", time.Now())
	require.NoError(t, err)
	require.ErrorIs(t, repo.FailReturnPickup(ctx, job[0], true), domain.ErrConflict)
	require.NoError(t, service.RecoverReversePickup(ctx, reviewed.ID, job[0].DecisionID))
	var status string
	require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM return_pickup_jobs`).Scan(&status))
	require.Equal(t, "CONFIRMED", status)
	_, err = pool.Exec(ctx, `UPDATE return_pickup_jobs SET status='PENDING',confirmed_at=NULL,version=version+1`)
	require.Error(t, err)
	_, err = repo.AttachReverseShipment(ctx, reviewed.ID, job[0].DecisionID, "reverse-test", time.Now())
	require.NoError(t, err)
	assertRowCount(t, ctx, pool, "return_decisions", 1)
	assertRowCount(t, ctx, pool, "return_pickup_jobs", 1)
	assertRowCount(t, ctx, pool, "refund_obligations", 0)
}

func TestReturnPickupCrashedClaimsCannotRetryForever(t *testing.T) {
	ctx, pool := returnTestPool(t)
	order, input := returnFixture()
	repo := NewReturnRepository(pool)
	service := careReturns.NewService(repo, order, nil)
	_, action := approveReturn(t, ctx, service, input, true)
	_, _, err := service.Action(ctx, action)
	require.ErrorIs(t, err, domain.ErrDependencyUnavailable)
	for attempt := 1; attempt <= 8; attempt++ {
		jobs, err := repo.ClaimReturnPickups(ctx)
		require.NoError(t, err)
		require.Len(t, jobs, 1)
		require.Equal(t, attempt, jobs[0].Attempts)
		_, err = pool.Exec(ctx, `UPDATE return_pickup_jobs SET lease_until=clock_timestamp()-interval '1 second',version=version+1`)
		require.NoError(t, err)
	}
	jobs, err := repo.ClaimReturnPickups(ctx)
	require.NoError(t, err)
	require.Empty(t, jobs)
	var status, code string
	require.NoError(t, pool.QueryRow(ctx, `SELECT status,failure_code FROM return_pickup_jobs`).Scan(&status, &code))
	require.Equal(t, "REVIEW_REQUIRED", status)
	require.Equal(t, "RETRY_EXHAUSTED", code)
}

package postgres

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omamx/care-service/internal/domain"
	careReturns "github.com/omamx/care-service/internal/returns"
	"github.com/stretchr/testify/require"
)

type captureIntakeRepository struct {
	*ReturnRepository
	record careReturns.CreateRecord
}

type forbiddenAdmission struct{ t *testing.T }

func (a forbiddenAdmission) AdmitReturn(context.Context, careReturns.CreateRecord) error {
	a.t.Error("cancelled intake must not perform another admission write")
	return domain.ErrDependencyUnavailable
}

func (r *captureIntakeRepository) Create(_ context.Context, record careReturns.CreateRecord) (careReturns.Case, bool, error) {
	r.record = record
	return careReturns.Case{}, false, errors.New("injected pre-commit failure")
}

func pendingIntake(t *testing.T, ctx context.Context, pool *pgxpool.Pool) (*ReturnRepository, careReturns.CreateRecord, careReturns.CreateInput) {
	t.Helper()
	fixture, input := returnFixture()
	repo := &captureIntakeRepository{ReturnRepository: NewReturnRepository(pool)}
	_, _, err := careReturns.NewService(repo, fixture, nil).WithAdmission(synchronizedAdmission{}).Create(ctx, input)
	require.ErrorContains(t, err, "injected pre-commit failure")
	require.NotEqual(t, uuid.Nil, repo.record.Case.ID)
	return repo.ReturnRepository, repo.record, input
}

func TestIntakeCancellationFenceReplayAndLateCreate(t *testing.T) {
	ctx, pool := returnTestPool(t)
	repo, record, input := pendingIntake(t, ctx, pool)
	actor, key := uuid.New(), uuid.NewString()
	applied, err := repo.FenceReturnIntakeCancellation(ctx, record.Case.ID, actor, "Evidence unavailable", key)
	require.NoError(t, err)
	require.True(t, applied)
	applied, err = repo.FenceReturnIntakeCancellation(ctx, record.Case.ID, actor, "Evidence unavailable", key)
	require.NoError(t, err)
	require.False(t, applied)
	for _, changed := range []struct {
		actor       uuid.UUID
		reason, key string
	}{
		{uuid.New(), "Evidence unavailable", key}, {actor, "Changed reason", key}, {actor, "Evidence unavailable", uuid.NewString()},
	} {
		_, err = repo.FenceReturnIntakeCancellation(ctx, record.Case.ID, changed.actor, changed.reason, changed.key)
		require.ErrorIs(t, err, domain.ErrIdempotencyConflict)
	}
	// Frozen records already loaded by an in-flight request cannot commit either.
	_, _, err = repo.Create(ctx, record)
	require.ErrorIs(t, err, domain.ErrConflict)
	_, _, err = careReturns.NewService(repo, nil, nil).WithAdmission(forbiddenAdmission{t}).Create(ctx, input)
	require.ErrorIs(t, err, domain.ErrConflict)
	// Even a stale/older caller skipping the Go checks hits the SQL fence.
	_, err = pool.Exec(ctx, `INSERT INTO return_cases(id,code,customer_id,order_id,requested_resolution,reason_code,status,order_snapshot,source_contract_version,source_captured_at,return_eligible_at,eligibility_expires_at) VALUES($1,'STALE',$2,$3,'RETURN_AND_REFUND','DAMAGED','REQUESTED','{}','care-return-context.v1',now(),now(),now()+interval '1 hour')`, record.Case.ID, input.ActorID, input.OrderID)
	require.ErrorContains(t, err, "terminal outcome")
	assertRowCount(t, ctx, pool, "return_cases", 0)
	assertRowCount(t, ctx, pool, "outbox_events", 0)
	assertRowCount(t, ctx, pool, "audit_logs", 1)
	assertRowCount(t, ctx, pool, "return_intake_cancellations", 1)
	var storedKey string
	require.NoError(t, pool.QueryRow(ctx, `SELECT key_hash FROM return_intake_cancellations`).Scan(&storedKey))
	require.Equal(t, createIntentKey(key), storedKey)
	report, err := repo.InspectReturnIntake(ctx, IntakeStatusQuery{CaseID: record.Case.ID, Limit: 1})
	require.NoError(t, err)
	require.Equal(t, "CANCELLED_LOCAL", report.Items[0].LocalState)
	require.Equal(t, "VERIFY_ORDER_ADMISSION_NO_RELEASE_PROOF", report.Items[0].ReviewHint)
	require.Equal(t, "NOT_QUERIED", report.OrderAdmissionState)
	for _, sql := range []string{
		`UPDATE return_intake_cancellations SET reason='replaced'`, `DELETE FROM return_intake_cancellations`, `TRUNCATE return_intake_cancellations`,
		`UPDATE return_intake_fences SET state='OPEN'`, `DELETE FROM return_intake_fences`, `TRUNCATE return_intake_fences CASCADE`,
	} {
		_, err = pool.Exec(ctx, sql)
		require.Error(t, err, sql)
	}
	down, err := os.ReadFile("../../../migrations/000009_return_intake_fences.down.sql")
	require.NoError(t, err)
	conn, err := pool.Acquire(ctx)
	require.NoError(t, err)
	defer conn.Release()
	_, err = conn.Exec(ctx, string(down))
	require.ErrorContains(t, err, "Cannot roll back retained Return intake cancellations")
	_, err = conn.Exec(ctx, "ROLLBACK")
	require.NoError(t, err)
}

func TestIntakeCancellationFenceRejectsExistingCasesAndUnknownIntents(t *testing.T) {
	ctx, pool := returnTestPool(t)
	repo, record, _ := pendingIntake(t, ctx, pool)
	_, _, err := repo.Create(ctx, record)
	require.NoError(t, err)
	_, err = repo.FenceReturnIntakeCancellation(ctx, record.Case.ID, uuid.New(), "Cannot cancel", uuid.NewString())
	require.ErrorIs(t, err, domain.ErrConflict)
	_, err = repo.FenceReturnIntakeCancellation(ctx, uuid.New(), uuid.New(), "Unknown", uuid.NewString())
	require.ErrorIs(t, err, domain.ErrNotFound)
	assertRowCount(t, ctx, pool, "return_intake_cancellations", 0)
}

func TestIntakeCancellationFenceAuditRollback(t *testing.T) {
	ctx, pool := returnTestPool(t)
	repo, record, _ := pendingIntake(t, ctx, pool)
	_, err := pool.Exec(ctx, `CREATE FUNCTION fail_cancel_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected audit failure'; END $$; CREATE TRIGGER fail_cancel_audit BEFORE INSERT ON audit_logs FOR EACH ROW EXECUTE FUNCTION fail_cancel_audit()`)
	require.NoError(t, err)
	actor, key := uuid.New(), uuid.NewString()
	_, err = repo.FenceReturnIntakeCancellation(ctx, record.Case.ID, actor, "Evidence unavailable", key)
	require.Error(t, err)
	var state string
	require.NoError(t, pool.QueryRow(ctx, `SELECT state FROM return_intake_fences WHERE case_id=$1`, record.Case.ID).Scan(&state))
	require.Equal(t, "OPEN", state)
	assertRowCount(t, ctx, pool, "return_intake_cancellations", 0)
	_, err = pool.Exec(ctx, `DROP TRIGGER fail_cancel_audit ON audit_logs; DROP FUNCTION fail_cancel_audit()`)
	require.NoError(t, err)
	_, err = repo.FenceReturnIntakeCancellation(ctx, record.Case.ID, actor, "Evidence unavailable", key)
	require.NoError(t, err)
}

func TestIntakeCancellationFenceRacesCreate(t *testing.T) {
	ctx, pool := returnTestPool(t)
	for range 12 {
		repo, record, _ := pendingIntake(t, ctx, pool)
		start := make(chan struct{})
		var createErr, cancelErr error
		var wait sync.WaitGroup
		wait.Add(2)
		go func() { defer wait.Done(); <-start; _, _, createErr = repo.Create(ctx, record) }()
		go func() {
			defer wait.Done()
			<-start
			_, cancelErr = repo.FenceReturnIntakeCancellation(ctx, record.Case.ID, uuid.New(), "Operator cancellation", uuid.NewString())
		}()
		close(start)
		wait.Wait()
		require.NotEqual(t, createErr == nil, cancelErr == nil, "exactly one terminal outcome must commit: create=%v cancel=%v", createErr, cancelErr)
		var cases, cancellations int
		require.NoError(t, pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM return_cases WHERE id=$1),(SELECT count(*) FROM return_intake_cancellations WHERE case_id=$1)`, record.Case.ID).Scan(&cases, &cancellations))
		require.Equal(t, 1, cases+cancellations)
	}
}

func TestIntakeCancellationFenceRejectsStaleSnapshot(t *testing.T) {
	ctx, pool := returnTestPool(t)
	repo, record, _ := pendingIntake(t, ctx, pool)
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	require.NoError(t, err)
	defer tx.Rollback(ctx)
	var state string
	require.NoError(t, tx.QueryRow(ctx, `SELECT state FROM return_intake_fences WHERE case_id=$1`, record.Case.ID).Scan(&state))
	require.Equal(t, "OPEN", state)
	_, err = repo.FenceReturnIntakeCancellation(ctx, record.Case.ID, uuid.New(), "Evidence unavailable", uuid.NewString())
	require.NoError(t, err)
	// A real row update detects the stale snapshot; lock-only guards would not.
	_, err = tx.Exec(ctx, `INSERT INTO return_cases(id,code,customer_id,order_id,requested_resolution,reason_code,status,order_snapshot,source_contract_version,source_captured_at,return_eligible_at,eligibility_expires_at) VALUES($1,'STALE-SNAPSHOT',$2,$3,'RETURN_AND_REFUND','DAMAGED','REQUESTED','{}','care-return-context.v1',now(),now(),now()+interval '1 hour')`, record.Case.ID, record.Case.CustomerID, record.Case.OrderID)
	var pgErr interface{ SQLState() string }
	require.ErrorAs(t, err, &pgErr)
	require.Equal(t, "40001", pgErr.SQLState())
}

func TestIntakeCancellationFenceStaleCancellerCannotCancelCommittedCase(t *testing.T) {
	ctx, pool := returnTestPool(t)
	repo, record, _ := pendingIntake(t, ctx, pool)
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	require.NoError(t, err)
	defer tx.Rollback(ctx)
	var state string
	require.NoError(t, tx.QueryRow(ctx, `SELECT state FROM return_intake_fences WHERE case_id=$1`, record.Case.ID).Scan(&state))
	_, _, err = repo.Create(ctx, record)
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `INSERT INTO return_intake_cancellations(case_id,actor_id,reason,key_hash) VALUES($1,$2,'Stale cancellation',repeat('a',64))`, record.Case.ID, uuid.New())
	var pgErr interface{ SQLState() string }
	require.ErrorAs(t, err, &pgErr)
	require.Equal(t, "40001", pgErr.SQLState())
}

func TestIntakeCancellationFenceValidatesBeforeDatabase(t *testing.T) {
	repo := NewReturnRepository(nil)
	for _, tc := range []struct {
		id, actor   uuid.UUID
		reason, key string
	}{
		{uuid.Nil, uuid.New(), "reason", uuid.NewString()}, {uuid.New(), uuid.Nil, "reason", uuid.NewString()},
		{uuid.New(), uuid.New(), "   ", uuid.NewString()}, {uuid.New(), uuid.New(), "reason", "short"},
		{uuid.New(), uuid.New(), "reason", "invalid key with spaces"}, {uuid.New(), uuid.New(), "bad\x00reason", uuid.NewString()},
	} {
		_, err := repo.FenceReturnIntakeCancellation(context.Background(), tc.id, tc.actor, tc.reason, tc.key)
		require.ErrorIs(t, err, domain.ErrInvalidArgument)
	}
}

func TestIntakeCancellationFenceConcurrentReplay(t *testing.T) {
	ctx, pool := returnTestPool(t)
	repo, record, _ := pendingIntake(t, ctx, pool)
	actor, key := uuid.New(), uuid.NewString()
	var wait sync.WaitGroup
	errs := make(chan error, 4)
	for range 4 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			_, err := repo.FenceReturnIntakeCancellation(ctx, record.Case.ID, actor, "Evidence unavailable", key)
			errs <- err
		}()
	}
	wait.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	assertRowCount(t, ctx, pool, "return_intake_cancellations", 1)
	assertRowCount(t, ctx, pool, "audit_logs", 1)
}

func TestIntakeFenceMigrationBackfillsExistingAndPendingCases(t *testing.T) {
	ctx, pool := returnTestPool(t)
	// Reproduce a populated 000008 schema, without editing any historic SQL.
	jobDown, e := os.ReadFile("../../../migrations/000010_return_intake_release_jobs.down.sql")
	require.NoError(t, e)
	_, e = pool.Exec(ctx, string(jobDown))
	require.NoError(t, e)
	down, err := os.ReadFile("../../../migrations/000009_return_intake_fences.down.sql")
	require.NoError(t, err)
	_, err = pool.Exec(ctx, string(down))
	require.NoError(t, err)
	committed, pending, customer := uuid.New(), uuid.New(), uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO return_create_intents(customer_id,key_hash,request_hash,case_id,payload) VALUES($1,repeat('a',64),repeat('b',64),$2,'{}'),($1,repeat('c',64),repeat('d',64),$3,'{}')`, customer, committed, pending)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO return_cases(id,code,customer_id,order_id,requested_resolution,reason_code,status,order_snapshot,source_contract_version,source_captured_at,return_eligible_at,eligibility_expires_at) VALUES($1,'LEGACY',$2,$3,'RETURN_AND_REFUND','DAMAGED','REQUESTED','{}','care-return-context.v1',now(),now(),now()+interval '1 hour')`, committed, customer, uuid.NewString())
	require.NoError(t, err)
	up, err := os.ReadFile("../../../migrations/000009_return_intake_fences.up.sql")
	require.NoError(t, err)
	_, err = pool.Exec(ctx, string(up))
	require.NoError(t, err)
	var committedState, pendingState string
	require.NoError(t, pool.QueryRow(ctx, `SELECT state FROM return_intake_fences WHERE case_id=$1`, committed).Scan(&committedState))
	require.NoError(t, pool.QueryRow(ctx, `SELECT state FROM return_intake_fences WHERE case_id=$1`, pending).Scan(&pendingState))
	require.Equal(t, "CASE_COMMITTED", committedState)
	require.Equal(t, "OPEN", pendingState)
	_, err = NewReturnRepository(pool).FenceReturnIntakeCancellation(ctx, committed, uuid.New(), "Reject existing case", uuid.NewString())
	require.ErrorIs(t, err, domain.ErrConflict)
}

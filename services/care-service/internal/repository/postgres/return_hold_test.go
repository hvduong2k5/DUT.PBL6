package postgres

import (
	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	careReturns "github.com/omamx/care-service/internal/returns"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestReturnHoldRevisionAndOutboxAreAtomic(t *testing.T) {
	ctx, pool := returnTestPool(t)
	order, input := returnFixture()
	repo := NewReturnRepository(pool)
	service := careReturns.NewService(repo, order, nil)
	created, applied, err := service.Create(ctx, input)
	require.NoError(t, err)
	require.True(t, applied)
	proof, err := repo.HoldRevision(ctx, created.ID, 1)
	require.NoError(t, err)
	require.True(t, proof.Active)
	require.Equal(t, input.OrderID, proof.OrderID)
	_, _, err = service.Create(ctx, input)
	require.NoError(t, err)
	assertRowCount(t, ctx, pool, "return_hold_revisions", 1)
	assertRowCount(t, ctx, pool, "outbox_events", 1)
	_, err = pool.Exec(ctx, `UPDATE return_hold_revisions SET active=false WHERE case_id=$1`, created.ID)
	require.Error(t, err)
	_, err = repo.HoldRevision(ctx, created.ID, 999)
	require.ErrorIs(t, err, domain.ErrNotFound)
	// Only a synthetic future closed projection: no new close/refund API is implied.
	tx, err := pool.Begin(ctx)
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `UPDATE return_cases SET status='CLOSED',version=2 WHERE id=$1`, created.ID)
	require.NoError(t, err)
	require.NoError(t, recordReturnHold(ctx, tx, created.ID))
	require.NoError(t, tx.Commit(ctx))
	closed, err := repo.HoldRevision(ctx, created.ID, 2)
	require.NoError(t, err)
	require.False(t, closed.Active)
	proof, err = repo.HoldRevision(ctx, created.ID, 1)
	require.NoError(t, err)
	require.True(t, proof.Active)
	// A failure writing the outbox must roll back case + revision + idempotency.
	_, err = pool.Exec(ctx, `CREATE FUNCTION fail_hold_outbox() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'outbox unavailable'; END $$;
        CREATE TRIGGER fail_hold_outbox BEFORE INSERT ON outbox_events FOR EACH ROW EXECUTE FUNCTION fail_hold_outbox()`)
	require.NoError(t, err)
	input.OrderID = uuid.NewString()
	order.value.OrderID = input.OrderID
	input.IdempotencyKey = uuid.NewString()
	service = careReturns.NewService(repo, order, nil)
	_, _, err = service.Create(ctx, input)
	require.Error(t, err)
	assertRowCount(t, ctx, pool, "return_cases", 1)
	assertRowCount(t, ctx, pool, "return_hold_revisions", 2)
	assertRowCount(t, ctx, pool, "outbox_events", 2)
}

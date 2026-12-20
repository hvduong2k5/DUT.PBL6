package postgres

import (
	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	careReturns "github.com/omamx/care-service/internal/returns"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestReturnCompletedAndClosedApprovalKeepQuantityConsumed(t *testing.T) {
	for _, status := range []string{"COMPLETED", "CLOSED"} {
		t.Run(status, func(t *testing.T) {
			ctx, pool := returnTestPool(t)
			order, input := returnFixture()
			service := careReturns.NewService(NewReturnRepository(pool), order, nil)
			reviewed, action := approveReturn(t, ctx, service, input, true)
			// Decision persists before the intentionally unavailable reverse pickup.
			_, _, err := service.Action(ctx, action)
			require.ErrorIs(t, err, domain.ErrDependencyUnavailable)
			// Simulate a future verified terminal projection, not a production
			// lifecycle command. Even then a fresh key cannot return the item twice.
			_, err = pool.Exec(ctx, `UPDATE return_cases SET status=$2 WHERE id=$1`, reviewed.ID, status)
			require.NoError(t, err)
			input.IdempotencyKey = uuid.NewString()
			_, _, err = service.Create(ctx, input)
			require.ErrorIs(t, err, domain.ErrConflict)
		})
	}
}

func TestClosedRejectedReturnDoesNotConsumeQuantity(t *testing.T) {
	ctx, pool := returnTestPool(t)
	order, input := returnFixture()
	service := careReturns.NewService(NewReturnRepository(pool), order, nil)
	created, _, err := service.Create(ctx, input)
	require.NoError(t, err)
	// No approved decision exists: a rejected/closed request must not consume a
	// purchased item forever. This is a fixture projection, not a new close API.
	_, err = pool.Exec(ctx, `UPDATE return_cases SET status='CLOSED' WHERE id=$1`, created.ID)
	require.NoError(t, err)
	input.IdempotencyKey = uuid.NewString()
	_, applied, err := service.Create(ctx, input)
	require.NoError(t, err)
	require.True(t, applied)
}

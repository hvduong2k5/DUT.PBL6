package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	careReturns "github.com/omamx/care-service/internal/returns"
	"github.com/stretchr/testify/require"
)

// approvedRefund creates a decided no-return case, whose obligation is immediately APPROVED.
func approvedRefund(t *testing.T) (context.Context, *pgxpool.Pool, *ReturnRepository, careReturns.Case) {
	t.Helper()
	ctx, pool := returnTestPool(t)
	repo := NewReturnRepository(pool)
	order, input := returnFixture()
	service := careReturns.NewService(repo, order, nil)
	_, action := approveReturn(t, ctx, service, input, false)
	result, _, err := service.Action(ctx, action)
	require.NoError(t, err)
	return ctx, pool, repo, result
}

func TestClaimRefundWorkLeasesDueObligationsOnce(t *testing.T) {
	ctx, _, repo, value := approvedRefund(t)
	first, err := repo.ClaimRefundWork(ctx, 10)
	require.NoError(t, err)
	require.Len(t, first, 1)
	w := first[0]
	require.Equal(t, value.Decision.ID, w.DecisionID)
	require.Equal(t, "APPROVED", w.Status)
	require.EqualValues(t, 45000, w.Amount)
	require.Equal(t, "VND", w.Currency)
	require.NotEqual(t, uuid.Nil, w.LeaseID)
	second, err := repo.ClaimRefundWork(ctx, 10)
	require.NoError(t, err)
	require.Empty(t, second, "a leased obligation must not be claimed twice")
}

func TestCompleteRefundWorkMovesStatusWithHistoryAndFencesStaleLeases(t *testing.T) {
	ctx, pool, repo, value := approvedRefund(t)
	claimed, err := repo.ClaimRefundWork(ctx, 10)
	require.NoError(t, err)
	w := claimed[0]

	stale := w
	stale.LeaseID = uuid.New()
	require.Error(t, repo.CompleteRefundWork(ctx, stale, "REQUESTED", "", "", time.Second))

	require.NoError(t, repo.CompleteRefundWork(ctx, w, "REQUESTED", "", "", time.Hour))
	got := readObligation(t, ctx, pool, value.Decision.ID)
	require.Equal(t, "REQUESTED", got.Status)
	require.Equal(t, 2, got.Version)
	var requestedAt *time.Time
	require.NoError(t, pool.QueryRow(ctx, `SELECT requested_at FROM refund_obligations WHERE return_decision_id=$1`, value.Decision.ID).Scan(&requestedAt))
	require.NotNil(t, requestedAt)
	// The lease is gone, but the next poll is an hour away.
	again, err := repo.ClaimRefundWork(ctx, 10)
	require.NoError(t, err)
	require.Empty(t, again)

	_, err = pool.Exec(ctx, `UPDATE refund_obligations SET next_attempt_at=clock_timestamp() WHERE return_decision_id=$1`, value.Decision.ID)
	require.NoError(t, err)
	claimed, err = repo.ClaimRefundWork(ctx, 10)
	require.NoError(t, err)
	require.Len(t, claimed, 1)
	require.Equal(t, "REQUESTED", claimed[0].Status)
	require.NoError(t, repo.CompleteRefundWork(ctx, claimed[0], "SUCCEEDED", "order-refund-1", "", time.Second))
	var ref *string
	var completed *time.Time
	require.NoError(t, pool.QueryRow(ctx, `SELECT executor_reference,completed_at FROM refund_obligations WHERE return_decision_id=$1`, value.Decision.ID).Scan(&ref, &completed))
	require.Equal(t, "order-refund-1", *ref)
	require.NotNil(t, completed)
	require.Equal(t, []string{">APPROVED", "APPROVED>REQUESTED", "REQUESTED>SUCCEEDED"}, refundHistory(t, ctx, pool, value.Decision.ID))

	// A waiver has no inspection and stays outside the physical return reconciler.
	require.NoError(t, repo.CompleteInspectedRefunds(ctx))
	owned, err := repo.GetOwned(ctx, value.CustomerID, value.ID)
	require.NoError(t, err)
	require.Equal(t, value.Status, owned.Status)
	require.Equal(t, &careReturns.CustomerRefund{Status: "SUCCEEDED", Amount: 45000, Currency: "VND"}, owned.CustomerRefund)
	other, err := repo.GetOwned(ctx, uuid.New(), value.ID)
	require.Error(t, err)
	require.Nil(t, other.CustomerRefund)
	staff, err := repo.Get(ctx, value.ID)
	require.NoError(t, err)
	require.Nil(t, staff.CustomerRefund)

	// Terminal obligations are never claimed again and cannot be reopened.
	_, err = pool.Exec(ctx, `UPDATE refund_obligations SET next_attempt_at=clock_timestamp()`)
	require.NoError(t, err)
	done, err := repo.ClaimRefundWork(ctx, 10)
	require.NoError(t, err)
	require.Empty(t, done)
	require.Error(t, repo.CompleteRefundWork(ctx, claimed[0], "REQUESTED", "", "", time.Second))
}

func TestRetryRefundWorkBacksOffThenFailsPermanently(t *testing.T) {
	ctx, pool, repo, value := approvedRefund(t)
	claimed, err := repo.ClaimRefundWork(ctx, 10)
	require.NoError(t, err)
	require.NoError(t, repo.RetryRefundWork(ctx, claimed[0], false, "ORDER_UNREACHABLE"))
	got := readObligation(t, ctx, pool, value.Decision.ID)
	require.Equal(t, "APPROVED", got.Status)
	var attempts int
	var next time.Time
	require.NoError(t, pool.QueryRow(ctx, `SELECT attempts,next_attempt_at FROM refund_obligations WHERE return_decision_id=$1`, value.Decision.ID).Scan(&attempts, &next))
	require.Equal(t, 1, attempts)
	require.True(t, next.After(time.Now()))

	_, err = pool.Exec(ctx, `UPDATE refund_obligations SET next_attempt_at=clock_timestamp()`)
	require.NoError(t, err)
	claimed, err = repo.ClaimRefundWork(ctx, 10)
	require.NoError(t, err)
	require.NoError(t, repo.RetryRefundWork(ctx, claimed[0], true, "ORDER_REJECTED"))
	var failure *string
	require.NoError(t, pool.QueryRow(ctx, `SELECT failure_code FROM refund_obligations WHERE return_decision_id=$1`, value.Decision.ID).Scan(&failure))
	require.Equal(t, "FAILED", readObligation(t, ctx, pool, value.Decision.ID).Status)
	require.Equal(t, "ORDER_REJECTED", *failure)
}

func TestRetryRefundWorkExhaustsAfterEightAttempts(t *testing.T) {
	ctx, pool, repo, value := approvedRefund(t)
	for i := 0; i < 8; i++ {
		_, err := pool.Exec(ctx, `UPDATE refund_obligations SET next_attempt_at=clock_timestamp()`)
		require.NoError(t, err)
		claimed, err := repo.ClaimRefundWork(ctx, 10)
		require.NoError(t, err)
		require.Len(t, claimed, 1)
		require.NoError(t, repo.RetryRefundWork(ctx, claimed[0], false, "ORDER_UNREACHABLE"))
	}
	require.Equal(t, "FAILED", readObligation(t, ctx, pool, value.Decision.ID).Status)
}

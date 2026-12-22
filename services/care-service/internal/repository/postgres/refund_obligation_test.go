package postgres

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/inspection"
	careReturns "github.com/omamx/care-service/internal/returns"
	"github.com/stretchr/testify/require"
)

type obligationRow struct {
	Status, Currency, OrderID, PaymentRef string
	Amount, Ceiling                       int64
	Version                               int
}

func readObligation(t *testing.T, ctx context.Context, pool *pgxpool.Pool, decisionID uuid.UUID) obligationRow {
	t.Helper()
	var o obligationRow
	require.NoError(t, pool.QueryRow(ctx, `SELECT status,currency,order_id,original_payment_reference,approved_amount_minor,authoritative_ceiling_minor,version FROM refund_obligations WHERE return_decision_id=$1`, decisionID).
		Scan(&o.Status, &o.Currency, &o.OrderID, &o.PaymentRef, &o.Amount, &o.Ceiling, &o.Version))
	return o
}

func refundHistory(t *testing.T, ctx context.Context, pool *pgxpool.Pool, decisionID uuid.UUID) []string {
	t.Helper()
	rows, err := pool.Query(ctx, `SELECT COALESCE(h.from_status,'')||'>'||h.to_status FROM refund_status_history h JOIN refund_obligations o ON o.id=h.refund_obligation_id WHERE o.return_decision_id=$1 ORDER BY h.created_at,h.id`, decisionID)
	require.NoError(t, err)
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		require.NoError(t, rows.Scan(&s))
		out = append(out, s)
	}
	require.NoError(t, rows.Err())
	return out
}

func TestRefundObligationWaitsForExaminationWhenGoodsMustReturn(t *testing.T) {
	ctx, pool := returnTestPool(t)
	repo := NewReturnRepository(pool)
	order, input := returnFixture()
	service := careReturns.NewService(repo, order, nil)
	value, action := approveReturn(t, ctx, service, input, true)
	_, _, err := service.Action(ctx, action)
	require.ErrorIs(t, err, domain.ErrDependencyUnavailable)
	value, err = repo.Get(ctx, value.ID)
	require.NoError(t, err)
	decisionID := value.Decision.ID

	got := readObligation(t, ctx, pool, decisionID)
	require.Equal(t, "PENDING_APPROVAL", got.Status)
	require.Equal(t, int64(45000), got.Amount)
	require.Equal(t, "VND", got.Currency)
	require.Equal(t, value.OrderID, got.OrderID)
	require.NotEmpty(t, got.PaymentRef)
	require.Equal(t, []string{">PENDING_APPROVAL"}, refundHistory(t, ctx, pool, decisionID))

	value, err = repo.AttachReverseShipment(ctx, value.ID, decisionID, uuid.NewString(), value.UpdatedAt)
	require.NoError(t, err)
	event := examinationForCase(t, value)
	raw, err := json.Marshal(event)
	require.NoError(t, err)
	require.NoError(t, repo.ReceiveExamination(ctx, inspection.ExaminationTopic, 0, 1, []byte(event.Data.CaseID), raw))
	applied, err := repo.ProjectOneExamination(ctx)
	require.NoError(t, err)
	require.True(t, applied)

	got = readObligation(t, ctx, pool, decisionID)
	require.Equal(t, "APPROVED", got.Status)
	require.Equal(t, 2, got.Version)
	require.Equal(t, []string{">PENDING_APPROVAL", "PENDING_APPROVAL>APPROVED"}, refundHistory(t, ctx, pool, decisionID))
	var eventID string
	require.NoError(t, pool.QueryRow(ctx, `SELECT event_id FROM refund_status_history WHERE to_status='APPROVED'`).Scan(&eventID))
	require.Equal(t, event.ID, eventID)

	require.NoError(t, repo.CompleteInspectedRefunds(ctx))
	before, err := repo.Get(ctx, value.ID)
	require.NoError(t, err)
	require.Equal(t, "IN_FULFILLMENT", string(before.Status))
	jobs, err := repo.ClaimRefundWork(ctx, 1)
	require.NoError(t, err)
	require.Len(t, jobs, 1)
	require.NoError(t, repo.CompleteRefundWork(ctx, jobs[0], "SUCCEEDED", uuid.NewString(), "", time.Second))
	for range 2 {
		require.NoError(t, repo.CompleteInspectedRefunds(ctx))
	}
	done, err := repo.Get(ctx, value.ID)
	require.NoError(t, err)
	require.Equal(t, "COMPLETED", string(done.Status))
	require.Equal(t, before.Version+1, done.Version)
	var active bool
	require.NoError(t, pool.QueryRow(ctx, "SELECT active FROM return_hold_revisions WHERE case_id=$1 AND revision=$2", value.ID, done.Version).Scan(&active))
	require.False(t, active)
	var count int
	require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM return_status_history WHERE return_case_id=$1 AND to_status='COMPLETED'", value.ID).Scan(&count))
	require.Equal(t, 1, count)
}

func TestRefundObligationIsImmediatelyApprovedWithoutPhysicalReturn(t *testing.T) {
	ctx, pool := returnTestPool(t)
	repo := NewReturnRepository(pool)
	order, input := returnFixture()
	service := careReturns.NewService(repo, order, nil)
	_, action := approveReturn(t, ctx, service, input, false)
	result, _, err := service.Action(ctx, action)
	require.NoError(t, err)

	got := readObligation(t, ctx, pool, result.Decision.ID)
	require.Equal(t, "APPROVED", got.Status)
	require.Equal(t, int64(45000), got.Amount)
	require.Equal(t, []string{">APPROVED"}, refundHistory(t, ctx, pool, result.Decision.ID))

	// A replay of the same decision command must not create a second obligation.
	_, applied, err := service.Action(ctx, action)
	require.NoError(t, err)
	require.False(t, applied)
	assertRowCount(t, ctx, pool, "refund_obligations", 1)
}

func TestRejectedDecisionCreatesNoRefundPayment(t *testing.T) {
	ctx, pool := returnTestPool(t)
	repo := NewReturnRepository(pool)
	order, input := returnFixture()
	service := careReturns.NewService(repo, order, nil)
	_, action := approveReturn(t, ctx, service, input, false)
	action.Lines[0].ApprovedQuantity = 0
	action.Lines[0].ApprovedAmountMinor = 0
	result, _, err := service.Action(ctx, action)
	require.NoError(t, err)
	require.Equal(t, domain.ReturnCaseRejected, result.Status)
	require.Equal(t, "NOT_REQUIRED", readObligation(t, ctx, pool, result.Decision.ID).Status)
}

func TestUnclassifiedReturnDoesNotReleaseRefund(t *testing.T) {
	ctx, pool := returnTestPool(t)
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
	ev := examinationForCase(t, value)
	ev.Data.Lines[0].Intact = 0
	ev.Data.Lines[0].Undetermined = 1
	raw, err := json.Marshal(ev)
	require.NoError(t, err)
	require.NoError(t, repo.ReceiveExamination(ctx, inspection.ExaminationTopic, 0, 1, []byte(ev.Data.CaseID), raw))
	applied, err := repo.ProjectOneExamination(ctx)
	require.NoError(t, err)
	require.True(t, applied)
	require.Equal(t, "PENDING_APPROVAL", readObligation(t, ctx, pool, value.Decision.ID).Status)
	jobs, err := repo.ClaimRefundWork(ctx, 10)
	require.NoError(t, err)
	require.Empty(t, jobs)
}

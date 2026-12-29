package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/omamx/care-service/internal/domain"
)

// RefundStatus reads the obligation and its history for staff.
func (r *ReturnRepository) RefundStatus(ctx context.Context, caseID uuid.UUID) (domain.RefundObligationStatus, error) {
	var out domain.RefundObligationStatus
	err := r.pool.QueryRow(ctx, `SELECT return_case_id,return_decision_id,status,approved_amount_minor,currency,attempts,failure_code,executor_reference,requested_at,completed_at
FROM refund_obligations WHERE return_case_id=$1`, caseID).
		Scan(&out.CaseID, &out.DecisionID, &out.Status, &out.AmountMinor, &out.Currency, &out.Attempts, &out.FailureCode, &out.OrderRefundID, &out.RequestedAt, &out.CompletedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, domain.ErrNotFound
	}
	if err != nil {
		return out, err
	}
	rows, err := r.pool.Query(ctx, `SELECT COALESCE(h.from_status,''),h.to_status,h.created_at FROM refund_status_history h JOIN refund_obligations o ON o.id=h.refund_obligation_id WHERE o.return_case_id=$1 ORDER BY h.created_at,h.id`, caseID)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	out.History = []domain.RefundTransition{}
	for rows.Next() {
		var t domain.RefundTransition
		if err := rows.Scan(&t.From, &t.To, &t.CreatedAt); err != nil {
			return out, err
		}
		out.History = append(out.History, t)
	}
	return out, rows.Err()
}

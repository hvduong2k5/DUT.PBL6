package postgres

import (
	"context"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/omamx/care-service/internal/domain"
	"time"
)

func (r *ReturnRepository) IntakeCancellation(ctx context.Context, id uuid.UUID) (domain.ReturnIntakeCancellation, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	p := domain.ReturnIntakeCancellation{ContractVersion: "care-return-intake-cancellation.v1"}
	err := r.pool.QueryRow(ctx, `SELECT i.case_id,i.payload #>> '{Case,order_id}',i.customer_id,i.key_hash,i.request_hash,c.created_at
 FROM return_create_intents i JOIN return_intake_cancellations c ON c.case_id=i.case_id
 JOIN return_intake_fences f ON f.case_id=i.case_id AND f.state='CANCELLED'
 WHERE i.case_id=$1 AND NOT EXISTS(SELECT 1 FROM return_cases WHERE id=i.case_id)`, id).Scan(&p.CaseID, &p.OrderID, &p.CustomerID, &p.IdempotencyHash, &p.RequestHash, &p.CancelledAt)
	if err == pgx.ErrNoRows {
		return domain.ReturnIntakeCancellation{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.ReturnIntakeCancellation{}, err
	}
	order, e := uuid.Parse(p.OrderID)
	if e != nil || order == uuid.Nil || order.String() != p.OrderID || p.CustomerID == uuid.Nil {
		return domain.ReturnIntakeCancellation{}, domain.ErrConflict
	}
	// Care sends its retained key hash as the Order admission Idempotency-Key;
	// Order hashes that header once more. Bind the exact Order journal identity.
	p.IdempotencyHash = createIntentKey(p.IdempotencyHash)
	p.CancelledAt = p.CancelledAt.UTC()
	return p, nil
}

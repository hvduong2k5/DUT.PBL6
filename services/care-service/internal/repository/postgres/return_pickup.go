package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
)

type PickupLease struct {
	CaseID     uuid.UUID
	DecisionID uuid.UUID
	LeaseID    uuid.UUID
	Attempts   int
}

// Claim one job so network calls cannot consume another job's lease in a batch.
// Crashed attempts consume the same bounded budget as ordinary failures.
func (r *ReturnRepository) ClaimReturnPickups(ctx context.Context) ([]PickupLease, error) {
	rows, err := r.pool.Query(ctx, `WITH pick AS (
 SELECT case_id FROM return_pickup_jobs WHERE status='PENDING' AND next_attempt_at<=clock_timestamp()
 AND (lease_until IS NULL OR lease_until<=clock_timestamp()) ORDER BY next_attempt_at,case_id FOR UPDATE SKIP LOCKED LIMIT 1)
 UPDATE return_pickup_jobs j SET status=CASE WHEN attempts>=8 THEN 'REVIEW_REQUIRED' ELSE 'PENDING' END,
 version=version+1,attempts=LEAST(attempts+1,8),
 lease_id=CASE WHEN attempts>=8 THEN NULL ELSE $1::uuid END,
 lease_until=CASE WHEN attempts>=8 THEN NULL ELSE clock_timestamp()+interval '30 seconds' END,
 failure_code=CASE WHEN attempts>=8 THEN 'RETRY_EXHAUSTED' ELSE failure_code END,updated_at=clock_timestamp()
 FROM pick WHERE j.case_id=pick.case_id RETURNING j.case_id,j.decision_id,j.lease_id,j.attempts`, uuid.New())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []PickupLease{}
	for rows.Next() {
		var item PickupLease
		var token *uuid.UUID
		if err := rows.Scan(&item.CaseID, &item.DecisionID, &token, &item.Attempts); err != nil {
			return nil, err
		}
		if token != nil {
			item.LeaseID = *token
			result = append(result, item)
		}
	}
	return result, rows.Err()
}

// Successful attachment confirms the job in the same transaction as the case.
// Failure completion must never undo a concurrent synchronous confirmation.
func (r *ReturnRepository) FailReturnPickup(ctx context.Context, item PickupLease, conflict bool) error {
	delay := time.Duration(1<<min(max(item.Attempts, 1), 8)) * time.Second
	tag, err := r.pool.Exec(ctx, `UPDATE return_pickup_jobs SET
 status=CASE WHEN $3 OR attempts>=8 THEN 'REVIEW_REQUIRED' ELSE 'PENDING' END,
 version=version+1,lease_id=NULL,lease_until=NULL,
 next_attempt_at=clock_timestamp()+$4::double precision*interval '1 second',
 failure_code=CASE WHEN $3 THEN 'SHIPPING_CONFLICT' WHEN attempts>=8 THEN 'RETRY_EXHAUSTED' ELSE 'SHIPPING_UNAVAILABLE' END,
 updated_at=clock_timestamp() WHERE case_id=$1 AND lease_id=$2 AND status='PENDING'`, item.CaseID, item.LeaseID, conflict, delay.Seconds())
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return domain.ErrConflict
	}
	return nil
}

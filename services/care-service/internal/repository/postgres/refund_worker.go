package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/idgen"
)

// RefundWork is one leased obligation: APPROVED waits to be requested from
// Order, REQUESTED and PROCESSING wait for Order's state to change.
type RefundWork struct {
	ID, CaseID, DecisionID, LeaseID uuid.UUID
	OrderID, Status, Currency       string
	Amount                          int64
	Attempts                        int
}

const maxRefundAttempts = 8

// ClaimRefundWork leases due obligations for 30 seconds. Claiming does not
// consume the retry budget: polling a slow refund is expected, only failures count.
func (r *ReturnRepository) ClaimRefundWork(ctx context.Context, limit int) ([]RefundWork, error) {
	rows, err := r.pool.Query(ctx, `WITH pick AS (
 SELECT id FROM refund_obligations WHERE status IN ('APPROVED','REQUESTED','PROCESSING')
 AND next_attempt_at<=clock_timestamp() AND (lease_until IS NULL OR lease_until<=clock_timestamp())
 ORDER BY next_attempt_at,id FOR UPDATE SKIP LOCKED LIMIT $2)
 UPDATE refund_obligations o SET lease_id=$1,lease_until=clock_timestamp()+interval '30 seconds'
 FROM pick WHERE o.id=pick.id
 RETURNING o.id,o.return_case_id,o.return_decision_id,o.lease_id,o.order_id,o.status,o.currency,o.approved_amount_minor,o.attempts`, uuid.New(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RefundWork{}
	for rows.Next() {
		var w RefundWork
		if err := rows.Scan(&w.ID, &w.CaseID, &w.DecisionID, &w.LeaseID, &w.OrderID, &w.Status, &w.Currency, &w.Amount, &w.Attempts); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// CompleteRefundWork moves a leased obligation to its next status, or just
// reschedules it when the status is unchanged. Terminal states clear the lease
// and are never claimed again. A stale lease or status is a conflict.
func (r *ReturnRepository) CompleteRefundWork(ctx context.Context, w RefundWork, to, reference, failure string, next time.Duration) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `UPDATE refund_obligations SET status=$4::varchar,
 version=CASE WHEN status<>$4::varchar THEN version+1 ELSE version END,
 executor_reference=COALESCE(NULLIF($5,''),executor_reference),
 failure_code=COALESCE(NULLIF($6,''),failure_code),
 requested_at=CASE WHEN $4::varchar='REQUESTED' AND requested_at IS NULL THEN clock_timestamp() ELSE requested_at END,
 completed_at=CASE WHEN $4::varchar IN ('SUCCEEDED','FAILED') THEN clock_timestamp() ELSE completed_at END,
 attempts=0,lease_id=NULL,lease_until=NULL,
 next_attempt_at=clock_timestamp()+$7::double precision*interval '1 second',updated_at=clock_timestamp()
 WHERE id=$1 AND lease_id=$2 AND status=$3`, w.ID, w.LeaseID, w.Status, to, reference, failure, next.Seconds())
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return domain.ErrConflict
	}
	if to != w.Status {
		if err := insertRefundHistory(ctx, tx, w.ID, w.Status, to, "", nil, "Order refund request state changed", time.Now().UTC()); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// RetryRefundWork records a failed attempt. A permanent rejection, or the
// eighth failure, moves the obligation to FAILED for staff review.
func (r *ReturnRepository) RetryRefundWork(ctx context.Context, w RefundWork, permanent bool, code string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	attempts := w.Attempts + 1
	fail := permanent || attempts >= maxRefundAttempts
	delay := time.Duration(1<<min(attempts+1, 8)) * time.Second
	to := w.Status
	if fail {
		to = "FAILED"
	}
	tag, err := tx.Exec(ctx, `UPDATE refund_obligations SET status=$4::varchar,
 version=CASE WHEN $4::varchar<>status THEN version+1 ELSE version END,
 attempts=$5,failure_code=$6,lease_id=NULL,lease_until=NULL,
 completed_at=CASE WHEN $4::varchar='FAILED' THEN clock_timestamp() ELSE completed_at END,
 next_attempt_at=clock_timestamp()+$7::double precision*interval '1 second',updated_at=clock_timestamp()
 WHERE id=$1 AND lease_id=$2 AND status=$3`, w.ID, w.LeaseID, w.Status, to, attempts, code, delay.Seconds())
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return domain.ErrConflict
	}
	if fail {
		if err := insertRefundHistory(ctx, tx, w.ID, w.Status, "FAILED", "", nil, "Refund request failed: "+code, time.Now().UTC()); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// CompleteInspectedRefunds reconciles terminal refunds, including ones recorded
// before this worker started. Only an examination that released the obligation
// can satisfy the physical return. Never submit payment work from this path.
func (r *ReturnRepository) CompleteInspectedRefunds(ctx context.Context) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, `SELECT c.id,c.version,f.id
 FROM return_cases c
 JOIN return_decisions d ON d.return_case_id=c.id AND d.return_required
 JOIN refund_obligations f ON f.return_case_id=c.id AND f.return_decision_id=d.id AND f.order_id=c.order_id
 JOIN return_examination_observations e ON e.case_id=c.id AND e.decision_id=d.id
 WHERE c.requested_resolution='RETURN_AND_REFUND' AND c.status='IN_FULFILLMENT'
 AND d.outcome IN ('APPROVED','PARTIALLY_APPROVED') AND d.approved_total_minor=f.approved_amount_minor
 AND f.status='SUCCEEDED' AND f.approved_amount_minor>0 AND f.completed_at IS NOT NULL
 AND NULLIF(btrim(f.executor_reference),'') IS NOT NULL
 AND EXISTS (SELECT 1 FROM refund_status_history h WHERE h.refund_obligation_id=f.id
     AND h.from_status='PENDING_APPROVAL' AND h.to_status='APPROVED' AND h.event_id=e.event_id::text)
 ORDER BY f.completed_at,c.id LIMIT 10 FOR UPDATE OF c SKIP LOCKED`)
	if err != nil {
		return err
	}
	type inspected struct {
		CaseID     uuid.UUID
		Version    int
		Obligation uuid.UUID
	}
	cases, err := pgx.CollectRows(rows, pgx.RowToStructByPos[inspected])
	if err != nil {
		return err
	}
	const reason = "Order verified refund after Inventory examination"
	for _, item := range cases {
		tag, err := tx.Exec(ctx, `UPDATE return_cases SET status='COMPLETED', version=version+1, updated_at=clock_timestamp()
 WHERE id=$1 AND version=$2 AND status='IN_FULFILLMENT'`, item.CaseID, item.Version)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return domain.ErrConflict
		}
		if _, err = tx.Exec(ctx, `INSERT INTO return_status_history(id,return_case_id,from_status,to_status,actor_id,reason,created_at)
 VALUES($1,$2,'IN_FULFILLMENT','COMPLETED',$3,$4,clock_timestamp())`, idgen.New(), item.CaseID, uuid.Nil, reason); err != nil {
			return err
		}
		if err = writeReturnAudit(ctx, tx, uuid.Nil, "RETURN_REFUND_COMPLETED", item.CaseID, reason,
			map[string]any{"status": "IN_FULFILLMENT", "version": item.Version},
			map[string]any{"status": "COMPLETED", "version": item.Version + 1, "obligation_id": item.Obligation}, ""); err != nil {
			return err
		}
		if err = recordReturnHold(ctx, tx, item.CaseID); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

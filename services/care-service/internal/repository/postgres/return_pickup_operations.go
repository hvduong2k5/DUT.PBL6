package postgres

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/requestcontext"
)

func pickupStatus(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, id uuid.UUID) (domain.PickupRecoveryStatus, error) {
	var s domain.PickupRecoveryStatus
	err := q.QueryRow(ctx, `SELECT case_id,decision_id,status,version,attempts,next_attempt_at,failure_code,confirmed_at FROM return_pickup_jobs WHERE case_id=$1`, id).Scan(&s.CaseID, &s.DecisionID, &s.Status, &s.Revision, &s.Attempts, &s.NextAttemptAt, &s.FailureCode, &s.ConfirmedAt)
	if err == pgx.ErrNoRows {
		return s, domain.ErrNotFound
	}
	return s, err
}

// Read is employee-authorized by the handler; no raw snapshot or credentials leave SQL.
func (r *ReturnRepository) ReturnPickupStatus(ctx context.Context, id, actor uuid.UUID) (domain.PickupRecoveryStatus, error) {
	if id == uuid.Nil || actor == uuid.Nil {
		return domain.PickupRecoveryStatus{}, domain.ErrInvalidArgument
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return domain.PickupRecoveryStatus{}, err
	}
	defer tx.Rollback(ctx)
	s, err := pickupStatus(ctx, tx, id)
	if err != nil {
		return s, err
	}
	if err = writeReturnAudit(ctx, tx, actor, "RETURN_PICKUP_STATUS_VIEWED", id, "", nil, map[string]any{"status": s.Status, "revision": s.Revision}, requestcontext.RequestID(ctx)); err != nil {
		return domain.PickupRecoveryStatus{}, err
	}
	return s, tx.Commit(ctx)
}

// Only a reviewed terminal failure can resume. Lock case before job, matching
// attachment order; a competing confirmation/retry cannot be undone.
func (r *ReturnRepository) RetryReturnPickup(ctx context.Context, id, actor uuid.UUID, revision int, reason, key string) (domain.PickupRecoveryStatus, error) {
	reason = strings.TrimSpace(reason)
	if !validReleaseCommand(id, actor, reason, key) || revision < 1 || revision >= math.MaxInt32 {
		return domain.PickupRecoveryStatus{}, domain.ErrInvalidArgument
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return domain.PickupRecoveryStatus{}, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SET LOCAL statement_timeout='4s'`); err != nil {
		return domain.PickupRecoveryStatus{}, err
	}
	var caseStatus string
	if err = tx.QueryRow(ctx, `SELECT status FROM return_cases WHERE id=$1 FOR UPDATE`, id).Scan(&caseStatus); err == pgx.ErrNoRows {
		return domain.PickupRecoveryStatus{}, domain.ErrNotFound
	} else if err != nil {
		return domain.PickupRecoveryStatus{}, err
	}
	var locked uuid.UUID
	if err = tx.QueryRow(ctx, `SELECT case_id FROM return_pickup_jobs WHERE case_id=$1 FOR UPDATE`, id).Scan(&locked); err == pgx.ErrNoRows {
		return domain.PickupRecoveryStatus{}, domain.ErrNotFound
	} else if err != nil {
		return domain.PickupRecoveryStatus{}, err
	}
	s, err := pickupStatus(ctx, tx, id)
	if err != nil {
		return s, err
	}
	raw, _ := json.Marshal([]any{id, revision, reason})
	operation := "return.pickup.retry:" + id.String()
	hashedKey := createIntentKey(key)
	_, created, err := claimIdempotency(ctx, tx, actor, operation, hashedKey, createIntentKey(string(raw)), time.Now().Add(24*time.Hour))
	if err != nil {
		return domain.PickupRecoveryStatus{}, err
	}
	if created {
		if s.Status != "REVIEW_REQUIRED" || s.Revision != revision || (caseStatus != string(domain.ReturnCaseApproved) && caseStatus != string(domain.ReturnCasePartiallyApproved)) {
			return domain.PickupRecoveryStatus{}, domain.ErrConflict
		}
		// No new decision or shipment identity; only the worker budget is renewed.
		tag, err := tx.Exec(ctx, `UPDATE return_pickup_jobs SET status='PENDING',version=version+1,attempts=0,next_attempt_at=clock_timestamp(),lease_id=NULL,lease_until=NULL,failure_code=NULL,updated_at=clock_timestamp() WHERE case_id=$1 AND version=$2 AND status='REVIEW_REQUIRED'`, id, revision)
		if err != nil {
			return domain.PickupRecoveryStatus{}, err
		}
		if tag.RowsAffected() != 1 {
			return domain.PickupRecoveryStatus{}, domain.ErrConflict
		}
		if err = writeReturnAudit(ctx, tx, actor, "RETURN_PICKUP_RETRY", id, reason, map[string]any{"status": s.Status, "revision": s.Revision, "attempts": s.Attempts}, map[string]any{"status": "PENDING", "revision": revision + 1}, requestcontext.RequestID(ctx)); err != nil {
			return domain.PickupRecoveryStatus{}, err
		}
		if err = completeIdempotency(ctx, tx, actor, operation, hashedKey, id.String(), 202); err != nil {
			return domain.PickupRecoveryStatus{}, err
		}
	}
	s, err = pickupStatus(ctx, tx, id)
	if err != nil {
		return s, err
	}
	return s, tx.Commit(ctx)
}

package postgres

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/requestcontext"
	"strings"
	"time"
	"unicode/utf8"
)

type IntakeReleaseStatus = domain.IntakeReleaseStatus

type ReleaseLease struct {
	CaseID   uuid.UUID
	OrderID  string
	LeaseID  uuid.UUID
	Attempts int
}

func validReleaseCommand(id, actor uuid.UUID, reason, key string) bool {
	return id != uuid.Nil && actor != uuid.Nil && utf8.ValidString(reason) && !strings.ContainsRune(reason, 0) && len(reason) > 0 && utf8.RuneCountInString(reason) <= 2000 && len(key) >= 16 && len(key) <= 128 && strings.IndexFunc(key, func(c rune) bool { return c < 33 || c > 126 }) < 0
}

func releaseStatus(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, id uuid.UUID) (IntakeReleaseStatus, error) {
	var s IntakeReleaseStatus
	err := q.QueryRow(ctx, `SELECT case_id,status,version,attempts,next_attempt_at,failure_code,confirmed_at FROM return_intake_release_jobs WHERE case_id=$1`, id).Scan(&s.CaseID, &s.Status, &s.Revision, &s.Attempts, &s.NextAttemptAt, &s.FailureCode, &s.ConfirmedAt)
	if err == pgx.ErrNoRows {
		return s, domain.ErrNotFound
	}
	return s, err
}

func (r *ReturnRepository) IntakeReleaseStatus(ctx context.Context, id uuid.UUID) (IntakeReleaseStatus, error) {
	return releaseStatus(ctx, r.pool, id)
}

// The caller must first authorize an employee with GLOBAL VIEW and REVIEW.
// Fence, audit and durable job commit together; no remote effect runs in SQL.
func (r *ReturnRepository) RequestIntakeRelease(ctx context.Context, id, actor uuid.UUID, reason, key string) (IntakeReleaseStatus, error) {
	reason = strings.TrimSpace(reason)
	if !validReleaseCommand(id, actor, reason, key) {
		return IntakeReleaseStatus{}, domain.ErrInvalidArgument
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return IntakeReleaseStatus{}, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SET LOCAL statement_timeout='4s'`); err != nil {
		return IntakeReleaseStatus{}, err
	}
	if _, err = fenceReturnIntakeCancellation(ctx, tx, id, actor, reason, key); err != nil {
		return IntakeReleaseStatus{}, err
	}
	var order string
	if err = tx.QueryRow(ctx, `SELECT payload #>> '{Case,order_id}' FROM return_create_intents WHERE case_id=$1`, id).Scan(&order); err != nil {
		return IntakeReleaseStatus{}, err
	}
	parsed, e := uuid.Parse(order)
	if e != nil || parsed == uuid.Nil || parsed.String() != order {
		return IntakeReleaseStatus{}, domain.ErrConflict
	}
	if _, err = tx.Exec(ctx, `INSERT INTO return_intake_release_jobs(case_id,order_id) VALUES($1,$2) ON CONFLICT(case_id) DO NOTHING`, id, order); err != nil {
		return IntakeReleaseStatus{}, err
	}
	s, err := releaseStatus(ctx, tx, id)
	if err != nil {
		return s, err
	}
	return s, tx.Commit(ctx)
}

// Explicit operator retry: optimistic revision prevents replay after ordinary
// idempotency expiry from resetting attempts or reactivating a confirmed job.
func (r *ReturnRepository) RetryIntakeRelease(ctx context.Context, id, actor uuid.UUID, revision int, reason, key string) (IntakeReleaseStatus, error) {
	reason = strings.TrimSpace(reason)
	if !validReleaseCommand(id, actor, reason, key) || revision < 1 {
		return IntakeReleaseStatus{}, domain.ErrInvalidArgument
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return IntakeReleaseStatus{}, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SET LOCAL statement_timeout='4s'`); err != nil {
		return IntakeReleaseStatus{}, err
	}
	var locked uuid.UUID
	if err = tx.QueryRow(ctx, `SELECT case_id FROM return_intake_release_jobs WHERE case_id=$1 FOR UPDATE`, id).Scan(&locked); err == pgx.ErrNoRows {
		return IntakeReleaseStatus{}, domain.ErrNotFound
	} else if err != nil {
		return IntakeReleaseStatus{}, err
	}
	raw, _ := json.Marshal([]any{id, revision, reason})
	op := "return.intake.retry:" + id.String()
	storedKey := createIntentKey(key)
	_, created, err := claimIdempotency(ctx, tx, actor, op, storedKey, createIntentKey(string(raw)), time.Now().Add(24*time.Hour))
	if err != nil {
		return IntakeReleaseStatus{}, err
	}
	if created {
		tag, err := tx.Exec(ctx, `UPDATE return_intake_release_jobs SET status='PENDING',version=version+1,attempts=0,next_attempt_at=clock_timestamp(),lease_id=NULL,lease_until=NULL,failure_code=NULL,updated_at=clock_timestamp() WHERE case_id=$1 AND version=$2 AND status='REVIEW_REQUIRED'`, id, revision)
		if err != nil {
			return IntakeReleaseStatus{}, err
		}
		if tag.RowsAffected() != 1 {
			return IntakeReleaseStatus{}, domain.ErrConflict
		}
		if err = writeReturnAudit(ctx, tx, actor, "RETURN_INTAKE_RELEASE_RETRY", id, reason, map[string]any{"revision": revision}, map[string]any{"status": "PENDING"}, requestcontext.RequestID(ctx)); err != nil {
			return IntakeReleaseStatus{}, err
		}
		if err = completeIdempotency(ctx, tx, actor, op, storedKey, id.String(), 202); err != nil {
			return IntakeReleaseStatus{}, err
		}
	}
	s, err := releaseStatus(ctx, tx, id)
	if err != nil {
		return s, err
	}
	return s, tx.Commit(ctx)
}

func (r *ReturnRepository) ClaimIntakeReleases(ctx context.Context) ([]ReleaseLease, error) {
	lease := uuid.New()
	rows, err := r.pool.Query(ctx, `WITH pick AS(SELECT case_id FROM return_intake_release_jobs WHERE status='PENDING' AND next_attempt_at<=clock_timestamp() AND (lease_until IS NULL OR lease_until<=clock_timestamp()) ORDER BY next_attempt_at,case_id FOR UPDATE SKIP LOCKED LIMIT 1)
 UPDATE return_intake_release_jobs j SET status=CASE WHEN attempts>=8 THEN 'REVIEW_REQUIRED' ELSE 'PENDING' END,version=version+1,
 attempts=LEAST(attempts+1,8),lease_id=CASE WHEN attempts>=8 THEN NULL ELSE $1::uuid END,lease_until=CASE WHEN attempts>=8 THEN NULL ELSE clock_timestamp()+interval '30 seconds' END,
 failure_code=CASE WHEN attempts>=8 THEN 'RETRY_EXHAUSTED' ELSE failure_code END,updated_at=clock_timestamp()
 FROM pick WHERE j.case_id=pick.case_id RETURNING j.case_id,j.order_id::text,j.lease_id,j.attempts`, lease)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ReleaseLease{}
	for rows.Next() {
		var item ReleaseLease
		var token *uuid.UUID
		if err = rows.Scan(&item.CaseID, &item.OrderID, &token, &item.Attempts); err != nil {
			return nil, err
		}
		if token != nil {
			item.LeaseID = *token
			out = append(out, item)
		}
	}
	return out, rows.Err()
}

func (r *ReturnRepository) FinishIntakeRelease(ctx context.Context, item ReleaseLease, outcome string) error {
	if outcome != "CONFIRMED" && outcome != "RETRYABLE" && outcome != "CONFLICT" {
		return domain.ErrInvalidArgument
	}
	delay := time.Duration(1<<min(max(item.Attempts, 1), 8)) * time.Second
	tag, err := r.pool.Exec(ctx, `UPDATE return_intake_release_jobs SET status=CASE WHEN $3='CONFIRMED' THEN 'CONFIRMED' WHEN $3='CONFLICT' OR attempts>=8 THEN 'REVIEW_REQUIRED' ELSE 'PENDING' END,
 version=version+1,lease_id=NULL,lease_until=NULL,next_attempt_at=clock_timestamp()+$4::double precision * interval '1 second',
 confirmed_at=CASE WHEN $3='CONFIRMED' THEN clock_timestamp() ELSE NULL END,
 failure_code=CASE WHEN $3='CONFIRMED' THEN NULL WHEN $3='CONFLICT' THEN 'ORDER_CONFLICT' WHEN attempts>=8 THEN 'RETRY_EXHAUSTED' ELSE 'ORDER_UNAVAILABLE' END,updated_at=clock_timestamp()
 WHERE case_id=$1 AND lease_id=$2 AND status='PENDING'`, item.CaseID, item.LeaseID, outcome, delay.Seconds())
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return domain.ErrConflict
	}
	return nil
}

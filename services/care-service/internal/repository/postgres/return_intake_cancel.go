package postgres

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/requestcontext"
)

// FenceReturnIntakeCancellation is a persistence primitive, NOT an authorized
// staff command. An eventual entrypoint must verify staff identity/permission.
// It permanently prevents local creation only: it never releases an Order hold,
// replaces evidence, changes the frozen intent or emits a case closure proof.
// The caller must replay this exact actor/reason/key on uncertain commit.
func (r *ReturnRepository) FenceReturnIntakeCancellation(ctx context.Context, caseID, actor uuid.UUID, reason, key string) (bool, error) {
	reason = strings.TrimSpace(reason)
	if caseID == uuid.Nil || actor == uuid.Nil || !utf8.ValidString(reason) || strings.ContainsRune(reason, 0) || len(reason) == 0 || utf8.RuneCountInString(reason) > 2000 || len(key) < 16 || len(key) > 128 || strings.IndexFunc(key, func(c rune) bool { return c < 33 || c > 126 }) >= 0 {
		return false, domain.ErrInvalidArgument
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SET LOCAL statement_timeout='4s'`); err != nil {
		return false, err
	}
	applied, err := fenceReturnIntakeCancellation(ctx, tx, caseID, actor, reason, key)
	if err != nil {
		return false, err
	}
	if err = tx.Commit(ctx); err != nil {
		return false, err
	}
	return applied, nil
}

func fenceReturnIntakeCancellation(ctx context.Context, tx pgx.Tx, caseID, actor uuid.UUID, reason, key string) (bool, error) {
	var state string
	err := tx.QueryRow(ctx, `SELECT state FROM return_intake_fences WHERE case_id=$1 FOR UPDATE`, caseID).Scan(&state)
	if err == pgx.ErrNoRows {
		return false, domain.ErrNotFound
	}
	if err != nil {
		return false, err
	}
	if state == "CANCELLED" {
		var priorActor uuid.UUID
		var priorReason, priorKey string
		if err = tx.QueryRow(ctx, `SELECT actor_id,reason,key_hash FROM return_intake_cancellations WHERE case_id=$1`, caseID).Scan(&priorActor, &priorReason, &priorKey); err != nil {
			return false, err
		}
		if priorActor != actor || priorReason != reason || priorKey != createIntentKey(key) {
			return false, domain.ErrIdempotencyConflict
		}
		return false, nil
	}
	if state != "OPEN" {
		return false, domain.ErrConflict
	}
	var exists bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM return_cases WHERE id=$1)`, caseID).Scan(&exists); err != nil {
		return false, err
	}
	if exists {
		return false, domain.ErrConflict
	}
	if _, err = tx.Exec(ctx, `INSERT INTO return_intake_cancellations(case_id,actor_id,reason,key_hash) VALUES($1,$2,$3,$4)`, caseID, actor, reason, createIntentKey(key)); err != nil {
		return false, err
	}
	if err = writeReturnAudit(ctx, tx, actor, "RETURN_INTAKE_FENCED", caseID, reason, map[string]string{"local_intake": "OPEN"}, map[string]string{"local_intake": "CANCELLED", "order_admission": "NOT_QUERIED"}, requestcontext.RequestID(ctx)); err != nil {
		return false, err
	}
	return true, nil
}

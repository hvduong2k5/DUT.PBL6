package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/omamx/care-service/internal/domain"
)

func (r *ReturnRepository) EvidenceOwner(ctx context.Context, actorID, caseID, fileID uuid.UUID, requestID string) (uuid.UUID, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return uuid.Nil, err
	}
	defer tx.Rollback(ctx)
	var owner uuid.UUID
	err = tx.QueryRow(ctx, `SELECT c.customer_id FROM return_cases c
		JOIN return_evidence e ON e.return_case_id=c.id
		JOIN media_files f ON f.id=e.media_id AND f.owner_id=c.customer_id
		JOIN media_references m ON m.media_id=f.id AND m.aggregate_type='RETURN_CASE' AND m.aggregate_id=c.id
		WHERE c.id=$1 AND f.id=$2 AND f.purpose='RETURN_EVIDENCE' AND f.status='ATTACHED' AND f.scan_status='CLEAN'
		FOR SHARE OF c,e,f,m`, caseID, fileID).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, domain.ErrNotFound
	}
	if err != nil {
		return uuid.Nil, err
	}
	if err := writeReturnAudit(ctx, tx, actorID, "RETURN_EVIDENCE_ACCESS_AUTHORIZED", caseID, "Staff requested attached return evidence", nil, map[string]any{"file_id": fileID}, requestID); err != nil {
		return uuid.Nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, err
	}
	return owner, nil
}

package postgres

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/idgen"
	careReturns "github.com/omamx/care-service/internal/returns"
)

func (r *ReturnRepository) Supplement(ctx context.Context, record careReturns.SupplementRecord) (careReturns.Supplement, bool, error) {
	var result careReturns.Supplement
	_, applied, err := retryReturnTransaction(ctx, func() (careReturns.Case, bool, error) {
		var applied bool
		var err error
		result, applied, err = r.supplement(ctx, record)
		return careReturns.Case{}, applied, err
	})
	return result, applied, err
}

func (r *ReturnRepository) supplement(ctx context.Context, record careReturns.SupplementRecord) (careReturns.Supplement, bool, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return careReturns.Supplement{}, false, err
	}
	defer tx.Rollback(ctx)
	var status string
	var version int
	err = tx.QueryRow(ctx, `SELECT status,version FROM return_cases WHERE id=$1 AND customer_id=$2 FOR UPDATE`, record.CaseID, record.ActorID).Scan(&status, &version)
	if err == pgx.ErrNoRows {
		return careReturns.Supplement{}, false, domain.ErrNotFound
	}
	if err != nil {
		return careReturns.Supplement{}, false, err
	}
	operation := "return.supplement:" + record.CaseID.String()
	resourceID, applied, err := claimIdempotency(ctx, tx, record.ActorID, operation, record.IdempotencyKey, record.RequestHash, record.IdempotencyExpiry)
	if err != nil {
		return careReturns.Supplement{}, false, err
	}
	if !applied {
		var value careReturns.Supplement
		err = tx.QueryRow(ctx, `SELECT id,message,file_ids,created_at FROM return_supplements WHERE id=$1 AND return_case_id=$2 AND submitted_by=$3`, resourceID, record.CaseID, record.ActorID).Scan(&value.ID, &value.Message, &value.FileIDs, &value.CreatedAt)
		if err != nil {
			return careReturns.Supplement{}, false, err
		}
		value.CreatedAt = value.CreatedAt.UTC()
		return value, false, tx.Commit(ctx)
	}
	if status != string(domain.ReturnCaseNeedsInformation) || version != record.ExpectedVersion {
		return careReturns.Supplement{}, false, domain.ErrConflict
	}
	var evidenceCount int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM return_evidence WHERE return_case_id=$1`, record.CaseID).Scan(&evidenceCount); err != nil {
		return careReturns.Supplement{}, false, err
	}
	if evidenceCount+len(record.FileIDs) > 6 {
		return careReturns.Supplement{}, false, domain.ErrConflict
	}
	for _, fileID := range record.FileIDs {
		command, err := tx.Exec(ctx, `UPDATE media_files SET status='ATTACHED',attached_at=COALESCE(attached_at,$3),updated_at=$3,version=version+1 WHERE id=$1 AND owner_id=$2 AND purpose='RETURN_EVIDENCE' AND status='READY' AND scan_status='CLEAN' AND expires_at>$3`, fileID, record.ActorID, record.At)
		if err != nil {
			return careReturns.Supplement{}, false, err
		}
		if command.RowsAffected() != 1 {
			return careReturns.Supplement{}, false, domain.ErrMediaNotReady
		}
		if _, err := tx.Exec(ctx, `INSERT INTO return_evidence(id,return_case_id,media_id,submitted_by,created_at) VALUES($1,$2,$3,$4,$5)`, idgen.New(), record.CaseID, fileID, record.ActorID, record.At); err != nil {
			return careReturns.Supplement{}, false, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO media_references(id,media_id,aggregate_type,aggregate_id,created_by) VALUES($1,$2,'RETURN_CASE',$3,$4)`, idgen.New(), fileID, record.CaseID, record.ActorID); err != nil {
			return careReturns.Supplement{}, false, err
		}
	}
	files := record.FileIDs
	if files == nil {
		files = []uuid.UUID{}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO return_supplements(id,return_case_id,submitted_by,message,file_ids,created_at) VALUES($1,$2,$3,$4,$5,$6)`, record.ID, record.CaseID, record.ActorID, record.Message, files, record.At); err != nil {
		return careReturns.Supplement{}, false, err
	}
	if _, err := tx.Exec(ctx, `UPDATE return_cases SET status='REVIEWING',version=version+1,updated_at=$2 WHERE id=$1`, record.CaseID, record.At); err != nil {
		return careReturns.Supplement{}, false, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO return_status_history(id,return_case_id,from_status,to_status,actor_id,reason,created_at) VALUES($1,$2,'NEEDS_INFORMATION','REVIEWING',$3,'Customer supplied requested information',$4)`, idgen.New(), record.CaseID, record.ActorID, record.At); err != nil {
		return careReturns.Supplement{}, false, err
	}
	if err := writeReturnAudit(ctx, tx, record.ActorID, "RETURN_CASE_SUPPLEMENTED", record.CaseID, "Customer supplied requested information", map[string]any{"status": status, "version": version}, map[string]any{"status": "REVIEWING", "version": version + 1, "supplement_id": record.ID, "file_count": len(files)}, record.RequestID); err != nil {
		return careReturns.Supplement{}, false, err
	}
	if err := completeIdempotency(ctx, tx, record.ActorID, operation, record.IdempotencyKey, record.ID.String(), 201); err != nil {
		return careReturns.Supplement{}, false, err
	}
	if err := recordReturnHold(ctx, tx, record.CaseID); err != nil {
		return careReturns.Supplement{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return careReturns.Supplement{}, false, fmt.Errorf("commit return supplement: %w", err)
	}
	return careReturns.Supplement{ID: record.ID, Message: record.Message, FileIDs: files, CreatedAt: record.At}, true, nil
}

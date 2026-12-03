package postgres

import (
	"context"
	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"time"
)

func (r *ReturnRepository) AuditInspectionRequest(ctx context.Context, actor, caseID, decisionID uuid.UUID, register bool, requestID string) error {
	action := "RETURN_INSPECTION_REQUEST_READ"
	if register {
		action = "RETURN_INSPECTION_REQUEST_ATTEMPT"
	}
	return r.auditInspectionAccess(ctx, actor, caseID, decisionID, action, requestID)
}

func (r *ReturnRepository) AuditReturnCustody(ctx context.Context, actor, caseID, decisionID uuid.UUID, requestID string) error {
	return r.auditInspectionAccess(ctx, actor, caseID, decisionID, "RETURN_GOODS_CUSTODY_READ", requestID)
}

func (r *ReturnRepository) auditInspectionAccess(ctx context.Context, actor, caseID, decisionID uuid.UUID, action, requestID string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, e := r.pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	var valid bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM return_decisions d JOIN return_cases c ON c.id=d.return_case_id WHERE d.id=$1 AND c.id=$2 AND d.return_required AND d.outcome IN ('APPROVED','PARTIALLY_APPROVED') AND c.status IN ('APPROVED','PARTIALLY_APPROVED','IN_FULFILLMENT'))`, decisionID, caseID).Scan(&valid); e != nil {
		return e
	}
	if !valid {
		return domain.ErrConflict
	}
	note := "Inspection registration access"
	if action == "RETURN_GOODS_CUSTODY_READ" {
		note = "Inventory custody access"
	}
	if e = writeReturnAudit(ctx, tx, actor, action, caseID, note, nil, map[string]any{"decision_id": decisionID}, requestID); e != nil {
		return e
	}
	return tx.Commit(ctx)
}

package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/inspection"
	careReturns "github.com/omamx/care-service/internal/returns"
)

// The current case/decision/shipment, retained evidence validation and access audit
// share a transaction. Never disclose data when audit acknowledgement is uncertain.
func (r *ReturnRepository) ReadReturnExamination(parent context.Context, actor, caseID uuid.UUID, requestID string) (careReturns.ExaminationProjection, error) {
	empty := careReturns.ExaminationProjection{}
	if actor == uuid.Nil {
		return empty, domain.ErrForbidden
	}
	ctx, cancel := context.WithTimeout(parent, 8*time.Second)
	defer cancel()
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return empty, domain.ErrDependencyUnavailable
	}
	defer tx.Rollback(ctx)
	var id uuid.UUID
	err = tx.QueryRow(ctx, `SELECT id FROM return_cases WHERE id=$1 FOR UPDATE`, caseID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return empty, domain.ErrNotFound
	}
	if err != nil {
		return empty, domain.ErrDependencyUnavailable
	}
	value, err := getReturnCase(ctx, tx, caseID, nil)
	if err != nil {
		return empty, domain.ErrDependencyUnavailable
	}
	value.ReverseShipmentID = ""
	if value.Decision != nil {
		err = tx.QueryRow(ctx, `SELECT COALESCE(reverse_shipment_id,'') FROM returned_goods_tracking WHERE return_case_id=$1 AND return_decision_id=$2 FOR UPDATE`, caseID, value.Decision.ID).Scan(&value.ReverseShipmentID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return empty, domain.ErrDependencyUnavailable
		}
	}
	scope, err := careReturns.ApprovedInspectionScope(value)
	if err != nil {
		return empty, err
	}
	canonical, err := scope.Canonical()
	if err != nil {
		return empty, domain.ErrDependencyUnavailable
	}
	out := careReturns.ExaminationProjection{Version: "care-return-examination-projection.v1", Scope: scope, ScopeHash: inspection.Digest(canonical)}
	var raw, inboxRaw []byte
	var eventID, hash, status, inspectionID, receiptID, request string
	var recorded time.Time
	err = tx.QueryRow(ctx, `SELECT o.payload,o.event_id::text,o.inspection_id::text,o.receipt_id::text,o.request_id::text,o.recorded_at,i.payload_hash,i.payload,i.status FROM return_examination_observations o JOIN return_examination_inbox i ON i.event_id=o.event_id WHERE o.case_id=$1 AND o.decision_id=$2`, caseID, value.Decision.ID).Scan(&raw, &eventID, &inspectionID, &receiptID, &request, &recorded, &hash, &inboxRaw, &status)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return empty, domain.ErrDependencyUnavailable
	}
	if err == nil {
		event, canonical, e := inspection.DecodeExamination(raw)
		_, inboxCanonical, inboxErr := inspection.DecodeExamination(inboxRaw)
		if e != nil || inboxErr != nil || status != "APPLIED" || inspection.Digest(canonical) != hash || inspection.Digest(inboxCanonical) != hash || event.ID != eventID || event.Data.InspectionID != inspectionID || event.Data.ReceiptID != receiptID || event.Data.RequestID != request || !event.Time.Truncate(time.Microsecond).Equal(recorded) || event.Time.Before(value.Decision.DecidedAt) || !event.Within(scope) {
			return empty, domain.ErrDependencyUnavailable
		}
		d := event.Data
		out.Observation = &careReturns.ExaminationObservation{InspectionID: d.InspectionID, RequestID: d.RequestID, ReceiptID: d.ReceiptID, WarehouseID: d.WarehouseID, Status: d.Status, Disposition: d.Disposition, Revision: d.Revision, RecordedAt: event.Time, Lines: d.Lines}
	}
	if err = writeReturnAudit(ctx, tx, actor, "RETURN_EXAMINATION_READ", caseID, "Retained Inventory examination access", nil, map[string]any{"decision_id": value.Decision.ID, "observation_present": out.Observation != nil}, requestID); err != nil {
		return empty, domain.ErrDependencyUnavailable
	}
	if tx.Commit(ctx) != nil {
		return empty, domain.ErrDependencyUnavailable
	}
	return out, nil
}

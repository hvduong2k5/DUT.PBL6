package returninspection

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"dut-pbl6/inventory-service/internal/application/audit"
	"dut-pbl6/inventory-service/internal/domain/entity"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

func disposalAccess(ctx context.Context, tx *sql.Tx, request, warehouse, actor, action, trace string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO inventory_return_disposal_access(audit_id,request_id,warehouse_id,actor_id,action,trace_id) VALUES($1,$2,$3,$4,$5,$6)`, uuid.NewString(), request, warehouse, actor, action, trace)
	return err
}
func disposalSource(ctx context.Context, tx *sql.Tx, request, warehouse string) (GoodsReceipt, *Examination, error) {
	g, err := examinationCustody(ctx, tx, request, warehouse)
	if errors.Is(err, ErrConflict) {
		return g, nil, ErrDisposalState
	}
	if err != nil {
		return g, nil, err
	}
	e, _, _, err := retainedExamination(ctx, tx, request, warehouse, g)
	if err != nil {
		return g, nil, err
	}
	if e == nil {
		return g, nil, ErrDisposalState
	}
	return g, e, nil
}
func disposalLatest(ctx context.Context, tx *sql.Tx, inspection string) (*DisposalPlan, error) {
	var p DisposalPlan
	var raw []byte
	err := tx.QueryRowContext(ctx, `SELECT p.proposal_id::text,p.revision,p.lines,p.reason,
    CASE WHEN f.proposal_id IS NOT NULL THEN 'COMPLETED' WHEN d.approved THEN 'APPROVED_PENDING_EXECUTION' WHEN d.approved=false THEN 'REJECTED' ELSE 'PENDING_APPROVAL' END
    FROM inventory_return_disposal_proposals p LEFT JOIN inventory_return_disposal_decisions d USING(proposal_id)
    LEFT JOIN inventory_return_disposal_completions f USING(proposal_id) WHERE p.inspection_id=$1 ORDER BY p.revision DESC LIMIT 1`, inspection).Scan(&p.ID, &p.Revision, &raw, &p.Reason, &p.Status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if json.Unmarshal(raw, &p.Lines) != nil || !disposalReason(p.Reason) {
		return nil, errors.New("invalid retained disposal plan")
	}
	if _, err = canonicalDisposalLines(p.Lines); err != nil {
		return nil, errors.New("invalid retained disposal quantities")
	}
	return &p, nil
}
func disposalRemaining(ctx context.Context, tx *sql.Tx, g GoodsReceipt, inspection string) ([]DisposalLine, error) {
	rows, err := tx.QueryContext(ctx, `SELECT l->>'case_line_id',sum((l->>'quantity')::bigint)
    FROM inventory_return_disposal_proposals p JOIN inventory_return_disposal_completions f USING(proposal_id)
    CROSS JOIN LATERAL jsonb_array_elements(p.lines) l WHERE p.inspection_id=$1 GROUP BY l->>'case_line_id'`, inspection)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	disposed := map[string]int64{}
	for rows.Next() {
		var id string
		var n int64
		if err = rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		disposed[id] = n
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	result := make([]DisposalLine, 0, len(g.Lines))
	for _, line := range g.Lines {
		n := disposed[line.CaseLineID]
		delete(disposed, line.CaseLineID)
		if n < 0 || n > int64(line.Quantity) {
			return nil, errors.New("invalid retained disposal totals")
		}
		result = append(result, DisposalLine{line.CaseLineID, line.Quantity - int32(n)})
	}
	if len(disposed) > 0 {
		return nil, errors.New("foreign retained disposal line")
	}
	return result, nil
}
func (s Store) DisposalRead(ctx context.Context, request, warehouse, actor, trace string) (DisposalContext, error) {
	if !UUID(request) || !UUID(warehouse) || !UUID(actor) || !UUID(trace) {
		return DisposalContext{}, ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return DisposalContext{}, err
	}
	defer tx.Rollback()
	g, e, err := disposalSource(ctx, tx, request, warehouse)
	if err != nil {
		return DisposalContext{}, err
	}
	p, err := disposalLatest(ctx, tx, e.ID)
	if err != nil {
		return DisposalContext{}, err
	}
	remaining, err := disposalRemaining(ctx, tx, g, e.ID)
	if err != nil {
		return DisposalContext{}, err
	}
	out := DisposalContext{Version: "inventory-return-disposal-context.v1", RequestID: request, WarehouseID: warehouse, InspectionID: e.ID, Remaining: remaining, Latest: p}
	if p != nil {
		out.Revision = p.Revision
	}
	if err = disposalAccess(ctx, tx, request, warehouse, actor, "READ", trace); err != nil {
		return DisposalContext{}, err
	}
	if err = tx.Commit(); err != nil {
		return DisposalContext{}, err
	}
	return out, nil
}
func (s Store) ProposeDisposal(ctx context.Context, request, warehouse, actor, key, trace string, c DisposalProposalCommand) (DisposalCommandReceipt, bool, error) {
	raw, err := c.canonical()
	if err != nil {
		return DisposalCommandReceipt{}, false, err
	}
	// Work on a fresh sorted slice; do not mutate the caller's input.
	var normalized DisposalProposalCommand
	if json.Unmarshal(raw, &normalized) != nil {
		return DisposalCommandReceipt{}, false, ErrInvalid
	}
	return s.disposalWrite(ctx, request, warehouse, actor, key, trace, "PROPOSE", "", raw, normalized, DisposalDecisionCommand{}, DisposalCompletionCommand{})
}
func (s Store) DecideDisposal(ctx context.Context, request, warehouse, actor, key, trace, proposal string, c DisposalDecisionCommand) (DisposalCommandReceipt, bool, error) {
	raw, err := c.canonical()
	if err != nil || !UUID(proposal) {
		return DisposalCommandReceipt{}, false, ErrInvalid
	}
	action := "REJECT"
	if c.Approved {
		action = "APPROVE"
	}
	return s.disposalWrite(ctx, request, warehouse, actor, key, trace, action, proposal, raw, DisposalProposalCommand{}, c, DisposalCompletionCommand{})
}

// CompleteDisposal records the approved physical act. Only the original proposer may
// attest it. The immutable peer-safe result commits in the same transaction.
func (s Store) CompleteDisposal(ctx context.Context, request, warehouse, actor, key, trace, proposal string, c DisposalCompletionCommand) (DisposalCommandReceipt, bool, error) {
	raw, err := c.canonical()
	if err != nil || !UUID(proposal) {
		return DisposalCommandReceipt{}, false, ErrInvalid
	}
	var normalized DisposalCompletionCommand
	if json.Unmarshal(raw, &normalized) != nil {
		return DisposalCommandReceipt{}, false, ErrInvalid
	}
	return s.disposalWrite(ctx, request, warehouse, actor, key, trace, "COMPLETE", proposal, raw, DisposalProposalCommand{}, DisposalDecisionCommand{}, normalized)
}
func (s Store) disposalWrite(ctx context.Context, request, warehouse, actor, key, trace, action, target string, raw []byte, proposal DisposalProposalCommand, decision DisposalDecisionCommand, completion DisposalCompletionCommand) (out DisposalCommandReceipt, created bool, err error) {
	if !UUID(request) || !UUID(warehouse) || !UUID(actor) || !UUID(trace) || !Key(key) || strings.Contains(key, ",") {
		return out, false, ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return out, false, err
	}
	defer tx.Rollback()
	// Fixed lock order: actor/key namespace, then custody request. Cross-target key
	// reuse cannot slip through the unique constraint as an accidental 503.
	keyHash := Digest([]byte(key))
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,2044))`, actor+":"+keyHash); err != nil {
		return out, false, err
	}
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,2043))`, request); err != nil {
		return out, false, err
	}
	g, e, err := disposalSource(ctx, tx, request, warehouse)
	if err != nil {
		return out, false, err
	}
	hash := disposalHash(request, warehouse, actor, action, target, raw)
	var oldHash string
	err = tx.QueryRowContext(ctx, `SELECT command_id::text,command_hash FROM inventory_return_disposal_commands WHERE actor_id=$1 AND key_hash=$2`, actor, keyHash).Scan(&out.CommandID, &oldHash)
	if err == nil {
		if oldHash != hash {
			return out, false, ErrConflict
		}
		// Frozen action receipt, not a response rebuilt from mutable latest state.
		err = tx.QueryRowContext(ctx, `SELECT c.request_id::text,c.warehouse_id::text,p.inspection_id::text,p.proposal_id::text,p.revision,c.action,c.created_at
        FROM inventory_return_disposal_commands c JOIN inventory_return_disposal_proposals p ON p.command_id=c.command_id
        WHERE c.command_id=$1 AND c.action='PROPOSE'
        UNION ALL
        SELECT c.request_id::text,c.warehouse_id::text,p.inspection_id::text,p.proposal_id::text,p.revision,c.action,c.created_at
        FROM inventory_return_disposal_commands c JOIN inventory_return_disposal_decisions d ON d.command_id=c.command_id
        JOIN inventory_return_disposal_proposals p USING(proposal_id) WHERE c.command_id=$1 AND c.action IN ('APPROVE','REJECT')
        UNION ALL
        SELECT c.request_id::text,c.warehouse_id::text,p.inspection_id::text,p.proposal_id::text,p.revision,c.action,c.created_at
        FROM inventory_return_disposal_commands c JOIN inventory_return_disposal_completions f ON f.command_id=c.command_id
        JOIN inventory_return_disposal_proposals p USING(proposal_id) WHERE c.command_id=$1 AND c.action='COMPLETE'`, out.CommandID).Scan(&out.RequestID, &out.WarehouseID, &out.InspectionID, &out.ProposalID, &out.Revision, &out.Action, &out.RecordedAt)
		if err != nil {
			return out, false, err
		}
		if out.RequestID != request || out.WarehouseID != warehouse || out.InspectionID != e.ID || out.Action != action || target != "" && out.ProposalID != target {
			return out, false, errors.New("invalid disposal replay binding")
		}
		out.Version = "inventory-return-disposal-command.v1"
		out.RecordedAt = out.RecordedAt.UTC()
		if err = disposalAccess(ctx, tx, request, warehouse, actor, "REPLAY", trace); err != nil {
			return out, false, err
		}
		if err = tx.Commit(); err != nil {
			return out, false, err
		}
		return out, false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return out, false, err
	}
	latest, err := disposalLatest(ctx, tx, e.ID)
	if err != nil {
		return out, false, err
	}
	var revision int32
	if latest != nil {
		revision = latest.Revision
	}
	if action == "PROPOSE" {
		if proposal.InspectionID != e.ID || proposal.ExpectedRevision != revision || latest != nil && latest.Status != "REJECTED" && latest.Status != "COMPLETED" {
			return out, false, ErrDisposalState
		}
		remaining, err := disposalRemaining(ctx, tx, g, e.ID)
		if err != nil {
			return out, false, err
		}
		if len(remaining) != len(proposal.Lines) {
			return out, false, ErrDisposalState
		}
		counts := map[string]int32{}
		for _, l := range remaining {
			counts[l.CaseLineID] = l.Quantity
		}
		for _, l := range proposal.Lines {
			n, ok := counts[l.CaseLineID]
			if !ok || l.Quantity > n {
				return out, false, ErrDisposalState
			}
		}
		target = uuid.NewString()
		revision++
	} else {
		var maker string
		err = tx.QueryRowContext(ctx, `SELECT c.actor_id::text FROM inventory_return_disposal_proposals p JOIN inventory_return_disposal_commands c USING(command_id) WHERE p.proposal_id=$1 AND p.inspection_id=$2 AND c.request_id=$3 AND c.warehouse_id=$4`, target, e.ID, request, warehouse).Scan(&maker)
		if errors.Is(err, sql.ErrNoRows) {
			return out, false, ErrNotFound
		}
		if err != nil {
			return out, false, err
		}
		if action == "COMPLETE" {
			if maker != actor {
				return out, false, ErrGoodsForbidden
			}
			if latest == nil || latest.ID != target || completion.ExpectedRevision != revision || latest.Status != "APPROVED_PENDING_EXECUTION" {
				return out, false, ErrDisposalState
			}
		} else {
			if maker == actor {
				return out, false, ErrGoodsForbidden
			}
			if latest == nil || latest.ID != target || decision.ExpectedRevision != revision || latest.Status != "PENDING_APPROVAL" {
				return out, false, ErrDisposalState
			}
		}
	}
	out = DisposalCommandReceipt{Version: "inventory-return-disposal-command.v1", CommandID: uuid.NewString(), RequestID: request, WarehouseID: warehouse, InspectionID: e.ID, ProposalID: target, Revision: revision, Action: action}
	err = tx.QueryRowContext(ctx, `INSERT INTO inventory_return_disposal_commands(command_id,request_id,warehouse_id,actor_id,action,key_hash,command_hash) VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING created_at`, out.CommandID, request, warehouse, actor, action, keyHash, hash).Scan(&out.RecordedAt)
	if err != nil {
		return out, false, err
	}
	if action == "PROPOSE" {
		lines, _ := json.Marshal(proposal.Lines)
		_, err = tx.ExecContext(ctx, `INSERT INTO inventory_return_disposal_proposals(proposal_id,command_id,inspection_id,revision,lines,reason) VALUES($1,$2,$3,$4,$5,$6)`, target, out.CommandID, e.ID, revision, string(lines), proposal.Reason)
	} else if action == "COMPLETE" {
		err = s.recordDisposalCompletion(ctx, tx, out, completion, g, e, latest)
	} else {
		_, err = tx.ExecContext(ctx, `INSERT INTO inventory_return_disposal_decisions(decision_id,command_id,proposal_id,approved,reason) VALUES($1,$2,$3,$4,$5)`, uuid.NewString(), out.CommandID, target, decision.Approved, decision.Reason)
	}
	if err != nil {
		var pg *pq.Error
		if errors.As(err, &pg) && (pg.Code == "23505" || pg.Code == "P0001") {
			return out, false, ErrDisposalState
		}
		return out, false, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO inventory_return_disposal_audit(audit_id,command_id,trace_id) VALUES($1,$2,$3)`, uuid.NewString(), out.CommandID, trace); err != nil {
		return out, false, err
	}
	// Export the sensitive disposal command to the Audit Plane in the same transaction.
	details := map[string]any{
		"command_id":    out.CommandID,
		"request_id":    request,
		"warehouse_id":  warehouse,
		"inspection_id": e.ID,
		"proposal_id":   out.ProposalID,
		"revision":      out.Revision,
		"disposal_action": action,
	}
	switch action {
	case "PROPOSE":
		details["line_count"] = len(proposal.Lines)
	case "COMPLETE":
		details["plan_revision"] = latest.Revision
		details["plan_line_count"] = len(latest.Lines)
	default:
		details["approved"] = decision.Approved
	}
	if err = audit.Record(ctx, tx, entity.AuditEntry{
		EntityType: "RETURN_DISPOSAL_PROPOSAL",
		EntityID:   out.ProposalID,
		ActorID:    actor,
		ActorRole:  "STAFF",
		Action:     "RETURN_DISPOSAL_" + action,
		Outcome:    "SUCCESS",
		RequestID:  request,
		Details:    details,
	}); err != nil {
		return out, false, err
	}
	if err = tx.Commit(); err != nil {
		return out, false, err
	}
	out.RecordedAt = out.RecordedAt.UTC()
	return out, true, nil
}

func (s Store) recordDisposalCompletion(ctx context.Context, tx *sql.Tx, out DisposalCommandReceipt, c DisposalCompletionCommand, g GoodsReceipt, e *Examination, plan *DisposalPlan) error {
	completion := uuid.NewString()
	var recorded time.Time
	if err := tx.QueryRowContext(ctx, `INSERT INTO inventory_return_disposal_completions(completion_id,command_id,proposal_id,record_reference,reason,occurred_at) VALUES($1,$2,$3,$4,$5,$6) RETURNING recorded_at`,
		completion, out.CommandID, out.ProposalID, c.RecordReference, c.Reason, c.OccurredAt).Scan(&recorded); err != nil {
		return err
	}
	eventID := uuid.NewString()
	trace := examinationTraceparent(ctx)
	event := DisposalEvent{"1.0", eventID, "urn:omama:inventory-service", DisposalEventType, e.CaseID, recorded.UTC(), "application/json", uuid.NewString(), trace,
		DisposalEventData{e.ID, out.ProposalID, e.RequestID, e.ReceiptID, e.CaseID, e.DecisionID, e.DecisionVersion, e.OrderID, e.ScopeHash, e.WarehouseID, plan.Revision, append([]DisposalLine(nil), plan.Lines...), c.OccurredAt.UTC()}}
	raw, err := json.Marshal(event)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO inventory_return_disposal_results(event_id,completion_id,inspection_id,payload) VALUES($1,$2,$3,$4)`, eventID, completion, e.ID, string(raw)); err != nil {
		return err
	}
	// Enroll transport in the same transaction; a separate default-off worker sends it.
	_, err = tx.ExecContext(ctx, `INSERT INTO inventory_return_disposal_deliveries(event_id) VALUES($1)`, eventID)
	return err
}

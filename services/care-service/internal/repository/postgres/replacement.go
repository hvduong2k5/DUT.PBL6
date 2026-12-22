package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/idgen"
	"github.com/omamx/care-service/internal/returns"
)

// Only pre-provisioned QA units can enter this queue. Customer contact
// details and the quarantined item never enter the replacement ledger.
func (r *ReturnRepository) ReplacementQueue(ctx context.Context, wh uuid.UUID) ([]returns.Replacement, error) {
	rows, err := r.pool.Query(ctx, `SELECT u.case_id,c.code,u.sku,
 CASE WHEN p.action IS NULL THEN 'PACK' ELSE 'DISPATCH' END
 FROM qa_replacement_units u JOIN return_cases c ON c.id=u.case_id
 JOIN return_examination_observations o ON o.case_id=c.id AND o.decision_id=u.decision_id
 LEFT JOIN qa_replacement_events p ON p.case_id=c.id AND p.action='PACK'
 WHERE u.warehouse_id=$1 AND o.payload->'data'->>'warehouse_id'=$1::uuid::text
 AND c.status='IN_FULFILLMENT' AND c.requested_resolution='EXCHANGE_SAME_SKU'
 AND ((p.action IS NULL AND u.available=1) OR (p.action IS NOT NULL AND u.available=0))
 AND NOT EXISTS (SELECT FROM qa_replacement_events e WHERE e.case_id=c.id AND e.action='DISPATCH')
 ORDER BY c.created_at,c.id LIMIT 50`, wh)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[returns.Replacement])
}

func (r *ReturnRepository) Replacement(ctx context.Context, id, actor, wh, key uuid.UUID, action, requestID string) error {
	if id == uuid.Nil || actor == uuid.Nil || key == uuid.Nil {
		return domain.ErrInvalidArgument
	}
	owner := action == "CONFIRM"
	if owner != (wh == uuid.Nil) || (!owner && action != "PACK" && action != "DISPATCH") {
		return domain.ErrForbidden
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var decision, warehouse uuid.UUID
	var sku string
	var available int
	err = tx.QueryRow(ctx, `SELECT u.decision_id,u.warehouse_id,u.sku,u.available
 FROM return_cases c JOIN qa_replacement_units u ON u.case_id=c.id
 JOIN return_examination_observations o ON o.case_id=c.id AND o.decision_id=u.decision_id
 JOIN refund_obligations f ON f.return_case_id=c.id AND f.return_decision_id=u.decision_id
 WHERE c.id=$1 AND c.requested_resolution='EXCHANGE_SAME_SKU'
 AND f.status='NOT_REQUIRED' AND o.payload->'data'->>'warehouse_id'=u.warehouse_id::text
 AND CASE WHEN $2 THEN c.customer_id=$3 ELSE u.warehouse_id=$4 AND c.customer_id<>$3 END
 FOR UPDATE OF c,u`, id, owner, actor, wh).Scan(&decision, &warehouse, &sku, &available)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	if err != nil {
		return err
	}
	var replay bool
	err = tx.QueryRow(ctx, `SELECT actor_id=$2 AND command_key=$3 FROM qa_replacement_events WHERE case_id=$1 AND action=$4`, id, actor, key, action).Scan(&replay)
	if err == nil {
		if replay {
			return nil
		}
		return domain.ErrConflict
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	c, err := getReturnCase(ctx, tx, id, nil)
	if err != nil {
		return err
	}
	d := c.Decision
	if c.Status != domain.ReturnCaseInFulfillment || d == nil || d.ID != decision || !d.ReturnRequired || d.ApprovedTotalMinor != 0 ||
		len(c.Lines) != 1 || len(d.Lines) != 1 || d.Lines[0].ApprovedQuantity != 1 || d.Lines[0].ReturnCaseLineID != c.Lines[0].ID || c.Lines[0].SKU != sku {
		return domain.ErrConflict
	}
	expected := map[string]string{"PACK": "INSPECTED", "DISPATCH": "QA_PACKED", "CONFIRM": "QA_DISPATCHED"}
	if c.ExchangeStatus != expected[action] || (action == "PACK") != (available == 1) {
		return domain.ErrConflict
	}
	if action == "PACK" {
		if _, err = tx.Exec(ctx, "UPDATE qa_replacement_units SET available=0 WHERE case_id=$1", id); err != nil {
			return err
		}
	}
	tag, err := tx.Exec(ctx, `INSERT INTO qa_replacement_events(case_id,actor_id,command_key,action) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING`, id, actor, key, action)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return domain.ErrConflict
	}
	if owner {
		if _, err = tx.Exec(ctx, `INSERT INTO return_status_history(id,return_case_id,from_status,to_status,actor_id,reason,created_at)
 VALUES($1,$2,'IN_FULFILLMENT','COMPLETED',$3,'Customer confirmed internal QA replacement',now())`, idgen.New(), id, actor); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE return_cases SET status='COMPLETED',version=version+1,updated_at=now() WHERE id=$1`, id); err != nil {
			return err
		}
		if err = recordReturnHold(ctx, tx, id); err != nil {
			return err
		}
	}
	if err = writeReturnAudit(ctx, tx, actor, "QA_REPLACEMENT_"+action, id, "Internal QA replacement", nil, map[string]any{"warehouse_id": warehouse, "sku": sku, "quantity": 1, "decision_id": decision}, requestID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

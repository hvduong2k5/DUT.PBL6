package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/omamx/care-service/internal/idgen"
	careReturns "github.com/omamx/care-service/internal/returns"
)

// createRefundObligation records the single refund obligation of an immutable
// decision in the decision's own transaction. It only records what Care has
// decided; the money, beneficiary and execution stay with Order.
// A physical return keeps the obligation PENDING_APPROVAL until Inventory has
// examined the goods (see releaseRefundObligation).
func createRefundObligation(ctx context.Context, tx pgx.Tx, caseID uuid.UUID, orderID string, decision *careReturns.Decision, at time.Time) error {
	status := "APPROVED"
	switch {
	case decision.ApprovedTotalMinor == 0:
		status = "NOT_REQUIRED"
	case decision.ReturnRequired:
		status = "PENDING_APPROVAL"
	}
	id := idgen.New()
	if _, err := tx.Exec(ctx, `INSERT INTO refund_obligations(id,return_case_id,return_decision_id,order_id,original_payment_reference,method,status,approved_amount_minor,authoritative_ceiling_minor,currency,created_at,updated_at)
VALUES($1,$2,$3,$4,$5,'ORIGINAL_PAYMENT',$6,$7,$8,$9,$10,$10)`,
		id, caseID, decision.ID, orderID, "order:"+orderID, status, decision.ApprovedTotalMinor, decision.AuthoritativeCeiling, decision.Currency, at); err != nil {
		return fmt.Errorf("create refund obligation: %w", err)
	}
	return insertRefundHistory(ctx, tx, id, "", status, "", &decision.ActorID, "Refund obligation created from the immutable return decision", at)
}

// releaseRefundObligation makes a waiting obligation eligible to be requested
// from Order once Inventory's examination observation exists. It is idempotent:
// only a PENDING_APPROVAL obligation moves, and the examination event id makes
// the history row unique per event.
func releaseRefundObligation(ctx context.Context, tx pgx.Tx, caseID, decisionID uuid.UUID, eventID string) error {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `UPDATE refund_obligations SET status='APPROVED',version=version+1,updated_at=clock_timestamp()
WHERE return_case_id=$1 AND return_decision_id=$2 AND status='PENDING_APPROVAL' RETURNING id`, caseID, decisionID).Scan(&id)
	if err == pgx.ErrNoRows {
		return nil
	}
	if err != nil {
		return fmt.Errorf("release refund obligation: %w", err)
	}
	return insertRefundHistory(ctx, tx, id, "PENDING_APPROVAL", "APPROVED", eventID, nil, "Inventory examination observed the returned goods", time.Now().UTC())
}

func insertRefundHistory(ctx context.Context, tx pgx.Tx, obligationID uuid.UUID, from, to, eventID string, actor *uuid.UUID, reason string, at time.Time) error {
	if _, err := tx.Exec(ctx, `INSERT INTO refund_status_history(id,refund_obligation_id,from_status,to_status,event_id,actor_id,reason,created_at)
VALUES($1,$2,NULLIF($3,''),$4,NULLIF($5,''),$6,$7,$8)`, idgen.New(), obligationID, from, to, eventID, actor, reason, at); err != nil {
		return fmt.Errorf("record refund status history: %w", err)
	}
	return nil
}

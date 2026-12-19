package postgres

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/omamx/care-service/internal/domain"
)

const ReturnHoldEventType = "vn.omama.care.return.hold-changed.v1"
const ReturnHoldTopic = "care.return-holds.v1"

type ReturnHoldRevision = domain.ReturnHoldRevision

// Every committed case mutation carries an exact immutable revision and outbox
// entry. Rejection alone is not closure; approved returns never release on decision.
func recordReturnHold(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	var proof ReturnHoldRevision
	proof.ContractVersion = "care-return-hold.v1"
	err := tx.QueryRow(ctx, `INSERT INTO return_hold_revisions(case_id,revision,order_id,active,occurred_at)
        SELECT id,version,order_id,status NOT IN ('COMPLETED','CLOSED'),updated_at FROM return_cases WHERE id=$1
        RETURNING case_id,revision,order_id,active,occurred_at`, id).Scan(&proof.CaseID, &proof.Revision, &proof.OrderID, &proof.Active, &proof.OccurredAt)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(proof)
	if err != nil {
		return err
	}
	return insertOutbox(ctx, tx, id, "RETURN_CASE", ReturnHoldEventType, ReturnHoldTopic, proof.OrderID, payload)
}

func (r *ReturnRepository) HoldRevision(ctx context.Context, id uuid.UUID, revision int) (ReturnHoldRevision, error) {
	proof := ReturnHoldRevision{ContractVersion: "care-return-hold.v1"}
	err := r.pool.QueryRow(ctx, `SELECT case_id,revision,order_id,active,occurred_at FROM return_hold_revisions WHERE case_id=$1 AND revision=$2`, id, revision).Scan(&proof.CaseID, &proof.Revision, &proof.OrderID, &proof.Active, &proof.OccurredAt)
	if err == pgx.ErrNoRows {
		return ReturnHoldRevision{}, domain.ErrNotFound
	}
	return proof, err
}

package returninspection

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Custody is a service projection, not an inspection or stock disposition.
// Staff identity, private reason and command/idempotency evidence stay in Inventory.
type Custody struct {
	Version      string          `json:"contract_version"`
	Registration Receipt         `json:"registration"`
	Receipt      *CustodyReceipt `json:"receipt"`
}
type CustodyReceipt struct {
	ID          string      `json:"receipt_id"`
	WarehouseID string      `json:"warehouse_id"`
	Status      string      `json:"status"`
	Revision    int         `json:"revision"`
	Lines       []GoodsLine `json:"lines"`
	ReceivedAt  time.Time   `json:"received_at"`
}

func (s Store) ReadCustody(ctx context.Context, caseID, decisionID string) (Custody, error) {
	if !UUID(caseID) || !UUID(decisionID) {
		return Custody{}, ErrNotFound
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, e := s.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if e != nil {
		return Custody{}, e
	}
	defer tx.Rollback()
	var id string
	e = tx.QueryRowContext(ctx, `SELECT request_id::text FROM inventory_return_inspection_requests WHERE case_id=$1 AND decision_id=$2`, caseID, decisionID).Scan(&id)
	if errors.Is(e, sql.ErrNoRows) {
		return Custody{}, ErrNotFound
	}
	if e != nil {
		return Custody{}, e
	}
	scope, registration, e := registeredGoods(ctx, tx, id)
	if e != nil {
		return Custody{}, e
	}
	if registration.CaseID != caseID || registration.DecisionID != decisionID {
		return Custody{}, ErrInvalid
	}
	out := Custody{Version: "inventory-return-custody.v1", Registration: registration}
	var warehouse string
	e = tx.QueryRowContext(ctx, `SELECT warehouse_id::text FROM inventory_return_goods_receipts WHERE request_id=$1`, id).Scan(&warehouse)
	if e != nil && !errors.Is(e, sql.ErrNoRows) {
		return Custody{}, e
	}
	if e == nil {
		stored, _, _, err := retainedGoods(ctx, tx, id, warehouse, scope, registration)
		if err != nil {
			return Custody{}, err
		}
		if stored == nil {
			return Custody{}, ErrInvalid
		}
		out.Receipt = &CustodyReceipt{stored.ID, stored.WarehouseID, stored.Status, stored.Revision, stored.Lines, stored.ReceivedAt}
	}
	if e = tx.Commit(); e != nil {
		return Custody{}, e
	}
	return out, nil
}

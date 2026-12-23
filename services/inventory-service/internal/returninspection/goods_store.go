package returninspection

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"dut-pbl6/inventory-service/internal/application/audit"
	"dut-pbl6/inventory-service/internal/domain/entity"
	"github.com/google/uuid"
)

func registeredGoods(ctx context.Context, tx *sql.Tx, requestID string) (Request, Receipt, error) {
	var raw []byte
	var hash string
	var at time.Time
	e := tx.QueryRowContext(ctx, `SELECT payload,request_hash,created_at FROM inventory_return_inspection_requests WHERE request_id=$1`, requestID).Scan(&raw, &hash, &at)
	if errors.Is(e, sql.ErrNoRows) {
		return Request{}, Receipt{}, ErrNotFound
	}
	if e != nil {
		return Request{}, Receipt{}, e
	}
	r, e := Decode(raw)
	if e != nil {
		return r, Receipt{}, errors.New("invalid registered goods scope")
	}
	canonical, _ := r.Canonical()
	if Digest(canonical) != hash {
		return r, Receipt{}, errors.New("invalid registered goods hash")
	}
	registration, e := receipt(requestID, hash, raw, at)
	return r, registration, e
}
func retainedGoods(ctx context.Context, tx *sql.Tx, requestID, warehouse string, r Request, registration Receipt) (*GoodsReceipt, string, string, error) {
	var id, actor, storedWarehouse, keyHash, commandHash string
	var raw []byte
	var at time.Time
	e := tx.QueryRowContext(ctx, `SELECT receipt_id::text,actor_id::text,warehouse_id::text,key_hash,command_hash,payload,received_at FROM inventory_return_goods_receipts WHERE request_id=$1`, requestID).Scan(&id, &actor, &storedWarehouse, &keyHash, &commandHash, &raw, &at)
	if errors.Is(e, sql.ErrNoRows) {
		return nil, "", "", nil
	}
	if e != nil {
		return nil, "", "", e
	}
	if storedWarehouse != warehouse {
		return nil, "", "", ErrGoodsForbidden
	}
	c, e := decodeGoods(raw)
	if e != nil || !goodsWithin(c, r, registration.ScopeHash) || goodsHash(requestID, actor, storedWarehouse, c) != commandHash {
		return nil, "", "", errors.New("invalid retained goods evidence")
	}
	out := goodsReceipt(id, actor, storedWarehouse, c, registration, at)
	return &out, keyHash, commandHash, nil
}
func goodsAudit(ctx context.Context, tx *sql.Tx, requestID, warehouse, actor, action, traceID string) error {
	_, e := tx.ExecContext(ctx, `INSERT INTO inventory_return_goods_access(audit_id,request_id,warehouse_id,actor_id,action,trace_id) VALUES($1,$2,$3,$4,$5,$6)`, uuid.NewString(), requestID, warehouse, actor, action, traceID)
	return e
}
func (s Store) GoodsRead(ctx context.Context, requestID, warehouse, actor, traceID string) (GoodsContext, error) {
	if !UUID(requestID) || !UUID(warehouse) || !UUID(actor) || !UUID(traceID) {
		return GoodsContext{}, ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, e := s.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if e != nil {
		return GoodsContext{}, e
	}
	defer tx.Rollback()
	r, registration, e := registeredGoods(ctx, tx, requestID)
	if e != nil {
		return GoodsContext{}, e
	}
	retained, _, _, e := retainedGoods(ctx, tx, requestID, warehouse, r, registration)
	if e != nil {
		return GoodsContext{}, e
	}
	if e = goodsAudit(ctx, tx, requestID, warehouse, actor, "RETURN_GOODS_READ", traceID); e != nil {
		return GoodsContext{}, e
	}
	if e = tx.Commit(); e != nil {
		return GoodsContext{}, e
	}
	return GoodsContext{"inventory-return-goods-context.v1", registration, warehouse, r.Lines, retained}, nil
}
func (s Store) GoodsReceive(ctx context.Context, requestID, warehouse, actor, key, traceID string, c GoodsCommand) (GoodsReceipt, bool, error) {
	raw, e := c.canonical()
	if e != nil || !UUID(requestID) || !UUID(warehouse) || !UUID(actor) || !UUID(traceID) || !Key(key) {
		return GoodsReceipt{}, false, ErrInvalid
	}
	// Reuse sorted canonical bytes for hashing, storage and replay equality.
	var normalized GoodsCommand
	if json.Unmarshal(raw, &normalized) != nil {
		return GoodsReceipt{}, false, ErrInvalid
	}
	c = normalized // Never reuse the caller's slice backing array during decoding.
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return GoodsReceipt{}, false, e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,2043))`, requestID); e != nil {
		return GoodsReceipt{}, false, e
	}
	r, registration, e := registeredGoods(ctx, tx, requestID)
	if e != nil {
		return GoodsReceipt{}, false, e
	}
	if !goodsWithin(c, r, registration.ScopeHash) {
		return GoodsReceipt{}, false, ErrConflict
	}
	commandHash := goodsHash(requestID, actor, warehouse, c)
	keyHash := Digest([]byte(key))
	retained, storedKey, storedCommand, e := retainedGoods(ctx, tx, requestID, warehouse, r, registration)
	if e != nil {
		return GoodsReceipt{}, false, e
	}
	created := retained == nil
	action := "RETURN_GOODS_RECEIVE_REPLAY"
	if retained != nil {
		if retained.ActorID != actor || storedKey != keyHash || storedCommand != commandHash {
			return GoodsReceipt{}, false, ErrConflict
		}
	} else {
		id := uuid.NewString()
		var at time.Time
		e = tx.QueryRowContext(ctx, `INSERT INTO inventory_return_goods_receipts(receipt_id,request_id,warehouse_id,actor_id,key_hash,command_hash,payload) VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT DO NOTHING RETURNING received_at`, id, requestID, warehouse, actor, keyHash, commandHash, string(raw)).Scan(&at)
		if errors.Is(e, sql.ErrNoRows) {
			return GoodsReceipt{}, false, ErrConflict
		}
		if e != nil {
			return GoodsReceipt{}, false, e
		}
		out := goodsReceipt(id, actor, warehouse, c, registration, at)
		retained = &out
		action = "RETURN_GOODS_RECEIVE"
	}
	if e = goodsAudit(ctx, tx, requestID, warehouse, actor, action, traceID); e != nil {
		return GoodsReceipt{}, false, e
	}
	if created {
		// Export the sensitive receipt to the Audit Plane in the same transaction.
		if e = audit.Record(ctx, tx, entity.AuditEntry{
			EntityType: "RETURN_GOODS_RECEIPT",
			EntityID:   retained.ID,
			ActorID:    actor,
			ActorRole:  "STAFF",
			Action:     action,
			Outcome:    "SUCCESS",
			RequestID:  requestID,
			Details: map[string]any{
				"request_id":       requestID,
				"receipt_id":       retained.ID,
				"warehouse_id":     warehouse,
				"case_id":          retained.CaseID,
				"order_id":         retained.OrderID,
				"reverse_shipment": retained.ShipmentID,
				"status":           retained.Status,
				"revision":         retained.Revision,
				"line_count":       len(retained.Lines),
			},
		}); e != nil {
			return GoodsReceipt{}, false, e
		}
	}
	if e = tx.Commit(); e != nil {
		return GoodsReceipt{}, false, e
	}
	return *retained, created, nil
}

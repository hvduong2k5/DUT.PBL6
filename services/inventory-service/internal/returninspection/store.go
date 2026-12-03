package returninspection

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"time"
)

type Store struct{ DB *sql.DB }

func receipt(id, hash string, raw []byte, at time.Time) (Receipt, error) {
	var r Request
	if json.Unmarshal(raw, &r) != nil {
		return Receipt{}, ErrInvalid
	}
	canonical, e := r.Canonical()
	if e != nil || Digest(canonical) != hash {
		return Receipt{}, ErrInvalid
	}
	return Receipt{"inventory-return-inspection-receipt.v1", id, r.CaseID, r.DecisionID, r.DecisionVersion, r.OrderID, r.ShipmentID, hash, "REQUESTED", 1, at.UTC()}, nil
}
func (s Store) Register(ctx context.Context, r Request, key string) (Receipt, bool, error) {
	raw, e := r.Canonical()
	if e != nil || !Key(key) {
		return Receipt{}, false, ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return Receipt{}, false, e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,2040))`, r.CaseID); e != nil {
		return Receipt{}, false, e
	}
	hash, keyHash := Digest(raw), Digest([]byte(key))
	result, e := tx.ExecContext(ctx, `INSERT INTO inventory_return_inspection_requests(request_id,case_id,decision_id,request_hash,key_hash,payload) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING`, uuid.NewString(), r.CaseID, r.DecisionID, hash, keyHash, string(raw))
	if e != nil {
		return Receipt{}, false, e
	}
	count, e := result.RowsAffected()
	if e != nil {
		return Receipt{}, false, e
	}
	var id, storedHash, storedKey string
	var payload []byte
	var at time.Time
	e = tx.QueryRowContext(ctx, `SELECT request_id::text,request_hash,key_hash,payload,created_at FROM inventory_return_inspection_requests WHERE case_id=$1 AND decision_id=$2`, r.CaseID, r.DecisionID).Scan(&id, &storedHash, &storedKey, &payload, &at)
	if errors.Is(e, sql.ErrNoRows) {
		return Receipt{}, false, ErrConflict
	}
	if e != nil {
		return Receipt{}, false, e
	}
	if storedHash != hash || storedKey != keyHash {
		return Receipt{}, false, ErrConflict
	}
	out, e := receipt(id, storedHash, payload, at)
	if e != nil {
		return Receipt{}, false, errors.New("invalid stored inspection scope")
	}
	if e = tx.Commit(); e != nil {
		return Receipt{}, false, e
	}
	return out, count == 1, nil
}
func (s Store) Read(ctx context.Context, caseID, decisionID string) (Receipt, error) {
	if !UUID(caseID) || !UUID(decisionID) {
		return Receipt{}, ErrNotFound
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var id, hash string
	var raw []byte
	var at time.Time
	e := s.DB.QueryRowContext(ctx, `SELECT request_id::text,request_hash,payload,created_at FROM inventory_return_inspection_requests WHERE case_id=$1 AND decision_id=$2`, caseID, decisionID).Scan(&id, &hash, &raw, &at)
	if errors.Is(e, sql.ErrNoRows) {
		return Receipt{}, ErrNotFound
	}
	if e != nil {
		return Receipt{}, e
	}
	out, e := receipt(id, hash, raw, at)
	if e != nil || out.CaseID != caseID || out.DecisionID != decisionID {
		return Receipt{}, errors.New("invalid stored inspection scope")
	}
	return out, nil
}

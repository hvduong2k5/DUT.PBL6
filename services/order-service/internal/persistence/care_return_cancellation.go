package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"time"
)

type CareReturnCancellation struct {
	ContractVersion string    `json:"contract_version"`
	CaseID          string    `json:"case_id"`
	OrderID         string    `json:"order_id"`
	CustomerID      string    `json:"customer_id"`
	IdempotencyHash string    `json:"idempotency_hash"`
	RequestHash     string    `json:"request_hash"`
	CancelledAt     time.Time `json:"cancelled_at"`
}

// Called only after an authenticated private Care proof read. No absence/timeout
// release, no case closure, money movement or automatic completion is implied.
func (s *Store) ApplyCareReturnCancellation(ctx context.Context, proof CareReturnCancellation) error {
	if proof.ContractVersion != "care-return-intake-cancellation.v1" || !validID(proof.CaseID) || !validID(proof.OrderID) || !validID(proof.CustomerID) || !validHash(proof.IdempotencyHash) || !validHash(proof.RequestHash) || proof.CancelledAt.IsZero() {
		return ErrInput
	}
	proof.CancelledAt = proof.CancelledAt.UTC()
	raw, _ := json.Marshal(proof)
	digest := hash(raw)
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return s.runner.Do(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SET LOCAL statement_timeout='4s'`); err != nil {
			return err
		}
		var owner string
		var active bool
		var now time.Time
		if err := tx.QueryRow(ctx, `SELECT principal_id::text,has_active_case,clock_timestamp() FROM orders WHERE id=$1 AND cohort=$2 FOR UPDATE`, proof.OrderID, Cohort).Scan(&owner, &active, &now); err != nil {
			return err
		}
		if owner != proof.CustomerID {
			return ErrScope
		}
		if proof.CancelledAt.After(now) {
			return ErrInput
		}
		// A case proof and a cancellation proof must never coexist, even inactive.
		var known bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM core_care_return_holds WHERE case_id=$1)`, proof.CaseID).Scan(&known); err != nil {
			return err
		}
		if known {
			return ErrIntegrity
		}
		var prior string
		err := tx.QueryRow(ctx, `SELECT proof_hash FROM core_care_return_cancellations WHERE case_id=$1 OR (customer_id=$2 AND idempotency_hash=$3)`, proof.CaseID, proof.CustomerID, proof.IdempotencyHash).Scan(&prior)
		if err == nil {
			if prior != digest {
				return ErrConflict
			}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		var caseID, orderID, customer, key, request, state string
		err = tx.QueryRow(ctx, `SELECT case_id::text,order_id::text,customer_id::text,idempotency_hash,request_hash,state FROM core_care_return_admissions WHERE case_id=$1 OR (customer_id=$2 AND idempotency_hash=$3)`, proof.CaseID, proof.CustomerID, proof.IdempotencyHash).Scan(&caseID, &orderID, &customer, &key, &request, &state)
		if err == nil {
			if caseID != proof.CaseID || orderID != proof.OrderID || customer != proof.CustomerID || key != proof.IdempotencyHash || request != proof.RequestHash || state != "PENDING" {
				return ErrConflict
			}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		var tracked bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM core_care_return_holds WHERE order_id=$1 AND active) OR EXISTS(SELECT 1 FROM core_care_return_admissions WHERE order_id=$1 AND state='PENDING')`, proof.OrderID).Scan(&tracked); err != nil {
			return err
		}
		if active != tracked {
			return ErrIntegrity
		} // Never clear an unexplained legacy hold.
		if _, err := tx.Exec(ctx, `INSERT INTO core_care_return_cancellations(case_id,order_id,customer_id,idempotency_hash,request_hash,proof_hash,cancelled_at) VALUES($1,$2,$3,$4,$5,$6,$7)`, proof.CaseID, proof.OrderID, proof.CustomerID, proof.IdempotencyHash, proof.RequestHash, digest, proof.CancelledAt); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE core_care_return_admissions SET state='CANCELLED' WHERE case_id=$1 AND state='PENDING'`, proof.CaseID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE orders SET has_active_case=EXISTS(SELECT 1 FROM core_care_return_holds WHERE order_id=$1 AND active) OR EXISTS(SELECT 1 FROM core_care_return_admissions WHERE order_id=$1 AND state='PENDING') WHERE id=$1`, proof.OrderID)
		return err
	})
}

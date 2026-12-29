package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/omamx/order-service/internal/domain/core"
	"time"
)

type CareReturnHold struct {
	ContractVersion string    `json:"contract_version"`
	CaseID          string    `json:"case_id"`
	OrderID         string    `json:"order_id"`
	Revision        int64     `json:"revision"`
	Active          bool      `json:"active"`
	OccurredAt      time.Time `json:"occurred_at"`
}

// A bounded failure obligation retains encrypted bytes and broker identity.
// Persisting it does not acknowledge Kafka or grant permission to skip a hold.
func (s *Store) ParkCareReturnHold(ctx context.Context, partition int, offset int64, raw []byte) error {
	if partition < 0 || offset < 0 || len(raw) == 0 || len(raw) > 1<<20 {
		return ErrInput
	}
	purpose := fmt.Sprintf("care-hold-failure:%d:%d", partition, offset)
	encrypted, err := s.cipher.Seal(purpose, raw)
	if err != nil {
		return err
	}
	digest := hash(raw)
	return s.runner.Do(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO core_care_return_hold_failures(partition_id,offset_id,payload_hash,payload_cipher) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING`, partition, offset, digest, encrypted)
		if err != nil {
			return err
		}
		var pinned string
		if err = tx.QueryRow(ctx, `SELECT payload_hash FROM core_care_return_hold_failures WHERE partition_id=$1 AND offset_id=$2`, partition, offset).Scan(&pinned); err != nil {
			return err
		}
		if pinned != digest {
			return ErrIntegrity
		}
		return nil
	})
}

// Called only after the Care adapter verifies an exact immutable source revision.
// Keep case state separate from the operational/manual hold and financial state.
func (s *Store) ApplyCareReturnHold(ctx context.Context, eventID string, proof CareReturnHold) error {
	event, err := uuid.Parse(eventID)
	if err != nil || event == uuid.Nil || !validID(proof.CaseID) || !validID(proof.OrderID) || proof.Revision < 1 || proof.ContractVersion != "care-return-hold.v1" || proof.OccurredAt.IsZero() {
		return ErrInput
	}
	raw, _ := json.Marshal(proof)
	digest := hash(raw)
	return s.runner.Do(ctx, func(tx pgx.Tx) error {
		var scope string
		var priorActive bool
		if err := tx.QueryRow(ctx, `SELECT scope,has_active_case FROM orders WHERE id=$1 AND cohort=$2 FOR UPDATE`, proof.OrderID, Cohort).Scan(&scope, &priorActive); err != nil {
			return err
		}
		root, err := s.loadOrder(ctx, tx, proof.OrderID, scope)
		if err != nil {
			return err
		}
		var cancelled bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM core_care_return_cancellations WHERE case_id=$1)`, proof.CaseID).Scan(&cancelled); err != nil {
			return err
		}
		if cancelled {
			return ErrIntegrity
		}
		var now time.Time
		if err = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
			return err
		}
		if proof.OccurredAt.After(now) {
			return ErrInput
		}
		_, err = tx.Exec(ctx, `INSERT INTO core_care_return_hold_inbox(event_id,proof_hash,case_id,order_id) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING`, eventID, digest, proof.CaseID, proof.OrderID)
		if err != nil {
			return err
		}
		var pinned string
		if err = tx.QueryRow(ctx, `SELECT proof_hash FROM core_care_return_hold_inbox WHERE event_id=$1`, eventID).Scan(&pinned); err != nil {
			return err
		}
		if pinned != digest {
			return ErrConflict
		}
		var priorOrder, priorHash string
		var revision int64
		err = tx.QueryRow(ctx, `SELECT order_id::text,revision,proof_hash FROM core_care_return_holds WHERE case_id=$1`, proof.CaseID).Scan(&priorOrder, &revision, &priorHash)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err == nil {
			if priorOrder != proof.OrderID {
				return ErrIntegrity
			}
			if proof.Revision < revision {
				return nil
			}
			if proof.Revision == revision {
				if priorHash != digest {
					return ErrIntegrity
				}
				return nil
			}
		}
		// Never silently clear an existing legacy/untracked case barrier.
		var tracked bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM core_care_return_holds WHERE order_id=$1 AND active) OR EXISTS(SELECT 1 FROM core_care_return_admissions WHERE order_id=$1 AND state='PENDING')`, proof.OrderID).Scan(&tracked); err != nil {
			return err
		}
		if priorActive != tracked {
			return ErrIntegrity
		}
		if proof.Active && root.State() != core.Delivered {
			return ErrConflict
		}
		tag, err := tx.Exec(ctx, `INSERT INTO core_care_return_holds(case_id,order_id,revision,active,proof_hash,occurred_at) VALUES($1,$2,$3,$4,$5,$6)
            ON CONFLICT(case_id) DO UPDATE SET revision=excluded.revision,active=excluded.active,proof_hash=excluded.proof_hash,occurred_at=excluded.occurred_at
            WHERE core_care_return_holds.order_id=excluded.order_id AND core_care_return_holds.revision<excluded.revision`, proof.CaseID, proof.OrderID, proof.Revision, proof.Active, digest, proof.OccurredAt)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrIntegrity
		}
		// Bind a durable admission only to its exact verified case and Order.
		var admissionOrder string
		err = tx.QueryRow(ctx, `SELECT order_id::text FROM core_care_return_admissions WHERE case_id=$1`, proof.CaseID).Scan(&admissionOrder)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err == nil && admissionOrder != proof.OrderID {
			return ErrIntegrity
		}
		if _, err = tx.Exec(ctx, `UPDATE core_care_return_admissions SET state='CONFIRMED' WHERE case_id=$1 AND order_id=$2 AND state='PENDING'`, proof.CaseID, proof.OrderID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE orders SET has_active_case=EXISTS(SELECT 1 FROM core_care_return_holds WHERE order_id=$1 AND active) OR EXISTS(SELECT 1 FROM core_care_return_admissions WHERE order_id=$1 AND state='PENDING') WHERE id=$1`, proof.OrderID)
		return err
	})
}

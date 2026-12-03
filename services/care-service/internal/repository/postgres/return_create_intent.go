package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/omamx/care-service/internal/domain"
	careReturns "github.com/omamx/care-service/internal/returns"
)

func createIntentKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

func (r *ReturnRepository) LoadCreateIntent(ctx context.Context, actor uuid.UUID, key, hash string) (careReturns.CreateRecord, bool, error) {
	var storedHash string
	var caseID uuid.UUID
	var payload []byte
	keyHash := createIntentKey(key)
	err := r.pool.QueryRow(ctx, `SELECT request_hash,case_id,payload FROM return_create_intents WHERE customer_id=$1 AND key_hash=$2`, actor, keyHash).Scan(&storedHash, &caseID, &payload)
	if err == pgx.ErrNoRows {
		return careReturns.CreateRecord{}, false, nil
	}
	if err != nil {
		return careReturns.CreateRecord{}, false, err
	}
	if storedHash != hash {
		return careReturns.CreateRecord{}, false, domain.ErrIdempotencyConflict
	}
	var cancelled bool
	if err = r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM return_intake_cancellations WHERE case_id=$1)`, caseID).Scan(&cancelled); err != nil {
		return careReturns.CreateRecord{}, false, err
	}
	if cancelled {
		return careReturns.CreateRecord{}, false, domain.ErrConflict
	}
	var record careReturns.CreateRecord
	if json.Unmarshal(payload, &record) != nil || record.Case.ID != caseID || record.Case.CustomerID != actor || record.RequestHash != hash || record.OrderContext.OrderID != record.Case.OrderID {
		return careReturns.CreateRecord{}, false, domain.ErrConflict
	}
	record.Case.OrderContext = record.OrderContext
	record.IdempotencyKey = key
	record.AdmissionKeyHash = keyHash
	return record, true, nil
}

func (r *ReturnRepository) PrepareCreateIntent(ctx context.Context, record careReturns.CreateRecord) (careReturns.CreateRecord, error) {
	// A concurrent winner must be returned even if its evidence is now attached.
	if existing, found, err := r.LoadCreateIntent(ctx, record.Case.CustomerID, record.IdempotencyKey, record.RequestHash); err != nil || found {
		return existing, err
	}
	for _, id := range record.Case.EvidenceFileIDs {
		var ready bool
		if err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM media_files WHERE id=$1 AND owner_id=$2 AND purpose='RETURN_EVIDENCE' AND status='READY' AND scan_status='CLEAN' AND expires_at>NOW())`, id, record.Case.CustomerID).Scan(&ready); err != nil {
			return careReturns.CreateRecord{}, err
		}
		if !ready {
			if existing, found, err := r.LoadCreateIntent(ctx, record.Case.CustomerID, record.IdempotencyKey, record.RequestHash); err != nil || found {
				return existing, err
			}
			return careReturns.CreateRecord{}, domain.ErrMediaNotReady
		}
	}
	key := record.IdempotencyKey
	record.IdempotencyKey = ""
	payload, err := json.Marshal(record)
	if err != nil {
		return careReturns.CreateRecord{}, err
	}
	if len(payload) > 131072 {
		return careReturns.CreateRecord{}, domain.ErrInvalidArgument
	}
	_, err = r.pool.Exec(ctx, `INSERT INTO return_create_intents(customer_id,key_hash,request_hash,case_id,payload) VALUES($1,$2,$3,$4,$5::jsonb) ON CONFLICT(customer_id,key_hash) DO NOTHING`, record.Case.CustomerID, createIntentKey(key), record.RequestHash, record.Case.ID, string(payload))
	if err != nil {
		return careReturns.CreateRecord{}, err
	}
	existing, found, err := r.LoadCreateIntent(ctx, record.Case.CustomerID, key, record.RequestHash)
	if err == nil && !found {
		err = domain.ErrConflict
	}
	return existing, err
}

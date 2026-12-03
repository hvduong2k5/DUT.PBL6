package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/omamx/order-service/internal/domain"
	"github.com/omamx/order-service/internal/persistence"
)

type CareReturnAdmissionInput struct {
	CaseID      string `json:"case_id"`
	CustomerID  string `json:"customer_id"`
	RequestHash string `json:"request_hash"`
}
type CareReturnAdmission struct {
	ContractVersion string    `json:"contract_version"`
	CaseID          string    `json:"case_id"`
	OrderID         string    `json:"order_id"`
	CreatedAt       time.Time `json:"created_at"`
}

var careAdmissionHash = regexp.MustCompile(`^[0-9a-f]{64}$`)

// A reservation is intentionally durable without expiry or automatic release.
// Care uses a retained intake identity; unknown outcomes must replay the exact
// identity/hash, never assume absence. Verified cancellation is terminal too.
func (s *Service) AdmitCareReturn(ctx context.Context, orderID string, in CareReturnAdmissionInput, key, warehouses string) (CareReturnAdmission, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	invalid := domain.E("INVALID_REQUEST", 400)
	conflict := domain.E("CARE_ADMISSION_CONFLICT", 409)
	unavailable := domain.E("CARE_ADMISSION_UNAVAILABLE", 503)
	for _, id := range []string{orderID, in.CaseID, in.CustomerID} {
		value, err := uuid.Parse(id)
		if err != nil || value == uuid.Nil || value.String() != id {
			return CareReturnAdmission{}, invalid
		}
	}
	if !careAdmissionHash.MatchString(in.RequestHash) || len(key) < 16 || len(key) > 128 || strings.IndexFunc(key, func(c rune) bool { return c < 33 || c > 126 }) >= 0 {
		return CareReturnAdmission{}, invalid
	}
	if s.DB == nil || s.Payment == nil || s.Payment.Store == nil || s.AEAD == nil || s.C.AutoComplete {
		return CareReturnAdmission{}, unavailable
	}
	var destinations map[string]CareReturnAddress
	if json.Unmarshal([]byte(warehouses), &destinations) != nil || len(destinations) == 0 {
		return CareReturnAdmission{}, unavailable
	}
	digest := sha256.Sum256([]byte(key))
	keyHash := hex.EncodeToString(digest[:])
	tx, err := s.DB.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return CareReturnAdmission{}, unavailable
	}
	defer tx.Rollback(ctx)
	// Same serialization point as CompleteDue and ApplyCareReturnHold.
	var owner string
	err = tx.QueryRow(ctx, `SELECT principal_id::text FROM orders WHERE id=$1 AND cohort=$2 FOR UPDATE`, orderID, persistence.Cohort).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && owner != in.CustomerID {
		return CareReturnAdmission{}, domain.E("ORDER_NOT_FOUND", 404)
	}
	if err != nil {
		return CareReturnAdmission{}, unavailable
	}
	result := CareReturnAdmission{ContractVersion: "care-return-admission.v1", CaseID: in.CaseID, OrderID: orderID}
	var cancelled bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM core_care_return_cancellations WHERE case_id=$1 OR (customer_id=$2 AND idempotency_hash=$3))`, in.CaseID, in.CustomerID, keyHash).Scan(&cancelled); err != nil {
		return CareReturnAdmission{}, unavailable
	}
	if cancelled {
		return CareReturnAdmission{}, conflict
	}
	var caseID, priorOrder, requestHash, state string
	err = tx.QueryRow(ctx, `SELECT case_id::text,order_id::text,request_hash,created_at,state FROM core_care_return_admissions WHERE customer_id=$1 AND idempotency_hash=$2`, in.CustomerID, keyHash).Scan(&caseID, &priorOrder, &requestHash, &result.CreatedAt, &state)
	if err == nil {
		if caseID != in.CaseID || priorOrder != orderID || requestHash != in.RequestHash || state == "CANCELLED" {
			return CareReturnAdmission{}, conflict
		}
		if tx.Commit(ctx) != nil {
			return CareReturnAdmission{}, unavailable
		}
		return result, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return CareReturnAdmission{}, unavailable
	}
	var knownCase bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM core_care_return_holds WHERE case_id=$1)`, in.CaseID).Scan(&knownCase); err != nil {
		return CareReturnAdmission{}, unavailable
	}
	if knownCase {
		return CareReturnAdmission{}, conflict
	}
	orderContext, err := s.careReturnContextTx(ctx, tx, orderID, destinations)
	if err != nil {
		return CareReturnAdmission{}, err
	}
	if orderContext.CustomerID != in.CustomerID {
		return CareReturnAdmission{}, domain.E("ORDER_NOT_FOUND", 404)
	}
	// Refuse a drifted derived barrier even if somebody cleared has_active_case.
	var pending bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM core_care_return_admissions WHERE order_id=$1 AND state='PENDING') OR EXISTS(SELECT 1 FROM core_care_return_holds WHERE order_id=$1 AND active)`, orderID).Scan(&pending)
	if err != nil {
		return CareReturnAdmission{}, unavailable
	}
	if pending {
		return CareReturnAdmission{}, conflict
	}
	tag, err := tx.Exec(ctx, `INSERT INTO core_care_return_admissions(case_id,order_id,customer_id,idempotency_hash,request_hash) VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`, in.CaseID, orderID, in.CustomerID, keyHash, in.RequestHash)
	if err != nil {
		return CareReturnAdmission{}, unavailable
	}
	if tag.RowsAffected() != 1 {
		return CareReturnAdmission{}, conflict
	}
	if err = tx.QueryRow(ctx, `SELECT created_at FROM core_care_return_admissions WHERE case_id=$1`, in.CaseID).Scan(&result.CreatedAt); err != nil {
		return CareReturnAdmission{}, unavailable
	}
	if _, err = tx.Exec(ctx, `UPDATE orders SET has_active_case=true WHERE id=$1`, orderID); err != nil {
		return CareReturnAdmission{}, unavailable
	}
	if tx.Commit(ctx) != nil {
		return CareReturnAdmission{}, unavailable
	}
	return result, nil
}

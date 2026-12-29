package domain

import (
	"context"
	"github.com/google/uuid"
	"time"
)

// Private Order binding only. Never expose actor, reason, evidence or snapshots.
type ReturnIntakeCancellation struct {
	ContractVersion string    `json:"contract_version"`
	CaseID          uuid.UUID `json:"case_id"`
	OrderID         string    `json:"order_id"`
	CustomerID      uuid.UUID `json:"customer_id"`
	IdempotencyHash string    `json:"idempotency_hash"`
	RequestHash     string    `json:"request_hash"`
	CancelledAt     time.Time `json:"cancelled_at"`
}

type ReturnCancellationReader interface {
	IntakeCancellation(context.Context, uuid.UUID) (ReturnIntakeCancellation, error)
}

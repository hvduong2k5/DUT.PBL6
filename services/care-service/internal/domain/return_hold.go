package domain

import (
	"context"
	"github.com/google/uuid"
	"time"
)

type ReturnHoldRevision struct {
	ContractVersion string    `json:"contract_version"`
	CaseID          uuid.UUID `json:"case_id"`
	OrderID         string    `json:"order_id"`
	Revision        int       `json:"revision"`
	Active          bool      `json:"active"`
	OccurredAt      time.Time `json:"occurred_at"`
}
type ReturnHoldReader interface {
	HoldRevision(context.Context, uuid.UUID, int) (ReturnHoldRevision, error)
}

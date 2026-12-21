package domain

import (
	"time"

	"github.com/google/uuid"
)

// ReturnDisposalLine is a quantity Inventory attested as physically disposed.
type ReturnDisposalLine struct {
	CaseLineID uuid.UUID `json:"case_line_id"`
	Quantity   int32     `json:"quantity"`
}

// ReturnDisposalCompletion carries no actor, reason or warehouse record reference.
type ReturnDisposalCompletion struct {
	ProposalID   uuid.UUID            `json:"proposal_id"`
	InspectionID uuid.UUID            `json:"inspection_id"`
	Revision     int32                `json:"revision"`
	Lines        []ReturnDisposalLine `json:"lines"`
	OccurredAt   time.Time            `json:"occurred_at"`
	ObservedAt   time.Time            `json:"observed_at"`
}

// ReturnDisposalProgress is the employee-only view of Inventory's disposal attestations.
type ReturnDisposalProgress struct {
	CaseID      uuid.UUID                  `json:"case_id"`
	Completions []ReturnDisposalCompletion `json:"completions"`
}

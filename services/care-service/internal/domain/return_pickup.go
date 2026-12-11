package domain

import (
	"time"

	"github.com/google/uuid"
)

// PickupRecoveryStatus is an employee-only projection, not collection/refund proof.
// Never expose lease tokens, customer/address data or provider error messages.
type PickupRecoveryStatus struct {
	CaseID        uuid.UUID  `json:"case_id"`
	DecisionID    uuid.UUID  `json:"decision_id"`
	Status        string     `json:"status"`
	Revision      int        `json:"revision"`
	Attempts      int        `json:"attempts"`
	NextAttemptAt time.Time  `json:"next_attempt_at"`
	FailureCode   *string    `json:"failure_code,omitempty"`
	ConfirmedAt   *time.Time `json:"confirmed_at,omitempty"`
}

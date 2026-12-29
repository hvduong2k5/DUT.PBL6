package domain

import (
	"time"

	"github.com/google/uuid"
)

// RefundObligationStatus is an employee-only projection of a Return case's refund
// obligation. It carries no bank, beneficiary or customer data: Order owns those.
type RefundObligationStatus struct {
	CaseID        uuid.UUID          `json:"case_id"`
	DecisionID    uuid.UUID          `json:"decision_id"`
	Status        string             `json:"status"`
	AmountMinor   int64              `json:"amount_minor"`
	Currency      string             `json:"currency"`
	Attempts      int                `json:"attempts"`
	FailureCode   *string            `json:"failure_code,omitempty"`
	OrderRefundID *string            `json:"order_refund_id,omitempty"`
	RequestedAt   *time.Time         `json:"requested_at,omitempty"`
	CompletedAt   *time.Time         `json:"completed_at,omitempty"`
	History       []RefundTransition `json:"history"`
}

type RefundTransition struct {
	From      string    `json:"from,omitempty"`
	To        string    `json:"to"`
	CreatedAt time.Time `json:"created_at"`
}

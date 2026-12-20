package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	careReturns "github.com/omamx/care-service/internal/returns"
)

const ReturnDecisionEventType = "vn.omama.care.return.decision-recorded.v1"
const ReturnDecisionTopic = "care.return-decisions.v1"

type returnDecisionLineEvent struct {
	CaseLineID          uuid.UUID `json:"case_line_id"`
	ApprovedQuantity    int       `json:"approved_quantity"`
	ApprovedAmountMinor int64     `json:"approved_amount_minor"`
}

// returnDecisionEvent is the closed, versioned fact. No staff identity, free-text reason,
// customer note or contact detail: consumers resolve recipients through their own contract.
type returnDecisionEvent struct {
	ContractVersion    string                    `json:"contract_version"`
	CaseID             uuid.UUID                 `json:"case_id"`
	DecisionID         uuid.UUID                 `json:"decision_id"`
	DecisionVersion    int                       `json:"decision_version"`
	OrderID            string                    `json:"order_id"`
	CustomerID         uuid.UUID                 `json:"customer_id"`
	Outcome            string                    `json:"outcome"`
	ReasonCode         string                    `json:"reason_code"`
	ReturnRequired     bool                      `json:"return_required"`
	ApprovedTotalMinor int64                     `json:"approved_total_minor"`
	Currency           string                    `json:"currency"`
	Lines              []returnDecisionLineEvent `json:"lines"`
	DecidedAt          time.Time                 `json:"decided_at"`
}

// WithDecisionEvents returns a copy that enrolls an outbox event in the decision
// transaction. Default off so no event reaches an unprovisioned topic.
func (r *ReturnRepository) WithDecisionEvents(enabled bool) *ReturnRepository {
	copy := *r
	copy.decisionEvents = enabled
	return &copy
}

func recordReturnDecisionEvent(ctx context.Context, tx pgx.Tx, caseID uuid.UUID, customerID uuid.UUID, orderID string, decision *careReturns.Decision) error {
	event := returnDecisionEvent{ContractVersion: "care-return-decision.v1", CaseID: caseID, DecisionID: decision.ID, DecisionVersion: decision.Version,
		OrderID: orderID, CustomerID: customerID, Outcome: string(decision.Outcome), ReasonCode: decision.ReasonCode, ReturnRequired: decision.ReturnRequired,
		ApprovedTotalMinor: decision.ApprovedTotalMinor, Currency: decision.Currency, DecidedAt: decision.DecidedAt.UTC(), Lines: []returnDecisionLineEvent{}}
	for _, line := range decision.Lines {
		event.Lines = append(event.Lines, returnDecisionLineEvent{CaseLineID: line.ReturnCaseLineID, ApprovedQuantity: line.ApprovedQuantity, ApprovedAmountMinor: line.ApprovedAmountMinor})
	}
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	return insertOutbox(ctx, tx, caseID, "RETURN_CASE", ReturnDecisionEventType, ReturnDecisionTopic, orderID, payload)
}

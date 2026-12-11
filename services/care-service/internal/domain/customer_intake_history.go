package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

const CustomerIntakePageSize = 50

// Local observations only: never evidence of remote admission absence/release.
type CustomerIntakeHistory struct {
	ContractVersion     string                      `json:"contract_version"`
	OrderID             string                      `json:"order_id"`
	ObservedAt          time.Time                   `json:"observed_at"`
	OrderAdmissionState string                      `json:"order_admission_state"`
	Items               []CustomerIntakeObservation `json:"items"`
	HasMore             bool                        `json:"has_more"`
	NextAfterIntakeID   *uuid.UUID                  `json:"next_after_intake_id,omitempty"`
}

type CustomerIntakeObservation struct {
	IntakeID   uuid.UUID  `json:"intake_id"`
	CreatedAt  time.Time  `json:"created_at"`
	LocalState string     `json:"local_state"`
	CaseID     *uuid.UUID `json:"case_id,omitempty"`
}

type CustomerIntakeHistoryReader interface {
	CustomerIntakeHistory(context.Context, uuid.UUID, string, uuid.UUID) (CustomerIntakeHistory, error)
}

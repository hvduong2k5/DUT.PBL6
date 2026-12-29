package domain

import (
	"github.com/google/uuid"
	"time"
)

type IntakeReleaseStatus struct {
	CaseID        uuid.UUID  `json:"case_id"`
	Status        string     `json:"status"`
	Revision      int        `json:"revision"`
	Attempts      int        `json:"attempts"`
	NextAttemptAt time.Time  `json:"next_attempt_at"`
	FailureCode   *string    `json:"failure_code,omitempty"`
	ConfirmedAt   *time.Time `json:"confirmed_at,omitempty"`
}

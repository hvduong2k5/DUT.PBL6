package returns

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
)

// A receipt proves only a committed local Care case, never refund or release.
type CustomerIntakeReceipt struct {
	ContractVersion string    `json:"contract_version"`
	CaseID          uuid.UUID `json:"case_id"`
	OrderID         string    `json:"order_id"`
	CreatedAt       time.Time `json:"created_at"`
}

// CreateAdmitted is a separate customer ingress. It must never use legacy Create
// mode when a writer is absent, even on replay or after configuration changes.
func (s *Service) CreateAdmitted(ctx context.Context, input CreateInput) (CustomerIntakeReceipt, bool, error) {
	if s.admissions == nil {
		return CustomerIntakeReceipt{}, false, domain.ErrDependencyUnavailable
	}
	if _, ok := s.repository.(CreateIntentRepository); !ok {
		return CustomerIntakeReceipt{}, false, domain.ErrDependencyUnavailable
	}
	value, created, err := s.create(ctx, input, true)
	if err != nil {
		return CustomerIntakeReceipt{}, false, err
	}
	// Use persisted timestamps for identical first/replay receipts. Failure here is
	// uncertain, not a rollback: the original key/command must be retained.
	stored, err := s.repository.GetOwned(ctx, input.ActorID, value.ID)
	if err != nil || stored.ID == uuid.Nil || stored.ID != value.ID || stored.CustomerID != input.ActorID || stored.OrderID != input.OrderID || stored.CreatedAt.IsZero() {
		return CustomerIntakeReceipt{}, false, domain.ErrDependencyUnavailable
	}
	return CustomerIntakeReceipt{ContractVersion: "care-return-intake-receipt.v1", CaseID: stored.ID, OrderID: stored.OrderID, CreatedAt: stored.CreatedAt.UTC()}, created, nil
}

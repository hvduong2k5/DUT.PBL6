package returns

import (
	"context"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/shipping"
)

// ReverseShipment reads provider state without changing case status, holds,
// quantities, stock or refunds. A known case without a reference returns null.
func (s *Service) ReverseShipment(ctx context.Context, caseID uuid.UUID) (*shipping.ShipmentStatus, error) {
	if caseID == uuid.Nil {
		return nil, domain.ErrNotFound
	}
	value, err := s.repository.Get(ctx, caseID)
	if err != nil {
		return nil, err
	}
	if value.ID != caseID {
		return nil, domain.ErrDependencyUnavailable
	}
	if value.ReverseShipmentID == "" {
		return nil, nil
	}
	if s.shipping == nil || value.Decision == nil {
		return nil, domain.ErrDependencyUnavailable
	}
	status, err := s.shipping.ReadForApprovedDecision(ctx, value.ReverseShipmentID, toShippingDecision(value))
	if err != nil {
		return nil, domain.ErrDependencyUnavailable
	}
	return &status, nil
}

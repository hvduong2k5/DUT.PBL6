package app

import (
	"context"
	"github.com/omamx/order-service/internal/persistence"
)

type CareCancellationReader interface {
	Read(context.Context, string) (persistence.CareReturnCancellation, error)
}

// Internal orchestration primitive only; no staff/public route or automatic
// worker is enabled. A future caller must authorize its command separately.
func (s *Service) ReconcileCareReturnCancellation(ctx context.Context, caseID string, reader CareCancellationReader) error {
	return s.ReconcileCareReturnCancellationForOrder(ctx, "", caseID, reader)
}

func (s *Service) ReconcileCareReturnCancellationForOrder(ctx context.Context, orderID, caseID string, reader CareCancellationReader) error {
	if reader == nil || s.Payment == nil || s.Payment.Store == nil || s.C.AutoComplete || s.CareHolds == nil {
		return persistence.ErrInput
	}
	proof, err := reader.Read(ctx, caseID)
	if err != nil {
		return err
	}
	if proof.CaseID != caseID || orderID != "" && proof.OrderID != orderID {
		return persistence.ErrIntegrity
	}
	return s.Payment.Store.ApplyCareReturnCancellation(ctx, proof)
}

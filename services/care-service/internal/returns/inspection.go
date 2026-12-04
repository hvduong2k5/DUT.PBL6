package returns

import (
	"context"
	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/inspection"
	"math"
)

type InspectionProvider interface {
	Invoke(context.Context, inspection.Request, string, bool) (inspection.Receipt, bool, error)
}
type InspectionAuditor interface {
	AuditInspectionRequest(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, bool, string) error
}

func (s *Service) WithInspection(provider InspectionProvider) *Service {
	s.inspections = provider
	return s
}
func inspectionScope(value Case) (inspection.Request, error) {
	d := value.Decision
	if d == nil || d.ID == uuid.Nil || d.Version < 1 || !d.ReturnRequired || (d.Outcome != domain.ReturnCaseApproved && d.Outcome != domain.ReturnCasePartiallyApproved) || !inspection.UUID(value.ReverseShipmentID) || (value.Status != domain.ReturnCaseApproved && value.Status != domain.ReturnCasePartiallyApproved && value.Status != domain.ReturnCaseInFulfillment) {
		return inspection.Request{}, domain.ErrConflict
	}
	lines := map[uuid.UUID]CaseLine{}
	for _, l := range value.Lines {
		if _, ok := lines[l.ID]; ok {
			return inspection.Request{}, domain.ErrDependencyUnavailable
		}
		lines[l.ID] = l
	}
	scope := inspection.Request{Version: "inventory-return-inspection-request.v1", CaseID: value.ID.String(), DecisionID: d.ID.String(), DecisionVersion: d.Version, OrderID: value.OrderID, ShipmentID: value.ReverseShipmentID, Lines: []inspection.Line{}}
	seen := map[uuid.UUID]bool{}
	for _, approved := range d.Lines {
		if seen[approved.ReturnCaseLineID] || approved.ApprovedQuantity < 0 {
			return scope, domain.ErrDependencyUnavailable
		}
		seen[approved.ReturnCaseLineID] = true
		l, ok := lines[approved.ReturnCaseLineID]
		if !ok || approved.ApprovedQuantity > l.RequestedQuantity || approved.ApprovedQuantity > math.MaxInt32 {
			return scope, domain.ErrDependencyUnavailable
		}
		if approved.ApprovedQuantity > 0 {
			scope.Lines = append(scope.Lines, inspection.Line{CaseLineID: l.ID.String(), OrderLineID: l.OrderLineID, SKU: l.SKU, Quantity: int32(approved.ApprovedQuantity)})
		}
	}
	if _, e := scope.Canonical(); e != nil {
		return scope, domain.ErrDependencyUnavailable
	}
	return scope, nil
}

// ApprovedInspectionScope reuses canonical Care decision authority for private
// Inventory event projection; it does not authorize employee APIs or stock writes.
func ApprovedInspectionScope(value Case) (inspection.Request, error) { return inspectionScope(value) }

// Registration cannot assert physical receipt, inspection, stock or refund state.
func (s *Service) InspectionRequest(ctx context.Context, actor, caseID, decisionID uuid.UUID, key, requestID string, register bool) (inspection.Receipt, bool, error) {
	if actor == uuid.Nil {
		return inspection.Receipt{}, false, domain.ErrForbidden
	}
	if caseID == uuid.Nil {
		return inspection.Receipt{}, false, domain.ErrNotFound
	}
	value, e := s.repository.Get(ctx, caseID)
	if e != nil {
		return inspection.Receipt{}, false, e
	}
	if value.ID != caseID {
		return inspection.Receipt{}, false, domain.ErrDependencyUnavailable
	}
	scope, e := inspectionScope(value)
	if e != nil {
		return inspection.Receipt{}, false, e
	}
	if register && (scope.DecisionID != decisionID.String() || !inspection.Key(key)) {
		return inspection.Receipt{}, false, domain.ErrConflict
	}
	audit, ok := s.repository.(InspectionAuditor)
	if !ok || s.inspections == nil {
		return inspection.Receipt{}, false, domain.ErrDependencyUnavailable
	}
	if e = audit.AuditInspectionRequest(ctx, actor, caseID, value.Decision.ID, register, requestID); e != nil {
		return inspection.Receipt{}, false, domain.ErrDependencyUnavailable
	}
	return s.inspections.Invoke(ctx, scope, key, register)
}

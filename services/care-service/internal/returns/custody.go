package returns

import (
	"context"
	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/inspection"
)

type CustodyProvider interface {
	Custody(context.Context, inspection.Request) (inspection.Custody, error)
}
type CustodyAuditor interface {
	AuditReturnCustody(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, string) error
}

func (s *Service) WithCustody(provider CustodyProvider) *Service { s.custody = provider; return s }

func (s *Service) ReturnCustody(ctx context.Context, actor, caseID uuid.UUID, requestID string) (inspection.Custody, error) {
	if actor == uuid.Nil {
		return inspection.Custody{}, domain.ErrForbidden
	}
	if caseID == uuid.Nil {
		return inspection.Custody{}, domain.ErrNotFound
	}
	value, e := s.repository.Get(ctx, caseID)
	if e != nil {
		return inspection.Custody{}, e
	}
	if value.ID != caseID {
		return inspection.Custody{}, domain.ErrDependencyUnavailable
	}
	scope, e := inspectionScope(value)
	if e != nil {
		return inspection.Custody{}, e
	}
	audit, ok := s.repository.(CustodyAuditor)
	if !ok || s.custody == nil {
		return inspection.Custody{}, domain.ErrDependencyUnavailable
	}
	if audit.AuditReturnCustody(ctx, actor, caseID, value.Decision.ID, requestID) != nil {
		return inspection.Custody{}, domain.ErrDependencyUnavailable
	}
	// No case, goods, refund or outbox mutation: Inventory is the custody authority.
	return s.custody.Custody(ctx, scope)
}

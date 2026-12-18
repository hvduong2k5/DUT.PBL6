package returns

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/inspection"
	"github.com/stretchr/testify/require"
	"testing"
)

type inspectionRepo struct {
	*fakeRepository
	fail   bool
	audits int
}

func (r *inspectionRepo) AuditInspectionRequest(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, bool, string) error {
	r.audits++
	if r.fail {
		return errors.New("audit unavailable")
	}
	return nil
}

type inspectionPeer struct {
	calls int
	scope inspection.Request
}

func (p *inspectionPeer) Invoke(_ context.Context, r inspection.Request, _ string, _ bool) (inspection.Receipt, bool, error) {
	p.calls++
	p.scope = r
	return inspection.Receipt{}, false, nil
}
func approvedInspectionCase() Case {
	id, line := uuid.New(), uuid.New()
	return Case{ID: id, OrderID: uuid.NewString(), Status: domain.ReturnCaseInFulfillment, ReverseShipmentID: uuid.NewString(), Lines: []CaseLine{{ID: line, OrderLineID: "line-1", SKU: "retail", RequestedQuantity: 2}}, Decision: &Decision{ID: uuid.New(), Version: 1, Outcome: domain.ReturnCaseApproved, ReturnRequired: true, Lines: []DecisionLineInput{{ReturnCaseLineID: line, ApprovedQuantity: 1}}}}
}
func TestInspectionUsesPersistedScopeAndFailsBeforeProvider(t *testing.T) {
	value := approvedInspectionCase()
	repo := &inspectionRepo{fakeRepository: &fakeRepository{value: value}}
	peer := &inspectionPeer{}
	s := NewService(repo, nil, nil).WithInspection(peer)
	actor := uuid.New()
	_, _, e := s.InspectionRequest(context.Background(), actor, value.ID, value.Decision.ID, "original-inspection-key", "request", true)
	require.NoError(t, e)
	require.Equal(t, int32(1), peer.scope.Lines[0].Quantity)
	require.Equal(t, value.ReverseShipmentID, peer.scope.ShipmentID)
	require.Equal(t, 1, repo.audits)
	repo.fail = true
	_, _, e = s.InspectionRequest(context.Background(), actor, value.ID, uuid.Nil, "", "request", false)
	require.ErrorIs(t, e, domain.ErrDependencyUnavailable)
	require.Equal(t, 1, peer.calls)
	repo.fail = false
	_, _, e = s.InspectionRequest(context.Background(), actor, value.ID, uuid.New(), "original-inspection-key", "request", true)
	require.ErrorIs(t, e, domain.ErrConflict)
	require.Equal(t, 1, peer.calls)
	for _, mutate := range []func(*Case){func(c *Case) { c.Decision.ReturnRequired = false }, func(c *Case) { c.Status = domain.ReturnCaseClosed }, func(c *Case) { c.ReverseShipmentID = "" }, func(c *Case) { c.Decision.Lines[0].ApprovedQuantity = 3 }} {
		v := approvedInspectionCase()
		mutate(&v)
		_, e := inspectionScope(v)
		require.Error(t, e)
	}
}

package returns

import (
	"context"
	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/inspection"
	"github.com/stretchr/testify/require"
	"testing"
)

func (r *inspectionRepo) AuditReturnCustody(ctx context.Context, actor, caseID, decisionID uuid.UUID, trace string) error {
	return r.AuditInspectionRequest(ctx, actor, caseID, decisionID, false, trace)
}

type custodyPeer struct {
	calls int
	scope inspection.Request
}

func (p *custodyPeer) Custody(_ context.Context, scope inspection.Request) (inspection.Custody, error) {
	p.calls++
	p.scope = scope
	return inspection.Custody{}, nil
}
func TestCustodyAuditedBeforeReadAndNoCaseMutation(t *testing.T) {
	v := approvedInspectionCase()
	repo := &inspectionRepo{fakeRepository: &fakeRepository{value: v}}
	p := &custodyPeer{}
	s := NewService(repo, nil, nil).WithCustody(p)
	_, e := s.ReturnCustody(context.Background(), uuid.New(), v.ID, "trace")
	require.NoError(t, e)
	require.Equal(t, 1, p.calls)
	require.Equal(t, 1, repo.audits)
	require.Equal(t, v.Decision.ID.String(), p.scope.DecisionID)
	require.Equal(t, v, repo.value)
	repo.fail = true
	_, e = s.ReturnCustody(context.Background(), uuid.New(), v.ID, "trace")
	require.ErrorIs(t, e, domain.ErrDependencyUnavailable)
	require.Equal(t, 1, p.calls)
	_, e = s.ReturnCustody(context.Background(), uuid.Nil, v.ID, "trace")
	require.ErrorIs(t, e, domain.ErrForbidden)
	repo.fail = false
	repo.value.Decision.ReturnRequired = false
	_, e = s.ReturnCustody(context.Background(), uuid.New(), v.ID, "trace")
	require.ErrorIs(t, e, domain.ErrConflict)
	require.Equal(t, 1, p.calls)
}

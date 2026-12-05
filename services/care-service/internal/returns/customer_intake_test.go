package returns

import (
	"context"
	"testing"

	"github.com/omamx/care-service/internal/domain"
	"github.com/stretchr/testify/require"
)

type intakeAdmissionStub struct{}

func (intakeAdmissionStub) AdmitReturn(context.Context, CreateRecord) error { return nil }

func TestAdmittedIntakeRequiresDurableRepositoryBeforeOrderRead(t *testing.T) {
	orders := &fakeOrderProvider{}
	service := NewService(&fakeRepository{}, orders, nil).WithAdmission(intakeAdmissionStub{})
	_, _, err := service.CreateAdmitted(context.Background(), CreateInput{})
	require.ErrorIs(t, err, domain.ErrDependencyUnavailable)
	require.Zero(t, orders.calls)
}

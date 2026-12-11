package returns

import (
	"context"
	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestExaminationReadFailsClosedWithoutReader(t *testing.T) {
	service := NewService(&fakeRepository{}, nil, nil)
	_, err := service.ReturnExamination(context.Background(), uuid.Nil, uuid.New(), "")
	require.ErrorIs(t, err, domain.ErrForbidden)
	_, err = service.ReturnExamination(context.Background(), uuid.New(), uuid.Nil, "")
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, err = service.ReturnExamination(context.Background(), uuid.New(), uuid.New(), "")
	require.ErrorIs(t, err, domain.ErrDependencyUnavailable)
}

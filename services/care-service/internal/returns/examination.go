package returns

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/inspection"
)

type ExaminationProjection struct {
	Version     string                  `json:"contract_version"`
	Scope       inspection.Request      `json:"approved_scope"`
	ScopeHash   string                  `json:"scope_hash"`
	Observation *ExaminationObservation `json:"observation"`
}
type ExaminationObservation struct {
	InspectionID string                       `json:"inspection_id"`
	RequestID    string                       `json:"request_id"`
	ReceiptID    string                       `json:"goods_receipt_id"`
	WarehouseID  string                       `json:"warehouse_id"`
	Status       string                       `json:"status"`
	Disposition  string                       `json:"disposition"`
	Revision     int32                        `json:"revision"`
	RecordedAt   time.Time                    `json:"recorded_at"`
	Lines        []inspection.ExaminationLine `json:"lines"`
}
type ExaminationReader interface {
	ReadReturnExamination(context.Context, uuid.UUID, uuid.UUID, string) (ExaminationProjection, error)
}

func (s *Service) ReturnExamination(ctx context.Context, actor, caseID uuid.UUID, requestID string) (ExaminationProjection, error) {
	if actor == uuid.Nil {
		return ExaminationProjection{}, domain.ErrForbidden
	}
	if caseID == uuid.Nil {
		return ExaminationProjection{}, domain.ErrNotFound
	}
	reader, ok := s.repository.(ExaminationReader)
	if !ok {
		return ExaminationProjection{}, domain.ErrDependencyUnavailable
	}
	return reader.ReadReturnExamination(ctx, actor, caseID, requestID)
}

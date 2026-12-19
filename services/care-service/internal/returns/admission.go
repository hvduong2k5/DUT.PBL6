package returns

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
)

// Create intents survive ordinary idempotency expiry and uncertain remote writes.
// The raw client key is never retained in the intent payload.
type CreateIntentRepository interface {
	LoadCreateIntent(context.Context, uuid.UUID, string, string) (CreateRecord, bool, error)
	PrepareCreateIntent(context.Context, CreateRecord) (CreateRecord, error)
}

type AdmissionProvider interface {
	AdmitReturn(context.Context, CreateRecord) error
}

// WithAdmission enables the private, release-gated Order barrier handshake.
func (s *Service) WithAdmission(provider AdmissionProvider) *Service {
	s.admissions = provider
	return s
}

func admissionKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

func (s *Service) resumeIntent(ctx context.Context, record CreateRecord) (Case, bool, error) {
	// A committed case (including CLOSED) always wins; never reserve/reopen it.
	value, err := s.repository.GetOwned(ctx, record.Case.CustomerID, record.Case.ID)
	if err == nil {
		return value, false, nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return Case{}, false, err
	}
	if s.admissions == nil {
		return Case{}, false, domain.ErrDependencyUnavailable
	}
	if err := s.admissions.AdmitReturn(ctx, record); err != nil {
		return Case{}, false, err
	}
	return s.repository.Create(ctx, record)
}

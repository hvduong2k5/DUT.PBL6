package scanner

import (
	"context"
	"github.com/omamx/care-service/internal/domain"
)

// Noop is allowed only outside production. Config validation prevents production startup with this scanner.
type Noop struct{}

func (Noop) Scan(context.Context, string, domain.StoredObject) error {
	return nil
}

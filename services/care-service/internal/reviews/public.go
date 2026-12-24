package reviews

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
)

// PublicReview deliberately omits buyer, order, staff and audit identifiers.
type PublicReview struct {
	ID             uuid.UUID
	SKU            string
	Stars          int
	Comment, Reply string
	CreatedAt      time.Time
}

type Page struct {
	Items []PublicReview
	Total int64
	// Index zero holds the number of one-star reviews.
	Histogram [5]int64
	// Nil distinguishes an unrated product.
	Average *float64
}

type PublicSource interface {
	PublicReviews(ctx context.Context, product uuid.UUID, sku string, limit, offset int) (Page, error)
}

type PublicCatalog interface {
	IsListed(ctx context.Context, product uuid.UUID, sku string) (bool, error)
}

type Reader struct {
	Source  PublicSource
	Catalog PublicCatalog
}

func (r Reader) List(ctx context.Context, product uuid.UUID, sku string, limit, offset int) (Page, error) {
	if product == uuid.Nil || (sku != "" && !skuPattern.MatchString(sku)) || limit < 1 || limit > 50 || offset < 0 {
		return Page{}, domain.ErrInvalidArgument
	}
	if r.Catalog == nil || r.Source == nil {
		return Page{}, domain.ErrDependencyUnavailable
	}
	listed, err := r.Catalog.IsListed(ctx, product, sku)
	if err != nil {
		return Page{}, domain.ErrDependencyUnavailable
	}
	if !listed {
		return Page{}, domain.ErrNotFound
	}
	return r.Source.PublicReviews(ctx, product, sku, limit, offset)
}

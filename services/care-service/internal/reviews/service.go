// Package reviews records feedback against a delivered, registered purchase.
package reviews

import (
	"context"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
)

type Line struct {
	ID  uuid.UUID `json:"order_line_id"`
	SKU string    `json:"sku_code"`
}

type PurchaseSource interface {
	DeliveredLines(ctx context.Context, order, principal uuid.UUID) ([]Line, error)
}

type Variant struct {
	ProductID uuid.UUID
	SKU       string
}

type Catalog interface {
	VariantBySKU(ctx context.Context, sku string) (Variant, error)
}

// Author is derived from a verified customer session, never decoded from JSON.
type Author struct {
	Principal uuid.UUID
	CanReview bool
}

type Submission struct {
	OrderID uuid.UUID   `json:"order_id"`
	FileIDs []uuid.UUID `json:"file_ids,omitempty"`
	LineID  uuid.UUID   `json:"order_line_id"`
	Stars   int         `json:"rating"`
	Comment string      `json:"comment"`
}

type Verified struct {
	Submission
	AuthorID uuid.UUID
	Variant
	Key string
}

type Receipt struct {
	ID      uuid.UUID
	Version int64
}

type Repository interface {
	CreateReview(context.Context, Verified) (Receipt, error)
	ChangeReview(context.Context, uuid.UUID, string, Change) (Receipt, error)
}

type Service struct {
	Orders  PurchaseSource
	Catalog Catalog
	Store   Repository
}

var (
	keyPattern = regexp.MustCompile(`^[a-zA-Z0-9_.:-]{16,128}$`)
	skuPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)
	// Ask for a revision instead of silently cutting customer text.
	contact = regexp.MustCompile(`(?i)(@|https?://|www\.|(?:\p{Nd}[\s.()_-]*){9})`)
)

func ValidText(text string) bool {
	return utf8.ValidString(text) && utf8.RuneCountInString(text) <= 1000 &&
		!contact.MatchString(text) && strings.IndexFunc(text, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' }) < 0
}

func (s Service) Create(ctx context.Context, actor Author, key string, in Submission) (Receipt, error) {
	if actor.Principal == uuid.Nil || !actor.CanReview {
		return Receipt{}, domain.ErrForbidden
	}
	in.Comment = strings.TrimSpace(in.Comment)
	if len(in.FileIDs) > 5 || in.OrderID == uuid.Nil || in.LineID == uuid.Nil || !keyPattern.MatchString(key) || in.Stars < 1 || in.Stars > 5 || !ValidText(in.Comment) {
		return Receipt{}, domain.ErrInvalidArgument
	}
	if s.Orders == nil || s.Catalog == nil || s.Store == nil {
		return Receipt{}, domain.ErrDependencyUnavailable
	}
	lines, err := s.Orders.DeliveredLines(ctx, in.OrderID, actor.Principal)
	if err != nil {
		return Receipt{}, domain.ErrDependencyUnavailable
	}
	var sku string
	for _, line := range lines {
		if line.ID == in.LineID {
			if sku != "" || !skuPattern.MatchString(line.SKU) {
				return Receipt{}, domain.ErrDependencyUnavailable
			}
			sku = line.SKU
		}
	}
	if sku == "" {
		return Receipt{}, domain.ErrForbidden
	}
	product, err := s.Catalog.VariantBySKU(ctx, sku)
	if err != nil || product.ProductID == uuid.Nil || product.SKU != sku {
		return Receipt{}, domain.ErrDependencyUnavailable
	}
	return s.Store.CreateReview(ctx, Verified{Submission: in, AuthorID: actor.Principal, Variant: product, Key: key})
}

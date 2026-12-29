package app

import (
	"errors"

	"github.com/omamx/order-service/internal/domain"
)

// Validate the adapter error envelope before any consumer classifies its code.
// A provider failure mislabeled as business unavailability must remain fatal,
// never become a dropped cart line. Both supported adapters use HTTP 422 for
// genuine unavailable-SKU decisions. Keep PR #179's merge implementation intact.
func normalizeCatalogValidationError(err error) error {
	var failure *domain.Error
	if errors.As(err, &failure) &&
		(failure.Code == "SKU_NOT_AVAILABLE" || failure.Code == "CATALOG_ITEM_UNAVAILABLE") && failure.HTTP != 422 {
		return domain.E("CATALOG_INCONSISTENT", 503)
	}
	return err
}

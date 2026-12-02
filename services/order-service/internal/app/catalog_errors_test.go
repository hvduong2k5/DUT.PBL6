package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/omamx/order-service/internal/domain"
)

func TestCatalogCallRejectsMislabeledProviderFailuresBeforeMerge(t *testing.T) {
	for _, code := range []string{"SKU_NOT_AVAILABLE", "CATALOG_ITEM_UNAVAILABLE"} {
		for _, status := range []int{http.StatusUnprocessableEntity, http.StatusServiceUnavailable} {
			t.Run(fmt.Sprintf("%s/%d", code, status), func(t *testing.T) {
				upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(status)
					fmt.Fprintf(w, `{"code":%q}`, code)
				}))
				defer upstream.Close()
				s := &Service{C: Config{Dependencies: upstream.URL}, Client: upstream.Client()}
				checks, err := s.mergeCatalogChecks(context.Background(), []string{"PEER"})
				if status == http.StatusUnprocessableEntity {
					if err != nil || !isSKUUnavailable(checks["PEER"].err) {
						t.Fatal("business unavailability was not retained", checks, err)
					}
					return
				}
				var failure *domain.Error
				if checks != nil || !errors.As(err, &failure) || failure.HTTP != 503 || failure.Code != "CATALOG_INCONSISTENT" {
					t.Fatal("provider failure became a droppable SKU", checks, err)
				}
			})
		}
	}
}

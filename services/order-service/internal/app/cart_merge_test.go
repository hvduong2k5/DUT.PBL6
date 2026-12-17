package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/omamx/order-service/internal/catalogprovider"
	"github.com/omamx/order-service/internal/domain"
	catalogpb "github.com/omamx/order-service/internal/gen/catalog/v1"
	common "github.com/omamx/order-service/internal/gen/common/v1"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// mergeCatalogFake mirrors the real catalog service: a request containing an
// unknown SKU comes back invalid with a per-SKU discrepancy instead of an
// error, exactly like CatalogGrpcService.validateCheckoutPricing.
type mergeCatalogFake struct{ catalogpb.CatalogServiceClient }

func (mergeCatalogFake) ValidateCheckoutPricing(_ context.Context, in *catalogpb.ValidateCheckoutPricingRequest, _ ...grpc.CallOption) (*catalogpb.ValidateCheckoutPricingResponse, error) {
	zero := &common.Money{CurrencyCode: "VND", Units: 0, Nanos: 0}
	items := make([]*catalogpb.ValidatedCheckoutItem, 0, len(in.Items))
	for _, item := range in.Items {
		switch item.SkuCode {
		case "GONE-SKU":
			return &catalogpb.ValidateCheckoutPricingResponse{
				IsValid: false,
				Discrepancies: []*catalogpb.PriceDiscrepancy{{
					SkuCode:                "GONE-SKU",
					AuthoritativeUnitPrice: zero,
					DiscrepancyReason:      catalogpb.ValidationIssue_VALIDATION_ISSUE_SKU_NOT_FOUND,
				}},
				Items:             items,
				CanonicalSubtotal: zero,
				EvaluatedAt:       timestamppb.New(time.Now().UTC()),
			}, nil
		case "PRICEY-SKU":
			return &catalogpb.ValidateCheckoutPricingResponse{
				IsValid: false,
				Discrepancies: []*catalogpb.PriceDiscrepancy{{
					SkuCode:                "PRICEY-SKU",
					AuthoritativeUnitPrice: &common.Money{CurrencyCode: "VND", Units: 2000, Nanos: 0},
					DiscrepancyReason:      catalogpb.ValidationIssue_VALIDATION_ISSUE_PRICE_CHANGED,
				}},
				Items:             items,
				CanonicalSubtotal: zero,
				EvaluatedAt:       timestamppb.New(time.Now().UTC()),
			}, nil
		}
		items = append(items, &catalogpb.ValidatedCheckoutItem{
			SkuCode:                item.SkuCode,
			ProductName:            "Peer product",
			Quantity:               item.Quantity,
			AuthoritativeUnitPrice: &common.Money{CurrencyCode: "VND", Units: 1000, Nanos: 0},
			NetWeight:              &common.Weight{DecimalValue: "500", Unit: common.WeightUnit_WEIGHT_UNIT_GRAM},
			PackagingType:          catalogpb.PackagingType_PACKAGING_TYPE_HOP_GIAY_KRAFT,
			IsSellable:             true,
			VariantVersion:         1,
			PriceVersion:           1,
		})
	}
	var total int64
	for _, item := range items {
		total += 1000 * int64(item.Quantity)
	}
	return &catalogpb.ValidateCheckoutPricingResponse{
		IsValid:           true,
		Items:             items,
		CanonicalSubtotal: &common.Money{CurrencyCode: "VND", Units: total, Nanos: 0},
		EvaluatedAt:       timestamppb.New(time.Now().UTC()),
	}, nil
}

func TestMergeCatalogChecksDropsUnavailableFromRealCatalog(t *testing.T) {
	s := &Service{Catalog: &catalogprovider.Adapter{Client: mergeCatalogFake{}, Token: "token-012345678901234567890123456789"}}
	checks, err := s.mergeCatalogChecks(context.Background(), []string{"GONE-SKU", "PEER"})
	if err != nil {
		t.Fatalf("merge checks must survive an unavailable SKU, got %v", err)
	}
	if checks["PEER"].err != nil || checks["PEER"].item.UnitPrice != 1000 {
		t.Fatalf("available SKU must validate cleanly, got %+v", checks["PEER"])
	}
	if !isSKUUnavailable(checks["GONE-SKU"].err) {
		t.Fatalf("unavailable SKU must be recognised as droppable, got %v", checks["GONE-SKU"].err)
	}
}

func TestMergeCatalogChecksKeepsOtherCatalogErrorsFatal(t *testing.T) {
	s := &Service{Catalog: &catalogprovider.Adapter{Client: mergeCatalogFake{}, Token: "token-012345678901234567890123456789"}}
	if _, err := s.mergeCatalogChecks(context.Background(), []string{"PRICEY-SKU"}); err == nil {
		t.Fatal("a price-changed batch must stay fatal for the merge")
	} else if isSKUUnavailable(err) {
		t.Fatalf("price-changed must not be treated as droppable, got %v", err)
	}
}

func TestIsSKUUnavailable(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want bool
	}{
		{domain.E("SKU_NOT_AVAILABLE", 422), true},
		{domain.E("CATALOG_ITEM_UNAVAILABLE", 422), true},
		{domain.E("PRICE_CHANGED", 409), false},
		{domain.E("CATALOG_SERVICE_UNAVAILABLE", 503), false},
		{errors.New("boom"), false},
		{nil, false},
	} {
		if got := isSKUUnavailable(tc.err); got != tc.want {
			t.Errorf("isSKUUnavailable(%v) = %v, want %v", tc.err, got, tc.want)
		}
	}
}

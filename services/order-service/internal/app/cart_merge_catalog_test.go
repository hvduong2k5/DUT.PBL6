package app

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/omamx/order-service/internal/catalogprovider"
	"github.com/omamx/order-service/internal/domain"
	catalog "github.com/omamx/order-service/internal/gen/catalog/v1"
	common "github.com/omamx/order-service/internal/gen/common/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type mergeCatalogPeer struct {
	catalog.CatalogServiceClient
	calls        atomic.Int32
	err          error
	invalid      bool
	priceChanged bool
}

func (p *mergeCatalogPeer) ValidateCheckoutPricing(_ context.Context, in *catalog.ValidateCheckoutPricingRequest, _ ...grpc.CallOption) (*catalog.ValidateCheckoutPricingResponse, error) {
	p.calls.Add(1)
	if p.err != nil {
		return nil, p.err
	}
	if p.invalid {
		return &catalog.ValidateCheckoutPricingResponse{IsValid: true}, nil
	}
	if p.priceChanged {
		return &catalog.ValidateCheckoutPricingResponse{Discrepancies: []*catalog.PriceDiscrepancy{{DiscrepancyReason: catalog.ValidationIssue_VALIDATION_ISSUE_PRICE_CHANGED}}}, nil
	}
	for _, item := range in.Items {
		if item.SkuCode != "PEER" {
			return &catalog.ValidateCheckoutPricingResponse{IsValid: false}, nil
		}
	}
	response := &catalog.ValidateCheckoutPricingResponse{IsValid: true, EvaluatedAt: timestamppb.New(time.Now()), CanonicalSubtotal: &common.Money{CurrencyCode: "VND"}}
	for _, item := range in.Items {
		response.Items = append(response.Items, &catalog.ValidatedCheckoutItem{SkuCode: item.SkuCode, Quantity: item.Quantity, ProductName: "Current price", IsSellable: true, AuthoritativeUnitPrice: &common.Money{CurrencyCode: "VND", Units: 110000}, NetWeight: &common.Weight{DecimalValue: "500", Unit: common.WeightUnit_WEIGHT_UNIT_GRAM}, VariantVersion: 1, PriceVersion: 1})
		response.CanonicalSubtotal.Units += 110000 * int64(item.Quantity)
	}
	return response, nil
}

func TestMergeCatalogChecksRetainsAvailableGRPCItems(t *testing.T) {
	peer := &mergeCatalogPeer{}
	adapter := &catalogprovider.Adapter{Client: peer}
	// Production Dial initializes its breaker before concurrent calls. Prime
	// this direct test adapter the same way, without contacting an external RPC.
	if _, err := adapter.ValidateCheckoutPricing(context.Background(), []domain.Item{{SKU: "PEER", Quantity: 1}}, false); err != nil {
		t.Fatal(err)
	}
	s := &Service{Catalog: adapter}
	checks, err := s.mergeCatalogChecks(context.Background(), []string{"DELETED-SKU", "PEER", "PRIVATE-A"})
	if err != nil {
		t.Fatalf("mixed gRPC batch aborted the entire merge: %v", err)
	}
	if len(checks) != 3 || checks["PEER"].err != nil || checks["PEER"].item.UnitPrice != 110000 {
		t.Fatal("valid SKU/fresh price lost", checks)
	}
	for _, code := range []string{"DELETED-SKU", "PRIVATE-A"} {
		var unavailable *domain.Error
		if !errors.As(checks[code].err, &unavailable) || unavailable.Code != "CATALOG_ITEM_UNAVAILABLE" {
			t.Fatalf("missing unavailable result for %s: %v", code, checks[code].err)
		}
	}
	if peer.calls.Load() != 5 {
		t.Fatalf("expected warmup + batch + 3 bounded item probes, got %d", peer.calls.Load())
	}
}

func TestMergeCatalogChecksDoesNotDropInfrastructureOrIntegrityFailures(t *testing.T) {
	for _, test := range []struct {
		name string
		peer *mergeCatalogPeer
		code string
	}{
		{"outage", &mergeCatalogPeer{err: status.Error(codes.Unavailable, "test outage")}, "CATALOG_SERVICE_UNAVAILABLE"},
		{"invalid input", &mergeCatalogPeer{err: status.Error(codes.InvalidArgument, "bad input")}, "INVALID_CART_INPUT"},
		{"malformed response", &mergeCatalogPeer{invalid: true}, "CATALOG_INCONSISTENT"},
		{"price changed", &mergeCatalogPeer{priceChanged: true}, "PRICE_CHANGED"},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := &Service{Catalog: &catalogprovider.Adapter{Client: test.peer}}
			checks, err := s.mergeCatalogChecks(context.Background(), []string{"PEER"})
			var failure *domain.Error
			if checks != nil || !errors.As(err, &failure) || failure.Code != test.code {
				t.Fatal("failure was swallowed as a dropped SKU", checks, err)
			}
		})
	}
}

func TestCatalogErrorBoundaryPreservesBusinessOnlyMergeClassification(t *testing.T) {
	for _, test := range []struct {
		err  error
		want bool
	}{
		{domain.E("SKU_NOT_AVAILABLE", 422), true},
		{domain.E("CATALOG_ITEM_UNAVAILABLE", 422), true},
		{domain.E("CATALOG_ITEM_UNAVAILABLE", 503), false},
		{domain.E("CATALOG_SERVICE_UNAVAILABLE", 503), false},
		{domain.E("CATALOG_INCONSISTENT", 503), false},
		{domain.E("PRICE_CHANGED", 409), false},
		{errors.New("connection failed"), false},
		{nil, false},
	} {
		if got := isSKUUnavailable(normalizeCatalogValidationError(test.err)); got != test.want {
			t.Fatalf("classification of %v = %v, want %v", test.err, got, test.want)
		}
	}
}

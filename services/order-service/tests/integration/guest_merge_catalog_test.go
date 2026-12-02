package integration

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/omamx/order-service/internal/catalogprovider"
	"github.com/omamx/order-service/internal/domain"
	catalog "github.com/omamx/order-service/internal/gen/catalog/v1"
	common "github.com/omamx/order-service/internal/gen/common/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type mergeGRPCCatalog struct {
	catalog.CatalogServiceClient
	failValid atomic.Bool
	calls     atomic.Int32
}

func (p *mergeGRPCCatalog) ValidateCheckoutPricing(_ context.Context, in *catalog.ValidateCheckoutPricingRequest, _ ...grpc.CallOption) (*catalog.ValidateCheckoutPricingResponse, error) {
	p.calls.Add(1)
	for _, item := range in.Items {
		if item.SkuCode != "MX-GION-500G" {
			return &catalog.ValidateCheckoutPricingResponse{IsValid: false}, nil
		}
	}
	if p.failValid.Load() {
		return nil, status.Error(codes.Unavailable, "injected catalog outage")
	}
	response := &catalog.ValidateCheckoutPricingResponse{IsValid: true, EvaluatedAt: timestamppb.New(time.Now()), CanonicalSubtotal: &common.Money{CurrencyCode: "VND"}}
	for _, item := range in.Items {
		response.Items = append(response.Items, &catalog.ValidatedCheckoutItem{SkuCode: item.SkuCode, Quantity: item.Quantity, ProductName: "Fresh gRPC price", IsSellable: true, AuthoritativeUnitPrice: &common.Money{CurrencyCode: "VND", Units: 120000}, NetWeight: &common.Weight{DecimalValue: "500", Unit: common.WeightUnit_WEIGHT_UNIT_GRAM}, PriceVersion: 3, VariantVersion: 1})
		response.CanonicalSubtotal.Units += 120000 * int64(item.Quantity)
	}
	return response, nil
}

func TestGuestMergeGRPCCatalogDropsMissingSKUWithoutDroppingOutages(t *testing.T) {
	h, guest, customer, token := mergeCarts(t)
	if _, err := h.S.MutateCart(h.ctx, guest, "DELETED-SKU", 1, 1, true); err != nil {
		t.Fatal(err)
	}
	peer := &mergeGRPCCatalog{}
	adapter := &catalogprovider.Adapter{Client: peer}
	if _, err := adapter.ValidateCheckoutPricing(h.ctx, []domain.Item{{SKU: "MX-GION-500G", Quantity: 1}}, false); err != nil {
		t.Fatal(err)
	}
	h.S.Catalog = adapter
	key := uuid.NewString()
	peer.failValid.Store(true)
	if _, err := h.S.MergeGuestCart(h.ctx, customer, token, key); err == nil {
		t.Fatal("individual probe outage was treated as an unavailable SKU")
	}
	if h.count("SELECT count(*) FROM guest_cart_merges") != 0 || h.count("SELECT count(*) FROM storefront_carts") != 0 {
		t.Fatal("failed merge partially persisted")
	}
	if err := h.S.GuestSessions().CheckGuestSession(h.ctx, guest.ID); err != nil {
		t.Fatal("outage revoked source", err)
	}
	peer.failValid.Store(false)
	result, err := h.S.MergeGuestCart(h.ctx, customer, token, key)
	if err != nil {
		t.Fatal("same key could not retry after outage", err)
	}
	if len(result.Cart.Items) != 1 || result.Cart.Items[0].Quantity != 5 || result.Cart.Items[0].UnitPrice != 120000 {
		t.Fatal("merge lost valid quantity/fresh gRPC price", result)
	}
	dropped := false
	for _, item := range result.Items {
		if item.SKU == "DELETED-SKU" && item.Status == "dropped" && item.Reason == "SKU_NOT_AVAILABLE" && item.Quantity == 0 {
			dropped = true
		}
	}
	if !dropped {
		t.Fatal("gRPC unavailable code leaked or failed to drop invalid SKU", result.Items)
	}
	if h.count("SELECT count(*) FROM guest_cart_merges") != 1 || h.count("SELECT count(*) FROM storefront_carts") != 2 {
		t.Fatal("successful merge was not atomic")
	}
	if err := h.S.GuestSessions().CheckGuestSession(h.ctx, guest.ID); err == nil {
		t.Fatal("successful merge did not revoke source")
	}
	before := peer.calls.Load()
	again, err := h.S.MergeGuestCart(h.ctx, customer, token, key)
	if err != nil || again.Cart.Items[0].Quantity != 5 || !again.MergedAt.Equal(result.MergedAt) || peer.calls.Load() != before {
		t.Fatal("replay duplicated merge or contacted Catalog", again, err)
	}
}

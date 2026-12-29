package transport

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/omamx/order-service/internal/catalogprovider"
	"github.com/omamx/order-service/internal/domain"
	catalogpb "github.com/omamx/order-service/internal/gen/catalog/v1"
	common "github.com/omamx/order-service/internal/gen/common/v1"
	"github.com/omamx/order-service/internal/persistence"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// cartMergeCatalogGRPC mirrors the real catalog service's
// validateCheckoutPricing: an unknown SKU comes back as an invalid
// response with a per-SKU discrepancy, not as a transport error. The
// order-side catalogprovider.Adapter turns that into
// CATALOG_ITEM_UNAVAILABLE — the signal that broke the guest cart merge
// on dev after PR #175.
type cartMergeCatalogGRPC struct{ catalogpb.CatalogServiceClient }

func (cartMergeCatalogGRPC) ValidateCheckoutPricing(_ context.Context, in *catalogpb.ValidateCheckoutPricingRequest, _ ...grpc.CallOption) (*catalogpb.ValidateCheckoutPricingResponse, error) {
	zero := &common.Money{CurrencyCode: "VND", Units: 0, Nanos: 0}
	items := make([]*catalogpb.ValidatedCheckoutItem, 0, len(in.Items))
	for _, item := range in.Items {
		if item.SkuCode == "GONE-SKU" {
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

// TestMergeGuestCartThroughRealCatalogAdapter exercises the full
// MergeGuestCart path (guest session auth, SQL carts, persistence
// idempotency + revocation) with the real catalog adapter in front of a
// fake catalog gRPC service. Before the fix, the adapter's
// CATALOG_ITEM_UNAVAILABLE aborted the whole merge; the designed
// behaviour drops the unavailable line and merges the rest.
func TestMergeGuestCartThroughRealCatalogAdapter(t *testing.T) {
	s := guestService(t)
	s.C.GuestCartMergeEnabled = true
	s.Catalog = &catalogprovider.Adapter{Client: cartMergeCatalogGRPC{}, Token: "token-012345678901234567890123456789"}
	ctx := context.Background()
	h := Handler(s)

	issue := httptest.NewRequest("POST", "/api/v1/guest-sessions", strings.NewReader("{}"))
	issue.RemoteAddr = "192.0.2.54:1234"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, issue)
	if w.Code != 201 {
		t.Fatalf("issue guest session: %d %s", w.Code, w.Body)
	}
	var session struct {
		Token string `json:"access_token"`
	}
	if e := json.Unmarshal(w.Body.Bytes(), &session); e != nil || session.Token == "" {
		t.Fatalf("decode guest session: %v", e)
	}
	var sid string
	if e := s.DB.QueryRow(ctx, "SELECT sid FROM guest_checkout_sessions").Scan(&sid); e != nil {
		t.Fatal(e)
	}

	customer := domain.Principal{ID: uuid.NewString(), Role: "CUSTOMER"}
	seed := func(scope string, items []domain.Item) {
		tx, e := s.DB.Begin(ctx)
		if e != nil {
			t.Fatal(e)
		}
		defer tx.Rollback(ctx)
		if e = persistence.WriteStorefrontCart(ctx, tx, scope, domain.Cart{Revision: 1, Items: items}, uuid.NewString()); e != nil {
			t.Fatal(e)
		}
		if e = tx.Commit(ctx); e != nil {
			t.Fatal(e)
		}
	}
	seed("guest:"+sid, []domain.Item{
		{ItemID: "PEER", SKU: "PEER", Quantity: 2},
		{ItemID: "GONE-SKU", SKU: "GONE-SKU", Quantity: 1},
	})
	seed(customer.Scope(), []domain.Item{
		{ItemID: "PEER", SKU: "PEER", Quantity: 3},
	})

	const key = "merge-key-00000001"
	res, e := s.MergeGuestCart(ctx, customer, session.Token, key)
	if e != nil {
		t.Fatalf("merge must succeed with one unavailable SKU, got %v", e)
	}
	bySKU := map[string]domain.CartMergeItem{}
	for _, item := range res.Items {
		bySKU[item.SKU] = item
	}
	if got := bySKU["GONE-SKU"]; got.Status != "dropped" || got.Reason != "SKU_NOT_AVAILABLE" || got.Quantity != 0 {
		t.Fatalf("unavailable SKU must be dropped, got %+v", got)
	}
	if got := bySKU["PEER"]; got.Status != "merged" || got.Quantity != 5 {
		t.Fatalf("available SKU must merge quantities 3+2=5, got %+v", got)
	}
	if len(res.Cart.Items) != 1 || res.Cart.Items[0].SKU != "PEER" || res.Cart.Items[0].Quantity != 5 || res.Cart.Items[0].UnitPrice != 1000 {
		t.Fatalf("merged cart must hold the catalog-validated PEER x5, got %+v", res.Cart.Items)
	}

	cartItems := func(scope string) []domain.Item {
		var raw []byte
		if e := s.DB.QueryRow(ctx, "SELECT items FROM storefront_carts WHERE scope=$1", scope).Scan(&raw); e != nil {
			t.Fatal(e)
		}
		var items []domain.Item
		if e := json.Unmarshal(raw, &items); e != nil {
			t.Fatal(e)
		}
		return items
	}
	if items := cartItems(customer.Scope()); len(items) != 1 || items[0].SKU != "PEER" || items[0].Quantity != 5 {
		t.Fatalf("persisted customer cart must be PEER x5, got %+v", items)
	}
	if items := cartItems("guest:" + sid); len(items) != 0 {
		t.Fatalf("guest cart must be emptied after merge, got %+v", items)
	}

	// Retry with the same idempotency key replays the stored outcome:
	// no second merge, quantities unchanged, still one merge record.
	replay, e := s.MergeGuestCart(ctx, customer, session.Token, key)
	if e != nil {
		t.Fatalf("idempotent retry must succeed, got %v", e)
	}
	if len(replay.Items) != len(res.Items) {
		t.Fatalf("retry must replay the stored outcome, got %+v want %+v", replay.Items, res.Items)
	}
	for _, item := range replay.Items {
		if bySKU[item.SKU] != item {
			t.Fatalf("retry changed the outcome for %s: %+v vs %+v", item.SKU, item, bySKU[item.SKU])
		}
	}
	if items := cartItems(customer.Scope()); len(items) != 1 || items[0].Quantity != 5 {
		t.Fatalf("retry must not merge twice, customer cart is %+v", items)
	}
	var merges int
	if e := s.DB.QueryRow(ctx, "SELECT count(*) FROM guest_cart_merges").Scan(&merges); e != nil || merges != 1 {
		t.Fatalf("exactly one merge record expected, got %d (%v)", merges, e)
	}

	// The guest session is revoked by the merge.
	var revoked bool
	if e := s.DB.QueryRow(ctx, "SELECT revoked_at IS NOT NULL FROM guest_checkout_sessions WHERE sid=$1", sid).Scan(&revoked); e != nil || !revoked {
		t.Fatalf("guest session must be revoked after merge (revoked=%v, err=%v)", revoked, e)
	}
	if _, e := s.AuthenticateGuestSession(ctx, "Bearer "+session.Token, true); e == nil {
		t.Fatal("revoked guest session must no longer authenticate")
	}
}

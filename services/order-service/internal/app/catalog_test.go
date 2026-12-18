package app

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/omamx/order-service/internal/catalogprovider"
	"github.com/omamx/order-service/internal/domain"
	"github.com/omamx/order-service/internal/domain/core"
	catalogpb "github.com/omamx/order-service/internal/gen/catalog/v1"
	common "github.com/omamx/order-service/internal/gen/common/v1"
	shipping "github.com/omamx/order-service/internal/gen/shipping/v2"
	"github.com/omamx/order-service/internal/persistence"
	"github.com/omamx/order-service/internal/shippingprovider"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type codShippingPeer struct{ shipping.ShippingServiceClient }

func (codShippingPeer) CalculateShippingFee(_ context.Context, in *shipping.CalculateShippingFeeRequest, _ ...grpc.CallOption) (*shipping.CalculateShippingFeeResponse, error) {
	return &shipping.CalculateShippingFeeResponse{ContractVersion: "order-3.2", RequestHash: in.RequestHash, QuoteVersion: 1, QuoteId: uuid.NewString(), QuoteExpiresAt: timestamppb.New(time.Now().Add(time.Minute)), ShippingFee: &common.Money{Units: 30000, CurrencyCode: "VND"}, Carrier: "FAKE", ServiceCode: "STANDARD"}, nil
}

type countingCatalogGRPC struct {
	catalogpb.CatalogServiceClient
	calls *int
}

func (m countingCatalogGRPC) ValidateCheckoutPricing(_ context.Context, in *catalogpb.ValidateCheckoutPricingRequest, _ ...grpc.CallOption) (*catalogpb.ValidateCheckoutPricingResponse, error) {
	*m.calls++
	return &catalogpb.ValidateCheckoutPricingResponse{
		IsValid: true,
		Items: []*catalogpb.ValidatedCheckoutItem{
			{
				SkuCode:                in.Items[0].SkuCode,
				ProductName:            "Fresh Catalog name",
				Quantity:               in.Items[0].Quantity,
				AuthoritativeUnitPrice: &common.Money{CurrencyCode: "VND", Units: 1000, Nanos: 0},
				NetWeight:              &common.Weight{DecimalValue: "500", Unit: common.WeightUnit_WEIGHT_UNIT_GRAM},
				PackagingType:          catalogpb.PackagingType_PACKAGING_TYPE_HOP_GIAY_KRAFT,
				IsSellable:             true,
				VariantVersion:         1,
				PriceVersion:           1,
			},
		},
		CanonicalSubtotal: &common.Money{CurrencyCode: "VND", Units: 1000 * int64(in.Items[0].Quantity), Nanos: 0},
		EvaluatedAt:       timestamppb.New(time.Now().UTC()),
	}, nil
}

func TestCatalogCODSnapshotsCollectionPolicyWithoutClaimingSettlement(t *testing.T) {
	calls := 0
	s := &Service{
		Catalog:  &catalogprovider.Adapter{Client: countingCatalogGRPC{calls: &calls}, Token: "token-012345678901234567890123456789"},
		Shipping: &shippingprovider.Adapter{Client: codShippingPeer{}},
	}
	quote := domain.Quote{ID: uuid.NewString(), Method: "COD", Items: []domain.Item{{SKU: "SKU-A", Quantity: 1}}, Address: domain.Address{Name: "TEST", Phone: "+84905123456", Province: "46", Ward: "19753", Street: "TEST"}}
	for _, policy := range []string{" blank ", strings.Repeat("x", 256)} {
		s.C.CODPolicyReference = policy
		if _, err := s.catalogTerms(context.Background(), quote); err == nil {
			t.Fatal("COD admitted without an explicit valid collection policy")
		}
	}
	if calls != 0 {
		t.Fatal("disabled COD contacted a provider")
	}
	s.C.CODPolicyReference = ""
	terms, err := s.catalogTerms(context.Background(), quote)
	if err != nil || terms.Payment.CODPolicyReference == nil || *terms.Payment.CODPolicyReference != "cod-collection-1.0" || terms.Payment.CollectAmount == nil || *terms.Payment.CollectAmount != 31000 || terms.Payment.ExpiresAt != nil || terms.Payment.Provider != nil || terms.Payment.ReceiverProfileID != nil {
		t.Fatal("COD must snapshot only the outstanding collection obligation", terms.Payment, err)
	}
	s.C.CODPolicyReference = "cod-custom-2"
	terms, err = s.catalogTerms(context.Background(), quote)
	if err != nil || terms.Payment.CODPolicyReference == nil || *terms.Payment.CODPolicyReference != "cod-custom-2" {
		t.Fatal("explicit COD collection policy was not snapshotted", terms.Payment, err)
	}
	quote.Method = "VIETQR"
	s.C.CODPolicyReference = ""
	terms, err = s.catalogTerms(context.Background(), quote)
	if err != nil || terms.Payment.CODPolicyReference != nil || terms.Payment.CollectAmount != nil {
		t.Fatal("COD admission policy affected VietQR", terms.Payment, err)
	}
}

type mockCatalogGRPC struct {
	catalogpb.CatalogServiceClient
}

func (mockCatalogGRPC) ValidateCheckoutPricing(_ context.Context, in *catalogpb.ValidateCheckoutPricingRequest, _ ...grpc.CallOption) (*catalogpb.ValidateCheckoutPricingResponse, error) {
	return &catalogpb.ValidateCheckoutPricingResponse{
		IsValid: true,
		Items: []*catalogpb.ValidatedCheckoutItem{
			{
				SkuCode:                in.Items[0].SkuCode,
				ProductName:            "gRPC Catalog Name",
				Quantity:               in.Items[0].Quantity,
				AuthoritativeUnitPrice: &common.Money{CurrencyCode: "VND", Units: 2000, Nanos: 0},
				NetWeight:              &common.Weight{DecimalValue: "500", Unit: common.WeightUnit_WEIGHT_UNIT_GRAM},
				PackagingType:          catalogpb.PackagingType_PACKAGING_TYPE_HOP_GIAY_KRAFT,
				IsSellable:             true,
				VariantVersion:         1,
				PriceVersion:           0,
			},
		},
		CanonicalSubtotal: &common.Money{CurrencyCode: "VND", Units: 2000 * int64(in.Items[0].Quantity), Nanos: 0},
		EvaluatedAt:       timestamppb.New(time.Now().UTC()),
	}, nil
}

func TestCatalogTermsUsesGRPCClientWithoutHTTP(t *testing.T) {
	s := &Service{
		Catalog:  &catalogprovider.Adapter{Client: mockCatalogGRPC{}, Token: "token-012345678901234567890123456789"},
		Shipping: &shippingprovider.Adapter{Client: codShippingPeer{}},
	}
	quote := domain.Quote{
		ID:      uuid.NewString(),
		Method:  "VIETQR",
		Items:   []domain.Item{{SKU: "PEER", Quantity: 2}},
		Address: domain.Address{Name: "TEST", Phone: "+84905123456", Province: "46", Ward: "19753", Street: "TEST"},
	}
	terms, err := s.catalogTerms(context.Background(), quote)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if terms.Money.Subtotal != 4000 || terms.Money.FinalAmount != 34000 || len(terms.Items) != 1 || terms.Items[0].Name != "gRPC Catalog Name" {
		t.Fatalf("unexpected gRPC catalog terms: %+v", terms)
	}
	if terms.Address.ProvinceName != "Thành phố Huế" || terms.Address.WardName != "Phường Phú Xuân" {
		t.Fatalf("snapshot contains codes instead of canonical names: %+v", terms.Address)
	}
	quote.Address.ProvinceName, quote.Address.WardName = "46", "19753"
	terms, err = s.catalogTerms(context.Background(), quote)
	if err != nil || terms.Address.ProvinceName != "Thành phố Huế" || terms.Address.WardName != "Phường Phú Xuân" {
		t.Fatalf("untrusted profile/display names reached snapshot: %+v, %v", terms.Address, err)
	}
	quote.Address.Province = "48"
	if _, err = s.catalogTerms(context.Background(), quote); err == nil {
		t.Fatal("snapshot accepted a ward from a different province")
	}
}

type replayShippingPeer struct {
	shipping.ShippingServiceClient
	key, hash string
	services  []string
	quote     shipping.CalculateShippingFeeResponse
}

func (p *replayShippingPeer) CalculateShippingFee(_ context.Context, in *shipping.CalculateShippingFeeRequest, _ ...grpc.CallOption) (*shipping.CalculateShippingFeeResponse, error) {
	p.services = append(p.services, in.GetServiceCode())
	if p.key == "" {
		p.key, p.hash = in.GetIdempotencyKey(), in.GetRequestHash()
		p.quote.RequestHash = p.hash
	}
	if p.key != in.GetIdempotencyKey() || p.hash != in.GetRequestHash() {
		return nil, status.Error(codes.AlreadyExists, "quote request changed")
	}
	return &p.quote, nil
}

func TestCheckoutRevalidatesBoundShippingQuoteWithOriginalSelection(t *testing.T) {
	for _, test := range []struct {
		name, requested    string
		legacy, changedFee bool
		wantServices       []string
	}{
		{name: "persisted STANDARD survives configuration change", requested: "STANDARD", wantServices: []string{"STANDARD", "STANDARD"}},
		{name: "persisted empty service survives configuration change", wantServices: []string{"", ""}},
		{name: "legacy STANDARD replays after a hash conflict", requested: "STANDARD", legacy: true, wantServices: []string{"STANDARD", "GHN_LIGHT", "STANDARD"}},
		{name: "legacy explicit service still replays directly", requested: "GHN_LIGHT", legacy: true, wantServices: []string{"GHN_LIGHT", "GHN_LIGHT"}},
		{name: "changed fee still rejects placement", requested: "STANDARD", changedFee: true, wantServices: []string{"STANDARD", "STANDARD"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			peer := &replayShippingPeer{quote: shipping.CalculateShippingFeeResponse{
				ContractVersion: "order-3.2", QuoteVersion: 1, QuoteId: uuid.NewString(),
				QuoteExpiresAt: timestamppb.New(time.Now().UTC().Add(time.Minute)),
				ShippingFee:    &common.Money{CurrencyCode: "VND", Units: 20900},
				Carrier:        "GHN", ServiceCode: "GHN_LIGHT",
			}}
			s := &Service{
				C:        Config{CatalogShippingCarrier: "GHN", CatalogShippingService: test.requested},
				Catalog:  &catalogprovider.Adapter{Client: mockCatalogGRPC{}},
				Shipping: &shippingprovider.Adapter{Client: peer},
			}
			q := domain.Quote{
				ID: uuid.NewString(), Method: "COD", Items: []domain.Item{{SKU: "PEER", Quantity: 1}},
				Address: domain.Address{Name: "TEST", Phone: "+84905123456", Province: "48", Ward: "20242", Street: "1 Đường Trần Phú"},
			}
			terms, err := s.catalogTerms(ctx, q)
			if err != nil {
				t.Fatal(err)
			}
			terms.Provenance = core.Provenance{QuoteID: q.ID}
			accepted := persistence.AcceptedCheckout{Terms: terms}
			if !test.legacy {
				selection := s.shippingQuoteSelection()
				accepted.ShippingQuoteSelection = &selection
			}
			encoded, err := json.Marshal(accepted)
			if err != nil {
				t.Fatal(err)
			}
			var persisted persistence.AcceptedCheckout
			if err := json.Unmarshal(encoded, &persisted); err != nil {
				t.Fatal(err)
			}
			s.C.CatalogShippingCarrier, s.C.CatalogShippingService = "FAKE", "DIFFERENT"
			if test.changedFee {
				peer.quote.ShippingFee.Units++
			}
			err = (coreSource{s}).Revalidate(ctx, persisted.Terms, persisted.ShippingQuoteSelection)
			if test.changedFee {
				if !errors.Is(err, persistence.ErrTermsChanged) {
					t.Fatalf("changed fee must fail revalidation, got %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(peer.services, test.wantServices) || terms.Shipping.ServiceCode != "GHN_LIGHT" {
				t.Fatalf("requested services = %v, stored resolved service = %s", peer.services, terms.Shipping.ServiceCode)
			}
		})
	}
}

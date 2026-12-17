package shippingprovider

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/omamx/order-service/internal/domain"
	common "github.com/omamx/order-service/internal/gen/common/v1"
	api "github.com/omamx/order-service/internal/gen/shipping/v2"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type addressQuotePeer struct {
	api.ShippingServiceClient
	calls    int
	t        *testing.T
	lastHash string
}

func (p *addressQuotePeer) CalculateShippingFee(_ context.Context, in *api.CalculateShippingFeeRequest, _ ...grpc.CallOption) (*api.CalculateShippingFeeResponse, error) {
	p.calls++
	if in.DestinationAddress.Ward != "Phường Phú Xuân" || in.DestinationAddress.Province != "Thành phố Huế" || in.DestinationAddress.District != "" {
		p.t.Fatalf("Shipping must receive canonical two-tier names: %+v", in.DestinationAddress)
	}
	if p.lastHash != "" && p.lastHash != in.RequestHash {
		p.t.Fatal("untrusted display labels changed quote/revalidation hash")
	}
	p.lastHash = in.RequestHash
	return &api.CalculateShippingFeeResponse{ContractVersion: "order-3.2", RequestHash: in.RequestHash, QuoteVersion: 1, QuoteId: uuid.NewString(), QuoteExpiresAt: timestamppb.New(time.Now().Add(time.Hour)), ShippingFee: &common.Money{CurrencyCode: "VND", Units: 32000}, Carrier: "GHN", ServiceCode: "GHN_LIGHT"}, nil
}

func TestQuoteResolvesNamesBeforeHashAndRPC(t *testing.T) {
	peer := &addressQuotePeer{t: t}
	adapter := &Adapter{Client: peer, Token: "test-only"}
	address := domain.Address{Name: "Test", Phone: "+84905123456", Street: "Test street", Province: "46", Ward: "19753"}
	for _, label := range []string{"", "19753", "Untrusted display label"} {
		address.WardName, address.ProvinceName = label, label
		if _, err := adapter.Quote(context.Background(), address, 500, "GHN", "STANDARD", "HUE", "same-key"); err != nil {
			t.Fatal(err)
		}
	}
	address.Province = "48"
	if _, err := adapter.Quote(context.Background(), address, 500, "GHN", "STANDARD", "HUE", "other-key"); err == nil || peer.calls != 3 {
		t.Fatal("cross-province codes reached Shipping")
	}
}

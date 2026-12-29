package app

import (
	"github.com/omamx/order-service/internal/domain/core"
	packing "github.com/omamx/order-service/internal/gen/packing/v1"
	"testing"
)

func TestFulfillmentShipmentRequestUsesSnapshotNamesNotCodes(t *testing.T) {
	snapshot := core.SnapshotInput{Address: core.ShippingAddress{RecipientName: "TEST", PhoneE164: "+84900000001", Street: "Test street", WardCode: "19753", ProvinceCode: "46", WardName: "Phường Phú Xuân", ProvinceName: "Thành phố Huế"}, Shipping: core.ShippingTerms{CarrierCode: "GHN", ServiceCode: "GHN_LIGHT"}, Provenance: core.Provenance{ItemsDigest: "digest"}}
	proof := &packing.PackageRevision{PackageId: "package-test", OrderId: "order-test", ReadyGeneration: 2, ItemsDigest: "digest", SealCode: "seal", Parcel: &packing.ParcelMeasurements{WeightGrams: 500, LengthCm: 20, WidthCm: 15, HeightCm: 10}}
	request, err := fulfillmentShipmentRequest(snapshot, proof)
	if err != nil {
		t.Fatal(err)
	}
	if request.DestinationAddress.Ward != snapshot.Address.WardName || request.DestinationAddress.Province != snapshot.Address.ProvinceName {
		t.Fatalf("create request leaked administrative codes: %+v", request.DestinationAddress)
	}
	if request.DestinationAddress.District != "" || request.DestinationAddress.StreetAddress != snapshot.Address.Street || request.IdempotencyKey != "fulfillment:shipment:package-test" {
		t.Fatal("handoff address/idempotency changed", request)
	}
}

func TestFulfillmentShipmentRequestUsesPinnedPaymentTerms(t *testing.T) {
	proof := &packing.PackageRevision{
		PackageId: "package-test", OrderId: "order-test", WarehouseId: "warehouse-test", ItemsDigest: "digest",
		ReadyGeneration: 2, Parcel: &packing.ParcelMeasurements{WeightGrams: 500, LengthCm: 20, WidthCm: 15, HeightCm: 10},
	}
	for _, tc := range []struct {
		method  string
		collect int64
	}{
		{method: "COD", collect: 372000},
		{method: "VIETQR", collect: 0},
	} {
		t.Run(tc.method, func(t *testing.T) {
			snapshot := core.SnapshotInput{
				WarehouseID: "warehouse-test", Provenance: core.Provenance{ItemsDigest: "digest"},
				Payment: core.PaymentTerms{Method: tc.method},
				Money:   core.SnapshotMoney{Currency: "VND", Subtotal: 345000, ShippingFee: 27000, FinalAmount: 372000},
			}
			if tc.method == "COD" {
				snapshot.Payment.CollectAmount = &tc.collect
			}
			request, err := fulfillmentShipmentRequest(snapshot, proof)
			if err != nil {
				t.Fatal(err)
			}
			if request.CodAmount.CurrencyCode != "VND" || request.CodAmount.Units != tc.collect ||
				request.CheckoutShippingFee.Units != 27000 || request.IdempotencyKey != "fulfillment:shipment:package-test" {
				t.Fatal("incorrect collection terms or retry identity", request)
			}
			snapshot.Provenance.ItemsDigest = "different"
			if _, err = fulfillmentShipmentRequest(snapshot, proof); err == nil {
				t.Fatal("accepted a packing proof for different items")
			}
		})
	}
}

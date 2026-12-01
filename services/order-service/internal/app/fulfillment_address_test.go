package app

import (
	"github.com/omamx/order-service/internal/domain/core"
	packing "github.com/omamx/order-service/internal/gen/packing/v1"
	"testing"
)

func TestFulfillmentShipmentRequestUsesSnapshotNamesNotCodes(t *testing.T) {
	snapshot := core.SnapshotInput{Address: core.ShippingAddress{RecipientName: "TEST", PhoneE164: "+84900000001", Street: "Test street", WardCode: "19753", ProvinceCode: "46", WardName: "Phường Phú Xuân", ProvinceName: "Thành phố Huế"}, Shipping: core.ShippingTerms{CarrierCode: "GHN", ServiceCode: "GHN_LIGHT"}}
	proof := &packing.PackageRevision{PackageId: "package-test", OrderId: "order-test", ReadyGeneration: 2, ItemsDigest: "digest", SealCode: "seal", Parcel: &packing.ParcelMeasurements{WeightGrams: 500, LengthCm: 20, WidthCm: 15, HeightCm: 10}}
	request := fulfillmentShipmentRequest(snapshot, proof)
	if request.DestinationAddress.Ward != snapshot.Address.WardName || request.DestinationAddress.Province != snapshot.Address.ProvinceName {
		t.Fatalf("create request leaked administrative codes: %+v", request.DestinationAddress)
	}
	if request.DestinationAddress.District != "" || request.DestinationAddress.StreetAddress != snapshot.Address.Street || request.IdempotencyKey != "fulfillment:shipment:package-test" {
		t.Fatal("handoff address/idempotency changed", request)
	}
}

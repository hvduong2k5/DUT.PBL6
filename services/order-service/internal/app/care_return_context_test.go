package app

import (
	"github.com/google/uuid"
	"github.com/omamx/order-service/internal/domain/core"
	common "github.com/omamx/order-service/internal/gen/common/v1"
	shipping "github.com/omamx/order-service/internal/gen/shipping/v2"
	"google.golang.org/protobuf/proto"
	"testing"
	"time"
)

func TestCareReturnContextUsesPrincipalAndMerchandiseOnlyCeilings(t *testing.T) {
	snapshot := f36CoreSnapshot()
	snapshot.Channel = "D2C_WEB"
	snapshot.OrderID = uuid.NewString()
	snapshot.Items[0].LineID = uuid.NewString()
	now := time.Now().UTC()
	principal := uuid.NewString()
	record := core.StateRecord{Owner: core.Owner{Kind: "CUSTOMER", PrincipalID: principal}, State: core.Delivered, FirstPaid: true,
		Reservation: core.ResourceProof{State: "COMMITTED"}, Allocation: core.AllocationEvidence{AllocationID: uuid.NewString(), Amount: snapshot.Money.FinalAmount},
		Fulfillment: core.FulfillmentRecord{Generation: 1, Seal: "verified-seal", DeliveredAt: now.Add(-time.Hour)}}
	parcel := &shipping.CreateShipmentRequest{OrderId: snapshot.OrderID, PackageId: uuid.NewString(), ReadyGeneration: 1, SealCode: record.Fulfillment.Seal, ItemsDigest: string(snapshot.Provenance.ItemsDigest),
		ParcelWeight: &common.Weight{DecimalValue: "1250", Unit: common.WeightUnit_WEIGHT_UNIT_GRAM}, ParcelDimensions: &shipping.ParcelDimensions{LengthCm: 30, WidthCm: 20, HeightCm: 10}}
	destination := CareReturnAddress{Name: "Return warehouse", Phone: "0900000000", Street: "1 Test", Ward: "Test ward", Province: "Test province", CountryCode: "VN"}
	out, err := buildCareReturnContext(snapshot, record, "ORD-TEST", now, destination, parcel)
	if err != nil {
		t.Fatal(err)
	}
	if out.CustomerID != principal || out.Lines[0].RefundableUnitCeilingMinor != 85000 || out.Lines[0].PurchasedQuantity != 2 || out.Parcel.WeightGrams != 1250 || !out.EligibilityExpiresAt.Equal(record.Fulfillment.DeliveredAt.Add(48*time.Hour)) {
		t.Fatalf("wrong context: %+v", out)
	}
	if out.Lines[0].RefundableUnitCeilingMinor*out.Lines[0].PurchasedQuantity != snapshot.Money.Subtotal {
		t.Fatal("shipping leaked into merchandise ceiling")
	}
	t.Run("single unit voucher excludes shipping and discount", func(t *testing.T) {
		s, r := snapshot, record
		s.SchemaVersion = "1.1"
		s.Items = append([]core.SnapshotItem(nil), snapshot.Items...)
		s.Items[0].Quantity = 1
		s.Money.Subtotal = s.Items[0].UnitPrice
		s.Voucher = &core.VoucherTerms{Kind: "FIXED_AMOUNT", Amount: 5000}
		s.Money.MerchandiseDiscount = 5000
		s.Money.FinalAmount = s.Money.Subtotal + s.Money.ShippingFee - 5000
		r.Allocation.Amount = s.Money.FinalAmount
		out, err := buildCareReturnContext(s, r, "ORD", now, destination, parcel)
		if err != nil || out.Lines[0].RefundableUnitCeilingMinor != 80000 {
			t.Fatal("incorrect discounted merchandise ceiling", err)
		}
		s.Voucher.Amount++
		if careDiscountEligible(s) {
			t.Fatal("inconsistent discount")
		}
		s.Voucher.Amount--
		s.Items[0].Quantity++
		if careDiscountEligible(s) {
			t.Fatal("unallocated discount")
		}
	})
	for _, name := range []string{"discount", "shipping discount", "COD", "not delivered", "unpaid", "blocked", "expired", "future delivery", "missing destination", "numeric address", "wrong package", "missing dimensions"} {
		t.Run(name, func(t *testing.T) {
			s, r, p, d := snapshot, record, proto.Clone(parcel).(*shipping.CreateShipmentRequest), destination
			switch name {
			case "discount":
				s.Money.MerchandiseDiscount = 1
			case "shipping discount":
				s.Money.ShippingDiscount = 1
			case "COD":
				s.Payment.Method = "COD"
			case "not delivered":
				r.State = core.Shipped
			case "unpaid":
				r.FirstPaid = false
			case "blocked":
				r.Blocks = core.RefundBlock
			case "expired":
				r.Fulfillment.DeliveredAt = now.Add(-48 * time.Hour)
			case "future delivery":
				r.Fulfillment.DeliveredAt = now.Add(time.Second)
			case "missing destination":
				d = CareReturnAddress{}
			case "numeric address":
				s.Address.WardName = s.Address.WardCode
			case "wrong package":
				p.OrderId = uuid.NewString()
			case "missing dimensions":
				p.ParcelDimensions = nil
			}
			if _, err := buildCareReturnContext(s, r, "ORD", now, d, p); err == nil {
				t.Fatal("unsafe context accepted")
			}
		})
	}
}

package domain_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/omamx/procurement-service/internal/domain"
)

func TestEverySupportedMaterialCanBeReceivedAndBuildCanonicalEvent(t *testing.T) {
	for _, unit := range []string{"kg", "g", "gram", "unit", "piece"} {
		t.Run(unit, func(t *testing.T) {
			material, err := domain.NewRawMaterial(strings.Repeat("A", 50), "Material", unit, "")
			if err != nil {
				t.Fatal(err)
			}
			po, _ := receiptFixture(t)
			po.Lines[0].MaterialCode = material.Code
			po.Lines[0].Unit = material.BaseUnit
			receipt, err := domain.NewGoodsReceipt("GR-BOUNDARY", po, "WH-01", "receiver", "", []domain.GoodsReceiptLineInput{{PurchaseOrderLineID: po.Lines[0].ID, MaterialID: po.Lines[0].MaterialID, QuantityReceived: "2"}})
			if err != nil {
				t.Fatal(err)
			}
			err = receipt.Inspect("inspector", []domain.GoodsReceiptInspectionLine{{GoodsReceiptLineID: receipt.Lines[0].ID, QuantityAccepted: "2", QuantityRejected: "0"}})
			if err != nil {
				t.Fatal(err)
			}
			events, err := domain.BuildGoodsReceivedEvents(receipt)
			if err != nil || len(events) != 1 {
				t.Fatalf("unit=%s events=%v err=%v", unit, events, err)
			}
			if events[0].Data.SKUCode != material.Code || events[0].Data.Unit != material.BaseUnit {
				t.Fatal("event identifiers changed")
			}
		})
	}
}

func TestUnreceivableMasterDataAndLegacyReceiptsFailAtAdmission(t *testing.T) {
	for _, bad := range []struct{ code, unit, quantity string }{
		{strings.Repeat("A", 51), "KG", "2"}, {strings.Repeat("B", 80), "KG", "2"}, {"RICE", "L", "2"},
		{"RICE", "GRAM", "0.5"}, {"RICE", "KG", "0.000001"}, {"RICE", "UNIT", "2147483648"},
	} {
		po, _ := receiptFixture(t)
		po.Lines[0].MaterialCode = bad.code
		po.Lines[0].Unit = bad.unit
		_, err := domain.NewGoodsReceipt("GR-INVALID", po, "WH-01", "receiver", "", []domain.GoodsReceiptLineInput{{PurchaseOrderLineID: po.Lines[0].ID, MaterialID: po.Lines[0].MaterialID, QuantityReceived: bad.quantity}})
		if !errors.Is(err, domain.ErrInvalidArgument) {
			t.Fatalf("legacy admission %+v: %v", bad, err)
		}
		if len(bad.code) > 50 || bad.unit == "L" {
			if _, err := domain.NewRawMaterial(bad.code, "Material", bad.unit, ""); !errors.Is(err, domain.ErrInvalidArgument) {
				t.Fatalf("master admission %+v: %v", bad, err)
			}
		}
	}
}

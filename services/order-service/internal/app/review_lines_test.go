package app

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/omamx/order-service/internal/domain/core"
)

func TestVerifiedReviewLines(t *testing.T) {
	now := time.Now()
	id := uuid.New()
	item := core.SnapshotItem{LineID: uuid.NewString(), SKU: "QA-01", Quantity: 3}
	snapshot := core.SnapshotInput{Channel: "D2C_WEB", Items: []core.SnapshotItem{item}}
	record := core.StateRecord{Owner: core.Owner{Kind: "CUSTOMER", PrincipalID: id.String()}, State: core.Completed}
	check := func(want int) {
		t.Helper()
		lines := verifiedReviewLines(snapshot, record, id, now)
		if lines == nil || len(lines) != want || want == 1 && lines[0] != (ReviewLine{ID: item.LineID, SKU: item.SKU}) {
			t.Fatalf("unexpected lines %#v", lines)
		}
	}
	check(0)
	record.Fulfillment.DeliveredAt = now.Add(time.Hour)
	check(0)
	record.Fulfillment.DeliveredAt = now.Add(-90 * 24 * time.Hour)
	check(1)
	record.State = core.Delivered
	record.Fulfillment.DeliveredAt = now
	check(1)
	snapshot.Channel = "B2B"
	check(0)
	snapshot.Channel = "D2C_WEB"
	record.Owner.Kind = "GUEST"
	check(0)
	record.Owner.Kind = "CUSTOMER"
	record.Owner.PrincipalID = uuid.NewString()
	check(0)
}

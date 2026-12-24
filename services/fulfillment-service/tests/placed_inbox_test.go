package tests

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/google/uuid"
)

func TestPlacedDispositionOnSharedOrderTopic(t *testing.T) {
	s, in := fixture(t)
	raw, err := os.ReadFile("../../../packages/events/examples/order/v3/placed.json")
	if err != nil {
		t.Fatal(err)
	}
	order := in.Inputs.OrderID
	ctx := context.Background()
	for i, name := range []string{"online", "cod", "bad-source", "bad-key", "bad-stock", "ready-fields", "unknown", "bad-topic", "bad-trace", "trailing", "wrong-subject", "missing-ordinal"} {
		t.Run(name, func(t *testing.T) {
			var doc map[string]any
			if err := json.Unmarshal(raw, &doc); err != nil {
				t.Fatal(err)
			}
			id := uuid.NewString()
			doc["id"] = id
			doc["subject"] = "order:" + order
			data := doc["data"].(map[string]any)
			data["aggregate_id"] = order
			key, topic, want := order, "order.events.v3", "QUARANTINED"
			switch name {
			case "online":
				want = "IGNORED"
			case "cod":
				data["status"], data["payment_status"], data["stock_status"] = "CONFIRMED_COD", "UNPAID", "COMMITTED"
				want = "IGNORED"
			case "bad-source":
				doc["source"] = "https://invalid.example"
			case "bad-key":
				key = uuid.NewString()
			case "bad-stock":
				data["stock_status"] = "COMMITTED"
			case "ready-fields":
				data["ready_generation"] = 0
			case "unknown":
				doc["type"] = "vn.omama.order.unknown.v3"
			case "bad-topic":
				topic = "other"
			case "bad-trace":
				doc["traceparent"] = "invalid"
			case "wrong-subject":
				doc["subject"] = "order:" + uuid.NewString()
			case "missing-ordinal":
				delete(data, "ordinal")
			}
			b, err := json.Marshal(doc)
			if err != nil {
				t.Fatal(err)
			}
			if name == "trailing" {
				b = append(b, []byte("{}")...)
			}
			for j := 0; j < 2; j++ {
				if err = s.IngestReady(ctx, b, []byte(key), topic, 0, int64(i*2+j)); err != nil {
					t.Fatal(err)
				}
			}
			var got string
			if err = pool.QueryRow(ctx, "SELECT disposition FROM fulfillment.inbox WHERE event_id=$1", id).Scan(&got); err != nil || got != want {
				t.Fatalf("got %s want %s: %v", got, want, err)
			}
		})
	}
	var jobs int
	if err = pool.QueryRow(ctx, "SELECT count(*) FROM fulfillment.jobs WHERE kind='READY_ADMISSION' AND order_id=$1", order).Scan(&jobs); err != nil || jobs != 0 {
		t.Fatalf("unexpected admissions %d: %v", jobs, err)
	}
}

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

func TestOrderFactDispositions(t *testing.T) {
	s, in := fixture(t)
	ctx := context.Background()
	order := in.Inputs.OrderID
	for _, tc := range []struct{ name, kind, reason string }{
		{"paid", "paid", "ORDER_PAID"},
		{"voucher", "paid", "ORDER_PAID"},
		{"bad-voucher", "paid", ""},
		{"missing-voucher", "paid", ""},
		{"bad-stock-decision", "paid", ""},
		{"cancelled", "cancelled", "ORDER_CANCELLED"},
		{"bad-compensation", "cancelled", ""},
		{"bad-cancellation-id", "cancelled", ""},
		{"completed", "completed", "ORDER_COMPLETED"},
		{"bad-completion", "completed", ""},
		{"unknown-field", "completed", ""},
		{"unsupported-version", "cancelled", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := os.ReadFile("../../../packages/events/examples/order/v3/" + tc.kind + ".json")
			if err != nil {
				t.Fatal(err)
			}
			var event map[string]any
			if err = json.Unmarshal(raw, &event); err != nil {
				t.Fatal(err)
			}
			id := uuid.NewString()
			event["id"] = id
			event["subject"] = "order:" + order
			data := event["data"].(map[string]any)
			data["aggregate_id"] = order
			switch tc.name {
			case "voucher":
				data["voucher_finalization"] = map[string]string{"hold_id": uuid.NewString(), "decision_id": "fixture"}
			case "bad-voucher":
				data["voucher_finalization"] = map[string]string{"hold_id": uuid.NewString()}
			case "missing-voucher":
				delete(data, "voucher_finalization")
			case "bad-stock-decision":
				data["stock_decision_id"] = ""
			case "bad-compensation":
				data["compensation_status"] = "INVALID"
			case "bad-cancellation-id":
				data["cancellation_id"] = "invalid"
			case "bad-completion":
				data["completion_decision_id"] = nil
			case "unknown-field":
				data["ready_generation"] = 1
			case "unsupported-version":
				event["type"] = "vn.omama.order.cancelled.v2"
			}
			b, err := json.Marshal(event)
			if err != nil {
				t.Fatal(err)
			}
			for n := 0; n < 2; n++ {
				if err = s.IngestReady(ctx, b, []byte(order), "order.events.v3", 0, int64(n)); err != nil {
					t.Fatal(err)
				}
			}
			var state, reason string
			if err = pool.QueryRow(ctx, "SELECT disposition,reason_code FROM fulfillment.inbox WHERE source=$1 AND event_id=$2", event["source"], id).Scan(&state, &reason); err != nil {
				t.Fatal(err)
			}
			if tc.reason == "" {
				if state != "QUARANTINED" || reason != "INVALID_READY_EVENT" {
					t.Fatal(state, reason)
				}
			} else if state != "IGNORED" || reason != tc.reason {
				t.Fatal(state, reason)
			}
		})
	}
	var jobs int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM fulfillment.jobs WHERE order_id=$1", order).Scan(&jobs); err != nil || jobs != 0 {
		t.Fatal("unexpected jobs", jobs, err)
	}
}

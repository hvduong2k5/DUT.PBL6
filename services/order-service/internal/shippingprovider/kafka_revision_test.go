//go:build shippingdrill

package shippingprovider

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/segmentio/kafka-go"
)

// Run by the Shipping replay drill with the actual provider listening on loopback.
func TestShippingKafkaRevision(t *testing.T) {
	target := os.Getenv("DRILL_SHIPPING_TARGET")
	if target == "" {
		t.Fatal("requires disposable Shipping provider")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	adapter, conn, err := Dial(ctx, target, "shipping-ci-fixture-only-0000000000", os.Getenv("DRILL_SHIPPING_CERT"), "shipping.test", false)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	reader := kafka.NewReader(kafka.ReaderConfig{Brokers: []string{"127.0.0.1:9092"}, Topic: "shipping.events.v2", Partition: 0})
	defer reader.Close()
	msg, err := reader.ReadMessage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		event, err := adapter.Notification(ctx, msg.Value)
		if err != nil {
			t.Fatal(err)
		}
		if event.Type != "SHIPMENT_CREATED" || event.OrderID != os.Getenv("DRILL_ORDER") || event.Seal != os.Getenv("DRILL_SEAL") || event.ResourceID != string(msg.Key) || event.ID != os.Getenv("DRILL_EVENT") {
			t.Fatal("notification and authenticated revision differ")
		}
	}
	t.Log("Order verified the Kafka notification twice against Shipping v2 over TLS")
}

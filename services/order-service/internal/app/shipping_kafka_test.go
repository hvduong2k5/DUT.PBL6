//go:build shippingdrill

package app

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omamx/order-service/internal/persistence"
	"github.com/omamx/order-service/internal/shippingprovider"
	"github.com/segmentio/kafka-go"
)

func TestShippingKafkaRevision(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	schema := os.Getenv("DRILL_ORDER_SCHEMA")
	if !strings.HasPrefix(schema, "core_pr2_") {
		t.Fatal("requires disposable order schema")
	}
	cfg, err := pgxpool.ParseConfig(os.Getenv("ORDER_CORE_TEST_DATABASE"))
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	cipher, err := persistence.NewCipher("test-key", map[string][]byte{"test-key": bytes.Repeat([]byte{7}, 32)})
	if err != nil {
		t.Fatal(err)
	}
	store, err := persistence.NewStore(db, cipher, bytes.Repeat([]byte{8}, 32))
	if err != nil {
		t.Fatal(err)
	}
	adapter, conn, err := shippingprovider.Dial(ctx, os.Getenv("DRILL_SHIPPING_TARGET"), "shipping-ci-fixture-only-0000000000", os.Getenv("DRILL_SHIPPING_CERT"), "shipping.test", false)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	service := &Service{DB: db, CoreCheckout: &persistence.CheckoutRuntime{Store: store}, Payment: &persistence.Payment{Store: store}, Shipping: adapter}
	service.C.InternalToken = strings.Repeat("t", 40)
	r := kafka.NewReader(kafka.ReaderConfig{Brokers: []string{"127.0.0.1:9092"}, Topic: "shipping.events.v2", Partition: 0, MinBytes: 1, MaxBytes: 1 << 20, MaxWait: time.Second})
	defer r.Close()
	msg, err := r.ReadMessage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	event, err := adapter.Notification(ctx, msg.Value)
	if err != nil || event.Type != "SHIPMENT_CREATED" || event.OrderID != os.Getenv("DRILL_PLACED_ORDER") || event.Seal != os.Getenv("DRILL_SEAL") || event.ResourceID != string(msg.Key) || event.ID != os.Getenv("DRILL_EVENT") {
		t.Fatal("wrong notification", err)
	}
	type outcome struct {
		result string
		err    error
	}
	results := make(chan outcome, 2)
	for i := 0; i < 2; i++ {
		go func() { res, err := service.ProcessShippingNotification(ctx, msg.Value); results <- outcome{res, err} }()
	}
	for i := 0; i < 2; i++ {
		v := <-results
		if v.err != nil || v.result != "APPLIED" {
			t.Errorf("concurrent delivery: %s %v", v.result, v.err)
		}
	}
	if res, err := service.ProcessShippingNotification(ctx, msg.Value); err != nil || res != "APPLIED" {
		t.Fatal("sequential replay", res, err)
	}
	t.Log("Order ProcessShippingNotification applied two concurrent deliveries and one sequential replay")
}

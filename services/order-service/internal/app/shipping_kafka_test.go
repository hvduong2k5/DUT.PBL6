//go:build shippingdrill

package app

import (
	"bytes"
	"context"
	"crypto/aes"
	stdcipher "crypto/cipher"
	"github.com/omamx/order-service/internal/fulfillmentprovider"
	"google.golang.org/protobuf/proto"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	api "github.com/omamx/order-service/internal/gen/shipping/v2"
	"github.com/omamx/order-service/internal/persistence"
	"github.com/omamx/order-service/internal/shippingprovider"
	"github.com/segmentio/kafka-go"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Lose the second lookup, after the adapter has verified the initial notification.
// Pause the next delivery at the RPC boundary while the test reads the group offset.
type proofOutage struct {
	api.ShippingServiceClient
	calls  atomic.Int32
	retry  chan struct{}
	resume chan struct{}
}

func (p *proofOutage) GetShipmentRevision(ctx context.Context, req *api.GetShipmentRevisionRequest, opts ...grpc.CallOption) (*api.ShipmentRevision, error) {
	switch p.calls.Add(1) {
	case 2:
		return nil, status.Error(codes.Unavailable, "temporary proof outage")
	case 3:
		close(p.retry)
		select {
		case <-p.resume:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return p.ShippingServiceClient.GetShipmentRevision(ctx, req, opts...)
}

func verifyShippingCommit(t *testing.T, ctx context.Context, s *Service, db *pgxpool.Pool) {
	t.Helper()
	const topic = "shipping.events.v2"
	s.C.Kafka = os.Getenv("KAFKA_BROKERS")
	s.C.ConsumerGroup = "order-drill"
	group := consumerGroup(s.C) + "-shipping-v2"
	peer := &proofOutage{ShippingServiceClient: s.Shipping.Client, retry: make(chan struct{}), resume: make(chan struct{})}
	s.Shipping.Client = peer
	client := kafka.Client{Transport: &kafka.Transport{TLS: s.C.KafkaTLS}, Addr: kafka.TCP(s.C.Kafka), Timeout: 2 * time.Second}
	offset := func() int64 {
		resp, err := client.OffsetFetch(ctx, &kafka.OffsetFetchRequest{GroupID: group, Topics: map[string][]int{topic: {0}}})
		if err != nil {
			t.Fatal(err)
		}
		parts := resp.Topics[topic]
		if resp.Error != nil || len(parts) != 1 || parts[0].Error != nil {
			t.Fatalf("cannot verify group offset: %+v", resp)
		}
		return parts[0].CommittedOffset
	}
	checkState := func(applied bool) {
		t.Helper()
		var orderLinked, handoffLinked, inbox, history bool
		err := db.QueryRow(ctx, `SELECT o.shipment_id IS NOT NULL,
 h.shipment_id IS NOT NULL AND h.shipment_id::text=o.shipment_id,
 EXISTS (SELECT 1 FROM inbox WHERE source='core:shipping' AND event_id=$2 AND status='APPLIED'),
 EXISTS (SELECT 1 FROM order_history WHERE order_id=o.id AND reason='SHIPMENT_CREATED')
 FROM orders o JOIN fulfillment_shipping_handoffs h ON o.id=h.order_id WHERE o.id=$1`, os.Getenv("DRILL_PLACED_ORDER"), os.Getenv("DRILL_EVENT")).Scan(&orderLinked, &handoffLinked, &inbox, &history)
		if err != nil {
			t.Fatal(err)
		}
		if orderLinked != applied || handoffLinked != applied || inbox != applied || history != applied {
			t.Fatalf("expected applied=%t, got order=%t handoff=%t inbox=%t history=%t", applied, orderLinked, handoffLinked, inbox, history)
		}
	}
	run, cancel := context.WithCancel(ctx)
	s.stop.Add(1)
	go s.consumeShipping(run)
	defer func() { cancel(); s.stop.Wait(); s.Shipping.Client = peer.ShippingServiceClient }()
	select {
	case <-peer.retry:
	case <-ctx.Done():
		t.Fatal("no retry after failed proof lookup")
	}
	before := offset()
	checkState(false)
	if before > 0 {
		t.Fatalf("premature commit or application at offset %d", before)
	}
	close(peer.resume)
	for offset() != 1 {
		select {
		case <-ctx.Done():
			t.Fatal("consumer did not commit after recovery")
		case <-time.After(100 * time.Millisecond):
		}
	}
	checkState(true)
	if peer.calls.Load() != 4 {
		t.Fatalf("unexpected durable state or lookup count %d", peer.calls.Load())
	}
	t.Logf("Order Kafka offset before recovery=%d after=1 proof_calls=4 durable_link=true", before)
}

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
	service.C.KafkaTLS, err = loadKafkaTLS()
	if err != nil || service.C.KafkaTLS == nil || len(service.C.KafkaTLS.Certificates) != 1 {
		t.Fatalf("require mTLS: %v", err)
	}
	verifyShippingCommit(t, ctx, service, db)
	r := service.newKafkaReader(kafka.ReaderConfig{Topic: "shipping.events.v2", Partition: 0, MinBytes: 1, MaxBytes: 1 << 20, MaxWait: time.Second})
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

func TestPublishOrderReady(t *testing.T) {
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

	c := Config{Kafka: os.Getenv("KAFKA_BROKERS")}
	c.KafkaTLS, err = loadKafkaTLS()
	if err != nil || c.KafkaTLS == nil || len(c.KafkaTLS.Certificates) != 1 || c.Kafka != "127.0.0.1:9095" {
		t.Fatal("isolated mTLS required", err)
	}
	svc := Service{C: c, CoreCheckout: &persistence.CheckoutRuntime{Store: store}, Writer: c.newKafkaWriter()}
	defer svc.Writer.Close()
	for i := 0; i < 3; i++ {
		worked, e := svc.PublishCoreOne(ctx)
		if e != nil || worked != (i < 2) {
			t.Fatal("expected placed and ready only", i, worked, e)
		}
	}
}
func TestOrderPackingProofTLS(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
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

	c := Config{Kafka: os.Getenv("KAFKA_BROKERS")}
	c.KafkaTLS, err = loadKafkaTLS()
	if err != nil || c.KafkaTLS == nil || len(c.KafkaTLS.Certificates) != 1 || c.Kafka != "127.0.0.1:9095" {
		t.Fatal("isolated mTLS required", err)
	}

	peer, conn, err := fulfillmentprovider.Dial(os.Getenv("DRILL_FULFILLMENT_TARGET"), "order-fixture-only-fulfillment-0000000000000", filepath.Join(os.Getenv("RUNNER_TEMP"), "fulfillment.crt"), "fulfillment.test", false)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	block, err := aes.NewCipher(bytes.Repeat([]byte{9}, 32))
	if err != nil {
		t.Fatal(err)
	}
	aead, err := stdcipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	c.InternalToken = strings.Repeat("t", 40)
	c.ConsumerGroup = "order-packing-drill"
	s := &Service{C: c, DB: db, CoreCheckout: &persistence.CheckoutRuntime{Store: store}, Payment: &persistence.Payment{Store: store}, Fulfillment: peer, AEAD: aead}
	client := kafka.Client{Transport: &kafka.Transport{TLS: c.KafkaTLS}, Addr: kafka.TCP(c.Kafka), Timeout: 2 * time.Second}
	for i, topic := range []string{"fulfillment.task.events.v1", "fulfillment.events.v2"} {
		group := consumerGroup(c) + "-" + topic
		s.stop.Add(1)
		go s.consumeFulfillment(ctx, topic)
		for {
			if ctx.Err() != nil {
				t.Fatal("commit timeout", topic)
			}
			resp, e := client.OffsetFetch(ctx, &kafka.OffsetFetchRequest{GroupID: group, Topics: map[string][]int{topic: {0}}})
			if e == nil && resp.Error == nil && len(resp.Topics[topic]) == 1 && resp.Topics[topic][0].Error == nil && resp.Topics[topic][0].CommittedOffset == int64(i+1) {
				break
			}
			time.Sleep(150 * time.Millisecond)
		}
	}
	var enc []byte
	var pkg string
	if err = db.QueryRow(ctx, "SELECT request_cipher,package_id FROM fulfillment_shipping_handoffs WHERE order_id=$1", os.Getenv("DRILL_PLACED_ORDER")).Scan(&enc, &pkg); err != nil {
		t.Fatal("no handoff", err)
	}
	var b []byte
	if err = s.Open(enc, &b); err != nil {
		t.Fatal(err)
	}
	var req api.CreateShipmentRequest
	if err = proto.Unmarshal(b, &req); err != nil || req.PackageId != pkg || req.OrderId != os.Getenv("DRILL_PLACED_ORDER") || req.IdempotencyKey != "fulfillment:shipment:"+pkg {
		t.Fatal("invalid encrypted handoff", err)
	}
	cancel()
	s.stop.Wait()
	t.Log("Fulfillment offsets accepted=1 sealed=2 encrypted handoff verified")
}

//go:build shippingdrill

package worker

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/omamx/shipping-service/internal/application"
	"github.com/omamx/shipping-service/internal/audit"
	"github.com/omamx/shipping-service/internal/carrier"
	"github.com/omamx/shipping-service/internal/domain"
	api "github.com/omamx/shipping-service/internal/gen/shipping/v2"
	broker "github.com/omamx/shipping-service/internal/infrastructure/kafka"
	"github.com/omamx/shipping-service/internal/repository/postgres"
	"github.com/omamx/shipping-service/internal/transport/grpcapi"
	"github.com/rs/zerolog"
	"github.com/segmentio/kafka-go"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
)

type recoveringSnapshot struct {
	calls      atomic.Int32
	generation int64
}

func (s *recoveringSnapshot) GetShippingSnapshot(_ context.Context, order, pkg string) (application.OrderShippingSnapshot, error) {
	if s.calls.Add(1) == 1 {
		return application.OrderShippingSnapshot{}, status.Error(codes.Unavailable, "temporary snapshot outage")
	}
	return application.OrderShippingSnapshot{
		OrderID: order, PackageID: pkg, EligibleForShipping: true, SnapshotVersion: 1, ReadyGeneration: s.generation,
		ItemsDigest: strings.Repeat("a", 64), WarehouseID: "WH-HCM-01",
		Recipient: domain.Recipient{Name: "Fixture", Phone: "0905000000", Street: "1 Test Street", Ward: "Ward", Province: "Hue", CountryCode: "VN"},
	}, nil
}

// Requires the disposable, single-partition broker and real Fulfillment fixture from CI.
func TestPackingKafkaReplay(t *testing.T) {
	if os.Getenv("SHIPPING_KAFKA_DRILL") != "1" {
		t.Fatal("requires isolated Kafka drill")
	}
	const addr = "127.0.0.1:9092"
	const input = "fulfillment.events.v2"
	const output = "shipping.events.v2"
	const group = "shipping-drill"
	payload, err := os.ReadFile("../../../fulfillment-service/tests/results/packing-event.json")
	if err != nil {
		t.Fatal(err)
	}
	event, err := decodePackingCompletedForType(payload, packingCompletedV2Type)
	if err != nil {
		t.Fatal(err)
	}
	pool := workerDatabase(t)
	repo := postgres.New(pool)
	service := application.NewService(repo, carrier.NewRegistry(carrier.NewFake()), repo)
	snapshots := &recoveringSnapshot{generation: event.ReadyGeneration}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	producer := broker.NewProducer([]string{addr})
	defer producer.Close()
	for i := 0; i < 2; i++ {
		if err := producer.Publish(ctx, input, event.OrderID, payload); err != nil {
			t.Fatal(err)
		}
	}
	consumer := NewPackingV2Consumer([]string{addr}, input, group, service, snapshots, carrier.FakeCode, "STANDARD", zerolog.New(os.Stderr))
	done := make(chan struct{})
	go func() { defer close(done); consumer.Run(ctx) }()
	defer func() { cancel(); consumer.Close(); <-done }()
	client := kafka.Client{Addr: kafka.TCP(addr), Timeout: 3 * time.Second}
	for {
		resp, err := client.OffsetFetch(ctx, &kafka.OffsetFetchRequest{GroupID: group, Topics: map[string][]int{input: {0}}})
		if err == nil && resp.Error == nil {
			parts := resp.Topics[input]
			if len(parts) == 1 && parts[0].Error == nil && parts[0].CommittedOffset == 2 {
				break
			}
		}
		select {
		case <-ctx.Done():
			t.Fatalf("missing committed offset 2, calls=%d err=%v", snapshots.calls.Load(), err)
		case <-done:
			t.Fatal("consumer exited before processing replay")
		case <-time.After(250 * time.Millisecond):
		}
	}
	if snapshots.calls.Load() != 3 {
		t.Fatalf("expected outage, recovery and replay, got %d calls", snapshots.calls.Load())
	}
	outbox := NewOutbox(pool, producer, 0, zerolog.Nop())
	for i := 0; i < 2; i++ {
		if err := outbox.publishBatch(ctx); err != nil {
			t.Fatal(err)
		}
	}
	var ok bool
	err = pool.QueryRow(ctx, `SELECT
 (SELECT count(*) FROM shipments)=1 AND
 (SELECT count(*) FROM shipment_revisions)=1 AND
 count(*)=2 AND count(*) FILTER (WHERE topic=$1)=1 AND
 count(*) FILTER (WHERE topic=$2 AND event_type=$3)=1 AND
 bool_and(published_at IS NOT NULL AND attempts=1)
 FROM outbox_events`, output, audit.Topic, audit.EventType).Scan(&ok)
	if err != nil || !ok {
		t.Fatalf("expected one shipment, revision and successful outbox publication: %v", err)
	}
	r := kafka.NewReader(kafka.ReaderConfig{Brokers: []string{addr}, Topic: output, Partition: 0, MinBytes: 1, MaxWait: time.Second})
	defer r.Close()
	msg, err := r.ReadMessage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var created domain.DomainEvent
	if err = json.Unmarshal(msg.Value, &created); err != nil {
		t.Fatal(err)
	}
	data := created.Data
	if created.Type != "vn.omama.shipping.shipment.created.v2" || string(msg.Key) != data.ShipmentID.String() || data.OrderID != event.OrderID || data.PackageID != event.PackageID || data.ReadyGeneration != event.ReadyGeneration || data.ResourceVersion < 1 || msg.Offset != 0 || msg.HighWaterMark != 1 {
		t.Fatal("unexpected shipping event or duplicate publication")
	}
	auditReader := kafka.NewReader(kafka.ReaderConfig{Brokers: []string{addr}, Topic: audit.Topic, Partition: 0, MinBytes: 1, MaxWait: time.Second})
	defer auditReader.Close()
	record, err := auditReader.ReadMessage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if record.Offset != 0 || record.HighWaterMark != 1 || string(record.Key) != data.ShipmentID.String() {
		t.Fatal("expected one audit record for the same shipment")
	}
	verifyOrderAdapter(t, ctx, service, event, created)
	t.Log("offset=2 snapshot_calls=3 shipments=1 revisions=1 shipping=1 audit=1")
}

func verifyOrderAdapter(t *testing.T, ctx context.Context, service *application.Service, event application.PackingCompleted, created domain.DomainEvent) {
	t.Helper()
	dir := os.Getenv("RUNNER_TEMP")
	if !filepath.IsAbs(dir) {
		t.Fatal("expected isolated runner directory")
	}
	cert := filepath.Join(dir, "shipping.crt")
	creds, err := credentials.NewServerTLSFromFile(cert, filepath.Join(dir, "shipping.key"))
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer(grpc.Creds(creds), grpc.UnaryInterceptor(grpcapi.AuthUnaryInterceptor("shipping-ci-fixture-only-0000000000")))
	api.RegisterShippingServiceServer(server, grpcapi.NewV2Server(service))
	go server.Serve(listener)
	defer server.Stop()
	cmd := exec.CommandContext(ctx, filepath.Join(dir, "order-revision.test"), "-test.v", "-test.run=^TestShippingKafkaRevision$")
	cmd.Env = append(os.Environ(), "DRILL_SHIPPING_TARGET="+listener.Addr().String(), "DRILL_SHIPPING_CERT="+cert, "DRILL_ORDER="+event.OrderID, "DRILL_SEAL="+event.SealCode, "DRILL_EVENT="+created.ID.String())
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "--- PASS: TestShippingKafkaRevision ") {
		t.Fatalf("Order revision check failed: %v %s", err, out)
	}
	t.Log(string(out))
}

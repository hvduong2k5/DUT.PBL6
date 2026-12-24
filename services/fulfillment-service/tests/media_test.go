package tests

import (
	"context"
	"github.com/google/uuid"
	"github.com/omamx/fulfillment-service/internal/adapters"
	"github.com/omamx/fulfillment-service/internal/application"
	d "github.com/omamx/fulfillment-service/internal/domain"
	fulfillmentpb "github.com/omamx/fulfillment-service/internal/gen/fulfillment/v1"
	packing "github.com/omamx/fulfillment-service/internal/gen/packing"
	"github.com/omamx/fulfillment-service/internal/transport"
	"github.com/omamx/fulfillment-service/internal/worker"
	"github.com/segmentio/kafka-go"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/protobuf/types/known/timestamppb"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestRejectedMediaNeverHasVerifiedTimestamp(t *testing.T) {
	s, in := fixture(t)
	task := mustTask(t, s, in)
	p := principal(task)
	task = change(t, s, p, task, d.Mutation{Action: "AssignTask"})
	task = change(t, s, p, task, d.Mutation{Action: "StartTask"})
	f, e := s.CreateMedia(context.Background(), p, task.ID, "media-"+uuid.NewString(), d.MediaRequest{PackageID: task.Package.ID, Type: "video/mp4", Size: 100, Hash: d.Hash("fixture")})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.CompleteMedia(context.Background(), p, f.ID, "complete-"+uuid.NewString()); e != nil {
		t.Fatal(e)
	}
	f, e = s.File(context.Background(), f.ID)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.FinishMedia(context.Background(), f, "", "", "", false); e != nil {
		t.Fatal(e)
	}
	out, e := s.File(context.Background(), f.ID)
	if e != nil || out.Status != "REJECTED" || out.VerifiedAt != nil || out.Checksum != nil {
		t.Fatal("rejected video presented as verified", e)
	}
}

type fixtureStock struct {
	packing.InventoryPackingInputsCandidateClient
}

func (fixtureStock) GetCommittedPackingAllocation(ctx context.Context, in *packing.GetCommittedPackingAllocationRequest, opts ...grpc.CallOption) (*packing.CommittedPackingAllocation, error) {
	out := &packing.CommittedPackingAllocation{ContractVersion: in.ContractVersion, OrderId: in.OrderId, ReservationId: in.ReservationId, State: "COMMITTED", AllocationVersion: 1, ItemsDigest: in.ItemsDigest, WarehouseId: in.WarehouseId, OriginalCommitDecisionId: uuid.NewString(), ReadyGeneration: in.ReadyGeneration, ObservedAt: timestamppb.Now()}
	for _, l := range in.Lines {
		out.Slots = append(out.Slots, &packing.BatchSlot{AllocationId: uuid.NewString(), OrderLineId: l.OrderLineId, SkuCode: l.SkuCode, BatchId: uuid.NewString(), BatchCode: "BATCH-" + uuid.NewString(), AllocatedQuantity: l.Quantity, EligibilityRevision: 1, CurrentlyEligible: true, BatchValidUntil: timestamppb.New(time.Now().Add(time.Hour))})
	}
	return out, nil
}

func TestMediaBindingAndRequiredEvidence(t *testing.T) {
	var task d.Task
	s, in := fixture(t)
	if os.Getenv("SHIPPING_KAFKA_DRILL") == "1" {
		cfg, err := worker.LoadKafkaConfig()
		if err != nil || len(cfg.Brokers) != 1 || cfg.Brokers[0] != "127.0.0.1:9095" {
			t.Fatal("requires isolated Kafka", err)
		}
		defer cfg.CloseIdleConnections()
		rt := worker.Runtime{Store: s}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		done := make(chan struct{})
		go func() { defer close(done); rt.ConsumeReady(ctx, cfg.ReadyReader()) }()
		defer func() { cancel(); <-done }()
		var n int
		for {
			if err = pool.QueryRow(ctx, `SELECT count(*) FROM fulfillment.inbox WHERE topic='order.events.v3'`).Scan(&n); err != nil {
				t.Fatal(err)
			}
			if n == 2 {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		var placed, ready string
		if err = pool.QueryRow(ctx, `SELECT max(disposition) FILTER (WHERE offset_value=0),max(disposition) FILTER (WHERE offset_value=1) FROM fulfillment.inbox WHERE topic='order.events.v3'`).Scan(&placed, &ready); err != nil {
			t.Fatal(err)
		}
		t.Logf("Order mTLS placed=%s ready=%s", placed, ready)
		if err = pool.QueryRow(ctx, `SELECT count(*) FROM fulfillment.jobs WHERE kind='READY_ADMISSION' AND order_id=$1`, in.Inputs.OrderID).Scan(&n); err != nil || n != 1 || placed != "IGNORED" || ready != "ACCEPTED" {
			t.Fatal("invalid admission", n, err)
		}
		conn, err := adapters.DialPeer(os.Getenv("DRILL_ORDER_ENDPOINT"), filepath.Join(os.Getenv("RUNNER_TEMP"), "order.crt"), "order.test", false)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		peers := adapters.NewPeers(conn, nil, "fixture-fulfillment-peer-only-000000000000")
		peers.Inventory = fixtureStock{}
		admission := worker.Runtime{Store: s, Owner: uuid.NewString(), Service: &application.Service{Store: s, Authority: peers, AdmissionEnabled: true, Integrated: true}}
		admission.ReadyStep(ctx)
		var taskID string
		if err = pool.QueryRow(ctx, `SELECT task_id FROM fulfillment.tasks WHERE order_id=$1`, in.Inputs.OrderID).Scan(&taskID); err != nil {
			t.Fatal("expected admitted task", err)
		}
		task, err = s.Task(ctx, taskID)
		if err != nil || task.Cohort != "INTEGRATED_V2" {
			t.Fatal("missing integrated task", err)
		}
		t.Log("ReadyStep admitted integrated task via Order permit, validation and packing snapshot over TLS")
	} else {
		in.Inputs.Policy.Evidence = "VIDEO_REQUIRED"
		in.Integrated = true
		task = mustTask(t, s, in)
	}
	p := principal(task)
	task = change(t, s, p, task, d.Mutation{Action: "AssignTask"})
	task = change(t, s, p, task, d.Mutation{Action: "StartTask"})
	for _, a := range task.Allocations {
		task = change(t, s, p, task, d.Mutation{Action: "SetPickedQuantity", Child: a.ID, Counted: a.Allocated, AllocationVersion: a.Version})
	}
	for _, c := range task.Checklist {
		task = change(t, s, p, task, d.Mutation{Action: "ConfirmChecklist", Child: c.Code, Result: "PASS"})
	}
	m := d.Mutation{Action: "SealTask", Expected: task.Version, PackageID: task.Package.ID, Seal: "SEAL-MEDIA-" + strings.ToUpper(uuid.NewString()), Parcel: &d.Parcel{Weight: 1000, Length: 10, Width: 10, Height: 10, Fragile: true}}
	proof := validation(task)
	if _, e := s.Mutate(context.Background(), p, task.ID, "seal-"+uuid.NewString(), d.Hash(m), m, proof); e == nil {
		t.Fatal("required evidence bypassed")
	}
	req := d.MediaRequest{PackageID: task.Package.ID, Type: "video/mp4", Size: 1024, Hash: d.Hash("synthetic-media")}
	key := "media-" + uuid.NewString()
	file, e := s.CreateMedia(context.Background(), p, task.ID, key, req)
	if e != nil {
		t.Fatal(e)
	}
	again, e := s.CreateMedia(context.Background(), p, task.ID, key, req)
	if e != nil || again.ID != file.ID || !again.Expires.Equal(file.Expires) {
		t.Fatal("session renewed on retry", e)
	}
	queued, e := s.CompleteMedia(context.Background(), p, file.ID, "complete-"+uuid.NewString())
	if e != nil || queued.Status != "VERIFYING" {
		t.Fatal(e)
	}
	f, e := s.File(context.Background(), file.ID)
	if e != nil {
		t.Fatal(e)
	}
	// This is a metadata/state-machine fixture, NOT scanner or real S3 evidence.
	if e = s.FinishMedia(context.Background(), f, "packing-evidence/verified/"+file.ID, "fixture-version", req.Hash, true); e != nil {
		t.Fatal(e)
	}
	m.EvidenceID = &file.ID
	task, e = s.Mutate(context.Background(), p, task.ID, "seal-"+uuid.NewString(), d.Hash(m), m, validation(task))
	if e != nil {
		t.Fatal(e)
	}
	var at *time.Time
	var hold bool
	if e = pool.QueryRow(context.Background(), `SELECT attached_at,legal_hold FROM fulfillment.media_files WHERE file_id=$1`, file.ID).Scan(&at, &hold); e != nil || at == nil || !hold {
		t.Fatal("sealed evidence not protected", e)
	}
	var count int
	if e = pool.QueryRow(context.Background(), `SELECT count(*) FROM fulfillment.outbox WHERE stream_id=$1 AND topic='fulfillment.events.v2'`, task.OrderID).Scan(&count); e != nil || count != 1 {
		t.Fatal("seal handoff event not atomic", e)
	}
	var event []byte
	_ = pool.QueryRow(context.Background(), `SELECT envelope FROM fulfillment.outbox WHERE stream_id=$1 AND topic='fulfillment.events.v2'`, task.OrderID).Scan(&event)
	_ = os.MkdirAll("results", 0755)
	_ = os.WriteFile("results/packing-event.json", event, 0644)
	var audit []byte
	_ = pool.QueryRow(context.Background(), `SELECT envelope FROM fulfillment.outbox WHERE stream_id=$1 ORDER BY stream_version LIMIT 1`, "audit:"+task.OrderID).Scan(&audit)
	_ = os.WriteFile("results/audit-event.json", audit, 0644)

	if os.Getenv("SHIPPING_KAFKA_DRILL") != "1" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cfg, err := worker.LoadKafkaConfig()
	if err != nil || len(cfg.Brokers) != 1 || cfg.Brokers[0] != "127.0.0.1:9095" {
		t.Fatal("expected isolated listener", err)
	}
	defer cfg.CloseIdleConnections()
	w := cfg.Writer()
	defer w.Close()
	rt := worker.Runtime{Store: s, Owner: uuid.NewString(), Kafka: w}
	var total, audits, published, retry int
	if err = pool.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE topic='audit.events.v1') FROM fulfillment.outbox`).Scan(&total, &audits); err != nil || total < 3 || total > 100 || audits < 1 {
		t.Fatal(total, audits, err)
	}
	for i := 0; i < total; i++ {
		rt.Step(ctx)
	}
	if err = pool.QueryRow(ctx, `SELECT count(published_at), count(*) FILTER (WHERE attempts<>1 OR last_error_code IS NOT NULL OR dead_lettered_at IS NOT NULL) FROM fulfillment.outbox`).Scan(&published, &retry); err != nil || published != total || retry != 0 {
		t.Fatalf("published=%d/%d retries=%d err=%v", published, total, retry, err)
	}
	if err = os.WriteFile("results/audit-count", []byte(strconv.Itoa(audits)), 0600); err != nil {
		t.Fatal(err)
	}
	// Deliberate duplicate after durable publication.
	if err = w.WriteMessages(ctx, kafka.Message{Topic: "fulfillment.events.v2", Key: []byte(task.OrderID), Value: event}); err != nil {
		t.Fatal(err)
	}
	t.Logf("Fulfillment mTLS published=%d audits=%d retries=%d duplicate=1", published, audits, retry)

	dir := os.Getenv("RUNNER_TEMP")
	creds, err := credentials.NewServerTLSFromFile(filepath.Join(dir, "fulfillment.crt"), filepath.Join(dir, "fulfillment.key"))
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	auth := transport.Auth{InternalTokens: map[string]string{"order-service": "order-fixture-only-fulfillment-0000000000000"}}
	srv := grpc.NewServer(grpc.Creds(creds), grpc.UnaryInterceptor(auth.Interceptor))
	rpc := &transport.RPC{Service: &application.Service{Store: s}, Auth: auth}
	fulfillmentpb.RegisterFulfillmentServiceServer(srv, rpc)
	packing.RegisterFulfillmentPackageProofCandidateServer(srv, rpc)
	go srv.Serve(listener)
	defer srv.Stop()
	cmd := exec.Command(filepath.Join(dir, "order-revision.test"), "-test.v", "-test.run=^TestOrderPackingProofTLS$", "-test.timeout=55s")
	cmd.Env = append(os.Environ(), "DRILL_FULFILLMENT_TARGET="+listener.Addr().String())
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil || !strings.Contains(string(out), "--- PASS: TestOrderPackingProofTLS ") {
		t.Fatal("expected Order to verify revisions", err)
	}
}

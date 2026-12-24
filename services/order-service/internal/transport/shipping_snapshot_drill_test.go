//go:build shippingdrill

package transport

import (
	"bytes"
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omamx/order-service/internal/app"
	order "github.com/omamx/order-service/internal/gen/order/v1"
	"github.com/omamx/order-service/internal/persistence"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
)

func TestOrderSnapshotTLS(t *testing.T) {
	ctx := context.Background()
	schema := os.Getenv("DRILL_ORDER_SCHEMA")
	if !strings.HasPrefix(schema, "core_pr2_") {
		t.Fatal("requires isolated order fixture")
	}
	cfg, err := pgxpool.ParseConfig(os.Getenv("ORDER_CORE_TEST_DATABASE"))
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	cipher, err := persistence.NewCipher("test-key", map[string][]byte{"test-key": bytes.Repeat([]byte{7}, 32)})
	if err != nil {
		t.Fatal(err)
	}
	store, err := persistence.NewStore(pool, cipher, bytes.Repeat([]byte{8}, 32))
	if err != nil {
		t.Fatal(err)
	}
	service := &app.Service{DB: pool, CoreCheckout: &persistence.CheckoutRuntime{Store: store}}
	service.C.ShippingOwnsPackingHandoff = true
	t.Setenv("ORDER_SHIPPING_CALLER_TOKEN", "isolated-order-fixture-only-0000000000")
	dir := os.Getenv("RUNNER_TEMP")
	creds, err := credentials.NewServerTLSFromFile(filepath.Join(dir, "order.crt"), filepath.Join(dir, "order.key"))
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	server := grpc.NewServer(grpc.Creds(creds), grpc.UnaryInterceptor(func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if calls.Add(1) == 1 {
			return nil, status.Error(codes.Unavailable, "temporary fixture outage")
		}
		return handler(ctx, req)
	}))
	order.RegisterOrderServiceServer(server, &RPC{S: service})
	go server.Serve(listener)
	defer server.Stop()
	cmd := exec.Command(filepath.Join(dir, "shipping.test"), "-test.v", "-test.run=^TestPackingKafkaReplay$", "-test.timeout=110s")
	cmd.Env = append(os.Environ(), "DRILL_ORDER_ENDPOINT="+listener.Addr().String())
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil || !strings.Contains(string(out), "--- PASS: TestPackingKafkaReplay ") || calls.Load() != 3 {
		t.Fatalf("snapshot calls=%d err=%v", calls.Load(), err)
	}
}

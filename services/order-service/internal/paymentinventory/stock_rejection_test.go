package paymentinventory

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/omamx/order-service/internal/domain/core"
	inventory "github.com/omamx/order-service/internal/gen/inventory/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type rejectedReserveClient struct {
	inventory.InventoryServiceClient
	reserveErr   error
	lookupErr    error
	reserveCalls int
}

func (c *rejectedReserveClient) GetReservationByOrder(context.Context, *inventory.ReservationCommand, ...grpc.CallOption) (*inventory.ReservationOutcome, error) {
	return nil, c.lookupErr
}

func (c *rejectedReserveClient) ReserveStock(context.Context, *inventory.ReserveStockRequest, ...grpc.CallOption) (*inventory.ReserveStockResponse, error) {
	c.reserveCalls++
	return nil, c.reserveErr
}

func TestReserveDistinguishesStockRejectionFromUnknownOutcome(t *testing.T) {
	for _, terminal := range []bool{false, true} {
		for _, code := range []codes.Code{codes.ResourceExhausted, codes.Unavailable, codes.DeadlineExceeded} {
			client := &rejectedReserveClient{lookupErr: status.Error(codes.NotFound, "no decision"), reserveErr: status.Error(code, "fixture")}
			adapter := Adapter{Client: client, Token: strings.Repeat("x", 32), Terminal: terminal}
			_, err := adapter.Reserve(context.Background(), terminalSnapshot(t), "stock-rejection")
			if client.reserveCalls != 1 || errors.Is(err, core.ErrInsufficientStock) != (code == codes.ResourceExhausted) {
				t.Fatalf("terminal=%v code=%s calls=%d err=%v", terminal, code, client.reserveCalls, err)
			}
		}
		client := &rejectedReserveClient{lookupErr: status.Error(codes.ResourceExhausted, "query throttled")}
		_, err := (Adapter{Client: client, Token: strings.Repeat("x", 32), Terminal: terminal}).Reserve(context.Background(), terminalSnapshot(t), "stock-rejection")
		if client.reserveCalls != 0 || errors.Is(err, core.ErrInsufficientStock) {
			t.Fatalf("query failure must remain retryable: %v", err)
		}
	}
}

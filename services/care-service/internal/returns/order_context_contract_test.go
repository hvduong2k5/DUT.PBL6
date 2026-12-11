package returns

import (
	"context"
	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"github.com/stretchr/testify/require"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
)

func TestOrderReturnContextConflictIsEligibilityNotInfrastructureFailure(t *testing.T) {
	client, err := NewHTTPOrderClient("https://order.internal", strings.Repeat("c", 32), &http.Client{Transport: orderRoundTrip(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, "/api/v1/internal/orders/order-1/care-return-context", r.URL.Path)
		require.Equal(t, strings.Repeat("c", 32), r.Header.Get("X-Internal-Token"))
		return &http.Response{StatusCode: 409, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"code":"CARE_RETURN_NOT_ELIGIBLE","private":"never expose"}`))}, nil
	})})
	require.NoError(t, err)
	_, err = client.GetReturnContext(context.Background(), "order-1")
	require.ErrorIs(t, err, domain.ErrConflict)
	require.NotContains(t, err.Error(), "never expose")
}

func TestOrderProviderLiveContract(t *testing.T) {
	origin := os.Getenv("CARE_ORDER_CONTRACT_TEST_ORIGIN")
	if origin == "" {
		t.Skip("run via Order provider test with ORDER_CARE_CONSUMER_CONTRACT_TEST=true")
	}
	target, err := url.Parse(origin)
	require.NoError(t, err)
	require.Equal(t, "http", target.Scheme)
	require.Equal(t, "127.0.0.1", target.Hostname())
	ctx := context.Background()
	client, err := NewHTTPOrderClient(origin, strings.Repeat("c", 32), nil)
	require.NoError(t, err)
	id := os.Getenv("CARE_ORDER_CONTRACT_TEST_ORDER")
	owner, err := uuid.Parse(os.Getenv("CARE_ORDER_CONTRACT_TEST_OWNER"))
	require.NoError(t, err)
	order, err := client.GetReturnContext(ctx, id)
	require.NoError(t, err)
	require.Equal(t, owner, order.CustomerID)
	require.NotEmpty(t, order.Lines)
	repository := &fakeRepository{}
	service := NewService(repository, client, nil)
	options, err := service.IntakeOptions(ctx, owner, id)
	require.NoError(t, err)
	require.Equal(t, "care-return-options.v1", options.ContractVersion)
	require.Equal(t, id, options.OrderID)
	require.NotEmpty(t, options.Lines)
	_, err = service.IntakeOptions(ctx, uuid.New(), id)
	require.ErrorIs(t, err, domain.ErrNotFound)
	input := CreateInput{ActorID: owner, OrderID: id, Resolution: "RETURN_AND_REFUND", ReasonCode: "DAMAGED", Lines: []RequestedLine{{OrderLineID: order.Lines[0].OrderLineID, Quantity: 1}}, IdempotencyKey: "live-order-context-contract-test"}
	created, applied, err := service.Create(ctx, input)
	require.NoError(t, err)
	require.True(t, applied)
	require.Equal(t, order.Lines[0].RefundableUnitCeilingMinor, created.Lines[0].RefundableCeiling)
	require.Equal(t, order.Parcel, created.OrderContext.Parcel)
	// A known foreign principal receives no case, even with a valid order ID.
	input.ActorID = uuid.New()
	input.IdempotencyKey = "live-order-context-foreign-test"
	_, _, err = service.Create(ctx, input)
	require.ErrorIs(t, err, domain.ErrNotFound)
}

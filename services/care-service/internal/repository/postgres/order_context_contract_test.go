package postgres

import (
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	careReturns "github.com/omamx/care-service/internal/returns"
	"github.com/stretchr/testify/require"
)

func TestOrderProviderLivePersistenceContract(t *testing.T) {
	origin := os.Getenv("CARE_ORDER_CONTRACT_TEST_ORIGIN")
	if origin == "" {
		t.Skip("run via Order's opt-in live consumer contract test")
	}
	target, err := url.Parse(origin)
	require.NoError(t, err)
	require.Equal(t, "http", target.Scheme)
	require.Equal(t, "127.0.0.1", target.Hostname())
	ctx, pool := returnTestPool(t)
	provider, err := careReturns.NewHTTPOrderClient(origin, strings.Repeat("c", 32), nil)
	require.NoError(t, err)
	id := os.Getenv("CARE_ORDER_CONTRACT_TEST_ORDER")
	owner, err := uuid.Parse(os.Getenv("CARE_ORDER_CONTRACT_TEST_OWNER"))
	require.NoError(t, err)
	order, err := provider.GetReturnContext(ctx, id)
	require.NoError(t, err)
	require.NotEmpty(t, order.Lines)
	repository := NewReturnRepository(pool)
	service := careReturns.NewService(repository, provider, nil)
	input := careReturns.CreateInput{ActorID: owner, OrderID: id, Resolution: "RETURN_AND_REFUND", ReasonCode: "DAMAGED",
		Lines: []careReturns.RequestedLine{{OrderLineID: order.Lines[0].OrderLineID, Quantity: order.Lines[0].PurchasedQuantity}}, IdempotencyKey: "live-context-persistence-01"}
	created, applied, err := service.Create(ctx, input)
	require.NoError(t, err)
	require.True(t, applied)
	require.Equal(t, order.Lines[0].RefundableUnitCeilingMinor*int64(order.Lines[0].PurchasedQuantity), created.Lines[0].RefundableCeiling)
	actual, err := repository.GetOwned(ctx, owner, created.ID)
	require.NoError(t, err)
	require.Equal(t, created.ID, actual.ID)
	replay, applied, err := service.Create(ctx, input)
	require.NoError(t, err)
	require.False(t, applied)
	require.Equal(t, created.ID, replay.ID)
	input.IdempotencyKey = "live-context-persistence-02"
	_, _, err = service.Create(ctx, input)
	require.ErrorIs(t, err, domain.ErrConflict)
	input.ActorID = uuid.New()
	input.IdempotencyKey = "live-context-foreign-owner"
	_, _, err = service.Create(ctx, input)
	require.ErrorIs(t, err, domain.ErrNotFound)
	assertRowCount(t, ctx, pool, "return_cases", 1)
}

package postgres

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	careReturns "github.com/omamx/care-service/internal/returns"
	"github.com/omamx/care-service/internal/shipping"
	"github.com/stretchr/testify/require"
)

// PostgreSQL is real; the Shipping HTTP provider is an explicit test fixture.
func TestReturnShipmentReadPreservesPersistedCaseAndLedgers(t *testing.T) {
	ctx, pool := returnTestPool(t)
	order, input := returnFixture()
	repo := NewReturnRepository(pool)
	service := careReturns.NewService(repo, order, nil)
	value, action := approveReturn(t, ctx, service, input, true)
	empty, err := service.ReverseShipment(ctx, value.ID)
	require.NoError(t, err)
	require.Nil(t, empty)
	approved, _, err := service.Action(ctx, action)
	require.ErrorIs(t, err, domain.ErrDependencyUnavailable) // Decision persists; Shipping is intentionally absent.
	ref := uuid.NewString()
	before, err := repo.AttachReverseShipment(ctx, value.ID, approved.Decision.ID, ref, time.Now().UTC())
	require.NoError(t, err)
	provider := shipping.ReturnShipment{ID: ref, ReturnCaseID: value.ID.String(), OrderID: input.OrderID, PackageID: "return-package:" + value.ID.String(), ReasonCode: approved.Decision.ReasonCode, Status: "CREATED", CarrierCode: "FAKE", ServiceCode: "STANDARD", FeePayer: "SHOP", Revision: 1}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(provider)
	}))
	defer server.Close()
	client, err := shipping.NewClient(server.URL, "isolated-test-token", server.Client())
	require.NoError(t, err)
	reader := careReturns.NewService(repo, order, client)
	for range 3 {
		status, err := reader.ReverseShipment(ctx, value.ID)
		require.NoError(t, err)
		require.Equal(t, ref, status.ID)
		require.Equal(t, "CREATED", status.Status)
	}
	after, err := repo.Get(ctx, value.ID)
	require.NoError(t, err)
	require.Equal(t, before, after)
	assertRowCount(t, ctx, pool, "return_decisions", 1)
	assertRowCount(t, ctx, pool, "returned_goods_tracking", 1)
	assertRowCount(t, ctx, pool, "refund_obligations", 0)
	assertRowCount(t, ctx, pool, "return_status_history", 4)
}

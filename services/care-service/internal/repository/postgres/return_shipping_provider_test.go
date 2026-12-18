package postgres

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	careReturns "github.com/omamx/care-service/internal/returns"
	"github.com/omamx/care-service/internal/shipping"
	"github.com/stretchr/testify/require"
)

// This transport loses exactly one successful acknowledgement AFTER the real
// Shipping provider has committed. It does not manufacture a provider response.
type lostShippingAcknowledgement struct {
	mu       sync.Mutex
	dropped  bool
	calls    int
	shipment shipping.ReturnShipment
}

func (l *lostShippingAcknowledgement) RoundTrip(r *http.Request) (*http.Response, error) {
	response, err := http.DefaultTransport.RoundTrip(r)
	if err != nil {
		return nil, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls++
	if !l.dropped && response.StatusCode == http.StatusCreated {
		body, readErr := io.ReadAll(io.LimitReader(response.Body, 1<<20))
		response.Body.Close()
		if readErr != nil {
			return nil, readErr
		}
		if err := json.Unmarshal(body, &l.shipment); err != nil {
			return nil, err
		}
		l.dropped = true
		return nil, errors.New("test-only lost Shipping acknowledgement after provider commit")
	}
	return response, nil
}

func TestReturnShippingProviderLostAcknowledgement(t *testing.T) {
	origin := os.Getenv("CARE_SHIPPING_TEST_ORIGIN")
	if origin == "" {
		t.Skip("set CARE_SHIPPING_TEST_ORIGIN and CARE_SHIPPING_TEST_TOKEN for isolated Shipping provider acceptance")
	}
	u, err := url.Parse(origin)
	require.NoError(t, err)
	require.Equal(t, "http", u.Scheme)
	require.Contains(t, []string{"127.0.0.1", "localhost", "::1"}, u.Hostname(), "provider acceptance may only target a disposable loopback service")
	require.Empty(t, u.RawQuery)
	require.Empty(t, u.Fragment)
	require.Nil(t, u.User)
	require.Contains(t, []string{"", "/"}, u.Path)
	token := os.Getenv("CARE_SHIPPING_TEST_TOKEN")
	require.GreaterOrEqual(t, len(token), 32)
	ctx, pool := returnTestPool(t)
	order, input := returnFixture() // Order provider is a fixture, NOT real Order acceptance.
	repo := NewReturnRepository(pool)
	lost := &lostShippingAcknowledgement{}
	client, err := shipping.NewClient(origin, token, &http.Client{Transport: lost, Timeout: 5 * time.Second})
	require.NoError(t, err)
	service := careReturns.NewService(repo, order, client)
	value, action := approveReturn(t, ctx, service, input, true)
	_, _, err = service.Action(ctx, action)
	require.ErrorIs(t, err, domain.ErrDependencyUnavailable)
	lost.mu.Lock()
	dropped, providerShipment := lost.dropped, lost.shipment
	lost.mu.Unlock()
	require.True(t, dropped, "the real provider must have created the shipment before losing its response")
	require.NotEmpty(t, providerShipment.ID)
	require.Equal(t, "FAKE", providerShipment.CarrierCode)
	require.Equal(t, "CREATED", providerShipment.Status)
	approved, err := repo.Get(ctx, value.ID)
	require.NoError(t, err)
	require.Equal(t, domain.ReturnCaseApproved, approved.Status)
	require.Empty(t, approved.ReverseShipmentID)
	result, applied, err := service.Action(ctx, action)
	require.NoError(t, err)
	require.False(t, applied)
	require.Equal(t, providerShipment.ID, result.ReverseShipmentID)
	require.Equal(t, domain.ReturnCaseInFulfillment, result.Status)
	_, _, err = service.Action(ctx, action)
	require.NoError(t, err)
	lost.mu.Lock()
	calls := lost.calls
	lost.mu.Unlock()
	require.Equal(t, 2, calls, "a linked case must not create a third provider request")
	// The Care projection must read this exact persisted linkage without writes.
	projection, err := service.ReverseShipment(ctx, value.ID)
	require.NoError(t, err)
	require.Equal(t, providerShipment.ID, projection.ID)
	require.Equal(t, "CREATED", projection.Status)
	require.GreaterOrEqual(t, projection.Revision, int64(1))
	afterRead, err := repo.Get(ctx, value.ID)
	require.NoError(t, err)
	require.Equal(t, result, afterRead, "provider status reads must not advance the Care case")
	assertRowCount(t, ctx, pool, "return_decisions", 1)
	assertRowCount(t, ctx, pool, "returned_goods_tracking", 1)
	assertRowCount(t, ctx, pool, "refund_obligations", 0)
	assertRowCount(t, ctx, pool, "return_status_history", 4)
	// Inspect the real provider's persisted response using its authenticated GET.
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(origin, "/")+"/api/v1/internal/return-shipments/"+providerShipment.ID, nil)
	require.NoError(t, err)
	request.Header.Set("Authorization", "Bearer "+token)
	response, err := (&http.Client{Timeout: 5 * time.Second}).Do(request)
	require.NoError(t, err)
	defer response.Body.Close()
	require.Equal(t, http.StatusOK, response.StatusCode)
	var persisted shipping.ReturnShipment
	require.NoError(t, json.NewDecoder(response.Body).Decode(&persisted))
	require.Equal(t, result.ID.String(), persisted.ReturnCaseID)
	require.Equal(t, input.OrderID, persisted.OrderID)
	require.Equal(t, "return-package:"+value.ID.String(), persisted.PackageID)
	require.Equal(t, providerShipment.ID, persisted.ID)
	require.Equal(t, providerShipment.Revision, persisted.Revision)
	require.Equal(t, order.value.PickupAddress.Street, persisted.PickupAddress.Street)
	require.Equal(t, order.value.PickupAddress.Ward, persisted.PickupAddress.Ward)
	require.Equal(t, order.value.PickupAddress.Province, persisted.PickupAddress.Province)
	require.Equal(t, order.value.Destination.Street, persisted.Destination.Street)
	require.Equal(t, order.value.Parcel.WeightGrams, persisted.Parcel.WeightGrams)
	require.Equal(t, order.value.Parcel.LengthCM, persisted.Parcel.LengthCM)
	require.Equal(t, order.value.Parcel.WidthCM, persisted.Parcel.WidthCM)
	require.Equal(t, order.value.Parcel.HeightCM, persisted.Parcel.HeightCM)
	require.Zero(t, persisted.CODAmountVND)
	require.Equal(t, "SHOP", persisted.FeePayer)
	// Wrong service credentials must never yield the shipment snapshot.
	request.Header.Set("Authorization", "Bearer "+uuid.NewString())
	denied, err := (&http.Client{Timeout: 5 * time.Second}).Do(request)
	require.NoError(t, err)
	defer denied.Body.Close()
	require.Equal(t, http.StatusUnauthorized, denied.StatusCode)
}

package returns

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"github.com/stretchr/testify/require"
)

type optionsOrderProvider func(context.Context, string) (OrderContext, error)

func (f optionsOrderProvider) GetReturnContext(ctx context.Context, id string) (OrderContext, error) {
	return f(ctx, id)
}

func TestIntakeOptionsAreMinimalOwnerBoundAndReadOnly(t *testing.T) {
	actor := uuid.New()
	order := validOrderContext(actor)
	order.OrderID = uuid.NewString()
	order.Lines[0].PreviouslyCommittedReturnQuantity = 1
	provider := &fakeOrderProvider{value: order}
	// A nil repository proves this read does not require Care writes/admission.
	service := NewService(nil, provider, nil)
	value, err := service.IntakeOptions(context.Background(), actor, order.OrderID)
	require.NoError(t, err)
	require.Equal(t, "care-return-options.v1", value.ContractVersion)
	require.Equal(t, order.OrderID, value.OrderID)
	require.Equal(t, MaxRequestedReturnLines, value.MaxRequestedLines)
	require.Equal(t, MaxReturnEvidenceFiles, value.MaxEvidenceFiles)
	require.Len(t, value.Lines, 1)
	require.Equal(t, 2, value.Lines[0].OrderReportedAvailableQuantity)
	require.Equal(t, order.CapturedAt, value.CapturedAt)
	require.Equal(t, order.EligibilityExpiresAt, value.EligibilityExpiresAt)
	raw, err := json.Marshal(value)
	require.NoError(t, err)
	for _, secret := range []string{actor.String(), order.PickupAddress.Phone, order.Destination.Phone, "pickup_address", "destination", "warehouse", "parcel", "refund", "customer_id", "order_snapshot", "currency"} {
		require.NotContains(t, string(raw), secret)
	}
	_, err = service.IntakeOptions(context.Background(), uuid.New(), order.OrderID)
	require.ErrorIs(t, err, domain.ErrNotFound)
	provider.value.Lines[0].PreviouslyCommittedReturnQuantity = 3
	empty, err := service.IntakeOptions(context.Background(), actor, order.OrderID)
	require.NoError(t, err)
	require.NotNil(t, empty.Lines)
	require.Empty(t, empty.Lines)
}

func TestIntakeOptionsDoNotRevealEligibilityBeforeOwnership(t *testing.T) {
	id, actor := uuid.NewString(), uuid.New()
	for _, failure := range []error{domain.ErrNotFound, domain.ErrConflict, errors.New("private provider error"), domain.ErrForbidden} {
		service := NewService(nil, optionsOrderProvider(func(context.Context, string) (OrderContext, error) { return OrderContext{}, failure }), nil)
		_, err := service.IntakeOptions(context.Background(), actor, id)
		if errors.Is(failure, domain.ErrConflict) || errors.Is(failure, domain.ErrNotFound) {
			require.ErrorIs(t, err, domain.ErrNotFound)
		} else {
			require.ErrorIs(t, err, domain.ErrDependencyUnavailable)
		}
		require.NotContains(t, err.Error(), "private provider error")
	}
	service := NewService(nil, nil, nil)
	_, err := service.IntakeOptions(context.Background(), actor, id)
	require.ErrorIs(t, err, domain.ErrDependencyUnavailable)
	calls := 0
	service = NewService(nil, optionsOrderProvider(func(context.Context, string) (OrderContext, error) { calls++; return OrderContext{}, nil }), nil)
	for _, invalid := range []string{"order-1", uuid.Nil.String(), strings.ToUpper("abcdefab-1111-4111-8111-111111111111"), id + "?actor=x"} {
		_, err = service.IntakeOptions(context.Background(), actor, invalid)
		require.ErrorIs(t, err, domain.ErrNotFound)
	}
	_, err = service.IntakeOptions(context.Background(), uuid.Nil, id)
	require.ErrorIs(t, err, domain.ErrNotFound)
	require.Zero(t, calls)
}

func TestIntakeOptionsAndCreateRejectTheSameInvalidSnapshot(t *testing.T) {
	actor := uuid.New()
	for _, scenario := range []struct {
		name   string
		mutate func(*OrderContext)
	}{
		{"stale", func(o *OrderContext) { o.CapturedAt = time.Now().Add(-4 * time.Minute) }},
		{"future", func(o *OrderContext) { o.CapturedAt = time.Now().Add(time.Minute) }},
		{"unsupported", func(o *OrderContext) { o.ContractVersion = "future" }},
		{"missing pickup", func(o *OrderContext) { o.PickupAddress.Phone = "" }},
		{"duplicate lines", func(o *OrderContext) { o.Lines = append(o.Lines, o.Lines[0]) }},
		{"invalid quantity", func(o *OrderContext) { o.Lines[0].PreviouslyCommittedReturnQuantity = 4 }},
		{"wrong currency", func(o *OrderContext) { o.Lines[0].Currency = "invalid" }},
		{"expired", func(o *OrderContext) { o.EligibilityExpiresAt = time.Now().Add(-time.Minute) }},
		{"oversized", func(o *OrderContext) { o.Destination.Street = strings.Repeat("x", 65537) }},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			order := validOrderContext(actor)
			order.OrderID = uuid.NewString()
			scenario.mutate(&order)
			service := NewService(&fakeRepository{}, &fakeOrderProvider{value: order}, nil)
			_, optionErr := service.IntakeOptions(context.Background(), actor, order.OrderID)
			require.Error(t, optionErr)
			input := validCreateInput(actor)
			input.OrderID = order.OrderID
			_, _, createErr := service.Create(context.Background(), input)
			require.Error(t, createErr)
			for _, kind := range []error{domain.ErrConflict, domain.ErrDependencyUnavailable, domain.ErrNotFound} {
				require.Equal(t, errors.Is(createErr, kind), errors.Is(optionErr, kind))
			}
			// Foreign ownership is rejected before the invalid private policy is examined.
			_, err := service.IntakeOptions(context.Background(), uuid.New(), order.OrderID)
			require.ErrorIs(t, err, domain.ErrNotFound)
		})
	}
}

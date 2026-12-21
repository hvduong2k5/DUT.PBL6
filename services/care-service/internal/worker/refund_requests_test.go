package worker

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/refunds"
	"github.com/omamx/care-service/internal/repository/postgres"
	"github.com/stretchr/testify/require"
)

type fakeStore struct {
	work      []postgres.RefundWork
	to, ref   string
	failure   string
	retried   bool
	permanent bool
	code      string
}

func (f *fakeStore) ClaimRefundWork(context.Context, int) ([]postgres.RefundWork, error) {
	return f.work, nil
}
func (f *fakeStore) CompleteRefundWork(_ context.Context, _ postgres.RefundWork, to, ref, failure string, _ time.Duration) error {
	f.to, f.ref, f.failure = to, ref, failure
	return nil
}
func (f *fakeStore) RetryRefundWork(_ context.Context, _ postgres.RefundWork, permanent bool, code string) error {
	f.retried, f.permanent, f.code = true, permanent, code
	return nil
}

type fakeOrder struct {
	out        refunds.Outcome
	err        error
	requested  int
	polled     int
	lastReqKey string
}

func (f *fakeOrder) Request(_ context.Context, r refunds.Request) (refunds.Outcome, error) {
	f.requested++
	f.lastReqKey = r.RequestID
	return f.out, f.err
}
func (f *fakeOrder) Status(context.Context, refunds.Request) (refunds.Outcome, error) {
	f.polled++
	return f.out, f.err
}

func item(status string) postgres.RefundWork {
	return postgres.RefundWork{ID: uuid.New(), CaseID: uuid.New(), DecisionID: uuid.New(), LeaseID: uuid.New(), OrderID: uuid.NewString(), Status: status, Currency: "VND", Amount: 45000}
}

func TestRefundWorkerRequestsApprovedAndPollsTheRest(t *testing.T) {
	for _, tc := range []struct {
		status, state, want, ref, failure string
		request                           bool
	}{
		{"APPROVED", "REQUESTED", "REQUESTED", "", "", true},
		{"APPROVED", "APPROVAL_CREATED", "PROCESSING", "", "", true},
		{"REQUESTED", "IN_PROGRESS", "PROCESSING", "", "", false},
		{"PROCESSING", "FULFILLED", "SUCCEEDED", "refund-1", "", false},
		{"PROCESSING", "CANCELLED", "FAILED", "", "ORDER_REFUND_CANCELLED", false},
		{"PROCESSING", "REQUESTED", "REQUESTED", "", "", false},
	} {
		w := item(tc.status)
		store := &fakeStore{work: []postgres.RefundWork{w}}
		order := &fakeOrder{out: refunds.Outcome{State: tc.state, RefundID: tc.ref}}
		ProcessRefundRequests(context.Background(), store, order)
		require.Equal(t, tc.want, store.to, tc.status+"/"+tc.state)
		require.Equal(t, tc.ref, store.ref)
		require.Equal(t, tc.failure, store.failure)
		if tc.request {
			require.Equal(t, 1, order.requested)
			require.Equal(t, w.ID.String(), order.lastReqKey, "obligation id is the idempotency key")
			require.Zero(t, order.polled)
		} else {
			require.Equal(t, 1, order.polled)
			require.Zero(t, order.requested)
		}
	}
}

func TestRefundWorkerClassifiesOrderFailures(t *testing.T) {
	store := &fakeStore{work: []postgres.RefundWork{item("APPROVED")}}
	ProcessRefundRequests(context.Background(), store, &fakeOrder{err: errors.New("down")})
	require.True(t, store.retried)
	require.False(t, store.permanent)
	require.Equal(t, "ORDER_UNAVAILABLE", store.code)
	require.Empty(t, store.to)
}

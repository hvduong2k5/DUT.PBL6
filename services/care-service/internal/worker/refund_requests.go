package worker

import (
	"context"
	"time"

	"github.com/omamx/care-service/internal/refunds"
	"github.com/omamx/care-service/internal/repository/postgres"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var refundRequestTotal = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "care_refund_request_total", Help: "Refund obligation requests and polls against Order; no IDs in labels.",
}, []string{"outcome"})

// RefundStore is the durable side of the refund worker.
type RefundStore interface {
	ClaimRefundWork(context.Context, int) ([]postgres.RefundWork, error)
	CompleteRefundWork(context.Context, postgres.RefundWork, string, string, string, time.Duration) error
	RetryRefundWork(context.Context, postgres.RefundWork, bool, string) error
}

// RefundOrder is Order's refund-request API.
type RefundOrder interface {
	Request(context.Context, refunds.Request) (refunds.Outcome, error)
	Status(context.Context, refunds.Request) (refunds.Outcome, error)
}

const refundPollInterval = 30 * time.Second

type RefundWorkerStore interface {
	RefundStore
	CompleteInspectedRefunds(context.Context) error
}

func RunRefundRequests(ctx context.Context, store RefundWorkerStore, order RefundOrder) {
	reconcile := time.NewTicker(refundPollInterval)
	defer reconcile.Stop()
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for ctx.Err() == nil {
		ProcessRefundRequests(ctx, store, order)
		select {
		case <-ctx.Done():
			return
		case <-reconcile.C:
			finish, cancel := context.WithTimeout(ctx, 5*time.Second)
			if err := store.CompleteInspectedRefunds(finish); err != nil {
				refundRequestTotal.WithLabelValues("completion_error").Inc()
			}
			cancel()
		case <-tick.C:
		}
	}
}

// ProcessRefundRequests asks Order for approved refunds and follows Order's
// state. Care never decides that money moved: only Order's FULFILLED does.
// The obligation id is the idempotency key, so a lost response is safe to repeat.
func ProcessRefundRequests(ctx context.Context, store RefundStore, order RefundOrder) {
	if store == nil || order == nil || ctx.Err() != nil {
		return
	}
	claim, cancel := context.WithTimeout(ctx, 5*time.Second)
	items, err := store.ClaimRefundWork(claim, 5)
	cancel()
	if err != nil {
		refundRequestTotal.WithLabelValues("claim_error").Inc()
		return
	}
	for _, item := range items {
		call, done := context.WithTimeout(ctx, 10*time.Second)
		req := refunds.Request{RequestID: item.ID.String(), CaseID: item.CaseID.String(), DecisionID: item.DecisionID.String(), OrderID: item.OrderID, AmountMinor: item.Amount, Currency: item.Currency}
		var out refunds.Outcome
		if item.Status == "APPROVED" {
			out, err = order.Request(call, req)
		} else {
			out, err = order.Status(call, req)
		}
		done()
		if ctx.Err() != nil {
			return // Keep the lease; it expires and the work resumes after restart.
		}
		finish, cancel := context.WithTimeout(ctx, 5*time.Second)
		if err != nil {
			permanent := refunds.IsPermanent(err)
			code := "ORDER_UNAVAILABLE"
			if permanent {
				code = "ORDER_REJECTED"
			}
			persist := store.RetryRefundWork(finish, item, permanent, code)
			cancel()
			refundRequestTotal.WithLabelValues(outcomeLabel(persist, "retry")).Inc()
			continue
		}
		to, failure := refundTarget(out.State)
		persist := store.CompleteRefundWork(finish, item, to, out.RefundID, failure, refundPollInterval)
		cancel()
		refundRequestTotal.WithLabelValues(outcomeLabel(persist, to)).Inc()
	}
}

func outcomeLabel(persistErr error, outcome string) string {
	if persistErr != nil {
		return "persist_conflict_or_error"
	}
	return outcome
}

func refundTarget(state string) (status, failure string) {
	switch state {
	case "FULFILLED":
		return "SUCCEEDED", ""
	case "CANCELLED":
		return "FAILED", "ORDER_REFUND_CANCELLED"
	case "APPROVAL_CREATED", "IN_PROGRESS":
		return "PROCESSING", ""
	}
	return "REQUESTED", ""
}

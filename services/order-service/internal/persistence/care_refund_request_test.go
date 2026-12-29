package persistence

import (
	"errors"
	"testing"

	"github.com/google/uuid"
)

func careRefundInput(orderID string, amount int64) CareRefundRequestInput {
	return CareRefundRequestInput{RequestID: uuid.NewString(), CaseID: uuid.NewString(), DecisionID: uuid.NewString(), OrderID: orderID, Amount: amount, Currency: "VND"}
}

func TestCareRefundRequestIntakeIsIdempotentAndBudgetBound(t *testing.T) {
	h, p, a, tr := paymentFixture(t)
	f56Receipt(t, h, p, tr)
	in := careRefundInput(a.ID(), tr.In/2)

	first, created, e := p.CreateCareRefundRequest(h.ctx, in)
	if e != nil || !created {
		t.Fatal("create", created, e)
	}
	if first.State != "REQUESTED" || first.Amount != in.Amount || first.RefundID != nil || first.ApprovalID != nil {
		t.Fatalf("unexpected view %+v", first)
	}
	again, created, e := p.CreateCareRefundRequest(h.ctx, in)
	if e != nil || created || again.RequestID != first.RequestID {
		t.Fatal("same request must replay", created, e)
	}
	changed := in
	changed.Amount--
	if _, _, e = p.CreateCareRefundRequest(h.ctx, changed); !errors.Is(e, ErrConflict) {
		t.Fatal("changed amount under the same request id must conflict", e)
	}
	sameDecision := careRefundInput(a.ID(), 1)
	sameDecision.DecisionID = in.DecisionID
	if _, _, e = p.CreateCareRefundRequest(h.ctx, sameDecision); !errors.Is(e, ErrConflict) {
		t.Fatal("one request per decision", e)
	}
	if _, _, e = p.CreateCareRefundRequest(h.ctx, careRefundInput(a.ID(), tr.In+1)); !errors.Is(e, ErrConflict) {
		t.Fatal("amount above the receipt must conflict", e)
	}
	bad := careRefundInput(a.ID(), 1)
	bad.Currency = "USD"
	if _, _, e = p.CreateCareRefundRequest(h.ctx, bad); !errors.Is(e, ErrInput) {
		t.Fatal("currency must be VND", e)
	}
	if _, _, e = p.CreateCareRefundRequest(h.ctx, careRefundInput(uuid.NewString(), 1)); e == nil {
		t.Fatal("unknown order must fail")
	}
	got, e := p.CareRefundRequest(h.ctx, in.RequestID)
	if e != nil || got.State != "REQUESTED" {
		t.Fatal("read", got, e)
	}
}

func TestCareRefundRequestFollowsFinanceApprovalAndRefund(t *testing.T) {
	h, p, a, tr := paymentFixture(t)
	f56Receipt(t, h, p, tr)
	in := careRefundInput(a.ID(), tr.In/2)
	if _, _, e := p.CreateCareRefundRequest(h.ctx, in); e != nil {
		t.Fatal(e)
	}
	approver := f56Actor(p, "payment.refund.approve", "payment.refund.accept", "payment.refund.read")
	if _, e := p.ListCareRefundRequests(h.ctx, f56Actor(p, "payment.refund.approve"), 10); !errors.Is(e, ErrForbidden) {
		t.Fatal("listing needs payment.refund.read", e)
	}
	if items, e := p.ListCareRefundRequests(h.ctx, f56Actor(p, "payment.refund.read"), 10); e != nil || len(items) != 1 || items[0].State != "REQUESTED" {
		t.Fatal("list", items, e)
	}

	// The approval amount and receipt come from the request, never from the actor.
	approval, e := p.CreateRefundApprovalForCareRequest(h.ctx, approver, in.RequestID, "000012345678", "VCB", "LOCAL TEST", "care request")
	if e != nil || approval.Amount != in.Amount {
		t.Fatal("approval", approval, e)
	}
	if _, e = p.CreateRefundApprovalForCareRequest(h.ctx, approver, in.RequestID, "000012345678", "VCB", "LOCAL TEST", "again"); !errors.Is(e, ErrConflict) {
		t.Fatal("only one live approval per request", e)
	}
	if got, e := p.CareRefundRequest(h.ctx, in.RequestID); e != nil || got.State != "APPROVAL_CREATED" || got.ApprovalID == nil || *got.ApprovalID != approval.ID {
		t.Fatal("approval state", got, e)
	}

	// Withdrawing frees the request for a new approval.
	if _, e = p.WithdrawRefundApproval(h.ctx, approver, approval.ID, "WD-CARE-0001", "wrong beneficiary"); e != nil {
		t.Fatal(e)
	}
	if got, e := p.CareRefundRequest(h.ctx, in.RequestID); e != nil || got.State != "REQUESTED" {
		t.Fatal("withdrawn approval must reopen the request", got, e)
	}
	approval, e = p.CreateRefundApprovalForCareRequest(h.ctx, approver, in.RequestID, "000012345678", "VCB", "LOCAL TEST", "retry")
	if e != nil {
		t.Fatal(e)
	}

	acceptor := f56Actor(p, "payment.refund.accept", "payment.refund.approve", "payment.refund.read")
	refund, e := p.AcceptRefundFromApproval(h.ctx, acceptor, approval.ID, uuid.NewString()+"-key")
	if e != nil {
		t.Fatal(e)
	}
	got, e := p.CareRefundRequest(h.ctx, in.RequestID)
	if e != nil || got.State != "IN_PROGRESS" || got.RefundID == nil || *got.RefundID != refund.ID {
		t.Fatal("accepted state", got, e)
	}

	set := func(sql string) {
		t.Helper()
		if _, e := h.db.Exec(h.ctx, sql, refund.ID); e != nil {
			t.Fatal(e)
		}
	}
	set(`UPDATE refunds SET execution_state='VERIFIED_SENT' WHERE id=$1`)
	if got, _ := p.CareRefundRequest(h.ctx, in.RequestID); got.State != "FULFILLED" {
		t.Fatal("verified sent must be FULFILLED", got.State)
	}
	set(`UPDATE refunds SET execution_state='CANCELLED',budget_held=false WHERE id=$1`)
	if got, _ := p.CareRefundRequest(h.ctx, in.RequestID); got.State != "CANCELLED" {
		t.Fatal("cancelled obligation must be CANCELLED", got.State)
	}
}

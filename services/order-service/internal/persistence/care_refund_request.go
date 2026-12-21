package persistence

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// CareRefundRequestInput is Care's request to start refunding an approved
// return decision. It reserves nothing and moves no money: FINANCE staff turn
// it into the existing refund approval, and Care only reads the outcome.
type CareRefundRequestInput struct {
	RequestID  string `json:"request_id"`
	CaseID     string `json:"case_id"`
	DecisionID string `json:"decision_id"`
	OrderID    string `json:"order_id"`
	Amount     int64  `json:"amount_minor"`
	Currency   string `json:"currency"`
}

type CareRefundRequestView struct {
	RequestID  string  `json:"request_id"`
	OrderID    string  `json:"order_id"`
	ReceiptID  string  `json:"receipt_id"`
	Amount     int64   `json:"amount_minor"`
	Currency   string  `json:"currency"`
	State      string  `json:"state"`
	ApprovalID *string `json:"approval_id"`
	RefundID   *string `json:"refund_id"`
}

func (in CareRefundRequestInput) valid() bool {
	for _, id := range []string{in.RequestID, in.CaseID, in.DecisionID, in.OrderID} {
		if parsed, err := uuid.Parse(id); err != nil || parsed == uuid.Nil {
			return false
		}
	}
	return in.Amount >= 1 && in.Currency == "VND"
}

// CreateCareRefundRequest is idempotent by request id. The same id with a
// different body, or a second request for one decision, is a conflict.
func (p *Payment) CreateCareRefundRequest(ctx context.Context, in CareRefundRequestInput) (CareRefundRequestView, bool, error) {
	if !in.valid() {
		return CareRefundRequestView{}, false, ErrInput
	}
	body, _ := json.Marshal(in)
	requestHash := hash(body)
	created := false
	err := p.Store.runner.Do(ctx, func(tx pgx.Tx) error {
		created = false
		if _, e := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", "care-refund-request:"+in.DecisionID); e != nil {
			return e
		}
		var prior string
		var priorDecision string
		e := tx.QueryRow(ctx, "SELECT request_hash,decision_id::text FROM care_refund_requests WHERE request_id=$1", in.RequestID).Scan(&prior, &priorDecision)
		if e == nil {
			if prior != requestHash {
				return ErrConflict
			}
			return nil
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		var other string
		if e = tx.QueryRow(ctx, "SELECT request_id::text FROM care_refund_requests WHERE decision_id=$1", in.DecisionID).Scan(&other); e == nil {
			return ErrConflict
		} else if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		var scope string
		if e = tx.QueryRow(ctx, "SELECT scope FROM orders WHERE id=$1 AND cohort=$2 FOR UPDATE", in.OrderID, Cohort).Scan(&scope); e != nil {
			return e
		}
		var receipt string
		var received int64
		if e = tx.QueryRow(ctx, `SELECT r.id::text,r.amount FROM allocations a JOIN receipts r ON r.id=a.receipt_id
WHERE a.order_id=$1 AND r.connection_id=$2 AND r.receiver_profile_id=$3 FOR UPDATE OF r`, in.OrderID, p.Connection, p.Receiver).Scan(&receipt, &received); e != nil {
			return e
		}
		var committed int64
		if e = tx.QueryRow(ctx, `SELECT COALESCE((SELECT sum(amount) FROM refunds WHERE receipt_id=$1 AND budget_held),0)+COALESCE((SELECT sum(amount) FROM payment_refund_approvals WHERE receipt_id=$1 AND state='APPROVED' AND NOT EXISTS(SELECT 1 FROM refunds WHERE refunds.approval_id=payment_refund_approvals.approval_id)),0)`, receipt).Scan(&committed); e != nil {
			return e
		}
		if in.Amount > received-committed {
			return ErrConflict
		}
		if _, e = tx.Exec(ctx, `INSERT INTO care_refund_requests(request_id,case_id,decision_id,order_id,receipt_id,amount,currency,request_hash) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`,
			in.RequestID, in.CaseID, in.DecisionID, in.OrderID, receipt, in.Amount, in.Currency, requestHash); e != nil {
			return e
		}
		created = true
		return p.Store.audit(ctx, tx, "", "CARE", "CARE_REFUND_REQUESTED", map[string]any{"request_id": in.RequestID, "order_id": in.OrderID, "amount": in.Amount})
	})
	if err != nil {
		return CareRefundRequestView{}, false, err
	}
	view, err := p.CareRefundRequest(ctx, in.RequestID)
	return view, created, err
}

// CareRefundRequest derives the request state from Order's own approval and
// refund rows. It never trusts a stored copy of that state.
func (p *Payment) CareRefundRequest(ctx context.Context, requestID string) (CareRefundRequestView, error) {
	if parsed, err := uuid.Parse(requestID); err != nil || parsed == uuid.Nil {
		return CareRefundRequestView{}, ErrInput
	}
	var v CareRefundRequestView
	var approvalState, execution *string
	var held *bool
	err := p.Store.db.QueryRow(ctx, `SELECT q.request_id::text,q.order_id::text,q.receipt_id::text,q.amount,q.currency,
 ap.approval_id,ap.state,f.id::text,f.execution_state,f.budget_held
FROM care_refund_requests q
JOIN receipts r ON r.id=q.receipt_id AND r.connection_id=$2 AND r.receiver_profile_id=$3
LEFT JOIN LATERAL (SELECT approval_id,state FROM payment_refund_approvals WHERE care_request_id=q.request_id ORDER BY (state='APPROVED') DESC,created_at DESC LIMIT 1) ap ON true
LEFT JOIN refunds f ON f.approval_id=ap.approval_id AND f.execution_mode='MANUAL'
WHERE q.request_id=$1`, requestID, p.Connection, p.Receiver).Scan(&v.RequestID, &v.OrderID, &v.ReceiptID, &v.Amount, &v.Currency, &v.ApprovalID, &approvalState, &v.RefundID, &execution, &held)
	if err != nil {
		return CareRefundRequestView{}, err
	}
	switch {
	case v.ApprovalID == nil || (approvalState != nil && *approvalState == "WITHDRAWN" && v.RefundID == nil):
		v.State, v.ApprovalID = "REQUESTED", nil
	case v.RefundID == nil:
		v.State = "APPROVAL_CREATED"
	case execution != nil && *execution == "VERIFIED_SENT":
		v.State = "FULFILLED"
	case held != nil && !*held:
		v.State = "CANCELLED"
	default:
		v.State = "IN_PROGRESS"
	}
	return v, nil
}

// CreateRefundApprovalForCareRequest lets a FINANCE approver create the
// approval for a Care request. Receipt and amount come from the request so the
// actor cannot change what Care decided; only one live approval may exist.
func (p *Payment) CreateRefundApprovalForCareRequest(ctx context.Context, actor PaymentActor, requestID, beneficiaryAccount, beneficiaryBank, beneficiaryHolder, reason string) (RefundApprovalView, error) {
	if !actor.allows(p, "payment.refund.approve", false) {
		return RefundApprovalView{}, ErrForbidden
	}
	request, err := p.CareRefundRequest(ctx, requestID)
	if err != nil {
		return RefundApprovalView{}, err
	}
	if request.State != "REQUESTED" {
		return RefundApprovalView{}, ErrConflict
	}
	return p.createRefundApproval(ctx, actor, request.ReceiptID, request.Amount, beneficiaryAccount, beneficiaryBank, beneficiaryHolder, reason, requestID)
}

// ListCareRefundRequests shows FINANCE the newest Care requests with their
// derived state so an open request can be turned into an approval.
func (p *Payment) ListCareRefundRequests(ctx context.Context, actor PaymentActor, limit int) ([]CareRefundRequestView, error) {
	if !actor.allows(p, "payment.refund.read", false) {
		return nil, ErrForbidden
	}
	if limit < 1 || limit > 100 {
		limit = 50
	}
	rows, err := p.Store.db.Query(ctx, `SELECT q.request_id::text FROM care_refund_requests q JOIN receipts r ON r.id=q.receipt_id AND r.connection_id=$1 AND r.receiver_profile_id=$2 ORDER BY q.created_at DESC,q.request_id LIMIT $3`, p.Connection, p.Receiver, limit)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return nil, err
	}
	out := make([]CareRefundRequestView, 0, len(ids))
	for _, id := range ids {
		view, err := p.CareRefundRequest(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, view)
	}
	return out, nil
}

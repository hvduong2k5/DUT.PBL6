package order

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/omamx/order-service/internal/persistence"
)

type Link struct {
	Order, Case, Decision, Inspection string
	Amount                            int64
}
type Progress struct {
	Next                                          string
	receipt, approval, refund, reference, attempt string
	version                                       int64
	expired                                       bool
}

func (l Link) reason() string {
	return "QA return " + l.Case + " decision " + l.Decision + " inspection " + l.Inspection
}

var conflict = errors.New("inconsistent payment link")

// Resolve the immutable business keys again on every request, including
// after a lost response or a restart between two independent commits.
func (s *Store) Progress(ctx context.Context, l Link) (Progress, error) {
	var v Progress
	if l.Amount <= 0 || l.Case == "" || l.Decision == "" || l.Inspection == "" {
		return v, conflict
	}
	e := s.s.DB.QueryRow(ctx, `SELECT receipt_id::text FROM allocations WHERE order_id=$1 AND amount>=$2`, l.Order, l.Amount).Scan(&v.receipt)
	if e != nil {
		return v, e
	}
	var amount int64
	e = s.s.DB.QueryRow(ctx, `SELECT approval_id,amount FROM payment_refund_approvals WHERE receipt_id=$1 AND reason=$2 AND state='APPROVED'`, v.receipt, l.reason()).Scan(&v.approval, &amount)
	if errors.Is(e, pgx.ErrNoRows) {
		v.Next = "approve"
		return v, nil
	}
	if e != nil {
		return v, e
	}
	if amount != l.Amount {
		return v, conflict
	}
	var state, status string
	e = s.s.DB.QueryRow(ctx, `SELECT f.id::text,f.version,f.execution_state,f.status,f.amount,COALESCE(a.id::text,''),COALESCE(cert.reference,''),COALESCE(f.claim_until<now(),false)
FROM refunds f LEFT JOIN refund_execution_attempts a ON a.refund_id=f.id AND a.attempt_no=f.current_attempt
LEFT JOIN payment_refund_evidence_records cert ON cert.attempt_id=a.id AND cert.refund_id=f.id
WHERE f.approval_id=$1 AND f.order_id=$2 AND f.receipt_id=$3`, v.approval, l.Order, v.receipt).Scan(&v.refund, &v.version, &state, &status, &amount, &v.attempt, &v.reference, &v.expired)
	if errors.Is(e, pgx.ErrNoRows) {
		v.Next = "accept"
		return v, nil
	}
	if e != nil {
		return v, e
	}
	if amount != l.Amount {
		return v, conflict
	}
	switch state {
	case "AWAITING_EXECUTOR":
		v.Next = "claim"
	case "CLAIMED":
		v.Next = "start"
		if v.expired {
			v.Next = "claim"
		}
	case "STARTED":
		v.Next = "issue"
		if v.reference != "" {
			v.Next = "attach"
		}
	case "EVIDENCE_PENDING":
		v.Next = "verify"
	case "VERIFIED_SENT":
		if status != "SUCCEEDED" {
			return v, conflict
		}
		var recorded bool
		e = s.s.DB.QueryRow(ctx, `SELECT payment_status IN ('REFUNDED','PARTIALLY_REFUNDED') AND EXISTS(SELECT 1 FROM outbox_events WHERE order_id=$1 AND event_type='vn.omama.payment.refund_settled.v1') FROM orders WHERE id=$1`, l.Order).Scan(&recorded)
		if e != nil {
			return v, e
		}
		if !recorded {
			return v, conflict
		}
		v.Next = "done"
	default:
		v.Next = "hold"
	}
	return v, nil
}

const account = "000012345678"
const holder = "QA FIXTURE"

func (s *Store) Act(ctx context.Context, l Link, action, actor, key, note string, mfa time.Time) error {
	v, e := s.Progress(ctx, l)
	if e != nil {
		return e
	}
	if v.Next != action {
		return conflict
	}
	p := s.s.Payment
	a := persistence.PaymentActor{ID: actor, Connection: p.Connection, Receivers: []string{p.Receiver}, MFA: mfa, Permissions: map[string]bool{"payment.refund.read": true}}
	switch action {
	case "approve":
		a.Permissions["payment.refund.approve"] = true
		_, e = p.CreateRefundApproval(ctx, a, v.receipt, l.Amount, account, "VCB", holder, l.reason())
	case "accept":
		a.Permissions["payment.refund.accept"] = true
		_, e = p.AcceptRefundFromApproval(ctx, a, v.approval, key)
	case "claim", "start":
		a.Permissions["payment.refund.execute"] = true
		_, e = p.RefundCommand(ctx, a, p.LocalRefundApproval(), v.refund, action, key, v.version, note)
	case "issue":
		a.Permissions["payment.evidence.issue"] = true
		// No external bank provider is configured on the isolated QA ledger.
		sum := sha256.Sum256([]byte(l.reason() + v.attempt))
		_, e = p.CreateRefundEvidenceRecord(ctx, a, persistence.RefundEvidenceInput{Refund: v.refund, Attempt: v.attempt, Decision: "SENT", Definitive: true, SHA256: fmt.Sprintf("%x", sum), Amount: l.Amount, Beneficiary: account, Bank: "VCB", Holder: holder, BankIdentity: uuid.NewString(), BankReference: "QA-" + v.attempt, Occurred: time.Now().UTC().Truncate(time.Microsecond)})
	case "attach":
		a.Permissions["payment.refund.execute"] = true
		a.Permissions["payment.evidence.write"] = true
		_, e = p.AttachRefundEvidenceBatch(ctx, a, p.LocalRefundEvidence(), v.refund, v.attempt, key, v.version, note, []string{v.reference})
	case "verify":
		a.Permissions["payment.refund.verify"] = true
		cert, err := p.LocalRefundEvidence().RefundEvidence(ctx, v.reference)
		if err != nil {
			return err
		}
		bene, _ := json.Marshal(map[string]string{"account_number": account, "bank_code": "VCB", "account_holder": holder})
		bank := &persistence.RefundBankEvidence{Source: cert.SourceBank, Reference: cert.BankReference, Amount: l.Amount, Currency: "VND", BeneficiaryHash: fmt.Sprintf("%x", sha256.Sum256(bene)), At: cert.Occurred}
		_, e = p.VerifyRefundEvidenceSet(ctx, a, p.LocalRefundEvidence(), v.refund, v.attempt, "SENT", key, v.version, note, []string{v.reference}, bank)
	default:
		return conflict
	}
	return e
}

func (v Progress) Settlement() (string, string, bool) {
	return v.receipt, v.refund, v.Next == "done" && v.receipt != "" && v.refund != ""
}

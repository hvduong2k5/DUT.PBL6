package transport

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/omamx/order-service/internal/app"
	"github.com/omamx/order-service/internal/persistence"
)

// Synthetic operator handoff only. An approved case does not execute a refund.
type careDecision struct {
	Order    string
	Case     uuid.UUID
	Amount   int64
	Currency string
}

func exerciseManualReturnRefund(t *testing.T, s *app.Service, receipt string, decision careDecision) {
	t.Helper()
	ctx := context.Background()
	p := s.Payment
	actor := func(permissions ...string) persistence.PaymentActor {
		staff := persistence.PaymentActor{ID: uuid.NewString(), Connection: p.Connection, Receivers: []string{p.Receiver}, MFA: time.Now(), Permissions: map[string]bool{}}
		for _, perm := range permissions {
			staff.Permissions["payment."+perm] = true
		}
		return staff
	}
	approver := actor("refund.approve", "refund.accept", "refund.read")
	acceptor := actor("refund.accept", "refund.read")
	executor := actor("refund.execute", "evidence.write", "refund.read", "refund.verify")
	verifier := actor("evidence.issue", "refund.verify", "refund.read")
	check := func(step string, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(step, err)
		}
	}
	var paid int64
	var before int
	check("allocated receipt", s.DB.QueryRow(ctx, `SELECT amount,(SELECT count(*) FROM refunds WHERE order_id=$1) FROM allocations WHERE order_id=$1 AND receipt_id=$2`, decision.Order, receipt).Scan(&paid, &before))
	if before != 0 || decision.Amount <= 0 || decision.Amount >= paid {
		t.Fatal("expected one partial return without an automatic payout")
	}
	const account = "000012345678"
	const holder = "QA FIXTURE"
	approval, err := p.CreateRefundApproval(ctx, approver, receipt, decision.Amount, account, "VCB", holder, "QA case "+decision.Case.String())
	check("finance approval", err)
	if _, err = p.AcceptRefundFromApproval(ctx, approver, approval.ID, uuid.NewString()); !errors.Is(err, persistence.ErrForbidden) {
		t.Fatal("self acceptance", err)
	}
	key := uuid.NewString()
	refund, err := p.AcceptRefundFromApproval(ctx, acceptor, approval.ID, key)
	check("accept", err)
	replay, err := p.AcceptRefundFromApproval(ctx, acceptor, approval.ID, key)
	check("accept replay", err)
	if refund.Order == nil || *refund.Order != decision.Order || replay.ID != refund.ID || refund.Amount != decision.Amount {
		t.Fatal("wrong order, amount or duplicate refund")
	}
	reader := p.LocalRefundApproval()
	claim, err := p.RefundCommand(ctx, executor, reader, refund.ID, "claim", uuid.NewString(), refund.Version, "QA claim")
	check("claim", err)
	started, err := p.RefundCommand(ctx, executor, reader, refund.ID, "start", uuid.NewString(), claim.Version, "QA execution")
	check("start", err)
	if started.AttemptID == nil {
		t.Fatal("missing refund attempt")
	}
	attempt := *started.AttemptID
	cert, err := p.CreateRefundEvidenceRecord(ctx, verifier, persistence.RefundEvidenceInput{
		Refund: refund.ID, Attempt: attempt, Decision: "SENT", Definitive: true, SHA256: strings.Repeat("b", 64), Amount: decision.Amount, Beneficiary: account, Bank: "VCB", Holder: holder, BankIdentity: uuid.NewString(), BankReference: "FT-QA-0001", Occurred: time.Now().UTC().Truncate(time.Microsecond),
	})
	check("synthetic bank evidence", err)
	refs := []string{cert.Reference}
	attached, err := p.AttachRefundEvidenceBatch(ctx, executor, p.LocalRefundEvidence(), refund.ID, attempt, uuid.NewString(), started.Version, "QA evidence", refs)
	check("attach", err)
	bene, err := json.Marshal(map[string]string{"account_number": account, "bank_code": "VCB", "account_holder": holder})
	check("beneficiary", err)
	digest := sha256.Sum256(bene)
	bank := &persistence.RefundBankEvidence{Source: cert.SourceBank, Reference: cert.BankReference, Amount: decision.Amount, Currency: decision.Currency, BeneficiaryHash: hex.EncodeToString(digest[:]), At: cert.Occurred}
	verify := func(a persistence.PaymentActor) error {
		_, err := p.VerifyRefundEvidenceSet(ctx, a, p.LocalRefundEvidence(), refund.ID, attempt, "SENT", uuid.NewString(), attached.Version, "QA independent verification", refs, bank)
		return err
	}
	if err = verify(executor); !errors.Is(err, persistence.ErrForbidden) {
		t.Fatal("expected forbidden for executor verification, got", err)
	}
	check("verify", verify(verifier))
	var status string
	var count, events int
	var amount int64
	check("settlement", s.DB.QueryRow(ctx, `SELECT payment_status,
 (SELECT count(*) FROM refunds WHERE order_id=$1),
 (SELECT COALESCE(sum(amount),0) FROM refunds WHERE order_id=$1 AND status='SUCCEEDED' AND execution_state='VERIFIED_SENT'),
 (SELECT count(*) FROM outbox_events WHERE order_id=$1 AND event_type='vn.omama.payment.refund_settled.v1')
 FROM orders WHERE id=$1`, decision.Order).Scan(&status, &count, &amount, &events))
	if status != "PARTIALLY_REFUNDED" || count != 1 || events != 1 || amount != decision.Amount {
		t.Fatalf("unexpected settlement status=%s refunds=%d amount=%d events=%d", status, count, amount, events)
	}
	t.Logf("QA return approved, allocated=%d refunded=%d retained=%d %s status=%s settlements=%d", paid, amount, paid-amount, decision.Currency, status, events)
}

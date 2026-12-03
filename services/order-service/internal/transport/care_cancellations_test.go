package transport

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/omamx/order-service/internal/app"
	"github.com/omamx/order-service/internal/careprovider"
	"github.com/omamx/order-service/internal/persistence"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Runs on the authenticated real PostgreSQL Order fixture. Care proof HTTP is a
// controlled test server, not a claim of live broker/browser acceptance.
func exerciseCareCancellation(t *testing.T, s *app.Service, orderID, owner string, call func(app.CareReturnAdmissionInput, string) *httptest.ResponseRecorder) {
	t.Helper()
	ctx := context.Background()
	// Verified-hold mode disables the legacy Care event writer. Historical
	// baseline/cutover is still an operator gate, not inferred from one flag.
	priorHoldReader := s.CareHolds
	holds, holdErr := careprovider.NewHoldClient("https://care.invalid", strings.Repeat("h", 32), false)
	if holdErr != nil {
		t.Fatal(holdErr)
	}
	s.CareHolds = holds
	defer func() { s.CareHolds = priorHoldReader }()
	in := app.CareReturnAdmissionInput{CaseID: uuid.NewString(), CustomerID: owner, RequestHash: strings.Repeat("d", 64)}
	key := "cancellation-admission-test-key-001"
	if out := call(in, key); out.Code != 200 {
		t.Fatal("cancellation admission setup", out.Code, out.Body.String())
	}
	var hash string
	if err := s.DB.QueryRow(ctx, `SELECT idempotency_hash FROM core_care_return_admissions WHERE case_id=$1`, in.CaseID).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	p := persistence.CareReturnCancellation{ContractVersion: "care-return-intake-cancellation.v1", CaseID: in.CaseID, OrderID: orderID, CustomerID: owner, IdempotencyHash: hash, RequestHash: in.RequestHash, CancelledAt: time.Now().UTC().Add(-time.Second).Truncate(time.Microsecond)}
	status := 404
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/internal/returns/"+in.CaseID+"/intake-cancellation" || r.Header.Get("X-Internal-Token") != strings.Repeat("c", 32) {
			t.Error("unsafe proof request")
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]any{"data": p})
	}))
	defer server.Close()
	reader, err := careprovider.NewCancellationClient(server.URL, strings.Repeat("c", 32), false)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.ReconcileCareReturnCancellation(ctx, in.CaseID, reader); err == nil {
		t.Fatal("404 treated as release proof")
	}
	status = 200
	p.RequestHash = strings.Repeat("e", 64)
	if err = s.ReconcileCareReturnCancellation(ctx, in.CaseID, reader); err == nil {
		t.Fatal("wrong request hash released admission")
	}
	p.RequestHash = in.RequestHash
	// A late identical admission may win the lock first and return the old
	// receipt, but it must never reopen after cancellation commits.
	done := make(chan error, 1)
	go func() { done <- s.ReconcileCareReturnCancellation(ctx, in.CaseID, reader) }()
	if out := call(in, key); out.Code != 200 && out.Code != 409 {
		t.Fatal("unexpected racing replay", out.Code)
	}
	if err = <-done; err != nil {
		t.Fatal("verified cancellation failed", err)
	}
	if err = s.ReconcileCareReturnCancellation(ctx, in.CaseID, reader); err != nil {
		t.Fatal("stable cancellation replay failed", err)
	}
	var active bool
	var state string
	if err = s.DB.QueryRow(ctx, `SELECT has_active_case FROM orders WHERE id=$1`, orderID).Scan(&active); err != nil || active {
		t.Fatal("exact cancellation did not release", active, err)
	}
	if err = s.DB.QueryRow(ctx, `SELECT state FROM core_care_return_admissions WHERE case_id=$1`, in.CaseID).Scan(&state); err != nil || state != "CANCELLED" {
		t.Fatal("missing terminal admission", state, err)
	}
	if out := call(in, key); out.Code != 409 {
		t.Fatal("late identical admission succeeded", out.Code)
	}
	in.CaseID = uuid.NewString()
	if out := call(in, key); out.Code != 409 {
		t.Fatal("retry key reassigned after cancellation", out.Code)
	}
	// Cancellation can also arrive before any admission. Retain a tombstone
	// rather than treating absence as a successful, unrecorded no-op.
	key = "cancellation-before-admission-test-002"
	sum := sha256.Sum256([]byte(key))
	p.CaseID = in.CaseID
	p.IdempotencyHash = hex.EncodeToString(sum[:])
	start := make(chan struct{})
	go func() { <-start; done <- s.ReconcileCareReturnCancellation(ctx, in.CaseID, reader) }()
	close(start)
	if out := call(in, key); out.Code != 200 && out.Code != 409 {
		t.Fatal("unexpected admission/cancellation race", out.Code, out.Body.String())
	}
	if err = <-done; err != nil {
		t.Fatal("pre-admission cancellation failed", err)
	}
	if out := call(in, key); out.Code != 409 {
		t.Fatal("pre-admission tombstone did not block retry", out.Code)
	}
}

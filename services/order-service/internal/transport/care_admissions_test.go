package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/omamx/order-service/internal/app"
	"github.com/omamx/order-service/internal/persistence"
)

func TestCareAdmissionDefaultOffAndDedicatedWriter(t *testing.T) {
	router := chi.NewRouter()
	registerCareOwnership(router, &app.Service{})
	invoke := func(token string, duplicate bool) int {
		req := httptest.NewRequest("POST", "/api/v1/internal/orders/"+uuid.NewString()+"/care-return-admissions", strings.NewReader(`{}`))
		req.Header.Set("X-Internal-Token", token)
		if duplicate {
			req.Header.Add("X-Internal-Token", token)
		}
		out := httptest.NewRecorder()
		router.ServeHTTP(out, req)
		if out.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("missing no-store")
		}
		return out.Code
	}
	t.Setenv("ORDER_CARE_RETURN_ADMISSIONS_ENABLED", "false")
	if invoke("", false) != 404 {
		t.Fatal("admissions not default off")
	}
	t.Setenv("ORDER_CARE_RETURN_ADMISSIONS_ENABLED", "true")
	t.Setenv("ORDER_CARE_RETURN_ADMISSION_TOKEN", strings.Repeat("w", 32))
	for _, token := range []string{"", strings.Repeat("c", 32), "Bearer employee-token"} {
		if invoke(token, false) != 401 {
			t.Fatal("credential bypass")
		}
	}
	if invoke(strings.Repeat("w", 32), true) != 401 {
		t.Fatal("duplicate credential accepted")
	}
	t.Setenv("ORDER_CARE_RETURN_TOKEN", strings.Repeat("w", 32))
	if invoke(strings.Repeat("w", 32), false) != 503 {
		t.Fatal("read/write token reused")
	}
	t.Setenv("ORDER_CARE_RETURN_TOKEN", strings.Repeat("c", 32))
	for _, body := range []string{`{}`, `[]`, `{"case_id":"x","case_id":"y","customer_id":"z","request_hash":"a"}`, `{"case_id":"x","customer_id":"y","request_hash":"a","extra":true}`, `{"case_id":null,"customer_id":"y","request_hash":"a"}`, `{} {}`, strings.Repeat("x", 4097)} {
		req := httptest.NewRequest("POST", "/api/v1/internal/orders/"+uuid.NewString()+"/care-return-admissions", strings.NewReader(body))
		req.Header.Set("X-Internal-Token", strings.Repeat("w", 32))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "admission-body-test-001")
		out := httptest.NewRecorder()
		router.ServeHTTP(out, req)
		if out.Code != 400 {
			t.Fatalf("malformed admission accepted: %d", out.Code)
		}
	}
}

type admissionCompletionAuthority struct {
	decide func(string, int64) (persistence.CompletionDecision, error)
}

func (a admissionCompletionAuthority) Completion(_ context.Context, id string, version int64) (persistence.CompletionDecision, error) {
	return a.decide(id, version)
}

// Called with the authenticated encrypted Order/payment/packing fixture. No live
// Care caller is wired; the low-level proof application uses synthetic proof data.
func exerciseCareAdmissions(t *testing.T, s *app.Service, router http.Handler, orderID, owner string) {
	t.Helper()
	ctx := context.Background()
	token := strings.Repeat("w", 32)
	t.Setenv("ORDER_CARE_RETURN_ADMISSIONS_ENABLED", "true")
	t.Setenv("ORDER_CARE_RETURN_ADMISSION_TOKEN", token)
	in := app.CareReturnAdmissionInput{CaseID: uuid.NewString(), CustomerID: owner, RequestHash: strings.Repeat("a", 64)}
	key := "admission-test-retry-key-001"
	call := func(value app.CareReturnAdmissionInput, key string) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(value)
		req := httptest.NewRequest("POST", "/api/v1/internal/orders/"+orderID+"/care-return-admissions", bytes.NewReader(raw))
		req.Header.Set("X-Internal-Token", token)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", key)
		out := httptest.NewRecorder()
		router.ServeHTTP(out, req)
		return out
	}
	expect := func(out *httptest.ResponseRecorder, status int) {
		t.Helper()
		if out.Code != status {
			t.Fatalf("admission got=%d want=%d: %s", out.Code, status, out.Body.String())
		}
	}
	other := in
	other.CustomerID = uuid.NewString()
	expect(call(other, key), 404)
	// Both journal insertion and derived barrier must roll back on an SQL failure.
	_, err := s.DB.Exec(ctx, `CREATE FUNCTION fail_test_admission() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected admission failure'; END $$;
 CREATE TRIGGER fail_test_admission BEFORE UPDATE ON orders FOR EACH ROW EXECUTE FUNCTION fail_test_admission()`)
	if err != nil {
		t.Fatal(err)
	}
	expect(call(in, key), 503)
	var count int
	if err = s.DB.QueryRow(ctx, `SELECT count(*) FROM core_care_return_admissions WHERE case_id=$1`, in.CaseID).Scan(&count); err != nil || count != 0 {
		t.Fatal("failed admission persisted", err, count)
	}
	_, err = s.DB.Exec(ctx, `DROP TRIGGER fail_test_admission ON orders; DROP FUNCTION fail_test_admission()`)
	if err != nil {
		t.Fatal(err)
	}
	// Capture a completion candidate first. Admission must still win after the
	// authority returns because CompleteDue rechecks under the SAME Order row lock.
	_, err = s.DB.Exec(ctx, `UPDATE orders SET completion_due_at=clock_timestamp()-interval '1 minute' WHERE id=$1`, orderID)
	if err != nil {
		t.Fatal(err)
	}
	started, resume := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- s.Payment.Store.CompleteDue(ctx, admissionCompletionAuthority{decide: func(id string, version int64) (persistence.CompletionDecision, error) {
			close(started)
			<-resume
			return persistence.CompletionDecision{Order: id, Version: version, Allowed: true, Decision: "synthetic-admission-race", Expires: time.Now().Add(time.Minute)}, nil
		}})
	}()
	select {
	case <-started:
	case <-time.After(10 * time.Second):
		close(resume)
		t.Fatal("completion candidate not observed")
	}
	first := call(in, key)
	close(resume)
	expect(first, 200)
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	replay := call(in, key)
	expect(replay, 200)
	if first.Body.String() != replay.Body.String() {
		t.Fatal("retry did not preserve original receipt")
	}
	replays := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() { replays <- call(in, key) }()
	}
	for range 2 {
		out := <-replays
		expect(out, 200)
		if out.Body.String() != first.Body.String() {
			t.Fatal("concurrent replay changed receipt")
		}
	}
	var held bool
	var status string
	if err = s.DB.QueryRow(ctx, `SELECT has_active_case,status FROM orders WHERE id=$1`, orderID).Scan(&held, &status); err != nil || !held || status != "DELIVERED" {
		t.Fatal("completion passed admission", held, status, err)
	}
	changed := in
	changed.RequestHash = strings.Repeat("b", 64)
	expect(call(changed, key), 409)
	changed = in
	changed.CaseID = uuid.NewString()
	expect(call(changed, key), 409)
	expect(call(changed, "different-admission-key-002"), 409)
	// Raw retry key is not retained; journal identity cannot be changed/deleted.
	var storedHash string
	if err = s.DB.QueryRow(ctx, `SELECT idempotency_hash FROM core_care_return_admissions WHERE case_id=$1`, in.CaseID).Scan(&storedHash); err != nil || storedHash == key || len(storedHash) != 64 {
		t.Fatal("unsafe admission journal", err)
	}
	if _, err = s.DB.Exec(ctx, `DELETE FROM core_care_return_admissions WHERE case_id=$1`, in.CaseID); err == nil {
		t.Fatal("admission evidence deleted")
	}
	// An unrelated terminal case must not release the pending admission.
	proof := persistence.CareReturnHold{ContractVersion: "care-return-hold.v1", CaseID: uuid.NewString(), OrderID: orderID, Revision: 1, Active: false, OccurredAt: time.Now().Add(-time.Second)}
	if err = s.Payment.Store.ApplyCareReturnHold(ctx, uuid.NewString(), proof); err != nil {
		t.Fatal(err)
	}
	if err = s.DB.QueryRow(ctx, `SELECT has_active_case FROM orders WHERE id=$1`, orderID).Scan(&held); err != nil || !held {
		t.Fatal("unrelated case released pending admission", err)
	}
	// Even a drifted derived flag cannot make completion skip the pending journal.
	_, err = s.DB.Exec(ctx, `UPDATE orders SET has_active_case=false WHERE id=$1`, orderID)
	if err != nil {
		t.Fatal(err)
	}
	err = s.Payment.Store.CompleteDue(ctx, admissionCompletionAuthority{decide: func(string, int64) (persistence.CompletionDecision, error) {
		t.Error("pending candidate reached authority")
		return persistence.CompletionDecision{}, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.DB.Exec(ctx, `UPDATE orders SET has_active_case=true WHERE id=$1`, orderID)
	if err != nil {
		t.Fatal(err)
	}
	proof.CaseID = in.CaseID
	proof.Active = true
	if err = s.Payment.Store.ApplyCareReturnHold(ctx, uuid.NewString(), proof); err != nil {
		t.Fatal(err)
	}
	var admissionState string
	if err = s.DB.QueryRow(ctx, `SELECT state FROM core_care_return_admissions WHERE case_id=$1`, in.CaseID).Scan(&admissionState); err != nil || admissionState != "CONFIRMED" {
		t.Fatal("exact case not confirmed", err)
	}
	proof.Revision++
	proof.Active = false
	if err = s.Payment.Store.ApplyCareReturnHold(ctx, uuid.NewString(), proof); err != nil {
		t.Fatal(err)
	}
	if err = s.DB.QueryRow(ctx, `SELECT has_active_case FROM orders WHERE id=$1`, orderID).Scan(&held); err != nil || held {
		t.Fatal("terminal exact proof did not release", err)
	}
	expect(call(in, key), 200)
	// Reverse ordering: after real completion wins, a new admission is rejected.
	exerciseCareCancellation(t, s, orderID, owner, call)
	err = s.Payment.Store.CompleteDue(ctx, admissionCompletionAuthority{decide: func(id string, version int64) (persistence.CompletionDecision, error) {
		return persistence.CompletionDecision{Order: id, Version: version, Allowed: true, Decision: "synthetic-after-admission-closed", Expires: time.Now().Add(time.Minute)}, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.DB.QueryRow(ctx, `SELECT status FROM orders WHERE id=$1`, orderID).Scan(&status); err != nil || status != "COMPLETED" {
		t.Fatal("completion fixture did not advance after release", status, err)
	}
	changed = in
	changed.CaseID = uuid.NewString()
	expect(call(changed, "post-completion-key-003"), 409)
}

package returninspection

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func apiProposal(f disposalFixtureData) DisposalProposalCommand {
	return DisposalProposalCommand{f.inspection, 0, []DisposalLine{{f.lines[0].CaseLineID, 1}, {f.lines[1].CaseLineID, 0}}, "Private disposal proposal"}
}
func TestDisposalAPIStoreFrozenReplayAndIndependentDecision(t *testing.T) {
	s := Store{inspectionDB(t)}
	f := disposalFixture(t, s.DB)
	ctx := context.Background()
	c := apiProposal(f)
	key := uuid.NewString()
	before, err := s.DisposalRead(ctx, f.request, f.warehouse, f.maker, uuid.NewString())
	require.NoError(t, err)
	require.Nil(t, before.Latest)
	require.Zero(t, before.Revision)
	original, created, err := s.ProposeDisposal(ctx, f.request, f.warehouse, f.maker, key, uuid.NewString(), c)
	require.NoError(t, err)
	require.True(t, created)
	reordered := c
	reordered.Lines = []DisposalLine{c.Lines[1], c.Lines[0]}
	replay, created, err := s.ProposeDisposal(ctx, f.request, f.warehouse, f.maker, key, uuid.NewString(), reordered)
	require.NoError(t, err)
	require.False(t, created)
	require.Equal(t, original, replay)
	changed := c
	changed.Reason = "Changed private reason"
	_, _, err = s.ProposeDisposal(ctx, f.request, f.warehouse, f.maker, key, uuid.NewString(), changed)
	require.ErrorIs(t, err, ErrConflict)
	_, _, err = s.ProposeDisposal(ctx, f.request, f.warehouse, f.maker, uuid.NewString(), uuid.NewString(), c)
	require.ErrorIs(t, err, ErrDisposalState)
	decision := DisposalDecisionCommand{1, true, "Independent manager decision"}
	_, _, err = s.DecideDisposal(ctx, f.request, f.warehouse, f.maker, uuid.NewString(), uuid.NewString(), original.ProposalID, decision)
	require.ErrorIs(t, err, ErrGoodsForbidden)
	stale := decision
	stale.ExpectedRevision = 2
	_, _, err = s.DecideDisposal(ctx, f.request, f.warehouse, f.manager, uuid.NewString(), uuid.NewString(), original.ProposalID, stale)
	require.ErrorIs(t, err, ErrDisposalState)
	_, _, err = s.DecideDisposal(ctx, f.request, f.warehouse, f.manager, uuid.NewString(), uuid.NewString(), uuid.NewString(), decision)
	require.ErrorIs(t, err, ErrNotFound)
	dkey := uuid.NewString()
	approved, created, err := s.DecideDisposal(ctx, f.request, f.warehouse, f.manager, dkey, uuid.NewString(), original.ProposalID, decision)
	require.NoError(t, err)
	require.True(t, created)
	decisionReplay, created, err := s.DecideDisposal(ctx, f.request, f.warehouse, f.manager, dkey, uuid.NewString(), original.ProposalID, decision)
	require.NoError(t, err)
	require.False(t, created)
	require.Equal(t, approved, decisionReplay)
	replay, created, err = s.ProposeDisposal(ctx, f.request, f.warehouse, f.maker, key, uuid.NewString(), c)
	require.NoError(t, err)
	require.False(t, created)
	require.Equal(t, original, replay, "approval must not alter original proposal receipt")
	view, err := s.DisposalRead(ctx, f.request, f.warehouse, f.manager, uuid.NewString())
	require.NoError(t, err)
	require.Equal(t, "APPROVED_PENDING_EXECUTION", view.Latest.Status)
	require.Equal(t, before.Remaining, view.Remaining)
	_, _, err = s.DecideDisposal(ctx, f.request, f.warehouse, f.manager, uuid.NewString(), uuid.NewString(), original.ProposalID, decision)
	require.ErrorIs(t, err, ErrDisposalState)
	_, err = s.DisposalRead(ctx, f.request, uuid.NewString(), f.manager, uuid.NewString())
	require.ErrorIs(t, err, ErrGoodsForbidden)
	// Same actor/key cannot silently become another action or target.
	_, _, err = s.ProposeDisposal(ctx, f.request, f.warehouse, f.manager, dkey, uuid.NewString(), c)
	require.ErrorIs(t, err, ErrConflict)
	other := disposalFixture(t, s.DB)
	_, _, err = s.ProposeDisposal(ctx, other.request, other.warehouse, f.maker, key, uuid.NewString(), apiProposal(other))
	require.ErrorIs(t, err, ErrConflict)
	raw, err := json.Marshal(view)
	require.NoError(t, err)
	require.Contains(t, string(raw), c.Reason, "scoped reviewer must see the proposal rationale")
	for _, private := range []string{f.maker, f.manager, decision.Reason, key, "command_hash", "key_hash"} {
		require.NotContains(t, string(raw), private)
	}
	for _, table := range []string{"inventory_return_disposal_completions", "inventory_items", "batches", "stock_receipts", "stock_adjustments", "stock_reservations", "outbox_events"} {
		var n int
		require.NoError(t, s.DB.QueryRow("SELECT count(*) FROM "+table).Scan(&n))
		if table == "outbox_events" {
			require.Zero(t, nonAuditOutbox(t, s.DB), table)
			continue
		}
		require.Zero(t, n, table)
	}
}
func TestDisposalAPIStoreRejectionRevisionAuditRollbackAndConcurrency(t *testing.T) {
	s := Store{inspectionDB(t)}
	f := disposalFixture(t, s.DB)
	ctx := context.Background()
	c := apiProposal(f)
	// Failed command audit must roll back every stage and leave the key reusable.
	_, err := s.DB.Exec(`CREATE FUNCTION fail_disposal_audit_test() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'synthetic private failure'; END $$;
    CREATE TRIGGER fail_disposal_audit_test BEFORE INSERT ON inventory_return_disposal_audit FOR EACH ROW EXECUTE FUNCTION fail_disposal_audit_test()`)
	require.NoError(t, err)
	key := uuid.NewString()
	_, _, err = s.ProposeDisposal(ctx, f.request, f.warehouse, f.maker, key, uuid.NewString(), c)
	require.Error(t, err)
	for _, table := range []string{"commands", "proposals", "audit"} {
		var n int
		require.NoError(t, s.DB.QueryRow("SELECT count(*) FROM inventory_return_disposal_"+table).Scan(&n))
		require.Zero(t, n)
	}
	_, err = s.DB.Exec(`DROP TRIGGER fail_disposal_audit_test ON inventory_return_disposal_audit`)
	require.NoError(t, err)
	var wg sync.WaitGroup
	results := make(chan DisposalCommandReceipt, 2)
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, _, e := s.ProposeDisposal(ctx, f.request, f.warehouse, f.maker, key, uuid.NewString(), c)
			results <- r
			errs <- e
		}()
	}
	wg.Wait()
	require.NoError(t, <-errs)
	require.NoError(t, <-errs)
	p := <-results
	require.Equal(t, p, <-results)
	// One independent competing decision wins; no approve/reject race can overwrite it.
	errs = make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, e := s.DecideDisposal(ctx, f.request, f.warehouse, f.manager, uuid.NewString(), uuid.NewString(), p.ProposalID, DisposalDecisionCommand{1, false, "Reject disposal plan"})
			errs <- e
		}()
	}
	wg.Wait()
	winners := 0
	for i := 0; i < 2; i++ {
		e := <-errs
		if e == nil {
			winners++
		} else {
			require.ErrorIs(t, e, ErrDisposalState)
		}
	}
	require.Equal(t, 1, winners)
	view, err := s.DisposalRead(ctx, f.request, f.warehouse, f.maker, uuid.NewString())
	require.NoError(t, err)
	require.Equal(t, "REJECTED", view.Latest.Status)
	c.ExpectedRevision = 1
	_, _, err = s.ProposeDisposal(ctx, f.request, f.warehouse, f.maker, uuid.NewString(), uuid.NewString(), c)
	require.NoError(t, err)
	// Fail closed on audited read/replay: no response may bypass audit storage.
	_, err = s.DB.Exec(`CREATE TRIGGER fail_disposal_access_test BEFORE INSERT ON inventory_return_disposal_access FOR EACH ROW EXECUTE FUNCTION fail_disposal_audit_test()`)
	require.NoError(t, err)
	_, err = s.DisposalRead(ctx, f.request, f.warehouse, f.maker, uuid.NewString())
	require.Error(t, err)
	_, _, err = s.ProposeDisposal(ctx, f.request, f.warehouse, f.maker, key, uuid.NewString(), apiProposal(f))
	require.Error(t, err)
	_, err = s.DB.Exec(`DROP TRIGGER fail_disposal_access_test ON inventory_return_disposal_access`)
	require.NoError(t, err)
	down, err := os.ReadFile("../../migrations/000015_return_disposal_access.down.sql")
	require.NoError(t, err)
	_, err = s.DB.Exec(string(down))
	require.Error(t, err, "retained access audit blocks rollback")
	for _, sql := range []string{"UPDATE inventory_return_disposal_access SET action=action", "DELETE FROM inventory_return_disposal_access", "TRUNCATE inventory_return_disposal_access"} {
		_, err = s.DB.Exec(sql)
		require.Error(t, err)
	}
}
func TestDisposalJSONStrictFieldsAndCanonicalCounts(t *testing.T) {
	c := DisposalProposalCommand{uuid.NewString(), 0, []DisposalLine{{uuid.NewString(), 1}}, "Reason"}
	raw, err := json.Marshal(c)
	require.NoError(t, err)
	_, err = decodeDisposalProposal(raw)
	require.NoError(t, err)
	for _, bad := range []string{
		strings.Replace(string(raw), `"quantity":1`, `"quantity":null`, 1), strings.Replace(string(raw), `"quantity":1`, `"quantity":1.0`, 1), strings.Replace(string(raw), `"quantity":1`, `"quantity":2147483648`, 1), strings.Replace(string(raw), `"quantity":1`, `"Quantity":1`, 1), strings.Replace(string(raw), `"quantity":1`, `"quantity":1,"quantity":1`, 1), strings.Replace(string(raw), `"expected_revision":0`, `"expected_revision":null`, 1), strings.Replace(string(raw), `"expected_revision":0`, `"expected_revision":2147483647`, 1), strings.Replace(string(raw), `"Reason"`, `" Reason "`, 1), strings.Replace(string(raw), `"Reason"`, `"\u0000"`, 1), string(raw) + `{}`, strings.Replace(string(raw), `"reason":`, `"actor_id":"spoofed","reason":`, 1),
	} {
		_, err = decodeDisposalProposal([]byte(bad))
		require.Error(t, err, bad)
	}
	for _, bad := range []string{`{"expected_revision":1,"approved":null,"reason":"Reason"}`, `{"expected_revision":1,"reason":"Reason"}`, `{"expected_revision":1,"approved":true,"Approved":false,"reason":"Reason"}`} {
		_, err = decodeDisposalDecision([]byte(bad))
		require.Error(t, err)
	}
}

func TestDisposalHTTPActualJWTAndPostgresPlanningFlow(t *testing.T) {
	s := Store{inspectionDB(t)}
	f := disposalFixture(t, s.DB)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	o := GoodsOptions{true, f.warehouse, &key.PublicKey, "https://issuer.test/realm", "omama-api"}
	sign := func(actor string, grants []string) string {
		token, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{"iss": o.Issuer, "aud": o.Audience, "sub": "disposal-test", "user_id": actor, "principal_type": "EMPLOYEE", "iat": time.Now().Add(-time.Minute).Unix(), "exp": time.Now().Add(time.Hour).Unix(), "permission_grants": grants}).SignedString(key)
		require.NoError(t, err)
		return token
	}
	grants := []string{DisposalView + "#GLOBAL", DisposalPropose + "#WAREHOUSE#" + f.warehouse, DisposalApprove + "#WAREHOUSE#" + f.warehouse, "ORDER_VIEW#BRANCH#BR-01", "OTHER#CHANNEL#WEB"}
	maker, manager := sign(f.maker, grants), sign(f.manager, grants)
	handler := DisposalHandler(s, o)
	call := func(method, path, token, k, body string, edit func(*http.Request)) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		r.Header.Set("Idempotency-Key", k)
		r.Header.Set("Content-Type", "application/json")
		if edit != nil {
			edit(r)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
		require.Equal(t, "application/json", w.Header().Get("Content-Type"))
		require.True(t, UUID(w.Header().Get("X-Request-Id")))
		var bodyValue any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &bodyValue))
		observation, err := json.Marshal(map[string]any{"method": method, "path": r.URL.Path, "status": w.Code, "body": bodyValue})
		require.NoError(t, err)
		t.Logf("DISPOSAL_HTTP=%s", observation)
		return w
	}
	path := GoodsPath + f.request
	for _, token := range []string{"", "peer-service-secret", maker + "tampered"} {
		w := call("GET", path+"/disposal", token, "", "", nil)
		require.Equal(t, 401, w.Code)
		require.Contains(t, w.Body.String(), `"requestId"`)
	}
	w := call("GET", path+"/disposal", maker, "", "", nil)
	require.Equal(t, 200, w.Code)
	w = call("GET", GoodsPath+uuid.NewString()+"/disposal", maker, "", "", nil)
	require.Equal(t, 404, w.Code)
	registration, _, err := s.Register(context.Background(), scopeFixture(), uuid.NewString())
	require.NoError(t, err)
	w = call("GET", GoodsPath+registration.ID+"/disposal", maker, "", "", nil)
	require.Equal(t, 409, w.Code)
	require.Contains(t, w.Body.String(), "STATE_CONFLICT")
	c := apiProposal(f)
	raw, _ := json.Marshal(c)
	k := uuid.NewString()
	for _, token := range []string{sign(f.maker, []string{DisposalView + "#GLOBAL", DisposalPropose + "#GLOBAL"}), sign(f.maker, []string{DisposalView + "#GLOBAL", DisposalPropose + "#WAREHOUSE#" + uuid.NewString()}), sign(f.maker, []string{"RETURN_GOODS_INSPECT#GLOBAL", "ROLE_ADMIN#GLOBAL"})} {
		w = call("POST", path+"/disposal-proposals", token, k, string(raw), nil)
		require.Equal(t, 403, w.Code)
	}
	for _, tc := range []struct {
		method, suffix, body string
		status               int
		edit                 func(*http.Request)
	}{
		{"GET", "/disposal?x=1", "", 400, nil}, {"GET", "/disposal", "x", 400, nil}, {"POST", "/disposal-proposals", string(raw), 415, func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }},
		{"POST", "/disposal-proposals", string(raw), 400, func(r *http.Request) { r.Header.Add("Idempotency-Key", uuid.NewString()) }},
		{"POST", "/disposal-proposals", string(raw), 400, func(r *http.Request) { r.Header.Set("Idempotency-Key", "invalid,original-key") }},
		{"POST", "/disposal-proposals", strings.Repeat("x", 16385), 413, nil}, {"POST", "/disposal-proposals", "{}", 400, nil},
		{"GET", "/disposal-proposals", "", 405, nil}, {"POST", "/disposal-proposals/" + uuid.NewString() + "/complete", "{}", 404, nil},
		{"GET", "//disposal", "", 404, nil}, {"GET", "/%64isposal", "", 404, nil},
	} {
		w = call(tc.method, path+tc.suffix, maker, k, tc.body, tc.edit)
		require.Equal(t, tc.status, w.Code, w.Body.String())
		require.Empty(t, w.Header().Get("Location"))
	}
	w = call("POST", path+"/disposal-proposals", maker, k, string(raw), func(r *http.Request) { r.Header.Set("X-Actor-Id", f.manager) })
	require.Equal(t, 201, w.Code, w.Body.String())
	originalBody := w.Body.String()
	w = call("POST", path+"/disposal-proposals", maker, uuid.NewString(), string(raw), nil)
	require.Equal(t, 409, w.Code)
	require.Contains(t, w.Body.String(), "STATE_CONFLICT")
	changed := c
	changed.Reason = "Different private proposal"
	changedRaw, err := json.Marshal(changed)
	require.NoError(t, err)
	w = call("POST", path+"/disposal-proposals", maker, k, string(changedRaw), nil)
	require.Equal(t, 409, w.Code)
	require.Contains(t, w.Body.String(), "IDEMPOTENCY_CONFLICT")
	var response struct {
		Data DisposalCommandReceipt `json:"data"`
	}
	require.NoError(t, json.Unmarshal([]byte(originalBody), &response))
	p := response.Data
	decisionPath := path + "/disposal-proposals/" + p.ProposalID + "/decision"
	decision := `{"expected_revision":1,"approved":true,"reason":"Independent review"}`
	w = call("POST", decisionPath, maker, uuid.NewString(), decision, nil)
	require.Equal(t, 403, w.Code, "spoofed actor header did not change maker")
	managerKey := uuid.NewString()
	w = call("POST", decisionPath, manager, managerKey, decision, nil)
	require.Equal(t, 201, w.Code, w.Body.String())
	decisionBody := w.Body.String()
	w = call("POST", decisionPath, manager, managerKey, decision, nil)
	require.Equal(t, 200, w.Code)
	require.Equal(t, decisionBody, w.Body.String())
	w = call("POST", path+"/disposal-proposals", maker, k, string(raw), nil)
	require.Equal(t, 200, w.Code)
	require.Equal(t, originalBody, w.Body.String())
	// Losing authority must prevent replay as well as new writes.
	w = call("POST", path+"/disposal-proposals", sign(f.maker, []string{DisposalView + "#GLOBAL"}), k, string(raw), nil)
	require.Equal(t, 403, w.Code)
	w = call("GET", path+"/disposal", manager, "", "", nil)
	require.Equal(t, 200, w.Code)
	require.Contains(t, w.Body.String(), "APPROVED_PENDING_EXECUTION")
	require.NotContains(t, w.Body.String(), f.maker)
	require.Contains(t, w.Body.String(), c.Reason)
	require.NotContains(t, originalBody, c.Reason, "command receipt remains minimal")
	// Never expose upstream details when audit persistence fails.
	_, err = s.DB.Exec(`CREATE FUNCTION fail_disposal_http_test() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'synthetic private database failure'; END $$; CREATE TRIGGER fail_disposal_http_test BEFORE INSERT ON inventory_return_disposal_access FOR EACH ROW EXECUTE FUNCTION fail_disposal_http_test()`)
	require.NoError(t, err)
	w = call("GET", path+"/disposal", manager, "", "", nil)
	require.Equal(t, 503, w.Code)
	require.NotContains(t, w.Body.String(), "synthetic")
	var completions int
	require.NoError(t, s.DB.QueryRow("SELECT count(*) FROM inventory_return_disposal_completions").Scan(&completions))
	require.Zero(t, completions, "approval alone is not a physical completion")
	_, err = s.DB.Exec(`DROP TRIGGER fail_disposal_http_test ON inventory_return_disposal_access`)
	require.NoError(t, err)
	completionPath := path + "/disposal-proposals/" + p.ProposalID + "/completion"
	time.Sleep(20 * time.Millisecond)
	completion := `{"expected_revision":1,"record_reference":"WAREHOUSE-RECORD-9","reason":"Destruction performed as approved","occurred_at":"` + time.Now().UTC().Format(time.RFC3339Nano) + `"}`
	completionKey := uuid.NewString()
	w = call("POST", completionPath, manager, uuid.NewString(), completion, nil)
	require.Equal(t, 403, w.Code, "only the proposer attests execution")
	w = call("POST", completionPath, sign(f.maker, []string{DisposalView + "#GLOBAL"}), uuid.NewString(), completion, nil)
	require.Equal(t, 403, w.Code)
	for _, invalid := range []string{`{}`, `{"expected_revision":1,"record_reference":" ","reason":"x","occurred_at":"2026-01-01T00:00:00Z"}`, `{"expected_revision":1,"record_reference":"a","reason":"x","occurred_at":"not-a-time"}`, `{"expected_revision":1,"record_reference":"a","reason":"x","occurred_at":"2026-01-01T00:00:00Z","extra":1}`} {
		w = call("POST", completionPath, maker, uuid.NewString(), invalid, nil)
		require.Equal(t, 400, w.Code, invalid)
	}
	w = call("POST", completionPath, maker, completionKey, strings.Replace(completion, `"expected_revision":1`, `"expected_revision":2`, 1), nil)
	require.Equal(t, 409, w.Code)
	w = call("POST", completionPath, maker, completionKey, completion, nil)
	require.Equal(t, 201, w.Code, w.Body.String())
	completionBody := w.Body.String()
	require.Contains(t, completionBody, `"action":"COMPLETE"`)
	for _, private := range []string{"WAREHOUSE-RECORD-9", "Destruction performed", f.maker, f.manager} {
		require.NotContains(t, completionBody, private)
	}
	w = call("POST", completionPath, maker, completionKey, completion, nil)
	require.Equal(t, 200, w.Code)
	require.Equal(t, completionBody, w.Body.String())
	w = call("POST", completionPath, maker, uuid.NewString(), completion, nil)
	require.Equal(t, 409, w.Code)
	require.NoError(t, s.DB.QueryRow("SELECT count(*) FROM inventory_return_disposal_completions").Scan(&completions))
	require.Equal(t, 1, completions)
}
func TestDisposalDefaultOffAndSettings(t *testing.T) {
	for _, flag := range []string{"", "false"} {
		enabled, err := DisposalSettings(flag, "", "")
		require.NoError(t, err)
		require.False(t, enabled)
	}
	for _, args := range [][3]string{{"yes", "", ""}, {"true", "", "127.0.0.1:8014"}, {"true", uuid.NewString(), "8.8.8.8:8014"}, {"true", uuid.NewString(), ""}} {
		_, err := DisposalSettings(args[0], args[1], args[2])
		require.Error(t, err)
	}
	enabled, err := DisposalSettings("true", uuid.NewString(), "127.0.0.1:8014")
	require.NoError(t, err)
	require.True(t, enabled)
	w := httptest.NewRecorder()
	DisposalHandler(nil, GoodsOptions{}).ServeHTTP(w, httptest.NewRequest("GET", GoodsPath+uuid.NewString()+"/disposal", nil))
	require.Equal(t, 404, w.Code)
}

func approvedDisposal(t *testing.T, s Store, f disposalFixtureData) DisposalCommandReceipt {
	t.Helper()
	ctx := context.Background()
	proposal, _, err := s.ProposeDisposal(ctx, f.request, f.warehouse, f.maker, uuid.NewString(), uuid.NewString(), apiProposal(f))
	require.NoError(t, err)
	_, _, err = s.DecideDisposal(ctx, f.request, f.warehouse, f.manager, uuid.NewString(), uuid.NewString(), proposal.ProposalID, DisposalDecisionCommand{1, true, "Independent manager decision"})
	require.NoError(t, err)
	return proposal
}

func TestDisposalCompletionRecordsResultAtomicallyAndReplaysFrozenReceipt(t *testing.T) {
	s := Store{inspectionDB(t)}
	f := disposalFixture(t, s.DB)
	ctx := context.Background()
	proposal := approvedDisposal(t, s, f)
	time.Sleep(20 * time.Millisecond) // occurrence cannot precede the approval
	at := time.Now().UTC().Truncate(time.Millisecond)
	cmd := DisposalCompletionCommand{ExpectedRevision: 1, RecordReference: "WAREHOUSE-RECORD-7", Reason: "Private completion note", OccurredAt: at}
	key := uuid.NewString()

	_, _, err := s.CompleteDisposal(ctx, f.request, f.warehouse, f.manager, uuid.NewString(), uuid.NewString(), proposal.ProposalID, cmd)
	require.ErrorIs(t, err, ErrGoodsForbidden, "only the original proposer records execution")
	stale := cmd
	stale.ExpectedRevision = 2
	_, _, err = s.CompleteDisposal(ctx, f.request, f.warehouse, f.maker, uuid.NewString(), uuid.NewString(), proposal.ProposalID, stale)
	require.ErrorIs(t, err, ErrDisposalState)
	future := cmd
	future.OccurredAt = time.Now().UTC().Add(time.Hour)
	_, _, err = s.CompleteDisposal(ctx, f.request, f.warehouse, f.maker, uuid.NewString(), uuid.NewString(), proposal.ProposalID, future)
	require.ErrorIs(t, err, ErrDisposalState)
	_, _, err = s.CompleteDisposal(ctx, f.request, f.warehouse, f.maker, uuid.NewString(), uuid.NewString(), uuid.NewString(), cmd)
	require.ErrorIs(t, err, ErrNotFound)

	receipt, created, err := s.CompleteDisposal(ctx, f.request, f.warehouse, f.maker, key, uuid.NewString(), proposal.ProposalID, cmd)
	require.NoError(t, err)
	require.True(t, created)
	require.Equal(t, "COMPLETE", receipt.Action)
	require.Equal(t, proposal.ProposalID, receipt.ProposalID)
	replay, created, err := s.CompleteDisposal(ctx, f.request, f.warehouse, f.maker, key, uuid.NewString(), proposal.ProposalID, cmd)
	require.NoError(t, err)
	require.False(t, created)
	require.Equal(t, receipt, replay)
	changed := cmd
	changed.RecordReference = "OTHER-RECORD"
	_, _, err = s.CompleteDisposal(ctx, f.request, f.warehouse, f.maker, key, uuid.NewString(), proposal.ProposalID, changed)
	require.ErrorIs(t, err, ErrConflict)
	_, _, err = s.CompleteDisposal(ctx, f.request, f.warehouse, f.maker, uuid.NewString(), uuid.NewString(), proposal.ProposalID, cmd)
	require.ErrorIs(t, err, ErrDisposalState, "one completion per proposal")

	view, err := s.DisposalRead(ctx, f.request, f.warehouse, f.manager, uuid.NewString())
	require.NoError(t, err)
	require.Equal(t, "COMPLETED", view.Latest.Status)

	var raw []byte
	var results int
	require.NoError(t, s.DB.QueryRow(`SELECT count(*),max(payload::text)::bytea FROM inventory_return_disposal_results`).Scan(&results, &raw))
	require.Equal(t, 1, results)
	t.Logf("DISPOSAL_EVENT=%s", raw)
	var event DisposalEvent
	require.NoError(t, json.Unmarshal(raw, &event))
	require.Equal(t, DisposalEventType, event.Type)
	require.Equal(t, f.inspection, event.Data.InspectionID)
	require.Equal(t, proposal.ProposalID, event.Data.ProposalID)
	require.Equal(t, int32(1), event.Data.Revision)
	require.ElementsMatch(t, []DisposalLine{{f.lines[0].CaseLineID, 1}, {f.lines[1].CaseLineID, 0}}, event.Data.Lines)
	for _, private := range []string{f.maker, f.manager, key, cmd.RecordReference, cmd.Reason, "Independent manager decision", "Private disposal proposal"} {
		require.NotContains(t, string(raw), private)
	}
	for _, table := range []string{"inventory_items", "batches", "stock_receipts", "stock_adjustments", "stock_reservations", "outbox_events"} {
		var n int
		require.NoError(t, s.DB.QueryRow("SELECT count(*) FROM "+table).Scan(&n))
		if table == "outbox_events" {
			require.Zero(t, nonAuditOutbox(t, s.DB), table+" must stay untouched by physical disposal records")
			continue
		}
		require.Zero(t, n, table+" must stay untouched by physical disposal records")
	}
}

func TestDisposalCompletionRollsBackWhenAuditFails(t *testing.T) {
	s := Store{inspectionDB(t)}
	f := disposalFixture(t, s.DB)
	proposal := approvedDisposal(t, s, f)
	time.Sleep(20 * time.Millisecond)
	_, err := s.DB.Exec(`CREATE FUNCTION fail_disposal_audit_test() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'synthetic'; END $$;
    CREATE TRIGGER fail_disposal_audit_test BEFORE INSERT ON inventory_return_disposal_audit FOR EACH ROW EXECUTE FUNCTION fail_disposal_audit_test()`)
	require.NoError(t, err)
	_, _, err = s.CompleteDisposal(context.Background(), f.request, f.warehouse, f.maker, uuid.NewString(), uuid.NewString(), proposal.ProposalID, DisposalCompletionCommand{1, "WAREHOUSE-RECORD-8", "Private note", time.Now().UTC()})
	require.Error(t, err)
	for _, table := range []string{"completions", "results"} {
		var n int
		require.NoError(t, s.DB.QueryRow("SELECT count(*) FROM inventory_return_disposal_"+table).Scan(&n))
		require.Zero(t, n, table)
	}
}

package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omamx/care-service/internal/domain"
	careReturns "github.com/omamx/care-service/internal/returns"
	"github.com/omamx/care-service/internal/transport/httpapi"
	"github.com/stretchr/testify/require"
)

// Faults interrupt acknowledgement/persistence boundaries, not business facts.
// The embedded production repository retains its real intent and SQL behavior.
type customerIntakeFaults struct {
	*ReturnRepository
	beforeCommit  atomic.Bool
	beforeReceipt atomic.Bool
}

func (r *customerIntakeFaults) Create(ctx context.Context, record careReturns.CreateRecord) (careReturns.Case, bool, error) {
	if r.beforeCommit.CompareAndSwap(true, false) {
		return careReturns.Case{}, false, domain.ErrDependencyUnavailable
	}
	return r.ReturnRepository.Create(ctx, record)
}

func (r *customerIntakeFaults) GetOwned(ctx context.Context, actor, id uuid.UUID) (careReturns.Case, error) {
	value, err := r.ReturnRepository.GetOwned(ctx, actor, id)
	if err == nil && r.beforeReceipt.CompareAndSwap(true, false) {
		return careReturns.Case{}, domain.ErrDependencyUnavailable
	}
	return value, err
}

// Called only by the existing opt-in Order-launched consumer contract. Order's
// context/admission HTTP handlers and PostgreSQL store run in the other process.
// It does not claim Identity, browser, broker, scanner or provider acceptance.
func exerciseCustomerIntakeHTTP(t *testing.T, ctx context.Context, pool *pgxpool.Pool, repository *ReturnRepository, provider *careReturns.HTTPOrderClient, origin string, input careReturns.CreateInput) (careReturns.Case, func() careReturns.CustomerIntakeReceipt) {
	t.Helper()
	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	var loseAdmissionAck atomic.Bool
	var admissions atomic.Int32
	keyDigest := sha256.Sum256([]byte(input.IdempotencyKey))
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		admissions.Add(1)
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/internal/orders/"+input.OrderID+"/care-return-admissions" ||
			r.Header.Get("X-Internal-Token") != strings.Repeat("w", 32) || r.Header.Get("X-User-ID") != "" ||
			r.Header.Get("Idempotency-Key") != hex.EncodeToString(keyDigest[:]) {
			t.Error("admission request changed its trusted route, identity or original key digest")
			w.WriteHeader(502)
			return
		}
		request, err := http.NewRequestWithContext(r.Context(), r.Method, origin+r.URL.RequestURI(), r.Body)
		if err != nil {
			w.WriteHeader(502)
			return
		}
		for _, name := range []string{"Content-Type", "Accept", "Idempotency-Key", "X-Internal-Token"} {
			request.Header.Set(name, r.Header.Get(name))
		}
		response, err := client.Do(request)
		if err != nil {
			w.WriteHeader(502)
			return
		}
		defer response.Body.Close()
		w.Header().Set("Content-Type", response.Header.Get("Content-Type"))
		w.WriteHeader(response.StatusCode)
		if response.StatusCode == 200 && loseAdmissionAck.CompareAndSwap(true, false) {
			_, _ = w.Write([]byte(`{"data":`)) // Order already committed, acknowledgement lost.
			return
		}
		_, _ = io.Copy(w, io.LimitReader(response.Body, 8192))
	}))
	t.Cleanup(proxy.Close)
	admission, err := careReturns.NewHTTPOrderAdmissionClient(proxy.URL, strings.Repeat("w", 32), client)
	require.NoError(t, err)
	faults := &customerIntakeFaults{ReturnRepository: repository}
	service := careReturns.NewService(faults, provider, nil).WithAdmission(admission)
	const gateway = "synthetic-customer-intake-gateway"
	start := func(value *careReturns.Service, enabled bool) *httptest.Server {
		server := httptest.NewServer(httpapi.NewRouter(httpapi.RouterConfig{
			InternalToken: gateway, CustomerReturnCreateEnabled: enabled,
			CustomerIntakeHistoryEnabled: true, CustomerIntakeHistoryReader: repository,
			ReturnHandler: httpapi.NewReturnHandler(value), RateLimitBurst: 100,
		}))
		t.Cleanup(server.Close)
		return server
	}
	server := start(service, true)
	body, err := json.Marshal(map[string]any{"order_id": input.OrderID, "requested_resolution": input.Resolution, "reason_code": input.ReasonCode, "customer_note": input.CustomerNote, "lines": input.Lines, "evidence_file_ids": []string{}})
	require.NoError(t, err)
	post := func(server *httptest.Server, actor uuid.UUID, token, key string, command []byte) (int, []byte) {
		t.Helper()
		request, err := http.NewRequestWithContext(ctx, "POST", server.URL+"/api/v1/returns/intakes", bytes.NewReader(command))
		require.NoError(t, err)
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Idempotency-Key", key)
		request.Header.Set("X-Internal-Token", token)
		request.Header.Set("X-User-ID", actor.String())
		response, err := client.Do(request)
		require.NoError(t, err)
		defer response.Body.Close()
		raw, err := io.ReadAll(io.LimitReader(response.Body, 8193))
		require.NoError(t, err)
		require.LessOrEqual(t, len(raw), 8192)
		require.Equal(t, "no-store", response.Header.Get("Cache-Control"))
		require.Contains(t, response.Header.Get("Content-Type"), "application/json")
		if response.StatusCode >= 400 {
			require.NotContains(t, string(raw), input.CustomerNote)
			require.NotContains(t, string(raw), gateway)
			require.NotContains(t, string(raw), input.IdempotencyKey)
		}
		return response.StatusCode, raw
	}
	history := func(actor uuid.UUID, state string) uuid.UUID {
		t.Helper()
		request, err := http.NewRequestWithContext(ctx, "GET", server.URL+"/api/v1/returns/orders/"+input.OrderID+"/intakes", nil)
		require.NoError(t, err)
		request.Header.Set("X-Internal-Token", gateway)
		request.Header.Set("X-User-ID", actor.String())
		response, err := client.Do(request)
		require.NoError(t, err)
		defer response.Body.Close()
		require.Equal(t, 200, response.StatusCode)
		require.Equal(t, "no-store", response.Header.Get("Cache-Control"))
		var out struct {
			Data domain.CustomerIntakeHistory `json:"data"`
		}
		require.NoError(t, json.NewDecoder(io.LimitReader(response.Body, 8192)).Decode(&out))
		require.Equal(t, "NOT_QUERIED", out.Data.OrderAdmissionState)
		if state == "" {
			require.Empty(t, out.Data.Items)
			return uuid.Nil
		}
		require.Len(t, out.Data.Items, 1)
		require.Equal(t, state, out.Data.Items[0].LocalState)
		if state == "PENDING_LOCAL" {
			require.Nil(t, out.Data.Items[0].CaseID)
		} else {
			require.NotNil(t, out.Data.Items[0].CaseID)
			require.Equal(t, out.Data.Items[0].IntakeID, *out.Data.Items[0].CaseID)
		}
		return out.Data.Items[0].IntakeID
	}
	counts := func(intents, cases int) {
		t.Helper()
		assertRowCount(t, ctx, pool, "return_create_intents", intents)
		assertRowCount(t, ctx, pool, "return_cases", cases)
		assertRowCount(t, ctx, pool, "return_hold_revisions", cases)
		assertRowCount(t, ctx, pool, "outbox_events", cases)
		var audits int
		require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE action='RETURN_CASE_CREATED'`).Scan(&audits))
		require.Equal(t, cases, audits)
	}
	decode := func(raw []byte) careReturns.CustomerIntakeReceipt {
		t.Helper()
		var out struct {
			Data careReturns.CustomerIntakeReceipt `json:"data"`
		}
		require.NoError(t, json.Unmarshal(raw, &out))
		var closed map[string]map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(raw, &closed))
		require.Len(t, closed, 1)
		require.Len(t, closed["data"], 4)
		require.Equal(t, "care-return-intake-receipt.v1", out.Data.ContractVersion)
		require.Equal(t, input.OrderID, out.Data.OrderID)
		require.False(t, out.Data.CreatedAt.IsZero())
		require.NotEqual(t, uuid.Nil, out.Data.CaseID)
		return out.Data
	}

	code, _ := post(start(service, false), input.ActorID, gateway, input.IdempotencyKey, body)
	require.Equal(t, 404, code)
	code, _ = post(server, input.ActorID, "untrusted", input.IdempotencyKey, body)
	require.Equal(t, 401, code)
	code, _ = post(server, uuid.New(), gateway, input.IdempotencyKey, body)
	require.Equal(t, 404, code)
	history(input.ActorID, "")
	counts(0, 0)
	require.Zero(t, admissions.Load())

	// Lost remote receipt leaves a durable local intent, no case, and no safe
	// replacement key. The same command/key will reuse that exact admission.
	loseAdmissionAck.Store(true)
	code, _ = post(server, input.ActorID, gateway, input.IdempotencyKey, body)
	require.Equal(t, 503, code)
	counts(1, 0)
	intakeID := history(input.ActorID, "PENDING_LOCAL")
	history(uuid.New(), "")
	require.EqualValues(t, 1, admissions.Load())
	changed := bytes.Replace(body, []byte(`"reason_code":"DAMAGED"`), []byte(`"reason_code":"OTHER"`), 1)
	require.NotEqual(t, body, changed)
	code, _ = post(server, input.ActorID, gateway, input.IdempotencyKey, changed)
	require.Equal(t, 409, code)
	code, _ = post(server, input.ActorID, gateway, "unsafe-replacement-intake-key", body)
	require.Equal(t, 409, code)
	counts(1, 0)
	require.EqualValues(t, 1, admissions.Load())

	faults.beforeCommit.Store(true)
	code, _ = post(server, input.ActorID, gateway, input.IdempotencyKey, body)
	require.Equal(t, 503, code)
	counts(1, 0)
	require.Equal(t, intakeID, history(input.ActorID, "PENDING_LOCAL"))
	faults.beforeReceipt.Store(true)
	code, _ = post(server, input.ActorID, gateway, input.IdempotencyKey, body)
	require.Equal(t, 503, code) // Case committed; only local receipt loading failed.
	counts(1, 1)
	require.Equal(t, intakeID, history(input.ActorID, "CASE_COMMITTED"))
	require.EqualValues(t, 3, admissions.Load())

	// A fresh service/repository uses retained intent state after restart, not
	// any original object in this test process, and makes no new admission call.
	restarted := careReturns.NewService(NewReturnRepository(pool), provider, nil).WithAdmission(admission)
	retryServer := start(restarted, true)
	code, raw := post(retryServer, input.ActorID, gateway, input.IdempotencyKey, body)
	require.Equal(t, 200, code)
	receipt := decode(raw)
	require.Equal(t, intakeID, receipt.CaseID)
	created, err := repository.GetOwned(ctx, input.ActorID, intakeID)
	require.NoError(t, err)
	require.Equal(t, created.CreatedAt.UTC(), receipt.CreatedAt)

	// Real parallel HTTP replays must agree on the minimal persisted receipt.
	type reply struct {
		status int
		body   []byte
		err    error
	}
	results := make(chan reply, 2)
	for i := 0; i < 2; i++ {
		go func() {
			request, err := http.NewRequestWithContext(ctx, "POST", retryServer.URL+"/api/v1/returns/intakes", bytes.NewReader(body))
			if err != nil {
				results <- reply{err: err}
				return
			}
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Idempotency-Key", input.IdempotencyKey)
			request.Header.Set("X-Internal-Token", gateway)
			request.Header.Set("X-User-ID", input.ActorID.String())
			response, err := client.Do(request)
			if err != nil {
				results <- reply{err: err}
				return
			}
			defer response.Body.Close()
			raw, err := io.ReadAll(io.LimitReader(response.Body, 8193))
			results <- reply{response.StatusCode, raw, err}
		}()
	}
	for i := 0; i < 2; i++ {
		result := <-results
		require.NoError(t, result.err)
		require.Equal(t, 200, result.status)
		require.Equal(t, receipt, decode(result.body))
	}
	// Model ordinary TTL pruning only in the disposable Care schema. Retained
	// intent evidence must still reject changed commands and replay the original.
	pruned, err := pool.Exec(ctx, `DELETE FROM idempotency_records WHERE actor_id=$1 AND operation='return.create' AND idempotency_key=$2`, input.ActorID, input.IdempotencyKey)
	require.NoError(t, err)
	require.EqualValues(t, 1, pruned.RowsAffected())
	code, raw = post(retryServer, input.ActorID, gateway, input.IdempotencyKey, body)
	require.Equal(t, 200, code)
	require.Equal(t, receipt, decode(raw))
	code, _ = post(retryServer, input.ActorID, gateway, input.IdempotencyKey, changed)
	require.Equal(t, 409, code)
	counts(1, 1)
	require.EqualValues(t, 3, admissions.Load())
	t.Log("native intake HTTP: lost remote acknowledgement, pre-commit/receipt faults, retained history, restarted/parallel replay and TTL pruning verified")
	return created, func() careReturns.CustomerIntakeReceipt {
		t.Helper()
		code, raw := post(retryServer, input.ActorID, gateway, input.IdempotencyKey, body)
		require.Equal(t, 200, code)
		terminal := decode(raw)
		require.Equal(t, receipt, terminal)
		require.EqualValues(t, 3, admissions.Load())
		return terminal
	}
}

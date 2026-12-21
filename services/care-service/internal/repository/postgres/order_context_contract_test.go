package postgres

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	careReturns "github.com/omamx/care-service/internal/returns"
	"github.com/omamx/care-service/internal/tickets"
	"github.com/omamx/care-service/internal/transport/httpapi"
	"github.com/stretchr/testify/require"
)

func TestOrderProviderLivePersistenceContract(t *testing.T) {
	origin := os.Getenv("CARE_ORDER_CONTRACT_TEST_ORIGIN")
	if origin == "" {
		t.Skip("run via Order's opt-in live consumer contract test")
	}
	target, err := url.Parse(origin)
	require.NoError(t, err)
	require.Equal(t, "http", target.Scheme)
	require.Equal(t, "127.0.0.1", target.Hostname())
	ctx, pool := returnTestPool(t)
	provider, err := careReturns.NewHTTPOrderClient(origin, strings.Repeat("c", 32), nil)
	require.NoError(t, err)
	id := os.Getenv("CARE_ORDER_CONTRACT_TEST_ORDER")
	owner, err := uuid.Parse(os.Getenv("CARE_ORDER_CONTRACT_TEST_OWNER"))
	require.NoError(t, err)
	order, err := provider.GetReturnContext(ctx, id)
	require.NoError(t, err)
	require.NotEmpty(t, order.Lines)
	repository := NewReturnRepository(pool)
	service := careReturns.NewService(repository, provider, nil)
	admission, err := careReturns.NewHTTPOrderAdmissionClient(origin, strings.Repeat("w", 32), nil)
	require.NoError(t, err)
	service.WithAdmission(admission)
	// Preparation through the actual Order provider must not perform admission.
	optionsRouter := httpapi.NewRouter(httpapi.RouterConfig{InternalToken: "options-contract-gateway", ReturnIntakeOptionsEnabled: true, ReturnHandler: httpapi.NewReturnHandler(service)})
	request := httptest.NewRequest("GET", "/api/v1/returns/orders/"+id+"/intake-options", nil)
	request.Header.Set("X-Internal-Token", "options-contract-gateway")
	request.Header.Set("X-User-ID", owner.String())
	response := httptest.NewRecorder()
	optionsRouter.ServeHTTP(response, request)
	require.Equal(t, 200, response.Code, response.Body.String())
	require.Equal(t, "no-store", response.Header().Get("Cache-Control"))
	for _, table := range []string{"return_create_intents", "return_intake_fences", "return_cases", "outbox_events", "idempotency_records"} {
		assertRowCount(t, ctx, pool, table, 0)
	}
	input := careReturns.CreateInput{ActorID: owner, OrderID: id, Resolution: "RETURN_AND_REFUND", ReasonCode: "DAMAGED",
		CustomerNote:    "Synthetic private customer intake note",
		EvidenceFileIDs: []uuid.UUID{},
		Lines:           []careReturns.RequestedLine{{OrderLineID: order.Lines[0].OrderLineID, Quantity: order.Lines[0].PurchasedQuantity}}, IdempotencyKey: "live-context-persistence-01"}
	foreign := input
	foreign.ActorID = uuid.New()
	foreign.IdempotencyKey = "live-context-foreign-owner"
	_, _, err = service.Create(ctx, foreign)
	require.ErrorIs(t, err, domain.ErrNotFound)
	created, replayReceipt := exerciseCustomerIntakeHTTP(t, ctx, pool, repository, provider, origin, input)
	require.Equal(t, order.Lines[0].RefundableUnitCeilingMinor*int64(order.Lines[0].PurchasedQuantity), created.Lines[0].RefundableCeiling)
	actual, err := repository.GetOwned(ctx, owner, created.ID)
	require.NoError(t, err)
	require.Equal(t, created.ID, actual.ID)
	replay, applied, err := service.Create(ctx, input)
	require.NoError(t, err)
	require.False(t, applied)
	require.Equal(t, created.ID, replay.ID)
	input.IdempotencyKey = "live-context-persistence-02"
	_, _, err = service.Create(ctx, input)
	require.ErrorIs(t, err, domain.ErrConflict)
	assertRowCount(t, ctx, pool, "return_cases", 1)
	proofServer := httptest.NewServer(httpapi.NewRouter(httpapi.RouterConfig{ReturnHoldEnabled: true, ReturnHoldToken: strings.Repeat("h", 32), ReturnHoldReader: repository}))
	defer proofServer.Close()
	deliver := func(revision int) {
		t.Helper()
		var eventID, kind, subject string
		var occurred time.Time
		var payload json.RawMessage
		require.NoError(t, pool.QueryRow(ctx, `SELECT id::text,event_type,aggregate_type||':'||aggregate_id::text,created_at,payload FROM outbox_events
			WHERE aggregate_id=$1 AND (payload->>'revision')::int=$2`, created.ID, revision).Scan(&eventID, &kind, &subject, &occurred, &payload))
		envelope, err := json.Marshal(map[string]any{"specversion": "1.0", "id": eventID, "type": kind, "source": "https://omama.vn/services/care-service", "subject": subject, "time": occurred, "datacontenttype": "application/json", "data": payload})
		require.NoError(t, err)
		request, err := http.NewRequestWithContext(ctx, "POST", origin+"/contract-tests/care-holds", bytes.NewReader(envelope))
		require.NoError(t, err)
		request.Header.Set("X-Care-Contract-Origin", proofServer.URL)
		response, err := (&http.Client{Timeout: 5 * time.Second}).Do(request)
		require.NoError(t, err)
		response.Body.Close()
		require.Equal(t, 204, response.StatusCode)
	}
	deliver(1)
	deliver(1)
	_, err = provider.GetReturnContext(ctx, id)
	require.ErrorIs(t, err, domain.ErrConflict)
	// Both decisions use a staff review and the persisted customer intake.
	actor := uuid.New()
	_, _, err = service.Action(ctx, careReturns.ActionInput{ActorID: actor, CaseID: created.ID, ExpectedVersion: 1, Action: "START_REVIEW", Note: "Review", IdempotencyKey: uuid.NewString()})
	require.NoError(t, err)
	if os.Getenv("CARE_ORDER_CONTRACT_APPROVAL") == "true" {
		line := created.Lines[0]
		action := careReturns.ActionInput{
			ActorID: actor, CaseID: created.ID, ExpectedVersion: 2, Action: "DECIDE",
			Note: "Damaged goods, no physical pickup", ReasonCode: "DAMAGED", IdempotencyKey: uuid.NewString(),
			Lines: []careReturns.DecisionLineInput{{ReturnCaseLineID: line.ID, ApprovedQuantity: line.RequestedQuantity, ApprovedAmountMinor: line.RefundableCeiling}},
		}
		approved, applied, err := service.Action(ctx, action)
		require.NoError(t, err)
		require.True(t, applied)
		require.Equal(t, domain.ReturnCaseApproved, approved.Status)
		deliver(2)
		deliver(3)
		persisted, err := repository.GetOwned(ctx, owner, created.ID)
		require.NoError(t, err)
		require.NotNil(t, persisted.Decision)
		require.False(t, persisted.Decision.ReturnRequired)
		require.Equal(t, persisted.ID, replayReceipt().CaseID)
		assertRowCount(t, ctx, pool, "return_cases", 1)
		assertRowCount(t, ctx, pool, "return_pickup_jobs", 0)
		// Test-only handoff of the operator's decision. Care never initiates a payout.
		body, err := json.Marshal(map[string]any{"order": persisted.OrderID, "case": persisted.ID, "amount": persisted.Decision.ApprovedTotalMinor, "currency": persisted.Decision.Currency})
		require.NoError(t, err)
		res, err := (&http.Client{Timeout: 5 * time.Second}).Post(origin+"/contract-tests/approved-return", "application/json", bytes.NewReader(body))
		require.NoError(t, err)
		res.Body.Close()
		require.Equal(t, 204, res.StatusCode)
		return
	}
	_, _, err = service.Action(ctx, careReturns.ActionInput{ActorID: actor, CaseID: created.ID, ExpectedVersion: 2, Action: "DECIDE", Note: "Rejected after review", ReasonCode: "NOT_ELIGIBLE", Lines: []careReturns.DecisionLineInput{{ReturnCaseLineID: created.Lines[0].ID}}, IdempotencyKey: uuid.NewString()})
	require.NoError(t, err)
	deliver(2)
	deliver(3)
	_, err = provider.GetReturnContext(ctx, id)
	require.ErrorIs(t, err, domain.ErrConflict)
	_, _, err = service.Action(ctx, careReturns.ActionInput{ActorID: actor, CaseID: created.ID, ExpectedVersion: 3, Action: "CLOSE_REJECTED", Note: "Rejection confirmed", IdempotencyKey: uuid.NewString()})
	require.NoError(t, err)
	deliver(4)
	deliver(3)
	deliver(1)
	_, err = provider.GetReturnContext(ctx, id)
	require.NoError(t, err)
	// Terminal exact replay returns the original local receipt without reopening
	// the case or reserving another admission after Order's hold has been released.
	receipt := replayReceipt()
	require.Equal(t, created.ID, receipt.CaseID)
	closed, err := repository.GetOwned(ctx, owner, created.ID)
	require.NoError(t, err)
	require.Equal(t, domain.ReturnCaseClosed, closed.Status)
	assertRowCount(t, ctx, pool, "return_cases", 1)
	_, err = provider.GetReturnContext(ctx, id)
	require.NoError(t, err)
}

func TestOrderProviderLiveTicketContract(t *testing.T) {
	origin := os.Getenv("CARE_ORDER_CONTRACT_TEST_ORIGIN")
	if origin == "" {
		t.Skip("run via Order's opt-in live consumer contract test")
	}
	target, err := url.Parse(origin)
	require.NoError(t, err)
	require.Equal(t, "http", target.Scheme)
	require.Equal(t, "127.0.0.1", target.Hostname())
	ctx, pool := returnTestPool(t)
	owner := uuid.MustParse(os.Getenv("CARE_ORDER_CONTRACT_TEST_OWNER"))
	other := uuid.New()
	orderID := uuid.MustParse(os.Getenv("CARE_ORDER_CONTRACT_TEST_ORDER")).String()
	gateway := uuid.NewString()
	routerFor := func(token string) http.Handler {
		verifier, err := tickets.NewHTTPOrderOwnership(origin, token)
		require.NoError(t, err)
		service := tickets.NewService(NewTicketRepository(pool, "care.events.v1"), verifier)
		return httpapi.NewRouter(httpapi.RouterConfig{InternalToken: gateway, TicketHandler: httpapi.NewTicketHandler(service)})
	}
	router := routerFor(os.Getenv("ORDER_CARE_CALLER_TOKEN"))
	call := func(handler http.Handler, actor uuid.UUID, path, key string, want int) uuid.UUID {
		t.Helper()
		method := http.MethodGet
		var body bytes.Buffer
		if key != "" {
			method = http.MethodPost
			require.NoError(t, json.NewEncoder(&body).Encode(map[string]string{
				"order_id": orderID, "category": "RETURN_REFUND",
				"subject": "Return request for delivered order", "message": "Please review the damaged item.",
			}))
		}
		req := httptest.NewRequest(method, "/api/v1/tickets"+path, &body)
		req.Header.Set("X-Internal-Token", gateway)
		req.Header.Set("X-User-ID", actor.String())
		req.Header.Set("Content-Type", "application/json")
		if key != "" {
			req.Header.Set("Idempotency-Key", key)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		require.Equal(t, want, response.Code, response.Body.String())
		if want >= 400 {
			require.NotContains(t, response.Body.String(), orderID)
			return uuid.Nil
		}
		var result struct {
			Data struct {
				ID       uuid.UUID
				OrderID  string `json:"order_id"`
				Messages []json.RawMessage
			}
		}
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &result))
		require.NotEqual(t, uuid.Nil, result.Data.ID)
		require.Equal(t, orderID, result.Data.OrderID)
		require.Len(t, result.Data.Messages, 1)
		return result.Data.ID
	}
	key := uuid.NewString()
	call(router, other, "", key, http.StatusNotFound)
	call(routerFor(uuid.NewString()), owner, "", key, http.StatusServiceUnavailable)
	assertRowCount(t, ctx, pool, "support_tickets", 0)
	assertRowCount(t, ctx, pool, "outbox_events", 0)
	id := call(router, owner, "", key, http.StatusCreated)
	require.Equal(t, id, call(router, owner, "", key, http.StatusOK))
	require.Equal(t, id, call(router, owner, "/"+id.String(), "", http.StatusOK))
	call(router, other, "/"+id.String(), "", http.StatusNotFound)
	assertRowCount(t, ctx, pool, "support_tickets", 1)
	assertRowCount(t, ctx, pool, "ticket_messages", 1)
	assertRowCount(t, ctx, pool, "outbox_events", 1)
}

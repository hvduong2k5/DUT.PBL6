package refunds

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

const testToken = "0123456789abcdef0123456789abcdef"

func sample() Request {
	return Request{RequestID: uuid.NewString(), CaseID: uuid.NewString(), DecisionID: uuid.NewString(), OrderID: uuid.NewString(), AmountMinor: 45000, Currency: "VND"}
}

func reply(t *testing.T, status int, in Request, state, refund string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		data := map[string]any{"request_id": in.RequestID, "order_id": in.OrderID, "amount_minor": in.AmountMinor, "currency": "VND", "state": state, "refund_id": nil, "approval_id": nil}
		if refund != "" {
			data["refund_id"] = refund
		}
		require.NoError(t, json.NewEncoder(w).Encode(map[string]any{"data": data}))
	}
}

func TestRequestSendsIdempotentCredentialedCommand(t *testing.T) {
	in := sample()
	var got map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/api/v1/internal/care/refund-requests", r.URL.Path)
		require.Equal(t, testToken, r.Header.Get("X-Internal-Token"))
		require.Equal(t, in.RequestID, r.Header.Get("Idempotency-Key"))
		require.Equal(t, "application/json", r.Header.Get("Content-Type"))
		require.NoError(t, json.NewDecoder(r.Body).Decode(&got))
		reply(t, 201, in, "REQUESTED", "")(w, r)
	}))
	defer server.Close()
	client, err := NewClient(server.URL, testToken, server.Client())
	require.NoError(t, err)
	out, err := client.Request(context.Background(), in)
	require.NoError(t, err)
	require.Equal(t, "REQUESTED", out.State)
	require.Equal(t, in.OrderID, got["order_id"])
	require.EqualValues(t, 45000, got["amount_minor"])
	require.Equal(t, "VND", got["currency"])
}

func TestStatusMapsOrderStatesAndRefundID(t *testing.T) {
	in := sample()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/api/v1/internal/care/refund-requests/"+in.RequestID, r.URL.Path)
		reply(t, 200, in, "FULFILLED", "refund-1")(w, r)
	}))
	defer server.Close()
	client, err := NewClient(server.URL, testToken, server.Client())
	require.NoError(t, err)
	out, err := client.Status(context.Background(), in)
	require.NoError(t, err)
	require.Equal(t, "FULFILLED", out.State)
	require.Equal(t, "refund-1", out.RefundID)
}

func TestClientClassifiesFailures(t *testing.T) {
	in := sample()
	for name, tc := range map[string]struct {
		handler   http.HandlerFunc
		permanent bool
	}{
		"conflict":        {func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(409) }, true},
		"bad request":     {func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(400) }, true},
		"disabled route":  {func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(404) }, false},
		"unauthorized":    {func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(401) }, false},
		"server error":    {func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }, false},
		"wrong request":   {reply(t, 200, Request{RequestID: uuid.NewString(), OrderID: in.OrderID, AmountMinor: 45000}, "REQUESTED", ""), false},
		"wrong amount":    {reply(t, 200, Request{RequestID: in.RequestID, OrderID: in.OrderID, AmountMinor: 1}, "REQUESTED", ""), false},
		"unknown state":   {reply(t, 200, in, "DONE", ""), false},
		"not json":        {func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("x")) }, false},
		"oversized reply": {func(w http.ResponseWriter, r *http.Request) { w.Header().Set("Content-Type", "application/json"); _, _ = w.Write([]byte(strings.Repeat(" ", 9000))) }, false},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(tc.handler)
			defer server.Close()
			client, err := NewClient(server.URL, testToken, server.Client())
			require.NoError(t, err)
			_, err = client.Request(context.Background(), in)
			require.Error(t, err)
			require.Equal(t, tc.permanent, IsPermanent(err), err)
		})
	}
}

func TestNewClientRejectsWeakTokenAndBadOrigin(t *testing.T) {
	_, err := NewClient("https://order.internal", "short", nil)
	require.Error(t, err)
	_, err = NewClient("order.internal/path", testToken, nil)
	require.Error(t, err)
}

func TestRequestRejectsInvalidInputBeforeNetwork(t *testing.T) {
	client, err := NewClient("https://order.internal", testToken, &http.Client{Transport: failingTransport{t}})
	require.NoError(t, err)
	bad := sample()
	bad.AmountMinor = 0
	_, err = client.Request(context.Background(), bad)
	require.True(t, IsPermanent(err))
}

type failingTransport struct{ t *testing.T }

func (f failingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	f.t.Fatal("network must not be called")
	return nil, nil
}

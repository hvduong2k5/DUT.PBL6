package inspection

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func fixtureScope() Request {
	return Request{"inventory-return-inspection-request.v1", uuid.NewString(), uuid.NewString(), 2, uuid.NewString(), uuid.NewString(), []Line{{uuid.NewString(), "line-1", "retail", 1}}}
}
func TestInspectionAdapterBindingAndCredentialBoundary(t *testing.T) {
	scope := fixtureScope()
	raw, _ := scope.Canonical()
	token := strings.Repeat("i", 32)
	var mode atomic.Value
	mode.Store("valid")
	var calls, redirects atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { redirects.Add(1); w.WriteHeader(200) }))
	defer target.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Authorization") != "Bearer "+token || r.Header.Get("Cookie") != "" || (r.Method == "POST" && r.Header.Get("Idempotency-Key") != "original-inspection-key") {
			t.Error("provider credential or original key boundary violated")
			w.WriteHeader(500)
			return
		}
		m := mode.Load().(string)
		if m == "redirect" {
			http.Redirect(w, r, target.URL, 307)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		out := Receipt{"inventory-return-inspection-receipt.v1", uuid.NewString(), scope.CaseID, scope.DecisionID, scope.DecisionVersion, scope.OrderID, scope.ShipmentID, Digest(raw), "REQUESTED", 1, time.Now().UTC()}
		if m == "wrong-scope" {
			out.ScopeHash = strings.Repeat("0", 64)
		}
		if m == "physical" {
			out.Status = "INSPECTED"
		}
		if m == "wrong-case" {
			out.CaseID = uuid.NewString()
		}
		if m == "duplicate" {
			_, _ = w.Write([]byte(`{"data":{},"data":{}}`))
			return
		}
		if m == "private" {
			_ = json.NewEncoder(w).Encode(map[string]any{"data": out, "private_address": "secret"})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": out})
	}))
	defer server.Close()
	jar, _ := cookiejar.New(nil)
	u, _ := url.Parse(server.URL)
	jar.SetCookies(u, []*http.Cookie{{Name: "private", Value: "secret"}})
	injected := &http.Client{Jar: jar, Timeout: 20 * time.Second}
	client, e := NewClient(server.URL, token, false, injected)
	require.NoError(t, e)
	_, _, e = client.Invoke(context.Background(), scope, "original-inspection-key", true)
	require.NoError(t, e)
	require.Equal(t, 20*time.Second, injected.Timeout)
	require.NotNil(t, injected.Jar)
	for _, m := range []string{"wrong-scope", "physical", "wrong-case", "duplicate", "private", "redirect"} {
		mode.Store(m)
		_, _, e := client.Invoke(context.Background(), scope, "", false)
		require.ErrorIs(t, e, domain.ErrDependencyUnavailable)
		require.NotContains(t, e.Error(), token)
		require.NotContains(t, e.Error(), "secret")
	}
	require.EqualValues(t, 7, calls.Load())
	require.Zero(t, redirects.Load())
	for _, origin := range []string{"http://private.internal/path", "http://u:p@private.internal", "https://private.internal?x=1", "http://private.internal"} {
		_, e := NewClient(origin, token, false, nil)
		require.Error(t, e)
	}
	_, e = NewClient("http://inventory.internal", token, true, nil)
	require.NoError(t, e)
}

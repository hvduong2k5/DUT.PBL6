package returns

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/omamx/care-service/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestOrderReturnClientRejectsEveryRedirectWithoutLeakingCredentials(t *testing.T) {
	for _, status := range []int{301, 302, 303, 307, 308} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			var calls atomic.Int32
			target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); w.WriteHeader(200) }))
			defer target.Close()
			origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				require.Equal(t, "internal-secret-not-for-redirect", r.Header.Get("X-Internal-Token"))
				require.Empty(t, r.Header.Get("Cookie"))
				http.Redirect(w, r, target.URL+"/trap?private=never-log", status)
			}))
			defer origin.Close()
			jar, err := cookiejar.New(nil)
			require.NoError(t, err)
			u, err := url.Parse(origin.URL)
			require.NoError(t, err)
			jar.SetCookies(u, []*http.Cookie{{Name: "browser-private", Value: "must-not-forward"}})
			injected := origin.Client()
			injected.Jar = jar
			redirectCalls := 0
			injected.CheckRedirect = func(*http.Request, []*http.Request) error { redirectCalls++; return nil }
			client, err := NewHTTPOrderClient(origin.URL, "internal-secret-not-for-redirect", injected)
			require.NoError(t, err)
			_, err = client.GetReturnContext(context.Background(), "order-1")
			require.ErrorIs(t, err, domain.ErrDependencyUnavailable)
			require.NotContains(t, err.Error(), "never-log")
			require.NotContains(t, err.Error(), "internal-secret")
			require.Zero(t, calls.Load())
			require.Zero(t, redirectCalls)
			require.Equal(t, jar, injected.Jar)
			require.Zero(t, injected.Timeout)
			require.NotNil(t, injected.CheckRedirect)
			require.Equal(t, 3*time.Second, client.client.Timeout)
			require.Nil(t, client.client.Jar)
		})
	}
}

type orderRoundTrip func(*http.Request) (*http.Response, error)

func (f orderRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestOrderReturnClientBoundsInjectedTimeoutWithoutChangingCaller(t *testing.T) {
	for _, budget := range []time.Duration{0, -time.Second, time.Minute, 20 * time.Millisecond} {
		injected := &http.Client{Timeout: budget}
		client, err := NewHTTPOrderClient("https://order.test", "secret", injected)
		require.NoError(t, err)
		expected := 3 * time.Second
		if budget > 0 && budget < expected {
			expected = budget
		}
		require.Equal(t, expected, client.client.Timeout)
		require.Equal(t, budget, injected.Timeout)
	}
	transport := orderRoundTrip(func(r *http.Request) (*http.Response, error) { <-r.Context().Done(); return nil, r.Context().Err() })
	injected := &http.Client{Timeout: 20 * time.Millisecond, Transport: transport}
	client, err := NewHTTPOrderClient("https://order.test", "secret", injected)
	require.NoError(t, err)
	started := time.Now()
	_, err = client.GetReturnContext(context.Background(), "order-1")
	require.ErrorIs(t, err, domain.ErrDependencyUnavailable)
	require.Less(t, time.Since(started), time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = client.GetReturnContext(ctx, "order-1")
	require.ErrorIs(t, err, domain.ErrDependencyUnavailable)
}

func TestOrderReturnClientRejectsInvalidOriginsAndPathSegments(t *testing.T) {
	_, missingToken := NewHTTPOrderClient("https://order.test", " ", nil)
	require.Error(t, missingToken)
	for _, origin := range []string{"", "file:///tmp/order", "https://user:secret@order.test", "https://order.test/api/v1", "https://order.test/?", "https://order.test/?secret=1", "https://order.test/#secret"} {
		_, err := NewHTTPOrderClient(origin, "secret", nil)
		require.Error(t, err)
	}
	client, err := NewHTTPOrderClient("https://order.test/", "secret", &http.Client{Transport: orderRoundTrip(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid identifier must not reach transport")
		return nil, errors.New("unreachable")
	})})
	require.NoError(t, err)
	for _, id := range []string{"", ".", "..", "../admin", "order/../../admin", "order\\other", "order\nsecret", strings.Repeat("a", 101)} {
		_, err := client.GetReturnContext(context.Background(), id)
		require.ErrorIs(t, err, domain.ErrInvalidArgument)
	}
}

func TestOrderReturnClientTimeoutCoversResponseBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer server.Close()
	injected := server.Client()
	injected.Timeout = 30 * time.Millisecond
	client, err := NewHTTPOrderClient(server.URL, "secret", injected)
	require.NoError(t, err)
	started := time.Now()
	_, err = client.GetReturnContext(context.Background(), "order-1")
	require.ErrorIs(t, err, domain.ErrDependencyUnavailable)
	require.Less(t, time.Since(started), time.Second)
}

func TestOrderReturnClientFailsClosedOnInvalidResponsesAndRedactsBodies(t *testing.T) {
	for _, sample := range []struct {
		status     int
		mime, body string
		notFound   bool
	}{
		{404, "text/html", "private-provider-detail", true},
		{403, "application/json", `{"secret":"private-provider-detail"}`, false},
		{503, "application/json", `{"secret":"private-provider-detail"}`, false},
		{200, "text/html", `{"data":{"order_id":"order-1"}}`, false},
		{200, "application/json", `{bad private-provider-detail}`, false},
		{200, "application/json", `{"data":{"order_id":"wrong-order"}}`, false},
		{200, "application/json", `{"data":{"order_id":"order-1"}} {}`, false},
		{200, "application/json", strings.Repeat(" ", (1<<20)+1), false},
	} {
		client, err := NewHTTPOrderClient("https://order.test", "secret", &http.Client{Transport: orderRoundTrip(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: sample.status, Header: http.Header{"Content-Type": {sample.mime}}, Body: io.NopCloser(strings.NewReader(sample.body))}, nil
		})})
		require.NoError(t, err)
		_, err = client.GetReturnContext(context.Background(), "order-1")
		if sample.notFound {
			require.ErrorIs(t, err, domain.ErrNotFound)
		} else {
			require.ErrorIs(t, err, domain.ErrDependencyUnavailable)
		}
		require.NotContains(t, err.Error(), "private-provider-detail")
	}
}

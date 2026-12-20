package httpapi

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type budgetWriter struct {
	*httptest.ResponseRecorder
	deadline time.Time
}

func (w *budgetWriter) SetWriteDeadline(at time.Time) error { w.deadline = at; return nil }
func TestMediaCompletionBudgetIsRouteSpecific(t *testing.T) {
	const path = "/api/v1/media/upload-sessions/22222222-2222-4222-8222-222222222222/complete"
	for _, tc := range []struct {
		method, path string
		complete     bool
	}{
		{"POST", path, true}, {"GET", path, false}, {"POST", path + "?x=1", false}, {"POST", path + "/", false},
		{"POST", "/api/v1/tickets", false}, {"POST", "/api/v1/media/upload-sessions/not-a-uuid/complete", false},
		{"POST", "/api/v1/media/upload-sessions/22222222-2222-4222-8222-222222222222/%63omplete", false},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			w := &budgetWriter{ResponseRecorder: httptest.NewRecorder()}
			RequestBudgets(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				deadline, ok := r.Context().Deadline()
				require.True(t, ok)
				if tc.complete {
					require.Greater(t, time.Until(deadline), 120*time.Second)
				} else {
					require.LessOrEqual(t, time.Until(deadline), 15*time.Second)
				}
				w.WriteHeader(204)
			})).ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
			require.Equal(t, 204, w.Code)
			if tc.complete {
				require.Greater(t, time.Until(w.deadline), 125*time.Second)
			} else {
				require.True(t, w.deadline.IsZero())
			}
		})
	}
}
func TestMediaCompletionCanWritePastOrdinaryServerDeadline(t *testing.T) {
	server := httptest.NewUnstartedServer(RequestBudgets(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond)
		_, _ = io.WriteString(w, "verified")
	})))
	server.Config.WriteTimeout = 10 * time.Millisecond
	server.Start()
	defer server.Close()
	client := server.Client()
	client.Timeout = 3 * time.Second
	request, err := http.NewRequest("POST", server.URL+"/api/v1/media/upload-sessions/22222222-2222-4222-8222-222222222222/complete", nil)
	require.NoError(t, err)
	response, err := client.Do(request)
	require.NoError(t, err)
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	require.Equal(t, "verified", string(body))
	_, err = client.Get(server.URL + "/api/v1/tickets")
	require.Error(t, err, "ordinary route must not inherit the extended socket budget")
}

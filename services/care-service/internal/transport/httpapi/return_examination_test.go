package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type examinationReadAuth struct{ actor Actor }

func (a examinationReadAuth) Authenticate(context.Context, string) (Actor, error) {
	return a.actor, nil
}

func TestExaminationReadSharedErrorsIncludeAuthAndRateLimit(t *testing.T) {
	actor := Actor{ID: uuid.New(), PrincipalType: "EMPLOYEE", Permissions: map[string]struct{}{"RETURN_CASE_VIEW": {}}}
	router := NewRouter(RouterConfig{ReturnExaminationReadEnabled: true, ReturnHandler: NewReturnHandler(nil), StaffAuthenticator: examinationReadAuth{actor}, RateLimitPerSecond: 1, RateLimitBurst: 1})
	for _, tc := range []struct {
		auth   string
		status int
	}{{"", 401}, {"Bearer view", 404}, {"Bearer view", 429}} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/returns/cases/not-a-uuid/examination", nil)
		if tc.auth != "" {
			req.Header.Set("Authorization", tc.auth)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, tc.status, w.Code)
		require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
		var out map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &out))
		require.NotEmpty(t, out["code"])
		require.NotEmpty(t, out["message"])
		require.NotEmpty(t, out["requestId"])
		require.NotContains(t, out, "error")
		if tc.status == 429 {
			require.NotEmpty(t, w.Header().Get("Retry-After"))
		}
	}
}

func TestExaminationReadDoesNotChangeLegacyErrorEnvelope(t *testing.T) {
	router := NewRouter(RouterConfig{ReturnExaminationReadEnabled: true, ReturnHandler: NewReturnHandler(nil)})
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/admin/returns/cases", nil))
	require.Equal(t, 401, w.Code)
	var out map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &out))
	require.Contains(t, out, "error")
	require.NotContains(t, out, "requestId")
}

func TestExaminationReadIngress(t *testing.T) {
	for _, tc := range []struct {
		name, principal, path, body, key, id string
		grants                               map[string]struct{}
		status                               int
	}{
		{name: "customer", principal: "CUSTOMER", path: "/", grants: map[string]struct{}{"RETURN_CASE_VIEW": {}}, status: 403},
		{name: "no permission", principal: "EMPLOYEE", path: "/", status: 403},
		{name: "non global", principal: "EMPLOYEE", path: "/", grants: map[string]struct{}{"RETURN_CASE_VIEW#WAREHOUSE#W1": {}}, status: 403},
		{name: "role only", principal: "EMPLOYEE", path: "/", grants: map[string]struct{}{"ADMIN": {}}, status: 403},
		{name: "query", principal: "EMPLOYEE", path: "/?x=1", status: 400},
		{name: "bare query", principal: "EMPLOYEE", path: "/?", status: 400},
		{name: "body", principal: "EMPLOYEE", path: "/", body: "{}", status: 400},
		{name: "key", principal: "EMPLOYEE", path: "/", key: "unnecessary-key", status: 400},
		{name: "encoded", principal: "EMPLOYEE", path: "/%61", status: 400},
		{name: "bad case", principal: "EMPLOYEE", path: "/", id: "invalid", status: 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", tc.path, strings.NewReader(tc.body))
			route := chi.NewRouteContext()
			id := tc.id
			if id == "" {
				id = uuid.NewString()
			}
			route.URLParams.Add("caseID", id)
			ctx := context.WithValue(req.Context(), chi.RouteCtxKey, route)
			grants := tc.grants
			if grants == nil && tc.status != 403 {
				grants = map[string]struct{}{"RETURN_CASE_VIEW": {}}
			}
			ctx = context.WithValue(ctx, actorContextKey{}, Actor{ID: uuid.New(), PrincipalType: tc.principal, Permissions: grants})
			if tc.key != "" {
				req.Header.Set("Idempotency-Key", tc.key)
			}
			w := httptest.NewRecorder()
			NewReturnHandler(nil).Examination(w, req.WithContext(ctx))
			require.Equal(t, tc.status, w.Code)
			require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
		})
	}
	w := httptest.NewRecorder()
	NewReturnHandler(nil).Examination(w, httptest.NewRequest("GET", "/", nil))
	require.Equal(t, 401, w.Code)
	w = httptest.NewRecorder()
	NewRouter(RouterConfig{}).ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/admin/returns/cases/"+uuid.NewString()+"/examination", nil))
	require.Equal(t, 404, w.Code)
	require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	var disabled map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &disabled))
	require.Equal(t, "NOT_FOUND", disabled["code"])
	require.NotEmpty(t, disabled["requestId"])
}

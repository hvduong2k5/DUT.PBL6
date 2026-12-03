package httpapi

import (
	"context"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCustodyIngressGateAndPermission(t *testing.T) {
	for _, tc := range []struct {
		principal, path, body string
		view                  bool
		status                int
	}{
		{"CUSTOMER", "/", "", true, 403},
		{"EMPLOYEE", "/", "", false, 403},
		{"EMPLOYEE", "/?x=1", "", true, 400},
		{"EMPLOYEE", "/?", "", true, 400},
		{"EMPLOYEE", "/", "{}", true, 400},
	} {
		r := httptest.NewRequest("GET", tc.path, strings.NewReader(tc.body))
		route := chi.NewRouteContext()
		route.URLParams.Add("caseID", uuid.NewString())
		ctx := context.WithValue(r.Context(), chi.RouteCtxKey, route)
		grants := map[string]struct{}{}
		if tc.view {
			grants["RETURN_CASE_VIEW"] = struct{}{}
		}
		ctx = context.WithValue(ctx, actorContextKey{}, Actor{ID: uuid.New(), PrincipalType: tc.principal, Permissions: grants})
		w := httptest.NewRecorder()
		NewReturnHandler(nil).Custody(w, r.WithContext(ctx))
		require.Equal(t, tc.status, w.Code)
		require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	}
	w := httptest.NewRecorder()
	NewReturnHandler(nil).Custody(w, httptest.NewRequest("GET", "/", nil))
	require.Equal(t, 401, w.Code)
	w = httptest.NewRecorder()
	NewRouter(RouterConfig{}).ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/admin/returns/cases/"+uuid.NewString()+"/custody", nil))
	require.Equal(t, 404, w.Code)
}

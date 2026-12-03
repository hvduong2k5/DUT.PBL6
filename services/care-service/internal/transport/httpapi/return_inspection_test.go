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

func TestInspectionIngressRejectsUntrustedScopeAndCommands(t *testing.T) {
	for _, tc := range []struct {
		principal, method, body, key string
		permissions                  []string
		status                       int
	}{
		{"", "GET", "", "", []string{"RETURN_CASE_VIEW"}, 403},
		{"CUSTOMER", "GET", "", "", []string{"RETURN_CASE_VIEW"}, 403},
		{"EMPLOYEE", "POST", `{"decision_id":"` + uuid.NewString() + `"}`, "original-inspection-key", []string{"RETURN_CASE_VIEW"}, 403},
		{"EMPLOYEE", "POST", `{}`, "original-inspection-key", []string{"RETURN_CASE_VIEW", "RETURN_CASE_REVIEW"}, 400},
		{"EMPLOYEE", "POST", `{"decision_id":"` + uuid.NewString() + `","quantity":1}`, "original-inspection-key", []string{"RETURN_CASE_VIEW", "RETURN_CASE_REVIEW"}, 400},
		{"EMPLOYEE", "POST", `{"decision_id":"` + uuid.NewString() + `"}`, "", []string{"RETURN_CASE_VIEW", "RETURN_CASE_REVIEW"}, 400},
		{"EMPLOYEE", "GET", `{}`, "", []string{"RETURN_CASE_VIEW"}, 400},
	} {
		t.Run(tc.principal+tc.method+tc.body, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, "/", strings.NewReader(tc.body))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Idempotency-Key", tc.key)
			route := chi.NewRouteContext()
			route.URLParams.Add("caseID", uuid.NewString())
			ctx := context.WithValue(r.Context(), chi.RouteCtxKey, route)
			p := map[string]struct{}{}
			for _, v := range tc.permissions {
				p[v] = struct{}{}
			}
			ctx = context.WithValue(ctx, actorContextKey{}, Actor{ID: uuid.New(), PrincipalType: tc.principal, Permissions: p})
			out := httptest.NewRecorder()
			NewReturnHandler(nil).InspectionRequest(out, r.WithContext(ctx))
			require.Equal(t, tc.status, out.Code)
			require.Equal(t, "no-store", out.Header().Get("Cache-Control"))
		})
	}
	r := httptest.NewRequest("GET", "/api/v1/admin/returns/cases/"+uuid.NewString()+"/inspection-request", nil)
	out := httptest.NewRecorder()
	NewRouter(RouterConfig{}).ServeHTTP(out, r)
	require.Equal(t, 404, out.Code)
}

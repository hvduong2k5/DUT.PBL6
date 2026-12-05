package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	careReturns "github.com/omamx/care-service/internal/returns"
	"github.com/stretchr/testify/require"
)

type shipmentReadRepository struct {
	careReturns.Repository // Unexpected mutations fail the test rather than silently succeeding.
	value                  careReturns.Case
	err                    error
	calls                  int
}

func (f *shipmentReadRepository) Get(context.Context, uuid.UUID) (careReturns.Case, error) {
	f.calls++
	return f.value, f.err
}

func TestReverseShipmentHandlerAuthorizationAndEmptyState(t *testing.T) {
	id := uuid.New()
	repo := &shipmentReadRepository{value: careReturns.Case{ID: id}}
	h := NewReturnHandler(careReturns.NewService(repo, nil, nil))
	for _, tc := range []struct {
		name  string
		actor Actor
		code  int
	}{
		{"anonymous", Actor{}, 401},
		{"customer", Actor{ID: uuid.New(), PrincipalType: "CUSTOMER", Permissions: map[string]struct{}{"RETURN_CASE_VIEW": {}}}, 403},
		{"no grant", Actor{ID: uuid.New(), PrincipalType: "EMPLOYEE"}, 403},
		{"employee", Actor{ID: uuid.New(), PrincipalType: "EMPLOYEE", Permissions: map[string]struct{}{"RETURN_CASE_VIEW": {}}}, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			route := chi.NewRouteContext()
			route.URLParams.Add("caseID", id.String())
			ctx := context.WithValue(r.Context(), chi.RouteCtxKey, route)
			ctx = context.WithValue(ctx, actorContextKey{}, tc.actor)
			w := httptest.NewRecorder()
			h.ReverseShipment(w, r.WithContext(ctx))
			require.Equal(t, tc.code, w.Code, w.Body.String())
			require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
			if tc.code == 200 {
				require.JSONEq(t, `{"data":null}`, w.Body.String())
			}
		})
	}
	require.Equal(t, 1, repo.calls)
	repo.err = domain.ErrNotFound
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), actorContextKey{}, Actor{ID: uuid.New(), PrincipalType: "EMPLOYEE", Permissions: map[string]struct{}{"RETURN_CASE_VIEW": {}}})))
		})
	})
	r.With(RequirePermission("RETURN_CASE_VIEW")).Get("/{caseID}", h.ReverseShipment)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/"+id.String(), nil))
	require.Equal(t, 404, w.Code)
}

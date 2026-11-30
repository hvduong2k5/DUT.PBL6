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

func TestReturnDecisionWaiverCannotBypassPermissionWithWhitespace(t *testing.T) {
	for _, action := range []string{"DECIDE", "decide", " DECIDE ", "\tdecide\n"} {
		t.Run(action, func(t *testing.T) {
			body, err := json.Marshal(map[string]any{
				"action": action, "expected_revision": 2, "note": "Reviewed evidence",
				"reason_code": "DAMAGED", "return_required": false,
				"lines": []map[string]any{{"return_case_line_id": uuid.NewString(), "approved_quantity": 1, "approved_amount_minor": 100}},
			})
			require.NoError(t, err)
			request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(string(body)))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Idempotency-Key", "return-action-test-key-0001")
			route := chi.NewRouteContext()
			route.URLParams.Add("caseID", uuid.NewString())
			ctx := context.WithValue(request.Context(), chi.RouteCtxKey, route)
			ctx = context.WithValue(ctx, actorContextKey{}, Actor{ID: uuid.New(), PrincipalType: "EMPLOYEE", Permissions: map[string]struct{}{"RETURN_CASE_DECIDE": {}}})
			response := httptest.NewRecorder()
			// No service is supplied: denial must happen before any business write.
			NewReturnHandler(nil).Action(response, request.WithContext(ctx))
			require.Equal(t, http.StatusForbidden, response.Code)
			require.Contains(t, response.Body.String(), "FORBIDDEN")
		})
	}
}

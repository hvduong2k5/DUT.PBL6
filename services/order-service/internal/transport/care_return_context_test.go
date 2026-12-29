package transport

import (
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/omamx/order-service/internal/app"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCareReturnContextGateAndDedicatedCredential(t *testing.T) {
	router := chi.NewRouter()
	registerCareOwnership(router, &app.Service{})
	call := func(token string, duplicate bool) int {
		req := httptest.NewRequest("GET", "/api/v1/internal/orders/"+uuid.NewString()+"/care-return-context", nil)
		if token != "" {
			req.Header.Set("X-Internal-Token", token)
		}
		if duplicate {
			req.Header.Add("X-Internal-Token", token)
		}
		out := httptest.NewRecorder()
		router.ServeHTTP(out, req)
		if out.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("missing no-store")
		}
		return out.Code
	}
	t.Setenv("ORDER_CARE_RETURN_CONTEXT_ENABLED", "false")
	if status := call("", false); status != 404 {
		t.Fatal(status)
	}
	t.Setenv("ORDER_CARE_RETURN_CONTEXT_ENABLED", "true")
	token := strings.Repeat("c", 32)
	t.Setenv("ORDER_CARE_RETURN_TOKEN", token)
	for _, value := range []string{"", "wrong", strings.Repeat("x", 32)} {
		if status := call(value, false); status != 401 {
			t.Fatal(status)
		}
	}
	if status := call(token, true); status != 401 {
		t.Fatal(status)
	}
	// Authenticated but dependency missing: never fabricate a successful context.
	if status := call(token, false); status != 503 {
		t.Fatal(status)
	}
}

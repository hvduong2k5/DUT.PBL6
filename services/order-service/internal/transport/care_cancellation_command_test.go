package transport

import (
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/omamx/order-service/internal/app"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCareCancellationCommandIsPrivateAndDefaultOff(t *testing.T) {
	router := chi.NewRouter()
	registerCareOwnership(router, &app.Service{})
	id := uuid.NewString()
	path := "/api/v1/internal/orders/" + uuid.NewString() + "/care-return-cancellations/" + id
	call := func(token, body, key string, duplicate bool) int {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.Header.Set("X-Internal-Token", token)
		r.Header.Set("Idempotency-Key", key)
		if duplicate {
			r.Header.Add("X-Internal-Token", token)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("missing no-store")
		}
		return w.Code
	}
	t.Setenv("ORDER_CARE_RETURN_CANCELLATIONS_ENABLED", "false")
	if call("", "", "", false) != 404 {
		t.Fatal("command enabled by default")
	}
	t.Setenv("ORDER_CARE_RETURN_CANCELLATIONS_ENABLED", "true")
	token := strings.Repeat("x", 32)
	t.Setenv("ORDER_CARE_CANCELLATION_COMMAND_TOKEN", token)
	if call("", "", "", false) != 401 || call(token, "", "", true) != 401 {
		t.Fatal("invalid credential accepted")
	}
	if call(token, `{}`, "intake-release:"+id, false) != 400 || call(token, "", "wrong-key", false) != 400 {
		t.Fatal("untrusted input accepted")
	}
	t.Setenv("ORDER_CARE_CANCELLATION_PROOF_TOKEN", token)
	if call(token, "", "intake-release:"+id, false) != 503 {
		t.Fatal("read/write token reuse accepted")
	}
}

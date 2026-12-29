package transport

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/omamx/order-service/internal/app"
)

func refundRequestBody(id string) string {
	return `{"request_id":"` + id + `","case_id":"` + uuid.NewString() + `","decision_id":"` + uuid.NewString() + `","order_id":"` + uuid.NewString() + `","amount_minor":45000,"currency":"VND"}`
}

func TestCareRefundRequestsDefaultOffAndDedicatedToken(t *testing.T) {
	router := chi.NewRouter()
	registerCareOwnership(router, &app.Service{})
	id := uuid.NewString()
	call := func(method, path, token, body string, mutate func(*http.Request)) int {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if token != "" {
			req.Header.Set("X-Internal-Token", token)
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Idempotency-Key", id)
		}
		if mutate != nil {
			mutate(req)
		}
		out := httptest.NewRecorder()
		router.ServeHTTP(out, req)
		if out.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("missing no-store")
		}
		return out.Code
	}
	const create, read = "/api/v1/internal/care/refund-requests", "/api/v1/internal/care/refund-requests/"
	if call("POST", create, "", refundRequestBody(id), nil) != 404 || call("GET", read+id, "", "", nil) != 404 {
		t.Fatal("refund requests must be default off")
	}
	t.Setenv("ORDER_CARE_REFUND_REQUESTS_ENABLED", "true")
	t.Setenv("ORDER_CARE_REFUND_TOKEN", strings.Repeat("r", 32))
	if call("POST", create, "", refundRequestBody(id), nil) != 401 || call("GET", read+id, strings.Repeat("x", 32), "", nil) != 401 {
		t.Fatal("credential bypass")
	}
	t.Setenv("ORDER_CARE_RETURN_TOKEN", strings.Repeat("r", 32))
	if call("POST", create, strings.Repeat("r", 32), refundRequestBody(id), nil) != 503 {
		t.Fatal("read token reused for refund requests")
	}
	t.Setenv("ORDER_CARE_RETURN_TOKEN", strings.Repeat("c", 32))
	token := strings.Repeat("r", 32)
	for name, bad := range map[string]func(*http.Request){
		"duplicate token": func(r *http.Request) { r.Header.Add("X-Internal-Token", token) },
		"wrong type":      func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") },
		"key mismatch":    func(r *http.Request) { r.Header.Set("Idempotency-Key", uuid.NewString()) },
		"no key":          func(r *http.Request) { r.Header.Del("Idempotency-Key") },
		"query":           func(r *http.Request) { r.URL.RawQuery = "x=1" },
	} {
		if code := call("POST", create, token, refundRequestBody(id), bad); code != 400 && code != 401 {
			t.Fatalf("%s accepted: %d", name, code)
		}
	}
	for _, body := range []string{`{}`, `[]`, `{} {}`, `{"request_id":"x"}`, strings.Replace(refundRequestBody(id), `"currency":"VND"`, `"currency":"VND","extra":1`, 1), strings.Repeat("x", 4097)} {
		if code := call("POST", create, token, body, nil); code != 400 {
			t.Fatalf("malformed body accepted (%d): %.40s", code, body)
		}
	}
	if call("GET", read+"not-a-uuid", token, "", nil) != 404 {
		t.Fatal("bad id must be not found")
	}
	// Valid, authenticated calls reach the payment layer; this service has none.
	if call("POST", create, token, refundRequestBody(id), nil) != 503 || call("GET", read+id, token, "", nil) != 503 {
		t.Fatal("missing payment capability must be unavailable")
	}
}

package careprovider

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/omamx/order-service/internal/persistence"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCancellationClientRequiresExactAuthenticatedProof(t *testing.T) {
	p := persistence.CareReturnCancellation{ContractVersion: "care-return-intake-cancellation.v1", CaseID: uuid.NewString(), OrderID: uuid.NewString(), CustomerID: uuid.NewString(), IdempotencyHash: strings.Repeat("a", 64), RequestHash: strings.Repeat("b", 64), CancelledAt: time.Now().UTC().Add(-time.Second)}
	valid, _ := json.Marshal(map[string]any{"data": p})
	body, code, ctype := string(valid), 200, "application/json"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/internal/returns/"+p.CaseID+"/intake-cancellation" || r.Header.Get("X-Internal-Token") != strings.Repeat("c", 32) {
			t.Error("wrong proof boundary")
		}
		w.Header().Set("Content-Type", ctype)
		if code == 302 {
			w.Header().Set("Location", "https://example.invalid/token-trap")
		}
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()
	c, err := NewCancellationClient(server.URL, strings.Repeat("c", 32), false)
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.Read(context.Background(), p.CaseID)
	if err != nil || got != p {
		t.Fatal("valid proof rejected", got, err)
	}
	for _, bad := range []string{`{}`, `{"data":null}`, string(valid) + `{}`, strings.Replace(string(valid), `"data":`, `"data":{},"data":`, 1), strings.Replace(string(valid), `"contract_version":`, `"extra":true,"contract_version":`, 1), strings.Replace(string(valid), p.CaseID, uuid.NewString(), 1), strings.Replace(string(valid), p.IdempotencyHash, strings.Repeat("A", 64), 1), strings.Replace(string(valid), `"case_id":`, `"case_id":null,"case_id":`, 1), strings.Repeat("x", 8193)} {
		body = bad
		if _, err = c.Read(context.Background(), p.CaseID); err == nil {
			t.Fatal("unsafe proof accepted", bad)
		}
	}
	body = string(valid)
	for _, status := range []int{302, 401, 404, 503} {
		code = status
		if _, err = c.Read(context.Background(), p.CaseID); err == nil {
			t.Fatal("non-proof accepted", status)
		}
	}
	code = 200
	ctype = "text/html"
	if _, err = c.Read(context.Background(), p.CaseID); err == nil {
		t.Fatal("wrong content type accepted")
	}
	if _, err = NewCancellationClient("https://care.invalid/unsafe", strings.Repeat("c", 32), false); err == nil {
		t.Fatal("path origin accepted")
	}
	if _, err = NewCancellationClient(server.URL, "short", false); err == nil {
		t.Fatal("short token accepted")
	}
	if _, err = NewCancellationClient(server.URL, strings.Repeat(" ", 32), false); err == nil {
		t.Fatal("blank token accepted")
	}
}

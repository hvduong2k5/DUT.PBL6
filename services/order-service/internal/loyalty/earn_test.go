package loyalty

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSendVerifiesReceiptAndUsesStableIdentity(t *testing.T) {
	cmd := command{"customer", 20000, "decision", "policy"}
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var got command
		if r.Method != "POST" || r.URL.Path != "/internal/v1/loyalty/order-completions/order/earn" || r.Header.Get("Idempotency-Key") != "order-earn-order" || json.NewDecoder(r.Body).Decode(&got) != nil || got != cmd {
			t.Error("unexpected request")
		}
		if calls == 1 {
			w.WriteHeader(201)
		}
		source := "order"
		if calls == 3 {
			source = "different"
		}
		json.NewEncoder(w).Encode(Result{Entry: "entry", Source: source, Type: "PURCHASE_EARN", Policy: "policy", Basis: 20000, Points: 200})
	}))
	defer server.Close()
	p := Publisher{Origin: server.URL, Token: strings.Repeat("x", 32), Policy: "policy"}
	for _, replay := range []bool{false, true} {
		r, err := p.send(context.Background(), "order", cmd)
		if err != nil || r.Points != 200 || r.Replay != replay {
			t.Fatal(r, err)
		}
	}
	if _, err := p.send(context.Background(), "order", cmd); err == nil {
		t.Fatal("unmatched receipt accepted")
	}
	p.Origin = "http://untrusted.invalid"
	if _, err := p.send(context.Background(), "order", cmd); err == nil {
		t.Fatal("plaintext remote target accepted")
	}
}

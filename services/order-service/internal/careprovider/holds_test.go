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

func TestHoldAdapterRequiresExactPrivateProofAndRejectsRedirects(t *testing.T) {
	proof := persistence.CareReturnHold{ContractVersion: "care-return-hold.v1", CaseID: uuid.NewString(), OrderID: uuid.NewString(), Revision: 2, Active: true, OccurredAt: time.Now().UTC()}
	raw, _ := json.Marshal(map[string]any{"specversion": "1.0", "id": uuid.NewString(), "source": "https://omama.vn/services/care-service", "type": HoldEventType, "subject": "RETURN_CASE:" + proof.CaseID, "time": time.Now().UTC(), "datacontenttype": "application/json", "data": proof})
	redirect := false
	altered := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Internal-Token") != strings.Repeat("c", 32) {
			t.Error("missing dedicated token")
		}
		if redirect {
			http.Redirect(w, r, "https://example.invalid/private-token-trap", 302)
			return
		}
		p := proof
		if altered {
			p.Active = false
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"data": p})
	}))
	defer server.Close()
	client, err := NewHoldClient(server.URL, strings.Repeat("c", 32), false)
	if err != nil {
		t.Fatal(err)
	}
	_, actual, err := client.Verify(context.Background(), raw)
	if err != nil || !actual.Active {
		t.Fatal(err)
	}
	altered = true
	if _, _, err = client.Verify(context.Background(), raw); err == nil {
		t.Fatal("mismatched source accepted")
	}
	redirect = true
	if _, _, err = client.Verify(context.Background(), raw); err != ErrUnavailable {
		t.Fatal(err)
	}
	for _, origin := range []string{"http://care.internal", "https://care.internal/api", "https://user:pass@care.internal", "https://care.internal?", "https://care.internal/#fragment"} {
		if _, err := NewHoldClient(origin, strings.Repeat("c", 32), false); err == nil {
			t.Fatal("unsafe origin", origin)
		}
	}
}

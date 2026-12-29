package returns

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestAdmissionClientRejectsUncertainOrMismatchedAcknowledgements(t *testing.T) {
	record := CreateRecord{Case: Case{ID: uuid.New(), CustomerID: uuid.New(), OrderID: uuid.NewString()}, IdempotencyKey: "original-client-key-01", RequestHash: strings.Repeat("a", 64)}
	record.AdmissionKeyHash = admissionKey(record.IdempotencyKey)
	for _, kind := range []string{"ok", "conflict", "disabled", "unauthorized", "redirect", "bad-json", "oversize", "wrong-case", "wrong-order", "wrong-contract", "zero-time", "wrong-type"} {
		t.Run(kind, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if kind == "conflict" {
					w.WriteHeader(409)
					return
				}
				if kind == "disabled" {
					w.WriteHeader(404)
					return
				}
				if kind == "unauthorized" {
					w.WriteHeader(401)
					return
				}
				if kind == "redirect" {
					w.Header().Set("Location", "/credential-must-not-follow")
					w.WriteHeader(307)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				if kind == "wrong-type" {
					w.Header().Set("Content-Type", "text/html")
				}
				if kind == "bad-json" {
					_, _ = w.Write([]byte(`{"data":`))
					return
				}
				if kind == "oversize" {
					_, _ = w.Write([]byte(strings.Repeat(" ", 4097)))
					return
				}
				ack := map[string]any{"contract_version": "care-return-admission.v1", "case_id": record.Case.ID.String(), "order_id": record.Case.OrderID, "created_at": time.Now().UTC()}
				if kind == "wrong-case" {
					ack["case_id"] = uuid.NewString()
				}
				if kind == "wrong-order" {
					ack["order_id"] = uuid.NewString()
				}
				if kind == "wrong-contract" {
					ack["contract_version"] = "other"
				}
				if kind == "zero-time" {
					ack["created_at"] = time.Time{}
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"data": ack})
			}))
			defer server.Close()
			client, err := NewHTTPOrderAdmissionClient(server.URL, strings.Repeat("w", 32), &http.Client{Timeout: time.Minute})
			require.NoError(t, err)
			require.Equal(t, 3*time.Second, client.client.Timeout)
			err = client.AdmitReturn(context.Background(), record)
			if kind == "ok" {
				require.NoError(t, err)
			} else if kind == "conflict" {
				require.ErrorIs(t, err, domain.ErrConflict)
			} else {
				require.True(t, errors.Is(err, domain.ErrDependencyUnavailable), "%v", err)
			}
		})
	}
	_, err := NewHTTPOrderAdmissionClient("https://order.invalid", "short", nil)
	require.Error(t, err)
}

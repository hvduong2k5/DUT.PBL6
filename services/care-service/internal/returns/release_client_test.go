package returns

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReleaseClientAcknowledgesOnlyExactOrderReceipt(t *testing.T) {
	order, id := uuid.NewString(), uuid.New()
	status := 200
	valid, _ := json.Marshal(map[string]any{"data": map[string]string{"contract_version": "care-return-intake-release.v1", "case_id": id.String(), "order_id": order, "status": "CONFIRMED"}})
	body := string(valid)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "POST", r.Method)
		require.Equal(t, "/api/v1/internal/orders/"+order+"/care-return-cancellations/"+id.String(), r.URL.Path)
		require.Equal(t, "intake-release:"+id.String(), r.Header.Get("Idempotency-Key"))
		require.Equal(t, strings.Repeat("x", 32), r.Header.Get("X-Internal-Token"))
		w.Header().Set("Content-Type", "application/json")
		if status == 302 {
			w.Header().Set("Location", "https://example.invalid/token-trap")
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()
	c, err := NewHTTPOrderClient(server.URL, strings.Repeat("x", 32), nil)
	require.NoError(t, err)
	require.Equal(t, "CONFIRMED", c.ReleaseCancelledIntake(context.Background(), order, id))
	for _, bad := range []string{`{}`, `{"data":null}`, string(valid) + `{}`, strings.Replace(string(valid), `"data":`, `"data":{},"data":`, 1), strings.Replace(string(valid), order, uuid.NewString(), 1), strings.Replace(string(valid), `"CONFIRMED"`, `"PENDING"`, 1), strings.Repeat("x", 4097)} {
		body = bad
		require.Equal(t, "RETRYABLE", c.ReleaseCancelledIntake(context.Background(), order, id))
	}
	body = string(valid)
	for _, code := range []int{302, 401, 404, 500, 503} {
		status = code
		require.Equal(t, "RETRYABLE", c.ReleaseCancelledIntake(context.Background(), order, id))
	}
	status = 409
	require.Equal(t, "CONFLICT", c.ReleaseCancelledIntake(context.Background(), order, id))
}

func TestReleaseClientRequiresExplicitPrivateHTTP(t *testing.T) {
	_, err := NewHTTPOrderReleaseClient("http://order.internal", strings.Repeat("x", 32), false)
	require.Error(t, err)
	_, err = NewHTTPOrderReleaseClient("http://order.internal", strings.Repeat("x", 32), true)
	require.NoError(t, err)
	_, err = NewHTTPOrderReleaseClient("https://order.internal", strings.Repeat("x", 32), false)
	require.NoError(t, err)
	_, err = NewHTTPOrderReleaseClient("http://127.0.0.1:1", strings.Repeat("x", 32), false)
	require.NoError(t, err)
}

package tickets

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestOrderOwnershipDoesNotConfuseIdentityAndProfileOrSwallowOutages(t *testing.T) {
	principal, order := uuid.New(), uuid.New()
	status, body := 200, `{"owned":true}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/api/v1/internal/care/order-ownership", r.URL.Path)
		require.Equal(t, "Bearer "+strings.Repeat("c", 32), r.Header.Get("Authorization"))
		var input map[string]string
		require.NoError(t, json.NewDecoder(r.Body).Decode(&input))
		require.Equal(t, principal.String(), input["principal_id"])
		require.Equal(t, order.String(), input["order_id"])
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()
	client, err := NewHTTPOrderOwnership(server.URL, strings.Repeat("c", 32))
	require.NoError(t, err)
	require.NoError(t, client.VerifyOrderOwnership(context.Background(), order.String(), principal))
	body = `{"owned":false}`
	require.ErrorIs(t, client.VerifyOrderOwnership(context.Background(), order.String(), principal), domain.ErrNotFound)
	status = 503
	require.ErrorIs(t, client.VerifyOrderOwnership(context.Background(), order.String(), principal), domain.ErrDependencyUnavailable)
	status = 200
	body = `{}`
	require.ErrorIs(t, client.VerifyOrderOwnership(context.Background(), order.String(), principal), domain.ErrDependencyUnavailable)
	require.ErrorIs(t, client.VerifyOrderOwnership(context.Background(), "not-an-id", principal), domain.ErrNotFound)
}

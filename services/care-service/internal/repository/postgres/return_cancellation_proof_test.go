package postgres

import (
	"encoding/json"
	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/transport/httpapi"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCancellationProofHTTPUsesExactRetainedOrderBinding(t *testing.T) {
	ctx, pool := returnTestPool(t)
	repo, record, input := pendingIntake(t, ctx, pool)
	_, err := repo.IntakeCancellation(ctx, record.Case.ID)
	require.ErrorIs(t, err, domain.ErrNotFound)
	actor, key := uuid.New(), uuid.NewString()
	_, err = repo.FenceReturnIntakeCancellation(ctx, record.Case.ID, actor, "private cancellation reason", key)
	require.NoError(t, err)
	proof, err := repo.IntakeCancellation(ctx, record.Case.ID)
	require.NoError(t, err)
	require.Equal(t, createIntentKey(createIntentKey(input.IdempotencyKey)), proof.IdempotencyHash)
	require.Equal(t, record.RequestHash, proof.RequestHash)
	require.Equal(t, input.ActorID, proof.CustomerID)
	require.Equal(t, input.OrderID, proof.OrderID)
	cfg := httpapi.RouterConfig{InternalToken: strings.Repeat("g", 32), ReturnHoldToken: strings.Repeat("h", 32), ReturnCancellationToken: strings.Repeat("c", 32), ReturnCancellationReader: repo}
	call := func(token string, duplicate bool, suffix string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/api/v1/internal/returns/"+record.Case.ID.String()+"/intake-cancellation"+suffix, nil)
		r.Header.Set("X-Internal-Token", token)
		if duplicate {
			r.Header.Add("X-Internal-Token", token)
		}
		w := httptest.NewRecorder()
		httpapi.NewRouter(cfg).ServeHTTP(w, r)
		require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
		return w
	}
	require.Equal(t, 404, call(cfg.ReturnCancellationToken, false, "").Code)
	cfg.ReturnCancellationEnabled = true
	for _, token := range []string{"", cfg.InternalToken, cfg.ReturnHoldToken} {
		require.Equal(t, 401, call(token, false, "").Code)
	}
	require.Equal(t, 401, call(cfg.ReturnCancellationToken, true, "").Code)
	require.Equal(t, 404, call(cfg.ReturnCancellationToken, false, "?override=1").Code)
	cfg.ReturnCancellationReader = nil
	require.Equal(t, 503, call(cfg.ReturnCancellationToken, false, "").Code)
	cfg.ReturnCancellationReader = repo
	out := call(cfg.ReturnCancellationToken, false, "")
	require.Equal(t, 200, out.Code, out.Body.String())
	var envelope struct {
		Data domain.ReturnIntakeCancellation `json:"data"`
	}
	require.NoError(t, json.Unmarshal(out.Body.Bytes(), &envelope))
	require.Equal(t, proof, envelope.Data)
	for _, private := range []string{key, input.IdempotencyKey, actor.String(), "private cancellation reason", "payload", "evidence"} {
		require.NotContains(t, out.Body.String(), private)
	}
	cfg.ReturnCancellationToken = cfg.InternalToken
	require.Equal(t, 401, call(cfg.ReturnCancellationToken, false, "").Code)
	assertRowCount(t, ctx, pool, "return_cases", 0)
	assertRowCount(t, ctx, pool, "outbox_events", 0)
}

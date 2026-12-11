package httpapi

import (
	"context"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type holdReader struct {
	calls int
	proof domain.ReturnHoldRevision
}

func (f *holdReader) HoldRevision(context.Context, uuid.UUID, int) (domain.ReturnHoldRevision, error) {
	f.calls++
	return f.proof, nil
}
func TestReturnHoldReaderIsDedicatedAndDefaultOff(t *testing.T) {
	id := uuid.New()
	reader := &holdReader{proof: domain.ReturnHoldRevision{ContractVersion: "care-return-hold.v1", CaseID: id, OrderID: uuid.NewString(), Revision: 1, Active: true, OccurredAt: time.Now()}}
	cfg := RouterConfig{ReturnHoldToken: strings.Repeat("c", 32), ReturnHoldReader: reader}
	call := func(token string, duplicate bool) int {
		router := chi.NewRouter()
		router.Get("/{caseID}/{revision}", returnHoldRevision(cfg))
		request := httptest.NewRequest("GET", "/"+id.String()+"/1", nil)
		request.Header.Set("X-Internal-Token", token)
		if duplicate {
			request.Header.Add("X-Internal-Token", token)
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		require.Equal(t, "no-store", response.Header().Get("Cache-Control"))
		return response.Code
	}
	require.Equal(t, 404, call(cfg.ReturnHoldToken, false))
	require.Zero(t, reader.calls)
	cfg.ReturnHoldEnabled = true
	require.Equal(t, 401, call("browser-token", false))
	require.Equal(t, 401, call(cfg.ReturnHoldToken, true))
	require.Zero(t, reader.calls)
	require.Equal(t, 200, call(cfg.ReturnHoldToken, false))
	require.Equal(t, 1, reader.calls)
	request := httptest.NewRequest("GET", "/api/v1/internal/returns/"+id.String()+"/hold-revisions/1", nil)
	request.Header.Set("X-Internal-Token", cfg.ReturnHoldToken)
	response := httptest.NewRecorder()
	NewRouter(cfg).ServeHTTP(response, request)
	require.Equal(t, 200, response.Code, response.Body.String())
}

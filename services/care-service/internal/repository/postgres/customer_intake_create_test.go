package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	careReturns "github.com/omamx/care-service/internal/returns"
	"github.com/omamx/care-service/internal/transport/httpapi"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

type receiptReloadRepository struct {
	*ReturnRepository
	fail bool
}

func (r *receiptReloadRepository) GetOwned(ctx context.Context, owner, id uuid.UUID) (careReturns.Case, error) {
	value, err := r.ReturnRepository.GetOwned(ctx, owner, id)
	if r.fail && err == nil {
		r.fail = false
		return careReturns.Case{}, errors.New("injected receipt reload failure")
	}
	return value, err
}

func intakeCommand(t *testing.T, input careReturns.CreateInput) string {
	t.Helper()
	files := input.EvidenceFileIDs
	if files == nil {
		files = []uuid.UUID{}
	}
	body, err := json.Marshal(map[string]any{"order_id": input.OrderID, "requested_resolution": input.Resolution, "reason_code": input.ReasonCode, "customer_note": input.CustomerNote, "lines": input.Lines, "evidence_file_ids": files})
	require.NoError(t, err)
	return string(body)
}
func intakeHTTP(cfg httpapi.RouterConfig, body, key, user string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", "/api/v1/returns/intakes", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", key)
	req.Header.Set("X-Internal-Token", cfg.InternalToken)
	req.Header.Set("X-User-ID", user)
	out := httptest.NewRecorder()
	httpapi.NewRouter(cfg).ServeHTTP(out, req)
	return out
}
func intakeRouter(service *careReturns.Service) httpapi.RouterConfig {
	return httpapi.RouterConfig{InternalToken: strings.Repeat("g", 32), ReturnHandler: httpapi.NewReturnHandler(service), CustomerReturnCreateEnabled: true, RateLimitBurst: 100, RateLimitPerSecond: 100}
}

func TestCustomerIntakeCreateHTTPDurableMinimalReceipt(t *testing.T) {
	ctx, pool := returnTestPool(t)
	fixture, input := returnFixture()
	input.EvidenceFileIDs = []uuid.UUID{seedReturnEvidence(t, ctx, pool, input.ActorID)}
	repo := NewReturnRepository(pool)
	cfg := intakeRouter(careReturns.NewService(repo, fixture, nil).WithAdmission(synchronizedAdmission{}))
	body := intakeCommand(t, input)
	cfg.CustomerReturnCreateEnabled = false
	require.Equal(t, 404, intakeHTTP(cfg, body, input.IdempotencyKey, input.ActorID.String()).Code)
	assertRowCount(t, ctx, pool, "return_create_intents", 0)
	cfg.CustomerReturnCreateEnabled = true
	missing := intakeHTTP(cfg, body, input.IdempotencyKey, "")
	require.Equal(t, 401, missing.Code)
	require.Equal(t, "no-store", missing.Header().Get("Cache-Control"))
	first := intakeHTTP(cfg, body, input.IdempotencyKey, input.ActorID.String())
	require.Equal(t, 201, first.Code, first.Body.String())
	require.Equal(t, "no-store", first.Header().Get("Cache-Control"))
	var envelope struct {
		Data careReturns.CustomerIntakeReceipt `json:"data"`
	}
	require.NoError(t, json.Unmarshal(first.Body.Bytes(), &envelope))
	require.NotEqual(t, uuid.Nil, envelope.Data.CaseID)
	require.Equal(t, input.OrderID, envelope.Data.OrderID)
	require.False(t, envelope.Data.CreatedAt.IsZero())
	assertIntakeReceiptContract(t, first.Body.Bytes())
	for _, private := range []string{input.ActorID.String(), input.IdempotencyKey, input.EvidenceFileIDs[0].String(), "customer_note", "lines", "amount", "refund", "status", "revision", "address", "payload", "hash"} {
		require.NotContains(t, first.Body.String(), private)
	}
	_, err := pool.Exec(ctx, `DELETE FROM idempotency_records`)
	require.NoError(t, err)
	// Restart with no Order context reader: a retained identity must suffice.
	cfg = intakeRouter(careReturns.NewService(repo, nil, nil).WithAdmission(synchronizedAdmission{}))
	replay := intakeHTTP(cfg, body, input.IdempotencyKey, input.ActorID.String())
	require.Equal(t, 200, replay.Code, replay.Body.String())
	require.JSONEq(t, first.Body.String(), replay.Body.String())
	input.CustomerNote = "changed"
	conflict := intakeHTTP(cfg, intakeCommand(t, input), input.IdempotencyKey, input.ActorID.String())
	require.Equal(t, 409, conflict.Code, conflict.Body.String())
	assertRowCount(t, ctx, pool, "return_cases", 1)
	assertRowCount(t, ctx, pool, "return_create_intents", 1)
	assertRowCount(t, ctx, pool, "outbox_events", 1)
}

func TestCustomerIntakeCreateNeverFallsBackAndReloadFailureIsUncertain(t *testing.T) {
	ctx, pool := returnTestPool(t)
	fixture, input := returnFixture()
	body := intakeCommand(t, input)
	repo := NewReturnRepository(pool)
	cfg := intakeRouter(careReturns.NewService(repo, fixture, nil))
	unavailable := intakeHTTP(cfg, body, input.IdempotencyKey, input.ActorID.String())
	require.Equal(t, 503, unavailable.Code, unavailable.Body.String())
	assertRowCount(t, ctx, pool, "return_cases", 0)
	assertRowCount(t, ctx, pool, "return_create_intents", 0)
	reloader := &receiptReloadRepository{ReturnRepository: repo, fail: true}
	cfg = intakeRouter(careReturns.NewService(reloader, fixture, nil).WithAdmission(synchronizedAdmission{}))
	uncertain := intakeHTTP(cfg, body, input.IdempotencyKey, input.ActorID.String())
	require.Equal(t, 503, uncertain.Code, uncertain.Body.String())
	assertRowCount(t, ctx, pool, "return_cases", 1)
	replay := intakeHTTP(cfg, body, input.IdempotencyKey, input.ActorID.String())
	require.Equal(t, 200, replay.Code, replay.Body.String())
	assertRowCount(t, ctx, pool, "return_cases", 1)
	assertRowCount(t, ctx, pool, "return_create_intents", 1)
	// Removing admission must close even the replay path, not fall back to legacy.
	cfg = intakeRouter(careReturns.NewService(repo, nil, nil))
	require.Equal(t, 503, intakeHTTP(cfg, body, input.IdempotencyKey, input.ActorID.String()).Code)
}

func TestCustomerIntakeCreateHTTPRecoversUncertainLocalCommit(t *testing.T) {
	for _, fault := range []string{"before", "after"} {
		t.Run(fault, func(t *testing.T) {
			ctx, pool := returnTestPool(t)
			fixture, input := returnFixture()
			body := intakeCommand(t, input)
			repo := &faultCreateRepository{ReturnRepository: NewReturnRepository(pool), fault: fault}
			cfg := intakeRouter(careReturns.NewService(repo, fixture, nil).WithAdmission(synchronizedAdmission{}))
			first := intakeHTTP(cfg, body, input.IdempotencyKey, input.ActorID.String())
			require.Equal(t, 500, first.Code, first.Body.String())
			assertRowCount(t, ctx, pool, "return_create_intents", 1)
			cfg = intakeRouter(careReturns.NewService(repo, nil, nil).WithAdmission(synchronizedAdmission{}))
			retry := intakeHTTP(cfg, body, input.IdempotencyKey, input.ActorID.String())
			require.Contains(t, []int{200, 201}, retry.Code, retry.Body.String())
			replay := intakeHTTP(cfg, body, input.IdempotencyKey, input.ActorID.String())
			require.Equal(t, 200, replay.Code)
			require.JSONEq(t, retry.Body.String(), replay.Body.String())
			assertRowCount(t, ctx, pool, "return_cases", 1)
			assertRowCount(t, ctx, pool, "return_create_intents", 1)
			assertRowCount(t, ctx, pool, "outbox_events", 1)
		})
	}
}

func TestCustomerIntakeCreateDoesNotRelabelLegacyReplay(t *testing.T) {
	ctx, pool := returnTestPool(t)
	fixture, input := returnFixture()
	input.EvidenceFileIDs = []uuid.UUID{}
	repo := NewReturnRepository(pool)
	_, _, err := careReturns.NewService(repo, fixture, nil).Create(ctx, input)
	require.NoError(t, err)
	cfg := intakeRouter(careReturns.NewService(repo, nil, nil).WithAdmission(synchronizedAdmission{}))
	out := intakeHTTP(cfg, intakeCommand(t, input), input.IdempotencyKey, input.ActorID.String())
	require.Equal(t, 409, out.Code, out.Body.String())
	require.Contains(t, out.Body.String(), `"code":"CONFLICT"`)
	assertRowCount(t, ctx, pool, "return_cases", 1)
	assertRowCount(t, ctx, pool, "return_create_intents", 0)
}

func assertIntakeReceiptContract(t *testing.T, body []byte) {
	t.Helper()
	raw, err := os.ReadFile("../../../../../docs/03_api_specs/care-service.openapi.yaml")
	require.NoError(t, err)
	var spec map[string]any
	require.NoError(t, yaml.Unmarshal(raw, &spec))
	schemas := spec["components"].(map[string]any)["schemas"].(map[string]any)
	envelopeSchema := schemas["CustomerReturnIntakeReceiptEnvelope"].(map[string]any)
	require.Equal(t, false, envelopeSchema["additionalProperties"])
	dataSchema := envelopeSchema["properties"].(map[string]any)["data"].(map[string]any)
	require.Equal(t, false, dataSchema["additionalProperties"])
	var envelope map[string]map[string]any
	require.NoError(t, json.Unmarshal(body, &envelope))
	require.Len(t, envelope, 1)
	require.Len(t, envelope["data"], len(dataSchema["required"].([]any)))
	for _, field := range dataSchema["required"].([]any) {
		require.Contains(t, envelope["data"], field)
	}
	command := schemas["CustomerReturnIntakeCommand"].(map[string]any)
	require.Equal(t, false, command["additionalProperties"])
	require.Len(t, command["required"], 6)
	properties := command["properties"].(map[string]any)
	require.EqualValues(t, 50, properties["lines"].(map[string]any)["maxItems"])
	require.EqualValues(t, 6, properties["evidence_file_ids"].(map[string]any)["maxItems"])
}

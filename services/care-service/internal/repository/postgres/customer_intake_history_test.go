package postgres

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/transport/httpapi"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestCustomerIntakeHistoryOwnerStatesAndReadOnlyHTTP(t *testing.T) {
	ctx, pool := returnTestPool(t)
	repo, record, input := pendingIntake(t, ctx, pool)
	cfg := httpapi.RouterConfig{InternalToken: strings.Repeat("g", 32), CustomerIntakeHistoryReader: repo}
	path := "/api/v1/returns/orders/" + input.OrderID + "/intakes"
	call := func(target, body, token, user string) *httptest.ResponseRecorder {
		request := httptest.NewRequest("GET", target, strings.NewReader(body))
		request.ContentLength = -1
		request.Header.Set("X-Internal-Token", token)
		request.Header.Set("X-User-ID", user)
		out := httptest.NewRecorder()
		httpapi.NewRouter(cfg).ServeHTTP(out, request)
		return out
	}
	require.Equal(t, 404, call(path, "", cfg.InternalToken, input.ActorID.String()).Code)
	cfg.CustomerIntakeHistoryEnabled = true
	require.Equal(t, 401, call(path, "", "", input.ActorID.String()).Code)
	require.Equal(t, "no-store", call(path, "", "", input.ActorID.String()).Header().Get("Cache-Control"))
	require.Equal(t, 401, call(path, "", cfg.InternalToken, "").Code)
	for _, query := range []string{"?customer_id=forged", "?limit=1", "?after_intake_id=bad", "?after_intake_id=" + uuid.Nil.String(), "?after_intake_id=" + record.Case.ID.String() + "&after_intake_id=" + record.Case.ID.String(), "?bad=%ZZ", "?x=1;y=2"} {
		require.Equal(t, 400, call(path+query, "", cfg.InternalToken, input.ActorID.String()).Code, query)
	}
	require.Equal(t, 400, call(path, "x", cfg.InternalToken, input.ActorID.String()).Code)
	read := func(user, order string) domain.CustomerIntakeHistory {
		out := call("/api/v1/returns/orders/"+order+"/intakes", "", cfg.InternalToken, user)
		require.Equal(t, 200, out.Code, out.Body.String())
		require.Equal(t, "no-store", out.Header().Get("Cache-Control"))
		assertCustomerIntakeContract(t, out.Body.Bytes())
		for _, secret := range []string{input.ActorID.String(), input.IdempotencyKey, record.RequestHash, "customer_id", "payload", "key_hash", "evidence_file_ids", "pickup_address", "refund", "request_hash"} {
			require.NotContains(t, out.Body.String(), secret)
		}
		var result struct {
			Data domain.CustomerIntakeHistory `json:"data"`
		}
		require.NoError(t, json.Unmarshal(out.Body.Bytes(), &result))
		return result.Data
	}
	pending := read(input.ActorID.String(), input.OrderID)
	require.Equal(t, "care-customer-intakes.v1", pending.ContractVersion)
	require.Equal(t, "NOT_QUERIED", pending.OrderAdmissionState)
	require.Len(t, pending.Items, 1)
	require.Equal(t, "PENDING_LOCAL", pending.Items[0].LocalState)
	require.Nil(t, pending.Items[0].CaseID)
	foreign := read(uuid.NewString(), input.OrderID)
	require.NotNil(t, foreign.Items)
	require.Empty(t, foreign.Items)
	missing := read(input.ActorID.String(), uuid.NewString())
	require.Empty(t, missing.Items)
	for _, table := range []string{"return_cases", "return_hold_revisions", "return_intake_cancellations", "outbox_events", "idempotency_records", "refund_obligations", "audit_logs"} {
		assertRowCount(t, ctx, pool, table, 0)
	}
	assertRowCount(t, ctx, pool, "return_create_intents", 1)
	var jobs int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM return_intake_release_jobs`).Scan(&jobs))
	require.Zero(t, jobs)
	_, _, err := repo.Create(ctx, record)
	require.NoError(t, err)
	committed := read(input.ActorID.String(), input.OrderID)
	require.Equal(t, "CASE_COMMITTED", committed.Items[0].LocalState)
	require.Equal(t, &record.Case.ID, committed.Items[0].CaseID)
	_, cancelRecord, cancelInput := pendingIntake(t, ctx, pool)
	_, err = repo.FenceReturnIntakeCancellation(ctx, cancelRecord.Case.ID, uuid.New(), "Operator verified", uuid.NewString())
	require.NoError(t, err)
	cancelled := read(cancelInput.ActorID.String(), cancelInput.OrderID)
	require.Equal(t, "CANCELLED_LOCAL", cancelled.Items[0].LocalState)
	require.Nil(t, cancelled.Items[0].CaseID)
	require.Equal(t, "NOT_QUERIED", cancelled.OrderAdmissionState)
	cfg.CustomerIntakeHistoryReader = nil
	unavailable := call(path, "", cfg.InternalToken, input.ActorID.String())
	require.Equal(t, 503, unavailable.Code)
}

func assertCustomerIntakeContract(t *testing.T, body []byte) {
	t.Helper()
	type shape struct {
		Required             []string       `yaml:"required"`
		Properties           map[string]any `yaml:"properties"`
		AdditionalProperties bool           `yaml:"additionalProperties"`
	}
	var contract struct {
		Components struct {
			Schemas map[string]shape `yaml:"schemas"`
		} `yaml:"components"`
	}
	source, err := os.ReadFile("../../../../../docs/03_api_specs/care-service.openapi.yaml")
	require.NoError(t, err)
	require.NoError(t, yaml.Unmarshal(source, &contract))
	schema, found := contract.Components.Schemas["CustomerReturnIntakeHistory"]
	require.True(t, found)
	require.False(t, schema.AdditionalProperties)
	var response struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	require.NoError(t, json.Unmarshal(body, &response))
	for _, name := range schema.Required {
		require.Contains(t, response.Data, name)
	}
	for name := range response.Data {
		require.Contains(t, schema.Properties, name)
	}
	var itemSchema struct {
		Items shape `yaml:"items"`
	}
	encoded, err := yaml.Marshal(schema.Properties["items"])
	require.NoError(t, err)
	require.NoError(t, yaml.Unmarshal(encoded, &itemSchema))
	require.False(t, itemSchema.Items.AdditionalProperties)
	var items []map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(response.Data["items"], &items))
	require.LessOrEqual(t, len(items), domain.CustomerIntakePageSize)
	for _, item := range items {
		for _, name := range itemSchema.Items.Required {
			require.Contains(t, item, name)
		}
		for name := range item {
			require.Contains(t, itemSchema.Items.Properties, name)
		}
	}
}

func TestCustomerIntakeHistoryBoundedPaginationAndIntegrity(t *testing.T) {
	ctx, pool := returnTestPool(t)
	repo, record, input := pendingIntake(t, ctx, pool)
	for i := 0; i < 51; i++ {
		next := record
		next.Case.ID = uuid.New()
		next.IdempotencyKey = uuid.NewString()
		_, err := repo.PrepareCreateIntent(ctx, next)
		require.NoError(t, err)
	}
	first, err := repo.CustomerIntakeHistory(ctx, input.ActorID, input.OrderID, uuid.Nil)
	require.NoError(t, err)
	require.Len(t, first.Items, 50)
	require.True(t, first.HasMore)
	require.NotNil(t, first.NextAfterIntakeID)
	second, err := repo.CustomerIntakeHistory(ctx, input.ActorID, input.OrderID, *first.NextAfterIntakeID)
	require.NoError(t, err)
	require.Len(t, second.Items, 2)
	require.False(t, second.HasMore)
	require.Nil(t, second.NextAfterIntakeID)
	seen := map[uuid.UUID]bool{}
	for _, item := range append(first.Items, second.Items...) {
		require.False(t, seen[item.IntakeID])
		seen[item.IntakeID] = true
	}
	_, err = repo.CustomerIntakeHistory(ctx, uuid.Nil, input.OrderID, uuid.Nil)
	require.ErrorIs(t, err, domain.ErrInvalidArgument)
	_, err = repo.CustomerIntakeHistory(ctx, input.ActorID, "bad", uuid.Nil)
	require.ErrorIs(t, err, domain.ErrInvalidArgument)
	// A row with inconsistent private identity must never become a customer receipt.
	invalid := record
	invalid.Case.ID = uuid.New()
	invalid.Case.CustomerID = uuid.New()
	invalid.OrderContext.OrderID = uuid.NewString()
	payload, err := json.Marshal(invalid)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO return_create_intents(customer_id,key_hash,request_hash,case_id,payload) VALUES($1,$2,$3,$4,$5)`, input.ActorID, strings.Repeat("a", 64), strings.Repeat("b", 64), invalid.Case.ID, payload)
	require.NoError(t, err)
	// Seek to the corrupted row regardless of its random UUID ordering.
	_, err = repo.CustomerIntakeHistory(ctx, input.ActorID, input.OrderID, uuid.Nil)
	if err == nil {
		_, err = repo.CustomerIntakeHistory(ctx, input.ActorID, input.OrderID, *first.NextAfterIntakeID)
	}
	require.ErrorIs(t, err, domain.ErrDependencyUnavailable)
}

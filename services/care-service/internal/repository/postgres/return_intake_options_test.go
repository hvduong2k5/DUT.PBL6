package postgres

import (
	"encoding/json"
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

func TestIntakeOptionsHTTPReadHasNoCareBusinessWrites(t *testing.T) {
	ctx, pool := returnTestPool(t)
	order, input := returnFixture()
	service := careReturns.NewService(NewReturnRepository(pool), order, nil)
	cfg := httpapi.RouterConfig{InternalToken: strings.Repeat("g", 32), ReturnHandler: httpapi.NewReturnHandler(service)}
	path := "/api/v1/returns/orders/" + input.OrderID + "/intake-options"
	call := func(url, body, token, user string) *httptest.ResponseRecorder {
		request := httptest.NewRequest("GET", url, strings.NewReader(body))
		request.Header.Set("X-Internal-Token", token)
		request.Header.Set("X-User-ID", user)
		request.Header.Set("X-Request-ID", "options-test")
		out := httptest.NewRecorder()
		httpapi.NewRouter(cfg).ServeHTTP(out, request)
		return out
	}
	require.Equal(t, 404, call(path, "", cfg.InternalToken, input.ActorID.String()).Code)
	cfg.ReturnIntakeOptionsEnabled = true
	require.Equal(t, 401, call(path, "", "", input.ActorID.String()).Code)
	require.Equal(t, 401, call(path, "", cfg.InternalToken, "").Code)
	require.Equal(t, 404, call(path, "", cfg.InternalToken, uuid.NewString()).Code)
	require.Equal(t, 400, call(path+"?customer_id="+input.ActorID.String(), "", cfg.InternalToken, input.ActorID.String()).Code)
	require.Equal(t, 400, call(path, `{}`, cfg.InternalToken, input.ActorID.String()).Code)
	unknownLength := httptest.NewRequest("GET", path, strings.NewReader("x"))
	unknownLength.ContentLength = -1
	unknownLength.Header.Set("X-Internal-Token", cfg.InternalToken)
	unknownLength.Header.Set("X-User-ID", input.ActorID.String())
	unknownOut := httptest.NewRecorder()
	httpapi.NewRouter(cfg).ServeHTTP(unknownOut, unknownLength)
	require.Equal(t, 400, unknownOut.Code)
	out := call(path, "", cfg.InternalToken, input.ActorID.String())
	require.Equal(t, 200, out.Code, out.Body.String())
	require.Equal(t, "no-store", out.Header().Get("Cache-Control"))
	var result struct {
		Data careReturns.IntakeOptions `json:"data"`
	}
	require.NoError(t, json.Unmarshal(out.Body.Bytes(), &result))
	require.Len(t, result.Data.Lines, 1)
	assertIntakeOptionsContract(t, out.Body.Bytes())
	for _, secret := range []string{input.ActorID.String(), "pickup_address", "destination", "parcel", "refundable_unit_ceiling_minor", "customer_id", "order_snapshot"} {
		require.NotContains(t, out.Body.String(), secret)
	}
	require.Equal(t, 200, call(path, "", cfg.InternalToken, input.ActorID.String()).Code)
	for _, table := range []string{"return_cases", "return_create_intents", "return_intake_fences", "return_hold_revisions", "return_decisions", "outbox_events", "idempotency_records", "refund_obligations", "audit_logs"} {
		assertRowCount(t, ctx, pool, table, 0)
	}
}

func assertIntakeOptionsContract(t *testing.T, body []byte) {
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
	contents, err := os.ReadFile("../../../../../docs/03_api_specs/care-service.openapi.yaml")
	require.NoError(t, err)
	require.NoError(t, yaml.Unmarshal(contents, &contract))
	schema, present := contract.Components.Schemas["ReturnIntakeOptions"]
	require.True(t, present)
	require.False(t, schema.AdditionalProperties)
	var live map[string]map[string]any
	require.NoError(t, json.Unmarshal(body, &live))
	require.Len(t, live, 1)
	for _, name := range schema.Required {
		require.Contains(t, live["data"], name)
	}
	for name := range live["data"] {
		require.Contains(t, schema.Properties, name)
	}
	var lines struct {
		Items shape `yaml:"items"`
	}
	lineSchema, err := yaml.Marshal(schema.Properties["lines"])
	require.NoError(t, err)
	require.NoError(t, yaml.Unmarshal(lineSchema, &lines))
	require.False(t, lines.Items.AdditionalProperties)
	for _, value := range live["data"]["lines"].([]any) {
		line := value.(map[string]any)
		for _, name := range lines.Items.Required {
			require.Contains(t, line, name)
		}
		for name := range line {
			require.Contains(t, lines.Items.Properties, name)
		}
	}
}

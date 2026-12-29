package audit_test

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"dut-pbl6/inventory-service/internal/application/audit"
	"dut-pbl6/inventory-service/internal/domain/entity"
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

const sharedAuditSchema = "../../../../../packages/events/schemas/audit/v1/audit_record.event.json"

func loadSharedAuditSchema(t *testing.T) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.FromSlash(sharedAuditSchema))
	require.NoError(t, err, "read shared audit schema")
	var schema map[string]any
	require.NoError(t, json.Unmarshal(raw, &schema))
	return schema
}

// validateAgainstSchema walks required/properties/type/enum/pattern from the
// shared JSON schema so the produced event stays contract-compatible.
func validateAgainstSchema(t *testing.T, value any, schema map[string]any, path string) {
	t.Helper()
	if enum, ok := schema["enum"].([]any); ok {
		matched := false
		for _, allowed := range enum {
			matched = matched || allowed == value
		}
		require.True(t, matched, "%s: %v is not one of %v", path, value, enum)
	}
	if kind, ok := schema["type"].(string); ok {
		valid := false
		switch kind {
		case "object":
			_, valid = value.(map[string]any)
		case "array":
			_, valid = value.([]any)
		case "string":
			_, valid = value.(string)
		case "integer":
			switch number := value.(type) {
			case int:
				valid = true
			case int64:
				valid = true
			case float64:
				valid = number == float64(int64(number))
			}
		case "number":
			switch value.(type) {
			case float64, int, int64:
				valid = true
			}
		case "boolean":
			_, valid = value.(bool)
		}
		require.True(t, valid, "%s: value %T does not have type %s", path, value, kind)
	}
	if pattern, ok := schema["pattern"].(string); ok {
		text, _ := value.(string)
		require.Regexp(t, regexp.MustCompile(pattern), text, "%s: %q does not match %s", path, text, pattern)
	}
	object, isObject := value.(map[string]any)
	if !isObject {
		return
	}
	if required, ok := schema["required"].([]any); ok {
		for _, name := range required {
			_, present := object[name.(string)]
			require.True(t, present, "%s: missing required property %s", path, name)
		}
	}
	if properties, ok := schema["properties"].(map[string]any); ok {
		for name, child := range properties {
			if item, present := object[name]; present {
				validateAgainstSchema(t, item, child.(map[string]any), path+"."+name)
			}
		}
	}
}

func sampleEntry() entity.AuditEntry {
	return entity.AuditEntry{
		EntityType: "INVENTORY_ITEM",
		EntityID:   "SKU-GION-500G",
		ActorID:    uuid.NewString(),
		Action:     "INVENTORY_RECEIPT",
		Outcome:    "SUCCESS",
		Details: map[string]any{
			"email":          "customer@example.com",
			"phone_number":   "0909123456",
			"full_name":      "Nguyen Van A",
			"address":        "123 Secret Street",
			"sku_code":       "SKU-GION-500G",
			"quantity_delta": 5,
			"reason_code":    "DAMAGED",
		},
	}
}

func TestAuditOutboxEventMatchesSharedSchemaAndRedactsPII(t *testing.T) {
	entry := sampleEntry()
	ev, err := entity.NewAuditOutboxEvent(entry, 2, entity.AuditZeroHash)
	require.NoError(t, err)
	require.Equal(t, entity.EventTypeAuditRecord, ev.EventType)
	require.Equal(t, entity.AuditAggregateType, ev.AggregateType)
	require.Equal(t, entry.EntityID, ev.AggregateID)

	var payload map[string]any
	require.NoError(t, json.Unmarshal(ev.Payload, &payload))
	validateAgainstSchema(t, payload, loadSharedAuditSchema(t), "$")

	data := payload["data"].(map[string]any)
	after := data["after_state"].(map[string]any)
	require.NotContains(t, after, "email")
	require.NotContains(t, after, "phone_number")
	require.NotContains(t, after, "full_name")
	require.NotContains(t, after, "address")
	require.Equal(t, "SKU-GION-500G", after["sku_code"])
	require.Equal(t, float64(5), after["quantity_delta"])
	require.Equal(t, "DAMAGED", after["reason_code"])
	require.Regexp(t, "^[a-f0-9]{64}$", data["current_entity_hash"])
	require.Equal(t, "entity:inventory_item:SKU-GION-500G", payload["subject"])

	raw := string(ev.Payload)
	for _, pii := range []string{"customer@example.com", "0909123456", "Nguyen Van A", "123 Secret Street"} {
		require.NotContains(t, raw, pii, "audit payload must never carry PII")
	}
}

// captureArgument records the []byte argument passed to the outbox INSERT.
type captureArgument struct{ dst *[]byte }

func (c captureArgument) Match(value driver.Value) bool {
	raw, ok := value.([]byte)
	if ok {
		*c.dst = append([]byte(nil), raw...)
	}
	return ok
}

func TestRecordContinuesThePerEntityHashChain(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	previousHash := strings.Repeat("a", 64)
	previous, _ := json.Marshal(map[string]any{"data": map[string]any{"sequence": 4, "current_entity_hash": previousHash}})
	mock.ExpectQuery(regexp.QuoteMeta("SELECT payload FROM outbox_events")).
		WithArgs(entity.AuditAggregateType, "SKU-GION-500G").
		WillReturnRows(sqlmock.NewRows([]string{"payload"}).AddRow(previous))

	var captured []byte
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO outbox_events")).
		WithArgs(sqlmock.AnyArg(), entity.AuditAggregateType, "SKU-GION-500G", entity.EventTypeAuditRecord,
			captureArgument{&captured}, "PENDING", 0, sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))

	require.NoError(t, audit.Record(context.Background(), db, sampleEntry()))
	require.NoError(t, mock.ExpectationsWereMet())

	var event struct {
		Data struct {
			Sequence       int64  `json:"sequence"`
			PrevEntityHash string `json:"prev_entity_hash"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(captured, &event))
	require.Equal(t, int64(5), event.Data.Sequence)
	require.Equal(t, previousHash, event.Data.PrevEntityHash)
}

func TestRecordStartsAtZeroHashWhenEntityHasNoHistory(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta("SELECT payload FROM outbox_events")).
		WithArgs(entity.AuditAggregateType, "SKU-GION-500G").
		WillReturnRows(sqlmock.NewRows([]string{"payload"}))
	var captured []byte
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO outbox_events")).
		WithArgs(sqlmock.AnyArg(), entity.AuditAggregateType, "SKU-GION-500G", entity.EventTypeAuditRecord,
			captureArgument{&captured}, "PENDING", 0, sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))

	require.NoError(t, audit.Record(context.Background(), db, sampleEntry()))
	require.NoError(t, mock.ExpectationsWereMet())

	var event struct {
		Data struct {
			Sequence       int64  `json:"sequence"`
			PrevEntityHash string `json:"prev_entity_hash"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(captured, &event))
	require.Equal(t, int64(1), event.Data.Sequence)
	require.Equal(t, entity.AuditZeroHash, event.Data.PrevEntityHash)
}

func TestRecordPropagatesFailureSoTheCallerRollsBack(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta("SELECT payload FROM outbox_events")).
		WithArgs(entity.AuditAggregateType, "SKU-GION-500G").
		WillReturnRows(sqlmock.NewRows([]string{"payload"}))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO outbox_events")).
		WillReturnError(context.DeadlineExceeded)

	entry := sampleEntry()
	entry.At = time.Now()
	err = audit.Record(context.Background(), db, entry)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.NoError(t, mock.ExpectationsWereMet())
}

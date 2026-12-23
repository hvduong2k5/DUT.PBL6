package postgres

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

const careSharedAuditSchema = "../../../../../packages/events/schemas/audit/v1/audit_record.event.json"

func loadCareAuditSchema(t *testing.T) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.FromSlash(careSharedAuditSchema))
	require.NoError(t, err)
	var schema map[string]any
	require.NoError(t, json.Unmarshal(raw, &schema))
	return schema
}

// validateCareAuditSchema walks required/properties/type/enum/pattern from the
// shared contract so emitted events cannot drift from the Audit Plane schema.
func validateCareAuditSchema(t *testing.T, value any, schema map[string]any, path string) {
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
			case int64, int:
				valid = true
			case float64:
				valid = number == float64(int64(number))
			}
		case "number":
			_, valid = value.(float64)
		case "boolean":
			_, valid = value.(bool)
		}
		require.True(t, valid, "%s: value %T does not have type %s", path, value, kind)
	}
	if pattern, ok := schema["pattern"].(string); ok {
		text, _ := value.(string)
		require.Regexp(t, regexp.MustCompile(pattern), text, path)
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
				validateCareAuditSchema(t, item, child.(map[string]any), path+"."+name)
			}
		}
	}
}

func TestRedactAuditRecordValueDropsPII(t *testing.T) {
	got := redactAuditRecordValue(map[string]any{
		"email":         "customer@example.com",
		"phone_number":  "0909123456",
		"full_name":     "Nguyen Van A",
		"customer_note": "deliver to 123 Secret Street",
		"status":        "APPROVED",
		"count":         float64(2),
	}, 0).(map[string]any)
	require.Equal(t, "APPROVED", got["status"])
	require.Equal(t, float64(2), got["count"])
	text, err := json.Marshal(got)
	require.NoError(t, err)
	for _, pii := range []string{"customer@example.com", "0909123456", "Nguyen Van A", "123 Secret Street"} {
		require.NotContains(t, string(text), pii)
	}
}

func TestAuditOutboxEventCommitsAndRollsBackWithAuditLog(t *testing.T) {
	databaseURL := os.Getenv("CARE_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set CARE_TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	admin, err := pgxpool.New(ctx, databaseURL)
	require.NoError(t, err)
	t.Cleanup(admin.Close)
	schema := "care_audit_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err = admin.Exec(ctx, `CREATE SCHEMA `+schema)
	require.NoError(t, err)
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanupCancel()
		_, _ = admin.Exec(cleanupCtx, `DROP SCHEMA IF EXISTS `+schema+` CASCADE`)
	})
	config, err := pgxpool.ParseConfig(databaseURL)
	require.NoError(t, err)
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	runMigration(t, ctx, pool, "000001_platform_media_ticket.up.sql")
	runMigration(t, ctx, pool, "000004_correlation_ids.up.sql")

	actor, caseID := uuid.New(), uuid.New()
	write := func() error {
		tx, beginErr := pool.Begin(ctx)
		require.NoError(t, beginErr)
		if err = writeReturnAudit(ctx, tx, actor, "RETURN_DECISION_APPROVED", caseID, "APPROVED",
			map[string]any{"status": "EXAMINED"},
			map[string]any{"status": "APPROVED", "customer_note": "deliver to 123 Secret Street", "email": "customer@example.com"},
			"request-1"); err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
		return tx.Rollback(ctx)
	}
	require.NoError(t, write())

	var audits, events int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs`).Scan(&audits))
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM outbox_events WHERE event_type=$1`, auditRecordEventType).Scan(&events))
	require.Zero(t, audits)
	require.Zero(t, events)

	tx, err := pool.Begin(ctx)
	require.NoError(t, err)
	require.NoError(t, writeReturnAudit(ctx, tx, actor, "RETURN_DECISION_APPROVED", caseID, "APPROVED",
		map[string]any{"status": "EXAMINED"},
		map[string]any{"status": "APPROVED", "customer_note": "deliver to 123 Secret Street", "email": "customer@example.com"},
		"request-2"))
	require.NoError(t, tx.Commit(ctx))

	var topic, partitionKey string
	var payload []byte
	require.NoError(t, pool.QueryRow(ctx, `SELECT topic,partition_key,payload FROM outbox_events WHERE event_type=$1`, auditRecordEventType).
		Scan(&topic, &partitionKey, &payload))
	require.Equal(t, auditRecordTopic, topic)
	require.Equal(t, caseID.String(), partitionKey)

	var event map[string]any
	require.NoError(t, json.Unmarshal(payload, &event))
	validateCareAuditSchema(t, event, loadCareAuditSchema(t), "$")
	data := event["data"].(map[string]any)
	require.Equal(t, caseID.String(), data["entity_id"])
	require.Equal(t, "RETURN_CASE", data["entity_type"])
	require.Equal(t, float64(1), data["sequence"])
	require.NotContains(t, string(payload), "customer@example.com")
	require.NotContains(t, string(payload), "123 Secret Street")
}

package app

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
	"github.com/omamx/order-service/migrations"
)

const sharedAuditSchema = "../../../../packages/events/schemas/audit/v1/audit_record.event.json"

func loadSharedAuditSchema(t *testing.T) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.FromSlash(sharedAuditSchema))
	if err != nil {
		t.Fatalf("read shared audit schema: %v", err)
	}
	var schema map[string]any
	if err = json.Unmarshal(raw, &schema); err != nil {
		t.Fatalf("parse shared audit schema: %v", err)
	}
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
		if !matched {
			t.Fatalf("%s: %v is not one of %v", path, value, enum)
		}
	}
	if kind, ok := schema["type"].(string); ok {
		valid := map[string]bool{
			"object":  true,
			"array":   true,
			"string":  true,
			"integer": true,
			"number":  true,
			"boolean": true,
		}[kind]
		if !valid {
			t.Fatalf("%s: unsupported schema type %s", path, kind)
		}
		switch kind {
		case "object":
			_, valid = value.(map[string]any)
		case "array":
			_, valid = value.([]any)
		case "string":
			_, valid = value.(string)
		case "integer":
			switch number := value.(type) {
			case int64:
				valid = true
			case int:
				valid = true
			case float64:
				valid = number == float64(int64(number))
			default:
				valid = false
			}
		case "number":
			_, valid = value.(float64)
		case "boolean":
			_, valid = value.(bool)
		}
		if !valid {
			t.Fatalf("%s: value %T does not have type %s", path, value, kind)
		}
	}
	if pattern, ok := schema["pattern"].(string); ok {
		text, _ := value.(string)
		if !regexp.MustCompile(pattern).MatchString(text) {
			t.Fatalf("%s: %q does not match %s", path, text, pattern)
		}
	}
	object, isObject := value.(map[string]any)
	if !isObject {
		return
	}
	if required, ok := schema["required"].([]any); ok {
		for _, name := range required {
			if _, present := object[name.(string)]; !present {
				t.Fatalf("%s: missing required property %s", path, name)
			}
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

func TestBuildAuditEventMatchesSharedSchemaAndRedactsPII(t *testing.T) {
	id := uuid.New()
	details := map[string]any{
		"email":       "customer@example.com",
		"phone":       "0909123456",
		"full_name":   "Nguyen Van A",
		"address":     "123 Secret Street",
		"from":        "PAID",
		"to":          "CANCELLED",
		"reason_code": "CUSTOMER_REQUEST",
		"outcome":     "DENIED",
	}
	event := buildAuditEvent(id, "ORDER", "order-1", "11111111-1111-1111-1111-111111111111",
		"CANCEL_APPROVED", details, 7, zeroHash, strings.Repeat("a", 64), time.Now())

	raw, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	var roundTripped any
	if err = json.Unmarshal(raw, &roundTripped); err != nil {
		t.Fatal(err)
	}
	validateAgainstSchema(t, roundTripped, loadSharedAuditSchema(t), "$")

	text := string(raw)
	for _, pii := range []string{"customer@example.com", "0909123456", "Nguyen Van A", "123 Secret Street"} {
		if strings.Contains(text, pii) {
			t.Fatalf("audit event leaked PII %q: %s", pii, text)
		}
	}
	data := event["data"].(map[string]any)
	if data["outcome"] != "DENIED" || data["change_reason"] != "CUSTOMER_REQUEST" {
		t.Fatalf("unexpected outcome/reason: %+v", data)
	}
	if data["sequence"] != int64(7) {
		t.Fatalf("unexpected sequence: %+v", data["sequence"])
	}
}

func auditTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("ORDER_CORE_TEST_DATABASE")
	if dsn == "" {
		t.Skip("NOT_RUN: ORDER_CORE_TEST_DATABASE (real PostgreSQL16) is not configured")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := "audit_pr269_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		admin.Close()
		t.Fatal(err)
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		_, e := admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
		admin.Close()
		if e != nil {
			t.Error(e)
		}
	})
	if err = migrations.Apply(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

func TestAuditEventCommitsAndRollsBackWithTheAuditRecord(t *testing.T) {
	pool := auditTestPool(t)
	ctx := context.Background()
	service := &Service{DB: pool, C: Config{CallbackSecret: "audit-integration-secret"}}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = service.Audit(ctx, tx, "", "EMPLOYEE", "ROLE_REVOKE",
		map[string]any{"role": "ADMIN", "reason": "policy"}); err != nil {
		t.Fatal(err)
	}
	if err = tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	var records, events int
	if err = pool.QueryRow(ctx, "SELECT count(*) FROM audit_records").Scan(&records); err != nil {
		t.Fatal(err)
	}
	if err = pool.QueryRow(ctx, "SELECT count(*) FROM outbox WHERE event_type=$1", auditEventType).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if records != 0 || events != 0 {
		t.Fatalf("rollback left audit_records=%d audit events=%d", records, events)
	}

	orderID := uuid.NewString()
	tx, err = pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = service.Audit(ctx, tx, orderID, "22222222-2222-2222-2222-222222222222", "CANCEL_APPROVED",
		map[string]any{"from": "PAID", "to": "CANCELLED", "reason_code": "CUSTOMER_REQUEST"}); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var payload []byte
	var topic, aggregate string
	if err = pool.QueryRow(ctx, "SELECT topic,aggregate_id::text,payload FROM outbox WHERE event_type=$1", auditEventType).
		Scan(&topic, &aggregate, &payload); err != nil {
		t.Fatal(err)
	}
	if topic != auditEventTopic || aggregate != orderID {
		t.Fatalf("topic/key mismatch: %s %s", topic, aggregate)
	}
	var event map[string]any
	if err = json.Unmarshal(payload, &event); err != nil {
		t.Fatal(err)
	}
	validateAgainstSchema(t, event, loadSharedAuditSchema(t), "$")
	data := event["data"].(map[string]any)
	if data["entity_id"] != orderID || data["sequence"] != float64(1) {
		t.Fatalf("unexpected data: %+v", data)
	}
}

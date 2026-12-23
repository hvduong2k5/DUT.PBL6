package postgres

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hvduong2k5/DUT.PBL6/services/traceability-service/internal/domain"
	"github.com/hvduong2k5/DUT.PBL6/services/traceability-service/internal/testutil"
)

const sharedAuditSchema = "../../../../../packages/events/schemas/audit/v1/audit_record.event.json"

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
			"object": true, "array": true, "string": true,
			"integer": true, "number": true, "boolean": true,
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
	meta := domain.CommandMetadata{
		PrincipalID: "33333333-3333-4333-8333-333333333333",
		RequestID:   "request-1",
		TraceParent: "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01",
	}
	id := "55555555-5555-4555-8555-555555555555"
	before := map[string]any{"version": int64(3), "customer_name": "Nguyen Van A", "email": "a@example.com"}
	after := map[string]any{
		"version":      int64(4),
		"revision":     int64(2),
		"status":       "PUBLISHED",
		"phone":        "0909123456",
		"address":      "123 Secret Street",
		"reason_code":  "INSPECTION_PASSED",
		"file_url":     "https://minio.local/private/file?signature=secret",
		"evidence_ids": []any{"66666666-6666-4666-8666-666666666666"},
	}
	event := buildAuditEvent("77777777-7777-4777-8777-777777777777", meta, id, 2, "revision.publish",
		auditObject(before), auditObject(after), 7, auditZeroHash, strings.Repeat("a", 64), time.Now().UTC())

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
	for _, pii := range []string{"Nguyen Van A", "a@example.com", "0909123456", "123 Secret Street", "signature=secret"} {
		if strings.Contains(text, pii) {
			t.Fatalf("audit event leaked PII %q: %s", pii, text)
		}
	}
	data := event["data"].(map[string]any)
	if data["action"] != "REVISION_PUBLISH" {
		t.Fatalf("unexpected action: %+v", data)
	}
	if event["traceparent"] != meta.TraceParent {
		t.Fatalf("traceparent not propagated: %v", event["traceparent"])
	}
	if data["requestId"] != "request-1" || data["revision_number"] != 2 {
		t.Fatalf("correlation fields dropped: %+v", data)
	}
	afterState := data["after_state"].(map[string]any)
	if afterState["status"] != "PUBLISHED" || afterState["reason_code"] != "INSPECTION_PASSED" {
		t.Fatalf("business fields dropped: %+v", afterState)
	}
}

func TestAuditChainBindsPreviousHashAndState(t *testing.T) {
	at := time.Now().UTC()
	first := auditChainHash(auditZeroHash, "actor-1", "REVISION_PUBLISH", "entity-1", 1, at, map[string]any{"status": "PUBLISHED"})
	second := auditChainHash(first, "actor-1", "PROFILE_ARCHIVE", "entity-1", 2, at, map[string]any{"status": "ARCHIVED"})
	if first == second {
		t.Fatal("chain hash did not advance")
	}
	if again := auditChainHash(first, "actor-1", "PROFILE_ARCHIVE", "entity-1", 2, at, map[string]any{"status": "ARCHIVED"}); again != second {
		t.Fatal("chain hash is not deterministic")
	}
	if changed := auditChainHash(first, "actor-1", "PROFILE_ARCHIVE", "entity-1", 2, at, map[string]any{"status": "SUSPENDED"}); changed == second {
		t.Fatal("chain hash does not bind the exported state")
	}
}

func TestAuditAggregateVersionStaysPositive(t *testing.T) {
	if got := auditAggregateVersion(map[string]int64{"version": 2}, map[string]int64{"version": 3}); got != 3 {
		t.Fatalf("after version: %d", got)
	}
	if got := auditAggregateVersion(4, map[string]any{"revision": 1}); got != 5 {
		t.Fatalf("fallback version: %d", got)
	}
	if got := auditAggregateVersion(nil, nil); got != 1 {
		t.Fatalf("minimum version: %d", got)
	}
}

func TestAppendAuditEventUsesCallerTransaction(t *testing.T) {
	ctx, pool := testutil.Database(t)
	store, err := NewProfiles(pool, "sandbox")
	if err != nil {
		t.Fatal(err)
	}
	created, err := store.CreateDraft(ctx, draftMetadata(), createRequest())
	if err != nil {
		t.Fatal(err)
	}
	profile := decodeProfile(t, created)
	meta := domain.CommandMetadata{PrincipalID: "33333333-3333-4333-8333-333333333333", RequestID: "audit-request"}
	now := time.Now().UTC()

	rollback, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var baseline int
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM outbox_events WHERE event_type=$1`, AuditEventType).Scan(&baseline); err != nil {
		t.Fatal(err)
	}
	if err = store.appendAuditEvent(ctx, rollback, meta, profile.ID, 1, "revision.submit", map[string]int64{"version": 1}, map[string]int64{"version": 2}, now, "reason"); err != nil {
		t.Fatal(err)
	}
	if err = rollback.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM outbox_events WHERE event_type=$1`, AuditEventType).Scan(&count); err != nil || count != baseline {
		t.Fatalf("rollback left %d audit events (baseline %d): %v", count, baseline, err)
	}

	commit, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.appendAuditEvent(ctx, commit, meta, profile.ID, 1, "revision.submit", map[string]int64{"version": 1}, map[string]int64{"version": 2}, now, "reason"); err != nil {
		t.Fatal(err)
	}
	if err = commit.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var topic, key, eventType string
	var payload []byte
	var version int64
	if err = pool.QueryRow(ctx, `SELECT topic,partition_key,event_type,payload,aggregate_version FROM outbox_events WHERE event_type=$1 ORDER BY created_at DESC, aggregate_version DESC LIMIT 1`, AuditEventType).
		Scan(&topic, &key, &eventType, &payload, &version); err != nil {
		t.Fatal(err)
	}
	if topic != AuditEventTopic || key != profile.ID || version != 2 {
		t.Fatalf("outbox routing mismatch: topic=%s key=%s version=%d", topic, key, version)
	}
	var event map[string]any
	if err = json.Unmarshal(payload, &event); err != nil {
		t.Fatal(err)
	}
	validateAgainstSchema(t, event, loadSharedAuditSchema(t), "$")

	second, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.appendAuditEvent(ctx, second, meta, profile.ID, 1, "revision.approve", map[string]int64{"version": 2}, map[string]int64{"version": 3}, now.Add(time.Second), ""); err != nil {
		t.Fatal(err)
	}
	if err = second.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var sequence int64
	var prevHash, currentHash string
	if err = pool.QueryRow(ctx, `SELECT (payload->'data'->>'sequence')::bigint,payload->'data'->>'prev_entity_hash',payload->'data'->>'current_entity_hash'
		FROM outbox_events WHERE event_type=$1 ORDER BY created_at DESC, aggregate_version DESC LIMIT 1`, AuditEventType).Scan(&sequence, &prevHash, &currentHash); err != nil {
		t.Fatal(err)
	}
	var firstHash string
	if err = pool.QueryRow(ctx, `SELECT payload->'data'->>'current_entity_hash' FROM outbox_events WHERE event_type=$1 ORDER BY created_at DESC, aggregate_version DESC OFFSET 1 LIMIT 1`, AuditEventType).Scan(&firstHash); err != nil {
		t.Fatal(err)
	}
	if sequence != 3 || prevHash != firstHash {
		t.Fatalf("chain did not continue: sequence=%d prev=%s first=%s", sequence, prevHash, firstHash)
	}
}

func TestAppendAuditEventRejectsMissingProfile(t *testing.T) {
	ctx, pool := testutil.Database(t)
	store, _ := NewProfiles(pool, "sandbox")
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	err = store.appendAuditEvent(ctx, tx, domain.CommandMetadata{PrincipalID: "33333333-3333-4333-8333-333333333333"},
		"88888888-8888-4888-8888-888888888888", 0, "profile.edit", nil, nil, time.Now().UTC(), "")
	if err == nil {
		t.Fatal("audit event was written for an unknown profile")
	}
}

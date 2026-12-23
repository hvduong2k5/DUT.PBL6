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
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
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
	entry := auditEntry{
		EntityType: "PURCHASE_ORDER",
		EntityID:   uuid.NewString(),
		ActorID:    "11111111-1111-1111-1111-111111111111",
		Action:     "PURCHASE_ORDER_REJECTED",
		Reason:     "SUPPLIER_CANNOT_DELIVER",
		Details: map[string]any{
			"from_status":        "PENDING_APPROVAL",
			"to_status":          "REJECTED",
			"supplier_name":      "Nguyen Van A",
			"contact_name":       "Tran Thi B",
			"email":              "supplier@example.com",
			"phone":              "0909123456",
			"address":            "123 Secret Street",
			"total_amount_minor": int64(1250000),
			"line_count":         int64(3),
		},
		At: time.Now().UTC(),
	}
	event := buildAuditEvent(uuid.New(), entry, 7, auditZeroHash, strings.Repeat("a", 64))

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
	for _, pii := range []string{"Nguyen Van A", "Tran Thi B", "supplier@example.com", "0909123456", "123 Secret Street"} {
		if strings.Contains(text, pii) {
			t.Fatalf("audit event leaked PII %q: %s", pii, text)
		}
	}
	data := event["data"].(map[string]any)
	if data["action"] != "PURCHASE_ORDER_REJECTED" || data["change_reason"] != "SUPPLIER_CANNOT_DELIVER" {
		t.Fatalf("unexpected action/reason: %+v", data)
	}
	after := data["after_state"].(map[string]any)
	if after["to_status"] != "REJECTED" || after["line_count"] != int64(3) {
		t.Fatalf("business fields were dropped: %+v", after)
	}
}

func TestAuditChainContinuesPerEntity(t *testing.T) {
	at := time.Now().UTC()
	after := map[string]any{"from_status": "DRAFT", "to_status": "APPROVED"}
	first := auditChainHash(auditZeroHash, "actor-1", "PURCHASE_ORDER_APPROVED", "entity-1", 1, at, after)
	if first == auditChainHash(auditZeroHash, "actor-1", "PURCHASE_ORDER_APPROVED", "entity-1", 1, at, map[string]any{"from_status": "DRAFT", "to_status": "REJECTED"}) {
		t.Fatal("hash does not bind the exported state")
	}
	second := auditChainHash(first, "actor-1", "PURCHASE_ORDER_REJECTED", "entity-1", 2, at, after)
	if second == first {
		t.Fatal("hash chain did not advance")
	}
	if again := auditChainHash(first, "actor-1", "PURCHASE_ORDER_REJECTED", "entity-1", 2, at, after); again != second {
		t.Fatal("hash is not deterministic")
	}
}

type auditRow struct {
	payload []byte
	err     error
}

func (r auditRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	target, ok := dest[0].(*[]byte)
	if !ok {
		return pgx.ErrNoRows
	}
	*target = r.payload
	return nil
}

// auditFakeTx records the rows written through the caller's transaction. Only
// QueryRow/Exec are implemented; embedding the interface keeps the rest unused.
type auditFakeTx struct {
	pgx.Tx
	previous []byte
	inserted [][]byte
	execErr  error
}

func (f *auditFakeTx) QueryRow(_ context.Context, _ string, _ ...any) pgx.Row {
	if f.previous == nil {
		return auditRow{err: pgx.ErrNoRows}
	}
	return auditRow{payload: f.previous}
}

func (f *auditFakeTx) Exec(_ context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
	if f.execErr != nil {
		return pgconn.CommandTag{}, f.execErr
	}
	payload, _ := args[3].([]byte)
	f.inserted = append(f.inserted, payload)
	return pgconn.NewCommandTag("INSERT 0 1"), nil
}

func TestRecordAuditEventUsesCallerTransactionAndAdvancesChain(t *testing.T) {
	ctx := context.Background()
	tx := &auditFakeTx{}
	entry := auditEntry{
		EntityType: "GOODS_RECEIPT",
		EntityID:   "receipt-1",
		ActorID:    "inspector-1",
		Action:     "GOODS_RECEIPT_INSPECTED",
		Details:    map[string]any{"version": int64(2)},
	}
	if err := recordAuditEvent(ctx, tx, entry); err != nil {
		t.Fatal(err)
	}
	if len(tx.inserted) != 1 {
		t.Fatalf("expected one outbox insert, got %d", len(tx.inserted))
	}
	var first map[string]any
	if err := json.Unmarshal(tx.inserted[0], &first); err != nil {
		t.Fatal(err)
	}
	firstData := first["data"].(map[string]any)
	if firstData["sequence"] != float64(1) || firstData["prev_entity_hash"] != auditZeroHash {
		t.Fatalf("unexpected first link: %+v", firstData)
	}

	tx.previous = tx.inserted[0]
	if err := recordAuditEvent(ctx, tx, entry); err != nil {
		t.Fatal(err)
	}
	var second map[string]any
	if err := json.Unmarshal(tx.inserted[1], &second); err != nil {
		t.Fatal(err)
	}
	secondData := second["data"].(map[string]any)
	if secondData["sequence"] != float64(2) || secondData["prev_entity_hash"] != firstData["current_entity_hash"] {
		t.Fatalf("chain did not continue: %+v", secondData)
	}

	tx.execErr = context.Canceled
	if err := recordAuditEvent(ctx, tx, entry); err == nil {
		t.Fatal("outbox insert failure must abort the caller transaction")
	}
}

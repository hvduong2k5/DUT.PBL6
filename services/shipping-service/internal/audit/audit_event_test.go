package audit_test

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
	"github.com/omamx/shipping-service/internal/audit"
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

func sampleEntry() audit.Entry {
	return audit.Entry{
		EntityType: "SHIPMENT",
		EntityID:   uuid.NewString(),
		ActorID:    "shipping-service",
		ActorRole:  "SERVICE",
		Action:     "SHIPMENT_STATUS_CHANGE",
		Outcome:    "SUCCESS",
		At:         time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC),
		Details: map[string]any{
			"recipient_name":   "Nguyen Van A",
			"phone_number":     "0909123456",
			"address":          "123 Secret Street",
			"email":            "customer@example.com",
			"pickup_address":   "456 Hidden Street",
			"carrier_code":     "GHN",
			"status":           "IN_TRANSIT",
			"revision":         4,
			"tracking_present": true,
		},
	}
}

func TestBuildMatchesSharedSchemaAndRedactsPII(t *testing.T) {
	entry := sampleEntry()
	event, err := audit.Build(entry, 3, audit.ZeroHash)
	if err != nil {
		t.Fatal(err)
	}
	validateAgainstSchema(t, event, loadSharedAuditSchema(t), "$")

	raw, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	for _, pii := range []string{"Nguyen Van A", "0909123456", "123 Secret Street", "customer@example.com", "456 Hidden Street"} {
		if strings.Contains(string(raw), pii) {
			t.Fatalf("audit payload must never carry PII %q: %s", pii, raw)
		}
	}
	data := event["data"].(map[string]any)
	after := data["after_state"].(map[string]any)
	if after["carrier_code"] != "GHN" || after["status"] != "IN_TRANSIT" || after["revision"] != 4 {
		t.Fatalf("non-PII fields lost: %v", after)
	}
	if !regexp.MustCompile("^[a-f0-9]{64}$").MatchString(data["current_entity_hash"].(string)) {
		t.Fatalf("invalid entity hash: %v", data["current_entity_hash"])
	}
	if event["subject"] != "entity:shipment:"+entry.EntityID {
		t.Fatalf("subject: %v", event["subject"])
	}
}

type fakeRow struct {
	payload []byte
	err     error
}

func (r fakeRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	*(dest[0].(*[]byte)) = r.payload
	return nil
}

type fakeExecutor struct {
	lastPayload []byte
	lastErr     error
	execErr     error
	statements  []string
	inserted    [][]byte
}

func (f *fakeExecutor) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	f.statements = append(f.statements, sql)
	return fakeRow{payload: f.lastPayload, err: f.lastErr}
}

func (f *fakeExecutor) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	f.statements = append(f.statements, sql)
	if f.execErr != nil {
		return pgconn.CommandTag{}, f.execErr
	}
	if raw, ok := args[6].([]byte); ok {
		f.inserted = append(f.inserted, append([]byte(nil), raw...))
	}
	return pgconn.NewCommandTag("INSERT 0 1"), nil
}

func decodeData(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var event map[string]any
	if err := json.Unmarshal(raw, &event); err != nil {
		t.Fatal(err)
	}
	return event["data"].(map[string]any)
}

func TestRecordContinuesThePerEntityHashChain(t *testing.T) {
	previousHash := strings.Repeat("b", 64)
	previous, _ := json.Marshal(map[string]any{"data": map[string]any{"sequence": 7, "current_entity_hash": previousHash}})
	exec := &fakeExecutor{lastPayload: previous}

	if err := audit.Record(context.Background(), exec, sampleEntry()); err != nil {
		t.Fatal(err)
	}
	if len(exec.inserted) != 1 {
		t.Fatalf("inserted: %d", len(exec.inserted))
	}
	data := decodeData(t, exec.inserted[0])
	if data["sequence"] != float64(8) || data["prev_entity_hash"] != previousHash {
		t.Fatalf("chain not continued: %v", data)
	}
}

func TestRecordStartsAtZeroHashWithoutHistory(t *testing.T) {
	exec := &fakeExecutor{lastErr: pgx.ErrNoRows}
	if err := audit.Record(context.Background(), exec, sampleEntry()); err != nil {
		t.Fatal(err)
	}
	if len(exec.inserted) != 1 {
		t.Fatalf("inserted: %d", len(exec.inserted))
	}
	data := decodeData(t, exec.inserted[0])
	if data["sequence"] != float64(1) || data["prev_entity_hash"] != audit.ZeroHash {
		t.Fatalf("chain not started: %v", data)
	}
}

func TestRecordPropagatesFailureSoTheCallerRollsBack(t *testing.T) {
	exec := &fakeExecutor{lastErr: pgx.ErrNoRows, execErr: context.DeadlineExceeded}
	err := audit.Record(context.Background(), exec, sampleEntry())
	if err != context.DeadlineExceeded {
		t.Fatalf("expected caller error, got %v", err)
	}
	if len(exec.inserted) != 0 {
		t.Fatalf("failed insert retained an event: %d", len(exec.inserted))
	}
	// The audit writer must never commit: persistence belongs to the caller's transaction.
	for _, statement := range exec.statements {
		if strings.Contains(strings.ToUpper(statement), "COMMIT") {
			t.Fatalf("audit writer issued a commit: %s", statement)
		}
	}
}

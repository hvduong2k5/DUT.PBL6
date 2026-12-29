package persistence

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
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

func TestAuditProjectionMatchesSharedSchemaAndRedactsPII(t *testing.T) {
	now := time.Now().UTC()
	event := auditProjection(
		"11111111-1111-4111-8111-111111111111",
		"22222222-2222-4222-8222-222222222222",
		"SealTask", "Packing complete", "SUCCESS",
		map[string]any{"state": "IN_PROGRESS", "version": int64(2)},
		map[string]any{
			"state":         "COMPLETED",
			"version":       int64(3),
			"assignee_name": "Nguyen Van A",
			"email":         "packer@example.com",
			"phone":         "0909123456",
			"address":       "123 Secret Street",
			"video_url":     "https://minio.local/private/file?signature=secret",
			"package_id":    "33333333-3333-4333-8333-333333333333",
			"weight_grams":  int64(3500),
		},
		int64(4),
		strings.Repeat("0", 64), strings.Repeat("a", 64),
		"request-1", now,
	)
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
	for _, pii := range []string{"Nguyen Van A", "packer@example.com", "0909123456", "123 Secret Street", "signature=secret"} {
		if strings.Contains(text, pii) {
			t.Fatalf("audit event leaked PII %q: %s", pii, text)
		}
	}
	data := roundTripped.(map[string]any)["data"].(map[string]any)
	if data["action"] != "SEAL_TASK" || data["actor_role"] != "STAFF" {
		t.Fatalf("unexpected projection: %+v", data)
	}
	after := data["after_state"].(map[string]any)
	if after["state"] != "COMPLETED" || after["weight_grams"] != float64(3500) {
		t.Fatalf("business fields were dropped: %+v", after)
	}
	if data["change_reason"] != "Packing complete" || data["requestId"] != "request-1" {
		t.Fatalf("evidence fields were dropped: %+v", data)
	}
}

func TestAuditActionVocabulary(t *testing.T) {
	cases := map[string]string{
		"SealTask":          "SEAL_TASK",
		"StartTask":         "START_TASK",
		"SetPickedQuantity": "SET_PICKED_QUANTITY",
		"ConfirmChecklist":  "CONFIRM_CHECKLIST",
		"MediaAccess":       "MEDIA_ACCESS",
		"AcceptTask":        "ACCEPT_TASK",
		"SLA_BREACHED":      "SLA_BREACHED",
		"CancelTask":        "CANCEL_TASK",
		"":                  "FULFILLMENT_AUDIT",
	}
	for input, want := range cases {
		if got := auditActionName(input); got != want {
			t.Fatalf("auditActionName(%q) = %q, want %q", input, got, want)
		}
	}
	if role := auditActorRole("service:fulfillment-service"); role != "SERVICE" {
		t.Fatalf("service actor role = %s", role)
	}
	if role := auditActorRole("11111111-1111-4111-8111-111111111111"); role != "STAFF" {
		t.Fatalf("staff actor role = %s", role)
	}
}

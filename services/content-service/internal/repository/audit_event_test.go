package repository

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hvduong2k5/DUT.PBL6/services/content-service/internal/domain"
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

func auditArticle() *domain.Article {
	return &domain.Article{ID: uuid.New(), Version: 3}
}

func auditRecord() domain.AuditEvent {
	return domain.AuditEvent{
		ID:         uuid.New(),
		RevisionID: uuid.New(),
		Action:     "publish",
		ActorID:    uuid.New(),
		Reason:     "INSPECTION_PASSED",
		CreatedAt:  time.Now().UTC(),
	}
}

func TestBuildAuditEventMatchesSharedSchemaAndRedactsPII(t *testing.T) {
	article := auditArticle()
	record := auditRecord()
	after := auditObject(map[string]any{
		"revision_id":     record.RevisionID.String(),
		"article_version": article.Version,
		"author_name":     "Nguyen Van A",
		"email":           "author@example.com",
		"phone":           "0909123456",
		"address":         "123 Secret Street",
		"media_url":       "https://minio.local/private/file?signature=secret",
		"status":          "PUBLISHED",
		"revision_number": int64(2),
		"word_count":      int64(120),
	})
	event := buildAuditEvent(record.ID.String(), article, record, 7, auditZeroHash, strings.Repeat("a", 64))

	// The production projection only exports the revision id and article version.
	event["data"].(map[string]any)["after_state"] = after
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
	for _, pii := range []string{"Nguyen Van A", "author@example.com", "0909123456", "123 Secret Street", "signature=secret"} {
		if strings.Contains(text, pii) {
			t.Fatalf("audit event leaked PII %q: %s", pii, text)
		}
	}
	data := event["data"].(map[string]any)
	if data["action"] != "ARTICLE_PUBLISH" || data["change_reason"] != "INSPECTION_PASSED" || data["entity_type"] != "CONTENT_ARTICLE" {
		t.Fatalf("unexpected projection: %+v", data)
	}
	if after["status"] != "PUBLISHED" || after["word_count"] != int64(120) {
		t.Fatalf("business fields were dropped: %+v", after)
	}
}

func TestAuditChainBindsPreviousHashAndState(t *testing.T) {
	at := time.Now().UTC()
	first := auditChainHash(auditZeroHash, "actor-1", "ARTICLE_PUBLISH", "entity-1", 1, at, map[string]any{"status": "PUBLISHED"})
	second := auditChainHash(first, "actor-1", "ARTICLE_HIDE", "entity-1", 2, at, map[string]any{"status": "HIDDEN"})
	if first == second {
		t.Fatal("chain hash did not advance")
	}
	if again := auditChainHash(first, "actor-1", "ARTICLE_HIDE", "entity-1", 2, at, map[string]any{"status": "HIDDEN"}); again != second {
		t.Fatal("chain hash is not deterministic")
	}
	if changed := auditChainHash(first, "actor-1", "ARTICLE_HIDE", "entity-1", 2, at, map[string]any{"status": "RESTORED"}); changed == second {
		t.Fatal("chain hash does not bind the exported state")
	}
}

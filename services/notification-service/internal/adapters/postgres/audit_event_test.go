package postgres

import (
	"encoding/json"
	"testing"
	"time"
)

func TestAuditPayloadEnvelope(t *testing.T) {
	raw, err := auditPayload("11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222", "order-service", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var env map[string]any
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatal(err)
	}
	if env["type"] != "vn.omama.audit.record.v1" || env["specversion"] != "1.0" {
		t.Fatalf("bad envelope: %v", env)
	}
	data := env["data"].(map[string]any)
	if len(data["current_entity_hash"].(string)) != 64 {
		t.Fatalf("bad hash: %v", data["current_entity_hash"])
	}
}

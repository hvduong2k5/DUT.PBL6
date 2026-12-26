package postgres

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"
)

// auditPayload renders the shared vn.omama.audit.record.v1 envelope
// (packages/events/schemas/audit/v1) for one accepted notification request.
func auditPayload(eventID, requestID, actor string, at time.Time) ([]byte, error) {
	prev := "0000000000000000000000000000000000000000000000000000000000000000"
	sum := sha256.Sum256([]byte(prev + actor + "REQUEST_ACCEPTED" + requestID + at.UTC().Format(time.RFC3339Nano)))
	return json.Marshal(map[string]any{
		"specversion":     "1.0",
		"id":              eventID,
		"source":          "https://omama.vn/services/notification-service",
		"type":            "vn.omama.audit.record.v1",
		"subject":         "entity:notification_request:" + requestID,
		"time":            at.UTC().Format(time.RFC3339Nano),
		"datacontenttype": "application/json",
		"traceparent":     fmt.Sprintf("00-%s-%s-01", hex.EncodeToString([]byte(eventID))[:32], hex.EncodeToString([]byte(requestID))[:16]),
		"data": map[string]any{
			"actor_id":            actor,
			"actor_role":          "SERVICE",
			"ip_address":          "",
			"action":              "REQUEST_ACCEPTED",
			"entity_type":         "NOTIFICATION_REQUEST",
			"entity_id":           requestID,
			"before_state":        map[string]any{},
			"after_state":         map[string]any{"status": "WAITING_CONTEXT"},
			"outcome":             "SUCCESS",
			"prev_entity_hash":    prev,
			"current_entity_hash": hex.EncodeToString(sum[:]),
		},
	})
}

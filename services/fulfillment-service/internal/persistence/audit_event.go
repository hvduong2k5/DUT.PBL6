package persistence

// Shared AuditRecordEvent projection for Fulfillment.
//
// The local fulfillment.audit_entries HMAC chain is authoritative and is left
// untouched. This projection only shapes the copy that is published to
// audit.events.v1: free-form personal data and URLs are dropped, and the action
// is normalized to the UPPER_SNAKE vocabulary used by the other producers.

import (
	"encoding/json"
	"strings"
	"time"

	d "github.com/omamx/fulfillment-service/internal/domain"
)

const auditEventType = "vn.omama.audit.record.v1"

var auditPIIKeys = map[string]bool{
	"email": true, "mail": true, "phone": true, "phonenumber": true, "fullname": true,
	"name": true, "address": true, "subject": true, "idpsubject": true, "password": true,
	"token": true, "accesstoken": true, "refreshtoken": true, "secret": true,
	"signedurl": true, "url": true, "ipaddress": true, "ip": true,
	"contact": true, "contactname": true,
}

// redactAuditValue keeps identifiers, enums and counts while dropping personal
// data from the exported projection.
func redactAuditValue(value any, depth int) any {
	if value == nil || depth > 4 {
		return nil
	}
	switch v := value.(type) {
	case string:
		if strings.TrimSpace(v) == "" || strings.Contains(v, "@") {
			return nil
		}
		return v
	case bool, float64, float32, int, int32, int64, uint, uint32, uint64, json.Number:
		return v
	case map[string]any:
		out := map[string]any{}
		for key, item := range v {
			normalized := strings.NewReplacer("_", "", "-", "").Replace(strings.ToLower(key))
			if auditPIIKeys[normalized] || strings.HasSuffix(normalized, "name") ||
				strings.HasSuffix(normalized, "email") || strings.HasSuffix(normalized, "phone") ||
				strings.HasSuffix(normalized, "address") || strings.HasSuffix(normalized, "url") {
				continue
			}
			if sanitized := redactAuditValue(item, depth+1); sanitized != nil {
				out[key] = sanitized
			}
		}
		if len(out) == 0 {
			return nil
		}
		return out
	case []any:
		out := []any{}
		for _, item := range v {
			if sanitized := redactAuditValue(item, depth+1); sanitized != nil {
				out = append(out, sanitized)
			}
		}
		if len(out) == 0 {
			return nil
		}
		return out
	default:
		raw, err := json.Marshal(value)
		if err != nil {
			return nil
		}
		var decoded any
		if json.Unmarshal(raw, &decoded) != nil {
			return nil
		}
		return redactAuditValue(decoded, depth+1)
	}
}

func auditObject(value any) map[string]any {
	switch v := redactAuditValue(value, 0).(type) {
	case map[string]any:
		return v
	case nil:
		return map[string]any{}
	default:
		return map[string]any{"value": v}
	}
}

// auditActionName converts camel-case operation names (SealTask,
// SLA_BREACHED) into one UPPER_SNAKE vocabulary.
func auditActionName(action string) string {
	var out strings.Builder
	for index, char := range strings.TrimSpace(action) {
		switch {
		case char == '.' || char == '-' || char == ' ':
			out.WriteByte('_')
		case char == '_':
			out.WriteByte('_')
		case char >= 'A' && char <= 'Z':
			if index > 0 {
				previous := rune(action[index-1])
				if previous >= 'a' && previous <= 'z' {
					out.WriteByte('_')
				}
			}
			out.WriteRune(char)
		default:
			out.WriteRune(char - 'a' + 'A')
		}
	}
	normalized := out.String()
	if normalized == "" {
		return "FULFILLMENT_AUDIT"
	}
	return normalized
}

func auditActorRole(actor string) string {
	if strings.HasPrefix(actor, "service:") {
		return "SERVICE"
	}
	return "STAFF"
}

// auditProjection builds the audit.events.v1 envelope for one local audit row.
func auditProjection(entity, actor, action, reason, outcome string, before, after any,
	sequence int64, previous, current, requestID string, now time.Time) d.Event {
	data := map[string]any{
		"actor_id":            actor,
		"actor_role":          auditActorRole(actor),
		"ip_address":          "",
		"action":              auditActionName(action),
		"entity_type":         "FULFILLMENT_ORDER",
		"entity_id":           entity,
		"before_state":        auditObject(before),
		"after_state":         auditObject(after),
		"outcome":             outcome,
		"sequence":            sequence,
		"prev_entity_hash":    previous,
		"current_entity_hash": current,
	}
	if strings.TrimSpace(reason) != "" {
		data["change_reason"] = reason
	}
	if requestID != "" {
		data["requestId"] = requestID
	}
	event := d.NewEvent(auditEventType, entity, now, data)
	event.Subject = "entity:fulfillment:" + entity
	return event
}

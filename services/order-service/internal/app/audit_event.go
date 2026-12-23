package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Shared AuditRecordEvent contract (packages/events/schemas/audit/v1).
const auditEventType = "vn.omama.audit.record.v1"
const auditEventTopic = "audit.events.v1"
const zeroHash = "0000000000000000000000000000000000000000000000000000000000000000"

var auditPIIKeys = map[string]bool{
	"email": true, "mail": true, "phone": true, "phonenumber": true, "fullname": true,
	"name": true, "address": true, "subject": true, "idpsubject": true, "password": true,
	"token": true, "accesstoken": true, "refreshtoken": true, "secret": true,
	"signedurl": true, "url": true, "ipaddress": true, "ip": true,
}

// redactAuditValue keeps identifiers, enums, counts and reason codes while
// dropping personal data from the exported audit projection.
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
	case bool, float64, int, int64, json.Number:
		return v
	case map[string]any:
		out := map[string]any{}
		for key, item := range v {
			normalized := strings.NewReplacer("_", "", "-", "").Replace(strings.ToLower(key))
			if auditPIIKeys[normalized] {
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
		return nil
	}
}

func normalizeAuditOutcome(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "DENIED":
		return "DENIED"
	case "FAILURE", "FAILED", "ERROR":
		return "FAILED"
	default:
		return "SUCCESS"
	}
}

func auditTraceparent() string {
	trace := make([]byte, 16)
	span := make([]byte, 8)
	_, _ = rand.Read(trace)
	_, _ = rand.Read(span)
	return "00-" + hex.EncodeToString(trace) + "-" + hex.EncodeToString(span) + "-01"
}

// buildAuditEvent renders the CloudEvents envelope for one audit record.
// entityType/entityID identify the audited aggregate; details are redacted.
func buildAuditEvent(id uuid.UUID, entityType, entityID, actor, action string, details any,
	sequence int64, prevHash, currentHash string, at time.Time) map[string]any {
	actorRole := "STAFF"
	if _, err := uuid.Parse(actor); err != nil {
		actorRole = "SERVICE"
	}
	reason := ""
	outcome := "SUCCESS"
	if m, ok := details.(map[string]any); ok {
		if value, ok := m["reason"].(string); ok {
			reason = value
		}
		if value, ok := m["reason_code"].(string); ok && reason == "" {
			reason = value
		}
		if value, ok := m["outcome"].(string); ok {
			outcome = normalizeAuditOutcome(value)
		}
	}
	data := map[string]any{
		"actor_id":            actor,
		"actor_role":          actorRole,
		"ip_address":          "",
		"action":              action,
		"entity_type":         entityType,
		"entity_id":           entityID,
		"before_state":        map[string]any{},
		"after_state":         map[string]any{},
		"outcome":             outcome,
		"sequence":            sequence,
		"prev_entity_hash":    prevHash,
		"current_entity_hash": currentHash,
	}
	if redacted, ok := redactAuditValue(details, 0).(map[string]any); ok {
		data["after_state"] = redacted
	}
	if reason != "" {
		data["change_reason"] = reason
	}
	return map[string]any{
		"specversion":     "1.0",
		"id":              id.String(),
		"source":          "https://omama.vn/services/order-service",
		"type":            auditEventType,
		"subject":         "entity:" + strings.ToLower(entityType) + ":" + entityID,
		"time":            at.UTC().Format(time.RFC3339Nano),
		"datacontenttype": "application/json",
		"traceparent":     auditTraceparent(),
		"data":            data,
	}
}

func auditChainHash(prev, actor, action, entityID string, at time.Time, details any) string {
	canonical, _ := json.Marshal(details)
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%s|%s|%s|%s", prev, actor, action, entityID, at.UTC().Format(time.RFC3339Nano), canonical)))
	return hex.EncodeToString(sum[:])
}

// emitAuditEvent appends the shared audit event to the legacy outbox inside the
// caller's transaction. The local audit_records HMAC chain is left untouched.
func (s *Service) emitAuditEvent(ctx context.Context, tx pgx.Tx, auditID uuid.UUID, orderID, actor, action string, details json.RawMessage, at time.Time) error {
	entityID, entityType := orderID, "ORDER"
	if entityID == "" {
		entityID, entityType = auditID.String(), "AUDIT"
	}
	aggregateID, err := uuid.Parse(entityID)
	if err != nil {
		aggregateID, entityID, entityType = auditID, auditID.String(), "AUDIT"
	}
	var decoded any
	if err = json.Unmarshal(details, &decoded); err != nil {
		return err
	}

	prevHash, sequence := zeroHash, int64(1)
	var last []byte
	err = tx.QueryRow(ctx, `SELECT payload FROM outbox WHERE aggregate_type='AUDIT' AND aggregate_id=$1 ORDER BY version DESC LIMIT 1`, aggregateID).Scan(&last)
	if err == nil {
		var previous struct {
			Data struct {
				Sequence          int64  `json:"sequence"`
				CurrentEntityHash string `json:"current_entity_hash"`
			} `json:"data"`
		}
		if json.Unmarshal(last, &previous) == nil && previous.Data.CurrentEntityHash != "" {
			prevHash = previous.Data.CurrentEntityHash
			sequence = previous.Data.Sequence + 1
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}

	currentHash := auditChainHash(prevHash, actor, action, entityID, at, decoded)
	event := buildAuditEvent(auditID, entityType, entityID, actor, action, decoded, sequence, prevHash, currentHash, at)
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO outbox(id,aggregate_id,aggregate_type,version,ordinal,event_type,topic,payload)
		VALUES($1,$2,'AUDIT',$3,0,$4,$5,$6)`, auditID, aggregateID, sequence, auditEventType, auditEventTopic, payload)
	return err
}

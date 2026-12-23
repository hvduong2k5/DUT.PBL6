package postgres

import (
	"context"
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

// Shared AuditRecordEvent contract: packages/events/schemas/audit/v1.
const auditRecordEventType = "vn.omama.audit.record.v1"
const auditRecordTopic = "audit.events.v1"
const zeroAuditRecordHash = "0000000000000000000000000000000000000000000000000000000000000000"

var auditRecordPIIKeys = map[string]bool{
	"email": true, "mail": true, "phone": true, "phonenumber": true, "fullname": true,
	"name": true, "address": true, "subject": true, "idpsubject": true, "password": true,
	"token": true, "accesstoken": true, "refreshtoken": true, "secret": true,
	"signedurl": true, "url": true, "ipaddress": true, "ip": true, "customernote": true,
}

// redactAuditRecordValue keeps identifiers, statuses, enums and reason codes but
// drops personal data from the audit projection exported to the Audit Plane.
func redactAuditRecordValue(value any, depth int) any {
	if value == nil || depth > 4 {
		return nil
	}
	switch v := value.(type) {
	case string:
		if strings.TrimSpace(v) == "" || strings.Contains(v, "@") {
			return nil
		}
		return v
	case bool, float64, int64:
		return v
	case map[string]any:
		out := map[string]any{}
		for key, item := range v {
			normalized := strings.NewReplacer("_", "", "-", "").Replace(strings.ToLower(key))
			if auditRecordPIIKeys[normalized] {
				continue
			}
			if sanitized := redactAuditRecordValue(item, depth+1); sanitized != nil {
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
			if sanitized := redactAuditRecordValue(item, depth+1); sanitized != nil {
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

func auditRecordHash(prev, actor, action, entity string, at time.Time, details any) string {
	canonical, _ := json.Marshal(details)
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%s|%s|%s|%s",
		prev, actor, action, entity, at.UTC().Format(time.RFC3339Nano), canonical)))
	return hex.EncodeToString(sum[:])
}

func auditRecordTraceparent(id uuid.UUID) string {
	sum := sha256.Sum256([]byte(id.String()))
	hexed := hex.EncodeToString(sum[:])
	return "00-" + hexed[:32] + "-" + hexed[32:48] + "-01"
}

// appendAuditOutbox mirrors one committed audit_logs row into the shared
// audit.events.v1 event inside the caller's transaction. Keeping both writes in
// one transaction means a rolled-back business change never emits an audit event.
func appendAuditOutbox(ctx context.Context, tx pgx.Tx, auditID uuid.UUID) error {
	var actor *uuid.UUID
	var action, resourceType, resourceID, reason, requestID string
	var beforeState, afterState []byte
	var createdAt time.Time
	err := tx.QueryRow(ctx, `
		SELECT actor_id, action, resource_type, resource_id, COALESCE(reason,''),
		       COALESCE(before_state,'{}'::jsonb), COALESCE(after_state,'{}'::jsonb),
		       COALESCE(request_id,''), created_at
		FROM audit_logs WHERE id=$1`, auditID).
		Scan(&actor, &action, &resourceType, &resourceID, &reason, &beforeState, &afterState, &requestID, &createdAt)
	if err != nil {
		return fmt.Errorf("read audit log for outbox: %w", err)
	}

	entityID := strings.TrimSpace(resourceID)
	if entityID == "" {
		entityID = auditID.String()
	}
	aggregateID, parseErr := uuid.Parse(entityID)
	if parseErr != nil {
		aggregateID = auditID
	}

	prevHash, sequence := zeroAuditRecordHash, int64(1)
	var last []byte
	err = tx.QueryRow(ctx, `
		SELECT payload FROM outbox_events
		WHERE aggregate_type='AUDIT' AND aggregate_id=$1
		ORDER BY created_at DESC LIMIT 1`, entityID).Scan(&last)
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
		return fmt.Errorf("read previous audit outbox: %w", err)
	}

	var before, after any
	_ = json.Unmarshal(beforeState, &before)
	_ = json.Unmarshal(afterState, &after)
	before = redactAuditRecordValue(before, 0)
	after = redactAuditRecordValue(after, 0)
	currentHash := auditRecordHash(prevHash, actorString(actor), action, entityID, createdAt, after)

	actorID := actorString(actor)
	actorRole := "SYSTEM"
	if actor != nil {
		actorRole = "STAFF"
	}
	data := map[string]any{
		"actor_id":            actorID,
		"actor_role":          actorRole,
		"ip_address":          "",
		"action":              action,
		"entity_type":         resourceType,
		"entity_id":           entityID,
		"before_state":        before,
		"after_state":         after,
		"outcome":             "SUCCESS",
		"sequence":            sequence,
		"prev_entity_hash":    prevHash,
		"current_entity_hash": currentHash,
	}
	if reason != "" && !strings.Contains(reason, "@") {
		data["change_reason"] = reason
	}
	if requestID != "" {
		data["requestId"] = requestID
	}
	event := map[string]any{
		"specversion":     "1.0",
		"id":              auditID.String(),
		"source":          "urn:omama:care-service",
		"type":            auditRecordEventType,
		"subject":         "entity:" + strings.ToLower(resourceType) + ":" + entityID,
		"time":            createdAt.UTC().Format(time.RFC3339Nano),
		"datacontenttype": "application/json",
		"traceparent":     auditRecordTraceparent(auditID),
		"data":            data,
	}
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	return insertOutbox(ctx, tx, aggregateID, "AUDIT", auditRecordEventType, auditRecordTopic, entityID, payload)
}

func actorString(actor *uuid.UUID) string {
	if actor == nil {
		return "SYSTEM"
	}
	return actor.String()
}

// auditLog writes one local audit_logs row and its shared audit event in the
// caller's transaction. The first argument after the query must be the audit UUID.
func auditLog(ctx context.Context, tx pgx.Tx, query string, args ...any) error {
	auditID, ok := args[0].(uuid.UUID)
	if !ok {
		return fmt.Errorf("audit log id must be a UUID, got %T", args[0])
	}
	if _, err := tx.Exec(ctx, query, args...); err != nil {
		return err
	}
	return appendAuditOutbox(ctx, tx, auditID)
}

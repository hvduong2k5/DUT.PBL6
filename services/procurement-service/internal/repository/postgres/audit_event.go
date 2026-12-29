package postgres

// Shared AuditRecordEvent producer for Procurement.
//
// Sensitive Procurement commands already run inside one PostgreSQL
// transaction (purchase order lifecycle, receipt inspection, supplier price
// versions). This file appends vn.omama.audit.record.v1 to the existing
// goods_received_outbox in that same transaction, so a rolled-back command can
// never leave an audit event behind. The outbox worker publishes the row to
// audit.events.v1 by its topic column; GoodsReceivedEvent rows keep their own
// topic untouched.

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	// AuditEventType is the shared AuditRecordEvent contract type.
	AuditEventType = "vn.omama.audit.record.v1"
	// AuditEventTopic is the Audit Plane ingress topic.
	AuditEventTopic = "audit.events.v1"
	// AuditEventSource identifies this producer in the CloudEvents envelope.
	AuditEventSource = "https://omama.vn/services/procurement-service"
	auditZeroHash    = "0000000000000000000000000000000000000000000000000000000000000000"
)

// auditEntry is one sensitive Procurement operation exported to the Audit
// Plane. Details must only carry identifiers, enums, counts and reason codes;
// supplier/customer contact data is never exported.
type auditEntry struct {
	EntityType string
	EntityID   string
	ActorID    string
	ActorRole  string
	Action     string
	Outcome    string
	Reason     string
	Details    map[string]any
	At         time.Time
}

var auditPIIKeys = map[string]bool{
	"email": true, "mail": true, "phone": true, "phonenumber": true, "fullname": true,
	"name": true, "address": true, "subject": true, "idpsubject": true, "password": true,
	"token": true, "accesstoken": true, "refreshtoken": true, "secret": true,
	"signedurl": true, "url": true, "ipaddress": true, "ip": true,
	"contact": true, "contactname": true, "legalidentifier": true,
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
	case bool, float64, float32, int, int32, int64, uint, uint32, uint64, json.Number:
		return v
	case map[string]any:
		out := map[string]any{}
		for key, item := range v {
			normalized := strings.NewReplacer("_", "", "-", "").Replace(strings.ToLower(key))
			if auditPIIKeys[normalized] || strings.HasSuffix(normalized, "name") ||
				strings.HasSuffix(normalized, "email") || strings.HasSuffix(normalized, "phone") ||
				strings.HasSuffix(normalized, "address") {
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

func auditChainHash(prev, actor, action, entityID string, sequence int64, at time.Time, after map[string]any) string {
	canonical, _ := json.Marshal(after)
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%s|%s|%d|%s|%s",
		prev, actor, action, entityID, sequence, at.UTC().Format(time.RFC3339Nano), canonical)))
	return hex.EncodeToString(sum[:])
}

// buildAuditEvent renders the CloudEvents envelope for one audit record.
func buildAuditEvent(id uuid.UUID, entry auditEntry, sequence int64, prevHash, currentHash string) map[string]any {
	if entry.EntityType == "" {
		entry.EntityType = "PROCUREMENT"
	}
	if entry.ActorRole == "" {
		if _, err := uuid.Parse(entry.ActorID); err == nil {
			entry.ActorRole = "STAFF"
		} else {
			entry.ActorRole = "SERVICE"
		}
	}
	if entry.Outcome == "" {
		entry.Outcome = "SUCCESS"
	}
	after := map[string]any{}
	if redacted, ok := redactAuditValue(entry.Details, 0).(map[string]any); ok {
		after = redacted
	}
	data := map[string]any{
		"actor_id":            entry.ActorID,
		"actor_role":          entry.ActorRole,
		"ip_address":          "",
		"action":              entry.Action,
		"entity_type":         entry.EntityType,
		"entity_id":           entry.EntityID,
		"before_state":        map[string]any{},
		"after_state":         after,
		"outcome":             normalizeAuditOutcome(entry.Outcome),
		"sequence":            sequence,
		"prev_entity_hash":    prevHash,
		"current_entity_hash": currentHash,
	}
	if entry.Reason != "" {
		data["change_reason"] = entry.Reason
	}
	at := entry.At.UTC()
	return map[string]any{
		"specversion":     "1.0",
		"id":              id.String(),
		"source":          AuditEventSource,
		"type":            AuditEventType,
		"subject":         "entity:" + strings.ToLower(entry.EntityType) + ":" + entry.EntityID,
		"time":            at.Format(time.RFC3339Nano),
		"datacontenttype": "application/json",
		"traceparent":     auditTraceparent(),
		"data":            data,
	}
}

const lastAuditEventQuery = `SELECT payload FROM goods_received_outbox
	WHERE topic=$1 AND message_key=$2 ORDER BY created_at DESC, event_id DESC LIMIT 1`

const insertAuditEventQuery = `INSERT INTO goods_received_outbox (event_id,topic,message_key,payload)
	VALUES ($1,$2,$3,$4)`

// recordAuditEvent appends one AuditRecordEvent for entry.EntityID to the
// Procurement transactional outbox using tx. The row shares the caller's
// transaction, so any later failure rolls it back with the business change.
// A per-entity SHA-256 chain continues from the previous audit event, if any.
func recordAuditEvent(ctx context.Context, tx pgx.Tx, entry auditEntry) error {
	if tx == nil {
		return fmt.Errorf("procurement audit: nil transaction")
	}
	if entry.EntityID == "" || entry.Action == "" {
		return fmt.Errorf("procurement audit: entity id and action are required")
	}
	if entry.At.IsZero() {
		entry.At = time.Now().UTC()
	}
	id := uuid.New()
	prevHash, sequence := auditZeroHash, int64(1)
	var last []byte
	err := tx.QueryRow(ctx, lastAuditEventQuery, AuditEventTopic, entry.EntityID).Scan(&last)
	switch {
	case err == nil:
		var previous struct {
			Data struct {
				Sequence          int64  `json:"sequence"`
				CurrentEntityHash string `json:"current_entity_hash"`
			} `json:"data"`
		}
		if json.Unmarshal(last, &previous) == nil && previous.Data.CurrentEntityHash != "" {
			prevHash, sequence = previous.Data.CurrentEntityHash, previous.Data.Sequence+1
		}
	case err == pgx.ErrNoRows:
	default:
		return err
	}
	after := map[string]any{}
	if redacted, ok := redactAuditValue(entry.Details, 0).(map[string]any); ok {
		after = redacted
	}
	currentHash := auditChainHash(prevHash, entry.ActorID, entry.Action, entry.EntityID, sequence, entry.At, after)
	payload, err := json.Marshal(buildAuditEvent(id, entry, sequence, prevHash, currentHash))
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, insertAuditEventQuery, id.String(), AuditEventTopic, entry.EntityID, payload)
	return err
}

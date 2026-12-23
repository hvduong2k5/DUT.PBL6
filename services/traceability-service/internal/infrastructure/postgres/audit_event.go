package postgres

// Shared AuditRecordEvent producer for Traceability.
//
// Every sensitive command already writes local audit_entries inside its
// PostgreSQL transaction. appendAuditEvent additionally appends
// vn.omama.audit.record.v1 to the existing outbox_events in the same
// transaction, so the Audit Plane receives the same evidence and a rollback
// removes both rows. Local audit_entries and their append-only triggers are
// untouched. The outbox relay publishes the row to audit.events.v1 by topic.

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/hvduong2k5/DUT.PBL6/services/traceability-service/internal/domain"
	"github.com/jackc/pgx/v5"
)

const (
	// AuditEventType is the shared AuditRecordEvent contract type.
	AuditEventType = "vn.omama.audit.record.v1"
	// AuditEventTopic is the Audit Plane ingress topic.
	AuditEventTopic  = "audit.events.v1"
	auditEventSource = "https://omama.vn/services/traceability-service"
	auditZeroHash    = "0000000000000000000000000000000000000000000000000000000000000000"
)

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

func auditVersion(value any) (int64, bool) {
	switch v := value.(type) {
	case int64:
		return v, true
	case int:
		return int64(v), true
	case float64:
		return int64(v), v == float64(int64(v))
	case map[string]int64:
		version, ok := v["version"]
		return version, ok
	case map[string]any:
		version, ok := v["version"]
		if !ok {
			return 0, false
		}
		return auditVersion(version)
	}
	return 0, false
}

// auditAggregateVersion keeps the per-profile outbox ordering positive. Audit
// shares outbox_events with business events but never reuses their event type,
// so the (profile_id, aggregate_version, event_type) unique key still holds.
func auditAggregateVersion(before, after any) int64 {
	if version, ok := auditVersion(after); ok && version > 0 {
		return version
	}
	if version, ok := auditVersion(before); ok && version >= 0 {
		return version + 1
	}
	return 1
}

func auditActionName(action string) string {
	normalized := strings.ToUpper(strings.NewReplacer(".", "_", "-", "_", " ", "_").Replace(strings.TrimSpace(action)))
	if normalized == "" {
		return "TRACEABILITY_AUDIT"
	}
	return normalized
}

func auditTraceparent(existing string) string {
	if domain.ValidTraceParent(existing) {
		return existing
	}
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
func buildAuditEvent(eventID string, meta domain.CommandMetadata, id string, revision int, action string, beforeState, afterState map[string]any, sequence int64, prevHash, currentHash string, now time.Time) map[string]any {
	normalizedAction := auditActionName(action)
	actorRole := "SERVICE"
	if domain.ValidUUID(meta.PrincipalID) {
		actorRole = "STAFF"
	}
	data := map[string]any{
		"actor_id":            meta.PrincipalID,
		"actor_role":          actorRole,
		"ip_address":          "",
		"action":              normalizedAction,
		"entity_type":         "TRACEABILITY_PROFILE",
		"entity_id":           id,
		"before_state":        beforeState,
		"after_state":         afterState,
		"outcome":             "SUCCESS",
		"sequence":            sequence,
		"prev_entity_hash":    prevHash,
		"current_entity_hash": currentHash,
	}
	if revision > 0 {
		data["revision_number"] = revision
	}
	if meta.RequestID != "" {
		data["requestId"] = meta.RequestID
	}
	return map[string]any{
		"specversion":     "1.0",
		"id":              eventID,
		"source":          auditEventSource,
		"type":            AuditEventType,
		"subject":         "entity:traceability_profile:" + id,
		"time":            now.UTC().Format(time.RFC3339Nano),
		"datacontenttype": "application/json",
		"traceparent":     auditTraceparent(meta.TraceParent),
		"data":            data,
	}
}

// appendAuditEvent writes one AuditRecordEvent into outbox_events using tx.
func (s *Profiles) appendAuditEvent(ctx context.Context, tx pgx.Tx, meta domain.CommandMetadata, id string, revision int, action string, before, after any, now time.Time, why string) error {
	if tx == nil || !domain.ValidUUID(id) {
		return ErrInvalidCommand
	}
	// Operational kill switch (default on). Only outbox-mechanics tests that
	// assert business-only stream contents turn it off; audit has dedicated
	// tests in audit_event_test.go.
	if os.Getenv("TRACEABILITY_AUDIT_EXPORT") == "false" {
		return nil
	}
	eventID, err := s.ID()
	if err != nil {
		return err
	}
	prevHash, sequence := auditZeroHash, int64(1)
	var last []byte
	err = tx.QueryRow(ctx, `SELECT payload FROM outbox_events
		WHERE event_type=$1 AND profile_id=$2
		ORDER BY aggregate_version DESC, created_at DESC, id DESC LIMIT 1`, AuditEventType, id).Scan(&last)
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
	afterState := auditObject(after)
	beforeState := auditObject(before)
	currentHash := auditChainHash(prevHash, meta.PrincipalID, auditActionName(action), id, sequence, now, afterState)
	event := buildAuditEvent(eventID, meta, id, revision, action, beforeState, afterState, sequence, prevHash, currentHash, now)
	if why != "" {
		event["data"].(map[string]any)["change_reason"] = why
	}
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO outbox_events(id,profile_id,aggregate_version,event_type,topic,partition_key,payload,created_at,retry_at)
		VALUES($1,$2,$3,$4,$5,$2::uuid::text,$6,$7,$7)`,
		eventID, id, auditAggregateVersion(before, after), AuditEventType, AuditEventTopic, payload, now)
	return err
}

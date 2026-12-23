// Package audit appends shared AuditRecordEvents to the promotion transactional
// outbox. It never replaces the service's own promotion_admin_audit or loyalty
// ledger tables.
package audit

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Shared AuditRecordEvent contract (packages/events/schemas/audit/v1).
const (
	EventType   = "vn.omama.audit.record.v1"
	Topic       = "audit.events.v1"
	Aggregate   = "audit"
	ZeroHash    = "0000000000000000000000000000000000000000000000000000000000000000"
	EventSource = "https://omama.vn/services/promotion-service"
)

// Entry is one sensitive promotion operation exported to the Audit Plane.
// Details must only carry identifiers, enums, counts and reason codes.
type Entry struct {
	ID           string
	EntityType   string
	EntityID     string
	ActorID      string
	ActorRole    string
	IPAddress    string
	Action       string
	Outcome      string
	ChangeReason string
	RequestID    string
	Details      map[string]any
	At           time.Time
}

// newRandomID returns a random UUIDv4-shaped identifier without a dependency.
func newRandomID() string {
	raw := make([]byte, 16)
	_, _ = rand.Read(raw)
	raw[6] = raw[6]&0x0f | 0x40
	raw[8] = raw[8]&0x3f | 0x80
	encoded := hex.EncodeToString(raw)
	return encoded[0:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" + encoded[16:20] + "-" + encoded[20:32]
}

// Executor is satisfied by pgx.Tx, so audit rows are written in the caller's
// business transaction and roll back with it.
type Executor interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

var piiKeys = map[string]bool{
	"email": true, "mail": true, "phone": true, "phonenumber": true, "fullname": true,
	"name": true, "address": true, "subject": true, "idpsubject": true, "password": true,
	"token": true, "accesstoken": true, "refreshtoken": true, "secret": true,
	"signedurl": true, "url": true, "ipaddress": true, "ip": true, "recipient": true,
	"customer": true, "contact": true, "dateofbirth": true, "avatarurl": true,
	"consentreferenceid": true, "preferences": true,
}

// Redact keeps identifiers, enums and counts while dropping personal data.
func Redact(value any, depth int) any {
	if value == nil || depth > 4 {
		return nil
	}
	switch v := value.(type) {
	case string:
		if strings.TrimSpace(v) == "" || strings.Contains(v, "@") {
			return nil
		}
		return v
	case bool, float64, int, int32, int64, json.Number:
		return v
	case map[string]any:
		out := map[string]any{}
		for key, item := range v {
			normalized := strings.NewReplacer("_", "", "-", "").Replace(strings.ToLower(key))
			if piiKeys[normalized] || strings.HasSuffix(normalized, "name") ||
				strings.HasSuffix(normalized, "email") || strings.HasSuffix(normalized, "phone") ||
				strings.HasSuffix(normalized, "address") {
				continue
			}
			if sanitized := Redact(item, depth+1); sanitized != nil {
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
			if sanitized := Redact(item, depth+1); sanitized != nil {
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
		return Redact(decoded, depth+1)
	}
}

func traceparent() string {
	trace, span := make([]byte, 16), make([]byte, 8)
	_, _ = rand.Read(trace)
	_, _ = rand.Read(span)
	return "00-" + hex.EncodeToString(trace) + "-" + hex.EncodeToString(span) + "-01"
}

func chainHash(prev string, sequence int64, entry Entry, after map[string]any) string {
	canonical, _ := json.Marshal(after)
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%s|%s|%d|%s",
		prev, entry.ActorID, entry.Action, entry.EntityID, sequence, canonical)))
	return hex.EncodeToString(sum[:])
}

// Build renders the CloudEvents envelope for one audit record.
func Build(entry Entry, sequence int64, prevHash string) (map[string]any, error) {
	if entry.EntityType == "" || entry.EntityID == "" || entry.Action == "" {
		return nil, fmt.Errorf("audit: entity type, entity id and action are required")
	}
	if entry.ID == "" {
		entry.ID = newRandomID()
	}
	if entry.At.IsZero() {
		entry.At = time.Now().UTC()
	}
	if entry.ActorRole == "" {
		entry.ActorRole = "SERVICE"
	}
	if entry.Outcome == "" {
		entry.Outcome = "SUCCESS"
	}
	if prevHash == "" {
		prevHash = ZeroHash
	}
	if sequence < 1 {
		sequence = 1
	}
	after := map[string]any{}
	if redacted, ok := Redact(entry.Details, 0).(map[string]any); ok {
		after = redacted
	}
	data := map[string]any{
		"actor_id":            entry.ActorID,
		"actor_role":          entry.ActorRole,
		"ip_address":          entry.IPAddress,
		"action":              entry.Action,
		"entity_type":         entry.EntityType,
		"entity_id":           entry.EntityID,
		"before_state":        map[string]any{},
		"after_state":         after,
		"outcome":             entry.Outcome,
		"sequence":            sequence,
		"prev_entity_hash":    prevHash,
		"current_entity_hash": chainHash(prevHash, sequence, entry, after),
	}
	if entry.ChangeReason != "" {
		data["change_reason"] = entry.ChangeReason
	}
	if entry.RequestID != "" {
		data["requestId"] = entry.RequestID
	}
	at := entry.At.UTC()
	return map[string]any{
		"specversion":     "1.0",
		"id":              entry.ID,
		"source":          EventSource,
		"type":            EventType,
		"subject":         "entity:" + strings.ToLower(entry.EntityType) + ":" + entry.EntityID,
		"time":            at.Format(time.RFC3339Nano),
		"datacontenttype": "application/json",
		"traceparent":     traceparent(),
		"data":            data,
	}, nil
}

const lastAuditQuery = `SELECT payload FROM outbox_events
	WHERE aggregate_type=$1 AND aggregate_id=$2 ORDER BY occurred_at DESC, id DESC LIMIT 1`

const insertAuditQuery = `INSERT INTO outbox_events
	(id,aggregate_type,aggregate_id,event_type,event_version,payload,occurred_at,topic,partition_key)
	VALUES($1,$2,$3,$4,1,$5,$6,$7,$3)`

// Record appends one audit event for entry.EntityID to the outbox using exec.
// The per-entity SHA-256 chain continues from the previous exported event.
func Record(ctx context.Context, exec Executor, entry Entry) error {
	if exec == nil {
		return fmt.Errorf("audit: nil executor")
	}
	if entry.ID == "" {
		entry.ID = newRandomID()
	}
	if entry.At.IsZero() {
		entry.At = time.Now().UTC()
	}
	prevHash, sequence := ZeroHash, int64(1)
	var last []byte
	err := exec.QueryRow(ctx, lastAuditQuery, Aggregate, entry.EntityID).Scan(&last)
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
	event, err := Build(entry, sequence, prevHash)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	_, err = exec.Exec(ctx, insertAuditQuery,
		entry.ID, entry.EntityID, Aggregate, EventType, payload, entry.At.UTC(), Topic)
	return err
}

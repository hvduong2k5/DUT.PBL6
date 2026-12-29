package entity

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Shared AuditRecordEvent contract (packages/events/schemas/audit/v1).
const (
	EventTypeAuditRecord = "vn.omama.audit.record.v1"
	TopicAuditEvents     = "audit.events.v1"
	AuditAggregateType   = "AUDIT"
	AuditZeroHash        = "0000000000000000000000000000000000000000000000000000000000000000"
)

// AuditEntry is one sensitive inventory operation exported to the Audit Plane.
// Details must only carry identifiers, enums, counts and reason codes.
type AuditEntry struct {
	ID           uuid.UUID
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

// AuditRecordEventData mirrors the required data object of the shared schema.
type AuditRecordEventData struct {
	ActorID           string         `json:"actor_id"`
	ActorRole         string         `json:"actor_role"`
	IPAddress         string         `json:"ip_address"`
	Action            string         `json:"action"`
	EntityType        string         `json:"entity_type"`
	EntityID          string         `json:"entity_id"`
	BeforeState       map[string]any `json:"before_state"`
	AfterState        map[string]any `json:"after_state"`
	ChangeReason      string         `json:"change_reason,omitempty"`
	Outcome           string         `json:"outcome"`
	Sequence          int64          `json:"sequence"`
	RequestID         string         `json:"requestId,omitempty"`
	PrevEntityHash    string         `json:"prev_entity_hash"`
	CurrentEntityHash string         `json:"current_entity_hash"`
}

// AuditRecordEvent is the CloudEvents envelope for vn.omama.audit.record.v1.
type AuditRecordEvent struct {
	SpecVersion     string                `json:"specversion"`
	ID              string                `json:"id"`
	Source          string                `json:"source"`
	Type            string                `json:"type"`
	Subject         string                `json:"subject"`
	Time            string                `json:"time"`
	DataContentType string                `json:"datacontenttype"`
	Traceparent     string                `json:"traceparent"`
	Data            AuditRecordEventData `json:"data"`
}

var auditPIIKeys = map[string]bool{
	"email": true, "mail": true, "phone": true, "phonenumber": true, "fullname": true,
	"name": true, "address": true, "subject": true, "idpsubject": true, "password": true,
	"token": true, "accesstoken": true, "refreshtoken": true, "secret": true,
	"signedurl": true, "url": true, "ipaddress": true, "ip": true,
	"recipient": true, "customer": true, "contact": true,
}

// RedactAuditValue keeps identifiers, enums, counts and reason codes while
// dropping personal data from the exported audit projection.
func RedactAuditValue(value any, depth int) any {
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
			if sanitized := RedactAuditValue(item, depth+1); sanitized != nil {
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
			if sanitized := RedactAuditValue(item, depth+1); sanitized != nil {
				out = append(out, sanitized)
			}
		}
		if len(out) == 0 {
			return nil
		}
		return out
	default:
		// Structs and slices are normalized through JSON before redaction.
		raw, err := json.Marshal(value)
		if err != nil {
			return nil
		}
		var decoded any
		if json.Unmarshal(raw, &decoded) != nil {
			return nil
		}
		return RedactAuditValue(decoded, depth+1)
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

func auditChainHash(prev string, data AuditRecordEventData) string {
	canonical, _ := json.Marshal(data.AfterState)
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%s|%s|%d|%s",
		prev, data.ActorID, data.Action, data.EntityID,
		data.Sequence, canonical)))
	return hex.EncodeToString(sum[:])
}

// NewAuditRecordEvent renders the CloudEvents envelope for one audit record.
func NewAuditRecordEvent(entry AuditEntry, sequence int64, prevHash string) (*AuditRecordEvent, error) {
	if entry.EntityType == "" || entry.EntityID == "" || entry.Action == "" {
		return nil, ErrInvalidOutboxEvent
	}
	if entry.ID == uuid.Nil {
		entry.ID = uuid.New()
	}
	if entry.At.IsZero() {
		entry.At = time.Now().UTC()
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
	if prevHash == "" {
		prevHash = AuditZeroHash
	}
	if sequence < 1 {
		sequence = 1
	}
	after := map[string]any{}
	if redacted, ok := RedactAuditValue(entry.Details, 0).(map[string]any); ok {
		after = redacted
	}
	data := AuditRecordEventData{
		ActorID:       entry.ActorID,
		ActorRole:     entry.ActorRole,
		IPAddress:     entry.IPAddress,
		Action:        entry.Action,
		EntityType:    entry.EntityType,
		EntityID:      entry.EntityID,
		BeforeState:   map[string]any{},
		AfterState:    after,
		ChangeReason:  entry.ChangeReason,
		Outcome:       normalizeAuditOutcome(entry.Outcome),
		Sequence:      sequence,
		RequestID:     entry.RequestID,
		PrevEntityHash: prevHash,
	}
	data.CurrentEntityHash = auditChainHash(prevHash, data)
	at := entry.At.UTC()
	return &AuditRecordEvent{
		SpecVersion:     CloudEventsSpecVersion,
		ID:              entry.ID.String(),
		Source:          EventSourceInventoryService,
		Type:            EventTypeAuditRecord,
		Subject:         "entity:" + strings.ToLower(entry.EntityType) + ":" + entry.EntityID,
		Time:            at.Format(time.RFC3339Nano),
		DataContentType: DefaultContentTypeJSON,
		Traceparent:     auditTraceparent(),
		Data:            data,
	}, nil
}

// NewAuditOutboxEvent wraps one audit record into the transactional outbox row
// shape. The aggregate id is the audited entity id so the publisher partitions
// audit.events.v1 by entity_id as the shared schema requires.
func NewAuditOutboxEvent(entry AuditEntry, sequence int64, prevHash string) (*OutboxEvent, error) {
	event, err := NewAuditRecordEvent(entry, sequence, prevHash)
	if err != nil {
		return nil, err
	}
	return NewOutboxEvent(AuditAggregateType, entry.EntityID, EventTypeAuditRecord, event)
}

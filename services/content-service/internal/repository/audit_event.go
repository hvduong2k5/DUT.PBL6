package repository

// Shared AuditRecordEvent producer for Content.
//
// Editorial commands already append local audit_events inside the article
// transaction. recordAuditEvent additionally appends
// vn.omama.audit.record.v1 to audit_outbox in the same transaction, so the
// Audit Plane receives the same evidence and a rollback removes both rows.
// Local audit_events and their append-only trigger are untouched.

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
	"github.com/hvduong2k5/DUT.PBL6/services/content-service/internal/domain"
	"github.com/jackc/pgx/v5"
)

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

const (
	// AuditEventType is the shared AuditRecordEvent contract type.
	AuditEventType = "vn.omama.audit.record.v1"
	// AuditEventTopic is the Audit Plane ingress topic.
	AuditEventTopic  = "audit.events.v1"
	auditEventSource = "https://omama.vn/services/content-service"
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

func auditActionName(action string) string {
	normalized := strings.ToUpper(strings.NewReplacer(".", "_", "-", "_", " ", "_").Replace(strings.TrimSpace(action)))
	if normalized == "" {
		return "CONTENT_AUDIT"
	}
	return "ARTICLE_" + normalized
}

func auditChainHash(prev, actor, action, entityID string, sequence int64, at time.Time, after map[string]any) string {
	canonical, _ := json.Marshal(after)
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%s|%s|%d|%s|%s",
		prev, actor, action, entityID, sequence, at.UTC().Format(time.RFC3339Nano), canonical)))
	return hex.EncodeToString(sum[:])
}

func auditTraceparent() string {
	trace := make([]byte, 16)
	span := make([]byte, 8)
	_, _ = rand.Read(trace)
	_, _ = rand.Read(span)
	return "00-" + hex.EncodeToString(trace) + "-" + hex.EncodeToString(span) + "-01"
}

// buildAuditEvent renders the CloudEvents envelope for one editorial action.
func buildAuditEvent(eventID string, article *domain.Article, event domain.AuditEvent, sequence int64, prevHash, currentHash string) map[string]any {
	after := auditObject(map[string]any{
		"revision_id":     event.RevisionID.String(),
		"article_version": article.Version,
	})
	actorRole := "STAFF"
	if _, err := uuid.Parse(event.ActorID.String()); err != nil {
		actorRole = "SERVICE"
	}
	data := map[string]any{
		"actor_id":            event.ActorID.String(),
		"actor_role":          actorRole,
		"ip_address":          "",
		"action":              auditActionName(event.Action),
		"entity_type":         "CONTENT_ARTICLE",
		"entity_id":           article.ID.String(),
		"before_state":        map[string]any{},
		"after_state":         after,
		"outcome":             "SUCCESS",
		"sequence":            sequence,
		"prev_entity_hash":    prevHash,
		"current_entity_hash": currentHash,
	}
	if event.Reason != "" {
		data["change_reason"] = event.Reason
	}
	return map[string]any{
		"specversion":     "1.0",
		"id":              eventID,
		"source":          auditEventSource,
		"type":            AuditEventType,
		"subject":         "entity:content_article:" + article.ID.String(),
		"time":            event.CreatedAt.UTC().Format(time.RFC3339Nano),
		"datacontenttype": "application/json",
		"traceparent":     auditTraceparent(),
		"data":            data,
	}
}

// recordAuditEvent appends one AuditRecordEvent to audit_outbox using q, which
// is the caller's transaction in Create/Mutate.
func recordAuditEvent(ctx context.Context, q querier, article *domain.Article, event domain.AuditEvent) error {
	prevHash, sequence := auditZeroHash, int64(1)
	var last []byte
	err := q.QueryRow(ctx, `SELECT payload FROM audit_outbox WHERE aggregate_id=$1 ORDER BY created_at DESC, id DESC LIMIT 1`, article.ID).Scan(&last)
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
	case isNoRows(err):
	default:
		return err
	}
	action := auditActionName(event.Action)
	after := auditObject(map[string]any{"revision_id": event.RevisionID.String(), "article_version": article.Version})
	currentHash := auditChainHash(prevHash, event.ActorID.String(), action, article.ID.String(), sequence, event.CreatedAt, after)
	payload, err := json.Marshal(buildAuditEvent(event.ID.String(), article, event, sequence, prevHash, currentHash))
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `INSERT INTO audit_outbox(id,aggregate_type,aggregate_id,event_type,topic,partition_key,payload,created_at)
VALUES($1,'AUDIT',$2,$3,$4,$2::uuid::text,$5,$6)`, event.ID, article.ID, AuditEventType, AuditEventTopic, payload, event.CreatedAt)
	return err
}

// AuditOutboxMessage is one committed audit row waiting for delivery.
type AuditOutboxMessage struct {
	ID      string
	Topic   string
	Key     string
	Payload []byte
}

func (r *Repository) ClaimAuditEvent(ctx context.Context) (AuditOutboxMessage, bool, error) {
	var message AuditOutboxMessage
	err := r.pool.QueryRow(ctx, `WITH candidate AS (
		SELECT id FROM audit_outbox
		WHERE status='PENDING' AND retry_at<=now()
		ORDER BY created_at, id
		FOR UPDATE SKIP LOCKED LIMIT 1
	)
	UPDATE audit_outbox AS outbox SET attempts=attempts+1, retry_at=now()+interval '60 seconds'
	FROM candidate WHERE outbox.id=candidate.id
	RETURNING outbox.id::text,outbox.topic,outbox.partition_key,outbox.payload`).
		Scan(&message.ID, &message.Topic, &message.Key, &message.Payload)
	if isNoRows(err) {
		return AuditOutboxMessage{}, false, nil
	}
	return message, err == nil, err
}

func (r *Repository) MarkAuditEventPublished(ctx context.Context, id string) error {
	_, err := r.pool.Exec(ctx, `UPDATE audit_outbox SET status='PUBLISHED',published_at=now(),last_error=''
WHERE id=$1 AND status='PENDING'`, id)
	return err
}

func (r *Repository) RetryAuditEvent(ctx context.Context, id, failure string) error {
	if len(failure) > 2000 {
		failure = failure[:2000]
	}
	_, err := r.pool.Exec(ctx, `UPDATE audit_outbox
SET status=CASE WHEN attempts>=10 THEN 'FAILED' ELSE 'PENDING' END,
    retry_at=now() + make_interval(secs => LEAST(300, 5 * power(2, LEAST(attempts, 6)))::integer),
    last_error=$2
WHERE id=$1 AND status='PENDING'`, id, failure)
	return err
}

// Package audit appends shared AuditRecordEvents to the Inventory transactional
// outbox. It never writes the local inventory audit journals, so their evidence
// and immutability guards stay untouched.
package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"dut-pbl6/inventory-service/internal/domain/entity"
	"github.com/google/uuid"
)

// SQLExecutor is satisfied by *sql.Tx and *sql.DB, so the same append runs in
// the caller's business transaction or in an isolated test transaction.
type SQLExecutor interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

const lastAuditEventQuery = `SELECT payload FROM outbox_events
	WHERE aggregate_type=$1 AND aggregate_id=$2 ORDER BY created_at DESC, id DESC LIMIT 1`

const insertAuditEventQuery = `INSERT INTO outbox_events
	(id, aggregate_type, aggregate_id, event_type, payload, status, retry_count, created_at)
	VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`

// Record appends one audit event for entry.EntityID to outbox_events using exec.
// The event shares the caller's transaction: any later failure rolls it back
// together with the business change. A per-entity SHA-256 chain is continued
// from the previous exported audit event, if any.
func Record(ctx context.Context, exec SQLExecutor, entry entity.AuditEntry) error {
	if exec == nil {
		return errors.New("audit: nil executor")
	}
	if entry.ID == uuid.Nil {
		entry.ID = uuid.New()
	}
	if entry.At.IsZero() {
		entry.At = time.Now().UTC()
	}
	prevHash, sequence := entity.AuditZeroHash, int64(1)
	var last []byte
	err := exec.QueryRowContext(ctx, lastAuditEventQuery, entity.AuditAggregateType, entry.EntityID).Scan(&last)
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
	case errors.Is(err, sql.ErrNoRows):
	default:
		return err
	}
	event, err := entity.NewAuditOutboxEvent(entry, sequence, prevHash)
	if err != nil {
		return err
	}
	_, err = exec.ExecContext(ctx, insertAuditEventQuery,
		event.ID, event.AggregateType, event.AggregateID, event.EventType,
		[]byte(event.Payload), string(event.Status), event.RetryCount, event.CreatedAt)
	return err
}

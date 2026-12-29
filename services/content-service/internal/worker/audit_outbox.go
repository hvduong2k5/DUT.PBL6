package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/hvduong2k5/DUT.PBL6/services/content-service/internal/repository"
)

// AuditOutboxStore is the delivery side of audit_outbox.
type AuditOutboxStore interface {
	ClaimAuditEvent(context.Context) (repository.AuditOutboxMessage, bool, error)
	MarkAuditEventPublished(context.Context, string) error
	RetryAuditEvent(context.Context, string, string) error
}

// AuditPublisher delivers one committed audit payload to its topic.
type AuditPublisher interface {
	Publish(context.Context, string, string, []byte) error
}

// AuditOutboxWorker relays committed AuditRecordEvents to audit.events.v1.
// It never writes business state and only moves rows already committed by the
// article transaction.
type AuditOutboxWorker struct {
	store     AuditOutboxStore
	publisher AuditPublisher
	logger    *slog.Logger
	pollEvery time.Duration
}

func NewAuditOutboxWorker(store AuditOutboxStore, publisher AuditPublisher, logger *slog.Logger) *AuditOutboxWorker {
	if logger == nil {
		logger = slog.Default()
	}
	return &AuditOutboxWorker{store: store, publisher: publisher, logger: logger, pollEvery: time.Second}
}

func (w *AuditOutboxWorker) DispatchOne(ctx context.Context) (bool, error) {
	message, found, err := w.store.ClaimAuditEvent(ctx)
	if err != nil || !found {
		return found, err
	}
	if err := w.publisher.Publish(ctx, message.Topic, message.Key, message.Payload); err != nil {
		retryErr := w.store.RetryAuditEvent(ctx, message.ID, err.Error())
		if retryErr != nil {
			return true, errors.Join(fmt.Errorf("publish audit event %s: %w", message.ID, err), fmt.Errorf("schedule audit retry: %w", retryErr))
		}
		return true, fmt.Errorf("publish audit event %s: %w", message.ID, err)
	}
	if err := w.store.MarkAuditEventPublished(ctx, message.ID); err != nil {
		// At-least-once: the stable event id lets the Audit Plane deduplicate.
		return true, fmt.Errorf("mark audit event %s published: %w", message.ID, err)
	}
	return true, nil
}

func (w *AuditOutboxWorker) Run(ctx context.Context) {
	ticker := time.NewTicker(w.pollEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		found, err := w.DispatchOne(ctx)
		if err != nil {
			w.logger.Error("audit outbox delivery failed", "error", err)
		}
		if found && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

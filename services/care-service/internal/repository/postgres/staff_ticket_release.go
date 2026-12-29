package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/idgen"
	"github.com/omamx/care-service/internal/requestcontext"
	"go.opentelemetry.io/otel/trace"
)

// ReleaseForStaff returns an ASSIGNED ticket to the queue. Only the current assignee may release
// it, so no target-staff authorization contract is needed. Assignment history, status history,
// audit and outbox commit together.
func (r *TicketRepository) ReleaseForStaff(ctx context.Context, record domain.ReleaseTicketRecord) (domain.SupportTicket, bool, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return domain.SupportTicket{}, false, err
	}
	defer tx.Rollback(ctx)

	operation := "ticket.release:" + record.TicketID.String()
	resourceID, applied, err := claimIdempotency(ctx, tx, record.StaffID, operation, record.IdempotencyKey, record.RequestHash, record.IdempotencyExpiry)
	if err != nil {
		return domain.SupportTicket{}, false, err
	}
	if !applied {
		ticketID, parseErr := uuid.Parse(resourceID)
		if parseErr != nil {
			return domain.SupportTicket{}, false, parseErr
		}
		ticket, getErr := scanTicket(tx.QueryRow(ctx, `SELECT `+ticketColumns+` FROM support_tickets WHERE id = $1`, ticketID))
		if getErr == pgx.ErrNoRows {
			return domain.SupportTicket{}, false, domain.ErrNotFound
		}
		if getErr != nil {
			return domain.SupportTicket{}, false, getErr
		}
		if err := tx.Commit(ctx); err != nil {
			return domain.SupportTicket{}, false, err
		}
		return ticket, false, nil
	}

	var previousStatus domain.TicketStatus
	var previousVersion int
	var previousStaffID uuid.UUID
	var assignedQueue string
	err = tx.QueryRow(ctx, `SELECT status, version, COALESCE(assigned_staff_id, '00000000-0000-0000-0000-000000000000'::uuid), COALESCE(assigned_queue, '')
		FROM support_tickets WHERE id = $1 FOR UPDATE`, record.TicketID).Scan(&previousStatus, &previousVersion, &previousStaffID, &assignedQueue)
	if err == pgx.ErrNoRows {
		return domain.SupportTicket{}, false, domain.ErrNotFound
	}
	if err != nil {
		return domain.SupportTicket{}, false, fmt.Errorf("lock ticket for release: %w", err)
	}
	if previousVersion != record.ExpectedVersion {
		return domain.SupportTicket{}, false, fmt.Errorf("%w: expected ticket version %d but current version is %d", domain.ErrConflict, record.ExpectedVersion, previousVersion)
	}
	if previousStaffID != record.StaffID {
		return domain.SupportTicket{}, false, fmt.Errorf("%w: only the assigned staff member can release the ticket", domain.ErrConflict)
	}
	if previousStatus != domain.TicketStatusAssigned {
		return domain.SupportTicket{}, false, fmt.Errorf("%w: only ASSIGNED tickets can be released", domain.ErrConflict)
	}

	if _, err := tx.Exec(ctx, `UPDATE ticket_assignments SET ended_at = $2 WHERE ticket_id = $1 AND ended_at IS NULL`, record.TicketID, record.ReleasedAt); err != nil {
		return domain.SupportTicket{}, false, fmt.Errorf("close ticket assignment: %w", err)
	}
	ticket, err := scanTicket(tx.QueryRow(ctx, `UPDATE support_tickets SET assigned_staff_id = NULL, status = 'TRIAGED', version = version + 1, updated_at = $2
		WHERE id = $1 AND version = $3 AND assigned_staff_id = $4 RETURNING `+ticketColumns, record.TicketID, record.ReleasedAt, record.ExpectedVersion, record.StaffID))
	if err == pgx.ErrNoRows {
		return domain.SupportTicket{}, false, fmt.Errorf("%w: ticket changed while it was being released", domain.ErrConflict)
	}
	if err != nil {
		return domain.SupportTicket{}, false, fmt.Errorf("release ticket: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO ticket_status_history (id, ticket_id, from_status, to_status, actor_id, reason, created_at) VALUES ($1,$2,$3,'TRIAGED',$4,$5,$6)`,
		idgen.New(), record.TicketID, previousStatus, record.StaffID, record.Reason, record.ReleasedAt); err != nil {
		return domain.SupportTicket{}, false, fmt.Errorf("insert release status history: %w", err)
	}

	beforeState, _ := json.Marshal(map[string]any{"status": previousStatus, "assigned_staff_id": previousStaffID, "assigned_queue": nullableAuditString(assignedQueue), "version": previousVersion})
	afterState, _ := json.Marshal(map[string]any{"status": ticket.Status, "assigned_staff_id": nil, "assigned_queue": nullableAuditString(ticket.AssignedQueue), "version": ticket.Version})
	traceID := ""
	if spanContext := trace.SpanContextFromContext(ctx); spanContext.IsValid() {
		traceID = spanContext.TraceID().String()
	}
	if err := auditLog(ctx, tx, `INSERT INTO audit_logs (id, actor_id, action, resource_type, resource_id, reason, before_state, after_state, request_id, trace_id, correlation_id)
		VALUES ($1,$2,'TICKET_RELEASED','SUPPORT_TICKET',$3,$4,$5::jsonb,$6::jsonb,NULLIF($7,''),NULLIF($8,''),NULLIF($9,''))`,
		idgen.New(), record.StaffID, record.TicketID.String(), record.Reason, string(beforeState), string(afterState), record.RequestID, traceID, requestcontext.CorrelationID(ctx)); err != nil {
		return domain.SupportTicket{}, false, fmt.Errorf("audit ticket release: %w", err)
	}
	payload, _ := json.Marshal(map[string]any{"ticket_id": ticket.ID, "released_by_staff_id": record.StaffID, "assigned_queue": nullableAuditString(ticket.AssignedQueue),
		"status": ticket.Status, "version": ticket.Version, "released_at": record.ReleasedAt})
	if err := insertOutbox(ctx, tx, ticket.ID, "SUPPORT_TICKET", "vn.omama.care.ticket.released.v1", r.topic, ticket.ID.String(), payload); err != nil {
		return domain.SupportTicket{}, false, err
	}
	if err := completeIdempotency(ctx, tx, record.StaffID, operation, record.IdempotencyKey, ticket.ID.String(), 200); err != nil {
		return domain.SupportTicket{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.SupportTicket{}, false, fmt.Errorf("commit ticket release: %w", err)
	}
	return ticket, true, nil
}

package postgres

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/media"
	"github.com/omamx/care-service/internal/requestcontext"
	careReturns "github.com/omamx/care-service/internal/returns"
	"github.com/omamx/care-service/internal/tickets"
	"github.com/omamx/care-service/internal/transport/httpapi"
	"github.com/stretchr/testify/require"
)

func TestIntegrationMigrationsAndTicketCreateReplay(t *testing.T) {
	databaseURL := os.Getenv("CARE_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set CARE_TEST_DATABASE_URL to run PostgreSQL integration tests")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	adminPool, err := pgxpool.New(ctx, databaseURL)
	require.NoError(t, err)
	t.Cleanup(adminPool.Close)
	require.NoError(t, adminPool.Ping(ctx))

	schema := "care_it_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err = adminPool.Exec(ctx, `CREATE SCHEMA `+schema)
	require.NoError(t, err)
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanupCancel()
		_, _ = adminPool.Exec(cleanupCtx, `DROP SCHEMA IF EXISTS `+schema+` CASCADE`)
	})

	config, err := pgxpool.ParseConfig(databaseURL)
	require.NoError(t, err)
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	runMigration(t, ctx, pool, "000001_platform_media_ticket.up.sql")
	runMigration(t, ctx, pool, "000002_sla_alerts.up.sql")
	runMigration(t, ctx, pool, "000003_return_foundation.up.sql")
	runMigration(t, ctx, pool, "000004_correlation_ids.up.sql")
	runMigration(t, ctx, pool, "000005_return_supplements.up.sql")
	runMigration(t, ctx, pool, "000007_return_hold_revisions.up.sql")
	runMigration(t, ctx, pool, "000008_return_create_intents.up.sql")
	runMigration(t, ctx, pool, "000009_return_intake_fences.up.sql")
	runMigration(t, ctx, pool, "000010_return_intake_release_jobs.up.sql")
	runMigration(t, ctx, pool, "000011_return_pickup_jobs.up.sql")

	returnRepository := NewReturnRepository(pool)
	returnNow := time.Now().UTC().Truncate(time.Microsecond)
	returnCustomerID, returnCaseID, returnLineID := uuid.New(), uuid.New(), uuid.New()
	orderContext := careReturns.OrderContext{
		OrderID: "order-return-it", OrderNumber: "ORD-RETURN-IT", CustomerID: returnCustomerID, Channel: "D2C_WEB", Status: "DELIVERED",
		ContractVersion: "care-return-context.v1", CapturedAt: returnNow.Add(-time.Second), ReturnEligibleAt: returnNow.Add(-time.Hour), EligibilityExpiresAt: returnNow.Add(time.Hour),
		PickupAddress: careReturns.Address{Name: "Customer", Phone: "+84900000000", Street: "1 Test St", Ward: "Ward 1", Province: "Da Nang", CountryCode: "VN"},
		Destination:   careReturns.Address{Name: "Warehouse", Phone: "+84280000000", Street: "2 Test Rd", Ward: "Ward 2", Province: "Ho Chi Minh City", CountryCode: "VN"},
		Parcel:        careReturns.Parcel{WeightGrams: 1000, LengthCM: 20, WidthCM: 15, HeightCM: 10},
		Lines:         []careReturns.OrderLine{{OrderLineID: "order-line-return-it", ProductID: "product-it", SKU: "SKU-IT", ProductName: "Return test product", PurchasedQuantity: 1, RefundableUnitCeilingMinor: 50000, Currency: "VND"}},
	}
	returnCase := careReturns.Case{ID: returnCaseID, Code: "RET-IT-" + strings.ToUpper(returnCaseID.String()[:8]), CustomerID: returnCustomerID, OrderID: orderContext.OrderID, OrderNumber: orderContext.OrderNumber, Status: domain.ReturnCaseRequested, Resolution: "RETURN_AND_REFUND", ReasonCode: "DAMAGED", Version: 1, OrderContext: orderContext,
		Lines: []careReturns.CaseLine{{ID: returnLineID, OrderLineID: "order-line-return-it", ProductID: "product-it", SKU: "SKU-IT", ProductName: "Return test product", PurchasedQuantity: 1, RequestedQuantity: 1, RefundableCeiling: 50000, RefundableUnitCeiling: 50000, Currency: "VND"}}, CreatedAt: returnNow, UpdatedAt: returnNow}
	returnRecord := careReturns.CreateRecord{Case: returnCase, OrderContext: orderContext, IdempotencyKey: "integration-return-create", RequestHash: strings.Repeat("c", 64), IdempotencyExpiry: returnNow.Add(24 * time.Hour), RequestID: "request-return-integration"}
	returnCtx := requestcontext.WithIDs(ctx, "request-return-integration", "correlation-return-integration")
	createdReturn, returnCreated, err := returnRepository.Create(returnCtx, returnRecord)
	require.NoError(t, err)
	require.True(t, returnCreated)
	require.Equal(t, returnCaseID, createdReturn.ID)
	require.Len(t, createdReturn.Lines, 1)
	replayedReturn, returnCreated, err := returnRepository.Create(returnCtx, returnRecord)
	require.NoError(t, err)
	require.False(t, returnCreated)
	require.Equal(t, returnCaseID, replayedReturn.ID)
	preflightReplay, found, err := returnRepository.ReplayCreate(returnCtx, returnCustomerID, returnRecord.IdempotencyKey, returnRecord.RequestHash)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, returnCaseID, preflightReplay.ID)
	conflictingReturn := returnRecord
	conflictingReturn.RequestHash = strings.Repeat("d", 64)
	_, _, err = returnRepository.Create(returnCtx, conflictingReturn)
	require.ErrorIs(t, err, domain.ErrIdempotencyConflict)
	_, _, err = returnRepository.Action(returnCtx, careReturns.ActionRecord{CaseID: returnCaseID, ActorID: uuid.New(), ExpectedVersion: 1, Action: "START_REVIEW", Note: "Begin assessment", IdempotencyKey: "integration-return-review", RequestHash: strings.Repeat("e", 64), IdempotencyExpiry: returnNow.Add(24 * time.Hour), RequestID: "request-return-review", At: returnNow.Add(time.Second)})
	require.NoError(t, err)
	decisionActor := uuid.New()
	decisionID := uuid.New()
	decision := &careReturns.Decision{ID: decisionID, Version: 3, Outcome: domain.ReturnCaseApproved, ActorID: decisionActor, ReasonCode: "DAMAGED", Reason: "Evidence confirms damage", ReturnRequired: true, ApprovedTotalMinor: 45000, AuthoritativeCeiling: 50000, Currency: "VND", Lines: []careReturns.DecisionLineInput{{ReturnCaseLineID: returnLineID, ApprovedQuantity: 1, ApprovedAmountMinor: 45000, ReasonCode: "DAMAGED"}}, DecidedAt: returnNow.Add(2 * time.Second)}
	approvedReturn, applied, err := returnRepository.Action(returnCtx, careReturns.ActionRecord{CaseID: returnCaseID, ActorID: decisionActor, ExpectedVersion: 2, Action: "DECIDE", ReasonCode: "DAMAGED", Note: decision.Reason, Decision: decision, IdempotencyKey: "integration-return-decision", RequestHash: strings.Repeat("f", 64), IdempotencyExpiry: returnNow.Add(24 * time.Hour), RequestID: "request-return-decision", At: decision.DecidedAt})
	require.NoError(t, err)
	require.True(t, applied)
	require.Equal(t, domain.ReturnCaseApproved, approvedReturn.Status)
	require.NotNil(t, approvedReturn.Decision)
	fulfilledReturn, err := returnRepository.AttachReverseShipment(returnCtx, returnCaseID, decisionID, "reverse-shipment-it", returnNow.Add(3*time.Second))
	require.NoError(t, err)
	require.Equal(t, domain.ReturnCaseInFulfillment, fulfilledReturn.Status)
	require.Equal(t, "reverse-shipment-it", fulfilledReturn.ReverseShipmentID)
	assertRowCount(t, ctx, pool, "return_cases", 1)
	assertRowCount(t, ctx, pool, "return_decisions", 1)
	assertRowCount(t, ctx, pool, "return_decision_lines", 1)

	var alertColumnCount int
	err = pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM information_schema.columns
		WHERE table_schema = $1
		  AND table_name = 'ticket_sla_milestones'
		  AND column_name IN ('near_breach_alerted_at', 'breach_alerted_at')
	`, schema).Scan(&alertColumnCount)
	require.NoError(t, err)
	require.Equal(t, 2, alertColumnCount)

	var idempotencyBeforeTicket int
	require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM idempotency_records").Scan(&idempotencyBeforeTicket))
	repository := NewTicketRepository(pool, "care.events.v1")
	now := time.Now().UTC().Truncate(time.Microsecond)
	customerID := uuid.New()
	ticketID := uuid.New()
	messageID := uuid.New()
	record := domain.CreateTicketRecord{
		Ticket: domain.SupportTicket{
			ID:                 ticketID,
			Code:               "CS-IT-" + strings.ToUpper(ticketID.String()[:8]),
			CustomerID:         customerID,
			Subject:            "Integration test ticket",
			Category:           domain.TicketCategoryOther,
			Priority:           domain.TicketPriorityNormal,
			Status:             domain.TicketStatusNew,
			Version:            1,
			FirstResponseDueAt: now.Add(4 * time.Hour),
			ResolutionDueAt:    now.Add(48 * time.Hour),
			CreatedAt:          now,
			UpdatedAt:          now,
		},
		FirstMessage: domain.TicketMessage{
			ID:             messageID,
			TicketID:       ticketID,
			SenderID:       customerID,
			SenderType:     "CUSTOMER",
			Direction:      "INBOUND",
			DeliveryStatus: "STORED",
			Content:        "The integration test verifies one atomic write.",
			CreatedAt:      now,
		},
		IdempotencyKey:    "integration-create-ticket",
		RequestHash:       strings.Repeat("a", 64),
		IdempotencyExpiry: now.Add(24 * time.Hour),
	}

	operationCtx := requestcontext.WithIDs(ctx, "request-integration", "correlation-integration")
	createdDetail, created, err := repository.Create(operationCtx, record)
	require.NoError(t, err)
	require.True(t, created)
	require.Equal(t, ticketID, createdDetail.Ticket.ID)
	require.Len(t, createdDetail.Messages, 1)

	replayedDetail, created, err := repository.Create(operationCtx, record)
	require.NoError(t, err)
	require.False(t, created)
	require.Equal(t, ticketID, replayedDetail.Ticket.ID)
	require.Len(t, replayedDetail.Messages, 1)

	conflicting := record
	conflicting.RequestHash = strings.Repeat("b", 64)
	_, _, err = repository.Create(operationCtx, conflicting)
	require.ErrorIs(t, err, domain.ErrIdempotencyConflict)

	assertRowCount(t, ctx, pool, "support_tickets", 1)
	assertRowCount(t, ctx, pool, "ticket_messages", 1)
	assertRowCount(t, ctx, pool, "ticket_status_history", 1)
	assertRowCount(t, ctx, pool, "ticket_sla_milestones", 2)
	assertRowCount(t, ctx, pool, "outbox_events", 5)
	// Ticket replay adds no record beyond its first create; Return has its own records.
	assertRowCount(t, ctx, pool, "idempotency_records", idempotencyBeforeTicket+1)
	var correlationID string
	err = pool.QueryRow(ctx, `SELECT correlation_id FROM outbox_events WHERE aggregate_type='SUPPORT_TICKET' LIMIT 1`).Scan(&correlationID)
	require.NoError(t, err)
	require.Equal(t, "correlation-integration", correlationID)

	staffID := uuid.New()
	claimedTicket, applied, err := repository.ClaimForStaff(operationCtx, domain.ClaimTicketRecord{
		TicketID: ticketID, StaffID: staffID, AssignmentID: uuid.New(),
		ExpectedVersion: 1, Reason: "Integration correlation verification",
		RequestID: "request-integration", ClaimedAt: now.Add(time.Minute),
		IdempotencyKey: "integration-claim-ticket", RequestHash: strings.Repeat("c", 64),
		IdempotencyExpiry: now.Add(24 * time.Hour),
	})
	require.NoError(t, err)
	require.True(t, applied)
	require.Equal(t, domain.TicketStatusAssigned, claimedTicket.Status)
	require.Equal(t, staffID, claimedTicket.AssignedStaffID)

	var auditCorrelation string
	err = pool.QueryRow(ctx, `
		SELECT correlation_id FROM audit_logs
		WHERE action = 'TICKET_CLAIMED' AND resource_id = $1
	`, ticketID.String()).Scan(&auditCorrelation)
	require.NoError(t, err)
	require.Equal(t, "correlation-integration", auditCorrelation)
	var correlatedOutboxCount int
	err = pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM outbox_events WHERE correlation_id = 'correlation-integration'
	`).Scan(&correlatedOutboxCount)
	require.NoError(t, err)
	require.Equal(t, 3, correlatedOutboxCount)

	// Release returns the ticket to the queue: only the assignee may do it, once, with full audit.
	release := domain.ReleaseTicketRecord{TicketID: ticketID, StaffID: staffID, ExpectedVersion: claimedTicket.Version, Reason: "Handing back to the queue",
		RequestID: "request-release", ReleasedAt: now.Add(2 * time.Minute), IdempotencyKey: "integration-release-ticket", RequestHash: strings.Repeat("d", 64), IdempotencyExpiry: now.Add(24 * time.Hour)}
	other := release
	other.StaffID, other.IdempotencyKey = uuid.New(), "integration-release-other"
	_, _, err = repository.ReleaseForStaff(operationCtx, other)
	require.ErrorIs(t, err, domain.ErrConflict)
	released, applied, err := repository.ReleaseForStaff(operationCtx, release)
	require.NoError(t, err)
	require.True(t, applied)
	require.Equal(t, domain.TicketStatusTriaged, released.Status)
	require.Equal(t, uuid.Nil, released.AssignedStaffID)
	replayed, applied, err := repository.ReleaseForStaff(operationCtx, release)
	require.NoError(t, err)
	require.False(t, applied)
	require.Equal(t, released.Version, replayed.Version)
	_, _, err = repository.ReleaseForStaff(operationCtx, domain.ReleaseTicketRecord{TicketID: ticketID, StaffID: staffID, ExpectedVersion: released.Version, Reason: "Again",
		RequestID: "request-release-2", ReleasedAt: now.Add(3 * time.Minute), IdempotencyKey: "integration-release-again", RequestHash: strings.Repeat("e", 64), IdempotencyExpiry: now.Add(24 * time.Hour)})
	require.ErrorIs(t, err, domain.ErrConflict, "an unassigned ticket cannot be released")
	var releaseAudits, releaseEvents, activeAssignments int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE action='TICKET_RELEASED' AND resource_id=$1`, ticketID.String()).Scan(&releaseAudits))
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM outbox_events WHERE event_type='vn.omama.care.ticket.released.v1'`).Scan(&releaseEvents))
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM ticket_assignments WHERE ticket_id=$1 AND ended_at IS NULL`, ticketID).Scan(&activeAssignments))
	require.Equal(t, 1, releaseAudits)
	require.Equal(t, 1, releaseEvents)
	require.Zero(t, activeAssignments)
	claimedTicket, applied, err = repository.ClaimForStaff(operationCtx, domain.ClaimTicketRecord{TicketID: ticketID, StaffID: staffID, AssignmentID: uuid.New(),
		ExpectedVersion: released.Version, Reason: "Taking it back", RequestID: "request-reclaim", ClaimedAt: now.Add(4 * time.Minute),
		IdempotencyKey: "integration-reclaim-ticket", RequestHash: strings.Repeat("f", 64), IdempotencyExpiry: now.Add(24 * time.Hour)})
	require.NoError(t, err)
	require.True(t, applied)
	require.Equal(t, domain.TicketStatusAssigned, claimedTicket.Status)

	// Exercise real HTTP handlers against the migrated repository, not a permissive fake.
	handler := httpapi.NewRouter(httpapi.RouterConfig{
		InternalToken: "isolated-http-test", Pool: pool,
		StaffTicketHandler: httpapi.NewStaffTicketHandler(tickets.NewStaffService(repository)).WithMedia(media.NewService(NewMediaRepository(pool), ticketAccessStorage{}, nil, media.Config{AccessTTL: time.Minute})),
		TicketHandler:      httpapi.NewTicketHandler(tickets.NewService(repository, nil)),
		MediaHandler:       httpapi.NewMediaHandler(nil), ReturnHandler: httpapi.NewReturnHandler(nil),
	})
	call := func(method, suffix, permissions, key string, body map[string]any) (int, map[string]any) {
		encoded, encodeErr := json.Marshal(body)
		require.NoError(t, encodeErr)
		request := httptest.NewRequest(method, "/api/v1/admin/support/tickets/"+ticketID.String()+suffix, bytes.NewReader(encoded))
		request.Header.Set("X-Internal-Token", "isolated-http-test")
		request.Header.Set("X-User-ID", staffID.String())
		request.Header.Set("X-Permissions", permissions)
		request.Header.Set("Idempotency-Key", key)
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		var value map[string]any
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &value), response.Body.String())
		return response.Code, value
	}
	permissions := "TICKET_QUEUE_VIEW,TICKET_CONVERSATION_VIEW,TICKET_INTERNAL_NOTE_VIEW,TICKET_CONTEXT_VIEW,TICKET_NOTE_WRITE,TICKET_REPLY,TICKET_TRANSITION"
	status, _ := call("POST", "/internal-notes", permissions, "http-internal-note-1", map[string]any{"content": "Private operator note"})
	require.Equal(t, 201, status)
	status, _ = call("POST", "/internal-notes", permissions, "http-internal-note-1", map[string]any{"content": "Private operator note"})
	require.Equal(t, 200, status)
	// The customer sees the public reply, never staff notes, assignment internals or another owner's Ticket.
	for _, owner := range []uuid.UUID{customerID, uuid.New()} {
		request := httptest.NewRequest("GET", "/api/v1/tickets/"+ticketID.String(), nil)
		request.Header.Set("X-Internal-Token", "isolated-http-test")
		request.Header.Set("X-User-ID", owner.String())
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if owner != customerID {
			require.Equal(t, 404, response.Code)
			continue
		}
		require.Equal(t, 200, response.Code)
		var payload map[string]any
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &payload))
		customerData := payload["data"].(map[string]any)
		require.NotContains(t, customerData, "internal_notes")
		require.NotContains(t, customerData, "assignments")
		require.NotContains(t, response.Body.String(), "Private operator note")
	}
	status, detail := call("GET", "", "TICKET_QUEUE_VIEW", "", nil)
	require.Equal(t, 200, status)
	data := detail["data"].(map[string]any)
	require.Empty(t, data["messages"])
	require.Empty(t, data["internal_notes"])
	require.NotContains(t, data, "order_id")
	status, detail = call("GET", "", permissions, "", nil)
	require.Equal(t, 200, status)
	data = detail["data"].(map[string]any)
	require.Len(t, data["internal_notes"], 1)
	require.Len(t, data["messages"], 1)
	fileID := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO media_files(id,owner_id,purpose,bucket,object_key,original_filename,declared_mime_type,declared_size_bytes,status,scan_status,expires_at) VALUES($1,$2,'TICKET_ATTACHMENT','care-private',$3,'proof.png','image/png',10,'ATTACHED','CLEAN',now()+interval '1 day')`, fileID, customerID, "proof/"+fileID.String())
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO media_references(id,media_id,aggregate_type,aggregate_id,created_by) VALUES($1,$2,'TICKET_MESSAGE',$3,$4)`, uuid.New(), fileID, messageID, customerID)
	require.NoError(t, err)
	status, access := call("GET", "/attachments/"+fileID.String()+"/access", permissions, "", nil)
	require.Equal(t, 200, status)
	require.Contains(t, access["data"].(map[string]any)["access_url"], fileID.String())
	status, _ = call("GET", "/attachments/"+uuid.NewString()+"/access", permissions, "", nil)
	require.Equal(t, 404, status)
	status, _ = call("GET", "/attachments/"+fileID.String()+"/access", "TICKET_QUEUE_VIEW", "", nil)
	require.Equal(t, 403, status)
	status, _ = call("POST", "/transitions", permissions, "http-transition-1", map[string]any{"expected_version": data["version"], "to_status": "IN_PROGRESS", "reason": "Start customer support"})
	require.Equal(t, 200, status)
	status, _ = call("POST", "/transitions", permissions, "http-stale-transition", map[string]any{"expected_version": data["version"], "to_status": "RESOLVED", "reason": "Stale form"})
	require.Equal(t, 409, status)
	status, _ = call("POST", "/messages", "TICKET_QUEUE_VIEW", "http-reply-denied", map[string]any{"content": "Must not be sent"})
	require.Equal(t, 403, status)
	status, _ = call("POST", "/messages", permissions, "http-reply-1", map[string]any{"content": "We are investigating your request"})
	require.Equal(t, 201, status)
	status, _ = call("POST", "/messages", permissions, "http-reply-1", map[string]any{"content": "We are investigating your request"})
	require.Equal(t, 200, status)
	status, detail = call("GET", "", permissions, "", nil)
	require.Equal(t, 200, status)
	data = detail["data"].(map[string]any)
	status, _ = call("POST", "/transitions", permissions, "http-wait-customer", map[string]any{"expected_version": data["version"], "to_status": "WAITING_CUSTOMER", "reason": "Need customer information"})
	require.Equal(t, 200, status)
	customerReply := func(key string) int {
		request := httptest.NewRequest("POST", "/api/v1/tickets/"+ticketID.String()+"/messages", strings.NewReader(`{"content":"Additional customer information"}`))
		request.Header.Set("X-Internal-Token", "isolated-http-test")
		request.Header.Set("X-User-ID", customerID.String())
		request.Header.Set("Idempotency-Key", key)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response.Code
	}
	invalidAttachment := httptest.NewRequest("POST", "/api/v1/tickets/"+ticketID.String()+"/messages", strings.NewReader(`{"content":"Invalid attachment must roll back SLA","file_ids":["`+uuid.NewString()+`"]}`))
	invalidAttachment.Header.Set("X-Internal-Token", "isolated-http-test")
	invalidAttachment.Header.Set("X-User-ID", customerID.String())
	invalidAttachment.Header.Set("Idempotency-Key", "invalid-attachment-rollback")
	invalidResponse := httptest.NewRecorder()
	handler.ServeHTTP(invalidResponse, invalidAttachment)
	require.Equal(t, 409, invalidResponse.Code)
	var unchangedStatus string
	require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM support_tickets WHERE id=$1`, ticketID).Scan(&unchangedStatus))
	require.Equal(t, "WAITING_CUSTOMER", unchangedStatus)
	require.Equal(t, 201, customerReply("customer-reply-1"))
	require.Equal(t, 200, customerReply("customer-reply-1"))
	var currentStatus string
	var currentVersion int
	require.NoError(t, pool.QueryRow(ctx, `SELECT status,version FROM support_tickets WHERE id=$1`, ticketID).Scan(&currentStatus, &currentVersion))
	require.Equal(t, "IN_PROGRESS", currentStatus)
	var paused *time.Time
	var firstResponseCompleted *time.Time
	require.NoError(t, pool.QueryRow(ctx, `SELECT paused_at FROM ticket_sla_milestones WHERE ticket_id=$1 AND milestone_type='RESOLUTION'`, ticketID).Scan(&paused))
	require.Nil(t, paused)
	require.NoError(t, pool.QueryRow(ctx, `SELECT completed_at FROM ticket_sla_milestones WHERE ticket_id=$1 AND milestone_type='FIRST_RESPONSE'`, ticketID).Scan(&firstResponseCompleted))
	require.NotNil(t, firstResponseCompleted)
	status, _ = call("POST", "/transitions", permissions, "http-resolve", map[string]any{"expected_version": currentVersion, "to_status": "RESOLVED", "reason": "Resolved customer request"})
	require.Equal(t, 200, status)
	require.Equal(t, 201, customerReply("customer-reopen-1"))
	require.NoError(t, pool.QueryRow(ctx, `SELECT status,version FROM support_tickets WHERE id=$1`, ticketID).Scan(&currentStatus, &currentVersion))
	require.Equal(t, "IN_PROGRESS", currentStatus)
	status, _ = call("POST", "/transitions", permissions, "http-resolve-again", map[string]any{"expected_version": currentVersion, "to_status": "RESOLVED", "reason": "Resolved again"})
	require.Equal(t, 200, status)
	_, err = pool.Exec(ctx, `UPDATE support_tickets SET resolved_at=now()-interval '8 days' WHERE id=$1`, ticketID)
	require.NoError(t, err)
	require.Equal(t, 409, customerReply("customer-reopen-expired"))
	require.NoError(t, pool.QueryRow(ctx, `SELECT version FROM support_tickets WHERE id=$1`, ticketID).Scan(&currentVersion))
	status, _ = call("POST", "/transitions", permissions, "http-close", map[string]any{"expected_version": currentVersion, "to_status": "CLOSED", "reason": "Final closure"})
	require.Equal(t, 200, status)
	require.Equal(t, 409, customerReply("customer-reply-closed"))

	var returnTable *string
	err = pool.QueryRow(ctx, `SELECT to_regclass('return_cases')::text`).Scan(&returnTable)
	require.NoError(t, err)
	require.NotNil(t, returnTable)

	// Only this disposable schema: discard test proof history before guarded rollback.
	_, err = pool.Exec(ctx, `ALTER TABLE return_pickup_jobs DISABLE TRIGGER return_pickup_job_no_truncate; TRUNCATE return_pickup_jobs; ALTER TABLE return_pickup_jobs ENABLE TRIGGER return_pickup_job_no_truncate`)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `TRUNCATE return_hold_revisions`)
	require.NoError(t, err)
	runMigration(t, ctx, pool, "000007_return_hold_revisions.down.sql")
	runMigration(t, ctx, pool, "000011_return_pickup_jobs.down.sql")
	runMigration(t, ctx, pool, "000010_return_intake_release_jobs.down.sql")
	runMigration(t, ctx, pool, "000009_return_intake_fences.down.sql")
	runMigration(t, ctx, pool, "000008_return_create_intents.down.sql")
	runMigration(t, ctx, pool, "000005_return_supplements.down.sql")
	runMigration(t, ctx, pool, "000004_correlation_ids.down.sql")
	runMigration(t, ctx, pool, "000003_return_foundation.down.sql")
	err = pool.QueryRow(ctx, `SELECT to_regclass('return_cases')::text`).Scan(&returnTable)
	require.NoError(t, err)
	require.Nil(t, returnTable)

	runMigration(t, ctx, pool, "000002_sla_alerts.down.sql")
	runMigration(t, ctx, pool, "000001_platform_media_ticket.down.sql")

	var remainingTable *string
	err = pool.QueryRow(ctx, `SELECT to_regclass('support_tickets')::text`).Scan(&remainingTable)
	require.NoError(t, err)
	require.Nil(t, remainingTable)
}

func runMigration(t *testing.T, ctx context.Context, pool *pgxpool.Pool, filename string) {
	t.Helper()
	path := filepath.Join("..", "..", "..", "migrations", filename)
	contents, err := os.ReadFile(path)
	require.NoError(t, err, "read migration %s", filename)
	_, err = pool.Exec(ctx, string(contents))
	require.NoError(t, err, "execute migration %s", filename)
}

// Only URL signing is faked here; ticket/file association and ownership use the real DB.
type ticketAccessStorage struct{}

func (ticketAccessStorage) EnsureBucket(context.Context) error { return nil }
func (ticketAccessStorage) Health(context.Context) error       { return nil }
func (ticketAccessStorage) PresignUpload(context.Context, string, string, string, time.Duration) (string, domain.UploadHeaders, error) {
	return "", nil, fmt.Errorf("not used")
}
func (ticketAccessStorage) Stat(context.Context, string) (domain.StoredObject, error) {
	return domain.StoredObject{}, fmt.Errorf("not used")
}
func (ticketAccessStorage) PresignDownload(_ context.Context, key string, _ time.Duration) (string, error) {
	return "https://objects.test/" + key, nil
}
func (ticketAccessStorage) Remove(context.Context, string) error { return fmt.Errorf("not used") }

func assertRowCount(t *testing.T, ctx context.Context, pool *pgxpool.Pool, table string, expected int) {
	t.Helper()
	allowed := map[string]bool{
		"return_pickup_jobs": true,
		"return_intake_cancellations": true,
		"return_intake_fences":        true,
		"return_create_intents":       true,
		"return_case_lines":           true,
		"return_evidence":             true,
		"returned_goods_tracking":     true,
		"return_status_history":       true,
		"refund_obligations":          true,
		"media_references":            true,
		"audit_logs":                  true,
		"return_cases":                true,
		"return_hold_revisions":       true,
		"return_decisions":            true,
		"return_decision_lines":       true,
		"support_tickets":             true,
		"ticket_messages":             true,
		"ticket_status_history":       true,
		"ticket_sla_milestones":       true,
		"outbox_events":               true,
		"idempotency_records":         true,
	}
	if !allowed[table] {
		t.Fatalf("table %q is not allowed", table)
	}
	var actual int
	query := fmt.Sprintf("SELECT COUNT(*) FROM %s", table)
	if table == "outbox_events" {
		// Audit evidence rows are asserted separately by audit_event_test.go.
		query += " WHERE aggregate_type <> 'AUDIT'"
	}
	err := pool.QueryRow(ctx, query).Scan(&actual)
	require.NoError(t, err)
	require.Equal(t, expected, actual, table)
}

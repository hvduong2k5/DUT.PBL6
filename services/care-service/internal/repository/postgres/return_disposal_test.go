package postgres

import (
	"net/http/httptest"
	"github.com/omamx/care-service/internal/transport/httpapi"
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/inspection"
	careReturns "github.com/omamx/care-service/internal/returns"
	"github.com/omamx/care-service/migrations"
	"github.com/stretchr/testify/require"
)

// examinedCase returns a case whose examination (one intact unit) is already projected.
func examinedCase(t *testing.T) (context.Context, *pgxpool.Pool, *ReturnRepository, careReturns.Case, inspection.ExaminationEvent) {
	t.Helper()
	ctx, pool := returnTestPool(t)
	repo := NewReturnRepository(pool)
	order, input := returnFixture()
	service := careReturns.NewService(repo, order, nil)
	value, action := approveReturn(t, ctx, service, input, true)
	_, _, err := service.Action(ctx, action)
	require.ErrorIs(t, err, domain.ErrDependencyUnavailable)
	value, err = repo.Get(ctx, value.ID)
	require.NoError(t, err)
	value, err = repo.AttachReverseShipment(ctx, value.ID, value.Decision.ID, uuid.NewString(), value.UpdatedAt)
	require.NoError(t, err)
	exam := examinationForCase(t, value)
	raw, err := json.Marshal(exam)
	require.NoError(t, err)
	require.NoError(t, repo.ReceiveExamination(ctx, inspection.ExaminationTopic, 0, 1, []byte(exam.Data.CaseID), raw))
	worked, err := repo.ProjectOneExamination(ctx)
	require.NoError(t, err)
	require.True(t, worked)
	return ctx, pool, repo, value, exam
}

func disposalFor(exam inspection.ExaminationEvent, quantity int32) inspection.DisposalEvent {
	d := exam.Data
	return inspection.DisposalEvent{SpecVersion: "1.0", ID: uuid.NewString(), Source: "urn:omama:inventory-service", Type: inspection.DisposalEventType, Subject: d.CaseID, Time: time.Now().UTC(), ContentType: "application/json", CorrelationID: uuid.NewString(), Traceparent: "00-11111111111111111111111111111111-2222222222222222-01",
		Data: inspection.DisposalData{InspectionID: d.InspectionID, ProposalID: uuid.NewString(), RequestID: d.RequestID, ReceiptID: d.ReceiptID, CaseID: d.CaseID, DecisionID: d.DecisionID, DecisionVersion: d.DecisionVersion, OrderID: d.OrderID, ScopeHash: d.ScopeHash, WarehouseID: d.WarehouseID, Revision: 1, OccurredAt: time.Now().UTC(), Lines: []inspection.DisposalLine{{CaseLineID: d.Lines[0].CaseLineID, Quantity: quantity}}}}
}

func TestReturnDisposalProjectionIsIdempotentScopedAndNonAdvancing(t *testing.T) {
	ctx, pool, repo, value, exam := examinedCase(t)
	before, err := repo.Get(ctx, value.ID)
	require.NoError(t, err)
	var refundBefore string
	require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM refund_obligations WHERE return_case_id=$1`, value.ID).Scan(&refundBefore))

	event := disposalFor(exam, 1)
	raw, err := json.Marshal(event)
	require.NoError(t, err)
	receive := func(e inspection.DisposalEvent, offset int64) {
		t.Helper()
		b, err := json.Marshal(e)
		require.NoError(t, err)
		require.NoError(t, repo.ReceiveDisposal(ctx, inspection.DisposalTopic, 0, offset, []byte(e.Data.CaseID), b))
	}
	count := func(query string) int {
		t.Helper()
		var n int
		require.NoError(t, pool.QueryRow(ctx, query).Scan(&n))
		return n
	}
	// Redelivery of the same event is one inbox row and one observation.
	require.NoError(t, repo.ReceiveDisposal(ctx, inspection.DisposalTopic, 0, 10, []byte(event.Data.CaseID), raw))
	require.NoError(t, repo.ReceiveDisposal(ctx, inspection.DisposalTopic, 0, 11, []byte(event.Data.CaseID), raw))
	for i := 0; i < 3; i++ {
		_, err = repo.ProjectOneDisposal(ctx)
		require.NoError(t, err)
	}
	require.Equal(t, 1, count(`SELECT count(*) FROM return_disposal_observations`))
	require.Equal(t, 1, count(`SELECT count(*) FROM audit_logs WHERE action='RETURN_DISPOSAL_OBSERVED'`))
	// Observing a disposal never advances the case or the refund.
	after, err := repo.Get(ctx, value.ID)
	require.NoError(t, err)
	require.Equal(t, before, after)
	var refundAfter string
	require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM refund_obligations WHERE return_case_id=$1`, value.ID).Scan(&refundAfter))
	require.Equal(t, refundBefore, refundAfter)
	require.NoError(t, migrations.Verify(ctx, pool))

	// Same identity with different content is durably rejected.
	changed := event
	changed.Data.WarehouseID = uuid.NewString()
	receive(changed, 12)
	require.Equal(t, 1, count(`SELECT count(*) FROM return_disposal_rejections WHERE failure_code='EVENT_ID_COLLISION'`))
	// Poison and key mismatch keep only a hash.
	require.NoError(t, repo.ReceiveDisposal(ctx, inspection.DisposalTopic, 0, 13, []byte(event.Data.CaseID), []byte(`{"x":1}`)))
	require.NoError(t, repo.ReceiveDisposal(ctx, inspection.DisposalTopic, 0, 14, []byte(uuid.NewString()), raw))
	require.Equal(t, 1, count(`SELECT count(*) FROM return_disposal_rejections WHERE failure_code='INVALID_EVENT'`))
	require.Equal(t, 1, count(`SELECT count(*) FROM return_disposal_rejections WHERE failure_code='KEY_MISMATCH'`))

	// Exact scope and quantities are checked; each failure is terminal, not applied.
	for name, alter := range map[string]func(*inspection.DisposalEvent){
		"scope":    func(e *inspection.DisposalEvent) { e.Data.ScopeHash = "b" + e.Data.ScopeHash[1:] },
		"request":  func(e *inspection.DisposalEvent) { e.Data.RequestID = uuid.NewString() },
		"quantity": func(e *inspection.DisposalEvent) { e.Data.Lines[0].Quantity = 2 },
		"line":     func(e *inspection.DisposalEvent) { e.Data.Lines[0].CaseLineID = uuid.NewString() },
	} {
		bad := disposalFor(exam, 1)
		alter(&bad)
		receive(bad, 20)
		worked, err := repo.ProjectOneDisposal(ctx)
		require.NoError(t, err)
		require.True(t, worked, name)
	}
	require.Equal(t, 1, count(`SELECT count(*) FROM return_disposal_observations`), "mismatched events must not project")
	require.Equal(t, 4, count(`SELECT count(*) FROM return_disposal_inbox WHERE status='REJECTED'`))

	// Cumulative quantity cannot exceed what was examined (1 unit, already disposed).
	more := disposalFor(exam, 1)
	receive(more, 30)
	_, err = repo.ProjectOneDisposal(ctx)
	require.NoError(t, err)
	var failure string
	require.NoError(t, pool.QueryRow(ctx, `SELECT failure_code FROM return_disposal_inbox WHERE event_id=$1`, more.ID).Scan(&failure))
	require.Equal(t, "QUANTITY_MISMATCH", failure)
}

func TestReturnDisposalWaitsForTheExaminationObservation(t *testing.T) {
	ctx, pool, repo, _, exam := examinedCase(t)
	orphan := disposalFor(exam, 1)
	orphan.Data.InspectionID = uuid.NewString() // an examination Care has not projected yet
	b, err := json.Marshal(orphan)
	require.NoError(t, err)
	require.NoError(t, repo.ReceiveDisposal(ctx, inspection.DisposalTopic, 0, 1, []byte(orphan.Data.CaseID), b))
	worked, err := repo.ProjectOneDisposal(ctx)
	require.NoError(t, err)
	require.True(t, worked)
	var status, code string
	require.NoError(t, pool.QueryRow(ctx, `SELECT status,failure_code FROM return_disposal_inbox WHERE event_id=$1`, orphan.ID).Scan(&status, &code))
	require.Equal(t, "PENDING", status, "retry: the examination event may arrive later")
	require.Equal(t, "EXAMINATION_UNAVAILABLE", code)
}

func TestReturnDisposalProgressStaffReadShowsQuantitiesOnly(t *testing.T) {
	ctx, _, repo, value, exam := examinedCase(t)
	empty, err := repo.DisposalProgress(ctx, value.ID)
	require.NoError(t, err)
	require.Empty(t, empty.Completions, "known case without disposal is an empty list")
	_, err = repo.DisposalProgress(ctx, uuid.New())
	require.ErrorIs(t, err, domain.ErrNotFound)

	event := disposalFor(exam, 1)
	b, err := json.Marshal(event)
	require.NoError(t, err)
	require.NoError(t, repo.ReceiveDisposal(ctx, inspection.DisposalTopic, 0, 1, []byte(event.Data.CaseID), b))
	_, err = repo.ProjectOneDisposal(ctx)
	require.NoError(t, err)

	staff := &intakeStaff{actor: httpapi.Actor{ID: uuid.New(), PrincipalType: "EMPLOYEE", Permissions: map[string]struct{}{"RETURN_CASE_VIEW": {}}}}
	cfg := httpapi.RouterConfig{StaffAuthenticator: staff, InternalToken: "trusted-gateway-only"}
	path := "/api/v1/admin/returns/cases/" + value.ID.String() + "/disposal"
	call := func(url string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", url, nil)
		r.Header.Set("Authorization", "Bearer test")
		w := httptest.NewRecorder()
		httpapi.NewRouter(cfg).ServeHTTP(w, r)
		return w
	}
	require.Equal(t, 404, call(path).Code, "route is off until the disposal consumer is enabled")
	cfg.ReturnDisposalHandler = &httpapi.ReturnDisposalHandler{Repository: repo}
	out := call(path)
	require.Equal(t, 200, out.Code, out.Body.String())
	require.Equal(t, "no-store", out.Header().Get("Cache-Control"))
	var body struct {
		Data domain.ReturnDisposalProgress `json:"data"`
	}
	require.NoError(t, json.Unmarshal(out.Body.Bytes(), &body))
	require.Len(t, body.Data.Completions, 1)
	require.Equal(t, int32(1), body.Data.Completions[0].Lines[0].Quantity)
	for _, private := range []string{"warehouse", "scope_hash", "order_id", "record_reference", "reason", "actor"} {
		require.NotContains(t, out.Body.String(), private)
	}
	require.Equal(t, 404, call("/api/v1/admin/returns/cases/"+uuid.NewString()+"/disposal").Code)
	require.Equal(t, 400, call(path+"?x=1").Code)
	delete(staff.actor.Permissions, "RETURN_CASE_VIEW")
	require.Equal(t, 403, call(path).Code)
}

func TestReturnDecisionEventIsDefaultOffClosedAndAtomic(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		ctx, pool := returnTestPool(t)
		repo := NewReturnRepository(pool).WithDecisionEvents(enabled)
		order, input := returnFixture()
		service := careReturns.NewService(repo, order, nil)
		_, action := approveReturn(t, ctx, service, input, true)
		_, _, err := service.Action(ctx, action)
		require.ErrorIs(t, err, domain.ErrDependencyUnavailable) // no shipping client: decision is committed, pickup deferred
		value, err := repo.Get(ctx, action.CaseID)
		require.NoError(t, err)
		var n int
		require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM outbox_events WHERE event_type=$1`, ReturnDecisionEventType).Scan(&n))
		if !enabled {
			require.Zero(t, n, "no decision event while the flag is off")
			continue
		}
		require.Equal(t, 1, n)
		var topic, key string
		var payload []byte
		require.NoError(t, pool.QueryRow(ctx, `SELECT topic,partition_key,payload FROM outbox_events WHERE event_type=$1`, ReturnDecisionEventType).Scan(&topic, &key, &payload))
		require.Equal(t, ReturnDecisionTopic, topic)
		require.Equal(t, value.OrderID, key)
		var body map[string]any
		require.NoError(t, json.Unmarshal(payload, &body))
		require.Len(t, body, 13)
		require.Equal(t, "care-return-decision.v1", body["contract_version"])
		require.Equal(t, value.Decision.ID.String(), body["decision_id"])
		for _, private := range []string{"decided_by", "reason", "customer_note", "actor"} {
			require.NotContains(t, body, private)
		}
	}
}

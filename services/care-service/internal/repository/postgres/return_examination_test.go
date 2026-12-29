package postgres

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/inspection"
	careReturns "github.com/omamx/care-service/internal/returns"
	"github.com/omamx/care-service/migrations"
	"github.com/stretchr/testify/require"
)

func examinationForCase(t *testing.T, value careReturns.Case) inspection.ExaminationEvent {
	t.Helper()
	scope, err := careReturns.ApprovedInspectionScope(value)
	require.NoError(t, err)
	canonical, err := scope.Canonical()
	require.NoError(t, err)
	return inspection.ExaminationEvent{SpecVersion: "1.0", ID: uuid.NewString(), Source: "urn:omama:inventory-service", Type: inspection.ExaminationEventType, Subject: value.ID.String(), Time: time.Now().UTC(), ContentType: "application/json", CorrelationID: uuid.NewString(), Traceparent: "00-11111111111111111111111111111111-2222222222222222-01", Data: inspection.ExaminationData{InspectionID: uuid.NewString(), RequestID: uuid.NewString(), ReceiptID: uuid.NewString(), CaseID: scope.CaseID, DecisionID: scope.DecisionID, DecisionVersion: int32(scope.DecisionVersion), OrderID: scope.OrderID, ShipmentID: scope.ShipmentID, ScopeHash: inspection.Digest(canonical), WarehouseID: uuid.NewString(), Status: "RECORDED_PENDING_DISPOSITION", Disposition: "QUARANTINE", Revision: 1, Lines: []inspection.ExaminationLine{{CaseLineID: scope.Lines[0].CaseLineID, Intact: 1}}}}
}

func TestReturnExaminationInboxProjection(t *testing.T) {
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
	before := value
	event := examinationForCase(t, value)
	raw, err := json.Marshal(event)
	require.NoError(t, err)
	receive := func(e inspection.ExaminationEvent, offset int64) {
		t.Helper()
		b, err := json.Marshal(e)
		require.NoError(t, err)
		require.NoError(t, repo.ReceiveExamination(ctx, inspection.ExaminationTopic, 0, offset, []byte(e.Data.CaseID), b))
	}
	// Concurrent redelivery/worker execution writes exactly one immutable result.
	errs := make(chan error, 8)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- repo.ReceiveExamination(ctx, inspection.ExaminationTopic, 0, 1, []byte(event.Data.CaseID), raw)
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		require.NoError(t, e)
	}
	errs = make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, e := repo.ProjectOneExamination(ctx); errs <- e }()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		require.NoError(t, e)
	}
	count := func(query string) int {
		t.Helper()
		var n int
		require.NoError(t, pool.QueryRow(ctx, query).Scan(&n))
		return n
	}
	require.Equal(t, 1, count(`SELECT count(*) FROM return_examination_observations`))
	require.Equal(t, 1, count(`SELECT count(*) FROM audit_logs WHERE action='RETURN_EXAMINATION_OBSERVED'`))
	after, err := repo.Get(ctx, value.ID)
	require.NoError(t, err)
	require.Equal(t, before, after)
	var status string
	require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM return_examination_inbox WHERE event_id=$1`, event.ID).Scan(&status))
	require.Equal(t, "APPLIED", status)
	require.NoError(t, migrations.Verify(ctx, pool))
	// Same identity with different content is durably rejected, never overwritten.
	changed := event
	changed.Data.WarehouseID = uuid.NewString()
	receive(changed, 2)
	require.Equal(t, 1, count(`SELECT count(*) FROM return_examination_rejections WHERE failure_code='EVENT_ID_COLLISION'`))
	// A different event cannot overwrite the same factual observation.
	changed = event
	changed.ID = uuid.NewString()
	receive(changed, 3)
	worked, err := repo.ProjectOneExamination(ctx)
	require.NoError(t, err)
	require.True(t, worked)
	require.Equal(t, 1, count(`SELECT count(*) FROM return_examination_inbox WHERE failure_code='OBSERVATION_ID_CONFLICT'`))
	// Exact scope and temporal authority are checked before projection.
	for _, alter := range []func(*inspection.ExaminationEvent){func(e *inspection.ExaminationEvent) { e.Data.ScopeHash = strings.Repeat("b", 64) }, func(e *inspection.ExaminationEvent) { e.Data.Lines[0].Intact = 2 }, func(e *inspection.ExaminationEvent) { e.Time = value.Decision.DecidedAt.Add(-time.Second) }} {
		changed = examinationForCase(t, value)
		alter(&changed)
		receive(changed, 4)
		worked, err = repo.ProjectOneExamination(ctx)
		require.NoError(t, err)
		require.True(t, worked)
	}
	require.Equal(t, 3, count(`SELECT count(*) FROM return_examination_inbox WHERE failure_code='SCOPE_MISMATCH'`))
	poison := []byte(`{"private_contact":"must-not-be-retained"}`)
	require.NoError(t, repo.ReceiveExamination(ctx, inspection.ExaminationTopic, 0, 10, nil, poison))
	require.Equal(t, 1, count(`SELECT count(*) FROM return_examination_rejections WHERE failure_code='INVALID_EVENT'`))
	for _, sql := range []string{`DELETE FROM return_examination_inbox`, `TRUNCATE return_examination_observations`, `UPDATE return_examination_observations SET payload='{}'`, `DELETE FROM return_examination_rejections`} {
		_, err := pool.Exec(ctx, sql)
		require.Error(t, err)
	}
	require.Equal(t, 1, count(`SELECT count(*) FROM return_examination_observations`))
}

func TestReturnExaminationWaitsForShipmentAndRollsBackFailedAudit(t *testing.T) {
	ctx, pool := returnTestPool(t)
	repo := NewReturnRepository(pool)
	order, input := returnFixture()
	service := careReturns.NewService(repo, order, nil)
	value, action := approveReturn(t, ctx, service, input, true)
	_, _, err := service.Action(ctx, action)
	require.ErrorIs(t, err, domain.ErrDependencyUnavailable)
	value, err = repo.Get(ctx, value.ID)
	require.NoError(t, err)
	shipment := uuid.NewString()
	value.ReverseShipmentID = shipment
	event := examinationForCase(t, value)
	raw, err := json.Marshal(event)
	require.NoError(t, err)
	require.NoError(t, repo.ReceiveExamination(ctx, inspection.ExaminationTopic, 0, 1, []byte(event.Data.CaseID), raw))
	worked, err := repo.ProjectOneExamination(ctx)
	require.NoError(t, err)
	require.True(t, worked)
	var status string
	var attempts int
	read := func() {
		t.Helper()
		require.NoError(t, pool.QueryRow(ctx, `SELECT status,attempts FROM return_examination_inbox`).Scan(&status, &attempts))
	}
	read()
	require.Equal(t, "PENDING", status)
	require.Equal(t, 1, attempts)
	_, err = repo.AttachReverseShipment(ctx, value.ID, value.Decision.ID, shipment, value.UpdatedAt)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE return_examination_inbox SET next_attempt_at=now()`)
	require.NoError(t, err)
	// A database failure must not leave either an observation or an acknowledged inbox.
	_, err = pool.Exec(ctx, `ALTER TABLE audit_logs ADD CONSTRAINT reject_examination_test CHECK(action<>'RETURN_EXAMINATION_OBSERVED')`)
	require.NoError(t, err)
	_, err = repo.ProjectOneExamination(ctx)
	require.Error(t, err)
	read()
	require.Equal(t, "PENDING", status)
	require.Equal(t, 1, attempts)
	var n int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM return_examination_observations`).Scan(&n))
	require.Zero(t, n)
	_, err = pool.Exec(ctx, `ALTER TABLE audit_logs DROP CONSTRAINT reject_examination_test`)
	require.NoError(t, err)
	worked, err = repo.ProjectOneExamination(ctx)
	require.NoError(t, err)
	require.True(t, worked)
	read()
	require.Equal(t, "APPLIED", status)
	// Startup refuses disabled evidence guards.
	_, err = pool.Exec(ctx, `ALTER TABLE return_examination_inbox DISABLE TRIGGER return_examination_inbox_guard`)
	require.NoError(t, err)
	require.ErrorIs(t, migrations.Verify(context.Background(), pool), migrations.ErrSchemaNotReady)
}

func TestReturnExaminationMissingScopeExhaustsWithoutDeletingEvidence(t *testing.T) {
	ctx, pool := returnTestPool(t)
	repo := NewReturnRepository(pool)
	order, input := returnFixture()
	service := careReturns.NewService(repo, order, nil)
	value, action := approveReturn(t, ctx, service, input, true)
	_, _, err := service.Action(ctx, action)
	require.ErrorIs(t, err, domain.ErrDependencyUnavailable)
	value, err = repo.Get(ctx, value.ID)
	require.NoError(t, err)
	value.ReverseShipmentID = uuid.NewString() // Never attached: event is early.
	event := examinationForCase(t, value)
	raw, err := json.Marshal(event)
	require.NoError(t, err)
	require.NoError(t, repo.ReceiveExamination(ctx, inspection.ExaminationTopic, 0, 1, []byte("wrong-key"), raw))
	var code string
	require.NoError(t, pool.QueryRow(ctx, `SELECT failure_code FROM return_examination_rejections`).Scan(&code))
	require.Equal(t, "KEY_MISMATCH", code)
	require.NoError(t, repo.ReceiveExamination(ctx, inspection.ExaminationTopic, 0, 2, []byte(event.Data.CaseID), raw))
	for i := 1; i <= 8; i++ {
		_, err = pool.Exec(ctx, `UPDATE return_examination_inbox SET next_attempt_at=now()`)
		require.NoError(t, err)
		worked, err := repo.ProjectOneExamination(ctx)
		require.NoError(t, err)
		require.True(t, worked)
		var status string
		var attempts int
		require.NoError(t, pool.QueryRow(ctx, `SELECT status,attempts,failure_code FROM return_examination_inbox`).Scan(&status, &attempts, &code))
		require.Equal(t, i, attempts)
		require.Equal(t, "SCOPE_UNAVAILABLE", code)
		if i < 8 {
			require.Equal(t, "PENDING", status)
		} else {
			require.Equal(t, "REJECTED", status)
		}
	}
	worked, err := repo.ProjectOneExamination(ctx)
	require.NoError(t, err)
	require.False(t, worked)
	// Replaying the original after exhaustion never resets its terminal status.
	require.NoError(t, repo.ReceiveExamination(ctx, inspection.ExaminationTopic, 0, 3, []byte(event.Data.CaseID), raw))
	worked, err = repo.ProjectOneExamination(ctx)
	require.NoError(t, err)
	require.False(t, worked)
}

func TestWarehouseExchange(t *testing.T) {
	for _, incomplete := range []bool{false, true} {
		ctx, pool := returnTestPool(t)
		order, input := returnFixture()
		input.Resolution = careReturns.ExchangeSameSKU
		repo := NewReturnRepository(pool)
		service := careReturns.NewService(repo, order, nil)
		_, _, err := service.Create(ctx, input)
		require.ErrorIs(t, err, domain.ErrDependencyUnavailable)
		service.WithExchangeIntake(true)
		value, action := approveReturn(t, ctx, service, input, true)
		_, _, err = service.Action(ctx, action)
		require.ErrorIs(t, err, domain.ErrInvalidArgument)
		action.Lines[0].ApprovedAmountMinor = 0
		action.ReturnRequired = false
		_, _, err = service.Action(ctx, action)
		require.ErrorIs(t, err, domain.ErrInvalidArgument)
		action.ReturnRequired = true
		_, _, err = service.Action(ctx, action)
		require.ErrorIs(t, err, domain.ErrDependencyUnavailable)
		value, err = repo.Get(ctx, value.ID)
		require.NoError(t, err)
		require.Equal(t, "PICKUP_PENDING", value.ExchangeStatus)
		value, err = repo.AttachReverseShipment(ctx, value.ID, value.Decision.ID, uuid.NewString(), value.UpdatedAt)
		require.NoError(t, err)
		owned, err := repo.GetOwned(ctx, input.ActorID, value.ID)
		require.NoError(t, err)
		require.Equal(t, "AWAITING_INSPECTION", owned.ExchangeStatus)
		event := examinationForCase(t, value)
		want := "INSPECTED"
		if incomplete {
			event.Data.Lines[0].Intact = 0
			event.Data.Lines[0].Undetermined = 1
			want = "REVIEW_REQUIRED"
		}
		raw, err := json.Marshal(event)
		require.NoError(t, err)
		for i := 0; i < 2; i++ {
			require.NoError(t, repo.ReceiveExamination(ctx, inspection.ExaminationTopic, 0, int64(i), []byte(event.Data.CaseID), raw))
			_, err = repo.ProjectOneExamination(ctx)
			require.NoError(t, err)
		}
		owned, err = repo.GetOwned(ctx, input.ActorID, value.ID)
		require.NoError(t, err)
		require.Nil(t, owned.CustomerRefund)
		require.Equal(t, want, owned.ExchangeStatus)
		require.Equal(t, "NOT_REQUIRED", readObligation(t, ctx, pool, value.Decision.ID).Status)
		jobs, err := repo.ClaimRefundWork(ctx, 10)
		require.NoError(t, err)
		require.Empty(t, jobs)
		var count int
		require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM return_examination_observations WHERE case_id=$1", value.ID).Scan(&count))
		require.Equal(t, 1, count)
		wh := uuid.MustParse(event.Data.WarehouseID)
		staff, key := uuid.New(), uuid.New()
		act := func(a, w, k uuid.UUID, cmd string) error {
			return repo.Replacement(ctx, value.ID, a, w, k, cmd, uuid.NewString())
		}
		require.ErrorIs(t, act(staff, wh, key, "PACK"), domain.ErrNotFound)
		_, err = pool.Exec(ctx, "INSERT INTO qa_replacement_units(case_id,decision_id,warehouse_id,sku) VALUES($1,$2,$3,$4)", value.ID, value.Decision.ID, wh, value.Lines[0].SKU)
		require.NoError(t, err)
		require.ErrorIs(t, act(staff, uuid.New(), key, "PACK"), domain.ErrNotFound)
		require.ErrorIs(t, act(staff, wh, key, "DISPATCH"), domain.ErrConflict)
		if incomplete {
			require.ErrorIs(t, act(staff, wh, key, "PACK"), domain.ErrConflict)
			continue
		}
		items, err := repo.ReplacementQueue(ctx, wh)
		require.NoError(t, err)
		require.Len(t, items, 1)
		_, err = pool.Exec(ctx, "UPDATE qa_replacement_units SET available=0 WHERE case_id=$1", value.ID)
		require.NoError(t, err)
		require.ErrorIs(t, act(staff, wh, key, "PACK"), domain.ErrConflict)
		_, err = pool.Exec(ctx, "UPDATE qa_replacement_units SET available=1 WHERE case_id=$1", value.ID)
		require.NoError(t, err)
		require.NoError(t, act(staff, wh, key, "PACK"))
		require.NoError(t, act(staff, wh, key, "PACK"))
		require.ErrorIs(t, act(staff, wh, uuid.New(), "PACK"), domain.ErrConflict)
		require.ErrorIs(t, act(staff, wh, key, "DISPATCH"), domain.ErrConflict)
		require.ErrorIs(t, act(input.ActorID, uuid.Nil, uuid.New(), "CONFIRM"), domain.ErrConflict)
		require.NoError(t, act(staff, wh, uuid.New(), "DISPATCH"))
		require.ErrorIs(t, act(uuid.New(), uuid.Nil, uuid.New(), "CONFIRM"), domain.ErrNotFound)
		confirm := uuid.New()
		require.NoError(t, act(input.ActorID, uuid.Nil, confirm, "CONFIRM"))
		require.NoError(t, act(input.ActorID, uuid.Nil, confirm, "CONFIRM"))
		owned, err = repo.GetOwned(ctx, input.ActorID, value.ID)
		require.NoError(t, err)
		require.Equal(t, "QA_RECEIVED", owned.ExchangeStatus)
		hold, err := repo.HoldRevision(ctx, value.ID, owned.Version)
		require.NoError(t, err)
		require.False(t, hold.Active)
		require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM qa_replacement_events WHERE case_id=$1", value.ID).Scan(&count))
		require.Equal(t, 3, count)
	}
}

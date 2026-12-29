package postgres

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	careReturns "github.com/omamx/care-service/internal/returns"
	"github.com/omamx/care-service/internal/transport/httpapi"
	"github.com/stretchr/testify/require"
)

func TestCloseRejectedReturnThroughHTTPIsAtomicAndReplaySafe(t *testing.T) {
	ctx, pool := returnTestPool(t)
	order, input := returnFixture()
	repo := NewReturnRepository(pool)
	service := careReturns.NewService(repo, order, nil)
	reviewed, decision := approveReturn(t, ctx, service, input, false)
	decision.Lines[0].ApprovedQuantity = 0
	decision.Lines[0].ApprovedAmountMinor = 0
	rejected, _, err := service.Action(ctx, decision)
	require.NoError(t, err)
	require.Equal(t, domain.ReturnCaseRejected, rejected.Status)
	proof, err := repo.HoldRevision(ctx, rejected.ID, rejected.Version)
	require.NoError(t, err)
	require.True(t, proof.Active)
	router := httpapi.NewRouter(httpapi.RouterConfig{InternalToken: "close-test", ReturnHandler: httpapi.NewReturnHandler(service)})
	key := uuid.NewString()
	call := func(grants, note string, version int, trusted bool) *httptest.ResponseRecorder {
		body := fmt.Sprintf(`{"action":"CLOSE_REJECTED","expected_revision":%d,"note":%q}`, version, note)
		request := httptest.NewRequest(http.MethodPost, "/api/v1/admin/returns/cases/"+reviewed.ID.String()+"/actions", bytes.NewBufferString(body))
		if trusted {
			request.Header.Set("X-Internal-Token", "close-test")
		}
		request.Header.Set("X-User-ID", decision.ActorID.String())
		request.Header.Set("X-Permissions", grants)
		request.Header.Set("Idempotency-Key", key)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		return response
	}
	grants := "RETURN_CASE_VIEW,RETURN_CASE_REVIEW"
	require.Equal(t, 401, call(grants, "Reviewed rejection", rejected.Version, false).Code)
	for _, denied := range []string{"RETURN_CASE_VIEW", "RETURN_CASE_VIEW,RETURN_CASE_DECIDE", "ROLE_ADMIN"} {
		require.Equal(t, 403, call(denied, "Reviewed rejection", rejected.Version, true).Code)
	}
	require.Equal(t, 400, call(grants, " ", rejected.Version, true).Code)
	require.Equal(t, 409, call(grants, "Reviewed rejection", rejected.Version-1, true).Code)
	response := call(grants, "Reviewed rejection", rejected.Version, true)
	require.Equal(t, 200, response.Code, response.Body.String())
	replay := call(grants, "Reviewed rejection", rejected.Version, true)
	require.Equal(t, 200, replay.Code, replay.Body.String())
	require.JSONEq(t, response.Body.String(), replay.Body.String())
	require.Equal(t, 409, call(grants, "Changed closure reason", rejected.Version, true).Code)
	closed, err := repo.Get(ctx, rejected.ID)
	require.NoError(t, err)
	require.Equal(t, domain.ReturnCaseClosed, closed.Status)
	require.Equal(t, rejected.Version+1, closed.Version)
	require.Equal(t, rejected.Decision.ID, closed.Decision.ID)
	proof, err = repo.HoldRevision(ctx, closed.ID, closed.Version)
	require.NoError(t, err)
	require.False(t, proof.Active)
	assertRowCount(t, ctx, pool, "return_hold_revisions", 4)
	assertRowCount(t, ctx, pool, "outbox_events", 4)
	assertRowCount(t, ctx, pool, "return_status_history", 4)
	assertRowCount(t, ctx, pool, "audit_logs", 4)
	// Closure is terminal: no implicit appeal/reopen or financial completion.
	_, _, err = service.Action(ctx, careReturns.ActionInput{ActorID: decision.ActorID, CaseID: closed.ID, ExpectedVersion: closed.Version, Action: "START_REVIEW", Note: "Reopen", IdempotencyKey: uuid.NewString()})
	require.ErrorIs(t, err, domain.ErrConflict)
}

func TestCloseRejectedReturnRacesWithReviewWithoutLosingHoldRevision(t *testing.T) {
	ctx, pool := returnTestPool(t)
	order, input := returnFixture()
	repo := NewReturnRepository(pool)
	service := careReturns.NewService(repo, order, nil)
	_, decision := approveReturn(t, ctx, service, input, false)
	decision.Lines[0].ApprovedQuantity = 0
	decision.Lines[0].ApprovedAmountMinor = 0
	rejected, _, err := service.Action(ctx, decision)
	require.NoError(t, err)
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, action := range []string{"CLOSE_REJECTED", "START_REVIEW"} {
		go func(action string) {
			<-start
			_, _, err := service.Action(ctx, careReturns.ActionInput{ActorID: decision.ActorID, CaseID: rejected.ID, ExpectedVersion: rejected.Version, Action: action, Note: "Reviewed", IdempotencyKey: uuid.NewString()})
			results <- err
		}(action)
	}
	close(start)
	succeeded := 0
	for range 2 {
		if err := <-results; err == nil {
			succeeded++
		} else {
			require.ErrorIs(t, err, domain.ErrConflict)
		}
	}
	require.Equal(t, 1, succeeded)
	current, err := repo.Get(ctx, rejected.ID)
	require.NoError(t, err)
	require.Equal(t, rejected.Version+1, current.Version)
	require.Contains(t, []domain.ReturnCaseStatus{domain.ReturnCaseClosed, domain.ReturnCaseReviewing}, current.Status)
	proof, err := repo.HoldRevision(ctx, current.ID, current.Version)
	require.NoError(t, err)
	require.Equal(t, current.Status != domain.ReturnCaseClosed, proof.Active)
	assertRowCount(t, ctx, pool, "return_hold_revisions", 4)
	assertRowCount(t, ctx, pool, "outbox_events", 4)
}

func TestCloseRejectedReturnRejectsOtherStatesAndRollsBackOutboxFailure(t *testing.T) {
	ctx, pool := returnTestPool(t)
	order, input := returnFixture()
	repo := NewReturnRepository(pool)
	service := careReturns.NewService(repo, order, nil)
	value, _, err := service.Create(ctx, input)
	require.NoError(t, err)
	action := careReturns.ActionInput{ActorID: uuid.New(), CaseID: value.ID, ExpectedVersion: 1, Action: "CLOSE_REJECTED", Note: "Review complete", IdempotencyKey: uuid.NewString()}
	for _, status := range []string{"REQUESTED", "NEEDS_INFORMATION", "REVIEWING", "APPROVED", "PARTIALLY_APPROVED", "IN_FULFILLMENT", "COMPLETED", "CLOSED"} {
		_, err = pool.Exec(ctx, `UPDATE return_cases SET status=$2 WHERE id=$1`, value.ID, status)
		require.NoError(t, err)
		_, _, err = service.Action(ctx, action)
		require.ErrorIs(t, err, domain.ErrConflict)
	}
	_, err = pool.Exec(ctx, `UPDATE return_cases SET status='REJECTED' WHERE id=$1`, value.ID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `CREATE FUNCTION fail_close_outbox() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'unavailable'; END $$;
 CREATE TRIGGER fail_close_outbox BEFORE INSERT ON outbox_events FOR EACH ROW EXECUTE FUNCTION fail_close_outbox()`)
	require.NoError(t, err)
	_, _, err = service.Action(ctx, action)
	require.Error(t, err)
	current, err := repo.Get(ctx, value.ID)
	require.NoError(t, err)
	require.Equal(t, domain.ReturnCaseRejected, current.Status)
	require.Equal(t, 1, current.Version)
	assertRowCount(t, ctx, pool, "return_hold_revisions", 1)
	assertRowCount(t, ctx, pool, "outbox_events", 1)
	assertRowCount(t, ctx, pool, "audit_logs", 1)
	assertRowCount(t, ctx, pool, "idempotency_records", 1)
}

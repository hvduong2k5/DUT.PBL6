package postgres

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omamx/care-service/internal/domain"
	careReturns "github.com/omamx/care-service/internal/returns"
	"github.com/omamx/care-service/internal/transport/httpapi"
	"github.com/stretchr/testify/require"
)

func awaitingReturn(t *testing.T, ctx context.Context, pool *pgxpool.Pool) (*careReturns.Service, careReturns.CreateInput, careReturns.Case) {
	t.Helper()
	order, input := returnFixture()
	service := careReturns.NewService(NewReturnRepository(pool), order, nil)
	value, _, err := service.Create(ctx, input)
	require.NoError(t, err)
	value, _, err = service.Action(ctx, careReturns.ActionInput{ActorID: uuid.New(), CaseID: value.ID, ExpectedVersion: value.Version, Action: "REQUEST_INFORMATION", Note: "Please provide a photograph", IdempotencyKey: uuid.NewString()})
	require.NoError(t, err)
	return service, input, value
}

func TestReturnSupplementHTTPAndReplay(t *testing.T) {
	ctx, pool := returnTestPool(t)
	service, input, value := awaitingReturn(t, ctx, pool)
	file := seedReturnEvidence(t, ctx, pool, input.ActorID)
	router := httpapi.NewRouter(httpapi.RouterConfig{InternalToken: "test-gateway", ReturnHandler: httpapi.NewReturnHandler(service)})
	key := uuid.NewString()
	call := func(actor string, body string, trusted bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/returns/"+value.ID.String()+"/supplements", bytes.NewBufferString(body))
		if trusted {
			r.Header.Set("X-Internal-Token", "test-gateway")
		}
		r.Header.Set("X-User-ID", actor)
		r.Header.Set("Idempotency-Key", key)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w
	}
	body, _ := json.Marshal(map[string]any{"message": "Customer proof", "fileIds": []uuid.UUID{file}, "expected_revision": value.Version})
	require.Equal(t, 401, call(input.ActorID.String(), string(body), false).Code)
	require.Equal(t, 404, call(uuid.NewString(), string(body), true).Code)
	require.Equal(t, 400, call(input.ActorID.String(), `{"expected_revision":2,"approved_amount_minor":1}`, true).Code)
	created := call(input.ActorID.String(), string(body), true)
	require.Equal(t, 201, created.Code, created.Body.String())
	replayed := call(input.ActorID.String(), string(body), true)
	require.Equal(t, 200, replayed.Code, replayed.Body.String())
	require.JSONEq(t, created.Body.String(), replayed.Body.String())
	changed, _ := json.Marshal(map[string]any{"message": "different proof", "fileIds": []uuid.UUID{file}, "expected_revision": value.Version})
	require.Equal(t, 409, call(input.ActorID.String(), string(changed), true).Code)
	detail, err := NewReturnRepository(pool).GetOwned(ctx, input.ActorID, value.ID)
	require.NoError(t, err)
	require.Equal(t, domain.ReturnCaseReviewing, detail.Status)
	require.Equal(t, value.Version+1, detail.Version)
	require.Len(t, detail.Supplements, 1)
	require.Equal(t, "Customer proof", detail.Supplements[0].Message)
	require.Equal(t, []uuid.UUID{file}, detail.EvidenceFileIDs)
	require.Nil(t, detail.Decision)
	var supplements, history int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM return_supplements`).Scan(&supplements))
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM return_status_history`).Scan(&history))
	require.Equal(t, 1, supplements)
	require.Equal(t, 3, history)
	var audit string
	require.NoError(t, pool.QueryRow(ctx, `SELECT before_state::text || after_state::text FROM audit_logs WHERE action='RETURN_CASE_SUPPLEMENTED'`).Scan(&audit))
	require.NotContains(t, audit, "Customer proof")
}

func TestReturnSupplementEvidenceFailureRollsBack(t *testing.T) {
	ctx, pool := returnTestPool(t)
	service, input, value := awaitingReturn(t, ctx, pool)
	good := seedReturnEvidence(t, ctx, pool, input.ActorID)
	for _, bad := range []uuid.UUID{seedReturnEvidence(t, ctx, pool, uuid.New()), uuid.New()} {
		_, _, err := service.Supplement(ctx, careReturns.SupplementInput{ActorID: input.ActorID, CaseID: value.ID, ExpectedVersion: value.Version, Message: "Proof", FileIDs: []uuid.UUID{good, bad}, IdempotencyKey: uuid.NewString()})
		require.ErrorIs(t, err, domain.ErrMediaNotReady)
		var status string
		require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM media_files WHERE id=$1`, good).Scan(&status))
		require.Equal(t, "READY", status)
	}
	detail, err := NewReturnRepository(pool).Get(ctx, value.ID)
	require.NoError(t, err)
	require.Equal(t, domain.ReturnCaseNeedsInformation, detail.Status)
	require.Empty(t, detail.Supplements)
	require.Empty(t, detail.EvidenceFileIDs)
	assertRowCount(t, ctx, pool, "idempotency_records", 2)
}

func TestReturnConcurrentSupplementsOnlyApplyOnce(t *testing.T) {
	ctx, pool := returnTestPool(t)
	service, input, value := awaitingReturn(t, ctx, pool)
	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, _, err := service.Supplement(ctx, careReturns.SupplementInput{ActorID: input.ActorID, CaseID: value.ID, ExpectedVersion: value.Version, Message: "Proof", IdempotencyKey: uuid.NewString()})
			results <- err
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	applied := 0
	for err := range results {
		if err == nil {
			applied++
		} else {
			require.ErrorIs(t, err, domain.ErrConflict)
		}
	}
	require.Equal(t, 1, applied)
	detail, err := NewReturnRepository(pool).Get(ctx, value.ID)
	require.NoError(t, err)
	require.Len(t, detail.Supplements, 1)
}

func TestReturnSupplementRejectsInvalidEvidencePolicy(t *testing.T) {
	ctx, pool := returnTestPool(t)
	service, input, value := awaitingReturn(t, ctx, pool)
	for _, mutation := range []string{
		`purpose='TICKET_ATTACHMENT'`,
		`scan_status='INFECTED'`,
		`status='ATTACHED'`,
		`expires_at=now()-interval '1 minute'`,
	} {
		file := seedReturnEvidence(t, ctx, pool, input.ActorID)
		_, err := pool.Exec(ctx, `UPDATE media_files SET `+mutation+` WHERE id=$1`, file)
		require.NoError(t, err)
		_, _, err = service.Supplement(ctx, careReturns.SupplementInput{ActorID: input.ActorID, CaseID: value.ID, ExpectedVersion: value.Version, FileIDs: []uuid.UUID{file}, IdempotencyKey: uuid.NewString()})
		require.ErrorIs(t, err, domain.ErrMediaNotReady)
	}
	_, _, err := service.Supplement(ctx, careReturns.SupplementInput{ActorID: input.ActorID, CaseID: value.ID, ExpectedVersion: 99, Message: "Proof", IdempotencyKey: uuid.NewString()})
	require.ErrorIs(t, err, domain.ErrConflict)
	for _, status := range []string{"REQUESTED", "REVIEWING", "APPROVED", "CLOSED"} {
		_, err = pool.Exec(ctx, `UPDATE return_cases SET status=$2 WHERE id=$1`, value.ID, status)
		require.NoError(t, err)
		_, _, err = service.Supplement(ctx, careReturns.SupplementInput{ActorID: input.ActorID, CaseID: value.ID, ExpectedVersion: value.Version, Message: "Proof", IdempotencyKey: uuid.NewString()})
		require.ErrorIs(t, err, domain.ErrConflict)
	}
}

func TestReturnSupplementEnforcesTotalEvidenceLimit(t *testing.T) {
	ctx, pool := returnTestPool(t)
	order, input := returnFixture()
	for range 6 {
		input.EvidenceFileIDs = append(input.EvidenceFileIDs, seedReturnEvidence(t, ctx, pool, input.ActorID))
	}
	service := careReturns.NewService(NewReturnRepository(pool), order, nil)
	value, _, err := service.Create(ctx, input)
	require.NoError(t, err)
	value, _, err = service.Action(ctx, careReturns.ActionInput{ActorID: uuid.New(), CaseID: value.ID, ExpectedVersion: value.Version, Action: "REQUEST_INFORMATION", Note: "More information", IdempotencyKey: uuid.NewString()})
	require.NoError(t, err)
	file := seedReturnEvidence(t, ctx, pool, input.ActorID)
	_, _, err = service.Supplement(ctx, careReturns.SupplementInput{ActorID: input.ActorID, CaseID: value.ID, ExpectedVersion: value.Version, FileIDs: []uuid.UUID{file}, IdempotencyKey: uuid.NewString()})
	require.ErrorIs(t, err, domain.ErrConflict)
	var status string
	require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM media_files WHERE id=$1`, file).Scan(&status))
	require.Equal(t, "READY", status)
	// A text-only supplement remains possible at the evidence ceiling.
	_, _, err = service.Supplement(ctx, careReturns.SupplementInput{ActorID: input.ActorID, CaseID: value.ID, ExpectedVersion: value.Version, Message: "Requested explanation", IdempotencyKey: uuid.NewString()})
	require.NoError(t, err)
}

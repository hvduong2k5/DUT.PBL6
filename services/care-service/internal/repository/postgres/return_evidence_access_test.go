package postgres

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/media"
	careReturns "github.com/omamx/care-service/internal/returns"
	"github.com/omamx/care-service/internal/transport/httpapi"
	"github.com/stretchr/testify/require"
)

type returnEvidenceStorage struct {
	ticketAccessStorage
	calls int
}

func (s *returnEvidenceStorage) PresignDownload(context.Context, string, time.Duration) (string, error) {
	s.calls++
	return "https://storage.test/private?signature=never-audit-this", nil
}

func TestReturnEvidenceAccessIsCaseBoundPermissionGatedAndAudited(t *testing.T) {
	ctx, pool := returnTestPool(t)
	order, input := returnFixture()
	file := seedReturnEvidence(t, ctx, pool, input.ActorID)
	input.EvidenceFileIDs = []uuid.UUID{file}
	service := careReturns.NewService(NewReturnRepository(pool), order, nil)
	value, _, err := service.Create(ctx, input)
	require.NoError(t, err)
	// Attached evidence remains usable after the old upload-session expiry.
	_, err = pool.Exec(ctx, `UPDATE media_files SET expires_at=now()-interval '1 day' WHERE id=$1`, file)
	require.NoError(t, err)
	storage := &returnEvidenceStorage{}
	handler := httpapi.NewRouter(httpapi.RouterConfig{InternalToken: "evidence-test", ReturnHandler: httpapi.NewReturnHandler(service).WithMedia(media.NewService(NewMediaRepository(pool), storage, nil, media.Config{AccessTTL: time.Minute}))})
	actor := uuid.New()
	call := func(caseID, fileID uuid.UUID, permissions string, trusted bool) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, "/api/v1/admin/returns/cases/"+caseID.String()+"/evidence/"+fileID.String()+"/access", nil)
		if trusted {
			request.Header.Set("X-Internal-Token", "evidence-test")
		}
		request.Header.Set("X-User-ID", actor.String())
		request.Header.Set("X-Permissions", permissions)
		request.Header.Set("X-Request-ID", "evidence-access-test")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	grants := "RETURN_CASE_VIEW,RETURN_EVIDENCE_VIEW"
	require.Equal(t, 401, call(value.ID, file, grants, false).Code)
	for _, permissions := range []string{"", "RETURN_CASE_VIEW", "RETURN_EVIDENCE_VIEW", "RETURN_CASE_DECIDE"} {
		require.Equal(t, 403, call(value.ID, file, permissions, true).Code)
	}
	unattached := seedReturnEvidence(t, ctx, pool, input.ActorID)
	require.Equal(t, 404, call(value.ID, unattached, grants, true).Code)
	require.Equal(t, 404, call(uuid.New(), file, grants, true).Code)
	otherOrder, otherInput := returnFixture()
	otherOrder.value.CustomerID = input.ActorID
	otherInput.ActorID = input.ActorID
	otherInput.EvidenceFileIDs = []uuid.UUID{unattached}
	otherCase, _, err := careReturns.NewService(NewReturnRepository(pool), otherOrder, nil).Create(ctx, otherInput)
	require.NoError(t, err)
	// Same owner is insufficient: the file must belong to the exact case.
	require.Equal(t, 404, call(value.ID, unattached, grants, true).Code)
	require.Equal(t, 404, call(otherCase.ID, file, grants, true).Code)
	require.Zero(t, storage.calls)
	response := call(value.ID, file, grants, true)
	require.Equal(t, 200, response.Code, response.Body.String())
	require.Equal(t, "no-store", response.Header().Get("Cache-Control"))
	require.Contains(t, response.Body.String(), "access_url_expires_at")
	require.Equal(t, 1, storage.calls)
	var audit string
	require.NoError(t, pool.QueryRow(ctx, `SELECT after_state::text FROM audit_logs WHERE action='RETURN_EVIDENCE_ACCESS_AUTHORIZED' AND actor_id=$1 AND resource_id=$2`, actor, value.ID.String()).Scan(&audit))
	require.Contains(t, audit, file.String())
	require.NotContains(t, audit, "signature")
	require.NotContains(t, audit, "proof/")
	for _, change := range []string{"scan_status='INFECTED'", "status='READY'", "purpose='TICKET_ATTACHMENT'", "owner_id='" + uuid.NewString() + "'"} {
		_, err := pool.Exec(ctx, "UPDATE media_files SET "+change+" WHERE id=$1", file)
		require.NoError(t, err)
		require.Equal(t, 404, call(value.ID, file, grants, true).Code)
		_, err = pool.Exec(ctx, `UPDATE media_files SET owner_id=$2,purpose='RETURN_EVIDENCE',status='ATTACHED',scan_status='CLEAN' WHERE id=$1`, file, input.ActorID)
		require.NoError(t, err)
	}
	// Fail closed if the association is missing even though the media still exists.
	_, err = pool.Exec(ctx, `DELETE FROM media_references WHERE media_id=$1`, file)
	require.NoError(t, err)
	require.Equal(t, 404, call(value.ID, file, grants, true).Code)
	require.Equal(t, 1, storage.calls)
}

func TestReturnSupplementEvidenceAccessAndAuditFailure(t *testing.T) {
	ctx, pool := returnTestPool(t)
	service, input, value := awaitingReturn(t, ctx, pool)
	file := seedReturnEvidence(t, ctx, pool, input.ActorID)
	_, _, err := service.Supplement(ctx, careReturns.SupplementInput{ActorID: input.ActorID, CaseID: value.ID, ExpectedVersion: value.Version, Message: "Supplement proof", FileIDs: []uuid.UUID{file}, IdempotencyKey: uuid.NewString()})
	require.NoError(t, err)
	owner, err := service.EvidenceOwner(ctx, uuid.New(), value.ID, file, "supplement-access")
	require.NoError(t, err)
	require.Equal(t, input.ActorID, owner)
	_, err = pool.Exec(ctx, `CREATE FUNCTION reject_evidence_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'test audit unavailable'; END $$;
		CREATE TRIGGER reject_evidence_audit BEFORE INSERT ON audit_logs FOR EACH ROW WHEN (NEW.action='RETURN_EVIDENCE_ACCESS_AUTHORIZED') EXECUTE FUNCTION reject_evidence_audit()`)
	require.NoError(t, err)
	storage := &returnEvidenceStorage{}
	handler := httpapi.NewRouter(httpapi.RouterConfig{InternalToken: "evidence-test", ReturnHandler: httpapi.NewReturnHandler(service).WithMedia(media.NewService(NewMediaRepository(pool), storage, nil, media.Config{AccessTTL: time.Minute}))})
	request := httptest.NewRequest(http.MethodGet, "/api/v1/admin/returns/cases/"+value.ID.String()+"/evidence/"+file.String()+"/access", nil)
	request.Header.Set("X-Internal-Token", "evidence-test")
	request.Header.Set("X-User-ID", uuid.NewString())
	request.Header.Set("X-Permissions", "RETURN_CASE_VIEW,RETURN_EVIDENCE_VIEW")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	require.GreaterOrEqual(t, response.Code, 500)
	require.Zero(t, storage.calls)
	require.NotContains(t, response.Body.String(), "test audit unavailable")
	_, err = service.EvidenceOwner(ctx, uuid.Nil, value.ID, file, "")
	require.ErrorIs(t, err, domain.ErrNotFound)
	require.False(t, strings.Contains(response.Body.String(), "signature"))
}

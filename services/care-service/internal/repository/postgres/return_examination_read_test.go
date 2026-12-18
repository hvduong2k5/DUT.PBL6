package postgres

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/inspection"
	careReturns "github.com/omamx/care-service/internal/returns"
	"github.com/omamx/care-service/internal/transport/httpapi"
	"github.com/stretchr/testify/require"
)

func TestReturnExaminationReadAuditedHTTP(t *testing.T) {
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
	actor := uuid.New()
	router := httpapi.NewRouter(httpapi.RouterConfig{ReturnExaminationReadEnabled: true, StaffAuthenticator: inspectionStaffFixture{actor}, ReturnHandler: httpapi.NewReturnHandler(service), RateLimitBurst: 100})
	call := func(auth string, id uuid.UUID, status int) []byte {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/returns/cases/"+id.String()+"/examination", nil)
		req.Header.Set("Authorization", auth)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, status, w.Code)
		require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
		return w.Body.Bytes()
	}
	parse := func(raw []byte) careReturns.ExaminationProjection {
		t.Helper()
		var envelope struct {
			Data careReturns.ExaminationProjection `json:"data"`
		}
		require.NoError(t, json.Unmarshal(raw, &envelope))
		return envelope.Data
	}
	empty := call("Bearer view", value.ID, 200)
	out := parse(empty)
	require.Nil(t, out.Observation)
	require.Equal(t, "care-return-examination-projection.v1", out.Version)
	t.Log("CARE_EXAMINATION_EMPTY=" + string(empty))
	var n int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE action='RETURN_EXAMINATION_READ' AND actor_id=$1`, actor).Scan(&n))
	require.Equal(t, 1, n)
	event := examinationForCase(t, value)
	raw, err := json.Marshal(event)
	require.NoError(t, err)
	require.NoError(t, repo.ReceiveExamination(ctx, inspection.ExaminationTopic, 0, 1, []byte(event.Data.CaseID), raw))
	_, err = repo.ProjectOneExamination(ctx)
	require.NoError(t, err)
	observed := call("Bearer view", value.ID, 200)
	out = parse(observed)
	require.NotNil(t, out.Observation)
	require.Equal(t, event.Data.InspectionID, out.Observation.InspectionID)
	require.Equal(t, event.Data.ScopeHash, out.ScopeHash)
	require.Equal(t, "QUARANTINE", out.Observation.Disposition)
	for _, private := range []string{"traceparent", "correlationid", "inspected_by", "event_id", "payload_hash", "reason", "decided_by"} {
		require.NotContains(t, string(observed), `"`+private+`"`)
	}
	t.Log("CARE_EXAMINATION_OBSERVED=" + string(observed))
	after, err := repo.Get(ctx, value.ID)
	require.NoError(t, err)
	require.Equal(t, before, after)
	// Audit failure must not return an empty or previously disclosed observation.
	_, err = pool.Exec(ctx, `ALTER TABLE audit_logs ADD CONSTRAINT reject_read_test CHECK(action<>'RETURN_EXAMINATION_READ') NOT VALID`)
	require.NoError(t, err)
	failure := call("Bearer view", value.ID, 503)
	require.NotContains(t, string(failure), event.Data.InspectionID)
	t.Log("CARE_EXAMINATION_ERROR=" + string(failure))
	_, err = pool.Exec(ctx, `ALTER TABLE audit_logs DROP CONSTRAINT reject_read_test`)
	require.NoError(t, err)
	call("Bearer view", uuid.New(), 404)
	_, err = repo.ReadReturnExamination(ctx, uuid.Nil, value.ID, "")
	require.ErrorIs(t, err, domain.ErrForbidden)
	// Even trusted local evidence is revalidated before disclosure; simulate owner corruption.
	_, err = pool.Exec(ctx, `ALTER TABLE return_examination_observations DISABLE TRIGGER return_examination_observation_guard`)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE return_examination_observations SET payload=jsonb_set(payload,'{data,warehouse_id}',to_jsonb($1::text))`, uuid.NewString())
	require.NoError(t, err)
	call("Bearer view", value.ID, 503)
}

func TestReturnExaminationReadRejectsIneligibleAndUnauditedEmpty(t *testing.T) {
	ctx, pool := returnTestPool(t)
	repo := NewReturnRepository(pool)
	order, input := returnFixture()
	service := careReturns.NewService(repo, order, nil)
	created, _, err := service.Create(ctx, input)
	require.NoError(t, err)
	_, err = repo.ReadReturnExamination(ctx, uuid.New(), created.ID, "")
	require.ErrorIs(t, err, domain.ErrConflict)
	var n int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE action='RETURN_EXAMINATION_READ'`).Scan(&n))
	require.Zero(t, n)
}

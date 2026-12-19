package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/inspection"
	careReturns "github.com/omamx/care-service/internal/returns"
	"github.com/omamx/care-service/internal/transport/httpapi"
	"github.com/stretchr/testify/require"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
)

type lostInspectionAck struct {
	mu      sync.Mutex
	dropped bool
}

func (l *lostInspectionAck) RoundTrip(r *http.Request) (*http.Response, error) {
	out, e := http.DefaultTransport.RoundTrip(r)
	if e != nil {
		return nil, e
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if r.Method == "POST" && out.StatusCode == 201 && !l.dropped {
		l.dropped = true
		out.Body.Close()
		return nil, errors.New("test-only lost registration response after actual Inventory commit")
	}
	return out, nil
}

type inspectionStaffFixture struct{ actor uuid.UUID }

func (s inspectionStaffFixture) Authenticate(_ context.Context, header string) (httpapi.Actor, error) {
	if header != "Bearer review" && header != "Bearer view" {
		return httpapi.Actor{}, errors.New("synthetic invalid staff credential")
	}
	grants := map[string]struct{}{"RETURN_CASE_VIEW": {}}
	if header == "Bearer review" {
		grants["RETURN_CASE_REVIEW"] = struct{}{}
	}
	return httpapi.Actor{ID: s.actor, PrincipalType: "EMPLOYEE", Permissions: grants}, nil
}

// The Inventory parent owns a real handler/store/schema. Order/Shipping facts
// and employee authentication here are synthetic, not full-service acceptance.
func TestInventoryInspectionLiveContract(t *testing.T) {
	origin := os.Getenv("CARE_INVENTORY_INSPECTION_TEST_ORIGIN")
	if origin == "" {
		t.Skip("run through Inventory's opt-in actual consumer contract")
	}
	u, e := url.Parse(origin)
	require.NoError(t, e)
	require.Equal(t, "127.0.0.1", u.Hostname())
	require.Equal(t, "http", u.Scheme)
	ctx, pool := returnTestPool(t)
	repo := NewReturnRepository(pool)
	order, input := returnFixture()
	service := careReturns.NewService(repo, order, nil)
	value, action := approveReturn(t, ctx, service, input, true)
	_, _, e = service.Action(ctx, action)
	require.ErrorIs(t, e, domain.ErrDependencyUnavailable) // Decision persisted; no Shipping configured.
	value, e = repo.Get(ctx, value.ID)
	require.NoError(t, e)
	require.NotNil(t, value.Decision)
	value, e = repo.AttachReverseShipment(ctx, value.ID, value.Decision.ID, uuid.NewString(), value.UpdatedAt)
	require.NoError(t, e)
	before := value
	client, e := inspection.NewClient(origin, os.Getenv("CARE_INVENTORY_INSPECTION_TEST_TOKEN"), false, &http.Client{Transport: &lostInspectionAck{}})
	require.NoError(t, e)
	service.WithInspection(client)
	service.WithCustody(client)
	staff := uuid.New()
	server := httptest.NewServer(httpapi.NewRouter(httpapi.RouterConfig{ReturnCustodyReadEnabled: true, ReturnInspectionRequestsEnabled: true, StaffAuthenticator: inspectionStaffFixture{staff}, ReturnHandler: httpapi.NewReturnHandler(service), RateLimitBurst: 100}))
	defer server.Close()
	body := `{"decision_id":"` + value.Decision.ID.String() + `"}`
	key := "care-original-inspection-key-01"
	call := func(method, auth, command, retryKey string) (int, inspection.Receipt) {
		t.Helper()
		r, e := http.NewRequestWithContext(ctx, method, server.URL+"/api/v1/admin/returns/cases/"+value.ID.String()+"/inspection-request", strings.NewReader(command))
		require.NoError(t, e)
		r.Header.Set("Authorization", auth)
		r.Header.Set("Content-Type", "application/json")
		if retryKey != "" {
			r.Header.Set("Idempotency-Key", retryKey)
		}
		out, e := http.DefaultClient.Do(r)
		require.NoError(t, e)
		defer out.Body.Close()
		require.Equal(t, "no-store", out.Header.Get("Cache-Control"))
		raw, e := io.ReadAll(io.LimitReader(out.Body, 8193))
		require.NoError(t, e)
		require.NotContains(t, string(raw), key)
		for _, private := range []string{"customer_note", "approved_quantity", "pickup_address", "reason_code"} {
			require.NotContains(t, string(raw), private)
		}
		var v struct {
			Data inspection.Receipt `json:"data"`
		}
		if out.StatusCode == 200 || out.StatusCode == 201 {
			require.NoError(t, json.Unmarshal(raw, &v))
		}
		return out.StatusCode, v.Data
	}
	code, _ := call("POST", "Bearer view", body, key)
	require.Equal(t, 403, code)
	code, _ = call("POST", "Bearer review", body, key)
	require.Equal(t, 503, code)
	// A read observes the real committed registration without making a second write.
	code, registered := call("GET", "Bearer view", "", "")
	require.Equal(t, 200, code)
	require.Equal(t, "REQUESTED", registered.Status)
	require.Equal(t, value.ID.String(), registered.CaseID)
	code, replay := call("POST", "Bearer review", body, key)
	require.Equal(t, 200, code)
	require.Equal(t, registered, replay)
	code, _ = call("POST", "Bearer review", body, "replacement-inspection-key")
	require.Equal(t, 409, code)
	code, _ = call("POST", "Bearer review", `{"decision_id":"`+uuid.NewString()+`"}`, key)
	require.Equal(t, 409, code)
	freshClient, e := inspection.NewClient(origin, os.Getenv("CARE_INVENTORY_INSPECTION_TEST_TOKEN"), false, nil)
	require.NoError(t, e)
	restarted := careReturns.NewService(NewReturnRepository(pool), nil, nil).WithInspection(freshClient)
	read, created, e := restarted.InspectionRequest(ctx, staff, value.ID, uuid.Nil, "", "fresh-read", false)
	require.NoError(t, e)
	require.False(t, created)
	require.Equal(t, registered, read)
	for i := 0; i < 2; i++ {
		r, e := http.NewRequestWithContext(ctx, "GET", server.URL+"/api/v1/admin/returns/cases/"+value.ID.String()+"/custody", nil)
		require.NoError(t, e)
		r.Header.Set("Authorization", "Bearer view")
		response, e := http.DefaultClient.Do(r)
		require.NoError(t, e)
		raw, e := io.ReadAll(response.Body)
		response.Body.Close()
		require.NoError(t, e)
		require.Equal(t, 200, response.StatusCode, string(raw))
		require.Equal(t, "no-store", response.Header.Get("Cache-Control"))
		var projection struct {
			Data inspection.Custody `json:"data"`
		}
		require.NoError(t, json.Unmarshal(raw, &projection))
		require.Equal(t, registered, projection.Data.Registration)
		if i == 0 {
			require.Nil(t, projection.Data.Receipt)
		} else {
			require.NotNil(t, projection.Data.Receipt)
			require.Equal(t, "RECEIVED_PENDING_INSPECTION", projection.Data.Receipt.Status)
		}
		for _, private := range []string{"received_by", "reason", "key_hash", "command_hash"} {
			require.NotContains(t, string(raw), private)
		}
	}
	after, e := repo.Get(ctx, value.ID)
	require.NoError(t, e)
	require.Equal(t, before.Status, after.Status)
	require.Equal(t, before.Version, after.Version)
	require.Equal(t, before.Decision, after.Decision)
	require.Equal(t, before.ReverseShipmentID, after.ReverseShipmentID)
	assertRowCount(t, ctx, pool, "return_cases", 1)
	assertRowCount(t, ctx, pool, "return_decisions", 1)
	assertRowCount(t, ctx, pool, "refund_obligations", 0)
	var audits int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE action IN ('RETURN_INSPECTION_REQUEST_READ','RETURN_INSPECTION_REQUEST_ATTEMPT')`).Scan(&audits))
	require.Equal(t, 5, audits)
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE action='RETURN_GOODS_CUSTODY_READ'`).Scan(&audits))
	require.Equal(t, 2, audits)
	t.Log("actual Care/Inventory HTTP journals: lost acknowledgement, exact original replay, scope/key conflicts, audited read and no case/refund changes verified")
}

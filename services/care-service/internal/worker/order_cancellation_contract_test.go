package worker

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/repository/postgres"
	"github.com/omamx/care-service/internal/returns"
	"github.com/omamx/care-service/internal/transport/httpapi"
	"github.com/omamx/care-service/migrations"
	"github.com/stretchr/testify/require"
)

type interruptedIntake struct {
	*postgres.ReturnRepository
	record returns.CreateRecord
}

func (r *interruptedIntake) Create(_ context.Context, record returns.CreateRecord) (returns.Case, bool, error) {
	r.record = record
	return returns.Case{}, false, errors.New("test-only interruption after real Order admission, before Care case commit")
}

type interruptedAdmission struct{ record returns.CreateRecord }

func (a *interruptedAdmission) AdmitReturn(_ context.Context, record returns.CreateRecord) error {
	a.record = record
	return domain.ErrDependencyUnavailable // Simulate crash before issuing admission HTTP.
}

func TestOrderCancellationLiveContract(t *testing.T) {
	origin := os.Getenv("CARE_ORDER_CANCELLATION_TEST_ORIGIN")
	if origin == "" {
		t.Skip("run via Order's opt-in two-process cancellation contract")
	}
	u, err := url.Parse(origin)
	require.NoError(t, err)
	require.Equal(t, "http", u.Scheme)
	require.Equal(t, "127.0.0.1", u.Hostname())
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	admin, err := pgxpool.New(ctx, os.Getenv("CARE_TEST_DATABASE_URL"))
	require.NoError(t, err)
	defer admin.Close()
	schema := "care_live_cancellation_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err = admin.Exec(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize())
	require.NoError(t, err)
	defer func() {
		cleanup, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		_, err := admin.Exec(cleanup, "DROP SCHEMA "+pgx.Identifier{schema}.Sanitize()+" CASCADE")
		require.NoError(t, err)
	}()
	cfg, err := pgxpool.ParseConfig(os.Getenv("CARE_TEST_DATABASE_URL"))
	require.NoError(t, err)
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	require.NoError(t, err)
	defer pool.Close()
	_, err = migrations.Apply(ctx, pool)
	require.NoError(t, err)
	require.NoError(t, migrations.Verify(ctx, pool))
	repo := postgres.NewReturnRepository(pool)
	staff, sign := cancellationStaffJWT(t)
	care := httptest.NewServer(httpapi.NewRouter(httpapi.RouterConfig{
		StaffAuthenticator: staff, IntakeCancellationHandler: &httpapi.IntakeCancellationHandler{Repository: repo},
		ReturnCancellationEnabled: true, ReturnCancellationToken: strings.Repeat("p", 32), ReturnCancellationReader: repo,
	}))
	defer care.Close()
	client := &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	control := func(unavailable, loseAck bool) {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"origin": care.URL, "unavailable": unavailable, "lose_ack": loseAck})
		r, err := http.NewRequestWithContext(ctx, "POST", origin+"/contract-tests/cancellation-control", bytes.NewReader(body))
		require.NoError(t, err)
		r.Header.Set("X-Contract-Token", os.Getenv("CARE_ORDER_CANCELLATION_TEST_CONTROL"))
		res, err := client.Do(r)
		require.NoError(t, err)
		res.Body.Close()
		require.Equal(t, 204, res.StatusCode)
	}
	assertOrder := func(id uuid.UUID, active bool, state string, tombstones int) {
		t.Helper()
		r, err := http.NewRequestWithContext(ctx, "GET", origin+"/contract-tests/cancellation-state/"+id.String(), nil)
		require.NoError(t, err)
		r.Header.Set("X-Contract-Token", os.Getenv("CARE_ORDER_CANCELLATION_TEST_CONTROL"))
		res, err := client.Do(r)
		require.NoError(t, err)
		defer res.Body.Close()
		require.Equal(t, 200, res.StatusCode)
		var out struct {
			Active     bool   `json:"active"`
			State      string `json:"state"`
			Tombstones int    `json:"tombstones"`
		}
		require.NoError(t, json.NewDecoder(res.Body).Decode(&out))
		require.Equal(t, active, out.Active)
		require.Equal(t, state, out.State)
		require.Equal(t, tombstones, out.Tombstones)
	}
	call := func(id uuid.UUID, method, token, key string) (int, domain.IntakeReleaseStatus) {
		t.Helper()
		var body io.Reader
		if method == "POST" {
			body = strings.NewReader(`{"reason":"Operator confirmed interrupted intake"}`)
		}
		r, err := http.NewRequestWithContext(ctx, method, care.URL+"/api/v1/admin/returns/intakes/"+id.String()+"/cancellation", body)
		require.NoError(t, err)
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", key)
		res, err := client.Do(r)
		require.NoError(t, err)
		defer res.Body.Close()
		raw, err := io.ReadAll(io.LimitReader(res.Body, 8192))
		require.NoError(t, err)
		require.NotContains(t, string(raw), "Operator confirmed")
		var out struct {
			Data domain.IntakeReleaseStatus `json:"data"`
		}
		if res.StatusCode == 200 || res.StatusCode == 202 {
			require.NoError(t, json.Unmarshal(raw, &out))
		}
		return res.StatusCode, out.Data
	}
	provider, err := returns.NewHTTPOrderClient(origin, strings.Repeat("c", 32), nil)
	require.NoError(t, err)
	admission, err := returns.NewHTTPOrderAdmissionClient(origin, strings.Repeat("w", 32), nil)
	require.NoError(t, err)
	release, err := returns.NewHTTPOrderReleaseClient(origin, strings.Repeat("x", 32), false)
	require.NoError(t, err)
	owner, err := uuid.Parse(os.Getenv("CARE_ORDER_CONTRACT_TEST_OWNER"))
	require.NoError(t, err)
	staffToken := sign("EMPLOYEE", []string{"RETURN_CASE_VIEW#GLOBAL", "RETURN_CASE_REVIEW#GLOBAL", "ORDER_VIEW#BRANCH#BR-01", "CATALOG_VIEW#CHANNEL#WEB"})
	for _, scenario := range []string{"lost-acknowledgement", "proof-unavailable", "before-admission"} {
		t.Run(scenario, func(t *testing.T) {
			control(false, false)
			order, err := provider.GetReturnContext(ctx, os.Getenv("CARE_ORDER_CONTRACT_TEST_ORDER"))
			require.NoError(t, err)
			input := returns.CreateInput{ActorID: owner, OrderID: order.OrderID, Resolution: "RETURN_AND_REFUND", ReasonCode: "DAMAGED", IdempotencyKey: uuid.NewString(), Lines: []returns.RequestedLine{{OrderLineID: order.Lines[0].OrderLineID, Quantity: 1}}}
			interrupted := &interruptedIntake{ReturnRepository: repo}
			service := returns.NewService(interrupted, provider, nil).WithAdmission(admission)
			before := &interruptedAdmission{}
			if scenario == "before-admission" {
				service.WithAdmission(before)
			}
			_, _, err = service.Create(ctx, input)
			require.Error(t, err)
			record := interrupted.record
			if scenario == "before-admission" {
				record = before.record
			}
			require.NotEqual(t, uuid.Nil, record.Case.ID)
			if scenario == "before-admission" {
				assertOrder(record.Case.ID, false, "ABSENT", 0)
			} else {
				assertOrder(record.Case.ID, true, "PENDING", 0)
			}
			key := uuid.NewString()
			code, _ := call(record.Case.ID, "POST", "", key)
			require.Equal(t, 401, code)
			code, _ = call(record.Case.ID, "POST", sign("EMPLOYEE", []string{"RETURN_CASE_VIEW#GLOBAL"}), key)
			require.Equal(t, 403, code)
			code, _ = call(record.Case.ID, "POST", sign("EMPLOYEE", []string{"RETURN_CASE_VIEW#GLOBAL", "RETURN_CASE_REVIEW#BRANCH#B1"}), key)
			require.Equal(t, 403, code)
			code, out := call(record.Case.ID, "POST", staffToken, key)
			require.Equal(t, 202, code)
			require.Equal(t, "PENDING", out.Status)
			code, _ = call(record.Case.ID, "POST", staffToken, key)
			require.Equal(t, 202, code)
			_, _, err = repo.Create(ctx, record)
			require.ErrorIs(t, err, domain.ErrConflict)
			_, _, err = service.Create(ctx, input)
			require.ErrorIs(t, err, domain.ErrConflict)
			control(scenario == "proof-unavailable", scenario == "lost-acknowledgement")
			ProcessIntakeReleases(ctx, repo, release)
			status, err := repo.IntakeReleaseStatus(ctx, record.Case.ID)
			require.NoError(t, err)
			if scenario == "before-admission" {
				require.Equal(t, "CONFIRMED", status.Status)
				assertOrder(record.Case.ID, false, "ABSENT", 1)
			} else {
				require.Equal(t, "PENDING", status.Status)
				require.Nil(t, status.ConfirmedAt)
				if scenario == "proof-unavailable" {
					assertOrder(record.Case.ID, true, "PENDING", 0)
				} else {
					assertOrder(record.Case.ID, false, "CANCELLED", 1)
				}
				control(false, false)
				// New repository represents a restarted process; use real scheduled backoff.
				restarted := postgres.NewReturnRepository(pool)
				require.Eventually(t, func() bool {
					ProcessIntakeReleases(ctx, restarted, release)
					status, err = restarted.IntakeReleaseStatus(ctx, record.Case.ID)
					return err == nil && status.Status == "CONFIRMED"
				}, 8*time.Second, 100*time.Millisecond)
				require.Equal(t, 2, status.Attempts)
				assertOrder(record.Case.ID, false, "CANCELLED", 1)
			}
			require.NoError(t, err)
			require.ErrorIs(t, admission.AdmitReturn(ctx, record), domain.ErrConflict)
			code, out = call(record.Case.ID, "GET", staffToken, key)
			require.Equal(t, 200, code)
			require.Equal(t, "CONFIRMED", out.Status)
			code, out = call(record.Case.ID, "POST", staffToken, key)
			require.Equal(t, 200, code)
			require.Equal(t, "CONFIRMED", out.Status)
			ProcessIntakeReleases(ctx, repo, release)
			final, err := repo.IntakeReleaseStatus(ctx, record.Case.ID)
			require.NoError(t, err)
			require.Equal(t, status.Attempts, final.Attempts)
		})
	}
	var cases, jobs, audits int
	require.NoError(t, pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM return_cases),(SELECT count(*) FROM return_intake_release_jobs),(SELECT count(*) FROM audit_logs WHERE action='RETURN_INTAKE_FENCED')`).Scan(&cases, &jobs, &audits))
	require.Zero(t, cases)
	require.Equal(t, 3, jobs)
	require.Equal(t, 3, audits)
}

// Ephemeral synthetic issuer: exercises the production RS256/JWKS validator,
// never a mocked employee authenticator or a real Identity account.
func cancellationStaffJWT(t *testing.T) (httpapi.StaffAuthenticator, func(string, []string) string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	jwks := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{"kty": "RSA", "kid": "cancellation-contract", "use": "sig", "alg": "RS256", "n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()), "e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes())}}})
	}))
	t.Cleanup(jwks.Close)
	auth, err := httpapi.NewJWTStaffAuthenticator(jwks.URL+"/realm", "omama-api", jwks.URL+"/jwks")
	require.NoError(t, err)
	actor := uuid.NewString()
	return auth, func(principal string, grants []string) string {
		header, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": "cancellation-contract", "typ": "JWT"})
		body, _ := json.Marshal(map[string]any{"iss": jwks.URL + "/realm", "sub": "synthetic-staff", "aud": "omama-api", "typ": "Bearer", "user_id": actor, "principal_type": principal, "permission_grants": grants, "iat": time.Now().Add(-time.Second).Unix(), "exp": time.Now().Add(3 * time.Minute).Unix()})
		unsigned := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(body)
		digest := sha256.Sum256([]byte(unsigned))
		signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
		require.NoError(t, err)
		return unsigned + "." + base64.RawURLEncoding.EncodeToString(signature)
	}
}

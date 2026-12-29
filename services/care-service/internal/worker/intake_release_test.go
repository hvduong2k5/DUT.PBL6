package worker

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omamx/care-service/internal/repository/postgres"
	"github.com/omamx/care-service/internal/returns"
	"github.com/omamx/care-service/migrations"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestIntakeReleaseWorkerRecoversLostOrderAcknowledgement(t *testing.T) {
	dsn := os.Getenv("CARE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("CARE_TEST_DATABASE_URL required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	admin, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	defer admin.Close()
	schema := "care_release_worker_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err = admin.Exec(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize())
	require.NoError(t, err)
	defer func() {
		_, err := admin.Exec(context.Background(), "DROP SCHEMA "+pgx.Identifier{schema}.Sanitize()+" CASCADE")
		require.NoError(t, err)
	}()
	cfg, err := pgxpool.ParseConfig(dsn)
	require.NoError(t, err)
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	require.NoError(t, err)
	defer pool.Close()
	_, err = migrations.Apply(ctx, pool)
	require.NoError(t, err)
	id, order, customer := uuid.New(), uuid.NewString(), uuid.New()
	payload, _ := json.Marshal(map[string]any{"Case": map[string]string{"order_id": order}})
	_, err = pool.Exec(ctx, `INSERT INTO return_create_intents(customer_id,key_hash,request_hash,case_id,payload) VALUES($1,repeat('a',64),repeat('b',64),$2,$3)`, customer, id, payload)
	require.NoError(t, err)
	repo := postgres.NewReturnRepository(pool)
	_, err = repo.RequestIntakeRelease(ctx, id, uuid.New(), "Evidence expired", uuid.NewString())
	require.NoError(t, err)
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "intake-release:"+id.String(), r.Header.Get("Idempotency-Key"))
		calls++
		w.Header().Set("Content-Type", "application/json")
		if calls == 1 {
			_, _ = w.Write([]byte(`{"data":`))
			return
		} // Order may have committed; acknowledgement is lost.
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]string{"contract_version": "care-return-intake-release.v1", "case_id": id.String(), "order_id": order, "status": "CONFIRMED"}})
	}))
	defer server.Close()
	client, err := returns.NewHTTPOrderClient(server.URL, strings.Repeat("x", 32), nil)
	require.NoError(t, err)
	ProcessIntakeReleases(ctx, repo, client)
	s, err := repo.IntakeReleaseStatus(ctx, id)
	require.NoError(t, err)
	require.Equal(t, "PENDING", s.Status)
	require.Nil(t, s.ConfirmedAt)
	_, err = pool.Exec(ctx, `UPDATE return_intake_release_jobs SET next_attempt_at=clock_timestamp(),version=version+1`)
	require.NoError(t, err)
	// New repository simulates process restart; no in-memory retry identity is needed.
	ProcessIntakeReleases(ctx, postgres.NewReturnRepository(pool), client)
	s, err = repo.IntakeReleaseStatus(ctx, id)
	require.NoError(t, err)
	require.Equal(t, "CONFIRMED", s.Status)
	require.Equal(t, 2, s.Attempts)
	ProcessIntakeReleases(ctx, repo, client)
	require.Equal(t, 2, calls)
}

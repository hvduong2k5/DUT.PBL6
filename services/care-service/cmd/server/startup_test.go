package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omamx/care-service/migrations"
	"github.com/stretchr/testify/require"
)

func TestServerChecksSchemaBeforeExternalDependencies(t *testing.T) {
	dsn := os.Getenv("CARE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set CARE_TEST_DATABASE_URL for actual startup subprocess verification")
	}
	buildCtx, done := context.WithTimeout(context.Background(), 180*time.Second)
	defer done()
	name := "care-startup-test"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	binary := filepath.Join(t.TempDir(), name)
	build := exec.CommandContext(buildCtx, "go", "build", "-buildvcs=false", "-o", binary, ".")
	output, err := build.CombinedOutput()
	require.NoError(t, err, "build startup test binary: %s", output)
	for _, state := range []string{"empty", "checksum mismatch", "current"} {
		t.Run(state, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			admin, err := pgxpool.New(ctx, dsn)
			require.NoError(t, err)
			defer admin.Close()
			schema := "care_startup_" + strings.ReplaceAll(uuid.NewString(), "-", "")
			_, err = admin.Exec(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize())
			require.NoError(t, err)
			defer func() {
				cleanup, done := context.WithTimeout(context.Background(), 5*time.Second)
				defer done()
				_, err := admin.Exec(cleanup, "DROP SCHEMA "+pgx.Identifier{schema}.Sanitize()+" CASCADE")
				require.NoError(t, err)
			}()
			cfg, err := pgxpool.ParseConfig(dsn)
			require.NoError(t, err)
			cfg.ConnConfig.RuntimeParams["search_path"] = schema
			// ConnString retains the original input, not mutated RuntimeParams.
			childDSN := dsn + " search_path=" + schema
			if address, err := url.Parse(dsn); err == nil && (address.Scheme == "postgres" || address.Scheme == "postgresql") {
				query := address.Query()
				query.Set("search_path", schema)
				address.RawQuery = query.Encode()
				childDSN = address.String()
			}
			pool, err := pgxpool.NewWithConfig(ctx, cfg)
			require.NoError(t, err)
			defer pool.Close()
			if state != "empty" {
				_, err = migrations.Apply(ctx, pool)
				require.NoError(t, err)
			}
			if state == "checksum mismatch" {
				_, err = pool.Exec(ctx, `UPDATE care_schema_migrations SET name='private-ledger-value',checksum_sha256=repeat('0',64) WHERE version=1`)
				require.NoError(t, err)
			}
			var calls atomic.Int32
			trap := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.Header().Set("Content-Type", "application/xml")
				w.WriteHeader(403)
				_, _ = w.Write([]byte(`<Error><Code>AccessDenied</Code><Message>isolated startup trap</Message></Error>`))
			}))
			defer trap.Close()
			runCtx, stop := context.WithTimeout(ctx, 10*time.Second)
			defer stop()
			command := exec.CommandContext(runCtx, binary)
			// Deliberately do not inherit application credentials, OTLP endpoints or flags.
			command.Env = []string{"ENVIRONMENT=development", "CARE_INTERNAL_TOKEN=isolated-schema-startup-token-32bytes", "DATABASE_URL=" + childDSN, "S3_ENDPOINT=" + trap.Listener.Addr().String(), "S3_PUBLIC_ENDPOINT=" + trap.Listener.Addr().String(), "S3_USE_SSL=false", "S3_AUTO_CREATE_BUCKET=true", "S3_BUCKET=care-startup-test", "S3_ACCESS_KEY=isolated-access", "S3_SECRET_KEY=isolated-secret", "HTTP_PORT=0"}
			for _, key := range []string{"SYSTEMROOT", "WINDIR", "TEMP", "TMP"} {
				if value := os.Getenv(key); value != "" {
					command.Env = append(command.Env, key+"="+value)
				}
			}
			output, err := command.CombinedOutput()
			require.Error(t, err, "server must stop at the intended test gate")
			require.NoError(t, runCtx.Err(), "startup should fail promptly, not time out: %s", output)
			require.NotContains(t, string(output), "private-ledger-value")
			if state == "current" {
				require.Greater(t, calls.Load(), int32(0), "valid schema must reach the controlled storage probe: %s", output)
				require.NotContains(t, string(output), "Care schema verification failed")
			} else {
				require.Zero(t, calls.Load(), "schema failure must precede object storage and workers")
				require.Contains(t, string(output), "Care schema verification failed")
			}
		})
	}
}

func TestMediaScratch(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, checkMediaScratch(dir))
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Empty(t, entries)
	require.Error(t, checkMediaScratch(filepath.Join(dir, "unmounted")))
}

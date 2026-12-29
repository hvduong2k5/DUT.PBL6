package worker

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/migrations"
	"github.com/stretchr/testify/require"
	"os"
	"strings"
	"testing"
	"time"
)

type cleanupStorage struct {
	domain.ObjectStorage
	removed []string
	fail    bool
}

func (s *cleanupStorage) Remove(_ context.Context, key string) error {
	if s.fail {
		return errors.New("provider failed")
	}
	s.removed = append(s.removed, key)
	return nil
}

func TestIntegrationFinalizationCleanup(t *testing.T) {
	dsn := os.Getenv("CARE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set CARE_TEST_DATABASE_URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	admin, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	defer admin.Close()
	schema := "care_cleanup_it_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err = admin.Exec(ctx, "CREATE SCHEMA "+schema)
	require.NoError(t, err)
	defer func() {
		_, err := admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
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
	id, source, key, winner := uuid.New(), "care/upload/"+uuid.NewString(), "care/verified-candidates/"+uuid.NewString(), "care/verified-candidates/"+uuid.NewString()
	_, err = pool.Exec(ctx, `INSERT INTO media_files(id,owner_id,purpose,provider,bucket,object_key,original_filename,declared_mime_type,declared_size_bytes,status,scan_status,expires_at)
        VALUES($1,$2,'RETURN_EVIDENCE','S3','private',$3,'proof.png','image/png',10,'ATTACHED','CLEAN',NOW()+interval '1 day')`, id, uuid.New(), winner)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO media_finalizations(object_key,media_id,source_key,state,publish_before,source_delete_after,next_cleanup_at)
        VALUES($1,$3,$4,'PENDING',NOW()-interval '1 hour',NOW()-interval '1 hour',NOW()-interval '1 hour'),
              ($2,$3,$4,'PUBLISHED',NOW()-interval '1 hour',NOW()-interval '1 hour',NOW()-interval '1 hour')`, key, winner, id, source)
	require.NoError(t, err)
	storage := &cleanupStorage{fail: true}
	worker := NewMediaCleanup(pool, storage, time.Minute, 100)
	require.ErrorIs(t, worker.cleanupFinalizations(ctx), domain.ErrDependencyUnavailable)
	var state string
	require.NoError(t, pool.QueryRow(ctx, `SELECT state FROM media_finalizations WHERE object_key=$1`, key).Scan(&state))
	require.Equal(t, "ABANDONED", state)
	storage.fail = false
	_, err = pool.Exec(ctx, `UPDATE media_finalizations SET next_cleanup_at=NOW()-interval '1 second'`)
	require.NoError(t, err)
	require.NoError(t, worker.cleanupFinalizations(ctx))
	require.Contains(t, storage.removed, key)
	require.Contains(t, storage.removed, source)
	require.NotContains(t, storage.removed, winner)
	require.NoError(t, pool.QueryRow(ctx, `SELECT state FROM media_finalizations WHERE object_key=$1`, key).Scan(&state))
	require.Equal(t, "ABANDONED", state)
	// A late/ambiguous write is swept again; successful deletion is not forgotten.
	storage.removed = nil
	_, err = pool.Exec(ctx, `UPDATE media_finalizations SET next_cleanup_at=NOW()-interval '1 second'`)
	require.NoError(t, err)
	require.NoError(t, worker.cleanupFinalizations(ctx))
	require.Contains(t, storage.removed, key)
	require.Contains(t, storage.removed, source)
	require.NotContains(t, storage.removed, winner)

	// Even if scheduled early, an active publication lease cannot be swept.
	active := "care/verified-candidates/" + uuid.NewString()
	_, err = pool.Exec(ctx, `INSERT INTO media_finalizations(object_key,media_id,source_key,publish_before,source_delete_after,next_cleanup_at)
		VALUES($1,$2,$3,NOW()+interval '1 minute',NOW()+interval '1 hour',NOW()-interval '1 second')`, active, id, source)
	require.NoError(t, err)
	storage.removed = nil
	require.NoError(t, worker.cleanupFinalizations(ctx))
	require.NotContains(t, storage.removed, active)

	// Keep still-live source capabilities untouched, even when another candidate
	// is eligible for cleanup. A reference invariant violation must fail closed.
	_, err = pool.Exec(ctx, `UPDATE media_finalizations SET source_delete_after=NOW()+interval '1 hour',next_cleanup_at=NOW()-interval '1 second'`)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE media_finalizations SET state='ABANDONED' WHERE object_key=$1`, winner)
	require.NoError(t, err)
	storage.removed = nil
	require.ErrorIs(t, worker.cleanupFinalizations(ctx), domain.ErrConflict)
	require.NotContains(t, storage.removed, source)
	require.NotContains(t, storage.removed, winner)
	require.NotContains(t, storage.removed, active)
}

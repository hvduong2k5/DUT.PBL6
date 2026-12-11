package postgres

import (
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestIntegrationMediaFinalizationPublication(t *testing.T) {
	ctx, pool := returnTestPool(t)
	repo := NewMediaRepository(pool)
	create := func() domain.MediaFile {
		now := time.Now().UTC()
		file, _, err := repo.CreatePending(ctx, domain.CreateMediaRecord{
			File: domain.MediaFile{ID: uuid.New(), OwnerID: uuid.New(), Purpose: domain.MediaPurposeReturnEvidence,
				Provider: "S3", Bucket: "private", ObjectKey: "care/uploads/" + uuid.NewString(), OriginalFilename: "proof.png",
				DeclaredMIMEType: "image/png", DeclaredSize: 100, Status: domain.MediaStatusPendingUpload, ScanStatus: domain.ScanStatusPending,
				Version: 1, CreatedAt: now, UpdatedAt: now, ExpiresAt: now.Add(time.Hour)},
			IdempotencyKey: uuid.NewString(), RequestHash: strings.Repeat("a", 64), IdempotencyExpiry: now.Add(time.Hour)})
		require.NoError(t, err)
		return file
	}
	object := domain.StoredObject{Size: 100, ContentType: "image/png", ChecksumSHA256: strings.Repeat("b", 64), ETag: "captured-etag"}
	begin := func(file domain.MediaFile) string {
		key := "care/verified-candidates/" + uuid.NewString()
		source, err := repo.BeginFinalization(ctx, file.ID, file.OwnerID, key, time.Now().Add(time.Minute))
		require.NoError(t, err)
		require.Equal(t, file.ObjectKey, source)
		return key
	}
	t.Run("concurrent winners and lost acknowledgement replay", func(t *testing.T) {
		file := create()
		keys := []string{begin(file), begin(file)}
		var wg sync.WaitGroup
		results := make([]domain.MediaFile, 2)
		failures := make([]error, 2)
		for i := range keys {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				results[i], failures[i] = repo.PublishFinalization(ctx, file.ID, file.OwnerID, keys[i], object)
			}(i)
		}
		wg.Wait()
		require.NoError(t, failures[0])
		require.NoError(t, failures[1])
		require.Equal(t, results[0].ObjectKey, results[1].ObjectKey)
		require.Contains(t, keys, results[0].ObjectKey)
		require.NotEqual(t, file.ObjectKey, results[0].ObjectKey)
		require.Equal(t, object.ChecksumSHA256, results[0].ChecksumSHA256)
		replay, err := repo.PublishFinalization(ctx, file.ID, file.OwnerID, keys[0], object)
		require.NoError(t, err)
		require.Equal(t, results[0].ObjectKey, replay.ObjectKey)
		var scans, published int
		require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM media_scan_results WHERE media_id=$1`, file.ID).Scan(&scans))
		require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM media_finalizations WHERE media_id=$1 AND state='PUBLISHED'`, file.ID).Scan(&published))
		require.Equal(t, 1, scans)
		require.Equal(t, 1, published)
	})
	for _, state := range []string{"ABANDONED", "EXPIRED_LEASE", "DELETED", "EXPIRED_FILE"} {
		t.Run(state, func(t *testing.T) {
			file := create()
			key := begin(file)
			switch state {
			case "ABANDONED":
				_, err := pool.Exec(ctx, `UPDATE media_finalizations SET state='ABANDONED' WHERE object_key=$1`, key)
				require.NoError(t, err)
			case "EXPIRED_LEASE":
				_, err := pool.Exec(ctx, `UPDATE media_finalizations SET publish_before=NOW()-interval '1 second' WHERE object_key=$1`, key)
				require.NoError(t, err)
			case "DELETED":
				_, err := repo.DeleteUnattached(ctx, file.ID, file.OwnerID)
				require.NoError(t, err)
			case "EXPIRED_FILE":
				_, err := pool.Exec(ctx, `UPDATE media_files SET expires_at=NOW()-interval '1 second' WHERE id=$1`, file.ID)
				require.NoError(t, err)
			}
			_, err := repo.PublishFinalization(ctx, file.ID, file.OwnerID, key, object)
			require.ErrorIs(t, err, domain.ErrMediaNotReady)
			actual, err := repo.GetOwned(ctx, file.ID, file.OwnerID)
			require.NoError(t, err)
			require.Equal(t, file.ObjectKey, actual.ObjectKey)
		})
	}
	t.Run("unregistered candidate and wrong owner fail closed", func(t *testing.T) {
		file := create()
		_, err := repo.PublishFinalization(ctx, file.ID, file.OwnerID, "care/verified-candidates/"+uuid.NewString(), object)
		require.ErrorIs(t, err, domain.ErrMediaNotReady)
		_, err = repo.BeginFinalization(ctx, file.ID, uuid.New(), "care/verified-candidates/"+uuid.NewString(), time.Now().Add(time.Minute))
		require.ErrorIs(t, err, domain.ErrNotFound)
	})
	t.Run("scan audit failure rolls back publication", func(t *testing.T) {
		file := create()
		key := begin(file)
		_, err := pool.Exec(ctx, `CREATE FUNCTION fail_scan() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'scan audit unavailable'; END $$;
            CREATE TRIGGER fail_scan BEFORE INSERT ON media_scan_results FOR EACH ROW EXECUTE FUNCTION fail_scan()`)
		require.NoError(t, err)
		_, err = repo.PublishFinalization(ctx, file.ID, file.OwnerID, key, object)
		require.Error(t, err)
		actual, err := repo.GetOwned(ctx, file.ID, file.OwnerID)
		require.NoError(t, err)
		require.Equal(t, file.ObjectKey, actual.ObjectKey)
		var state string
		require.NoError(t, pool.QueryRow(ctx, `SELECT state FROM media_finalizations WHERE object_key=$1`, key).Scan(&state))
		require.Equal(t, "PENDING", state)
		_, err = pool.Exec(ctx, `DROP TRIGGER fail_scan ON media_scan_results; DROP FUNCTION fail_scan()`)
		require.NoError(t, err)
		_, err = repo.PublishFinalization(ctx, file.ID, file.OwnerID, key, object)
		require.NoError(t, err)
	})
	t.Run("rollback refuses to discard published references", func(t *testing.T) {
		sql, err := os.ReadFile("../../../migrations/000006_media_finalization.down.sql")
		require.NoError(t, err)
		body := strings.TrimSpace(string(sql))
		body = strings.TrimSpace(strings.TrimPrefix(body, "BEGIN;"))
		body = strings.TrimSpace(strings.TrimSuffix(body, "COMMIT;"))
		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		_, err = tx.Exec(ctx, body)
		require.ErrorContains(t, err, "Published media requires an explicit rollback reconciliation")
		require.NoError(t, tx.Rollback(ctx))
		var count int
		require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM media_finalizations WHERE state='PUBLISHED'`).Scan(&count))
		require.Positive(t, count)
	})
}

// Compile-time assertion: the production repository supports the only active
// completion protocol; no metadata-only readiness method remains.
var _ domain.MediaFinalizationRepository = (*MediaRepository)(nil)

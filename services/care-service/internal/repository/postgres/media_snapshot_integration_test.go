package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/infrastructure/storage"
	"github.com/omamx/care-service/internal/media"
	"github.com/stretchr/testify/require"
	"image"
	"image/png"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

type inspectingScanner struct {
	inspect func(context.Context, string) error
}

func (s inspectingScanner) Scan(ctx context.Context, key string, _ domain.StoredObject) error {
	return s.inspect(ctx, key)
}

func TestIntegrationCompletePublishesExactScannedSnapshot(t *testing.T) {
	endpoint := os.Getenv("CARE_S3_VERIFY_TEST_ENDPOINT")
	if endpoint == "" {
		t.Skip("set CARE_S3_VERIFY_TEST_ENDPOINT")
	}
	host, _, err := net.SplitHostPort(endpoint)
	require.NoError(t, err)
	require.Equal(t, "127.0.0.1", host)
	ctx, pool := returnTestPool(t)
	client, err := minio.New(endpoint, &minio.Options{Creds: credentials.NewStaticV4("carelocaladmin", "carelocaladminsecret", ""), Region: "us-east-1"})
	require.NoError(t, err)
	bucket := "care-finalize-" + uuid.NewString()
	require.NoError(t, client.MakeBucket(ctx, bucket, minio.MakeBucketOptions{}))
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for object := range client.ListObjects(cleanup, bucket, minio.ListObjectsOptions{Recursive: true}) {
			require.NoError(t, object.Err)
			require.NoError(t, client.RemoveObject(cleanup, bucket, object.Key, minio.RemoveObjectOptions{}))
		}
		require.NoError(t, client.RemoveBucket(cleanup, bucket))
	})
	backend, err := storage.NewS3(storage.S3Config{Endpoint: endpoint, AccessKey: "carelocaladmin", SecretKey: "carelocaladminsecret", Bucket: bucket, Region: "us-east-1"})
	require.NoError(t, err)
	var data bytes.Buffer
	require.NoError(t, png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 2, 2))))
	digest := sha256.Sum256(data.Bytes())
	expectedHash := hex.EncodeToString(digest[:])
	repository := NewMediaRepository(pool)
	var scanned string
	scanner := inspectingScanner{func(ctx context.Context, key string) error {
		// The ledger must already exist before storage/scanner side effects.
		var state string
		require.NoError(t, pool.QueryRow(ctx, `SELECT state FROM media_finalizations WHERE object_key=$1`, key).Scan(&state))
		require.Equal(t, "PENDING", state)
		require.True(t, strings.HasPrefix(key, "care/verified-candidates/"))
		object, err := client.GetObject(ctx, bucket, key, minio.GetObjectOptions{})
		if err != nil {
			return err
		}
		defer object.Close()
		actual, err := io.ReadAll(object)
		if err != nil {
			return err
		}
		require.Equal(t, data.Bytes(), actual)
		scanned = key
		return nil
	}}
	service := media.NewService(repository, backend, scanner, media.Config{Bucket: bucket, UploadTTL: 15 * time.Minute, AccessTTL: time.Minute, OrphanTTL: time.Hour})
	owner := uuid.New()
	create := func(key string) media.UploadSession {
		session, err := service.CreateUploadSession(ctx, media.CreateUploadInput{OwnerID: owner, Purpose: domain.MediaPurposeReturnEvidence, Filename: "proof.png", MIMEType: "image/png", SizeBytes: int64(data.Len()), ChecksumSHA256: expectedHash, IdempotencyKey: key})
		require.NoError(t, err)
		return session
	}
	upload := func(session media.UploadSession, value []byte) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPut, session.UploadURL, bytes.NewReader(value))
		require.NoError(t, err)
		for key, value := range session.Headers {
			req.Header.Set(key, value)
		}
		response, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
		require.NoError(t, err)
		response.Body.Close()
		require.Less(t, response.StatusCode, 300)
	}
	session := create(uuid.NewString())
	upload(session, data.Bytes())
	ready, err := service.Complete(ctx, owner, session.File.ID)
	require.NoError(t, err)
	require.Equal(t, scanned, ready.ObjectKey)
	require.Equal(t, expectedHash, ready.ChecksumSHA256)
	require.Equal(t, domain.MediaStatusReady, ready.Status)
	// A still-live original upload capability cannot alter the published bytes.
	upload(session, []byte("replaced source"))
	url, _, err := service.Access(ctx, owner, session.File.ID)
	require.NoError(t, err)
	response, err := (&http.Client{Timeout: 5 * time.Second}).Get(url)
	require.NoError(t, err)
	actual, err := io.ReadAll(response.Body)
	response.Body.Close()
	require.NoError(t, err)
	require.Equal(t, data.Bytes(), actual)
	replay, err := service.Complete(ctx, owner, session.File.ID)
	require.NoError(t, err)
	require.Equal(t, ready.ObjectKey, replay.ObjectKey)
	// Scanner failure never publishes or exposes the unscanned candidate.
	blocked := create(uuid.NewString())
	upload(blocked, data.Bytes())
	denied := media.NewService(repository, backend, inspectingScanner{func(context.Context, string) error { return errors.New("scanner unavailable") }}, media.Config{UploadTTL: 15 * time.Minute})
	_, err = denied.Complete(ctx, owner, blocked.File.ID)
	require.ErrorIs(t, err, domain.ErrDependencyUnavailable)
	pending, err := repository.GetOwned(ctx, blocked.File.ID, owner)
	require.NoError(t, err)
	require.Equal(t, domain.MediaStatusPendingUpload, pending.Status)
	require.Equal(t, blocked.File.ObjectKey, pending.ObjectKey)
	_, _, err = service.Access(ctx, owner, blocked.File.ID)
	require.ErrorIs(t, err, domain.ErrMediaNotReady)
}

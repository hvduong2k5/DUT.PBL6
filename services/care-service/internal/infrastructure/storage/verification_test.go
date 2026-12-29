package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/color"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
	"github.com/omamx/care-service/internal/domain"
	"github.com/stretchr/testify/require"
)

func verificationPNG(t *testing.T, c color.RGBA) []byte {
	t.Helper()
	value := image.NewRGBA(image.Rect(0, 0, 2, 2))
	value.Set(0, 0, c)
	var out bytes.Buffer
	require.NoError(t, png.Encode(&out, value))
	return out.Bytes()
}
func verificationDigest(value []byte) string {
	sum := sha256.Sum256(value)
	return hex.EncodeToString(sum[:])
}

func TestVerificationReadsBytesNotMetadataAndUsesIsolatedWrite(t *testing.T) {
	temporary := t.TempDir()
	t.Setenv("TEMP", temporary)
	t.Setenv("TMP", temporary)
	t.Setenv("TMPDIR", temporary)
	data := verificationPNG(t, color.RGBA{R: 255, A: 255})
	var mu sync.Mutex
	writes := make(map[string][]byte)
	writtenObjects := func() map[string][]byte {
		mu.Lock()
		defer mu.Unlock()
		result := make(map[string][]byte, len(writes))
		for key, value := range writes {
			result[key] = append([]byte(nil), value...)
		}
		return result
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", `"source-etag"`)
		w.Header().Set("Last-Modified", time.Now().UTC().Format(http.TimeFormat))
		w.Header().Set("Content-Type", "application/pdf") // forged metadata; bytes are PNG
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.Header().Set("X-Amz-Meta-Sha256", strings.Repeat("a", 64)) // forged user metadata
		switch r.Method {
		case http.MethodHead:
			w.WriteHeader(200)
		case http.MethodGet:
			require.Equal(t, `"source-etag"`, r.Header.Get("If-Match"))
			_, _ = w.Write(data)
		case http.MethodPut:
			require.True(t, strings.Contains(r.URL.Path, "/"+verifiedPrefix))
			require.Equal(t, "*", r.Header.Get("If-None-Match"))
			var reader io.Reader = r.Body
			if strings.Contains(r.Header.Get("Content-Encoding"), "aws-chunked") || strings.HasPrefix(r.Header.Get("X-Amz-Content-Sha256"), "STREAMING-") {
				reader = httputil.NewChunkedReader(r.Body)
			}
			value, err := io.ReadAll(reader)
			require.NoError(t, err)
			mu.Lock()
			writes[r.URL.Path] = value
			mu.Unlock()
			w.Header().Del("Content-Length")
			w.WriteHeader(200)
		default:
			t.Errorf("unexpected method %s", r.Method)
		}
	}))
	defer server.Close()
	s, err := NewS3(S3Config{Endpoint: strings.TrimPrefix(server.URL, "http://"), AccessKey: "fixture-access", SecretKey: "fixture-secret", Bucket: "fixture-bucket", Region: "us-east-1"})
	require.NoError(t, err)
	expected := domain.StoredObject{Size: int64(len(data)), ContentType: "image/png"}
	for range 2 {
		candidate, err := s.VerifyAndSnapshot(context.Background(), "uploads/source", expected)
		require.NoError(t, err)
		require.Equal(t, verificationDigest(data), candidate.Object.ChecksumSHA256)
		require.NotEqual(t, strings.Repeat("a", 64), candidate.Object.ChecksumSHA256)
		_, _, err = s.PresignUpload(context.Background(), candidate.ObjectKey, "image/png", "", time.Minute)
		require.ErrorIs(t, err, domain.ErrMediaPolicy)
	}
	require.Len(t, writtenObjects(), 2)
	for _, value := range writtenObjects() {
		require.Equal(t, data, value)
	}
	_, err = s.VerifyAndSnapshot(context.Background(), "uploads/source", domain.StoredObject{Size: int64(len(data)), ContentType: "image/png", ChecksumSHA256: strings.Repeat("a", 64)})
	require.ErrorIs(t, err, domain.ErrMediaPolicy)
	require.Len(t, writtenObjects(), 2)
	_, err = s.VerifyAndSnapshot(context.Background(), "uploads/source", domain.StoredObject{Size: int64(len(data)), ContentType: "image/jpeg"})
	require.ErrorIs(t, err, domain.ErrMediaPolicy)
	require.Len(t, writtenObjects(), 2)
	remaining, err := os.ReadDir(temporary)
	require.NoError(t, err)
	require.Empty(t, remaining)
}

func TestVerificationRejectsChangedSourceAndStorageFailures(t *testing.T) {
	data := verificationPNG(t, color.RGBA{R: 255, A: 255})
	for _, failure := range []string{"head-size", "source-changed", "truncated", "write-error"} {
		t.Run(failure, func(t *testing.T) {
			var writes atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("ETag", `"known-etag"`)
				w.Header().Set("Last-Modified", time.Now().UTC().Format(http.TimeFormat))
				w.Header().Set("Content-Type", "image/png")
				switch r.Method {
				case http.MethodHead:
					size := len(data)
					if failure == "head-size" {
						size++
					}
					w.Header().Set("Content-Length", strconv.Itoa(size))
				case http.MethodGet:
					if failure == "source-changed" {
						w.WriteHeader(http.StatusPreconditionFailed)
						return
					}
					w.Header().Set("Content-Length", strconv.Itoa(len(data)))
					if failure == "truncated" {
						_, _ = w.Write(data[:len(data)-1])
					} else {
						_, _ = w.Write(data)
					}
				case http.MethodPut:
					writes.Add(1)
					w.WriteHeader(http.StatusForbidden)
					_, _ = w.Write([]byte("<Error><Code>AccessDenied</Code><Message>private-provider-information</Message></Error>"))
				}
			}))
			defer server.Close()
			s, err := NewS3(S3Config{Endpoint: strings.TrimPrefix(server.URL, "http://"), AccessKey: "fixture", SecretKey: "fixture", Bucket: "fixture-bucket", Region: "us-east-1"})
			require.NoError(t, err)
			_, err = s.VerifyAndSnapshot(context.Background(), "uploads/source", domain.StoredObject{Size: int64(len(data)), ContentType: "image/png"})
			if failure == "head-size" {
				require.ErrorIs(t, err, domain.ErrMediaPolicy)
			} else {
				require.ErrorIs(t, err, domain.ErrDependencyUnavailable)
			}
			require.NotContains(t, err.Error(), "private-provider-information")
			if failure != "write-error" {
				require.Zero(t, writes.Load())
			}
		})
	}
}

func TestVerificationRejectsUnsafeRequestsBeforeStorage(t *testing.T) {
	s, err := NewS3(S3Config{Endpoint: "127.0.0.1:1", AccessKey: "fixture", SecretKey: "fixture", Bucket: "fixture-bucket", Region: "us-east-1"})
	require.NoError(t, err)
	for _, expected := range []domain.StoredObject{{Size: 0, ContentType: "image/png"}, {Size: maximumVerificationBytes + 1, ContentType: "video/mp4"}, {Size: 1, ContentType: "text/html"}, {Size: 1, ContentType: "image/png", ChecksumSHA256: "not-a-digest"}} {
		_, err := s.VerifyAndSnapshot(context.Background(), "uploads/source", expected)
		require.ErrorIs(t, err, domain.ErrMediaPolicy)
	}
	_, err = s.VerifyAndSnapshot(context.Background(), verifiedPrefix+"already-verified", domain.StoredObject{Size: 1, ContentType: "image/png"})
	require.ErrorIs(t, err, domain.ErrMediaPolicy)
	for _, key := range []string{verifiedPrefix + "direct", "care/uploads/../verified-candidates/normalized", "care/verified-candidates"} {
		_, _, err := s.PresignUpload(context.Background(), key, "image/png", "", time.Minute)
		require.ErrorIs(t, err, domain.ErrMediaPolicy)
	}
}

// Opt-in provider test: never use production endpoints or credentials. The runner
// creates one random bucket and cleans only that bucket's test objects.
func TestIntegrationVerifiedSnapshotWithRealS3(t *testing.T) {
	endpoint := os.Getenv("CARE_S3_VERIFY_TEST_ENDPOINT")
	if endpoint == "" {
		t.Skip("set CARE_S3_VERIFY_TEST_ENDPOINT to disposable loopback SeaweedFS S3")
	}
	host, _, err := net.SplitHostPort(endpoint)
	require.NoError(t, err)
	require.Equal(t, "127.0.0.1", host)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	bucket := "care-verify-" + strings.ReplaceAll(uuid.NewString(), "-", "")
	s, err := NewS3(S3Config{Endpoint: endpoint, PublicEndpoint: endpoint, AccessKey: "carelocaladmin", SecretKey: "carelocaladminsecret", Bucket: bucket, Region: "us-east-1", AutoCreateBucket: true})
	require.NoError(t, err)
	require.NoError(t, s.EnsureBucket(ctx))
	t.Cleanup(func() {
		cleanup, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		for object := range s.client.ListObjects(cleanup, bucket, minio.ListObjectsOptions{Recursive: true}) {
			if object.Err != nil {
				t.Error("list disposable bucket failed")
				return
			}
			if err := s.client.RemoveObject(cleanup, bucket, object.Key, minio.RemoveObjectOptions{}); err != nil {
				t.Error("remove disposable object failed")
			}
		}
		if err := s.client.RemoveBucket(cleanup, bucket); err != nil {
			t.Error("remove disposable bucket failed")
		}
	})
	data := verificationPNG(t, color.RGBA{R: 255, A: 255})
	uploadURL, headers, err := s.PresignUpload(ctx, "uploads/source", "image/png", verificationDigest(data), time.Minute)
	require.NoError(t, err)
	put := func(body []byte) {
		request, err := http.NewRequestWithContext(ctx, http.MethodPut, uploadURL, bytes.NewReader(body))
		require.NoError(t, err)
		for key, value := range headers {
			request.Header.Set(key, value)
		}
		response, err := (&http.Client{Timeout: 5 * time.Second}).Do(request)
		require.NoError(t, err)
		defer response.Body.Close()
		require.Less(t, response.StatusCode, 300, "presigned upload rejected")
	}
	put(data)
	candidate, err := s.VerifyAndSnapshot(ctx, "uploads/source", domain.StoredObject{Size: int64(len(data)), ContentType: "image/png", ChecksumSHA256: verificationDigest(data)})
	require.NoError(t, err)
	require.Equal(t, verificationDigest(data), candidate.Object.ChecksumSHA256)
	// No anonymous read; only a short-lived signed URL can retrieve this private key.
	response, err := (&http.Client{Timeout: 5 * time.Second}).Get("http://" + endpoint + "/" + bucket + "/" + candidate.ObjectKey)
	require.NoError(t, err)
	_ = response.Body.Close()
	require.Equal(t, http.StatusForbidden, response.StatusCode)
	access, err := s.PresignDownload(ctx, candidate.ObjectKey, time.Minute)
	require.NoError(t, err)
	response, err = (&http.Client{Timeout: 5 * time.Second}).Get(access)
	require.NoError(t, err)
	view, err := io.ReadAll(response.Body)
	_ = response.Body.Close()
	require.NoError(t, err)
	require.Equal(t, data, view)
	// Replay the still-valid original capability with different bytes. The candidate
	// must remain the original bytes, not a mutable pointer to the upload key.
	changed := verificationPNG(t, color.RGBA{B: 255, A: 255})
	put(changed)
	writeOnce := minio.PutObjectOptions{ContentType: "image/png", DisableMultipart: true}
	writeOnce.SetMatchETagExcept("*")
	_, err = s.client.PutObject(ctx, bucket, candidate.ObjectKey, bytes.NewReader(changed), int64(len(changed)), writeOnce)
	require.Error(t, err)
	require.Equal(t, http.StatusPreconditionFailed, minio.ToErrorResponse(err).StatusCode)
	object, err := s.client.GetObject(ctx, bucket, candidate.ObjectKey, minio.GetObjectOptions{})
	require.NoError(t, err)
	snapshot, err := io.ReadAll(object)
	_ = object.Close()
	require.NoError(t, err)
	require.Equal(t, data, snapshot)
	_, _, err = s.PresignUpload(ctx, candidate.ObjectKey, "image/png", "", time.Minute)
	require.ErrorIs(t, err, domain.ErrMediaPolicy)
	// Metadata still carries the old declared digest, but actual replacement bytes
	// must not pass verification against that digest.
	_, err = s.VerifyAndSnapshot(ctx, "uploads/source", domain.StoredObject{Size: int64(len(changed)), ContentType: "image/png", ChecksumSHA256: verificationDigest(data)})
	require.ErrorIs(t, err, domain.ErrMediaPolicy)
}

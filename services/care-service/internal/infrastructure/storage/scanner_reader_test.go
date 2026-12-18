package storage

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestScannerReaderUsesOnlyConditionalPrivateCandidateRead(t *testing.T) {
	key := verifiedPrefix + uuid.NewString()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "GET", r.Method)
		require.Equal(t, "/private/"+key, r.URL.Path)
		require.Equal(t, `"expected-etag"`, r.Header.Get("If-Match"))
		w.Header().Set("ETag", `"expected-etag"`)
		w.Header().Set("Last-Modified", time.Now().UTC().Format(http.TimeFormat))
		w.Header().Set("Content-Length", "5")
		_, _ = io.WriteString(w, "proof")
	}))
	defer server.Close()
	backend, err := NewS3(S3Config{Endpoint: strings.TrimPrefix(server.URL, "http://"), PublicEndpoint: "unreachable.invalid", AccessKey: "test", SecretKey: "test-secret", Bucket: "private", Region: "us-east-1"})
	require.NoError(t, err)
	reader, err := backend.OpenVerifiedCandidate(context.Background(), key, domain.StoredObject{ETag: "expected-etag"})
	require.NoError(t, err)
	data, err := io.ReadAll(reader)
	reader.Close()
	require.NoError(t, err)
	require.Equal(t, "proof", string(data))
	_, err = backend.OpenVerifiedCandidate(context.Background(), "source", domain.StoredObject{ETag: "expected-etag"})
	require.ErrorIs(t, err, domain.ErrMediaPolicy)
}

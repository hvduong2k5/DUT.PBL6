package storage

import (
	"context"
	"io"
	"strings"

	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
	"github.com/omamx/care-service/internal/domain"
)

// No presigned/public locator is used. Conditional GET binds the read to the
// candidate ETag; the scanner separately verifies actual byte size and SHA-256.
func (s *S3) OpenVerifiedCandidate(ctx context.Context, key string, expected domain.StoredObject) (io.ReadCloser, error) {
	id, err := uuid.Parse(strings.TrimPrefix(key, verifiedPrefix))
	if err != nil || id == uuid.Nil || key != verifiedPrefix+id.String() || expected.ETag == "" {
		return nil, domain.ErrMediaPolicy
	}
	options := minio.GetObjectOptions{}
	if options.SetMatchETag(expected.ETag) != nil {
		return nil, domain.ErrMediaPolicy
	}
	object, err := s.client.GetObject(ctx, s.bucket, key, options)
	if err != nil {
		return nil, domain.ErrDependencyUnavailable
	}
	return object, nil
}

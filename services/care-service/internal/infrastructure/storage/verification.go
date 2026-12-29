package storage

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"strings"

	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
	"github.com/omamx/care-service/internal/domain"
)

const verifiedPrefix = "care/verified-candidates/"
const maximumVerificationBytes int64 = 100 << 20

// VerifiedSnapshot is a storage candidate, not a READY/CLEAN media record. The
// application must still scan this exact key and atomically publish its reference.
// Do not expose it to customers or delete it after an uncertain database commit.
type VerifiedSnapshot struct {
	ObjectKey string
	Object    domain.StoredObject
}

// VerifyAndSnapshot is the isolated storage-test convenience helper. Business
// completion must register a key durably and use SnapshotTo instead.
func (s *S3) VerifyAndSnapshot(ctx context.Context, sourceKey string, expected domain.StoredObject) (VerifiedSnapshot, error) {
	key := verifiedPrefix + uuid.NewString()
	object, err := s.SnapshotTo(ctx, sourceKey, key, expected)
	return VerifiedSnapshot{ObjectKey: key, Object: object}, err
}

// SnapshotTo requires the caller to durably register key before invoking storage.
func (s *S3) SnapshotTo(ctx context.Context, sourceKey, key string, expected domain.StoredObject) (domain.StoredObject, error) {
	result, err := s.snapshotTo(ctx, sourceKey, key, expected)
	return result.Object, err
}

func (s *S3) snapshotTo(ctx context.Context, sourceKey, key string, expected domain.StoredObject) (VerifiedSnapshot, error) {
	if !strings.HasPrefix(key, verifiedPrefix) || path.Clean(key) != key {
		return VerifiedSnapshot{}, domain.ErrMediaPolicy
	}
	if _, err := uuid.Parse(strings.TrimPrefix(key, verifiedPrefix)); err != nil {
		return VerifiedSnapshot{}, domain.ErrMediaPolicy
	}
	if sourceKey == "" || isVerifiedCandidateKey(sourceKey) || expected.Size < 1 || expected.Size > maximumVerificationBytes {
		return VerifiedSnapshot{}, domain.ErrMediaPolicy
	}
	expected.ContentType = strings.ToLower(strings.TrimSpace(expected.ContentType))
	if !allowedVerificationMIME(expected.ContentType) {
		return VerifiedSnapshot{}, domain.ErrMediaPolicy
	}
	if expected.ChecksumSHA256 != "" {
		decoded, err := hex.DecodeString(expected.ChecksumSHA256)
		if err != nil || len(decoded) != sha256.Size {
			return VerifiedSnapshot{}, domain.ErrMediaPolicy
		}
	}
	info, err := s.client.StatObject(ctx, s.bucket, sourceKey, minio.StatObjectOptions{})
	if err != nil {
		return VerifiedSnapshot{}, domain.ErrDependencyUnavailable
	}
	if info.Size != expected.Size || info.ETag == "" {
		return VerifiedSnapshot{}, domain.ErrMediaPolicy
	}
	options := minio.GetObjectOptions{}
	if err := options.SetMatchETag(info.ETag); err != nil {
		return VerifiedSnapshot{}, domain.ErrMediaPolicy
	}
	source, err := s.client.GetObject(ctx, s.bucket, sourceKey, options)
	if err != nil {
		return VerifiedSnapshot{}, domain.ErrDependencyUnavailable
	}
	defer source.Close()
	buffered := bufio.NewReader(io.LimitReader(source, expected.Size+1))
	header, err := buffered.Peek(512)
	if err != nil && err != io.EOF {
		return VerifiedSnapshot{}, domain.ErrDependencyUnavailable
	}
	detected := http.DetectContentType(header)
	if detected != expected.ContentType {
		return VerifiedSnapshot{}, domain.ErrMediaPolicy
	}
	// Spool to bounded local temporary storage rather than holding a 100 MiB video
	// in memory. Only this captured byte stream is hashed and sent to the new key.
	capture, err := os.CreateTemp("", "care-verify-*")
	if err != nil {
		return VerifiedSnapshot{}, domain.ErrDependencyUnavailable
	}
	defer func() { capture.Close(); _ = os.Remove(capture.Name()) }()
	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(capture, hash), buffered)
	if err != nil {
		return VerifiedSnapshot{}, domain.ErrDependencyUnavailable
	}
	if size != expected.Size {
		return VerifiedSnapshot{}, domain.ErrMediaPolicy
	}
	digest := hex.EncodeToString(hash.Sum(nil))
	if expected.ChecksumSHA256 != "" && !strings.EqualFold(expected.ChecksumSHA256, digest) {
		return VerifiedSnapshot{}, domain.ErrMediaPolicy
	}
	if _, err := capture.Seek(0, io.SeekStart); err != nil {
		return VerifiedSnapshot{}, domain.ErrDependencyUnavailable
	}
	put := minio.PutObjectOptions{ContentType: detected, UserMetadata: map[string]string{"sha256": digest}, DisableMultipart: true}
	put.SetMatchETagExcept("*")
	written, err := s.client.PutObject(ctx, s.bucket, key, capture, size, put)
	if err != nil {
		return VerifiedSnapshot{}, domain.ErrDependencyUnavailable
	}
	if written.Size != size || written.ETag == "" {
		return VerifiedSnapshot{}, fmt.Errorf("%w: candidate write size mismatch", domain.ErrDependencyUnavailable)
	}
	return VerifiedSnapshot{ObjectKey: key, Object: domain.StoredObject{Size: size, ContentType: detected, ChecksumSHA256: digest, ETag: written.ETag}}, nil
}

func isVerifiedCandidateKey(key string) bool {
	clean := path.Clean(key)
	return clean == strings.TrimSuffix(verifiedPrefix, "/") || strings.HasPrefix(clean, verifiedPrefix)
}

func allowedVerificationMIME(value string) bool {
	switch value {
	case "image/jpeg", "image/png", "image/webp", "video/mp4", "application/pdf":
		return true
	default:
		return false
	}
}

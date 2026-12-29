package app

import (
	"context"
	"errors"
	"strings"

	"github.com/omamx/order-service/internal/mediaprovider"
)

// EnableMediaFromEnv connects the media-service gRPC client when
// ORDER_MEDIA_GRPC is configured (for example media-service:9007).
// Without a target the service stays media-less and evidence calls return
// mediaprovider.ErrUnavailable, matching the previous behaviour.
func (s *Service) EnableMediaFromEnv() error {
	target := strings.TrimSpace(s.C.MediaGRPC)
	if target == "" {
		if strings.TrimSpace(s.C.MediaToken) != "" || strings.TrimSpace(s.C.MediaCAFile) != "" || strings.TrimSpace(s.C.MediaServerName) != "" {
			return errors.New("Media configuration requires ORDER_MEDIA_GRPC")
		}
		return nil
	}
	adapter, err := mediaprovider.Open(target, s.C.MediaToken, s.C.MediaCAFile, s.C.MediaServerName)
	if err != nil {
		return err
	}
	if adapter == nil {
		return nil
	}
	s.Media = adapter
	prior := s.PaymentClose
	s.PaymentClose = func() error {
		if prior != nil {
			_ = prior()
		}
		if adapter.Close != nil {
			return adapter.Close()
		}
		return nil
	}
	return nil
}

// ValidateAndBindEvidence verifies that each media file_id is READY for expectedPurpose
// and binds it to the target business entity (e.g. OrderRefund, B2BOrder).
func (s *Service) ValidateAndBindEvidence(ctx context.Context, fileIDs []string, expectedPurpose, entityType, entityID string) error {
	if len(fileIDs) == 0 {
		return nil
	}
	if s.Media == nil {
		return mediaprovider.ErrUnavailable
	}
	type validatedEvidence struct {
		id        string
		objectKey string
	}
	validated := make([]validatedEvidence, 0, len(fileIDs))
	for _, id := range fileIDs {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		res, err := s.Media.ValidateMedia(ctx, id, expectedPurpose)
		if err != nil {
			return err
		}
		validated = append(validated, validatedEvidence{id: id, objectKey: res.ObjectKey})
	}
	for _, v := range validated {
		if err := s.Media.BindMedia(ctx, v.id, v.objectKey, entityType, entityID); err != nil {
			return err
		}
	}
	return nil
}

// GetEvidenceDownloadURL requests a short-lived presigned download URL (15m default) from Media Service.
func (s *Service) GetEvidenceDownloadURL(ctx context.Context, fileID, userID, role string, expirySeconds int32) (mediaprovider.GetDownloadUrlResponse, error) {
	if s.Media == nil {
		return mediaprovider.GetDownloadUrlResponse{}, mediaprovider.ErrUnavailable
	}
	return s.Media.PresignedDownloadURL(ctx, fileID, userID, role, expirySeconds)
}

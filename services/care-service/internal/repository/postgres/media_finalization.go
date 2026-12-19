package postgres

import (
	"context"
	"encoding/hex"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/idgen"
)

func (r *MediaRepository) BeginFinalization(ctx context.Context, id, owner uuid.UUID, key string, uploadDeadline time.Time) (string, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	file, err := getMediaForUpdate(ctx, tx, id, owner)
	if err != nil {
		return "", err
	}
	// Locking and the database clock close expiry/delete/publication races.
	var valid bool
	err = tx.QueryRow(ctx, `SELECT clock_timestamp() < $1 AND clock_timestamp() < $2`, uploadDeadline, file.ExpiresAt).Scan(&valid)
	if err != nil {
		return "", err
	}
	if !valid || (file.Status != domain.MediaStatusPendingUpload && file.Status != domain.MediaStatusUploaded && file.Status != domain.MediaStatusScanning) {
		return "", domain.ErrMediaNotReady
	}
	_, err = tx.Exec(ctx, `INSERT INTO media_finalizations(object_key,media_id,source_key,publish_before,source_delete_after,next_cleanup_at)
        VALUES($1,$2,$3,LEAST($4, $5, clock_timestamp()+interval '3 minutes'),$4+interval '1 hour',clock_timestamp()+interval '1 hour')`,
		key, id, file.ObjectKey, uploadDeadline, file.ExpiresAt)
	if err != nil {
		return "", err
	}
	if err = tx.Commit(ctx); err != nil {
		return "", err
	}
	return file.ObjectKey, nil
}

func (r *MediaRepository) PublishFinalization(ctx context.Context, id, owner uuid.UUID, key string, object domain.StoredObject) (domain.MediaFile, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return domain.MediaFile{}, err
	}
	defer tx.Rollback(ctx)
	file, err := getMediaForUpdate(ctx, tx, id, owner)
	if err != nil {
		return domain.MediaFile{}, err
	}
	// Replay/losers return the committed winner, without deleting either key.
	if file.Status == domain.MediaStatusReady || file.Status == domain.MediaStatusAttached {
		return file, nil
	}
	if file.Status != domain.MediaStatusPendingUpload && file.Status != domain.MediaStatusUploaded && file.Status != domain.MediaStatusScanning {
		return domain.MediaFile{}, domain.ErrMediaNotReady
	}
	digest, decodeErr := hex.DecodeString(object.ChecksumSHA256)
	if object.Size != file.DeclaredSize || object.ContentType != file.DeclaredMIMEType || decodeErr != nil || len(digest) != 32 || object.ETag == "" || (file.ChecksumSHA256 != "" && !strings.EqualFold(file.ChecksumSHA256, object.ChecksumSHA256)) {
		return domain.MediaFile{}, domain.ErrMediaPolicy
	}
	tag, err := tx.Exec(ctx, `UPDATE media_finalizations SET state='PUBLISHED'
        WHERE object_key=$1 AND media_id=$2 AND source_key=$3 AND state='PENDING'
        AND publish_before > clock_timestamp() AND $4 > clock_timestamp()`, key, id, file.ObjectKey, file.ExpiresAt)
	if err != nil {
		return domain.MediaFile{}, err
	}
	if tag.RowsAffected() != 1 {
		return domain.MediaFile{}, domain.ErrMediaNotReady
	}
	ready, err := scanMedia(tx.QueryRow(ctx, `UPDATE media_files SET object_key=$3, checksum_sha256=$4,
        detected_mime_type=$5, actual_size_bytes=$6, storage_etag=$7, status='READY',scan_status='CLEAN',
        uploaded_at=NOW(),updated_at=NOW(),version=version+1 WHERE id=$1 AND owner_id=$2 RETURNING `+mediaColumns,
		id, owner, key, object.ChecksumSHA256, object.ContentType, object.Size, object.ETag))
	if err != nil {
		return domain.MediaFile{}, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO media_scan_results(id,media_id,scanner,result) VALUES($1,$2,'configured-scanner','CLEAN')`, idgen.New(), id)
	if err != nil {
		return domain.MediaFile{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return domain.MediaFile{}, err
	}
	return ready, nil
}

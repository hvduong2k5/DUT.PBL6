package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"net/http"
	"regexp"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/reviews"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

var checksumPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

func sourceKey(id uuid.UUID) string { return "care/review-uploads/" + id.String() }
func candidate(id uuid.UUID) string { return "care/verified-candidates/" + id.String() }

func (s *server) upload(r *http.Request, user uuid.UUID, key string) (any, error) {
	if s.store == nil {
		return nil, domain.ErrDependencyUnavailable
	}
	var in struct {
		Type, Checksum string
		Size           int
	}
	if decode(r, &in) != nil || (in.Type != "image/jpeg" && in.Type != "image/png" && in.Type != "image/webp") || in.Size < 1 || in.Size > 10<<20 || !checksumPattern.MatchString(in.Checksum) {
		return nil, invalid
	}
	ctx := r.Context()
	var id uuid.UUID
	err := s.db.QueryRow(ctx, `INSERT INTO product_review_photos(id,owner_id,upload_key,size_bytes,mime,sha256)
 SELECT $1,$2,$3,$4,$5,$6 WHERE (SELECT count(*) FROM product_review_photos WHERE owner_id=$2 AND created_at>now()-interval '1 hour')<30
 ON CONFLICT(owner_id,upload_key) DO UPDATE SET upload_key=EXCLUDED.upload_key
 WHERE product_review_photos.sha256=EXCLUDED.sha256 AND product_review_photos.mime=EXCLUDED.mime AND product_review_photos.size_bytes=EXCLUDED.size_bytes
 AND product_review_photos.status='UPLOADING' AND product_review_photos.expires_at>now()+interval '6 minutes' RETURNING id`,
		uuid.New(), user, key, in.Size, in.Type, in.Checksum).Scan(&id)
	if err == pgx.ErrNoRows {
		return nil, domain.ErrConflict
	}
	if err != nil {
		return nil, err
	}
	url, headers, err := s.store.PresignUpload(ctx, sourceKey(id), in.Type, in.Checksum, 5*time.Minute)
	return data{"id": id, "url": url, "headers": headers}, err
}

var slots = make(chan struct{}, 2)

func (s *server) clean(ctx context.Context, user, id uuid.UUID) error {
	if s.store == nil {
		return domain.ErrDependencyUnavailable
	}
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	default:
		return domain.ErrDependencyUnavailable
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var expected domain.StoredObject
	var status string
	err = tx.QueryRow(ctx, `SELECT size_bytes,mime,sha256,status FROM product_review_photos WHERE id=$1 AND owner_id=$2 AND (expires_at>now() OR review_id IS NOT NULL) FOR UPDATE`, id, user).Scan(&expected.Size, &expected.ContentType, &expected.ChecksumSHA256, &status)
	if err != nil {
		return err
	}
	if status != "UPLOADING" {
		return nil
	}
	key := candidate(id)
	object, err := s.store.SnapshotTo(ctx, sourceKey(id), key, expected)
	if err != nil {
		return err
	}
	if err = s.scan.Scan(ctx, key, object); err != nil {
		return err
	}
	read, err := s.store.OpenVerifiedCandidate(ctx, key, object)
	if err != nil {
		return err
	}
	defer read.Close()
	var buf bytes.Buffer
	if _, err = buf.ReadFrom(http.MaxBytesReader(nil, read, 10<<20)); err != nil {
		return invalid
	}
	if fmt.Sprintf("%x", sha256.Sum256(buf.Bytes())) != expected.ChecksumSHA256 {
		return invalid
	}
	preview, err := thumbnail(buf.Bytes())
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "UPDATE product_review_photos SET preview=$1,status='CLEAN' WHERE id=$2", preview, id); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	s.store.Remove(ctx, sourceKey(id))
	s.store.Remove(ctx, key)
	return nil
}

func thumbnail(b []byte) ([]byte, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 10000 || cfg.Height > 10000 || cfg.Width*cfg.Height > 20000000 {
		return nil, invalid
	}
	src, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, invalid
	}
	w, h := cfg.Width, cfg.Height
	if m := max(w, h); m > 1280 {
		w = max(1, w*1280/m)
		h = max(1, h*1280/m)
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.ApproxBiLinear.Scale(out, out.Bounds(), src, src.Bounds(), draw.Src, nil)
	var buf bytes.Buffer
	if jpeg.Encode(&buf, out, &jpeg.Options{Quality: 86}) != nil {
		return nil, invalid
	}
	return buf.Bytes(), nil
}
func (s *server) photo(ctx context.Context, id uuid.UUID, staff bool) (any, error) {
	var preview []byte
	var product uuid.UUID
	err := s.db.QueryRow(ctx, `SELECT p.preview,r.product_id FROM product_review_photos p JOIN product_reviews r ON r.id=p.review_id
 WHERE p.id=$1 AND ($2 OR (p.status='APPROVED' AND r.visibility='PUBLIC'))`, id, staff).Scan(&preview, &product)
	if err != nil {
		return nil, err
	}
	if !staff {
		if _, err = s.catalog.detail(ctx, product, ""); err != nil {
			return nil, err
		}
	}
	return preview, nil
}
func (s *server) decide(ctx context.Context, actor uuid.UUID, key string, id uuid.UUID, version int64, file uuid.UUID, action, text string) (any, error) {
	if file == uuid.Nil || version < 1 || text == "" || !reviews.ValidText(text) {
		return nil, invalid
	}
	state := "APPROVED"
	if action == "REJECT_PHOTO" {
		state = "REJECTED"
	}
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprint(id, version, file, action, text))))
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var current int64
	if err = tx.QueryRow(ctx, "SELECT version FROM product_reviews WHERE id=$1 FOR UPDATE", id).Scan(&current); err != nil {
		return nil, err
	}
	receipt := data{"id": id, "version": version}
	var same bool
	err = tx.QueryRow(ctx, "SELECT decision_hash=$3 FROM product_review_photos WHERE moderator_id=$1 AND decision_key=$2", actor, key, hash).Scan(&same)
	if err == nil && same {
		return receipt, nil
	}
	if err != nil && err != pgx.ErrNoRows {
		return nil, err
	}
	if current != version || err == nil {
		return nil, domain.ErrConflict
	}
	tag, err := tx.Exec(ctx, `UPDATE product_review_photos SET moderator_id=$1,reason=$2,decision_key=$3,decision_hash=$4,status=$5,decided_at=now()
 WHERE id=$6 AND review_id=$7 AND status='PENDING'`, actor, text, key, hash, state, file, id)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() != 1 {
		return nil, domain.ErrConflict
	}
	return receipt, tx.Commit(ctx)
}
func (s *server) cleanup() {
	for range time.Tick(15 * time.Minute) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		rows, err := s.db.Query(ctx, "SELECT id FROM product_review_photos WHERE expires_at<now() AND review_id IS NULL LIMIT 100")
		if err == nil {
			for rows.Next() {
				var id uuid.UUID
				if rows.Scan(&id) == nil && s.store.Remove(ctx, sourceKey(id)) == nil && s.store.Remove(ctx, candidate(id)) == nil {
					s.db.Exec(ctx, "DELETE FROM product_review_photos WHERE id=$1 AND review_id IS NULL", id)
				}
			}
			rows.Close()
		}
		cancel()
	}
}

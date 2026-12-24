package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/idgen"
	"github.com/omamx/care-service/internal/reviews"
)

type ReviewRepository struct {
	pool       *pgxpool.Pool
	topic      string
	editWindow time.Duration
}

func NewReviewRepository(pool *pgxpool.Pool, topic string, editWindow time.Duration) *ReviewRepository {
	if editWindow == 0 {
		editWindow = 30 * 24 * time.Hour
	}
	return &ReviewRepository{pool, topic, editWindow}
}

type reviewDelta struct {
	id           uuid.UUID
	action       string
	reason       string
	count, stars int
}

func (r *ReviewRepository) CreateReview(ctx context.Context, in reviews.Verified) (reviews.Receipt, error) {
	return r.writeReview(ctx, in.AuthorID, in.Key, in.Submission, func(tx pgx.Tx) (reviewDelta, error) {
		d := reviewDelta{id: idgen.New(), action: "CREATE", count: 1, stars: in.Stars}
		row, err := tx.Exec(ctx, `INSERT INTO product_reviews
 (id,principal_id,order_id,order_line_id,product_id,sku_code,rating,comment)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8)
 ON CONFLICT(principal_id,order_id,order_line_id) DO NOTHING`,
			d.id, in.AuthorID, in.OrderID, in.LineID, in.ProductID, in.SKU, in.Stars, in.Comment)
		if err == nil && row.RowsAffected() == 0 {
			return d, domain.ErrConflict
		}
		if err != nil {
			return d, err
		}
		for _, id := range in.FileIDs {
			tag, e := tx.Exec(ctx, "UPDATE product_review_photos SET review_id=$1,status='PENDING' WHERE id=$2 AND owner_id=$3 AND status='CLEAN' AND expires_at>now()", d.id, id, in.AuthorID)
			if e != nil {
				return d, e
			}
			if tag.RowsAffected() != 1 {
				return d, domain.ErrMediaNotReady
			}
		}
		return d, nil
	})
}

func (r *ReviewRepository) ChangeReview(ctx context.Context, actor uuid.UUID, key string, in reviews.Change) (reviews.Receipt, error) {
	return r.writeReview(ctx, actor, key, in, func(tx pgx.Tx) (reviewDelta, error) {
		d := reviewDelta{id: in.ID, action: string(in.Action)}
		var owner uuid.UUID
		var version int64
		var stars int
		var visibility, comment, reply string
		var created, now time.Time
		err := tx.QueryRow(ctx, `SELECT principal_id,version,rating,visibility,comment,seller_reply,created_at,clock_timestamp()
 FROM product_reviews WHERE id=$1 FOR UPDATE`, in.ID).Scan(&owner, &version, &stars, &visibility, &comment, &reply, &created, &now)
		if errors.Is(err, pgx.ErrNoRows) {
			return d, domain.ErrNotFound
		}
		if err != nil {
			return d, err
		}
		if in.Action == reviews.Edit && (owner != actor || !now.Before(created.Add(r.editWindow))) {
			return d, domain.ErrForbidden
		}
		if version != in.Version {
			return d, domain.ErrConflict
		}
		switch in.Action {
		case reviews.Edit:
			if visibility == "PUBLIC" {
				d.stars = in.Stars - stars
			}
			comment, stars = in.Text, in.Stars
		case reviews.Reply:
			if visibility != "PUBLIC" {
				return d, domain.ErrConflict
			}
			reply = in.Text
		case reviews.Hide:
			if visibility != "PUBLIC" {
				return d, domain.ErrConflict
			}
			visibility, d.reason, d.count, d.stars = "HIDDEN", in.Text, -1, -stars
		case reviews.Restore:
			if visibility != "HIDDEN" {
				return d, domain.ErrConflict
			}
			visibility, d.reason, d.count, d.stars = "PUBLIC", in.Text, 1, stars
		default:
			return d, domain.ErrInvalidArgument
		}
		_, err = tx.Exec(ctx, `UPDATE product_reviews SET rating=$2,comment=$3,seller_reply=$4,visibility=$5,
 version=version+1,updated_at=clock_timestamp() WHERE id=$1`, in.ID, stars, comment, reply, visibility)
		return d, err
	})
}

// Lock retries by actor and key before the version check. A lost response
// can be replayed even after a different author or moderator changed the row.
func (r *ReviewRepository) writeReview(ctx context.Context, actor uuid.UUID, key string, input any, apply func(pgx.Tx) (reviewDelta, error)) (reviews.Receipt, error) {
	var receipt reviews.Receipt
	if r.topic == "" || r.pool == nil {
		return receipt, domain.ErrDependencyUnavailable
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return receipt, err
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(raw))
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return receipt, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", actor.String()+":"+key); err != nil {
		return receipt, err
	}
	var previous string
	err = tx.QueryRow(ctx, `SELECT review_id,version,request_hash FROM product_review_history WHERE actor_id=$1 AND idempotency_key=$2`, actor, key).Scan(&receipt.ID, &receipt.Version, &previous)
	if err == nil {
		if previous != hash {
			return reviews.Receipt{}, domain.ErrIdempotencyConflict
		}
		return receipt, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return receipt, err
	}
	d, err := apply(tx)
	if err != nil {
		return receipt, err
	}
	var product uuid.UUID
	var sku string
	err = tx.QueryRow(ctx, `INSERT INTO product_review_history(review_id,version,actor_id,action,reason,rating,comment,seller_reply,visibility,idempotency_key,request_hash)
 SELECT id,version,$2,$3,$4,rating,comment,seller_reply,visibility,$5,$6 FROM product_reviews WHERE id=$1
 RETURNING review_id,version`, d.id, actor, d.action, d.reason, key, hash).Scan(&receipt.ID, &receipt.Version)
	if err != nil {
		return reviews.Receipt{}, err
	}
	if d.count != 0 || d.stars != 0 {
		err = tx.QueryRow(ctx, "SELECT product_id,sku_code FROM product_reviews WHERE id=$1", d.id).Scan(&product, &sku)
		if err != nil {
			return reviews.Receipt{}, err
		}
		// Always lock product before SKU. Summing stars avoids averaging SKU averages.
		for _, scope := range []string{"", sku} {
			if err = r.ratingDelta(ctx, tx, product, scope, d); err != nil {
				return reviews.Receipt{}, err
			}
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return reviews.Receipt{}, err
	}
	return receipt, nil
}

func (r *ReviewRepository) ratingDelta(ctx context.Context, tx pgx.Tx, product uuid.UUID, sku string, d reviewDelta) error {
	var version, count, sum int64
	query := `UPDATE product_rating_totals SET version=version+1,review_count=review_count+$3,star_sum=star_sum+$4
 WHERE product_id=$1 AND sku_code=$2 RETURNING version,review_count,star_sum`
	if d.action == "CREATE" {
		query = `INSERT INTO product_rating_totals AS t(product_id,sku_code,version,review_count,star_sum)
 VALUES($1,$2,1,$3,$4) ON CONFLICT(product_id,sku_code) DO UPDATE SET
 version=t.version+1,review_count=t.review_count+EXCLUDED.review_count,star_sum=t.star_sum+EXCLUDED.star_sum
 RETURNING version,review_count,star_sum`
	}
	err := tx.QueryRow(ctx, query, product, sku, d.count, d.stars).Scan(&version, &count, &sum)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(map[string]any{"product_id": product, "sku_code": sku, "version": version, "review_count": count, "star_sum": sum})
	if err != nil {
		return err
	}
	return insertOutbox(ctx, tx, product, "product_rating", "rating.updated.v1", r.topic, product.String(), payload)
}

// Count and page use the same snapshot, including during hide/restore.
func (r *ReviewRepository) PublicReviews(ctx context.Context, product uuid.UUID, sku string, limit, offset int) (reviews.Page, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return reviews.Page{}, err
	}
	defer tx.Rollback(ctx)
	page := reviews.Page{Items: []reviews.PublicReview{}}
	const visible = ` FROM product_reviews WHERE product_id=$1 AND ($2='' OR sku_code=$2) AND visibility='PUBLIC'`
	err = tx.QueryRow(ctx, `SELECT count(*), round(avg(rating),1)::float8,
 count(*) FILTER(WHERE rating=1),count(*) FILTER(WHERE rating=2),count(*) FILTER(WHERE rating=3),
 count(*) FILTER(WHERE rating=4),count(*) FILTER(WHERE rating=5)`+visible, product, sku).Scan(
		&page.Total, &page.Average, &page.Histogram[0], &page.Histogram[1], &page.Histogram[2], &page.Histogram[3], &page.Histogram[4])
	if err != nil {
		return reviews.Page{}, err
	}
	rows, err := tx.Query(ctx, `SELECT id,sku_code,rating,comment,seller_reply,created_at`+visible+`
 ORDER BY created_at DESC,id DESC LIMIT $3 OFFSET $4`, product, sku, limit, offset)
	if err != nil {
		return reviews.Page{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var item reviews.PublicReview
		if err = rows.Scan(&item.ID, &item.SKU, &item.Stars, &item.Comment, &item.Reply, &item.CreatedAt); err != nil {
			return reviews.Page{}, err
		}
		page.Items = append(page.Items, item)
	}
	if err = rows.Err(); err != nil {
		return reviews.Page{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return reviews.Page{}, err
	}
	return page, nil
}

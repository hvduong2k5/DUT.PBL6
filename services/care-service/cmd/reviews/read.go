package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/omamx/care-service/internal/domain"
)

const fields = `SELECT r.id,version,sku_code,rating,comment,seller_reply,r.created_at,visibility,
 COALESCE((SELECT json_agg(json_build_object('id',p.id,'status',p.status) ORDER BY p.created_at) FROM product_review_photos p
 WHERE p.review_id=r.id AND (p.status='APPROVED' OR $1)), '[]') FROM product_reviews r `

type scannerRow interface{ Scan(...any) error }

func readRow(row scannerRow) (data, error) {
	var id uuid.UUID
	var v int64
	var stars int
	var sku, text, reply, state string
	var created time.Time
	var photos json.RawMessage
	if err := row.Scan(&id, &v, &sku, &stars, &text, &reply, &created, &state, &photos); err != nil {
		return nil, err
	}
	return data{"id": id, "version": v, "sku": sku, "stars": stars, "comment": text, "reply": reply, "created": created, "photos": photos, "state": state}, nil
}
func (s *server) lines(ctx context.Context, order, user uuid.UUID) (any, error) {
	lines, err := s.service.Orders.DeliveredLines(ctx, order, user)
	if err != nil {
		return nil, err
	}
	out := []data{}
	for _, line := range lines {
		row, e := readRow(s.db.QueryRow(ctx, fields+"WHERE principal_id=$2 AND order_id=$3 AND order_line_id=$4", true, user, order, line.ID))
		if e != nil && e != pgx.ErrNoRows {
			return nil, e
		}
		out = append(out, data{"order_line_id": line.ID, "sku_code": line.SKU, "review": row})
	}
	return data{"lines": out}, nil
}

const pending = `EXISTS(SELECT FROM product_review_photos WHERE review_id=r.id AND status='PENDING')`

func (s *server) list(r *http.Request, productID uuid.UUID, staff bool) (any, error) {
	ctx := r.Context()
	q := r.URL.Query()
	sku := strings.TrimSpace(q.Get("sku"))
	if !staff {
		if _, err := s.catalog.detail(ctx, productID, sku); err != nil {
			return nil, err
		}
	}
	tx, err := s.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	out := data{}
	args := []any{staff, sku}
	where := " WHERE ($2='' OR sku_code=$2)"
	if staff {
		var count, low, photos, unanswered int
		err = tx.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE rating<=2 AND visibility='PUBLIC'),count(*) FILTER(WHERE `+pending+`),count(*) FILTER(WHERE seller_reply='' AND visibility='PUBLIC') FROM product_reviews r WHERE ($1='' OR sku_code=$1)`, sku).Scan(&count, &low, &photos, &unanswered)
		if err != nil {
			return nil, err
		}
		out = data{"count": count, "low": low, "pending": photos, "unanswered": unanswered}
		filter := map[string]string{"": "", "low": " AND rating<=2 AND visibility='PUBLIC'", "hidden": " AND visibility='HIDDEN'", "pending": " AND " + pending, "unanswered": " AND seller_reply='' AND visibility='PUBLIC'"}[q.Get("filter")]
		where += filter
	} else {
		var total int
		var mean *float64
		var hist [5]int
		err = tx.QueryRow(ctx, `SELECT count(*),round(avg(rating),1)::float8,count(*) FILTER(WHERE rating=1),count(*) FILTER(WHERE rating=2),count(*) FILTER(WHERE rating=3),count(*) FILTER(WHERE rating=4),count(*) FILTER(WHERE rating=5)
 FROM product_reviews WHERE visibility='PUBLIC' AND product_id=$1 AND ($2='' OR sku_code=$2)`, productID, sku).Scan(&total, &mean, &hist[0], &hist[1], &hist[2], &hist[3], &hist[4])
		if err != nil {
			return nil, err
		}
		topics := []topic{}
		if total >= 10 && s.ai != nil {
			topics = s.ai.get(ctx, tx, productID, sku)
		}
		out = data{"total": total, "average": mean, "histogram": hist, "topics": topics}
		args = append(args, productID)
		where += " AND product_id=$3 AND visibility='PUBLIC'"
		if t := q.Get("topic"); t != "" {
			ids := []uuid.UUID{}
			for _, topic := range topics {
				if topic.Title == t {
					ids = topic.Sources
				}
			}
			where += " AND r.id=ANY($4::uuid[])"
			args = append(args, ids)
		}
		if n, err := strconv.Atoi(q.Get("rating")); err == nil && n >= 1 && n <= 5 {
			where += " AND rating=" + strconv.Itoa(n)
		}
		if q.Get("photos") == "true" {
			where += " AND EXISTS(SELECT FROM product_review_photos WHERE review_id=r.id AND status='APPROVED')"
		}
	}
	rows, err := tx.Query(ctx, fields+where+" ORDER BY r.created_at DESC,r.id DESC LIMIT 10 OFFSET "+strconv.Itoa(10*(page(r)-1)), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []data{}
	for rows.Next() {
		row, e := readRow(rows)
		if e != nil {
			return nil, e
		}
		items = append(items, row)
	}
	if rows.Err() != nil {
		return nil, domain.ErrDependencyUnavailable
	}
	if staff && len(items) > 0 && strings.Contains(","+r.Header.Get("X-Permissions")+",", ",TICKET_QUEUE_VIEW,") {
		byID := map[uuid.UUID]data{}
		ids := []uuid.UUID{}
		for _, v := range items {
			id := v["id"].(uuid.UUID)
			ids = append(ids, id)
			byID[id] = v
		}
		links, e := tx.Query(ctx, `SELECT review_id,ticket_id,ticket_code FROM review_ticket_links WHERE linked_at IS NOT NULL AND review_id=ANY($1::uuid[])`, ids)
		if e != nil {
			return nil, e
		}
		defer links.Close()
		for links.Next() {
			var id, ticket uuid.UUID
			var code string
			if err = links.Scan(&id, &ticket, &code); err != nil {
				return nil, err
			}
			byID[id]["ticket"] = data{"ticketId": ticket, "code": code}
		}
		if links.Err() != nil {
			return nil, links.Err()
		}
	}
	out["items"] = items
	return out, tx.Commit(ctx)
}

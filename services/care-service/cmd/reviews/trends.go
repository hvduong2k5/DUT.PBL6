package main

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Calendar buckets start at local midnight, Monday and the first of the month.
// The newest bucket is partial. The UI labels the preceding full period.
const trendSQL = `
WITH cfg AS (
 SELECT date_trunc($1::text,now() AT TIME ZONE 'Asia/Ho_Chi_Minh') AS d,
 CASE $1 WHEN 'day' THEN interval '1 day' WHEN 'week' THEN interval '1 week' ELSE interval '1 month' END AS step
), periods AS (
 SELECT (d - step*i) AT TIME ZONE 'Asia/Ho_Chi_Minh' AS start_at,
 (d - step*(i-1)) AT TIME ZONE 'Asia/Ho_Chi_Minh' AS end_at FROM cfg,generate_series(0,6) i
), stats AS (
 SELECT p.start_at,
 count(r.id) AS count, round(avg(r.rating),2) AS average,
 count(*) FILTER(WHERE r.rating<=2) AS low,
 count(*) FILTER(WHERE r.seller_reply<>'') AS replied,
 count(l.review_id) AS tickets,
 round(avg(extract(epoch from (first_reply-r.created_at))/60),1) AS minutes,
 array[count(*) filter(where rating=1),count(*) filter(where rating=2),count(*) filter(where rating=3),count(*) filter(where rating=4),count(*) filter(where rating=5)] AS histogram
 FROM periods p LEFT JOIN product_reviews r ON r.created_at>=p.start_at AND r.created_at<p.end_at
 AND r.visibility='PUBLIC' AND ($2='' OR r.sku_code=$2)
 LEFT JOIN review_ticket_links l ON l.review_id=r.id
 LEFT JOIN LATERAL (SELECT min(recorded_at) AS first_reply FROM product_review_history WHERE review_id=r.id AND action='REPLY') h ON true
 GROUP BY p.start_at
)
SELECT json_agg(json_build_object('start',to_char(start_at AT TIME ZONE 'Asia/Ho_Chi_Minh','YYYY-MM-DD'),'count',count,'average',average,'low',low,'replied',replied,'tickets',tickets,'minutes',minutes,'histogram',histogram) ORDER BY start_at)
FROM stats`

func (s *server) trends(ctx context.Context, period, sku string) (any, error) {
	if period != "day" && period != "week" && period != "month" || len(sku) > 64 {
		return nil, invalid
	}
	tx, err := s.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var series json.RawMessage
	if err = tx.QueryRow(ctx, trendSQL, period, strings.TrimSpace(sku)).Scan(&series); err != nil {
		return nil, err
	}
	topics, previous := []topic{}, []topic{}
	if s.ai != nil {
		topics = s.ai.window(ctx, tx, uuid.Nil, sku, period, 0)
		previous = s.ai.window(ctx, tx, uuid.Nil, sku, period, 1)
	}
	return data{"series": series, "topics": topics, "previous": previous, "updated": time.Now().UTC()}, tx.Commit(ctx)
}

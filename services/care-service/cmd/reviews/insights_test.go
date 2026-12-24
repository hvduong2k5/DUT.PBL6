package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/reviews"
	"github.com/omamx/care-service/migrations"
	broker "github.com/segmentio/kafka-go"
	"github.com/stretchr/testify/require"
)

type proofLines []reviews.Line

func (lines proofLines) DeliveredLines(context.Context, uuid.UUID, uuid.UUID) ([]reviews.Line, error) {
	return lines, nil
}

func TestReviewTicketPermissionBoundary(t *testing.T) {
	s := server{token: strings.Repeat("t", 32)}
	for _, missing := range []string{"REVIEW_VIEW", "TICKET_QUEUE_VIEW", "TICKET_CLAIM", "REVIEW_REPLY"} {
		r := httptest.NewRequest("POST", "/api/admin/reviews/tickets", strings.NewReader("{}"))
		r.Header.Set("X-Internal-Token", s.token)
		r.Header.Set("X-User-ID", uuid.NewString())
		r.Header.Set("Idempotency-Key", uuid.NewString())
		r.Header.Set("X-Permissions", strings.ReplaceAll("REVIEW_VIEW,TICKET_QUEUE_VIEW,TICKET_CLAIM,REVIEW_REPLY", missing, ""))
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		require.Equal(t, http.StatusForbidden, w.Code)
	}
}

func TestReviewTrendsAndDelivery(t *testing.T) {
	url := os.Getenv("CARE_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("isolated database required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, url)
	require.NoError(t, err)
	defer pool.Close()
	schema := "insights_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err = pool.Exec(ctx, "CREATE SCHEMA "+schema)
	require.NoError(t, err)
	defer pool.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	cfg := pool.Config()
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	require.NoError(t, err)
	defer db.Close()
	_, err = migrations.ApplyReviews(ctx, db)
	require.NoError(t, err)
	product, order, line, id := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	_, err = db.Exec(ctx, `INSERT INTO product_reviews(id,principal_id,order_id,order_line_id,product_id,sku_code,rating,comment) VALUES($1,$2,$3,$4,$5,'MX',2,'Đắng')`, id, uuid.New(), order, line, product)
	require.NoError(t, err)
	s := server{db: db, support: db, ticketTopic: "test", catalog: &catalog{products: map[uuid.UUID]string{product: "demo"}}}
	s.service.Orders = proofLines{{ID: line, SKU: "MX"}}
	cmd := linkCommand{ID: id, Version: 1}
	wrong := cmd
	wrong.Code = "TKT-UNKNOWN"
	_, err = s.link(ctx, uuid.New(), uuid.NewString(), wrong)
	require.Error(t, err)
	a, err := s.link(ctx, uuid.New(), uuid.NewString(), cmd)
	require.NoError(t, err)
	b, err := s.link(ctx, uuid.New(), uuid.NewString(), cmd)
	require.NoError(t, err)
	require.Equal(t, a, b)
	var count int
	require.NoError(t, db.QueryRow(ctx, "SELECT count(*) FROM support_tickets").Scan(&count))
	require.Equal(t, 1, count)
	for _, period := range []string{"day", "week", "month"} {
		raw, e := s.trends(ctx, period, "MX")
		require.NoError(t, e)
		var buckets []struct {
			Count, Low, Tickets int
			Average             *float64
		}
		require.NoError(t, json.Unmarshal(raw.(data)["series"].(json.RawMessage), &buckets))
		require.Len(t, buckets, 7)
		require.Equal(t, 1, buckets[6].Tickets)
		require.Equal(t, 1, buckets[6].Low)
		require.Nil(t, buckets[0].Average)
	}
	_, err = s.trends(ctx, "year", "")
	require.ErrorIs(t, err, domain.ErrInvalidArgument)
	_, err = db.Exec(ctx, "INSERT INTO product_rating_totals VALUES($1,'',1,1,2)", product)
	require.NoError(t, err)
	send := func(v, n, sum int) {
		value, _ := json.Marshal(data{"type": "rating.updated.v1", "source": "https://omama.vn/services/care-service", "subject": "product_rating:" + product.String(), "data": data{"product_id": product, "sku_code": "", "version": v, "review_count": n, "star_sum": sum}})
		require.NoError(t, project(ctx, db, broker.Message{Key: []byte(product.String()), Value: value}))
	}
	size := func() int {
		out, e := s.ratings(ctx, product.String())
		require.NoError(t, e)
		return len(out.(data)["ratings"].(data))
	}
	require.Zero(t, size())
	send(1, 1, 2)
	send(1, 1, 2)
	send(99, 2, 10)
	require.Equal(t, 1, size())
	_, err = db.Exec(ctx, "UPDATE product_rating_totals SET review_count=0,star_sum=0,version=2")
	require.NoError(t, err)
	require.Zero(t, size())
	send(2, 0, 0)
	send(1, 1, 2)
	require.Zero(t, size())
	require.NoError(t, db.QueryRow(ctx, "SELECT version FROM review_catalog_ratings").Scan(&count))
	require.Equal(t, 2, count)
}

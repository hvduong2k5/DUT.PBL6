package postgres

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
	"github.com/stretchr/testify/require"
)

type reviewCatalog struct{ product uuid.UUID }

func (c reviewCatalog) VariantBySKU(_ context.Context, sku string) (reviews.Variant, error) {
	return reviews.Variant{ProductID: c.product, SKU: sku}, nil
}
func (c reviewCatalog) IsListed(_ context.Context, id uuid.UUID, _ string) (bool, error) {
	return id == c.product, nil
}

func TestVerifiedReviews(t *testing.T) {
	url := os.Getenv("CARE_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("CARE_TEST_DATABASE_URL required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, url)
	require.NoError(t, err)
	defer pool.Close()
	schema := "review_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err = pool.Exec(ctx, "CREATE SCHEMA "+schema)
	require.NoError(t, err)
	defer pool.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	config := pool.Config()
	config.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, config)
	require.NoError(t, err)
	defer db.Close()
	_, err = migrations.ApplyReviews(ctx, db)
	require.NoError(t, err)
	require.NoError(t, migrations.VerifyReviews(ctx, db))
	require.Error(t, migrations.Verify(ctx, db))
	_, err = migrations.Apply(ctx, db)
	require.Error(t, err)
	again, err := migrations.ApplyReviews(ctx, db)
	require.NoError(t, err)
	require.Empty(t, again)
	customer := reviews.Author{Principal: uuid.New(), CanReview: true}
	staff := reviews.Staff{Principal: uuid.New(), CanReplyGlobal: true, CanModerateGlobal: true}
	product, order, line, other := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	token := strings.Repeat("s", 32)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input map[string]uuid.UUID
		if r.Method != "POST" || r.URL.Path != "/api/v1/internal/care/review-lines" || r.Header.Get("Authorization") != "Bearer "+token || json.NewDecoder(r.Body).Decode(&input) != nil {
			w.WriteHeader(401)
			return
		}
		lines := []reviews.Line{}
		if input["principal_id"] == customer.Principal && input["order_id"] == order {
			lines = []reviews.Line{{ID: line, SKU: "MX-01"}, {ID: other, SKU: "MX-02"}}
		}
		json.NewEncoder(w).Encode(map[string]any{"lines": lines})
	}))
	defer srv.Close()
	client, err := reviews.NewOrderClient(srv.URL, token)
	require.NoError(t, err)
	repo := NewReviewRepository(db, "care.ratings.v1", 0)
	catalog := reviewCatalog{product}
	s := reviews.Service{Orders: client, Catalog: catalog, Store: repo}
	reader := reviews.Reader{Source: repo, Catalog: catalog}
	read := func(sku string) reviews.Page {
		t.Helper()
		page, err := reader.List(ctx, product, sku, 10, 0)
		require.NoError(t, err)
		return page
	}
	input := reviews.Submission{OrderID: order, LineID: line, Stars: 1, Comment: "   "}
	key := uuid.NewString()
	_, err = s.Create(ctx, reviews.Author{Principal: uuid.New(), CanReview: true}, key, input)
	require.ErrorIs(t, err, domain.ErrForbidden)
	// Two simultaneous identical submissions must share the original receipt.
	type result struct {
		reviews.Receipt
		err error
	}
	out := make(chan result, 2)
	for i := 0; i < 2; i++ {
		go func() { a, e := s.Create(ctx, customer, key, input); out <- result{a, e} }()
	}
	first, second := <-out, <-out
	require.NoError(t, first.err)
	require.NoError(t, second.err)
	require.Equal(t, first.Receipt, second.Receipt)
	require.Equal(t, "", read("").Items[0].Comment)
	_, err = s.Create(ctx, customer, uuid.NewString(), input)
	require.ErrorIs(t, err, domain.ErrConflict)
	input.Stars = 5
	_, err = s.Create(ctx, customer, key, input)
	require.ErrorIs(t, err, domain.ErrIdempotencyConflict)

	action := reviews.Change{ID: first.ID, Version: 1, Action: reviews.Reply, Text: "Cảm ơn bạn"}
	_, err = s.Respond(ctx, staff, uuid.NewString(), action)
	require.NoError(t, err)
	require.Equal(t, action.Text, read("").Items[0].Reply)
	action.Action = reviews.Hide
	action.Text = "Lộ thông tin"
	_, err = s.Respond(ctx, staff, uuid.NewString(), action)
	require.ErrorIs(t, err, domain.ErrConflict)
	action.Version = 2
	_, err = s.Respond(ctx, staff, uuid.NewString(), action)
	require.NoError(t, err)
	edit := reviews.Change{ID: first.ID, Version: 3, Action: reviews.Edit, Stars: 3, Text: "Mè đen hơi đắng"}
	_, err = s.Edit(ctx, reviews.Author{Principal: uuid.New(), CanReview: true}, uuid.NewString(), edit)
	require.ErrorIs(t, err, domain.ErrForbidden)
	_, err = s.Edit(ctx, customer, uuid.NewString(), edit)
	require.NoError(t, err)
	hidden := read("")
	require.NotNil(t, hidden.Items)
	require.Empty(t, hidden.Items)
	require.Nil(t, hidden.Average)
	action.Action = reviews.Restore
	action.Text = "Đã kiểm tra"
	action.Version = 4
	_, err = s.Respond(ctx, staff, uuid.NewString(), action)
	require.NoError(t, err)
	require.Equal(t, edit.Text, read("").Items[0].Comment)
	input.LineID = other
	input.Comment = "Vừa miệng"
	_, err = s.Create(ctx, customer, uuid.NewString(), input)
	require.NoError(t, err)
	require.Equal(t, 4.0, *read("").Average)
	require.Equal(t, 3.0, *read("MX-01").Average)
	require.Equal(t, [5]int64{0, 0, 1, 0, 1}, read("").Histogram)
	var total, sum, count, events int
	require.NoError(t, db.QueryRow(ctx, `SELECT review_count,star_sum,(SELECT count(*) FROM product_review_history),
 (SELECT count(*) FROM outbox_events WHERE event_type='rating.updated.v1')
 FROM product_rating_totals WHERE sku_code=''`).Scan(&total, &sum, &count, &events))
	require.Equal(t, []int{2, 8, 6, 8}, []int{total, sum, count, events})
	_, err = db.Exec(ctx, "UPDATE product_reviews SET created_at=now()-interval '30 days' WHERE id=$1", first.ID)
	require.NoError(t, err)
	edit.Version = 5
	_, err = s.Edit(ctx, customer, uuid.NewString(), edit)
	require.ErrorIs(t, err, domain.ErrForbidden)
	// If outbox insertion fails, neither the edit nor the new totals can commit.
	_, err = db.Exec(ctx, "ALTER TABLE outbox_events ADD CONSTRAINT reject_events CHECK(false) NOT VALID")
	require.NoError(t, err)
	action.Action = reviews.Hide
	action.Version = 5
	_, err = s.Respond(ctx, staff, uuid.NewString(), action)
	require.Error(t, err)
	require.Equal(t, int64(2), read("").Total)
	var currentStars int
	require.NoError(t, db.QueryRow(ctx, `SELECT star_sum FROM product_rating_totals WHERE sku_code=''`).Scan(&currentStars))
	require.Equal(t, 8, currentStars)
	_, err = reader.List(ctx, uuid.New(), "", 10, 0)
	require.ErrorIs(t, err, domain.ErrNotFound)
	down, err := os.ReadFile("../../../migrations/reviews/000017_verified_reviews.down.sql")
	require.NoError(t, err)
	conn, err := db.Acquire(ctx)
	require.NoError(t, err)
	defer conn.Release()
	_, err = conn.Exec(ctx, string(down))
	require.ErrorContains(t, err, "must be retained")
	_, err = conn.Exec(ctx, "ROLLBACK")
	require.NoError(t, err)
	require.Equal(t, int64(2), read("").Total)
}

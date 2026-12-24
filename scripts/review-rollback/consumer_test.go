package postgres

import (
	"context"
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

func TestOrderRollbackProof(t *testing.T) {
	stage := os.Getenv("STAGE")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cfg, err := pgxpool.ParseConfig(os.Getenv("ORDER_CORE_TEST_DATABASE"))
	require.NoError(t, err)
	require.Equal(t, "127.0.0.1", cfg.ConnConfig.Host)
	require.Equal(t, "rollback_test", cfg.ConnConfig.Database)
	cfg.ConnConfig.RuntimeParams["search_path"] = "review_drill"
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	require.NoError(t, err)
	defer db.Close()
	if stage == "reviews" {
		_, err = db.Exec(ctx, "CREATE SCHEMA review_drill")
		require.NoError(t, err)
		_, err = migrations.ApplyReviews(ctx, db)
		require.NoError(t, err)
	}
	require.NoError(t, migrations.VerifyReviews(ctx, db))
	client, err := reviews.NewOrderClient(os.Getenv("PROOF_URL"), strings.Repeat("v", 32))
	require.NoError(t, err)
	product := uuid.MustParse("cb69ffa2-42c5-4785-b452-dcb0908fc226")
	service := reviews.Service{Orders: client, Catalog: reviewCatalog{product}, Store: NewReviewRepository(db, "care.ratings.v1", 0)}
	owner := reviews.Author{Principal: uuid.MustParse(os.Getenv("PROOF_OWNER")), CanReview: true}
	input := reviews.Submission{OrderID: uuid.MustParse(os.Getenv("PROOF_ORDER")), LineID: uuid.MustParse(os.Getenv("FIRST_LINE")), Stars: 4}
	other := input
	other.LineID = uuid.MustParse(os.Getenv("SECOND_LINE"))
	const first = "review-rollback-key-01"
	const second = "review-rollback-key-02"
	verify := func(n int) {
		t.Helper()
		var count, history, total, stars int
		err := db.QueryRow(ctx, "SELECT (SELECT count(*) FROM product_reviews),(SELECT count(*) FROM product_review_history),coalesce(sum(review_count),0),coalesce(sum(star_sum),0) FROM product_rating_totals WHERE length(sku_code)=0").Scan(&count, &history, &total, &stars)
		require.NoError(t, err)
		require.Equal(t, []int{n, n, n, n * 4}, []int{count, history, total, stars})
	}
	if stage == "baseline" {
		verify(1)
		_, err = service.Create(ctx, owner, first, input)
		require.ErrorIs(t, err, domain.ErrDependencyUnavailable)
		_, err = service.Create(ctx, owner, second, other)
		require.ErrorIs(t, err, domain.ErrDependencyUnavailable)
		verify(1)
		t.Log("BASELINE original replay and new submission unavailable, one review preserved")
		return
	}
	require.Contains(t, []string{"reviews", "integration"}, stage)
	_, err = service.Create(ctx, reviews.Author{Principal: uuid.New(), CanReview: true}, first, input)
	require.ErrorIs(t, err, domain.ErrForbidden)
	got, err := service.Create(ctx, owner, first, input)
	require.NoError(t, err)
	require.NotEqual(t, uuid.Nil, got.ID)
	again, err := service.Create(ctx, owner, first, input)
	require.NoError(t, err)
	require.Equal(t, got, again)
	verify(1)
	var id uuid.UUID
	require.NoError(t, db.QueryRow(ctx, "SELECT id FROM product_reviews").Scan(&id))
	require.Equal(t, id, got.ID)
	if stage == "integration" {
		_, err = service.Create(ctx, owner, second, other)
		require.NoError(t, err)
		verify(2)
		t.Log("INTEGRATION original receipt recovered, two unique reviews, two history rows, eight stars")
	} else {
		t.Log("REVIEWS created and replayed once, one review, one history row, four stars")
	}
}

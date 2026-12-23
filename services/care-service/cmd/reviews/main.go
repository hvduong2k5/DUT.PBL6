// Private review adapter. The Web BFF authenticates the browser and passes
// an allowlisted principal and scoped grants over the private service network.
package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/infrastructure/scanner"
	"github.com/omamx/care-service/internal/infrastructure/storage"
	"github.com/omamx/care-service/internal/repository/postgres"
	"github.com/omamx/care-service/internal/reviews"
	"github.com/omamx/care-service/migrations"
)

type server struct {
	support     *pgxpool.Pool
	ticketTopic string
	db          *pgxpool.Pool
	catalog     *catalog
	service     reviews.Service
	token       string
	store       *storage.S3
	scan        *scanner.ClamAV
	ai          *summarizer
}

func env(k string) string {
	v := os.Getenv(k)
	if v == "" {
		log.Fatal("missing ", k)
	}
	return v
}
func main() {
	ctx := context.Background()
	db, err := pgxpool.New(ctx, env("DATABASE_URL"))
	if err != nil {
		log.Fatal("review pool")
	}
	defer db.Close()
	if len(os.Args) == 2 && os.Args[1] == "migrate" {
		if _, err = migrations.ApplyReviews(ctx, db); err != nil {
			log.Fatal("review schema failed")
		}
		return
	}
	if migrations.VerifyReviews(ctx, db) != nil {
		log.Fatal("review schema unavailable")
	}
	s := &server{db: db, token: env("REVIEW_GATEWAY_TOKEN"), catalog: &catalog{base: env("CATALOG_URL")}, ai: newSummarizer()}
	if len(s.token) < 32 {
		log.Fatal("review gateway not configured")
	}
	source, err := reviews.NewOrderClient(env("ORDER_URL"), env("ORDER_TOKEN"))
	if err != nil {
		log.Fatal("order proof configuration")
	}
	topic := os.Getenv("REVIEW_RATING_TOPIC")
	if topic == "" {
		topic = "care.ratings.v1"
	}
	if dsn := os.Getenv("REVIEW_TICKET_DATABASE_URL"); dsn != "" {
		s.support, err = pgxpool.New(ctx, dsn)
		if err != nil {
			log.Fatal("ticket adapter configuration")
		}
		defer s.support.Close()
		s.ticketTopic = env("REVIEW_TICKET_TOPIC")
	}
	runRatings(ctx, db, topic)
	s.service = reviews.Service{Orders: source, Catalog: s.catalog, Store: postgres.NewReviewRepository(db, topic, 0)}
	if os.Getenv("REVIEW_PHOTOS") == "true" {
		s.store, err = storage.NewS3(storage.S3Config{Endpoint: env("S3_ENDPOINT"), PublicEndpoint: env("S3_PUBLIC_ENDPOINT"), AccessKey: env("S3_ACCESS_KEY"), SecretKey: env("S3_SECRET_KEY"), Bucket: env("S3_BUCKET"), Region: os.Getenv("S3_REGION"), UseSSL: os.Getenv("S3_USE_SSL") == "true"})
		if err != nil {
			log.Fatal("photo storage")
		}
		s.scan, err = scanner.NewClamAV(scanner.ClamAVConfig{Network: "unix", Address: env("CLAMAV_ADDRESS"), Timeout: 20 * time.Second}, s.store)
		if err != nil {
			log.Fatal("photo scanner")
		}
		go s.cleanup()
	}
	go func() {
		for {
			err := s.catalog.refresh(ctx)
			if err != nil {
				log.Print("catalog index unavailable")
				time.Sleep(30 * time.Second)
			} else {
				time.Sleep(5 * time.Minute)
			}
		}
	}()
	httpServer := http.Server{Addr: ":8037", Handler: s, ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384}
	log.Fatal(httpServer.ListenAndServe())
}

type data = map[string]any

var validKey = regexp.MustCompile(`^[A-Za-z0-9_.:-]{16,128}$`)
var invalid = domain.ErrInvalidArgument
var denied = domain.ErrForbidden

func decode(r *http.Request, out any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if decoder.Decode(out) != nil || decoder.Decode(new(any)) != io.EOF {
		return invalid
	}
	return nil
}
func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Path == "/readyz" {
		s.catalog.mu.RLock()
		ready := len(s.catalog.skus) > 0
		s.catalog.mu.RUnlock()
		if !ready || s.db.Ping(r.Context()) != nil {
			w.WriteHeader(503)
		}
		return
	}
	if len(s.token) < 32 || len(r.Header.Values("X-Internal-Token")) != 1 || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Internal-Token")), []byte(s.token)) != 1 {
		fail(w, 401, "UNAUTHENTICATED")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16384)
	value, err := s.handle(r)
	if err != nil {
		switch {
		case errors.Is(err, invalid), errors.Is(err, domain.ErrMediaPolicy), errors.Is(err, domain.ErrMediaNotReady), errors.Is(err, domain.ErrMediaUnsafe):
			fail(w, 422, "INVALID_REVIEW")
		case errors.Is(err, denied):
			fail(w, 403, "FORBIDDEN")
		case errors.Is(err, domain.ErrNotFound), errors.Is(err, pgx.ErrNoRows):
			fail(w, 404, "NOT_FOUND")
		case errors.Is(err, domain.ErrIdempotencyConflict), errors.Is(err, domain.ErrConflict):
			fail(w, 409, "REVIEW_CONFLICT")
		default:
			log.Printf("review dependency failed: %T", err)
			fail(w, 503, "REVIEWS_UNAVAILABLE")
		}
		return
	}
	if raw, ok := value.([]byte); ok {
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Write(raw)
		return
	}
	json.NewEncoder(w).Encode(value)
}
func fail(w http.ResponseWriter, code int, name string) {
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(data{"code": name, "message": "Không thể xử lý đánh giá.", "requestId": uuid.NewString(), "errors": []any{}})
}
func receipt(o reviews.Receipt, e error) (any, error) {
	return data{"id": o.ID, "version": o.Version}, e
}
func (s *server) handle(r *http.Request) (any, error) {
	ctx := r.Context()
	staff := strings.HasPrefix(r.URL.Path, "/api/admin/reviews/")
	prefix := "/api/reviews/"
	if staff {
		prefix = "/api/admin/reviews/"
	}
	if !strings.HasPrefix(r.URL.Path, prefix) {
		return nil, domain.ErrNotFound
	}
	path := strings.TrimPrefix(r.URL.Path, prefix)
	kind, raw, _ := strings.Cut(path, "/")
	id, _ := uuid.Parse(raw)
	principal, _ := uuid.Parse(r.Header.Get("X-User-ID"))
	has := func(k string) bool { return strings.Contains(","+r.Header.Get("X-Permissions")+",", ","+k+",") }
	key := r.Header.Get("Idempotency-Key")
	post := r.Method == "POST"
	if post && (!validKey.MatchString(key) || len(r.Header.Values("Idempotency-Key")) != 1) {
		return nil, invalid
	}
	if !post && r.Method != "GET" {
		return nil, invalid
	}
	if !staff && !post && path == "ratings" {
		return s.ratings(ctx, r.URL.Query().Get("ids"))
	}
	if !staff && !post && id != uuid.Nil {
		if kind == "products" {
			return s.list(r, id, false)
		}
		if kind == "photos" {
			return s.photo(ctx, id, false)
		}
	}
	if principal == uuid.Nil {
		return nil, denied
	}
	if staff {
		if !has("REVIEW_VIEW") {
			return nil, denied
		}
		if !post && path == "trends" {
			return s.trends(ctx, r.URL.Query().Get("period"), r.URL.Query().Get("sku"))
		}
		if post && path == "tickets" {
			if !has("REVIEW_REPLY") || !has("TICKET_QUEUE_VIEW") || !has("TICKET_CLAIM") {
				return nil, denied
			}
			var in linkCommand
			if decode(r, &in) != nil {
				return nil, invalid
			}
			return s.link(ctx, principal, key, in)
		}
		if !post && path == "inbox" {
			return s.list(r, uuid.Nil, true)
		}
		if !post && kind == "photos" && has("REVIEW_PHOTO_MODERATE") {
			return s.photo(ctx, id, true)
		}
		if post && path == "actions" {
			var in struct {
				ID      uuid.UUID
				Version int64
				Action  reviews.Action
				Text    string
				Photo   uuid.UUID `json:"photo_id"`
			}
			if decode(r, &in) != nil {
				return nil, invalid
			}
			if in.Action == "APPROVE_PHOTO" || in.Action == "REJECT_PHOTO" {
				if !has("REVIEW_PHOTO_MODERATE") {
					return nil, denied
				}
				return s.decide(ctx, principal, key, in.ID, in.Version, in.Photo, string(in.Action), strings.TrimSpace(in.Text))
			}
			return receipt(s.service.Respond(ctx, reviews.Staff{Principal: principal, CanReplyGlobal: has("REVIEW_REPLY"), CanModerateGlobal: has("REVIEW_MODERATE")}, key, reviews.Change{ID: in.ID, Version: in.Version, Action: in.Action, Text: in.Text}))
		}
		return nil, denied
	}
	if !has("REVIEW_CREATE") {
		return nil, denied
	}
	actor := reviews.Author{Principal: principal, CanReview: true}
	if !post && kind == "orders" && id != uuid.Nil {
		return s.lines(ctx, id, principal)
	}
	if !post {
		return nil, invalid
	}
	switch path {
	case "uploads":
		return s.upload(r, principal, key)
	case "submissions":
		var sub reviews.Submission
		if decode(r, &sub) != nil || len(sub.FileIDs) > 5 {
			return nil, invalid
		}
		for _, file := range sub.FileIDs {
			if err := s.clean(ctx, principal, file); err != nil {
				return nil, err
			}
		}
		return receipt(s.service.Create(ctx, actor, key, sub))
	case "edits":
		var in struct {
			ID      uuid.UUID
			Version int64
			Rating  int
			Comment string
		}
		if decode(r, &in) != nil {
			return nil, invalid
		}
		return receipt(s.service.Edit(ctx, actor, key, reviews.Change{ID: in.ID, Version: in.Version, Stars: in.Rating, Text: in.Comment, Action: reviews.Edit}))
	}
	return nil, domain.ErrNotFound
}

func page(r *http.Request) int {
	n, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if n < 1 || n > 10000 {
		return 1
	}
	return n
}

package worker

import (
	"context"
	"errors"
	"os"
	"reflect"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omamx/shipping-service/migrations"
	"github.com/rs/zerolog"
)

type outboxPublisherFunc func(context.Context, string, string, []byte) error

func (publish outboxPublisherFunc) Publish(ctx context.Context, topic, key string, payload []byte) error {
	return publish(ctx, topic, key, payload)
}

func TestOutboxPublishesQAShipmentsWhenLegacyTopicIsUnavailable(t *testing.T) {
	dsn := os.Getenv("SHIPPING_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("SHIPPING_TEST_DATABASE_URL is required for PostgreSQL integration")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()

	schema := "outbox_" + uuid.NewString()
	schemaSQL := pgx.Identifier{schema}.Sanitize()
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schemaSQL); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.Exec(ctx, "DROP SCHEMA "+schemaSQL+" CASCADE"); err != nil {
			t.Error(err)
		}
	}()

	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schemaSQL
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	if _, err = migrations.Apply(ctx, pool); err != nil {
		t.Fatal(err)
	}
	cod := uuid.MustParse("02aefafc-4ef8-445a-96e0-f93c366e22c3")
	vietQR := uuid.MustParse("6dfb4426-3e92-4971-8d70-4ecfbb55801e")
	legacyHead, legacyNext := uuid.New(), uuid.New()
	for index, id := range []uuid.UUID{legacyHead, legacyNext, cod, vietQR} {
		topic, key, aggregateID := "shipping.events.v2", id.String(), id
		if index < 2 {
			topic, key, aggregateID = "shipping.events.v1", legacyHead.String(), legacyHead
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO outbox_events (id,aggregate_id,aggregate_type,event_type,topic,partition_key,payload,occurred_at)
			VALUES ($1,$2,'SHIPMENT','SHIPMENT_CREATED',$3,$4,'{}',now()+$5::int*interval '1 second')`,
			id, aggregateID, topic, key, index); err != nil {
			t.Fatal(err)
		}
	}

	missingTopic := errors.New("unknown topic")
	var published []string
	legacyCalls := 0
	publisher := outboxPublisherFunc(func(_ context.Context, topic, key string, _ []byte) error {
		if topic == "shipping.events.v1" {
			legacyCalls++
			return missingTopic
		}
		published = append(published, key)
		return nil
	})
	worker := NewOutbox(pool, publisher, 0, zerolog.Nop())
	if err = worker.publishBatch(ctx); !errors.Is(err, missingTopic) {
		t.Fatalf("publish batch error = %v", err)
	}
	if legacyCalls != 1 || !reflect.DeepEqual(published, []string{cod.String(), vietQR.String()}) {
		t.Fatalf("legacy calls = %d, QA shipments published = %v", legacyCalls, published)
	}
	var headDeferred, nextPending, bothPublished bool
	if err = pool.QueryRow(ctx, `
		SELECT
			(SELECT published_at IS NULL AND attempts=1 AND next_attempt_at>now() FROM outbox_events WHERE id=$1),
			(SELECT published_at IS NULL AND attempts=0 FROM outbox_events WHERE id=$2),
			(SELECT count(*)=2 FROM outbox_events WHERE id IN ($3,$4) AND published_at IS NOT NULL AND attempts=1)
		`, legacyHead, legacyNext, cod, vietQR).Scan(&headDeferred, &nextPending, &bothPublished); err != nil {
		t.Fatal(err)
	}
	if !headDeferred || !nextPending || !bothPublished {
		t.Fatalf("legacy deferred=%t, later event pending=%t, QA published=%t", headDeferred, nextPending, bothPublished)
	}
	if err = worker.publishBatch(ctx); err != nil || legacyCalls != 1 || len(published) != 2 {
		t.Fatalf("immediate retry published events again: %v, legacy=%d, QA=%v", err, legacyCalls, published)
	}

	// A persistent failure must not keep the entire retry cohort on a short timer.
	if _, err = pool.Exec(ctx, "UPDATE outbox_events SET attempts=9, next_attempt_at=now() WHERE id=$1", legacyHead); err != nil {
		t.Fatal(err)
	}
	if err = worker.publishBatch(ctx); !errors.Is(err, missingTopic) || legacyCalls != 2 {
		t.Fatalf("retry error=%v, calls=%d", err, legacyCalls)
	}
	var backedOff bool
	if err = pool.QueryRow(ctx, "SELECT attempts=10 AND published_at IS NULL AND next_attempt_at>now()+interval '4 minutes' FROM outbox_events WHERE id=$1", legacyHead).Scan(&backedOff); err != nil || !backedOff {
		t.Fatal("expected sustained failure to back off", err)
	}
	// Simulate broker recovery. Deliver the head first, then the next record.
	if _, err = pool.Exec(ctx, "UPDATE outbox_events SET next_attempt_at=now() WHERE id=$1", legacyHead); err != nil {
		t.Fatal(err)
	}
	recovered := NewOutbox(pool, outboxPublisherFunc(func(_ context.Context, topic, key string, _ []byte) error {
		if topic != "shipping.events.v1" || key != legacyHead.String() {
			t.Fatalf("unexpected replay %s %s", topic, key)
		}
		return nil
	}), 0, zerolog.Nop())
	for remaining := 1; remaining >= 0; remaining-- {
		if err = recovered.publishBatch(ctx); err != nil {
			t.Fatal(err)
		}
		var n int
		if err = pool.QueryRow(ctx, "SELECT count(*) FROM outbox_events WHERE published_at IS NULL").Scan(&n); err != nil || n != remaining {
			t.Fatalf("pending=%d, want %d: %v", n, remaining, err)
		}
	}
}

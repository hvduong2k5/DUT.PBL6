package main

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omamx/care-service/internal/infrastructure/kafka"
	"github.com/omamx/care-service/internal/worker"
	broker "github.com/segmentio/kafka-go"
)

type ratingEvent struct {
	Type    string
	Source  string
	Subject string
	Data    struct {
		Product uuid.UUID `json:"product_id"`
		SKU     string    `json:"sku_code"`
		Version int64     `json:"version"`
		Count   int64     `json:"review_count"`
		Sum     int64     `json:"star_sum"`
	}
}

// A matching source snapshot prevents a stale or fabricated high version
// from overwriting the display. A tombstone is a versioned zero count.
func project(ctx context.Context, db *pgxpool.Pool, msg broker.Message) error {
	var e ratingEvent
	if json.Unmarshal(msg.Value, &e) != nil || e.Type != "rating.updated.v1" || e.Source != "https://omama.vn/services/care-service" || e.Data.Product == uuid.Nil || string(msg.Key) != e.Data.Product.String() || e.Subject != "product_rating:"+string(msg.Key) {
		log.Print("ignored invalid rating event")
		return nil
	}
	d := e.Data
	_, err := db.Exec(ctx, `INSERT INTO review_catalog_ratings AS c (product_id,sku_code,version,review_count,star_sum)
 SELECT product_id,sku_code,version,review_count,star_sum FROM product_rating_totals
 WHERE product_id=$1 AND sku_code=$2 AND version=$3 AND review_count=$4 AND star_sum=$5
 ON CONFLICT(product_id,sku_code) DO UPDATE SET
 version=excluded.version,review_count=excluded.review_count,star_sum=excluded.star_sum,synced_at=now()
 WHERE c.version < excluded.version`, d.Product, d.SKU, d.Version, d.Count, d.Sum)
	return err
}

func runRatings(ctx context.Context, db *pgxpool.Pool, topic string) {
	if os.Getenv("REVIEW_KAFKA_BROKERS") == "" {
		return
	}
	brokers := strings.Split(env("REVIEW_KAFKA_BROKERS"), ",")
	reader := broker.NewReader(broker.ReaderConfig{Brokers: brokers, Topic: topic, GroupID: env("REVIEW_RATING_GROUP"), StartOffset: broker.FirstOffset, MaxWait: time.Second, MaxBytes: 1 << 20})
	writer := kafka.NewProducer(brokers)
	relay := worker.NewOutbox(db, writer, time.Second, 25)
	relay.Start(ctx)
	go func() {
		defer reader.Close()
		for ctx.Err() == nil {
			msg, err := reader.FetchMessage(ctx)
			if err != nil {
				log.Print("rating consumer unavailable")
				time.Sleep(3 * time.Second)
				continue
			}
			for ctx.Err() == nil {
				if err = project(ctx, db, msg); err == nil {
					err = reader.CommitMessages(ctx, msg)
				}
				if err == nil {
					break
				}
				log.Print("rating projection retry")
				time.Sleep(2 * time.Second)
			}
		}
	}()
}

func (s *server) ratings(ctx context.Context, raw string) (any, error) {
	ids := strings.Split(raw, ",")
	if len(ids) > 60 {
		return nil, invalid
	}
	eligible := []uuid.UUID{}
	s.catalog.mu.RLock()
	for _, v := range ids {
		id, err := uuid.Parse(v)
		if err != nil {
			s.catalog.mu.RUnlock()
			return nil, invalid
		}
		if s.catalog.products[id] != "" {
			eligible = append(eligible, id)
		}
	}
	s.catalog.mu.RUnlock()
	rows, err := s.db.Query(ctx, `SELECT c.product_id,c.review_count,c.star_sum FROM review_catalog_ratings c
 JOIN product_rating_totals t USING(product_id,sku_code,version)
 WHERE c.product_id=ANY($1::uuid[]) AND c.sku_code='' AND c.review_count>0`, eligible)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := data{}
	for rows.Next() {
		var id uuid.UUID
		var n, sum int64
		if err = rows.Scan(&id, &n, &sum); err != nil {
			return nil, err
		}
		out[id.String()] = data{"count": n, "average": float64(sum) / float64(n)}
	}
	return data{"ratings": out}, rows.Err()
}

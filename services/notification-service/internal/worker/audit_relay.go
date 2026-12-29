// Package worker relays committed audit_outbox rows to audit.events.v1.
package worker

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/segmentio/kafka-go"
)

// RunAuditRelay publishes pending audit rows until ctx ends. Rows without a
// payload (written before migration 002) are skipped and stay pending.
func RunAuditRelay(ctx context.Context, pool *pgxpool.Pool, brokers string) {
	addrs := strings.Split(brokers, ",")
	writer := &kafka.Writer{Addr: kafka.TCP(addrs...), Balancer: &kafka.Hash{}, RequiredAcks: kafka.RequireAll, WriteTimeout: 5 * time.Second, AllowAutoTopicCreation: true}
	defer writer.Close()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		if err := publishBatch(ctx, pool, writer); err != nil && ctx.Err() == nil {
			slog.Warn("notification audit relay cycle failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func publishBatch(ctx context.Context, pool *pgxpool.Pool, writer *kafka.Writer) error {
	rows, err := pool.Query(ctx, `SELECT id::text,topic,partition_key,payload FROM audit_outbox
		WHERE published_at IS NULL AND payload IS NOT NULL AND next_attempt_at<=now()
		ORDER BY created_at,id LIMIT 20`)
	if err != nil {
		return err
	}
	type row struct {
		id, topic, key string
		payload        []byte
	}
	var batch []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.topic, &r.key, &r.payload); err != nil {
			rows.Close()
			return err
		}
		batch = append(batch, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, r := range batch {
		wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		err := writer.WriteMessages(wctx, kafka.Message{Topic: r.topic, Key: []byte(r.key), Value: r.payload})
		cancel()
		if err != nil {
			_, _ = pool.Exec(ctx, `UPDATE audit_outbox SET attempts=attempts+1,last_error=$2,
				next_attempt_at=now()+(LEAST(POWER(2,LEAST(attempts+1,8)),300)*interval '1 second') WHERE id=$1::uuid`, r.id, err.Error())
			continue
		}
		if _, err := pool.Exec(ctx, "UPDATE audit_outbox SET published_at=now(),last_error=NULL WHERE id=$1::uuid", r.id); err != nil {
			return err
		}
	}
	return nil
}

//go:build kafkatls

package app

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/segmentio/kafka-go"
)

func TestOrderKafkaTLSRoundTrip(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.KafkaTLS == nil || cfg.KafkaTLS.InsecureSkipVerify {
		t.Fatal("verified TLS required")
	}
	topic := "order-" + os.Getenv("DRILL_MODE")
	w := cfg.newKafkaWriter()
	defer w.Close()
	if err = w.WriteMessages(ctx, kafka.Message{Topic: topic, Key: []byte("order"), Value: []byte("placed")}); err != nil {
		t.Fatal(err)
	}
	svc := Service{C: cfg}
	reader := svc.newKafkaReader(kafka.ReaderConfig{Topic: topic, GroupID: topic, MinBytes: 1, MaxBytes: 1 << 20})
	defer reader.Close()
	m, err := reader.FetchMessage(ctx)
	if err != nil || string(m.Value) != "placed" || m.Offset != 0 {
		t.Fatalf("order delivery: %v", err)
	}
	if err = reader.CommitMessages(ctx, m); err != nil {
		t.Fatal(err)
	}
}

//go:build kafkatls

package worker

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/segmentio/kafka-go"
)

// Both runs use the same topic and group on a disposable broker. The second
// run must resume at the next offset after switching to a mutual TLS listener.
func TestFulfillmentKafkaTLSRoundTrip(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cfg, err := LoadKafkaConfig()
	if err != nil {
		t.Fatal(err)
	}
	defer cfg.CloseIdleConnections()
	mode := os.Getenv("DRILL_MODE")
	var offset int64
	switch mode {
	case "tls":
	case "mtls":
		offset = 1
	default:
		t.Fatal("requires isolated broker")
	}
	if cfg.transport == nil || cfg.transport.TLS == nil || cfg.transport.TLS.InsecureSkipVerify || len(cfg.transport.TLS.Certificates) != int(offset) {
		t.Fatal("unexpected Kafka TLS configuration")
	}
	w := cfg.Writer()
	defer w.Close()
	if err = w.WriteMessages(ctx, kafka.Message{Topic: "order.events.v3", Key: []byte("fixture"), Value: []byte(mode)}); err != nil {
		t.Fatal(err)
	}
	r := cfg.ReadyReader()
	defer r.Close()
	m, err := r.FetchMessage(ctx)
	if err != nil || string(m.Value) != mode || m.Offset != offset || string(m.Key) != "fixture" {
		t.Fatalf("unexpected offset %d, want %d: %v", m.Offset, offset, err)
	}
	if err = r.CommitMessages(ctx, m); err != nil {
		t.Fatal(err)
	}
}

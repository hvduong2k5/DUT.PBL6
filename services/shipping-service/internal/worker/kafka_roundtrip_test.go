//go:build kafkatls

package worker

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/omamx/shipping-service/internal/config"
	broker "github.com/omamx/shipping-service/internal/infrastructure/kafka"
	"github.com/rs/zerolog"
)

func TestShippingKafkaTLSRoundTrip(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.KafkaTLS == nil || cfg.KafkaTLS.InsecureSkipVerify {
		t.Fatal("verified TLS required")
	}
	topic := "shipping-" + os.Getenv("DRILL_MODE")
	producer := broker.NewProducerWithTLS(cfg.KafkaBrokers, cfg.KafkaTLS)
	defer producer.Close()
	if err = producer.Publish(ctx, topic, "shipment", []byte("created")); err != nil {
		t.Fatal(err)
	}
	for _, version := range []string{"v1", "v2"} {
		factory := NewPackingConsumer
		if version == "v2" {
			factory = NewPackingV2Consumer
		}
		consumer := factory(cfg.KafkaBrokers, topic, topic+"-"+version, nil, nil, "", "", zerolog.Nop(), WithPackingTLS(cfg.KafkaTLS))
		defer consumer.Close()
		m, err := consumer.reader.FetchMessage(ctx)
		if err != nil || string(m.Value) != "created" || m.Offset != 0 {
			t.Fatalf("shipping %s delivery: %v", version, err)
		}
		if err = consumer.reader.CommitMessages(ctx, m); err != nil {
			t.Fatal(err)
		}
	}
}

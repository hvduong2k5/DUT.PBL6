package kafka

import (
	"context"
	"dut-pbl6/inventory-service/internal/returninspection"
	"time"

	"github.com/segmentio/kafka-go"
)

// Dedicated acknowledged producer for disposal results; never stock routing.
type ReturnDisposalProducer struct{ writer *kafka.Writer }

func NewReturnDisposalProducer(brokers []string) *ReturnDisposalProducer {
	return &ReturnDisposalProducer{writer: &kafka.Writer{
		Addr: kafka.TCP(brokers...), Topic: returninspection.DisposalTopic,
		Balancer: &kafka.Hash{}, RequiredAcks: kafka.RequireAll, Async: false,
		MaxAttempts: 1, WriteTimeout: 4 * time.Second, ReadTimeout: 4 * time.Second,
		AllowAutoTopicCreation: false,
	}}
}

func (p *ReturnDisposalProducer) Publish(ctx context.Context, topic, key string, raw []byte) error {
	if topic != returninspection.DisposalTopic {
		return kafka.UnknownTopicOrPartition
	}
	return p.writer.WriteMessages(ctx, kafka.Message{Key: []byte(key), Value: raw})
}
func (p *ReturnDisposalProducer) Close() error { return p.writer.Close() }

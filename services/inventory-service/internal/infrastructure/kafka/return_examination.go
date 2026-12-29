package kafka

import (
	"context"
	"dut-pbl6/inventory-service/internal/returninspection"
	"time"

	"github.com/segmentio/kafka-go"
)

// Dedicated acknowledged producer; never LogEventPublisher or stock routing.
type ReturnExaminationProducer struct{ writer *kafka.Writer }

func NewReturnExaminationProducer(brokers []string) *ReturnExaminationProducer {
	return &ReturnExaminationProducer{writer: &kafka.Writer{
		Addr: kafka.TCP(brokers...), Topic: returninspection.ExaminationTopic,
		Balancer: &kafka.Hash{}, RequiredAcks: kafka.RequireAll, Async: false,
		MaxAttempts: 1, WriteTimeout: 4 * time.Second, ReadTimeout: 4 * time.Second,
		AllowAutoTopicCreation: false,
	}}
}

func (p *ReturnExaminationProducer) Publish(ctx context.Context, topic, key string, raw []byte) error {
	if topic != returninspection.ExaminationTopic {
		return kafka.UnknownTopicOrPartition
	}
	return p.writer.WriteMessages(ctx, kafka.Message{Key: []byte(key), Value: raw})
}
func (p *ReturnExaminationProducer) Close() error { return p.writer.Close() }

package worker

import (
	"context"
	"log"
	"time"

	"github.com/omamx/care-service/internal/inspection"
	"github.com/segmentio/kafka-go"
)

type ExaminationInbox interface {
	ReceiveExamination(context.Context, string, int, int64, []byte, []byte) error
	ProjectOneExamination(context.Context) (bool, error)
}
type examinationReader interface {
	FetchMessage(context.Context) (kafka.Message, error)
	CommitMessages(context.Context, ...kafka.Message) error
}

func waitExamination(ctx context.Context) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(time.Second):
		return true
	}
}

// Explicit earliest replay, sequential fetch/store/commit. Never fetch N+1 while
// N is unpersisted or its offset commit is uncertain. DB inbox dedupes replays.
func ingestExaminations(ctx context.Context, reader examinationReader, repo ExaminationInbox) {
	for ctx.Err() == nil {
		msg, err := reader.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() == nil {
				log.Print("[CareExaminationInbox] broker read unavailable")
			}
			if !waitExamination(ctx) {
				return
			}
			continue
		}
		for {
			if err = repo.ReceiveExamination(ctx, msg.Topic, msg.Partition, msg.Offset, msg.Key, msg.Value); err == nil {
				break
			}
			if ctx.Err() == nil {
				log.Print("[CareExaminationInbox] durable ingress unavailable; offset retained")
			}
			if !waitExamination(ctx) {
				return
			}
		}
		for {
			if err = reader.CommitMessages(ctx, msg); err == nil {
				break
			}
			if ctx.Err() == nil {
				log.Print("[CareExaminationInbox] offset acknowledgement unavailable; inbox retained")
			}
			if !waitExamination(ctx) {
				return
			}
		}
	}
}
func RunReturnExaminations(ctx context.Context, brokers []string, repo ExaminationInbox) {
	reader := kafka.NewReader(kafka.ReaderConfig{Brokers: brokers, Topic: inspection.ExaminationTopic, GroupID: inspection.ExaminationConsumer, StartOffset: kafka.FirstOffset, CommitInterval: 0, MinBytes: 1, MaxBytes: 1 << 20, MaxWait: time.Second})
	defer reader.Close()
	done := make(chan struct{})
	go func() { defer close(done); ingestExaminations(ctx, reader, repo) }()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			<-done
			return
		case <-ticker.C:
			for i := 0; i < 10; i++ {
				worked, err := repo.ProjectOneExamination(ctx)
				if err != nil {
					if ctx.Err() == nil {
						log.Print("[CareExaminationInbox] projection unavailable; inbox retained")
					}
					break
				}
				if !worked {
					break
				}
			}
		}
	}
}

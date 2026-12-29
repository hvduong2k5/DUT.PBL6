package worker

import (
	"context"
	"log"
	"time"

	"github.com/omamx/care-service/internal/inspection"
	"github.com/segmentio/kafka-go"
)

type DispositionInbox interface {
	ReceiveDisposal(context.Context, string, int, int64, []byte, []byte) error
	ProjectOneDisposal(context.Context) (bool, error)
}

// receiveOnly lets the existing sequential fetch/store/commit loop serve disposal
// events: it only ever calls ReceiveExamination, which is bound to ReceiveDisposal.
type receiveOnly struct{ receive func(context.Context, string, int, int64, []byte, []byte) error }

func (r receiveOnly) ReceiveExamination(ctx context.Context, topic string, partition int, offset int64, key, value []byte) error {
	return r.receive(ctx, topic, partition, offset, key, value)
}
func (receiveOnly) ProjectOneExamination(context.Context) (bool, error) { return false, nil }

func RunReturnDispositions(ctx context.Context, brokers []string, repo DispositionInbox) {
	reader := kafka.NewReader(kafka.ReaderConfig{Brokers: brokers, Topic: inspection.DisposalTopic, GroupID: inspection.DisposalConsumer, StartOffset: kafka.FirstOffset, CommitInterval: 0, MinBytes: 1, MaxBytes: 1 << 20, MaxWait: time.Second})
	defer reader.Close()
	done := make(chan struct{})
	go func() { defer close(done); ingestExaminations(ctx, reader, receiveOnly{repo.ReceiveDisposal}) }()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			<-done
			return
		case <-ticker.C:
			for i := 0; i < 10; i++ {
				worked, err := repo.ProjectOneDisposal(ctx)
				if err != nil {
					if ctx.Err() == nil {
						log.Print("[CareDisposalInbox] projection unavailable; inbox retained")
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

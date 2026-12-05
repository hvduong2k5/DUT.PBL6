package worker

import (
	"context"
	"errors"
	"github.com/segmentio/kafka-go"
	"github.com/stretchr/testify/require"
	"testing"
)

type examinationTransportFixture struct {
	calls                           []string
	receiveFailures, commitFailures int
	cancel                          context.CancelFunc
}

func (f *examinationTransportFixture) FetchMessage(ctx context.Context) (kafka.Message, error) {
	f.calls = append(f.calls, "fetch")
	return kafka.Message{Topic: "inventory.return-examinations.v1", Offset: 7}, nil
}
func (f *examinationTransportFixture) ReceiveExamination(ctx context.Context, _ string, _ int, offset int64, _, _ []byte) error {
	f.calls = append(f.calls, "store")
	if offset != 7 {
		panic("offset changed")
	}
	if f.receiveFailures > 0 {
		f.receiveFailures--
		return errors.New("database unavailable")
	}
	return nil
}
func (f *examinationTransportFixture) ProjectOneExamination(context.Context) (bool, error) {
	return false, nil
}
func (f *examinationTransportFixture) CommitMessages(ctx context.Context, msg ...kafka.Message) error {
	f.calls = append(f.calls, "commit")
	if f.commitFailures > 0 {
		f.commitFailures--
		return errors.New("ack lost")
	}
	f.cancel()
	return nil
}
func TestExaminationIngressNeverSkipsUncertainOffset(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f := &examinationTransportFixture{receiveFailures: 1, commitFailures: 1, cancel: cancel}
	ingestExaminations(ctx, f, f)
	require.Equal(t, []string{"fetch", "store", "store", "commit", "commit"}, f.calls)
}

package worker

import (
	"context"
	"errors"
	"testing"

	"github.com/hvduong2k5/DUT.PBL6/services/content-service/internal/repository"
)

type fakeAuditStore struct {
	message   repository.AuditOutboxMessage
	found     bool
	claimErr  error
	marked    []string
	retried   []string
	retryErrs []string
}

func (f *fakeAuditStore) ClaimAuditEvent(context.Context) (repository.AuditOutboxMessage, bool, error) {
	return f.message, f.found, f.claimErr
}
func (f *fakeAuditStore) MarkAuditEventPublished(_ context.Context, id string) error {
	f.marked = append(f.marked, id)
	return nil
}
func (f *fakeAuditStore) RetryAuditEvent(_ context.Context, id, failure string) error {
	f.retried = append(f.retried, id)
	f.retryErrs = append(f.retryErrs, failure)
	return nil
}

type fakeAuditPublisher struct {
	published [][]byte
	err       error
}

func (f *fakeAuditPublisher) Publish(_ context.Context, _, _ string, payload []byte) error {
	if f.err != nil {
		return f.err
	}
	f.published = append(f.published, payload)
	return nil
}

func TestAuditOutboxDispatchPublishesThenAcknowledges(t *testing.T) {
	store := &fakeAuditStore{message: repository.AuditOutboxMessage{ID: "event-1", Topic: "audit.events.v1", Key: "entity-1", Payload: []byte(`{"type":"vn.omama.audit.record.v1"}`)}, found: true}
	publisher := &fakeAuditPublisher{}
	found, err := NewAuditOutboxWorker(store, publisher, nil).DispatchOne(context.Background())
	if err != nil || !found {
		t.Fatalf("dispatch: %v %v", found, err)
	}
	if len(publisher.published) != 1 || len(store.marked) != 1 || store.marked[0] != "event-1" {
		t.Fatalf("publish/ack mismatch: %+v %+v", publisher.published, store.marked)
	}
}

func TestAuditOutboxDispatchRetriesPublishFailure(t *testing.T) {
	store := &fakeAuditStore{message: repository.AuditOutboxMessage{ID: "event-2"}, found: true}
	publisher := &fakeAuditPublisher{err: errors.New("broker down")}
	found, err := NewAuditOutboxWorker(store, publisher, nil).DispatchOne(context.Background())
	if err == nil || !found {
		t.Fatalf("failure was not surfaced: %v %v", found, err)
	}
	if len(store.retried) != 1 || store.retried[0] != "event-2" || len(store.marked) != 0 {
		t.Fatalf("retry bookkeeping mismatch: %+v %+v", store.retried, store.marked)
	}
}

func TestAuditOutboxDispatchWithoutWork(t *testing.T) {
	found, err := NewAuditOutboxWorker(&fakeAuditStore{}, &fakeAuditPublisher{}, nil).DispatchOne(context.Background())
	if err != nil || found {
		t.Fatalf("empty dispatch: %v %v", found, err)
	}
}

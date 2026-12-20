package returninspection

import (
	"encoding/json"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func completedDisposal(t *testing.T) (Store, disposalFixtureData, string) {
	t.Helper()
	s := Store{inspectionDB(t)}
	f := disposalFixture(t, s.DB)
	proposal := approvedDisposal(t, s, f)
	time.Sleep(20 * time.Millisecond)
	_, _, err := s.CompleteDisposal(context.Background(), f.request, f.warehouse, f.maker, uuid.NewString(), uuid.NewString(), proposal.ProposalID, DisposalCompletionCommand{1, "WAREHOUSE-RECORD-1", "Private note", time.Now().UTC()})
	require.NoError(t, err)
	var id string
	require.NoError(t, s.DB.QueryRow(`SELECT event_id::text FROM inventory_return_disposal_results`).Scan(&id))
	return s, f, id
}

func TestDisposalCompletionEnrollsDeliveryAndPublishesOnceAcknowledged(t *testing.T) {
	s, f, id := completedDisposal(t)
	var status string
	require.NoError(t, s.DB.QueryRow(`SELECT status FROM inventory_return_disposal_deliveries WHERE event_id=$1`, id).Scan(&status))
	require.Equal(t, "PENDING", status, "completion must enroll delivery atomically and never publish inline")

	var topic, key string
	var body []byte
	w := DisposalDelivery{s, examinationPublisherFunc(func(_ context.Context, t2, k string, raw []byte) error {
		topic, key, body = t2, k, raw
		return nil
	})}
	worked, err := w.ProcessOne(context.Background())
	require.NoError(t, err)
	require.True(t, worked)
	require.Equal(t, DisposalTopic, topic)
	require.NotEmpty(t, key)
	var event DisposalEvent
	require.NoError(t, jsonUnmarshal(body, &event))
	require.Equal(t, id, event.ID)
	require.Equal(t, DisposalEventType, event.Type)
	require.Equal(t, f.inspection, event.Data.InspectionID)
	require.NoError(t, s.DB.QueryRow(`SELECT status FROM inventory_return_disposal_deliveries WHERE event_id=$1`, id).Scan(&status))
	require.Equal(t, "PUBLISHED", status)
	worked, err = w.ProcessOne(context.Background())
	require.NoError(t, err)
	require.False(t, worked, "an acknowledged event is never sent again")
}

func TestDisposalDeliveryRetriesBrokerFailureThenFailsClosed(t *testing.T) {
	s, _, id := completedDisposal(t)
	w := DisposalDelivery{s, examinationPublisherFunc(func(context.Context, string, string, []byte) error { return errors.New("broker down with private detail") })}
	for i := 1; i <= 8; i++ {
		_, err := s.DB.Exec(`UPDATE inventory_return_disposal_deliveries SET next_attempt_at=clock_timestamp() WHERE event_id=$1 AND status='PENDING'`, id)
		require.NoError(t, err)
		worked, err := w.ProcessOne(context.Background())
		require.NoError(t, err)
		require.True(t, worked)
	}
	var status, code string
	var attempts int
	require.NoError(t, s.DB.QueryRow(`SELECT status,attempts,error_code FROM inventory_return_disposal_deliveries WHERE event_id=$1`, id).Scan(&status, &attempts, &code))
	require.Equal(t, "FAILED", status)
	require.Equal(t, 8, attempts)
	require.Equal(t, "BROKER_UNAVAILABLE", code, "only a fixed safe code is retained")
}

func jsonUnmarshal(raw []byte, v any) error { return json.Unmarshal(raw, v) }

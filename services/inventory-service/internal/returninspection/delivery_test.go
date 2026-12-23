package returninspection

import (
	"context"
	"dut-pbl6/inventory-service/migrations"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type examinationPublisherFunc func(context.Context, string, string, []byte) error

func (f examinationPublisherFunc) Publish(ctx context.Context, topic, key string, raw []byte) error {
	return f(ctx, topic, key, raw)
}
func deliveryFixture(t *testing.T) (Store, Examination, string, []byte) {
	t.Helper()
	s := Store{inspectionDB(t)}
	r, g, c := examinationFixture(t, s)
	result, _, err := s.RecordExamination(context.Background(), r.ID, g.WarehouseID, uuid.NewString(), uuid.NewString(), uuid.NewString(), c)
	require.NoError(t, err)
	var id string
	var raw []byte
	require.NoError(t, s.DB.QueryRow(`SELECT event_id::text,payload FROM inventory_return_inspection_outbox WHERE inspection_id=$1`, result.ID).Scan(&id, &raw))
	return s, result, id, raw
}
func TestReturnDeliverySettings(t *testing.T) {
	for _, flag := range []string{"", "false"} {
		enabled, err := DeliveryEnabled(flag, "")
		require.NoError(t, err)
		require.False(t, enabled)
	}
	for _, pair := range [][2]string{{"TRUE", "broker:9092"}, {"true", ""}, {"true", "broker"}, {"true", "broker:0"}, {"true", "broker:65536"}, {"true", "broker:9092,"}, {"true", " broker:9092"}} {
		_, err := DeliveryEnabled(pair[0], pair[1])
		require.Error(t, err)
	}
	enabled, err := DeliveryEnabled("true", "broker:9092,[::1]:9092")
	require.NoError(t, err)
	require.True(t, enabled)
}
func TestReturnDeliveryConcurrentAcknowledgementPreservesEvidenceAndStock(t *testing.T) {
	s, result, id, raw := deliveryFixture(t)
	baseline := map[string]int{}
	for _, table := range []string{"inventory_items", "batches", "stock_receipts", "stock_adjustments", "stock_reservations", "outbox_events", "inventory_return_inspection_access"} {
		var n int
		require.NoError(t, s.DB.QueryRow("SELECT count(*) FROM "+table).Scan(&n))
		if table == "outbox_events" {
			n = nonAuditOutbox(t, s.DB)
		}
		baseline[table] = n
	}
	started, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	w := ExaminationDelivery{s, examinationPublisherFunc(func(ctx context.Context, topic, key string, body []byte) error {
		calls.Add(1)
		require.Equal(t, ExaminationTopic, topic)
		require.Equal(t, result.CaseID, key)
		require.Equal(t, raw, body)
		close(started)
		<-release
		return nil
	})}
	done := make(chan error, 1)
	go func() { _, err := w.ProcessOne(context.Background()); done <- err }()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("publisher not called")
	}
	worked, err := w.ProcessOne(context.Background())
	require.NoError(t, err)
	require.False(t, worked)
	close(release)
	require.NoError(t, <-done)
	worked, err = w.ProcessOne(context.Background())
	require.NoError(t, err)
	require.False(t, worked)
	require.EqualValues(t, 1, calls.Load())
	var state string
	var attempts int
	require.NoError(t, s.DB.QueryRow(`SELECT status,attempts FROM inventory_return_event_deliveries WHERE event_id=$1`, id).Scan(&state, &attempts))
	require.Equal(t, "PUBLISHED", state)
	require.Equal(t, 1, attempts)
	var after []byte
	require.NoError(t, s.DB.QueryRow(`SELECT payload FROM inventory_return_inspection_outbox WHERE event_id=$1`, id).Scan(&after))
	require.Equal(t, raw, after)
	for table, n := range baseline {
		var count int
		require.NoError(t, s.DB.QueryRow("SELECT count(*) FROM "+table).Scan(&count))
		if table == "outbox_events" {
			require.Equal(t, n, nonAuditOutbox(t, s.DB), table)
			continue
		}
		require.Equal(t, n, count, table)
	}
	require.Contains(t, string(raw), `"QUARANTINE"`)
	require.NotContains(t, string(raw), "Private factual examination reason")
	_, err = s.DB.Exec(`UPDATE inventory_return_inspection_outbox SET payload=payload WHERE event_id=$1`, id)
	require.Error(t, err)
	down, err := os.ReadFile(filepath.Join("..", "..", "migrations", "000013_return_event_delivery.down.sql"))
	require.NoError(t, err)
	_, err = s.DB.Exec(string(down))
	require.ErrorContains(t, err, "prevents rollback")
}
func TestReturnDeliveryRetryBackoffTerminalRetentionAndPanic(t *testing.T) {
	s, _, id, raw := deliveryFixture(t)
	var calls int
	w := ExaminationDelivery{s, examinationPublisherFunc(func(context.Context, string, string, []byte) error {
		calls++
		if calls == 1 {
			panic("private panic")
		}
		return errors.New("private broker credential")
	})}
	for attempt := 1; attempt <= 8; attempt++ {
		worked, err := w.ProcessOne(context.Background())
		require.NoError(t, err)
		require.True(t, worked)
		var state, code string
		var n int
		require.NoError(t, s.DB.QueryRow(`SELECT status,attempts,error_code FROM inventory_return_event_deliveries WHERE event_id=$1`, id).Scan(&state, &n, &code))
		require.Equal(t, attempt, n)
		require.NotContains(t, code, "private")
		if attempt == 1 {
			require.Equal(t, "PUBLISH_PANIC", code)
		} else {
			require.Equal(t, "BROKER_UNAVAILABLE", code)
		}
		if attempt == 8 {
			require.Equal(t, "FAILED", state)
		} else {
			require.Equal(t, "PENDING", state)
		}
		worked, err = w.ProcessOne(context.Background())
		require.NoError(t, err)
		require.False(t, worked)
		_, err = s.DB.Exec(`UPDATE inventory_return_event_deliveries SET next_attempt_at=clock_timestamp()-interval '1 second' WHERE event_id=$1`, id)
		require.NoError(t, err)
	}
	require.Equal(t, 8, calls)
	var after []byte
	require.NoError(t, s.DB.QueryRow(`SELECT payload FROM inventory_return_inspection_outbox WHERE event_id=$1`, id).Scan(&after))
	require.Equal(t, raw, after)
}
func TestReturnDeliveryLostDatabaseAcknowledgementRedeliversSameIdentity(t *testing.T) {
	s, _, id, raw := deliveryFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var calls int
	w := ExaminationDelivery{s, examinationPublisherFunc(func(_ context.Context, _ string, _ string, body []byte) error {
		calls++
		require.Equal(t, raw, body)
		if calls == 1 {
			cancel()
		}
		return nil
	})}
	_, err := w.ProcessOne(ctx)
	require.Error(t, err)
	var state string
	require.NoError(t, s.DB.QueryRow(`SELECT status FROM inventory_return_event_deliveries WHERE event_id=$1`, id).Scan(&state))
	require.Equal(t, "PENDING", state)
	worked, err := w.ProcessOne(context.Background())
	require.NoError(t, err)
	require.True(t, worked)
	require.Equal(t, 2, calls)
}
func TestReturnDeliveryInvalidEvidenceIsRetainedAndNeverPublished(t *testing.T) {
	s, _, id, _ := deliveryFixture(t)
	_, err := s.DB.Exec(`ALTER TABLE inventory_return_inspection_outbox DISABLE TRIGGER inventory_return_inspection_outbox_guard;
UPDATE inventory_return_inspection_outbox SET payload=jsonb_set(payload,'{data,disposition}','"RESTOCKABLE"');
ALTER TABLE inventory_return_inspection_outbox ENABLE TRIGGER inventory_return_inspection_outbox_guard`)
	require.NoError(t, err)
	w := ExaminationDelivery{s, examinationPublisherFunc(func(context.Context, string, string, []byte) error { t.Fatal("corrupt evidence published"); return nil })}
	worked, err := w.ProcessOne(context.Background())
	require.NoError(t, err)
	require.True(t, worked)
	var state, code string
	require.NoError(t, s.DB.QueryRow(`SELECT status,error_code FROM inventory_return_event_deliveries WHERE event_id=$1`, id).Scan(&state, &code))
	require.Equal(t, "FAILED", state)
	require.Equal(t, "INVALID_EVIDENCE", code)
}
func TestReturnDeliveryLegacyEnrollmentAndMissingSchemaFailClosed(t *testing.T) {
	s, _, id, _ := deliveryFixture(t)
	_, err := s.DB.Exec(`DELETE FROM inventory_return_event_deliveries WHERE event_id=$1`, id)
	require.NoError(t, err)
	w := ExaminationDelivery{s, examinationPublisherFunc(func(context.Context, string, string, []byte) error { return nil })}
	worked, err := w.ProcessOne(context.Background())
	require.NoError(t, err)
	require.True(t, worked)
	_, err = s.DB.Exec(`ALTER TABLE inventory_return_event_deliveries DROP COLUMN error_code`)
	require.NoError(t, err)
	err = migrations.Verify(context.Background(), s.DB)
	require.Error(t, err)
}

func TestReturnDeliveryMigrationBackfillsRetainedEvidenceWithoutPublishing(t *testing.T) {
	s, _, id, raw := deliveryFixture(t)
	// Reconstruct the actual pre-000013 schema, not a gap below newer history.
	for _, name := range []string{"000017_return_disposal_delivery.down.sql", "000016_return_disposal_results.down.sql", "000015_return_disposal_access.down.sql", "000014_return_disposal_journal.down.sql"} {
		down, err := os.ReadFile(filepath.Join("..", "..", "migrations", name))
		require.NoError(t, err)
		_, err = s.DB.Exec(string(down))
		require.NoError(t, err)
	}
	_, err := s.DB.Exec(`DELETE FROM inventory_schema_migrations WHERE version IN ('000014','000015','000016','000017'); DROP TABLE inventory_return_event_deliveries; DELETE FROM inventory_schema_migrations WHERE version='000013'`)
	require.NoError(t, err)
	require.NoError(t, migrations.Apply(context.Background(), s.DB))
	require.NoError(t, migrations.Verify(context.Background(), s.DB))
	var state string
	var attempts int
	require.NoError(t, s.DB.QueryRow(`SELECT status,attempts FROM inventory_return_event_deliveries WHERE event_id=$1`, id).Scan(&state, &attempts))
	require.Equal(t, "PENDING", state)
	require.Zero(t, attempts)
	var after []byte
	require.NoError(t, s.DB.QueryRow(`SELECT payload FROM inventory_return_inspection_outbox WHERE event_id=$1`, id).Scan(&after))
	require.Equal(t, raw, after)
}

func TestReturnDeliveryEnrollmentFailureRollsBackExaminationAuditAndEvent(t *testing.T) {
	s := Store{inspectionDB(t)}
	r, g, c := examinationFixture(t, s)
	_, err := s.DB.Exec(`CREATE FUNCTION fail_return_delivery_test() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'test failure'; END $$;
CREATE TRIGGER fail_return_delivery_test BEFORE INSERT ON inventory_return_event_deliveries FOR EACH ROW EXECUTE FUNCTION fail_return_delivery_test()`)
	require.NoError(t, err)
	_, _, err = s.RecordExamination(context.Background(), r.ID, g.WarehouseID, uuid.NewString(), uuid.NewString(), uuid.NewString(), c)
	require.Error(t, err)
	for _, table := range []string{"inventory_return_examinations", "inventory_return_inspection_outbox", "inventory_return_inspection_access", "inventory_return_event_deliveries"} {
		var count int
		require.NoError(t, s.DB.QueryRow("SELECT count(*) FROM "+table).Scan(&count))
		require.Zero(t, count, table)
	}
}

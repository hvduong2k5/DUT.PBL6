package kafka

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"dut-pbl6/inventory-service/internal/returninspection"
	"dut-pbl6/inventory-service/internal/testdb"
	"github.com/google/uuid"
	"github.com/segmentio/kafka-go"
	"github.com/stretchr/testify/require"
)

func TestReturnExaminationProducerPolicy(t *testing.T) {
	p := NewReturnExaminationProducer([]string{"127.0.0.1:1"})
	defer p.Close()
	require.Equal(t, kafka.RequireAll, p.writer.RequiredAcks)
	require.False(t, p.writer.Async)
	require.False(t, p.writer.AllowAutoTopicCreation)
	require.Equal(t, 1, p.writer.MaxAttempts)
	require.Error(t, p.Publish(context.Background(), "inventory.events.v1", "sku", nil))
}

// Uses the fixed production topic ONLY on the explicitly disposable broker.
func TestReturnExaminationRealKafka(t *testing.T) {
	rawBrokers := os.Getenv("INVENTORY_TEST_KAFKA_BROKERS")
	if rawBrokers == "" {
		t.Skip("requires isolated INVENTORY_TEST_KAFKA_BROKERS")
	}
	brokers := strings.Split(rawBrokers, ",")
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	conn, err := kafka.DialContext(ctx, "tcp", brokers[0])
	require.NoError(t, err)
	defer conn.Close()
	require.NoError(t, conn.CreateTopics(kafka.TopicConfig{Topic: returninspection.ExaminationTopic, NumPartitions: 1, ReplicationFactor: 1}))
	reader := kafka.NewReader(kafka.ReaderConfig{Brokers: brokers, Topic: returninspection.ExaminationTopic, Partition: 0, MaxWait: time.Second})
	defer reader.Close()
	leader, err := kafka.DialLeader(ctx, "tcp", brokers[0], returninspection.ExaminationTopic, 0)
	require.NoError(t, err)
	offset, err := leader.ReadLastOffset()
	require.NoError(t, err)
	leader.Close()
	require.NoError(t, reader.SetOffset(offset))
	db := testdb.Open(t)
	s := returninspection.Store{DB: db}
	caseID, lineID := uuid.NewString(), uuid.NewString()
	r, _, err := s.Register(ctx, returninspection.Request{Version: "inventory-return-inspection-request.v1", CaseID: caseID, DecisionID: uuid.NewString(), DecisionVersion: 1, OrderID: uuid.NewString(), ShipmentID: uuid.NewString(), Lines: []returninspection.Line{{CaseLineID: lineID, OrderLineID: "line-1", SKU: "RETAIL", Quantity: 2}}}, uuid.NewString())
	require.NoError(t, err)
	g, _, err := s.GoodsReceive(ctx, r.ID, uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), returninspection.GoodsCommand{ScopeHash: r.ScopeHash, Lines: []returninspection.GoodsLine{{CaseLineID: lineID, Quantity: 1}}, Reason: "Private receiving reason"})
	require.NoError(t, err)
	_, _, err = s.RecordExamination(ctx, r.ID, g.WarehouseID, uuid.NewString(), uuid.NewString(), uuid.NewString(), returninspection.ExaminationCommand{ScopeHash: r.ScopeHash, ReceiptID: g.ID, Lines: []returninspection.ExaminationLine{{CaseLineID: lineID, Undetermined: 1}}, Reason: "Private inspection reason"})
	require.NoError(t, err)
	producer := NewReturnExaminationProducer(brokers)
	defer producer.Close()
	worked, err := (returninspection.ExaminationDelivery{Store: s, Publisher: producer}).ProcessOne(ctx)
	require.NoError(t, err)
	require.True(t, worked)
	message, err := reader.ReadMessage(ctx)
	require.NoError(t, err)
	require.Equal(t, caseID, string(message.Key))
	var expected []byte
	var id, state string
	require.NoError(t, db.QueryRow(`SELECT o.event_id::text,o.payload,d.status FROM inventory_return_inspection_outbox o JOIN inventory_return_event_deliveries d USING(event_id)`).Scan(&id, &expected, &state))
	require.Equal(t, "PUBLISHED", state)
	require.Equal(t, expected, message.Value)
	var event returninspection.ExaminationEvent
	require.NoError(t, json.Unmarshal(message.Value, &event))
	require.Equal(t, id, event.ID)
	require.Equal(t, caseID, event.Subject)
	require.Equal(t, "QUARANTINE", event.Data.Disposition)
	require.NotContains(t, string(message.Value), "Private")
	require.NotContains(t, string(message.Value), "inspected_by")
	t.Logf("EXAMINATION_BROKER_CONTRACT=%s", message.Value)
}

package worker

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/inspection"
	"github.com/omamx/care-service/internal/repository/postgres"
	careReturns "github.com/omamx/care-service/internal/returns"
	"github.com/omamx/care-service/migrations"
	"github.com/segmentio/kafka-go"
	"github.com/stretchr/testify/require"
)

// Disposable broker only: uses the production fixed topic/group and real worker.
// Order/Shipping facts and Inventory producer payload here are synthetic.
func TestReturnExaminationRealKafkaInbox(t *testing.T) {
	endpoint := os.Getenv("CARE_TEST_KAFKA_BROKERS")
	if endpoint == "" {
		t.Skip("requires isolated CARE_TEST_KAFKA_BROKERS")
	}
	brokers := strings.Split(endpoint, ",")
	ctx, pool := examinationBrokerPool(t)
	repo := postgres.NewReturnRepository(pool)
	now := time.Now().UTC().Add(-time.Second)
	actor := uuid.New()
	staff := uuid.New()
	address := careReturns.Address{Name: "Test", Phone: "0900000000", Street: "1 Test", Ward: "Test ward", Province: "Test province"}
	order := examinationOrderFixture{careReturns.OrderContext{OrderID: uuid.NewString(), OrderNumber: "ORD-TEST", CustomerID: actor, Channel: "D2C_WEB", Status: "DELIVERED", ContractVersion: "care-return-context.v1", CapturedAt: now, ReturnEligibleAt: now.Add(-time.Hour), EligibilityExpiresAt: now.Add(time.Hour), PickupAddress: address, Destination: address, Parcel: careReturns.Parcel{WeightGrams: 500, LengthCM: 20, WidthCM: 15, HeightCM: 10}, Lines: []careReturns.OrderLine{{OrderLineID: uuid.NewString(), ProductID: "product", SKU: "SKU", ProductName: "Test", PurchasedQuantity: 1, RefundableUnitCeilingMinor: 50000, Currency: "VND"}}}}
	service := careReturns.NewService(repo, order, nil)
	value, _, err := service.Create(ctx, careReturns.CreateInput{ActorID: actor, OrderID: order.value.OrderID, Resolution: "RETURN_AND_REFUND", ReasonCode: "DAMAGED", Lines: []careReturns.RequestedLine{{OrderLineID: order.value.Lines[0].OrderLineID, Quantity: 1}}, IdempotencyKey: uuid.NewString()})
	require.NoError(t, err)
	value, _, err = service.Action(ctx, careReturns.ActionInput{ActorID: staff, CaseID: value.ID, ExpectedVersion: value.Version, Action: "START_REVIEW", Note: "Review evidence", IdempotencyKey: uuid.NewString()})
	require.NoError(t, err)
	action := careReturns.ActionInput{ActorID: staff, CaseID: value.ID, ExpectedVersion: value.Version, Action: "DECIDE", ReasonCode: "DAMAGED", Note: "Verified evidence", ReturnRequired: true, IdempotencyKey: uuid.NewString(), Lines: []careReturns.DecisionLineInput{{ReturnCaseLineID: value.Lines[0].ID, ApprovedQuantity: 1, ApprovedAmountMinor: 45000}}}
	_, _, err = service.Action(ctx, action)
	require.ErrorIs(t, err, domain.ErrDependencyUnavailable)
	value, err = repo.Get(ctx, value.ID)
	require.NoError(t, err)
	value, err = repo.AttachReverseShipment(ctx, value.ID, value.Decision.ID, uuid.NewString(), value.UpdatedAt)
	require.NoError(t, err)
	scope, err := careReturns.ApprovedInspectionScope(value)
	require.NoError(t, err)
	canonical, err := scope.Canonical()
	require.NoError(t, err)
	event := inspection.ExaminationEvent{SpecVersion: "1.0", ID: uuid.NewString(), Source: "urn:omama:inventory-service", Type: inspection.ExaminationEventType, Subject: value.ID.String(), Time: time.Now().UTC(), ContentType: "application/json", CorrelationID: uuid.NewString(), Traceparent: "00-11111111111111111111111111111111-2222222222222222-01", Data: inspection.ExaminationData{InspectionID: uuid.NewString(), RequestID: uuid.NewString(), ReceiptID: uuid.NewString(), CaseID: scope.CaseID, DecisionID: scope.DecisionID, DecisionVersion: int32(scope.DecisionVersion), OrderID: scope.OrderID, ShipmentID: scope.ShipmentID, ScopeHash: inspection.Digest(canonical), WarehouseID: uuid.NewString(), Status: "RECORDED_PENDING_DISPOSITION", Disposition: "QUARANTINE", Revision: 1, Lines: []inspection.ExaminationLine{{CaseLineID: scope.Lines[0].CaseLineID, Intact: 1}}}}
	raw, err := json.Marshal(event)
	require.NoError(t, err)
	conn, err := kafka.DialContext(ctx, "tcp", brokers[0])
	require.NoError(t, err)
	require.NoError(t, conn.CreateTopics(kafka.TopicConfig{Topic: inspection.ExaminationTopic, NumPartitions: 1, ReplicationFactor: 1}))
	require.NoError(t, conn.Close())
	writer := &kafka.Writer{Addr: kafka.TCP(brokers...), Topic: inspection.ExaminationTopic, RequiredAcks: kafka.RequireAll, BatchTimeout: time.Millisecond, AllowAutoTopicCreation: false}
	t.Cleanup(func() { _ = writer.Close() })
	message := kafka.Message{Key: []byte(event.Data.CaseID), Value: raw}
	require.NoError(t, writer.WriteMessages(ctx, message, message)) // Publish before new group starts.
	consumerCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); RunReturnExaminations(consumerCtx, brokers, repo) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("consumer did not stop")
		}
	})
	require.Eventually(t, func() bool {
		var n int
		err := pool.QueryRow(ctx, `SELECT count(*) FROM return_examination_observations WHERE event_id=$1`, event.ID).Scan(&n)
		return err == nil && n == 1
	}, 25*time.Second, 100*time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("consumer did not stop")
	}
	var n int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE action='RETURN_EXAMINATION_OBSERVED'`).Scan(&n))
	require.Equal(t, 1, n)
}

type examinationOrderFixture struct{ value careReturns.OrderContext }

func (f examinationOrderFixture) GetReturnContext(context.Context, string) (careReturns.OrderContext, error) {
	return f.value, nil
}
func examinationBrokerPool(t *testing.T) (context.Context, *pgxpool.Pool) {
	t.Helper()
	dsn := os.Getenv("CARE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires disposable CARE_TEST_DATABASE_URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	admin, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(admin.Close)
	schema := "care_examination_broker_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err = admin.Exec(ctx, "CREATE SCHEMA "+schema)
	require.NoError(t, err)
	t.Cleanup(func() {
		cleanup, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		_, err := admin.Exec(cleanup, "DROP SCHEMA "+schema+" CASCADE")
		if err != nil {
			t.Error(err)
		}
	})
	cfg, err := pgxpool.ParseConfig(dsn)
	require.NoError(t, err)
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	_, err = migrations.Apply(ctx, pool)
	require.NoError(t, err)
	return ctx, pool
}

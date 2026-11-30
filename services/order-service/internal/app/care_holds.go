package app

import (
	"context"
	"errors"
	"github.com/omamx/order-service/internal/careprovider"
	"github.com/omamx/order-service/internal/domain"
	"github.com/segmentio/kafka-go"
	"log/slog"
	"os"
	"time"
)

func (s *Service) EnableCareHoldsFromEnv() error {
	if os.Getenv("ORDER_CARE_RETURN_HOLDS_ENABLED") != "true" {
		return nil
	}
	if s.C.AutoComplete {
		return errors.New("Care hold MVP requires ENABLE_AUTO_COMPLETE=false until admission/finalization handshake acceptance")
	}
	if s.Payment == nil || s.Payment.Store == nil || s.C.Kafka == "" {
		return errors.New("Care hold consumption requires core Payment store and Kafka")
	}
	client, err := careprovider.NewHoldClient(os.Getenv("ORDER_CARE_HOLD_ORIGIN"), os.Getenv("ORDER_CARE_HOLD_TOKEN"), os.Getenv("ORDER_CARE_HOLD_ALLOW_INSECURE_HTTP") == "true")
	if err != nil {
		return err
	}
	s.CareHolds = client
	return nil
}

func (s *Service) ProcessCareReturnHold(ctx context.Context, raw []byte) error {
	if s.CareHolds == nil || s.Payment == nil || s.Payment.Store == nil {
		return domain.E("CARE_HOLDS_DISABLED", 503)
	}
	id, proof, err := s.CareHolds.Verify(ctx, raw)
	if err != nil {
		return err
	}
	return s.Payment.Store.ApplyCareReturnHold(ctx, id, proof)
}

// Do not acknowledge failed application (including unknown commit outcomes).
// Stable identity/proof replay makes lost acknowledgements safe. Poison records
// stop this stream until operator reconciliation; they never silently clear holds.
func (s *Service) consumeCareReturnHolds(ctx context.Context) {
	defer s.stop.Done()
	reader := kafka.NewReader(kafka.ReaderConfig{Brokers: splitBrokers(s.C.Kafka), Topic: careprovider.HoldTopic, GroupID: consumerGroup(s.C) + "-care-return-holds-v1", StartOffset: kafka.FirstOffset, MinBytes: 1, MaxBytes: 1 << 20, CommitInterval: 0})
	defer reader.Close()
	for ctx.Err() == nil {
		message, err := reader.FetchMessage(ctx)
		if err != nil {
			continue
		}
		delay := time.Second
		attempts := 0
		for ctx.Err() == nil {
			attempt, cancel := context.WithTimeout(ctx, 6*time.Second)
			err = s.ProcessCareReturnHold(attempt, message.Value)
			cancel()
			if err == nil {
				err = reader.CommitMessages(ctx, message)
				if err == nil {
					break
				}
			}
			attempts++
			slog.Warn("Care return hold awaiting reconciliation or retry")
			select {
			case <-ctx.Done():
				return
			case <-time.After(delay):
			}
			if attempts >= 3 {
				if parkErr := s.Payment.Store.ParkCareReturnHold(ctx, message.Partition, message.Offset, message.Value); parkErr != nil {
					slog.Error("Care hold failure could not be parked; stream remains unacknowledged")
				} else {
					slog.Error("Care hold stream parked for operator reconciliation; no offset acknowledged")
				}
				// Fail closed even if the failure store is unavailable. Restart only
				// after reconciling the source/schema/DB; never skip the offset.
				<-ctx.Done()
				return
			}
			delay *= 2
		}
	}
}

package returninspection

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"strconv"
	"strings"
	"time"
)

const ExaminationTopic = "inventory.return-examinations.v1"

// DeliveryEnabled deliberately has no log-only publisher fallback.
func DeliveryEnabled(flag, brokers string) (bool, error) {
	if flag != "" && flag != "true" && flag != "false" {
		return false, fmt.Errorf("INVENTORY_RETURN_EVENT_DELIVERY_ENABLED must be true or false")
	}
	if flag != "true" {
		return false, nil
	}
	for _, broker := range strings.Split(brokers, ",") {
		host, port, err := net.SplitHostPort(broker)
		number, nerr := strconv.Atoi(port)
		if err != nil || nerr != nil || host == "" || strings.TrimSpace(broker) != broker || number < 1 || number > 65535 {
			return false, fmt.Errorf("return event delivery requires explicit KAFKA_BROKERS host:port entries")
		}
	}
	return true, nil
}

type ExaminationPublisher interface {
	Publish(context.Context, string, string, []byte) error
}

type ExaminationDelivery struct {
	Store     Store
	Publisher ExaminationPublisher
}

// ProcessOne holds only a transport-row lock across a bounded acknowledged send.
// Rollback/crash after broker acknowledgement can redeliver the SAME immutable ID.
// No exactly-once claim: Care must dedupe its inbox before projecting any result.
func (w ExaminationDelivery) ProcessOne(parent context.Context) (bool, error) {
	if w.Store.DB == nil || w.Publisher == nil {
		return false, errors.New("return event delivery is not configured")
	}
	ctx, cancel := context.WithTimeout(parent, 8*time.Second)
	defer cancel()
	tx, err := w.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	// Compatibility with a previous binary recording after 000013: lazily enroll
	// missing rows without ever rewriting source evidence. Bounded per tick.
	_, err = tx.ExecContext(ctx, `INSERT INTO inventory_return_event_deliveries(event_id)
SELECT o.event_id FROM inventory_return_inspection_outbox o WHERE NOT EXISTS
(SELECT 1 FROM inventory_return_event_deliveries d WHERE d.event_id=o.event_id)
ORDER BY o.created_at,o.event_id LIMIT 100 ON CONFLICT DO NOTHING`)
	if err != nil {
		return false, err
	}
	var id, topic string
	var attempts int
	err = tx.QueryRowContext(ctx, `SELECT event_id::text,topic,attempts FROM inventory_return_event_deliveries
WHERE status='PENDING' AND next_attempt_at<=clock_timestamp() ORDER BY next_attempt_at,event_id
LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&id, &topic, &attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return false, tx.Commit()
	}
	if err != nil {
		return false, err
	}
	var request, warehouse string
	var raw []byte
	err = tx.QueryRowContext(ctx, `SELECT e.request_id::text,e.warehouse_id::text,o.payload FROM inventory_return_inspection_outbox o
JOIN inventory_return_examinations e ON e.inspection_id=o.inspection_id WHERE o.event_id=$1`, id).Scan(&request, &warehouse, &raw)
	if err != nil {
		return false, err
	}
	code := ""
	var event ExaminationEvent
	g, evidenceErr := examinationCustody(ctx, tx, request, warehouse)
	if evidenceErr != nil {
		if errors.Is(evidenceErr, ErrInvalid) || errors.Is(evidenceErr, ErrConflict) || errors.Is(evidenceErr, ErrGoodsForbidden) {
			code = "INVALID_EVIDENCE"
		} else {
			return false, evidenceErr
		}
	} else {
		_, _, _, evidenceErr = retainedExamination(ctx, tx, request, warehouse, g)
		if evidenceErr != nil { // Only explicitly classified corruption is terminal.
			if !errors.Is(evidenceErr, errInvalidExaminationEvidence) {
				return false, evidenceErr
			}
			code = "INVALID_EVIDENCE"
		}
	}
	if topic != ExaminationTopic || len(raw) > 32768 || json.Unmarshal(raw, &event) != nil || event.ID != id || event.Type != ExaminationEventType {
		code = "INVALID_EVIDENCE"
	}
	attempts++
	if code == "" {
		sendCtx, stop := context.WithTimeout(ctx, 5*time.Second)
		code = publishExamination(sendCtx, w.Publisher, topic, event.Data.CaseID, raw)
		stop()
	}
	status := "PENDING"
	if code == "" {
		status = "PUBLISHED"
	} else if code == "INVALID_EVIDENCE" || attempts >= 8 {
		status = "FAILED"
	}
	// Fixed safe codes only; never persist/log broker errors, payloads or reasons.
	backoff := time.Second * time.Duration(1<<min(attempts-1, 6))
	_, err = tx.ExecContext(ctx, `UPDATE inventory_return_event_deliveries SET status=$2::varchar,attempts=$3,last_attempt_at=clock_timestamp(),
next_attempt_at=clock_timestamp()+($4::integer * interval '1 second'),error_code=NULLIF($5,''),
published_at=CASE WHEN $2::varchar='PUBLISHED' THEN clock_timestamp() ELSE NULL END WHERE event_id=$1`, id, status, attempts, int(backoff/time.Second), code)
	if err != nil {
		return false, err
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	if code != "" {
		log.Printf("[ReturnExaminationDelivery] event=%s status=%s attempts=%d code=%s", id, status, attempts, code)
	}
	return true, nil
}

func publishExamination(ctx context.Context, p ExaminationPublisher, topic, key string, raw []byte) (code string) {
	defer func() {
		if recover() != nil {
			code = "PUBLISH_PANIC"
		}
	}()
	if p.Publish(ctx, topic, key, raw) != nil {
		return "BROKER_UNAVAILABLE"
	}
	return ""
}

// Run stops synchronously with cancellation; caller waits before closing DB/producer.
func (w ExaminationDelivery) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for range 10 {
				worked, err := w.ProcessOne(ctx)
				if err != nil {
					if ctx.Err() == nil {
						log.Print("[ReturnExaminationDelivery] delivery transaction unavailable; retained event remains recoverable")
					}
					break
				}
				if !worked || ctx.Err() != nil {
					break
				}
			}
		}
	}
}

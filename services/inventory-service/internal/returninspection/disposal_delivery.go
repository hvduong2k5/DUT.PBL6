package returninspection

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"time"
)

const DisposalTopic = "inventory.return-dispositions.v1"

// DisposalDelivery sends retained disposal results. Same guarantees as the
// examination worker: at-least-once with the SAME immutable event ID, so Care must
// dedupe before projecting. No log-only fallback and no payload in logs.
type DisposalDelivery struct {
	Store     Store
	Publisher ExaminationPublisher
}

func (w DisposalDelivery) ProcessOne(parent context.Context) (bool, error) {
	if w.Store.DB == nil || w.Publisher == nil {
		return false, errors.New("return disposal delivery is not configured")
	}
	ctx, cancel := context.WithTimeout(parent, 8*time.Second)
	defer cancel()
	tx, err := w.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var id, topic string
	var attempts int
	err = tx.QueryRowContext(ctx, `SELECT event_id::text,topic,attempts FROM inventory_return_disposal_deliveries
WHERE status='PENDING' AND next_attempt_at<=clock_timestamp() ORDER BY next_attempt_at,event_id
LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&id, &topic, &attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return false, tx.Commit()
	}
	if err != nil {
		return false, err
	}
	var raw []byte
	if err = tx.QueryRowContext(ctx, `SELECT payload FROM inventory_return_disposal_results WHERE event_id=$1`, id).Scan(&raw); err != nil {
		return false, err
	}
	code := ""
	var event DisposalEvent
	if topic != DisposalTopic || len(raw) > 32768 || json.Unmarshal(raw, &event) != nil || event.ID != id || event.Type != DisposalEventType {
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
	backoff := time.Second * time.Duration(1<<min(attempts-1, 6))
	_, err = tx.ExecContext(ctx, `UPDATE inventory_return_disposal_deliveries SET status=$2::varchar,attempts=$3,last_attempt_at=clock_timestamp(),
next_attempt_at=clock_timestamp()+($4::integer * interval '1 second'),error_code=NULLIF($5,''),
published_at=CASE WHEN $2::varchar='PUBLISHED' THEN clock_timestamp() ELSE NULL END WHERE event_id=$1`, id, status, attempts, int(backoff/time.Second), code)
	if err != nil {
		return false, err
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	if code != "" {
		log.Printf("[ReturnDisposalDelivery] event=%s status=%s attempts=%d code=%s", id, status, attempts, code)
	}
	return true, nil
}

func (w DisposalDelivery) Run(ctx context.Context) {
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
						log.Print("[ReturnDisposalDelivery] delivery transaction unavailable; retained event remains recoverable")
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

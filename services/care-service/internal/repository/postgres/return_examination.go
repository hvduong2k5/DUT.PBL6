package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/inspection"
	careReturns "github.com/omamx/care-service/internal/returns"
)

// ReceiveExamination commits either a safe canonical inbox row or a hash-only
// poison/collision journal BEFORE the Kafka adapter may commit this offset.
func (r *ReturnRepository) ReceiveExamination(parent context.Context, topic string, partition int, offset int64, key, raw []byte) error {
	if topic != inspection.ExaminationTopic || partition < 0 || offset < 0 {
		return inspection.ErrInvalid
	}
	ctx, cancel := context.WithTimeout(parent, 8*time.Second)
	defer cancel()
	event, canonical, err := inspection.DecodeExamination(raw)
	code := ""
	if err != nil {
		code = "INVALID_EVENT"
	} else if string(key) != event.Data.CaseID {
		code = "KEY_MISMATCH"
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	reject := func(code string) error {
		_, err := tx.Exec(ctx, `INSERT INTO return_examination_rejections(topic,partition_id,offset_id,content_hash,failure_code) VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`, topic, partition, offset, inspection.Digest(raw), code)
		if err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	if code != "" {
		return reject(code)
	}
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,2052))`, event.ID); err != nil {
		return err
	}
	hash := inspection.Digest(canonical)
	var prior string
	err = tx.QueryRow(ctx, `SELECT payload_hash FROM return_examination_inbox WHERE event_id=$1`, event.ID).Scan(&prior)
	if err == nil {
		if prior != hash {
			return reject("EVENT_ID_COLLISION")
		}
		return tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO return_examination_inbox(event_id,payload_hash,payload) VALUES($1,$2,$3::jsonb)`, event.ID, hash, string(canonical))
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ProjectOneExamination writes a separate immutable Inventory observation and
// system audit. No return-case/goods-tracking/stock/refund state is advanced.
func (r *ReturnRepository) ProjectOneExamination(parent context.Context) (bool, error) {
	ctx, cancel := context.WithTimeout(parent, 8*time.Second)
	defer cancel()
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	var id, hash string
	var raw []byte
	var attempts int
	err = tx.QueryRow(ctx, `SELECT event_id::text,payload_hash,payload,attempts FROM return_examination_inbox WHERE status='PENDING' AND next_attempt_at<=clock_timestamp() ORDER BY next_attempt_at,event_id LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&id, &hash, &raw, &attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, tx.Commit(ctx)
	}
	if err != nil {
		return false, err
	}
	event, canonical, decodeErr := inspection.DecodeExamination(raw)
	code := ""
	retry := false
	if decodeErr != nil || event.ID != id || inspection.Digest(canonical) != hash {
		code = "INVALID_RETAINED_EVENT"
	} else {
		var caseID uuid.UUID
		err = tx.QueryRow(ctx, `SELECT id FROM return_cases WHERE id=$1 FOR UPDATE`, event.Data.CaseID).Scan(&caseID)
		if errors.Is(err, pgx.ErrNoRows) {
			code = "SCOPE_UNAVAILABLE"
			retry = true
		} else if err != nil {
			return false, err
		} else {
			value, e := getReturnCase(ctx, tx, caseID, nil)
			if e != nil {
				return false, e
			}
			// Bind shipment authority to this exact decision, not the latest
			// tracking row belonging to a previous decision.
			value.ReverseShipmentID = ""
			if value.Decision != nil {
				e = tx.QueryRow(ctx, `SELECT COALESCE(reverse_shipment_id,'') FROM returned_goods_tracking WHERE return_case_id=$1 AND return_decision_id=$2 FOR UPDATE`, caseID, value.Decision.ID).Scan(&value.ReverseShipmentID)
				if e != nil && !errors.Is(e, pgx.ErrNoRows) {
					return false, e
				}
			}
			scope, e := careReturns.ApprovedInspectionScope(value)
			if e != nil {
				if !errors.Is(e, domain.ErrConflict) && !errors.Is(e, domain.ErrDependencyUnavailable) {
					return false, e
				}
				code = "SCOPE_UNAVAILABLE"
				retry = value.Decision == nil || value.ReverseShipmentID == ""
			} else if !event.Within(scope) || event.Time.Before(value.Decision.DecidedAt) {
				code = "SCOPE_MISMATCH"
			} else {
				tag, e := tx.Exec(ctx, `INSERT INTO return_examination_observations(inspection_id,case_id,decision_id,request_id,receipt_id,event_id,payload,recorded_at)
VALUES($1,$2,$3,$4,$5,$6,$7::jsonb,$8) ON CONFLICT DO NOTHING`, event.Data.InspectionID, caseID, event.Data.DecisionID, event.Data.RequestID, event.Data.ReceiptID, event.ID, string(canonical), event.Time)
				if e != nil {
					return false, e
				}
				if tag.RowsAffected() != 1 {
					code = "OBSERVATION_ID_CONFLICT"
				} else {
					if value.Resolution != careReturns.ExchangeSameSKU && event.FullyExamined(scope) {
						if e = releaseRefundObligation(ctx, tx, caseID, value.Decision.ID, event.ID); e != nil {
							return false, e
						}
					}
					if e = writeReturnAudit(ctx, tx, uuid.Nil, "RETURN_EXAMINATION_OBSERVED", caseID, "Inventory factual observation; pending disposition", nil, map[string]any{"event_id": event.ID, "inspection_id": event.Data.InspectionID, "decision_id": event.Data.DecisionID, "status": "RECORDED_PENDING_DISPOSITION", "disposition": "QUARANTINE"}, event.CorrelationID); e != nil {
						return false, e
					}
				}
			}
		}
	}
	attempts++
	status := "APPLIED"
	if code != "" {
		status = "REJECTED"
		if retry && attempts < 8 {
			status = "PENDING"
		}
	}
	_, err = tx.Exec(ctx, `UPDATE return_examination_inbox SET status=$2::varchar,attempts=$3,failure_code=NULLIF($4,''),
next_attempt_at=clock_timestamp()+($5::integer*interval '1 second'),processed_at=CASE WHEN $2::varchar='PENDING' THEN NULL ELSE clock_timestamp() END WHERE event_id=$1`, id, status, attempts, code, 1<<min(attempts-1, 6))
	if err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

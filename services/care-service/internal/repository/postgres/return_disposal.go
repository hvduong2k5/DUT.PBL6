package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/omamx/care-service/internal/inspection"
)

// ReceiveDisposal stores a safe canonical inbox row or a hash-only rejection before
// the Kafka adapter may commit the offset. Same-ID different-content is rejected.
func (r *ReturnRepository) ReceiveDisposal(parent context.Context, topic string, partition int, offset int64, key, raw []byte) error {
	if topic != inspection.DisposalTopic || partition < 0 || offset < 0 {
		return inspection.ErrInvalid
	}
	ctx, cancel := context.WithTimeout(parent, 8*time.Second)
	defer cancel()
	event, canonical, err := inspection.DecodeDisposal(raw)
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
		if _, err := tx.Exec(ctx, `INSERT INTO return_disposal_rejections(topic,partition_id,offset_id,content_hash,failure_code) VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`, topic, partition, offset, inspection.Digest(raw), code); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	if code != "" {
		return reject(code)
	}
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,2053))`, event.ID); err != nil {
		return err
	}
	hash := inspection.Digest(canonical)
	var prior string
	err = tx.QueryRow(ctx, `SELECT payload_hash FROM return_disposal_inbox WHERE event_id=$1`, event.ID).Scan(&prior)
	if err == nil {
		if prior != hash {
			return reject("EVENT_ID_COLLISION")
		}
		return tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO return_disposal_inbox(event_id,payload_hash,payload) VALUES($1,$2,$3::jsonb)`, event.ID, hash, string(canonical)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ProjectOneDisposal binds a completion to Care's own examination observation and
// records it immutably. It never advances the case, stock or refund state: destroying
// goods is not a refund prerequisite and Inventory's attestation is not proof of money.
func (r *ReturnRepository) ProjectOneDisposal(parent context.Context) (bool, error) {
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
	err = tx.QueryRow(ctx, `SELECT event_id::text,payload_hash,payload,attempts FROM return_disposal_inbox WHERE status='PENDING' AND next_attempt_at<=clock_timestamp() ORDER BY next_attempt_at,event_id LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&id, &hash, &raw, &attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, tx.Commit(ctx)
	}
	if err != nil {
		return false, err
	}
	event, canonical, decodeErr := inspection.DecodeDisposal(raw)
	code, retry := "", false
	if decodeErr != nil || event.ID != id || inspection.Digest(canonical) != hash {
		code = "INVALID_RETAINED_EVENT"
	} else {
		code, retry, err = projectDisposal(ctx, tx, event, canonical)
		if err != nil {
			return false, err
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
	_, err = tx.Exec(ctx, `UPDATE return_disposal_inbox SET status=$2::varchar,attempts=$3,failure_code=NULLIF($4,''),
next_attempt_at=clock_timestamp()+($5::integer*interval '1 second'),processed_at=CASE WHEN $2::varchar='PENDING' THEN NULL ELSE clock_timestamp() END WHERE event_id=$1`, id, status, attempts, code, 1<<min(attempts-1, 6))
	if err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

func projectDisposal(ctx context.Context, tx pgx.Tx, event inspection.DisposalEvent, canonical []byte) (code string, retry bool, err error) {
	d := event.Data
	var caseID uuid.UUID
	if err = tx.QueryRow(ctx, `SELECT id FROM return_cases WHERE id=$1 FOR UPDATE`, d.CaseID).Scan(&caseID); errors.Is(err, pgx.ErrNoRows) {
		return "SCOPE_UNAVAILABLE", true, nil
	} else if err != nil {
		return "", false, err
	}
	var observed []byte
	var requestID, receiptID, decisionID uuid.UUID
	err = tx.QueryRow(ctx, `SELECT request_id,receipt_id,decision_id,payload FROM return_examination_observations WHERE inspection_id=$1 AND case_id=$2 FOR SHARE`, d.InspectionID, caseID).Scan(&requestID, &receiptID, &decisionID, &observed)
	if errors.Is(err, pgx.ErrNoRows) {
		// The examination event may simply not have been projected yet.
		return "EXAMINATION_UNAVAILABLE", true, nil
	}
	if err != nil {
		return "", false, err
	}
	var exam inspection.ExaminationEvent
	if json.Unmarshal(observed, &exam) != nil {
		return "INVALID_RETAINED_OBSERVATION", false, nil
	}
	if requestID.String() != d.RequestID || receiptID.String() != d.ReceiptID || decisionID.String() != d.DecisionID || exam.Data.ScopeHash != d.ScopeHash || exam.Data.WarehouseID != d.WarehouseID || exam.Data.OrderID != d.OrderID || exam.Data.DecisionVersion != d.DecisionVersion || d.OccurredAt.Before(exam.Time) {
		return "SCOPE_MISMATCH", false, nil
	}
	examined := map[string]int64{}
	for _, l := range exam.Data.Lines {
		examined[l.CaseLineID] = l.Total()
	}
	disposed := map[string]int64{}
	rows, err := tx.Query(ctx, `SELECT payload FROM return_disposal_observations WHERE inspection_id=$1`, d.InspectionID)
	if err != nil {
		return "", false, err
	}
	for rows.Next() {
		var prior []byte
		var e inspection.DisposalEvent
		if err = rows.Scan(&prior); err != nil {
			rows.Close()
			return "", false, err
		}
		if json.Unmarshal(prior, &e) == nil {
			for _, l := range e.Data.Lines {
				disposed[l.CaseLineID] += int64(l.Quantity)
			}
		}
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return "", false, err
	}
	for _, l := range d.Lines {
		total, ok := examined[l.CaseLineID]
		if !ok || disposed[l.CaseLineID]+int64(l.Quantity) > total {
			return "QUANTITY_MISMATCH", false, nil
		}
	}
	tag, err := tx.Exec(ctx, `INSERT INTO return_disposal_observations(proposal_id,inspection_id,case_id,decision_id,event_id,revision,payload,occurred_at)
VALUES($1,$2,$3,$4,$5,$6,$7::jsonb,$8) ON CONFLICT DO NOTHING`, d.ProposalID, d.InspectionID, caseID, d.DecisionID, event.ID, d.Revision, string(canonical), d.OccurredAt)
	if err != nil {
		return "", false, err
	}
	if tag.RowsAffected() != 1 {
		return "OBSERVATION_ID_CONFLICT", false, nil
	}
	err = writeReturnAudit(ctx, tx, uuid.Nil, "RETURN_DISPOSAL_OBSERVED", caseID, "Inventory attested physical disposal of returned goods", nil, map[string]any{"event_id": event.ID, "proposal_id": d.ProposalID, "inspection_id": d.InspectionID, "decision_id": d.DecisionID}, event.CorrelationID)
	return "", false, err
}

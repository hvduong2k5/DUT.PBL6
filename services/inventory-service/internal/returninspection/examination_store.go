package returninspection

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"dut-pbl6/inventory-service/internal/application/audit"
	"dut-pbl6/inventory-service/internal/domain/entity"
	"github.com/google/uuid"
)

// Repository ports require authenticated adapters; UUIDs alone are not authority.
var errInvalidExaminationEvidence = errors.New("invalid retained examination evidence")

func examinationAudit(ctx context.Context, tx *sql.Tx, request, warehouse, actor, action, trace string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO inventory_return_inspection_access(audit_id,request_id,warehouse_id,actor_id,action,trace_id) VALUES($1,$2,$3,$4,$5,$6)`, uuid.NewString(), request, warehouse, actor, action, trace)
	return err
}
func retainedExamination(ctx context.Context, tx *sql.Tx, request, warehouse string, g GoodsReceipt) (*Examination, string, string, error) {
	var id, receipt, location, actor, keyHash, commandHash string
	var raw []byte
	var at time.Time
	err := tx.QueryRowContext(ctx, `SELECT inspection_id::text,receipt_id::text,warehouse_id::text,actor_id::text,key_hash,command_hash,payload,recorded_at FROM inventory_return_examinations WHERE request_id=$1`, request).Scan(&id, &receipt, &location, &actor, &keyHash, &commandHash, &raw, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", "", nil
	}
	if err != nil {
		return nil, "", "", err
	}
	if location != warehouse {
		return nil, "", "", ErrGoodsForbidden
	}
	c, err := decodeExamination(raw)
	if err != nil || !UUID(id) || !UUID(actor) || receipt != g.ID || !examinationWithin(c, g) || examinationHash(request, location, actor, c) != commandHash || at.Before(g.ReceivedAt) {
		return nil, "", "", errInvalidExaminationEvidence
	}
	r := examinationReceipt(id, request, location, actor, c, g, at)
	var eventID string
	var eventRaw []byte
	if err = tx.QueryRowContext(ctx, `SELECT event_id::text,payload FROM inventory_return_inspection_outbox WHERE inspection_id=$1`, id).Scan(&eventID, &eventRaw); err != nil {
		return nil, "", "", err
	}
	var event ExaminationEvent
	d := json.NewDecoder(bytes.NewReader(eventRaw))
	d.DisallowUnknownFields()
	if !UUID(eventID) || !closedExaminationEvent(eventRaw) || d.Decode(&event) != nil || !UUID(event.CorrelationID) || !validExaminationTrace(event.Traceparent) {
		return nil, "", "", errInvalidExaminationEvidence
	}
	expected := examinationEvent(eventID, event.CorrelationID, event.Traceparent, r)
	want, _ := json.Marshal(expected)
	got, _ := json.Marshal(event)
	if !bytes.Equal(want, got) {
		return nil, "", "", errInvalidExaminationEvidence
	}
	return &r, keyHash, commandHash, nil
}

func closedExaminationEvent(raw []byte) bool {
	var envelope map[string]json.RawMessage
	if UniqueJSON(raw) != nil || json.Unmarshal(raw, &envelope) != nil || !exactFields(envelope, "specversion", "id", "source", "type", "subject", "time", "datacontenttype", "correlationid", "traceparent", "data") {
		return false
	}
	var data map[string]json.RawMessage
	if json.Unmarshal(envelope["data"], &data) != nil || !exactFields(data, "inspection_id", "request_id", "goods_receipt_id", "case_id", "decision_id", "decision_version", "order_id", "reverse_shipment_id", "scope_hash", "warehouse_id", "status", "disposition", "revision", "lines") {
		return false
	}
	var lines []map[string]json.RawMessage
	if json.Unmarshal(data["lines"], &lines) != nil {
		return false
	}
	for _, l := range lines {
		if !exactFields(l, "case_line_id", "intact_quantity", "damaged_quantity", "undetermined_quantity") {
			return false
		}
	}
	return true
}
func examinationCustody(ctx context.Context, tx *sql.Tx, request, warehouse string) (GoodsReceipt, error) {
	r, registration, err := registeredGoods(ctx, tx, request)
	if err != nil {
		return GoodsReceipt{}, err
	}
	g, _, _, err := retainedGoods(ctx, tx, request, warehouse, r, registration)
	if err != nil {
		return GoodsReceipt{}, err
	}
	if g == nil {
		return GoodsReceipt{}, ErrConflict
	}
	return *g, nil
}

// ReadExamination does not change the custody receipt or any Care/stock state.
func (s Store) ReadExamination(ctx context.Context, request, warehouse, actor, trace string) (*Examination, error) {
	if !UUID(request) || !UUID(warehouse) || !UUID(actor) || !UUID(trace) {
		return nil, ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	g, err := examinationCustody(ctx, tx, request, warehouse)
	if err != nil {
		return nil, err
	}
	r, _, _, err := retainedExamination(ctx, tx, request, warehouse, g)
	if err != nil {
		return nil, err
	}
	if err = examinationAudit(ctx, tx, request, warehouse, actor, "RETURN_EXAMINATION_READ", trace); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return r, nil
}

// RecordExamination atomically retains factual observations, metadata audit and
// one event. The separately gated native adapter enforces inspection grants;
// a separate default-off delivery worker publishes only retained event facts.
// No stock/disposition executor is wired.
func (s Store) RecordExamination(ctx context.Context, request, warehouse, actor, key, trace string, c ExaminationCommand) (Examination, bool, error) {
	raw, err := c.canonical()
	if err != nil || !UUID(request) || !UUID(warehouse) || !UUID(actor) || !UUID(trace) || !Key(key) {
		return Examination{}, false, ErrInvalid
	}
	var normalized ExaminationCommand
	if json.Unmarshal(raw, &normalized) != nil {
		return Examination{}, false, ErrInvalid
	}
	c = normalized
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Examination{}, false, err
	}
	defer tx.Rollback()
	// Same per-request lock as custody. Never race a different receiving observation.
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,2043))`, request); err != nil {
		return Examination{}, false, err
	}
	g, err := examinationCustody(ctx, tx, request, warehouse)
	if err != nil {
		return Examination{}, false, err
	}
	if !examinationWithin(c, g) {
		return Examination{}, false, ErrConflict
	}
	keyHash, commandHash := Digest([]byte(key)), examinationHash(request, warehouse, actor, c)
	r, oldKey, oldCommand, err := retainedExamination(ctx, tx, request, warehouse, g)
	if err != nil {
		return Examination{}, false, err
	}
	created := r == nil
	action := "RETURN_EXAMINATION_REPLAY"
	if !created {
		if r.ActorID != actor || oldKey != keyHash || oldCommand != commandHash {
			return Examination{}, false, ErrConflict
		}
	} else {
		id := uuid.NewString()
		var at time.Time
		err = tx.QueryRowContext(ctx, `INSERT INTO inventory_return_examinations(inspection_id,request_id,receipt_id,warehouse_id,actor_id,key_hash,command_hash,payload) VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT DO NOTHING RETURNING recorded_at`, id, request, g.ID, warehouse, actor, keyHash, commandHash, string(raw)).Scan(&at)
		if errors.Is(err, sql.ErrNoRows) {
			return Examination{}, false, ErrConflict
		}
		if err != nil {
			return Examination{}, false, err
		}
		out := examinationReceipt(id, request, warehouse, actor, c, g, at)
		r = &out
		eventID := uuid.NewString()
		eventRaw, err := json.Marshal(examinationEvent(eventID, trace, examinationTraceparent(ctx), out))
		if err != nil {
			return Examination{}, false, err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO inventory_return_inspection_outbox(event_id,inspection_id,payload) VALUES($1,$2,$3)`, eventID, id, string(eventRaw)); err != nil {
			return Examination{}, false, err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO inventory_return_event_deliveries(event_id) VALUES($1)`, eventID); err != nil {
			return Examination{}, false, err
		}
		action = "RETURN_EXAMINATION_RECORD"
	}
	if err = examinationAudit(ctx, tx, request, warehouse, actor, action, trace); err != nil {
		return Examination{}, false, err
	}
	if created {
		var intact, damaged, undetermined int32
		for _, line := range r.Lines {
			intact += line.Intact
			damaged += line.Damaged
			undetermined += line.Undetermined
		}
		// Export the sensitive examination to the Audit Plane in the same transaction.
		if err = audit.Record(ctx, tx, entity.AuditEntry{
			EntityType: "RETURN_EXAMINATION",
			EntityID:   r.ID,
			ActorID:    actor,
			ActorRole:  "STAFF",
			Action:     action,
			Outcome:    "SUCCESS",
			RequestID:  request,
			Details: map[string]any{
				"request_id":           request,
				"inspection_id":        r.ID,
				"receipt_id":           r.ReceiptID,
				"warehouse_id":         warehouse,
				"case_id":              r.CaseID,
				"order_id":             r.OrderID,
				"status":               r.Status,
				"disposition":          r.Disposition,
				"revision":             r.Revision,
				"line_count":           len(r.Lines),
				"intact_quantity":      intact,
				"damaged_quantity":     damaged,
				"undetermined_quantity": undetermined,
			},
		}); err != nil {
			return Examination{}, false, err
		}
	}
	if err = tx.Commit(); err != nil {
		return Examination{}, false, err
	}
	return *r, created, nil
}

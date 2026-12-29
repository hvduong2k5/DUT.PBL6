package inspection

import (
	"bytes"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"time"
)

const ExaminationTopic = "inventory.return-examinations.v1"
const ExaminationConsumer = "care.return-examinations.v1"
const ExaminationEventType = "vn.omama.inventory.return.examination.recorded.v1"

type ExaminationLine struct {
	CaseLineID   string `json:"case_line_id"`
	Intact       int32  `json:"intact_quantity"`
	Damaged      int32  `json:"damaged_quantity"`
	Undetermined int32  `json:"undetermined_quantity"`
}

func (l ExaminationLine) Total() int64 {
	return int64(l.Intact) + int64(l.Damaged) + int64(l.Undetermined)
}

type ExaminationData struct {
	InspectionID    string            `json:"inspection_id"`
	RequestID       string            `json:"request_id"`
	ReceiptID       string            `json:"goods_receipt_id"`
	CaseID          string            `json:"case_id"`
	DecisionID      string            `json:"decision_id"`
	DecisionVersion int32             `json:"decision_version"`
	OrderID         string            `json:"order_id"`
	ShipmentID      string            `json:"reverse_shipment_id"`
	ScopeHash       string            `json:"scope_hash"`
	WarehouseID     string            `json:"warehouse_id"`
	Status          string            `json:"status"`
	Disposition     string            `json:"disposition"`
	Revision        int32             `json:"revision"`
	Lines           []ExaminationLine `json:"lines"`
}
type ExaminationEvent struct {
	SpecVersion   string          `json:"specversion"`
	ID            string          `json:"id"`
	Source        string          `json:"source"`
	Type          string          `json:"type"`
	Subject       string          `json:"subject"`
	Time          time.Time       `json:"time"`
	ContentType   string          `json:"datacontenttype"`
	CorrelationID string          `json:"correlationid"`
	Traceparent   string          `json:"traceparent"`
	Data          ExaminationData `json:"data"`
}

func closedFields(raw json.RawMessage, keys ...string) (map[string]json.RawMessage, bool) {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil || len(obj) != len(keys) {
		return nil, false
	}
	for _, key := range keys {
		if value, ok := obj[key]; !ok || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return nil, false
		}
	}
	return obj, true
}

var examinationTrace = regexp.MustCompile(`^00-[0-9a-f]{32}-[0-9a-f]{16}-[0-9a-f]{2}$`)
var examinationHash = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Decode before persistence: poison records retain only hashes/coordinates, never
// unknown fields, actor IDs, reasons, contact details or arbitrary provider text.
func DecodeExamination(raw []byte) (ExaminationEvent, []byte, error) {
	var e ExaminationEvent
	if len(raw) > 32768 || UniqueJSON(raw) != nil {
		return e, nil, ErrInvalid
	}
	envelope, ok := closedFields(raw, "specversion", "id", "source", "type", "subject", "time", "datacontenttype", "correlationid", "traceparent", "data")
	if !ok {
		return e, nil, ErrInvalid
	}
	data, ok := closedFields(envelope["data"], "inspection_id", "request_id", "goods_receipt_id", "case_id", "decision_id", "decision_version", "order_id", "reverse_shipment_id", "scope_hash", "warehouse_id", "status", "disposition", "revision", "lines")
	if !ok {
		return e, nil, ErrInvalid
	}
	var lines []json.RawMessage
	if json.Unmarshal(data["lines"], &lines) != nil || len(lines) < 1 || len(lines) > 50 {
		return e, nil, ErrInvalid
	}
	for _, line := range lines {
		if _, ok := closedFields(line, "case_line_id", "intact_quantity", "damaged_quantity", "undetermined_quantity"); !ok {
			return e, nil, ErrInvalid
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&e) != nil {
		return e, nil, ErrInvalid
	}
	d := e.Data
	if e.SpecVersion != "1.0" || !UUID(e.ID) || e.Source != "urn:omama:inventory-service" || e.Type != ExaminationEventType || e.Subject != d.CaseID || e.ContentType != "application/json" || !UUID(e.CorrelationID) || e.Time.IsZero() || e.Time.After(time.Now().Add(time.Minute)) || !examinationTrace.MatchString(e.Traceparent) || e.Traceparent[3:35] == strings.Repeat("0", 32) || e.Traceparent[36:52] == strings.Repeat("0", 16) {
		return e, nil, ErrInvalid
	}
	for _, id := range []string{d.InspectionID, d.RequestID, d.ReceiptID, d.CaseID, d.DecisionID, d.OrderID, d.ShipmentID, d.WarehouseID} {
		if !UUID(id) {
			return e, nil, ErrInvalid
		}
	}
	if d.DecisionVersion < 1 || d.Revision != 1 || !examinationHash.MatchString(d.ScopeHash) || d.Status != "RECORDED_PENDING_DISPOSITION" || d.Disposition != "QUARANTINE" {
		return e, nil, ErrInvalid
	}
	seen := map[string]bool{}
	positive := false
	for _, l := range d.Lines {
		if !UUID(l.CaseLineID) || seen[l.CaseLineID] || l.Intact < 0 || l.Damaged < 0 || l.Undetermined < 0 || l.Total() > 2147483647 {
			return e, nil, ErrInvalid
		}
		seen[l.CaseLineID] = true
		positive = positive || l.Total() > 0
	}
	if !positive {
		return e, nil, ErrInvalid
	}
	sort.Slice(e.Data.Lines, func(i, j int) bool { return e.Data.Lines[i].CaseLineID < e.Data.Lines[j].CaseLineID })
	e.Time = e.Time.UTC()
	canonical, err := json.Marshal(e)
	return e, canonical, err
}

func (e ExaminationEvent) Within(scope Request) bool {
	raw, err := scope.Canonical()
	d := e.Data
	if err != nil || d.CaseID != scope.CaseID || d.DecisionID != scope.DecisionID || int(d.DecisionVersion) != scope.DecisionVersion || d.OrderID != scope.OrderID || d.ShipmentID != scope.ShipmentID || d.ScopeHash != Digest(raw) || len(d.Lines) != len(scope.Lines) {
		return false
	}
	approved := map[string]int32{}
	for _, l := range scope.Lines {
		approved[l.CaseLineID] = l.Quantity
	}
	for _, l := range d.Lines {
		q, ok := approved[l.CaseLineID]
		if !ok || l.Total() > int64(q) {
			return false
		}
	}
	return true
}

// FullyExamined is stricter than a valid warehouse observation. A short receipt
// or an unclassified unit must not release a full refund or a replacement.
func (e ExaminationEvent) FullyExamined(scope Request) bool {
	if !e.Within(scope) {
		return false
	}
	expected := make(map[string]int32, len(scope.Lines))
	for _, l := range scope.Lines {
		expected[l.CaseLineID] = l.Quantity
	}
	for _, l := range e.Data.Lines {
		q, ok := expected[l.CaseLineID]
		if !ok || l.Undetermined != 0 || l.Total() != int64(q) {
			return false
		}
		delete(expected, l.CaseLineID)
	}
	return len(expected) == 0
}

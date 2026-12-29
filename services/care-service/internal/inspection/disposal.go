package inspection

import (
	"bytes"
	"encoding/json"
	"sort"
	"strings"
	"time"
)

const DisposalTopic = "inventory.return-dispositions.v1"
const DisposalConsumer = "care.return-dispositions.v1"
const DisposalEventType = "vn.omama.inventory.return.disposal.completed.v1"

type DisposalLine struct {
	CaseLineID string `json:"case_line_id"`
	Quantity   int32  `json:"quantity"`
}
type DisposalData struct {
	InspectionID    string         `json:"inspection_id"`
	ProposalID      string         `json:"proposal_id"`
	RequestID       string         `json:"request_id"`
	ReceiptID       string         `json:"goods_receipt_id"`
	CaseID          string         `json:"case_id"`
	DecisionID      string         `json:"decision_id"`
	DecisionVersion int32          `json:"decision_version"`
	OrderID         string         `json:"order_id"`
	ScopeHash       string         `json:"scope_hash"`
	WarehouseID     string         `json:"warehouse_id"`
	Revision        int32          `json:"revision"`
	Lines           []DisposalLine `json:"lines"`
	OccurredAt      time.Time      `json:"occurred_at"`
}
type DisposalEvent struct {
	SpecVersion   string       `json:"specversion"`
	ID            string       `json:"id"`
	Source        string       `json:"source"`
	Type          string       `json:"type"`
	Subject       string       `json:"subject"`
	Time          time.Time    `json:"time"`
	ContentType   string       `json:"datacontenttype"`
	CorrelationID string       `json:"correlationid"`
	Traceparent   string       `json:"traceparent"`
	Data          DisposalData `json:"data"`
}

// DecodeDisposal validates before persistence, like DecodeExamination: a poison record
// is kept as a hash only, never as unknown fields or free text.
func DecodeDisposal(raw []byte) (DisposalEvent, []byte, error) {
	var e DisposalEvent
	if len(raw) > 32768 || UniqueJSON(raw) != nil {
		return e, nil, ErrInvalid
	}
	envelope, ok := closedFields(raw, "specversion", "id", "source", "type", "subject", "time", "datacontenttype", "correlationid", "traceparent", "data")
	if !ok {
		return e, nil, ErrInvalid
	}
	data, ok := closedFields(envelope["data"], "inspection_id", "proposal_id", "request_id", "goods_receipt_id", "case_id", "decision_id", "decision_version", "order_id", "scope_hash", "warehouse_id", "revision", "lines", "occurred_at")
	if !ok {
		return e, nil, ErrInvalid
	}
	var lines []json.RawMessage
	if json.Unmarshal(data["lines"], &lines) != nil || len(lines) < 1 || len(lines) > 50 {
		return e, nil, ErrInvalid
	}
	for _, line := range lines {
		if _, ok := closedFields(line, "case_line_id", "quantity"); !ok {
			return e, nil, ErrInvalid
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&e) != nil {
		return e, nil, ErrInvalid
	}
	d := e.Data
	if e.SpecVersion != "1.0" || !UUID(e.ID) || e.Source != "urn:omama:inventory-service" || e.Type != DisposalEventType || e.Subject != d.CaseID || e.ContentType != "application/json" || !UUID(e.CorrelationID) || e.Time.IsZero() || e.Time.After(time.Now().Add(time.Minute)) || !examinationTrace.MatchString(e.Traceparent) || e.Traceparent[3:35] == strings.Repeat("0", 32) || e.Traceparent[36:52] == strings.Repeat("0", 16) {
		return e, nil, ErrInvalid
	}
	for _, id := range []string{d.InspectionID, d.ProposalID, d.RequestID, d.ReceiptID, d.CaseID, d.DecisionID, d.OrderID, d.WarehouseID} {
		if !UUID(id) {
			return e, nil, ErrInvalid
		}
	}
	if d.DecisionVersion < 1 || d.Revision < 1 || !examinationHash.MatchString(d.ScopeHash) || d.OccurredAt.IsZero() || d.OccurredAt.After(e.Time.Add(time.Minute)) {
		return e, nil, ErrInvalid
	}
	seen := map[string]bool{}
	positive := false
	for _, l := range d.Lines {
		if !UUID(l.CaseLineID) || seen[l.CaseLineID] || l.Quantity < 0 {
			return e, nil, ErrInvalid
		}
		seen[l.CaseLineID] = true
		positive = positive || l.Quantity > 0
	}
	if !positive {
		return e, nil, ErrInvalid
	}
	sort.Slice(e.Data.Lines, func(i, j int) bool { return e.Data.Lines[i].CaseLineID < e.Data.Lines[j].CaseLineID })
	e.Time = e.Time.UTC()
	e.Data.OccurredAt = e.Data.OccurredAt.UTC()
	canonical, err := json.Marshal(e)
	return e, canonical, err
}

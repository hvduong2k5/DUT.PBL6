package returninspection

import (
	"bytes"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

var ErrDisposalState = errors.New("return disposal state conflict")

type DisposalLine struct {
	CaseLineID string `json:"case_line_id"`
	Quantity   int32  `json:"quantity"`
}
type DisposalProposalCommand struct {
	InspectionID     string         `json:"inspection_id"`
	ExpectedRevision int32          `json:"expected_revision"`
	Lines            []DisposalLine `json:"lines"`
	Reason           string         `json:"reason"`
}
type DisposalDecisionCommand struct {
	ExpectedRevision int32  `json:"expected_revision"`
	Approved         bool   `json:"approved"`
	Reason           string `json:"reason"`
}
type DisposalCommandReceipt struct {
	Version      string    `json:"contract_version"`
	CommandID    string    `json:"command_id"`
	RequestID    string    `json:"request_id"`
	WarehouseID  string    `json:"warehouse_id"`
	InspectionID string    `json:"inspection_id"`
	ProposalID   string    `json:"proposal_id"`
	Revision     int32     `json:"revision"`
	Action       string    `json:"action"`
	RecordedAt   time.Time `json:"recorded_at"`
}
type DisposalPlan struct {
	ID       string         `json:"proposal_id"`
	Revision int32          `json:"revision"`
	Lines    []DisposalLine `json:"lines"`
	Status   string         `json:"status"`
	Reason   string         `json:"reason"`
}
type DisposalContext struct {
	Version      string         `json:"contract_version"`
	RequestID    string         `json:"request_id"`
	WarehouseID  string         `json:"warehouse_id"`
	InspectionID string         `json:"inspection_id"`
	Revision     int32          `json:"revision"`
	Remaining    []DisposalLine `json:"remaining_lines"`
	Latest       *DisposalPlan  `json:"latest_proposal"`
}

func disposalReason(reason string) bool {
	return len(reason) > 0 && len(reason) <= 1000 && utf8.ValidString(reason) && reason == strings.TrimSpace(reason) && !strings.ContainsRune(reason, 0)
}
func canonicalDisposalLines(lines []DisposalLine) ([]DisposalLine, error) {
	if len(lines) < 1 || len(lines) > 50 {
		return nil, ErrInvalid
	}
	result := append([]DisposalLine(nil), lines...)
	sort.Slice(result, func(i, j int) bool { return result[i].CaseLineID < result[j].CaseLineID })
	var positive bool
	for i, l := range result {
		if !UUID(l.CaseLineID) || l.Quantity < 0 || i > 0 && l.CaseLineID == result[i-1].CaseLineID {
			return nil, ErrInvalid
		}
		positive = positive || l.Quantity > 0
	}
	if !positive {
		return nil, ErrInvalid
	}
	return result, nil
}
func (c DisposalProposalCommand) canonical() ([]byte, error) {
	if !UUID(c.InspectionID) || c.ExpectedRevision < 0 || c.ExpectedRevision == 2147483647 || !disposalReason(c.Reason) {
		return nil, ErrInvalid
	}
	var err error
	c.Lines, err = canonicalDisposalLines(c.Lines)
	if err != nil {
		return nil, err
	}
	return json.Marshal(c)
}
func (c DisposalDecisionCommand) canonical() ([]byte, error) {
	if c.ExpectedRevision < 1 || !disposalReason(c.Reason) {
		return nil, ErrInvalid
	}
	return json.Marshal(c)
}

// Exact field spelling and non-null required values, including false/zero.
func disposalJSON(raw []byte, target any, names ...string) (map[string]json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if len(raw) > 16384 || UniqueJSON(raw) != nil || json.Unmarshal(raw, &fields) != nil || !exactFields(fields, names...) {
		return nil, ErrInvalid
	}
	for _, v := range fields {
		if bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
			return nil, ErrInvalid
		}
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(target) != nil {
		return nil, ErrInvalid
	}
	return fields, nil
}
func decodeDisposalProposal(raw []byte) (DisposalProposalCommand, error) {
	var c DisposalProposalCommand
	fields, err := disposalJSON(raw, &c, "inspection_id", "expected_revision", "lines", "reason")
	if err != nil {
		return c, err
	}
	var lines []json.RawMessage
	if json.Unmarshal(fields["lines"], &lines) != nil {
		return c, ErrInvalid
	}
	for _, rawLine := range lines {
		var l DisposalLine
		if _, err = disposalJSON(rawLine, &l, "case_line_id", "quantity"); err != nil {
			return c, err
		}
	}
	_, err = c.canonical()
	return c, err
}
func decodeDisposalDecision(raw []byte) (DisposalDecisionCommand, error) {
	var c DisposalDecisionCommand
	if _, err := disposalJSON(raw, &c, "expected_revision", "approved", "reason"); err != nil {
		return c, err
	}
	_, err := c.canonical()
	return c, err
}
func disposalHash(request, warehouse, actor, action, target string, raw []byte) string {
	body, _ := json.Marshal(struct {
		Request, Warehouse, Actor, Action, Target string
		Command                                   json.RawMessage
	}{request, warehouse, actor, action, target, raw})
	return Digest(body)
}

// DisposalCompletionCommand records that the approved physical act happened. The
// reference and reason stay private to Inventory; peers only learn the quantities.
type DisposalCompletionCommand struct {
	ExpectedRevision int32     `json:"expected_revision"`
	RecordReference  string    `json:"record_reference"`
	Reason           string    `json:"reason"`
	OccurredAt       time.Time `json:"occurred_at"`
}

func (c DisposalCompletionCommand) canonical() ([]byte, error) {
	if c.ExpectedRevision < 1 || !disposalReason(c.Reason) || !disposalReason(c.RecordReference) || len(c.RecordReference) > 200 || c.OccurredAt.IsZero() {
		return nil, ErrInvalid
	}
	c.OccurredAt = c.OccurredAt.UTC()
	return json.Marshal(c)
}
func decodeDisposalCompletion(raw []byte) (DisposalCompletionCommand, error) {
	var c DisposalCompletionCommand
	if _, err := disposalJSON(raw, &c, "expected_revision", "record_reference", "reason", "occurred_at"); err != nil {
		return c, err
	}
	_, err := c.canonical()
	return c, err
}

const DisposalEventType = "vn.omama.inventory.return.disposal.completed.v1"

// DisposalEvent never carries actors, keys, reasons or the warehouse record reference.
type DisposalEvent struct {
	SpecVersion   string            `json:"specversion"`
	ID            string            `json:"id"`
	Source        string            `json:"source"`
	Type          string            `json:"type"`
	Subject       string            `json:"subject"`
	Time          time.Time         `json:"time"`
	ContentType   string            `json:"datacontenttype"`
	CorrelationID string            `json:"correlationid"`
	Traceparent   string            `json:"traceparent"`
	Data          DisposalEventData `json:"data"`
}
type DisposalEventData struct {
	InspectionID    string         `json:"inspection_id"`
	ProposalID      string         `json:"proposal_id"`
	RequestID       string         `json:"request_id"`
	ReceiptID       string         `json:"goods_receipt_id"`
	CaseID          string         `json:"case_id"`
	DecisionID      string         `json:"decision_id"`
	DecisionVersion int            `json:"decision_version"`
	OrderID         string         `json:"order_id"`
	ScopeHash       string         `json:"scope_hash"`
	WarehouseID     string         `json:"warehouse_id"`
	Revision        int32          `json:"revision"`
	Lines           []DisposalLine `json:"lines"`
	OccurredAt      time.Time      `json:"occurred_at"`
}

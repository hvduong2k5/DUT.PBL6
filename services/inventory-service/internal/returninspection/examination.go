package returninspection

import (
	"bytes"
	"context"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Factual retail counts only. Intact does not mean food-safe, sellable or refundable.
type ExaminationLine struct {
	CaseLineID   string `json:"case_line_id"`
	Intact       int32  `json:"intact_quantity"`
	Damaged      int32  `json:"damaged_quantity"`
	Undetermined int32  `json:"undetermined_quantity"`
}
type ExaminationCommand struct {
	ScopeHash string            `json:"scope_hash"`
	ReceiptID string            `json:"goods_receipt_id"`
	Lines     []ExaminationLine `json:"lines"`
	Reason    string            `json:"reason"`
}
type Examination struct {
	Version         string            `json:"contract_version"`
	ID              string            `json:"inspection_id"`
	RequestID       string            `json:"request_id"`
	ReceiptID       string            `json:"goods_receipt_id"`
	CaseID          string            `json:"case_id"`
	DecisionID      string            `json:"decision_id"`
	DecisionVersion int               `json:"decision_version"`
	OrderID         string            `json:"order_id"`
	ShipmentID      string            `json:"reverse_shipment_id"`
	ScopeHash       string            `json:"scope_hash"`
	WarehouseID     string            `json:"warehouse_id"`
	ActorID         string            `json:"inspected_by"`
	Status          string            `json:"status"`
	Disposition     string            `json:"disposition"`
	Revision        int               `json:"revision"`
	Lines           []ExaminationLine `json:"lines"`
	RecordedAt      time.Time         `json:"recorded_at"`
}

func (c ExaminationCommand) canonical() ([]byte, error) {
	if !scopeDigest.MatchString(c.ScopeHash) || !UUID(c.ReceiptID) || len(c.Lines) < 1 || len(c.Lines) > 50 || c.Reason != strings.TrimSpace(c.Reason) || len(c.Reason) < 1 || len(c.Reason) > 1000 || !utf8.ValidString(c.Reason) || strings.ContainsRune(c.Reason, 0) {
		return nil, ErrInvalid
	}
	c.Lines = append([]ExaminationLine(nil), c.Lines...)
	sort.Slice(c.Lines, func(i, j int) bool { return c.Lines[i].CaseLineID < c.Lines[j].CaseLineID })
	positive := false
	for i, l := range c.Lines {
		if !UUID(l.CaseLineID) || l.Intact < 0 || l.Damaged < 0 || l.Undetermined < 0 || i > 0 && l.CaseLineID == c.Lines[i-1].CaseLineID {
			return nil, ErrInvalid
		}
		total := int64(l.Intact) + int64(l.Damaged) + int64(l.Undetermined)
		if total > 2147483647 {
			return nil, ErrInvalid
		}
		positive = positive || total > 0
	}
	if !positive {
		return nil, ErrInvalid
	}
	return json.Marshal(c)
}
func decodeExamination(raw []byte) (ExaminationCommand, error) {
	var c ExaminationCommand
	if len(raw) > 16384 || UniqueJSON(raw) != nil {
		return c, ErrInvalid
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&c) != nil {
		return c, ErrInvalid
	}
	var f map[string]json.RawMessage
	if json.Unmarshal(raw, &f) != nil || !exactFields(f, "scope_hash", "goods_receipt_id", "lines", "reason") {
		return c, ErrInvalid
	}
	var lines []map[string]json.RawMessage
	if json.Unmarshal(f["lines"], &lines) != nil {
		return c, ErrInvalid
	}
	for _, l := range lines {
		if !exactFields(l, "case_line_id", "intact_quantity", "damaged_quantity", "undetermined_quantity") {
			return c, ErrInvalid
		}
	}
	_, err := c.canonical()
	return c, err
}
func examinationWithin(c ExaminationCommand, g GoodsReceipt) bool {
	if c.ScopeHash != g.ScopeHash || c.ReceiptID != g.ID || len(c.Lines) != len(g.Lines) {
		return false
	}
	counts := map[string]int32{}
	for _, l := range g.Lines {
		counts[l.CaseLineID] = l.Quantity
	}
	for _, l := range c.Lines {
		q, ok := counts[l.CaseLineID]
		if !ok || int64(l.Intact)+int64(l.Damaged)+int64(l.Undetermined) != int64(q) {
			return false
		}
	}
	return true
}
func examinationHash(request, warehouse, actor string, c ExaminationCommand) string {
	raw, _ := json.Marshal(struct {
		Request, Warehouse, Actor string
		Command                   ExaminationCommand
	}{request, warehouse, actor, c})
	return Digest(raw)
}
func examinationReceipt(id, request, warehouse, actor string, c ExaminationCommand, g GoodsReceipt, at time.Time) Examination {
	return Examination{"inventory-return-examination.v1", id, request, g.ID, g.CaseID, g.DecisionID, g.DecisionVersion, g.OrderID, g.ShipmentID, g.ScopeHash, warehouse, actor, "RECORDED_PENDING_DISPOSITION", "QUARANTINE", 1, c.Lines, at.UTC()}
}

const ExaminationEventType = "vn.omama.inventory.return.examination.recorded.v1"

// Private reasons, command keys/hashes and staff IDs are never published to peers.
type ExaminationEvent struct {
	SpecVersion   string               `json:"specversion"`
	ID            string               `json:"id"`
	Source        string               `json:"source"`
	Type          string               `json:"type"`
	Subject       string               `json:"subject"`
	Time          time.Time            `json:"time"`
	ContentType   string               `json:"datacontenttype"`
	CorrelationID string               `json:"correlationid"`
	Traceparent   string               `json:"traceparent"`
	Data          ExaminationEventData `json:"data"`
}
type ExaminationEventData struct {
	InspectionID    string            `json:"inspection_id"`
	RequestID       string            `json:"request_id"`
	ReceiptID       string            `json:"goods_receipt_id"`
	CaseID          string            `json:"case_id"`
	DecisionID      string            `json:"decision_id"`
	DecisionVersion int               `json:"decision_version"`
	OrderID         string            `json:"order_id"`
	ShipmentID      string            `json:"reverse_shipment_id"`
	ScopeHash       string            `json:"scope_hash"`
	WarehouseID     string            `json:"warehouse_id"`
	Status          string            `json:"status"`
	Disposition     string            `json:"disposition"`
	Revision        int               `json:"revision"`
	Lines           []ExaminationLine `json:"lines"`
}

func examinationEvent(eventID, trace, parent string, r Examination) ExaminationEvent {
	return ExaminationEvent{"1.0", eventID, "urn:omama:inventory-service", ExaminationEventType, r.CaseID, r.RecordedAt, "application/json", trace, parent,
		ExaminationEventData{r.ID, r.RequestID, r.ReceiptID, r.CaseID, r.DecisionID, r.DecisionVersion, r.OrderID, r.ShipmentID, r.ScopeHash, r.WarehouseID, r.Status, r.Disposition, r.Revision, append([]ExaminationLine(nil), r.Lines...)}}
}

type examinationTraceKey struct{}

var examinationTracePattern = regexp.MustCompile(`^00-[0-9a-f]{32}-[0-9a-f]{16}-[0-9a-f]{2}$`)

func validExaminationTrace(value string) bool {
	return examinationTracePattern.MatchString(value) && value[3:35] != strings.Repeat("0", 32) && value[36:52] != strings.Repeat("0", 16)
}

// WithExaminationTraceparent is an inactive adapter hook, never a public command field.
func WithExaminationTraceparent(ctx context.Context, value string) (context.Context, error) {
	if !validExaminationTrace(value) {
		return nil, ErrInvalid
	}
	return context.WithValue(ctx, examinationTraceKey{}, value), nil
}
func examinationTraceparent(ctx context.Context) string {
	if value, ok := ctx.Value(examinationTraceKey{}).(string); ok {
		return value
	}
	// Start an actual new root when no upstream trace exists; never emit all-zero IDs.
	return "00-" + strings.ReplaceAll(uuid.NewString(), "-", "") + "-" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16] + "-01"
}

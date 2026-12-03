package returninspection

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

var ErrGoodsForbidden = errors.New("return goods warehouse mismatch")
var scopeDigest = regexp.MustCompile(`^[0-9a-f]{64}$`)

const GoodsPath = "/api/v1/admin/inventory/return-inspections/"

type GoodsLine struct {
	CaseLineID string `json:"case_line_id"`
	Quantity   int32  `json:"received_quantity"`
}
type GoodsCommand struct {
	ScopeHash string      `json:"scope_hash"`
	Lines     []GoodsLine `json:"lines"`
	Reason    string      `json:"reason"`
}
type GoodsReceipt struct {
	Version         string      `json:"contract_version"`
	ID              string      `json:"receipt_id"`
	RequestID       string      `json:"request_id"`
	CaseID          string      `json:"case_id"`
	DecisionID      string      `json:"decision_id"`
	DecisionVersion int         `json:"decision_version"`
	OrderID         string      `json:"order_id"`
	ShipmentID      string      `json:"reverse_shipment_id"`
	ScopeHash       string      `json:"scope_hash"`
	WarehouseID     string      `json:"warehouse_id"`
	ActorID         string      `json:"received_by"`
	Status          string      `json:"status"`
	Revision        int         `json:"revision"`
	Lines           []GoodsLine `json:"lines"`
	ReceivedAt      time.Time   `json:"received_at"`
}
type GoodsContext struct {
	Version      string        `json:"contract_version"`
	Registration Receipt       `json:"registration"`
	WarehouseID  string        `json:"warehouse_id"`
	Lines        []Line        `json:"approved_lines"`
	Receipt      *GoodsReceipt `json:"receipt"`
}

func (c GoodsCommand) canonical() ([]byte, error) {
	if !scopeDigest.MatchString(c.ScopeHash) || len(c.Lines) < 1 || len(c.Lines) > 50 || c.Reason != strings.TrimSpace(c.Reason) || len(c.Reason) < 1 || len(c.Reason) > 1000 || !utf8.ValidString(c.Reason) || strings.ContainsRune(c.Reason, 0) {
		return nil, ErrInvalid
	}
	c.Lines = append([]GoodsLine(nil), c.Lines...)
	sort.Slice(c.Lines, func(i, j int) bool { return c.Lines[i].CaseLineID < c.Lines[j].CaseLineID })
	positive := false
	for i, l := range c.Lines {
		if !UUID(l.CaseLineID) || l.Quantity < 0 || i > 0 && l.CaseLineID == c.Lines[i-1].CaseLineID {
			return nil, ErrInvalid
		}
		positive = positive || l.Quantity > 0
	}
	if !positive {
		return nil, ErrInvalid
	}
	return json.Marshal(c)
}
func decodeGoods(raw []byte) (GoodsCommand, error) {
	var c GoodsCommand
	if len(raw) > 16384 || UniqueJSON(raw) != nil {
		return c, ErrInvalid
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&c) != nil {
		return c, ErrInvalid
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || !exactFields(fields, "scope_hash", "lines", "reason") {
		return c, ErrInvalid
	}
	var lines []map[string]json.RawMessage
	if json.Unmarshal(fields["lines"], &lines) != nil {
		return c, ErrInvalid
	}
	for _, l := range lines {
		if !exactFields(l, "case_line_id", "received_quantity") {
			return c, ErrInvalid
		}
	}
	_, e := c.canonical()
	return c, e
}
func exactFields(fields map[string]json.RawMessage, names ...string) bool {
	if len(fields) != len(names) {
		return false
	}
	for _, n := range names {
		v, ok := fields[n]
		if !ok || bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
			return false
		}
	}
	return true
}
func goodsWithin(c GoodsCommand, r Request, hash string) bool {
	if c.ScopeHash != hash || len(c.Lines) != len(r.Lines) {
		return false
	}
	approved := map[string]int32{}
	for _, l := range r.Lines {
		approved[l.CaseLineID] = l.Quantity
	}
	for _, l := range c.Lines {
		q, ok := approved[l.CaseLineID]
		if !ok || l.Quantity > q {
			return false
		}
	}
	return true
}
func goodsReceipt(id, actor, warehouse string, c GoodsCommand, registration Receipt, at time.Time) GoodsReceipt {
	return GoodsReceipt{"inventory-return-goods-receipt.v1", id, registration.ID, registration.CaseID, registration.DecisionID, registration.DecisionVersion, registration.OrderID, registration.ShipmentID, registration.ScopeHash, warehouse, actor, "RECEIVED_PENDING_INSPECTION", 1, c.Lines, at.UTC()}
}
func goodsHash(requestID, actor, warehouse string, c GoodsCommand) string {
	raw, _ := json.Marshal(struct {
		RequestID, Actor, Warehouse string
		Command                     GoodsCommand
	}{requestID, actor, warehouse, c})
	return Digest(raw)
}

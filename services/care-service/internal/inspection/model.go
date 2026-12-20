// Package inspection implements the versioned Inventory inspection registration boundary.
package inspection

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"io"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

var ErrInvalid = errors.New("invalid inspection scope")
var ErrConflict = errors.New("inspection identity conflict")
var ErrNotFound = errors.New("inspection request not found")

type Line struct {
	CaseLineID  string `json:"case_line_id"`
	OrderLineID string `json:"order_line_id"`
	SKU         string `json:"sku"`
	Quantity    int32  `json:"approved_quantity"`
}
type Request struct {
	Version         string `json:"contract_version"`
	CaseID          string `json:"case_id"`
	DecisionID      string `json:"decision_id"`
	DecisionVersion int    `json:"decision_version"`
	OrderID         string `json:"order_id"`
	ShipmentID      string `json:"reverse_shipment_id"`
	Lines           []Line `json:"lines"`
}
type Receipt struct {
	Version         string    `json:"contract_version"`
	ID              string    `json:"request_id"`
	CaseID          string    `json:"case_id"`
	DecisionID      string    `json:"decision_id"`
	DecisionVersion int       `json:"decision_version"`
	OrderID         string    `json:"order_id"`
	ShipmentID      string    `json:"reverse_shipment_id"`
	ScopeHash       string    `json:"scope_hash"`
	Status          string    `json:"status"`
	Revision        int       `json:"revision"`
	CreatedAt       time.Time `json:"created_at"`
}

func UUID(value string) bool {
	id, e := uuid.Parse(value)
	return e == nil && id != uuid.Nil && id.String() == value
}
func Key(value string) bool {
	return len(value) >= 16 && len(value) <= 128 && strings.IndexFunc(value, func(c rune) bool { return c < 33 || c > 126 }) < 0
}
func (r Request) Canonical() ([]byte, error) {
	if r.Version != "inventory-return-inspection-request.v1" || !UUID(r.CaseID) || !UUID(r.DecisionID) || !UUID(r.OrderID) || !UUID(r.ShipmentID) || r.DecisionVersion < 1 || len(r.Lines) < 1 || len(r.Lines) > 50 {
		return nil, ErrInvalid
	}
	r.Lines = append([]Line(nil), r.Lines...)
	seen := map[string]bool{}
	orders := map[string]bool{}
	for _, l := range r.Lines {
		if !UUID(l.CaseLineID) || seen[l.CaseLineID] || orders[l.OrderLineID] || len(l.OrderLineID) < 1 || len(l.OrderLineID) > 100 || strings.TrimSpace(l.OrderLineID) != l.OrderLineID || strings.ContainsRune(l.OrderLineID, 0) || len(l.SKU) > 100 || strings.ContainsRune(l.SKU, 0) || !utf8.ValidString(l.SKU) || !utf8.ValidString(l.OrderLineID) || l.Quantity < 1 {
			return nil, ErrInvalid
		}
		seen[l.CaseLineID] = true
		orders[l.OrderLineID] = true
	}
	sort.Slice(r.Lines, func(i, j int) bool { return r.Lines[i].CaseLineID < r.Lines[j].CaseLineID })
	return json.Marshal(r)
}
func Digest(raw []byte) string { sum := sha256.Sum256(raw); return hex.EncodeToString(sum[:]) }

// UniqueJSON rejects duplicate names (including escaped aliases) and deep input.
func UniqueJSON(raw []byte) error {
	if !utf8.Valid(raw) {
		return ErrInvalid
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var walk func(int) error
	walk = func(depth int) error {
		if depth > 8 {
			return ErrInvalid
		}
		tok, e := d.Token()
		if e != nil {
			return e
		}
		delim, ok := tok.(json.Delim)
		if !ok {
			return nil
		}
		switch delim {
		case '{':
			seen := map[string]bool{}
			for d.More() {
				k, e := d.Token()
				if e != nil {
					return e
				}
				s, ok := k.(string)
				if !ok || seen[s] {
					return ErrInvalid
				}
				seen[s] = true
				if e = walk(depth + 1); e != nil {
					return e
				}
			}
		case '[':
			for d.More() {
				if e := walk(depth + 1); e != nil {
					return e
				}
			}
		default:
			return ErrInvalid
		}
		_, e = d.Token()
		return e
	}
	if walk(0) != nil {
		return ErrInvalid
	}
	if _, e := d.Token(); e != io.EOF {
		return ErrInvalid
	}
	return nil
}
func Decode(raw []byte) (Request, error) {
	var r Request
	if len(raw) > 65536 || UniqueJSON(raw) != nil {
		return r, ErrInvalid
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&r) != nil {
		return r, ErrInvalid
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || len(fields) != 7 {
		return r, ErrInvalid
	}
	for _, f := range fields {
		if bytes.Equal(bytes.TrimSpace(f), []byte("null")) {
			return r, ErrInvalid
		}
	}
	// Enforce exact spelling/required fields at every level, not Go's case folding.
	for _, n := range []string{"contract_version", "case_id", "decision_id", "decision_version", "order_id", "reverse_shipment_id", "lines"} {
		if _, ok := fields[n]; !ok {
			return r, ErrInvalid
		}
	}
	var lines []map[string]json.RawMessage
	if json.Unmarshal(fields["lines"], &lines) != nil {
		return r, ErrInvalid
	}
	for _, l := range lines {
		if len(l) != 4 {
			return r, ErrInvalid
		}
		for _, n := range []string{"case_line_id", "order_line_id", "sku", "approved_quantity"} {
			v, ok := l[n]
			if !ok || bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
				return r, ErrInvalid
			}
		}
	}
	_, e := r.Canonical()
	return r, e
}

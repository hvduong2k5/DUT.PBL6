package inspection

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"time"

	"github.com/omamx/care-service/internal/domain"
)

type Custody struct {
	Version      string          `json:"contract_version"`
	Registration Receipt         `json:"registration"`
	Receipt      *CustodyReceipt `json:"receipt"`
}
type CustodyLine struct {
	CaseLineID string `json:"case_line_id"`
	Quantity   int32  `json:"received_quantity"`
}
type CustodyReceipt struct {
	ID          string        `json:"receipt_id"`
	WarehouseID string        `json:"warehouse_id"`
	Status      string        `json:"status"`
	Revision    int           `json:"revision"`
	Lines       []CustodyLine `json:"lines"`
	ReceivedAt  time.Time     `json:"received_at"`
}

func closedObject(raw []byte, names ...string) bool {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || len(fields) != len(names) {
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

// Custody reads a bounded, immutable projection. It never requests warehouse writes.
func (c *Client) Custody(ctx context.Context, scope Request) (Custody, error) {
	canonical, e := scope.Canonical()
	if e != nil {
		return Custody{}, domain.ErrConflict
	}
	r, e := http.NewRequestWithContext(ctx, http.MethodGet, c.origin+Path+"/"+scope.CaseID+"/"+scope.DecisionID+"/custody", nil)
	if e != nil {
		return Custody{}, domain.ErrDependencyUnavailable
	}
	r.Header.Set("Authorization", "Bearer "+c.token)
	r.Header.Set("Accept", "application/json")
	response, e := c.client.Do(r)
	if e != nil {
		return Custody{}, domain.ErrDependencyUnavailable
	}
	defer response.Body.Close()
	if response.StatusCode == 404 {
		return Custody{}, domain.ErrNotFound
	}
	if response.StatusCode != 200 {
		return Custody{}, domain.ErrDependencyUnavailable
	}
	media, _, e := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if e != nil || media != "application/json" {
		return Custody{}, domain.ErrDependencyUnavailable
	}
	raw, e := io.ReadAll(io.LimitReader(response.Body, 16385))
	if e != nil || len(raw) > 16384 {
		return Custody{}, domain.ErrDependencyUnavailable
	}
	return decodeCustody(raw, scope, Digest(canonical))
}

func decodeCustody(raw []byte, scope Request, hash string) (Custody, error) {
	bad := func() (Custody, error) { return Custody{}, domain.ErrDependencyUnavailable }
	if UniqueJSON(raw) != nil || !closedObject(raw, "data") {
		return bad()
	}
	var envelope map[string]json.RawMessage
	_ = json.Unmarshal(raw, &envelope)
	var fields map[string]json.RawMessage
	if json.Unmarshal(envelope["data"], &fields) != nil || len(fields) != 3 || fields["contract_version"] == nil || fields["registration"] == nil || fields["receipt"] == nil {
		return bad()
	}
	var out Custody
	d := json.NewDecoder(bytes.NewReader(envelope["data"]))
	d.DisallowUnknownFields()
	if d.Decode(&out) != nil || out.Version != "inventory-return-custody.v1" {
		return bad()
	}
	if !closedObject(fields["registration"], "contract_version", "request_id", "case_id", "decision_id", "decision_version", "order_id", "reverse_shipment_id", "scope_hash", "status", "revision", "created_at") {
		return bad()
	}
	r := out.Registration
	now := time.Now().Add(time.Minute)
	if r.Version != "inventory-return-inspection-receipt.v1" || !UUID(r.ID) || r.CaseID != scope.CaseID || r.DecisionID != scope.DecisionID || r.DecisionVersion != scope.DecisionVersion || r.OrderID != scope.OrderID || r.ShipmentID != scope.ShipmentID || r.ScopeHash != hash || r.Status != "REQUESTED" || r.Revision != 1 || r.CreatedAt.IsZero() || r.CreatedAt.After(now) {
		return bad()
	}
	if out.Receipt == nil {
		if !bytes.Equal(bytes.TrimSpace(fields["receipt"]), []byte("null")) {
			return bad()
		}
		return out, nil
	}
	if !closedObject(fields["receipt"], "receipt_id", "warehouse_id", "status", "revision", "lines", "received_at") {
		return bad()
	}
	g := out.Receipt
	if !UUID(g.ID) || !UUID(g.WarehouseID) || g.Status != "RECEIVED_PENDING_INSPECTION" || g.Revision != 1 || g.ReceivedAt.Before(r.CreatedAt) || g.ReceivedAt.After(now) || len(g.Lines) != len(scope.Lines) {
		return bad()
	}
	var receiptFields map[string]json.RawMessage
	_ = json.Unmarshal(fields["receipt"], &receiptFields)
	var rawLines []json.RawMessage
	if json.Unmarshal(receiptFields["lines"], &rawLines) != nil {
		return bad()
	}
	approved := map[string]int32{}
	for _, l := range scope.Lines {
		approved[l.CaseLineID] = l.Quantity
	}
	positive := false
	for i, l := range g.Lines {
		q, ok := approved[l.CaseLineID]
		if !ok || l.Quantity < 0 || l.Quantity > q || !closedObject(rawLines[i], "case_line_id", "received_quantity") {
			return bad()
		}
		delete(approved, l.CaseLineID)
		positive = positive || l.Quantity > 0
	}
	if !positive {
		return bad()
	}
	return out, nil
}

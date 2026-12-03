package careprovider

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/omamx/order-service/internal/persistence"
	"io"
	"net/http"
	"strings"
	"time"
)

type CancellationClient struct{ transport *HoldClient }

func NewCancellationClient(origin, token string, allowHTTP bool) (*CancellationClient, error) {
	if strings.IndexFunc(token, func(c rune) bool { return c < 33 || c > 126 }) >= 0 {
		return nil, ErrInvalid
	}
	client, err := NewHoldClient(origin, token, allowHTTP)
	if err != nil {
		return nil, err
	}
	return &CancellationClient{client}, nil
}

// Read never accepts client-supplied proof fields or follows redirects. A 404 is
// not cancellation evidence; all non-200/malformed responses fail closed.
func (c *CancellationClient) Read(ctx context.Context, caseID string) (persistence.CareReturnCancellation, error) {
	var p persistence.CareReturnCancellation
	id, err := uuid.Parse(caseID)
	if err != nil || id == uuid.Nil || id.String() != caseID {
		return p, ErrInvalid
	}
	req, err := http.NewRequestWithContext(ctx, "GET", c.transport.origin+"/api/v1/internal/returns/"+caseID+"/intake-cancellation", nil)
	if err != nil {
		return p, ErrInvalid
	}
	req.Header.Set("X-Internal-Token", c.transport.token)
	req.Header.Set("Accept", "application/json")
	resp, err := c.transport.client.Do(req)
	if err != nil {
		return p, ErrUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || !strings.EqualFold(strings.TrimSpace(strings.SplitN(resp.Header.Get("Content-Type"), ";", 2)[0]), "application/json") {
		return p, ErrUnavailable
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8193))
	if err != nil || len(raw) > 8192 {
		return p, ErrUnavailable
	}
	envelope, err := exactObject(raw, []string{"data"})
	if err != nil {
		return p, ErrUnavailable
	}
	if _, err = exactObject(envelope["data"], []string{"contract_version", "case_id", "order_id", "customer_id", "idempotency_hash", "request_hash", "cancelled_at"}); err != nil {
		return p, ErrUnavailable
	}
	if json.Unmarshal(envelope["data"], &p) != nil || p.ContractVersion != "care-return-intake-cancellation.v1" || p.CaseID != caseID || p.CancelledAt.IsZero() || p.CancelledAt.After(time.Now()) {
		return p, ErrUnavailable
	}
	for _, value := range []string{p.OrderID, p.CustomerID} {
		id, err := uuid.Parse(value)
		if err != nil || id == uuid.Nil || id.String() != value {
			return persistence.CareReturnCancellation{}, ErrUnavailable
		}
	}
	for _, value := range []string{p.IdempotencyHash, p.RequestHash} {
		if len(value) != 64 || strings.IndexFunc(value, func(c rune) bool { return !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') }) >= 0 {
			return persistence.CareReturnCancellation{}, ErrUnavailable
		}
	}
	p.CancelledAt = p.CancelledAt.UTC()
	return p, nil
}

func exactObject(raw []byte, keys []string) (map[string]json.RawMessage, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	t, err := d.Token()
	if err != nil || t != json.Delim('{') {
		return nil, ErrInvalid
	}
	fields := map[string]json.RawMessage{}
	for d.More() {
		t, err = d.Token()
		if err != nil {
			return nil, ErrInvalid
		}
		key, ok := t.(string)
		if !ok {
			return nil, ErrInvalid
		}
		if _, ok = fields[key]; ok {
			return nil, ErrInvalid
		}
		var v json.RawMessage
		if d.Decode(&v) != nil || bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
			return nil, ErrInvalid
		}
		fields[key] = v
	}
	if t, err = d.Token(); err != nil || t != json.Delim('}') || len(fields) != len(keys) {
		return nil, ErrInvalid
	}
	for _, key := range keys {
		if _, ok := fields[key]; !ok {
			return nil, ErrInvalid
		}
	}
	if _, err = d.Token(); err != io.EOF {
		return nil, ErrInvalid
	}
	return fields, nil
}

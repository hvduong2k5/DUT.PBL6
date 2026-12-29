package returns

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
)

func NewHTTPOrderReleaseClient(origin, token string, allowHTTP bool) (*HTTPOrderClient, error) {
	if len(token) < 32 || strings.IndexFunc(token, func(c rune) bool { return c < 33 || c > 126 }) >= 0 {
		return nil, domain.ErrInvalidArgument
	}
	c, err := NewHTTPOrderClient(origin, token, nil)
	if err != nil {
		return nil, err
	}
	u, _ := url.Parse(c.baseURL)
	if u.Scheme == "http" {
		ip := net.ParseIP(u.Hostname())
		if !allowHTTP && u.Hostname() != "localhost" && (ip == nil || !ip.IsLoopback()) {
			return nil, domain.ErrInvalidArgument
		}
	}
	return c, nil
}

// The existing validated origin/timeout/no-redirect transport is reused, but this
// client must be constructed with the separate cancellation COMMAND credential.
func (c *HTTPOrderClient) ReleaseCancelledIntake(ctx context.Context, orderID string, caseID uuid.UUID) string {
	id, e := uuid.Parse(orderID)
	if e != nil || id == uuid.Nil || id.String() != orderID || caseID == uuid.Nil {
		return "CONFLICT"
	}
	r, e := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/api/v1/internal/orders/"+orderID+"/care-return-cancellations/"+caseID.String(), nil)
	if e != nil {
		return "RETRYABLE"
	}
	r.Header.Set("X-Internal-Token", c.token)
	r.Header.Set("Idempotency-Key", "intake-release:"+caseID.String())
	r.Header.Set("Accept", "application/json")
	resp, e := c.client.Do(r)
	if e != nil {
		return "RETRYABLE"
	}
	defer resp.Body.Close()
	if resp.StatusCode == 409 {
		return "CONFLICT"
	}
	if resp.StatusCode != 200 || !strings.EqualFold(strings.TrimSpace(strings.SplitN(resp.Header.Get("Content-Type"), ";", 2)[0]), "application/json") {
		return "RETRYABLE"
	}
	raw, e := io.ReadAll(io.LimitReader(resp.Body, 4097))
	if e != nil || len(raw) > 4096 {
		return "RETRYABLE"
	}
	env, e := releaseObject(raw, []string{"data"})
	if e != nil {
		return "RETRYABLE"
	}
	fields, e := releaseObject(env["data"], []string{"contract_version", "case_id", "order_id", "status"})
	if e != nil {
		return "RETRYABLE"
	}
	for key, value := range map[string]string{"contract_version": "care-return-intake-release.v1", "case_id": caseID.String(), "order_id": orderID, "status": "CONFIRMED"} {
		var got string
		if json.Unmarshal(fields[key], &got) != nil || got != value {
			return "RETRYABLE"
		}
	}
	return "CONFIRMED"
}

func releaseObject(raw []byte, keys []string) (map[string]json.RawMessage, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	t, e := d.Token()
	if e != nil || t != json.Delim('{') {
		return nil, io.ErrUnexpectedEOF
	}
	fields := map[string]json.RawMessage{}
	for d.More() {
		t, e = d.Token()
		if e != nil {
			return nil, e
		}
		key, ok := t.(string)
		if !ok {
			return nil, io.ErrUnexpectedEOF
		}
		if _, ok = fields[key]; ok {
			return nil, io.ErrUnexpectedEOF
		}
		var value json.RawMessage
		if e = d.Decode(&value); e != nil {
			return nil, e
		}
		fields[key] = value
	}
	if t, e = d.Token(); e != nil || t != json.Delim('}') || len(fields) != len(keys) {
		return nil, io.ErrUnexpectedEOF
	}
	for _, k := range keys {
		if _, ok := fields[k]; !ok {
			return nil, io.ErrUnexpectedEOF
		}
	}
	if _, e = d.Token(); e != io.EOF {
		return nil, io.ErrUnexpectedEOF
	}
	return fields, nil
}

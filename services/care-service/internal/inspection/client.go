package inspection

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/omamx/care-service/internal/domain"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const Path = "/api/v1/internal/return-inspection-requests"

type Client struct {
	origin, token string
	client        *http.Client
}

func NewClient(origin, token string, allowPrivateHTTP bool, client *http.Client) (*Client, error) {
	u, e := url.Parse(origin)
	if e != nil || u == nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawPath != "" || (u.Path != "" && u.Path != "/") || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, errors.New("inspection origin is invalid")
	}
	ip := net.ParseIP(u.Hostname())
	loopback := ip != nil && ip.IsLoopback()
	if u.Scheme == "http" && !loopback && !allowPrivateHTTP {
		return nil, errors.New("inspection private HTTP requires explicit opt-in")
	}
	if len(token) < 32 || len(token) > 256 || strings.IndexFunc(token, func(c rune) bool { return c < 33 || c > 126 }) >= 0 {
		return nil, errors.New("inspection credential is invalid")
	}
	if client == nil {
		client = &http.Client{}
	}
	bounded := *client
	bounded.Jar = nil
	bounded.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	if bounded.Timeout <= 0 || bounded.Timeout > 3*time.Second {
		bounded.Timeout = 3 * time.Second
	}
	return &Client{strings.TrimRight(origin, "/"), token, &bounded}, nil
}
func (c *Client) Invoke(ctx context.Context, scope Request, key string, register bool) (Receipt, bool, error) {
	raw, e := scope.Canonical()
	if e != nil {
		return Receipt{}, false, domain.ErrConflict
	}
	method, target := http.MethodGet, c.origin+Path+"/"+scope.CaseID+"/"+scope.DecisionID
	var body io.Reader
	if register {
		if !Key(key) {
			return Receipt{}, false, domain.ErrInvalidArgument
		}
		method = http.MethodPost
		target = c.origin + Path
		body = bytes.NewReader(raw)
	}
	request, e := http.NewRequestWithContext(ctx, method, target, body)
	if e != nil {
		return Receipt{}, false, domain.ErrDependencyUnavailable
	}
	request.Header.Set("Authorization", "Bearer "+c.token)
	request.Header.Set("Accept", "application/json")
	if register {
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Idempotency-Key", key)
	}
	response, e := c.client.Do(request)
	if e != nil {
		return Receipt{}, false, domain.ErrDependencyUnavailable
	}
	defer response.Body.Close()
	if response.StatusCode == 404 {
		return Receipt{}, false, domain.ErrNotFound
	}
	if response.StatusCode == 409 {
		return Receipt{}, false, domain.ErrConflict
	}
	if response.StatusCode != 200 && (!register || response.StatusCode != 201) {
		return Receipt{}, false, domain.ErrDependencyUnavailable
	}
	media, _, e := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if e != nil || media != "application/json" {
		return Receipt{}, false, domain.ErrDependencyUnavailable
	}
	data, e := io.ReadAll(io.LimitReader(response.Body, 8193))
	if e != nil || len(data) > 8192 || UniqueJSON(data) != nil {
		return Receipt{}, false, domain.ErrDependencyUnavailable
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil || len(fields) != 1 || fields["data"] == nil {
		return Receipt{}, false, domain.ErrDependencyUnavailable
	}
	var out Receipt
	d := json.NewDecoder(bytes.NewReader(fields["data"]))
	d.DisallowUnknownFields()
	var receiptFields map[string]json.RawMessage
	if d.Decode(&out) != nil || json.Unmarshal(fields["data"], &receiptFields) != nil || len(receiptFields) != 11 {
		return Receipt{}, false, domain.ErrDependencyUnavailable
	}
	for _, n := range []string{"contract_version", "request_id", "case_id", "decision_id", "decision_version", "order_id", "reverse_shipment_id", "scope_hash", "status", "revision", "created_at"} {
		v, ok := receiptFields[n]
		if !ok || bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
			return Receipt{}, false, domain.ErrDependencyUnavailable
		}
	}
	if out.Version != "inventory-return-inspection-receipt.v1" || !UUID(out.ID) || out.CaseID != scope.CaseID || out.DecisionID != scope.DecisionID || out.DecisionVersion != scope.DecisionVersion || out.OrderID != scope.OrderID || out.ShipmentID != scope.ShipmentID || out.ScopeHash != Digest(raw) || out.Status != "REQUESTED" || out.Revision != 1 || out.CreatedAt.IsZero() || out.CreatedAt.After(time.Now().Add(time.Minute)) {
		return Receipt{}, false, domain.ErrDependencyUnavailable
	}
	return out, response.StatusCode == 201, nil
}

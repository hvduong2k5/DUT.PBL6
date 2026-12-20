// Package refunds is Care's client for Order's refund-request endpoints. Care
// only asks for a refund and reads Order's canonical state; it never moves money.
package refunds

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
)

const requestPath = "/api/v1/internal/care/refund-requests"

var (
	errPermanent   = errors.New("Order rejected the refund request")
	errUnavailable = errors.New("Order refund requests are unavailable")
)

// IsPermanent reports a rejection that retrying the same command cannot fix.
func IsPermanent(err error) bool { return errors.Is(err, errPermanent) }

type Request struct {
	RequestID   string `json:"request_id"`
	CaseID      string `json:"case_id"`
	DecisionID  string `json:"decision_id"`
	OrderID     string `json:"order_id"`
	AmountMinor int64  `json:"amount_minor"`
	Currency    string `json:"currency"`
}

// Outcome is Order's derived state: REQUESTED, APPROVAL_CREATED, IN_PROGRESS,
// FULFILLED or CANCELLED.
type Outcome struct{ State, RefundID string }

type Client struct {
	base, token string
	http        *http.Client
}

func NewClient(origin, token string, hc *http.Client) (*Client, error) {
	token = strings.TrimSpace(token)
	parsed, err := url.Parse(strings.TrimRight(strings.TrimSpace(origin), "/"))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.Path != "" || parsed.RawQuery != "" || parsed.User != nil {
		return nil, fmt.Errorf("Order origin must be an HTTP(S) origin without a path")
	}
	if len(token) < 32 {
		return nil, fmt.Errorf("Order refund credential must contain at least 32 bytes")
	}
	if hc == nil {
		hc = &http.Client{Timeout: 8 * time.Second}
	}
	copied := *hc
	copied.Jar = nil
	copied.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{base: parsed.String(), token: token, http: &copied}, nil
}

func (r Request) valid() bool {
	for _, id := range []string{r.RequestID, r.CaseID, r.DecisionID, r.OrderID} {
		if parsed, err := uuid.Parse(id); err != nil || parsed == uuid.Nil || parsed.String() != id {
			return false
		}
	}
	return r.AmountMinor >= 1 && r.Currency == "VND"
}

// Request is safe to repeat: Order keys the command by the obligation id.
func (c *Client) Request(ctx context.Context, in Request) (Outcome, error) {
	if !in.valid() {
		return Outcome{}, fmt.Errorf("%w: invalid command", errPermanent)
	}
	body, _ := json.Marshal(in)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+requestPath, bytes.NewReader(body))
	if err != nil {
		return Outcome{}, errUnavailable
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", in.RequestID)
	return c.do(req, in)
}

func (c *Client) Status(ctx context.Context, in Request) (Outcome, error) {
	if !in.valid() {
		return Outcome{}, fmt.Errorf("%w: invalid command", errPermanent)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+requestPath+"/"+in.RequestID, nil)
	if err != nil {
		return Outcome{}, errUnavailable
	}
	return c.do(req, in)
}

func (c *Client) do(req *http.Request, in Request) (Outcome, error) {
	req.Header.Set("X-Internal-Token", c.token)
	req.Header.Set("Accept", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return Outcome{}, errUnavailable
	}
	defer res.Body.Close()
	// 404/401 can mean disabled routing or a rotating credential, so they retry.
	if res.StatusCode == http.StatusBadRequest || res.StatusCode == http.StatusConflict || res.StatusCode == http.StatusUnprocessableEntity {
		return Outcome{}, fmt.Errorf("%w: HTTP %d", errPermanent, res.StatusCode)
	}
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusCreated {
		return Outcome{}, errUnavailable
	}
	if !strings.EqualFold(strings.TrimSpace(strings.SplitN(res.Header.Get("Content-Type"), ";", 2)[0]), "application/json") {
		return Outcome{}, errUnavailable
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 8193))
	if err != nil || len(raw) > 8192 {
		return Outcome{}, errUnavailable
	}
	var envelope struct {
		Data struct {
			RequestID string  `json:"request_id"`
			OrderID   string  `json:"order_id"`
			Amount    int64   `json:"amount_minor"`
			Currency  string  `json:"currency"`
			State     string  `json:"state"`
			RefundID  *string `json:"refund_id"`
		} `json:"data"`
	}
	if json.Unmarshal(raw, &envelope) != nil {
		return Outcome{}, errUnavailable
	}
	d := envelope.Data
	if d.RequestID != in.RequestID || d.OrderID != in.OrderID || d.Amount != in.AmountMinor || d.Currency != in.Currency {
		return Outcome{}, errUnavailable
	}
	switch d.State {
	case "REQUESTED", "APPROVAL_CREATED", "IN_PROGRESS", "FULFILLED", "CANCELLED":
	default:
		return Outcome{}, errUnavailable
	}
	out := Outcome{State: d.State}
	if d.RefundID != nil {
		out.RefundID = *d.RefundID
	}
	return out, nil
}

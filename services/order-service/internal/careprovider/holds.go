package careprovider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/omamx/order-service/internal/persistence"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const HoldTopic = "care.return-holds.v1"
const HoldEventType = "vn.omama.care.return.hold-changed.v1"

var ErrUnavailable = errors.New("CARE_HOLD_REVISION_UNAVAILABLE")
var ErrInvalid = errors.New("INVALID_CARE_HOLD_EVENT")

type HoldClient struct {
	origin, token string
	client        *http.Client
}

func NewHoldClient(origin, token string, allowHTTP bool) (*HoldClient, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Path != "" && u.Path != "/") || (u.Scheme != "https" && u.Scheme != "http") || len(strings.TrimSpace(token)) < 32 {
		return nil, ErrInvalid
	}
	if u.Scheme == "http" {
		ip := net.ParseIP(u.Hostname())
		if !allowHTTP && (ip == nil || !ip.IsLoopback()) {
			return nil, ErrInvalid
		}
	}
	client := &http.Client{Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &HoldClient{strings.TrimRight(origin, "/"), strings.TrimSpace(token), client}, nil
}

func (c *HoldClient) Verify(ctx context.Context, raw []byte) (string, persistence.CareReturnHold, error) {
	var event struct {
		Spec        string          `json:"specversion"`
		ID          string          `json:"id"`
		Source      string          `json:"source"`
		Type        string          `json:"type"`
		Subject     string          `json:"subject"`
		Time        time.Time       `json:"time"`
		ContentType string          `json:"datacontenttype"`
		Data        json.RawMessage `json:"data"`
	}
	if len(raw) > 1<<20 || json.Unmarshal(raw, &event) != nil {
		return "", persistence.CareReturnHold{}, ErrInvalid
	}
	proof, decodeErr := decodeHold(event.Data)
	if decodeErr != nil {
		return "", proof, ErrInvalid
	}
	id, err := uuid.Parse(event.ID)
	caseID, e1 := uuid.Parse(proof.CaseID)
	orderID, e2 := uuid.Parse(proof.OrderID)
	if err != nil || id == uuid.Nil || e1 != nil || e2 != nil || caseID == uuid.Nil || orderID == uuid.Nil || proof.Revision < 1 || proof.ContractVersion != "care-return-hold.v1" || proof.OccurredAt.IsZero() || event.Time.IsZero() || event.Spec != "1.0" || event.Source != "https://omama.vn/services/care-service" || event.Type != HoldEventType || event.Subject != "RETURN_CASE:"+proof.CaseID || event.ContentType != "application/json" {
		return "", proof, ErrInvalid
	}
	req, err := http.NewRequestWithContext(ctx, "GET", c.origin+"/api/v1/internal/returns/"+proof.CaseID+"/hold-revisions/"+strconv.FormatInt(proof.Revision, 10), nil)
	if err != nil {
		return "", proof, ErrInvalid
	}
	req.Header.Set("X-Internal-Token", c.token)
	req.Header.Set("Accept", "application/json")
	response, err := c.client.Do(req)
	if err != nil {
		return "", proof, ErrUnavailable
	}
	defer response.Body.Close()
	if response.StatusCode != 200 || !strings.EqualFold(strings.TrimSpace(strings.SplitN(response.Header.Get("Content-Type"), ";", 2)[0]), "application/json") {
		return "", proof, ErrUnavailable
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, (1<<16)+1))
	if err != nil || len(body) > 1<<16 {
		return "", proof, ErrUnavailable
	}
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal(body, &envelope) != nil {
		return "", proof, ErrUnavailable
	}
	authoritative, decodeErr := decodeHold(envelope.Data)
	if decodeErr != nil {
		return "", proof, ErrUnavailable
	}
	if proof.ContractVersion != authoritative.ContractVersion || proof.CaseID != authoritative.CaseID || proof.OrderID != authoritative.OrderID || proof.Revision != authoritative.Revision || proof.Active != authoritative.Active || !proof.OccurredAt.Equal(authoritative.OccurredAt) {
		return "", proof, fmt.Errorf("%w: source revision mismatch", ErrInvalid)
	}
	authoritative.OccurredAt = authoritative.OccurredAt.UTC()
	return event.ID, authoritative, nil
}

func decodeHold(raw json.RawMessage) (persistence.CareReturnHold, error) {
	var fields map[string]json.RawMessage
	var proof persistence.CareReturnHold
	if json.Unmarshal(raw, &fields) != nil || len(fields) != 6 {
		return proof, ErrInvalid
	}
	for _, key := range []string{"contract_version", "case_id", "order_id", "revision", "active", "occurred_at"} {
		if value, ok := fields[key]; !ok || string(value) == "null" {
			return proof, ErrInvalid
		}
	}
	if json.Unmarshal(raw, &proof) != nil || proof.Revision < 1 || proof.Revision > 2147483647 {
		return proof, ErrInvalid
	}
	return proof, nil
}

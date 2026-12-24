package reviews

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
)

type OrderClient struct {
	endpoint, token string
	http            *http.Client
}

func NewOrderClient(base, token string) (*OrderClient, error) {
	u, err := url.Parse(base)
	if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Path != "" && u.Path != "/") || len(token) < 32 || strings.TrimSpace(token) != token {
		return nil, domain.ErrInvalidArgument
	}
	return &OrderClient{
		endpoint: strings.TrimRight(base, "/") + "/api/v1/internal/care/review-lines",
		token:    token,
		http:     &http.Client{Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}, nil
}

func (c *OrderClient) DeliveredLines(ctx context.Context, order, principal uuid.UUID) ([]Line, error) {
	if order == uuid.Nil || principal == uuid.Nil {
		return nil, domain.ErrInvalidArgument
	}
	raw, err := json.Marshal(map[string]uuid.UUID{"order_id": order, "principal_id": principal})
	if err != nil {
		return nil, domain.ErrInvalidArgument
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(raw))
	if err != nil {
		return nil, domain.ErrDependencyUnavailable
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return nil, domain.ErrDependencyUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, domain.ErrDependencyUnavailable
	}
	const maxBody = 32 << 10
	body, err := io.ReadAll(io.LimitReader(res.Body, maxBody+1))
	if err != nil || len(body) > maxBody {
		return nil, domain.ErrDependencyUnavailable
	}
	var out struct {
		Lines []Line `json:"lines"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if dec.Decode(&out) != nil || dec.Decode(new(any)) != io.EOF || out.Lines == nil || len(out.Lines) > 100 {
		return nil, domain.ErrDependencyUnavailable
	}
	ids := map[uuid.UUID]bool{}
	for _, line := range out.Lines {
		if line.ID == uuid.Nil || ids[line.ID] || !skuPattern.MatchString(line.SKU) {
			return nil, domain.ErrDependencyUnavailable
		}
		ids[line.ID] = true
	}
	return out.Lines, nil
}

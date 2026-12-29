package tickets

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
)

type HTTPOrderOwnership struct {
	base   string
	token  string
	client *http.Client
}

func NewHTTPOrderOwnership(base, token string) (*HTTPOrderOwnership, error) {
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") || len(token) < 32 {
		return nil, fmt.Errorf("invalid Order ownership origin/token")
	}
	return &HTTPOrderOwnership{strings.TrimRight(base, "/"), token, &http.Client{Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func (c *HTTPOrderOwnership) VerifyOrderOwnership(ctx context.Context, orderID string, principalID uuid.UUID) error {
	id, err := uuid.Parse(orderID)
	if err != nil || id == uuid.Nil || principalID == uuid.Nil {
		return domain.ErrNotFound
	}
	raw, _ := json.Marshal(map[string]string{"order_id": id.String(), "principal_id": principalID.String()})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/api/v1/internal/care/order-ownership", bytes.NewReader(raw))
	if err != nil {
		return domain.ErrDependencyUnavailable
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.client.Do(req)
	if err != nil {
		return domain.ErrDependencyUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return domain.ErrDependencyUnavailable
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 1025))
	if err != nil || len(body) > 1024 {
		return domain.ErrDependencyUnavailable
	}
	var out struct {
		Owned *bool `json:"owned"`
	}
	if json.Unmarshal(body, &out) != nil || out.Owned == nil {
		return domain.ErrDependencyUnavailable
	}
	if !*out.Owned {
		return domain.ErrNotFound
	}
	return nil
}

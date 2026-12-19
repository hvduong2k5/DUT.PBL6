package returns

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
)

func NewHTTPOrderAdmissionClient(origin, token string, client *http.Client) (*HTTPOrderClient, error) {
	if len(strings.TrimSpace(token)) < 32 {
		return nil, fmt.Errorf("Order admission credential must contain at least 32 bytes")
	}
	return NewHTTPOrderClient(origin, token, client)
}

// AdmitReturn uses a separate writer credential and only acknowledges an exact
// durable identity. Network errors and malformed responses are uncertain writes.
func (c *HTTPOrderClient) AdmitReturn(ctx context.Context, record CreateRecord) error {
	orderID, err := uuid.Parse(record.Case.OrderID)
	hash, hashErr := hex.DecodeString(record.RequestHash)
	if err != nil || orderID == uuid.Nil || orderID.String() != record.Case.OrderID || record.Case.ID == uuid.Nil || record.Case.CustomerID == uuid.Nil || hashErr != nil || len(hash) != 32 || strings.ToLower(record.RequestHash) != record.RequestHash || record.AdmissionKeyHash != admissionKey(record.IdempotencyKey) {
		return domain.ErrInvalidArgument
	}
	body, _ := json.Marshal(map[string]string{"case_id": record.Case.ID.String(), "customer_id": record.Case.CustomerID.String(), "request_hash": record.RequestHash})
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+orderReturnContextPath+orderID.String()+"/care-return-admissions", bytes.NewReader(body))
	if err != nil {
		return domain.ErrDependencyUnavailable
	}
	request.Header.Set("X-Internal-Token", c.token)
	request.Header.Set("Idempotency-Key", record.AdmissionKeyHash)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	response, err := c.client.Do(request)
	if err != nil {
		return domain.ErrDependencyUnavailable
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusConflict {
		return domain.ErrConflict
	}
	// A 404 may mean disabled routing, not a missing Order; never release intent.
	if response.StatusCode != http.StatusOK {
		return domain.ErrDependencyUnavailable
	}
	if !strings.EqualFold(strings.TrimSpace(strings.SplitN(response.Header.Get("Content-Type"), ";", 2)[0]), "application/json") {
		return domain.ErrDependencyUnavailable
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, 4097))
	if err != nil || len(data) > 4096 {
		return domain.ErrDependencyUnavailable
	}
	var ack struct {
		Data struct {
			ContractVersion string    `json:"contract_version"`
			CaseID          string    `json:"case_id"`
			OrderID         string    `json:"order_id"`
			CreatedAt       time.Time `json:"created_at"`
		} `json:"data"`
	}
	if json.Unmarshal(data, &ack) != nil || ack.Data.ContractVersion != "care-return-admission.v1" || ack.Data.CaseID != record.Case.ID.String() || ack.Data.OrderID != record.Case.OrderID || ack.Data.CreatedAt.IsZero() || ack.Data.CreatedAt.After(time.Now().Add(time.Minute)) {
		return domain.ErrDependencyUnavailable
	}
	return nil
}

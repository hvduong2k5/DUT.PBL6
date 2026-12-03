package shipping

import (
	"context"
	"encoding/json"
	"io"
	"mime"
	"net/http"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
)

// ShipmentStatus is an allowlisted projection, never an upstream address,
// tracking URL, failure detail, or financial instruction.
type ShipmentStatus struct {
	ID       string `json:"return_shipment_id"`
	Status   string `json:"status"`
	Revision int64  `json:"revision"`
}

// ReadForApprovedDecision binds the private provider read to Care's persisted
// reference and immutable decision. Missing/broken provider data is unavailable,
// not evidence that a shipment can be recreated or a case can be released.
func (c *Client) ReadForApprovedDecision(ctx context.Context, id string, decision ApprovedDecision) (ShipmentStatus, error) {
	parsed, err := uuid.Parse(id)
	if err != nil || parsed == uuid.Nil || parsed.String() != id || decision.CaseID == "" || decision.OrderID == "" || decision.PackageID == "" || decision.DecisionVersion < 1 || !decision.ReturnRequired || (decision.Status != domain.ReturnCaseApproved && decision.Status != domain.ReturnCasePartiallyApproved) {
		return ShipmentStatus{}, domain.ErrDependencyUnavailable
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+createReturnShipmentPath+"/"+id, nil)
	if err != nil {
		return ShipmentStatus{}, domain.ErrDependencyUnavailable
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	response, err := c.http.Do(req)
	if err != nil {
		return ShipmentStatus{}, domain.ErrDependencyUnavailable
	}
	defer response.Body.Close()
	mediaType, _, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if response.StatusCode != http.StatusOK || err != nil || mediaType != "application/json" {
		return ShipmentStatus{}, domain.ErrDependencyUnavailable
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, (1<<20)+1))
	if err != nil || len(body) > 1<<20 {
		return ShipmentStatus{}, domain.ErrDependencyUnavailable
	}
	var value ReturnShipment
	var fields map[string]json.RawMessage
	if json.Unmarshal(body, &fields) != nil {
		return ShipmentStatus{}, domain.ErrDependencyUnavailable
	}
	for _, key := range []string{"return_shipment_id", "return_case_id", "order_id", "package_id", "reason_code", "carrier_code", "service_code", "cod_amount_vnd", "fee_payer", "revision", "status"} {
		if raw, ok := fields[key]; !ok || string(raw) == "null" {
			return ShipmentStatus{}, domain.ErrDependencyUnavailable
		}
	}
	if json.Unmarshal(body, &value) != nil || value.ID != id || value.ReturnCaseID != decision.CaseID || value.OrderID != decision.OrderID || value.PackageID != decision.PackageID || value.ReasonCode != decision.ReasonCode || value.CarrierCode != returnCarrierCode || value.ServiceCode != returnServiceCode || value.CODAmountVND != 0 || value.FeePayer != "SHOP" || value.Revision < 1 {
		return ShipmentStatus{}, domain.ErrDependencyUnavailable
	}
	switch value.Status {
	case "CREATING", "CREATED", "CREATION_FAILED":
		return ShipmentStatus{ID: value.ID, Status: value.Status, Revision: value.Revision}, nil
	default:
		return ShipmentStatus{}, domain.ErrDependencyUnavailable
	}
}

package returns

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
)

const MaxRequestedReturnLines = 50
const MaxReturnEvidenceFiles = 6

// IntakeOptions is a minimal owner-only preparation view, never a reservation or
// refund quote. No contacts, warehouse, parcel, money or full Order snapshot.
type IntakeOptions struct {
	ContractVersion      string             `json:"contract_version"`
	OrderID              string             `json:"order_id"`
	CapturedAt           time.Time          `json:"captured_at"`
	EligibilityExpiresAt time.Time          `json:"eligibility_expires_at"`
	Resolution           string             `json:"resolution"`
	MaxRequestedLines    int                `json:"max_requested_lines"`
	MaxEvidenceFiles     int                `json:"max_evidence_files"`
	Lines                []IntakeOptionLine `json:"lines"`
}

type IntakeOptionLine struct {
	OrderLineID                    string `json:"order_line_id"`
	SKU                            string `json:"sku"`
	ProductName                    string `json:"product_name"`
	PurchasedQuantity              int    `json:"purchased_quantity"`
	OrderReportedAvailableQuantity int    `json:"order_reported_available_quantity"`
}

func (s *Service) IntakeOptions(ctx context.Context, customerID uuid.UUID, orderID string) (IntakeOptions, error) {
	parsed, err := uuid.Parse(orderID)
	if customerID == uuid.Nil || err != nil || parsed == uuid.Nil || parsed.String() != orderID {
		return IntakeOptions{}, domain.ErrNotFound
	}
	if s.orders == nil {
		return IntakeOptions{}, domain.ErrDependencyUnavailable
	}
	order, err := s.orders.GetReturnContext(ctx, orderID)
	if err != nil {
		// The provider can reject eligibility before returning ownership. Do not let
		// its 409 distinguish another customer's ineligible order from a missing one.
		if errors.Is(err, domain.ErrNotFound) || errors.Is(err, domain.ErrConflict) {
			return IntakeOptions{}, domain.ErrNotFound
		}
		return IntakeOptions{}, domain.ErrDependencyUnavailable
	}
	if _, err = validateOrderContext(order, customerID, orderID, s.now().UTC()); err != nil {
		return IntakeOptions{}, err
	}
	options := IntakeOptions{ContractVersion: "care-return-options.v1", OrderID: orderID, CapturedAt: order.CapturedAt, EligibilityExpiresAt: order.EligibilityExpiresAt, Resolution: "RETURN_AND_REFUND", MaxRequestedLines: MaxRequestedReturnLines, MaxEvidenceFiles: MaxReturnEvidenceFiles, Lines: []IntakeOptionLine{}}
	for _, line := range order.Lines {
		available := line.PurchasedQuantity - line.PreviouslyCommittedReturnQuantity
		if available == 0 {
			continue
		}
		options.Lines = append(options.Lines, IntakeOptionLine{OrderLineID: line.OrderLineID, SKU: line.SKU, ProductName: line.ProductName, PurchasedQuantity: line.PurchasedQuantity, OrderReportedAvailableQuantity: available})
	}
	return options, nil
}

// Shared with Create so a preparation view cannot silently accept a snapshot
// that the real intake would reject. Ownership is checked before private policy.
func validateOrderContext(order OrderContext, actor uuid.UUID, orderID string, now time.Time) (map[string]OrderLine, error) {
	if order.OrderID != orderID || order.CustomerID == uuid.Nil {
		return nil, fmt.Errorf("%w: Order returned an invalid identity snapshot", domain.ErrDependencyUnavailable)
	}
	if order.CustomerID != actor {
		return nil, domain.ErrNotFound
	}
	if order.ContractVersion != "care-return-context.v1" || order.Channel != "D2C_WEB" || order.Status != "DELIVERED" || order.CapturedAt.IsZero() || order.CapturedAt.After(now) || order.CapturedAt.Before(now.Add(-3*time.Minute)) || order.ReturnEligibleAt.IsZero() || !order.EligibilityExpiresAt.After(order.ReturnEligibleAt) || order.EligibilityExpiresAt.After(order.ReturnEligibleAt.Add(48*time.Hour)) {
		return nil, fmt.Errorf("%w: Order returned an incomplete eligibility snapshot", domain.ErrDependencyUnavailable)
	}
	if now.Before(order.ReturnEligibleAt) || !now.Before(order.EligibilityExpiresAt) {
		return nil, fmt.Errorf("%w: the Order return eligibility window is not open", domain.ErrConflict)
	}
	if err := validateShippingContext(order); err != nil {
		return nil, fmt.Errorf("%w: Order return context cannot create a pickup", domain.ErrDependencyUnavailable)
	}
	if len(order.Lines) == 0 || len(order.Lines) > 200 {
		return nil, fmt.Errorf("%w: Order returned an invalid customer or line collection", domain.ErrDependencyUnavailable)
	}
	snapshot, err := json.Marshal(order)
	if err != nil || len(snapshot) > 65536 {
		return nil, fmt.Errorf("%w: Order return snapshot exceeds the supported size", domain.ErrDependencyUnavailable)
	}
	lines := make(map[string]OrderLine, len(order.Lines))
	for _, line := range order.Lines {
		if line.OrderLineID == "" || len(line.OrderLineID) > 100 || len(line.ProductID) > 100 || len(line.SKU) > 100 || len(line.ProductName) > 255 || line.PurchasedQuantity < 1 || line.PreviouslyCommittedReturnQuantity < 0 || line.PreviouslyCommittedReturnQuantity > line.PurchasedQuantity || line.RefundableUnitCeilingMinor < 0 || !validCurrency(line.Currency) {
			return nil, fmt.Errorf("%w: Order returned an invalid line snapshot", domain.ErrDependencyUnavailable)
		}
		encoded, err := json.Marshal(line)
		if err != nil || len(encoded) > 32768 {
			return nil, fmt.Errorf("%w: Order returned an oversized line snapshot", domain.ErrDependencyUnavailable)
		}
		if _, duplicate := lines[line.OrderLineID]; duplicate {
			return nil, fmt.Errorf("%w: Order returned duplicate line identities", domain.ErrDependencyUnavailable)
		}
		lines[line.OrderLineID] = line
	}
	return lines, nil
}

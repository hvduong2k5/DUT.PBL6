package app

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/omamx/order-service/internal/domain"
	"github.com/omamx/order-service/internal/domain/core"
	common "github.com/omamx/order-service/internal/gen/common/v1"
	shipping "github.com/omamx/order-service/internal/gen/shipping/v2"
	"github.com/omamx/order-service/internal/persistence"
	"google.golang.org/protobuf/proto"
)

const CareReturnContextVersion = "care-return-context.v1"

type CareReturnAddress struct {
	Name        string `json:"name"`
	Phone       string `json:"phone"`
	Street      string `json:"street"`
	Ward        string `json:"ward"`
	Province    string `json:"province"`
	CountryCode string `json:"country_code"`
}
type CareReturnParcel struct {
	WeightGrams int64 `json:"weight_grams"`
	LengthCM    int64 `json:"length_cm"`
	WidthCM     int64 `json:"width_cm"`
	HeightCM    int64 `json:"height_cm"`
	Fragile     bool  `json:"fragile"`
}
type CareReturnLine struct {
	OrderLineID                       string `json:"order_line_id"`
	SKU                               string `json:"sku"`
	ProductName                       string `json:"product_name"`
	PurchasedQuantity                 int64  `json:"purchased_quantity"`
	PreviouslyCommittedReturnQuantity int64  `json:"previously_committed_return_quantity"`
	RefundableUnitCeilingMinor        int64  `json:"refundable_unit_ceiling_minor"`
	Currency                          string `json:"currency"`
}
type CareReturnContext struct {
	OrderID              string            `json:"order_id"`
	OrderNumber          string            `json:"order_number"`
	CustomerID           string            `json:"customer_id"` // Identity principal, NOT Profile customer ID.
	Channel              string            `json:"channel"`
	Status               string            `json:"status"`
	ContractVersion      string            `json:"contract_version"`
	CapturedAt           time.Time         `json:"captured_at"`
	ReturnEligibleAt     time.Time         `json:"return_eligible_at"`
	EligibilityExpiresAt time.Time         `json:"eligibility_expires_at"`
	PickupAddress        CareReturnAddress `json:"pickup_address"`
	Destination          CareReturnAddress `json:"destination"`
	Parcel               CareReturnParcel  `json:"parcel"`
	Lines                []CareReturnLine  `json:"lines"`
}

func validCareAddress(a CareReturnAddress) bool {
	for _, value := range []string{a.Name, a.Phone, a.Street, a.Ward, a.Province} {
		if strings.TrimSpace(value) == "" || len(value) > 255 {
			return false
		}
	}
	return a.CountryCode == "VN" && strings.IndexFunc(a.Ward, unicode.IsLetter) >= 0 && strings.IndexFunc(a.Province, unicode.IsLetter) >= 0
}

// CareReturnContext reads a consistent authenticated Order root, payment guards
// and the original encrypted packing handoff. It creates no refund/return/hold.
func (s *Service) CareReturnContext(ctx context.Context, id, warehousesJSON string) (CareReturnContext, error) {
	unavailable := domain.E("CARE_RETURN_CONTEXT_UNAVAILABLE", 503)
	if s.Payment == nil || s.Payment.Store == nil || s.AEAD == nil {
		return CareReturnContext{}, unavailable
	}
	var destinations map[string]CareReturnAddress
	if json.Unmarshal([]byte(warehousesJSON), &destinations) != nil || len(destinations) == 0 {
		return CareReturnContext{}, unavailable
	}
	tx, err := s.DB.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return CareReturnContext{}, unavailable
	}
	defer tx.Rollback(ctx)
	out, err := s.careReturnContextTx(ctx, tx, id, destinations)
	if err != nil {
		return CareReturnContext{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return CareReturnContext{}, unavailable
	}
	return out, nil
}

// The caller may hold the Order row lock in a write transaction for admission.
func (s *Service) careReturnContextTx(ctx context.Context, tx pgx.Tx, id string, destinations map[string]CareReturnAddress) (CareReturnContext, error) {
	unavailable := domain.E("CARE_RETURN_CONTEXT_UNAVAILABLE", 503)
	var scope, code string
	var active, blocked bool
	var now time.Time
	err := tx.QueryRow(ctx, `SELECT scope,order_code,has_active_case,clock_timestamp(),
        EXISTS(SELECT 1 FROM refunds f WHERE f.order_id=o.id OR f.receipt_id IN (SELECT receipt_id FROM allocations WHERE order_id=o.id))
        OR EXISTS(SELECT 1 FROM payment_order_projections WHERE order_id=o.id AND has_open_reconciliation)
        FROM orders o WHERE id=$1 AND cohort=$2`, id, persistence.Cohort).Scan(&scope, &code, &active, &now, &blocked)
	if errors.Is(err, pgx.ErrNoRows) {
		return CareReturnContext{}, domain.E("ORDER_NOT_FOUND", 404)
	}
	if err != nil {
		return CareReturnContext{}, unavailable
	}
	if active || blocked {
		return CareReturnContext{}, domain.E("CARE_RETURN_NOT_ELIGIBLE", 409)
	}
	aggregate, err := s.Payment.Store.LoadOrderTx(ctx, tx, id, scope)
	if err != nil {
		return CareReturnContext{}, unavailable
	}
	snapshot, record := aggregate.Snapshot().Data(), aggregate.Record()
	if !eligibleCareReturn(snapshot, record, now) {
		return CareReturnContext{}, domain.E("CARE_RETURN_NOT_ELIGIBLE", 409)
	}
	if record.Allocation.ReceiptID == "" {
		return CareReturnContext{}, domain.E("CARE_RETURN_NOT_ELIGIBLE", 409)
	}
	// The allocation in the authenticated root must still be backed by Payment.
	var paid bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM allocations a JOIN receipts r ON r.id=a.receipt_id
		WHERE a.order_id=$1 AND a.receipt_id=$2 AND a.amount=$3
		AND r.currency='VND' AND r.status='ALLOCATED' AND r.amount>=a.amount AND r.receiver_profile_id=$4
		AND r.connection_id IS NOT NULL AND r.api_observed_at IS NOT NULL)`, id, record.Allocation.ReceiptID, snapshot.Money.FinalAmount, *snapshot.Payment.ReceiverProfileID).Scan(&paid)
	if err != nil {
		return CareReturnContext{}, unavailable
	}
	if !paid {
		return CareReturnContext{}, domain.E("CARE_RETURN_NOT_ELIGIBLE", 409)
	}
	var encrypted []byte
	var hash string
	err = tx.QueryRow(ctx, `SELECT request_cipher,request_hash FROM fulfillment_shipping_handoffs
		WHERE order_id=$1 AND task_id::text=$2 AND (shipment_id IS NULL OR shipment_id::text=$3)`, id, record.Fulfillment.TaskID, record.Fulfillment.ShipmentID).Scan(&encrypted, &hash)
	if err != nil {
		return CareReturnContext{}, unavailable
	}
	var raw []byte
	if s.Open(encrypted, &raw) != nil {
		return CareReturnContext{}, unavailable
	}
	request := &shipping.CreateShipmentRequest{}
	if proto.Unmarshal(raw, request) != nil || domain.Hash(request) != hash {
		return CareReturnContext{}, unavailable
	}
	out, err := buildCareReturnContext(snapshot, record, code, now, destinations[snapshot.WarehouseID], request)
	if err != nil {
		return CareReturnContext{}, err
	}
	return out, nil
}

func parseCareWeight(value string) (int64, error) {
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || n < 1 || n > 1000000000 {
		return 0, errors.New("invalid parcel weight")
	}
	return n, nil
}

// A single-unit voucher has an unambiguous merchandise ceiling. For other
// discounted baskets we need an allocation per unit before allowing returns.
func careDiscountEligible(s core.SnapshotInput) bool {
	m := s.Money
	if m.MerchandiseDiscount == 0 && m.ShippingDiscount == 0 {
		return true
	}
	v := s.Voucher
	return v != nil && s.SchemaVersion == "1.1" && (v.Kind == "FIXED_AMOUNT" || v.Kind == "PERCENTAGE") &&
		v.Amount == m.MerchandiseDiscount && m.ShippingDiscount == 0 &&
		len(s.Items) == 1 && s.Items[0].Quantity == 1 && s.Items[0].UnitPrice == m.Subtotal &&
		m.MerchandiseDiscount > 0 && m.MerchandiseDiscount < m.Subtotal &&
		m.ShippingFee >= 0 && m.FinalAmount > m.ShippingFee && m.FinalAmount-m.ShippingFee == m.Subtotal-m.MerchandiseDiscount
}

func eligibleCareReturn(s core.SnapshotInput, r core.StateRecord, now time.Time) bool {
	principal, err := uuid.Parse(r.Owner.PrincipalID)
	if err != nil || principal == uuid.Nil || r.Owner.Kind != "CUSTOMER" || s.Channel != "D2C_WEB" ||
		r.State != core.Delivered || r.Blocks != 0 || r.Reservation.State != "COMMITTED" || s.Payment.Method != "VIETQR" ||
		!r.FirstPaid || r.Allocation.AllocationID == "" || r.Allocation.Amount != s.Money.FinalAmount || s.Money.Currency != "VND" ||
		!careDiscountEligible(s) {
		return false
	}
	delivered := r.Fulfillment.DeliveredAt
	if delivered.IsZero() || now.Before(delivered) || !now.Before(delivered.Add(48*time.Hour)) {
		return false
	}
	return true
}

func buildCareReturnContext(s core.SnapshotInput, r core.StateRecord, code string, now time.Time, destination CareReturnAddress, p *shipping.CreateShipmentRequest) (CareReturnContext, error) {
	if !eligibleCareReturn(s, r, now) {
		return CareReturnContext{}, domain.E("CARE_RETURN_NOT_ELIGIBLE", 409)
	}
	unavailable := domain.E("CARE_RETURN_CONTEXT_UNAVAILABLE", 503)
	principal, _ := uuid.Parse(r.Owner.PrincipalID)
	delivered := r.Fulfillment.DeliveredAt
	pickup := CareReturnAddress{Name: s.Address.RecipientName, Phone: s.Address.PhoneE164, Street: s.Address.Street, Ward: s.Address.WardName, Province: s.Address.ProvinceName, CountryCode: "VN"}
	if !validCareAddress(destination) || !validCareAddress(pickup) || pickup.Ward == s.Address.WardCode || pickup.Province == s.Address.ProvinceCode {
		return CareReturnContext{}, unavailable
	}
	if p == nil || p.OrderId != s.OrderID || p.ReadyGeneration != r.Fulfillment.Generation || p.SealCode != r.Fulfillment.Seal || p.ItemsDigest != string(s.Provenance.ItemsDigest) || p.PackageId == "" ||
		p.ParcelWeight == nil || p.ParcelWeight.Unit != common.WeightUnit_WEIGHT_UNIT_GRAM || p.ParcelDimensions == nil {
		return CareReturnContext{}, unavailable
	}
	weight, err := parseCareWeight(p.ParcelWeight.DecimalValue)
	dims := p.ParcelDimensions
	if err != nil || dims.LengthCm < 1 || dims.WidthCm < 1 || dims.HeightCm < 1 {
		return CareReturnContext{}, unavailable
	}
	out := CareReturnContext{OrderID: s.OrderID, OrderNumber: code, CustomerID: principal.String(), Channel: s.Channel, Status: string(r.State), ContractVersion: CareReturnContextVersion,
		CapturedAt: now, ReturnEligibleAt: delivered, EligibilityExpiresAt: delivered.Add(48 * time.Hour), PickupAddress: pickup, Destination: destination,
		Parcel: CareReturnParcel{WeightGrams: weight, LengthCM: int64(dims.LengthCm), WidthCM: int64(dims.WidthCm), HeightCM: int64(dims.HeightCm), Fragile: p.IsFragile}, Lines: []CareReturnLine{}}
	for _, line := range s.Items {
		if line.Quantity < 1 || line.Quantity > 2147483647 || line.UnitPrice < 0 {
			return CareReturnContext{}, unavailable
		}
		// A nonzero discount can only cover a single item, as checked above.
		// Shipping is never allocated/refunded here. Care owns its return-quantity ledger.
		out.Lines = append(out.Lines, CareReturnLine{OrderLineID: line.LineID, SKU: line.SKU, ProductName: line.Name, PurchasedQuantity: line.Quantity, RefundableUnitCeilingMinor: line.UnitPrice - s.Money.MerchandiseDiscount, Currency: "VND"})
	}
	return out, nil
}

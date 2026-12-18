package app

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/omamx/order-service/internal/domain"
	"github.com/omamx/order-service/internal/domain/core"
	"github.com/omamx/order-service/internal/persistence"
	"github.com/omamx/order-service/internal/shippingprovider"
	"github.com/redis/go-redis/v9"
	"os"
	"strconv"
	"time"
)

type coreSource struct{ s *Service }

func (c coreSource) Revalidate(ctx context.Context, terms core.SnapshotInput, originalSelection *domain.ShippingQuoteSelection) error {
	if terms.Address.Source.Kind == "PROFILE_ADDRESS" {
		if terms.Address.Source.ProfileAddressID == nil || terms.Address.Source.AddressVersion == nil {
			return persistence.ErrIntegrity
		}
		p := domain.Principal{ID: terms.Owner.PrincipalID, Role: terms.Owner.Kind, CustomerID: *terms.Owner.CustomerID}
		a, version, e := c.s.Address(ctx, p, *terms.Address.Source.ProfileAddressID)
		if e != nil {
			return e
		}
		if version != *terms.Address.Source.AddressVersion || a.Name != terms.Address.RecipientName || a.Phone != terms.Address.PhoneE164 || a.Street != terms.Address.Street || a.Ward != terms.Address.WardCode || a.Province != terms.Address.ProvinceCode {
			return persistence.ErrTermsChanged
		}
	}
	var out struct {
		Valid bool `json:"valid"`
	}
	if c.s.Catalog != nil {
		items := make([]domain.Item, 0, len(terms.Items))
		for _, item := range terms.Items {
			items = append(items, domain.Item{SKU: item.SKU, Quantity: int(item.Quantity), UnitPrice: item.UnitPrice})
		}
		if _, e := c.s.Catalog.ValidateCheckoutPricing(ctx, items, true); e != nil {
			code, _ := c.s.ErrorCode(e)
			if code == "PRICE_CHANGED" || code == "CATALOG_ITEM_UNAVAILABLE" {
				return persistence.ErrTermsChanged
			}
			return e
		}
		selection := domain.ShippingQuoteSelection{PreferredCarrier: terms.Shipping.CarrierCode, RequestedService: terms.Shipping.ServiceCode}
		if originalSelection != nil {
			selection = *originalSelection
		}
		address := domain.Address{Name: terms.Address.RecipientName, Phone: terms.Address.PhoneE164, Street: terms.Address.Street, Ward: terms.Address.WardCode, Province: terms.Address.ProvinceCode}
		key := "shipping:" + terms.Provenance.QuoteID
		ship, e := c.s.Shipping.Quote(ctx, address, terms.Shipping.PackageWeightGrams, selection.PreferredCarrier, selection.RequestedService, terms.WarehouseID, key)
		// Older accepted checkouts stored only the resolved service. Shipping's
		// request hash decides whether that quote was originally made with STANDARD.
		if originalSelection == nil && errors.Is(e, shippingprovider.ErrQuoteRequestConflict) &&
			selection.PreferredCarrier == "GHN" && (selection.RequestedService == "GHN_LIGHT" || selection.RequestedService == "GHN_HEAVY") {
			ship, e = c.s.Shipping.Quote(ctx, address, terms.Shipping.PackageWeightGrams, selection.PreferredCarrier, "STANDARD", terms.WarehouseID, key)
		}
		if e != nil {
			return e
		}
		if ship.ID != terms.Shipping.QuoteReference || strconv.FormatInt(ship.Version, 10) != terms.Shipping.QuoteVersion ||
			ship.Carrier != terms.Shipping.CarrierCode || ship.Service != terms.Shipping.ServiceCode ||
			ship.Fee != terms.Shipping.QuotedFee || !ship.Until.Equal(terms.Shipping.ValidUntil) {
			return persistence.ErrTermsChanged
		}
		return c.s.revalidateVoucher(ctx, terms)
	}
	e := c.s.Call(ctx, "POST", "/order-core/revalidate", terms, &out)
	if e != nil {
		return e
	}
	if !out.Valid {
		return persistence.ErrTermsChanged
	}
	return c.s.revalidateVoucher(ctx, terms)
}
func (s *Service) EnableCoreCheckout() error {
	if os.Getenv("ORDER_CORE_ENABLED") != "true" {
		return nil
	}
	if s.Payment == nil {
		return errors.New("ORDER_CORE_ENABLED requires the SePay TEST runtime")
	}
	inventory, ok := s.PaymentInventory.(persistence.CheckoutInventory)
	if !ok {
		return errors.New("target checkout requires Inventory3.2 reserve/commit/release capability")
	}
	if id, e := uuid.Parse(os.Getenv("ORDER_MERCHANT_ID")); e != nil || id == uuid.Nil {
		return errors.New("ORDER_MERCHANT_ID must be a stable UUID")
	}
	s.CoreCheckout = &persistence.CheckoutRuntime{Store: s.Payment.Store, Source: coreSource{s}, Inventory: inventory}
	if e := s.EnablePromotionFromEnv(context.Background()); e != nil {
		return e
	}
	if e := s.EnableShippingFromEnv(context.Background()); e != nil {
		return e
	}
	return s.EnableFulfillmentFromEnv(context.Background())
}
func (s *Service) coreQuote(ctx context.Context, p domain.Principal, q domain.Quote) (domain.Quote, error) {
	if p.Role == "GUEST" && q.Method == "VIETQR" && s.Payment.GrantKey == nil {
		return q, domain.E("GUEST_PAYMENT_ACCESS_UNAVAILABLE", 503)
	}
	var terms core.SnapshotInput
	var termsError error
	var shippingSelection *domain.ShippingQuoteSelection
	if s.Catalog != nil {
		selection := s.shippingQuoteSelection()
		shippingSelection = &selection
		terms, termsError = s.catalogTerms(ctx, q)
	} else {
		termsError = s.Call(ctx, "POST", "/order-core/terms", q, &terms)
	}
	if e := termsError; e != nil {
		return q, e
	}
	// Bind authority fields locally. Provider terms cannot select a different owner,
	// quote, payment receiver, or cart identity.
	owner := core.Owner{Kind: p.Role, PrincipalID: p.ID}
	if p.Role == "CUSTOMER" {
		customer := p.CustomerID
		owner.CustomerID = &customer
	} else {
		sid := p.ID
		owner.GuestSessionID = &sid
	}
	cartID, e := s.coreCartID(ctx, p, true)
	if e != nil {
		return q, e
	}
	lines := []core.SelectionLine{}
	for _, i := range q.Items {
		lines = append(lines, core.SelectionLine{SKU: i.SKU, Quantity: int64(i.Quantity)})
	}
	selection, e := core.HashSelection(lines)
	if e != nil {
		return q, domain.E("INVALID_SELECTION", 422)
	}
	manifest, _ := core.HashManifest(lines)
	// Use the checkout database clock, as acceptance and placement do.
	var now time.Time
	if e = s.DB.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now); e != nil {
		return q, e
	}
	now = now.UTC()
	terms.SchemaVersion = "1.0"
	terms.SnapshotID = uuid.NewString()
	terms.OrderID = uuid.NewString()
	terms.OperationID = uuid.NewString()
	terms.Owner = owner
	terms.Channel = "D2C_WEB"
	terms.MerchantID = os.Getenv("ORDER_MERCHANT_ID")
	terms.PlacedAt = now
	terms.Provenance = core.Provenance{QuoteID: q.ID, CartID: cartID, CartRevision: q.Revision, SelectionDigest: selection, ItemsDigest: manifest, QuoteHash: core.PayloadHash(domain.Hash(q)), AcceptedAt: now, CanonicalizedAt: now}
	if terms.Payment.Method != q.Method {
		return q, domain.E("INVALID_PAYMENT_TERMS", 503)
	}
	if q.Method == "VIETQR" {
		provider := "SEPAY"
		receiver := s.Payment.Receiver
		var version int64
		if e = s.DB.QueryRow(ctx, "SELECT config_version FROM payment_receiver_profiles WHERE id=$1 AND accepting_new_payments", receiver).Scan(&version); e != nil {
			return q, e
		}
		expires := now.Add(15 * time.Minute)
		terms.Payment = core.PaymentTerms{Method: q.Method, Provider: &provider, ReceiverProfileID: &receiver, ReceiverProfileVersion: &version, ExpiresAt: &expires}
	}
	if e = s.applyVoucherQuote(ctx, q, &terms); e != nil {
		return q, e
	}
	if _, e = core.NewSnapshot(terms); e != nil {
		return q, domain.E("INVALID_CANONICAL_TERMS", 503)
	}
	if len(terms.Items) != len(q.Items) {
		return q, domain.E("INVALID_SELECTION", 503)
	}
	if terms.Address.PhoneE164 != q.Address.Phone || terms.Address.RecipientName != q.Address.Name || terms.Address.Street != q.Address.Street || terms.Address.WardCode != q.Address.Ward || terms.Address.ProvinceCode != q.Address.Province {
		return q, domain.E("ADDRESS_CHANGED", 409)
	}
	q.Items = []domain.Item{}
	for _, i := range terms.Items {
		q.Items = append(q.Items, domain.Item{SKU: i.SKU, Quantity: int(i.Quantity), UnitPrice: i.UnitPrice, Weight: i.WeightGrams, Name: i.Name})
	}
	q.Subtotal = terms.Money.Subtotal
	q.Shipping = terms.Money.ShippingFee
	q.Final = terms.Money.FinalAmount
	q.MerchandiseDiscount = terms.Money.MerchandiseDiscount
	q.ShippingDiscount = terms.Money.ShippingDiscount
	q.CatalogSnapshotID = terms.SnapshotID
	q.CatalogExpiresAt = terms.Catalog.EvaluatedAt.Add(15 * time.Minute)
	q.ShippingReference = terms.Shipping.QuoteReference
	q.ShippingExpiresAt = terms.Shipping.ValidUntil
	q.ExpiresAt = now.Add(5 * time.Minute)
	if q.CatalogExpiresAt.Before(q.ExpiresAt) {
		q.ExpiresAt = q.CatalogExpiresAt
	}
	if terms.Shipping.ValidUntil.Before(q.ExpiresAt) {
		q.ExpiresAt = terms.Shipping.ValidUntil
	}
	if terms.Voucher != nil && terms.Voucher.ValidUntil.Before(q.ExpiresAt) {
		q.ExpiresAt = terms.Voucher.ValidUntil
	}
	terms.Provenance.QuoteHash = core.PayloadHash(domain.Hash(q))
	stored := domain.StoredQuote{Quote: q, Scope: p.Scope(), Principal: p, Core: &terms, ShippingQuoteSelection: shippingSelection}
	data, e := s.Seal(stored)
	if e != nil {
		return q, e
	}
	if e = s.Redis.Set(ctx, "quote:"+q.ID, data, time.Until(q.ExpiresAt)).Err(); e != nil {
		return q, e
	}
	return q, nil
}
func (s *Service) acceptCore(ctx context.Context, p domain.Principal, key string, in domain.CheckoutInput) (domain.Operation, int, error) {
	if p.Role != "CUSTOMER" && p.Role != "GUEST" {
		return domain.Operation{}, 403, domain.E("PERMISSION_DENIED", 403)
	}
	hash := domain.Hash(in)
	if len(key) < 16 || len(key) > 128 {
		return domain.Operation{}, 400, domain.E("INVALID_IDEMPOTENCY_KEY", 400)
	}
	if prior, e := s.Payment.Store.LookupAcceptance(ctx, p.Scope(), key, hash); e == nil {
		return s.coreOperation(ctx, prior.OperationID, p)
	} else if !errors.Is(e, pgx.ErrNoRows) && !errors.Is(e, persistence.ErrLegacy) {
		return domain.Operation{}, 409, coreFailure(e)
	}
	if _, e := s.Payment.Store.LookupAcceptance(ctx, p.Scope(), key, hash); errors.Is(e, persistence.ErrLegacy) {
		return s.replay(ctx, p, key, hash)
	}
	if p.Role == "GUEST" && in.Method == "VIETQR" && s.Payment.GrantKey == nil {
		return domain.Operation{}, 503, domain.E("GUEST_PAYMENT_ACCESS_UNAVAILABLE", 503)
	}
	data, e := s.Redis.Get(ctx, "quote:"+in.QuoteID).Bytes()
	if errors.Is(e, redis.Nil) {
		return domain.Operation{}, 409, domain.E("QUOTE_EXPIRED", 409)
	}
	if e != nil {
		return domain.Operation{}, 503, e
	}
	var stored domain.StoredQuote
	if e = s.Open(data, &stored); e != nil {
		return domain.Operation{}, 503, e
	}
	if stored.Scope != p.Scope() {
		return domain.Operation{}, 404, domain.E("QUOTE_NOT_FOUND", 404)
	}
	if stored.Core == nil || stored.Quote.Method != in.Method || stored.Quote.Revision != in.Revision {
		return domain.Operation{}, 409, domain.E("QUOTE_INPUT_MISMATCH", 409)
	}
	if current, e := s.coreCartID(ctx, p, false); e != nil || current != stored.Core.Provenance.CartID {
		return domain.Operation{}, 409, domain.E("CART_REPLACED", 409)
	}
	resolved, e := s.Resolve(ctx, p)
	if e != nil {
		return domain.Operation{}, 503, e
	}
	if p.Role == "CUSTOMER" && (stored.Core.Owner.CustomerID == nil || *stored.Core.Owner.CustomerID != resolved.CustomerID) {
		return domain.Operation{}, 409, domain.E("OWNER_CHANGED", 409)
	}
	cart, e := s.Cart(ctx, p)
	if e != nil {
		return domain.Operation{}, 503, e
	}
	lines := []core.SelectionLine{}
	for _, i := range cart.Items {
		lines = append(lines, core.SelectionLine{SKU: i.SKU, Quantity: int64(i.Quantity)})
	}
	selection, e := core.HashSelection(lines)
	if e != nil || cart.Revision != in.Revision || selection != stored.Core.Provenance.SelectionDigest {
		return domain.Operation{}, 409, domain.E("CART_CHANGED", 409)
	}
	if p.Role == "GUEST" {
		if e = s.Payment.CheckGuestSession(ctx, p.ID); e != nil {
			return domain.Operation{}, 401, e
		}
	}
	raw, _ := json.Marshal(persistence.AcceptedCheckout{
		Terms:                  *stored.Core,
		QuoteExpires:           stored.Quote.ExpiresAt,
		ShippingQuoteSelection: stored.ShippingQuoteSelection,
	})
	a, e := s.Payment.Store.Accept(ctx, persistence.AcceptanceInput{GuestPendingLimit: s.guestPendingLimit(p), CampaignID: verifiedCampaign(in.CampaignToken, time.Now()), Owner: stored.Core.Owner, Method: in.Method, Key: key, RequestHash: hash, QuoteID: in.QuoteID, CartID: stored.Core.Provenance.CartID, CartRevision: in.Revision, SelectionDigest: selection, QuoteHash: stored.Core.Provenance.QuoteHash, QuoteExpiresAt: stored.Quote.ExpiresAt, AcceptedJSON: raw})
	if e != nil {
		failure := coreFailure(e)
		if errors.Is(e, persistence.ErrGuestPendingLimit) {
			return domain.Operation{}, 429, failure
		}
		if errors.Is(e, persistence.ErrScope) {
			return domain.Operation{}, 401, failure
		}
		return domain.Operation{}, 409, failure
	}
	return s.coreOperation(ctx, a.OperationID, p)
}
func coreFailure(e error) error {
	switch {
	case errors.Is(e, persistence.ErrGuestPendingLimit):
		return domain.E("GUEST_PENDING_ORDER_LIMIT", 429)
	case errors.Is(e, persistence.ErrScope):
		return domain.E("UNAUTHENTICATED", 401)
	case errors.Is(e, persistence.ErrQuoteUsed):
		return domain.E("QUOTE_ALREADY_USED", 409)
	case errors.Is(e, persistence.ErrSubmitted):
		return domain.E("CHECKOUT_ALREADY_SUBMITTED", 409)
	case errors.Is(e, persistence.ErrConflict):
		return domain.E("IDEMPOTENCY_CONFLICT", 409)
	case errors.Is(e, persistence.ErrInput):
		return domain.E("INVALID_REQUEST", 400)
	case errors.Is(e, persistence.ErrReplayExpired):
		return domain.E("IDEMPOTENCY_RESPONSE_EXPIRED", 410)
	case errors.Is(e, persistence.ErrExpired):
		return domain.E("QUOTE_EXPIRED", 409)
	case errors.Is(e, persistence.ErrForbidden):
		return domain.E("PERMISSION_DENIED", 403)
	case errors.Is(e, core.ErrProof), errors.Is(e, core.ErrSnapshot):
		return domain.E("INVALID_RESOURCE_EVIDENCE", 422)
	case errors.Is(e, core.ErrState), errors.Is(e, core.ErrBlocked), errors.Is(e, core.ErrVersion), errors.Is(e, core.ErrDeadline):
		return domain.E("ORDER_STATE_CONFLICT", 409)
	}
	return e
}
func (s *Service) coreOperation(ctx context.Context, id string, p domain.Principal) (domain.Operation, int, error) {
	a, e := s.Payment.Store.ReadAcceptance(ctx, id, p.Scope())
	if e != nil {
		return domain.Operation{}, 404, e
	}
	out := domain.Operation{ID: a.OperationID, OrderID: a.OrderID, Status: a.Status, AcceptedAt: a.AcceptedAt}
	status := 202
	if a.Status == "SUCCEEDED" {
		status = 201
		if e = s.DB.QueryRow(ctx, "SELECT status FROM orders WHERE id=$1", a.OrderID).Scan(&out.OrderStatus); e != nil {
			return out, 503, e
		}
	}
	if a.Status == "FAILED" {
		status = 409
		_ = s.DB.QueryRow(ctx, "SELECT COALESCE(error_code,'CHECKOUT_FAILED') FROM checkout_operations WHERE id=$1", id).Scan(&out.ErrorCode)
	}
	return out, status, nil
}

func (s *Service) guestPendingLimit(p domain.Principal) int {
	if s.C.AuthMode == "keycloak" && p.PrincipalKind() == domain.Guest {
		return 3
	}
	return 0
}

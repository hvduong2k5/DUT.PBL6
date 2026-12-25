package domain

import (
	"encoding/json"
	"regexp"
	"unicode/utf8"
)

var orderTrace = regexp.MustCompile("^00-[0-9a-f]{32}-[0-9a-f]{16}-[0-9a-f]{2}$")

// OrderFactReason recognizes non-admission facts defined by packages/events/schemas/order/v3.
// An empty reason means this message must stay quarantined, never admitted.
func OrderFactReason(raw, key []byte) string {
	var event Ready
	if json.Unmarshal(raw, &event) != nil {
		return ""
	}
	x := event.Data
	if event.Spec != "1.0" || !UUID(event.ID) || event.Source != "https://omama.vn/services/order-service" ||
		!UUID(x.Order) || event.Subject != "order:"+x.Order || string(key) != x.Order ||
		event.Time.IsZero() || event.Content != "application/json" || x.Version < 1 || x.Ordinal == nil || *x.Ordinal < 0 {
		return ""
	}
	var envelope, data map[string]json.RawMessage
	if json.Unmarshal(raw, &envelope) != nil || json.Unmarshal(envelope["data"], &data) != nil {
		return ""
	}
	for name, v := range envelope {
		switch name {
		case "specversion", "id", "source", "type", "subject", "time", "datacontenttype", "data":
		case "traceparent":
			if !orderTrace.MatchString(event.Trace) {
				return ""
			}
		case "tracestate":
			if string(v) == "null" || utf8.RuneCountInString(event.TraceState) > 512 {
				return ""
			}
		case "correlationid":
			if string(v) == "null" || utf8.RuneCountInString(event.Correlation) > 128 {
				return ""
			}
		default:
			return ""
		}
	}

	if !takeFields(data, "aggregate_id", "version", "ordinal", "status", "payment_status", "stock_status") {
		return ""
	}
	if !contains([]string{"UNPAID", "PENDING", "CONFIRMED", "RECONCILIATION_REQUIRED", "PARTIALLY_REFUNDED", "REFUNDED"}, x.Payment) ||
		!contains([]string{"RESERVED", "COMMITTING", "COMMITTED", "RELEASING", "RELEASED", "EXPIRED", "REVERSED", "UNKNOWN"}, x.Stock) {
		return ""
	}

	switch event.Type {
	case "vn.omama.order.placed.v3", "vn.omama.order.paid.v3":
		if !takeFields(data, "items_digest", "warehouse_id", "reservation_id", "stock_resource_version") ||
			x.StockVersion < 1 || !UUID(x.Reservation) || !hashPattern.MatchString(x.Digest) || x.Warehouse == "" {
			return ""
		}
		if event.Type == "vn.omama.order.placed.v3" {
			cod := x.Status == "CONFIRMED_COD" && x.Payment == "UNPAID" && x.Stock == "COMMITTED"
			pending := x.Status == "PENDING_PAYMENT" && x.Payment == "PENDING" && x.Stock == "RESERVED"
			if len(data) == 0 && (cod || pending) {
				return "ORDER_PLACED"
			}
		} else if x.Status == "PAID" && x.Payment == "CONFIRMED" && x.Stock == "COMMITTED" &&
			len(data) == 3 && UUID(factString(data, "allocation_id")) && factString(data, "stock_decision_id") != "" && validVoucher(data["voucher_finalization"]) {
			return "ORDER_PAID"
		}
	case "vn.omama.order.cancelled.v3":
		if len(data) == 2 && UUID(factString(data, "cancellation_id")) &&
			contains([]string{"CANCELLED_TIMEOUT", "CANCELLED_BY_USER", "CANCELLED_BY_ADMIN"}, x.Status) &&
			contains([]string{"NOT_REQUIRED", "PENDING", "SUCCEEDED", "MANUAL_REVIEW"}, factString(data, "compensation_status")) {
			return "ORDER_CANCELLED"
		}
	case "vn.omama.order.completed.v3":
		if len(data) == 1 && x.Status == "COMPLETED" && factString(data, "completion_decision_id") != "" {
			return "ORDER_COMPLETED"
		}
	}
	return ""
}

// Remove validated common fields so each variant must match its exact remaining shape.
func takeFields(data map[string]json.RawMessage, keys ...string) bool {
	for _, k := range keys {
		if _, ok := data[k]; !ok {
			return false
		}
		delete(data, k)
	}
	return true
}

func factString(data map[string]json.RawMessage, key string) string {
	var v string
	if json.Unmarshal(data[key], &v) != nil {
		return ""
	}
	return v
}

func validVoucher(raw json.RawMessage) bool {
	if string(raw) == "null" {
		return true
	}
	var v map[string]json.RawMessage
	return json.Unmarshal(raw, &v) == nil && len(v) == 2 && UUID(factString(v, "hold_id")) && factString(v, "decision_id") != ""
}

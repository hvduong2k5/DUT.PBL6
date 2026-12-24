package domain

import (
	"encoding/json"
	"regexp"
	"unicode/utf8"
)

var placedTrace = regexp.MustCompile("^00-[0-9a-f]{32}-[0-9a-f]{16}-[0-9a-f]{2}$")

// ValidPlaced recognizes only the placed v3 contract on the shared Order topic.
// It never authorizes packing. Ready has all the placed fields plus two ready-only
// fields, so check the exact placed shape before reusing its typed values.
func ValidPlaced(raw, key []byte) bool {
	var event Ready
	if json.Unmarshal(raw, &event) != nil || event.Type != "vn.omama.order.placed.v3" {
		return false
	}
	x := event.Data
	if event.Spec != "1.0" || !UUID(event.ID) || event.Source != "https://omama.vn/services/order-service" ||
		!UUID(x.Order) || event.Subject != "order:"+x.Order || string(key) != x.Order ||
		event.Time.IsZero() || event.Content != "application/json" || x.Version < 1 || x.Ordinal == nil ||
		*x.Ordinal < 0 || x.StockVersion < 1 || !UUID(x.Reservation) || !hashPattern.MatchString(x.Digest) || x.Warehouse == "" {
		return false
	}
	cod := x.Status == "CONFIRMED_COD" && x.Payment == "UNPAID" && x.Stock == "COMMITTED"
	pending := x.Status == "PENDING_PAYMENT" && x.Payment == "PENDING" && x.Stock == "RESERVED"
	if !cod && !pending {
		return false
	}
	var envelope, data map[string]json.RawMessage
	if json.Unmarshal(raw, &envelope) != nil || json.Unmarshal(envelope["data"], &data) != nil {
		return false
	}
	for name, v := range envelope {
		switch name {
		case "specversion", "id", "source", "type", "subject", "time", "datacontenttype", "data":
		case "traceparent":
			if !placedTrace.MatchString(event.Trace) {
				return false
			}
		case "tracestate":
			if string(v) == "null" || utf8.RuneCountInString(event.TraceState) > 512 {
				return false
			}
		case "correlationid":
			if string(v) == "null" || utf8.RuneCountInString(event.Correlation) > 128 {
				return false
			}
		default:
			return false
		}
	}
	for name := range data {
		switch name {
		case "aggregate_id", "version", "ordinal", "status", "payment_status", "stock_status", "items_digest", "warehouse_id", "reservation_id", "stock_resource_version":
		default:
			return false
		}
	}
	return true
}

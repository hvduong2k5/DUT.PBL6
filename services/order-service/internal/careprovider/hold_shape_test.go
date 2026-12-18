package careprovider

import "testing"

func TestHoldBooleanAndIdentityMustBeExplicit(t *testing.T) {
	for _, body := range []string{
		`{"contract_version":"care-return-hold.v1","case_id":"case","order_id":"order","revision":1,"occurred_at":"2026-11-30T00:00:00Z"}`,
		`{"contract_version":"care-return-hold.v1","case_id":"case","order_id":"order","revision":1,"active":null,"occurred_at":"2026-11-30T00:00:00Z"}`,
		`{"contract_version":"care-return-hold.v1","case_id":"case","order_id":"order","revision":1,"active":"false","occurred_at":"2026-11-30T00:00:00Z"}`,
	} {
		if _, err := decodeHold([]byte(body)); err == nil {
			t.Fatal("ambiguous closed state accepted")
		}
	}
}

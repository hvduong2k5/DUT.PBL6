package ghn

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/omamx/shipping-service/internal/carrier"
)

func TestAddressSchemeIsExplicitOnPreviewAndCreate(t *testing.T) {
	for _, district := range []string{"", "   ", "Legacy district"} {
		for _, create := range []bool{false, true} {
			t.Run(district+map[bool]string{false: "/preview", true: "/create"}[create], func(t *testing.T) {
				client, err := NewWithHTTPClient(Config{BaseURL: "https://example.invalid", Token: "test-only", ShopID: 123}, doerFunc(func(r *http.Request) (*http.Response, error) {
					var payload map[string]any
					if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
						t.Fatal(err)
					}
					wantNew := district != "Legacy district"
					if flag, ok := payload["is_new_to_address"].(bool); !ok || flag != wantNew {
						t.Fatalf("explicit address flag = %v, want %v", payload["is_new_to_address"], wantNew)
					}
					if wantNew && payload["to_district_name"] != "" {
						t.Fatal("new addresses must not invent a district")
					}
					if payload["to_ward_name"] != "Phường Phú Xuân" || payload["to_province_name"] != "Thành phố Huế" {
						t.Fatal("canonical names were not preserved")
					}
					for _, key := range []string{"from_district_id", "from_ward_code", "from_address"} {
						if _, found := payload[key]; found {
							t.Fatal("pickup must use the registered GHN shop, not dummy config")
						}
					}
					return response(t, http.StatusOK, map[string]any{"order_code": "TEST", "total_fee": 32000, "expected_delivery_time": "2026-12-03T16:59:59+07:00"}), nil
				}))
				if err != nil {
					t.Fatalf("registered shop must not need unused pickup fields: %v", err)
				}
				recipient := testRecipient()
				recipient.District, recipient.Ward, recipient.Province = district, "Phường Phú Xuân", "Thành phố Huế"
				if create {
					_, err = client.CreateShipment(context.Background(), carrier.CreateRequest{IdempotencyKey: "test-create", ShipmentID: "test-shipment", Recipient: recipient, Parcel: testParcel()})
				} else {
					_, err = client.Quote(context.Background(), carrier.QuoteRequest{Destination: recipient, Parcel: testParcel()})
				}
				if err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestTwoTierAddressRetriesGHNWardRejectionWithoutStreetPrefix(t *testing.T) {
	for _, path := range []string{previewOrderPath, createOrderPath} {
		t.Run(path, func(t *testing.T) {
			recipient := testRecipient()
			recipient.Street, recipient.Ward, recipient.District, recipient.Province = "1 Đường Trần Phú", "Phường Hải Châu", "", "Thành phố Đà Nẵng"
			wantAddresses := []string{
				"1 Đường Trần Phú, Phường Hải Châu, Thành phố Đà Nẵng",
				"1 Trần Phú, Phường Hải Châu, Thành phố Đà Nẵng",
			}
			const shipmentID = "test-shipment"
			wantClientCode := ""
			if path == createOrderPath {
				wantClientCode = shipmentID
			}
			calls := 0
			client := testClientWithDoer(t, doerFunc(func(r *http.Request) (*http.Response, error) {
				if r.URL.Path != path || calls >= len(wantAddresses) {
					t.Fatalf("unexpected request %d to %s", calls+1, r.URL.Path)
				}
				var payload orderRequest
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
					t.Fatal(err)
				}
				if payload.ToAddress != wantAddresses[calls] || payload.ClientOrderCode != wantClientCode || !payload.IsNewToAddress || payload.ToDistrictName != "" || payload.ToWardName != recipient.Ward || payload.ToProvinceName != recipient.Province {
					t.Fatalf("unexpected request %d: %+v", calls+1, payload)
				}
				calls++
				if calls == 1 {
					return rawResponse(http.StatusBadRequest, `{"code":400,"code_message":"RECEIVE_WARD_IS_INVALID","data":null}`), nil
				}
				return response(t, http.StatusOK, map[string]any{"order_code": "TEST", "total_fee": 20900, "expected_delivery_time": "2026-12-03T16:59:59+07:00"}), nil
			}))
			var err error
			if path == createOrderPath {
				_, err = client.CreateShipment(context.Background(), carrier.CreateRequest{IdempotencyKey: "test-create", ShipmentID: shipmentID, Recipient: recipient, Parcel: testParcel()})
			} else {
				_, err = client.Quote(context.Background(), carrier.QuoteRequest{Destination: recipient, Parcel: testParcel()})
			}
			if err != nil || calls != 2 {
				t.Fatalf("expected success after one retry, got %d calls and %v", calls, err)
			}
		})
	}
}

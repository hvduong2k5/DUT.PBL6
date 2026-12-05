package shipping

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
)

func TestReadShipmentBindsReferenceAndDecision(t *testing.T) {
	id := uuid.NewString()
	d := validDecision(domain.ReturnCaseApproved)
	valid := ReturnShipment{ID: id, ReturnCaseID: d.CaseID, OrderID: d.OrderID, PackageID: d.PackageID, ReasonCode: d.ReasonCode, CarrierCode: "FAKE", ServiceCode: "STANDARD", Status: "CREATED", FeePayer: "SHOP", Revision: 1, PickupAddress: Address{Name: "private customer", Phone: "private phone"}, FailureCode: "private failure"}
	for _, tc := range []struct {
		name   string
		mutate func(*ReturnShipment)
		reject bool
	}{
		{"created", func(*ReturnShipment) {}, false},
		{"creating", func(v *ReturnShipment) { v.Status = "CREATING" }, false},
		{"creation failed", func(v *ReturnShipment) { v.Status = "CREATION_FAILED" }, false},
		{"wrong shipment", func(v *ReturnShipment) { v.ID = uuid.NewString() }, true},
		{"wrong case", func(v *ReturnShipment) { v.ReturnCaseID = "another" }, true},
		{"wrong order", func(v *ReturnShipment) { v.OrderID = "another" }, true},
		{"wrong package", func(v *ReturnShipment) { v.PackageID = "another" }, true},
		{"wrong reason", func(v *ReturnShipment) { v.ReasonCode = "another" }, true},
		{"wrong carrier", func(v *ReturnShipment) { v.CarrierCode = "GHN" }, true},
		{"wrong service", func(v *ReturnShipment) { v.ServiceCode = "another" }, true},
		{"cod", func(v *ReturnShipment) { v.CODAmountVND = 1 }, true},
		{"customer fee", func(v *ReturnShipment) { v.FeePayer = "CUSTOMER" }, true},
		{"revision", func(v *ReturnShipment) { v.Revision = 0 }, true},
		{"future state", func(v *ReturnShipment) { v.Status = "DELIVERED" }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			value := valid
			tc.mutate(&value)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.URL.Path != createReturnShipmentPath+"/"+id || r.URL.RawQuery != "" || r.Header.Get("Authorization") != "Bearer internal-secret" || r.Header.Get("Idempotency-Key") != "" {
					t.Error("unexpected private read request")
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(value)
			}))
			defer srv.Close()
			client, _ := NewClient(srv.URL, "internal-secret", srv.Client())
			result, err := client.ReadForApprovedDecision(context.Background(), id, d)
			if tc.reject {
				if !errors.Is(err, domain.ErrDependencyUnavailable) {
					t.Fatalf("want unavailable, got %v", err)
				}
				return
			}
			if err != nil || result.ID != id || result.Status != value.Status {
				t.Fatalf("result=%+v err=%v", result, err)
			}
			encoded, _ := json.Marshal(result)
			var fields map[string]any
			_ = json.Unmarshal(encoded, &fields)
			if len(fields) != 3 || strings.Contains(string(encoded), "private") {
				t.Fatalf("provider details leaked: %s", encoded)
			}
		})
	}
}

func TestReadShipmentFailsClosedOnTransportAndInvalidDecision(t *testing.T) {
	id := uuid.NewString()
	d := validDecision(domain.ReturnCaseApproved)
	for _, tc := range []struct {
		name, body, contentType string
		status                  int
	}{
		{"missing", `{"error":{"code":"private"}}`, "application/json", 404},
		{"failure", "private", "application/json", 500},
		{"redirect", "", "application/json", 302},
		{"html", "<html>private</html>", "text/html", 200},
		{"invalid json", "{", "application/json", 200},
		{"null", "null", "application/json", 200},
		{"missing fields", `{}`, "application/json", 200},
		{"oversize", strings.Repeat("x", (1<<20)+1), "application/json", 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", tc.contentType)
				w.Header().Set("Location", "/must-not-follow")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			client, _ := NewClient(srv.URL, "internal-secret", srv.Client())
			_, err := client.ReadForApprovedDecision(context.Background(), id, d)
			if err != domain.ErrDependencyUnavailable {
				t.Fatalf("unsafe error: %v", err)
			}
		})
	}
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls++ }))
	defer srv.Close()
	client, _ := NewClient(srv.URL, "internal-secret", srv.Client())
	for _, bad := range []string{"../other", uuid.Nil.String(), id + "?query=1"} {
		_, _ = client.ReadForApprovedDecision(context.Background(), bad, d)
	}
	d.ReturnRequired = false
	_, _ = client.ReadForApprovedDecision(context.Background(), id, d)
	if calls != 0 {
		t.Fatal("invalid reference/decision contacted provider")
	}
}

func TestReadShipmentRejectsMissingOrNullZeroCOD(t *testing.T) {
	id := uuid.NewString()
	d := validDecision(domain.ReturnCaseApproved)
	for _, nullValue := range []bool{false, true} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			value := map[string]any{"return_shipment_id": id, "return_case_id": d.CaseID, "order_id": d.OrderID, "package_id": d.PackageID, "reason_code": d.ReasonCode, "carrier_code": "FAKE", "service_code": "STANDARD", "status": "CREATED", "revision": 1, "fee_payer": "SHOP"}
			if nullValue {
				value["cod_amount_vnd"] = nil
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(value)
		}))
		client, _ := NewClient(server.URL, "internal-secret", server.Client())
		_, err := client.ReadForApprovedDecision(context.Background(), id, d)
		server.Close()
		if err != domain.ErrDependencyUnavailable {
			t.Fatalf("missing/null COD accepted: %v", err)
		}
	}
}

package transport

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestCareOwnershipUsesPrincipalNotProfileAndHidesForeignOrders(t *testing.T) {
	s := guestService(t)
	ctx := context.Background()
	actor, profile, orderID, operation := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	_, err := s.DB.Exec(ctx, `INSERT INTO checkout_operations(id,scope,principal_id,planned_order_id,status,input_cipher,request_hash) VALUES($1,$2,$3,$4,'ACCEPTED',$5,$6)`, operation, "customer:"+actor, actor, orderID, []byte{1}, strings.Repeat("a", 64))
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.DB.Exec(ctx, `INSERT INTO orders(id,operation_id,order_code,scope,principal_id,customer_id,method,status,stock_status,subtotal,shipping_fee,final_amount,snapshot_cipher,reservation_id,payment_expires_at,provider_reference) VALUES($1,$2,$3,$4,$5,$6,'COD','PENDING_PAYMENT','RESERVED',100,0,100,$7,'care-test',now()+interval '1 hour',$8)`, orderID, operation, "CARE-"+orderID, "customer:"+actor, actor, profile, []byte{1}, "CARE-"+orderID)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ORDER_CARE_CALLER_TOKEN", strings.Repeat("c", 32))
	r := chi.NewRouter()
	registerCareOwnership(r, s)
	call := func(order, principal, token string) (int, map[string]any) {
		req := httptest.NewRequest("POST", "/api/v1/internal/care/order-ownership", strings.NewReader(`{"order_id":"`+order+`","principal_id":"`+principal+`"}`))
		req.Header.Set("Authorization", "Bearer "+token)
		res := httptest.NewRecorder()
		r.ServeHTTP(res, req)
		var out map[string]any
		if err := json.Unmarshal(res.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return res.Code, out
	}
	status, out := call(orderID, actor, strings.Repeat("c", 32))
	if status != 200 || out["owned"] != true || len(out) != 1 {
		t.Fatalf("ownership proof: %d %v", status, out)
	}
	for _, principal := range []string{profile, uuid.NewString()} {
		status, out = call(orderID, principal, strings.Repeat("c", 32))
		if status != 200 || out["owned"] != false {
			t.Fatalf("foreign reference leaked: %d %v", status, out)
		}
	}
	status, out = call(uuid.NewString(), actor, strings.Repeat("c", 32))
	if status != 200 || out["owned"] != false {
		t.Fatalf("missing order differs: %d %v", status, out)
	}
	status, _ = call(orderID, actor, "bad-token")
	if status != 401 {
		t.Fatal(status)
	}
	status, _ = call("not-an-id", actor, strings.Repeat("c", 32))
	if status != 400 {
		t.Fatal(status)
	}
}

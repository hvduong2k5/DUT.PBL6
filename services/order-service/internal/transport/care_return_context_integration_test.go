package transport

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/omamx/order-service/internal/app"
	"github.com/omamx/order-service/internal/careprovider"
	"github.com/omamx/order-service/internal/domain"
	"github.com/omamx/order-service/internal/domain/core"
	common "github.com/omamx/order-service/internal/gen/common/v1"
	shipping "github.com/omamx/order-service/internal/gen/shipping/v2"
	"github.com/omamx/order-service/internal/persistence"
	"google.golang.org/protobuf/proto"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	osexec "os/exec"
	"strings"
	"sync"
	"testing"
	"time"
)

// Synthetic encrypted roots and provider facts, never a real customer/payment.
// Exercises the real HTTP handler, storage integrity loader and packing handoff.
func TestCareReturnContextWithPostgresAndEncryptedProofs(t *testing.T) {
	t.Run("rejection", func(t *testing.T) { exerciseCareReturnContext(t, false) })
	if os.Getenv("ORDER_CARE_CONSUMER_CONTRACT_TEST") == "true" {
		t.Run("approved_manual_refund", func(t *testing.T) { exerciseCareReturnContext(t, true) })
	}
}

func exerciseCareReturnContext(t *testing.T, approve bool) {
	s := guestService(t)
	ctx := context.Background()
	s.Payment = &persistence.Payment{Store: s.GuestStore.Store}
	block, err := aes.NewCipher(bytes.Repeat([]byte{17}, 32))
	if err != nil {
		t.Fatal(err)
	}
	s.AEAD, err = cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := s.DB.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile("../../testdata/order-snapshot.v1.examples.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []struct {
			Snapshot core.SnapshotInput `json:"snapshot"`
		} `json:"cases"`
	}
	if err = json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	input := fixture.Cases[0].Snapshot
	snapshot, err := core.NewSnapshot(input)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	delivered := now.Add(-time.Hour)
	task, shipment, receipt, pkg, connection := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	record := core.StateRecord{SchemaVersion: 1, OrderID: input.OrderID, Owner: input.Owner, State: core.Delivered, Version: 10, DecidedAt: delivered, FirstPaid: true,
		AllocatedAt: input.PlacedAt.Add(time.Second), Allocation: core.AllocationEvidence{OrderID: input.OrderID, AllocationID: uuid.NewString(), ReceiptID: receipt, ReceiverProfileID: *input.Payment.ReceiverProfileID, Amount: input.Money.FinalAmount, Currency: "VND"},
		Reservation: core.ResourceProof{OrderID: input.OrderID, ReservationID: uuid.NewString(), ItemsDigest: input.Provenance.ItemsDigest, WarehouseID: input.WarehouseID, State: "COMMITTED", ResourceVersion: 2, DecisionID: uuid.NewString(), DecisionAt: input.PlacedAt.Add(time.Second), ExpiresAt: input.PlacedAt.Add(time.Hour)},
		Fulfillment: core.FulfillmentRecord{TaskID: task, ShipmentID: shipment, Generation: 1, Seal: "verified-seal", AcceptedAt: input.PlacedAt.Add(time.Minute), SealedAt: input.PlacedAt.Add(2 * time.Minute), ShipmentCreatedAt: input.PlacedAt.Add(3 * time.Minute), DispatchedAt: input.PlacedAt.Add(4 * time.Minute), DeliveredAt: delivered, LastShippingAt: delivered}}
	if _, err = core.Restore(snapshot, record); err != nil {
		t.Fatal(err)
	}
	crypto, err := persistence.NewCipher("test", map[string][]byte{"test": bytes.Repeat([]byte{7}, 32)})
	if err != nil {
		t.Fatal(err)
	}
	snapshotCipher, err := crypto.Seal("snapshot:"+input.OrderID, snapshot.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = json.Marshal(record)
	stateCipher, err := crypto.Seal("state:"+input.OrderID, raw)
	if err != nil {
		t.Fatal(err)
	}
	principal := input.Owner.PrincipalID
	scope := "customer:" + principal
	exec(`INSERT INTO checkout_operations(id,scope,principal_id,planned_order_id,status,input_cipher,request_hash) VALUES($1,$2,$3,$4,'SUCCEEDED','fixture','fixture')`, input.OperationID, scope, principal, input.OrderID)
	exec(`INSERT INTO orders(id,operation_id,order_code,scope,principal_id,customer_id,warehouse_id,method,status,payment_status,stock_status,subtotal,shipping_fee,final_amount,snapshot_cipher,reservation_id,payment_expires_at,
        cohort,owner_kind,snapshot_id,snapshot_schema_version,snapshot_hash,core_state_cipher,version,created_at,updated_at,task_id,shipment_id,seal_code,ready_generation)
        VALUES($1,$2,'CARE-TEST',$3,$4,$5,$6,'VIETQR','DELIVERED','CONFIRMED','COMMITTED',$7,$8,$9,$10,$11,$12,'order-core-1','CUSTOMER',$13,'1.0',$14,$15,10,$16,$17,$18,$19,'verified-seal',1)`,
		input.OrderID, input.OperationID, scope, principal, *input.Owner.CustomerID, input.WarehouseID, input.Money.Subtotal, input.Money.ShippingFee, input.Money.FinalAmount, snapshotCipher, record.Reservation.ReservationID, input.Payment.ExpiresAt, input.SnapshotID, string(snapshot.Hash()), stateCipher, input.PlacedAt, delivered, task, shipment)
	for _, item := range input.Items {
		exec(`INSERT INTO order_items(order_id,sku,quantity,unit_price,line_total,product_name) VALUES($1,$2,$3,$4,$5,$6)`, input.OrderID, item.SKU, item.Quantity, item.UnitPrice, item.LineSubtotal, item.Name)
	}
	exec(`INSERT INTO core_source_evidence(source,event_id,order_id,resource_id,source_version,evidence_hash,evidence_cipher,occurred_at) VALUES('shipping','delivery-fixture',$1,$2,3,'fixture','fixture',$3)`, input.OrderID, shipment, delivered)
	exec(`INSERT INTO core_lifecycle_facts(order_id,delivered_at,source,event_id) VALUES($1,$2,'shipping','delivery-fixture')`, input.OrderID, delivered)
	exec(`INSERT INTO payment_provider_connections(id,provider,merchant_identity,environment,secret_ref) VALUES($1,'SEPAY','fixture','TEST','fixture')`, connection)
	exec(`INSERT INTO payment_receiver_profiles(id,connection_id,bank_account_uuid,config_version,config_cipher,accepting_new_payments) VALUES($1,$2,gen_random_uuid()::text,1,'fixture',true)`, *input.Payment.ReceiverProfileID, connection)
	exec(`INSERT INTO receipts(id,provider,transaction_id,order_id,reference,receiver,amount,currency,payload_hash,status,provider_status,provider_paid_at,connection_id,receiver_profile_id,evidence_cipher,api_observed_at)
        VALUES($1,'SEPAY','fixture',$2,'fixture','fixture',$3,'VND','fixture','ALLOCATED','SUCCEEDED',$4,$5,$6,'fixture',$4)`, receipt, input.OrderID, input.Money.FinalAmount, record.AllocatedAt, connection, *input.Payment.ReceiverProfileID)
	exec(`INSERT INTO allocations(receipt_id,order_id,amount) VALUES($1,$2,$3)`, receipt, input.OrderID, input.Money.FinalAmount)
	request := &shipping.CreateShipmentRequest{OrderId: input.OrderID, PackageId: pkg, SealCode: record.Fulfillment.Seal, ReadyGeneration: 1, ItemsDigest: string(input.Provenance.ItemsDigest), ParcelWeight: &common.Weight{DecimalValue: "1250", Unit: common.WeightUnit_WEIGHT_UNIT_GRAM}, ParcelDimensions: &shipping.ParcelDimensions{LengthCm: 30, WidthCm: 20, HeightCm: 10}}
	packed, _ := proto.Marshal(request)
	encrypted, err := s.Seal(packed)
	if err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO fulfillment_shipping_handoffs(order_id,package_id,task_id,sealed_version,request_hash,request_cipher,shipment_id) VALUES($1,$2,$3,1,$4,$5,$6)`, input.OrderID, pkg, task, domain.Hash(request), encrypted, shipment)
	token := strings.Repeat("c", 32)
	t.Setenv("ORDER_CARE_RETURN_CONTEXT_ENABLED", "true")
	t.Setenv("ORDER_CARE_RETURN_TOKEN", token)
	destinations, _ := json.Marshal(map[string]app.CareReturnAddress{input.WarehouseID: {Name: "Synthetic return warehouse", Phone: "0900000000", Street: "1 Synthetic", Ward: "Synthetic ward", Province: "Synthetic province", CountryCode: "VN"}})
	t.Setenv("ORDER_CARE_RETURN_WAREHOUSES_JSON", string(destinations))
	router := chi.NewRouter()
	registerCareOwnership(router, s)
	t.Run("verified original purchase", func(t *testing.T) {
		serviceToken := strings.Repeat("v", 32)
		t.Setenv("ORDER_CARE_CALLER_TOKEN", serviceToken)
		for _, tc := range []struct {
			principal, token string
			status, count    int
		}{
			{input.Owner.PrincipalID, "", 401, 0},
			{input.Owner.PrincipalID, serviceToken, 200, len(input.Items)},
			{uuid.NewString(), serviceToken, 200, 0},
			{"invalid", serviceToken, 400, 0},
		} {
			body, _ := json.Marshal(map[string]string{"order_id": input.OrderID, "principal_id": tc.principal})
			req := httptest.NewRequest(http.MethodPost, "/api/v1/internal/care/review-lines", bytes.NewReader(body))
			req.Header.Set("Authorization", "Bearer "+tc.token)
			res := httptest.NewRecorder()
			router.ServeHTTP(res, req)
			if res.Code != tc.status || res.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("review proof returned %d", res.Code)
			}
			if tc.status != 200 {
				continue
			}
			var got struct{ Lines []app.ReviewLine }
			dec := json.NewDecoder(res.Body)
			dec.DisallowUnknownFields()
			if dec.Decode(&got) != nil || got.Lines == nil || len(got.Lines) != tc.count {
				t.Fatal("invalid review evidence")
			}
			for i, line := range got.Lines {
				if line.ID != input.Items[i].LineID || line.SKU != input.Items[i].SKU {
					t.Fatal("review proof differs from original purchase")
				}
			}
		}
	})
	// Test-only callback: a Care subprocess serves its real immutable proof
	// endpoint and sends an actual outbox envelope here for verification/application.
	router.Post("/contract-tests/care-holds", func(w http.ResponseWriter, r *http.Request) {
		client, err := careprovider.NewHoldClient(r.Header.Get("X-Care-Contract-Origin"), strings.Repeat("h", 32), false)
		if err != nil {
			w.WriteHeader(400)
			return
		}
		raw, err := io.ReadAll(io.LimitReader(r.Body, (1<<20)+1))
		if err != nil {
			w.WriteHeader(400)
			return
		}
		id, proof, err := client.Verify(r.Context(), raw)
		if err == nil {
			err = s.Payment.Store.ApplyCareReturnHold(r.Context(), id, proof)
		}
		if err != nil {
			w.WriteHeader(503)
			return
		}
		w.WriteHeader(204)
	})
	call := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "/api/v1/internal/orders/"+input.OrderID+"/care-return-context", nil)
		req.Header.Set("X-Internal-Token", token)
		out := httptest.NewRecorder()
		router.ServeHTTP(out, req)
		return out
	}
	out := call()
	if out.Code != 200 {
		t.Fatalf("provider: %d %s", out.Code, out.Body)
	}
	var envelope struct {
		Data app.CareReturnContext `json:"data"`
	}
	if err = json.Unmarshal(out.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.Data.CustomerID != principal || envelope.Data.CustomerID == *input.Owner.CustomerID || envelope.Data.Parcel.WeightGrams != 1250 || envelope.Data.Lines[0].RefundableUnitCeilingMinor != input.Items[0].UnitPrice {
		t.Fatalf("invalid projection %+v", envelope.Data)
	}
	// Shipping-owned handoff can deliver before Order's optional legacy handoff
	// worker records the association. The authenticated root still pins delivery.
	exec(`UPDATE fulfillment_shipping_handoffs SET shipment_id=NULL WHERE order_id=$1`, input.OrderID)
	if out = call(); out.Code != 200 {
		t.Fatal("unnecessary legacy bookkeeping dependency", out.Code)
	}
	exec(`UPDATE fulfillment_shipping_handoffs SET shipment_id=$2 WHERE order_id=$1`, input.OrderID, uuid.NewString())
	if out = call(); out.Code != 503 {
		t.Fatal("conflicting shipment association accepted", out.Code)
	}
	exec(`UPDATE fulfillment_shipping_handoffs SET shipment_id=$2 WHERE order_id=$1`, input.OrderID, shipment)
	// Optional cross-module contract check: the actual Care HTTP adapter and
	// intake validator consume this live Order handler, not a copied response.
	if os.Getenv("ORDER_CARE_CONSUMER_CONTRACT_TEST") == "true" {
		t.Setenv("ORDER_CARE_CALLER_TOKEN", uuid.NewString())
		t.Setenv("ORDER_CARE_RETURN_ADMISSIONS_ENABLED", "true")
		t.Setenv("ORDER_CARE_RETURN_ADMISSION_TOKEN", strings.Repeat("w", 32))
		decisions := make(chan careDecision, 1)
		if approve {
			t.Setenv("CARE_ORDER_CONTRACT_APPROVAL", "true")
			router.Post("/contract-tests/approved-return", func(w http.ResponseWriter, r *http.Request) {
				var d careDecision
				if json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&d) != nil || d.Order != input.OrderID || d.Case == uuid.Nil || d.Currency != "VND" || d.Amount != input.Items[0].LineSubtotal {
					w.WriteHeader(400)
					return
				}
				select {
				case decisions <- d:
					w.WriteHeader(204)
				default:
					w.WriteHeader(409)
				}
			})
		} else {
			t.Setenv("CARE_ORDER_CONTRACT_APPROVAL", "false")
		}
		server := httptest.NewServer(router)
		defer server.Close()
		childCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
		command := osexec.CommandContext(childCtx, "go", "test", "-p", "1", "./internal/returns", "./internal/repository/postgres", "-run", "^TestOrderProviderLive(Contract|PersistenceContract|TicketContract)$", "-count=1", "-timeout=45s")
		command.Dir = "../../../care-service"
		command.Env = append(os.Environ(), "CARE_TEST_DATABASE_URL="+os.Getenv("ORDER_CORE_TEST_DATABASE"), "CARE_ORDER_CONTRACT_TEST_ORIGIN="+server.URL, "CARE_ORDER_CONTRACT_TEST_ORDER="+input.OrderID, "CARE_ORDER_CONTRACT_TEST_OWNER="+principal)
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("Care consumer contract: %v\n%s", err, output)
		}
		var confirmed, pending int
		if err := s.DB.QueryRow(ctx, `SELECT count(*) FILTER(WHERE state='CONFIRMED'),count(*) FILTER(WHERE state='PENDING') FROM core_care_return_admissions WHERE order_id=$1`, input.OrderID).Scan(&confirmed, &pending); err != nil || confirmed != 1 || pending != 0 {
			t.Fatalf("Care admission/proof handshake confirmed=%d pending=%d err=%v", confirmed, pending, err)
		}
		if approve {
			select {
			case decision := <-decisions:
				s.Payment.Connection = connection
				s.Payment.Receiver = *input.Payment.ReceiverProfileID
				exerciseManualReturnRefund(t, s, receipt, decision)
			default:
				t.Fatal("missing approved return")
			}
			return
		}
		exerciseCareCancellationLiveContract(t, s, input.OrderID, principal)
	}
	exec(`UPDATE fulfillment_shipping_handoffs SET request_hash='tampered' WHERE order_id=$1`, input.OrderID)
	if out = call(); out.Code != 503 {
		t.Fatal("tampered packing accepted", out.Code)
	}
	exec(`UPDATE fulfillment_shipping_handoffs SET request_hash=$2 WHERE order_id=$1`, input.OrderID, domain.Hash(request))
	exec(`UPDATE orders SET has_active_case=true WHERE id=$1`, input.OrderID)
	if out = call(); out.Code != 409 {
		t.Fatal("active case accepted", out.Code)
	}
	// Hold projection uses the same authenticated delivered root. Unknown legacy
	// barriers cannot be cleared by a new consumer's first message.
	store := s.Payment.Store
	caseA, caseB := uuid.NewString(), uuid.NewString()
	proof := persistence.CareReturnHold{ContractVersion: "care-return-hold.v1", CaseID: caseA, OrderID: input.OrderID, Revision: 1, Active: true, OccurredAt: now}
	eventID := uuid.NewString()
	if err := store.ApplyCareReturnHold(ctx, eventID, proof); err == nil {
		t.Fatal("untracked legacy barrier overwritten")
	}
	exec(`UPDATE orders SET has_active_case=false WHERE id=$1`, input.OrderID)
	apply := func(id string, p persistence.CareReturnHold) {
		t.Helper()
		if err := store.ApplyCareReturnHold(ctx, id, p); err != nil {
			t.Fatal(err)
		}
	}
	held := func(want bool) {
		t.Helper()
		var active bool
		if err := s.DB.QueryRow(ctx, `SELECT has_active_case FROM orders WHERE id=$1`, input.OrderID).Scan(&active); err != nil || active != want {
			t.Fatalf("hold=%v want=%v err=%v", active, want, err)
		}
	}
	apply(eventID, proof)
	apply(eventID, proof)
	held(true)
	second := proof
	second.CaseID = caseB
	apply(uuid.NewString(), second)
	closed := proof
	closed.Revision = 3
	closed.Active = false
	apply(uuid.NewString(), closed)
	held(true)
	stale := proof
	stale.Revision = 2
	apply(uuid.NewString(), stale)
	held(true)
	second.Revision = 2
	second.Active = false
	apply(uuid.NewString(), second)
	held(false)
	// Same event or exact revision cannot be reinterpreted with different state.
	if err := store.ApplyCareReturnHold(ctx, eventID, second); err == nil {
		t.Fatal("event identity reused")
	}
	closed.Active = true
	if err := store.ApplyCareReturnHold(ctx, uuid.NewString(), closed); err == nil {
		t.Fatal("revision evidence changed")
	}
	held(false)
	parked := []byte(`{"synthetic_private_event":"must not appear in plaintext storage"}`)
	if err := store.ParkCareReturnHold(ctx, 0, 42, parked); err != nil {
		t.Fatal(err)
	}
	if err := store.ParkCareReturnHold(ctx, 0, 42, parked); err != nil {
		t.Fatal(err)
	}
	if err := store.ParkCareReturnHold(ctx, 0, 42, []byte("different")); err == nil {
		t.Fatal("parked position reinterpreted")
	}
	var cipher []byte
	if err := s.DB.QueryRow(ctx, `SELECT payload_cipher FROM core_care_return_hold_failures WHERE partition_id=0 AND offset_id=42`).Scan(&cipher); err != nil || bytes.Equal(cipher, parked) {
		t.Fatal("failure not encrypted", err)
	}
	concurrent := func(a, b persistence.CareReturnHold) {
		t.Helper()
		var wait sync.WaitGroup
		failures := make(chan error, 2)
		for _, p := range []persistence.CareReturnHold{a, b} {
			wait.Add(1)
			go func(p persistence.CareReturnHold) {
				defer wait.Done()
				failures <- store.ApplyCareReturnHold(ctx, uuid.NewString(), p)
			}(p)
		}
		wait.Wait()
		close(failures)
		for err := range failures {
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	a, b := proof, second
	a.Revision = 4
	a.Active = true
	b.Revision = 3
	b.Active = true
	concurrent(a, b)
	held(true)
	a.Revision++
	b.Revision++
	a.Active = false
	b.Active = false
	concurrent(a, b)
	held(false)
	apply(eventID, proof)
	held(false)
	exerciseCareAdmissions(t, s, router, input.OrderID, principal)
}

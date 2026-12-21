// Package order runs only against the isolated QA socket. The fixture mirrors
// the encrypted snapshot and shipping handoff of the Order/Care contract test.
package order

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omamx/order-service/internal/app"
	"github.com/omamx/order-service/internal/domain"
	"github.com/omamx/order-service/internal/domain/core"
	common "github.com/omamx/order-service/internal/gen/common/v1"
	shipping "github.com/omamx/order-service/internal/gen/shipping/v2"
	"github.com/omamx/order-service/internal/persistence"
	"github.com/omamx/order-service/internal/transport"
	"github.com/omamx/order-service/migrations"
	"google.golang.org/protobuf/proto"
	"net"
	"net/http"
	"os"
	"time"
)

type Order struct {
	ID, Code  string
	Items     []core.SnapshotItem
	Delivered time.Time
}
type Store struct {
	s                 *app.Service
	Owner             uuid.UUID
	Warehouse, Origin string
	Orders            []Order
}

func Open(ctx context.Context, secret string) (*Store, error) {
	db, e := pgxpool.New(ctx, "postgres://admin@/qa_order?host=/dbsocket&sslmode=disable")
	if e != nil {
		return nil, e
	}
	if e = migrations.Apply(ctx, db); e != nil {
		return nil, e
	}
	if len(secret) < 32 {
		return nil, fmt.Errorf("missing QA seed key")
	}
	key := func(scope string) []byte { v := sha256.Sum256([]byte(scope + secret)); return v[:] }
	crypto, e := persistence.NewCipher("qa", map[string][]byte{"qa": key("snapshot")})
	if e != nil {
		return nil, e
	}
	store, e := persistence.NewStore(db, crypto, key("store"))
	if e != nil {
		return nil, e
	}
	block, e := aes.NewCipher(key("packing"))
	if e != nil {
		return nil, e
	}
	aead, e := cipher.NewGCM(block)
	if e != nil {
		return nil, e
	}
	raw, e := os.ReadFile("snapshot.json")
	if e != nil {
		return nil, e
	}
	var f struct {
		Cases []struct{ Snapshot core.SnapshotInput }
	}
	if e = json.Unmarshal(raw, &f); e != nil || len(f.Cases) == 0 {
		return nil, fmt.Errorf("invalid fixture")
	}
	input := f.Cases[0].Snapshot
	id := func(name string) string {
		return uuid.NewSHA1(uuid.NameSpaceURL, []byte("qa/after-sales/"+name)).String()
	}
	s := &app.Service{DB: db, AEAD: aead, Payment: &persistence.Payment{Store: store, Connection: id("connection"), Receiver: *input.Payment.ReceiverProfileID}}
	out := &Store{s: s, Owner: uuid.MustParse(input.Owner.PrincipalID), Warehouse: input.WarehouseID}
	for i := 1; i <= 18; i++ {
		code := fmt.Sprintf("QA-%03d", i)
		input.OrderID = id(code)
		input.OperationID = id("checkout" + code)
		input.SnapshotID = id("snapshot" + code)
		var exists bool
		if e = db.QueryRow(ctx, "SELECT EXISTS(SELECT FROM orders WHERE id=$1)", input.OrderID).Scan(&exists); e != nil {
			return nil, e
		}
		if !exists {
			if e = seed(ctx, s, crypto, input, code, i == 1); e != nil {
				return nil, e
			}
		}
		o := Order{ID: input.OrderID, Code: code, Items: input.Items}
		if e = db.QueryRow(ctx, "SELECT delivered_at FROM core_lifecycle_facts WHERE order_id=$1", o.ID).Scan(&o.Delivered); e != nil {
			return nil, e
		}
		out.Orders = append(out.Orders, o)
	}
	destinations, _ := json.Marshal(map[string]app.CareReturnAddress{input.WarehouseID: {Name: "Kho QA", Phone: "0900000000", Street: "1 Synthetic", Ward: "Synthetic ward", Province: "Synthetic province", CountryCode: "VN"}})
	os.Setenv("ORDER_CARE_RETURN_WAREHOUSES_JSON", string(destinations))
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		return nil, e
	}
	out.Origin = "http://" + ln.Addr().String()
	server := http.Server{Handler: transport.Handler(s), ReadHeaderTimeout: 5 * time.Second}
	go server.Serve(ln)
	return out, nil
}
func seed(ctx context.Context, s *app.Service, crypto *persistence.Cipher, input core.SnapshotInput, code string, first bool) error {
	snapshot, err := core.NewSnapshot(input)
	if err != nil {
		return err
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var failed error
	exec := func(q string, args ...any) {
		if failed == nil {
			_, failed = tx.Exec(ctx, q, args...)
		}
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	delivered := now.Add(-time.Hour)
	task, shipment, receipt, pkg, connection := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), s.Payment.Connection
	record := core.StateRecord{SchemaVersion: 1, OrderID: input.OrderID, Owner: input.Owner, State: core.Delivered, Version: 10, DecidedAt: delivered, FirstPaid: true,
		AllocatedAt: input.PlacedAt.Add(time.Second), Allocation: core.AllocationEvidence{OrderID: input.OrderID, AllocationID: uuid.NewString(), ReceiptID: receipt, ReceiverProfileID: *input.Payment.ReceiverProfileID, Amount: input.Money.FinalAmount, Currency: "VND"},
		Reservation: core.ResourceProof{OrderID: input.OrderID, ReservationID: uuid.NewString(), ItemsDigest: input.Provenance.ItemsDigest, WarehouseID: input.WarehouseID, State: "COMMITTED", ResourceVersion: 2, DecisionID: uuid.NewString(), DecisionAt: input.PlacedAt.Add(time.Second), ExpiresAt: input.PlacedAt.Add(time.Hour)},
		Fulfillment: core.FulfillmentRecord{TaskID: task, ShipmentID: shipment, Generation: 1, Seal: "verified-seal", AcceptedAt: input.PlacedAt.Add(time.Minute), SealedAt: input.PlacedAt.Add(2 * time.Minute), ShipmentCreatedAt: input.PlacedAt.Add(3 * time.Minute), DispatchedAt: input.PlacedAt.Add(4 * time.Minute), DeliveredAt: delivered, LastShippingAt: delivered}}
	if _, err = core.Restore(snapshot, record); err != nil {
		return err
	}

	snapshotCipher, err := crypto.Seal("snapshot:"+input.OrderID, snapshot.Bytes())
	if err != nil {
		return err
	}
	raw, _ := json.Marshal(record)
	stateCipher, err := crypto.Seal("state:"+input.OrderID, raw)
	if err != nil {
		return err
	}
	principal := input.Owner.PrincipalID
	scope := "customer:" + principal
	exec(`INSERT INTO checkout_operations(id,scope,principal_id,planned_order_id,status,input_cipher,request_hash) VALUES($1,$2,$3,$4,'SUCCEEDED','fixture','fixture')`, input.OperationID, scope, principal, input.OrderID)
	exec(`INSERT INTO orders(id,operation_id,order_code,scope,principal_id,customer_id,warehouse_id,method,status,payment_status,stock_status,subtotal,shipping_fee,final_amount,snapshot_cipher,reservation_id,payment_expires_at,
        cohort,owner_kind,snapshot_id,snapshot_schema_version,snapshot_hash,core_state_cipher,version,created_at,updated_at,task_id,shipment_id,seal_code,ready_generation)
        VALUES($1,$2,$20,$3,$4,$5,$6,'VIETQR','DELIVERED','CONFIRMED','COMMITTED',$7,$8,$9,$10,$11,$12,'order-core-1','CUSTOMER',$13,'1.0',$14,$15,10,$16,$17,$18,$19,'verified-seal',1)`,
		input.OrderID, input.OperationID, scope, principal, *input.Owner.CustomerID, input.WarehouseID, input.Money.Subtotal, input.Money.ShippingFee, input.Money.FinalAmount, snapshotCipher, record.Reservation.ReservationID, input.Payment.ExpiresAt, input.SnapshotID, string(snapshot.Hash()), stateCipher, input.PlacedAt, delivered, task, shipment, code)
	for _, item := range input.Items {
		exec(`INSERT INTO order_items(order_id,sku,quantity,unit_price,line_total,product_name) VALUES($1,$2,$3,$4,$5,$6)`, input.OrderID, item.SKU, item.Quantity, item.UnitPrice, item.LineSubtotal, item.Name)
	}
	exec(`INSERT INTO core_source_evidence(source,event_id,order_id,resource_id,source_version,evidence_hash,evidence_cipher,occurred_at) VALUES('shipping','delivery-'||$1::uuid::text,$1,$2,3,'fixture','fixture',$3)`, input.OrderID, shipment, delivered)
	exec(`INSERT INTO core_lifecycle_facts(order_id,delivered_at,source,event_id) VALUES($1,$2,'shipping','delivery-'||$1::uuid::text)`, input.OrderID, delivered)
	if first {
		exec(`INSERT INTO payment_provider_connections(id,provider,merchant_identity,environment,secret_ref) VALUES($1,'SEPAY','fixture','TEST','fixture')`, connection)
		exec(`INSERT INTO payment_receiver_profiles(id,connection_id,bank_account_uuid,config_version,config_cipher,accepting_new_payments) VALUES($1,$2,gen_random_uuid()::text,1,'fixture',true)`, *input.Payment.ReceiverProfileID, connection)
	}
	exec(`INSERT INTO receipts(id,provider,transaction_id,order_id,reference,receiver,amount,currency,payload_hash,status,provider_status,provider_paid_at,connection_id,receiver_profile_id,evidence_cipher,api_observed_at)
        VALUES($1,'SEPAY',$1::uuid::text,$2,$1::uuid::text,'fixture',$3,'VND','fixture','ALLOCATED','SUCCEEDED',$4,$5,$6,'fixture',$4)`, receipt, input.OrderID, input.Money.FinalAmount, record.AllocatedAt, connection, *input.Payment.ReceiverProfileID)
	exec(`INSERT INTO allocations(receipt_id,order_id,amount) VALUES($1,$2,$3)`, receipt, input.OrderID, input.Money.FinalAmount)
	request := &shipping.CreateShipmentRequest{OrderId: input.OrderID, PackageId: pkg, SealCode: record.Fulfillment.Seal, ReadyGeneration: 1, ItemsDigest: string(input.Provenance.ItemsDigest), ParcelWeight: &common.Weight{DecimalValue: "1250", Unit: common.WeightUnit_WEIGHT_UNIT_GRAM}, ParcelDimensions: &shipping.ParcelDimensions{LengthCm: 30, WidthCm: 20, HeightCm: 10}}
	packed, _ := proto.Marshal(request)
	encrypted, err := s.Seal(packed)
	if err != nil {
		return err
	}
	exec(`INSERT INTO fulfillment_shipping_handoffs(order_id,package_id,task_id,sealed_version,request_hash,request_cipher,shipment_id) VALUES($1,$2,$3,1,$4,$5,$6)`, input.OrderID, pkg, task, domain.Hash(request), encrypted, shipment)

	if failed != nil {
		return failed
	}
	return tx.Commit(ctx)
}

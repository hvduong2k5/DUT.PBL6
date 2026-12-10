package persistence

import (
	"testing"

	"github.com/google/uuid"
	"github.com/omamx/order-service/internal/domain"
	"github.com/omamx/order-service/internal/domain/core"
)

func TestVerifiedShipmentBindsPackedOrderAndHandoff(t *testing.T) {
	for _, shipment := range []string{
		"02aefafc-4ef8-445a-96e0-f93c366e22c3", // COD QA shipment
		"6dfb4426-3e92-4971-8d70-4ecfbb55801e", // VietQR QA shipment
	} {
		t.Run(shipment, func(t *testing.T) {
			h := database(t, false)
			_, placement := prepared(t, h, 1)
			order, err := h.store.Place(h.ctx, placement)
			if err != nil {
				t.Fatal(err)
			}
			packageID, task := uuid.NewString(), uuid.NewString()
			const seal = "QA-SEAL"
			if _, err = h.db.Exec(h.ctx, "UPDATE orders SET ready_authorized=true,ready_generation=1 WHERE id=$1", order.ID()); err != nil {
				t.Fatal(err)
			}
			for i, kind := range []string{"PACKING_ACCEPTED", "PACKING_SEALED"} {
				event := domain.Event{ID: uuid.NewString(), OrderID: order.ID(), Source: "fulfillment",
					ResourceID: task, Version: int64(i + 1), Generation: 1, Type: kind}
				if i == 1 {
					event.Seal = seal
				}
				proof := SourceEvidence{Order: event.OrderID, Resource: task, Source: event.Source, Kind: kind,
					Version: event.Version, Generation: event.Generation, Seal: event.Seal, Occurred: order.Record().DecidedAt}
				if result, err := h.store.ApplySource(h.ctx, event, proof); err != nil || result != "APPLIED" {
					t.Fatalf("%s = %s, %v", kind, result, err)
				}
			}
			if _, err = h.db.Exec(h.ctx, `
				INSERT INTO fulfillment_shipping_handoffs(order_id,package_id,task_id,sealed_version,request_hash,request_cipher)
				VALUES ($1,$2,$3,2,'fixture','fixture')`, order.ID(), packageID, task); err != nil {
				t.Fatal(err)
			}
			event := domain.Event{ID: uuid.NewString(), OrderID: order.ID(), Source: "shipping",
				ResourceID: shipment, Version: 2, Generation: 1, Type: "SHIPMENT_CREATED", Seal: seal}
			proof := SourceEvidence{Order: event.OrderID, Resource: shipment, Package: uuid.NewString(), Source: event.Source,
				Kind: event.Type, Version: 2, Generation: 1, Seal: seal, Occurred: order.Record().DecidedAt}
			if result, err := h.store.ApplySource(h.ctx, event, proof); err != nil || result != "REJECTED" {
				t.Fatalf("wrong package = %s, %v", result, err)
			}
			if n := h.count(t, `SELECT count(*) FROM orders o JOIN fulfillment_shipping_handoffs h ON o.id=h.order_id
				WHERE o.id=$1 AND o.shipment_id IS NULL AND h.shipment_id IS NULL`, order.ID()); n != 1 {
				t.Fatal("wrong package associated with the order")
			}
			event.ID = uuid.NewString()
			proof.Package = packageID
			for i := 0; i < 2; i++ {
				if result, err := h.store.ApplySource(h.ctx, event, proof); err != nil || result != "APPLIED" {
					t.Fatalf("creation attempt %d = %s, %v", i+1, result, err)
				}
			}
			loaded, err := h.store.LoadOrder(h.ctx, order.ID(), ownerScope(order.Owner()))
			if err != nil || loaded.State() != core.Packed || loaded.Record().Fulfillment.ShipmentID != shipment {
				t.Fatalf("order has no verified shipment: %v", err)
			}
			if n := h.count(t, `SELECT count(*) FROM fulfillment_shipping_handoffs WHERE order_id=$1 AND shipment_id=$2`, order.ID(), shipment); n != 1 {
				t.Fatal("handoff has no verified shipment")
			}
			if n := h.count(t, `SELECT count(*) FROM order_history WHERE order_id=$1 AND reason='SHIPMENT_CREATED'`, order.ID()); n != 1 {
				t.Fatal("shipment creation history is missing or duplicated")
			}

			// Simulate the projection left by an older Order instance during rollout.
			if _, err = h.db.Exec(h.ctx, "UPDATE fulfillment_shipping_handoffs SET shipment_id=NULL WHERE order_id=$1", order.ID()); err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 2; i++ {
				if err := h.store.ReconcileShipmentHandoffs(h.ctx); err != nil {
					t.Fatal(err)
				}
			}
			if n := h.count(t, `SELECT count(*) FROM fulfillment_shipping_handoffs WHERE order_id=$1 AND shipment_id=$2`, order.ID(), shipment); n != 1 {
				t.Fatal("reconciliation did not restore the verified shipment")
			}
		})
	}
}

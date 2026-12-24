//go:build shippingdrill

package persistence

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/omamx/order-service/internal/domain"
	"github.com/omamx/order-service/internal/domain/core"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fixtureCartCleanup struct{}

func (fixtureCartCleanup) Cleanup(context.Context, string, string, int64) (string, error) {
	return "SKIPPED_CHANGED", nil
}

func TestPlacedOrderKafkaReplay(t *testing.T) {
	h := database(t, false)
	_, input := prepared(t, h, 1)
	order, err := h.store.Place(h.ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	id := order.ID()
	var schema string
	if err = h.db.QueryRow(h.ctx, "SELECT current_schema()").Scan(&schema); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(os.Getenv("GITHUB_WORKSPACE"), "services")
	run := func(bin, dir, name string) {
		cmd := exec.Command(filepath.Join(os.Getenv("RUNNER_TEMP"), bin+".test"), "-test.v", "-test.run=^"+name+"$", "-test.timeout=120s")
		cmd.Dir = filepath.Join(root, dir)
		cmd.Env = append(os.Environ(), "DRILL_PLACED_ORDER="+id, "DRILL_ORDER_SCHEMA="+schema)
		log, err := cmd.CombinedOutput()
		t.Log(string(log))
		if err != nil || !strings.Contains(string(log), "--- PASS: "+name+" ") {
			t.Fatalf("%s failed: %v", name, err)
		}
	}
	rt := CheckoutRuntime{Store: h.store}
	for i := 0; i < 2; i++ {
		worked, e := rt.WorkFollowup(h.ctx, fixtureCartCleanup{})
		if e != nil || !worked {
			t.Fatal("expected COD follow-up", i, e)
		}
	}
	if h.count(t, "SELECT count(*) FROM orders WHERE id=$1 AND ready_authorized AND ready_generation=1", id) != 1 {
		t.Fatal("not authorized for fulfillment")
	}
	run("order-revision", "order-service/internal/app", "TestPublishOrderReady")
	run("packing", "fulfillment-service/tests", "TestMediaBindingAndRequiredEvidence")
	raw, err := os.ReadFile(filepath.Join(root, "fulfillment-service/tests/results/packing-event.json"))
	if err != nil {
		t.Fatal(err)
	}
	var packing struct {
		Data struct {
			Order      string    `json:"order_id"`
			Package    string    `json:"package_id"`
			Task       string    `json:"task_id"`
			Seal       string    `json:"seal_code"`
			Version    int64     `json:"resource_version"`
			Generation int64     `json:"ready_generation"`
			PackedAt   time.Time `json:"packed_at"`
		} `json:"data"`
	}
	if err = json.Unmarshal(raw, &packing); err != nil {
		t.Fatal(err)
	}
	f := packing.Data
	if f.Order != id || f.Generation != 1 || f.Version < 2 || f.Package == "" || f.Seal == "" {
		t.Fatal("mismatched Fulfillment packing proof")
	}
	for _, kind := range []string{"PACKING_ACCEPTED", "PACKING_SEALED"} {
		e := domain.Event{ID: uuid.NewString(), OrderID: id, ResourceID: f.Task, Source: "fulfillment", Generation: 1, Version: 1, Type: kind}
		at := order.Record().DecidedAt
		if kind == "PACKING_SEALED" {
			e.Version = f.Version
			e.Seal = f.Seal
			at = f.PackedAt
		}
		proof := SourceEvidence{Order: id, Resource: f.Task, Source: e.Source, Kind: e.Type, Generation: 1, Version: e.Version, Seal: e.Seal, Occurred: at}
		if result, err := h.store.ApplySource(h.ctx, e, proof); err != nil || result != "APPLIED" {
			t.Fatal(kind, result, err)
		}
	}
	if _, err = h.db.Exec(h.ctx, "INSERT INTO fulfillment_shipping_handoffs(order_id,package_id,task_id,sealed_version,request_hash,request_cipher) VALUES ($1,$2,$3,$4,'fixture','fixture')", id, f.Package, f.Task, f.Version); err != nil {
		t.Fatal(err)
	}
	before, err := h.store.LoadOrder(h.ctx, id, ownerScope(order.Owner()))
	if err != nil || before.State() != core.Packed {
		t.Fatal("expected packed order", err)
	}
	run("order-snapshot", "shipping-service/internal/worker", "TestOrderSnapshotTLS")
	verify := func() {
		loaded, err := h.store.LoadOrder(h.ctx, id, ownerScope(order.Owner()))
		if err != nil || loaded.State() != core.Packed || loaded.Version() != before.Version()+1 {
			t.Fatal("unexpected state or duplicate version", err)
		}
		shipment := loaded.Record().Fulfillment.ShipmentID
		if shipment == "" || h.count(t, "SELECT count(*) FROM fulfillment_shipping_handoffs WHERE order_id=$1 AND shipment_id=$2 AND package_id=$3", id, shipment, f.Package) != 1 {
			t.Fatal("wrong handoff")
		}
		if h.count(t, "SELECT count(*) FROM order_history WHERE order_id=$1 AND reason='SHIPMENT_CREATED'", id) != 1 || h.count(t, "SELECT count(*) FROM inbox WHERE order_id=$1 AND source='core:shipping' AND status='APPLIED'", id) != 1 {
			t.Fatal("unexpected history or inbox count")
		}
	}
	verify()
	if _, err = h.db.Exec(h.ctx, "UPDATE fulfillment_shipping_handoffs SET shipment_id=NULL WHERE order_id=$1", id); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err = h.store.ReconcileShipmentHandoffs(h.ctx); err != nil {
			t.Fatal(err)
		}
		verify()
	}
	t.Log("PASS one order version increment, one applied inbox, one shipment history and two successful reconciliations")
}

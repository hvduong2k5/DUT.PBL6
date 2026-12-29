package core

import (
	"errors"
	"github.com/google/uuid"
	"reflect"
	"testing"
	"time"
)

func TestFulfillmentProofChainAndCompletion(t *testing.T) {
	a, stock := allocated(t)
	var e error
	a, e = a.ConfirmPaid(contextFor(a, stock.ExpiresAt), stock)
	if e != nil {
		t.Fatal(e)
	}
	at := a.Record().DecidedAt.Add(time.Second)
	task, shipment := uuid.NewString(), uuid.NewString()
	for _, step := range []struct {
		kind, resource, seal string
		version              int64
	}{{"PACKING_ACCEPTED", task, "", 1}, {"PACKING_SEALED", task, "test-seal", 2}, {"SHIPMENT_CREATED", shipment, "", 1}, {"SHIPMENT_DISPATCHED", shipment, "", 2}, {"SHIPMENT_DELIVERED", shipment, "", 3}} {
		before := a.Record()
		bad := FulfillmentProof{OrderID: uuid.NewString(), ResourceID: step.resource, Kind: step.kind, Version: step.version, Generation: 1, At: at, Seal: step.seal}
		if _, e = a.ApplyFulfillment(contextFor(a, at), bad); !errors.Is(e, ErrProof) || !reflect.DeepEqual(a.Record(), before) {
			t.Fatal("foreign proof mutated root", e)
		}
		proof := bad
		proof.OrderID = a.ID()
		a, e = a.ApplyFulfillment(contextFor(a, at), proof)
		if e != nil {
			t.Fatal(step.kind, e)
		}
		if _, e = Restore(a.Snapshot(), a.Record()); e != nil {
			t.Fatal("restore", step.kind, e)
		}
		at = at.Add(time.Second)
	}
	eligibility := CompletionEligibility{State: Delivered, OrderID: a.ID(), CareOrderID: a.ID(), CareDecisionID: uuid.NewString(), CareAllowed: true, SettlementVerified: true, DeliveredAt: a.Record().Fulfillment.DeliveredAt, WindowEndsAt: a.Record().Fulfillment.DeliveredAt.Add(7 * 24 * time.Hour)}
	eligibility.At = eligibility.WindowEndsAt
	blocked, e := a.Block(contextFor(a, at), HoldBlock)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = blocked.Complete(contextFor(blocked, eligibility.At), eligibility); !errors.Is(e, ErrBlocked) {
		t.Fatal("hold bypass", e)
	}
	eligibility.DeliveredAt = eligibility.DeliveredAt.Add(-time.Second)
	if _, e = a.Complete(contextFor(a, eligibility.At), eligibility); !errors.Is(e, ErrProof) {
		t.Fatal("delivery timestamp changed", e)
	}
	eligibility.DeliveredAt = a.Record().Fulfillment.DeliveredAt
	done, e := a.Complete(contextFor(a, eligibility.At), eligibility)
	if e != nil || done.State() != Completed {
		t.Fatal(done.State(), e)
	}
	if _, e = Restore(done.Snapshot(), done.Record()); e != nil {
		t.Fatal(e)
	}
}
func TestCODCollectionRequiresDeliveredShipmentAndExactAmount(t *testing.T) {
	a, _ := placed(t, 1)
	at := a.Record().DecidedAt.Add(time.Second)
	task, shipment, statement := uuid.NewString(), uuid.NewString(), uuid.NewString()
	amount := a.Snapshot().Data().Money.FinalAmount
	if _, err := a.SettleCOD(contextFor(a, at), shipment, statement, amount); !errors.Is(err, ErrState) {
		t.Fatal("premature settlement", err)
	}
	for _, step := range []struct {
		kind, resource, seal string
		version              int64
	}{
		{"PACKING_ACCEPTED", task, "", 1}, {"PACKING_SEALED", task, "QA-test", 2}, {"SHIPMENT_CREATED", shipment, "", 1}, {"SHIPMENT_DISPATCHED", shipment, "", 2}, {"SHIPMENT_DELIVERED", shipment, "", 3},
	} {
		var err error
		a, err = a.ApplyFulfillment(contextFor(a, at), FulfillmentProof{OrderID: a.ID(), ResourceID: step.resource, Kind: step.kind, Version: step.version, Generation: 1, At: at, Seal: step.seal})
		if err != nil {
			t.Fatal(step.kind, err)
		}
		at = at.Add(time.Second)
	}
	if _, err := a.SettleCOD(contextFor(a, at), shipment, statement, amount-1); !errors.Is(err, ErrProof) {
		t.Fatal("wrong amount", err)
	}
	if _, err := a.SettleCOD(contextFor(a, at), uuid.NewString(), statement, amount); !errors.Is(err, ErrProof) {
		t.Fatal("wrong shipment", err)
	}
	next, err := a.SettleCOD(contextFor(a, at), shipment, statement, amount)
	if err != nil || next.Record().Fulfillment.CODStatementID != statement || next.HasMilestone(FirstPaid) || next.State() != Delivered {
		t.Fatal("settlement", err)
	}
	if _, err = Restore(next.Snapshot(), next.Record()); err != nil {
		t.Fatal(err)
	}
	if _, err = next.SettleCOD(contextFor(next, at), shipment, uuid.NewString(), amount); !errors.Is(err, ErrState) {
		t.Fatal("duplicate", err)
	}
}

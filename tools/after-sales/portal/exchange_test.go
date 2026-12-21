package main

import (
	"dut-pbl6/inventory-service/qa-aftersales"
	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/returns"
	"testing"
)

func TestExchangeManifestIsDerivedFromApprovedCaseLines(t *testing.T) {
	first, second := uuid.New(), uuid.New()
	v := view{Exchange: true, Case: returns.Case{Decision: &returns.Decision{ReturnRequired: true},
		Lines: []returns.CaseLine{{ID: first, SKU: "A", RequestedQuantity: 2}, {ID: second, SKU: "B", RequestedQuantity: 1}}},
		Approved: map[uuid.UUID]int{first: 1, second: 0}, inspection: warehouse.State{Next: "approve", Inspection: uuid.NewString()}}
	items, e := manifest(v)
	if e != nil || len(items) != 1 || items["A"] != 1 {
		t.Fatal("substituted or over-issued SKU")
	}
	v.Approved[first] = 3
	if _, e = manifest(v); e == nil {
		t.Fatal("approved quantity exceeds request")
	}
	v.Approved[first] = 1
	v.inspection.Next = "hold"
	if _, e = manifest(v); e == nil {
		t.Fatal("undetermined examination was released")
	}
	v.inspection.Next = "approve"
	v.Exchange = false
	if _, e = manifest(v); e == nil {
		t.Fatal("refund packed as replacement")
	}
}

func TestExchangeSeparation(t *testing.T) {
	v := view{Exchange: true, Next: "decide", Stage: steps["decide"], Session: session{Role: "exception"}}
	if v.Can("waive") {
		t.Fatal("cannot waive exchange receipt")
	}
	for _, stage := range []string{"pack", "dispatch", "confirm", "exchanged"} {
		v.Next = stage
		v.Stage = steps[stage]
		for role := range roles {
			v.Session.Role = role
			if v.Can("approve") || v.Can("verify") || v.Can("claim") {
				t.Fatal("finance on exchange")
			}
			if v.Can("confirm") != (role == "buyer" && stage == "confirm") {
				t.Fatal("customer confirmation scope")
			}
			if v.Can("dispatch") != (role == "warehouse" && stage == "dispatch") {
				t.Fatal("dispatch scope")
			}
		}
	}
}

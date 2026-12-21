package main

import (
	"context"
	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/returns"
	"net/url"
	"testing"
)

func TestRoleMatrix(t *testing.T) {
	owners := map[string]string{"pack": "warehouse", "dispatch": "warehouse", "confirm": "buyer", "create": "buyer", "more": "buyer", "review": "care", "close": "care", "pickup": "care", "reject": "lead", "allow": "lead", "waive": "exception", "receive": "warehouse", "intact": "warehouse", "damaged": "warehouse", "uncertain": "warehouse", "approve": "approver", "accept": "accounting", "claim": "accounting", "start": "accounting", "issue": "control", "attach": "accounting", "verify": "control"}
	for name, stage := range steps {
		for _, action := range stage.Actions {
			for role := range roles {
				v := view{Session: session{Role: role}, Stage: stage, Next: name}
				want := owners[action] == role || action == "ask" && ((role == "lead" && name == "decide") || (role == "care" && name == "review"))
				if v.Can(action) != want || labels[action] == "" {
					t.Errorf("stage %s role %s action %s", name, role, action)
				}
			}
		}
	}
}
func TestInvalidApprovalFailsBeforePersistence(t *testing.T) {
	id := uuid.New()
	v := view{Session: session{Role: "lead"}, Stage: steps["decide"], Case: returns.Case{Lines: []returns.CaseLine{{ID: id, RequestedQuantity: 2, RefundableUnitCeiling: 75000}}}}
	for _, q := range []string{"", "-1", "3", "0", "1.5"} {
		f := url.Values{"key": {uuid.NewString()}, "action": {"allow"}, "note": {"QA"}, id.String(): {q}}
		if e := new(app).act(context.Background(), v, f); e != invalid {
			t.Errorf("quantity %q", q)
		}
	}
}
func TestFormatting(t *testing.T) {
	if money(150000) != "150.000 ₫" {
		t.Fatal("currency")
	}
}

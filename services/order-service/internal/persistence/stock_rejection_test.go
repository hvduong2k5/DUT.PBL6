package persistence

import (
	"testing"

	"github.com/omamx/order-service/internal/domain/core"
)

func TestInsufficientStockTerminatesCheckoutWithoutOrder(t *testing.T) {
	h := database(t, true)
	a := acceptWorkable(t, h)
	runtime := CheckoutRuntime{Store: h.store, Source: &fakeCheckoutSource{}, Inventory: &fakeCheckoutInventory{reserveErr: core.ErrInsufficientStock}}
	for i := 0; i < 2; i++ {
		if worked, err := runtime.Work(h.ctx); err != nil || !worked {
			t.Fatalf("stage %d worked=%v err=%v", i, worked, err)
		}
	}
	var status, code, guard, workflow string
	var orders int
	if err := h.db.QueryRow(h.ctx, `SELECT c.status,c.error_code,g.state,w.state,(SELECT count(*) FROM orders WHERE operation_id=c.id) FROM checkout_operations c JOIN checkout_submission_guards g ON g.operation_id=c.id JOIN workflows w ON w.aggregate_id=c.id AND w.kind='CHECKOUT' WHERE c.id=$1`, a.OperationID).Scan(&status, &code, &guard, &workflow, &orders); err != nil {
		t.Fatal(err)
	}
	if status != "FAILED" || code != "INSUFFICIENT_STOCK" || guard != "RELEASED" || workflow != "COMPLETED" || orders != 0 {
		t.Fatalf("status=%s code=%s guard=%s workflow=%s orders=%d", status, code, guard, workflow, orders)
	}
	if worked, err := runtime.Work(h.ctx); err != nil || worked {
		t.Fatalf("terminal rejection must not retry: worked=%v err=%v", worked, err)
	}
}

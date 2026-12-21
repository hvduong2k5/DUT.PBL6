package main

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/order-service/qa-aftersales"
)

// Order owns the payment commit. Recover missing Care projections after a
// crash or lost response without issuing another payment command.
func (a *app) reconcile() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		for _, o := range a.orders.Orders {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			var pending bool
			err := a.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM return_cases WHERE order_id=$1 AND status IN ('IN_FULFILLMENT','APPROVED','PARTIALLY_APPROVED'))`, o.ID).Scan(&pending)
			if err == nil && pending {
				err = a.sync(ctx, o)
			}
			cancel()
			if err != nil {
				report("reconcile", err)
			}
		}
		<-ticker.C
	}
}

func (a *app) sync(ctx context.Context, o order.Order) error {
	v := view{Order: o, Approved: map[uuid.UUID]int{}}
	next, e := a.next(ctx, &v)
	if e == nil && v.Case.Decision != nil && !v.inspection.Received.IsZero() {
		e = a.projectGoods(ctx, v)
	}
	if e != nil || next != "done" || v.Case.Status == domain.ReturnCaseCompleted {
		return e
	}
	receipt, refund, ok := v.payment.Settlement()
	if !ok {
		return invalid
	}
	c := v.Case
	d := c.Decision
	tx, e := a.db.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	var status domain.ReturnCaseStatus
	var version int
	e = tx.QueryRow(ctx, `SELECT c.status,c.version FROM return_cases c JOIN return_decisions d ON d.return_case_id=c.id
WHERE c.id=$1 AND c.customer_id=$2 AND c.order_id=$3 AND d.id=$4 AND d.approved_total_minor=$5 AND d.currency='VND'
FOR UPDATE OF c`, c.ID, a.orders.Owner, o.ID, d.ID, v.Total).Scan(&status, &version)
	if e != nil {
		return e
	}
	if status == domain.ReturnCaseCompleted {
		return nil
	}
	if version != c.Version || status != c.Status {
		return invalid
	}
	if d.ReturnRequired {
		x := v.inspection
		if x.Inspection == "" || x.Received.IsZero() || x.Examined.Before(x.Received) || x.Next != "approve" {
			return invalid
		}
		var inspected bool
		err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM returned_goods_tracking WHERE return_case_id=$1 AND return_decision_id=$2 AND reverse_shipment_id=$3 AND inspection_id=$4 AND status='INSPECTED' AND disposition='QUARANTINE')`, c.ID, d.ID, c.ReverseShipmentID, x.Inspection).Scan(&inspected)
		if err != nil {
			return err
		}
		if !inspected {
			return invalid
		}
	}
	id := uuid.New()
	// This row records a verified external settlement, not an instruction to pay.
	_, e = tx.Exec(ctx, `INSERT INTO refund_obligations(id,return_case_id,return_decision_id,order_id,original_payment_reference,method,status,approved_amount_minor,authoritative_ceiling_minor,currency,executor_reference,completed_at)
VALUES($1,$2,$3,$4,$5,'ORIGINAL_PAYMENT','SUCCEEDED',$6,$7,'VND',$8,now())`, id, c.ID, d.ID, o.ID, receipt, v.Total, d.AuthoritativeCeiling, refund)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO refund_status_history(id,refund_obligation_id,to_status,event_id,reason) VALUES($1,$2,'SUCCEEDED',$3,'Order verified manual refund settlement')`, uuid.New(), id, "refund:"+refund)
	if e != nil {
		return e
	}
	move := func(to domain.ReturnCaseStatus) error {
		if !status.CanTransitionTo(to) {
			return invalid
		}
		_, err := tx.Exec(ctx, `INSERT INTO return_status_history(id,return_case_id,from_status,to_status,actor_id,reason,created_at) VALUES($1,$2,$3,$4,$5,'Order verified manual refund settlement',clock_timestamp())`, uuid.New(), c.ID, status, to, actorID("projection"))
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE return_cases SET status=$1,version=version+1,updated_at=clock_timestamp() WHERE id=$2`, to, c.ID)
		status = to
		return err
	}
	if !d.ReturnRequired && status != domain.ReturnCaseInFulfillment {
		if e = move(domain.ReturnCaseInFulfillment); e != nil {
			return e
		}
	}
	if e = move(domain.ReturnCaseCompleted); e != nil {
		return e
	}
	return tx.Commit(ctx)
}

// Reflect only the retained Inventory facts. An undetermined examination
// remains in quarantine and never authorizes a payment.
func (a *app) projectGoods(ctx context.Context, v view) error {
	x, c := v.inspection, v.Case
	if x.Inspection == "" {
		_, e := a.db.Exec(ctx, `UPDATE returned_goods_tracking SET status='RECEIVED',received_at=$1,updated_at=now(),version=version+1
WHERE return_case_id=$2 AND return_decision_id=$3 AND reverse_shipment_id=$4 AND inspection_id IS NULL AND received_at IS NULL`, x.Received, c.ID, c.Decision.ID, c.ReverseShipmentID)
		return e
	}
	if x.Examined.Before(x.Received) {
		return invalid
	}
	_, e := a.db.Exec(ctx, `UPDATE returned_goods_tracking SET status='INSPECTED',disposition='QUARANTINE',inspection_id=$1,received_at=$2,inspected_at=$3,updated_at=now(),version=version+1
WHERE return_case_id=$4 AND return_decision_id=$5 AND reverse_shipment_id=$6 AND inspection_id IS NULL`, x.Inspection, x.Received, x.Examined, c.ID, c.Decision.ID, c.ReverseShipmentID)
	return e
}

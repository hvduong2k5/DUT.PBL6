package persistence

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/omamx/order-service/internal/domain/core"
)

// ImportFakeCOD is called only by the offline QA statement importer. A delivery
// notification alone is never enough to recognize collection.
func (s *Store) ImportFakeCOD(ctx context.Context, order, customer, shipment, statement string, amount int64) error {
	if !validID(order) || !validID(customer) || !validID(shipment) || !validID(statement) || amount <= 0 {
		return ErrInput
	}
	return s.runner.Do(ctx, func(tx pgx.Tx) error {
		var scope string
		var now time.Time
		err := tx.QueryRow(ctx, `SELECT scope,clock_timestamp() FROM orders
			WHERE id=$1 AND customer_id=$2 AND shipment_id=$3 AND cohort=$4 AND method='COD'
			AND seal_code LIKE 'QA-%' AND status='DELIVERED' AND NOT operational_hold AND NOT has_active_case
			AND NOT EXISTS(SELECT 1 FROM core_care_return_admissions WHERE order_id=$1 AND state='PENDING')
			AND NOT EXISTS(SELECT 1 FROM refunds WHERE order_id=$1 AND budget_held)
			FOR UPDATE`, order, customer, shipment, Cohort).Scan(&scope, &now)
		if err != nil {
			return err
		}
		a, err := s.loadOrder(ctx, tx, order, scope)
		if err != nil {
			return err
		}
		if a.Snapshot().Data().Shipping.CarrierCode != "FAKE" {
			return ErrForbidden
		}
		if id := a.Record().Fulfillment.CODStatementID; id != "" {
			if id == statement && a.Snapshot().Data().Money.FinalAmount == amount {
				return nil
			}
			return ErrConflict
		}
		next, err := a.SettleCOD(core.DecisionContext{ExpectedVersion: a.Version(), At: now}, shipment, statement, amount)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO core_cod_settlements(order_id,shipment_id,statement_id,amount_vnd,source,recorded_at)
			VALUES($1,$2,$3,$4,'FAKE',$5)`, order, shipment, statement, amount, now); err != nil {
			return err
		}
		return s.savePaymentRoot(ctx, tx, a, next, "CONFIRMED", "FAKE_COD_SETTLEMENT")
	})
}

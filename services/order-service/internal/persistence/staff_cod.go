package persistence

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/omamx/order-service/internal/domain"
	"github.com/omamx/order-service/internal/domain/core"
	"regexp"
	"time"
)

type CODRow struct {
	Order     string     `json:"order_id"`
	Code      string     `json:"order_code"`
	Shipment  string     `json:"shipment_id"`
	Amount    int64      `json:"amount_vnd"`
	Version   int64      `json:"version"`
	Delivered time.Time  `json:"delivered_at"`
	State     string     `json:"state"`
	Reference *string    `json:"reference,omitempty"`
	Recorded  *time.Time `json:"recorded_at,omitempty"`
}
type CODCommand struct {
	Order     string `json:"order_id"`
	Shipment  string `json:"shipment_id"`
	Amount    int64  `json:"amount_vnd"`
	Version   int64  `json:"expected_version"`
	Reference string `json:"reference"`
}

const codBlocked = `(o.operational_hold OR o.has_active_case OR o.stock_status <> 'COMMITTED'
 OR EXISTS (SELECT FROM core_care_return_admissions a WHERE a.order_id=o.id AND a.state='PENDING')
 OR EXISTS (SELECT FROM refunds r WHERE r.order_id=o.id AND (r.budget_held OR r.status='SUCCEEDED')))`

func (p *Payment) ListCOD(ctx context.Context, actor PaymentActor, page int) ([]CODRow, bool, error) {
	if !actor.allows(p, "payment.reconciliation.read", false) {
		return nil, false, ErrForbidden
	}
	if page < 1 || page > 10000 {
		return nil, false, ErrInput
	}
	rows, e := p.Store.db.Query(ctx, `SELECT o.id,o.order_code,o.shipment_id,o.final_amount,o.version,f.delivered_at,
 CASE WHEN s.order_id IS NOT NULL THEN 'CONFIRMED' WHEN `+codBlocked+` OR o.status <> 'DELIVERED' OR o.payment_status <> 'UNPAID' THEN 'BLOCKED' ELSE 'PENDING' END,
 s.reference,s.recorded_at FROM orders o JOIN core_lifecycle_facts f ON f.order_id=o.id
 LEFT JOIN core_cod_settlements s ON s.order_id=o.id
 WHERE o.cohort=$1 AND o.method='COD' AND o.status IN ('DELIVERED','COMPLETED')
 AND o.shipment_id IS NOT NULL AND f.delivered_at IS NOT NULL AND o.final_amount>0
 ORDER BY (s.order_id IS NOT NULL),f.delivered_at DESC,o.id LIMIT 101 OFFSET $2`, Cohort, (page-1)*100)
	if e != nil {
		return nil, false, e
	}
	defer rows.Close()
	items := make([]CODRow, 0)
	for rows.Next() {
		var r CODRow
		if err := rows.Scan(&r.Order, &r.Code, &r.Shipment, &r.Amount, &r.Version, &r.Delivered, &r.State, &r.Reference, &r.Recorded); err != nil {
			return nil, false, err
		}
		items = append(items, r)
	}
	if e = rows.Err(); e != nil {
		return nil, false, e
	}
	if len(items) > 100 {
		return items[:100], true, nil
	}
	return items, false, nil
}

var codReference = regexp.MustCompile("^[A-Z0-9][A-Z0-9._/-]{3,63}$")

func (p *Payment) SettleCOD(ctx context.Context, actor PaymentActor, c CODCommand, key string, sandbox bool) (bool, error) {
	if !actor.allows(p, "payment.reconciliation.read", false) || !actor.allows(p, "payment.reconciliation.manage", true) {
		return false, ErrForbidden
	}
	if !validID(c.Order) || !validID(c.Shipment) || !validID(key) || c.Version < 1 || c.Amount < 1 || !codReference.MatchString(c.Reference) {
		return false, ErrInput
	}
	replay := false
	conflict := domain.E("COD_SETTLEMENT_CONFLICT", 409)
	err := p.Store.runner.Do(ctx, func(tx pgx.Tx) error {
		var scope string
		var blocked, eligible, qa bool
		var now time.Time
		err := tx.QueryRow(ctx, `SELECT o.scope,`+codBlocked+`,o.status='DELIVERED' AND o.payment_status='UNPAID',
 COALESCE(o.seal_code LIKE 'QA-%',false),clock_timestamp() FROM orders o
 WHERE o.id=$1 AND o.method='COD' AND o.cohort=$2 FOR UPDATE`, c.Order, Cohort).Scan(&scope, &blocked, &eligible, &qa, &now)
		if err != nil {
			return err
		}
		a, err := p.Store.loadOrder(ctx, tx, c.Order, scope)
		if err != nil {
			return err
		}
		d := a.Snapshot().Data()
		if (sandbox && (!qa || d.Shipping.CarrierCode != "FAKE")) || (!sandbox && d.Shipping.CarrierCode == "FAKE") {
			return ErrForbidden
		}
		if a.Record().Fulfillment.CODStatementID != "" {
			if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM core_cod_settlements WHERE order_id=$1 AND statement_id=$2 AND recorded_by=$3 AND shipment_id=$4 AND amount_vnd=$5 AND reference=$6 AND expected_version=$7)`, c.Order, key, actor.ID, c.Shipment, c.Amount, c.Reference, c.Version).Scan(&replay); err != nil {
				return err
			}
			if !replay {
				return conflict
			}
			return nil
		}
		if blocked || !eligible || a.Version() != c.Version || a.Record().Fulfillment.ShipmentID != c.Shipment {
			return conflict
		}
		if d.Money.FinalAmount != c.Amount {
			return domain.E("COD_AMOUNT_MISMATCH", 422)
		}
		next, err := a.SettleCOD(core.DecisionContext{ExpectedVersion: c.Version, At: now}, c.Shipment, key, c.Amount)
		if err != nil {
			return conflict
		}
		_, err = tx.Exec(ctx, `INSERT INTO core_cod_settlements(order_id,shipment_id,statement_id,amount_vnd,source,recorded_at,reference,recorded_by,expected_version)
 VALUES($1,$2,$3,$4,'STAFF',$5,$6,$7,$8)`, c.Order, c.Shipment, key, c.Amount, now, c.Reference, actor.ID, c.Version)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return conflict
		}
		if err != nil {
			return err
		}
		if err = p.Store.savePaymentRoot(ctx, tx, a, next, "CONFIRMED", "COD_SETTLEMENT"); err != nil {
			return err
		}
		return p.Store.audit(ctx, tx, c.Order, actor.ID, "COD_STATEMENT_RECORDED", map[string]any{"statement_id": key, "amount_vnd": c.Amount})
	})
	return replay, err
}

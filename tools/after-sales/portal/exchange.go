package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/omamx/care-service/internal/returns"
)

// The QA database owns this isolated dispatch ledger. Returned goods stay
// quarantined. Only supplies dedicated to this demo may be issued.
func (a *app) initExchange(ctx context.Context) error {
	_, e := a.db.Exec(ctx, `
CREATE TABLE IF NOT EXISTS qa_order_choices(
 order_id text PRIMARY KEY,kind text NOT NULL CHECK(kind IN ('refund','exchange')),
 command_key text NOT NULL UNIQUE, request_hash bytea NOT NULL);
CREATE TABLE IF NOT EXISTS qa_replacement_stock(
 sku text PRIMARY KEY,available int NOT NULL CHECK(available>=0));
CREATE TABLE IF NOT EXISTS qa_replacement_events(
 case_id uuid NOT NULL REFERENCES return_cases(id), decision_id uuid NOT NULL REFERENCES return_decisions(id),
 action text NOT NULL CHECK(action IN ('pack','dispatch','confirm')), actor uuid NOT NULL,
 command_key uuid NOT NULL UNIQUE,manifest jsonb NOT NULL, tracking text UNIQUE,
 reason text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),PRIMARY KEY(case_id,action),
 CHECK((action='dispatch')=(tracking IS NOT NULL)));
`)
	if e != nil {
		return e
	}
	for _, item := range a.orders.Orders[0].Items {
		if _, e = a.db.Exec(ctx, "INSERT INTO qa_replacement_stock VALUES($1,60) ON CONFLICT DO NOTHING", item.SKU); e != nil {
			return e
		}
	}
	return nil
}

// Keep the disposition bound to the original idempotency key even if the
// admission response is lost. A refund retry cannot turn into an exchange.
func (a *app) saveChoice(ctx context.Context, v view, in *returns.CreateInput, kind string) error {
	if kind == "" {
		kind = "refund"
	}
	if kind != "exchange" && kind != "refund" {
		return invalid
	}
	raw, _ := json.Marshal([]any{in.ActorID, in.OrderID, kind, in.ReasonCode, in.CustomerNote, in.Lines})
	hash := sha256.Sum256(raw)
	e := a.db.QueryRow(ctx, `INSERT INTO qa_order_choices AS q VALUES($1,$2,$3,$4)
 ON CONFLICT(order_id) DO UPDATE SET kind=q.kind WHERE q.request_hash=excluded.request_hash
 RETURNING command_key`, v.Order.ID, kind, in.IdempotencyKey, hash[:]).Scan(&in.IdempotencyKey)
	return e
}
func (a *app) readChoice(ctx context.Context, v *view) error {
	return a.db.QueryRow(ctx, `SELECT EXISTS(SELECT FROM qa_order_choices WHERE order_id=$1 AND kind='exchange'),
 COALESCE((SELECT tracking FROM qa_replacement_events WHERE case_id=$2 AND action='dispatch'),'')`, v.Order.ID, v.Case.ID).Scan(&v.Exchange, &v.Tracking)
}
func (a *app) exchangeStage(ctx context.Context, v *view) (string, error) {
	var packed, shipped bool
	e := a.db.QueryRow(ctx, `SELECT count(*) FILTER(WHERE action='pack')=1,count(*) FILTER(WHERE action='dispatch')=1 FROM qa_replacement_events WHERE case_id=$1 AND decision_id=$2`, v.Case.ID, v.Case.Decision.ID).Scan(&packed, &shipped)
	if e != nil {
		return "", e
	}
	if shipped && packed {
		return "confirm", nil
	}
	if packed {
		return "dispatch", nil
	}
	if shipped {
		return "", invalid
	}
	return "pack", nil
}

func manifest(v view) (map[string]int, error) {
	if !v.Exchange || v.Case.Decision == nil || !v.Case.Decision.ReturnRequired || v.inspection.Next != "approve" || v.inspection.Inspection == "" {
		return nil, invalid
	}
	items := map[string]int{}
	for _, l := range v.Case.Lines {
		q, ok := v.Approved[l.ID]
		if !ok || l.SKU == "" || q < 0 || q > l.RequestedQuantity {
			return nil, invalid
		}
		if q > 0 {
			items[l.SKU] += q
		}
	}
	if len(items) == 0 {
		return nil, invalid
	}
	return items, nil
}
func (a *app) replace(ctx context.Context, v view, action, key, note string) error {
	items, e := manifest(v)
	if e != nil {
		return e
	}
	raw, e := json.Marshal(items)
	if e != nil {
		return e
	}
	tx, e := a.db.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	c, d := v.Case, v.Case.Decision
	var version int
	e = tx.QueryRow(ctx, `SELECT c.version FROM return_cases c JOIN return_decisions d ON d.return_case_id=c.id
 JOIN qa_order_choices q ON q.order_id=c.order_id AND q.kind='exchange'
 WHERE c.id=$1 AND d.id=$2 AND c.status='IN_FULFILLMENT' AND c.customer_id=$3
 AND NOT EXISTS(SELECT FROM refund_obligations WHERE return_case_id=c.id) FOR UPDATE OF c`, c.ID, d.ID, a.orders.Owner).Scan(&version)
	if e != nil {
		return e
	}
	if version != c.Version {
		return invalid
	}
	var tracking *string
	switch action {
	case "pack":
		for sku, q := range items {
			tag, e := tx.Exec(ctx, "UPDATE qa_replacement_stock SET available=available-$2 WHERE sku=$1 AND available>=$2", sku, q)
			if e != nil {
				return e
			}
			if tag.RowsAffected() != 1 {
				return errors.New("insufficient replacement stock")
			}
		}
	case "dispatch", "confirm":
		previous := "pack"
		if action == "dispatch" {
			s := "QA-" + uuid.NewString()
			tracking = &s
		} else {
			previous = "dispatch"
			if v.Session.Actor != a.orders.Owner {
				return denied
			}
		}
		var matches bool
		e = tx.QueryRow(ctx, `SELECT manifest=$1::jsonb FROM qa_replacement_events WHERE case_id=$2 AND decision_id=$3 AND action=$4`, string(raw), c.ID, d.ID, previous).Scan(&matches)
		if e != nil || !matches {
			return invalid
		}
	default:
		return invalid
	}
	_, e = tx.Exec(ctx, `INSERT INTO qa_replacement_events(case_id,decision_id,action,actor,command_key,manifest,tracking,reason)VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, c.ID, d.ID, action, v.Session.Actor, key, string(raw), tracking, note)
	if e != nil {
		return e
	}
	if action == "confirm" {
		at := time.Now().UTC()
		_, e = tx.Exec(ctx, `INSERT INTO return_status_history(id,return_case_id,from_status,to_status,actor_id,reason,created_at)
 VALUES($1,$2,'IN_FULFILLMENT','COMPLETED',$3,'Customer confirmed replacement delivery',$4)`, uuid.New(), c.ID, v.Session.Actor, at)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `UPDATE return_cases SET status='COMPLETED',version=version+1,updated_at=$2 WHERE id=$1`, c.ID, at)
		if e != nil {
			return e
		}
	}
	return tx.Commit(ctx)
}

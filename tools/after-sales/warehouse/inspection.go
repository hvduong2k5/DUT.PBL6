package warehouse

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"time"

	ri "dut-pbl6/inventory-service/internal/returninspection"
	"dut-pbl6/inventory-service/migrations"
	"github.com/google/uuid"
	_ "github.com/lib/pq"
)

type Store struct {
	s         ri.Store
	warehouse string
}

func Open(ctx context.Context, warehouse string) (Store, error) {
	db, e := sql.Open("postgres", "host=/dbsocket dbname=qa_inventory user=admin sslmode=disable")
	if e != nil {
		return Store{}, e
	}
	db.SetMaxOpenConns(5)
	return Store{ri.Store{DB: db}, warehouse}, migrations.Apply(ctx, db)
}

type State struct {
	Next, Inspection, Result string
	Received, Examined       time.Time
}

func (w Store) Step(ctx context.Context, raw []byte, actor, action, key, note string) (State, error) {
	r, e := ri.Decode(raw)
	if e != nil {
		return State{}, e
	}
	reg, e := w.s.Read(ctx, r.CaseID, r.DecisionID)
	if errors.Is(e, ri.ErrNotFound) {
		if action == "" {
			return State{Next: "receive"}, nil
		}
		if action != "receive" {
			return State{}, ri.ErrConflict
		}
		reg, _, e = w.s.Register(ctx, r, "care-"+r.DecisionID)
	}
	if e != nil {
		return State{}, e
	}
	if reg.ScopeHash != fmt.Sprintf("%x", sha256.Sum256(raw)) {
		return State{}, ri.ErrConflict
	}
	trace := uuid.NewString()
	g, e := w.s.GoodsRead(ctx, reg.ID, w.warehouse, actor, trace)
	if e != nil {
		return State{}, e
	}
	if g.Receipt == nil {
		if action == "" {
			return State{Next: "receive"}, nil
		}
		if action != "receive" {
			return State{}, ri.ErrConflict
		}
		c := ri.GoodsCommand{ScopeHash: reg.ScopeHash, Reason: note}
		for _, l := range r.Lines {
			c.Lines = append(c.Lines, ri.GoodsLine{CaseLineID: l.CaseLineID, Quantity: l.Quantity})
		}
		_, _, e = w.s.GoodsReceive(ctx, reg.ID, w.warehouse, actor, key, trace, c)
		return State{}, e
	}
	x, e := w.s.ReadExamination(ctx, reg.ID, w.warehouse, actor, trace)
	if e != nil {
		return State{}, e
	}
	if x == nil {
		if action == "" {
			return State{Next: "inspect", Received: g.Receipt.ReceivedAt}, nil
		}
		c := ri.ExaminationCommand{ScopeHash: reg.ScopeHash, ReceiptID: g.Receipt.ID, Reason: note}
		for _, l := range g.Receipt.Lines {
			item := ri.ExaminationLine{CaseLineID: l.CaseLineID}
			switch action {
			case "intact":
				item.Intact = l.Quantity
			case "damaged":
				item.Damaged = l.Quantity
			case "uncertain":
				item.Undetermined = l.Quantity
			default:
				return State{}, ri.ErrInvalid
			}
			c.Lines = append(c.Lines, item)
		}
		_, _, e = w.s.RecordExamination(ctx, reg.ID, w.warehouse, actor, key, trace, c)
		return State{}, e
	}
	if action != "" || x.ReceiptID != g.Receipt.ID || x.ScopeHash != reg.ScopeHash || len(x.Lines) != len(r.Lines) {
		return State{}, ri.ErrConflict
	}
	// Never release the entire approved amount for a partial physical receipt.
	approved := make(map[string]int32, len(r.Lines))
	for _, l := range r.Lines {
		approved[l.CaseLineID] = l.Quantity
	}
	for _, l := range g.Receipt.Lines {
		if l.Quantity <= 0 || approved[l.CaseLineID] != l.Quantity {
			return State{}, ri.ErrConflict
		}
		delete(approved, l.CaseLineID)
	}
	if len(approved) != 0 {
		return State{}, ri.ErrConflict
	}
	if x.Disposition != "QUARANTINE" || x.Status != "RECORDED_PENDING_DISPOSITION" {
		return State{}, ri.ErrConflict
	}
	st := State{Next: "approve", Received: g.Receipt.ReceivedAt, Examined: x.RecordedAt, Inspection: x.ID, Result: "Nguyên vẹn"}
	for _, line := range x.Lines {
		if line.Undetermined > 0 {
			st.Next, st.Result = "hold", "Chưa xác định"
			return st, nil
		}
		if line.Damaged > 0 {
			st.Result = "Hư hỏng"
		}
	}
	return st, nil
}

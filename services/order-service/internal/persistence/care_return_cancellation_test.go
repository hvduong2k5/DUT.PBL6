package persistence

import (
	"errors"
	"github.com/google/uuid"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func cancellationFixture(t *testing.T) (*harness, CareReturnCancellation) {
	t.Helper()
	h := database(t, false)
	a, p := prepared(t, h, 0)
	if _, err := h.store.Place(h.ctx, p); err != nil {
		t.Fatal(err)
	}
	var owner string
	if err := h.db.QueryRow(h.ctx, `SELECT principal_id::text FROM orders WHERE id=$1`, a.PlannedOrderID).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	return h, CareReturnCancellation{ContractVersion: "care-return-intake-cancellation.v1", CaseID: uuid.NewString(), OrderID: a.PlannedOrderID, CustomerID: owner, IdempotencyHash: strings.Repeat("a", 64), RequestHash: strings.Repeat("b", 64), CancelledAt: time.Now().UTC().Add(-time.Second).Truncate(time.Microsecond)}
}

func insertCancellationAdmission(t *testing.T, h *harness, p CareReturnCancellation) {
	t.Helper()
	if _, err := h.db.Exec(h.ctx, `INSERT INTO core_care_return_admissions(case_id,order_id,customer_id,idempotency_hash,request_hash) VALUES($1,$2,$3,$4,$5);`, p.CaseID, p.OrderID, p.CustomerID, p.IdempotencyHash, p.RequestHash); err != nil {
		t.Fatal(err)
	}
	if _, err := h.db.Exec(h.ctx, `UPDATE orders SET has_active_case=true WHERE id=$1`, p.OrderID); err != nil {
		t.Fatal(err)
	}
}

func TestCareCancellationReleasesOnlyExactPendingAdmission(t *testing.T) {
	h, p := cancellationFixture(t)
	insertCancellationAdmission(t, h, p)
	other := p
	other.CaseID = uuid.NewString()
	other.IdempotencyHash = strings.Repeat("c", 64)
	insertCancellationAdmission(t, h, other)
	if err := h.store.ApplyCareReturnCancellation(h.ctx, p); err != nil {
		t.Fatal(err)
	}
	var active bool
	var state string
	if err := h.db.QueryRow(h.ctx, `SELECT has_active_case FROM orders WHERE id=$1`, p.OrderID).Scan(&active); err != nil || !active {
		t.Fatal("unrelated admission lost", active, err)
	}
	if err := h.db.QueryRow(h.ctx, `SELECT state FROM core_care_return_admissions WHERE case_id=$1`, p.CaseID).Scan(&state); err != nil || state != "CANCELLED" {
		t.Fatal(state, err)
	}
	if err := h.store.ApplyCareReturnCancellation(h.ctx, p); err != nil {
		t.Fatal("stable replay failed", err)
	}
	if err := h.store.ApplyCareReturnCancellation(h.ctx, other); err != nil {
		t.Fatal(err)
	}
	if err := h.db.QueryRow(h.ctx, `SELECT has_active_case FROM orders WHERE id=$1`, p.OrderID).Scan(&active); err != nil || active {
		t.Fatal("exact cancellation did not release", active, err)
	}
	for _, sql := range []string{`DELETE FROM core_care_return_cancellations`, `TRUNCATE core_care_return_cancellations`, `UPDATE core_care_return_cancellations SET request_hash=repeat('f',64)`, `UPDATE core_care_return_admissions SET state='PENDING' WHERE state='CANCELLED'`} {
		if _, err := h.db.Exec(h.ctx, sql); err == nil {
			t.Fatal("terminal evidence modified", sql)
		}
	}
	changed := p
	changed.RequestHash = strings.Repeat("d", 64)
	if err := h.store.ApplyCareReturnCancellation(h.ctx, changed); !errors.Is(err, ErrConflict) {
		t.Fatal("changed proof replay accepted", err)
	}
	if err := h.store.ApplyCareReturnHold(h.ctx, uuid.NewString(), CareReturnHold{ContractVersion: "care-return-hold.v1", CaseID: p.CaseID, OrderID: p.OrderID, Revision: 1, Active: true, OccurredAt: time.Now().Add(-time.Second)}); !errors.Is(err, ErrIntegrity) {
		t.Fatal("cancelled case resurrected", err)
	}
	down, err := os.ReadFile("../../migrations/000017_care_return_cancellations.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	conn, err := h.db.Acquire(h.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err = conn.Exec(h.ctx, string(down)); err == nil {
		t.Fatal("rollback erased retained cancellation")
	}
	if _, err = conn.Exec(h.ctx, "ROLLBACK"); err != nil {
		t.Fatal(err)
	}
}

func TestCareCancellationProtectsLegacyConfirmedAndUnrelatedCaseHolds(t *testing.T) {
	for _, kind := range []string{"legacy", "confirmed", "other-case"} {
		t.Run(kind, func(t *testing.T) {
			h, p := cancellationFixture(t)
			if _, err := h.db.Exec(h.ctx, `UPDATE orders SET has_active_case=true WHERE id=$1`, p.OrderID); err != nil {
				t.Fatal(err)
			}
			if kind == "confirmed" {
				insertCancellationAdmission(t, h, p)
				if _, err := h.db.Exec(h.ctx, `UPDATE core_care_return_admissions SET state='CONFIRMED' WHERE case_id=$1`, p.CaseID); err != nil {
					t.Fatal(err)
				}
			}
			if kind == "other-case" {
				if _, err := h.db.Exec(h.ctx, `INSERT INTO core_care_return_holds(case_id,order_id,revision,active,proof_hash,occurred_at) VALUES($1,$2,1,true,$3,clock_timestamp())`, uuid.NewString(), p.OrderID, strings.Repeat("e", 64)); err != nil {
					t.Fatal(err)
				}
			}
			err := h.store.ApplyCareReturnCancellation(h.ctx, p)
			if kind == "other-case" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil {
				t.Fatal("unsafe release accepted", kind)
			}
			var active bool
			if err = h.db.QueryRow(h.ctx, `SELECT has_active_case FROM orders WHERE id=$1`, p.OrderID).Scan(&active); err != nil || !active {
				t.Fatal("hold lost", kind, err)
			}
		})
	}
}

func TestCareCancellationBeforeAdmissionAndConcurrentReplay(t *testing.T) {
	h, p := cancellationFixture(t)
	var wg sync.WaitGroup
	errs := make(chan error, 4)
	for range 4 {
		wg.Add(1)
		go func() { defer wg.Done(); errs <- h.store.ApplyCareReturnCancellation(h.ctx, p) }()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if n := h.count(t, `SELECT count(*) FROM core_care_return_cancellations`); n != 1 {
		t.Fatal("duplicate tombstone", n)
	}
	if _, err := h.db.Exec(h.ctx, `INSERT INTO core_care_return_admissions(case_id,order_id,customer_id,idempotency_hash,request_hash) VALUES($1,$2,$3,$4,$5)`, p.CaseID, p.OrderID, p.CustomerID, p.IdempotencyHash, p.RequestHash); err == nil {
		t.Fatal("late admission accepted")
	}
}

func TestCareCancellationRollbackOnDerivedBarrierFailure(t *testing.T) {
	h, p := cancellationFixture(t)
	insertCancellationAdmission(t, h, p)
	if _, err := h.db.Exec(h.ctx, `CREATE FUNCTION fail_cancellation_barrier() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected failure'; END $$; CREATE TRIGGER fail_cancellation_barrier BEFORE UPDATE ON orders FOR EACH ROW EXECUTE FUNCTION fail_cancellation_barrier()`); err != nil {
		t.Fatal(err)
	}
	if err := h.store.ApplyCareReturnCancellation(h.ctx, p); err == nil {
		t.Fatal("injected failure accepted")
	}
	if n := h.count(t, `SELECT count(*) FROM core_care_return_cancellations`); n != 0 {
		t.Fatal("failed cancellation retained tombstone")
	}
	var state string
	if err := h.db.QueryRow(h.ctx, `SELECT state FROM core_care_return_admissions WHERE case_id=$1`, p.CaseID).Scan(&state); err != nil || state != "PENDING" {
		t.Fatal("failed cancellation changed admission", state, err)
	}
}

func TestCareCancellationUpgradePreservesPendingAdmission(t *testing.T) {
	h, p := cancellationFixture(t)
	down, err := os.ReadFile("../../migrations/000017_care_return_cancellations.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = h.db.Exec(h.ctx, string(down)); err != nil {
		t.Fatal(err)
	}
	insertCancellationAdmission(t, h, p)
	up, err := os.ReadFile("../../migrations/000017_care_return_cancellations.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = h.db.Exec(h.ctx, string(up)); err != nil {
		t.Fatal(err)
	}
	if err = h.store.ApplyCareReturnCancellation(h.ctx, p); err != nil {
		t.Fatal("upgraded admission could not reconcile", err)
	}
}

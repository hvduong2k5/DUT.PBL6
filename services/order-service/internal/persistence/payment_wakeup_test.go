package persistence

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/omamx/order-service/internal/sepay"
)

func TestVietQRPlacementWakesIdleSync(t *testing.T) {
	for _, mode := range []string{"idle", "retry", "leased", "already-due"} {
		t.Run(mode, func(t *testing.T) {
			h := database(t, false)
			_, place := prepared(t, h, 2)
			p := &Payment{Store: h.store, Egress: "fixture-egress", Secret: strings.Repeat("s", 32), KeyVersion: "test", Bootstrap: time.Now().Add(-5 * time.Minute)}
			var raw []byte
			if err := h.db.QueryRow(h.ctx, "SELECT id,connection_id,config_cipher FROM payment_receiver_profiles").Scan(&p.Receiver, &p.Connection, &raw); err != nil {
				t.Fatal(err)
			}
			plain, err := h.store.cipher.Open("receiver:"+p.Receiver, raw)
			if err != nil {
				t.Fatal(err)
			}
			var receiver sepay.Receiver
			if err = json.Unmarshal(plain, &receiver); err != nil {
				t.Fatal(err)
			}
			if err = p.Onboard(h.ctx, receiver); err != nil {
				t.Fatal(err)
			}
			key := "sepay:sync:" + p.Receiver + ":FAST"
			if _, err = h.db.Exec(h.ctx, "UPDATE jobs SET run_after=clock_timestamp()+interval '5 minutes' WHERE kind='PAYMENT_SYNC' AND key<>$1", key); err != nil {
				t.Fatal(err)
			}
			reader := &pages{rows: [][]json.RawMessage{{}}}
			if worked, e := p.WorkSync(h.ctx, reader); e != nil || !worked || reader.calls != 1 {
				t.Fatal("initial scan", worked, e)
			}
			if h.count(t, "SELECT count(*) FROM jobs WHERE key=$1 AND status='RETRY_WAIT' AND run_after>clock_timestamp()+interval '50 seconds'", key) != 1 {
				t.Fatal("expected idle schedule")
			}
			if _, err = h.db.Exec(h.ctx, "UPDATE payment_sync_checkpoints SET last_scanned_end=clock_timestamp()-interval '58 seconds' WHERE stream='FAST'"); err != nil {
				t.Fatal(err)
			}
			if _, err = h.db.Exec(h.ctx, "UPDATE jobs SET run_after=clock_timestamp()+interval '3 seconds' WHERE key=$1", key); err != nil {
				t.Fatal(err)
			}
			switch mode {
			case "retry":
				_, err = h.db.Exec(h.ctx, "UPDATE jobs SET error_code='SYNC_RETRY',run_after=clock_timestamp()+interval '1 minute' WHERE key=$1", key)
			case "leased", "already-due":
				_, err = h.db.Exec(h.ctx, "UPDATE jobs SET run_after=clock_timestamp()-interval '1 second' WHERE key=$1", key)
				if err == nil && mode == "leased" {
					_, err = p.claim(h.ctx, "PAYMENT_SYNC")
				}
			}
			if err != nil {
				t.Fatal(err)
			}
			snapshot := func() string {
				var value string
				if e := h.db.QueryRow(h.ctx, "SELECT concat_ws('|',status,run_after,lease_owner,lease_epoch,lease_until,error_code) FROM jobs WHERE key=$1", key).Scan(&value); e != nil {
					t.Fatal(e)
				}
				return value
			}
			before := snapshot()
			order, err := h.store.Place(h.ctx, place)
			if err != nil {
				t.Fatal(err)
			}
			if mode != "idle" {
				if snapshot() != before {
					t.Fatal("placement changed protected schedule or lease")
				}
				return
			}
			scope := ownerScope(order.Owner())
			status, err := p.Status(h.ctx, order.ID(), scope)
			if err != nil || !status.CanPay {
				t.Fatal("expected fresh status", err)
			}
			worked, err := p.WorkSync(h.ctx, reader)
			if err != nil {
				t.Fatal(err)
			}
			// Advance checkpoint age by the two seconds between status and instructions in the guest fixture.
			if _, err = h.db.Exec(h.ctx, "UPDATE payment_sync_checkpoints SET last_scanned_end=last_scanned_end-interval '2 seconds' WHERE stream='FAST'"); err != nil {
				t.Fatal(err)
			}
			_, err = p.Instructions(h.ctx, order.ID(), scope)
			if !worked || err != nil {
				t.Fatalf("can_pay=true, FAST worked=%t, instructions error=%v", worked, err)
			}
			if _, err = h.db.Exec(h.ctx, "UPDATE payment_sync_checkpoints SET last_scanned_end=clock_timestamp()-interval '61 seconds' WHERE stream='FAST'"); err != nil {
				t.Fatal(err)
			}
			if _, err = p.Instructions(h.ctx, order.ID(), scope); err != ErrExpired {
				t.Fatal("stale checkpoint must still block instructions", err)
			}
		})
	}
}

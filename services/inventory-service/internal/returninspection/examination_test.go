package returninspection

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"dut-pbl6/inventory-service/migrations"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func examinationFixture(t *testing.T, s Store) (Receipt, GoodsReceipt, ExaminationCommand) {
	t.Helper()
	registration, c := goodsFixture(t, s)
	g, _, err := s.GoodsReceive(context.Background(), registration.ID, uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), c)
	require.NoError(t, err)
	lines := make([]ExaminationLine, 0, len(g.Lines))
	for _, l := range g.Lines {
		lines = append(lines, ExaminationLine{CaseLineID: l.CaseLineID, Undetermined: l.Quantity})
	}
	return registration, g, ExaminationCommand{g.ScopeHash, g.ID, lines, "Private factual examination reason"}
}
func TestExaminationStrictCanonicalAndPartition(t *testing.T) {
	parent := "00-11111111111111111111111111111111-2222222222222222-01"
	ctx, traceErr := WithExaminationTraceparent(context.Background(), parent)
	require.NoError(t, traceErr)
	require.Equal(t, parent, examinationTraceparent(ctx))
	require.True(t, validExaminationTrace(examinationTraceparent(context.Background())))
	for _, bad := range []string{"", "bad", strings.Replace(parent, "11111111111111111111111111111111", strings.Repeat("0", 32), 1), strings.Replace(parent, "2222222222222222", strings.Repeat("0", 16), 1)} {
		_, traceErr = WithExaminationTraceparent(context.Background(), bad)
		require.Error(t, traceErr)
	}
	c := ExaminationCommand{strings.Repeat("a", 64), uuid.NewString(), []ExaminationLine{{uuid.NewString(), 1, 0, 0}, {uuid.NewString(), 0, 0, 0}}, "Observed"}
	raw, err := c.canonical()
	require.NoError(t, err)
	_, err = decodeExamination(raw)
	require.NoError(t, err)
	original := append([]ExaminationLine(nil), c.Lines...)
	c.Lines[0], c.Lines[1] = c.Lines[1], c.Lines[0]
	again, err := c.canonical()
	require.NoError(t, err)
	require.Equal(t, raw, again)
	require.Equal(t, original[0], c.Lines[1])
	for _, bad := range []string{`{}`, `null`, string(raw) + `{}`, strings.Replace(string(raw), `"intact_quantity":1`, `"intact_quantity":1,"intact_quantity":1`, 1), strings.Replace(string(raw), `"intact_quantity":1`, `"Intact_quantity":1`, 1), strings.Replace(string(raw), `"intact_quantity":1`, `"intact_quantity":null`, 1), strings.Replace(string(raw), `"intact_quantity":1`, `"intact_quantity":-1`, 1), strings.Replace(string(raw), `"intact_quantity":1`, `"intact_quantity":2147483648`, 1), strings.Replace(string(raw), `"intact_quantity":1`, `"intact_quantity":2147483647,"extra":1`, 1), strings.Replace(string(raw), `"reason":"Observed"`, `"reason":"Observed","disposition":"RESTOCKABLE"`, 1), strings.Repeat(" ", 16385)} {
		_, err = decodeExamination([]byte(bad))
		require.Error(t, err, bad)
	}
	for _, bad := range []ExaminationCommand{{c.ScopeHash, c.ReceiptID, []ExaminationLine{{uuid.NewString(), 2147483647, 1, 0}}, "Observed"}, {c.ScopeHash, c.ReceiptID, []ExaminationLine{{uuid.NewString(), 0, 0, 0}}, "Observed"}, {c.ScopeHash, c.ReceiptID, c.Lines, strings.Repeat("é", 501)}} {
		_, err = bad.canonical()
		require.Error(t, err)
	}
	g := GoodsReceipt{ID: c.ReceiptID, ScopeHash: c.ScopeHash, Lines: []GoodsLine{{c.Lines[0].CaseLineID, 0}, {c.Lines[1].CaseLineID, 1}}}
	require.True(t, examinationWithin(c, g))
	g.Lines[1].Quantity = 2
	require.False(t, examinationWithin(c, g))
}
func TestExaminationAtomicJournalReplayAndNoStockOrFinancialEffects(t *testing.T) {
	db := inspectionDB(t)
	s := Store{db}
	ctx := context.Background()
	registration, g, c := examinationFixture(t, s)
	actor, key := uuid.NewString(), uuid.NewString()
	_, err := db.Exec(`INSERT INTO inventory_items(sku,physical_qty,reserved_qty) VALUES('examination-stock-probe',17,3)`)
	require.NoError(t, err)
	baseline := map[string]int{}
	for _, table := range []string{"inventory_items", "batches", "stock_receipts", "stock_adjustments", "stock_reservations", "outbox_events", "inventory_return_goods_receipts", "inventory_return_goods_access"} {
		var count int
		require.NoError(t, db.QueryRow("SELECT count(*) FROM "+table).Scan(&count))
		if table == "outbox_events" {
			count = nonAuditOutbox(t, db)
		}
		baseline[table] = count
	}
	before, err := s.ReadExamination(ctx, registration.ID, g.WarehouseID, actor, uuid.NewString())
	require.NoError(t, err)
	require.Nil(t, before)
	type result struct {
		r       Examination
		created bool
		err     error
	}
	ch := make(chan result, 2)
	for range 2 {
		go func() {
			r, created, err := s.RecordExamination(ctx, registration.ID, g.WarehouseID, actor, key, uuid.NewString(), c)
			ch <- result{r, created, err}
		}()
	}
	a, b := <-ch, <-ch
	require.NoError(t, a.err)
	require.NoError(t, b.err)
	require.NotEqual(t, a.created, b.created)
	require.Equal(t, a.r, b.r)
	require.Equal(t, "RECORDED_PENDING_DISPOSITION", a.r.Status)
	require.Equal(t, "QUARANTINE", a.r.Disposition)
	require.False(t, a.r.RecordedAt.Before(g.ReceivedAt))
	read, err := s.ReadExamination(ctx, registration.ID, g.WarehouseID, actor, uuid.NewString())
	require.NoError(t, err)
	require.Equal(t, a.r, *read)
	for _, other := range []struct {
		actor, key string
		c          ExaminationCommand
	}{{actor, uuid.NewString(), c}, {uuid.NewString(), key, c}, {actor, key, ExaminationCommand{c.ScopeHash, c.ReceiptID, c.Lines, "Changed private reason"}}, {actor, key, ExaminationCommand{strings.Repeat("b", 64), c.ReceiptID, c.Lines, c.Reason}}, {actor, key, ExaminationCommand{c.ScopeHash, uuid.NewString(), c.Lines, c.Reason}}} {
		_, _, err = s.RecordExamination(ctx, registration.ID, g.WarehouseID, other.actor, other.key, uuid.NewString(), other.c)
		require.ErrorIs(t, err, ErrConflict)
	}
	_, _, err = s.RecordExamination(ctx, registration.ID, uuid.NewString(), actor, key, uuid.NewString(), c)
	require.ErrorIs(t, err, ErrGoodsForbidden)
	var count int
	require.NoError(t, db.QueryRow("SELECT count(*) FROM inventory_return_examinations").Scan(&count))
	require.Equal(t, 1, count)
	require.NoError(t, db.QueryRow("SELECT count(*) FROM inventory_return_inspection_outbox").Scan(&count))
	require.Equal(t, 1, count)
	require.NoError(t, db.QueryRow("SELECT count(*) FROM inventory_return_inspection_access").Scan(&count))
	require.Equal(t, 4, count)
	var raw []byte
	require.NoError(t, db.QueryRow("SELECT payload FROM inventory_return_inspection_outbox").Scan(&raw))
	t.Logf("EXAMINATION_CONTRACT=%s", raw)
	var event ExaminationEvent
	require.NoError(t, json.Unmarshal(raw, &event))
	require.True(t, validExaminationTrace(event.Traceparent))
	require.True(t, closedExaminationEvent(raw))
	for _, bad := range []string{strings.Replace(string(raw), `"disposition"`, `"Disposition"`, 1), strings.Replace(string(raw), `"revision": 1`, `"revision": 1,"private":"secret"`, 1)} {
		if bad != string(raw) {
			require.False(t, closedExaminationEvent([]byte(bad)))
		}
	}
	require.Equal(t, ExaminationEventType, event.Type)
	require.Equal(t, registration.CaseID, event.Subject)
	require.Equal(t, a.r.ID, event.Data.InspectionID)
	require.Equal(t, g.ID, event.Data.ReceiptID)
	require.Equal(t, c.Lines, a.r.Lines)
	for _, private := range []string{actor, c.Reason, key, "inspected_by", "reason", "key_hash", "command_hash", "amount", "refund"} {
		require.NotContains(t, string(raw), private)
	}
	for table, want := range baseline {
		require.NoError(t, db.QueryRow("SELECT count(*) FROM "+table).Scan(&count))
		if table == "outbox_events" {
			require.Equal(t, want, nonAuditOutbox(t, db), table)
			continue
		}
		require.Equal(t, want, count, table)
	}
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM outbox_events WHERE event_type='vn.omama.audit.record.v1' AND aggregate_id=$1`, a.r.ID).Scan(&count))
	require.Equal(t, 1, count, "exactly one audit event for the examination")
	var physical, reserved int
	require.NoError(t, db.QueryRow(`SELECT physical_qty,reserved_qty FROM inventory_items WHERE sku='examination-stock-probe'`).Scan(&physical, &reserved))
	require.Equal(t, 17, physical)
	require.Equal(t, 3, reserved)
	for _, table := range []string{"inventory_return_examinations", "inventory_return_inspection_access", "inventory_return_inspection_outbox"} {
		_, err = db.Exec("DELETE FROM " + table)
		require.Error(t, err)
		_, err = db.Exec("UPDATE " + table + " SET " + map[string]string{"inventory_return_examinations": "actor_id=actor_id", "inventory_return_inspection_access": "action=action", "inventory_return_inspection_outbox": "payload=payload"}[table])
		require.Error(t, err)
	}
	down, err := os.ReadFile("../../migrations/000012_return_examinations.down.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(down))
	require.Error(t, err)
}
func TestExaminationRejectsMissingCustodyForeignOrUnaccountedQuantities(t *testing.T) {
	db := inspectionDB(t)
	s := Store{db}
	ctx := context.Background()
	registration, g, c := examinationFixture(t, s)
	actor := uuid.NewString()
	fresh, _ := goodsFixture(t, s)
	_, _, err := s.RecordExamination(ctx, fresh.ID, g.WarehouseID, actor, uuid.NewString(), uuid.NewString(), c)
	require.ErrorIs(t, err, ErrConflict)
	_, err = s.ReadExamination(ctx, fresh.ID, g.WarehouseID, actor, uuid.NewString())
	require.ErrorIs(t, err, ErrConflict)
	_, err = s.ReadExamination(ctx, uuid.NewString(), g.WarehouseID, actor, uuid.NewString())
	require.ErrorIs(t, err, ErrNotFound)
	for _, mutate := range []func(*ExaminationCommand){func(v *ExaminationCommand) { v.Lines = v.Lines[:1] }, func(v *ExaminationCommand) { v.Lines[0].CaseLineID = uuid.NewString() }, func(v *ExaminationCommand) { v.Lines[0].Undetermined++ }, func(v *ExaminationCommand) { v.Lines = append(v.Lines, v.Lines[0]) }} {
		bad := c
		bad.Lines = append([]ExaminationLine(nil), c.Lines...)
		mutate(&bad)
		_, _, err = s.RecordExamination(ctx, registration.ID, g.WarehouseID, actor, uuid.NewString(), uuid.NewString(), bad)
		require.Error(t, err)
	}
	var count int
	require.NoError(t, db.QueryRow("SELECT count(*) FROM inventory_return_examinations").Scan(&count))
	require.Zero(t, count)
	// Reusing an original key for another scope must not make two results.
	other, otherGoods, otherCommand := examinationFixture(t, s)
	key := uuid.NewString()
	_, _, err = s.RecordExamination(ctx, registration.ID, g.WarehouseID, actor, key, uuid.NewString(), c)
	require.NoError(t, err)
	_, _, err = s.RecordExamination(ctx, other.ID, otherGoods.WarehouseID, actor, key, uuid.NewString(), otherCommand)
	require.ErrorIs(t, err, ErrConflict)
}
func TestExaminationRollsBackResultEventAndAuditTogether(t *testing.T) {
	for _, table := range []string{"inventory_return_inspection_outbox", "inventory_return_inspection_access"} {
		t.Run(table, func(t *testing.T) {
			db := inspectionDB(t)
			s := Store{db}
			registration, g, c := examinationFixture(t, s)
			_, err := db.Exec(`CREATE FUNCTION examination_test_fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'test transaction abort'; END $$; CREATE TRIGGER examination_test_abort BEFORE INSERT ON ` + table + ` FOR EACH ROW EXECUTE FUNCTION examination_test_fail()`)
			require.NoError(t, err)
			_, _, err = s.RecordExamination(context.Background(), registration.ID, g.WarehouseID, uuid.NewString(), uuid.NewString(), uuid.NewString(), c)
			require.Error(t, err)
			for _, name := range []string{"inventory_return_examinations", "inventory_return_inspection_access", "inventory_return_inspection_outbox"} {
				var count int
				require.NoError(t, db.QueryRow("SELECT count(*) FROM "+name).Scan(&count))
				require.Zero(t, count, name)
			}
		})
	}
}
func TestExaminationMigrationVerifyAndRetainedCorruptionFailClosed(t *testing.T) {
	db := inspectionDB(t)
	s := Store{db}
	ctx := context.Background()
	registration, g, c := examinationFixture(t, s)
	actor := uuid.NewString()
	_, _, err := s.RecordExamination(ctx, registration.ID, g.WarehouseID, actor, uuid.NewString(), uuid.NewString(), c)
	require.NoError(t, err)
	for _, pair := range [][2]string{{"inventory_return_examinations", "inventory_return_examination_guard"}, {"inventory_return_inspection_access", "inventory_return_inspection_access_guard"}, {"inventory_return_inspection_outbox", "inventory_return_inspection_outbox_guard"}} {
		_, err = db.Exec("ALTER TABLE " + pair[0] + " DISABLE TRIGGER " + pair[1])
		require.NoError(t, err)
		require.Error(t, migrations.Verify(ctx, db))
		_, err = db.Exec("ALTER TABLE " + pair[0] + " ENABLE TRIGGER " + pair[1])
		require.NoError(t, err)
	}
	// Simulate an operator bypass, not something the runtime role may do.
	_, err = db.Exec(`ALTER TABLE inventory_return_inspection_outbox DISABLE TRIGGER inventory_return_inspection_outbox_guard; UPDATE inventory_return_inspection_outbox SET payload=jsonb_set(payload,'{data,disposition}','"RESTOCKABLE"'); ALTER TABLE inventory_return_inspection_outbox ENABLE TRIGGER inventory_return_inspection_outbox_guard`)
	require.NoError(t, err)
	_, err = s.ReadExamination(ctx, registration.ID, g.WarehouseID, actor, uuid.NewString())
	require.Error(t, err)
	_, _, err = s.RecordExamination(ctx, registration.ID, g.WarehouseID, actor, uuid.NewString(), uuid.NewString(), c)
	require.Error(t, err)
}

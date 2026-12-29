package returninspection

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"dut-pbl6/inventory-service/migrations"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// Private SQL fixtures exercise guards independently of authenticated adapters.
type disposalFixtureData struct {
	request, warehouse, inspection, maker, manager string
	lines                                          []GoodsLine
}

func disposalFixture(t *testing.T, db *sql.DB) disposalFixtureData {
	t.Helper()
	s := Store{DB: db}
	scope := scopeFixture()
	scope.Lines = append(scope.Lines, Line{uuid.NewString(), "zero-line", "retail-label-2", 1})
	r, _, err := s.Register(context.Background(), scope, uuid.NewString())
	require.NoError(t, err)
	f := disposalFixtureData{request: r.ID, warehouse: uuid.NewString(), maker: uuid.NewString(), manager: uuid.NewString(), lines: []GoodsLine{{scope.Lines[0].CaseLineID, 2}, {scope.Lines[1].CaseLineID, 0}}}
	g, _, err := s.GoodsReceive(context.Background(), r.ID, f.warehouse, uuid.NewString(), uuid.NewString(), uuid.NewString(), GoodsCommand{r.ScopeHash, f.lines, "Verified physical receipt"})
	require.NoError(t, err)
	e, _, err := s.RecordExamination(context.Background(), r.ID, f.warehouse, uuid.NewString(), uuid.NewString(), uuid.NewString(), ExaminationCommand{r.ScopeHash, g.ID, []ExaminationLine{{CaseLineID: f.lines[0].CaseLineID, Damaged: 1, Undetermined: 1}, {CaseLineID: f.lines[1].CaseLineID}}, "Condition observations are not a disposal or financial verdict"})
	require.NoError(t, err)
	f.inspection = e.ID
	return f
}
func disposalSQL(db *sql.DB, f disposalFixtureData, actor, action, key string, audit bool, write func(*sql.Tx, string) error) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`SET LOCAL statement_timeout='5s'; SET LOCAL lock_timeout='3s'`); err != nil {
		return err
	}
	command := uuid.NewString()
	_, err = tx.Exec(`INSERT INTO inventory_return_disposal_commands(command_id,request_id,warehouse_id,actor_id,action,key_hash,command_hash) VALUES($1,$2,$3,$4,$5,$6,$7)`, command, f.request, f.warehouse, actor, action, Digest([]byte(key)), Digest([]byte(action+":"+actor+":"+key)))
	if err != nil {
		return err
	}
	if err = write(tx, command); err != nil {
		return err
	}
	if audit {
		if _, err = tx.Exec(`INSERT INTO inventory_return_disposal_audit(audit_id,command_id,trace_id) VALUES($1,$2,$3)`, uuid.NewString(), command, uuid.NewString()); err != nil {
			return err
		}
	}
	return tx.Commit()
}
func disposalLines(f disposalFixtureData, q int) string {
	raw, _ := json.Marshal([]map[string]any{{"case_line_id": f.lines[0].CaseLineID, "quantity": q}, {"case_line_id": f.lines[1].CaseLineID, "quantity": 0}})
	return string(raw)
}
func proposalWrite(f disposalFixtureData, id string, revision int, lines string) func(*sql.Tx, string) error {
	return func(tx *sql.Tx, command string) error {
		_, err := tx.Exec(`INSERT INTO inventory_return_disposal_proposals(proposal_id,command_id,inspection_id,revision,lines,reason) VALUES($1,$2,$3,$4,$5,'Physical handling proposal, not completion')`, id, command, f.inspection, revision, lines)
		return err
	}
}
func decisionWrite(id string, approved bool) func(*sql.Tx, string) error {
	return func(tx *sql.Tx, command string) error {
		_, err := tx.Exec(`INSERT INTO inventory_return_disposal_decisions(decision_id,command_id,proposal_id,approved,reason) VALUES($1,$2,$3,$4,'Independent scoped decision')`, uuid.NewString(), command, id, approved)
		return err
	}
}
func completionWrite(id string, at time.Time) func(*sql.Tx, string) error {
	return func(tx *sql.Tx, command string) error {
		completion := uuid.NewString()
		_, err := tx.Exec(`INSERT INTO inventory_return_disposal_completions(completion_id,command_id,proposal_id,record_reference,reason,occurred_at) VALUES($1,$2,$3,'WAREHOUSE-RECORD-TEST','Operator attests the approved physical act is complete',$4)`, completion, command, id, at)
		if err != nil {
			return err
		}
		_, err = tx.Exec(`INSERT INTO inventory_return_disposal_results(event_id,completion_id,inspection_id,payload) SELECT $1,$2,inspection_id,'{}'::jsonb FROM inventory_return_disposal_proposals WHERE proposal_id=$3`, uuid.NewString(), completion, id)
		return err
	}
}

func TestDisposalJournalSeparatesProposalApprovalAndPhysicalCompletion(t *testing.T) {
	db := inspectionDB(t)
	f := disposalFixture(t, db)
	_, err := db.Exec(`INSERT INTO inventory_items(sku,physical_qty,reserved_qty) VALUES('disposal-stock-probe',17,3)`)
	require.NoError(t, err)
	baseline := map[string]int{}
	for _, table := range []string{"batches", "inventory_items", "stock_receipts", "stock_adjustments", "stock_reservations", "outbox_events", "inventory_return_inspection_outbox"} {
		var n int
		require.NoError(t, db.QueryRow("SELECT count(*) FROM "+table).Scan(&n))
		if table == "outbox_events" {
			n = nonAuditOutbox(t, db)
		}
		baseline[table] = n
	}
	var examinationBefore string
	require.NoError(t, db.QueryRow(`SELECT payload::text FROM inventory_return_examinations WHERE inspection_id=$1`, f.inspection).Scan(&examinationBefore))
	id, key := uuid.NewString(), uuid.NewString()
	require.NoError(t, disposalSQL(db, f, f.maker, "PROPOSE", key, true, proposalWrite(f, id, 1, disposalLines(f, 1))))
	// Duplicate logical actor/key cannot create a second command or a new action.
	require.Error(t, disposalSQL(db, f, f.maker, "PROPOSE", key, true, proposalWrite(f, uuid.NewString(), 2, disposalLines(f, 1))))
	require.Error(t, disposalSQL(db, f, f.maker, "APPROVE", uuid.NewString(), true, decisionWrite(id, true)), "maker cannot approve own proposal")
	require.Error(t, disposalSQL(db, f, f.maker, "COMPLETE", uuid.NewString(), true, completionWrite(id, time.Now().UTC())), "no completion before approval")
	require.Error(t, disposalSQL(db, f, f.maker, "PROPOSE", uuid.NewString(), true, proposalWrite(f, uuid.NewString(), 2, disposalLines(f, 1))), "one unresolved proposal at a time")
	require.NoError(t, disposalSQL(db, f, f.manager, "APPROVE", uuid.NewString(), true, decisionWrite(id, true)))
	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM inventory_return_disposal_completions`).Scan(&count))
	require.Zero(t, count, "approval alone is not destruction")
	require.Error(t, disposalSQL(db, f, f.manager, "COMPLETE", uuid.NewString(), true, completionWrite(id, time.Now().UTC())), "manager cannot attest the maker's execution")
	require.Error(t, disposalSQL(db, f, f.maker, "COMPLETE", uuid.NewString(), true, completionWrite(id, time.Now().Add(-time.Hour).UTC())))
	require.Error(t, disposalSQL(db, f, f.maker, "COMPLETE", uuid.NewString(), true, completionWrite(id, time.Now().Add(time.Hour).UTC())))
	require.NoError(t, disposalSQL(db, f, f.maker, "COMPLETE", uuid.NewString(), true, completionWrite(id, time.Now().UTC())))
	require.Error(t, disposalSQL(db, f, f.maker, "COMPLETE", uuid.NewString(), true, completionWrite(id, time.Now().UTC())), "one immutable completion per proposal")
	// Later proposals can handle remaining custody, but not already disposed units.
	require.Error(t, disposalSQL(db, f, f.maker, "PROPOSE", uuid.NewString(), true, proposalWrite(f, uuid.NewString(), 2, disposalLines(f, 2))))
	next := uuid.NewString()
	require.NoError(t, disposalSQL(db, f, f.maker, "PROPOSE", uuid.NewString(), true, proposalWrite(f, next, 2, disposalLines(f, 1))))
	require.NoError(t, disposalSQL(db, f, f.manager, "REJECT", uuid.NewString(), true, decisionWrite(next, false)))
	require.Error(t, disposalSQL(db, f, f.maker, "COMPLETE", uuid.NewString(), true, completionWrite(next, time.Now().UTC())))
	last := uuid.NewString()
	require.NoError(t, disposalSQL(db, f, f.maker, "PROPOSE", uuid.NewString(), true, proposalWrite(f, last, 3, disposalLines(f, 1))))
	require.NoError(t, disposalSQL(db, f, f.manager, "APPROVE", uuid.NewString(), true, decisionWrite(last, true)))
	require.NoError(t, disposalSQL(db, f, f.maker, "COMPLETE", uuid.NewString(), true, completionWrite(last, time.Now().UTC())))
	require.Error(t, disposalSQL(db, f, f.maker, "PROPOSE", uuid.NewString(), true, proposalWrite(f, uuid.NewString(), 4, disposalLines(f, 1))), "physical receipt ceiling exhausted")
	for table, n := range baseline {
		var got int
		require.NoError(t, db.QueryRow("SELECT count(*) FROM "+table).Scan(&got))
		if table == "outbox_events" {
			require.Equal(t, n, nonAuditOutbox(t, db), table)
			continue
		}
		require.Equal(t, n, got, table)
	}
	var physical, reserved int
	require.NoError(t, db.QueryRow(`SELECT physical_qty,reserved_qty FROM inventory_items WHERE sku='disposal-stock-probe'`).Scan(&physical, &reserved))
	require.Equal(t, 17, physical)
	require.Equal(t, 3, reserved)
	var examinationAfter string
	require.NoError(t, db.QueryRow(`SELECT payload::text FROM inventory_return_examinations WHERE inspection_id=$1`, f.inspection).Scan(&examinationAfter))
	require.Equal(t, examinationBefore, examinationAfter)
	require.NoError(t, migrations.Verify(context.Background(), db))
	for _, table := range []string{"commands", "proposals", "decisions", "completions", "audit"} {
		name := "inventory_return_disposal_" + table
		_, err = db.Exec("UPDATE " + name + " SET command_id=command_id")
		require.Error(t, err)
		_, err = db.Exec("DELETE FROM " + name)
		require.Error(t, err)
		_, err = db.Exec("TRUNCATE " + name + " CASCADE")
		require.Error(t, err)
	}
	down, err := os.ReadFile("../../migrations/000014_return_disposal_journal.down.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(down))
	require.Error(t, err, "rollback cannot discard handling evidence")
}

func TestDisposalJournalFailsClosedAndCommitsAuditAtomically(t *testing.T) {
	db := inspectionDB(t)
	f := disposalFixture(t, db)
	for _, bad := range []string{`[]`, disposalLines(f, 0), disposalLines(f, -1), disposalLines(f, 3), strings.Replace(disposalLines(f, 1), `"quantity":1`, `"quantity":null`, 1), strings.Replace(disposalLines(f, 1), `"quantity":1`, `"quantity":1.5`, 1), strings.Replace(disposalLines(f, 1), `"quantity":1`, `"quantity":2147483648`, 1), strings.Replace(disposalLines(f, 1), f.lines[1].CaseLineID, f.lines[0].CaseLineID, 1), strings.Replace(disposalLines(f, 1), f.lines[0].CaseLineID, uuid.NewString(), 1), strings.Replace(disposalLines(f, 1), `"quantity":1`, `"quantity":1,"private":true`, 1)} {
		require.Error(t, disposalSQL(db, f, f.maker, "PROPOSE", uuid.NewString(), true, proposalWrite(f, uuid.NewString(), 1, bad)))
	}
	wrong := f
	wrong.warehouse = uuid.NewString()
	require.Error(t, disposalSQL(db, wrong, f.maker, "PROPOSE", uuid.NewString(), true, proposalWrite(f, uuid.NewString(), 1, disposalLines(f, 1))))
	require.Error(t, disposalSQL(db, f, f.maker, "PROPOSE", uuid.NewString(), false, proposalWrite(f, uuid.NewString(), 1, disposalLines(f, 1))), "missing audit aborts the entire commit")
	require.Error(t, disposalSQL(db, f, f.maker, "PROPOSE", uuid.NewString(), true, func(*sql.Tx, string) error { return nil }), "orphan command cannot commit")
	var commands, audits, proposals int
	require.NoError(t, db.QueryRow(`SELECT (SELECT count(*) FROM inventory_return_disposal_commands),(SELECT count(*) FROM inventory_return_disposal_audit),(SELECT count(*) FROM inventory_return_disposal_proposals)`).Scan(&commands, &audits, &proposals))
	require.Zero(t, commands)
	require.Zero(t, audits)
	require.Zero(t, proposals)
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- disposalSQL(db, f, f.maker, "PROPOSE", uuid.NewString(), true, proposalWrite(f, uuid.NewString(), 1, disposalLines(f, 1)))
		}()
	}
	wg.Wait()
	close(results)
	winners := 0
	for err := range results {
		if err == nil {
			winners++
		}
	}
	require.Equal(t, 1, winners, "concurrent proposals serialize on the original request")
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM inventory_return_disposal_audit`).Scan(&audits))
	require.Equal(t, 1, audits)
}

func TestDisposalJournalVerifyAndEmptyRollback(t *testing.T) {
	db := inspectionDB(t)
	require.NoError(t, migrations.Verify(context.Background(), db))
	for _, trigger := range []struct{ table, name string }{{"access", "disposal_immutable"}, {"access", "disposal_no_truncate"}, {"commands", "disposal_immutable"}, {"audit", "disposal_no_truncate"}, {"commands", "disposal_command_complete"}, {"proposals", "disposal_proposal_check"}, {"decisions", "disposal_decision_check"}, {"completions", "disposal_completion_check"}} {
		name := "inventory_return_disposal_" + trigger.table
		_, err := db.Exec("ALTER TABLE " + name + " DISABLE TRIGGER " + trigger.name)
		require.NoError(t, err)
		require.Error(t, migrations.Verify(context.Background(), db))
		_, err = db.Exec("ALTER TABLE " + name + " ENABLE TRIGGER " + trigger.name)
		require.NoError(t, err)
	}
	var original string
	require.NoError(t, db.QueryRow(`SELECT pg_get_functiondef('inventory_return_disposal_completion_guard()'::regprocedure)`).Scan(&original))
	_, err := db.Exec(`CREATE OR REPLACE FUNCTION inventory_return_disposal_completion_guard() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NEW; END $$`)
	require.NoError(t, err)
	require.Error(t, migrations.Verify(context.Background(), db))
	_, err = db.Exec(original)
	require.NoError(t, err)
	require.NoError(t, migrations.Verify(context.Background(), db))
	down, err := os.ReadFile("../../migrations/000017_return_disposal_delivery.down.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(down))
	require.NoError(t, err)
	down, err = os.ReadFile("../../migrations/000016_return_disposal_results.down.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(down))
	require.NoError(t, err)
	down, err = os.ReadFile("../../migrations/000015_return_disposal_access.down.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(down))
	require.NoError(t, err)
	down, err = os.ReadFile("../../migrations/000014_return_disposal_journal.down.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(down))
	require.NoError(t, err)
	require.Error(t, migrations.Verify(context.Background(), db))
}

package migrations

import (
	"context"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

func verifyFixture(t *testing.T, migrated bool) (context.Context, *pgxpool.Pool, *pgxpool.Pool, string) {
	t.Helper()
	dsn := os.Getenv("CARE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set CARE_TEST_DATABASE_URL for isolated PostgreSQL verification tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	t.Cleanup(cancel)
	admin, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(admin.Close)
	schema := "care_verify_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err = admin.Exec(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize())
	require.NoError(t, err)
	t.Cleanup(func() {
		cleanup, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		_, err := admin.Exec(cleanup, "DROP SCHEMA "+pgx.Identifier{schema}.Sanitize()+" CASCADE")
		require.NoError(t, err)
	})
	cfg, err := pgxpool.ParseConfig(dsn)
	require.NoError(t, err)
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	if migrated {
		_, err = Apply(ctx, pool)
		require.NoError(t, err)
	}
	return ctx, pool, admin, schema
}

func TestReviewMigrationCannotUpgradeTicketLedger(t *testing.T) {
	ctx, pool, _, _ := verifyFixture(t, true)
	_, err := ApplyReviews(ctx, pool)
	require.ErrorContains(t, err, "wrong database")
	require.Error(t, VerifyReviews(ctx, pool))
	require.NoError(t, Verify(ctx, pool))
	var absent bool
	require.NoError(t, pool.QueryRow(ctx, `SELECT to_regclass(current_schema() || '.product_reviews') IS NULL`).Scan(&absent))
	require.True(t, absent)
}

func TestVerifyRejectsAbsentHistoryWithoutCreatingAnything(t *testing.T) {
	ctx, pool, _, schema := verifyFixture(t, false)
	for _, legacy := range []bool{false, true} {
		if legacy {
			_, err := pool.Exec(ctx, `CREATE TABLE support_tickets(id UUID)`)
			require.NoError(t, err)
		}
		require.ErrorIs(t, Verify(ctx, pool), ErrSchemaNotReady)
		var ledger bool
		require.NoError(t, pool.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, schema+".care_schema_migrations").Scan(&ledger))
		require.False(t, ledger, "Verify must not apply or baseline a fresh/legacy schema")
	}
}

func TestVerifierInventoryTracksEveryEmbeddedTableAndColumn(t *testing.T) {
	ctx, pool, _, _ := verifyFixture(t, true)
	rows, err := pool.Query(ctx, `SELECT c.relname,a.attname FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace JOIN pg_attribute a ON a.attrelid=c.oid WHERE n.nspname=current_schema() AND c.relkind='r' AND a.attnum>0 AND NOT a.attisdropped ORDER BY c.relname,a.attname`)
	require.NoError(t, err)
	defer rows.Close()
	actual := map[string][]string{}
	for rows.Next() {
		var table, column string
		require.NoError(t, rows.Scan(&table, &column))
		actual[table] = append(actual[table], column)
	}
	require.NoError(t, rows.Err())
	require.Len(t, actual, len(requiredColumns), "new migrations must update the startup inventory")
	for table, columns := range requiredColumns {
		expected := strings.Fields(columns)
		sort.Strings(expected)
		require.Equal(t, expected, actual[table], "column inventory: %s", table)
	}
}

func TestVerifyRejectsReplicaSession(t *testing.T) {
	ctx, pool, _, _ := verifyFixture(t, true)
	cfg := pool.Config()
	cfg.ConnConfig.RuntimeParams["session_replication_role"] = "replica"
	replica, err := pgxpool.NewWithConfig(ctx, cfg)
	require.NoError(t, err)
	defer replica.Close()
	require.ErrorIs(t, Verify(ctx, replica), ErrSchemaNotReady)
}

func TestVerifyRejectsHistoryAndSchemaDrift(t *testing.T) {
	for _, tc := range []struct{ name, sql string }{
		{"missing history", `DELETE FROM care_schema_migrations WHERE version=8`},
		{"checksum", `UPDATE care_schema_migrations SET checksum_sha256=repeat('0',64) WHERE version=1`},
		{"private name", `UPDATE care_schema_migrations SET name='private-history-do-not-reflect' WHERE version=1`},
		{"newer binary required", `INSERT INTO care_schema_migrations(version,name,checksum_sha256) SELECT MAX(version)+1,'private-history-do-not-reflect',repeat('0',64) FROM care_schema_migrations`},
		{"release guard disabled", `ALTER TABLE return_intake_release_jobs DISABLE TRIGGER return_release_job_guard`},
		{"case fence disabled", `ALTER TABLE return_cases DISABLE TRIGGER return_case_intake_fence`},
		{"case fence conditional bypass", `DROP TRIGGER return_case_intake_fence ON return_cases; CREATE TRIGGER return_case_intake_fence BEFORE INSERT ON return_cases FOR EACH ROW WHEN (false) EXECUTE FUNCTION claim_return_intake_fence()`},
		{"cancellation fence disabled", `ALTER TABLE return_intake_cancellations DISABLE TRIGGER return_cancel_intake_fence`},
		{"cancellation guard disabled", `ALTER TABLE return_intake_cancellations DISABLE TRIGGER return_intake_cancellation_immutable`},
		{"fence initialize disabled", `ALTER TABLE return_create_intents DISABLE TRIGGER return_intake_fence_initialize`},
		{"fence terminal guard disabled", `ALTER TABLE return_intake_fences DISABLE TRIGGER return_intake_fence_guard`},
		{"fence claim body changed", `CREATE OR REPLACE FUNCTION claim_return_intake_fence() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NEW; END $$`},
		{"missing table", `DROP TABLE media_finalizations`},
		{"unlogged table", `ALTER TABLE media_finalizations SET UNLOGGED`},
		{"missing column", `ALTER TABLE support_tickets DROP COLUMN subject`},
		{"missing late column", `ALTER TABLE ticket_sla_milestones DROP COLUMN breach_alerted_at`},
		{"view instead of table", `DROP TABLE media_finalizations; CREATE VIEW media_finalizations AS SELECT 1 AS object_key`},
		{"hold guard disabled", `ALTER TABLE return_hold_revisions DISABLE TRIGGER return_hold_revision_immutable`},
		{"pickup guard disabled", `ALTER TABLE return_pickup_jobs DISABLE TRIGGER return_pickup_job_guard`},
		{"pickup truncate guard disabled", `ALTER TABLE return_pickup_jobs DISABLE TRIGGER return_pickup_job_no_truncate`},
		{"intent guard disabled", `ALTER TABLE return_create_intents DISABLE TRIGGER return_create_intent_immutable`},
		{"truncate guard disabled", `ALTER TABLE return_create_intents DISABLE TRIGGER return_create_intent_no_truncate`},
		{"replica-only guard", `ALTER TABLE return_create_intents ENABLE REPLICA TRIGGER return_create_intent_immutable`},
		{"missing guard", `DROP TRIGGER return_create_intent_no_truncate ON return_create_intents`},
		{"guard body changed", `CREATE OR REPLACE FUNCTION immutable_return_create_intent() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NEW; END $$`},
		{"wrong guard function", `DROP TRIGGER return_hold_revision_immutable ON return_hold_revisions; CREATE TRIGGER return_hold_revision_immutable BEFORE UPDATE OR DELETE ON return_hold_revisions FOR EACH ROW EXECUTE FUNCTION immutable_return_create_intent()`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, pool, _, _ := verifyFixture(t, true)
			require.NoError(t, Verify(ctx, pool))
			_, err := pool.Exec(ctx, tc.sql)
			require.NoError(t, err)
			err = Verify(ctx, pool)
			require.ErrorIs(t, err, ErrSchemaNotReady)
			require.NotContains(t, err.Error(), "private-history-do-not-reflect")
		})
	}
}

func TestVerifyWorksWithOnlyLedgerSelectAndReadOnlySession(t *testing.T) {
	ctx, pool, admin, schema := verifyFixture(t, true)
	role := "care_verify_reader_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	roleID := pgx.Identifier{role}.Sanitize()
	_, err := admin.Exec(ctx, "CREATE ROLE "+roleID+" NOLOGIN")
	require.NoError(t, err)
	t.Cleanup(func() {
		cleanup, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		_, err := admin.Exec(cleanup, "REVOKE ALL ON "+pgx.Identifier{schema, "care_schema_migrations"}.Sanitize()+" FROM "+roleID+"; REVOKE USAGE ON SCHEMA "+pgx.Identifier{schema}.Sanitize()+" FROM "+roleID+"; DROP ROLE "+roleID)
		require.NoError(t, err)
	})
	_, err = admin.Exec(ctx, "GRANT USAGE ON SCHEMA "+pgx.Identifier{schema}.Sanitize()+" TO "+roleID+"; GRANT SELECT ON "+pgx.Identifier{schema, "care_schema_migrations"}.Sanitize()+" TO "+roleID)
	require.NoError(t, err)
	cfg := pool.Config()
	cfg.ConnConfig.RuntimeParams["default_transaction_read_only"] = "on"
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, "SET ROLE "+roleID)
		return err
	}
	reader, err := pgxpool.NewWithConfig(ctx, cfg)
	require.NoError(t, err)
	t.Cleanup(reader.Close)
	require.NoError(t, Verify(ctx, reader))
	var readonly, canInsert, canReadPayload bool
	require.NoError(t, reader.QueryRow(ctx, `SELECT current_setting('default_transaction_read_only')='on',has_table_privilege(current_user,'return_cases','INSERT'),has_column_privilege(current_user,'return_create_intents','payload','SELECT')`).Scan(&readonly, &canInsert, &canReadPayload))
	require.True(t, readonly)
	require.False(t, canInsert)
	require.False(t, canReadPayload)
	_, err = admin.Exec(ctx, "REVOKE SELECT ON "+pgx.Identifier{schema, "care_schema_migrations"}.Sanitize()+" FROM "+roleID)
	require.NoError(t, err)
	require.ErrorIs(t, Verify(ctx, reader), ErrSchemaNotReady)
}

func TestVerifyWaitsForMigrationCommitAndBoundsLockWait(t *testing.T) {
	ctx, pool, admin, _ := verifyFixture(t, true)
	items, err := load()
	require.NoError(t, err)
	last := items[len(items)-1]
	_, err = pool.Exec(ctx, `DELETE FROM care_schema_migrations WHERE version=$1`, last.version)
	require.NoError(t, err)
	lock, err := pool.Begin(ctx)
	require.NoError(t, err)
	defer lock.Rollback(context.Background())
	_, err = lock.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('care-service-schema-migrations'))`)
	require.NoError(t, err)
	_, err = lock.Exec(ctx, `INSERT INTO care_schema_migrations(version,name,checksum_sha256) VALUES($1,$2,$3)`, last.version, last.name, last.checksum)
	require.NoError(t, err)
	short, done := context.WithTimeout(ctx, 100*time.Millisecond)
	start := time.Now()
	require.ErrorIs(t, Verify(short, pool), ErrSchemaNotReady)
	done()
	require.Less(t, time.Since(start), 2*time.Second)
	// Isolate one verification backend so the wait assertion cannot match another job.
	cfg := pool.Config()
	cfg.MaxConns = 1
	reader, err := pgxpool.NewWithConfig(ctx, cfg)
	require.NoError(t, err)
	defer reader.Close()
	var pid int32
	require.NoError(t, reader.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&pid))
	result := make(chan error, 1)
	go func() { result <- Verify(ctx, reader) }()
	require.Eventually(t, func() bool {
		var waiting bool
		err := admin.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_locks WHERE pid=$1 AND locktype='advisory' AND NOT granted)`, pid).Scan(&waiting)
		return err == nil && waiting
	}, 2*time.Second, 10*time.Millisecond)
	require.NoError(t, lock.Commit(ctx))
	require.NoError(t, <-result, "Verify must see history committed while waiting, not an earlier snapshot")
}

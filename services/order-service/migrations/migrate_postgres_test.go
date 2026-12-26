package migrations

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPromotionMigrationPostgresAfterSkuPricesProjection(t *testing.T) {
	ctx, db := migrationSandbox(t)
	for _, ddl := range []string{Schema, Observability, ProviderCursor, CoreFoundation, SepayPayment, ConnectedRuntime, CustomerProjection, FulfillmentIntegration, CaseDecisions, RefundAuthority, EvidenceVault, GuestCartMerge, SkuPricesProjection} {
		if _, err := db.Exec(ctx, ddl); err != nil {
			t.Fatal(err)
		}
	}
	// Reproduce current dev with the SKU price projection already applied.
	if _, err := db.Exec(ctx, "CREATE TABLE order_migrations(version integer PRIMARY KEY,applied_at timestamptz NOT NULL DEFAULT clock_timestamp()); INSERT INTO order_migrations(version) SELECT generate_series(1,13)"); err != nil {
		t.Fatal(err)
	}
	for _, retryExistingPromotionDDL := range []bool{false, true} {
		if retryExistingPromotionDDL {
			if _, err := db.Exec(ctx, "DELETE FROM order_migrations WHERE version=14"); err != nil {
				t.Fatal(err)
			}
		}
		if err := Apply(ctx, db); err != nil {
			t.Fatal(err)
		}
		var exists, pricesExist, recorded bool
		if err := db.QueryRow(ctx, "SELECT to_regclass('order_voucher_finalizations') IS NOT NULL, to_regclass('sku_prices_projection') IS NOT NULL, EXISTS(SELECT 1 FROM order_migrations WHERE version=14)").Scan(&exists, &pricesExist, &recorded); err != nil || !exists || !pricesExist || !recorded {
			t.Fatal("Promotion DDL was silently skipped", err)
		}
		if err := Apply(ctx, db); err != nil {
			t.Fatal("restart must be idempotent", err)
		}
	}
}

// This rehearsal is confined to a disposable schema. Never repair history at startup.
func TestPreMergeCODRecoveryRehearsal(t *testing.T) {
	ctx, db := migrationSandbox(t)
	plan, err := migrationPlan(migrationFiles)
	if err != nil {
		t.Fatal(err)
	}
	steps := map[int]migration{}
	for _, step := range plan {
		steps[step.version] = step
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	// 961dd25e used exactly these COD and loyalty blobs at 19, 20 and 21.
	exec("CREATE TABLE order_migrations(version integer PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT clock_timestamp())")
	for v := 1; v <= 21; v++ {
		source := v
		if v >= 19 {
			source++
		}
		exec(steps[source].ddl)
		exec("INSERT INTO order_migrations(version) VALUES ($1)", v)
	}
	if err := Apply(ctx, db); err == nil || !strings.Contains(err.Error(), "conflict with the schema") {
		t.Fatalf("startup must reject the legacy ledger: %v", err)
	}
	probe, err := os.ReadFile("../scripts/order_history_check.sql")
	if err != nil {
		t.Fatal(err)
	}
	checkHistory := func(legacy bool) {
		t.Helper()
		tx, err := db.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		var missing, unexpected []int32
		var markers []string
		if err := tx.QueryRow(ctx, string(probe)).Scan(&missing, &unexpected, &markers); err != nil {
			t.Fatal(err)
		}
		if len(unexpected) != 0 {
			t.Fatalf("unexpected ledger entries: %v", unexpected)
		}
		if legacy {
			if !slices.Equal(missing, []int32{22}) || !slices.Contains(markers, "care_refund_requests") || !slices.Contains(markers, "care_request_fk") {
				t.Fatalf("legacy history not detected: %v %v", missing, markers)
			}
		} else if len(missing)+len(markers) != 0 {
			t.Fatalf("unexpected drift: %v %v", missing, markers)
		}
	}
	checkHistory(true)
	exec("CREATE TABLE before_repair AS SELECT * FROM order_migrations")
	// Model an explicitly reviewed forward reconciliation, never a normal Apply.
	// The fixture built every object from the known SQL above. Production needs
	// independent schema comparison and an evidence-preserving backup first.
	rehearse := func(commit bool) {
		t.Helper()
		tx, err := db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		for _, sql := range []string{
			"SELECT pg_advisory_xact_lock(440030)",
			steps[19].ddl,
			"INSERT INTO order_migrations(version) VALUES (22)",
		} {
			if _, err := tx.Exec(ctx, sql); err != nil {
				t.Fatal(err)
			}
		}
		if commit {
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
		}
	}
	rehearse(false)
	checkHistory(true)
	var intact bool
	if err := db.QueryRow(ctx, `SELECT to_regclass('care_refund_requests') IS NULL
		AND NOT EXISTS (SELECT 1 FROM order_migrations WHERE version=22)`).Scan(&intact); err != nil || !intact {
		t.Fatal("rehearsal rollback leaked changes", err)
	}
	rehearse(true)
	for i := 0; i < 2; i++ {
		if err := Apply(ctx, db); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.QueryRow(ctx, `SELECT NOT EXISTS (TABLE before_repair EXCEPT TABLE order_migrations)
		AND (SELECT count(*) FROM order_migrations WHERE version BETWEEN 1 AND 22)=22
		AND (SELECT count(*) FROM pg_trigger WHERE tgrelid='care_refund_requests'::regclass
		    AND tgname IN ('protect_care_refund_request_row','protect_care_refund_request_truncate') AND tgenabled='O')=2
		AND EXISTS (SELECT 1 FROM pg_trigger WHERE tgrelid='core_cod_settlements'::regclass AND tgname='cod_statement_immutable' AND tgenabled='O')
		AND EXISTS (SELECT 1 FROM pg_trigger WHERE tgrelid='order_milestones'::regclass AND tgname='completed_order_loyalty' AND tgenabled='O')
		AND to_regclass('payment_refund_approvals_live_care_request') IS NOT NULL`).Scan(&intact); err != nil || !intact {
		t.Fatal("lost history or required guards", err)
	}
	checkHistory(false)
	// A complete ledger alone must not hide a missing guard in the sandbox.
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "ALTER TRIGGER cod_statement_immutable ON core_cod_settlements RENAME TO renamed_for_test"); err != nil {
		t.Fatal(err)
	}
	var markers []string
	if err := tx.QueryRow(ctx, string(probe)).Scan(nil, nil, &markers); err != nil || !slices.Equal(markers, []string{"cod_statement_immutable"}) {
		t.Fatalf("guard drift: %v %v", markers, err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	checkHistory(false)
}

func migrationSandbox(t *testing.T) (context.Context, *pgxpool.Pool) {
	t.Helper()
	dsn := os.Getenv("ORDER_CORE_TEST_DATABASE")
	if dsn == "" {
		t.Skip("ORDER_CORE_TEST_DATABASE is required for PostgreSQL migration coverage")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	t.Cleanup(cancel)
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	schema := "order_migration_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	name := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if _, err := admin.Exec(cleanup, "DROP SCHEMA "+name+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	return ctx, db
}

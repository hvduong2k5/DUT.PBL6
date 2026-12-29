package migrations

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestPromotionVersionFollowsSkuPricesProjection(t *testing.T) {
	plan, err := migrationPlan(migrationFiles)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan) < 14 || plan[12].name != "000013_sku_prices_projection.up.sql" || plan[13].name != "000014_promotion_checkout.up.sql" {
		t.Fatal("Promotion must follow the existing SKU prices projection at version 14")
	}
	expected := 1
	for _, step := range plan {
		if expected == 15 && step.version == 16 {
			expected++ // Marketing owns 15 and may still be on a separate branch.
		}
		if step.version == 15 && step.name != "000015_checkout_campaign.up.sql" {
			t.Fatal("version 15 is reserved for Marketing")
		}
		if step.version != expected {
			t.Fatal("migration versions must follow filenames", step)
		}
		expected++
	}
}

func TestMigrationPlanRejectsDuplicateVersion(t *testing.T) {
	_, err := migrationPlan(fstest.MapFS{
		"000009_case_decisions.up.sql":     {Data: []byte("SELECT 1;")},
		"000009_promotion_checkout.up.sql": {Data: []byte("SELECT 2;")},
	})
	if err == nil {
		t.Fatal("duplicate migration IDs must fail, not silently skip DDL")
	}
}

func TestMigrationPlanRejectsSkuPricesPromotionVersionCollision(t *testing.T) {
	_, err := migrationPlan(fstest.MapFS{
		"000013_sku_prices_projection.up.sql": {Data: []byte("SELECT 1;")},
		"000013_promotion_checkout.up.sql":    {Data: []byte("SELECT 2;")},
	})
	if err == nil {
		t.Fatal("SKU prices and Promotion must never share version 13")
	}
}

func TestApplyRunsPromotionAfterPreviouslyAppliedSkuPricesProjection(t *testing.T) {
	tx := &migrationTestTx{versions: map[int]bool{}}
	for version := 1; version <= 13; version++ {
		tx.versions[version] = true
	}
	if err := Apply(context.Background(), migrationTestDB{tx}); err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, sql := range tx.executed {
		if sql == GuestCartMerge || sql == SkuPricesProjection {
			t.Fatal("already applied Order DDL was replayed")
		}
		if sql == PromotionCheckout {
			count++
		}
	}
	if count != 1 || !tx.versions[14] || tx.commits != 1 {
		t.Fatal("SKU projection history must not skip Promotion DDL", count, tx.versions)
	}
}

type migrationTestDB struct{ tx *migrationTestTx }

func (d migrationTestDB) Begin(context.Context) (pgx.Tx, error) { return d.tx, nil }

type migrationTestTx struct {
	pgx.Tx
	versions                map[int]bool
	executed                []string
	commits                 int
	failDDL                 bool
	promotionPresent        bool
	incompatibleCareHistory bool
}

func (tx *migrationTestTx) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if sql == PromotionCheckout && tx.failDDL {
		return pgconn.CommandTag{}, errors.New("synthetic DDL failure")
	}
	tx.executed = append(tx.executed, sql)
	if sql == PromotionCheckout {
		tx.promotionPresent = true
	}
	if strings.HasPrefix(sql, "INSERT INTO order_migrations") {
		tx.versions[args[0].(int)] = true
	}
	return pgconn.NewCommandTag("OK"), nil
}

type migrationRow bool

func (r migrationRow) Scan(dest ...any) error { *dest[0].(*bool) = bool(r); return nil }
func (tx *migrationTestTx) QueryRow(_ context.Context, query string, args ...any) pgx.Row {
	if strings.Contains(query, "pg_attribute") {
		return migrationRow(tx.incompatibleCareHistory)
	}
	if strings.Contains(query, "to_regclass") {
		return migrationRow(tx.promotionPresent)
	}
	return migrationRow(tx.versions[args[0].(int)])
}
func (tx *migrationTestTx) Commit(context.Context) error   { tx.commits++; return nil }
func (tx *migrationTestTx) Rollback(context.Context) error { return nil }

func TestApplyRunsPromotionAfterPreviouslyAppliedF42Versions(t *testing.T) {
	tx := &migrationTestTx{versions: map[int]bool{}}
	for version := 1; version <= 11; version++ {
		tx.versions[version] = true
	}
	if err := Apply(context.Background(), migrationTestDB{tx}); err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, sql := range tx.executed {
		if sql == PromotionCheckout {
			count++
		}
	}
	if count != 1 || !tx.versions[12] || !tx.versions[13] || !tx.versions[14] || tx.commits != 1 {
		t.Fatal("version 9-11 history incorrectly skipped Promotion DDL", count, tx.versions)
	}
	tx.executed = nil
	if err := Apply(context.Background(), migrationTestDB{tx}); err != nil {
		t.Fatal(err)
	}
	for _, sql := range tx.executed {
		if sql == PromotionCheckout {
			t.Fatal("already applied version 14 ran twice")
		}
	}
}

func TestApplyDoesNotRecordFailedPromotionDDL(t *testing.T) {
	tx := &migrationTestTx{versions: map[int]bool{}, failDDL: true}
	for version := 1; version <= 11; version++ {
		tx.versions[version] = true
	}
	if err := Apply(context.Background(), migrationTestDB{tx}); err == nil {
		t.Fatal("DDL failure was swallowed")
	}
	if tx.versions[14] || tx.commits != 0 {
		t.Fatal("failed DDL was marked applied")
	}
}

func TestCareMigrationsFollowMergedPromotionWithoutChangingDevVersions(t *testing.T) {
	plan, err := migrationPlan(migrationFiles)
	if err != nil {
		t.Fatal(err)
	}
	names := map[int]string{}
	for _, step := range plan {
		names[step.version] = step.name
	}
	for i, name := range []string{
		"000016_care_return_holds.up.sql",
		"000017_care_return_admissions.up.sql",
		"000018_care_return_cancellations.up.sql",
		"000019_care_refund_requests.up.sql",
		"000020_cod_settlements.up.sql",
		"000021_staff_cod.up.sql",
		"000022_loyalty_delivery.up.sql",
	} {
		if names[16+i] != name {
			t.Fatal("Care migration ordering", plan)
		}
	}
}

func TestPreMergeCareVersion14HistoryRequiresExplicitReconciliation(t *testing.T) {
	tx := &migrationTestTx{versions: map[int]bool{}}
	for i := 1; i <= 16; i++ {
		tx.versions[i] = true
	}
	if err := Apply(context.Background(), migrationTestDB{tx}); err == nil || !strings.Contains(err.Error(), "pre-merge Care") {
		t.Fatal("ambiguous history accepted", err)
	}
	if tx.commits != 0 {
		t.Fatal("ambiguous history committed")
	}
}

func TestRejectLegacyCareBeforeApplyingAnyDDL(t *testing.T) {
	tx := &migrationTestTx{incompatibleCareHistory: true, promotionPresent: true, versions: map[int]bool{14: true, 15: true}}
	if err := Apply(context.Background(), migrationTestDB{tx}); err == nil || !strings.Contains(err.Error(), "pre-merge Care") || tx.commits != 0 || len(tx.versions) != 2 {
		t.Fatal("legacy Care history must stop upgrade", err)
	}
}

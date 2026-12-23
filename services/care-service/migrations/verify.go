package migrations

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrSchemaNotReady = errors.New("Care schema verification failed; run the matching authorized migration job before startup")

// Verify never applies/baselines/repairs migrations or reads business payloads.
// The shared lock serializes it with Apply; READ COMMITTED ensures a migration
// committed while waiting is visible in subsequent reads. Unknown newer history
// is rejected too: rolling back a binary requires an explicit compatibility plan.
func Verify(ctx context.Context, pool *pgxpool.Pool) error {
	return verify(ctx, pool, false)
}

// VerifyReviews checks the private rating ledger separately from the Care server.
func VerifyReviews(ctx context.Context, pool *pgxpool.Pool) error {
	return verify(ctx, pool, true)
}

func verify(ctx context.Context, pool *pgxpool.Pool, reviewDB bool) error {
	if pool == nil {
		return schemaError("database is unavailable")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	expected, err := inventory(reviewDB)
	if err != nil {
		return schemaError("embedded migration inventory is invalid")
	}
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted, AccessMode: pgx.ReadOnly})
	if err != nil {
		return schemaError("cannot open a read-only verification transaction")
	}
	defer func() {
		cleanup, done := context.WithTimeout(context.Background(), 3*time.Second)
		defer done()
		_ = tx.Rollback(cleanup)
	}()
	if _, err = tx.Exec(ctx, `SET LOCAL statement_timeout='5s'`); err != nil {
		return schemaError("cannot bound schema verification")
	}
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock_shared(hashtext('care-service-schema-migrations'))`); err != nil {
		return schemaError("schema migration lock is unavailable")
	}
	var schema, replicationRole string
	if err = tx.QueryRow(ctx, `SELECT current_schema(),current_setting('session_replication_role')`).Scan(&schema, &replicationRole); err != nil || schema == "" || strings.HasPrefix(schema, "pg_") || replicationRole != "origin" {
		return schemaError("a Care-owned schema and origin replication mode are required")
	}
	columns := requiredColumns
	if reviewDB {
		columns = reviewColumns
	}
	if err = verifyColumns(ctx, tx, schema, columns); err != nil {
		return err
	}
	// Qualify history to the first schema, never a fallback search_path relation.
	rows, err := tx.Query(ctx, `SELECT version,name,checksum_sha256 FROM `+pgx.Identifier{schema, "care_schema_migrations"}.Sanitize()+` ORDER BY version LIMIT $1`, len(expected)+1)
	if err != nil {
		return schemaError("cannot read migration history")
	}
	i := 0
	for rows.Next() {
		var version int64
		var name, checksum string
		if rows.Scan(&version, &name, &checksum) != nil {
			rows.Close()
			return schemaError("migration history is invalid")
		}
		if i >= len(expected) || version != expected[i].version || name != expected[i].name || checksum != expected[i].checksum {
			rows.Close()
			return schemaError("migration versions, names or checksums do not match this binary")
		}
		i++
	}
	err = rows.Err()
	rows.Close()
	if err != nil || i != len(expected) {
		return schemaError("migration history is missing or incomplete")
	}
	for _, guard := range []struct {
		table, trigger, function, body string
		kind                           int
	}{
		// tgtype: 27 = BEFORE UPDATE/DELETE ROW; 34 = BEFORE TRUNCATE STATEMENT.
		{"return_examination_inbox", "return_examination_inbox_guard", "protect_return_examination_inbox", embeddedGuardBody("000012_return_examination_inbox.up.sql", "protect_return_examination_inbox"), 27},
		{"return_examination_inbox", "return_examination_inbox_no_truncate", "protect_return_examination_inbox", embeddedGuardBody("000012_return_examination_inbox.up.sql", "protect_return_examination_inbox"), 34},
		{"return_examination_observations", "return_examination_observation_guard", "immutable_return_examination_observation", embeddedGuardBody("000012_return_examination_inbox.up.sql", "immutable_return_examination_observation"), 27},
		{"return_examination_observations", "return_examination_observation_no_truncate", "immutable_return_examination_observation", embeddedGuardBody("000012_return_examination_inbox.up.sql", "immutable_return_examination_observation"), 34},
		{"return_examination_rejections", "return_examination_rejection_guard", "immutable_return_examination_observation", embeddedGuardBody("000012_return_examination_inbox.up.sql", "immutable_return_examination_observation"), 27},
		{"return_examination_rejections", "return_examination_rejection_no_truncate", "immutable_return_examination_observation", embeddedGuardBody("000012_return_examination_inbox.up.sql", "immutable_return_examination_observation"), 34},
		{"return_disposal_inbox", "return_disposal_inbox_guard", "protect_return_disposal_inbox", embeddedGuardBody("000014_return_disposal_inbox.up.sql", "protect_return_disposal_inbox"), 27},
		{"return_disposal_inbox", "return_disposal_inbox_no_truncate", "protect_return_disposal_inbox", embeddedGuardBody("000014_return_disposal_inbox.up.sql", "protect_return_disposal_inbox"), 34},
		{"return_disposal_observations", "return_disposal_observation_guard", "immutable_return_disposal_observation", embeddedGuardBody("000014_return_disposal_inbox.up.sql", "immutable_return_disposal_observation"), 27},
		{"return_disposal_observations", "return_disposal_observation_no_truncate", "immutable_return_disposal_observation", embeddedGuardBody("000014_return_disposal_inbox.up.sql", "immutable_return_disposal_observation"), 34},
		{"return_disposal_rejections", "return_disposal_rejection_guard", "immutable_return_disposal_observation", embeddedGuardBody("000014_return_disposal_inbox.up.sql", "immutable_return_disposal_observation"), 27},
		{"return_disposal_rejections", "return_disposal_rejection_no_truncate", "immutable_return_disposal_observation", embeddedGuardBody("000014_return_disposal_inbox.up.sql", "immutable_return_disposal_observation"), 34},
		{"return_hold_revisions", "return_hold_revision_immutable", "immutable_return_hold_revision", "BEGIN RAISE EXCEPTION 'Return hold revisions are immutable'; END", 27},
		{"return_create_intents", "return_create_intent_immutable", "immutable_return_create_intent", "BEGIN RAISE EXCEPTION 'Return create intents are retained and immutable'; END", 27},
		{"return_create_intents", "return_create_intent_no_truncate", "immutable_return_create_intent", "BEGIN RAISE EXCEPTION 'Return create intents are retained and immutable'; END", 34},
		{"return_intake_cancellations", "return_intake_cancellation_immutable", "immutable_return_intake_cancellation", "BEGIN RAISE EXCEPTION 'Return intake cancellations are retained and immutable'; END", 27},
		{"return_intake_cancellations", "return_intake_cancellation_no_truncate", "immutable_return_intake_cancellation", "BEGIN RAISE EXCEPTION 'Return intake cancellations are retained and immutable'; END", 34},
		{"return_intake_fences", "return_intake_fence_guard", "guard_return_intake_fence", intakeGuardBody("guard_return_intake_fence"), 27},
		{"return_intake_fences", "return_intake_fence_no_truncate", "guard_return_intake_fence", intakeGuardBody("guard_return_intake_fence"), 34},
		{"return_create_intents", "return_intake_fence_initialize", "initialize_return_intake_fence", intakeGuardBody("initialize_return_intake_fence"), 5},
		{"return_cases", "return_case_intake_fence", "claim_return_intake_fence", intakeGuardBody("claim_return_intake_fence"), 7},
		{"return_intake_cancellations", "return_cancel_intake_fence", "claim_return_intake_fence", intakeGuardBody("claim_return_intake_fence"), 7},
		{"return_intake_release_jobs", "return_release_job_guard", "protect_return_intake_release_job", embeddedGuardBody("000010_return_intake_release_jobs.up.sql", "protect_return_intake_release_job"), 27},
		{"return_intake_release_jobs", "return_release_job_no_truncate", "protect_return_intake_release_job", embeddedGuardBody("000010_return_intake_release_jobs.up.sql", "protect_return_intake_release_job"), 34},
		{"return_pickup_jobs", "return_pickup_job_guard", "protect_return_pickup_job", embeddedGuardBody("000011_return_pickup_jobs.up.sql", "protect_return_pickup_job"), 27},
		{"return_pickup_jobs", "return_pickup_job_no_truncate", "protect_return_pickup_job", embeddedGuardBody("000011_return_pickup_jobs.up.sql", "protect_return_pickup_job"), 34},
	} {
		if guard.body == "" {
			return schemaError("embedded immutable history guard is invalid")
		}
		var valid bool
		err = tx.QueryRow(ctx, `SELECT EXISTS (
 SELECT 1 FROM pg_catalog.pg_trigger t
 JOIN pg_catalog.pg_class c ON c.oid=t.tgrelid
 JOIN pg_catalog.pg_namespace n ON n.oid=c.relnamespace
 JOIN pg_catalog.pg_proc p ON p.oid=t.tgfoid
 JOIN pg_catalog.pg_namespace pn ON pn.oid=p.pronamespace
 JOIN pg_catalog.pg_language l ON l.oid=p.prolang
 WHERE n.nspname=$1 AND c.relname=$2 AND t.tgname=$3 AND NOT t.tgisinternal
 AND t.tgenabled IN ('O','A') AND t.tgtype=$4 AND t.tgqual IS NULL
 AND t.tgnargs=0 AND t.tgattr=''::int2vector AND pn.nspname=$1
 AND p.proname=$5 AND p.pronargs=0 AND p.prorettype='pg_catalog.trigger'::regtype
 AND l.lanname='plpgsql' AND NOT p.prosecdef AND p.proconfig IS NULL
 AND btrim(p.prosrc,E' \t\n\r')=$6)`, schema, guard.table, guard.trigger, guard.kind, guard.function, guard.body).Scan(&valid)
		if err != nil || !valid {
			return schemaError("required immutable history guards are missing or changed")
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return schemaError("cannot complete schema verification")
	}
	return nil
}

func schemaError(reason string) error { return fmt.Errorf("%w: %s", ErrSchemaNotReady, reason) }

// These three reviewed guards use the literal CREATE FUNCTION form in 000009.
// Compare the catalog body to the embedded SQL rather than duplicating its logic.
func intakeGuardBody(name string) string {
	return embeddedGuardBody("000009_return_intake_fences.up.sql", name)
}
func embeddedGuardBody(file, name string) string {
	body, _ := files.ReadFile(file)
	_, rest, found := strings.Cut(string(body), "CREATE FUNCTION "+name+"() RETURNS trigger LANGUAGE plpgsql AS $$")
	if !found {
		return ""
	}
	value, _, found := strings.Cut(rest, "$$;")
	if !found {
		return ""
	}
	return strings.TrimSpace(value)
}

// Presence inventory for migrations 000001-000014, including the runner ledger.
// This is not a full DDL fingerprint: types, indexes, FK/check bodies and grants
// still require reviewed migration/deployment controls.
var requiredColumns = map[string]string{
	"return_examination_inbox":        "event_id payload_hash payload status attempts next_attempt_at failure_code received_at processed_at",
	"return_examination_rejections":   "topic partition_id offset_id content_hash failure_code received_at",
	"return_examination_observations": "inspection_id case_id decision_id request_id receipt_id event_id payload recorded_at projected_at",
	"qa_replacement_units":            "case_id decision_id warehouse_id sku available",
	"qa_replacement_events":           "case_id action actor_id command_key recorded_at",
	"return_disposal_inbox":           "event_id payload_hash payload status attempts next_attempt_at failure_code received_at processed_at",
	"return_disposal_rejections":      "topic partition_id offset_id content_hash failure_code received_at",
	"return_disposal_observations":    "proposal_id inspection_id case_id decision_id event_id revision payload occurred_at projected_at",
	"return_pickup_jobs":              "case_id decision_id status version attempts next_attempt_at lease_id lease_until failure_code confirmed_at created_at updated_at",
	"care_schema_migrations":          "version name checksum_sha256 applied_at",
	"idempotency_records":             "id actor_id operation idempotency_key request_hash resource_id response_status response_body created_at expires_at",
	"inbox_events":                    "event_id consumer_name event_type payload received_at processed_at failed_at last_error",
	"outbox_events":                   "id aggregate_type aggregate_id event_type topic partition_key payload traceparent created_at next_attempt_at attempts last_error published_at correlation_id",
	"audit_logs":                      "id actor_id action resource_type resource_id reason before_state after_state request_id trace_id created_at correlation_id",
	"media_files":                     "id owner_id purpose provider bucket object_key original_filename declared_mime_type detected_mime_type declared_size_bytes actual_size_bytes checksum_sha256 storage_etag status scan_status version created_at updated_at uploaded_at attached_at expires_at deleted_at",
	"media_scan_results":              "id media_id scanner scanner_version result details scanned_at",
	"media_references":                "id media_id aggregate_type aggregate_id created_by created_at",
	"media_finalizations":             "object_key media_id source_key state publish_before source_delete_after source_cleaned next_cleanup_at created_at",
	"support_tickets":                 "id code customer_id subject category priority status order_id assigned_staff_id assigned_queue first_response_due_at first_responded_at resolution_due_at resolved_at closed_at version created_at updated_at",
	"ticket_messages":                 "id ticket_id sender_id sender_type direction content delivery_status created_at",
	"ticket_internal_notes":           "id ticket_id author_id content created_at updated_at",
	"ticket_assignments":              "id ticket_id staff_id queue assigned_by reason assigned_at ended_at",
	"ticket_status_history":           "id ticket_id from_status to_status actor_id reason created_at",
	"ticket_sla_milestones":           "id ticket_id milestone_type due_at completed_at paused_at total_paused_seconds breached_at created_at updated_at near_breach_alerted_at breach_alerted_at",
	"return_cases":                    "id code customer_id order_id linked_ticket_id parent_case_id requested_resolution reason_code customer_note status order_snapshot source_contract_version source_captured_at return_eligible_at eligibility_expires_at version created_at updated_at closed_at",
	"return_case_lines":               "id return_case_id order_line_id product_id sku product_name purchased_quantity previously_committed_return_quantity requested_quantity refundable_ceiling_minor refundable_unit_ceiling_minor currency source_snapshot source_captured_at created_at",
	"return_evidence":                 "id return_case_id return_case_line_id media_id submitted_by created_at",
	"return_decisions":                "id return_case_id decision_version outcome decided_by reason_code reason return_required approved_total_minor authoritative_ceiling_minor currency source_snapshot source_captured_at decided_at",
	"return_decision_lines":           "id return_case_id return_decision_id return_case_line_id outcome approved_quantity approved_amount_minor reason_code",
	"return_status_history":           "id return_case_id from_status to_status actor_id reason created_at",
	"returned_goods_tracking":         "id return_case_id return_decision_id status reverse_shipment_id inspection_id disposition version created_at updated_at received_at inspected_at",
	"refund_obligations":              "id return_case_id return_decision_id order_id original_payment_reference method status approved_amount_minor authoritative_ceiling_minor currency executor_reference failure_code version created_at updated_at requested_at completed_at attempts next_attempt_at lease_id lease_until",
	"refund_status_history":           "id refund_obligation_id from_status to_status event_id actor_id reason created_at",
	"return_supplements":              "id return_case_id submitted_by message file_ids created_at",
	"return_hold_revisions":           "case_id revision order_id active occurred_at",
	"return_create_intents":           "customer_id key_hash request_hash case_id payload created_at",
	"return_intake_fences":            "case_id state",
	"return_intake_cancellations":     "case_id actor_id reason key_hash created_at",
	"return_intake_release_jobs":      "case_id order_id status version attempts next_attempt_at lease_id lease_until failure_code confirmed_at created_at updated_at",
}

var reviewColumns = map[string]string{
	"review_ticket_links":    "review_id ticket_id ticket_code actor_id review_version command_key linked_at existing",
	"review_catalog_ratings": "product_id sku_code review_count star_sum version synced_at",
	"care_schema_migrations": requiredColumns["care_schema_migrations"],
	"outbox_events":          requiredColumns["outbox_events"],
	"product_review_photos":  "id owner_id upload_key size_bytes mime sha256 created_at expires_at status preview review_id moderator_id reason decision_key decision_hash decided_at",
	"product_reviews":        "id principal_id order_id order_line_id product_id sku_code rating comment visibility seller_reply version created_at updated_at",
	"product_review_history": "review_id version actor_id action reason rating comment seller_reply visibility idempotency_key request_hash recorded_at",
	"product_rating_totals":  "product_id sku_code version review_count star_sum",
}

func verifyColumns(ctx context.Context, tx pgx.Tx, schema string, requiredColumns map[string]string) error {
	var tables, columns []string
	var names []string
	for name := range requiredColumns {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		for _, column := range strings.Fields(requiredColumns[name]) {
			tables = append(tables, name)
			columns = append(columns, column)
		}
	}
	var valid bool
	err := tx.QueryRow(ctx, `SELECT NOT EXISTS (
 SELECT 1 FROM unnest($2::text[],$3::text[]) expected(table_name,column_name)
 WHERE NOT EXISTS (SELECT 1 FROM pg_catalog.pg_class c
 JOIN pg_catalog.pg_namespace n ON n.oid=c.relnamespace
 JOIN pg_catalog.pg_attribute a ON a.attrelid=c.oid
 WHERE n.nspname=$1 AND c.relname=expected.table_name AND c.relkind='r' AND c.relpersistence='p'
 AND a.attname=expected.column_name AND a.attnum>0 AND NOT a.attisdropped))`, schema, tables, columns).Scan(&valid)
	if err != nil || !valid {
		return schemaError("required Care tables or columns are missing")
	}
	return nil
}

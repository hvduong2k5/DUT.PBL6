# Inventory migration and demo jobs

Updated: 2026-11-21.

Addendum 2026-12-05 (CARE-RETURN-058-B1): additive 000015 creates immutable
`inventory_return_disposal_access` for audited native reads/original replay.
Run the migration job before the matching binary even with the feature disabled;
Verify checks required columns and enabled immutable/no-truncate guards.
SQL 000001-000014 is unchanged. Populated access evidence prevents rollback;
empty disposable rollback order is 000015 then 000014 then older dependencies.

Native planning uses independent `INVENTORY_RETURN_DISPOSAL_ENABLED=false`, the
existing private admin bind/staff RS256 issuer/audience/key and pinned receiving
warehouse. GET disposal requires dedicated VIEW; POST proposal/decision additionally
requires exact WAREHOUSE PROPOSE/APPROVE (not GLOBAL write authority). Identity V38
adds catalogue only. Review assignments, PermissionSync/refresh sessions and
perform isolated/staging acceptance before any activation; no grants are automatic.
Original actor/key/body replay is authorized again and audited before returning
the frozen receipt. A different manager-authorized actor approves/rejects, but
approval does not execute destruction. No completion API/permission or peer event
exists yet: completion must be implemented with atomic result/outbox enrollment.
No Identity/Web relay, UI, stock/QC change, refund or live DB operation is added.

Addendum 2026-12-05 (CARE-RETURN-058-A): additive 000014 creates inactive immutable
return-disposal command, proposal, decision, completion and private audit journals.
Run the authorized migration job before the matching binary: Verify requires all
columns, exact guard function bodies and enabled trigger attributes even while
there is no disposal API. SQL 000001-000013 remains unchanged. No startup migration,
stock adjustment, batch QC change, event publisher or staff grant is introduced.

Warehouse worker proposes; a different authorized manager approves/rejects;
approval is not completed destruction. The foundation restricts whole-plan
completion to the original proposer and requires record/reference, reason and
times. Attachments are not required. A proposal may select a subset of received
units; partial/uncertain execution of an approved plan or executor reassignment
requires reviewed reconciliation, not a false completion or blind resubmission.
Commands and audit commit atomically. Actor IDs are evidence, not authentication:
do not expose direct SQL as an employee API. Scoped native authorization and
canonical replay responses are next; no operator procedure for ad-hoc journal
inserts is authorized by this migration. No disposal result/outbox is wired yet.

All five tables reject UPDATE/DELETE/TRUNCATE; populated evidence blocks down
migration. Empty disposable rollback order starts with 000014 before 000013.
Never delete evidence, disable guards or edit migration history to downgrade.
As usual, reusing an older binary against a newer schema is not a supported
alternative to reviewed migration/release coordination.

Addendum 2026-12-04 (CARE-RETURN-051): additive 000013 creates a separate mutable
`inventory_return_event_deliveries` transport journal, keyed by immutable event ID.
Run the migration job before the matching binary; Verify requires its columns even
when dispatch is disabled. SQL 000001-000012/checksums are unchanged. Existing
retained events are enrolled as PENDING without publishing; new examination/event/
audit/delivery enrollment commits atomically. The worker can also enroll missing
legacy-binary rows in bounded batches. No source payload/status/audit is rewritten.
Populated delivery or retained source evidence prevents down migration. Empty
rollback order is 000013 before 000012; never delete evidence to force downgrade.

`INVENTORY_RETURN_EVENT_DELIVERY_ENABLED=false` by default, independent of staff
HTTP gates. Enable only after private `inventory.return-examinations.v1` topic/ACL,
replication/durability and consumer/historical acceptance. Explicit valid brokers
required; no log-only success, auto topic creation or stock-outbox/topic fallback.
Partition key case_id. Bounded row-locked acknowledged sends with 1/2/4/8/16/32/64s
backoff, 8 persisted attempts then FAILED; poison evidence fails without publishing.
Crash/DB failure after broker ack may resend the same ID/content, so consumer inbox
dedupe is mandatory. Cancellation rolls back unfinished transport transaction and
shutdown waits before closing producer/DB. A FAILED row is retained for diagnosis;
no audited terminal redrive tool is provided yet. Do not reset by ad-hoc SQL,
change IDs/content or treat transport PUBLISHED as Care application/refund proof.

Addendum 2026-12-04 (CARE-RETURN-048): no Inventory SQL/checksum changes. Separate
default-off INVENTORY_RETURN_EXAMINATIONS_ENABLED exposes 047 via native private
employee GET/POST only. RETURN_GOODS_INSPECTION_VIEW and RETURN_GOODS_INSPECT require
GLOBAL or matching pinned receiving warehouse. Identity V37 is catalogue-only,
no automatic role/assignment grants. Recheck Identity versions with concurrent
branches before merge/deploy; later approve IAM policy, PermissionSync and refresh.
No publisher, stock/disposition executor, Care projection or money movement.
See shared admin contract and Care runbook. Do not enable from migration presence.

Addendum 2026-12-04 (CARE-RETURN-047): additive 000012 creates inactive examination,
access-audit and independent immutable return-event outbox tables. A repository
transaction binds the approved registration, retained custody receipt, warehouse,
actor and original command; factual category counts exactly partition received
retail counts. Status RECORDED_PENDING_DISPOSITION / QUARANTINE never authorizes
stock, food-safety release or refunds. No runtime route/caller/CLI, publisher or
Care projection is wired; do not expose repository methods without 048 inspection
permission/scope review. Existing stock outbox workers must not consume this journal.

Use the matching inventory-migrate binary before the matching server release;
Verify checks new tables, enabled immutable triggers and raise-only function body.
000001-000011 SQL files/checksums remain unchanged. Down refuses any examination,
access audit OR event evidence; never delete evidence/history to bypass rollback.
Default-off feature flags do not bypass startup schema verification. The migration
round-trip test removes 000012 before 000011/000010 in a disposable empty schema.
Runtime roles must not own these objects or hold DDL/TRUNCATE bypass privileges.
No live migration/deployment is performed by implementation/testing.

Addendum 2026-12-04 (CARE-RETURN-044): no schema/history/checksum change. Separately
default-off custody service projection reads 000010/000011 with a read-only
repeatable-read transaction. Only minimal receipt/count/location/time is disclosed;
Care audits employee access before requesting it. Never fabricate an Inventory
employee audit from the service credential. No native warehouse command or stock
authority is granted to Care. See Care runbook for gates and acceptance limits.

Addendum 2026-12-04 (CARE-RETURN-043): 000011 adds only immutable retail-return
custody receipts/access audit, with FK to 000010 registrations. No stock receipt,
batch/material conversion, movement, reservation or outbox writes. Server Verify
checks tables plus enabled UPDATE/DELETE guards/function; down refuses retained
custody OR access audit. Prior SQL files/checksums remain unchanged. Coordinate
matching migrate/binary rollout and rollback; never delete evidence/history.
Native employee receiving is independently disabled by INVENTORY_RETURN_GOODS_ENABLED.
Explicit pinned receiving warehouse/RSA staff config and new scoped catalogue
permissions (Identity V36, no role grants) are required before activation. See
the Care runbook for custody/retry limits, DB privilege restrictions and acceptance.

Addendum 2026-12-04 (CARE-RETURN-040): additive 000010 creates only
inventory_return_inspection_requests plus an immutable UPDATE/DELETE guard.
000001-000009 remain unchanged (000007 is still intentionally not a schema
migration). Apply with inventory-migrate; server Verify now also checks this
journal/guard. Rollback refuses retained requests. Never delete journal/history
rows to bypass the guard. Existing older binaries reject unknown applied migration
versions; coordinate migration and binary rollout/rollback using a matching release.

The new independent INVENTORY_RETURN_INSPECTIONS_ENABLED=false listener accepts
Care registration and bound receipt reads only; see the Care operations runbook.
No warehouse receipt/inspection, stock movement, batch provisioning, unit
conversion, outbox event or refund is introduced by registration. A retail SKU
label is not an Inventory material/batch key. Private token/TLS/network setup and
warehouse/inspection commands remain separate release work.

All environments use the same image and binaries. Only environment variables and
job commands differ. The server verifies schema read-only and never migrates or
seeds. No deployment command should run a destructive SQL seed.

## Commands

Set DB_URL to the intended Inventory database. Run from services/inventory-service:

```sh
go run ./cmd/migrate
# Optional demo job; default is disabled, including when DB_URL is absent.
INVENTORY_SEED_DEMO=true go run ./cmd/seed-demo
go run ./cmd/server
```

Both Dockerfiles package /app/inventory-migrate, /app/inventory-seed-demo, and
/app/inventory-service. On Docker/Coolify run migration and optional seed as
separate jobs, overriding the image ENTRYPOINT to the corresponding binary.
Wait for each job to exit successfully before starting the server. The Coolify
server entrypoint is a wrapper for secrets; passing arguments to that wrapper
does not select another job. Production leaves INVENTORY_SEED_DEMO unset/false.

## Existing manually migrated databases

Back up and stop stock writers for this one-time transition. Confirm the exact
original migrations 000001–000005 were already applied, then run:

```sh
go run ./cmd/migrate baseline
go run ./cmd/migrate
```

Baseline records checksums without replaying SQL. It checks key tables, the batch
version column, and the stock function; presence checks cannot prove historical
SQL contents. Baseline refuses a database already containing migration history.
Do not use it on a partial schema. A DB with manual 000006 must first have its
history reconciled by an operator; this baseline only attests 000001–000005.

000007 was an unreleased demo-only migration in earlier versions of PR #118. It
is removed from the schema set, its number remains reserved, and demo SQL now
belongs to internal/seed. New schema changes use 000008. Never renumber 000008 to
fill the gap. Migrations 000001–000006 are unchanged. If an earlier PR build was
used to record 000007 in a test DB, the new runner deliberately rejects that
unknown history entry. Inspect/back up that DB and reconcile its history before
switching builds; do not overwrite checksums or rerun old DDL. Existing demo data
is retained, and existing SKUs are skipped by the optional seed job.

## Runner guarantees

Embedded *.up.sql files execute lexically in one transaction protected by an
advisory lock (2026112101). inventory_schema_migrations tracks version, checksum,
and applied_at. SHA-256 normalizes CRLF to LF for Windows/Linux parity. Matching
checksums skip. Duplicate versions, history gaps, unknown versions, and checksum
mismatches fail. Any pending migration failure rolls back the whole batch.
Server Verify also probes required receipt/batch columns to catch partial schema
changes even if an operator recorded incorrect history. The migration job can
wait up to five minutes; the server only checks and never competes for DDL locks.

There is no automatic schema down command. For an approved rollback, stop stock
writers, lock 2026112101 transactionally, apply the latest matching down SQL, and
remove only its history row in that same transaction. 000008 refuses rollback
once canonical receipt evidence or nullable-date batches exist. Never delete
business records merely to force rollback.

## Optional demo data

INVENTORY_SEED_DEMO=true is required by the seed CLI for both up and down:

```sh
INVENTORY_SEED_DEMO=true go run ./cmd/seed-demo
INVENTORY_SEED_DEMO=true go run ./cmd/seed-demo down
```

A single VALUES list defines 40 OM-* finished-good SKUs and 2,600 physical units.
Inventory seed does not create Catalog products or images. Existing SKUs (even
stock 0 or a different warehouse) are skipped with notices and never replenished.
Concurrent jobs serialize. Stock snapshots intentionally emit two absolute
versions per newly seeded SKU (80 outbox events for a fresh seed). Snapshot
versions remain monotonic across a reviewed rollback and later reseed while the
outbox history is retained; do not purge that history during this demo lifecycle.

Dates are synthetic: manufacture = first seed date minus 7 days, expiry = first
seed date plus 90 days. Reruns do not refresh dates. After expiry, stock becomes
unsellable as intended; create a fresh disposable demo DB for a new demo cycle.
The ACTIVE state is appropriate with 90 days remaining (near-expiry is <=45 days).

Rollback requires stopping all stock writers. It refuses changed quantities,
status/version, extra batches, reservations, adjustments, receipts, or procurement
references. It emits a higher-version zero snapshot before deleting owned rows,
keeps outbox/audit history, and preserves all preexisting rows. The old
migrations/seed_sample_data.sql has been removed; use cmd/seed-demo instead.
infra/scripts/init-inventory-data.ps1 uses the same runner and accepts -SeedDemo.

Catalog handoff remains separate: Downloads/V12__seed_pbl6_demo.sql was supplied
to the Catalog owner. It is not merged by this PR and its migration number must
be rechecked there. Before a storefront demo, that owner must load the matching
40 OM-* SKU definitions and prices. Until then, Inventory stock alone cannot make
those products appear in the storefront. Nine demo weights and stock/dates remain
synthetic; images are deferred.

## Test commands

Use a disposable PostgreSQL 16 database, set INVENTORY_TEST_DB_URL, then:

```sh
python ../../scripts/test-inventory-procurement-contract.py
go test ./...
go test -race -count=1 ./...
```

CI provisions PostgreSQL, validates the canonical fixture with JSON Schema, runs
migrate twice, confirms default seed inserts nothing, runs explicit seed twice,
and executes race/integration tests. Tests create isolated schemas. DB tests
skip when INVENTORY_TEST_DB_URL is absent; CI always supplies it. Procurement is
now present in this repository. Run its isolated producer-to-consumer check with
`services/procurement-service/scripts/run-receiving-integration.ps1` (see the
Procurement README for revision selection and prerequisites). This local check
does not replace deployment acceptance with live warehouse and SKU mappings.

Monitoring: set INVENTORY_METRICS_ADDR to a private listener, scrape /metrics and
check /readyz. Group lag polls committed versus end offsets every 15 seconds;
-1 means no complete sample is available (including an uninitialized group).
Use broker ACLs allowing topic metadata and group offset reads. Schedule
SELECT inventory_prune_procurement_inbox(now()-interval '90 days') daily; this
only removes inbox rows backed by permanent receipt evidence. Replayed receipts
remain deduplicated after pruning. DLQ retention is 90 days; inspect/replay before
expiry, retaining original source/id/receipt_id and reconciling stock first.

## Review repair plan and implementation — 2026-11-21

1. Preserve event identity independently of inbox retention; normalize numeric hashes.
2. Strengthen baseline and Verify checks for required tables, functions and enabled triggers.
3. Align unit spelling/precision/range in the canonical JSON Schema and consumer;
   ignore other Procurement event types on the shared topic without DLQ pollution.
4. Add an audited QC release operation, then rerun regression and integration gates.

Implemented in 000009 (000001–000008 are not edited). The permanent
procurement_event_ledger retains source/event ID/hash even after inbox pruning.
It backfills retained inbox evidence from the older release; IDs whose inbox rows
were already deleted cannot be reconstructed. No migration can recover that lost
history. Before enabling pruning after an upgrade, reconcile the older deployment's
pruned period from retained producer/DLQ evidence. Legacy hashes remain readable;
retained original receipt payloads allow semantic comparison of numeric replays.
New hashes compare exact numeric values, so 2.5 and 2.50 are equivalent. Alias
inbox rows can now be pruned while their permanent identity proof stays intact.

### Privileged QC release job

The same image also packages /app/inventory-qc-release. This is an internal
operations command, not a staff REST API. Only a dedicated DB login that is a
member of inventory_qc_operator may execute it. A DBA provisions this NOLOGIN
role and grants the dedicated login only the needed schema usage, SELECT on
Inventory tables/history, UPDATE of batches/inventory_items, and INSERT on
inventory_qc_releases/outbox_events, plus required function execution. Do not
share the migration/superuser credential with staff or use it as a public API.
The migration deliberately does not create cluster-wide roles or grant membership.

```sql
-- DBA setup, once; replace the login with your actual restricted operations login.
CREATE ROLE inventory_qc_operator NOLOGIN;
GRANT inventory_qc_operator TO inventory_qc_job_login;
-- Grant object privileges in the intended Inventory schema as described above.
```

```sh
/app/inventory-qc-release --actor <employee-uuid> --warehouse <warehouse-uuid> \
  --batch <batch-uuid> --expected-version 1 \
  --manufactured 2026-11-20 --expires 2027-02-20 \
  --reason 'QC certificate reference' --idempotency-key qc-release-unique-key
```

Supply verified dates and an accountable employee UUID. DB-role membership is the
command's authorization boundary; actor is an audited operator-supplied identity,
not a signed staff session. The job rejects warehouse/version/state mismatch,
invalid dates and key reuse with different data. It locks item before batch,
updates QUARANTINE to ACTIVE/NEAR_EXPIRY without changing physical stock, records
request/result/reason/warehouse atomically, and emits normal versioned stock
snapshots. An identical retry returns the original result. The 000009 down refuses
to remove permanent event/QC evidence. API-driven QC can be added later with the
normal permission-and-scope contract workflow; it is not exposed by this command.

Concrete grants (run as DBA in the intended schema; replace public/login if needed):

```sql
GRANT USAGE ON SCHEMA public TO inventory_qc_operator;
GRANT SELECT ON ALL TABLES IN SCHEMA public TO inventory_qc_operator;
GRANT UPDATE (mfg_date,exp_date,status) ON public.batches TO inventory_qc_operator;
GRANT UPDATE (inventory_version) ON public.inventory_items TO inventory_qc_operator;
GRANT INSERT ON public.inventory_qc_releases,public.outbox_events TO inventory_qc_operator;
GRANT EXECUTE ON FUNCTION public.inventory_emit_stock_snapshot(text),
 public.inventory_stock_snapshot_trigger(),public.inventory_batch_revision(),
 public.inventory_sellable_quantity(text,timestamptz) TO inventory_qc_operator;
```

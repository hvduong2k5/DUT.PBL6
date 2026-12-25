# Care Service Operations Runbook

## Shared migration order for #117, #177 and #190

Use the combined migration artifact for #117, #177 and #190. Verify the
following order on each database before starting the matching services.

| Database | Existing dev | Marketing #117 | Traceability #177 | Care #190 |
| --- | --- | --- | --- | --- |
| Identity | through V32 | V33–V36 | V37 | V38–V43 (Ticket, Return, Evidence, Custody, Examination, Disposal) |
| Order | through 000014 | 000015 (checkout campaign) | none | 000016–000018 (hold, admission, cancellation) |

Before upgrade, inspect Flyway scripts, versions and checksums and compare
Order's ledger with its schema. Stop if older Care builds occupy Identity
V33–V38 or Order 000015–000017, or if V37 ran ahead of Marketing. Require
reviewed reconciliation for persistent databases. Never rewrite ledgers,
run repair, baseline or enable out-of-order execution to bypass validation.
Only recreate a confirmed disposable DB. Keep historical SQL bytes intact.
After migration, validate Flyway and rerun both runners to confirm no changes.
Verify checkout_operations.campaign_id (uuid) and all three Care tables.
This allocation supersedes historical numbering notes above.

This section is an opt-in release gate, not authorization to deploy or enable.

## Ticket production rollout and rollback (2026-12-16)

These steps supersede older migration numbers and scanner defaults below.
Keep both Ticket flags false until the indicated checkpoints. Keep Return,
examination and disposal features off throughout this Ticket exercise.

1. Record the deployed revisions, back up the databases and private objects,
   and restore a copy without workers. Reconcile the migration ledgers with
   the release before proceeding. Use the existing Inventory job through
   000015, Order Apply through 000018 (Promotion must own 000014), Identity
   Flyway through V43 and the matching standalone care-migrate through
   000012. Each owns a separate database. These are per-service prerequisites,
   independent of the order between databases. Repeat the jobs and expect
   zero new migrations. Never reassign an applied version. If history differs,
   stop and investigate. Grant Care runtime SELECT only on care_schema_migrations
   and no schema CREATE. Use a separate migration credential.
2. Provision the configured KAFKA_CARE_TOPIC (default care.events.v1) with
   a healthy leader, appropriate replication, producer ACLs and monitoring.
   Check topic metadata before startup. PostgreSQL and bucket readiness alone
   can stay green while the outbox is accumulating retries.
3. Set ENVIRONMENT=production. Explicitly supply DATABASE_URL, KAFKA_BROKERS,
   S3_ENDPOINT, S3_PUBLIC_ENDPOINT, S3_BUCKET, S3_ACCESS_KEY and S3_SECRET_KEY.
   Use a private pre-created bucket, S3_USE_SSL=true and S3_AUTO_CREATE_BUCKET=false.
   Trust the issuing CA and verify both DNS names. Use a dedicated service
   credential scoped to the bucket and care/* objects. Deny anonymous reads
   and writes. Allow only the storefront origin for browser PUT with Content-Type
   and X-Amz-Meta-Sha256. Check a disallowed origin too. Mount writable, bounded
   /tmp for UID 10001 on read-only containers. Size it for concurrent 100 MiB
   captures. The startup write probe does not reserve disk space.
4. Run clamd in UTC. See services/care-service/deploy/clamav/clamd.conf.example.
   Install verified official databases before startup, run FreshClam regularly
   and monitor reloads and age. Share /run/clamav with the Care process using
   the socket group. Set SCANNER_MODE=clamav, CLAMAV_NETWORK=unix,
   CLAMAV_ADDRESS=/run/clamav/clamd.sock and CLAMAV_ALLOW_INSECURE_TCP=false.
   CLAMAV_MAX_SIGNATURE_AGE defaults to 72h in production and can be tightened
   to a positive duration up to 72h. Startup and each scan check the daemon
   VERSION daily timestamp. Missing, stale or future metadata blocks scanning.
   VERSION alone cannot prove the provenance or completeness of definitions.
5. Start Care and verify /health/ready, then set IDENTITY_CARE_API_ENABLED=true
   only on the intended Identity deployment with a trusted HTTPS upstream and
   matching private CARE_INTERNAL_TOKEN / IDENTITY_CARE_INTERNAL_TOKEN
   (at least 32 bytes). Leave the Web flag off. With a designated test customer
   verify authentication, list, direct signed upload, CLEAN completion, Ticket
   creation, owner download and denial for a different customer.
6. Before enabling Web, use a read-only psql session against Care. Set
   ticket_id to the new smoke ticket UUID and expected_topic to KAFKA_CARE_TOPIC.
   Require one matching publication, no overdue backlog and broker confirmation.
   If pending, restore broker/topic access and wait for normal retry. Never edit
   published_at, reset attempts or create a replacement ticket to clear this check.

```sql
BEGIN READ ONLY;
SELECT count(*) = 1 AND count(published_at) = 1 AS smoke_published
FROM outbox_events
WHERE aggregate_id = :'ticket_id'::uuid::text
  AND event_type = 'vn.omama.care.ticket.created.v1'
  AND topic = :'expected_topic';
SELECT count(*) AS overdue_events
FROM outbox_events WHERE published_at IS NULL AND next_attempt_at < now();
COMMIT;
```

7. Set CARE_TICKETS_ENABLED=true last with CUSTOMER_SUPPORT_API_MODE=live.
   Verify the actual user session, upload, access control and ticket detail.
   Confirm attachments require a clean result. Perform fault injection and
   custom-signature tests only in isolated staging.
8. Roll back Web first, verify legacy Support and hidden media routes, then
   disable Identity after draining requests. Keep the publisher and cleanup
   workers running until pending work is reconciled. Preserve the ledger,
   evidence, outbox and private objects. Do not run down migrations.

## PR review checkpoint - 2026-12-06: safe Ticket rollout and media recovery

Web customer Ticket is independently opt-in: `CARE_TICKETS_ENABLED=false` by
default. Missing/false/invalid values keep the existing support request/detail
UI and `CUSTOMER_EXTENSIONS_UPSTREAM_URL` adapter; this is not production mock
mode. The new Care-only list/media endpoints are unavailable while off. Exact
true switches the UI and API together at request time. Never fallback to legacy
after a failed or uncertain Care write. Explicit `CUSTOMER_SUPPORT_API_MODE=mock`
remains local-only and cannot enable mock in production.

CD currently deploys Web without automatically provisioning/deploying Care.
Do not enable the Web flag merely because this PR merges. First deploy/migrate
Care through the reviewed infrastructure process, verify private storage/CORS,
real scanner, private service credential and Identity's Care URL/session binding,
enable `IDENTITY_CARE_API_ENABLED` in that verified environment, and smoke-test
authenticated Ticket read/create and media completion. Enable the Web flag last.
This checkpoint adds no Care CD target, permission grant or production activation.

Completion is synchronous: byte copy/verification/ClamAV use the existing 120s
operation cap. Exact canonical POST native media complete gets a 125s request
context and 130s socket-write deadline; ordinary routes retain 15s context / 20s
write deadline. Read/header deadlines and upload TTL/ownership/security are unchanged.
`IDENTITY_CARE_MEDIA_COMPLETE_TIMEOUT_SECONDS=150` (accepted 135..155) applies only
to Ticket/Return complete routes, including the async future wait. Web complete
relay waits up to 180s; other Identity/Web calls remain 10/12s. Check actual ingress/
proxy request and response timeouts exceed these budgets before enabling; no
deployment-side timeout has been changed by this fix.

The Ticket browser retains a RAM-only per-file upload job, original session-create
and completion keys, file_id and confirmed PUT marker. A 422 MEDIA_UNSAFE
requires removal or replacement. The browser offers no retry for that file.
A 503 MEDIA_SCAN_UNAVAILABLE, timeout or invalid reply leaves an unverified entry
with manual retry or removal. After a confirmed PUT, retry the same completion
with the original file_id and key before expiry, without another upload.
Only matching owner/purpose/size/MIME and READY/CLEAN release an attachable ID.
Creation/reply stay blocked while an unverified attachment remains. Manual removal
abandons the local job; unmount aborts it. No browser persistence, automatic polling,
scanner bypass or TTL extension. Lost page memory requires normal recovery or
cleanup, not treating an uncertain upload as attached.

## Isolated examination HTTP chain (CARE-RETURN-056)

This is local opt-in verification, not deployment or permission to activate gates.
Use **only disposable PostgreSQL** for both `CARE_TEST_DATABASE_URL` (Go DSN) and
`IDENTITY_TEST_JDBC_URL` (JDBC URL), with `IDENTITY_TEST_DB_USER` and
`IDENTITY_TEST_DB_PASSWORD`. Do not pass production/shared DB credentials. The
runner creates random schemas, applies the existing migrations and removes schemas
on normal teardown. It does not provision PostgreSQL itself or modify live history.

Install existing Web dependencies and JDK21/Gradle/Go/Node first. Gradle runs offline,
so dependencies must already be cached through the approved development setup.
From repository root, with disposable test variables configured:

```powershell
python scripts/test-care-examination-http-chain.py --disposable-db --gradle <path-to-gradle>
```

It builds production Next by default. `--skip-web-build` is permitted only with an
existing build matching the current Web source. Do not run concurrent Next builds
or Identity Gradle tests against the same checkout/output directory. Windows must
allow loopback child-process traffic and termination of the exact owned process
tree. On Windows the runner uses taskkill with the owned PID, never a process-name
kill. Test JVMs use UTC to avoid host timezone aliases missing in a PostgreSQL image.

The Go test fixture uses real Care router/repository/inbox/audit and a random
migrated schema; the Spring random-port fixture uses real HTTP/security/session
store, IAM/profile and relay with an independently migrated Identity schema.
Production Next reads through those listeners with identity-bff and OIDC cookies.
Synthetic JWT decoding/IdP, Order/Shipping facts and examination input are deliberate.
No real login, Inventory producer/broker, browser UI or financial flow is certified.

Coverage: gates, unauthenticated/invalid/revoked session, insufficient scope,
removed VIEW permission, inactive principal, query/key/write rejection, missing
case, audited null/observed projections, audit-write failure and no stale response.
Native Care receives only the trusted fixture bearer, no browser spoof headers or
session cookie. Denied reads create no read audit; successful reads do. Case and
refund-obligation counts remain unchanged; this is not a stock/disposition command.

Private synthetic logs/metadata are retained under ignored
`.tmp/care-examination-chain-*`; metadata contains fixture-only session/control
references and must not be published as production evidence. Failures point to
`identity.log`, `web-chain.log`, `care.log` and the Identity JUnit XML. Normal/failure
teardown sends a stop marker to Care, closes owned listeners and drops test schemas.
Forced process termination cannot guarantee application cleanup: discard that
disposable database/container instead of manually repairing migration history.
The runner is not yet wired as a required hosted CI gate. Keep production flags off.

## Staff examination display (CARE-RETURN-055)

Keep `ADMIN_CARE_EXAMINATION_READ_ENABLED=false` until acceptance. The Web parent
`ADMIN_CARE_RETURNS_ENABLED` gate, existing employee access gates, Identity parent
Care/staff Return gates, `IDENTITY_CARE_STAFF_EXAMINATION_READ_ENABLED` and native
`CARE_RETURN_EXAMINATION_READ_ENABLED` must also permit the read. Event consumption
is independently gated; enabling a display does not produce Inventory results.
Use the existing trusted `IDENTITY_UPSTREAM_URL` and approved private upstream
network; do not expose native Care or Inventory credentials to the browser.

Panel: `/admin/care/returns`, manual case UUID lookup. BFF: GET
`/api/admin/care-returns/cases/{caseID}/examination`. Existing employee login is
unchanged. No query/body/key, redirect, retry or spoofed actor forwarding. Next
may normalize an empty question mark; the upstream URL contains no query.
Responses are no-store and schema-checked; current matching employee VIEW is
rechecked after fetching. Data is memory-only and cleared on case/identity/
permission changes, hide/pagehide and unmount. Numeric Retry-After only disables
manual lookup temporarily, never schedules a request. Null/404/error does not
prove that goods have not been physically inspected.

Counts remain quarantined/pending disposition: intact is not a safety/QC verdict,
stock release, refund quantity or financial authority. No buttons perform those
operations. Disabling the flag requires the normal Web rollout; open pages must
be closed/refreshed as part of access removal, not treated as remotely erasable
screenshots. Local Web tests do not replace actual browser/session/HTTP-chain
acceptance. Task 056 is isolated HTTP proof; keep all runtime gates off meanwhile.

## Identity examination relay (CARE-RETURN-054)

Keep `IDENTITY_CARE_STAFF_EXAMINATION_READ_ENABLED=false` until acceptance.
Existing `IDENTITY_CARE_API_ENABLED` and `IDENTITY_CARE_STAFF_RETURNS_ENABLED`
must also be enabled before this relay can be used. Native Care
`CARE_RETURN_EXAMINATION_READ_ENABLED` remains separately gated; configure the
existing Identity Care origin (origin only, HTTPS preferred; private HTTP needs
explicit opt-in). Do not enable these gates merely because code is merged.

GET `/api/v1/admin/care-returns-api/cases/{caseID}/examination` uses the current
employee identity-bff session or Bearer token. No new login, migration or grant
seed. Existing RETURN_CASE_VIEW#GLOBAL must be present after ordinary sync/session
refresh. Verify current ACTIVE DB employee and matching user_id; role/flat/other
scope cannot authorize. Identity rechecks DB employee identity after the response.

No query/body/idempotency header, writes, redirect or automatic retry. Upstream
Bearer only; never forward browser cookies, actor/warehouse/internal-token/trace
headers. Bounded closed 128 KiB response contains only approved scope and nullable
minimal observation. Care remains hash/evidence/audit authority. Do not treat null
as proof no inspection happened or quarantine counts as sellable/refundable stock.

Acceptance: gate-off/missing 404, auth 401/403, malformed 400, Care conflict 409,
429 with bounded numeric Retry-After, invalid/private/oversized/redirect/status
502, unavailable identity/Care/configuration 503. No-store; sanitized shared
errors, no upstream cookies/Location. Verify revocation during the read withholds
the result. Web UI/BFF is 055; real browser/warehouse/financial/full Return and
deployment acceptance remain open. No production flag is enabled by this change.

## Retained examination read (CARE-RETURN-053)

Keep `CARE_RETURN_EXAMINATION_READ_ENABLED=false` until native acceptance. It is
independent from CARE_RETURN_EXAMINATION_EVENTS_ENABLED and Inventory request/read
gates. Enabling requires valid employee OIDC configuration and existing
RETURN_CASE_VIEW#GLOBAL; no new seed, Inventory token or migration is introduced.
The current binary still requires the complete matching Care migration inventory.
Native GET `/api/v1/admin/returns/cases/{caseID}/examination` is not exposed through
Identity/Web by this change. Do not configure a public unauthenticated route.

Test 401/403, disabled/missing 404, malformed query/body/key/encoded path 400,
ineligible physical scope 409, 429 with Retry-After, empty and observed 200 and
audit/database/evidence failure 503. All active-route responses are no-store and
use shared Error for failures. Other Care endpoints retain their old envelopes.
Audit action RETURN_EXAMINATION_READ records the requesting employee, current
decision and observation-present flag only; it never claims warehouse employee
inspection. Audit commit must succeed before data is disclosed.

Observation null can mean source delivery/projector delay or retained rejection;
inspect aggregate inbox status/lag with an authorized operator. Do not equate
empty with no Inventory inspection, retry warehouse mutations with a new key,
reset evidence or bypass quarantine. A populated observation is factual condition
only, not disposition execution, food-safety/QC pass, sellable stock or financial
authorization. 054 adds separately gated employee-session relay; actual browser,
warehouse, financial and full Return acceptance remain open.

## Inventory examination event transport (CARE-RETURN-051)

Keep `INVENTORY_RETURN_EVENT_DELIVERY_ENABLED=false` until reviewed activation.
Inventory migration 000013 must be applied by its migration job and verified by
the matching binary even when delivery is off. Existing migration SQL is unchanged.
Existing retained events become PENDING; do not mistake migration presence for
publication. New examination/audit/event/enrollment is one transaction. See
Inventory MIGRATIONS.md for upgrade/down guards.

Provision private `inventory.return-examinations.v1` with partition key `case_id`,
reviewed producer/consumer ACLs, replication/min-ISR/durability and retention before
activation. Valid explicit KAFKA_BROKERS required; no log fallback, auto topic
creation or stock-topic reuse. The current deployment must provide accepted
private broker connectivity; do not assume TLS/SASL configuration from this flag.
Care's dedicated inbox/dedupe/projection and historical replay acceptance must be
ready before rollout; they are NOT implemented by 051. No financial data/private
reason/staff IDs/idempotency keys are published.

Transport ledger monitoring is DB-operator only, not the Procurement readiness
endpoint or a new staff REST API:

```sql
SELECT status, count(*), min(next_attempt_at), max(attempts)
FROM inventory_return_event_deliveries GROUP BY status;
SELECT event_id, attempts, last_attempt_at, error_code
FROM inventory_return_event_deliveries WHERE status='FAILED';
```

Worker locks only transport rows across an 8s transaction/5s send, uses synchronous
RequireAll acknowledgement and 1/2/4/8/16/32/64s backoff (8 persisted attempts max).
Evidence corruption is terminal without sending; operational DB errors rollback.
Cancellation/shutdown waits before closing producer/DB. If the broker accepted a
message but DB commit failed, the same ID/content may be sent again. Consumer
dedupe must be durable and transactional; PUBLISHED proves broker ack, not Care
application/inspection disposition/refund. Do not infer exactly-once transport.
The case partition key groups broker records; retries do not guarantee source
commit order across distinct examinations. Consumers must bind exact decision/
version/custody/scope and reject stale or conflicting projection, not trust arrival
order or a case ID alone.

FAILED remains retained with fixed safe code, not a silently dropped message or
Kafka DLQ acknowledgement. No audited terminal redrive command is provided yet.
Escalate with event ID; preserve source and ledger, fix infrastructure/corruption
under reviewed recovery. Do not manually reset attempts/status, change identity,
delete journal rows or publish a replacement. Audited redrive/retention policy is
still a release gate. A populated down migration refuses rollback.

Local tests use disposable PostgreSQL/broker. With INVENTORY_TEST_DB_URL and
INVENTORY_TEST_KAFKA_BROKERS set to isolated test infrastructure,
`python scripts/test-return-examination-contract.py` validates the actual broker
event as well as native HTTP/SQL payloads. Never point integration tests at live
DB/broker: fixtures create/drop schema objects and use the fixed production topic.

## Warehouse examination Web workbench (CARE-RETURN-050)

Keep `ADMIN_RETURN_EXAMINATIONS_ENABLED=false` until release acceptance. The panel
is `/admin/work/warehouse/returns#examination`, separate from receiving and normal
warehouse operations. Receiving may stay off while inspecting retained custody.
Configure existing Web `IDENTITY_UPSTREAM_URL`, matching public Origin and cookie
login mode; separately enable/accept the 049 Identity and 048 Inventory gates.
Identity origin, pinned warehouse, RSA/issuer/audience and approved inspection
permissions/PermissionSync/session refresh remain prerequisites. Web flat grant
projection never authorizes a warehouse; no role assignment was added here.

Read-only inspectors need VIEW; recording also requires INSPECT. Every received
line requires three explicit nonnegative counts, including zeros; sum equals
actual received. Intact is physical observation only. Check the correct warehouse,
scope/custody and every line before final confirmation. Missing custody, disabled
or error responses must not be treated as an empty ready-to-write context.

Before sending, the client freezes original actor/key/body in memory and reserves
an independent random `return-examination-unresolved.v1` guard under Web Lock.
No business data/reason/key is stored in browser storage. Secure context/Web Locks
and working storage are required for new writes. Keep the page while uncertain;
read/replay only the exact original. GET cannot prove private reason/key equality.
Reload/lost original requires operator reconciliation; never clear a guard or
invent a replacement key to bypass it. No automatic replay/polling or reset UI.
Hide/pagehide/employee change hides data and blocks stale acknowledgements.

Result stays QUARANTINE / RECORDED_PENDING_DISPOSITION. No sellable stock,
destruction/vendor return/disposition executor, Kafka publisher or refund is
introduced. Main warehouse receipt/QC flows must not be reused without review.
Local contract check: `python scripts/test-return-examination-web-contract.py`
requires Web dependencies, jsonschema and PyYAML, and invokes fixture-backed BFF
tests. Native Inventory/real IdP/browser/provider/full Return acceptance is separate.

## Employee-session examination relay (CARE-RETURN-049)

Keep `IDENTITY_RETURN_GOODS_EXAMINATIONS_ENABLED=false` until explicit acceptance.
Uses existing employee login/session refresh, no new authentication flow. Separate
from `IDENTITY_RETURN_GOODS_API_ENABLED`: receiving may stay disabled. Configure
origin-only `IDENTITY_RETURN_GOODS_API_URL` for Inventory's private admin listener
and `IDENTITY_RETURN_GOODS_WAREHOUSE_ID` identical to Inventory's pinned receiving
UUID. HTTPS preferred; private HTTP requires the existing explicit opt-in and
network isolation. Never target Care/public Web or expose Inventory's listener.

Native `INVENTORY_RETURN_EXAMINATIONS_ENABLED` and staff issuer/audience/RSA must
be configured independently. Identity V42 is catalogue-only: approved warehouse
inspection assignments, PermissionSync and session refresh are activation steps,
not supplied by ADMIN/receiving/reviewer privileges. Each VIEW/INSPECT grant must
be GLOBAL or match the configured warehouse. Identity rechecks active DB employee
and token user_id; native Inventory remains the transaction/audit authority.

GET/POST `/api/v1/admin/return-goods-api/requests/{requestID}/examination` accept no
query; GET no body. POST requires original key and exact closed command, no caller
actor/warehouse. Optional single valid version-00 nonzero traceparent is forwarded.
Preserve original actor/key/body before first send. Timeout/502/503 can follow a
commit: read retained context, then replay only the identical original command.
A GET cannot prove private reason/key equality; do not clear uncertain commands
or invent a replacement key. Missing custody 409 does not authorize receiving by
inspection. Results remain quarantined, never stock/refund execution.

No Web examination UI/public Kong route is provided by 049. Native network,
real IdP/browser and full Return acceptance remain release gates. No production
flags, IAM assignments, migrations or live databases were changed by this task.

Local check: run the Identity Gradle test suite against disposable PostgreSQL,
then `python scripts/test-return-examination-relay-contract.py` with jsonschema
and PyYAML available. The validator reads actual relay test output (fixture
provider), not a separately maintained success example. This does not replace
real Inventory/IdP/browser acceptance.

## Native warehouse examination API (CARE-RETURN-048)

Keep INVENTORY_RETURN_EXAMINATIONS_ENABLED=false until reviewed acceptance.
Same private INVENTORY_ADMIN_HTTP_ADDR, strong RSA key/issuer/audience and pinned
INVENTORY_RETURN_RECEIVING_WAREHOUSE_ID as custody. Missing/invalid enabled
configuration fails startup; public-IP literal binds are rejected. Wildcard binds
still require private-network/firewall isolation. Custody receiving gate is
independent and may remain off when inspecting previously retained receipts.
Migration 000012 must already be verified; no old Inventory SQL changes in 048.

Native GET/POST `/api/v1/admin/inventory/return-inspections/{requestID}/examination`
requires signed employee RETURN_GOODS_INSPECTION_VIEW plus POST RETURN_GOODS_INSPECT,
GLOBAL or matching WAREHOUSE. Receiving, Care reviewer, legacy stock/QC, role names
and service token never grant this authority. Identity V42 only adds catalogue;
no ADMIN/role/assignment is granted. Approve policy explicitly, recheck concurrent
Identity migration versions, then PermissionSync and refresh staff sessions.
No Identity relay/Web workbench/public Gateway route is activated by this slice.

GET audits and reads one scope/custody/result snapshot. It contains staff UUIDs for
authorized inspectors only, never private reason/key/financial data. Null result is
not prior-command absence. 404 unknown registration; 409 no retained custody;
403 wrong warehouse. POST records only immutable factual counts conserved against
actual received lines, private reason and original idempotency key. Do not replace
the key after timeout/503/409; read and replay original actor/key/body or reconcile.
No query, GET body, unknown/case-aliased/duplicate fields or caller-supplied actor,
warehouse/time/disposition. Keep valid traceparent separate from server correlation.

Examination stays RECORDED_PENDING_DISPOSITION / QUARANTINE. Intact does not mean
food-safe, sellable or refundable. Old custody receipt is unchanged; event is only
retained, not published. No stock mutation, destruction/vendor return/restocking,
Care projection or financial execution. Native signed JWT HTTP/PostgreSQL tests
do not replace live warehouse/IdP/browser/full Return acceptance. The contract
validator now checks actual native HTTP pre/post context, replay and shared Error
against OpenAPI as well as the transactional event against JSON Schema.

## Inactive return examination foundation (CARE-RETURN-047)

Inventory 000012 must be applied by the reviewed migration job before its matching
binary starts; flags being off do not suppress Verify. Read MIGRATIONS.md for
checksum/guard/down restrictions. No schema is applied to live DB by this task.

At the 047 checkpoint there was no examination HTTP/gRPC route, CLI or workbench.
048 adds only the separately gated native HTTP boundary described above.
Repository UUID arguments are not authenticated principals. Before 048 exposure,
ratify dedicated warehouse inspection grants and active-employee boundary; do not
reuse RETURN_CASE_REVIEW or RETURN_GOODS_RECEIVE as inspection authorization.

New factual observations conserve every received retail line count, keep private
reason in the journal and retain result/audit/event atomically. A lost ack requires
original actor/key/command replay or retained read/manual reconciliation, never a
replacement key. One immutable observation only; corrections/unknown/excess goods
require a separate policy, not changing old records. Result is pending disposition
and quarantine, not food-safe/stock release/refund eligibility. Old custody receipt
does not change status; current observation belongs to its separate journal.

The new immutable event outbox is NOT wired to stock publisher workers. Before
delivery, agree topic/partition routing and implement a separate delivery ledger,
bounded retry, canonical evidence validation and Care inbox/dedupe/DLQ/replay.
No offsets/publication/refund completion can be inferred from an outbox row. Event
contains scope/line counts, no private reason, staff identity, retry key or amount.
Run scripts/test-return-examination-contract.py with only a disposable test DB to
validate the actual SQL-backed producer payload against canonical JSON Schema.
Browser/real warehouse/provider/financial E2E acceptance remains pending.

## Session-backed custody display (CARE-RETURN-045)

Keep IDENTITY_CARE_STAFF_CUSTODY_READ_ENABLED=false and
ADMIN_CARE_CUSTODY_READ_ENABLED=false until reviewed acceptance. These require
existing Identity Care API/staff Returns and Web admin Returns parent gates plus
044 Care/Inventory read gates. Reuse existing Identity-to-Care origin config and
employee bearer forwarding; never put the Inventory peer credential in Identity
or Web/browser. Registration/receiving gates may remain off for read-only access.
No migration or new permission seed; existing RETURN_CASE_VIEW#GLOBAL suffices.

Manual panel at `/admin/care/returns`: approved physical-return case with linked
reverse shipment only. It reads persisted scope, then custody, then revalidates
the current employee. Show receipt/time/location and approved/received/shortage
counts, not private reason/receiving employee/key. Clear on new input/lookup,
employee change, hide/unmount. Respect Retry-After and use manual reload only.
No local/session storage or automatic case/goods/refund/stock updates.

Before enabling, verify missing/expired/revoked session, nonemployee/other scope,
inactive principal, feature-off and null custody states, partial receipt, provider
mismatch/error, throttling and hide/change/late-response behavior in a real browser.
MockMvc/SSR/state-machine tests do not replace real Keycloak, warehouse or whole
Return-to-refund acceptance. No live configuration has been changed by this slice.

## Read-only custody projection (CARE-RETURN-044)

Leave CARE_RETURN_CUSTODY_READ_ENABLED=false and
INVENTORY_RETURN_CUSTODY_READ_ENABLED=false until reviewed acceptance. Inventory's
read gate requires INVENTORY_RETURN_INSPECTIONS_ENABLED and its private listener,
not INVENTORY_RETURN_GOODS_ENABLED. Historical receipts remain readable with new
warehouse commands off. Care read does not require its registration-write gate.
Reuse CARE_INVENTORY_INSPECTION_ORIGIN/TOKEN/ALLOW_INSECURE_HTTP and the matching
dedicated Inventory token; existing HTTPS/private-network opt-in rules apply.
No new token, public Kong route, migration, role grant or live configuration change.

Native Care read requires verified EMPLOYEE RETURN_CASE_VIEW#GLOBAL; the Identity
session relay and Web display are not implemented in this slice. Care audits the
employee/case/decision/request metadata before any provider call; audit failure
must block disclosure. Inventory makes no fake employee audit for the service.
Restrict the peer listener to Care; its service credential can still register
requests on the existing endpoint but cannot execute native warehouse commands.

Validate registered scope, pending receipt, actual receipt with partial/zero line
counts, mismatch/denied/error and no-state-change cases on disposable stacks first.
Do not interpret missing/disabled 404 as physical absence, or receipt null as QC
fail/refund denial. RECEIVED_PENDING_INSPECTION is not inspection, put-away or stock
movement. No automated local case/goods/refund/outbox update is performed. Reads
exclude receiving employee identity and private reason. Full browser/IdP/physical
warehouse, Shipping, inspection/disposition and financial acceptance remain pending.

## Native physical return receipt (CARE-RETURN-043)

Apply Inventory 000011 and matching binary as one reviewed release; existing
000001-000010 SQL/checksums are unchanged. Server Verify checks both new tables,
enabled immutable guards and trigger function. Down refuses receipt OR read-audit
evidence; do not delete evidence/history to force rollback. Older binaries reject
unknown migrations. Identity V41 adds only RETURN_GOODS_VIEW/RETURN_GOODS_RECEIVE
catalogue entries, no role grants.

Leave INVENTORY_RETURN_GOODS_ENABLED=false. Enabling requires:

- INVENTORY_RETURN_RECEIVING_WAREHOUSE_ID: canonical nonzero UUID explicitly
  approved as the physical receiving location, not a retail SKU-derived warehouse.
  Inventory does not validate it against an external warehouse catalogue. Do not
  point an instance at another warehouse to move or reassign retained evidence.
  All replicas sharing this journal must pin the same approved warehouse; this
  slice is not a multi-warehouse routing/transfer workflow.
- Existing INVENTORY_ADMIN_HTTP_ADDR: private/loopback bind and numeric port;
  INVENTORY_STAFF_ISSUER, INVENTORY_STAFF_AUDIENCE and RSA PUBLIC_KEY_FILE >=2048
  bits. Prefer private TLS proxy, isolate/firewall the listener and do not publish
  a Kong route. Manual public-key rotation is required; no new JWKS discovery.
- Explicit approved IAM role policy: RETURN_GOODS_VIEW for read and also
  RETURN_GOODS_RECEIVE for POST, GLOBAL or WAREHOUSE scope ID matching the exact
  configured UUID (not WH-HUE/code). ADMIN/review/old stock receipt do not bypass.
  PermissionSync affected employees and refresh tokens after assignment. No such
  grants or sync were performed on live systems by this task.

Native GET/POST /api/v1/admin/inventory/return-inspections/{requestID}/goods-receipt
uses a signed employee JWT, never the Care peer token, cookie or forwarded staff
headers. Verify issuer/audience, required exp/iat, optional nbf, signature, canonical
principal and exact grants. Unrelated BRANCH/CHANNEL grants do not invalidate it.
Inventory performs no live Identity DB introspection: short token lifetime and
revocation/session controls remain IdP/Identity deployment prerequisites.

GET returns the registered scope, approved retail line counts, pinned warehouse
and receipt=null or retained evidence; access is audited. No receipt is an
observation, not proof that a concurrent command cannot commit. POST accepts only
scope_hash, lines [{case_line_id,received_quantity}], reason and original key.
All approved case lines are required, each actual count 0..approved, at least one
positive; reason is trimmed UTF-8 <=1000 bytes and retained privately. Reason is
not an attachment/binary/URL proposal. Warehouse, actor and time are server-owned.

201 first receipt, 200 exact original replay. RECEIVED_PENDING_INSPECTION does not
mean inspected, sellable, restocked, refunded or completed. Record the final package
count only; later split deliveries/corrections/excess/unknown goods require a
reviewed follow-up workflow, not cumulative POST or changed key. Changed command,
actor or key is 409; evidence at another pinned warehouse is 403. For uncertain
5xx/network results, read then manually replay original actor/key/body as needed.
Never auto retry, guess an absent receipt, or use legacy stock receipt to recover.
Audit failure rolls the receipt back. Restrict database ownership and revoke
TRUNCATE/DDL/history access from runtime roles; triggers guard UPDATE/DELETE only.

Acceptance still needs real employee sessions, physical warehouse/routing review,
key rotation/network setup, and warehouse UI. Care projection/inspection/result
handling are not implemented by this slice. No stock/outbox/business state changes.
For a shared disposable multi-service test DB only, preinstall pgcrypto in public
before concurrent suites to avoid extension-bootstrap races between schema fixtures;
do not change historical migration SQL or apply this workaround to a live DB.

## Staff inspection registration workbench (CARE-RETURN-042)

Web ADMIN_CARE_INSPECTION_REQUESTS_ENABLED=false independently gates the panel at
/admin/care/returns and GET/POST /api/admin/care-returns/cases/{caseID}/inspection-request.
Keep it false pending browser/session/full-provider acceptance. Parent Web Return,
Identity inspection/staff Return/API, native Care and private Inventory gates all
remain separate prerequisites. No new login, IAM seed, secret or public gateway
route is introduced. Existing GLOBAL VIEW permits reads; REVIEW permits registering.

Use a secure context with Web Locks and working localStorage. Lookup loads only
the persisted physical approval/linked shipment; staff cannot enter a decision or
quantity manually. It also reads the registration before offering an explicit
first-registration confirmation. 404 may be disabled/missing, never proof that
no previous command committed. Never confirm first registration after losing a key.

Only a random unresolved marker is persisted under care-inspection-unresolved.v1.
Original body/key/employee/scope remain in page memory, never logs/localStorage.
Lost acknowledgement: leave the page open, wait Retry-After, read the exact frozen
scope or explicitly replay the identical original. 409/permission/state rejection
requires reconciliation; do not rotate keys. A second tab/reloaded page can read,
but cannot take over or clear a foreign/lost-original marker. No reset UI exists.
Do not delete the marker as a workaround; operator reconciliation remains required.

Before enabling: verify gate-off 404, view-only reads, same-Origin write, missing/
expired/changed employee, double-click, lost response with original replay, wrong/
private receipt rejection, blocked storage/locks, competing tabs, hidden page,
reload, back/forward cache and unload warning in a real browser. Confirm only
REQUESTED is rendered and no goods receipt/inspection/stock/refund action occurs.
Unit session/state-machine/render/BFF tests do not replace these DOM checks.

## Employee inspection relay (CARE-RETURN-041)

Identity's GET/POST `/api/v1/admin/care-returns-api/cases/{caseID}/inspection-request`
is now allowlisted with `IDENTITY_CARE_STAFF_INSPECTION_REQUESTS_ENABLED=false`.
Keep it false until the native 040 migration/private route/credentials are verified.
It also requires IDENTITY_CARE_API_ENABLED and IDENTITY_CARE_STAFF_RETURNS_ENABLED,
the existing origin-only IDENTITY_CARE_API_URL and native Care/Inventory gates.
Prefer private HTTPS; HTTP still requires the existing explicit Identity opt-in.
No new secret or public Kong route is required for this addition. No IAM seed or
PermissionSync is needed because VIEW/REVIEW permissions are unchanged.

Existing employee cookie session/refresh is used; browser POST must have the
trusted frontend Origin. Identity verifies active EMPLOYEE and exact GLOBAL VIEW;
POST also requires REVIEW. Only the trusted employee JWT is forwarded to Care;
Inventory credentials never leave Care. Body is exact decision_id plus the
original Idempotency-Key, bounded 2 KiB. Query, GET body, duplicate JSON/headers,
actor/order/warehouse/shipment/lines are not accepted.

Closed 8 KiB receipts must match case and POST decision; status REQUESTED/revision
1 is registration only. Invalid/private replies are redacted as 502. 5xx/network
responses can follow a committed request: retain the original command/key and
perform explicit read/original replay, never replacement-key retry. No auto retry
is added. The separately gated Web panel is described in 042 above. Spring/security tests use fixture JWT
decoding, sessions/DB and Care upstream, not real IdP/browser acceptance.

## Inspection registration only (CARE-RETURN-040)

Apply Inventory migration 000010 with its existing migration job before deploying
the new binary. Prior SQL files/checksums are unchanged. This is a new immutable
request journal, not a stock/receipt migration. Server Verify checks its columns
and enabled immutable trigger/function. Down refuses retained rows; reconcile
before release rollback, never delete history/journal rows to force it through.
Recheck concurrent branch migration numbers before merge (local dev ends at 9).

Keep both runtime gates false until private routing/credentials/auth are verified:

- Inventory: INVENTORY_RETURN_INSPECTIONS_ENABLED=false;
  INVENTORY_RETURN_INSPECTION_HTTP_ADDR=127.0.0.1:8013;
  INVENTORY_CARE_INSPECTION_TOKEN is a dedicated 32-256 printable-byte secret.
- Care: CARE_RETURN_INSPECTION_REQUESTS_ENABLED=false;
  CARE_INVENTORY_INSPECTION_ORIGIN is an origin only, no path/query/credentials;
  CARE_INVENTORY_INSPECTION_TOKEN matches the dedicated Inventory secret;
  CARE_INVENTORY_INSPECTION_ALLOW_INSECURE_HTTP=false.

Prefer HTTPS through a private TLS proxy. Non-loopback private HTTP needs explicit
Care opt-in and an isolated network. Inventory's new HTTP listener has no TLS of
its own: do not publish it or add a public Kong route. It is independent of the
existing Inventory admin receipt listener/RSA config. No environment/live secret
was edited or generated by this task. Care additionally requires configured
employee OIDC; trusted forwarded headers alone cannot invoke the native feature.

Native Care path: GET/POST /api/v1/admin/returns/cases/{caseID}/inspection-request.
GET needs RETURN_CASE_VIEW#GLOBAL, POST adds RETURN_CASE_REVIEW#GLOBAL. POST body
is only decision_id and requires its original Idempotency-Key; caller quantities,
money, warehouse, SKU or shipment fields are rejected. Care validates persisted
physical approval and linkage, audits metadata, then makes one Inventory call.
An independently gated Identity relay is described above; no Web form yet.
Never expose peer credentials through a manual UI.

201 means first registration, 200 means retained registration read/replay. Status
REQUESTED/revision 1 is immutable. No physical receipt, inspection judgment,
stock adjustment, refund obligation or completion is implied. Wrong scope/key
conflicts; a lost/malformed response may follow a successful Inventory commit.
Retain and manually retry the exact original decision/key. A GET can observe the
registration; it cannot release holds, infer shipment delivery or authorize money.
There is no auto retry, replacement-key workflow or migration backfill here.

Isolated real-handler contract from services/inventory-service (disposable DB only):

```powershell
$env:INVENTORY_TEST_DB_URL='postgres://care_test:test_only@127.0.0.1:5432/care_test?sslmode=disable'
$env:INVENTORY_CARE_CONTRACT_TEST='true'
# With CGO/compiler support: $env:GOFLAGS='-race -p=2'
go test -p 1 ./internal/returninspection ./migrations -count=1 -v -timeout=180s
```

Inventory starts a real private HTTP handler/store and launches Care's consumer
test with a separate real Care schema/router/service/adapter. Only staff auth,
Order context, shipment association and lost-ack injection are synthetic. Tests
assert original replay, foreign key/scope rejection, audited reads, unchanged
Care status/decision/refund count and unchanged Inventory stock/outbox. This is
not production staff JWT/browser, real Order/Shipping/scanner or Kafka acceptance.
Next: warehouse custody/routing, receive/inspect commands and result handling.

## Customer create manual browser fixture (CARE-RETURN-039)

From apps/web-user, build once, then opt in to a named synthetic scenario:

```powershell
npm run build
$env:CARE_BROWSER_FIXTURE='true'
npm run fixture:care-return-create -- --scenario=lost-ack
# Alternatives: success, uncertain, retained. One runner at a time.
```

The runner prints a random numeric-loopback fixture URL and Web URL. Open only
the printed `/fixture` page, then its create-form link. It installs a ten-minute
HttpOnly/SameSite=Lax API-path synthetic cookie, not a real login. Existing root
cookies are not deleted. Use only the displayed synthetic Order UUID, reason
DAMAGED and quantity 1. Never supply customer data, real tokens or real photos.
This runner uses the existing production build; build-time public settings remain
in that build. Do not use a build that embeds live API/analytics configuration
for isolated browser acceptance. The fixture does not support uploads; it cannot
prove READY/CLEAN or bypass the real scanner/storage prerequisites.

Run automated fixture and actual Next HTTP regressions separately:

```powershell
npm run test:care-return-create-fixture
```

Manual checklist (not yet passed):

- Prepare: correct advisory line/quantity, empty-history warning and no writes.
- Enter quantity/reason/note and first-intake acknowledgement; submit stays
  disabled until valid. Reject out-of-range quantities and UTF-8 byte overflow.
- lost-ack: first attempt becomes uncertain, hides draft controls, respects
  cooldown and only permits manual original retry. Diagnostics must show two
  accepted attempts, identical replay, one synthetic effect and isolated headers.
- success: show minimal local receipt and case link; no refund/stock claim/reset.
- uncertain: same-key retry stays uncertain; navigate/close and return to the
  same printed Web origin. Lost RAM must leave recovery-only, not a new key.
- Open a second tab at the same printed Web URL: an existing marker blocks it;
  verify tab hiding, reload/back/BFCache and session expiry conceal private data.
- retained: CANCELLED_LOCAL blocks preparation even though it is not a committed
  case; never treat local history as proof of remote admission absence/release.

Read `/fixture/receipts` for safe counters only. Do not expect keys, raw notes or
business IDs there. Opening the fixture's expire link makes synthetic session
reads fail; it does not log out a real account. Start a fresh runner for a new
scenario/port; never erase a same-origin browser marker to bypass recovery. The
fixture does not implement business cancellation, storage or provider calls.

Ctrl+C stops only this owned fixture/Next tree; an automatic fifteen-minute
timeout also closes it. Automated tests use exact owned PID/process-group cleanup.
Do not kill unrelated node/browser processes. No files, live flags or application
DBs are changed. The browser access host was unavailable during implementation;
native fallback stopped on repeated user input. HTTP PASS is not DOM/browser,
cookie-navigation or full-service acceptance. Keep all rollout flags off.

## Native customer intake contract (CARE-RETURN-038)

The existing isolated two-process command below now also drives native
`POST /api/v1/returns/intakes`, local history and actual Order admission. No
additional flag or runtime endpoint is introduced. Use only a disposable DB:

```powershell
# From services/order-service; DSN must point to a disposable test database.
$env:ORDER_CORE_TEST_DATABASE='postgres://care_test:test_only@127.0.0.1:5432/care_test?sslmode=disable'
$env:ORDER_CARE_CONSUMER_CONTRACT_TEST='true'
go test -p 1 ./internal/transport -run '^TestCareReturnContextWithPostgresAndEncryptedProofs$' -count=1 -v -timeout=240s
```

With working CGO/compiler support, set GOFLAGS='-race -p=2' so the Care child
inherits race instrumentation. Both services create separate random schemas and
clean them up; the parent supplies only synthetic encrypted Order/payment roots.
The test-only fault proxy corrupts one acknowledgement after real Order commit.
Repository wrappers interrupt one pre-commit attempt and one post-commit receipt
read without fabricating successful business facts. Original retries preserve
the same hashed admission identity. Parallel HTTP replays and a fresh repository
must return the same persisted receipt without new admission calls. Removing an
ordinary idempotency row occurs only inside the disposable Care schema to prove
retained-intent recovery; never copy that deletion into live operations.

Checks also cover gate/auth/owner rejection, minimal no-store receipts, local
pending/committed observations, changed-command/replacement-key conflicts and
case/audit/hold/outbox dedupe. Existing real proof/hold tests confirm the admission,
review/reject/close it, then verify terminal replay cannot reopen the barrier.
This bypasses Identity using the native trusted-gateway test boundary. It does
not verify login, browser behavior, uploads/scanning, Kafka delivery, Shipping,
Inventory or financial execution. Keep all activation/acceptance gates separate.

## First-intake customer form (CARE-RETURN-037)

Keep `CARE_RETURN_CREATE_FORM_ENABLED=false`. This independently gates page
`/care/returns/create` and its discovery link; existing Web Return, preparation,
history and write relay flags are all required. Identity/native flags and
admission/recovery acceptance remain separate. No live flags were changed.

MVP policy: first new intake only. Manually verify the current customer, read
fresh local intake observations, read advisory Order options and recheck the
customer. Any retained record, including CANCELLED_LOCAL, blocks this UI; use
history/case/support. Empty history is not remote absence or replacement-key
authority. Explicit confirmation is required that the customer has not already
submitted/lost the original. Backend rules remain authoritative.

Client retry policy: normalized original UTF-8 body/key live only in RAM. Before
first POST the browser reserves `care-return-create-unresolved.v1` under an
exclusive Web Lock. The stored value is a random local nonce, distinct from the
business retry key, containing no Order/principal IDs, notes, file IDs, tokens,
URLs or timestamps. Safe locks/storage unavailable -> no create. Secure context
is required by the [Web Locks API](https://www.w3.org/TR/web-locks/). Locks are
held only around synchronous guard operations, not during network calls. No
stealing, automatic expiry, polling, import/export, new-key or clear-guard button.

Every attempted request remains locked on uncertain outcome. Manual retry keeps
the identical body/key, does not reload eligibility/rebuild a new command, and
respects numeric Retry-After. Session-expiry/throttle/transient errors may retry
the original; other 4xx require support. Double submits are blocked locally.
Recheck the same customer before sending and after a validated same-Order receipt;
remove only the matching nonce while the same page/attempt is still active.
If guard cleanup fails, display the receipt but do not claim the guard was cleared.
Hidden pages conceal private data and abort pending work. Beforeunload warnings
are best-effort. Pagehide/unmount loses memory but retains the marker; reload,
BFCache restore or another tab with a marker stays recovery-only. No automatic
write occurs on mounting, focusing, history navigation or auth refresh.

Lost-original procedure: keep the marker and use existing local history plus
staff intake recovery/case review. Determine whether a case committed or an
intake needs the existing verified cancellation/release protocol. Never erase
business journals or assume a local cancellation/empty list proves release.
Only after operator reconciliation may browser guard cleanup be guided manually;
it is a local UX reset, not proof or permission for another business intake. If
any original identity/Order/admission is unresolved, keep this form blocked.
The marker cannot protect other origins/profiles/devices, cleared/private browser
storage or malicious API callers; backend validation/admission still applies.

Photos: JPEG/PNG/WebP <=10 MiB each, <=6 total, SHA-256 metadata. Upload sessions
and completion preserve their phase keys. PUT omits credentials and follows no
redirect; only allowlisted signed content/checksum headers pass. Completion must
match owned file ID, purpose, MIME/size and READY/CLEAN before adding an ID.
No arbitrary URL/file-ID entry or scanner waiver. Unattached/abandoned objects
use existing orphan retention; no automatic business DELETE is introduced.

Acceptance before activation: real browser interaction (including secure storage
and Web Locks), expiry/rotation/account switch, two tabs, back/reload/BFCache,
lost acknowledgements, private storage CORS and real scanner, operator recovery,
and full-service Order/Care/Shipping/Inventory/financial scenarios. Controller,
SSR and synthetic HTTP tests do not replace these checks.

## Admitted customer write relay (CARE-RETURN-036)

Keep `IDENTITY_CARE_RETURN_CREATE_ENABLED=false` in Identity and
`CARE_RETURN_CREATE_ENABLED=false` in Web. They additionally require existing
Care/Return and intake-history flags at their own layer; native
`CARE_CUSTOMER_RETURN_CREATE_ENABLED` and admission/recovery/proof acceptance
remain independent prerequisites. No live flags/configuration were changed.

Only POST Web `/api/care-returns/returns/intakes` -> Identity
`/api/v1/care-returns-api/returns/intakes` -> private Care
`/api/v1/returns/intakes`. Never route legacy POST `/returns` or expose native Care
publicly. Existing OIDC/identity-bff login and active CUSTOMER DB verification
apply; Web requires its pinned Origin and forwards only verified credentials.
No IAM/Keycloak change, new permission or session refresh policy is introduced.

Both relays require a closed six-field UTF-8 JSON command, <=65536 bytes,
application/json with optional UTF-8 charset, no query parameters and one original
16-128 visible-ASCII retry key. Identity also rejects preserved empty raw queries;
Next may normalize an empty query marker before the handler sees it. Payload
bytes and key are forwarded unchanged once, never JSON-reserialized or replaced.
Only bounded, closed, same-Order 200/201 receipts pass. No raw private response,
provider cookie/redirect header or error message is returned. Preserve existing
auth cookie rotations; bounded numeric Retry-After may pass on safe errors.

Timeout, malformed success or failed receipt validation can follow remote/local
commit. Retain the original command/key and retry only that identical pair. Do
not infer absence/release from an error or empty history. No automatic retry,
cancel or new-key path is implemented. The create form exists at Web
`/care/returns/create` (`CustomerReturnCreate`) and is hidden (404) unless every
Web flag `CARE_RETURNS_ENABLED`, `CARE_RETURN_OPTIONS_ENABLED`,
`CARE_RETURN_INTAKE_HISTORY_ENABLED`, `CARE_RETURN_CREATE_ENABLED` and
`CARE_RETURN_CREATE_FORM_ENABLED` is `true`. Reviewed original-envelope
retention, lost-key navigation/session behavior and real browser/full-service
acceptance remain the release gates. No money/stock action.

## Customer intake observation relay/view (CARE-RETURN-034)

Keep `IDENTITY_CARE_RETURN_INTAKE_HISTORY_ENABLED=false` (Identity) and
`CARE_RETURN_INTAKE_HISTORY_ENABLED=false` (Web). Explicit local acceptance also
requires Identity Care API/Return flags, Web `CARE_RETURNS_ENABLED` and native
`CARE_CUSTOMER_INTAKE_HISTORY_ENABLED`. Existing Identity Care origin/private
token apply. No Order reader/writer, preparation flag or admission activation is
needed for this local read. Never expose the native route publicly or forward
browser identity/private credential headers. No new migration/grant is added.

Page `/care/returns/intakes` reads Web
`/api/care-returns/returns/orders/{orderId}/intakes` through Identity
`/api/v1/care-returns-api/returns/orders/{orderId}/intakes`. ACTIVE CUSTOMER is
rechecked in Identity DB; both existing OIDC and identity-bff sessions work.
Only optional single canonical `after_intake_id` is accepted; query <=128 chars,
no body. Closed responses are limited to 64 KiB, 50 sorted observations and a
validated conditional cursor; failures expose no private provider messages.

Local states are not remote admission/release/refund proof. Empty cannot authorize
a new key; local cancellation is not Order release. Only a verified committed
case links to detail; legacy cases without intents stay on the normal case list.
The page performs manual reads only and clears edited/superseded/3-minute-old
results. No automatic retry, cancel, create, upload, money or stock command.

After `npm run build`, `npm run test:care-return-options-http` now also checks
intake pagination, empty/foreign results, private-payload rejection and gate-off
through production Next routes using synthetic Identity, not live service E2E.
It owns and cleans its local processes; Windows may need an elevated test context.
Browser interaction/session expiry/navigation, original-envelope/lost-key policy,
private scanner/storage and full provider acceptance remain rollout gates.

## Native customer intake observations (CARE-RETURN-033)

`CARE_CUSTOMER_INTAKE_HISTORY_ENABLED=false` independently gates private native GET
`/api/v1/returns/orders/{orderID}/intakes`. Existing verified-customer ingress and
Care internal token apply. Do not add a public Kong route or trust browser actor
headers. No Order credential/writer or enabled admission is needed for this local
read; it never calls Order or changes a record. No migration is introduced.

Only optional `after_intake_id` (canonical nonzero UUID, one value) is accepted;
no body or caller customer field. Pages contain at most 50 items, `has_more` and
conditional cursor. Local observations are not atomic across pages. Missing/foreign
order and no retained intake return the same empty collection. Legacy cases
without intents still require the existing owned case list/detail.

PENDING_LOCAL is uncertain, CASE_COMMITTED links an owned local case, and
CANCELLED_LOCAL is only the local fence. Every response says Order admission is
NOT_QUERIED. No status, empty result or case link permits automatic retry, new key,
release, Order completion or refund confirmation. Keep the original command
identity for controlled recovery and use authorized staff reconciliation when
uncertain. Never expose keys, snapshots, contacts, notes, evidence, money, staff
reason or operational proof/outbox diagnostics here.

Use only after explicit integration acceptance; Identity/Web relay/UI and browser
create remain separately closed. Observe dependency failures without logging
customer payloads or relaxing owner/order integrity checks.

## Customer preparation relay/view (CARE-RETURN-032)

Keep `IDENTITY_CARE_RETURN_OPTIONS_ENABLED=false` and
`CARE_RETURN_OPTIONS_ENABLED=false` until integration acceptance. When explicitly
testing, also require the existing Identity `IDENTITY_CARE_API_ENABLED` +
`IDENTITY_CARE_RETURNS_ENABLED`, Web `CARE_RETURNS_ENABLED` and native
`CARE_RETURN_INTAKE_OPTIONS_ENABLED`. Existing private Identity Care origin/token
and verified Order provider configuration remain required; never put them in
NEXT_PUBLIC variables or forward browser-selected identity to Care.

Customer page: `/care/returns/prepare`. Web GET
`/api/care-returns/returns/orders/{orderId}/intake-options` relays through Identity
`/api/v1/care-returns-api/returns/orders/{orderId}/intake-options`. No query/body,
caller actor headers, redirects, public native route or new Kong route. OIDC and
identity-bff login remain supported; Identity checks ACTIVE CUSTOMER in its DB.

The page only reads advisory Order-reported quantities, not local/in-flight
reservations, refund quotes or approvals. Empty lines is valid. Foreign/missing/
pre-ownership-ineligible is opaque 404; owner expiry 409; dependency errors stay
safe. Changing ID aborts/discards; source capture + 3 minutes or eligibility end
invalidates display. Creation, uploads and money/stock effects stay unavailable.

After `npm run build`, `npm run test:care-return-options-http` tests production
Next HTTP boundaries against a synthetic Identity provider, not browser or live
Identity/Care/Order E2E. It owns/cleans its Next processes and uses ephemeral local
ports; Windows process cleanup may require an elevated test execution context.
Actual browser/session/navigation, private scanner/storage and full service
acceptance remain required before production activation.

## Customer Return preparation read (CARE-RETURN-031)

CARE_RETURN_INTAKE_OPTIONS_ENABLED=false independently gates native GET
`/api/v1/returns/orders/{orderID}/intake-options`. Keep it off until explicit
integration acceptance. When enabled it requires the existing Order origin and
reader credential (at least 32 bytes); it does not activate admission, browser
creation, employee pickup, or any financial feature. No new migration is added.

Only trusted customer ingress may provide the private Care credential and verified
customer UUID. Do not expose this native route directly through Kong or trust
browser identity headers. The separately gated Identity/Web relay is described above.
Query/body are rejected; UUIDs must be canonical/nonzero. Owner-only no-store
response strips contacts, warehouse, address, parcel, money and raw source data.
No job/case/intent or evidence is created by a read, including when admission is
configured on the service. Source timestamps are hints, not a durable reservation.

404 intentionally covers unknown, foreign and provider-rejected eligibility when
ownership was not returned. Do not interpret it as permission to retry with
another identity or to query cross-service databases. Safe 503 means unavailable/
invalid/stale Order snapshot, not an invalid return request. A known owner's
expired window may be 409. Empty lines means no Order-reported quantity remains.
Actual submission must revalidate quantity, source and admission. This is not a
refund quote and never reopens historical cases, releases Order barriers, restores
stock or issues payment. Public creation and lost-key recovery gates remain.

## Pickup recovery workbench and relay (CARE-RETURN-030)

Keep these new independent gates false:

- Identity: IDENTITY_CARE_STAFF_PICKUP_RECOVERY_ENABLED=false
- Web: ADMIN_CARE_PICKUP_RECOVERY_ENABLED=false

They also require existing parent Care/staff-returns gates. Native operations and
background recovery retain their separate default-off flags from 028/029; setting
a Web/Identity flag does not turn on Care recovery. Do not enable the stack merely
because isolated tests pass. No migration beyond Care 000011, IAM seed or Keycloak
mapper is added; use existing VIEW/DECIDE#GLOBAL and refresh session as needed.

After approved deployment/acceptance, `/admin/care/returns` contains a separate
pickup recovery panel. Copy the Return case UUID, lookup the current job and read
its decision/revision/failure. A 404 means no job or disabled feature; it does not
authorize historical enqueue or another approval. Read-only staff can refresh;
only DECIDE can retry. Reconcile Shipping under the original identity first, then
enter reason and confirm the checkbox. Never alter the decision/address/key.

A 202 records acceptance, not collection or receipt. An attached-reference
CONFIRMED status is not Inventory inspection/restock or a refund result. On lost
acknowledgement the panel retains the command in memory and locks conflicting
inputs. Use explicit identical replay or refresh, honor Retry-After and do not
rotate the key to bypass 409. Valid receipts are bound to case and decision.
Pending commands are not stored in localStorage/sessionStorage. Leaving the page,
losing the key or session, and browser navigation require operator reconciliation;
the unload warning is not a durable recovery guarantee. Real DOM/navigation/cookie
and provider/deployment acceptance remain pending; no automatic browser retry.

## Reviewed pickup recovery operations (CARE-RETURN-029)

Native/private employee endpoints:

- GET /api/v1/admin/returns/cases/{caseID}/pickup-recovery
- POST /api/v1/admin/returns/cases/{caseID}/pickup-recovery/retry

Keep CARE_RETURN_PICKUP_OPERATIONS_ENABLED=false. Enabling requires configured
OIDC and CARE_RETURN_PICKUP_RECOVERY_ENABLED=true; use only after explicit
acceptance/rollout approval. No migration beyond 000011 is added. No public Kong
route or Identity/Web relay/UI is added here. Use an actual Identity employee JWT,
not forwarded X-User-ID/X-Permissions headers or a browser-supplied actor. Read
requires RETURN_CASE_VIEW#GLOBAL; retry also requires RETURN_CASE_DECIDE#GLOBAL.
Do not log JWTs or put them in shell history, URLs or support screenshots.

Before retry, reconcile the case's immutable approval and Shipping receipt by its
original identity, fix any provider/configuration fault, then read the job. A
missing job is 404 and does not authorize historical enqueue. Only REVIEW_REQUIRED
and an exact job revision on a still-approved case may resume. Send JSON reason
and expected_revision with one fresh printable 16-128-character Idempotency-Key.
No address, decision, shipment ID, fee or success instruction is accepted. A 202
only queues the existing request again; do not mark money or goods received.

On lost response retain the same key/reason/revision, read status and retry only
the identical reviewed command. Exact replay returns current status (200 when
already CONFIRMED, otherwise 202). New commands cannot reset pending/confirmed
jobs. A 409 requires re-read/reconciliation, not automatically changing the key or
revision. After 24-hour idempotency expiry stale revision protection still holds.
Audit failure returns safe 500 with no committed reset; do not infer rollback
from arbitrary network failures. Reads are no-store and access-audited, so an
audit outage does not leak the projection. No raw reason/key/customer/lease token
is exposed in receipts. Native handlers have regression tests, not deployment or
browser acceptance. Never disable retention guards or reset jobs with raw SQL.

## Durable reverse pickup recovery (CARE-RETURN-028)

Apply additive Care migration 000011 after 000010 before starting the matching
binary. Startup Verify checks both the new table inventory and retained-job guard
bodies; it does not migrate or enqueue historical decisions. Rollback refuses
nonempty jobs. Retain decision/receipt evidence; do not disable triggers or delete
jobs to bypass rollback.

Keep CARE_RETURN_PICKUP_RECOVERY_ENABLED=false until isolated/provider acceptance
and an explicit rollout decision. Enabling requires the existing Shipping origin
and credential (at least 32 bytes). This is a service-to-service worker, not a new
staff session or refund executor. It uses the existing FAKE return carrier, zero
COD and SHOP fee payer; it does not enable GHN return collection.

New physical-return approvals enqueue even while the worker is off; ordinary
synchronous creation confirms their job atomically with attachment. If that call
fails, a pending job survives process restart. Before activation inspect pending
cases and provider receipts, especially those created while the gate was off.
The worker uses the persisted decision's exact package/key/snapshot, never a new
approval, with up to eight automatic attempts and 2-256 second backoff. Crashed
claims consume the budget and recover after a 30-second lease. Explicit staff
replay still follows its original policy and is not part of the worker budget.

Observe care_return_pickup_recovery_total and care_return_pickup_jobs by safe state;
CareReturnPickupNeedsReview warns on a REVIEW_REQUIRED backlog. Read-only triage:

```sql
SELECT case_id, decision_id, status, version, attempts, failure_code,
       next_attempt_at, lease_until, confirmed_at
FROM return_pickup_jobs
WHERE status <> 'CONFIRMED'
ORDER BY next_attempt_at, case_id;
```

SHIPPING_CONFLICT means a non-retryable command/configuration/business response;
SHIPPING_UNAVAILABLE means a retryable or uncertain result; RETRY_EXHAUSTED ends
automatic recovery. Check provider state before any approved manual recovery.
The native reviewed retry in CARE-RETURN-029 supersedes the earlier absence of a
retry API; no historical enqueue is added. Never reset a job with raw SQL, rotate
its identity, create another decision, mark a pickup
confirmed by hand, or assume a 503 means no effect. There is no reset/enqueue API
in CARE-RETURN-028 itself. Existing exact staff replay can reconcile a matching created
shipment under the existing permissions. A created reference is NOT received/
inspected goods and NOT a confirmed refund. Keep Inventory and Finance gates.

## Local Web/BFF HTTP regression (CARE-RETURN-027)

From apps/web-user with the existing Node/npm dependencies installed:

```powershell
npm run test:care-intake-http
```

This runs actual Next HTTP routes against synthetic loopback Identity/profile/
session and cancellation providers. It checks auth/Origin/capability failures,
trusted-header isolation, lost acknowledgement/exact replay, Retry-After,
confirmation and reviewed retry. The fixture's own tests prevent false-green
duplicate effects, changed retry paths/keys and stale revisions. No database,
Keycloak, real business credentials or external providers are needed.

Random loopback ports and `.next/care-intake-http-test` keep the test separate
from ordinary dev output. A generated `.next/care-intake-http-tsconfig.json` avoids
editing the project's tsconfig. Only the owned Next process tree is stopped on
exit, and next-env route imports are restored. Windows requires permission to
terminate that child tree with taskkill; Linux uses its owned process group.
Do not terminate other node.exe processes or reuse an existing dev server.
The test-only output override is enabled only for the child and cannot affect a
production build. Neither this command nor the fixture changes live feature flags.

The scripts-only manual fixture requires explicit CARE_BROWSER_FIXTURE=true and
a numeric loopback CARE_BROWSER_WEB_ORIGIN. Its synthetic API-path cookie lasts
ten minutes; do not confuse it with a real employee account/session. Receipt
diagnostics omit reasons and idempotency keys. Never expose this fixture publicly.
The interrupted browser attempt did not verify any interaction. HTTP PASS does
not prove DOM behavior, beforeunload, browser cookies or actual Identity/Care/Order
rollout. Keep those acceptance gates open and runtime features default off.

## Local two-process cancellation contract (CARE-RETURN-026)

Use only a disposable PostgreSQL database. From services/order-service, set
ORDER_CORE_TEST_DATABASE to its synthetic test DSN and
ORDER_CARE_CONSUMER_CONTRACT_TEST=true, then run:

```powershell
go test ./internal/transport -run '^TestCareReturnContextWithPostgresAndEncryptedProofs$' -count=1 -v -timeout=240s
```

With CGO/compiler support, inherit GOFLAGS="-race -p=2" into the child process.
The parent serves Order's actual context/admission/cancellation handlers and
launches Care consumer tests. The new Care worker contract serves actual native
employee commands and private cancellation proofs with the production RS256/JWKS
validator and a synthetic issuer. Both services use their own random schema and
clean it up. No schema or feature activation on an application DB is authorized.

The cancellation tests exercise lost HTTP acknowledgement after the real Order
commit, unavailable proof preserving the pending barrier, cancellation before any
admission, actual scheduled retry with a fresh repository, audit/job dedupe and
terminal late-create/admission rejection. Only the transport fault switches and
pre-commit interruption are injected; no fabricated Order success receipt is used.
Test-only /contract-tests handlers exist solely in Go _test files, not runtime.

A PASS proves this actual handler/persistence/worker slice, not packaged service
startup, Identity/Web browser sessions, broker delivery or deployment. Continue
to keep rollout gates off until those acceptance and historical/lost-key recovery
requirements are satisfied. The Care workflow runs this contract automatically;
local results are not evidence that a hosted GitHub check or deployment passed.

JWT compatibility found by this test: Care accepts Identity BRANCH/CHANNEL grant
shapes alongside WAREHOUSE/GLOBAL (legacy DEPARTMENT remains parseable). These
non-global grants do not produce Care capabilities. A valid mixed-scope employee
token is no longer rejected wholesale; insufficient GLOBAL Care authority is 403.
Malformed/unknown scope remains 401. No new permission grant or IAM migration.

## Employee cancellation relay and panel (CARE-RETURN-025)

Identity/Web now implement the relay and panel previously listed as unwired below.
All gates still default off. No IAM migration or Keycloak change is needed beyond
the already seeded RETURN_CASE_VIEW/REVIEW GLOBAL grants and fresh employee tokens.
Do not use a role name or flat permission claim as a scope bypass.

For a separately approved acceptance environment only:

1. Satisfy the native Care/Order gates, migrations, private origins and distinct
   read/command credentials in CARE-RETURN-024 below. Keep auto-completion off and
   drain legacy writers; reconcile historical holds before enabling customer intake.
2. Configure the existing Identity Care origin/OIDC validation, parent
   IDENTITY_CARE_API_ENABLED and IDENTITY_CARE_STAFF_RETURNS_ENABLED, then the new
   IDENTITY_CARE_STAFF_INTAKE_CANCELLATIONS_ENABLED flag. Use private HTTPS or the
   existing explicit private-HTTP opt-in. Do not put Order command secrets here.
3. Configure ADMIN_CARE_RETURNS_ENABLED and independent
   ADMIN_CARE_INTAKE_CANCELLATIONS_ENABLED in Web. Existing login remains unchanged.
   The panel appears below the employee Return workspace at /admin/care/returns.
4. Use an intake UUID from the read-only inspector, not a guessed order ID or
   committed case. Lookup only reads status. No job/404 can also mean a disabled
   downstream gate; investigate rather than interpreting it as released.
5. Initial cancellation requires reason and explicit confirmation. A 202 is local
   pending status, not Order release. Refresh manually. REVIEW_REQUIRED needs
   investigation and an explicit reasoned retry at the latest revision.
6. Keep the page open when a write is uncertain. The same body/key is retained in
   memory with duplicate submission blocked and Retry-After honored; no sensitive
   browser storage is used. A 409 is not an instruction to create a different key.
   Lost-page/key/operator takeover remains a separate approved recovery policy.

Identity allowlists only GET/POST .../intakes/{caseID}/cancellation and POST
.../cancellation/retry beneath /api/v1/admin/care-returns-api. Web maps the same
suffix beneath /api/admin/care-returns. Native private Care/Order proof/command
routes must not become public gateway routes. Both relays reject unsafe successful
projections instead of showing fabricated release. Only an exact CONFIRMED result
is displayed as Order acknowledgement; it does not mean no other holds or refunds.

Before rollout, test actual browser cookie Origin/session expiry, VIEW-only and
wrong-scope access, late case creation, lost acknowledgements, lease recovery,
exhaustion/reviewed retry and conflicting historical identities through deployed
Care and Order. Local relay/provider tests are not full browser/cancellation E2E.

## Durable employee intake cancellation (2026-12-03, default off)

This section supersedes earlier statements that the native staff command and
retry worker are not wired. It does not enable Identity relay or Web controls.
Apply additive Care 000010 after 000009 and retain Order 000018. Startup Verify
now checks the job table and its immutable/terminal guards. Down refuses retained
jobs. Do not edit historical migration checksums or manually clear barriers.

Native employee routes (not currently allowlisted by Identity):

- GET/POST `/api/v1/admin/returns/intakes/{caseID}/cancellation`.
- POST `/api/v1/admin/returns/intakes/{caseID}/cancellation/retry`.

Use OIDC EMPLOYEE tokens. GET needs RETURN_CASE_VIEW#GLOBAL; mutations also need
RETURN_CASE_REVIEW#GLOBAL. Send one Idempotency-Key and JSON reason; retry also
requires the current expected_revision. Preserve exact body/key across uncertain
responses. Status responses exclude private reason, actor and proof fields.
202 means recorded/pending, never successful remote release. GET returns PENDING,
CONFIRMED or REVIEW_REQUIRED with revision, attempts and safe failure code.

For approved private acceptance only, configure:

- `CARE_RETURN_INTAKE_CANCELLATIONS_ENABLED=true` and existing proof-read gate.
- `CARE_ORDER_CANCELLATION_COMMAND_TOKEN` equals
  `ORDER_CARE_CANCELLATION_COMMAND_TOKEN` (dedicated printable secret, >=32 chars).
- `CARE_ORDER_CANCELLATION_READER_TOKEN` equals
  `ORDER_CARE_CANCELLATION_PROOF_TOKEN` (different from the command credential).
- `ORDER_CARE_RETURN_CANCELLATIONS_ENABLED=true`;
  `CARE_ORDER_SERVICE_BASE_URL` is the Order origin and `ORDER_CARE_HOLD_ORIGIN`
  is the Care origin. No `/api` suffix. Prefer private HTTPS.
- `CARE_ORDER_CANCELLATION_ALLOW_INSECURE_HTTP=false` by default; non-loopback
  private HTTP needs explicit opt-in. Configure the existing Order proof-origin
  HTTP opt-in separately if approved. Never reuse gateway/hold/admission/context
  credentials for these two capabilities.

Order must already use verified Care holds, with legacy writers disabled and
auto-completion off. Reconcile historical/unexplained holds before cutover.
The worker uses no cross-service DB access. Its empty-body private POST is
`/api/v1/internal/orders/{orderID}/care-return-cancellations/{caseID}` and its
stable key is `intake-release:{caseID}`. Keep it off public gateway routes.

Jobs poll every 2 seconds, claim one 30-second lease, retry up to eight attempts
with 2..256-second exponential backoff, and fence stale workers. Expired final
leases become REVIEW_REQUIRED/RETRY_EXHAUSTED rather than remaining stuck.
ORDER_CONFLICT requires investigation; ORDER_UNAVAILABLE never authorizes manual
release. Check provider config/proof identity and retry only after review, with
reason and the latest revision. Retry key evidence lasts 24 hours; revision checks
still prevent a stale reset after pruning. CONFIRMED is immutable. Monitor
`care_return_intake_release_total` and retained status, not private payload logs.

Historical local cancellations are not auto-enqueued; exact original actor,
reason and retry identity remain required. Lost keys/operator takeover need an
approved recovery policy, not SQL edits. This gate does not activate customer
intake, refunds, stock changes, scanner/storage or production deployment.

Tests use isolated PostgreSQL, controlled Order HTTP for the new worker, and the
existing actual admission/proof bridge. Full real cancellation/browser/deployment
acceptance and Identity relay/UI are still pending.

## Mandatory startup schema gate (2026-12-03)

The server now runs migrations.Verify after its bounded PostgreSQL connection
check, before telemetry initialization, S3 probes, workers or HTTP binding. Missing
history, missing permanent tables/columns, incomplete/mismatched names/checksums,
unknown newer versions, replica replication mode or altered/disabled immutable
history guards stop startup with a safe schema-verification error. No raw history
value, SQL driver error, connection string or business snapshot is emitted by the
verifier. Readiness is not available from a process that failed this startup gate.

Verification uses a READ ONLY / READ COMMITTED transaction and the shared form of
the migrator's advisory lock. A migration commit while waiting is visible to the
subsequent reads; the lock serializes cooperating jobs only, not arbitrary manual
DDL. Verification has a ten-second outer deadline and five-second statement
timeout; PostgreSQL ping plus verification share a fifteen-second startup budget.
Lock contention or unavailable metadata fails closed; finish/inspect the authorized
job and retry startup rather than disabling the guard. It is not continuous schema
monitoring and does not certify scanner freshness or downstream readiness.

The application account requires schema USAGE, SELECT on the selected schema's
care_schema_migrations ledger, and visibility of pg_catalog relation/column/trigger/
function metadata. No superuser, migration DDL or business-payload SELECT is needed
for Verify itself; the running application still needs its normal business grants.
The first existing schema in search_path must be the intended Care schema; fallback
tables/views in other schemas are not accepted. Never grant migration rights merely
to bypass a verification failure.

Use the same digest-pinned image for migration and application. A fresh database
must be migrated explicitly; a legacy schema without history requires an approved
baseline/reconciliation procedure, not synthetic ledger rows. For checksum/name
mismatch, inspect the deployed image, exact embedded SQL bytes (including newline
differences), history and authorized migration artifacts. Do not edit old SQL,
rewrite checksums, remove newer history or automatically run down migrations.
An older binary against newer history is deliberately rejected; rollback and
breaking-DDL rollout require their own drain/compatibility plan.

The guard checks required column presence, permanent-table kind and the three
versioned immutable trigger bindings/events/enabled modes, including their known
PL/pgSQL bodies. It is not a complete fingerprint of column types, indexes,
FK/check constraints, arbitrary function definitions or role grants. Keep reviewed
migration controls and deployment checks for those. Existing SQL files, REST
contracts, Return gates and financial/inspection policies are unchanged.

## ClamAV adapter and acceptance boundary (2026-12-02)

Default remains SCANNER_MODE=noop for development, and production still rejects
noop. To select the implemented adapter explicitly, configure SCANNER_MODE=clamav,
CLAMAV_NETWORK=unix, CLAMAV_ADDRESS to a mounted absolute daemon socket path and
CLAMAV_TIMEOUT (default 45s, allowed 1s..90s). The server startup probes PING and
VERSIONCOMMANDS/INSTREAM support with a ten-second outer deadline. No fallback is
performed when configuration or probe fails. Runtime scan failure blocks upload
completion; the entire Ticket API's readiness is not an antivirus-freshness probe.

If using TCP, set CLAMAV_NETWORK=tcp, CLAMAV_ADDRESS=trusted-private-host:3310 and
CLAMAV_ALLOW_INSECURE_TCP=true explicitly. Native clamd TCP has no authentication
or encryption; never expose it publicly or to arbitrary workloads. Prefer the
Unix socket, restrict its permissions and validate service/daemon network policy.
The adapter does not provide TLS or attest that a configured hostname is private.
Protocol reference: https://docs.clamav.net/manual/Usage/ClamdProtocol.html.

The scanner reads only the server-owned verified candidate via conditional ETag
GET, sends actual bytes (not an object URL/key) and checks exact size/SHA-256 before
accepting one complete clean reply. It permits four concurrent scans per replica,
caps input at 100 MiB and response at 4096 bytes, and respects cancellation and a
bounded deadline. Detection, daemon limit errors, unknown/multiple/truncated
replies, storage mismatch or timeout never publish new READY state. For ticket
attachments, a confirmed detection returns 422 MEDIA_UNSAFE. An unavailable
scanner or inconclusive daemon response returns 503 MEDIA_SCAN_UNAVAILABLE.
Other upload purposes retain the generic 503 on scanner failure. Raw findings
stay private. These failures do not persist INFECTED or
provide a quarantine UI. Keep the original upload deadline and existing durable
candidate cleanup; do not manually mark the record clean to bypass scanning.
Previously completed READY/ATTACHED records are not automatically reverified.

Before production acceptance, owners must verify the real engine/signature update
policy and freshness, private bucket/socket/network access and safe failure alerts.
Configure StreamMaxLength/MaxFileSize to cover the accepted upload ceiling and
enforce decompression/scan limits with AlertExceedsMax so limit-skipped content
cannot be mistaken for a full clean scan. Exercise representative allowed formats,
limit/error cases and a recognized safe antivirus test with the approved official
definitions. PING/capability success alone proves none of these policies.

The opt-in test TestClamAVRealDaemon requires CARE_CLAMAV_TEST_ADDRESS=127.0.0.1:PORT
for an ISOLATED daemon loaded with scanner/testdata/isolated.hdb. That definition
detects only the harmless ASCII fixture care-clamav-isolated-smoke, not real malware.
The test checks clean content and detection through the real engine. CI starts a
digest-pinned base image with only this fixture database, no FreshClam download,
non-root UID, read-only root and private loopback port. Never mount this test DB
into production; its PASS is protocol/engine integration evidence, not official
signature coverage or production acceptance. Official image reference:
https://docs.clamav.net/manual/Installing/Docker.html.

## Care CI and Dev Gate (2026-12-02)

The reusable Care workflow runs on relevant PR/dev paths and through the unfiltered
authoritative Dev Gate. It provisions isolated PostgreSQL 16 and uses only synthetic
test credentials. Full Care tests, vet/build and the actual Order HTTP/Care
persistence/proof subprocess contract run with job-wide GOFLAGS=-race -p=2 and
CGO_ENABLED=1. The host compiler's Windows race limitation is not a reason to skip
this Linux check. Workflow-shape tests guard the invocation and race/DB settings.

A successful local/container run does not mean GitHub CI or the full Dev Gate has
passed. After push, inspect the Care job and all other Dev Gate jobs on the same
commit. Do not disable tests/DB configuration or enable a rollout flag to make the
gate green. On failure distinguish compile/dependency setup, real PostgreSQL test,
race report and cross-service contract failures; fix the cause and rerun.

This workflow does not exercise a live broker/browser, scanner/provider acceptance,
or any production database. It does not deploy, sync permissions, expose Return
creation or authorize admission cancellation. Existing deployment gates still apply.

## Read-only Return intake status (2026-12-02)

### Private cancellation proof / Order primitive (2026-12-03)

Keep CARE_RETURN_CANCELLATION_PROOFS_ENABLED=false except in an approved isolated
acceptance environment. To test the private read, provision
CARE_ORDER_CANCELLATION_READER_TOKEN with >=32 printable non-space bytes, distinct
from the gateway token, hold-reader token and Order context/admission tokens. Route
GET /api/v1/internal/returns/{caseID}/intake-cancellation privately to Care, never
through a public Kong or customer/staff session. Its exact contract is in
care-service.openapi.yaml. 404/503/timeout never proves cancellation or release.

Use a read credential with access to the relevant private intent/cancellation/fence
metadata; the response contains customer and retry-digest identifiers and is not
public. Avoid request/response body logging. Existing Care 000009 is sufficient;
no historical Care SQL is edited. Apply additive Order 000018 before deploying the
new Order admission/hold readers. Its down migration refuses retained cancellation
evidence; do not delete history or disable guards to force rollback.

The Order internal primitive must have verified Care hold mode configured (legacy
Care event writes disabled), and auto-completion disabled. Reconcile historical
holds/admissions and drain mixed-version writers first: a boolean cannot prove
there is no overlapping untracked historical hold. Runtime DB roles need the new
table/trigger grants through the deployment owner. HTTPS is preferred; only an
explicitly approved private HTTP network may use the proof client's opt-in.

No runtime cancellation worker or staff command invokes this primitive yet. The
read and low-level reconciliation are not an operator recovery interface: do not
manually clear has_active_case or rewrite admission states. Staff authorization,
durable cross-service command retries/status and browser/broker acceptance remain
the next release gates. Public Return creation and rollout defaults are unchanged.

From services/care-service, use the source tool or build its binary separately:

```powershell
go run ./cmd/return-intake-status --limit 50
go run ./cmd/return-intake-status --case-id 11111111-1111-4111-8111-111111111111
go run ./cmd/return-intake-status --after-case-id 11111111-1111-4111-8111-111111111111 --limit 50
```

The UUID above is a placeholder. Supply DATABASE_URL securely using an authorized,
restricted SELECT-only DB account; do not put secrets in command arguments or
reports. Minimum readable columns in the correct private schema are:

- return_create_intents: case_id, customer_id, payload, created_at;
- return_intake_cancellations: case_id (000009 local cancellation status);
- return_cases: id, status, version;
- media_files: id, owner_id, purpose, status, scan_status, expires_at;
- return_hold_revisions: case_id, revision;
- outbox_events: aggregate_id, aggregate_type, event_type, published_at, attempts.

Reading payload at the DB level permits access to private snapshots; only trusted
operators may receive this account. The CLI's fixed projection does not output the
payload, customer/file IDs, addresses, notes, hashes or raw provider errors. Case
and Order IDs in the report are still private operational metadata. Do not publish
reports or expose this tool through a public HTTP handler. No application token,
feature activation, S3/Kafka client or migrations are needed for this local read.
Care migrations through 000009 must already exist. Both container recipes now bundle
`/app/care-return-intake-status`; select it with `--entrypoint`, pass only the
restricted operator DATABASE_URL at runtime and use an authorized private network.
Do not reuse the application or migration account. See the service README for
source/artifact builds and isolated image smoke. This is packaging, not a deployment
claim or admission cancellation capability.

The report contract is care-return-intake-status.v1. UUID ordering is deterministic;
use next_after_case_id only when has_more is true. Each invocation is a separate
snapshot, so concurrent inserts with an earlier UUID require a fresh scan. A case
not found returns items: [], not proof that Order has no reservation.

Review hints are diagnostic only:

- CASE_MISSING / RETRY_IDENTICAL_REQUEST_ONLY: if retrying, retain the original
  customer/key/body. The CLI does not recover an unavailable original key or replay
  a request. It does not check Order eligibility or local quantity availability.
- EVIDENCE_REVIEW_REQUIRED: at least one original file is no longer READY/CLEAN,
  same-owner RETURN_EVIDENCE and unexpired. Do not rewrite the frozen intent or
  attach replacement files under the original digest.
- OUTBOX_REVIEW_REQUIRED: inspect the existing publisher/lag runbook. Counts are
  unpublished events and unpublished events with previous attempts, not a DLQ count.
- PROOF_INTEGRITY_REVIEW_REQUIRED: the committed case lacks its current immutable
  revision. Preserve evidence and escalate; do not manufacture a proof in SQL.
- VERIFY_ORDER_PROJECTION: local publication is not confirmation of Order handling.
- CANCELLED_LOCAL / VERIFY_ORDER_ADMISSION_NO_RELEASE_PROOF: a terminal local
  cancellation prevents case creation. Do not retry intake or treat this as an
  Order release receipt. The private proof/Order primitive above must verify and
  retain the exact cancellation; the staff/retry command is not wired yet. Do not
  clear the Order barrier manually; escalate to the service owners.

order_admission_state is always NOT_QUERIED. This read-only tool cannot distinguish
an admission never attempted from an uncertain successful Order commit. It never
clears has_active_case, cancels/releases an admission, retries outbox or moves money
or stock. Mutating orphan recovery still requires the authenticated cross-service
command/retry wiring; accepting the policy alone does not release holds.
All public-create and auto-completion rollout gates remain in force.

### Local cancellation fence foundation (2026-12-03)

Apply additive 000009 with the same approved image used by the app. It locks intent
and case writes while backfilling existing intents; drain intake and schedule the
migration rather than editing existing histories. Terminal cancellation journals
block down migration. Old binaries are rejected by the exact-history startup gate;
do not roll back binaries or disable triggers to evade this protection.

FenceReturnIntakeCancellation is an internal repository primitive only, not a
DB-operator CLI or a staff REST API. Never invoke it through ad-hoc SQL or publish
it without verified staff permissions. It stores no raw retry key and does not
release an Order admission, change case status, delete intent/evidence, publish
closure proofs, send refunds or restock goods. No rollout flag changes. Order
release requires the authenticated proof/tombstone protocol above, not this local
method or diagnostic output. Its authorized command/recovery wiring remains gated.
Grant the runtime role the new table rights required by the trusted repository
and INVOKER triggers through the deployment owner, never grant clients direct SQL.

## Care intake admission integration (2026-12-02, release-gated)

Apply Care migration 000008 after 000007; existing SQL checksums are unchanged.
Keep CARE_RETURN_ADMISSIONS_ENABLED=false and public Return create relays off.
For isolated acceptance only, configure CARE_ORDER_ADMISSION_TOKEN with the exact
dedicated >=32-byte ORDER_CARE_RETURN_ADMISSION_TOKEN, distinct from gateway,
context/ownership and hold-reader secrets. Retain the existing private origin and
read token. Both Order and Care admission flags must be explicitly enabled for the
handshake; this does not enable any Web button or auto-completion.

On timeout/503, retry the EXACT customer/key/body. Care's immutable intent pins the
case, line IDs and validated snapshot before the first Order write. A retry loads
that intent even when own admission prevents fresh context reads. If the case
already committed, return it without another admission call; even CLOSED stays
closed after ordinary idempotency retention expires. No background retry worker or
operator listing endpoint is included. Pending intents block when the flag is off.

Intent JSON contains private address/order/note/evidence metadata: restrict DB and
backup access like existing Return snapshots; never log/dump the payload. Its raw
client key is omitted, but normal existing idempotency storage is unchanged.
Do not prune, truncate or update intents. The down migration refuses retained rows.
Historical cases are not backfilled. Drain legacy intake writers before gated
cutover; do not run mixed legacy/gated creation on different replicas.

Evidence is checked before admission and again at commit, not reserved by preflight.
If it expires, is cleaned/attached elsewhere, or a quantity conflict prevents the
Care commit, preserve the pending intent and Order barrier. Do NOT regenerate IDs,
clear flags, infer absence means cancellation, or change payload/key to repair it.
Escalate for the still-required ratified orphan recovery policy. This is a blocker
to public/production enablement, not an instruction to alter the live database.

## Order admission foundation (2026-12-02)

Order migration 000017 must follow 000016. Keep
`ORDER_CARE_RETURN_ADMISSIONS_ENABLED=false`. Its dedicated
`ORDER_CARE_RETURN_ADMISSION_TOKEN` must contain at least 32 characters and differ
from Order ownership/context reader tokens. Never route the private POST through
Kong or a browser. Auto-completion remains disabled, even if the admission flag is
enabled in an isolated test. Existing warehouse/context configuration is required.

An acknowledged admission proves a durable completion barrier, NOT a Care case.
Unknown outcomes must replay identical customer/case/order/hash/key. The receipt
is stable across retries; raw keys are not stored. PENDING has no TTL and cannot be
deleted or truncated. An unrelated closed case cannot release it. Exact verified
Care proof moves PENDING to CONFIRMED; other active/pending cases still block.
Do not clear has_active_case or repair journal rows manually to unstick an orphan.
Preserve evidence and coordinate a ratified recovery policy. There is currently no
safe cancellation/release API. Downgrade refuses any retained admission evidence.

Care Create is wired through the separate gate described above. Orphan recovery,
historical cutover, broker/browser and production acceptance are still required.

## Historical dev merge migration numbering (2026-12-02)

Dev now owns Shipping V29/V30. The unmerged Care seed filenames were moved from
V29/V30/V33 to V33/V34/V35 (Ticket/Return/Evidence); SQL contents are unchanged,
including historical numbering comments inside those files. Shipping migrations
are unchanged. Verify the complete release artifact has one file per version.
Existing local databases with the old Care numbering must NOT run this new stack
blindly: inspect flyway_schema_history and reconcile explicitly, or recreate only
a confirmed disposable local database. No live history repair, out-of-order switch
or automatic database rewrite is performed by this merge. PermissionSync and
session refresh remain mandatory after new permission seeds.

## Rejected Return closure (2026-11-30, release-gated)

Use the gated employee Return workbench with VIEW/REVIEW GLOBAL permissions. Inspect
the existing rejection, enter the closure reason and confirm `CLOSE_REJECTED`.
Never issue SQL status updates to close a real case. Preserve the exact key/body
after an unknown result; reload after a revision conflict rather than overwriting.
The action has no refund or stock side effect and creates an inactive immutable
hold revision plus outbox event. Verify Order processed the proof and aggregated
other cases before expecting its barrier to clear. A parked stream needs the
existing reconciliation procedure, not a manual flag reset. No new environment
variables or migration; default-off rollout and all previous acceptance gates apply.

> Service: `MS-06 care-service`  
> Updated: 2026-10-11  
> Scope: implemented Media and Ticket capabilities only

This runbook covers failure diagnosis and recovery for the currently implemented
Care Service. Older sections describe earlier checkpoints; the new sections above
supersede their scanner/intake limitations. Integrated refund execution, external
notification delivery and production malware-scanning acceptance remain incomplete.

## 1. Safety rules

### Verified-copy storage tests (not a rollout switch)

Apply schema migration **000006** before running the new completion path.
`Media.Complete` durably registers a server-only `care/verified-candidates/` key,
captures verified bytes with `S3.SnapshotTo`, scans that exact key and atomically
publishes its reference. Do not edit object references manually. Never bulk-delete
this namespace: it contains published evidence as well as abandoned candidates.
An uncertain storage/DB outcome must not trigger speculative deletion; retry
complete/read the record and allow the tracked cleanup worker to reconcile.

Pending attempts may publish for at most three minutes, never beyond original
upload/file expiry. Storage/scan work has a two-minute context budget. Cleanup
starts after one hour, closes the expired publication lease before deletion and
retains hourly deletion tombstones for late provider writes. Upload sources are
only deleted after upload URL expiry plus one hour and when no live media row
points at them. Do not prune this ledger without an explicit retention protocol.

Existing READY/ATTACHED evidence is preserved without a new verification claim.
Inventory old evidence and ratify a re-verification/quarantine plan separately;
do not blindly reset its status or alter case attachments. Rollback migration 000006
refuses while any publication exists; reconcile references/storage before downgrade.
Production malware-scanner policy and browser/production acceptance remain open.

To repeat the isolated provider test, run pinned SeaweedFS 4.48 with the checked-in
development-only S3 identity configuration, on a random 127.0.0.1 port and disposable
data. Quote dotted arguments in PowerShell (for example `'-s3.port=9000'`) so native
argument parsing does not split the flags. Do not use a persistent/live bucket or
production credentials. No per-service Compose configuration is required.

```powershell
$env:CARE_S3_VERIFY_TEST_ENDPOINT = '127.0.0.1:<disposable-port>'
go test ./internal/infrastructure/storage -run '^TestIntegrationVerifiedSnapshotWithRealS3$' -count=1
Remove-Item Env:CARE_S3_VERIFY_TEST_ENDPOINT
```

The test accepts only an explicit loopback endpoint, uses fixed development
credentials, creates a unique `care-verify-<uuid>` bucket and cleans only its own
objects/bucket. Default Go tests skip it without the opt-in variable. This tests
S3 behavior, not authenticated browser CORS or a real malware scanner.

- Treat PostgreSQL as the source of truth for Care-owned state.
- Never edit a published outbox row or create a replacement event by hand.
- Never set a media record to `READY`, `ATTACHED`, or `DELETED` manually.
- Never expose `CARE_INTERNAL_TOKEN`, S3 credentials, signed URLs, message content,
  internal notes, or evidence data in tickets, dashboards, or copied logs.
- Take a database backup before any recovery action that mutates production data.
- Record operator, reason, affected IDs, query/result counts, and timestamps for
  every manual action.

## 2. Initial triage

1. Check liveness: `GET /health/live` must return `200` even when dependencies fail.
2. Check readiness: `GET /health/ready` reports PostgreSQL and object-storage state.
3. Check recent structured logs using `request_id`; do not search by message/evidence
   content.
4. Check `/metrics` for HTTP failures, outbox lag, SLA alerts, media state counts,
   and cleanup failures.
5. Confirm whether the incident affects writes, reads, event publication, uploads,
   or only background processing before restarting anything.

## Return decision / reverse-pickup recovery

### Case-scoped Order hold rollout (keep disabled)

Apply Care migration 000007 and Order migration 000016 before this code. They
are additive; downgrade refuses retained Care revision history, active Order holds
or parked failure material. Do not drop/truncate live history to bypass the guards.

Configure Care `CARE_RETURN_HOLD_REVISIONS_ENABLED=false` and a dedicated
`CARE_ORDER_HOLD_READER_TOKEN` (>=32 bytes, different from CARE_INTERNAL_TOKEN).
Order uses `ORDER_CARE_RETURN_HOLDS_ENABLED=false`, `ORDER_CARE_HOLD_ORIGIN`
(origin only, preferably private HTTPS) and matching `ORDER_CARE_HOLD_TOKEN`.
Private HTTP requires explicit ORDER_CARE_HOLD_ALLOW_INSECURE_HTTP=true except
loopback tests. Browser/JWT/gateway credentials must never be used for proof reads.
Do not expose this endpoint through public Kong.

Provision `care.return-holds.v1` (order_id key, <=1 MiB records) and publisher/read
ACLs before any Return mutation runs this release. Care records revisions/outbox
on new mutations even while the reader/consumer flags are off; a missing topic
can block outbox publication, including later Ticket events. No historical rows
are fabricated by migration. Reconcile pre-existing cases and every existing
has_active_case barrier before consumer cutover; the consumer refuses an untracked
legacy barrier rather than guessing that it can clear it.

Order uses a dedicated consumer group ending `-care-return-holds-v1`, from earliest
offset for a new group. Each message must match its exact immutable Care revision.
Only after verified SQL application and broker acknowledgement does it advance.
One case closing cannot release another active case. Missing/invalid data is not
a release signal. REJECTED remains held until explicit CLOSE_REJECTED; this action
does not supply approved-return completion or refund APIs.

The existing opt-in Order/Care HTTP contract test now also exercises actual Care
hold revision reads, outbox payloads and Order SQL hold application/replay/release.
It bypasses Kafka and now uses real review, rejection and closure commands.
Run broker transport/failure/restart acceptance
separately before enabling the flags. Ensure service clocks are synchronized.

After three failures/backoff 1/2/4s, the encrypted record and partition/offset are
retained in core_care_return_hold_failures. The stream parks without committing
the offset (also if SQL parking fails). Inspect safe logs, preserve Kafka retention
and encryption keys, correct the source/schema/DB/configuration, reconcile state
and restart to replay the SAME offset. Never advance offsets past an unresolved
hold or decrypt/log event bodies casually. No operator replay/DLQ UI is provided.

ENABLE_AUTO_COMPLETE must remain false; Order refuses this feature otherwise.
Async delivery cannot make Care create and Order completion one transaction.
Public intake stays off until synchronous admission/finalization, broker
failure/restart tests, alerts and browser/E2E acceptance are ready. Rejected-case
closure is implemented but remains subject to those rollout gates.

### Gated Order return-context MVP dependency

Order implements the backend read behind `ORDER_CARE_RETURN_CONTEXT_ENABLED=false`.
Before isolated acceptance, configure a dedicated >=32-byte
`ORDER_CARE_RETURN_TOKEN` matching `CARE_ORDER_INTERNAL_TOKEN`, and
`ORDER_CARE_RETURN_WAREHOUSES_JSON` keyed by the exact Order warehouse ID.
Each destination requires real name/phone/street/ward/province/country_code=VN.
No default warehouse/address/parcel is supplied. Keep this route private; do not
add a public Kong route or forward customer cookies/JWTs as its credential.

Only core D2C CUSTOMER VIETQR orders with verified Payment allocation and delivery,
within 48 hours, no discounts/hold/active case/refund/reconciliation are supported.
Original encrypted packing handoff measurements must exist and match the root's
task/generation/seal/items digest; a conflicting stored shipment ID is rejected.
Missing legacy association bookkeeping alone does not invalidate the authenticated
root's Shipping-owned delivery. Missing or corrupt proof/destination yields 503;
ineligible business state yields 409. No synthetic parcel defaults or money math
for discounted orders are permitted. Shipping fees are excluded from ceilings.

Reconcile historical cases and retain Care as the sole return-quantity writer.
The read itself is not a reservation or an Order case hold. Keep customer creation
gated until case events/holds, rollout coordination and browser/E2E acceptance
are completed. Full refund orchestration remains a separate contract.
Care retains consumed quantities for completed cases and closed approved lines;
do not remove historical decisions/lines or run a second return-quantity writer.

`CARE_ORDER_SERVICE_BASE_URL` is the private Order origin only (no `/api` suffix,
path prefix, credentials, query or fragment); configure its dedicated
`CARE_ORDER_INTERNAL_TOKEN` separately. Prefer private HTTPS. Do not work around
a redirect by permitting redirects, passing browser cookies or changing host based
on the provider's Location header. Configure the final origin directly after its
owner confirms it. The adapter enforces a three-second total budget, JSON-only
successful replies, a 1 MiB body bound and exact requested-order correlation.

404 stays masked as not-found; redirects, malformed/unrelated/oversized context,
body stalls and transport failures remain dependency failures, never proof of
return eligibility or a reason to create a synthetic Order snapshot. Adapter
errors omit upstream body/Location/credential details. The limited backend wire
contract is accepted in CARE-RETURN-016; this does not add retries or open customer
Return creation. Order/Inventory/Payment/Finance gates remain in force before
integrated return/refund release.

Repeat backend interoperability on disposable PostgreSQL only:

```powershell
# Run from services/order-service; URL must identify the isolated test DB.
$env:ORDER_CORE_TEST_DATABASE='postgres://test-user:test-password@127.0.0.1:TEST_PORT/test-db?sslmode=disable'
$env:ORDER_CARE_CONSUMER_CONTRACT_TEST='true'
go test -p 1 ./internal/transport -run '^TestCareReturnContextWithPostgresAndEncryptedProofs$' -count=1 -timeout=90s
```

This test launches the real Order HTTP handler and Care consumer tests in their
own module. The Care persistence check uses its own random schema in the same
disposable test database and verifies create/replay/ownership/quantity limits.
It uses synthetic encrypted roots/provider facts, not live services, bank calls,
browser sessions or real refunds. No actual deployment is performed.

### Customer Return relay rollout gates

Web UI `/care/returns` is separate from legacy `/after-sales/{caseId}`. Enable only
after migration 000005, principal/session ownership tests and authenticated browser
acceptance. Flags are deliberately off in examples:

- Identity: IDENTITY_CARE_API_ENABLED=true, IDENTITY_CARE_RETURNS_ENABLED=true,
  IDENTITY_CARE_API_URL=the private Care origin, IDENTITY_CARE_INTERNAL_TOKEN matching
  Care. Prefer HTTPS; private HTTP requires explicit IDENTITY_CARE_API_ALLOW_INSECURE_HTTP.
- Web: CARE_RETURNS_ENABLED=true and the existing IDENTITY_UPSTREAM_URL/auth settings.
- Route `/api/v1/care-returns-api/**` to Identity, not directly to Care. Web's
  `/api/care-returns/**` owns browser same-origin writes. Neither the internal token
  nor forged X-User-ID/X-Permissions is accepted from a browser as identity proof.

This rollout allows existing-case list/detail, supplements and RETURN_EVIDENCE
upload/complete/owned access only. It does NOT enable creation or employee review,
refund execution, Inventory disposition or a real Order return-context provider.
Test real storage CORS/PUT/checksum/scan and signed access before rollout; keep the
production no-op-scanner guard. Existing Ticket routes and Order Return routes are
not redirected or silently migrated by these flags.

### Isolated real Shipping verification

`TestReturnShippingProviderLostAcknowledgement` uses a running Shipping HTTP
provider and a real Care repository. It never uses GHN: the Care adapter selects
FAKE/STANDARD. Use only disposable loopback services and test databases; the test
creates real provider rows and intentionally leaves them for inspection until the
test database/container is discarded. It creates/cleans an isolated Care schema.

Prepare Shipping from a commit containing return shipment migration/API (verified
with `da19709f` on feat/shipping-service); no branch merge is required. Run its server
with SHIPPING_ENV=local, a dedicated SHIPPING_DATABASE_URL, a 32+ character test
SHIPPING_INTERNAL_TOKEN, a test SHIPPING_FAKE_WEBHOOK_SECRET, loopback HTTP/gRPC
addresses, GHN/INTERNAL delivery/assignments disabled, and no Order endpoint.
The proof used a one-hour outbox poll interval and no Kafka broker; outbox rows are
durable but publication/consumption is NOT verified. Do not use this configuration
as a production deployment template.

From `services/care-service`, with the provider already running:

```powershell
# All three values must refer to the isolated test setup, never live credentials.
$env:CARE_TEST_DATABASE_URL = "postgres://test_user:test_password@127.0.0.1:23020/care_test?sslmode=disable"
$env:CARE_SHIPPING_TEST_ORIGIN = "http://127.0.0.1:28012"
$env:CARE_SHIPPING_TEST_TOKEN = "replace-with-the-isolated-shipping-token"
go test ./internal/repository/postgres -run '^TestReturnShippingProviderLostAcknowledgement$' -count=1 -v
```

Without CARE_SHIPPING_TEST_ORIGIN the provider test is skipped. The test rejects
non-loopback/non-HTTP targets and proves response-loss recovery using the real
provider response, not a mock response. Order context remains an explicit fixture;
this is not evidence of real Order eligibility or a complete return/refund saga.
The adapter never follows redirects, including with injected clients, and caps
request timeout at five seconds to protect internal service credentials.

### Requested-information supplements

Apply migration 000005 before deploying the supplement reader/writer. It adds an
append-only application-owned customer history table; its down migration removes
that history, so export/backup and reconcile before any rollback on a populated DB.
Old migrations must not be edited. The default-off browser relay is described above.
Native Care requests require the trusted internal token and immutable customer
principal header; only the server-side relay supplies these, never a browser.

For `POST /api/v1/returns/{caseID}/supplements`, preserve the original payload and
Idempotency-Key across retries. Only NEEDS_INFORMATION at expected_revision accepts
a new supplement; successful submission resumes REVIEWING. A stale revision or
wrong state returns 409; another owner sees 404. Same-key replay returns the original
200 response without another message/evidence link, including after state changes.
Ready/clean, owned, unexpired RETURN_EVIDENCE references only; six files per case.
An evidence error rolls back the complete supplement, state change and attachments.

### Decision and pickup recovery

An action requiring returned goods commits its immutable decision before calling
Shipping. A `503 DEPENDENCY_UNAVAILABLE` therefore does not mean approval was
rolled back. Retry the exact original action payload with the same actor and
`Idempotency-Key` while the action key remains valid (24 hours); do not generate a
new decision or manually change the case status. The retry reuses the persisted
decision and the deterministic Shipping key, then attaches the reference once.
After the key expires, reconcile the case and Shipping record before further
action; an unattended recovery worker is not implemented by this slice.

Persistent database contention returns `409 CONFLICT` after up to three attempts
for PostgreSQL serialization/deadlock aborts. The loop never retries external
Shipping requests or uncertain commits. Re-read the case before choosing a next
action. A changed-payload `409 IDEMPOTENCY_CONFLICT` must not be retried unchanged
under a newly invented key to bypass the original decision.

Do not attach a shipment to a decision with `return_required=false`. Linking a
reverse shipment does not mean goods received, stock sellable, or refund complete.
Provider acceptance and full Order/Care/Shipping E2E remain release gates.

## 3. Outbox backlog recovery

The business write and outbox insert are atomic. An unpublished row means the
business change is committed but Kafka publication is pending. The worker retries
with bounded exponential delay and uses the outbox UUID as the CloudEvents event ID.
Consumers must deduplicate by this ID.

Read-only diagnosis:

```sql
SELECT COUNT(*) AS pending,
       MIN(created_at) AS oldest_created_at,
       MAX(attempts) AS max_attempts
FROM outbox_events
WHERE published_at IS NULL;

SELECT id, event_type, topic, partition_key, attempts,
       created_at, next_attempt_at, LEFT(COALESCE(last_error, ''), 300) AS last_error
FROM outbox_events
WHERE published_at IS NULL
ORDER BY created_at
LIMIT 100;
```

Recovery:

1. Verify Kafka broker and topic availability from the service network.
2. Verify `KAFKA_BROKERS` and `KAFKA_CARE_TOPIC`; do not change event types or
   partition keys during recovery.
3. Restore Kafka connectivity and leave the worker running. Eligible rows retry
   automatically.
4. If delayed `next_attempt_at` values make recovery unacceptably slow, an authorized
   database operator may advance only pending rows after the broker is healthy:

```sql
BEGIN;
UPDATE outbox_events
SET next_attempt_at = NOW()
WHERE published_at IS NULL
  AND next_attempt_at > NOW();
COMMIT;
```

5. Confirm pending count drains, `published_at` is populated, and consumers observe
   no duplicate side effects.

Do not reset `attempts`, clear `last_error`, set `published_at`, or republish payloads
from a separate script. There is currently no DLQ; persistent poison-event handling
is a release gap tracked by `CARE-130`.

## 4. Stuck upload and media cleanup

Lifecycle interpretation:

- `PENDING_UPLOAD`: session exists; object may not exist yet.
- `UPLOADED` / `SCANNING`: reserved for asynchronous scanning work.
- `READY`: clean unattached object that may be referenced before expiry.
- `ATTACHED`: referenced by a business aggregate and excluded from orphan cleanup.
- `REJECTED`: verification or scanning rejected the object.
- `EXPIRED`: orphan selected for deletion; deletion may be retrying.
- `DELETED`: storage removal succeeded and tombstone was committed.

Read-only diagnosis:

```sql
SELECT status, scan_status, COUNT(*)
FROM media_files
GROUP BY status, scan_status
ORDER BY status, scan_status;

SELECT id, owner_id, purpose, status, scan_status, object_key,
       created_at, expires_at, updated_at
FROM media_files
WHERE status IN ('PENDING_UPLOAD', 'UPLOADED', 'SCANNING', 'READY', 'REJECTED', 'EXPIRED')
  AND expires_at <= NOW()
ORDER BY expires_at
LIMIT 100;
```

Recovery:

1. Check `care_media_cleanup_objects_total{outcome="failed"}` and storage errors.
2. Restore object-storage connectivity and credentials.
3. Leave rows in `EXPIRED`; the cleanup worker retries them automatically.
4. Confirm successful retries increment the `deleted` counter and set database state
   to `DELETED` with `deleted_at`.
5. For an `ATTACHED` item, stop. It is intentionally excluded until retention and
   legal-hold policy `CARE-MEDIA-009` is ratified.

Do not manually delete an attached object, reuse an old signed URL, extend
`expires_at`, or mark an object clean. A `SCANNING` record in the current build is a
signal for investigation because production asynchronous scanning is not released.

## 5. SLA alert worker

SLA alert markers and outbox events are committed in the same transaction. Paused,
completed, resolved, and closed milestones are excluded.

```sql
SELECT milestone_type,
       COUNT(*) FILTER (WHERE completed_at IS NULL AND paused_at IS NULL) AS active,
       COUNT(*) FILTER (WHERE near_breach_alerted_at IS NOT NULL) AS near_alerted,
       COUNT(*) FILTER (WHERE breach_alerted_at IS NOT NULL) AS breached_alerted
FROM ticket_sla_milestones
GROUP BY milestone_type;
```

If alerts stop, check PostgreSQL and outbox health first. Do not clear alert timestamps
to force delivery; that creates a second logical alert. Notification delivery is not
yet integrated, so Kafka publication currently proves intent publication only.

## 6. Dependency degradation

| Dependency | Expected behavior | Operator action |
| --- | --- | --- |
| PostgreSQL unavailable at startup | Process fails fast; readiness is unavailable. | Restore database, verify migrations, then restart. |
| PostgreSQL unavailable at runtime | Business calls fail safely; workers retain no in-memory source of truth. | Restore database and verify pending outbox/media/SLA work. |
| Object storage unavailable at startup | Process fails while ensuring the private bucket. | Restore endpoint/credentials/bucket policy, then restart. |
| Object storage unavailable at runtime | Readiness returns `503`; media operations fail; cleanup remains retryable. | Restore storage and verify `EXPIRED` rows drain. |
| Kafka unavailable | Business writes continue with pending outbox rows; publisher retries. | Restore broker/topic and monitor backlog drain. |
| OTLP collector unavailable | Core business processing continues; trace export may be lost. | Restore collector and validate exporter logs. |
| Order ownership dependency absent | Ticket requests with `order_id` fail closed. | Do not bypass ownership verification; wait for the ratified contract. |

## 7. Migration and rollback

Production rollout order:

1. Back up the Care database and verify the backup is readable.
2. Run the versioned `*.up.sql` files using a dedicated migration job.
3. Verify schema objects and constraints.
4. Deploy application instances only after the migration job succeeds.
5. Run readiness and a non-destructive API smoke test.

The application never mutates schema at startup. Rollback SQL is validated by the
isolated-schema integration test, but using a down migration in production deletes
data for `000001`; it is therefore a disaster-recovery operation, not a normal
application rollback. Prefer rolling the application forward or restoring a tested
backup. Run destructive down migrations only with incident/change approval and a
verified recovery point.

Local migration verification:

```powershell
$env:CARE_TEST_DATABASE_URL = "postgres://care_user:care_password@localhost:5438/care_db?sslmode=disable"
go test -count=1 -run '^TestIntegration' ./internal/repository/postgres
Remove-Item Env:CARE_TEST_DATABASE_URL
```

The test creates and drops only a random `care_it_*` schema in the configured test
database. Never point `CARE_TEST_DATABASE_URL` at production.

## 8. Backup and restore verification

At minimum, a production readiness exercise must prove:

1. a consistent PostgreSQL backup can be restored into an isolated environment;
2. migration version and row counts match the recovery point;
3. ticket/message/note separation remains intact;
4. pending outbox rows remain pending and published rows retain event IDs;
5. media metadata still points to the expected private bucket objects;
6. readiness and read-only smoke tests pass before traffic is enabled.

Object storage requires its own versioning/backup policy. Restoring database metadata
without matching objects is not a complete Care recovery.

## 9. Current procedural gaps

### Employee Return relay preparation (2026-11-30)

Case-bound employee evidence access is now implemented through the same default-off
staff/Web Return gates. Apply Identity V40 after V39, sync permissions for affected
ADMIN principals and refresh employee sessions before testing
`RETURN_CASE_VIEW#GLOBAL` + `RETURN_EVIDENCE_VIEW#GLOBAL`. The old unavailable-file
notes in earlier checkpoints are superseded by this implementation, not by production
acceptance. There is no Care schema change and no waiver grant added by V40.

`MEDIA_ACCESS_URL_TTL` controls signed-link lifetime (default ten minutes). Treat the
URL as a temporary bearer secret: no logs, tickets, persistent browser storage or
analytics capture. Object storage access logs must redact signature query values.
Configure private storage and its public signing endpoint correctly; production
Web only opens HTTPS URLs. Loopback HTTP is accepted only in non-production builds.
Validate real browser downloads, object permissions/expiry, scanner state, staff
denials and audit-before-signing behavior before enabling. A previously issued URL
cannot be revoked just by removing an IAM grant; keep TTL appropriate to policy.

Audit action `RETURN_EVIDENCE_ACCESS_AUTHORIZED` means association/authorization was
verified before signing, not that signing or a download succeeded. If audit storage
fails, issuance fails closed. Attached media is not subject to its old orphan-upload
expiry, but must remain ATTACHED and CLEAN. Private staff access never reuses the
customer-owned generic media endpoint or accepts a client-supplied owner ID.

Web now has a separate `/admin/care/returns` workspace and
`/api/admin/care-returns/cases*` BFF. Keep `ADMIN_CARE_RETURNS_ENABLED=false`
alongside the default-off Identity staff flag until acceptance. Configure the
existing `IDENTITY_UPSTREAM_URL` including `/api/v1` and trusted `WEB_PUBLIC_URL`;
do not point this BFF directly at Care or change login mode just for Return.
After V39/PermissionSync/session refresh, verify the new REVIEW/DECIDE permissions
in the employee session as well as scoped JWT grants. The menu is flag + VIEW gated.
Private evidence opening uses its case/file endpoint and separate evidence grant;
no customer-media impersonation is used.

For an uncertain write, stay on the page and use its exact-request retry control.
The key/body are intentionally not persisted in browser storage. If a page/session
is lost, reconcile the case/decision and Shipping reference before any new write;
do not assume refreshing the page means the old command failed. Validation or
409 locks new edits until detail reload. Browser/provider acceptance remains open.

Identity exposes an independent native relay at
`/api/v1/admin/care-returns-api/cases`, `/{case_id}` and `/{case_id}/actions`.
This does not change the legacy Order Return screens. Relay configuration alone
does not enable the separate Web workspace flag described above.
Keep `IDENTITY_CARE_STAFF_RETURNS_ENABLED=false` until dedicated acceptance.

Preparation, not an instruction to enable production now:

1. Apply Identity V38 then V39 and V40 in order. Care seeds are additive; verify the complete
   deployment migration stack first (Shipping V29/V30, Procurement V31 and
   Promotion V32 are on dev). Do not renumber migrations
   already applied to any database or enable Flyway out-of-order as a shortcut.
2. V39 seeds VIEW/REVIEW/DECIDE and grants only enabled, non-archived ADMIN bundles.
   It seeds but deliberately does not grant REFUND_WITHOUT_RETURN. Any waiver
   assignment needs an approved IAM role policy; no role-name authorization bypass.
3. Run PermissionSync for affected ADMIN principals, then refresh their sessions.
   Confirm exact `RETURN_CASE_*#GLOBAL` grants, not only flat permissions.
4. Configure `IDENTITY_CARE_API_URL` as the Care origin without `/api`. Prefer
   private HTTPS; explicit `IDENTITY_CARE_API_ALLOW_INSECURE_HTTP=true` is only for
   a controlled private/local HTTP network. Configure Care OIDC issuer/JWKS/audience
   to validate Identity's employee access tokens. Staff relay uses the validated
   employee bearer, not `IDENTITY_CARE_INTERNAL_TOKEN` or a forged customer ID.
5. Verify both parent `IDENTITY_CARE_API_ENABLED` and independent
   `IDENTITY_CARE_STAFF_RETURNS_ENABLED` gates in isolation. The customer
   `IDENTITY_CARE_RETURNS_ENABLED` gate has no effect on this employee relay.
6. Before enabling, prove real browser cookie Origin checks, expired sessions,
   active staff permissions, stale revisions, identical replay and reverse-pickup
   recovery with the deployed Care/Shipping providers. No refund execution is exposed.

Only GET cases/detail/case-bound evidence and POST actions are allowlisted.
Generic private media, create, inspection and refund endpoints remain inaccessible
through this relay.
VIEW includes review amounts/ceilings, not Payment execution evidence or private
signed URLs. Review/decision writes also require VIEW because they return that
same review context. Staff should not use customer media endpoints for evidence.

If approval committed but Shipping failed, preserve the original Idempotency-Key
and exact JSON body. Replay them to recover the immutable decision's shipment
reference. A 503 is not evidence that the decision rolled back. Do not change
approved quantities or issue money movement as a recovery step.

Local verification uses HTTP test providers and disposable PostgreSQL only;
production permissions, real browser sessions and provider acceptance are separate.

- Inbox/DLQ inspection and replay: consumer framework is not implemented.
- Refund reconciliation: refund workflow and ownership contract are not implemented.
- Attached-media deletion/export/redaction: retention and legal-hold policy is not
  ratified.
- Production malware recovery: the adapter is implemented, but official signature
  acceptance and controlled quarantine operations remain open.
- Notification delivery reconciliation: Notification Service contract is not
  ratified.

These gaps must remain visible in the delivery plan and must not be handled with
manual database state changes.

## Admitted native customer intake write (CARE-RETURN-035)

Keep `CARE_CUSTOMER_RETURN_CREATE_ENABLED=false` until explicit acceptance.
This private trusted-customer route is `POST /api/v1/returns/intakes`, not the
legacy `POST /returns`, and is not exposed through Identity/Web/Kong yet.
Requires `CARE_RETURN_ADMISSIONS_ENABLED`,
`CARE_CUSTOMER_INTAKE_HISTORY_ENABLED`,
`CARE_RETURN_INTAKE_CANCELLATIONS_ENABLED`,
`CARE_RETURN_CANCELLATION_PROOFS_ENABLED` and staff OIDC. Existing startup checks
for Order reader/separate writer, proof/release credentials and secure origins
remain mandatory; enabling this flag alone is not sufficient. Recovery workers,
staff permissions/session refresh and private proof connectivity must be accepted
before rollout. No deployment values or live flags were changed by this slice.

Request: exactly one visible-ASCII `Idempotency-Key` of 16-128 characters,
`application/json`, at most 65536 bytes, no query. The six required fields are
`order_id`, `requested_resolution=RETURN_AND_REFUND`, `reason_code`,
`customer_note` (explicit empty string allowed), `lines` and `evidence_file_ids`
(explicit empty array allowed). No customer identity, amount, snapshot, arbitrary
URL or unknown/duplicate field is accepted. Evidence must pass existing owned
READY/scan policy; this endpoint neither uploads nor waives it.

201/200 return only the versioned local receipt. A first acknowledgement reload
uses persisted time so replay remains stable. A failed reload can return 503
after commitment. Persist original command/key before sending and retain them
on every uncertain outcome. Replay the identical pair only; do not create a new
key, assume a timeout rolled back, or treat an empty local history as Order
absence. Legacy-key replay without an admission intent is 409, not an admitted
receipt. Terminal admitted cases replay without reopening. Ordinary idempotency
expiry does not expire durable intents. Lost-key recovery must use existing
staff/history review, not automatic customer resubmission/cancellation.

Next: separately reviewed Identity/Web admitted-write allowlists and customer
form with original-command retention and stale/uncertain response handling.
Real browser and full Order/Care/recovery acceptance are still required. This
does not implement refund execution, Inventory inspection/restock or new events.
# Examination result consumer checkpoint - CARE-RETURN-052

Apply Care migration 000012 using the existing authorized migration job before
starting the matching binary. Server Verify requires all three new tables and
enabled retention/immutability guards. Existing SQL/checksums are unchanged.
Down migration refuses any retained inbox/rejection/observation; never disable
guards, delete evidence or alter migration history to force rollback.

Keep `CARE_RETURN_EXAMINATION_EVENTS_ENABLED=false` until acceptance. Enabling
requires explicit valid `KAFKA_BROKERS` host:port entries and the preprovisioned
private `inventory.return-examinations.v1` topic. Group is fixed to
`care.return-examinations.v1`; a new group starts at earliest, including retained
history. Review replay capacity and existing group offsets before activation.
Use broker/network ACLs restricting publication to Inventory and consumption to
Care. Current adapter has no SASL/TLS configuration: use only an approved private
network, or implement secure transport before an environment requiring it.
CloudEvents source/type/key validation cannot replace broker authentication.
Inventory dispatcher is independently gated; enabling Care does not enable it.

Offset acknowledgement follows durable DB ingress, not successful projection.
Ingress rejects invalid/private fields into `return_examination_rejections`
(topic/partition/offset/content hash/fixed code only). Canonical event ID + hash
dedupes retries; collisions never overwrite earlier evidence. Broker records are
bounded by the reader's 1 MiB limit, valid events by 32 KiB. Provision topic and
producer size limits; oversized/unreadable records must not be skipped silently.

Use an authorized read-only DB role to inspect aggregate counts by
`return_examination_inbox.status,failure_code`, oldest pending `received_at`,
`attempts,next_attempt_at` and rejection counts, together with consumer-group lag.
Do not export payloads, provider data or connection strings into logs/tickets.
Pending missing scope retries 8 times with 1/2/4/8/16/32/64-second backoff.
Database failure rolls back and retries without consuming a business attempt.
Terminal REJECTED and source collision evidence remain immutable. Stop activation
and reconcile against Inventory's retained request/receipt/event and Care's
exact decision/shipment when scope is missing/stale/conflicting. An audited
terminal-redrive tool and automated lag/backlog alerts are not implemented;
do not reset statuses or group offsets manually as a substitute.

One observation and system audit are committed atomically with APPLIED. This is
Inventory's quarantined factual result, not independent Care verification of
custody, food safety, stock disposition, case completion or refund authority.
No new REST/UI surface exists in 052; scoped audited staff display is next.
Real warehouse/provider/full Return acceptance remains required before enabling.

## Refund requests (default off)

Care decides eligibility and amount; Order owns money, beneficiary and execution. Care never
stores bank data and never confirms a transfer itself.

Enable in Care with `CARE_REFUND_REQUESTS_ENABLED=true`, `CARE_ORDER_SERVICE_BASE_URL` and a
distinct `CARE_ORDER_REFUND_TOKEN` (>=32 bytes, not reused by any other Order credential).
Enable the same capability in Order with `ORDER_CARE_REFUND_REQUESTS_ENABLED=true` and
`ORDER_CARE_REFUND_TOKEN` set to the same value. Apply Care migration 000013 and Order
migration 000019 first. Leave both flags off until a staging return has been driven end to end.

Flow: a decision creates an obligation (`PENDING_APPROVAL` when goods must come back, `APPROVED`
otherwise). Inventory's examination observation releases a waiting obligation. The Care worker
POSTs the request to Order (idempotency key = obligation id, so a lost response is safe to
repeat) and then polls every 30 seconds. FINANCE sees the request in Order, creates the
approval with the customer's beneficiary, and executes and verifies the transfer under
Order's maker-checker rules. Order `FULFILLED` becomes `SUCCEEDED`; `CANCELLED` becomes `FAILED`.

Operate: staff read `GET /api/v1/admin/returns/cases/{caseID}/refund` (RETURN_CASE_VIEW).
Metric `care_refund_request_total{outcome}` counts requests and polls; watch
`persist_conflict_or_error` and `retry`. After eight failed attempts or a permanent Order
rejection the obligation becomes `FAILED` with `failure_code` `ORDER_UNAVAILABLE` or
`ORDER_REJECTED`; there is no automatic reopen, so review the Order request before acting.
Never edit `refund_obligations` by hand.

## Return decision events (default off)

`CARE_RETURN_DECISION_EVENTS_ENABLED=true` makes Care enroll `vn.omama.care.return.decision-recorded.v1`
on `care.return-decisions.v1` (key order_id) in the same transaction as each decision, delivered by the
existing outbox worker. Create the topic and ACLs first: an unprovisioned topic makes the outbox retry.
The flag is not retroactive and carries no staff identity or free text. No consumer exists in this repo;
Notification email/push stays blocked on its recipient-resolver contract.

## Disposal results (default off)

Inventory records that an approved disposal was physically completed and publishes
`vn.omama.inventory.return.disposal.completed.v1` on `inventory.return-dispositions.v1`
(same `INVENTORY_RETURN_EVENT_DELIVERY_ENABLED` gate as examinations). Care consumes it with
`CARE_RETURN_DISPOSITION_EVENTS_ENABLED=true`, which also requires
`CARE_RETURN_EXAMINATION_EVENTS_ENABLED=true` and valid `KAFKA_BROKERS`. Apply Inventory
migrations 000016-000017 and Care migration 000014 first; create the topic and ACLs before
enabling. A completion is bound to Care's own examination observation (case, decision,
request, receipt, scope hash, warehouse, quantities not above what was examined). If the
examination event has not been projected yet the completion retries (up to 8 attempts) and is
then rejected with `EXAMINATION_UNAVAILABLE`; any other mismatch is rejected at once with a
fixed code. Rejections keep only hashes. Observing a disposal never changes the case, stock or
refund: destroying goods is not a refund prerequisite. Staff read:
`GET /api/v1/admin/returns/cases/{caseID}/disposal` (RETURN_CASE_VIEW). To show it to staff also set `IDENTITY_CARE_STAFF_DISPOSAL_READ_ENABLED=true` (Identity, needs the existing Care returns relay) and `ADMIN_CARE_DISPOSAL_READ_ENABLED=true` (Web). Kong routing for `care-returns-api` is unchanged.

## Return rollout checklist (all flags default off)

Gateway: `services/api-gateway/config/kong.yml` routes `/api/v1/care-returns-api` and
`/api/v1/admin/care-returns-api` to Identity (service `identity-care-returns-bff`, no Kong retry,
15s read timeout above Identity's own 10s Care bound). Routing does not enable anything: every
Identity/Care/Web flag below still gates its own endpoint with 404 when off. Earlier notes saying
"no public Kong route" describe the state before this.

Production Kong (Coolify) runs in database mode (`KONG_DATABASE=postgres`) and does not read
`kong.yml`, so merging the file or restarting Kong adds no route. Until the route exists, a public
call to `/api/v1/admin/care-returns-api/...` returns `400 transcoding requests require a .proto file`
(it falls into the `catalog-api` gRPC route) and the admin Care page shows a generic upstream error.
The route must be created once through the Kong Admin API (`:8001` on the Kong container, reachable
from the host; do not expose it publicly). Production reaches Identity as `identity-svc:8016`, not
`identity-service` as in `kong.yml`, so keep that host:

```sh
KIP=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}} {{end}}' <kong-container> | awk '{print $1}')
curl -X POST "http://$KIP:8001/services" -H 'Content-Type: application/json' \
  -d '{"name":"identity-care-returns-bff","protocol":"http","host":"identity-svc","port":8016,"connect_timeout":3000,"read_timeout":15000,"write_timeout":10000,"retries":0}'
curl -X POST "http://$KIP:8001/services/identity-care-returns-bff/routes" -H 'Content-Type: application/json' \
  -d '{"name":"identity-care-returns-staff","paths":["~/api/v1/admin/care-returns-api(/|$)"],"methods":["GET","POST","OPTIONS"],"strip_path":false,"regex_priority":15}'
```

Add `identity-care-returns-customer` (`~/api/v1/care-returns-api(/|$)`, same options) only when the
customer-side flags are enabled. Check: an unauthenticated call to the staff path must return `401`
(not `400`). Remove only the affected route when rolling back. Delete the shared Kong
service only after all dependent routes have been retired.

### Same-SKU exchange through warehouse examination

1. Back up Care and rehearse migrations 15 and 16 on an isolated copy. Use a V16-aware
   runtime before enabling intake. An older runtime may refuse the ledger.
   Once a case exists, the down migration deliberately refuses to discard it.
2. Enable Inventory inspection requests, goods receipts, examinations, custody
   and event delivery. Configure the same receiving warehouse in Identity
   and Inventory. Keep Inventory on the private network. Verify the OIDC
   issuer, audience, signing key, scoped employee grants and service tokens.
3. For a company pickup, enable Shipping internal delivery, set
   `CARE_RETURN_CARRIER=INTERNAL` and configure the Shipping endpoint and
   matching service token. The internal record has zero COD. It does not
   book a courier. Keep the outbound GHN environment independent.
4. Enable Care admissions, pickup recovery, inspection requests, Kafka examination
   events and reads. Verify delivery on `inventory.return-examinations.v1`.
   Enable the matching staff relays in Identity and Web. The route below
   shares Identity's zero-retry service. Check for an existing route first.

```sh
curl -fsS -X POST "http://$KIP:8001/services/identity-care-returns-bff/routes" -H 'Content-Type: application/json' \
  -d '{"name":"identity-return-goods-staff","paths":["~/api/v1/admin/return-goods-api/requests/[a-f0-9-]{36}/(goods-receipt|examination)$"],"methods":["GET","POST"],"strip_path":false,"regex_priority":15}'
```

5. Check for 401 without a session and 200 with a scoped warehouse employee
   on a registered request. Set `CARE_SAME_SKU_EXCHANGE_ENABLED=true` on
   Care first, then Web. Disable the Web option first to pause new intake.
   Keep examination consumers and reads available for existing cases.
6. Approve a physical return with zero refund, register the inspection,
   receive and examine it. Verify one quarantined observation, no refund
   work and unchanged sellable stock. Unknown or missing units require
   review. `INSPECTED` leaves the Order hold active. The returned item stays quarantined.

### Optional QA handover

- Apply Identity V45. It adds only the permission catalogue entry. Assign
  `RETURN_REPLACEMENT_ISSUE` to a temporary QA employee for the receiving
  warehouse and synchronize the exact warehouse grant to Keycloak. No global
  grant, receipt permission or administrator role substitutes for that grant.
- For a pre-approved internal demo, provision one `qa_replacement_units` row
  in Care using the exact case, decision, warehouse from the examination,
  and original SKU. Only single-line, single-unit allocations are supported.
  Do not provision from customer input or copy sellable Inventory balances.
  Neither the migration nor Web seeds any inventory automatically.
- Enable `CARE_QA_REPLACEMENTS_ENABLED` in Care and Web. Set `CARE_QA_REPLACEMENT_WAREHOUSE_ID` on Care and `IDENTITY_RETURN_GOODS_WAREHOUSE_ID` on Identity to the same warehouse UUID (required for a GLOBAL `RETURN_REPLACEMENT_ISSUE` grant; missing either returns 503 `REPLACEMENT_WAREHOUSE_NOT_CONFIGURED`). Use the warehouse
  returns page to pack one dedicated unit and record internal handover. No
  external shipment is booked. Confirm from the owner's case detail.
- Check one PACK, DISPATCH and CONFIRM event. Only confirmation writes the
  completed case revision and inactive Order hold. Never retry with a fresh
  command key after an uncertain response. Disable temporary QA assignments
  and revoke sessions after acceptance. Keep the allocated unit and ledger
  for audit. The down migration refuses to delete provisioned units.

Staff tokens carry every permission as `permission_grants` and exceed 4 KB, so the Web access-token
cookie is split across `oma_access_token`, `oma_access_token.1`, ... Migrations that add permissions
(V39/V40) do not reach Keycloak: each affected principal needs
`POST /api/v1/admin/iam/principals/{principalId}/sync-permissions?forceRelogin=true` once, then a
fresh sign-in, before Identity accepts `RETURN_CASE_*` from the token.

Order of enabling, one step per release, with rollback = turn the flag off (data stays):
1. Schema: Care 000013-000014, Inventory 000016-000017, Order 000019 applied; Care startup `Verify` passes.
2. Topics and ACLs: `infra/kafka/provision-care-return-topics.sh` (see `infra/kafka/README.md`).
3. Care core: `CARE_CUSTOMER_RETURN_CREATE_ENABLED`, `CARE_RETURN_INTAKE_OPTIONS_ENABLED`,
   `CARE_CUSTOMER_INTAKE_HISTORY_ENABLED`; Identity `IDENTITY_CARE_RETURNS_ENABLED` and the matching
   `IDENTITY_CARE_RETURN_*` flags; staff `IDENTITY_CARE_STAFF_RETURNS_ENABLED`.
4. Inspection chain: `CARE_RETURN_INSPECTION_REQUESTS_ENABLED`, `CARE_RETURN_CUSTODY_READ_ENABLED`, then
   Inventory `INVENTORY_RETURN_EVENT_DELIVERY_ENABLED`, `CARE_RETURN_EXAMINATION_EVENTS_ENABLED`,
   `CARE_RETURN_EXAMINATION_READ_ENABLED`, then `CARE_RETURN_DISPOSITION_EVENTS_ENABLED` (needs examinations).
5. Refund: Order `ORDER_CARE_REFUND_REQUESTS_ENABLED` + `ORDER_CARE_REFUND_TOKEN`, then Care
   `CARE_REFUND_REQUESTS_ENABLED` + `CARE_ORDER_REFUND_TOKEN`. Watch Order finance approvals before widening.
6. Events: `CARE_RETURN_HOLD_REVISIONS_ENABLED` (Order hold adapter) and `CARE_RETURN_DECISION_EVENTS_ENABLED`.
7. Staff reads in Identity and Web: `IDENTITY_CARE_STAFF_EXAMINATION_READ_ENABLED`, `..._CUSTODY_READ_...`,
   `..._DISPOSAL_READ_...`, `IDENTITY_CARE_STAFF_REFUND_READ_ENABLED` with Web `ADMIN_CARE_*_READ_ENABLED` (including `ADMIN_CARE_REFUND_READ_ENABLED`). Ticket release needs no flag: it ships with the existing claim permission.

Acceptance still required in staging and not done in this repository: end-to-end case through real Order,
Inventory, Shipping and Kafka; Kong reload check; `-race` CI run; alerts for refund FAILED, outbox age and
consumer lag; backup/restore of the Care database with migrations 000013-000014.

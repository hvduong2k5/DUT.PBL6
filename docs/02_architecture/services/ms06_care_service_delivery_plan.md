# MS-06 Care Service - Delivery Plan and Traceability

> Status: **Execution checklist**  
> Updated: 2026-12-06
> Design: [Technical baseline](./ms06_care_service_design.md)  
> Decisions: [Decision log](./ms06_care_service_decision_log.md)

## 1. How to use this document

Cross-service session handover: [Care, Promotion, Procurement and Shipping](../../06_operations/handover/README.md).
Read its branch snapshots and migration integration warnings before resuming after an account/thread change.

### Current task and remaining scope - 2026-12-05

### PR review checkpoint - 2026-12-06

Merged local dev 22f95689 into the existing Care feature branch as 73f862ba, without
conflicts. No migration numbers changed; dev's architecture/contracts removal of
MS-09 Finance remains intact. The future refund-owner ratification (060) must use
the current Order/Payment boundary, not assume a separate Finance deployment.

P1: introduced default-off Web `CARE_TICKETS_ENABLED`, shared by customer API and
request/detail/list pages. Default preserves existing support request/detail and
legacy upstream; explicit true selects Care only after deployment/Identity/storage
checks. Care-only list/media are unavailable while off; no fallback after a Care
error or uncertain write, no automatic production mock and no Care CD activation.

P2: aligned native complete request context/socket budgets (125/130s, operation
120s) with Identity's per-complete 150s timeout (bounded configurable 135..155) and
Web's per-complete 180s timeout. Other routes keep their prior limits. Both Ticket
and Return media relays use the corrected budget. Ticket upload jobs retain
session/file_id/original phase keys and successful PUT through errors; explicit
retry completes the same upload. Only matching owned READY/CLEAN media attaches;
unverified entries block submit until verified or explicitly removed. No automatic
retry, new upload on complete retry, browser persistence, live DB or scanner bypass.

This is review remediation, not completion of 058-B2/C or the remaining Return /
refund work. The next business task remains physical-completion + atomic result/
outbox. Rollout/ingress configuration and real browser/storage/scanner acceptance
remain separate gates. See the operations runbook and shared customer contracts.

Verification for this review: full Care PostgreSQL suite/vet/build PASS; Identity
full suite and bootJar PASS (215 tests, zero failures/errors, two expected skips).
Actual loopback proxy requests delayed 11s PASS for both Ticket and Return complete;
native socket test proves complete outlives the ordinary write deadline while
ordinary requests do not. Web full suite PASS (527 tests / 107 files), typecheck,
lint (four existing warnings) and production build PASS. The build reports all
three support pages dynamic, avoiding build-time rollout selection. Four shared
OpenAPI lints PASS with 44 existing warnings. No hosted CI result, real IdP/browser/
object-store/ClamAV-through-all-relays or deployment acceptance is claimed here.

### Remaining task sequence agreed for planning - 2026-12-04

055 is committed as 54536c68 and 056 as 5c37dad0. 057 records the approved workflow;
058-A is the inactive foundation and 058-B1 adds default-off native planning.
Remaining numbers below are planning
allocations, not implemented capabilities or ratified peer contracts. Reassess
the split after each integration checkpoint; do not interpret
this list as authorization to alter another service's existing business policy.

- **056 - Isolated HTTP integration proof of Web -> Identity -> Care examination reads.**
- **057 - Ratify the post-examination goods disposition contract with Inventory.**
- **058-A - Add the inactive Inventory disposal journal foundation.**
- **058-B1 - Add authenticated disposal planning/decision APIs and scoped permissions.**
- **058-B2 - Record physical completion with an atomic retained result/outbox.**
- **058-C - Publish and consume Inventory disposition results with exact scope binding.**
- **059 - Display returned-goods disposition progress in the Care workspace.**
- **060 - Ratify refund ownership and contracts across Care, Order and Payment/Finance.**
- **061 - Implement refund obligations bound to approved decisions and authoritative ceilings.**
- **062 - Publish refund requests through outbox with idempotency and safe recovery.**
- **063 - Consume canonical refund success/failure results from the authoritative owner.**
- **064 - Add reconciliation, controlled retry and pending/failed refund tracking.**
- **065 - Complete staff visibility of refund obligations and canonical results.**
- **066 - Verify receiving -> examination -> disposition -> refund on an isolated stack.**
- **067 - Complete monitoring, alerts and safe event/inbox recovery tooling.**
- **068 - Verify real scanning, private storage and production security prerequisites.**
- **069 - Deploy staging and perform real browser/service end-to-end acceptance.**

057 gates disposition implementation; 060 gates integrated financial work. Care
must never directly restock or treat a local projection as proof of refund
execution. Scanner/storage verification includes actual infrastructure and is not
satisfied by toggling environment variables. No rollout is authorized here.

Additional backlog after the main Return flow: authorized Fulfillment packing-video
access, Ticket reassignment to an employee/queue, Notification email/push, and
Review Phase 2 (verified review, moderation/reply and rating aggregation). Review
Phase 2 remains deferred; it is not a prerequisite for the Return MVP sequence.

### Integration and latest implementation checkpoint

For #117/#177/#190, follow the [Care migration runbook](../../05_deployment/care_service_runbook.md).
Keep Promotion at Order 000014 and Identity V32. Apply Marketing at Order
000015 and Identity V33–V36, then Traceability at Identity V37. Care uses
Order 000016–000018 and Identity V38–V43, including disposal planning.
Earlier checkpoints below retain the version numbers used at the time of testing.
The SQL bodies are unchanged.
User confirmed Care should yield to dev; no live history/DB is modified. Disposable
pre-merge schemas must use fresh matching fixtures. Any persistent pre-merge Care
database requires explicit reviewed history reconciliation, never Flyway repair,
out-of-order, blind DDL replay or manual ledger edits. Order refuses a recorded
version 14 without Promotion's table. Historical SQL comments may reference older
branch allocations; current filenames and this mapping are authoritative.
Post-merge local verification: Identity full suite 206 tests (1 skipped), Web
509 tests/typecheck/lint (4 warnings), four OpenAPI lints (44 warnings), Order
migration/app unit tests and actual PostgreSQL persistence suite pass. No live
database, deployment or feature activation; merge integration commit is separate
from CARE-RETURN-052 feature work.

**CARE-RETURN-057 - Disposal workflow accepted on 2026-12-05; canonical API/event contracts remain to be defined.**
**CARE-RETURN-058-A - Inactive Inventory disposal journal foundation: implemented and verified locally.**
**CARE-RETURN-058-B1 - Native disposal planning/decision APIs and scoped permission catalogue: implemented locally, default-off.**
**CARE-RETURN-058-B2 - Physical-completion command with atomic retained result: implemented locally (Inventory migration 000016), default-off, no delivery yet.**
**CARE-RETURN-058-C - Disposal result delivery (Inventory 000017) and Care projection (Care 000014, native staff read): implemented locally, default-off.**
**Next: CARE-RETURN-059 - Identity relay and Web display of disposition progress.**

User committed 056 as 5c37dad0. The 057 source review found that existing batch QC
release cannot be reused for the separate returned-retail-unit journal. Care's
legacy DISPOSE/RESTOCKABLE labels are not an implemented source contract. Technical
design section 16 now records recommended quarantine/disposal-only MVP boundaries,
proposal versus physical confirmation, candidate cumulative result/revision
semantics, permissions/evidence choices, privacy/idempotency and acceptance tests.
057 itself adds no REST route, event schema/topic, migration, IAM grant or runtime behavior.

The user authorizes additive Inventory implementation and accepts the sequence
warehouse worker proposes -> different manager approves/rejects -> warehouse
records physical completion. Evidence is record/reference, reason, actor,
timestamps and audit, without mandatory attachment. This is disposal handling,
not another creator/approver of the customer's Return. Approval is not completion.

058-A adds migration 000014 (dev maximum checked: 000009; branch previously 000013),
five append-only command/proposal/decision/completion/audit tables and fail-closed
startup verification. Scope, actor separation, request serialization, complete
line sets, remaining received-quantity ceilings, revisions and atomic audit are
enforced. Original proposer records whole-plan completion; reassignment and
partial execution of an approved plan are not implemented. Uncertain execution
requires reconciliation. No original examination, stock or QC rule is modified.
The binary requires the authorized migration job first; retained evidence blocks
rollback. PostgreSQL regression tests cover concurrent proposals, bad scope/actor/
quantity/time, missing audit, immutability, disabled/altered guards, empty-only
rollback and unchanged examination/stock/event state.

058-B must define shared REST/state contracts before adding code, then authenticated
permissions and warehouse checks, canonical command hashes, authorized replay and
safe errors. The journal has no application write port yet; SQL actor fields are
not authentication and unique keys alone do not provide an HTTP replay contract.
058-C must add atomic result/outbox enrollment and gated delivery/Care projection;
proposal revisions (including rejected plans) are not peer-result revisions.
No API/UI, permission grants, result publication or production activation is added
by 058-A. This does not make destruction a new refund prerequisite. Review Phase 2
remains deferred, all runtime flags remain off, and 060 still gates refund work.

Local 058-A verification: full Inventory `go test -count=1 ./...` with disposable
PostgreSQL 16, `go vet ./...` and builds of server/migrate/seed-demo/qc-release PASS.
Existing delivery backfill and canonical rollback fixtures now unwind 000014 before
older migrations; no historical migration SQL is changed. No race-detector,
HTTP-chain, broker transport, physical warehouse or live DB acceptance is claimed
for disposal by this checkpoint.

058-A is committed as cf6bf0bf. 058-B1 adds strict native GET disposal context,
POST proposal and POST independent decision on Inventory's private listener.
Shared stable OpenAPI and admin state matrix define scope, closed 16 KiB JSON,
required original key, expected proposal revision, safe errors and frozen replay.
VIEW accepts GLOBAL or exact WAREHOUSE; PROPOSE/APPROVE require exact WAREHOUSE
write grants, not GLOBAL or role-name bypass. JWT verification is reused; valid
unrelated BRANCH/CHANNEL grants remain valid. Read/replay audit must commit before
disclosure; command/stage/audit remain atomic. Serialized request and actor/key
locks prevent stale decisions and cross-target key reuse. Context returns only
the latest plan, its internal rationale for scoped review, and remaining physical
quantities, without actor/decision-reason/key/hash data. Rationale is never in
command receipts, errors or peer events. Approval never changes stock or financial state.

New Inventory 000015 appends immutable access evidence and extends startup Verify;
000001-000014 SQL is unchanged. Identity V38 adds three catalogue entries only,
no role grants or assignments. Current dev maxima were checked (Inventory 000009,
Identity V32); recheck before future merges. No Identity/Web relay, UI, completion
permission/API, peer result or event delivery is added. No feature is activated.
Original proposer execution/full-plan restriction remains the inactive foundation
policy; native completion must first enroll a canonical private result/outbox in
the same transaction (058-B2), before delivery and Care projection (058-C).
Reviewed assignments plus PermissionSync/session refresh and separate acceptance
are required before enabling native planning. Never insert journal SQL manually
as a workaround for the absent completion workflow.

Local 058-B1 verification: full Inventory PostgreSQL 16 suite, vet and builds of
server/migrate/seed-demo/qc-release PASS; 30 native HTTP observations (RS256 JWT,
actual repository/PG transactions) validate against the shared OpenAPI through
`scripts/test-return-disposal-contract.py`, now wired into Inventory CI. Four
OpenAPI files lint PASS (44 existing warnings; none on the new operations).
Full Identity suite PASS: 213 tests, zero failures/errors, 2 skips, including
the repeatable PostgreSQL V38/no-implicit-grants regression. Local Java tests use
UTC and explicit isolated datasource settings (the host's Asia/Saigon alias is
not accepted by this PostgreSQL image). No production configuration is changed.
No local race-detector, real IdP/session relay, Web/browser, broker, physical
execution or live deployment acceptance is claimed for disposal by this checkpoint.

**CARE-RETURN-056 - Isolated HTTP integration proof of Web -> Identity -> Care examination reads: implemented and verified locally, runtime gates remain off.**

056 adds an explicit opt-in runner `scripts/test-care-examination-http-chain.py`.
It owns a Go fixture with a migrated random Care schema, actual Care router,
application/repository/audit and examination inbox/projection; actual Spring
Identity HTTP/security/session store, DB-backed principal/profile/IAM and relay;
and production Next BFF child processes. Loopback-only fixture controls and test
classes are excluded from application artifacts. The JWT decoder/IdP, Order and
Shipping facts, and source examination event are synthetic: this does not prove
live Keycloak, Inventory publication, Kafka, browser interaction or money movement.

Scenarios cover independent Web/Identity/Care gates, missing/invalid/revoked
session, branch-only JWT scope, removed DB VIEW permission, inactive employee,
query/key/write rejection, missing case, audited null and retained quarantine
result, audit-write failure without stale success, and OIDC cookie forwarding.
No browser bearer/actor/internal/trace/cookie/key crosses into native Care.
Denied calls do not create read audits; successful reads do. The Care fixture
asserts unchanged case and refund-obligation count before clean schema teardown.
No stock service is invoked and no restock/disposition/refund authority is added.

Requires explicitly acknowledged disposable database URLs and JDK21, installed
Gradle/dependency cache, Go, Node and a matching production Next build (built by
default). Fixture credentials remain in environment/private ignored temporary
files; no new production bypass, REST operation, migration or feature activation.
See the runbook for execution and timeout cleanup limitations. The user reports
the preceding PR CI checks are green after a87ea619; that is not hosted proof
for this new opt-in integration runner.

Verification: the opt-in chain passes against disposable PostgreSQL 16 and an
existing matching production Next build, including identity-bff and OIDC cookie
paths. Care full PostgreSQL suite and go vet pass. Identity full suite/bootJar
pass: 211 tests, zero failures/errors, two expected skips (live Keycloak and this
separately executed opt-in chain). Python/Node runner syntax and diff checks pass.
Web regression passes: 518 tests in 105 files; lint has zero errors and four
unchanged warnings. Random chain/Care schemas were verified removed and the
disposable PostgreSQL container stopped. No feature gate, DB history, production
configuration, disposition or financial policy is changed.

**CARE-RETURN-055 - Default-off Web BFF and staff display for the retained examination projection: implemented locally.**

Before 055, fetched origin/dev and merged into the clean feat/care-service branch.
Local and remote dev remain e4cf34d3, already ancestors; merge is already up to
date. User committed 054 as a68bd40e. No migration or DB history change is needed.

055 adds GET `/api/admin/care-returns/cases/{caseID}/examination` and a manual
read-only panel at `/admin/care/returns`. ADMIN_CARE_EXAMINATION_READ_ENABLED=false
is independent of the parent Return gate. Existing identity-bff/OIDC cookies are
reused; current employee identity and RETURN_CASE_VIEW are checked before and
after fetching. Identity/Care remain authoritative for GLOBAL scope and audit.
Closed bounded 128 KiB JSON rejects unknown/private fields, wrong case/line sets,
invalid counts/status/time, duplicate keys and trailing content. No query/body/
idempotency key, spoofed actor, redirect, automatic retry or upstream cookie is
forwarded. Next may normalize a bare empty question mark; no query is forwarded.

The panel displays approved and observed counts, quarantine/pending disposition
and the difference from approval without inventing quantities or financial
authority. Null is not proof that the warehouse has not inspected the goods.
Intact does not mean food-safe, QC released or sellable. Input/employee/permission
changes, hidden/pagehide and unmount invalidate memory-only results and abort
pending reads; late replies cannot repopulate cleared data. Safe errors and a
bounded numeric Retry-After support manual lookup only. No local storage, stock,
disposition, case transition, refund command, migration or permission seed.

Verification: Web 518 tests in 105 files pass, typecheck passes, lint has no
errors and four existing dev warnings; four shared OpenAPI lints pass with
unchanged 44 warnings. Production build passes after installing the existing dev
font dependencies locally (no manifest/lockfile change). No real-browser, live
Identity/Care, warehouse, financial, remote CI
or full Return acceptance is claimed. Keep all gates off. Task 056 should prove
actual HTTP handoffs with isolated fixtures, not claim production acceptance;
stock disposition/refund ownership decisions remain separate and unratified.

**CARE-RETURN-054 - Independently gated Identity employee-session examination relay: implemented locally, default off.**

Before 054, fetched origin/dev and merged it into the clean Care branch. Remote
and local dev still point to e4cf34d3 and are already ancestors; merge reports
already up to date. User committed 053 as 5e402e3e. No merge conflict, migration
renumbering or DB history operation is needed in this slice.

054 adds exact GET `/api/v1/admin/care-returns-api/cases/{caseID}/examination`
behind independent IDENTITY_CARE_STAFF_EXAMINATION_READ_ENABLED=false and existing
Care API/staff Return gates. Existing identity-bff cookie login or employee JWT
is reused; current matching ACTIVE DB EMPLOYEE and RETURN_CASE_VIEW#GLOBAL are
required. Principal identity is rechecked after upstream completion; DB outage
or revocation cannot return previously fetched data. No new permission seed or
login scheme. Reject body/query (including empty query), idempotency header,
write routes and suffixes. Only Bearer/Accept go to Care; no cookies/spoofed actor,
warehouse, retry or trace headers, redirects or automatic retry.

Closed duplicate-free bounded 128 KiB JSON validates projection/scope identifiers,
unique complete approved and observed line sets, UTF-8 field byte limits, int32
counts and approved ceilings, quarantine/pending status and bounded timestamps.
The larger bound accommodates all 50 approved lines plus result counts and escaped
display labels; it is not an unbounded transport. Care remains authoritative for
canonical scope hash, current approval, applied inbox evidence and committed audit.
Null is only no local projection at that read, not absence of Inventory inspection.
Unknown/private fields, redirects, wrong success statuses and invalid payloads
fail with safe 502; safe error codes and bounded numeric Retry-After only. Responses
are no-store; upstream cookies/Location/provider details are never returned.

No Care/Inventory runtime, migration, IAM assignment, Web UI, stock/QC/disposition,
case transition or refund eligibility changes. 055 should add an independently
gated Web read/display with current-employee checks and stale-response invalidation;
actual browser/full Return/provider/production acceptance remains separate.

Verification: complete Identity test suite on disposable PostgreSQL, including
explicit opt-in permission migration tests, and bootJar pass using cached Gradle
9.2/JDK21 offline. Real Spring security/session/relay tests use fixture JWT decoding,
session storage, DB identity and loopback Care; they verify existing cookie login,
GLOBAL VIEW, independent gate, no cookie/key forwarding and inactive principal
denial. Direct HTTP relay regressions cover closed/duplicate/oversized/private
payloads, foreign scope/count bounds, wrong status/redirect, sanitized errors,
numeric Retry-After and post-read revocation/DB outage. Four shared OpenAPI lints
pass with unchanged 44 warnings. No live Keycloak, real browser/full Return,
remote CI, deploy or runtime activation is claimed. Care/Inventory/Web suites
were not rerun because their runtime code is unchanged.

**CARE-RETURN-053 - Audited, scope-bound native staff read of retained examination: implemented locally, default off.**

Before 053, fetched origin/dev and checked local dev: both remain e4cf34d3, already
ancestors of Care HEAD. Merge was already up to date; no extra merge commit,
renumbering or history repair was needed. User committed 052 as 2564e2d3.

053 adds native GET `/api/v1/admin/returns/cases/{caseID}/examination`, separately
default-off CARE_RETURN_EXAMINATION_READ_ENABLED. Verified EMPLOYEE plus existing
RETURN_CASE_VIEW#GLOBAL is required; no new IAM seed or Inventory credential is
needed. Reject query/body/idempotency headers and encoded paths; no-store.
Read locks the current case and exact decision shipment, reconstructs canonical
approval scope, validates retained observation against APPLIED inbox identity/hash,
scope/counts/IDs/time and commits minimal employee access audit before disclosure.
Audit/DB/mismatched evidence fails closed, never empty or stale success. A null
observation is only no locally projected result at this read, not proof of absent
Inventory examination. No private reason, employee identity, event/broker/trace
metadata or financial data is included. Scope/warehouse IDs are binding metadata,
not warehouse write permissions. Only the additive route uses the shared flat
Error envelope before auth/rate limiting; legacy Care endpoints are unchanged.

No migration, Identity/Web relay, case/goods transition, disposition/stock command
or refund eligibility is introduced. Keep both event consumption and read flags
off until reviewed production configuration and full acceptance. Contract/state
matrix and the actual Inventory-event/Care HTTP schema runner are updated; 054
must enforce live employee identity/permission checks and strict minimal output
validation before exposing this projection through an employee session.

Verification: complete Care Linux race suite and vet pass on disposable PostgreSQL
16; final focused auth/rate/disabled-gate/legacy-envelope/config/service race tests
also pass. Actual SQL-backed Inventory event and native HTTP contracts, Care's
decoder, and actual Care empty/observed/503 HTTP response schemas pass the shared
runner. All four OpenAPI files lint with the same 44 warnings. Tests cover audited
reads, retained-evidence mismatch, missing/ineligible cases, no return-case mutation,
no private transport/employee disclosure and audit failure without data fallback.
No live DB, deploy or feature activation; browser/full Return acceptance remains
open. Kafka/provider/Identity/Web opt-in acceptance is not claimed by this slice.

**CARE-RETURN-052 - Care examination inbox, dedupe and scope-bound result projection: implemented locally, default off.**

052 adds Care migration 000012 (no historical SQL changes), durable canonical
inbox, hash-only invalid/collision journal and separate immutable observation.
CARE_RETURN_EXAMINATION_EVENTS_ENABLED=false gates both consumer and projector;
explicit Kafka host:port configuration is required when enabled. Fixed topic/group,
earliest replay for a new group, sequential fetch/store/ack and SKIP LOCKED
projection support at-least-once delivery. Never fetch the next message while
the current DB write or offset acknowledgement is uncertain.

Strict closed CloudEvents validation rejects unknown/private fields, duplicate
JSON keys, invalid identities/counts/trace and wrong partition keys before retaining
content. Event ID/canonical hash dedupe survives replay; changed content is a
retained collision, not an overwrite. Projection locks the case and exact decision's
shipment, binds decision/version/order/line set/scope hash and approved ceilings,
and rejects observations predating the decision. Inventory remains the physical
custody/count authority; Care does not independently verify actual received totals
or turn intact counts into food-safety approval. Broker producer ACL is mandatory.

Observation + system audit + inbox completion commit atomically. Missing local
scope retries with bounded 1/2/4/8/16/32/64-second backoff, maximum 8 persisted
attempts, then retained rejection. Database failure rolls back and keeps the
pending row; it is not converted into invalid business evidence. One observation
per decision/request/receipt/inspection is accepted; conflicting aliases are
retained rejected. No automatic terminal reset, deletion or arbitrary SQL redrive.
No REST/IAM/Web change, case/goods tracking transition, stock write, disposition
execution or refund request is introduced. 053 is observation display only;
disposition/refund owner decisions and production acceptance remain separate.

Local verification: complete Care Linux race suite and vet pass on disposable
PostgreSQL 16 and real Kafka, including replay of pre-existing broker messages,
duplicate publication and the actual inbox/projector. Focused regressions cover
concurrent duplicate ingress/projection, changed event identity content,
scope/quantity/time mismatches, hash-only invalid/key rejection, early shipment
facts, bounded exhaustion, immutable evidence, atomic audit-failure rollback,
disabled guards and populated rollback refusal. Shared contract runner validates
actual Inventory SQL-backed/native HTTP output and passes that event to Care's
decoder. CI now exercises the real Care broker test; no remote CI result is
claimed. Order/Shipping facts in this broker test are synthetic, not a complete
Return E2E. Disposable PostgreSQL fsync was disabled for test speed; these checks
do not establish power-loss durability. No live DB or feature activation.

**CARE-RETURN-051 - Separate delivery worker for retained Inventory return examination events: implemented locally, default off.**

051 adds Inventory migration 000013 and a separate mutable transport ledger keyed
by immutable event ID. Older source events are enrolled as PENDING by migration;
new result/audit/event/delivery enrollment commits atomically. A bounded missing-row
enrollment accommodates older binaries after migration without rewriting source
evidence. Existing SQL 000001-000012/checksums and stock outbox behavior are unchanged.

INVENTORY_RETURN_EVENT_DELIVERY_ENABLED=false independently gates dispatch.
Explicit valid Kafka brokers required; fixed dedicated topic
`inventory.return-examinations.v1`, partition key canonical `case_id`, provisioned
externally with reviewed ACL/durability. No auto topic creation, log-only success
or stock-topic fallback. Dedicated synchronous RequireAll producer, bounded send,
transport-row FOR UPDATE SKIP LOCKED and graceful cancel/wait protect concurrency.
Worker validates retained registration/custody/result/event evidence before send;
private/altered evidence is retained FAILED without publishing. Safe fixed failure
codes only, never payload/private reason/broker credentials in errors/logs.

Failed attempts back off 1/2/4/8/16/32/64 seconds, at most 8 persisted attempts;
terminal failure stays retained, not dropped or automatically reset. Broker ack
followed by DB failure/crash can redeliver the same event ID/content: at-least-once,
not exactly-once. Care must atomically dedupe its inbox before projection (052).
Case partitioning does not promise source commit order across retries; 052 must
bind exact decision/version/custody/scope and handle stale/conflicting evidence.
PUBLISHED means broker acknowledgement only, never Care application, stock/QC
release, disposition execution or refund eligibility. No audited terminal redrive
tool is provided yet; operator reconciliation/redrive remains a release follow-up,
not permission for ad-hoc SQL reset or rewriting event identity. Source/transport
retention policy remains explicit future work; populated down migration refuses.

Verification: full Inventory Linux race suite, vet and four binary builds pass
on disposable PostgreSQL + real Kafka, including the explicit two-module Care/
Inventory registration/custody contract. Focused PostgreSQL regressions cover
concurrent dispatch, original identity after lost DB acknowledgement, bounded
retry/backoff/panic/terminal retention, poison evidence, upgrade backfill, legacy
enrollment, atomic enrollment failure rollback, missing schema, populated down
refusal and unchanged stock/stock-outbox/source evidence. Actual acknowledged
broker event matches retained SQL payload and canonical JSON Schema; native HTTP/
event contract validator also passes. CI adds broker-output schema verification;
this is local evidence, not a claimed remote CI result. No REST/IAM/Web runtime
changes or live DB/deploy/feature activation; full Care/Identity/Web suites were
not rerun (actual Care peer contract was exercised).

### Warehouse return examination Web workbench - CARE-RETURN-050

**Implemented locally; independently default off.**

050 extends `/admin/work/warehouse/returns#examination` and adds Web GET/POST
`/api/admin/return-goods/requests/{requestID}/examination` through the existing
Identity relay. Independent ADMIN_RETURN_EXAMINATIONS_ENABLED=false; receiving
may remain disabled. The page is not-found if both capabilities are disabled;
each panel/link requires its own explicit permission projection. Existing
employee login, native signed warehouse scopes and active principal checks apply.
No implicit receiving/reviewer/ADMIN authority or new assignment is introduced.

The inspector reads retained custody, enters every line's intact/damaged/unknown
counts explicitly (including zeros), supplies a private reason and manually
confirms a fresh context. Counts exactly partition actual received, not approved
quantity; no custody/error/404 cannot enable writes. Observation remains immutable
RECORDED_PENDING_DISPOSITION / QUARANTINE, not food-safety pass, sellable stock,
disposition execution or refund permission. Old receiving evidence is unchanged.

Strict bounded closed UTF-8 input/output and exact original bytes/key are relayed;
no arbitrary actor/cookie/trace headers, redirects or automatic retry. Independent
random cross-tab guard/Web Lock, memory-only original actor/key/body, employee
rechecks, epoch/abort protections and fresh manual confirmation protect submission.
Hide/pagehide/employee/guard change clears disclosure and drafts. Late committed
acknowledgements cannot disclose or release uncertainty. Read recovery verifies
scope/custody/partition but cannot prove private reason/key; exact original POST
acknowledgement alone releases the matching guard. Lost original stays read-only
for operator reconciliation, even if the random guard is later removed. No reset
or replacement-key UI. Numeric Retry-After is respected; no polling.

051 should publish only the existing versioned examination evidence using its own
durable delivery ledger/worker, retries/recovery and default-off activation, never
mutating the immutable journal or repurposing the stock outbox. Care inbox/dedupe/
projection follows separately. Disposition policy, retail-to-material mapping,
corrections, stock execution and financial authority still require explicit owner
review; event delivery does not implicitly ratify these changes. Review Phase 2
remains deferred. Real browser/IdP/native Inventory/full Return release acceptance
and deployment are still pending; no live flag was enabled.

Verification: full Web suite passes (454 tests across 96 files), typecheck,
lint and production build pass (one existing payment navigation lint warning).
Model/state/SSR/actual BFF route regressions cover exact partition/zero shortages,
dedicated gates/grants, immutable scope/custody/actor binding, original replay,
lost acknowledgement, late response after conceal, employee/cross-tab/reload
changes, stale context, cooldown, closed UTF-8 JSON, safe errors and trusted
identity-bff/OIDC credentials. Actual BFF pre/post context, original command,
result and shared Error pass OpenAPI validation via
`python scripts/test-return-examination-web-contract.py`. Four shared OpenAPI
lints pass (40 existing warnings). Providers and employee claims in these tests
are fixtures, not real browser/native Inventory/IdP acceptance. No backend runtime
or SQL changed; Identity/Inventory/Care full suites were not rerun. No remote CI,
live DB, deployment, feature activation or commit was performed by this task.

### Employee-session examination relay - CARE-RETURN-049

**Implemented locally; independently default off.**

049 adds GET/POST `/api/v1/admin/return-goods-api/requests/{requestID}/examination`
through the existing Identity employee cookie session/refresh or verified bearer.
Independent IDENTITY_RETURN_GOODS_EXAMINATIONS_ENABLED=false uses the same private
Inventory origin and pinned warehouse; receiving gate is not required. Active DB
EMPLOYEE/user_id binding plus signed RETURN_GOODS_INSPECTION_VIEW and POST
RETURN_GOODS_INSPECT, each GLOBAL or matching WAREHOUSE, are mandatory. No new
login, receiving/reviewer/QC/flat/ADMIN bypass or implicit IAM assignment.

Strict closed 16 KiB UTF-8 command, original bytes/key, optional validated nonzero
version-00 traceparent; no query, GET body, caller actor, cookies upstream, redirects
or automatic retries. Closed 32 KiB context/result binds scope/request/warehouse,
custody IDs, line partitions and POST actor/counts. Inventory remains the immutable
transaction/audit authority. Null result is not proof of no prior commitment;
lost acknowledgement requires retained read and exact original actor/key/body,
never replacement keys or a GET-based assertion of private reason/key equality.
Safe redacted Error, no-store and numeric Retry-After apply.

Result remains RECORDED_PENDING_DISPOSITION / QUARANTINE, not food safety,
sellable stock or refund permission. No Web examination UI, public Kong route,
Kafka publisher, Care result projection, stock/disposition/refund execution or
live activation. 050 should extend the isolated warehouse returns workbench with
the same original-command/employee-change/cross-tab/uncertain-outcome protections
as receiving, not change the main warehouse workbench or existing receiving policy.

Verification: full Identity suite with disposable PostgreSQL passes (190 tests,
1 skipped, zero failures/errors), including real Spring security/BFF session
refresh/revocation/Origin and exact route selection with local JWT/DB/HTTP provider
fixtures. Dedicated-grant/active-principal/warehouse denials, unchanged receiving
routes, strict UTF-8/closed counts/overflow/duplicate fields/key/trace/query/body,
original bytes/replay, context bindings, partition mismatch, oversized/redirected
responses and error redaction regressions pass. Actual relay pre/post context,
command/result and shared Error validate against shared OpenAPI using
`python scripts/test-return-examination-relay-contract.py` after Identity tests.
Four OpenAPI lints pass (40 existing warnings). Inventory/Care/Web runtime code
and SQL are unchanged; their full suites were not rerun. Real IdP/browser/native
Inventory end-to-end and deployed acceptance remain unverified. No remote CI,
live DB, deploy, feature activation or commit was performed by this task.

### Native warehouse examination API - CARE-RETURN-048

**Implemented locally; independently default off.**

048 adds native private GET/POST
`/api/v1/admin/inventory/return-inspections/{requestID}/examination`, independently
gated by INVENTORY_RETURN_EXAMINATIONS_ENABLED=false. Reuse pinned receiving
warehouse and existing private admin listener/RSA issuer/audience/key, not Care
peer credential. Receiving gate can remain off. Dedicated
RETURN_GOODS_INSPECTION_VIEW and RETURN_GOODS_INSPECT require GLOBAL or matching
WAREHOUSE; receiving, Care review, legacy QC, flat permissions/role names do not
authorize. Identity V37 seeds catalogue only; no assignment/role/implicit ADMIN
grant or Keycloak runtime change. Recheck migration numbering before integration.

GET commits metadata audit with a repeatable-read registration/approved-retail/
custody/result snapshot. No custody 409, unknown registration 404, other warehouse
403; null examination is not proof no prior command committed. Authorized staff
UUIDs are visible, private reasons/keys/command hashes/financial facts are not.
POST accepts only the immutable 047 scope/receipt/count/reason command with
bounded closed UTF-8 JSON, original key and optional valid traceparent. Actor,
warehouse/time/correlation are server-derived. Exact replay 200/new 201; changed
commands/actor/key conflicts. No queries/GET body/path-clean redirect/automatic
retry or fabricated employee identity. Shared safe errors and no-store apply.

Result remains RECORDED_PENDING_DISPOSITION / QUARANTINE; prior custody is never
rewritten. Transactional result/audit/event evidence is preserved; no event
publisher, Care projection, stock/disposition executor or financial effect. Native
JWT validates signed employee claims; 049 adds active DB session recheck at
Identity. No Web examination workbench/Gateway exposure or live flag enabled.

Verification: full Inventory Linux race suite, vet/build, final native-boundary
race regressions and actual two-module Care/Inventory registration/custody contract
pass on disposable PostgreSQL. Signed JWT tests cover audience arrays, unrelated
scopes, invalid/missing/expired/duplicate claims, flat/role/receiving/reviewer grants,
wrong warehouse, weak config, strict ingress, UTF-8/duplicate fields/trace/key and
unchanged legacy/custody routing. Real HTTP/SQL tests cover pre/post context,
committed-but-lost acknowledgement, original replay, changed command/actor/key,
missing custody/foreign warehouse and safe dependency failure with no stock writes.
Actual event/native HTTP pre/post context/replay/shared Error validate against
canonical JSON Schema/OpenAPI; Inventory CI validator includes both. Identity full
suite passes (185 tests, 1 skipped), including repeatable PostgreSQL V37 seed and
no-implicit-grant checks. Four OpenAPI lints pass (40 existing warnings).
No Inventory SQL migration changed; Web/full Care tests were not rerun, but the
actual Care consumer contract was exercised. No remote CI/deploy/live acceptance.

### Inventory examination foundation - CARE-RETURN-047

**Repository/event foundation implemented; native exposure is gated separately in 048.**

047 adds Inventory migration 000012, immutable factual examination/access journals
and a separate transactional return-event outbox. Every approved case line is
bound to the retained custody receipt and warehouse. Intact/damaged/undetermined
counts must exactly partition actual received counts, including explicit zero
shortages. At least one actual unit is required. One observation per receipt,
canonical scope and original actor/key/body protect replay/concurrency; changed
scope/count/reason/key/actor conflicts. Retained reads validate result/event evidence.

Result stays RECORDED_PENDING_DISPOSITION / QUARANTINE. Intact does not establish
food safety, sellable stock or refund eligibility. Existing custody evidence is
not rewritten; stock/batches/reservations, existing stock outbox, Care states and
financial flows are unchanged. There is no API/gRPC route, runtime caller, CLI,
new grant, UI or publisher wired to these repository methods. 048 must establish
dedicated scoped inspection authority before exposing them; receiving/reviewer
grants are not implicit inspection authorization. Disposition execution and goods
corrections still need explicit policy/mapping review, not silent stock-flow reuse.

One closed versioned CloudEvent is retained atomically with examination and audit;
original replay cannot append another event. No private reason, staff identity,
raw key or amounts reach peers. Valid nonzero W3C parent is propagated or a new
root is generated, independently of correlation ID. JSON Schema and actual SQL
producer validator are added to Inventory CI. Publication/topic routing, separate
delivery ledger, Care inbox/dedupe/DLQ/projection and financial authority remain
pending, not implied by an outbox row. Prior migration SQL/checksums stay unchanged;
Verify checks new tables/guards/function, down refuses any retained evidence.

Verification: full Inventory Linux Go race suite on disposable PostgreSQL,
vet/build and the explicit two-module Care/Inventory registration/custody contract
pass. New regressions cover exact count partition/overflow/zero shortages,
original-key concurrent replay, foreign scope/warehouse/key/actor, immutable guards,
populated rollback refusal, transactional event/audit failure rollback, corrupted
event denial, trace propagation and unchanged physical/reserved stock plus stock
outbox baselines. Actual SQL outbox payload and negative privacy/status/count/trace
cases pass canonical Draft-07 validation. Four shared OpenAPI lints pass (40 existing
warnings); no REST operations changed. Identity/Web and the full Care suite were
not rerun for this Inventory-only runtime addition; the actual Care consumer
contract was exercised. CI wiring is local, not a claimed remote check result.
No live DB, deployment, feature activation or real warehouse/financial acceptance.

### Warehouse return-case receiving workbench - CARE-RETURN-046

**Implemented locally; release/browser acceptance remains pending.**

046 adds an isolated `/admin/work/warehouse/returns` module, reachable by an optional
permission-filtered link from the existing warehouse page. Normal receipts/issues/
damage/loss/count operations are unchanged; their legacy Inventory facade is not
proof of live native integration. Receiving uses Inventory 043's existing native
GET/POST via dedicated Identity `/api/v1/admin/return-goods-api/requests/{requestID}/goods-receipt`
and Web `/api/admin/return-goods/requests/{requestID}/goods-receipt` relays.

Active DB employee/user_id binding and signed RETURN_GOODS_VIEW/RETURN_GOODS_RECEIVE
GLOBAL or matching WAREHOUSE grants are mandatory. Care grants/role names do not
authorize custody; V36 remains catalogue-only with no assignment changes. The
Identity receiving warehouse UUID must match Inventory's pinned UUID. Web's flat
permission projection only controls navigation, never authoritative warehouse scope.

Closed bounded UTF-8 payloads, original POST bytes/key, no queries/GET bodies,
no redirects, trusted credential-only forwarding, same-Origin mutation protection,
no-store and safe errors protect both relays. Context/receipt validation binds
request, warehouse, approved scope and quantities; native Inventory remains the
canonical command/transaction/audit authority. Actual counts must be explicit for
all lines, 0..approved with at least one positive, plus a private reason and fresh
manual confirmation. One immutable receipt, never cumulative receiving/correction.

The browser retains original actor/key/body only in memory; a random cross-tab
storage guard and Web Lock prevent replacement commands. Hide/pagehide/unmount,
employee/guard change invalidate stale disclosure; lost original stays read-only
for reconciliation. Read recovery verifies scope/actor/counts but cannot prove a
private reason/key, so the original remains until exact POST acknowledgement or
manual reconciliation. No polling or automatic retry; numeric Retry-After applies.

All gates remain default off: ADMIN_RETURN_GOODS_ENABLED,
IDENTITY_RETURN_GOODS_API_ENABLED and INVENTORY_RETURN_GOODS_ENABLED. Identity's
origin-only URL targets Inventory's private admin listener, HTTPS preferred;
private HTTP requires explicit opt-in. Staff JWT issuer/audience/key must match,
with IAM assignment/PermissionSync/session refresh performed only at activation.
No Care/Inventory runtime, migration, stock, event or financial behavior changed.
Status stays RECEIVED_PENDING_INSPECTION, never QC pass, sellable stock or refund.

Verification: full Identity suite on disposable PostgreSQL passes (183 tests,
1 skipped); real Spring security/session/relay tests cover refresh/revoked session,
Origin and warehouse permissions with fixture JWT/DB principal/Inventory HTTP.
Full Web suite passes (438 tests across 92 files), typecheck/lint/build pass;
one existing payment navigation warning remains. Four shared OpenAPI files lint
successfully with 40 existing warnings. Model/state/SSR/BFF tests cover actual
counts, explicit zero shortages, lost acknowledgement/original replay, read
recovery, conflict/reload/cross-tab guards, employee changes, late responses and
cooldowns. These are not browser/real IdP/native Inventory/full Return acceptance.
No remote CI, live DB change, deployment or feature activation is claimed.

Current remaining delivery groups (supersede stale historical “next” notes below):

1. Warehouse return receiving relay/workbench is implemented in 046; native custody
   and Care read projection/session display are implemented in 043-045. Real browser
   and deployed native Inventory acceptance remain release gates, not new UI work.
2. Inventory examination repository/event foundation and native scoped inspection
   API, employee-session relay and workbench are implemented in 047-050. Disposition policy/
   execution, idempotent result/event consumption in Care and separate goods state
   remain. Commands/results must preserve explicit custody/scope binding.
   Existing stock receipt/QC flows must not be repurposed without owner review.
   Retained shortage/excess/unknown-goods/correction policy needs reconciliation.
3. Ratify versioned return-decision/inspection/disposition event contracts and
   publish/consume with transactional outbox/inbox, dedupe, retries/DLQ and replay.
   051 adds the separate default-off delivery worker for retained examination
   events; next 052 adds Care result inbox/dedupe/projection, without stock/refund
   authority. Terminal transport redrive and production retention remain release work.
   Shipping reverse reference/status reads and pickup recovery exist; full provider
   lifecycle and goods/inspection synchronization still require acceptance.
4. Refund integration after CARE-RETURN-012/013 agreement with Order/Payment/Finance:
   one obligation per approved decision scope, authoritative ceiling/reservation,
   canonical outcome projection, controlled retry, reconciliation and metrics.
   Care still does not execute or confirm refunds; schema presence is not delivery.
5. Fulfillment packing-video evidence access/audit; Ticket assignment/reassignment
   to another staff member/queue with target authorization and mutation audit;
   Notification email/push delivery for replies and SLA alerts. Return appeal policy
   is documented but not implemented by the terminal rejected-case closure.
6. Phase 2 product reviews: verified eligibility, create/edit/media, moderation,
   official reply, published-only rating aggregates/rebuild and integration events.
   Guest/AI support and exchange/resend remain explicitly outside current MVP.
7. Release/operations acceptance: actual scanner/private storage (ClamAV adapter
   already exists), IAM policy/sync/session refresh, Gateway/distributed limits,
   deployment/network configuration, backup/restore, runbooks/retention and
   browser plus real-service Order/Shipping/Inventory/refund E2E. No flags enabled.

Safe additive follow-up remains encouraged. Changes to another service's existing
business semantics/ownership/contracts require explicit review, not silent reuse.

### Session-backed Care custody display - 2026-12-04

CARE-RETURN-045 adds read-only Identity/Web relays and a manual lookup panel at
`/admin/care/returns`. Existing identity-bff login, active employee and scoped
RETURN_CASE_VIEW#GLOBAL are reused, no IAM seed/role policy change. Independently
default-off read gates do not enable registration, receiving or financial writes.
Closed bounded payloads, case binding, safe errors, no redirects/arbitrary headers
and no-store protect both relays. Care remains canonical scope/audit authority.

UI validates persisted decision/version/order/shipment and approved line bounds,
rechecks the employee before and after disclosure, removes prior data on lookup
or input change, cancels/invalidates late requests on hide/unmount and keys state
by current employee. No storage/polling/automatic retry. Numeric Retry-After blocks
manual reload until due. Receipt null/404 are not physical absence proof; pending
inspection is not QC pass, stock release or refund approval. Shortages shown for
reconciliation do not automatically reject refunds.

Verification: Identity full suite 176 tests with 1 skipped (no failures), including
real Spring security/session relay and bounded HTTP provider fixtures. Web 427
tests across 91 files, typecheck/lint/build and four shared OpenAPI lints pass;
one existing payment navigation lint warning and 40 contract warnings remain.
The first full Web run hit an existing cart DELETE 403 regression test; it passed
standalone and on two full reruns without cart/runtime changes. Cause is not
confirmed; investigate test isolation if it recurs, not claim that it was fixed.
SSR/state-machine tests cover disclosure, scope/count mismatches, session switch,
late-response invalidation, throttling and fixed errors; these are not browser
or live IdP/whole Return acceptance. Care/Inventory runtime was unchanged here.

Remaining: warehouse command relay/workbench with dedicated warehouse VIEW/RECEIVE
scope and original-command recovery; later inspection/disposition results/events.
Do not repurpose existing stock/refund contracts. Browser and full real-service
acceptance remain pending; no live gates, databases or deployments are changed.

### Care-facing custody read projection - 2026-12-04

CARE-RETURN-044 adds a separate minimal Inventory service projection plus native
Care employee read, each independently default-off. Care binds the closed provider
response to persisted approved decision/version, order, reverse shipment and
canonical scope hash, and validates every received case-line count. Registration
is unchanged; nullable custody means no retained observation at that snapshot,
not physical absence proof. Received means RECEIVED_PENDING_INSPECTION, never QC
pass, disposition, stock release or refund eligibility.

Care commits employee metadata access audit before provider disclosure. Inventory
reads a repeatable-read, read-only transaction and does not fabricate an employee
audit entry for a service principal. Only minimal receipt/location/count/time is
returned; receiving employee, private reason and command/key evidence stay private.
No migrations, Identity grants, existing workflow ownership or state changes.

Verification: full Care and Inventory Linux Go race suites on disposable
PostgreSQL, vet/build and four shared OpenAPI lints pass (40 existing warnings).
The actual two-module SQL/HTTP consumer test observes registration-only, then
warehouse custody, with two committed Care audits and unchanged case/decision/
refund/stock/outbox baselines. Warehouse receiving and employee auth in this
contract are synthetic fixtures, not a real IdP/warehouse acceptance. Negative
adapter/ingress tests reject foreign scope, excess/negative/duplicate quantities,
private fields, null/duplicate/case-aliased JSON, oversized/non-JSON responses and
redirects; explicit zero shortages with other positive counts remain readable.

Next: Identity/Web read relay and Care display, warehouse workbench relay/UI,
then separately scoped inspection/disposition results/events. Existing inspection
result/stock/refund contracts are not repurposed. All feature flags remain off.

### Native warehouse custody receipt - 2026-12-04

CARE-RETURN-043 adds Inventory's separate immutable physical receiving observation
and metadata access audit (000011), plus default-off private employee GET/POST
`/api/v1/admin/inventory/return-inspections/{requestID}/goods-receipt`. A receiving
warehouse UUID is explicitly pinned by deployment, not inferred from retail SKU
or selected by the command. Existing Inventory staff RSA issuer/audience/key are
reused, but new scoped RETURN_GOODS_VIEW/RETURN_GOODS_RECEIVE grants are mandatory.
Identity V36 adds catalogue entries only: no role/assignment or existing grant
changes, including ADMIN. Runtime does not inspect role names or flat permissions.

All approved lines must report actual retail counts explicitly, including zero
shortages; each count is bounded by the retained approval and at least one is
positive. One final immutable observation per request, original actor/key/body
replay, canonical scope binding and atomic metadata audit protect the command.
No cumulative receiving, silent correction, sellable/physical stock update, batch
mapping, Shipping delivery assertion, refund/Order/Care state or outbox event.
Shortages/excess/unknown goods and corrections need separate reconciliation.

Next at that slice: add a narrowly scoped Care-facing custody projection and warehouse workbench
relay/UI, then inspection/disposition commands/results/events. Registration 040
and its UI still mean REQUESTED, not received goods. Existing inspection result,
stock and payment flows must not be repurposed without separate consideration.
All feature flags remain off; no deployment/live data or credential changes.

Verification: full Inventory Go race suite, vet/build, fresh-schema migration
regressions, signed staff HTTP lost-ack/read/original-replay test and existing real
Care/Inventory registration contract pass on disposable PostgreSQL. Tests cover
scope/quantity/warehouse/key/actor conflicts, unrelated valid scoped grants,
duplicate JWT/JSON denial, weak keys, immutable guards, populated rollback refusal,
atomic audit rollback and unchanged stock/outbox baselines. A shared-slice race
found in the new canonical decode was fixed with an independently allocated copy;
parallel schema fixtures now use the existing pgcrypto bootstrap lock protocol.
Legacy routing comparison uses an unwrapped control rather than hardcoding a Go
version's redirect status. Existing runtime receipt/routing behavior is preserved.

Full Identity suite passes: 173 tests, 1 skipped, including PostgreSQL repeatability
and no-implicit-grant checks for V36. Care CI wiring unit test passes; four OpenAPI
files lint successfully with 40 existing warnings and git diff --check passes.
No live IdP/browser/physical warehouse, scanner, broker or financial acceptance is
claimed. Web and the full Care suite were not rerun; the actual registration
consumer contract was exercised. No remote CI/deploy/activation was performed.

### Staff inspection registration workbench - 2026-12-04

CARE-RETURN-042 adds independently default-off Web BFF GET/POST and a persistent
sibling panel at /admin/care/returns. It derives scope/decision from a read-only
approved-case lookup, checks existing registration, then requires explicit fresh
confirmation; 404 alone never proves absence. VIEW/REVIEW and the existing session
flow are reused. The BFF strictly bounds command/receipt and strips untrusted
headers; the browser verifies frozen decision/version/order/shipment as well.

Original commands/keys stay in memory; a dedicated cross-tab lock and non-sensitive
nonce protect lost-original/reload/competing-tab cases without persisting business
data. Uncertain sends keep original replay and matching read recovery; no polling,
automatic retry, replacement key or marker-reset UI. Hide/unload/BFCache invalidate
stale requests; current employee is checked around reads and before/after writes.
REQUESTED is registration only, not warehouse receipt/inspection/stock/refund.

Next: real browser acceptance with employee session and all service gates; reviewed
warehouse routing/custody/execution authorization, receive/inspect/result handling
remain independent implementation work. No backend, migration, stock, Order,
Payment, event behavior or live flag was changed by this slice.

Verification: all 420 Web tests across 90 files pass, including 18 new inspection
model/session/render/BFF regressions. Typecheck, production build and lint pass
(one existing payment navigation warning). All four shared OpenAPI files lint
successfully with 40 existing warnings; git diff --check passes. The suite's shared
module cache required co-locating new BFF cases with the existing relay mock; no
runtime auth policy was weakened to resolve test interference. Next normalizes
a bare empty query; the Web contract documents this and forwards no query.
Tests use injected session/network/storage/lock fixtures and static rendering,
not real DOM interaction, browser cookie acceptance or live Care/Inventory/IdP.
Backend suites were not rerun for this Web-only runtime addition. No remote CI,
deploy, live write or activation is claimed; no owned server/container remains.

### Employee session inspection registration relay - 2026-12-04

CARE-RETURN-041 adds the independently gated Identity GET/POST relay for the
existing Care inspection request API. Existing employee BFF login, session refresh,
Origin protection and permission bundles are reused; no IAM seed or grant changes.
Strict ingress, trusted-token-only forwarding, bounded closed receipts, case/POST
decision binding and safe errors protect the boundary. Only registration is
exposed; warehouse custody/receipt/inspection and stock/financial effects are not.

The separately gated Web route/workbench is implemented in 042; browser acceptance
remains pending. Warehouse routing and custody authorization still need a
reviewed boundary before physical receipt commands; REVIEW is not repurposed into
warehouse execution authority. No existing stock, Order, Payment or event behavior
was changed. No flag was enabled and no deployment/live write was performed.

Verification: full Identity suite passes with disposable PostgreSQL (171 tests,
4 skipped). New HTTP relay and real Spring security/session filter tests cover
gates, active employee/scope denial, same-Origin session mutation, refresh/revoked
session, canonical command/original replay, closed case/decision-bound receipts,
oversize/duplicate/private/redirect rejection, uncertain errors and no automatic
retry. New endpoint security-filter 401/403 responses also use the shared Error
envelope; legacy routes are unchanged. All four OpenAPI files lint successfully
with 40 existing warnings; git diff --check passes. Tests use fixture session/DB
principal/JWT decoding and Care upstream, not a real IdP/browser or live provider.
Initial full-suite failure was missing local PostgreSQL; the isolated rerun passed.
Local verification uses cached Gradle 9.2.0/JDK 21 because the repository wrapper
JAR is absent; no build/dependency version was changed. Care/Inventory suites were
not rerun for this Identity-only runtime addition; no remote CI result is claimed.

### Additive Care -> Inventory inspection registration - 2026-12-04

CARE-RETURN-040 adds Inventory's separate immutable journal (migration 000010),
private authenticated POST/read API and opt-in listener, plus Care's audited native
employee request/read API and scope-bound HTTP adapter. Care derives all line and
shipment data from its persisted approved physical-return decision. Existing
VIEW/REVIEW#GLOBAL grants suffice; no Identity/Keycloak migration or public route.

Scope hashing, original-key retention, case/decision uniqueness, transaction locks
and immutable guards protect retries and concurrent registration. A successful
REQUESTED receipt is not receipt of goods, inspection, sellable stock or financial
eligibility. Care's case/goods/refund state and Inventory stock/outbox tables are
not changed by registration. No automatic retry/backfill or live activation.

This is the first vertical inspection slice, not completion of returned-goods
handling. Warehouse routing/custody, authenticated receive/inspect commands,
inspection/disposition results/events still need implementation. Registration
relay/UI were added in 041/042, without claiming warehouse execution.
Those additions must not repurpose existing stock reversal or payment flows.
CI now watches Inventory changes and invokes the actual two-process HTTP/SQL
consumer contract in addition to journal/migration checks. Current local tests use
real Care/Inventory handlers/repositories, synthetic staff/Order/Shipping facts,
and separate disposable PostgreSQL schemas; not browser/full-system acceptance.

Local verification: full Care and Inventory Go suites with race detector and
disposable PostgreSQL, both services' vet/build, migration/immutable-journal
regressions and the explicit two-process Care/Inventory consumer contract passed.
The contract covers lost acknowledgement after commit, original-key replay,
read recovery, changed-key/scope conflicts and absence of stock/refund effects.
All four shared OpenAPI files lint successfully (40 existing warnings).
Inventory's full regression used cached module archives after the offline Linux
cache missed dependencies; no dependency versions were changed. Optional external
provider/broker/container-image/browser checks were not enabled by these runs.
CI wiring is covered locally; no remote CI or deployment result is claimed.

### Customer create browser-fixture preparation - 2026-12-04

CARE-RETURN-039 adds an opt-in loopback-only manual fixture/runner for the existing
customer create form. It starts an owned production Next process with synthetic
Identity/profile/Return upstreams and a short-lived API-path test cookie. Named
success, lost-ack, uncertain and retained-history scenarios never use a real
account, database, shipment or financial provider. Uploads are deliberately not
simulated as verified; private storage/scanner acceptance remains separate.

Safe diagnostics expose only scenario/counters/replay equality/header isolation
and local state, not raw command, key, principal or Order identifiers. No fixture
is imported by application routes. Startup requires CARE_BROWSER_FIXTURE=true;
numeric loopback and explicit scenario validation reject public origins. Random
ports, a fifteen-minute expiry and exact owned process-tree cleanup limit the
fixture lifecycle. It does not clear browser guards or reset retained commands.

Seven fixture/actual-production-Next HTTP tests pass, covering customer session
mapping, readonly preparation, gate-independent synthetic faults, same-original
replay/effect dedupe, expiry, local cancellation and pinned-Origin rejection.
The Web Identity CI regression step now runs these after production build.

Manual browser interaction is NOT verified: the browser access host was
unavailable and the native fallback repeatedly detected user input in the shared
window, so automation was stopped without interacting with the form. No UI,
multi-tab, navigation/BFCache, file upload or real-session acceptance is claimed.
Continue from the runbook checklist when an idle browser is available. No runtime
REST shape, permission, business state, migration, live flag or deployment changed.

Verification: all seven new fixture/actual Next HTTP checks and all 402 Web tests
across 89 files passed. Typecheck/lint passed with one existing payment navigation
warning. Tests used the existing production build; no backend suites or real
providers were invoked. All owned fixture/Next processes were stopped. The CI
command is wired but no remote CI run is claimed from local results.

### Native customer intake against actual Order - 2026-12-04

CARE-RETURN-038 extends the existing opt-in two-process Order consumer contract
to exercise the CARE-RETURN-035 native customer HTTP write, not legacy Create.
Order context/admission handlers and both PostgreSQL repositories are real;
an ephemeral trusted gateway identity and controlled acknowledgement/repository
faults are synthetic. Existing CI invokes this through the same parent test.

Coverage: disabled route/untrusted token/foreign owner with no intake side effect;
lost acknowledgement after Order admission; interruption before Care commit;
failure to load a receipt after a successful Care commit; local pending/committed
history without claiming remote state; original-key restart and parallel replay;
changed-command/new-key rejection; ordinary idempotency pruning with retained
intent recovery; one case/creation audit/hold revision/outbox row. The existing
proof handshake confirms the admission and closes a reviewed rejection, then
terminal replay must not reopen the case or reacquire an Order barrier.

No REST shape, runtime implementation, migration, permission, event schema,
feature flag default or deployment change. This is native HTTP/database contract
evidence, not browser/Identity/media/scanner/broker or full-service acceptance.
Remaining work includes those acceptance gates and ratified Inventory inspection,
refund ownership and financial event contracts; all rollout flags remain off.

Verification: complete Care `go test -count=1 -timeout=240s ./...`, `go vet ./...`
and `go build -buildvcs=false ./...` passed on Linux Go 1.27.3 with inherited
`GOFLAGS=-race -p=2` and disposable PostgreSQL 16. The actual Order-launched
consumer/proof/cancellation contract also passed on the final test code, including
native HTTP terminal replay after reviewed closure. The initial fixture used a
nil evidence slice for a later direct-service replay; it now retains the explicit
empty array required by the closed native JSON command. No runtime change was
needed. Optional external scanner/storage/image fixtures were not enabled in this
run; no Web or Identity suite was rerun for this test-only slice. Test-owned
containers are removed after verification; live data/configuration is untouched.

### First-intake customer create form - 2026-12-04

CARE-RETURN-037 adds independently default-off `/care/returns/create` and discovery
link behind `CARE_RETURN_CREATE_FORM_ENABLED` plus existing Return preparation,
history and admitted write flags. Manual owner-session/history/Order preparation
and explicit fresh-request acknowledgement precede creation. This UI blocks any
retained intake for the Order, including locally cancelled records; empty history
is only an observation, never permission to replace an unknown admission.

The first write freezes one bounded command/key in RAM and reserves an opaque
non-business nonce under an exclusive browser Web Lock. Local storage contains
only that nonce, no customer/order IDs, notes, image/file references or credentials.
Missing safe locks/storage is closed. Manual retries use the same body/key even
after advisory options expire; no new key, automatic POST, original import/export
or reset-in-place is offered. Only a same-customer, same-Order committed receipt
can conditionally remove the matching marker. Lost response, timeout, changed
account, missing memory after reload/navigation and stale/foreign markers cannot
turn into another create. Private views are concealed on hiding/session failure;
orphaned marker state is recovery-only, not automatic business cancellation.

Optional photos use existing RETURN_EVIDENCE session -> credential-free PUT ->
complete, preserving phase keys on retry. Only READY/CLEAN IDs enter the request;
unattached files retain existing orphan cleanup. Select known Order lines within
advisory/int32 bounds and native UTF-8 text/count limits. Receipt copy explicitly
does not confirm refund, pickup, release or sellable stock. Backend remains the
authority for auth, eligibility, amounts and admission concurrency.

No native Care/Order/Identity business change, REST endpoint, migration, grant,
financial event, stock mutation or deployment. Remaining acceptance: actual
browser interaction, media/scanner/CORS/private storage, session expiry/rotation,
multiple tabs, interruption/lost-original operator reconciliation and complete
Order/Care/Shipping/Inventory/financial workflows. Cross-device or cleared-browser
storage is not protected by the local marker; no global dedupe claim is made.

Verification: Web passes 402 tests across 89 files in both default and isolated
execution, typecheck, production build (40 generated pages), and lint (one existing
payment-workspace navigation warning, no errors). Production Next HTTP fixture
passes the form enable/404 gates and admitted relay checks against synthetic
Identity; it is not browser or real-service E2E. All four shared OpenAPI documents
lint successfully with 40 existing warnings. No backend suite was rerun for this
Web-only change, and no deployment or feature activation was performed.

### Admitted customer write relay - 2026-12-04

CARE-RETURN-036 adds independently default-off Identity/Web POST
`/returns/intakes` under the existing customer relay roots, aimed only at native
CARE-RETURN-035. Flags are `IDENTITY_CARE_RETURN_CREATE_ENABLED` and
`CARE_RETURN_CREATE_ENABLED`; existing Care/Return/history gates remain required.
ACTIVE CUSTOMER DB recheck, existing OIDC/identity-bff login and Web pinned-origin
checks remain unchanged. No caller identity/private credentials are forwarded.

Both layers validate closed duplicate-free UTF-8 commands within 64 KiB and native
byte/count/int32 bounds without rewriting bytes or the original retry key. One
upstream request per attempt; no automatic retry, key generation/replacement,
redirect following or legacy fallback. Only 200/201 with a closed, Order-bound
four-field local receipt is accepted. Wrong/private/ambiguous responses remain
uncertain; error bodies/headers cannot leak provider detail. Auth cookie rotation
and safe no-store Error envelopes are preserved.

No customer form, persistence of raw commands, migration, permission seed,
financial event, stock/refund action, public native route or activation/deploy.
Next: the separately gated customer form with reviewed original-envelope and
lost-key recovery behavior, then real browser/full-service acceptance.

Verification: offline Identity suite passed with 162 tests, one real-Keycloak
fixture skip, zero errors/failures; PostgreSQL 16 IAM/permission migration cases
were explicitly enabled on a disposable DB. Identity bootJar passed. Web passed
385 tests in 87 files both with isolation and default non-isolated execution.
Separate per-file auth mocks initially exposed a cached-module collision; the
new Care assertions now share the existing Care relay mock in one test file.
Typecheck/lint passed (one existing payment navigation warning); production build
passed with 39 generated pages. Expanded real production Next HTTP check passed
against synthetic Identity, covering original UTF-8 bytes/key, trusted cookie
isolation, one fetch per attempt, uncertain 503/manual identical replay, private
receipt rejection, CSRF/query rejection and gate-off denial. All five OpenAPI
files passed lint with 40 existing warnings; diff whitespace validation passed.
No native Care/Order business code changed in this slice. These checks are not
real browser interaction or live Identity/Care/Order/scanner E2E acceptance.
Task-owned HTTP processes were cleaned by the harness; no live data/configuration
or deployment was touched.

### Admitted native customer intake write - 2026-12-04

CARE-RETURN-035 adds private default-off `POST /api/v1/returns/intakes` behind
`CARE_CUSTOMER_RETURN_CREATE_ENABLED`, a prerequisite to the customer form.
Unlike legacy `/returns`, it cannot run without admission/durable intents or
relabel a legacy replay as admitted. Startup additionally requires local history,
staff OIDC, intake cancellation recovery and proof gates. No live activation.

The ingress accepts only a closed six-field command, rejects duplicate JSON keys,
unknown/query/client-financial fields, noncanonical UUIDs and invalid bounds,
limits JSON to 64 KiB, and requires exactly one original 16-128 character key.
Existing owner/evidence/Order admission and atomic persistence rules are reused.
A minimal local receipt uses persisted time; a failed receipt reload after
commit remains uncertain. Same command/key retries recover retained intents even
after ordinary idempotency expiry; terminal replay does not reopen a case.

No Identity/Web mutation relay/form, public native/Kong route, migration, permission
seed, financial execution/event, Inventory mutation or deployment. Next is the
separately gated admitted-write relay/form and original-envelope retention policy;
real browser and full service acceptance remain outstanding.

Verification: complete Care `go test -race -count=1 -timeout=240s ./...` passed
against disposable PostgreSQL 16, followed by `go vet ./...` and
`go build -buildvcs=false ./...`. Targeted customer intake and configuration
regressions also passed, including exact legacy replay refusal, lost Order
response, failed/local lost commit, SQL rollback, post-commit receipt reload
failure, retained retry identity after idempotency pruning, minimal persisted
receipt projection, strict ingress validation and default-off routing. An initial
disabled-route 405 collision with the legacy wildcard was reproduced and fixed
by reserving the disabled static POST path with a no-store 404.
All five OpenAPI files passed lint with 40 existing warnings; diff whitespace
validation passed. This does not run optional live Order/provider contracts,
real browser interaction or deployment acceptance; no Identity/Web change is
included. Only task-owned disposable database/test containers were used.

### Customer intake observations relay and view - 2026-12-03

CARE-RETURN-034 adds exact customer read through existing Identity/Web Return
relay roots and `/care/returns/intakes`. Independent default-off flags
`IDENTITY_CARE_RETURN_INTAKE_HISTORY_ENABLED` and
`CARE_RETURN_INTAKE_HISTORY_ENABLED` require existing Return flags/native gate,
without enabling preparation, admission or any customer mutation. Identity keeps
ACTIVE CUSTOMER DB verification and existing OIDC/identity-bff login.

Both relays enforce canonical cursor/order binding, closed duplicate-free 64 KiB
payloads, strict ordered local observations, conditional owned-case links and
matching 50-row continuation. Safe errors/no-store protect authentication and
private upstream failures. Manual lookup/refresh/pagination never retries or
cancels intake work; the page clears changed/superseded/aged observations and
always states Order admission is NOT_QUERIED. Empty is not remote absence or
replacement-key authority; legacy records remain on the existing case surface.

No native Care/Order/Shipping business change, migration, permission seed,
Keycloak mapper, public native/Kong exposure, financial event, stock mutation,
feature activation or live data change. Customer create/original-envelope and
lost-key recovery policy still need separate review; real browser and full service
acceptance remain outstanding.

Verification: complete offline Identity Gradle suite passed on disposable
PostgreSQL 16 (160 tests, one real-Keycloak test skipped). Web passed 379 tests in
87 files with isolation and on two subsequent default non-isolated runs. The first
default run reproduced the previously documented unrelated cart-delete 403; no
cart code or tests were changed. Typecheck/lint passed (one existing payment
navigation warning); production build passed with 39 generated pages. Expanded
production Next HTTP check passed using synthetic Identity for trusted-cookie
isolation, valid cursor pages, empty/foreign results, private-payload rejection,
no upstream writes and gate-off routes/pages. All five OpenAPI files passed lint
with 40 existing warnings; git diff --check passed. These checks do not constitute
real browser interaction or live Identity/Care/Order E2E acceptance. Native Care
business code was unchanged in this slice; its CARE-RETURN-033 verification remains
recorded below. No live configuration/data, deployment or rollout was changed.

### Native customer intake observations - 2026-12-03

CARE-RETURN-033 adds independently default-off owner/order-scoped native
`GET /api/v1/returns/orders/{orderID}/intakes` as a future recovery prerequisite.
The safe projection separates PENDING_LOCAL, CASE_COMMITTED (owned case link)
and CANCELLED_LOCAL while explicitly keeping Order admission NOT_QUERIED.
Pagination is bounded to 50 plus one sentinel and SQL is repeatable-read READ ONLY.
Empty/foreign/absent orders reveal no existence/remote absence information; legacy
cases without retained intents are not claimed to be covered. Payload consistency
checks fail closed rather than reflecting private IDs from corrupt evidence.

`CARE_CUSTOMER_INTAKE_HISTORY_ENABLED=false` stays false. No migration, IAM/grant,
Identity/Web route, create, retry/release, remote request, financial event or stock
effect. Next customer scope is a separately gated read relay/view for observations;
original-envelope replay and lost-key policy still require explicit review before
opening browser create. This slice does not waive browser/full-stack acceptance.

Verification: the complete Care suite passed against disposable PostgreSQL 16
with the race detector, followed by vet/build. Final focused tests reran owner,
privacy, empty/foreign, local pending/committed/cancelled, 50-row cursor, corrupted
identity, config/auth/query/body and runtime-to-OpenAPI projection checks after
the final snapshot-owner hardening. Existing uncertain-create regressions also
passed for lost Order response, before/after Care commit and SQL rollback faults;
observations matched the local outcomes without claiming remote admission state.
Final focused vet/build passed. All five OpenAPI documents passed lint with 40
existing warnings; git diff --check passed. No live DB, feature activation, browser
interaction or full service deployment/E2E acceptance was performed.

### Customer Return preparation relay and view - 2026-12-03

CARE-RETURN-032 adds owner-only preparation to the existing Identity/Web customer
Return relay and `/care/returns/prepare`. New independent gates
`IDENTITY_CARE_RETURN_OPTIONS_ENABLED=false` and
`CARE_RETURN_OPTIONS_ENABLED=false` leave existing login and native false gates
unchanged. No Return creation, new migration/permission, financial/stock effect or
feature activation. Minimal closed/duplicate-free responses, source binding,
safe-integer validation and safe errors protect the browser boundary.

The manual lookup handles idle/loading/success/empty/auth/ownership/conflict/
dependency states. It clears changed, superseded and expired/stale snapshots;
advisory source quantities are not held or promised. No create/evidence controls,
automatic polling/retry or persisted sensitive browser state.

Verification: Identity complete offline Gradle suite passed against disposable
PostgreSQL 16 (158 tests, one real-Keycloak test skipped). Web passed 372 tests
across 86 files, typecheck, lint (one existing payment-navigation warning), and
production build (38 generated pages). The production Next HTTP preparation
check passed with a synthetic Identity provider: gate-off, missing session,
trusted-cookie isolation, valid empty result, query/write rejection, opaque foreign
response and private-payload rejection. All five OpenAPI files passed lint with
40 existing warnings; git diff --check passed. Initial full Identity execution
used the default test datasource and failed; rerunning with all DB variables
explicitly scoped to the disposable fixture passed. Windows HTTP cleanup needed
an elevated execution context; the full rerun passed and owned processes were
cleaned. These are not real browser or live Identity/Care/Order E2E acceptance.

Next scope remains a separately reviewed customer create/recovery release policy,
not treating this read-only page as end-to-end Return acceptance. Shipping physical
progress, Inventory inspection/disposition, refund ownership and versioned event
contracts remain separate dependencies; do not infer stock or money effects.

### Native owner-only Return preparation options - 2026-12-03

CARE-RETURN-031 adds independently default-off GET
`/api/v1/returns/orders/{orderID}/intake-options`. Trusted customer identity and
the existing authoritative Order provider produce a minimal owner-bound view.
It shares snapshot validation with Create without changing admission/replay or
financial semantics. Early provider eligibility conflict is normalized to 404
before ownership is known; private infrastructure details never leave Care.

Projection includes source timestamps, supported request limits/resolution and
Order-reported remaining line quantities only. Fully committed lines are omitted;
exhaustion returns lines=[]. No address/contact/warehouse/parcel, monetary ceiling,
currency or raw context is exposed. No-store preparation is advisory, not a
reservation/refund quote, and does not write a Care intent/admission/case/hold/
evidence/outbox/audit/obligation or stock. Create still revalidates stale/racing
quantities and source eligibility using its existing transaction protections.

Native/shared draft contract and customer state matrix cover default-off, owner,
empty, malformed/query/body, dependency and expiry states. Existing two-process
Order/Care context contract is extended to exercise the options service/native
handler before real admission and assert no Care records exist after reads.
No migration, permission seed, public ingress, Identity/Web relay/UI, feature
activation or acceptance waiver. Next customer slice is a separately gated
minimal owner-only relay/view; exposing create still requires its own release
checks and uncertain-intake recovery policy, not this read-only endpoint alone.

Verification: complete Care and Order suites passed with PostgreSQL 16 and the
race detector, including the opt-in two-process Order provider/Care consumer
contract and existing admission/cancellation regressions. Both services passed
vet and build. Final targeted options tests passed after the unknown-length GET
body and runtime-to-schema assertions were added. All five OpenAPI documents
passed lint (40 existing warnings); git diff --check passed. Disposable local
databases only: no deployment, live data changes or browser/E2E acceptance.

### Employee pickup recovery relay and workbench - 2026-12-03

CARE-RETURN-030 adds independently default-off Identity/Web relay for native pickup
status/reviewed retry. Existing identity-bff/OIDC-cookie login is unchanged. Identity
rechecks active employee in DB and exact GLOBAL VIEW/DECIDE before sending its
validated bearer; Web forwards only trusted session/cookie, never caller actor/
internal/bearer headers. Exact routes, no query, bounded strict duplicate-aware
JSON/keys, revision/reason guards and validated no-store projection protect both
boundaries. Upstream redirects/errors cannot leak credentials/private diagnostics.

The workbench includes a persistent manual UUID lookup panel. A read-only employee
can refresh; retry requires loaded REVIEW_REQUIRED, DECIDE, reason and confirmation.
An uncertain command freezes its case/decision/body/key in memory and blocks new
instructions; explicit identical replay/status refresh and Retry-After are honored.
Acceptance, attached shipment reference and operator review are distinct. No auto
retry, browser persistent storage or new decision/shipment identity is introduced.

No Care/Order/Shipping business change, new migration/grant, Keycloak mapper,
feature activation, live config/DB change, financial event or stock mutation.
Remaining gates: actual browser interaction/navigation/cookie acceptance, lost-key
operator takeover, hosted/provider E2E and production acceptance. Versioned decision
events, Inventory inspection/disposition and refund orchestration still require
owner-ratified contracts; this UI does not execute or confirm them.

Verification: complete Identity Gradle suite on disposable PostgreSQL 16 PASS
(156 tests, 1 skipped). New relay tests use a real HTTP upstream fixture for exact
body/key/bearer isolation, independent gates, GLOBAL authority and active-principal
checks, strict command/receipt shape, duplicate names, private fields and redacted
errors. Web typecheck/lint PASS (one existing payment navigation warning), complete
Vitest suite PASS (364 tests, 85 files), production build PASS, five Care/shared
OpenAPI contracts lint PASS (40 existing warnings), whitespace check PASS. Model/
static rendering and mocked-fetch BFF regressions cover pickup; no real DOM or
real employee login/provider acceptance is implied. Existing actual-Next intake
HTTP regression also PASS (9 tests), preserving the older cancellation path.

An initial non-isolated Web run had an unrelated cart-delete 403; that test passed
alone and with the changed Care tests, the complete isolated suite passed, and two
subsequent default full runs passed. Temporary cart assertion diagnostics were
reverted; no cart production/test change or global isolation workaround is kept.
Test processes stopped and generated next-env references were restored. No commit,
push, live DB/configuration change or deployment is claimed.

### Native reviewed pickup recovery operations - 2026-12-03

CARE-RETURN-029 adds native GET pickup-recovery and POST pickup-recovery/retry for
existing case-bound jobs. Independently default-off operations require configured
OIDC and enabled background recovery. Actual EMPLOYEE + VIEW#GLOBAL can read;
retry additionally requires DECIDE#GLOBAL. No trusted-header/role-name bypass.
Status reads are audited and no-store; projections exclude lease credentials,
customer/address, reason/key and private upstream diagnostics.

Reviewed retry requires reason and exact job revision in REVIEW_REQUIRED with a
still-approved physical-return case. Case-before-job locks match attachment order.
Audit/idempotency/budget reset commit together. Exact replay returns current state
without another reset; stale versions stay rejected after key expiry. A concurrent
confirmed shipment cannot be reopened. No remote call or new decision/Shipping key
is introduced. Commands are strict bounded JSON, reject duplicate/unknown fields,
queries and invalid/multiple keys. Read failure/audit outages fail closed safely.
Native contract, shared draft references and employee state matrix are updated.

No migration, new IAM grant, Identity/Web relay/UI, historical backfill, public
Kong route, feature activation, financial event, refund or stock mutation is added.
Next operator-facing slice: independently gated Identity/Web relay and workbench
controls, followed by real browser/provider acceptance. Other Return inspection/
refund/decision-event contracts remain separate owner-ratification gates.

Verification: complete Care PostgreSQL 16 `go test -race ./...`, vet and build
PASS on Linux Go 1.27.3. Final targeted pickup regressions also PASS after adding
receipt required/allowed-field checks against the declared OpenAPI schema and
expired-key rejection during a later REVIEW_REQUIRED cycle. Tests cover default-
off routing, missing/invalid auth, gateway-header/customer/permission denial,
strict JSON/content type/query/body/key validation, audited no-store projection,
atomic failure rollback, duplicate/stale commands, concurrent retry/confirmation,
terminal replay and no second decision/refund obligation. Auth uses a synthetic
employee authenticator; this is not real Identity/deployment/browser acceptance.
Five Care/shared OpenAPI contracts lint PASS with 40 existing warnings; whitespace
check PASS. No commit, push, live DB/configuration change or deployment performed.

### Durable reverse pickup creation recovery - 2026-12-03

CARE-RETURN-028 adds migration 000011 and a retained pickup job for new physical-
return approvals in the same decision transaction. Synchronous creation remains
unchanged. Independently default-off background recovery reconstructs only the
persisted immutable decision/request, claims a single 30-second lease, and makes
remote calls outside SQL. Retry uses the same Shipping identity with bounded
backoff and eight automatic attempts (including worker crashes). Non-retryable
4xx/configuration/business conflicts go to REVIEW_REQUIRED; 408/429/5xx and
uncertain acknowledgements can retry. No private provider messages are retained.

Attachment, case/hold update and terminal CONFIRMED commit together. Concurrent
synchronous success cannot be reverted by a stale worker failure. Job identity
and terminal result are guarded/retained; startup Verify checks the new table and
guard bodies, rollback refuses nonempty jobs, and old approvals are not backfilled.
Metrics/alert expose durable review backlog without case IDs or sensitive labels.
No new REST route, permission, Identity relay, browser mutation or rollout default
is introduced. Shared draft API/state documentation explains uncertain approval
and subsequent background reference recovery without claiming physical receipt.

Still separate: manual review/reset workflow, historical reconciliation, real
Shipping deployment acceptance, shipment transit/Inventory inspection contracts,
refund orchestration/events, real browser and production acceptance. The worker
does not emit an approved-refund event, transfer money or restore sellable stock.

Verification: complete Care `go test -race ./...` on disposable PostgreSQL 16,
`go vet ./...` and build PASS on Linux Go 1.27.3. New regressions cover atomic
decision/job enqueue, no-return exclusion, lost acknowledgement with one synthetic
provider effect across restart, business conflict stopping, exclusive/reclaimed
leases, stale failure fencing, bounded crashed attempts, atomic confirmation,
retained-history rollback and disabled-guard startup denial. The five Care/shared
OpenAPI contracts lint PASS (40 existing warnings); whitespace check PASS. The
HTTP Shipping fixture is not a deployed-provider acceptance claim. Initial fixture
assumptions about the latest migration/empty rollback were updated for 000011.
No commit, push, live DB/configuration change or deployment is performed.

### Actual Next HTTP/BFF cancellation regression - 2026-12-03

CARE-RETURN-027 finishes the interrupted local fixture work as an automated HTTP
suite, not a browser acceptance claim. `npm run test:care-intake-http` launches
actual Next route handlers with a loopback-only synthetic Identity/session and
cancellation provider. No fetch/session mocks replace the Web BFF in this suite.
It verifies session/profile projection, missing/expired sessions, VIEW-only denial,
Origin/query/body/key checks, stripped spoofed credentials/unrelated cookies,
uncertain 503 with Retry-After, identical replay, one synthetic effect, exact
confirmation and revision-bound reviewed retry. Receipt diagnostics never expose
raw command reasons or keys. Fixture tests cover the fixture's own replay guards.

The runner uses random loopback ports, a fixed project-local isolated Next output
and generated test tsconfig, bounded startup/HTTP timeouts, exact-child process
cleanup and restoration of generated next-env references. The test-output config
is explicitly gated and ignored by production; ordinary development is unchanged.
The existing Web Identity workflow runs this suite before the production build.
No dependency, runtime REST API, grant, migration or rollout gate is added.

The earlier Computer Use attempt was stopped before browser interaction because
the browser URL could not be verified. Therefore real DOM interaction, navigation/
unload behavior and browser cookie acceptance are STILL NOT verified. This HTTP
suite complements CARE-RETURN-026's actual Care/Order contract; it does not replace
Identity/Care/Order deployment or browser acceptance. The synthetic provider must
never be used to authorize business operations or to claim financial correctness.

Verification: the Node fixture/actual-Next HTTP suite PASS (9 tests); complete Web
Vitest suite PASS (356 tests), typecheck and lint PASS with one existing payment
navigation warning. Production build PASS after allowing the existing public
Google Fonts fetch; the first restricted-network attempt could not fetch fonts.
The four shared OpenAPI contracts lint PASS with 40 existing warnings; whitespace
check PASS. Previous fixture/Next processes were identified and stopped by exact
PID, and the new runner stopped its owned tree and restored next-env references.
No actual browser interaction, hosted CI run, live config/DB change, commit, push
or deployment is claimed.

### Two-process cancellation contract - 2026-12-03

CARE-RETURN-026 extends the opt-in actual Order/Care HTTP contract with the real
Care employee command, durable job/worker, private cancellation proof and Order
command/tombstone. Separate Go test processes own separate random PostgreSQL
schemas. Order uses its encrypted delivered/payment/packing fixture; Care prepares
the frozen intent through its real service and Order admission client. A synthetic
RS256 issuer/JWKS exercises Care's actual staff validator, not a mocked employee.

Three fault scenarios are covered: lost acknowledgement after Order commits;
temporarily unavailable proof that must preserve the pending Order barrier; and
cancellation before the first admission, which must retain an Order tombstone.
Recovery constructs a fresh Care repository and waits for real scheduled backoff.
Late case creation and late admission cannot revive a cancelled intake; identical
staff replay cannot duplicate the cancellation audit/job or reopen confirmation.
The transport fault proxy and injected pre-commit interruption are test-only.
No production routes, schema changes or feature activation are added.

The signed-JWT contract exposed a real compatibility defect: Care rejected
Identity's valid BRANCH/CHANNEL grants and returned 401 for otherwise authorized
employees. Grant parsing now accepts their validated scope shape without adding
Care permission. Only GLOBAL still authorizes Care; valid non-global-only Care
grants return 403 and malformed/unknown shapes remain 401. Legacy DEPARTMENT
acceptance is retained. Regression coverage includes mixed-scope signed tokens.

The existing reusable Care/Dev Gate now runs this slice inside its admission/proof
contract, with a bounded 240-second test budget. Earlier notes saying there is no
actual cross-service cancellation test are superseded for this handler/persistence
slice only. It is NOT full production-image/server bootstrap, broker delivery,
Identity session, Web browser or deployment acceptance. Those remain open, along
with historical/lost-key cutover, inspection/disposition and refund workflows.

Verification: all three actual two-process cancellation scenarios PASS on isolated
PostgreSQL 16/Linux with inherited race instrumentation. Complete Care and Order
`go test -count=1 -timeout=240s ./...`, `go vet ./...` and build PASS with
`GOFLAGS=-race -p=2` and CGO enabled. All five shared/Care OpenAPI files lint PASS
with 40 existing warnings; diff whitespace check PASS. Hosted CI was not observed,
no runtime gates were enabled, and no live data/credentials/deployment were used.

### Identity relay and employee cancellation panel - 2026-12-03

CARE-RETURN-025 adds independently default-off Identity and Web support for the
native CARE-RETURN-024 commands. No permission seed/migration is needed: exact
VIEW/REVIEW#GLOBAL remain mandatory. Identity checks the active DB EMPLOYEE,
forwards only the validated employee bearer, validates bounded strict JSON and
case-bound successful projections, and never follows redirects. Web reuses the
existing identity-bff/OIDC-cookie login, checks Origin for writes, and preserves
only trusted credentials on the server-to-server hop.

The panel appears in the employee Return workspace only behind its new flag.
It looks up a supplied inspector intake UUID, requires reason and explicit
confirmation, distinguishes pending/review-required/confirmed, and preserves the
exact in-memory command/key on uncertainty. Retry uses the current revision;
there is no automatic browser mutation or bypass on conflict. A 404 is not proof
of absence of Order holds. No sensitive command is persisted in browser storage.

The statements below that the relay/UI are not implemented describe earlier
checkpoints and are superseded by CARE-RETURN-025. Next: full real Care/Order
cancellation E2E and browser acceptance, including cookie Origin/session expiry,
lost acknowledgement, concurrent case creation and operator conflict recovery.
Do not activate public intake, auto-completion or production flags from unit-test
results. Inspection/Inventory disposition, refund ownership/execution, historical
cutover and real production scanner/storage remain separate incomplete gates.

Verification: complete Identity suite on disposable PostgreSQL 16 PASS (154 total,
153 passed, 1 skipped), including live HTTP relay/provider and cookie-Origin
regressions. Complete Web suite PASS (356 tests), typecheck PASS, lint PASS with
one pre-existing payment-workspace warning. All five shared/Care OpenAPI files
lint PASS with 40 existing warnings; diff whitespace check PASS. The local Gradle
wrapper JAR is absent, so verification used the installed Gradle 9.2 distribution
and JDK 21 with existing offline caches. No live configuration/DB, commit, push or
deployment changed. Component status rendering/model tests are not browser E2E.

### Durable employee intake cancellation - 2026-12-03

CARE-RETURN-024 implements the native backend command and recovery slice left
open by CARE-RETURN-023 below. Additive Care 000010 stores release jobs; existing
migration SQL is unchanged and historical fences are not automatically queued.
The terminal fence, cancellation audit and job commit atomically. Native OIDC
EMPLOYEE commands require RETURN_CASE_VIEW#GLOBAL and RETURN_CASE_REVIEW#GLOBAL;
status reads require VIEW. No new permission grant or role-name bypass is added.

The default-off worker calls a separately authenticated private Order command.
Only an exact confirmed receipt marks completion. A timeout, missing proof or
202 never means that Order released its barrier. One 30-second lease and bounded
retries survive restarts; conflicts/exhaustion require explicit reviewed retry
with reason, revision and an idempotency key. Confirmed jobs cannot be reopened.

Identity relay allowlists and the Web confirmation/status/retry workspace are
NOT implemented for these new routes. Existing Return relay paths do not imply
access to intake cancellation. Next for this slice: implement that relay and UI,
then verify the actual two-service cancellation workflow and browser acceptance.
Historical lost-key/operator takeover, verified-hold cutover, public intake,
inspection, refund execution and production scanner/storage remain separate gates.

Verification: disposable PostgreSQL tests cover atomic rollback, replay, lease
fencing, exhausted crashed leases and reviewed retry. The worker test uses real
PostgreSQL and a controlled Order HTTP provider; this is not full cancellation E2E.
The Linux suite also exercises the existing actual Order-to-Care admission/proof
bridge. Hosted CI and deployment acceptance have not been observed locally.

Final local verification: complete Care and Order suites on Linux/PostgreSQL 16
with `GOFLAGS=-race -p=2`, vet and build PASS. All five shared/Care OpenAPI files
lint PASS with 40 existing warnings; `git diff --check` PASS. Full Windows-host
compilation hit a local kafka-go module-cache resource error; the Linux result is
the full-suite evidence. No live DB, rollout flag, commit or deployment changed.

### Private cancellation proof and Order reconciliation - 2026-12-03

CARE-RETURN-023 adds a dedicated default-off Care cancellation proof read and an
Order proof client/internal reconciliation primitive. Care binds the double-hashed
admission header identity, rejects missing/inconsistent local evidence and omits
private reasons/actors/snapshots. Order strictly reads proof over the configured
private origin; 404/timeout/redirect/malformed proof never releases anything.

Additive Order 000017 stores immutable cancellation evidence and terminal CANCELLED
admissions. Admission, cancellation and completion serialize on the Order row;
the exact pending barrier is released only after authenticated proof, with other
tracked holds preserved and unexplained legacy flag drift rejected. Cancellation
before admission retains a tombstone, not an absence-based no-op. Late admission
replay/new-key reuse and cancelled-case hold application cannot resurrect intake.

There is no staff/public cancellation mutation, permission seed, automatic retry
worker or Web command yet. Historical/overlapping legacy holds must be reconciled
before cutover, verified-hold mode must disable legacy Care writes, and automatic
completion stays off. Next wire staff permission/scope and durable command/status
recovery across both services; real browser/broker/deployment acceptance remains.

Verification PASS: complete Care and Order Go 1.27.3/Linux suites with PostgreSQL
and inherited race instrumentation, vet/build, including the opt-in real Order
HTTP admission -> Care subprocess persistence -> verified hold bridge. New tests
cover actual Care DB/HTTP cancellation projection, double-hash identity, private
auth/default-off reads, malformed/duplicate/redirect proof rejection, exact pending
release, other active/pending and unexplained legacy holds, concurrent replay and
late/pre-admission races, atomic rollback, retained guards and 000016-to-000017
upgrade/guarded downgrade. The cancellation reconciliation HTTP provider in Order
tests is controlled; this is not a full real cross-service cancellation command
E2E, broker or browser acceptance. New CI step/workflow-shape checks PASS locally;
hosted CI must still be observed after push. Five API specs lint PASS with 40
existing warnings. Host targeted tests PASS; Windows full transport compilation
encountered the existing local kafka-go cache resource error, so no full Windows
PASS is claimed. No live DB, seed, deployment or rollout flag was changed.

### Local intake cancellation fence - 2026-12-03

CARE-RETURN-022 records the owner's explicit retry/cancellation policy. Additive
000009 backfills OPEN/CASE_COMMITTED fences and installs insertion/terminal guards.
Local cancellation retains actor/reason/hashed retry identity with an immutable
journal and atomic audit. Case insertion and cancellation update the same row;
late/stale creators cannot commit after cancellation. No previous SQL is changed.
Read-only status reports CANCELLED_LOCAL without implying Order barrier release;
its restricted role now also needs SELECT(case_id) on return_intake_cancellations.
Startup verification includes the new tables and exact trigger function bodies.

This slice is a persistence primitive, not an authorized staff command. The next
required slice is exact private cancellation proof plus Order's durable rejection
of late admissions, retaining all unrelated/legacy holds. Then wire the staff
operation with explicit permission/scope, stable replay and operator recovery.
No REST shape, seed, Web mutation, Order release, refund/stock change or rollout
flag is added. Browser/broker/deployment acceptance remains pending.

Verification: new PostgreSQL cancellation regressions PASS in three repeated
runs, including terminal replay, case/cancel races, both stale-snapshot orderings,
immutable records, audit rollback and populated 000008-to-000009 backfill. Complete
Care Go 1.27.3/Linux tests with inherited race instrumentation, PostgreSQL, vet and
build PASS. Host targeted repository/migration tests PASS; the full Windows run
encountered a local module-cache file resource error in kafka-go, not reported as
a passing full host suite. Only disposable test databases were used.
All four shared OpenAPI files lint PASS with 40 existing warnings. The native
draft create description and customer state matrix document terminal 409 replay;
there is still no public cancellation operation or customer creation allowlist.

### Read-only schema startup gate - 2026-12-03

The server now calls migrations.Verify after bounded PostgreSQL connectivity and
before telemetry, storage, workers or HTTP. The check reads exact embedded
version/name/checksum history and a presence inventory of required permanent
tables/columns. It also verifies the three immutable-history trigger event masks,
enabled origin/always mode, schema-local function bindings and known PL/pgSQL
bodies. A replica session, unknown newer history, incomplete schema or unavailable
metadata blocks startup. No migration, baseline, repair, new flag or REST change.

The verification transaction is READ ONLY / READ COMMITTED, uses the shared form
of Apply's advisory lock and sees a migration committed while it was waiting.
Statement and outer startup deadlines bound unavailable/contended dependencies.
Application roles need SELECT on the migration ledger and catalog visibility, not
migration rights or business-payload access for this gate. Use the same approved
image for migration and application; older binary rollback against newer history
requires explicit compatibility planning. Existing applied SQL is unchanged.

Regression coverage includes absent/legacy history without automatic creation,
missing/checksum/unknown-version history, missing columns/tables and unlogged/view
replacements, changed/disabled/misbound guards, replica mode, read-only restricted
roles, lock timeout and commit visibility. Actual server subprocess tests reject
empty/corrupt schema before a controlled S3 probe; current schema reaches that
probe. The presence inventory is compared with all embedded migration columns so
future migrations must update it. This is not a complete fingerprint of types,
indexes, FK/check constraints, arbitrary functions or grants, nor a continuous
runtime integrity monitor. Production/broker/browser acceptance and existing
orphan-recovery, Inventory inspection and refund ownership gates remain open.

Verification PASS: full Care suite on isolated PostgreSQL, host vet/build, and the
complete Go 1.27.3/Linux suite with inherited race instrumentation, vet/build and
actual startup subprocesses. Restricted-role, drift and advisory-lock regressions
also PASS. No live database/schema, deployment, permission seed or Return rollout
flag was changed. Disposable verification databases/containers were removed.

### Container packaging checkpoint - 2026-12-03

Care now follows the two-Dockerfile convention: Dockerfile packages prebuilt static
Linux artifacts; Dockerfile.coolify independently builds from service source with
the CI Go 1.27.3 pin and BuildKit target OS/architecture. Both images bundle server,
migration and read-only intake-status binaries, run as UID/GID 10001, and keep
migration a separate entrypoint. Explicit COPY inputs and dockerignore rules exclude
environment secrets and local caches. The Coolify image defaults to production,
preserving the existing prohibition on noop there; Return gates stay default off.

The service-local Compose file was removed from source, not executed or used to
delete any existing containers/volumes. Central infrastructure/private endpoints,
topic provisioning and runtime credentials remain operator responsibilities. The
README/runbook cover both build contexts, separate migration/operator identities,
private scanner permissions and writable temporary space for captured uploads.

Both amd64 images built locally. Packaged tools pass network-free non-root smoke;
the source image applies all eight migrations on a disposable PostgreSQL 16, the
artifact image replays with zero pending migrations, and both inspectors read the
empty report with a minimal column-SELECT-only account that has no write grants.
The complete Care suite on Go 1.27.3/Linux with PostgreSQL and inherited race
instrumentation, vet/build and packaging/workflow regressions PASS. Source-image
smoke also verifies that the unchanged production scanner prohibition fails closed.
CI now builds/smokes both recipes; the hosted result must still be observed after
push. arm64, image vulnerability review, deployment and browser/E2E remain open.

### Reverse-shipment read and workbench checkpoint - 2026-12-03

The native Care read binds the stored shipment reference to the persisted physical
return decision and validates provider case/order/package/reason and financial
invariants before returning only ID, creation status and provider revision.
Identity and Web reuse the existing default-off gates and employee login. Exact
GLOBAL view grants and active IAM identity are enforced; private/unknown response
fields, unsafe revisions, arbitrary routes and query overrides fail closed.

The workbench offers explicit load/refresh, loading/error/rate-limit feedback and
case/reference binding. Creation states are not pickup/delivery/warehouse receipt.
No case, Order barrier, Inventory or refund mutation is introduced. Existing
customer creation, admission and auto-completion gates remain unchanged.

Previous checkpoint verification: native Care PostgreSQL suite, vet/build and
API lint PASS; Identity full suite on isolated PostgreSQL 151 tests, four skips,
zero failures; Web 349 tests, typecheck, scoped lint and contracts PASS. Full Web
lint has one existing unrelated payment navigation warning. Real browser/broker/
provider E2E remains pending. Next business work requires explicit orphan recovery
policy and Inventory/refund ownership contracts, not inferred terminal states.

### Opt-in ClamAV scanner - 2026-12-02

CARE-MEDIA-016 adds actual-byte INSTREAM scanning, conditional candidate ETag reads,
size/SHA-256 binding, exact clean-reply validation, bounded resources and startup
capability probes. Mode defaults noop and remains forbidden in production; explicit
clamav selection requires configuration and a successful daemon probe. The server
does not silently downgrade. No new REST shape, migration or business rollout flag.
Existing 503/fail-closed behavior and completed-file replay are preserved.

Protocol fault tests, publication-failure guards and a real ClamAV daemon smoke
with harmless custom definitions cover the implementation. Care CI explicitly
runs the real-daemon test with a digest-pinned non-root isolated container. This
does not establish official definition freshness, production scanner policy, private
storage or browser acceptance. Financial, inspection and orphan-cancellation gates
remain unchanged.

Verification for this scanner checkpoint: complete Care suite on isolated
PostgreSQL with the real daemon smoke enabled, vet/build and five OpenAPI lints
PASS (40 existing warnings). Linux race tests for scanner, conditional storage
reader, media publication guards, configuration and workflow shape PASS, including
the actual daemon's clean/custom-signature result. No production definitions,
real bucket/browser or deployment acceptance is claimed.

### Care CI / Dev Gate coverage - 2026-12-02

Add reusable .github/workflows/care-service.yml and invoke it from Dev Gate. It
runs the complete Care suite on PostgreSQL 16 with Linux race instrumentation,
vet/build, and the opt-in actual Order admission -> Care persistence/outbox ->
verified hold proof contract. Go 1.27.3 follows the existing repository CI pin;
both modules are cached. Job-wide GOFLAGS/CGO settings cover subprocesses too.
Workflow-shape regressions assert the Dev Gate call, real DB configuration,
full-suite execution and inherited race checks. No live credentials or deployment
actions are added, and production/Return gates remain unchanged.

Local verification PASS: Go 1.27.3 Linux container, PostgreSQL 16, complete Care
suite with race instrumentation, vet/build and the actual Order/Care HTTP contract
including the Care subprocess. Workflow-shape checks also PASS on the Windows host.
Source was mounted read-only; only isolated test schemas/containers were used.

This is automated verification, not a new business operation or orphan release
policy. GitHub execution after push/PR must still be observed; local/container
results alone do not establish a green hosted Dev Gate, deployment or browser/
broker acceptance. Next business gates remain explicit orphan recovery/cancellation
policy, Inventory inspection/refund contracts and real scanner/private storage.

### Read-only intake reconciliation - 2026-12-02

CARE-RETURN-021 adds cmd/return-intake-status for an internal database operator.
It inspects only retained native Care intents: missing cases, unavailable evidence,
latest local hold proof and pending/retried outbox counts. Single-case lookup and
bounded UUID keyset pages are supported. The transaction is READ ONLY and reports
omit private snapshots, customer/file IDs, hashes, raw errors and credentials.
Order admission state remains explicitly NOT_QUERIED; published outbox events are
not proof of consumer acceptance. No migration, REST route, permission or rollout
flag change. The tool is source-buildable, not yet bundled in deployment images.

Verification: full Care Go suite on isolated PostgreSQL, vet and build PASS.
The actual CLI subprocess reads the isolated schema successfully. Regressions
cover READ ONLY transactions/session, empty/single/cursor pages, evidence expiry,
proof gaps, pending/retried/published outbox distinctions and metadata redaction.
No live database, broker, browser or deployment acceptance is claimed.

Next: agree the explicit operator cancellation/recovery contract with Order before
implementing any barrier release; a missing Care row cannot authorize it. Evidence
reservation/expiry and quantity conflicts, historical intake baseline/cutover,
actual broker processing/alerts and browser acceptance remain gates. All existing
public-create, admission and auto-completion deployment defaults stay unchanged.

### Care-side admission integration - 2026-12-02

CARE-RETURN-020 wires the private intake path behind
CARE_RETURN_ADMISSIONS_ENABLED=false. Migration 000008 retains the frozen validated
create record and case identity before the remote write. Separate writer token,
bounded non-redirecting HTTP and exact receipt validation are implemented. Retries
resume the intent without fresh Order context; concurrent commits share one case,
and existing cases replay after key expiry or terminal closure. Unknown responses
do not release the barrier; turning the flag off blocks pending intents.

Next: ratify and implement orphan reconciliation/operator recovery (including
evidence expiry/competing attachment and quantity conflicts), historical baseline
and version-cutover/drain. Then validate real broker retries/parking/alerts and
browser E2E before exposing customer creation. Auto-completion, all public Return
rollout flags and production scanner/storage gates remain unchanged. Financial
refund execution and Inventory inspection/restocking are still separate work.

Verification: full Care PostgreSQL suite and vet/build PASS; all Order transport
regressions and the opt-in actual Care subprocess -> Order HTTP admission -> Care
case/outbox -> verified Order proof contract PASS. Intent recovery/concurrency,
real outbox SQL rollback, evidence preflight/attachment, retained-key replay,
terminal closure replay and guarded rollback tests PASS in three repeated runs.
Five OpenAPI files lint PASS with 40 pre-existing warnings. This is not deployment,
live Kafka, scanner/storage or browser acceptance. The Order-only section below is
a historical checkpoint, superseded for Care wiring by CARE-RETURN-020.

### Order-side Return admission foundation - 2026-12-02

Order migration 000016 adds a retained, non-expiring PENDING admission journal,
pinning the case/order/customer and canonical Care request hash to a hashed retry
key. A dedicated private default-off POST revalidates the existing authenticated
core Order, payment allocation, packing and 48-hour eligibility under the SAME
Order row lock used by completion. Journal insert and derived barrier are atomic;
same request replay returns its original receipt even after proof confirmation.

Verified hold application confirms only the exact case/Order admission. Pending
admissions OR active cases retain the barrier; completion checks the pending
journal both when selecting candidates and after reacquiring the Order lock.
Admission identity/hash/time cannot be updated, deleted or truncated. No TTL,
cancel or unsafe automatic absence-based release is introduced.

This is ORDER-SIDE FOUNDATION ONLY: Care Create does not call it yet and the old
intake gap is NOT claimed closed. Next: persist a stable proposed case identity
and request digest in Care, wire admission after validated context/lines, recover
unknown commits without a new key/case, then ratify orphan reconciliation and
verify the actual Create-to-proof handoff. Existing public intake, auto-completion,
scanner/storage, broker and browser/E2E rollout gates remain unchanged.

Verification: full Order and Care Go suites on isolated PostgreSQL PASS; Order
vet/build PASS. Admission/completion race in both orderings, journal rollback,
stable concurrent replay, wrong-owner and malformed/duplicate payload checks,
unrelated-case closure and exact proof confirmation PASS. The PostgreSQL admission
regressions passed three repeated runs; the existing opt-in real Care HTTP proof
contract also PASS. Five OpenAPI files lint PASS (40 pre-existing warnings).
No broker, browser, Care admission caller, live DB or deployment acceptance claimed.

### Dev integration checkpoint - 2026-12-02

Merged current dev, retaining both Care and Shipping session/grant configuration
and API security schemes. Dev Shipping owns Identity V29/V30, so the unmerged Care
Ticket/Return/Evidence seed filenames now use V33/V34/V35. SQL bodies are unchanged;
test and deployment references follow the new allocation. A classpath regression
rejects duplicate Flyway versions. See the runbook before reusing any local DB
that applied the old Care numbers; no live history repair or automatic enablement
is included. Previous feature progress and remaining acceptance gates are retained.

### Explicit rejected-case closure checkpoint - 2026-11-30

Implemented `CLOSE_REJECTED` through Care, Identity and employee Web with existing
VIEW/REVIEW GLOBAL grants. A required reason, revision and stable idempotency key
guard REJECTED -> CLOSED; approved, in-fulfillment and completed cases are excluded.
History, audit, immutable inactive hold revision and outbox commit atomically.
The real Care-to-Order HTTP proof test now uses review/rejection/closure commands,
not a synthetic terminal SQL write. No new migration or permission seed is needed.
No refund, inventory disposition or completion command is introduced.

Verification: complete Care PostgreSQL suite, vet/build PASS; close/review race
regressions repeated three times PASS; actual Care -> Order HTTP proof contract
PASS. Identity: 141 tests, one conditional skip, zero failures. Web: 320 tests,
typecheck and scoped ESLint PASS. Five shared/native OpenAPI files lint PASS
with 40 pre-existing warnings. No Kafka, authenticated browser or live acceptance
claim; no commit, deployment or live database modification.

Still gated: broker transport/restart acceptance, historical reconciliation,
synchronous admission/finalization handshake, real scanner/private storage,
browser/E2E acceptance, refund ownership and public Return creation UI.

### Case-scoped Order hold protocol checkpoint - 2026-11-30

Care migration 000007 adds immutable `care-return-hold.v1` revisions. Create,
review/decision, customer supplement and reverse-shipment association write the
case mutation, exact revision and metadata-only outbox event atomically. The
dedicated topic is `care.return-holds.v1`, keyed by order ID; event type is
`vn.omama.care.return.hold-changed.v1`. Existing care.events.v1 is unchanged.
Private proof reads require a distinct >=32-byte credential and are default off.
No synthetic historical revisions are generated.

Order migration 000015 adds a durable inbox and per-case versioned hold projection.
The new default-off consumer reads back the exact immutable revision over private
HTTP(S), rejects redirects/missing or null booleans/mismatched identities, and
updates `has_active_case` under the Order lock using OR across all active cases.
Duplicate events/revisions replay safely; lower revisions cannot resurrect a
closed case. An unknown legacy barrier is never silently cleared. Operational
holds, lifecycle state, payment/refund and Inventory are not changed. Legacy Care
source fallback is disabled when this consumer is configured.

After three failed attempts (1/2/4-second backoff), encrypted replay material and
broker position are parked in SQL; no offset is acknowledged and this dedicated
consumer stops processing pending operator reconciliation/restart. This is a
durable failure obligation, not a claimed operational DLQ replay UI. Failure to
park also stops without acknowledgement. Auto-completion must stay disabled;
startup rejects this feature with ENABLE_AUTO_COMPLETE=true.

Only CLOSED/COMPLETED revisions release a hold. REJECTED remains active during
the explicit closure/appeal workflow. The later CARE-RETURN-018 checkpoint adds
rejected-case closure and its employee UI, but no completion/refund command.
Next: ratify and implement the synchronous admission/finalization handshake
before public create is enabled.

Remaining rollout gates: provision topic/ACLs, reconcile historical cases/legacy
barriers, real broker transport and failure/restart acceptance, lag/parked-stream
alerting, private TLS/configuration and full browser/E2E. Asynchronous holds alone
do not close the create-versus-completion race; do not enable customer intake or
auto-completion on the basis of these tests.

Verification: full Care and Order Go suites with isolated PostgreSQL PASS;
both services' vet/build PASS. A live HTTP
interoperability test uses real Care proof reads, actual outbox payloads and both
SQL repositories to verify open/replay/terminal release/stale replay. It bypasses
Kafka and uses a synthetic terminal fixture, not an implemented close/refund API.
Event JSON Schema valid/invalid fixtures and five OpenAPI lints PASS (40 existing
warnings). No broker/production/browser acceptance or deployment is claimed.

### Order return-context backend MVP checkpoint - 2026-11-30

Added the real internal Order provider behind default-off
`ORDER_CARE_RETURN_CONTEXT_ENABLED` and a dedicated >=32-byte credential.
The provider reads the authenticated/decrypted core root and payment guards in
one repeatable-read transaction, verifies the Payment allocation/receipt link,
and projects original hash-checked encrypted packing measurements. Human-readable
pickup names and explicitly configured warehouse destinations are mandatory.
The owning Identity principal is returned, never the Profile customer UUID.

Scope accepted in CARE-RETURN-016: D2C CUSTOMER VIETQR, delivered within 48 hours,
no discounts, holds, active cases, prior refund or reconciliation. Merchandise
unit prices alone form ceilings; shipping is excluded. Care now rejects unknown
versions, non-D2C/non-delivered/stale/over-48-hour contexts; provider 409 maps to
business ineligibility rather than infrastructure failure. Original upload,
Ticket and existing Return list/detail/supplement APIs are unchanged.

The Order provider and actual Care HTTP client/intake validator have an opt-in
live HTTP interoperability test backed by isolated PostgreSQL and synthetic
encrypted Order/payment/packing fixtures. It covers both the Care intake validator
and real Care PostgreSQL persistence in a separate disposable schema, including
replay, foreign ownership and quantity limits. It is not an end-to-end deployed
Order/Care/Shipping flow and never calls a bank or carrier.
Completed cases and closed approved lines now retain their consumed quantities;
closed rejected lines without approval do not consume an item forever. This is a
quantity-ledger guard, not implementation of completion/inspection/refund events.
As with the existing active-case guard, terminal approved lines conservatively
retain requested quantities; releasing unapproved units after a partial decision
requires a separately ratified quantity-ledger policy, not an implicit release.

Still gated: public create UI/relay, Order case-open/close holds and versioned
events, historical reconciliation, discounted/COD refund allocation, warehouse
configuration on deployment and browser/full-stack acceptance. This read does
not reserve a return, change Order state, execute money movement or make the full
return workflow release-ready.

Verification: Order full Go suite with isolated PostgreSQL PASS; focused repeat
of the live Order/Care interoperability test PASS. Care full PostgreSQL suite
PASS. Both services' vet/build PASS. Four shared OpenAPI files lint PASS with
40 pre-existing warnings. No migration, live DB change, deployment or browser
acceptance was performed for this checkpoint.

### Active immutable completion checkpoint - 2026-11-30

Migration 000006 registers each candidate before storage effects. Media.Complete
uses byte-derived verification, scans the exact isolated candidate and atomically
publishes object key, digest, READY/CLEAN and scan audit under the media row lock.
The metadata-only MarkReady path was removed. A losing completion or replay reads
the committed winner. Failed/uncertain writes are never speculatively deleted.
Publication is bounded by the original upload deadline, file expiry and a
three-minute attempt lease; capture/scan/publication have a two-minute budget.

Cleanup abandons expired attempts under the same candidate row lock used by
publication. It only deletes exact tracked, unreferenced candidate keys and source
uploads after the original capability deadline plus one hour. Deletion tombstones
are retained and swept hourly, including after successful deletion, to cover
delayed storage writes. Published candidate keys are not candidate-cleanup targets;
ordinary orphan cleanup still owns unreferenced READY file expiry.

Existing READY/ATTACHED evidence is deliberately not rewritten or reverified.
Legacy reconciliation, real scanning, private-bucket deployment policy and browser
acceptance remain release gates. CLEAN with the development no-op scanner is not
malware evidence; the production prohibition is unchanged.

Verification: full Care suite with disposable PostgreSQL 16 and private SeaweedFS
4.48 PASS; go vet/build PASS. Regression coverage includes actual completion and
source overwrite isolation, exact candidate scanning, scan failure, concurrent
publication/replay, expiry/delete guards, atomic audit rollback, retryable cleanup,
late-write tombstones, reference preservation and guarded schema downgrade.
Five OpenAPI specifications lint PASS (40 pre-existing shared-contract warnings).
No authenticated browser E2E, production deployment or real malware scan is claimed.

The following primitive checkpoint describes the earlier, now superseded inactive
stage; active completion is described above.

### Verified-object storage primitive checkpoint - 2026-11-30

Implemented `S3.VerifyAndSnapshot` as a deliberately inactive storage primitive.
It compares source size, conditionally reads the observed ETag, captures at most
the declared size plus one byte into temporary storage, sniffs MIME from bytes,
computes actual SHA-256 and compares an optional declared checksum. It ignores
user checksum/MIME metadata as proof. Only the captured bytes are written to a
fresh `care/verified-candidates/` UUID key, with an If-None-Match write precondition.
PresignUpload rejects that reserved namespace, including normalized dot paths.
Source upload capabilities cannot address the new key. Temporary captures are
closed/deleted after success or failure. MIME sniffing is not deep format
validation or a malware scan; the result is not a READY/CLEAN record.

**Not activated in Media.Complete or private access.** Current API behavior,
database references and existing evidence remain unchanged. Before activation,
persist candidate identity before storage effects, scan the exact candidate,
atomically publish its reference/verification result, handle concurrent completion
and lost acknowledgements, and clean abandoned candidates/staging objects without
deleting a referenced object or guessing the result of an uncertain commit. A
legacy-file verification/migration policy is also required; do not silently mark
old files verified. No production/noop guard is relaxed by this storage work.

The opt-in real S3 test uses a disposable loopback SeaweedFS 4.48 instance with
test-only credentials, creates one random bucket and deletes only that bucket's
test data. It proves direct PUT, actual-byte digest, private signed GET, anonymous
read denial, source overwrite isolation, reserved-prefix rejection and provider
write-once preconditions. Fake-provider regressions cover metadata forgery,
incorrect MIME/checksum/size, changed ETag, truncated reads and safe write errors.

Verification: full Care Go suite with disposable PostgreSQL and real SeaweedFS
PASS, go vet/build PASS. A focused repeat also verifies forged MIME metadata does
not override the byte-derived type. No REST contract, frontend or schema change;
no real scanner, authenticated browser acceptance or active completion-path fix
is claimed by this checkpoint.

### Confirmed next Media work - 2026-11-30

The project owner confirmed retaining the internal Care Media Module for the
current delivery (`CARE-MEDIA-012`). Do not redirect Care to the shared Media
Service merely to replace the no-op scanner. Shared integration remains a later,
owner-ratified contract/migration decision (`CARE-MEDIA-013`).

Implementation sequence (step 1 now implemented for new completions):

1. Design and implement authoritative content verification from actual bytes and
   immutable finalization, so an outstanding upload capability cannot overwrite
   content after verification/scanning.
2. Integrate a real malware scanner against those same finalized bytes. Keep
   pending, failed, infected and unavailable outcomes closed to attachment/new
   access issuance; preserve the existing production no-op prohibition.
3. Verify with isolated private object storage, PostgreSQL and failure/replay/race
   cases; then exercise real browser upload/download, expiry and permissions.
4. Reassess shared Media Service integration only when its owner accepts the
   required security/lifecycle contract and an existing-file migration strategy.

This records direction only. It does not implement a scanner, prove current object
immutability, enable production, change retention or move existing evidence.

### Order return-context credential-boundary checkpoint - 2026-11-30

The proposed Order adapter now clones injected clients, removes inherited cookie
jars and unconditionally refuses 301/302/303/307/308 redirects. The complete HTTP
operation, including response reads, is capped at three seconds unless the caller
already specifies a shorter timeout. Caller-owned client configuration remains
unchanged. Origin-only configuration and a single non-control, non-dot Order ID
segment prevent accidental route-prefix composition or path traversal. Successful
responses must have application/json content type, fit the 1 MiB bound and identify
the requested Order. Provider bodies/Location/token/cookie details never appear in
adapter errors; 404 remains a masked not-found, other dependency failures fail closed.

This is Care-side security/resilience work, not implementation of the Order provider
or acceptance of the proposed HTTP contract. Order return context, Inventory
inspection/disposition, refund command/result ownership, staff reassignment targets
and Notification delivery are still gated on their ratified peer contracts. No
new REST endpoint, migration, permission, feature flag or live external effect.

Verification: focused Order adapter tests PASS, including all five redirect status
codes, inherited-cookie suppression/client immutability, timeout and body-stall
behavior, cancellation, route/response guards and error redaction. Full Care suite
with disposable PostgreSQL, go vet and go build PASS. No real Order call, browser
E2E or external financial effect is claimed.

### Case-bound employee Return evidence checkpoint - 2026-11-30

Implemented native Care, Identity and Web GET evidence-access routes and employee
workspace controls. Requires RETURN_CASE_VIEW plus separate RETURN_EVIDENCE_VIEW,
with exact GLOBAL enforcement in Identity/Care. Care verifies return_evidence,
RETURN_CASE media reference, customer ownership, purpose, ATTACHED and CLEAN state
under row locks, commits metadata-only authorization audit, then rechecks media
before signing. Audit failure never reaches the object storage signer. Initial and
supplemental evidence use the same immutable association. No Care schema migration.

Additive Identity V35 seeds scoped evidence permission to active ADMIN bundles;
V34 and earlier migrations are unchanged. PermissionSync/session refresh is needed.
Existing default-off parent/staff/Web Return gates remain unchanged. No direct
customer impersonation, arbitrary owner/object-key/URL API or finance action.

Web requests on click only, retains signed links only in component memory, verifies
file/URL/expiry, expires links and opens with no-referrer/noopener/noreferrer.
Private URL capability persists until storage expiry after issuance; revocation
only prevents new links. Real browser/private storage/scanner acceptance remains
open; no deployment, real signing credentials or live database writes were used.

Verification: full Care PostgreSQL suite/vet/build PASS, including initial and
supplemental evidence, same-owner cross-case denial, missing reference, wrong
owner/purpose/attachment/scan, audit failure before signing and provider-error
redaction. Full Identity suite PASS (141 tests, one external integration skip),
including repeatable V35 seed and exact GLOBAL evidence relay. Full Web suite
PASS (76 files / 318 tests), typecheck and targeted lint PASS, including safe URL
handling and on-demand initial rendering. All four shared contracts and native
Care spec lint PASS (40 existing warnings across shared contracts). Real signed
storage downloads and authenticated browser E2E were not exercised.

### Employee Return Web workspace checkpoint - 2026-11-30

Added separate `/admin/care/returns` list/detail/review/decision workspace and
`/api/admin/care-returns/cases*` BFF. The server-side Web flag
`ADMIN_CARE_RETURNS_ENABLED` defaults false and hides navigation independently
of existing Identity gates. Existing OIDC/identity-bff credentials and employee
session projection are reused; new atomic action permissions are retained by the
projection without deriving grants from ADMIN. Identity/Care remain authoritative
for active identity and exact GLOBAL scope.

Native statuses and DTOs are preserved; legacy Order Return pages/API are untouched.
Review uses expected revision and a nonblank note. Decisions include every case
line, captured quantity/money ceilings, integer minor units, positive approved
total, explicit confirmation and separate positive-waiver permission. Full rejection
requires no waiver. Unknown fields/routes/queries, unsafe numeric values and spoofed
identity headers are rejected or never forwarded. Upstream errors are redacted,
requests/responses bounded, redirects rejected and replies no-store.

Uncertain writes retain the original key/body in memory and lock editing/navigation
until identical retry resolves. Conflict/validation requires detail reload. Private
evidence viewing, browser acceptance with real Identity/Care/Shipping, Order intake,
inspection and refund execution remain open tasks; no deployment or live writes.

Verification: full Web suite PASS (75 files / 313 tests), route/type generation
and TypeScript check PASS, targeted ESLint PASS. New tests cover both existing
authentication modes, action/waiver affordances, bounded relay/privacy/errors,
decision ceilings/full rejection, exact retry identity and initial/read-only UI
rendering. All four shared OpenAPI contracts lint PASS with the existing 40
warnings. No authenticated browser E2E or real provider acceptance is claimed.

### Employee Return Identity relay checkpoint - 2026-11-30

Implemented native employee list/detail/actions relay on a separate default-off
Identity prefix `/api/v1/admin/care-returns-api`. Requires an active EMPLOYEE
principal rechecked against IAM, exact VIEW#GLOBAL for the returned review context,
and REVIEW/DECIDE#GLOBAL according to the strict action body. Positive approval
without returned goods additionally requires REFUND_WITHOUT_RETURN#GLOBAL.
No arbitrary paths, query/body fields, browser identity headers or private media
access are forwarded. The validated employee bearer is used; Care retains its
own JWT checks and transactional decision/idempotency/ceiling validation.

Additive V34 seeds four permissions, grants VIEW/REVIEW/DECIDE only to active
ADMIN bundles and leaves the waiver permission unassigned. V34 was checked
against local Shipping/Promotion/Procurement migration allocations, not against
unfetched remote branches. PermissionSync plus session refresh is required after
seed. Existing Ticket/customer relay flags and legacy Order Return UI are unchanged.

The shared admin draft contract and state matrix describe the backend relay,
including recovery after a committed decision but failed reverse-shipment call.
Staff Return Web BFF/UI, case-bound private evidence access, real browser/OIDC
acceptance and Order/provider release gates remain open. No refund execution,
deployment, live IAM mutation or money movement is included in this checkpoint.

The native Care action handler also normalizes the action once before both normal
and waiver permission checks. Regression tests reject DECIDE casing/whitespace
variants without waiver permission before reaching any business write.

Verification: full Identity suite on Java 21/disposable PostgreSQL PASS (139
tests, one external integration skip), including repeatable permission seeds,
relay allowlists/grants/privacy/redirects and cookie Origin/session regressions.
Full Care suite against disposable PostgreSQL, go vet and go build PASS; the
optional real Shipping-provider test was not rerun in this checkpoint. All four
shared OpenAPI contracts lint PASS with the existing 40 warnings. No Web source
was changed and no real-browser acceptance is claimed.

### Customer Return relay/UI checkpoint - 2026-11-30

Implemented a separately gated Identity customer relay and Web `/care/returns`
list/detail/supplement workspace for existing Care cases. Identity resolves the
active CUSTOMER principal from IAM and forwards only trusted internal identity;
Web supports existing OIDC/identity-bff login. Exact allowlists exclude Return
creation, staff mutations, Order eligibility and refunds. RETURN_EVIDENCE upload,
completion and owner access reuse Care media checks; Ticket upload purpose and
legacy Order Return pages/API remain unchanged. No IAM migration is introduced.

Flags default false: IDENTITY_CARE_RETURNS_ENABLED and CARE_RETURNS_ENABLED, in
addition to the existing IDENTITY_CARE_API_ENABLED. UI handles loading/empty/error/
auth states, binds supplements to revision, preserves retry keys/drafts and attaches
only verified image file IDs. Shared draft contract and customer state matrix
describe the relay and its separate service URLs. Browser/real object-storage
acceptance, staff Return UI and full Order integration remain open release gates.

Verification: full Identity suite with Java 21/disposable PostgreSQL PASS (129
tests, two external integration skips); full Web suite, typecheck and targeted
lint PASS, plus relay/form/initial-render regressions. All four shared OpenAPI
contracts lint successfully with the existing warnings. No deployment, IAM seed,
production object storage or authenticated browser acceptance is claimed.

### Real Shipping reverse-pickup compatibility checkpoint - 2026-11-30

Verified Care's real HTTP adapter against the Shipping server built from detached
`feat/shipping-service` commit `da19709f3437a1cb38bd76ef67c4cb744daa8060`, using
separate disposable Care/Shipping PostgreSQL databases and carrier FAKE only.
The test drops one successful response after Shipping commits, proves Care retains
the immutable approval without a reference, then retries the original action and
binds exactly the original provider shipment. A further replay makes no provider
call. Authenticated provider GET confirms identity, revision, addresses, parcel,
COD=0 and SHOP fee payer; wrong service token is denied. No refund is created.

Shipping client now clones injected HTTP clients, rejects every redirect and bounds
requests to five seconds. Regression cases cover 301/302/307/308 without forwarding
the internal credential or body and without mutating caller configuration.

This is local provider compatibility, not deployment acceptance or the complete
Order-to-return flow: Order is a fixture, not a real return-context provider. No GHN,
INTERNAL delivery, stock disposition or financial effect is exercised. Kafka
publication/consumption is deliberately not part of this test. The Shipping
checkout was not merged into Care; its endpoint still depends on that branch landing.

### Return requested-information checkpoint - 2026-11-30

Implemented native Care `POST /api/v1/returns/{caseID}/supplements` for the
registered case owner. Requires `NEEDS_INFORMATION`, expected revision and an
idempotency key. Appends the customer's message and immutable file IDs, attaches
only owned/READY/CLEAN/unexpired RETURN_EVIDENCE (six evidence files per case),
then resumes REVIEWING in one serializable transaction with history and
metadata-only audit. Same-key replay preserves the original supplement even after
the state advances. No quantity, money, decision or Order snapshot mutation.
Migration 000005 is additive with a down file; historical migrations are unchanged.
Native customer/staff DTOs expose supplement history. Identity Return relay/UI,
Order/Shipping provider acceptance and authenticated browser E2E remain separate
release gates; this is not a completed Return/Refund feature.

Verified with PostgreSQL 16: native HTTP authentication, ownership masking,
unknown-field rejection, create/replay/conflicting payload, transactional evidence
rollback, invalid purpose/scan/status/expiry, stale revisions/wrong states,
concurrent submissions and the six-file ceiling. Full Care test suite (including
migration up/down), vet, build and all four shared OpenAPI lints pass (existing
lint warnings remain).

### Return persistence and recovery checkpoint - 2026-11-30

PostgreSQL integration coverage now verifies atomic evidence attachment/rollback,
owner isolation, create replay and changed-payload conflicts, concurrent same-key
replay and competing quantity requests, committed immutable decisions before
Shipping calls, same-key recovery after Shipping failure, and idempotent/conflicting
reverse-shipment attachment. No refund obligation is created by this slice.

Return repository transactions retry only PostgreSQL-confirmed serialization or
deadlock aborts, with a three-attempt bound; exhausted contention becomes a domain
conflict. External Shipping calls and uncertain commit failures are not retried by
that loop. Attaching a shipment requires a decision with `return_required=true` and
a nonblank bounded reference. Reverse-reference read errors are no longer ignored.

Verification: full Care Go suite with disposable PostgreSQL 16, vet and build PASS;
all five Return integration cases also passed five consecutive runs.
Order return-context and Shipping reverse-pickup provider acceptance/E2E remain
open: those provider endpoints are absent from the current Care branch. This
checkpoint does not enable refunds, inspection, or live carrier operations.

### Registered Ticket MVP implementation checkpoint — 2026-11-30

Implemented: registered customer live queue/create/detail/reply pages, direct
upload/complete/file references, ticket-bound staff attachment access, employee
queue/claim/note/reply/transition forms, Identity customer and employee relays,
V33 permission seed and exact GLOBAL staff grants. Dedicated Order ownership proof
uses immutable Identity principal ID, not Profile customer ID. Customer reply
activity, pause/resume/reopen SLA, revision, audit/history and outbox are atomic.

Verified locally: Care Go suite with PostgreSQL and vet, full Identity suite with
Java 21/PostgreSQL (live Keycloak provisioning remains skipped), Order transport
suite with PostgreSQL, full Web unit suite/typecheck/targeted lint and four shared
OpenAPI contracts. Server rendering of three customer pages returns HTTP 200.

Not acceptance-complete: browser automation was stopped because the browser URL
could not be established safely. Authenticated browser/E2E, real object-storage
CORS/upload/download and deployment/Keycloak acceptance remain unverified. A real
malware scanner is still required before production; do not weaken the existing
no-op-scanner production guard. Reassignment, external email/push, guest support,
follow-up linking and Return/Refund/Review are not part of this Ticket slice.

Earlier unchecked items below retain their broader phase scope; this checkpoint
does not declare those external capabilities complete.

Every implementation pull request should:

- name one or more work-item IDs from this file;
- name affected decision IDs;
- update the checklist and traceability when scope changes;
- include tests for the listed acceptance criteria;
- avoid declaring a phase complete while a required contract gate is open.

Checked items have implementation evidence in the branch. Unchecked items remain planned or require an external contract/verification gate.

### Current implementation checkpoint - 2026-10-11

Implemented in the first vertical slice:

- Care-specific OpenAPI for Media and registered-customer Ticket MVP;
- runnable Go service skeleton with PostgreSQL, Kafka outbox, S3-compatible object storage, Prometheus, and OpenTelemetry wiring;
- initial platform/media/ticket migration and rollback file;
- internal Media Module with direct upload, verification, scanner port, access URL, and ownership/purpose checks;
- customer ticket create/list/detail/message APIs with transactional attachment and outbox writes;
- staff queue/detail, self-claim, internal-note, in-app public-reply, and state-transition APIs with permission enforcement, queue filters, cursor pagination, optimistic concurrency, idempotency, separated data, SLA updates, histories, metadata-only outbox where appropriate, and audit;
- duplicate-safe near-breach and breached SLA workers with configurable polling/window and metadata-only outbox events;
- immutable upload-session expiry and retry-safe orphan-media cleanup;
- Return schema/domain foundation with separate case, immutable line-level decision,
  returned-goods, and refund-obligation lifecycles;
- Care return intake and staff decision API are implemented behind the proposed Order
  return-context contract; the Order provider and Shipping HTTP adapters have mock-based
  tests only. Provider acceptance, PostgreSQL runtime verification, and cross-service E2E
  remain release gates. Care does not execute or publish a refund command.
- unit tests, isolated-schema PostgreSQL migration/repository integration tests, `go vet`, build, JSON schema parse, and OpenAPI lint.

Local Compose verification now covers PostgreSQL, Kafka topic initialization, SeaweedFS S3 compatibility, migration startup, service readiness, direct upload and orphan cleanup, staff queue/detail authorization and audit, concurrent self-claim, internal-note isolation, staff in-app public reply, the ticket state machine, and SLA alert polling. Media cleanup verification proves an expired READY orphan becomes `DELETED`, its object returns `404`, API access returns `409`, attached media remains accessible, and replay/complete cannot extend the original upload deadline. Self-claim proves one `200`/one `409` for competing agents, replay safety across different request IDs, and exactly one assignment, claim audit, assigned event, and idempotency result. Internal-note verification proves `403` without permission, `201` then `200` on replay, `409` for a changed payload, no customer DTO leakage, metadata-only audit, and no note event in outbox. Staff reply verification covers permission and assigned-owner scope, idempotent replay, customer visibility, first-response completion, and content-free audit/outbox metadata. Transition verification covers permission and assigned-staff scope, invalid edges, replay and changed-payload conflicts, `WAITING_CUSTOMER` pause/resume, resolve/reopen/close, seven atomic audit/outbox/idempotency records, and successful publication of all seven Kafka events. SLA verification proves one near-breach and one breached event, publication through Kafka, metadata-only payloads, no duplicates across repeated polls, and exclusion of paused, completed, resolved, and closed milestones. The host race test remains unavailable because its installed C compiler lacks 64-bit race support; normal unit tests, vet, and build pass.

## 2. Contract and documentation gate

### `CARE-000` - Ratify the baseline

- [ ] Review `CARE-ADR-001` through `CARE-ADR-010`.
- [ ] Obtain product confirmation for configurable policy defaults.
- [ ] Obtain cross-team confirmation for all `PROPOSED` ownership decisions.
- [ ] Mark superseded MongoDB references or link them to `CARE-ADR-002`.
- [ ] Confirm API base path and port `8006` with Gateway/deployment owners.

Exit criteria:

- No implementation-critical ownership question is represented only in chat.
- Every unresolved cross-service item has an owner and target date.

### `CARE-001` - Normalize public contracts

- [x] Create a Care OpenAPI source of truth rather than implementing directly from the legacy monolithic section.
- [x] Replace `evidence_media_urls` with `evidence_file_ids` when Return endpoints are added; the new Media/Ticket contract already establishes the `file_id` direction. Native Care intake stores `evidence_file_ids` and mints access URLs on read; web BFF/form and mobile now send file IDs (issue #200).
- [ ] Replace review `media_urls` with `media_file_ids`.
- [x] Add media upload-session and access endpoints.
- [x] Add `Idempotency-Key` to implemented retryable create/action operations.
- [x] Standardize error envelope, pagination, request ID, and conflict responses for the implemented contract.
- [ ] Align stable/draft frontend contracts with backend OpenAPI.

Exit criteria:

- OpenAPI lints successfully.
- Contract examples contain no arbitrary private evidence URL input.
- Customer and admin operations have explicit authentication and permission requirements.

### `CARE-002` - Ratify internal contracts

- [ ] Add or extend Order Protobuf for Care order context, ownership, return eligibility, and review eligibility.
- [ ] Confirm trusted identity propagation for Fulfillment `GetPackingVideoUrl`.
- [ ] Version `ReturnTicketApprovedEvent` with line-level and money data.
- [ ] Define returned-goods inspection request/result schemas and their owners.
- [ ] Define refund requested/processed/failed schemas and the canonical publisher.
- [ ] Define notification intents/events required by ticket and return workflows.
- [ ] Validate all event schemas and backward-compatibility rules.

Exit criteria:

- Provider teams accept request/response/event ownership.
- Care has consumer contract tests or fixtures for every dependency.

## 3. Foundation phase

### `CARE-100` - Service skeleton

- [x] Create `services/care-service` Go module using the repository's service conventions.
- [x] Add `cmd/server`, config, domain/application/infrastructure boundaries, and graceful shutdown.
- [x] Add Dockerfile, `.dockerignore`, local environment example, Make targets, and README.
- [x] Expose `/health/live`, `/health/ready`, and `/metrics`.

### `CARE-110` - PostgreSQL and migrations

- [x] Create private `care_db` configuration.
- [x] Add versioned service-owned migrations and rollback file; the production migration job remains deployment work.
- [x] Add platform tables: idempotency, inbox, outbox, audit.
- [x] Keep pgx inside the PostgreSQL adapter and out of domain/use-case ports.
- [x] Add an advisory-locked, checksum-validating up-migration runner for deployment jobs.
- [x] Test clean migration and rollback on an isolated PostgreSQL schema.
- [ ] Test migration from a populated previous production version when such a version exists.

### `CARE-120` - Request security and API conventions

- [x] Parse trusted gateway identity context after validating the server-side internal token.
- [x] Implement permission middleware plus customer resource ownership checks for implemented routes.
- [x] Add request ID middleware.
- [x] Propagate a distinct correlation ID across HTTP, audit, outbox, and CloudEvents.
- [x] Add standard error envelope and stable error codes.
- [x] Add body-size limits, timeouts, panic recovery, and safe logging.
- [x] Implement transactional idempotency request hashing and resource-response replay.

### `CARE-130` - Kafka reliability

- [x] Implement transactional outbox writer in business transactions.
- [x] Implement outbox publisher with exponential retry and lag observability.
- [ ] Implement inbox deduplication and consumer transaction boundary.
- [ ] Define DLQ naming, retry bounds, and replay safeguards.
- [x] Propagate HTTP trace context and correlation ID through transactional outbox CloudEvents.

### `CARE-140` - Observability

- [x] Structured Zerolog fields without request/response bodies, tokens, signed URLs, or evidence data.
- [x] Prometheus HTTP, PostgreSQL pool, outbox, SLA worker, and media lifecycle/cleanup metrics.
- [ ] Add Kafka consumer-lag and Return/Review business metrics when those capabilities exist.
- [ ] OpenTelemetry traces for HTTP, pgx, gRPC, Kafka, and storage calls.
- [x] Readiness checks for PostgreSQL and object storage without turning liveness into a dependency check.

Foundation definition of done:

- Unit tests, race test, lint, build, migration integration test, and container smoke test pass.
- Duplicate idempotency keys and Kafka redelivery cause no duplicate side effects.
- Logs and traces do not expose tokens, signed URLs, bank data, or evidence contents.

## 4. Internal Media Module phase

### `CARE-200` - Media persistence and policy

- [x] Add `media_files`, `media_references`, and scan-result migrations.
- [x] Model purpose, state, owner, provider locator, size, MIME, checksum, retention, and optimistic version.
- [x] Implement purpose- and MIME-specific limits from `CARE-MEDIA-*` decisions.
- [x] Prevent mutation of provider locator/checksum through the application repository after attachment.

### `CARE-210` - S3-compatible storage adapter

- [x] Define application-owned storage interface.
- [x] Implement S3-compatible presigned upload and download with separate internal and public endpoints.
- [x] Use non-guessable object keys independent of original file name.
- [x] Enforce required private bucket configuration and startup validation.
- [ ] Add Testcontainers S3-compatible storage integration tests.
- [x] Add opt-in real SeaweedFS tests for the inactive verified-snapshot storage primitive, using a disposable loopback provider and per-test bucket cleanup; business completion/publication is not yet integrated.

### `CARE-220` - Upload and access API

- [x] Create upload session with `file_id` and expiry.
- [x] Complete upload by storage HEAD/stat verification.
- [x] Detect/verify MIME, size, and checksum metadata.
- [x] Wire actual-byte verification and immutable candidate publication into new completion, with durable tracking, exact-key configured scanning, concurrent retry recovery and safe orphan cleanup; real scanner and legacy evidence acceptance remain separate gates.
- [x] Integrate scanner port and fail configuration closed when production uses the no-op scanner.
- [x] Issue short-lived access URL only after resource authorization.
- [x] Reject cross-owner, wrong-purpose, non-ready, scan-failed/infected, expired, and deleted files from attachment/access paths.

### `CARE-230` - Media workers

- [ ] Scan uploaded files asynchronously where required.
- [x] Expire upload sessions without allowing idempotent replay to extend the original deadline.
- [x] Delete never-attached orphan objects after policy TTL with retry-safe tombstones.
- [ ] Preserve attached evidence until retention/legal-hold policy allows deletion.
- [x] Emit metrics for media lifecycle/scan status and cleanup success/failure.

Media definition of done:

- Binary never passes through a Care business endpoint.
- A business aggregate can attach only a ready, clean, same-owner, correct-purpose `file_id`.
- Signed access URLs expire and are never stored or fully logged.

## 5. Ticket delivery

### `CARE-300` - Registered-customer Ticket MVP

- [x] Add ticket, message, status history, SLA milestone, internal-note, assignment, and attachment schemas.
- [x] Implement create ticket with idempotency.
- [x] Implement customer's list/detail views with ownership checks.
- [x] Implement public customer message flow.
- [x] Attach only ready, clean, same-owner `TICKET_ATTACHMENT` file IDs.
- [x] Publish `TicketCreated` and customer-message events through outbox; later transitions must add their own event schema.

MVP acceptance scenarios:

- Same idempotency key and same request returns the same ticket.
- Same key and different request returns conflict.
- Customer A cannot read or attach media to Customer B's ticket.
- Customer DTO never includes internal notes.
- An unverified order reference is rejected without leaking whether another customer's order exists.

### `CARE-310` - Agent queue and assignment

- [x] Add assignments, internal notes, priority/category, and optimistic version to the data model.
- [x] Implement permission-protected queue filters and cursor pagination.
- [x] Implement staff detail with public messages and internal notes returned in separate collections.
- [x] Audit staff access to complete ticket context.
- [x] Implement idempotent self-claim with `expected_version`, assignment/status history, audit, and outbox writes.
- [x] Implement idempotent internal-note writes with a distinct permission and metadata-only audit.
- [x] Implement assigned-agent in-app public replies with first-response SLA completion and metadata-only audit/outbox.
- [ ] Integrate external email/push delivery and retry after the Notification Service contract is ratified.
- [ ] Implement assignment/reassignment to another staff member or queue after target contracts are ratified.
- [x] Implement allowed state transitions, assigned-staff scope, optimistic concurrency, and reason requirements.
- [ ] Audit assignment, priority, and transition mutations.

### `CARE-320` - SLA

- [x] Store and complete first-response and resolution milestones independently.
- [x] Implement resolution-SLA pause/resume rules from `CARE-TICKET-005` as part of state transitions.
- [x] Add near-breach and breached workers without duplicate alerts.
- [ ] Delegate customer/staff alert delivery to Notification.
- [x] Preserve milestone and breach history after resolution/closure.

Ticket phase exit criteria:

- `US-CS-01` is production-ready after `CARE-300`.
- `US-CS-02` through `US-CS-05` are not marked complete until `CARE-310/320` and dependent contracts pass.
- Guest and AI requirements remain explicitly deferred, not partially exposed.

## 6. Return and refund delivery

Contract gate: do not start externally integrated refund execution before `CARE-RETURN-012` and `CARE-RETURN-013` are ratified.

### `CARE-400` - Return case intake

- [x] Add case, lines, evidence references, immutable decision scope, status history, returned-goods projection, and refund-obligation schemas.
- [x] Implement the Order return-context client port and reject unknown owner/line/eligibility data; the provider route and wire format are still proposed, not provider-accepted.
- [x] Enforce one non-conflicting active return quantity per order line under a transaction advisory lock.
- [x] Create return with `evidence_file_ids`, same-owner/clean/purpose checks, and idempotency.
- [x] Store a timestamped minimum Order snapshot including pickup/parcel context needed for a reverse pickup.
- [x] Implement native customer create/list/detail and owner-bound supplements; default-off browser relay/UI covers existing-case list/detail/supplements/evidence only. Browser creation remains gated on real Order context.
- [x] Run PostgreSQL integration tests for case create/replay, evidence attachment, quantity race, and decision/Shipping reference persistence; Shipping HTTP remains a test double, not provider acceptance.

### `CARE-410` - Review and decision workflow

- [x] Implement `NEEDS_INFORMATION` and `REVIEWING` transitions with expected revision and idempotency.
- [x] Enforce `RETURN_CASE_DECIDE`; refund-without-return additionally requires `RETURN_CASE_REFUND_WITHOUT_RETURN`.
- [x] Store immutable decision scope, reasons, quantities, amount, currency, source snapshot, and return-required flag.
- [ ] Implement packing-video access through Fulfillment and audit it.
- [ ] Publish versioned decision event via outbox.
- [x] Request an idempotent fake-carrier reverse pickup only after approval; isolated real Shipping HTTP verification (FAKE, commit da19709f) covers lost acknowledgement/replay. Live deployment and complete Order/provider E2E remain pending.

### `CARE-420` - Returned goods

- [x] Track reverse-shipment reference without owning shipment state; attachment/replay/conflict and no-return-required guards are verified with PostgreSQL. Live provider integration remains open.
- [ ] Request/consume inspection according to ratified ownership.
- [ ] Deduplicate inspection events.
- [ ] Project Inventory disposition; never directly restock.
- [ ] Keep `return case`, `returned goods`, and `refund obligation` states independent.

### `CARE-430` - Refund projection

- [ ] Create one refund obligation per approved decision scope.
- [ ] Enforce amount not exceeding the latest authoritative ceiling and reservation rule.
- [ ] Publish refund request/approved event according to the ratified saga.
- [ ] Consume success/failure idempotently.
- [ ] Mark Care refund projection successful only after canonical result.
- [ ] Support controlled retry without a second financial obligation.
- [ ] Reconcile pending/failed obligations and expose operational metrics.

Return definition of done:

- Partial quantities and partial amounts are traceable by order line.
- Approval never implies goods received or refund completed.
- Goods received never implies stock sellable.
- Redelivery/concurrency tests demonstrate no duplicate case, decision, inspection, or refund obligation.
- All financial actions have actor, reason, before/after state, event ID, and correlation ID.

## 7. Review delivery - Phase 2

### `CARE-500` - Verified review

- [ ] Consume/query authoritative review eligibility.
- [ ] Enforce one review per customer/order line and rating 1-5.
- [ ] Create public privacy-safe DTOs.
- [ ] Implement edit window and immutable versions.
- [ ] Attach only clean `REVIEW_MEDIA` file IDs.

### `CARE-510` - Moderation and reply

- [ ] Hide/restore review or individual media with reason and permission.
- [ ] Use optimistic version for moderation.
- [ ] Add one versioned official reply.
- [ ] Add negative-review queue without automatic ticket creation.
- [ ] Allow idempotent creation of a linked ticket by authorized staff.

### `CARE-520` - Rating aggregate

- [ ] Maintain published-only sum/count/distribution by product and SKU.
- [ ] Update on create/edit/hide/restore without double counting.
- [ ] Provide a rebuild job from review source records.
- [ ] Publish review events for Catalog/Analytics through outbox.

Review definition of done:

- Verified status cannot be forged by request payload.
- Hidden content does not affect public ratings.
- Aggregate rebuild equals incremental aggregate.
- Public response contains no order/contact/private customer data.

## 8. Hardening and operations

### `CARE-600` - Security and resilience

- [x] Threat model IDOR, SSRF, malicious upload, presigned URL leakage, event forgery, replay, privilege escalation, internal-note leakage, schema rollout, and dependency failure.
- [x] Add a bounded per-actor token-bucket safeguard inside Care, excluding health/metrics and emitting `429`, `Retry-After`, and a rejection metric.
- [ ] Configure the distributed/public-edge rate limit at Gateway; the in-process limit is per replica and cannot replace it.
- [ ] Add timeouts, bounded retries, and circuit-breaking policy for gRPC/storage calls.
- [ ] Add database backup/restore verification and migration rollback procedure.
- [ ] Verify production scanner and private-bucket policies.

### `CARE-610` - Deployment

- [x] Add local Compose dependencies for PostgreSQL, Kafka, and SeaweedFS S3-compatible storage. Observability backends remain deployment work.
- [x] Add a staging Kubernetes baseline with Deployment, Service, ConfigMap/Secret references, probes, resources, HPA, and disruption policy.
- [x] Add a pre-rollout Kubernetes migration Job using the same application image.
- [ ] Add environment overlays, digest-pinned registry image, network policy, and Gateway/Ingress after deployment values are provided.
- [x] Add baseline dashboard and alerts for API errors/latency, PostgreSQL saturation, ticket backlog, SLA, outbox, and media cleanup.
- [ ] Add consumer-lag, production scanner, and refund pending/failure panels after those capabilities exist.

### `CARE-620` - Runbook

- [x] Document outbox backlog recovery.
- [ ] Document inbox/DLQ inspection and safe replay.
- [x] Document stuck upload/scan cleanup for implemented states; production scanner recovery remains open.
- [ ] Document refund reconciliation without re-execution.
- [ ] Document data export/redaction/deletion versus retention/legal hold.
- [x] Document dependency degradation behavior.
- [x] Document migration rollout/rollback safety and backup/restore verification criteria.

## 9. Requirement traceability

| Requirement | Planned work | Contract/data | Key verification |
| --- | --- | --- | --- |
| `US-CS-01`, `FR-CS-01~04` | `CARE-300` | Ticket OpenAPI; ticket/message/media tables | Idempotent create; ownership; safe order linking; no internal-note leak |
| `US-CS-02`, `FR-CS-05~06` | `CARE-310` | Admin queue/actions | Concurrent claim conflict; assignment audit |
| `US-CS-03`, `FR-CS-07~10` | `CARE-310` | Message/note separation; Notification contract | Public/internal isolation; outbound retry dedupe |
| `US-CS-04`, `FR-CS-11~14` | `CARE-002`, `CARE-310` | Order/Profile/Fulfillment clients | Timestamped snapshot; PII masking; packing-video scope audit |
| `US-CS-05`, `FR-CS-15~17` | `CARE-320` | SLA milestones; Notification event | Pause rules; one alert per milestone; history preserved |
| `US-CS-06`, `FR-CS-18~20` | Deferred Phase 2 | Inventory expiry projection | Care never changes stock or selling eligibility |
| `US-AI-02`, `US-AI-06` | Deferred | None in MVP | No AI endpoint/permission path exists |
| `US-RET-01`, `FR-RET-01~02` | Primarily Order; later Care escalation | Cancellation ownership contract | Care does not duplicate simple cancellation |
| `US-RET-02`, `FR-RET-03~04` | `CARE-400` | Order eligibility; return tables | Owner/window/line/quantity/active-case constraints |
| `US-RET-03`, `FR-RET-05~06` | `CARE-200~230`, `CARE-400` | Media session and evidence refs | Ready/clean/owner/purpose checks; immutable evidence |
| `US-RET-04`, `FR-RET-07~08` | `CARE-002`, `CARE-410` | Context clients; request-information API | Permission and minimum snapshot; no approval by support agent |
| `US-RET-05`, `FR-RET-09~11` | `CARE-410~420` | Versioned decision/inspection events | Manager-only decision; separate lifecycles; quarantine default |
| `US-RET-06`, `FR-RET-12~16`, `FR-RET-20~22` | `CARE-430` | Refund contract; obligation/history/outbox | Ceiling; original method; no duplicate execution; audit/reconcile |
| `US-RET-07`, `FR-RET-17~18` | `CARE-410` | Fulfillment gRPC | Exact order/package, permission, TTL, access audit |
| `US-REV-01`, `FR-REV-01~06` | `CARE-500` | Review eligibility; reviews/versions | Verified ownership; 1-5; uniqueness; edit window |
| `US-REV-02`, `FR-REV-07~08` | `CARE-200~230`, `CARE-500/510` | Review media refs | Upload limits; independent media moderation |
| `US-REV-03`, `FR-REV-09` | `CARE-500` | Public review DTO | Verified label; no transaction/PII leak |
| `US-REV-04`, `FR-REV-11~12` | `CARE-510` | Negative queue/link | Rating 1-2 queue; no accidental duplicate ticket |
| `US-REV-05`, `FR-REV-13~16` | `CARE-510` | Moderation/reply/version/audit | Permission; reason; optimistic conflict; history |
| `US-REV-06`, `FR-REV-10`, `FR-REV-17~19` | `CARE-520` | Rating aggregates/events | Published-only; rebuild consistency; zero versus no data |

## 10. Known contract conflicts to resolve

| Conflict | Current evidence | Required resolution |
| --- | --- | --- |
| MongoDB versus PostgreSQL | Older architecture says MongoDB. | `CARE-ADR-002` is the Care implementation baseline; update parent docs when approved. |
| Arbitrary media URL versus `file_id` | Legacy OpenAPI uses `media_urls`/`evidence_media_urls`; draft frontend contract uses file references. | Backend OpenAPI must adopt `file_id`; compatibility strategy must be explicit. |
| Review `DELIVERED` versus `COMPLETED` | Bounded-context and OpenAPI wording differ. | Order returns `review_eligible_at` and reason; Care does not infer raw status. |
| Return aggregate conflates goods/refund | Older state model uses `APPROVED -> RETURNED -> REFUNDED`. | Implement separate case, goods, and refund lifecycles. |
| Inspection publisher | HLD text and service table disagree. | Inventory should own inspection/disposition result; ratify event owner. |
| Refund owner/publisher | Requirements and HLD mention Payment, Order, and Finance differently. | Ratify `CARE-RETURN-012` before integrated refund release. |
| Return approved event detail | Existing schema has no lines/amounts. | Publish a new version; do not mutate v1 semantics silently. |
| Guest support | Requirement permits Guest; secure proof flow is undefined. | Registered-only MVP; design OTP/proof session before enabling Guest. |

## 11. Global Definition of Done

A feature is complete only when:

- requirement, decision, API/event contract, migration, code, and tests are traceable;
- authorization covers actor permission and resource ownership/scope;
- retry and concurrency behavior are tested;
- no cross-service database access exists;
- business write and outbox write are atomic;
- consumers are idempotent;
- metrics/logs/traces and stable error codes are present;
- PII, internal notes, evidence, tokens, and signed URLs are protected;
- migrations and rollback/forward-fix strategy are documented;
- OpenAPI/Protobuf/event schemas validate;
- unit, integration, contract, race, and smoke tests appropriate to the change pass;
- operational failure and replay procedures are documented when the feature introduces a worker or external dependency.

## 12. Suggested implementation order

```text
CARE-000 -> CARE-001/002
         -> CARE-100/110/120/130/140
         -> CARE-200/210/220/230
         -> CARE-300
         -> CARE-310/320
         -> CARE-400/410/420/430
         -> CARE-500/510/520
         -> CARE-600/610/620
```

External contract work can proceed in parallel with foundation work, but a feature cannot cross its contract gate until the owning teams ratify it.


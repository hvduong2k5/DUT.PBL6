# MS-06 Care Service

### Verified product reviews

Build the dedicated private adapter with `go build -o review-server ./cmd/reviews`.
Use an isolated PostgreSQL database. Run `review-server migrate` with its owner
connection in `DATABASE_URL`, then start `review-server` with a restricted role.
Migrations 17–19 require the matching binary. Do not apply them to the
shared Care ticket and returns database while older binaries use that ledger.
Keep the service internal on port 8037. Check `/readyz` after Catalog is reachable.

- Configure `ORDER_URL`, `ORDER_TOKEN` and `CATALOG_URL` for purchase proof and
  public product visibility. Order must expose its private review-lines adapter.
- Set `REVIEW_GATEWAY_TOKEN` on both the service and Web, and configure
  `REVIEWS_ENABLED=true` and `REVIEW_SERVICE_URL` on Web. Web resolves customer
  REVIEW_CREATE through Profile and checks scoped staff grants on each call.
  Never accept principal IDs or permissions from browser request headers.
- For optional photos enable `REVIEW_PHOTOS`, configure private S3 endpoints,
  credentials, bucket, region, TLS trust and `CLAMAV_ADDRESS` (Unix socket).
  Serve only approved, re-encoded previews to the public.
- For optional summaries run `ai_agent_service.review_summary:app` internally.
  Set matching `REVIEW_AI_TOKEN` values and point the adapter's `REVIEW_AI_URL`
  at the service root. Local extraction works without paid inference. Leave
  `REVIEW_NOVA_DAILY_CALLS=0` unless an explicit model budget is configured.
  The sample uses up to 100 recent published comments and requires 10 comments, at least five
  buyers and at least three distinct buyers per topic (at least 10 percent).

The UI reads PostgreSQL directly through the adapter. Each rating change
also queues `rating.updated.v1` in the same transaction. Set `REVIEW_KAFKA_BROKERS` and a stable `REVIEW_RATING_GROUP` to run the
transactional outbox relay and consumer. Provision `REVIEW_RATING_TOPIC`
(default `care.ratings.v1`) before enabling writes. Keep QA databases,
topics and groups separate. The review service projects verified snapshots
into `review_catalog_ratings` for the Web catalog. A stale snapshot is
omitted until the new version arrives. Product detail uses current reviews.
Grant the runtime SELECT, INSERT and UPDATE on the two new tables, plus
SELECT and UPDATE on the dedicated outbox. Back up and test migration 19
on a copy. Do not roll back a database containing links.

Provide a separate limited Care connection via `REVIEW_TICKET_DATABASE_URL`
and the existing `REVIEW_TICKET_TOPIC` to enable staff ticket linking.
The adapter only needs ticket ID, code, order and owner lookups, ticket,
message, SLA, history and outbox inserts and Care idempotency operations.
New tickets require a verified delivered order line. Retries resume a
reserved target. Existing ticket codes must match both buyer and order.
Keep this connection separate from the database used by the migration job.

 Consumers compare versions for each
(product_id, sku_code) independently. Empty SKU represents the whole
product. Divide star_sum by review_count only when the latter is positive.

With `CARE_TEST_DATABASE_URL` pointing to isolated PostgreSQL, run
`go test ./...` from this directory. `TestVerifiedReviews` uses a local
Order HTTP fixture and a Catalog stub, exercises concurrent submissions,
edits, moderation, failed event writes and rollback retention. Customer
forms, photo approval, mobile adapters and summaries are still pending.

Review fixes (2026-12-06): customer Web Ticket now requires explicit
`CARE_TICKETS_ENABLED=true` after Care/Identity/storage/scanner acceptance. Default
preserves the legacy support request/detail surface; no Care CD rollout is added.
Ticket uploads keep RAM-only original session/file_id/phase keys across uncertain
completion, with explicit same-file retry/remove and READY/CLEAN submission guards.
Only media complete receives longer Care/Identity/Web request budgets; normal
routes are unchanged. Identity config defaults to 150s (135..155), Web to 180s;
ingress must support these budgets before activation. See the deployment runbook.

Isolated examination HTTP verification (CARE-RETURN-056): run
`python scripts/test-care-examination-http-chain.py --disposable-db --gradle <path>`
from repository root with explicitly disposable Care/Identity DB configuration.
Actual production Next -> Spring Identity HTTP/session/IAM -> Care PostgreSQL
router/repository/audit; authentication/source-event fixtures are explicit. No
browser/live IdP/Inventory producer/refund acceptance or runtime activation is
implied. See the operations runbook for prerequisites, logs and cleanup limits.

Staff examination display (CARE-RETURN-055): manual read-only panel at
`/admin/care/returns` and Web GET `/api/admin/care-returns/cases/{caseID}/examination`.
Independently default-off `ADMIN_CARE_EXAMINATION_READ_ENABLED`; existing employee
login is unchanged. Closed minimal projection, pre/post employee checks, no-store
and memory-only stale-response invalidation apply. Counts remain quarantine facts,
not stock/QC/disposition/refund authority. 056 supplies isolated HTTP-chain proof;
057 is disposition contract/ownership review. All runtime flags remain off pending
acceptance. See the delivery plan/runbook.

Identity examination relay (CARE-RETURN-054): read-only
`/api/v1/admin/care-returns-api/cases/{caseID}/examination` reuses existing employee
identity-bff/Bearer authentication, independently gated off via
IDENTITY_CARE_STAFF_EXAMINATION_READ_ENABLED. GLOBAL VIEW, active matching DB
employee before/after read, strict minimal response and safe errors apply.
No new login, IAM migration or stock/refund behavior. Web display is supplied by
055; see the delivery plan and operations runbook before activation.

Audited retained examination read (CARE-RETURN-053): native employee GET
`/api/v1/admin/returns/cases/{caseID}/examination`, independently default-off
`CARE_RETURN_EXAMINATION_READ_ENABLED=false`. Existing RETURN_CASE_VIEW#GLOBAL
and verified EMPLOYEE required. Locked current approval/shipment binding, applied
inbox integrity validation and committed access audit protect empty and observed
responses. No private employee/reason/event metadata. Null is no local projection,
not no warehouse examination. Shared Error applies to this new route only; old
routes are unchanged. Identity relay is next (054); no stock/refund effect.

Examination result inbox (CARE-RETURN-052): additive migration 000012, default-off
`CARE_RETURN_EXAMINATION_EVENTS_ENABLED=false`, fixed private Kafka topic/group
and canonical event dedupe. Durable invalid/collision journal stores hashes only.
Locked exact-decision projection writes one immutable factual observation and
system audit atomically, without changing case/goods/stock/refund state. Missing
scope retries are bounded; terminal evidence is retained, no ad-hoc reset.
Inventory remains custody authority; broker ACLs are required. Audited staff
read/display is next (053), not included here. See the deployment runbook.

Custody display (CARE-RETURN-045): Identity/Web now provide separately default-off
GET relays and a manual lookup panel at `/admin/care/returns`, using the existing
employee session and RETURN_CASE_VIEW#GLOBAL. Persisted scope/count validation,
before/after employee checks and stale-response suppression apply; no storage,
polling, warehouse/QC/stock/refund commands. Real browser acceptance remains open.

Read-only custody (CARE-RETURN-044): a separately gated native employee GET now
reads Inventory's minimal physical receiving observation, audits access and binds
it to the persisted approval/shipment. No actor/reason/key disclosure, Identity
session relay/UI, local case/goods/refund transition or stock effect. Both read
flags default off; pending inspection is not QC pass. See runbook/delivery plan.

Native physical receiving (CARE-RETURN-043): Inventory now records an immutable
warehouse custody observation and metadata audit (000011), separately gated off.
The deployment pins a verified receiving warehouse; dedicated scoped employee
VIEW/RECEIVE grants are seeded in Identity V41 but not assigned automatically.
No stock, inspection judgment, refund or existing business flow
changes. Warehouse UI/relay and result handling remain next work; see runbook.

Staff inspection workbench (CARE-RETURN-042): Web now has a separately gated
registration/read panel and BFF (ADMIN_CARE_INSPECTION_REQUESTS_ENABLED=false).
Loaded persisted decision scope, explicit confirmation, original memory-only
retry/read recovery and a non-sensitive cross-tab unresolved marker apply.
REQUESTED is not physical receipt/inspection/stock/refund. Real browser and
warehouse execution acceptance remain pending; see runbook and delivery plan.

Employee inspection relay (CARE-RETURN-041): Identity now allowlists inspection
registration/read through existing employee sessions, independently default-off
via IDENTITY_CARE_STAFF_INSPECTION_REQUESTS_ENABLED. Active employee, GLOBAL
VIEW/REVIEW, strict command/receipt validation and original-key rules apply.
Web registration/read is added in 042; physical goods/stock/refund behavior is unchanged. See runbook.

Inspection registration (CARE-RETURN-040): native default-off employee GET/POST
`/api/v1/admin/returns/cases/{caseID}/inspection-request` now connects to Inventory's
new immutable private request journal (000010). Scope comes only from persisted
physical approval and linked shipment; VIEW/REVIEW#GLOBAL, pre-access audit,
original-key replay and receipt/digest binding apply. REQUESTED means registration
only, never goods received/inspected, stock availability or refund. Identity relay
is added in 041 and Web in 042. Warehouse receipt/inspection/results remain next work; existing Order,
stock and finance behavior is unchanged. Configuration/tests are in the runbook.

Customer create browser preparation (CARE-RETURN-039): Web now has an explicit
loopback-only synthetic fixture with named fault scenarios and safe diagnostics.
Run `npm run test:care-return-create-fixture` after Web build for fixture/actual
Next HTTP checks; CI includes this command. Manual form interaction is still
unverified because browser access was unavailable and native fallback stopped on
user input. See the runbook for the manual checklist and opt-in runner. No real
login, media/scanner, provider, financial effect or runtime activation is claimed.

Native intake contract (CARE-RETURN-038): the existing opt-in actual Order/Care
two-process test now covers customer POST/history HTTP, lost admission response,
pre-commit and post-commit receipt failures, restart/parallel original retries,
retained-intent recovery after ordinary idempotency pruning and dedupe. Real
proof/hold confirmation and reviewed closure remain covered; terminal replay
cannot reopen a case. This is isolated native HTTP/PostgreSQL evidence, not
Identity/browser/media/full-service acceptance. No runtime flag was enabled.

First-intake form (CARE-RETURN-037): independently default-off
`CARE_RETURN_CREATE_FORM_ENABLED` adds `/care/returns/create` with existing
Return/options/history/write gates. Original command/key stay in RAM; browser
storage holds only an opaque coordination nonce, not PII or a business key.
Uncertain writes can only retry the identical original; lost memory remains
blocked for history/staff recovery. Optional photos must be verified READY/CLEAN.
This conservative UI is first-intake-only, not another intake after any local
record. Browser/media/full-service acceptance and activation remain outstanding.

Admitted customer write relays (CARE-RETURN-036): independent default-off
`IDENTITY_CARE_RETURN_CREATE_ENABLED` / `CARE_RETURN_CREATE_ENABLED` add only POST
`/returns/intakes` under existing Identity/Web Return roots, requiring existing
Return/history flags and native acceptance. Original UTF-8 command/key are sent
unchanged once; only an Order-bound minimal receipt is returned. No legacy create,
automatic retry/replacement key or customer form is added. Original-envelope and
lost-key form policy plus real browser/full-service acceptance remain pending.

Admitted native customer create (CARE-RETURN-035): default-off
`CARE_CUSTOMER_RETURN_CREATE_ENABLED` adds private `POST /api/v1/returns/intakes`.
It requires admission, local history, staff OIDC, intake recovery and cancellation
proof gates. There is no Identity/Web write relay/form or public Kong exposure.
The closed six-field command requires its original retry key; a minimal receipt
proves only a committed local case. Uncertain responses can follow remote/local
commit: retain the original command/key, never silently replace them or fall back
to legacy `/returns`. Legacy replay without an admission intent is rejected.

Customer intake read relay/view (CARE-RETURN-034): existing Identity/Web sessions
now support `/care/returns/intakes` behind independent default-off
`IDENTITY_CARE_RETURN_INTAKE_HISTORY_ENABLED` / `CARE_RETURN_INTAKE_HISTORY_ENABLED`
plus native/existing Return gates. The manual read-only page validates bounded,
owner/order/cursor-bound observations, clears stale/superseded results and links
only committed cases. Empty/local cancellation never means remote absence,
release, refund success or safe new-key permission. No create/retry/cancel or
financial/stock action is added; browser/full-service acceptance remains pending.

Customer intake observations (CARE-RETURN-033): default-off
`CARE_CUSTOMER_INTAKE_HISTORY_ENABLED=false` gates a native owner/order-scoped,
bounded read of retained local intake metadata. It distinguishes pending local,
committed owned case and local cancellation, but always labels Order admission
NOT_QUERIED. Empty is not remote absence or safe new-key permission. No private
payloads, writes, provider calls, relay/UI or browser create are added.

Customer preparation relay/view (CARE-RETURN-032): existing Identity/Web customer
login now supports an exact owner-only read and `/care/returns/prepare`. Independent
`IDENTITY_CARE_RETURN_OPTIONS_ENABLED=false` / `CARE_RETURN_OPTIONS_ENABLED=false`
keep it closed in addition to native/existing Return gates. Strict minimal response
validation, no-store and stale/superseded result removal do not reserve quantities
or enable creation, uploads, refund or stock effects. Browser/full-stack acceptance
is still outstanding; see the runbook and delivery plan.

Customer preparation read (CARE-RETURN-031): independently default-off
`CARE_RETURN_INTAKE_OPTIONS_ENABLED=false` gates native owner-only Order-backed
options. Shared validation with Create, minimal no-store projection and normalized
pre-ownership failure prevent private snapshot/existence leaks. No intent,
admission, case or refund/stock effect. This is advisory, not a reservation/quote.
No customer Identity/Web create relay/UI or public feature is activated.

Employee pickup workbench (CARE-RETURN-030): Identity/Web now relay native pickup
read/reviewed retry with existing employee sessions and VIEW/DECIDE#GLOBAL. New
independent flags `IDENTITY_CARE_STAFF_PICKUP_RECOVERY_ENABLED` and
`ADMIN_CARE_PICKUP_RECOVERY_ENABLED` remain false. The workbench's manual case UUID
panel validates receipts and retains uncertain commands in memory for explicit
same-key replay; it never creates a replacement decision or proves physical
collection/refund. No new grant/migration or feature activation. Browser/provider
acceptance and lost-page/key recovery remain separate operational gates.

Reviewed pickup operations (CARE-RETURN-029): native employee status/retry endpoints
under `/api/v1/admin/returns/cases/{caseID}/pickup-recovery` are independently gated
by `CARE_RETURN_PICKUP_OPERATIONS_ENABLED=false`, requiring OIDC and pickup
recovery. VIEW#GLOBAL reads; VIEW+DECIDE#GLOBAL retries a reasoned REVIEW_REQUIRED
job at its exact revision. Audited no-store projection and atomic idempotent budget
reset never replace the immutable decision/Shipping key or reopen confirmation.
No new migration, Identity/Web relay/UI, financial execution or activation is added.

Reverse pickup recovery (CARE-RETURN-028): migration **000011** retains one job
atomically with each new physical-return decision. Existing synchronous creation
is unchanged; `CARE_RETURN_PICKUP_RECOVERY_ENABLED=false` independently gates the
restart-safe worker. It reuses the immutable decision/Shipping key, lease-fences
failures, retries at most eight automatic attempts, and stops for operator review.
Shipment attachment and terminal job confirmation commit together. No historical
backfill, job reset API, refund execution, stock mutation or feature activation is
included. See the runbook for safe reconciliation and retained-history rollback.

Web HTTP regression (CARE-RETURN-027): from apps/web-user run
`npm run test:care-intake-http` for actual Next BFF routes with synthetic local
session/fault providers. It checks auth/Origin/header isolation and exact reviewed
retry/confirmation without a real account or database. Output is isolated; owned
processes are stopped and generated route imports restored. This is NOT browser
or real Identity/Care/Order acceptance; the
interrupted browser attempt remains unverified and rollout flags remain off.

Actual cancellation contract (2026-12-03, CARE-RETURN-026): the Order opt-in live
consumer test now launches Care's real employee HTTP/proof/worker slice in a second
Go process against separate PostgreSQL schemas. It checks lost acknowledgements,
unavailable proof, cancellation before admission and terminal replay/late-create
guards with actual signed JWT validation. This is not full server-image, broker,
Identity/Web browser or production acceptance; rollout flags remain off. See the
runbook for the isolated test command and the delivery checkpoint for results.

Employee relay/UI (2026-12-03, CARE-RETURN-025): Identity and Web now provide exact
cancellation/status/retry allowlists and an inspector-UUID lookup panel in the
staff Return workspace, reusing existing login and GLOBAL VIEW/REVIEW grants.
Independent `IDENTITY_CARE_STAFF_INTAKE_CANCELLATIONS_ENABLED` and
`ADMIN_CARE_INTAKE_CANCELLATIONS_ENABLED` remain false, in addition to parent gates.
Reason/confirmation, revision-bound retry and preserved uncertain commands prevent
misleading release claims. No new IAM migration is needed. Full real cancellation
and browser acceptance, historical cutover and lost-key recovery remain gates.
This supersedes missing-relay/UI notes in earlier checkpoints below.

Durable employee cancellation (2026-12-03, CARE-RETURN-024): additive **000010**
atomically records the terminal intake fence, audit and release job. Native OIDC
EMPLOYEE routes require VIEW/REVIEW#GLOBAL; a default-off leased worker calls a
separately authenticated Order command and confirms only an exact receipt.
Conflicts or eight failed attempts require explicit reason/revision-bound retry.
Identity relay and Web controls for these new routes remain pending. No rollout,
customer intake, refund or stock change is activated. See the operations runbook
for credential pairing, recovery and historical-key limitations.

Private cancellation proof (CARE-RETURN-023): a dedicated default-off read exposes
only retained cancellation identity for Order verification. Configure
CARE_RETURN_CANCELLATION_PROOFS_ENABLED and CARE_ORDER_CANCELLATION_READER_TOKEN
only for approved private acceptance. Order 000018 adds the terminal tombstone and
internal exact-proof reconciliation. CARE-RETURN-024 above now wires the native
staff command and worker; public intake remains gated. Read the runbook before
changing rollout flags.

Care Service owns registered-customer support tickets and the Care-side workflows for return/refund and verified review. The currently implemented vertical slices contain the platform foundation, internal Media Module, customer Ticket MVP, Agent Queue operations, and SLA monitoring.

Architecture and delivery references:

- [`ms06_care_service_design.md`](../../docs/02_architecture/services/ms06_care_service_design.md)
- [`ms06_care_service_decision_log.md`](../../docs/02_architecture/services/ms06_care_service_decision_log.md)
- [`ms06_care_service_delivery_plan.md`](../../docs/02_architecture/services/ms06_care_service_delivery_plan.md)
- [`ms06_care_service_threat_model.md`](../../docs/02_architecture/services/ms06_care_service_threat_model.md)
- [`care-service.openapi.yaml`](../../docs/03_api_specs/care-service.openapi.yaml)
- [`care_service_runbook.md`](../../docs/05_deployment/care_service_runbook.md)

Local intake cancellation foundation (2026-12-03): apply additive **000009**.
Terminal fences serialize case creation against immutable, audited cancellation
records. Late retry cannot recreate a cancelled intake. This is an internal
persistence primitive, not a staff/API cancellation feature or Order hold release;
private proof and Order tombstone are implemented, and 000010 above now adds
native staff authorization and durable command/recovery wiring. Identity/Web
integration and real cross-service cancellation acceptance remain next steps.
The read-only inspector distinguishes CANCELLED_LOCAL; its role also needs
SELECT(case_id) on return_intake_cancellations. All rollout defaults stay off.
- [`deploy/kubernetes/README.md`](deploy/kubernetes/README.md)
- [`deploy/observability/README.md`](deploy/observability/README.md)

## Implemented scope

- Mandatory read-only startup schema verification: before telemetry, storage,
  workers or HTTP startup, the server checks the embedded migration inventory,
  exact history/checksums, permanent tables/columns and enabled immutable-history
  trigger/function bindings. It never migrates, baselines or repairs a database.
  Application roles need SELECT on care_schema_migrations and catalog visibility,
  not DDL or business-payload access for this check. Newer unknown history also
  blocks an older binary; use a reviewed compatibility/roll-forward plan. Run the
  matching image's migration job first. See the operations runbook for limits.

- Opt-in ClamAV adapter: stream exact verified-candidate bytes using conditional
  ETag reads and compare size/SHA-256 before accepting a clean daemon reply. Startup
  checks PING/INSTREAM support. Production also validates the loaded daily
  signature timestamp in UTC at startup and before each scan. Failures never
  fall back to noop. Production still
  rejects noop. Prefer a private Unix socket; TCP needs explicit opt-in and network
  isolation. Protocol regressions and a real-daemon harmless custom-signature
  smoke test are available; official signature freshness, daemon scan limits,
  private storage and production acceptance are not established by that smoke test.

- Read-only intake reconciliation: `go run ./cmd/return-intake-status --limit 50`
  reports bounded, cursor-paged case/Order metadata, pending evidence readiness,
  local proof gaps and unpublished/retried hold counts. Use a restricted database
  operator account. No snapshots, notes, addresses, customer/file IDs, hashes or
  raw provider errors are printed. It never queries or releases Order admissions;
  cancellation/recovery policy remains a separate gate. No migration, REST API or
  feature activation; both images now bundle `/app/care-return-intake-status`.

- Release-gated durable Return intake: apply migration **000008**; retain validated
  create intents before calling Order admission with a dedicated writer token.
  CARE_RETURN_ADMISSIONS_ENABLED defaults false. Unknown responses resume the same
  case/key/body without a fresh context read; concurrent commits share one case,
  and closed cases replay without reopening after ordinary idempotency expiry.
  Case/evidence/audit/hold/outbox remain atomic. No automatic intent expiry or Order
  barrier release. Orphan recovery, historical cutover and real browser/broker
  acceptance remain blockers to public creation and auto-completion.

- Case-scoped Order hold event foundation: migration 000007, immutable private
  revision reads and transactional outbox to care.return-holds.v1. Order's gated
  reader/consumer verifies exact revisions and combines active cases with OR.
  Rejected cases retain holds until explicit closure. This does not implement
  approved-return completion or refunds; public-intake acceptance remains gated;
  flags and auto-completion stay off pending acceptance. See the operations runbook.

- Upload completion now registers a candidate in PostgreSQL before storage writes,
  derives size, sniffed MIME and SHA-256 from captured bytes, scans that exact
  server-only key, and atomically publishes the key/digest/readiness/scan result.
  Apply additive migration **000006** before deploying this code. Concurrent
  completion and replay return the committed winner. Old upload capabilities can
  mutate only the source, not the published object. Cleanup retains retryable
  tombstones for abandoned candidates and staging sources, preserving published
  references. No bucket-wide deletion is used.
  Existing READY/ATTACHED files are preserved, not automatically reverified or
  upgraded; reconcile them explicitly before production acceptance. MIME sniffing
  is not deep format validation. `noop` is still development-only and production
  remains gated on scanner, legacy-evidence and private-storage acceptance checks.

- The gated Order return-context MVP adapter clones injected HTTP clients, strips
  inherited cookie jars, never follows redirects and limits the complete request
  (including response-body reads) to three seconds or a shorter caller timeout.
  `CARE_ORDER_SERVICE_BASE_URL` must be an HTTP(S) origin with no `/api` suffix,
  credentials, query or fragment. Context responses must be JSON, at most 1 MiB,
  and match the requested Order ID. Order now implements the default-off provider
  for the accepted no-discount, paid VIETQR, delivered-within-48-hours subset.
  Warehouse configuration and verified original packing data are mandatory;
  browser Return creation, case holds/events and full refund release remain gated.

- Default-off customer Return relay/UI at Web `/care/returns`, using Identity's
  `/api/v1/care-returns-api` with existing OIDC or identity-bff sessions. Supports
  existing-case list/detail, supplements and verified evidence, not Return creation.
  Gates: IDENTITY_CARE_API_ENABLED + IDENTITY_CARE_RETURNS_ENABLED, CARE_RETURNS_ENABLED.
  Legacy Order Return pages/API remain unchanged. Browser/storage acceptance is open.

- PostgreSQL 16 private schema for platform, media, and ticket data.
- Transactional idempotency and Kafka outbox.
- S3-compatible direct upload sessions using immutable `file_id` references.
- Upload completion verification, scanner port, and short-lived access URLs.
- Registered-customer ticket create/list/detail/message APIs.
- Permission-protected staff ticket queue/detail, self-claim, internal-note, in-app public-reply, and state-transition APIs with filters, cursor pagination, optimistic concurrency, idempotency, separated private data, SLA updates, histories, metadata-only outbox where appropriate, and audit.
- Duplicate-safe near-breach and breached SLA workers with transactional metadata-only outbox events.
- Immutable upload-session expiry and retry-safe deletion of never-attached orphan objects.
- Prometheus media lifecycle, scan-status, and cleanup-outcome metrics.
- Return persistence/domain foundation with separate case, immutable decision scope,
  returned-goods, and refund-obligation lifecycles; registered-customer return intake,
  staff review/decision, immutable Order snapshots, and idempotent Shipping reverse-pickup
  requests are implemented behind proposed provider contracts.
- Native owner-only Return supplements resume `NEEDS_INFORMATION` to `REVIEWING`
  with expected revision, idempotent replay, transactional evidence attachment,
  append-only customer information and metadata-only audit. Apply migration 000005.
  The default-off customer relay/UI now covers existing cases; creation/staff UI,
  authenticated browser/storage acceptance and full provider E2E remain separate work.
- Attachment ownership, purpose, status, and scan checks in the same transaction as ticket writes.
- Health, readiness, Prometheus metrics, structured logs, and optional OTLP traces.
- Per-actor token-bucket rate limiting as a service-side safeguard, with bounded
  in-memory state, `429`/`Retry-After` responses, and rejection metrics. Gateway
  rate limiting remains mandatory across replicas and before trusted authentication.

Not yet implemented:

- assignment/reassignment to other staff or queues and external email/push delivery;
- Deployment acceptance of the dedicated Order ownership provider for linked tickets;
- Refund orchestration/execution and authoritative refund-result projection; Order/Payment
  ownership is not ratified and Care never moves money;
- Order return-context deployment/acceptance, historical return reconciliation,
  cross-service case holds/events and discounted/COD financial allocation remain
  open. The limited backend read is implemented; Care remains the sole quantity
  ledger and Order's context read is not a return reservation;
- Shipping must provide `POST /api/v1/internal/return-shipments`; the Care adapter uses
  `CARE_SHIPPING_SERVICE_BASE_URL` and `CARE_SHIPPING_INTERNAL_TOKEN`. Isolated FAKE
  provider verification against Shipping branch commit `da19709f` now passes,
  including response loss after provider commit and replay recovery. Deployment,
  live carriers, Order eligibility and Kafka consumer E2E remain unverified;
- customer appeals, Fulfillment packing-video access, versioned decision
  events, warehouse inspection, and consumer-side return-shipment status updates;
- Native employee read `GET /api/v1/admin/returns/cases/{caseID}/reverse-shipment`
  now exposes only the attached shipment ID, creation status and provider revision.
  It binds provider data to the persisted approved physical-return decision and
  fails closed on missing/mismatched provider data. No reference returns data null.
  Identity/Web staff relays and an explicit-load workbench panel now expose the
  validated creation snapshot under the existing default-off Return gates.
  Existing RETURN_CASE_VIEW#GLOBAL is required. It never advances Care/hold/stock/
  refund state; transit events, warehouse receipt and browser/live E2E remain pending;
- Review workflows;
- production scanner acceptance (the opt-in ClamAV adapter exists; official signature
  freshness, daemon policy and deployment acceptance remain required);
- Kafka consumers and inbox processing for external events.

These gaps remain explicit and are not represented by permissive stubs. A Ticket's optional `order_id` is verified by Order's dedicated ownership API; missing configuration or dependency failure still fails closed.

## Run locally

Prerequisites: Go matching the CI pin (1.27.3), Docker with BuildKit and centrally
provisioned private PostgreSQL/Kafka/S3 dependencies. There is no service-local
Compose stack. Removing the old Compose file does not delete existing Docker
containers or volumes; do not remove old volumes without a separate recovery plan.

Exactly two image recipes are maintained. Both include the server, separate
migration tool and read-only intake inspector, running as UID/GID 10001. No
migration runs automatically at server startup. The build context is this service
directory because this module does not import shared repository proto/contracts.

For Git-based Coolify/source builds (no local binaries needed), from repository root:

```powershell
docker build --platform linux/amd64 -f services/care-service/Dockerfile.coolify -t care-service:source services/care-service
```

Configure Coolify's base/build context as `/services/care-service` and Dockerfile
as `/Dockerfile.coolify`. Select the platform explicitly; source builds use
BuildKit TARGETOS/TARGETARCH instead of hard-coding amd64. Only amd64 is currently
covered by image smoke verification; arm64 acceptance is pending.
The Coolify image defaults ENVIRONMENT to production, so an unset scanner does
not silently select development policy. It still requires real scanner/private
storage configuration and acceptance; do not override the environment to evade it.

For a local artifact image, build static Linux binaries from the service directory
(restore these shell environment values afterwards for native host commands):

```powershell
$env:CGO_ENABLED = '0'
$env:GOFLAGS = ''
$env:GOOS = 'linux'
$env:GOARCH = 'amd64'
go build -trimpath -ldflags='-s -w' -o bin/linux-amd64/care-service ./cmd/server
go build -trimpath -ldflags='-s -w' -o bin/linux-amd64/care-migrate ./cmd/migrate
go build -trimpath -ldflags='-s -w' -o bin/linux-amd64/care-return-intake-status ./cmd/return-intake-status
docker build --platform linux/amd64 -f Dockerfile -t care-service:local .
```

Use an authorized private dependency network and runtime secrets, never build
arguments. Run migration separately with its own authorized DSN before application
rollout; set a distinct SELECT-only DATABASE_URL before invoking the inspector.

```powershell
docker run --rm --network care-private --env DATABASE_URL --entrypoint /app/care-migrate care-service:local
docker run --rm --name care-local --network care-private --env-file $env:CARE_RUNTIME_ENV_FILE -p 127.0.0.1:8006:8006 care-service:local
# After setting DATABASE_URL to an authorized restricted operator DSN:
docker run --rm --read-only --cap-drop ALL --security-opt no-new-privileges --network care-private --env DATABASE_URL --entrypoint /app/care-return-intake-status care-service:local --limit 50
```

`care-private` and the environment-file path are placeholders, not resources created
by this repository. Return/admission defaults stay off. Production still rejects
noop and requires scanner/storage acceptance. Mount private ClamAV sockets with
UID/GID permissions appropriate for 10001; the image has no scanner daemon. A
read-only server filesystem needs a writable, quota-controlled temporary directory
for up to 100 MiB captured uploads (for example a 256 MiB `/tmp` tmpfs), unlike the
read-only inspector.

For a network-free packaged-tool smoke test, from the service directory with the
Go environment restored for the host runner:

```powershell
$env:CARE_CONTAINER_TEST_IMAGE = 'care-service:local'
go test ./deploy/container -run '^TestPackagedRuntimeTools$' -count=1
```

This checks binaries/non-root execution, not deployment/browser/carrier or scanner
acceptance. CI builds/tests both recipes; inspect the hosted run after pushing
before claiming the Dev Gate is green.

The example publishes only the API at `http://localhost:8006`. PostgreSQL, S3,
Kafka and optional ClamAV endpoints must come from the centrally provisioned private
network and runtime configuration; the image does not create these dependencies.
Provision topic/ACLs for `care.events.v1` and, when separately accepted/enabled,
`care.return-holds.v1` before application startup. Do not rely on broker auto-topic
creation or a removed Compose initializer. Never publicly expose clamd or databases.

Health checks:

```powershell
Invoke-RestMethod http://localhost:8006/health/live
Invoke-RestMethod http://localhost:8006/health/ready
```

## Trusted gateway headers

### Live employee Ticket workbench

Web `/admin/support/tickets` maps native Care queue/detail DTOs and offers self-claim,
internal notes, in-app replies and state transitions. Pagination uses an opaque
cursor; filters and counters describe the current page only. Writes retain an
idempotency key across retry and refresh stale revisions on 409.

Identity's `/api/v1/admin/care-api/tickets/**` relay enforces an explicit route/query
allowlist, active employee DB recheck, exact GLOBAL grants, bounded JSON, no
redirects and no browser identity-header forwarding. `identity-bff` keeps the
existing Web login and relays the session's server-side bearer; OIDC also works.

Before enabling:

1. Coordinate Identity migration order: V38 adds Ticket grants; Shipping owns
   V29/V30 on dev, Procurement V31, Promotion V32, Marketing V33–V36 and Traceability V37. Do not
   deploy V38 ahead of pending lower migrations without a coordinated release
   plan; introducing those lower versions later can fail Flyway validation.
2. Apply the seed, run PermissionSync for affected ADMIN principals and refresh
   sessions. No accounts, roles or assignments are created by the seed.
3. Configure Care `CARE_OIDC_ISSUER`, `CARE_OIDC_JWKS_URL` and matching
   `CARE_OIDC_AUDIENCE` (default `omama-api`).
4. Configure Identity `IDENTITY_CARE_API_ENABLED=true` and
   `IDENTITY_CARE_API_URL=https://<private-care-origin>` without `/api` suffix.
   Private HTTP requires `IDENTITY_CARE_API_ALLOW_INSECURE_HTTP=true` and network
   restriction. The relay remains disabled by default.
5. Configure Web's existing `IDENTITY_UPSTREAM_URL`, `WEB_PUBLIC_URL` and auth
   settings. `ADMIN_SUPPORT_API_MODE=live` is the default; explicit `mock` is
   read-only local UI development and is rejected in production.

Reads require `TICKET_QUEUE_VIEW#GLOBAL`; each action requires its corresponding
CLAIM, NOTE_WRITE, REPLY or TRANSITION Ticket grant with GLOBAL scope. Care also
redacts messages, private notes and the order reference from detail reads without
CONVERSATION_VIEW, INTERNAL_NOTE_VIEW and CONTEXT_VIEW Ticket grants respectively.

Registered customers use `/support/tickets`, `/support/request` and
`/support/tickets/{id}` for cursor-paged history, create, reply and direct upload.
`CUSTOMER_SUPPORT_API_MODE=live` is the default; mock remains local-only. The
browser uploads bytes directly to object storage, completes verification, then
submits immutable file IDs. Staff attachment access is restricted to a public
message in the requested Ticket and requires CONVERSATION_VIEW; it is audited
through Care's staff context read before issuing a short-lived URL.

Set `IDENTITY_CARE_INTERNAL_TOKEN` to the same 32+ character secret as
`CARE_INTERNAL_TOKEN`, over a restricted private network. Identity derives the
customer's principal ID from its active DB principal; browser identity/permission
headers are never forwarded. The shared relay enable flag remains off by default.

For linked orders set `CARE_ORDER_OWNERSHIP_URL` to Order's origin and
`CARE_ORDER_OWNERSHIP_TOKEN` to the dedicated 32+ character
`ORDER_CARE_CALLER_TOKEN`. Order compares its immutable `principal_id` and customer
scope, not Profile `customer_id`. Unknown/foreign/guest references all yield false;
outages are 503. This proof does not grant return eligibility or money authority.

Owner replies update Ticket activity/version atomically; WAITING_CUSTOMER resumes
IN_PROGRESS and SLA. RESOLVED reopens only within TICKET_REOPEN_WINDOW; CLOSED or
expired resolution rejects with 409. Replay does not duplicate side effects.
First-response completion and breach history remain intact.

Reassignment, external notifications, Return/Refund and Review remain separate.
The no-op scanner is development-only: production still fails closed until a real
scanner is integrated. Configure private bucket CORS for the exact Web origin and
the signed PUT headers before browser uploads. Browser/Keycloak/deployment
acceptance is not implied by unit or HTTP/PostgreSQL integration checks.

The service is not designed for direct public exposure. Customer and media API calls use the trusted API Gateway path. The staff ticket routes also retain this path for trusted internal callers, and can optionally validate Identity-issued employee JWTs directly when `CARE_OIDC_ISSUER` is configured. For direct JWT requests Care verifies RS256 signatures from the configured/discovered JWKS, exact issuer, `omama-api` audience by default, expiry, `principal_type=EMPLOYEE`, and `user_id`; a presented but invalid Bearer token is never downgraded to gateway-header authentication. Keep network access restricted to trusted callers even when JWT validation is enabled.

For the gateway path, API Gateway authenticates the public bearer token, then forwards:

- `X-Internal-Token`: server-side shared trust token;
- `X-User-ID`: authenticated immutable user ID;
- `X-Permissions`: comma-separated permissions; each staff operation requires the permission listed below;
- `X-Request-ID`: optional per-request identifier;
- `X-Correlation-ID`: optional identifier shared by all calls/events in one business flow.

Missing or unsafe tracking IDs are replaced with UUIDs and returned in response
headers. Correlation ID is stored with audit/outbox records and emitted as the
CloudEvents `correlationid` extension; request ID remains specific to one HTTP call.

Clients must not be allowed to inject or overwrite these headers at the public edge.

Direct staff JWT authorization accepts these global Identity grants:

- `TICKET_QUEUE_VIEW#GLOBAL` for queue/list and ticket detail reads;
- `TICKET_CLAIM#GLOBAL` for claiming a ticket;
- `TICKET_NOTE_WRITE#GLOBAL` for internal notes;
- `TICKET_REPLY#GLOBAL` for customer replies;
- `TICKET_TRANSITION#GLOBAL` for ticket status transitions.

Warehouse/department-scoped grants do not authorize these operations yet because Care has no corresponding staff data-scope policy. Ticket grants are seeded by Identity V38; the `omama-api` audience must match the deployed realm. Existing gateway permission aliases (`care.tickets.*`) remain accepted during migration.

Authenticated API calls are limited per actor and per Care Service replica by
`RATE_LIMIT_PER_SECOND` (default `20`) with `RATE_LIMIT_BURST` (default `40`). This
is defense in depth, not a replacement for a distributed Gateway limit. Health and
Prometheus endpoints are intentionally excluded. Rejected calls return
`RATE_LIMITED`, HTTP `429`, and `Retry-After`.

Current staff read endpoints:

- `GET /api/v1/admin/support/tickets`
- `GET /api/v1/admin/support/tickets/{ticket_id}`
- `POST /api/v1/admin/support/tickets/{ticket_id}/claim` (`care.tickets.claim`)
- `POST /api/v1/admin/support/tickets/{ticket_id}/internal-notes` (`care.tickets.notes.write`)
- `POST /api/v1/admin/support/tickets/{ticket_id}/messages` (`care.tickets.reply`)
- `POST /api/v1/admin/support/tickets/{ticket_id}/transitions` (`care.tickets.transition`)

## Media flow

1. Call `POST /api/v1/media/upload-sessions` with `Idempotency-Key`.
2. Upload bytes directly to the returned URL using the exact required headers.
3. Call `POST /api/v1/media/upload-sessions/{file_id}/complete`.
4. Use the ready `file_id` in a ticket request.

`SCANNER_MODE=noop` is accepted only outside production. `SCANNER_MODE=clamav`
requires valid CLAMAV_NETWORK/ADDRESS/TIMEOUT configuration and a successful startup
protocol probe. There is no fallback on scan failure. See the runbook before enabling
the adapter: startup connectivity is not production security acceptance.

For production settings, migration prerequisites, private storage, ClamAV,
outbox confirmation and the two Ticket flags, follow the
[rollout checklist](../../docs/05_deployment/care_service_runbook.md).
The default development credentials and automatic bucket creation are refused
in production. A writable scratch directory is required for verified snapshots.

The service uses `S3_ENDPOINT` for server-side storage operations and `S3_PUBLIC_ENDPOINT` when signing URLs returned to clients. In local Compose these are `care-object-storage:9000` and `localhost:9010`, respectively; production must set the public endpoint to the externally reachable object-storage host.

## Database migrations

The local Compose database mounts migrations into PostgreSQL initialization. The image
also contains `/app/care-migrate` for a dedicated deployment Job. It embeds ordered
up migrations, serializes concurrent runners with a PostgreSQL advisory lock, and
records immutable checksums in `care_schema_migrations`. Application startup never
mutates schema, and the runner never executes destructive down migrations.

## Development commands

`.github/workflows/care-service.yml` runs Linux/Go 1.27.3, PostgreSQL 16,
the complete Care suite, vet/build and the actual Order HTTP -> Care admission /
case / immutable-proof contract. `GOFLAGS=-race -p=2` and `CGO_ENABLED=1` are job-wide
so the operator CLI and Care subprocess inherit race instrumentation. The workflow
is reusable, runs on relevant PR/dev changes, and is called by the authoritative
Dev Gate. No rollout flags, production credentials or deployment commands are used.
Workflow-shape tests live in `deploy/ci`. A local result is not a GitHub check run;
push/PR execution is still required to confirm the hosted gate.

When Go is installed:

```powershell
Set-Location services/care-service
go mod tidy
go test ./...
go test -race ./...
go build ./cmd/server
go build ./cmd/migrate
```

PostgreSQL integration tests use a random, isolated schema and clean it up after
the run. With the local Compose database running:

```powershell
$env:CARE_TEST_DATABASE_URL = "postgres://care_user:care_password@localhost:5438/care_db?sslmode=disable"
go test -count=1 ./...
Remove-Item Env:CARE_TEST_DATABASE_URL
```

The integration suite applies ordered schema migrations, verifies transactional
Ticket/Return, idempotency, evidence, SLA, hold/outbox and guarded rollback behavior. Normal
`go test ./...` runs skip these database tests unless `CARE_TEST_DATABASE_URL` is set.

## Refund requests

Default off. `CARE_REFUND_REQUESTS_ENABLED=true` starts a worker that asks Order to refund
`APPROVED` obligations and follows Order's state (`REQUESTED`, `PROCESSING`, `SUCCEEDED`,
`FAILED`). It needs `CARE_ORDER_SERVICE_BASE_URL` and a separate `CARE_ORDER_REFUND_TOKEN`
of at least 32 bytes, and also enables the staff read
`GET /api/v1/admin/returns/cases/{caseID}/refund`. Care keeps no bank data. See
`docs/02_architecture/services/ms06_care_refund_design.md` and the Care runbook.

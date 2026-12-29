# MS-06 Care Service - Decision Log and Policy Defaults

> Status: **Implementation decision register**  
> Updated: 2026-12-05
> Related design: [MS-06 Care Service Technical Design](./ms06_care_service_design.md)

## 1. Status meanings

### CARE-RETURN-058-B1 - Native disposal planning and independent decisions

Implement private Inventory reads, proposal and approval/rejection under independent
default-off INVENTORY_RETURN_DISPOSAL_ENABLED. Dedicated VIEW accepts GLOBAL or
exact WAREHOUSE; writes require exact WAREHOUSE PROPOSE/APPROVE. No GLOBAL write,
role-name bypass, inherited Care/QC authority or automatic role grants. Identity
V38 adds catalogue only; reviewed assignments, PermissionSync and refreshed employee
tokens are required before activation. Native JWTs follow existing Inventory
issuer/audience/RS256/EMPLOYEE policy, not live IAM introspection; session relays
and real IdP/revocation acceptance remain separate work.

Expected proposal revision guards new commands. Actor/key namespace spans targets
and actions; exact authorized replay returns a frozen minimal receipt even after
later decisions, while read/replay metadata audit must commit before disclosure.
Inventory 000015 adds immutable access audit without editing 000014. Read returns
only latest proposal, its rationale for the scoped reviewer, and physical remaining
counts. No decision reasons/actors/command hashes or financial claims are exposed.
Proposal rationale stays out of command receipts, errors and peer events. Manager
approval does not mean destruction.

Split the remainder of 058-B into **058-B2 completion + atomic source result/outbox**
before exposing any physical-execution command. No completion route/permission,
Identity/Web relay, event delivery, Care projection or UI is added by B1. This
preserves the 058-A rule that completion cannot be exposed without retained result
enrollment; 058-C will add transport/projection, not retrofit already active writes.

### CARE-RETURN-057/058-A - Approved disposal workflow; inactive journal foundation

**Workflow accepted on 2026-12-05; 058-A implemented and verified locally.**
Technical design section 16 records the Inventory boundary and approved sequence.
Migration 000014 adds an inactive, immutable disposal journal with command/audit
atomicity and startup guard verification. Existing return examination facts remain
unchanged QUARANTINE/pending disposition. No runtime API, IAM grant, publisher,
Care projection, sellable-stock write or financial gate is introduced.

Inventory's existing privileged batch QC release is not a return-disposition API:
it operates on a batch already linked to inventory_items, not the independent
retail return custody/examination journal. Do not change/reuse that command or
map a return line to a batch from SKU alone. Legacy Care disposition enum values
are not evidence that an integration exists or that RESTOCKABLE is authorized.

Keep returned food outside sellable stock. The user accepted warehouse worker
proposal -> different manager-authorized employee approval/rejection -> separate
attestation of physical completion. This is disposal handling after receipt and
examination, not another customer Return-approval round. Approval alone is never
completed disposal. Record/reference, reason, actor, timestamps and audit are
required; verified file attachments are not mandatory. A human attestation is not
independent system verification of the physical act.

The foundation conservatively requires the original proposer to record completion
of the whole approved proposal. It supports selecting a subset of received goods,
not partial execution of an approved plan or executor reassignment; those need
review before extension. Uncertain physical execution requires reconciliation,
not another command that could double-count destruction. Rejected plans consume
proposal revisions; these are not future peer-result revisions. Authenticated
native permission/warehouse enforcement, replay responses and result/outbox remain
058-B2/C. Stored SQL actor IDs do not authenticate staff. Manager role names alone
must not grant authority. User development authorization is not production acceptance.

Source results belong to Inventory. Care stores only an audited, exact-scope,
deduplicated projection and never issues stock writes or treats disposition as a
refund certificate. CARE-RETURN-006/007/008 remain unchanged: this proposal does
not impose destruction as a new refund prerequisite or ratify CARE-RETURN-012.
058 must first cover the missing Inventory producer capability, not assume an
existing disposition event. Review Phase 2 and production activation stay deferred.

### CARE-RETURN-056 - Actual HTTP handoffs with explicit authentication fixtures

Use an opt-in multi-process proof instead of describing separate mocked relay
tests as end-to-end acceptance. Production Next HTTP calls the actual Spring
Identity listener/security/session/profile/relay and the migrated PostgreSQL-backed
Care router/application/repository. Only disposable random schemas are written.
Fixture JWT decoding, Order/Shipping facts and examination source events are
explicit; live IdP, Kafka/Inventory producer, browser and financial acceptance
remain outstanding. Test-only keyed loopback controls must never enter runtime
artifacts. No new API contract or authority is ratified. Keep all runtime gates
default off; disposition ownership/policy is next and requires owner agreement.

### CARE-RETURN-055 - Memory-only staff examination display

Accept additive read-only Web BFF and manual panel under the existing employee
Care Return page, independently default-off ADMIN_CARE_EXAMINATION_READ_ENABLED.
Reuse existing trusted session cookies; require the same employee and explicit
VIEW before and after reads, with GLOBAL scope enforced by Identity/Care.
Validate a closed bounded projection; never display private upstream errors or
accept client actor headers. Clear on input, identity/permission, visibility or
page lifetime changes and suppress late replies. No durable browser storage,
polling, automatic retry or business mutation. Quarantine counts are factual
projection data, not QC release, sellable inventory, disposition or refund
authorization. Null means no local projection at that read only. Isolated actual
HTTP handoff verification is next (056); deployment and real-browser acceptance
remain separate. No new owner policy is ratified by this display.

### CARE-RETURN-054 - Existing employee session, read-only examination relay

Accept additive GET allowlist under the existing staff Care Return proxy, with
independent default-off IDENTITY_CARE_STAFF_EXAMINATION_READ_ENABLED plus parent
gates. Existing identity-bff/Bearer login, matching current ACTIVE DB EMPLOYEE and
RETURN_CASE_VIEW#GLOBAL apply; recheck DB identity after network read. Fail closed
on DB error/revocation; no new IAM seed or role/flat-grant bypass.

Reject body/query/idempotency headers and all mutations/suffixes. Forward only
Bearer and Accept, no redirect/automatic retry. Closed 128 KiB response validation
checks scope IDs, path case, unique complete lines, int32/approved ceilings,
quarantine status and timestamps. Care owns hash/audit/current approval authority;
Identity does not fabricate Inventory employee evidence or financial eligibility.
No-store and safe shared Error/numeric Retry-After only; strip cookies/Location.
No private actor/reason/event fields. No migration, Web, stock/disposition/refund
change. 055 adds gated Web BFF/display; full acceptance is not implied.

### CARE-RETURN-053 - Audited native read, no business transition

Accept independently default-off CARE_RETURN_EXAMINATION_READ_ENABLED and native
GET `/api/v1/admin/returns/cases/{caseID}/examination`. Existing verified EMPLOYEE
RETURN_CASE_VIEW#GLOBAL authorizes this case-bound factual read only. Lock current
physical approval and exact decision shipment; validate stored observation against
canonical APPLIED inbox evidence, scope/counts/time and all retained identities.
Commit employee metadata audit before returning either nullable observation or
result. Do not expose raw event/trace, private reason or inspecting employee.

Null means no local projection at the read, not no physical examination or safety
approval. Invalid evidence, DB or audit failure is 503, never null fallback.
The additive route opts into shared flat Error before auth/rate limiting; preserve
legacy endpoints/envelopes. No migration, Inventory credential, IAM grant seed,
Identity/Web runtime, disposition, stock, case transition or refund authority.
054 should add an independently gated employee-session relay with live-principal
and minimal projection validation. Review Phase 2 remains deferred.

### CARE-RETURN-052 - Durable private examination inbox and factual projection

Accept additive Care migration 000012, independently default-off consumer and
projector. A new consumer group explicitly starts at earliest; Kafka offsets are
acknowledged only after a canonical inbox or hash-only rejection commits. Same
event ID/content dedupes; changed content, malformed/private fields and key
mismatch are durably quarantined without retaining invalid raw payloads.

Bind immutable observations to the locked local approval/decision version,
exact decision shipment, canonical scope hash and complete approved line set.
The Inventory topic's reviewed producer ACL authenticates the service source;
CloudEvents source/type strings alone are not authentication. Inventory owns
actual custody totals. Care only bounds the observation by its approval and
does not infer sellable stock, QC approval, disposition or refund eligibility.

Projection/audit/inbox completion are one transaction; current case/goods/refund
state is unchanged. Missing scope retries at most 8 persisted attempts; invalid
scope/conflicts terminate with retained safe codes. Terminal redrive/retention
and lag/operational alerting remain release work. No public/staff read surface
is implicitly authorized; 053 must add audited permission/scope-bound reads.

### CARE-RETURN-051 - Separate at-least-once examination event transport

Accept additive migration 000013 and a dedicated mutable delivery journal, never
updates to immutable examination/access/event evidence or the existing stock
outbox. Enroll retained history as pending; new enrollment is atomic with source
record/audit/event. Bounded lazy enrollment supports older binaries after upgrade.
No old migration SQL/checksum changes.

Default-off INVENTORY_RETURN_EVENT_DELIVERY_ENABLED uses the fixed private
inventory.return-examinations.v1 topic, key case_id, separate RequireAll synchronous
producer and no auto topic creation/log-only success. Row locking spans bounded
publication/transport commit; crash after acknowledgement may duplicate the SAME
event identity/content. Consumer inbox dedupe is mandatory, not exactly-once.
Bounded backoff with 8 persisted attempts, immutable-evidence validation, safe
fixed failure codes and terminal retained failures apply. No source deletion or
automatic terminal reset; audited redrive/retention remain release follow-ups.

Care consumer/projection is next (052), not implicitly implemented by publication.
No stock/disposition/QC release/refund authority follows from PUBLISHED or physical
intact counts. Topic ACL/durability, consumer/historical replay and real provider/
warehouse/full Return acceptance must be reviewed before activation.

### CARE-RETURN-050 - Isolated warehouse examination workbench

Accept additive examination panel in the warehouse returns workbench and Web BFF
through 049, independently gated by ADMIN_RETURN_EXAMINATIONS_ENABLED=false.
Existing receiving/ordinary warehouse behavior is not replaced. Dedicated
inspection VIEW/INSPECT projection controls navigation only; Identity/Inventory
remain authoritative for signed warehouse scope and active employee identity.
Same login supports identity-bff and OIDC cookie modes. No IAM/SQL/backend policy
change is needed for this UI slice.

Every received line is explicitly partitioned into physical intact/damaged/unknown
counts, including zero shortages, with fresh manual confirmation/private reason.
Immutable result remains quarantined; intact does not establish food safety,
stock mapping or refund eligibility. Retain original actor/key/body only in
memory; persist only an independent random cross-tab guard. No replacement key,
reset guard or automatic retries. Hide/employee/guard changes invalidate disclosure;
GET recovery cannot establish original reason/key equality. Exact acknowledged
POST alone releases the matching guard; lost original requires reconciliation.

Next event delivery uses a separate ledger, never edits immutable event evidence
or existing stock outbox. Stock disposition/corrections/refund authority remain
separate owner decisions, not implied by the completed examination workbench.

### CARE-RETURN-049 - Existing employee session, independent examination relay

Accept additive Identity GET/POST `/api/v1/admin/return-goods-api/requests/{requestID}/examination`
behind IDENTITY_RETURN_GOODS_EXAMINATIONS_ENABLED=false. Reuse the receiving relay's
private origin/pinned warehouse/HTTPS policy and bounded transport, but not its
gate or receiving permissions. Existing session/refresh and same-Origin mutation
protection apply; active DB EMPLOYEE must match signed user_id. Dedicated scoped
inspection VIEW/INSPECT only; no role/flat permission or reviewer/receiving bypass.

Forward exact original bytes/key and optional validated nonzero version-00
traceparent, never client actor/cookie or automatic retries. Closed result/context
must bind warehouse, immutable scope/custody, line partition and POST actor/counts.
GET is observation, not proof of original private reason/key. Inventory owns
canonical commit/audit/event evidence; relay does not create a second journal or
mint financial/stock authority. Receiving API semantics, IAM assignments and
historical migrations stay unchanged. Web examination workbench is next (050),
not part of this relay slice; no public Gateway/live flag was enabled.

### CARE-RETURN-048 - Dedicated native warehouse examination authority

Accept additive GET/POST `/api/v1/admin/inventory/return-inspections/{requestID}/examination`
behind independent INVENTORY_RETURN_EXAMINATIONS_ENABLED=false, using the existing
private staff listener/RSA issuer/audience/key and explicit pinned receiving UUID.
Receive gate is independent: a retained custody can be examined without enabling
new receiving commands. No external route, peer-token bypass or new login flow.

RETURN_GOODS_INSPECTION_VIEW and RETURN_GOODS_INSPECT are dedicated permissions,
each GLOBAL or matching WAREHOUSE. Existing receiving, legacy QC and Care reviewer
grants/role names do not imply inspection authority. Identity V37 seeds catalogue
only, not roles/assignments/implicit ADMIN grants. Recheck migration versions across
pending branches before merge; approved IAM policy plus PermissionSync/refreshed
employee token is a later activation requirement. Native JWT validation reuses the
existing strict parser with explicit permission parameters; receiving semantics
are unchanged. DB-active employee/session validation remains the future Identity
relay boundary; native Inventory verifies signed employee claims, not Identity DB.

GET exposes one audited repeatable-read scope/custody/examination snapshot, including
receiving/inspecting employee UUIDs only within the dedicated warehouse view scope.
Private reasons, original keys, financial facts and command hashes are not exposed.
Missing registration 404, no retained custody 409, other configured warehouse 403;
nullable examination alone is never proof an earlier command did not commit.

POST accepts only the 047 immutable command, strict UTF-8/unique closed JSON,
16 KiB bound, one original key (no comma) and optional single valid W3C parent.
Server derives actor/warehouse/time/correlation; no query, caller-selected identity,
path-clean redirect, permissive body rewrite or automatic retry. Exact original
replay returns retained 200; new 201; changed scope/receipt/count/reason/key/actor
conflicts. Result/audit/one event stay atomic. HTTP loss/read/replay is not an
independent new inspection. No stock/QC release, financial eligibility, disposition
execution, event publication or Care projection is added. Result remains pending
disposition and quarantine. Next 049 adds the reviewed employee-session relay.

### CARE-RETURN-047 - Inactive factual examination journal, quarantine only

Accept an additive Inventory repository foundation after 043 custody/046 receiving.
An observation partitions every retained retail case-line count into intact,
damaged and undetermined quantities; their exact sum equals actual received count,
including explicit zero-shortage lines. Intact is a physical observation, not food
safety, sellability, final QC or refund eligibility. At least one received unit is
required. One immutable observation per custody receipt, original actor/key/body
replay, pinned warehouse and canonical approved scope are enforced transactionally.
Private reason is retained only in the examination command journal, never result,
metadata audit or peer event. Changed commands/actors/keys require reconciliation.

Result stays RECORDED_PENDING_DISPOSITION and QUARANTINE. No DISPOSE,
RETURN_TO_VENDOR or RESTOCKABLE execution/policy, material/batch mapping, stock
movement, replacement receipt, Care/refund transition or payment is introduced.
The previous immutable custody receipt remains RECEIVED_PENDING_INSPECTION; do not
rewrite historical evidence to pretend it is the latest aggregate status.

Migration 000012 adds examination, access audit and a separate immutable event
outbox. Record, audit and one closed versioned CloudEvent commit atomically;
original replay validates retained event/result integrity and does not duplicate
the event. Correlation ID is separate from valid nonzero W3C traceparent; propagate
provided parent or start a new trace root, never an all-zero placeholder. A future
delivery journal/worker must not update/delete event evidence or reuse stock
projection workers. Topic routing, publisher, inbox/dedupe/DLQ and Care projection
remain a separate delivery slice, not something enabled by the schema file.

No REST/gRPC route, runtime caller, operator CLI, IAM grant or UI is wired here.
These repository methods assume a future authenticated adapter; caller-provided
actor UUID alone is never authentication. 048 must add dedicated inspection
authorization, closed contracts and default-off native boundary before exposure.
Existing receiving/reviewer grants are not implicit inspection authority. Changes
to existing stock/QC/financial semantics still require owner review. Prior SQL
checksums remain unchanged; Verify requires new tables/enabled guards and matching
raise-only function, down refuses retained examination/audit/event evidence.
Restricted runtime DB ownership/TRUNCATE privileges remain operational controls.

### CARE-RETURN-045 - Display custody through the existing employee session

Accept additive GET-only Identity/Web relay plus manual Care custody lookup.
Reuse existing session and RETURN_CASE_VIEW#GLOBAL, without new roles or granting
warehouse authority. Independent default-off read gates, exact paths, bounded
closed responses, active-principal check and safe errors. Care owns canonical
scope/quantity validation and employee audit. UI additionally binds persisted
decision/version/order/shipment/counts and rechecks employee identity after read.
Never store observations/keys in browser storage, poll, automatically retry or
display stale results after scope/employee/page visibility changes. No stock,
QC, disposition or financial effects; shortages and missing observations require
separate reconciliation. Real browser/IdP/warehouse acceptance stays pending.

### CARE-RETURN-044 - Read custody without claiming inspection or financial effects

Accept additive private service projection and native Care employee GET only.
Reuse the dedicated Care/Inventory inspection peer client, not warehouse JWT
authority. A read-only repeatable-read Inventory snapshot validates retained
scope/command evidence and redacts actor/reason/key. Care's employee audit must
commit before network disclosure; no synthetic employee is invented in Inventory.
No new schema or existing receipt shape changes. Independent default-off gates.

Bind provider output to persisted approved physical decision and linked shipment,
validate exact closed JSON, timestamps, identity/hash and unique bounded quantities.
Reject inconsistent/provider-private payloads rather than sanitize-and-trust.
Registration REQUESTED remains immutable; receipt null is not final absence proof,
and RECEIVED_PENDING_INSPECTION means only physical custody. Care case/goods/refund,
Inventory stock/outbox and other services' workflows remain untouched. UI/relay,
inspection judgment, shortages reconciliation and disposition are separate slices.

### CARE-RETURN-043 - Separate physical return custody from stock receipt

Accepted additive warehouse receiving observation, not reuse of stock_receipts.
Inventory has no authoritative retail-SKU to material/batch conversion in this
workflow. A single explicit deployment-approved receiving warehouse UUID pins
custody; this is not a warehouse catalogue lookup or proof of Shipping delivery.
Do not enable until the warehouse owner verifies that location/network routing.
Caller-supplied warehouse/actor/time are rejected. JWT EMPLOYEE and dedicated
RETURN_GOODS_VIEW/RETURN_GOODS_RECEIVE GLOBAL or matching WAREHOUSE grants apply;
Care reviewers/legacy stock-receipt staff gain no implicit authority. V36 seeds
catalogue only and leaves all role policy/assignments unchanged. PermissionSync
and refreshed short-lived tokens follow any later approved IAM assignment.

One immutable, final receiving observation records every approved retail case-line
count (zero shortage permitted, no count above approval, at least one positive)
and private reason. Shortages do not imply rejection/refund denial; excess/unknown
goods/corrections require separate reconciliation, not a different retry key.
Original actor/key/scope/count/reason identify replay; metadata audit commits with
receipt and successful reads/replays are audited. No raw key/JWT/reason enters the
returned receipt or metadata audit. UPDATE/DELETE guards and populated down guards
preserve evidence; DB ownership/admin and TRUNCATE privileges remain operational
controls, not something application triggers can protect against.

RECEIVED_PENDING_INSPECTION is physical custody only. No existing stock/batch,
reservation, snapshot/outbox, Shipping/Order/Care state, refund, payment or event
behavior is changed. Native API only; Care projection, warehouse relay/UI and
inspection/disposition remain separate additions. No live rollout is authorized
by this development slice. Existing V1 registration receipt stays immutable.

### CARE-RETURN-042 - Conservative employee inspection registration workbench

Accepted additive Web BFF/panel behind its own default-off gate. Case lookup owns
decision selection; callers do not enter or change warehouse, quantities, shipment
or financial facts. A missing registration response is not authoritative absence:
explicit first-registration confirmation and no unresolved browser marker are
required. Retained registration is displayed, not mutated or upgraded to custody.

Freeze original bytes/key/employee/scope in memory before dispatch. A Web Lock and
non-sensitive nonce (not business IDs or keys) coordinate tabs and survive loss of
the memory command; lost-original state is read-only until operator reconciliation.
Only a matched receipt and original nonce ownership clear that session's marker.
No auto retry, replacement key, persistent command storage or reset/takeover UI.
Unsupported secure storage/locks fail closed for mutation. This is a conservative
first workbench, not proof of browser navigation or physical warehouse acceptance.

### CARE-RETURN-041 - Reuse employee sessions for inspection registration

Accepted additive Identity relay before warehouse execution. Registration already
has an immutable provider contract and native VIEW/REVIEW#GLOBAL boundary; expose
only that capability through the existing identity-bff authentication mechanism.
Independent default-off gate, active DB principal recheck, strict command and
closed receipt validation are required. No new login, IAM role/grant, Inventory
secret in the browser, direct provider route or automatic mutation retry.

This is not delegation of warehouse execution to a Return reviewer. Physical
receipt requires reviewed warehouse routing/custody and execution authorization;
inspection results/disposition, stock and finance remain separate work. The Web
adapter/UI is not implied by Identity endpoint availability. Existing workflows
are preserved; changes to their responsibilities require separate consideration.

### CARE-RETURN-040 - Additive Inventory inspection request journal

Accepted within the owner's additive cross-service implementation direction.
Inventory owns immutable inspection registration; Care submits only a persisted
approved physical-return scope with an existing reverse-shipment association.
Dedicated peer credential and independent private listeners/native gates default
off. New Inventory migration 000010 adds its own table/function/trigger; no old
migration, inventory ledger, batch, reservation, snapshot, refund or Order flow is
rewritten. The local dev ref was checked and its latest Inventory migration is
000009; recheck version availability when merging concurrent branches.

Scope is case/decision/version/Order/shipment plus positive approved retail lines.
Retail SKU labels are not material/batch mappings and quantities are counts in the
approved Order scope, not grams or stock movements. REQUESTED is registration
only. This slice deliberately does not guess warehouse routing, physical receipt,
inspection judgments, food disposition, refunds or financial eligibility.

Original retry key and canonical scope hash identify one retained registration.
Different key or changed scope conflicts. Immutable evidence is never TTL-pruned;
down migration refuses populated journals. Native staff VIEW/REVIEW#GLOBAL uses
existing employee auth; attempt/read audit precedes provider access and carries
metadata only. No service credential, raw key, notes, addresses or amounts enter
the receipt. Network/malformed responses remain uncertain after possible commit.

Next additive slice: reviewed warehouse custody/routing and authenticated receipt/
inspection commands, separate result projection and delivery, then employee relay
and UI. Existing stock reversal, payment approval/refund and v1 event semantics
remain unchanged and require separate consideration if modification is needed.

### CARE-RETURN-037 - Conservative first-intake customer form

Accepted for separately gated implementation, not rollout. Add
`CARE_RETURN_CREATE_FORM_ENABLED=false` and `/care/returns/create`, requiring
existing Return/options/history/write flags. Restrict this MVP UI to the first
new intake per Order; any retained local record, including cancellation, routes
to history/support. Empty history is never remote absence/release proof. A
customer must explicitly affirm that this is a first new request, not recovery.

Keep original normalized command and retry key exclusively in RAM. Reserve one
opaque nonce in localStorage under an exclusive Web Lock before first POST;
the nonce is distinct from the business key and stores no customer/order IDs,
notes, file IDs, credentials or timestamps. This is browser-origin coordination,
not authorization, a business lock, proof or protection against cleared storage,
other devices or malicious clients. Missing safe browser locks/storage fails
closed. No automatic expiry or customer override for the marker.

Freeze one command; hide fields during attempts and retain identical retry data
on uncertain failures. Retry is explicit, respects throttling and never refreshes
or replaces the original command/key. Verify the same customer before writes and
after an Order-bound receipt; only then conditionally remove the matching marker.
Session changes conceal private views; pagehide/unmount discards volatile state
without clearing the marker. Lost original is recovery-only with staff review,
not a client-generated cancellation or replacement request. Browser warnings are
best-effort; the guard, not the warning, survives navigation/reload/close.

Use existing immutable RETURN_EVIDENCE flow. Only matching owned READY/CLEAN IDs
are attached; retries preserve upload phase keys and do not re-PUT after confirmed
storage. No raw URL/ID entry, scanner bypass or automatic deletion. No new reason
taxonomy, REST endpoint, IAM permission, native business/migration/financial/stock
change, live data/configuration change or feature activation. Real browser,
private storage/scanner, cross-account/device and full-service acceptance remain
release gates. Persisted encrypted command recovery is outside this conservative
MVP, not silently implemented with browser PII storage.

### CARE-RETURN-036 - Admitted customer write relay boundary

Accepted for separately gated Identity/Web relay only. Allow the exact admitted
POST `/returns/intakes` under existing customer Return roots, never legacy create.
Require independent default-off create flags plus existing Care/Return/history
flags at each relay. Reuse OIDC/identity-bff login, ACTIVE CUSTOMER DB recheck and
pinned-origin Web writes; no permission seed or Keycloak/login change.

Validate the bounded closed command while forwarding original UTF-8 bytes and
retry key unchanged once. No serialization, automatic retry, redirect following,
key generation/replacement, browser storage or remote absence inference. Accept
only a minimal 200/201 receipt bound to the input Order. Ambiguous/private/wrong
receipts are safe uncertain failures, not evidence of rollback. Preserve auth
cookie updates; upstream error details/cookies/location never pass through.

Customer form and original-envelope/lost-key retention policy remain a separate
slice. No native business change, migration, financial/refund/stock event, feature
activation, public native route, live data/config change or deployment.

### CARE-RETURN-035 - Separate admitted native customer intake ingress

Accepted for gated native implementation only. Add private default-off
`POST /api/v1/returns/intakes` instead of relaying legacy `/returns`, which can
operate without admission. Require the Order admission provider and durable
intent repository even for replay; reject legacy replay lacking an intent.
Startup also requires local history, staff OIDC, intake cancellation recovery
and cancellation proof gates. No new permission or automatic feature activation.

Accept a closed, duplicate-free, bounded command and original retry key. Reuse
the established intent/admission/atomic local commit workflow, never invent a
financial event or restock transition. Return a minimal versioned receipt with
persisted creation time only. Reload failure is uncertain, not rollback.
Durable identity survives ordinary idempotency expiry; identical terminal-case
replay cannot reopen or admit it again. Preserve the original command/key on
failure; lost identity requires recovery review, never an automatic new key.

Identity/Web write relay, customer form and browser retention policy are not
implemented or approved for release here. No migration, live data/config change,
public native route, refund execution, stock mutation or deployment.

### CARE-RETURN-034 - Customer intake observation relay and view

Expose CARE-RETURN-033 only through independently default-off Identity/Web read
allowlists and a manual customer page. Keep existing login and ACTIVE CUSTOMER
DB recheck; no new permission, seed, Keycloak mapper or direct public Care route.
New flags are IDENTITY_CARE_RETURN_INTAKE_HISTORY_ENABLED and
CARE_RETURN_INTAKE_HISTORY_ENABLED, in addition to existing Return/native gates.
They do not depend on enabling Order-backed preparation or admission writes.

Require the exact canonical order route, only a single canonical cursor and no
body. Bound responses to 64 KiB; reject duplicate/private fields, mismatched order,
unordered/duplicate/nonzero-invalid IDs, invalid local state or conditional case/
cursor. A continuation must move strictly beyond the requested cursor. Do not
reinterpret native metadata as admission confirmation, remote absence, eligibility,
financial receipt, release proof or permission to use a replacement key.

The page supports manual first-page lookup, refresh and next-page observations;
only committed owned cases get links. Empty and local-cancellation states retain
explicit uncertainty and support guidance. Abort/clear on edited order, ignore
superseded responses, abort on unmount and age out observations after 3 minutes.
No automatic retry/polling, browser persistence, create/evidence/cancel/release
controls, new money/stock event or rollout activation. Real browser/provider E2E
and original-envelope/lost-key recovery decisions remain release prerequisites.

### CARE-RETURN-033 - Native customer-owned local intake observations

Add an independent default-off native read to support future uncertain-intake
recovery without enabling create or deciding lost-key retry policy. Scope retained
intent metadata to verified customer and canonical order in SQL. Use a bounded
repeatable-read READ ONLY transaction and fixed 50-row pages with one sentinel/
canonical cursor. Do not load private payloads into the application; check intent/
case owner/order consistency before reflecting reserved IDs.

Return only immutable intake ID/time and local state. An owned committed case may
expose its existing case link. Local cancellation is not Order release; pending
intake may have reached Order even when no Care case exists. Always report Order
admission as NOT_QUERIED, with no provider calls or mutation. Empty and foreign/
absent order results are indistinguishable and never prove absence of remote work.
Legacy cases without retained intents remain outside this projection. A cursor
does not promise atomic history across concurrent requests.

No customer ID/key/hash/note/evidence/snapshot, money, cancellation reason, staff
identity, proof/outbox diagnostics or provider error is customer data here. Read
failures are safe dependency errors. This is not retry/cancel permission, refund
confirmation or a replacement-key recommendation. No new migration/grant,
Identity/Web relay, customer mutation, admission bypass or rollout activation.

### CARE-RETURN-032 - Owner-only preparation relay and customer view

Extend the existing customer Care Return relay, not legacy Order Return creation.
Independent default-off Identity/Web options gates are required in addition to
their existing Return gates and the native Care preparation gate. Existing OIDC
and identity-bff sessions remain unchanged; Identity rechecks ACTIVE CUSTOMER
against its DB and derives the private Care identity/token. No new IAM permission,
seed, direct public Care/Kong route or browser credential persistence is needed.

Exact GET only, canonical nonzero order UUID, no query/body. Validate the bounded
closed projection, duplicate JSON keys, order binding, line identity/quantities
and timestamps at both relays. Reject quantities outside JavaScript safe integers.
Upstream errors are normalized to safe status-bound codes, never private state or
diagnostics; no redirects and no-store everywhere, including authentication errors.

The customer page is a manual preparation lookup, not a selectable Return form.
Show source timestamps and explicitly advisory Order-reported availability, which
may not include local/in-flight requests. Empty lines is a normal result. Editing
the ID clears/aborts the old lookup and superseded responses cannot replace the
current order. Discard the snapshot at capture + 3 minutes or eligibility expiry,
whichever occurs first. No automatic refresh/retry, local/session storage, new
case, evidence upload, hold, financial event or refund promise. Browser interaction
and full-stack/provider acceptance remain release gates; create stays blocked.

### CARE-RETURN-031 - Owner-only read preparation for future customer Return intake

Provide a native, independently default-off preparation read backed by the already
implemented Order return-context contract. It does not enable customer create
relay/UI or waive historical/lost-key, real scanner, storage, browser or production
gates. Trusted ingress supplies the verified customer identity; do not accept a
browser-selected customer, refund ceiling, warehouse/address or snapshot.

Use the same source identity/freshness/window/shipping/line validation as Create,
without changing Create's replay/admission semantics. Ownership is checked before
private policy. If the provider rejects eligibility before returning ownership,
normalize not-found/conflict to 404 so a foreign ineligible order is not revealed.
Unexpected provider failures become safe dependency-unavailable, not voucher-like
business rejection or private errors. Known-owner expiry remains a safe conflict.

Expose only version/order ID/source timestamps, supported request resolution and
limits, and minimal lines with Order-reported remaining quantity. Omit fully
committed lines; exhausted reads return an empty array. Never expose customer/
contact/pickup/destination/warehouse/parcel, currency/refund ceilings or raw Order
context. This is advisory data, NOT a reservation, final eligibility or refund
quote. Local/unconfirmed cases and races may change availability; actual Create
still revalidates and uses the existing quantity/admission transaction protections.

CARE_RETURN_INTAKE_OPTIONS_ENABLED=false requires a configured Order origin and
reader credential when enabled. Read-only route rejects query/body and caches
nothing. No Care intent, admission, case/hold/evidence/audit/outbox/financial/stock
write is authorized by this customer read. No new permission, migration, Identity
or Web endpoint, public Kong route or activation is included in this slice.

### CARE-RETURN-030 - Independently gated employee pickup relay and workbench

Expose CARE-RETURN-029 through the existing Identity employee session relay and
Web BFF, not a new login or browser service credential. Identity rechecks active
EMPLOYEE in its DB and exact GLOBAL VIEW/DECIDE claims. Use existing grants only;
no role-name bypass, IAM seed or Keycloak change. Add independent default-off
IDENTITY_CARE_STAFF_PICKUP_RECOVERY_ENABLED and ADMIN_CARE_PICKUP_RECOVERY_ENABLED
under the existing parent Return gates, without activating native recovery.

Allow only case-bound GET pickup-recovery and POST pickup-recovery/retry, no query
or identity/snapshot overrides. Cookie writes require trusted Origin. Bound JSON
and validate duplicates, revision, reason and one command key; keep the original
valid body/key. Forward only trusted session to Identity and validated employee
bearer to Care, never caller actor/internal headers. Reject redirect/private or
malformed success, enforce UUID/state/revision/attempt/timestamp/failure-code and
status-code consistency, and retain only safe errors with bounded Retry-After.

Use a persistent workspace sibling panel with manual case UUID lookup/refresh.
No retry until a reviewed failed job is loaded, reason and explicit reconciliation
are confirmed, and DECIDE is available. Freeze the command/case/decision/key while
uncertain, block conflicting input/duplicate submission, and offer only explicit
identical replay or status refresh. Bind receipts to the original decision; clear
the uncertainty only on a valid receipt or confirmed reference. Do not auto-retry,
persist commands in browser storage or imply a physical pickup/refund from 202.
Warn on unload, but do not claim real browser navigation/unload/cookie acceptance.
Lost page/key takeover, real provider/deployment and financial/Inventory contracts
remain separate gates. All rollout defaults remain false.

### CARE-RETURN-029 - Native employee pickup reconciliation and reviewed retry

Complete the operator-recovery gap from CARE-RETURN-028 without inventing shipment
receipt, inspection or financial contracts. Provide a metadata-only audited status
read and a reasoned, revision-bound retry for existing REVIEW_REQUIRED jobs.
Require actual EMPLOYEE JWT and exact GLOBAL VIEW for read, plus GLOBAL DECIDE
for retry, matching physical-return approval authority. Trusted gateway identity
headers alone cannot satisfy the employee requirement. Do not add grants or a
role-name bypass; no Keycloak/Identity migration is needed for these permissions.

CARE_RETURN_PICKUP_OPERATIONS_ENABLED remains independently false and fails
startup validation if enabled without configured OIDC and pickup recovery. Routes
are native/private only; Identity/Web relay and operator UI are a separate task.
Only the existing immutable decision/package/address/Shipping key may be retried.
No historical enqueue or client-supplied replacement snapshot is authorized.

Lock case then job in the same order as shipment attachment. Require the exact
job revision, REVIEW_REQUIRED and an approved/partially-approved case. Atomically
renew eight automatic attempts with actor/reason audit and a hashed 24-hour
idempotency record. Exact replay projects current state, including terminal
confirmation; it never resets again. After record expiry the old revision still
cannot reset a job. Competing retry/confirmation cannot reopen a completed job.
No remote effect occurs in this transaction. Reads fail closed when access audit
cannot commit. Keep no-store projections free of lease tokens, customer/address,
raw retry keys/reasons and private provider error strings. A 202 is acceptance,
and CONFIRMED means reference attached, not collected/inspected/refunded goods.

### CARE-RETURN-028 - Durable recovery of reverse shipment creation

Retain one pickup job atomically with each NEW immutable physical-return decision.
Do not backfill historical approvals or infer receipts from an outbox record.
Preserve the synchronous command and its existing response contract; an opt-in
background worker uses the same persisted decision, address snapshot, package
identity and Shipping idempotency key. No decision re-evaluation or monetary/
Inventory side effect is authorized. Shipping continues to own shipment truth.

The worker is separately default-off (CARE_RETURN_PICKUP_RECOVERY_ENABLED=false).
Claim one job with SKIP LOCKED and a 30-second token lease, bound remote work to
10 seconds, and persist retry with exponential backoff (2-256 seconds). At most
eight automatic attempts, including crashed claims, are permitted. Non-retryable
upstream 4xx except 408/429 require review immediately. Keep only allowlisted safe
failure codes, never upstream messages, addresses, keys or tokens in job errors.
Lease-fenced failure cannot overwrite concurrent confirmation. Successful reference
attachment, case/hold revision and terminal job confirmation commit together.

Retain job identity/results, check guards in startup Verify, and refuse rollback
with retained jobs. No job reset API, historical enqueue, scheduler activation or
live acceptance is included. Existing staff replay remains available under its
original authorization/idempotency rules; the eight-attempt bound applies to the
automatic worker, not to explicit authorized commands. Review-required jobs need
case/provider reconciliation before any separately approved operator recovery.
Versioned financial decision events, inspection, refund execution, real browser
and production acceptance gates remain unresolved and unchanged.

### CARE-RETURN-027 - Layered Web HTTP verification without browser claims

Keep the real Next HTTP/BFF boundary testable independently of unavailable
computer automation. Use only synthetic loopback identity/session/provider facts
and explicitly separate this evidence from actual Identity/Care/Order acceptance.
Check byte-identical retry, one synthetic effect, auth/scope-capability denial,
Origin and header isolation, exact receipt projection and reviewed revision.
The fixture is scripts-only, never a production route or alternative login mode.
Do not expose raw reasons/keys in receipt diagnostics or persist browser commands.

Test processes own their random ports/output and must stop their exact child
trees, preserve existing development services and restore generated route imports.
Test-output overrides cannot apply in production. Browser interaction remains an
open gate; no financial, stock, IAM or rollout decision follows from this suite.

### CARE-RETURN-026 - Actual two-process cancellation recovery verification

Verify the accepted cancellation policy with real Care/Order HTTP handlers and
their own PostgreSQL persistence in separate Go processes. Synthetic encrypted
Order fixtures and an ephemeral signed staff JWT issuer are test inputs only.
Do not replace the Order command or Care proof with copied success responses.
Inject only a pre-commit interruption, unavailable proof transport and lost receipt
after the real Order commit. Require durable restart/backoff recovery and terminal
rejection of late Care case/Order admission attempts. Replay must preserve exactly
one cancellation audit/job/tombstone per intake.

Correct the compatibility failure found by this contract: accept Identity's
WAREHOUSE/BRANCH/CHANNEL grant shapes (retain legacy DEPARTMENT parsing) without
authorizing scoped Care operations. Only GLOBAL grants produce Care capabilities.
Unrelated valid scoped grants must not turn an otherwise valid token into 401;
wrong Care scope is 403 and malformed/unknown scope is still rejected as 401.

This narrows the handler/persistence acceptance gap from CARE-RETURN-025, not the
browser, full server/image startup, broker or production cutover gates. All
runtime feature defaults remain off; no live DB or IAM/provider credential is used.

### CARE-RETURN-025 - Independently gated employee cancellation relay/UI

Implement the next authorized staff slice using existing VIEW/REVIEW#GLOBAL.
Reuse the existing employee identity-bff/OIDC-cookie login; no new token, Keycloak
mapper, permission grant or IAM migration is introduced. Identity validates the
active employee principal and exact GLOBAL grants before forwarding its bearer.
The private Order command and Care proof credentials never enter the browser.

Require separate default-off Identity/Web flags in addition to the parent Return
flags. Only exact cancellation/read/retry paths are allowlisted. Strict bounded
command/projection validation, Origin checks for cookie writes, no redirects,
redacted errors and no-store responses apply. UI takes an inspector-provided UUID,
does not invent a queue, requires reason/confirmation, preserves uncertain body/key
in memory and never equates 202/404 with Order release. REVIEW_REQUIRED retry is
explicit and revision-bound. Confirmed jobs have no retry action.

This supersedes earlier missing-relay/UI notes, not historical cutover, lost-key
policy or browser/two-service cancellation acceptance. No feature is enabled in
live configuration and no stock/refund capability is added.

### CARE-RETURN-024 - Authorized cancellation and durable release jobs

Implement the next backend slice of CARE-RETURN-022/023 behind independent,
default-off gates. Explicit OIDC EMPLOYEE identity plus VIEW and REVIEW at GLOBAL
scope authorizes cancellation and reviewed retry, matching existing review/closure
authority. Reads require VIEW. No role shortcut, new grant or gateway-asserted
employee identity is accepted. Identity/Web relay support remains a next slice.

Care 000010 atomically queues release with the existing terminal cancellation
and audit. Retain the job; do not delete it or backfill historical fences silently.
Order's dedicated command fetches the private exact Care proof before applying
its existing 000017 tombstone/reconciliation under the Order lock. Require the
verified-hold mode with legacy writers disabled and auto-completion off.

PENDING is uncertainty, not release. Only an exact version/case/order/CONFIRMED
receipt establishes confirmation. Poll with a single 30-second lease, up to eight
attempts and exponential backoff; conflicts and exhaustion require operator review.
Reason, expected revision and a hashed idempotency key make manual retry auditable
and replay-safe. The 24-hour retry-key record is not a substitute for revision
checks. Confirmed jobs are terminal. Never modify stock, execute refunds or infer
remote release from absence/timeout. Historical exact cancellation identity still
applies; lost original keys require a separately approved recovery policy.

Read and command credentials are distinct and private. Production activation,
browser acceptance and a full real cancellation E2E remain unapproved.

### CARE-RETURN-023 - Private cancellation proof and Order tombstone

Implement the next internal slice of the accepted cancellation policy. Care
exposes a default-off, no-store, dedicated-credential read of the immutable local
cancellation at /api/v1/internal/returns/{caseID}/intake-cancellation. Return only
the canonical case/Order/customer IDs, version, request digest, Order journal retry
digest and cancellation time; never actor/reason/evidence or the raw client key.
The retry digest equals SHA256(ASCII Care key hash): the Care key hash is already
the header sent to Order, which hashes it again. Missing proof/404 is not release.

Order's internal reconciliation primitive must read that exact authenticated
proof. No caller-supplied cancellation body is trusted. Strict bounded JSON rejects
duplicates, unknown fields, wrong identity/version/types/hash/time, oversized
bodies, redirects and unavailable responses. HTTPS is preferred; private cleartext
needs explicit opt-in. The Care proof token must differ from gateway, hold and
Order read/write credentials. Both runtime rollout and public creation stay off.

Order migration 000017 retains an immutable cancellation tombstone even when no
admission arrived. Under the same Order row lock used by admission/completion,
bind owner/key/request/case, reject known case proofs or CONFIRMED admissions,
transition only the matching PENDING admission to CANCELLED and recompute the OR
of other active cases/pending admissions. Unexplained derived-barrier drift fails
closed. Cancellation, admission transition and derived barrier commit atomically.
Identical proof replay is stable; changed replay conflicts; late admissions and
case-hold resurrection are rejected. There is no TTL or absence-based release.

This is not a staff cancellation command, public release endpoint or recovery
worker. Reconciliation requires verified-hold mode and disabled auto-completion;
historical/legacy barrier reconciliation and cutover/drain remain prerequisites
(one boolean cannot identify overlapping untracked historical holds). No flags,
seeds, Web operations, money/stock effects or production deployment are enabled.
Next implement the explicitly authorized staff command and durable retry/status
orchestration across the Care fence and Order reconciliation, then browser/broker
and live deployment acceptance. Existing gates are not waived by local tests.

### CARE-RETURN-022 - Explicit intake cancellation policy and local fence

Policy accepted by the project owner on 2026-12-03: resume only the original
retained request/case/evidence identity. An authorized staff cancellation requires
a reason and audit; timeout, expiry or an absent Care case never authorizes an
automatic release. Order may release only the exact cancelled admission after
verifying a durable Care cancellation and excluding concurrent case creation.
Other pending admissions and active/legacy holds remain blocking.

Implemented foundation: migration 000009 installs a terminal per-intent fence and
an immutable cancellation journal. A real row update serializes cancellation with
case insertion, including stale database snapshots and older insert paths. Case
creation wins OR cancellation wins, never both. The repository primitive stores
actor/reason/hashed retry key and audit atomically; identical replay is stable,
changed replay conflicts, committed/legacy cases cannot be cancelled here. Frozen
intent identity/payload is not replaced. No local TTL or automatic release exists.

This is not yet a usable staff cancellation operation. No API/UI, permission seed,
retry worker, Order write, cancellation proof endpoint/event or financial/stock
effect is exposed. The persistence primitive does not authenticate an actor; a
future entrypoint must authorize exact permission/scope and verified identity.
The inspector reports CANCELLED_LOCAL and NOT_QUERIED, never Order release.
Next implement authenticated exact proof, Order's retained cancelled-admission
tombstone (rejecting late admission writes), safe OR-based barrier recalculation,
then the authorized staff recovery operation and cross-service race tests. Do not
enable public creation/auto-completion from this local foundation alone.

### CARE-MEDIA-016 - Exact-candidate ClamAV scanning (implemented, acceptance-gated)

Allow explicit SCANNER_MODE=clamav without weakening the production noop rejection.
Stream only the pre-registered verified candidate, never a user path/URL. Bind the
S3 GET to its recorded ETag and compare actual byte count/SHA-256 with SnapshotTo's
result. Require one exact complete clean response before PublishFinalization;
detection, malformed/oversized/multiple replies, source mismatch and daemon failure
all fail closed. Ticket attachments now distinguish a confirmed detection
(422 MEDIA_UNSAFE, remove the file) from an unavailable or inconclusive scan
(503 MEDIA_SCAN_UNAVAILABLE, retry completion). Other purposes retain the original
503 on scanner failure. No raw daemon findings are exposed.
This slice does not persist an INFECTED state, change already-completed files or
extend the upload window. Unpublished candidates retain existing cleanup ownership.

Use bounded time, four in-flight scans per process, cancellation and bounded reply
size. Prefer Unix sockets. Native clamd TCP is unauthenticated/unencrypted: explicit
opt-in and a trusted private network are mandatory. PING/VERSIONCOMMANDS startup
checks prove reachability/capability only. Official definition freshness, scan and
decompression limits, engine updates, private storage and deployment acceptance
remain operational gates. A harmless custom-signature daemon test is not equivalent
to testing official malware definitions or authorizing production rollout.

### CARE-RETURN-021 - Read-only intake reconciliation (implemented)

Provide an internal DB-operator CLI, not a staff API/session, to inspect retained
Care create intents without changing them. Run under a restricted SELECT-only
database account. Each report uses a bounded repeatable-read READ ONLY transaction,
at most 100 rows plus one cursor sentinel, and a fixed metadata projection. Do not
print customer IDs, notes, addresses, file IDs, key/request hashes, payloads, raw
provider errors or database credentials. Order/case IDs remain sensitive operational
identifiers and the report is not public data.

Distinguish missing local cases, evidence no longer ready, latest proof gaps and
unpublished/retried hold events. Always label Order admission state NOT_QUERIED:
neither a missing Care case nor successful publication proves Order absence,
confirmation or release. Readiness is only a local observation, not a reservation,
quantity/eligibility guarantee or authority to cancel. There is no retry worker,
cancel/release command, new grant, permission seed, migration or REST endpoint.
Operator cancellation policy and cross-service reconciliation remain unresolved.

### CARE-RETURN-020 - Durable Care intake identity (implemented, release-gated)

Care migration 000008 retains immutable create intents, keyed by customer and
SHA-256 of the client retry key. Freeze the validated Order context, case/line UUIDs,
request digest and original timestamps BEFORE the first Order admission write.
Retain the existing digest semantics for legacy idempotency compatibility. The raw
retry key is omitted from the intent JSON. The payload contains private snapshots
and must receive the same DB access/backup protection as existing Return records.

When CARE_RETURN_ADMISSIONS_ENABLED is true, use a dedicated writer credential and
require a matching versioned admission receipt before creating the case. Replay
the original identity on uncertain responses; do not re-read context that the own
admission now blocks. First admission still revalidates eligibility inside Order's
transaction. A committed case wins even after ordinary key expiry or closure.
The intent lock serializes Care commits; case/evidence/audit/hold/outbox are atomic.
Turning off the gate never bypasses an existing pending intent into legacy create.

No TTL, cancel, silent retry-key replacement or automatic absence-based release.
Preflight evidence readiness is not a reservation: expiry, cleanup, competing file
attachment or quantity conflicts can still prevent the local commit and leave a
retained pending Order barrier. Operator cancellation/reconciliation remains an
explicit unresolved release gate. No public create relay/UI or auto-completion is
enabled. Historical cases, rolling-version intake drain, broker cutover, real
scanner/private storage and browser/E2E acceptance remain mandatory.

### CARE-RETURN-019 - Order admission foundation (implemented, release-gated)

Reserve completion exclusion durably in Order before a future Care intake commit,
using a dedicated internal writer credential, expected customer, proposed case UUID,
canonical request SHA-256 and customer-scoped hashed idempotency key. No reservation
expiry or automatic release on timeout/404 is safe. Only exact verified Care hold
proof can confirm the matching admission; all pending admissions remain blocking.
Order completion and admission serialize on the same row. This decision implements
the Order-side primitive only; it does not wire Care Create, enable auto-completion,
ratify orphan cancellation, execute money or bypass production acceptance gates.

### CARE-RETURN-018 - Explicit rejection closure (implemented, release-gated)

Staff holding VIEW and REVIEW at GLOBAL scope may explicitly close only a REJECTED
case with a required note, expected revision and idempotency key. Use the existing
review capability because closure neither changes the rejection decision nor grants
money/stock authority. CLOSED cannot reopen through START_REVIEW. Transactional
history/audit/hold proof/outbox are mandatory; Order clears its barrier only after
proof verification and only when no other case is active. Keep all rollout flags
off; this does not resolve the asynchronous admission/finalization gap or establish
an appeal-window policy or financial completion workflow.

| Status | Meaning |
| --- | --- |
| `ACCEPTED` | May be implemented by Care without another design decision. |
| `PROPOSED` | Recommended direction, but another service/team or product owner must ratify it before dependent implementation is released. |
| `DEFERRED` | Intentionally excluded from the current delivery scope. |
| `SUPERSEDED` | Replaced by a newer decision; retained for history. |

Policy values in this document are initial defaults, not magic constants. They must be represented by named configuration or policy records when the value can change without altering a domain invariant.

## 2. Architecture decisions

| ID | Status | Decision | Rationale and consequence |
| --- | --- | --- | --- |
| `CARE-ADR-001` | `ACCEPTED` | Use Go and Clean/Hexagonal architecture. | Matches the service ecosystem and keeps domain/use cases independent from HTTP, PostgreSQL, Kafka, and S3. |
| `CARE-ADR-002` | `ACCEPTED` | Use PostgreSQL 16 instead of MongoDB. | Transactions, constraints, money, state machines, audit, idempotency, inbox/outbox, and optimistic concurrency are primary requirements. Older MongoDB diagrams are superseded for MS-06. |
| `CARE-ADR-003` | `ACCEPTED` | Care owns a private `care_db`; no cross-service database access. | Preserves bounded contexts. External data is obtained by contract and stored only as IDs/minimum snapshots. |
| `CARE-ADR-004` | `ACCEPTED` | REST is the north-south API. Care initially acts as a gRPC client only. | No confirmed synchronous consumer currently requires a Care gRPC server. |
| `CARE-ADR-005` | `ACCEPTED` | Use Kafka with CloudEvents, transactional outbox, inbox deduplication, bounded retry, and DLQ. | Prevents dual-write loss and duplicate side effects. |
| `CARE-ADR-006` | `ACCEPTED` | Do not introduce Redis in MVP. | PostgreSQL is authoritative; caching is added only after measurement or a coordination requirement. |
| `CARE-ADR-007` | `ACCEPTED` | Do not introduce Temporal in MVP. | Explicit state machines plus inbox/outbox are sufficient for the first workflow. Re-evaluate only when retry/timer/compensation complexity proves material. |
| `CARE-ADR-008` | `ACCEPTED` | IDs are application-generated UUID v7-compatible values; timestamps are UTC. | Time-ordered IDs work well with PostgreSQL indexes and do not expose sequence volume. |
| `CARE-ADR-009` | `ACCEPTED` | Money is integer minor units plus ISO currency. | Floating-point money is forbidden. Care accepts authoritative refundable ceilings rather than reconstructing financial allocation. |
| `CARE-ADR-010` | `ACCEPTED` | Authorization is permission-and-scope based. | A role name alone does not prove access to a specific ticket, order, case, file, or packing video. |

## 3. Media decisions

| ID | Status | Decision | Rationale and consequence |
| --- | --- | --- | --- |
| `CARE-MEDIA-001` | `ACCEPTED` | Media is an internal Care module, not a separate microservice. | Avoids network consistency and operational overhead while only Care is in scope. |
| `CARE-MEDIA-002` | `SUPERSEDED` | Use MinIO locally and S3-compatible private object storage in production. | Superseded by `CARE-MEDIA-010` after official MinIO Community container images became unavailable. |
| `CARE-MEDIA-003` | `ACCEPTED` | Frontend uploads binary directly using a short-lived presigned session. | Care avoids proxying large multipart bodies and duplicate bandwidth. |
| `CARE-MEDIA-004` | `ACCEPTED` | Business APIs accept immutable `file_id`, not binary bodies or arbitrary URLs. | Enables ownership, purpose, scan, retention, and provider-independent checks. |
| `CARE-MEDIA-005` | `ACCEPTED` | Private access URLs are generated after authorization and expire after 10 minutes by default. | URLs are capabilities and must not become long-lived identifiers. Config: `MEDIA_ACCESS_URL_TTL=10m`. |
| `CARE-MEDIA-006` | `ACCEPTED` | Upload sessions expire after 15 minutes; unattached uploads are cleanup candidates after 24 hours. | Limits leaked upload capability and orphan cost. Config: `MEDIA_UPLOAD_URL_TTL=15m`, `MEDIA_ORPHAN_TTL=24h`. |
| `CARE-MEDIA-007` | `ACCEPTED` | A file must be verified and have a clean scan result before attachment. | Client-declared MIME/size/checksum are not authoritative. In non-production, a clearly labeled no-op scanner may be used; production must fail closed. |
| `CARE-MEDIA-008` | `ACCEPTED` | Packing video is not a Care media record. | Fulfillment owns the video and issues its own short-lived access URL. Care stores only access audit/case reference, never the video URL. |
| `CARE-MEDIA-009` | `PROPOSED` | Retention is policy-driven; physical deletion is disabled until legal/product retention is ratified. | Prevents accidental evidence destruction. Cleanup may remove never-attached orphan objects only. |
| `CARE-MEDIA-010` | `ACCEPTED` | Use pinned SeaweedFS in S3-compatible mode for local development and private S3-compatible object storage in production. | Preserves the S3 contract and provider portability without relying on unavailable MinIO Community images. Internal storage and client-facing signing endpoints are configured separately. |
| `CARE-MEDIA-011` | `ACCEPTED` | The original upload session deadline is immutable and cannot be extended by idempotent replay. Never-attached records become `EXPIRED` at orphan TTL, then their object is removed before the record becomes `DELETED`. | Prevents upload capability renewal and makes cleanup retry-safe. Attached evidence is excluded; failed object deletion leaves an `EXPIRED` tombstone for the next worker poll. |
| `CARE-MEDIA-012` | `ACCEPTED` | Confirmed by the project owner on 2026-11-30: retain the internal Care Media Module for the current delivery. Prioritize real malware scanning, verification from actual object bytes, and protection against overwriting verified evidence, followed by isolated storage and browser verification. | Do not treat `noop`, client-supplied checksum metadata or image optimization as proof of a clean, immutable file. Pending, failed or unavailable verification must not permit attachment or new access issuance. Scanner product/transport and finalization mechanics still require implementation design; no production guard is relaxed. |
| `CARE-MEDIA-013` | `PROPOSED` | Reconsider shared Media Service integration only after its owner ratifies a contract covering private objects, owner/purpose verification, authoritative scan results, immutable finalized content, resource binding, short-lived authorized access and retention. | A future migration must preserve existing Care file references and audit/evidence associations. Media would own storage/scanning/file lifecycle; Care would retain Ticket/Return relationships, business authorization and audit. No shared-service rewrite or data migration is authorized by the current delivery decision. |

Initial upload limits:

| Purpose | Allowed files | Count per operation | Limit per file | Notes |
| --- | --- | ---: | ---: | --- |
| `RETURN_EVIDENCE` | JPEG, PNG, WebP; MP4 | 5 images and 1 video | image 10 MiB; video 100 MiB | Total operation limit 150 MiB. |
| `TICKET_ATTACHMENT` | JPEG, PNG, WebP, PDF; MP4 | 5 files | document/image 10 MiB; video 100 MiB | Executables and archives are rejected. |
| `REVIEW_MEDIA` | JPEG, PNG, WebP; MP4 | 5 images and 1 video | image 10 MiB; video 100 MiB | Phase 2; media can be moderated independently. |

These are policy defaults: `MEDIA_MAX_*` configuration. Storage-side policy and post-upload verification must both enforce them.

## 4. Ticket policy decisions

| ID | Status | Decision | Rationale and consequence |
| --- | --- | --- | --- |
| `CARE-TICKET-001` | `ACCEPTED` | MVP accepts registered customers only. | Guest tickets are unsafe until OTP/proof-session ownership is defined. Guest support remains a requirement gap, not silently implemented. |
| `CARE-TICKET-002` | `ACCEPTED` | Use states `NEW`, `TRIAGED`, `ASSIGNED`, `IN_PROGRESS`, `WAITING_CUSTOMER`, `WAITING_INTERNAL`, `RESOLVED`, `CLOSED`. | Separates intake, ownership, work, waiting, resolution, and final closure. |
| `CARE-TICKET-003` | `ACCEPTED` | Public messages and internal notes are different entities, tables, repository APIs, and DTOs. | A discriminator column alone creates an unacceptable leakage risk. |
| `CARE-TICKET-004` | `ACCEPTED` | First-response target is 4 elapsed hours; resolution target is 48 elapsed hours for normal priority. | Simple MVP clock; configuration may vary by priority/category. No claim of business-hours support until a calendar is implemented. |
| `CARE-TICKET-005` | `ACCEPTED` | `WAITING_CUSTOMER` pauses resolution SLA; `WAITING_INTERNAL` does not. First-response SLA never resets. | Internal handoff must not hide delays. All pause/resume timestamps are audited. |
| `CARE-TICKET-006` | `ACCEPTED` | A resolved ticket may reopen for 7 days; a closed ticket creates a linked follow-up instead. | Keeps final closure stable while preserving continuity. Config: `TICKET_REOPEN_WINDOW=168h`. |
| `CARE-TICKET-016` | `ACCEPTED` | An owner reply atomically updates ticket revision/activity; WAITING_CUSTOMER resumes IN_PROGRESS and resolution SLA. RESOLVED reopens within the configured 7-day window; otherwise return 409 and offer a new Ticket. CLOSED rejects messages. | Preserve first-response completion and breach history; resolution completion is cleared on reopen without extending its authoritative deadline. Replay creates no duplicate message/history/audit/outbox. Follow-up linking remains a later extension. |
| `CARE-TICKET-007` | `ACCEPTED` | Assignment and transitions use optimistic concurrency. | Competing agents receive a conflict rather than silently overwriting ownership/state. |
| `CARE-TICKET-008` | `PROPOSED` | Initial categories are `ORDER`, `PAYMENT`, `SHIPPING`, `PRODUCT_QUALITY`, `RETURN_REFUND`, `ACCOUNT`, `OTHER`; priorities are `LOW`, `NORMAL`, `HIGH`, `URGENT`. | Product/operations must ratify queue ownership and escalation mapping before Agent Queue release. |
| `CARE-TICKET-009` | `DEFERRED` | Multi-channel identity merge and outbound channel delivery. | Phase 2; MVP supports in-app/web API conversation and delegates notifications. |
| `CARE-TICKET-010` | `DEFERRED` | AI triage, summaries, drafts, and knowledge assistant. | No AI path may bypass authorization or human approval; implement after Phase 2 governance. |
| `CARE-TICKET-011` | `ACCEPTED` | Staff queue and detail reads require `care.tickets.read`; reading the complete staff detail is audited as `TICKET_CONTEXT_VIEWED`. | Keeps read access independent from future mutation permissions and records access to internal notes and sensitive ticket context. Gateway-provided permissions are trusted only after the internal token is validated. |
| `CARE-TICKET-012` | `ACCEPTED` | Self-claim uses `care.tickets.claim`, a required reason, idempotency, and `expected_version`; server identity is always the assignee. MVP self-claim may move either `NEW` or `TRIAGED` directly to `ASSIGNED`. | Prevents a caller from supplying an arbitrary staff identity and makes concurrent claims deterministic. The direct `NEW` claim is safe because category, default priority, and SLA are established at creation. Assign/reassign to another staff member or queue remains gated on a ratified staff-directory and queue-taxonomy contract. |
| `CARE-TICKET-013` | `ACCEPTED` | Creating an internal note requires `care.tickets.notes.write`; the note is persisted separately, audited by ID/author only, and its content is not emitted through outbox/notification events. | Enforces the public/internal data boundary and minimizes leakage through logs, audit payloads, Kafka, and customer DTOs. |
| `CARE-TICKET-014` | `ACCEPTED` | State changes require `care.tickets.transition`, `expected_version`, idempotency, and a reason. Except for unassigned `NEW -> TRIAGED`, the actor must be the assigned staff member. | Prevents a general permission from bypassing dynamic ticket ownership. Transitions update history, audit, outbox, lifecycle timestamps, and resolution-SLA pause/completion in one transaction; Manager override remains a future distinct permission. |
| `CARE-TICKET-015` | `ACCEPTED` | A staff public reply requires `care.tickets.reply`, assignment to the actor, and idempotency. Care stores an in-app `STORED` message, completes first-response SLA, and emits metadata only. | Customer ticket detail can show the reply immediately without leaking message content through audit/Kafka. Email/push delivery and later delivery-status changes remain blocked on the Notification Service contract. |
| `CARE-TICKET-016` | `ACCEPTED` | Care polls active, unpaused SLA milestones and emits one near-breach event within the configurable `SLA_NEAR_BREACH_WINDOW` and one breached event after the deadline. Alert timestamps and outbox rows are committed atomically with row locks. | Multiple service instances cannot emit duplicate logical alerts. Events contain routing metadata only; Notification owns eventual staff delivery. Completed, paused, resolved, and closed milestones are not alerted. |

## 5. Return and refund policy decisions

| ID | Status | Decision | Rationale and consequence |
| --- | --- | --- | --- |
| `CARE-RETURN-001` | `ACCEPTED` | Simple self-service order cancellation remains in Order Service. Care handles return/refund cases and later escalated cancellation cases only. | Avoids duplicate ownership of the order lifecycle. |
| `CARE-RETURN-002` | `ACCEPTED` | Default return-request window is 48 hours from authoritative `return_eligible_at` supplied by Order. | Matches the current D2C contract and perishable-product context. Config: `RETURN_REQUEST_WINDOW=48h`. Product may change this policy without changing the data model. |
| `CARE-RETURN-003` | `ACCEPTED` | MVP supports return-and-refund and refund-without-return; exchange/resend is deferred. | Avoids replacement-order, inventory reservation, shipping, and price-difference saga in the first release. Existing `RESEND_NEW_BOX` event values must not be used by MVP. |
| `CARE-RETURN-004` | `ACCEPTED` | Refund-without-return requires Manager permission, reason, evidence, and explicit `return_required=false`. | Makes exceptions visible and auditable. No automatic value threshold is enabled by default. |
| `CARE-RETURN-005` | `PROPOSED` | Seller/fulfillment/shipping fault uses merchant-paid return shipping; customer-preference return uses customer-paid shipping when the policy permits it. | Shipping team/product must ratify label and reverse-shipment contracts. MVP may provide manual instructions until that integration exists. |
| `CARE-RETURN-006` | `ACCEPTED` | Returned food defaults to quarantine and is never automatically restocked. | Inventory owns inspection/disposition; food safety requires an explicit decision before any stock adjustment. |
| `CARE-RETURN-007` | `ACCEPTED` | If return is required, refund request begins only after a valid inspection result. If return is waived, it may begin after approval. | Keeps goods and money lifecycles independent while allowing evidence-only exceptions. |
| `CARE-RETURN-008` | `ACCEPTED` | Order/Payment supplies the authoritative refundable ceiling and allocation. | Care must not recreate discount, tax, coupon, loyalty, shipping, or multi-capture calculations. Approved amount cannot exceed that ceiling. |
| `CARE-RETURN-009` | `ACCEPTED` | Refund defaults to the original payment method. Loyalty refund is deferred until consent, conversion, and anti-double-refund contracts exist. | Reduces financial ambiguity and respects `BR-REFUND-03`. |
| `CARE-RETURN-010` | `ACCEPTED` | One actor with `care.return.approve`/Manager scope approves in MVP; dual approval is disabled. | Meets current business rule while preserving an extension point. Any later high-value threshold must be a policy plus a separate approval record. |
| `CARE-RETURN-011` | `ACCEPTED` | Rejected cases may be appealed/reopened within 7 days with new evidence; prior decisions remain immutable. Completed/refunded cases require a new linked appeal case. | Preserves audit history and prevents state rewrites. Config: `RETURN_APPEAL_WINDOW=168h`. |
| `CARE-RETURN-012` | `PROPOSED` | Care approves and tracks; Order orchestrates the cross-service refund flow; the existing Finance contract reports final refund outcome; Inventory owns inspection/disposition. | This best matches current HLD and schemas, but Order, Payment/Finance, and Inventory teams must ratify publisher/command ownership before implementation. Care never executes the refund. |
| `CARE-RETURN-013` | `PROPOSED` | Version the approved-return event before use. Include case ID, decision ID, order lines, quantities, approved amounts/currency, return-required flag, reason codes, actor, and timestamps. | The existing event is too coarse for partial return/refund and idempotent downstream work. |
| `CARE-RETURN-014` | `PROPOSED` | Care fetches an immutable Order return-context snapshot from `GET /api/v1/internal/orders/{order_id}/care-return-context` using a service credential. The response includes customer ownership, order/line identities and quantities, already-committed return quantities, eligibility timestamps/revision, a refundable ceiling per unit already allocated for discounts/tax and currency, pickup address, warehouse destination, and parcel dimensions. | This is the implementation assumption for the Care adapter, not an accepted Order contract. Per-unit ceilings prevent a partial-quantity decision from using the refund limit for an entire line. Care rejects client-supplied snapshots and fails closed when the provider is unavailable. Order must review and ratify the wire shape before integrated release. |
| `CARE-RETURN-015` | `PROPOSED` | After a persisted manager decision requiring physical return, Care requests a reverse shipment from Shipping using the separate return-shipment API, a stable idempotency key, fake carrier, zero COD, and shop-paid fee. | Shipping owns shipment state; Care stores only the reverse-shipment reference. The client has mock-based tests only until Shipping accepts the contract and a live integration test passes. |

## 6. Review policy decisions

`CARE-RETURN-017` — **IMPLEMENTED / RELEASE-GATED**: case-scoped hold revisions
use immutable proof readback, transactional outbox and monotonic Order projection;
Order's case barrier is OR across active cases, not last-event-wins. CLOSED and
COMPLETED release; rejection alone retains the barrier pending explicit closure
or appeal. This is a conservative implementation of the existing lifecycle, not
ratification of refund/inspection completion or permission to enable public
intake. Auto-completion remains forbidden with the new consumer until the
admission/finalization race is resolved and accepted. Historical cutover, close
command policy, broker operations and production acceptance remain explicit gates.

Limited provider implementation decision (owner confirmed 2026-11-30):
`CARE-RETURN-016` is **ACCEPTED** for the gated backend MVP only. Order supplies
`care-return-context.v1` for authenticated core D2C CUSTOMER VIETQR orders with
verified payment allocation and delivery, no merchandise/shipping discount,
no hold/active case/refund/reconciliation, within 48 hours of delivery (exclusive
end). Merchandise unit prices are ceilings, never a refund execution certificate;
shipping is excluded. Identity principal ownership is distinct from Profile ID.
Warehouse return destinations require explicit configuration; original verified
packing handoff measurements are reused, never fabricated. Missing data fails
closed. Product IDs absent from the commercial snapshot are not invented.
Order reports no Order-side committed return quantity in this MVP; Care remains
the sole return-quantity writer and enforces its existing transactional ledger.
Reconcile historical cases before enabling intake. This accepts only a restricted
subset of CARE-RETURN-014, not discounted/COD/multi-capture refund allocation,
Order case holds/events, financial orchestration or public UI release.

| ID | Status | Decision | Rationale and consequence |
| --- | --- | --- | --- |
| `CARE-REVIEW-001` | `ACCEPTED` | Review is Phase 2. | Ticket and return workflows have higher MVP priority. |
| `CARE-REVIEW-002` | `PROPOSED` | Order exposes `review_eligible_at` and eligibility reasons; Care does not couple to raw `DELIVERED` versus `COMPLETED` strings. | Resolves contradictory documents and centralizes order truth. Order team must ratify the query/event contract. |
| `CARE-REVIEW-003` | `ACCEPTED` | One review per customer and immutable `order_line_id`. A later purchase creates another eligible order line. | Provides a clear unique constraint and preserves verified-purchase evidence. |
| `CARE-REVIEW-004` | `ACCEPTED` | Review creation window is 30 days from `review_eligible_at`; edit window is 30 days from first publication. | Both values are configurable and edits do not reset the clock. |
| `CARE-REVIEW-005` | `ACCEPTED` | Rating is required; text is optional with maximum 2,000 Unicode characters. | Allows concise star ratings without forcing low-quality filler text. Content validation still applies. |
| `CARE-REVIEW-006` | `ACCEPTED` | Valid reviews publish after synchronous validation and clean-media checks; staff can hide/restore with reason. | Avoids a universal pre-moderation bottleneck. Flagged content may be held; no AI moderation in initial Phase 2. |
| `CARE-REVIEW-007` | `ACCEPTED` | Rating 1-2 is negative. It enters a Care queue but does not automatically create a ticket. | Avoids unwanted duplicate tickets; an authorized agent may create a linked ticket idempotently. |
| `CARE-REVIEW-008` | `ACCEPTED` | One current official reply per review; edits create versions and are audited. | Keeps the public conversation clear and traceable. |
| `CARE-REVIEW-009` | `ACCEPTED` | Public aggregate uses only `PUBLISHED` reviews; store sum and count, display average rounded to one decimal. | Hidden reviews must be removed from the public aggregate, and aggregates must be rebuildable. |
| `CARE-REVIEW-010` | `PROPOSED` | Public customer identity is a masked display name; avatar is shown only if the Profile privacy contract permits it. | Product/privacy must ratify exact masking and retention. Never expose order/contact data. |

## 7. Cross-service ownership proposal

This matrix is the recommended target and is not fully ratified until dependent teams accept their rows.

| Capability | Owner | Care responsibility |
| --- | --- | --- |
| Order ownership and line snapshot | Order | Query and store minimum timestamped snapshot. |
| Return/review eligibility | Order | Enforce returned result and reason; do not infer from browser data. |
| Return case and decision | Care | Authoritative owner. |
| Customer evidence metadata | Care | Authoritative owner; binary remains in object storage. |
| Packing video | Fulfillment | Request short-lived URL and audit access. |
| Reverse shipment | Shipping | Track returned projection/reference. |
| Inspection and disposition | Inventory | Request/consume result; never update stock directly. |
| Refund orchestration | Order (proposed) | Publish approved obligation and track correlation. |
| Refund execution | Finance/Payment contract owner (must be ratified) | Consume success/failure result only. |
| Financial ledger | Finance | Store only Care-side projection/reference. |
| Notification delivery | Notification | Publish notification intent/event; do not block transaction on delivery. |
| Identity and permissions | Identity/API Gateway | Enforce trusted claims and resource scope. |

## 8. Decisions still requiring ratification

Release work must not silently guess these contracts:

1. Exact owner and schema for refund command, execution, and final result (`CARE-RETURN-012`).
2. Reverse-shipment API/events and shipping-fee policy (`CARE-RETURN-005`).
3. Order Care-context/eligibility provider contract, including the proposed HTTP return context (`CARE-REVIEW-002`, `CARE-RETURN-008`, `CARE-RETURN-014`).
4. Versioned return-approved and inspection event schemas (`CARE-RETURN-013`).
5. Production evidence retention/legal-hold duration (`CARE-MEDIA-009`).
6. Agent queue category/priority/escalation mapping (`CARE-TICKET-008`).
7. Public review identity masking (`CARE-REVIEW-010`).
8. Shipping return-shipment endpoint and event contract (`CARE-RETURN-015`).

Until ratified, implement behind ports or feature flags and do not expose a misleading production-complete workflow.

## 9. Change procedure

For a changed decision:

1. Add a new row or mark the old row `SUPERSEDED`; do not erase history.
2. Record affected APIs, events, migrations, tests, and operational policy.
3. Update the technical design and delivery traceability.
4. Version external contracts when compatibility changes.
5. Add a migration/backfill/rollback plan before implementation.


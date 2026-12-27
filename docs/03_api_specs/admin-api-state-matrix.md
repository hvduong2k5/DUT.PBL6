# Internal Employee API State Matrix

Catalog SKU activation (contract 4.0.0, 2026-12-14). Explicit `ON_SALE` requires an ACTIVE D2C_WEB
price whose effective interval contains the current database time. Reject missing, future, expired,
superseded or other-channel prices with 422 `CATALOG_SKU_PRICE_REQUIRED`, keeping SKU state unchanged.
Show the safe error and let the employee configure a current Web price before retrying. Product
approval is unchanged, and PAUSED/DISCONTINUED or edits without saleStatus do not require a price.

Shipping timeline correction (2026-12-14). Normalize provider tracking results `STALE` to
`IGNORED_STALE` and `DUPLICATE` to `IGNORED_DUPLICATE`, with Vietnamese labels explaining that
the event was ignored. Retain the current shipment status. Unknown codes remain `UNMAPPED`.

Account audit correction (2026-12-14). Administrative account lifecycle actions record actor kind
`EMPLOYEE` and the target principal. Suspension/reactivation audit details include the previous and
resulting provisioning status and reason. Role revocation audit details include the affected principal,
role, scope, validity, status and version before and after the change.

### Procurement validation corrections (contract 3.0.0)

Valid employee JWTs may contain GLOBAL, WAREHOUSE, BRANCH and CHANNEL grants
issued by Identity. Unrelated valid grants do not cause 401; Procurement operations
still require their own exact GLOBAL or applicable WAREHOUSE permission. A known
employee with only unrelated/wrong-scope grants gets 403. Malformed grants remain 401.

Material create/edit reject normalized codes over 50 UTF-8 bytes and units outside
KG/G/GRAM/UNIT/PIECE with 400 before persistence. Web limits the code and offers only
supported units, showing validation errors without a success notification. This
tightens the previous 80-character/free-unit contract (major version 3.0.0).
New POs reject incompatible legacy material snapshots, and receipt creation rejects
unsupported units/codes or quantities not exactly representable by Inventory v1
before 201. Existing records are not rewritten; reconcile incompatible legacy
records explicitly, deactivate their material and provision a replacement with
verified Inventory mapping. Never truncate codes, assume L-to-KG or mutate old events.
Success/loading/empty/auth/retry states otherwise remain unchanged.

## CARE-RETURN-058-B2: native Inventory physical-completion command

POST `/api/v1/admin/inventory/return-inspections/{requestID}/disposal-proposals/{proposalID}/completion`
on the same private, default-off listener. Requires exact WAREHOUSE-scoped
RETURN_GOODS_DISPOSITION_PROPOSE (no new permission) and the original proposer.
Success: 201 new, 200 frozen original replay, `action` COMPLETE. 403 for any other
actor or missing grant; 404 unknown proposal; 409 STATE_CONFLICT for stale
expected_revision, an unapproved, rejected, superseded or already completed plan, or
an occurred_at before the approval or in the future; 409 IDEMPOTENCY_CONFLICT for a
changed command on a reused key; 400/413/415/401/503 as for other disposal writes.
The immutable peer-safe result commits with the completion (quantities only; no actors,
reasons or record reference). It records an attestation, never stock, QC or money
changes. Delivery to peers is a separate default-off worker.

## CARE-RETURN-058-B1: native Inventory disposal planning and independent decision

Private Inventory paths under `/api/v1/admin/inventory/return-inspections/{requestID}`:
GET `/disposal`, POST `/disposal-proposals`, POST
`/disposal-proposals/{proposalID}/decision`. Independently default-off
`INVENTORY_RETURN_DISPOSAL_ENABLED`, pinned receiving warehouse and private admin
bind; no Gateway, Identity/Web relay or UI in this slice. V38 adds permission
catalogue only, no role/assignment grants. Before activation use approved scoped
assignments, PermissionSync and refreshed sessions; role names are not authority.

| State | Required behavior |
|---|---|
| Success | GET 200 audited consistent scope/examination/latest-plan snapshot; POST 201 new or 200 frozen original replay. Approval remains APPROVED_PENDING_EXECUTION, never completed destruction, stock release or refund. |
| Loading | Future UI must submit manually, prevent duplicate clicks and retain original key/body. No automatic retry or replacement key after ambiguous acknowledgement. No UI is implemented here. |
| Empty | GET 200 latest_proposal null and revision 0; complete remaining received-line set including zeros. This is not proof no earlier physical action occurred. Only latest proposal is returned, not history. |
| Authentication | 401 absent/invalid bearer or signature/issuer/audience/lifetime, shared safe Error and WWW-Authenticate. Native service secrets are not staff sessions. |
| Authorization | EMPLOYEE plus RETURN_GOODS_DISPOSITION_VIEW GLOBAL or exact WAREHOUSE for reads. Writes additionally require exact WAREHOUSE PROPOSE or APPROVE respectively; GLOBAL writes denied. Wrong warehouse or self-decision 403. Unrelated valid BRANCH/CHANNEL grants do not invalidate JWT. |
| Invalid request | 400 closed JSON/required original key/canonical UUID/integer/revision/reason failures; 413 >16 KiB; 415 non-single JSON content type. Reject query, GET body, escaped/noncanonical paths and unsupported methods without redirects. Caller actor/warehouse fields are not accepted. |
| Not found/off | 404 gate off, unknown registration/proposal or malformed route. |
| Conflict | 409 IDEMPOTENCY_CONFLICT for reused actor/key with changed command/target; STATE_CONFLICT for stale expected_revision, unresolved/already decided plan or quantities beyond remaining custody. Original proposal replay stays unchanged after later decisions. |
| Dependency/audit error | 503 safe shared Error, no private SQL/reasons/tokens. Failed write audit rolls back command and stage; failed read/replay audit prevents disclosure. |

Complete unique retail line sets, >=1 selected unit, int32 ceilings and immutable
receipt/examination binding apply. Rejected plans consume proposal revisions;
these are not future peer-result revisions. Internal proposal reason is disclosed
only in the audited scoped latest-plan context so the manager can review it;
never in command receipts, errors or peer events. Decision reasons, actors,
keys and hashes are not disclosed. Read/replay access audit is
append-only (Inventory 000015); command audit remains atomic (000014 unchanged).
No completion permission/API, physical action, event delivery, restock or money
effect. Completion plus atomic retained result/outbox is the next dependency.

CARE-RETURN-055 Web examination read/display:
GET `/api/admin/care-returns/cases/{caseID}/examination` and manual panel on
`/admin/care/returns`, independently default-off ADMIN_CARE_EXAMINATION_READ_ENABLED
plus parent ADMIN_CARE_RETURNS_ENABLED. Existing employee session and explicit
RETURN_CASE_VIEW; Identity/Care remain authoritative for GLOBAL scope/audit.

- Success: display current approved quantities and intact/damaged/undetermined
  factual counts with pending disposition/quarantine warning, never stock/refund
  actions. Recheck current employee/permission before and after the network read.
- Empty: nullable observation means no local projection at this read; do not infer
  no warehouse examination or retry its write with a new key.
- Loading: clear old result immediately, abort/invalidate on input, employee or
  permission change, page hide/pagehide/unmount. Late responses cannot disclose.
- Error: 400 invalid query/body/key, 404 unavailable/missing/gated data, 409 stale
  or ineligible scope, 429 numeric Retry-After with manual cooldown, 502 malformed/
  private/oversized/foreign response, 503 unavailable. No stale fallback or retry loop.
- Auth: 401 reauthenticate, 403 insufficient/revoked permission. Changed employee
  must not see an earlier result. No raw upstream error/cookie/token/actor metadata.

No-store, bounded closed 128 KiB JSON, trusted credentials only, no redirect,
polling or browser storage. No backend mutation, migration, IAM or financial change.
Next may normalize a bare empty question mark; no query is ever forwarded.

CARE-RETURN-054 Identity examination read relay:
GET `/api/v1/admin/care-returns-api/cases/{caseID}/examination` reuses existing
identity-bff/Bearer employee authentication; independently default-off
IDENTITY_CARE_STAFF_EXAMINATION_READ_ENABLED plus parent Care/Return gates.

- Success: strict minimal 128 KiB projection validation, matching active DB employee
  before/after the read and RETURN_CASE_VIEW#GLOBAL; Care owns hash/evidence/audit.
- Empty: 200 observation null only means no local projection at this read; never
  physical absence, QC pass or permission to retry warehouse writes.
- Loading: future Web must clear old data and discard late/actor-changed reads.
- Error: reject query/body/key with 400; disabled/missing 404; scope 409; 429 with
  bounded numeric Retry-After; malformed/private/oversized/redirect/wrong status
  502; unavailable configuration/dependency 503. No raw upstream errors/cookies.
- Auth: absent/invalid 401, inactive/mismatched/non-employee/insufficient GLOBAL
  grant 403. Existing session refresh/revocation applies. No role/flat-scope bypass.

No-store; exact GET-only allowlist, no redirects, auto retry or arbitrary headers.
No Identity migration/permission assignment, Web UI, stock/disposition/refund change.

CARE-RETURN-053 native retained examination read:
GET `/api/v1/admin/returns/cases/{caseID}/examination`, independently default-off
CARE_RETURN_EXAMINATION_READ_ENABLED. Requires verified EMPLOYEE and
RETURN_CASE_VIEW#GLOBAL; non-global/role/customer/forwarded-header claims do not
authorize this native operation. No Identity/Web display in this slice.

- Success: locked current physical approval/shipment scope with a validated local
  immutable observation; access audit commits before disclosure. Quarantine facts
  are not disposition, stock, QC or refund authorization.
- Empty: 200 with observation null means no locally projected result at this read,
  not no Inventory examination, not safe permission to repeat a warehouse write.
- Loading: future clients must clear old data and discard late/actor-changed reads.
- Error: 400 forbidden query/body/idempotency header/encoded path; 404 missing case
  or disabled route; 409 ineligible scope; 429 bounded manual retry; 503 unavailable
  DB/audit or mismatched retained evidence. No stale/empty fallback on failure.
- Auth: 401 absent/invalid credentials; 403 known employee without GLOBAL VIEW or
  wrong principal type. No transport metadata, employee identity or private reason
  in the projection. GET is no-store and has no automatic business side effects.

CARE-RETURN-045 custody read through Identity and Web:
GET `/api/v1/admin/care-returns-api/cases/{caseID}/custody` and
GET `/api/admin/care-returns/cases/{caseID}/custody` add independently default-off
IDENTITY_CARE_STAFF_CUSTODY_READ_ENABLED / ADMIN_CARE_CUSTODY_READ_ENABLED gates.
Existing parent Care/Returns gates still apply. Existing identity-bff session is
reused, no new login or warehouse grant. Identity checks current DB EMPLOYEE,
matching principal and RETURN_CASE_VIEW#GLOBAL; flat/role/other scope never bypass.

- Success: manual lookup at `/admin/care/returns` loads retained approval/shipment
  scope and explicit approved quantities, validates the projection, and rechecks
  the employee before displaying. Table shows approved, received and missing
  retail counts. Pending inspection is not QC pass or financial authorization.
- Loading: remove old observation immediately, abort/invalidate on input change,
  page hide/unmount or employee change. Late responses cannot restore old data.
- Empty: registration with receipt null is only no retained observation at this
  read. Missing/disabled 404 must not be rendered as physical absence, rejection
  or permission to replace keys. No automatic polling or mutation is available.
- Error: 400 malformed ingress, 409 ineligible scope, 429 explicit cooldown/manual
  retry, 502 malformed/oversized/private/foreign provider response, 503 unavailable.
  No stale fallback, provider details, external cookies or credentials in response.
- Auth: 401 sign in again; 403 check employee permission/scope. Current employee
  is checked before/after network reads; no result persists in browser storage.

Closed 16 KiB JSON on relays, exact GET allowlists, no query/body/idempotency key,
redirects or browser-spoofed actor headers. Next may normalize a bare empty `?`;
no query is forwarded. Care remains authoritative for canonical scope hash and
audits the employee; relays do not fabricate Inventory employee audit entries.
Warehouse write workbench, QC/disposition and browser/real-service E2E remain separate.

CARE-RETURN-044 read-only custody projection:
native Care GET `/api/v1/admin/returns/cases/{caseID}/custody` requires EMPLOYEE
RETURN_CASE_VIEW#GLOBAL and CARE_RETURN_CUSTODY_READ_ENABLED (default false).
Private Inventory GET `/api/v1/internal/return-inspection-requests/{caseID}/{decisionID}/custody`
uses the existing dedicated peer credential and separately default-off
INVENTORY_RETURN_CUSTODY_READ_ENABLED, requiring the private inspection listener.
That slice added no Identity/Web relay or warehouse command. Care commits metadata audit
before reading the provider; failure to audit fails closed. It derives approved
physical-return scope/linked shipment from persisted data, never browser input.

- Success: 200 closed minimal projection; registration remains REQUESTED. A
  nullable receipt means no custody record in that observation, not final absence
  proof. Non-null is RECEIVED_PENDING_INSPECTION with explicit bounded line counts.
- Loading: caller must not render a previous case's observation or infer receipt.
  No automatic polling/retry is implemented in this backend-only slice.
- Empty/unavailable: 404 can mean unknown registration or disabled Inventory read;
  do not label it physically absent, QC failed, refundable or safe to replace keys.
- Error: malformed query/body/path 400; ineligible Care scope 409; provider/audit
  failure or mismatched/oversized/unsafe payload 503; rate limit 429. No effects
  beyond Care metadata audit, no stale fallback or provider details in errors.
- Auth: absent/invalid credential 401; known nonemployee or insufficient scoped
  grant 403. Warehouse VIEW/RECEIVE grants are neither needed nor conferred.

No receiving employee identity, private reason, original key or raw command is
disclosed. Care/goods/refund/stock/outbox state remains unchanged. No UI/browser
acceptance, real employee IdP, physical warehouse or financial E2E is asserted.

CARE-RETURN-043 native warehouse custody (no Identity/Web relay in that slice):
GET/POST `/api/v1/admin/inventory/return-inspections/{requestID}/goods-receipt`
is independently default-off via INVENTORY_RETURN_GOODS_ENABLED. The existing
private staff listener, RSA issuer/audience/key and an explicit single receiving
warehouse UUID are required. Warehouse identity is reviewed deployment routing,
not caller input or a retail-to-material mapping. Scoped RETURN_GOODS_VIEW permits
read; POST also requires RETURN_GOODS_RECEIVE for GLOBAL or the pinned WAREHOUSE.
Existing Care review, stock receipt, flat permissions, roles and service tokens
do not authorize it. New Identity V36 seeds catalogue entries only, grants none;
role policy approval, PermissionSync and refreshed employee tokens precede rollout.

200 context includes registered scope/approved retail line counts and nullable
receipt. Null means no retained custody observation in that read snapshot, not
permission to rotate an uncertain key. Reads are transactionally audited. POST
requires original key, exact scope hash, every approved case line with explicit
actual quantity 0..approved (at least one positive), and a private trimmed reason.
No actor/warehouse/date/batch/financial fields or arbitrary evidence URL accepted.
201 creates one immutable RECEIVED_PENDING_INSPECTION observation; 200 replays
the identical original actor/key/command. Missing/excess/unknown goods and later
corrections need separate reconciliation, not cumulative receiving or key rotation.

401 is invalid/missing authentication, 403 is wrong identity/permission/warehouse,
400/413/415 reject malformed/duplicate/oversized ingress, 404 is disabled/unknown
registration, 405 unsupported method, 409 scope/key/actor/count/reason conflicts.
503 or connection loss remains uncertain after possible commit; manually read or
replay the original, never automatically retry. Receipt and metadata audit commit
atomically; audit failure rolls back the receipt. No-stock invariants include
physical/reserved/sellable quantities, batches, reservations, stock movements and
outbox. No Shipping delivery, inspection result, Care state, refund eligibility
or financial effect is inferred. No browser loading UI is added by this slice.

CARE-RETURN-042 Web inspection registration/read workbench:
Independent default-off ADMIN_CARE_INSPECTION_REQUESTS_ENABLED plus parent
ADMIN_CARE_RETURNS_ENABLED gates both panel and GET/POST
`/api/admin/care-returns/cases/{caseID}/inspection-request`. Existing identity-bff
or trusted OIDC credential handling is retained; GLOBAL VIEW read, REVIEW register.
POST requires the trusted Web Origin; client Authorization/identity headers and
extra cookies are discarded. No query parameters, GET body or caller scope;
Next normalizes a bare empty query and none is forwarded. Strict UTF-8/unique JSON,
2 KiB command and 8 KiB closed case/POST-decision-bound receipt limits apply.

Initial/read-only state offers manual case lookup. Loading clears stale scope and
receipt; never polls or POSTs automatically. Preparation reads active employee,
existing approved physical-return case and retained registration. Missing/disabled
404 is NOT proof of business absence: only a fresh, explicitly confirmed draft
with no unresolved browser marker can start registration. User confirms no prior
request/lost original. Existing registration is read-only, not a new command.
The current employee and VIEW/REVIEW are revalidated before dispatch; receipt is
also bound to frozen decision version/order/shipment before being displayed.

Sending locks case/decision/body/key in memory, blocks double clicks, and warns on
unload. Uncertain/network/invalid success retains that exact original. 401/403
explain auth/scope; 409 requires reconciliation, not key replacement; 429 respects
Retry-After. Explicit GET can reconcile only the frozen scope; explicit original
replay is allowed for retryable failures, not authorization/input/state conflicts.
No automatic retry. 201/200 REQUESTED means registered only: no goods custody,
inspection judgment, disposition, stock, refund eligibility or financial effect.

A dedicated cross-tab Web Lock guards a non-sensitive localStorage nonce only;
no command/key/case/customer data is persisted. Unavailable locks/storage, foreign
marker, lost-original reload or competing tab blocks writes but permits read-only
reconciliation. Only the original memory session can clear its own marker after
a matching receipt. No reset/clear/takeover button; unresolved markers require
operator reconciliation. Hide/pagehide discards visible scope, invalidates stale
requests; BFCache remount rechecks the marker. DOM/navigation/multi-tab browser
acceptance and real employee IdP/provider acceptance remain rollout prerequisites.

CARE-RETURN-041 Identity inspection relay (Web added in 042):
GET/POST `/api/v1/admin/care-returns-api/cases/{caseID}/inspection-request` uses
existing identity-bff session resolution or verified Bearer, active employee DB
recheck and exact GLOBAL VIEW (read) plus REVIEW (register). Independent
`IDENTITY_CARE_STAFF_INSPECTION_REQUESTS_ENABLED=false` and both parent Identity
Care/staff-returns gates must be enabled; no new grant, role bypass or login flow.
Browser cookie mutations retain existing same-Origin protection. The native Care
and Inventory gates remain independent prerequisites, not enabled by the relay.

201/200 return only a closed case-bound REQUESTED registration, not receipt,
inspection, stock or money. POST additionally binds the submitted decision. Input
is exact decision_id/original key, bounded 2 KiB, with no query, GET body, duplicate
JSON/header ambiguity or spoofed scope. Response limit is 8 KiB; extra/private,
wrong-case/decision, duplicate, invalid-state/version/time replies yield safe 502.
401/403 deny authentication/permission, 404 means missing/disabled, 409 requires
reconciliation, 429 respects Retry-After and 502/503/network remain uncertain.
Keep the original command/key; no automatic retry, key replacement, polling or
legacy fallback. Relay strips browser identity headers/cookies and upstream
Set-Cookie; no loading/empty UI or durable browser command storage is added here.

CARE-RETURN-040 native inspection registration (Identity relay added in 041; no Web UI yet):
`CARE_RETURN_INSPECTION_REQUESTS_ENABLED=false` independently gates private Care
GET/POST `/api/v1/admin/returns/cases/{caseID}/inspection-request`. Known EMPLOYEE
with exact GLOBAL VIEW can read; POST also needs REVIEW. Existing role bundles,
login and permissions are unchanged. Inventory's separate listener stays off via
`INVENTORY_RETURN_INSPECTIONS_ENABLED=false`; its dedicated peer credential is
never a browser token and is not registered at Kong.

POST accepts only decision_id plus required original Idempotency-Key. Case,
Order, shipment, decision version and positive approved quantities come from
persisted Care evidence, not employee input. Missing/unapproved/waived/closed or
unlinked cases cannot enqueue. Every authorized provider attempt/read is audited
before network access; failed audit performs no request. 201 registers, 200 replays
or reads an immutable REQUESTED receipt bound to the canonical scope digest.
Neither confirms receipt, inspection, warehouse custody, refund or sellable stock.

404 means missing/disabled, not remote business absence or release. 401/403 are
auth/scope denial, 400/413/415 ingress rejection, 409 means scope/key/state conflict,
429 requires backoff and 503/network/malformed/private/wrong-scope replies remain
uncertain. Keep the exact original decision/key for manual retry; no automatic
retry, replacement key, persisted browser payload, polling or legacy fallback.
GET can observe a registered request but cannot authorize a new business action.
No collections/empty state or loading UI is added in this native-only slice.

CARE-RETURN-030 pickup relay/workbench: independent default-off Identity
IDENTITY_CARE_STAFF_PICKUP_RECOVERY_ENABLED and Web ADMIN_CARE_PICKUP_RECOVERY_ENABLED
plus their parent Care Return gates. Login remains identity-bff/OIDC cookie;
Identity rechecks active employee in DB and exact GLOBAL VIEW/DECIDE grants.
Read-only staff can lookup/refresh; mutation requires DECIDE, a loaded reviewed job,
reason and confirmation. Loading clears stale status; 404 is no job/disabled, never
historical enqueue. 401/403 explain auth/permission, 409 requires reconciliation,
429 respects Retry-After, invalid/private/mismatched success is safe 502, and an
uncertain 5xx/network response retains the identical command in memory. Block new
case/reason/revision/key changes while uncertain, warn on unload and allow explicit
identical replay/status refresh only. Successful 202 means accepted, not created;
200 CONFIRMED means reference attached, not collection/inspection/refund/restock.
No automatic browser retry, persistent command storage or new IAM grant. Lost-page/
key takeover and actual DOM/navigation/browser-cookie acceptance remain open gates.

CARE-REFUND-001 relay and Web: Identity relays the read at `/api/v1/admin/care-returns-api/cases/{caseID}/refund` (IDENTITY_CARE_STAFF_REFUND_READ_ENABLED, default off, 404 when off) and the Web BFF serves `/api/admin/care-returns/cases/{caseID}/refund` (ADMIN_CARE_REFUND_READ_ENABLED, default off). Same guards as the disposal relay: RETURN_CASE_VIEW, no query/body/Idempotency-Key (400), employee re-check, 502 CARE_INVALID_RESPONSE for any payload outside the closed status, amount, attempts, safe failure code and history projection (never bank or beneficiary data). The panel only observes; it has no refund action.

CARE-TICKET-RELEASE relay: Identity allows `POST care-api/tickets/{id}/release` with TICKET_CLAIM#GLOBAL like claim, and the Web ticket actions offer "Trả về hàng đợi" only to the assignee of an ASSIGNED ticket holding TICKET_CLAIM. A 409 reloads the ticket.

CARE-RETURN-059 relay and Web: Identity relays the read at `/api/v1/admin/care-returns-api/cases/{caseID}/disposal` (IDENTITY_CARE_STAFF_DISPOSAL_READ_ENABLED, default off, 404 when off) and the Web BFF serves `/api/admin/care-returns/cases/{caseID}/disposal` (ADMIN_CARE_DISPOSAL_READ_ENABLED, default off). Both reject queries, bodies and Idempotency-Key with 400, re-check the employee after the upstream call, and return 502 CARE_INVALID_RESPONSE for any payload that is not the closed quantities-and-times projection. The Web panel shows a warehouse attestation only, never stock, refund or safety conclusions.

CARE-RETURN-058-C native disposal read: GET
`/api/v1/admin/returns/cases/{caseID}/disposal` requires EMPLOYEE and VIEW#GLOBAL and is
registered only when CARE_RETURN_DISPOSITION_EVENTS_ENABLED=true (otherwise 404). Success:
200 no-store list of Inventory disposal attestations (quantities and times only); a known case
with none: 200 empty list, which is not proof nothing was disposed; unknown case: 404; absent or
invalid auth: 401; wrong identity or permission: 403; query or body: 400; throttled: 429;
persistence failure: safe 500. Observing a disposal never changes case, stock or refund state.

CARE-REFUND-001 native refund read (no Identity/Web relay yet): GET
`/api/v1/admin/returns/cases/{caseID}/refund` requires EMPLOYEE and VIEW#GLOBAL and is
registered only when CARE_REFUND_REQUESTS_ENABLED=true (otherwise 404). Success: 200
no-store obligation status and history without bank/beneficiary/customer data; no
obligation or unknown case: 404; absent/invalid auth: 401; wrong identity/permission:
403; query or body: 400; throttled: 429; persistence failure: safe 500. SUCCEEDED means
Order verified the transfer. Order-side FINANCE endpoints
`GET /api/v1/admin/payments/care-refund-requests` and
`POST /api/v1/admin/payments/care-refund-requests/{requestID}/approvals` return 401/403
on missing or insufficient payment permissions (`payment.refund.read` / `payment.refund.approve`),
404 for an unknown request and 409 when a live approval exists or the receipt budget is exceeded.

CARE-RETURN-029 native pickup operations (no Identity/Web relay yet): GET
`/api/v1/admin/returns/cases/{caseID}/pickup-recovery` requires EMPLOYEE and
VIEW#GLOBAL; POST `.../retry` additionally requires DECIDE#GLOBAL. Independent
CARE_RETURN_PICKUP_OPERATIONS_ENABLED=false gate requires configured OIDC and
enabled background recovery. Gate off/no retained job: 404; absent/invalid auth:
401; wrong identity/permission/scope: 403; malformed command/query/body/key: 400;
wrong job revision/state or changed replay: 409; throttled: 429; persistence or
audit failure: safe 500. Read is audited/no-store and exposes metadata only.
Retry is reasoned/revision-bound and atomic with audit/idempotency, returning 202
for durable acceptance. Exact replay projects current status (200 if already
CONFIRMED); it never renews a pending/confirmed job's budget. CONFIRMED is a
created shipment reference, not customer pickup, Inventory receipt or refund.
Future UI must load/read before retry, retain exact command on uncertainty, refresh
after receipt and distinguish acceptance/confirmation/review-required states.

CARE-RETURN-028: a 503 from a physical-return approval can follow a committed
decision and durable pickup job. Keep the decision/key/body unchanged, refresh
the case before replay, and never create a replacement approval to recover.
When the independent default-off pickup worker is enabled, the shipment reference
can appear after background recovery without another browser command. Its eight
automatic attempts stop for exhaustion or non-retryable upstream 4xx (except
408/429), requiring operator reconciliation. There is no new browser job/retry
API in this slice. A shipment reference means creation only, not collection,
inspection, restocking or refund confirmation. Existing loading/error/auth and
capability checks are unchanged.

CARE-RETURN-027 verification boundary: actual Next HTTP routes now have an
automated synthetic-upstream suite (`npm run test:care-intake-http`) for session/
profile projection, expired auth, VIEW-only denial, Origin checks, spoofed-header
stripping, uncertain response/exact retry and reviewed revision. It does not prove
DOM interaction, beforeunload/navigation, browser cookies or real Identity service
acceptance. The fixture paths are scripts-only and are not business REST APIs.

Care employee JWT scope compatibility: valid WAREHOUSE/BRANCH/CHANNEL grants
(and legacy DEPARTMENT) are structurally accepted but do not grant Care access.
An employee with RETURN_CASE_VIEW/REVIEW#GLOBAL plus unrelated scoped grants
remains authenticated. Valid non-global-only Care permission is 403, not 401;
malformed/unknown scope shape remains 401. No role or flat-permission bypass.

INTERNAL handover prerequisite: assigning a driver is insufficient. The current
driver must accept the current assignment version before the internal handover
operation can succeed; otherwise it returns 409 CONFLICT without
advancing shipment revision or emitting a handover event. Reassignment invalidates
old acceptance. Handover, assignment and acceptance serialize on the shipment row.
Exact handover retries remain idempotent; GHN/FAKE handover behavior is unchanged.

### Company dispatcher Web UI (opt-in)

- `/admin/shipping/dispatch` requires SHIPMENT_ASSIGN for navigation and uses BFF GET/POST `/api/admin/shipping/company/shipments/{shipmentId}/assignment` plus GET `.../assignment/history`. Same SHIPPING_COMPANY_BFF_ENABLED flag, OIDC bearer or identity-bff session relay; no mock 4030 fallback. Existing management page is preserved and links to this screen when enabled.
- Input is explicit shipment UUID and Identity driver principalId (not Keycloak sub); no fabricated employee names or directory autocomplete. Backend verifies active employee and GLOBAL grants. POST also requires USER_VIEW#GLOBAL. UI does not assign IAM roles or bypass the provider's before-handover restriction.
- Success: current assignment/reassignment snapshot and immutable ordered audit. Empty: successful history with items []/total 0 and missing current assignment means initial expected_version 0. A current 404 alone never authorizes version 0 for an unknown shipment. Loading disables editing/submission. Selected UUID must match loaded state; changing it requires reload.
- Retry: identical payload retains key after network error; 409 invalidates loaded state and requires refresh. Missing input/UUID/reason is blocked; reason <=500 characters without controls. POST actor is always from authenticated backend principal, never UI body. Errors: 400 malformed/override, 401 sign-in, 403 permission/directory access, 404 missing/non-INTERNAL/unassigned, 409 version/lifecycle/key conflict, 413/415 payload/media, 422 ineligible target/no-op/validation, 502/503 invalid/unavailable upstream. No falsely successful UI state when save fails.
- No browser/live account acceptance yet; live dispatch E2E remains pending. Dispatcher UI does not confirm warehouse handover, delivery, COD or refunds.

### Opt-in company delivery Web adapter

- `/api/admin/shipping/company/shipments` GET, `/{shipmentId}` GET, `/{shipmentId}/accept` POST and `/{shipmentId}/progress` POST map only to the corresponding Shipping v2 provider. `SHIPPING_COMPANY_BFF_ENABLED=false` by default. OIDC bearer-cookie mode sends server JWT direct; identity-bff forwards only OMAMA_SESSION to Identity `/api/v1/admin/shipping-api/**`, whose existing session filter refreshes/resolves the JWT. No mock fallback or session-as-JWT substitution.
- Workbench `/admin/work/delivery` switches to company UI when enabled. SHIPMENT_EXECUTE is a UI navigation gate; signed JWT grants and resource ownership remain enforced by Shipping. Lists, detail, recipient, acceptance and progress come from real provider APIs. Existing legacy UI remains unchanged when disabled.
- Success/empty: provider data, no fabricated assignee. Loading disables actions and selection; reason required for progress. Warehouse handover cannot be triggered by driver. Retry retains key for unchanged payload; refresh after 409. Errors: 400 input, 401 sign-in/expired or revoked session, 403 grant/ownership/origin, 404 missing/disabled relay, 409 conflict, 413 >4 KiB, 415 media type, 422 validation, 502 malformed/redirect upstream, 503 unavailable or missing relay configuration. Errors are safe, requestId-bearing and no-store. No JWT/internal token reaches browser responses.
- Mutations require explicit same-origin Origin; BFF forwards only server cookie or bearer according to auth mode, trusted Origin and idempotency key. No actor/role/internal-token headers or arbitrary upstream selection. No verified photo, COD settlement or refund claim. Live Identity/JWT and browser E2E acceptance remain pending; do not enable until relay/provider configuration and IAM resync are accepted.

### Identity Shipping session relay

- Kong forwards GET, POST and OPTIONS under `/api/v1/admin/shipping-api/` to Identity with the path intact. Allowlisted operations cover management reads (SHIPMENT_VIEW#GLOBAL), assignment/history (SHIPMENT_ASSIGN#GLOBAL, plus USER_VIEW#GLOBAL for assignment POST), and owned workbench/accept/progress (SHIPMENT_EXECUTE#GLOBAL). Identity rejects unknown paths and query parameters, resolves or refreshes the session JWT, and validates ACTIVE EMPLOYEE and exact grants. Shipping repeats its resource ownership checks.
- `IDENTITY_SHIPPING_API_ENABLED=false`; configure origin-only `IDENTITY_SHIPPING_API_URL`, HTTPS preferred. Private HTTP requires explicit `IDENTITY_SHIPPING_API_ALLOW_INSECURE_HTTP=true` in a trusted network. Cookie mutations must match FRONTEND_BASE_URL Origin. Response <=1 MiB, action JSON <=4 KiB, no redirects/Set-Cookie/provider auth relay back. Success mirrors provider, errors use safe Error envelope; no silent 200 fallback.
- V24 seeds SHIPMENT_ASSIGN/SHIPMENT_EXECUTE and maps only enabled/non-archived ADMIN role bundles. It creates no principal/role assignment/scope. Sync affected holders via existing IAM sync-permissions endpoint with forceRelogin=false, then refresh JWT/session; SQL alone cannot update issued JWTs or Keycloak attributes. Dispatcher also needs existing USER_VIEW#GLOBAL. Do not auto-assign a GLOBAL role to a driver.

### Assigned company-driver reads (opt-in v2 provider API)

- GET `/api/v2/admin/shipping/workbench/shipments` and `.../{shipmentId}` require signed `SHIPMENT_EXECUTE#GLOBAL` plus live ACTIVE EMPLOYEE. The backend always filters by JWT user_id and current assignment; GLOBAL is not a cross-driver read grant. Legacy v1 workbench/UI remains separate.
- List success: 200 summaries without recipient PII, current assignment version/accepted flag and shipment revision. Empty: `items: [], total: 0`; offset beyond total returns empty items with actual total. Limit 1..100 (default 50), offset 0..10000. Detail success: 200 current assigned recipient/parcel and versions; no empty success.
- Loading: skeleton and disable actions until detail loaded; after reassign/409 refresh list/detail. 401 invalid JWT; 403 missing permission/inactive employee; 400 malformed UUID/pagination or unknown/duplicate queries; 404 disabled, unknown/unowned/non-INTERNAL detail (same response); 503 Identity unavailable; 500 storage failure. No client-supplied actor/driver override. List/total and detail ownership/data use repeatable snapshots. No internal tracking notes or broad management fallback.
- Default `SHIPPING_INTERNAL_ASSIGNMENTS_ENABLED=false`; Kong/BFF/UI connection still pending. No frontend-only ownership filtering is accepted as the security boundary.

### Internal driver progress (opt-in provider API)

- `POST /api/v2/admin/shipping/shipments/{shipmentId}/progress`: signed `SHIPMENT_EXECUTE#GLOBAL`, live ACTIVE EMPLOYEE, current assigned driver and accepted assignment required. GLOBAL never bypasses resource ownership. Default flag is off; no Kong/UI connection yet.
- Success: 200 committed receipt, or immutable original receipt on exact retry. No empty success state. Loading: prevent double submit; preserve the key/payload for network retries. Refresh assignment/revision on 409 before starting a new action.
- 401 invalid JWT; 403 permission/employee/ownership denied; 404 missing shipment/assignment or disabled; 409 stale assignment/revision, missing acceptance, invalid lifecycle or key conflict; 422 invalid values/non-INTERNAL; 400 malformed/missing input; 413 body limit; 415 media type; 503 Identity outage; 500 storage/outbox failure (transaction rolls back).
- Driver starts only after warehouse handover, then IN_TRANSIT → OUT_FOR_DELIVERY → DELIVERED or DELIVERY_FAILED. Failed delivery can retry OUT_FOR_DELIVERY or RETURNING → RETURNED. No skips/same-state actions/terminal rewrites. Reason is a private employee attestation, not verified image evidence. Shipment/tracking/audit/proof/outbox are atomic; Kafka consumer acceptance requires separate E2E. No COD settlement or automatic refund is asserted.

### Internal driver acceptance (opt-in provider API)

- `POST /api/v2/admin/shipping/shipments/{shipmentId}/accept`: signed `SHIPMENT_EXECUTE#GLOBAL`, live ACTIVE EMPLOYEE and locked assignment ownership required; no role/internal-token bypass or USER_VIEW requirement. Identity grant provisioning is pending.
- Success: 200 receipt; exact idempotent replay returns original receipt. No empty success state. Loading: disable submit while in flight; retry with the same key and payload.
- Auth: 401 invalid/missing JWT; 403 missing permission, inactive employee or different assigned driver. 404 missing shipment/assignment or disabled feature; 409 stale version, lifecycle conflict or reused key; 422 invalid version/non-INTERNAL shipment; 400 malformed/missing input; 413 oversized body; 415 wrong media type; 503 Identity unavailable; 500 persistence failure.
- Uses `SHIPPING_INTERNAL_ASSIGNMENTS_ENABLED` (default false); no Kong/UI connection yet. Acceptance is not pickup/handover and emits no delivery event. Actor overrides are rejected. Reassignment requires fresh acceptance; delivery progress is the separate opt-in operation above.

Updated: 2026-11-30

Transport amendment2026-11-27: target0.3.0 uses gRPC for internal business reads/resolver/current grants; Web/BFF REST and UI states below remain unchanged. See [gRPC guide](traceability-workflow-grpc.md) and [report09](../04_testing/traceability-service/09_grpc_transport_2026-11-27.md). Do not use the superseded internal REST proposals from0.2.2.

## Traceability workflow target — 2026-11-21 (draft; backend implemented, UI integration pending)

Inventory workbench and receipt keep their existing upstream during rollout. Enable `WAREHOUSE_SCOPED_INVENTORY_BFF_ENABLED` only after the Identity alias has been verified through Kong. In scoped mode, an alias failure preserves the upstream error and does not retry the receipt against the legacy upstream. See the [upgrade sequence](../../services/traceability-service/README.md#shared-environment-upgrade).

Backend checkpoint 2026-11-26: scoped v2, context/lookup and workflow are implemented behind explicit flags, with local PostgreSQL and signed-HTTP verification. See [implementation and rollout evidence](../04_testing/traceability-service/08_scoped_backend_2026-11-26.md). Cookie BFF, real IAM/Inventory/Catalog integration and print UI acceptance remain pending; this does not promote stable or mark UI states verified.

Review target0.2.2 (2026-11-25): [BFF adapters](traceability-workflow-bff-draft.openapi.yaml) add explicit cookie transports; cookie mutations require validated Origin, and v2 requires ACTIVE EMPLOYEE. [Batch context](traceability-workflow-draft.openapi.yaml) resolves warehouse-authorized Product/SKU before draft creation; it does not depend on an unimplemented Inventory SKU detail read. Scoped permissions keep exact grant scopeId instead of role-derived ALL. Missing provider context returns an error in the traceability panel without undoing a successful receipt.

Updated 2026-11-25: scoped staff operations use [full admin v2 target](traceability-scoped-admin-draft.openapi.yaml) and [service spec](traceability-workflow-service-spec.md). Legacy admin v1 retains its GLOBAL-only capability and wire errors; scoped staff must not fallback to v1. Mutation header v2 is Idempotency-Key; errors are code/message/requestId. New evidence-reference omission on edit preserves stored references by ID before validation.

See [design](traceability-workflow-design-2026-11-21.md) and [draft OpenAPI](traceability-workflow-draft.openapi.yaml). This supplement does not promote generated stable rows or GLOBAL-only baseline to WAREHOUSE support.

| Flow | Success / empty | Loading | Error | Auth / scope |
| --- | --- | --- | --- | --- |
| Receipt → profile lookup | Receipt stays APPLIED; lookup 200 items/total=1 opens existing profile, 0 allows create | Disable duplicate lookup/create while pending | Lookup 503 retries independently; never repeat receipt to recover profile | 401 reauthenticate; 403 keep receipt success and hand off to authorized staff; warehouse verified server-side |
| Create/edit/submit | Existing workflow; exact binding, stable idempotency key | Pending command disables repeat submission | 409 binding race reads existing profile; version/source conflict requires reread; dependency failure preserves receipt | Separate permissions; GLOBAL or matching WAREHOUSE; scoped replay and list never disclose another warehouse |
| Download / print | Current eligible public profile and scoped read_internal; same qr_url on reprint | No export until latest eligibility check completes | Never published/410 blocks new valid-label export; 503 blocks export and allows retry | 401/403 blocks staff export; public QR itself remains anonymous |


Updated: 2026-11-21

This matrix and the OpenAPI files are the backend handoff. It is intentionally independent from test-fixture implementation.

### Return rejection closure checkpoint (2026-11-30)

`CLOSE_REJECTED` uses the existing staff Return actions route and requires VIEW plus
REVIEW with exact GLOBAL grants. Only REJECTED becomes CLOSED. The workbench shows
a required note and explicit confirmation, without approval or refund inputs.
Success refreshes the case; loading disables controls. Unknown outcomes retain the
exact body/key for identical retry and lock navigation; 409 requires reload, 429
respects Retry-After, 401 requires login and 403 shows denied access. CLOSED has no
reopen action. Atomic history/audit/inactive hold proof/outbox do not imply money,
stock or synchronous Order release. Another active case retains the Order barrier.
All existing feature gates remain off by default; no empty-state change.

## State semantics

- **Loading:** client state while a request is pending; test with controlled latency. It has no dedicated HTTP status.
- **Empty:** successful `200` response with an empty collection and zero totals, never `404`.
- **Unauthorized:** `401` when credentials/session/grant are missing, invalid or expired.
- **Forbidden:** `403` when identity is known but capability, permission, ownership or scope is insufficient.
- **Error:** `4xx` is actionable client/business failure; `5xx` is server/dependency failure. All errors use the shared `Error` schema.
- **Success:** only documented `2xx` codes are compatible. Mutations requiring asynchronous processing use `202`.
- Shipping admin reads require the employee grant `SHIPMENT_VIEW#GLOBAL` at the Shipping service. Warehouse/department-scoped shipment reads are not yet supported by the current Shipping read model.
- Company fleet `INTERNAL` and its assignment API are separate opt-in flags, both disabled by default. Assignment provider operations are `GET/POST /api/v2/admin/shipping/shipments/{shipmentId}/assignment` and `GET .../assignment/history`; driver accept/progress operations are opt-in as documented above, while legacy UI workbench remains unconnected. Existing private quote/create/cancel flows reuse shipment persistence/idempotency; COD and print labels are unsupported. Public callback injection is not supported.
- Assignment authorization: signed `SHIPMENT_ASSIGN#GLOBAL` plus live Identity ACTIVE EMPLOYEE validation for every read/write. POST additionally requires `USER_VIEW#GLOBAL` and forwards the employee bearer to existing Identity `GET /api/v1/admin/users/{driverId}` to verify an ACTIVE EMPLOYEE target. Actor comes only from JWT `user_id`/`sub`; no shared-token or ADMIN-role bypass. Identity grant provisioning is a rollout prerequisite, not completed by this Shipping task. Assignment operations remain absent from Kong.
- Assignment states: disabled route 404; success/replay 200 with original snapshot; loading is client-side pending state; unassigned detail 404; empty history 200 with `items: []`, `total: 0`; 400 malformed request/missing version/idempotency key; 401 invalid JWT or rejected credential; 403 missing GLOBAL grant/directory authorization/inactive actor; 404 unknown shipment; 409 stale assignment version, invalid lifecycle, or key reuse; 413 body over 1 MiB; 415 wrong content type; 422 non-INTERNAL shipment, invalid fields, missing/inactive/customer driver, or no-op reassignment; 503 `IDENTITY_UNAVAILABLE` on timeout, redirect, malformed/mismatched Identity data or upstream failure. No write on denied/failed checks; no success fallback to UUID-only eligibility. Existing assignment reads remain available after handover; new assignments do not.
- Shipping accepts the shared Identity permission-code syntax (`[A-Za-z][A-Za-z0-9_.:-]{0,159}`), including unrelated lowercase Traceability grants in an ADMIN JWT. A valid employee token with these grants and exact `SHIPMENT_VIEW#GLOBAL` proceeds to the normal read states; without that exact grant it returns 403, not 401. Malformed grants remain 401; permission matching is case-sensitive.
- Shipping provider v2: `GET /api/v2/admin/shipping/shipments[/{shipmentId}]` is the explicit snake_case backend read model. Kong preserves the full v2 path; Shipping serves aliases with the same JWT middleware and provider handlers as v1. No regex look-around or URI rewrite is required. The camelCase UI management routes use the Identity Shipping relay with the employee credential and map its v2 list and detail responses. The BFF masks recipient details for employees without the sensitive-view permission. List supports page/pageSize/status/carrier/orderId; detail includes shipment/tracking_events. States: 200 non-empty/empty arrays, loading, 400 invalid parameters, 401 invalid JWT, 403 missing GLOBAL grant, 404 missing shipment, 500 backend error, 502/503 upstream unavailable. These routes do not expose company-driver workbench or internal commands.
- Shipping provider rollout: Kong exposes only GET shipment list/detail and POST GHN callback; no internal token injection. Identity migration V23 seeds `SHIPMENT_VIEW` for enabled, non-archived ADMIN roles. Sync affected principals (`forceRelogin=false`) and refresh JWTs after deployment. Missing/invalid JWT returns 401; insufficient GLOBAL grant returns 403; empty list returns 200 with `items: []`; unavailable upstream returns 502/503. In OIDC and Identity BFF modes, the Web management screen uses the existing Identity Shipping relay. Local mock mode can still use the legacy camelCase adapter on port 4030.

Employee APIs require authentication, effective permission and server-side data-scope enforcement. A hidden menu is not authorization.

Procurement receiving handoff (contracted gateway, authenticated BFF and inspection form): receipt inspection
returns 400 INVALID_ARGUMENT for unsupported/inexact physical quantities (minimum 0.01, exact KG-to-gram
or integral G/GRAM/UNIT/PIECE, int32 bound). The transaction must leave receipt/PO/outbox unchanged on
failure. UI must preserve the entered inspection and show the validation error, not report success.
On success, Procurement inspection is recorded, but Inventory stock remains QUARANTINE pending its
own QC/disposition acceptance. Procurement acceptance does not imply sellable stock or finance settlement.

The Order principal-kind gate retains Employee access to direct admin detail and cancellation-request routes; permission and warehouse checks remain mandatory. Guest, payment-grant and Customer principals cannot access the admin detail projection.

## Procurement Web integration — 2026-11-28

Contract version 2.11.0 adds explicit Web `/api/admin/procurement/*` and Identity
`/api/v1/admin/procurement-api/*` facades for the same 37 approved upstream operations.
Both are disabled by default. Web supports OIDC HttpOnly cookies and existing Identity
BFF sessions, not legacy/mock authentication. Browser bearer/role/internal-token headers
are ignored; Identity binds the verified token to an active employee in its DB and relays
that JWT, never a shared internal token. Procurement remains responsible for signed
permission-and-scope checks, receipt warehouse ownership and no-self-approval.

| UI surface | Success / empty | Loading | Error / auth |
| --- | --- | --- | --- |
| `/admin/procurement` supplier/material/PO tabs | Real 20-row offset page; detail on explicit selection. Empty page shows no-data state, not an invented global total. | Pending list/detail states; stale requests aborted when selection changes. | 401 asks for sign-in, 403 shows missing permission/scope, other failures offer reload with requestId. No mock fallback. |
| Receipt lookup | Explicit receipt UUID; no fabricated receipt-list endpoint. | Pending lookup; a newer lookup cancels the old one. | Warehouse access denied remains 403; 404 is not empty success. |
| Supplier/material/offer forms | Create/edit/status/preference and offer-version/toggle forms use real API results. Immutable supplier/material code and base unit are read-only. | Submission disables controls/double-submit. | Client field errors preserve values; backend 400/401/403 remain actionable; 409 requires closing/reloading current data, never automatically overwrites a version. |
| Contract forms | Create a new metadata revision, activate DRAFT or terminate ACTIVE with a reason; MANAGE GLOBAL even for reads. No file URL/upload/signature. | Related contract pagination/detail and command pending states. | Exact updated_at retained; overlap/stale 409 preserves input. No silent activation or changing issued terms. |
| PO workflow forms | Create/draft edit, submit, independent approve/reject, record send/supplier response, new revision, cancellation and close-remainder. Archived revisions are read-only. | Submission pending, no automatic retries; GET current PO after success before showing subsequent controls. | Creator cannot approve/reject own PO. Changing issued terms uses revision. Preserve version/reason; stale/invalid-state 409 needs reload. Send action records an operator action, not an automated email. |
| Receiving/variance forms | Explicit PO-line quantities and optional verified lot dates; inspection requires exact accepted+rejected sum, notes for rejection/over-receipt. Resolve only OPEN variances with the receipt version and note. | Submission locks inputs; inspection does not assume full acceptance. | Signed warehouse scope checked upstream. Procurement acceptance does not release Inventory QUARANTINE or imply financial settlement. |
| Mutation retry and failure | Original upstream result/status, unchanged Idempotency-Key/JSON. Only synchronous 200/201 with a resource UUID completes the client command. | No automatic retry; uncertain attempts retain key+hash in employee/method/path-scoped session storage, not payload or token. | Same-origin checks; absent key 400, non-JSON 415, >64 KiB 413. Unknown outcome/5xx/malformed success keeps the old key; changed payload is blocked until the original command is reconciled. Storage failure is fail-closed before sending. |
| Disabled / unavailable integration | No fabricated empty dataset. | Not applicable when disabled. | Authenticated disabled route 404; absent configuration/timeout 503; invalid/oversized (>1 MiB)/redirect response 502. |

Menu visibility uses the existing employee permission projection only as a UI hint; it
does not replace the signed token snapshot. Backend denials always win. Contract reads
still require PROCUREMENT_MANAGE#GLOBAL, not ordinary VIEW. Receiving-only employees
can look up receipts without being granted supplier or PO list access.

Forecast/replenishment planning (supply plans, 11 draft operations) is now exposed:
Kong allowlists the native Procurement routes, the Identity/Web BFF facade relays
them under the same session/permission rules (preview is a VIEW read), and
`/admin/procurement` has a supply-plan workspace (list/detail/revisions/status
history, preview/create/revise, submit, maker-checker approve/reject, convert to
PO). The operations stay draft until stable examples and contract tests exist. Supplier
contract files remain deferred until a verified immutable-file storage flow is agreed;
no binary upload, arbitrary document URL or unsigned download was introduced.
These tests are not browser/service E2E, deployment approval, Inventory QC release or
finance settlement evidence. All 25 existing write operations now have business forms;
there are no new REST shapes or added business permissions in this UI change.

Forms use exact decimal text (not binary floating point), safe-integer money/version
inputs and at most 100 lines within the 64 KiB facade cap. The browser retry journal
stores only a key/hash, not enough to reconstruct form contents. Keep an uncertain
form open. After reload, re-enter exactly the original inputs/version to retry; if
unavailable, seek operator reconciliation instead of clearing storage or creating again.
Different tabs/devices are not a global dedupe journal. Late responses cannot erase
another command's retry evidence. GET/refetch failure after a committed write disables
subsequent actions and must not prompt a new create. These constraints do not replace
the owning service's durable idempotency or authorization checks.

Analytics gateway: Kong allowlists the five implemented Analytics GET reports
(dashboard, metric series, supply workbench/velocity/expiry-risk) to
`analytics-svc:8011`; the Web BFF calls them through the gateway root
(`ANALYTICS_ADMIN_UPSTREAM_URL` remains a full-prefix pilot override) and the
`/admin/analytics` UI appears when a gateway upstream or that override is
configured. Health/metrics/recommendation routes are not gateway routes.
Analytics MVP scoped mode: Dashboard and metric series require `ANALYTICS_DASHBOARD_VIEW#GLOBAL`; all Supply reads require `ANALYTICS_SUPPLY_VIEW#GLOBAL`. Bearer JWT takes the grant from `permission_grants`; Identity session takes structured `permissionGrants`. Flat `permissions`, role `ADMIN`, and WAREHOUSE/DEPARTMENT grants do not authorize these routes. Missing token/session → 401; authenticated actor without matching grant or ACTIVE EMPLOYEE state → 403. Pilot UUID allowlist mode remains dev-only.

## Provisional JWT consumer rollout (parts 3–4)

Direct Profile contract is version 2.0.0: staff JWT v1 with GLOBAL HR permission;
department is a filter. Legacy employee tokens cannot use `/users/me` grants as
a fallback. Order retains each permission's GLOBAL/WAREHOUSE scope. Both retain
the old signed snapshot until token/grant expiry; role ADMIN alone never bypasses.
Issuer tasks 1–2 are pending; see [handoff](../06_operations/profile-order-jwt-handoff.md).

Promotion's service-backend coupon routes (`/api/v1/admin/coupons`) now verify the signed
employee JWT (`principal_type=EMPLOYEE`, `omama-api` audience) and require `PROMOTION_VIEW#GLOBAL`
for listing or `PROMOTION_MANAGE#GLOBAL` for mutations. Identity migration V32 now seeds both
permissions and grants them to the enabled, unarchived ADMIN role, without creating employee
assignments or widening scope. Deploy the migration, sync each affected employee through the IAM
sync-permissions endpoint (forceRelogin=false for additive grants), then refresh tokens before
accepting the admin rollout. The direct backend routes are registered in Kong and are now
consumed by the Web BFF facade `/api/admin/coupons` (employee session, GLOBAL grant check,
trusted origin on mutations, bounded projection) and the `/admin/coupons` workspace; the
historical UI-format operations below are unchanged.
Missing JWT verifier configuration returns 503; absent/invalid JWT returns 401; valid customer,
role-only employee or non-GLOBAL grant returns 403. Empty authorized lists remain 200 with empty items.

The entries below supplement the existing UI-format rows, without rewriting
historical inferred examples. Producer responses and BFF adaptation are defined
in [consumer read OpenAPI](iam-consumer-read.openapi.yaml), referenced by draft.

| Flow | Success / empty | Loading | Auth / scope | Error |
|---|---|---|---|---|
| Order GET list/queue/detail projection | 200; empty items, next_cursor null; unknown provider state → UNKNOWN; absent SLA → unavailable | Pending request, load-more disabled while fetching | 401 invalid/missing token; 403 no ORDER_VIEW; 404 foreign detail; recipient null without same-warehouse sensitive permission | 400 malformed query/cursor; 502 invalid projection/oversized proxy body; 503 upstream unavailable; no mock fallback |
| Web `/api/admin/orders[/{id}]` | UI DTO, counts explicitly over loaded rows; cursor loads next page | Initial skeleton; load-more progress; detail loading | Opaque OMAMA_SESSION only; backend snapshot controls authority | Friendly retry state; no fabricated dates or SLA |
| Identity GET `/api/v1/admin/order-api/orders[/queue|/{id}]` | Fixed upstream projection and server bearer; no-store | Upstream bounded by 8 seconds and 1 MiB | Existing ACTIVE employee gate plus Order's JWT policy; no browser identity headers | Denial propagated; no redirects or arbitrary targets |
| IAM GET `/api/v1/admin/access/{employees,roles,permissions}[/{id}]` | Versioned envelope, real calculatedAt, known lifecycle; empty arrays/counts | UI skeleton / detail pending | Required permission checked by task 2 producer; accessReview controls review fields | Producer absent → Web 503; malformed/version mismatch → 502; marked missing resource → 404; no mock fallback |
| Web `/api/admin/access/...` | Validated UI DTO; unknown permission catalog codes preserved, not treated as grants | Retry and loading states | Cookie only; no live `/users/me` permission substitution | Mutations 405; no credential exposure |

Access Review shows **current configured access**, not an inventory of unexpired
JWT permissions. Missing task 2 lifecycle/projection fields are an unavailable
capability, never invented dates, revision, impact or status. Existing CRUD APIs
are not silently aliased to the new projections. Role mutations remain owned by
task 2. Common BFF errors include code, safe message, requestId and errors.

## Procurement service authorization, PO actions and receiving gateway (2.10.0)

Identity migration `V31__seed_procurement_permissions.sql` adds the five permissions
below to existing enabled, non-archived ADMIN roles. It creates no account, role or
scope assignment. V31 follows the deployed Shipping seeds V29 and V30. Check the
deployed Flyway history before applying new Identity seeds. After migration, run
PermissionSync for affected employees (`forceRelogin=false`) and refresh/login:
an existing token is unchanged.
During rollout an employee with a stale token still receives 403, not a role-based
bypass. This seed alone does not deploy a gateway route, BFF relay or Web screen.

Kong configuration now allowlists thirty-seven operations in `admin-stable.openapi.yaml`:
six supplier/material/offer GETs, PO create/detail, receipt create/detail and inspection.
PO submit/approve/reject/send/supplier-response/cancel/close are also exposed.
Revision create/history are exposed too. OPTIONS is preflight only.
PO list/draft editing and receipt variance resolution are exposed too. Other
supply-plan paths, health probes and arbitrary suffixes are
not exposed by these routes. Authorization is Bearer
JWT only; the contract's global cookie alternative does not apply to these operations.
Web session relay/UI is not implemented by this change.

| Read flow | Success / empty | Loading | Authentication / scope | Error |
|---|---|---|---|---|
| GET supplier contracts/detail | 200 contract/page, every revision/status; known supplier with none gives items []; limit/offset without total; legacy file reference is unverified metadata, no download capability | Detail/history skeleton; preserve pagination; no cross-page snapshot guarantee | EMPLOYEE with MANAGE GLOBAL even for reads of commercial terms; VIEW-only/warehouse grants and roles insufficient | 400 malformed UUID/page; 401 invalid JWT; 403 missing MANAGE GLOBAL; 404 absent supplier/contract; 500 safe dependency error, never fabricated empty page |
| POST supplier contracts | 201 frozen DRAFT revision; fresh key deliberately creates next revision for same supplier/number; metadata only, document_file_id omitted/empty | Retain key/normalized terms on retry; GET current state after replay | Same MANAGE GLOBAL gate; creator from signed identity, no client actor override | 400 invalid fields/dates/key or unsupported file/link; 401/403 auth; 404 missing supplier; 409 inactive supplier or changed actor/key command; 500 rolls back revision/history/result |
| POST contract activate | 200 frozen ACTIVE result; terms preserved; future start allowed, ACTIVE does not imply effective now; no new maker-checker policy | Retain key/exact contract expected_updated_at; refresh controls after replay | Same MANAGE GLOBAL gate, rechecked on replay | 400 invalid JSON/key/timestamp; 401/403; 404 missing contract; 409 stale state/timestamp, inactive supplier, expired end, overlapping ACTIVE supplier/scope interval across any numbers, or changed command; 500 atomic status/history/result rollback |
| POST contract terminate | 200 frozen TERMINATED result; trimmed reason and actor audited; terms/effective range preserved; no PO/finance/stock effect | Retain key/timestamp/reason; terminal contract cannot reactivate, new terms need new revision | Same MANAGE GLOBAL gate | 400 missing/invalid reason/key/timestamp; 401/403; 404 missing contract; 409 non-ACTIVE/stale/reused key; 500 atomic rollback, safe retry |
| PUT supplier/material detail | 200 frozen committed full edit; preserve status, creation and preference; omitted optional fields clear; codes/base_unit immutable | Retain key/body/exact expected_updated_at including fractions; disable duplicate save; GET current state after replay | EMPLOYEE with MANAGE GLOBAL; current auth required on replay, no role bypass | 400 invalid key/timestamp/body; 401/403 auth; 404 missing record; 409 stale timestamp, immutable field or changed actor/key command, duplicate supplier legal ID; 500 atomic rollback, safe retry |
| PATCH supplier/material status | 200 frozen result; suspension clears all supplier preferences, material inactivity clears its preference; reactivation never restores; affected material timestamps advance | Same retry policy; reload affected materials after cleanup, no optimistic success before response | Same MANAGE GLOBAL gate | 400 invalid state/timestamp/key/JSON; 401/403 auth; 404 absent; 409 stale/reused key; 500 rolls back status, preference cleanup and result |
| PUT material preferred-supplier | 200 frozen material; required supplier_id is nonzero UUID to select or empty string to clear; clearing inactive material allowed | Retain selection/key/material timestamp; refresh current material after replay | Same MANAGE GLOBAL gate | 400 missing/null/invalid supplier_id or timestamp/key; 401/403; 404 missing material/supplier; 409 stale/reused key, inactive parent or no active effective matching-unit price; 500 no partial selection |
| PATCH supplier offer status | 200 frozen offer; price terms/version unchanged; deactivating last eligible price clears matching preference; active does not imply currently effective | Use offer timestamp, not price version or parent timestamp; refresh current versions/material after completion | Same MANAGE GLOBAL gate | 400 missing active/key/timestamp; 401/403; 404 absent parent/offer; 409 stale/reused key, inactive parent/unit mismatch or overlap when enabling; 500 rolls back toggle/cleanup/result |
| POST suppliers/materials | 201 original committed resource, initially ACTIVE; matching retry returns frozen result even after later changes; GET current detail | Retain entered fields and same key on retry; disable duplicate submit | Signed EMPLOYEE with MANAGE GLOBAL; VIEW/warehouse grants and role alone do not authorize; auth rechecked on replay | 400 missing/invalid key, JSON or fields; 401 invalid JWT; 403 missing grant; 409 duplicate code/legal identifier or actor/key reused for another kind/payload; 500 dependency failure, no partial resource or consumed key |
| POST suppliers/{id}/offers | 201 immutable create result with version/effective range; closes earlier open-ended active version atomically; existing PO snapshots unchanged | Retain key and explicit start date; reload versions after replay | Same MANAGE GLOBAL gate | 400 invalid UUID/key/body/date/price/quantity; 401/403 auth; 404 missing parent; 409 inactive parent, unit mismatch, overlapping active range or changed key payload; 500 rollback includes previous window closing |
| GET suppliers/materials | 200 page with items, limit, offset; empty items array, never null; no global total is claimed | Retain filters; disable duplicate pagination requests | 401 invalid/missing JWT; 403 known non-employee or missing PROCUREMENT_VIEW#GLOBAL, including warehouse-only grants | 400 invalid limit/offset; 500 safe dependency error, not a fabricated empty result |
| GET supplier/material detail | 200 domain record; omitted optional fields remain absent | Detail skeleton | Same JWT/GLOBAL gate; ADMIN role alone is insufficient | 400 malformed UUID; 404 unknown record; 500 dependency failure |
| GET supplier/material offers | 200 items array; known parent without offers returns []; all price versions included, no pagination/effective filter | Price comparison pending | Same JWT/GLOBAL gate | 400 malformed UUID; 404 unknown parent; 500 dependency failure |
| POST purchase-orders | 201 new DRAFT or existing current PO on same creator/key/payload; no automatic approval/send | Disable duplicate submit; retain Idempotency-Key across retry | MANAGE GLOBAL; signed employee supplies creator | 400 invalid JSON/key/fields; 404 missing references; 409 changed payload or lifecycle/offer conflict; 500 dependency failure |
| GET purchase-orders/{id} | 200 current lifecycle and price snapshots for the current revision | Detail pending | VIEW GLOBAL | 400 invalid UUID; 404 missing PO; 500 dependency failure |
| GET purchase-orders | 200 items/limit/offset; empty array for no matches or unknown supplier; created_at DESC then UUID ASC; no global total | Retain supplier/status filters and pagination; no cross-page frozen snapshot | VIEW GLOBAL, not warehouse-only VIEW | 400 invalid/nonzero supplier UUID, status, limit or offset; 401/403 auth; 500 dependency failure, never fabricated empty data |
| PUT purchase-orders/{id} | 200 edited DRAFT or frozen committed edit; preserves revision/creator/plan linkage; no archive or approval | Retain Idempotency-Key/expected_version/full replacement body; GET current detail after replay | MANAGE GLOBAL; original creator retained, creator-only maker-checker unchanged | 400 invalid key/version/body/offer quantity; 401/403 auth; 404 missing PO/reference; 409 non-draft, stale version or key conflict; 500 failure rolls back PO/lines/history/result |
| POST purchase-orders/{id}/submit | 200 PENDING_APPROVAL or original committed action snapshot on matching replay | Retain key and expected_version; disable duplicate action | MANAGE GLOBAL | 400 invalid key/body/version; 401 invalid JWT; 403 missing grant; 404 missing PO; 409 stale version/state or reused key with changed command; 500 dependency failure |
| POST purchase-orders/{id}/approve | 200 APPROVED or original committed action snapshot | Retain key/version; refresh current PO after completion | APPROVE GLOBAL; creator cannot approve | Same errors as submit; self-approval is 409 |
| POST purchase-orders/{id}/reject | 200 REJECTED or original committed action snapshot | Retain key/version and reason | APPROVE GLOBAL; creator cannot reject | Same errors as submit; blank reason is 400; self-rejection is 409 |
| POST purchase-orders/{id}/send | 200 SENT or original committed action snapshot; no email/supplier transport is invoked | Retain key/version; do not create a new key on network retry | MANAGE GLOBAL | Same errors as submit; fresh key on already SENT PO is 409 |
| POST purchase-orders/{id}/supplier-response | 200 ACKNOWLEDGED, CHANGE_REQUESTED or SUPPLIER_DECLINED; matching retry returns frozen command result | Retain key, version, response and note; GET current state after replay | MANAGE GLOBAL; employee records supplier evidence, not supplier authentication | 400 missing key/version, invalid response or missing required note; 401/403 auth; 404 missing PO; 409 stale state/version or changed command; 500 dependency failure |
| POST purchase-orders/{id}/cancel | 200 CANCELLED with audited reason; frozen on replay | Retain key/version/reason | MANAGE GLOBAL | 400 invalid body/key/reason; 401/403 auth; 404 missing PO; 409 sent/terminal state, stale version or key conflict; 500 dependency failure |
| POST purchase-orders/{id}/close | 200 CLOSED with received and accepted quantities preserved; no refund or Inventory reversal | Retain key/version/reason; resolve open variances before retrying | MANAGE GLOBAL | Same errors as cancel; open receipt variance is 409; new receipts/inspections after closure fail |
| GET purchase-orders/{id}/revisions | 200 archived revisions descending, with limit/offset; empty items array for known PO without archives; live revision excluded | History skeleton; retain pagination; no fabricated total | VIEW GLOBAL; warehouse-only VIEW is insufficient | 400 invalid UUID/limit/offset; 401 invalid JWT; 403 insufficient grant; 404 unknown PO; 500 dependency failure, never fabricated empty history |
| POST purchase-orders/{id}/revisions | 200 new DRAFT or frozen committed revision result; old issued terms remain archived | Retain key/version/reason/lines; refresh current detail after replay; require approval again | MANAGE GLOBAL; signed reviser becomes creator and cannot approve/reject own new draft | 400 invalid key/version/body/reason or changed supplier; 401/403 auth; 404 missing PO/reference; 409 stale state/version, any receipt, or changed command; 500 DB/dependency failure with no partial archive or consumed key |
| POST goods-receipts | 201 draft/current receipt for same receiver/key/payload; draft has no Inventory effect | Retain key and user-entered data on retry | RECEIVE GLOBAL or matching request warehouse | 400 invalid JSON/key/fields; 403 foreign warehouse; 404 missing PO; 409 changed payload/state conflict; 500 dependency failure |
| GET goods-receipts/{id} | 200 snapshot, including inspection/variance evidence | Detail pending | VIEW GLOBAL or RECEIVE GLOBAL/matching stored warehouse; warehouse VIEW never bypasses | 400 invalid UUID; 403 foreign receipt; 404 unknown receipt; 500 dependency failure |
| POST goods-receipts/{id}/inspect | 200 inspection/current receipt; identical retry does not update PO/history/outbox again; physical stock remains Inventory QUARANTINE | Retain same key/payload; disable duplicate action | RECEIVE GLOBAL or matching stored warehouse; signed employee is inspector | 400 invalid key/JSON/quantity; 403 wrong warehouse; 404 missing receipt; 409 changed key/actor/payload or historical inspection without evidence; 500 dependency failure, safe retry with unchanged key |
| POST goods-receipts/{id}/variances/{varianceID}/resolve | 200 frozen committed receipt result; records decision only, no quantity/Inventory/finance effect | Retain key, receipt expected_version, decision and note; GET current detail after replay | VARIANCE_RESOLVE GLOBAL or matching stored receipt warehouse, rechecked for replay; separately needs existing VIEW/RECEIVE grant to load receipt detail | 400 invalid key/version/body/decision/note or uninspected receipt; 401 invalid JWT; 403 wrong permission/warehouse; 404 receipt/variance absent; 409 stale version, already resolved without matching evidence, changed command or terminal PO; 500 dependency failure with atomic rollback |

Receipt inspection requires schema migration 000014 before deploying the new binary.
Idempotency evidence is stored in the same PostgreSQL transaction as receipt, PO,
history and outbox. Normalization trims inspection strings and sorts lines by ID;
decimal text remains significant. Evidence has no cache TTL. Replays return current
resource state, not an immutable historical HTTP response. No key is consumed by
validation failures or rolled-back transactions. Private inspection callers must
also supply the newly required header.

The four PO actions require migration 000015, Idempotency-Key and expected_version.
Reject additionally requires a nonblank reason; other actions do not accept reason.
Unlike create/inspect replay, PO action replay returns a frozen committed snapshot,
not current PO state; GET the PO before displaying current workflow controls.
Signed actor/key is shared across all nine PO action endpoints and binds resource, action,
expected version and trimmed reason. Changed command returns 409. Evidence and
PO/history commit atomically, with no TTL; failures do not consume the key.
Current JWT and operation permissions are required even for replay. Existing
private HTTP clients must adopt the new header/body requirements.

Supplier-response/cancel/close additionally require migration 000016, preserving
all 000015 evidence. Response body uses expected_version, response and optional
note (nonblank for CHANGE_REQUESTED/DECLINED); cancel/close use expected_version
and nonblank reason. Trimmed note and the exact response are bound to the key.
Closure rechecks open variances in the PO transaction; prior quantities are never
zeroed. These operations do not communicate with the supplier or reverse payments.
Revision create/history additionally require migration 000017 after 000015/000016.
Revision fingerprint includes supplier/date/trimmed notes/reason and ordered
lines; quantity text and line order remain significant. Replay reads the original
committed DRAFT before consulting current offers, even after later revisions.
Archive, PO/lines, history and command result commit together; failed commands
consume no revision number/key. Any receipt blocks revision, even a draft receipt.
Archived snapshots are protected against ordinary UPDATE/DELETE/TRUNCATE; database
owners can still deliberately disable those guards. Rollback refuses to discard
completed revision evidence. The read page contains only prior archived revisions,
newest-first, limit 1..100 and nonnegative offset; it is not the live current PO.

Draft PUT requires migration 000018 and uses EDIT_DRAFT in the same journal. Same
request replays before consulting offers even after submit; it cannot create a
new revision or silently overwrite a competing edit. Supplier/lines/notes/date
are full replacements; omitted optional values clear them. Revision and original
creator/supply-plan linkage are preserved. No new editor-exclusion approval policy
is introduced. Existing private PUT callers must add key/version. Previously lost
revision numbering is not reconstructed; no live data repair is performed.

Variance resolution requires migration 000019, mandatory key/receipt version,
normalized decision and note. Its signed actor/key namespace is separate from PO,
receipt creation and inspection. Matching replay returns the original frozen
receipt snapshot even after later decisions/closure; permissions remain mandatory.
Receipt/PO/history/result commit atomically and evidence has no TTL. Receipt -> PO
locking serializes decisions across receipts so the last resolution sees all
others. PO completion derives from accepted quantities without changing any
quantity or emitting another receipt event. No Inventory QC release or refund is
performed. No fresh resolution may reopen a closed PO. Rollback cannot discard
completed decisions; historical items without evidence return 409 rather than
fabricating replay results. Physical disposition remains separate.

All Procurement HTTP errors, including private operations, now use the shared flat
`Error` envelope (`code`, safe `message`, `requestId`), replacing the unpublished
legacy `{error:{code,message}}` shape. Internal consumers must migrate. Admin
responses are `Cache-Control: no-store`. A bounded safe `X-Request-Id` is preserved
for gateway correlation; otherwise a new UUID is generated. It never grants access.

Procurement's `/api/v1/admin/procurement/*` endpoints accept an Identity-issued
RS256 bearer JWT and require `principal_type=EMPLOYEE`, `user_id`, and the signed
`permission_grants` claim. Procurement no longer treats internal-token or user
role headers as user authentication. Its BFF/Gateway must forward the bearer
token and keep direct upstream access private. The service audience
is configurable; align it with Identity (currently expected to be `omama-api`).

| Procurement route family | Required grant | Scope/result |
|---|---|---|
| Supplier, material, offer, PO, and supply-plan reads; supply-plan preview | `PROCUREMENT_VIEW` | `GLOBAL` |
| Supplier, material, offer, contract reads and changes; PO and supply-plan changes excluding approvals | `PROCUREMENT_MANAGE` | `GLOBAL` |
| PO and supply-plan approve/reject actions | `PROCUREMENT_APPROVE` | `GLOBAL`; creator cannot approve their own submission |
| Goods receipt create/inspect; receipt read for warehouse staff | `PROCUREMENT_RECEIVE` | Matching `WAREHOUSE#<warehouseCode>`; operational admins may receive `GLOBAL` |
| Goods receipt variance resolution | `PROCUREMENT_VARIANCE_RESOLVE` | Matching `WAREHOUSE#<warehouseCode>`; operational admins may receive `GLOBAL` |

Missing/invalid credentials produce 401. A valid employee token missing the
required permission or matching warehouse scope produces 403. These operations
other than the thirty-seven operations above remain absent from frontend OpenAPI paths
and the Procurement Kong allowlist. The policy summary for those private operations
is retained in the draft OpenAPI metadata. A gateway read route does not create a
Web session adapter or make private mutations a stable frontend contract.
## Permission sync semantics

- The IAM database is the source of truth; Keycloak user attributes are a projection used to mint tokens.
- V52 seeds the 25 Web Admin registry codes that were missing from `iam_permissions` (B2B, packing, product, employee-account, dashboard, access-review, delivery/shipment-management, return-financial) and re-asserts the `SUPER_ADMIN` grant rows against the full catalogue; role permission reads for `SUPER_ADMIN` return the whole catalogue, so the role list, the permission catalogue page and the session permission count agree. The Web Admin registry covers the whole catalogue and alias expansion is de-duplicated.
- V48 seeds the protected `SUPER_ADMIN` role with every current permission. An ACTIVE GLOBAL `SUPER_ADMIN` assignment resolves the full current `iam_permissions` catalogue as `CODE#GLOBAL` at sync time, including permissions seeded later; `ADMIN` keeps explicit grants only. Sync to Keycloak and refresh the session after assignment; SQL alone cannot update issued JWTs.
- `GET .../effective-permissions` returns the *configured* grants recomputed from the database. An access token already issued is immutable and only reflects changes after the next refresh; the response includes `tokenNote` so the UI can label "configured" vs "in token".
- `POST .../sync-permissions` is the reconciliation path after a failed sync. Failures are audited as `IAM_PERMISSION_SYNC_FAILED` with the trigger and error code. A `502` means Keycloak rejected/failed the update and the call can be retried.
- Revocation paths (revoke assignment, reduce role permissions, disable role, suspend account) sync and then force re-login: Keycloak sessions are revoked and BFF sessions removed.

## Identity lifecycle

- A disabled role remains in list and detail with `isEnabled=false`. Assignment to it returns 409. Re-enabling the role allows a new assignment.
- Invitation acceptance requires the exact Keycloak issuer and subject bound to the pending principal. An expired invitation returns 410. Revoked and accepted invitations return 409.

## Stable operations

| Operation | Backlog | Lifecycle | Success | Empty | Invalid 400/422 | 401 | 403 | 404 | 409 | 429 | Server 500/503 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `GET /api/v1/admin/users` | EPIC_22 | stable | 200 | 200 (collection empty) | 400/— | 401 | 403 | — | — | — | 500/503 |
| `GET /api/v1/admin/users/{principalId}` | EPIC_22 | stable | 200 | N/A | —/— | 401 | 403 | 404 | — | — | 500/503 |
| `POST /api/v1/admin/users/{principalId}/password/reset` | EPIC_22 | stable | 200 | N/A | 400/422 | 401 | 403 | 404 | — | — | 500/503 |
| `POST /api/v1/admin/users/{principalId}/sessions/revoke` | EPIC_22 | stable | 200 | N/A | —/— | 401 | 403 | 404 | — | — | 500/503 |
| `POST /api/v1/admin/users/employee` | EPIC_22 | stable | 200 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `PATCH /api/v1/admin/users/{principalId}/status` | EPIC_22 | stable | 200 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `POST /api/v1/admin/employee-invitations` | EPIC_22 | stable | 200 | N/A | 400/422 | 401 | 403 | — | 409 | — | 500/503 |
| `GET /api/v1/admin/employee-invitations/{invitationId}` | EPIC_22 | stable | 200 | N/A | —/— | 401 | 403 | 404 | — | — | 500/503 |
| `DELETE /api/v1/admin/employee-invitations/{invitationId}` | EPIC_22 | stable | 204 | N/A | —/— | 401 | 403 | 404 | 409 | — | 500/503 |
| `POST /api/v1/public/auth/employee-invitations/{invitationId}/accept` | EPIC_22 | stable | 200 | N/A | 400/— | 401 | 403 | 404 | 409 | — | 500/502 |
| `GET /api/v1/admin/employees` | EPIC_22 | stable | 200 | 200 (empty array) | 400/— | 401 | 403 | — | — | — | 500 |
| `GET /api/v1/admin/role-assignments` | EPIC_22 | stable | 200 | 200 (collection empty) | 400/— | 401 | 403 | — | — | — | 500/503 |
| `POST /api/v1/admin/role-assignments` | EPIC_22 | stable | 200/201 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `PATCH /api/v1/admin/role-assignments/{assignmentId}` | EPIC_22 | stable | 200 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `DELETE /api/v1/admin/role-assignments/{assignmentId}` | EPIC_22 | stable | 200/204 | N/A | 400/— | 401 | 403 | 404 | 409 | — | 500/503 |
| `GET /api/v1/admin/iam/principals/{principalId}/effective-permissions` | EPIC_22 | stable | 200 | 200 (empty array) | —/— | 401 | 403 | — | — | — | 500/503 |
| `POST /api/v1/admin/iam/principals/{principalId}/sync-permissions` | EPIC_22 | stable | 200 | N/A | —/— | 401 | 403 | 404 | — | — | 500/502/503 |
| `GET /api/v1/admin/roles` | EPIC_22 | stable | 200 | 200 (collection empty) | 400/— | 401 | 403 | — | — | — | 500/503 |
| `POST /api/v1/admin/roles` | EPIC_22 | stable | 201 | N/A | 400/422 | 401 | 403 | — | 409 | — | 500/503 |
| `GET /api/v1/admin/roles/{roleId}` | EPIC_22 | stable | 200 | N/A | —/— | 401 | 403 | 404 | — | — | 500/503 |
| `PATCH /api/v1/admin/roles/{roleId}` | EPIC_22 | stable | 200 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `DELETE /api/v1/admin/roles/{roleId}` | EPIC_22 | stable | 200/204 | N/A | 400/— | 401 | 403 | 404 | 409 | — | 500/503 |
| `GET /api/v1/admin/roles/{roleId}/permissions` | EPIC_22 | stable | 200 | 200 (collection empty) | —/— | 401 | 403 | 404 | — | — | 500/503 |
| `PUT /api/v1/admin/roles/{roleId}/permissions` | EPIC_22 | stable | 200 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `POST /api/v1/admin/roles/{roleId}/permissions` | EPIC_22 | stable | 200 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `DELETE /api/v1/admin/roles/{roleId}/permissions/{permissionCode}` | EPIC_22 | stable | 204 | N/A | —/— | 401 | 403 | 404 | 409 | — | 500/503 |
| `GET /api/v1/admin/b2b/quote-requests` | EPIC_18 | stable | 200 | 200 (collection empty) | 400/— | 401 | 403 | — | — | — | 500/503 |
| `GET /api/v1/admin/b2b/quote-requests/{requestId}` | EPIC_18 | stable | 200 | N/A | —/— | 401 | 403 | 404 | — | — | 500/503 |
| `POST /api/v1/admin/b2b/quote-requests/{requestId}/actions` | EPIC_18 | stable | 200 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `GET /api/v1/admin/b2b/quote-requests/{requestId}/files` | EPIC_18 | stable | 200 | 200 (collection empty) | —/— | 401 | 403 | 404 | — | — | 500/503 |
| `GET /api/v1/admin/b2b/quote-requests/{requestId}/versions` | EPIC_18 | stable | 200 | 200 (collection empty) | —/— | 401 | 403 | 404 | — | — | 500/503 |
| `GET /api/v1/admin/catalog/categories` | EPIC_04 | stable | 200 | 200 (collection empty) | 400/— | 401 | 403 | — | — | — | 500 |
| `POST /api/v1/admin/catalog/categories` | EPIC_04 | stable | 201 | N/A | 400/— | 401 | 403 | 404 | 409 | — | 500 |
| `GET /api/v1/admin/catalog/categories/{categoryId}` | EPIC_04 | stable | 200 | N/A | —/— | 401 | 403 | 404 | — | — | 500 |
| `PUT /api/v1/admin/catalog/categories/{categoryId}` | EPIC_04 | stable | 200 | N/A | 400/— | 401 | 403 | 404 | 409 | — | 500 |
| `PATCH /api/v1/admin/catalog/categories/{categoryId}` | EPIC_04 | stable | 200 | N/A | 400/— | 401 | 403 | 404 | 409 | — | 500 |
| `DELETE /api/v1/admin/catalog/categories/{categoryId}` | EPIC_04 | stable | 200 | N/A | —/— | 401 | 403 | 404 | 409 | — | 500 |
| `GET /api/v1/admin/catalog/products` | EPIC_04 | stable | 200 | 200 (collection empty) | 400/— | 401 | 403 | — | — | — | 500/503 |
| `GET /api/v1/admin/catalog/products/{productId}` | EPIC_04 | stable | 200 | N/A | —/— | 401 | 403 | 404 | — | — | 500/503 |
| `POST /api/v1/admin/catalog/products` | EPIC_04 | stable | 201 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `PATCH /api/v1/admin/catalog/products/{productId}` | EPIC_04 | stable | 200 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `PUT /api/v1/admin/catalog/products/{productId}` | EPIC_04 | stable (legacy) | 200 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `POST /api/v1/admin/catalog/products/{productId}/transition` | EPIC_04 | stable | 200 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `POST /api/v1/admin/catalog/products/{productId}/skus` | EPIC_04 | stable | 201 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `GET /api/v1/admin/catalog/products/{productId}/skus/{skuId}` | EPIC_04 | stable | 200 | N/A | —/— | 401 | 403 | 404 | — | — | 500/503 |
| `PATCH /api/v1/admin/catalog/products/{productId}/skus/{skuId}` | EPIC_04 | stable | 200 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `GET /api/v1/admin/catalog/products/{productId}/skus/{skuId}/prices` | EPIC_04 | stable | 200 | 200 (empty list) | 400/— | 401 | 403 | 404 | — | — | 500/503 |
| `PUT /api/v1/admin/catalog/products/{productId}/skus/{skuId}/prices` | EPIC_04 | stable | 200 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `POST /api/v1/admin/catalog/products/{productId}/skus/{skuId}/prices` | EPIC_04 | stable | 201 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `DELETE /api/v1/admin/catalog/products/{productId}/skus/{skuId}/prices/{priceId}` | EPIC_04 | stable | 200 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `POST /api/v1/admin/catalog/products/{productId}/images` | EPIC_04 | stable | 201 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `PATCH /api/v1/admin/catalog/products/{productId}/images/{imageId}` | EPIC_04 | stable | 200 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `POST /api/v1/admin/catalog/products/{productId}/images/{imageId}/review` | EPIC_04 | stable | 200 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `DELETE /api/v1/admin/catalog/products/{productId}/images/{imageId}` | EPIC_04 | stable | 200 | N/A | —/— | 401 | 403 | 404 | — | — | 500/503 |
| `GET /api/v1/admin/catalog/stock-projections` | EPIC_04 | stable | 200 | 200 (collection empty) | 400/— | 401 | 403 | — | — | — | 500/503 |
| `GET /api/v1/admin/inventory/skus` | EPIC_09 | stable | 200 | 200 (collection empty) | 400/— | 401 | 403 | — | — | — | 500/503 |
| `GET /api/v1/admin/inventory/skus/{skuId}` | EPIC_09 | stable | 200 | N/A | —/— | 401 | 403 | 404 | — | — | 500/503 |
| `GET /api/v1/admin/inventory/workbench` | EPIC_09 | stable | 200 | N/A | 400/— | 401 | 403 | — | — | — | 500/503 |
| `POST /api/v1/admin/inventory/workbench/adjustments` | EPIC_09 | stable | 202 | N/A | 400/422 | 401 | 403 | — | 409 | — | 500/503 |
| `POST /api/v1/admin/inventory/workbench/issues` | EPIC_09 | stable | 200 | N/A | 400/422 | 401 | 403 | — | 409 | — | 500/503 |
| `POST /api/v1/admin/inventory/workbench/receipts` | EPIC_09 | stable | 200 | N/A | 400/422 | 401 | 403 | — | 409 | — | 500/503 |
| `GET /api/v1/admin/orders` | EPIC_08 | stable | 200 | 200 (collection empty) | 400/— | 401 | 403 | — | — | — | 500/503 |
| `GET /api/v1/admin/orders/{orderId}` | EPIC_08 | stable | 200 | N/A | —/— | 401 | 403 | 404 | — | — | 500/503 |
| `GET /api/v1/admin/packing/tasks` | EPIC_10 | stable | 200 | 200 (collection empty) | 400/— | 401 | 403 | — | — | — | 500/503 |
| `GET /api/v1/admin/packing/tasks/{taskId}` | EPIC_10 | stable | 200 | N/A | —/— | 401 | 403 | 404 | — | — | 500/503 |
| `GET /api/v1/admin/packing/workbench/tasks` | EPIC_10 | stable | 200 | 200 (collection empty) | 400/— | 401 | 403 | — | — | — | 500/503 |
| `GET /api/v1/admin/packing/workbench/tasks/{taskId}` | EPIC_10 | stable | 200 | N/A | —/— | 401 | 403 | 404 | — | — | 500/503 |
| `PATCH /api/v1/admin/packing/workbench/tasks/{taskId}/checklist/{itemId}` | EPIC_10 | stable | 200 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `POST /api/v1/admin/packing/workbench/tasks/{taskId}/complete` | EPIC_10 | stable | 200 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `GET /api/v1/admin/payments/cases` | EPIC_07, EPIC_24 | stable | 200 | 200 (collection empty) | 400/— | 401 | 403 | — | — | — | 500/503 |
| `GET /api/v1/admin/payments/cases/{caseId}` | EPIC_07, EPIC_24 | stable | 200 | N/A | —/— | 401 | 403 | 404 | — | — | 500/503 |
| `GET /api/v1/admin/returns/cases` | EPIC_14 | draft | 200 | 200 (collection empty) | 400/— | 401 | 403 | — | — | — | 500/503 |
| `GET /api/v1/admin/returns/cases/{caseId}` | EPIC_14 | draft | 200 | N/A | —/— | 401 | 403 | 404 | — | — | 500/503 |
| `GET /api/v1/admin/session` | EPIC_22, EPIC_23 | stable | 200 | N/A | 400/— | 401 | 403 | — | — | — | 500/503 |
| `GET /api/v1/admin/shipping/shipments` | EPIC_11 | stable | 200 | 200 (collection empty) | 400/— | 401 | 403 | — | — | — | 500/503 |
| `GET /api/v1/admin/shipping/shipments/{shipmentId}` | EPIC_11 | stable | 200 | N/A | —/— | 401 | 403 | 404 | — | — | 500/503 |
| `GET /api/v1/admin/shipping/workbench/shipments` | EPIC_11 | stable | 200 | 200 (collection empty) | 400/— | 401 | 403 | — | — | — | 500/503 |
| `GET /api/v1/admin/shipping/workbench/shipments/{shipmentId}` | EPIC_11 | stable | 200 | N/A | —/— | 401 | 403 | 404 | — | — | 500/503 |
| `GET /api/v1/admin/support/tickets` | EPIC_16 | stable | 200 | 200 (collection empty) | 400/— | 401 | 403 | — | — | — | 500/503 |
| `GET /api/v1/admin/support/tickets/{ticketId}` | EPIC_16 | stable | 200 | N/A | —/— | 401 | 403 | 404 | — | — | 500/503 |
| `POST /api/v1/admin/support/tickets/{ticketId}/release` | EPIC_16 | stable | 200 | N/A | 400/— | 401 | 403 | 404 | 409 | 429 | 503 |
| `GET /api/v1/admin/coupons` | EPIC_17 | stable | 200 | 200 (collection empty) | 400/— | 401 | 403 | — | — | — | 500/503 |
| `POST /api/v1/admin/coupons` | EPIC_17 | stable | 201 | N/A | 400/— | 401 | 403 | — | 409 | — | 500/503 |
| `PUT /api/v1/admin/coupons/{couponID}` | EPIC_17 | stable | 200 | N/A | 400/— | 401 | 403 | 404 | 409 | — | 500/503 |
| `POST /api/v1/admin/coupons/{couponID}/publish` | EPIC_17 | stable | 200 | N/A | —/— | 401 | 403 | 404 | 409 | — | 500/503 |
| `POST /api/v1/admin/coupons/{couponID}/pause` | EPIC_17 | stable | 200 | N/A | 400/— | 401 | 403 | 404 | 409 | — | 500/503 |
| `GET /api/v1/admin/customers` | EPIC_17 | stable | 200 | 200 (collection empty) | 400/— | 401 | 403 | — | — | — | 500/503 |
| `GET /api/v1/admin/customers/{customerID}` | EPIC_17 | stable | 200 | N/A | 400/— | 401 | 403 | 404 | — | — | 500/503 |
| `GET /api/v1/admin/promotion-api/coupons` | EPIC_17 | stable | 200 | 200 (collection empty) | 400/— | 401 | 403 | 404 | — | — | 502/503 |
| `POST /api/v1/admin/promotion-api/coupons` | EPIC_17 | stable | 201 | N/A | 400/— | 401 | 403 | 404 | 409 | — | 502/503 |
| `PUT /api/v1/admin/promotion-api/coupons/{couponID}` | EPIC_17 | stable | 200 | N/A | 400/— | 401 | 403 | 404 | 409 | — | 502/503 |
| `POST /api/v1/admin/promotion-api/coupons/{couponID}/publish` | EPIC_17 | stable | 200 | N/A | —/— | 401 | 403 | 404 | 409 | — | 502/503 |
| `POST /api/v1/admin/promotion-api/coupons/{couponID}/pause` | EPIC_17 | stable | 200 | N/A | 400/— | 401 | 403 | 404 | 409 | — | 502/503 |
| `GET /api/v1/admin/profile-api/customers` | EPIC_17 | stable | 200 | 200 (collection empty) | 400/— | 401 | 403 | 404 | — | — | 502/503 |
| `GET /api/v1/admin/profile-api/customers/{customerID}` | EPIC_17 | stable | 200 | N/A | 400/— | 401 | 403 | 404 | — | — | 502/503 |
| `GET /api/v1/audit/audit_entries` | EPIC_22 | stable | 200 | 200 (empty array) | 400/— | 401 | 403 | — | — | 429 | 503 |
| `GET /api/v1/audit/rpc/integrity` | EPIC_22 | stable | 200 | N/A | 400/— | 401 | 403 | — | — | 429 | 503 |

## Draft and planned operations

These rows are proposals. Backend may refine them, but must record the decision and update the OpenAPI contract before frontend integration.

| Operation | Backlog | Lifecycle | Success | Empty | Invalid 400/422 | 401 | 403 | 404 | 409 | 429 | Server 500/503 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `POST /api/v1/admin/orders/{orderId}/actions` | EPIC_08 | draft | 200 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `POST /api/v1/admin/packing/tasks/{taskId}/assignments` | EPIC_10 | draft | 200 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `POST /api/v1/admin/shipping/shipments/{shipmentId}/actions` | EPIC_11 | draft | 200 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `POST /api/v1/admin/payments/cases/{caseId}/actions` | EPIC_07, EPIC_24 | draft | 202 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `POST /api/v1/admin/returns/cases/{caseId}/actions` | EPIC_14 | draft | 200 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `POST /api/v1/admin/support/tickets/{ticketId}/actions` | EPIC_16 | draft | 200 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `POST /api/v1/admin/support/tickets/{ticketId}/messages` | EPIC_16 | draft | 201 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `POST /api/v1/admin/support/tickets/{ticketId}/internal-notes` | EPIC_16 | draft | 201 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `POST /api/v1/admin/inventory/approval-requests/{approvalRequestId}/decision` | EPIC_09 | planned | 200 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `GET /api/v1/admin/procurement/supply-plans` | EPIC_08 | draft | 200 | 200 (collection empty) | 400/— | 401 | 403 | — | — | — | 500 |
| `POST /api/v1/admin/procurement/supply-plans` | EPIC_08 | draft | 201 | N/A | 400/— | 401 | 403 | — | 409 | — | 500 |
| `POST /api/v1/admin/procurement/supply-plans/preview` | EPIC_08 | draft | 200 | N/A | 400/— | 401 | 403 | — | — | — | 500 |
| `GET /api/v1/admin/procurement/supply-plans/{supplyPlanID}` | EPIC_08 | draft | 200 | N/A | 400/— | 401 | 403 | 404 | — | — | 500 |
| `GET /api/v1/admin/procurement/supply-plans/{supplyPlanID}/revisions` | EPIC_08 | draft | 200 | 200 (collection empty) | 400/— | 401 | 403 | 404 | — | — | 500 |
| `POST /api/v1/admin/procurement/supply-plans/{supplyPlanID}/revisions` | EPIC_08 | draft | 200 | N/A | 400/— | 401 | 403 | 404 | 409 | — | 500 |
| `POST /api/v1/admin/procurement/supply-plans/{supplyPlanID}/submit` | EPIC_08 | draft | 200 | N/A | 400/— | 401 | 403 | 404 | 409 | — | 500 |
| `POST /api/v1/admin/procurement/supply-plans/{supplyPlanID}/approve` | EPIC_08 | draft | 200 | N/A | 400/— | 401 | 403 | 404 | 409 | — | 500 |
| `POST /api/v1/admin/procurement/supply-plans/{supplyPlanID}/reject` | EPIC_08 | draft | 200 | N/A | 400/— | 401 | 403 | 404 | 409 | — | 500 |
| `GET /api/v1/admin/procurement/supply-plans/{supplyPlanID}/status-history` | EPIC_08 | draft | 200 | 200 (collection empty) | 400/— | 401 | 403 | 404 | — | — | 500 |
| `POST /api/v1/admin/procurement/supply-plans/{supplyPlanID}/purchase-order` | EPIC_08 | draft | 201 | N/A | 400/— | 401 | 403 | 404 | 409 | — | 500 |

Procurement supply plans (11 operations above) are implemented in the native service, documented in admin-draft-planned, allowlisted in Kong and exposed through the Identity/Web BFF facade and UI (draft lifecycle retained pending stable examples/contract tests); VIEW#GLOBAL reads/preview, MANAGE#GLOBAL create/revise/submit/convert, APPROVE#GLOBAL approve/reject with maker-checker. Promotion coupons, profile admin customers and the audit gateway paths in the stable table are direct Kong backend routes (coupons GET/POST/PUT; customers GET list/detail requiring CUSTOMER_PROFILE_VIEW#GLOBAL, seeded by identity migration V50 for ADMIN; audit GET with strip_path and 120/minute/IP rate limit). Coupons and customers are consumed by the Web BFF facades /api/admin/coupons and /api/admin/customers with /admin/coupons and /admin/customers workspaces; in OIDC mode both facades forward the SSO staff JWT through Kong; in identity-BFF mode they relay through the Identity facades /api/v1/admin/promotion-api/coupons and /api/v1/admin/profile-api/customers (exact GLOBAL grant, allowlisted routes/query, IDENTITY_PROMOTION_API_*/IDENTITY_PROFILE_API_* env), mirroring the procurement-api relay. Identity resyncs Keycloak `permission_grants` for active employees on startup after migrations and reconciles claim drift on `GET /api/v1/users/me`, so a catalogue seed such as CUSTOMER_PROFILE_VIEW (V50) reaches accounts created before the seed on the next token refresh/re-login rather than leaving profile at 403 while the session already shows the permission.

Gateway gaps verified 2026-12-25 (no route added): B2B quote-requests
(customer `/api/v1/b2b/*`, admin `/api/v1/admin/b2b/quote-requests*`) and
Inventory SKU reads (`GET /api/v1/admin/inventory/skus[/{skuId}]`) have UI and
Web BFF handlers but no backend service endpoint — the BFFs still target the
mock/extension upstreams (`CUSTOMER_EXTENSIONS_UPSTREAM_URL`,
`ADMIN_API_UPSTREAM_URL`), and Inventory only implements workbench/receipts.
Kong must not invent routes for them until a backend owner implements the
endpoints; their stable rows above describe the contracted shape, not a live
gateway surface.

Return decision recovery: on 503 from Shipping, preserve the original action payload
and Idempotency-Key for retry. Care reuses the committed immutable decision and
attaches the reverse-shipment reference once; no refund is executed. Decisions
without physical return requirements cannot attach a reverse shipment. Persistent
database contention returns 409 after bounded transaction-only retries.
### Marketing planning and approval (draft)

Paths below are relative to /api/v1/admin/marketing. Employee session clients use /api/v1/admin/marketing-api with the same operation suffix through Identity. The loading state keeps the selected department and filter. Pending writes disable duplicate submission. A transport retry of a create or action uses the original Idempotency-Key and body.

| Operation | Success / empty | Invalid or unavailable | Auth / visibility | Conflict |
|---|---|---|---|---|
| GET /campaigns | 200 scoped results. Empty returns items [], total 0, nextCursor null | 400 invalid filter/cursor. 500/503 error and retry | 401 sign in again. 403 missing view or requested department access | — |
| GET /campaigns/{campaignId} and GET /campaigns/{campaignId}/revisions/{revisionId} | 200 revision and review context | 400 invalid ID. 500/503 error and retry | 401 sign in again. 403 missing view. 404 unknown or hidden resource | — |
| POST /campaigns | 201 new draft | 400 invalid body/header. 422 field errors. 500/503 retry with same key | 401 sign in again. 403 missing edit, budget or department grant | 409 reused key with different request |
| POST /campaigns/{campaignId}/revisions | 201 new draft from current reviewed revision | 400 invalid body/header. 500/503 retry with same key | 401 sign in again. 403 missing edit. 404 unknown or hidden resource | 409 stale base, state conflict or key reuse |
| PATCH /campaigns/{campaignId}/revisions/{revisionId} | 200 saved draft | 400 invalid body. 422 field errors. 500/503 preserve edits and reload before retry | 401 sign in again. 403 missing edit or budget grant. 404 unknown or hidden resource | 409 show latest version and retain local edits for comparison |
| POST /campaigns/{campaignId}/revisions/{revisionId}/submit | 200 in review with request ID | 400 invalid body/header. 422 incomplete brief or Product ineligible. 500/503 show source unavailable where applicable | 401 sign in again. 403 missing submit or Catalog bearer grant for Product evidence. 404 unknown or hidden resource | 409 reload state or replace a key reused with different input |
| POST revision actions withdraw, approve, reject, request-changes | 200 revision and resulting review state | 400 invalid body/header. 422 show field errors. 500/503 retry with same key | 401 sign in again. 403 missing action grant, self-review or insufficient budget authority. 404 unknown or hidden resource | 409 refresh revision and approval request |

APPROVED is plan and budget approval. Channel readiness is evaluated during execution. See the [implementation design](../02_architecture/services/marketing-service/01_planning_and_approval.md).

## Catalog admin write contract

Nguồn chi tiết: [`admin-stable.openapi.yaml`](./admin-stable.openapi.yaml) cho tất cả thao tác catalog admin (đọc và ghi). Catalog admin chỉ dùng REST; gRPC chỉ internal.

### Envelope và quyền

- Mọi response dùng `ApiResponse`: `success`, `code`, `message`, `data`, `errors`, `requestId`, `timestamp`.
- `CATALOG_VIEW`: đọc danh sách/chi tiết/lịch sử giá.
- `CATALOG_MANAGE`: tạo/sửa Product, SKU, giá, ảnh.
- `CATALOG_APPROVE` (hoặc role `ADMIN`): `POST /products/{productId}/transition`.
- Actor audit lấy từ JWT `sub`; `X-Actor-Principal-Id` chỉ là fallback nội bộ, không cấp quyền.

### PATCH Product — toàn bộ nội dung

`PATCH /api/v1/admin/catalog/products/{productId}` cho phép sửa mọi nội dung:

| Field | Kiểu / giới hạn | Ghi chú |
| --- | --- | --- |
| `name` | string ≤ 500 | Không rỗng nếu gửi |
| `slug` | string ≤ 500 | Không rỗng; unique toàn catalog |
| `categoryId` | uuid | Danh mục phải tồn tại |
| `description` | string ≤ 5000 | Optional |
| `ingredients` | string ≤ 2000 | Optional |
| `storageGuide` | string ≤ 1000 | Optional |
| `ocopStar` | integer 3–5 | Optional |
| `ocopCertificateNo` | string ≤ 100 | Optional |
| `story` | string ≤ 5000 | Câu chuyện thương hiệu/làng nghề |
| `expectedVersion` | integer ≥ 0 | **Bắt buộc** |

Quy ước PATCH:

- Không gửi hoặc gửi `null` → giữ nguyên.
- Chuỗi rỗng `""` → xóa field optional (`description`, `ingredients`, `storageGuide`, `ocopCertificateNo`, `story`).
- `name`/`slug` nếu gửi lên thì không được rỗng.
- `expectedVersion` lệch revision hiện tại → `409 CATALOG_VERSION_CONFLICT`.
- `PUT /products/{productId}` là legacy (deprecated); client mới dùng PATCH.

Ví dụ cập nhật `story`:

```http
PATCH /api/v1/admin/catalog/products/6f1b1a2e-0f8e-4d5d-8f0b-9a8c7d6e5f40
Authorization: Bearer <jwt>
Content-Type: application/json

{
  "story": "Câu chuyện làng nghề mè xửng Cồn Hến — hơn 200 năm gìn giữ hương vị Huế.",
  "expectedVersion": 3
}
```

Ví dụ xóa mô tả cũ và cập nhật OCOP:

```json
{
  "description": "",
  "ocopStar": 5,
  "ocopCertificateNo": "OCOP-HUE-2026-001",
  "expectedVersion": 4
}
```

### PATCH SKU

`PATCH /api/v1/admin/catalog/products/{productId}/skus/{skuId}`

| Field | Ghi chú |
| --- | --- |
| `variantName` | Không rỗng nếu gửi |
| `weightValue` | > 0 |
| `weightUnit` | `GRAM` / `KILOGRAM` |
| `flavor` | Chuỗi rỗng để xóa |
| `packagingType` | `HOP_GIAY_KRAFT`, `HOP_THIEC`, `GOI_HUT_CHAN_KHONG`, `HOP_QUA_TANG`, `DANG_ROI` |
| `shelfLifeDays` | > 0 |
| `saleStatus` | `ON_SALE` / `PAUSED` / `DISCONTINUED` (chấp nhận `ACTIVE` / `SUSPENDED` / `ARCHIVED`) |
| `expectedVersion` | **Bắt buộc** |

- `skuCode` bất biến, không đổi qua PATCH.
- PATCH SKU không đổi giá; giá dùng endpoint `/prices`.

### Giá theo kênh (Temporal Pricing - Database V11)

- `GET .../skus/{skuId}/prices`: Trả mọi bản ghi giá (ACTIVE, SUPERSEDED, EXPIRED) của SKU.
- `PUT .../skus/{skuId}/prices`: Cập nhật bảng giá áp dụng ngay (tự động supersede giá ACTIVE hiện hành tại `now` và tạo bản ghi mới từ `now -> infinity`). Hỗ trợ `expectedVariantVersion` để chống conflict đồng thời.
- `POST .../skus/{skuId}/prices`: Lên lịch hoặc tạo một slot giá mới theo khoảng `[effectiveFrom, effectiveTo)`. Bắt buộc `effectiveTo > effectiveFrom`. Chống chồng lấn khoảng hiệu lực bằng PostgreSQL Exclusion Constraint (`tstzrange` + `&&`); vi phạm trả về `409 Conflict`.
- `DELETE .../skus/{skuId}/prices/{priceId}`: Hủy slot giá đã lên lịch trong tương lai (`effectiveFrom > now`). Cấm xóa cứng bản ghi giá đã hoặc đang có hiệu lực.
- Kênh: `D2C_WEB`, `MOBILE_APP`, `B2B_WHOLESALE`, `POS_QUAY`, `SHOPEE`, `TIKTOK`.
- VND dùng `amountUnits`, `amountNanos = 0`.
- Outbox event: Chỉ phát sự kiện `vn.omama.catalog.product.price.changed.v1` và tăng `price_revision` khi giá thay đổi có hiệu lực ngay (`effectiveFrom <= now`). Giá tương lai không phát event thay đổi giá giỏ hàng.

### Ảnh sản phẩm

- Lưu `objectKey` (MinIO/S3); response trả thêm `url = https://cdn.omama.vn/ + objectKey` (giữ nguyên nếu objectKey là URL tuyệt đối).
- `role`: `COVER` | `GALLERY` | `THUMBNAIL` (mặc định `GALLERY`).
- Phân tách hai lớp trạng thái:
  - `scanStatus`: `PENDING` | `CLEAN` | `INFECTED` | `FAILED` (do Media Service kiểm tra an toàn mã độc cập nhật).
  - `mediaStatus`: `PENDING_REVIEW` → `APPROVED` | `REJECTED` (do Content Moderator duyệt; ảnh mới đăng ký được gán thẳng `PENDING_REVIEW`, quét mã độc diễn ra độc lập ở `scanStatus`).
- Ảnh chỉ được hiển thị công khai khi đồng thời: `scanStatus == CLEAN` VÀ `mediaStatus == APPROVED`.
- Đăng ký ảnh mới (`POST /images`): server tự gán `mediaStatus = PENDING_REVIEW`, `scanStatus = PENDING`, `uploadedBy = actorId`.
- Sửa metadata (`PATCH /images/{imageId}`): chỉ sửa `altText`, `position`, `role`. Cấm sửa `mediaStatus` hoặc `scanStatus`. Không cho phép chuyển ảnh đã `APPROVED` thành `COVER` qua PATCH.
- Duyệt ảnh (`POST /images/{imageId}/review`): yêu cầu quyền `CATALOG_APPROVE`. Chỉ duyệt khi `scanStatus == CLEAN` và `mediaStatus == PENDING_REVIEW`. Tuân thủ Separation of Duties (người upload không được tự duyệt).
- Bất biến: tối đa một ảnh `COVER` + `APPROVED` + `CLEAN`. Khi duyệt một ảnh COVER thành APPROVED, cover cũ tự hạ xuống `GALLERY` trong cùng transaction khóa dòng Product.
- `DELETE` chỉ xóa metadata; object trên storage do job dọn dẹp riêng xử lý.
- Optimistic locking: PATCH và review ảnh đều yêu cầu `expectedVersion`.

### Vòng đời

- `approvalStatus`: `DRAFT` → `PENDING` → `APPROVED` / `REJECTED`.
- `listingStatus` (DB): `ACTIVE` / `SUSPENDED` / `ARCHIVED`; `saleStatus` (contract): `ON_SALE` / `PAUSED` / `DISCONTINUED`.
- Public chỉ trả sản phẩm `APPROVED` + `ACTIVE`.

| `transition` | Kết quả |
| --- | --- |
| `SUBMIT_FOR_REVIEW` | `DRAFT`/`REJECTED` → `PENDING` |
| `APPROVE` | `PENDING` → `APPROVED` |
| `REJECT` | `PENDING` → `REJECTED` |
| `SUSPEND` | `APPROVED` → tạm ngừng bán |
| `ARCHIVE` | Ngừng kinh doanh vĩnh viễn |

### Mã lỗi Catalog

| Code | HTTP | Mã nội bộ | Khi nào |
| --- | --- | --- | --- |
| `CATALOG_PRODUCT_NOT_FOUND` | 404 | 203 | `productId` không tồn tại |
| `CATALOG_VARIANT_NOT_FOUND` | 404 | 204 | `skuId` không tồn tại |
| `CATALOG_CATEGORY_NOT_FOUND` | 404 | 205 | `categoryId` không tồn tại |
| `CATALOG_SKU_DUPLICATE` | 409 | 207 | `skuCode` đã tồn tại |
| `CATALOG_PRODUCT_INVALID_STATE` | 422 | 208 | Transition không hợp lệ với trạng thái hiện tại |
| `CATALOG_SLUG_DUPLICATE` | 409 | 210 | `slug` đã được dùng |
| `CATALOG_VERSION_CONFLICT` | 409 | 211 | `expectedVersion` lệch revision hiện tại |
| `CATALOG_IMAGE_NOT_FOUND` | 404 | 212 | `imageId` không tồn tại hoặc không thuộc sản phẩm |
| `CATALOG_IMAGE_INVALID` | 400 | 213 | `role` / `mediaStatus` không hợp lệ |
| `CATALOG_VARIANT_INVALID` | 400 | 214 | `weightUnit` / `packagingType` / `saleStatus` không hợp lệ |
| `CATALOG_VARIANT_MISMATCH` | 400 | 202 | `skuId` không thuộc `productId` |

### BFF `apps/web-user`

- Route `/api/admin/catalog/[...path]` hỗ trợ `GET`, `POST`, `PUT`, `PATCH`, `DELETE`.
- Forward query `q`, `status`, `page`, `pageSize`, `categoryId`, `foodComplete`, body JSON và header `Idempotency-Key` (riêng `stock-projections` forward `q`, `linked`, `page`, `pageSize`). Product list hỗ trợ phân trang server-driven đầy đủ (`page`/`pageSize`/`categoryId`/`foodComplete`, response kèm `page`/`pageSize`/`total`) và admin workspace dùng explicit pagination; khi không truyền `page`/`pageSize`, BFF vẫn aggregate mọi trang upstream (100/trang) cho caller cũ để khớp `statusCounts`.
- Đọc yêu cầu `PRODUCT_VIEW`/`CATALOG_VIEW`; ghi yêu cầu `CATALOG_MANAGE`/`PRODUCT_MANAGE` hoặc role `ADMIN`.
- Lỗi upstream chuẩn hóa về `{ code, message, errors, requestId }`.

## Acceptance rules

1. Every list endpoint has both non-empty and empty contract tests.
2. Every protected endpoint has separate `401` and `403` tests.
3. Every detail endpoint returns `404` without leaking whether an out-of-scope resource exists.
4. Every mutation validates `400/422`, transition or revision conflict `409`, and retry behavior.
5. Every endpoint has controlled latency and `500/503` UI tests.
6. Error responses preserve `code` and `requestId`; clients do not branch on translated `message`.

`GET /api/v1/admin/roles` also accepts the `identity-service-admin` client-credentials token for audience `identity-roles-api`. This service permission covers the list operation only.

Inventory receipts require `INVENTORY_RECEIPT_CREATE` globally or for the SKU warehouse. The API checks the expected revision and replays the stored result for matching idempotent retries.

The packing workbench and navigation require an active employee with FULFILLMENT_TASK_READ granted globally or for a warehouse. The selected task must match the read and action scopes for assignment, work, video, seal and history controls. Missing grants show an access message and prevent queue loading. Role names alone do not grant access.

Fulfillment staff routes validate the `omama-api` audience by default. Missing or invalid credentials return 401. Valid credentials without an eligible staff identity or the required grant return 403.

### Marketing manual execution (draft)

Paths are relative to the campaign revision. Cookie clients use the matching Identity BFF path.

| Operation | Success / empty | Error handling |
|---|---|---|
| GET executions | 200 with items and total, including an empty list | 401 renew session, 403 missing permission, 404 hidden or missing revision, 500/503 retry |
| POST executions | 201 scheduled channel. MANUAL is the default. SIMULATED starts at the approved time and retries the same operation | 409 reload revision or existing execution, 422 invalid channel, 400 invalid body/key, 401/403/404 as above, 500/503 retry with the original key |
| POST executions/{executionId}/actions | 200 updated execution | 409 refresh state/version or wait for the simulated worker to start a scheduled execution, 422 missing reason/evidence or outside schedule, 400 invalid body/key, 401/403/404 as above, 500/503 retry with the original key |
| GET executions/{executionId}/history | 200 history ordered by version. Past the final version returns empty items and a null nextAfterVersion | 400 invalid cursor/limit, 401 renew session, 404 hidden or missing execution, 500/503 retry |
| POST revoke-approval | 200 revision with approval revocation; affected channels become CANCELLED or STOP_PENDING | 401 renew session, 403 missing approval grant, 404 missing revision, 409 stale or already revoked, 422 missing reason, 500/503 retry with original key |

### Marketing execution metrics (draft)

| Operation | Success / empty | Error handling |
|---|---|---|
| GET executions/{executionId}/metrics | 200 with daily coverage. Missing days return null values | 401 renew session, 404 hidden or missing execution, 422 invalid range |
| PUT executions/{executionId}/metrics/{date} | 200 stored or replayed daily snapshot | 401 renew session, 403 missing channel grant, 404 missing execution, 409 conflicting source version or execution never started, 422 invalid date or counts, 500/503 retry the same version |

### Marketing KPI comparison (draft)

| Operation | Success / empty | Error handling |
|---|---|---|
| GET revision/kpi-report | 200 with target metrics and channel-day coverage. No reported days gives NOT_SYNCED and null CSV actuals. attributedPaidOrders counts distinct first-paid orders across the campaign, independently of CSV coverage, and is null when the Order event consumer is disabled. attributedPayments is null without scoped MARKETING_FINANCE_VIEW or when the consumer is disabled. PARTIAL payment coverage means some attributed orders have no payment snapshot yet. PARTIAL suppresses variance and attainment | 400 malformed IDs, 401 renew session, 404 hidden or missing revision, 409 revision has no approved snapshot, 500/503 retry |

### Marketing CSV metrics import (draft)

| Operation | Success | Error handling |
|---|---|---|
| PUT executions/{executionId}/metrics/csv | 200 daily snapshots, including identical replay | 401 renew session, 403 missing grant, 404 missing execution, 409 source or version conflict, 422 invalid CSV or date, 500/503 retry unchanged |
| GET executions/{executionId}/metrics/source | 200 with UNBOUND, MANUAL or CSV and the external execution key for CSV | 401 renew session, 404 hidden or missing execution, 500/503 retry |

For metric writes, METRIC_SOURCE_CONFLICT means the execution already uses another source. CSV_MAPPING_CONFLICT means the CSV key differs from the existing binding or belongs to another execution. METRIC_VERSION_CONFLICT means the supplied daily version is stale or its values differ from the existing version. EXECUTION_NOT_STARTED means no ACTIVE transition has been recorded.

## Private Inventory operations (contract consolidation — 2026-11-21)

These operations are documented in admin-stable.openapi.yaml with per-operation
private servers. They are not Employee Web routes and are not published by Kong.
The employee authentication rule above continues to apply to business APIs;
these monitoring endpoints use network isolation on INVENTORY_METRICS_ADDR,
without staff JWT/session authentication. Do not expose them via the public gateway.
No Customer/Employee UI state or business authorization policy changes here.

| Operation | Success | Failure | Loading / empty | Authentication |
|---|---|---|---|---|
| GET /readyz | 200 text/plain: consumer disabled or healthy | 503 shared Error: enabled consumer starting/blocked/stopped | N/A: operations probe, no UI or collection | No JWT on private listener; 401/403 N/A |
| GET /metrics | 200 Prometheus text: process counters and group lag | Listener/network failure is transport-level; no application error response declared | N/A: operations scrape, no UI or collection | No JWT on private listener; 401/403 N/A |

Readiness failures include stable code PROCUREMENT_CONSUMER_UNHEALTHY, safe
message, requestId and X-Request-Id. Lag -1 means unavailable/uninitialized.
Operation-level servers and security override the document's production gateway
and employee authentication defaults. The independent Inventory operations spec
was consolidated here; runtime URLs and response bodies are unchanged.

Transport amendment 0.4.0 (2026-11-27): use canonical Catalog/Media from PR #175 per [current guide](traceability-workflow-grpc.md). OCOP upload-session/complete precedes document:<fileId> evidence; Media-enabled submit/publish invalid file400/dependency503 keeps draft/approval and receipt unchanged. Publication replay remains successful while a later Media outage is retried by the durable bind worker. QR/public DTO schema is unchanged. See [report10](../04_testing/traceability-service/10_catalog_media_alignment_2026-11-27.md); UI/provider acceptance remains pending.

Inventory receipt provider includes batchId/batchCode/skuCode/warehouseId on fresh APPLIED results in the same idempotent transaction. Legacy replay may omit them: preserve APPLIED and resolve context separately, never submit another receipt to recover traceability binding.

Identity implementation checkpoint28/11: staff admin adapters require a known ACTIVE EMPLOYEE; scoped Traceability/Inventory BFF allowlists, no-store and bounded body/response are implemented. The dedicated TLS staff-grants RPC is enabled explicitly; legacy listener9016 remains unchanged. Provider tests pass on isolated PostgreSQL; live browser login/scope/Origin acceptance is still required.

### Inventory workbench provider verification — 2026-11-28

`GET /api/v1/admin/inventory/workbench` reads Inventory balances in a repeatable-read transaction. It intersects `INVENTORY_VIEW` and `WAREHOUSE_WORKBENCH_VIEW` per warehouse, including mixed GLOBAL/WAREHOUSE grants; unrelated grants cannot widen access. A real PostgreSQL receipt-to-workbench test covers positive balances, two warehouses, missing permission and crossed scopes. Responses are `no-store`. More than 100 SKUs or 1000 eligible batches returns 503, allowing the error/retry state without presenting incomplete stock. SKU labels remain codes; no Catalog product names or pending approvals are fabricated.

Identity staff transport aliases use `/api/v1/admin/trace-api/**` in accordance with the Identity namespace rule. The proxy forwards to the versioned Traceability `/api/v2/admin/trace/**` contract; the downstream business version is unchanged.

### Traceability Web workflow — 2026-11-28

The staff list can open an existing profile by batch ID and SKU. Preserve the warehouse grant check for each operation. A missing or inaccessible batch must not open a blank profile without verified batch context. Suspended and archived profiles do not offer restore or label preparation. If Media completion returns 503 after a successful PUT, retry completion once with the same upload permit and idempotency key. Never repeat the binary PUT during that retry. Only a saved Media document reference can open a scan. Show legacy evidence as unavailable and distinguish it from missing access.

Loading/empty/error/auth states đi qua [Web BFF draft](traceability-web-bff-draft.openapi.yaml). Identity session phải giữ permissionGrants; unrelated GLOBAL role không mở rộng WAREHOUSE trace grants. Draft chưa lưu chặn submit/status actions; conflict tạo trùng giữ nội dung đang nhập và đưa link mở profile đã có, không giả đã lưu. Receipt APPLIED vẫn được giữ nếu refresh/context/upload lỗi; retry dùng cùng key cho cùng intent. Scan mới cần lưu draft trước khi mở từ hồ sơ; stored evidence cần quyền read_evidence và kho hiện hành. QR chỉ dùng public DTO còn eligible, PNG/SVG/print recheck; portal in tem tách khỏi shell, xóa sau afterprint. Không restore SUSPENDED/ARCHIVED. [Report11](../04_testing/traceability-service/11_local_workflow_2026-11-28.md) ghi ca live/fixture cụ thể.

## Order Media Evidence (Media Service integration)

| Operation | Success / empty | Loading | Auth / scope | Error |
|---|---|---|---|---|
| GET `/api/v1/admin/media/{file_id}/download-url` | 200 `{ download_url, expires_at }` (15m presigned GET URL); empty N/A | Pending presigned URL fetch | 401 missing/invalid token; 403 insufficient payment/evidence staff permission | 503 `MEDIA_SERVICE_UNAVAILABLE` when Media gRPC is unreachable |
| `/api/v1/admin/payments/reconciliation-cases*`, `/api/v1/admin/payments/refunds*`, `/api/v1/admin/payments/evidence*` | 200/201/202 per operation; empty lists return `200` with empty `items` | Pending request / mutation in progress | 401 missing/invalid staff bearer; 403 missing `payment.*` permission or scope | 400/409 validation or idempotency/version conflict; 429 rate limited; 503 upstream unavailable |
## Care Ticket live adapter

- Identity relay: `/api/v1/admin/care-api/tickets` and ticket detail/actions; disabled by default. Native Care wire DTOs are mapped by `/api/admin/support/tickets` on Web. The existing management/mock DTO routes are not the live provider boundary.
- Auth: active EMPLOYEE and exact `TICKET_*#GLOBAL`; valid unrelated traceability.* grants confer no ticket access. Queue/detail VIEW, claim CLAIM, notes NOTE_WRITE, reply REPLY, transitions TRANSITION. Cookie mutations require same-origin checks at Web and Identity; browser-provided identity headers are never forwarded.
- CARE-TICKET-RELEASE at all three layers in admin-stable: native `POST /api/v1/admin/support/tickets/{ticketId}/release`, Identity relay `POST /api/v1/admin/care-api/tickets/{ticketId}/release`, Web BFF `POST /api/admin/support/tickets/{ticketId}/release`; permission TICKET_CLAIM#GLOBAL, body expected_version+reason, Idempotency-Key required. 200 ticket now TRIAGED and unassigned (idempotent replay returns the stored result); 400 invalid body/key; 401/403 auth/permission; 404 unknown ticket; 409 stale version, not ASSIGNED, or caller is not the assignee; 429 throttled; relay/BFF also 413/415/502/503. Reassignment to another staff member or queue stays unavailable until target authorization is ratified.
- Reads: messages, private notes and order reference require CONVERSATION_VIEW, INTERNAL_NOTE_VIEW and CONTEXT_VIEW separately, enforced in Care as well as Web. No unverified order/payment/shipping state is invented.
- Show the ticket inbox only with TICKET_QUEUE_VIEW. Claim is available for unassigned NEW/TRIAGED tickets. Only the current assignee can reply in ASSIGNED, IN_PROGRESS or either waiting state. Hide writes after CLOSED. Internal notes require separate permission and must never be sent as replies when switching actions.
- After a successful write followed by a failed read, offer a read-only refresh. Discard late detail responses when a different ticket is open.
- Loading: disable mutation controls; retain stable idempotency key for retry. Success: reload detail/version and queue. Empty: show an empty page. Pagination uses opaque `meta.next_cursor`; page counts/filters are page-local, not global totals.
- Errors: 401 reauthenticate; 403 explain missing permission/assignment; 409 refresh stale detail before retry; 429 retain request and honor Retry-After; 502/503 retain user draft/key. No automatic financial or assignment mutation.
- Attachment access requires CONVERSATION_VIEW#GLOBAL and a verified file association to the requested Ticket, enforced and audited in Care before presigning. Customer order links are verified through Order's dedicated principal ownership proof. External replies, reassignment, Return/Refund and Review remain separate tasks.

## Native Care employee Return relay (draft acceptance gate)

This is a backend relay, not the legacy `/admin/returns` UI/API and not a claim of
completed staff UI. Both `IDENTITY_CARE_API_ENABLED` and
`IDENTITY_CARE_STAFF_RETURNS_ENABLED` default false. The customer Return gate is
independent. Native statuses and snake_case DTOs are preserved, never mapped to
legacy `RETURNED`/`REFUNDED` money states.

| Operation under `/api/v1/admin/care-returns-api` | Success / empty | Loading / retry | Auth / scope | Error |
|---|---|---|---|---|
| GET `/cases` | 200 native page; `items: []`, total 0 when empty | Future UI retains current filter while pending | Active EMPLOYEE + `RETURN_CASE_VIEW#GLOBAL` | 400 invalid/duplicate query; 404 gate off; 429/502/503 safe error |
| GET `/cases/{case_id}` | 200 review context, ceilings, supplements and recorded decision | Future UI shows loading, not invented case/refund state | Same VIEW; no private file access or customer impersonation | 404 absent case; 400 invalid query; 429/502/503 safe error |
| POST `/cases/{case_id}/actions` | 200 updated native case or original idempotent outcome | Disable repeat submission; retain exact key/body on uncertain failure | VIEW plus REVIEW for START_REVIEW/REQUEST_INFORMATION; VIEW plus DECIDE for DECIDE; positive waiver additionally requires REFUND_WITHOUT_RETURN, all exact GLOBAL | 400 malformed/body/key/query; 403 missing action/waiver grant; 409 revision/payload/state conflict; 413/415 size/type; 429/502/503 retain draft/key |

All operations: missing/invalid authentication is 401 at the authentication layer;
known non-employee/inactive/mismatched principal or insufficient scope is 403.
Cookie writes require the configured frontend Origin through Identity's existing
BFF filter. No role bypass; no browser identity headers, cookies or internal
credentials are forwarded to Care. Responses are no-store and upstream error
messages are redacted. Case-bound private file viewing and the staff Web workspace
are described below; Return creation, inspection and refunds remain separate tasks.

Approval requiring returned goods may persist before reverse-shipment creation
fails. A 503 does not prove rollback: replay the original key/body to recover the
same shipment, then refresh the case. Never replace this recovery with a new
decision, direct database edit or manual refund.

### Employee Return Web workspace (2026-11-30)

#### Case-bound private evidence (2026-11-30)

Private Return evidence access is now implemented at GET
`/api/admin/care-returns/cases/{case_id}/evidence/{file_id}/access`, through the
corresponding Identity prefix and native Care endpoint. Both VIEW and
EVIDENCE_VIEW are required; Identity/Care enforce exact GLOBAL grants. This
supersedes the earlier checkpoint's unavailable-private-viewing notes below.

| State | Required behavior |
|---|---|
| View-only without evidence permission | Show file count and missing permission; no link request/button |
| Loading | Explicit per-file request only; disable its button; never auto-fetch private objects or inline images |
| Success | 200 verified file ID + safe URL + future expiry; explicit open link with noopener/noreferrer/no-referrer; clear on expiry/case unmount |
| Empty | No evidence files; no URL request |
| 401 / 403 | Expired session or separate permission failure; no fallback to customer media or role ADMIN |
| 404 | File not bound to case, mismatched owner/reference/purpose, unclean or not attached; do not reveal which guard failed |
| 429 / 500 / 502 / 503 | Safe retryable failure; never display a previously cached link; failed audit must never reach presigning |

All signed-link responses are no-store. Audit records authorization metadata only,
not content, object key, signed URL or actual download success. An old upload
expiry does not invalidate a legitimately ATTACHED/CLEAN case file. Attachment
and scan state are rechecked before signing. Once issued, a presigned URL remains
a bearer capability until its configured expiry; permission revocation prevents
new issuance but does not revoke an existing storage URL.

Native `/admin/care/returns` and `/api/admin/care-returns/cases*` are separate from
legacy `/admin/returns` and `/api/admin/returns`. Server-side
`ADMIN_CARE_RETURNS_ENABLED=false` hides its navigation and renders a disabled
page; its BFF returns 404. Existing Identity parent/staff relay gates also remain
required. No mock fallback, new login method or financial execution endpoint.

| State | Required behavior |
|---|---|
| Loading | Queue/detail pending status; prevent repeated submissions and disable queue navigation while a mutation is unresolved; abort obsolete read requests |
| Empty | 200 empty queue shows no matching cases, not a network or permission failure; bounded page controls use server total |
| Success | Display native status/revision, requested lines, Order ceilings, customer text/supplements and recorded decision; refresh queue after action; never equate approval with refund execution |
| View only | No review/decision controls; permission bundles do not imply other permissions; private file links require the separate EVIDENCE_VIEW grant |
| Review | REVIEW affordance permits START_REVIEW from REQUESTED and REQUEST_INFORMATION from REVIEWING with a nonblank note |
| Decision | DECIDE affordance from REVIEWING; all lines start at zero, validate quantities/money/ceilings and require explicit confirmation; full rejection needs no waiver; positive waiver requires separate permission |
| 401 / 403 | Reauthenticate or explain insufficient permission; Identity/Care still enforce exact GLOBAL scope even if flat UI affordance is visible |
| 400 / 409 / 413 / 415 / 422 | Explain validation/conflict, require detail reload before any new action, do not silently resubmit changed payload |
| 429 / 502 / 503 / network / malformed response | Keep exact key/body in memory, lock editing and case/filter/page changes, offer explicit identical retry; honor upstream Retry-After and do not infer rollback |
| Leaving with pending action | Show stay-on-page warning and browser unload prompt; no PII or decision body in persistent browser storage; reload/navigation loses in-memory retry state and requires operator reconciliation, not blind new submission |

Money inputs use integer minor units and JavaScript safe-integer limits; larger
values cannot be approved by this Web form. Native backend int64 policy remains
unchanged. Public text uses normal escaped React rendering. No private media,
customer impersonation, Return creation, inspection or payment action is exposed.

### Care native reverse-shipment status

`GET /api/v1/admin/returns/cases/{caseID}/reverse-shipment` requires employee
`RETURN_CASE_VIEW#GLOBAL`. Opt-in Identity `/api/v1/admin/care-returns-api/cases/{case_id}/reverse-shipment`
and Web `/api/admin/care-returns/cases/{case_id}/reverse-shipment` now relay the read.
All existing parent/staff gates remain default off; no permission migration or new
login flow. Consumers must distinguish loading, `200 {data:null}`
(existing case without a reference), and a non-null creation-state snapshot.
`CREATING`, `CREATED`, and `CREATION_FAILED` do not mean picked up, delivered,
inspected, restocked or refunded. `401` requires authentication, `403` means
insufficient permission/scope, `404` means missing/invalid case, `429` requires
backoff, and `500/503` requires retry/error handling without clearing a known
reference or creating another shipment. Private responses are no-store; provider
addresses, phone numbers, failure details and URLs are not exposed. Reads never
change case revision, holds, stock or refunds.

The staff workbench shows an empty message without a linked ID and performs no
shipment request in that state. Linked cases offer an explicit load/refresh button,
loading state and creation-only labels with Shipping revision. The browser checks
the response ID against its known reference; null, mismatched ID or malformed data
is an error, never an empty success or a request to create another pickup. Old
results are cleared on refresh; abort on case/revision/reference change prevents
stale responses crossing cases. 401/403/404 have separate messages; 429 disables
retry for validated Retry-After (five seconds if absent); other errors/timeouts
leave the known reference intact and offer a read-only retry. Identity/Web reject
extra/private fields and revisions outside the positive JavaScript safe-integer
range with 502. No automatic polling or transit/receipt inference. Browser/live
Identity-to-Care-to-Shipping acceptance remains pending.
# Native intake cancellation workflow (2026-12-03)

Native Care is default off under CARE_RETURN_INTAKE_CANCELLATIONS_ENABLED;
Identity/Web now have independent default-off employee relays, not a public Kong
route to native Care. Requires authenticated OIDC
EMPLOYEE; GET needs RETURN_CASE_VIEW#GLOBAL, POST cancellation/retry additionally
needs RETURN_CASE_REVIEW#GLOBAL, matching rejection-closure authority. No role-name
authorization and no new permission seed. Trusted forwarded identity without an
employee principal type is insufficient for these new operations.

GET /api/v1/admin/returns/intakes/{caseID}/cancellation returns 200 current job,
404 no durable job (never proof of no Order hold), 401 invalid auth, 403 wrong
principal/grant/scope, 400 queries/invalid input, 429 throttling or 500 storage
failure. PENDING is queued/in-flight/uncertain; CONFIRMED means exact Order
cancellation acknowledged, not order completion/refund/no-other-holds;
REVIEW_REQUIRED means conflict or eight-attempt exhaustion.

POST to the same path requires a reason and stable Idempotency-Key, and atomically
retains local cancellation, audit and job. 202 is durable local acceptance only;
200 is a replay already confirmed by Order. Retry the exact actor/key/reason after
an uncertain response. Changed replay or committed case is 409, not another create.
Historical local fences are not auto-enqueued. Status GET does not trigger retries.

POST .../cancellation/retry requires reason, expected_revision and a new stable key.
Only REVIEW_REQUIRED can resume; stale revision/other state is 409. Reset/audit
are atomic; identical replay returns current state without another reset. Keys are
hashed and retained for 24 hours; stale revision remains protective after expiry.
Both mutations reject duplicate/unknown JSON fields, queries and bodies >8 KiB.
No public/customer cancellation, email or refund is implied.

## Intake cancellation relay and employee panel (CARE-RETURN-025)

Identity requires parent Care/staff-Return gates and independent
IDENTITY_CARE_STAFF_INTAKE_CANCELLATIONS_ENABLED=false. Web requires parent
ADMIN_CARE_RETURNS_ENABLED plus ADMIN_CARE_INTAKE_CANCELLATIONS_ENABLED=false.
Existing identity-bff or OIDC-cookie login is reused, not a browser bearer token.
Identity rechecks the active EMPLOYEE DB principal and exact GLOBAL grants; Web
local capabilities are only an early check, not the scope authority.

GET/POST /api/v1/admin/care-returns-api/intakes/{caseID}/cancellation and POST
.../retry map to native Care without extra paths, queries, actors or Order IDs.
Web exposes the same suffix under /api/admin/care-returns. Mutation requires
trusted Origin, one key, JSON <=8 KiB and the strict reason/revision schema.
Identity rejects duplicate keys and trailing JSON. Both relays validate successful
case-bound projections/status codes and reject extra/private fields with safe 502.
Errors are redacted and numeric Retry-After is preserved. No cookies are returned
from upstream. No browser secrets, reasons or keys are stored persistently.

The employee panel is hidden when its Web gate is off. It accepts a canonical UUID
from the read-only inspector; there is no fabricated pending-intake list. Initial
state offers lookup, not mutation. Loading disables submission; refresh clears old
status. Empty/404 means no job or disabled feature, never absence of an Order hold.
VIEW-only staff can look up but cannot mutate. An initial cancellation needs lookup,
reason and explicit confirmation. PENDING only offers read refresh; CONFIRMED is
terminal; REVIEW_REQUIRED offers reasoned retry with current expected_revision.

During a write the form is locked. Uncertain results, invalid success payloads,
401/403/404/409/429 or dependency errors preserve the exact in-memory body/key;
offer only identical replay or read refresh, never generate a replacement key to
escape a conflict. Respect Retry-After and warn before unloading while uncertain.
A 409 needs operator investigation, not blind new-key retries. Losing the page/key
still needs the historical recovery policy. 202 displays pending, not release.
No automatic browser mutations, money movement, stock action or case completion.
Real browser and full two-service cancellation acceptance remain pending.

## Warehouse return receiving workbench — CARE-RETURN-046

- `/admin/work/warehouse/returns`, GET/POST `/api/admin/return-goods/requests/{requestID}/goods-receipt`
  and Identity `/api/v1/admin/return-goods-api/requests/{requestID}/goods-receipt`
  reuse Inventory's approved native custody contract. Independent gates default off.
- Auth: existing employee session, active DB principal bound to signed user_id;
  VIEW and (POST) RECEIVE grants GLOBAL or matching configured warehouse UUID.
  Flat Web projection is navigation only, not warehouse authorization. No role/Care-review bypass.
- Loading clears prior context and prevents concurrent commands. Unknown UUID/404/disabled
  never enables receiving. Success GET shows immutable approved retail counts and nullable receipt;
  empty custody is not proof an earlier command never committed. Read-only staff cannot write.
- New command requires fresh successful lookup, every actual count explicitly entered (including
  zero shortages), at least one positive, approved ceilings, private reason and manual confirmation.
  201 first receipt / 200 original replay; received means pending inspection, never stock or refund.
- Errors 400/413/415 are safe and bounded; 401 login, 403 insufficient scope/active employee,
  409 reconcile original command, 429 respect numeric Retry-After; 502/503/timeout remain uncertain.
  No provider body/cookie/actor/key/reason is echoed in errors. Same-Origin required on POST.
- Original actor/key/body retained only in memory. Cross-tab Web Lock and random storage guard
  fail closed; reload/lost-original permits lookup only, no reset/replacement-key bypass.
  Retained read must match approval, warehouse, actor and every count; private reason/key cannot
  be proved by read, so original remains until exact POST acknowledgement or manual reconciliation.
  Hide, pagehide, unmount, employee change and guard change conceal data/invalidate late results.
  No automatic polling/retry. No cumulative receiving, QC judgment, restock or financial effects.

## Warehouse examination workbench — CARE-RETURN-050

- `/admin/work/warehouse/returns#examination`, independently default-off
  `ADMIN_RETURN_EXAMINATIONS_ENABLED=false`; page returns not-found if both
  receiving/examination gates are off. Existing receiving/ordinary warehouse UI
  unchanged. Inspection-only employees do not need receiving/workbench grants.
- GET/POST `/api/admin/return-goods/requests/{requestID}/examination` uses existing
  identity-bff or OIDC cookie login via Identity, never browser bearer/actor headers.
  VIEW/INSPECT projection gates UI/BFF only; signed GLOBAL or matching WAREHOUSE
  grants and active DB principal are authoritative at Identity/Inventory.
- Loading: disable actions/input, no polling/automatic retry. Clear draft/disclosure
  on hide, employee/input/guard changes; late responses cannot restore stale data.
- Success: approved scope + mandatory custody and optional immutable observation;
  POST 201 new / 200 exact replay. Every line's explicit three counts sum to actual
  received, including zero shortages. No prefilled classification, excess or silent
  adjustment. Fresh lookup/manual confirmation/current employee required.
- Empty: null result is observed absence, not evidence no command was sent. Missing
  custody 409, unknown/disabled 404 never enables a form from an error response.
- Error: invalid/duplicate/unknown UTF-8 JSON/count/key/query 400; JSON required 415;
  command >16 KiB 413; closed bound response >32 KiB/invalid scope/count/actor/private
  fields/redirect 502; dependency/timeout 503. Auth 401/403; safe Error + no-store;
  numeric Retry-After respected for read/replay, no replacement key after 409.
- Independent examination random guard/Web Lock; only nonce persisted, original
  actor/key/body memory-only. Reload/guard loss blocks new commands even if nonce
  later disappears. GET recovery does not clear original reason/key uncertainty.
  Exact acknowledged POST alone releases the matching guard. No reset/force UI.
- Read-only inspector may view retained results without INSPECT. QUARANTINE /
  RECORDED_PENDING_DISPOSITION is not food-safe, sellable, disposed or refundable.
  No new stock/QC/refund execution or event publisher is implied.

## Employee-session examination relay — CARE-RETURN-049

- GET/POST `/api/v1/admin/return-goods-api/requests/{requestID}/examination` reuses
  existing Identity employee login/refresh; 050 adds the independently gated Web
  workbench described above, not a public Kong route to Inventory.
- Independent `IDENTITY_RETURN_GOODS_EXAMINATIONS_ENABLED=false`; receiving gate
  may remain off. Same origin-only private Inventory URL and pinned warehouse.
- Known active DB EMPLOYEE + matching signed user_id; exact scoped
  RETURN_GOODS_INSPECTION_VIEW and POST RETURN_GOODS_INSPECT, each GLOBAL or the
  configured WAREHOUSE. Receiving/reviewer/QC/role/flat grants do not substitute.
- Loading: caller must block duplicate actions and preserve original command.
  No automatic retries, replacement key, polling or changed-actor replay.
- Success: GET 200 approved scope + mandatory custody + null/retained examination;
  POST 201 new / 200 original replay. Response IDs, warehouse, scope, line sets,
  partition, status and POST actor/command counts are validated. QUARANTINE only.
- Empty: null examination is an observation, not absence-of-commitment proof;
  no custody 409, missing request/disabled 404. GET cannot prove reason/key equality.
- Auth: absent/invalid/revoked session 401; inactive/mismatched employee or missing/
  foreign warehouse grant 403. Cookie POST same-Origin policy still applies.
- Error: malformed input/path/query/body/key/trace 400/404; JSON required 415;
  body >16 KiB 413; native conflict 409; malformed/private/oversized/redirected
  provider data 502; timeout/config/dependency unavailable 503. Safe redacted
  shared Error + requestId, numeric Retry-After only (429 if upstream returns it).
- All responses no-store. Trusted bearer, original POST bytes/key and validated
  optional traceparent only; no browser cookies or caller identity upstream.
  Lost acknowledgement requires retained read/exact original actor/key/body replay,
  not an inferred successful inspection or a new command. No stock/refund effect.

## Native warehouse examination API — CARE-RETURN-048

- GET/POST `/api/v1/admin/inventory/return-inspections/{requestID}/examination`
  on the existing private Inventory staff listener only. Separate default-off
  INVENTORY_RETURN_EXAMINATIONS_ENABLED; pinned receiving warehouse UUID. Custody
  gate may remain off for retained observations. No public Gateway/Identity/Web route.
- Verified RS256 employee with scoped RETURN_GOODS_INSPECTION_VIEW; POST additionally
  RETURN_GOODS_INSPECT. GLOBAL or matching configured WAREHOUSE for each grant.
  Receiving/reviewer/QC/role/flat permissions and Care service token do not authorize.
  Identity V37 catalogue only, no implicit ADMIN grant or assignment mutation.
- GET success 200 includes one repeatable-read audited registration, approved retail
  lines, retained custody (including receiving employee ID) and nullable examination.
  Examination null means only the retained snapshot, not proof no command committed.
  No custody 409, unknown registration 404, other warehouse 403, invalid auth 401.
  No query/body, canonical unescaped UUID path and no path-clean redirect.
- POST strict closed UTF-8 JSON <=16 KiB: immutable scope hash + receipt ID, every
  actual line split into intact/damaged/undetermined counts and private reason.
  Counts conserve actual receipt, not approval; zero shortage lines explicit and at
  least one received unit. Intact is not food safety, stock release or refund eligibility.
  201 created / 200 exact original actor/key/body replay; changed commands/actor/key
  or inconsistent receipt/count/scope 409. No cumulative receipt or silent correction.
- 400 invalid body/query/key/trace, 405 unsupported method, 413 too large, 415 wrong
  JSON media type, 503 unavailable/config/corrupt retained evidence. Errors use shared
  safe envelope, server requestId, no-store and never echo private reason/key/token.
  Optional single nonzero valid W3C traceparent is separate from correlation ID.
- Record + metadata audit + one retained event are atomic. No automatic retry,
  Kafka publisher, Care result projection, stock/QC/disposition execution or money.
  Result remains RECORDED_PENDING_DISPOSITION / QUARANTINE. Lost acknowledgement
  requires retained read and original replay/manual reconciliation, not new keys.
  Native signed HTTP/SQL tests are not employee-browser/live IdP acceptance.

Checkpoint sau PR176: [report13](../04_testing/traceability-service/13_after_pr176_2026-11-28.md) là nguồn kiểm chứng mới; các mục pending của amendment27/11 là lịch sử. Các trạng thái/response hiện hành không được suy từ checkpoint cũ.

## Content service (MS-10) editorial API

Contract: `docs/03_api_specs/admin-draft-planned.openapi.yaml`. Every admin operation requires an employee RS256 token (`iss`, `aud`, `exp`, `iat`, `principal_type=EMPLOYEE`) and the matching `CONTENT_ARTICLE_*#GLOBAL` grant. `ADMIN` is a role bundle and never bypasses a missing grant. Every POST requires `Idempotency-Key`; a missing header is 400 `MISSING_IDEMPOTENCY_KEY`.

| Operation | Success / empty | Loading | Auth / scope | Error |
|---|---|---|---|---|
| GET `/api/v1/admin/articles` | 200 page; empty page is `items: []`, `total: 0` | Pending request | 401 missing/invalid token; 403 missing `CONTENT_ARTICLE_VIEW#GLOBAL` | 400 bad pagination; 422 invalid status filter; 500 |
| POST `/api/v1/admin/articles` | 201 revision 1 + `Location`/`ETag`; replay returns the stored 201 | Mutation pending; retry with the same key | 401; 403 missing `CONTENT_ARTICLE_CREATE#GLOBAL` | 400 body/key; 409 `DUPLICATE_SLUG`/idempotency; 422 validation; 500 |
| GET `/api/v1/admin/articles/{id}` | 200 detail with revisions, decisions, slugs and audit | Pending request | 401; 403 missing `CONTENT_ARTICLE_VIEW#GLOBAL` | 400 bad UUID; 404; 500 |
| PATCH `/api/v1/admin/articles/{id}` | 200 new draft revision and advanced version | Mutation pending | 401; 403 missing `CONTENT_ARTICLE_EDIT#GLOBAL` | 400; 404; 409 `VERSION_CONFLICT`; 422; 500 |
| POST `.../{id}/submit` | 200 DRAFT/REJECTED -> PENDING; replay returns the stored 200 | Mutation pending | 401; 403 missing `CONTENT_ARTICLE_SUBMIT#GLOBAL` | 409 `INVALID_STATE`/version/idempotency; 422; 500 |
| POST `.../{id}/approve` | 200 PENDING -> APPROVED plus a decision row | Mutation pending | 401; 403 missing `CONTENT_ARTICLE_APPROVE#GLOBAL` | 409; 422; 500 |
| POST `.../{id}/reject` | 200 PENDING -> REJECTED with a non-blank reason | Mutation pending | 401; 403 missing `CONTENT_ARTICLE_REJECT#GLOBAL` | 409; 422 blank reason; 500 |
| POST `.../{id}/publish` | 200 APPROVED -> PUBLISHED, public pointer replaced | Mutation pending | 401; 403 missing `CONTENT_ARTICLE_PUBLISH#GLOBAL` | 409; 422; 500 |
| POST `.../{id}/hide` | 200 public visibility removed, pointer and history kept | Mutation pending | 401; 403 missing `CONTENT_ARTICLE_HIDE#GLOBAL` | 409 already hidden; 422 long reason; 500 |
| POST `.../{id}/restore` | 200 the same approved snapshot becomes public again | Mutation pending | 401; 403 missing `CONTENT_ARTICLE_PUBLISH#GLOBAL` | 409 not hidden; 500 |

Only 2xx, 404 and 422 outcomes are stored for idempotent replay; 400/401/403/409/429/5xx release the key so a corrected retry can succeed.

## Staff-facing references

Success messages describe the completed action. Keep business references on selectable rows and in confirmation dialogs where staff must verify the target. Show technical identifiers on demand when needed for support, fulfillment or audit. Preserve statement references, shipment and seal verification, payment evidence, data used for reconciliation and retry identifiers.

## COD reconciliation

`GET /api/v1/admin/payments/cod-settlements` requires GLOBAL PAYMENT_RECONCILIATION_VIEW within the payment scope. Web also requires PAYMENT_VIEW. Show loading, the pending and confirmed rows or an empty state. Retry a throttled read once after a delay, then show manual reload. Never automatically retry a POST. Hide customer information.

`POST /api/v1/admin/payments/cod-settlements` additionally requires GLOBAL PAYMENT_CASE_RESOLVE and recent MFA. Show the OTP action for stale sessions. Disable blocked rows and repeat submits. Keep the same key on uncertain retries. Refresh after success or 409. Show a mismatch for 422 and preserve input on transient failures. Require login on 401 and deny unprivileged sessions on 403.

An employee reading a delivered COD order sees payment confirmation only after
reconciliation. A mismatched or duplicate carrier statement must not create a second payment.

## Packing video relay

The Web relay checks its storage origins before requesting a media session.
If configuration is missing or invalid, staff see the existing unavailable
state (503) and can retry after configuration is restored. Only a successful
scan permits sealing.

## QA hậu mãi trên VPS

Trang HTML riêng `/hau-mai/` không mở thêm API REST hay thay đổi quyền cửa hàng. Phiên QA riêng cho CSKH tiếp nhận và yêu cầu bổ sung, trưởng nhóm quyết định từng dòng, kho nhận và kiểm hàng, kế toán trưởng duyệt, kế toán tiếp nhận và thực hiện, kiểm soát viên cấp chứng từ mô phỏng và xác minh độc lập. Kế toán và kiểm soát viên cần mã xác thực. Không đủ căn cứ kiểm hàng thì dừng trước bước duyệt. Tải lại sau mỗi lệnh, danh sách trống khi chưa có yêu cầu, 401 yêu cầu đăng nhập, 403 sai quyền, 409 hồ sơ cũ, 422 dữ liệu không hợp lệ hoặc thao tác chưa xác nhận, 503 chưa đọc được trạng thái.

Chỉ nhân viên QA duyệt ngoại lệ có thể miễn gửi trả hàng và phải ghi rõ lý do. Quyết định thông thường yêu cầu nhận và kiểm hàng. Khi thiếu chứng cứ hoặc chưa có xác minh độc lập, không hiển thị đã hoàn tiền.

### Nghiệm thu tích hợp trên Web dev

/admin/care/returns chỉ dùng dữ liệu QA khi danh tính đã xác minh có quyền qa.aftersales trong đúng phạm vi kho ở cả Keycloak và IAM. Các quyền review, decide, waive, inspect, approve, execute, verify tách theo tác vụ. Kho kiểm hàng, đóng gói và gửi đúng SKU đã duyệt. Nhánh đổi hàng loại trừ miễn trả và thanh toán. Chưa xác định hoặc thiếu hàng thì chặn bước tiếp. Kế toán dùng TOTP. Màn hình chờ tự tải lại, danh sách rỗng khi chưa có yêu cầu, sai quyền và phiên hết hạn không cung cấp dữ liệu. Thao tác cũ hoặc lỗi phụ thuộc cần đọc lại kết quả. Không thêm REST công khai.


## Hoàn tiền từ hồ sơ Care

Kế toán cần PAYMENT_VIEW, PAYMENT_REFUND_VIEW và PAYMENT_SENSITIVE_VIEW với phạm vi GLOBAL. Tải hàng đợi, phân biệt rỗng và lỗi, 401 đăng nhập, 403 kiểm tra quyền hoặc OTP. Duyệt cần PAYMENT_REFUND_APPROVE và MFA còn hạn. Số tiền và biên lai do Order xác định. Khi 409 hoặc mất phản hồi, tải lại trước khi thao tác. Tách người duyệt, thực hiện và xác minh.

## Đổi hàng cùng SKU qua kho

Đổi cùng SKU bắt buộc thu hồi và mọi dòng có số tiền bằng 0. Không cho miễn thu hồi hoặc hoàn tiền đồng thời. Sau duyệt, chờ xác nhận vận đơn và đăng ký kiểm hàng. Kho nhận vào khu cách ly và kiểm theo dòng. Thiếu số lượng hoặc chưa phân loại thì phải đối chiếu. Kiểm đủ chưa đồng nghĩa đã xuất hàng thay thế. Với hồ sơ hoàn tiền cần thu hồi, giữ PENDING_APPROVAL nếu số hàng nhận chưa đủ hoặc còn đơn vị chưa phân loại.

## Bàn giao sản phẩm thay thế QA

RETURN_REPLACEMENT_ISSUE chỉ cấp tại kho kiểm nhận. GET /api/admin/return-replacements trả danh sách tối đa 50 suất QA, rỗng khi không có hàng. POST cùng đường dẫn nhận case_id và action, chuyển qua Identity với case_id trên đường dẫn. Chỉ đóng gói một đơn vị đã cấp đúng SKU rồi bàn giao nội bộ. Không cấp quyền từ vai trò nhận hay kiểm hàng. Khi chờ, khóa nút. Khi lỗi, tải lại để đối chiếu. 401 yêu cầu đăng nhập, 403 thiếu quyền, 409 sai bước hoặc xung đột khóa. Không thay đổi tồn bán được.

### Hoàn tất hồ sơ sau khi nhận hàng trả

Với hồ sơ RETURN_AND_REFUND yêu cầu trả hàng, chỉ hiển thị Hoàn tất khi Care trả COMPLETED. Sau khi Order xác minh khoản hoàn SUCCEEDED, Care đối chiếu quyết định, số tiền, mã tham chiếu và sự kiện kiểm nhận đã cho phép hoàn. Khi khớp, Care ghi lịch sử, tăng phiên bản hồ sơ và gửi sự kiện gỡ chặn riêng hồ sơ này cho Order. Trong thời gian đồng bộ, có thể thấy Đã hoàn tiền cùng trạng thái đang xử lý. Tải lại để kiểm tra. Không gửi lại lệnh hoàn tiền.

### Giới hạn lượt đọc tại Kong

Kong tách GET /api/v1/admin/payments và các đường dẫn con khỏi hạn mức thao tác thanh toán, tối đa 90 lượt/phút/IP. Các thao tác ghi vẫn chịu giới hạn 30 lượt/phút/IP của route hiện hành. Hạn mức áp dụng trên từng nút Kong. Khi gặp HTTP 429, chờ theo Retry-After trước khi tải lại. Không tự động gửi lại thao tác ghi.

## Nhật ký kiểm toán trên Web (`/admin/audit`)

Web BFF `/api/admin/audit` chỉ đọc sổ cái qua PostgREST nội bộ (đường Kong `/api/v1/audit`). Truy cập theo `AUDIT_VIEW#GLOBAL`; grant `WAREHOUSE` bị 403 và menu chỉ hiện khi có quyền. Chỉ
cookie `oma_access_token` (HttpOnly) được chuyển thành bearer tới upstream; header
`Authorization` hoặc `X-User-*` do client gửi bị bỏ qua. Không có token thì 503
`AUDIT_AUTH_UNAVAILABLE`, không tự tạo danh tính. Phản hồi upstream giới hạn 1 MiB và
chiếu sang schema đóng; `raw_event` và trường lạ không bao giờ trả về trình duyệt.

| State | Required behavior |
|---|---|
| Success | Danh sách 200 `{items, limit, offset, hasMore}` sắp xếp `occurred_at` giảm dần; chi tiết 200 `{item}`; lịch sử đối tượng sắp xếp `sequence` tăng dần; kiểm tra chuỗi 200 `{ok:true}` hoặc `{ok:false, brokenAtSequence, expectedPrevHash, actualPrevHash}` do PostgreSQL tính. |
| Loading | Khóa nút gửi lọc, hiển thị skeleton; phản hồi cũ bị bỏ khi bộ lọc/trang đổi (request sequence). Không tự thử lại. |
| Empty | Danh sách rỗng hiển thị "Không có bản ghi phù hợp" và gợi ý nới bộ lọc; không suy ra là không có hành động nào ngoài phạm vi đã lọc. |
| Error | 400 tham số không hợp lệ/trùng; 404 đường dẫn hoặc event không tồn tại; 502 upstream chuyển hướng, không JSON, sai schema hoặc quá lớn; 503 upstream không cấu hình/không kết nối/timeout. Không có fallback dữ liệu cũ. |
| Auth | 401 chưa đăng nhập hoặc phiên hết hạn → đăng nhập lại. 403 thiếu `AUDIT_VIEW#GLOBAL` hoặc chỉ có grant kho. 503 `AUDIT_AUTH_UNAVAILABLE` khi phiên Identity-BFF không có `oma_access_token`. |

Bộ lọc đồng bộ URL: `from`, `to`, `actor`, `action`, `outcome`, `entityType`,
`entityId`, `source`, `requestId`, `offset`. Trang chi tiết `/admin/audit/{eventId}`
hiển thị đầy đủ trường, JSON trước/sau, lý do, requestId, sequence và hash; nút
"Kiểm tra chuỗi" gọi BFF integrity, trình duyệt không băm.

### API đọc nội bộ của audit-service (PostgREST, không qua Kong)

Contract nằm trong `admin-stable.openapi.yaml` (`/audit_entries`, `/rpc/integrity`, server nội bộ). Chỉ Web BFF gọi; trình duyệt không gọi trực tiếp.

| State | Required behavior |
|---|---|
| Success | `GET /audit_entries` 200 mảng bản ghi (summary; detail khi `select` cột chi tiết + `event_id=eq.<id>`); `GET /rpc/integrity` 200 `{ok:true}` hoặc `{ok:false, brokenAtSequence, expectedPrevHash, actualPrevHash}` do PostgreSQL tính. |
| Empty | Không có bản ghi khớp: 200 `[]`; không suy diễn là không có hành động ngoài phạm vi đã lọc. |
| Error | 400 filter/parameter sai; 503 DB hoặc PostgREST không sẵn sàng. |
| Auth | 401 thiếu/sai JWT; 403 JWT hợp lệ nhưng role không phải `audit_reader`. Request ẩn danh dùng `audit_anon` với 0 quyền. |

## Quản lý tệp media trên Web (`/admin/media`)

Web BFF `/api/admin/media` relay tới media-service (`MEDIA_SERVICE_UPSTREAM_URL`,
đường Kong `/api/v1/media/*` khi trỏ vào gateway): `POST direct-upload`,
`GET files/{fileId}`, `GET files/{fileId}/download-url`, `DELETE files/{fileId}`.
Truy cập theo `CATALOG_MANAGE` — cùng grant media-service yêu cầu để tải lên và
quản lý tệp catalog/chứng nhận của chủ khác (`CATALOG_MANAGE#GLOBAL`); menu chỉ
hiện khi có quyền. Chỉ mục đích `CATALOG_PRODUCT`, `CATALOG_CATEGORY`,
`OCOP_CERTIFICATE` với MIME allowlist của media-service và trần 25 MiB cho tải
lên trực tiếp. Chỉ credential tin cậy phía server (cookie `oma_access_token`,
token OIDC, hoặc `MEDIA_SERVICE_BEARER` ghim phía server trong chế độ
Identity-BFF) được chuyển thành bearer; header client gửi bị bỏ qua. Phản hồi
chiếu sang schema đóng: `bucket`, `objectKey` và URL ký sẵn trong phản hồi đọc
tệp không bao giờ trả về trình duyệt; tải xuống chỉ qua `download-url`.
media-service không có endpoint danh sách: UI ghi nhớ tệp đã tải lên/tra cứu
trên trình duyệt và tra cứu theo `fileId`.

| State | Required behavior |
|---|---|
| Success | Upload 201 tệp `PROCESSING`; đọc/làm mới 200 metadata; download-url 200 `{fileId, url, disposition, expiresAt}` rồi mở liên kết; xóa sau xác nhận 200 tệp `ARCHIVED`, nút tải/xóa bị khóa với tệp đã lưu trữ. |
| Loading | Khóa nút thao tác đang chạy, nhãn tiến trình trên nút; không tự thử lại upload/xóa. |
| Empty | Chưa có tệp trên trình duyệt hiển thị hướng dẫn tải lên hoặc tra cứu theo fileId; không suy ra hệ thống không có tệp. |
| Error | 400 mục đích/tệp không hợp lệ hoặc fileId không phải UUID; 404 tệp/route không tồn tại; 413 vượt 25 MiB; 415 MIME không thuộc mục đích; 502 URL tải xuống upstream không hợp lệ; 503 upstream/credential không khả dụng. Lỗi hiển thị tại trang, danh sách giữ nguyên. |
| Auth | 401 chưa đăng nhập hoặc phiên hết hạn → đăng nhập lại. 403 thiếu `CATALOG_MANAGE`, Origin không tin cậy (mutation), hoặc media-service từ chối theo chủ tệp/phạm vi. 503 `MEDIA_AUTH_UNAVAILABLE` khi không có credential media phía server. |


## Content management (stable)

- `GET /api/v1/admin/articles`: requires `CONTENT_ARTICLE_VIEW#GLOBAL`; loading/empty(`items=[]`,`total=0`)/error/unauthorized/forbidden states; invalid filters show validation error.
- `POST /api/v1/admin/articles`: requires `CONTENT_ARTICLE_CREATE#GLOBAL`; submit shows pending state; success returns created draft detail; validation/duplicate slug/conflict show safe error; unauthorized/forbidden show access state.
- `GET /api/v1/admin/articles/{id}`: requires `CONTENT_ARTICLE_VIEW#GLOBAL`; loading/success/not-found/unauthorized/forbidden/error states; detail includes revisions/decisions/slug history/audit as returned.
- `PATCH /api/v1/admin/articles/{id}`: requires `CONTENT_ARTICLE_EDIT#GLOBAL`; requires `version`; conflict/invalid state/duplicate slug/validation show safe error and keep current form values for correction.
- Workflow actions (`submit`/`approve`/`reject`/`publish`/`hide`/`restore`): require corresponding `CONTENT_ARTICLE_*#GLOBAL` permission; require `version`; `reject` requires reason; conflict/invalid state/validation show safe error; success refreshes detail/status.
- `401` = missing/invalid auth. `403` = known identity without required GLOBAL permission. Role names do not authorize.

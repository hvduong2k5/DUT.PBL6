# Customer API State Matrix

Product detail quantity (2026-12-23). Show the available SKU count up to the
20-unit line limit. Disable increment at the lower of available stock and 20,
validate typed quantities before adding and reset to one when switching SKU.
Product and advisor additions include units of the same SKU already in the
current cart revision. Disable advisor additions until stock is known.
Zero stock is unavailable. Unknown stock remains pending synchronization
and cannot be selected. The displayed count does not reserve inventory.

Catalog routing (2026-12-20). Use `/api/v1/products` without a trailing slash. Treat
`CATALOG_ROUTE_NOT_FOUND` (404) as an invalid link and offer the canonical product list.
Only display an empty list for successful searches with zero matches.

Mobile cart (2026-12-23). Check the combined SKU quantity against available
stock and the Order limit of 999 per line. Disable increases and new adds
during stock synchronization. Existing lines with unknown stock still require
server-side checkout validation. Exclude known over-stock lines from selection.
Allow reductions when a stock change leaves a line over the current limit.
An availability flag alone gives no numeric quantity.

US-AI-01 (draft, 2026-12-17). While the shopping advisor checks Catalog, disable
duplicate submissions. Render verified SKU cards with price, available quantity,
optional thumbnail and a detail link. Use the product placeholder if an image fails.
Ask for a clearer request on insufficient information. Show an empty result when
no item meets the budget and stock filters. Keep Catalog results when generation
is unavailable. Offer retry on upstream error. Only add to cart on an explicit click.
Guest ownership and customer consent requirements still apply.

Remaining UI findings (2026-12-14). Product details with food information pending link to the trace
lookup form instead of a fixed example record. The form accepts the code printed on the product label
or a link from an approved storefront origin. It rejects arbitrary origins, credentials, queries and
fragments. The fixed sample button is removed using the same implementation as companion PR #177.
Public 404 and 410 have distinct states; 410 does not offer a connection retry. Optional public
artisan/food-safety fields show that information is unpublished instead of implying a certificate.
Malformed success payloads or a record for a different QR never render the verification badge;
the client shows a retryable invalid-response state (`TRACE_RESPONSE_INVALID`).

Support context errors distinguish authentication, authorization and service availability. A 401
offers sign-in with a return path to `/support/request`. A 403 shows denied access. A missing upstream
context route is 503 `SUPPORT_CONTEXT_UNAVAILABLE`, with retry and no editable support form. Individual
ticket ownership/not-found responses retain 404. Network failures are retryable and show safe copy.
The same 401 sign-in recovery applies to ticket detail and retains that ticket's return path. Empty
subject or priority lists remain 200 and show a retryable empty state without an editable form.
Malformed, incomplete or redirected upstream success is 502 `SUPPORT_RESPONSE_INVALID`, never an
invented empty context/ticket. While the form remains open, create and reply retries keep the original key for unchanged content;
editing the content starts a new command. Superseded read responses cannot overwrite newer results.
The legacy Support contract remains separate from the opt-in Care integration in PR #190.

Shipping integration: checkout quotes and customer tracking continue through Order's authenticated ownership boundary; no direct Shipping order-tracking or internal commands are exposed at Kong. Transient Shipping failures must remain unavailable/retryable, not empty tracking data or a successful zero-fee quote. GHN callbacks use provider authentication, not a customer JWT.

Address correction (2026-11-30): connected checkout resolves canonical national province/ward names for snapshots and fee requests; inline and Profile display labels are not trusted. Invalid/unknown/cross-province pairs return 422 INVALID_ADMINISTRATIVE_UNIT and require address correction, never a successful quote. Existing immutable snapshots are not silently repaired. GHN v3 catalogue name parity and live provider acceptance remain rollout gates.

Transport amendment2026-11-27: target0.3.0 uses gRPC for internal business reads/resolver/current grants; Web/BFF REST and UI states below remain unchanged. See [gRPC guide](traceability-workflow-grpc.md) and [report09](../04_testing/traceability-service/09_grpc_transport_2026-11-27.md). Do not use the superseded internal REST proposals from0.2.2.

Transport amendment 0.4.0 (2026-11-27): use canonical Catalog/Media from PR #175 per [current guide](traceability-workflow-grpc.md). OCOP upload-session/complete precedes document:<fileId> evidence; Media-enabled submit/publish invalid file400/dependency503 keeps draft/approval and receipt unchanged. Publication replay remains successful while a later Media outage is retried by the durable bind worker. QR/public DTO schema is unchanged. See [report10](../04_testing/traceability-service/10_catalog_media_alignment_2026-11-27.md); UI/provider acceptance remains pending.

### Nguồn gốc theo lô — 2026-11-28

Snapshot Order đã lưu trước PR176 vẫn trả chi tiết và nguồn gốc theo dữ liệu niêm phong cũ. Adapter chỉ đọc giữ canonical bytes/logical hash, giá, line và lifecycle; không gọi Catalog live hoặc ghi lại snapshot để chuyển schema. Ownership/auth và kiểm tra integrity giữ nguyên; payload lịch sử sai shape, hết hiệu lực tại lúc chốt hoặc sai hash không được chấp nhận. Writer tạo đơn mới tiếp tục dùng schema pricing hiện hành.

Order detail tải nguồn gốc độc lập: READY có đủ line/batch/quantity/SKU dù một số link UNAVAILABLE; PACKING_PENDING/NOT_APPLICABLE/UNAVAILABLE có items=[]/total0. Thiếu ownership403, không có Order404, sai payload/URL origin502; dữ liệu đơn không bị thay đổi khi trace lỗi. Ghép bằng skuCode từ frozen DTO, không tách chuỗi nhãn; kiểm tổng quantity và line/batch uniqueness. Từ lịch sử mở chi tiết đơn rồi xem panel nguồn gốc. Public scan không cần đăng nhập; nhập token hoặc đúng storefront link, không còn nút mã mẫu. 404 khác410; khi code đổi không hiển thị record của mã cũ. Optional artisan/ATTP vắng không được điền giả. [Web BFF](traceability-web-bff-draft.openapi.yaml), [report11](../04_testing/traceability-service/11_local_workflow_2026-11-28.md).

Checkpoint sau PR176: [report13](../04_testing/traceability-service/13_after_pr176_2026-11-28.md) là nguồn kiểm chứng mới; các mục pending của amendment27/11 là lịch sử. Các trạng thái/response hiện hành không được suy từ checkpoint cũ.

## Order batch traceability target — 2026-11-21 (draft; resolver implemented, Order/UI integration pending)

Backend checkpoint 2026-11-26: the Traceability-owned internal resolver is implemented and locally tested. The customer Order subresource, sealed packing proof and Web mapping remain peer deliverables. See [verification scope](../04_testing/traceability-service/08_scoped_backend_2026-11-26.md); no full customer E2E or production verification is claimed.

Review target0.2.2: every line-batch row includes authoritative sku_code. Current Order manifests allow one line per SKU; the UI bridges exact typed SKU and verifies quantities when detail lacks canonical IDs. Duplicate/mismatched mapping becomes UNAVAILABLE, never a guessed link. More than1000rows/512KiB is root UNAVAILABLE with empty items/total0; unresolved chunks within the5second outer budget stay UNAVAILABLE. This does not erase or invalidate the order detail itself.

Updated 2026-11-25: see [Order handoff](traceability-workflow-peer-handoff.md#4-order-ord-trc-01) for canonical line IDs and guest session capability. NOT_APPLICABLE applies to cancellation before packing; sealed proof remains historical evidence after return/cancellation. Missing legacy proof is UNAVAILABLE, never reconstructed from current Inventory allocations.

See [design](traceability-workflow-design-2026-11-21.md) and [draft subresource](traceability-workflow-draft.openapi.yaml). Existing order detail and generated stable examples remain unchanged.

| Flow | Success / empty | Loading | Error | Auth |
| --- | --- | --- | --- | --- |
| Order traceability | READY: one row per sealed line/batch with quantity; PACKING_PENDING/NOT_APPLICABLE: 200 empty items and total=0 | Separate skeleton; order detail stays usable | Whole proof unavailable: 200 UNAVAILABLE empty; resolver item failure: UNAVAILABLE row; order DB unavailable: 503; retry only traceability read | Same detail ownership and existing guest capability; 401 absent/invalid, 403 known insufficient capability/ownership, 404 nonexistent order |
| Batch links | AVAILABLE opens public URL; NOT_AVAILABLE has no fabricated link; NO_LONGER_PUBLIC links only to safe public 410 | Disable link until data available | Never substitute sample/latest SKU record; no stale eligibility badge | Draft/internal evidence and customer/order PII never appear in public record |
| Public QR / footer lookup | Anonymous 200 public profile; manual entry uses /trace and /trace/{code} | Public-record loading state | 404 unknown; 410 withdrawn/expired; 503 temporary failure; no old valid profile fallback | No login required; customer history still requires its own order authorization |

## Care Ticket review fixes: opt-in rollout and recoverable media completion

`CARE_TICKETS_ENABLED=false` by default. Exact true switches customer pages and
`/api/support` to Care only after Care deployment, Identity Care connectivity,
storage/scanner and session checks. Missing/false/invalid values preserve legacy
support request/detail and upstream APIs, not a production mock. The new Care-only
ticket list and media routes are unavailable while off. Explicit local mock mode
stays legacy and remains forbidden in production. No fallback after a Care error
(especially an uncertain write); do not create a duplicate Ticket in legacy.

From an authenticated order detail, the support link preselects the order and topic.
The editable order hint accepts a single nonzero UUID and survives sign-in. Only Order
can confirm ownership. A missing or foreign order returns 404 without revealing its
owner. Keep the draft for correction. On OIDC deployments with Care tickets and no
native intake form, the after-sales link requests advice only. A ticket never
creates a return or authorizes a refund. With all five intake flags enabled, the
link prefills the native form. Preparation and submission still require separate
customer actions. Legacy deployments retain their existing after-sales path.

With Care tickets enabled, a guest sees store contacts and sign-in with a return path to the requested page. The create form waits for an authorized ticket list. A 403 keeps the form unavailable.

| State | Behavior |
|---|---|
| Complete success | Attach only the same owned file_id, correct purpose/MIME/size and READY/CLEAN. Replayed complete can return the retained winner. |
| Complete loading | Keep file/session/original phase keys and successful PUT marker in RAM. Disable submission and conflicting operations; no automatic retry. |
| 422 MEDIA_UNSAFE | Block submission with this attachment. Show a safe warning and removal action. No retry for this job. |
| 503 MEDIA_SCAN_UNAVAILABLE | Explain temporary scanning failure. Keep the file pending and offer manual verification retry or removal. |
| Other timeout/network/error | Show unverified pending attachment with explicit retry/remove. Retry the same complete/file_id/key without new session/PUT after successful upload. Never discard the only reference or silently attach an unverified file. |
| Authentication change | Verify current customer identity before upload/retry and before accepting readiness; a changed owner cannot reuse the job. Server ownership checks remain authoritative. |
| Removal/page exit | Explicit remove abandons the local job; unmount aborts work. No URLs, files or keys are persisted in browser storage. Lost RAM cannot be recovered by guessing/replacing keys. |

Care media complete needs up to 120s for copy/verification/scan; route context
budget is 125s, response write
deadline is 130s on that exact native route only. Identity's configurable complete
timeout is 150s (135..155), Web complete budget 180s; ordinary requests remain 10s/
12s and native ordinary write deadline 20s. Apply the longer budget to Ticket and
Return media relays, not other business writes. Ingress must permit this before
activation; interrupted requests remain uncertain, never proof that no file won.

## CARE-RETURN-037: conservative first-intake customer form

- `/care/returns/create` is separately default off via
  `CARE_RETURN_CREATE_FORM_ENABLED`; requires existing Return/options/history/write
  flags. Discovery link uses the same gates. No REST operation or authentication
  mechanism changes. This MVP UI offers only a first new intake per Order, not
  another intake after any retained record, including local cancellation.
- Initial state shows no private data. Manual preparation verifies the customer
  session, bounded owner/order history and fresh advisory Order lines, then verifies
  the same customer again. Nonempty history blocks creation; empty history is not
  remote absence/release proof. A separate explicit fresh-request acknowledgement
  is required. Unknown, stale, unauthenticated or changed customer state is denied.
- Ready: select 1-50 known lines within advisory quantities/int32 limits, free
  nonblank reason <=50 UTF-8 bytes, note <=2000 bytes, optional <=6 verified photos.
  No client amount, arbitrary URL, file-ID entry or new reason taxonomy.
- Evidence uses existing RETURN_EVIDENCE upload session -> credential-free PUT ->
  complete. Only matching READY/CLEAN verified IDs enter the command. Explicit
  retry reuses per-file phase keys; completion retry does not repeat a confirmed
  PUT. Uploads stay unattached until Care commits; abandoned files use existing
  orphan retention. No scanner bypass, automatic delete or upload polling.
- Original command/key live only in memory. Before first POST, an exclusive Web
  Lock reserves one opaque localStorage nonce, distinct from the retry key and
  containing no Order/principal IDs, notes, files, credentials or timestamps.
  Missing safe locks/storage blocks creation. The marker coordinates this origin/
  browser profile only; it is neither an auth boundary nor proof of Order state.
- Sending hides draft fields and blocks double submit. Every uncertain outcome
  retains the original body/key; retry is manual and identical, never re-prepared
  against changed options or assigned a replacement key. Numeric Retry-After is
  respected; definite 4xx other than session expiry/throttle routes to support.
- Success: only a validated same-Order receipt plus same-customer recheck permits
  conditional marker removal. Display local receipt/case link, never refund,
  pickup, release, completion or sellable-stock confirmation. No reset/new-create
  button exists within the attempted session.
- Hidden/navigation/session change aborts in-flight work and conceals private
  views. Same mounted page can manually retry its retained original; pagehide/
  unmount discards it without clearing the marker. Reload/BFCache/new tab with a
  marker enters recovery-only. No automatic marker expiry, import/export of
  commands, business cancellation, client-side override or "new key" shortcut.
  Beforeunload warning is best-effort, not a correctness mechanism.
- Lost original requires existing customer history + staff recovery review. Any
  manual storage clearing must follow operational reconciliation; clearing it is
  not permission to replace an unknown intake. Cross-device, cleared/private
  browser storage and malicious clients remain protected only by backend rules.
  Real browser/scanner/storage/full-service acceptance remains required.

## CARE-RETURN-036: admitted customer write relay, no create form yet

- Independent default-off `IDENTITY_CARE_RETURN_CREATE_ENABLED` and
  `CARE_RETURN_CREATE_ENABLED`, plus existing Care/Return and intake-history gates
  at each layer. Only POST `/returns/intakes` under existing Identity/Web relay
  roots is added. Legacy POST `/returns`, staff actions and automatic recovery
  remain denied. Native write/admission/recovery flags are independent.
- Identity rechecks ACTIVE CUSTOMER and immutable principal ID in DB for existing
  OIDC/JWT or identity-bff login. Web uses existing verified session credentials
  and pinned browser Origin. Caller identity/private headers never pass through.
- Success: only 201/200, closed versioned four-field local case receipt bound to
  the requested Order, canonical nonzero case ID and valid creation timestamp.
  Unknown/private fields, duplicates, wrong Order and unexpected 2xx are 502,
  potentially after commitment; receipt is not money/stock/release confirmation.
- Loading/uncertainty: no new UI state/form is exposed. The relay performs one
  upstream POST with unchanged UTF-8 command bytes and original single key; no
  serialization, automatic retry, redirect following, generated/replacement key,
  browser persistence or legacy fallback. The caller must retain the original
  command/key before sending and use only that identical pair on retry. Lost
  identity, timeouts or ambiguous results require recovery review, not new intake.
- Validation: closed duplicate-free six-field JSON, no null/unknown/query fields,
  at most 64 KiB, native byte/count bounds and positive int32 quantities (no
  fractional/exponent lexical numbers), JSON with optional UTF-8 charset only.
  Invalid command/key is 400, size 413, media 415. Empty note/evidence are explicit;
  no empty-create success. An empty local history cannot prove remote absence.
- Auth/error: 401 login, 403 denied account/origin, 404 disabled, 409 conflict,
  429 wait, 500/502/503 safe uncertainty. No private upstream body/header passes;
  only bounded numeric Retry-After may. Auth cookie updates are preserved while
  normalizing the Error envelope. Every route outcome is no-store.
- Pending: create form, original-envelope retention/lost-key policy and real
  browser/full-service acceptance. No deployment, IAM grant or financial event.

## CARE-RETURN-034: customer intake observation relay and view

- Existing OIDC/identity-bff login is unchanged. Identity requires its Care API/
  Return flags plus `IDENTITY_CARE_RETURN_INTAKE_HISTORY_ENABLED=false`; Web requires
  `CARE_RETURNS_ENABLED` plus `CARE_RETURN_INTAKE_HISTORY_ENABLED=false`; native
  Care retains independent `CARE_CUSTOMER_INTAKE_HISTORY_ENABLED=false`.
- Exact GET `/returns/orders/{orderId}/intakes` under the existing Identity/Web
  Return relay roots; active CUSTOMER rechecked in Identity DB and only verified
  UUID/private token forwarded to Care. No caller identity/token/cookie pass-through.
  One optional canonical `after_intake_id`, raw query <=128 characters, no body.
- `/care/returns/intakes`: manual UUID lookup, explicit loading/disabled submit,
  manual page reload/next page and first-page lookup. Success displays local-only
  timestamps/states; only CASE_COMMITTED has a bound owned-case link. Empty pages
  warn that absence of a retained local intake proves no Order admission state;
  legacy cases remain in the existing case list. Pages are separate observations.
- 401 asks for login, 403 account denial, 404 disabled/unavailable feature, 429
  asks to wait, other upstream/integrity failures show safe uncertainty/support
  guidance. Closed duplicate-free bounded (64 KiB) payload validation verifies
  order/cursor binding, ascending IDs, local-only states, conditional case IDs,
  50-item page limit and matching sentinel cursor. Private fields never pass through.
- no-store includes auth failures; typed safe errors retain bounded Retry-After.
  Editing ID aborts/clears result and page context, superseded responses cannot
  replace a new lookup, unmount aborts, and observed_at + 3 minutes clears old data.
  No polling, auto-retry, storage persistence, create, cancel, release or money/stock
  commands. NOT_QUERIED is always visible. Real browser/service acceptance and
  original-envelope/lost-key create policy remain separate release gates.

## CARE-RETURN-033: native customer-owned local intake observations

- Default-off native GET `/api/v1/returns/orders/{orderID}/intakes`, trusted private
  customer ingress only, independent `CARE_CUSTOMER_INTAKE_HISTORY_ENABLED=false`.
  No Identity/Web allowlist, new Kong exposure or customer create is enabled.
- Verified customer is scoped in SQL; canonical order UUID and optional single
  canonical `after_intake_id` only; no body. Invalid trusted credential/identity is
  401; malformed query/body/UUID is 400; gate-off 404; dependency/integrity failure
  is a safe 503; actor rate limit is 429.
- Owner success: at most 50 local observations with `has_more` and conditional
  cursor. Missing/foreign order or no retained intake is 200 with `items: []` and
  `has_more: false`; no existence or remote absence claim. Legacy cases without
  retained intents remain outside this read and use existing owned-case reads.
- `PENDING_LOCAL` needs careful recovery/operator review; `CASE_COMMITTED` includes
  the verified local owned case ID; `CANCELLED_LOCAL` is not remote release.
  `order_admission_state` is always `NOT_QUERIED`. No key/hash, snapshot, note,
  evidence, contact, warehouse, monetary, provider or staff details are exposed.
- Results are advisory snapshots, not atomic multi-page history, eligibility,
  refund success, safe replacement-key authority or retry/cancel commands. No
  writes, provider requests, automatic retry or release. Browser relay/UI,
  original-envelope replay and lost-key recovery policy remain gated.

## CARE-RETURN-032: owner-only preparation relay and view

- Native source is CARE-RETURN-031. Identity/Web add only exact GET
  `/returns/orders/{orderId}/intake-options`, with independent default-off options
  gates in addition to existing customer Return gates. No create/media/action path
  is enabled by this slice; no new permission, IAM seed or financial event.
- `/care/returns/prepare`: idle manual UUID lookup, disabled submit and status while
  loading; owner success shows products, purchased and Order-reported remaining
  quantities plus timestamps and advisory warning; empty lines has explicit text.
- Invalid input/query/body is rejected before upstream. Missing/expired session
  asks for login (401); inactive/non-CUSTOMER is 403; opaque 404 covers foreign,
  absent and pre-ownership ineligible orders; known-owner expiry/conflict is 409;
  429 asks the customer to wait; dependency/invalid response is a safe retry message.
- no-store on all responses, closed bounded/duplicate-free response validation,
  no private source errors or caller identity headers; OIDC rotation and existing
  identity-bff cookie login are retained. No raw token enters browser application state.
- Editing order ID aborts and clears prior results; superseded responses cannot
  replace current order; unmount aborts; snapshot expires at the earlier of source
  capture + 3 minutes or eligibility end. No polling, auto-retry, local/session
  storage, quantity reservation, create button or refund promise. Real browser
  acceptance and full-stack E2E remain separate deployment gates.

CARE-RETURN-031 native preparation only (no public Identity/Web relay/UI yet):
GET /api/v1/returns/orders/{orderID}/intake-options is independently default-off.
Trusted customer ingress credential and verified customer UUID required; never
trust caller browser headers. 200 returns minimal no-store Order-reported line
quantities, including lines=[] when none remain; this is not a reservation or
refund quote. Only the owner can see options. 404 also hides a provider eligibility
failure before ownership is known; invalid/stale/unavailable provider snapshots
return safe 503. A known owner's expired window can return 409. Query/body errors
are 400, missing/invalid trusted auth 401, throttle 429. Private contacts, warehouse,
parcel, monetary ceilings and raw Order snapshot are never projected. No intent,
admission, hold/case/outbox/financial/stock write; submission must revalidate source
and quantities atomically. Future UI must show loading/empty/unavailable/stale states,
never infer final eligibility or create a replacement request on uncertainty.

Care media scanning: optional SCANNER_MODE=clamav verifies actual bytes of the
server-only candidate against its recorded size/SHA-256 and conditional ETag.
Only an exact clean response can permit a new READY record. For ticket attachments,
422 MEDIA_UNSAFE requires removal or replacement, with no retry action.
503 MEDIA_SCAN_UNAVAILABLE (timeout, unavailable daemon or inconclusive scan)
allows manual completion retry with the same file ID and key, without a new PUT.
Both block submission with that file and publish no readiness. Unknown errors
remain unverified. Other purposes keep the original 503 on scan failure.
Completed records replay unchanged. No INFECTED transition or TTL extension.
Production signature freshness/private-network/storage acceptance remains gated.

Private Order Care admission foundation: default-off POST
`/api/v1/internal/orders/{orderId}/care-return-admissions` requires a distinct
server credential and stable Idempotency-Key. 200 returns a stable receipt, not a
created Care case; 400 invalid input, 401 invalid credential, 404 disabled/unknown
or wrong owner, 409 conflicting retry/ineligible Order, 503 unavailable/config error.
Unknown outcomes retain the exact payload/key for retry. PENDING never expires or
silently releases. Care-side integration is now implemented behind the separate
default-off CARE_RETURN_ADMISSIONS_ENABLED gate. Native Care POST /api/v1/returns
retains a frozen validated intent before admission; 201 is a committed new case,
200 replays the same owned case, 409 covers changed body/eligibility/quantity/media
conflicts, and 503 covers unavailable or uncertain admission responses. Retry the
identical key/body, including after a lost response. Completed create intents replay
after ordinary idempotency expiry; closure never reopens a case. Pending intents
fail closed if the gate is disabled. No public UI state or create allowlist changes;
orphan reconciliation, auto-completion and browser creation remain gated.

Native intake cancellation fence (2026-12-03): a retained local cancellation is a
terminal 409 CONFLICT for create replay, not a transient error to retry with a new
key. No cancellation API, Identity/Web mutation or public UI state is introduced.
The operator inspector reports CANCELLED_LOCAL / NOT_QUERIED; this does not prove
Order admission release. Authorized staff recovery and exact cross-service proof/
tombstone wiring must precede public creation or any completion enablement.

Private cancellation reconciliation (2026-12-03): Care's default-off GET
/api/v1/internal/returns/{caseID}/intake-cancellation uses a dedicated service
credential and returns 200 exact binding, 401 invalid credential, 404 disabled/
missing proof, or 503 unavailable/inconsistent evidence. It never accepts browser
identity. Order's internal primitive reads this proof before recording a retained
tombstone and cancelling only the exact PENDING admission. Other active cases,
pending admissions and unexplained legacy holds are not cleared. Late admission
replay returns the existing 409 conflict; a 404/timeout never releases a hold.
There is still no public/staff cancellation API, automatic worker or UI action.

Updated: 2026-11-14

This matrix and the OpenAPI files are the backend handoff. It is intentionally independent from test-fixture implementation.

## State semantics

Checkout reservation rejection (2026-12-14). If Inventory definitively rejects the reservation for
insufficient stock, polling returns `FAILED` with `INSUFFICIENT_STOCK` and no Order reference. Stop
polling, show the stock error and let the customer adjust the cart. The submission guard is released.
Timeouts and unavailable responses retain the existing retry and reconciliation behavior.

Web catalog (2026-12-15). Browse and search default to Mới nhất (NEWEST, creation date descending). Both price directions use the active web price. Legacy sort links open the newest view. The product gallery identifies illustrative photos. Unknown stock still disables purchase and carries no availability promise.

Web UI corrections (2026-12-14). Keyword searches retain the selected price sort and category.
Public search matches Vietnamese text with or without tone marks, including decomposed Unicode.
Pagination resolves equal prices or creation timestamps by product UUID ascending.
Checkout uses a single column below 900 px so address fields and confirmation stay usable at
390 px. The promotion estimator accepts every positive integer VND amount, including 345000.

- **Loading:** client state while a request is pending; test with controlled latency. It has no dedicated HTTP status.
- **Empty:** successful `200` response with an empty collection and zero totals, never `404`.
- **Unauthorized:** `401` when credentials/session/grant are missing, invalid or expired.
- **Forbidden:** `403` when identity is known but capability, permission, ownership or scope is insufficient.
- **Error:** `4xx` is actionable client/business failure; `5xx` is server/dependency failure. All errors use the shared `Error` schema.
- **Success:** only documented `2xx` codes are compatible. Mutations requiring asynchronous processing use `202`.

Customer APIs distinguish Guest, Registered Customer and verified B2B Customer capabilities. Ownership/grants must be checked server-side.

## Checkout recovery

- After confirmation, the storefront keeps the acceptance body and idempotency key in the current tab and records the operation ID when it arrives. Reload resumes the known operation or replays the exact acceptance when the response was lost. The recovery state takes precedence over an empty cart.
- Checkout opens the original Order confirmation for COD or the original Order payment page for VietQR after the operation succeeds. Unknown results keep the same operation or key available for retry.
- A stale cart or mismatched quote shows the reason and offers to re-quote with the current cart revision and previously entered information. Expired quotes display a distinct message and also require a fresh quote before confirmation.

## Promotion checkout integration (2026-11-14)

- Web shows and sends voucher_code only for a signed-in customer using VietQR. The authoritative
  Order quote calculates the discount and total.
- Promotion DB/gRPC outages return 503 for quote requests. Accepted checkout revalidation retries within the
  existing budget/deadline, rather than treating an infrastructure error as changed voucher eligibility.
- Quote success displays merchandise/shipping discounts and the resulting final amount. A pending or rejected
  re-quote disables acceptance. A 422 voucher rejection appears next to the voucher field. Clearing the field
  or using its clear action requests a new quote without a voucher. A 503 dependency error keeps the requested
  voucher. Quote expiration requires a new quote.
- Voucher use requires an active Customer and VIETQR. The web opt-in is NEXT_PUBLIC_MVP_VOUCHER_ENABLED=true;
  Order must also configure its Promotion provider. Customer/Guest/COD gates remain independent.
- Shared quote/acceptance/operation reads retain bearer, Customer session and Guest session authentication
  after the F-53 merge. Guest quotas remain 429; voucher eligibility remains Customer VIETQR only.
- Voucher listing goes through the gateway root; customer loyalty forwards the resolved credential using the
  mode-dependent commerce upstream. Neither path uses browser-supplied identity headers.
- Acceptance keeps the existing quote/cart/payment input and Idempotency-Key. Replay recovers the same operation,
  hold and finalization; cancellation/timeout remains pending until authoritative resource release is confirmed.
- See customer-stable.openapi.yaml for the quote and operation schemas.
- The sandbox Quote and Order.snapshot contract also accepts merchandise_discount and shipping_discount,
  including zero for undiscounted checkouts. Historical quotes may omit them; unexpected fields remain rejected.

## Stable operations

| Operation | Backlog | Lifecycle | Success | Empty | Invalid 400/422 | 401 | 403 | 404 | 409 | 429 | Server 500/503 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `GET /api/v1/users/me` | EPIC_01 | stable | 200 | N/A | —/— | 401 | — | 404 | — | — | 500/503 |
| `PUT /api/v1/users/me/password` | EPIC_01 | stable | 200 | N/A | 400/422 | 401 | — | 404 | — | — | 500/503 |
| `GET /api/v1/public/auth/health` | EPIC_01 | stable | 200 | N/A | — | — | — | — | — | — | 503 |
| `GET /api/v1/public/auth/login` | EPIC_01 | stable | 200 | N/A | 400/— | — | — | — | — | — | 500/503 |
| `GET /api/v1/public/auth/callback` | EPIC_01 | stable | 302 | N/A | 400/— | — | — | — | — | — | 500/503 |
| `GET /api/v1/public/auth/session` | EPIC_01 | stable | 200 | N/A | —/— | 401 | — | — | — | — | 500/503 |
| `POST /api/v1/public/auth/tokens/refresh` | EPIC_01 | stable | 200 | N/A | —/— | 401 | — | — | — | — | 500/503 |
| `POST /api/v1/public/auth/logout` | EPIC_01 | stable | 200 | N/A | —/— | 401 | — | — | — | — | 500/503 |
| `POST /api/v1/public/customer-registrations` | EPIC_01 | stable | 200 | N/A | 400/422 | — | — | — | 409 | — | 500/503 |
| `GET /api/v1/b2b/context` | EPIC_18 | stable | 200 | N/A | 400/— | 401 | 403 | — | — | — | 500/503 |
| `POST /api/v1/b2b/quote-requests` | EPIC_18 | stable | 201 | N/A | 400/422 | 401 | 403 | — | 409 | — | 500/503 |
| `GET /api/v1/b2b/quotes/{quoteId}` | EPIC_18 | stable | 200 | N/A | —/— | 401 | 403 | 404 | — | — | 500/503 |
| `POST /api/v1/b2b/quotes/{quoteId}/accept` | EPIC_18 | stable | 200 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `GET /api/v1/cart` | EPIC_05 | stable | 200 | 200 (collection empty) | 400/— | 401 | 403 | — | — | — | 500/503 |
| `DELETE /api/v1/cart` | EPIC_05 | stable | 200 | N/A | 400/422 | 401 | 403 | — | 409 | — | 500/503 |
| `POST /api/v1/cart/items` | EPIC_05 | stable | 200 | N/A | 400/422 | 401 | 403 | — | 409 | — | 500/503 |
| `PUT /api/v1/cart/items/{item_id}` | EPIC_05 | stable | 200 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `DELETE /api/v1/cart/items/{item_id}` | EPIC_05 | stable | 200 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `GET /api/v1/categories` | EPIC_03 | stable | 200 | 200 (collection empty) | 400/— | — | — | — | — | — | 500/503 |
| `POST /api/v1/checkout` | EPIC_06 | stable | 201/202 | N/A | 400/422 | 401 | 403 | — | 409 | — | 500/503 |
| `GET /api/v1/customer/capabilities` | EPIC_01, EPIC_18 | stable | 200 | N/A | 400/— | 401 | 403 | — | — | — | 500/503 |
| `GET /api/v1/locations/checkout` | EPIC_02, EPIC_06 | stable | 200 | N/A | 400/— | — | — | — | — | — | 500/503 |
| `GET /api/v1/loyalty/points` | EPIC_17 | stable | 200 | N/A | 400/— | 401 | 403 | — | — | — | 500/503 |
| `GET /api/v1/orders` | EPIC_08 | stable | 200 | 200 (collection empty) | 400/— | 401 | 403 | — | — | — | 500/503 |
| `GET /api/v1/orders/{order_id}` | EPIC_08 | stable | 200 | N/A | —/— | 401 | 403 | 404 | — | — | 500/503 |
| `POST /api/v1/orders/{order_id}/cancel` | EPIC_08 | stable | 200 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `GET /api/v1/orders/{order_id}/tracking` | EPIC_08 | stable | 200 | 200 (collection empty) | —/— | 401 | 403 | 404 | — | — | 500/503 |
| `POST /api/v1/orders/guest-access/challenges` | EPIC_08 | stable | 202 | N/A | 400/422 | — | — | — | 409 | 429 | 500/503 |
| `POST /api/v1/orders/guest-access/challenges/{challengeId}/verify` | EPIC_08 | stable | 200 | N/A | 400/422 | — | — | 404 | 409 | 429 | 500/503 |
| `POST /api/v1/orders/guest-access/grants` | EPIC_08 | stable | 201 | N/A | 400/422 | 401 | 403 | — | 409 | — | 500/503 |
| `POST /api/v1/payments/vietqr/callback` | EPIC_07 | stable | 200 | N/A | 400/422 | 401 | — | — | 409 | — | 500/503 |
| `GET /api/v1/products` | EPIC_03, EPIC_04 | stable | 200 | 200 (collection empty) | 400/— | — | — | — | — | — | 500/503 |
| `GET /api/v1/products/{id_or_slug}` | EPIC_03, EPIC_04 | stable | 200 | N/A | —/— | — | — | 404 | — | — | 500/503 |
| `GET /api/v1/products/variants/{sku}` | EPIC_04 | stable | 200 | N/A | 400/— | — | 403 | 404 | — | — | 500/503 |
| `GET /api/v1/products/search` | EPIC_03, EPIC_04 | stable | 200 | 200 (collection empty) | 400/— | — | — | — | — | — | 500/503 |
| `GET /api/v1/profile` | EPIC_02 | stable | 200 | N/A | 400/— | 401 | 403 | — | — | — | 500/503 |
| `PUT /api/v1/profile` | EPIC_02 | stable | 200 | N/A | 400/422 | 401 | 403 | — | 409 | — | 500/503 |
| `GET /api/v1/profile/addresses` | EPIC_02 | stable | 200 | 200 (collection empty) | 400/— | 401 | 403 | — | — | — | 500/503 |
| `POST /api/v1/profile/addresses` | EPIC_02 | stable | 201 | N/A | 400/422 | 401 | 403 | — | 409 | — | 500/503 |
| `PUT /api/v1/profile/addresses/{address_id}` | EPIC_02 | stable | 200 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `DELETE /api/v1/profile/addresses/{address_id}` | EPIC_02 | stable | 200 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `POST /api/v1/promotions/validate` | EPIC_17 | stable | 200 | N/A | 400/422 | — | — | — | 409 | — | 500/503 |
| `GET /api/v1/promotions/vouchers` | EPIC_17 | stable | 200 | 200 (collection empty) | 400/— | — | — | — | — | — | 500/503 |
| `POST /api/v1/returns` | EPIC_14 | draft | 201 | N/A | 400/422 | 401 | 403 | — | 409 | — | 500/503 |
| `GET /api/v1/returns/{return_id}` | EPIC_14 | draft | 200 | N/A | —/— | 401 | 403 | 404 | — | — | 500/503 |
| `POST /api/v1/reviews` | EPIC_15 | stable | 201 | N/A | 400/422 | 401 | 403 | — | 409 | — | 500/503 |
| `GET /api/v1/reviews/products/{product_id}` | EPIC_15 | stable | 200 | 200 (collection empty) | —/— | — | — | 404 | — | — | 500/503 |
| `GET /api/v1/support/context` | EPIC_16 | stable | 200 | N/A | 400/— | 401 | 403 | — | — | — | 500/503 |
| `POST /api/v1/support/tickets` | EPIC_16 | stable | 201 | N/A | 400/422 | 401 | 403 | — | 409 | — | 500/503 |
| `GET /api/v1/support/tickets/{ticketId}` | EPIC_16 | stable | 200 | N/A | —/— | 401 | 403 | 404 | — | — | 500/503 |
| `POST /api/v1/support/tickets/{ticketId}/messages` | EPIC_16 | stable | 201 | N/A | 400/422 | 401 | 403 | 404 | 409 | 429 | 500/503 |
| `GET /api/v1/trace/{qr_code}` | EPIC_19 | stable | 200 | N/A | —/— | — | — | 404 | — | — | 500/503 |
| `GET /api/v2/trace/{qr_code}` | EPIC_19 | P8 | 200 (nullable fields and verification method) | N/A | —/— | — | — | 404 unknown, 410 unpublished after publication | — | — | 503 |
| `POST /api/v1/webhooks/logistics/ghn` | EPIC_11, EPIC_12 | stable | 200 | N/A | 400/422 | 401 | — | — | 409 | — | 500/503 |
| `POST /api/v1/webhooks/marketplace/shopee` | EPIC_11, EPIC_12 | stable | 200 | N/A | 400/422 | 401 | — | — | 409 | — | 500/503 |
| `POST /api/v1/webhooks/marketplace/tiktok` | EPIC_11, EPIC_12 | stable | 200 | N/A | 400/422 | 401 | — | — | 409 | — | 500/503 |
| `POST /api/v1/media/upload-sessions` | EPIC_14, EPIC_16, EPIC_18 | stable | 201 | N/A | 400/422 | 401 | 403 | — | 409 | — | 500/503 |
| `POST /api/v1/media/upload-sessions/{uploadSessionId}/complete` | EPIC_14, EPIC_16, EPIC_18 | stable | 200 | N/A | 400/422 | 401 | 403 | 404 | — | — | 500/503 |
| `GET /api/v1/media/{fileId}` | EPIC_14, EPIC_16, EPIC_18 | stable | 200 | N/A | —/— | 401 | 403 | 404 | — | — | 500/503 |
| `GET /api/v1/media/{fileId}/view-url` | EPIC_14, EPIC_16, EPIC_18 | stable | 200 | N/A | —/— | 401 (private file, anonymous) | 403 | 404 | — | — | 500/503 |
| `GET /api/v1/media/{fileId}/download-url` | EPIC_14, EPIC_16, EPIC_18 | stable | 200 | N/A | —/— | 401 | 403 | 404 | — | — | 500/503 |
| `POST /api/v1/media/direct-upload` | EPIC_14 | stable | 201 | N/A | 400/422 | 401 | 403 | — | — | — | 500/503 |
| `DELETE /api/v1/media/{fileId}` | EPIC_14, EPIC_18 | stable | 200 | N/A | —/— | 401 | 403 | 404 | — | — | 500/503 |

## Draft and planned operations

These rows are proposals. Backend may refine them, but must record the decision and update the OpenAPI contract before frontend integration.

| Operation | Backlog | Lifecycle | Success | Empty | Invalid 400/422 | 401 | 403 | 404 | 409 | 429 | Server 500/503 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `GET /api/v1/orders/{orderId}/returns/eligibility` | EPIC_08 | draft | 200 | 200 (collection empty) | 400/422 | 401 | 403 | 404 | — | — | 500/503 |
| `GET /api/v1/returns` | EPIC_14 | draft | 200 | 200 (collection empty) | 400/422 | 401 | 403 | — | — | — | 500/503 |
| `POST /api/v1/returns/{returnId}/supplements` | EPIC_14 | draft | 201 / 200 replay | N/A | 400 | 401 | — | 404 | 409 | 429 | 500/503 |
| `GET /api/v1/support/tickets` | EPIC_16 | draft | 200 | 200 (collection empty) | 400/422 | 401 | 403 | — | — | — | 500/503 |
| `POST /api/v1/b2b/quote-requests/{requestId}/messages` | EPIC_18 | planned | 201 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `GET /api/v1/loyalty/transactions` | EPIC_17 | planned | 200 | 200 (collection empty) | 400/422 | 401 | 403 | — | — | — | 500/503 |
| `GET /api/v1/notifications` | EPIC_28 | planned | 200 | 200 (collection empty) | 400/422 | 401 | 403 | — | — | — | 500/503 |
| `PATCH /api/v1/notifications/{notificationId}/read` | EPIC_28 | planned | 200 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `GET /api/v1/notification-preferences` | EPIC_28 | planned | 200 | N/A | 400/422 | 401 | 403 | — | — | — | 500/503 |
| `PUT /api/v1/notification-preferences` | EPIC_28 | planned | 200 | N/A | 400/422 | 401 | 403 | — | 409 | — | 500/503 |
| `POST /api/v1/ai/shopping/conversations` | US-AI-01 | draft | 201 | N/A | 400/422 | 401 | 403 | — | — | 429 | 500/503 |
| `GET /api/v1/ai/shopping/conversations/{conversation_id}` | US-AI-01 | draft | 200 | N/A | —/— | 401 | 403 | 404 | — | 429 | 500/503 |
| `POST /api/v1/ai/shopping/conversations/{conversation_id}/messages` | US-AI-01 | draft | 200 SSE, verified cards and optional gift subtotal | clarification or no feasible combination, no cards | —/422 | 401 | 403 | 404 | — | 429 | 500/503 |
| `POST /api/v1/ai/shopping/feedback` | US-AI-01, US-AI-04 | draft | 200 | N/A | 400/422 | 401 | 403 | 404 | 409 | 429 | 500/503 |
| `GET /api/v1/ai/recommendations` | US-AI-04 | draft | 200 | 200 (items empty) | —/422 | 401 | 403 | — | — | 429 | 500/503 |
| `GET /api/v1/ai/consent` | US-AI-01 | draft | 200 | N/A | —/— | 401 | — | — | — | 429 | 500/503 |
| `PUT /api/v1/ai/consent` | US-AI-01 | draft | 200 | N/A | —/422 | 401 | — | — | — | 429 | 500/503 |

## Acceptance rules

1. Every list endpoint has both non-empty and empty contract tests.
2. Every protected endpoint has separate `401` and `403` tests.
3. Every detail endpoint returns `404` without leaking whether an out-of-scope resource exists.
4. Every mutation validates `400/422`, transition or revision conflict `409`, and retry behavior.
5. Every endpoint has controlled latency and `500/503` UI tests.
6. Error responses preserve `code` and `requestId`; clients do not branch on translated `message`.


## Loyalty and checkout

After authoritative completion, Order queues purchase points. The wallet displays only recorded ledger credits. Retry delivery without issuing a second credit. Pending cases, return windows and refund barriers prevent premature delivery.

Web and Mobile show the loyalty wallet entry only when the capability projection includes `LOYALTY_VIEW`. Active registered customers receive this capability. Pending profiles do not. Direct navigation requires the same capability. The customer proxy allows only GET of the current customer's wallet.

On order confirmation and details, show a single discount row when subtotal plus shipping exceeds the final amount. Never recompute the amount due from current catalog prices.

Customer-specific vouchers are excluded from public results. Guest and other
customers receive the existing unknown-code outcome at quote and reservation.

Delivered COD orders can show UNPAID before reconciliation and CONFIRMED after an exact match. Keep delivery status and return eligibility separate.

## F-53 guest checkout trust boundary (B-G0)

All guest feature flags default OFF. OIDC access-token renewal keeps the Customer identity and forwards the renewed credential through the configured commerce topology. Refresh-only cookies still count as Customer session material; failed renewal never falls back to a guest. Customer login presence takes precedence over any guest cookie, including invalid/expired login sessions. Guest fixed capabilities cover cart, checkout and exact own-order reads only; account/profile/history, employee and payment writes retain customer/employee authorization. Payment grants cover exact-order payment reads only and never use guest-session validation. No fallback after either validator rejects a token.

| Operation | Success / loading | Empty | Errors | Authentication / authorization |
| --- | --- | --- | --- | --- |
| `POST /api/v1/guest-sessions` | 201 / disable duplicate action | No session for plain page views or an empty cart read | 400 input overrides, 429 quota, 503 persistence | Anonymous; 403 when issuance flag off |
| `DELETE /api/v1/guest-sessions/current` | 204 / revoke pending | N/A | 503 | 401 invalid session; 403 wrong principal |
| `POST /api/v1/orders/{order_id}/guest-payment-access` | 201 / mint pending | N/A | 400 key, 404 ownership, 409 replay, 503 | Active owning guest session only |
| `DELETE /api/v1/orders/{order_id}/guest-payment-access` | 204 / revoke pending | N/A | 400 key, 404 ownership, 503 | Active owning guest session only |

AUTH-11..16 must pass before enabling cart/COD. Customer step-up and cross-customer isolation remain mandatory. The rc.2 pick, deployment, Kong restart after recreation, live COD/SePay/merge proofs require Muse audit and Bao approval; local checks alone are not release acceptance.


## F-53 guest cart and COD (B-G1)

Guest cart mutations require `GUEST_CART_MUTATION_ENABLED` plus the storefront guest gate; disabled mutations return 403 before lazy issuance. Mutations are limited to 60/session/minute (429). Customer account surfaces keep their existing authorization.

Guest COD quote/accept requires `GUEST_COD_CHECKOUT_ENABLED`, uses an inline address and does not fetch Profile. Loading disables duplicate submission, empty cart stays 200, stale revision is 409, invalid/unserviceable address is 422, and dependency failure is 503. A transaction serializes admission on the session and limits unpaid pending orders plus in-flight checkout to 3; the fourth returns 429 `GUEST_PENDING_ORDER_LIMIT` without creating an operation. Idempotent replay remains available at quota. Guest checkout shows the authoritative order code and phone-OTP tracking guidance. Cross-session order reads return 404; account history and cancellation remain customer-only for session guests.

The simulator validates province/ward pairs against the canonical administrative dataset shared with profile-service; there is no hardcoded pair. Real Catalog COD retains the `dev` default collection policy `cod-collection-1.0`; `ORDER_COD_POLICY_REFERENCE` optionally overrides it, and malformed values return 422 `COD_NOT_AVAILABLE`. Guest COD still requires its independent feature flag. The server snapshots the final collect amount. `CONFIRMED_COD` remains `UNPAID`, with no payment deadline or bank receiver; Finance settlement remains required for completion. `PROOF-COD-01` remains a live post-audit acceptance requirement.


## F-53 guest VietQR (B-G2)

`GUEST_VIETQR_CHECKOUT_ENABLED` is independent of COD. The Web lazily exchanges the active guest session for an exact-order payment read grant, stores it in an httpOnly cookie scoped to that order's payment BFF routes, and forwards only the grant on polling. The session token cannot read payment; another order's grant returns 401. Any present invalid Customer credential returns an error without switching to the guest grant.

| Operation | Success/loading | Failure/auth |
| --- | --- | --- |
| Web `POST /api/payments/orders/{orderId}/guest-access` | 204 / disable duplicate action; token never exposed | 400 input, 401 missing/invalid credential, 403 flag/principal, 404 ownership, 409 replay, 503 dependency |
| `GET /api/v1/orders/{order_id}/payment` | 200 / unpaid actor cancellation shows CANCELLED, timeout shows EXPIRED. Open reconciliation takes precedence over both. Stop polling at zero and hide QR and countdown when payment is unavailable. | 401 grant, 403 principal, 404 owner, 503 dependency |
| `GET /api/v1/orders/{order_id}/payment-instructions` | 200 / display QR only while payable | 401 grant, 403 principal, 404 owner, 409 expired, 503 dependency |

On a transient payment status read failure, hide stale instructions and retry the read after 5, 10, 20 and 40 seconds. A successful read resumes the server polling interval. Leave manual retry available after exhaustion. Never retry checkout or switch identity on a polling failure.

SePay verification remains HMAC-SHA256 over timestamp + raw payload (five-minute window), durable deduplicated observation, canonical API row verification and exactly-once allocation/finalization. An observation alone cannot settle. Late money stays in reconciliation and cannot auto-fulfil. `PROOF-VQR-01` requires the separately approved live transfer and duplicate replay; local TEST statements do not satisfy that live proof.


## F-53 cart merge after login/registration (B-G3)

Catalog adapter compatibility: legacy `SKU_NOT_AVAILABLE` and gRPC
`CATALOG_ITEM_UNAVAILABLE` business errors (422) trigger bounded individual SKU
checks. Only unavailable lines are dropped, using stable reason
`SKU_NOT_AVAILABLE`; valid lines retain fresh prices. Provider outages, malformed
responses, input/price errors abort the merge, preserve the source session/cart,
and permit an idempotent retry. They must never become dropped-SKU outcomes.

| Operation | Success/loading/empty | Errors/auth |
| --- | --- | --- |
| `POST /api/v1/cart` | 200 persisted outcome; one Customer revision; empty source allowed | 400 body/key, 401 invalid/expired/revoked source, 403 Customer/flag, 409 key/source conflict, 503 Catalog/store; all changes rollback together |
| `GET /api/v1/cart?merge_key=...` | 200 original persisted merge result even after source revocation | 400 key, 401 Customer session, 403 wrong principal, 404 another Customer/key, 503 store |
| Web `POST /api/cart/merge` | 200 merged result and clear guest cookie; 204 when no guest cookie or rollout off | Login stays successful on merge error; preserve source cookie and show retry in cart |

The source credential stays in an httpOnly cookie and is sent to Order in a dedicated body field through the existing authenticated Customer proxy. A stable server-derived merge key makes retries/tabs idempotent. Outcomes show merged / adjusted / dropped with per-SKU reasons. Failure never breaks the login session. Converted carts use SQL authority and the same scope locks for mutation and checkout cleanup; flag-off cannot restore stale Redis carts. `PROOF-MERGE-01` still requires the audited live login flow and DB ledger evidence.
## Registered customer Ticket MVP (live)

The separate Care Return surface is documented below; it does not change Ticket routes.

- Web `/api/support/tickets` maps to Identity `/api/v1/care-api/tickets`; cookie OIDC and identity-bff are supported. Identity rechecks active CUSTOMER and derives X-User-ID server-side. No guest identity, arbitrary user headers, order data, URLs or attachment metadata are trusted.
- Customer pages: `/support/tickets`, `/support/request`, `/support/tickets/{ticketId}`. Loading disables writes; empty queue is 200 with data=[]; opaque cursor selects the next page. Create/reply preserve idempotency keys after ambiguous errors; successful writes are not retried when a subsequent read fails.
- Optional order_id is verified through Order's private ownership provider using Identity principal_id, not Profile customer_id. Foreign/missing references fail identically; provider outage remains 503.
- Upload: same-owner TICKET_ATTACHMENT session → direct object-store PUT (no cookies) → complete actual-byte size/MIME/SHA-256 verification into a durably registered isolated candidate → scan that exact key → atomically publish reference/readiness/scan result → file_ids on create/reply. Only READY/CLEAN files attach. Retry/concurrent complete returns the committed winner; failures never expose the source/candidate as READY. Access URLs are short-lived and owner-scoped; staff access is separately ticket-bound and audited. Tracked abandoned candidates and staging uploads use retryable cleanup tombstones. Existing completed files are preserved without automatic re-verification; production still forbids the noop scanner.
- Errors: 401 login; 403 known but non-customer/inactive/origin denied; 404 unknown/foreign resource; 409 closed ticket or idempotency conflict; 429 bounded retry; 502/503 preserve draft and retry key. No email/push, CSAT, guest proof, reassignment, returns or refunds are implied.
- Customer reply resumes WAITING_CUSTOMER automatically; a RESOLVED Ticket reopens only within the configured seven-day window, otherwise 409/new Ticket. Updates, SLA, revision, history, audit and outbox are atomic and replay-safe. First-response SLA and breach history never reset.

## Native Care Return customer relay (default off)

Private Order hold proof read: `GET /api/v1/internal/returns/{caseId}/hold-revisions/{revision}`
is not a Web route. Default off, dedicated service credential, 200/no-store exact
revision, 401 invalid credential, 404 disabled/unknown revision, 503 dependency
failure. No customer/staff token fallback. This adds no public close/complete UI.
Rejected Return cases retain their barrier while explicit closure/appeal is pending.

Internal Order dependency (not a customer route):
`GET /api/v1/internal/orders/{orderId}/care-return-context` is default off and
requires a dedicated service credential. 200 is a no-store backend snapshot;
401 is an invalid/missing credential, 404 is disabled/missing/invalid order,
409 is business ineligibility, and 503 is missing/unverified dependency data.
Care masks foreign ownership as 404, enforces the version/D2C/delivery/48-hour
window, and never treats a dependency error as permission to synthesize context.
This does not add a create button or change current Web loading/empty/auth states.

- UI: `/care/returns` and `/care/returns/{caseId}`. Legacy `/after-sales/{caseId}`
  and `/api/returns` remain unchanged and are NOT fallback sources for Care cases.
- Web `/api/care-returns/*` -> Identity `/api/v1/care-returns-api/*` -> native Care.
  Both OIDC and identity-bff use the existing login mechanism. Identity rechecks
  active CUSTOMER + issuer/subject/principal UUID in its database; browser identity,
  permission and internal-token headers are never relayed. No new IAM seed is needed.
- Gates default off: Web `CARE_RETURNS_ENABLED`; Identity
  `IDENTITY_CARE_API_ENABLED` and `IDENTITY_CARE_RETURNS_ENABLED`. Disabled pages/API
  return 404. The existing Care upstream URL/token/private-HTTP setting is reused.
- List/detail: loading state, bounded page navigation, zero-total empty state,
  owned DTOs only; 401 login, 403 inactive/non-customer, 404 foreign/unknown,
  429 rate limit, 502/503 dependency errors. Failed reload clears stale case data.
- Supplements: only NEEDS_INFORMATION shows the form; expected_revision is bound
  to the displayed case, drafts/keys persist on ambiguous failure, same-key replay
  is 200, first append is 201, stale/version/key conflicts are 409. Refresh case
  before editing after conflict. No quantities, money, URLs or bank details in input.
- Evidence: image-only UI subset (JPEG/PNG/WebP <=10 MiB), direct upload without
  session credentials -> complete READY/CLEAN verification -> immutable fileIds;
  six files per case including existing evidence. Access URLs are short-lived,
  fetched only after ownership authorization, and never persisted in the form.
- Mutation boundary: trusted Origin, JSON <=64 KiB, 16-128 printable Idempotency-Key,
  exact path/query allowlists, <=1 MiB JSON responses, no redirects, no-store.
  UI blocks writes while loading/uploading/submitting; retry errors preserve draft.
- Creation, eligibility, staff decisions, inspections, refunds and Order integration
  are NOT enabled by these gates. Authenticated browser and real storage/CORS/
  scanner acceptance remain required before rollout.
# Private cancellation command (2026-12-03)

Order POST /api/v1/internal/orders/{orderID}/care-return-cancellations/{caseID}
is default off, uses a distinct command token and requires the exact header
Idempotency-Key: intake-release:{caseID}. Empty body only, no customer/proof fields
or queries. 200 is an exact case/Order cancellation acknowledgement; 400 malformed,
401 invalid credential, 404 disabled route, 409 binding/integrity conflict,
503 unavailable configuration/proof/storage. Missing proof/timeout never releases.
Care's durable worker treats only an exact versioned 200 receipt as CONFIRMED,
409 as REVIEW_REQUIRED and other/uncertain replies as bounded retryable. Browser
creation and customer cancellation remain unavailable; no customer UI is changed.

## CARE-RETURN-035: admitted native customer intake write

Private `POST /api/v1/returns/intakes` is independently default off via
`CARE_CUSTOMER_RETURN_CREATE_ENABLED`. It is not a public browser/Kong route and
has no Identity/Web write relay or customer form in this slice. Startup requires
Order admission, local intake history, staff OIDC, intake cancellation recovery
and cancellation proof gates; existing credential validation still applies.

- Success: 201 for a committed local case; 200 for the original case replay. Both
  return only contract version, case ID, order ID and persisted UTC creation time.
  A receipt is not a refund, release, pickup or stock confirmation.
- Loading/uncertain: retain the original command and key together. Timeout,
  dependency failure, lost commit acknowledgement or receipt reload failure may
  follow an Order admission or local commit. Only the identical command/key may
  be retried; never automatically replace a key, infer absence from history or
  create another intake after losing the original command/key. Staff recovery
  and product/browser envelope retention still require separate acceptance.
- Empty: no empty-create success. Explicit empty note/evidence array is allowed;
  at least one line is required. Read-history empty is not remote absence proof.
- Validation: closed six-field duplicate-free JSON, bounded 64 KiB body, exact
  positive int32 quantities, canonical nonzero UUIDs, no query or client financial
  fields; 400/413/415 before invoking the business write.
- Auth: absent/invalid private gateway identity is 401; ownership and media rules
  remain authoritative. All enabled-route responses are no-store. Never trust a
  browser-supplied customer ID or expose the trusted ingress credential.
- Error/conflict: 409 for altered original intent, business conflict, unready
  media or legacy replay without admission intent. No legacy creation fallback
  when the admission writer/durable repository is unavailable (503).
- Disabled: 404 when the native write flag is off; existing read preparation and
  history flags do not enable this mutation. Rate limits still return 429.

## Customer-facing references

During checkout, show the action in progress and preserve the operation identifier internally for retries. The confirmation heading describes the outcome without an order number. Distinguish pending payment, verification and cancellation from success. Keep the public order code in history, device lookup and the detail header with a copy action. Show the shipment reference once in tracking. Keep bank details, exact transfer content, expiry and support references when needed. Use links to related orders and cases in support and returns. Omit internal wallet, payment, revision and file identifiers from routine messages.

## Published editorial content (MS-10)

Contract: `docs/03_api_specs/customer-draft-planned.openapi.yaml`. Anonymous access; no customer token is required.

| Operation | Success / empty | Loading | Auth | Error |
|---|---|---|---|---|
| GET `/api/v1/articles` | 200 page with strong `ETag` and `Cache-Control: public, max-age=60, s-maxage=300`; empty page is `items: []`, `total: 0`; `If-None-Match` match is 304 | List skeleton; keep the previous page while loading the next | Anonymous/guest allowed | 400 bad pagination; 422 invalid filter; 500 |
| GET `/api/v1/articles/{slug}` | 200 published snapshot with body, SEO and media `file_id`s; ETag/304 | Detail skeleton | Anonymous/guest allowed | 400 malformed slug; 404 hidden or unknown; 500 |

A hide reaches a CDN after at most `s-maxage` (5 minutes) unless the gateway purges. Media entries carry immutable `file_id` values; the client resolves display URLs through the media service.

Campaign links may supply an optional signed campaign token to checkout acceptance.
An absent, expired or unverifiable token leaves the order unattributed. Checkout
status, payment and existing customer/guest authorization apply as usual.

### QA hậu mãi trên VPS

Trang HTML riêng `/hau-mai/` dùng dữ liệu QA và phiên thử nghiệm tách khỏi tài khoản cửa hàng. Không thêm API REST. Khách chỉ đọc đơn của mình, chọn số lượng và hình thức trả hàng hoặc chỉ hoàn tiền trong 48 giờ. Hồ sơ thiếu thông tin cho phép bổ sung. Đọc lại sau khi gửi và làm mới khi chờ nhân viên. Hiển thị riêng số tiền tối đa, số tiền duyệt, từ chối, chờ kho, tạm dừng và đã hoàn sau đối soát. Danh sách rỗng khi chưa có đơn. Phiên hết hạn yêu cầu đăng nhập lại, sai chủ đơn trả 404, hồ sơ thay đổi yêu cầu tải lại, lỗi phụ thuộc không suy diễn thành công.

Khách QA gửi yêu cầu trả hàng và hoàn tiền. Chỉ khi nhân viên duyệt ngoại lệ, khách mới thấy thông báo được miễn gửi trả hàng.

### Nghiệm thu tích hợp trên Web dev

Sau đăng nhập Keycloak, khách QA có hồ sơ ACTIVE và đúng chủ đơn, không mang quyền kho, được gửi yêu cầu tại /account/orders và /care/returns. Có thể chọn trả hàng hoàn tiền hoặc đổi cùng SKU theo số lượng đã mua trong hạn. Hồ sơ hiển thị bổ sung thông tin, từ chối, kiểm hàng, tạm giữ, số tiền được duyệt và kết quả xác minh, hoặc đóng gói, mã vận đơn đổi hàng và xác nhận đã nhận. Chờ xử lý thì tự cập nhật. Không có đơn thuộc phiên thì hiển thị danh sách trống. Phiên hoặc quyền không hợp lệ không cung cấp dữ liệu QA. Lỗi tải, thao tác cũ, lỗi dữ liệu hoặc mất kết nối yêu cầu tải lại. Giao diện dùng Server Actions, không thêm REST công khai.


## Hoàn tiền từ hồ sơ Care

Khách đăng nhập chỉ xem hồ sơ của mình. Tải danh sách và chi tiết, hiển thị rỗng khi không có hồ sơ. Tách trạng thái xét duyệt và hoàn tiền, chỉ báo đã hoàn khi SUCCEEDED. Lỗi tải cho phép thử lại, 401 đăng nhập, 403 thiếu quyền, 404 ẩn hồ sơ ngoài quyền sở hữu.

## Đổi hàng cùng SKU qua kho

Đơn VietQR có đúng một sản phẩm và một đơn vị được tính theo tiền hàng sau voucher, không gồm phí vận chuyển. Khi mở đổi cùng SKU, khách chọn trên dòng hàng gốc và xác nhận lại trước khi gửi. Đơn đổi cần thu hồi. Hiển thị chờ lấy hàng, chờ kho kiểm, cần đối chiếu hoặc đã kiểm đủ. Chưa xác nhận xuất kho thì không báo đã gửi hàng. Khi chưa bật, chỉ hiển thị trả hàng hoàn tiền.

## Bàn giao sản phẩm thay thế QA

Chủ đơn thấy QA_PACKED sau đóng gói, QA_DISPATCHED sau bàn giao và nút xác nhận. Chỉ khi chủ đơn xác nhận thành công mới hiển thị QA_RECEIVED và hoàn tất. Khách khác nhận 404. Khi chờ, khóa nút. Khi lỗi, tải lại để đối chiếu. 401 yêu cầu đăng nhập, 403 thiếu quyền, 409 sai bước hoặc xung đột khóa. Không thay đổi tồn bán được.

### Hoàn tất hồ sơ sau khi nhận hàng trả

Với hồ sơ RETURN_AND_REFUND yêu cầu trả hàng, chỉ hiển thị Hoàn tất khi Care trả COMPLETED. Sau khi Order xác minh khoản hoàn SUCCEEDED, Care đối chiếu quyết định, số tiền, mã tham chiếu và sự kiện kiểm nhận đã cho phép hoàn. Khi khớp, Care ghi lịch sử, tăng phiên bản hồ sơ và gửi sự kiện gỡ chặn riêng hồ sơ này cho Order. Trong thời gian đồng bộ, có thể thấy Đã hoàn tiền cùng trạng thái đang xử lý. Tải lại để kiểm tra. Không gửi lại lệnh hoàn tiền.

### Giới hạn lượt đọc tại Kong

Kong tách GET /api/v1/users/me khỏi hạn mức dùng chung, tối đa 300 lượt/phút/IP. Các yêu cầu tra cứu quyền khách hàng vẫn dùng hạn mức chung. Hạn mức áp dụng trên từng nút Kong. Khi gặp HTTP 429, chờ theo Retry-After trước khi tải lại. Không tự động gửi lại thao tác ghi.

## Xác minh dòng hàng cho đánh giá đã mua

Care dùng `listCareVerifiedReviewLines` nội bộ với danh tính từ phiên. Khách không gửi mã người mua. Hiển thị lựa chọn theo từng dòng đã giao, không nhân theo số lượng. Khi chưa xác minh xong, khóa gửi. Danh sách trống không cho phép tạo bài. Nếu Order lỗi, giữ bản nháp và cho thử lại. Đổi trả, hoàn tiền hoặc quá hạn 48 giờ không làm mất quyền đánh giá. Thao tác này chưa mở trực tiếp cho trình duyệt.

Khách ACTIVE nhận REVIEW_CREATE. Phiên hết hạn yêu cầu đăng nhập lại. Thiếu quyền trả 403, chưa xác minh được phiên hoặc dòng hàng trả 503.

## EPIC 15 · Đánh giá đã mua

- webReadVerifiedReviews — Public verified ratings. Unrated products have null average. AI topics reference public source reviews only.
- webReadReviewPhoto — Public only for listed products with a visible review and individually approved photo.
- webGetMyReviewLines — REVIEW_CREATE and original owner. Empty for ineligible orders.
- webPrepareReviewPhoto — REVIEW_CREATE. Private signed storage PUT for up to 10 MiB per photo. SHA-256 hex required.
- webSubmitVerifiedReview — REVIEW_CREATE. One review per verified delivered line. Text and photos are optional.
- webEditVerifiedReview — REVIEW_CREATE and review owner within 30 days. Editing does not restore hidden reviews.

Khóa nút khi gửi. Giữ nội dung và khóa yêu cầu khi thử lại lỗi mạng. Thành công tải lại dữ liệu. Rỗng hiện hướng dẫn. 401 đăng nhập lại, 403 ẩn thao tác, 409 tải lại phiên bản, 422 sửa nội dung, 503 cho thử lại.

### EPIC-15 · Review operations

- GET /api/reviews/ratings is public. Load product scores in one batch for the catalog page. Render a star and count only for current nonzero Kafka projections. During loading, on missing data or error, retain shopping and hide unavailable ratings. No login required.

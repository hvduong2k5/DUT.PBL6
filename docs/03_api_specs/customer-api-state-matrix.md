# Customer API State Matrix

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
| `POST /api/v1/returns` | EPIC_14 | stable | 201 | N/A | 400/422 | 401 | 403 | — | 409 | — | 500/503 |
| `GET /api/v1/returns/{return_id}` | EPIC_14 | stable | 200 | N/A | —/— | 401 | 403 | 404 | — | — | 500/503 |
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
| `POST /api/v1/returns/{returnId}/supplements` | EPIC_14 | draft | 201 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `GET /api/v1/support/tickets` | EPIC_16 | draft | 200 | 200 (collection empty) | 400/422 | 401 | 403 | — | — | — | 500/503 |
| `POST /api/v1/b2b/quote-requests/{requestId}/messages` | EPIC_18 | planned | 201 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `GET /api/v1/loyalty/transactions` | EPIC_17 | planned | 200 | 200 (collection empty) | 400/422 | 401 | 403 | — | — | — | 500/503 |
| `GET /api/v1/notifications` | EPIC_28 | planned | 200 | 200 (collection empty) | 400/422 | 401 | 403 | — | — | — | 500/503 |
| `PATCH /api/v1/notifications/{notificationId}/read` | EPIC_28 | planned | 200 | N/A | 400/422 | 401 | 403 | 404 | 409 | — | 500/503 |
| `GET /api/v1/notification-preferences` | EPIC_28 | planned | 200 | N/A | 400/422 | 401 | 403 | — | — | — | 500/503 |
| `PUT /api/v1/notification-preferences` | EPIC_28 | planned | 200 | N/A | 400/422 | 401 | 403 | — | 409 | — | 500/503 |
| `POST /api/v1/ai/shopping/conversations` | US-AI-01 | draft | 201 | N/A | 400/422 | 401 | 403 | — | — | 429 | 500/503 |
| `GET /api/v1/ai/shopping/conversations/{conversation_id}` | US-AI-01 | draft | 200 | N/A | —/— | 401 | 403 | 404 | — | 429 | 500/503 |
| `POST /api/v1/ai/shopping/conversations/{conversation_id}/messages` | US-AI-01 | draft | 200 SSE | N/A | —/422 | 401 | 403 | 404 | — | 429 | 500/503 |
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


Web and Mobile show the loyalty wallet entry only when the capability projection includes `LOYALTY_VIEW`. Direct navigation remains subject to the same capability check.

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
| `GET /api/v1/orders/{order_id}/payment` | 200 / display current state and bounded polling | 401 grant, 403 principal, 404 owner, 503 dependency |
| `GET /api/v1/orders/{order_id}/payment-instructions` | 200 / display QR only while payable | 401 grant, 403 principal, 404 owner, 409 expired, 503 dependency |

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

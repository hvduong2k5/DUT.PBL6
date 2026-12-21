# MS-04 Order Service (Go, connected TEST runtime)


> Container packaging: local `Dockerfile` consumes prebuilt Linux artifacts; `Dockerfile.coolify` builds independently from source. Shared test infrastructure and pinned tools are maintained in [infra](../../infra/docker/stacks/README.md).

## COD reconciliation and purchase points

### Staff workflow and automatic delivery

Apply Order migrations in order through 000022. Keep 000019 for Care refund
requests, then apply 000020 for COD settlements, 000021 for staff COD and
000022 for loyalty delivery. Before upgrading, compare `order_migrations`
with the schema. If a pre-merge database used 000019 for COD, stop and
reconcile it under a reviewed migration plan. Do not renumber ledger rows
or replay SQL over existing statements.

In Web, open `/admin/payments` and match
the delivered shipment, amount and statement line against carrier evidence.
The list requires PAYMENT_VIEW in Web and GLOBAL PAYMENT_RECONCILIATION_VIEW.
Recording a line also requires GLOBAL PAYMENT_CASE_RESOLVE and MFA within
15 minutes. A statement confirms collection only. It never initiates a
transfer. In sandbox only use FAKE shipments with a QA seal. After a timeout
reuse the same key and payload. On conflict reload the order and verify its
statement before taking further action.

To enable purchase rewards on new registered customer completions:

1. Configure a dedicated random `LOYALTY_EARN_TOKEN` of at least 32 characters
   in the private secret stores of Promotion and Order. Keep it separate from
   the gateway, redemption and refund credentials.
2. Set `PROMOTION_LOYALTY_TLS_ADDRESS` on Promotion to an internal listener
   such as `:18443`. It serves only the purchase earn POST using the certificate
   and key in `PROMOTION_GRPC_TLS_CERT_FILE` and `PROMOTION_GRPC_TLS_KEY_FILE`.
   Keep this port off the public gateway.
3. Set `ORDER_LOYALTY_ORIGIN` to the matching private HTTPS origin and
   `ORDER_LOYALTY_POLICY_VERSION` to the active Promotion policy. Set
   `ORDER_PROMOTION_CA_FILE` and `ORDER_PROMOTION_SERVER_NAME` for private PKI.
   Leave the origin unset to pause delivery. Completion decisions continue to
   enqueue atomically while paused. This never enables auto-completion.
4. Monitor pending rows in `order_loyalty_deliveries` by `attempts` and
   `available_at`. The worker leases one row per tick and retries failed
   deliveries after 30 seconds, doubling up to one hour. Investigate persistent
   failures against the pinned policy version and completion facts. Preserve
   entry IDs and statements during rollback. There is no historical backfill.

### Optional operator commands

These one-shot tools run separately from the default service images.

* Apply migration 20 before recording any simulated COD statement. Keep the
  new Order reader deployed once the first statement is committed. Older
  readers expect every COD projection to remain UNPAID. Back up Order before
  rollout and use a compatible reader for rollback.
* For sandbox exercises only, compare the FAKE carrier's delivered shipment
  and collection amount with the order first. Run
  `go run ./cmd/qa-cod ORDER_UUID CUSTOMER_UUID SHIPMENT_UUID STATEMENT_UUID VND`
  with the sandbox Order configuration. Reuse the same statement UUID on
  retries. This requires a QA seal, committed stock, matching shipment and
  total, and no active hold. It does not create a bank receipt or move funds.
* For a completed order run `go run ./cmd/loyalty-earn ORDER_UUID` with a
  read-only Order `DATABASE_URL`, `ORDER_LOYALTY_ORIGIN` (an HTTPS origin
  without a path, or HTTP on 127.0.0.1 for isolated tests),
  `PROMOTION_LOYALTY_ORDER_TOKEN` and `ORDER_LOYALTY_POLICY_VERSION`. Use
  the same policy version on retry. Provision the dedicated Order token on
  Promotion through its secret store. Keep the internal path private.
* Order requires the completion milestone, payment confirmation, committed
  stock and a clear return/refund state. Care intake expires after 48 hours.
  Connected Order currently schedules completion seven days after delivery.
  Both deadlines must have passed at the time of the completion decision.
  Leave auto-completion disabled until the authoritative completion checks
  are available. The command does not create or backdate a decision.
* The basis is subtotal minus merchandise discounts. Promotion applies its
  versioned rate and rounding policy. The order ID determines the replay key.
  Confirm the receipt and wallet balance after retrying a delivery.

## Care refund requests (default off)

Migration 000019 and private POST `/api/v1/internal/care/refund-requests` plus GET
`/api/v1/internal/care/refund-requests/{requestID}` let Care ask for a refund of an
approved return decision. Enable with `ORDER_CARE_REFUND_REQUESTS_ENABLED=true` and a
distinct >=32-character `ORDER_CARE_REFUND_TOKEN` (reuse of another Care token returns 503).
POST requires `Idempotency-Key` equal to `request_id`; the same id replays, a changed body or a
second request for one decision returns 409. A request moves no money and reserves no budget; it
must fit the order's single receipt after held refunds and live approvals.

FINANCE lists requests at `GET /api/v1/admin/payments/care-refund-requests` and creates the
approval with `POST .../care-refund-requests/{requestID}/approvals` (beneficiary and reason only;
receipt and amount come from the request). State is derived: `REQUESTED`, `APPROVAL_CREATED`,
`IN_PROGRESS`, `FULFILLED` (verified sent) or `CANCELLED`. A withdrawn approval reopens the request.
Care never executes or confirms a refund. See `docs/02_architecture/services/ms06_care_refund_design.md`.

## Gated Care return admission foundation

Migration 000017 and default-off private POST
`/api/v1/internal/orders/{orderID}/care-return-admissions` reserve a durable
completion barrier under the Order lock, using the same authenticated eligibility
checks as the context reader. Configure a distinct >=32-character
`ORDER_CARE_RETURN_ADMISSION_TOKEN`; leave `ORDER_CARE_RETURN_ADMISSIONS_ENABLED=false`
and auto-completion disabled. Exact customer/case/order/hash/key retries return the
same receipt. Pending admissions do not expire; verified Care proof confirms only
the matching case, and active cases OR pending admissions retain the barrier.
Only hashed retry keys and internal IDs/hashes are retained, not addresses or notes.

**Order-side foundation only:** Care Create is not wired yet. No automatic orphan
release, public creation UI, broker/browser acceptance or production readiness is
claimed. See the Care runbook before rollout; never clear the barrier manually.

## Gated Care return-context MVP

Case-scoped hold integration adds migration 000016 and the default-off
ORDER_CARE_RETURN_HOLDS_ENABLED consumer for care.return-holds.v1. It verifies
immutable Care revisions using a separate private credential, preserves replay
identity and computes has_active_case across ALL active cases. Unknown legacy
barriers require reconciliation. Three failures park encrypted replay material
without acknowledging the offset. ENABLE_AUTO_COMPLETE=true is rejected for this
feature until admission/finalization acceptance. This is not a refund authority,
public close action, complete DLQ operations workflow or full Return release.

`GET /api/v1/internal/orders/{orderId}/care-return-context` is private and default
off (`ORDER_CARE_RETURN_CONTEXT_ENABLED=false`). Use a dedicated >=32-byte
`ORDER_CARE_RETURN_TOKEN` matching Care `CARE_ORDER_INTERNAL_TOKEN`, never a JWT or
public client credential. Configure approved return destinations per warehouse in
`ORDER_CARE_RETURN_WAREHOUSES_JSON`; no address or parcel defaults are invented.

Supported scope: authenticated core D2C customer VIETQR, verified payment allocation
and delivery, within 48 hours, no discounts/holds/active cases/refunds/reconciliation.
The read uses a consistent authenticated core root and original encrypted,
hash-checked packing handoff. Merchandise-only unit ceilings exclude shipping.
Identity principal IDs are not Profile customer IDs. Care owns return quantities;
this endpoint neither reserves quantities nor executes refunds or changes Order.
Do not expose it through a public gateway or treat it as full Return acceptance.
Case events/holds, historical reconciliation and browser creation remain gated.

Contract: `docs/03_api_specs/customer-draft-planned.openapi.yaml`. Isolated provider
and optional live Care-consumer tests are documented in the Care operations runbook.

Ghép khách đăng nhập Identity/Keycloak: xem [IDENTITY_TEST.md](IDENTITY_TEST.md) để bật RS256/JWKS, cấu hình principal/customer mapping và chạy kiểm thử. Đây là lát cắt auth có thể bật riêng; chưa nghiệm thu các dependency nghiệp vụ còn lại.

Target `order-core-1` đã nối public Cart/Checkout, SQL snapshot/Intent, SePay allocation/finalization, lifecycle/recovery và Kafka. Bật riêng `ORDER_CORE_ENABLED=true` + `SEPAY_ENABLED=true` trong sandbox. Xem [cách chạy và nghiệm thu](CONNECTED_TEST.md), [ADR010](../../docs/02_architecture/adr/order-service/adr_010_connected_checkout_lifecycle_and_test_bridge.md) và [báo cáo09](../../docs/04_testing/order-service/09_connected_order_service.md). [SePay Sandbox acceptance10](../../docs/04_testing/order-service/10_sepay_sandbox_paid_acceptance.md) đã chứng minh Dashboard OMP → PAID/READY. Owning-service facades vẫn là TEST; chưa mở live. Compose mặc định bên dưới vẫn chạy legacy sandbox khi không bật cờ.

Async checkout operations, durable PostgreSQL sagas/idempotency/financial ledger, Redis Cart/quote, Kafka inbox/outbox; stateful dependencies and provider ledger in a separate PostgreSQL database. Public HTTP and registered Order/Inventory gRPC contracts are exercised by release gates.

## Start

From repository root, with Docker Desktop running:

```powershell
./infra/scripts/build-go-artifacts.ps1 -Service order-service
docker compose -f infra/docker/stacks/order-test.compose.yml up -d --build
```

API: `http://127.0.0.1:18004`; readiness `/readyz`; metrics `/metrics`. Simulator is `http://127.0.0.1:18104`; its controls require the synthetic internal token in `.env.example`. Order gRPC port 19004; Inventory gRPC port 19104. Compose uses dedicated databases/volumes and no fixed `container_name` that could replace Profile.

Only sandbox adapters are implemented. `APP_MODE=production` is refused. Existing Profile HTTP can be selected with `PROFILE_URL` and its own `PROFILE_INTERNAL_TOKEN`; the default stack uses the Profile simulator. No production provider/Identity/FEFO/OTP/loyalty integration is claimed.

Order 3.2 now has a [proposed wire contract](../../packages/contracts/order-3.2.md), [target OpenAPI](docs/contracts/order-service.openapi.yaml) and event schemas v3. Regenerated Go includes the added fields/stubs; application mappings and real provider capabilities remain pending. Sandbox regression uses the frozen [3.1 OpenAPI](docs/contracts/order-service.sandbox-3.1.openapi.yaml) and unchanged v2 events. Missing 3.2 proof must never be synthesized or silently downgraded by an adapter.

Static design-contract checks (no sandbox stack or external API calls):

```powershell
python -m pip install -r services/order-service/scripts/requirements-verification.txt
python packages/contracts/verify_order_design.py --compile-proto
```

## Run release gates

Target persistence foundation tests chỉ cần real PostgreSQL16 qua `ORDER_CORE_TEST_DATABASE`: `go test -race ./internal/persistence ./tests/persistence`. Test tự tạo/drop schema UUID, không dùng dữ liệu schema runtime. [Migration004](migrations/000004_core_foundation.up.sql) là expand có cohort fences; [PR2 evidence](../../docs/04_testing/order-service/05_persistence_foundation.md) phân biệt target SQL boundary với legacy full-stack regression. Target public routes/worker/publisher được bật có điều kiện theo [CONNECTED_TEST.md](CONNECTED_TEST.md); compose mặc định giữ cohort legacy.

```powershell
./services/order-service/scripts/test.ps1 -StartStack
```

This builds a pinned Go/protoc toolchain image and runs formatting/vet/race tests against isolated real infrastructure. Postman collections stay local and are ignored by Git; if the Order collection is available locally, the script also runs it without cloud event upload (Postman CLI required). Otherwise Postman is reported as NOT_RUN. Reports go to `docs/04_testing/order-service`.

Go-only gates:

```powershell
docker build --build-arg SERVICE_PATH=services/order-service -f infra/docker/go-tools.Dockerfile -t omamx/order-go-tools:local .
docker compose -f infra/docker/stacks/order-test.compose.yml run --rm tests
```

Go harnesses create/drop their own synthetic PostgreSQL schemas and use Redis DB1, not the running sandbox API's Cart DB0. Domain-only builds outside this environment show integration NOT_RUN; the release command sets required infrastructure variables.

Validate local OpenAPI, event payloads, current documentation links and protobuf drift:

```powershell
python -m pip install -r services/order-service/scripts/requirements-verification.txt
python services/order-service/scripts/verify-contracts.py
```

The contract checker can create and cancel a synthetic placement fixture when a fresh checkout has no sandbox Orders; it does not depend on the local Postman collection. Use `--fresh-fixture` to exercise this path explicitly.

Regenerate protobuf without touching Profile generated files:

```powershell
docker run --rm --mount 'type=bind,source=E:\DUT.K1N4\PBL,target=/workspace' omamx/order-go-tools:local sh scripts/generate-proto.sh
```

## API flow

**SePay implementation24/10/2026:** opt-in TEST adapter, canonical API ledger, finalization, Guest grants và manual controls được mô tả trong [SEPAY_TEST.md](SEPAY_TEST.md). Khi bật SePay, new legacy VIETQR checkout được chặn tới khi target executor/Inventory3.2 đạt gate. Các bước bên dưới vẫn mô tả default legacy sandbox; chúng không chứng minh SePay end-to-end đã nghiệm thu. [ADR009](../../docs/02_architecture/adr/order-service/adr_009_sepay_payment_runtime_and_capability_gates.md) ghi các quyết định và dependency còn thiếu.

1. Obtain a sandbox token through authenticated simulator `/test/token`, or a Guest session through Order `/api/v1/guest-sessions`.
2. Mutate owned Cart with revision; server issues encrypted quote via `/api/v1/checkout/quote`.
3. POST checkout with key returns 202 and `/api/v1/checkout-operations/{id}`. Same key/body replays; altered payload conflicts. Terminal response expiry returns 410 without key reuse.
4. Worker canonicalizes and reserves, then atomically creates Order. Query operation for the real Order ID.
5. Provider simulator can record money with callback disabled; statement reconciliation discovers it. Paid and ready facts wait for terminal prerequisites.
6. Order self-cancel, staff queue/hold, trusted source events, approved cancellation/refund and recovery use guarded commands. No arbitrary state PATCH.

Synthetic provider callbacks use timestamp-bound HMAC, a receiver reference and immutable receipt IDs. These are simulator contracts. Payment/refund HTTP timeout leaves UNKNOWN; provider query and stable operation keys resolve it.

## Data and operations

Forward migrations run under a database lock and version table. Destructive down migration is refused. Commercial snapshots and audit records have immutable triggers; application workflows never truncate ledgers or delete idempotency registry keys. PII input/snapshots use AES-GCM with an explicit 32-byte key. Backup/key rotation and production credentials require a separate rollout.

[Implementation details](../../docs/02_architecture/services/order-service/08_implementation_and_acceptance.md) · [Sandbox REST](docs/contracts/order-service.sandbox-3.1.openapi.yaml) · [Dependency contracts](docs/contracts/order-sandbox-dependencies.openapi.yaml) · [Verification](../../docs/04_testing/order-service/03_implementation_verification.md).

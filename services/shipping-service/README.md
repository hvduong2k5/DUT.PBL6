# MS-12 Shipping Service

Shipping Service owns Shipment, waybill and tracking data. The MVP foundation includes PostgreSQL persistence, a transactional outbox, Kafka publication, HTTP and gRPC APIs, and a deterministic fake carrier. A feature-gated GHN staging adapter supports quote preview, order creation and authenticated status callbacks without exposing GHN-specific payloads to Order Service.

## PR handoff and INTERNAL acceptance fixes (2026-11-30)

- Both Order handoffs now use the immutable snapshot's `ward_name` and
  `province_name`: the persisted Order-owned CreateShipment request and the
  Shipping-owned GetShippingSnapshot response. Neither sends national codes as
  carrier names. Request mapping has a regression test; the connected snapshot
  fixture also asserts names rather than codes. Old snapshots and already-pinned
  handoff requests are not rewritten by this change.
- INTERNAL handover requires acceptance of the current assignment's exact driver
  and version. The PostgreSQL save transaction takes the same shipment row lock
  used by assignment/acceptance before checking the receipt; that lock remains
  held through the state, revision and outbox commit. Missing assignment or stale/
  absent acceptance returns HTTP 409 `CONFLICT`, without a handover event or
  revision advance. The same action key can retry after acceptance. Existing
  idempotency binding/replay behavior and GHN/FAKE lifecycle remain unchanged.
- PostgreSQL regressions cover unassigned/unaccepted handover, stale acceptance
  after reassignment, replay/recovery, a deterministic reassignment between the
  service read and repository save, and concurrent handover/reassignment.
  This is local regression evidence, not a new CI/deployment acceptance result;
  INTERNAL remains disabled by default.

## Run locally

```powershell
Set-Location services/shipping-service
$env:SHIPPING_ENV = "local"
$env:SHIPPING_INTERNAL_TOKEN = "shipping-local-development-secret"
$env:SHIPPING_FAKE_WEBHOOK_SECRET = "fake-carrier-webhook-secret"
docker compose up --build
```

Health endpoints:

- `GET /health/live`
- `GET /health/ready`

The gRPC API listens on `localhost:9012` and requires `authorization: Bearer <SHIPPING_INTERNAL_TOKEN>` metadata.
For production, set `SHIPPING_ENV=production` and provide a TLS certificate and key through
`SHIPPING_GRPC_TLS_CERT_FILE` and `SHIPPING_GRPC_TLS_KEY_FILE`. This matches the Order client,
which verifies Shipping's TLS certificate using its configured CA and server name. The local
Compose profile is explicitly insecure for local development only.

Shipping registers both gRPC v1 and v2 on the same listener by default; set
`SHIPPING_V2_ENABLED=false` only for a deployment that has not migrated its callers to v2.
The v2 API persists bound quotes with their canonical request hash, immutable expiry and
monotonic quote version. It also serves exact, proof-bearing shipment revisions created after
the revision migration; older rows are deliberately not backfilled from current state. The
event cohort is pinned on each Shipment: legacy callers publish only `shipping.events.v1`, while
gRPC v2 and Packing v2 shipments publish proof-bearing events to `shipping.events.v2`. Runtime
rollout remains gated until owning-service and consumer acceptance is complete.

The employee read-only admin endpoints require an Identity-issued RS256 JWT in
`Authorization: Bearer <token>`. Shipping validates the issuer, audience, signature, expiry,
employee principal type and `SHIPMENT_VIEW#GLOBAL` grant. The current Shipping read model has
no warehouse ownership field, so warehouse- or department-scoped grants are not treated as
global access. Configure `SHIPPING_OIDC_ISSUER` and `SHIPPING_OIDC_AUDIENCE` (default
`omama-api`); `SHIPPING_OIDC_JWKS_URL` is optional and defaults to the Keycloak realm JWKS URL.

Service-to-service HTTP/gRPC operations continue to use the separate `SHIPPING_INTERNAL_TOKEN`.
Webhook authentication remains provider-specific; an internal token is not accepted as employee
authentication on the admin routes.

## Implemented endpoints

The existing provider contract is documented in [`shipping-service.openapi.yaml`](../../docs/03_api_specs/shipping-service.openapi.yaml). Gateway/auth rollout is tracked in the shared [`admin-stable.openapi.yaml`](../../docs/03_api_specs/admin-stable.openapi.yaml) and [`admin-api-state-matrix.md`](../../docs/03_api_specs/admin-api-state-matrix.md). Only admin shipment reads and the GHN callback are registered at Kong; internal commands, order tracking and the fake callback are not public. Errors include `requestId` and the matching `X-Request-Id` response header.

- `POST /api/v1/internal/shipping/quotes`
- `POST /api/v1/internal/shipments`
- `POST /api/v1/internal/return-shipments` (Care only after employee case approval)
- `GET /api/v1/internal/return-shipments/{returnShipmentID}`
- `POST /api/v1/internal/shipments/{shipmentID}/cancel`
- `POST /api/v1/internal/shipments/{shipmentID}/label-url`
- `POST /api/v1/internal/shipments/{shipmentID}/handover`
- `GET /api/v1/admin/shipping/shipments`
- `GET /api/v1/admin/shipping/shipments/{shipmentID}`
- `GET/POST /api/v2/admin/shipping/shipments/{shipmentID}/assignment` (separate opt-in flag)
- `GET /api/v2/admin/shipping/shipments/{shipmentID}/assignment/history` (separate opt-in flag)
- `GET /api/v1/orders/{orderID}/tracking`
- `POST /api/v1/webhooks/logistics/fake`
- `POST /api/v1/webhooks/logistics/ghn` (only active when GHN is configured)

The fake webhook requires `X-Shipping-Signature: sha256=<hex hmac>` calculated from the exact request body and `SHIPPING_FAKE_WEBHOOK_SECRET`.

### Customer return pickup (MVP)

Care approves or rejects a return case; Shipping does not make that decision. After approval,
Care can create a separate return-shipment through the internal endpoint using a stable
`Idempotency-Key`. The customer address is the pickup, the warehouse is the destination, COD is
always zero, and the shop pays the carrier fee. This MVP deliberately supports the deterministic
`FAKE` carrier only; GHN return pickup is unsupported until its mapping and sandbox behavior are
implemented and verified. Any future carrier adapter must honor the stable idempotency key or
reconcile by a stable client reference before retrying a create. Return records and outbox events are separate from outbound delivery
shipments, and their events use `shipping.return.events.v1` (partition key `return_shipment_id`).
Shipping does not approve Care cases, issue refunds, or change Order state. Return event
consumers remain pending integration acceptance.
## Company delivery implementation plan

Company fleet delivery is a separate `INTERNAL` carrier, not a rename of `FAKE` and not an
operator override for GHN shipments. Implementation proceeds in separately tested tasks:

1. **Implemented foundation:** opt-in provider, configured flat rate/estimated transit time,
   stable shipment references, existing create/cancel/idempotency lifecycle and independent tests.
2. **Implemented storage/application foundation:** persistent driver assignment, immutable
   assignment/reassignment audit, actor-scoped idempotency and concurrency guards. Opt-in REST
   assignment endpoints now validate signed dispatcher permissions and live Identity state.
3. **Implemented opt-in backend:** driver JWT permission and assignee-bound acceptance/progress,
   manual reasons, atomic shipment/tracking/revision/outbox writes and retry protection.
   Verified photo evidence, live Identity provisioning and end-to-end consumer acceptance remain pending.
4. **Opt-in Web adapter implemented:** company list/detail/accept/progress at
   `/api/admin/shipping/company/shipments`; enable Web `SHIPPING_COMPANY_BFF_ENABLED=true`
   and configure `IDENTITY_UPSTREAM_URL` for session mode, or server-only
   `SHIPPING_COMPANY_UPSTREAM_URL` to the HTTPS Shipping origin for OIDC direct mode.
   UI `/admin/work/delivery` uses SHIPMENT_EXECUTE and real provider data when enabled.
   Default remains off; legacy 4030 routes are unchanged. Identity-bff forwards OMAMA_SESSION
   to Identity shipping-api relay, which resolves/refreshes and forwards the stored JWT.
   Enable IDENTITY_SHIPPING_API_ENABLED and configure IDENTITY_SHIPPING_API_URL origin;
   HTTPS preferred, trusted-network HTTP only with explicit insecure opt-in. OIDC direct
   mode remains available. Gateway route registration and browser/live acceptance remain pending.
5. **Pending:** company-delivery return workflow, integration with Order/Care, then joint Coolify
   acceptance for GHN and INTERNAL. A returned outbound parcel and a Care-approved new pickup
   remain distinct resources/workflows; neither directly executes a refund.

Keep `SHIPPING_INTERNAL_DELIVERY_ENABLED=false` until workbench acceptance. When explicitly
testing the foundation, set `SHIPPING_INTERNAL_DELIVERY_FEE_VND` (0..1,000,000,000) and
`SHIPPING_INTERNAL_DELIVERY_ETA` (positive Go duration, at most 720h). No tariff is silently
selected. The example 25,000 VND / 24h is a development example, not an approved production rate.
The provider accepts `STANDARD`, creates `INT-<shipment UUID>` tracking codes, and does not
invent a driver, pickup confirmation, proof, printable URL or delivered state. Nonzero COD is
rejected until collection/reconciliation policy is implemented. No public INTERNAL webhook is
accepted. Existing GHN/fake behavior and their credentials are unchanged.

Assignment APIs enforce `SHIPMENT_ASSIGN#GLOBAL` for dispatch. `SHIPMENT_EXECUTE#GLOBAL`
is required for driver acceptance/progress, separate from existing shipment read permission.
Driver action authorization must also match the stored assignee; a GLOBAL action grant alone
does not permit manipulating another driver's shipment. Identity V24 seeds these permissions;
live IAM sync and driver workbench acceptance remain required. Start with prepaid/no-COD delivery; require reason for failure and
an approved immutable proof reference before declaring proof-bearing delivery complete.

Assignment storage uses `internal_deliveries` for current state and
`internal_delivery_assignment_events` for append-only snapshots (migration 000010). Initial
assignment expects version 0; reassignment requires the current assignment version and a reason.
Only prepaid INTERNAL shipments in CREATED/READY_FOR_HANDOVER can be assigned; the same driver
with a new key is rejected as a no-op, and reassignment after handover is not yet supported.
The repository locks the shipment row and commits assignment plus audit in one transaction.
The assignment version is distinct from the shipment proof revision: assigning a driver does
not invent a tracking event, change shipment status or publish an Order lifecycle event.
Exact retries return their original snapshot even after a later reassignment; changed payloads
or reuse against another shipment conflict. Actor IDs come from the verified employee principal,
never a client-supplied override; the opt-in API checks live Identity actor and driver eligibility.
Stored UUIDs alone do not prove that a driver is an active employee.

Run the real PostgreSQL assignment suite with `SHIPPING_TEST_DATABASE_URL` pointing to a test
database and `go test -race ./internal/repository/postgres -run TestPostgresInternalDeliveryAssignments`.
It creates/drops its own random schema and verifies migration replay, concurrent assignment,
immutable retries, carrier/status/COD restrictions and transaction rollback on injected failure.

### Internal driver progress

Driver discovery is available at GET `/api/v2/admin/shipping/workbench/shipments` and
`.../{shipmentID}` with the same opt-in flag, SHIPMENT_EXECUTE#GLOBAL and live employee gate.
PostgreSQL enforces JWT-user ownership before returning data. List summaries contain no
recipient PII; detail returns recipient/parcel only to the current assignee. The response
includes `assignment_version`, `accepted` and shipment `revision` for action forms. Unknown,
unowned and non-INTERNAL detail all return 404. Actor/driver query overrides are rejected.
Lists support limit 1..100 (default 50), offset 0..10000, deterministic assignment ordering,
empty arrays/zero totals and consistent snapshot totals. Terminal assignments remain listed.
These v2 provider reads are not yet mapped by the legacy v1 Web BFF or registered at Kong.

POST `/api/v2/admin/shipping/shipments/{shipmentID}/progress` shares the opt-in assignment
flag and requires SHIPMENT_EXECUTE#GLOBAL plus live ACTIVE EMPLOYEE validation. Payload:
`{ "assignment_version": 1, "expected_revision": 4, "status": "IN_TRANSIT", "reason": "Started route" }`.
Idempotency-Key is required; actor comes only from JWT. Under a shipment lock, the current
driver and accepted current assignment are checked, then the shipment revision is compared.
Warehouse handover must already exist. Stages are HANDED_OVER → IN_TRANSIT → OUT_FOR_DELIVERY
→ DELIVERED/DELIVERY_FAILED; failed deliveries may retry OUT_FOR_DELIVERY or RETURNING → RETURNED.
No skips, repeated new actions or terminal rewrites. Acceptance/reassignment cannot bypass this.

Migration 000012 stores immutable actor/action receipts. Status, tracking, receipt, applicable
exact-revision proof and existing versioned event outbox commit in one transaction. The existing
Kafka worker publishes these events; no new Order protocol is introduced. Order's adapter uses
created/handed-over/delivered/delivery-failed v2 proofs; intermediate/return events keep their
existing semantics and do not imply automatic refund or Care return-pickup completion.
Reason is a private manual attestation, not verified photo evidence; settlement_verified remains
false. GHN/FAKE cannot use these employee actions. No new Kong route/UI is enabled yet.

### Driver acceptance foundation

Migration 000011 persists acceptance against an immutable assignment version. Only the
assigned driver can accept before handover; stale versions and duplicate new actions are
rejected. Exact retries return the original receipt even after reassignment or handover.
Reassignment requires a new acceptance: old receipts never authorize a new assignment.
Acceptance does not change shipment status/revision or publish a delivery event to Order.
POST `/api/v2/admin/shipping/shipments/{shipmentID}/accept` is enabled by the same opt-in
assignment flag. It requires SHIPMENT_EXECUTE#GLOBAL plus resource ownership checked under
the database lock, an ACTIVE EMPLOYEE validated via Identity `/api/v1/users/me`, an
Idempotency-Key and JSON `{ "expected_version": 1 }`. Actor/driver overrides are rejected.
USER_VIEW is not required for the driver's self-service action. GLOBAL is the token scope,
not an ownership bypass; SHIPMENT_ASSIGN/SHIPMENT_VIEW alone cannot accept a delivery.
Identity V24 plus IAM resync must provision SHIPMENT_EXECUTE before rollout. Opt-in driver
UI exists, but Kong routes and live deployment acceptance remain pending. PostgreSQL tests cover
ownership, versioning, replay, reassignment and handover boundaries.

### Dispatcher assignment API

Enable `SHIPPING_INTERNAL_ASSIGNMENTS_ENABLED=true` only with internal delivery enabled and
`SHIPPING_IDENTITY_BASE_URL` set to the Identity origin. HTTPS is required except loopback HTTP
in local mode. The flag defaults to false and assignment routes are not registered at Kong yet.
The opt-in dispatcher UI is `/admin/shipping/dispatch` (linked from management when enabled).
It loads current assignment/history by shipment UUID and accepts an Identity principal UUID
plus reason for assign/reassign. It uses the existing cookie/bearer BFF and Identity relay;
no employee name or eligibility is fabricated. There is no dedicated driver directory yet.
Current 404 alone is not treated as an initial assignment: history must succeed first.
409 requires reload; network retries preserve key/payload. Legacy management remains intact.

Assignment GET/current/history require `SHIPMENT_ASSIGN#GLOBAL`. POST additionally requires
`USER_VIEW#GLOBAL`, because the existing Identity provider protects `GET /api/v1/admin/users/{id}`
with USER_VIEW. Shipping forwards the verified caller's bearer, not a shared token or actor
header. Each request validates ACTIVE EMPLOYEE state and matching user_id/sub at `/api/v1/users/me`.
POST also checks the target's current ACTIVE EMPLOYEE state through that admin detail endpoint.
No fresh Identity permission list replaces signed JWT grants. Directory timeout, malformed data,
principal mismatch or redirect fails closed with 503; ineligible target is 422; insufficient
directory access or inactive actor is 403. Exact retries still require current eligibility.
POST body is `{driver_id, expected_version, reason}` plus a 16..128 printable ASCII
`Idempotency-Key`; unknown fields such as actor_id are rejected. History returns `{items: [],
total: 0}` when empty. Actor/driver UUIDs are Identity principal IDs, not Keycloak subjects.

Identity provisioning of SHIPMENT_ASSIGN, affected role assignments and real JWT acceptance
remain rollout work. No Identity migration, frontend code or permission bypass is introduced by
this task. The HTTP/PostgreSQL suite verifies signed RS256 tokens against a test JWKS and an
explicit HTTP fixture matching Identity's existing DTOs; it is not a live Identity deployment test.

## GHN staging adapter

GHN remains disabled by default. Configure sandbox credentials locally or through deployment
secrets, never in source control:

```powershell
$env:SHIPPING_GHN_ENABLED = "true"
$env:SHIPPING_GHN_BASE_URL = "https://dev-online-gateway.ghn.vn"
$env:SHIPPING_GHN_TOKEN = "<staging-token>"
$env:SHIPPING_GHN_SHOP_ID = "<shop-id>"
$env:SHIPPING_GHN_WEBHOOK_SECRET = "<random-secret>"
```

Quote requests use GHN's non-mutating order preview endpoint so the internal address contract
can remain provider-neutral. Shipment creation uses the immutable internal `shipment_id` as
GHN `client_order_code`. The returned print label is stored as the stable reference
`GHN:<tracking_code>`; an expiring print URL must be generated only when requested.

Pickup uses the registered address of `SHIPPING_GHN_SHOP_ID`. The legacy
`SHIPPING_GHN_FROM_DISTRICT_ID` / `SHIPPING_GHN_FROM_WARD_CODE` values are ignored
and no longer required; do not invent dummy pickup IDs. Update the shop in GHN if
the pickup location changes. Preview and create explicitly send
`is_new_to_address=true` for two-tier recipients (no district), or `false` for
legacy three-tier recipients with an explicit district. Order resolves canonical
province/ward names from its shared administrative dataset before calculating
fees and committing snapshots; codes remain separate, never used as names.
Existing immutable snapshots are not rewritten by this fix: historical
code-as-name orders require reconciliation/re-quotation before live shipment.

Before enabling GHN, compare the national province/ward names against GHN's v3
catalogue using real credentials. Matching a national code does not establish
the GHN ID or guarantee identical names. Keep GHN and internal delivery disabled
until their respective acceptance checks pass. See the release checkpoint below.
If creation times out or returns a retryable provider error, Shipping performs one bounded
lookup through GHN `detail-by-client-code`. A matching order is recovered instead of creating
another carrier order; a definitive provider `4xx` is never retried or reconciled. Because the
detail response omits `total_fee`, recovery refreshes it with a non-mutating preview and falls
back to the checkout quote if that preview is temporarily unavailable.

Cancel a shipment through `POST /api/v1/internal/shipments/{shipmentID}/cancel` with internal
authentication and a provider-neutral `reason_code`: `PICKUP_DELAY`, `OUT_OF_STOCK`,
`RECIPIENT_CHANGED_MIND`, or `OTHER`. Cancellation is allowed only before carrier handover.
GHN timeout and retryable failures are reconciled through order detail; Shipping never sends a
blind second cancellation request.

Generate a short-lived print URL through
`POST /api/v1/internal/shipments/{shipmentID}/label-url` with body `{"format":"A5"}`.
Supported formats are `A5`, `80X80`, and `52X70`. Shipping stores only the stable
`label_reference`; provider print tokens and URLs are returned to the authenticated caller and
are never persisted. The returned `expires_at` includes a safety margin before GHN's token expiry.

Configure the GHN Developer Portal only after the public endpoint is reachable. Add the custom
header `X-GHN-Webhook-Secret` with the same value as `SHIPPING_GHN_WEBHOOK_SECRET`. A missing
local shipment returns `503` so GHN retries a callback that raced the shipment transaction;
invalid secrets and malformed provider payloads are rejected with non-retryable `4xx` responses.

## Order and Fulfillment integration

By default, Order owns the packing-to-shipment handoff. It consumes the proof-bearing Fulfillment packing
event, verifies the exact Fulfillment revisions, persists a durable handoff, and calls Shipping's
gRPC v2 `CreateShipment`; Order also consumes `shipping.events.v2` and verifies exact Shipping
revisions. In this default mode, leave `SHIPPING_ORDER_GRPC_ENDPOINT` unset so Shipping does not
also consume Fulfillment events or call Order's `GetShippingSnapshot`. Shipping v2 is enabled
by default for the Order integration; configure the same service
credential on both sides: Order's `ORDER_SHIPPING_TOKEN_FILE` must
contain the value configured as Shipping's `SHIPPING_INTERNAL_TOKEN` (minimum 32 characters).
Outside explicit sandbox loopback, Order verifies Shipping's gRPC TLS certificate using its
configured CA and server name, so Shipping production deployments must configure its gRPC
certificate and key.

The merged F-41 integration also supports an opt-in Shipping-owned handoff. To use it, set
`ORDER_SHIPPING_OWNS_PACKING_HANDOFF=true` on Order (which disables Order's shipment-create
worker and enables its authenticated `GetShippingSnapshot` RPC). Configure
`SHIPPING_ORDER_GRPC_ENDPOINT`, `SHIPPING_ORDER_INTERNAL_TOKEN` (matching
`ORDER_SHIPPING_CALLER_TOKEN`), `SHIPPING_ORDER_CA_FILE` and `SHIPPING_ORDER_SERVER_NAME` on
Shipping. Set `SHIPPING_PACKING_V2_ENABLED=true` to additionally consume proof-bearing
`fulfillment.events.v2`; the legacy `fulfillment.events.v1` consumer is also registered.
Never run both handoff owners for the same deployment or publish a package to both packing
topics. The consumer retains the provider-neutral snapshot and package idempotency checks;
outbound shipment creation, employee JWT reads and Care return pickups share the same
Shipping implementation in either mode. TLS is required by configuration for packing v2.

## Local verification

### Gateway and owning-service deployment

1. Create the local shared network once: `docker network create omamx-network` (skip if it exists).
2. Start Shipping with `docker compose -f docker-compose.yml -f docker-compose.gateway.yml up -d --build`.
   Only the application joins the external network under DNS `shipping-service`; the database and
   Kafka remain on the private Compose network. For Coolify set `SHIPPING_GATEWAY_NETWORK=coolify`.
   A production application still needs `SHIPPING_ENV=production` and mounted gRPC TLS files;
   the local stack is not a production secret/TLS provisioning mechanism.
3. Load `services/api-gateway/config/kong.yml` into the gateway. The public admin provider routes
   are `GET /api/v2/admin/shipping/shipments` and `GET /api/v2/admin/shipping/shipments/{id}`;
   Kong preserves their full path; Shipping serves authenticated v2 aliases of its provider reads.
   The legacy camelCase v1 UI contract is
   not replaced by these snake_case provider routes. The public callback is
   `POST /api/v1/webhooks/logistics/ghn`. The DB-less local gateway mounts
   it; the DB-backed production gateway requires the deployment owner to apply it to Kong's DB.
   Committing YAML does not update an already-running gateway. Admin reads forward the employee
   bearer unchanged; GHN must supply `X-GHN-Webhook-Secret`. Kong never injects an internal token.
4. Deploy Identity V22 (FINANCE, PR #163) before Shipping V23/V24, then sync affected principals using the existing IAM sync-permissions endpoint
   (`forceRelogin=false`), then refresh JWTs. Required grant is `SHIPMENT_VIEW#GLOBAL` and audience
   `omama-api`. The updated dev chain also occupies V25/V26 with payment seeds; Promotion
   must coordinate a currently unused version, not assume V25 remains free. Inspect
   `flyway_schema_history` on the target before deployment: an existing database already
   above V24 without V23/V24 needs a separately reviewed additive forward migration, not
   `outOfOrder=true` or Flyway repair. The V23 header correction in this PR changes its
   checksum: if an earlier V23 was applied, stop and reconcile the exact artifact/history
   with the deployment owner rather than modifying applied migrations. Existing JWTs are
   not changed by a SQL migration.
5. Keep one packing-handoff owner as described above. With Order-owned handoff, configure
   Order's Shipping endpoint/CA/token, shared Kafka broker and `shipping.events.v2`. With F-41
   Shipping-owned handoff, additionally configure the dedicated snapshot credential and Order's
   ownership flag. Fulfillment remains the packing-proof producer in both modes.
6. Care's approved-return caller is implemented on its own branch, not present in this checkout.
   It calls the private `POST /api/v1/internal/return-shipments`, sends the Shipping service token
   and a stable `Idempotency-Key`; it does not call Kong or trigger a refund through Shipping.

The legacy Web admin Shipping BFF still targets port 4030 and expects camelCase UI projections plus
session credentials. Shipping returns its snake_case provider read model and verifies a JWT.
Do not point that BFF at this service without an explicit authentication/projection adapter;
the legacy management screen is not connected by these provider read routes. The separate
company-driver and dispatcher screens are implemented behind `SHIPPING_COMPANY_BFF_ENABLED`
and use the Identity session relay (or direct OIDC mode), not port 4030.
Customer checkout and tracking continue through Order, not an unprotected Shipping endpoint.

### Merge review and rc.2 acceptance gates

Merge is not deployment acceptance. Keep internal delivery and assignments disabled until
their own acceptance window. Do not reuse development secrets or infer runtime configuration
from the defaults below.

- Identity/Shipping must use the same **actual deployed realm issuer**. Set
  `SHIPPING_OIDC_ISSUER` explicitly from that realm's discovery document, match `iss` exactly,
  and configure reachable `SHIPPING_OIDC_JWKS_URL` if needed. Keep audience `omama-api` only
  when it is actually present in freshly issued staff tokens. The example host is not a
  verified live realm. Never log tokens or bypass signature/audience checks to get a smoke pass.
- Set `SHIPPING_ENV=production`; mount the gRPC certificate/key read-only at the paths in
  `SHIPPING_GRPC_TLS_CERT_FILE`/`SHIPPING_GRPC_TLS_KEY_FILE`. The certificate SAN must match
  Order's configured Shipping server name and chain to its pinned CA. The local Compose
  file passes paths but does not mount certificates for you. Provision mounts in Coolify.
- Set a unique `SHIPPING_INTERNAL_TOKEN` of at least 32 characters; provision the identical
  value through Order's `ORDER_SHIPPING_TOKEN_FILE`. Pin `SHIPPING_V2_ENABLED=true` explicitly
  in live configuration; do not depend on the changed code default.
- For the company screens, configure Identity's `IDENTITY_SHIPPING_API_ENABLED=true` and
  `IDENTITY_SHIPPING_API_URL` to the Shipping origin without an API suffix. Prefer HTTPS;
  `IDENTITY_SHIPPING_API_ALLOW_INSECURE_HTTP=true` is an explicit trusted-network exception,
  not permission to publish plain HTTP externally. Set `SHIPPING_IDENTITY_BASE_URL` for live
  employee checks and verify mutual network reachability without exposing private APIs.
- After V23/V24, invoke `POST /api/v1/admin/iam/principals/{principalId}/sync-permissions?forceRelogin=false`
  as an authorized IAM operator for affected ADMIN holders, then refresh/login. Verify
  `SHIPMENT_VIEW#GLOBAL`, `SHIPMENT_ASSIGN#GLOBAL`, `SHIPMENT_EXECUTE#GLOBAL` as appropriate;
  assigning a driver additionally requires `USER_VIEW#GLOBAL`. Role names alone are insufficient.
- Apply the two named Kong services/routes (`shipping-admin-service`,
  `shipping-ghn-webhook-service`) from `services/api-gateway/config/kong.yml` through the
  deployment owner's controlled DB-backed Admin API process. Preserve unrelated live routes;
  do not upload a whole declarative file destructively. Validate list/detail employee reads
  and GHN secret authentication through the public HTTPS host. Company mutation routes
  remain private, reached by Identity, not newly exposed by these two Kong routes.
- Re-run **F-41** using the deployment's single handoff owner: real Order -> real Fulfillment
  packing proof -> Shipping create -> durable outbox -> Order exact proof consumption.
  Record order/package/shipment IDs, revisions and event IDs; retry the same packing handoff
  and confirm no duplicate shipment. CI/local fakes are not GHN deployment evidence.
- In a separate controlled INTERNAL acceptance window, configure fee/ETA and enable
  `SHIPPING_INTERNAL_DELIVERY_ENABLED`, `SHIPPING_INTERNAL_ASSIGNMENTS_ENABLED` and Web's
  `SHIPPING_COMPANY_BFF_ENABLED`. Assign -> accept -> warehouse handover -> driver progress
  -> delivered/failed-return with real employee sessions. Verify Order receives each supported
  event/proof, another driver cannot act, and retries do not duplicate transitions. Disable
  the flags again if acceptance fails; never force state with SQL.
- GHN deployment smoke separately covers quote/create/label/cancel and the fixed HTTPS
  callback plus secret. Real picked/delivering/delivered/failed/returned callbacks still
  require GHN support; INTERNAL progress tests do not certify GHN lifecycle callbacks.

The `Shipping integration gates` workflow runs regression guards, race/unit tests, real
PostgreSQL transport/outbox tests and Kong config validation. Locally run
`python scripts/verify-shipping-integration.py` with the MVP requirements installed.
Set `SHIPPING_TEST_DATABASE_URL` to a **disposable/test** PostgreSQL database to enable the
isolated-schema gRPC/HTTP persistence test. It uses a FAKE carrier and verifies persisted outbox
rows, not live Kafka delivery or real Order/Care processes. Full Web/Identity/Order/Fulfillment/
Shipping acceptance remains in `scripts/test-web-identity.py --fulfillment`; GHN production
acceptance and deployed employee token checks remain deployment checks. The live staging
verification below is separate from CI's deterministic fake-carrier acceptance.

### Live GHN staging verification (2026-11-20)

Verified against `https://dev-online-gateway.ghn.vn` using local Shipping, PostgreSQL and Kafka,
with a temporary HTTPS tunnel restricted to the exact GHN callback path. No production order
or real customer was used; the successful test order had zero COD and was cancelled afterwards.

- Token/shop lookup succeeded; the configured shop was active and its pickup district/ward
  matched local configuration. Preview through Shipping returned a fee of 53,900 VND for a
  500 g test parcel.
- Shipment creation returned 201. Replaying the same create key returned the same shipment
  and carrier tracking code; PostgreSQL contained exactly one row for that test order.
- A5 print-token generation returned a short-lived staging URL; fetching its page returned
  200 with non-empty HTML. Neither the print token nor its URL is recorded here.
- GHN itself delivered the create callback through the tunnel; Shipping persisted an applied
  `ready_to_pick` event and advanced to `READY_FOR_HANDOVER`.
- Cancellation through Shipping returned 200. Replaying its action key did not increase the
  revision. GHN order detail independently confirmed `cancel`; GHN's actual cancellation
  callback was also persisted. Replaying the cancellation event identity returned 200 /
  `DUPLICATE`, with one event row and no revision increase.
- Created/status-changed outbox rows were marked published to the local Kafka v1 topic. This
  carrier smoke test used synthetic order/package identifiers, not Fulfillment proof; it is
  not evidence of a live GHN-to-Order v2 consumer run. The full internal v2 path is covered by
  the separate fake-carrier acceptance workflow.
- Missing/incorrect webhook secrets returned 401; a correct secret with invalid payload
  returned 400. The temporary tunnel returned 404 for admin and internal command paths.

One earlier create attempt failed because GHN's staging warehouse-routing service timed out
(`WAREHOUSE_NOT_FOUND`). A client-reference lookup confirmed no order existed for that attempt
before a separate test case was created successfully. This is not proof of automatic recovery
from every ambiguous provider failure. A cancelled order was found by carrier order code even
when its client-reference lookup returned not found; use authoritative carrier detail when
investigating cancellation.

Still outside this staging smoke test: physical pickup/delivery/failure/return transitions,
live GHN plus the full Order/Fulfillment stack, production gateway/TLS/secrets deployment, and
GHN customer-return pickup (the return MVP remains FAKE-only). A temporary tunnel URL is not a
deployment endpoint: disable the staging portal callback after the tunnel is stopped, or replace
it with the deployed callback URL before resuming tests. Never commit webhook/API secrets.

```powershell
go mod download
go test ./...
go vet ./...
go build ./cmd/server
```

### Review and release checkpoint (2026-11-30)

- Dev was merged from `origin/dev` at `0504700093198aa95fa00c633cf8632d3d3daf1c`.
  The authoritative [Dev Gate run](https://github.com/hvduong2k5/DUT.PBL6/actions/runs/46149028624)
  failed in `Web identity + fixture (guest checkout) / web-identity`, step
  `Real Web, Identity, Order, Inventory, Fulfillment video and Shipping`.
  Public log download returned 403. Do not claim the gate is repaired without
  the failure log, a fix and a green run at the intended candidate SHA. Do not
  bypass `cd-deploy-v2.yml` or confuse local tests with deployment authorization.

  Follow-up: the supplied job log identifies `mvp_guest_checks.merge_after_login`
  failing with 422 `CATALOG_ITEM_UNAVAILABLE`. Order's guest merge recognized only
  the legacy `SKU_NOT_AVAILABLE` code, so the real Catalog gRPC adapter prevented
  the intended per-SKU fallback. The local fix recognizes both explicit 422
  business codes at batch and individual-item boundaries, keeps the stable
  dropped-line reason `SKU_NOT_AVAILABLE`, and still aborts atomically on provider
  outages/input/price/integrity errors. A regression reproduced the failure before
  the fix; PostgreSQL/Redis tests cover fresh prices, rollback, retry, replay and
  source revocation with the gRPC adapter and a test peer. Full Web/Identity/
  Catalog/Fulfillment/Shipping acceptance and a new authoritative Dev Gate run
  remain required; no CI success or deployment is asserted by this local fix.
- Preview/create address flags and Order canonical snapshot/quote names have
  regression coverage. Unit tests do not establish real GHN catalogue parity.
  [GHN create documentation](https://developer.ghn.vn/en/docs/order/create) defines
  the explicit address-model flag and shop-default pickup address.
- Read-only catalogue comparison from the repository root, with real credentials
  supplied through environment variables (never command-line tokens):

  ```powershell
  python scripts/check-ghn-addresses.py --province-code 46
  # Omit --province-code to audit every national province/ward.
  python scripts/test-ghn-addresses.py
  ```

  The audit reads only the official GHN v3 province/ward catalogues and never
  creates a waybill. Exit 0 means exact names for the selected scope only;
  exit 1 means missing/ambiguous/alias-only names need reconciliation; exit 2
  means configuration/provider failure. Alias matching remains REVIEW_REQUIRED,
  not evidence that preview accepts that national name. GHN IDs and national
  codes are distinct; ward matching is always inside the matched province.
  Obtain actual preview/create acceptance before enabling GHN, even after a
  successful metadata audit.

  Live read-only staging audit on 2026-11-30 authenticated successfully using
  local environment credentials (not recorded here). It checked all 34 national
  provinces and 3,321 wards. All province names matched a GHN alias, but differed
  from its canonical short name. Ward results: 3,290 EXACT, 3 REVIEW_REQUIRED,
  28 MISSING under the audit's strict name/alias matching. MISSING is not proof
  of lack of service coverage; spelling, catalogue state and routing need review.
  Hue's 40 ward names were all EXACT; its province matched the alias for `Huế`.

  Non-creating staging preview probes did not pass: `Phường Phú Xuân` returned
  `RECEIVE_WARD_IS_INVALID` with both the national and GHN province names;
  `Phường Thuận Hóa` returned the same code using GHN catalogue names. A
  `Phường Tân Định` / `Hồ Chí Minh` probe returned `TO_ADDRESS_CONFLICT`.
  These synthetic-address probes do not establish a root cause: confirm actual
  street/ward consistency and GHN catalogue-to-routing resolution before enabling
  delivery. No create/cancel API was called, no waybill was created and no existing
  snapshot was modified. Production credentials, webhook delivery and live
  create/fulfillment acceptance remain unverified. Keep the rollout gate closed.

  Follow-up staging preview on 2026-11-30 with a user-confirmed full street address
  in `Phường Liên Chiểu`, `Thành phố Đà Nẵng` succeeded: HTTP/API 200, total fee
  20,900 VND for a 500 g / 20 x 15 x 10 cm parcel, and an empty `order_code`.
  The street address and credentials are not recorded here. The national ward
  code `20197` resolved to active GHN ward `1003812` in GHN province `1000003`.
  The request used the national province name `Thành phố Đà Nẵng`, the exact
  ward name, `is_new_to_address=true` and no district; GHN accepted the province
  alias for this case. This proves the earlier failed synthetic probes are not
  sufficient to declare all two-tier previews unsupported. It does not verify
  every catalogue difference, actual create/cancel, webhook delivery or Dev Gate.
- Live rollout still requires realm issuer/JWKS, service TLS and internal token,
  explicit Shipping v2 flag, Identity relay origin/enablement, ordered IAM seeds
  and PermissionSync, live Kong routes, F-41 smoke and company-driver acceptance.
  Internal delivery and GHN remain opt-in; no deployment or real orders were made
  for this review fix.

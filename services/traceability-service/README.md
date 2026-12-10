# Traceability Service MS-03

## Current Catalog and Media integration — 0.4.0

Follow Duong's plan and canonical providers from dev@ac5395c5 / PR #175.
Catalog uses GetTraceabilityBinding with product_id/sku_code and preserves version_fingerprint;
SKU-only bootstrap first calls GetProductVariant with an unspecified channel. CatalogAccess
still requires x-internal-token, so keep TRACEABILITY_CATALOG_TOKEN matching CATALOG_INTERNAL_TOKEN.
The earlier GetSkuBinding proposal has been removed. See the [current transport guide](../../docs/03_api_specs/traceability-workflow-grpc.md)
and [implementation report](../../docs/04_testing/traceability-service/10_catalog_media_alignment_2026-11-27.md).

With TRACEABILITY_MEDIA_ENABLED, OCOP evidence uses document:<Media file UUID>. Submit/publish
validate READY/purpose/MIME/size/SHA-256 through the canonical Media service. A publication
commits media_bind_jobs atomically; a leased worker binds files after commit with durable retries.
Apply migration000003 and regrant the restricted runtime role before starting the new binary.
Legacy frozen content/public hashes/QR are not rewritten. Existing OCOP Media files are PUBLIC_READ
under the provider policy; only upload scans approved for public access.

Catalog/Media support TLS by default and explicit private-network plaintext compatibility through
TRACEABILITY_*_GRPC_PLAINTEXT. They never fall back after a TLS error. Inventory/Identity and the
Order resolver keep their TLS requirements. Media defaults off until real provider acceptance;
Identity current-grants and Order consumers remain separate owner integration tasks.

Repository container rules now use direct Docker commands: scripts/dev.ps1 manages only containers
with its own codex.task label and loopback ports. It does not touch the existing scoped-test DB.
Dockerfile consumes build/traceability (Linux artifact); Dockerfile.coolify builds from source.
The test stage is `docker build --target test -t traceability-service-test .`; service-local Compose
files and Dockerfile.test are retired. Run `./scripts/dev.ps1 -Action Init` to migrate/grant the
sandbox without resetting data, then Start/Smoke/Tokens/Stop/Test/Race as needed. Integration is
configured by the infrastructure owner with .env.example and read-only CA/cert/key mounts; no
public peer RPC ports and no private signing key in the API image.


## Production configuration

Set `APP_MODE=production` on the server and on maintenance commands for the
same database. The runtime and migrator PostgreSQL URIs must use
`sslmode=verify-full` and trust the database certificate. Use the restricted
login for the server and the schema owner only for maintenance.

Production uses the live Identity, Catalog and Inventory adapters, with
HTTPS OIDC and TLS for each gRPC connection. If Media or the Order resolver
is enabled, their gRPC connections must also use TLS. Provision a TLS
endpoint, directly or through the environment's private TLS termination,
for a peer that currently exposes only plaintext. Keep the resolver private.
Check optional adapters with their real endpoints before enabling their flags.

When the outbox relay is enabled, configure `KAFKA_BROKERS` and
`TRACEABILITY_KAFKA_CA_FILE` for a TLS listener. If it authenticates clients
with certificates, mount both `TRACEABILITY_KAFKA_CERT_FILE` and
`TRACEABILITY_KAFKA_KEY_FILE`. Provision `traceability.events.v1` and verify
consumer support for the `production` event mode before enabling the relay.
With the relay disabled, events remain durable in the database.

## Shared-environment upgrade

Run the following sequence for the candidate SHA. Coordinate the window with
the owners of CD, PostgreSQL and Kong. Hold automatic redeploy of Traceability
and Web until the pre-deploy steps have passed. The CD Kong restart does not
reconcile routes stored in PostgreSQL.

1. Check the Identity Flyway history and upgrade to the candidate. The new
   seed is V37 and applies in order from V32 with Flyway's default settings.
   V33–V36 are reserved by Marketing PR #117, so roll out that migration range
   first if both PRs will be deployed. If Traceability lands first, move the
   still-unreleased Marketing seeds above the applied version before its
   rollout. V37 only defines scoped permissions. Provision the intended
   warehouse assignments separately and verify both an allowed and a denied
   account before enabling scoped workflows.
2. Back up Traceability PostgreSQL. Use the exact candidate
   `Dockerfile.coolify` image and the schema owner's DSN to apply versions
   000002 through 000004 as needed and refresh the service grants. Historical
   versions and checksums are preserved. The old server checks the exact
   schema version set, so drain or stop that revision during the cutover.
   Use the same mode in both one-shot jobs. Existing sandbox and integration
   databases keep their original mode. Initialize a dedicated database for
   production. Data transfer from a different mode requires a separate,
   reviewed data migration.

   ```sh
   docker run --rm --network "$DB_NETWORK" --env-file "$TRACE_MIGRATOR_ENV" \
     --entrypoint /usr/local/bin/traceability-migrate "$TRACE_RELEASE_IMAGE" \
     -runtime-role "$TRACE_RUNTIME_ROLE"
   docker run --rm --network "$DB_NETWORK" --env-file "$TRACE_RUNTIME_ENV" \
     --entrypoint /usr/local/bin/traceability-migrate "$TRACE_RELEASE_IMAGE" \
     -verify-runtime
   ```

   The two private environment files each provide `APP_MODE` and
   `DATABASE_URL`. The first uses the schema owner and the second uses the
   limited runtime login. A failed check stops the cutover. Apply warehouse
   backfill as required and use `-require-warehouse-writes` only after all
   writers are warehouse-aware. Before that policy is enabled, keep the scoped
   Traceability endpoints disabled.
3. Before deploying Web or enabling aliases, provision the candidate routes
   in Kong's database-backed configuration using the private Admin API or
   the gateway team's configuration tool. Use the names and settings in
   [kong.yml](../api-gateway/config/kong.yml). Update only the listed entities
   and preserve existing workbench and receipt routes.

   | Kong route | Service | Match |
   | --- | --- | --- |
   | `identity-traceability-bff` | `identity-service` | `/api/v1/admin/trace-api` |
   | `identity-inventory-workbench-bff` | `identity-service` | `~/api/v1/admin/inventory-api/workbench(/receipts)?$` |
   | `traceability-public-v2` | `traceability-public` | `/api/v2/trace` |
   | `traceability-staff-scoped-v2` | `traceability-staff` | `/api/v2/admin/trace/records`, `/api/v2/admin/trace/batches` |

   Verify each with `GET /routes/<name>` on the private Admin API and check
   the service, path, methods and strip-path settings. If an alias was
   provisioned under the shared `identity-bff-routes` entry in a pilot,
   reconcile it to its own named route without changing the other paths.
   Verify that private gRPC services remain off the public gateway.
4. Start the candidate Traceability service using only runtime credentials
   and check `/readyz`. Deploy the compatible peers with scoped flags off and
   smoke the existing Inventory workbench GET and an idempotent receipt POST.
   Probe both new Identity aliases through Kong with a scoped employee
   session before changing Web. Set
   `WAREHOUSE_SCOPED_INVENTORY_BFF_ENABLED=true` on Web only after those
   probes pass. Verify scoped receipt-to-QR and separately enable the
   Order resolver after testing its TLS and sealed-proof read.
5. If cutover fails, leave the Web switch off or turn it off to restore the
   existing Inventory route. Disable scoped feature switches while diagnosing.
   The old Traceability image cannot use the upgraded schema. A binary
   rollback requires the matching database restore and a plan to preserve any
   writes accepted after cutover.

## Documentation entry points

The project [Traceability workflow index](../../docs/03_api_specs/traceability-workflow-README.md)
owns the new batch-profile, warehouse-scoped staff, label printing and order-source
integration target (`0.4.0-draft`). Read the [architecture index](../../docs/02_architecture/services/traceability-service/README.md)
and [testing index](../../docs/04_testing/traceability-service/README.md) to distinguish
this target from the v1/P8 baseline described below. The target is authorized for
direct implementation; it is not a claim of implemented or verified capability.
Do not treat the historical sandbox/P8 results as acceptance of the new flow.

## Scoped backend checkpoint — 2026-11-26

The Traceability-owned v2 staff API, batch context/lookup, warehouse-bound
authorization and internal Order link resolver are implemented. The local
PostgreSQL/signed-HTTP verification scope, feature flags, migration sequence,
legacy backfill CLI and remaining peer/UI work are documented in the
[scoped backend report](../../docs/04_testing/traceability-service/08_scoped_backend_2026-11-26.md).
Both features default off; this checkpoint does not enable shared traffic or
promote the draft contracts to stable. The new client is generated from the
approved field-9 candidate until Inventory updates its canonical provider proto.

## gRPC transport checkpoint — 2026-11-27

Historical target0.3.0 used proposed TLS RPCs for Catalog binding, Identity current staff grants and
Order batch-link resolution. The unshipped internal REST resolver is removed.
Web/BFF/public/admin/customer REST and OIDC HTTPS remain unchanged. Read the
[gRPC guide](../../docs/03_api_specs/traceability-workflow-grpc.md) and
[report09 with current env, TLS mounts and owner handoff](../../docs/04_testing/traceability-service/09_grpc_transport_2026-11-27.md).
The transport/env instructions in report08 are historical.

## Existing baseline

Implementation in progress on `feat/traceability-service`. See the
[development plan](../../docs/02_architecture/services/traceability-service/02_development_plan.md).

Current checkpoint: **P8 integration adapters and Gateway routes implemented**.
See the [P8 implementation and verification report](../../docs/04_testing/traceability-service/06_p8_implementation_2026-11-13.md)
for configuration and acceptance status.

Start here: [reviewer runbook](../../docs/04_testing/traceability-service/02_reviewer_runbook.md).
From this directory, run `./scripts/dev.ps1 -Action Init`, then `-Action Start`
and `-Action Smoke`. Use `-Action Start -Relay` to enable real broker delivery.
Versioned migrations and an explicit migration CLI now exist, with real PostgreSQL
tests for database guards and runtime grants. Atomic command dedup and the
create/read/edit Draft repository now have real PostgreSQL tests. Domain checks
cover certificates, scope, expiry, evidence and source snapshot validation.
Sandbox identity, explicit source fixture, application permissions, list/create/
get/edit/new revision/submit/review/publish/suspend/archive routes and anonymous
public QR are wired. Business events are persisted atomically in outbox; the
optional broker relay and expiry worker are installed. `/readyz` checks schema/mode/checksum and effective runtime
role privileges; startup fails before listening if these or the verifier/source
files are missing. `/livez` indicates liveness. Integration mode requires its own
migrated database, OIDC discovery and explicit Catalog and Inventory credentials.
Signed HTTP/PostgreSQL, real isolated broker tests, Linux race tests and container
lifecycle smoke pass. The final R1 requirement/evidence audit is recorded in
`docs/04_testing/traceability-service/04_final_r1_audit.md`; R2 peer integration
is not complete. No production or full EPIC completion is claimed.

Requirements: Go 1.25 or later; PostgreSQL 16 and Docker for the subsequent real
database tests. Set variables from `.env.example` in your process environment;
the server does not implicitly load `.env` or assume a sandbox mode.

```powershell
go test ./...
go vet ./...
go build ./...
go run ./cmd/server
```

Without `TRACEABILITY_TEST_DATABASE_URL`, PostgreSQL tests explicitly skip; a green
default test command alone does not prove database behavior. The
server validates `APP_MODE`, `HTTP_ADDR`, `DATABASE_URL`, `PUBLIC_WEB_BASE_URL`
and bounded shutdown settings before opening a listener. Errors do not echo
database credentials. No test signing keys or real credentials are committed.

Compose starts only the isolated DB by default. Set `TRACEABILITY_DB_PASSWORD`
to a local secret and run `./scripts/dev.ps1 -Action Init`. The optional API profile
also requires `TRACEABILITY_RUNTIME_DATABASE_URL`; do not use the migrator role
for the API. Sandbox containers require explicit isolated-container configuration
and publish only on host loopback. No destructive reset is part of startup.

The sandbox API additionally requires `SANDBOX_JWT_PUBLIC_KEY_FILE` (one Ed25519
PKIX PUBLIC KEY PEM, `kid=sandbox-local`) and `SANDBOX_FIXTURE_FILE` (explicit
synthetic source JSON; example in `fixtures/batches.example.json`). The API never
receives a private signing key. `cmd/sandbox` provides init/tokens/smoke, preserves
existing credentials on reuse, and writes private local files under ignored
`.sandbox`. The Docker runner mounts only the public key and fixture read-only.

Sandbox tokens use EdDSA, issuer `urn:omama:traceability:sandbox`, audience
`traceability-service:sandbox`, UUID `sub`, integer `iat`/`exp`, lifetime <=15m,
and an explicit `permissions` array. Optional `nbf` must already be valid.
This issuer has no token revocation/introspection integration; it is only a test
identity, not the shared Identity Service contract. Client role/user headers are
ignored. Permissions use `traceability.*`; create/edit also require
`traceability.read_internal` because responses include profile history.
`traceability.read_evidence` independently controls evidence references on reads
and every command response, including replay. No ADMIN bypass exists.

Implemented routes: POST `/api/v1/admin/trace/records`, GET
`/api/v1/admin/trace/records/{id}`, PATCH
`/api/v1/admin/trace/records/{id}/revisions/{revision}`. Writes require JSON and
`X-Idempotency-Key`; PATCH replaces full Draft content and requires
`expected_version`. Create verifies Product/SKU/Batch against the explicit fixture;
unknown or mismatched sources do not silently fall back to another source.

Also implemented: GET the records collection with `page_size`/`cursor`, POST
`records/{id}/revisions` with `from_revision`, POST revision commands
`submit`/`approve`/`reject`/`publish`, POST profile `suspend`/`archive`, and
anonymous GET `/api/v1/trace/{qr_code}`. Every write requires expected_version
except create; approval/rejection/suspension/archive need a non-empty reason.
Withdrawing an existing working revision requires a reason and preserves all
source/withdrawn contributors. There is no restore operation.

Approve does not publish. Publish rechecks the source outside the DB transaction,
then rechecks version, certificate eligibility and source hash under the aggregate
lock. Public pointer, local audit and PENDING event commit together. New Drafts do
not alter the published snapshot. Public reads enforce expiry directly and return
404 before first publication, or a safe 410 reason after suspension/archive/expiry.
No provider is called during a scan. Public `verified_at` is the OCOP manual check;
`source_verified_at` is the frozen dependency snapshot check time, not a claim that
the external source was queried on every scan. Optional artisan/ATTP/video remain null.

Event topic `traceability.events.v1` and types remain a service-local draft pending
consumer agreement. Isolated broker delivery is verified; shared peer consumer
compatibility and Audit ingestion are not verified.

`OUTBOX_RELAY_ENABLED=false` is the sandbox default; events stay PENDING and
`traceability_relay_enabled` reports 0. Enabling it requires explicit `KAFKA_BROKERS`;
bad configuration fails startup, and broker failure never switches the relay off.
The dedicated Docker network uses `kafka:9092`; host-native broker clients use
`127.0.0.1:19093`. Start only this test broker with
`./scripts/dev.ps1 -Action Test`. Provision the topic with
`docker exec pbl6-traceability-kafka rpk topic create traceability.events.v1 --brokers 127.0.0.1:9092 -p 1 -r 1`
before enabling delivery (the writer does not auto-create topics).

Relay uses synchronous broker acknowledgement, one event per claim, a fresh
30-second lease token, bounded publish, retry from 1 second up to 1 minute, and
10 total attempts. A crashed last attempt becomes FAILED after lease expiry.
FAILED events block later events only for their own profile. Investigate metrics/
logs and reconcile consumer effects before an operator requeues a failed event;
there is no public retry endpoint or automatic bypass of failed predecessors.
Delivery is at least once: a broker ack followed by a crash before local Ack can
deliver the same event ID/payload twice. Consumers must dedup and compare versions;
version gaps are normal because not every administrative command emits an event.

`EXPIRY_WORKER_ENABLED=true` scans bounded pages every 30 seconds. Due certificate/
review_due observations, local audit and an eligibility event commit together,
with a unique cutoff key preventing duplicate observations. Root stays ACTIVE;
read-time guards keep protecting scans when the worker is late/disabled. The worker
uses a reserved local system actor, never a client-supplied identity.

`GET /metrics` exposes only numeric operational stats and fixed route templates:
request count/duration, relay delivery/error, outbox pending/failed/oldest age,
dependency result counts and expiry observations/errors. It is available on the
sandbox listener without a token; no evidence, raw path, actor or broker errors
are labels. Broker degradation is observed here without disabling public reads.

To run broker tests, set `TRACEABILITY_TEST_KAFKA_BROKERS=127.0.0.1:19093` and the
isolated PostgreSQL test DSN, then run `go test -count=1 -run TestKafka -v ./internal/infrastructure/postgres`.
These tests provision/use `traceability.events.v1` in the explicitly configured
test broker. Never point test settings at a shared peer or production broker.

Run migrations explicitly using the migrator DSN in `DATABASE_URL` and
`APP_MODE=sandbox`, `integration` or `production` for a database dedicated to that mode:

```powershell
go run ./cmd/migrate
```

An administrator must provision a separate unprivileged LOGIN role with a local
secret, no memberships, and no schema/table ownership. Then run
`go run ./cmd/migrate -runtime-role trace_runtime` to grant the required DML.
This command does not create roles or handle passwords. The API must use this
runtime role rather than the migrator. Follow the production connection policy above for the live database.

For database tests, set `TRACEABILITY_TEST_DATABASE_URL` to the isolated test
database's migrator DSN, then run `go test -count=1 ./migrations` or `go test ./...`.
The harness creates a random `trace_test_*` schema per test, uses only that schema
in search_path, and drops only its own schema afterward. The test role needs
CREATE ROLE to verify runtime privilege isolation. Never point the test DSN at a
peer or production database. Migration down is exposed only to the disposable
schema test helper; there is no destructive CLI command.

For aggregate coverage across application code exercised by integration tests,
run `go test -count=1 '-coverpkg=./...' '-coverprofile=coverage.out' ./...`, then
`go tool cover '-func=coverage.out'`. Without the test DSN this cannot verify the
database/HTTP scenarios.

See the [verification report](../../docs/04_testing/traceability-service/01_verification.md)
for actual checks and outstanding gates.

## Local cross-service workflow verification

See [the 2026-11-28 report](../../docs/04_testing/traceability-service/11_local_workflow_2026-11-28.md) for the real Inventory/Identity/Catalog/Media/Web flow, browser QR decoding and print checks, and the distinct scope of Order gRPC wire fixtures. `TRACEABILITY_OIDC_CA_FILE` optionally extends system trust with an explicit private CA; hostname/chain/issuer checks remain enabled.

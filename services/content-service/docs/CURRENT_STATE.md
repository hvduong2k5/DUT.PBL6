# Content Service handoff

Current task (2026-12-17): address the second PR #52 review round (head b9868816, blockers 1.1-1.8) after merging origin/dev.

Changed, all inside services/content-service:
- Admin boundary: RS256 staff-token verifier (`middleware/jwt.go`) wired in
  `cmd/server`, fail-closed when `CONTENT_JWT_ISSUER`/`CONTENT_JWT_PUBLIC_KEY` are
  unset. Authority comes only from signed `permission_grants` (GLOBAL scope);
  role names and ADMIN carry no authority. Non-staff valid tokens are 403.
  Per-action permissions `CONTENT_ARTICLE_{VIEW,CREATE,EDIT,SUBMIT,APPROVE,REJECT,PUBLISH,HIDE}`.
- Flat error envelope `{code,message,requestId,errors?}` everywhere; request ID in
  context; every invalid transition is 409 `INVALID_STATE`.
- `Idempotency-Key` is required for every admin POST (400 `MISSING_IDEMPOTENCY_KEY` when absent), stored in
  `idempotency_keys` (migration 000002); only 2xx/404/422 outcomes are replayed, retryable failures release the key.
- `restore` action (hide -> publish the same approved snapshot) and an append-only
  `audit_events` trail for create/edit/submit/approve/reject/publish/hide/restore.
- Repository only inserts new revisions and moves status with a compare-and-set;
  PUBLISHED status is immutable (trigger); unique violations map to 409.
- Public reads: `Cache-Control: public, max-age=60, s-maxage=300` + ETag/304;
  admin and errors `no-store`.
- Config for timeouts/pool/body size; panic recovery logs the stack.
- Migration runner (`cmd/migrate`, embedded SQL, `schema_migrations`, advisory lock),
  container entrypoint that migrates before start, `Dockerfile.coolify`.
- README/AGENTS.md updated; AGENTS.md no longer forbids contract updates.

Review items still open (need decisions or other owners):
state-machine naming with EPIC 20 (`PENDING`/`visible` vs `IN_REVIEW`/`HIDDEN`),
scheduled publish, preview, redirect/sitemap, archive/rollback, Product SEO,
Kafka/outbox, full SEO render, content metrics, admin history pagination,
idempotency-key retention job and JWKS rotation. This round adds the contract and
state-matrix updates, the IAM seed, the CI workflow, media `file_id`, required
idempotency keys, explicit `principal_type`, required `iat`, migration checksums,
append-only decisions and `published_at`.

VERIFICATION STATUS (Go 1.22.12 portable, Windows): go mod tidy (no further change),
go vet ./..., go build ./..., gofmt (ignoring CRLF) and go test -count=1 ./... PASS;
go test -race ./internal/... PASS. Unit and HTTP tests include real RS256 token
verification, error envelope, caching, idempotency and the hide/restore/audit flow.
POSTGRESQL VERIFIED (2026-11-21, portable PostgreSQL 16.4 on loopback, disposable
database): all 7 tests in ./tests/integration PASS with CONTENT_TEST_DATABASE_URL set
(migration up/down/up and constraints, adoption of a psql-created database, DB error
mapping, PostgreSQL idempotency store, editorial lifecycle with hide/restore/audit,
concurrent version and slug races, real HTTP). go test -count=1 ./... PASS. The
`cmd/migrate` CLI was run against a fresh database: `up` applied 1 and 2, a second `up`
applied none, `down` reverted only 000002.
NOT VERIFIED: the Docker images (`Dockerfile`, `Dockerfile.coolify`) were not built
because the Docker engine cannot start on this machine; run `docker build` for both
before merging.

Previous task (2026-10-12): publication restricted to approvers/admins by role
(superseded by per-permission grants above).

Earlier scope: standalone MS-10 editorial CMS; Docker daemon recovery and
container verification completed on 2026-10-11, with docs-only changes at that time.
Branch: feat/content-service. Base: origin/dev merged 2026-12-17 at 56b3a1b2.
Implementation checkpoint:
3337d3064c47677a5c494e6600932b972ed93d90, committed locally.
HEAD before the Docker verification documentation commit:
a981726bbba69576da2345962183f82a498d01e8. Use git log -1 for final HEAD.
Before resuming, verify HEAD and git status; preserve the untracked user archive.
No push or PR is authorized; no other existing branch/service was edited.

Completed: configuration/pool/lifecycle; SQL up/down; append-only content and
moderation decisions; versioned transactional CRUD/editorial actions; isolated
public snapshot reads; public/admin DTO REST endpoints; fail-closed injectable
auth; Docker/Compose; unit, HTTP and real PostgreSQL integration tests; README.
Intentionally modified area: services/content-service only.

Validation at implementation checkpoint: Go 1.22.12 in WSL;
go mod tidy, go fmt ./..., go test ./... PASSED with real PostgreSQL 16.15 on
loopback port 55410. Domain/config/usecase/HTTP packages passed, and four integration
tests passed (migration up/down/up, constraints, transactions, races, network HTTP).
Docker compose config --quiet PASSED. Initial Docker unavailability was resolved
in the follow-up below; Docker build/run now PASSED. go vet ./..., go build ./... and
go test -race -count=1 ./... PASSED, including real PostgreSQL tests. Vet/build/race
were rerun successfully after final list-query changes. Executable smoke on port
18010: /livez, /readyz, /healthz and empty public list returned 200; admin with a
forged X-User-Role returned 401; SIGINT logged graceful shutdown and exited 0.

Decisions: Profile-compatible dependency versions; test transitive
github.com/rogpeppe/go-internal pinned to v1.12.0 to retain Go 1.22 compatibility.
No automatic toolchain upgrades required. Editorial/public pointers separate;
SEO/media JSONB per immutable revision; permanent slug reservations; historical
URLs return 404 when a new slug is published. Admin production returns 401 until
real verified identity integration; this is an explicit security requirement.

List queries use one joined data query and one count query; list DTOs omit bodies,
detail DTOs include them. First compile exposed a Zerolog pointer-method call;
fixed before passing verification. No failing tests remain.

## Docker verification follow-up

Root cause: backend startup failed on stale AF_UNIX socket reparse points,
first Docker/run/dockerInference, then docker-secrets-engine/engine.sock, with
Windows error 1920 (file cannot be accessed by the system). With the failed backend
stopped, runtime directories containing only sockets were renamed to backups.
Both stale endpoints had to be absent together before restarting successfully.
No factory reset, image/volume deletion, WSL unregister or credential reset was used.
Preserved backups on this workstation:
- %LOCALAPPDATA%/Docker/run.backup-content-service-20261011
- %LOCALAPPDATA%/Docker/run.backup-content-service-20261011-retry
- %LOCALAPPDATA%/docker-secrets-engine.backup-content-service-20261011

Verified Docker Server 29.0.1 linux/amd64, desktop-linux context. Executed:
- docker compose --progress plain up --build -d --wait --wait-timeout 90: PASS.
- HTTP /livez, /readyz, /healthz, public list: 200; missing article: 404;
  admin request with forged identity headers: 401.
- Four public-schema tables present; API user app (uid 100), memory limit 128 MiB;
  DB memory limit 256 MiB. Observed idle use approximately 2.8/37.7 MiB respectively.
- Entire go test -p 2 -count=1 ./... suite: PASS in disposable golang:1.22.12-alpine
  container, source mounted read-only, GOTOOLCHAIN=local, GOMAXPROCS=2,
  CONTENT_TEST_DATABASE_URL targeting db:5432/content_db on pbl6-content_default.
  Includes migration up/down/up, constraints, transactions, races and HTTP integration
  against PostgreSQL 16.15 in the DB container. Test container removed after success.
- Stop only Compose DB: liveness 200; readiness/health 503; public API sanitized 500.
  Start DB: readiness returns 200. Restart API: graceful shutdown logged; healthy again.

Runtime left running for inspection: pbl6-content-api-1 and pbl6-content-db-1,
both healthy. HTTP http://localhost:8010; DB loopback port 15410;
volume pbl6-content_content_data. To stop this project while retaining its data,
run docker compose stop from this service directory.

Remaining blocker: external Auth/Gateway verification contract not supplied.
No Docker or core PostgreSQL/API implementation blocker remains.
Next: for deployed admin access, obtain Auth/Gateway
issuer/audience/verification and role-mapping contracts, implement a real Verifier,
then add signature/expiry/audience and role tests. Do not bypass fail-closed auth.
The core implementation and container verification are complete; external identity
integration remains OPEN. No push or PR.

## Second review round verification (2026-12-17)

- `go vet ./...`, `go build ./...` and `go test -race -count=1 ./...` PASS.
- PostgreSQL integration (local PostgreSQL 16, disposable random schema): all 8
  tests in `./tests/integration` PASS with `CONTENT_TEST_DATABASE_URL` set,
  including migration checksum-drift rejection, `published_at` persistence and
  append-only approval decisions.
- Redocly lint: `admin-draft-planned.openapi.yaml` and
  `customer-draft-planned.openapi.yaml` are valid.
- Docker images were not built on this machine (no Docker engine); the new
  `.github/workflows/content-service.yml` builds both Dockerfiles.

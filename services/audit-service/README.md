# Audit Service (MS-18)

Audit Plane for legal audit evidence. Events of type
`vn.omama.audit.record.v1` arrive on Kafka topic `audit.events.v1` and are
appended to `audit_db`, where an entity-level SHA-256 hash chain makes records
tamper-evident. The read API is internal only: it is never exposed to the
public, and when Kong routes it (internal `/api/v1/audit` path) PostgREST still
verifies the forwarded JWT itself.

## Layout

| Path | Purpose |
| --- | --- |
| `migrations/001_audit_schema.sql` | Schema, append-only tables, indexes, `append_event`, `integrity`. |
| `migrations/002_audit_roles.sql` | Least-privilege roles (psql variables for passwords). |
| `migrations/003_audit_anon_role.sql` | Zero-privilege PostgREST anonymous role. |
| `connector/audit-sink.yaml` | Redpanda Connect pipeline (Kafka -> `append_event`, DLQ fallback). |
| `postgrest/postgrest.env.example` | PostgREST environment for the read API. |
| `keycloak/audit-role-mapper.md` | Keycloak `pg_role=audit_reader` mapper steps. |
| `tests/audit-sql-tests.sql` | SQL-level regression tests. |
| `tests/make-test-jwt.mjs` | CI-only HS256 test JWT for the PostgREST E2E. |
| `demo/seed-demo.sql` | 12 demo events with intact hash chains (re-runnable). |
| `demo/README.md` | Demo usage and curl examples. |
| `docs/auditor-guide.md` | One-page guide for the `/admin/audit` workspace. |
| `RUNBOOK.md` | Operations: lag, DLQ, replay, JWKS rotation, retention, web rollout. |

## Images and deployment

No per-service Docker Compose. Both runtime pieces are separate Coolify
resources:

| Resource | Image | Notes |
| --- | --- | --- |
| Audit sink | `docker.redpanda.com/redpandadata/connect` | Built from `Dockerfile.coolify` (repo-root context) or `Dockerfile` locally; version pinned by `CONNECT_VERSION` ARG (currently `4.124.0`). When the upstream registry rate-limits the build host (HTTP 429), mirror the image once and set `CONNECT_IMAGE` to the mirror (see below). |
| Read API | `postgrest/postgrest` | Official image, pin a reviewed tag (for example `v16.8`). Configure with the variables in `postgrest/postgrest.env.example`. |
| Database | `postgres:16` | Managed PostgreSQL resource running the migrations. |

The connector uses the non-deprecated `redpanda` input/output components.
They speak the Kafka protocol, so they work against Apache Kafka as well as
Redpanda.

## Database setup

Run migrations in order as the migration/owner role. Passwords are provided at
run time and never stored in the repository:

```powershell
psql -v ON_ERROR_STOP=1 -d audit_db -f migrations/001_audit_schema.sql
psql -v ON_ERROR_STOP=1 -d audit_db `
  -v consumer_password='<throwaway>' `
  -v reader_password='<throwaway>' `
  -v authenticator_password='<throwaway>' `
  -f migrations/002_audit_roles.sql
psql -v ON_ERROR_STOP=1 -d audit_db -f migrations/003_audit_anon_role.sql
```

Roles:

- `audit_consumer`: Redpanda Connect writer, only `EXECUTE` on
  `audit.append_event(jsonb)`.
- `audit_reader`: read-only `SELECT` plus `EXECUTE` on `audit.integrity`.
- `audit_authenticator`: PostgREST login (`NOINHERIT`), may `SET ROLE
  audit_reader`.
- `audit_anon`: zero privileges, used for unauthenticated PostgREST requests.

## Configuration

Copy `.env.example` and fill values from the Coolify resource settings. Secrets
(role passwords, `PGRST_JWT_SECRET`, Kafka SASL credentials) are managed by
Coolify, not committed.

`PGRST_JWT_SECRET` must be the Keycloak JWKS JSON fetched from
`$AUDIT_OIDC_JWKS_URL` at deploy time. Never hardcode the production domain.

## Gateway route (Kong)

The read API is internal, but the Web BFF reaches it through Kong at
`/api/v1/audit` (strip path). The web app only needs the shared gateway root
(`API_GATEWAY_UPSTREAM_URL`, for example `http://api-gateway:8000/api/v1`); the
BFF derives `<root>/audit`. `AUDIT_READ_API_URL` remains a local override.
PostgREST still verifies the forwarded Keycloak JWT (`pg_role` claim).

Production Kong is PostgreSQL-backed, so apply the route with one of:

- **Script (repeatable):**
  `KONG_ADMIN_URL=http://localhost:8001 bash services/api-gateway/scripts/sync-audit-routes.sh`
- **Kong Manager UI:**
  1. Gateway Services -> New Gateway Service
     - Name: `audit-service`
     - Upstream URL: `http://audit-postgrest:3000`
  2. Routes -> New Route
     - Name: `audit-read-routes`
     - Service: `audit-service`
     - Protocols: `HTTP, HTTPS`
     - Paths: `/api/v1/audit`
     - Methods: `GET`, `OPTIONS`
     - Advanced: `Strip Path` = ON
  3. (Optional) Plugins -> rate-limiting on the route: `120` requests/minute per IP.

The PostgREST Coolify resource must be reachable as `audit-postgrest:3000`
(network alias or resource name), matching the upstream above.

## Contracts and tests

- Read API contract: the Audit section of `docs/03_api_specs/admin-stable.openapi.yaml`
  (`/audit_entries`, `/rpc/integrity`) with UI states in
  `docs/03_api_specs/admin-api-state-matrix.md`
  (`npx @redocly/cli lint docs/03_api_specs/admin-stable.openapi.yaml`).
- SQL tests: `psql -v ON_ERROR_STOP=1 -d audit_db -f tests/audit-sql-tests.sql`.
- CI: the `audit` job in `.github/workflows/service-delivery.yml` applies all
  migrations to `postgres:16` and runs the SQL tests plus role-boundary checks.

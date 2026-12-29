# CD to Coolify (GitHub Actions)

Workflow: `.github/workflows/cd-deploy.yml` — prepared 2026-11-13.

## How it works

1. A push lands on a release branch (the team's release flow stays manual:
   fixes are cherry-picked to the release branch after review, exactly as
   today) — or a human starts the workflow manually with an app list.
2. The workflow works out which apps changed:
   - `release/v0.1.0-rc.1` → **identity-service only** (its Coolify app is
     configured to build this branch; every other app builds rc.2).
   - `release/v0.1.0-rc.2` → per-path mapping to catalog / profile / order /
     fulfillment / shipping / inventory / web-user. Changes under
     `packages/` (shared proto/contracts) redeploy all backend services.
     Identity changes on rc.2 are reported but not deployed — identity
     ships from rc.1.
3. For each app it calls the Coolify deploy API
   (`GET /api/v1/deploy?uuid=<app>&force=true`) with the API token.
4. It restarts Kong — required after any container replacement
   (finding F-08: Kong otherwise serves stale upstream IPs).
5. Smoke gate: the public product list and the storefront must answer
   HTTP 200 (retried for ~3 minutes). A failed smoke fails the run and
   prints the rollback instructions in the run summary.

Rollback is a deliberate manual step in v1: Coolify → the app →
Deployments → roll back to the previous deployment, then restart Kong
(the W4 R3 path, already proven). If the team wants it automated, that
is a v2 decision.

## One-time setup (repo/Coolify owner)

1. In Coolify: **Keys & Tokens → API tokens** → create a token allowed to
   deploy. Copy the value once — Coolify shows it only at creation.
2. In GitHub: **Settings → Secrets and variables → Actions → New
   repository secret** → name `COOLIFY_API_TOKEN`, value = the token.
3. First run: start the workflow manually (Actions → "CD - Deploy to
   Coolify" → Run workflow) with `web` and watch it end-to-end once
   before trusting it on pushes.

App UUIDs are written into the workflow file itself: they are plain
identifiers (visible in Coolify URLs), not secrets.

## What this does NOT change

- CI on pull requests is untouched; making CI a *required* check on
  `dev` is a separate branch-protection setting (Settings → Branches),
  still a team decision.
- Merging remains a human/team action. CD starts only after code has
  reached a release branch.

## content-service (Phase 0.2)

- App key in the workflow: `content`. Its Coolify application UUID is read
  from the repository variable `COOLIFY_APP_UUID_CONTENT` (same pattern as
  `ai`); set it once the Coolify app exists, otherwise the deploy step fails
  with "Coolify application UUID is not configured for content".
- Build: context `services/content-service`, Dockerfile
  `Dockerfile.coolify`, port `8010`. Do not assign a public domain; the
  service is reached only through Kong (`content-svc:8010` network alias).
- Required environment: `DATABASE_URL` (dedicated `content_db`, never shared
  with another service), `HTTP_PORT=8010`, `CONTENT_JWT_ISSUER` (the running
  Identity/Keycloak issuer), `CONTENT_JWT_PUBLIC_KEY_B64` (base64 PEM public
  key; `Dockerfile.coolify` decodes it), `CONTENT_STAFF_AUDIENCE=omama-api`.
  Pool/timeout variables keep their defaults unless tuning is needed.
- Migrations: the container entrypoint runs `content-migrate up` when
  `RUN_MIGRATIONS` is unset/`true`; set `RUN_MIGRATIONS=false` only when a
  separate release job migrates.
- Health: `/livez` is liveness only; `/readyz` (and `/healthz`) also checks
  the database and migrated tables and returns 503 when not ready.
- Gateway contract: public `GET /api/v1/articles[/{slug}]`, admin
  `/api/v1/admin/articles[/{id}[/submit|approve|reject|publish|hide|restore]]`
  with the staff Bearer token forwarded; permission codes
  `CONTENT_ARTICLE_*` are seeded by identity migration V37 (roles
  `CONTENT_EDITOR`/`CONTENT_APPROVER`/`CONTENT_PUBLISHER`). Live Kong is
  hand-configured: add the two routes there explicitly, never overwrite the
  live gateway with the repo `kong.yml` as-is.
- Smoke after deploy: `GET /api/v1/articles` through the gateway returns
  200 (possibly empty); the CD smoke job checks this when `content` deploys.

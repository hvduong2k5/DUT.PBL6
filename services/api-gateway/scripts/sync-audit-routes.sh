#!/usr/bin/env bash
# Sync the audit PostgREST upstream + read route from config/kong.yml into a
# PostgreSQL-backed Kong instance through its Admin API (idempotent upserts).
#
# Usage (run where the Kong Admin API is reachable, e.g. on the VPS):
#   KONG_ADMIN_URL=http://localhost:8001 bash sync-audit-routes.sh
#   KONG_ADMIN_TOKEN=<token> KONG_ADMIN_URL=https://kong-admin.omama.vn bash sync-audit-routes.sh
#
# Prerequisites (Coolify env):
#   audit-postgrest:  PGRST_* variables and PGRST_JWT_SECRET = Keycloak JWKS
#                     fetched from $AUDIT_OIDC_JWKS_URL (see
#                     services/audit-service/postgrest/postgrest.env.example)
#   apps/web-user:    API_GATEWAY_UPSTREAM_URL=http://api-gateway:8000/api/v1
#                     (the audit mount is derived as <root>/audit)
# The PostgREST Coolify resource must be named `audit-postgrest` so the
# upstream hostname below resolves in the internal network.
set -euo pipefail

KONG_ADMIN_URL="${KONG_ADMIN_URL:-http://localhost:8001}"
AUTH_HEADER=()
if [ -n "${KONG_ADMIN_TOKEN:-}" ]; then
  AUTH_HEADER=(-H "Kong-Admin-Token: ${KONG_ADMIN_TOKEN}")
fi

kong_put() {
  local path="$1" body="$2"
  local code
  code=$(curl -s -o /dev/null -w '%{http_code}' -X PUT \
    "${AUTH_HEADER[@]}" -H 'Content-Type: application/json' \
    -d "${body}" "${KONG_ADMIN_URL}${path}")
  case "${code}" in
    200|201) echo "PUT ${path} -> ${code}" ;;
    *) echo "PUT ${path} failed with HTTP ${code}" >&2; exit 1 ;;
  esac
}

kong_post_ignore_conflict() {
  local path="$1" body="$2"
  local code
  code=$(curl -s -o /dev/null -w '%{http_code}' -X POST \
    "${AUTH_HEADER[@]}" -H 'Content-Type: application/json' \
    -d "${body}" "${KONG_ADMIN_URL}${path}")
  case "${code}" in
    200|201|409) echo "POST ${path} -> ${code}" ;;
    *) echo "POST ${path} failed with HTTP ${code}" >&2; exit 1 ;;
  esac
}

echo "Syncing audit-postgrest into ${KONG_ADMIN_URL} ..."

kong_put "/services/audit-postgrest" '{
  "name": "audit-postgrest",
  "url": "http://audit-postgrest:3000",
  "connect_timeout": 2000,
  "read_timeout": 15000,
  "write_timeout": 15000,
  "retries": 0
}'

kong_put "/services/audit-postgrest/routes/audit-read-routes" '{
  "name": "audit-read-routes",
  "paths": ["/api/v1/audit"],
  "methods": ["GET", "OPTIONS"],
  "strip_path": true,
  "service": {"name": "audit-postgrest"}
}'

# Kong mounts plugin collections at the route itself.
kong_post_ignore_conflict "/routes/audit-read-routes/plugins" '{
  "name": "rate-limiting",
  "config": {"minute": 120, "limit_by": "ip", "policy": "local"}
}'

echo "Verifying..."
curl -s "${AUTH_HEADER[@]}" "${KONG_ADMIN_URL}/services/audit-postgrest/routes" \
  | grep -o '"name":"audit-[^"]*"' | sort -u

echo "Done. Smoke tests:"
echo "  curl -i https://<kong-host>/api/v1/audit/audit_entries            # 401 without Bearer"
echo "  curl -i -H 'Authorization: Bearer <auditor-token>' https://<kong-host>/api/v1/audit/audit_entries?limit=5"
echo "  curl -i -H 'Authorization: Bearer <auditor-token>' 'https://<kong-host>/api/v1/audit/rpc/integrity?p_entity_type=FULFILLMENT_ORDER&p_entity_id=ORDER-DEMO-1001'"

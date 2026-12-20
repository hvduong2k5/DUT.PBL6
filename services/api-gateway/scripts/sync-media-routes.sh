#!/usr/bin/env bash
# Sync the media-service upstream + routes from config/kong.yml into a
# PostgreSQL-backed Kong instance through its Admin API (idempotent upserts).
#
# Usage (run where the Kong Admin API is reachable, e.g. on the VPS):
#   KONG_ADMIN_URL=http://localhost:8001 bash sync-media-routes.sh
#   KONG_ADMIN_TOKEN=<token> KONG_ADMIN_URL=https://kong-admin.omama.vn bash sync-media-routes.sh
#
# Production companions (Coolify env, set before exposing the routes):
#   media-service:   MEDIA_JWKS_URL, MEDIA_JWT_ISSUER, MEDIA_JWT_AUDIENCE=omama-api,
#                    MINIO_PUBLIC_ENDPOINT (browser-reachable), MEDIA_CDN_BASE_URL
#   catalog-service: CATALOG_MEDIA_GRPC_ENABLED=true, MEDIA_GRPC_TARGET=media-service:9007
#   order-service:   ORDER_MEDIA_GRPC=media-service:9007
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

echo "Syncing media-service into ${KONG_ADMIN_URL} ..."

kong_put "/services/media-service" '{
  "name": "media-service",
  "url": "http://media-service:8007",
  "connect_timeout": 2000,
  "read_timeout": 15000,
  "write_timeout": 30000,
  "retries": 0
}'

kong_put "/services/media-service/routes/media-public-view-url" '{
  "name": "media-public-view-url",
  "paths": ["~/api/v1/media/[^/]+/view-url$"],
  "methods": ["GET", "OPTIONS"],
  "strip_path": false,
  "regex_priority": 10,
  "service": {"name": "media-service"}
}'

kong_put "/services/media-service/routes/media-upload-sessions" '{
  "name": "media-upload-sessions",
  "paths": ["/api/v1/media/upload-sessions", "~/api/v1/media/upload-sessions/[^/]+/complete$"],
  "methods": ["POST", "OPTIONS"],
  "strip_path": false,
  "service": {"name": "media-service"}
}'

kong_put "/services/media-service/routes/media-direct-upload" '{
  "name": "media-direct-upload",
  "paths": ["/api/v1/media/direct-upload"],
  "methods": ["POST", "OPTIONS"],
  "strip_path": false,
  "service": {"name": "media-service"}
}'

kong_put "/services/media-service/routes/media-file-reads" '{
  "name": "media-file-reads",
  "paths": ["~/api/v1/media/[^/]+$", "~/api/v1/media/[^/]+/download-url$"],
  "methods": ["GET", "OPTIONS"],
  "strip_path": false,
  "service": {"name": "media-service"}
}'

kong_put "/services/media-service/routes/media-file-delete" '{
  "name": "media-file-delete",
  "paths": ["~/api/v1/media/[^/]+$"],
  "methods": ["DELETE", "OPTIONS"],
  "strip_path": false,
  "service": {"name": "media-service"}
}'

# Kong mounts plugin collections at the route itself, not under a service route.
kong_post_ignore_conflict "/routes/media-public-view-url/plugins" '{
  "name": "rate-limiting",
  "config": {"minute": 300, "limit_by": "ip", "policy": "local"}
}'

echo "Verifying..."
curl -s "${AUTH_HEADER[@]}" "${KONG_ADMIN_URL}/services/media-service/routes" \
  | grep -o '"name":"media-[^"]*"' | sort -u

echo "Done. Smoke tests:"
echo "  curl -i https://<kong-host>/api/v1/media/<fileId>/view-url        # 401/403 private, 200 presigned for READY PUBLIC_READ"
echo "  curl -i -X POST https://<kong-host>/api/v1/media/upload-sessions  # 401 without Bearer"

#!/usr/bin/env bash
set -euo pipefail
umask 077
cd "$(dirname "$0")"
exec 9>run.lock
flock -n 9 || exit 0
pick() {
 local c
 c=$(docker ps --filter "name=^/$1-" --format '{{.Names}}')
 [[ "$c" =~ ^$1-[0-9]+$ ]] || return 1
 printf '%s' "$c"
}
collector=$(pick aucx3dengeoygliadakldt33)
builder=$(pick vbijkgocypcuq5fg5jhxwn5r)
postgres=zjbgvuiw6hxnw2kshegiqqtb
docker exec -i "$postgres" sh -c 'exec psql -X -qAt -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d order_db' <source.sql |
 docker exec -i "$collector" python -c "$(cat reconcile.py)" "$@" >>proofs.jsonl
if [[ "${1:-}" = "--apply" ]]; then
 docker exec "$builder" python -m analytics_service build-once >/dev/null
fi

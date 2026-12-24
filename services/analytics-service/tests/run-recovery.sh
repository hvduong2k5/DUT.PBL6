#!/usr/bin/env bash
# Two disposable databases on a GitHub-hosted runner. Never use a deployment stack.
set -euo pipefail
[[ "$GITHUB_ACTIONS" == true && "$RUNNER_ENVIRONMENT" == github-hosted ]]
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
cat >"$tmp/drill.xml" <<'XML'
<clickhouse>
  <storage_configuration><disks><drill>
    <type>local</type><path>/var/lib/clickhouse/backups/</path>
  </drill></disks></storage_configuration>
  <backups><allowed_disk>drill</allowed_disk></backups>
</clickhouse>
XML
cat >"$tmp/compose.yml" <<YAML
services:
  postgres:
    image: postgres:18-alpine
  clickhouse:
    image: clickhouse/clickhouse-server:25.11
    volumes:
      - $tmp/drill.xml:/etc/clickhouse-server/config.d/drill.xml:ro
YAML
compose() {
  docker compose -p "analytics-drill-$GITHUB_RUN_ID-$GITHUB_RUN_ATTEMPT" \
    -f compose.test.yml -f "$tmp/compose.yml" "$@"
}
trap 'compose down --volumes --remove-orphans' EXIT
compose up --wait --wait-timeout 120 postgres clickhouse
compose run --rm -T --no-deps migrate
phase() {
  compose run --rm -T --no-deps -e ISOLATED_RECOVERY=1 --entrypoint python tests tests/recovery_drill.py "$1"
}
phase seed
pg() { compose exec -T postgres "$@"; }
pg pg_dump -U analytics_migrator -Fc analytics >"$tmp/analytics.dump"
pg createdb -U analytics_migrator recovered
pg pg_restore --exit-on-error -U analytics_migrator -d recovered <"$tmp/analytics.dump"
for db in analytics recovered; do
  pg psql -XAt -v ON_ERROR_STOP=1 -U analytics_migrator -d "$db" \
    -c 'SELECT store,version,checksum FROM public.analytics_schema_migration ORDER BY 1,2' >"$tmp/$db.ledger"
done
test -s "$tmp/analytics.ledger"
diff -u "$tmp/analytics.ledger" "$tmp/recovered.ledger"
echo "Restored PostgreSQL ledger matches $(wc -l <"$tmp/recovered.ledger") migrations"
phase recover

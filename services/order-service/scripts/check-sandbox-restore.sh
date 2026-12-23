#!/usr/bin/env bash
# Only for the disposable GitHub-hosted Order sandbox, after all API checks.
set -euo pipefail
[[ "${GITHUB_ACTIONS:-}" == true && "${SANDBOX_RUNNER:-}" == github-hosted ]]
compose() { docker compose -f infra/docker/stacks/order-test.compose.yml "$@"; }
db() { compose exec -T db "$@"; }
query() {
  db psql -X -qAt -v ON_ERROR_STOP=1 -U order_test -d "$1" "${@:2}"
}

# Quiesce the sandbox writer so both sides refer to the same state.
compose stop api
target="order_restore_${GITHUB_RUN_ID}_${GITHUB_RUN_ATTEMPT}"
db createdb -U order_test -T template0 "$target"
trap 'db dropdb -U order_test "$target"' EXIT
# Keep the synthetic dump inside the pipe. Do not upload any rows or backups.
db pg_dump -U order_test -Fc order_runtime |
  db pg_restore -U order_test --single-transaction --exit-on-error -d "$target"

probe=services/order-service/migrations/testdata/order_history_check.sql
markers=$(query "$target" < "$probe")
if [[ "$markers" != '{}|{}|{}' ]]; then
  echo "Unexpected restored schema markers: $markers" >&2
  exit 1
fi

# Compare the full ledger (including timestamps) and selected financial records.
# Use separate captures so SQL failures cannot appear as matching empty results.
for table in order_migrations orders core_cod_settlements care_refund_requests order_loyalty_deliveries; do
  sql="SELECT count(*), md5(coalesce(string_agg(row_hash, '' ORDER BY row_hash), ''))
       FROM (SELECT md5(to_jsonb(t)::text) AS row_hash FROM $table AS t) AS rows_to_check"
  before=$(query order_runtime -c "$sql")
  after=$(query "$target" -c "$sql")
  if [[ -z "$before" || "$before" != "$after" ]]; then
    echo "Restore mismatch in $table" >&2
    exit 1
  fi
  echo "PASS $table rows=${after%%|*}"
done
echo 'PASS sandbox restore and Order history markers'

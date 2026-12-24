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
source_db="order_fixture_${GITHUB_RUN_ID}_${GITHUB_RUN_ATTEMPT}"
target="order_restore_${GITHUB_RUN_ID}_${GITHUB_RUN_ATTEMPT}"
copy_db() {
  # Stream only between disposable databases. Never upload backups or row data.
  db pg_dump -U order_test -Fc "$1" |
    db pg_restore -U order_test --single-transaction --exit-on-error -d "$2"
}
db createdb -U order_test -T template0 "$source_db"
trap 'db dropdb -U order_test "$source_db"' EXIT
copy_db order_runtime "$source_db"
# Populate only the offline copy. These are storage fixtures, not business
# transactions. No API, payment adapter or worker connects to this database.
query "$source_db" <<'SQL'
BEGIN;
CREATE TEMP TABLE sample_order ON COMMIT DROP AS
  SELECT id, final_amount FROM orders ORDER BY id LIMIT 1;
INSERT INTO core_cod_settlements
    (order_id, shipment_id, statement_id, amount_vnd, source, recorded_at)
SELECT id, gen_random_uuid(), gen_random_uuid(), final_amount, 'FAKE', now()
FROM sample_order ON CONFLICT (order_id) DO NOTHING;
WITH fixture_receipt AS (
  INSERT INTO receipts
      (id, provider, transaction_id, order_id, reference, receiver, amount, currency,
       payload_hash, status, provider_status, provider_paid_at)
  SELECT gen_random_uuid(), 'TEST', gen_random_uuid()::text, id, 'restore-only',
         'fixture', final_amount, 'VND', repeat('a',64), 'VERIFIED', 'SUCCEEDED', now()
  FROM sample_order RETURNING id, order_id, amount
)
INSERT INTO care_refund_requests
    (request_id, case_id, decision_id, order_id, receipt_id, amount, currency, request_hash)
SELECT gen_random_uuid(), gen_random_uuid(), gen_random_uuid(), order_id, id, amount,
       'VND', repeat('b',64) FROM fixture_receipt;
INSERT INTO order_loyalty_deliveries(order_id)
SELECT id FROM sample_order ON CONFLICT (order_id) DO NOTHING;
COMMIT;
SQL

db createdb -U order_test -T template0 "$target"
trap 'db dropdb -U order_test "$target"; db dropdb -U order_test "$source_db"' EXIT
copy_db "$source_db" "$target"

probe=services/order-service/migrations/testdata/order_history_check.sql
markers=$(query "$target" < "$probe")
if [[ "$markers" != '{}|{}|{}' ]]; then
  echo "Unexpected restored schema markers: $markers" >&2
  exit 1
fi

# Compare the full ledger (including timestamps) and selected financial records.
# Use separate captures so SQL failures cannot appear as matching empty results.
for table in order_migrations orders receipts core_cod_settlements care_refund_requests order_loyalty_deliveries; do
  sql="SELECT count(*), md5(coalesce(string_agg(row_hash, '' ORDER BY row_hash), ''))
       FROM (SELECT md5(to_jsonb(t)::text) AS row_hash FROM $table AS t) AS rows_to_check"
  before=$(query "$source_db" -c "$sql")
  after=$(query "$target" -c "$sql")
  if [[ "${before%%|*}" -lt 1 || "$before" != "$after" ]]; then
    echo "Restore mismatch in $table" >&2
    exit 1
  fi
  echo "PASS $table rows=${after%%|*}"
done
echo 'PASS sandbox restore and Order history markers'

#!/bin/sh
# Install on the DB side as a root-owned forced command. No arguments or SQL from CI.
set -eu
[ "${SSH_ORIGINAL_COMMAND:-}" = care-ledger-v1 ] || exit 1
exec psql -X -qAt -v ON_ERROR_STOP=1 'service=care_ledger' <<'SQL'
BEGIN READ ONLY;
SET LOCAL statement_timeout = '5s';
SET LOCAL lock_timeout = '3s';
DO $$ BEGIN
  PERFORM pg_advisory_xact_lock_shared(hashtext('care-service-schema-migrations'));
END $$;
COPY (
  SELECT version, name, checksum_sha256
  FROM care_schema_migrations
  ORDER BY version
) TO STDOUT;
COMMIT;
SQL

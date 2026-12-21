# Care CD operations

The first Care deployment is manual. Merging this workflow does not start it.
Do not create a deployed/care tag to bypass the first-deployment check.

## Read-only migration check

Install scripts/export-care-ledger.sh as a root-owned executable at
/usr/local/libexec/export-care-ledger on the Coolify VPS. Give the dedicated
care-ledger account a PostgreSQL service named care_ledger in its private
.pg_service.conf. Select the same database and schema as Care with an explicit
single-schema search_path. Require default_transaction_read_only=on. Grant only
CONNECT, schema USAGE and SELECT on care_schema_migrations. Keep the password
on that host in a mode 0600 .pgpass. The query takes the shared Care migration
lock and exports only version, filename and checksum in version order.

Use a dedicated SSH key with a forced command in the account's authorized_keys.
The account must have no other access to the deployment host or Docker.

    restrict,command="/usr/local/libexec/export-care-ledger" ssh-ed25519 <dedicated public key>

Put its private key in the Actions secret CARE_LEDGER_SSH_KEY and the independently
verified SSH server public key in CARE_LEDGER_HOST_KEY (repository variable,
ssh-ed25519 and base64 key only). Allow SSH from the CD runner to this restricted
account on the configured VPS_IP. Keep PostgreSQL private. Missing credentials,
an unreachable server or a ledger difference stop Care before its Coolify POST.
The CD workflow never applies, repairs, baselines or rewrites migrations.
Use the authorized migration job separately after reviewing backups and rollback
compatibility. The application's startup verifier still checks the schema and guards.

## First deployment and recovery

1. Verify a successful Dev Gate for the exact cd-candidate SHA. Confirm the
   private Compose app, no public ports or domain, health check, scanner socket,
   storage CA, DB backup, feature flags and the reviewed schema. For the rollout
   including PR 219, check Care through 000014 and peer requirements in the
   candidate's docs/05_deployment/care_service_runbook.md before enabling features.
2. After rollout approval, dispatch CD from main with apps=care and care_first_sha
   equal to the full existing cd-candidate SHA. Leave sha blank. Until enrolled,
   reconciliation omits Care, and an explicit all or multi-app bootstrap fails.
3. Confirm Coolify finished on that SHA, reported running:healthy and CD wrote
   deployed/care. Subsequent reconciliations use the ledger tag and file changes.
4. If Care and Web are both selected, Web requires a successful Deploy care job
   in that same run attempt. Missing evidence blocks Web. After correcting a
   failure rerun all jobs or dispatch care,web together on the verified candidate.
   A Web-only dispatch is independent. Never change the DB ledger to force a retry.

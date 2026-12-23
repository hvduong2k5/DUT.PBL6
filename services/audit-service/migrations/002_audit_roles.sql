-- Audit Plane database roles and least-privilege grants.
-- No secret is stored in this file: passwords are supplied as psql variables.
--
-- Usage (run after 001_audit_schema.sql, as the migration/owner role):
--   psql -v ON_ERROR_STOP=1 -d audit_db \
--     -v consumer_password='<throwaway>' \
--     -v reader_password='<throwaway>' \
--     -v authenticator_password='<throwaway>' \
--     -f 002_audit_roles.sql
--
-- Roles:
--   audit_consumer      - Redpanda Connect writer; may only call audit.append_event(jsonb).
--   audit_reader        - PostgREST effective role for the Auditor group; read-only.
--   audit_authenticator - PostgREST login role (NOINHERIT); may only SET ROLE audit_reader.

CREATE ROLE audit_consumer LOGIN PASSWORD :'consumer_password';
CREATE ROLE audit_reader LOGIN PASSWORD :'reader_password';
CREATE ROLE audit_authenticator LOGIN NOINHERIT PASSWORD :'authenticator_password';

-- Deny everything explicitly first (PUBLIC was already revoked in 001), then
-- grant only the capabilities each role needs.
REVOKE ALL ON SCHEMA audit FROM audit_consumer, audit_reader, audit_authenticator;
REVOKE ALL ON ALL TABLES IN SCHEMA audit FROM audit_consumer, audit_reader, audit_authenticator;
REVOKE ALL ON ALL FUNCTIONS IN SCHEMA audit FROM audit_consumer, audit_reader, audit_authenticator;

-- PostgREST connects as audit_authenticator, validates the JWT and then runs
-- SET ROLE audit_reader. NOINHERIT keeps the reader privileges inactive until
-- that explicit switch.
GRANT audit_reader TO audit_authenticator;

GRANT USAGE ON SCHEMA audit TO audit_consumer, audit_reader;

-- Writer: the SECURITY DEFINER function is the only write path.
GRANT EXECUTE ON FUNCTION audit.append_event(jsonb) TO audit_consumer;

-- Reader: query the ledger and verify one entity's chain.
GRANT SELECT ON audit.audit_entries, audit.hash_chain_segments, audit.chain_conflicts TO audit_reader;
GRANT EXECUTE ON FUNCTION audit.integrity(text, text) TO audit_reader;

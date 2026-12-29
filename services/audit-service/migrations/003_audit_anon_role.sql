-- PostgREST anonymous role.
-- PGRST_DB_ANON_ROLE uses this role for requests without a valid JWT. It has no
-- privileges at all: anonymous callers can neither read the audit ledger nor
-- execute the append/integrity functions. Authenticated Auditor sessions are
-- switched to audit_reader by PostgREST through the pg_role claim.
--
-- Usage (run after 002_audit_roles.sql):
--   psql -v ON_ERROR_STOP=1 -d audit_db -f 003_audit_anon_role.sql

CREATE ROLE audit_anon NOLOGIN;
COMMENT ON ROLE audit_anon IS 'PostgREST anonymous role with zero privileges on the audit schema';

-- PostgREST connects as the authenticator and switches to the anon role for
-- unauthenticated requests, so the authenticator must be able to SET ROLE it.
GRANT audit_anon TO audit_authenticator;

REVOKE ALL ON SCHEMA audit FROM audit_anon;
REVOKE ALL ON ALL TABLES IN SCHEMA audit FROM audit_anon;
REVOKE ALL ON ALL FUNCTIONS IN SCHEMA audit FROM audit_anon;

BEGIN;
DROP TRIGGER audit_outbox_protection ON audit_outbox;
DROP FUNCTION forbid_audit_outbox_change();
DROP TABLE audit_outbox;
COMMIT;

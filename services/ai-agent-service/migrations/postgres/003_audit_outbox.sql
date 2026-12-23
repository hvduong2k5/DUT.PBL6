-- Transactional outbox for the shared AuditRecordEvent
-- (vn.omama.audit.record.v1) produced on sensitive administrator, consent and
-- tool-call actions.
CREATE TABLE IF NOT EXISTS audit_outbox (
    id UUID PRIMARY KEY,
    aggregate_type TEXT NOT NULL,
    aggregate_id TEXT NOT NULL,
    event_type TEXT NOT NULL,
    topic TEXT NOT NULL,
    partition_key TEXT NOT NULL,
    payload JSONB NOT NULL CHECK (jsonb_typeof(payload) = 'object'),
    status TEXT NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING','PUBLISHED','FAILED')),
    attempts INTEGER NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    retry_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    last_error TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL,
    published_at TIMESTAMPTZ,
    CHECK ((status = 'PUBLISHED') = (published_at IS NOT NULL))
);

CREATE INDEX IF NOT EXISTS audit_outbox_pending
    ON audit_outbox(retry_at, created_at) WHERE status = 'PENDING';
CREATE INDEX IF NOT EXISTS audit_outbox_aggregate
    ON audit_outbox(aggregate_id, created_at);

-- The payload is audit evidence: the relay may only move delivery state.
CREATE OR REPLACE FUNCTION forbid_audit_outbox_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'audit outbox payload is immutable' USING ERRCODE = '23514';
END $$;
DROP TRIGGER IF EXISTS audit_outbox_protection ON audit_outbox;
CREATE TRIGGER audit_outbox_protection BEFORE UPDATE ON audit_outbox
    FOR EACH ROW WHEN (OLD.id <> NEW.id OR OLD.payload IS DISTINCT FROM NEW.payload
        OR OLD.aggregate_id <> NEW.aggregate_id OR OLD.topic <> NEW.topic
        OR OLD.event_type <> NEW.event_type OR OLD.partition_key <> NEW.partition_key)
    EXECUTE FUNCTION forbid_audit_outbox_change();

SET LOCAL search_path = analytics_config, public;

-- Transactional outbox for the shared AuditRecordEvent
-- (vn.omama.audit.record.v1) produced on sensitive dashboard/report access.
CREATE TABLE audit_outbox (
    id uuid PRIMARY KEY,
    aggregate_type text NOT NULL,
    aggregate_id text NOT NULL,
    event_type text NOT NULL,
    topic text NOT NULL,
    partition_key text NOT NULL,
    payload jsonb NOT NULL CHECK (jsonb_typeof(payload) = 'object'),
    status text NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING','PUBLISHED','FAILED')),
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    retry_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    last_error text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL,
    published_at timestamptz,
    CHECK ((status = 'PUBLISHED') = (published_at IS NOT NULL))
);

CREATE INDEX audit_outbox_pending ON audit_outbox(retry_at, created_at) WHERE status = 'PENDING';
CREATE INDEX audit_outbox_aggregate ON audit_outbox(aggregate_id, created_at);

-- The payload is audit evidence: the relay may only move delivery state.
CREATE FUNCTION forbid_audit_outbox_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'audit outbox payload is immutable' USING ERRCODE = '23514';
END $$;
CREATE TRIGGER audit_outbox_protection BEFORE UPDATE ON audit_outbox
    FOR EACH ROW WHEN (OLD.id <> NEW.id OR OLD.payload IS DISTINCT FROM NEW.payload
        OR OLD.aggregate_id <> NEW.aggregate_id OR OLD.topic <> NEW.topic
        OR OLD.event_type <> NEW.event_type OR OLD.partition_key <> NEW.partition_key)
    EXECUTE FUNCTION forbid_audit_outbox_change();

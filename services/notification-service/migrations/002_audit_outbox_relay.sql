ALTER TABLE audit_outbox ADD COLUMN IF NOT EXISTS topic text NOT NULL DEFAULT 'audit.events.v1';
ALTER TABLE audit_outbox ADD COLUMN IF NOT EXISTS partition_key text NOT NULL DEFAULT '';
ALTER TABLE audit_outbox ADD COLUMN IF NOT EXISTS payload jsonb;
ALTER TABLE audit_outbox ADD COLUMN IF NOT EXISTS attempts integer NOT NULL DEFAULT 0;
ALTER TABLE audit_outbox ADD COLUMN IF NOT EXISTS next_attempt_at timestamptz NOT NULL DEFAULT now();
ALTER TABLE audit_outbox ADD COLUMN IF NOT EXISTS last_error text;
CREATE INDEX IF NOT EXISTS audit_outbox_pending ON audit_outbox(next_attempt_at,created_at,id) WHERE published_at IS NULL;

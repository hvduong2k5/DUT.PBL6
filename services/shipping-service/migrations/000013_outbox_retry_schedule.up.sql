ALTER TABLE outbox_events ADD COLUMN next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now();

CREATE INDEX outbox_events_pending_key_idx
    ON outbox_events (topic, partition_key, occurred_at, id)
    WHERE published_at IS NULL;

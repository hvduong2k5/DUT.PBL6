DROP INDEX outbox_events_pending_key_idx;

ALTER TABLE outbox_events DROP COLUMN next_attempt_at;

BEGIN;
ALTER TABLE refund_obligations
    ADD COLUMN attempts INTEGER NOT NULL DEFAULT 0 CHECK (attempts BETWEEN 0 AND 8),
    ADD COLUMN next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    ADD COLUMN lease_id UUID,
    ADD COLUMN lease_until TIMESTAMPTZ,
    ADD CONSTRAINT refund_obligation_lease_pair CHECK ((lease_id IS NULL) = (lease_until IS NULL));
DROP INDEX idx_refund_obligations_pending;
CREATE INDEX idx_refund_obligations_due
    ON refund_obligations (next_attempt_at, id)
    WHERE status IN ('APPROVED', 'REQUESTED', 'PROCESSING');
COMMIT;

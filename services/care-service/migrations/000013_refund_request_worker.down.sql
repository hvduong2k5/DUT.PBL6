BEGIN;
DO $$ BEGIN
    IF EXISTS (SELECT 1 FROM refund_obligations WHERE status IN ('REQUESTED', 'PROCESSING', 'SUCCEEDED', 'FAILED')) THEN
        RAISE EXCEPTION 'Refund request evidence exists; prevent rollback of the refund worker columns';
    END IF;
END $$;
DROP INDEX idx_refund_obligations_due;
CREATE INDEX idx_refund_obligations_pending
    ON refund_obligations (status, updated_at, id)
    WHERE status IN ('REQUESTED', 'PROCESSING', 'FAILED');
ALTER TABLE refund_obligations
    DROP CONSTRAINT refund_obligation_lease_pair,
    DROP COLUMN lease_until,
    DROP COLUMN lease_id,
    DROP COLUMN next_attempt_at,
    DROP COLUMN attempts;
COMMIT;

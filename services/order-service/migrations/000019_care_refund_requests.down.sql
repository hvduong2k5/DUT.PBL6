BEGIN;
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM care_refund_requests) THEN
  RAISE EXCEPTION 'Preserve Care refund request evidence before downgrade';
 END IF;
END $$;
DROP INDEX IF EXISTS payment_refund_approvals_live_care_request;
ALTER TABLE payment_refund_approvals DROP COLUMN IF EXISTS care_request_id;
DROP TABLE IF EXISTS care_refund_requests;
DROP FUNCTION IF EXISTS protect_care_refund_request();
COMMIT;

BEGIN;
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM return_intake_cancellations) THEN
  RAISE EXCEPTION 'Cannot roll back retained Return intake cancellations';
 END IF;
END $$;
DROP TRIGGER return_cancel_intake_fence ON return_intake_cancellations;
DROP TRIGGER return_case_intake_fence ON return_cases;
DROP TRIGGER return_intake_fence_initialize ON return_create_intents;
DROP TABLE return_intake_cancellations;
DROP TABLE return_intake_fences;
DROP FUNCTION claim_return_intake_fence();
DROP FUNCTION initialize_return_intake_fence();
DROP FUNCTION guard_return_intake_fence();
DROP FUNCTION immutable_return_intake_cancellation();
COMMIT;

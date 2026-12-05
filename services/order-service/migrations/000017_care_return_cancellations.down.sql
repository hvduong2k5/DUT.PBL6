BEGIN;
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM core_care_return_cancellations) OR EXISTS(SELECT 1 FROM core_care_return_admissions WHERE state='CANCELLED') THEN
  RAISE EXCEPTION 'Preserve Care cancellation evidence before downgrade';
 END IF;
END $$;
DROP TRIGGER reject_cancelled_care_admission ON core_care_return_admissions;
DROP FUNCTION reject_cancelled_care_admission();
ALTER TABLE core_care_return_admissions DROP CONSTRAINT core_care_return_admissions_state_check;
ALTER TABLE core_care_return_admissions ADD CONSTRAINT core_care_return_admissions_state_check CHECK(state IN ('PENDING','CONFIRMED'));
CREATE OR REPLACE FUNCTION protect_care_return_admission() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP <> 'UPDATE' THEN RAISE EXCEPTION 'Care admission evidence is retained'; END IF;
 IF ROW(NEW.case_id,NEW.order_id,NEW.customer_id,NEW.idempotency_hash,NEW.request_hash,NEW.created_at)
 IS DISTINCT FROM ROW(OLD.case_id,OLD.order_id,OLD.customer_id,OLD.idempotency_hash,OLD.request_hash,OLD.created_at)
 OR OLD.state <> 'PENDING' OR NEW.state <> 'CONFIRMED' THEN RAISE EXCEPTION 'Care admission identity is immutable'; END IF;
 RETURN NEW;
END $$;
DROP TABLE core_care_return_cancellations;
DROP FUNCTION immutable_care_return_cancellation();
COMMIT;

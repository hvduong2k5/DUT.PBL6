CREATE TABLE core_care_return_cancellations (
 case_id UUID PRIMARY KEY,
 order_id UUID NOT NULL REFERENCES orders(id),
 customer_id UUID NOT NULL,
 idempotency_hash CHAR(64) NOT NULL CHECK(idempotency_hash ~ '^[0-9a-f]{64}$'),
 request_hash CHAR(64) NOT NULL CHECK(request_hash ~ '^[0-9a-f]{64}$'),
 proof_hash CHAR(64) NOT NULL CHECK(proof_hash ~ '^[0-9a-f]{64}$'),
 cancelled_at TIMESTAMPTZ NOT NULL,
 recorded_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(customer_id,idempotency_hash)
);
CREATE FUNCTION immutable_care_return_cancellation() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'Care cancellation evidence is retained and immutable'; END $$;
CREATE TRIGGER core_care_cancellation_immutable BEFORE UPDATE OR DELETE ON core_care_return_cancellations
 FOR EACH ROW EXECUTE FUNCTION immutable_care_return_cancellation();
CREATE TRIGGER core_care_cancellation_no_truncate BEFORE TRUNCATE ON core_care_return_cancellations
 FOR EACH STATEMENT EXECUTE FUNCTION immutable_care_return_cancellation();

ALTER TABLE core_care_return_admissions DROP CONSTRAINT core_care_return_admissions_state_check;
ALTER TABLE core_care_return_admissions ADD CONSTRAINT core_care_return_admissions_state_check CHECK(state IN ('PENDING','CONFIRMED','CANCELLED'));
CREATE OR REPLACE FUNCTION protect_care_return_admission() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP<>'UPDATE' THEN RAISE EXCEPTION 'Care admission evidence is retained'; END IF;
 IF ROW(NEW.case_id,NEW.order_id,NEW.customer_id,NEW.idempotency_hash,NEW.request_hash,NEW.created_at)
 IS DISTINCT FROM ROW(OLD.case_id,OLD.order_id,OLD.customer_id,OLD.idempotency_hash,OLD.request_hash,OLD.created_at)
 OR OLD.state<>'PENDING' OR NEW.state NOT IN ('CONFIRMED','CANCELLED') THEN
  RAISE EXCEPTION 'Care admission identity is immutable';
 END IF;
 IF NEW.state='CANCELLED' AND NOT EXISTS(SELECT 1 FROM core_care_return_cancellations c
 WHERE c.case_id=NEW.case_id AND c.order_id=NEW.order_id AND c.customer_id=NEW.customer_id
 AND c.idempotency_hash=NEW.idempotency_hash AND c.request_hash=NEW.request_hash) THEN
  RAISE EXCEPTION 'Care cancellation proof is required';
 END IF;
 RETURN NEW;
END $$;
CREATE FUNCTION reject_cancelled_care_admission() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF EXISTS(SELECT 1 FROM core_care_return_cancellations WHERE case_id=NEW.case_id
 OR (customer_id=NEW.customer_id AND idempotency_hash=NEW.idempotency_hash)) THEN
  RAISE EXCEPTION 'Care admission has been cancelled' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER reject_cancelled_care_admission BEFORE INSERT ON core_care_return_admissions
 FOR EACH ROW EXECUTE FUNCTION reject_cancelled_care_admission();

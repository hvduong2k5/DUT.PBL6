CREATE TABLE core_care_return_admissions (
    case_id UUID PRIMARY KEY,
    order_id UUID NOT NULL REFERENCES orders(id),
    customer_id UUID NOT NULL,
    idempotency_hash CHAR(64) NOT NULL CHECK (idempotency_hash ~ '^[0-9a-f]{64}$'),
    request_hash CHAR(64) NOT NULL CHECK (request_hash ~ '^[0-9a-f]{64}$'),
    state VARCHAR(16) NOT NULL DEFAULT 'PENDING' CHECK (state IN ('PENDING','CONFIRMED')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    UNIQUE(customer_id,idempotency_hash)
);
CREATE INDEX core_care_return_admissions_pending ON core_care_return_admissions(order_id) WHERE state='PENDING';
CREATE FUNCTION protect_care_return_admission() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP <> 'UPDATE' THEN RAISE EXCEPTION 'Care admission evidence is retained'; END IF;
    IF ROW(NEW.case_id,NEW.order_id,NEW.customer_id,NEW.idempotency_hash,NEW.request_hash,NEW.created_at)
       IS DISTINCT FROM ROW(OLD.case_id,OLD.order_id,OLD.customer_id,OLD.idempotency_hash,OLD.request_hash,OLD.created_at)
       OR OLD.state <> 'PENDING' OR NEW.state <> 'CONFIRMED' THEN
        RAISE EXCEPTION 'Care admission identity is immutable';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER protect_care_return_admission_row BEFORE UPDATE OR DELETE ON core_care_return_admissions FOR EACH ROW EXECUTE FUNCTION protect_care_return_admission();
CREATE TRIGGER protect_care_return_admission_truncate BEFORE TRUNCATE ON core_care_return_admissions FOR EACH STATEMENT EXECUTE FUNCTION protect_care_return_admission();

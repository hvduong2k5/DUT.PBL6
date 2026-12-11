BEGIN;
CREATE TABLE return_create_intents (
 customer_id UUID NOT NULL,
 key_hash CHAR(64) NOT NULL CHECK(key_hash ~ '^[0-9a-f]{64}$'),
 request_hash CHAR(64) NOT NULL CHECK(request_hash ~ '^[0-9a-f]{64}$'),
 case_id UUID NOT NULL UNIQUE,
 payload JSONB NOT NULL CHECK(jsonb_typeof(payload)='object'),
 created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(customer_id,key_hash)
);
CREATE FUNCTION immutable_return_create_intent() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'Return create intents are retained and immutable'; END $$;
CREATE TRIGGER return_create_intent_immutable BEFORE UPDATE OR DELETE ON return_create_intents
FOR EACH ROW EXECUTE FUNCTION immutable_return_create_intent();
CREATE TRIGGER return_create_intent_no_truncate BEFORE TRUNCATE ON return_create_intents
FOR EACH STATEMENT EXECUTE FUNCTION immutable_return_create_intent();
COMMIT;

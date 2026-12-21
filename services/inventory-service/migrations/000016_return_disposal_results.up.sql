-- Immutable peer-safe result of a physical disposal completion. It is written in the
-- same transaction as the completion so a completion can never exist without its
-- result. Nothing publishes it yet; delivery is a separate default-off worker.
CREATE TABLE inventory_return_disposal_results (
    event_id uuid PRIMARY KEY,
    completion_id uuid NOT NULL UNIQUE REFERENCES inventory_return_disposal_completions(completion_id),
    inspection_id uuid NOT NULL REFERENCES inventory_return_examinations(inspection_id),
    payload jsonb NOT NULL CHECK (jsonb_typeof(payload)='object' AND octet_length(payload::text)<=32768),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE TRIGGER disposal_immutable BEFORE UPDATE OR DELETE ON inventory_return_disposal_results
FOR EACH ROW EXECUTE FUNCTION inventory_return_disposal_immutable();
CREATE TRIGGER disposal_no_truncate BEFORE TRUNCATE ON inventory_return_disposal_results
FOR EACH STATEMENT EXECUTE FUNCTION inventory_return_disposal_immutable();

CREATE FUNCTION inventory_return_disposal_result_required() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NOT EXISTS(SELECT 1 FROM inventory_return_disposal_results WHERE completion_id=NEW.completion_id) THEN
        RAISE EXCEPTION 'Disposal completion requires its retained result';
    END IF;
    RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER disposal_result_required AFTER INSERT ON inventory_return_disposal_completions
DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION inventory_return_disposal_result_required();

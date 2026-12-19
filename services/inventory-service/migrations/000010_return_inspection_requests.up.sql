CREATE TABLE inventory_return_inspection_requests (
    request_id uuid PRIMARY KEY,
    case_id uuid NOT NULL,
    decision_id uuid NOT NULL,
    request_hash char(64) NOT NULL CHECK (request_hash ~ '^[0-9a-f]{64}$'),
    key_hash char(64) NOT NULL UNIQUE CHECK (key_hash ~ '^[0-9a-f]{64}$'),
    payload jsonb NOT NULL CHECK (jsonb_typeof(payload)='object' AND octet_length(payload::text)<=65536),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE(case_id,decision_id)
);
CREATE FUNCTION inventory_inspection_request_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'Inspection request evidence is immutable'; END $$;
CREATE TRIGGER inventory_inspection_request_guard BEFORE UPDATE OR DELETE ON inventory_return_inspection_requests
FOR EACH ROW EXECUTE FUNCTION inventory_inspection_request_immutable();

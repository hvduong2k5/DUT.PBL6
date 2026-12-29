-- Additive, inactive return examination journal. Never modifies stock or money.
CREATE TABLE inventory_return_examinations (
    inspection_id uuid PRIMARY KEY,
    request_id uuid NOT NULL UNIQUE REFERENCES inventory_return_inspection_requests(request_id),
    receipt_id uuid NOT NULL UNIQUE REFERENCES inventory_return_goods_receipts(receipt_id),
    warehouse_id uuid NOT NULL CHECK (warehouse_id <> '00000000-0000-0000-0000-000000000000'),
    actor_id uuid NOT NULL CHECK (actor_id <> '00000000-0000-0000-0000-000000000000'),
    key_hash char(64) NOT NULL UNIQUE CHECK (key_hash ~ '^[0-9a-f]{64}$'),
    command_hash char(64) NOT NULL CHECK (command_hash ~ '^[0-9a-f]{64}$'),
    payload jsonb NOT NULL CHECK (jsonb_typeof(payload)='object' AND octet_length(payload::text)<=16384),
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE inventory_return_inspection_access (
    audit_id uuid PRIMARY KEY,
    request_id uuid NOT NULL REFERENCES inventory_return_inspection_requests(request_id),
    warehouse_id uuid NOT NULL,
    actor_id uuid NOT NULL,
    action varchar(40) NOT NULL CHECK (action IN ('RETURN_EXAMINATION_READ','RETURN_EXAMINATION_RECORD','RETURN_EXAMINATION_REPLAY')),
    trace_id uuid NOT NULL,
    occurred_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX inventory_return_inspection_access_request ON inventory_return_inspection_access(request_id,occurred_at);
-- Retained event evidence only. A separate reviewed delivery journal/worker is required
-- before publication; do not connect this to stock projection outbox workers.
CREATE TABLE inventory_return_inspection_outbox (
    event_id uuid PRIMARY KEY,
    inspection_id uuid NOT NULL UNIQUE REFERENCES inventory_return_examinations(inspection_id),
    payload jsonb NOT NULL CHECK (jsonb_typeof(payload)='object' AND octet_length(payload::text)<=32768),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE FUNCTION inventory_return_examination_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'Return examination and event evidence is immutable'; END $$;
CREATE TRIGGER inventory_return_examination_guard BEFORE UPDATE OR DELETE ON inventory_return_examinations
FOR EACH ROW EXECUTE FUNCTION inventory_return_examination_immutable();
CREATE TRIGGER inventory_return_inspection_access_guard BEFORE UPDATE OR DELETE ON inventory_return_inspection_access
FOR EACH ROW EXECUTE FUNCTION inventory_return_examination_immutable();
CREATE TRIGGER inventory_return_inspection_outbox_guard BEFORE UPDATE OR DELETE ON inventory_return_inspection_outbox
FOR EACH ROW EXECUTE FUNCTION inventory_return_examination_immutable();

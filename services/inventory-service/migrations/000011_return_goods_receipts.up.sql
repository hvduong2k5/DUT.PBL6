-- Retail return custody only. No stock/batch conversion or financial effect.
CREATE TABLE inventory_return_goods_receipts (
    receipt_id uuid PRIMARY KEY,
    request_id uuid NOT NULL UNIQUE REFERENCES inventory_return_inspection_requests(request_id),
    warehouse_id uuid NOT NULL CHECK (warehouse_id <> '00000000-0000-0000-0000-000000000000'),
    actor_id uuid NOT NULL CHECK (actor_id <> '00000000-0000-0000-0000-000000000000'),
    key_hash char(64) NOT NULL UNIQUE CHECK (key_hash ~ '^[0-9a-f]{64}$'),
    command_hash char(64) NOT NULL CHECK (command_hash ~ '^[0-9a-f]{64}$'),
    payload jsonb NOT NULL CHECK (jsonb_typeof(payload)='object' AND octet_length(payload::text)<=16384),
    received_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE inventory_return_goods_access (
    audit_id uuid PRIMARY KEY,
    request_id uuid NOT NULL REFERENCES inventory_return_inspection_requests(request_id),
    warehouse_id uuid NOT NULL,
    actor_id uuid NOT NULL,
    action varchar(32) NOT NULL CHECK (action IN ('RETURN_GOODS_READ','RETURN_GOODS_RECEIVE','RETURN_GOODS_RECEIVE_REPLAY')),
    trace_id uuid NOT NULL,
    occurred_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX inventory_return_goods_access_request ON inventory_return_goods_access(request_id,occurred_at);
CREATE FUNCTION inventory_return_goods_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'Return goods custody evidence is immutable'; END $$;
CREATE TRIGGER inventory_return_goods_receipt_guard BEFORE UPDATE OR DELETE ON inventory_return_goods_receipts
FOR EACH ROW EXECUTE FUNCTION inventory_return_goods_immutable();
CREATE TRIGGER inventory_return_goods_access_guard BEFORE UPDATE OR DELETE ON inventory_return_goods_access
FOR EACH ROW EXECUTE FUNCTION inventory_return_goods_immutable();

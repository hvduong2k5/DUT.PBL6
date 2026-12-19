-- Separate append-only metadata for audited reads and original-command replay.
-- Does not grant staff authority or expose physical-completion commands.
CREATE TABLE inventory_return_disposal_access (
    audit_id uuid PRIMARY KEY,
    request_id uuid NOT NULL REFERENCES inventory_return_inspection_requests(request_id),
    warehouse_id uuid NOT NULL CHECK (warehouse_id <> '00000000-0000-0000-0000-000000000000'),
    actor_id uuid NOT NULL CHECK (actor_id <> '00000000-0000-0000-0000-000000000000'),
    action varchar(16) NOT NULL CHECK (action IN ('READ','REPLAY')),
    trace_id uuid NOT NULL CHECK (trace_id <> '00000000-0000-0000-0000-000000000000'),
    occurred_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX inventory_return_disposal_access_request ON inventory_return_disposal_access(request_id,occurred_at);
CREATE TRIGGER disposal_immutable BEFORE UPDATE OR DELETE ON inventory_return_disposal_access
FOR EACH ROW EXECUTE FUNCTION inventory_return_disposal_immutable();
CREATE TRIGGER disposal_no_truncate BEFORE TRUNCATE ON inventory_return_disposal_access
FOR EACH STATEMENT EXECUTE FUNCTION inventory_return_disposal_immutable();

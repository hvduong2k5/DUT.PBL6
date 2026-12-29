CREATE TABLE core_care_return_holds (
    case_id UUID PRIMARY KEY,
    order_id UUID NOT NULL REFERENCES orders(id),
    revision BIGINT NOT NULL CHECK(revision>0),
    active BOOLEAN NOT NULL,
    proof_hash TEXT NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX core_care_return_holds_order ON core_care_return_holds(order_id) WHERE active;
CREATE TABLE core_care_return_hold_inbox (
    event_id UUID PRIMARY KEY,
    proof_hash TEXT NOT NULL,
    case_id UUID NOT NULL,
    order_id UUID NOT NULL REFERENCES orders(id),
    received_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE TRIGGER core_care_return_hold_inbox_immutable BEFORE UPDATE OR DELETE ON core_care_return_hold_inbox
FOR EACH ROW EXECUTE FUNCTION immutable_audit();
CREATE TABLE core_care_return_hold_failures (
    partition_id INTEGER NOT NULL,
    offset_id BIGINT NOT NULL,
    payload_hash TEXT NOT NULL,
    payload_cipher BYTEA NOT NULL,
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(partition_id,offset_id)
);
CREATE TRIGGER core_care_return_hold_failure_immutable BEFORE UPDATE OR DELETE ON core_care_return_hold_failures
FOR EACH ROW EXECUTE FUNCTION immutable_audit();

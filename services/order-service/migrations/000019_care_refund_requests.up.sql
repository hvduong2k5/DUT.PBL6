CREATE TABLE care_refund_requests (
    request_id UUID PRIMARY KEY,
    case_id UUID NOT NULL,
    decision_id UUID NOT NULL UNIQUE,
    order_id UUID NOT NULL REFERENCES orders(id),
    receipt_id UUID NOT NULL REFERENCES receipts(id),
    amount BIGINT NOT NULL CHECK (amount >= 1),
    currency CHAR(3) NOT NULL CHECK (currency = 'VND'),
    request_hash CHAR(64) NOT NULL CHECK (request_hash ~ '^[0-9a-f]{64}$'),
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX care_refund_requests_order ON care_refund_requests(order_id);
CREATE FUNCTION protect_care_refund_request() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'Care refund request evidence is retained'; END $$;
CREATE TRIGGER protect_care_refund_request_row BEFORE UPDATE OR DELETE ON care_refund_requests FOR EACH ROW EXECUTE FUNCTION protect_care_refund_request();
CREATE TRIGGER protect_care_refund_request_truncate BEFORE TRUNCATE ON care_refund_requests FOR EACH STATEMENT EXECUTE FUNCTION protect_care_refund_request();

ALTER TABLE payment_refund_approvals ADD COLUMN care_request_id UUID REFERENCES care_refund_requests(request_id);
CREATE UNIQUE INDEX payment_refund_approvals_live_care_request ON payment_refund_approvals(care_request_id) WHERE care_request_id IS NOT NULL AND state = 'APPROVED';

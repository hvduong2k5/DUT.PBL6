CREATE TABLE campaign_payment_balances (
    order_id uuid PRIMARY KEY,
    campaign_id uuid NOT NULL,
    source_version bigint NOT NULL CHECK (source_version > 0),
    paid_amount bigint NOT NULL CHECK (paid_amount > 0),
    refunded_amount bigint NOT NULL CHECK (refunded_amount BETWEEN 0 AND paid_amount)
);

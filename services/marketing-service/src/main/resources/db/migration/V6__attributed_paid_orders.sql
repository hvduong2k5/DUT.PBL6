CREATE TABLE campaign_paid_orders (
    order_id uuid PRIMARY KEY,
    campaign_id uuid NOT NULL,
    paid_at timestamptz NOT NULL
);
CREATE INDEX campaign_paid_orders_campaign_idx ON campaign_paid_orders (campaign_id);

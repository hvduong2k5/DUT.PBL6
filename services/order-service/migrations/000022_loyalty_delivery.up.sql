CREATE TABLE order_loyalty_deliveries (
 order_id uuid PRIMARY KEY REFERENCES orders(id),
 available_at timestamptz NOT NULL DEFAULT now(),
 attempts integer NOT NULL DEFAULT 0,
 policy_version text,
 done_at timestamptz,
 entry_id uuid UNIQUE,
 points bigint,
 CHECK ((done_at IS NULL AND entry_id IS NULL AND points IS NULL) OR
        (done_at IS NOT NULL AND points IS NOT NULL AND
         ((points=0 AND entry_id IS NULL) OR (points>0 AND entry_id IS NOT NULL))))
);
CREATE INDEX pending_order_loyalty ON order_loyalty_deliveries(available_at, order_id) WHERE done_at IS NULL;

-- Capture new completions atomically, including while delivery is disabled.
CREATE FUNCTION enqueue_order_loyalty() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 INSERT INTO order_loyalty_deliveries(order_id)
 SELECT id FROM orders WHERE id=NEW.order_id AND cohort='order-core-1'
 AND customer_id IS NOT NULL AND subtotal>merchandise_discount;
 RETURN NEW;
END
$$;
CREATE TRIGGER completed_order_loyalty AFTER INSERT ON order_milestones
 FOR EACH ROW WHEN (NEW.kind='COMPLETED') EXECUTE FUNCTION enqueue_order_loyalty();

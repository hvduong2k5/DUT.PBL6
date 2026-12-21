ALTER TABLE coupons ADD COLUMN assigned_customer_id TEXT
    CHECK (assigned_customer_id IS NULL OR btrim(assigned_customer_id) <> '');

-- Never turn a private offer into a public offer on rollback.
UPDATE coupons SET status='ARCHIVED' WHERE assigned_customer_id IS NOT NULL;
ALTER TABLE coupons DROP COLUMN assigned_customer_id;

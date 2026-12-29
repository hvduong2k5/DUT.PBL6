DO $$ BEGIN
    IF EXISTS(SELECT 1 FROM inventory_return_goods_receipts) OR EXISTS(SELECT 1 FROM inventory_return_goods_access) THEN
        RAISE EXCEPTION 'Retained return goods custody/audit evidence prevents rollback';
    END IF;
END $$;
DROP TABLE inventory_return_goods_access;
DROP TABLE inventory_return_goods_receipts;
DROP FUNCTION inventory_return_goods_immutable();

DO $$ BEGIN
    IF EXISTS(SELECT 1 FROM inventory_return_disposal_deliveries WHERE status <> 'PENDING' OR attempts > 0) THEN
        RAISE EXCEPTION 'Cannot discard retained disposal delivery evidence';
    END IF;
END $$;
DROP TABLE inventory_return_disposal_deliveries;

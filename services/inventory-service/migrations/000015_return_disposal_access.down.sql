DO $$ BEGIN
    IF EXISTS(SELECT 1 FROM inventory_return_disposal_access) THEN
        RAISE EXCEPTION 'Cannot discard retained disposal access evidence';
    END IF;
END $$;
DROP TABLE inventory_return_disposal_access;

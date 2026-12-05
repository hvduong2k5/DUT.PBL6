DO $$ BEGIN
    IF EXISTS(SELECT 1 FROM inventory_return_examinations)
       OR EXISTS(SELECT 1 FROM inventory_return_inspection_access)
       OR EXISTS(SELECT 1 FROM inventory_return_inspection_outbox) THEN
        RAISE EXCEPTION 'Retained return examination/audit/event evidence prevents rollback';
    END IF;
END $$;
DROP TABLE inventory_return_inspection_outbox;
DROP TABLE inventory_return_inspection_access;
DROP TABLE inventory_return_examinations;
DROP FUNCTION inventory_return_examination_immutable();

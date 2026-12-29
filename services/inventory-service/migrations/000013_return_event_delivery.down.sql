DO $$ BEGIN
    IF EXISTS(SELECT 1 FROM inventory_return_event_deliveries)
       OR EXISTS(SELECT 1 FROM inventory_return_inspection_outbox) THEN
        RAISE EXCEPTION 'Retained return event delivery evidence prevents rollback';
    END IF;
END $$;
DROP TABLE inventory_return_event_deliveries;

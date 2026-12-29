DO $$ BEGIN
    IF EXISTS(SELECT 1 FROM inventory_return_disposal_results) THEN
        RAISE EXCEPTION 'Cannot discard retained disposal results';
    END IF;
END $$;
DROP TRIGGER disposal_result_required ON inventory_return_disposal_completions;
DROP FUNCTION inventory_return_disposal_result_required();
DROP TABLE inventory_return_disposal_results;

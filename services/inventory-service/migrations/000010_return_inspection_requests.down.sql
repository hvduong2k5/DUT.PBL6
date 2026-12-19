DO $$ BEGIN
  IF EXISTS(SELECT 1 FROM inventory_return_inspection_requests) THEN
    RAISE EXCEPTION 'Retained inspection requests require reconciliation; rollback refused';
  END IF;
END $$;
DROP TABLE inventory_return_inspection_requests;
DROP FUNCTION inventory_inspection_request_immutable();

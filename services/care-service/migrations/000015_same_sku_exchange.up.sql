BEGIN;
-- A downgrade refuses to strand existing exchanges.
ALTER TABLE return_cases DROP CONSTRAINT return_cases_requested_resolution_check;
ALTER TABLE return_cases ADD CONSTRAINT return_cases_requested_resolution_check
    CHECK (requested_resolution IN ('RETURN_AND_REFUND', 'REFUND_WITHOUT_RETURN', 'EXCHANGE_SAME_SKU'));
COMMIT;

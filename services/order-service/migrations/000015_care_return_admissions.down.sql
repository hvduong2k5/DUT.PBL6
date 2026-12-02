BEGIN;
DO $$ BEGIN
    IF EXISTS(SELECT 1 FROM core_care_return_admissions) THEN
        RAISE EXCEPTION 'Preserve and reconcile Care admission evidence before downgrade';
    END IF;
END $$;
DROP TABLE core_care_return_admissions;
DROP FUNCTION protect_care_return_admission();
COMMIT;

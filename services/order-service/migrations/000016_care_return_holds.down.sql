BEGIN;
DO $$ BEGIN
    IF EXISTS(SELECT 1 FROM core_care_return_holds WHERE active) THEN
        RAISE EXCEPTION 'Reconcile active Care holds before downgrade';
    END IF;
    IF EXISTS(SELECT 1 FROM core_care_return_hold_failures) THEN
        RAISE EXCEPTION 'Export and reconcile parked Care records before downgrade';
    END IF;
END $$;
DROP TABLE core_care_return_hold_inbox;
DROP TABLE core_care_return_hold_failures;
DROP TABLE core_care_return_holds;
COMMIT;

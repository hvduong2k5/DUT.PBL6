BEGIN;
DO $$ BEGIN
    IF EXISTS(SELECT 1 FROM return_hold_revisions) THEN
        RAISE EXCEPTION 'Reconcile published return hold revisions before downgrade';
    END IF;
END $$;
DROP TABLE return_hold_revisions;
DROP FUNCTION immutable_return_hold_revision();
COMMIT;

BEGIN;

-- Published references must never be silently downgraded to mutable uploads.
DO $$ BEGIN
    IF EXISTS (SELECT 1 FROM media_finalizations WHERE state = 'PUBLISHED') THEN
        RAISE EXCEPTION 'Published media requires an explicit rollback reconciliation';
    END IF;
END $$;
DROP TABLE media_finalizations;

COMMIT;

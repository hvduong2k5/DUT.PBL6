BEGIN;
DO $$ BEGIN
IF EXISTS(SELECT 1 FROM return_examination_inbox) OR EXISTS(SELECT 1 FROM return_examination_rejections) OR EXISTS(SELECT 1 FROM return_examination_observations) THEN
RAISE EXCEPTION 'Retained examination inbox or observations prevent rollback';
END IF;
END $$;
DROP TABLE return_examination_observations;
DROP TABLE return_examination_rejections;
DROP TABLE return_examination_inbox;
DROP FUNCTION immutable_return_examination_observation();
DROP FUNCTION protect_return_examination_inbox();
COMMIT;

BEGIN;
DO $$ BEGIN
IF EXISTS(SELECT 1 FROM return_disposal_inbox) OR EXISTS(SELECT 1 FROM return_disposal_rejections) OR EXISTS(SELECT 1 FROM return_disposal_observations) THEN
RAISE EXCEPTION 'Retained disposal inbox or observations prevent rollback';
END IF;
END $$;
DROP TABLE return_disposal_observations;
DROP TABLE return_disposal_rejections;
DROP TABLE return_disposal_inbox;
DROP FUNCTION immutable_return_disposal_observation();
DROP FUNCTION protect_return_disposal_inbox();
COMMIT;

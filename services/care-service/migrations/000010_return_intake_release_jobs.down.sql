BEGIN;
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM return_intake_release_jobs) THEN
  RAISE EXCEPTION 'Cannot roll back retained Return release jobs';
 END IF;
END $$;
DROP TABLE return_intake_release_jobs;
DROP FUNCTION protect_return_intake_release_job();
COMMIT;

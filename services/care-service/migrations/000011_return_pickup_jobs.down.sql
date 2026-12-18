BEGIN;
DO $$ BEGIN
 IF EXISTS (SELECT 1 FROM return_pickup_jobs) THEN
  RAISE EXCEPTION 'Reconcile and retain pickup jobs before rollback';
 END IF;
END $$;
DROP TABLE return_pickup_jobs;
DROP FUNCTION protect_return_pickup_job();
COMMIT;

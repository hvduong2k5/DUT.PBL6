BEGIN;
CREATE TABLE return_pickup_jobs (
 case_id UUID PRIMARY KEY REFERENCES return_cases(id),
 decision_id UUID NOT NULL UNIQUE REFERENCES return_decisions(id),
 status VARCHAR(24) NOT NULL DEFAULT 'PENDING' CHECK(status IN ('PENDING','CONFIRMED','REVIEW_REQUIRED')),
 version INTEGER NOT NULL DEFAULT 1 CHECK(version>0),
 attempts INTEGER NOT NULL DEFAULT 0 CHECK(attempts BETWEEN 0 AND 8),
 next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 lease_id UUID,
 lease_until TIMESTAMPTZ,
 failure_code VARCHAR(32) CHECK(failure_code IN ('SHIPPING_UNAVAILABLE','SHIPPING_CONFLICT','RETRY_EXHAUSTED')),
 confirmed_at TIMESTAMPTZ,
 created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 CHECK((lease_id IS NULL)=(lease_until IS NULL)),
 CHECK(status='PENDING' OR lease_id IS NULL),
 CHECK((status='CONFIRMED')=(confirmed_at IS NOT NULL))
);
CREATE INDEX return_pickup_jobs_due ON return_pickup_jobs(next_attempt_at) WHERE status='PENDING';
CREATE FUNCTION protect_return_pickup_job() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP<>'UPDATE' THEN RAISE EXCEPTION 'Return pickup jobs are retained'; END IF;
 IF ROW(NEW.case_id,NEW.decision_id,NEW.created_at) IS DISTINCT FROM ROW(OLD.case_id,OLD.decision_id,OLD.created_at)
 OR OLD.status='CONFIRMED' OR NEW.version<>OLD.version+1 THEN
  RAISE EXCEPTION 'Return pickup job identity and terminal result are immutable';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER return_pickup_job_guard BEFORE UPDATE OR DELETE ON return_pickup_jobs
 FOR EACH ROW EXECUTE FUNCTION protect_return_pickup_job();
CREATE TRIGGER return_pickup_job_no_truncate BEFORE TRUNCATE ON return_pickup_jobs
 FOR EACH STATEMENT EXECUTE FUNCTION protect_return_pickup_job();
-- No historical backfill: old approvals require reconciliation before enqueue.
COMMIT;

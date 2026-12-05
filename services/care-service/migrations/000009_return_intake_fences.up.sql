BEGIN;
LOCK TABLE return_create_intents, return_cases IN SHARE ROW EXCLUSIVE MODE;
-- A real row update, rather than only an advisory lock, serializes even stale
-- REPEATABLE READ/SERIALIZABLE snapshots. Terminal outcomes are never reopened.
CREATE TABLE return_intake_fences (
 case_id UUID PRIMARY KEY REFERENCES return_create_intents(case_id),
 state VARCHAR(20) NOT NULL CHECK(state IN ('OPEN','CASE_COMMITTED','CANCELLED'))
);
INSERT INTO return_intake_fences(case_id,state)
 SELECT i.case_id,CASE WHEN c.id IS NULL THEN 'OPEN' ELSE 'CASE_COMMITTED' END
 FROM return_create_intents i LEFT JOIN return_cases c ON c.id=i.case_id;

CREATE TABLE return_intake_cancellations (
 case_id UUID PRIMARY KEY REFERENCES return_intake_fences(case_id),
 actor_id UUID NOT NULL CHECK(actor_id<>'00000000-0000-0000-0000-000000000000'),
 reason TEXT NOT NULL CHECK(length(btrim(reason)) BETWEEN 1 AND 2000),
 key_hash CHAR(64) NOT NULL CHECK(key_hash ~ '^[0-9a-f]{64}$'),
 created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE FUNCTION immutable_return_intake_cancellation() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'Return intake cancellations are retained and immutable'; END $$;
CREATE TRIGGER return_intake_cancellation_immutable BEFORE UPDATE OR DELETE ON return_intake_cancellations
 FOR EACH ROW EXECUTE FUNCTION immutable_return_intake_cancellation();
CREATE TRIGGER return_intake_cancellation_no_truncate BEFORE TRUNCATE ON return_intake_cancellations
 FOR EACH STATEMENT EXECUTE FUNCTION immutable_return_intake_cancellation();

CREATE FUNCTION guard_return_intake_fence() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP<>'UPDATE' THEN
  RAISE EXCEPTION 'Return intake fences are retained';
 END IF;
 IF NEW.case_id<>OLD.case_id OR OLD.state<>'OPEN' OR NEW.state NOT IN ('CASE_COMMITTED','CANCELLED') THEN
  RAISE EXCEPTION 'Return intake fence transition is invalid';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER return_intake_fence_guard BEFORE UPDATE OR DELETE ON return_intake_fences
 FOR EACH ROW EXECUTE FUNCTION guard_return_intake_fence();
CREATE TRIGGER return_intake_fence_no_truncate BEFORE TRUNCATE ON return_intake_fences
 FOR EACH STATEMENT EXECUTE FUNCTION guard_return_intake_fence();

CREATE FUNCTION initialize_return_intake_fence() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF EXISTS(SELECT 1 FROM return_cases WHERE id=NEW.case_id) THEN
  RAISE EXCEPTION 'Cannot prepare an intake for an existing case';
 END IF;
 INSERT INTO return_intake_fences(case_id,state) VALUES(NEW.case_id,'OPEN');
 RETURN NEW;
END $$;
CREATE TRIGGER return_intake_fence_initialize AFTER INSERT ON return_create_intents
 FOR EACH ROW EXECUTE FUNCTION initialize_return_intake_fence();

CREATE FUNCTION claim_return_intake_fence() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_TABLE_NAME='return_cases' THEN
  IF NOT EXISTS(SELECT 1 FROM return_create_intents WHERE case_id=NEW.id) THEN
   RETURN NEW; -- Legacy cases have no admitted intent and cannot be cancelled here.
  END IF;
  UPDATE return_intake_fences SET state='CASE_COMMITTED' WHERE case_id=NEW.id AND state='OPEN';
 ELSE
  UPDATE return_intake_fences SET state='CANCELLED' WHERE case_id=NEW.case_id AND state='OPEN';
 END IF;
 IF NOT FOUND THEN
  RAISE EXCEPTION 'Return intake already has a terminal outcome' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER return_case_intake_fence BEFORE INSERT ON return_cases
 FOR EACH ROW EXECUTE FUNCTION claim_return_intake_fence();
CREATE TRIGGER return_cancel_intake_fence BEFORE INSERT ON return_intake_cancellations
 FOR EACH ROW EXECUTE FUNCTION claim_return_intake_fence();
COMMIT;

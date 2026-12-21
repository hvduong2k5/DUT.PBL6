BEGIN;
CREATE TABLE return_disposal_inbox (
    event_id uuid PRIMARY KEY,
    payload_hash char(64) NOT NULL CHECK(payload_hash ~ '^[0-9a-f]{64}$'),
    payload jsonb NOT NULL CHECK(jsonb_typeof(payload)='object' AND octet_length(payload::text)<=32768),
    status varchar(16) NOT NULL DEFAULT 'PENDING' CHECK(status IN ('PENDING','APPLIED','REJECTED')),
    attempts integer NOT NULL DEFAULT 0 CHECK(attempts BETWEEN 0 AND 8),
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    failure_code varchar(40),
    received_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    processed_at timestamptz,
    CHECK((status='PENDING')=(processed_at IS NULL)),
    CHECK(status<>'PENDING' OR attempts<8)
);
CREATE INDEX return_disposal_pending ON return_disposal_inbox(next_attempt_at,event_id) WHERE status='PENDING';
CREATE TABLE return_disposal_rejections (
    topic varchar(100) NOT NULL CHECK(topic='inventory.return-dispositions.v1'),
    partition_id integer NOT NULL CHECK(partition_id>=0),
    offset_id bigint NOT NULL CHECK(offset_id>=0),
    content_hash char(64) NOT NULL CHECK(content_hash ~ '^[0-9a-f]{64}$'),
    failure_code varchar(40) NOT NULL CHECK(failure_code IN ('INVALID_EVENT','KEY_MISMATCH','EVENT_ID_COLLISION')),
    received_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(topic,partition_id,offset_id)
);
-- One immutable observation per Inventory completion (proposal). A case may have several
-- when disposal of the remaining custody is planned later. Care records what Inventory
-- attested; it never advances stock, refund or case state from it.
CREATE TABLE return_disposal_observations (
    proposal_id uuid PRIMARY KEY,
    inspection_id uuid NOT NULL REFERENCES return_examination_observations(inspection_id),
    case_id uuid NOT NULL REFERENCES return_cases(id),
    decision_id uuid NOT NULL REFERENCES return_decisions(id),
    event_id uuid NOT NULL UNIQUE REFERENCES return_disposal_inbox(event_id),
    revision integer NOT NULL CHECK(revision>0),
    payload jsonb NOT NULL CHECK(jsonb_typeof(payload)='object' AND octet_length(payload::text)<=32768),
    occurred_at timestamptz NOT NULL,
    projected_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX return_disposal_observation_case ON return_disposal_observations(case_id,occurred_at);
CREATE FUNCTION protect_return_disposal_inbox() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP <> 'UPDATE' THEN RAISE EXCEPTION 'Return disposal inbox evidence is retained'; END IF;
    IF NEW.event_id IS DISTINCT FROM OLD.event_id OR NEW.payload_hash IS DISTINCT FROM OLD.payload_hash
       OR NEW.payload IS DISTINCT FROM OLD.payload OR NEW.received_at IS DISTINCT FROM OLD.received_at
       OR (OLD.status <> 'PENDING' AND NEW IS DISTINCT FROM OLD) THEN
        RAISE EXCEPTION 'Return disposal inbox identity and terminal evidence are immutable';
    END IF;
    RETURN NEW;
END $$;
CREATE FUNCTION immutable_return_disposal_observation() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'Return disposal observations and rejections are retained and immutable'; END $$;
CREATE TRIGGER return_disposal_inbox_guard BEFORE UPDATE OR DELETE ON return_disposal_inbox FOR EACH ROW EXECUTE FUNCTION protect_return_disposal_inbox();
CREATE TRIGGER return_disposal_inbox_no_truncate BEFORE TRUNCATE ON return_disposal_inbox FOR EACH STATEMENT EXECUTE FUNCTION protect_return_disposal_inbox();
CREATE TRIGGER return_disposal_observation_guard BEFORE UPDATE OR DELETE ON return_disposal_observations FOR EACH ROW EXECUTE FUNCTION immutable_return_disposal_observation();
CREATE TRIGGER return_disposal_observation_no_truncate BEFORE TRUNCATE ON return_disposal_observations FOR EACH STATEMENT EXECUTE FUNCTION immutable_return_disposal_observation();
CREATE TRIGGER return_disposal_rejection_guard BEFORE UPDATE OR DELETE ON return_disposal_rejections FOR EACH ROW EXECUTE FUNCTION immutable_return_disposal_observation();
CREATE TRIGGER return_disposal_rejection_no_truncate BEFORE TRUNCATE ON return_disposal_rejections FOR EACH STATEMENT EXECUTE FUNCTION immutable_return_disposal_observation();
COMMIT;

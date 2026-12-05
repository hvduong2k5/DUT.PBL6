-- Inactive warehouse return-disposal evidence. No API, stock write or publisher.
CREATE TABLE inventory_return_disposal_commands (
    command_id uuid PRIMARY KEY,
    request_id uuid NOT NULL REFERENCES inventory_return_inspection_requests(request_id),
    warehouse_id uuid NOT NULL CHECK (warehouse_id <> '00000000-0000-0000-0000-000000000000'),
    actor_id uuid NOT NULL CHECK (actor_id <> '00000000-0000-0000-0000-000000000000'),
    action varchar(16) NOT NULL CHECK (action IN ('PROPOSE','APPROVE','REJECT','COMPLETE')),
    key_hash char(64) NOT NULL CHECK (key_hash ~ '^[0-9a-f]{64}$'),
    command_hash char(64) NOT NULL CHECK (command_hash ~ '^[0-9a-f]{64}$'),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE(actor_id,key_hash)
);
CREATE TABLE inventory_return_disposal_proposals (
    proposal_id uuid PRIMARY KEY,
    command_id uuid NOT NULL UNIQUE REFERENCES inventory_return_disposal_commands(command_id),
    inspection_id uuid NOT NULL REFERENCES inventory_return_examinations(inspection_id),
    revision integer NOT NULL CHECK (revision>0),
    lines jsonb NOT NULL CHECK (jsonb_typeof(lines)='array' AND jsonb_array_length(lines) BETWEEN 1 AND 50 AND octet_length(lines::text)<=16384),
    reason text NOT NULL CHECK (reason=btrim(reason) AND octet_length(reason) BETWEEN 1 AND 1000),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE(inspection_id,revision)
);
CREATE TABLE inventory_return_disposal_decisions (
    decision_id uuid PRIMARY KEY,
    command_id uuid NOT NULL UNIQUE REFERENCES inventory_return_disposal_commands(command_id),
    proposal_id uuid NOT NULL UNIQUE REFERENCES inventory_return_disposal_proposals(proposal_id),
    approved boolean NOT NULL,
    reason text NOT NULL CHECK (reason=btrim(reason) AND octet_length(reason) BETWEEN 1 AND 1000),
    decided_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE inventory_return_disposal_completions (
    completion_id uuid PRIMARY KEY,
    command_id uuid NOT NULL UNIQUE REFERENCES inventory_return_disposal_commands(command_id),
    proposal_id uuid NOT NULL UNIQUE REFERENCES inventory_return_disposal_proposals(proposal_id),
    record_reference text NOT NULL CHECK (record_reference=btrim(record_reference) AND octet_length(record_reference) BETWEEN 1 AND 200),
    reason text NOT NULL CHECK (reason=btrim(reason) AND octet_length(reason) BETWEEN 1 AND 1000),
    occurred_at timestamptz NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE inventory_return_disposal_audit (
    audit_id uuid PRIMARY KEY,
    command_id uuid NOT NULL UNIQUE REFERENCES inventory_return_disposal_commands(command_id),
    trace_id uuid NOT NULL CHECK (trace_id <> '00000000-0000-0000-0000-000000000000'),
    occurred_at timestamptz NOT NULL DEFAULT clock_timestamp()
);

CREATE FUNCTION inventory_return_disposal_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'Return disposal command and handling evidence is immutable'; END $$;
DO $$ DECLARE name text; BEGIN
    FOREACH name IN ARRAY ARRAY['commands','proposals','decisions','completions','audit'] LOOP
        EXECUTE format('CREATE TRIGGER disposal_immutable BEFORE UPDATE OR DELETE ON inventory_return_disposal_%I FOR EACH ROW EXECUTE FUNCTION inventory_return_disposal_immutable()',name);
        EXECUTE format('CREATE TRIGGER disposal_no_truncate BEFORE TRUNCATE ON inventory_return_disposal_%I FOR EACH STATEMENT EXECUTE FUNCTION inventory_return_disposal_immutable()',name);
    END LOOP;
END $$;

CREATE FUNCTION inventory_return_disposal_proposal_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE c record; e record; last_revision integer; line jsonb; expected jsonb;
        quantity bigint; prior bigint; total bigint:=0;
BEGIN
    SELECT * INTO STRICT c FROM inventory_return_disposal_commands WHERE command_id=NEW.command_id;
    IF c.action<>'PROPOSE' THEN RAISE EXCEPTION 'Wrong disposal command action'; END IF;
    -- Same request lock as existing custody/examination writers; no stock locks.
    PERFORM pg_advisory_xact_lock(hashtextextended(c.request_id::text,2043));
    SELECT x.*,g.payload AS receipt_payload INTO STRICT e
      FROM inventory_return_examinations x JOIN inventory_return_goods_receipts g ON g.receipt_id=x.receipt_id
      WHERE x.inspection_id=NEW.inspection_id AND x.request_id=c.request_id
        AND x.warehouse_id=c.warehouse_id AND g.warehouse_id=c.warehouse_id
        AND x.payload->>'scope_hash'=g.payload->>'scope_hash'
        AND x.payload->>'goods_receipt_id'=g.receipt_id::text;
    IF NEW.created_at<e.recorded_at OR NEW.created_at>clock_timestamp()+interval '1 minute' THEN RAISE EXCEPTION 'Invalid disposal proposal time'; END IF;
    SELECT coalesce(max(revision),0) INTO last_revision FROM inventory_return_disposal_proposals WHERE inspection_id=NEW.inspection_id;
    IF last_revision=2147483647 OR NEW.revision<>last_revision+1 THEN RAISE EXCEPTION 'Stale disposal proposal revision'; END IF;
    IF EXISTS(SELECT 1 FROM inventory_return_disposal_proposals p
        LEFT JOIN inventory_return_disposal_decisions d ON d.proposal_id=p.proposal_id
        LEFT JOIN inventory_return_disposal_completions f ON f.proposal_id=p.proposal_id
        WHERE p.inspection_id=NEW.inspection_id AND f.proposal_id IS NULL AND (d.approved IS NULL OR d.approved)) THEN
        RAISE EXCEPTION 'Unresolved disposal proposal';
    END IF;
    IF jsonb_array_length(NEW.lines)<>jsonb_array_length(e.payload->'lines')
       OR (SELECT count(DISTINCT l->>'case_line_id') FROM jsonb_array_elements(NEW.lines) l)<>jsonb_array_length(NEW.lines) THEN
        RAISE EXCEPTION 'Incomplete or duplicate disposal lines';
    END IF;
    FOR line IN SELECT * FROM jsonb_array_elements(NEW.lines) LOOP
        IF jsonb_typeof(line)<>'object' OR NOT(line ?& ARRAY['case_line_id','quantity'])
           OR (SELECT count(*) FROM jsonb_object_keys(line))<>2
           OR jsonb_typeof(line->'case_line_id')<>'string'
           OR (line->>'case_line_id')::uuid::text<>line->>'case_line_id'
           OR jsonb_typeof(line->'quantity')<>'number' OR line->>'quantity' !~ '^(0|[1-9][0-9]*)$' THEN
            RAISE EXCEPTION 'Invalid disposal line';
        END IF;
        quantity:=(line->>'quantity')::bigint;
        IF quantity>2147483647 THEN RAISE EXCEPTION 'Disposal quantity overflow'; END IF;
        SELECT l INTO STRICT expected FROM jsonb_array_elements(e.receipt_payload->'lines') l WHERE l->>'case_line_id'=line->>'case_line_id';
        SELECT coalesce(sum((l->>'quantity')::bigint),0) INTO prior
          FROM inventory_return_disposal_completions f JOIN inventory_return_disposal_proposals p ON p.proposal_id=f.proposal_id
          CROSS JOIN LATERAL jsonb_array_elements(p.lines) l
          WHERE p.inspection_id=NEW.inspection_id AND l->>'case_line_id'=line->>'case_line_id';
        IF quantity+prior>(expected->>'received_quantity')::bigint THEN RAISE EXCEPTION 'Disposal exceeds retained custody'; END IF;
        total:=total+quantity;
    END LOOP;
    IF total=0 THEN RAISE EXCEPTION 'Positive disposal quantity required'; END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER disposal_proposal_check BEFORE INSERT ON inventory_return_disposal_proposals
FOR EACH ROW EXECUTE FUNCTION inventory_return_disposal_proposal_guard();

CREATE FUNCTION inventory_return_disposal_decision_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE c record; proposer record;
BEGIN
    SELECT * INTO STRICT c FROM inventory_return_disposal_commands WHERE command_id=NEW.command_id;
    PERFORM pg_advisory_xact_lock(hashtextextended(c.request_id::text,2043));
    SELECT pc.*,p.created_at AS proposed_at INTO STRICT proposer FROM inventory_return_disposal_proposals p
      JOIN inventory_return_disposal_commands pc ON pc.command_id=p.command_id WHERE p.proposal_id=NEW.proposal_id;
    IF c.action<>(CASE WHEN NEW.approved THEN 'APPROVE' ELSE 'REJECT' END)
       OR c.request_id<>proposer.request_id OR c.warehouse_id<>proposer.warehouse_id OR c.actor_id=proposer.actor_id
       OR NEW.decided_at<proposer.proposed_at OR NEW.decided_at>clock_timestamp()+interval '1 minute' THEN
        RAISE EXCEPTION 'Wrong disposal decision scope or self approval';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER disposal_decision_check BEFORE INSERT ON inventory_return_disposal_decisions
FOR EACH ROW EXECUTE FUNCTION inventory_return_disposal_decision_guard();

CREATE FUNCTION inventory_return_disposal_completion_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE c record; proposer record; decision_time timestamptz;
BEGIN
    SELECT * INTO STRICT c FROM inventory_return_disposal_commands WHERE command_id=NEW.command_id;
    PERFORM pg_advisory_xact_lock(hashtextextended(c.request_id::text,2043));
    SELECT pc.* INTO STRICT proposer FROM inventory_return_disposal_proposals p
      JOIN inventory_return_disposal_commands pc ON pc.command_id=p.command_id WHERE p.proposal_id=NEW.proposal_id;
    SELECT decided_at INTO STRICT decision_time FROM inventory_return_disposal_decisions WHERE proposal_id=NEW.proposal_id AND approved;
    IF c.action<>'COMPLETE' OR c.request_id<>proposer.request_id OR c.warehouse_id<>proposer.warehouse_id
       OR c.actor_id<>proposer.actor_id OR NEW.occurred_at<decision_time OR NEW.occurred_at>NEW.recorded_at
       OR NEW.recorded_at>clock_timestamp()+interval '1 minute' THEN
        RAISE EXCEPTION 'Wrong disposal execution scope, actor or time';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER disposal_completion_check BEFORE INSERT ON inventory_return_disposal_completions
FOR EACH ROW EXECUTE FUNCTION inventory_return_disposal_completion_guard();

-- Evidence and its private audit must commit together, even for direct SQL users.
CREATE FUNCTION inventory_return_disposal_command_complete() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NOT EXISTS(SELECT 1 FROM inventory_return_disposal_audit WHERE command_id=NEW.command_id)
       OR (NEW.action='PROPOSE' AND NOT EXISTS(SELECT 1 FROM inventory_return_disposal_proposals WHERE command_id=NEW.command_id))
       OR (NEW.action IN ('APPROVE','REJECT') AND NOT EXISTS(SELECT 1 FROM inventory_return_disposal_decisions WHERE command_id=NEW.command_id))
       OR (NEW.action='COMPLETE' AND NOT EXISTS(SELECT 1 FROM inventory_return_disposal_completions WHERE command_id=NEW.command_id)) THEN
        RAISE EXCEPTION 'Incomplete disposal command or missing audit';
    END IF;
    RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER disposal_command_complete AFTER INSERT ON inventory_return_disposal_commands
DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION inventory_return_disposal_command_complete();

-- Audit Plane storage (audit_db).
-- Append-only ledger for CloudEvents of type vn.omama.audit.record.v1 plus the
-- per-entity hash-chain bookkeeping used by audit.append_event(jsonb).
-- Run as the migration/owner role, e.g.:
--   psql -v ON_ERROR_STOP=1 -d audit_db -f 001_audit_schema.sql

CREATE SCHEMA IF NOT EXISTS audit;

-- One immutable row per consumed audit event. raw_event keeps the complete
-- CloudEvent so a record can always be reprocessed or re-verified.
CREATE TABLE IF NOT EXISTS audit.audit_entries (
    event_id            text PRIMARY KEY,
    spec_version        text NOT NULL,
    event_type          text NOT NULL CHECK (event_type = 'vn.omama.audit.record.v1'),
    source              text NOT NULL,
    subject             text NOT NULL,
    occurred_at         timestamptz NOT NULL,
    received_at         timestamptz NOT NULL DEFAULT now(),
    traceparent         text,
    actor_id            text NOT NULL,
    actor_role          text,
    ip_address          text,
    action              text NOT NULL,
    outcome             text CHECK (outcome IN ('SUCCESS', 'DENIED', 'FAILED')),
    entity_type         text NOT NULL,
    entity_id           text NOT NULL,
    before_state        jsonb,
    after_state         jsonb,
    change_reason       text,
    request_id          text,
    sequence            bigint CHECK (sequence >= 0),
    prev_entity_hash    text,
    current_entity_hash text,
    raw_event           jsonb NOT NULL
);

-- Last known link of the hash chain for one entity. This table is mutable
-- state owned by audit.append_event; it is not part of the append-only ledger.
CREATE TABLE IF NOT EXISTS audit.hash_chain_segments (
    entity_type   text NOT NULL,
    entity_id     text NOT NULL,
    last_sequence bigint NOT NULL DEFAULT 0 CHECK (last_sequence >= 0),
    last_hash     text NOT NULL CHECK (last_hash ~ '^[0-9a-f]{64}$'),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (entity_type, entity_id)
);

-- Hash-chain violations are preserved as evidence before the connector
-- dead-letters the offending event.
CREATE TABLE IF NOT EXISTS audit.chain_conflicts (
    conflict_id       bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    event_id          text,
    entity_type       text NOT NULL,
    entity_id         text NOT NULL,
    sequence          bigint,
    expected_prev_hash text,
    actual_prev_hash  text,
    detected_at       timestamptz NOT NULL DEFAULT now(),
    raw_event         jsonb
);

CREATE INDEX IF NOT EXISTS audit_entries_actor_idx
    ON audit.audit_entries (actor_id);
CREATE INDEX IF NOT EXISTS audit_entries_entity_sequence_idx
    ON audit.audit_entries (entity_type, entity_id, sequence);
CREATE INDEX IF NOT EXISTS audit_entries_occurred_at_idx
    ON audit.audit_entries (occurred_at);
CREATE INDEX IF NOT EXISTS audit_entries_action_idx
    ON audit.audit_entries (action);
CREATE INDEX IF NOT EXISTS audit_entries_outcome_idx
    ON audit.audit_entries (outcome);
-- Sequence is optional for producers that do not maintain a local chain, so
-- the uniqueness guarantee only applies to rows that carry one.
CREATE UNIQUE INDEX IF NOT EXISTS audit_entries_entity_sequence_uniq
    ON audit.audit_entries (entity_type, entity_id, sequence)
    WHERE sequence IS NOT NULL;

-- The ledger tables (audit_entries and chain_conflicts) are append-only. The
-- hash_chain_segments table is deliberately excluded because append_event
-- advances it inside the same transaction.
CREATE OR REPLACE FUNCTION audit.reject_mutation() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION '% is append-only; % is not allowed', TG_TABLE_NAME, TG_OP
        USING ERRCODE = '42501';
END;
$$;

DROP TRIGGER IF EXISTS audit_entries_append_only ON audit.audit_entries;
CREATE TRIGGER audit_entries_append_only
    BEFORE UPDATE OR DELETE ON audit.audit_entries
    FOR EACH ROW EXECUTE FUNCTION audit.reject_mutation();

DROP TRIGGER IF EXISTS chain_conflicts_append_only ON audit.chain_conflicts;
CREATE TRIGGER chain_conflicts_append_only
    BEFORE UPDATE OR DELETE ON audit.chain_conflicts
    FOR EACH ROW EXECUTE FUNCTION audit.reject_mutation();

-- Validates the CloudEvent envelope and the data fields required by
-- packages/events/schemas/audit/v1/audit_record.event.json, serialises the
-- hash chain per entity, stores the event once and advances the chain segment.
-- A mismatch is recorded in chain_conflicts and raised so the connector routes
-- the message to the dead-letter topic instead of dropping it.
CREATE OR REPLACE FUNCTION audit.append_event(p_event jsonb) RETURNS void
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = audit, pg_catalog
AS $$
DECLARE
    v_data            jsonb;
    v_id              text;
    v_entity_type     text;
    v_entity_id       text;
    v_sequence        bigint;
    v_prev_hash       text;
    v_current_hash    text;
    v_last_sequence   bigint;
    v_last_hash       text;
    v_inserted        integer;
BEGIN
    IF p_event IS NULL OR jsonb_typeof(p_event) <> 'object' THEN
        RAISE EXCEPTION 'audit event must be a JSON object' USING ERRCODE = '22023';
    END IF;
    v_data := p_event -> 'data';
    IF COALESCE(p_event ->> 'specversion', '') <> '1.0'
       OR COALESCE(p_event ->> 'id', '') = ''
       OR COALESCE(p_event ->> 'source', '') = ''
       OR COALESCE(p_event ->> 'subject', '') = ''
       OR COALESCE(p_event ->> 'time', '') = ''
       OR COALESCE(p_event ->> 'datacontenttype', '') <> 'application/json'
       OR COALESCE(p_event ->> 'traceparent', '') = ''
       OR p_event ->> 'type' IS DISTINCT FROM 'vn.omama.audit.record.v1'
       OR jsonb_typeof(v_data) <> 'object' THEN
        RAISE EXCEPTION 'invalid audit CloudEvent envelope' USING ERRCODE = '22023';
    END IF;
    IF COALESCE(v_data ->> 'actor_id', '') = ''
       OR NOT (v_data ? 'actor_role')
       OR NOT (v_data ? 'ip_address')
       OR COALESCE(v_data ->> 'action', '') = ''
       OR COALESCE(v_data ->> 'entity_type', '') = ''
       OR COALESCE(v_data ->> 'entity_id', '') = ''
       OR jsonb_typeof(v_data -> 'before_state') <> 'object'
       OR jsonb_typeof(v_data -> 'after_state') <> 'object'
       OR COALESCE(v_data ->> 'current_entity_hash', '') !~ '^[0-9a-fA-F]{64}$' THEN
        RAISE EXCEPTION 'invalid audit event data fields' USING ERRCODE = '22023';
    END IF;

    v_id := p_event ->> 'id';
    v_entity_type := v_data ->> 'entity_type';
    v_entity_id := v_data ->> 'entity_id';
    v_current_hash := lower(v_data ->> 'current_entity_hash');
    v_prev_hash := lower(COALESCE(NULLIF(v_data ->> 'prev_entity_hash', ''), repeat('0', 64)));
    IF v_prev_hash !~ '^[0-9a-f]{64}$' THEN
        RAISE EXCEPTION 'invalid prev_entity_hash' USING ERRCODE = '22023';
    END IF;

    -- Replays are idempotent and must not be compared against a chain that has
    -- already advanced past them.
    IF EXISTS (SELECT 1 FROM audit.audit_entries WHERE event_id = v_id) THEN
        RETURN;
    END IF;

    PERFORM pg_advisory_xact_lock(hashtextextended(v_entity_type || '/' || v_entity_id, 0));

    SELECT last_sequence, last_hash INTO v_last_sequence, v_last_hash
    FROM audit.hash_chain_segments
    WHERE entity_type = v_entity_type AND entity_id = v_entity_id
    FOR UPDATE;
    IF NOT FOUND THEN
        v_last_sequence := 0;
        v_last_hash := repeat('0', 64);
        INSERT INTO audit.hash_chain_segments (entity_type, entity_id, last_sequence, last_hash)
        VALUES (v_entity_type, v_entity_id, 0, repeat('0', 64))
        ON CONFLICT (entity_type, entity_id) DO NOTHING;
        SELECT last_sequence, last_hash INTO v_last_sequence, v_last_hash
        FROM audit.hash_chain_segments
        WHERE entity_type = v_entity_type AND entity_id = v_entity_id
        FOR UPDATE;
    END IF;

    v_sequence := COALESCE(NULLIF(v_data ->> 'sequence', '')::bigint, v_last_sequence + 1);
    IF v_sequence <> v_last_sequence + 1 THEN
        INSERT INTO audit.chain_conflicts (event_id, entity_type, entity_id, sequence,
                                           expected_prev_hash, actual_prev_hash, raw_event)
        VALUES (v_id, v_entity_type, v_entity_id, v_sequence,
                v_last_hash, v_prev_hash, p_event);
        RAISE EXCEPTION 'audit sequence mismatch for %/%: expected %, got %',
            v_entity_type, v_entity_id, v_last_sequence + 1, v_sequence;
    END IF;
    IF v_prev_hash <> v_last_hash THEN
        INSERT INTO audit.chain_conflicts (event_id, entity_type, entity_id, sequence,
                                           expected_prev_hash, actual_prev_hash, raw_event)
        VALUES (v_id, v_entity_type, v_entity_id, v_sequence,
                v_last_hash, v_prev_hash, p_event);
        RAISE EXCEPTION 'audit hash chain mismatch for %/% at sequence %',
            v_entity_type, v_entity_id, v_sequence;
    END IF;

    INSERT INTO audit.audit_entries (
        event_id, spec_version, event_type, source, subject, occurred_at,
        traceparent, actor_id, actor_role, ip_address, action, outcome,
        entity_type, entity_id, before_state, after_state, change_reason,
        request_id, sequence, prev_entity_hash, current_entity_hash, raw_event
    ) VALUES (
        v_id,
        p_event ->> 'specversion',
        p_event ->> 'type',
        p_event ->> 'source',
        p_event ->> 'subject',
        (p_event ->> 'time')::timestamptz,
        p_event ->> 'traceparent',
        v_data ->> 'actor_id',
        v_data ->> 'actor_role',
        v_data ->> 'ip_address',
        v_data ->> 'action',
        NULLIF(v_data ->> 'outcome', ''),
        v_entity_type,
        v_entity_id,
        v_data -> 'before_state',
        v_data -> 'after_state',
        v_data ->> 'change_reason',
        v_data ->> 'requestId',
        v_sequence,
        v_prev_hash,
        v_current_hash,
        p_event
    )
    ON CONFLICT (event_id) DO NOTHING;
    GET DIAGNOSTICS v_inserted = ROW_COUNT;
    IF v_inserted = 1 THEN
        UPDATE audit.hash_chain_segments
        SET last_sequence = v_sequence, last_hash = v_current_hash, updated_at = now()
        WHERE entity_type = v_entity_type AND entity_id = v_entity_id;
    END IF;
END;
$$;

-- Walks the stored chain for one entity in sequence order. Returns
-- {ok:true} or {ok:false, brokenAtSequence, expectedPrevHash, actualPrevHash}.
CREATE OR REPLACE FUNCTION audit.integrity(p_entity_type text, p_entity_id text)
RETURNS jsonb
LANGUAGE plpgsql
STABLE
SET search_path = audit, pg_catalog
AS $$
DECLARE
    r          record;
    v_expected text := repeat('0', 64);
    v_first    boolean := true;
BEGIN
    IF COALESCE(p_entity_type, '') = '' OR COALESCE(p_entity_id, '') = '' THEN
        RAISE EXCEPTION 'entity_type and entity_id are required' USING ERRCODE = '22023';
    END IF;
    FOR r IN
        SELECT sequence, prev_entity_hash, current_entity_hash
        FROM audit.audit_entries
        WHERE entity_type = p_entity_type AND entity_id = p_entity_id
        ORDER BY sequence
    LOOP
        IF v_first AND r.sequence = 1 AND r.prev_entity_hash IS DISTINCT FROM v_expected THEN
            RETURN jsonb_build_object('ok', false, 'brokenAtSequence', r.sequence,
                                      'expectedPrevHash', v_expected, 'actualPrevHash', r.prev_entity_hash);
        END IF;
        IF NOT v_first AND r.prev_entity_hash IS DISTINCT FROM v_expected THEN
            RETURN jsonb_build_object('ok', false, 'brokenAtSequence', r.sequence,
                                      'expectedPrevHash', v_expected, 'actualPrevHash', r.prev_entity_hash);
        END IF;
        v_expected := r.current_entity_hash;
        v_first := false;
    END LOOP;
    RETURN jsonb_build_object('ok', true);
END;
$$;

REVOKE ALL ON SCHEMA audit FROM PUBLIC;
REVOKE ALL ON ALL TABLES IN SCHEMA audit FROM PUBLIC;
REVOKE ALL ON ALL FUNCTIONS IN SCHEMA audit FROM PUBLIC;

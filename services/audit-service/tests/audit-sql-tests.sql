-- SQL-level regression tests for the audit ledger.
-- Run after migrations 001/002/003 as the migration/owner role:
--   psql -v ON_ERROR_STOP=1 -d audit_db -f tests/audit-sql-tests.sql
-- Role boundary checks (reader cannot INSERT, consumer cannot SELECT) run
-- separately in the CI workflow with SET ROLE.

\set ON_ERROR_STOP on

-- Setup cleanup as the table owner: the append-only triggers are bypassed
-- explicitly so the test can be re-run against the same database.
ALTER TABLE audit.audit_entries DISABLE TRIGGER audit_entries_append_only;
ALTER TABLE audit.chain_conflicts DISABLE TRIGGER chain_conflicts_append_only;
DELETE FROM audit.audit_entries
 WHERE entity_type = 'FULFILLMENT_ORDER' AND entity_id = 'ORDER-CI-1';
DELETE FROM audit.chain_conflicts
 WHERE entity_type = 'FULFILLMENT_ORDER' AND entity_id = 'ORDER-CI-1';
DELETE FROM audit.hash_chain_segments
 WHERE entity_type = 'FULFILLMENT_ORDER' AND entity_id = 'ORDER-CI-1';
ALTER TABLE audit.audit_entries ENABLE TRIGGER audit_entries_append_only;
ALTER TABLE audit.chain_conflicts ENABLE TRIGGER chain_conflicts_append_only;

CREATE OR REPLACE FUNCTION pg_temp.evt(p_id text, p_seq bigint, p_prev text, p_curr text,
                                       p_outcome text DEFAULT 'SUCCESS')
RETURNS jsonb LANGUAGE sql AS $$
  SELECT jsonb_build_object(
    'specversion', '1.0',
    'id', p_id,
    'source', 'https://omama.vn/services/fulfillment-service',
    'type', 'vn.omama.audit.record.v1',
    'subject', 'entity:fulfillment:ORDER-CI-1',
    'time', '2026-12-22T00:00:00Z',
    'datacontenttype', 'application/json',
    'traceparent', '00-0123456789abcdef0123456789abcdef-0123456789abcdef-01',
    'data', jsonb_build_object(
      'actor_id', 'staff:1',
      'actor_role', 'STAFF',
      'ip_address', '',
      'action', 'AssignTask',
      'entity_type', 'FULFILLMENT_ORDER',
      'entity_id', 'ORDER-CI-1',
      'before_state', '{}'::jsonb,
      'after_state', '{"state": "READY"}'::jsonb,
      'change_reason', 'ci',
      'outcome', p_outcome,
      'sequence', p_seq,
      'requestId', 'req-ci-1',
      'prev_entity_hash', p_prev,
      'current_entity_hash', p_curr
    )
  );
$$;

-- The writer role is the production write path: it may only append.
SET ROLE audit_consumer;
SELECT audit.append_event(pg_temp.evt('11111111-1111-4111-8111-111111111111', 1, repeat('0', 64), repeat('a', 64)));
-- Same event id again must be a no-op.
SELECT audit.append_event(pg_temp.evt('11111111-1111-4111-8111-111111111111', 1, repeat('0', 64), repeat('a', 64)));
SELECT audit.append_event(pg_temp.evt('22222222-2222-4222-8222-222222222222', 2, repeat('a', 64), repeat('b', 64)));
RESET ROLE;

DO $$
DECLARE
  n bigint;
  r jsonb;
BEGIN
  SELECT count(*) INTO n FROM audit.audit_entries WHERE entity_id = 'ORDER-CI-1';
  IF n <> 2 THEN RAISE EXCEPTION 'expected 2 rows after duplicate append, got %', n; END IF;
  SELECT last_sequence INTO n FROM audit.hash_chain_segments
   WHERE entity_type = 'FULFILLMENT_ORDER' AND entity_id = 'ORDER-CI-1';
  IF n <> 2 THEN RAISE EXCEPTION 'expected segment sequence 2, got %', n; END IF;
  r := audit.integrity('FULFILLMENT_ORDER', 'ORDER-CI-1');
  IF r <> '{"ok": true}'::jsonb THEN RAISE EXCEPTION 'expected clean integrity, got %', r; END IF;
END $$;

-- A hash mismatch must abort the append and leave no partial ledger state.
-- (The chain_conflicts INSERT inside append_event shares the aborted
-- transaction, so the durable evidence is the dead-letter topic; see RUNBOOK.)
DO $$
DECLARE
  n bigint;
  v_raised boolean := false;
BEGIN
  BEGIN
    PERFORM audit.append_event(pg_temp.evt('33333333-3333-4333-8333-333333333333', 3, repeat('f', 64), repeat('d', 64)));
  EXCEPTION WHEN OTHERS THEN
    v_raised := true;
  END;
  IF NOT v_raised THEN RAISE EXCEPTION 'append_event did not raise on a broken chain'; END IF;
  SELECT count(*) INTO n FROM audit.audit_entries
   WHERE event_id = '33333333-3333-4333-8333-333333333333';
  IF n <> 0 THEN RAISE EXCEPTION 'broken event was stored'; END IF;
  SELECT last_sequence INTO n FROM audit.hash_chain_segments
   WHERE entity_type = 'FULFILLMENT_ORDER' AND entity_id = 'ORDER-CI-1';
  IF n <> 2 THEN RAISE EXCEPTION 'segment advanced after a rejected event: %', n; END IF;
END $$;

-- Tamper directly (the append-only trigger must be bypassed by the owner).
ALTER TABLE audit.audit_entries DISABLE TRIGGER audit_entries_append_only;
UPDATE audit.audit_entries SET current_entity_hash = repeat('c', 64)
 WHERE event_id = '11111111-1111-4111-8111-111111111111';
ALTER TABLE audit.audit_entries ENABLE TRIGGER audit_entries_append_only;

DO $$
DECLARE
  r jsonb;
BEGIN
  r := audit.integrity('FULFILLMENT_ORDER', 'ORDER-CI-1');
  IF (r ->> 'ok')::boolean THEN RAISE EXCEPTION 'tamper not detected: %', r; END IF;
  IF (r ->> 'brokenAtSequence')::bigint <> 2 THEN RAISE EXCEPTION 'expected break at 2, got %', r; END IF;
END $$;

ALTER TABLE audit.audit_entries DISABLE TRIGGER audit_entries_append_only;
UPDATE audit.audit_entries SET current_entity_hash = repeat('a', 64)
 WHERE event_id = '11111111-1111-4111-8111-111111111111';
ALTER TABLE audit.audit_entries ENABLE TRIGGER audit_entries_append_only;

-- UPDATE and DELETE on the ledger must be rejected.
DO $$
BEGIN
  BEGIN
    UPDATE audit.audit_entries SET action = 'tampered' WHERE entity_id = 'ORDER-CI-1';
    RAISE EXCEPTION 'UPDATE was not rejected';
  EXCEPTION WHEN insufficient_privilege THEN NULL;
  END;
  BEGIN
    DELETE FROM audit.audit_entries WHERE entity_id = 'ORDER-CI-1';
    RAISE EXCEPTION 'DELETE was not rejected';
  EXCEPTION WHEN insufficient_privilege THEN NULL;
  END;
END $$;

\echo 'audit SQL tests: PASS'

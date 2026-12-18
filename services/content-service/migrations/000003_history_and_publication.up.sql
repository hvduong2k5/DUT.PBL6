BEGIN;
-- Publication timestamp for anonymous reads and SEO. Existing published
-- articles are backfilled from their first publish audit event.
ALTER TABLE articles ADD COLUMN published_at TIMESTAMPTZ;
UPDATE articles a SET published_at = (
    SELECT min(e.created_at) FROM audit_events e
    WHERE e.article_id = a.id AND e.action = 'publish'
) WHERE a.visible;

-- Approval decisions are a permanent record of who decided what.
CREATE FUNCTION forbid_decision_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'approval decisions are append-only' USING ERRCODE = '23514';
END $$;
CREATE TRIGGER decision_append_only BEFORE UPDATE OR DELETE ON approval_decisions
    FOR EACH ROW EXECUTE FUNCTION forbid_decision_change();
COMMIT;

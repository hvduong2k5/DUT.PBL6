BEGIN;
DROP TRIGGER decision_append_only ON approval_decisions;
DROP FUNCTION forbid_decision_change();
ALTER TABLE articles DROP COLUMN published_at;
COMMIT;

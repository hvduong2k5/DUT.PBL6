BEGIN;
DO $$ BEGIN
 IF EXISTS (SELECT FROM qa_replacement_units) THEN
    RAISE EXCEPTION 'Cannot discard allocated QA replacements';
 END IF;
END $$;
DROP TABLE qa_replacement_events, qa_replacement_units;
COMMIT;

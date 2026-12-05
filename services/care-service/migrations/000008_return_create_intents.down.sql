BEGIN;
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM return_create_intents) THEN
  RAISE EXCEPTION 'Cannot roll back retained Return create intents';
 END IF;
END $$;
DROP TABLE return_create_intents;
DROP FUNCTION immutable_return_create_intent();
COMMIT;

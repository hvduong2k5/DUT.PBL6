ALTER TABLE core_cod_settlements
 DROP CONSTRAINT core_cod_settlements_source_check,
 ADD COLUMN recorded_by uuid,
 ADD COLUMN reference text UNIQUE,
 ADD COLUMN expected_version bigint,
 ADD CONSTRAINT cod_statement_source CHECK (
   (source = 'FAKE' AND recorded_by IS NULL AND reference IS NULL AND expected_version IS NULL)
   OR (source = 'STAFF' AND recorded_by IS NOT NULL AND reference IS NOT NULL
       AND reference ~ '^[A-Z0-9][A-Z0-9._/-]{3,63}$' AND expected_version IS NOT NULL AND expected_version > 0)
 );
CREATE TRIGGER cod_statement_immutable BEFORE UPDATE OR DELETE ON core_cod_settlements
 FOR EACH ROW EXECUTE FUNCTION immutable_audit();

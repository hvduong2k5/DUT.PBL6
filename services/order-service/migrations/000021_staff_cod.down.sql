ALTER TABLE core_cod_settlements ADD CONSTRAINT core_cod_settlements_source_check CHECK (source='FAKE');
DROP TRIGGER cod_statement_immutable ON core_cod_settlements;
ALTER TABLE core_cod_settlements DROP CONSTRAINT cod_statement_source,
 DROP COLUMN recorded_by, DROP COLUMN reference, DROP COLUMN expected_version;

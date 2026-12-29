DO $$ BEGIN
  IF EXISTS (SELECT FROM core_cod_settlements) THEN
    RAISE EXCEPTION 'Restore the corresponding order backup before removing settlement evidence';
  END IF;
END $$;
DROP TABLE core_cod_settlements;

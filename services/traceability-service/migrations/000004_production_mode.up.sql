ALTER TABLE service_metadata DROP CONSTRAINT service_metadata_mode_check;
ALTER TABLE service_metadata ADD CONSTRAINT service_metadata_mode_check
    CHECK (mode IN ('sandbox', 'integration', 'production'));

ALTER TABLE traceability_profiles DROP CONSTRAINT traceability_profiles_mode_check;
ALTER TABLE traceability_profiles ADD CONSTRAINT traceability_profiles_mode_check
    CHECK (mode IN ('sandbox', 'integration', 'production'));

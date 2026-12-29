-- psql -X -f services/catalog-service/scripts/seed_pbl6_40_demo.sql
-- Run against a migrated Catalog database. V12 is historical and immutable.
\set ON_ERROR_STOP on
BEGIN;
\ir ../src/main/resources/db/migration/V12__seed_pbl6_demo.sql
\ir ../src/main/resources/db/migration/V20__goi_hue_storefront.sql
COMMIT;

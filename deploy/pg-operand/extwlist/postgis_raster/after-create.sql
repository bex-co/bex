-- CREATE EXTENSION postgis_raster CASCADE installs PostGIS as a dependency,
-- which pgextwlist never sees, so postgis/after-create.sql does not run for
-- it. This gives the database owner the same grant on PostGIS's
-- spatial_ref_sys, in the schema PostGIS is installed in (w8/421); see that
-- script for why every name is qualified.
DO $bex$
DECLARE
  installed pg_catalog.name;
BEGIN
  SELECT n.nspname INTO STRICT installed
    FROM pg_catalog.pg_extension e JOIN pg_catalog.pg_namespace n ON n.oid OPERATOR(pg_catalog.=) e.extnamespace
    WHERE e.extname OPERATOR(pg_catalog.=) 'postgis';
  EXECUTE pg_catalog.format('GRANT SELECT, INSERT, UPDATE, DELETE ON %I.spatial_ref_sys TO %I', installed, '@database_owner@');
END
$bex$;

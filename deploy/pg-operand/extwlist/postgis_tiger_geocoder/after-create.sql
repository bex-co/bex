-- The geocoder's functions read and its loader writes the tiger schema's
-- lookup tables as the caller (ADR092 D3).
GRANT USAGE ON SCHEMA tiger TO "@database_owner@";
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA tiger TO "@database_owner@";
GRANT USAGE, SELECT, UPDATE ON ALL SEQUENCES IN SCHEMA tiger TO "@database_owner@";
-- CREATE EXTENSION postgis_tiger_geocoder CASCADE installs PostGIS as a
-- dependency, which pgextwlist never sees, so postgis/after-create.sql does
-- not run for it: the owner's grant on PostGIS's spatial_ref_sys is given
-- here too, in the schema PostGIS is installed in (w8/421).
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

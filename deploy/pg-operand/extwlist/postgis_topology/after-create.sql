-- CreateTopology and AddTopoGeometryColumn run as the caller and record each
-- topology and layer in these metadata tables (ADR092 D3).
GRANT USAGE ON SCHEMA topology TO "@database_owner@";
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA topology TO "@database_owner@";
GRANT USAGE, SELECT, UPDATE ON ALL SEQUENCES IN SCHEMA topology TO "@database_owner@";
-- CREATE EXTENSION postgis_topology CASCADE installs PostGIS as a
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

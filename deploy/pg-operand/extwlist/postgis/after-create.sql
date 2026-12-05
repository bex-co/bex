-- pgextwlist runs this as the bootstrap superuser right after CREATE EXTENSION
-- postgis (ADR092 D3). The extension's objects belong to that superuser, so
-- give the database owner what an ordinary PostGIS app needs: registering its
-- own spatial reference systems.
--
-- pgextwlist also runs it after a CREATE EXTENSION IF NOT EXISTS that skipped
-- the create, and its @extschema@ is the statement's schema or the default
-- creation schema, not the one PostGIS is installed in. So the grant names the
-- installed extension's schema (w8/421). The script runs with search_path set
-- to a schema the owner chose, so every name in it is qualified.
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

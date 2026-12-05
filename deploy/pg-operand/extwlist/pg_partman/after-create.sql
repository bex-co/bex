-- pg_partman is configured by editing its part_config tables (retention,
-- premake, ...), and run_maintenance() runs as the caller. Without its
-- background worker (ADR092 D3) only the owner ever runs it.
--
-- pgextwlist runs this after every CREATE EXTENSION pg_partman, one that
-- IF NOT EXISTS skipped included, and its @extschema@ is the statement's
-- schema or the default creation schema, not the one pg_partman is installed
-- in. So the grant names the installed extension's schema (w8/421). The
-- script runs as the bootstrap superuser with search_path set to a schema the
-- owner chose, so every name in it is qualified.
DO $bex$
DECLARE
  installed pg_catalog.name;
BEGIN
  SELECT n.nspname INTO STRICT installed
    FROM pg_catalog.pg_extension e JOIN pg_catalog.pg_namespace n ON n.oid OPERATOR(pg_catalog.=) e.extnamespace
    WHERE e.extname OPERATOR(pg_catalog.=) 'pg_partman';
  EXECUTE pg_catalog.format('GRANT SELECT, INSERT, UPDATE, DELETE ON %I.part_config, %I.part_config_sub TO %I',
    installed, installed, '@database_owner@');
END
$bex$;

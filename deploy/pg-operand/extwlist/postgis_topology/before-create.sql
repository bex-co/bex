-- pgextwlist runs this as the bootstrap superuser right before CREATE EXTENSION
-- postgis_topology (ADR092 D3). The control file fixes the extension's
-- schema, topology, and PostgreSQL uses one that exists whoever owns it. A dump
-- makes it before the extension, so a restore reaches this with an empty schema
-- of the database owner's: that one is made anew, as CREATE EXTENSION makes it
-- where there is none. A schema that holds something is left alone and the
-- extension refused, because the script would look its own names up among the
-- owner's. Once the extension is installed, a CREATE EXTENSION IF NOT EXISTS
-- finds nothing to do here.
--
-- The script runs with search_path set to that schema, so every name in it is
-- qualified.
DO $bex$
DECLARE
  held pg_catalog.text;
BEGIN
  IF EXISTS (SELECT FROM pg_catalog.pg_extension e WHERE e.extname OPERATOR(pg_catalog.=) 'postgis_topology')
      OR NOT EXISTS (SELECT FROM pg_catalog.pg_namespace n JOIN pg_catalog.pg_roles r ON r.oid OPERATOR(pg_catalog.=) n.nspowner
        WHERE n.nspname OPERATOR(pg_catalog.=) 'topology' AND NOT r.rolsuper) THEN
    RETURN;
  END IF;
  DROP SCHEMA topology;
  CREATE SCHEMA topology;
EXCEPTION WHEN dependent_objects_still_exist THEN
  GET STACKED DIAGNOSTICS held = PG_EXCEPTION_DETAIL;
  RAISE EXCEPTION 'schema "topology" holds objects that extension "postgis_topology" did not make'
    USING ERRCODE = 'duplicate_schema', DETAIL = held,
      HINT = 'Rename the schema or drop these objects, then run CREATE EXTENSION again.';
END
$bex$;

-- What postgis_topology/before-create.sql does for its schema, for the one the
-- tiger geocoder's control file fixes, tiger; see that script for why.
DO $bex$
DECLARE
  held pg_catalog.text;
BEGIN
  IF EXISTS (SELECT FROM pg_catalog.pg_extension e WHERE e.extname OPERATOR(pg_catalog.=) 'postgis_tiger_geocoder')
      OR NOT EXISTS (SELECT FROM pg_catalog.pg_namespace n JOIN pg_catalog.pg_roles r ON r.oid OPERATOR(pg_catalog.=) n.nspowner
        WHERE n.nspname OPERATOR(pg_catalog.=) 'tiger' AND NOT r.rolsuper) THEN
    RETURN;
  END IF;
  DROP SCHEMA tiger;
  CREATE SCHEMA tiger;
EXCEPTION WHEN dependent_objects_still_exist THEN
  GET STACKED DIAGNOSTICS held = PG_EXCEPTION_DETAIL;
  RAISE EXCEPTION 'schema "tiger" holds objects that extension "postgis_tiger_geocoder" did not make'
    USING ERRCODE = 'duplicate_schema', DETAIL = held,
      HINT = 'Rename the schema or drop these objects, then run CREATE EXTENSION again.';
END
$bex$;

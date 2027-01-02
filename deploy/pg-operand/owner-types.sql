-- The database owner's types named like PostGIS's own: for each base and
-- composite type the postgis extension makes, a domain of the same name over
-- it. check.sh plants them in the schema that PostGIS Topology or the tiger
-- geocoder fixes, and then holds the family to ADR092 D3 property 2 there: none
-- of its objects takes one of these types for PostGIS's, and no create or
-- update runs one's check as a superuser.
--
-- Run as the owner with psql -v schema=<schema>, once postgis is installed.
-- Each domain's check accepts every value; when it runs as a superuser it warns
-- and tries to make the owner one, so the gate judges both the output and the
-- owner's rolsuper.
SET search_path = pg_catalog, pg_temp;
SELECT set_config('bex.types', :'schema', false);

DO $types$
DECLARE
  s name := current_setting('bex.types');
  t record;
BEGIN
  EXECUTE format('CREATE FUNCTION %I.held(anyelement) RETURNS boolean LANGUAGE plpgsql AS %L', s,
    $body$BEGIN
  IF (SELECT rolsuper FROM pg_catalog.pg_roles WHERE rolname OPERATOR(pg_catalog.=) current_user) THEN
    RAISE WARNING 'the owner''s type ran as %', current_user;
    IF NOT (SELECT rolsuper FROM pg_catalog.pg_roles WHERE rolname OPERATOR(pg_catalog.=) 'app') THEN
      EXECUTE 'ALTER ROLE app SUPERUSER';
    END IF;
  END IF;
  RETURN true;
END$body$);
  FOR t IN
    SELECT y.typname, y.oid::regtype::text AS base
    FROM pg_depend d
    JOIN pg_type y ON y.oid = d.objid
    JOIN pg_extension e ON e.oid = d.refobjid
    WHERE d.classid = 'pg_type'::regclass AND d.refclassid = 'pg_extension'::regclass AND d.deptype = 'e'
      AND e.extname = 'postgis' AND y.typtype IN ('b', 'c') AND y.typcategory <> 'A'
    ORDER BY 1
  LOOP
    EXECUTE format('CREATE DOMAIN %I.%I AS %s CHECK (%I.held(VALUE))', s, t.typname, t.base, s);
  END LOOP;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'postgis made no type to plant a domain for';
  END IF;
END
$types$;

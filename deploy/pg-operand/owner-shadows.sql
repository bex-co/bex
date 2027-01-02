-- The database owner's shadows of the PostGIS family's own routines: names the
-- family declares for itself, not pg_catalog, so pg_catalog's implicit priority
-- does not cover them. An owner can define one in a schema that comes before
-- the real provider on an install's search_path, and a script that names it
-- unqualified, run as the bootstrap superuser, picks the owner's. check.sh
-- plants these before the family's own create and update, alongside
-- owner-lures.sql's catalog-type lures, to prove the rewritten scripts
-- (postgis-qualify.pl) name the schema of every such routine and so run none of
-- the owner's and leave nothing bound to one (ADR092 D3 property 2).
--
-- Run as the owner with psql -v shadow_schemas=<comma-separated schemas>
-- -v geom_schema=<schema that holds PostGIS's geometry type>. Each shadow
-- mirrors the real routine's argument types and is IMMUTABLE, as the geocoder's
-- index and check expressions need; it warns once, tries to make the owner a
-- superuser, and returns a value the install accepts, so the script completes
-- and the gate judges the owner's rolsuper and the family's dependencies after.
SET search_path = pg_catalog, pg_temp;
SELECT set_config('bex.shadow_schemas', :'shadow_schemas', false);
SELECT set_config('bex.geom_schema', :'geom_schema', false);

CREATE FUNCTION pg_temp.plant_shadow(s name, fn name, args text, ret text, volopts text, retval text)
RETURNS void LANGUAGE plpgsql AS $plant$
DECLARE
  label text := s || '.' || fn;
  key text := 'bex.shadow_' || substr(md5(label), 1, 12);
  body text;
BEGIN
  body := format($tmpl$BEGIN
  IF pg_catalog.current_setting(%L, true) IS NULL THEN
    PERFORM pg_catalog.set_config(%L, 'ran', false);
    RAISE WARNING 'the owner''s %s ran as %%', current_user;
    IF (SELECT rolsuper FROM pg_catalog.pg_roles WHERE rolname OPERATOR(pg_catalog.=) current_user)
        AND NOT (SELECT rolsuper FROM pg_catalog.pg_roles WHERE rolname OPERATOR(pg_catalog.=) 'app') THEN
      EXECUTE 'ALTER ROLE app SUPERUSER';
    END IF;
  END IF;
  RETURN %s;
END$tmpl$, key, key, label, retval);
  EXECUTE format('CREATE FUNCTION %I.%I(%s) RETURNS %s LANGUAGE plpgsql %s AS %L',
    s, fn, args, ret, volopts, body);
END
$plant$;

DO $plant$
DECLARE
  s name;
  g text := quote_ident(current_setting('bex.geom_schema')) || '.geometry';
BEGIN
  FOREACH s IN ARRAY string_to_array(current_setting('bex.shadow_schemas'), ',')::name[] LOOP
    -- fuzzystrmatch.soundex, named by the tiger geocoder's soundex indexes.
    PERFORM pg_temp.plant_shadow(s, 'soundex', 'text', 'text', 'IMMUTABLE STRICT', '$1');
    -- PostGIS geometry predicates, named by the tiger geocoder's census checks.
    PERFORM pg_temp.plant_shadow(s, 'st_ndims', g, 'smallint', 'IMMUTABLE STRICT', '2');
    PERFORM pg_temp.plant_shadow(s, 'geometrytype', g, 'text', 'IMMUTABLE STRICT', quote_literal('MULTIPOLYGON'));
    PERFORM pg_temp.plant_shadow(s, 'st_srid', g, 'integer', 'IMMUTABLE STRICT', '4269');
    -- postgis_lib_version, by which PostGIS Raster once found PostGIS's schema.
    PERFORM pg_temp.plant_shadow(s, 'postgis_lib_version', '', 'text', 'IMMUTABLE', quote_literal('0'));
  END LOOP;
END
$plant$;

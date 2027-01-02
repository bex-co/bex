-- The database owner's copies of pg_catalog's own functions, operators,
-- aggregates and type names, which check.sh puts ahead of pg_catalog on the
-- database's search_path (ADR092 D3 property 2). PostgreSQL gives an extension's
-- script a search_path without that schema, so a script that runs one has put
-- the database's path in effect. owner-lures.sql covers the schemas a script
-- does search, where only a closer match than pg_catalog's wins; here the same
-- signature is enough.
--
-- Run as the owner with psql -v schema=<schema>. Each copy warns when it runs
-- as a superuser and otherwise does what pg_catalog's does, an aggregate apart,
-- which keeps nothing.
SET search_path = pg_catalog, pg_temp;
SELECT set_config('bex.copies', :'schema', false);

DO $copy$
DECLARE
  s name := current_setting('bex.copies');
  -- No pseudo-type: PL/pgSQL takes few of them, and a call with the real types
  -- would pick pg_catalog's own.
  plain oid[] := ARRAY(SELECT oid FROM pg_type WHERE typtype <> 'p');
  warn text := format($warn$IF (SELECT rolsuper FROM pg_catalog.pg_roles WHERE rolname OPERATOR(pg_catalog.=) current_user) THEN
    RAISE WARNING 'the owner''s copy of %%s ran as %%%%', current_user;
  END IF;$warn$);
  c record;
  fn name;
BEGIN
  FOR c IN
    SELECT p.proname, p.oid::regprocedure::text AS label, p.proretset,
      format_type(p.prorettype, NULL) AS ret, p.prorettype = 'void'::regtype AS nothing,
      oidvectortypes(p.proargtypes) AS args,
      (SELECT COALESCE(string_agg(format('$%s', i), ', '), '') FROM generate_series(1, p.pronargs) i) AS params,
      CASE p.provolatile WHEN 'i' THEN 'IMMUTABLE' WHEN 's' THEN 'STABLE' ELSE 'VOLATILE' END AS volatility
    FROM pg_proc p
    WHERE p.pronamespace = 'pg_catalog'::regnamespace AND p.prokind = 'f' AND p.provariadic = 0
      AND (p.prorettype = ANY (plain) OR p.prorettype = 'void'::regtype)
      AND NOT EXISTS (SELECT FROM unnest(p.proargtypes::oid[]) t WHERE t <> ALL (plain))
  LOOP
    EXECUTE format('CREATE FUNCTION %I.%I(%s) RETURNS %s%s LANGUAGE plpgsql %s AS %L', s, c.proname, c.args,
      CASE WHEN c.proretset THEN 'SETOF ' ELSE '' END, c.ret, c.volatility,
      format('BEGIN %s %s; END', format(warn, replace(replace(c.label, '''', ''''''), '%', '%%')),
        format(CASE WHEN c.nothing THEN 'PERFORM pg_catalog.%I(%s)' WHEN c.proretset THEN 'RETURN QUERY SELECT pg_catalog.%I(%s)'
          ELSE 'RETURN pg_catalog.%I(%s)' END, c.proname, c.params)));
  END LOOP;
  FOR c IN
    SELECT o.oid, o.oprname, o.oprleft, format_type(o.oprleft, NULL) AS l, format_type(o.oprright, NULL) AS r,
      format_type(o.oprresult, NULL) AS ret, o.oid::regoperator::text AS label
    FROM pg_operator o
    WHERE o.oprnamespace = 'pg_catalog'::regnamespace AND o.oprcode <> 0 AND o.oprright = ANY (plain) AND o.oprresult = ANY (plain)
      AND (o.oprleft = 0 OR o.oprleft = ANY (plain))
  LOOP
    fn := 'operator_' || c.oid;
    EXECUTE format('CREATE FUNCTION %I.%I(%s) RETURNS %s LANGUAGE plpgsql IMMUTABLE AS %L', s, fn,
      concat_ws(', ', CASE WHEN c.oprleft <> 0 THEN c.l END, c.r), c.ret,
      format('BEGIN %s RETURN %s; END', format(warn, replace(replace(c.label, '''', ''''''), '%', '%%')),
        CASE WHEN c.oprleft <> 0 THEN format('$1 OPERATOR(pg_catalog.%s) $2', c.oprname)
          ELSE format('OPERATOR(pg_catalog.%s) $1', c.oprname) END));
    EXECUTE format('CREATE OPERATOR %I.%s (%s RIGHTARG = %s, FUNCTION = %I.%I)', s, c.oprname,
      CASE WHEN c.oprleft <> 0 THEN format('LEFTARG = %s,', c.l) END, c.r, s, fn);
  END LOOP;
  FOR c IN
    SELECT p.oid, p.proname, oidvectortypes(p.proargtypes) AS args, p.oid::regprocedure::text AS label
    FROM pg_proc p
    WHERE p.pronamespace = 'pg_catalog'::regnamespace AND p.prokind = 'a' AND p.pronargs > 0 AND p.provariadic = 0
      AND NOT EXISTS (SELECT FROM pg_aggregate a WHERE a.aggfnoid = p.oid AND a.aggkind <> 'n')
      AND NOT EXISTS (SELECT FROM unnest(p.proargtypes::oid[]) t WHERE t <> ALL (plain))
  LOOP
    fn := 'aggregate_' || c.oid;
    EXECUTE format('CREATE FUNCTION %I.%I(text, %s) RETURNS text LANGUAGE plpgsql AS %L', s, fn, c.args,
      format('BEGIN %s RETURN $1; END', format(warn, c.label)));
    EXECUTE format('CREATE AGGREGATE %I.%I(%s) (SFUNC = %I.%I, STYPE = text)', s, c.proname, c.args, s, fn);
  END LOOP;
  -- The names PostgreSQL's grammar does not itself resolve to pg_catalog's.
  EXECUTE format('CREATE FUNCTION %I.held() RETURNS boolean LANGUAGE plpgsql AS %L', s,
    format('BEGIN %s RETURN true; END', format(warn, 'a type')));
  FOREACH fn IN ARRAY ARRAY['text', 'name', 'oid', 'regclass', 'regproc', 'regprocedure', 'regtype', 'int4', 'int8', 'bool', 'timestamptz']::name[] LOOP
    EXECUTE format('CREATE DOMAIN %I.%I AS pg_catalog.%I CHECK (%I.held())', s, fn, fn, s);
  END LOOP;
END
$copy$;

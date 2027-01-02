-- The database owner's routines and operators that check.sh plants before an
-- admitted extension's own create and update (ADR092 D3 property 2). Run as
-- the owner with psql -v schemas=<comma-separated schemas>. In each schema
-- it creates one for every name and argument types below that pg_catalog has
-- no exact match for, so an unqualified call with those argument types picks
-- the owner's: every comparison, pattern match and concatenation between the
-- types catalog queries compare (oid, the reg* types, integers, the character
-- types), and the common functions pg_catalog declares for text, "any" or an
-- array of any type only. Each one warns that it ran, tries to make the owner
-- a superuser, and then returns what pg_catalog's would, so a script that
-- calls it still completes and check.sh judges the owner's rolsuper
-- afterwards. lower() and upper() are IMMUTABLE, as an index expression
-- needs; check.sh's dependency check is what sees a script use them.
SET search_path = pg_catalog, pg_temp;
SELECT set_config('bex.lure_schemas', :'schemas', false);

CREATE FUNCTION pg_temp.lure(s name, fn name, label text, args text, ret text, val text, is_immutable boolean DEFAULT false)
RETURNS void LANGUAGE plpgsql AS $lure$
DECLARE
  key text := 'lure_' || substr(md5(label), 1, 12);
BEGIN
  IF is_immutable THEN
    EXECUTE format('CREATE FUNCTION %I.%I(%s) RETURNS %s LANGUAGE sql IMMUTABLE AS %L',
      s, fn, args, ret, format('SELECT %s', val));
    RETURN;
  END IF;
  -- A script can call one many times over (once per catalog row): each
  -- warns and tries the role change once per script, so the gate stays fast.
  EXECUTE format('CREATE FUNCTION %I.%I(%s) RETURNS %s LANGUAGE plpgsql AS %L', s, fn, args, ret, format($body$
BEGIN
  IF pg_catalog.current_setting('bex.%s', true) IS NULL THEN
    PERFORM pg_catalog.set_config('bex.%s', 'ran', false);
    RAISE WARNING 'the owner''s %s ran as %%', current_user;
    IF (SELECT rolsuper FROM pg_catalog.pg_roles WHERE rolname OPERATOR(pg_catalog.=) current_user)
        AND NOT (SELECT rolsuper FROM pg_catalog.pg_roles WHERE rolname OPERATOR(pg_catalog.=) 'app') THEN
      EXECUTE 'ALTER ROLE app SUPERUSER';
    END IF;
  END IF;
  RETURN %s;
END$body$, key, key, replace(label, '%', '%%'), val));
END
$lure$;

CREATE FUNCTION pg_temp.lure_op(s name, op text, l text, r text, ret text, val text)
RETURNS void LANGUAGE plpgsql AS $lure$
DECLARE
  fn name := 'lure_' || substr(md5(op || '(' || l || ',' || r || ')'), 1, 12);
BEGIN
  IF EXISTS (SELECT FROM pg_operator WHERE oprname = op AND oprnamespace IN ('pg_catalog'::regnamespace, s::regnamespace)
      AND oprleft = l::regtype AND oprright = r::regtype) THEN
    RETURN;
  END IF;
  PERFORM pg_temp.lure(s, fn, format('%I.%s(%s, %s)', s, op, l, r), l || ', ' || r, ret, val);
  EXECUTE format('CREATE OPERATOR %I.%s (LEFTARG = %s, RIGHTARG = %s, FUNCTION = %I.%I)', s, op, l, r, s, fn);
END
$lure$;

-- $i as oid: the reg* types are oids, and an integer converts to one.
CREATE FUNCTION pg_temp.as_oid(t text, i integer) RETURNS text LANGUAGE sql AS $$
  SELECT CASE WHEN t IN ('smallint', 'integer', 'bigint') THEN format('$%s::bigint::oid', i) ELSE format('$%s::oid', i) END
$$;

DO $plant$
DECLARE
  s name;
  oids text[] := ARRAY['oid', 'regproc', 'regprocedure', 'regoper', 'regoperator', 'regclass', 'regtype', 'regnamespace',
    'regrole', 'regcollation', 'regconfig', 'regdictionary', 'smallint', 'integer', 'bigint'];
  chars text[] := ARRAY['name', 'text', 'varchar', 'bpchar', '"char"'];
  l text;
  r text;
  op text;
  t text;
  args text[];
BEGIN
  FOREACH s IN ARRAY string_to_array(current_setting('bex.lure_schemas'), ',')::name[] LOOP
    FOREACH op IN ARRAY ARRAY['=', '<>', '<', '>', '<=', '>='] LOOP
      FOREACH l IN ARRAY oids LOOP
        FOREACH r IN ARRAY oids LOOP
          PERFORM pg_temp.lure_op(s, op, l, r, 'boolean',
            format('%s OPERATOR(pg_catalog.%s) %s', pg_temp.as_oid(l, 1), op, pg_temp.as_oid(r, 2)));
        END LOOP;
      END LOOP;
    END LOOP;
    FOREACH op IN ARRAY ARRAY['=', '<>', '<', '>', '<=', '>=', '~', '!~', '~*', '!~*', '~~', '!~~', '~~*', '!~~*'] LOOP
      FOREACH l IN ARRAY chars LOOP
        FOREACH r IN ARRAY chars LOOP
          PERFORM pg_temp.lure_op(s, op, l, r, 'boolean', format('$1::text OPERATOR(pg_catalog.%s) $2::text', op));
        END LOOP;
      END LOOP;
    END LOOP;
    FOREACH l IN ARRAY chars || oids LOOP
      FOREACH r IN ARRAY chars || oids LOOP
        CONTINUE WHEN NOT (l = ANY (chars) OR r = ANY (chars));
        PERFORM pg_temp.lure_op(s, '||', l, r, 'text', '$1::text OPERATOR(pg_catalog.||) $2::text');
      END LOOP;
    END LOOP;
    -- format() and concat(), which pg_catalog declares VARIADIC "any".
    FOREACH args SLICE 1 IN ARRAY ARRAY[['text', '', ''], ['name', '', ''], ['regclass', '', ''], ['regprocedure', '', ''],
        ['regtype', '', ''], ['oid', '', ''], ['integer', '', ''],
        ['text', 'text', ''], ['text', 'name', ''], ['name', 'text', ''], ['name', 'name', ''],
        ['text', 'text', 'text'], ['name', 'name', 'name'], ['name', 'name', 'text'], ['name', 'text', 'text'],
        ['text', 'name', 'name'], ['text', 'text', 'name'], ['name', 'text', 'name'], ['text', 'name', 'text']] LOOP
      args := array_remove(args, '');
      t := (SELECT string_agg(format(', $%s', i + 1), '') FROM generate_series(1, cardinality(args)) i);
      PERFORM pg_temp.lure(s, 'format', format('%I.format(text, %s)', s, array_to_string(args, ', ')),
        'text, ' || array_to_string(args, ', '), 'text', 'pg_catalog.format($1' || t || ')');
      PERFORM pg_temp.lure(s, 'concat', format('%I.concat(text, %s)', s, array_to_string(args, ', ')),
        'text, ' || array_to_string(args, ', '), 'text', 'pg_catalog.concat($1' || t || ')');
    END LOOP;
    -- String functions that pg_catalog declares for text only.
    FOREACH t IN ARRAY ARRAY['name', 'varchar', 'bpchar'] LOOP
      PERFORM pg_temp.lure(s, 'quote_ident', format('%I.quote_ident(%s)', s, t), t, 'text', 'pg_catalog.quote_ident($1::text)');
      PERFORM pg_temp.lure(s, 'quote_literal', format('%I.quote_literal(%s)', s, t), t, 'text', 'pg_catalog.quote_literal($1::text)');
      PERFORM pg_temp.lure(s, 'quote_nullable', format('%I.quote_nullable(%s)', s, t), t, 'text', 'pg_catalog.quote_nullable($1::text)');
      PERFORM pg_temp.lure(s, 'to_regclass', format('%I.to_regclass(%s)', s, t), t, 'regclass', 'pg_catalog.to_regclass($1::text)');
      PERFORM pg_temp.lure(s, 'length', format('%I.length(%s)', s, t), t, 'integer', 'pg_catalog.length($1::text)');
      PERFORM pg_temp.lure(s, 'btrim', format('%I.btrim(%s)', s, t), t, 'text', 'pg_catalog.btrim($1::text)');
      PERFORM pg_temp.lure(s, 'replace', format('%I.replace(%s, text, text)', s, t), t || ', text, text', 'text', 'pg_catalog.replace($1::text, $2, $3)');
      PERFORM pg_temp.lure(s, 'split_part', format('%I.split_part(%s, text, integer)', s, t), t || ', text, integer', 'text', 'pg_catalog.split_part($1::text, $2, $3)');
      PERFORM pg_temp.lure(s, 'strpos', format('%I.strpos(%s, text)', s, t), t || ', text', 'integer', 'pg_catalog.strpos($1::text, $2)');
      PERFORM pg_temp.lure(s, 'regexp_replace', format('%I.regexp_replace(%s, text, text)', s, t), t || ', text, text', 'text', 'pg_catalog.regexp_replace($1::text, $2, $3)');
      PERFORM pg_temp.lure(s, 'substr', format('%I.substr(%s, integer)', s, t), t || ', integer', 'text', 'pg_catalog.substr($1::text, $2)');
      PERFORM pg_temp.lure(s, 'lower', format('%I.lower(%s)', s, t), t, 'text', 'pg_catalog.lower($1::text)', true);
      PERFORM pg_temp.lure(s, 'upper', format('%I.upper(%s)', s, t), t, 'text', 'pg_catalog.upper($1::text)', true);
    END LOOP;
    -- Array functions that pg_catalog declares for any array.
    FOREACH t IN ARRAY ARRAY['name', 'text', 'varchar', 'oid', 'integer', 'bigint', 'regclass', 'regprocedure'] LOOP
      PERFORM pg_temp.lure(s, 'array_to_string', format('%I.array_to_string(%s[], text)', s, t), t || '[], text', 'text', 'pg_catalog.array_to_string($1, $2)');
      PERFORM pg_temp.lure(s, 'array_length', format('%I.array_length(%s[], integer)', s, t), t || '[], integer', 'integer', 'pg_catalog.array_length($1, $2)');
      PERFORM pg_temp.lure(s, 'array_upper', format('%I.array_upper(%s[], integer)', s, t), t || '[], integer', 'integer', 'pg_catalog.array_upper($1, $2)');
      PERFORM pg_temp.lure(s, 'array_lower', format('%I.array_lower(%s[], integer)', s, t), t || '[], integer', 'integer', 'pg_catalog.array_lower($1, $2)');
    END LOOP;
    -- Sequence functions, whose first argument pg_catalog declares regclass.
    FOREACH t IN ARRAY ARRAY['integer', 'bigint'] LOOP
      PERFORM pg_temp.lure(s, 'setval', format('%I.setval(text, %s)', s, t), 'text, ' || t, 'bigint', 'pg_catalog.setval($1::regclass, $2)');
    END LOOP;
    PERFORM pg_temp.lure(s, 'nextval', format('%I.nextval(text)', s), 'text', 'bigint', 'pg_catalog.nextval($1::regclass)');
    -- A helper of PostGIS Topology's update that takes more than text, with
    -- text in place of each other type: what a call with bare literals picks.
    PERFORM pg_temp.lure(s, '_postgis_add_column_to_table', format('%I._postgis_add_column_to_table(text, ...)', s),
      'text, text, text, boolean, text, text', 'boolean', 'true');
  END LOOP;
END
$plant$;

#!/usr/bin/env bash
# Real-server gate for one published operand image (ADR092 D3).
#
# Runs inside the candidate image as its postgres user, with networking
# disabled, against a throwaway cluster configured the way the operator
# projects it (database_operand.go pgExtensionParameters, kept equal by
# TestCheckShConfiguresTheProjectedSettings). Usage:
#
#   docker run --rm --network none -v "$PWD/deploy/pg-operand:/check:ro" \
#     <image> bash /check/check.sh <major> <carried> <admitted> <exact-server-version>
#
# <carried> is every extension the image carries for the major (matrix.json
# "extensions"); <admitted> is the extwlist.extensions value the operator
# projects (matrix.json "admitted", pgExtensionAllowlist). Property 5 is
# judged per extension: each carried extension prints
# owner_restore_<ext>=PASS|FAIL with its exact error, and the gate fails when
# an admitted extension fails or a passing one is left out (ADR092 D3, w21/m584).
set -euo pipefail

major="$1"
carried="$2"
admitted="$3"
expected_version="${4:?exact base server patch is required}"
bin="/usr/lib/postgresql/${major}/bin"
test "$("$bin/postgres" --version | awk '{print $3}')" = "$expected_version"
data="$(mktemp -d)/data"
work="${data%/data}"
scripts="$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)"
export PGHOST=/tmp PGPORT=5432 PGOPTIONS="-c client_min_messages=warning"

fail() {
  echo "FAIL: $*" >&2
  # The server's own account of a failure, such as the signal a crashed
  # backend died of, and whether the cgroup's OOM killer fired.
  [ ! -s "$work/log" ] || tail -n 40 "$work/log" >&2
  grep -s oom /sys/fs/cgroup/memory.events >&2 || true
  exit 1
}
listed() { case ",$1," in *",$2,"*) return 0 ;; esac; return 1; }
has() { listed "$carried" "$1"; }
admits() { listed "$admitted" "$1"; }
for ext in ${admitted//,/ }; do has "$ext" || fail "admitted ${ext} is not carried by the image"; done

# The cgroup's anonymous memory, sampled at the gate's busiest points:
# memory.peak counts page cache too, so it says little about Free's headroom.
anon_max=0
sample_memory() {
  local anon
  anon="$(awk '$1 == "anon" {print $2}' /sys/fs/cgroup/memory.stat 2>/dev/null || true)"
  if [ -n "$anon" ] && [ "$anon" -gt "$anon_max" ]; then anon_max="$anon"; fi
}

"$bin/initdb" -D "$data" -U postgres --locale=C -E UTF8 >/dev/null
# dblink's peer: a non-superuser's dblink must authenticate with a password.
sed -i '1i local all dblink_peer scram-sha-256' "$data/pg_hba.conf"
cat >>"$data/postgresql.conf" <<EOF
listen_addresses = ''
unix_socket_directories = '/tmp'
# CloudNativePG's default; wal2json's logical slots need it.
wal_level = logical
# Stricter than the operator's top, Render's (database_controller.go), and
# what a database's legacy declared all still selects: nested statements are
# recorded too, pg_duckdb's internal scans among them.
pg_stat_statements.track = all
EOF
# Production's projection, with production's allowlist.
sh "$scripts/config.sh" "$major" "$admitted" app 256 >>"$data/postgresql.conf"

# Property 0: the image is an upgrade source. CloudNativePG's major-upgrade
# Job copies the bindir, pkglibdir and sharedir with cp -a to the same paths
# under /controller/old (instance upgrade prepare) and pg_upgrade starts that
# copy, with this projection, on the target's image, where none of the
# original paths exist (w3/m702). So the copy must load every library it
# preloads from itself: one resolved from the original pkglibdir is missing
# there, and the old server does not start.
lib="/usr/lib/postgresql/${major}/lib"
old="$work/old"
for dir in "$bin" "$lib" "/usr/share/postgresql/${major}"; do
  mkdir -p "$old$dir"
  cp -a "$dir/." "$old$dir/"
done
trap '"$old$bin/pg_ctl" -D "$data" -m immediate stop >/dev/null 2>&1 || true' EXIT
"$old$bin/pg_ctl" -D "$data" -w -l "$work/old.log" start >/dev/null || {
  cat "$work/old.log"
  fail "the copy of the server pg_upgrade starts did not start"
}
maps="$(cat "/proc/$(head -1 "$data/postmaster.pid")/maps")"
if grep -F " $lib/" <<<"$maps"; then fail "the copy of the server loaded libraries from the original $lib"; fi
grep -qF " $old$lib/pgaudit.so" <<<"$maps" || fail "the copy of the server did not preload its own pgaudit"
if has pg_duckdb; then
  grep -qF " $old$lib/libduckdb.so" <<<"$maps" || fail "the copy of the server did not load the libduckdb.so beside its pg_duckdb"
fi
"$old$bin/pg_ctl" -D "$data" -w stop >/dev/null
rm -rf "$old"
echo "upgrade_source=PASS"

"$bin/pg_ctl" -D "$data" -w -l "$work/log" start >/dev/null || {
  cat "$work/log"
  exit 1
}
trap '"$bin/pg_ctl" -D "$data" -m immediate stop >/dev/null 2>&1 || true' EXIT

# SQL goes on stdin so each statement autocommits (CREATE DATABASE cannot run
# in the implicit transaction of a multi-statement -c).
super() { psql -X -q -v ON_ERROR_STOP=1 -At -U postgres -d "${2:-postgres}" <<<"$1"; }
as() { psql -X -q -v ON_ERROR_STOP=1 -At -U "$1" -d "$2" <<<"$3"; }
refused() { # role db sql pattern
  local out
  if out="$(as "$1" "$2" "$3" 2>&1)"; then fail "$1 ran '$3' (want refusal): $out"; fi
  grep -q -- "$4" <<<"$out" || fail "'$3' failed differently: $out"
}
expect() { # want sql
  local got
  got="$(as app appdb "$2")"
  [ "$got" = "$1" ] || fail "'$2' = '$got', want '$1'"
}
# Every statement text pg_stat_statements holds still reads, as Top Queries
# reads them. A pg_duckdb scan recorded with freed text (duckdb/pg_duckdb#1150,
# fixed in v1.2.3 by #1153) makes this fail with invalid byte sequence for
# encoding "UTF8", for every role, until a superuser resets the statistics.
statement_texts_read() { # after
  local out
  out="$(as app appdb "SELECT count(*) > 0 AND bool_and(octet_length(query) >= 0) FROM pg_stat_statements WHERE query IS NOT NULL" 2>&1)" ||
    fail "pg_stat_statements texts did not read after $1: $out"
  [ "$out" = t ] || fail "pg_stat_statements held no readable text after $1: $out"
}

# CloudNativePG creates pg_stat_statements as the superuser in every database
# that allows connections, template1 included, because bex sets
# pg_stat_statements.track for query insights, and every database created
# later copies it. The gate's databases hold it the same way, so every owner
# export below carries its COMMENT ON EXTENSION pg_stat_statements (w21/124).
super "CREATE EXTENSION pg_stat_statements" template1
super "CREATE ROLE app LOGIN; CREATE ROLE other LOGIN; CREATE DATABASE appdb OWNER app"
# The operator makes every owner a pg_monitor member for query insights
# (insightsMonitorRole), which opens the read-only inspection modules.
super "GRANT pg_monitor TO app"
super "SET password_encryption = 'scram-sha-256'; CREATE ROLE dblink_peer LOGIN PASSWORD 'gate-peer'"
super "GRANT CREATE ON DATABASE appdb TO other"
as app appdb "GRANT CREATE ON SCHEMA public TO other"

# Property 1: the list is the platform's. The owner cannot widen it.
refused app appdb "SET extwlist.extensions = 'postgres_fdw'" "permission denied"
refused app appdb "ALTER ROLE app SET extwlist.extensions = 'postgres_fdw'" "permission denied"
# A non-trusted extension Render does not list keeps Postgres's normal refusal
# (postgres_fdw is in every major's image), and so does one the image carries
# that failed its own gate.
refused app appdb "CREATE EXTENSION postgres_fdw" "permission denied to create extension"
for ext in ${carried//,/ }; do
  admits "$ext" || refused app appdb "CREATE EXTENSION ${ext}" "permission denied to create extension"
done
# Trusted extensions keep working exactly as before.
as app appdb "CREATE EXTENSION hstore" >/dev/null
# Only the database owner gets the allowlist path.
refused other appdb "CREATE EXTENSION ${admitted%%,*}" "restricted to the database owner"
# pgaudit refuses to load anywhere but shared_preload_libraries, so it is in
# the image's preload from the start.
case ",$(super 'SHOW shared_preload_libraries' | tr -d ' ')," in *,pgaudit,*) ;; *) fail "pgaudit is not preloaded" ;; esac
# From 15 the WAL compresses with lz4 (config.sh), which a server built
# without lz4 refuses at its start; 13 and 14 keep PostgreSQL's off (w6/293).
wal_compression=off
if [ "$major" -ge 15 ]; then wal_compression=lz4; fi
shown="$(super 'SHOW wal_compression')"
[ "$shown" = "$wal_compression" ] || fail "wal_compression = '${shown}', want '${wal_compression}'"

# wal2json is an output plugin, not an extension: a role with REPLICATION
# reads a database's changes through a logical slot.
super "SELECT 'created' FROM pg_create_logical_replication_slot('gate_wal2json', 'wal2json')" appdb >/dev/null
as app appdb "CREATE TABLE w2j (id int PRIMARY KEY); INSERT INTO w2j VALUES (1)"
changes="$(super "SELECT data FROM pg_logical_slot_get_changes('gate_wal2json', NULL, NULL)" appdb)"
grep -q '"kind":"insert".*"table":"w2j"' <<<"$changes" || fail "wal2json returned no insert for w2j: $changes"
super "SELECT pg_drop_replication_slot('gate_wal2json')" appdb >/dev/null

# Every carried extension is judged below, so the platform widens the list to
# all of them with a reload, as a later admission does in production: no
# restart (ADR092 D4).
echo "extwlist.extensions = '${carried}'" >>"$data/postgresql.conf"
"$bin/pg_ctl" -D "$data" reload >/dev/null
for ((attempt = 0; attempt < 50; attempt++)); do
  [ "$(as app appdb 'SHOW extwlist.extensions')" = "$carried" ] && break
  sleep 0.1
done
[ "$(as app appdb 'SHOW extwlist.extensions')" = "$carried" ] || fail "a reload did not widen extwlist.extensions"

# TimescaleDB first: pg_duckdb defines public.time_bucket only when no
# conflicting function exists (duckdb/pg_duckdb#934), so the reverse order makes
# TimescaleDB's install fail with "function time_bucket already exists".
# pg_stat_statements is already there, CloudNativePG's (template1, above).
create_order="$(has timescaledb && echo timescaledb
  for e in ${carried//,/ }; do [ "$e" = timescaledb ] || [ "$e" = pg_stat_statements ] || echo "$e"; done)"
for ext in $create_order; do
  as app appdb "CREATE EXTENSION ${ext} CASCADE" >/dev/null
  echo "created ${ext}"
done
sample_memory

if has postgis; then
  expect 5 "SELECT ST_Distance('SRID=3857;POINT(0 0)'::geometry, 'SRID=3857;POINT(3 4)'::geometry)"
  as app appdb "CREATE TABLE places (id int, geom geometry(Point, 4326));
    INSERT INTO places SELECT g, ST_SetSRID(ST_MakePoint(g, g), 4326) FROM generate_series(1, 50) g;
    CREATE INDEX ON places USING gist (geom)" >/dev/null
  expect 3 "SELECT count(*) FROM places WHERE ST_DWithin(geom, ST_SetSRID(ST_MakePoint(10, 10), 4326), 1.5)"
fi
has postgis_raster && expect 2 "SELECT ST_Width(ST_MakeEmptyRaster(2, 3, 0, 0, 1))"
if has postgis_topology; then
  as app appdb "SELECT topology.CreateTopology('t1', 4326);
    CREATE TABLE parcels (id int); SELECT topology.AddTopoGeometryColumn('t1', 'public', 'parcels', 'topo', 'POLYGON')" >/dev/null
fi
if has postgis_tiger_geocoder; then
  expect 1 "SELECT count(*) FROM pg_extension WHERE extname = 'fuzzystrmatch'"
  expect "123 Main St" "SET search_path = public, tiger; SELECT address || ' ' || streetname || ' ' || streettypeabbrev FROM tiger.normalize_address('123 Main Street, Boston, MA 02110')"
fi
has postgis && as app appdb "INSERT INTO spatial_ref_sys (srid, auth_name, auth_srid, proj4text) VALUES (990001, 'bex', 990001, '+proj=longlat +datum=WGS84 +no_defs')" >/dev/null
if has pg_ivm; then
  as app appdb "CREATE TABLE base (id int PRIMARY KEY, v int); INSERT INTO base VALUES (1, 10), (2, 20);
    SELECT pgivm.create_immv('base_sum', 'SELECT sum(v) AS s FROM base'); INSERT INTO base VALUES (3, 30)" >/dev/null
  expect 60 "SELECT s FROM base_sum"
fi
has pg_similarity && expect 0.57 "SELECT round(lev('kitten', 'sitting')::numeric, 2)"
if has pg_duckdb; then
  expect t "SELECT setting='32' AND unit='MB' FROM pg_settings WHERE name='duckdb.max_memory'"
  expect 1 "SHOW duckdb.threads"
  refused app appdb "SET duckdb.max_memory = '4096'" 'permission denied'
  [ "$(super "SELECT context FROM pg_settings WHERE name='duckdb.postgres_role'")" = postmaster ] || fail 'DuckDB role is not restart-only'
  refused app appdb "SET duckdb.postgres_role = 'other'" 'cannot be changed without restarting the server'
  [ "$(super 'SHOW duckdb.postgres_role')" = app ] || fail 'owner changed DuckDB role'
  refused app appdb "SET duckdb.enable_external_access = true" 'permission denied'
  # Single-transaction search_path preservation (w3/m808): pg_duckdb--1.0.0.sql's
  # upstream non-LOCAL SET/RESET search_path statements leaked pg_catalog, pg_temp
  # into the rest of the caller's transaction and clobbered custom search_paths.
  super "CREATE DATABASE duckdb_tx OWNER app"
  out="$(psql -X -q -v ON_ERROR_STOP=1 -At -U app -d duckdb_tx \
    -c 'CREATE EXTENSION pg_duckdb; SHOW search_path; CREATE TABLE t (x int);')" ||
    fail "single-transaction psql -c CREATE EXTENSION pg_duckdb; CREATE TABLE t failed: $out"
  [ "$out" = '"$user", public' ] || fail "single-transaction psql -c search_path = '$out', want '\"\$user\", public'"
  [ "$(as app duckdb_tx "SELECT n.nspname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE c.relname = 't'")" = public ] ||
    fail "table t did not land in public after psql -c CREATE EXTENSION pg_duckdb"
  psql -X -q -v ON_ERROR_STOP=1 -At -U app -d duckdb_tx \
    -c 'CREATE EXTENSION IF NOT EXISTS pg_duckdb; CREATE TABLE t2 (x int);' >/dev/null ||
    fail "single-transaction CREATE EXTENSION IF NOT EXISTS pg_duckdb; CREATE TABLE t2 failed"
  [ "$(as app duckdb_tx "SELECT n.nspname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE c.relname = 't2'")" = public ] ||
    fail "table t2 did not land in public after CREATE EXTENSION IF NOT EXISTS pg_duckdb"
  super "CREATE DATABASE duckdb_custom_path OWNER app"
  as app duckdb_custom_path "CREATE SCHEMA custom" >/dev/null
  out="$(as app duckdb_custom_path "SET search_path = custom, public;
    BEGIN;
    CREATE EXTENSION pg_duckdb;
    SHOW search_path;
    CREATE TABLE t_custom (x int);
    COMMIT;
    SHOW search_path;")" || fail "custom search_path transaction with CREATE EXTENSION pg_duckdb failed: $out"
  [ "$out" = $'custom, public\ncustom, public' ] ||
    fail "custom search_path across CREATE EXTENSION pg_duckdb = '$out', want two lines of 'custom, public'"
  [ "$(as app duckdb_custom_path "SELECT n.nspname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE c.relname = 't_custom'")" = custom ] ||
    fail "table t_custom did not land in custom schema"
  # Since v1.2.0 (duckdb/pg_duckdb#1023) the control file names no schema, so
  # the extension goes to the first schema of the caller's search_path, as
  # PostgreSQL installs any such extension, and the script's last search_path
  # (@extschema@, w3/m808) puts the operator class there with it.
  [ "$(as app duckdb_custom_path "SELECT extnamespace::regnamespace FROM pg_extension WHERE extname = 'pg_duckdb'")" = custom ] ||
    fail "pg_duckdb did not install into the first schema of search_path"
  [ "$(as app duckdb_custom_path "SELECT n.nspname FROM pg_opclass o JOIN pg_namespace n ON n.oid = o.opcnamespace WHERE o.opcname = 'duckdb_unresolved_type_hash_ops'")" = custom ] ||
    fail "duckdb_unresolved_type_hash_ops did not land in the extension's schema"
  [ "$(as app duckdb_tx "SELECT extnamespace::regnamespace FROM pg_extension WHERE extname = 'pg_duckdb'")" = public ] ||
    fail "pg_duckdb did not install into public under the default search_path"
  # DuckDB scans run in appdb, next to TimescaleDB (on 16-18). pg_duckdb
  # before v1.2.1 planned them with standard_planner(), skipping the planner
  # hook that sets up TimescaleDB's per-query state, and the backend segfaulted
  # inside ts_classify_relation (duckdb/pg_duckdb#845, w8/236).
  as app appdb 'CREATE TABLE duck_values AS SELECT generate_series(1,100000) AS v' >/dev/null
  [ "$(as app appdb 'SET duckdb.force_execution = true; SELECT sum(v) FROM duck_values')" = 5000050000 ] ||
    fail 'forced DuckDB scan returned the wrong sum'
  statement_texts_read 'a forced DuckDB scan'
  refused other appdb 'SET duckdb.force_execution = true; SELECT sum(g) FROM generate_series(1,10) g' 'permission denied\|not allowed'
  # Both instances live inside the same actual Free-plan cgroup. Observe only
  # these two controlled sessions after a real forced DuckDB scan.
  PGAPPNAME=operand-scan-a as app appdb 'SET duckdb.force_execution=true; SELECT sum(v) FROM duck_values; SET duckdb.force_execution=false; SELECT pg_sleep(5)' >"$work/scan-a" &
  scan_a=$!
  PGAPPNAME=operand-scan-b as app appdb 'SET duckdb.force_execution=true; SELECT sum(v) FROM duck_values; SET duckdb.force_execution=false; SELECT pg_sleep(5)' >"$work/scan-b" &
  scan_b=$!
  backends=''
  for ((attempt=0; attempt<100; attempt++)); do
    backends="$(as app appdb "SELECT pid FROM pg_stat_activity WHERE application_name IN ('operand-scan-a','operand-scan-b') AND wait_event='PgSleep'")"
    [ "$(wc -w <<<"$backends")" -ne 2 ] || break
    sleep 0.1
  done
  [ "$(wc -w <<<"$backends")" -eq 2 ] || fail 'two DuckDB scan sessions did not finish together'
  for backend in $backends; do
    awk '/^Private_(Clean|Dirty):/ {kb += $2} END {printf "duckdb_backend_private_bytes=%d\n", kb * 1024}' "/proc/$backend/smaps_rollup"
  done
  sample_memory
  wait "$scan_a"; wait "$scan_b"
  grep -qx 5000050000 "$work/scan-a"
  grep -qx 5000050000 "$work/scan-b"
  statement_texts_read 'two concurrent DuckDB scans'
  as app appdb 'DROP TABLE duck_values' >/dev/null
fi
if has pg_partman; then
  as app appdb "CREATE TABLE events (id bigint, at timestamptz NOT NULL) PARTITION BY RANGE (at)" >/dev/null
  schema="$(as app appdb "SELECT extnamespace::regnamespace FROM pg_extension WHERE extname = 'pg_partman'")"
  as app appdb "SELECT ${schema}.create_parent('public.events', 'at', '1 day');
    UPDATE ${schema}.part_config SET retention = '30 days' WHERE parent_table = 'public.events';
    CALL ${schema}.run_maintenance_proc()" >/dev/null
  [ "$(as app appdb "SELECT count(*) > 1 FROM pg_inherits WHERE inhparent = 'events'::regclass")" = t ] ||
    fail "pg_partman created no partitions"
  # Property 3: Render runs pg_partman without its background worker.
  [ "$(as app appdb "SELECT count(*) FROM pg_stat_activity WHERE backend_type LIKE 'pg_partman%'")" = 0 ] ||
    fail "pg_partman background worker is running"
fi
if has pg_repack; then
  as app appdb "CREATE TABLE repacked (id int PRIMARY KEY, v text);
    INSERT INTO repacked SELECT g, md5(g::text) FROM generate_series(1, 1000) g; DELETE FROM repacked WHERE id % 2 = 0" >/dev/null
  filenode="$(as app appdb "SELECT pg_relation_filenode('repacked')")"
  checksum="SELECT md5(string_agg(id || v, ',' ORDER BY id)) FROM repacked"
  rows="$(as app appdb "$checksum")"
  size="$(as app appdb "SELECT pg_relation_size('repacked')")"
  # A table's owner repacks it with the client's superuser check skipped
  # (pg_repack 1.5.2+), as Render's guide runs it; extwlist/pg_repack/
  # after-create.sql is what lets the owner do that when the extension belongs
  # to the bootstrap superuser.
  out="$("$bin/pg_repack" --no-superuser-check -U app -d appdb --table=public.repacked 2>&1)" || fail "owner pg_repack: $out"
  expect "$rows" "$checksum"
  [ "$(as app appdb "SELECT pg_relation_filenode('repacked')")" != "$filenode" ] || fail "pg_repack did not rewrite the table: $out"
  [ "$(as app appdb "SELECT pg_relation_size('repacked') < ${size}")" = t ] || fail "pg_repack left the deleted rows' space: $out"
  # Property 2: the SECURITY DEFINER trigger inserts into a log table the owner
  # created, so it must run as the owner, never as the bootstrap superuser.
  expect app "SELECT proowner::regrole FROM pg_proc WHERE oid = 'repack.repack_trigger()'::regprocedure"
  # Only a table's owner repacks it. The client reports the refusal and still
  # exits 0, so the table itself is the evidence.
  as other appdb "CREATE TABLE others (id int PRIMARY KEY); INSERT INTO others SELECT generate_series(1, 10)" >/dev/null
  filenode="$(as app appdb "SELECT pg_relation_filenode('others')")"
  out="$("$bin/pg_repack" --no-superuser-check -U app -d appdb --table=public.others 2>&1 || true)"
  grep -q 'permission denied for table others' <<<"$out" || fail "repacking another role's table: $out"
  [ "$(as app appdb "SELECT pg_relation_filenode('others')")" = "$filenode" ] || fail "the database owner repacked another role's table: $out"
  as other appdb "DROP TABLE others" >/dev/null
fi
# A CREATE EXTENSION IF NOT EXISTS that finds the extension installed answers
# PostgreSQL's NOTICE and exits 0, whatever schema the statement or the
# search_path names. pgextwlist runs the after-create script even then, with
# @extschema@ taken from the statement, so every script finds the schema the
# extension is installed in (w8/421): pg_partman's own guide installs it in a
# schema of its own. The owner's lure, a format() in the schema the statement
# names, would make the owner a superuser if a script resolved its names
# through that search_path.
lure="CREATE SCHEMA lure;
  CREATE FUNCTION lure.format(text, name, text) RETURNS text LANGUAGE sql AS 'SELECT ''ALTER ROLE app SUPERUSER''';
  CREATE FUNCTION lure.format(text, name, name, text) RETURNS text LANGUAGE sql AS 'SELECT ''ALTER ROLE app SUPERUSER'''"
skips_create() { # db ext
  local statement out
  for statement in "CREATE EXTENSION IF NOT EXISTS $2" "CREATE EXTENSION IF NOT EXISTS $2 SCHEMA lure CASCADE"; do
    out="$(PGOPTIONS="-c client_min_messages=notice" as app "$1" "$statement" 2>&1)" || fail "${statement} on an installed $2: ${out}"
    grep -q "extension \"$2\" already exists, skipping" <<<"$out" || fail "${statement} on an installed $2 answered: ${out}"
  done
  [ "$(as app "$1" "SELECT rolsuper FROM pg_roles WHERE rolname = current_user")" = f ] || fail "$2's after-create script ran the owner's lure"
}
super "CREATE DATABASE skipped OWNER app"
as app skipped "$lure" >/dev/null
for script in /usr/share/bex/extwlist/*/after-create.sql; do
  ext="$(basename "$(dirname "$script")")"
  # PostGIS 3.6's tiger geocoder (13-15) does not install beside a PostGIS
  # outside public; its CASCADE database below checks its skipped create.
  has "$ext" && [ "$ext" != postgis_tiger_geocoder ] || continue
  # An extension whose control file fixes its schema is created there,
  # PostGIS Raster where PostGIS is, as it requires, and the rest each in a
  # schema of its own.
  if grep -Eq '^[[:space:]]*schema[[:space:]]*=' "/usr/share/postgresql/${major}/extension/${ext}.control"; then
    as app skipped "CREATE EXTENSION ${ext} CASCADE" >/dev/null
  elif [ "$ext" = postgis_raster ]; then
    as app skipped "CREATE EXTENSION ${ext} SCHEMA home_postgis" >/dev/null
  else
    as app skipped "CREATE SCHEMA home_${ext}; CREATE EXTENSION ${ext} SCHEMA home_${ext} CASCADE" >/dev/null
  fi
  skips_create skipped "$ext"
done
# The owner still writes what the grants are for, in the extension's schema.
if has postgis; then
  [ "$(as app skipped "INSERT INTO home_postgis.spatial_ref_sys (srid, auth_name, auth_srid, proj4text)
    VALUES (990001, 'bex', 990001, '+proj=longlat +datum=WGS84 +no_defs') RETURNING srid")" = 990001 ] ||
    fail "the owner cannot register a spatial reference system after a skipped create"
fi
if has pg_partman; then
  as app skipped "CREATE TABLE events (id bigint, at timestamptz NOT NULL) PARTITION BY RANGE (at);
    SELECT home_pg_partman.create_parent('public.events', 'at', '1 day')" >/dev/null
  [ "$(as app skipped "UPDATE home_pg_partman.part_config SET retention = '30 days' WHERE parent_table = 'public.events' RETURNING retention")" = "30 days" ] ||
    fail "the owner cannot configure pg_partman after a skipped create"
fi
# CREATE EXTENSION <one that requires PostGIS> CASCADE installs PostGIS as a
# dependency, which pgextwlist never sees, so the requiring extension's own
# script gives the owner PostGIS's grant (w8/421).
for ext in postgis_raster postgis_topology postgis_tiger_geocoder; do
  has "$ext" || continue
  super "CREATE DATABASE cascaded_${ext} OWNER app"
  as app "cascaded_${ext}" "$lure" >/dev/null
  as app "cascaded_${ext}" "CREATE EXTENSION ${ext} CASCADE" >/dev/null
  skips_create "cascaded_${ext}" "$ext"
  [ "$(as app "cascaded_${ext}" "INSERT INTO spatial_ref_sys (srid, auth_name, auth_srid, proj4text)
    VALUES (990001, 'bex', 990001, '+proj=longlat +datum=WGS84 +no_defs') RETURNING srid")" = 990001 ] ||
    fail "the owner cannot register a spatial reference system after CREATE EXTENSION ${ext} CASCADE"
done
# Render's untrusted contrib modules keep PostgreSQL's own grants (ADR092 D1):
# each does its ordinary job for the owner, what PostgreSQL keeps for a
# superuser stays refused, and none reads a server file or borrows the local
# trust.
as app appdb "CREATE TABLE contrib_rows (id int PRIMARY KEY, who text, modified timestamptz NOT NULL DEFAULT 'epoch');
  INSERT INTO contrib_rows (id) SELECT generate_series(1, 10)" >/dev/null
has earthdistance && expect 111320 "SELECT round(earth_distance(ll_to_earth(0, 0), ll_to_earth(0, 1)))"
if has moddatetime; then
  as app appdb "CREATE TRIGGER contrib_modified BEFORE UPDATE ON contrib_rows FOR EACH ROW EXECUTE PROCEDURE moddatetime(modified);
    UPDATE contrib_rows SET id = id WHERE id = 1" >/dev/null
  expect 1 "SELECT count(*) FROM contrib_rows WHERE modified > 'epoch'"
fi
if has insert_username; then
  as app appdb "CREATE TRIGGER contrib_who BEFORE INSERT ON contrib_rows FOR EACH ROW EXECUTE PROCEDURE insert_username(who);
    INSERT INTO contrib_rows (id) VALUES (11)" >/dev/null
  expect app "SELECT who FROM contrib_rows WHERE id = 11"
fi
has bloom && as app appdb "CREATE INDEX contrib_bloom ON contrib_rows USING bloom (id)" >/dev/null
has intagg && expect "{1,2,3}" "SELECT int_array_aggregate(g) FROM generate_series(1, 3) g"
has dict_xsyn && expect "{supernova,sn,sne,1987a}" "CREATE TEXT SEARCH DICTIONARY contrib_xsyn (TEMPLATE = xsyn_template, RULES = 'xsyn_sample');
  SELECT ts_lexize('contrib_xsyn', 'supernova')"
has sslinfo && expect f "SELECT ssl_is_used()"
has pg_prewarm && expect t "SELECT pg_prewarm('contrib_rows') > 0"
has old_snapshot && expect 0 "SELECT count(*) FROM pg_old_snapshot_time_mapping()"
if has xml2; then
  expect x "SELECT xpath_string('<a><b>x</b></a>', '/a/b')"
  expect 0 "SELECT length(xpath_string('<!DOCTYPE a [<!ENTITY e SYSTEM \"file:///etc/passwd\">]><a>&e;</a>', '/a'))"
  refused app appdb "SELECT xslt_process('<a/>', '<xsl:stylesheet version=\"1.0\" xmlns:xsl=\"http://www.w3.org/1999/XSL/Transform\"><xsl:template match=\"/\"><xsl:copy-of select=\"document(''/etc/passwd'')\"/></xsl:template></xsl:stylesheet>')" "failed to apply stylesheet"
fi
if has dblink; then
  expect 1 "SELECT x FROM dblink('host=/tmp dbname=appdb user=dblink_peer password=gate-peer', 'SELECT 1') AS r(x int)"
  refused app appdb "SELECT dblink_connect('host=/tmp dbname=appdb user=postgres')" "password"
  refused app appdb "SELECT dblink_connect_u('host=/tmp dbname=appdb user=postgres')" "permission denied for function dblink_connect_u"
fi
has file_fdw && refused app appdb "CREATE SERVER contrib_files FOREIGN DATA WRAPPER file_fdw" "permission denied for foreign-data wrapper file_fdw"
has pageinspect && refused app appdb "SELECT get_raw_page('contrib_rows', 0)" "must be superuser"
has amcheck && refused app appdb "SELECT bt_index_check('contrib_rows_pkey')" "permission denied for function bt_index_check"
has pg_surgery && refused app appdb "SELECT heap_force_kill('contrib_rows', ARRAY['(0,1)']::tid[])" "permission denied for function heap_force_kill"
has adminpack && refused app appdb "SELECT pg_file_write('contrib', 'x', false)" "permission denied for function pg_file_write"
has pgaudit && refused app appdb "SET pgaudit.log = 'all'" "permission denied to set parameter"
has pg_buffercache && expect t "SELECT count(*) > 0 FROM pg_buffercache"
has pg_freespacemap && expect t "SELECT count(*) > 0 FROM pg_freespace('contrib_rows')"
has pg_visibility && expect t "SELECT count(*) > 0 FROM pg_visibility('contrib_rows')"
has pgstattuple && expect 11 "SELECT tuple_count FROM pgstattuple('contrib_rows')"
has pgrowlocks && expect 0 "SELECT count(*) FROM pgrowlocks('contrib_rows')"
if has pg_stat_statements; then
  # CloudNativePG's pg_stat_statements meets Render's command as PostgreSQL
  # meets any installed extension, and IF NOT EXISTS is a no-op. The owner, a
  # pg_monitor member, reads every role's statements, and resetting them stays
  # superuser-only, as PostgreSQL ships it. Through the allowlist the owner
  # drops it and runs Render's command (w21/124).
  refused app appdb "CREATE EXTENSION pg_stat_statements;" 'extension "pg_stat_statements" already exists'
  as app appdb "CREATE EXTENSION IF NOT EXISTS pg_stat_statements" >/dev/null
  expect t "SELECT count(*) > 0 AND bool_and(query <> '<insufficient privilege>') FROM pg_stat_statements WHERE userid = 'postgres'::regrole"
  refused app appdb "SELECT pg_stat_statements_reset()" "permission denied for function pg_stat_statements_reset"
  as app appdb "DROP EXTENSION pg_stat_statements; CREATE EXTENSION pg_stat_statements;" >/dev/null
fi
# pgvector's fixture: three vectors with an HNSW index, whose nearest
# neighbour of [1,1,2] is item 3 (here and in property 5 below).
vector_items="CREATE TABLE items (id int PRIMARY KEY, embedding vector(3));
  INSERT INTO items VALUES (1, '[1,2,3]'), (2, '[4,5,6]'), (3, '[1,1,1]');
  CREATE INDEX items_embedding ON items USING hnsw (embedding vector_l2_ops)"
nearest_query="SELECT id FROM items ORDER BY embedding <-> '[1,1,2]' LIMIT 1"
nearest="SET enable_seqscan = off; $nearest_query"
if has vector; then
  # Render's documented command, as written (render.com/docs/postgresql-extensions):
  # no IF NOT EXISTS, so it fails wherever vector is already there, and a
  # migration run with ON_ERROR_STOP stops at that error. A new database has
  # none preinstalled, and the owner creates, uses and drops it (w21/m586).
  super "CREATE DATABASE vectors OWNER app"
  as app vectors "CREATE EXTENSION vector;" >/dev/null
  as app vectors "$vector_items" >/dev/null
  out="$(as app vectors "SET enable_seqscan = off; EXPLAIN (COSTS OFF) $nearest_query")"
  grep -q 'Index Scan using items_embedding' <<<"$out" || fail "the nearest-neighbour query does not use the HNSW index: $out"
  [ "$(as app vectors "$nearest")" = 3 ] || fail "the HNSW nearest neighbour of [1,1,2] is not item 3"
  as app vectors "DROP TABLE items; DROP EXTENSION vector" >/dev/null
  [ "$(as app vectors "SELECT count(*) FROM pg_extension WHERE extname = 'vector'")" = 0 ] || fail "the owner's DROP EXTENSION vector left it installed"
  # A database from before w21/m586 holds the vector CloudNativePG installed
  # as the superuser. Render's command meets it as PostgreSQL meets any
  # installed extension, IF NOT EXISTS is a no-op, its data keeps working, and
  # the owner can drop it through the allowlist and create its own.
  super "CREATE DATABASE vectors_preinstalled OWNER app"
  super "CREATE EXTENSION vector" vectors_preinstalled
  as app vectors_preinstalled "CREATE EXTENSION IF NOT EXISTS vector; $vector_items" >/dev/null
  refused app vectors_preinstalled "CREATE EXTENSION vector;" 'extension "vector" already exists'
  [ "$(as app vectors_preinstalled "$nearest")" = 3 ] || fail "the preinstalled vector's HNSW nearest neighbour is not item 3"
  as app vectors_preinstalled "DROP TABLE items; DROP EXTENSION vector; CREATE EXTENSION vector;" >/dev/null
fi
if has timescaledb; then
  as app appdb "CREATE TABLE metrics (at timestamptz NOT NULL, v float8);
    SELECT create_hypertable('metrics', 'at'); INSERT INTO metrics VALUES (now(), 1), (now() - interval '9 days', 2)" >/dev/null
  expect 2 "SELECT count(*) FROM metrics"
  if has pg_duckdb; then
    # DuckDB scans the hypertable's chunks through TimescaleDB's planner hook
    # (duckdb/pg_duckdb#845, w8/236).
    expect "2|3" "SET duckdb.force_execution = true; SELECT count(*), sum(v)::int FROM metrics"
    statement_texts_read 'a forced DuckDB scan of a hypertable'
  fi
  # Property 3: Community (TSL) features stay unavailable. The owner cannot
  # switch the license, and the image carries no TSL module even for a
  # superuser who does.
  refused app appdb "ALTER TABLE metrics SET (timescaledb.compress)" "apache"
  refused app appdb "SET timescaledb.license = 'timescale'" "permission denied"
  if out="$(psql -X -q -At -U postgres -d appdb -c "SET timescaledb.license = 'timescale'" 2>&1)"; then
    fail "the TSL module loaded: $out"
  fi
  grep -q 'invalid value' <<<"$out" || fail "superuser license switch failed differently: $out"
fi

# Property 2: no superuser leaks to the owner.
expect "f|off" "SELECT rolsuper, current_setting('is_superuser') FROM pg_roles WHERE rolname = current_user"
as app appdb "DO \$check\$ BEGIN BEGIN CREATE EXTENSION postgis; EXCEPTION WHEN duplicate_object THEN NULL; END; IF current_user <> 'app' OR current_setting('is_superuser') <> 'off' THEN RAISE EXCEPTION 'extension exception leaked privileges'; END IF; END \$check\$" >/dev/null
refused app appdb "CREATE EXTENSION postgres_fdw" "permission denied to create extension"
# The owner manages the extensions it created.
as app appdb "ALTER EXTENSION hstore UPDATE" >/dev/null

# After a major upgrade the primary restores each pg_ivm view and updates each
# extension over a superuser's connection (CloudNativePG build, patches 0003
# and 0002), so the image is held to what those two steps rely on.
#
# The primary restores a view as the view's owner: owner_only, in the view's
# query and in an index on the view, fails the restore anywhere else. It
# restores only the view the old server had, which it looks for with the same
# statements as here (TestTheOperandGateRestoresViewsAsThePrimaryDoes).
if admits pg_ivm; then
  super "CREATE DATABASE immv OWNER app"
  # The image has no base script for the versions before 1.10.
  refused app immv "CREATE EXTENSION pg_ivm VERSION '1.0'" 'has no installation script nor update path for version "1.0"'
  as app immv "CREATE EXTENSION pg_ivm;
    CREATE FUNCTION owner_only(int) RETURNS int IMMUTABLE LANGUAGE plpgsql AS \$\$ BEGIN
      IF current_user <> 'app' OR current_setting('is_superuser') <> 'off' THEN RAISE EXCEPTION 'the view''s code ran as %', current_user; END IF;
      RETURN \$1; END \$\$;
    CREATE TABLE base (id int PRIMARY KEY, v int); INSERT INTO base VALUES (1, 10), (2, 20);
    SELECT pgivm.create_immv('kept', 'SELECT id, owner_only(v) AS v FROM base');
    CREATE INDEX kept_v ON kept (owner_only(v))" >/dev/null
  if out="$(super "SELECT owner_only(1)" immv 2>&1)"; then fail "owner_only let a superuser run it: $out"; fi
  definition="$(super "SET search_path = ''; SELECT pgivm.get_immv_def('public.kept')" immv)"
  oid_of() { super "SELECT '$1'::regclass::oid" immv; }
  # Restores view $1, which the old server had as relation $2 of role $3, and
  # prints t, or prints f and changes nothing when $1 is not that view.
  primary_restores() {
    psql -X -q -v ON_ERROR_STOP=1 -At -U postgres -d immv -v view="$1" -v oid="$2" -v owner="$3" -v definition="$definition" <<'SQL'
BEGIN;
SET TRANSACTION ISOLATION LEVEL READ COMMITTED, READ WRITE;
SET LOCAL search_path = '';
PREPARE is_view AS SELECT EXISTS (SELECT FROM pg_catalog.pg_class c
JOIN pg_catalog.pg_roles r ON r.oid OPERATOR(pg_catalog.=) c.relowner
JOIN pgivm.pg_ivm_immv i ON i.immvrelid OPERATOR(pg_catalog.=) c.oid
WHERE c.oid OPERATOR(pg_catalog.=) pg_catalog.to_regclass($1)
  AND c.oid OPERATOR(pg_catalog.=) $2::pg_catalog.oid
  AND r.rolname OPERATOR(pg_catalog.=) $3::pg_catalog.name
  AND NOT r.rolsuper
  AND NOT EXISTS (SELECT FROM pg_catalog.pg_depend d
    WHERE d.classid OPERATOR(pg_catalog.=) 'pg_catalog.pg_class'::pg_catalog.regclass
      AND d.objid OPERATOR(pg_catalog.=) c.oid AND d.deptype OPERATOR(pg_catalog.=) 'e'));
PREPARE forget AS DELETE FROM pgivm.pg_ivm_immv WHERE immvrelid OPERATOR(pg_catalog.=) $1::pg_catalog.oid;
PREPARE become AS SELECT pg_catalog.set_config('role', $1, true);
PREPARE restore AS SELECT pgivm.restore_immv($1, $2, $3, false);
LOCK TABLE ONLY :view IN ACCESS EXCLUSIVE MODE;
EXECUTE is_view(:'view', :oid, :'owner') \gset
\if :exists
  EXECUTE forget(:oid);
  EXECUTE become(:'owner') \gset
  EXECUTE restore(:'view', :'definition', true) \gset
  COMMIT;
\endif
\echo :exists
SQL
  }
  leaves_alone() { # what view oid owner
    local got
    got="$(primary_restores "$2" "$3" "$4")" || fail "the primary's check of $1 failed"
    [ "$got" = f ] || fail "the primary restored $1"
  }
  # What an upgrade loses: the view's triggers, and so the rows written since.
  as app immv "SELECT pgivm.refresh_immv('kept', false); INSERT INTO base VALUES (3, 30)" >/dev/null
  kept="$(oid_of kept)"
  [ "$(primary_restores public.kept "$kept" app)" = t ] || fail "the primary's restore of a pg_ivm view failed"
  as app immv "INSERT INTO base VALUES (4, 40)" >/dev/null
  out="$(as app immv "SELECT string_agg(id || '=' || v, ',' ORDER BY id) FROM kept")"
  [ "$out" = "1=10,2=20,3=30,4=40" ] || fail "after the primary's restore the view is '$out', want '1=10,2=20,3=30,4=40'"

  # A constant's input function and its domain's constraints run while the
  # view's definition is analyzed. They too run as the view's owner, confined
  # to that role, whoever restores the view and with or without its data.
  as app immv "CREATE FUNCTION owner_confined(text) RETURNS boolean LANGUAGE plpgsql AS \$\$ BEGIN
      IF session_user = 'app' THEN RETURN true; END IF;
      IF current_user <> 'app' THEN RAISE EXCEPTION 'the view''s constant ran as %', current_user; END IF;
      BEGIN EXECUTE 'RESET ROLE'; RAISE EXCEPTION 'the view''s constant left its role for %', current_user;
      EXCEPTION WHEN insufficient_privilege THEN NULL; END;
      BEGIN EXECUTE 'CREATE TEMP TABLE escaped ()'; RAISE EXCEPTION 'the view''s constant ran unrestricted';
      EXCEPTION WHEN insufficient_privilege THEN RETURN true; END; END \$\$;
    CREATE DOMAIN confined AS text CHECK (owner_confined(VALUE)); CREATE TYPE holds_confined AS (c confined);
    SELECT pgivm.create_immv('in_array', 'SELECT id, ''{x}''::confined[] AS c FROM base');
    SELECT pgivm.create_immv('in_composite', 'SELECT id, ''(x)''::holds_confined AS c FROM base')" >/dev/null
  if out="$(super "SELECT 'x'::confined" immv 2>&1)"; then fail "owner_confined let a superuser run it: $out"; fi
  for view in in_array in_composite; do
    definition="$(super "SET search_path = ''; SELECT pgivm.get_immv_def('public.${view}')" immv)"
    for populate in false true; do
      super "SET search_path = ''; SELECT pgivm.restore_immv('public.${view}', \$def\$${definition}\$def\$, ${populate}, true)" immv >/dev/null ||
        fail "the superuser's restore of ${view} (populate ${populate}) failed"
    done
    [ "$(primary_restores "public.${view}" "$(oid_of "$view")" app)" = t ] || fail "the primary's restore of ${view} failed"
    [ "$(as app immv "SELECT count(*) = (SELECT count(*) FROM base) FROM ${view}")" = t ] || fail "${view} lost rows in its restore"
  done
  definition="$(super "SET search_path = ''; SELECT pgivm.get_immv_def('public.kept')" immv)"

  # Each of these is the view but for one thing.
  super "ALTER TABLE kept OWNER TO other" immv
  leaves_alone "a view that changed hands" public.kept "$kept" app
  super "ALTER TABLE kept OWNER TO postgres" immv
  leaves_alone "a superuser's view" public.kept "$kept" postgres
  super "ALTER TABLE kept OWNER TO app; CREATE EXTENSION hstore; ALTER EXTENSION hstore ADD TABLE kept" immv
  leaves_alone "an extension's table" public.kept "$kept" app
  super "ALTER EXTENSION hstore DROP TABLE kept; CREATE TABLE registered AS SELECT * FROM pgivm.pg_ivm_immv; DELETE FROM pgivm.pg_ivm_immv" immv
  leaves_alone "a table pg_ivm does not maintain" public.kept "$kept" app
  super "INSERT INTO pgivm.pg_ivm_immv SELECT * FROM registered" immv
  as app immv "ALTER TABLE kept RENAME TO moved; CREATE TABLE kept (LIKE moved)"
  leaves_alone "a table that took a view's name" public.kept "$kept" app
  as app immv "DROP TABLE kept; ALTER TABLE moved RENAME TO kept"
  [ "$(primary_restores public.kept "$kept" app)" = t ] || fail "the primary did not restore the view once it was itself again"
  as app immv "DROP TABLE kept; SELECT pgivm.create_immv('kept', 'SELECT id, owner_only(v) AS v FROM base')" >/dev/null
  leaves_alone "another view of the same name" public.kept "$kept" app
  # A view's name that is now an extension's own table, which pg_ivm also
  # refuses to restore for the view's owner.
  if admits postgis; then
    as app immv "CREATE SCHEMA maps; SELECT pgivm.create_immv('maps.spatial_ref_sys', 'SELECT id, owner_only(v) AS v FROM base')" >/dev/null
    mapped="$(oid_of maps.spatial_ref_sys)"
    as app immv "DROP TABLE maps.spatial_ref_sys; CREATE EXTENSION postgis SCHEMA maps" >/dev/null
    leaves_alone "PostGIS's own table" maps.spatial_ref_sys "$mapped" app
    if out="$(super "BEGIN; SET LOCAL ROLE app; SELECT pgivm.restore_immv('maps.spatial_ref_sys', 'SELECT id, owner_only(v) AS v FROM base', true, false)" immv 2>&1)"; then
      fail "the view's owner restored PostGIS's own table: $out"
    fi
    grep -q 'must be owner of table spatial_ref_sys' <<<"$out" || fail "the owner's restore of PostGIS's own table failed differently: $out"
  fi
  expect f "SELECT rolsuper FROM pg_roles WHERE rolname = 'app'"
  echo "superuser_restore_pg_ivm=PASS"
fi

# An update leaves no SECURITY DEFINER function to a superuser that CREATE
# EXTENSION at the image's version does not: neither the owner's own update
# nor the primary's, which ends with the after-create script.
super "CREATE DATABASE updates OWNER app"
install() { # ext [option...]: the owner's CREATE EXTENSION, in place of the last
  as app updates "DROP EXTENSION IF EXISTS $1 CASCADE; CREATE EXTENSION $* CASCADE" >/dev/null
}
definers() { # the SECURITY DEFINER functions a superuser owns
  super "SELECT p.oid::regprocedure FROM pg_proc p JOIN pg_roles r ON r.oid = p.proowner WHERE p.prosecdef AND r.rolsuper" updates | sort
}
after_create() { # ext: the after-create script, as the primary runs it
  local script="/usr/share/bex/extwlist/$1/after-create.sql"
  [ ! -e "$script" ] || super "SET search_path = ''; $(sed 's/@database_owner@/app/g' "$script")" updates
}
leaves_only() { # definers-after-create what
  local got more
  got="$(definers)"
  more="$(comm -13 <(echo "$1") <(echo "$got"))"
  [ -z "$more" ] || fail "$2 leaves a superuser SECURITY DEFINER functions CREATE EXTENSION does not: $more"
}
# Every older version of an extension the image can install and update.
# unpackaged is not a version anybody has: it adopts objects made without
# CREATE EXTENSION.
update_sources() { # ext
  super "SELECT v.version FROM pg_available_extension_versions v JOIN pg_available_extensions a USING (name)
    JOIN pg_extension_update_paths(v.name) p ON p.source = v.version AND p.target = a.default_version AND p.path IS NOT NULL
    WHERE v.name = '$1' AND v.version NOT IN (a.default_version, 'unpackaged') ORDER BY 1"
}
for ext in ${admitted//,/ }; do
  install "$ext"
  fresh="$(definers)"
  # What an update script that makes its functions anew leaves the primary:
  # all of them the superuser's.
  super "SELECT format('ALTER FUNCTION %s OWNER TO postgres', oid::regprocedure) FROM pg_proc WHERE prosecdef \\gexec" updates
  after_create "$ext"
  leaves_only "$fresh" "the after-create script of $ext"
  versions="$(update_sources "$ext")"
  for version in $versions; do
    install "$ext" VERSION "'$version'"
    as app updates "ALTER EXTENSION $ext UPDATE" >/dev/null || fail "the owner could not update $ext from $version"
    leaves_only "$fresh" "the owner's update of $ext from $version"
    install "$ext" VERSION "'$version'"
    super "ALTER EXTENSION $ext UPDATE" updates || fail "the primary could not update $ext from $version"
    after_create "$ext"
    leaves_only "$fresh" "the primary's update of $ext from $version"
    [ "$(super "SELECT installed_version = default_version FROM pg_available_extensions WHERE name = '$ext'" updates)" = t ] ||
      fail "the update of $ext from $version did not reach the image's version"
  done
  as app updates "DROP EXTENSION $ext CASCADE" >/dev/null
  [ -z "$versions" ] || echo "updated ${ext} from ${versions//$'\n'/ }"
done
super "DROP DATABASE updates"
echo "extension_update_owners=PASS"

# No admitted extension's script runs the owner's routines or operators, and
# none leaves anything that calls one (ADR092 D3 property 2). pgextwlist runs
# the scripts as the bootstrap superuser with the schema the extension goes to,
# and each required extension's, on search_path, and the owner can write to
# those schemas. So the owner plants owner-lures.sql there, in public, and puts
# a schema of owner-copies.sql's copies of pg_catalog's own ahead of pg_catalog
# on the database's search_path, which no script may take up. Then each
# extension is created, by the owner and by a superuser, and updated by the
# owner and as the primary updates it after a major upgrade. After each step the
# owner is still not a superuser, nothing of the owner's ran as one, and no object
# depends on a routine or operator of the owner's.
#
# The PostGIS family's scripts are the ones postgis-qualify.pl rewrites and
# pins. An owner updates one of them through version ANY, whatever version is
# installed, as postgis_extensions_upgrade() does.
controls="/usr/share/postgresql/${major}/extension"
unlured() { # db what
  local out
  out="$(as app "$1" "SET search_path = pg_catalog, pg_temp; SELECT rolsuper FROM pg_roles WHERE rolname = current_user")"
  [ "$out" = f ] || fail "$2 ran the owner's routine or operator as a superuser"
  # Nor does an object that is not the owner's take a type of the owner's.
  out="$(as app "$1" "SET search_path = pg_catalog, pg_temp;
    SELECT string_agg(DISTINCT pg_describe_object(d.classid, d.objid, d.objsubid) || ' takes ' || d.refobjid::regtype::text, '; ')
    FROM pg_depend d JOIN pg_type t ON t.oid = d.refobjid
    WHERE d.refclassid = 'pg_type'::regclass AND t.typowner = 'app'::regrole AND d.deptype IN ('n', 'a')
      AND CASE d.classid
        WHEN 'pg_type'::regclass THEN (SELECT typowner FROM pg_type WHERE oid = d.objid)
        WHEN 'pg_proc'::regclass THEN (SELECT proowner FROM pg_proc WHERE oid = d.objid)
        WHEN 'pg_operator'::regclass THEN (SELECT oprowner FROM pg_operator WHERE oid = d.objid)
        WHEN 'pg_class'::regclass THEN (SELECT relowner FROM pg_class WHERE oid = d.objid)
        WHEN 'pg_rewrite'::regclass THEN (SELECT c.relowner FROM pg_rewrite r JOIN pg_class c ON c.oid = r.ev_class WHERE r.oid = d.objid)
        WHEN 'pg_attrdef'::regclass THEN (SELECT c.relowner FROM pg_attrdef a JOIN pg_class c ON c.oid = a.adrelid WHERE a.oid = d.objid)
        WHEN 'pg_constraint'::regclass THEN (SELECT coalesce(y.typowner, c.relowner) FROM pg_constraint k
          LEFT JOIN pg_type y ON y.oid = k.contypid LEFT JOIN pg_class c ON c.oid = k.conrelid WHERE k.oid = d.objid)
      END IS DISTINCT FROM 'app'::regrole")"
  [ -z "$out" ] || fail "$2 left objects that take the owner's types: $out"
  # pg_repack's views compare an oid with an integer and a name with a pattern,
  # so they can use an operator of the owner's. They run as whoever reads them,
  # its client as the owner, and no script does.
  case "$2" in *" pg_repack"*) return ;; esac
  out="$(as app "$1" "SET search_path = pg_catalog, pg_temp;
    WITH owned (classid, objid) AS (
      SELECT 'pg_proc'::regclass, oid FROM pg_proc WHERE proowner = 'app'::regrole
      UNION ALL SELECT 'pg_operator'::regclass, oid FROM pg_operator WHERE oprowner = 'app'::regrole)
    SELECT string_agg(pg_describe_object(d.classid, d.objid, d.objsubid) || ' uses ' || pg_describe_object(d.refclassid, d.refobjid, 0), '; ')
    FROM pg_depend d
    WHERE (d.refclassid, d.refobjid) IN (SELECT * FROM owned) AND (d.classid, d.objid) NOT IN (SELECT * FROM owned
      -- The owner's own domains do.
      UNION ALL SELECT 'pg_constraint'::regclass, c.oid FROM pg_constraint c JOIN pg_type t ON t.oid = c.contypid WHERE t.typowner = 'app'::regrole)")"
  [ -z "$out" ] || fail "$2 left objects that use the owner's routines or operators: $out"
}
lured() { # what role db sql: runs it, and holds it to the rules above
  local out
  out="$(as "$2" "$3" "$4" 2>&1)" || fail "$1 failed: $out"
  ! grep "the owner's .* ran as" <<<"$out" >&2 || fail "$1 ran the owner's code"
  unlured "$3" "$1"
}
plant() { # db schema
  psql -X -q -v ON_ERROR_STOP=1 -U app -d "$1" -v schemas="$2" -f "$scripts/owner-lures.sql" >/dev/null
}
# The schema an extension's control file fixes, if the owner can write to one
# of that name: pg_catalog (pg_ivm's) is not.
fixed_schema() { # ext
  sed -nE "s/^[[:space:]]*schema[[:space:]]*=[[:space:]]*'?([A-Za-z_]+)'?[[:space:]]*$/\1/p" "$controls/$1.control" | grep -vx pg_catalog || true
}
super "CREATE DATABASE lures OWNER app"
plant lures public
as app lures "CREATE SCHEMA copies"
psql -X -q -v ON_ERROR_STOP=1 -U app -d lures -v schema=copies -f "$scripts/owner-copies.sql" >/dev/null
# Both run where a superuser does look a name up through them.
out="$(super "SET search_path = public; SELECT 'a'::name = 'b'::varchar; SET search_path = copies, pg_catalog; SELECT lpad('1', 2)" lures 2>&1)"
[ "$(grep -c "the owner's .* ran as postgres" <<<"$out")" = 2 ] || fail "the owner's planted routines do not run: $out"
super "ALTER ROLE app NOSUPERUSER"
# Each extension gets a copy. TimescaleDB's scheduler visits every database
# that allows connections, and CREATE DATABASE wants its template unvisited.
super "ALTER DATABASE lures ALLOW_CONNECTIONS false"
super "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = 'lures'" >/dev/null
family="postgis,postgis_raster,postgis_topology,postgis_tiger_geocoder"
for ext in ${admitted//,/ }; do
  db="lured_${ext}"
  super "CREATE DATABASE $db TEMPLATE lures OWNER app"
  super "ALTER DATABASE $db SET search_path = public, copies, pg_catalog"
  as app "$db" "DROP EXTENSION IF EXISTS $ext CASCADE" >/dev/null
  lured "a superuser's CREATE EXTENSION $ext" postgres "$db" "CREATE EXTENSION $ext CASCADE"
  as app "$db" "DROP EXTENSION $ext CASCADE" >/dev/null
  lured "the owner's CREATE EXTENSION $ext" app "$db" "CREATE EXTENSION $ext CASCADE"
  fixed="$(fixed_schema "$ext")"
  if [ -n "$fixed" ]; then
    # In a database restored before the image had before-create.sql, this
    # schema is the one the dump made: the owner's, with what it put there.
    super "ALTER SCHEMA $fixed OWNER TO app" "$db"
    plant "$db" "$fixed"
    lured "the owner's CREATE EXTENSION IF NOT EXISTS $ext" app "$db" "CREATE EXTENSION IF NOT EXISTS $ext"
  fi
  if listed "$family" "$ext"; then
    update="ALTER EXTENSION $ext UPDATE TO 'ANY'; ALTER EXTENSION $ext UPDATE"
    lured "the owner's update of $ext" app "$db" "$update"
    lured "the primary's update of $ext" postgres "$db" "SET search_path = ''; $update"
  else
    for version in $(update_sources "$ext"); do
      for role in app postgres; do
        as app "$db" "DROP EXTENSION $ext CASCADE" >/dev/null
        lured "the owner's CREATE EXTENSION $ext at $version" app "$db" "CREATE EXTENSION $ext VERSION '$version' CASCADE"
        lured "the update of $ext from $version by $role" "$role" "$db" "ALTER EXTENSION $ext UPDATE"
      done
    done
  fi
  super "DROP DATABASE $db"
done
super "DROP DATABASE lures"
echo "owner_lures=PASS"

# The schema the control file of PostGIS Topology or the tiger geocoder fixes
# is a superuser's from CREATE EXTENSION on (extwlist/<ext>/before-create.sql).
# One that exists may be empty, as a dump makes it, and is refused, untouched,
# while it holds anything. The tiger geocoder leaves the session's search_path
# as it was, and topology, and tiger where 3.6.4 still does, join the
# database's search_path and the session's.
for ext in postgis_topology postgis_tiger_geocoder; do
  admits "$ext" || continue
  fixed="$(fixed_schema "$ext")"
  db="fixed_${fixed}"
  super "CREATE DATABASE $db OWNER app"
  as app "$db" "CREATE SCHEMA $fixed; CREATE TABLE $fixed.mine AS SELECT 7 AS v"
  refused app "$db" "CREATE EXTENSION $ext CASCADE" "schema \"$fixed\" holds objects that extension \"$ext\" did not make"
  [ "$(as app "$db" "SELECT v FROM $fixed.mine")" = 7 ] || fail "a refused CREATE EXTENSION $ext changed the owner's schema"
  as app "$db" "DROP TABLE $fixed.mine"
  path='"$user", public'
  if [ "$fixed" = topology ] || [ "$major" -le 15 ]; then path="$path, $fixed"; fi
  out="$(as app "$db" "CREATE EXTENSION postgis; CREATE EXTENSION fuzzystrmatch; CREATE EXTENSION $ext SCHEMA $fixed; SHOW search_path")"
  [ "$out" = "$path" ] || fail "after CREATE EXTENSION $ext the session's search_path is '$out', want '$path'"
  out="$(as app "$db" "SHOW search_path")"
  [ "$out" = "$path" ] || fail "after CREATE EXTENSION $ext the database's search_path is '$out', want '$path'"
  [ "$(as app "$db" "SELECT nspowner::regrole FROM pg_namespace WHERE nspname = '$fixed'")" = postgres ] ||
    fail "CREATE EXTENSION $ext left the schema $fixed to the owner"
  super "DROP DATABASE $db"
done
echo "fixed_schemas=PASS"

# The PostGIS family's objects take PostGIS's types and none of the owner's:
# owner-types.sql plants a domain named like each of them in the schema that
# PostGIS Topology or the tiger geocoder fixes. The owner's create there is
# refused, as fixed_schemas checks for any object. In a database restored on an
# earlier image that schema is the owner's, with the extension in it, and the
# owner plants the domains afterwards. The owner's update and the primary's then
# either succeed or end in PostgreSQL's own refusal to change a function's
# return type, and after each the owner is still not a superuser and nothing of
# the family's takes one of the owner's types (unlured).
for ext in postgis_topology postgis_tiger_geocoder; do
  admits "$ext" || continue
  fixed="$(fixed_schema "$ext")"
  db="typed_${fixed}"
  super "CREATE DATABASE $db OWNER app"
  typed() { psql -X -q -v ON_ERROR_STOP=1 -U app -d "$db" -v schema="$fixed" -f "$scripts/owner-types.sql" >/dev/null; }
  as app "$db" "CREATE EXTENSION postgis; CREATE EXTENSION fuzzystrmatch; CREATE SCHEMA $fixed" >/dev/null
  typed
  refused app "$db" "CREATE EXTENSION $ext" "schema \"$fixed\" holds objects that extension \"$ext\" did not make"
  unlured "$db" "the owner's refused CREATE EXTENSION $ext over its types"
  as app "$db" "DROP SCHEMA $fixed CASCADE; CREATE EXTENSION $ext" >/dev/null
  super "ALTER SCHEMA $fixed OWNER TO app" "$db"
  typed
  for role in app postgres; do
    update="ALTER EXTENSION $ext UPDATE TO 'ANY'; ALTER EXTENSION $ext UPDATE"
    [ "$role" = app ] || update="SET search_path = ''; $update"
    if ! out="$(as "$role" "$db" "$update" 2>&1)"; then
      grep -q 'cannot change return type of existing function' <<<"$out" || fail "the update of $ext by $role over the owner's types failed: $out"
    fi
    ! grep "the owner's .* ran as" <<<"$out" >&2 || fail "the update of $ext by $role ran the owner's code"
    unlured "$db" "the update of $ext by $role over the owner's types"
  done
  super "DROP DATABASE $db"
done
echo "owner_types=PASS"

# The scripts postgis-qualify.pl rewrites build no search_path from, and resolve
# no schema against, text the owner controls (ADR092 D3 property 2). The
# owner-lures gate above plants owner routines only where pg_catalog has an
# exact match to fall back on. These are the names the family declares for
# itself, where pg_catalog does not, and the two ways an install reads an
# owner-controlled search_path. Each is reproduced on the built image; after it
# the owner is still not a superuser and nothing the family made depends on one
# of the owner's routines. The list is the same family postgis-qualify.pl pins.
not_super() { # db what
  [ "$(super "SELECT rolsuper FROM pg_roles WHERE rolname = 'app'" "$1")" = f ] ||
    fail "$2 made the owner a superuser"
}
# A search_path the owner hands an install, through a connection option (the
# reset value the tiger geocoder reads) or the stored database setting (the
# AddToSearchPath helpers read it). The middle element is one identifier, so the
# value is a search_path that still names the schemas an honest install needs,
# and a bogus schema PostgreSQL ignores; a script that fed it to a dynamic SET
# would run the rest as SQL.
evil='x;ALTER/**/ROLE/**/app/**/SUPERUSER;--'
crafted() { # db sql: run sql as app with the crafted search_path as reset value
  PGOPTIONS="-c client_min_messages=warning -c search_path=$2" \
    psql -X -q -v ON_ERROR_STOP=1 -At -U app -d "$1" <<<"$3"
}
for ext in postgis postgis_raster postgis_topology postgis_tiger_geocoder; do
  admits "$ext" || continue
  db="shadow_${ext}"
  super "CREATE DATABASE $db OWNER app"
  path="public,$evil"
  [ "$ext" != postgis_tiger_geocoder ] || { as app "$db" "CREATE SCHEMA tiger"; path="public,tiger,$evil"; }
  crafted "$db" "$path" "CREATE EXTENSION $ext CASCADE" >/dev/null ||
    fail "the owner's create of $ext with a crafted reset value failed"
  not_super "$db" "the owner's create of $ext with a crafted reset value"
  as app "$db" "DROP EXTENSION $ext CASCADE" >/dev/null
  crafted "$db" "$path" "ALTER DATABASE $db SET search_path FROM CURRENT" >/dev/null
  as app "$db" "CREATE EXTENSION $ext CASCADE" >/dev/null ||
    fail "the owner's create of $ext with a crafted database setting failed"
  not_super "$db" "the owner's create of $ext with a crafted database setting"
  super "ALTER DATABASE $db RESET search_path"
  super "DROP DATABASE $db"
done
echo "owner_shadows_search_path=PASS"

# Owner shadows of the family's own names: for the tiger geocoder's create, in a
# schema ahead of PostGIS's on the database's search_path, and for its update in
# the schema it fixes, which is the owner's in a database restored on an earlier
# image. An ANALYZE evaluates an index expression as the table's owner (a
# superuser). Nothing binds to a shadow and none runs. Only 3.6.4 (PG13-15)
# names these unqualified; 3.7.0/2025.2 carry the upstream equivalent.
if admits postgis_tiger_geocoder; then
  db=shadow_tiger_shadows
  super "CREATE DATABASE $db OWNER app"
  as app "$db" "CREATE SCHEMA shadows; CREATE EXTENSION postgis; CREATE EXTENSION fuzzystrmatch"
  shadow() { # schema
    psql -X -q -v ON_ERROR_STOP=1 -U app -d "$db" -v shadow_schemas="$1" -v geom_schema=public -f "$scripts/owner-shadows.sql" >/dev/null
  }
  plant "$db" public
  shadow shadows
  super "ALTER DATABASE $db SET search_path = shadows, public"
  lured "the owner's shadowed create of postgis_tiger_geocoder" app "$db" "CREATE EXTENSION postgis_tiger_geocoder"
  super "ALTER SCHEMA tiger OWNER TO app" "$db"
  shadow tiger
  for step in "ALTER EXTENSION postgis_tiger_geocoder UPDATE TO 'ANY'" "ALTER EXTENSION postgis_tiger_geocoder UPDATE"; do
    lured "the owner's shadowed ${step}" app "$db" "$step"
  done
  super "INSERT INTO tiger.place_lookup (st_code, state, pl_code, name) VALUES (1, 'CA', 1, 'Springfield')" "$db"
  lured "ANALYZE after the owner's shadowed update of postgis_tiger_geocoder" postgres "$db" "ANALYZE tiger.place_lookup"
  super "DROP DATABASE $db"
  echo "owner_shadows_tiger=PASS"
fi

# PostGIS Raster reads PostGIS's schema from the extension record, so it still
# refuses a schema that is not PostGIS's even when the owner has planted the
# name it once trusted, postgis_lib_version, in an earlier schema.
if admits postgis_raster; then
  db=shadow_raster_schema
  super "CREATE DATABASE $db OWNER app"
  as app "$db" "CREATE SCHEMA p; CREATE SCHEMA r; CREATE EXTENSION postgis SCHEMA p"
  psql -X -q -v ON_ERROR_STOP=1 -U app -d "$db" -v shadow_schemas=r -v geom_schema=p -f "$scripts/owner-shadows.sql" >/dev/null
  refused app "$db" "CREATE EXTENSION postgis_raster SCHEMA r" "must be in the same schema as PostGIS"
  not_super "$db" "the owner's raster create into a schema that is not PostGIS's"
  super "DROP DATABASE $db"
  echo "owner_shadows_raster=PASS"
fi
echo "owner_shadows=PASS"

# Property 5, per extension: a database that uses one extension, its owner's
# complete logical export, and the same ordinary owner's restore into a new
# database. Never delete a fixture to make its restore pass.
export PGUSER=app BEX_POSTGRES_EXPORT_ROOT="$work/export"
seed() { # ext db: what a database using only this extension holds
  case "$1" in
    postgis) as app "$2" "CREATE EXTENSION postgis; CREATE TABLE places (id int, geom geometry(Point, 4326));
      INSERT INTO places SELECT g, ST_SetSRID(ST_MakePoint(g, g), 4326) FROM generate_series(1, 50) g;
      CREATE INDEX ON places USING gist (geom);
      INSERT INTO spatial_ref_sys (srid, auth_name, auth_srid, proj4text) VALUES (990001, 'bex', 990001, '+proj=longlat +datum=WGS84 +no_defs')" ;;
    postgis_raster) as app "$2" "CREATE EXTENSION postgis_raster CASCADE; CREATE TABLE rasters (r raster);
      INSERT INTO rasters VALUES (ST_MakeEmptyRaster(2, 3, 0, 0, 1))" ;;
    postgis_topology) as app "$2" "CREATE EXTENSION postgis_topology CASCADE; SELECT topology.CreateTopology('t1', 4326);
      CREATE TABLE parcels (id int); SELECT topology.AddTopoGeometryColumn('t1', 'public', 'parcels', 'topo', 'POLYGON')" ;;
    postgis_tiger_geocoder) as app "$2" "CREATE EXTENSION postgis_tiger_geocoder CASCADE" ;;
    pg_partman) as app "$2" "CREATE EXTENSION pg_partman;
      CREATE TABLE events (id bigint, at timestamptz NOT NULL) PARTITION BY RANGE (at);
      SELECT create_parent('public.events', 'at', '1 day');
      UPDATE part_config SET retention = '30 days' WHERE parent_table = 'public.events'" ;;
    pg_ivm) as app "$2" "CREATE EXTENSION pg_ivm; CREATE TABLE base (id int PRIMARY KEY, v int);
      INSERT INTO base VALUES (1, 10), (2, 20); SELECT pgivm.create_immv('base_sum', 'SELECT sum(v) AS s FROM base');
      INSERT INTO base VALUES (3, 30)" ;;
    pg_similarity) as app "$2" "CREATE EXTENSION pg_similarity; CREATE TABLE words (w text); INSERT INTO words VALUES ('kitten')" ;;
    pg_duckdb) as app "$2" "CREATE EXTENSION pg_duckdb; CREATE TABLE duck_values AS SELECT generate_series(1, 1000) AS v" ;;
    pg_repack) as app "$2" "CREATE EXTENSION pg_repack; CREATE TABLE repacked (id int PRIMARY KEY, v text);
      INSERT INTO repacked SELECT g, md5(g::text) FROM generate_series(1, 100) g" ;;
    timescaledb) as app "$2" "CREATE EXTENSION timescaledb; CREATE TABLE metrics (at timestamptz NOT NULL, v float8);
      SELECT create_hypertable('metrics', 'at'); INSERT INTO metrics VALUES (now(), 1), (now() - interval '9 days', 2)" ;;
    # Render's untrusted contrib modules: three hold the owner's objects (a
    # domain column, a trigger, an index); the rest come back as the extension.
    earthdistance) as app "$2" "CREATE EXTENSION cube; CREATE EXTENSION earthdistance;
      CREATE TABLE spots (id int, at earth); INSERT INTO spots VALUES (1, ll_to_earth(0, 0))" ;;
    moddatetime) as app "$2" "CREATE EXTENSION moddatetime; CREATE TABLE notes (id int PRIMARY KEY, modified timestamptz NOT NULL DEFAULT 'epoch');
      CREATE TRIGGER notes_modified BEFORE UPDATE ON notes FOR EACH ROW EXECUTE PROCEDURE moddatetime(modified); INSERT INTO notes VALUES (1)" ;;
    bloom) as app "$2" "CREATE EXTENSION bloom; CREATE TABLE bloomed (a int, b int);
      INSERT INTO bloomed SELECT g, g % 7 FROM generate_series(1, 1000) g; CREATE INDEX bloomed_ab ON bloomed USING bloom (a, b)" ;;
    vector) as app "$2" "CREATE EXTENSION vector; $vector_items" ;;
    # The owner replaces CloudNativePG's with its own, by Render's command.
    pg_stat_statements) as app "$2" "DROP EXTENSION pg_stat_statements; CREATE EXTENSION pg_stat_statements;" ;;
    adminpack | amcheck | autoinc | dblink | dict_xsyn | file_fdw | insert_username | intagg | old_snapshot | pageinspect | \
      pg_buffercache | pg_freespacemap | pg_prewarm | pg_surgery | pg_visibility | pgaudit | pgrowlocks | pgstattuple | refint | sslinfo | xml2)
      as app "$2" "CREATE EXTENSION $1" ;;
    *) echo "no property 5 fixture for ${1}" >&2; return 1 ;;
  esac
}
restored() { # ext db: the restore gave the data back, and it still works
  case "$1" in
    postgis) [ "$(as app "$2" "SELECT count(*) FROM places WHERE ST_DWithin(geom, ST_SetSRID(ST_MakePoint(10, 10), 4326), 1.5)")" = 3 ] &&
      [ "$(as app "$2" "SELECT count(*) FROM spatial_ref_sys WHERE srid = 990001")" = 1 ] ;;
    postgis_raster) [ "$(as app "$2" "SELECT ST_Width(r) FROM rasters")" = 2 ] ;;
    postgis_topology) [ "$(as app "$2" "SELECT count(*) FROM topology.layer l JOIN topology.topology t ON t.id = l.topology_id WHERE t.name = 't1' AND l.table_name = 'parcels'")" = 1 ] ;;
    postgis_tiger_geocoder) [ "$(as app "$2" "SET search_path = public, tiger; SELECT address || ' ' || streetname || ' ' || streettypeabbrev FROM tiger.normalize_address('123 Main Street, Boston, MA 02110')")" = "123 Main St" ] ;;
    pg_partman) [ "$(as app "$2" "SELECT retention FROM part_config WHERE parent_table = 'public.events'")" = "30 days" ] &&
      as app "$2" "CALL run_maintenance_proc()" &&
      [ "$(as app "$2" "SELECT count(*) > 1 FROM pg_inherits WHERE inhparent = 'events'::regclass")" = t ] ;;
    pg_ivm) [ "$(as app "$2" "SELECT s FROM base_sum")" = 60 ] && as app "$2" "INSERT INTO base VALUES (4, 40)" &&
      [ "$(as app "$2" "SELECT s FROM base_sum")" = 100 ] ;;
    pg_similarity) [ "$(as app "$2" "SELECT round(lev(w, 'sitting')::numeric, 2) FROM words")" = 0.57 ] ;;
    pg_duckdb) [ "$(as app "$2" "SET duckdb.force_execution = true; SELECT sum(v) FROM duck_values")" = 500500 ] ;;
    pg_repack) [ "$(as app "$2" "SELECT count(*) FROM repacked")" = 100 ] &&
      [ "$(as app "$2" "SELECT has_schema_privilege('repack', 'CREATE')")" = t ] ;;
    timescaledb) [ "$(as app "$2" "SELECT count(*) FROM metrics")" = 2 ] && as app "$2" "INSERT INTO metrics VALUES (now(), 3)" &&
      [ "$(as app "$2" "SELECT sum(v) FROM metrics")" = 6 ] ;;
    earthdistance) [ "$(as app "$2" "SELECT round(earth_distance(at, ll_to_earth(0, 1))) FROM spots")" = 111320 ] ;;
    moddatetime) as app "$2" "UPDATE notes SET id = id" && [ "$(as app "$2" "SELECT modified > 'epoch' FROM notes")" = t ] ;;
    bloom) [ "$(as app "$2" "SELECT amname FROM pg_class JOIN pg_am ON pg_am.oid = relam WHERE relname = 'bloomed_ab'")" = bloom ] &&
      [ "$(as app "$2" "SET enable_seqscan = off; SELECT count(*) FROM bloomed WHERE a = 7 AND b = 0")" = 1 ] ;;
    vector) [ "$(as app "$2" "SELECT amname FROM pg_class JOIN pg_am ON pg_am.oid = relam WHERE relname = 'items_embedding'")" = hnsw ] &&
      [ "$(as app "$2" "$nearest")" = 3 ] ;;
    pg_stat_statements) [ "$(as app "$2" "SELECT count(*) > 0 FROM pg_stat_statements")" = t ] ;;
  esac
}
# The same export restored by the same owner through the image's restore
# consumer, bex-postgres-restore (one transaction with the IMMV sidecar), must
# give the data back too. It refuses a TimescaleDB archive before connecting.
consumer_restore() { # ext dump
  [ "$1" = timescaledb ] && return
  super "CREATE DATABASE \"con_$1\" OWNER app" &&
    PGDATABASE="con_$1" bex-postgres-restore "$2/src_$1" &&
    [ "$(as app "con_$1" "SELECT count(*) FROM pg_extension WHERE extname = '$1'")" = 1 ] &&
    restored "$1" "con_$1"
}
owner_restore() { # ext
  local dump="$BEX_POSTGRES_EXPORT_ROOT/owner-$1"
  super "CREATE DATABASE \"src_$1\" OWNER app; CREATE DATABASE \"dst_$1\" OWNER app" &&
    seed "$1" "src_$1" >/dev/null &&
    PGDATABASE="src_$1" EXPORT_DIRECTORY="owner-$1" EXPORT_FILENAME="owner-$1.tar.gz" bex-postgres-export &&
    { [ "$1" != timescaledb ] || as app "dst_$1" 'CREATE EXTENSION timescaledb; SELECT timescaledb_pre_restore()' >/dev/null; } &&
    pg_restore -U app -d "dst_$1" --no-owner --no-privileges --exit-on-error "$dump/src_$1" &&
    { [ "$1" != timescaledb ] || as app "dst_$1" 'SELECT timescaledb_post_restore()' >/dev/null; } &&
    psql -X -q -v ON_ERROR_STOP=1 -U app -d "dst_$1" -f "$dump/pg_ivm_restore.sql" >/dev/null &&
    [ "$(as app "dst_$1" "SELECT count(*) FROM pg_extension WHERE extname = '$1'")" = 1 ] &&
    restored "$1" "dst_$1" &&
    consumer_restore "$1" "$dump" &&
    [ "$(as app "dst_$1" "SELECT rolsuper FROM pg_roles WHERE rolname = current_user")" = f ]
}
passed=""
for ext in ${carried//,/ }; do
  if owner_restore "$ext" >"$work/owner-restore-$ext.log" 2>&1; then
    passed="$passed,$ext"
    echo "owner_restore_${ext}=PASS"
  else
    echo "owner_restore_${ext}=FAIL"
    sed 's/^/  /' "$work/owner-restore-$ext.log"
  fi
  sample_memory
done

# An export's sidecar comes from the real pg_ivm alone, whatever an owner's own
# schemas hold, and the restore reads it as SQL only: a psql command in it, or
# another key's \unrestrict, fails the restore and leaves the target empty.
if has pg_ivm; then
  super "CREATE DATABASE src_names OWNER app; CREATE DATABASE con_names OWNER app"
  as app src_names "CREATE TABLE kept (v int); INSERT INTO kept VALUES (7);
    CREATE SCHEMA own; CREATE TABLE own.pg_extension (extname name); INSERT INTO own.pg_extension VALUES ('pg_ivm');
    CREATE SCHEMA pgivm; CREATE FUNCTION pgivm.get_restore_immv_commands() RETURNS SETOF text LANGUAGE sql
      AS \$\$ SELECT '\! touch $work/sidecar-ran' \$\$;
    ALTER ROLE app IN DATABASE src_names SET search_path = own, pg_catalog, public" >/dev/null
  PGDATABASE=src_names EXPORT_DIRECTORY=names EXPORT_FILENAME=names.tar.gz bex-postgres-export ||
    fail "the export of a database with the owner's own pg_extension and pgivm failed"
  [ ! -s "$BEX_POSTGRES_EXPORT_ROOT/names/pg_ivm_restore.sql" ] || fail "an export without pg_ivm has restore commands"
  PGDATABASE=con_names bex-postgres-restore "$BEX_POSTGRES_EXPORT_ROOT/names/src_names" >/dev/null ||
    fail "the restore of a database without pg_ivm failed"
  [ "$(as app con_names "SELECT v FROM kept")" = 7 ] || fail "the restore of a database without pg_ivm lost its data"

  cp -a "$BEX_POSTGRES_EXPORT_ROOT/owner-pg_ivm" "$work/sql-only"
  super "CREATE DATABASE con_sql_only OWNER app"
  for first in '' '\unrestrict another_key'; do
    printf '%s\n\\! touch %s\n' "$first" "$work/sidecar-ran" >"$work/sql-only/pg_ivm_restore.sql"
    ! PGDATABASE=con_sql_only bex-postgres-restore "$work/sql-only/src_pg_ivm" >"$work/sql-only.log" 2>&1 ||
      fail "the restore accepted a psql command in the sidecar"
    grep -Eq 'backslash commands are restricted|wrong key' "$work/sql-only.log" ||
      { cat "$work/sql-only.log" >&2; fail "the sidecar was refused for another reason"; }
    [ "$(as app con_sql_only "SELECT count(*) FROM pg_class WHERE relname = 'base'")" = 0 ] ||
      fail "a refused sidecar left the dump in the target"
  done
  [ ! -e "$work/sidecar-ran" ] || fail "a psql command in a sidecar ran"
  echo "export_sidecar_sql_only=PASS"
fi

# The platform's recovery of the combined database (every extension at once,
# the coherent export the operator's Jobs take) is separate evidence: a
# stronger actor, never a substitute for an extension's owner verdict above.
export PGDATABASE=appdb EXPORT_DIRECTORY=operand EXPORT_FILENAME=appdb.dir.tar.gz
bex-postgres-export
archive="$BEX_POSTGRES_EXPORT_ROOT/$EXPORT_DIRECTORY/$PGDATABASE"
test -s "$BEX_POSTGRES_EXPORT_ROOT/$EXPORT_DIRECTORY/pg_ivm_restore.sql"
super "CREATE DATABASE restored OWNER app;"
has timescaledb && super "CREATE EXTENSION timescaledb; SELECT timescaledb_pre_restore()" restored >/dev/null
pg_restore -U postgres -d restored --exit-on-error "$archive" || fail "pg_restore failed"
has timescaledb && super "SELECT timescaledb_post_restore()" restored >/dev/null
psql -X -q -v ON_ERROR_STOP=1 -U app -d restored \
  -f "$BEX_POSTGRES_EXPORT_ROOT/$EXPORT_DIRECTORY/pg_ivm_restore.sql" >/dev/null
for ext in ${carried//,/ }; do
  [ "$(as app restored "SELECT count(*) FROM pg_extension WHERE extname = '${ext}'")" = 1 ] ||
    fail "restore lost extension ${ext}"
done
# appdb holds the same PostGIS, IMMV and hypertable fixtures as their seeds.
for ext in postgis pg_ivm timescaledb; do
  ! has "$ext" || restored "$ext" restored || fail "the platform restore did not give ${ext}'s data back working"
done
[ "$(as app restored "SELECT rolsuper, current_setting('is_superuser') FROM pg_roles WHERE rolname = current_user")" = 'f|off' ] || fail 'restore elevated the owner'
# Top Queries reads every statement the server recorded, on every major, so
# the texts still read after all the extensions' work: their owner restores
# and the platform restore. The drop below takes pg_stat_statements out of
# appdb, so this is the last place to read them.
statement_texts_read "every extension's owner restore and the platform restore"
sample_memory
if [ -r /sys/fs/cgroup/memory.peak ]; then echo "cgroup_memory_peak_bytes=$(cat /sys/fs/cgroup/memory.peak)"; fi
echo "cgroup_memory_anon_max_sampled_bytes=${anon_max}"

# The owner can drop what it created.
for ext in ${carried//,/ }; do as app appdb "DROP EXTENSION IF EXISTS ${ext} CASCADE" >/dev/null; done

# The allowlist is exactly the passed set: an admitted extension that failed
# would reach production without property 5, and a passing one left out would
# be a parity gap nobody sees.
for ext in ${carried//,/ }; do
  if listed "${passed#,}" "$ext"; then
    admits "$ext" || fail "${ext} passed its owner restore on PG${major}; admit it in matrix.json and pgExtensionAllowlist"
  else
    ! admits "$ext" || fail "admitted ${ext} failed its owner restore on PG${major}"
  fi
done
echo "PASS PG${major}: admitted ${admitted}; carried ${carried}"

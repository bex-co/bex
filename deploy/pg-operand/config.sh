#!/bin/sh
# The real SQL gate's operand settings. Go's drift test executes this script
# and compares them with the actual Free-plan operator projection.
set -eu
major=$1
allowlist=$2
owner=$3
memory_mb=$4
case "$major" in 13|14|15|16|17|18|19) ;; *) exit 2 ;; esac
case "$memory_mb" in ''|*[!0-9]*) exit 2 ;; esac
case "$owner" in ''|*[!a-zA-Z0-9_-]*) exit 2 ;; esac
buffers=$((memory_mb / 4))
if test "$buffers" -lt 16; then buffers=16; fi
# pg_duckdb is carried on 16 and later, as Render offers it. The 19 image
# carries no TimescaleDB (PGDG builds none for it yet), and a server does not
# start with a preload it cannot find.
duckdb=0
if test "$major" -ge 16; then duckdb=1; fi
preloads=pg_stat_statements
if test "$major" -le 18; then preloads=$preloads,timescaledb; fi
preloads=$preloads,pg_ivm
if test "$duckdb" = 1; then preloads=$preloads,pg_duckdb; fi
preloads=$preloads,pgaudit
cat <<EOF
shared_buffers = '${buffers}MB'
shared_preload_libraries = '$preloads'
local_preload_libraries = 'pgextwlist'
extwlist.extensions = '$allowlist'
extwlist.restrict_to_database_owner = 'on'
extwlist.custom_path = '/usr/share/bex/extwlist'
EOF
if test "$major" -le 18; then
  cat <<EOF
timescaledb.license = 'apache'
timescaledb.telemetry_level = 'off'
EOF
fi
# PostgreSQL 13 has no output_plugin_libraries; 14+ refuse wal2json without it.
if test "$major" -ge 14; then echo "output_plugin_libraries = 'pgoutput,test_decoding,wal2json'"; fi
# The WAL compresses with lz4 from 15, as Render's does (database_wal.go
# walCompressionParameters); 13 and 14 know only on and off, and keep off.
if test "$major" -ge 15; then echo "wal_compression = 'lz4'"; fi
if test "$duckdb" = 1; then
  memory=$((memory_mb / 8))
  if test "$memory" -lt 1; then memory=1; fi
  cat <<EOF
duckdb.postgres_role = '$owner'
duckdb.max_memory = '$memory'
duckdb.threads = '1'
duckdb.enable_external_access = 'false'
duckdb.autoinstall_known_extensions = 'false'
duckdb.autoload_known_extensions = 'false'
EOF
fi

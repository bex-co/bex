# bex managed-Postgres operand image (ADR092 D1, w8/m92 t008).
#
# A reviewed CloudNativePG "system" operand plus the extensions Render
# documents (https://render.com/docs/postgresql-extensions) that its base does
# not carry, on exactly the majors where Render offers each: the six of ADR092
# D1, pg_repack on 16+ and the wal2json output plugin. pgextwlist is the closed
# allowlist that lets a database owner CREATE EXTENSION them (ADR092 D3).
# Nothing is preinstalled into any database: activation stays per database, by
# the owner.
#
# The base is CNPG's bookworm system image of the same major and patch. The
# bullseye images bex pinned before carry no PGDG archive for PostGIS on 18 or
# TimescaleDB on 13, so the extension majors could not be supplied there.
#
# This recipe publishes; it never pins. The operator adopts a published digest
# in lego/operator/internal/controller/database_exports.go by a reviewed
# commit (ADR060 D7), because changing it restarts every managed cluster of
# that major once (ADR092 D4).
ARG BASE_IMAGE
# pg_duckdb has no PGDG package. Its upstream image is PGDG-on-bookworm, the
# same distribution and server packages as the base, so its shared objects
# are copied as built. Majors below 16 pass the base image here and copy
# nothing.
ARG DUCKDB_IMAGE=${BASE_IMAGE}

FROM ${DUCKDB_IMAGE} AS duckdb
ARG PG_MAJOR
USER root
RUN --mount=type=bind,source=pg_duckdb-qualify.pl,target=/mnt/pg_duckdb-qualify.pl \
  set -eu; mkdir -p /out; \
  lib="/usr/lib/postgresql/${PG_MAJOR}/lib"; share="/usr/share/postgresql/${PG_MAJOR}/extension"; \
  if [ -e "$lib/pg_duckdb.so" ]; then \
    mkdir -p "/out$lib" "/out$share"; \
    cp -a "$lib/pg_duckdb.so" "$lib"/libduckdb*.so* "/out$lib/"; \
    cp -a "$share"/pg_duckdb* "/out$share/"; \
    # pg_duckdb--1.0.0.sql issues three non-LOCAL search_path statements (lines
    # 16, 79 and 187), promoting execute_extension_script()'s GUC_SAVE entry to
    # GUC_SET; its later SET LOCAL search_path = pg_catalog, pg_temp inside the
    # UTF-8 check DO block then turns it into GUC_SET_LOCAL, leaking
    # pg_catalog, pg_temp into the rest of the caller's transaction while
    # RESET search_path clobbers custom session search_paths after COMMIT
    # (w3/m808). Rewriting all three to SET LOCAL keeps the entry in GUC_SAVE
    # so PostgreSQL restores the caller's exact search_path on exit.
    sql="/out$share/pg_duckdb--1.0.0.sql"; \
    grep -Fxq 'SET search_path = pg_catalog, pg_temp;' "$sql"; \
    grep -Fxq 'SET search_path TO duckdb, pg_catalog, pg_temp;' "$sql"; \
    grep -Fxq 'RESET search_path;' "$sql"; \
    sed -i \
      -e 's/^SET search_path = pg_catalog, pg_temp;$/SET LOCAL search_path = pg_catalog, pg_temp;/' \
      -e 's/^SET search_path TO duckdb, pg_catalog, pg_temp;$/SET LOCAL search_path TO duckdb, pg_catalog, pg_temp;/' \
      -e 's/^RESET search_path;$/SET LOCAL search_path = @extschema@, pg_temp;/' \
      "$sql"; \
    grep -Fxq 'SET LOCAL search_path = pg_catalog, pg_temp;' "$sql"; \
    grep -Fxq 'SET LOCAL search_path TO duckdb, pg_catalog, pg_temp;' "$sql"; \
    grep -Fxq 'SET LOCAL search_path = @extschema@, pg_temp;' "$sql"; \
    if grep -niE '^[[:space:]]*(SET[[:space:]]+(SESSION[[:space:]]+)?search_path|RESET[[:space:]]+search_path)[^;]*;' "/out$share"/pg_duckdb*.sql; then \
      echo "non-LOCAL search_path statement remains in pg_duckdb SQL" >&2; exit 1; \
    fi; \
    # pg_duckdb's Makefile links libduckdb.so through an absolute RUNPATH,
    # /usr/lib/postgresql/<major>/lib/. CloudNativePG's major-upgrade Job
    # copies this pkglibdir with cp -a to /controller/old/<same path>
    # (instance upgrade prepare) and starts that copy on the target's image,
    # where the absolute path does not exist, so the old server could not
    # load pg_duckdb and every upgrade from 16 or 17 failed (w3/m702).
    # $ORIGIN finds libduckdb.so beside pg_duckdb.so wherever it is copied.
    apt-get update; apt-get install -y --no-install-recommends patchelf; \
    patchelf --set-rpath '$ORIGIN' "/out$lib/pg_duckdb.so"; \
    test "$(patchelf --print-rpath "/out$lib/pg_duckdb.so")" = '$ORIGIN'; \
    # Its two lookups that run with the session's search_path name pg_catalog.
    perl /mnt/pg_duckdb-qualify.pl "/out$lib/pg_duckdb.so"; \
    # Upstream leaves these owned by postgres; the server must not be able to
    # rewrite its own code.
    chown -R root:root /out; chmod -R go-w /out; \
  fi

# pg_ivm 1.17 (the commit its tag names) with patches/, which PGDG's package does
# not carry. The server headers are the base server's own version: that package
# is unpacked instead of installed, because its dependencies bring LLVM, which
# a build without JIT bitcode does not use.
FROM ${BASE_IMAGE} AS pg_ivm
ARG PG_MAJOR
USER root
ADD --checksum=sha256:6d45a1467ad4a44a387953bfd691633f3d325779734f21ce3da8c2ff5982efc2 https://github.com/sraoss/pg_ivm/archive/678c37861080aa221b859cefaca98725646dbf7c.tar.gz /tmp/pg_ivm.tar.gz
COPY patches/ /tmp/patches/
RUN set -eu; \
  export DEBIAN_FRONTEND=noninteractive; \
  # PGDG's archive repository keeps the version once the main one moves on.
  printf '%s\n' 'Types: deb' 'URIs: https://apt-archive.postgresql.org/pub/repos/apt' 'Suites: bookworm-pgdg-archive' \
    'Components: main' 'Signed-By: /usr/share/postgresql-common/pgdg/apt.postgresql.org.gpg' \
    > /etc/apt/sources.list.d/pgdg-archive.sources; \
  apt-get update; \
  apt-get install -y --no-install-recommends gcc libc6-dev make patch; \
  cd /tmp; \
  apt-get download "postgresql-server-dev-${PG_MAJOR}=$(dpkg-query -W -f='${Version}' "postgresql-${PG_MAJOR}")"; \
  dpkg-deb -x postgresql-server-dev-*.deb /; \
  mkdir src; tar -xzf pg_ivm.tar.gz -C src --strip-components=1; cd src; \
  for p in /tmp/patches/pg_ivm-*.patch; do patch -p1 --fuzz=0 < "$p"; done; \
  make="make with_llvm=no PG_CONFIG=/usr/lib/postgresql/${PG_MAJOR}/bin/pg_config"; \
  $make -j4; $make install DESTDIR=/out; \
  strip --strip-unneeded "/out/usr/lib/postgresql/${PG_MAJOR}/lib/pg_ivm.so"; \
  ext="/out/usr/share/postgresql/${PG_MAJOR}/extension"; \
  grep -Fxq "default_version = '1.17'" "$ext/pg_ivm.control"; \
  # Without its base script, versions 1.0 to 1.9 cannot be created: 1.0 to 1.2
  # leave an event trigger that later versions drop. Their update scripts stay,
  # for a database that already holds one.
  rm "$ext/pg_ivm--1.0.sql"; \
  chown -R root:root /out; chmod -R go-w /out

FROM ${BASE_IMAGE}
ARG PG_MAJOR
# Space-separated PGDG package suffixes for this major (postgresql-<major>-<x>),
# chosen by matrix.json from ADR092 D1's table.
ARG PGDG_PACKAGES
# Exact packages from Timescale's own repository, for majors PGDG does not
# build TimescaleDB for (13: its last PG13 line, 2.15). They also carry the
# Timescale-licensed (TSL) module, which is deleted below so the Apache-only
# guarantee is structural, not just timescaledb.license.
ARG TIMESCALE_PACKAGES=
USER root
RUN --mount=type=bind,source=postgis-srs-chunks.awk,target=/mnt/postgis-srs-chunks.awk \
  --mount=type=bind,source=postgis-qualify.pl,target=/mnt/postgis-qualify.pl \
  --mount=type=bind,source=postgis-qualify.pin,target=/mnt/postgis-qualify.pin \
  set -eu; \
  export DEBIAN_FRONTEND=noninteractive; \
  dpkg-query -W -f='${binary:Package}=${Version}\n' "postgresql-${PG_MAJOR}" "postgresql-client-${PG_MAJOR}" libpq5 | sort > /tmp/pg-base-versions; \
  cat /tmp/pg-base-versions; \
  # Hold the server so an extension dependency can never move the patch the
  # base image was reviewed at.
  apt-mark hold "postgresql-${PG_MAJOR}" "postgresql-client-${PG_MAJOR}" libpq5 >/dev/null; \
  # A version matrix.json pins (PostGIS 3.6.4 on 14 and 15) leaves PGDG's
  # main repository once newer ones land there; PGDG's archive repository
  # keeps every version it published, signed with the same key.
  archive=/etc/apt/sources.list.d/pgdg-archive.sources; \
  case "${PGDG_PACKAGES}" in *=*) \
    printf '%s\n' 'Types: deb' 'URIs: https://apt-archive.postgresql.org/pub/repos/apt' 'Suites: bookworm-pgdg-archive' \
      'Components: main' 'Signed-By: /usr/share/postgresql-common/pgdg/apt.postgresql.org.gpg' > "$archive" ;; \
  esac; \
  apt-get update; \
  pkgs=""; for p in ${PGDG_PACKAGES}; do pkgs="$pkgs postgresql-${PG_MAJOR}-$p"; done; \
  if [ -n "${TIMESCALE_PACKAGES}" ]; then \
    apt-get install -y --no-install-recommends ca-certificates curl gnupg; \
    curl -fsSL https://packagecloud.io/timescale/timescaledb/gpgkey -o /tmp/timescale.key; \
    # SHA-256 of Timescale's packagecloud signing key, fetched 2026-10-31.
    echo "eb53bd3dc31e06fbf1ed769139f12b1fffaf1958a96c9b4f9727c19aada83321  /tmp/timescale.key" | sha256sum -c -; \
    gpg --dearmor -o /usr/share/keyrings/timescale.gpg /tmp/timescale.key; \
    echo "deb [signed-by=/usr/share/keyrings/timescale.gpg] https://packagecloud.io/timescale/timescaledb/debian/ bookworm main" \
      > /etc/apt/sources.list.d/timescale.list; \
    apt-get update; \
    pkgs="$pkgs ${TIMESCALE_PACKAGES}"; \
  fi; \
  apt-get install -y --no-install-recommends $pkgs; \
  rm -f "$archive"; \
  if [ -n "${TIMESCALE_PACKAGES}" ]; then \
    rm -f "/usr/lib/postgresql/${PG_MAJOR}/lib"/timescaledb-tsl-*.so /etc/apt/sources.list.d/timescale.list; \
    apt-get purge -y --auto-remove curl gnupg; \
  fi; \
  dpkg-query -W -f='${binary:Package}=${Version}\n' "postgresql-${PG_MAJOR}" "postgresql-client-${PG_MAJOR}" libpq5 | sort > /tmp/pg-after-versions; \
  cmp /tmp/pg-base-versions /tmp/pg-after-versions; \
  cat /tmp/pg-after-versions; \
  if ls "/usr/lib/postgresql/${PG_MAJOR}/lib"/timescaledb-tsl-*.so >/dev/null 2>&1; then \
    echo "TimescaleDB TSL module present" >&2; exit 1; \
  fi; \
  # TimescaleDB's control file is marked trusted, which lets any database
  # owner create it whatever extwlist.extensions says. bex admits an extension
  # only once its own ADR092 D3 gate passes, so the flag goes and the
  # allowlist governs TimescaleDB like every other extension the image
  # carries; admitting it later stays a reload.
  control="/usr/share/postgresql/${PG_MAJOR}/extension/timescaledb.control"; \
  if [ -e "$control" ]; then \
    sed -i -E '/^[[:space:]]*trusted[[:space:]]*=/d' "$control"; \
    if grep -Eq '^[[:space:]]*trusted' "$control"; then echo "TimescaleDB is still trusted" >&2; exit 1; fi; \
  fi; \
  # Some of the PostGIS family's scripts run as the bootstrap superuser
  # (ADR092 D3) and reach a pg_catalog operator or function by an unqualified
  # name; postgis-qualify.pl rewrites those to name pg_catalog, against the
  # pinned package versions and script hashes, so a PostGIS change re-derives
  # it (check.sh's owner_lures gate proves none is left). Runs before the
  # chunking below, on the scripts exactly as the pin hashes them.
  perl /mnt/postgis-qualify.pl /mnt/postgis-qualify.pin "${PG_MAJOR}" "/usr/share/postgresql/${PG_MAJOR}/extension"; \
  # PostGIS loads spatial_ref_sys's 8,500 rows in one 7.2 MB INSERT of its
  # install, upgrade and unpackaged scripts, so CREATE EXTENSION postgis peaked
  # at about 110 MB of backend memory, more than a 256 MiB Free plan can always
  # spare: the gate's platform restore was OOM-killed there (w6/331).
  # postgis-srs-chunks.awk splits it into 500-row INSERTs of the same rows
  # (about 68 MB) and refuses a layout it does not know.
  rewritten=0; \
  for script in $(grep -l '^INSERT INTO "spatial_ref_sys"' "/usr/share/postgresql/${PG_MAJOR}/extension"/postgis--*.sql); do \
    if [ -L "$script" ]; then continue; fi; \
    awk -f /mnt/postgis-srs-chunks.awk "$script" > /tmp/postgis-chunked.sql; \
    test "$(grep -c '^(' "$script")" = "$(grep -c '^(' /tmp/postgis-chunked.sql)"; \
    cat /tmp/postgis-chunked.sql > "$script"; \
    rewritten=$((rewritten + 1)); \
  done; \
  rm -f /tmp/postgis-chunked.sql; \
  test "$rewritten" -gt 0; \
  # pgextwlist loads through local_preload_libraries, which only reads
  # $libdir/plugins.
  test -e "/usr/lib/postgresql/${PG_MAJOR}/lib/plugins/pgextwlist.so"; \
  # The operator preloads pgaudit, which CNPG's system base already carries;
  # a base without it would leave every cluster unable to start.
  test -e "/usr/lib/postgresql/${PG_MAJOR}/lib/pgaudit.so"; \
  test -e "/usr/lib/postgresql/${PG_MAJOR}/lib/wal2json.so"; \
  ldd "/usr/lib/postgresql/${PG_MAJOR}/lib"/*.so | { ! grep 'not found'; }; \
  apt-get clean; \
  rm -rf /var/lib/apt/lists/* /var/cache/apt/archives/*.deb /var/log/apt /var/log/dpkg.log /tmp/*

COPY --from=duckdb /out/ /
COPY --from=pg_ivm /out/ /
# Every script the image carries, the rewritten ones included, keeps to the
# search_path PostgreSQL gives it.
RUN --mount=type=bind,source=search-path-audit.pl,target=/mnt/search-path-audit.pl \
  perl /mnt/search-path-audit.pl "/usr/share/postgresql/${PG_MAJOR}/extension"
# A relocated copy of the pkglibdir, as CloudNativePG's major-upgrade Job
# makes it, resolves nothing from the original: every library the image
# ships there is found beside the copy (w3/m702). The ldd above cannot see
# this, because the original path exists here. check.sh starts such a copy.
RUN set -eu; lib="/usr/lib/postgresql/${PG_MAJOR}/lib"; old="/tmp/old$lib"; \
  mkdir -p "$old"; cp -a "$lib/." "$old/"; \
  deps="$(find "$old" -type f -name '*.so*' -exec ldd {} + 2>/dev/null || true)"; \
  [ -n "$deps" ]; \
  if printf '%s\n' "$deps" | grep -F "=> $lib/"; then \
    echo "a relocated library resolves from $lib" >&2; exit 1; \
  fi; \
  if [ -e "$lib/pg_duckdb.so" ]; then \
    ldd "$old/pg_duckdb.so" | grep -F "libduckdb.so => $old/libduckdb.so"; \
  fi; \
  rm -rf /tmp/old
# pgextwlist's custom scripts (extwlist.custom_path): the grants that let the
# owner use what a whitelisted extension created as superuser.
COPY extwlist/ /usr/share/bex/extwlist/
COPY export.sh /usr/local/bin/bex-postgres-export
COPY dump-snapshot.sh /usr/local/bin/bex-postgres-dump-snapshot
COPY restore.sh /usr/local/bin/bex-postgres-restore
RUN chmod 755 /usr/local/bin/bex-postgres-export /usr/local/bin/bex-postgres-dump-snapshot /usr/local/bin/bex-postgres-restore

USER 26

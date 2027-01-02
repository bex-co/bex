#!/usr/bin/env bash
# backend-test-deps.sh — the backend suite's real dependencies, locally.
#
# Runs the Postgres 17, OpenFGA (seeded with the bex store and authz model),
# OpenBao, Loki and Prometheus that .github/workflows/backend-test.yml runs —
# the very digests, read from that workflow so the two cannot drift, and
# Prometheus's 3.13.5 — so `go test ./...`
# in lego/backend runs the integration tests instead of skipping them (w5/m112).
# Containers are named per checkout and Docker picks their host ports, so they
# never collide with a dev-N stack or with another worktree's run. Every `up`
# starts them fresh, like CI's ephemeral ones: the suite assumes an empty
# database (one run retires a webhook replay epoch that the next run's
# registration of it then refuses), so run `up` and the `eval` again before
# each suite run — `up` also gets new ports.
#
#   bash scripts/backend-test-deps.sh up     # start fresh, wait, seed
#   bash scripts/backend-test-deps.sh up --check-space  # full-suite disk preflight
#   bash scripts/backend-test-deps.sh env    # print the exports for the tests
#   bash scripts/backend-test-deps.sh down   # remove the containers
#   bash scripts/backend-test-deps.sh gc [--dry-run]    # reap dead labeled stacks
#
#   bash scripts/backend-test-deps.sh up && eval "$(bash scripts/backend-test-deps.sh env)"
#   (cd lego/backend && GOWORK=off BEX_TEST_REQUIRE_DEPS=1 go test -p 4 -exec "$BEX_TEST_DB_EXEC" ./...)
#
# Packages run side by side, each test binary on a database of its own: `up`
# builds testdb (lego/backend/internal/testenv/cmd/testdb) and a migrated
# template database, and BEX_TEST_DB_EXEC, as go test's -exec, clones the
# template for each binary (w22/m1209). Without -exec, use -p 1: the packages
# would share one database, and some reset it. BEX_TEST_DB_PARTS="api=4" also
# splits a long package over that many processes, as the ship gate does.
set -euo pipefail

# The promtool shim and the suite's rule-file tempdirs are bind-mounted into a
# container, and the Docker VM behind macOS (colima, Docker Desktop) shares only
# $HOME, not the default /var/folders TMPDIR: the probe below then fails, and so
# does any test that checks a rule file. Use a directory under $HOME there, unless
# the caller already chose one, and hand it to the tests through `env` (w21/061).
# Linux runs Docker on the host and keeps its TMPDIR.
if [ "$(uname -s)" = Darwin ]; then
  case "${TMPDIR:-}" in
    "$HOME"/*) ;;
    *) TMPDIR="$HOME/.cache/bex-tmp" ;;
  esac
  export TMPDIR
  mkdir -p "$TMPDIR"
fi

root=$(cd "$(dirname "$0")/.." && pwd)
# Pulls ask no credential store: on a Mac that opens a password dialog.
# shellcheck source=scripts/lib/helm-isolated.sh
. "$root/scripts/lib/helm-isolated.sh"
isolate_docker
# shellcheck source=scripts/lib/docker-pull.sh
. "$root/scripts/lib/docker-pull.sh"
workflow="$root/.github/workflows/backend-test.yml"
key=$(printf '%s' "$root" | shasum | cut -c1-8)
prefix="bex-test-$key"
own="${TMPDIR:-/tmp}/$prefix"
shim_dir="$own/bin"
owner_pid=${BEX_TEST_OWNER_PID:-$$}
bao_token=backend-test-only
# The Prometheus server, and promtool when the host has none: CI's 3.13.5 LTS
# line, digest-pinned.
promtool_image=prom/prometheus:v3.13.5@sha256:aafa9d694e6a883c02db516d9f6e5b84e14195f49a2a6456a4cca815edda72b9

pin() { # the first <pattern>@sha256 digest in backend-test.yml
  local image
  image=$(grep -oE "$1@sha256:[0-9a-f]{64}" "$workflow" | head -1)
  [ -n "$image" ] || {
    echo "backend-test-deps: no $1 pin in $workflow" >&2
    exit 1
  }
  printf '%s' "$image"
}

running() { [ "$(docker inspect -f '{{.State.Running}}' "$1" 2>/dev/null)" = true ]; }

db_uri() { # the server's postgres database, from which testdb clones the template
  printf 'postgres://postgres:pw@127.0.0.1:%s/postgres?sslmode=disable' "$(port "$prefix-postgres" 5432)"
}

start() { # name, image, docker run args (before the image)..., -- image args...
  local name=$1 image=$2
  shift 2
  ensure_image "$image"
  # -v: the Postgres and OpenBao images declare VOLUMEs, which would
  # otherwise outlive every fresh start.
  docker rm -f -v "$name" >/dev/null 2>&1 || true
  local opts=()
  while [ $# -gt 0 ] && [ "$1" != -- ]; do
    opts+=("$1")
    shift
  done
  [ $# -gt 0 ] && shift
  docker run -d --name "$name" \
    --label "bex.test-deps=1" \
    --label "bex.test-root=$root" \
    --label "bex.test-owner-pid=$owner_pid" \
    ${opts[@]+"${opts[@]}"} "$image" "$@" >/dev/null
}

port() { # the host port Docker mapped for <name>'s <container port>
  docker port "$1" "$2/tcp" | head -1 | sed 's/.*://'
}

wait_for() { # what, probe...
  local what=$1
  shift
  for _ in $(seq 1 90); do
    if "$@" >/dev/null 2>&1; then return 0; fi
    sleep 1
  done
  echo "backend-test-deps: $what did not become ready" >&2
  return 1
}

probe_postgres_disk_kib() {
  local report available
  # Check the anonymous PGDATA volume's filesystem from inside Docker. On
  # macOS the Docker VM can be out of space while the host has room.
  if ! report=$(docker run --rm --network none --entrypoint df "$1" -Pk /var/lib/postgresql/data); then
    echo "backend-test-deps: could not check Docker storage for Postgres" >&2
    return 1
  fi
  available=$(awk 'NR == 2 {print $4}' <<<"$report")
  if [[ ! $available =~ ^[0-9]+$ ]]; then
    echo "backend-test-deps: could not read available space on the Docker PGDATA volume" >&2
    return 1
  fi
  printf '%s' "$available"
}

check_postgres_disk() {
  # Allow for the suite's WAL and table growth as well as the remaining image
  # pulls and concurrent builds on the same disk. A run starting near 4 GiB
  # filled the VM during the agent-session integration tests.
  local available required_mib=6144 required_kib
  required_kib=$((required_mib * 1024))
  available=$(probe_postgres_disk_kib "$1") || return 1
  if [ "$available" -lt "$required_kib" ]; then
    echo "backend-test-deps: Docker PGDATA has $((available / 1024)) MiB free (< $required_mib MiB); running safe gc and re-checking once" >&2
    gc >&2 || true
    available=$(probe_postgres_disk_kib "$1") || return 1
  fi
  if [ "$available" -lt "$required_kib" ]; then
    local gocache
    gocache=$(go env GOCACHE 2>/dev/null || true)
    {
      echo "backend-test-deps: Docker PGDATA has $((available / 1024)) MiB free, needs $required_mib MiB for the backend suite"
      echo "backend-test-deps: inspect reclaimable local caches (dry-run by default):"
      echo "  bash scripts/local-cache-gc.sh"
      echo "  bash scripts/local-cache-gc.sh --apply"
      echo "  bash scripts/local-cache-gc.sh --apply --docker-prune"
      if [ -n "$gocache" ]; then
        echo "  go env GOCACHE -> $gocache (check with: du -sh \"$gocache\")"
      else
        echo "  go env GOCACHE (check Go build cache size)"
      fi
      echo "  docker system df"
    } >&2
    return 1
  fi
}

# fresh_own_dir — make $own anew, a directory only the caller can write. Only a
# real directory of the caller's is removed, and mkdir without -p fails on
# anything else there, a symlink included.
fresh_own_dir() {
  if own_dir "$own"; then rm -rf "$own"; fi
  mkdir -m 700 "$own" && mkdir "$shim_dir" || {
    echo "backend-test-deps: refusing $own: it is a symlink, is not owned by $(id -un) or cannot be made. Remove it, or set TMPDIR to a directory of your own" >&2
    return 1
  }
}

up() {
  local pg_image fga_image bao_image loki_image
  pg_image=${BEX_TEST_PG_IMAGE:-$(pin 'postgres:17')}
  fga_image=$(pin 'openfga/openfga:[^ @]+')
  bao_image=$(pin 'quay.io/openbao/openbao:[^ @]+')
  loki_image=$(pin 'grafana/loki:[^ @]+')
  if [ "${1:-}" = --check-space ]; then
    ensure_image "$pg_image" # the check runs in it
    check_postgres_disk "$pg_image"
  fi
  fresh_own_dir
  # wal_level=logical (w34/m541) and TLS on the image's own self-signed
  # certificate (w3/178), as in CI and on CloudNativePG. 400 connections: a
  # suite's parts each open pools of their own (BEX_TEST_DB_PARTS). No fsync:
  # the data goes with the container, and on a busy machine clones and commits
  # queued for the disk (w42-routine/044).
  start "$prefix-postgres" "$pg_image" -e POSTGRES_PASSWORD=pw -p 127.0.0.1::5432 -- -c wal_level=logical \
    -c max_connections=400 -c fsync=off -c full_page_writes=off \
    -c ssl=on -c ssl_cert_file=/etc/ssl/certs/ssl-cert-snakeoil.pem -c ssl_key_file=/etc/ssl/private/ssl-cert-snakeoil.key
  start "$prefix-openbao" "$bao_image" -e BAO_DEV_ROOT_TOKEN_ID=$bao_token -p 127.0.0.1::8200 \
    -- server -dev -dev-listen-address=0.0.0.0:8200
  start "$prefix-openfga" "$fga_image" -e OPENFGA_DATASTORE_ENGINE=memory -p 127.0.0.1::8080 -- run
  # One run of the suite leaves some 760 streams, which stay active for half an
  # hour: at the default limit of 5,000 the seventh run's pushes got a 429
  # (w6/442).
  start "$prefix-loki" "$loki_image" -p 127.0.0.1::3100 -- -config.file=/etc/loki/local-config.yaml \
    -ingester.max-global-streams-per-user=100000
  # The remote-write receiver takes the recorded request-log minutes
  # (w22/m1206), as production's does.
  start "$prefix-prometheus" "$promtool_image" -p 127.0.0.1::9090 -- --config.file=/etc/prometheus/prometheus.yml \
    --storage.tsdb.path=/prometheus --web.enable-remote-write-receiver

  # Built while the services warm up.
  (cd "$root/lego/backend" && GOWORK=off go build -o "$shim_dir/testdb" ./internal/testenv/cmd/testdb)

  # Over TCP: the image's init-time server listens only on its unix socket.
  wait_for postgres docker exec "$prefix-postgres" pg_isready -h 127.0.0.1 -U postgres
  BEX_TEST_DB_URI=$(db_uri) "$shim_dir/testdb" --template
  local fga bao loki prom
  fga="http://127.0.0.1:$(port "$prefix-openfga" 8080)"
  bao="http://127.0.0.1:$(port "$prefix-openbao" 8200)"
  loki="http://127.0.0.1:$(port "$prefix-loki" 3100)"
  prom="http://127.0.0.1:$(port "$prefix-prometheus" 9090)"
  wait_for openfga curl -sf "$fga/healthz"
  wait_for openbao curl -sf "$bao/v1/sys/health"
  wait_for loki curl -sf "$loki/ready"
  wait_for prometheus curl -sf "$prom/-/ready"
  local store_id
  store_id=$(curl -sf -X POST "$fga/stores" -H 'Content-Type: application/json' -d '{"name":"bex"}' | jq -r '.id')
  curl -sf -X POST "$fga/stores/$store_id/authorization-models" \
    -H 'Content-Type: application/json' -d @"$root/deploy/gitops/authz/model.json" >/dev/null

  if ! command -v promtool >/dev/null; then
    # promtool reads the file it is given and the rule files a test file
    # names, which a Go test may keep in another of its t.TempDir()s: mount
    # the file's directory, or all of TMPDIR when the file is under it. It
    # runs as the caller: the image's own user cannot read a test's 0700
    # tempdir (w32/007).
    cat >"$shim_dir/promtool" <<EOF
#!/bin/sh
last=""; for a in "\$@"; do last=\$a; done
dir=\$(dirname "\$last")
tmp=\${TMPDIR:-/tmp}; tmp=\${tmp%/}
case "\$dir" in "\$tmp"/*) dir=\$tmp ;; esac
export DOCKER_CONFIG='$DOCKER_CONFIG'
exec docker run --rm --user "\$(id -u):\$(id -g)" -v "\$dir:\$dir" --entrypoint promtool $promtool_image "\$@"
EOF
    chmod +x "$shim_dir/promtool"
    # Prove the shim reads a rule file the way the suite writes one.
    local probe
    # BSD mktemp -d ignores $TMPDIR; name the template so the probe lives where
    # the suite's own tempdirs do (a Docker VM that shares only $HOME, such as
    # colima, needs TMPDIR under $HOME).
    probe="$(mktemp -d "${TMPDIR:-/tmp}/promtool-probe.XXXXXX")"
    chmod 700 "$probe"
    printf 'groups:\n- name: probe\n  rules:\n  - record: probe:up\n    expr: up\n' >"$probe/rules.yml"
    if ! "$shim_dir/promtool" check rules "$probe/rules.yml" >/dev/null 2>&1; then
      rm -rf "$probe"
      echo "backend-test-deps: the Docker promtool shim cannot read a rule file in a 0700 directory" >&2
      exit 1
    fi
    rm -rf "$probe"
  fi
  echo "backend-test-deps: up; next: eval \"\$(bash scripts/backend-test-deps.sh env)\"" >&2
}

print_env() {
  running "$prefix-postgres" && running "$prefix-openfga" && running "$prefix-openbao" && running "$prefix-loki" &&
    running "$prefix-prometheus" || {
    echo "backend-test-deps: not up; run: bash scripts/backend-test-deps.sh up" >&2
    exit 1
  }
  own_dir "$own" || {
    echo "backend-test-deps: refusing $own: it is missing, a symlink or not owned by $(id -un); run: bash scripts/backend-test-deps.sh up" >&2
    exit 1
  }
  cat <<EOF
export BEX_TEST_DB_URI='$(db_uri)'
export BEX_TEST_DB_EXEC='$shim_dir/testdb'
export BEX_TEST_OPENFGA_URL='http://127.0.0.1:$(port "$prefix-openfga" 8080)'
export BEX_TEST_OPENBAO_KV_URL='http://127.0.0.1:$(port "$prefix-openbao" 8200)'
export BEX_TEST_OPENBAO_KV_TOKEN='$bao_token'
export BEX_TEST_LOKI_URL='http://127.0.0.1:$(port "$prefix-loki" 3100)'
export BEX_TEST_PROM_URL='http://127.0.0.1:$(port "$prefix-prometheus" 9090)'
EOF
  # The suite writes rule files into its tempdirs, and the shim mounts them.
  if [ "$(uname -s)" = Darwin ]; then
    echo "export TMPDIR='$TMPDIR'"
  fi
  if [ -x "$shim_dir/promtool" ] && ! command -v promtool >/dev/null; then
    echo "export PATH='$shim_dir':\"\$PATH\""
  fi
}

down() {
  docker rm -f -v "$prefix-postgres" "$prefix-openfga" "$prefix-openbao" "$prefix-loki" "$prefix-prometheus" >/dev/null 2>&1 || true
  rm -rf "$own"
}

gc_summary() { # dry_run count kept
  if [ "$1" = 1 ]; then
    echo "backend-test-deps gc (dry-run): would remove $2 container(s) ($3 kept)"
  else
    echo "backend-test-deps gc: removed $2 container(s) ($3 kept)"
  fi
}

gc() {
  local dry_run=0 arg
  for arg in "$@"; do
    case "$arg" in
      --dry-run) dry_run=1 ;;
      *)
        echo "usage: $0 gc [--dry-run]" >&2
        return 2
        ;;
    esac
  done
  local age_hours=${BEX_TEST_GC_AGE_HOURS:-24}
  if [[ ! $age_hours =~ ^[0-9]+$ ]]; then
    echo "backend-test-deps gc: BEX_TEST_GC_AGE_HOURS must be a non-negative integer, got '$age_hours'" >&2
    return 2
  fi
  local raw_ids
  if ! raw_ids=$(docker ps -a --filter label=bex.test-deps=1 --format '{{.ID}}'); then
    echo "backend-test-deps gc: could not list Docker containers" >&2
    return 1
  fi
  local ids=() id
  while IFS= read -r id; do
    [ -n "$id" ] && ids+=("$id")
  done <<<"$raw_ids"
  if [ "${#ids[@]}" -eq 0 ]; then
    gc_summary "$dry_run" 0 0
    return 0
  fi
  local inspect_json
  inspect_json=$(docker inspect "${ids[@]}" 2>/dev/null || true)
  if [ -z "$inspect_json" ]; then
    gc_summary "$dry_run" 0 0
    return 0
  fi
  local plan
  plan=$(python3 -B -c '
import datetime, json, os, re, sys, time

age_hours = float(sys.argv[1])
now = float(sys.argv[2]) if len(sys.argv) > 2 and sys.argv[2] else time.time()

def pid_alive(raw):
    raw = (raw or "").strip()
    if not raw.isdigit():
        return False
    pid = int(raw)
    if pid <= 0:
        return False
    try:
        os.kill(pid, 0)
        return True
    except ProcessLookupError:
        return False
    except PermissionError:
        return True

def parse_rfc3339(ts):
    if not ts:
        return None
    m = re.match(
        r"^(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2})(?:\.\d+)?(Z|[+-]\d{2}:\d{2})$",
        ts.strip(),
    )
    if not m:
        return None
    base, tz = m.group(1), m.group(2)
    if tz == "Z":
        tz = "+00:00"
    try:
        return datetime.datetime.fromisoformat(base + tz).timestamp()
    except ValueError:
        return None

try:
    items = json.loads(sys.stdin.read())
except json.JSONDecodeError:
    items = []
if not isinstance(items, list):
    items = []

stack_re = re.compile(r"^(bex-test-[0-9a-f]+)-(?:postgres|openbao|openfga|loki)$")
removed_stacks = set()
kept_stacks = set()

for c in items:
    if not isinstance(c, dict):
        continue
    labels = (c.get("Config") or {}).get("Labels") or {}
    if labels.get("bex.test-deps") != "1":
        continue
    name = (c.get("Name") or "").lstrip("/")
    cid = c.get("Id") or ""
    target = name or cid
    if not target:
        continue
    state = ((c.get("State") or {}).get("Status") or "").lower()
    test_root = labels.get("bex.test-root") or ""
    owner_pid = labels.get("bex.test-owner-pid") or ""
    lock_pid = ""
    if test_root:
        lock_file = os.path.join(test_root + ".lock", "pid")
        try:
            with open(lock_file, "r", encoding="utf-8") as fh:
                lock_pid = fh.read().strip()
        except OSError:
            lock_pid = ""
    live_lock = pid_alive(lock_pid)
    live_owner = pid_alive(owner_pid)
    created_ts = parse_rfc3339(c.get("Created") or "")
    age_sec = (now - created_ts) if created_ts is not None else None

    reason = ""
    if state in ("exited", "dead"):
        reason = "state=" + state
    elif state == "created" and not live_lock and not live_owner:
        reason = "state=created"
    elif test_root and not os.path.isdir(test_root):
        reason = "missing root (" + test_root + ")"
    elif (not live_lock) and (not live_owner) and age_sec is not None and age_sec > age_hours * 3600:
        reason = "stale (%dh > %dh, no live lock/owner)" % (int(age_sec // 3600), int(age_hours))

    m = stack_re.match(name)
    if reason:
        print("REMOVE\t%s\t%s" % (target, reason))
        if m:
            removed_stacks.add(m.group(1))
    else:
        print("KEEP\t%s" % target)
        if m:
            kept_stacks.add(m.group(1))

for stack in sorted(removed_stacks - kept_stacks):
    print("SHIM\t%s" % stack)
' "$age_hours" "${BEX_TEST_GC_NOW:-}" <<<"$inspect_json")

  local to_remove=() reasons=() shims=() kept=0
  local action col1 col2
  while IFS=$'\t' read -r action col1 col2; do
    case "$action" in
      REMOVE)
        to_remove+=("$col1")
        reasons+=("$col2")
        ;;
      KEEP)
        kept=$((kept + 1))
        ;;
      SHIM)
        shims+=("$col1")
        ;;
    esac
  done <<<"$plan"

  local i shim_path
  for ((i = 0; i < ${#to_remove[@]}; i++)); do
    if [ "$dry_run" = 1 ]; then
      echo "  [dry-run] would remove container ${to_remove[$i]} (${reasons[$i]})"
    else
      echo "  removing container ${to_remove[$i]} (${reasons[$i]})"
    fi
  done
  if [ "$dry_run" = 0 ] && [ "${#to_remove[@]}" -gt 0 ]; then
    docker rm -f -v "${to_remove[@]}" >/dev/null 2>&1 || true
  fi
  if [ "${#shims[@]}" -gt 0 ]; then
    for shim_path in "${shims[@]}"; do
      if [[ $shim_path =~ ^bex-test-[0-9a-f]+$ ]] && [ -d "${TMPDIR:-/tmp}/$shim_path" ]; then
        if [ "$dry_run" = 1 ]; then
          echo "  [dry-run] would remove shim dir ${TMPDIR:-/tmp}/$shim_path"
        else
          rm -rf "${TMPDIR:-/tmp}/$shim_path"
        fi
      fi
    done
  fi
  gc_summary "$dry_run" "${#to_remove[@]}" "$kept"
}

case "${1:-}" in
  up) up "${2:-}" ;;
  env) print_env ;;
  down) down ;;
  gc)
    shift
    gc "$@"
    ;;
  *)
    echo "usage: $0 {up [--check-space]|env|down|gc [--dry-run]}" >&2
    exit 2
    ;;
esac

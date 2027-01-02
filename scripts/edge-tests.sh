#!/usr/bin/env bash
# edge-tests.sh — the tests of the edge Argo CD rolls from main by itself
# (w37/075): the operator's Test…OnTheDeployedTraefik functions and
# scripts/test_edge_*.py, on the image deploy/gitops/base/values/
# traefik.values.yaml pins, with the plugins under
# deploy/gitops/charts/traefik-plugins. Ship gate 35 runs it before a push that
# changes the pin, a plugin, charts/kratos-submit-limits or these tests; test
# (edge) after the push and before each deploy. It fails on a failure, a skip, or a Go test that reads
# BEX_TRAEFIK_INTEGRATION under another name, which would never run.
#
#   bash scripts/edge-tests.sh   # needs Docker, Go, Python 3 and yq v4
#
# BEX_EDGE_TESTS_JOBS Go tests run at once (default 4), each in a process of
# its own and the slowest first, beside the Python tests: about 170 s. A run
# still going after BEX_EDGE_TESTS_TIMEOUT seconds (default 900) is stopped.
set -euo pipefail
cd "$(dirname "$0")/.."
# shellcheck source=lib/helm-isolated.sh
. scripts/lib/helm-isolated.sh
# shellcheck source=lib/docker-pull.sh
. scripts/lib/docker-pull.sh
isolate_docker
pkg=lego/operator/internal/controller
started=$SECONDS
# The tests mount files from their temporary directories into Traefik's
# container. On a Mac, Docker runs in a VM that shares the home directory,
# Colima's default, and not the system's temporary one (/var/folders), where
# every test then found its mounted file missing. So there they go under the
# cache, beside the gate's own work tree.
if [ "$(uname -s)" = Darwin ]; then
  mkdir -p "${XDG_CACHE_HOME:-$HOME/.cache}/bex-edge-tests"
  TMPDIR=$(mktemp -d "${XDG_CACHE_HOME:-$HOME/.cache}/bex-edge-tests/run.XXXXXX")
  export TMPDIR
fi
work=$(mktemp -d)
go_pid="" python_pid=""
# However it ends, no test or Traefik container is left: a Go test names its
# containers after its pid, and the Python tests remove theirs once
# interrupted (unittest -c).
finish() {
  trap - EXIT INT TERM
  [ -z "$python_pid" ] || kill -INT "$python_pid" 2>/dev/null || true
  if [ -n "$go_pid" ]; then # first xargs, which would start the next test
    kill -TERM "$go_pid" 2>/dev/null || true
    [ ! -s "$work/pids" ] || xargs kill -TERM <"$work/pids" 2>/dev/null || true
  fi
  if [ -n "$python_pid" ]; then # 30 s to end its test, as a hung one never would
    for _ in $(seq 30); do kill -0 "$python_pid" 2>/dev/null || break; sleep 1; done
    kill -TERM "$python_pid" 2>/dev/null || true
  fi
  wait || true
  if [ -s "$work/pids" ]; then
    docker ps -a --format '{{.Names}}' | grep -E "^bex-.*-it-($(paste -sd'|' "$work/pids"))\$" | xargs -r docker rm -f >/dev/null || true
  fi
  rm -rf "$work"
  case "${TMPDIR:-}" in */bex-edge-tests/run.*) rm -rf "$TMPDIR" ;; esac
}
trap finish EXIT
trap 'exit 143' TERM
trap 'exit 130' INT
# The pin itself, never a candidate a caller's environment names.
BEX_TRAEFIK_IMAGE=$(yq -r '.image.registry + "/" + .image.repository + ":" + .image.tag' deploy/gitops/base/values/traefik.values.yaml)
export BEX_TRAEFIK_IMAGE BEX_TRAEFIK_INTEGRATION=1 GOWORK=off
ensure_image "$BEX_TRAEFIK_IMAGE"
python3 -B -m unittest -c scripts/test_edge_websocket.py scripts/test_edge_upload.py scripts/test_edge_web_service.py \
  scripts/test_edge_sign_in_submits.py scripts/test_edge_drain.py \
  >"$work/python.log" 2>&1 &
python_pid=$!
(cd lego/operator && exec go test -c -o "$work/edge.test" ./internal/controller) &
go_pid=$!
wait "$go_pid"
go_pid=""
names=$(cd "$pkg" && "$work/edge.test" -test.list 'OnTheDeployedTraefik$')
opt_in=$(cat "$pkg"/*_test.go | grep -c 'os.Getenv("BEX_TRAEFIK_INTEGRATION")' || true)
named=$(grep -c . <<<"$names" || true)
failed=""
if [ "$named" != "$opt_in" ]; then
  echo "edge-tests: $opt_in tests of $pkg read BEX_TRAEFIK_INTEGRATION, but $named are named Test…OnTheDeployedTraefik, which this runs; name each so" >&2
  failed=" the names"
fi
slowest=TestHTTP10KeepAliveOnTheDeployedTraefik
# shellcheck disable=SC2016 # sh expands them, one test a process
{ grep -x "$slowest" <<<"$names" || true; grep -vx "$slowest" <<<"$names" || true; } \
  | (cd "$pkg" && exec xargs -P "${BEX_EDGE_TESTS_JOBS:-4}" -I{} sh -c 'echo $$ >>"$3/pids"
    exec "$1" -test.run "^$2\$" -test.v -test.timeout 15m >"$3/$2.log" 2>&1' _ "$work/edge.test" {} "$work") &
go_pid=$!
while kill -0 "$go_pid" 2>/dev/null || kill -0 "$python_pid" 2>/dev/null; do
  if [ $((SECONDS - started)) -ge "${BEX_EDGE_TESTS_TIMEOUT:-900}" ]; then
    echo "edge-tests: still running after $((SECONDS - started))s; stopped" >&2
    exit 124
  fi
  sleep 1
done
wait "$go_pid" || true
go_pid=""
for name in $names; do
  if ! grep -q "^--- PASS: $name " "$work/$name.log" || grep -q -- '--- SKIP: ' "$work/$name.log"; then
    echo "edge-tests: $name did not pass on $BEX_TRAEFIK_IMAGE:" >&2
    tail -n 60 "$work/$name.log" >&2
    failed="$failed $name"
  fi
done
python_rc=0
wait "$python_pid" || python_rc=$?
python_pid=""
if [ "$python_rc" != 0 ] || [ "$(grep . "$work/python.log" | tail -n 1)" != OK ]; then
  echo "edge-tests: scripts/test_edge_*.py did not all pass on $BEX_TRAEFIK_IMAGE:" >&2
  cat "$work/python.log" >&2
  failed="$failed scripts/test_edge_*.py"
fi
if [ -n "$failed" ]; then
  echo "edge-tests: failed:$failed" >&2
  exit 1
fi
echo "edge-tests: $opt_in Go tests and $(sed -n 's/^Ran \([0-9]*\) tests* .*/\1/p' "$work/python.log") Python tests passed on $BEX_TRAEFIK_IMAGE in $((SECONDS - started))s" >&2

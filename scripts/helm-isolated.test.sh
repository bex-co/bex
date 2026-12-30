#!/usr/bin/env bash
# Tests isolate_docker (scripts/lib/helm-isolated.sh, w42-routine/026) and that
# the scripts and Python tests people run on a Mac call it before their first
# image pull (the operator's Go tests: lego/operator/internal/build/dockertest).
# No Docker: a stand-in `docker` asks for a login as the CLI does, and a
# stand-in credential helper records each call.
#
#   bash scripts/helm-isolated.test.sh   # exits 0 on pass
set -euo pipefail
cd "$(dirname "$0")/.."

# Each pulls or builds images, and is run by hand, by a loop or by the ship gate.
ISOLATED="scripts/argocd-daemonset-health.test.sh
scripts/auth-oauth21-e2e.sh
scripts/auth-obs-e2e.sh
scripts/auth-oidc-e2e.sh
scripts/backend-test-deps.sh
scripts/dev-env.sh
scripts/dev-env.test.sh
scripts/go-line-smoke.sh
scripts/lib/kratos-e2e.sh
scripts/lib/oidc-sts.sh
scripts/mock-cluster.sh
scripts/rust-line-smoke.sh
scripts/s3-contract.sh
scripts/ship-gates.bash32.test.sh
scripts/ship-gates.sh
scripts/ship-gates.stop.test.sh"
# The Python ones isolate docker as they load (scripts/docker_isolated.py).
ISOLATED_PY="scripts/test_edge_upload.py
scripts/test_edge_web_service.py
scripts/test_edge_websocket.py
scripts/test_log_delivery.py
scripts/test_log_shipper.py
scripts/test_platform_metrics.py
scripts/verify-zot-gc.py
scripts/verify-zot-retention.py"

tmp="$(cd "$(mktemp -d)" && pwd)"
trap 'rm -rf "$tmp"' EXIT
fails=0
check() { # desc  got  want
  if [ "$2" = "$3" ]; then echo "  ok    $1"; else echo "  FAIL  $1 (want '$3', got '$2')"; fails=$((fails + 1)); fi
}

echo "every listed script isolates docker before it can pull:"
PULL='docker (run|pull|build|buildx|create|compose|image pull) '
# bare_pull FILE — its first pulling docker command that isolate_docker does
# not precede, called at the top level or by scripts/lib/kratos-e2e.sh.
bare_pull() {
  awk -v pull="$PULL" '
    /^[[:space:]]*#/ { next }
    /^isolate_docker$/ || /^\. scripts\/lib\/kratos-e2e\.sh$/ { exit }
    $0 ~ pull { print FILENAME ":" FNR; exit }' "$1"
}
for script in $ISOLATED; do
  check "$script" "$(bare_pull "$script")" ""
  # The check itself: the same script without the call is refused.
  grep -vxE 'isolate_docker|\. scripts/lib/kratos-e2e\.sh' "$script" >"$tmp/bare.sh"
  check "  and is refused without the call" "$(bare_pull "$tmp/bare.sh" | cut -d: -f1)" "$tmp/bare.sh"
done
# Its promtool shim runs later, in the test suite's own environment.
check "backend-test-deps' promtool shim carries the isolated config" \
  "$(grep -B1 '^exec docker run' scripts/backend-test-deps.sh | head -1)" "export DOCKER_CONFIG='\$DOCKER_CONFIG'"

echo "an isolated docker asks no credential helper and keeps the rest of the config:"
real="$tmp/real"
mkdir -p "$tmp/bin" "$tmp/tmpdir" "$real/contexts/meta" "$real/cli-plugins" "$real/buildx"
cat >"$real/config.json" <<'JSON'
{"auths": {"r.example": {"auth": "SECRET"}}, "credsStore": "standin", "credHelpers": {"ghcr.io": "standin"},
 "currentContext": "elsewhere", "cliPluginsExtraDirs": ["/opt/plugins"],
 "proxies": {"default": {"httpProxy": "http://proxy.example:3128"}}}
JSON
# As the CLI does before a pull: a config with no login at all gets the
# platform's own store, and any store named is asked.
cat >"$tmp/bin/docker" <<'FAKE'
#!/usr/bin/env bash
cfg="${DOCKER_CONFIG:-$HOME/.docker}/config.json"
python3 -I - "$cfg" <<'PY' || docker-credential-standin get
import json, os, sys
config = json.load(open(sys.argv[1])) if os.path.exists(sys.argv[1]) else {}
logins = [config.get(key) for key in ("auths", "credsStore", "credHelpers")]
sys.exit(bool(logins[1] or logins[2] or not logins[0]))
PY
FAKE
printf '#!/bin/sh\necho called >>"%s"\n' "$tmp/helper-log" >"$tmp/bin/docker-credential-standin"
chmod +x "$tmp/bin/docker" "$tmp/bin/docker-credential-standin"
export PATH="$tmp/bin:$PATH" TMPDIR="$tmp/tmpdir"
asked() { # runs CMD... and prints how often the helper was asked
  : >"$tmp/helper-log"
  "$@"
  wc -l <"$tmp/helper-log" | tr -d ' '
}
# isolated CONFIG_DIR CMD... — CMD in a shell of its own that isolated docker
isolated() {
  DOCKER_CONFIG=$1 bash -ec '. scripts/lib/helm-isolated.sh; isolate_docker; shift; "$@"' _ "$@"
}
check "control: the caller's own config asks the helper" "$(DOCKER_CONFIG="$real" asked docker pull x)" 1
check "control: so does a config with no login" "$(DOCKER_CONFIG="$tmp/none" asked docker pull x)" 1
check "isolated, a pull asks nothing" "$(asked isolated "$real" docker pull x)" 0
check "nor does a child process's" "$(asked isolated "$real" python3 -c 'import subprocess; subprocess.run(["docker", "pull", "x"])')" 0
check "nor a caller's with no Docker config" "$(asked isolated "$tmp/none" docker pull x)" 0
# loaded PYTHON_FILE: load it as its command does, without running it, then pull
loaded() {
  DOCKER_CONFIG="$real" PYTHONPATH="scripts:." python3 -B -c 'import runpy, subprocess, sys
runpy.run_path(sys.argv[1], run_name="loaded")
subprocess.run(["docker", "pull", "x"])' "$1"
}
for script in $ISOLATED_PY; do
  check "nor does a pull by $script" "$(asked loaded "$script")" 0
done
grep -vx 'isolate_docker()' scripts/verify-zot-gc.py >"$tmp/bare.py"
check "control: one that dropped the call asks" "$(asked loaded "$tmp/bare.py")" 1
iso="$(isolated "$real" printenv DOCKER_CONFIG)"
check "the config keeps all but the logins" "$(jq -cS . "$iso/config.json")" \
  '{"auths":{"bex-anonymous.invalid":{}},"cliPluginsExtraDirs":["/opt/plugins"],"currentContext":"elsewhere","proxies":{"default":{"httpProxy":"http://proxy.example:3128"}}}'
for entry in contexts cli-plugins buildx; do
  check "$entry is the caller's own" "$(readlink "$iso/$entry")" "$real/$entry"
done
check "the directory is owner-only" "$(stat -c '%a' "$iso" 2>/dev/null || stat -f '%Lp' "$iso")" 700
check "a script an isolated one runs keeps its config" "$(isolated "$iso" printenv DOCKER_CONFIG)" "$iso"
[ "$(isolated "$tmp/none" printenv DOCKER_CONFIG)" != "$iso" ] && other=yes || other=no
check "another caller's config has a directory of its own" "$other" yes
check "a second run changes nothing" "$(isolated "$real" printenv DOCKER_CONFIG) $(readlink "$iso/contexts")" "$iso $real/contexts"
# A machine's first runs, side by side: each makes the directory's links.
first_calls() { # prints how many of 60 failed
  local round i pids failed=0
  for round in 1 2 3 4 5; do
    mkdir "$tmp/first-$round"
    pids=()
    for i in 1 2 3 4 5 6 7 8 9 10 11 12; do
      TMPDIR="$tmp/first-$round" isolated "$real" true 2>/dev/null &
      pids+=("$!")
    done
    for i in "${pids[@]}"; do wait "$i" || failed=$((failed + 1)); done
  done
  echo "$failed"
}
check "scripts that start together all find it" "$(first_calls)" 0
# A link at the path is refused, though it leads to a directory of the caller's.
mkdir -m 755 "$tmp/target" "$tmp/planted"
ln -s "$tmp/target" "$tmp/planted/helm"
ln -s "$tmp/target" "$tmp/planted/${iso##*/}"
check "a link where helm's directory goes is refused" \
  "$(BEX_HELM_ISOLATED_DIR="$tmp/planted/helm" bash -c '. scripts/lib/helm-isolated.sh; helm_isolated echo ran' 2>"$tmp/err" || echo refused)" refused
check "  and the message says so" "$(grep -c "planted/helm is a symlink or is not owned by" "$tmp/err")" 1
check "a link where docker's directory goes is refused" \
  "$(TMPDIR="$tmp/planted" isolated "$real" echo ran 2>/dev/null || echo refused)" refused
check "  and what the links lead to is left alone" \
  "$(ls -A "$tmp/target")$(stat -c '%a' "$tmp/target" 2>/dev/null || stat -f '%Lp' "$tmp/target")" 755
mkdir -p "$tmp/broken"
printf 'not json' >"$tmp/broken/config.json"
check "an unreadable config stops the script" "$(isolated "$tmp/broken" echo ran 2>/dev/null || echo stopped)" stopped

[ "$fails" = 0 ] || { echo "helm-isolated.test.sh: $fails failed" >&2; exit 1; }
echo "helm-isolated.test.sh: all passed"

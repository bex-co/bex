#!/usr/bin/env bash
# Self-test for the files of scripts/lib/capd-drill.sh, with kind, kubectl,
# docker and curl stubbed on PATH: under umask 022 each kubeconfig is private to
# its owner at every step, a command that fails leaves the last good one, and a
# Calico manifest that misses its pin is not applied.
set -euo pipefail
cd "$(dirname "$0")/.."

work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
bin="$work/bin"
state="$work/state"
export MODES="$work/modes" STATE="$state"
mkdir -p "$bin"

fails=0
check() { # desc command...
  local desc="$1"
  shift
  if "$@"; then echo "    ok: $desc"; else echo "FAIL: $desc" >&2; fails=$((fails + 1)); fi
}
mode() { stat -c '%a' "$1" 2>/dev/null || stat -f '%Lp' "$1"; }
export -f mode

for command in kind kubectl docker mv curl; do
  cat >"$bin/$command" <<'STUB'
#!/usr/bin/env bash
for file in "$STATE"/*; do
  [ ! -f "$file" ] || mode "$file" >>"$MODES"
done
case "${0##*/}" in
  kind) [ -z "${KIND_FAILS:-}" ] && echo "mgmt credential" ;;
  kubectl) printf 'server: https://192.0.2.1:6443\n' | base64 ;;
  docker) echo 127.0.0.1:32768 ;;
  mv) exec /bin/mv "$@" ;;
  curl) for out; do [ "${prev:-}" != -o ] || echo "another manifest" >"$out"; prev=$out; done ;;
esac
STUB
  chmod +x "$bin/$command"
done

# drill runs functions of the library as a drill does.
drill() {
  (
    umask 022
    PATH="$bin:$PATH" DRILL_CLUSTER=drill DRILL_NS=drill state="$state" \
      bash -euo pipefail -c '. scripts/lib/capd-drill.sh; for step in "$@"; do "$step"; done' drill "$@"
  ) >"$work/output" 2>&1
}
refused() { ! drill "$@"; }
always_private() { [ -s "$MODES" ] && ! grep -vx 600 "$MODES" >&2; }
files() { [ "$(ls -A "$state" | paste -sd' ' -)" = "$1" ]; }

check "both kubeconfigs are written" drill refresh_mgmt publish_kubeconfig
check "no file was open to others at any step" always_private
check "the management cluster's is what kind printed" grep -qx 'mgmt credential' "$state/mgmt.kubeconfig"
check "the drill cluster's points at the published port" grep -qx 'server: https://127.0.0.1:32768' "$state/workload.kubeconfig"
check "nothing else is left" files "mgmt.kubeconfig workload.kubeconfig"

export KIND_FAILS=1
check "a missing management cluster is refused" refused refresh_mgmt
check "the refusal says what to run" grep -q 'run scripts/mock-cluster.sh first' "$work/output"
check "the last good file stays" grep -qx 'mgmt credential' "$state/mgmt.kubeconfig"
check "nothing else is left" files "mgmt.kubeconfig workload.kubeconfig"

unset KIND_FAILS
check "a Calico manifest that misses its pin is refused" refused cluster_api_up
check "the refusal says so" grep -q 'no Calico manifest matches its pin' "$work/output"
check "and the cluster was not waited for or changed" files "mgmt.kubeconfig workload.kubeconfig"

if [ "$fails" -gt 0 ]; then
  echo "FAIL: $fails check(s)" >&2
  exit 1
fi
echo "PASS: capd-drill.sh"

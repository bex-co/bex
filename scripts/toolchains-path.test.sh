#!/usr/bin/env bash
# The scripts agents run find their cluster tools where a dev host installs
# them when a non-interactive shell's PATH lacks them (w37/040), as
# ship-gates.sh finds go: kubectl, helm, yq, promtool and clusterctl in
# ~/.local/toolchains/bin, go in ~/.local/toolchains/go/bin, kind in ~/go/bin.
#   - fetch-app-kubeconfig.sh reaches its `kubectl … cluster-info` check and
#     says where kubectl is;
#   - gitops-validate.sh puts promtool on PATH before its checks, so the
#     alert-rule phase runs instead of a WARN, and kubectl, helm and yq too;
#   - dev-env.sh's preflight finds kind, kubectl, helm and go;
#   - mock-cluster.sh, sourced as its own tests do, finds its cluster tools.
# Each tool is a stub in a fake HOME. The shared bin holds none of npx, yarn
# or go, so scripts/lib/toolchains-path.sh must add it for the tool named;
# fetch-app-kubeconfig.sh, which credentialed jobs run, has its own lookup.
set -euo pipefail
cd "$(dirname "$0")/.."

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export TMPDIR="$tmp/tmpdir"
mkdir -p "$TMPDIR"
fails=0
fail() {
  echo "FAIL: $*" >&2
  fails=$((fails + 1))
}

tools=(kind kubectl helm yq promtool clusterctl go)
home="$tmp/home"
shared="$home/.local/toolchains/bin"
mkdir -p "$shared" "$home/.local/toolchains/go/bin" "$home/go/bin"
stub() { # <path>: logs its name and arguments to $tmp/calls, exits 0
  printf '#!/bin/sh\necho "%s $*" >>"%s"\n' "${1##*/}" "$tmp/calls" >"$1"
  chmod +x "$1"
}
for t in kubectl helm yq promtool clusterctl; do stub "$shared/$t"; done
stub "$home/.local/toolchains/go/bin/go"
stub "$home/go/bin/kind"

# The caller's PATH with every real copy of those tools gone: a directory that
# holds one is replaced by links to the rest of it.
path="" farms=0
IFS=: read -ra dirs <<<"$PATH"
for dir in "${dirs[@]}"; do
  [ -d "$dir" ] || continue
  for t in "${tools[@]}"; do
    [ -e "$dir/$t" ] || continue
    farms=$((farms + 1))
    mkdir "$tmp/path-$farms"
    ln -s "$dir"/* "$tmp/path-$farms/" 2>/dev/null || true
    for x in "${tools[@]}"; do rm -f "$tmp/path-$farms/$x"; done
    dir="$tmp/path-$farms"
    break
  done
  path="${path:+$path:}$dir"
done
for t in "${tools[@]}"; do
  if PATH="$path" command -v "$t" >/dev/null; then
    echo "FAIL: $t is still on the test's PATH: $(PATH="$path" command -v "$t")" >&2
    exit 1
  fi
done
run() { # <command...>: from the repository root, in the fake HOME, PATH without the tools
  : >"$tmp/calls"
  rc=0
  HOME="$home" PATH="$path" "$@" >"$tmp/out" 2>"$tmp/err" || rc=$?
}

# fetch-app-kubeconfig.sh, with the Hetzner API and ssh stubbed: an exported
# token, so .env is never read.
mkdir -p "$tmp/net"
cat >"$tmp/net/curl" <<'SH'
#!/bin/sh
echo '{"servers":[{"name":"bex-control-plane-a","status":"running","created":"2026-12-26T00:00:00Z","public_net":{"ipv4":{"ip":"10.0.0.1"}}}]}'
printf '\n200'
SH
printf '#!/bin/sh\necho "apiVersion: v1"\n' >"$tmp/net/ssh"
chmod +x "$tmp/net/curl" "$tmp/net/ssh"
echo "10.0.0.1 ssh-ed25519 AAAA" >"$tmp/known_hosts"
path="$tmp/net:$path" run env HCLOUD_TOKEN=dummy BEX_SSH_KEY_PATH="$tmp/key" BEX_SSH_KNOWN_HOSTS_FILE="$tmp/known_hosts" \
  "$BASH" scripts/ops/fetch-app-kubeconfig.sh "$tmp/app.kubeconfig"
[ "$rc" = 0 ] || fail "fetch-app-kubeconfig.sh exited $rc: $(cat "$tmp/err")"
grep -q "^kubectl --kubeconfig $tmp/app.kubeconfig.tmp.* cluster-info\$" "$tmp/calls" ||
  fail "fetch-app-kubeconfig.sh never ran ~/.local/toolchains/bin/kubectl's cluster-info check: $(cat "$tmp/calls")"
grep -qxF "kubectl is not on your PATH: run $shared/kubectl" "$tmp/out" ||
  fail "fetch-app-kubeconfig.sh did not say where kubectl is: $(cat "$tmp/out")"

# gitops-validate.sh up to its first check: what PATH holds when the checks,
# the alert-rule phase among them, ask for their tools.
preamble="$(sed '/^\. scripts\/gitops-checks\//,$d' scripts/gitops-validate.sh)"
# shellcheck disable=SC2016 # expanded by the bash -c, not here
run "$BASH" -c "$preamble"$'\n''for t in promtool kubectl helm yq; do type -P "$t"; done' scripts/gitops-validate.sh
want="$(printf '%s\n' "$shared/promtool" "$shared/kubectl" "$shared/helm" "$shared/yq")"
[ "$rc:$(cat "$tmp/out")" = "0:$want" ] ||
  fail "gitops-validate.sh's checks do not find promtool, kubectl, helm and yq in ~/.local/toolchains/bin (exit $rc): $(cat "$tmp/out" "$tmp/err")"

# What this host cannot check warns and fails nothing, and in CI fails
# (w7/m1099): a tool that is not installed, PyYAML among them, and a chart the
# network does not give, which ends the run with 75 unless a check failed first.
mkdir -p "$tmp/broken"
printf '#!/bin/sh\nexit 1\n' >"$tmp/broken/python3"
printf '#!/bin/sh\necho "Error: Get chart: EOF" >&2\nexit 1\n' >"$tmp/broken/helm"
printf '#!/bin/sh\nexit 0\n' >"$tmp/broken/sleep"
chmod +x "$tmp/broken/"*
checks() { # CI-VALUE CHECKS: run under gitops-validate.sh's preamble
  rc=0
  CI="$1" PATH="$tmp/broken:$PATH" "$BASH" -c "$preamble"$'\n'"$2" scripts/gitops-validate.sh >"$tmp/out" 2>"$tmp/err" || rc=$?
}
for tool in PyYAML no-such-tool; do
  # shellcheck disable=SC2016 # expanded by the bash -c, not here
  use='if ! tool_missing '"$tool"' "the node fence"; then echo ran; fi; echo "fail=$fail"'
  checks "" "$use"
  [ "$(cat "$tmp/out")" = "fail=0" ] && grep -qxF "WARN: $tool is not installed, so not checked: the node fence" "$tmp/err" ||
    fail "a missing $tool did not only warn: $(cat "$tmp/out" "$tmp/err")"
  checks true "$use"
  [ "$(cat "$tmp/out")" = "fail=1" ] && grep -qF "FAIL: $tool is not installed" "$tmp/err" ||
    fail "a missing $tool did not fail CI: $(cat "$tmp/out" "$tmp/err")"
done
# shellcheck disable=SC2016 # expanded by the bash -c, not here
pull='pull_chart zot "$(mktemp -d)"; echo went on'
checks "" "$pull"
[ "$rc:$(cat "$tmp/out")" = "75:" ] && grep -q "^WARN: the network failed for the zot chart, so not checked: " "$tmp/err" ||
  fail "a failed download did not end the run with a warning (exit $rc): $(cat "$tmp/out" "$tmp/err")"
checks "" "fail=1; $pull"
[ "$rc" = 1 ] || fail "a failed download hid an earlier failure (exit $rc)"
checks true "$pull"
[ "$rc" != 0 ] && ! grep -q WARN "$tmp/err" || fail "a failed download did not fail CI (exit $rc): $(cat "$tmp/err")"

# dev-env.sh's preflight finds every tool, then asks the stub kind for the
# cluster it does not have: nothing else runs.
run "$BASH" scripts/dev-env.sh 53 agent-stub
grep -qF "error: kind cluster 'bex' not found" "$tmp/err" ||
  fail "dev-env.sh's preflight did not find kind, kubectl, helm and go (exit $rc): $(cat "$tmp/err")"
grep -qx "kind get clusters" "$tmp/calls" || fail "dev-env.sh did not ask ~/go/bin/kind for its clusters: $(cat "$tmp/calls")"

# mock-cluster.sh as a library, as mock-cluster.test.sh loads it.
# shellcheck disable=SC2016 # expanded by the bash -c, not here
run env BEX_MOCK_CLUSTER_LIB=1 "$BASH" -c \
  '. scripts/mock-cluster.sh; for t in kind kubectl clusterctl helm yq go; do type -P "$t"; done' scripts/mock-cluster.sh
want="$(printf '%s\n' "$home/go/bin/kind" "$shared/kubectl" "$shared/clusterctl" "$shared/helm" "$shared/yq" \
  "$home/.local/toolchains/go/bin/go")"
[ "$rc:$(cat "$tmp/out")" = "0:$want" ] ||
  fail "mock-cluster.sh does not find its cluster tools in ~/.local/toolchains and ~/go/bin (exit $rc): $(cat "$tmp/out" "$tmp/err")"

if [ "$fails" -gt 0 ]; then
  echo "toolchains-path.test.sh: $fails failure(s)" >&2
  exit 1
fi
echo "toolchains-path.test.sh: ok"

#!/usr/bin/env bash
# Runs every worker pool's real preKubeadmCommands from infra/clusterapi/
# overlays/hetzner-caph/ under /bin/sh, the way cloud-init's runcmd script does,
# followed by the `kubeadm join` item CAPI appends. A node joins only when its
# containerd version and egress table checks pass, and a command that is no
# check keeps no node out. The node's own tools are stubs, and its paths lie in
# a temp directory. capi-sandbox-bootstrap.test.sh covers the gVisor items.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
fails=0
fail() {
  echo "FAIL: $*" >&2
  fails=$((fails + 1))
}

# One file per worker template, each item on its own line as cloud-init writes it.
mkdir "$tmp/lists"
python3 - "$tmp/lists" \
  "$repo_root/infra/clusterapi/overlays/hetzner-caph/cluster.yaml" \
  "$repo_root/infra/clusterapi/overlays/hetzner-caph/sandbox-pool.yaml" <<'PY'
import sys, yaml
for path in sys.argv[2:]:
    for doc in yaml.safe_load_all(open(path)):
        if doc and doc["kind"] == "KubeadmConfigTemplate":
            with open(f'{sys.argv[1]}/{doc["metadata"]["name"]}', "w") as f:
                f.write("\n".join(doc["spec"]["template"]["spec"]["preKubeadmCommands"]) + "\n")
PY
pools="$(cd "$tmp/lists" && echo *)"
want="bex-platform bex-sandbox bex-tenant-0 bex-tenant-0-overflow bex-tenant-build bex-tenant-xl bex-tenant-xxl"
[ "$pools" = "$want" ] || fail "the worker templates are '$pools', want '$want'"

# The stubs read the case's fault from the environment.
mkdir "$tmp/stub"
stub() { { echo '#!/bin/sh'; cat; } >"$tmp/stub/$1" && chmod +x "$tmp/stub/$1"; }
for tool in swapoff modprobe systemctl sleep wget tar sha512sum runsc containerd-shim-runsc-v1; do stub "$tool" <<<'exit 0'; done
stub uname <<<'echo x86_64'
stub sysctl <<<'[ "$FAULT" != sysctl ]'
stub kubeadm <<<'echo JOINED'
stub containerd <<'SH'
case "$1" in
  --version) v=v2.3.3; [ "$FAULT" != containerd ] || v=v1.7.22; echo "containerd github.com/containerd/containerd/v2 $v 0123abc" ;;
  config) printf "[plugins.'io.containerd.cri.v1.images'.registry]\n  config_path = ''\n" ;;
esac
SH
# The table a running containerd has loaded: what the bootstrap wrote for it.
stub nft <<'SH'
[ "$FAULT" != table ] || { echo "Error: No such file or directory" >&2; exit 1; }
cat "$NODE/etc/bex-containerd-egress.nft"
SH
# GNU sed's -i takes no suffix; BSD sed's needs one.
stub sed <<SH
if [ "\$1" = -i ]; then shift; exec $(command -v sed) -i.bak "\$@"; fi
exec $(command -v sed) "\$@"
SH

# run_case POOL FAULT -> sets $out; the script's output, JOINED when it got that far
run_case() {
  local node="$tmp/$1-$2"
  mkdir -p "$node/etc" "$node/root" "$node/tmp"
  echo '/swap.img none swap sw 0 0' >"$node/etc/fstab"
  # Only at the start of a path: /etc/… in an nft or systemd text is one too.
  sed -E "s#(^|[^[:alnum:]_.])/(etc|root|tmp)/#\1$node/\2/#g; s#cd /tmp #cd $node/tmp #g; s#/usr/local/bin(/|,|\$)#$tmp/stub\1#g" \
    "$tmp/lists/$1" >"$node/runcmd.sh"
  echo "kubeadm join" >>"$node/runcmd.sh"
  FAULT="$2" NODE="$node" PATH="$tmp/stub:$PATH" /bin/sh "$node/runcmd.sh" >"$node/out" 2>&1 || true
  out="$node/out"
}

for pool in $pools; do
  run_case "$pool" none
  grep -qx JOINED "$out" || fail "$pool: a healthy node must join: $(tail -3 "$out")"
  run_case "$pool" sysctl
  grep -qx JOINED "$out" || fail "$pool: a failing 'sysctl --system' is no check, so the node must join: $(tail -3 "$out")"
  for gate in "containerd|containerd version" "table|containerd egress table"; do
    run_case "$pool" "${gate%%|*}"
    ! grep -qx JOINED "$out" || fail "$pool: a node that fails the ${gate##*|} check must not join"
    grep -qF "bex bootstrap gate failed (${gate##*|}), not joining the cluster" "$out" \
      || fail "$pool: the ${gate##*|} gate must say why the node does not join"
  done
done

if [ "$fails" -ne 0 ]; then
  echo "capi-worker-bootstrap: $fails failure(s)" >&2
  exit 1
fi
echo "PASS capi-worker-bootstrap"

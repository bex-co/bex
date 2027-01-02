#!/usr/bin/env bash
# Self-test for the build-pool guards in scripts/clusterapi-validate.sh
# (w7/m83 t003 + t004) and the gVisor bootstrap trust-anchor guard
# (codex-security round 18, CWE-494). The anti-tautology rule: a guard with no
# proven red case is decoration. Both guards exist BECAUSE their failure modes
# are silent —
# a stranded DaemonSet that still reports READY, and a cluster-autoscaler that
# declines to scale up without emitting an error — so "it turns red" is the only
# evidence that they work at all.
#
# Method: copy the real overlay and the two build-relevant gitops manifests into
# a fixture tree, point the validator at them with OVERLAY_FILE / GITOPS_BASE_DIR,
# mutate one fact per case, and assert the exit code and the message.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "$here/.." && pwd)"
SCRIPT="$here/clusterapi-validate.sh"
. "$here/ops/lib/require-bash.sh"
require_bash 4

OVERLAY_SRC="$root/infra/clusterapi/overlays/hetzner-caph/cluster.yaml"
SANDBOX_SRC="$root/infra/clusterapi/overlays/hetzner-caph/sandbox-pool.yaml"
PACKER_SRC="$root/infra/packer/bex-worker.pkr.hcl"
TIERS_SRC="$root/lego/types/tiers/tiers.yaml"
RELEASE_SRC="$root/infra/packer/release.conf"
FRAMING_SRC="$root/infra/packer/log-record-framing"
AUTOSCALER_VALUES_SRC="$root/infra/clusterapi/autoscaler-values.yaml"

fails=0
tmp="$(mktemp -d)"
# A case still running when the test stops early is ended before its fixture goes.
trap 'kill $(jobs -p) 2>/dev/null || true; wait; rm -rf "$tmp"' EXIT

# Isolate tool discovery from both the runner's PATH and its home directory.
mkdir -p "$tmp/bin" "$tmp/home/.local/toolchains/bin"
for tool in dirname grep tr; do
  ln -s "$(command -v "$tool")" "$tmp/bin/$tool"
done
require_yq_error() {
  local output rc=0
  output="$(HOME="$tmp/home" PATH="$tmp/bin" "$BASH" "$SCRIPT" 2>&1)" || rc=$?
  if [ "$rc" -ne 2 ] || [ "$output" != 'clusterapi-validate: yq v4 is required' ]; then
    echo "FAIL: $1 should stop before reading manifests (exit $rc): $output" >&2
    exit 1
  fi
  echo "ok: $1"
}
require_yq_error "missing yq"
cat >"$tmp/home/.local/toolchains/bin/yq" <<'SH'
#!/bin/sh
echo "$1" >"$HOME/probe"
echo 'yq version v3.4.1'
SH
chmod +x "$tmp/home/.local/toolchains/bin/yq"
require_yq_error "unsupported local yq"
[ "$(cat "$tmp/home/probe")" = --version ] || { echo 'FAIL: local yq was never probed' >&2; exit 1; }

# fixture <name> — a fresh overlay + sandbox overlay + gitops copy; echoes the fixture dir.
# Each file is named by its repository path, not one built from a directory variable: run_tests.py's
# BY_READS runs this before a push that changes a file it names, and a scanner sees only literal paths.
fixture() {
  local dir="$tmp/$1"
  mkdir -p "$dir/gitops"
  cp "$OVERLAY_SRC" "$dir/cluster.yaml"
  cp "$SANDBOX_SRC" "$dir/sandbox-pool.yaml"
  cp "$root/deploy/gitops/base/build-image-prewarm.yaml" "$root/deploy/gitops/base/native-ready.yaml" "$root/deploy/gitops/base/log-shipper.yaml" "$dir/gitops/"
  cp "$PACKER_SRC" "$dir/bex-worker.pkr.hcl"
  cp "$TIERS_SRC" "$dir/tiers.yaml"
  cp "$RELEASE_SRC" "$dir/release.conf"
  cp -r "$FRAMING_SRC" "$dir/framing"
  cp "$root/deploy/gitops/base/autoscaler.yaml" "$dir/autoscaler.yaml"
  cp "$AUTOSCALER_VALUES_SRC" "$dir/autoscaler-values.yaml"
  echo "$dir"
}

# assert <label> <want-rc> <fixture-dir> [expected-stderr-substring]
# Runs the validator in the background, CASE_JOBS at a time, each case in a
# fixture of its own that nothing changes after its assert; the verdicts print
# in order once every case is done (report_cases). One after another, these
# runs made this the slowest test in scripts (test) (w37/m1143).
cases="$tmp/cases" case_no=0
mkdir -p "$cases"
assert() {
  case_no=$((case_no + 1))
  local out
  out="$cases/$(printf '%03d' "$case_no")"
  while [ "$(jobs -pr | wc -l)" -ge "${CASE_JOBS:-4}" ]; do wait -n || true; done
  check_case "$@" >"$out.out" 2>"$out.err" &
}
check_case() {
  local label="$1" want="$2" dir="$3" needle err got
  shift 3
  set +e
  err="$(OVERLAY_FILE="$dir/cluster.yaml" SANDBOX_OVERLAY_FILE="$dir/sandbox-pool.yaml" GITOPS_BASE_DIR="$dir/gitops" PACKER_FILE="$dir/bex-worker.pkr.hcl" TIERS_FILE="$dir/tiers.yaml" \
    SNAPSHOT_RELEASE_FILE="$dir/release.conf" FRAMING_DIR="$dir/framing" AUTOSCALER_APP_FILE="$dir/autoscaler.yaml" \
    AUTOSCALER_VALUES_FILE="$dir/autoscaler-values.yaml" "$SCRIPT" 2>&1 >/dev/null)"
  got=$?
  set -e
  if [ "$got" -ne "$want" ]; then
    echo "FAIL: $label — exit $got, want $want" >&2
    printf '%s\n' "$err" | sed 's/^/    /' >&2
    return 1
  fi
  for needle in "$@"; do
    if ! grep -qF -- "$needle" <<<"$err"; then
      echo "FAIL: $label — stderr did not name '$needle'" >&2
      printf '%s\n' "$err" | sed 's/^/    /' >&2
      return 1
    fi
  done
  echo "ok: $label (exit $got)"
}
report_cases() {
  local out
  wait
  for out in "$cases"/*.out; do
    cat "$out"
    cat "${out%.out}.err" >&2
    # A case that died before its verdict printed no ok either.
    if ! grep -q '^ok: ' "$out"; then fails=$((fails + 1)); fi
  done
}

# ── GREEN: the canonical tree, read through the same overrides ───────────────
# The mutations below also call yq directly. Keep a configured binary first.
if ! command -v yq >/dev/null 2>&1 && [[ -n ${HOME:-} && -x "$HOME/.local/toolchains/bin/yq" ]]; then
  export PATH="$PATH:$HOME/.local/toolchains/bin"
fi
HOME="$tmp/home" assert "canonical tree passes with PATH yq ahead of local yq" 0 "$(fixture green)"

# A companion document must not turn a single number into a list of counts.
d="$(fixture multi-document)"
printf '\n---\nkind: ConfigMap\nmetadata:\n  name: unrelated\n' >>"$d/gitops/build-image-prewarm.yaml"
assert "prewarm tolerations in a multi-document file" 0 "$d"

# ── RED (w6/m149): unprivileged ports must stay enabled ──────────────────────
# bex-api accepts ports below 1024 because containerd 2.x enables unprivileged
# ports by default. A bootstrap that turns it off, or a containerd 1.x bake,
# would leave every :80 service crash-looping.
d="$(fixture unprivileged-ports-override)"
yq -i '(select(.kind=="KubeadmConfigTemplate" and .metadata.name=="bex-tenant-0") | .spec.template.spec.preKubeadmCommands) += ["sed -i s/enable_unprivileged_ports = true/enable_unprivileged_ports = false/ /etc/containerd/config.toml"]' "$d/cluster.yaml"
assert "a bootstrap that disables unprivileged ports" 1 "$d" "KubeadmConfigTemplate/bex-tenant-0 overrides containerd's enable_unprivileged_ports"

# w5/171: images come from any public registry, so every bootstrap limits what
# containerd's own cgroup reaches (ADR022 § Image pulls from the node network).
d="$(fixture containerd-egress-dropped)"
yq -i '(select(.kind=="KubeadmConfigTemplate" and .metadata.name=="bex-tenant-0") | .spec.template.spec.preKubeadmCommands) |= map(select(test("bex-containerd-egress") | not))' "$d/cluster.yaml"
assert "a bootstrap without containerd's egress table" 1 "$d" "KubeadmConfigTemplate/bex-tenant-0 must load containerd's egress table"

# One part of each kind leaves all four tenant templates, so they stay in sync
# and only the chain's own check can name it.
d="$(fixture containerd-egress-parts)"
missing=()
while IFS='|' read -r part line; do
  sed -i.bak "s#$part##" "$d/cluster.yaml"
  if cmp -s "$d/cluster.yaml" "$d/cluster.yaml.bak"; then
    echo "FAIL: containerd's egress chain without '$part': the fixture changed nothing" >&2
    exit 1
  fi
  missing+=("< $line")
done <<'CASES'
 -101|type filter hook output priority -101; policy accept;
    ct state established,related accept\\n|ct state established,related accept
    ip daddr 127\.0\.0\.53 [^\\]*\\n|ip daddr 127.0.0.53 meta l4proto { tcp, udp } th dport 53 accept
, 30501|ip daddr 127.0.0.1 tcp dport { 30500, 30501 } accept
    fib daddr type local counter reject\\n|fib daddr type local counter reject
8472, |ip daddr 10.10.0.0/16 udp dport { 8472, 51871 } accept
, 100\.64\.0\.0/10|ip daddr { 127.0.0.0/8, 10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16, 100.64.0.0/10, 169.254.0.0/16 } counter reject
 fc00::/7,|ip6 daddr { ::1, fc00::/7, fe80::/10 } counter reject
CASES
assert "containerd's egress chain with a part of each rule gone" 1 "$d" "${missing[@]}"

# The chain accepts Cilium's node-to-node ports, so a Cilium flag that moves one
# must turn red with it.
d="$(fixture containerd-egress-cilium-ports)"
sed -E 's/^( *)--set encryption.type=wireguard/\1--set encryption.type=ipsec/; s/^( *)--set l7Proxy=true/\1--set tunnelProtocol=geneve/' "$root/.github/workflows/app-cluster.yml" >"$d/app-cluster.yml"
APP_CLUSTER_WORKFLOW_FILE="$d/app-cluster.yml" assert "Cilium flags that move its node-to-node ports" 1 "$d" \
  "sets Cilium's encryption.type to 'ipsec'" "sets Cilium's tunnelProtocol to 'geneve'"

# Two app-cluster runs at once can leave production on the older commit's
# add-ons (w41/022): no group, a cancelled run, a queue, or another workflow in
# the group each turn red.
group_needle="must declare 'concurrency: {group: bex-production-app-cluster, cancel-in-progress: false}'"
d="$(fixture app-cluster-no-concurrency)"
sed '/^concurrency:/,/^  cancel-in-progress:/d' "$root/.github/workflows/app-cluster.yml" >"$d/app-cluster.yml"
APP_CLUSTER_WORKFLOW_FILE="$d/app-cluster.yml" assert "app-cluster.yml without a concurrency group" 1 "$d" "$group_needle"
d="$(fixture app-cluster-cancels)"
sed 's/^  cancel-in-progress: false/  cancel-in-progress: true/' "$root/.github/workflows/app-cluster.yml" >"$d/app-cluster.yml"
APP_CLUSTER_WORKFLOW_FILE="$d/app-cluster.yml" assert "app-cluster.yml cancelling the run in progress" 1 "$d" "$group_needle"
d="$(fixture app-cluster-queue)"
awk '{ print } /^  group: bex-production-app-cluster$/ { print "  queue: max" }' "$root/.github/workflows/app-cluster.yml" >"$d/app-cluster.yml"
APP_CLUSTER_WORKFLOW_FILE="$d/app-cluster.yml" assert "app-cluster.yml queueing older runs" 1 "$d" "$group_needle"
d="$(fixture app-cluster-shared-group)"
mkdir "$d/workflows"
printf 'on:\n  workflow_dispatch: {}\nconcurrency:\n  group: bex-production-app-cluster\n' >"$d/workflows/peer.yml"
WORKFLOWS_DIR="$d/workflows" assert "another workflow in app-cluster's group" 1 "$d" \
  "$d/workflows/peer.yml joins app-cluster's concurrency group"

# A pool is a tenant pool by its node label too, whatever its template's name.
d="$(fixture containerd-egress-new-pool)"
yq 'select(.kind=="KubeadmConfigTemplate" and .metadata.name=="bex-platform") | .metadata.name = "bex-new" | .spec.template.spec.joinConfiguration.nodeRegistration.kubeletExtraArgs.node-labels = "bex.co/pool=tenant"' "$OVERLAY_SRC" >"$d/new.yaml"
{ printf '\n---\n'; cat "$d/new.yaml"; } >>"$d/cluster.yaml"
assert "a new tenant pool with only the link-local deny" 1 "$d" "KubeadmConfigTemplate/bex-new runs customers' images"

# The sandbox pool runs customers' images too: bex-platform's shorter table is not enough there.
EGRESS_TABLE='.spec.template.spec.preKubeadmCommands[] | select(test("^printf .table inet bex_containerd_egress"))'
d="$(fixture containerd-egress-sandbox)"
table="$(yq -N "select(.kind==\"KubeadmConfigTemplate\" and .metadata.name==\"bex-platform\") | $EGRESS_TABLE" "$OVERLAY_SRC")" \
  yq -i "(select(.kind==\"KubeadmConfigTemplate\") | $EGRESS_TABLE) = strenv(table)" "$d/sandbox-pool.yaml"
assert "a sandbox pool with only the link-local deny" 1 "$d" "KubeadmConfigTemplate/bex-sandbox runs customers' images"

d="$(fixture containerd-egress-link-local)"
yq -i "(select(.kind==\"KubeadmConfigTemplate\" and .metadata.name==\"bex-platform\") | $EGRESS_TABLE) |= sub(\"169.254.0.0/16\", \"169.254.169.254\")" "$d/cluster.yaml"
assert "the platform bootstrap without the link-local deny" 1 "$d" "KubeadmConfigTemplate/bex-platform must deny containerd's cgroup link-local egress"

# Every worker template, in both files, stops before the join when a named
# check fails and lists only forward-secret suites. Each change leaves every
# template, so the tenant ones stay in sync and only these rules can name it.
WORKER_TEMPLATES=(bex-tenant-0 bex-tenant-build bex-tenant-xl bex-tenant-xxl bex-tenant-0-overflow bex-platform bex-sandbox)
worker_case() {
  local label="$1" dir="$2" edit="$3" problem="$4" file name needles=()
  for file in cluster.yaml sandbox-pool.yaml; do
    yq -i "(select(.kind==\"KubeadmConfigTemplate\") | .spec.template.spec) |= ($edit)" "$dir/$file"
  done
  for name in "${WORKER_TEMPLATES[@]}"; do needles+=("KubeadmConfigTemplate/$name $problem"); done
  assert "$label" 1 "$dir" "${needles[@]}"
}
worker_case "worker bootstraps that go on after a failed containerd check" "$(fixture gate-containerd)" \
  '.preKubeadmCommands[] |= sub("(containerd --version .*) \|\| .*", "${1}")' \
  "must stop before the join when its 'containerd --version' check fails"
worker_case "worker bootstraps that only print that the egress table is missing" "$(fixture gate-egress)" \
  '.preKubeadmCommands[] |= sub("(nft list table .*) exit 1; }", "${1} }")' \
  "must stop before the join when its 'nft list table inet bex_containerd_egress' check fails"
worker_case "worker kubelets that offer a static-RSA suite" "$(fixture tls-rsa)" \
  '(.. | select(tag == "!!str" and test("^TLS_ECDHE_"))) |= . + ",TLS_RSA_WITH_AES_128_GCM_SHA256"' \
  "has a TLS_RSA_ cipher suite"

d="$(fixture containerd-1x)"
sed -i.bak -E '/variable "containerd_version"/,/}/ s/default[[:space:]]*=[[:space:]]*"[^"]+"/default = "1.7.22"/' "$d/bex-worker.pkr.hcl"
assert "a containerd 1.x bake" 1 "$d" "packer containerd_version '1.7.22' is not 2.x"

# ── RED (w6/m624): ImageVolume stays on where the helper's image volume runs ──
# The API server drops an image volume's source without the gate, and a kubelet
# without it cannot mount one, so the health-probe helper's pods would fail.
d="$(fixture image-volume-apiserver)"
yq -i '(select(.kind=="KubeadmControlPlane") | .spec.kubeadmConfigSpec.clusterConfiguration.apiServer.extraArgs."feature-gates") = "UserNamespacesSupport=true"' "$d/cluster.yaml"
assert "an API server without ImageVolume" 1 "$d" "KubeadmControlPlane/bex-control-plane .spec.kubeadmConfigSpec.clusterConfiguration.apiServer.extraArgs feature-gates"
d="$(fixture image-volume-tenant-0)"
yq -i '(select(.kind=="KubeadmConfigTemplate" and .metadata.name=="bex-tenant-0") | .spec.template.spec.joinConfiguration.nodeRegistration.kubeletExtraArgs."feature-gates") = "UserNamespacesSupport=true"' "$d/cluster.yaml"
assert "a bex-tenant-0 kubelet without ImageVolume" 1 "$d" "KubeadmConfigTemplate/bex-tenant-0 .spec.template.spec.joinConfiguration.nodeRegistration.kubeletExtraArgs feature-gates"
# A serving pool is found through its taint, not a list: drop the gate from
# xxl alone (the sync check names it too) and the gate check must still name it.
d="$(fixture image-volume-xxl)"
yq -i '(select(.kind=="KubeadmConfigTemplate" and .metadata.name=="bex-tenant-xxl") | .spec.template.spec.joinConfiguration.nodeRegistration.kubeletExtraArgs."feature-gates") = "UserNamespacesSupport=true"' "$d/cluster.yaml"
assert "a serving pool's kubelet without ImageVolume" 1 "$d" "KubeadmConfigTemplate/bex-tenant-xxl .spec.template.spec.joinConfiguration.nodeRegistration.kubeletExtraArgs feature-gates"
d="$(fixture image-volume-cp-kubelet)"
yq -i '(select(.kind=="KubeadmControlPlane") | .spec.kubeadmConfigSpec.joinConfiguration.nodeRegistration.kubeletExtraArgs."feature-gates") = "UserNamespacesSupport=true,ImageVolume=false"' "$d/cluster.yaml"
assert "a control-plane kubelet with ImageVolume=false" 1 "$d" "KubeadmControlPlane/bex-control-plane .spec.kubeadmConfigSpec.joinConfiguration.nodeRegistration.kubeletExtraArgs feature-gates"

# ── RED (t003): the exact production regression measured 2026-08-17 ──────────
d="$(fixture no-toleration)"
yq -i 'del(.spec.template.spec.tolerations)' "$d/gitops/build-image-prewarm.yaml"
assert "prewarm without the build toleration" 1 "$d" "build-image-prewarm does not tolerate bex.co/build-only"

# A toleration for the WRONG taint must not satisfy it — the DaemonSet would
# still never reach a build node.
d="$(fixture wrong-toleration)"
yq -i '.spec.template.spec.tolerations = [{"key":"bex.co/platform","operator":"Equal","value":"true","effect":"NoSchedule"}]' \
  "$d/gitops/build-image-prewarm.yaml"
assert "prewarm tolerating the wrong taint" 1 "$d" "build-image-prewarm does not tolerate bex.co/build-only"

# A keyless Exists toleration legitimately matches every taint (log-shipper's
# shape) — the guard must accept it rather than demanding one literal spelling.
d="$(fixture exists-toleration)"
yq -i '.spec.template.spec.tolerations = [{"operator":"Exists"}]' "$d/gitops/build-image-prewarm.yaml"
assert "prewarm with a keyless Exists toleration" 0 "$d"

# ── RED (w33/m984): the ready copy goes to the build pools, all and only ─────
MD_LABEL='.spec.template.metadata.labels."node.cluster.x-k8s.io/build"'
d="$(fixture ready-copy-missing)"
rm "$d/gitops/native-ready.yaml"
assert "no ready copy" 1 "$d" "native-ready.yaml missing"
d="$(fixture ready-copy-untolerating)"
yq -i 'del(.spec.template.spec.tolerations)' "$d/gitops/native-ready.yaml"
assert "a ready copy that cannot reach build nodes" 1 "$d" "native-ready does not tolerate bex.co/build-only"
d="$(fixture ready-copy-everywhere)"
yq -i 'del(.spec.template.spec.nodeSelector."node.cluster.x-k8s.io/build")' "$d/gitops/native-ready.yaml"
assert "a ready copy on every tenant node" 1 "$d" "want one node.cluster.x-k8s.io label"
d="$(fixture ready-copy-image)"
yq -i '.spec.template.spec.containers[0].image = "busybox:1"' "$d/gitops/native-ready.yaml"
assert "a ready copy held by another image" 1 "$d" "not the builds' own BuildKit image"
d="$(fixture ready-copy-unlabelled-pool)"
yq -i "(select(.kind==\"MachineDeployment\" and .metadata.name==\"bex-tenant-lg\") | $MD_LABEL) |= \"no\"" "$d/cluster.yaml"
assert "a build pool without the ready copy" 1 "$d" "They must be one set"
d="$(fixture ready-copy-serving-pool)"
yq -i "(select(.kind==\"MachineDeployment\" and .metadata.name==\"bex-tenant-0\") | $MD_LABEL) = \"true\"" "$d/cluster.yaml"
assert "a serving pool with the ready copy" 1 "$d" "They must be one set"

# ── RED (w33/m984): the labels builds prefer are on the build pools ──────────
MD_LARGE='.spec.template.metadata.labels."node.cluster.x-k8s.io/build-large"'
d="$(fixture no-large-build-pool)"
yq -i "del(select(.kind==\"MachineDeployment\") | $MD_LARGE)" "$d/cluster.yaml"
assert "no pool with the label builds prefer first" 1 "$d" "the pools that carry it are []"
d="$(fixture large-serving-pool)"
yq -i "(select(.kind==\"MachineDeployment\" and .metadata.name==\"bex-tenant-0\") | $MD_LARGE) = \"true\"" "$d/cluster.yaml"
assert "a serving pool builds would prefer" 1 "$d" "all of them build pools"

# ── RED (t003): a drifted prewarm image warms the wrong bytes ────────────────
d="$(fixture drifted-image)"
yq -i '(.spec.template.spec.containers[] | select(.name == "buildkit") | .image) = "moby/buildkit:v0.29.0"' \
  "$d/gitops/build-image-prewarm.yaml"
assert "prewarm image drifted from defaultBuildkitImage" 1 "$d" "but builds run"

# ── The floor is composed, not a constant ───────────────────────────────────
# floor_line echoes the guard's own arithmetic line for a fixture.
floor_line() {
  OVERLAY_FILE="$1/cluster.yaml" SANDBOX_OVERLAY_FILE="$1/sandbox-pool.yaml" GITOPS_BASE_DIR="$1/gitops" TIERS_FILE="$1/tiers.yaml" "$SCRIPT" 2>/dev/null | grep 'build request.*DaemonSet floor'
}
d="$(fixture floor-composition)"
canonical="$(floor_line "$d")"
case "$canonical" in
  *"DaemonSet floor 194Mi"*"build-image-prewarm native-ready log-shipper"*) echo "ok: floor sums every tolerating DaemonSet (8Mi + 8Mi + 128Mi + 50Mi off-repo sidecar)" ;;
  *) echo "FAIL: unexpected floor composition: $canonical" >&2; fails=$((fails + 1)) ;;
esac
# A DaemonSet that stops tolerating the taint must take its ENTIRE contribution
# with it — including the chart sidecar allowance it is the reason for. A global
# sidecar constant would leave 50Mi of a DaemonSet that is no longer there.
yq -i '.spec.source.helm.values |= (from_yaml | .controller.tolerations = [] | to_yaml)' "$d/gitops/log-shipper.yaml"
without="$(floor_line "$d")"
case "$without" in
  *"DaemonSet floor 16Mi"*) echo "ok: an untolerating DaemonSet leaves the floor entirely (sidecar allowance included)" ;;
  *) echo "FAIL: floor kept part of a DaemonSet that no longer tolerates the taint: $without" >&2; fails=$((fails + 1)) ;;
esac

# ── RED (t004): the hint erodes below the floor ──────────────────────────────
d="$(fixture low-hint)"
yq -i '(select(.kind == "MachineDeployment" and .metadata.name == "bex-tenant-burst")
        | .metadata.annotations."capacity.cluster-autoscaler.kubernetes.io/memory") = "7G"' "$d/cluster.yaml"
assert "build pool hint below the floor" 1 "$d" "is BELOW the"

# ── RED (t004): the floor grows into the hint from the DaemonSet side ────────
# This is the erosion path the milestone was written for: nothing about the
# pools changed, a DaemonSet simply got hungrier.
d="$(fixture fat-daemonset)"
yq -i '(.spec.template.spec.containers[] | select(.name == "buildkit") | .resources.requests.memory) = "2Gi"' \
  "$d/gitops/build-image-prewarm.yaml"
assert "tolerating DaemonSet request grows past the margin" 1 "$d" "is BELOW the"

# ── RED (t004): simulation must stay conservative ────────────────────────────
d="$(fixture optimistic-hint)"
yq -i '(select(.kind == "MachineDeployment" and .metadata.name == "bex-tenant-burst")
        | .metadata.annotations."capacity.cluster-autoscaler.kubernetes.io/memory") = "9G"' "$d/cluster.yaml"
assert "CA hint above measured allocatable" 1 "$d" "EXCEEDS measured allocatable"

# ── RED (t004): an unmeasured server type may not become a build pool ────────
d="$(fixture unmeasured-type)"
# A Kubernetes roll keeps the previous template alongside the active one.
N="$(yq -N 'select(.kind == "MachineDeployment" and .metadata.name == "bex-tenant-burst") | .spec.template.spec.infrastructureRef.name' "$d/cluster.yaml")" \
yq -i '(select(.kind == "HCloudMachineTemplate" and .metadata.name == strenv(N))
        | .spec.template.spec.type) = "cax31"' "$d/cluster.yaml"
assert "build pool on an unmeasured server type" 1 "$d" "unmeasured server type"

# ── RED: the dedicated build pool disappears entirely ────────────────────────
d="$(fixture no-build-pool)"
yq -i '(select(.kind == "MachineDeployment")
        | .metadata.annotations) |= with_entries(select(.key != "capacity.cluster-autoscaler.kubernetes.io/taints"))' \
  "$d/cluster.yaml"
assert "no MachineDeployment registers the build taint" 1 "$d" "the dedicated build pool"

# ── RED (w9/159, w33/041): a pool back on the kubelet's default image GC ─────
d="$(fixture image-gc-default)"
yq -i 'del(select(.kind == "KubeadmConfigTemplate" and .metadata.name == "bex-tenant-xl") | .spec.template.spec.joinConfiguration.nodeRegistration.kubeletExtraArgs.image-gc-high-threshold)' "$d/cluster.yaml"
assert "xl pool without the early image GC" 1 "$d" "bex-tenant-xl image-gc-high/low-threshold"
d="$(fixture image-gc-new-pool)"
yq 'select(.kind == "KubeadmConfigTemplate" and .metadata.name == "bex-platform") | .metadata.name = "bex-new"
  | del(.spec.template.spec.joinConfiguration.nodeRegistration.kubeletExtraArgs.image-gc-high-threshold)' "$d/cluster.yaml" >"$d/new.yaml"
{ echo "---"; cat "$d/new.yaml"; } >>"$d/cluster.yaml" && rm "$d/new.yaml"
assert "a new pool without the early image GC" 1 "$d" "bex-new image-gc-high/low-threshold is 'null/55'"
# The sandbox pool's args are a list of names and values (w33/041).
sandbox_args='select(.kind == "KubeadmConfigTemplate" and .metadata.name == "bex-sandbox") | .spec.template.spec.joinConfiguration.nodeRegistration.kubeletExtraArgs'
d="$(fixture image-gc-sandbox-default)"
yq -i "del($sandbox_args | .[] | select(.name == \"image-gc-high-threshold\"))" "$d/sandbox-pool.yaml"
assert "sandbox pool without the early image GC" 1 "$d" "bex-sandbox image-gc-high/low-threshold is 'null/55'"
d="$(fixture image-gc-sandbox-low)"
yq -i "($sandbox_args | .[] | select(.name == \"image-gc-low-threshold\") | .value) = \"80\"" "$d/sandbox-pool.yaml"
assert "sandbox pool with the default low threshold" 1 "$d" "bex-sandbox image-gc-high/low-threshold is '70/80'"

d="$(fixture image-gc-platform-default)"
yq -i 'del(select(.kind == "KubeadmConfigTemplate" and .metadata.name == "bex-platform") | .spec.template.spec.joinConfiguration.nodeRegistration.kubeletExtraArgs.image-gc-high-threshold)' "$d/cluster.yaml"
assert "platform pool without the early image GC" 1 "$d" "bex-platform image-gc-high/low-threshold"

# ── RED (w8-routine/m1001): a tenant pool whose pods hold 65,536 ids ─────────
# Silent until a customer's build or service gives a file an owner above
# 65,535; a length the kubelet refuses is worse, since no node of the pool joins.
kct() { printf '(select(.kind == "KubeadmConfigTemplate" and .metadata.name == "%s") | .spec.template.spec)' "$1"; }
ids_file='.files[] | select(.path == "/etc/kubernetes/patches/kubeletconfiguration+merge.yaml")'
for pool in $(yq -N 'select(.kind == "KubeadmConfigTemplate" and .spec.template.spec.joinConfiguration.nodeRegistration.kubeletExtraArgs."node-labels" == "*bex.co/pool=tenant*") | .metadata.name' "$OVERLAY_SRC"); do
  d="$(fixture "ids-default-$pool")"
  yq -i "del($(kct "$pool") | $ids_file)" "$d/cluster.yaml"
  assert "$pool on the kubelet's default id length" 1 "$d" "KubeadmConfigTemplate/$pool gives a pod 'default' ids"
done
# kubeadm reads the file only from the directory its joinConfiguration names.
d="$(fixture ids-patch-unread)"
yq -i "del($(kct bex-tenant-xl) | .joinConfiguration.patches)" "$d/cluster.yaml"
assert "an id length kubeadm never reads" 1 "$d" "KubeadmConfigTemplate/bex-tenant-xl gives a pod 'default' ids"
d="$(fixture ids-new-pool)"
yq 'select(.kind == "KubeadmConfigTemplate" and .metadata.name == "bex-tenant-0") | .metadata.name = "bex-new" | del(.spec.template.spec.joinConfiguration.patches)' "$d/cluster.yaml" >"$d/new.yaml"
{ echo "---"; cat "$d/new.yaml"; } >>"$d/cluster.yaml" && rm "$d/new.yaml"
assert "a new tenant pool on the default id length" 1 "$d" "KubeadmConfigTemplate/bex-new gives a pod 'default' ids"
# A kubelet refuses each of these at its start: a multiple of 65,536 that does
# not divide 2^32, and one that fits fewer than max-pods times.
for ids in 25165824 33554432; do
  d="$(fixture "ids-$ids")"
  ids="$ids" yq -i "($(kct bex-tenant-0) | $ids_file | .content) = \"userNamespaces: {idsPerPod: \" + strenv(ids) + \"}\"" "$d/cluster.yaml"
  assert "an id length of $ids" 1 "$d" "KubeadmConfigTemplate/bex-tenant-0's kubelet would not start: idsPerPod $ids"
done

# ── RED (w2/m250): the dedicated serving pools ──────────────────────────────
# Each failure mode is silent in production: an untainted pool fills with small
# tiers and never returns to zero, a warm floor bills forever, and a tier that
# outgrows its pool (or never had one) sits Pending with no scale-up.
d="$(fixture serving-taint-dropped)"
yq -i 'del(select(.kind == "KubeadmConfigTemplate" and .metadata.name == "bex-tenant-xl") | .spec.template.spec.joinConfiguration.nodeRegistration.taints)' "$d/cluster.yaml"
assert "xl pool bootstrap without its taint" 1 "$d" "whose registered taints are []"

d="$(fixture serving-taint-hint-dropped)"
yq -i '(select(.kind == "MachineDeployment" and .metadata.name == "bex-tenant-xxl") | .metadata.annotations) |= with_entries(select(.key != "capacity.cluster-autoscaler.kubernetes.io/taints"))' "$d/cluster.yaml"
assert "xxl pool without its scale-from-zero taint hint" 1 "$d" "bex-tenant-xxl scale-from-zero taints hint is ''"

d="$(fixture serving-warm-floor)"
yq -i '(select(.kind == "MachineDeployment" and .metadata.name == "bex-tenant-xl") | .metadata.annotations."cluster.x-k8s.io/cluster-api-autoscaler-node-group-min-size") = "1"' "$d/cluster.yaml"
assert "xl pool kept warm at min 1" 1 "$d" "bex-tenant-xl min-size is '1'"

d="$(fixture serving-max-raised)"
yq -i '(select(.kind == "MachineDeployment" and .metadata.name == "bex-tenant-xxl") | .metadata.annotations."cluster.x-k8s.io/cluster-api-autoscaler-node-group-max-size") = "3"' "$d/cluster.yaml"
assert "xxl pool above its approved max" 1 "$d" "bex-tenant-xxl max-size is '3' (want 2"

d="$(fixture serving-label-dropped)"
yq -i '(select(.kind == "KubeadmConfigTemplate" and .metadata.name == "bex-tenant-xxl") | .spec.template.spec.joinConfiguration.nodeRegistration.kubeletExtraArgs."node-labels") = "bex.co/pool=tenant"' "$d/cluster.yaml"
assert "xxl pool bootstrap without its node label" 1 "$d" "node-labels are 'bex.co/pool=tenant'"

d="$(fixture serving-bootstrap-drift)"
yq -i '(select(.kind == "KubeadmConfigTemplate" and .metadata.name == "bex-tenant-xl") | .spec.template.spec.preKubeadmCommands) += ["echo drift"]' "$d/cluster.yaml"
assert "xl pool bootstrap drifted from bex-tenant-0" 1 "$d" "KubeadmConfigTemplate 'bex-tenant-xl' (bex-tenant-xl) differs from bex-tenant-0"

d="$(fixture build-bootstrap-drift)"
yq -i '(select(.kind == "KubeadmConfigTemplate" and .metadata.name == "bex-tenant-build") | .spec.template.spec.joinConfiguration.nodeRegistration.kubeletExtraArgs."max-pods") = "110"' "$d/cluster.yaml"
assert "build pool bootstrap drifted from bex-tenant-0" 1 "$d" "KubeadmConfigTemplate bex-tenant-build differs from bex-tenant-0"

# A tier that outgrows its pool, one routed to a pool that does not exist, and
# one left on bex-tenant-0 that never fit it (pro-max: pro-plus fits a cx43
# since w22/m1229).
d="$(fixture tier-outgrows-pool)"
yq -i '(.compute.tiers[] | select(.id == "pro-max") | .memory) = "40Gi"' "$d/tiers.yaml"
assert "pro-max grown past the cx53 pool" 1 "$d" "tier pro-max (4 CPU / 40Gi) no longer fits its serving pool bex-tenant-xl"

d="$(fixture tier-routed-to-small-pool)"
yq -i '(.compute.tiers[] | select(.id == "pro-ultra") | .servingPool) = "xl"' "$d/tiers.yaml"
assert "pro-ultra routed to the 32 GB pool" 1 "$d" "tier pro-ultra (8 CPU / 32Gi) no longer fits its serving pool bex-tenant-xl"

# bex-tenant-0 is cx43 (8 vCPU / 16 GB) since w22/m1229, where pro-plus
# (4 CPU / 8Gi) fits; pro-max's 16Gi still does not.
d="$(fixture tier-unrouted)"
yq -i 'del(.compute.tiers[] | select(.id == "pro-max") | .servingPool)' "$d/tiers.yaml"
assert "pro-max left on bex-tenant-0" 1 "$d" "tier pro-max (4 CPU / 16Gi) no longer fits the standard serving pool bex-tenant-0"

d="$(fixture tier-unknown-pool)"
yq -i '(.compute.tiers[] | select(.id == "pro-max") | .servingPool) = "xxxl"' "$d/tiers.yaml"
assert "a tier routed to a pool no MachineDeployment provides" 1 "$d" "routes tiers to serving pool 'xxxl'"

d="$(fixture serving-hint-optimistic)"
yq -i '(select(.kind == "MachineDeployment" and .metadata.name == "bex-tenant-xl") | .metadata.annotations."capacity.cluster-autoscaler.kubernetes.io/memory") = "34G"' "$d/cluster.yaml"
assert "xl pool CA memory hint above its allocatable" 1 "$d" "bex-tenant-xl (cx53) CA memory hint 34G EXCEEDS"

d="$(fixture serving-no-disk-hint)"
yq -i '(select(.kind == "MachineDeployment" and .metadata.name == "bex-tenant-xxl") | .metadata.annotations) |= with_entries(select(.key != "capacity.cluster-autoscaler.kubernetes.io/ephemeral-disk"))' "$d/cluster.yaml"
assert "xxl pool without an ephemeral-disk hint" 1 "$d" "tier pro-ultra requests 32Gi ephemeral-storage"

# ── RED (w6/143): Hetzner's 10-server spread placement group cap ─────────────
# The 11th server in a spread group is refused at Hetzner while the autoscaler
# counts its Machine as capacity, so a pool ceiling the group cannot hold is
# silent. Production hit exactly the first case on 2026-11-18.
d="$(fixture burst-back-in-tenant-0)"
# The template the pool runs on, not a name: w5/m1151 rolled the pool onto a
# new template, and an edit to the one it left changed nothing.
N="$(yq -N 'select(.kind == "MachineDeployment" and .metadata.name == "bex-tenant-burst") | .spec.template.spec.infrastructureRef.name' "$d/cluster.yaml")" \
yq -i '(select(.kind == "HCloudMachineTemplate" and .metadata.name == strenv(N)) | .spec.template.spec.placementGroupName) = "tenant-0"' "$d/cluster.yaml"
assert "burst pool shares tenant-0 with bex-tenant-0 and lg" 1 "$d" "placement group tenant-0 needs 11 servers"

d="$(fixture tenant-0-past-its-group)"
yq -i '(select(.kind == "MachineDeployment" and .metadata.name == "bex-tenant-0") | .metadata.annotations."cluster.x-k8s.io/cluster-api-autoscaler-node-group-max-size") = "9"' "$d/cluster.yaml"
assert "bex-tenant-0 max 9 beside lg leaves no rollout surge" 1 "$d" "placement group tenant-0 needs 10 servers"

d="$(fixture sandbox-counts-by-replicas)"
yq -i '(select(.kind == "MachineDeployment" and .metadata.name == "bex-sandbox") | .spec.replicas) = 4' "$d/sandbox-pool.yaml"
assert "sandbox replicas fill tenant-large" 1 "$d" "placement group tenant-large needs 10 servers"

# ── RED (w22/m1229): bex-tenant-0 stays in tenant-0 on one Primary IP ────────
# Both slips pass every other check: a pool outside the group still fits its
# tiers, and the legacy list still exempts lg's dual-stack template, which sits
# in tenant-0 on the same server type.
d="$(fixture tenant-0-outside-its-group)"
N="$(yq -N 'select(.kind == "MachineDeployment" and .metadata.name == "bex-tenant-0") | .spec.template.spec.infrastructureRef.name' "$d/cluster.yaml")" \
yq -i 'del(select(.kind == "HCloudMachineTemplate" and .metadata.name == strenv(N)) | .spec.template.spec.placementGroupName)' "$d/cluster.yaml"
assert "bex-tenant-0 on a template in no placement group" 1 "$d" "bex-tenant-0's HCloudMachineTemplate 'bex-tenant-0-k135-cx43-ipv4' is in placement group 'none'"
d="$(fixture tenant-0-dual-stack)"
yq -i '(select(.kind == "MachineDeployment" and .metadata.name == "bex-tenant-0") | .spec.template.spec.infrastructureRef.name) = "bex-tenant-lg-k135-cx43"' "$d/cluster.yaml"
assert "bex-tenant-0 back on a dual-stack template" 1 "$d" "bex-tenant-0's HCloudMachineTemplate 'bex-tenant-lg-k135-cx43' is in placement group 'tenant-0' with publicNetwork enableIPv4 'null', enableIPv6 'null'"

d="$(fixture undeclared-group)"
yq -i 'del(select(.kind == "HetznerCluster") | .spec.hcloudPlacementGroups[] | select(.name == "tenant-build"))' "$d/cluster.yaml"
assert "a pool in a placement group the cluster does not declare" 1 "$d" "uses placement group 'tenant-build', which the HetznerCluster does not declare"

# ── RED (w22/m1230): bex-tenant-0 is held at eight cx43 ──────────────────────
# Each slip lets the pool hand back a node, or leaves a missing one unbuilt,
# with nothing else turning red: the autoscaler is happy anywhere in [min, max].
d="$(fixture tenant-0-elastic-again)"
yq -i '(select(.kind == "MachineDeployment" and .metadata.name == "bex-tenant-0") | .metadata.annotations."cluster.x-k8s.io/cluster-api-autoscaler-node-group-min-size") = "7"' "$d/cluster.yaml"
assert "bex-tenant-0 min below eight" 1 "$d" "bex-tenant-0 is fixed at eight cx43 (want min=8 max=8" "got min=7 max=8"
d="$(fixture tenant-0-floor-not-enforced)"
yq -i 'del(.extraArgs.enforce-node-group-min-size)' "$d/autoscaler-values.yaml"
assert "autoscaler that leaves a pool below its min" 1 "$d" "autoscaler enforce-node-group-min-size is ''"
d="$(fixture tenant-0-refusal-never-retried)"
yq -i '(select(.kind == "MachineHealthCheck" and .metadata.name == "bex-tenant-0-joining-ready-10m") | .spec.remediationTemplate) = {"apiVersion": "infrastructure.cluster.x-k8s.io/v1beta1", "kind": "HCloudRemediationTemplate", "name": "worker-remediation-request"}' "$d/cluster.yaml"
assert "bex-tenant-0's joining check back on CAPH's remediation" 1 "$d" "bex-tenant-0-joining-ready-10m remediates through 'HCloudRemediationTemplate'"

# ── RED (w22/m1231): the overflow pool grows past the eight and hands back ───
# Each slip is silent: without its taint every tenant pod lands on the pool and
# pins it, without its taint hint the autoscaler starts nodes nothing can use,
# without the utilization option no node is handed back while in use, under
# another nodepool no health check, drain-guard or fence covers it.
OVERFLOW_MD='select(.kind == "MachineDeployment" and .metadata.name == "bex-tenant-0-overflow")'
d="$(fixture overflow-gone)"
yq -i "del($OVERFLOW_MD)" "$d/cluster.yaml"
assert "no overflow pool" 1 "$d" "MachineDeployment bex-tenant-0-overflow is gone"
d="$(fixture overflow-untainted)"
yq -i '(select(.kind == "KubeadmConfigTemplate" and .metadata.name == "bex-tenant-0-overflow") | .spec.template.spec.joinConfiguration.nodeRegistration.taints) |= map(select(.effect != "NoSchedule"))' "$d/cluster.yaml"
assert "overflow nodes that register no NoSchedule taint" 1 "$d" "bootstraps from KubeadmConfigTemplate 'bex-tenant-0-overflow' whose registered taints are"
d="$(fixture overflow-no-taint-hint)"
yq -i "($OVERFLOW_MD | .metadata.annotations) |= with_entries(select(.key != \"capacity.cluster-autoscaler.kubernetes.io/taints\"))" "$d/cluster.yaml"
assert "overflow pool without its taint hint" 1 "$d" "capacity.cluster-autoscaler.kubernetes.io/taints\" is ''"
d="$(fixture overflow-warm)"
yq -i "($OVERFLOW_MD | .metadata.annotations.\"cluster.x-k8s.io/cluster-api-autoscaler-node-group-min-size\") = \"1\"" "$d/cluster.yaml"
assert "overflow pool kept warm at min 1" 1 "$d" "node-group-min-size\" is '1' (want '0'"
d="$(fixture overflow-never-handed-back)"
yq -i "($OVERFLOW_MD | .metadata.annotations) |= with_entries(select(.key != \"cluster.x-k8s.io/autoscaling-options-scaledownutilizationthreshold\"))" "$d/cluster.yaml"
assert "overflow pool at the default utilization threshold" 1 "$d" "scaledownutilizationthreshold\" is '' (want '1.0'"
d="$(fixture overflow-own-nodepool)"
yq -i "($OVERFLOW_MD | .spec.template.metadata.labels.nodepool) = \"bex-tenant-0-overflow\"" "$d/cluster.yaml"
assert "overflow Machines outside bex-tenant-0's nodepool" 1 "$d" ".spec.template.metadata.labels.nodepool is 'bex-tenant-0-overflow' (want 'bex-tenant-0'"
d="$(fixture overflow-on-cx)"
yq -i '(select(.kind == "HCloudMachineTemplate" and .metadata.name == "bex-tenant-0-overflow-k135-cpx42-ipv4") | .spec.template.spec.placementGroupName) = "tenant-0"' "$d/cluster.yaml"
assert "overflow pool in tenant-0" 1 "$d" "want type cpx42 in spread group tenant-overflow"
d="$(fixture overflow-bootstrap-drift)"
yq -i '(select(.kind == "KubeadmConfigTemplate" and .metadata.name == "bex-tenant-0-overflow") | .spec.template.spec.preKubeadmCommands) += ["echo drift"]' "$d/cluster.yaml"
assert "overflow pool bootstrap drifted from bex-tenant-0" 1 "$d" "KubeadmConfigTemplate 'bex-tenant-0-overflow' (bex-tenant-0-overflow) differs from bex-tenant-0"
d="$(fixture tenant-0-slow-provision)"
yq -i '(select(.kind == "MachineDeployment" and .metadata.name == "bex-tenant-0") | .metadata.annotations) |= with_entries(select(.key != "cluster.x-k8s.io/autoscaling-options-maxnodeprovisiontime"))' "$d/cluster.yaml"
assert "bex-tenant-0 at the default 15m provision time" 1 "$d" "bex-tenant-0 autoscaling-options-maxnodeprovisiontime is ''"

# The rest of ADR053 § Overflow onto cpx, one drift each. A higher max spends
# past the user's ceiling, another type or snapshot is a node unlike the eight,
# a NoSchedule taint alone lets the scheduler prefer an overflow node over room
# on the eight, the default 15m provision time lets bex-tenant-0's joining
# check recreate a refused server first, an undeclared spread group is a
# server CAPH can never place, and a hint below a standard tier's request
# leaves that tier Pending with no scale-up.
OVERFLOW_HMT='select(.kind == "HCloudMachineTemplate" and .metadata.name == "bex-tenant-0-overflow-k135-cpx42-ipv4")'
d="$(fixture overflow-over-ceiling)"
yq -i "($OVERFLOW_MD | .metadata.annotations.\"cluster.x-k8s.io/cluster-api-autoscaler-node-group-max-size\") = \"5\"" "$d/cluster.yaml"
assert "overflow pool past its max of 3" 1 "$d" "node-group-max-size\" is '5' (want '3'"
d="$(fixture overflow-on-cx43)"
yq -i "($OVERFLOW_HMT | .spec.template.spec.type) = \"cx43\"" "$d/cluster.yaml"
assert "overflow pool on cx43" 1 "$d" "HCloudMachineTemplate 'bex-tenant-0-overflow-k135-cpx42-ipv4' is 'cx43 tenant-overflow"
d="$(fixture overflow-other-snapshot)"
yq -i "($OVERFLOW_HMT | .spec.template.spec.imageName) = \"bex-worker-k8s-1-35-r20990101\"" "$d/cluster.yaml"
assert "overflow pool on another snapshot than bex-tenant-0" 1 "$d" "is 'cpx42 tenant-overflow bex-worker-k8s-1-35-r20990101' (want type cpx42 in spread group tenant-overflow on bex-tenant-0's snapshot"
d="$(fixture overflow-no-prefer)"
yq -i '(select(.kind == "KubeadmConfigTemplate" and .metadata.name == "bex-tenant-0-overflow") | .spec.template.spec.joinConfiguration.nodeRegistration.taints) |= map(select(.effect != "PreferNoSchedule"))' "$d/cluster.yaml"
assert "overflow nodes that register no PreferNoSchedule taint" 1 "$d" "whose registered taints are [{\"key\":\"bex.co/overflow\",\"value\":\"true\",\"effect\":\"NoSchedule\"}] (want exactly"
d="$(fixture overflow-slow-provision)"
yq -i "($OVERFLOW_MD | .metadata.annotations) |= with_entries(select(.key != \"cluster.x-k8s.io/autoscaling-options-maxnodeprovisiontime\"))" "$d/cluster.yaml"
assert "overflow pool at the default 15m provision time" 1 "$d" "bex-tenant-0-overflow .metadata.annotations.\"cluster.x-k8s.io/autoscaling-options-maxnodeprovisiontime\" is '' (want '5m'"
d="$(fixture overflow-group-undeclared)"
yq -i '(select(.kind == "HetznerCluster") | .spec.hcloudPlacementGroups) |= map(select(.name != "tenant-overflow"))' "$d/cluster.yaml"
assert "overflow pool in a spread group the HetznerCluster does not declare" 1 "$d" "bex-tenant-0-overflow (bex-tenant-0-overflow-k135-cpx42-ipv4) uses placement group 'tenant-overflow', which the HetznerCluster does not declare"
d="$(fixture overflow-small-cpu-hint)"
yq -i "($OVERFLOW_MD | .metadata.annotations.\"capacity.cluster-autoscaler.kubernetes.io/cpu\") = \"1\"" "$d/cluster.yaml"
assert "overflow pool whose cpu hint fits no pro instance" 1 "$d" "tier pro (2 CPU / 4Gi) no longer fits the overflow pool bex-tenant-0-overflow (cpx42)"
d="$(fixture overflow-no-disk-hint)"
yq -i "($OVERFLOW_MD | .metadata.annotations) |= with_entries(select(.key != \"capacity.cluster-autoscaler.kubernetes.io/ephemeral-disk\"))" "$d/cluster.yaml"
assert "overflow pool without its ephemeral-disk hint" 1 "$d" "tier standard requests 4Gi ephemeral-storage but bex-tenant-0-overflow's CA ephemeral-disk hint is ''"

# ── RED (codex-security round 18, CWE-494): the gVisor trust anchor ──────────
# runsc is the kernel boundary for hostile tenant sandboxes. These cases prove
# the guard turns red on every path back to trusting the release origin.
d="$(fixture gvisor-cofetch)"
sed -i.bak 's|"${GVURL}/gvisor-x86_64.tar.gz"|"${GVURL}/gvisor-x86_64.tar.gz" "${GVURL}/gvisor-x86_64.tar.gz.sha512"|' "$d/sandbox-pool.yaml" && rm "$d/sandbox-pool.yaml.bak"
assert "gVisor checksum co-fetched from the release origin" 1 "$d" "must not co-fetch gVisor checksum"

d="$(fixture gvisor-unpinned)"
sed -i.bak 's|GVISOR_SHA512=[0-9a-f]\{128\};|GVISOR_SHA512=;|' "$d/sandbox-pool.yaml" && rm "$d/sandbox-pool.yaml.bak"
assert "gVisor pinned digest removed" 1 "$d" "must pin exactly one gVisor SHA-512 digest"

d="$(fixture gvisor-gate-unverified)"
sed -i.bak 's#echo "$GVISOR_SHA512  /tmp/gvisor-x86_64.tar.gz" | sha512sum -c - &&#true \&\&#' "$d/sandbox-pool.yaml" && rm "$d/sandbox-pool.yaml.bak"
assert "the gate no longer verifies the gVisor archive before the join" 1 "$d" "again in the gate before the join"

d="$(fixture gvisor-default-raw-sockets)"
yq -i '(select(.kind=="KubeadmConfigTemplate" and .metadata.name=="bex-sandbox") | .spec.template.spec.preKubeadmCommands[] | select(test("> /etc/containerd/runsc.toml"))) |= sub("overlay2 = .none.", "overlay2 = \"none\"\n  net-raw = \"true\"")' "$d/sandbox-pool.yaml"
assert "raw sockets on the default runsc handler" 1 "$d" "default runsc handler must write"

d="$(fixture gvisor-docker-flag-lost)"
sed -i.bak 's|allow-packet-socket-write = "true"|allow-packet-socket-write = "false"|' "$d/sandbox-pool.yaml" && rm "$d/sandbox-pool.yaml.bak"
assert "the Docker handler without packet-socket writes (Docker 28)" 1 "$d" "runsc-docker handler must write"

for case in "runsc.toml default runsc" "runsc-docker.toml runsc-docker"; do
  d="$(fixture "gvisor-tmpfs-${case%% *}")"
  sed -i.bak "\\#> /etc/containerd/${case%% *}#s|internal-tmpfs = \"false\"|internal-tmpfs = \"true\"|" "$d/sandbox-pool.yaml" && rm "$d/sandbox-pool.yaml.bak"
  assert "gVisor's own tmpfs back on /tmp in ${case%% *} (w4/m1209)" 1 "$d" "${case#* } handler must write"
done

d="$(fixture gvisor-arch-fail-open)"
sed -i.bak 's|test "$ARCH" = x86_64 \&\& ||' "$d/sandbox-pool.yaml" && rm "$d/sandbox-pool.yaml.bak"
assert "gVisor non-x86_64 bootstrap no longer fails closed" 1 "$d" "fail closed on a non-x86_64 architecture"

d="$(fixture gvisor-latest)"
sed -i.bak -E 's#GVURL="[^"]*"#GVURL="https://github.com/bex-co/gvisor/releases/latest/download"#' "$d/sandbox-pool.yaml" && rm "$d/sandbox-pool.yaml.bak"
assert "gVisor downloaded from the mutable latest channel" 1 "$d" "exactly one versioned"

d="$(fixture gvisor-upstream-latest)"
sed -i.bak -E 's#GVURL="[^"]*"#GVURL="https://storage.googleapis.com/gvisor/releases/release/latest/${ARCH}"#' "$d/sandbox-pool.yaml" && rm "$d/sandbox-pool.yaml.bak"
assert "gVisor downloaded from upstream's mutable latest channel" 1 "$d" "exactly one versioned"

# ── RED (round 18, runtime proof): tampered binary + matching tampered
# same-origin checksum must STILL fail against the repository-pinned digest ──
# The extracted production command is run with a stub wget serving tampered
# bytes from a fake origin; a stub uname makes the x86_64 gate portable.
d="$tmp/bootstrap-tamper"
mkdir -p "$d/bin" "$d/www" "$d/work"
mkdir -p "$d/tree/gvisor-bin"
printf 'tampered-by-compromised-origin' > "$d/tree/runsc"
printf 'tampered-shim' > "$d/tree/containerd-shim-runsc-v1"
tar -czf "$d/www/gvisor-x86_64.tar.gz" -C "$d/tree" runsc containerd-shim-runsc-v1 gvisor-bin
# The compromised origin serves checksums matching its own tampered bytes —
# this pair is exactly what the retired same-origin verification accepted.
( cd "$d/www" && sha256sum gvisor-x86_64.tar.gz > gvisor-x86_64.tar.gz.sha256 )
# It takes the flags the command passes: before -T, the stub copied nothing,
# the command slept through its five retries (150 s) and failed for want of a
# file, not for its digest (w37/m1143).
cat > "$d/bin/wget" <<'EOF'
#!/usr/bin/env bash
while [ $# -gt 0 ]; do
  case "$1" in
    -q) shift ;;
    -T) shift 2 ;;
    -*) echo "stub wget: unexpected flag $1" >&2; exit 2 ;;
    *) cp "$BEX_FAKE_ORIGIN/${1##*/}" . || exit 1; shift ;;
  esac
done
EOF
cat > "$d/bin/uname" <<'EOF'
#!/usr/bin/env bash
[ "$1" = "-m" ] && echo x86_64 || echo fixture
EOF
chmod +x "$d/bin/wget" "$d/bin/uname"
gvisor_cmd="$(yq -N 'select(.kind=="KubeadmConfigTemplate" and .metadata.name=="bex-sandbox") | .spec.template.spec.preKubeadmCommands[]' "$SANDBOX_SRC" | grep '^ARCH=')"
mkdir -p "$d/installed"
gvisor_cmd="$(printf '%s' "$gvisor_cmd" | sed -e "s|cd /tmp|cd '$d/work'|" -e "s|/usr/local/bin/|'$d/installed/'|")"
set +e
( PATH="$d/bin:$PATH" BEX_FAKE_ORIGIN="$d/www" bash -c "$gvisor_cmd" ) >/dev/null 2>&1
tamper_rc=$?
set -e
if [ "$tamper_rc" -eq 0 ] || [ -e "$d/installed/runsc" ]; then
  echo "FAIL: tampered gVisor binaries passed the repository-pinned digest check" >&2
  fails=$((fails + 1))
elif ! cmp -s "$d/work/gvisor-x86_64.tar.gz" "$d/www/gvisor-x86_64.tar.gz"; then
  echo "FAIL: the bootstrap command never fetched the tampered archive, so its digest check went unexercised (exit $tamper_rc)" >&2
  fails=$((fails + 1))
else
  echo "ok: tampered gVisor binaries + tampered same-origin checksum fail against the pinned digests (exit $tamper_rc)"
fi
# Control: the tampered pair MUST satisfy the retired same-origin comparison —
# otherwise this case proves nothing about the hole being closed. (Runs in the
# fake origin itself, which is what a compromised bucket would serve.)
if ( cd "$d/www" && test "$(sha256sum gvisor-x86_64.tar.gz | awk '{print $1}')" = "$(awk '{print $1}' gvisor-x86_64.tar.gz.sha256)" ); then
  echo "ok: control — the same-origin checksum comparison accepts the tampered pair (the hole being closed)"
else
  echo "FAIL: control — tampered bytes must match their own tampered checksum" >&2
  fails=$((fails + 1))
fi

# ── RED (w4/m717): tenant image-pull proxy activator and platform isolation ──
d="$(fixture image-proxy-dropped)"
yq -i '(select(.kind=="KubeadmConfigTemplate" and .metadata.name=="bex-tenant-0") | .spec.template.spec.preKubeadmCommands) |= map(select(test("bex-image-proxy-activate") | not))' "$d/cluster.yaml"
assert "tenant bootstrap without non-blocking image-proxy activator" 1 "$d" "KubeadmConfigTemplate/bex-tenant-0 must start bex-image-proxy-activate.service with --no-block"

d="$(fixture image-proxy-on-platform)"
yq -i '(select(.kind=="KubeadmConfigTemplate" and .metadata.name=="bex-platform") | .spec.template.spec.preKubeadmCommands) += ["systemctl start --no-block bex-image-proxy-activate.service"]' "$d/cluster.yaml"
assert "platform template must not depend on tenant image-pull proxy" 1 "$d" "KubeadmConfigTemplate/bex-platform must NOT depend on the tenant image-pull proxy"

# ── RED (w10/m779): a joined node is remediated in 2 minutes, a joining one in 10 ──
d="$(fixture joined-check-slow)"
yq -i '(select(.kind=="MachineHealthCheck" and .metadata.name=="bex-tenant-0-joined-ready-2m") | .spec.unhealthyConditions[].timeout) = "600s"' "$d/cluster.yaml"
assert "a joined check that waits 600s" 1 "$d" "bex-tenant-0's MachineHealthChecks are not the joining/joined split"
d="$(fixture joined-check-unbounded)"
yq -i '(select(.kind=="MachineHealthCheck" and .metadata.name=="bex-tenant-xl-joined-ready-2m") | .spec.maxUnhealthy) = "100%"' "$d/cluster.yaml"
assert "a joined check that reboots a whole pool at once" 1 "$d" "bex-tenant-xl's MachineHealthChecks are not the joining/joined split"
d="$(fixture joining-check-overlaps)"
yq -i 'del(select(.kind=="MachineHealthCheck" and .metadata.name=="bex-platform-joining-ready-10m") | .spec.selector.matchExpressions)' "$d/cluster.yaml"
assert "a joining check that also selects joined Machines" 1 "$d" "bex-platform's MachineHealthChecks are not the joining/joined split"
d="$(fixture retired-check)"
yq -i '(select(.kind=="MachineHealthCheck" and .metadata.name=="bex-control-plane-ready-10m") | .metadata.name) = "bex-control-plane-unhealthy-5m"' "$d/cluster.yaml"
assert "a retired MachineHealthCheck name" 1 "$d" "retired MachineHealthCheck names are back"

# ── RED (w41/m15): a tenant node containerd cannot pull on is replaced, two at most ──
activator='.spec.template.spec.files[] | select(.path == "/usr/local/sbin/bex-image-proxy-activate.sh") | .content'
d="$(fixture pull-probe-dropped)"
yq -i "(select(.kind==\"KubeadmConfigTemplate\" and .metadata.name==\"bex-tenant-xl\") | $activator) |= sub(\"(?s)\n# w41/m15.*\", \"\n\")" "$d/cluster.yaml"
assert "a tenant activator that never asks containerd to pull" 1 "$d" \
  "KubeadmConfigTemplate/bex-tenant-xl's bex-image-proxy-activate.sh must pull through the proxy with ctr" \
  "KubeadmConfigTemplate/bex-tenant-xl's bex-image-proxy-activate.sh differs from bex-tenant-0's"
d="$(fixture pull-probe-admin)"
yq -i "(select(.kind==\"KubeadmConfigTemplate\") | $activator) |= sub(\"/etc/kubernetes/kubelet.conf\", \"/etc/kubernetes/admin.conf\")" "$d/cluster.yaml"
assert "a condition written with other credentials than the kubelet's" 1 "$d" \
  "KubeadmConfigTemplate/bex-tenant-0's bex-image-proxy-activate.sh must pull through the proxy with ctr (the snapshot has no crictl) and write BexImagePullReady with the kubelet's credentials"
d="$(fixture pull-probe-crictl)"
yq -i "(select(.kind==\"KubeadmConfigTemplate\") | $activator) |= sub(\"version >/dev/null\", \"version >/dev/null && crictl info >/dev/null\")" "$d/cluster.yaml"
assert "a probe that calls crictl, which the snapshot does not have" 1 "$d" \
  "KubeadmConfigTemplate/bex-tenant-xxl's bex-image-proxy-activate.sh must pull through the proxy with ctr (the snapshot has no crictl)"
d="$(fixture pull-probe-drift)"
yq -i "(select(.kind==\"KubeadmConfigTemplate\" and .metadata.name==\"bex-tenant-xxl\") | $activator) |= sub(\"sleep 10\", \"sleep 30\")" "$d/cluster.yaml"
assert "tenant activators that drift apart" 1 "$d" "KubeadmConfigTemplate/bex-tenant-xxl's bex-image-proxy-activate.sh differs from bex-tenant-0's"
d="$(fixture pull-check-dropped)"
yq -i '(select(.kind=="MachineHealthCheck" and .metadata.name=="bex-tenant-lg-joined-ready-2m") | .spec.unhealthyConditions) |= map(select(.type != "BexImagePullReady"))' "$d/cluster.yaml"
assert "a tenant joined check that ignores BexImagePullReady" 1 "$d" "bex-tenant-lg's MachineHealthChecks are not the joining/joined split"
d="$(fixture pull-check-joining)"
yq -i '(select(.kind=="MachineHealthCheck" and .metadata.name=="bex-tenant-0-joining-ready-10m") | .spec.unhealthyConditions) += [{"type": "BexImagePullReady", "status": "False", "timeout": "300s"}]' "$d/cluster.yaml"
assert "BexImagePullReady on a joining check, whose 100% would replace every new node" 1 "$d" "bex-tenant-0's MachineHealthChecks are not the joining/joined split"
d="$(fixture pull-check-platform)"
yq -i '(select(.kind=="MachineHealthCheck" and .metadata.name=="bex-platform-joined-ready-2m") | .spec.unhealthyConditions) += [{"type": "BexImagePullReady", "status": "False", "timeout": "300s"}]' "$d/cluster.yaml"
assert "BexImagePullReady on the platform pool, which boots without the proxy" 1 "$d" "bex-platform's MachineHealthChecks are not the joining/joined split"

# ── A one-minor hop lands in stages (w5/m974 t004) ───────────────────────────
# The bake, the control plane and each pool move in separate commits, because a
# change under the overlay reconciles production at once. Every stage must pass,
# and the states a hop must never reach must fail. Explicit versions keep these
# cases independent of the version the repository runs today.
selector() { echo "bex-worker-k8s-$(echo "$1" | cut -d. -f1)-$(echo "$1" | cut -d. -f2)"; }
# set_bake <dir> <version>: what a bake commit moves together.
set_bake() {
  local dir="$1" v="$2" sel
  sel="$(selector "$v")"
  sed -i.bak -E "/variable \"kubernetes_version\"/,/}/ s/default[[:space:]]*=[[:space:]]*\"[^\"]+\"/default = \"$v\"/" "$dir/bex-worker.pkr.hcl"
  sed -i.bak -E "/variable \"kubelet_release_tag\"/,/}/ s#default[[:space:]]*=[[:space:]]*\"[^\"]+\"#default = \"bex-kubelet/v$v-cri-records.1\"#" "$dir/bex-worker.pkr.hcl"
  sed -i.bak -E "/variable \"image_name\"/,/}/ s/default[[:space:]]*=[[:space:]]*\"[^\"]+\"/default = \"$sel\"/" "$dir/bex-worker.pkr.hcl"
  printf 'KUBERNETES_VERSION=%s\nIMAGE_NAME=%s\n' "$v" "$sel" >"$dir/release.conf"
  sed -i.bak "s/^ARG KUBERNETES_VERSION=.*/ARG KUBERNETES_VERSION=v$v/" "$dir/framing/Dockerfile"
}
# set_runc <dir> <version>: the runc the control plane's bootstrap checks for.
set_runc() { EXPORT="export RUNC=$2" yq -i '(select(.kind=="KubeadmControlPlane") | .spec.kubeadmConfigSpec.preKubeadmCommands[] | select(test("^export RUNC="))) = strenv(EXPORT)' "$1/cluster.yaml"; }
# bake_runc <dir> <version>: the recipe's runc.
bake_runc() { sed -i.bak -E "/variable \"runc_version\"/,/}/ s/default[[:space:]]*=[[:space:]]*\"[^\"]+\"/default = \"$2\"/" "$1/bex-worker.pkr.hcl"; }
# set_stage <dir> <version> <kind> [name] [file]: one workload's version, its
# template's selector and, for the control plane, its bootstrap assertions.
set_stage() {
  local dir="$1" v="$2" kind="$3" name="${4:-}" file="$1/${5:-cluster.yaml}" infra
  if [ "$kind" = KubeadmControlPlane ]; then
    infra="$(yq -N 'select(.kind=="KubeadmControlPlane") | .spec.machineTemplate.infrastructureRef.name' "$file")"
    V="v$v" yq -i '(select(.kind=="KubeadmControlPlane") | .spec.version) = strenv(V)' "$file"
    EXPORT="export KUBERNETES_VERSION=\$(echo v$v | sed 's/^v//')" \
      yq -i '(select(.kind=="KubeadmControlPlane") | .spec.kubeadmConfigSpec.preKubeadmCommands[] | select(test("^export KUBERNETES_VERSION="))) = strenv(EXPORT)' "$file"
    set_runc "$dir" "$(sed -n '/variable "runc_version"/,/}/ s/.*default *= *"\(.*\)"/\1/p' "$dir/bex-worker.pkr.hcl")"
  else
    infra="$(N="$name" yq -N 'select(.kind=="MachineDeployment" and .metadata.name==strenv(N)) | .spec.template.spec.infrastructureRef.name' "$file")"
    N="$name" V="v$v" yq -i '(select(.kind=="MachineDeployment" and .metadata.name==strenv(N)) | .spec.template.spec.version) = strenv(V)' "$file"
  fi
  N="$infra" S="$(selector "$v")" yq -i '(select(.kind=="HCloudMachineTemplate" and .metadata.name==strenv(N)) | .spec.template.spec.imageName) = strenv(S)' "$file"
  # A fallback boots its cx template's snapshot (w22/m1235), so the pair moves together.
  N="$infra" S="$(selector "$v")" yq -i '(select(.kind=="HCloudMachineTemplate" and .metadata.annotations."bex.co/returns-to"==strenv(N)) | .spec.template.spec.imageName) = strenv(S)' "$file"
}
# set_fleet <dir> <version>: the control plane and every pool of both overlays.
set_fleet() {
  local dir="$1" v="$2" md
  set_stage "$dir" "$v" KubeadmControlPlane
  for md in $(yq -N 'select(.kind=="MachineDeployment") | .metadata.name' "$dir/cluster.yaml"); do set_stage "$dir" "$v" MachineDeployment "$md"; done
  set_stage "$dir" "$v" MachineDeployment bex-sandbox sandbox-pool.yaml
}
set_autoscaler() { T="$2" yq -i '(.spec.sources[0].helm.parameters[] | select(.name == "image.tag") | .value) = strenv(T)' "$1/autoscaler.yaml"; }

d="$(fixture hop-bake-only)"
set_bake "$d" 1.35.12; set_fleet "$d" 1.34.9; set_autoscaler "$d" v1.34.5
assert "hop stage 1: the bake leads, every workload on the previous minor" 0 "$d"
d="$(fixture hop-control-plane)"
set_bake "$d" 1.35.12; set_fleet "$d" 1.34.9; set_autoscaler "$d" v1.34.5
set_stage "$d" 1.35.12 KubeadmControlPlane
assert "hop stage 2: the control plane ahead of every pool" 0 "$d"
d="$(fixture hop-canary)"
set_bake "$d" 1.35.12; set_fleet "$d" 1.34.9; set_autoscaler "$d" v1.35.3
set_stage "$d" 1.35.12 KubeadmControlPlane; set_stage "$d" 1.35.12 MachineDeployment bex-tenant-burst
assert "hop stage 3: the burst canary and the autoscaler follow the control plane" 0 "$d"
d="$(fixture hop-converged)"
set_bake "$d" 1.35.12; set_fleet "$d" 1.35.12; set_autoscaler "$d" v1.35.3
assert "hop stage 4: every workload converged on the bake" 0 "$d"

d="$(fixture hop-two-minors)"
set_bake "$d" 1.36.8; set_fleet "$d" 1.34.9; set_autoscaler "$d" v1.34.5
assert "a bake two minors ahead of the fleet" 1 "$d" "one minor at a time"
d="$(fixture hop-control-plane-behind)"
set_bake "$d" 1.35.12; set_fleet "$d" 1.34.9; set_autoscaler "$d" v1.35.3
set_stage "$d" 1.35.12 MachineDeployment bex-tenant-burst
assert "a pool ahead of the control plane" 1 "$d" "already runs 1.35.12: a kubelet must never be newer than its API server"
d="$(fixture hop-sandbox-ahead)"
set_bake "$d" 1.35.12; set_fleet "$d" 1.34.9; set_autoscaler "$d" v1.34.5
set_stage "$d" 1.35.12 MachineDeployment bex-sandbox sandbox-pool.yaml
assert "the sandbox pool ahead of the control plane" 1 "$d" "MachineDeployment/bex-sandbox already runs 1.35.12"
d="$(fixture hop-wrong-selector)"
set_bake "$d" 1.35.12; set_fleet "$d" 1.34.9; set_autoscaler "$d" v1.34.5
N="$(yq -N 'select(.kind=="MachineDeployment" and .metadata.name=="bex-tenant-0") | .spec.template.spec.infrastructureRef.name' "$d/cluster.yaml")" \
  yq -i '(select(.kind=="HCloudMachineTemplate" and .metadata.name==strenv(N)) | .spec.template.spec.imageName) = "bex-worker-k8s-1-35"' "$d/cluster.yaml"
assert "a pool on the next minor's snapshot before its version moves" 1 "$d" "MachineDeployment/bex-tenant-0 runs Kubernetes 1.34.9 on HCloudMachineTemplate"
d="$(fixture hop-two-releases)"
set_bake "$d" 1.35.12; set_fleet "$d" 1.34.9; set_autoscaler "$d" v1.34.5
set_stage "$d" 1.34.8 MachineDeployment bex-tenant-lg
assert "two releases of the previous minor" 1 "$d" "the previous minor's snapshot carries one release"
d="$(fixture hop-selector-behind-bake)"
set_bake "$d" 1.35.12; set_fleet "$d" 1.34.9; set_autoscaler "$d" v1.34.5
printf 'KUBERNETES_VERSION=1.35.12\nIMAGE_NAME=bex-worker-k8s-1-34\n' >"$d/release.conf"
assert "a bake that would relabel the previous minor's selector" 1 "$d" "is not bex-worker-k8s-1-35"
d="$(fixture hop-kubelet-behind-bake)"
set_bake "$d" 1.35.12; set_fleet "$d" 1.34.9; set_autoscaler "$d" v1.34.5
sed -i.bak -E '/variable "kubelet_release_tag"/,/}/ s#default[[:space:]]*=[[:space:]]*"[^"]+"#default = "bex-kubelet/v1.34.9-cri-records.1"#' "$d/bex-worker.pkr.hcl"
assert "a bake that keeps the previous minor's patched kubelet" 1 "$d" "release bex-kubelet/v1.34.9-cri-records.1) does not match the baked Kubernetes v1.35.12"
d="$(fixture kubelet-without-the-probe-patch)"
sed -i.bak 's# /tmp/kubelet-probe-first-answer.patch$##' "$d/framing/Dockerfile"
assert "a kubelet built without the health check's patch" 1 "$d" "must apply kubelet-probe-first-answer.patch"
d="$(fixture kubelet-without-the-log-patch)"
: >"$d/framing/kubelet-cri-records.patch"
assert "a kubelet whose log patch is empty" 1 "$d" "must apply kubelet-cri-records.patch"
d="$(fixture hop-bootstrap-behind)"
set_bake "$d" 1.35.12; set_fleet "$d" 1.34.9; set_autoscaler "$d" v1.34.5
set_stage "$d" 1.35.12 KubeadmControlPlane
EXPORT="export KUBERNETES_VERSION=\$(echo v1.34.9 | sed 's/^v//')" \
  yq -i '(select(.kind=="KubeadmControlPlane") | .spec.kubeadmConfigSpec.preKubeadmCommands[] | select(test("^export KUBERNETES_VERSION="))) = strenv(EXPORT)' "$d/cluster.yaml"
assert "a control plane whose bootstrap still asserts the previous release" 1 "$d" "the control-plane bootstrap exports KUBERNETES_VERSION '1.34.9' but the KubeadmControlPlane runs '1.35.12'"
d="$(fixture hop-retired-line)"
set_bake "$d" 1.32.13; set_fleet "$d" 1.31.14; set_autoscaler "$d" v1.31.5
assert "a hop that keeps workloads on the retired 1.31 line" 1 "$d" "above 1.31"

# ── A newer runc waits in the recipe for the snapshot that carries it ────────
# An edit to the control plane's RUNC replaces its nodes, so only the recipe
# moves before a bake (w8-routine/642). Once the control plane boots the
# recipe's own snapshot, the two pins must agree.
d="$(fixture runc-waits-for-the-bake)"
bake_runc "$d" 1.5.10; set_runc "$d" 1.5.9
assert "a newer runc in the recipe, the control plane on an earlier snapshot" 0 "$d"
d="$(fixture runc-behind-the-fleet)"
bake_runc "$d" 1.5.9; set_runc "$d" 1.5.10
assert "a recipe whose runc is older than the fleet's" 1 "$d" "runc version drift — packer '1.5.9' != overlay '1.5.10'"
d="$(fixture runc-rolled-without-its-pin)"
bake_runc "$d" 1.5.10; set_stage "$d" 1.35.12 KubeadmControlPlane; set_runc "$d" 1.5.9
assert "a control plane on the recipe's snapshot that asserts the earlier runc" 1 "$d" "runc version drift — packer '1.5.10' != overlay '1.5.9'"
d="$(fixture containerd-leads)"
sed -i.bak -E '/variable "containerd_version"/,/}/ s/default[[:space:]]*=[[:space:]]*"[^"]+"/default = "2.99.0"/' "$d/bex-worker.pkr.hcl"
assert "a recipe whose containerd leads the fleet's" 1 "$d" "containerd version drift — packer '2.99.0'"

# ── RED (w9/m1192): the unreachable-node toleration and bex-api's hold agree ──
# bex-api holds an unreachable node's instances for nodeUnreachableHold; the
# API server evicts them after default-unreachable-toleration-seconds. A drift
# either way records a node still away as nothing, or evicts inside the hold.
d="$(fixture unreachable-toleration-drift)"
yq -i '(select(.kind=="KubeadmControlPlane") | .spec.kubeadmConfigSpec.clusterConfiguration.apiServer.extraArgs."default-unreachable-toleration-seconds") = "60"' "$d/cluster.yaml"
assert "a toleration that no longer matches bex-api's hold" 1 "$d" "default-unreachable-toleration-seconds is '60'"
d="$(fixture node-grace-lowered)"
yq -i '(select(.kind=="KubeadmControlPlane") | .spec.kubeadmConfigSpec.clusterConfiguration.controllerManager.extraArgs."node-monitor-grace-period") = "40s"' "$d/cluster.yaml"
assert "a lowered node-monitor-grace-period" 1 "$d" "node-monitor-grace-period '40s' is below"
d="$(fixture node-grace-raised)"
yq -i '(select(.kind=="KubeadmControlPlane") | .spec.kubeadmConfigSpec.clusterConfiguration.controllerManager.extraArgs."node-monitor-grace-period") = "1m30s"' "$d/cluster.yaml"
assert "a raised node-monitor-grace-period" 0 "$d"

# ── RED (w5/m1151): a worker template takes one Primary IP ───────────────────
# CAPH allocates a public IPv4 and IPv6 unless publicNetwork says otherwise, and
# Hetzner refused a surge node at 38 of 40 Primary IPs. Each red case edits one
# template; the dual-stack ones that predate the rule stay valid untouched.
ipv4_only='select(.kind=="HCloudMachineTemplate" and .metadata.name=="bex-tenant-burst-k135-cx33-build-ipv4")'
d="$(fixture public-network-dropped)"
yq -i "del($ipv4_only | .spec.template.spec.publicNetwork)" "$d/cluster.yaml"
assert "a new worker template without publicNetwork" 1 "$d" "HCloudMachineTemplate/bex-tenant-burst-k135-cx33-build-ipv4 has publicNetwork enableIPv4 'null', enableIPv6 'null'"
d="$(fixture public-ipv6-enabled)"
yq -i "($ipv4_only | .spec.template.spec.publicNetwork.enableIPv6) = true" "$d/cluster.yaml"
assert "a new worker template that keeps its IPv6 Primary IP" 1 "$d" "enableIPv4 'true', enableIPv6 'true'"
d="$(fixture public-ipv4-defaulted)"
yq -i "del($ipv4_only | .spec.template.spec.publicNetwork.enableIPv4)" "$d/cluster.yaml"
assert "a new worker template that leaves IPv4 to CAPH's default" 1 "$d" "enableIPv4 'null', enableIPv6 'false'"
d="$(fixture public-ipv4-disabled)"
yq -i "($ipv4_only | .spec.template.spec.publicNetwork.enableIPv4) = false" "$d/cluster.yaml"
assert "a new worker template with no public IPv4 (no egress)" 1 "$d" "enableIPv4 'false', enableIPv6 'false'"
d="$(fixture public-network-sandbox)"
yq -i 'del(select(.kind=="HCloudMachineTemplate" and .metadata.name=="bex-sandbox-k135-cpx42-ipv4") | .spec.template.spec.publicNetwork)' "$d/sandbox-pool.yaml"
assert "a new sandbox template without publicNetwork" 1 "$d" "HCloudMachineTemplate/bex-sandbox-k135-cpx42-ipv4 has publicNetwork"

# The sandbox pool runs one IPv4-only cx53 in tenant-large (w22/m1232). Its
# cpx42 templates stay as the stock-out fallback, chosen in the cluster: git
# never points the pool at either (w22/m1235).
sandbox_md='select(.kind=="MachineDeployment" and .metadata.name=="bex-sandbox") | .spec.template.spec.infrastructureRef.name'
sandbox_cx53='select(.kind=="HCloudMachineTemplate" and .metadata.name=="bex-sandbox-k135-cx53-ipv4") | .spec.template.spec'
d="$(fixture sandbox-back-on-cpx42)"
yq -i "($sandbox_md) = \"bex-sandbox-k135-cpx42\"" "$d/sandbox-pool.yaml"
assert "the sandbox pool back on its dual-stack cpx42" 1 "$d" "bex-sandbox's HCloudMachineTemplate 'bex-sandbox-k135-cpx42' is type 'cpx42' in placement group 'tenant-large' with publicNetwork enableIPv4 'null', enableIPv6 'null' (want cx53"
d="$(fixture sandbox-on-cpx42-ipv4)"
yq -i "($sandbox_md) = \"bex-sandbox-k135-cpx42-ipv4\"" "$d/sandbox-pool.yaml"
assert "git naming the sandbox pool's cpx42 fallback" 1 "$d" "'bex-sandbox-k135-cpx42-ipv4' is type 'cpx42' in placement group 'tenant-large' with publicNetwork enableIPv4 'true', enableIPv6 'false'" \
  "bex-sandbox names its fallback HCloudMachineTemplate 'bex-sandbox-k135-cpx42-ipv4' (cpx42) in git: name bex-sandbox-k135-cx53-ipv4"
d="$(fixture sandbox-on-cx43)"
yq -i "($sandbox_cx53 | .type) = \"cx43\"" "$d/sandbox-pool.yaml"
assert "the sandbox pool on a cx43, whose disk its images outgrew" 1 "$d" "is type 'cx43' in placement group 'tenant-large'"
d="$(fixture sandbox-dual-stack)"
yq -i "($sandbox_cx53 | .publicNetwork.enableIPv6) = true" "$d/sandbox-pool.yaml"
assert "the sandbox pool on a cx53 that keeps its IPv6 Primary IP" 1 "$d" "is type 'cx53' in placement group 'tenant-large' with publicNetwork enableIPv4 'true', enableIPv6 'true'"
d="$(fixture sandbox-out-of-group)"
yq -i "del($sandbox_cx53 | .placementGroupName)" "$d/sandbox-pool.yaml"
assert "the sandbox pool outside every spread group" 1 "$d" "is type 'cx53' in placement group 'none'"
d="$(fixture sandbox-template-missing)"
yq -i "($sandbox_md) = \"bex-sandbox-k135-cx53\"" "$d/sandbox-pool.yaml"
assert "the sandbox pool pointing at a template no overlay declares" 1 "$d" "'bex-sandbox-k135-cx53' is type 'none'"
# HCloudMachineTemplate.Spec is immutable: CAPH's webhook refuses an edit to
# the live dual-stack templates, so the fix is a new name, never this.
d="$(fixture public-network-in-place)"
yq -i '(select(.kind=="HCloudMachineTemplate" and .metadata.name=="bex-tenant-burst-k135-cx33-build") | .spec.template.spec.publicNetwork) = {"enableIPv4": true, "enableIPv6": false}' "$d/cluster.yaml"
assert "a live dual-stack template edited in place" 1 "$d" "HCloudMachineTemplate/bex-tenant-burst-k135-cx33-build predates w5/m1151 and is live"
d="$(fixture dual-stack-list-stale)"
yq -i 'select((.kind=="HCloudMachineTemplate" and .metadata.name=="bex-tenant-xxl-k135-ccx43") | not)' "$d/cluster.yaml"
assert "an exemption left behind by a removed template" 1 "$d" "names HCloudMachineTemplate/bex-tenant-xxl-k135-ccx43, which no overlay declares"
# The control plane is out of the rule's scope: a new control-plane template
# without publicNetwork passes, with the KubeadmControlPlane pointed at it.
d="$(fixture public-network-control-plane)"
yq -i '(select(.kind=="HCloudMachineTemplate" and .metadata.name=="bex-control-plane-k135") | .metadata.name) = "bex-control-plane-k136"' "$d/cluster.yaml"
yq -i '(select(.kind=="KubeadmControlPlane") | .spec.machineTemplate.infrastructureRef.name) = "bex-control-plane-k136"' "$d/cluster.yaml"
yq -i '(select(.kind=="HCloudMachineTemplate" and .metadata.name=="bex-control-plane-cpx32-k135") | .metadata.annotations."bex.co/returns-to") = "bex-control-plane-k136"' "$d/cluster.yaml"
assert "a new dual-stack control-plane template" 0 "$d"

# The control plane runs cx33 (w22/m1232). cpx32 is its stock-out fallback,
# chosen in the cluster while git keeps naming cx33 (w22/m1235), and the 4 GB
# cx23 is below a member's working set.
kcp_ref='select(.kind=="KubeadmControlPlane") | .spec.machineTemplate.infrastructureRef.name'
d="$(fixture control-plane-back-on-cpx32)"
yq -i "($kcp_ref) = \"bex-control-plane-cpx32-k135\"" "$d/cluster.yaml"
assert "git naming the control plane's cpx32 fallback" 1 "$d" "control-plane template 'bex-control-plane-cpx32-k135' uses 'cpx32' (want cx33" \
  "bex-control-plane names its fallback HCloudMachineTemplate 'bex-control-plane-cpx32-k135' (cpx32) in git: name bex-control-plane-k135"
d="$(fixture control-plane-on-cx23)"
yq -i '(select(.kind=="HCloudMachineTemplate" and .metadata.name=="bex-control-plane-k135") | .spec.template.spec.type) = "cx23"' "$d/cluster.yaml"
assert "the control plane on the 4 GB cx23" 1 "$d" "control-plane template 'bex-control-plane-k135' uses 'cx23' (want cx33"

# ── w22/m1235: git names each pool's cx template; a fallback names it ───────
# During a stock-out a pool runs its cpx fallback, chosen in the cluster, and
# the cx-return CronJob moves it back to the template the fallback's
# bex.co/returns-to names. Git never names the fallback for the pool.
cp_fallback='select(.kind=="HCloudMachineTemplate" and .metadata.name=="bex-control-plane-cpx32-k135")'
sb_fallback='select(.kind=="HCloudMachineTemplate" and .metadata.name=="bex-sandbox-k135-cpx42-ipv4")'
returns_to='.metadata.annotations."bex.co/returns-to"'
d="$(fixture pair-target-missing)"
yq -i "($cp_fallback | $returns_to) = \"bex-control-plane-k136\"" "$d/cluster.yaml"
assert "a fallback that returns to a template its file does not declare" 1 "$d" "bex-control-plane-cpx32-k135 names bex-control-plane-k136 in bex.co/returns-to, which"
d="$(fixture pair-target-in-other-file)"
yq -i "($sb_fallback | $returns_to) = \"bex-tenant-xl-k135-cx53-ipv4\"" "$d/sandbox-pool.yaml"
assert "a fallback that returns to a template in another file" 1 "$d" "bex-sandbox-k135-cpx42-ipv4 names bex-tenant-xl-k135-cx53-ipv4 in bex.co/returns-to, which"
d="$(fixture pair-target-not-cx)"
yq -i "($sb_fallback | $returns_to) = \"bex-sandbox-k135-cpx42\"" "$d/sandbox-pool.yaml"
assert "a fallback that returns to another cpx" 1 "$d" "names bex-sandbox-k135-cpx42 in bex.co/returns-to, whose type cpx42 is not cx"
d="$(fixture pair-source-is-cx)"
yq -i '(select(.kind=="HCloudMachineTemplate" and .metadata.name=="bex-tenant-0-k135-cx33-ipv4") | .metadata.annotations."bex.co/returns-to") = "bex-tenant-0-k135-cx43-ipv4"' "$d/cluster.yaml"
assert "a cx template that names a return" 1 "$d" "bex-tenant-0-k135-cx33-ipv4 is a cx33 and names bex-tenant-0-k135-cx43-ipv4"
d="$(fixture pair-other-image)"
yq -i "($sb_fallback | .spec.template.spec.imageName) = \"bex-worker-k8s-1-35-r20990101\"" "$d/sandbox-pool.yaml"
assert "a fallback on another snapshot than its cx template" 1 "$d" "bex-sandbox-k135-cpx42-ipv4 boots bex-worker-k8s-1-35-r20990101 but bex-sandbox-k135-cx53-ipv4"
d="$(fixture pair-other-group)"
yq -i "($cp_fallback | .spec.template.spec.placementGroupName) = \"platform\"" "$d/cluster.yaml"
assert "a fallback in another spread group than its cx template" 1 "$d" "bex-control-plane-cpx32-k135 is in spread group platform but bex-control-plane-k135"
d="$(fixture pair-other-network)"
yq -i '(select(.kind=="HCloudMachineTemplate" and .metadata.name=="bex-sandbox-k135-cpx42") | .metadata.annotations."bex.co/returns-to") = "bex-sandbox-k135-cx53-ipv4"' "$d/sandbox-pool.yaml"
assert "a dual-stack fallback that returns to an IPv4-only template" 1 "$d" "bex-sandbox-k135-cpx42 has publicNetwork null but bex-sandbox-k135-cx53-ipv4"
d="$(fixture pair-target-shared)"
yq -i '(select(.kind=="HCloudMachineTemplate" and .metadata.name=="bex-control-plane-cpx32-k135") | .metadata.name) = "bex-control-plane-cpx32-k135-b"' "$d/cluster.yaml"
cat >>"$d/cluster.yaml" <<'YAML'
---
apiVersion: infrastructure.cluster.x-k8s.io/v1beta1
kind: HCloudMachineTemplate
metadata:
  name: bex-control-plane-cpx32-k135
  namespace: bex-capi
  annotations:
    bex.co/returns-to: bex-control-plane-k135
spec:
  template:
    spec:
      imageName: bex-worker-k8s-1-35-r20261218
      placementGroupName: control-plane
      type: cpx32
YAML
assert "two fallbacks that return to one cx template" 1 "$d" "bex-control-plane-cpx32-k135-b and bex-control-plane-cpx32-k135 in"
d="$(fixture lg-on-unpaired-cpx)"
yq -i '(select(.kind=="HCloudMachineTemplate" and .metadata.name=="bex-tenant-lg-k135-cx43-ipv4") | .spec.template.spec.type) = "cpx42"' "$d/cluster.yaml"
yq -i '(select(.kind=="MachineDeployment" and .metadata.name=="bex-tenant-lg") | .spec.template.spec.infrastructureRef.name) = "bex-tenant-lg-k135-cx43-ipv4"' "$d/cluster.yaml"
assert "a worker pool on a cpx template in git" 1 "$d" "bex-tenant-lg names HCloudMachineTemplate 'bex-tenant-lg-k135-cx43-ipv4' (cpx42), which is not cx"

# ── No check pipes its text into `grep -q` ───────────────────────────────────
# The race clusterapi-validate.sh's header describes lost about one match in 600
# on a busy Linux machine, and failed a case on a check it never touched.
if piped="$(grep -nE '^[^#]*(echo|printf|yq|jq) .*[|] *grep -[a-zA-Z]*q|^ *[|] *grep -[a-zA-Z]*q' "$SCRIPT")"; then
  echo "FAIL: clusterapi-validate.sh pipes a check into grep -q; read the text from a here-string:" >&2
  printf '%s\n' "$piped" >&2
  fails=$((fails + 1))
else
  echo "ok: no check pipes its text into grep -q"
fi

report_cases

# ── GREEN: the real tree, with no overrides at all ───────────────────────────
if "$SCRIPT" >/dev/null 2>&1; then
  echo "ok: real tree passes end-to-end"
else
  echo "FAIL: real tree — clusterapi-validate.sh is red on the canonical repo" >&2
  fails=$((fails + 1))
fi

if [ "$fails" -eq 0 ]; then
  echo "PASS: clusterapi-validate.sh build-pool + serving-pool guards (red and green proven)"
else
  echo "FAIL: $fails case(s)" >&2
  exit 1
fi

#!/usr/bin/env bash
# shellcheck disable=SC2154 # hint assigns the variable it is named
# Structural guard for the CAPH overlay — pure client-side, no cluster (w1/m36 t007).
# The baked-worker-image win (w1/m36) is only preserved if a future template edit
# can't silently reintroduce the ~350MB of scale-up-hot-path downloads, and a
# staged roll (tenant pool baked before the platform pool) can't leave a pool in
# a broken half-state. This asserts, over
# infra/clusterapi/overlays/hetzner-caph/cluster.yaml + the packer bake:
#   1. per worker MachineDeployment, the node image and its preKubeadmCommands are
#      CONSISTENT — a versioned baked snapshot must carry NO runtime
#      download / images-pull / trimmed-apt line, and an ubuntu-24.04 pool MUST
#      still download its runtime at boot (else its nodes come up with no runtime).
#      Any other imageName is rejected.
#   2. the platform pool floor stays at three nodes — prod OpenBao has three
#      required-anti-affinity Raft members, so a two-node floor is not viable.
#   3. the packer bake (infra/packer/bex-worker.pkr.hcl) installs no trimmed package.
#   4. the packer containerd/runc pins MATCH the overlay — the bake and the
#      download-at-boot pools must stay in lockstep.
#   5. every CAPI workload runs the Packer Kubernetes pin or, mid-hop, the
#      previous minor's release, on its own minor's snapshot; the control plane
#      never trails a pool, and the retired 1.31-or-older line cannot return.
#   6. the dedicated serving pools (w2/m250) route every compute tier to a
#      pool it fits, stay tainted and cold at zero, and bootstrap in sync
#      with bex-tenant-0 (as the build pools' template must too).
#   7. the sandbox pool's gVisor runtime (codex-security round 18, CWE-494) is
#      verified against SHA-512 digests pinned in this repository — never a
#      checksum co-fetched from the release origin — and fails closed on any
#      non-x86_64 architecture.
#   8. the API server's unreachable-node toleration equals bex-api's hold of an
#      unreachable node's instances, and the node grace period is never lowered
#      below Kubernetes' default (w9/m1192).
#   9. every worker HCloudMachineTemplate newer than w5/m1151 takes one Hetzner
#      Primary IP (IPv4 only), and the dual-stack ones it lists stay unedited.
#  10. .github/workflows/app-cluster.yml runs one at a time in a concurrency
#      group no other workflow joins, so an older commit never applies last.
#  11. git names each pool's cx template, and every cpx fallback names the cx
#      template whose pool may run it during a stock-out (w22/m1235).
# Run locally before pushing overlay/packer changes; CI runs it via
# .github/workflows/clusterapi-validate.yml.
# Requires: yq v4.
set -euo pipefail

# A check reads its text from a here-string (`grep -q … <<<"$text"`), never
# through a pipe. grep -q exits at its first match, and under pipefail the
# writer it leaves behind can die of SIGPIPE, so a match reads as a miss.
cd "$(dirname "$0")/.."
. scripts/ops/lib/require-bash.sh
require_bash 4

# Non-interactive shells can miss the local toolchain. Preserve an explicit
# PATH choice and diagnose a missing parser before any YAML comparisons.
if ! command -v yq >/dev/null 2>&1 && [[ -n ${HOME:-} && -x "$HOME/.local/toolchains/bin/yq" ]]; then
  export PATH="$PATH:$HOME/.local/toolchains/bin"
fi
if ! command -v yq >/dev/null 2>&1 || ! [[ "$(yq --version 2>/dev/null)" =~ version[[:space:]]v?4\. ]]; then
  echo "clusterapi-validate: yq v4 is required" >&2
  exit 2
fi

# Overridable so scripts/clusterapi-validate.test.sh can drive the build-pool
# guards below against mutated fixture copies and prove they turn red.
OVERLAY="${OVERLAY_FILE:-infra/clusterapi/overlays/hetzner-caph/cluster.yaml}"
GITOPS_BASE="${GITOPS_BASE_DIR:-deploy/gitops/base}"
OPERATOR_CONFIG="${OPERATOR_CONFIG_DIR:-lego/operator/config}"
BUILD_SOURCE="${BUILD_SOURCE_FILE:-lego/operator/internal/build/build.go}"
SANDBOX_OVERLAY="${SANDBOX_OVERLAY_FILE:-infra/clusterapi/overlays/hetzner-caph/sandbox-pool.yaml}"
PACKER="${PACKER_FILE:-infra/packer/bex-worker.pkr.hcl}"
APP_CLUSTER_WORKFLOW="${APP_CLUSTER_WORKFLOW_FILE:-.github/workflows/app-cluster.yml}"
WORKFLOWS="${WORKFLOWS_DIR:-.github/workflows}"
SNAPSHOT_WORKFLOW=".github/workflows/snapshot.yml"
SNAPSHOT_RELEASE="${SNAPSHOT_RELEASE_FILE:-infra/packer/release.conf}"
AUTOSCALER_VALUES="${AUTOSCALER_VALUES_FILE:-infra/clusterapi/autoscaler-values.yaml}"
AUTOSCALER_APP="${AUTOSCALER_APP_FILE:-deploy/gitops/base/autoscaler.yaml}"
FRAMING="${FRAMING_DIR:-infra/packer/log-record-framing}"
fail=0

pk_var() { grep -A4 "variable \"$1\"" "$PACKER" | grep -m1 -oE 'default[[:space:]]*=[[:space:]]*"[^"]+"' | grep -oE '"[^"]+"' | tr -d '"'; }
pk_k8s="$(pk_var kubernetes_version)"; pk_containerd="$(pk_var containerd_version)"; pk_runc="$(pk_var runc_version)"
pk_containerd_sha="$(pk_var containerd_amd64_sha256)"; pk_runc_sha="$(pk_var runc_amd64_sha256)"; pk_k8s_key_sha="$(pk_var kubernetes_release_key_sha256)"

echo "==> production CAPI objects live only in the locked-down namespace"
if [ "$(yq -N 'select(.kind == "Namespace" and .metadata.name == "bex-capi") | .metadata.name' "$OVERLAY")" != "bex-capi" ]; then
  echo "FAIL: $OVERLAY must declare the bex-capi Namespace" >&2
  fail=1
fi
bad_namespace="$(yq -N 'select(.kind != "Namespace" and .metadata.namespace != "bex-capi") | .kind + "/" + .metadata.name + "=" + (.metadata.namespace // "<none>")' "$OVERLAY")"
if [ -n "$bad_namespace" ]; then
  echo "FAIL: production CAPI resources escaped bex-capi:" >&2
  echo "$bad_namespace" >&2
  fail=1
fi
bad_sandbox_namespace="$(yq -N 'select(.metadata.namespace != "bex-capi") | .kind + "/" + .metadata.name + "=" + (.metadata.namespace // "<none>")' "$SANDBOX_OVERLAY")"
if [ -n "$bad_sandbox_namespace" ]; then
  echo "FAIL: sandbox CAPI resources escaped bex-capi:" >&2
  echo "$bad_sandbox_namespace" >&2
  fail=1
fi

# A minor hop lands in separate commits (infra/clusterapi/README.md): the bake
# (Packer + release.conf) first, then the control plane, then each pool. So
# every CAPI workload runs the Packer pin or, mid-hop, the one release of the
# previous minor that the retained snapshot carries, and boots the snapshot
# selector of its own minor. The control plane never trails a pool.
echo "==> CAPI workloads run the Packer pin or, mid-hop, the previous minor, on their own minor's snapshot"
pk_major="" pk_minor=""
if [[ ! "$pk_k8s" =~ ^([0-9]+)\.([0-9]+)\.[0-9]+$ ]]; then
  echo "FAIL: invalid Packer Kubernetes version '$pk_k8s'" >&2
  fail=1
elif ((BASH_REMATCH[1] < 1 || (BASH_REMATCH[1] == 1 && BASH_REMATCH[2] <= 31))); then
  echo "FAIL: Kubernetes $pk_k8s is on the retired 1.31-or-older line" >&2
  fail=1
else
  pk_major="${BASH_REMATCH[1]}" pk_minor="${BASH_REMATCH[2]}"
fi
snapshot_k8s="$(sed -n 's/^KUBERNETES_VERSION=//p' "$SNAPSHOT_RELEASE")"
if [ "$snapshot_k8s" != "$pk_k8s" ]; then
  echo "FAIL: reviewed snapshot release '$snapshot_k8s' differs from Packer '$pk_k8s'" >&2
  fail=1
fi
snapshot_image="$(sed -n 's/^IMAGE_NAME=//p' "$SNAPSHOT_RELEASE")"
pk_image="$(pk_var image_name)"
if [ "$snapshot_image" != "bex-worker-k8s-$pk_major-$pk_minor" ] || [ "$pk_image" != "$snapshot_image" ]; then
  echo "FAIL: reviewed snapshot image '$snapshot_image' (Packer default '$pk_image') is not bex-worker-k8s-$pk_major-$pk_minor, the selector of Packer's Kubernetes $pk_k8s" >&2
  fail=1
fi
control_plane_infra="$(yq -N 'select(.kind=="KubeadmControlPlane") | .spec.machineTemplate.infrastructureRef.name' "$OVERLAY")"
if [ -n "$pk_minor" ]; then
  previous="" control_plane_version="" newest_pool=""
  while read -r file kind name version infra; do
    [ -n "$kind" ] || continue
    version="${version#v}"
    if [ "$version" != "$pk_k8s" ]; then
      if [[ ! "$version" =~ ^$pk_major\.$((pk_minor - 1))\.[0-9]+$ ]] || ((pk_minor - 1 <= 31 && pk_major == 1)); then
        echo "FAIL: $kind/$name runs Kubernetes '$version': want Packer's $pk_k8s or, mid-hop, a release of $pk_major.$((pk_minor - 1)) above 1.31 (one minor at a time)" >&2
        fail=1
        continue
      fi
      if [ -n "$previous" ] && [ "$version" != "$previous" ]; then
        echo "FAIL: $kind/$name runs $version but another workload runs $previous: the previous minor's snapshot carries one release" >&2
        fail=1
      fi
      previous="$version"
    elif [ "$kind" = MachineDeployment ]; then
      newest_pool="$name"
    fi
    [ "$kind" = KubeadmControlPlane ] && control_plane_version="$version"
    image="$(yq -N "select(.kind==\"HCloudMachineTemplate\" and .metadata.name==\"$infra\") | .spec.template.spec.imageName" "$file")"
    want="bex-worker-k8s-${version%.*}" want="${want/./-}"
    # incident rebuild 2026-12-18: a rebuild-baked snapshot carries a dated
    # `-rYYYYMMDD` suffix so no older snapshot can match its selector.
    if [ "$image" != "$want" ] && [[ ! "$image" =~ ^$want-r[0-9]{8}$ ]]; then
      echo "FAIL: $kind/$name runs Kubernetes $version on HCloudMachineTemplate '$infra' with imageName '$image' (want $want, the snapshot of its own minor)" >&2
      fail=1
    fi
  done < <(
    yq -N 'select(.kind == "KubeadmControlPlane") | filename + " " + .kind + " " + .metadata.name + " " + .spec.version + " " + .spec.machineTemplate.infrastructureRef.name' "$OVERLAY"
    yq -N 'select(.kind == "MachineDeployment") | filename + " " + .kind + " " + .metadata.name + " " + .spec.template.spec.version + " " + .spec.template.spec.infrastructureRef.name' "$OVERLAY" "$SANDBOX_OVERLAY"
  )
  if [ "$control_plane_version" != "$pk_k8s" ] && [ -n "$newest_pool" ]; then
    echo "FAIL: the control plane runs $control_plane_version but MachineDeployment/$newest_pool already runs $pk_k8s: a kubelet must never be newer than its API server, so the control plane moves first" >&2
    fail=1
  fi
  # The baked-version assertions in the control-plane bootstrap read this.
  bootstrap_version="$(yq -N 'select(.kind=="KubeadmControlPlane") | .spec.kubeadmConfigSpec.preKubeadmCommands[]' "$OVERLAY" | sed -n 's/^export KUBERNETES_VERSION=$(echo v\([0-9.]*\) .*/\1/p')"
  if [ "$bootstrap_version" != "$control_plane_version" ]; then
    echo "FAIL: the control-plane bootstrap exports KUBERNETES_VERSION '$bootstrap_version' but the KubeadmControlPlane runs '$control_plane_version': its kubeadm/kubelet assertions would fail every new member" >&2
    fail=1
  fi
fi
if grep -q 'workflow_dispatch.inputs' "$SNAPSHOT_WORKFLOW" \
  || grep -q '\${{ inputs\.' "$SNAPSHOT_WORKFLOW"; then
  echo "FAIL: credentialed snapshot selection must come only from $SNAPSHOT_RELEASE, never dispatch input" >&2
  fail=1
fi

# Trimmed packages (w1/m36 t003) — shared by the overlay + packer apt checks.
TRIMMED_PKGS='(\bat\b|\bjq\b|\bunzip\b|\bmtr\b|apt-transport-https)'
# A baked pool must never carry any of these again.
FORBIDDEN="wget .*(runc|containerd)|kubeadm config images pull|pkgs\.k8s\.io|apt.*install.*$TRIMMED_PKGS"
# An ubuntu pool MUST still fetch its runtime at boot (proof it can come up).
BUILDS_RUNTIME='wget .*(runc|containerd)|pkgs\.k8s\.io'

# 1. Per worker MD: image (infraRef) ⟺ preKube (bootstrap.configRef KCT) consistency.
echo "==> $OVERLAY worker image ⟺ preKubeadmCommands consistency"
while read -r md infra cfg; do
  [ -n "$md" ] || continue
  img="$(yq -N "select(.kind==\"HCloudMachineTemplate\" and .metadata.name==\"$infra\") | .spec.template.spec.imageName" "$OVERLAY")"
  prek="$(yq -N "select(.kind==\"KubeadmConfigTemplate\" and .metadata.name==\"$cfg\") | .spec.template.spec.preKubeadmCommands[]" "$OVERLAY")"
  if [ -z "$img" ] || [ "$img" = "null" ]; then
    echo "FAIL: MachineDeployment $md points at HCloudMachineTemplate '$infra' which is not defined in $OVERLAY" >&2; fail=1; continue
  fi
  case "$img" in
    bex-worker-k8s-*)
      if grep -qE "$FORBIDDEN" <<<"$prek"; then
        echo "FAIL: baked pool $md (KubeadmConfigTemplate $cfg) still has a download/pull/trimmed-apt line — the snapshot already carries the runtime:" >&2
        echo "$prek" | grep -nE "$FORBIDDEN" | sed 's/^/    /' >&2; fail=1
      fi
      if ! grep -Fq "/usr/local/bin/containerd --version | grep -q ' v$pk_containerd '" <<<"$prek"; then
        echo "FAIL: baked pool $md does not fail closed when its snapshot containerd differs from v$pk_containerd" >&2; fail=1
      fi
      ;;
    ubuntu-24.04)
      if ! grep -qE "$BUILDS_RUNTIME" <<<"$prek"; then
        echo "FAIL: ubuntu pool $md (KubeadmConfigTemplate $cfg) has imageName ubuntu-24.04 but its preKubeadmCommands no longer download the runtime — nodes would boot with no container runtime. Flip imageName to bex-worker or restore the downloads." >&2; fail=1
      fi
      ;;
    *)
      echo "FAIL: worker pool $md has unexpected imageName '$img' (want a versioned 'bex-worker-k8s-*' snapshot or 'ubuntu-24.04')" >&2; fail=1
      ;;
  esac
done < <(yq -N 'select(.kind=="MachineDeployment") | .metadata.name + " " + .spec.template.spec.infrastructureRef.name + " " + .spec.template.spec.bootstrap.configRef.name' "$OVERLAY")

# Tenant processes bind ports below 1024 without NET_BIND_SERVICE: containerd
# 2.x's built-in CRI default enables unprivileged ports, setting
# net.ipv4.ip_unprivileged_port_start=0 inside every pod, as on Render (1.7's
# default turns it off). bex-api accepts such ports (w6/m149,
# docs/render-artifacts/container-privileges.md), so the baked containerd must
# stay on 2.x and no bootstrap may override the setting (checked per template
# in the restart loop below), or every service on :80 crash-loops.
echo "==> $PACKER bakes a containerd whose CRI default enables unprivileged ports"
if [ -z "$pk_containerd" ] || [ "${pk_containerd%%.*}" -lt 2 ]; then
  echo "FAIL: packer containerd_version '$pk_containerd' is not 2.x; containerd before 2.0 disables unprivileged ports by default" >&2
  fail=1
fi

# containerd 1.x and 2.x use different CRI plugin section names and quote styles,
# and both also emit an unrelated transfer config_path. The bootstrap must scope
# its replacement and verification to the CRI registry section only.
tenant_prek="$(yq -N 'select(.kind=="KubeadmConfigTemplate" and .metadata.name=="bex-tenant-0") | .spec.template.spec.preKubeadmCommands[]' "$OVERLAY")"
if ! grep -Fq '\[plugins\..*cri.*\.registry\]' <<<"$tenant_prek" \
  || ! grep -Fq 's#^([[:space:]]*)config_path =.*#\1config_path = "/etc/containerd/certs.d"#' <<<"$tenant_prek" \
  || ! grep -Fq 'config_path = "/etc/containerd/certs.d"' <<<"$tenant_prek"; then
  echo "FAIL: bex-tenant-0 must configure and verify only containerd's CRI registry config_path" >&2
  fail=1
fi

# Single-object reads use eval-all with the collector outside the select, so
# they yield exactly one value on both yq 4.44 (CI) and 4.5x — a bare
# `select(...) | .x // ""` prints one line PER DOCUMENT on 4.44 (see
# scripts/gitops-validate.sh).
overlay_one() { yq -N ea "[select(.kind==\"$1\" and .metadata.name==\"$2\") | $3] | .[0] // ${4:-\"\"}" "$OVERLAY"; }
# template_row <HCloudMachineTemplate> <file>...: "<type> <placement group>
# <enableIPv4> <enableIPv6>", "none" for a missing type or group. jq formats
# the row: yq's `//` takes enableIPv6 false for missing.
template_row() {
  local name="$1"
  shift
  yq ea -o=json -I=0 -N "[select(.kind==\"HCloudMachineTemplate\" and .metadata.name==\"$name\") | .spec.template.spec] | .[0] // {}" "$@" \
    | jq -r '"\(.type // "none") \(.placementGroupName // "none") \(.publicNetwork.enableIPv4) \(.publicNetwork.enableIPv6)"'
}

# Images come from any public registry, and containerd pulls them on the node
# network, so each bootstrap limits containerd's own cgroup with an nftables
# table a systemd drop-in loads (ADR022 § Image pulls from the node network). A
# node that runs customers' pods carries the whole chain, in this order; the
# others deny link-local destinations. scripts/containerd-egress-check.sh
# proves the chain on a real containerd.
#
# A packet to a pod on another node leaves in Cilium's VXLAN and WireGuard
# packets, which keep containerd's socket, so the chain accepts exactly their
# ports, to the nodes' own network. VXLAN's port follows from Cilium's flags
# (8472 for the chart's defaults, tunnel routing over VXLAN); WireGuard's is
# fixed in Cilium. A flag that moves either leaves new nodes without images.
node_network="$(overlay_one HetznerCluster bex .spec.hcloudNetwork.cidrBlock)"
cilium_flag() { sed -nE "s/^ *--set(-string)? '?$1=([^ ']*).*/\2/p" "$APP_CLUSTER_WORKFLOW"; }
for want in encryption.enabled=true encryption.type=wireguard routingMode=tunnel tunnelProtocol=vxlan tunnelPort=8472 ipv6.enabled=false; do
  got="$(cilium_flag "${want%%=*}")"
  case "$want" in encryption.*) ;; *) got="${got:-${want#*=}}" ;; esac # the chart's default
  if [ "$got" != "${want#*=}" ]; then
    echo "FAIL: $APP_CLUSTER_WORKFLOW sets Cilium's ${want%%=*} to '$got', not '${want#*=}': the node-to-node ports containerd's egress chain accepts (8472, 51871) no longer match" >&2
    fail=1
  fi
done
tenant_containerd_egress='chain output {
type filter hook output priority -101; policy accept;
socket cgroupv2 level 2 "system.slice/containerd.service" jump containerd
chain containerd {
ct state established,related accept
ip daddr 127.0.0.53 meta l4proto { tcp, udp } th dport 53 accept
ip daddr 127.0.0.1 tcp dport { 30500, 30501 } accept
fib daddr type local counter reject
ip daddr '"$node_network"' udp dport { 8472, 51871 } accept
ip daddr { 127.0.0.0/8, 10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16, 100.64.0.0/10, 169.254.0.0/16 } counter reject
ip6 daddr { ::1, fc00::/7, fe80::/10 } counter reject'
link_local_containerd_egress='socket cgroupv2 level 2 "system.slice/containerd.service" ip daddr 169.254.0.0/16 counter reject'
# check_containerd_egress NAME PREKUBEADM_COMMANDS [NODE_LABELS]
check_containerd_egress() {
  local name="$1" prek="$2" labels="${3:-}" rules
  if ! grep -q 'ExecStartPost=/usr/sbin/nft -f /etc/bex-containerd-egress.nft' <<<"$prek" \
    || ! grep -q "nft list table inet bex_containerd_egress" <<<"$prek"; then
    echo "FAIL: $name must load containerd's egress table on every start and verify it after restarting containerd" >&2
    fail=1
  fi
  rules="$(sed -n "s#^printf '\(.*\)' > /etc/bex-containerd-egress.nft\$#\1#p" <<<"$prek")"
  rules="$(printf '%b' "$rules" | sed -E 's/^ +//; /^$/d; /^(table|delete|\})/d')"
  case "$name,$labels," in
    KubeadmConfigTemplate/bex-tenant-* | *,bex.co/pool=tenant,*)
      if [ "$rules" != "$tenant_containerd_egress" ]; then
        echo "FAIL: $name runs customers' images, so containerd's cgroup must carry the whole egress chain (< wanted, > found):" >&2
        diff <(echo "$tenant_containerd_egress") <(echo "$rules") | sed 's/^/    /' >&2 || true
        fail=1
      fi
      ;;
    *)
      if ! grep -qxF "$link_local_containerd_egress" <<<"$rules"; then
        echo "FAIL: $name must deny containerd's cgroup link-local egress (w5/171)" >&2
        fail=1
      fi
      ;;
  esac
}

# containerd.io's package post-install is allowed to start the service before
# cloud-init generates the final CRI config. Every kubeadm bootstrap must use
# restart (not start, which is a no-op for an already-active service) before
# kubeadm validates the CRI RuntimeService.
echo "==> $OVERLAY kubeadm bootstraps restart containerd after config generation"
while read -r kind name; do
  [ -n "$kind" ] || continue
  prek="$(yq -N "select(.kind==\"$kind\" and .metadata.name==\"$name\") | (.spec.kubeadmConfigSpec.preKubeadmCommands // .spec.template.spec.preKubeadmCommands)[]" "$OVERLAY")"
  if ! grep -q 'systemctl restart containerd' <<<"$prek"; then
    echo "FAIL: $kind/$name must restart containerd after writing config.toml so kubeadm sees the CRI plugin" >&2
    fail=1
  fi
  if grep -q 'systemctl start containerd' <<<"$prek"; then
    echo "FAIL: $kind/$name uses 'systemctl start containerd'; an already-active package service would retain its stale non-CRI config" >&2
    fail=1
  fi
  if grep -q 'enable_unprivileged_ports' <<<"$prek"; then
    echo "FAIL: $kind/$name overrides containerd's enable_unprivileged_ports; tenant services bind ports below 1024 through its default" >&2
    fail=1
  fi
  check_containerd_egress "$kind/$name" "$prek" \
    "$(overlay_one "$kind" "$name" '.spec.template.spec.joinConfiguration.nodeRegistration.kubeletExtraArgs."node-labels"')"
  # The egress rule loads from a systemd drop-in written during bootstrap;
  # restarting containerd without a daemon-reload never reads it, so the table
  # check after it fails and the node never bootstraps.
  if ! grep -q 'systemctl daemon-reload' <<<"$prek"; then
    echo "FAIL: $kind/$name must systemctl daemon-reload before restarting containerd, or its egress drop-in is never loaded" >&2
    fail=1
  fi
done < <(yq -N 'select(.kind=="KubeadmControlPlane" or .kind=="KubeadmConfigTemplate") | .kind + " " + .metadata.name' "$OVERLAY")

# Kubernetes 1.33 removed kube-apiserver's cloud-provider flag. The external
# CCM contract still needs the setting on kube-controller-manager and kubelet,
# but rendering it into the apiserver static Pod makes every new CP CrashLoop.
echo "==> $OVERLAY carries no removed kube-apiserver cloud-provider flag"
api_cloud_provider="$(yq -N 'select(.kind=="KubeadmControlPlane") | .spec.kubeadmConfigSpec.clusterConfiguration.apiServer.extraArgs."cloud-provider" // ""' "$OVERLAY")"
if [ -n "$api_cloud_provider" ]; then
  echo "FAIL: kube-apiserver cloud-provider '$api_cloud_provider' is removed in Kubernetes 1.33+" >&2
  fail=1
fi

# 2. Every replacement path must use server capacity fsn1 can still create.
# The control plane runs cx33 (w22/m1232): never the 4 GB cx23, since a
# member's working set is about 3.8 GiB. Git names cx33 during a stock-out too:
# the cpx32 fallback is chosen in the cluster (docs/ADR053 § Fallback).
echo "==> $OVERLAY control-plane replacement capacity"
control_plane_type="$(yq -N "select(.kind==\"HCloudMachineTemplate\" and .metadata.name==\"$control_plane_infra\") | .spec.template.spec.type" "$OVERLAY")"
if [ "$control_plane_type" != "cx33" ]; then
  echo "FAIL: control-plane template '$control_plane_infra' uses '$control_plane_type' (want cx33: never the 4 GB cx23, and git names cx33 during a stock-out too — the cpx32 fallback, bex-control-plane-cpx32-k135, is chosen in the cluster, docs/ADR053 § Fallback)" >&2
  fail=1
fi

# The sandbox pool's one node runs cx53 (w22/m1232): on 2026-12-28 its root
# filesystem held 224 GiB, more than a cx43's 160 GB disk. It takes one Primary
# IP like every worker, in spread group tenant-large.
echo "==> $SANDBOX_OVERLAY sandbox pool type"
sandbox_infra="$(yq -N 'select(.kind=="MachineDeployment" and .metadata.name=="bex-sandbox") | .spec.template.spec.infrastructureRef.name' "$SANDBOX_OVERLAY")"
read -r sb_type sb_pg sb_v4 sb_v6 <<<"$(template_row "$sandbox_infra" "$SANDBOX_OVERLAY")"
if [ "$sb_type $sb_pg $sb_v4 $sb_v6" != "cx53 tenant-large true false" ]; then
  echo "FAIL: bex-sandbox's HCloudMachineTemplate '$sandbox_infra' is type '$sb_type' in placement group '$sb_pg' with publicNetwork enableIPv4 '$sb_v4', enableIPv6 '$sb_v6' (want cx53 in spread group tenant-large, IPv4 only: a cx43's disk cannot hold the node's images, and git names cx53 during a stock-out too — the bex-sandbox-k135-cpx42-ipv4 fallback is chosen in the cluster, docs/ADR053 § Fallback)" >&2
  fail=1
fi

# Autoscaler pool bounds must preserve platform quorum and route tenant
# scale-out through a server type that fsn1 can still create.
echo "==> $OVERLAY platform autoscaler floor"
platform_min="$(yq -N 'select(.kind=="MachineDeployment" and .metadata.name=="bex-platform") | .metadata.annotations."cluster.x-k8s.io/cluster-api-autoscaler-node-group-min-size"' "$OVERLAY")"
platform_max="$(yq -N 'select(.kind=="MachineDeployment" and .metadata.name=="bex-platform") | .metadata.annotations."cluster.x-k8s.io/cluster-api-autoscaler-node-group-max-size"' "$OVERLAY")"
if [ "$platform_min" != "3" ]; then
  echo "FAIL: bex-platform autoscaler min-size is '$platform_min' (want 3 for the three anti-affined OpenBao members)" >&2
  fail=1
fi
if ! [[ "$platform_max" =~ ^[0-9]+$ ]] || (( platform_max < 3 )); then
  echo "FAIL: bex-platform autoscaler max-size is '$platform_max' (want >=3)" >&2
  fail=1
fi

echo "==> $OVERLAY tenant baseline + burst autoscaler split"
tenant_min="$(yq -N 'select(.kind=="MachineDeployment" and .metadata.name=="bex-tenant-0") | .metadata.annotations."cluster.x-k8s.io/cluster-api-autoscaler-node-group-min-size"' "$OVERLAY")"
tenant_max="$(yq -N 'select(.kind=="MachineDeployment" and .metadata.name=="bex-tenant-0") | .metadata.annotations."cluster.x-k8s.io/cluster-api-autoscaler-node-group-max-size"' "$OVERLAY")"
burst_min="$(yq -N 'select(.kind=="MachineDeployment" and .metadata.name=="bex-tenant-burst") | .metadata.annotations."cluster.x-k8s.io/cluster-api-autoscaler-node-group-min-size"' "$OVERLAY")"
burst_max="$(yq -N 'select(.kind=="MachineDeployment" and .metadata.name=="bex-tenant-burst") | .metadata.annotations."cluster.x-k8s.io/cluster-api-autoscaler-node-group-max-size"' "$OVERLAY")"
burst_labels="$(yq -N 'select(.kind=="MachineDeployment" and .metadata.name=="bex-tenant-burst") | .metadata.annotations."capacity.cluster-autoscaler.kubernetes.io/labels"' "$OVERLAY")"
burst_infra="$(yq -N 'select(.kind=="MachineDeployment" and .metadata.name=="bex-tenant-burst") | .spec.template.spec.infrastructureRef.name' "$OVERLAY")"
burst_type="$(yq -N "select(.kind==\"HCloudMachineTemplate\" and .metadata.name==\"$burst_infra\") | .spec.template.spec.type" "$OVERLAY")"
# max=8 leaves room for rollout surge, rescheduling once the serving nodes fill
# up, and high-availability Postgres pairs on distinct nodes (docs/ADR060 §
# dedicated build pool; raised 3 -> 5 on 2026-10-24, 5 -> 8 on 2026-10-29 for
# w2/m171). min=8 holds the pool there (user decision 2026-12-27, w22/m1230):
# a cx43 handed back during one of Hetzner's cx stock-outs may not come back
# (docs/ADR053 § General tenant pool on cx43). Serving workloads still cannot
# use the tainted build pools.
if [ "$tenant_min" != "8" ] || [ "$tenant_max" != "8" ]; then
  echo "FAIL: bex-tenant-0 is fixed at eight cx43 (want min=8 max=8 per docs/ADR053 § General tenant pool on cx43, got min=$tenant_min max=$tenant_max)" >&2
  fail=1
fi
# The floor reaches the pool only if the autoscaler raises a pool to its min
# (replicas follow the annotation at creation alone), and a server Hetzner
# refuses is retried only by CAPI's own remediation in the joining check: CAPH's
# HCloudRemediation skips it, and the autoscaler deletes no unregistered node
# at min (w22/m1230/t001).
enforce_min="$(yq -N '.extraArgs.enforce-node-group-min-size // ""' "$AUTOSCALER_VALUES")"
if [ "$enforce_min" != "true" ]; then
  echo "FAIL: autoscaler enforce-node-group-min-size is '$enforce_min' (want true: bex-tenant-0's floor of eight is reached and kept by the autoscaler, not by a kubectl scale)" >&2
  fail=1
fi
tenant0_joining_remediation="$(overlay_one MachineHealthCheck bex-tenant-0-joining-ready-10m .spec.remediationTemplate.kind '"none"')"
if [ "$tenant0_joining_remediation" != "none" ]; then
  echo "FAIL: bex-tenant-0-joining-ready-10m remediates through '$tenant0_joining_remediation' (want no remediationTemplate: CAPH skips a Machine whose server Hetzner refused, so nothing would retry it)" >&2
  fail=1
fi
# bex-tenant-0 runs in spread group tenant-0 on one Primary IP (w22/m1229).
# The group keeps its nodes on separate hosts, so one host failure takes one
# node; a template without it, or a dual-stack one (dual_stack_legacy below
# still lists some in tenant-0), would pass every other check.
tenant0_infra="$(overlay_one MachineDeployment bex-tenant-0 .spec.template.spec.infrastructureRef.name)"
read -r _ t0_pg t0_v4 t0_v6 <<<"$(template_row "$tenant0_infra" "$OVERLAY")"
if [ "$t0_pg $t0_v4 $t0_v6" != "tenant-0 true false" ]; then
  echo "FAIL: bex-tenant-0's HCloudMachineTemplate '$tenant0_infra' is in placement group '$t0_pg' with publicNetwork enableIPv4 '$t0_v4', enableIPv6 '$t0_v6' (want spread group tenant-0 and IPv4 only, docs/ADR053 § General tenant pool on cx43)" >&2
  fail=1
fi
# Two warm builders (user decision 2026-11-11, w6/117): with bex-tenant-lg's
# two slots, the four builds BEX_MAX_ACTIVE_BUILDS admits start at once.
if [ "$burst_min" != "2" ] || [ "$burst_max" != "2" ]; then
  echo "FAIL: bex-tenant-burst must keep two warm builders (want min=2 max=2 per docs/ADR060 §D8, got min=$burst_min max=$burst_max)" >&2
  fail=1
fi
if [ "$burst_type" != "cx33" ]; then
  echo "FAIL: bex-tenant-burst uses '$burst_type' (want cx33, the cheaper default now that fsn1 stock returned; git names cx33 during a stock-out too, and a cpx32 fallback is chosen in the cluster — docs/ADR053 § Fallback)" >&2
  fail=1
fi
# The dedicated build pools must boot from the tainted bootstrap template
# (docs/ADR060 § dedicated build pool) — a silent revert to bex-tenant-0
# would let serving pods land on (and pin) elastic build nodes again.
for build_md in bex-tenant-burst bex-tenant-lg; do
  build_cfg="$(yq -N "select(.kind==\"MachineDeployment\" and .metadata.name==\"$build_md\") | .spec.template.spec.bootstrap.configRef.name" "$OVERLAY")"
  build_taint="$(yq -N "select(.kind==\"MachineDeployment\" and .metadata.name==\"$build_md\") | .metadata.annotations.\"capacity.cluster-autoscaler.kubernetes.io/taints\"" "$OVERLAY")"
  if [ "$build_cfg" != "bex-tenant-build" ]; then
    echo "FAIL: $build_md must bootstrap from bex-tenant-build (the build-only taint), got '$build_cfg' (docs/ADR060)" >&2
    fail=1
  fi
  if [ "$build_taint" != "bex.co/build-only=true:NoSchedule" ]; then
    echo "FAIL: $build_md scale-from-zero taints hint is '$build_taint' (want bex.co/build-only=true:NoSchedule, docs/ADR060)" >&2
    fail=1
  fi
done
if [ "$burst_labels" != "bex.co/pool=tenant" ]; then
  echo "FAIL: bex-tenant-burst scale-from-zero labels are '$burst_labels' (want bex.co/pool=tenant)" >&2
  fail=1
fi

echo "==> $OVERLAY spread placement groups stay within Hetzner's 10-server cap"
# Hetzner refuses an 11th server in a spread group
# (placement_group_member_limit_reached). CAPH retries that Machine forever and
# the autoscaler counts it as capacity it added, so a ceiling the group cannot
# hold fails silently: on 2026-11-18 bex-tenant-0 stopped at seven of its eight
# nodes because the burst and lg build pools shared its group, and a database's
# instances stayed Pending (w6/143). Each pool counts at its ceiling (autoscaler
# max-size, else replicas), and each group keeps room for one rollout surge.
SPREAD_CAP=10
declared_pgs="$(yq -N ea '[select(.kind=="HetznerCluster") | .spec.hcloudPlacementGroups[] | select(.type=="spread") | .name] | .[]' "$OVERLAY")"
pg_rows="$(
  yq -N 'select(.kind=="MachineDeployment") | .metadata.name + " " + .spec.template.spec.infrastructureRef.name + " " + ((.metadata.annotations."cluster.x-k8s.io/cluster-api-autoscaler-node-group-max-size" // .spec.replicas // 1) | tostring)' "$OVERLAY" "$SANDBOX_OVERLAY"
  yq -N 'select(.kind=="KubeadmControlPlane") | .metadata.name + " " + .spec.machineTemplate.infrastructureRef.name + " " + ((.spec.replicas // 1) | tostring)' "$OVERLAY"
)"
declare -A pg_total=() pg_members=()
while read -r pool infra ceiling; do
  [ -n "$pool" ] || continue
  pg="$(yq -N ea "[select(.kind==\"HCloudMachineTemplate\" and .metadata.name==\"$infra\") | .spec.template.spec.placementGroupName] | .[0] // \"\"" "$OVERLAY" "$SANDBOX_OVERLAY")"
  [ -n "$pg" ] || continue
  if ! grep -qx "$pg" <<<"$declared_pgs"; then
    echo "FAIL: $pool ($infra) uses placement group '$pg', which the HetznerCluster does not declare as a spread group" >&2
    fail=1
    continue
  fi
  pg_total[$pg]=$((${pg_total[$pg]:-0} + ceiling))
  pg_members[$pg]="${pg_members[$pg]:-}${pg_members[$pg]:+, }$pool $ceiling"
done <<<"$pg_rows"
for pg in $(printf '%s\n' "${!pg_total[@]}" | sort); do
  echo "    $pg: ${pg_total[$pg]} + 1 surge of $SPREAD_CAP [${pg_members[$pg]}]"
  if ((pg_total[$pg] + 1 > SPREAD_CAP)); then
    echo "FAIL: placement group $pg needs ${pg_total[$pg]} servers at its pools' ceilings plus one rollout surge ($((pg_total[$pg] + 1))), above Hetzner's $SPREAD_CAP-server spread cap [${pg_members[$pg]}] — move a pool to its own group" >&2
    fail=1
  fi
done

# Hetzner counts a server's public IPv4 and IPv6 as two Primary IPs against the
# project's limit, and CAPH allocates both unless the template's publicNetwork
# says otherwise. At 38 of 40, a roll's surge node was refused with `403 Primary
# IP limit exceeded` (w5/m988). No worker uses its public IPv6
# (infra/clusterapi/overlays/hetzner-caph/README.md § Primary IPs), so every
# worker template takes one: enableIPv4 true and enableIPv6 false, both spelled
# out. The control plane (placement group control-plane) is out of scope. The
# dual-stack worker templates below predate the rule (w5/m1151). They are live
# and immutable, so none may gain a publicNetwork in place, and an entry goes
# when its template does: the list only shrinks.
echo "==> worker HCloudMachineTemplates take one Primary IP (IPv4 only), save the dual-stack ones that predate w5/m1151"
dual_stack_legacy=(
  bex-tenant-lg-k135-cx43 bex-tenant-xl-k135-cx53 bex-tenant-xxl-k135-ccx43
  bex-tenant-burst-k135-cx33-build bex-platform-k135-cx33 bex-sandbox-k135-cpx42
)
# jq formats the rows: yq's `//` takes false for missing, and its `+` drops a
# string concatenated with a missing field.
worker_templates="$(yq -o=json -I=0 -N 'select(.kind=="HCloudMachineTemplate")
  | {"name": .metadata.name, "group": .spec.template.spec.placementGroupName, "net": .spec.template.spec.publicNetwork}' "$OVERLAY" "$SANDBOX_OVERLAY" \
  | jq -r 'select(.group != "control-plane") | "\(.name) \(.net == null) \(.net.enableIPv4) \(.net.enableIPv6)"')"
while read -r name unset ipv4 ipv6; do
  [ -n "$name" ] || continue
  if [[ " ${dual_stack_legacy[*]} " == *" $name "* ]]; then
    if [ "$unset" != true ]; then
      echo "FAIL: HCloudMachineTemplate/$name predates w5/m1151 and is live: its spec is immutable, so add an IPv4-only template under a new name instead of setting publicNetwork on it" >&2
      fail=1
    fi
  elif [ "$ipv4 $ipv6" != "true false" ]; then
    echo "FAIL: HCloudMachineTemplate/$name has publicNetwork enableIPv4 '$ipv4', enableIPv6 '$ipv6': a worker takes one Primary IP, so set publicNetwork: { enableIPv4: true, enableIPv6: false } (w5/m1151)" >&2
    fail=1
  fi
done <<<"$worker_templates"
for name in "${dual_stack_legacy[@]}"; do
  if ! grep -q "^$name " <<<"$worker_templates"; then
    echo "FAIL: dual_stack_legacy (scripts/clusterapi-validate.sh) names HCloudMachineTemplate/$name, which no overlay declares as a worker template: remove it from the list" >&2
    fail=1
  fi
done

# ── Git names each pool's cx template; a fallback names it (w22/m1235) ─────
# During a cx stock-out a pool may run a cpx fallback, chosen in the cluster,
# and the cx-return CronJob moves it back once a probe create succeeds
# (docs/ADR053 § Fallback). Git declares both: the pool names its cx template,
# and the fallback's bex.co/returns-to annotation names that cx template. The
# pair is not always the same size (bex-sandbox's cpx42 returns to a cx53), so
# it cannot follow from the type. The target sits in the fallback's file and
# is a cx of the same snapshot, spread group and publicNetwork shape, so moving
# back changes only the type, and no two fallbacks share a target, so a pool
# has one template to fall back to. bex-tenant-0-overflow (cpx42 by design,
# docs/ADR053 § Overflow onto cpx) and bex-tenant-xxl (ccx43: no cx of its
# size) are the pools git names off cx.
echo "==> git names each pool's cx template, and each cpx fallback names the cx template it stands in for"
RETURNS_TO=bex.co/returns-to
for file in "$OVERLAY" "$SANDBOX_OVERLAY"; do
  pair_problems="$(yq -o=json -I=0 -N 'select(.kind=="HCloudMachineTemplate")
    | {"name": .metadata.name, "to": .metadata.annotations."'"$RETURNS_TO"'", "spec": .spec.template.spec}' "$file" \
    | jq -rs --arg file "$file" --arg key "$RETURNS_TO" '
      (map({key: .name, value: .}) | from_entries) as $all
      | (map(select(.to != null)) | group_by(.to)[] | select(length > 1)
        | "\(map(.name) | join(" and ")) in \($file) all name \(.[0].to) in \($key): one fallback per cx template, so its pool has one to fall back to"),
      (.[] | select(.to != null) | . as $f | $all[$f.to] as $cx
        | if $cx == null then "\($f.name) names \($f.to) in \($key), which \($file) does not declare: point it at the cx template its pool returns to, in the same file"
          elif ($cx.spec.type // "" | test("^cx[0-9]+$") | not) then "\($f.name) names \($f.to) in \($key), whose type \($cx.spec.type) is not cx: a fallback returns to a cx template"
          elif ($f.spec.type // "" | test("^cx[0-9]+$")) then "\($f.name) is a \($f.spec.type) and names \($f.to) in \($key): only a fallback off cx returns to one"
          elif $cx.spec.imageName != $f.spec.imageName then "\($f.name) boots \($f.spec.imageName) but \($f.to), which \($key) names, boots \($cx.spec.imageName): a pool moving back changes only its type, so pair templates of the same snapshot"
          elif $cx.spec.placementGroupName != $f.spec.placementGroupName then "\($f.name) is in spread group \($f.spec.placementGroupName // "none") but \($f.to), which \($key) names, in \($cx.spec.placementGroupName // "none"): pair templates of the same spread group"
          elif $cx.spec.publicNetwork != $f.spec.publicNetwork then "\($f.name) has publicNetwork \($f.spec.publicNetwork | tojson) but \($f.to), which \($key) names, \($cx.spec.publicNetwork | tojson): pair templates that take the same Primary IPs"
          else empty end)')"
  if [ -n "$pair_problems" ]; then
    while IFS= read -r problem; do echo "FAIL: $problem (docs/ADR053 § Fallback)" >&2; done <<<"$pair_problems"
    fail=1
  fi
done
pool_rows="$(
  for file in "$OVERLAY" "$SANDBOX_OVERLAY"; do
    yq -N 'select(.kind=="MachineDeployment") | .metadata.name + " " + .spec.template.spec.infrastructureRef.name + " " + filename' "$file"
    yq -N 'select(.kind=="KubeadmControlPlane") | .metadata.name + " " + .spec.machineTemplate.infrastructureRef.name + " " + filename' "$file"
  done
)"
while read -r pool infra file; do
  [ -n "$pool" ] || continue
  case "$pool" in bex-tenant-0-overflow | bex-tenant-xxl) continue ;; esac
  read -r infra_type infra_to < <(yq ea -o=json -I=0 -N "[select(.kind==\"HCloudMachineTemplate\" and .metadata.name==\"$infra\")] | .[0] // {}" "$file" \
    | jq -r --arg key "$RETURNS_TO" '"\(.spec.template.spec.type // "none") \(.metadata.annotations[$key] // "none")"')
  if ! [[ "$infra_type" =~ ^cx[0-9]+$ ]]; then
    if [ "$infra_to" != none ]; then
      echo "FAIL: $pool names its fallback HCloudMachineTemplate '$infra' ($infra_type) in git: name $infra_to, the cx template, and choose the fallback in the cluster (docs/ADR053 § Fallback)" >&2
    else
      echo "FAIL: $pool names HCloudMachineTemplate '$infra' ($infra_type), which is not cx: git names each pool's cx template, and a cpx fallback is a template whose $RETURNS_TO names it (docs/ADR053 § Fallback)" >&2
    fi
    fail=1
  fi
done <<<"$pool_rows"

# ── Build-pool scheduling floor (w7/m83, docs/ADR060 D5/D8) ──────────────────
# Two invariants that both fail SILENTLY in production, which is why they are
# guarded here rather than trusted:
#
#   1. COMPLETENESS. D8 tainted the build pools on 2026-08-15; the BuildKit
#      prewarm DaemonSet selects bex.co/pool=tenant, which the build nodes still
#      carry, so it kept matching while the taint excluded it. Measured on
#      hetzner-prod 2026-08-17: both prewarm pods on the SERVING nodes, none on
#      the only node running builds. Nothing reported anything.
#
#   2. ARITHMETIC. A cx33 build slot works with ~300 MiB to spare (§4 of
#      .pm/w7/builder-issues.md). If a DaemonSet request grows, another
#      DaemonSet gains the build toleration, or the build request rises, the
#      build pod stops fitting the pool's cluster-autoscaler capacity hint — and
#      CA then declines to scale up WITHOUT emitting an error. Invisible by
#      construction, so the margin gets an explicit floor.
# go_const reads a Go string constant so the guard can never assert a value that
# has drifted from the code it is guarding. The taint, the prewarm image and the
# build memory request are all single-sourced this way.
go_const() { sed -n "s/.*$1 *= *\"\([^\"]*\)\".*/\1/p" "$2" | head -1; }

EXECUTION_SOURCE="${EXECUTION_SOURCE_FILE:-lego/operator/internal/execution/security.go}"
BUILD_TAINT_KEY="$(go_const BuildPoolTaintKey "$EXECUTION_SOURCE")"
BUILD_TAINT_VALUE="$(go_const BuildPoolTaintValue "$EXECUTION_SOURCE")"
# The effect is not a Go constant — execution.TolerateBuildPool spells it with
# the typed corev1.TaintEffectNoSchedule, and the pools' CA hint (checked above)
# already pins the same string.
BUILD_TAINT_EFFECT="NoSchedule"
if [ -z "$BUILD_TAINT_KEY" ] || [ -z "$BUILD_TAINT_VALUE" ]; then
  echo "FAIL: could not read BuildPoolTaintKey/Value from $EXECUTION_SOURCE" >&2
  fail=1
fi

# Measured node allocatable memory (hetzner-prod, 2026-08-17; recorded in
# docs/ADR060 § Measured node arithmetic). Allocatable, not capacity: the
# kubelet's own reservations are already subtracted, and that is the number the
# scheduler actually compares a pod's requests against.
# cx53 and ccx43 (the w2/m250 serving pools) are ESTIMATES until their first
# node exists: the cx33→cx43 measurements are linear in nominal GB (~1006415Ki
# per GB, -216488Ki), which predicts ~31988808Ki (cx53, 32 GB) and ~64194104Ki
# (ccx43, 64 GB); both are taken ~2% lower. Replace them with the measured
# allocatable at w2/m250 t003.
# cpx42 (bex-tenant-0-overflow, w22/m1231) is the first overflow node's
# measured allocatable on hetzner-prod 2026-12-28 (capacity 15982812Ki, less
# the 102400Ki the tenant kubelet holds back).
alloc_ki() {
  case "$1" in
    cx33) echo 7834836 ;;
    cx43) echo 15886160 ;;
    cpx42) echo 15880412 ;;
    cx53) echo 31300000 ;;  # estimate, see above
    ccx43) echo 62900000 ;; # estimate, see above
    *) return 1 ;;
  esac
}

# mem_bytes converts a Kubernetes memory quantity to bytes. Binary and decimal
# suffixes are both in play on purpose — the build request is 7Gi while the CA
# hint is 8G — and conflating them is a 7% error in exactly the direction that
# would hide a shortfall.
mem_bytes() {
  local q="$1" n unit
  n="${q%%[A-Za-z]*}"
  unit="${q#"$n"}"
  case "$unit" in
    "") echo "$n" ;;
    Ki) echo $((n * 1024)) ;;
    Mi) echo $((n * 1024 * 1024)) ;;
    Gi) echo $((n * 1024 * 1024 * 1024)) ;;
    k | K) echo $((n * 1000)) ;;
    M) echo $((n * 1000000)) ;;
    G) echo $((n * 1000000000)) ;;
    *) return 1 ;;
  esac
}

mib() { echo $(($1 / 1024 / 1024)); }

# tolerates_taint <file> <yq expression yielding the tolerations array> <key>
# <value> <effect>
# Implements the Kubernetes toleration match: a keyless Exists toleration
# matches every taint, an Exists toleration on the key ignores the value, and an
# empty effect matches every effect.
tolerates_taint() {
  local file="$1" expr="$2" key="$3" value="$4" effect="$5" n
  # Collect once across all YAML documents so the comparison gets one count.
  n="$(yq -N ea "[${expr} // [] | .[] | select(
        (((.key // \"\") == \"\" and (.operator // \"Equal\") == \"Exists\") or .key == \"$key\")
        and ((.operator // \"Equal\") == \"Exists\" or (.value // \"\") == \"$value\")
        and ((.effect // \"\") == \"\" or .effect == \"$effect\")
      )] | length" "$file" 2>/dev/null)"
  [ "${n:-0}" -gt 0 ]
}
tolerates_build_taint() { tolerates_taint "$1" "$2" "$BUILD_TAINT_KEY" "$BUILD_TAINT_VALUE" "$BUILD_TAINT_EFFECT"; }

# Every DaemonSet the repository declares, as "<label>|<file>|<tolerations expr>|
# <container requests expr>". Plain manifests are discovered rather than listed
# so a NEW DaemonSet that tolerates the build taint raises the floor by itself —
# that silent-growth path is the whole failure mode being guarded.
# Parallel arrays rather than packed records: every field here is a yq
# expression, and yq expressions are made of pipes.
ds_files=()
ds_tol_exprs=()
ds_req_exprs=()
while IFS= read -r f; do
  [ -n "$f" ] || continue
  ds_files+=("$f")
  ds_tol_exprs+=("select(.kind == \"DaemonSet\") | .spec.template.spec.tolerations")
  ds_req_exprs+=("[select(.kind == \"DaemonSet\") | .spec.template.spec.containers[].resources.requests.memory // \"0\"]")
done < <(grep -rl "^kind: DaemonSet" "$GITOPS_BASE" "$OPERATOR_CONFIG" 2>/dev/null | sort)
# Chart-backed DaemonSets carry the same weight but express it in an Argo
# Application's Helm values, so they are discovered by controller.type instead.
while IFS= read -r f; do
  [ -n "$f" ] || continue
  ds_files+=("$f")
  ds_tol_exprs+=(".spec.source.helm.values | from_yaml | .controller.tolerations")
  # The chart's own main-container request PLUS the requests it adds that this
  # repository cannot express: the Alloy chart runs a config-reloader sidecar,
  # measured at 50Mi on hetzner-prod 2026-08-17 (log-shipper's node total was
  # 128Mi + 50Mi = 178Mi). Carried with the chart rather than added globally, so
  # it disappears together with the chart if the DaemonSet ever stops tolerating
  # the build taint.
  ds_req_exprs+=("[.spec.source.helm.values | from_yaml | .alloy.resources.requests.memory // \"0\", \"50Mi\"]")
done < <(yq -N 'select((.spec.source.helm.values // "x") | from_yaml | (.controller.type // "") == "daemonset") | filename' "$GITOPS_BASE"/*.yaml 2>/dev/null | sort -u)

echo "==> build pools: prewarm reaches them and the CA hint clears the scheduling floor"
ds_floor=0
tolerating=()
for i in "${!ds_files[@]}"; do
  file="${ds_files[$i]}"
  tolerates_build_taint "$file" "${ds_tol_exprs[$i]}" || continue
  tolerating+=("$(basename "$file" .yaml)")
  while read -r q; do
    [ -n "$q" ] || continue
    if ! bytes="$(mem_bytes "$q")"; then
      echo "FAIL: $file declares an unparseable memory request '$q'" >&2
      fail=1
      continue
    fi
    ds_floor=$((ds_floor + bytes))
  done < <(yq -N "${ds_req_exprs[$i]} | .[]" "$file" 2>/dev/null)
done

# The prewarm DaemonSet is not merely allowed on build nodes — it is REQUIRED
# there, because a cold build node is the only case it exists for.
prewarm="$GITOPS_BASE/build-image-prewarm.yaml"
if [ ! -f "$prewarm" ]; then
  echo "FAIL: $prewarm missing — the BuildKit prewarm DaemonSet must stay in the repo (w1/030)" >&2
  fail=1
elif ! tolerates_build_taint "$prewarm" ".spec.template.spec.tolerations"; then
  echo "FAIL: build-image-prewarm does not tolerate $BUILD_TAINT_KEY=$BUILD_TAINT_VALUE:$BUILD_TAINT_EFFECT," >&2
  echo "      so it is scheduled on the SERVING pool and never on the nodes that run builds" >&2
  echo "      (measured on hetzner-prod 2026-08-17; docs/ADR060 D8)" >&2
  fail=1
fi
# A drifted ref warms the wrong image, which looks identical to warming nothing.
if [ -f "$prewarm" ] && [ -f "$BUILD_SOURCE" ]; then
  prewarm_image="$(yq -N '.spec.template.spec.containers[] | select(.name == "buildkit") | .image' "$prewarm")"
  builder_image="$(go_const defaultBuildkitImage "$BUILD_SOURCE")"
  if [ -z "$builder_image" ]; then
    echo "FAIL: could not read defaultBuildkitImage from $BUILD_SOURCE" >&2
    fail=1
  elif [ "$prewarm_image" != "$builder_image" ]; then
    echo "FAIL: build-image-prewarm warms '$prewarm_image' but builds run '$builder_image'" >&2
    fail=1
  fi
fi

# The native builds' ready copy (w33/m984) goes to every build pool and to no
# other: a build pool without it keeps the operator from ever giving builds the
# copy, or leaves its builds waiting for a pull, and a serving node has no use
# for 8 GB of it. A taint cannot place a pod, so the pools carry a node label,
# in the domain Cluster API copies from a Machine to its Node.
ready_copy="$GITOPS_BASE/native-ready.yaml"
if [ ! -f "$ready_copy" ]; then
  echo "FAIL: $ready_copy missing — native builds go back to a minute before their build command (w33/m984)" >&2
  fail=1
else
  ready_label="$(yq -N '.spec.template.spec.nodeSelector | to_entries | .[] | select(.key == "node.cluster.x-k8s.io/*") | .key + "=" + .value' "$ready_copy")"
  if [ -z "$ready_label" ] || [ "$(wc -l <<<"$ready_label")" -ne 1 ]; then
    echo "FAIL: native-ready selects build nodes by '${ready_label:-no label}', want one node.cluster.x-k8s.io label" >&2
    fail=1
  fi
  if ! tolerates_build_taint "$ready_copy" ".spec.template.spec.tolerations"; then
    echo "FAIL: native-ready does not tolerate $BUILD_TAINT_KEY=$BUILD_TAINT_VALUE:$BUILD_TAINT_EFFECT, so no build node ever holds the ready copy (w33/m984)" >&2
    fail=1
  fi
  ready_holder="$(yq -N '.spec.template.spec.containers[] | select(.name == "hold") | .image' "$ready_copy")"
  if [ "$ready_holder" != "$(go_const defaultBuildkitImage "$BUILD_SOURCE")" ]; then
    echo "FAIL: native-ready holds the copy with '$ready_holder', not the builds' own BuildKit image, which every build node already has" >&2
    fail=1
  fi
  ready_key="${ready_label%%=*}" ready_value="${ready_label#*=}"
  # The build pools, and those whose Machines carry the label: one set.
  build_pools="$(yq -N "select(.kind==\"MachineDeployment\") | select((.metadata.annotations.\"capacity.cluster-autoscaler.kubernetes.io/taints\" // \"\") | test(\"$BUILD_TAINT_KEY\")) | .metadata.name" "$OVERLAY" | sort)"
  labelled_pools="$(yq -N "select(.kind==\"MachineDeployment\") | select(.spec.template.metadata.labels.\"$ready_key\" == \"$ready_value\") | .metadata.name" "$OVERLAY" | sort)"
  if [ "$labelled_pools" != "$build_pools" ]; then
    echo "FAIL: the build pools are [${build_pools//$'\n'/ }]; Machines labelled $ready_label, which native-ready selects: [${labelled_pools//$'\n'/ }]. They must be one set (w33/m984)" >&2
    fail=1
  fi
fi

build_request="$(go_const buildMemoryRequest "$BUILD_SOURCE")"
if [ -z "$build_request" ] || ! build_req_bytes="$(mem_bytes "$build_request")"; then
  echo "FAIL: could not read buildMemoryRequest from $BUILD_SOURCE — the floor must be computed from the real request, never a copied literal" >&2
  fail=1
  build_req_bytes=0
fi
floor=$((build_req_bytes + ds_floor))
echo "    build request $build_request = $(mib "$build_req_bytes")Mi + DaemonSet floor $(mib "$ds_floor")Mi [${tolerating[*]:-none}] = $(mib "$floor")Mi"

build_pool_count=0
while read -r md; do
  [ -n "$md" ] || continue
  build_pool_count=$((build_pool_count + 1))
  hint="$(yq -N "select(.kind==\"MachineDeployment\" and .metadata.name==\"$md\") | .metadata.annotations.\"capacity.cluster-autoscaler.kubernetes.io/memory\"" "$OVERLAY")"
  infra="$(yq -N "select(.kind==\"MachineDeployment\" and .metadata.name==\"$md\") | .spec.template.spec.infrastructureRef.name" "$OVERLAY")"
  server_type="$(yq -N "select(.kind==\"HCloudMachineTemplate\" and .metadata.name==\"$infra\") | .spec.template.spec.type" "$OVERLAY")"
  if [ -z "$hint" ] || ! hint_bytes="$(mem_bytes "$hint")"; then
    echo "FAIL: $md has no readable capacity.cluster-autoscaler.kubernetes.io/memory hint (got '$hint')" >&2
    fail=1
    continue
  fi
  if ! alloc="$(alloc_ki "$server_type")"; then
    echo "FAIL: $md runs unmeasured server type '$server_type' — add its measured allocatable to alloc_ki() and docs/ADR060 before shipping it as a build pool" >&2
    fail=1
    continue
  fi
  alloc_bytes=$((alloc * 1024))
  if ((hint_bytes < floor)); then
    echo "FAIL: $md ($server_type) CA memory hint $hint = $(mib "$hint_bytes")Mi is BELOW the $(mib "$floor")Mi scheduling floor" >&2
    echo "      (build request $(mib "$build_req_bytes")Mi + DaemonSet floor $(mib "$ds_floor")Mi); short by $(mib $((floor - hint_bytes)))Mi." >&2
    echo "      cluster-autoscaler would silently decline to scale this pool up — no error, no event (docs/ADR060 D8)" >&2
    fail=1
  fi
  if ((alloc_bytes < floor)); then
    echo "FAIL: $md ($server_type) real allocatable $(mib "$alloc_bytes")Mi is BELOW the $(mib "$floor")Mi floor; a build cannot be placed on this pool at all" >&2
    fail=1
  fi
  # Simulation must stay CONSERVATIVE: the hint is what CA believes a not-yet-
  # existing node offers, so a hint above real allocatable makes it scale up for
  # pods that will then sit Pending on the node it just created.
  if ((hint_bytes > alloc_bytes)); then
    echo "FAIL: $md ($server_type) CA hint $(mib "$hint_bytes")Mi EXCEEDS measured allocatable $(mib "$alloc_bytes")Mi — scale-from-zero simulation must stay conservative" >&2
    fail=1
  fi
done < <(yq -N "select(.kind==\"MachineDeployment\") | select((.metadata.annotations.\"capacity.cluster-autoscaler.kubernetes.io/taints\" // \"\") | test(\"$BUILD_TAINT_KEY\")) | .metadata.name" "$OVERLAY")

if [ "$build_pool_count" -eq 0 ]; then
  echo "FAIL: no MachineDeployment registers the $BUILD_TAINT_KEY taint — the dedicated build pool (docs/ADR060 D8) is gone" >&2
  fail=1
fi

# D8's headline claim: bex-tenant-lg is the always-warm tier with TWO 7Gi slots.
# It is arithmetic, so it is guarded rather than asserted in prose.
lg_infra="$(yq -N 'select(.kind=="MachineDeployment" and .metadata.name=="bex-tenant-lg") | .spec.template.spec.infrastructureRef.name' "$OVERLAY")"
lg_type="$(yq -N "select(.kind==\"HCloudMachineTemplate\" and .metadata.name==\"$lg_infra\") | .spec.template.spec.type" "$OVERLAY")"
if lg_alloc="$(alloc_ki "$lg_type")"; then
  lg_two=$((2 * build_req_bytes + ds_floor))
  if ((lg_alloc * 1024 < lg_two)); then
    echo "FAIL: bex-tenant-lg ($lg_type) allocatable $(mib $((lg_alloc * 1024)))Mi no longer fits TWO builds + the $(mib "$ds_floor")Mi DaemonSet floor ($(mib "$lg_two")Mi) — D8's two warm slots are gone" >&2
    fail=1
  fi
fi

# ── Dedicated serving pools (w2/m250) ────────────────────────────────────────
# The compute tiers no bex-tenant-0 node can hold run on their own pools
# (lego/types/tiers/tiers.yaml servingPool → bex.co/serving-pool=<pool>). Every
# way this breaks is silent: a pool that loses its taint fills with small
# tiers and is pinned above zero; a pool that loses min 0 is billed forever; a
# tier that outgrows its pool — or one left on bex-tenant-0 that never fit
# it — sits Pending while cluster-autoscaler declines to scale, with no error.
# So the routing, the bootstrap and the arithmetic are all guarded here.
TIERS_FILE="${TIERS_FILE:-lego/types/tiers/tiers.yaml}"
SERVING_KEY="$(go_const ServingPoolKey "$EXECUTION_SOURCE")"
if [ -z "$SERVING_KEY" ]; then
  echo "FAIL: could not read ServingPoolKey from $EXECUTION_SOURCE" >&2
  fail=1
fi

# The user-approved autoscaler ceiling per pool (2026-11-02, .pm/w2/m250). A
# new pool, or a new ceiling, is a spend decision: record it here with it.
serving_pool_max() {
  case "$1" in
    xl) echo 4 ;;
    xxl) echo 2 ;;
    *) return 1 ;;
  esac
}

# vCPUs per Hetzner server type (Hetzner API /server_types). Allocatable CPU
# equals capacity: the kubelet reserves none (no system/kube-reserved flag).
server_vcpus() {
  case "$1" in
    cx33 | cpx32) echo 4 ;;
    cx43 | cpx42) echo 8 ;;
    cx53 | ccx43) echo 16 ;;
    *) return 1 ;;
  esac
}

# cpu_milli converts a Kubernetes CPU quantity to millicores.
cpu_milli() {
  local q="$1" whole frac
  case "$q" in
    *m) echo "${q%m}" ;;
    *.*)
      whole="${q%%.*}"; frac="${q#*.}000"; frac="${frac:0:3}"
      echo $((10#${whole:-0} * 1000 + 10#$frac)) ;;
    *[!0-9]* | "") return 1 ;;
    *) echo $((q * 1000)) ;;
  esac
}

# daemonset_floor <taint key> <taint value>: the memory (bytes) and CPU
# (millicores) every DaemonSet that lands on a tenant node carrying that taint
# requests — "" for an untainted node, where every tenant-eligible DaemonSet
# lands. A DaemonSet pinned to another pool (bex.co/pool != tenant) never runs
# there. Sets ds_mem, ds_cpu and ds_names.
ds_pool_exprs=()
for i in "${!ds_files[@]}"; do
  case "${ds_tol_exprs[$i]}" in
    .spec.source.helm.values*) ds_pool_exprs+=('[select(.spec.source.helm.values != null) | .spec.source.helm.values | from_yaml | .controller.nodeSelector."bex.co/pool"] | .[0] // "tenant"') ;;
    *) ds_pool_exprs+=('[select(.kind == "DaemonSet") | .spec.template.spec.nodeSelector."bex.co/pool"] | .[0] // "tenant"') ;;
  esac
done
# Each DaemonSet's pool and summed requests (with the messages for the ones it
# cannot parse) are read once a run: daemonset_floor runs once per serving pool
# and once more for bex-tenant-0, each time over every file.
declare -A ds_pool_of=() ds_mem_of=() ds_cpu_of=() ds_err_of=()
daemonset_floor() {
  local key="$1" value="$2" i file q bytes milli cpu_expr name mem cpu err
  ds_mem=0 ds_cpu=0 ds_names=()
  for i in "${!ds_files[@]}"; do
    file="${ds_files[$i]}"
    # eval-all with the collector outside the select: one answer per file on
    # both yq 4.44 and 4.5x (see scripts/gitops-validate.sh on the `//` trap).
    [ -n "${ds_pool_of[$i]+set}" ] || ds_pool_of[$i]="$(yq -N ea "${ds_pool_exprs[$i]}" "$file" 2>/dev/null || true)"
    [ "${ds_pool_of[$i]}" = tenant ] || continue
    if [ -n "$key" ] && ! tolerates_taint "$file" "${ds_tol_exprs[$i]}" "$key" "$value" NoSchedule; then
      continue
    fi
    name="$(basename "$file" .yaml)"; [ "$name" != daemonset ] || name="$(basename "$(dirname "$file")")"
    ds_names+=("$name")
    if [ -z "${ds_mem_of[$i]+set}" ]; then
      mem=0 cpu=0 err=""
      while read -r q; do
        [ -n "$q" ] || continue
        if bytes="$(mem_bytes "$q")"; then mem=$((mem + bytes)); else
          err+="FAIL: $file declares an unparseable memory request '$q'"$'\n'
        fi
      done < <(yq -N "${ds_req_exprs[$i]} | .[]" "$file" 2>/dev/null)
      # CPU mirrors the memory expressions; the chart sidecar allowance is the
      # Alloy chart's config-reloader request (10m, chart default — not measured).
      cpu_expr="${ds_req_exprs[$i]//.memory/.cpu}"
      cpu_expr="${cpu_expr//\"50Mi\"/\"10m\"}"
      while read -r q; do
        [ -n "$q" ] || continue
        if milli="$(cpu_milli "$q")"; then cpu=$((cpu + milli)); else
          err+="FAIL: $file declares an unparseable cpu request '$q'"$'\n'
        fi
      done < <(yq -N "$cpu_expr | .[]" "$file" 2>/dev/null)
      ds_mem_of[$i]=$mem ds_cpu_of[$i]=$cpu ds_err_of[$i]=$err
    fi
    ds_mem=$((ds_mem + ds_mem_of[$i])) ds_cpu=$((ds_cpu + ds_cpu_of[$i]))
    if [ -n "${ds_err_of[$i]}" ]; then printf '%s' "${ds_err_of[$i]}" >&2; fail=1; fi
  done
}

md_field() { overlay_one MachineDeployment "$1" "$2"; }
md_hint() { md_field "$1" ".metadata.annotations.\"$2\""; }
# hint <var> <md> <annotation>: md_hint into var, read once a run; tier_fits
# asks for its pool's hints once per tier.
declare -A hint_of=()
hint() {
  local memo="$2|$3"
  [ -n "${hint_of[$memo]+set}" ] || hint_of[$memo]="$(md_hint "$2" "$3")"
  printf -v "$1" '%s' "${hint_of[$memo]}"
}

# tier_fits <id> <cpu> <mem> <disk> <where> <md> <server type>: the tier's pod plus the
# DaemonSet floor (ds_mem/ds_cpu, set by the caller) must fit what the CA
# capacity hint promises AND what the node really allocates.
tier_fits() {
  local id="$1" cpu="$2" mem="$3" disk="$4" where="$5" md="$6" type="$7"
  local cpu_hint mem_hint disk_hint alloc vcpus need_mem need_cpu hint_bytes cpu_m mem_b disk_b
  hint cpu_hint "$md" capacity.cluster-autoscaler.kubernetes.io/cpu
  hint mem_hint "$md" capacity.cluster-autoscaler.kubernetes.io/memory
  if ! cpu_m="$(cpu_milli "$cpu")" || ! mem_b="$(mem_bytes "$mem")"; then
    echo "FAIL: tier $id has an unparseable cpu '$cpu' or memory '$mem' in $TIERS_FILE" >&2; fail=1; return
  fi
  if ! alloc="$(alloc_ki "$type")" || ! vcpus="$(server_vcpus "$type")"; then
    echo "FAIL: $md runs unmeasured server type '$type' — add it to alloc_ki()/server_vcpus() before routing tier $id there" >&2; fail=1; return
  fi
  if ! hint_bytes="$(mem_bytes "$mem_hint")" || ! [[ "$cpu_hint" =~ ^[0-9]+$ ]]; then
    echo "FAIL: $md has no readable cpu/memory capacity hint (cpu='$cpu_hint' memory='$mem_hint')" >&2; fail=1; return
  fi
  need_mem=$((mem_b + ds_mem)); need_cpu=$((cpu_m + ds_cpu))
  if ((need_mem > hint_bytes || need_mem > alloc * 1024 || need_cpu > cpu_hint * 1000 || need_cpu > vcpus * 1000)); then
    echo "FAIL: tier $id ($cpu CPU / $mem) no longer fits $where $md ($type): it needs $need_cpu""m / $(mib "$need_mem")Mi with the DaemonSet floor [${ds_names[*]:-none}]," >&2
    echo "      the CA hint offers ${cpu_hint}000m / $(mib "$hint_bytes")Mi and the node allocates $((vcpus * 1000))m / $(mib $((alloc * 1024)))Mi — it would sit Pending with no scale-up (w2/m250)" >&2
    fail=1
  fi
  if [ -n "$disk" ]; then
    hint disk_hint "$md" capacity.cluster-autoscaler.kubernetes.io/ephemeral-disk
    if ! disk_b="$(mem_bytes "$disk")" || [ -z "$disk_hint" ] || ! hint_bytes="$(mem_bytes "$disk_hint")" || ((disk_b > hint_bytes)); then
      echo "FAIL: tier $id requests $disk ephemeral-storage but $md's CA ephemeral-disk hint is '$disk_hint' — a scale-from-zero template node without room for it fits no pod (w2/m250)" >&2
      fail=1
    fi
  fi
}

# kct_core <name>: a KubeadmConfigTemplate with the per-pool divergences (taints,
# node-labels) removed, as canonical JSON — what must equal bex-tenant-0's.
kct_core() {
  yq -o=json -I=0 -N "select(.kind==\"KubeadmConfigTemplate\" and .metadata.name==\"$1\") | .spec
    | del(.template.spec.joinConfiguration.nodeRegistration.taints)
    | del(.template.spec.joinConfiguration.nodeRegistration.kubeletExtraArgs.\"node-labels\")" "$OVERLAY"
}
tenant_core="$(kct_core bex-tenant-0)"

echo "==> serving pools: every tier lands on a pool it fits, each pool tainted, cold at zero, and in sync with bex-tenant-0"
serving_pools="$(yq -N '[.compute.tiers[] | .servingPool // ""] | unique | .[] | select(. != "")' "$TIERS_FILE")"
for pool in $serving_pools; do
  want_label="$SERVING_KEY=$pool"
  mds="$(yq -N "select(.kind==\"MachineDeployment\") | select((.metadata.annotations.\"capacity.cluster-autoscaler.kubernetes.io/labels\" // \"\") | split(\",\") | contains([\"$want_label\"])) | .metadata.name" "$OVERLAY")"
  if [ "$(printf '%s\n' "$mds" | grep -c .)" -ne 1 ]; then
    echo "FAIL: tiers.yaml routes tiers to serving pool '$pool', but $(printf '%s\n' "$mds" | grep -c .) MachineDeployments advertise $want_label (want exactly one) — those tiers would never schedule" >&2
    fail=1
    continue
  fi
  md="$mds"
  min="$(md_hint "$md" cluster.x-k8s.io/cluster-api-autoscaler-node-group-min-size)"
  max="$(md_hint "$md" cluster.x-k8s.io/cluster-api-autoscaler-node-group-max-size)"
  if [ "$min" != "0" ]; then
    echo "FAIL: serving pool $md min-size is '$min' (want 0 — a node is billed only while a $pool-tier service runs, w2/m250)" >&2
    fail=1
  fi
  if ! want_max="$(serving_pool_max "$pool")"; then
    echo "FAIL: serving pool '$pool' ($md) has no user-approved max in serving_pool_max() — a new pool is a spend decision (w2/m250)" >&2
    fail=1
  elif [ "$max" != "$want_max" ]; then
    echo "FAIL: serving pool $md max-size is '$max' (want $want_max, the user-approved ceiling, w2/m250)" >&2
    fail=1
  fi
  hint taint_hint "$md" capacity.cluster-autoscaler.kubernetes.io/taints
  if [ "$taint_hint" != "$SERVING_KEY=$pool:NoSchedule" ]; then
    echo "FAIL: serving pool $md scale-from-zero taints hint is '$taint_hint' (want $SERVING_KEY=$pool:NoSchedule)" >&2
    fail=1
  fi
  labels_hint="$(md_hint "$md" capacity.cluster-autoscaler.kubernetes.io/labels)"
  if [ "$labels_hint" != "bex.co/pool=tenant,$want_label" ]; then
    echo "FAIL: serving pool $md scale-from-zero labels hint is '$labels_hint' (want bex.co/pool=tenant,$want_label)" >&2
    fail=1
  fi
  # The bootstrap registers the same taint + label at kubelet join; it is the
  # real node, the hints above are only CA's picture of it.
  cfg="$(md_field "$md" .spec.template.spec.bootstrap.configRef.name)"
  kct_taints="$(yq -o=json -I=0 -N ea "[select(.kind==\"KubeadmConfigTemplate\" and .metadata.name==\"$cfg\") | .spec.template.spec.joinConfiguration.nodeRegistration.taints] | .[0] // []" "$OVERLAY")"
  kct_labels="$(overlay_one KubeadmConfigTemplate "$cfg" '.spec.template.spec.joinConfiguration.nodeRegistration.kubeletExtraArgs."node-labels"')"
  if [ "$kct_taints" != "[{\"key\":\"$SERVING_KEY\",\"value\":\"$pool\",\"effect\":\"NoSchedule\"}]" ]; then
    echo "FAIL: $md bootstraps from KubeadmConfigTemplate '$cfg' whose registered taints are $kct_taints (want exactly $SERVING_KEY=$pool:NoSchedule) — without it every tier, build and datastore lands on, and pins, this pool" >&2
    fail=1
  fi
  if [ "$kct_labels" != "bex.co/pool=tenant,$want_label" ]; then
    echo "FAIL: KubeadmConfigTemplate '$cfg' node-labels are '$kct_labels' (want bex.co/pool=tenant,$want_label — the label the tiers' node affinity requires)" >&2
    fail=1
  fi
  if [ -z "$tenant_core" ] || [ "$(kct_core "$cfg")" != "$tenant_core" ]; then
    echo "FAIL: KubeadmConfigTemplate '$cfg' ($md) differs from bex-tenant-0 in more than its taint and node-labels — keep files/preKubeadmCommands/kubeletExtraArgs in sync" >&2
    fail=1
  fi
  infra="$(md_field "$md" .spec.template.spec.infrastructureRef.name)"
  type="$(overlay_one HCloudMachineTemplate "$infra" .spec.template.spec.type)"
  # Own spread group: tenant-0 has no room left under Hetzner's 10-server cap
  # (w2/m250; the spread-group guard above checks the group is declared).
  pg="$(overlay_one HCloudMachineTemplate "$infra" .spec.template.spec.placementGroupName)"
  if [ "$pg" != "tenant-large" ]; then
    echo "FAIL: serving pool $md ($infra) uses placement group '$pg' (want tenant-large: a shared spread group would pass Hetzner's 10-server cap)" >&2
    fail=1
  fi
  hint mem_hint "$md" capacity.cluster-autoscaler.kubernetes.io/memory
  if alloc="$(alloc_ki "$type")" && hint_bytes="$(mem_bytes "$mem_hint")" && ((hint_bytes > alloc * 1024)); then
    echo "FAIL: $md ($type) CA memory hint $mem_hint EXCEEDS its allocatable $(mib $((alloc * 1024)))Mi — scale-from-zero simulation must stay conservative" >&2
    fail=1
  fi
  daemonset_floor "$SERVING_KEY" "$pool"
  echo "    $md ($type): DaemonSet floor $(mib "$ds_mem")Mi / ${ds_cpu}m [${ds_names[*]:-none}]"
  while read -r id cpu mem disk; do
    [ -n "$id" ] || continue
    tier_fits "$id" "$cpu" "$mem" "$disk" "its serving pool" "$md" "$type"
  done < <(yq -N ".compute.tiers[] | select(.servingPool == \"$pool\") | .id + \" \" + .cpu + \" \" + .memory + \" \" + .ephemeralStorage" "$TIERS_FILE")
  # Key Value tiers route by the same pools (w5/m266); their Valkey container
  # is sized by the tier and carries no ephemeral-storage bound.
  while read -r id cpu mem; do
    [ -n "$id" ] || continue
    tier_fits "valkey:$id" "$cpu" "$mem" "" "its serving pool" "$md" "$type"
  done < <(yq -N ".valkey.tiers[] | select(.servingPool == \"$pool\") | .id + \" \" + .cpu + \" \" + .memory" "$TIERS_FILE")
done

# A pool no tier names would only be idle spend headroom; a serving-tainted
# pool a tier does name but no label advertises is caught above.
while read -r md; do
  [ -n "$md" ] || continue
  hint pool_taints "$md" capacity.cluster-autoscaler.kubernetes.io/taints
  pool="$(sed -n "s#^$SERVING_KEY=\([^:]*\):NoSchedule\$#\1#p" <<<"$pool_taints")"
  if [ -z "$pool" ] || ! grep -qx "$pool" <<<"$(printf '%s\n' $serving_pools)"; then
    echo "FAIL: $md carries the $SERVING_KEY taint but no tier in $TIERS_FILE routes to its pool ('$pool')" >&2
    fail=1
  fi
done < <(yq -N "select(.kind==\"MachineDeployment\") | select((.metadata.annotations.\"capacity.cluster-autoscaler.kubernetes.io/taints\" // \"\") | test(\"$SERVING_KEY\")) | .metadata.name" "$OVERLAY")

# Every other tier stays on bex-tenant-0, so it must fit one: a new or grown
# tier that no longer does needs a servingPool, not a Pending service.
tenant0_type="$(overlay_one HCloudMachineTemplate "$tenant0_infra" .spec.template.spec.type)"
daemonset_floor "" ""
echo "    bex-tenant-0 ($tenant0_type): DaemonSet floor $(mib "$ds_mem")Mi / ${ds_cpu}m [${ds_names[*]:-none}]"
while read -r id cpu mem disk; do
  [ -n "$id" ] || continue
  tier_fits "$id" "$cpu" "$mem" "" "the standard serving pool" bex-tenant-0 "$tenant0_type"
done < <(yq -N '.compute.tiers[] | select((.servingPool // "") == "") | .id + " " + .cpu + " " + .memory + " " + .ephemeralStorage' "$TIERS_FILE")
while read -r id cpu mem; do
  [ -n "$id" ] || continue
  tier_fits "valkey:$id" "$cpu" "$mem" "" "the standard serving pool" bex-tenant-0 "$tenant0_type"
done < <(yq -N '.valkey.tiers[] | select((.servingPool // "") == "") | .id + " " + .cpu + " " + .memory' "$TIERS_FILE")

# The build pools' bootstrap is held to the same sync contract.
if [ -z "$tenant_core" ] || [ "$(kct_core bex-tenant-build)" != "$tenant_core" ]; then
  echo "FAIL: KubeadmConfigTemplate bex-tenant-build differs from bex-tenant-0 in more than its taint and node-labels — keep files/preKubeadmCommands/kubeletExtraArgs in sync (docs/ADR060)" >&2
  fail=1
fi

# ── Overflow pool (w22/m1231, docs/ADR053 § Overflow onto cpx) ──────────────
# Eligible services grow onto bex-tenant-0-overflow once the eight cx43 are
# full. Each way it breaks is silent or costly: without its taints every tenant
# pod lands on it and pins it; without the hints the autoscaler never picks it
# or starts nodes nothing can use; without the utilization option it is never
# handed back; under another nodepool label no health check, drain-guard or
# fence covers it. So every fact the record names is pinned here.
echo "==> the overflow pool is tainted, cold at zero, handed back, and in sync with bex-tenant-0"
OVERFLOW_MD=bex-tenant-0-overflow
OVERFLOW_KEY="$(go_const OverflowTaintKey "$EXECUTION_SOURCE")"
OVERFLOW_VALUE="$(go_const OverflowTaintValue "$EXECUTION_SOURCE")"
if [ -z "$OVERFLOW_KEY" ] || [ -z "$OVERFLOW_VALUE" ]; then
  echo "FAIL: could not read OverflowTaintKey/Value from $EXECUTION_SOURCE" >&2
  fail=1
fi
overflow_taints="$OVERFLOW_KEY=$OVERFLOW_VALUE:NoSchedule,$OVERFLOW_KEY=$OVERFLOW_VALUE:PreferNoSchedule"
if [ -z "$(overlay_one MachineDeployment "$OVERFLOW_MD" .metadata.name)" ]; then
  echo "FAIL: MachineDeployment $OVERFLOW_MD is gone: eligible services have nowhere to grow once bex-tenant-0's eight nodes are full (docs/ADR053 § Overflow onto cpx)" >&2
  fail=1
else
  # <field> <want> <why>, read from the MachineDeployment.
  while IFS='|' read -r field want why; do
    got="$(md_field "$OVERFLOW_MD" "$field")"
    if [ "$got" != "$want" ]; then
      echo "FAIL: $OVERFLOW_MD $field is '$got' (want '$want': $why, docs/ADR053 § Overflow onto cpx)" >&2
      fail=1
    fi
  done <<EOF
.metadata.labels.nodepool|bex-tenant-0|the label bex-tenant-0's health checks, drain-guard and the node fence select
.spec.template.metadata.labels.nodepool|bex-tenant-0|the Machine label bex-tenant-0's health checks, drain-guard and the node fence select
.metadata.annotations."cluster.x-k8s.io/cluster-api-autoscaler-node-group-min-size"|0|nothing is billed while it is empty
.metadata.annotations."cluster.x-k8s.io/cluster-api-autoscaler-node-group-max-size"|3|the user-approved ceiling, w22/m1231
.metadata.annotations."cluster.x-k8s.io/autoscaling-options-scaledownutilizationthreshold"|1.0|every overflow node counts as removable, so one is handed back once its pods fit the eight
.metadata.annotations."cluster.x-k8s.io/autoscaling-options-maxnodeprovisiontime"|5m|a refused server is removed before bex-tenant-0-joining-ready-10m recreates it
.metadata.annotations."capacity.cluster-autoscaler.kubernetes.io/cpu"|8|a cpx42's vCPUs
.metadata.annotations."capacity.cluster-autoscaler.kubernetes.io/memory"|16G|a cpx42's memory, below its allocatable
.metadata.annotations."capacity.cluster-autoscaler.kubernetes.io/ephemeral-disk"|200G|every tier pod requests ephemeral-storage, so a template node without it fits none
.metadata.annotations."capacity.cluster-autoscaler.kubernetes.io/labels"|bex.co/pool=tenant|the label tenant pods select
.metadata.annotations."capacity.cluster-autoscaler.kubernetes.io/taints"|$overflow_taints|without them the autoscaler matches every pending tenant pod to the pool
.spec.template.spec.bootstrap.configRef.name|$OVERFLOW_MD|bex-tenant-0's bootstrap plus the two taints
EOF
  t0_provision="$(md_hint bex-tenant-0 cluster.x-k8s.io/autoscaling-options-maxnodeprovisiontime)"
  if [ "$t0_provision" != "5m" ]; then
    echo "FAIL: bex-tenant-0 autoscaling-options-maxnodeprovisiontime is '$t0_provision' (want 5m: a Machine being replaced holds back the overflow pool's scale-up for at most that long, docs/ADR053 § Overflow onto cpx)" >&2
    fail=1
  fi
  cfg="$(md_field "$OVERFLOW_MD" .spec.template.spec.bootstrap.configRef.name)"
  kct_taints="$(yq -o=json -I=0 -N ea "[select(.kind==\"KubeadmConfigTemplate\" and .metadata.name==\"$cfg\") | .spec.template.spec.joinConfiguration.nodeRegistration.taints] | .[0] // []" "$OVERLAY")"
  want_taints="[{\"key\":\"$OVERFLOW_KEY\",\"value\":\"$OVERFLOW_VALUE\",\"effect\":\"NoSchedule\"},{\"key\":\"$OVERFLOW_KEY\",\"value\":\"$OVERFLOW_VALUE\",\"effect\":\"PreferNoSchedule\"}]"
  if [ "$kct_taints" != "$want_taints" ]; then
    echo "FAIL: $OVERFLOW_MD bootstraps from KubeadmConfigTemplate '$cfg' whose registered taints are $kct_taints (want exactly $overflow_taints): without NoSchedule every tenant pod lands on, and pins, the pool" >&2
    fail=1
  fi
  kct_labels="$(overlay_one KubeadmConfigTemplate "$cfg" '.spec.template.spec.joinConfiguration.nodeRegistration.kubeletExtraArgs."node-labels"')"
  if [ "$kct_labels" != "bex.co/pool=tenant" ]; then
    echo "FAIL: KubeadmConfigTemplate '$cfg' node-labels are '$kct_labels' (want bex.co/pool=tenant, bex-tenant-0's)" >&2
    fail=1
  fi
  if [ -z "$tenant_core" ] || [ "$(kct_core "$cfg")" != "$tenant_core" ]; then
    echo "FAIL: KubeadmConfigTemplate '$cfg' ($OVERFLOW_MD) differs from bex-tenant-0 in more than its taints — keep files/preKubeadmCommands/kubeletExtraArgs in sync" >&2
    fail=1
  fi
  overflow_infra="$(md_field "$OVERFLOW_MD" .spec.template.spec.infrastructureRef.name)"
  overflow_spec="$(overlay_one HCloudMachineTemplate "$overflow_infra" '.spec.template.spec.type + " " + .spec.template.spec.placementGroupName + " " + .spec.template.spec.imageName')"
  tenant0_image="$(overlay_one HCloudMachineTemplate "$tenant0_infra" .spec.template.spec.imageName)"
  if [ "$overflow_spec" != "cpx42 tenant-overflow $tenant0_image" ]; then
    echo "FAIL: $OVERFLOW_MD's HCloudMachineTemplate '$overflow_infra' is '$overflow_spec' (want type cpx42 in spread group tenant-overflow on bex-tenant-0's snapshot $tenant0_image, docs/ADR053 § Overflow onto cpx)" >&2
    fail=1
  fi
  # The pool takes the standard tiers bex-tenant-0 does, so each must fit a
  # cpx42 beside the DaemonSets that tolerate the overflow taint.
  overflow_type="${overflow_spec%% *}"
  daemonset_floor "$OVERFLOW_KEY" "$OVERFLOW_VALUE"
  echo "    $OVERFLOW_MD ($overflow_type): DaemonSet floor $(mib "$ds_mem")Mi / ${ds_cpu}m [${ds_names[*]:-none}]"
  while read -r id cpu mem disk; do
    [ -n "$id" ] || continue
    tier_fits "$id" "$cpu" "$mem" "$disk" "the overflow pool" "$OVERFLOW_MD" "$overflow_type"
  done < <(yq -N '.compute.tiers[] | select((.servingPool // "") == "") | .id + " " + .cpu + " " + .memory + " " + .ephemeralStorage' "$TIERS_FILE")
fi



# A Cilium node starts with agent-not-ready:NoSchedule and loses it only after
# the agent converges. Without this startup-taint declaration, CA copies the
# transient taint into its zero-sized node template and concludes that no
# Pending build Pod could fit, permanently defeating cold scale-out.
echo "==> autoscaler version + Cilium startup-taint contract"
autoscaler_startup_taint="$(yq -N '.extraArgs.startup-taint' "$AUTOSCALER_VALUES")"
autoscaler_tag="$(yq -N '.spec.sources[0].helm.parameters[] | select(.name == "image.tag") | .value' "$AUTOSCALER_APP")"
overlay_minor="$(yq -N 'select(.kind=="MachineDeployment" and .metadata.name=="bex-tenant-burst") | .spec.template.spec.version' "$OVERLAY" | sed -E 's/^(v[0-9]+\.[0-9]+).*/\1/')"
autoscaler_minor="$(printf '%s' "$autoscaler_tag" | sed -E 's/^(v[0-9]+\.[0-9]+).*/\1/')"
if [ "$autoscaler_startup_taint" != "node.cilium.io/agent-not-ready" ]; then
  echo "FAIL: autoscaler startup-taint is '$autoscaler_startup_taint' (want node.cilium.io/agent-not-ready for cold Cilium nodes)" >&2
  fail=1
fi
if [ -z "$autoscaler_tag" ] || [ "$autoscaler_minor" != "$overlay_minor" ]; then
  echo "FAIL: autoscaler image '$autoscaler_tag' must match workload Kubernetes minor '$overlay_minor'" >&2
  fail=1
fi

# bex-drain-guard hands single-instance Apps off a node during the delay CA
# sleeps between its ToBeDeletedByClusterAutoscaler taint and its drain
# (w1/m187). Upstream's 5s default would quietly bring the eviction back.
echo "==> autoscaler leaves drain-guard a window before it drains"
delete_delay="$(yq -N '.extraArgs.node-delete-delay-after-taint // ""' "$AUTOSCALER_VALUES")"
case "$delete_delay" in
  [2-9]m | [1-9][0-9]m) ;;
  *)
    echo "FAIL: autoscaler node-delete-delay-after-taint is '$delete_delay' (want whole minutes, at least 2m: drain-guard's window to start a replacement before CA evicts)" >&2
    fail=1
    ;;
esac

# A node that lost Ready after it joined is remediated in about two minutes,
# at most two at once, while one still joining keeps the 600 s CNI convergence
# needs (w10/m779).
# The node fence stamps bex.co/node-joined only on the pools it covers, so the
# split pools and the fence's --machine-selector are one set.
echo "==> every fenced pool splits its MachineHealthCheck into joining (10m) and joined (2m)"
fence_pools="$(yq -N '.spec.template.spec.containers[0].env[] | select(.name == "BEX_NODE_FENCE_MACHINE_SELECTOR") | .value | sub("^nodepool in \\(", "") | sub("\\)$", "") | split(",") | .[]' \
  "$OPERATOR_CONFIG/node-fence/deployment.yaml" | sort | tr '\n' ' ')"
# The fence selects by the nodepool label, which two MachineDeployments may
# share (bex-tenant-0's stopgap pools did until w22/m1229), so pools count once.
worker_pools="$(yq -N 'select(.kind == "MachineDeployment") | .metadata.labels.nodepool' "$OVERLAY" | sort -u | tr '\n' ' ')"
if [ -z "$worker_pools" ] || [ "$fence_pools" != "$worker_pools" ]; then
  echo "FAIL: node-fence covers '$fence_pools' but the worker pools are '$worker_pools'" >&2
  fail=1
fi
# A tenant node whose containerd cannot pull through the image pull proxy is
# replaced once BexImagePullReady, which bex-image-proxy-activate.sh writes,
# stays False five minutes (w41/m15). Only the joined check reads it: its
# maxUnhealthy: 2 holds a template bug or a proxy that relays nothing, where
# the joining check's 100% would replace every new node. The platform pool
# boots without the proxy, so its checks read Ready alone.
for pool in $worker_pools; do
  checks="$(yq -N "select(.kind == \"MachineHealthCheck\" and .spec.selector.matchLabels.nodepool == \"$pool\")
    | [.metadata.name, (.spec.maxUnhealthy | tostring), (.spec.selector.matchLabels[\"bex.co/node-joined\"] // \"-\"),
       ((.spec.selector.matchExpressions // []) | map(.key + \":\" + .operator) | join(\",\")),
       ((.spec.unhealthyConditions // []) | map(.type + \"/\" + .status + \"=\" + .timeout) | sort | join(\",\"))] | join(\" \")" "$OVERLAY" | sed '/^$/d')"
  pull=""
  [ "$pool" = bex-platform ] || pull="BexImagePullReady/False=300s,"
  want="$pool-joining-ready-10m 100% - bex.co/node-joined:DoesNotExist Ready/False=600s,Ready/Unknown=600s
$pool-joined-ready-2m 2 true  ${pull}Ready/False=120s,Ready/Unknown=120s"
  if [ "$checks" != "$want" ]; then
    echo "FAIL: $pool's MachineHealthChecks are not the joining/joined split:" >&2
    printf '%s\n' "$checks" | sed 's/^/    got:  /' >&2
    printf '%s\n' "$want" | sed 's/^/    want: /' >&2
    fail=1
  fi
done
retired="$(yq -N 'select(.kind == "MachineHealthCheck" and (.metadata.name | test("-unhealthy-5m$"))) | .metadata.name' "$OVERLAY")"
if [ -n "$retired" ]; then
  echo "FAIL: retired MachineHealthCheck names are back: $retired" >&2
  fail=1
fi

# 3. The bake must not reintroduce a trimmed package.
echo "==> $PACKER installs no trimmed apt package"
if [ -f "$PACKER" ]; then
  bad="$(grep -nE "apt-get.*install.*$TRIMMED_PKGS" "$PACKER" || true)"
  if [ -n "$bad" ]; then
    echo "FAIL: $PACKER installs a trimmed package (at/jq/unzip/mtr/apt-transport-https):" >&2
    echo "$bad" | sed 's/^/    /' >&2
    fail=1
  fi
else
  echo "FAIL: $PACKER missing — the baked-image recipe must stay in the repo (w1/m36 t001)" >&2; fail=1
fi

# 3a. The base image is pinned, so only the bake's upgrade moves node kernels.
echo "==> $PACKER upgrades to the reviewed kernel"
if [ -f "$PACKER" ]; then
  pk_kernel="$(pk_var kernel_version)"
  if [[ ! "$pk_kernel" =~ ^[0-9]+\.[0-9]+\.[0-9]+-[0-9]+$ ]] \
    || ! grep -Fq 'full-upgrade",' "$PACKER" \
    || ! grep -Fq '"KERNEL_VERSION=${var.kernel_version}"' "$PACKER" \
    || ! grep -Fq '= \"$KERNEL_VERSION\"' "$PACKER" \
    || ! grep -Fq -- '-kernel-${var.kernel_version}' "$PACKER"; then
    echo "FAIL: $PACKER must full-upgrade, pass a strict kernel_version (got '$pk_kernel'), assert the newest installed kernel equals it, and name the snapshot by it" >&2
    fail=1
  fi
fi

# 3b. CAPH requires imageName to resolve to exactly one snapshot. A bake must
# preserve old snapshots for rollback while retiring their active selector.
echo "==> $SNAPSHOT_WORKFLOW retires prior active worker snapshots"
if ! grep -Fq '"caph-image-name=$IMAGE_NAME"' "$SNAPSHOT_WORKFLOW" \
  || ! grep -Fq '"caph-image-name":$retired' "$SNAPSHOT_WORKFLOW" \
  || ! grep -Fq 'test "$active" -eq 1' "$SNAPSHOT_WORKFLOW"; then
  echo "FAIL: snapshot workflow must retire older snapshots for the requested image label and verify exactly one active image" >&2
  fail=1
fi

# 4. The bake pins and the overlay must not drift.
echo "==> $PACKER version pins match the overlay"
if [ -f "$PACKER" ]; then
  ov_containerd="$(grep -oE 'CONTAINERD=[0-9][0-9.]*' "$OVERLAY" | head -1 | cut -d= -f2)"
  ov_runc="$(grep -oE 'RUNC=[0-9][0-9.]*' "$OVERLAY" | head -1 | cut -d= -f2)"
  # Kubernetes itself may lead by one minor mid-hop (checked above).
  for pair in "containerd:$pk_containerd:$ov_containerd" "runc:$pk_runc:$ov_runc"; do
    name="${pair%%:*}"; rest="${pair#*:}"; pk="${rest%%:*}"; ov="${rest##*:}"
    if [ -z "$pk" ] || [ -z "$ov" ]; then
      echo "FAIL: could not read $name version (packer='$pk' overlay='$ov')" >&2; fail=1
    elif [ "$pk" != "$ov" ]; then
      echo "FAIL: $name version drift — packer '$pk' != overlay '$ov'; bump both (infra/packer/README.md § Bumping)" >&2; fail=1
    fi
  done

  echo "==> node-root artifacts use repository-reviewed trust anchors"
  for pair in \
    "containerd:$pk_containerd_sha" \
    "runc:$pk_runc_sha" \
    "kubernetes-key:$pk_k8s_key_sha"; do
    name="${pair%%:*}"; digest="${pair##*:}"
    if [[ ! "$digest" =~ ^[0-9a-f]{64}$ ]]; then
      echo "FAIL: $name trust anchor is not a repository-pinned SHA-256" >&2
      fail=1
    fi
  done
  if grep -Eq '(runc\.sha256sum|\.tar\.gz\.sha256sum)' "$PACKER" "$OVERLAY"; then
    echo "FAIL: node bootstrap must not co-fetch runtime checksum files" >&2
    fail=1
  fi
  if [ "$(pk_var base_image)" != "161547269" ]; then
    echo "FAIL: Packer base image must use the reviewed immutable Hetzner image id" >&2
    fail=1
  fi
  control_plane_prek="$(yq -N 'select(.kind=="KubeadmControlPlane") | .spec.kubeadmConfigSpec.preKubeadmCommands[]' "$OVERLAY")"
  if grep -Eq 'github\.com/(opencontainers|containerd)|pkgs\.k8s\.io|apt-get (update|install)|kubeadm config images pull' <<<"$control_plane_prek"; then
    echo "FAIL: control-plane bootstrap must consume the reviewed snapshot, not download privileged node artifacts" >&2
    fail=1
  fi
  for expected in \
    "/usr/local/bin/containerd --version | grep -q \" v\$CONTAINERD \"" \
    "/usr/local/sbin/runc --version | head -1 | grep -qx \"runc version \$RUNC\"" \
    "kubeadm version -o short | grep -qx \"v\$KUBERNETES_VERSION\""; do
    if ! grep -Fq "$expected" <<<"$control_plane_prek"; then
      echo "FAIL: control-plane bootstrap lacks baked-version assertion: $expected" >&2
      fail=1
    fi
  done
fi

# codex-security round 18 (CWE-494): the sandbox pool's gVisor runtime is the
# kernel boundary for hostile tenant sandboxes, and it installs at BOOTSTRAP.
# The binaries must be verified against SHA-512 digests pinned in this
# repository — a checksum file co-fetched from the same release origin is not a
# trust anchor (a compromised bucket or publisher replaces binary + checksum
# together), so the same-origin .sha256/.sha512 download must never return.
echo "==> $SANDBOX_OVERLAY verifies gVisor against repository-pinned digests"
sandbox_prek="$(yq -N 'select(.kind=="KubeadmConfigTemplate" and .metadata.name=="bex-sandbox") | .spec.template.spec.preKubeadmCommands[]' "$SANDBOX_OVERLAY")"
check_containerd_egress KubeadmConfigTemplate/bex-sandbox "$sandbox_prek"
if grep -Eq 'wget.*\.sha(256|512)' <<<"$sandbox_prek"; then
  echo "FAIL: sandbox bootstrap must not co-fetch gVisor checksum files — the repository-pinned digest is the trust anchor" >&2
  fail=1
fi
if ! grep -Fq 'test "$ARCH" = x86_64' <<<"$sandbox_prek"; then
  echo "FAIL: sandbox bootstrap must fail closed on a non-x86_64 architecture (the pin covers x86_64 alone, which every type the pool runs is)" >&2
  fail=1
fi
if [ "$(echo "$sandbox_prek" | grep -c 'gvisor-x86_64.tar.gz" | sha512sum -c')" -lt 2 ]; then
  echo "FAIL: sandbox bootstrap must verify the gVisor archive with sha512sum -c against the pinned digest, at the install and again in the gate before the join" >&2
  fail=1
fi
gvisor_pins="$(echo "$sandbox_prek" | grep -oE '\b[0-9a-f]{128}\b' | sort -u || true)"
if [ "$(printf '%s\n' "$gvisor_pins" | grep -c .)" -ne 1 ]; then
  echo "FAIL: sandbox bootstrap must pin exactly one gVisor SHA-512 digest (the archive's), got:" >&2
  printf '%s\n' "$gvisor_pins" | sed 's/^/    /' >&2
  fail=1
fi
# w4/m545: upstream's versioned bucket, or a bex build of one release published
# as a release-<version>-bex.<n> tag of github.com/bex-co/gvisor.
gvisor_release="$(echo "$sandbox_prek" | grep -oE 'gvisor/releases/release/[0-9]+\.[0-9]+|github\.com/bex-co/gvisor/releases/download/release-[0-9]+\.[0-9]+-bex\.[0-9]+' | sort -u || true)"
if [ "$(printf '%s\n' "$gvisor_release" | grep -c .)" -ne 1 ]; then
  echo "FAIL: sandbox bootstrap must download gVisor from exactly one versioned URL, upstream's releases/release/<version> or a bex-co/gvisor release-<version>-bex.<n> tag (never latest), got:" >&2
  printf '%s\n' "$gvisor_release" | sed 's/^/    /' >&2
  fail=1
fi
# w9-routine/m1116 (ADR104 D6): raw sockets are the Docker handler's alone. The
# default handler keeps refusing them, and both keep the host rootfs overlay
# that pause and snapshots commit (ADR042 D5).
default_runsc="$(grep -F '> /etc/containerd/runsc.toml' <<<"$sandbox_prek" || true)"
docker_runsc="$(grep -F '> /etc/containerd/runsc-docker.toml' <<<"$sandbox_prek" || true)"
if [ "$(grep -c . <<<"$default_runsc")" -ne 1 ] || ! grep -Fq 'overlay2 = "none"' <<<"$default_runsc" \
  || grep -Eq 'net-raw|packet-socket' <<<"$default_runsc"; then
  echo "FAIL: the sandbox pool's default runsc handler must write overlay2 = \"none\" and no raw or packet socket flag" >&2
  fail=1
fi
if [ "$(grep -c . <<<"$docker_runsc")" -ne 1 ] || ! grep -Fq 'overlay2 = "none"' <<<"$docker_runsc" \
  || ! grep -Fq 'net-raw = "true"' <<<"$docker_runsc" || ! grep -Fq 'allow-packet-socket-write = "true"' <<<"$docker_runsc"; then
  echo "FAIL: the sandbox pool's runsc-docker handler must write overlay2 = \"none\", net-raw and allow-packet-socket-write" >&2
  fail=1
fi


# w2/m81 (docs/ADR072-security-review-round7.md #5 / ADR061 #11 / ADR063 #9):
# every kubelet must request a CA-signed serving certificate — the
# kubelet-csr-approver Argo Application (deploy/gitops/base/
# kubelet-csr-approver.yaml) approves the resulting CSR, and metrics-server's
# --kubelet-certificate-authority (guarded in scripts/gitops-validate.sh)
# only stays safe to keep on if every node actually requests one. CAPH writes
# kubeletExtraArgs as a map (key: value); CAPD writes it as a list
# (- name/value); check both shapes rather than assume one.
echo "==> every kubeletExtraArgs block requests kubelet serving-cert rotation"
CAPD_OVERLAY="${CAPD_OVERLAY_FILE:-infra/clusterapi/overlays/local-capd/cluster.yaml}"
for kubelet_args_file in "$OVERLAY" "$SANDBOX_OVERLAY" "$CAPD_OVERLAY"; do
  [ -f "$kubelet_args_file" ] || continue
  missing="$(yq -o=json -N '[.. | select(has("kubeletExtraArgs"))] | .[].kubeletExtraArgs' "$kubelet_args_file" 2>/dev/null | jq -s '
    [.[] | if (type == "object")
      then (has("rotate-server-certificates") and .["rotate-server-certificates"] == "true")
      else (any(.[]; .name == "rotate-server-certificates" and .value == "true"))
      end] |
    length - (map(select(. == true)) | length)
  ')"
  if [ -z "$missing" ] || [ "$missing" != 0 ]; then
    echo "FAIL: $kubelet_args_file has a kubeletExtraArgs block without rotate-server-certificates: \"true\" (w2/m81) — kubelets there fall back to self-signed serving certs" >&2
    fail=1
  fi
done

# The local CAPD overlay writes the same containerd egress drop-in; without a
# daemon-reload before the restart the drop-in is never loaded, the table check
# after it fails, and no CAPD node ever bootstraps (2026-11-03).
echo "==> $CAPD_OVERLAY reloads systemd before restarting containerd with its egress drop-in"
while IFS= read -r block; do
  if grep -q '20-bex-egress.conf' <<<"$block" && ! grep -q 'systemctl daemon-reload' <<<"$block"; then
    echo "FAIL: $CAPD_OVERLAY writes the containerd egress drop-in without systemctl daemon-reload before the restart" >&2
    fail=1
  fi
done < <(yq -o=json -I=0 -N '[.. | select(has("preKubeadmCommands")) | .preKubeadmCommands | join("\n")] | .[]' "$CAPD_OVERLAY" 2>/dev/null)

# w2 D1 (2026-11-04): Docker Desktop's kernel cannot load nft `socket cgroupv2`,
# so the local overlay denies the metadata address to the whole node host
# instead. It may differ from production's rule, but never drop the deny.
echo "==> $CAPD_OVERLAY still denies the metadata address from the node host"
while IFS= read -r block; do
  if grep -q '20-bex-egress.conf' <<<"$block" \
    && { ! grep -q 'ip daddr 169.254.169.254 counter reject' <<<"$block" \
      || ! grep -q "nft list table inet bex_containerd_egress | grep -q '169.254.169.254'" <<<"$block"; }; then
    echo "FAIL: $CAPD_OVERLAY writes the containerd egress drop-in without denying 169.254.169.254 and verifying the table" >&2
    fail=1
  fi
done < <(yq -o=json -I=0 -N '[.. | select(has("preKubeadmCommands")) | .preKubeadmCommands | join("\n")] | .[]' "$CAPD_OVERLAY" 2>/dev/null)

# w4/m200: the bake must keep installing the reviewed patched kubelet. A
# recipe that drops the step, or a release bump that leaves the patch behind,
# would silently restore the stock reader that joins stdout/stderr records.
echo "==> the node bake installs the reviewed CRI-record kubelet"
pk_kubelet_sha="$(pk_var kubelet_amd64_sha256)"
pk_kubelet_tag="$(pk_var kubelet_release_tag)"
framing_version="$(sed -n 's/^ARG KUBERNETES_VERSION=v//p' "$FRAMING/Dockerfile")"
if ! [[ "$pk_kubelet_sha" =~ ^[0-9a-f]{64}$ ]] \
  || ! grep -qF 'echo \"$KUBELET_AMD64_SHA256  /tmp/kubelet\" | sha256sum --check -' "$PACKER" \
  || ! grep -qF 'install -m 0755 /tmp/kubelet /usr/bin/kubelet' "$PACKER" \
  || [ ! -s "$FRAMING/kubelet-cri-records.patch" ]; then
  echo "FAIL: $PACKER must install the sha256-pinned patched kubelet from $FRAMING (w4/m200)" >&2
  fail=1
fi
if [ "$framing_version" != "$pk_k8s" ] || [[ "$pk_kubelet_tag" != "bex-kubelet/v$pk_k8s-"* ]]; then
  echo "FAIL: patched kubelet (Dockerfile v$framing_version, release $pk_kubelet_tag) does not match the baked Kubernetes v$pk_k8s — rebuild and re-pin it with the bump (w4/m200)" >&2
  fail=1
fi

# A full control-plane roll replaces every node; without the stable host key
# the BEX_SSH_KNOWN_HOSTS pin goes stale and every admin.conf fetch fails until
# a human re-pins (w6/m153 t004/t008, ADR019).
echo "==> $OVERLAY control planes serve the stable SSH host key"
cp_key_secret=bex-control-plane-ssh-host-key
cp_key_stage=/etc/bex/cp-ssh-host-key/ssh_host_ed25519_key
kcp_json="$(yq -o=json -N 'select(.kind == "KubeadmControlPlane") | .spec.kubeadmConfigSpec' "$OVERLAY")"
staged="$(printf '%s' "$kcp_json" | jq -r --arg s "$cp_key_secret" '[.files[]? | select(.contentFrom.secret.name == $s) | .path] | sort | join(",")')"
if [ "$staged" != "$cp_key_stage,$cp_key_stage.pub" ] \
  || ! printf '%s' "$kcp_json" | jq -e --arg c "install -m 0600 -o root -g root $cp_key_stage /etc/ssh/ssh_host_ed25519_key" '.preKubeadmCommands | any(. == $c)' >/dev/null \
  || ! grep -qE "apply_secret(_unchanged)? bex-capi $cp_key_secret" "$APP_CLUSTER_WORKFLOW"; then
  echo "FAIL: KubeadmControlPlane must stage $cp_key_secret and install it as /etc/ssh/ssh_host_ed25519_key, and $APP_CLUSTER_WORKFLOW must create that Secret (w6/m153)" >&2
  fail=1
fi

# The operator mounts its health-probe helper from an `image` volume when
# BEX_HEALTH_PROBE_IMAGE_VOLUME is on (w6/m624). ImageVolume is beta and off by
# default on v1.34: an API server without it drops the volume's source, so the
# Deployment's pods are Invalid, and a kubelet without it cannot mount one. So
# the API server, the control plane's kubelets and the kubelet of every pool
# that runs Apps (bex-tenant-0 and each serving pool) keep the gate.
echo "==> $OVERLAY keeps ImageVolume on the API server and every App pool's kubelet"
image_volume_sites=(
  "KubeadmControlPlane bex-control-plane .spec.kubeadmConfigSpec.clusterConfiguration.apiServer.extraArgs"
  "KubeadmControlPlane bex-control-plane .spec.kubeadmConfigSpec.initConfiguration.nodeRegistration.kubeletExtraArgs"
  "KubeadmControlPlane bex-control-plane .spec.kubeadmConfigSpec.joinConfiguration.nodeRegistration.kubeletExtraArgs"
)
while read -r md; do
  [ -n "$md" ] || continue
  cfg="$(md_field "$md" .spec.template.spec.bootstrap.configRef.name)"
  image_volume_sites+=("KubeadmConfigTemplate ${cfg:-<none>} .spec.template.spec.joinConfiguration.nodeRegistration.kubeletExtraArgs")
done < <(
  echo bex-tenant-0
  echo "$OVERFLOW_MD"
  yq -N "select(.kind==\"MachineDeployment\") | select((.metadata.annotations.\"capacity.cluster-autoscaler.kubernetes.io/taints\" // \"\") | test(\"$SERVING_KEY\")) | .metadata.name" "$OVERLAY"
)
for site in "${image_volume_sites[@]}"; do
  read -r kind name path <<<"$site"
  gates="$(overlay_one "$kind" "$name" "$path.\"feature-gates\"")"
  if ! grep -qx 'ImageVolume=true' <<<"${gates//,/$'\n'}"; then
    echo "FAIL: $kind/$name $path feature-gates is '$gates', want ImageVolume=true among them (w6/m624): the operator's health-probe image volume needs it there" >&2
    fail=1
  fi
done

# w4/m717 (ADR125 D12): every tenant pool activates containerd's HTTPS_PROXY
# (NodePort 30501 -> bex-image-pull-proxy) non-blockingly once Cilium is up,
# keeping Zot + private CIDRs in NO_PROXY and leaving platform/CP/sandbox pools
# untouched so the proxy itself has no circular dependency.
echo "==> $OVERLAY routes tenant-node containerd external pulls via NodePort 30501 without touching platform/CP"
first_proxy_script=""
tenant_kcts=(bex-tenant-0 bex-tenant-0-overflow bex-tenant-build bex-tenant-xl bex-tenant-xxl)
for tenant_kct in "${tenant_kcts[@]}"; do
  proxy_script="$(yq -N "select(.kind==\"KubeadmConfigTemplate\" and .metadata.name==\"$tenant_kct\") | .spec.template.spec.files[] | select(.path == \"/usr/local/sbin/bex-image-proxy-activate.sh\") | .content" "$OVERLAY")"
  # w41/m15: once containerd runs with the proxy, containerd's daemon pulls
  # through it (ctr's transfer service), from its own cgroup and so through
  # bex_containerd_egress, and the answer becomes the Node condition the
  # tenant pools' joined MachineHealthChecks read, written with the kubelet's
  # own credentials. The worker snapshot has no crictl: kubeadm 1.35 no longer
  # installs cri-tools. scripts/image-proxy-activate.test.sh runs the script.
  if ! grep -qF 'timeout 90 "${CTR[@]}" images pull "${PROBE_IMAGE}"' <<<"$proxy_script" \
    || ! grep -qF 'CONDITION="BexImagePullReady"' <<<"$proxy_script" \
    || ! grep -qF 'KUBELET_CONF="/etc/kubernetes/kubelet.conf"' <<<"$proxy_script" \
    || ! grep -qF 'set_condition True PulledThroughProxy' <<<"$proxy_script" \
    || ! grep -qF 'set_condition False ProxyPullFailed' <<<"$proxy_script" \
    || grep -v '^[[:space:]]*#' <<<"$proxy_script" | grep -q 'crictl'; then
    echo "FAIL: KubeadmConfigTemplate/$tenant_kct's bex-image-proxy-activate.sh must pull through the proxy with ctr (the snapshot has no crictl) and write BexImagePullReady with the kubelet's credentials (w41/m15)" >&2
    fail=1
  fi
  if [ -z "$first_proxy_script" ]; then
    first_proxy_script="$proxy_script"
  elif [ "$proxy_script" != "$first_proxy_script" ]; then
    echo "FAIL: KubeadmConfigTemplate/$tenant_kct's bex-image-proxy-activate.sh differs from bex-tenant-0's; keep the tenant activators identical (w41/m15)" >&2
    fail=1
  fi
  proxy_unit="$(yq -N "select(.kind==\"KubeadmConfigTemplate\" and .metadata.name==\"$tenant_kct\") | .spec.template.spec.files[] | select(.path == \"/etc/systemd/system/bex-image-proxy-activate.service\") | .content" "$OVERLAY")"
  proxy_prek="$(yq -N "select(.kind==\"KubeadmConfigTemplate\" and .metadata.name==\"$tenant_kct\") | .spec.template.spec.preKubeadmCommands[]" "$OVERLAY")"
  if ! grep -qF 'PROXY_URL="http://127.0.0.1:30501"' <<<"$proxy_script" \
    || ! grep -qF 'DROPIN="/run/systemd/system/containerd.service.d/30-bex-image-proxy.conf"' <<<"$proxy_script" \
    || ! grep -qF 'zot.bex-registry.svc' <<<"$proxy_script" \
    || ! grep -qF 'zot.local' <<<"$proxy_script" \
    || ! grep -qF '169.254.0.0/16' <<<"$proxy_script" \
    || ! grep -qF 'Environment="HTTPS_PROXY=${PROXY_URL}"' <<<"$proxy_script" \
    || grep -q 'HTTP_PROXY=' <<<"$proxy_script"; then
    echo "FAIL: KubeadmConfigTemplate/$tenant_kct is missing or drifted in /usr/local/sbin/bex-image-proxy-activate.sh (w4/m717)" >&2
    fail=1
  fi
  if ! grep -qF 'ExecStart=/usr/local/sbin/bex-image-proxy-activate.sh' <<<"$proxy_unit" \
    || ! grep -qF 'Type=simple' <<<"$proxy_unit"; then
    echo "FAIL: KubeadmConfigTemplate/$tenant_kct is missing or drifted in bex-image-proxy-activate.service (w4/m717)" >&2
    fail=1
  fi
  if ! grep -qF 'systemctl start --no-block bex-image-proxy-activate.service' <<<"$proxy_prek"; then
    echo "FAIL: KubeadmConfigTemplate/$tenant_kct must start bex-image-proxy-activate.service with --no-block so fresh node bootstrap never deadlocks (w4/m717)" >&2
    fail=1
  fi
done
# w9/159, w33/041, ADR134 D2: every worker node collects unused image layers well
# before the kubelet's 15%-free imagefs eviction point (the default 85% GC
# trigger is that same point). The templates are read from the files, not from a
# list: the platform and sandbox pools were once left off one. The Cloud sandbox
# pool writes its args as a list.
echo "==> every worker pool collects unused images at 70% disk use"
for file in "$OVERLAY" "$SANDBOX_OVERLAY" "${METAL_OVERLAY_FILE:-$(dirname "$OVERLAY")/sandbox-metal.yaml}"; do
  [ -f "$file" ] || continue
  while IFS=$'\t' read -r name gc_args; do
    if [ "$gc_args" != "70/55" ]; then
      echo "FAIL: KubeadmConfigTemplate/$name image-gc-high/low-threshold is '$gc_args', want 70/55 (w9/159, w33/041)" >&2
      fail=1
    fi
  done < <(yq -o=json -I=0 -N 'select(.kind=="KubeadmConfigTemplate")' "$file" |
    jq -r '.metadata.name + "\t" + (.spec.template.spec.joinConfiguration.nodeRegistration.kubeletExtraArgs
      | if type == "array" then from_entries else . end
      | "\(."image-gc-high-threshold")/\(."image-gc-low-threshold")")')
done
for non_tenant in \
  "KubeadmConfigTemplate bex-platform $OVERLAY" \
  "KubeadmControlPlane bex-control-plane $OVERLAY" \
  "KubeadmConfigTemplate bex-sandbox $SANDBOX_OVERLAY"; do
  read -r kind name file <<<"$non_tenant"
  [ -f "$file" ] || continue
  blob="$(yq -N "select(.kind==\"$kind\" and .metadata.name==\"$name\")" "$file")"
  if grep -qE 'bex-image-proxy-activate|127\.0\.0\.1:30501' <<<"$blob"; then
    echo "FAIL: $kind/$name must NOT depend on the tenant image-pull proxy (w4/m717)" >&2
    fail=1
  fi
done

# w6/m331: the bare-metal sandbox pool cannot boot the Cloud snapshot, so its
# installimage post-install script installs what the packer bake does. Every
# pin there, and every pin its bootstrap gate checks, must equal the bake's;
# it must install every package the bake does and write the same SSH, sysctl
# and audit settings; its runsc digests must equal the Cloud sandbox pool's
# (or, until w6/m331 provisions a host, stay the pair below), and Kata must be
# pinned by a repository SHA-256 from one versioned release URL.
METAL_OVERLAY="${METAL_OVERLAY_FILE:-infra/clusterapi/overlays/hetzner-caph/sandbox-metal.yaml}"
if [ -f "$METAL_OVERLAY" ]; then
  echo "==> $METAL_OVERLAY installs the packer bake's pins and gates the join on them"
  metal_post="$(yq -N 'select(.kind=="HetznerBareMetalMachineTemplate") | .spec.template.spec.installImage.postInstallScript' "$METAL_OVERLAY")"
  metal_prek="$(yq -N 'select(.kind=="KubeadmConfigTemplate" and .metadata.name=="bex-sandbox-metal") | .spec.template.spec.preKubeadmCommands[]' "$METAL_OVERLAY")"
  if [ -z "$metal_post" ] || [ -z "$metal_prek" ]; then
    echo "FAIL: $METAL_OVERLAY must carry the HetznerBareMetalMachineTemplate post-install script and the bex-sandbox-metal KubeadmConfigTemplate" >&2
    fail=1
  fi
  check_containerd_egress KubeadmConfigTemplate/bex-sandbox-metal "$metal_prek"
  for pair in KUBERNETES_VERSION:kubernetes_version CONTAINERD:containerd_version RUNC:runc_version \
    RUNC_AMD64_SHA256:runc_amd64_sha256 CONTAINERD_AMD64_SHA256:containerd_amd64_sha256 \
    KUBERNETES_RELEASE_KEY_SHA256:kubernetes_release_key_sha256 KUBELET_RELEASE_TAG:kubelet_release_tag \
    KUBELET_AMD64_SHA256:kubelet_amd64_sha256 KERNEL_VERSION:kernel_version; do
    sh_name="${pair%%:*}"
    pk_name="${pair#*:}"
    metal_pin="$(grep -m1 -oE "^${sh_name}=[^[:space:]]+" <<<"$metal_post" | cut -d= -f2- || true)"
    want="$(pk_var "$pk_name")"
    if [ -z "$want" ] || [ "$metal_pin" != "$want" ]; then
      echo "FAIL: $METAL_OVERLAY post-install $sh_name='$metal_pin' but $PACKER $pk_name='$want' — the metal node must install the bake's pins" >&2
      fail=1
    fi
  done
  for step in 'sha256sum --check -' 'apt-mark hold kubelet kubeadm kubectl' 'install -m 0755 /tmp/kubelet /usr/bin/kubelet' \
    'test "$(ls /boot/vmlinuz-*-generic | sed' 'sshd -t' 'systemctl enable auditd'; do
    if ! grep -Fq -- "$step" <<<"$metal_post"; then
      echo "FAIL: $METAL_OVERLAY post-install must keep the bake's step: $step" >&2
      fail=1
    fi
  done
  # The bake's inline commands as its shell runs them: HCL's \\ and \" undone.
  pk_inline="$(sed -nE 's/^[[:space:]]*"(.*)",?$/\1/p' "$PACKER" | sed -E 's/\\(["\\])/\1/g')"
  apt_packages() { sed -nE 's/^apt-get -y install //p' | tr -d '"' | tr ' ' '\n' | sort -u; }
  pk_packages="$(apt_packages <<<"$pk_inline")"
  missing_packages="$(comm -23 <(printf '%s\n' "$pk_packages") <(apt_packages <<<"$metal_post") | tr '\n' ' ')"
  if [ -z "$pk_packages" ] || [ -n "$missing_packages" ]; then
    echo "FAIL: $METAL_OVERLAY post-install must install every package $PACKER does, and lacks: ${missing_packages:-(none read from the bake)}" >&2
    fail=1
  fi
  # Every command naming one of these files, so a second write counts too.
  for file in /etc/ssh/sshd_config.d/00-bex-hardening.conf /etc/sysctl.d/90-bex-hardening.conf \
    /etc/audit/rules.d/50-bex-hardening.rules; do
    want="$(grep -F -- "$file" <<<"$pk_inline" || true)"
    if [ -z "$want" ] || [ "$(grep -F -- "$file" <<<"$metal_post" || true)" != "$want" ]; then
      echo "FAIL: $METAL_OVERLAY post-install must write $file exactly as $PACKER does" >&2
      fail=1
    fi
  done
  pk_kernel_pin="$(pk_var kernel_version)"
  for check in "uname -r | grep -qx '${pk_kernel_pin}-generic'" "grep -q ' v$(pk_var containerd_version) '" \
    "grep -qx 'runc version $(pk_var runc_version)'" "KUBELET_AMD64_SHA256=$(pk_var kubelet_amd64_sha256)" \
    "grep -qx 'Kubernetes v$(pk_var kubernetes_version)'" 'bex metal bootstrap gate failed' 'exit 1'; do
    if ! grep -Fq -- "$check" <<<"$metal_prek"; then
      echo "FAIL: $METAL_OVERLAY bootstrap gate must check: $check" >&2
      fail=1
    fi
  done
  metal_md_version="$(yq -N 'select(.kind=="MachineDeployment" and .metadata.name=="bex-sandbox-metal") | .spec.template.spec.version' "$METAL_OVERLAY")"
  if [ "$metal_md_version" != "v$(pk_var kubernetes_version)" ]; then
    echo "FAIL: MachineDeployment/bex-sandbox-metal runs '$metal_md_version', but the metal bootstrap installs the bake's v$(pk_var kubernetes_version)" >&2
    fail=1
  fi
  cloud_gvisor="$(echo "$sandbox_prek" | grep -oE '\b[0-9a-f]{128}\b' | sort -u | tr '\n' ' ')"
  metal_gvisor="$(echo "$metal_prek" | grep -oE '\b[0-9a-f]{128}\b' | sort -u | tr '\n' ' ')"
  # w9-routine/m1116 moved the Cloud pool to release-20261102.0-bex.1; the
  # metal template runs nowhere and waits for w6/m331's own decision, so it
  # keeps this one older release until then. w6/m331 copies the pool's install
  # item, Docker handler and gate before it provisions a host, and deletes this.
  metal_waiting="github.com/bex-co/gvisor/releases/download/release-20260622.0-bex.4"
  if [ -z "$metal_gvisor" ] || { [ "$metal_gvisor" != "$cloud_gvisor" ] && ! grep -Fq "$metal_waiting\"" <<<"$metal_prek"; }; then
    echo "FAIL: $METAL_OVERLAY must pin the same gVisor SHA-512 digests as $SANDBOX_OVERLAY" >&2
    fail=1
  fi
  kata_url="$(echo "$metal_prek" | grep -oE 'github\.com/kata-containers/kata-containers/releases/download/[0-9]+\.[0-9]+\.[0-9]+/kata-static-[0-9.]+-amd64\.tar\.zst' | sort -u || true)"
  if [ "$(printf '%s\n' "$kata_url" | grep -c .)" -ne 1 ] || ! grep -qE 'KATA_SHA256=[0-9a-f]{64};' <<<"$metal_prek" \
    || ! grep -Fq 'echo "$KATA_SHA256  kata-static.tar.zst" | sha256sum -c -' <<<"$metal_prek" \
    || grep -Eq 'wget.*\.sha(256|512)' <<<"$metal_prek"; then
    echo "FAIL: $METAL_OVERLAY must download Kata from one versioned static release and verify it against a SHA-256 pinned here (never a co-fetched checksum)" >&2
    fail=1
  fi
  if [ "$(yq -o=json -N '[.. | select(has("kubeletExtraArgs"))] | .[].kubeletExtraArgs["rotate-server-certificates"]' "$METAL_OVERLAY" | tr -d '"')" != "true" ]; then
    echo "FAIL: $METAL_OVERLAY kubelet must request a CA-signed serving certificate (w2/m81)" >&2
    fail=1
  fi
  metal_taints="$(yq -N 'select(.kind=="KubeadmConfigTemplate" and .metadata.name=="bex-sandbox-metal") | .spec.template.spec.joinConfiguration.nodeRegistration.kubeletExtraArgs.register-with-taints' "$METAL_OVERLAY")"
  if ! grep -q 'bex.co/sandbox=true:NoSchedule' <<<"$metal_taints"; then
    echo "FAIL: $METAL_OVERLAY must register its node with the bex.co/sandbox NoSchedule taint" >&2
    fail=1
  fi
fi

# 8. w9/m1192: bex-api holds an instance whose node stopped reporting for the
#    API server's default-unreachable-toleration-seconds; past it the pod is
#    evicted and the operator reports NodeLost anyway. The two must agree: a
#    longer toleration records a node that is still away as nothing, a shorter
#    one evicts before the hold ends. And the node lifecycle controller's grace
#    period is never lowered below Kubernetes' 50 s default, which the
#    2026-12-11 control-plane roll's lease gaps were measured against: a lower
#    one marks nodes Unknown sooner for the same gap (w6/m1094).
echo "==> the unreachable-node toleration matches bex-api's hold, and the node grace period is never lowered"
HOLD_SOURCE="${HOLD_SOURCE_FILE:-lego/backend/internal/store/reconciler.go}"
kcp_cluster_config='select(.kind=="KubeadmControlPlane") | .spec.kubeadmConfigSpec.clusterConfiguration'
# yq applies `// ""` to every document of the overlay and prints a blank line
# for each one that is not the KubeadmControlPlane, so the reads drop them.
unreachable_toleration="$(yq -N "$kcp_cluster_config | .apiServer.extraArgs.\"default-unreachable-toleration-seconds\" // \"\"" "$OVERLAY" | sed '/^$/d')"
unreachable_hold="$(grep -oE '^var nodeUnreachableHold = [0-9]+ \* time\.Second' "$HOLD_SOURCE" | grep -oE '[0-9]+' | head -1 || true)"
if [ -z "$unreachable_hold" ] || [ "$unreachable_toleration" != "$unreachable_hold" ]; then
  echo "FAIL: the API server's default-unreachable-toleration-seconds is '$unreachable_toleration' but bex-api holds an unreachable node's instances for '${unreachable_hold:-?}' s ($HOLD_SOURCE nodeUnreachableHold); keep them equal (w9/m1192)" >&2
  fail=1
fi
node_grace="$(yq -N "$kcp_cluster_config | .controllerManager.extraArgs.\"node-monitor-grace-period\" // \"\"" "$OVERLAY" | sed '/^$/d')"
if [ -n "$node_grace" ]; then
  if [[ "$node_grace" =~ ^(([0-9]+)m)?(([0-9]+)s)?$ ]] && [ -n "${BASH_REMATCH[0]}" ]; then
    grace_seconds=$(( ${BASH_REMATCH[2]:-0} * 60 + ${BASH_REMATCH[4]:-0} ))
  else
    grace_seconds=-1
  fi
  if [ "$grace_seconds" -lt 50 ]; then
    echo "FAIL: kube-controller-manager node-monitor-grace-period '$node_grace' is below Kubernetes' 50s default; a control-plane roll's lease gap then marks workers Unknown sooner (w9/m1192, w6/m1094)" >&2
    fail=1
  fi
fi

# Each app-cluster run applies its own commit's overlay and add-on flags
# (w41/022). A cancelled run can stop mid-`helm upgrade`; a `queue` runs every
# older pending run too, each rolling production back before the newest; and
# another workflow's run in the group would replace a pending app-cluster run.
echo "==> app-cluster runs one at a time, and a newer run replaces a pending one"
app_cluster_group=bex-production-app-cluster
if [ "$(yq '.concurrency.group' "$APP_CLUSTER_WORKFLOW")" != "$app_cluster_group" ] \
  || [ "$(yq '.concurrency."cancel-in-progress"' "$APP_CLUSTER_WORKFLOW")" != false ] \
  || [ -n "$(yq '.concurrency.queue // ""' "$APP_CLUSTER_WORKFLOW")" ]; then
  echo "FAIL: $APP_CLUSTER_WORKFLOW must declare 'concurrency: {group: $app_cluster_group, cancel-in-progress: false}' with no queue, or an older push's run can finish after a newer one's and set production's cluster add-ons back (w41/022)" >&2
  fail=1
fi
for wf in "$WORKFLOWS"/*.yml "$WORKFLOWS"/*.yaml; do
  [ -f "$wf" ] && [ "${wf##*/}" != app-cluster.yml ] || continue
  if grep -qE "^[^#]*$app_cluster_group" "$wf"; then
    echo "FAIL: $wf joins app-cluster's concurrency group $app_cluster_group: its run would replace a pending app-cluster run, and production would miss that commit's overlay and add-ons (w41/022)" >&2
    fail=1
  fi
done

[ "$fail" -eq 0 ] && echo "PASS: CAPH overlay is internally consistent (reviewed snapshot ⟺ no privileged bootstrap downloads)" || { echo "FAIL: see errors above" >&2; exit 1; }

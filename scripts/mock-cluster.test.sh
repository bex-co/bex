#!/usr/bin/env bash
# shellcheck disable=SC2218
# (file-wide: the tests source scripts/mock-cluster.sh and then redefine its
# functions as stubs further down, so ShellCheck 0.10 sees each call before
# the stub it resolves to and reports it as a call to a later definition.)
# Contract tests for scripts/mock-cluster.sh (w7/m148 t006).
#
# These cover the two behaviours that used to fail silently and destructively:
# a second run racing the first, and a failed kubeconfig generation truncating
# the shared config every other session reads. Both are exercised against the
# real functions, with clusterctl/docker/kubectl stubbed — provisioning a CAPD
# cluster is not something a test suite should do.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$repo_root"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

fails=0
ok()   { printf '  ok    %s\n' "$1"; }
bad()  { printf '  FAIL  %s\n' "$1"; fails=$((fails + 1)); }
check(){ if [ "$2" = "$3" ]; then ok "$1"; else bad "$1 (want '$3', got '$2')"; fi; }

# Source definitions only: the guard returns before any provisioning runs.
BEX_MOCK_CLUSTER_LIB=1
export BEX_MOCK_CLUSTER_LIB
# Its docker isolation reads this stand-in for the caller's own config (part 14).
export DOCKER_CONFIG="$tmp/real-docker"
mkdir -p "$DOCKER_CONFIG"
printf '{"credsStore":"osxkeychain","currentContext":"desktop-linux","auths":{"r.example":{"auth":"SECRET"}}}\n' >"$DOCKER_CONFIG/config.json"
# shellcheck source=/dev/null
. scripts/mock-cluster.sh

LOCK_DIR="$tmp/lock"
WL_KUBECONFIG="$tmp/bex.kubeconfig"
PINNED_DIR="$tmp/pinned"

echo "lock ownership:"

acquire_lock >/dev/null
check "acquiring an unheld lock succeeds" "$LOCK_HELD" "1"
check "the lock records the owning pid" "$(cat "$LOCK_DIR/pid")" "$$"

# A live owner must not be displaced. The subshell inherits the held lock dir
# but pretends to be a different process by re-running acquire_lock, which must
# refuse because our own pid is alive.
set +e
( LOCK_HELD=; acquire_lock >/dev/null 2>&1 ) ; rc=$?
set -e
check "a second run refuses while a live owner holds it" "$rc" "1"
check "the refusal left the original owner in place" "$(cat "$LOCK_DIR/pid")" "$$"

# A crashed run leaves a lock whose pid is gone; that must be reclaimable, or
# one crash wedges every future run.
printf '%s\n' "999999" >"$LOCK_DIR/pid"
LOCK_HELD=
acquire_lock >/dev/null
check "a stale lock (dead owner) is reclaimed" "$(cat "$LOCK_DIR/pid")" "$$"

# release_lock must be ownership-aware: not holding it means not removing it.
LOCK_HELD=
release_lock
check "release does nothing when this process does not hold it" \
  "$([ -d "$LOCK_DIR" ] && echo present || echo gone)" "present"
LOCK_HELD=1
release_lock
check "release removes the lock this process holds" \
  "$([ -d "$LOCK_DIR" ] && echo present || echo gone)" "gone"

# A TERM must stop the run AND release the lock. The old `trap release_lock
# INT TERM` released it and then let the run continue without it.
set +e
out="$( (BEX_MOCK_CLUSTER_LIB=1; . scripts/mock-cluster.sh; LOCK_DIR="$tmp/term-lock"; LOCK_HELD=
  acquire_lock >/dev/null; kill -TERM "$(exec sh -c 'echo $PPID')"; echo "continued after TERM") 2>&1)"; rc=$?
set -e
check "a TERM ends the run" "$(grep -c 'continued after TERM' <<<"$out" || true)" "0"
check "a TERM exits 143" "$rc" "143"
check "a TERM releases the lock" "$([ -d "$tmp/term-lock" ] && echo held || echo released)" "released"

echo
echo "kubeconfig publication:"

printf 'PRIOR-CONFIG\n' >"$WL_KUBECONFIG"
prior_sum="$(shasum "$WL_KUBECONFIG" | awk '{print $1}')"

# 1. clusterctl fails -> the shared file must be untouched, not truncated.
clusterctl() { return 1; }
docker() { echo "0.0.0.0:6443"; }
kubectl() { return 0; }
set +e
publish_kubeconfig >/dev/null 2>&1; rc=$?
set -e
check "clusterctl failure is reported" "$rc" "1"
check "clusterctl failure leaves the prior kubeconfig byte-identical" \
  "$(shasum "$WL_KUBECONFIG" | awk '{print $1}')" "$prior_sum"

# 2. A config that disables TLS verification must never be published.
clusterctl() { printf 'server: https://10.0.0.1:6443\ninsecure-skip-tls-verify: true\n'; }
set +e
publish_kubeconfig >/dev/null 2>&1; rc=$?
set -e
check "a TLS-skipping kubeconfig is refused" "$rc" "1"
check "the refusal leaves the prior kubeconfig byte-identical" \
  "$(shasum "$WL_KUBECONFIG" | awk '{print $1}')" "$prior_sum"

# 3. An unreachable apiserver must not be published either.
clusterctl() { printf 'server: https://10.0.0.1:6443\n'; }
kubectl() { return 1; }
set +e
publish_kubeconfig >/dev/null 2>&1; rc=$?
set -e
check "an unreachable apiserver is refused" "$rc" "1"
check "the unreachable refusal leaves the prior kubeconfig byte-identical" \
  "$(shasum "$WL_KUBECONFIG" | awk '{print $1}')" "$prior_sum"

# 4. A rewrite that fails is refused like the rest.
docker() { echo "127.0.0.1:34567"; }
kubectl() { return 0; }
set +e
(private_file() { return 1; }; publish_kubeconfig) >/dev/null 2>&1; rc=$?
set -e
check "a failed server rewrite is refused" "$rc" "1"
check "the failed rewrite leaves the prior kubeconfig byte-identical" \
  "$(shasum "$WL_KUBECONFIG" | awk '{print $1}')" "$prior_sum"

# 4b. The happy path publishes, and rewrites the server to the published port.
#     The file is 0600 from the probe on, whatever the caller's umask and the
#     mode of the file it replaces.
mode_of() { stat -c '%a' "$1" 2>/dev/null || stat -f '%Lp' "$1"; }
probed_mode="$tmp/probed-mode" # the stub sees publish_kubeconfig's own $tmp
kubectl() { mode_of "$KUBECONFIG" >"$probed_mode"; }
chmod 644 "$WL_KUBECONFIG"
set +e
(umask 022; publish_kubeconfig) >/dev/null 2>&1; rc=$?
set -e
check "a valid kubeconfig publishes" "$rc" "0"
check "the server is rewritten to the host-published port" \
  "$(grep -c 'server: https://127.0.0.1:34567' "$WL_KUBECONFIG")" "1"
check "the kubeconfig is 0600 while it is probed" "$(cat "$probed_mode")" "600"
check "the published kubeconfig is 0600" "$(mode_of "$WL_KUBECONFIG")" "600"

# 5. No credential material may reach stdout/stderr.
clusterctl() { printf 'server: https://10.0.0.1:6443\nclient-key-data: SUPERSECRETKEYMATERIAL\n'; }
out="$(publish_kubeconfig 2>&1 || true)"
check "publication never prints credential material" \
  "$(printf '%s' "$out" | grep -c 'SUPERSECRETKEYMATERIAL' || true)" "0"

echo "components the local Argo also ships (w1/127):"
# 6. Argo owns the approver once the local app-of-apps runs: a bootstrap Helm
#    install over it fails on field ownership, so it must not run.
helm_calls="$tmp/helm-calls"
: >"$helm_calls"
helm() { echo "helm $*" >>"$helm_calls"; }
fetch_pinned_chart() { echo "$2/$1.tgz"; }
kubectl() { [ "$*" = "-n argocd get application kubelet-csr-approver" ]; }
install_kubelet_csr_approver >/dev/null
check "an Argo-managed approver gets no Helm install" "$(wc -l <"$helm_calls" | tr -d ' ')" "0"
# 7. A bare mock has no Argo: the approver is installed, with the DNS bypass.
kubectl() { return 1; }
install_kubelet_csr_approver >/dev/null
check "a bare mock installs the approver once, from production's archive" \
  "$(wc -l <"$helm_calls" | tr -d ' '):$(grep -c "^helm upgrade --install kubelet-csr-approver $PINNED_DIR/kubelet-csr-approver.tgz -n kube-system " "$helm_calls")" "1:1"
check "the bare-mock install carries the CAPD DNS bypass" "$(grep -c 'bypassDnsResolution=true' "$helm_calls")" "1"
# 8. metrics-server follows the same rule.
: >"$helm_calls"
kubectl() { [ "$*" = "-n argocd get application metrics-server" ]; }
install_metrics_server >/dev/null
check "an Argo-managed metrics-server gets no Helm install" "$(wc -l <"$helm_calls" | tr -d ' ')" "0"
kubectl() { return 1; }
install_metrics_server >/dev/null
check "a bare mock installs metrics-server once, from production's archive" \
  "$(wc -l <"$helm_calls" | tr -d ' '):$(grep -c "^helm upgrade --install metrics-server $PINNED_DIR/metrics-server.tgz -n kube-system " "$helm_calls")" "1:1"
unset -f helm kubectl fetch_pinned_chart
# shellcheck source=lib/helm-pinned.sh
. scripts/lib/helm-pinned.sh

echo "local-path provisioner (w22/146):"
# 8b. Every dev-N's CNPG databases and Loki bind through this one provisioner.
#     Releases before v0.0.38 deadlock on their config lock, after which no PVC
#     on the cluster gets a volume and no released one is deleted.
lp_calls="$tmp/local-path-calls"
: >"$lp_calls"
kubectl() { echo "kubectl $*" >>"$lp_calls"; [ "$*" != "apply -f -" ] || cat >"$tmp/lp-applied"; }
fetch_pinned_manifest() { echo "fetch $1" >>"$lp_calls"; echo "$tmp/lp.yaml"; }
printf 'kind: Pod\n        image: docker.io/library/busybox\n' >"$tmp/lp.yaml"
install_local_path_provisioner
check "the pinned manifest is applied" "$(grep -cE '^(fetch local-path-storage|kubectl apply -f -)$' "$lp_calls"):$(head -1 "$tmp/lp-applied")" "2:kind: Pod"
check "its helper pods run the pinned busybox" "$(grep -c "^        image: docker.io/library/$BUSYBOX_IMAGE\$" "$tmp/lp-applied")" "1"
lp_version="$(manifest_pin local-path-storage | grep -oE '/v[0-9]+\.[0-9]+\.[0-9]+/' | tr -d /)"
check "the pinned release is v0.0.38 or later" \
  "$(awk -F'[v.]' '{print ($2 > 0 || $3 > 0 || $4 >= 38) ? "fixed" : "deadlocks"}' <<<"$lp_version")" "fixed"
check "it stays on the control-plane node and is the default StorageClass" \
  "$(grep -c '"nodeSelector":{"node-role.kubernetes.io/control-plane":""}' "$lp_calls"):$(grep -c 'is-default-class=true' "$lp_calls")" "1:1"
printf 'kind: Pod\n        image: docker.io/library/other\n' >"$tmp/lp.yaml"
: >"$lp_calls"
check "a manifest whose helper image is not the one pinned here is refused" \
  "$(install_local_path_provisioner 2>/dev/null && echo applied || echo refused):$(grep -c '^kubectl' "$lp_calls" || true)" "refused:0"
unset -f kubectl fetch_pinned_manifest
# shellcheck source=lib/manifests-pinned.sh
. scripts/lib/manifests-pinned.sh

echo "build boundary on a Calico mock:"
# 9. A fresh CAPD mock has no cilium.io CRDs: the boundary must apply without
#    its Cilium policies, keeping the namespace, RBAC and NetworkPolicies.
applied="$tmp/applied.yaml"
kubectl() { cat >"$applied"; }
apply_build_boundary
check "no Cilium object reaches the Calico mock" "$(grep -c '^kind: Cilium' "$applied" || true)" "0"
check "both RoleBindings of both build namespaces are applied" "$(grep -c '^kind: RoleBinding' "$applied")" "4"
unset -f kubectl

echo "no global kube context (w2/m289 t003):"
# 10. Every mgmt-cluster call names the private kubeconfig AND the context, so
#     a cleared or switched ~/.kube/config current-context cannot redirect it.
calls="$tmp/ctx-calls"
: >"$calls"
kubectl() { echo "kubectl $*" >>"$calls"; }
clusterctl() { echo "clusterctl $*" >>"$calls"; printf 'server: https://10.0.0.1:6443\n'; }
docker() { echo "127.0.0.1:34567"; }
mgmt_kubectl get ns capd-system
scale 2 >/dev/null
publish_kubeconfig >/dev/null 2>&1 || true
init_cluster_api >/dev/null
check "every mgmt kubectl call names --kubeconfig and --context" \
  "$(grep '^kubectl' "$calls" | grep -v -- '--request-timeout' | grep -vc -- "--kubeconfig $MGMT_KUBECONFIG --context kind-bex-mgmt" || true)" "0"
check "the mgmt kubectl calls were exercised" "$(grep -c "^kubectl --kubeconfig $MGMT_KUBECONFIG --context kind-bex-mgmt" "$calls")" "2"
check "every clusterctl call names --kubeconfig and --kubeconfig-context" \
  "$(grep '^clusterctl' "$calls" | grep -vc -- "--kubeconfig $MGMT_KUBECONFIG --kubeconfig-context kind-bex-mgmt" || true)" "0"
check "clusterctl get kubeconfig goes through the explicit context" \
  "$(grep -c "^clusterctl --kubeconfig $MGMT_KUBECONFIG --kubeconfig-context kind-bex-mgmt get kubeconfig bex" "$calls")" "1"
check "clusterctl init pins every provider to CAPI_VERSION" \
  "$(grep -c -- "init --core cluster-api:$CAPI_VERSION --bootstrap kubeadm:$CAPI_VERSION --control-plane kubeadm:$CAPI_VERSION --infrastructure docker:$CAPI_VERSION$" "$calls")" "1"
unset -f kubectl clusterctl docker
# 11. No command in the script runs kubectl/clusterctl context-less or
#     switches the global context. Comments are stripped before scanning.
code="$(sed -e 's/^[[:space:]]*#.*//' scripts/mock-cluster.sh)"
check "the script never runs kubectl config use-context/set-context" \
  "$(printf '%s\n' "$code" | grep -cE 'kubectl[^|;]*config (use-context|set-context|unset)' || true)" "0"
check "no bare kubectl/clusterctl in command position" \
  "$(printf '%s\n' "$code" | grep -cE '(^|[;&|(]|\$\(|\|\||&&)[[:space:]]*(kubectl|clusterctl)[[:space:]]' || true)" "0"
check "kind create writes only the private mgmt kubeconfig" \
  "$(printf '%s\n' "$code" | grep -c 'kind create cluster --config infra/local/kind-mgmt.yaml --kubeconfig "$MGMT_KUBECONFIG"')" "1"
# 12. The private mgmt kubeconfig comes from kind itself, is 0600, and a
#     failure leaves the previous one in place; ~/.kube/config is never read.
MGMT_KUBECONFIG="$tmp/mgmt/bex-mgmt.kubeconfig"
kind() { [ "$*" = "get kubeconfig --name bex-mgmt" ] && printf 'current-context: kind-bex-mgmt\n'; }
HOME="$tmp/no-home" refresh_mgmt_kubeconfig
check "refresh writes the kind mgmt kubeconfig privately" "$(cat "$MGMT_KUBECONFIG")" "current-context: kind-bex-mgmt"
check "the mgmt kubeconfig is 0600" "$(mode_of "$MGMT_KUBECONFIG")" "600"
check "refresh never touches \$HOME/.kube" "$([ -e "$tmp/no-home/.kube" ] && echo touched || echo untouched)" "untouched"
kind() { return 1; }
set +e
refresh_mgmt_kubeconfig >/dev/null 2>&1; rc=$?
set -e
check "a kind failure is reported" "$rc" "1"
check "a kind failure keeps the previous mgmt kubeconfig" "$(cat "$MGMT_KUBECONFIG")" "current-context: kind-bex-mgmt"
unset -f kind

echo "helm registry-credential isolation (w2/m289 t004):"
# 13. helm v4 asks docker-credential-osxkeychain whenever its registry config
#     and Docker config hold no auths — so an EMPTY override still hit a locked
#     keychain. The wrapper must point both at one private file that is
#     "configured" (a placeholder auths entry) and names no credential store.
fakebin="$tmp/fakebin"
mkdir -p "$fakebin"
cat >"$fakebin/helm" <<'FAKE'
#!/usr/bin/env bash
{ echo "HELM_REGISTRY_CONFIG=${HELM_REGISTRY_CONFIG:-}"; echo "DOCKER_CONFIG=${DOCKER_CONFIG:-}"; echo "ARGS=$*"; } >>"$HELM_ENV_LOG"
FAKE
chmod +x "$fakebin/helm"
export HELM_ENV_LOG="$tmp/helm-env"
: >"$HELM_ENV_LOG"
# shellcheck source=lib/helm-isolated.sh
. scripts/lib/helm-isolated.sh
BEX_HELM_ISOLATED_DIR="$tmp/helm-registry"
docker_config=$DOCKER_CONFIG
kubectl() { return 1; }
# The stand-in downloads nothing, so the install stops at the missing archive.
PATH="$fakebin:$PATH" install_kubelet_csr_approver >/dev/null 2>&1 || true
unset -f kubectl
reg="$(sed -n 's/^HELM_REGISTRY_CONFIG=//p' "$HELM_ENV_LOG" | head -1)"
dcfg="$(sed -n 's/^DOCKER_CONFIG=//p' "$HELM_ENV_LOG" | head -1)"
check "the chart was fetched through the isolated helm" "$(grep -c 'ARGS=pull kubelet-csr-approver ' "$HELM_ENV_LOG")" "1"
check "helm's registry config is the private file" "$reg" "$tmp/helm-registry/config.json"
check "helm's Docker-config fallback is the same private file" "$dcfg/config.json" "$reg"
check "the private config names no credential store or helper" \
  "$(jq -r '[has("credsStore"), has("credHelpers")] | any' "$reg")" "false"
check "the private config counts as configured (blocks native-store detection)" \
  "$(jq -r '.auths | length > 0' "$reg")" "true"
check "the private config dir is owner-only" "$(mode_of "$dcfg")" "700"
check "helm's isolation leaves the caller's DOCKER_CONFIG alone" "$DOCKER_CONFIG" "$docker_config"
check "the autoscaler installer's helm is isolated too" \
  "$(grep -c 'KUBECONFIG="$MGMT_KUBECONFIG" CHARTS_DIR="$PINNED_DIR" helm_isolated bash scripts/install-autoscaler.sh "$MGMT"' scripts/mock-cluster.sh)" "1"
# A directory another user owns is refused rather than trusted.
if [ "$(id -u)" != 0 ] && [ -d /var/empty ] && [ ! -O /var/empty ]; then
  set +e
  # shellcheck disable=SC2034 # read by helm_isolated_dir
  ( BEX_HELM_ISOLATED_DIR=/var/empty; helm_isolated true ) >/dev/null 2>&1; rc=$?
  set -e
  check "a config dir owned by someone else is refused" "$rc" "1"
fi

echo "Traefik edge from the production pin (w2/m289 t001):"
# 14. The pin is read from deploy/helm-artifacts.lock, and it is the archive
#     production's Argo Application mirrors (same OCI digest).
read -r t_version t_repo t_sha <<<"$(helm_pin traefik)"
check "the Traefik version comes from the lock" "$t_version" "$(awk -F'|' '$1=="traefik"{print $2}' deploy/helm-artifacts.lock)"
check "the Traefik repo comes from the lock" "$t_repo" "https://traefik.github.io/charts"
check "the archive sha256 is pinned" "${#t_sha}" "64"
check "production's Argo traefik Application runs the same locked archive" \
  "$(grep -c "targetRevision: \"$(awk -F'|' '$1=="traefik"{print $5}' deploy/helm-artifacts.lock)\"" deploy/gitops/base/traefik.yaml)" "1"
# 15. An archive that does not match the pinned sha256 is never installed.
tcalls="$tmp/traefik-calls"
: >"$tcalls"
helm() {
  echo "helm $*" >>"$tcalls"
  if [ "$1" = pull ]; then
    local dest="" ver=""
    while [ $# -gt 0 ]; do
      case $1 in --destination) dest=$2; shift ;; --version) ver=$2; shift ;; esac
      shift
    done
    printf 'fake-chart-bytes' >"$dest/traefik-$ver.tgz"
  fi
}
kubectl() { echo "kubectl $*" >>"$tcalls"; [ "$*" != "-n argocd get application traefik" ]; }
set +e
install_traefik >/dev/null 2>&1; rc=$?
set -e
check "a sha256 mismatch is refused" "$rc" "1"
check "a mismatched archive never reaches helm upgrade" "$(grep -c '^helm upgrade' "$tcalls" || true)" "0"
check "a mismatched archive is not kept" "$(find "$PINNED_DIR" -name 'traefik-*')" ""
# 16. The verified archive installs with the production base values, after
#     the namespace exemption and the plugin ConfigMaps.
printf 'fake-chart-bytes' >"$tmp/fake.tgz"
helm_pin() { echo "41.0.0 https://traefik.github.io/charts $(sha256_of "$tmp/fake.tgz")"; }
: >"$tcalls"
install_traefik >/dev/null
check "the verified archive is installed into namespace traefik" \
  "$(grep -cE '^helm upgrade --install traefik .*/traefik-41\.0\.0\.tgz -n traefik -f deploy/gitops/base/values/traefik.values.yaml --wait' "$tcalls")" "1"
check "the edge namespace is exempted from baseline PodSecurity" \
  "$(grep -c 'label namespace traefik pod-security.kubernetes.io/enforce=privileged' "$tcalls")" "1"
check "the plugin ConfigMaps are applied before the release" \
  "$(awk '/apply -k deploy\/gitops\/charts\/traefik-plugins/{p=NR} /^helm upgrade/{h=NR} END{print (p && h && p<h) ? "ordered" : "unordered"}' "$tcalls")" "ordered"
check "every traefik.io CRD the operator writes is waited for" \
  "$(grep -c 'wait --for=condition=established crd/.*traefik.io' "$tcalls")" "4"
# 16a. An archive on disk is used again while it matches, and only then.
: >"$tcalls"
install_traefik >/dev/null
check "a verified archive is not fetched twice" "$(grep -c '^helm pull' "$tcalls" || true):$(grep -c '^helm upgrade' "$tcalls")" "0:1"
printf 'changed' >"$PINNED_DIR/traefik-41.0.0.tgz"
install_traefik >/dev/null
check "one that changed on disk is fetched again" \
  "$(grep -c '^helm pull' "$tcalls"):$(cat "$PINNED_DIR/traefik-41.0.0.tgz")" "1:fake-chart-bytes"
# 17. Argo owns Traefik once the local app-of-apps runs: no bootstrap install.
kubectl() { echo "kubectl $*" >>"$tcalls"; [ "$*" = "-n argocd get application traefik" ]; }
: >"$tcalls"
install_traefik >/dev/null
check "an Argo-managed Traefik gets no Helm call" "$(grep -c '^helm' "$tcalls" || true)" "0"
unset -f helm kubectl
unset -f helm_pin
# shellcheck source=lib/helm-pinned.sh
. scripts/lib/helm-pinned.sh
# 17a. The CNPG operator the manager depends on comes from production's pin
#      too, and is skipped when present or Argo-managed.
check "the CNPG pin is production's cloudnative-pg line" \
  "$(helm_pin cloudnative-pg | awk '{print $1, $2}')" "$(awk -F'|' '$1=="cloudnative-pg"{print $2, $3}' deploy/helm-artifacts.lock)"
ccalls="$tmp/cnpg-calls"
: >"$ccalls"
helm() { echo "helm $*" >>"$ccalls"; }
kubectl() { echo "kubectl $*" >>"$ccalls"; case "$*" in "get crd clusters.postgresql.cnpg.io") return 0 ;; *"get deploy -l app.kubernetes.io/name=cloudnative-pg -o name") echo deployment.apps/cnpg-cloudnative-pg ;; *) return 1 ;; esac; }
install_cnpg
check "an installed CNPG operator is left alone" "$(grep -c '^helm' "$ccalls" || true)" "0"
fetch_pinned_chart() { echo "$tmp/cloudnative-pg-0.29.1.tgz"; }
kubectl() { echo "kubectl $*" >>"$ccalls"; case "$*" in *"wait --for=condition=established crd/clusters.postgresql.cnpg.io"*) return 0 ;; *) return 1 ;; esac; }
: >"$ccalls"
install_cnpg
check "a missing CNPG operator is installed as release cnpg in cnpg-system" \
  "$(grep -c "^helm upgrade --install cnpg $tmp/cloudnative-pg-0.29.1.tgz -n cnpg-system --create-namespace --wait" "$ccalls")" "1"
read -r cnpg_repository cnpg_tag <<<"$(cnpg_operator_image)"
check "it runs production's operator image, not the chart's default" \
  "$(grep -c -- "--set image.repository=$cnpg_repository --set image.tag=$cnpg_tag\$" "$ccalls")" "1"
check "production's operator image is bex's CloudNativePG build (w21/m606)" \
  "$(case "$cnpg_repository:$cnpg_tag" in (ghcr.io/bex-co/bex-operator:cnpg-*@sha256:*) echo bex ;; (*) echo "$cnpg_repository:$cnpg_tag" ;; esac)" "bex"
# An Application without an image pin is refused, never installed with the
# chart's default release.
(cd "$tmp" && mkdir -p deploy/gitops/base && printf '        image:\n          tag: 1.30.1\n' >deploy/gitops/base/cnpg-operator.yaml)
check "a pin without an image repository is refused" "$(cd "$tmp" && cnpg_operator_image >/dev/null 2>&1 && echo accepted || echo refused)" "refused"
: >"$ccalls"
(cd "$tmp" && install_cnpg) >/dev/null 2>&1 || true
check "and installs nothing" "$(grep -c '^helm' "$ccalls" || true)" "0"
unset -f helm kubectl fetch_pinned_chart
# shellcheck source=lib/helm-pinned.sh
. scripts/lib/helm-pinned.sh
check "the bring-up requires the CNPG stage" "$(grep -c '^require "CNPG operator' scripts/mock-cluster.sh)" "1"
check "the operator prerequisites include the CNPG CRD" \
  "$(awk '/^operator_prereqs\(\)/,/^}$/' scripts/mock-cluster.sh | grep -c 'crd/clusters.postgresql.cnpg.io')" "1"
check "the bring-up requires the Traefik stage" "$(grep -c '^require "Traefik edge' scripts/mock-cluster.sh)" "1"
check "the end-state verification checks Traefik CRDs and the edge" \
  "$(grep -cE 'check "Traefik (CRDs established|edge Available)' scripts/mock-cluster.sh)" "2"

echo "nothing a local cluster installs floats:"
# 17aa. Charts come from the lock, manifests from manifests-pinned.sh and
#       busybox by digest, so a local cluster changes only when its pins do.
local_installers="scripts/mock-cluster.sh scripts/dev-env.sh scripts/install-autoscaler.sh scripts/lib/capd-drill.sh"
# shellcheck disable=SC2086 # one path per word
check "no installer takes a chart or a manifest by name or URL" \
  "$(grep -nE 'helm repo |oci://|--repo |apply -f +"?https?:|raw\.githubusercontent|releases/download' $local_installers | grep -vE '^[^:]+:[0-9]+:[[:space:]]*#' || true)" ""
# shellcheck disable=SC2086
check "no installer names a busybox without its digest" \
  "$(grep -noE 'busybox:[0-9][^[:space:]]*' $local_installers | grep -vE '@sha256:[0-9a-f]{64}$' || true)" ""
check "every manifest is pinned by sha256" \
  "$(for name in calico cert-manager local-path-storage; do manifest_pin "$name"; done | grep -cE '^https://[^ ]+ [0-9a-f]{64}$')" "3"
check "cert-manager is production's version" \
  "$(manifest_pin cert-manager | sed -E 's#.*/download/(v[0-9.]+)/.*#\1#')" "$(helm_pin cert-manager | awk '{print $1}')"
acalls="$tmp/autoscaler-calls"; : >"$acalls"
cat >"$fakebin/helm" <<'FAKE'
#!/bin/sh
echo "helm $*" >>"$ACALLS"
[ "$1" != pull ] || for dest in "$@"; do [ ! -d "$dest" ] || printf other >"$dest/cluster-autoscaler-9.58.0.tgz"; done
FAKE
check "the autoscaler's installer refuses an archive that misses the lock" \
  "$(ACALLS="$acalls" PATH="$fakebin:$PATH" bash scripts/install-autoscaler.sh ctx 2>/dev/null && echo installed || echo refused):$(cut -d' ' -f1,2 "$acalls")" "refused:helm pull"

echo "node readiness tolerates a replaced machine (w2/m289):"
# 17b. A Node that vanishes mid-wait (MachineHealthCheck replacement) must not
#      fail the wait once its replacement is Ready.
polls="$tmp/polls"
: >"$polls"
kubectl() {
  echo poll >>"$polls"
  case "$(wc -l <"$polls" | tr -d ' ')" in
  1) printf 'bex-cp Ready control-plane\nbex-tenant-old NotReady <none>\n' ;;
  2) printf 'bex-cp Ready control-plane\n' ;;
  *) printf 'bex-cp Ready control-plane\nbex-tenant-new Ready <none>\n' ;;
  esac
}
BEX_NODE_POLL_SECONDS=0 wait_nodes_ready 30
check "the wait passes once the replacement is Ready" "$?" "0"
kubectl() { printf 'bex-cp Ready control-plane\nbex-tenant NotReady <none>\n'; }
set +e
BEX_NODE_POLL_SECONDS=0 wait_nodes_ready 0; rc=$?
set -e
check "a node that never goes Ready times out" "$rc" "1"
kubectl() { return 1; }
set +e
BEX_NODE_POLL_SECONDS=0 wait_nodes_ready 0; rc=$?
set -e
check "an unreachable apiserver is not 'all Ready'" "$rc" "1"
unset -f kubectl
check "the bring-up waits with the replacement-tolerant poll" \
  "$(grep -c '^require "node readiness (post-CNI)" wait_nodes_ready 300$' scripts/mock-cluster.sh)" "1"

echo "operator subcommand (w2/m289 t002):"
# 18. The pull-policy patch touches only containers on the operator image.
# shellcheck disable=SC2034 # read by the sourced operator_* functions
OPERATOR_IMG=bex-operator:dev
patch="$(operator_pull_policy_patch <<'JSON'
{"spec":{"template":{"spec":{
  "initContainers":[{"name":"probe","image":"bex-operator:dev","imagePullPolicy":"Always"}],
  "containers":[{"name":"manager","image":"bex-operator:dev","imagePullPolicy":"Always"},
                {"name":"sidecar","image":"busybox:1.36","imagePullPolicy":"Always"},
                {"name":"done","image":"bex-operator:dev","imagePullPolicy":"IfNotPresent"}]}}}}
JSON
)"
check "the patch sets IfNotPresent on exactly the operator-image containers" \
  "$(jq -r '[.[] | .path] | join(",")' <<<"$patch")" \
  "/spec/template/spec/containers/0/imagePullPolicy,/spec/template/spec/initContainers/0/imagePullPolicy"
check "an already-IfNotPresent workload needs no patch" \
  "$(operator_pull_policy_patch <<<'{"spec":{"template":{"spec":{"containers":[{"image":"bex-operator:dev","imagePullPolicy":"IfNotPresent"}]}}}}')" ""
# 19. Only bex-system workloads running the image are selected.
kubectl() {
  cat <<'JSON'
{"items":[
 {"kind":"Deployment","metadata":{"name":"bex-controller-manager"},"spec":{"template":{"spec":{"containers":[{"image":"bex-operator:dev"}]}}}},
 {"kind":"DaemonSet","metadata":{"name":"bex-pg-sni-proxy"},"spec":{"template":{"spec":{"containers":[{"image":"bex-operator:dev"}]}}}},
 {"kind":"Deployment","metadata":{"name":"unrelated"},"spec":{"template":{"spec":{"containers":[{"image":"nginx:1"}]}}}}]}
JSON
}
check "workloads on the operator image are found" "$(operator_workloads | tr '\n' ' ')" "deployment/bex-controller-manager daemonset/bex-pg-sni-proxy "
unset -f kubectl
# 20. The image reaches every node the workload cluster reports, byte-exact.
icalls="$tmp/import-calls"
: >"$icalls"
kubectl() { printf 'bex-cp-1\nbex-worker-0-a\nbex-tenant-0-b\n'; }
docker() {
  case $1 in
  save) printf 'IMAGE-TAR' >"$4" ;;
  exec) echo "exec $3 $4 $5 $6 $7 $8 $9 $(cat)" >>"$icalls" ;;
  esac
}
operator_import_image >/dev/null
check "the image is imported on every node" "$(wc -l <"$icalls" | tr -d ' ')" "3"
check "each import feeds ctr the saved image into k8s.io" \
  "$(grep -c '^exec bex-[a-z0-9-]* ctr -n k8s.io images import - IMAGE-TAR$' "$icalls")" "3"
docker() {
  case $1 in
  save) printf 'IMAGE-TAR' >"$4" ;;
  exec) cat >/dev/null; [ "$3" != bex-worker-0-a ] ;;
  esac
}
out="$(operator_import_image 2>&1 || echo "rc=$?")"
check "a failed node import is fatal" "$(grep -c 'rc=1' <<<"$out")" "1"
check "the failed import names the node" "$(grep -c "into node container 'bex-worker-0-a' failed" <<<"$out")" "1"
kubectl() { :; }
docker() { [ "$1" = save ] && printf 'x' >"$4"; }
out="$(operator_import_image 2>&1 || echo "rc=$?")"
check "no nodes at all is fatal, not a silent success" "$(grep -c 'rc=1' <<<"$out")" "1"
unset -f kubectl docker
# 21. make deploy runs GOWORK=off with an ABSOLUTE workload kubeconfig (make
#     -C changes directory) and the dev image.
cat >"$fakebin/make" <<'FAKE'
#!/usr/bin/env bash
echo "KUBECONFIG=$KUBECONFIG GOWORK=$GOWORK ARGS=$*" >"$MAKE_LOG"
FAKE
chmod +x "$fakebin/make"
export MAKE_LOG="$tmp/make-log"
(WL_KUBECONFIG=infra/local/bex.kubeconfig; PATH="$fakebin:$PATH" operator_make_deploy)
check "make deploy targets the absolute workload kubeconfig, GOWORK=off, the dev image" \
  "$(cat "$MAKE_LOG")" "KUBECONFIG=$repo_root/infra/local/bex.kubeconfig GOWORK=off ARGS=-C lego/operator deploy IMG=bex-operator:dev"
# 22. The steps run in dependency order, and the first failure stops the run
#     with that step's name.
steps="$tmp/steps"
: >"$steps"
wl_kubectl() { echo "wl $*" >>"$steps"; }
operator_prereqs() { echo prereqs >>"$steps"; }
operator_build() { echo build >>"$steps"; }
operator_import_image() { echo import >>"$steps"; }
operator_make_deploy() { echo deploy >>"$steps"; }
operator_roll() { echo roll >>"$steps"; }
operator_wait() { echo wait >>"$steps"; }
operator_registry_credentials() { echo regcreds >>"$steps"; }
operator_set_platform() { echo platform >>"$steps"; }
operator_static_credentials() { echo staticcreds >>"$steps"; }
operator_set_static_store() { echo staticstore >>"$steps"; }
operator_static_server_ready() { echo staticready >>"$steps"; }
deploy_operator >/dev/null
check "operator steps run in order" \
  "$(grep -vE '^wl (--request-timeout|-n bex-system get deploy,ds)' "$steps" |
     sed -e 's/^wl apply -f deploy\/gitops\/base\/operator-apps-rbac.yaml$/rbac/' \
         -e 's/^wl apply -f deploy\/gitops\/base\/operator-registry-rbac.yaml$/regrbac/' \
         -e 's/^wl apply -f deploy\/gitops\/base\/operator-backup-minter-rbac.yaml$/keyrbac/' | tr '\n' ' ')" \
  "prereqs build import deploy rbac regrbac keyrbac regcreds staticcreds staticstore platform roll wait staticready "
operator_make_deploy() { echo deploy >>"$steps"; return 1; }
: >"$steps"
set +e
out="$( (deploy_operator) 2>&1)"; rc=$?
set -e
check "a failed step stops the run" "$rc" "1"
check "the failure names its step" "$(grep -c "operator step 'make -C lego/operator deploy IMG=bex-operator:dev' failed" <<<"$out")" "1"
check "nothing after the failed step runs" "$(grep -cE '^(roll|wait)$' "$steps" || true)" "0"
unset -f wl_kubectl operator_set_platform operator_static_credentials operator_set_static_store operator_static_server_ready
eval "$(awk '/^operator_set_platform\(\)/,/^}$/' scripts/mock-cluster.sh)"
# 22b. BEX_IMAGE_PLATFORM follows the nodes' one architecture (w2/m293 t007):
#      arm64 on the Apple-Silicon mock, amd64 elsewhere; a mixed, unknown or
#      empty node set is refused rather than guessed.
pcalls="$tmp/platform-calls"
node_archs='arm64\narm64\narm64\n'
wl_kubectl() {
  case "$*" in
  "get nodes -o jsonpath="*) printf "$node_archs" ;;
  *) echo "wl $*" >>"$pcalls" ;;
  esac
}
: >"$pcalls"
check "arm64 nodes map to linux/arm64" "$(operator_image_platform)" "linux/arm64"
operator_set_platform >/dev/null
check "the manager container gets BEX_IMAGE_PLATFORM=linux/arm64" \
  "$(cat "$pcalls")" "wl -n bex-system set env deploy/bex-controller-manager -c manager BEX_IMAGE_PLATFORM=linux/arm64"
node_archs='amd64\namd64\n'
check "amd64 nodes map to production's linux/amd64" "$(operator_image_platform)" "linux/amd64"
for node_archs in 'amd64\narm64\n' 's390x\n' ''; do
  : >"$pcalls"
  set +e
  out="$(operator_set_platform 2>&1)"; rc=$?
  set -e
  check "node architectures '$node_archs' are refused" "$rc" "1"
  check "a refused node set patches nothing" "$(cat "$pcalls")" ""
done
check "the refusal names the architectures it saw" \
  "$(node_archs='amd64\narm64\n'; operator_image_platform 2>&1 >/dev/null | grep -c "'amd64 arm64'")" "1"
unset -f wl_kubectl
check "the manager reads BEX_IMAGE_PLATFORM" \
  "$(grep -c 'os.Getenv("BEX_IMAGE_PLATFORM")' lego/operator/cmd/manager/main.go)" "1"
check "config/ leaves BEX_IMAGE_PLATFORM unset (production linux/amd64)" \
  "$(grep -rc BEX_IMAGE_PLATFORM lego/operator/config deploy/gitops | grep -vc ':0$' || true)" "0"
# 23. Unknown subcommands are refused before the lock is taken.
set +e
out="$(env -u BEX_MOCK_CLUSTER_LIB bash scripts/mock-cluster.sh bogus 2>&1)"; rc=$?
set -e
check "an unknown subcommand exits 2" "$rc" "2"
check "the usage names the operator subcommand" "$(grep -c 'operator' <<<"$out")" "1"

unset -f operator_registry_credentials
eval "$(awk '/^operator_registry_credentials\(\)/,/^}$/' scripts/mock-cluster.sh)"

echo "platform registry: Zot from the production pin (w2/m293 t001/t002):"
# 24. The archive, values and Service are production's.
check "the Zot pin is production's lock line" \
  "$(helm_pin zot | awk '{print $1, $2}')" "$(awk -F'|' '$1=="zot"{print $2, $3}' deploy/helm-artifacts.lock)"
check "production's Argo zot Application runs the same locked archive" \
  "$(grep -c "targetRevision: \"$(awk -F'|' '$1=="zot"{print $5}' deploy/helm-artifacts.lock)\"" deploy/gitops/base/zot.yaml)" "1"
zvals="$(zot_values)"
check "the values are production's (NodePort 30500 behind :5000)" \
  "$(yq '.service.type + " " + (.service.port|tostring) + " " + (.service.nodePort|tostring)' <<<"$zvals")" "NodePort 5000 30500"
check "the config and htpasswd come from the external Secrets the operator manages" \
  "$(yq '[.mountConfig, (.externalSecrets[].secretName)] | join(" ")' <<<"$zvals")" "false zot-config zot-htpasswd"
check "the claim takes the cluster default, not production's LUKS class" \
  "$(yq '.pvc | has("storageClassName")' <<<"$zvals") $(yq '.spec.source.helm.values | from_yaml | .pvc.storageClassName' deploy/gitops/base/zot.yaml)" "false hcloud-volumes-luks"
check "the containerd hosts.toml on every local-capd pool points the registry name at that NodePort" \
  "$(grep -c "printf 'server = \"http://127.0.0.1:30500\"" infra/clusterapi/overlays/local-capd/cluster.yaml)" "3"
# 25. The seeded zot-config is the operator's canonical base: same port,
#     htpasswd path, builder identity, platform builder repo and GC delay as
#     lego/operator/internal/registry, and anonymous access denied.
seed="$(zot_seed_config)"
go_const() { grep -hE "^\s*$1\s*=" lego/operator/internal/registry/*.go | grep -v _test | head -1 | sed -E 's/.*= *"([^"]*)".*/\1/'; }
check "the seed listens on the operator's zotHTTPPort" "$(jq -r .http.port <<<"$seed")" "$(go_const zotHTTPPort)"
check "the seed reads the htpasswd at the operator's zotHTPasswdPath" "$(jq -r .http.auth.htpasswd.path <<<"$seed")" "$(go_const zotHTPasswdPath)"
check "the seed's adminPolicy is the operator's builder identity with read/create/update/delete" \
  "$(jq -r '.http.accessControl.adminPolicy | (.users|join(",")) + " " + (.actions|join(","))' <<<"$seed")" "$(go_const zotBuilderUser) read,create,update,delete"
check "the seed denies anonymous access on **" \
  "$(jq -r '.http.accessControl.repositories["**"].defaultPolicy // [] | length' <<<"$seed")" "0"
check "the platform builder repository is read-only for authenticated users" \
  "$(jq -r --arg r "$(go_const platformBuilderRepository)" '.http.accessControl.repositories[$r].defaultPolicy | join(",")' <<<"$seed")" "read"
check "the seed lets kpack's user, and nobody else, push the platform builder" \
  "$(jq -c --arg r "$(go_const platformBuilderRepository)" '.http.accessControl.repositories[$r].policies' <<<"$seed")" \
  "[{\"users\":[\"$(go_const zotKpackBuilderUser)\"],\"actions\":[\"read\",\"create\",\"update\"]}]"
check "the seed's GC delay is the operator's ZotGCDelay" "$(jq -r .storage.gcDelay <<<"$seed")" "$(go_const ZotGCDelay)"
check "the seed names no retired bex-puller" "$(grep -c bex-puller <<<"$seed" || true)" "0"
# Zot gives a tag to the first rule that matches it, so the live- and source-
# rules only apply before the catch-all (w8/m156, w41/m14).
check "the seed keeps live- and source- tags by their own rules, listed before the catch-all" \
  "$(jq -c '[.storage.retention.policies[0].keepTags[] | .patterns[0] + "=" + (.mostRecentlyPushedCount|tostring)]' <<<"$seed")" '["^live-.*=10","^source-.*=2",".*=5"]'
# 26. Credentials: a verifying dev password is kept; anything else re-mints a
#     random one through registry-secrets.sh with .env ignored, never printed.
regcalls="$tmp/regsecrets-calls"
cat >"$tmp/fake-registry-secrets.sh" <<'FAKE'
#!/usr/bin/env bash
printf 'noenv=%s pwlen=%s pwhex=%s ns=%s registry=%s kpack=%s\n' "$BEX_REGISTRY_SECRETS_NO_ENV_FILE" \
  "${#BEX_REGISTRY_BUILDER_PASSWORD}" "$([[ $BEX_REGISTRY_BUILDER_PASSWORD =~ ^[0-9a-f]+$ ]] && echo yes || echo no)" \
  "$REGISTRY_NS" "$BEX_REGISTRY" "$BEX_KPACK_NAMESPACE" >>"$REGCALLS"
printf '%s\n' "$BEX_REGISTRY_BUILDER_PASSWORD" >"$REGCALLS.pw"
FAKE
export REGCALLS="$regcalls"
REGISTRY_SECRETS_SCRIPT="$tmp/fake-registry-secrets.sh"
dev_pw=0123456789abcdef0123456789abcdef
dev_hash="$(printf '%s\n' "$dev_pw" | "$HTPASSWD_BIN" -nB -i bex-builder)"
push_json() { jq -cn --arg pw "$1" '{data: {"config.json": ({auths: {"zot.bex-registry.svc:5000": {username: "bex-builder", password: $pw}}} | tojson | @base64)}}'; }
htpasswd_json() { jq -cn --arg h "$1" '{data: {htpasswd: ($h + "\napp-tea-x-web:$2y$05$abc" | @base64)}}'; }
fake_pw="$dev_pw"; fake_hash="$dev_hash"; fake_missing=; fake_config=
wl_kubectl() {
  case "$*" in
  "-n bex-registry get secret bex-registry-push -o json") push_json "$fake_pw" ;;
  *"get secret zot-htpasswd -o json") htpasswd_json "$fake_hash" ;;
  "-n bex-registry get secret bex-registry-push" | "-n bex-system get secret bex-registry-push-kpack") [ "$fake_missing" != "$5" ] ;;
  *"get secret zot-config --ignore-not-found -o json")
    [ -z "$fake_config" ] || jq -n --arg c "$fake_config" '{metadata: {name: "zot-config"}, data: {"config.json": ($c | @base64)}}' ;;
  "replace -f -") jq -c '.data["config.json"] | @base64d | fromjson' >"$tmp/zot-config-written" ;;
  *) return 0 ;;
  esac
}
: >"$regcalls"
out="$(ensure_registry_credentials; echo "rotated=$REGISTRY_CREDS_ROTATED")"
check "a password that verifies against zot-htpasswd is kept" "$(wc -l <"$regcalls" | tr -d ' ')" "0"
check "keeping it is not a rotation" "$(grep -c 'rotated=$' <<<"$out")" "1"
fake_hash="$(printf 'other\n' | "$HTPASSWD_BIN" -nB -i bex-builder)"
ensure_registry_credentials >"$tmp/regout"
check "a hash that no longer verifies re-mints through registry-secrets.sh" "$(wc -l <"$regcalls" | tr -d ' ')" "1"
check "the re-mint is a rotation (Zot must restart)" "$REGISTRY_CREDS_ROTATED" "1"
check "the minted password is 32 random hex chars, .env ignored, production names" \
  "$(cat "$regcalls")" "noenv=1 pwlen=32 pwhex=yes ns=bex-registry registry=zot.bex-registry.svc:5000 kpack=bex-system"
check "the minted password is never printed" "$(grep -cF "$(cat "$regcalls.pw")" "$tmp/regout" || true)" "0"
check "a second mint draws a different password" "$([ "$(cat "$regcalls.pw")" != "$dev_pw" ] && echo differs)" "differs"
fake_hash="$dev_hash"
for fake_missing in bex-registry-push bex-registry-push-kpack; do
  : >"$regcalls"
  ensure_registry_credentials >/dev/null
  check "a missing $fake_missing re-mints the set" "$(wc -l <"$regcalls" | tr -d ' ')" "1"
done
fake_missing=; fake_pw=; : >"$regcalls"
ensure_registry_credentials >/dev/null
check "no push Secret at all mints one" "$(wc -l <"$regcalls" | tr -d ' ')" "1"
# A cluster from before bex-kpack-builder: its config gains the seed's rule for
# the shared builder, and nothing else in it moves.
fake_config="$(jq -c '.http.accessControl.repositories |= (.["bex-cnb-builder"] = {defaultPolicy: ["read"]} | .["tea-x/web"] = {policies: [{users: ["app-tea-x-web"], actions: ["read"]}]})' <<<"$seed")"
rm -f "$tmp/zot-config-written"; zot_grant_kpack_builder
check "an older zot-config gains kpack's grant and keeps every other rule" \
  "$(jq -S . "$tmp/zot-config-written")" \
  "$(jq -S '.http.accessControl.repositories["tea-x/web"] = {policies: [{users: ["app-tea-x-web"], actions: ["read"]}]}' <<<"$seed")"
fake_config="$(cat "$tmp/zot-config-written")"; rm -f "$tmp/zot-config-written"; zot_grant_kpack_builder
check "a zot-config that grants it already is not written" "$([ -e "$tmp/zot-config-written" ] && echo written)" ""
unset -f wl_kubectl push_json htpasswd_json go_const
eval "$(awk '/^wl_kubectl\(\)/' scripts/mock-cluster.sh)"
# registry-secrets.sh itself: BEX_REGISTRY_SECRETS_NO_ENV_FILE=1 keeps a
# repo .env from replacing the dev password (here .env empties it).
rs="$tmp/rs-repo"; mkdir -p "$rs/scripts/ops/lib"
cp scripts/registry-secrets.sh "$rs/scripts/"; cp scripts/ops/lib/secret-install.sh scripts/ops/lib/env-file.sh "$rs/scripts/ops/lib/"
printf 'BEX_REGISTRY_BUILDER_PASSWORD=\n' >"$rs/.env"; chmod 600 "$rs/.env"
printf '#!/bin/sh\nexit 0\n' >"$fakebin/htpasswd"; chmod +x "$fakebin/htpasswd"
set +e
PATH="$fakebin:$PATH" DRY_RUN=1 BEX_REGISTRY_BUILDER_PASSWORD="$dev_pw" bash "$rs/scripts/registry-secrets.sh" >/dev/null 2>&1; rc_env=$?
PATH="$fakebin:$PATH" DRY_RUN=1 BEX_REGISTRY_SECRETS_NO_ENV_FILE=1 BEX_REGISTRY_BUILDER_PASSWORD="$dev_pw" \
  bash "$rs/scripts/registry-secrets.sh" >/dev/null 2>&1; rc_noenv=$?
set -e
check "registry-secrets.sh still loads .env by default (production path unchanged)" "$rc_env" "1"
check "BEX_REGISTRY_SECRETS_NO_ENV_FILE=1 skips .env" "$rc_noenv" "0"
# A rotation refreshes bex-builder and keeps every user the operator minted, or
# deploys, sandbox saves and resumes would fail until its next pass.
printf '#!/bin/sh\ncat >/dev/null; echo "$3:new-hash"\n' >"$fakebin/htpasswd"
cat >"$fakebin/kubectl" <<'FAKE'
#!/usr/bin/env bash
case "$*" in
"-n bex-registry get secret zot-htpasswd --ignore-not-found -o jsonpath={.data['htpasswd']}")
  [ -z "${FAIL_READ:-}" ] || { echo "Unable to connect to the server: net/http: TLS handshake timeout" >&2; exit 1; }
  printf '%s' "${OLD_HTPASSWD:-}" | base64 | tr -d '\n' ;;
"-n bex-registry get secret zot-config --ignore-not-found -o jsonpath={.data['config\.json']}")
  printf '%s' "${ZOT_CONFIG_LIVE:-}" | base64 | tr -d '\n' ;;
"-n bex-system get secret bex-registry-push-kpack --ignore-not-found -o jsonpath={.data['\.dockerconfigjson']}")
  printf '%s' "${OLD_KPACK:-}" | base64 | tr -d '\n' ;;
"-n bex-build get secret bex-registry-push bex-registry-push-kpack bex-registry-pull --ignore-not-found -o name")
  printf '%s' "${OLD_COPIES_LIVE:-}" ;;
"apply -f -") cat >>"$APPLIED" ;;
esac
FAKE
chmod +x "$fakebin/kubectl"
old_htpasswd="$(printf '%s\n' bex-builder:old bex-puller:x app-tea-x-web:a snap-tea-x-sandbox:b \
  bex-sandbox-meter:c bex-sandbox-reaper:d bex-sandbox-importer:e bex-sandbox-committer:f)"
registry_run() { # ENV=VALUE...: registry-secrets.sh; sets $rc, its stderr in $tmp/rs-err, what it applied in $tmp/rs-applied
  : >"$tmp/rs-applied"
  if env APPLIED="$tmp/rs-applied" PATH="$fakebin:$PATH" BEX_REGISTRY_SECRETS_NO_ENV_FILE=1 \
    BEX_REGISTRY_BUILDER_PASSWORD="$dev_pw" "$@" bash "$rs/scripts/registry-secrets.sh" >"$tmp/rs-out" 2>"$tmp/rs-err"; then rc=0; else rc=$?; fi
}
registry_users() { # the docker configs in $tmp/rs-applied, one "namespace/name user" a line
  awk '$1 == "name:" {n = $2} $1 == "namespace:" {ns = $2} $1 == "config.json:" || $1 == ".dockerconfigjson:" {print ns "/" n, $2}' "$tmp/rs-applied" |
    while read -r secret encoded; do
      echo "$secret $(base64 -d <<<"$encoded" | jq -r '[.auths[].username] | unique | join(",")')"
    done
}
kpack_login() { base64 -d <<<"$(sed -n 's/^  .dockerconfigjson: //p' "$tmp/rs-applied")"; }
registry_run OLD_HTPASSWD="$old_htpasswd"
check "a rotation renews bex-builder, keeps the operator's users and drops the rest" \
  "$(sed -n 's/^  htpasswd: //p' "$tmp/rs-applied" | base64 -d | tr '\n' ' ')" \
  "bex-builder:new-hash bex-kpack-builder:new-hash app-tea-x-web:a snap-tea-x-sandbox:b bex-sandbox-meter:c bex-sandbox-reaper:d bex-sandbox-importer:e bex-sandbox-committer:f"
check "bex-builder's credential goes to bex-registry alone, and kpack gets its own user's" \
  "$(registry_users)" "bex-registry/bex-registry-push bex-builder
bex-system/bex-registry-push-kpack bex-kpack-builder"
check "no Secret is written to the build namespace" "$(grep -c 'namespace: bex-build' "$tmp/rs-applied" || true)" "0"
minted="$(kpack_login)"
check "kpack's password is not bex-builder's" "$(grep -cF "$dev_pw" <<<"$minted" || true)" "0"
registry_run OLD_HTPASSWD="$old_htpasswd" OLD_KPACK="$minted"
check "a re-run keeps kpack's password" "$(kpack_login)" "$minted"
registry_run OLD_HTPASSWD="$old_htpasswd" OLD_KPACK="${minted//bex-kpack-builder/bex-builder}"
check "a Secret that held another user's login gets a new password" \
  "$rc $([ "$(kpack_login)" != "$minted" ] && echo new) $(jq -r '.auths[].username' <<<"$(kpack_login)" | sort -u)" "0 new bex-kpack-builder"
registry_run ZOT_CONFIG_LIVE="$seed" OLD_COPIES_LIVE=$'secret/bex-registry-push\nsecret/bex-registry-pull'
check "a registry that grants kpack's user gets the credentials" "$rc $(registry_users | wc -l | tr -d ' ')" "0 2"
check "and the run names the build namespace's old copies" \
  "$(grep -c 'kubectl -n bex-build delete secret/bex-registry-push secret/bex-registry-pull$' "$tmp/rs-out")" "1"
registry_run ZOT_CONFIG_LIVE="$(jq -c 'del(.http.accessControl.repositories["bex-cnb-builder"].policies)' <<<"$seed")"
check "one that does not grant it yet stops the script before any Secret is written" \
  "$([ "$rc" != 0 ] && echo failed) $(wc -c <"$tmp/rs-applied" | tr -d ' ') $(grep -c 'does not grant bex-kpack-builder yet' "$tmp/rs-err")" "failed 0 1"
registry_run OLD_HTPASSWD=
check "a first install, with no zot-htpasswd yet, writes the script's two users alone" \
  "$rc:$(sed -n 's/^  htpasswd: //p' "$tmp/rs-applied" | base64 -d | tr '\n' ' ')" "0:bex-builder:new-hash bex-kpack-builder:new-hash"
registry_run OLD_HTPASSWD="$old_htpasswd" FAIL_READ=1
check "users that cannot be read stop it before any Secret is written" \
  "$([ "$rc" != 0 ] && echo failed) $(wc -c <"$tmp/rs-applied" | tr -d ' ')" "failed 0"
check "and it shows kubectl's error" "$(grep -c "TLS handshake timeout" "$tmp/rs-err")" "1"
for broken in 'echo "htpasswd: no bcrypt here" >&2; exit 3' 'exit 0'; do
  printf '#!/bin/sh\ncat >/dev/null; %s\n' "$broken" >"$fakebin/htpasswd"
  registry_run OLD_HTPASSWD="$old_htpasswd"
  check "no entry from htpasswd (${broken##*; }) stops it before any Secret is written" \
    "$([ "$rc" != 0 ] && echo failed) $(wc -c <"$tmp/rs-applied" | tr -d ' ')" "failed 0"
  check "and it says so" "$(grep -c "made no entry for bex-builder" "$tmp/rs-err")" "1"
done
unset -f registry_run registry_users kpack_login
rm -f "$fakebin/htpasswd" "$fakebin/kubectl"
# 27. Every node must answer 401 anonymously and 200 for bex-builder on
#     127.0.0.1:30500; the credential reaches curl on stdin, never argv.
dcalls="$tmp/docker-calls"; : >"$dcalls"
registry_builder_password() { printf '%s\n' "$dev_pw"; }
wl_node_names() { printf 'bex-cp\nbex-worker-0-a\n'; }
docker() {
  echo "docker $*" >>"$dcalls"
  if [ "$2" = -i ]; then grep -q "^user = \"bex-builder:$dev_pw\"$" && printf 200 || printf 401; else printf 401; fi
}
zot_serving; rc=$?
check "401 anonymous + 200 authenticated on every node is serving" "$rc" "0"
check "both probes ran on each node" "$(grep -c '127.0.0.1:30500/v2/' "$dcalls")" "4"
check "the password never appears in docker's argv" "$(grep -cF "$dev_pw" "$dcalls" || true)" "0"
docker() { [ "$2" = -i ] && cat >/dev/null; printf 200; }
set +e; zot_serving; rc=$?; set -e
check "a registry that answers anonymous pulls is not serving" "$rc" "1"
docker() { [ "$2" = -i ] && cat >/dev/null; printf 401; }
set +e; zot_serving; rc=$?; set -e
check "a registry that refuses bex-builder is not serving" "$rc" "1"
unset -f docker registry_builder_password wl_node_names
eval "$(awk '/^registry_builder_password\(\)/,/^}$/' scripts/mock-cluster.sh)"
eval "$(awk '/^wl_node_names\(\)/' scripts/mock-cluster.sh)"
# 28. install_zot: Argo-managed means hands off; a mismatched archive never
#     installs; the verified one installs as release zot with production's
#     values, seeding zot-config only when the operator has not written one.
zcalls="$tmp/zot-calls"; : >"$zcalls"
kubectl() { echo "kubectl $*" >>"$zcalls"; [ "$*" = "-n argocd get application zot" ]; }
helm() { echo "helm $*" >>"$zcalls"; }
install_zot >/dev/null
check "an Argo-managed Zot gets no Helm call and no Secret writes" "$(grep -cE '^helm|create secret' "$zcalls" || true)" "0"
zcfg_exists=; zsts_absent=; zsts_read_rc=0
kubectl() {
  case "$*" in
  "apply -f -") echo "kubectl apply -f - $(jq -r '.metadata.name + ":" + (.data["config.json"] // "" | @base64d | fromjson? | .http.port // "")' 2>/dev/null)" >>"$zcalls"; return 0 ;;
  *"create secret generic zot-config"*) jq -Rs '{metadata: {name: "zot-config"}, data: {"config.json": @base64}}' ;;
  *"create namespace"*) printf '{}' ;;
  esac
  echo "kubectl $*" >>"$zcalls"
  case "$*" in
  "-n argocd get application zot") return 1 ;;
  *"get secret zot-config") [ -n "$zcfg_exists" ] ;;
  *"get statefulset zot") [ -z "$zsts_absent" ] ;;
  *"get statefulset zot --ignore-not-found -o jsonpath={.spec.volumeClaimTemplates[0].spec.resources.requests.storage}")
    [ -n "$zsts_absent" ] || printf 100Gi; return "$zsts_read_rc" ;;
  *) return 0 ;;
  esac
}
ensure_registry_credentials() { echo ensure-creds >>"$zcalls"; REGISTRY_CREDS_ROTATED=; }
zot_serving() { echo serving >>"$zcalls"; }
helm() {
  echo "helm $*" >>"$zcalls"
  if [ "$1" = pull ]; then
    local dest="" ver=""
    while [ $# -gt 0 ]; do
      case $1 in --destination) dest=$2; shift ;; --version) ver=$2; shift ;; esac
      shift
    done
    printf 'fake-zot-bytes' >"$dest/zot-$ver.tgz"
  fi
}
set +e; install_zot >/dev/null 2>&1; rc=$?; set -e
check "a Zot archive that misses the lock's sha256 is refused" "$rc" "1"
check "a mismatched Zot archive never reaches helm upgrade" "$(grep -c '^helm upgrade' "$zcalls" || true)" "0"
printf 'fake-zot-bytes' >"$tmp/fake-zot.tgz"
helm_pin() { echo "0.1.121 https://zotregistry.dev/helm-charts $(sha256_of "$tmp/fake-zot.tgz")"; }
: >"$zcalls"
install_zot >/dev/null
check "the verified archive installs as release zot in bex-registry with values, waiting" \
  "$(grep -cE '^helm upgrade --install zot .*/zot-0\.1\.121\.tgz -n bex-registry -f .*/zot-values\.yaml .*--wait' "$zcalls")" "1"
check "a missing zot-config is seeded with the canonical config (port 5000)" "$(grep -c 'apply -f - zot-config:5000$' "$zcalls")" "1"
check "credentials exist before the release and serving is proven after it" \
  "$(grep -oE '^(ensure-creds|helm upgrade|serving)' "$zcalls" | tr '\n' ' ')" "ensure-creds helm upgrade serving "
check "an existing Zot keeps the claim size it was created with" \
  "$(grep -cE '^helm upgrade .*/zot-values\.yaml --set pvc\.storage=100Gi --wait' "$zcalls")" "1"
check "kept credentials leave a running Zot alone" \
  "$(grep -c 'rollout restart statefulset/zot' "$zcalls" || true)" "0"
ensure_registry_credentials() { echo ensure-creds >>"$zcalls"; REGISTRY_CREDS_ROTATED=1; }
: >"$zcalls"
install_zot >/dev/null
check "a re-mint over a running Zot bounces it onto the new htpasswd" \
  "$(grep -c 'rollout restart statefulset/zot' "$zcalls")" "1"
zsts_absent=1; : >"$zcalls"
install_zot >/dev/null
check "a first install starts on the fresh credentials with no bounce" \
  "$(grep -c 'rollout restart statefulset/zot' "$zcalls" || true)" "0"
check "a first install takes production's claim size" \
  "$(grep -cE '^helm upgrade .*/zot-values\.yaml --wait' "$zcalls") $(grep -c 'pvc.storage' "$zcalls" || true)" "1 0"
zsts_absent=; zsts_read_rc=1; : >"$zcalls"
set +e; install_zot >/dev/null 2>&1; rc=$?; set -e
check "an unreadable claim size stops before helm upgrade" "$rc $(grep -c '^helm upgrade' "$zcalls" || true)" "1 0"
zsts_read_rc=0; zcfg_exists=1; : >"$zcalls"
install_zot >/dev/null
check "an existing (operator-owned) zot-config is never overwritten" "$(grep -c 'zot-config:' "$zcalls" || true)" "0"
unset -f kubectl helm helm_pin ensure_registry_credentials zot_serving
# shellcheck source=lib/helm-pinned.sh
. scripts/lib/helm-pinned.sh
eval "$(awk '/^ensure_registry_credentials\(\)/,/^}$/' scripts/mock-cluster.sh)"
eval "$(awk '/^zot_serving\(\)/,/^}$/' scripts/mock-cluster.sh)"
# shellcheck disable=SC2034 # read by the sourced registry functions
REGISTRY_SECRETS_SCRIPT=scripts/registry-secrets.sh
# 29. Wiring: the bring-up installs Zot after the build boundary; the end
#     state checks it; the operator step needs it and grants the RBAC.
check "the bring-up requires the Zot stage after the build boundary" \
  "$(awk '/^require "build boundary/{b=NR} /^require "platform registry \(Zot/{z=NR} END{print (b && z && b<z) ? "ordered" : "unordered"}' scripts/mock-cluster.sh)" "ordered"
check "the end-state verification checks Zot on every node" "$(grep -c 'check "Zot registry on every node' scripts/mock-cluster.sh)" "1"
check "the operator prerequisites include Zot" \
  "$(awk '/^operator_prereqs\(\)/,/^}$/' scripts/mock-cluster.sh | grep -c 'statefulset zot')" "1"
check "the operator registry RBAC grants secrets and pod delete in bex-registry" \
  "$(yq -N 'select(.kind == "Role") | .metadata.namespace + " " + ([.rules[].resources[]] | unique | join(","))' deploy/gitops/base/operator-registry-rbac.yaml)" "bex-registry secrets,pods"
check "the operator may patch only the zot pod (the w4/m347 reload nudge)" \
  "$(yq -N 'select(.kind == "Role") | .rules[] | select(.verbs | contains(["patch"])) | select(.resources[] == "pods") | (.resourceNames | join(","))' deploy/gitops/base/operator-registry-rbac.yaml)" "zot-0"

echo "cluster.yaml apply on a just-initialised mgmt cluster:"
# A webhook that is not serving yet is retried; any other error is not.
calls="$tmp/apply-calls"; : >"$calls"
sleep() { :; }
mgmt_kubectl() { echo x >>"$calls"; [ "$(wc -l <"$calls")" -ge 3 ] && return 0; echo 'Internal error occurred: failed calling webhook "default.dockerclustertemplate"'; return 1; }
apply_cluster_yaml >/dev/null
check "a not-yet-serving webhook is retried until the apply lands" "$?:$(wc -l <"$calls" | tr -d ' ')" "0:3"
: >"$calls"
mgmt_kubectl() { echo x >>"$calls"; echo 'error: field is immutable'; return 1; }
set +e; apply_cluster_yaml >/dev/null; rc=$?; set -e
check "any other failure is returned at once" "$rc:$(wc -l <"$calls" | tr -d ' ')" "1:1"
mgmt_kubectl() {
  case "$*" in
  *"condition=Ready machines"*) [ "${machines_ready:-}" = yes ] ;;
  *"condition=Available cluster/bex"*) echo waited ;;
  esac
}
check "Ready Machines avoid waiting on unrelated topology drift" "$(machines_ready=yes wait_for_provisioning)" ""
check "new clusters still wait for provisioning" "$(machines_ready=no wait_for_provisioning)" "waited"
unset -f mgmt_kubectl sleep

# Fresh definitions for the sections below (earlier checks replaced some).
# shellcheck source=/dev/null
. scripts/mock-cluster.sh
trap 'rm -rf "$tmp"' EXIT

echo "Docker restart recovery (w2/m295 t001):"
# A fake Docker host: each container's state, kind-network address and (for
# the control plane) apiserver certificate live in files under $dk. `docker
# start` hands out the lowest free address, as Docker does, so start order
# decides who gets what; `docker stop` releases it.
dk="$tmp/docker"
fake_host() { # NAME=STATE:IP[:cert] ... (mgmt, lb, cp, w1; foreign=IP)
  rm -rf "$dk"; mkdir -p "$dk"
  : >"$dk/calls"
  local spec name rest
  for spec in "$@"; do
    name=${spec%%=*}; rest=${spec#*=}
    printf '%s\n' "$rest" | cut -d: -f1 >"$dk/$name.state"
    printf '%s\n' "$rest" | cut -d: -f2 >"$dk/$name.ip"
    case $rest in *:cert) : >"$dk/$name.cert" ;; esac
  done
}
cname() { case $1 in mgmt) echo bex-mgmt-control-plane ;; lb) echo bex-lb ;; cp) echo bex-cp-a ;; w1) echo bex-worker-0-a ;; *) echo "$1" ;; esac; }
short() { case $1 in bex-mgmt-control-plane) echo mgmt ;; bex-lb) echo lb ;; bex-cp-a) echo cp ;; bex-worker-0-a) echo w1 ;; *) echo "$1" ;; esac; }
lowest_free() {
  local n
  for n in 2 3 4 5 6 7 8 9; do
    grep -qx "172.22.0.$n" "$dk"/*.ip 2>/dev/null || { echo "172.22.0.$n"; return; }
  done
}
docker() {
  echo "docker $*" >>"$dk/calls"
  local s
  case $1 in
  inspect)
    s=$(short "$4"); [ -f "$dk/$s.state" ] || return 1
    case $3 in *State.Status*) cat "$dk/$s.state" ;; *) cat "$dk/$s.ip" ;; esac ;;
  ps)
    local n
    for n in lb cp w1; do
      [ -f "$dk/$n.state" ] || continue
      case $n in lb) r=external-load-balancer ;; cp) r=control-plane ;; *) r=worker ;; esac
      echo "$r|2026-11-08 23:5$(grep -c . <<<"$n") +0000 UTC|$(cname "$n")"
    done | sort -r ;;
  stop)
    shift
    for s in "$@"; do s=$(short "$s"); echo exited >"$dk/$s.state"; : >"$dk/$s.ip"; done ;;
  start)
    s=$(short "$2")
    [ -z "${START_FAILS:-}" ] || [ "$START_FAILS" != "$s" ] || return 1
    echo running >"$dk/$s.state"
    if [ -s "$dk/$s.pin" ]; then
      cp "$dk/$s.pin" "$dk/$s.ip"
    else
      lowest_free >"$dk/$s.ip.new"; mv "$dk/$s.ip.new" "$dk/$s.ip"
    fi
    # kind's entrypoint: a control plane whose address changed loses its cert
    # unless /kind/kubeadm.conf lets it regenerate one.
    if [ "$s" = cp ] && [ "$(cat "$dk/cp.ip")" != "$(cat "$dk/cp.lastip" 2>/dev/null || cat "$dk/cp.ip")" ] && [ ! -f "$dk/cp.kubeadmconf" ]; then rm -f "$dk/cp.cert"; fi
    cp "$dk/$s.ip" "$dk/$s.lastip" ;;
  network)
    case $2 in
    disconnect) rm -f "$dk/$(short "$4").pin"; return ;;
    connect) echo "$4" >"$dk/$(short "$6").pin"; return ;;
    esac
    for s in mgmt lb cp w1 foreign; do
      [ -s "$dk/$s.ip" ] && [ "$(cat "$dk/$s.state")" = running ] && echo "$(cname "$s") $(cat "$dk/$s.ip")/16"
    done ;;
  exec)
    shift; [ "$1" = -i ] && shift
    s=$(short "$1"); shift
    case "$*" in
    "test -s /etc/kubernetes/pki/apiserver.crt"*) [ -f "$dk/$s.cert" ] ;;
    "test -s /kind/kubeadm.conf") [ -f "$dk/$s.kubeadmconf" ] ;;
    "sh -c "*kubeadm.conf*) cat >"$dk/$s.kubeadmconf" ;;
    "openssl x509 "*) [ -f "$dk/bad-san" ] || echo "IP 172.22.0.3 does match certificate" ;;
    "sh -ec "*'kubeadm init phase certs apiserver'*) [ -z "${KUBEADM_FAILS:-}" ] && : >"$dk/$s.cert" ;;
    "systemctl restart kubelet") return 0 ;;
    *"get --raw /readyz") [ -f "$dk/cp.cert" ] && [ "$(cat "$dk/lb.ip")" = 172.22.0.3 ] && [ "$(cat "$dk/cp.ip")" = 172.22.0.4 ] ;;
    *"get nodes --no-headers") echo "bex-cp-a Ready control-plane"; echo "bex-worker-0-a Ready <none>" ;;
    esac ;;
  rm) return 0 ;;
  esac
}
node_file() {
  case $2 in
  /etc/kubernetes/kubelet.conf) [ ! -f "$dk/self" ] || echo "server: https://$(cat "$dk/w1.ip"):6443" ;;
  /etc/kubernetes/admin.conf) printf 'apiVersion: v1\nclusters:\n- cluster:\n    server: https://172.22.0.3:6443\nusers:\n- user:\n    client-key-data: SECRET-CLIENT-KEY\n' ;;
  /usr/local/etc/haproxy/haproxy.cfg) printf 'backend kube-apiservers\n  server bex-cp-a 172.22.0.4:6443 weight 100 check\n' ;;
  esac
}
bootstrap_value() {
  cat <<'YAML' | base64 | tr -d '\n'
write_files:
  - path: /etc/kubernetes/pki/ca.key
    content: SECRET-CA-KEY
  - path: /run/kubeadm/kubeadm.yaml
    content: |
      ---
      apiServer:
        certSANs: [localhost, 127.0.0.1]
      apiVersion: kubeadm.k8s.io/v1beta4
      controlPlaneEndpoint: 172.22.0.3:6443
      kind: ClusterConfiguration
      networking: {serviceSubnet: 10.128.0.0/12}
      ---
      apiVersion: kubeadm.k8s.io/v1beta4
      kind: InitConfiguration
      bootstrapTokens: [{token: SECRET-TOKEN}]
YAML
}
mgmt_kubectl() {
  echo "mgmt $*" >>"$dk/calls"
  case "$*" in
  *"get --raw /readyz") [ "$(cat "$dk/mgmt.state")" = running ] ;;
  "patch cluster bex"*)
    if [ -f "$dk/webhook-starting" ]; then rm "$dk/webhook-starting"; return 1; fi
    echo "$*" | grep -o '"paused":[a-z]*' >>"$dk/paused" ;;
  "get cluster bex -o jsonpath="*) echo 172.22.0.3 ;;
  "get machines -o json") printf '{"items":[{"metadata":{"name":"bex-cp-a"},"spec":{"bootstrap":{"dataSecretName":"bex-cp-a-boot"}},"status":{"nodeRef":{"name":"bex-cp-a"}}}]}' ;;
  "get secret bex-cp-a-boot -o json") printf '{"data":{"value":"%s"}}' "$(bootstrap_value)" ;;
  esac
}
refresh_mgmt_kubeconfig() { :; }
# The real one asks the live mgmt cluster; record the call and its order.
publish_kubeconfig() { echo "publish" >>"$dk/calls"; [ -z "${PUBLISH_FAILS:-}" ]; }
sleep() { :; }
# Bounded polls without real time: three tries, then the timeout path.
wait_until() { shift; local _try; for _try in 1 2 3; do "$@" && return 0; done; return 1; }
recover() { (recover_after_docker_restart) >"$dk/out" 2>&1; echo $?; }
starts() { sed -n 's/^docker start //p' "$dk/calls" | while read -r n; do short "$n"; done | tr '\n' ' '; }

# 1. A healthy cluster: read only — nothing is stopped, started or patched.
fake_host mgmt=running:172.22.0.2 lb=running:172.22.0.3 cp=running:172.22.0.4:cert w1=running:172.22.0.5
check "a healthy cluster recovers trivially" "$(recover)" "0"
check "a healthy cluster is never stopped, started or paused" \
  "$(grep -cE '^docker (stop|start)|^mgmt patch' "$dk/calls" || true)" "0"
check "a healthy cluster prints nothing" "$(cat "$dk/out")" ""
check "a healthy cluster's kubeconfig is not re-published" "$(grep -c '^publish$' "$dk/calls" || true)" "0"
# 2. Nothing provisioned yet (fresh bring-up): nothing to recover.
fake_host
check "no containers at all is a fresh bring-up" "$(recover)" "0"
# 3. The 2026-11-04/08 shape: Docker started the worker and control plane
#    first, so the mgmt node is down, the lb and CP hold the wrong addresses,
#    and the CP lost its apiserver certificate.
fake_host mgmt=exited: w1=running:172.22.0.2 cp=running:172.22.0.3 lb=running:172.22.0.4
rc=$(recover)
check "a scrambled restart is recovered" "$rc" "0"
check "the diagnosis names the down mgmt node and both misplaced addresses" \
  "$(grep -cE 'management node bex-mgmt-control-plane is exited|load balancer bex-lb is on 172.22.0.4, but every kubeconfig in the cluster names 172.22.0.3|control plane bex-cp-a is on 172.22.0.3, but the load balancer sends the API to 172.22.0.4' "$dk/out")" "3"
check "fixed endpoints start before dynamic nodes" "$(starts)" "lb cp mgmt w1 "
check "the lb and control plane get their own addresses back" "$(cat "$dk/lb.ip") $(cat "$dk/cp.ip")" "172.22.0.3 172.22.0.4"
check "the lost apiserver certificate is regenerated" "$([ -f "$dk/cp.cert" ] && echo present)" "present"
check "the kubelet restarts onto it" "$(grep -c '^docker exec bex-cp-a systemctl restart kubelet' "$dk/calls")" "1"
kconf="$(cat "$dk/cp.kubeadmconf")"
check "the regeneration config advertises the node's current address and name" \
  "$(yq 'select(.kind == "InitConfiguration") | .localAPIEndpoint.advertiseAddress + " " + .nodeRegistration.name' <<<"$kconf")" "172.22.0.4 bex-cp-a"
check "it carries the bootstrap ClusterConfiguration (endpoint + SANs)" \
  "$(yq 'select(.kind == "ClusterConfiguration") | .controlPlaneEndpoint + " " + (.apiServer.certSANs | join(","))' <<<"$kconf")" "172.22.0.3:6443 localhost,127.0.0.1"
check "no CA key or bootstrap token from the Secret reaches the node or the log" \
  "$(cat "$dk/cp.kubeadmconf" "$dk/out" | grep -cE 'SECRET-CA-KEY|SECRET-TOKEN|SECRET-CLIENT-KEY' || true)" "0"
check "the cluster is paused for the repair and unpaused after" "$(tr '\n' ' ' <"$dk/paused")" '"paused":true "paused":false '
check "the repair happens while paused" \
  "$(awk '/patch cluster bex.*true/{p=NR} /kubeadm init phase certs/{k=NR} /patch cluster bex.*false/{u=NR} END{print (p<k && k<u) ? "ordered" : "unordered"}' "$dk/calls")" "ordered"
# w10/069: the restart moved the API's host port, so the kubeconfig is
# re-published as soon as the API answers, not left to the rest of the
# bring-up, where an interrupted run never got.
check "the kubeconfig is re-published once, as soon as the API answers and before the node wait" \
  "$(awk '/^docker exec .*get --raw \/readyz/ && !r {r=NR} /^publish$/{p=NR; n++} /get nodes --no-headers/ && !g {g=NR} END{print (n == 1 && r < p && p < g) ? "ordered" : "unordered"}' "$dk/calls")" "ordered"
check "the recovery says it re-published" "$(grep -c "re-published $WL_KUBECONFIG on the API's new host port" "$dk/out")" "1"
# A worker took the endpoint and Docker now allocates from the other end.
fake_host mgmt=running:172.22.0.5 w1=running:172.22.0.3 cp=running:172.22.0.6:cert lb=running:172.22.0.4
(
  lowest_free() { for n in 9 8 7 6 5; do grep -qx "172.22.0.$n" "$dk"/*.ip || { echo "172.22.0.$n"; return; }; done; }
  : >"$dk/webhook-starting"
  echo "$(recover)"
) >"$dk/result"
check "a reshuffle and slow webhook recover" "$(cat "$dk/result")" "0"
check "both endpoint addresses survive a different allocator" "$(cat "$dk/lb.ip") $(cat "$dk/cp.ip")" "172.22.0.3 172.22.0.4"
# kind can rewrite both the certificate SAN and the worker's kubelet URL.
fake_host mgmt=running:172.22.0.2 lb=running:172.22.0.3 cp=running:172.22.0.4:cert w1=running:172.22.0.5
touch "$dk/self" "$dk/bad-san"
check "a wrong SAN and a self-pointing worker trigger recovery" "$(recover)" "0"
check "the existing certificate is replaced" "$(grep -c 'kubeadm init phase certs apiserver' "$dk/calls")" "1"
check "the worker gets the CAPI endpoint" "$(grep -c 'docker exec bex-worker-0-a sed .*https://172.22.0.3:6443' "$dk/calls")" "1"
check "the worker reloads its kubelet config" "$(grep -c 'docker exec bex-worker-0-a systemctl restart kubelet' "$dk/calls")" "1"
# 4. Only the certificate is gone (the addresses are right): no restart.
fake_host mgmt=running:172.22.0.2 lb=running:172.22.0.3 cp=running:172.22.0.4 w1=running:172.22.0.5
check "a lost certificate alone is repaired" "$(recover)" "0"
check "repairing only the certificate restarts no container" "$(grep -cE '^docker (stop|start)' "$dk/calls" || true)" "0"
# 5. A stopped worker is only started; its address matters to nothing.
fake_host mgmt=running:172.22.0.2 lb=running:172.22.0.3 cp=running:172.22.0.4:cert w1=exited:
check "a stopped worker is recovered" "$(recover)" "0"
check "only the worker is started, nothing stopped" "$(starts)/$(grep -c '^docker stop' "$dk/calls" || true)" "w1 /0"
# 6. A container outside the clusters holds the lb's address: diagnosed, and
#    the one reprovision command is named.
fake_host mgmt=exited: foreign=running:172.22.0.3 lb=exited: cp=exited: w1=exited:
check "an address held by a foreign container is not recoverable" "$(recover)" "1"
check "the diagnosis names the holder" "$(grep -c "container 'foreign' (not part of the local clusters) holds 172.22.0.3" "$dk/out")" "1"
check "it names the reprovision command" "$(grep -c '^         bash scripts/mock-cluster.sh reprovision$' "$dk/out")" "1"
# 7. The certificate cannot be regenerated: diagnosed, cluster left unpaused.
fake_host mgmt=running:172.22.0.2 lb=running:172.22.0.3 cp=running:172.22.0.4 w1=running:172.22.0.5
check "a failed regeneration is not recoverable" "$(KUBEADM_FAILS=1 recover)" "1"
check "the diagnosis says what failed and names reprovision" \
  "$(grep -cE "regenerating bex-cp-a's apiserver certificate failed|bash scripts/mock-cluster.sh reprovision" "$dk/out")" "2"
check "a failed repair does not leave the cluster paused" "$(tail -1 "$dk/paused")" '"paused":false'
# 8. The mgmt node does not start at all.
fake_host mgmt=exited: lb=running:172.22.0.3 cp=running:172.22.0.4:cert w1=running:172.22.0.5
check "a mgmt node that will not start is not recoverable" "$(START_FAILS=mgmt recover)" "1"
check "that diagnosis names reprovision" "$(grep -c 'bash scripts/mock-cluster.sh reprovision' "$dk/out")" "1"
# 9. Node containers with no mgmt cluster to own them.
fake_host lb=running:172.22.0.3 cp=running:172.22.0.4:cert
check "orphaned node containers are not recoverable" "$(recover)" "1"
check "the orphan diagnosis explains itself" "$(grep -c 'the management cluster that owns them does not' "$dk/out")" "1"
# 10. The API never comes back: a bounded wait, then a diagnosis, never a hang.
fake_host mgmt=running:172.22.0.2 lb=running:172.22.0.3 cp=running:172.22.0.4 w1=running:172.22.0.5
wl_ready_from() { return 1; }
check "a workload API that never answers ends in a diagnosis" "$(recover)" "1"
check "the timeout says what did not come back" "$(grep -c 'not Ready within 5m of the repair' "$dk/out")" "1"
check "the kubeconfig is published even when a node never becomes Ready" "$(grep -c '^publish$' "$dk/calls")" "1"
unset -f wl_ready_from
eval "$(awk '/^wl_ready_from\(\)/,/^}$/' scripts/mock-cluster.sh)"
# 10b. The apiserver itself never answers: nothing to publish to.
fake_host mgmt=running:172.22.0.2 lb=running:172.22.0.3 cp=running:172.22.0.4 w1=running:172.22.0.5
wl_api_from() { return 1; }
check "an apiserver that never answers ends in a diagnosis" "$(recover)" "1"
check "that diagnosis says the apiserver did not answer" "$(grep -c 'apiserver did not answer within 5m of the repair' "$dk/out")" "1"
check "no kubeconfig is published for an apiserver that does not answer" "$(grep -c '^publish$' "$dk/calls" || true)" "0"
check "that failure does not leave the cluster paused" "$(tail -1 "$dk/paused")" '"paused":false'
unset -f wl_api_from
eval "$(awk '/^wl_api_from\(\)/,/^}$/' scripts/mock-cluster.sh)"
# 10c. The early publish fails: the bring-up's own publish retries it.
fake_host mgmt=running:172.22.0.2 lb=running:172.22.0.3 cp=running:172.22.0.4 w1=running:172.22.0.5
check "a failed early publish does not fail the recovery" "$(PUBLISH_FAILS=1 recover)" "0"
check "it says the bring-up retries" "$(grep -c 'not re-published yet; the bring-up below retries' "$dk/out")" "1"
# 11. With /kind/kubeadm.conf seeded, a later address change no longer
#     loses the certificate (kind regenerates it), and seeding is idempotent.
fake_host mgmt=running:172.22.0.2 lb=running:172.22.0.3 cp=running:172.22.0.4:cert w1=running:172.22.0.5
seed_kind_kubeadm_conf >/dev/null
check "seeding writes the control plane's /kind/kubeadm.conf" "$(yq 'select(.kind == "InitConfiguration") | .localAPIEndpoint.advertiseAddress' "$dk/cp.kubeadmconf")" "172.22.0.4"
: >"$dk/calls"; seed_kind_kubeadm_conf >/dev/null
check "an existing /kind/kubeadm.conf is left alone" "$(grep -c '^mgmt get secret' "$dk/calls" || true)" "0"
docker stop bex-cp-a; docker start bex-worker-0-a; docker start bex-cp-a
check "a seeded control plane keeps a certificate across an address change" "$([ -f "$dk/cp.cert" ] && echo kept)" "kept"
# 12. reprovision deletes the kind mgmt cluster through the private
#     kubeconfig and only containers labelled as bex nodes, with volumes.
rcalls="$tmp/reprov"; : >"$rcalls"
kind() { echo "kind $*" >>"$rcalls"; [ "$1" != get ] || echo bex-mgmt; }
docker() { echo "docker $*" >>"$rcalls"; [ "$1" != ps ] || printf 'id1\nid2\n'; }
wl_kubectl() { printf 'namespace/dev-2\nnamespace/kube-system\n'; }
reprovision_clusters >"$tmp/reprov.out"
check "reprovision deletes bex-mgmt through the private kubeconfig" \
  "$(grep -c "^kind delete cluster --name bex-mgmt --kubeconfig $MGMT_KUBECONFIG$" "$rcalls")" "1"
check "reprovision removes only the bex-labelled node containers, with their volumes" \
  "$(grep -E '^docker (ps|rm)' "$rcalls" | tr '\n' ';')" "docker ps -aq --filter label=io.x-k8s.kind.cluster=bex;docker rm -f -v id1 id2;"
check "reprovision says which dev-N loses its data" "$(grep -c 'lost: dev-2' "$tmp/reprov.out")" "1"
unset -f kind docker wl_kubectl node_file mgmt_kubectl refresh_mgmt_kubeconfig sleep wait_until publish_kubeconfig
eval "$(awk '/^publish_kubeconfig\(\)/,/^}$/' scripts/mock-cluster.sh)"
eval "$(awk '/^wait_until\(\)/,/^}$/' scripts/mock-cluster.sh)"
# 13. Wiring: recovery runs before anything else in the bring-up, and
#     reprovision falls through to it holding the one lock.
code="$(sed -e 's/^[[:space:]]*#.*//' scripts/mock-cluster.sh)"
check "the bring-up recovers before it creates or reads the mgmt cluster" \
  "$(awk '/^recover_after_docker_restart$/{r=NR} /^kind get clusters/{k=NR} END{print (r && k && r<k) ? "ordered" : "unordered"}' scripts/mock-cluster.sh)" "ordered"
check "reprovision deletes, then falls through to the bring-up" \
  "$(awk '/^reprovision\)/,/;;/' scripts/mock-cluster.sh | grep -v 'inotify_preflight' | grep -cE 'reprovision_clusters|exit')" "1"
check "the bring-up takes the lock only when reprovision did not" "$(grep -c '^\[ -n "\$LOCK_HELD" \] || acquire_lock$' scripts/mock-cluster.sh)" "1"
check "the bring-up seeds /kind/kubeadm.conf once the kubeconfig is published" \
  "$(awk '/^publish_kubeconfig$/{p=NR} /^require "control-plane \/kind\/kubeadm.conf" seed_kind_kubeadm_conf$/{s=NR} END{print (p && s && p<s) ? "ordered" : "unordered"}' scripts/mock-cluster.sh)" "ordered"
check "the usage names reprovision" "$(env -u BEX_MOCK_CLUSTER_LIB bash scripts/mock-cluster.sh bogus 2>&1 | grep -c 'reprovision')" "1"
check "the restart repair never prints a node's kubeconfig or the bootstrap Secret" \
  "$(printf '%s\n' "$code" | awk '/^expected_lb_ip\(\)/,/^}$/' | grep -c 'server: https')" "1"

echo "docker build with isolated credentials (w2/m295 t002):"
# 14. A locked keychain hung `docker build` in the operator step: the CLI's
#     credsStore osxkeychain answers every base-image pull. The build must run
#     with the config isolate_docker made when the script was sourced, which
#     scripts/helm-isolated.test.sh tests in full.
cat >"$fakebin/docker" <<'FAKE'
#!/usr/bin/env bash
# A credential lookup with a store configured calls its helper.
store=$(jq -r '.credsStore // empty' "$DOCKER_CONFIG/config.json")
[ -z "$store" ] || "docker-credential-$store" get </dev/null
{ echo "CONTEXT=$(jq -r .currentContext "$DOCKER_CONFIG/config.json")"; echo "ARGS=$*"; } >>"$DOCKER_LOG"
FAKE
cat >"$fakebin/docker-credential-osxkeychain" <<'FAKE'
#!/usr/bin/env bash
echo called >>"$HELPER_LOG"
exit 1 # a hanging helper in real life; the test only counts the call
FAKE
chmod +x "$fakebin/docker" "$fakebin/docker-credential-osxkeychain"
export DOCKER_LOG="$tmp/docker-log" HELPER_LOG="$tmp/helper-log"
: >"$DOCKER_LOG"; : >"$HELPER_LOG"
unset -f docker
(PATH="$fakebin:$PATH" operator_build)
check "operator_build runs docker build" "$(grep -c '^ARGS=build -t bex-operator:dev -f lego/Dockerfile lego$' "$DOCKER_LOG")" "1"
check "the credential helper is never called" "$(wc -l <"$HELPER_LOG" | tr -d ' ')" "0"
check "the active context is kept" "$(sed -n 's/^CONTEXT=//p' "$DOCKER_LOG")" "desktop-linux"
# The control: the caller's own config would have called the helper.
(DOCKER_CONFIG="$tmp/real-docker" PATH="$fakebin:$PATH" docker build -t x . >/dev/null 2>&1 || true)
check "control: the unisolated config does call the helper" "$(wc -l <"$HELPER_LOG" | tr -d ' ')" "1"
rm -f "$fakebin/docker" "$fakebin/docker-credential-osxkeychain"

echo "local static-site store (w2/m294 t001/t002):"
# 15. MinIO is digest-pinned and multi-arch-agnostic (an index digest), and
#     the bucket and Secret names are production's.
check "the MinIO image is pinned by sha256 digest" "$(grep -cE '@sha256:[0-9a-f]{64}$' <<<"$STATIC_IMAGE")" "1"
check "the bucket is production's" "$STATIC_BUCKET" "$(yq '.spec.template.spec.containers[0].env[] | select(.name == "BEX_STATIC_S3_BUCKET") | .value' lego/operator/config/manager/manager.yaml)"
check "the publish Secret is the one the manager names" "$STATIC_PUBLISH_SECRET" \
  "$(yq '.spec.template.spec.containers[0].env[] | select(.name == "BEX_STATIC_PUBLISH_S3_SECRET") | .value' lego/operator/config/manager/manager.yaml)"
check "the publish Secret lives in the manager's build namespace" "$STATIC_PUBLISH_NS" \
  "$(yq '.spec.template.spec.containers[0].env[] | select(.name == "BEX_BUILD_NAMESPACE") | .value' lego/operator/config/manager/manager.yaml)"
check "the read Secret is the one the static-server requires" "$STATIC_READ_SECRET" \
  "$(yq '.spec.template.spec.containers[0].envFrom[] | select(.secretRef) | .secretRef.name' lego/operator/config/staticserver/deployment.yaml)"
check "the static-server's optional ConfigMap is the one overridden" "bex-static-config" \
  "$(yq '.spec.template.spec.containers[0].envFrom[] | select(.configMapRef) | .configMapRef.name' lego/operator/config/staticserver/deployment.yaml)"
manifest="$(static_store_manifest)"
check "the store runs the pinned image, non-root, read-only root" \
  "$(yq 'select(.kind == "Deployment") | .spec.template.spec.containers[0] | .image + " " + (.securityContext.readOnlyRootFilesystem|tostring)' <<<"$manifest") $(yq 'select(.kind == "Deployment") | .spec.template.spec.securityContext.runAsNonRoot' <<<"$manifest")" \
  "$STATIC_IMAGE true true"
check "the root credential comes only from its Secret" \
  "$(yq 'select(.kind == "Deployment") | [.spec.template.spec.containers[0].env[] | select(.name | test("^MINIO_ROOT")) | .valueFrom.secretKeyRef.name] | unique | join(",")' <<<"$manifest" | sed '/^$/d')" "minio-root"
check "the Service is the endpoint's host and port" \
  "$(yq 'select(.kind == "Service") | .metadata.name + "." + .metadata.namespace + ".svc.cluster.local:" + (.spec.ports[0].port|tostring)' <<<"$manifest")" "${STATIC_ENDPOINT#http://}"
netpol="$(static_store_egress_policy)"
check "only publish/image pass/purge pods in bex-build may reach the store, on :9000" \
  "$(yq '.metadata.namespace + " " + (.spec.podSelector.matchExpressions[0].values | join(",")) + " " + .spec.egress[0].to[0].namespaceSelector.matchLabels["kubernetes.io/metadata.name"] + ":" + (.spec.egress[0].ports[0].port|tostring)' <<<"$netpol")" \
  "bex-build publish,static-images,static-purge bex-static-store:9000"
check "the allowed components are the labels publish, image pass and purge Jobs carry" \
  "$(grep -c 'Component = "publish"' lego/operator/internal/publish/publish.go) $(grep -c 'ImagesComponent = "static-images"' lego/operator/internal/publish/images.go) $(grep -c '"static-purge"' lego/operator/internal/publish/publish.go)" "1 1 1"
check "the publish policy writes and deletes objects in the bucket only" \
  "$(static_policy s3:PutObject s3:DeleteObject | jq -r '[.Statement[] | (.Action | join(",")) + "@" + (.Resource | join(","))] | join(" ")')" \
  "s3:ListBucket,s3:GetBucketLocation@arn:aws:s3:::bex-static s3:PutObject,s3:DeleteObject@arn:aws:s3:::bex-static/*"
# 16. Credentials: minted once, random, kept on re-runs, never printed.
sdir="$tmp/secrets"; rm -rf "$sdir"; mkdir -p "$sdir"
wl_kubectl() {
  case "$*" in
  *" get secret "*" -o json")
    local f; f="$sdir/$2-$5"
    [ -f "$f" ] || return 1
    jq -Rn '[inputs | split("=") | {key: .[0], value: (.[1:] | join("=") | @base64)}] | {data: from_entries}' <"$f" ;;
  *" create secret generic "*) cat >"$sdir/$2-$6.pending"; echo "{\"ns\":\"$2\",\"name\":\"$6\"}" ;;
  "apply -f -") local j; j=$(cat); [ -z "$j" ] || { local ns name; ns=$(jq -r .ns <<<"$j" 2>/dev/null) name=$(jq -r .name <<<"$j" 2>/dev/null); [ -f "$sdir/$ns-$name.pending" ] && mv "$sdir/$ns-$name.pending" "$sdir/$ns-$name"; }; return 0 ;;
  *"create namespace"*) echo '{}' ;;
  *) return 0 ;;
  esac
}
ensure_static_credentials >"$tmp/sc.out"
check "the publish Secret holds the publish identity" "$(sed -n 's/^AWS_ACCESS_KEY_ID=//p' "$sdir/bex-build-bex-static-publish-s3")" "bex-static-publish"
check "the read Secret is in bex-system with the read identity" "$(sed -n 's/^AWS_ACCESS_KEY_ID=//p' "$sdir/bex-system-bex-static-read-s3")" "bex-static-read"
pk1="$(sed -n 's/^AWS_SECRET_ACCESS_KEY=//p' "$sdir/bex-build-bex-static-publish-s3")"
rk1="$(sed -n 's/^AWS_SECRET_ACCESS_KEY=//p' "$sdir/bex-system-bex-static-read-s3")"
root1="$(sed -n 's/^MINIO_ROOT_PASSWORD=//p' "$sdir/bex-static-store-minio-root")"
check "each secret key is 48 random hex chars, and all three differ" \
  "$([[ $pk1 =~ ^[0-9a-f]{48}$ && $rk1 =~ ^[0-9a-f]{48}$ && $root1 =~ ^[0-9a-f]{48}$ ]] && [ "$pk1" != "$rk1" ] && [ "$rk1" != "$root1" ] && echo yes)" "yes"
check "no secret value is printed" "$(grep -cF -e "$pk1" -e "$rk1" -e "$root1" "$tmp/sc.out" || true)" "0"
ensure_static_credentials >/dev/null
check "a re-run keeps every existing key" \
  "$(sed -n 's/^AWS_SECRET_ACCESS_KEY=//p' "$sdir/bex-build-bex-static-publish-s3" "$sdir/bex-system-bex-static-read-s3"; sed -n 's/^MINIO_ROOT_PASSWORD=//p' "$sdir/bex-static-store-minio-root")" \
  "$(printf '%s\n%s\n%s' "$pk1" "$rk1" "$root1")"
# The read Secret's namespace, bex-system, is never re-applied over make
# deploy's: a client-side apply of a bare Namespace dropped its PodSecurity
# labels, and baseline then refused egress-meter and the listener reader (w6/m530).
nslog="$tmp/ns-calls"
ns_exists=1
wl_kubectl() {
  case "$*" in
  "get namespace bex-system") echo get >>"$nslog"; [ -n "$ns_exists" ] ;;
  "create namespace bex-system") echo create >>"$nslog" ;;
  *"create namespace"*) echo create-dry-run >>"$nslog"; echo '{}' ;;
  *" create secret generic "*) cat >/dev/null; echo '{}' ;;
  "apply -f -") cat >/dev/null ;;
  *) return 0 ;;
  esac
}
: >"$nslog"
ensure_static_credentials >/dev/null
check "an existing bex-system is read, never created or re-applied" "$(tr '\n' ' ' <"$nslog")" "get "
: >"$nslog"; ns_exists=
ensure_static_credentials >/dev/null
check "a missing bex-system is created" "$(tr '\n' ' ' <"$nslog")" "get create "
# 17. The MinIO side: keys reach the container on stdin only, never argv;
#     every mc call is idempotent; the probe checks the read identity cannot write.
execlog="$tmp/exec"
wl_kubectl() {
  case "$*" in
  *" get secret bex-static-publish-s3 -o json") jq -cn --arg v "$pk1" '{data: {AWS_SECRET_ACCESS_KEY: ($v | @base64)}}' ;;
  *" get secret bex-static-read-s3 -o json") jq -cn --arg v "$rk1" '{data: {AWS_SECRET_ACCESS_KEY: ($v | @base64)}}' ;;
  *" exec -i deploy/minio -c minio -- sh -c "*) { echo "ARGV: $*"; echo "STDIN: $(cat | tr '\n' ' ')"; } >>"$execlog" ;;
  esac
}
: >"$execlog"
static_store_converge
check "the keys travel on stdin" "$(grep -c "^STDIN: $pk1 $rk1 $" "$execlog")" "1"
check "no key is on kubectl's argv" "$(grep '^ARGV' "$execlog" | grep -cF -e "$pk1" -e "$rk1" || true)" "0"
check "the bucket create is idempotent" "$(grep -c 'mc mb --ignore-existing local/bex-static' "$execlog")" "1"
check "both users get their own policy" \
  "$(grep -o 'mc admin policy attach local [a-z-]* --user [a-z-]*' "$execlog" | tr '\n' ';')" \
  "mc admin policy attach local bex-static-publish --user bex-static-publish;mc admin policy attach local bex-static-read --user bex-static-read;"
check "mc reaches MinIO as root from the container's own env" "$(grep -c 'MC_HOST_local="http://$MINIO_ROOT_USER:$MINIO_ROOT_PASSWORD@127.0.0.1:9000"' "$execlog")" "1"
: >"$execlog"
static_store_serving
check "the probe fails if the read identity can write" "$(grep -c "read identity can write" "$execlog")" "1"
unset -f wl_kubectl
eval "$(awk '/^wl_kubectl\(\)/' scripts/mock-cluster.sh)"
# 18. The operator override: only the endpoint/bucket/region, mock-only.
ocalls="$tmp/static-op"; : >"$ocalls"
wl_kubectl() { echo "wl $*" >>"$ocalls"; [ "$*" != "apply -f -" ] || cat >>"$ocalls"; case "$*" in *"--dry-run=client -o json") echo '{"metadata":{}}' ;; esac; }
operator_set_static_store >/dev/null
check "the manager's static store env points at the local MinIO" \
  "$(grep -c "^wl -n bex-system set env deploy/bex-controller-manager -c manager BEX_STATIC_S3_ENDPOINT=$STATIC_ENDPOINT BEX_STATIC_S3_BUCKET=bex-static BEX_STATIC_S3_REGION=us-east-1$" "$ocalls")" "1"
check "the static-server ConfigMap is labelled as the mock override" "$(grep -c '"app.bex.co/mock-override": "true"' "$ocalls")" "1"
check "the publish Secret name is not overridden" "$(grep -c 'BEX_STATIC_PUBLISH_S3_SECRET' "$ocalls" || true)" "0"
unset -f wl_kubectl
eval "$(awk '/^wl_kubectl\(\)/' scripts/mock-cluster.sh)"
check "config/ and deploy/gitops keep production's Wasabi origin" \
  "$(grep -c 'value: https://s3.eu-central-2.wasabisys.com' lego/operator/config/manager/manager.yaml) $(grep -c 'BEX_STATIC_S3_ENDPOINT: https://s3.eu-central-2.wasabisys.com' lego/operator/config/prod/static-config.yaml)" "2 1"
check "nothing outside the mock script names the local store" \
  "$(grep -rlE 'bex-static-store|bitnamilegacy/minio' lego/operator/config deploy/gitops | wc -l | tr -d ' ')" "0"
# 19. Wiring.
check "the bring-up installs the store after the build boundary" \
  "$(awk '/^require "build boundary/{b=NR} /^require "static-site store/{s=NR} END{print (b && s && b<s) ? "ordered" : "unordered"}' scripts/mock-cluster.sh)" "ordered"
check "the end-state verification probes the bucket" "$(grep -c 'check "static store bucket' scripts/mock-cluster.sh)" "1"
check "the operator prerequisites include MinIO" "$(awk '/^operator_prereqs\(\)/,/^}$/' scripts/mock-cluster.sh | grep -c 'get deploy minio')" "1"

echo "host inotify limits (w33/005):"
# Fresh definitions, no stubs left over from the sections above.
unset -f docker kubectl wl_kubectl mgmt_kubectl
# shellcheck source=/dev/null
. scripts/mock-cluster.sh
trap 'rm -rf "$tmp"' EXIT
sysdir="$tmp/sysctl"
mkdir -p "$sysdir"
limits() { printf '%s\n' "$1" >"$sysdir/max_user_instances"; printf '%s\n' "$2" >"$sysdir/max_user_watches"; }
# shellcheck disable=SC2034 # read by the sourced inotify_preflight
INOTIFY_SYSCTL_DIR="$sysdir"
raise='sudo sysctl -w fs.inotify.max_user_instances=1024 fs.inotify.max_user_watches=1048576'
# 20. The topology the check sizes for is cluster.yaml's.
capd=infra/clusterapi/overlays/local-capd/cluster.yaml
check "cluster.yaml: one control plane, a platform pool of max 1, a tenant pool of max TENANT_POOL_MAX" \
  "$(yq ea -N '[select(.kind == "Cluster")] | .[0].spec.topology | [.controlPlane.replicas] + [.workers.machineDeployments[] | .name + "=" + .metadata.annotations["cluster.x-k8s.io/cluster-api-autoscaler-node-group-max-size"]] | join(" ")' "$capd")" \
  "1 worker-0=1 tenant-0=$TENANT_POOL_MAX"
check "the bring-up sizes for mgmt + control plane + platform + the tenant max" "$(local_node_count)" "8"
check "scale 3 keeps the tenant max" "$(local_node_count "$(tenant_pool_max 3)")" "8"
check "scale 9 raises the tenant max to 9" "$(local_node_count "$(tenant_pool_max 9)")" "12"
# 21. The kernel default is refused, naming the sysctl and the command.
limits 128 65536
set +e; out=$(inotify_preflight 8 2>&1); rc=$?; set -e
check "a host at 128 instances is refused" "$rc" "1"
check "the refusal names fs.inotify.max_user_instances, its value and the need" \
  "$(grep -c 'fs.inotify.max_user_instances = 128 (needs >= 512)' <<<"$out")" "1"
check "the refusal prints the command that raises it" "$(grep -cxF "         $raise" <<<"$out")" "1"
limits 1024 1048576
set +e; out=$(inotify_preflight 8 2>&1); rc=$?; set -e
check "a host at 1024 passes, silently" "$rc:$out" "0:"
check "1024 instances hold scale 13 (16 nodes)" "$(inotify_preflight 16 2>/dev/null && echo pass || echo refused)" "pass"
check "1024 instances refuse scale 14 (17 nodes)" "$(inotify_preflight 17 2>/dev/null && echo pass || echo refused)" "refused"
limits 1024 8192
set +e; out=$(inotify_preflight 8 2>&1); rc=$?; set -e
check "too few watches alone is refused" "$rc:$(grep -c 'fs.inotify.max_user_watches   = 8192 (needs >= 32768)' <<<"$out")" "1:1"
rm -f "$sysdir"/*
check "a host whose sysctls cannot be read (macOS) is not refused here" \
  "$(inotify_preflight 8 2>&1 && echo pass || echo refused)" "pass"
# 22. End to end, in a copy of the script so no lock or kubeconfig under this
#     checkout is touched, with every cluster tool stubbed to record its call.
#     At 128 each entry point that makes nodes stops in seconds with nothing
#     touched; at 1024 the bring-up goes on to its first Docker call.
#     The network is two stubs that serve the same bytes for every chart and
#     manifest, and the copy's pins are those bytes' sha256.
e2e="$tmp/repo"
mkdir -p "$e2e/scripts" "$e2e/stub" "$e2e/deploy"
cp -R scripts/mock-cluster.sh scripts/lib scripts/ci-fetch-verified.sh "$e2e/scripts/"
printf 'served' >"$tmp/served"
served=$(sha256_of "$tmp/served")
awk -F'|' -v OFS='|' -v sha="$served" '!/^#/ { $4 = sha } 1' deploy/helm-artifacts.lock >"$tmp/served.lock"
sed -E "s/ [0-9a-f]{64}\"\$/ $served\"/" scripts/lib/manifests-pinned.sh >"$tmp/served-manifests.sh"
cat >"$e2e/stub/curl" <<'FAKE'
#!/bin/sh
while [ $# -gt 0 ]; do
  [ "$1" != -o ] || printf served >"$2"
  shift
done
FAKE
cat >"$e2e/stub/helm" <<'FAKE'
#!/bin/sh
chart=$2
while [ $# -gt 0 ]; do
  case $1 in --destination) dest=$2 ;; --version) version=$2 ;; esac
  shift
done
printf served >"$dest/$chart-$version.tgz"
FAKE
chmod +x "$e2e/stub/curl" "$e2e/stub/helm"
# pins [NAME] gives the copy the served bytes' pins, all but NAME's.
pins() {
  local zeros
  zeros=$(printf '0%.0s' {1..64})
  awk -F'|' -v OFS='|' -v name="${1:-}" -v sha="$zeros" '$1 == name { $4 = sha } 1' "$tmp/served.lock" >"$e2e/deploy/helm-artifacts.lock"
  sed "/^  ${1:-none})\$/,/;;/s/ $served\"/ $zeros\"/" "$tmp/served-manifests.sh" >"$e2e/scripts/lib/manifests-pinned.sh"
}
pins
e2e_calls="$tmp/e2e-calls"
for t in docker kind kubectl clusterctl; do
  printf '#!/bin/sh\necho "%s $*" >>"%s"\nexit 97\n' "$t" "$e2e_calls" >"$e2e/stub/$t"
  chmod +x "$e2e/stub/$t"
done
run_e2e() { env -u BEX_MOCK_CLUSTER_LIB PATH="$e2e/stub:$PATH" BEX_INOTIFY_SYSCTL_DIR="$sysdir" bash "$e2e/scripts/mock-cluster.sh" "$@" 2>&1; }
limits 128 65536
for args in "" reprovision "scale 3"; do
  : >"$e2e_calls"
  started=$SECONDS
  set +e
  # shellcheck disable=SC2086 # "" means no argument; "scale 3" is two
  out=$(run_e2e $args); rc=$?
  set -e
  label="mock-cluster.sh${args:+ $args} at 128"
  check "$label exits 1" "$rc" "1"
  check "$label names the sysctl and the command" \
    "$(grep -c 'fs.inotify.max_user_instances = 128' <<<"$out"):$(grep -cxF "         $raise" <<<"$out")" "1:1"
  check "$label touches no container or cluster" "$(wc -l <"$e2e_calls" | tr -d ' ')" "0"
  check "$label takes no lock" "$([ -e "$e2e/infra/local/.mock-cluster.lock" ] && echo taken || echo untouched)" "untouched"
  check "$label answers within seconds" "$([ $((SECONDS - started)) -le 5 ] && echo fast || echo slow)" "fast"
done
# w10/069: --help explains every command and changes nothing, even on a host
# the preflight would refuse.
for flag in --help -h; do
  : >"$e2e_calls"
  set +e
  out=$(env -u BEX_MOCK_CLUSTER_LIB PATH="$e2e/stub:$PATH" BEX_INOTIFY_SYSCTL_DIR="$sysdir" bash "$e2e/scripts/mock-cluster.sh" "$flag" 2>/dev/null); rc=$?
  set -e
  check "mock-cluster.sh $flag exits 0" "$rc" "0"
  check "mock-cluster.sh $flag prints the usage on stdout, naming every command" \
    "$(grep -cE '^  (\(none\)|operator|scale N|reprovision|--help) ' <<<"$out")" "5"
  check "mock-cluster.sh $flag touches no container or cluster" "$(wc -l <"$e2e_calls" | tr -d ' ')" "0"
  check "mock-cluster.sh $flag takes no lock" "$([ -e "$e2e/infra/local/.mock-cluster.lock" ] && echo taken || echo untouched)" "untouched"
done
limits 1024 1048576
: >"$e2e_calls"
set +e; out=$(run_e2e); rc=$?; set -e
check "at 1024 the bring-up proceeds to Docker (the stub's 97)" "$rc" "97"
check "at 1024 the bring-up's first call is unchanged (the restart check)" \
  "$(head -1 "$e2e_calls")" "docker inspect -f {{.State.Status}} bex-mgmt-control-plane"
check "at 1024 nothing mentions inotify" "$(grep -c inotify <<<"$out" || true)" "0"
check "its first change is creating the mgmt cluster" "$(grep -vE '^(docker (inspect|ps)|kind get) ' "$e2e_calls" | head -1 | cut -d' ' -f1-3)" "kind create cluster"
# 22a. A chart or manifest that misses its pin stops the run before it changes
#      anything: before the mgmt cluster is made, and before reprovision deletes.
pinned="$({ ls "$e2e/infra/local/.pinned" || true; } | sed -E 's/-(v?[0-9]+\.[0-9.]+\.tgz|[0-9a-f]{12}\.yaml)$//' | sort | tr '\n' ' ')"
check "every chart and manifest the bring-up installs was fetched first" "$pinned" \
  "$(grep -hoE 'fetch_pinned_(chart|manifest) [a-z][a-z-]+ ' scripts/mock-cluster.sh scripts/install-autoscaler.sh | cut -d' ' -f2 | sort -u | tr '\n' ' ')"
for name in $pinned; do
  pins "$name"
  for args in "" reprovision; do
    : >"$e2e_calls"
    set +e
    # shellcheck disable=SC2086 # "" means no argument
    out=$(run_e2e $args); rc=$?
    set -e
    check "a wrong sha256 for $name stops mock-cluster.sh${args:+ $args} before it changes anything" \
      "$rc:$(grep -c '^error: the pinned charts and manifests did not succeed' <<<"$out"):$(grep -cvE '^docker (inspect|ps) ' "$e2e_calls" || true)" "1:1:0"
  done
done
pins
# 23. A Machine that has not joined: the node's containerd journal names the
#     limit. A fake Docker host with a control plane, a joined platform worker
#     and a tenant worker whose CRI plugin failed.
docker() {
  case $1 in
  ps) printf 'external-load-balancer|2026-11-16 10:00:00|bex-lb\ncontrol-plane|2026-11-16 10:00:01|bex-cp\nworker|2026-11-16 10:00:02|bex-worker-0\nworker|2026-11-16 10:00:03|bex-tenant-0\n' ;;
  inspect) echo running ;;
  exec)
    [ "$2 $3 $4" = "bex-tenant-0 journalctl -u" ] || { echo 'level=info msg="loading plugin" id=io.containerd.grpc.v1.cri'; return 0; }
    # Long enough that a grep -q exiting early would SIGPIPE this side.
    seq 1 20000 | sed 's/^/level=info msg="noise" n=/'
    echo 'level=warning msg="failed to load plugin" error="failed to create CRI service: failed to create cni conf monitor for default: failed to create fsnotify watcher: too many open files" id=io.containerd.grpc.v1.cri'
    seq 1 20000 | sed 's/^/level=info msg="noise" n=/' ;;
  esac
}
check "only the starved node is named" "$(inotify_starved_nodes | tr '\n' ' ')" "bex-tenant-0 "
limits 128 65536
set +e; out=$(inotify_join_check 2>&1); rc=$?; set -e
check "the join check stops the run" "$rc" "1"
check "the join check names the node, the limit and the command" \
  "$(grep -c -- '- bex-tenant-0' <<<"$out"):$(grep -c 'fs.inotify.max_user_instances (128) is used up' <<<"$out"):$(grep -cxF "         $raise" <<<"$out")" "1:1:1"
docker() { case $1 in ps) printf 'control-plane|2026-11-16 10:00:01|bex-cp\n' ;; inspect) echo running ;; exec) echo 'level=info msg="serving..."' ;; esac; }
set +e; out=$(inotify_join_check 2>&1); rc=$?; set -e
check "with no starved node the join check returns for the caller's own report" "$rc:$out" "0:"
unset -f docker
check "the bring-up runs the join check when a Machine has not joined, before its own report" \
  "$(awk '/\|\| inotify_join_check$/{j=NR} /reached Running within 8m/{e=NR} END{print (j && e && j<e) ? "ordered" : "unordered"}' scripts/mock-cluster.sh)" "ordered"

echo
echo "user-namespaced pods need an uncovered sysfs (w22/046):"
# 1. The DaemonSet runs on every node, whatever its taints, and acts in the
#    node's own mount namespace, where runc sets up each pod's mounts.
userns_ds="$tmp/userns-sysfs.yaml"
kubectl() { case "$*" in "apply -f -") cat >"$userns_ds" ;; *) return 0 ;; esac; }
install_userns_sysfs >/dev/null
unset -f kubectl
check "the DaemonSet tolerates every taint and selects no nodes" \
  "$(yq '.spec.template.spec.tolerations[0].operator + "|" + (.spec.template.spec.nodeSelector // "none")' "$userns_ds")" "Exists|none"
check "it enters PID 1's mount namespace on the host's PID namespace" \
  "$(yq '(.spec.template.spec.hostPID | tostring) + " " + (.spec.template.spec.containers[0].command | .[0:4] | join(" "))' "$userns_ds")" "true nsenter -t 1 -m"
# 2. Its loop mounts the sysfs read-only where it is missing, and only there.
#    Run the script it ships with shims; `sleep` ends the loop after one pass
#    (USR1, which the test traps to a clean exit).
userns_bin="$tmp/userns-bin"
mkdir -p "$userns_bin"
for c in mkdir mount; do
  printf '#!/usr/bin/env bash\necho "%s $*" >>"$USERNS_CALLS"\n' "$c" >"$userns_bin/$c"
done
printf '#!/usr/bin/env bash\nexit "$USERNS_MOUNTED"\n' >"$userns_bin/mountpoint"
printf '#!/usr/bin/env bash\nkill -USR1 "$PPID"\n' >"$userns_bin/sleep"
chmod +x "$userns_bin"/*
userns_script="$(yq '.spec.template.spec.containers[0].args[0]' "$userns_ds")"
export USERNS_CALLS="$tmp/userns-calls"
: >"$USERNS_CALLS"
USERNS_MOUNTED=1 PATH="$userns_bin:$PATH" bash -c "trap 'exit 0' USR1; $userns_script" 2>/dev/null
check "a node without the mount gets a read-only, nosuid, nodev, noexec sysfs at $USERNS_SYSFS_DIR" \
  "$(cat "$USERNS_CALLS")" "mkdir -p $USERNS_SYSFS_DIR
mount -t sysfs -o ro,nosuid,nodev,noexec sysfs $USERNS_SYSFS_DIR"
: >"$USERNS_CALLS"
USERNS_MOUNTED=0 PATH="$userns_bin:$PATH" bash -c "trap 'exit 0' USR1; $userns_script" 2>/dev/null
check "a node that has it is left alone" "$(cat "$USERNS_CALLS")" ""
# 3. The probe pod runs in a user namespace on exactly the node it names.
check "the probe pod is pinned, user-namespaced and tolerates every taint" \
  "$(userns_probe_pod bex-tenant-0-b | yq '.spec.nodeName + " " + (.spec.hostUsers | tostring) + " " + .spec.tolerations[0].operator + " " + .spec.restartPolicy')" \
  "bex-tenant-0-b false Exists Never"
# 4. The probe names each node whose pod did not start, with kubelet's reason
#    and the fix, and passes only when every worker's pod ran.
userns_calls="$tmp/userns-kubectl"
probe_phase_b=Pending
kubectl() {
  echo "kubectl $*" >>"$userns_calls"
  case "$*" in
  "get nodes -l !node-role.kubernetes.io/control-plane "*) printf 'bex-worker-0-a\nbex-tenant-0-b\n' ;;
  "apply -f -") cat >/dev/null ;;
  *" wait pod "*) [ "$probe_phase_b" = Succeeded ] ;;
  *" get pod userns-probe-bex-worker-0-a "*) echo Succeeded ;;
  *" get pod userns-probe-bex-tenant-0-b "*) echo "$probe_phase_b" ;;
  *" get events "*) echo 'FailedCreatePodSandBox: Failed to create pod sandbox: rpc error: failed to create shim task: OCI runtime create failed: runc create failed: unable to start container process: error during container init: error mounting "sysfs" to rootfs at "/sys": operation not permitted' ;;
  *) return 0 ;;
  esac
}
: >"$userns_calls"
set +e; out=$(BEX_USERNS_PROBE_SECONDS=1 userns_pods_start 2>&1); rc=$?; set -e
check "a node whose user-namespaced pod does not start fails the probe" "$rc" "1"
check "the failure names that node only, with kubelet's sysfs error" \
  "$(grep -c 'did not start on bex-tenant-0-b (Pending): FailedCreatePodSandBox: error mounting "sysfs"' <<<"$out"):$(grep -c 'bex-worker-0-a' <<<"$out")" "1:0"
check "the failure names the fix" "$(grep -c 'userns-sysfs DaemonSet' <<<"$out")" "1"
check "the probe pods are deleted after reading them" "$(grep -c 'delete pod -l app=userns-probe' "$userns_calls")" "2"
probe_phase_b=Succeeded
set +e; out=$(BEX_USERNS_PROBE_SECONDS=1 userns_pods_start 2>&1); rc=$?; set -e
check "every worker's pod running passes, silently" "$rc:$out" "0:"
kubectl() { case "$*" in "get nodes "*) return 0 ;; *) return 0 ;; esac; }
set +e; userns_pods_start >/dev/null 2>&1; rc=$?; set -e
check "no worker node to probe is a failure, not a pass" "$rc" "1"
unset -f kubectl
check "the bring-up installs it after the CNI wait, and the end-state check probes it" \
  "$(awk '/^require "node readiness \(post-CNI\)"/{c=NR} /^require ".*" install_userns_sysfs$/{i=NR} /userns_why=\$\(userns_pods_start/{p=1} END{print (c && i && c<i && p) ? "wired" : "unwired"}' scripts/mock-cluster.sh)" "wired"

echo
if [ "$fails" -ne 0 ]; then
  echo "FAILED: $fails check(s)" >&2
  exit 1
fi
echo "mock-cluster.sh contracts: all checks passed"

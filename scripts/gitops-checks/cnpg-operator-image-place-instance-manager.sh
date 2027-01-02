# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# Render the operator chart: its upgrade policy protects single-instance tenant
# databases, and bex's build must reach the actual Deployment image.
echo "==> CNPG operator image (bex's build) and in-place instance-manager upgrades"
pull_chart cloudnative-pg "$tmp/cloudnative-pg"
yq -r '.spec.source.helm.values' deploy/gitops/base/cnpg-operator.yaml >"$tmp/cnpg-values.yaml"
helm template cnpg-operator "$chart_archive" -n cnpg-system -f "$tmp/cnpg-values.yaml" >"$tmp/cnpg-render.yaml"
cnpg_image=$(yq -N 'select(.kind == "Deployment") | .spec.template.spec.containers[0].image' "$tmp/cnpg-render.yaml")
scalar cnpg_image "$cnpg_image"
# bex's build of 1.30.1 (deploy/cnpg-operator, w21/m606, w3/m724, w8/m110,
# w22/m1199, w1/m1202): patch 0001 keeps an owner's pgaudit across restarts, patch 0002
# updates installed extensions with ALTER EXTENSION ... UPDATE after major
# upgrades, patch 0003 restores pg_ivm's views after them, patch 0004 reads
# each Cluster's RoleBinding and primary Lease before creating them, and patch
# 0006 ends a standby's WAL receiver whose primary's node is gone, and patch
# 0007 lets an instance manager exit once PostgreSQL is down. The operator
# image also runs in every Postgres pod, so the env var that names it must match.
cnpg_bex_image='ghcr.io/bex-co/bex-operator:cnpg-1.30.1-bex.13-9b7e2a614d0f4d1c1ef9c7d6f3d59200a1af5f74@sha256:460e360ff72e6ae903e98266a324b134d8f84415f9a560425b1ffc68fa5f1a10'
[ "$cnpg_image" = "$cnpg_bex_image" ] \
  || { echo "FAIL: the rendered CNPG Deployment runs $cnpg_image, not bex's build $cnpg_bex_image (w21/m606)" >&2; fail=1; }
cnpg_operator_image_name=$(yq -N 'select(.kind == "Deployment") | .spec.template.spec.containers[0].env[] | select(.name == "OPERATOR_IMAGE_NAME") | .value' "$tmp/cnpg-render.yaml")
[ "$cnpg_operator_image_name" = "$cnpg_bex_image" ] \
  || { echo "FAIL: CNPG's OPERATOR_IMAGE_NAME is $cnpg_operator_image_name, not bex's build $cnpg_bex_image (w21/m606)" >&2; fail=1; }
yq -e 'select(.kind == "ConfigMap" and .metadata.name == "cnpg-controller-manager-config") | .data.ENABLE_INSTANCE_MANAGER_INPLACE_UPDATES == "true"' "$tmp/cnpg-render.yaml" >/dev/null \
  || { echo "FAIL: CNPG operator upgrades must enable in-place instance-manager updates" >&2; fail=1; }

# Zot registry auth guard (w7/m8, docs/ADR022-tenant-isolation.md § Registry access
# control): the in-cluster registry must deny anonymous access — unauthenticated
# catalog/pull/push from a tenant build pod is a cross-tenant hole. Asserts the
# committed Application values carry the auth machinery (a pinned chart, a mounted
# custom config with htpasswd auth + accessControl whose defaultPolicy is empty —
# anonymous denied). Auth checks use zot.yaml's source values; the rendered
# StatefulSet also pins the GC fix. A regression that drops
# auth, widens the anonymous policy, or unpins the chart fails CI.
ZOT="deploy/gitops/base/zot.yaml"
if [ -f "$ZOT" ]; then
  echo "==> $ZOT registry-auth shape"
  # Chart pinned to the repository-reviewed OCI manifest digest.
  rev="$(yq '.spec.source.targetRevision' "$ZOT")"
  [ "$rev" = "$(awk -F '|' '$1 == "zot" { print $5 }' deploy/helm-artifacts.lock)" ] \
    || { echo "FAIL: zot targetRevision is '$rev' — require the reviewed OCI digest" >&2; fail=1; }
  vals="$(yq '.spec.source.helm.values' "$ZOT")"
  pull_chart zot "$tmp/zot"
  printf '%s\n' "$vals" >"$tmp/zot-values.yaml"
  helm template zot "$chart_archive" -n bex-registry -f "$tmp/zot-values.yaml" >"$tmp/zot-render.yaml"
  zot_image=$(yq -N 'select(.kind == "StatefulSet") | .spec.template.spec.containers[0].image' "$tmp/zot-render.yaml")
  scalar zot_image "$zot_image"
  # bex's build of v2.1.24 (deploy/zot): the GC fixes (w8-routine/627) and the reload patch (w37/m1146).
  [ "$zot_image" = 'ghcr.io/bex-co/bex-operator:zot-2.1.24-bex.1-cc7c12264375e27e9db3b1f3cb132e20162a52d2@sha256:a9f5a6063d491f9c92cd42b374aac305ae1211eba517e09e2fdc7143644590ce' ] \
    || { echo "FAIL: bex's Zot (GC fix, reload patch) is not pinned in the rendered StatefulSet: $zot_image" >&2; fail=1; }
  # Per-App pull credentials (w7/m36): the operator manages the full Zot config via
  # the zot-config Secret, so mountConfig must be false (chart must not override it).
  echo "$vals" | yq -e '.mountConfig == false' >/dev/null \
    || { echo "FAIL: zot mountConfig must be false (operator manages config via zot-config Secret, w7/m36)" >&2; fail=1; }
  # Both externalSecrets (zot-config and zot-htpasswd) must be present.
  grep -q 'zot-config' <<<"$vals" \
    || { echo "FAIL: zot externalSecrets must reference zot-config Secret (operator-managed config, w7/m36)" >&2; fail=1; }
  grep -q 'zot-htpasswd' <<<"$vals" \
    || { echo "FAIL: zot externalSecrets must reference zot-htpasswd Secret" >&2; fail=1; }
  # Production sizing contract: enough disk for concurrent large uploads and
  # explicit compute requests so the registry is not admitted as BestEffort.
  echo "$vals" | yq -e '.pvc.storage == "200Gi"' >/dev/null \
    || { echo "FAIL: zot PVC must be 200Gi (ADR130 D4)" >&2; fail=1; }
  echo "$vals" | yq -e '.resources.requests.cpu == "500m" and .resources.requests.memory == "1Gi"' >/dev/null \
    || { echo "FAIL: zot resource requests must be cpu=500m memory=1Gi" >&2; fail=1; }
  echo "$vals" | yq -e '.resources.limits.cpu == "2" and .resources.limits.memory == "4Gi"' >/dev/null \
    || { echo "FAIL: zot resource limits must be cpu=2 memory=4Gi" >&2; fail=1; }
  # The bex-puller shared credential must NOT appear in the Zot chart values —
  # it is absent from the operator-managed per-App scheme (ADR022:204 closed).
  if grep -q 'bex-puller' <<<"$vals"; then
    echo "FAIL: zot values must not reference bex-puller (shared credential removed in w7/m36)" >&2; fail=1
  fi
  # Kubernetes defaults apiVersion/kind on StatefulSet PVC templates. Once Argo
  # removes the ignored immutable storage request, it also has to ignore the
  # whole requests map or the resulting empty-map shape self-heals forever.
  zot_ignores="$(yq -r '.spec.ignoreDifferences[] | select(.group == "apps" and .kind == "StatefulSet" and .name == "zot") | .jsonPointers[]' "$ZOT")"
  for pointer in \
    /spec/volumeClaimTemplates/0/apiVersion \
    /spec/volumeClaimTemplates/0/kind \
    /spec/volumeClaimTemplates/0/spec/resources/requests; do
    grep -qxF "$pointer" <<<"$zot_ignores" \
      || { echo "FAIL: zot ignoreDifferences is missing $pointer (prevents StatefulSet PVC normalization drift)" >&2; fail=1; }
  done
  if grep -q '/storageClassName$' <<<"$zot_ignores"; then
    echo "FAIL: zot ignoreDifferences must not ignore the claim template's storageClassName (it would hide a registry volume off the LUKS class, w4/m714)" >&2; fail=1
  fi
fi

# For each multi-source base Application with vendored values (kratos, hydra,
# openfga, openbao, traefik, ...): authenticate the locked chart once, then
# render it with the base values alone and with each overlay's values layered on
# top (the same order Argo's valueFiles use — later wins). Globs every overlay
# dir, so a prod-only layer (e.g. openbao's server.ha.replicas: 3 or traefik's
# LoadBalancer) is rendered here, not first in prod. Namespace comes from the
# Application itself so this generalizes across components in different namespaces
# (auth vs secrets vs traefik).
require_bash 4 # sourced by gitops-validate.sh, which loads it
declare -A chart_archives
for chart in kratos hydra openfga openbao traefik; do
  app="deploy/gitops/base/$chart.yaml"
  ns="$(yq '.spec.destination.namespace' "$app")"
  pull_chart "$chart" "$tmp/$chart" \
    || { echo "FAIL: cannot authenticate locked $chart chart" >&2; fail=1; continue; }
  chart_archives[$chart]=$chart_archive
  layerings=("deploy/gitops/base/values/$chart.values.yaml")
  for ov in deploy/gitops/overlays/*/values/$chart.values.yaml; do
    [ -f "$ov" ] && layerings+=("deploy/gitops/base/values/$chart.values.yaml -f $ov")
  done
  for values in "${layerings[@]}"; do
    echo "==> helm template locked $chart -n $ns -f $values"
    # shellcheck disable=SC2086 # $values intentionally splits into -f args
    helm template "$chart" "${chart_archives[$chart]}" -n "$ns" -f $values >/dev/null \
      || { echo "FAIL: $chart values do not render against its locked chart" >&2; fail=1; }
  done
done

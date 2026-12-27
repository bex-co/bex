# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# w22/m1173: bex-agent-image-prewarm pulls bex-api's agent image onto every
# sandbox node before a session needs it. A kustomize replacement copies the
# image from bex-api's BEX_AGENT_SESSION_IMAGE, the one value deploy.yml's
# write-back pins; a pre-pull of any other image warms nothing and leaves the
# first session after a deploy pulling for about 85 s.
echo "==> the agent image pre-pull takes bex-api's agent image (w22/m1173)"
# agent_prewarm_drift <render>: why the render's pre-pull is not bex-api's
# digest-pinned agent image on the sandbox pool, or nothing.
agent_prewarm_drift() {
  local api prewarm pool
  api="$(yq -N 'select(.kind == "Deployment" and .metadata.name == "bex-api") | .spec.template.spec.containers[] | select(.name == "api") | .env[] | select(.name == "BEX_AGENT_SESSION_IMAGE") | .value' <<<"$1")"
  prewarm="$(yq -N 'select(.kind == "DaemonSet" and .metadata.name == "bex-agent-image-prewarm") | .spec.template.spec.initContainers[] | select(.name == "agent-image") | .image' <<<"$1")"
  pool="$(yq -N 'select(.kind == "DaemonSet" and .metadata.name == "bex-agent-image-prewarm") | .spec.template.spec.nodeSelector."bex.co/pool"' <<<"$1")"
  if ! [[ "$api" =~ ^ghcr\.io/bex-co/bex-agent-sandbox@sha256:[0-9a-f]{64}$ ]]; then
    echo "bex-api's BEX_AGENT_SESSION_IMAGE is '$api', not the agent image by digest"
  elif [ "$prewarm" != "$api" ]; then
    echo "bex-agent-image-prewarm pulls '$prewarm' but bex-api starts sessions from '$api'"
  elif [ "$pool" != sandbox ]; then
    echo "bex-agent-image-prewarm runs on pool '$pool', not the sandbox pool"
  fi
}
for render in prod_operator_render default_operator_render; do
  drift="$(agent_prewarm_drift "${!render}")"
  if [ -n "$drift" ]; then
    echo "FAIL: ${render%_render}: $drift" >&2
    fail=1
  fi
done
# The guard bites, and a pin moves both: rewrite bex-api's digest as the
# write-back does, then pin the pre-pull's own image instead of taking it.
cp -R lego/operator/config "$tmp/agent-prewarm"
moved="sha256:$(printf 'd%.0s' {1..64})"
sed -E "s#(value: ghcr.io/bex-co/bex-agent-sandbox)@sha256:[a-f0-9]+#\1@${moved}#" lego/operator/config/api/deployment.yaml >"$tmp/agent-prewarm/api/deployment.yaml"
moved_render="$(kubectl kustomize "$tmp/agent-prewarm/prod")"
if [ -n "$(agent_prewarm_drift "$moved_render")" ] || ! grep -qF "image: ghcr.io/bex-co/bex-agent-sandbox@${moved}" <<<"$moved_render"; then
  echo "FAIL: rewriting bex-api's agent image pin does not move bex-agent-image-prewarm with it: $(agent_prewarm_drift "$moved_render")" >&2
  fail=1
fi
yq -i 'del(.replacements)' "$tmp/agent-prewarm/api/kustomization.yaml"
yq -i '.spec.template.spec.initContainers[0].image = "ghcr.io/bex-co/bex-agent-sandbox@sha256:'"$(printf 'e%.0s' {1..64})"'"' "$tmp/agent-prewarm/api/agent-image-prewarm.yaml"
if [ -z "$(agent_prewarm_drift "$(kubectl kustomize "$tmp/agent-prewarm/prod")")" ]; then
  echo "FAIL: the agent image pre-pull guard passes a pre-pull pinned to another digest" >&2
  fail=1
fi

check_request_path_ha() {
  local label="$1" manifest="$2" deployment="$3" pdb_manifest="$4" pdb="$5"
  local replicas required preferred spread min_available
  replicas="$(yq -N "select(.kind == \"Deployment\" and .metadata.name == \"$deployment\") | .spec.replicas" "$manifest" | tr -d '\n')"
  # w2/029: node-spread may be required OR preferred (weight >= 1, hostname
  # topologyKey). Required left rollout surge pods Pending (FailedScheduling)
  # on the 3-node platform pool; hydra/kratos/bex-api moved to preferred,
  # openfga keeps required. A hostname topology spread that refuses to
  # schedule (DoNotSchedule) counts too: traefik uses one, because the
  # scheduler counts its pods draining SSH for anti-affinity (w6/164).
  required="$(yq -N "select(.kind == \"Deployment\" and .metadata.name == \"$deployment\") | .spec.template.spec.affinity.podAntiAffinity.requiredDuringSchedulingIgnoredDuringExecution | length" "$manifest" | tr -d '\n')"
  spread="$(yq -N "select(.kind == \"Deployment\" and .metadata.name == \"$deployment\") | .spec.template.spec.topologySpreadConstraints[]? | select(.topologyKey == \"kubernetes.io/hostname\" and .whenUnsatisfiable == \"DoNotSchedule\") | .maxSkew" "$manifest" | { grep -c . || true; })"
  # Count the matching terms line by line: the array-length form printed a
  # value per document, and the joined digits were then read as one octal
  # number that overflowed, so the verdict depended on how many documents
  # followed the Deployment (w4/m235).
  preferred="$(yq -N "select(.kind == \"Deployment\" and .metadata.name == \"$deployment\") | .spec.template.spec.affinity.podAntiAffinity.preferredDuringSchedulingIgnoredDuringExecution[]? | select(.weight >= 1 and .podAffinityTerm.topologyKey == \"kubernetes.io/hostname\") | .weight" "$manifest" | { grep -c . || true; })"
  min_available="$(yq -N "select(.kind == \"PodDisruptionBudget\" and .metadata.name == \"$pdb\") | .spec.minAvailable" "$pdb_manifest" | tr -d '\n')"
  if ! [[ "$replicas" =~ ^[0-9]+$ ]] || (( replicas < 2 )); then
    echo "FAIL: $label renders replicas '$replicas', want >=2" >&2
    fail=1
  fi
  if { ! [[ "$required" =~ ^[0-9]+$ ]] || (( required < 1 )); } && { ! [[ "$preferred" =~ ^[0-9]+$ ]] || (( preferred < 1 )); } \
    && { ! [[ "$spread" =~ ^[0-9]+$ ]] || (( spread < 1 )); }; then
    echo "FAIL: $label has no hostname pod anti-affinity (required or preferred) or DoNotSchedule hostname topology spread" >&2
    fail=1
  fi
  if [ "$min_available" != "1" ]; then
    echo "FAIL: $label PDB minAvailable is '$min_available', want 1" >&2
    fail=1
  fi
}

check_request_path_ha hydra "$tmp/hydra-prod.yaml" hydra "$tmp/hydra-prod.yaml" hydra
check_request_path_ha kratos "$tmp/kratos-prod.yaml" kratos "$tmp/kratos-prod.yaml" kratos
check_request_path_ha openfga "$tmp/openfga-prod.yaml" openfga "$tmp/prod-apps.yaml" openfga
check_request_path_ha traefik "$tmp/traefik-prod.yaml" traefik "$tmp/traefik-prod.yaml" traefik
check_request_path_ha bex-api "$tmp/bex-operator-prod.yaml" bex-api "$tmp/bex-operator-prod.yaml" bex-api
check_request_path_ha dashboard "$tmp/dashboard.yaml" dashboard "$tmp/dashboard.yaml" dashboard

# w1/290: the function above also takes a preferred anti-affinity, which does
# not guarantee two nodes, so pin the dashboard's spread exactly
# (dashboard/deploy/deployment.yaml says why each field is there) and the
# PodDisruptionBudget's selector to the pods' own labels.
dashboard_labels="$(yq -N -o=json -I=0 'select(.kind == "Deployment") | .spec.template.metadata.labels | sort_keys(..)' "$tmp/dashboard.yaml")"
dashboard_pdb_labels="$(yq -N -o=json -I=0 'select(.kind == "PodDisruptionBudget") | .spec.selector.matchLabels | sort_keys(..)' "$tmp/dashboard.yaml")"
dashboard_spread="$(yq -N -o=json -I=0 'select(.kind == "Deployment") | .spec.template.spec.topologySpreadConstraints | sort_keys(..)' "$tmp/dashboard.yaml")"
want_spread="[{\"labelSelector\":{\"matchLabels\":$dashboard_labels},\"matchLabelKeys\":[\"pod-template-hash\"],\"maxSkew\":1,\"nodeTaintsPolicy\":\"Honor\",\"topologyKey\":\"kubernetes.io/hostname\",\"whenUnsatisfiable\":\"DoNotSchedule\"}]"
if [ "$dashboard_spread" != "$want_spread" ]; then
  echo "FAIL: dashboard topology spread is '$dashboard_spread', want '$want_spread'" >&2
  fail=1
fi
if [ "$dashboard_pdb_labels" != "$dashboard_labels" ]; then
  echo "FAIL: dashboard PDB selects '$dashboard_pdb_labels', want the pods' labels '$dashboard_labels'" >&2
  fail=1
fi

# The dashboard's pod meets the platform pods' securityContext baseline, which
# needs a read-only root, and carries no service-account token: its server
# writes no file and never calls the Kubernetes API.
dashboard_unhardened="$(yq ea "$(cat scripts/lib/platform-pod-hardening-guard.yq)" "$tmp/dashboard.yaml" | sed '/^$/d')"
if [ -n "$dashboard_unhardened" ]; then
  echo "FAIL: the dashboard is below the platform securityContext baseline (scripts/lib/platform-pod-hardening-guard.yq)" >&2
  fail=1
fi
dashboard_token="$(yq -N 'select(.kind == "Deployment") | .spec.template.spec.automountServiceAccountToken' "$tmp/dashboard.yaml")"
if [ "$dashboard_token" != "false" ]; then
  echo "FAIL: dashboard automountServiceAccountToken is '$dashboard_token', want 'false'" >&2
  fail=1
fi

# shellcheck shell=bash
# The Secrets and ConfigMaps a Deployment's pods read only when they start, and
# the one restart that makes them read a change (w5/196, w33/m1199). Sourced by
# operator-pins.sh and cp-token-secret.sh, so the two agree on what is recorded
# and a rotated token restarts bex-api once, not once in each.
#
# A restart made here records what the pods it made have read, by uid and
# resourceVersion, in the Deployment's bex.co/start-inputs annotation. A later
# deploy restarts it again only when that changed. A script that restarts one
# itself after a manual rotation (scripts/push-secret.sh and others) records
# nothing, so the next deploy restarts it once more.

start_inputs_annotation=bex.co/start-inputs

# start_inputs NAMESPACE NAME DEPLOYMENT_JSON: the Secrets and ConfigMaps the
# Deployment reads at start, as sorted comma-separated
# `<kind>/<name>=<uid>:<resourceVersion>` (`=absent` for a missing optional
# one). Fails when one cannot be read. They are what env and envFrom name, and
# what a volume mounts: a process that reads a mounted file once keeps the old
# bytes after the kubelet refreshed the file. The operator is the exception. It
# watches its mounted certificates and reloads them.
start_inputs() {
  local mounted=true refs ref state
  [ "$2" != bex-controller-manager ] || mounted=false
  refs="$(jq -r --argjson mounted "$mounted" '
    .spec.template.spec
    | [((.containers // [])[], (.initContainers // [])[]
          | ((.env // [])[] | .valueFrom // empty
              | (.secretKeyRef // empty | "secret/\(.name)"), (.configMapKeyRef // empty | "configmap/\(.name)")),
            ((.envFrom // [])[]
              | (.secretRef // empty | "secret/\(.name)"), (.configMapRef // empty | "configmap/\(.name)"))),
       (if $mounted then (.volumes // [])[] else empty end
          | (.secret // empty | "secret/\(.secretName)"), (.configMap // empty | "configmap/\(.name)"),
            ((.projected.sources // [])[]
              | (.secret // empty | "secret/\(.name)"), (.configMap // empty | "configmap/\(.name)")))]
    | unique[]' <<<"$3")" || return 1
  for ref in $refs; do
    state="$(kubectl -n "$1" get "$ref" --ignore-not-found \
      -o jsonpath='{.metadata.uid}:{.metadata.resourceVersion}')" || return 1
    printf '%s=%s\n' "$ref" "${state:-absent}"
  done | paste -sd, -
}

# read_start_inputs NAMESPACE NAME: sets $inputs to what the Deployment reads at
# start and $recorded to what its last restart recorded. Fails when either
# cannot be read.
read_start_inputs() {
  local deployment
  inputs="" recorded=""
  deployment="$(kubectl -n "$1" get deployment "$2" -o json)" &&
    recorded="$(jq -r --arg key "$start_inputs_annotation" '.metadata.annotations[$key] // ""' <<<"$deployment")" &&
    inputs="$(start_inputs "$1" "$2" "$deployment")"
}

# changed_start_inputs: the names in $inputs that $recorded lacks or has at
# another version, or nothing. Names only: the uid and resourceVersion stay out
# of the public log. A name a release added counts, since a later step of the
# deploy may have written it after Argo's pods started; one it dropped does not.
changed_start_inputs() {
  comm -13 <(tr , '\n' <<<"$recorded" | sort) <(tr , '\n' <<<"$inputs" | sort) |
    cut -d= -f1 | paste -sd' ' -
}

# restart_once NAMESPACE NAME REASON: restarts the Deployment and waits for it.
restart_once() {
  echo "restarting $2 once: $3"
  kubectl -n "$1" rollout restart "deployment/$2" &&
    kubectl -n "$1" rollout status "deployment/$2" --timeout=300s
}

# record_start_inputs NAMESPACE NAME: records $inputs, read before the running
# pods started, so whatever changed since differs at the next deploy.
record_start_inputs() {
  [ "$inputs" = "$recorded" ] ||
    kubectl -n "$1" annotate deployment "$2" --overwrite "${start_inputs_annotation}=${inputs}"
}

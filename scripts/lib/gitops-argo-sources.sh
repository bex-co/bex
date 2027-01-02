#!/usr/bin/env bash
# Print what production's Argo CD Applications deploy, for the checks that ask
# what runs in production (scripts/lib/gitops-check.sh's argo-sources render):
#
#   bash scripts/lib/gitops-argo-sources.sh <the platform overlay's render>
#
# The platform overlay (deploy/gitops/overlays/prod) defines the Applications.
# Each source in this repository renders as Argo CD renders it: a directory
# with a Chart.yaml through helm template, with the Application's release name,
# namespace, value files, values and parameters, and any other through
# kustomize, with the Application's patches. An object that names no namespace gets its Application's
# destination, as Argo CD gives it, unless its kind is cluster-scoped. The
# operator's tree (lego/operator/config/prod) is left out: checks read it as its
# own render, bex-operator-prod.
#
# A chart from a registry cannot be rendered offline, so each such source is
# printed as the values its Application gives it, merged in Argo CD's order
# (value files, values or valuesObject, then parameters), as a document of kind
# ArgoChartValues that no API server serves:
#
#   kind: ArgoChartValues
#   metadata: {name: <Application>, namespace: <destination>}
#   spec: {chart: <repoURL>, release: <release name>, values: {...}}
#
# A field handed to a command is one plain word, never an option (gitops-word.jq).
set -euo pipefail
cd "$(dirname "$0")/../.."
apps="${1:?usage: gitops-argo-sources.sh <the platform overlay render>}"
repo=git@github.com:bex-co/bex.git
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

# Kinds Argo CD leaves without a namespace.
cluster_scoped='["APIService", "CSIDriver", "ClusterIssuer", "ClusterRole", "ClusterRoleBinding",
  "CustomResourceDefinition", "IngressClass", "MutatingAdmissionPolicy", "MutatingAdmissionPolicyBinding",
  "MutatingWebhookConfiguration", "Namespace", "PersistentVolume", "PriorityClass", "RuntimeClass",
  "StorageClass", "ValidatingAdmissionPolicy", "ValidatingAdmissionPolicyBinding", "ValidatingWebhookConfiguration"]'

yq ea -o=json -I=0 'select(.kind == "Application")' "$apps" | jq -c "$(cat scripts/lib/gitops-word.jq)"'
  (.metadata.name | word("the name of an Application")) as $app | .spec.destination.namespace as $namespace
  | ([.spec.source] + (.spec.sources // []))[] | select(. != null and (.path // "") != "")
  | {app: $app, namespace: ($namespace | word("the namespace of Application \($app)")),
     repo: (.repoURL | word("the repoURL of Application \($app)")), path: (.path | word("the path of Application \($app)")),
     release: (.helm.releaseName // $app | word("the releaseName of Application \($app)")),
     valueFiles: (.helm.valueFiles // []),
     # Argo CD reads valuesObject instead of values when both are set.
     values: (.helm.valuesObject // .helm.values // {} | if type == "string" then . else tojson end),
     parameters: (.helm.parameters // []), patches: (.kustomize.patches // [])}' >"$tmp/sources"

n=0
while IFS= read -r source; do
  n=$((n + 1))
  read -r app namespace source_repo path release < <(jq -r '"\(.app) \(.namespace) \(.repo) \(.path) \(.release)"' <<<"$source")
  # A value file is the chart's own, or with $values/ the repository's.
  value_files=()
  while IFS= read -r file; do
    case "$file" in
      '$values/'*) value_files+=("${file#\$values/}") ;;
      *) [ "$source_repo" = "$repo" ] || { echo "FAIL: Application $app reads $file from a chart this repository lacks" >&2; exit 1; }
        value_files+=("$path/$file") ;;
    esac
  done < <(jq -r '.valueFiles[]' <<<"$source")
  jq -r '.values' <<<"$source" >"$tmp/values-$n.yaml"
  jq -c '.parameters' <<<"$source" >"$tmp/parameters-$n.json"

  if [ "$source_repo" != "$repo" ]; then
    # A parameter sets a dotted path, as helm --set does.
    jq 'reduce .[] as $p ({}; setpath($p.name | split("."); $p.value))' "$tmp/parameters-$n.json" >"$tmp/set-$n.json"
    yq ea -o=json -I=0 -- '. as $file ireduce ({}; . * ($file // {}))' "${value_files[@]}" "$tmp/values-$n.yaml" "$tmp/set-$n.json" |
      jq -c --arg app "$app" --arg namespace "$namespace" --arg chart "$source_repo" --arg release "$release" \
        '{apiVersion: "bex.co/v1", kind: "ArgoChartValues", metadata: {name: $app, namespace: $namespace},
          spec: {chart: $chart, release: $release, values: .}}'
    continue
  fi
  [ "$path" != lego/operator/config/prod ] || continue
  if [ -f "$path/Chart.yaml" ]; then
    args=()
    for file in "${value_files[@]}"; do args+=(-f "$file"); done
    args+=(-f "$tmp/values-$n.yaml")
    while IFS= read -r parameter; do
      args+=("$parameter")
    done < <(jq -r '.[] | (if .forceString then "--set-string=" else "--set=" end) + "\(.name)=\(.value)"' "$tmp/parameters-$n.json")
    helm template "$release" "$path" --namespace "$namespace" "${args[@]}" >"$tmp/render-$n.yaml"
  else
    # An Application's patches follow its source's own, as in Argo CD.
    patches="$(jq -c '.patches' <<<"$source")"
    if [ "$patches" != "[]" ]; then
      cp -R "$path" "$tmp/source-$n"
      path="$tmp/source-$n"
      PATCHES="$patches" yq -i '.patches = (.patches // []) + env(PATCHES)' "$path/kustomization.yaml"
    fi
    kubectl kustomize "$path" >"$tmp/render-$n.yaml"
  fi
  yq ea -o=json -I=0 'select(. != null)' "$tmp/render-$n.yaml" |
    jq -c --arg namespace "$namespace" --argjson cluster "$cluster_scoped" \
      'if .kind | IN($cluster[]) then . else .metadata.namespace //= $namespace end'
done <"$tmp/sources" | yq -p=json -o=yaml -P '.'

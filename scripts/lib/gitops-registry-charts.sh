#!/usr/bin/env bash
# Print the RBAC objects and the workloads that production's registry charts
# render, for the checks that ask what an account may do
# (scripts/lib/gitops-check.sh's registry-charts render):
#
#   bash scripts/lib/gitops-registry-charts.sh <the argo-sources render> DIR
#
# gitops-argo-sources.sh prints such a chart as an ArgoChartValues document. This
# renders each with those values, from its locked archive in DIR/<chart>, which
# scripts/ops/helm-artifact.sh pulls when DIR lacks it. An object that names no
# namespace gets its Application's, as Argo CD gives it. The charts run side by
# side. Needs the network, no credential. It prints every chart or nothing, and
# exits 75 when only a download failed. A field handed to a command is one plain
# word, never an option (gitops-word.jq).
set -euo pipefail
cd "$(dirname "$0")/../.."
sources="${1:?usage: gitops-registry-charts.sh <the argo-sources render> DIR}"
archives="${2:?usage: gitops-registry-charts.sh <the argo-sources render> DIR}"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

# render_chart DOCUMENT: print one ArgoChartValues document's objects.
render_chart() {
  local namespace chart release archive
  read -r namespace chart release < <(jq -r '"\(.metadata.namespace) \(.spec.chart | sub(".*/"; "")) \(.spec.release)"' <<<"$1")
  archive="$(compgen -G "$archives/$chart/$chart-*.tgz")" ||
    archive="$(bash scripts/ops/helm-artifact.sh pull "$chart" "$archives/$chart")" || return
  helm template "$release" "$archive" --namespace "$namespace" --skip-tests -f <(jq '.spec.values' <<<"$1") |
    yq -o=json -I=0 'select(.kind | test("^((Cluster)?Role(Binding)?|DaemonSet|Deployment|StatefulSet|Job|CronJob)$"))' |
    jq -c --arg namespace "$namespace" 'if .kind | startswith("Cluster") then . else .metadata.namespace //= $namespace end'
}

yq -o=json -I=0 'select(.kind == "ArgoChartValues")' "$sources" | jq -c "$(cat scripts/lib/gitops-word.jq)"'
  (.metadata.name | word("the name of an ArgoChartValues")) as $app
  | .metadata.namespace |= word("the namespace of ArgoChartValues \($app)")
  | .spec.chart |= word("the chart of ArgoChartValues \($app)")
  | .spec.release |= word("the release of ArgoChartValues \($app)")' >"$tmp/documents"
pids=()
while IFS= read -r document; do
  render_chart "$document" >"$tmp/${#pids[@]}" &
  pids+=("$!")
done <"$tmp/documents"
[ "${#pids[@]}" -gt 0 ] || { echo "FAIL: $sources has no ArgoChartValues, so no chart to render" >&2; exit 1; }
failed=0
for pid in "${pids[@]}"; do
  rc=0
  wait "$pid" || rc=$?
  # A failure that is not the network's is the one to report.
  case "$rc/$failed" in 0/* | 75/[!0]*) ;; *) failed="$rc" ;; esac
done
[ "$failed" = 0 ] || exit "$failed"
for i in "${!pids[@]}"; do cat "$tmp/$i"; done | yq -p=json -o=yaml -P '.'

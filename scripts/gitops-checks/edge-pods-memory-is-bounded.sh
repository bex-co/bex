#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/edge-pods-memory-is-bounded.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh
sources="$(gitops_render argo-sources)"

# Production's edge pods run on the platform nodes beside OpenBao, the control
# plane's databases and bex-api, so each has a memory limit, and requests the
# scheduler counts (the sizes and what they hold are explained in
# overlays/prod/values/traefik.values.yaml). Under 1 GiB an edge pod's bounded
# pools, 256 MiB of held request bodies and 256 MiB of codecs, would not fit
# beside the 370 MiB it used at its peak in 2026-12; over 2 GiB the two edge
# pods a node holds through a roll would take half of its 8 GB. A CPU limit
# would throttle every tenant's requests.
echo "==> production's edge pods have a memory limit between 1 and 2 GiB, CPU and memory requests, and no CPU limit"

resources="$(yq -o=json -I=0 'select(.kind == "ArgoChartValues" and .metadata.name == "traefik") | .spec.values.resources' "$sources")"
problem="$(jq -r '
  def mib: tostring | capture("^(?<n>[0-9]+)(?<unit>Mi|Gi)$") | (.n | tonumber) * (if .unit == "Gi" then 1024 else 1 end);
  if (.limits.memory // "") == "" then "have no memory limit"
  elif ([.limits.memory | mib] | length != 1 or .[0] < 1024 or .[0] > 2048) then "have a memory limit of \(.limits.memory)"
  elif (.requests.memory // "") == "" or (.requests.cpu // "") == "" then "do not request both CPU and memory"
  elif .limits.cpu then "have a CPU limit"
  else empty end' <<<"${resources:-null}")"
if [ -n "$problem" ]; then
  echo "FAIL: production's edge pods $problem (resources in deploy/gitops/overlays/prod/values/traefik.values.yaml)" >&2
  fail=1
fi

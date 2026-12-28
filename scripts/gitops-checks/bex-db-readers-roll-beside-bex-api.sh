#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/bex-db-readers-roll-beside-bex-api.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# bex-api migrates bex-db and grants the SSH gateway's role what a release
# adds, so no other workload that reads bex-db may roll in an earlier Argo sync
# wave: it would run a release's queries on the tables before it. One that waits
# for those tables, as the gateway does, would stop the release for good, since
# Argo applies bex-api only once the earlier wave is healthy.
echo "==> what reads bex-db rolls no earlier than bex-api, which migrates it (w33/m1199)"

# <wave> <kind>/<name> of each workload with a Secret bex-db-… in its env.
readers="$(yq -N 'select(.spec.template.spec.containers) |
  select([.spec.template.spec | (.containers[], .initContainers[]) | (.env[].valueFrom.secretKeyRef.name, .envFrom[].secretRef.name) | select(test("^bex-db-"))] | length > 0) |
  (.metadata.annotations."argocd.argoproj.io/sync-wave" // "0") + " " + .kind + "/" + .metadata.name' "$(gitops_render bex-operator-prod)")"
api="$(awk '$2 == "Deployment/bex-api" {print $1}' <<<"$readers")"
if [ -z "$api" ] || [ "$(grep -c . <<<"$readers")" -lt 2 ]; then
  echo "FAIL: found no bex-api, or no other workload, that reads a bex-db- Secret, so this check looks at nothing: $readers" >&2
  fail=1
else
  while read -r wave name; do
    [ "$wave" -ge "$api" ] || {
      echo "FAIL: $name reads bex-db in sync wave $wave, before bex-api migrates it in wave $api. Set argocd.argoproj.io/sync-wave: \"$api\"" >&2
      fail=1
    }
  done <<<"$readers"
fi

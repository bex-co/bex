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

# In production only bex-api connects as the database's owner. Every other
# program has a login of its own (docs/runbooks/control-plane-db-logins.md), and
# a Secret that is missing must stop its new pod, not start it with none.
secret_env() { # secret_env SELECT: <kind>/<name> of each workload with such a secretKeyRef or secretRef
  yq -N 'select(.spec.template.spec.containers) |
    select([.spec.template.spec | (.containers[], .initContainers[]) | (.env[].valueFrom.secretKeyRef, .envFrom[].secretRef) | select('"$1"')] | length > 0) |
    .kind + "/" + .metadata.name' "$(gitops_render bex-operator-prod)"
}
owners="$(secret_env '.name == "bex-db-app"')"
[ "$owners" = "Deployment/bex-api" ] || {
  echo "FAIL: in config/prod, what connects to bex-db as its owner (Secret bex-db-app) is '$owners', want bex-api alone. Give the program a login: docs/runbooks/control-plane-db-logins.md" >&2
  fail=1
}
optional="$(secret_env '(.name | test("^bex-db-")) and .name != "bex-db-app" and .optional == true')"
[ -z "$optional" ] || {
  echo "FAIL: in config/prod, the bex-db login of $optional is optional: without its Secret the pod would start with no database" >&2
  fail=1
}

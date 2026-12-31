#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/prod-applications-use-reviewed-sources.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# Every Argo CD Application production renders, whichever file or patch gives it
# its final form, is in the restricted bex-platform AppProject
# (deploy/gitops/base/appproject.yaml) and deploys only this repository or a
# chart of our mirror at the digest deploy/helm-artifacts.lock records.
echo "==> production's Applications deploy only reviewed sources"
apps="$(gitops_render prod-apps)"
yq ea -o=json -I=0 'select(.kind == "Application")' "$apps" >"$check_tmp/applications"
[ -s "$check_tmp/applications" ] || { echo "FAIL: prod-apps renders no Application, so this check looks at nothing" >&2; fail=1; }

jq -r --rawfile lock deploy/helm-artifacts.lock '
  # A mirror repository and its locked digest; a chart the lock gives a dash is not mirrored.
  ([$lock | split("\n")[] | split("|") | select((.[4] // "") | test("^sha256:[0-9a-f]{64}$"))
    | {key: "oci://ghcr.io/bex-co/bex-charts/\(.[0])", value: .[4]}] | from_entries) as $digests
  | .metadata.name as $app
  | ([.spec.source, .spec.sources[]?] | map(select(. != null))) as $sources
  | (if .spec.project == "bex-platform" then empty else "is in project \(.spec.project), not bex-platform" end),
    (if $sources == [] then "names no source" else empty end),
    ($sources[]
      | (.repoURL == "git@github.com:bex-co/bex.git") as $ours
      | ($digests[.repoURL // ""] // "not mirrored") as $digest
      | select((.chart == null and ($ours or (.path == "." and .targetRevision == $digest))) | not)
      | "deploys \(.chart // .path) of \(.repoURL) at \(.targetRevision), which is neither this repository nor a mirror chart at its digest in deploy/helm-artifacts.lock")
  | "Application \($app) \(.)"' "$check_tmp/applications" >"$check_tmp/refused"
while IFS= read -r refused; do
  echo "FAIL: $refused" >&2
  fail=1
done <"$check_tmp/refused"

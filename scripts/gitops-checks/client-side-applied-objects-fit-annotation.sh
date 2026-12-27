#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/client-side-applied-objects-fit-annotation.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# Argo CD applies the platform overlay client-side, which repeats each object in
# its last-applied-configuration annotation, and the API server refuses more
# than 262144 bytes of annotations. One object over it fails the whole sync, so
# nothing after it in the overlay reaches production. Such an object needs the
# sync option ServerSideApply=true. The operator's Application sets that for all
# of its objects (deploy/gitops/base/bex.yaml).
echo "==> every object the platform overlay applies client-side fits its last-applied annotation"
# The 2 KiB left are for Argo CD's tracking id and the object's own annotations.
limit=$((262144 - 2048))
oversized="$(yq ea -o=json -I=0 '.' "$(gitops_render prod-apps)" | jq -r --argjson limit "$limit" '
  select(. != null and (.metadata.annotations["argocd.argoproj.io/sync-options"] // "" | contains("ServerSideApply=true") | not))
  | (tojson | utf8bytelength) as $bytes | select($bytes > $limit)
  | "\(.kind) \(.metadata.namespace // "")/\(.metadata.name) is \($bytes) bytes"')"
while IFS= read -r object; do
  [ -n "$object" ] || continue
  echo "FAIL: $object and a client-side apply takes $limit: annotate it argocd.argoproj.io/sync-options: ServerSideApply=true" >&2
  fail=1
done <<<"$oversized"

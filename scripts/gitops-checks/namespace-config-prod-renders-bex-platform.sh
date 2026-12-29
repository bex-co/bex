# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# Argo refuses a whole sync when one object targets a namespace its project
# does not list, so one such object stalls every operator and bex-api roll
# (w10/m779: the node fence's kube-node-lease Role). $kpack_render is
# vendored-kpack-v0-18-0-integrity.sh's.
echo "==> every namespace config/prod and the kpack chart render into is a bex-platform AppProject destination"
missing_destinations="$(yq -N 'select(.metadata.namespace != null) | .metadata.namespace' "$tmp/bex-operator-prod.yaml" - <<<"$kpack_render" | sort -u \
  | while read -r ns; do
      NS="$ns" yq -e '.spec.destinations[] | select(.server == "https://kubernetes.default.svc" and .namespace == strenv(NS))' \
        deploy/gitops/base/appproject.yaml >/dev/null 2>&1 || printf '%s ' "$ns"
    done)"
if [ -n "$missing_destinations" ]; then
  echo "FAIL: config/prod or the kpack chart renders into namespaces the bex-platform AppProject does not permit: $missing_destinations" >&2
  fail=1
fi

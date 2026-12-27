#!/usr/bin/env bash
set -euo pipefail

# Install the lifecycle server's tenant-lookup bearer in its own namespace
# without printing it or committing it to Git. The bearer is derived from the
# canonical control-plane token that cp-token-secret.sh installs
# (lib/opensandbox_lookup_token.py): it opens GET /v1/sandbox-tenants and no
# other control-plane route, and the token cannot be recovered from it. The
# Secret holds it under lookup_token, and under the key's old name, cp_token,
# too: Argo CD applies the server's manifest on a push and this runs hours later
# in the deploy, so each must work with the other's previous version. Drop
# cp_token once production's Secret holds lookup_token and the manifest reads
# nothing else.
#
#   opensandbox-server-secret.sh              write the bearer (run once bex-api
#                                             runs a release that accepts it)
#   opensandbox-server-secret.sh --if-absent  write it only when the Secret does
#                                             not exist yet (a fresh cluster)
#
# A bex-api built before the lookup bearer refuses it, so pinning bex-api back
# by hand to such an image breaks every sandbox lookup: revert the change
# through Git instead, whose deploy writes back what that release accepts
# (ADR042 § Security principals and fail-closed rules).

source_namespace="${BEX_SYSTEM_NAMESPACE:-bex-system}"
target_namespace="${BEX_OPENSANDBOX_NAMESPACE:-opensandbox-system}"
source_secret="${BEX_CP_SECRET:-bex-control-plane}"
target_secret="${BEX_OPENSANDBOX_AUTH_SECRET:-opensandbox-server-auth}"

if_absent=0
case "${1:-}" in
  "") ;;
  --if-absent) if_absent=1 ;;
  *) echo "usage: $0 [--if-absent]" >&2; exit 2 ;;
esac

for command in kubectl python3; do
  command -v "$command" >/dev/null || { echo "missing required command: $command" >&2; exit 1; }
done

kubectl get namespace "$target_namespace" >/dev/null
if [ "$if_absent" = 1 ] \
  && [ -n "$(kubectl -n "$target_namespace" get secret "$target_secret" --ignore-not-found -o name)" ]; then
  echo "kept $target_secret in namespace $target_namespace"
  exit 0
fi

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
token_file="$work/token"
lookup_file="$work/lookup"

kubectl -n "$source_namespace" get secret "$source_secret" \
  -o jsonpath='{.data.token}' | base64 --decode >"$token_file"

# Both values stay in files: neither reaches a command line or the output.
python3 -I "$(dirname -- "${BASH_SOURCE[0]}")/lib/opensandbox_lookup_token.py" "$token_file" >"$lookup_file"

kubectl -n "$target_namespace" create secret generic "$target_secret" \
  --from-file=lookup_token="$lookup_file" \
  --from-file=cp_token="$lookup_file" \
  --dry-run=client -o yaml | kubectl apply -f - >/dev/null

# The hand-applied pre-m35 Secret also carried one shared lifecycle api_key.
# Multi-tenant mode no longer consumes it; remove the dormant credential during
# convergence so rollback or configuration drift cannot silently restore the
# cluster-wide shared-auth path. The value is tested for presence but never
# printed.
if kubectl -n "$target_namespace" get secret "$target_secret" \
  -o jsonpath='{.data.api_key}' | grep -q .; then
  kubectl -n "$target_namespace" patch secret "$target_secret" --type=json \
    --patch='[{"op":"remove","path":"/data/api_key"}]' >/dev/null
fi

# The server reads the token once, in an init container, so new pods are needed
# only when the Secret changed. Stamp the Secret's version on the pod template:
# an unchanged stamp is a no-op and a changed one rolls the Deployment. The
# server is one Recreate replica, so a restart on every deploy took the sandbox
# API down each time for a credential that had not changed (w8/248). A stamp,
# unlike comparing versions around the apply, still converges when an earlier
# run changed the Secret and died before it restarted the server.
if kubectl -n "$target_namespace" get deployment/opensandbox-server >/dev/null 2>&1; then
  secret_version="$(kubectl -n "$target_namespace" get secret "$target_secret" \
    -o jsonpath='{.metadata.resourceVersion}')"
  [[ "$secret_version" =~ ^[0-9]+$ ]] \
    || { echo "could not read the version of $target_secret" >&2; exit 1; }
  kubectl -n "$target_namespace" patch deployment/opensandbox-server --type=merge \
    --patch "{\"spec\":{\"template\":{\"metadata\":{\"annotations\":{\"bex.co/cp-token-secret-version\":\"${secret_version}\"}}}}}" >/dev/null
fi

echo "installed $target_secret in namespace $target_namespace"

#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/wildcard-domains-use-their-own-dns01-zone.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# A tenant's _acme-challenge CNAME decides where cert-manager writes a wildcard
# custom domain's challenge TXT (docs/ADR005 § Wildcard domains), so the issuer
# holds a token of its own, scoped to a zone that hosts nothing else.
echo "==> wildcard custom domains issue over DNS-01 in a zone and with a token of their own (w4/m326)"
render="$(gitops_render argo-sources)"
issuer="$(yq -o=json -I=0 'select(.kind == "ClusterIssuer" and .metadata.name == "letsencrypt-dns01-delegated")' "$render")"
[ -n "$issuer" ] || { echo "FAIL: production renders no ClusterIssuer letsencrypt-dns01-delegated" >&2; fail=1; }
# One solver without a selector: any tenant's domain, never the onbex.co token.
want='{"server":"https://acme-v02.api.letsencrypt.org/directory","solvers":[{"dns01":{"cloudflare":{"apiTokenSecretRef":{"key":"api-token","name":"acme-delegation-dns-token"}},"cnameStrategy":"Follow"}}]}'
got="$(jq -cS '.spec.acme | {server, solvers}' <<<"${issuer:-null}")"
if [ "$got" != "$want" ]; then
  echo "FAIL: ClusterIssuer letsencrypt-dns01-delegated solves with '$got', want '$want'" >&2
  fail=1
fi

# The test points this at a broken copy.
workflow="${DEPLOY_WORKFLOW:-.github/workflows/deploy.yml}"
installer=scripts/ops/acme-delegation-token-secret.sh
steps="$(yq -N '.jobs.deploy.steps[] | select(.run == "*acme-delegation-token-secret.sh*") | .env.BEX_ACME_DELEGATION_DNS_TOKEN + "|" + .run' "$workflow")"
want="\${{ secrets.BEX_ACME_DELEGATION_DNS_TOKEN }}|bash $installer --validate-only
\${{ secrets.BEX_ACME_DELEGATION_DNS_TOKEN }}|bash $installer"
if [ "$steps" != "$want" ]; then
  echo "FAIL: deploy.yml must check the ACME delegation token before the write-back and install it after; its steps are: ${steps:-none}" >&2
  fail=1
fi
if [ "$(sed -e 's/#.*//' scripts/production-secrets.txt | awk '$1 == "BEX_ACME_DELEGATION_DNS_TOKEN" { print $2 }')" != production-deploy ]; then
  echo "FAIL: BEX_ACME_DELEGATION_DNS_TOKEN must be assigned to production-deploy alone in scripts/production-secrets.txt" >&2
  fail=1
fi
# The issuer alone spends the token.
stray="$(git grep -lF acme-delegation-dns-token -- deploy lego scripts .github \
  | grep -vxF -e deploy/gitops/charts/cert-manager-issuers/clusterissuers.yaml -e "$installer" \
    -e scripts/ops/dns01-token-secret.test.sh -e scripts/gitops-checks/wildcard-domains-use-their-own-dns01-zone.sh || true)"
if [ -n "$stray" ]; then
  echo "FAIL: cert-manager/acme-delegation-dns-token is referenced outside the wildcard issuer: $stray" >&2
  fail=1
fi

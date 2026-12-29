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

# The operator orders from that issuer, in the zone bex-api tells tenants to
# delegate to.
operator="$(gitops_render bex-operator-prod)"
# env_value DEPLOYMENT NAME: the value production's DEPLOYMENT gives NAME.
env_value() {
  yq -o=json -I=0 "select(.kind == \"Deployment\" and .metadata.name == \"$1\")" "$operator" \
    | jq -r --arg name "$2" '.spec.template.spec.containers[0].env[] | select(.name == $name) | .value'
}
settings="$(env_value bex-controller-manager BEX_WILDCARD_CLUSTER_ISSUER) $(env_value bex-api BEX_ACME_DELEGATION_ZONE)"
if [ "$settings" != "letsencrypt-dns01-delegated verify.bexdns.com" ]; then
  echo "FAIL: production's wildcard issuer and delegation zone are '$settings', want 'letsencrypt-dns01-delegated verify.bexdns.com'" >&2
  fail=1
fi
# The probe that pages when the zone or the token fails asks about that zone.
probe=scripts/ops/wildcard-delegation-liveness.sh
probed="$(sed -n 's/^ZONE=//p' "$probe")"
if [[ -z "$probed" || "$settings" != *".$probed" ]]; then
  echo "FAIL: $probe asks about '$probed', not the domain of production's delegation zone" >&2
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
# The issuer alone spends the token; the probe only asks Cloudflare whether it
# still works.
stray="$(git grep -lF acme-delegation-dns-token -- deploy lego scripts .github \
  | grep -vxF -e deploy/gitops/charts/cert-manager-issuers/clusterissuers.yaml -e "$installer" \
    -e "$probe" -e scripts/ops/wildcard-delegation-liveness.test.sh \
    -e scripts/ops/dns01-token-secret.test.sh -e scripts/gitops-checks/wildcard-domains-use-their-own-dns01-zone.sh || true)"
if [ -n "$stray" ]; then
  echo "FAIL: cert-manager/acme-delegation-dns-token is referenced outside the wildcard issuer: $stray" >&2
  fail=1
fi

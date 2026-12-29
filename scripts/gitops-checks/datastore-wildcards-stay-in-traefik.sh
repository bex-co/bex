#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/datastore-wildcards-stay-in-traefik.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# *.db.bex.co and *.kv.bex.co are issued once, in traefik, with the onbex.co
# token through a CNAME (docs/ADR009 § Publicly trusted server certificates).
echo "==> datastore wildcards are issued in traefik and stay there (w4/m357)"
render="$(gitops_render argo-sources)"
want='{"namespace":"traefik","server":"https://acme-v02.api.letsencrypt.org/directory","solvers":[{"dns01":{"cloudflare":{"apiTokenSecretRef":{"key":"api-token","name":"cloudflare-dns-token"}},"cnameStrategy":"Follow"},"selector":{"dnsZones":["db.bex.co","kv.bex.co"]}}]}'
got="$(yq -o=json -I=0 'select(.kind == "Issuer" and .metadata.name == "datastore-dns01")' "$render" \
  | jq -cS '{namespace: .metadata.namespace, server: .spec.acme.server, solvers: .spec.acme.solvers}')"
if [ "$got" != "$want" ]; then
  echo "FAIL: Issuer traefik/datastore-dns01 is '${got:-missing}', want '$want'" >&2
  fail=1
fi
want='traefik/db-wildcard|db-wildcard-tls|*.db.bex.co|Always
traefik/kv-wildcard|kv-wildcard-tls|*.kv.bex.co|Always'
got="$(yq -o=json -I=0 'select(.kind == "Certificate" and .spec.issuerRef.name == "datastore-dns01")' "$render" \
  | jq -r '"\(.metadata.namespace)/\(.metadata.name)|\(.spec.secretName)|\(.spec.dnsNames | join(","))|\(.spec.privateKey.rotationPolicy)"' | sort)"
if [ "$got" != "$want" ]; then
  echo "FAIL: the Certificates datastore-dns01 issues are '$got', want '$want'" >&2
  fail=1
fi

# Either setting puts a key that is good for every customer's datastore host
# beside each public datastore. Whether a tenant can read it there is not
# settled (docs/ADR092 D3), so turning one on is the user's decision: record it
# in ADR009, then have this check hold the setting and its RBAC instead.
set_in="$(yq -N 'select(.kind == "Deployment") | .spec.template.spec.containers[].env[] | select(.name == "BEX_DB_WILDCARD_TLS_SECRET" or .name == "BEX_KV_WILDCARD_TLS_SECRET") | .name' \
  "$(gitops_render bex-operator-prod)")"
if [ -n "$set_in" ]; then
  echo "FAIL: production copies a datastore wildcard into tenant namespaces: $set_in" >&2
  fail=1
fi

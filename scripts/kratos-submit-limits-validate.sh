#!/usr/bin/env bash
# Kratos's self-service submits are budgeted per client at the edge (w7/m1091,
# docs/ADR012-auth.md §8h) — pure client-side, no cluster. The chart
# deploy/gitops/charts/kratos-submit-limits must:
#
#   1. route exactly the four submits, POST /self-service/{login,registration,
#      recovery,verification} on Kratos's public host, through the CORS
#      headers and that flow's own RateLimit, to Kratos's public Service, on
#      both entrypoints (websecure on Kratos's certificate, and web, which
#      Kratos's own Ingress also serves), with the same routes on each;
#   2. key every RateLimit on True-Client-IP alone, which the entrypoints'
#      bex-client-ip-headers sanitizer sets to the real client (never
#      X-Forwarded-For, whose entries a caller writes), with a positive
#      budget, delivered a sync wave ahead of the routes;
#   3. send the CORS origins Kratos itself allows, so the dashboard can read
#      the edge's 429;
#   4. be delivered by the kratos Application.
#
# A budget on any other route, a forged-header key, a missing entrypoint or a
# route left unbudgeted is silent until someone guesses a password or bombs
# an inbox, so each fails here. Called by scripts/gitops-validate.sh;
# scripts/kratos-submit-limits-validate.test.sh drives it against mutated
# copies via CHART_DIR / KRATOS_VALUES / TRAEFIK_VALUES / KRATOS_APP.
# Requires: kubectl (kustomize), yq v4.
set -euo pipefail
cd "$(dirname "$0")/.."

CHART_DIR="${CHART_DIR:-deploy/gitops/charts/kratos-submit-limits}"
KRATOS_VALUES="${KRATOS_VALUES:-deploy/gitops/base/values/kratos.values.yaml}"
TRAEFIK_VALUES="${TRAEFIK_VALUES:-deploy/gitops/base/values/traefik.values.yaml}"
KRATOS_APP="${KRATOS_APP:-deploy/gitops/base/kratos.yaml}"
FLOWS=(login registration recovery verification)

fail=0
bad() {
  echo "FAIL: $*" >&2
  fail=1
}

render="$(kubectl kustomize "$CHART_DIR")"
host="$(yq -N '.ingress.public.hosts[0].host' "$KRATOS_VALUES")"
cert="$(yq -N '.ingress.public.tls[0].secretName' "$KRATOS_VALUES")"

# --- 1. the routes ----------------------------------------------------------
want_routes=""
for flow in "${FLOWS[@]}"; do
  want_routes+="Host(\`$host\`) && Method(\`POST\`) && Path(\`/self-service/$flow\`)|kratos-submit-cors,kratos-$flow-submits|kratos-public:http"$'\n'
done
want_routes="${want_routes%$'\n'}"

# One rendered object, by kind and name, as its own document.
object() { yq "select(.kind == \"$1\" and .metadata.name == \"$2\")" <<<"$render"; }

routes_of() {
  object IngressRoute "$1" | yq -N '.spec.routes[] |
    .match + "|" + ([.middlewares[].name] | join(",")) + "|" + ([.services[] | .name + ":" + (.port | tostring)] | join(","))'
}

ingressroutes="$(yq -N 'select(.kind == "IngressRoute") | .metadata.name + "|" + (.spec.entryPoints | join(",")) + "|" + (.spec.tls.secretName // "no-tls")' <<<"$render" | sort)"
want_ingressroutes="kratos-submits-http|web|no-tls"$'\n'"kratos-submits|websecure|$cert"
[ "$ingressroutes" = "$want_ingressroutes" ] \
  || bad "the submit IngressRoutes are '$(tr '\n' ' ' <<<"$ingressroutes")' (want '$(tr '\n' ' ' <<<"$want_ingressroutes")': websecure on Kratos's certificate and web, which Kratos's own Ingress also serves)"

for route in kratos-submits kratos-submits-http; do
  got="$(routes_of "$route")"
  [ "$got" = "$want_routes" ] \
    || bad "$route routes are:"$'\n'"$got"$'\n'"want exactly the four submits, each through the CORS headers and its own budget to Kratos:"$'\n'"$want_routes"
done

# --- 2. the budgets ---------------------------------------------------------
limiters="$(yq -N 'select(.kind == "Middleware" and .spec.rateLimit != null) | .metadata.name' <<<"$render" | sort)"
want_limiters="$(printf 'kratos-%s-submits\n' "${FLOWS[@]}" | sort)"
[ "$limiters" = "$want_limiters" ] \
  || bad "the chart's RateLimit Middlewares are '$(tr '\n' ' ' <<<"$limiters")' (want one per submit: $(tr '\n' ' ' <<<"$want_limiters"))"

for flow in "${FLOWS[@]}"; do
  name="kratos-$flow-submits"
  middleware="$(object Middleware "$name")"
  shape="$(yq -N '[(.spec | keys | join(",")),
     (.spec.rateLimit.sourceCriterion | to_entries | map(.key + "=" + (.value | tostring)) | join(",")),
     .metadata.annotations."argocd.argoproj.io/sync-wave"] | join("|")' <<<"$middleware")"
  [ "$shape" = "rateLimit|requestHeaderName=True-Client-IP|-1" ] \
    || bad "$name is '$shape' (want a rateLimit keyed on True-Client-IP alone, at sync wave -1)"
  budget="$(yq -N '.spec.rateLimit | [(.average // 0), (.burst // 0), (.period // "")] | join("|")' <<<"$middleware")"
  IFS='|' read -r average burst period <<<"$budget"
  if ! [[ "$average" =~ ^[1-9][0-9]*$ && "$burst" =~ ^[1-9][0-9]*$ && "$period" =~ ^[1-9][0-9]*[smh]$ ]]; then
    bad "$name budget is average=$average burst=$burst period=$period (want positive whole numbers and a period such as 1m)"
  fi
done

for entrypoint in web websecure; do
  yq -N ".ports.$entrypoint.http.middlewares[]" "$TRAEFIK_VALUES" | grep -qx 'traefik-bex-client-ip-headers@kubernetescrd' \
    || bad "the $entrypoint entrypoint no longer runs traefik-bex-client-ip-headers, so True-Client-IP would be whatever the caller sent"
done

# --- 3. CORS on the edge's 429 ----------------------------------------------
cors="$(object Middleware kratos-submit-cors | yq -N '[((.spec.headers.accessControlAllowOriginList // []) | join(",")),
   (.spec.headers.accessControlAllowCredentials // false), .metadata.annotations."argocd.argoproj.io/sync-wave"] | join("|")')"
want_cors="$(yq -N '.kratos.config.serve.public.cors.allowed_origins | join(",")' "$KRATOS_VALUES")|$(yq -N '.kratos.config.serve.public.cors.allow_credentials' "$KRATOS_VALUES")|-1"
[ "$cors" = "$want_cors" ] \
  || bad "kratos-submit-cors is '$cors' (want Kratos's own CORS, '$want_cors', at sync wave -1)"

# --- 4. delivery ------------------------------------------------------------
yq -N '.spec.sources[].path // ""' "$KRATOS_APP" | grep -qx "$CHART_DIR" \
  || bad "the kratos Application ($KRATOS_APP) does not deliver $CHART_DIR"

if [ "$fail" -eq 0 ]; then
  for flow in "${FLOWS[@]}"; do
    object Middleware "kratos-$flow-submits" | yq -N ".spec.rateLimit |
      \"  $flow: \" + (.burst | tostring) + \" at once, then \" + (.average | tostring) + \" per \" + .period"
  done
fi
exit "$fail"

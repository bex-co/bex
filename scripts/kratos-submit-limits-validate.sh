#!/usr/bin/env bash
# Kratos's self-service submits are budgeted per client at the edge (w7/m1091,
# docs/ADR012-auth.md §8h) — pure client-side, no cluster. The chart
# deploy/gitops/charts/kratos-submit-limits must:
#
#   1. route exactly the four submits, POST /self-service/{login,registration,
#      recovery,verification} on Kratos's public host and under /kratos/ on
#      the dashboard's host, each flow's two in one rule (one router, so one
#      bucket per client), through the CORS headers, the middleware that names
#      the client, that flow's own RateLimit and the prefix's stripPrefix, to
#      Kratos's public Service, on websecure with Kratos's certificate; and answer the same four on web,
#      which Kratos's own Ingress also serves, with the stock redirectScheme's
#      307 to https and noop@internal, never Kratos (w7/107: a budgeted web
#      route would be a second budget per client, and no web route would let
#      the submits reach Kratos unbudgeted);
#   2. key every RateLimit on the client-identity plugin's submitKeyHeader
#      alone, which its submitRateLimitKey mode (kratos-submit-key) writes on
#      those routes from True-Client-IP, an IPv6 client as its /64, and which
#      the entrypoints' bex-client-ip-headers sanitizer, that sets
#      True-Client-IP to the real client, drops from a caller (never
#      X-Forwarded-For, whose entries a caller writes), with a positive
#      budget, both delivered a sync wave ahead of the routes;
#   3. send the CORS origins Kratos itself allows, so the dashboard can read
#      the edge's 429;
#   4. be delivered by the kratos Application;
#   5. refuse /sessions/token-exchange, in every spelling of the path, on both
#      entrypoints: bex signs in through browser flows and Hydra, so the
#      public host does not serve where Kratos's native flows end; and under
#      /kratos/ on the dashboard's host;
#   6. serve Kratos's public API on the dashboard's host under /kratos/, on
#      websecure alone (on web that host's paths reach the dashboard, never
#      Kratos), stripping the prefix, with no route of the chart setting a
#      priority, so each submit and refusal rule, being longer, wins over it;
#   7. refuse, on both entrypoints and before Kratos, every POST under
#      /self-service/ (under /kratos/self-service/ on the dashboard's host)
#      whose Origin is present and is not the dashboard's own origin, with a
#      rule longer than every other route of the chart, and admit every
#      origin Kratos's CORS admits;
#   8. refuse, on each host and entrypoint that reaches Kratos and before it,
#      every GET of /self-service/verification whose query names an email, so
#      that POST, which 1 budgets, is the one way to ask for a verification
#      mail, and refuse no other GET there: the link Kratos mails is one;
#   9. answer a provider's callback on Kratos's public host, where Kratos's
#      base_redirect_uri sends every provider, on both entrypoints, with a
#      redirect to the same path and query under /kratos/ on the dashboard's
#      host, which is Kratos's base_url and where the flow's cookies are, and
#      never forward it to Kratos there.
#
# A budget on any other route, a forged-header key, a missing entrypoint, a
# web route that forwards to Kratos or a route left unbudgeted is silent
# until someone guesses a password or bombs an inbox, and so is a refusal that
# is gone, so each fails here.
# Called by scripts/gitops-validate.sh;
# scripts/kratos-submit-limits-validate.test.sh drives it against mutated
# copies via CHART_DIR / KRATOS_VALUES / TRAEFIK_VALUES / KRATOS_APP /
# DASHBOARD_INGRESS / CLIENT_IP_PLUGIN.
# Requires: kubectl (kustomize), yq v4.
set -euo pipefail
cd "$(dirname "$0")/.."

CHART_DIR="${CHART_DIR:-deploy/gitops/charts/kratos-submit-limits}"
KRATOS_VALUES="${KRATOS_VALUES:-deploy/gitops/base/values/kratos.values.yaml}"
TRAEFIK_VALUES="${TRAEFIK_VALUES:-deploy/gitops/base/values/traefik.values.yaml}"
KRATOS_APP="${KRATOS_APP:-deploy/gitops/base/kratos.yaml}"
DASHBOARD_INGRESS="${DASHBOARD_INGRESS:-dashboard/deploy/ingress.yaml}"
CLIENT_IP_PLUGIN="${CLIENT_IP_PLUGIN:-deploy/gitops/charts/traefik-plugins/clientipheaders/clientipheaders.go}"
FLOWS=(login registration recovery verification)
# Where the dashboard's host serves Kratos's public API (the dashboard's dev
# proxy, dashboard/server/dev-proxy.ts, uses the same prefix).
PREFIX=/kratos

fail=0
bad() {
  echo "FAIL: $*" >&2
  fail=1
}

render="$(kubectl kustomize "$CHART_DIR")"
host="$(yq -N '.ingress.public.hosts[0].host' "$KRATOS_VALUES")"
cert="$(yq -N '.ingress.public.tls[0].secretName' "$KRATOS_VALUES")"
dashboard="$(yq -N 'select(.metadata.name == "dashboard") | .spec.rules[0].host' "$DASHBOARD_INGRESS")"

# --- 1. the routes ----------------------------------------------------------
want_routes="" want_http_routes=""
for flow in "${FLOWS[@]}"; do
  match="(Host(\`$host\`) && Path(\`/self-service/$flow\`) || Host(\`$dashboard\`) && Path(\`$PREFIX/self-service/$flow\`)) && Method(\`POST\`)"
  want_routes+="$match|kratos-submit-cors,kratos-submit-key,kratos-$flow-submits,kratos-dashboard-prefix|kratos-public:http"$'\n'
  match="Host(\`$host\`) && Method(\`POST\`) && Path(\`/self-service/$flow\`)"
  want_http_routes+="$match|kratos-submit-https|noop@internal:TraefikService"$'\n'
done
want_routes="${want_routes%$'\n'}"
want_http_routes="${want_http_routes%$'\n'}"

# One rendered object, by kind and name, as its own document.
object() { yq "select(.kind == \"$1\" and .metadata.name == \"$2\")" <<<"$render"; }

routes_of() {
  object IngressRoute "$1" | yq -N '.spec.routes[] |
    .match + "|" + ([.middlewares[].name] | join(",")) + "|" + ([.services[] | .name + ":" + ((.port // .kind) | tostring)] | join(","))'
}

# has() before any read of .spec.tls: yq creates a key a path reads. No `if`:
# the yq gitops.yml pins (4.44.6) cannot parse one, though a newer yq does.
ingressroutes="$(yq -N 'select(.kind == "IngressRoute") | .metadata.name + "|" + (.spec.entryPoints | join(",")) + "|tls=" + (.spec | has("tls") | tostring) + "|" + (.spec.tls.secretName // "")' <<<"$render" | sort)"
want_ingressroutes="kratos-cross-origin-submits-http|web|tls=false|"$'\n'"kratos-cross-origin-submits|websecure|tls=true|$cert"$'\n'"kratos-dashboard|websecure|tls=true|"$'\n'"kratos-get-submits-http|web|tls=false|"$'\n'"kratos-get-submits|websecure|tls=true|$cert"$'\n'"kratos-oidc-callback-http|web|tls=false|"$'\n'"kratos-oidc-callback|websecure|tls=true|$cert"$'\n'"kratos-submits-http|web|tls=false|"$'\n'"kratos-submits|websecure|tls=true|$cert"$'\n'"kratos-token-exchange-http|web|tls=false|"$'\n'"kratos-token-exchange|websecure|tls=true|$cert"
[ "$ingressroutes" = "$want_ingressroutes" ] \
  || bad "the chart's IngressRoutes are '$(tr '\n' ' ' <<<"$ingressroutes")' (want '$(tr '\n' ' ' <<<"$want_ingressroutes")': websecure on Kratos's certificate and web, which Kratos's own Ingress also serves; the dashboard's host on websecure alone, on its own certificate by SNI)"

got="$(routes_of kratos-submits)"
[ "$got" = "$want_routes" ] \
  || bad "kratos-submits routes are:"$'\n'"$got"$'\n'"want exactly the four submits, each through the CORS headers, its client's key and its own budget to Kratos:"$'\n'"$want_routes"
got="$(routes_of kratos-submits-http)"
[ "$got" = "$want_http_routes" ] \
  || bad "kratos-submits-http routes are:"$'\n'"$got"$'\n'"want exactly the four submits, each redirected to https and never forwarded to Kratos:"$'\n'"$want_http_routes"

redirect="$(object Middleware kratos-submit-https | yq -N '[((.spec // {}) | keys | join(",")),
   ((.spec.redirectScheme // {}) | to_entries | map(.key + "=" + (.value | tostring)) | sort | join(",")),
   .metadata.annotations."argocd.argoproj.io/sync-wave"] | join("|")')"
[ "$redirect" = "redirectScheme|permanent=false,scheme=https|-1" ] \
  || bad "kratos-submit-https is '$redirect' (want a redirectScheme to https alone, permanent: false so a POST gets 307 and keeps its body, at sync wave -1)"

# --- 2. the budgets ---------------------------------------------------------
limiters="$(yq -N 'select(.kind == "Middleware" and .spec.rateLimit != null) | .metadata.name' <<<"$render" | sort)"
want_limiters="$(printf 'kratos-%s-submits\n' "${FLOWS[@]}" | sort)"
[ "$limiters" = "$want_limiters" ] \
  || bad "the chart's RateLimit Middlewares are '$(tr '\n' ' ' <<<"$limiters")' (want one per submit: $(tr '\n' ' ' <<<"$want_limiters"))"

# The header the plugin writes the client to, and drops a caller's of.
key="$(sed -n 's/^const submitKeyHeader = "\(.*\)"$/\1/p' "$CLIENT_IP_PLUGIN")"
[ -n "$key" ] && grep -q "^var alwaysStripped = .*\"$(tr '[:upper:]' '[:lower:]' <<<"$key")\": true" "$CLIENT_IP_PLUGIN" \
  || bad "the client-identity plugin's submitKeyHeader is '$key' (want a header its alwaysStripped lists, so that no caller names its own client)"
namer="$(object Middleware kratos-submit-key | yq -N -o=json -I=0 '[.spec, .metadata.annotations."argocd.argoproj.io/sync-wave"]')"
[ "$namer" = '[{"plugin":{"bexClientIPHeaders":{"submitRateLimitKey":true}}},"-1"]' ] \
  || bad "kratos-submit-key is '$namer' (want the client-identity plugin in its submitRateLimitKey mode alone, at sync wave -1)"
for flow in "${FLOWS[@]}"; do
  name="kratos-$flow-submits"
  middleware="$(object Middleware "$name")"
  shape="$(yq -N '[(.spec | keys | join(",")),
     (.spec.rateLimit.sourceCriterion | to_entries | map(.key + "=" + (.value | tostring)) | join(",")),
     .metadata.annotations."argocd.argoproj.io/sync-wave"] | join("|")' <<<"$middleware")"
  [ "$shape" = "rateLimit|requestHeaderName=$key|-1" ] \
    || bad "$name is '$shape' (want a rateLimit keyed on $key alone, at sync wave -1)"
  budget="$(yq -N '.spec.rateLimit | [(.average // 0), (.burst // 0), (.period // "")] | join("|")' <<<"$middleware")"
  IFS='|' read -r average burst period <<<"$budget"
  if ! [[ "$average" =~ ^[1-9][0-9]*$ && "$burst" =~ ^[1-9][0-9]*$ && "$period" =~ ^[1-9][0-9]*[smh]$ ]]; then
    bad "$name budget is average=$average burst=$burst period=$period (want positive whole numbers and a period such as 1m)"
  fi
done

for entrypoint in web websecure; do
  middlewares="$(yq -N ".ports.$entrypoint.http.middlewares[]" "$TRAEFIK_VALUES")"
  grep -qx 'traefik-bex-client-ip-headers@kubernetescrd' <<<"$middlewares" \
    || bad "the $entrypoint entrypoint no longer runs traefik-bex-client-ip-headers, so True-Client-IP would be whatever the caller sent"
done

# --- 3. CORS on the edge's 429 ----------------------------------------------
cors="$(object Middleware kratos-submit-cors | yq -N '[((.spec.headers.accessControlAllowOriginList // []) | join(",")),
   (.spec.headers.accessControlAllowCredentials // false), .metadata.annotations."argocd.argoproj.io/sync-wave"] | join("|")')"
want_cors="$(yq -N '.kratos.config.serve.public.cors.allowed_origins | join(",")' "$KRATOS_VALUES")|$(yq -N '.kratos.config.serve.public.cors.allow_credentials' "$KRATOS_VALUES")|-1"
[ "$cors" = "$want_cors" ] \
  || bad "kratos-submit-cors is '$cors' (want Kratos's own CORS, '$want_cors', at sync wave -1)"

# --- 4. delivery ------------------------------------------------------------
kratos_paths="$(yq -N '.spec.sources[].path // ""' "$KRATOS_APP")"
grep -qx "$CHART_DIR" <<<"$kratos_paths" \
  || bad "the kratos Application ($KRATOS_APP) does not deliver $CHART_DIR"

# --- 5. the path the public host does not serve -----------------------------
want_exchange="Host(\`$host\`) && PathRegexp(\`(?i)^(/|%2f)+sessions(/|%2f)+token-exchange\`)|kratos-refused|noop@internal:TraefikService"
want_dashboard_exchange="Host(\`$dashboard\`) && PathRegexp(\`(?i)^(/|%2f)+${PREFIX#/}(/|%2f)+sessions(/|%2f)+token-exchange\`)|kratos-refused|noop@internal:TraefikService"
for route in kratos-token-exchange kratos-token-exchange-http; do
  want="$want_exchange"
  [ "$route" = kratos-token-exchange ] && want+=$'\n'"$want_dashboard_exchange"
  got="$(routes_of "$route")"
  [ "$got" = "$want" ] \
    || bad "$route routes are:"$'\n'"$got"$'\n'"want every method and every spelling of /sessions/token-exchange refused, and never forwarded to Kratos:"$'\n'"$want"
done
refused="$(object Middleware kratos-refused | yq -N '[((.spec // {}) | keys | join(",")),
   ((.spec.ipAllowList // {}) | keys | join(",")), ((.spec.ipAllowList.sourceRange // []) | join(",")),
   .metadata.annotations."argocd.argoproj.io/sync-wave"] | join("|")')"
[ "$refused" = "ipAllowList|sourceRange|127.0.0.1/32|-1" ] \
  || bad "kratos-refused is '$refused' (want an ipAllowList of 127.0.0.1/32 alone, which no edge client connects from, at sync wave -1)"

# --- 6. Kratos on the dashboard's host --------------------------------------
want_dashboard="Host(\`$dashboard\`) && PathPrefix(\`$PREFIX/\`)|kratos-dashboard-prefix|kratos-public:http"
got="$(routes_of kratos-dashboard)"
[ "$got" = "$want_dashboard" ] \
  || bad "kratos-dashboard routes are:"$'\n'"$got"$'\n'"want Kratos's public API under $PREFIX/ on the dashboard's host, the prefix stripped:"$'\n'"$want_dashboard"
strip="$(object Middleware kratos-dashboard-prefix | yq -N '[((.spec // {}) | keys | join(",")),
   ((.spec.stripPrefix // {}) | keys | join(",")), ((.spec.stripPrefix.prefixes // []) | join(",")),
   .metadata.annotations."argocd.argoproj.io/sync-wave"] | join("|")')"
[ "$strip" = "stripPrefix|prefixes|$PREFIX|-1" ] \
  || bad "kratos-dashboard-prefix is '$strip' (want a stripPrefix of $PREFIX alone, at sync wave -1)"
# The submits and the refusal outrank kratos-dashboard by their longer rules,
# Traefik's default priority; a priority set on any route could reverse that.
prioritized="$(yq -N 'select(.kind == "IngressRoute") | select([.spec.routes[] | select(has("priority"))] | length > 0) | .metadata.name' <<<"$render")"
[ -z "$prioritized" ] \
  || bad "routes of $(tr '\n' ' ' <<<"$prioritized")set a priority (want none, so each submit and refusal rule outranks kratos-dashboard's shorter one)"

# --- 7. a submit from another origin ---------------------------------------
# The dashboard's own origin; a browser names it in Origin on every submit,
# cross-origin to Kratos's host or same-origin under the prefix.
origin="https://$dashboard"
foreign="Method(\`POST\`) && HeaderRegexp(\`Origin\`, \`.*\`) && !Header(\`Origin\`, \`$origin\`)"
host_submits="Host(\`$host\`) && PathRegexp(\`(?i)^(/|%2f)+self-service(/|%2f)\`)"
dashboard_submits="Host(\`$dashboard\`) && PathRegexp(\`(?i)^(/|%2f)+${PREFIX#/}(/|%2f)+self-service(/|%2f)\`)"
for route in kratos-cross-origin-submits kratos-cross-origin-submits-http; do
  if [ "$route" = kratos-cross-origin-submits ]; then
    match="($host_submits || $dashboard_submits) && $foreign"
  else
    match="$host_submits && $foreign"
  fi
  want="$match|kratos-refused|noop@internal:TraefikService"
  got="$(routes_of "$route")"
  [ "$got" = "$want" ] \
    || bad "$route routes are:"$'\n'"$got"$'\n'"want every self-service POST that names an origin other than $origin refused, and never forwarded to Kratos:"$'\n'"$want"
done
# It must outrank the submits' budgets and kratos-dashboard by default
# priority, which is a rule's length; no route sets one (6).
for entrypoint in websecure web; do
  # Not contains(): yq's matches a substring, and "websecure" holds "web".
  on_entrypoint="select(.kind == \"IngressRoute\" and ([.spec.entryPoints[] | select(. == \"$entrypoint\")] | length > 0))"
  refusal="$(yq -N "$on_entrypoint | select(.metadata.name | test(\"^kratos-cross-origin-submits\")) | .spec.routes[].match | length" <<<"$render" | sort -n | sed -n 1p)"
  other="$(yq -N "$on_entrypoint | select(.metadata.name | test(\"^kratos-cross-origin-submits\") | not) | .spec.routes[].match | length" <<<"$render" | sort -rn | sed -n 1p)"
  [ "${refusal:-0}" -gt "${other:-0}" ] \
    || bad "on $entrypoint the refusal of a submit from another origin is ${refusal:-0} characters and another route of the chart ${other:-0}: want the refusal longest, so it takes the submit first"
done
# An origin Kratos's CORS admits would have its submits refused here.
cors_origins="$(yq -N '.kratos.config.serve.public.cors.allowed_origins // [] | .[]' "$KRATOS_VALUES")"
while IFS= read -r allowed; do
  [ -z "$allowed" ] || [ "$allowed" = "$origin" ] \
    || bad "Kratos's CORS admits $allowed, but the edge refuses every self-service submit whose Origin is not $origin"
done <<<"$cors_origins"

# --- 8. a verification mail is asked for with POST ---------------------------
by_get="Method(\`GET\`) && QueryRegexp(\`email\`, \`.*\`)"
verification="Host(\`$host\`) && Path(\`/self-service/verification\`)"
for route in kratos-get-submits kratos-get-submits-http; do
  match="$verification && $by_get"
  [ "$route" = kratos-get-submits-http ] \
    || match="($verification || Host(\`$dashboard\`) && Path(\`$PREFIX/self-service/verification\`)) && $by_get"
  want="$match|kratos-refused|noop@internal:TraefikService"
  got="$(routes_of "$route")"
  [ "$got" = "$want" ] \
    || bad "$route routes are:"$'\n'"$got"$'\n'"want every GET of a verification that names an email refused, never forwarded to Kratos, and the link Kratos mails, which names none, let through:"$'\n'"$want"
done

# --- 9. a provider's callback -----------------------------------------------
callback=/self-service/methods/oidc/callback/
want_callback="Host(\`$host\`) && PathPrefix(\`$callback\`)|kratos-oidc-callback-redirect|noop@internal:TraefikService"
for route in kratos-oidc-callback kratos-oidc-callback-http; do
  got="$(routes_of "$route")"
  [ "$got" = "$want_callback" ] \
    || bad "$route routes are:"$'\n'"$got"$'\n'"want every provider's callback on $host redirected, and never forwarded to Kratos there:"$'\n'"$want_callback"
done
redirect="$(object Middleware kratos-oidc-callback-redirect | yq -N '[((.spec // {}) | keys | join(",")),
   .spec.redirectRegex.regex, .spec.redirectRegex.replacement, (.spec.redirectRegex.permanent | tostring),
   .metadata.annotations."argocd.argoproj.io/sync-wave"] | join("|")')"
want_redirect="redirectRegex|^https?://${host//./\\.}(:[0-9]+)?$callback(.*)|https://$dashboard$PREFIX$callback\${2}|false|-1"
[ "$redirect" = "$want_redirect" ] \
  || bad "kratos-oidc-callback-redirect is '$redirect' (want '$want_redirect': the callback's path and query under $PREFIX on the dashboard's host, over https, as a redirect no browser keeps, at sync wave -1)"
# Kratos sends each provider to the callback on its public host, the one the
# providers' consoles register, and writes every other URL under the prefix on
# the dashboard's host, where the redirect ends.
redirect_base="$(yq -N '.kratos.config.selfservice.methods.oidc.config.base_redirect_uri // ""' "$KRATOS_VALUES")"
[ "$redirect_base" = "https://$host/" ] \
  || bad "Kratos's base_redirect_uri is '$redirect_base' (want https://$host/, the callback every provider registers, which the edge redirects)"
base_url="$(yq -N '.kratos.config.serve.public.base_url // ""' "$KRATOS_VALUES")"
[ "$base_url" = "https://$dashboard$PREFIX/" ] \
  || bad "Kratos's base_url is '$base_url' (want https://$dashboard$PREFIX/, where the callback's redirect ends and the browser reaches Kratos)"

if [ "$fail" -eq 0 ]; then
  echo "  /sessions/token-exchange: refused"
  echo "  a self-service submit from an origin other than $origin: refused"
  echo "  a verification mail asked for with GET: refused"
  echo "  $dashboard$PREFIX/: Kratos's public API"
  echo "  $host$callback*: redirected to $dashboard$PREFIX$callback*"
  for flow in "${FLOWS[@]}"; do
    object Middleware "kratos-$flow-submits" | yq -N ".spec.rateLimit |
      \"  $flow: \" + (.burst | tostring) + \" at once, then \" + (.average | tostring) + \" per \" + .period"
  done
fi
exit "$fail"

#!/usr/bin/env bash
# Self-test for scripts/kratos-submit-limits-validate.sh (w7/m1091). Every
# shape it refuses is silent in production until someone guesses passwords or
# fills an inbox: a submit routed around its budget, a budget keyed on a
# header the caller writes, an entrypoint left unbudgeted, a web route that
# forwards to Kratos (w7/107), a 429 the browser cannot read, the path the
# public host does not serve answered again, a self-service submit from
# another origin forwarded to Kratos, or a verification mail asked for with GET.
#
# Method: copy the chart and the values it is checked against into a fixture,
# point the validator at them with CHART_DIR / KRATOS_VALUES / TRAEFIK_VALUES /
# KRATOS_APP / DASHBOARD_INGRESS / CLIENT_IP_PLUGIN, mutate one fact per case,
# and assert the exit code and the message.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "$here/.." && pwd)"
SCRIPT="$here/kratos-submit-limits-validate.sh"
CHART="deploy/gitops/charts/kratos-submit-limits"
flows=(login registration recovery verification) # the order of kratos-submits' routes

fails=0
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

# fixture <name> — a fresh copy of every input; echoes the fixture dir.
fixture() {
  local dir="$tmp/$1"
  mkdir -p "$dir/chart"
  cp "$root/$CHART"/*.yaml "$dir/chart/"
  cp "$root/deploy/gitops/base/values/kratos.values.yaml" "$dir/kratos.values.yaml"
  cp "$root/deploy/gitops/base/values/traefik.values.yaml" "$dir/traefik.values.yaml"
  cp "$root/dashboard/deploy/ingress.yaml" "$dir/dashboard-ingress.yaml"
  cp "$root/deploy/gitops/charts/traefik-plugins/clientipheaders/clientipheaders.go" "$dir/clientipheaders.go"
  yq ".spec.sources[2].path = \"$dir/chart\"" "$root/deploy/gitops/base/kratos.yaml" >"$dir/kratos.yaml"
  echo "$dir"
}

# edit <dir> <file> <yq expression> — one in-place mutation of a fixture file.
edit() { yq -i "$3" "$1/$2"; }

# assert <label> <want-rc> <fixture-dir> [expected-stderr-substring]
assert() {
  local label="$1" want="$2" dir="$3" needle="${4:-}" err got
  set +e
  err="$(CHART_DIR="$dir/chart" KRATOS_VALUES="$dir/kratos.values.yaml" \
    TRAEFIK_VALUES="$dir/traefik.values.yaml" KRATOS_APP="$dir/kratos.yaml" \
    DASHBOARD_INGRESS="$dir/dashboard-ingress.yaml" CLIENT_IP_PLUGIN="$dir/clientipheaders.go" bash "$SCRIPT" 2>&1 >/dev/null)"
  got=$?
  set -e
  if [ "$got" -ne "$want" ]; then
    echo "FAIL: $label — exit $got, want $want" >&2
    printf '%s\n' "$err" | sed 's/^/    /' >&2
    fails=$((fails + 1))
    return
  fi
  if [ -n "$needle" ] && ! grep -qF -- "$needle" <<<"$err"; then
    echo "FAIL: $label — stderr did not name '$needle'" >&2
    printf '%s\n' "$err" | sed 's/^/    /' >&2
    fails=$((fails + 1))
    return
  fi
  echo "ok: $label (exit $got)"
}

# ── GREEN: the canonical chart ───────────────────────────────────────────────
assert "canonical chart passes" 0 "$(fixture green)"

# ── RED: routes ──────────────────────────────────────────────────────────────
for route in kratos-submits kratos-submits-http; do
  sel="select(.metadata.name == \"$route\")"

  # A submit left out: on websecure it is unbudgeted, on web it falls through
  # to Kratos's own Ingress unbudgeted.
  d="$(fixture "$route-dropped")"
  edit "$d" chart/ingressroute.yaml "($sel | .spec.routes) |= .[:3]"
  assert "$route without the verification submit" 1 "$d" "$route routes are"

  # Every method, not only POST: page loads and the flow read-back would be
  # throttled, or redirected.
  d="$(fixture "$route-any-method")"
  edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[0].match) |= sub(\" && Method[(]\`POST\`[)]\"; \"\")"
  assert "$route login on every method" 1 "$d" "$route routes are"

  # A prefix: the browser-flow creation and flow reads would count.
  d="$(fixture "$route-prefix")"
  edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[0].match) |= sub(\"Path\"; \"PathPrefix\")"
  assert "$route login as a prefix" 1 "$d" "$route routes are"

  # Another host: Kratos's own Ingress keeps the submits, unbudgeted.
  d="$(fixture "$route-host")"
  edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[1].match) |= sub(\"auth.bex.co\"; \"auth.example.com\")"
  assert "$route registration on another host" 1 "$d" "$route routes are"
done

sel='select(.metadata.name == "kratos-submits")'

# The dashboard's host left out of a submit's rule: its submits under /kratos/
# take kratos-dashboard's route to Kratos unbudgeted.
d="$(fixture dashboard-unbudgeted)"
edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[0].match) = \"Host(\`auth.bex.co\`) && Method(\`POST\`) && Path(\`/self-service/login\`)\""
assert "login budgeted on auth.bex.co alone" 1 "$d" "kratos-submits routes are"

# A route of its own on the dashboard's host is a router of its own, and so a
# second budget for each client.
d="$(fixture dashboard-second-budget)"
edit "$d" chart/ingressroute.yaml "($sel | .spec.routes) += [(.spec.routes[0] | .match = \"Host(\`dashboard.bex.co\`) && Method(\`POST\`) && Path(\`/kratos/self-service/login\`)\")]"
assert "login budgeted again on the dashboard's host" 1 "$d" "kratos-submits routes are"

# Without the stripPrefix Kratos answers a submit under /kratos/ 404.
d="$(fixture submit-unstripped)"
edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[1].middlewares) |= .[:3]"
assert "registration without the prefix stripped" 1 "$d" "kratos-submits routes are"

# The dashboard's host renamed in its Ingress and not here.
d="$(fixture dashboard-host)"
edit "$d" dashboard-ingress.yaml '(select(.metadata.name == "dashboard") | .spec.rules[0].host) = "app.bex.co"'
assert "the dashboard on another host" 1 "$d" "kratos-submits routes are"

# Its budget swapped for another flow's: the two would share nothing, but
# recovery's mail budget would then be login's.
d="$(fixture swapped)"
edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[2].middlewares[2].name) = \"kratos-login-submits\""
assert "recovery on login's budget" 1 "$d" "kratos-submits routes are"

# A submit whose client nothing names: every client would share one bucket.
for i in "${!flows[@]}"; do
  d="$(fixture "no-key-${flows[i]}")"
  edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[$i].middlewares) |= map(select(.name != \"kratos-submit-key\"))"
  assert "${flows[i]} with its client unnamed" 1 "$d" "kratos-submits routes are"
done

# Named only after the budget has counted it.
d="$(fixture late-key)"
edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[0].middlewares) |= [.[0], .[2], .[1], .[3]]"
assert "login with its client named too late" 1 "$d" "kratos-submits routes are"

# No CORS ahead of the limiter: the browser hides the 429 from the dashboard.
d="$(fixture no-cors)"
edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[0].middlewares) |= .[1:]"
assert "login without CORS" 1 "$d" "kratos-submits routes are"

# Not Kratos's public Service.
d="$(fixture service)"
edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[3].services[0].name) = \"kratos-admin\""
assert "verification to the admin Service" 1 "$d" "kratos-submits routes are"

# ── RED: the web routes forward nothing to Kratos (w7/107) ───────────────────
sel='select(.metadata.name == "kratos-submits-http")'

# The m1091 shape: a budgeted web route is a second budget per client.
d="$(fixture http-budgeted)"
edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[0]) |= (.middlewares = [{\"name\": \"kratos-submit-cors\"}, {\"name\": \"kratos-login-submits\"}] | .services = [{\"name\": \"kratos-public\", \"port\": \"http\"}])"
assert "a budgeted web login forwarded to Kratos" 1 "$d" "never forwarded to Kratos"

# Redirected, but with Kratos behind it: whatever the redirect lets through,
# a request it reads as https already, reaches Kratos unbudgeted.
d="$(fixture http-forwards)"
edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[1].services) = [{\"name\": \"kratos-public\", \"port\": \"http\"}]"
assert "a redirected web registration forwarded to Kratos" 1 "$d" "kratos-submits-http routes are"

# No redirect: noop@internal answers an empty 200 and the submit looks lost.
d="$(fixture http-no-redirect)"
edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[2].middlewares) = []"
assert "a web recovery without the redirect" 1 "$d" "kratos-submits-http routes are"

sel='select(.metadata.name == "kratos-submit-https")'

# 308 instead of 307: bex's tenant redirect and Render send 307 for a POST.
d="$(fixture redirect-permanent)"
edit "$d" chart/middleware.yaml "($sel | .spec.redirectScheme.permanent) = true"
assert "a permanent redirect" 1 "$d" "kratos-submit-https is"

d="$(fixture redirect-forced)"
edit "$d" chart/middleware.yaml "($sel | .spec.redirectScheme.forcePermanentRedirect) = true"
assert "a forced 308" 1 "$d" "kratos-submit-https is"

d="$(fixture redirect-scheme)"
edit "$d" chart/middleware.yaml "($sel | .spec.redirectScheme.scheme) = \"http\""
assert "a redirect to http" 1 "$d" "kratos-submit-https is"

d="$(fixture redirect-port)"
edit "$d" chart/middleware.yaml "($sel | .spec.redirectScheme.port) = \"8443\""
assert "a redirect to another port" 1 "$d" "kratos-submit-https is"

d="$(fixture redirect-no-wave)"
edit "$d" chart/middleware.yaml "del($sel | .metadata.annotations)"
assert "the redirect without its sync wave" 1 "$d" "kratos-submit-https is"

d="$(fixture redirect-gone)"
edit "$d" chart/middleware.yaml "del($sel)"
assert "the redirect removed" 1 "$d" "kratos-submit-https is"

# One entrypoint left out: the origin serves Kratos on plain HTTP too.
d="$(fixture no-web)"
edit "$d" chart/ingressroute.yaml 'del(select(.metadata.name == "kratos-submits-http"))'
assert "no web entrypoint" 1 "$d" "the chart's IngressRoutes are"

d="$(fixture websecure-no-tls)"
edit "$d" chart/ingressroute.yaml 'del(select(.metadata.name == "kratos-submits").spec.tls)'
assert "websecure without Kratos's certificate" 1 "$d" "the chart's IngressRoutes are"

d="$(fixture websecure-cert)"
edit "$d" chart/ingressroute.yaml '(select(.metadata.name == "kratos-submits").spec.tls.secretName) = "other-tls"'
assert "websecure on another certificate" 1 "$d" "the chart's IngressRoutes are"

# ── RED: budgets ─────────────────────────────────────────────────────────────
# A budget counts an IPv6 client by its /64, which the plugin's key holds.
for flow in "${flows[@]}"; do
  d="$(fixture "whole-address-$flow")"
  edit "$d" chart/middleware.yaml "(select(.metadata.name == \"kratos-$flow-submits\") | .spec.rateLimit.sourceCriterion.requestHeaderName) = \"True-Client-IP\""
  assert "$flow keyed on the whole address" 1 "$d" "kratos-$flow-submits is"
done

sel='select(.metadata.name == "kratos-submit-key")'

d="$(fixture key-gone)"
edit "$d" chart/middleware.yaml "del($sel)"
assert "the client's key removed" 1 "$d" "kratos-submit-key is"

# Without its mode the plugin is the entrypoint's sanitizer and names no client.
d="$(fixture key-mode)"
edit "$d" chart/middleware.yaml "($sel | .spec.plugin.bexClientIPHeaders) = {}"
assert "the plugin without its mode" 1 "$d" "kratos-submit-key is"

# A mode the plugin reads first would win over it.
d="$(fixture key-other-mode)"
edit "$d" chart/middleware.yaml "($sel | .spec.plugin.bexClientIPHeaders.staticSite) = true"
assert "the plugin in another mode as well" 1 "$d" "kratos-submit-key is"

d="$(fixture key-no-wave)"
edit "$d" chart/middleware.yaml "del($sel | .metadata.annotations)"
assert "the client's key without its sync wave" 1 "$d" "kratos-submit-key is"

d="$(fixture key-renamed)"
sed -i 's/^const submitKeyHeader = .*/const submitKeyHeader = "X-Bex-Other-Key"/' "$d/clientipheaders.go"
assert "the plugin writing another header" 1 "$d" "keyed on X-Bex-Other-Key alone"

# A caller's own key would reach every other route's app.
d="$(fixture key-kept)"
sed -i 's/, "x-bex-submit-rate-limit-key": true//' "$d/clientipheaders.go"
assert "a caller's key kept on other routes" 1 "$d" "so that no caller names its own client"

sel='select(.metadata.name == "kratos-login-submits")'

# Keyed on the hop the caller forges, or on the TCP peer (every client is
# Cloudflare or the load balancer there).
d="$(fixture xff)"
edit "$d" chart/middleware.yaml "($sel | .spec.rateLimit.sourceCriterion) = {\"ipStrategy\": {\"depth\": 1}}"
assert "keyed on X-Forwarded-For" 1 "$d" "keyed on X-Bex-Submit-Rate-Limit-Key alone"

d="$(fixture peer)"
edit "$d" chart/middleware.yaml "del($sel | .spec.rateLimit.sourceCriterion)"
assert "keyed on the TCP peer" 1 "$d" "keyed on X-Bex-Submit-Rate-Limit-Key alone"

d="$(fixture other-header)"
edit "$d" chart/middleware.yaml "($sel | .spec.rateLimit.sourceCriterion.requestHeaderName) = \"X-Real-Ip\""
assert "keyed on X-Real-Ip" 1 "$d" "keyed on X-Bex-Submit-Rate-Limit-Key alone"

d="$(fixture extra-key)"
edit "$d" chart/middleware.yaml "($sel | .spec.rateLimit.sourceCriterion.requestHost) = true"
assert "keyed on the host as well" 1 "$d" "keyed on X-Bex-Submit-Rate-Limit-Key alone"

d="$(fixture no-wave)"
edit "$d" chart/middleware.yaml "del($sel | .metadata.annotations)"
assert "a limiter without its sync wave" 1 "$d" "at sync wave -1"

for field in average burst; do
  d="$(fixture "zero-$field")"
  edit "$d" chart/middleware.yaml "($sel | .spec.rateLimit.$field) = 0"
  assert "$field 0 (Traefik reads it as no limit)" 1 "$d" "kratos-login-submits budget is"
done

d="$(fixture no-period)"
edit "$d" chart/middleware.yaml "del($sel | .spec.rateLimit.period)"
assert "a budget with no period" 1 "$d" "kratos-login-submits budget is"

d="$(fixture limiter-gone)"
edit "$d" chart/middleware.yaml "del($sel)"
assert "the login limiter removed" 1 "$d" "the chart's RateLimit Middlewares are"

d="$(fixture limiter-extra)"
edit "$d" chart/middleware.yaml "($sel | .metadata.name) = \"kratos-signin-submits\""
assert "a limiter under another name" 1 "$d" "the chart's RateLimit Middlewares are"

for ep in web websecure; do
  d="$(fixture "$ep-unsanitized")"
  edit "$d" traefik.values.yaml ".ports.$ep.http.middlewares |= map(select(. != \"traefik-bex-client-ip-headers@kubernetescrd\"))"
  assert "$ep without the client-IP sanitizer" 1 "$d" "the $ep entrypoint no longer runs traefik-bex-client-ip-headers"
done

# ── RED: CORS ────────────────────────────────────────────────────────────────
sel='select(.metadata.name == "kratos-submit-cors")'

d="$(fixture cors-origin)"
edit "$d" chart/middleware.yaml "($sel | .spec.headers.accessControlAllowOriginList) = [\"*\"]"
assert "CORS for every origin" 1 "$d" "kratos-submit-cors is"

d="$(fixture cors-drift)"
edit "$d" kratos.values.yaml '.kratos.config.serve.public.cors.allowed_origins += ["https://dashboard.example.com"]'
assert "Kratos allowing an origin the edge does not" 1 "$d" "kratos-submit-cors is"

d="$(fixture cors-credentials)"
edit "$d" chart/middleware.yaml "del($sel | .spec.headers.accessControlAllowCredentials)"
assert "CORS without credentials" 1 "$d" "kratos-submit-cors is"

# ── RED: the path the public host does not serve ─────────────────────────────
for route in kratos-token-exchange kratos-token-exchange-http; do
  sel="select(.metadata.name == \"$route\")"

  # Kratos's own Ingress would serve the path on that entrypoint.
  d="$(fixture "$route-gone")"
  edit "$d" chart/ingressroute.yaml "del($sel)"
  assert "$route removed" 1 "$d" "the chart's IngressRoutes are"

  # One spelling of the path only.
  d="$(fixture "$route-exact")"
  edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[0].match) = \"Host(\`auth.bex.co\`) && Path(\`/sessions/token-exchange\`)\""
  assert "$route on the exact path" 1 "$d" "$route routes are"

  d="$(fixture "$route-method")"
  edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[0].match) |= . + \" && Method(\`GET\`)\""
  assert "$route on one method" 1 "$d" "$route routes are"

  d="$(fixture "$route-open")"
  edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[0].middlewares) = []"
  assert "$route without the refusal" 1 "$d" "$route routes are"

  d="$(fixture "$route-forwards")"
  edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[0].services) = [{\"name\": \"kratos-public\", \"port\": \"http\"}]"
  assert "$route forwarded to Kratos" 1 "$d" "$route routes are"
done

sel='select(.metadata.name == "kratos-refused")'

d="$(fixture refusal-wide)"
edit "$d" chart/middleware.yaml "($sel | .spec.ipAllowList.sourceRange) = [\"0.0.0.0/0\"]"
assert "a refusal that admits every address" 1 "$d" "kratos-refused is"

# With an ipStrategy the check reads X-Forwarded-For, which a caller writes.
d="$(fixture refusal-xff)"
edit "$d" chart/middleware.yaml "($sel | .spec.ipAllowList.ipStrategy.depth) = 1"
assert "a refusal keyed on X-Forwarded-For" 1 "$d" "kratos-refused is"

d="$(fixture refusal-no-wave)"
edit "$d" chart/middleware.yaml "del($sel | .metadata.annotations)"
assert "the refusal without its sync wave" 1 "$d" "kratos-refused is"

sel='select(.metadata.name == "kratos-token-exchange")'

# The dashboard's host forwarding it to Kratos under /kratos/.
d="$(fixture exchange-dashboard-gone)"
edit "$d" chart/ingressroute.yaml "($sel | .spec.routes) |= .[:1]"
assert "token-exchange refused on auth.bex.co alone" 1 "$d" "kratos-token-exchange routes are"

d="$(fixture exchange-dashboard-exact)"
edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[1].match) = \"Host(\`dashboard.bex.co\`) && Path(\`/kratos/sessions/token-exchange\`)\""
assert "token-exchange on the dashboard's host on the exact path" 1 "$d" "kratos-token-exchange routes are"

# A priority above the refusal's default lets the prefix route take it.
d="$(fixture exchange-outranked)"
edit "$d" chart/ingressroute.yaml '(select(.metadata.name == "kratos-dashboard") | .spec.routes[0].priority) = 1000'
assert "the prefix route above the refusal" 1 "$d" "set a priority"

# ── RED: a self-service submit from another origin ──────────────────────────
for route in kratos-cross-origin-submits kratos-cross-origin-submits-http; do
  sel="select(.metadata.name == \"$route\")"

  # Kratos's own Ingress, or kratos-dashboard, would take it.
  d="$(fixture "$route-gone")"
  edit "$d" chart/ingressroute.yaml "del($sel)"
  assert "$route removed" 1 "$d" "the chart's IngressRoutes are"

  d="$(fixture "$route-open")"
  edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[0].middlewares) = []"
  assert "$route without the refusal" 1 "$d" "$route routes are"

  d="$(fixture "$route-forwards")"
  edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[0].services) = [{\"name\": \"kratos-public\", \"port\": \"http\"}]"
  assert "$route forwarded to Kratos" 1 "$d" "$route routes are"

  # Without the presence test, curl and the dashboard's server are refused too.
  d="$(fixture "$route-absent")"
  edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[0].match) |= sub(\" && HeaderRegexp[(]\`Origin\`, \`[.][*]\`[)]\"; \"\")"
  assert "$route refusing a submit with no Origin" 1 "$d" "$route routes are"

  # Another origin admitted beside the dashboard's.
  d="$(fixture "$route-wide")"
  edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[0].match) |= sub(\"!Header[(]\`Origin\`, \`https://dashboard.bex.co\`[)]\"; \"!HeaderRegexp(\`Origin\`, \`^https://[a-z]+[.]bex[.]co\$\`)\")"
  assert "$route admitting every bex.co origin" 1 "$d" "$route routes are"

  # Only the four budgeted submits: settings would still be taken.
  d="$(fixture "$route-login")"
  edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[0].match) |= sub(\"self-service[(]/[|]%2f[)]\"; \"self-service(/|%2f)+login\")"
  assert "$route on login alone" 1 "$d" "$route routes are"

  # One spelling of the path only: %2F would reach Kratos as a slash.
  d="$(fixture "$route-exact")"
  edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[0].match) |= sub(\"PathRegexp[(]\`[(][?]i[)]\\^[(]/[|]%2f[)][+]self-service[(]/[|]%2f[)]\`[)]\"; \"PathPrefix(\`/self-service/\`)\")"
  assert "$route on one spelling of the path" 1 "$d" "$route routes are"
done

sel='select(.metadata.name == "kratos-cross-origin-submits")'

# The dashboard's host left out: its submits under /kratos/ reach Kratos.
d="$(fixture cross-origin-dashboard-gone)"
edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[0].match) = \"Host(\`auth.bex.co\`) && PathRegexp(\`(?i)^(/|%2f)+self-service(/|%2f)\`) && Method(\`POST\`) && HeaderRegexp(\`Origin\`, \`.*\`) && !Header(\`Origin\`, \`https://dashboard.bex.co\`)\""
assert "the cross-origin refusal on auth.bex.co alone" 1 "$d" "kratos-cross-origin-submits routes are"

# A longer route of the chart would take the submit first.
d="$(fixture cross-origin-outranked)"
edit "$d" chart/ingressroute.yaml '(select(.metadata.name == "kratos-dashboard") | .spec.routes[0].match) |= . + " && !Header(`X-Padding`, `" + ("x" * 300) + "`)"'
assert "a route longer than the cross-origin refusal" 1 "$d" "want the refusal longest"

# Kratos admitting an origin whose submits the edge refuses.
d="$(fixture cross-origin-cors)"
edit "$d" kratos.values.yaml '.kratos.config.serve.public.cors.allowed_origins += ["https://app.bex.co"]'
assert "Kratos's CORS admitting another origin" 1 "$d" "Kratos's CORS admits https://app.bex.co"

# Kratos with no CORS (the browser on the dashboard's own origin) is fine.
d="$(fixture cross-origin-no-cors)"
edit "$d" kratos.values.yaml 'del(.kratos.config.serve.public.cors.allowed_origins)'
edit "$d" chart/middleware.yaml '(select(.metadata.name == "kratos-submit-cors") | .spec.headers.accessControlAllowOriginList) = []'
assert "Kratos's CORS listing no origin" 0 "$d"

# ── RED: a verification mail asked for with GET ──────────────────────────────
for route in kratos-get-submits kratos-get-submits-http; do
  sel="select(.metadata.name == \"$route\")"

  # Kratos's own Ingress, or kratos-dashboard, would take it, unbudgeted.
  d="$(fixture "$route-gone")"
  edit "$d" chart/ingressroute.yaml "del($sel)"
  assert "$route removed" 1 "$d" "the chart's IngressRoutes are"

  d="$(fixture "$route-open")"
  edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[0].middlewares) = []"
  assert "$route without the refusal" 1 "$d" "$route routes are"

  d="$(fixture "$route-forwards")"
  edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[0].services) = [{\"name\": \"kratos-public\", \"port\": \"http\"}]"
  assert "$route forwarded to Kratos" 1 "$d" "$route routes are"

  # Traefik's Query with no value matches an empty one only.
  d="$(fixture "$route-empty")"
  edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[0].match) |= sub(\"QueryRegexp[(]\`email\`, \`[.][*]\`[)]\"; \"Query(\`email\`)\")"
  assert "$route on an empty email alone" 1 "$d" "$route routes are"

  # The email alone decides, whatever else the query holds.
  d="$(fixture "$route-code")"
  edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[0].match) |= . + \" && !QueryRegexp(\`code\`, \`.*\`)\""
  assert "$route letting a code through" 1 "$d" "$route routes are"

  # Every GET: the link Kratos mails would be refused.
  d="$(fixture "$route-link")"
  edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[0].match) |= sub(\" && QueryRegexp[(]\`email\`, \`[.][*]\`[)]\"; \"\")"
  assert "$route refusing the mailed link" 1 "$d" "$route routes are"
done

# The dashboard's host left out: kratos-dashboard would forward it.
d="$(fixture get-dashboard-gone)"
edit "$d" chart/ingressroute.yaml "(select(.metadata.name == \"kratos-get-submits\") | .spec.routes[0].match) = \"Host(\`auth.bex.co\`) && Path(\`/self-service/verification\`) && Method(\`GET\`) && QueryRegexp(\`email\`, \`.*\`)\""
assert "the GET refused on auth.bex.co alone" 1 "$d" "kratos-get-submits routes are"

# ── RED: Kratos on the dashboard's host ──────────────────────────────────────
sel='select(.metadata.name == "kratos-dashboard")'

# On web it would serve Kratos, submits unbudgeted, on :80.
d="$(fixture dashboard-web)"
edit "$d" chart/ingressroute.yaml "($sel | .spec.entryPoints) = [\"web\", \"websecure\"]"
assert "Kratos on the dashboard's host over plain HTTP" 1 "$d" "the chart's IngressRoutes are"

# A Secret named here would be the wrong certificate, or a new order.
d="$(fixture dashboard-cert)"
edit "$d" chart/ingressroute.yaml "($sel | .spec.tls.secretName) = \"kratos-public-tls\""
assert "the dashboard's host on Kratos's certificate" 1 "$d" "the chart's IngressRoutes are"

d="$(fixture dashboard-no-tls)"
edit "$d" chart/ingressroute.yaml "del($sel | .spec.tls)"
assert "the dashboard's host without TLS" 1 "$d" "the chart's IngressRoutes are"

d="$(fixture dashboard-unstripped)"
edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[0].middlewares) = []"
assert "Kratos's API without the prefix stripped" 1 "$d" "kratos-dashboard routes are"

# A prefix without its slash would also take /kratosanything from the dashboard.
d="$(fixture dashboard-prefix)"
edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[0].match) |= sub(\"/kratos/\"; \"/kratos\")"
assert "the prefix without its slash" 1 "$d" "kratos-dashboard routes are"

d="$(fixture dashboard-admin)"
edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[0].services[0].name) = \"kratos-admin\""
assert "the admin API on the dashboard's host" 1 "$d" "kratos-dashboard routes are"

sel='select(.metadata.name == "kratos-dashboard-prefix")'

d="$(fixture strip-other)"
edit "$d" chart/middleware.yaml "($sel | .spec.stripPrefix.prefixes) = [\"/auth\"]"
assert "another prefix stripped" 1 "$d" "kratos-dashboard-prefix is"

d="$(fixture strip-regex)"
edit "$d" chart/middleware.yaml "$sel |= (.spec = {\"stripPrefixRegex\": {\"regex\": [\"^/[^/]+\"]}})"
assert "a regexp strip" 1 "$d" "kratos-dashboard-prefix is"

d="$(fixture strip-no-wave)"
edit "$d" chart/middleware.yaml "del($sel | .metadata.annotations)"
assert "the strip without its sync wave" 1 "$d" "kratos-dashboard-prefix is"

# ── RED: a provider's callback ───────────────────────────────────────────────
for route in kratos-oidc-callback kratos-oidc-callback-http; do
  sel="select(.metadata.name == \"$route\")"

  # Kratos on auth.bex.co would take the callback, without the flow's cookies.
  d="$(fixture "$route-gone")"
  edit "$d" chart/ingressroute.yaml "del($sel)"
  assert "$route removed" 1 "$d" "the chart's IngressRoutes are"

  d="$(fixture "$route-forwards")"
  edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[0].services) = [{\"name\": \"kratos-public\", \"port\": \"http\"}]"
  assert "$route forwarded to Kratos" 1 "$d" "$route routes are"

  d="$(fixture "$route-unredirected")"
  edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[0].middlewares) = []"
  assert "$route without the redirect" 1 "$d" "$route routes are"

  # One provider's callback alone: the others would reach Kratos there.
  d="$(fixture "$route-one-provider")"
  edit "$d" chart/ingressroute.yaml "($sel | .spec.routes[0].match) |= sub(\"callback/\"; \"callback/github\")"
  assert "$route for one provider" 1 "$d" "$route routes are"
done

sel='select(.metadata.name == "kratos-oidc-callback-redirect")'

d="$(fixture callback-elsewhere)"
edit "$d" chart/middleware.yaml "($sel | .spec.redirectRegex.replacement) |= sub(\"dashboard.bex.co\"; \"app.bex.co\")"
assert "the callback sent to another host" 1 "$d" "kratos-oidc-callback-redirect is"

d="$(fixture callback-unprefixed)"
edit "$d" chart/middleware.yaml "($sel | .spec.redirectRegex.replacement) |= sub(\"/kratos\"; \"\")"
assert "the callback sent past the prefix" 1 "$d" "kratos-oidc-callback-redirect is"

d="$(fixture callback-plain-http)"
edit "$d" chart/middleware.yaml "($sel | .spec.redirectRegex.replacement) |= sub(\"https:\"; \"http:\")"
assert "the callback sent over plain HTTP" 1 "$d" "kratos-oidc-callback-redirect is"

# A browser keeps a permanent redirect, past the day the route changes.
d="$(fixture callback-permanent)"
edit "$d" chart/middleware.yaml "($sel | .spec.redirectRegex.permanent) = true"
assert "a permanent callback redirect" 1 "$d" "kratos-oidc-callback-redirect is"

# Over https alone: a callback over http would reach Kratos on auth.bex.co.
d="$(fixture callback-https-only)"
edit "$d" chart/middleware.yaml "($sel | .spec.redirectRegex.regex) |= sub(\"https[?]\"; \"https\")"
assert "the callback redirected over https alone" 1 "$d" "kratos-oidc-callback-redirect is"

d="$(fixture callback-no-wave)"
edit "$d" chart/middleware.yaml "del($sel | .metadata.annotations)"
assert "the redirect without its sync wave" 1 "$d" "kratos-oidc-callback-redirect is"

# A provider's redirect URI that no console registers, or one the edge does
# not redirect.
d="$(fixture callback-base-dashboard)"
edit "$d" kratos.values.yaml '.kratos.config.selfservice.methods.oidc.config.base_redirect_uri = "https://dashboard.bex.co/kratos/"'
assert "Kratos sending providers to the dashboard's host" 1 "$d" "base_redirect_uri is"

d="$(fixture callback-base-unset)"
edit "$d" kratos.values.yaml 'del(.kratos.config.selfservice.methods.oidc)'
assert "Kratos without a base_redirect_uri" 1 "$d" "base_redirect_uri is"

# The redirect ends where Kratos is not.
d="$(fixture callback-base-url)"
edit "$d" kratos.values.yaml '.kratos.config.serve.public.base_url = "https://auth.bex.co/"'
assert "Kratos's base_url on auth.bex.co" 1 "$d" "base_url is"

# ── RED: delivery ────────────────────────────────────────────────────────────
d="$(fixture undelivered)"
edit "$d" kratos.yaml 'del(.spec.sources[2])'
assert "the kratos Application without the chart" 1 "$d" "does not deliver"

if [ "$fails" -ne 0 ]; then
  echo "$fails Kratos submit-limit guard case(s) failed" >&2
  exit 1
fi
echo "Kratos submit-limit guard: all cases pass"

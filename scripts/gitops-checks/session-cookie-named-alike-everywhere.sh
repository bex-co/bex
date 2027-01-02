#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/session-cookie-named-alike-everywhere.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh
sources="$(gitops_render argo-sources)"

# Kratos's session cookie (docs/ADR012-auth.md §5): production's is host-only on
# the dashboard's host, named __Host-ory_kratos_session, so the browser sends it
# to no other host under bex.co and refuses one of that name that another host
# sets. This holds it so:
#
#   - production's Kratos (the values its Application merges, base's and the
#     prod overlay's) names it __Host-ory_kratos_session, on path / with no
#     domain (session.cookie and cookies);
#   - everything that reads it reads that name first: bex-api's auth gate,
#     the dashboard's server, scripts/qa-login.sh and scripts/qa-mcp.py;
#   - each of them also reads the name a local Kratos issues (the local
#     overlay's and the dev environments' session.cookie), or a local sign-in
#     would be no session to it.
LOCAL_VALUES="${LOCAL_VALUES:-deploy/gitops/overlays/local/values/kratos.values.yaml scripts/dev-env/values/kratos.values.yaml}"
API="${API:-lego/backend/internal/api/auth.go}"
DASHBOARD="${DASHBOARD:-dashboard/src/common/server-fn/session.ts}"
QA_LOGIN="${QA_LOGIN:-scripts/qa-login.sh}"
QA_MCP="${QA_MCP:-scripts/qa-mcp.py}"
WANT=__Host-ory_kratos_session

echo "==> Kratos's session cookie: host-only $WANT, read by that name first everywhere"
bad() {
  echo "FAIL: $*" >&2
  fail=1
}

config="$(yq -N -o=json -I=0 'select(.kind == "ArgoChartValues" and .metadata.name == "kratos") | .spec.values.kratos.config' "$sources")"
if [ -z "$config" ]; then
  bad "$sources renders no ArgoChartValues kratos, so this check looks at nothing"
  config=null
fi
cookie="$(jq -cS '.session.cookie' <<<"$config")"
[ "$cookie" = "{\"name\":\"$WANT\",\"path\":\"/\",\"same_site\":\"Lax\"}" ] \
  || bad "production's Kratos values set session.cookie to $cookie (want name $WANT, path / and same_site Lax, and no domain: the cookie is the dashboard host's own)"
cookies_domain="$(jq -r '.cookies.domain // ""' <<<"$config")"
[ -z "$cookies_domain" ] \
  || bad "production's Kratos values set cookies.domain to $cookies_domain (want none: Kratos's other cookies stay on the host that set them)"

# names FILE LANGUAGE: the names the reader in FILE, written in LANGUAGE, lists,
# in its order, one a line; none when its list is gone or reshaped.
names() {
  case "$2" in
    go) sed -n 's/^var sessionCookieNames = \[\.\.\.\]string{\(.*\)}$/\1/p' "$1" | grep -o '"[^"]*"' | tr -d '"' ;;
    ts) awk '/^const SESSION_COOKIE_NAMES = \[/,/\]/' "$1" | grep -o '"[^"]*"' | tr -d '"' ;;
    sh) sed -n 's/^SESSION_COOKIES="\(.*\)"$/\1/p' "$1" | tr ' ' '\n' ;;
    py) sed -n 's/^SESSION_COOKIES = (\(.*\))$/\1/p' "$1" | grep -o '"[^"]*"' | tr -d '"' ;;
  esac || true
}

local_names=""
for values in $LOCAL_VALUES; do
  name="$(yq -N '.kratos.config.session.cookie.name // "ory_kratos_session"' "$values")"
  local_names+="$name"$'\n'
done

# reader FILE LANGUAGE: fail unless the reader in FILE reads production's name
# first and every local one. The file comes first: scripts/ci_test_inputs.py
# takes `sh FILE` for a run of FILE, and then for a read of all FILE runs.
reader() {
  local read_names first name
  read_names="$(names "$1" "$2")"
  first="$(sed -n 1p <<<"$read_names")"
  [ "$first" = "$WANT" ] \
    || bad "$1 reads the session cookie as '$(paste -sd ' ' - <<<"$read_names")' (want $WANT first, production's name)"
  while IFS= read -r name; do
    [ -z "$name" ] || grep -qx -- "$name" <<<"$read_names" \
      || bad "$1 does not read $name, the session cookie a local Kratos issues"
  done <<<"$local_names"
}
reader "$API" go
reader "$DASHBOARD" ts
reader "$QA_LOGIN" sh
reader "$QA_MCP" py

[ "$fail" != 0 ] || echo "  session cookie: $WANT, host-only; read first by name in bex-api, the dashboard and the QA scripts"

#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/session-cookie-named-alike-everywhere.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# Kratos's session cookie (docs/ADR012-auth.md §5): production's is host-only on
# the dashboard's host, named __Host-ory_kratos_session, so the browser sends it
# to no other host under bex.co and refuses one of that name that another host
# sets. This holds it so:
#
#   - production's Kratos names it __Host-ory_kratos_session, on path / with
#     no domain (session.cookie and cookies), and the prod overlay changes
#     none of that;
#   - everything that reads it reads that name first: bex-api's auth gate,
#     the dashboard's server, scripts/qa-login.sh and scripts/qa-mcp.py;
#   - each of them also reads the name a local Kratos issues (the local
#     overlay's and the dev environments' session.cookie), or a local sign-in
#     would be no session to it.
BASE="${BASE:-deploy/gitops/base/values/kratos.values.yaml}"
PROD="${PROD:-deploy/gitops/overlays/prod/values/kratos.values.yaml}"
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

cookie="$(yq -N -o=json -I=0 '.kratos.config.session.cookie' "$BASE")"
[ "$cookie" = "{\"name\":\"$WANT\",\"path\":\"/\",\"same_site\":\"Lax\"}" ] \
  || bad "$BASE session.cookie is $cookie (want name $WANT, path / and same_site Lax, and no domain: the cookie is the dashboard host's own)"
cookies_domain="$(yq -N '.kratos.config.cookies.domain // ""' "$BASE")"
[ -z "$cookies_domain" ] \
  || bad "$BASE cookies.domain is $cookies_domain (want none: Kratos's other cookies stay on the host that set them)"
if yq -e '.kratos.config.session.cookie // .kratos.config.cookies' "$PROD" >/dev/null 2>&1; then
  bad "$PROD overrides Kratos's cookies; this check reads the base values as production's"
fi

# names FILE: the names a reader lists, in its order, one a line; none when
# its list is gone or reshaped.
names() {
  case "$1" in
    *.go) sed -n 's/^var sessionCookieNames = \[\.\.\.\]string{\(.*\)}$/\1/p' "$1" | grep -o '"[^"]*"' | tr -d '"' ;;
    *.ts) awk '/^const SESSION_COOKIE_NAMES = \[/,/\]/' "$1" | grep -o '"[^"]*"' | tr -d '"' ;;
    *.sh) sed -n 's/^SESSION_COOKIES="\(.*\)"$/\1/p' "$1" | tr ' ' '\n' ;;
    *.py) sed -n 's/^SESSION_COOKIES = (\(.*\))$/\1/p' "$1" | grep -o '"[^"]*"' | tr -d '"' ;;
  esac || true
}

local_names=""
for values in $LOCAL_VALUES; do
  name="$(yq -N '.kratos.config.session.cookie.name // "ory_kratos_session"' "$values")"
  local_names+="$name"$'\n'
done

for reader in "$API" "$DASHBOARD" "$QA_LOGIN" "$QA_MCP"; do
  read_names="$(names "$reader")"
  first="$(sed -n 1p <<<"$read_names")"
  [ "$first" = "$WANT" ] \
    || bad "$reader reads the session cookie as '$(tr '\n' ' ' <<<"$read_names")' (want $WANT first, production's name)"
  while IFS= read -r name; do
    [ -z "$name" ] || grep -qx -- "$name" <<<"$read_names" \
      || bad "$reader does not read $name, the session cookie a local Kratos issues"
  done <<<"$local_names"
done

[ "$fail" != 0 ] || echo "  session cookie: $WANT, host-only; read first by name in bex-api, the dashboard and the QA scripts"

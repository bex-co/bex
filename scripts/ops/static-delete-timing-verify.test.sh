#!/usr/bin/env bash
# Self-test for scripts/ops/static-delete-timing-verify.sh: a deleted site is gone
# only when every surface says so. A surface that answers an error, or not at all,
# has not said it. A stub curl is the API and the site; no cluster and no network.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
fails=0
mkdir "$tmp/bin"
# Before the delete the site is there and serves. After it $AFTER_LIST,
# $AFTER_GRAPHQL and $AFTER_SITE are what those surfaces answer: a status, or 000
# for no connection, and a body.
cat >"$tmp/bin/curl" <<'STUB'
#!/usr/bin/env bash
method=GET out=/dev/null format=""
while [ $# -gt 0 ]; do
  case "$1" in
    -X) method="$2"; shift ;;
    -o) out="$2"; shift ;;
    -w) format="$2"; shift ;;
    -K | -H | --data | --connect-timeout | --max-time) shift ;;
    http*) url="$1" ;;
  esac
  shift
done
site='{"id":"srv-1","phase":"Live","serviceDetails":{"url":"https://site.test"}}'
gone=false
[ ! -e "$STATE/deleted" ] || gone=true
case "$method $url $gone" in
  "POST https://api.test/v1/services "*) answer="201 {\"service\":$site}" ;;
  "DELETE "*) touch "$STATE/deleted"; answer="204 " ;;
  "PUT "*) answer="200 {}" ;;
  "GET https://api.test/v1/services?limit=100 false") answer="200 [{\"service\":$site}]" ;;
  "POST https://api.test/graphql false") answer='200 {"data":{"server":{"id":"srv-1"}}}' ;;
  "GET https://site.test false") answer="200 " ;;
  "GET https://api.test/v1/services?limit=100 true") answer="$AFTER_LIST" ;;
  "POST https://api.test/graphql true") answer="$AFTER_GRAPHQL" ;;
  "GET https://site.test true") answer="$AFTER_SITE" ;;
  "GET https://api.test/v1/services/"*" false") answer="200 $site" ;;
  *) answer="404 {}" ;;
esac
printf '%s' "${answer#* }" >"$out"
[ -z "$format" ] || printf '%s' "${answer%% *}"
[ "${answer%% *}" != 000 ]
STUB
printf '#!/usr/bin/env bash\nexec /bin/sleep 0.1\n' >"$tmp/bin/sleep"
chmod +x "$tmp"/bin/*

# verify <case> <want exit> <list> <GraphQL> <site> [<text in the output>]
verify() {
  local rc=0 said
  mkdir "$tmp/$1"
  said="$(PATH="$tmp/bin:$PATH" STATE="$tmp/$1" AFTER_LIST="$3" AFTER_GRAPHQL="$4" AFTER_SITE="$5" API=https://api.test/v1 BEARER=t \
    REPO=https://git.test/site REQUIRE_SERVING="${SERVING:-1}" DEADLINE=1 bash "$here/static-delete-timing-verify.sh" 2>&1)" || rc=$?
  if [ "$rc" != "$2" ] || [[ "$said" != *"${6:-}"* ]]; then
    echo "FAIL $1: exit $rc, want $2 and '${6:-}': $said" >&2
    fails=$((fails + 1))
  fi
}
list='200 []' graphql='200 {"data":{"server":null},"errors":[{"message":"not found"}]}' site='404 '
verify gone 0 "$list" "$graphql" "$site" "PASS: every tenant surface converged"
verify still-listed 1 '200 [{"service":{"id":"srv-1"}}]' "$graphql" "$site" "list=present"
verify still-read 1 "$list" '200 {"data":{"server":{"id":"srv-1"}}}' "$site" "graphql=present"
verify still-serving 1 "$list" "$graphql" '200 ' "public=serving"
for failure in '503 upstream' '401 {"error":"unauthorized"}' '000 '; do
  code="${failure%% *}"
  verify "list-$code" 1 "$failure" "$graphql" "$site" "list=error"
  verify "graphql-$code" 1 "$list" "$failure" "$site" "graphql=error"
done
verify site-unanswered 1 "$list" "$graphql" '000 ' "public=error"
# A cluster without a default for unknown hosts answers a withdrawn one nothing.
SERVING=0 verify site-unanswered-without-an-edge 0 "$list" "$graphql" '000 ' "public=gone"

[ "$fails" = 0 ] || { echo "static-delete-timing-verify self-test: $fails failure(s)" >&2; exit 1; }
echo "static-delete-timing-verify self-test: a site is gone only where every surface says so"

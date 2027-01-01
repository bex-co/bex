#!/usr/bin/env bash
# Self-test for verify_agent_retention_released (verify-agent-retention.sh): after
# a cancel the registry holds no image of the session, and a registry that does
# not say so has not shown it. A stub curl is the registry; no cluster and no
# network.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
fails=0
mkdir "$tmp/bin"
# $CATALOG is the catalog's status and body, $TAGS those of each tag list.
cat >"$tmp/bin/curl" <<'STUB'
#!/usr/bin/env bash
while [ $# -gt 0 ]; do
  case "$1" in
    --output) out="$2"; shift ;;
    http*) url="$1" ;;
  esac
  shift
done
case "$url" in */_catalog*) answer="$CATALOG" ;; *) answer="$TAGS" ;; esac
printf '%s' "${answer#* }" >"$out"
printf '%s' "${answer%% *}"
[ "${answer%% *}" != 000 ]
STUB
chmod +x "$tmp/bin/curl"

cat >"$tmp/run.sh" <<'RUN'
set -euo pipefail
. "$1/verify-outcome.sh"
. "$1/verify-agent-retention.sh"
sleep() { SECONDS=$((SECONDS + $1)); } # a wait costs no time, and still ends
fixture_dir="$FIXTURES" run_id=run
agent_retention_registry() { agent_retention_zot_url=http://zot.test; }
agent_retention_sandbox=sbx-0
verify_agent_retention_released tea-0-sandbox
RUN
# released <case> <want exit> <catalog> <tag list> [<text in the output>]
released() {
  local rc=0 said
  said="$(PATH="$tmp/bin:$PATH" FIXTURES="$tmp" CATALOG="$3" TAGS="$4" bash "$tmp/run.sh" "$here" 2>&1)" || rc=$?
  if [ "$rc" != "$2" ] || [[ "$said" != *"${5:-}"* ]]; then
    echo "FAIL $1: exit $rc, want $2 and '${5:-}': $said" >&2
    fails=$((fails + 1))
  fi
}
repos='200 {"repositories":["snapshots/tea-0-sandbox/images/ari-1","snapshots/tea-1-sandbox/images/ari-2"]}'
tags='200 {"tags":["latest"]}'

released nothing-left 0 '200 {"repositories":[]}' "$tags"
released only-another-workspace 0 '200 {"repositories":["snapshots/tea-1-sandbox/images/ari-2"]}' "$tags"
released empty-repository 0 "$repos" '200 {"tags":null}'
released repository-gone 0 "$repos" '404 {}'
released image-left 1 "$repos" "$tags" 'snapshots/tea-0-sandbox/images/ari-1 ["latest"]'
released pause-snapshot-left 1 '200 {"repositories":["snapshots/tea-0-sandbox/sbx-0-1"]}' "$tags" "sbx-0-1"
for failure in '500 {}' '000 ' '200 <html>'; do
  released "tags answered $failure" 1 "$repos" "$failure" "snapshots/tea-0-sandbox/images/ari-1 (its tags"
  released "catalog answered $failure" 1 "$failure" "$tags" "the registry catalog could not be read"
done

[ "$fails" = 0 ] || { echo "verify-agent-retention self-test: $fails failure(s)" >&2; exit 1; }
echo "verify-agent-retention self-test: no image is left only where the registry says so"

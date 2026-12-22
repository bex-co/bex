#!/usr/bin/env bash
# Self-test for primary-ip-headroom.sh (w5/m1151), with curl stubbed on PATH.
# No network and no real credential: the token below is a dummy, and the
# fixtures use documentation addresses (192.0.2.0/24, 2001:db8::/32).
#   * every page of GET /v1/primary_ips is counted, IPv4, IPv6, those on load
#     balancers and those held by nothing;
#   * PASS at the surge margin, WARN below it (exit 0), FAIL below one
#     dual-stack server (exit 1), and both settings override the defaults;
#   * an unset token skips without a request; an API refusal, a body without
#     primary_ips, a page that points back, a count above the configured
#     limit and unusable settings stop with exit 2;
#   * no address, id or token reaches the output, and the token reaches curl
#     on stdin, never its argv.
set -euo pipefail
cd "$(dirname "$0")/../.."

work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
bin="$work/bin"
mkdir -p "$bin"
# The stub logs its argv and stdin, answers with $FIXTURES/page-<N>.json for
# the page= its URL asks for, or fails as curl --fail does for $CURL_FAIL.
cat > "$bin/curl" <<'STUB'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$CURL_LOG"
cat >> "$CURL_STDIN"
page=""
for arg in "$@"; do
  case "$arg" in *page=*) page="${arg##*page=}" ;; esac
done
if [ -n "${CURL_FAIL:-}" ]; then
  echo "curl: (22) The requested URL returned error: $CURL_FAIL" >&2
  exit 22
fi
cat "$FIXTURES/page-$page.json"
STUB
chmod +x "$bin/curl"

token="dummy-hcloud-token-for-the-self-test"
fails=0

# page <N> <ipv4> <ipv6> <how many of them nothing holds> <next page or null> [<how many after those a load balancer holds>]
page() {
  mkdir -p "$work/fx"
  jq -n --argjson v4 "$2" --argjson v6 "$3" --argjson idle "$4" --argjson next "$5" --argjson lb "${6:-0}" --argjson base "$1" '
    [range($v4) | {id: (9100000 + $base * 1000 + .), ip: "192.0.2.\(. + 1)", type: "ipv4"}]
    + [range($v6) | {id: (9200000 + $base * 1000 + .), ip: "2001:db8::\(. + 1)", type: "ipv6"}]
    | to_entries
    | map(.value + (if .key < $idle then {assignee_type: "unassigned", assignee_id: null}
        elif .key < $idle + $lb then {assignee_type: "load_balancer", assignee_id: (9300000 + $base * 1000 + .key)}
        else {assignee_type: "server", assignee_id: (9300000 + $base * 1000 + .key)} end))
    | {primary_ips: ., meta: {pagination: {page: $base, next_page: $next}}}' > "$work/fx/page-$1.json"
}
fixtures() { rm -rf "$work/fx"; }

# check <label> <want exit> <stdout-or-stderr substring> [VAR=value ...]
check() {
  local label="$1" want="$2" needle="$3" got=0 out
  shift 3
  : > "$work/curl.log"
  : > "$work/curl.stdin"
  env -u BEX_HCLOUD_PRIMARY_IP_LIMIT -u BEX_PRIMARY_IP_SURGE_MARGIN \
    PATH="$bin:$PATH" HCLOUD_TOKEN="$token" CURL_LOG="$work/curl.log" CURL_STDIN="$work/curl.stdin" FIXTURES="$work/fx" "$@" \
    bash scripts/ops/primary-ip-headroom.sh > "$work/out" 2>&1 || got=$?
  out="$(cat "$work/out")"
  if [ "$got" -ne "$want" ] || ! grep -qF -- "$needle" <<<"$out"; then
    echo "FAIL: $label: exit $got (want $want), output did not carry '$needle':" >&2
    sed 's/^/    /' "$work/out" >&2
    fails=$((fails + 1))
    return
  fi
  # Counts only: no fixture address, id or the token in anything printed.
  if grep -qE '192\.0\.2\.|2001:db8|9[123][0-9]{5}' "$work/out" || grep -qF "$token" "$work/out"; then
    echo "FAIL: $label: the output carries an address, an id or the token:" >&2
    sed 's/^/    /' "$work/out" >&2
    fails=$((fails + 1))
    return
  fi
  echo "ok: $label"
}
requests() { grep -c 'api.hetzner.cloud/v1/primary_ips' "$work/curl.log" || true; }

# Two pages: 40 of the default 44 used leaves exactly the default margin of 4.
fixtures
page 1 15 15 0 2
page 2 5 5 1 null
check "two pages at the margin pass" 0 "PASS: primary-ips: 40/44 used (20 IPv4, 20 IPv6; 0 on load balancers, 1 held by nothing), 4 free, at least the surge margin of 4"
[ "$(requests)" = 2 ] || { echo "FAIL: want one request per page (2), got $(requests)" >&2; fails=$((fails + 1)); }
grep -q 'page=2' "$work/curl.log" || { echo "FAIL: page 2 was never requested" >&2; fails=$((fails + 1)); }
if grep -qF "$token" "$work/curl.log"; then
  echo "FAIL: the token reached curl's argv" >&2
  fails=$((fails + 1))
fi
grep -qF "Authorization: Bearer $token" "$work/curl.stdin" || { echo "FAIL: the token did not reach curl on stdin" >&2; fails=$((fails + 1)); }

# 2026-12-14's state: 19 dual-stack servers, 38 of the limit of 40 then.
fixtures
page 1 19 19 0 null
check "38 of 40 warns and passes" 0 "WARN: primary-ips: 38/40 used (19 IPv4, 19 IPv6; 0 on load balancers, 0 held by nothing), 2 free, below the surge margin of 4" BEX_HCLOUD_PRIMARY_IP_LIMIT=40
check "38 of 40 passes a margin of 2" 0 "PASS: primary-ips: 38/40 used" BEX_HCLOUD_PRIMARY_IP_LIMIT=40 BEX_PRIMARY_IP_SURGE_MARGIN=2
check "38 of a raised limit of 50 passes" 0 "PASS: primary-ips: 38/50 used (19 IPv4, 19 IPv6; 0 on load balancers, 0 held by nothing), 12 free" BEX_HCLOUD_PRIMARY_IP_LIMIT=50

# 2026-12-21's state: 20 dual-stack servers and two load balancers, whose
# addresses the list carries as Primary IPs too, split over two pages. They
# count: 44, the most counted at once and so the default limit, leaves none.
fixtures
page 1 12 12 0 2 2
page 2 10 10 0 null 2
check "load balancers' Primary IPs are counted and named" 0 "PASS: primary-ips: 44/50 used (22 IPv4, 22 IPv6; 4 on load balancers, 0 held by nothing), 6 free" BEX_HCLOUD_PRIMARY_IP_LIMIT=50
check "44 of the default 44 fails" 1 "FAIL: primary-ips: 44/44 used (22 IPv4, 22 IPv6; 4 on load balancers, 0 held by nothing), 0 free: a dual-stack server takes 2"
check "44 with the load balancers' is above the old limit of 40" 2 "the project holds 44 Primary IPs, above BEX_HCLOUD_PRIMARY_IP_LIMIT=40" BEX_HCLOUD_PRIMARY_IP_LIMIT=40

# 2026-12-22's state, after bex-tenant-burst's two nodes went IPv4-only: 42
# of the default 44 warns, so verify-substrate.sh's check 11 passes.
fixtures
page 1 22 20 0 null 4
check "42 of the default 44 warns and passes" 0 "WARN: primary-ips: 42/44 used (22 IPv4, 20 IPv6; 4 on load balancers, 0 held by nothing), 2 free, below the surge margin of 4"

# One free: not even one dual-stack surge node fits.
fixtures
page 1 22 21 0 null
check "43 of 44 fails" 1 "FAIL: primary-ips: 43/44 used (22 IPv4, 21 IPv6; 0 on load balancers, 0 held by nothing), 1 free: a dual-stack server takes 2"
fixtures
page 1 22 22 2 null
check "44 of 44 fails and names the unassigned ones" 1 "44/44 used (22 IPv4, 22 IPv6; 0 on load balancers, 2 held by nothing), 0 free"
check "a margin of 0 still fails below one server" 1 "0 free: a dual-stack server takes 2" BEX_PRIMARY_IP_SURGE_MARGIN=0
check "a count above the configured limit is a setting to fix" 2 "above BEX_HCLOUD_PRIMARY_IP_LIMIT=43" BEX_HCLOUD_PRIMARY_IP_LIMIT=43

# Unusable answers and settings stop with exit 2 rather than a verdict.
check "an API refusal" 2 "the Hetzner API refused GET /v1/primary_ips (page 1)" CURL_FAIL=401
fixtures
mkdir -p "$work/fx"
echo '{"error":{"code":"unauthorized","message":"unable to authenticate"}}' > "$work/fx/page-1.json"
check "a body without primary_ips" 2 "answered without a primary_ips list"
fixtures
page 1 2 2 0 1
check "a page that points back to itself" 2 "page 1 points back to page 1"
check "a limit that is not a number" 2 "BEX_HCLOUD_PRIMARY_IP_LIMIT must be a positive integer" BEX_HCLOUD_PRIMARY_IP_LIMIT=forty
check "a negative margin" 2 "BEX_PRIMARY_IP_SURGE_MARGIN must be a non-negative integer" BEX_PRIMARY_IP_SURGE_MARGIN=-1

# No token: skip, and send nothing.
check "an unset token skips" 0 "SKIP: primary-ips: HCLOUD_TOKEN is unset" HCLOUD_TOKEN=
[ "$(requests)" = 0 ] || { echo "FAIL: a skipped check sent $(requests) request(s)" >&2; fails=$((fails + 1)); }

if [ "$fails" -ne 0 ]; then
  echo "FAIL: $fails case(s)" >&2
  exit 1
fi
echo "PASS: primary-ip-headroom.sh counts every page, warns below the margin, fails below one server, and prints no address, id or token"

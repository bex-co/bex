#!/usr/bin/env bash
# Self-test for scripts/ops/tenant-view-liveness.sh stage 4 (w6/110, issue #134; w4/676; w4/704; w4/705): an
# activator-held wake answers 200 once after ~14s with no retry, and the probe
# must still treat it as a wake and poll for that wake's service_woken instead
# of reading the events feed once and losing the race with the projection. A
# stub curl stands in for the canary host and bex-api.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
SCRIPT="$here/tenant-view-liveness.sh"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
fails=0

mkdir -p "$tmp/bin"
cat >"$tmp/bin/curl" <<'STUB'
#!/usr/bin/env bash
# Stub: the canary host (-w http_code) sleeps STUB_HOLD then answers 200; the
# API writes canned JSON to -o. Events answer [] for the first
# STUB_EVENTS_EMPTY calls, then one STUB_EVENT_TYPE event stamped now; the
# first STUB_EVENTS_FAIL of those calls fail as a curl transport error, or,
# with STUB_EVENTS_FAIL_BODY set, answer that body instead (curl -sS without
# -f completes a 502 page like any other answer). As bex-api does since
# w22/m984, a service_woken event is listed only for includeBexEvents=true;
# with STUB_OLD_API=1 it refuses that parameter as a bex-api from before then
# does, and lists every type without it.
out="" url="" wfmt="" data=" "
while [ $# -gt 0 ]; do
  case "$1" in
    -o) out="$2"; shift ;;
    -w) wfmt="$2"; shift ;;
    --data-urlencode) data+="$2 "; shift ;;
    -K | --connect-timeout | --max-time | -X | -H | --data) shift ;;
    http*) url="$1" ;;
  esac
  shift
done
if [ -n "$wfmt" ]; then sleep "${STUB_HOLD:-0}"; printf 200; exit 0; fi
# iso <epoch> — RFC3339 UTC on GNU or BSD date.
iso() { date -u -d "@$1" +%Y-%m-%dT%H:%M:%S.123Z 2>/dev/null || date -u -r "$1" +%Y-%m-%dT%H:%M:%S.123Z; }
case "$url" in
  */v1/services/srv-test)
    # The service names its workspace, unless STUB_NO_OWNER is set (w6/354),
    # and its plan when STUB_PLAN is set.
    if [ -n "${STUB_NO_OWNER:-}" ]; then body='{"id":"srv-test"}'; else body='{"id":"srv-test","ownerId":"tea-canary"}'; fi
    if [ -n "${STUB_PLAN:-}" ]; then body="${body%\}},\"serviceDetails\":{\"plan\":\"$STUB_PLAN\"}}"; fi
    ;;
  */v1/logs*)
    # bex-api refuses a log read that names no workspace, as Render's does (w6/354).
    if [[ $data != *" ownerId=tea-canary "* ]]; then
      printf '%s' '{"message":"ownerId is required"}' >"${out:-/dev/stdout}"
      exit 0
    fi
    # The probe's own line, plus STUB_REQ_GAPS: space-separated seconds between
    # earlier requests from a repeating caller, newest first, that calls itself
    # STUB_REQ_UA and comes from the addresses in STUB_REQ_IPS in turn.
    now=$(date -u +%s)
    body='{"logs":[{"message":"requestID=\"r\" responseTimeMS=1","timestamp":"'"$(iso "$now")"'","labels":[{"name":"path","value":"/bexProbe/'"${STUB_NONCE_ANY:-x}"'"}]}'
    t=$((now - 30))
    read -ra ips <<<"$STUB_REQ_IPS"
    i=0
    for gap in ${STUB_REQ_GAPS:-}; do
      body+=',{"message":"clientIP=\"'"${ips[i++ % ${#ips[@]}]}"'\" requestID=\"q\" responseTimeMS=1 userAgent=\"'"${STUB_REQ_UA-UptimeMonitor/1.0}"'\"","timestamp":"'"$(iso "$t")"'","labels":[{"name":"path","value":"/"}]}'
      t=$((t - gap))
    done
    body+=']}'
    ;;
  */v1/metrics/*) body='[{"values":[{"value":1}]}]' ;;
  */events*)
    n=$(($(cat "$STUB_STATE" 2>/dev/null || echo 0) + 1))
    echo "$n" >"$STUB_STATE"
    if [ "$n" -le "${STUB_EVENTS_FAIL:-0}" ] && [ -n "${STUB_EVENTS_FAIL_BODY:-}" ]; then
      # w4/705: an answer that is not an events list (an edge's error page).
      body="$STUB_EVENTS_FAIL_BODY"
    elif [ "$n" -le "${STUB_EVENTS_FAIL:-0}" ]; then
      # w4/704: a read that never completes, as curl reports one.
      echo "curl: (28) Operation timed out after 60001 milliseconds with 0 bytes received" >&2
      exit 28
    elif [ "$n" -le "${STUB_EVENTS_EMPTY:-0}" ]; then
      body='[]'
    elif [ -n "${STUB_OLD_API:-}" ] && [[ $data == *" includeBexEvents="* ]]; then
      body='{"message":"unsupported query parameter \"includeBexEvents\" for list-events"}'
    elif [ -z "${STUB_OLD_API:-}" ] && [ "$STUB_EVENT_TYPE" = service_woken ] && [[ $data != *" includeBexEvents=true "* ]]; then
      body='[]'
    else
      body='[{"event":{"type":"'"$STUB_EVENT_TYPE"'","timestamp":"'"$(date -u +%Y-%m-%dT%H:%M:%SZ)"'"}}]'
    fi
    ;;
  *) body='{}' ;;
esac
printf '%s' "$body" >"${out:-/dev/stdout}"
STUB
chmod +x "$tmp/bin/curl"

# Cases that want a fast (under-threshold) answer pass BEX_CANARY_WAKE_THRESHOLD=5:
# the stub's own startup can push a 0s hold across a 1s threshold.
# The stub's callers come from $caller_net, and no output may hold an address of it.
caller_net=203.0.113.
# run <label> <want-rc> <needle> VAR=value… — runs the probe with the stub.
run() {
  local label="$1" want="$2" needle="$3" out got
  shift 3
  rm -f "$tmp/state"
  set +e
  out="$(env PATH="$tmp/bin:$PATH" STUB_STATE="$tmp/state" \
    BEX_CANARY_API_KEY=token BEX_CANARY_SERVICE_ID=srv-test \
    BEX_CANARY_URL=https://canary.example BEX_CANARY_REQUIRE_NONCE=0 \
    BEX_CANARY_WAKE_THRESHOLD=1 BEX_CANARY_POLL_INTERVAL=1 \
    STUB_REQ_IPS="${caller_net}7" "$@" bash "$SCRIPT" 2>&1)"
  got=$?
  set -e
  if [ "$got" -ne "$want" ]; then
    echo "FAIL: $label — exit $got, want $want: $out" >&2
    fails=$((fails + 1))
  elif ! grep -qF "$needle" <<<"$out"; then
    echo "FAIL: $label — output lacks '$needle': $out" >&2
    fails=$((fails + 1))
  elif grep -qF "$caller_net" <<<"$out"; then
    echo "FAIL: $label — output names a caller's address: $out" >&2
    fails=$((fails + 1))
  else
    echo "ok: $label"
  fi
}

# #134: one held 200 is a wake; its service_woken lands after the first read.
run "held 200 counts as a wake and polls for service_woken" 0 "ok: service_woken" \
  STUB_HOLD=1 STUB_EVENTS_EMPTY=1 STUB_EVENT_TYPE=service_woken BEX_CANARY_WOKEN_BUDGET=10
# A wake whose projection never records it is still the failure it always was.
run "held 200 with no service_woken fails" 6 "no service_woken since" \
  STUB_HOLD=1 STUB_EVENTS_EMPTY=99 STUB_EVENT_TYPE=service_woken BEX_CANARY_WOKEN_BUDGET=2
# A fast answer polls too, so a late-landing event is not a false red.
run "fast 200 polls for a recent event" 0 "ok: newest event" \
  STUB_HOLD=0 BEX_CANARY_WAKE_THRESHOLD=5 STUB_EVENTS_EMPTY=1 STUB_EVENT_TYPE=server_available BEX_CANARY_WOKEN_BUDGET=10
run "fast 200 with an empty feed fails after polling" 6 "after 2s of polling" \
  STUB_HOLD=0 BEX_CANARY_WAKE_THRESHOLD=5 STUB_EVENTS_EMPTY=99 STUB_EVENT_TYPE=x BEX_CANARY_WOKEN_BUDGET=2

# w4/676: an uptime check every 60s keeps the fixture awake, so its feed is
# empty by design — name the caller (exit 7) instead of blaming the feed.
every60="$(printf '60 %.0s' $(seq 1 62))"
run "fast 200, empty feed, a caller every 60s is held awake" 7 \
  "held awake by UptimeMonitor/1.0 every 60s" \
  STUB_HOLD=0 BEX_CANARY_WAKE_THRESHOLD=5 STUB_EVENTS_EMPTY=99 STUB_EVENT_TYPE=x BEX_CANARY_WOKEN_BUDGET=1 \
  STUB_REQ_GAPS="$every60"
# The output is public: it counts the addresses that called and names none.
run "held awake, each address is counted once" 7 \
  "(62 requests besides this probe's, from 3 address(es)," \
  STUB_HOLD=0 BEX_CANARY_WAKE_THRESHOLD=5 STUB_EVENTS_EMPTY=99 STUB_EVENT_TYPE=x BEX_CANARY_WOKEN_BUDGET=1 \
  STUB_REQ_GAPS="$every60" STUB_REQ_IPS="${caller_net}7 ${caller_net}8 ${caller_net}9"
# The caller chooses that name, and the output reaches a run's log and an
# issue: it prints in plain characters only, cut to 80.
held_as() { # <label> <needle> <userAgent>
  run "$1" 7 "$2" STUB_HOLD=0 BEX_CANARY_WAKE_THRESHOLD=5 STUB_EVENTS_EMPTY=99 STUB_EVENT_TYPE=x \
    BEX_CANARY_WOKEN_BUDGET=1 STUB_REQ_GAPS="$every60" STUB_REQ_UA="$3"
}
held_as "a caller's name prints in plain characters" \
  "held awake by error titlexy every 60s" '##[error title=x]y'
held_as "a caller's name keeps its product, version and comment" \
  "held awake by Mozilla/5.0 (compatible; Up-Time_Bot/2.0; +https://example.com/bot) every" \
  'Mozilla/5.0 (compatible; Up-Time_Bot/2.0; +https://example.com/bot)'
held_as "a caller's name is cut to 80 characters" \
  "held awake by $(printf 'a%.0s' $(seq 1 80)) every" "$(printf 'a%.0s' $(seq 1 300))"
held_as "a caller without a name is still reported" \
  "held awake by unknown every 60s" ''
# A paid fixture never sleeps: say so (exit 9), even with a caller every 60s,
# rather than blaming the caller; on free, the caller is still named.
run "fast 200, empty feed, a fixture on a paid plan is named" 9 \
  "is on the starter plan, which never hibernates" \
  STUB_HOLD=0 BEX_CANARY_WAKE_THRESHOLD=5 STUB_EVENTS_EMPTY=99 STUB_EVENT_TYPE=x BEX_CANARY_WOKEN_BUDGET=1 \
  STUB_REQ_GAPS="$every60" STUB_PLAN=starter
run "fast 200, empty feed, a free fixture held by a caller is still exit 7" 7 \
  "held awake by UptimeMonitor/1.0" \
  STUB_HOLD=0 BEX_CANARY_WAKE_THRESHOLD=5 STUB_EVENTS_EMPTY=99 STUB_EVENT_TYPE=x BEX_CANARY_WOKEN_BUDGET=1 \
  STUB_REQ_GAPS="$every60" STUB_PLAN=free
run "a paid fixture with a recent event still passes" 0 "ok: newest event" \
  STUB_HOLD=0 BEX_CANARY_WAKE_THRESHOLD=5 STUB_EVENTS_EMPTY=1 STUB_EVENT_TYPE=server_available BEX_CANARY_WOKEN_BUDGET=10 \
  STUB_PLAN=starter
# A caller that began 20 min into the window left an idle stretch before it.
run "fast 200, empty feed, a caller that started late is a stall" 6 "no event in the last" \
  STUB_HOLD=0 BEX_CANARY_WAKE_THRESHOLD=5 STUB_EVENTS_EMPTY=99 STUB_EVENT_TYPE=x BEX_CANARY_WOKEN_BUDGET=1 \
  STUB_REQ_GAPS="$(printf '60 %.0s' $(seq 1 40))"
# Only the probe's own request and no events: nothing held it awake, so a real stall.
run "fast 200, empty feed, no other requests is a stall" 6 "no event in the last" \
  STUB_HOLD=0 BEX_CANARY_WAKE_THRESHOLD=5 STUB_EVENTS_EMPTY=99 STUB_EVENT_TYPE=x BEX_CANARY_WOKEN_BUDGET=1
# A 20-minute gap should have let it hibernate; no service_hibernated is a stall.
run "fast 200, empty feed, a 20-minute gap is a stall" 6 "no event in the last" \
  STUB_HOLD=0 BEX_CANARY_WAKE_THRESHOLD=5 STUB_EVENTS_EMPTY=99 STUB_EVENT_TYPE=x BEX_CANARY_WOKEN_BUDGET=1 \
  STUB_REQ_GAPS="60 60 1200 60 60"

# w4/704: one events read that fails to complete is retried inside the budget,
# on both stage-4 paths, instead of failing the run as a stalled feed.
run "held 200, one failed events read is retried" 0 "ok: service_woken" \
  STUB_HOLD=1 STUB_EVENTS_FAIL=1 STUB_EVENTS_EMPTY=1 STUB_EVENT_TYPE=service_woken BEX_CANARY_WOKEN_BUDGET=10
run "fast 200, one failed events read is retried" 0 "ok: newest event" \
  STUB_HOLD=0 BEX_CANARY_WAKE_THRESHOLD=5 STUB_EVENTS_FAIL=1 STUB_EVENTS_EMPTY=1 STUB_EVENT_TYPE=server_available BEX_CANARY_WOKEN_BUDGET=10
# A read that never answers in the budget is its own failure (8) and quotes curl.
run "fast 200, an events read that never answers exits 8" 8 "curl: (28) Operation timed out" \
  STUB_HOLD=0 BEX_CANARY_WAKE_THRESHOLD=5 STUB_EVENTS_FAIL=99 STUB_EVENT_TYPE=x BEX_CANARY_WOKEN_BUDGET=2
run "held 200, an events read that never answers exits 8" 8 "never answered" \
  STUB_HOLD=1 STUB_EVENTS_FAIL=99 STUB_EVENT_TYPE=service_woken BEX_CANARY_WOKEN_BUDGET=2
# Reads that fail and then answer with a stalled feed are still a stall (6).
run "fast 200, failed reads then a stalled feed is still 6" 6 "no event in the last" \
  STUB_HOLD=0 BEX_CANARY_WAKE_THRESHOLD=5 STUB_EVENTS_FAIL=1 STUB_EVENTS_EMPTY=99 STUB_EVENT_TYPE=x BEX_CANARY_WOKEN_BUDGET=2

# w4/705: an answer that is not an events list is a failed read too, not a jq
# crash under set -e that the workflow labels "3/4 metrics" (exit 5).
html502='<html><head><title>502 Bad Gateway</title></head></html>'
run "held 200, one HTML error page is retried" 0 "ok: service_woken" \
  STUB_HOLD=1 STUB_EVENTS_FAIL=1 STUB_EVENTS_FAIL_BODY="$html502" STUB_EVENTS_EMPTY=1 \
  STUB_EVENT_TYPE=service_woken BEX_CANARY_WOKEN_BUDGET=10
run "fast 200, an HTML error page on every read exits 8 naming it" 8 \
  "not an events list: <html><head><title>502 Bad Gateway" \
  STUB_HOLD=0 BEX_CANARY_WAKE_THRESHOLD=5 STUB_EVENTS_FAIL=99 STUB_EVENTS_FAIL_BODY="$html502" \
  STUB_EVENT_TYPE=x BEX_CANARY_WOKEN_BUDGET=2
# A JSON error body is a failed read as well; the feed that answers after it
# and stays empty is still the stall (6), not an unreachable feed (8).
run "fast 200, a JSON error body then a stalled feed is still 6" 6 "no event in the last" \
  STUB_HOLD=0 BEX_CANARY_WAKE_THRESHOLD=5 STUB_EVENTS_FAIL=1 STUB_EVENTS_FAIL_BODY='{"message":"internal error"}' \
  STUB_EVENTS_EMPTY=99 STUB_EVENT_TYPE=x BEX_CANARY_WOKEN_BUDGET=2

# w22/m984: the read asks for bex's service_woken with includeBexEvents=true,
# and a bex-api from before then, which refuses the parameter by name, is read
# again without it rather than failing every read of the budget.
run "held 200, an API that refuses includeBexEvents is read without it" 0 "ok: service_woken" \
  STUB_HOLD=1 STUB_OLD_API=1 STUB_EVENT_TYPE=service_woken BEX_CANARY_WOKEN_BUDGET=10

# w6/354: every log read names the canary service's workspace, read from the
# service; a service read that never names it fails stage 2 saying so.
run "a service that names no workspace fails stage 2 naming it" 4 "never named the service's workspace" \
  STUB_HOLD=0 BEX_CANARY_WAKE_THRESHOLD=5 STUB_NO_OWNER=1 BEX_CANARY_LOG_BUDGET=2

[ "$fails" -eq 0 ] || exit 1
echo "PASS: tenant-view-liveness stage 4"

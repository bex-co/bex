#!/usr/bin/env bash
# Self-test for scripts/alerts-unowned.sh (w9/m1171 t003, ADR130 D5): on
# recorded Alertmanager v2 JSON and a temporary board, the script prints
# exactly the alerts firing for a day that no silence, open or blocked board
# item, or allowlist entry owns, and an unreadable source is an error, never
# "nothing unowned". Every alert name and id here is fake.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
SCRIPT="$here/alerts-unowned.sh"
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
NOW="2026-12-14T12:00:00Z"
TENANT_NS="tea-0000000000000000fake"
fails=0

# alert <name> <severity> <startsAt> <silencedBy,...> <extra-labels-json> [annotations-json] [inhibitedBy,...]
# — one element of GET /api/v2/alerts.
alert() {
  local ann="${6:-}"; [ -n "$ann" ] || ann='{}'
  jq -nc --arg n "$1" --arg sev "$2" --arg at "$3" --arg sil "$4" --argjson extra "$5" \
    --argjson ann "$ann" --arg inh "${7:-}" '
    def ids: split(",") | map(select(. != ""));
    {annotations: ({summary: "Fake summary for \($n)"} + $ann),
     endsAt: "2026-12-14T12:04:00.000Z",
     fingerprint: ([$n | explode[] | . % 16 | tostring] | join("") | .[0:16]),
     receivers: [{name: "platform-digest"}],
     startsAt: $at,
     status: {inhibitedBy: ($inh | ids), silencedBy: ($sil | ids),
              state: (if ($sil | ids | length) > 0 then "suppressed" else "active" end)},
     updatedAt: "2026-12-14T11:59:30.000Z",
     generatorURL: "http://prometheus-server.monitoring.svc/graph?g0.expr=fake",
     labels: ({alertname: $n, severity: $sev} + $extra)}'
}
# silence <id> <state> <alertname> <comment> — one element of GET /api/v2/silences.
silence() {
  jq -nc --arg id "$1" --arg st "$2" --arg n "$3" --arg c "$4" '
    {id: $id, status: {state: $st}, updatedAt: "2026-12-08T10:00:00.000Z",
     matchers: [{name: "alertname", value: $n, isRegex: false, isEqual: true}],
     startsAt: "2026-12-08T10:00:00.000Z",
     endsAt: (if $st == "expired" then "2026-12-10T10:00:00.000Z" else "2026-12-30T10:00:00.000Z" end),
     createdBy: "fake-operator", comment: $c}'
}
S1=00000000-0000-4000-8000-000000000001
S2=00000000-0000-4000-8000-000000000002
S3=00000000-0000-4000-8000-000000000003
S4=00000000-0000-4000-8000-000000000004

base="$tmp/base"; mkdir -p "$base"
{
  alert FakeUnownedWarning warning 2026-12-10T08:00:00.123Z "" '{"namespace":"bex-system","deployment":"fake-api"}' \
    '{"runbook_url":"https://example.invalid/runbooks/fake-unowned","description":"The url wins. Runbook: docs/not-this.md"}'
  alert FakeDescRunbook warning 2026-12-12T09:15:00Z "" '{"job":"fake-job"}' \
    '{"description":"Fake thing broke. (Runbook: docs/runbooks/fake-thing.md)."}'
  alert FakeSilencedWithItem warning 2026-12-09T00:00:00.000Z "$S1" '{}'
  alert FakeSilencedWithPath warning 2026-12-09T00:00:00.000Z "$S4" '{}'
  alert FakeSilencedNoItem warning 2026-12-09T00:00:00.000Z "$S2" '{}'
  alert FakeBoardOwnsSilenced warning 2026-12-09T00:00:00.000Z "$S2" '{}'
  alert FakeExpiredSilence warning 2026-12-09T00:00:00.000Z "$S3" '{}'
  alert FakeOwnedByOpenItem critical 2026-12-09T00:00:00.000Z "" '{}'
  alert FakeOwnedByBlockedItem warning 2026-12-09T00:00:00.000Z "" '{}'
  alert FakeOnlyInDoneItem warning 2026-12-09T00:00:00.000Z "" '{}'
  alert Watchdog none 2026-11-01T00:00:00.000Z "" '{}'
  alert FakeYoungWarning warning 2026-12-13T13:00:00.000Z "" '{}'
  alert FakeTwoInstances warning 2026-12-12T00:00:00.000Z "" '{"namespace":"ns-b"}'
  alert FakeTwoInstances warning 2026-12-11T07:30:00.000+01:00 "" '{"namespace":"ns-a"}'
  alert FakeTenantLabel warning 2026-12-12T00:00:00.000Z "" "{\"namespace\":\"$TENANT_NS\",\"pod\":\"$TENANT_NS-web-5d8f7-x2v9q\"}"
  alert FakeInhibited warning 2026-12-09T00:00:00.000Z "" '{}' '' 0123456789abcdef
} | jq -s . >"$base/alerts.json"
{
  silence "$S1" active FakeSilencedWithItem "Owned by w9/m1171 (fake fix in flight)"
  silence "$S2" active FakeSilencedNoItem "acknowledged by w9; fix after m1171"
  silence "$S3" expired FakeExpiredSilence "owned by w9/m1171"
  silence "$S4" active FakeSilencedWithPath "tracked: .pm/w34-routine/012.md"
} | jq -s . >"$base/silences.json"

board="$tmp/board"
mkdir -p "$board/.pm/w99/m9001" "$board/.pm/w99/blocked/m9002" "$board/.pm/w99/done"
printf '# m9001 — Fake open milestone\n\nOwns FakeOwnedByOpenItem and FakeBoardOwnsSilenced.\n' >"$board/.pm/w99/m9001/README.md"
printf '# m9002 — Fake blocked milestone\n\nWaits on FakeOwnedByBlockedItem.\n' >"$board/.pm/w99/blocked/m9002/README.md"
printf '# 901 — Fake done note\n\nFixed FakeOnlyInDoneItem.\n' >"$board/.pm/w99/done/901.md"

# Stubs: kubectl answers only port-forward (public_log.py's cluster reads fail,
# so PUBLIC_LOG_KEY keys the hashes) and records its pid; curl serves the
# fixtures. Both log their arguments.
stub="$tmp/stub"; mkdir -p "$stub"
cat >"$stub/kubectl" <<'K'
#!/usr/bin/env bash
echo "kubectl $*" >>"${STUB_LOG:-/dev/null}"
case " $* " in *" port-forward "*) ;; *) exit 1 ;; esac
if [ -n "${STUB_PF_ERROR:-}" ]; then echo "$STUB_PF_ERROR" >&2; exit 1; fi
if [ -n "${STUB_PID_FILE:-}" ]; then echo $$ >"$STUB_PID_FILE"; fi
echo "Forwarding from 127.0.0.1:4$RANDOM -> 9093"
exec sleep 300
K
cat >"$stub/curl" <<'C'
#!/usr/bin/env bash
echo "curl $*" >>"${STUB_LOG:-/dev/null}"
if [ -n "${STUB_CURL_FAIL:-}" ]; then echo "curl: (7) Failed to connect: stub refused" >&2; exit 7; fi
case "$*" in
  *"/api/v2/alerts?"*) cat "$STUB_FIXTURES/alerts.json" ;;
  *"/api/v2/silences"*) cat "$STUB_FIXTURES/silences.json" ;;
  *) exit 22 ;;
esac
C
chmod +x "$stub/kubectl" "$stub/curl"

out="" err="" rc=0
# run <fixture-dir> [VAR=value...] — the script on a fixture dir; sets out, err, rc.
run() {
  local dir="$1"; shift
  set +e
  out="$(env PATH="$stub:$PATH" PUBLIC_LOG_KEY=fake-test-key BEX_ALERTS_NOW="$NOW" \
    BEX_ALERTS_PM_ROOT="$board" BEX_ALERTS_UNOWNED_MIN_AGE_HOURS= BEX_ALERTS_FIXTURE_DIR="$dir" \
    "$@" "$SCRIPT" 2>"$tmp/err")"
  rc=$?
  set -e
  err="$(cat "$tmp/err")"
}
ok() { echo "ok: $1"; }
fail() {
  printf 'FAIL: %s\n  exit %s\n  stdout:\n%s\n  stderr:\n%s\n' "$1" "$rc" "$out" "$err" >&2
  fails=$((fails + 1))
}
# Here-strings, not pipes: grep -q exits at its first match, and under pipefail
# the printf it leaves behind can die of SIGPIPE, so a match read as a miss
# (scripts (test) on 243b61c901).
has_line() { grep -qxF -- "$1" <<<"$out"; }
has_name() { printf '%s\n' "$out" | awk -v n="$1" '$1 == n { f = 1 } END { exit !f }'; }
check() { if "${@:2}"; then ok "$1"; else fail "$1"; fi; }
printed() { [ "$rc" -eq 0 ] && has_name "$1"; }
not_printed() { [ "$rc" -eq 0 ] && ! has_name "$1"; }
unreadable() { [ "$rc" -eq 2 ] && [ -z "$out" ] && grep -qF "UNREADABLE: $1" <<<"$err"; }

run "$base"
base_out="$out"
check "unowned warning: severity, instances, since, labels and runbook_url" \
  has_line "FakeUnownedWarning severity=warning instances=1 since=2026-12-10T08:00:00Z labels=deployment=fake-api,namespace=bex-system runbook=https://example.invalid/runbooks/fake-unowned"
check "runbook read from the description's Runbook: reference" \
  has_line "FakeDescRunbook severity=warning instances=1 since=2026-12-12T09:15:00Z labels=job=fake-job runbook=docs/runbooks/fake-thing.md"
check "active silence naming w9/m1171 owns the alert" not_printed FakeSilencedWithItem
check "active silence naming a .pm/w34-routine/012.md path owns the alert" not_printed FakeSilencedWithPath
check "active silence naming no .pm id does not own the alert" \
  has_line "FakeSilencedNoItem severity=warning instances=1 since=2026-12-09T00:00:00Z labels=- runbook=-"
check "silence naming no .pm id, but an open item names the alert: owned" not_printed FakeBoardOwnsSilenced
check "expired silence naming a .pm id does not own the alert" printed FakeExpiredSilence
check "open board item owns the alert" not_printed FakeOwnedByOpenItem
check "blocked board item owns the alert" not_printed FakeOwnedByBlockedItem
check "done board item does not own the alert" printed FakeOnlyInDoneItem
check "allowlisted Watchdog is not printed" not_printed Watchdog
check "alert firing for 23h is not considered at the 24h default" not_printed FakeYoungWarning
check "inhibited alert is left to the alert inhibiting it" not_printed FakeInhibited
check "two instances are one line with the earlier start (and its labels)" \
  has_line "FakeTwoInstances severity=warning instances=2 since=2026-12-11T06:30:00Z labels=namespace=ns-a runbook=-"
tenant_ok() {
  [ "$rc" -eq 0 ] && ! grep -qF "0000000000000000fake" <<<"$out" \
    && grep -q '^FakeTenantLabel severity=warning instances=1 since=2026-12-12T00:00:00Z labels=namespace=ws#[0-9a-f]\{6\},pod=ws#[0-9a-f]\{6\}~[0-9a-f]\{6\} runbook=-$' <<<"$out"
}
check "a tenant id in a label is hashed, never printed" tenant_ok
names_exact() {
  [ "$(printf '%s\n' "$out" | awk '{ print $1 }' | tr '\n' ' ')" = "FakeDescRunbook FakeExpiredSilence FakeOnlyInDoneItem FakeSilencedNoItem FakeTenantLabel FakeTwoInstances FakeUnownedWarning " ]
}
check "exactly the unowned alerts are printed, sorted by alertname" names_exact
check "stderr summarises the classification" \
  grep -qxF "alerts-unowned: 14 firing for 24h+: 2 owned by a silence, 3 by a board item, 1 allowlisted, 8 unowned (7 line(s)); 1 firing under 24h not considered" <<<"$err"

run "$base" BEX_ALERTS_UNOWNED_MIN_AGE_HOURS=1
check "BEX_ALERTS_UNOWNED_MIN_AGE_HOURS=1 considers the 23h alert" \
  has_line "FakeYoungWarning severity=warning instances=1 since=2026-12-13T13:00:00Z labels=- runbook=-"

broken="$tmp/broken"
reset_broken() { rm -rf "$broken"; cp -R "$base" "$broken"; }
reset_broken; rm "$broken/alerts.json"; run "$broken"
check "missing alerts.json is unreadable, not quiet" unreadable "alerts.json is missing"
reset_broken; printf '[{"id": ' >"$broken/silences.json"; run "$broken"
check "malformed silences.json is unreadable" unreadable "silences.json is not one JSON array"
reset_broken; printf '{"data":[]}' >"$broken/alerts.json"; run "$broken"
check "alerts.json that is not an array is unreadable" unreadable "alerts.json is not one JSON array"
reset_broken; jq '.[0].startsAt = "yesterday"' "$base/alerts.json" >"$broken/alerts.json"; run "$broken"
check "an unparseable startsAt is unreadable, not a dropped alert" unreadable "alerts.json or silences.json is not Alertmanager v2 API output"
mkdir -p "$tmp/no-board"; run "$base" BEX_ALERTS_PM_ROOT="$tmp/no-board"
check "pm-search failing is unreadable (an unread board would make all unowned)" unreadable "pm-search failed for"

owned="$tmp/owned"; mkdir -p "$owned"
jq '[.[] | select(.labels.alertname | IN("Watchdog", "FakeSilencedWithItem", "FakeOwnedByOpenItem", "FakeYoungWarning"))]' \
  "$base/alerts.json" >"$owned/alerts.json"
cp "$base/silences.json" "$owned/silences.json"
run "$owned"
nothing_unowned() { [ "$rc" -eq 0 ] && [ -z "$out" ] && grep -qF ", 0 unowned (0 line(s))" <<<"$err"; }
check "nothing unowned: exit 0 and empty stdout" nothing_unowned

# Live path (no fixture dir): the reads go through port-forward, never the
# apiserver service proxy (refused by the monitoring NetworkPolicy, #99); the
# alerts read leaves inhibited alerts out; no port-forward outlives the script.
touch "$tmp/kubeconfig"
# forward_gone <pid-file> — the stub port-forward that wrote it is no longer running.
forward_gone() {
  local pid
  pid="$(cat "$1" 2>/dev/null || true)"
  [ -n "$pid" ] || return 1
  for _ in $(seq 1 20); do kill -0 "$pid" 2>/dev/null || return 0; sleep 0.1; done
  kill "$pid" 2>/dev/null || true
  return 1
}
live() { # [VAR=value...]
  : >"$tmp/stub.log"; rm -f "$tmp/pf.pid"
  run "" KUBECONFIG="$tmp/kubeconfig" STUB_LOG="$tmp/stub.log" STUB_PID_FILE="$tmp/pf.pid" STUB_FIXTURES="$base" "$@"
}
live
live_ok() {
  [ "$rc" -eq 0 ] && [ -n "$out" ] && [ "$out" = "$base_out" ] \
    && grep -qF "kubectl -n monitoring --request-timeout=20s port-forward --address 127.0.0.1 svc/prometheus-alertmanager :9093" "$tmp/stub.log" \
    && ! grep -qF -- "--raw" "$tmp/stub.log" \
    && grep -q '^curl .*http://127\.0\.0\.1:[0-9]*/api/v2/alerts?.*inhibited=false' "$tmp/stub.log" \
    && grep -q '^curl .*http://127\.0\.0\.1:[0-9]*/api/v2/silences' "$tmp/stub.log" \
    && forward_gone "$tmp/pf.pid"
}
check "live reads go through port-forward, leave inhibited out, and stop the forward" live_ok
live KUBECONFIG="$tmp/no-such-kubeconfig"
check "live without a readable kubeconfig is unreadable" unreadable "no readable kubeconfig"
live STUB_PF_ERROR="error: forbidden by stub"
check "port-forward failure is unreadable and names the error" unreadable "Alertmanager port-forward failed: error: forbidden by stub"
live STUB_CURL_FAIL=1
curl_failed() { unreadable "GET /api/v2/alerts from Alertmanager failed: curl: (7)" && forward_gone "$tmp/pf.pid"; }
check "failed HTTP read is unreadable, and the forward is still stopped" curl_failed

if [ "$fails" -ne 0 ]; then echo "FAIL: $fails case(s)" >&2; exit 1; fi
echo "PASS: alerts-unowned.sh"

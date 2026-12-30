#!/usr/bin/env bash
# Firing alerts that nothing owns (w9/m1171 t003; ADR130 D5 in
# docs/ADR130-registry-storage-ownership-and-capacity.md: "a warning that fires
# for a day becomes a board item"; docs/ADR010-observability.md § Three tiers,
# "Silences persist" and "Ownership rule"). Run by w9-routine's `alert-triage` routine
# (.pm/w9-routine/routine/README.md), which files one board note per line printed.
#
# Lists the alerts firing on production for at least
# BEX_ALERTS_UNOWNED_MIN_AGE_HOURS hours and prints those no one owns. An alert
# instance is owned when any of these holds:
#   1. silence:   one of the silences muting it is active and its comment names
#                 a .pm item id (w9/m1171, w9/160, w34-routine/012,
#                 w10/m1181/t002, or a .pm/w9-routine/m1171/README.md path);
#   2. board:     an open or blocked .pm item says so on a line of its own that
#                 holds nothing else: **Owns alert:** `<alertname>`, or several
#                 names with commas between them. An item that only mentions the
#                 alert does not own it (w9-routine/189), and finished work owns
#                 nothing. scripts/pm-search.py reads the lines;
#   3. allowlist: its alertname is owned by design (the table below).
# When it is not clear that an item owns an alert, the alert is printed.
#
# An instance no one owns is left out when its condition has ended and only the
# rule's `keep_firing_for` still holds it open (w9-routine/188): a refusal that
# lasted three hours stays in Alertmanager for 25 hours more, for the morning
# digest, and is not a warning that fires for a day. Prometheus says so itself:
# GET /api/v1/rules gives a held alert a `keepFiringSince`, and takes it away
# when the condition is true again. A rule with no `for` reports an event, not a
# condition (BexApiPanic: one panic is a bug to fix), so its held alert is still
# listed. So is an alert Prometheus does not list, whose condition is unknown.
#
# Output (stdout), one line per alertname with an unowned instance, sorted:
#   <alertname> severity=<s|-> instances=<n> since=<earliest startsAt>
#     labels=<k=v,... of the earliest instance, minus alertname/severity|-> runbook=<ref|->
# (one line; shown wrapped here). Every line passes through
# scripts/ops/lib/public_log.py, so no tenant id, node name or IP reaches it.
# Stderr carries one summary line, then one line for each alertname left out
# because an item owns it, naming the item, so that a reader can reject a wrong
# owner. Those names and ids are the public repository's own.
#
# Alertmanager and Prometheus are read through `kubectl port-forward`, never the
# API server's service proxy: the apiserver dials Pods from the control-plane
# host network, which `monitoring`'s deny-tenant-ingress refuses, so proxied
# reads time out (#99; scripts/ops/alerting-heartbeat.sh).
#
# Exit: 0 read everything (whether or not anything is unowned) · 2 unreadable
# input (UNREADABLE: no kubeconfig, port-forward or HTTP failure, a fixture
# missing or not JSON, pm-search failing) or unusable environment (UNUSABLE:
# missing tool, bad env value). An unreadable source is never "nothing firing".
#
# Env:
#   KUBECONFIG                        production kubeconfig (live mode); fetch it with
#                                     `bash scripts/ops/fetch-app-kubeconfig.sh <path outside the repo>`
#   BEX_ALERTS_UNOWNED_MIN_AGE_HOURS  hours an alert must have fired to count (default 24)
#   BEX_ALERTS_FIXTURE_DIR            self-test: read alerts.json and silences.json
#                                     (Alertmanager v2 API shapes) and rules.json
#                                     (Prometheus's /api/v1/rules) from here instead
#                                     of the cluster
#   BEX_ALERTS_NOW                    tests only: "now" as RFC3339 (default: current UTC time)
#   BEX_ALERTS_PM_ROOT                tests only: search this directory's .pm/ on disk
#                                     instead of origin/main (pm-search's default;
#                                     fetch first for a fresh board)
#   PUBLIC_LOG_KEY                    public_log.py's hash key (default: the cluster's
#                                     kube-system UID)
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source=scripts/ops/lib/port-forward.sh
. "$here/ops/lib/port-forward.sh"
FIXTURES="${BEX_ALERTS_FIXTURE_DIR:-}"
MIN_AGE_HOURS="${BEX_ALERTS_UNOWNED_MIN_AGE_HOURS:-24}"
NOW="${BEX_ALERTS_NOW:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}"
PM_ROOT="${BEX_ALERTS_PM_ROOT:-}"
AM_SVC="svc/prometheus-alertmanager"
AM_PORT=9093
PROM_SVC="svc/prometheus-server"
PROM_PORT=80
# Inhibited alerts are left out: the alert inhibiting each one is listed itself,
# and whoever owns that alert owns what it inhibits.
ALERTS_PATH="/api/v2/alerts?active=true&silenced=true&inhibited=false&unprocessed=false"
SILENCES_PATH="/api/v2/silences"
RULES_PATH="/api/v1/rules?type=alert"

# Alerts owned by design: firing is their normal state, or their owner is not
# the platform. A row here needs a reason a reviewer can check.
#   alertname                         reason
allowlist() {
  cat <<'EOF'
Watchdog                            always fires: the alert pipeline's heartbeat (ADR010 § Alerting heartbeat)
NodeDiskPressureRecovered           info, dashboard-only by design: a recovered DiskPressure episode stays visible for 6h
TenantCustomDomainCertNotReady      info: the tenant's own custom-domain DNS, surfaced to the tenant, not platform work
TenantCustomDomainCertExpiringSoon  info: the tenant's own custom-domain DNS, shown to the tenant once the certificate expires, not platform work
EOF
}

unusable() { echo "UNUSABLE: $*" >&2; exit 2; }
unreadable() { echo "UNREADABLE: $*" >&2; exit 2; }
for tool in jq python3; do command -v "$tool" >/dev/null || unusable "missing required command: $tool"; done
if [ -z "$FIXTURES" ]; then
  for tool in kubectl curl; do command -v "$tool" >/dev/null || unusable "missing required command: $tool"; done
fi
[[ "$MIN_AGE_HOURS" =~ ^(0|[1-9][0-9]*)(\.[0-9]+)?$ ]] \
  || unusable "BEX_ALERTS_UNOWNED_MIN_AGE_HOURS must be a number of hours, got '$MIN_AGE_HOURS'"

# epoch: an RFC3339 timestamp (fractional seconds, Z or ±hh:mm) in Unix seconds;
# anything else is an error, never a silently dropped alert.
# pmids: the .pm item ids a text names.
# shellcheck disable=SC2016 # jq source: its $ is jq's, not the shell's
JQ_DEFS='
def epoch:
  if type != "string" then error("timestamp \(tojson) is not a string") else . end
  | sub("\\.[0-9]+"; "")
  | if test("Z$") then fromdateiso8601
    else (capture("^(?<t>.+T[0-9:]+)(?<s>[+-])(?<h>[0-9]{2}):(?<m>[0-9]{2})$")
          // error("timestamp \(tojson) is not RFC3339")) as $c
      | ($c.t + "Z" | fromdateiso8601)
        - (if $c.s == "+" then 1 else -1 end) * (($c.h | tonumber) * 3600 + ($c.m | tonumber) * 60)
    end;
def pmids: [scan("(?:^|[^A-Za-z0-9])(w[0-9]+(?:-[a-z0-9]+)*/(?:m[0-9]+|[0-9]{3,}))(?=$|[^A-Za-z0-9])") | .[0]];
def oneword: tostring | gsub("\\s+"; "_");
'

work="$(mktemp -d)"
cleanup() {
  pf_stop_all
  rm -rf "$work"
}
trap cleanup EXIT

jq -n --arg t "$NOW" "$JQ_DEFS"' $t | epoch' >/dev/null 2>&1 \
  || unusable "BEX_ALERTS_NOW must be an RFC3339 time, got '$NOW'"

am_url="" prom_url=""
if [ -z "$FIXTURES" ]; then
  if [ -z "${KUBECONFIG:-}" ] || [ ! -r "$KUBECONFIG" ]; then
    unreadable "no readable kubeconfig: set KUBECONFIG to production's (bash scripts/ops/fetch-app-kubeconfig.sh <path outside the repo>)"
  fi
  PF_TIMEOUT=20 pf_start kubectl -n monitoring --request-timeout=20s -- "$AM_SVC" "$AM_PORT" \
    || unreadable "Alertmanager port-forward failed: $pf_error"
  am_url="http://$pf_addr"
  PF_TIMEOUT=20 pf_start kubectl -n monitoring --request-timeout=20s -- "$PROM_SVC" "$PROM_PORT" \
    || unreadable "Prometheus port-forward failed: $pf_error"
  prom_url="http://$pf_addr"
fi

# read_json <source> <base-url> <api-path> <file> <jq-test> <expected> — the
# source's answer (or the fixture file) in $work/<file>. Anything but one JSON
# value that passes the jq test is unreadable: it is not <expected>.
read_json() {
  local dest="$work/$4"
  if [ -n "$FIXTURES" ]; then
    cp "$FIXTURES/$4" "$dest" 2>/dev/null || unreadable "$4 is missing from BEX_ALERTS_FIXTURE_DIR"
  else
    curl -sS --fail --max-time 20 "$2$3" >"$dest" 2>"$work/curl.err" \
      || unreadable "GET ${3%%\?*} from $1 failed: $(head -1 "$work/curl.err")"
  fi
  jq -se "length == 1 and (.[0] | $5)" "$dest" >/dev/null 2>&1 || unreadable "$4 is not $6"
}
array="one JSON array (Alertmanager v2 API output)"
read_json Alertmanager "$am_url" "$ALERTS_PATH" alerts.json 'type == "array"' "$array"
read_json Alertmanager "$am_url" "$SILENCES_PATH" silences.json 'type == "array"' "$array"
read_json Prometheus "$prom_url" "$RULES_PATH" rules.json \
  '.status == "success" and ([.data.groups[].rules[]] | length > 0)' "Prometheus's alerting rules (/api/v1/rules output)"

# Classify every firing instance by the silence and allowlist rules, and what is
# left by whether it is only held open; the board rule needs pm-search, so it
# runs below on what is still unowned. An alert is matched by its whole label
# set, which Prometheus sends to Alertmanager unchanged. `items` names the .pm
# items that own the instance.
allow_json="$(allowlist | awk '{ print $1 }' | jq -R . | jq -sc .)"
jq -n --slurpfile a "$work/alerts.json" --slurpfile s "$work/silences.json" --slurpfile r "$work/rules.json" \
  --argjson allow "$allow_json" --arg now "$NOW" --argjson minh "$MIN_AGE_HOURS" "$JQ_DEFS"'
  ($now | epoch) as $now
  | [$r[0].data.groups[].rules[] | select(.duration > 0) | .alerts[] | select(.keepFiringSince) | .labels] as $ended
  | ($s[0] | map({key: (.id | tostring), value: .}) | from_entries) as $silence
  | [$a[0][]
      | select(.status.state == "active" or .status.state == "suppressed")
      | select((.status.inhibitedBy // []) | length == 0)] as $firing
  | {firing: ($firing | length),
     considered: [$firing[]
       | (.startsAt | epoch) as $start
       | select($now - $start >= $minh * 3600)
       | (.labels.alertname // "-" | oneword) as $name
       | [(.status.silencedBy // [])[] | $silence[tostring] // {}
          | select(.status.state == "active") | .comment // "" | tostring | pmids[]] as $items
       | {name: $name, start: $start,
          severity: (.labels.severity // "-" | oneword),
          labels: ([.labels | to_entries[] | select(.key != "alertname" and .key != "severity")]
                   | sort_by(.key) | map("\(.key)=\(.value | oneword)") | join(",")
                   | if . == "" then "-" else . end),
          runbook: ((.annotations.runbook_url // "" | oneword) as $url
                    | if $url != "" then $url
                      else [.annotations.description // "" | tostring
                            | capture("Runbook:\\s*(?<r>\\S+)") | .r | sub("[.)]+$"; "")
                            | select(. != "")] | first // "-"
                      end),
          owner: (if any($allow[]; . == $name) then "allowlist"
                  elif $items != [] then "silence"
                  elif .labels as $l | any($ended[]; . == $l) then "ended"
                  else "unowned" end),
          items: $items}]}
' >"$work/classified.json" 2>"$work/jq.err" \
  || unreadable "alerts.json or silences.json is not Alertmanager v2 API output: $(head -1 "$work/jq.err")"

pm_args=(--open-only --json)
if [ -n "$PM_ROOT" ]; then pm_args+=(--root "$PM_ROOT" --rev WORKTREE); fi
board='{}' # {"<alertname>": ["<item id>", ...]}
if jq -e 'any(.considered[]; .owner == "unowned")' "$work/classified.json" >/dev/null; then
  python3 "$here/pm-search.py" "${pm_args[@]}" "Owns alert:" >"$work/board.json" 2>"$work/pm.err" \
    || unreadable "pm-search failed: $(head -1 "$work/pm.err")"
  board="$(jq -c '
    [.results[] | {id, alert: (.owns_alerts | arrays // error("no owns_alerts"))[]}]
    | group_by(.alert) | map({key: .[0].alert, value: map(.id)}) | from_entries
  ' "$work/board.json" 2>/dev/null)" || unreadable "pm-search answered without the alerts each item owns"
fi

jq --argjson board "$board" '
  .considered |= map($board[.name] as $items
    | if .owner == "unowned" and $items then .owner = "board" | .items = $items else . end)
' "$work/classified.json" >"$work/owned.json"

jq -r '
  [.considered[] | select(.owner == "unowned")] | group_by(.name)[]
  | length as $n | sort_by(.start, .labels) | .[0]
  | "\(.name) severity=\(.severity) instances=\($n) since=\(.start | floor | todate) labels=\(.labels) runbook=\(.runbook)"
' "$work/owned.json" >"$work/lines"
if [ -s "$work/lines" ]; then
  python3 "$here/ops/lib/public_log.py" <"$work/lines" >"$work/public" 2>"$work/redact.err" \
    || unreadable "public_log.py could not redact the output: $(head -1 "$work/redact.err")"
  cat "$work/public"
fi

jq -r --arg h "$MIN_AGE_HOURS" '
  .considered as $c
  | ([$c[] | select(.owner == "unowned") | .name] | unique | length) as $names
  | def count($o): [$c[] | select(.owner == $o)] | length;
  "alerts-unowned: \($c | length) firing for \($h)h+: \(count("silence")) owned by a silence, \(count("board")) by a board item, \(count("allowlist")) allowlisted, \(count("ended")) ended and only held open, \(count("unowned")) unowned (\($names) line(s)); \(.firing - ($c | length)) firing under \($h)h not considered"
  , ([$c[] | select(.owner == "silence" or .owner == "board")] | group_by([.name, .owner])[]
     | "alerts-unowned: \(.[0].name) is owned by \([.[].items[]] | unique | join(", ")) (\(.[0].owner))")
' "$work/owned.json" >&2

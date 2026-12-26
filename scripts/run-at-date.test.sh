#!/usr/bin/env bash
# Self-test for scripts/run-at-date.sh: it sets the clock to the date asked,
# runs the command, and always sets the clock back to the real time counted on
# the uptime, without touching this machine's clock (sudo, date and timedatectl
# are fakes that log what they were asked).
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
fails=0

mkdir -p "$tmp/bin"
cat >"$tmp/bin/sudo" <<'EOF'
#!/usr/bin/env bash
[ "$1" = -n ] || { echo "sudo without -n would ask for a password" >&2; exit 1; }
shift
exec "$@"
EOF
# Now is 1798300000 (2026-12-26T16:26:40Z); only the forms the script uses.
cat >"$tmp/bin/date" <<'EOF'
#!/usr/bin/env bash
case "$*" in
  "-u +%s") echo 1798300000 ;;
  "-u +%s.%N") echo 1798300000.250000000 ;;
  "-u -d 2027-01-31T23:50:00Z +%s") echo 1801439400 ;;
  "-u -s @"*) echo "set ${3#@}" >>"$CLOCK_LOG" ;;
  "-u +%Y-%m-%dT%H:%M:%SZ") echo 2026-12-26T16:26:40Z ;;
  -u\ -d\ *) echo "date: invalid date" >&2; exit 1 ;;
  *) echo "fake date: unexpected $*" >&2; exit 1 ;;
esac
EOF
cat >"$tmp/bin/timedatectl" <<'EOF'
#!/usr/bin/env bash
echo "ntp $2" >>"$CLOCK_LOG"
EOF
chmod +x "$tmp/bin/sudo" "$tmp/bin/date" "$tmp/bin/timedatectl"
export PATH="$tmp/bin:$PATH" CLOCK_LOG="$tmp/clock.log"
export RUN_AT_DATE_STATE="$tmp/state" RUN_AT_DATE_UPTIME="$tmp/uptime"

check() { # name, want, got
  if [ "$2" != "$3" ]; then
    echo "FAIL $1:" >&2
    printf '  want: %s\n  got:  %s\n' "$2" "$3" >&2
    fails=$((fails + 1))
  fi
}

run() { # the script's exit status, with the clock log and uptime reset
  : >"$CLOCK_LOG"
  echo "1000.00 4000.00" >"$RUN_AT_DATE_UPTIME"
  set +e
  bash "$here/run-at-date.sh" "$@" 2>"$tmp/err"
  status=$?
  set -e
}

# 60 days ahead: the command runs at that time, 100.5 s pass on the uptime,
# and the clock goes back to the real time plus those 100.5 s.
run +60d -- sh -c 'echo "1100.50 4100.00" >"$RUN_AT_DATE_UPTIME"; exit 3'
check "the command's exit status" 3 "$status"
check "+60d sets the clock 60 days on, then back" \
  "ntp false|set $((1798300000 + 60 * 86400))|set 1798300100.750|ntp true" "$(paste -sd'|' "$CLOCK_LOG")"
check "the kept real time is gone once the clock is back" absent "$([ -e "$RUN_AT_DATE_STATE" ] && echo present || echo absent)"

run 2027-01-31T23:50:00Z -- true
check "a UTC time" 0 "$status"
check "a UTC time sets that time" "ntp false|set 1801439400|set 1798300000.250|ntp true" "$(paste -sd'|' "$CLOCK_LOG")"

# A step cancelled while the clock was moved left the real time behind: restore
# sets the clock from it, and a second restore does nothing.
echo "1798300000.250 1000.00" >"$RUN_AT_DATE_STATE"
run restore
echo "1000.00 4000.00" >"$RUN_AT_DATE_UPTIME"
check "restore after a cancelled step" "set 1798300000.250|ntp true" "$(paste -sd'|' "$CLOCK_LOG")"
run restore
check "restore with the clock already right" "0|" "$status|$(paste -sd'|' "$CLOCK_LOG")"

# A date it cannot read changes nothing.
run tomorrow-ish -- true
check "an unreadable date" "2|" "$status|$(paste -sd'|' "$CLOCK_LOG")"

# A clock already moved is not moved again over the real time it keeps.
echo "1798300000.250 1000.00" >"$RUN_AT_DATE_STATE"
run +1d -- true
check "a second move while moved" "2|" "$status|$(paste -sd'|' "$CLOCK_LOG")"
rm -f "$RUN_AT_DATE_STATE"

run +60d true
check "no -- before the command" 2 "$status"

[ "$fails" -eq 0 ] || exit 1
echo "PASS run-at-date.sh"

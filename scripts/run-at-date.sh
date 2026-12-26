#!/usr/bin/env bash
# Copyright 2026.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.
#
# run-at-date.sh — run a command with this machine's clock at another date,
# and put the clock back.
#
# A test that hands a fixed date to code that reads the real clock passes until
# that date and fails from then on (ac79cb96e8, f37b0ceade, 48857129d8). Moving
# the machine's clock moves Go, PostgreSQL, Loki and envtest together, which a
# faked time.Now does not, and Go binaries ignore libfaketime. So this stops
# time synchronisation, sets the clock, runs the command and sets the clock
# back to the real time, counted from the monotonic /proc/uptime, which the
# step leaves alone. A hosted runner has passwordless sudo (w6/m1172).
#
#   run-at-date.sh DATE -- CMD...   CMD at DATE; exits as CMD did
#   run-at-date.sh restore          the clock back, if a run left it moved
#
# DATE is +Nd (N days from now) or a UTC time date -d reads, such as
# 2027-01-31T23:50:00Z. A workflow runs `restore` in an always() step too, so a
# cancelled step still leaves the clock right before anything is uploaded.
#
# Seams for the self-test (run-at-date.test.sh), never set in CI:
#   RUN_AT_DATE_STATE   where the real time is kept while the clock is moved
#   RUN_AT_DATE_UPTIME  a file read in place of /proc/uptime
set -euo pipefail

state="${RUN_AT_DATE_STATE:-${RUNNER_TEMP:-/tmp}/run-at-date.state}"
uptime_file="${RUN_AT_DATE_UPTIME:-/proc/uptime}"

usage() {
  echo "usage: $0 DATE -- CMD... | restore   (DATE: +Nd or a UTC time, e.g. 2027-01-31T23:50:00Z)" >&2
  exit 2
}

uptime_now() { awk '{ print $1 }' "$uptime_file"; }

# Set the clock to the real time, from the time and uptime kept when it moved.
restore() {
  [ -f "$state" ] || return 0
  local real up now
  read -r real up <"$state"
  now=$(awk -v real="$real" -v up="$up" -v later="$(uptime_now)" 'BEGIN { printf "%.3f", real + later - up }')
  sudo -n date -u -s "@$now" >/dev/null
  sudo -n timedatectl set-ntp true >/dev/null 2>&1 || true
  rm -f "$state"
  echo "run-at-date: the clock is back at $(date -u +%Y-%m-%dT%H:%M:%SZ)" >&2
}

[ $# -ge 1 ] || usage
if [ "$1" = restore ]; then
  [ $# -eq 1 ] || usage
  restore
  exit 0
fi
[ $# -ge 3 ] && [ "$2" = -- ] || usage
target=$1
shift 2

case "$target" in
  +*d)
    days=${target#+}
    days=${days%d}
    [[ "$days" =~ ^[0-9]+$ ]] || usage
    to=$(($(date -u +%s) + days * 86400))
    ;;
  *)
    to=$(date -u -d "$target" +%s 2>/dev/null) || {
      echo "run-at-date: date cannot read $target" >&2
      exit 2
    }
    ;;
esac
[ ! -f "$state" ] || {
  echo "run-at-date: $state says the clock is already moved: run $0 restore first" >&2
  exit 2
}

# The real time and the uptime it was read at, kept before anything moves.
printf '%s %s\n' "$(date -u +%s.%N)" "$(uptime_now)" >"$state"
trap restore EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
sudo -n timedatectl set-ntp false >/dev/null 2>&1 || true
sudo -n date -u -s "@$to" >/dev/null
echo "run-at-date: the clock reads $(date -u +%Y-%m-%dT%H:%M:%SZ)" >&2
"$@"  # its exit status is the script's, the EXIT trap restoring the clock first

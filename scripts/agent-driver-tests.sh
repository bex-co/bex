#!/usr/bin/env bash
# agent-driver-tests.sh — the tests of lego/agent-image/driver, with the agents
# agent-profiles.json pins, which some of them run against a model server of
# their own (w6/489). Ship gate 36 runs it before a push that changes the
# driver or the pins, and test (backend) after the push and before each deploy.
# It fails on a failed test, and when npm cannot install the agents, without
# which those tests are skipped.
#
#   bash scripts/agent-driver-tests.sh [COMMAND...]   # needs Node 22 or later, npm, Go, jq and Python 3
#
# COMMAND runs in the driver's directory in place of its npm test, with the
# agents installed: test-under-load.yml runs the tests many times that way.
# The agents (750 MB) go in a temporary directory, deleted at the end; npm's
# own cache makes the next install one of seconds. DeepSeek Harness (1.3 GB) is
# left out: no test runs it. A run still going after
# BEX_AGENT_DRIVER_TESTS_TIMEOUT seconds (default 1800) is stopped.
set -euo pipefail
cd "$(dirname "$0")/.."
root=$PWD
driver=$root/lego/agent-image/driver
profiles=$root/lego/backend/internal/agentsession/agent-profiles.json

node=$(node --version 2>/dev/null) || node=none
if ! [[ $node =~ ^v([0-9]+)\. && ${BASH_REMATCH[1]} -ge 22 ]] || ! command -v npm >/dev/null; then
  echo "agent-driver-tests: the driver's tests need Node 22 or later and npm on PATH (node here: $node), so none ran" >&2
  exit 1
fi

work=$(mktemp -d)
pid=""
finish() {
  trap - EXIT INT TERM
  if [ -n "$pid" ]; then
    kill -TERM "$pid" 2>/dev/null || true
    wait "$pid" || true
  fi
  rm -rf "$work"
}
trap finish EXIT
trap 'exit 143' TERM
trap 'exit 130' INT
# The driver gives each agent a process group of its own, so the supervisor
# ends the whole session a command started, however this script ends.
supervised() { # <command...> — in the driver's directory
  local rc=0
  (cd "$driver" && exec python3 -B "$root/scripts/envtest_procs.py" run $$ "$@") &
  pid=$!
  while kill -0 "$pid" 2>/dev/null; do
    if [ "$SECONDS" -ge "${BEX_AGENT_DRIVER_TESTS_TIMEOUT:-1800}" ]; then
      echo "agent-driver-tests: still running after ${SECONDS}s; stopped: $*" >&2
      exit 124
    fi
    sleep 1
  done
  wait "$pid" || rc=$?
  pid=""
  return "$rc"
}
npm_install() { # <what> <npm argument>...
  local what=$1
  shift
  supervised npm "$@" --ignore-scripts --no-audit --no-fund || {
    echo "agent-driver-tests: npm could not install $what (its error is above), so no driver test ran. If npm did not reach its registry (npm ping), run this again; if it knows no such version, correct the pin" >&2
    exit 1
  }
}
agents=$(jq -r '.profiles[] | select(.id != "deepseek") | .npmPackage' "$profiles")
npm_install "the driver's own packages" ci
# shellcheck disable=SC2086 # one package per word
npm_install "the pinned agents ($(xargs <<<"$agents"))" install --prefix "$work/agents" $agents
export BEX_TEST_AGENT_BIN="$work/agents/node_modules/.bin"
if [ $# -gt 0 ]; then
  supervised "$@"
  exit
fi
# shellcheck disable=SC2016 # the inner bash expands $1
supervised bash -o pipefail -c 'npm test 2>&1 | tee "$1"' _ "$work/tests.log" || {
  echo "agent-driver-tests: failed:" >&2
  grep -E '^(not ok|✖) ' "$work/tests.log" >&2 || echo "  npm test ended before it named a test (above)" >&2
  exit 1
}
echo "agent-driver-tests: passed in ${SECONDS}s" >&2

#!/usr/bin/env bash
# Prints the egress policies bex-api renders for an agent session's setup and
# agent phases, as one line of JSON: what scripts/ops/verify-sandbox-isolation.sh
# takes as BEX_SESSION_POLICIES and applies under its own namespace and session. A
# hand-written copy drifted from them for 2.5 months unseen (d2b00c61e, w6/m162).
#
#   BEX_SESSION_POLICIES="$(bash scripts/session-egress-policies.sh)"
#
# It builds code from lego/, so isolation-matrix.yml runs it in a job that holds
# no credential and hands over only the text.
set -euo pipefail
cd "$(dirname "$0")/../lego/backend"

render() {
  GOWORK=off go run ./internal/sessionegress/cmd/render-policy \
    -namespace rendered -session rendered -phase "$1" -allow example.com
}
setup="$(render setup)"
agent="$(render agent)"
jq -cn --argjson setup "$setup" --argjson agent "$agent" '{setup: $setup, agent: $agent}'

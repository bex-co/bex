#!/usr/bin/env bash
# Unit tests for render-mcp-drift.sh's failure modes. Network-free: the capture
# step is stubbed, so what is under test is the drift script's own logic —
# integrity checking, diffing, and whether its failure message is actionable.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
script="$repo_root/scripts/render-mcp-drift.sh"
pinned="$repo_root/lego/backend/internal/api/openapi/render-mcp-tools.json"

failures=0
check() {
  local name="$1" expected_exit="$2" expected_text="$3" actual_exit=0 output
  shift 3
  output="$("$@" 2>&1)" || actual_exit=$?
  if [[ "$actual_exit" != "$expected_exit" ]]; then
    echo "FAIL: $name — exit $actual_exit, want $expected_exit" >&2
    echo "$output" | head -5 >&2
    failures=$((failures + 1))
    return
  fi
  if [[ -n "$expected_text" ]] && ! grep -qF "$expected_text" <<<"$output"; then
    echo "FAIL: $name — output missing '$expected_text'" >&2
    echo "$output" | head -5 >&2
    failures=$((failures + 1))
    return
  fi
  echo "ok: $name"
}

sandbox="$(mktemp -d -t bex-mcp-drift-test.XXXXXX)"
trap 'rm -rf "$sandbox"' EXIT

# A stub capture that emits whatever tools array the test wants, so the drift
# path is exercised without building the upstream server.
make_stub() {
  local body="$1" dest="$sandbox/capture.py"
  cat >"$dest" <<STUB
#!/usr/bin/env python3
import sys, json
out = sys.argv[sys.argv.index("--out") + 1]
# The body is JSON, not a Python literal: the pin carries true/false (w5/m145).
open(out, "w").write(json.dumps(json.loads(r'''$body''')))
STUB
  chmod +x "$dest"
  echo "$dest"
}

run_with() { # run_with <stub-body> [env...]
  local stub; stub="$(make_stub "$1")"
  shift
  local root="$sandbox/repo"
  rm -rf "$root"
  mkdir -p "$root/scripts" "$root/lego/backend/internal/api/openapi"
  cp "$script" "$root/scripts/render-mcp-drift.sh"
  cp "$stub" "$root/scripts/render-mcp-capture.py"
  cp "$pinned" "$root/lego/backend/internal/api/openapi/render-mcp-tools.json"
  ( cd "$root" && env "$@" ./scripts/render-mcp-drift.sh )
}

pinned_tools="$(jq -c '.tools' "$pinned")"

check "matching upstream passes" 0 "matches the pin" \
  run_with "$pinned_tools"

check "added upstream tool fails and is named" 1 "added=[brand_new_tool]" \
  run_with "$(jq -c '. + [{"name":"brand_new_tool","args":[],"required":[]}]' <<<"$pinned_tools")"

check "removed upstream tool fails and is named" 1 "removed=[list_services]" \
  run_with "$(jq -c 'map(select(.name != "list_services"))' <<<"$pinned_tools")"

check "changed argument surface fails" 1 "Render MCP tool drift" \
  run_with "$(jq -c 'map(if .name == "list_services" then .args += ["invented"] else . end)' <<<"$pinned_tools")"

# A shared tool whose arguments moved must be NAMED, not just diffed: before
# w1/m165 the headline carried only added/removed, so a changed argument surface
# (upstream's Dockerfile args on create_web_service) rode along unnamed.
check "changed argument surface names the tool" 1 "changed=[list_services]" \
  run_with "$(jq -c 'map(if .name == "list_services" then .args += ["invented"] else . end)' <<<"$pinned_tools")"

check "a required-set change alone names the tool" 1 "changed=[list_services]" \
  run_with "$(jq -c 'map(if .name == "list_services" then .required += ["includePreviews"] else . end)' <<<"$pinned_tools")"

# A gated tool (w5/m774) is compared with its feature: a tool upstream starts or
# stops gating is named as changed, and a tool a new feature registers is added.
check "a tool that moves behind a feature is named as changed" 1 "changed=[list_services]" \
  run_with "$(jq -c 'map(if .name == "list_services" then .feature = "brand-new-feature" else . end)' <<<"$pinned_tools")"

check "a gated tool upstream stops gating is named as changed" 1 "changed=[suspend_service]" \
  run_with "$(jq -c 'map(if .name == "suspend_service" then del(.feature) else . end)' <<<"$pinned_tools")"

check "a new feature's tool is named as added" 1 "added=[gated_tool]" \
  run_with "$(jq -c '. + [{"name":"gated_tool","args":[],"required":[],"feature":"brand-new-feature"}]' <<<"$pinned_tools")"

check "an added tool is not also reported as changed" 1 "added=[brand_new_tool] removed=[none] changed=[none]" \
  run_with "$(jq -c '. + [{"name":"brand_new_tool","args":[],"required":[]}]' <<<"$pinned_tools")"

# Each kind of drift carries its decision, naming where it is recorded.
check "added drift names the implement-or-decline action" 1 "mcpKnownUpstreamOnly" \
  run_with "$(jq -c '. + [{"name":"brand_new_tool","args":[],"required":[]}]' <<<"$pinned_tools")"

check "changed drift names the accepted-divergence action" 1 "mcpAcceptedDivergences" \
  run_with "$(jq -c 'map(if .name == "list_services" then .args += ["invented"] else . end)' <<<"$pinned_tools")"

check "failure message says how to refresh" 1 "render-mcp-capture.py" \
  run_with "$(jq -c 'map(select(.name != "list_services"))' <<<"$pinned_tools")"

check "failure message names the guard test" 1 "TestMCPParity" \
  run_with "$(jq -c 'map(select(.name != "list_services"))' <<<"$pinned_tools")"

# Check, never update: a drifting run must leave the pin byte-identical.
check_pin_untouched() {
  run_with "$(jq -c 'map(select(.name != "list_services"))' <<<"$pinned_tools")" >/dev/null 2>&1 || true
  cmp -s "$pinned" "$sandbox/repo/lego/backend/internal/api/openapi/render-mcp-tools.json"
}
check "a drifting run leaves the pin untouched" 0 "" check_pin_untouched

# A hand-edited pin must fail on integrity before any capture runs.
edited_root="$sandbox/edited"
mkdir -p "$edited_root/scripts" "$edited_root/lego/backend/internal/api/openapi"
cp "$script" "$edited_root/scripts/render-mcp-drift.sh"
cp "$(make_stub "$pinned_tools")" "$edited_root/scripts/render-mcp-capture.py"
jq '.tools[0].name = "tampered"' "$pinned" >"$edited_root/lego/backend/internal/api/openapi/render-mcp-tools.json"
check "hand-edited pin fails integrity" 1 "integrity mismatch" \
  bash -c "cd '$edited_root' && ./scripts/render-mcp-drift.sh"

check "hand-edited pin names the Go constant" 1 "renderMCPToolsSHA256" \
  bash -c "cd '$edited_root' && ./scripts/render-mcp-drift.sh"

# A missing pin must fail loudly rather than silently passing.
missing_root="$sandbox/missing"
mkdir -p "$missing_root/scripts" "$missing_root/lego/backend/internal/api/openapi"
cp "$script" "$missing_root/scripts/render-mcp-drift.sh"
cp "$(make_stub "$pinned_tools")" "$missing_root/scripts/render-mcp-capture.py"
check "missing pin fails loudly" 1 "is missing" \
  bash -c "cd '$missing_root' && ./scripts/render-mcp-drift.sh"

if ((failures > 0)); then
  echo "$failures test(s) failed" >&2
  exit 1
fi
echo "all render-mcp-drift.sh tests passed"

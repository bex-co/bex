#!/usr/bin/env bash
# npx.sh — npx from any shell, with its stdin, stdout and exit status.
#
#   bash scripts/npx.sh ARG...
#
# .mcp.json starts the Playwright MCP server through this where the agent's
# PATH holds no npx, as on a dev host with Node under ~/.local/toolchains
# (scripts/lib/toolchains-path.sh). An npx already on PATH wins. An MCP server
# speaks JSON-RPC on stdout, so nothing here may print there, and npx replaces
# this process, so the server stays the agent's own child, where
# scripts/mcp-browser.py looks for it.
set -euo pipefail

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=lib/toolchains-path.sh
. "$here/lib/toolchains-path.sh"
toolchains_path npx
if ! command -v npx >/dev/null 2>&1; then
  echo "npx.sh: no npx on PATH or under ~/.local/toolchains/node-*/bin; install Node" >&2
  exit 127
fi
exec npx "$@"

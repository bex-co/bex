#!/usr/bin/env bash
# Open an MCP session on bex-api's streamable-HTTP endpoint, as a client of
# Render's MCP server must before any other request: since w37/m990 a POST
# other than initialize that carries no Mcp-Session-Id answers 404
# "Invalid session ID", as mark3labs/mcp-go's does for Render.

# bex_mcp_session CURL... URL — POST an initialize with the given curl command
# line (the caller's own credential and options, as on its other requests)
# and print the Mcp-Session-Id it answers; fail when it answers none (or curl
# fails). Send it back as `-H "Mcp-Session-Id: $id"`; any bex-api replica
# accepts it.
bex_mcp_session() {
  "$@" -s -o /dev/null -D - -X POST \
    -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
    -H 'MCP-Protocol-Version: 2025-06-18' \
    -d '{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"bex-scripts","version":"1"}}}' |
    tr -d '\r' | awk -F': *' 'tolower($1) == "mcp-session-id" { print $2; found = 1; exit } END { exit !found }'
}

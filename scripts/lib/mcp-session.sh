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

# bex_mcp_call TOOL ARGS-JSON CURL... URL — call one tool in a session of its
# own (bex_mcp_session) with the given curl command line, and print the
# JSON-RPC answer, unwrapped from its event-stream frame when it has one.
bex_mcp_call() {
  local tool=$1 args=$2 url session payload out
  shift 2
  url=${*: -1}
  local curl=("${@:1:$#-1}")
  session="$(bex_mcp_session "${curl[@]}" "$url")" || return 1
  payload="$(jq -nc --arg name "$tool" --argjson args "$args" '{jsonrpc:"2.0",id:1,method:"tools/call",params:{name:$name,arguments:$args}}')"
  out="$("${curl[@]}" -fsS -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
    -H 'MCP-Protocol-Version: 2025-06-18' -H "Mcp-Session-Id: $session" -X POST -d "$payload" "$url")" || return 1
  if grep -q '^data: ' <<<"$out"; then out="$(sed -n 's/^data: //p' <<<"$out" | tail -1)"; fi
  printf '%s' "$out"
}

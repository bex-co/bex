# w37 · m1144 — MCP clients find bex's OAuth metadata where RFC 9728 and Render put it, and MCP answers are not stored

**Worker:** worker37 **Goal:** an MCP client that follows the authorization spec finds bex's protected-resource metadata at the path-inserted URL, reads a challenge shaped like Render's, gets metadata whose resource matches the endpoint it asked about, and never caches an answer carrying credentials. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Serve `/.well-known/oauth-protected-resource/mcp` | 30m | — |
| [t002](t002.md) | `/mcp`'s 401 names Render's realm and the path-inserted metadata URL; `/mcp/cloud-agents`' names its own | 30m | t001 |
| [t003](t003.md) | `/mcp/cloud-agents`' metadata names its own resource, and sign-in still works | 45m | t001 |
| [t004](t004.md) | MCP JSON and SSE answers carry `no-store` | 30m | — |
| [t005](t005.md) | Production check: the four answers on api.bex.co | 20m | t002, t003, t004 |
| [t006](t006.md) | Render parity | 25m | t001, t002, t003, t004 |
| [t007](t007.md) | Simplify | 15m | t006 |
| [t008](t008.md) | Test coverage | 30m | t006 |
| [t009](t009.md) | Closeout | 10m | t005, t007, t008 |

Total: **9 tasks, about 3h55m**.

## Definition of done

1. `GET /.well-known/oauth-protected-resource/mcp` answers 200 with `resource: https://api.bex.co/mcp`, as Render's server does for its own.
2. `/mcp`'s 401 reads `Bearer realm="https://api.bex.co/mcp", resource_metadata="https://api.bex.co/.well-known/oauth-protected-resource/mcp"`, and `/mcp/cloud-agents`' names its own URLs.
3. `/.well-known/oauth-protected-resource/mcp/cloud-agents` names `https://api.bex.co/mcp/cloud-agents`, and Claude Code and Codex still sign in to both endpoints, as does the Render CLI to `/mcp`.
4. MCP JSON and SSE answers on both endpoints carry `Cache-Control: no-store`.
5. Each is pinned by a test in `lego/backend/internal/api` that fails on the old code, holds on production (`## Evidence`) and has its ADR018 row.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality and performance improvement for w37`, 2026-12-23, item 4, filed with `/pm them to w37`. Absorbs [w34-routine/544](../../w34-routine/done/544.md) (2026-11-25, major) and [w34-routine/422](../../w34-routine/done/422.md) (2026-12-03, major), re-checked against `main` at `ea4e839ea2` and on production pin `ef22e67e8d9f`.
- **Evidence** (live, 2026-12-23):
  - `api.bex.co/.well-known/oauth-protected-resource/mcp` → 404, while `mcp.render.com/.well-known/oauth-protected-resource/mcp` → 200.
  - The 401 challenge: bex names the root metadata URL and no realm; Render names `realm` and the path-inserted URL.
  - `/mcp/cloud-agents`' metadata names `https://api.bex.co/mcp` as its resource, which RFC 9728 §3.3 says a client must not use.
  - `mcp_transport.go:140` and `:203` replace `no-store` with `no-cache`.
- **Goal linkage:** [ADR008 Render parity first](../../../docs/ADR008-vision.md#render-parity-first) for the MCP server, and coding agents signing in to bex as they sign in to Render ([w4/m743](../../w4/done/m743/README.md), [ADR047](../../../docs/ADR047-cloud-coding-agent-sessions.md)).
- **Expected outcome:** clients that try the path-inserted URL first find it, strict clients accept the cloud-agents metadata, and no MCP answer is stored by a cache.
- **Why now:** both absorbed notes are rated major and have been open for weeks, the fixes are small, and agents are the channel through which new workspaces arrive.
- **Render parity included (t006):** the MCP surface changes. `/mcp/cloud-agents` is checked against Devin.

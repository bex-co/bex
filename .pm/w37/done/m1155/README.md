# w37 · m1155 — `/mcp/cloud-agents` serves the 2026-07-28 protocol as Devin's MCP server does

**Worker:** worker37 **Goal:** on `/mcp/cloud-agents`, a request Devin's MCP server (`mcp.devin.ai`, read on `mcp.deepwiki.com/mcp`) serves at its 2026-07-28 entry is served as it is there: `server/discover`, `tools/list`, `tools/call` and the other methods, in Devin's shapes, statuses and content types. Its handshake transport's `server/discover` and `subscriptions/listen` read their params as Devin's request models do. Claude Code and Codex connect, list and call a tool in whichever protocol they pick, and a client that speaks 2025-06-18 meets nothing new. `/mcp` keeps mcp-go's answers. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Read Devin's 2026-07-28 entry live for every method, and what Claude Code and Codex send after a served discovery — **DONE** | 1h | — |
| [t002](done/t002.md) | `server/discover` answers Devin's discovery result — **DONE** | 45m | t001 |
| [t003](done/t003.md) | `tools/list` and `tools/call` are served in 2026-07-28, with no session, in Devin's shapes — **DONE** | 1h30m | t001 |
| [t004](done/t004.md) | The other methods in 2026-07-28 answer as Devin's entry does, with its status for each code and its JSON or event-stream answer — **DONE** | 1h | t001 |
| [t005](done/t005.md) | On the handshake transport, `server/discover` and `subscriptions/listen` read their params as Devin's request models do — **DONE** | 30m | t001 |
| [t006](done/t006.md) | The pinned rows hold, `/mcp` keeps mcp-go's answers, and Claude Code and Codex connect, list and call in the protocol they pick — **DONE** | 45m | t002, t003, t004, t005 |
| [t007](done/t007.md) | Live check on production as the QA user — **DONE** | 30m | t006 |
| [t008](done/t008.md) | Render parity (Devin, the reference for `/mcp/cloud-agents`) — **DONE** | 30m | t007 |
| [t009](done/t009.md) | Simplify — **DONE** | 20m | t008 |
| [t010](done/t010.md) | Test coverage — **DONE** | 30m | t008 |
| [t011](done/t011.md) | Closeout — **DONE** | 10m | t010 |

Total: **11 tasks, ~7h30m**.

## Definition of done

1. On `/mcp/cloud-agents`, a request whose `Mcp-Protocol-Version` header and `_meta` name `2026-07-28` with the client capabilities, and whose `Mcp-Method` names its method, answers Devin's status, content type, id and result or error, member order included, for every row t001 records: `server/discover` its discovery result (`_meta` server info, `ttlMs` `0`, `cacheScope` `"private"`, `supportedVersions` `["2026-07-28"]`, the capabilities w37/088 advertises with `listChanged` false and an `extensions` member), `tools/list` its tools with `resultType` `"complete"`, `cacheScope` and `ttlMs`, `tools/call` its result with `resultType`, `ping` `404` `-32601`, and each other method and code as t001 reads them. No session id is needed or issued for these.
2. On its handshake transport, `server/discover` and `subscriptions/listen` with params their models do not hold answer `-32602` `Invalid request parameters`, and with params they hold `-32601`, as Devin does.
3. The rows are pinned in a test beside `TestMCPDevinHeaderAnswers` (`lego/backend/internal/api/mcp_devin_headers_test.go`), each failing against the code before the change. `TestMCPDevinAnswers`, `TestMCPDevinHeaderAnswers`, `TestMCPServedMethodsReplayMCPGo`, `TestMCPParity*` and the package's other `TestMCP*` tests pass, and `/mcp` answers every 2026-07-28 request as before (w37/065).
4. Claude Code and Codex, at their current releases, connect to both handlers served on loopback, list every tool and call one, each in the protocol it picks, and the protocol each picked is recorded. A client that speaks 2025-06-18 lists and calls on `/mcp/cloud-agents` as before (t006). Production answers t001's rows the same as the QA user (t007).
5. [ADR094](../../../../docs/ADR094-coding-agent-mcp.md) D1 says what `/mcp/cloud-agents` now serves in 2026-07-28, and names any row left.

## Source + Goal linkage

- **Source:** promoted from inbox note [w37/090](../../done/090.md), filed by [w37/089](../../done/089.md) (`107b4ee487`, 2026-12-30). w37/089 put Devin's reading of a POST's headers in `routeDevinPost` and `answerDevinModern` (`lego/backend/internal/api/mcp_devin_headers.go`), and left a request that passes the 2026-07-28 entry's ladder to `devinAsMCPGo`, which `session` (`mcp_session.go`) answers as `/mcp` does through `answerSessionlessProtocol`: `-32022` with the four versions bex speaks.
- **Findings at promotion** (2026-12-30, `main` at `625aea57ca`; `mcp.deepwiki.com/mcp` read with no token, `serverInfo` `DeepWiki` `4.0.2`, each request with the full envelope and its `Mcp-Method`):
  - **The note's rows hold live.** `server/discover` answers `200` `application/json` with `_meta`, `ttlMs` `0`, `cacheScope` `"private"`, `supportedVersions` `["2026-07-28"]`, `capabilities` (`logging`, `prompts` and `tools` with `listChanged` false, `resources` with `subscribe` and `listChanged` false, `extensions` `{"io.modelcontextprotocol/ui":{}}`) and `instructions`, in that order. `tools/list` answers `200` `application/json` with `cacheScope`, `resultType` `"complete"`, its three tools, `ttlMs` `0` and `_meta` with the server info. `ping` answers `404` `-32601` `Method not found`, `data` `"ping"`.
  - **Beyond the note.** A `tools/call` of `read_wiki_structure` with its `Mcp-Name` is served `200` `application/json`: `_meta` (FastMCP's `wrap_result` and the server info), `content`, `isError` false, `resultType` `"complete"` and `structuredContent`. None of Devin's three tools declares an `x-mcp-header`, so its entry checks no `Mcp-Param-*` header for them. On the handshake transport, `server/discover` with `"_meta":"x"` answers `200` `text/event-stream` `-32602` `Invalid request parameters`, `data` `""`.
  - **bex today.** The go-sdk v1.9.1 that bex runs serves 2026-07-28 (`mcp/server.go` `discover`, `ServerOptions.SupportedProtocolVersions`), and both of bex's handlers are stateless (`mcp_transport.go`), but bex narrows its server to the four versions before it (`mcpProtocolVersions`, `server.go`) and keeps mcp-go's sessions on both endpoints (w37/m990). A sessionless request reads no workspace selection (`mcpSessions.selected`), and `/mcp/cloud-agents` serves no `select_workspace`.
- **Goal linkage:** cloud coding agents match Devin's observable behavior ([ADR047](../../../../docs/ADR047-cloud-coding-agent-sessions.md), user preference 2026-10-30), and `/mcp/cloud-agents` is that product's MCP surface ([ADR094](../../../../docs/ADR094-coding-agent-mcp.md) D1).
- **Expected outcome:** a client that probes `server/discover` first, as Claude Code 2.1.358 does, is served in 2026-07-28 on `/mcp/cloud-agents` as on Devin's server, and lists and calls its tools in it, where today it is refused and falls back to `initialize`. Clients that speak an earlier version are served as before.
- **Why now:** w37/089 settled every refusal of Devin's 2026-07-28 entry and left its served requests as the last place where `/mcp/cloud-agents` answers as `/mcp` does. Claude Code, the client most users point at it, sends exactly such a request first.
- **Render parity:** included, against Devin, the reference for `/mcp/cloud-agents` (ADR047). `/mcp`, whose reference is Render's mcp-go server, which serves no 2026-07-28, is unchanged. REST and GraphQL have no JSON-RPC layer.
- **Promoted, not worked in one sitting:** serving 2026-07-28 changes what Claude Code speaks to bex. It needs a route past mcp-go's sessions, a go-sdk server that speaks 2026-07-28 on one endpoint only, Devin's result shapes and member order for three methods, its status for each error code and its JSON-or-stream choice, two handshake request models, live rows for each method, and two clients checked in both protocols before a live walk. That is several hours across independent pieces.

## Decision record

- **2026-12-30, unblocked** (`/pm unblock`, verified evidence). The gate was ``pin must carry `634597eedd` ``. Production's pin `003121fb07fb` (`10f167334d`) carries it (`git merge-base --is-ancestor 634597eedd 003121fb07fb`), with w37/091's `c98d11978a` and w37/092's `2764e98b66`. No gate was left, so w37/m1155/t007's walk, w37/m1155/t008's live re-read and w37/m1155/t011's closeout followed the same day.

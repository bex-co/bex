# w37 · m1154 — `/mcp/cloud-agents` reads every request as Devin's MCP server's transport and request models read it, and answers their refusals

**Worker:** worker37 **Goal:** on `/mcp/cloud-agents`, what Devin's MCP server (`mcp.devin.ai`, read on `mcp.deepwiki.com/mcp`) refuses before or instead of a method's handler answers as it does there: its transport's HTTP 400 and 202, the `initialize`, `ping` and `tools/list` params its request models do not hold, an unknown method, and the input responses of a `tools/call`. `/mcp` keeps mcp-go's answers. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Read Devin's transport and request models live, and record each row bex answers otherwise — **DONE** | 45m | — |
| [t002](done/t002.md) | A message Devin's transport cannot read answers its HTTP 400, `"id":null` and pydantic's words — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | A message Devin's transport reads as a notification or a response is acknowledged with 202, and an unknown method answers its `-32601` — **DONE** | 45m | t001 |
| [t004](done/t004.md) | `initialize`, `ping` and `tools/list` params are read as Devin's request models read them — **DONE** | 1h | t001 |
| [t005](done/t005.md) | Each input response of a `tools/call` is read as an elicitation, sampling or roots result — **DONE** | 45m | t001 |
| [t006](done/t006.md) | The replay holds Devin's answers, `/mcp` keeps mcp-go's, and Claude Code and Codex still connect and recover from a refused call — **DONE** | 45m | t002, t003, t004, t005 |
| [t007](done/t007.md) | Live check on production as the QA user — **DONE** | 30m | t006 |
| [t008](done/t008.md) | Render parity (Devin, the reference for `/mcp/cloud-agents`) — **DONE** | 30m | t007 |
| [t009](done/t009.md) | Simplify — **DONE** | 20m | t008 |
| [t010](done/t010.md) | Test coverage — **DONE** | 30m | t008 |
| [t011](done/t011.md) | Closeout — **DONE** | 10m | t010 |

Total: **11 tasks, ~7h30m**.

## Definition of done

1. On `/mcp/cloud-agents`, each row t001 records answers Devin's status, content type, id, code, message and data: params that are no object and a `jsonrpc` or `method` that is missing, not under its exact name or of the wrong value (HTTP 400 `application/json`, `"id":null`, `-32602` `Validation error: …` with pydantic's lines), an id that is neither a string nor an integer and a client's response (202, no body), an unknown method (`-32601` `Method not found`, the method as `data`), `initialize`, `ping` and `tools/list` params its models do not hold (`-32602` `Invalid request parameters`, `data` `""`), and input responses that are no elicitation, sampling or roots result.
2. Each row is pinned in `TestMCPUnparsableParamsAnswerMCPGos` (`lego/backend/internal/api/mcp_session_test.go`) or beside it, with the 135 `tools/call` rows w37/085 pinned kept, and the test fails against the code before the change. `TestMCPServedMethodsReplayMCPGo` holds `/mcp` to mcp-go v1.4.0 unchanged and `/mcp/cloud-agents` to Devin's answers through `mcpGoAsDevin`. `TestMCPParity*` and the package's other `TestMCP*` tests pass.
3. Claude Code and Codex, at their current releases, connect to both handlers served on loopback, list every tool, call one, and go on after a call `/mcp/cloud-agents` refuses with HTTP 400 (t006). Production answers the same as the QA user (t007).
4. [ADR094](../../../../docs/ADR094-coding-agent-mcp.md) D1 and [ADR018 § MCP session selection](../../../../docs/ADR018/surface-pins-and-corrections.md) say what `/mcp/cloud-agents` now answers, and name any row left.

## Source + Goal linkage

- **Source:** promoted from inbox note [w37/086](../../done/086.md), filed by [w37/085](../../done/085.md) (`370d5eb39e`, `8ff1887b63`, 2026-12-29). w37/085 put Devin's reading of a `tools/call`'s params in `readDevinCall` (`lego/backend/internal/api/mcp_read.go`), which `serveAsMCPGo` (`mcp_session.go`) chooses on `/mcp/cloud-agents`, and pinned 135 live rows.
- **Findings at promotion** (2026-12-29, `main` at `8ff1887b63`; `mcp.deepwiki.com/mcp` read with no token, `serverInfo` `DeepWiki` `4.0.2`, no `Mcp-Session-Id` issued):
  - **The note's rows hold live.** `ping` with `"params":[1]` and `tools/call` with `"params":"x"` answer HTTP 400 `application/json`, `"id":null`, `-32602` `Validation error: 4 validation errors for union[JSONRPCRequest,JSONRPCNotification,JSONRPCResponse,JSONRPCError]` and pydantic 2.12's lines. `JSONRPC` in capitals answers 6 errors, a missing id with params `[1]` 7, `"jsonrpc":"1.0"` 6 with `literal_error`. A long input is cut to its first 25 characters, `...` and its last 24 (`{'jsonrpc': '2.0', 'id': ...: 'ping', 'params': [1]}`). An id `1.5` on `ping` and `{}` on `tools/call` answer 202 with no body.
  - **Request models.** `initialize` with no params, `{}`, or a `protocolVersion` with `capabilities` or `clientInfo` alone, `ping` with `"_meta":"x"` or `{"_meta":{"progressToken":null}}`, and a `tools/call` with `inputResponses` `{"a":{"action":"x"}}` answer `-32602` `Invalid request parameters`, `data` `""`, the request's id. `ping` with `progressToken` `1` and `tools/list` with `"cursor":"x"` are served, as is a `tools/call` with `{"a":{"action":"accept"}}`.
  - **Beyond the note, read the same day.** An unknown method answers `-32601` `Method not found` with the method as `data`. A client's response (`{"jsonrpc":"2.0","id":1,"result":{}}`) answers 202. A body that is not JSON answers 400 `-32700` `Parse error: expected ident at line 1 column 2`, pydantic-core's JSON parser's words. Every request is answered on `text/event-stream`, where both bex endpoints answer JSON as mcp-go does since w37/m1153.
  - **bex today.** `session` (`mcp_session.go`) answers a body that is not JSON, a client's response and what mcp-go's dispatcher refuses (`answerUnserved`) in mcp-go's words on both endpoints, before `serveAsMCPGo`. On `/mcp/cloud-agents` only a `tools/call` is read as Devin's (`readDevinCall`), and its params that are no object answer the request model's `-32602` with the request's id, where Devin's transport answers its 400 with `null`. `readDevinCall`'s comment lists the rest as this item's.
- **Goal linkage:** cloud coding agents match Devin's observable behavior ([ADR047](../../../../docs/ADR047-cloud-coding-agent-sessions.md), user preference 2026-10-30), and `/mcp/cloud-agents` is that product's MCP surface ([ADR094](../../../../docs/ADR094-coding-agent-mcp.md) D1).
- **Expected outcome:** a client written against Devin's MCP server meets Devin's refusals on `/mcp/cloud-agents`, for every method and before any, not only for a `tools/call`'s params.
- **Why now:** w37/085 settled the `tools/call` params and left these as the only reads on `/mcp/cloud-agents` that still follow mcp-go. Devin answers params that are no object with its transport's 400 on every method, so the rows w37/085 pinned for them answer the request's id where Devin answers `null`.
- **Render parity:** included, against Devin, the reference for `/mcp/cloud-agents` (ADR047). `/mcp`, whose reference is Render's mcp-go server, is unchanged. REST and GraphQL have no JSON-RPC layer.
- **Promoted, not worked in one sitting:** the transport's 400 needs pydantic's union errors for four models with Python's `repr` of the input and its cut, a 202 path that bypasses the go-sdk, three more request models, and three result models for input responses. Each needs live rows and pinned tests, the HTTP 400 needs a check that two clients survive it, and a live walk follows. That is several hours across independent pieces.

## Decision record

- **2026-12-30, unblocked by `/loopx w37` (verified finding).** The gate held: production's pin `bb57edb6331b` (`470a28a8a5`) carries `3c958ba154` (`git merge-base --is-ancestor 3c958ba154 bb57edb6331b` succeeds). Of the three items that changed `/mcp/cloud-agents` since, it carries w37/087's `41d14ae570`, but not w37/088's `d259fe6c63` or w37/089's `107b4ee487`. No decision was needed. Next, w37/m1154/t007 walked production beside `mcp.deepwiki.com/mcp` the same day and compared each answer with the one `main` now gives, recording each difference rather than reverting it, and w37/m1154/t011 closed the milestone.

## Evidence

- **Production walk (w37/m1154/t007, 2026-12-30 05:44Z, pin `bb57edb6331b`).** The QA user walked with a `bex-canary` key minted and revoked for the walk, each endpoint in a session of its own, beside `mcp.deepwiki.com/mcp` read the same minute. On `/mcp/cloud-agents`, `ping` with `"params":[1]` answers HTTP 400 `application/json`, `"id":null` and Devin's 997 bytes of `Validation error: 4 validation errors for union[…]`. `ping` with id `1.5` answers 202 with no body. `initialize` with `{}`, `tools/list` with `"cursor":1` and a `tools/call` with `inputResponses` `{"a":{"action":"x"}}` each answer Devin's event `-32602` `Invalid request parameters`, `data` `""`. The bytes are Devin's, and production's `/mcp` still answers mcp-go's `-32600` `unparsable ping request: …`.
- **`main` at `f98037597d` answers the same rows the same.** Its handlers, served in-process and on a loopback server, answer those requests in the same bytes as production, and w37/087's rows too, which production carries.
- **Differences recorded, not reverted.** Production does not carry w37/088's `d259fe6c63` and w37/089's `107b4ee487` yet. It answers their rows as before: tools alone at `initialize`, `-32601` for the prompts, resources and logging methods, and mcp-go's content type, `Accept` and protocol version answers. `main` answers each as Devin did ([t007](done/t007.md) § Outcome). Two stream headers differ from Devin's, and are filed as [w37/095](../../095.md). On production, no stream answer reaches the client with the `X-Accel-Buffering: no` that bex's code writes and Devin's carries. A refusal bex writes on the stream comes with a `Content-Length`, on production and on `main`'s loopback server alike, where Devin's is chunked.

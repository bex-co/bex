# w37 · m1153 — A request bex serves is read, and answered, as mcp-go's dispatcher reads and answers it for Render's MCP server

**Worker:** worker37 **Goal:** the four methods bex serves on `/mcp` and `/mcp/cloud-agents` (`initialize`, `ping`, `tools/list`, `tools/call`) read each id, key and params as mark3labs/mcp-go v1.4.0's dispatcher reads them for `render-oss/render-mcp-server`, and answer with its status, id, code, message and bytes. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Rebuild w37/065's replay in a session and record the rows that differ — **DONE** | 45m | — |
| [t002](done/t002.md) | An id the go-sdk cannot keep is served, and answered with mcp-go's id — **DONE** | 1h15m | t001 |
| [t003](done/t003.md) | Params mcp-go cannot read answer its `-32600` `unparsable <method> request: …` — **DONE** | 1h | t001 |
| [t004](done/t004.md) | Keys in another case are read as mcp-go's encoding/json reads them — **DONE** | 45m | t003 |
| [t005](done/t005.md) | Every served answer ends with mcp-go's newline, and `tools/list`'s result carries `tools` alone — **DONE** | 45m | t001 |
| [t006](done/t006.md) | The replay shows no served row left, and Claude Code, Codex and OpenCode still connect, list and call — **DONE** | 45m | t002, t003, t004, t005 |
| [t007](done/t007.md) | Live check on production as the QA user — **DONE** | 30m | t006 |
| [t008](done/t008.md) | Render parity — **DONE** | 30m | t007 |
| [t009](done/t009.md) | Simplify — **DONE** | 20m | t008 |
| [t010](done/t010.md) | Test coverage — **DONE** | 30m | t008 |
| [t011](done/t011.md) | Closeout — **DONE** | 10m | t010 |

Total: **11 tasks, ~7h15m**.

## Definition of done

1. On `/mcp` and `/mcp/cloud-agents`, in a session, each served-method row t001 records answers mcp-go v1.4.0's status, content type, id, code, message and bytes, its newline included, under render-mcp-server's transport options. The rows are odd ids, keys in another case, params that are no object or have fields of the wrong type, and every served answer's shape. The replay t006 runs again shows no row left.
2. Each row is pinned in a test beside `TestMCPUnreadableMessagesAnswerMCPGos` (`lego/backend/internal/api/mcp_session_test.go`) on both endpoints, and that test fails against the code before the change. `TestMCPParity*` and the package's other `TestMCP*` tests pass.
3. Claude Code, Codex and OpenCode, at their current releases, connect to both handlers served on loopback, list every tool and call one (t006). Production answers the same as the QA user (t007).
4. `docs/ADR018/surface-pins-and-corrections.md` § MCP session selection drops its "The requests bex serves … still go to the go-sdk" sentences, or keeps any row left only with the user's sign-off recorded there.

## Source + Goal linkage

- **Source:** promoted from inbox note [w37/072](../../done/072.md), filed by [w37/065](../../done/065.md) (`a6fdbb442d`, 2026-12-27). That fix replayed 369 POSTs on mcp-go v1.4.0 with the transport options of `render-oss/render-mcp-server` at `7466ded` (`cmd/server.go`, `WithStreamableHTTPProtocolVersions(mcp.LegacyProtocolVersions()...)`), and 32 served-method reads still differed.
- **Findings at promotion** (2026-12-29, `main` at `f2433ba1ef`; go-sdk v1.9.1 and mcp-go v1.4.0 from the module cache):
  - **bex today.** `session` (`lego/backend/internal/api/mcp_session.go:136-156`) runs `answerUnserved`, which returns false for `mcpRequestMethods` (`mcp_transport.go:241`). The request then goes to the go-sdk unchanged, apart from `mcpGoSDKRequest`'s `Accept` and `Last-Event-ID`. No commit since `a6fdbb442d` changes how these four are read or answered.
  - **How the go-sdk reads.** It decodes with segmentio/encoding/json and `DontMatchCaseInsensitiveStructFields` (`internal/json/json.go:39,49`). So a key in another case is unknown at every level, params' fields included (`NAME` in a `tools/call`), not only `JSONRPC`, `ID` and `METHOD`. An id it cannot hold fails with `invalid ID type %T` or `invalid numeric ID %q` (`internal/jsonrpc2/messages.go:46,50`), and a message whose tag is not exactly `jsonrpc` fails with `invalid message version tag` (`:205`).
  - **How mcp-go reads.** Its dispatcher (`server/request_handler.go`, `HandleMessage`) unmarshals each served method's whole message into its own request type with encoding/json, which is case-insensitive. A failure answers `-32600` with `UnparsableMessageError`, `unparsable <method> request: <encoding/json's error>` (`server/server.go:150`; `initialize` at `request_handler.go:170`, `tools/list` at `:500`). The error names mcp-go's own types, for example `Go struct field ListToolsRequest.params of type mcp.PaginatedParams`.
  - **How mcp-go answers.** It writes a JSON answer with `json.NewEncoder(w).Encode` (`server/streamable_http.go:1022`), so the answer ends with a newline. `decorateResponse` adds caching hints only in 2026-07-28 (`server/response.go:46`). The go-sdk adds `ttlMs` and `cacheScope` to every list result in every version (`mcp/protocol.go:1264,1273`; `Server.resolveCacheable`, `mcp/server.go:1173`).
  - **Where bex can shape the answer.** `mcpListingWriter` (`mcp_listing.go`) already rewrites `tools/list`'s bytes. `mcpAnswerWriter` and `mcpCacheControlWriter` (`mcp_transport.go`) wrap every answer, the event stream a request with a `progressToken` gets included.
  - **The replay harness is gone.** w37/065's harness was a one-off and is no longer on disk, so t001 rebuilds it from the pinned sources. It is not committed (`AGENTS.md`: no one-off scripts).
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR006](../../../../docs/ADR006-bex-api.md) (the MCP adapter tracks Render's official server); the MCP rows of [ADR018](../../../../docs/ADR018-render-parity.md).
- **Expected outcome:** a client written against Render's hosted MCP server, or one that reads its bytes, meets mcp-go's ids, refusals and answers on bex for the requests bex serves. Before this, it met them only for the requests bex refuses.
- **Why now:** w37/065 settled every refusal before and around dispatch. These four methods are what is left, and ADR018 lists them as a difference with no sign-off.
- **Render parity:** included (MCP's HTTP transport only). REST and GraphQL have no JSON-RPC layer and are unchanged.
- **Promoted, not worked in one sitting:** the four rows are independent and each needs its own pinned test on both endpoints. The id row has to rewrite JSON and event-stream answers, and the params row needs mcp-go's own error text for four request types. Add the harness rebuild and three client checks, and the work is several hours.

## Decision record

- **2026-12-29, unblocked by `/loopx w37` (verified finding).** The gate held: production's pin `6bf2db0d4fd7` (`baefa155fd`) carries `c132d402fa` (`git merge-base --is-ancestor c132d402fa 6bf2db0d4fd7` succeeds). It also carries w37/073's `58ec1a6e89`, which changed the same handler since, but not w37/081's `f41e27a5c0`. No decision was needed. Next, w37/m1153/t007 walked production and compared each answer with the one `main` now gives, and w37/m1153/t011 closed the milestone.

## Evidence

- **Production walk (w37/m1153/t007, 2026-12-29 20:16Z, pin `6bf2db0d4fd7`).** As the QA user with a `bex-canary` key minted and revoked for the walk, each endpoint was walked in a session of its own. On `/mcp` and `/mcp/cloud-agents`, `initialize`, `ping`, `tools/list` and `tools/call` `list_workspaces` each end with a newline. `tools/list` carries `tools` alone, with no `ttlMs` or `cacheScope`, as identity and through Cloudflare's gzip, which decodes to the same bytes. `ping` answers ids `1.5` and `{"a":2,"b":1}` for `1.5` and `{"b":1,"a":2}`. `"params":[1]` answers 200 `-32600` `unparsable tools/list request: json: cannot unmarshal array into Go struct field ListToolsRequest.params of type mcp.PaginatedParams`.
- **`main` answers the same.** At `f41e27a5c0`, which carries w37/073 and w37/081, `main`'s two handlers and mcp-go v1.4.0 with render-mcp-server's options answer each of those requests with the same bytes. So neither later change altered what the walk reads, and there is no difference to record ([t007](done/t007.md) § Outcome).

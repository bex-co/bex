# w37 · m990 — An MCP request without a session, `DELETE`, `GET` and a selected workspace's edge cases answer as Render's server does

**Worker:** worker37 **Goal:** the four session answers w37/m946 left different from `render-oss/render-mcp-server` (mark3labs/mcp-go v1.4.0) match it: a POST other than `initialize` with no `Mcp-Session-Id` answers 404 `Invalid session ID` once production shows who would break, `DELETE` answers 200 and the standalone `GET` opens an event stream, `get_metrics` with a workspace selected reads a resource in another of the caller's workspaces, and a selection the caller can no longer act in answers the tool's own error. **Status:** done (2026-12-26: t002 and t003 in `6784c34514`, t001's count and t004 in `70a3eb8b4a`, t005 walked on production pin `bcce2314e232`, t006–t009 with this milestone's closing commit)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Count the sessionless MCP POSTs bex-api serves](done/t001.md) — **DONE** | 45m | — |
| t002 | [`DELETE` answers 200 and the standalone `GET` opens an event stream, as mcp-go's do](done/t002.md) — **DONE** | 1h | — |
| t003 | [A selected workspace is held to what Render's tools check, and a stale one answers the tool's own error](done/t003.md) — **DONE** | 1h | — |
| t004 | [A POST other than `initialize` with no `Mcp-Session-Id` answers mcp-go's 404](done/t004.md) — **DONE** | 1h30m | t001 |
| t005 | [Live check on production as the QA user](done/t005.md) — **DONE** | 45m | t002, t003, t004 |
| t006 | [Render parity](done/t006.md) — **DONE** | 30m | t005 |
| t007 | [Simplify](done/t007.md) — **DONE** | 20m | t006 |
| t008 | [Test coverage](done/t008.md) — **DONE** | 30m | t006 |
| t009 | [Closeout](done/t009.md) — **DONE** | 10m | t008 |

Total: **9 tasks, ~6h30m**, plus t001's counting window before t004.

## Definition of done

1. A POST other than `initialize` that carries no `Mcp-Session-Id` answers 404 `Invalid session ID` on `/mcp` and `/mcp/cloud-agents`, at the point in mcp-go's order where `handlePost` answers it; t001's production count, by client, is recorded here before the switch ships.
2. `DELETE` answers 200 with an empty body and keeps the session's selection; the standalone `GET` answers 200 `text/event-stream` and holds the stream until the client leaves; both refuse an unsupported or 2026-07-28 protocol version as mcp-go does.
3. With a workspace selected and no `workspaceId`, `get_metrics` on a resource in another of the caller's workspaces is served, while the tools whose Render handler calls `validate.WorkspaceMatches` keep the `resource belongs to workspace …` sentence; a selection the caller can no longer act in answers the tool's own error, and no tool runs in a workspace the caller cannot act in.
4. Each case is pinned in `lego/backend/internal/api/mcp_session_test.go`; `go test ./...` in `lego/backend` and `make lint` pass; bex's own callers (`scripts/qa-mcp.py`, `scripts/stripe-billing-verify.sh`, the backend tests) open a session; `docs/ADR018/surface-pins-and-corrections.md` § MCP session selection drops each line it settles.
5. t005 walked each answer on production as the QA user.

## Source + Goal linkage

- **Source:** promoted from inbox note [w37/010](../010.md), a Render parity follow-up of [w37/m946](../m946/README.md) t005, 2026-12-11.
- **Findings at promotion** (2026-12-11, `render-oss/render-mcp-server` at `cec23e4`, its newest; mcp-go v1.4.0 from the module cache):
  - **Render's transport.** `cmd/server.go` `newStreamableHTTPServer` sets no session id manager, so mcp-go's default `StatelessGeneratingSessionIdManager` applies (`server/streamable_http.go:344`), with `WithStreamableHTTPProtocolVersions(mcp.LegacyProtocolVersions()...)` and a 30-minute `WithSessionIdleTTL`. No CORS, event store or heartbeat is configured.
  - **POST** (`handlePost`, `:555`): Content-Type not `application/json` → 400 `Invalid content type: must be 'application/json'`; a body that does not parse → JSON-RPC parse error; for a pre-2026-07-28 message other than `initialize`, an `Mcp-Protocol-Version` the SDK does not implement → 400 `Unsupported protocol version: <v>`; an empty or ping JSON-RPC response → 202; then, for anything but `initialize`, `Validate(header)` (`:2148`) refuses `""` like any id without the `mcp-session-` prefix and a UUID → 404 `Invalid session ID` (`:671-673`). Notifications are not exempt. bex today serves a request with no id sessionless (`mcpHTTPSession`, `lego/backend/internal/api/mcp_session.go`), and answers a malformed id's 404 before the SDK checks content type or body.
  - **GET** (`handleGet`, `:1044`): a 2026-07-28 request → 405 with `Allow: POST` and `GET is not supported in protocol version 2026-07-28: server-to-client messages use subscriptions/listen`; an unknown version → 400; otherwise the header's session id (one is generated when absent, never validated or echoed) gets a listening stream: 200, `Content-Type: text/event-stream`, `Cache-Control: no-cache`, `Connection: keep-alive`, flushed, held until the request's context ends. Render's server sends nothing on it: no tool list changes at run time and no heartbeat is set.
  - **DELETE** (`handleDelete`, `:1254`): the same two version refusals; then `Terminate` is a no-op and the answer is 200 with no body, whatever the id. Render's selection lives in its own `session.Store` (`pkg/session`), which `cleanupSessionState` does not touch, so the selection survives. `HEAD` answers 200 and any other method `http.NotFound` (`ServeHTTP`, `:388`).
  - **bex today:** `mcpStreamableHandler` (`lego/backend/internal/api/mcp_transport.go`) passes every non-POST to the go-sdk handler in stateless mode, which answers `GET` and `DELETE` 405 (go-sdk v1.8.0 `mcp/streamable.go:138`).
  - **Selection in `Resolve`** (`pkg/workspace/tools.go`): with no `workspaceId` and a selection, `Resolve` returns at once: no resource check and no `RetrieveOwner`. Each handler then reads the workspace itself. Of the shared tools that take a resource id and read the workspace, the blueprint by-id tools (`pkg/blueprint/repo.go:115`, `CheckBlueprintWorkspace`), `trigger_deploy` (`pkg/deploy/repo.go:77`), `run_cron_job` and `cancel_cron_job_run` (`getCronJob`, `pkg/service/repo.go:340`), `suspend_service`, `resume_service`, `list_environment_variables` and `update_environment_variables` (`getOwnedService`, `:609`, and `UpdateEnvVars`, `:151`) call `validate.WorkspaceMatches`. `get_metrics` reads the workspace only to require one (`pkg/metrics/repo.go:78-82`) and then fetches the resource with the caller's credential, so a resource in another of the caller's workspaces is served. The logs tools' `resource` arrays are checked by neither server. The seven workspace-free tools ignore the selection on both. `update_web_service`, `update_static_site` and `update_cron_job` are defined upstream but not registered (not in `render-mcp-tools.json`).
  - **bex today:** `mcpBindCallWorkspace` (`lego/backend/internal/api/mcp_workspace.go`) runs `requireNamedResource` on a selection for every tool, so `get_metrics` answers `resource belongs to workspace …` (`metricsResource` is already false for a selection, per w37/008), then `canAccessWorkspace`, which answers `cannot access workspace <id>: forbidden` for a workspace the caller has left (`TestMCPSelectedWorkspaceIsCheckedAsANamedOne` pins today's answer). Render instead runs the tool with the stored id, and its API answers.
  - **Who posts without a session today.** bex-api has no signal that tells a sessionless POST from one in a session: no access log, and `bex_api_http_request_duration_seconds` and `bex_api_mcp_tool_duration_seconds` carry no session label, so t001 adds one. Before w37/m946 shipped (production pin `74e0dd66cd07`, 2026-12-11) bex issued no session id, so every client was sessionless; compliant clients (Claude Code, Cursor, Codex, the official SDKs) now get one at `initialize` and send it back. bex's own callers that post `tools/call` without `initialize`: `scripts/qa-mcp.py` (the `/qa-find-bugs-mcp` driver), `scripts/stripe-billing-verify.sh`, and about 25 backend test files (`grep -rln 'mcpHTTPHandler()\|"/mcp"' --include=*_test.go lego/backend`). The agent image's `mcp-bex.ts` is a stdio server, not an HTTP client, and the skills pack only configures compliant clients (`lego/cli/internal/skills/packgen`).
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR006](../../../../docs/ADR006-bex-api.md) (the MCP adapter tracks Render's official server); the MCP rows of [ADR018](../../../../docs/ADR018-render-parity.md).
- **Expected outcome:** a client written against Render's hosted MCP server meets the same HTTP answers on bex: the session it must open, the `DELETE` and `GET` it may send, and what a selected workspace lets it read.
- **Why now:** w37/m946 shipped the session and recorded these four differences in ADR018 with no sign-off; the w37/010 note's own care (count before the sessionless switch) needs a counter and a window, so the counter ships first.
- **Render parity:** included (MCP's HTTP transport and workspace gate). REST and GraphQL have no MCP session and are unchanged.
- **Divergence instead of a change:** any of the four may stand only with the user's sign-off recorded in `docs/ADR018/surface-pins-and-corrections.md` § MCP session selection. If t001's count shows customer clients that would break, the switch still ships (parity first) unless the user signs off; name the count in the result's `decisions:`.

## Progress

- 2026-12-11, `6784c34514`: t002 and t003 are done (each task's `## Outcome`), and t001's counter, `bex_api_mcp_sessionless_requests_total`, shipped (t001 steps 1–3). Parked until production's pin carries `6784c34514` and 2026-12-19 has passed: the count needs seven days on production, and a pin lands within about a day of a push.
- Next, when the gate clears: t001 step 4 (the Prometheus query in t001's `## Progress`), written here under `## Evidence` by client and method, then t004. If the count shows customer clients that would break, t004 still ships (parity first) unless the user has signed off a divergence in ADR018, and the count goes in the result's `decisions:`. Then t005–t009.
- For t006: `OPTIONS /mcp` stays the API-wide CORS 204, where Render's server answers 404 (t002's outcome; ADR018 § MCP session selection, differences left).
- 2026-12-21: the gate cleared and t004 shipped (decision record below; t004's `## Outcome`). For t006: the POST refusals that come before the session keep the go-sdk's words where mcp-go has its own (a Content-Type 415, the protocol-version sentence, a session's unreadable body or 2025-03-26 batch, the `Accept` check, a client's non-empty JSON-RPC response); they are listed under ADR018 § MCP session selection's differences left, for t006 to file as one note.

### 2026-12-21: the gate cleared; t004 ships on the days production still holds

- **Affected:** t001, t004, t005.
- **Source:** verified evidence. Production pin `96819d121ef8` (`6397ec5ead`, 2026-12-21T20:25Z) carries `6784c34514` (`git merge-base --is-ancestor 6784c34514 96819d121ef8`), as every pin from `e1dcd4c3be0e` (`609df743a8`, 2026-12-11T21:08Z) on did, and 2026-12-19 has passed. `bash scripts/ops/fetch-app-kubeconfig.sh` exited 0 from this checkout, once a `kubectl` v1.35.12 (dl.k8s.io, checksum verified) was on `PATH`; the kubeconfig stayed outside the repository and the one port-forward was stopped.
- **Finding:** the seven days t001 waited for are not on production. The 2026-12-18 rebuild started `prometheus-server` on a new volume, which holds nothing before 2026-12-18T07:57:57Z (the same finding as w22/m1089's record of 2026-12-21), and the counter's first sample there is 2026-12-18T09:13:51Z. The read covers 3 days 13 hours 42 minutes (§ Evidence): 28 POSTs without a session, all `bex-qa-mcp` `tools/call` on `/mcp`, and no other client.
- **Chosen:** read those days and ship t004 now rather than wait for 2026-12-25T09:13Z. Seven days could change only what the result reports, not what ships: t004 ships whatever the count shows unless the user signs off a divergence (§ Source + Goal linkage, ADR008 Render parity first), and the user has signed off none in ADR018. The counter stays and now counts the 404s, so t005 reads it again through 2026-12-25T09:13Z, seven days from the rebuilt cluster's first bex-api pods, and the record still covers seven days and names any client that met the 404 after the switch. t001's last acceptance criterion is amended to say so; no other scope changes.
- **Remaining gate:** none that needs a person. t005 waits for a production pin that carries t004's commit and for 2026-12-25T09:13Z.
- **Next:** t005's walk, with the counter's seven days (t005 step 4), then t006–t009.
- **Parked again** (2026-12-21): t004 shipped in `70a3eb8b4a`, so the milestone waits for a production pin that carries it and for 2026-12-25T09:13Z.

### 2026-12-26: the gate cleared; t005's walk and the counter's seven days next

- **Affected:** t005–t009.
- **Source:** verified evidence. Production pin `bcce2314e232` (`53562fa34a`, 2026-12-25T20:37Z) carries `70a3eb8b4a` (`git merge-base --is-ancestor 70a3eb8b4a bcce2314e232`), as every pin from `882ad4b76eee` (`3e3347e944`, 2026-12-22T04:52Z) on did, and 2026-12-25T09:13Z has passed (read at 2026-12-26T00:42Z).
- **Chosen:** no change of scope or of the 2026-12-21 decisions. t005 reads the counter from 2026-12-18T09:13:51Z to its walk, split at the first rollout of `882ad4b76eee`.
- **Remaining gate:** none.
- **Next:** t005's walk as the QA user and the counter's seven days (t005 step 4), then t006–t009.

## Evidence

### t001: POSTs without a session on production, 2026-12-18T09:13Z to 2026-12-21T22:56Z

- **Window:** production pin `96819d121ef8`. Prometheus holds the counter from 2026-12-18T09:13:51Z, the rebuilt cluster's first bex-api pods; its first week on production, from 2026-12-11T21:08Z, went with the old volume. 61 bex-api pods exported it since, each with all 96 series. The read ended 2026-12-21T22:56:10Z.
- **Query:** `sum by (endpoint, method, client) (increase(bex_api_mcp_sessionless_requests_total[4d]))` at the read, which covers the whole window. The sum of each pod's `max_over_time` over the same range gives the same totals.

| endpoint | method | client | POSTs without a session |
| --- | --- | --- | --- |
| `/mcp` | `tools/call` | `bex-qa-mcp` | 28 |
| `/mcp`, `/mcp/cloud-agents` | every other method class | every other client class | 0 |

- The 28 came in three bursts from `scripts/qa-mcp.py` (User-Agent `bex-qa-mcp/1`, the `/qa-find-bugs-mcp` driver): 2 at 2026-12-20T22Z, 23 at 04–05Z on 2026-12-21 and 3 at 15Z. Over the window bex-api answered 292 MCP POSTs (`bex_api_http_request_duration_seconds_count{surface="mcp",method="POST"}`), so the other 264 were an `initialize`, carried a session, or were a shape the counter leaves out (a batch, a client's response, an unreadable body). No `curl` POST came: `stripe-billing-verify.sh` did not run.
- **Reproduce:** after `bash scripts/ops/fetch-app-kubeconfig.sh <path outside the repo>`, `kubectl -n monitoring port-forward svc/prometheus-server 19390:80`, then the query above, and `prometheus_tsdb_lowest_timestamp_seconds` for the earliest sample.

### t005: the walk on production as the QA user, 2026-12-26T00:47Z to 00:55Z

- **Where:** production pin `bcce2314e232`; both bex-api pods ran its image (`bex-operator@sha256:c52a65dd769e…`). Protocol `2025-06-18`, User-Agent `bex-qa-mcp/1`. The QA user signed in with `scripts/qa-login.sh`. A key minted with `scripts/qa-mcp.py mint-key` (`qa-20261225-9bfe97-mcp`, all permissions) drove the transport checks on both endpoints. A key is bound to one workspace, so the cross-workspace checks ran on the QA user's Kratos session, which holds four workspaces (`bex`, `tian-personal`, `bex-canary` and one other).
- **No session (DoD 1):** on `/mcp` and on `/mcp/cloud-agents`, `tools/call` and `notifications/initialized` without an `Mcp-Session-Id` answered 404 `Invalid session ID` (`text/plain`), and so did `Mcp-Session-Id: abc`. The steps mcp-go takes before its session check answered first: a body that is not JSON got 400 `{"jsonrpc":"2.0","id":null,"error":{"code":-32700,"message":"request body is not valid json"}}`, a client's empty JSON-RPC response got 202, and `Content-Type: text/plain` got the go-sdk's 415 `Content-Type must be 'application/json'`, one of the differences left (w37/052). `initialize` answered 200 with an `mcp-session-<uuid>` id, and `list_workspaces` in that session was served on both endpoints.
- **`DELETE` and `GET` (DoD 2):** in a `/mcp` session with `bex-canary` selected, `DELETE` answered 200 with an empty body, and `get_selected_workspace` then answered `The currently selected workspace is: tea-daif693dqjvc73e7as3g`. On both endpoints, `GET` with `Accept: text/event-stream` answered 200 `Content-Type: text/event-stream`, sent nothing, and was still open when the client left after 8 s. It carries `Cache-Control: no-store`, w37/m1144's choice for every MCP answer. `DELETE` answered 200 with no body on `/mcp/cloud-agents` too, which has no `select_workspace`. Both verbs on both endpoints answered `Mcp-Protocol-Version: 2026-07-28` with 405, `Allow: POST` and `<VERB> is not supported in protocol version 2026-07-28: server-to-client messages use subscriptions/listen`. They answered `1999-01-01` with 400 `Unsupported protocol version: 1999-01-01`.
- **Selection (DoD 3):** in a session with `bex-canary` selected, `get_metrics` was served with no `workspaceId` and `resourceId` `srv-da40m1qii7bs73drbqlg`, a `tian-personal` service: it answered its `cpu_usage` series. The same call naming `workspaceId` `bex-canary` answered `resource belongs to workspace tea-da2isimlm39c739m4ofg, but this tool call targets workspace tea-daif693dqjvc73e7as3g. Ask the user to confirm …` with `isError: true`. `update_environment_variables` (`envVars: []`) and `list_environment_variables` on that service in the selection answered the same sentence. The service's env-var list read the same before and after (its count and sha256).
- **Stale selection:** rests on `TestMCPLeftSelectionAnswersTheToolsOwnError`. Production asks a payment method for every new workspace: `createWorkspace` with `plan: "hobby"` answered `PAYMENT_REQUIRED`. A walk changes no payment method, so no disposable workspace could be created, selected and deleted. Nothing was created.
- **Cleanup:** the key was revoked (204), the Kratos session logged out, and its jar and state file deleted. The sessions' selections are rows that lapse 24 hours after their last use.

### t005: POSTs without a session on production, 2026-12-18T09:13:51Z to 2026-12-25T09:13:51Z

- **Window:** the seven days from the rebuilt cluster's first bex-api pods, which completes t001's. 135 bex-api pods exported the counter. t004's first pin, `882ad4b76eee`, first ran at 2026-12-22T04:59Z (`kube_pod_container_info` image `edeee51416f0…`), and the last pod without it (`86240ad8ae3a…`, pin `96819d121ef8`) was gone by 05:01Z. So a pod started before 04:59Z served a POST without a session, and a pod started after it answered 404.
- **Query:** each pod's `max_over_time(bex_api_mcp_sessionless_requests_total[604800s])` at 2026-12-25T09:13:51Z, grouped by the pod's image. A series starts at 0 with its pod, so its maximum is that pod's count. The minute of each rise comes from a 1-minute range query.

| answer | endpoint | method | client | POSTs |
| --- | --- | --- | --- | --- |
| served, to 2026-12-22T04:59Z | `/mcp` | `tools/call` | `bex-qa-mcp` | 29 |
| served, to 2026-12-22T04:59Z | `/mcp` | `tools/call` | `curl` | 5 |
| 404, from 2026-12-22T04:59Z | `/mcp` | `tools/list` | none (no User-Agent) | 4 |
| 404, from 2026-12-22T04:59Z | `/mcp` | `other` | `bex-qa-mcp` | 4 |
| 404, from 2026-12-22T04:59Z | `/mcp` | `tools/call` | `curl` | 2 |
| 404, from 2026-12-22T04:59Z | `/mcp` | `tools/list` | `node` | 2 |
| 404, from 2026-12-22T04:59Z | `/mcp` | `tools/list` | `curl` | 1 |
| 404, from 2026-12-22T04:59Z | `/mcp` | `tools/list` | `bex-qa-mcp` | 1 |
| both | `/mcp/cloud-agents`, and every other method and client class | | | 0 |

- **Before the switch:** t001's 28 `bex-qa-mcp` POSTs (to 2026-12-21T22:56Z), one more at 2026-12-22T00:12Z, and 5 `curl` `tools/call` in one minute at 02:33Z.
- **After the switch:** clients other than `bex-qa-mcp` met the 404 nine times, all on `/mcp`. `curl` met it at 2026-12-23T04:09Z (1) and 2026-12-24T02:25Z (2), `node` at 2026-12-23T23:51Z and 2026-12-24T04:35Z (1 each), and a client with no User-Agent at 2026-12-24T23:34Z (4, `tools/list`). Each was one burst, and none came again after 2026-12-24T23:34Z. bex-api logs no request line or caller for the 404, so they cannot be told from bex's own probes; other sessions' hunts and checks of `/mcp` ran on those days. Over the seven days bex-api answered about 11,751 MCP POSTs (`increase(bex_api_http_request_duration_seconds_count{surface="mcp",method="POST"}[7d])`).
- The walk above added four `bex-qa-mcp` 404s at 2026-12-26T00:48Z, two on each endpoint.
- **Reproduce:** port-forward `svc/prometheus-server` in `monitoring` as under t001, then run the query above at the window's end, together with `max_over_time(kube_pod_container_info{namespace="bex-system",container="api",pod=~"bex-api.*"}[604800s])` for each pod's image.

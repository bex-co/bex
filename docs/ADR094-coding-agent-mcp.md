# ADR094 — Cloud Agents MCP: the bex cloud coding agent as a task-shaped toolset at `/mcp/cloud-agents`

**Status:** Proposed, 2026-10-30. Scheduled 2026-11-03 as `w21/m257`–`m260` (one milestone per D10 phase). **Phase 1 shipped (w21/m257, 2026-11-03)**, **phase 2 shipped (w21/m258, 2026-11-03)** and **phase 3 shipped (w21/m259, 2026-11-05)**: `state`/`steerable`/`outcome`, the `create_`/`send_` names, the `/mcp/cloud-agents` mount, `bex.cloud_agents`, idempotent create, `title`/`tags`/optional `branch`, `wait_agent_sessions`, and schema-validated structured output (`outputSchema`, `submit_result`, `outcome.result`). **Phase 4 shipped (w21/m260, 2026-11-05)**: the completion webhooks, the per-session `maxSpendUSD` ceiling and `outcome.cost.modelUSD`; sandbox compute joined it as `computeUSD`/`totalUSD` in w9-routine/m178 (2026-11-06, see D7 as built), with no raw `sandboxSeconds`. It amends [ADR025](ADR025-connect-an-agent.md) (a second, narrower MCP endpoint and one new scope) and builds on [ADR047](ADR047-cloud-coding-agent-sessions.md), [ADR051](ADR051-agent-session-transcript.md), [ADR065](ADR065-agent-session-archive.md), [ADR090](ADR090-agent-owned-delivery.md) and [ADR091](ADR091-agent-model-pricing.md). It does not change the session engine.

**Source:** user request 2026-10-30: deep-research Devin's MCP and our coding agent's APIs, then design a coding-agent MCP as part of our overall MCP offering. User decision 2026-11-02: the product line is **Cloud Agents**, at `/mcp/cloud-agents` (D1 § Naming).

**Related decisions:** [ADR006](ADR006-bex-api.md) (one core, thin REST/GraphQL/MCP adapters), [ADR012 §7](ADR012-auth.md) (OAuth 2.1 provider), [ADR020](ADR020-identifiers.md) (`ags-` ids), [ADR023](ADR023-usage-metering.md) (meters).

## Context

### What we already ship

The agent product is complete behind REST and GraphQL, and **MCP already has parity**: `lego/backend/internal/agentsessions/mcp.go` registers 15 tools (`spawn_agent_session`, `list_/get_agent_session`, `get_agent_session_capabilities`, `get_/update_agent_environment`, `get_agent_session_transcript`, `get_agent_session_tool_output`, `archive_/unarchive_/delete_agent_session`, `resume_agent_session`, `attach_agent_session`, `cancel_agent_session`, `steer_agent_session`). They sit on the one bex MCP server (`internal/api/server.go`, `modelcontextprotocol/go-sdk` v1.8.0, stateless streamable HTTP at `/mcp`), next to 176 other tools.

Parity is the problem. The tools mirror CRUD verbs designed for the dashboard, which holds an SSE stream open. An MCP client is an LLM in a tool loop, and it hits five gaps:

1. **No way to wait.** `spawn_agent_session` returns `phase: creating` and nothing else. The only progress signal is polling `get_agent_session`, and every poll costs the caller model tokens. The attach ticket unlocks the gateway's AI-SDK SSE stream, which an MCP client cannot consume.
2. **No compact result.** To learn what the agent did, a caller pages `get_agent_session_transcript`. Those are raw UI-message parts (reasoning, tool calls, diffs), so finding the final answer costs thousands of tokens.
3. **No machine-readable output.** A calling agent that wants `{tests_passed, files_changed, risk}` has to parse prose.
4. **No idempotency.** A client that times out and retries spawns a second session and a second sandbox, up to the five-per-workspace live limit.
5. **Drift.** `spawn_agent_session` says it "returns its sandbox attach ticket" and `resume_agent_session` says it mints one. Neither does; only `attach_agent_session` mints (`service.go:1422`). The tool vocabulary is also uneven: `spawn_` here, `create_` everywhere else.

The rest of the bex MCP offering frames all of this. One server exposes 191 tools, which is already more than several clients load comfortably. A caller that only wants a coding agent, such as an orchestrator, a CI bot or another vendor's agent, has to load the whole catalog and request `bex.write`. That scope can also delete services.

### What Devin does (research 2026-10-30)

Devin's API and MCP were checked against primary sources: the v1 and v3 OpenAPI specs downloaded from `docs.devin.ai`, and live unauthenticated probes of `mcp.devin.ai` and `mcp.deepwiki.com`.

- **One server, two modes.** `https://mcp.devin.ai/mcp` and `https://mcp.deepwiki.com/mcp` run the same FastMCP server (`serverInfo: DeepWiki 2.14.3`). Without auth it serves only the public-repo wiki tools (`read_wiki_structure`, `read_wiki_contents`, `ask_wiki_question`). With a `cog_` service-user key, a personal token or an OAuth token it adds the `devin_*` tools. Transport is streamable HTTP only; `/sse` returns 410. ([Devin MCP](https://docs.devin.ai/work-with-devin/devin-mcp.md), [DeepWiki MCP](https://docs.devin.ai/work-with-devin/deepwiki-mcp.md))
- **Standards OAuth, undocumented.** A 401 carries `resource_metadata` (RFC 9728) pointing at `api.devin.ai` (PKCE S256, public clients, client-ID metadata documents, scope `devin`). Enterprise keys and PATs pick the org with an `X-Org-Id` header. The docs describe only API keys.
- **Few, multiplexed session tools.** `devin_session_create` (batch-capable: prompt, title, playbook, tags, ACU limit), `devin_session_search`, `devin_session_interact` (operation enum: `get`, `get_messages`, `get_attachments`, `message`, `sleep`, `terminate`, `archive`, `unarchive`, `set_tags`), `devin_session_events` (`list`, `details`, `search`), and **`devin_session_gather`**. Gather blocks until a set of sessions settles (finished, errored, sleeping or waiting) "instead of polling in a loop". Platform admin sits in `devin_*_manage` tools (playbooks, knowledge, automations, MCP installs, reviews). The exact `devin_*` input schemas are visible only after authentication, so they are **unverified**.
- **REST v3** (`/v3/organizations/{org_id}/sessions`). Create takes `prompt` (required), `repos`, `playbook_id`, `knowledge_ids`, `secret_ids`, inline `session_secrets`, `max_acu_limit`, `tags`, `devin_mode`, `resumable`, `structured_output_schema` (Draft 7, ≤64 KB, no external `$ref`) and `structured_output_required`. When the schema is required, the agent must call an internal `provide_structured_output` tool with `is_final=true` before its turn ends. The response carries `status`, `status_detail`, `acus_consumed`, `pull_requests[{pr_url, pr_state}]`, `structured_output` and `parent_session_id`/`child_session_ids`. Messages go to `POST …/messages`, which auto-resumes a sleeping session. Pagination is by cursor (`first`/`after` → `end_cursor`, `has_next_page`). ([v3 overview](https://docs.devin.ai/api-reference/v3/overview.md), [structured output](https://docs.devin.ai/api-reference/structured-output))
- **Two-level state.** `status` follows the lifecycle (`new → claimed → running → suspended ⇄ resuming → exit | error`). `status_detail` gives intent or the suspension reason: `working`, `waiting_for_user`, `waiting_for_approval`, `finished`, `inactivity`, `out_of_credits`, `usage_limit_exceeded`, and so on. A finished task usually reads `running/finished` and then sleeps, so "done" is never a terminal status.
- **Gaps.** v3 dropped v1's `idempotent` flag and its `is_new_session` signal; create documents an unexplained 409. There is no outbound completion webhook; the official sample polls every 10 s. Rate limits and the ACU price are unpublished. Tool names drift between the docs and the live server (`ask_question` vs `ask_wiki_question`).

The comparable offerings take the same task-API shape. Cursor Cloud Agents v1 uses a client-supplied `agentId`, follow-up `runs`, SSE `/runs/{id}/stream`, and the states `FINISHED|ERROR|CANCELLED|EXPIRED`. The GitHub MCP server's `assign_copilot_to_issue` / `create_pull_request_with_copilot` make the draft PR both the handle and the result. Jules v1alpha has `sessions:sendMessage`, `:approvePlan` and an `activities` feed. OpenAI's Agents API beta has durable sessions with streaming or webhooks.

**What to take:** a blocking wait tool, a two-level status that makes "needs a human" and "out of money" machine-readable, a schema-validated structured result, a per-session spend ceiling, a narrow toolset, and standards OAuth. **What to avoid:** an ambiguous "done", missing idempotency, missing completion push, operation-multiplexed tools whose read and write calls share a single annotation, and docs that drift from the server.

## Decision

### D1 — One server, a coding-agent toolset, two mount points

The coding agent stays inside the one bex MCP server (ADR006: one core, thin adapters). There is no second server binary and no second auth stack. Each tool now belongs to a named **toolset**. `cloud-agents` is the first toolset with a mount of its own:

| Endpoint | Serves | For |
| --- | --- | --- |
| `/mcp` | every toolset (unchanged) | an agent that operates the whole platform |
| `/mcp/cloud-agents` | the `cloud-agents` toolset (D2) plus `list_workspaces` and `list_repos` | an orchestrator, CI bot or third-party agent that only delegates coding work |

Both mounts share the auth middleware, rate limiter, workspace binding (`workspaceId` per call, `api/mcp_workspace.go`), scope gate and core error mapping. _Amended 2026-12-29 and 2026-12-30 ([w37/082](../.pm/w37/done/082.md), [w37/083](../.pm/w37/done/083.md), [w37/084](../.pm/w37/done/084.md), [w37/085](../.pm/w37/done/085.md), [w37/m1154](../.pm/w37/done/m1154/README.md), [w37/087](../.pm/w37/done/087.md), [w37/088](../.pm/w37/done/088.md), [w37/089](../.pm/w37/done/089.md)):_ three refusals differ. One is a call to a tool outside the toolset. `/mcp/cloud-agents` answers it as Devin's MCP server answers a tool it does not serve, a tool result with `isError` and the text `Unknown tool: '<name>'` (the name as Python's `repr` writes it; FastMCP's `call_tool`, read live on `mcp.deepwiki.com`, the server `mcp.devin.ai` runs). `/mcp` answers Render's mcp-go JSON-RPC `-32602` `tool '<name>' not found: tool not found` (`mcpUnknownCloudAgentsTool` and `mcpToolNotFound`, `api/mcp_workspace.go`). This reverses [w34-routine/067](../.pm/w34-routine/done/067.md), which had moved the cloud-agents refusal to a JSON-RPC error after the MCP specification. The other is a message Devin's MCP server refuses before or instead of a method's handler. That server is the Python SDK's 2.x streamable-HTTP transport under pydantic 2.12, whose 2.3.0 release answers every row [w37/m1154](../.pm/w37/done/m1154/README.md) posted as it does (read live on `mcp.deepwiki.com`, 2026-12-29). Its transport reads the body with pydantic-core's JSON parser and the union of the four JSON-RPC models before any session. A body the parser cannot read answers HTTP 400 `application/json`, `"id":null`, `-32700` `Parse error: <its words, line and column>`. A message none of the models holds answers HTTP 400, `"id":null`, `-32602` `Validation error: N validation errors for union[JSONRPCRequest,JSONRPCNotification,JSONRPCResponse,JSONRPCError]` with pydantic's lines for each model: params that are no object, a `jsonrpc` other than `"2.0"`, a `jsonrpc` or `method` missing or under another name, a batch, each input in Python's `repr`, cut past 50 bytes to its first 25 and last 24. A notification, a request whose id is neither an integer nor a string, and a client's response or error are acknowledged with 202 and no body, and nothing runs. A method the server does not serve answers `-32601` `Method not found` with the method as `data`. The request models of `initialize`, `ping`, `tools/list` and `tools/call` refuse params they do not hold with `-32602` `Invalid request parameters` and `data` `""`. They read each member by its exact name, the last of two with one name, the rest ignored, and an integer, a bool or a float in pydantic's lax mode. A `tools/call` is refused for `arguments`, `_meta`, `task` or `inputResponses` of the wrong kind, a `name` missing or no string, a `progressToken` or `ttl` that is no integer, params missing or null, and an input response that is no sampling, roots or elicitation result. A `requestState` that is not null it refuses first, with `-32602` `Invalid or expired requestState` and `data` `{"reason":"invalid_request_state"}`. `initialize` needs `protocolVersion`, `capabilities` and `clientInfo` of their kinds. A `tools/list` lists every tool whatever its cursor. `/mcp/cloud-agents` answers each of these the same, at the same point, ahead of its sessions, and serves what that server reads as it reads it (`readDevinMessage` and `devinMessage.dispatch`, `api/mcp_devin.go`). A refused `initialize` opens no session. Claude Code 2.1.358 goes on in its session after the 400. Codex 0.180.0 waits out its 300 s for the refused call's answer, cancels it and goes on, as it does against Devin's own server. Since [w37/087](../.pm/w37/done/087.md) (2026-12-30) every request's answer on `/mcp/cloud-agents`, a refusal after the transport's included, comes as Devin's server writes it (read live on `mcp.deepwiki.com`). It is HTTP 200 `text/event-stream` with `X-Accel-Buffering: no` and `no-transform`, and bex's `no-store` where Devin's reads `no-cache` ([ADR018](ADR018/identity-workspaces-account.md)). Each message is one event, `event: message` and its `data:` line, every line ended with `\r\n`, sse-starlette's separator. A string is written as pydantic-core writes it: `<`, `>`, `&`, U+2028 and every other character as it is, only `"`, `\` and the controls escaped (`devinAnswerWriter`, `devinEncoded`, `api/mcp_devin.go`). While a request is answered, the stream carries sse-starlette's `: ping - <UTC time>` comment every 15 s. The stream starts with its first event, or with that ping, where Devin's transport sends its headers at once, since the go-sdk's own refusals come before its stream. Claude Code 2.1.358, Codex 0.180.0 and OpenCode 1.19.6 list both endpoints' tools on loopback, 41 and 273, and call them, through answers that carry pings and through a `-32602` on the stream, which each reads as the call's error. Its `tools/list` is never compressed, 174 KB on the wire within the 256 KiB budget ([ADR006](ADR006-bex-api.md) § Transports & auth). Since [w37/088](../.pm/w37/done/088.md) (2026-12-30) its `initialize` advertises what Devin's server advertises, whatever the protocol version and the client's capabilities: `logging`, `prompts` and `resources` with `subscribe` false beside the tools, each with `listChanged`. It answers their methods as that server answers them with none to offer, read live on `mcp.deepwiki.com`, whose FastMCP 4 on the Python SDK 2.3.0 a local copy matched on every row. `prompts/list`, `resources/list` and `resources/templates/list` answer empty lists whatever the cursor. `logging/setLevel` answers `{}` for any of the eight levels. `prompts/get` answers `-32602` `Unknown prompt: '<name>'`, and `resources/read` `-32602` `Resource not found: '<uri>'` with `data` `{"uri":…}`, each in Python's `repr`. `resources/subscribe`, `resources/unsubscribe` and `completion/complete`, which it has no handler for, answer `-32601` `Method not found` once their params pass. Params their request models do not hold answer `-32602` `Invalid request parameters` first, and a `requestState` that is not null on `prompts/get` or `resources/read` answers `Invalid or expired requestState` before that, as on `tools/call` (`devinOwnMethods`, `api/mcp_devin.go`). bex offers no prompt and no resource: its tools answer everything an agent reads there, and nothing is offered again as a resource that a tool call would not return. It takes a log level and sends no log message at any level, as before. Claude Code 2.1.358 now lists the prompts and resources at connect, each answered within 4 ms beside the tools, and Codex 0.180.0 lists the resources only when its model asks. Neither starts slower than on `/mcp`, which still advertises tools alone. Since [w37/089](../.pm/w37/done/089.md) (2026-12-30) it reads a POST's headers first, as that server does, read live on `mcp.deepwiki.com` (`routeDevinPost` and `answerDevinModern`, `api/mcp_devin_headers.go`). A `Content-Type` that does not start with `application/json`, in any case, answers HTTP 400 `Invalid Content-Type header` in plain words with no content type. An `Mcp-Protocol-Version` header that names none of the four versions the handshake reaches, an empty one included, goes to that server's 2026-07-28 entry. None, or one of the four, goes to its handshake transport, which reads no protocol version from the params' `_meta`. There an `Accept` without both `application/json` and `text/event-stream`, or a wildcard for them, answers `406`. Then a `Content-Type` whose types before its first `;` hold no exact `application/json` answers `415`. Each is `-32600` with `"id":null`. The 2026-07-28 entry answers an `Accept` without both `406` with no body, and a body Python's `json.loads` cannot read `-32700` `Parse error`. A notification answers `202` with no body in 2026-07-28 and `-32022` `Unsupported protocol version` in any other version. Anything but a single request answers `-32600`, and a routing header sent twice `-32020`. Its envelope ladder answers `-32602`, `-32020` and `-32022`. Each is HTTP 400 in `json.dumps`' ASCII bytes. Claude Code 2.1.358 sends `Accept: application/json, text/event-stream` and probes `server/discover` in 2026-07-28 before `initialize`, a request that entry serves. `/mcp/cloud-agents` answers the probe as `/mcp` does, `-32022` with the four versions it speaks, and Claude Code goes on to `initialize`. Codex 0.180.0 sends `Accept: text/event-stream, application/json` and no probe. Both list 41 tools on loopback and call one. Left, filed: the requests the 2026-07-28 entry serves ([w37/m1155](../.pm/w37/m1155/README.md), promoted from [w37/090](../.pm/w37/done/090.md)); `GET`, `DELETE` and a body past 2 MiB ([w37/091](../.pm/w37/091.md)); a served request whose params hold `NaN` or `Infinity` ([w37/092](../.pm/w37/092.md)); and, on production, a stream that reaches the client without its `X-Accel-Buffering: no` and a refusal on it that carries a `Content-Length` where Devin's is chunked ([w37/095](../.pm/w37/095.md)). `/mcp` reads such `arguments` as no arguments, as Render's tools do (`mcpUnreadArguments`, `api/mcp_workspace.go`), and every message as mcp-go reads it, its answers unchanged. The third is a call that names no workspace from a caller with several. `/mcp` answers Render's `config.ErrNoWorkspace` sentence, whose last sentence points at `select_workspace`. `/mcp/cloud-agents` does not serve that tool, so it answers the same three steps without that last sentence (`errNoWorkspaceCloudAgents`, `api/mcp_workspace.go`). Devin's server has no such refusal to follow: without an `X-Org-Id` header its tools act in the first organization the user joined (its `initialize` instructions, read live on `mcp.deepwiki.com` on 2026-12-29). `/mcp/cloud-agents` advertises the same RFC 9728 metadata with that resource URL. Toolsets are a registration tag (`mcputil.AddTool(..., mcputil.Toolset("cloud-agents"))`), not separate packages, so they cannot drift from `/mcp`. Later toolsets (`deploys`, `data`, …) can use the same mechanism, but none is decided here.

**Naming (user decision 2026-11-02).** The product line is **Cloud Agents**. Every customer-facing surface uses that one name:

| Surface                           | Name                |
| --------------------------------- | ------------------- |
| Product (docs, pricing, invoices) | Cloud Agents        |
| MCP mount                         | `/mcp/cloud-agents` |
| Toolset tag and stdio flag        | `cloud-agents`      |
| Server name in connect snippets   | `bex-cloud-agents`  |
| OAuth scope (D9)                  | `bex.cloud_agents`  |

The internal resource keeps its name, `agent_session` / `ags-`. The CLI keeps the short `bex agent …` noun, because in a terminal the local launchers already have their own names (`bex edit`, and `bex code` until its removal on 2026-12-28). Its help text names Cloud Agents.

Why this name:

- **It is the established category name.** Cursor calls them Cloud Agents, GitHub calls them the Copilot cloud agent, and OpenAI has Codex cloud.
- **It separates bex's three kinds of agent:** local launchers, the desktop agent panel, and cloud sessions.
- **It tells the consent screen what is at stake:** an agent that runs on bex, spends money, and pushes a branch.
- **It is plural, like `/v1/agent-sessions` and the dashboard's `/agents`.** Customers run several cloud agents at once. A singular form only reads well behind a persona name, as in "Copilot cloud agent".

Rejected names:

- **`/mcp/agents` and `/mcp/agent`.** In MCP, every client is an agent, so "connect your agent to `/mcp/agent`" is self-referential, and neither name says which bex agent is meant.
- **`/mcp/bex-agents`.** The brand already sits in the host.
- **`/mcp/coding-agents`.** Too narrow: repo-less sessions exist, and FRFAQ002 points at non-coding work.
- **`/mcp/tasks`.** It collides with the MCP Tasks primitive (D6).
- **`/mcp/workers`.** It collides with Render's Background Worker service type.
- **`/mcp/sessions`.** That is internal vocabulary.

A persona name for the agent (the Devin and Jules pattern) and a separate `agents.bex.co` host stay open. Either would arrive as an additive alias; `/mcp/cloud-agents` is never removed.

A Devin-style **anonymous public mode** is rejected: every bex agent turn costs a sandbox and model tokens (Alternatives).

### D2 — The `cloud-agents` toolset: task-shaped, not CRUD-shaped

The toolset has nine tools. Each one has its own name, so `readOnlyHint`/`destructiveHint` annotations and the scope matrix stay per-tool. Devin's `operation` multiplexing is rejected because one annotation would have to cover both read and write calls (see Alternatives).

| Tool | Kind | What it does |
| --- | --- | --- |
| `get_agent_session_capabilities` | read | Preflight: GitHub connected, model ready, agent profiles, `ready`; each profile carries `model` and `models`, the model a session runs when it names none and the ones it may name (w10/m516). |
| `create_agent_session` | write | Starts a task (D3, D4, D5). It is the canonical name; `spawn_agent_session` stays on `/mcp` as an alias. |
| `wait_agent_sessions` | read | Blocks until sessions settle (D6). |
| `get_agent_session` | read | Session view plus the new `outcome` block (D7). |
| `list_agent_sessions` | read | Unchanged filters; adds `state` and `tag` filters (D7). |
| `send_agent_session_message` | write | A follow-up turn. It is the canonical name for `steer_agent_session` (alias kept) and also accepts a per-turn `outputSchema` and a `model` that switches the session's model from this turn (w10/m516). |
| `get_agent_session_transcript` | read | Unchanged; the escape hatch when `outcome.summary` is not enough. |
| `get_agent_session_tool_output` | read | Unchanged. |
| `cancel_agent_session` | destructive | Unchanged. |
| `set_agent_session_tags` | write | Added by w7/m296 (2026-11-09): replaces all of a session's tags, Devin v3's `PUT …/tags`. |

**Left off `/mcp/cloud-agents`:** `attach_agent_session` (a ticket for an SSE stream an MCP client cannot read), `resume_agent_session` (a message already re-dispatches), archive, unarchive, delete, and the admin-only environment tools and `update_agent_session` (w10/m599). All of them remain on `/mcp`.

**A text names only tools its endpoint serves (w34-routine/607, 2026-12-25).** Both endpoints serve one text per tool, so a text that `/mcp/cloud-agents` serves says what happens without naming a tool left off it, or names it as `<tool> on /mcp`. `TestMCPTextsNameOnlyToolsTheirEndpointServes` checks every title, description and schema on both.

**Description fixes ship first and alone.** `spawn_` and `resume_` stop claiming to return tickets. A new golden test pins every agent tool's name, description, input schema and annotations, so any later edit has to change the golden file and the docs together (Devin's drift is the lesson).

### D3 — `create_agent_session` input

The input is the current `CreateRequest` (`ownerId` becomes `workspaceId`; `repo`, `branch`, `agentConfig{agent, model, task, template}`, `egressAllowlist`) plus these fields:

| Field | Meaning |
| --- | --- |
| `idempotencyKey` | D4. |
| `outputSchema` | D5. JSON Schema; makes the turn's result machine-readable. |
| `outputRequired` | Default `true` when `outputSchema` is set. |
| `title` | Display title. Defaults to the first line of `task`. |
| `tags` | ≤ 20 tags, each `[a-z0-9:_-]{1,64}`, for filtering and cost attribution. Stored in a new `agent_sessions.tags text[]`. Replaceable after create (w7/m296). |
| `maxSpendUSD` | A per-session ceiling on the ADR091 customer price (D8). |
| `branch` | Becomes **optional**. When omitted, the server picks `bex-agent/<ags-id>`. An LLM should not have to invent a branch name that passes the `bex-agent/` prefix rule. |

Batch create (Devin's `devin_session_create` takes several prompts) is not added. MCP clients already issue parallel tool calls, and one session per call keeps idempotency and errors per session.

**Amendment (w7/m296, 2026-11-09): tags are editable, the creator is visible.** Devin replaces a session's tags after create (v3 `PUT /v3/organizations/{org_id}/sessions/{devin_id}/tags`, "Replace all tags on a session"), so bex does too: REST `PUT /v1/agent-sessions/{id}/tags` with `{"tags": [...]}`, GraphQL `setAgentSessionTags(id, tags)` and MCP `set_agent_session_tags`, all with the create rules above. `[]` clears the tags; a missing `tags` key is a 400. Like every other mutation verb it is refused on an archived session (`409 AGENT_SESSION_ARCHIVED`, ADR065 D1). The title stays create-time. Every session read also carries `createdBy`, the subject that started it (ADR102 D9's column), and the list takes `mine` (the caller's own sessions, Devin's sidebar default) and a repeatable `createdBy` (Devin v3 `user_ids`, at most 20); `set_agent_session_tags` is in the `cloud-agents` toolset.

**Amendment (w10/m599, 2026-11-23): a workspace admin changes a session's `gh` binding after create.** Devin's session security profile is "changed later from the session's settings" ([Security profiles](https://docs.devin.ai/product-guides/security-profiles), re-read 2026-11-23), so `/mcp` adds `update_agent_session`: `id`, `agentConfig.githubCli` (`true`, `false`, or an explicit `null` to inherit) and `resetGithubCli`, the same verb as REST `PATCH /v1/agent-sessions/{id}` and GraphQL `updateAgentSession`. Only a workspace admin changes the binding (`AGENT_SESSION_GITHUB_CLI_LOCKED`, `admin_required`), nobody turns `gh` on under a mandatory off (`mandatory`), a call that keeps the stored binding is never refused, and an archived session is refused `AGENT_SESSION_ARCHIVED`. An off refuses the session's next `gh` call, and an on reaches it from its next turn ([ADR047 D2](ADR047-cloud-coding-agent-sessions.md#automations-and-sessions-bind-their-own-gh-over-a-mandatory-workspace-floor-amendment-w10m561-2026-11-22)). It is an admin verb, so it stays off `/mcp/cloud-agents`.

**A `/bex` takeover needs no amendment (w9-routine/m348, 2026-11-12).** A `/bex` comment on a PR no session works on starts a session that takes that PR over ([ADR047 D11](ADR047-cloud-coding-agent-sessions.md#d11--pr-feedback-steers-the-session-w9-routinem344-2026-11-12)). Its branch is still its own `bex-agent/<ags-id>`, so the prefix rule stands at every Git, mint, label and create boundary, unchanged. The takeover updates the PR's branch by fast-forward through the GitHub API instead:

- **Recorded, never inferred.** `agent_sessions.takeover_pr_number` and `takeover_head_ref` (migration 0239) hold the taken-over PR and its head branch, and `0`/empty for every other session. Only the internal PR intake sets them, through a create option no REST, GraphQL or MCP input decodes; a REST body naming one is refused by strict decoding. `branch` keeps the `bex-agent/` rule (`400 AGENT_SESSION_INPUT_INVALID`), now with the same ref-component rules as the public-Git ref check (`core.ValidGitRefName`).
- **Started from the PR's head.** The driver creates `bex-agent/<ags-id>` at the PR head branch's commit (`BEX_AGENT_BASE_BRANCH`), so the agent works on the PR's code.
- **Fast-forward only.** On a takeover session, `open_or_update_draft_pr` reads the session branch's head on GitHub and moves the PR's head branch there with `PATCH /repos/{o}/{r}/git/refs/heads/{head}` and `force: false`, through a repository-scoped `contents:write` installation token (with `workflows:write` where the installation grants it, [ADR047 D2 amendment w10/014](ADR047-cloud-coding-agent-sessions.md#workflow-files-amendment-w10014-2026-11-18)). It compares the two first (`GET …/compare/{head}...{sha}`): behind or diverged is `pr_branch_diverged` with the merge to run, identical writes nothing, and only ahead is written. GitHub refuses a non-fast-forward too, and a 422 on the write is then a branch protection rule or ruleset, answered `pr_branch_protected`, which the agent must not retry. A rebase or force-push of the session branch, by mistake or by prompt injection, therefore cannot rewrite the PR's history, which the gateway could not prevent on a pushable branch: it sees only old and new object ids. The verb opens no PR and never touches the title, body or draft state, and answers `takenOver: true`.
- **Only same-repository PRs, never the default branch.** The intake refuses a fork PR, a PR whose head is the default branch, a protected head, a head that is another session's `bex-agent/` branch, and a closed or merged PR; the PR verb re-reads the default-branch and same-repository rules on every call. The commenter must be someone who could push that branch: `write` or `admin`, linked to a member with `can_create`. Client idempotency keys may not use the platform's namespaces: the intake's `github-pr-`, the spawn verb's `spawn:` and the automation scheduler's `aut:`.
- **One live session per PR.** A takeover create and a takeover unarchive take one per-pull-request advisory lock and are refused (`409 AGENT_SESSION_PULL_REQUEST_OWNED`) while another live session works on the PR.

### D4 — Idempotent create

`idempotencyKey` (1–128 printable ASCII characters) is unique per workspace for 24 h, enforced by a partial unique index on `agent_sessions(tenant_id, idempotency_key)`.

- **Same key, same normalized request:** returns the existing session with `created: false`. No second sandbox is created.
- **Same key, different request:** `409 AGENT_SESSION_IDEMPOTENCY_KEY_REUSED`. Unlike Devin's bare 409, the code names the cause.
- **A blank key**, `""` or spaces, in the header too: `400 AGENT_SESSION_IDEMPOTENCY_KEY_INVALID`. Read as no key, it left the retry it was sent to guard free to start a second session (w34-routine/622). A message's key follows the same rule.

REST gets the same behavior from an `Idempotency-Key` header, and GraphQL from an `idempotencyKey` argument. `created` appears on every create response, on all three transports.

### D5 — Structured output through the in-sandbox `bex` MCP server

If a turn carries `outputSchema`, the driver adds a second tool to the in-sandbox `bex` stdio MCP server (`lego/agent-image/driver/src/mcp-bex.ts`, beside `open_or_update_draft_pr`):

`submit_result({ result, final })` validates `result` against the turn's schema in the driver and returns the validation errors to the agent, so it can fix the result and call again. It then posts the result through the gateway to a new internal verb, `/v1/agent-session-results`, which is authorized the same way as the ADR090 pull-request verb. The **last valid** submission of the turn wins. A non-final submission is a partial value and can be polled while the turn runs, which mirrors Devin's notepad model.

- **Schema limits:** JSON Schema Draft 7, as Devin's `structured_output_schema` is ("JSON Schema (Draft 7) for validating structured output. Max 64KB. Must be self-contained", Devin's v3 OpenAPI, read 2026-12-23), or 2020-12 when the schema declares it in `$schema` or uses a keyword only 2020-12 has, ≤ 64 KiB, no external `$ref`, validated at create or message time (`400 AGENT_SESSION_OUTPUT_SCHEMA_INVALID`). Result ≤ 256 KiB. _Amended 2026-12-23: this read every schema as 2020-12 and refused a declared Draft 7 one, which Devin's callers send; an undeclared schema with a 2020-12-only keyword keeps that reading._
- **Overlay:** the ADR090 D2 platform overlay gains one paragraph. When a schema is attached, the agent must call `submit_result` with `final: true` before ending the turn.
- **Missing result:** if `outputRequired` holds and the turn ends without a final valid result, the driver issues **one** bounded reminder prompt inside the same turn. If the result is still missing, the turn ends `failed` with `failureReasonCode: STRUCTURED_OUTPUT_MISSING`. Any PR the agent opened stays on the session either way.
- **Storage:** `agent_session_turns.output_schema jsonb` and `.result jsonb`. The result is exposed in `outcome.result` (D7) and on the transcript turn.

Repo-less (chat-only) sessions support structured output too, which makes "research this and answer in this shape" a first-class use.

**As built (w21/m259, 2026-11-05).**

- **Inputs.** `outputSchema` (a JSON object; GraphQL takes it as JSON text) and `outputRequired` ride `create_agent_session` and `send_agent_session_message` on REST, GraphQL and MCP. The schema is compiled in that dialect (`compileOutputSchema`) with a loader that refuses every reference leaving the document, so an external `$ref`, a `$schema` other than Draft 7 or 2020-12, an oversize or uncompilable schema, or a NUL character is `400 AGENT_SESSION_OUTPUT_SCHEMA_INVALID`. `outputRequired` without a schema is `400 AGENT_SESSION_INPUT_INVALID`. The normalized contract is part of the idempotency digest. A follow-up turn never inherits the previous turn's contract.
- **Storage.** Migration 0200 adds `agent_session_turns.output_schema jsonb`, `.output_required`, `.result jsonb` and `.result_final`. `result_final` is what separates a partial value from the turn's answer.
- **Verb.** `submit_result` posts `{result, final}` to `POST /agent-results/<b64 ns>/<b64 session>` on the gateway's agent listener, the session-label-only Pod rule the share route uses, so repo-less sessions submit too. The gateway forwards a kind-tagged `submit-result` envelope with its own MAC domain to bex-api's `/v1/agent-session-results` (on the gateway's `BEX_INTERNAL_API_URL`). bex-api re-reads the session, applies the current-sandbox rule, and validates the result against the schema stored on the turn before it keeps it; the driver's check only spares the agent a round trip. Refusals use the PR verb's vocabulary plus `not_expected` and `schema_mismatch`.
- **Last valid wins.** A later valid submission replaces an earlier one. A non-final submission is accepted but never replaces one already declared final.
- **Secrets.** _Added 2026-12-29._ bex-api stores a result with `[redacted:NAME]` where it held a session secret's value, after the schema check and before the write, so every read and the webhook show what the transcript shows ([ADR098 D6](ADR098-agent-session-secrets.md#d6--redaction-before-persistence)).
- **Read side.** `outcome.result` is the current turn's final result, or absent; a partial value is readable on the transcript turn (`result`, `resultFinal`, `outputSchema`, `outputRequired`) while the turn runs. Like `summary` and `files`, `outcome.result` is computed on the single-session read and in `wait_agent_sessions`, not on list pages.
- **Missing result.** The driver reads the result record the MCP server writes, sends exactly one reminder inside the same turn before the delivery check, and reports `output` in its status file. The failure itself is decided by bex-api: the Completer fails a `succeeded` turn whose contract is required and has no stored final result with `failureReasonCode: STRUCTURED_OUTPUT_MISSING`, so a sandbox cannot claim a result it never submitted. The PR fields stay on the row.
- **Driver.** The schema reaches the sandbox as `BEX_AGENT_OUTPUT_SCHEMA` beside `BEX_AGENT_RESULT_URL` and `BEX_AGENT_OUTPUT_REQUIRED`, per turn, because every turn runs in a fresh sandbox. The driver validates with Ajv in the same dialect (`isDraft7` in `submit-result.ts`, no remote loading). The overlay paragraph, which carries the schema text, and the `submit_result` tool exist only on a turn with a schema.

### D6 — `wait_agent_sessions`: server-side waiting

The input is `{ ids: [ags-…] (1–20), until: "any" | "all" (default "all"), timeoutSeconds (1–25, default 25) }`. The tool returns `{ sessions: [AgentSessionSummary], settled: [ids], timedOut: bool }`, where a summary is `id, state, outcome` (D7). A session counts as **settled** when its `state` is anything but `working`.

- **Mechanism:** the handler reads the sessions once, then waits on Postgres `LISTEN agent_session_state` (a `NOTIFY` is added to the store's phase and turn writes), with a 2 s re-read fallback. No pod affinity is needed, which keeps the transport stateless (ADR025).
- **Progress:** if the client sent a `progressToken`, each state change also emits `notifications/progress` with the summary line.
- **Why 25 s:** bex-api's `HTTPWriteTimeout` is 30 s (`internal/api/graphql_cost.go`), and several MCP clients time out tool calls at about 60 s. An MCP call has 26 s in all (`core.MCPCallBudget`), and a wait keeps the last second of them for its answer, so what the gates in front of it took shortens it (w34-routine/613). The description tells the model to call again when `timedOut` is true. A 25 s blocking call is a small fraction of the per-poll token cost. Raising the deadline for this one route with `http.ResponseController.SetWriteDeadline` is a later tuning knob, not part of this decision.
- **Rate limiting:** the call counts once against the caller's read budget, however long it blocks.

**MCP Tasks.** The 2025-11-25 MCP spec adds an experimental task-augmented `tools/call` for long-running work. Once go-sdk and the major clients support it, `create_agent_session` and `send_agent_session_message` should accept task augmentation, and `wait_agent_sessions` becomes the fallback for clients without it. That is a watch item; this ADR does not depend on it. go-sdk v1.8.0 support is **unverified**.

### D7 — `state` and `outcome`: one explicit answer to "is it done?"

`phase` (ADR047) stays the lifecycle field. Every session view on REST, GraphQL and MCP gains a derived, coarse **`state`**:

| `state` | When | Terminal for this turn? |
| --- | --- | --- |
| `working` | phase `creating`, `running`, `resuming`, `redispatching`, `canceling` | no |
| `needs_input` | reserved and never emitted: cloud agent sessions run unattended and never pause for a person ([`DO_NOT_DO.md` #APPROVAL-MODE](../.pm/DO_NOT_DO.md); ADR100 withdrawn) | — |
| `succeeded` | phase `completed` | yes |
| `failed` | phase `failed`; see `failureReasonCode` | yes |
| `canceled` | phase `canceled` | yes, session closed |

`steerable: bool` is reported beside it, so a session that finished its turn but still accepts messages is never ambiguous. This is the fix for Devin's `running/finished`. `state` is computed in `agentsessions.toView`, so all three adapters get it at once.

**`outcome`** is the compact result an LLM reads instead of the transcript:

```json
{
  "state": "succeeded",
  "steerable": true,
  "turn": 2,
  "summary": "Added retry with jitter to the webhook sender; unit tests pass.",
  "pullRequest": {
    "url": "…/pull/412",
    "number": 412,
    "headSha": "9f2c…",
    "draft": true
  },
  "result": { "tests_passed": true, "files_changed": 3 },
  "deliveryNote": "",
  "failureReasonCode": "",
  "cost": { "modelUSD": "0.42", "sandboxSeconds": 611 }
}
```

- **`summary`** is the final assistant text part of the latest completed turn, clipped to 4,000 characters with the same head-and-tail rule as tool output (ADR051). It is derived from the transcript, so no new agent behavior is needed.
- **`result`** is D5's validated output, or null.
- **`cost`** is null until ADR091's `agent_model_cost_microusd` meter ships. It is a decimal string, so float rounding never shows up in money.

**As built (w21/m260, 2026-11-05).** `outcome.cost` is `{modelUSD}` and is absent when the session made no priced request (a workspace's own model key, or nothing run yet). `modelUSD` is the sum of the session's recorded `agent_model_usage_events.price_microusd`, the events ADR091 bills from, written as an exact decimal string with two to six fractional digits (`"0.42"`, `"0.001234"`), so it matches the meter to the micro-dollar. (`get_agent_session_model_cost` rounds the same events to the cent for display.) Like `summary` and `result`, it is computed on the single-session read, in `wait_agent_sessions` and in the webhook payload, not on list pages. GraphQL spells it `outcome { cost { modelUSD } }`. **`sandboxSeconds` is not shipped.** bex meters sandbox compute per OpenSandbox sandbox in weighted milli-vCPU seconds (`sandbox_meter_states`, keyed by sandbox id), and every turn runs in a fresh sandbox whose id is not kept per session, so there is no per-session figure to report; wall-clock turn time would not be the metered quantity. Adding it needs a durable session-to-sandbox attribution first.

**As built (w9-routine/m178, 2026-11-06; user decision 2026-11-06).** `outcome.cost` is `{modelUSD, computeUSD, totalUSD}`. Like Devin's single per-session consumption figure, `totalUSD` is the one number to compare with the bill, and the parts say where it went. No raw `sandboxSeconds` is exposed.

- `computeUSD` is the sandbox compute the meter attributed to the session's sandboxes, priced at the billed `sandbox_compute_seconds` rate (`pricing.yaml` `sandbox.usdPerWeightedSecond`, exact rational, rounded to the micro-dollar).
  - _Amended 2026-11-24 (w6/m566): it follows the bill across the agent switch._ From `sandboxUsage.agentBilledFrom` (2026-11-26T00:00:00Z) a session's sandbox is billed for used CPU and allocated memory instead (ADR030 §17). `computeUSD` is then the weighted compute of the hours before that instant, plus the CPU-seconds and GiB-seconds billed from it, each at its billed rate. The sum is exact and rounded once to the micro-dollar, so it equals what the session's rows cost.
  - Migration 0345 adds the two running totals beside `compute_milli_seconds`.
  - _Amended 2026-12-03 (w1/m759): one pricing path for every sandbox._ The function that prices `computeUSD`, `pricing.Sheet.SandboxMicroUSD` (renamed from `SandboxSessionMicroUSD`), also prices a sandbox group's sandbox's own Cost in its drawer (GraphQL `Sandbox.cost`), from the sandbox's billed rows (ADR023 § Sandbox CPU billed on use). It therefore prices a suspended sandbox's retained image too, at `sandboxSnapshot.usdPerGBSecond`, which an agent session's totals never carry. Its four rates are the usage estimate's, and `outcome.cost` is unchanged.
  - The `maxSpendUSD` ceiling (D8) is unchanged: it bounds the session's model spend only, and never counted sandbox compute.
- `totalUSD` is `modelUSD + computeUSD`.
- All three are micro-dollar decimal strings in the same format, so `"0.00"` is a zero part. The cost is absent when the session has neither a priced model request nor attributed compute, or when a read fails (below).

**Attribution.** Migration 0206 adds `agent_session_sandboxes`, a durable sandbox → session map with a running `compute_milli_seconds` total.

- **Binding.** A trigger binds a sandbox whenever `agent_sessions.sandbox_id` adopts it, on first dispatch and on re-dispatch. The binding starts from what `usage_hourly` already holds for that sandbox.
- **Accrual.** Each meter accrual adds to the session's total under the meter's per-sandbox advisory lock, which the trigger takes too. A disappeared sandbox's final interval also counts.
- **Why a running total.** `usage_hourly` is pruned, so the figure cannot be summed from it later.
- **Older sessions.** Sandboxes reaped before migration 0206 are not attributed, and those sessions read `computeUSD` `"0.00"`. Two sessions live across the rollout can also undercount:
  - a sandbox metered by a pod still running the old binary after the migration;
  - hours already compacted out of `usage_hourly` before its binding.
- **Read failures.** If either part's read fails, the cost is absent. A total that silently left one part out would understate the bill while reading as authoritative.

GraphQL spells the fields `cost { modelUSD computeUSD totalUSD }`; REST, MCP and the webhook payload carry the same object.

**As built (w9-routine/m386, 2026-11-13): the pull request's state.** Devin's v3 session read carries `pull_requests: [{pr_url, pr_state}]`, and its PR metrics count PRs "open + merged + closed" (v3 OpenAPI `SessionPullRequest`, `PrMetricsResponse`, checked 2026-11-13). bex keeps its `prUrl`/`prNumber` fields and adds the state beside them, with Devin's three values:

- `prState` (and `outcome.pullRequest.state`) is `open`, `merged` or `closed`; a draft pull request is `open`, as Devin has no draft state. It is absent until bex has read it. `prStateAt` is when it last changed.
- A reconciler on every bex-api replica reads each session's pull request from GitHub with the App's installation token, on a schedule kept in `pr_next_check_at`: an open one every five minutes for a week after its state last changed, then hourly for a month, then daily (so abandoned pull requests stop spending the installation's API budget); a closed one hourly for a week (so a reopen is seen); a merged one never. A read GitHub refuses is retried an hour later. A finished pull request leaves the reconciler's index, so it is not rescanned. It needs no webhook subscription the App may lack. When the App does deliver `pull_request` (opened, closed, reopened, ready_for_review, converted_to_draft), the state updates at once, confined to the workspaces the installation is bound to.
- **The state GitHub dates last stands (w36/066, 2026-12-28).** Three more answers of GitHub's update the state at once: a comment or review on an open pull request a session works on, before it is queued as feedback; a read of a pull request last seen closed, before a CI failure on it is queued; and what GitHub answers `open_or_update_draft_pr`, so a pull request the agent opens reads `open` at once too. So a pull request reopened after bex read it as closed reads `open` again, also after the week in which a closed one is read, with an App that does not send `pull_request`. Answers can arrive out of order, so each is recorded with the pull request's own `updated_at` (`pr_updated_at`, migration 0471), which closing, reopening and merging all move: an older one never replaces a newer one, whether it is a late or replayed delivery or a slower read. `merged` is final. Two different states of the same second keep the recorded one and have GitHub asked at once. A read of the pull request a session recorded before says nothing about the one it records now.
- Lists filter by it: REST `?prState=` (repeatable), GraphQL `prStates`, MCP `prStates`; an unknown value is `400 AGENT_SESSION_FILTER_INVALID`.
- _Amended 2026-11-23 (w10/047): auto-merge and the merge queue show beside it,_ as Devin Review's "merge bar shows the current auto-merge status, including who enabled it" ([Devin Review](https://docs.devin.ai/work-with-devin/devin-review), read 2026-11-22). `prAutoMerge` is the GitHub auto-merge armed on the open pull request, `{method, enabledBy, enabledAt}` (GitHub's `autoMergeRequest`: `merge`, `squash` or `rebase`, the GitHub login that armed it, when); it is absent when none is armed, and `enabledBy` or `enabledAt` is absent when GitHub does not say (a deleted account). `prMergeQueued` is `true` while the pull request is in its base branch's merge queue (`isInMergeQueue`), absent otherwise. GraphQL spells them `prAutoMerge { method enabledBy enabledAt }` (null when none) and `prMergeQueued: Boolean!`; REST and MCP carry the same keys. The reconciler reads them with each read of an open pull request (one GraphQL read by node id beside the REST read, Pull requests read), on the same schedule, so a person arming or disarming it on GitHub shows within five minutes in its first week. The merge verb records them at once (ADR090 D3). Both clear once the pull request is read or delivered merged or closed, and when the session records another pull request. A read that fails keeps the last ones read. On a pull request in a GitHub stack, `prAutoMerge` is the stack's auto-merge request covering it (`autoMergeRequest(includeStack: true)`), armed on it or on one above it, since GitHub lands it with that stack (w10/048, ADR090 D3).
- Not adopted here: Devin's PR metrics endpoint (counts per state); the state is now there to count when that work comes.

### D8 — Cost and spend ceilings ride ADR091

`maxSpendUSD` on create is a **per-session** ceiling under ADR091's monthly workspace cap. The gateway model proxy checks the lower of the two before it forwards each request. A session at its own ceiling gets the ADR091 refusal code with a session qualifier, `AGENT_MODEL_SPEND_CAP_REACHED` plus `scope: "session"`, and its turn ends `failed`. This is the equivalent of Devin's `max_acu_limit`, priced in dollars rather than an opaque unit. It ships only after `w10/m14` lands the cost meter. Before that, the field is accepted and rejected with `400 AGENT_SESSION_SPEND_LIMIT_UNAVAILABLE`, never silently ignored.

**As built (w21/m260, 2026-11-05).** `w10/m14` t004 (cost meter) and t005 (caps) had shipped, so the ceiling is enforced.

- **Input.** `maxSpendUSD` is a number on `create_agent_session` (REST body, GraphQL `maxSpendUSD: Float`, MCP argument): more than 0 and at most 100000, else `400 AGENT_SESSION_SPEND_LIMIT_INVALID`. It is create-only and part of the idempotency digest. It is read back on the session as the decimal string `maxSpendUSD`. A follow-up turn cannot change it.
- **Where it applies.** Only the platform model route records a price. A create that cannot be metered (the workspace sets its own model key, the route does not cover the workspace, or the agent is not the route's `claude` profile) is refused `400 AGENT_SESSION_SPEND_LIMIT_UNAVAILABLE`, so a ceiling is never silently dropped.
- **Enforcement.** Migration 0201 adds `agent_sessions.max_spend_microusd`. The model mint (`ModelMinter.Mint`, which the gateway calls before every model request) reads the session's recorded price (`SUM(price_microusd)` over `agent_model_usage_events`, one indexed read, not through the 20 s workspace cache) after the ADR091 balance and monthly checks, so the lower of the two binds. At or over the ceiling it refuses with the new `ErrModelSessionSpendCapReached`, a 429 with refusal header `model-session-spend-cap-reached`. The proxy answers the agent in the Anthropic error shape with `code: AGENT_MODEL_SPEND_CAP_REACHED` and `scope: "session"`, and reports the refusal so the turn ends `failed` with `failureReasonCode: AGENT_MODEL_SPEND_CAP_REACHED` and a reason naming the session ceiling. A ceiling the minter cannot check (no session-spend reader wired) or a failed read fails the mint closed, never open.
- **Overshoot.** Usage is reported after each exchange, so a session overshoots its ceiling by at most the requests in flight (including one streaming response) when the check ran.

### D9 — Auth: a `bex.cloud_agents` capability scope, and a completion push

**Scope.** A new granular scope, **`bex.cloud_agents`**, is added to `core/scope.go` and advertised in `scopes_supported`. It satisfies the scope check for the `cloud-agents` toolset's tools **only**: create, message, cancel and the reads. The toolset's workspace-admin tools (agent secret and skill writes, automation take-over) are served on the mount but need `bex.write`, as does every other `can_manage` decision a toolset call makes (w34-routine/235). An orchestrator can therefore be consented to run coding agents without `bex.write` on services, databases or env vars. The sessions it starts still get the agent secrets any session gets ([ADR098](ADR098-agent-session-secrets.md) D9: every workspace-scoped one, every one scoped to the session's repository and any named in `secretNames`), and never a service's env vars. The user accepted that on 2026-12-29 with no `bex.sensitive` check at create, and the consent page's line for the scope says that the agents use the workspace's agent secrets ([ADR012](ADR012-auth.md) §7). `bex.read`/`bex.write` keep satisfying the agent tools as they do today. OpenFGA stays the authority: `bex.cloud_agents` never grants more than the caller's `can_create`/`can_operate` on `agent_session` (developer and contributor and up, `model.fga`). `api/api_actions.go` holds the classification, and `TestAuthzGuardsEveryVerb` covers it.

**Completion push.** Devin has no outbound completion signal, so callers poll. bex already has workspace webhooks (`internal/webhooks`) and agent push notifications (`agent_pr_ready`, `agent_failed`, `agent_needs_decision`). The webhook vocabulary gains `agent_session_turn_succeeded`, `agent_session_turn_failed` and `agent_session_needs_input`. Each payload carries `{id, state, outcome}` without `summary`. A non-MCP orchestrator can then react without polling, and these are the same events that drive `wait_agent_sessions`.

**As built (w21/m260, 2026-11-05).**

- **Source.** Migration 0202 adds `agent_session_turn_events` and a trigger on `agent_sessions` that writes one row when the phase becomes `completed` or `failed` (`ON CONFLICT DO NOTHING` on `(session, turn, phase)`), so every path that terminalizes a turn is covered by one choke point. The webhook feed query (`ListWebhookEvents`) gained an `agent` arm over it; the push and alert-email consumers of the same feed ignore the new source. A cancel produces no event.
- **Vocabulary.** `agent_session_turn_succeeded` (phase `completed`), `agent_session_turn_failed` and `agent_session_needs_input` are subscribable bex extensions (the dashboard picker has a "Cloud Agents" group, and the Render vocabulary fixture lists them under `bexExtensions`). An endpoint with an empty event filter (all events) receives them like any new type. **`agent_session_needs_input` is advertised but never emitted**: no session phase waits for input, and none will (`state: needs_input` covers no phase; [`DO_NOT_DO.md` #APPROVAL-MODE](../.pm/DO_NOT_DO.md)).
- **Payload.** `{"type", "timestamp", "data": {"id", "state", "outcome"}}`: `id` is the session id, `state` the session `state` vocabulary for the phase the turn ended in, and `outcome` the same object as the session read minus `summary` and `files`. It is read from the session when the event is delivered, a second or two after the turn ended. If the session has meanwhile moved on to another turn, `outcome` is just `{state, steerable: false, turn}` so it never mixes in the newer turn's fields. `webhook-id` is the event id derived from the row key, so retries and the two replicas deduplicate.
- **Delivery.** The outcome is read only for an endpoint that wants the event, and a read failure fails the dispatch pass so the watermark stays and the event is retried. A deleted session drops its event.

### D10 — Phasing (proposed)

1. **Contract hygiene.** Description fixes; the golden test; `state`/`steerable` on all three transports; `outcome` without `result` and `cost`; `create_`/`send_` canonical names with aliases.
2. **The toolset.** The toolset tag, the `/mcp/cloud-agents` mount and stdio flag; `wait_agent_sessions` with LISTEN/NOTIFY and progress notifications; `idempotencyKey`; optional `branch`; `title`/`tags`; `bex.cloud_agents` scope. Docs: an ADR025 section on connecting an orchestrator to `/mcp/cloud-agents`.
3. **Structured output.** `submit_result` in `mcp-bex.ts`, the internal results verb, the overlay paragraph, the turn columns, `outcome.result`.
4. **Money and push.** `maxSpendUSD` and `outcome.cost` once `w10/m14` ships; the webhook event types.

Each phase is independently useful. Phase 1 and part of phase 2 need no engine changes.

## Consequences

- **The bex MCP offering gets two shapes.** "The whole platform" stays at `/mcp`. "Delegate a coding task" moves to `/mcp/cloud-agents`, where the coding agent is a nine-tool catalog behind a narrow consent scope, which is cheap in context and easy to approve.
- **The dashboard and mobile app benefit too.** `state` and `outcome` replace the client-side phase decoding they do today, and `idempotencyKey` fixes double-submit on flaky mobile networks.
- **New durable state:** `agent_sessions.idempotency_key`, `.tags`, `.title`; `agent_session_turns.output_schema`, `.result`; one `NOTIFY` channel.
- **The in-sandbox `bex` MCP server grows to two tools** and stays hand-written. Its error envelope (`structuredContent.error{code,message,hint}`) still differs from bex-api's `CODE: message` text. Unifying them is deferred.
- **`wait_agent_sessions` holds a request for up to 25 s.** The held requests are cheap: each pod shares one LISTEN connection rather than opening one per request, and the per-caller rate limit bounds how many a single caller can hold open. Phase 2 measured what a test can: 1,000 held waits on one pod share a single LISTEN connection and all wake on one notification (`TestManyHeldWaitsShareOneListenerAndAllWake`). What it did not measure is Postgres load under a real wake storm: every notification re-reads each waiter's own sessions, so reads scale with waiters × phase changes (bounded by the pool and the per-caller rate limit). Treat that ceiling as unmeasured until production traffic shows it.

## Alternatives considered

- **A separate `bex-agent` MCP server or binary.** Rejected. It would duplicate auth, workspace binding and the error mapping, and break ADR006's one-core rule. A mount point gives the same narrow catalog at none of that cost.
- **Devin-style multiplexed tools (`agent_session_interact` with an `operation` enum).** Rejected. MCP annotations are per tool, so a single `interact` tool must be marked destructive for its `get` calls too. Clients then prompt for approval on reads, and the per-tool scope matrix loses resolution. Nine named tools are within the context budget.
- **Anonymous public mode (the DeepWiki funnel).** Rejected for agents: every turn spends sandbox and model money, and abuse controls would need an unauthenticated meter. A free read-only "explain this public repo" tool could be its own future decision.
- **Polling only, with better descriptions.** Rejected. It is Devin's REST posture and their own MCP added `devin_session_gather` to escape it. Server-side waiting costs one handler; client polling costs the caller tokens on every session.
- **Expose the AI-SDK SSE stream as MCP resources with subscriptions.** Rejected for now. Resource subscription support across clients is uneven, and a coding transcript is not something an orchestrating LLM wants token by token. `outcome` plus the transcript tool covers it.
- **Parent and child sessions (Devin `parent_session_id`).** Deferred here, decided in [ADR102](ADR102-agent-child-sessions.md) (lineage on the session record, limits, spend roll-up, secrets inheritance, cancel cascade and an in-sandbox `bex` spawn tool).

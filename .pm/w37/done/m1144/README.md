# w37 · m1144 — MCP clients find bex's OAuth metadata where RFC 9728 and Render put it, and MCP answers are not stored

**Worker:** worker37 **Goal:** an MCP client that follows the authorization spec finds bex's protected-resource metadata at the path-inserted URL, reads a challenge shaped like Render's, gets metadata whose resource matches the endpoint it asked about, and never caches an answer carrying credentials. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Serve `/.well-known/oauth-protected-resource/mcp` — **DONE** | 30m | — |
| [t002](done/t002.md) | `/mcp`'s 401 names Render's realm and the path-inserted metadata URL; `/mcp/cloud-agents`' names its own — **DONE** | 30m | t001 |
| [t003](done/t003.md) | `/mcp/cloud-agents`' metadata names its own resource, and sign-in still works — **DONE** | 45m | t001 |
| [t004](done/t004.md) | MCP JSON and SSE answers carry `no-store` — **DONE** | 30m | — |
| [t005](done/t005.md) | Production check: the four answers on api.bex.co — **DONE** | 20m | t002, t003, t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 25m | t001, t002, t003, t004 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t005, t007, t008 |

Total: **9 tasks, about 3h55m**.

## Definition of done

1. `GET /.well-known/oauth-protected-resource/mcp` answers 200 with `resource: https://api.bex.co/mcp`, as Render's server does for its own.
2. `/mcp`'s 401 reads `Bearer realm="https://api.bex.co/mcp", resource_metadata="https://api.bex.co/.well-known/oauth-protected-resource/mcp"`, and `/mcp/cloud-agents`' names its own URLs.
3. `/.well-known/oauth-protected-resource/mcp/cloud-agents` names `https://api.bex.co/mcp/cloud-agents`, and Claude Code and Codex still sign in to both endpoints, as does the Render CLI to `/mcp`.
4. MCP JSON and SSE answers on both endpoints carry `Cache-Control: no-store`.
5. Each is pinned by a test in `lego/backend/internal/api` that fails on the old code, holds on production (`## Evidence`) and has its ADR018 row.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality and performance improvement for w37`, 2026-12-23, item 4, filed with `/pm them to w37`. Absorbs [w34-routine/544](../../../w34-routine/done/544.md) (2026-11-25, major) and [w34-routine/422](../../../w34-routine/done/422.md) (2026-12-03, major), re-checked against `main` at `ea4e839ea2` and on production pin `ef22e67e8d9f`.
- **Evidence** (live, 2026-12-23):
  - `api.bex.co/.well-known/oauth-protected-resource/mcp` → 404, while `mcp.render.com/.well-known/oauth-protected-resource/mcp` → 200.
  - The 401 challenge: bex names the root metadata URL and no realm; Render names `realm` and the path-inserted URL.
  - `/mcp/cloud-agents`' metadata names `https://api.bex.co/mcp` as its resource, which RFC 9728 §3.3 says a client must not use.
  - `mcp_transport.go:140` and `:203` replace `no-store` with `no-cache`.
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) for the MCP server, and coding agents signing in to bex as they sign in to Render ([w4/m743](../../../w4/done/m743/README.md), [ADR047](../../../../docs/ADR047-cloud-coding-agent-sessions.md)).
- **Expected outcome:** clients that try the path-inserted URL first find it, strict clients accept the cloud-agents metadata, and no MCP answer is stored by a cache.
- **Why now:** both absorbed notes are rated major and have been open for weeks, the fixes are small, and agents are the channel through which new workspaces arrive.
- **Render parity included (t006):** the MCP surface changes. `/mcp/cloud-agents` is checked against Devin.

## Progress

Shipped in `6e5d3446a4` (2026-12-24), with [w37/050](../../blocked/050.md) filed in `746e6bd648`:

- **t001, t002, t004:** `Server.protectedResources` (`lego/backend/internal/api/server.go`) serves the root, `/mcp` and `/mcp/cloud-agents` documents. `Server.mcpChallenges` gives each MCP endpoint's 401 its own `realm` and path-inserted metadata URL, and a 401 elsewhere on the API keeps the root document's. `mcpCacheControlWriter` (`mcp_transport.go`) sets `no-store` on a JSON answer and `no-store, no-transform` on an event stream, and the GET listening stream reads `no-store`.
- **t003, code:** the cloud-agents document names `https://api.bex.co/mcp/cloud-agents`. The audience does not change. Hydra reads only its own `audience` parameter and ignores `resource` at authorize and token. The consent page grants the client's registered `https://api.bex.co/mcp` for `resource=https://api.bex.co/mcp/cloud-agents` too (`agentAudience`, pinned by "maps the /mcp/cloud-agents path to the same resource" in `dashboard/src/common/server-fn/__tests__/hydra-consent.test.ts`). bex-api's gate requires that audience on both endpoints (the `aud` check in `auth.go`). A client that follows the new document sends `resource=https://api.bex.co/mcp/cloud-agents` and gets the same token, which refreshes as before. The sign-ins themselves wait for production (t003's step 3).
- **t006:** read live on 2026-12-23. Render (`mcp.render.com`): both URLs answer `{"resource":"https://mcp.render.com/mcp","authorization_servers":["https://api.render.com"],"bearer_methods_supported":["header"]}`, and the 401 reads `Bearer realm="https://mcp.render.com/mcp", resource_metadata="https://mcp.render.com/.well-known/oauth-protected-resource/mcp"`. Devin (`mcp.devin.ai`): both URLs name `https://mcp.devin.ai/mcp` with `scopes_supported: ["devin"]`, and the 401 reads `Bearer resource_metadata="https://mcp.devin.ai/.well-known/oauth-protected-resource/mcp", scope="devin"`. The row is in [docs/ADR018/identity-workspaces-account.md](../../../../docs/ADR018/identity-workspaces-account.md). Devin's `scope` is filed as [w37/050](../../blocked/050.md). [ADR025](../../../../docs/ADR025-connect-an-agent.md)'s discovery steps and rows are amended.
- **t007:** `/simplify` derived the origin once (`Server.resourceOrigin`) and folded the two `ServeHTTP` branches into one.
- **t008:** each definition-of-done point has a test in `lego/backend/internal/api` that fails on the old code:
  1. `TestProtectedResourceMetadataEndpoint`: the three documents, and 404 without discovery.
  2. `TestMCPChallengesNameTheirOwnMetadata`: both endpoints with no credential and with an unknown token, and a REST route.
  3. `TestStrictMCPClientDiscoversEachEndpointsAuthorizationServer` (the MCP Go SDK's RFC 9728 §3.3 check) and `TestCloudAgentsMountIsAuthGatedAndDiscoverable`.
  4. `TestMCPAnswersAreNoStore`: `tools/list` and `tools/call` as JSON and as a stream on both endpoints, and `TestMCPGetHoldsTheListeningStream`.

  The production half of each point is t005.

**Parked 2026-12-24:** the rest needs production. Once the newest `chore(deploy): pin platform images to <sha>` carries `6e5d3446a4`:

1. t003, step 3: sign in with Claude Code and Codex to `https://api.bex.co/mcp` and `https://api.bex.co/mcp/cloud-agents` with Render's client ids, call `list_workspaces` on each, and log in with the Render CLI. Record each in `## Evidence`.
2. t005: read the three metadata URLs, both endpoints' 401 challenges with no token, and the `Cache-Control` of a JSON and an event-stream `tools/call` on each endpoint as the QA user (`bash scripts/qa-login.sh`). Record each in `## Evidence`.
3. t009: close the milestone once the definition of done holds.

**Unblocked 2026-12-26** (verified finding, `/pm unblock`): production's newest pin, `53562fa34a` (`chore(deploy): pin platform images to bcce2314e232`), carries `6e5d3446a4` (`git merge-base --is-ancestor 6e5d3446a4 bcce2314e232`), and its `deploy` job rolled at 2026-12-25T20:44:23Z (run 51842543815). No gate is left: the next steps are the three above, walked the same day below.

## Evidence

Walked on production on 2026-12-26, 02:51–03:15Z, at pin `bcce2314e232`, signed in as the QA user. Each client ran with its own config in a scratch directory (`CLAUDE_CONFIG_DIR`, `CODEX_HOME` with `mcp_oauth_credentials_store = "file"`, `RENDER_CLI_CONFIG_PATH`), so the host's own setups were not touched. The consent page was approved by posting its Approve form with the QA session, as the button does, and the code went to the client's own `localhost` listener.

1. **Metadata (definition of done 1 and 3).** Each answered 200 with `Cache-Control: no-store`:
   - `GET https://api.bex.co/.well-known/oauth-protected-resource/mcp` → `{"authorization_servers":["https://oauth.bex.co"],"bearer_methods_supported":["header"],"resource":"https://api.bex.co/mcp","scopes_supported":["bex.read","bex.write","bex.sensitive","bex.cloud_agents"]}`.
   - `…/oauth-protected-resource/mcp/cloud-agents` → the same with `"resource":"https://api.bex.co/mcp/cloud-agents"`.
   - The root `…/oauth-protected-resource` → the same as `/mcp`'s.
2. **Challenges (2).** An `initialize` POST with no token, and with a token Hydra does not know, answered 401 with:
   - on `/mcp`: `WWW-Authenticate: Bearer realm="https://api.bex.co/mcp", resource_metadata="https://api.bex.co/.well-known/oauth-protected-resource/mcp"`;
   - on `/mcp/cloud-agents`: `Bearer realm="https://api.bex.co/mcp/cloud-agents", resource_metadata="https://api.bex.co/.well-known/oauth-protected-resource/mcp/cloud-agents"`.

   `GET /v1/services` with no token still names the root document: `Bearer resource_metadata="https://api.bex.co/.well-known/oauth-protected-resource"`.
3. **Sign-ins (3, t003).**
   - **Claude Code 2.1.358:** `claude mcp add --transport http --client-id claude <name> <url>`, then `claude mcp login <name> --no-browser`. It sent `client_id=claude`, `redirect_uri=http://localhost:<random>/callback`, the four `bex.*` scopes, `offline_access`, `prompt=consent`, and the resource of the endpoint it was added with: `resource=https://api.bex.co/mcp`, and `resource=https://api.bex.co/mcp/cloud-agents` for the cloud-agents endpoint, read from the new document. Both consent pages showed "Claude is asking to act on your behalf in bex", client id `claude`, the five scopes and "Where the token works: https://api.bex.co/mcp". Claude Code answered "Authenticated with "bex"" and "Authenticated with "bex-cloud-agents"", and `claude mcp get` showed "✔ Connected" for both.
   - **Codex 0.177.3:** `codex mcp add <name> --url <url> --oauth-client-id codex`, which starts the login itself. It sent `client_id=codex`, `redirect_uri=http://127.0.0.1:<random>/callback/<id>`, the same `resource` per endpoint, and the four `bex.*` scopes with `offline_access`, where 0.163.0 asked for `offline_access offline openid` (w4/m743). The consent pages named Codex and `https://api.bex.co/mcp`. Codex answered "Successfully logged in." for both endpoints.
   - **The Render CLI:** render-oss/cli 2.46.1, built unmodified from the launcher's pin (`71ea91a5ad94`). `RENDER_HOST=https://api.bex.co/v1/ render login` was approved headlessly as the QA user (`.claude/skills/qa-find-bugs/SKILL.md` § Approving a CLI device login without a browser). It printed "Login successful! CLI token saved.", and `render workspaces -o json` listed the QA user's 4 workspaces.
   - **`list_workspaces`:** each token a client stored then opened an MCP session on its endpoint (`initialize`, then `notifications/initialized`) and called `list_workspaces`. Claude Code's and Codex's did this on `/mcp` and on `/mcp/cloud-agents`, and the Render CLI's on `/mcp`. Each answered 4 workspaces, `bex-canary` among them.
   - **Refresh:** after the 15-minute access tokens expired, the stored cloud-agents token answered 401 at 03:13:26Z. `claude mcp get` then showed "✔ Connected" for both servers, Claude Code having refreshed each token by itself with the refresh token it got for its endpoint's `resource` (new expiry 03:28Z), and the refreshed cloud-agents token answered `list_workspaces` on `/mcp/cloud-agents`.
4. **`Cache-Control` (4).** On each of those five sessions:
   - `initialize` and a plain `tools/call` answered `application/json` with `Cache-Control: no-store`;
   - a `tools/call` carrying `_meta.progressToken` answered `text/event-stream` with `Cache-Control: no-store, no-transform`.
5. **Tests and ledger (5).** The tests are t008's. The ADR018 row ([identity-workspaces-account.md](../../../../docs/ADR018/identity-workspaces-account.md)) and [ADR025](../../../../docs/ADR025-connect-an-agent.md)'s Claude Code and Codex rows now record this walk.
6. **Revoked:** `render logout` answered "Successfully logged out of Render.", and the Render CLI's old token then got 401 on `/mcp`. Settings' Connected agents (`POST /api/connected-agents`) revoked `claude` and `codex` with 204 each. Every token Claude Code and Codex stored then got 401 on both endpoints, and `claude mcp get bex` showed "Needs authentication". The Render CLI's row stays listed with its tokens revoked: revoking the row would also end every other bex CLI login the QA user has. The QA session was logged out (`qa-login.sh --logout`).

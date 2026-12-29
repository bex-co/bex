# Connect an agent — Claude Code / Codex / Cursor → bex `/mcp` over OAuth 2.1

bex-api serves a Render-compatible MCP server at `/mcp` (streamable-HTTP), the same one-core-three-adapters surface as REST/GraphQL ([ADR006-bex-api.md](ADR006-bex-api.md)). Its POST transport is replica-independent: a load balancer may send every request to a different bex-api pod, while selected-workspace state remains shared and identity-scoped in the control-plane store. No session-affinity configuration is required. w4/m9 added the OAuth 2.1 provider side ([ADR012-auth.md §7](ADR012-auth.md#7-oauth-21-provider-for-agents-one-dashboard-login-first-party-sessions--third-party-clients-w4m9)) so a real MCP client — Claude Code, Codex, Cursor, or your own agent — can hold its own revocable, user-consented credential instead of a shared secret. This page is the connect recipe: what the discovery/token dance looks like, where bex stands against the MCP authorization spec requirement by requirement, config snippets for each client, the API-key path for headless use, and what to check when it doesn't come up clean. The rules behind the flow (consent, audience, scopes) are decided in [ADR012 §7](ADR012-auth.md#7-oauth-21-provider-for-agents-one-dashboard-login-first-party-sessions--third-party-clients-w4m9).

![How a coding agent signs in to bex's MCP server, as shipped on 2026-12-02 (w4/m743): (1) the agent's POST /mcp without a token gets a 401 naming the protected-resource metadata; (2) that metadata names oauth.bex.co and the bex.* scopes; (3) Hydra's authorization-server metadata lists its endpoints and PKCE S256 but no registration_endpoint; (4) the agent uses Render's public client id (claude, codex, cursor or pi), which bex accepts; bex offers no client registration; (5) the browser authorizes with PKCE and resource on a loopback callback with any port, signs in at the dashboard with a Kratos session and approves consent, which grants the MCP resource as the audience; (6) the token endpoint returns a 15-minute access token and a rotated refresh token; (7) bex-api introspects the bearer at Hydra's admin API, checks the audience, a bex.* scope and OpenFGA, and answers](assets/ADR025-connect-an-agent.svg)

## One URL for an agent: `https://api.bex.co/agents.md` (w4/m632)

Render tells a coding agent to read `render.com/agents.md` and set itself up. bex's equivalent is `https://api.bex.co/agents.md`: the same six-step procedure (identify the agent, have a human authenticate, apply the preferred setup, fill only the missing MCP server and skills, verify with `list_workspaces`, report), with bex's names. Each step points at a setup contract, one per agent, at `https://api.bex.co/agents/<tool>.md` for `claude`, `cursor`, `codex`, `opencode`, `pi`, `claude-desktop` and `codex-desktop`, with Render's field names (preferred setup command, manual OAuth command, OAuth client ID, API key fallback, skills command and directory, restart, verify) and the sections below as their values. `https://api.bex.co/agents/tasks.md` routes common requests to the `bex-*` skills and MCP tools, as `render.com/agents/tasks.md` does.

bex-api serves them, unauthenticated, as `text/markdown; charset=utf-8` (`lego/backend/internal/agentsetup`). They are written with production's URLs and served with the install's own: the MCP URL is `BEX_OAUTH_RESOURCE`, the guides' origin is that URL's, and the API key link uses `BEX_DASHBOARD_URL`. Without `BEX_OAUTH_RESOURCE` nothing mounts. Render serves its files from its marketing host. `bex.co/agents.md` and `bex.co/agents/<tool>.md` redirect to these, and `bex.co/llms.txt` names them first under "Start here" (w4/788). `TestAgentSetupContractsNameWhatBexShips` fails when a contract names an MCP URL, MCP tool, skill, plugin, marketplace, Pi source, OAuth client ID or `bex skills install --tool` value bex does not ship, or drops one of Render's fields.

## What happens on first connect (RFC 9728 + PKCE)

1. The agent calls `POST/GET https://api.bex.co/mcp` with no credential and gets **401** with `WWW-Authenticate: Bearer realm="https://api.bex.co/mcp", resource_metadata="https://api.bex.co/.well-known/oauth-protected-resource/mcp"`, as Render's server words its own (w37/m1144); `/mcp/cloud-agents` names its own URL and metadata the same way. Only present when the deployment sets `BEX_OAUTH_ISSUER`/`BEX_OAUTH_RESOURCE` (see [Troubleshooting](#troubleshooting) if it isn't).
2. It fetches that metadata URL and gets back `{resource, authorization_servers: ["<issuer>"], bearer_methods_supported: ["header"], scopes_supported: [...]}` — the RFC 9728 hint that points it at Hydra as the authorization server. `/mcp`'s 401 carries no `scope`, as Render's carries none, so the client asks for every scope in `scopes_supported` (`bex.read`, `bex.write`, `bex.sensitive`, `bex.cloud_agents`), as the spec's scope selection says. Claude Code and Cursor do; Codex 0.163.0 asks for the authorization server's `scopes_supported` instead, and bex's consent grants Render's ids the four capabilities when they ask for none ([ADR012 §7](ADR012-auth.md#7-oauth-21-provider-for-agents-one-dashboard-login-first-party-sessions--third-party-clients-w4m9)). `/mcp/cloud-agents`' 401 ends in `scope="bex.cloud_agents"` and its document lists only that scope, as Devin's server asks for `devin`, so a client asks for it alone there: Claude Code 2.1.358 and Codex 0.177.3 ask for `bex.cloud_agents offline_access` (w37/050).
3. It reads Hydra's authorization-server metadata (RFC 8414, `https://oauth.bex.co/.well-known/oauth-authorization-server`, or the OpenID `/.well-known/openid-configuration`) for the authorize and token endpoints, and checks that `code_challenge_methods_supported` lists `S256`.
4. It uses the client id it was given. Render's agent docs and plugins give each client a fixed public id: `claude`, `codex`, `cursor` or `pi` ([Render's client ids](#renders-client-ids-w4m743)), and bex accepts the same ids (w4/m743), plus `vscode` and `zed` for two clients Render has no id for (w4/m629). bex offers no client registration, so a client added without an id stops here ([Troubleshooting](#troubleshooting)).
5. It opens a browser for an **authorization-code + PKCE (S256)** flow and sends `resource=https://api.bex.co/mcp` (RFC 8707) on the authorize and token requests, with a loopback callback on whatever port it listens on: bex's Hydra matches `http://localhost:<port>/<path>` as well as `http://127.0.0.1:<port>/<path>` against a registered redirect (w4/m743 t001). The login screen is bex's own dashboard, backed by Kratos. Then you see a **consent screen** naming the agent and the scopes it will be granted; approve it and the flow continues, deny it and the agent gets `error=access_denied` (w4/m16, [ADR012-auth.md §7](ADR012-auth.md#7-oauth-21-provider-for-agents-one-dashboard-login-first-party-sessions--third-party-clients-w4m9)). A loopback or private-use callback does not identify the agent (RFC 8252 §8.6), so with one the consent screen shows on every authorization; with an https callback the approval is remembered for an hour, and a re-authorization inside that window is a redirect with no UI. Clients the platform operator has blessed (`skip_consent`, or listed in `OAUTH_TRUSTED_CLIENTS`) skip the screen when their callback is https or they are confidential — that's an optional convenience for first-party agents, **not** a prerequisite for connecting. **The audience:** Hydra reads only its own `audience` parameter, never `resource`. For these ids the consent grants `https://api.bex.co/mcp` from `resource` (or with none), and answers another server's `resource` with `error=invalid_target` (w4/m743 t003).
6. The agent exchanges the code for an access + refresh token at Hydra's public `/oauth2/token`. The access token lasts 15 minutes; the refresh token rotates on every use.
7. It attaches `Authorization: Bearer <token>` to every `/mcp` call from then on. bex-api introspects it at Hydra (cached ≤30s), checks the audience and the token's `bex.*` scope ([ADR012 §7](ADR012-auth.md#7-oauth-21-provider-for-agents-one-dashboard-login-first-party-sessions--third-party-clients-w4m9)), and authorizes the call through OpenFGA exactly like a REST/GraphQL caller — same identity, same permissions. With `BEX_OAUTH_REQUIRE_AUDIENCE=1`, which production runs, a person's token without the audience is refused here with 401, except one issued to a platform client.

None of this is bex-specific glue: it's the standard MCP authorization spec's discovery flow, so any MCP client that implements it should connect the same way. With Render's client ids every step holds as shipped in w4/m743; the sign-in on production is checked in w4/m743 t007. A client with no fixed id stops at step 4; connect it with an [API key](#the-api-key-alternative-headless--ci-any-client). VS Code and Zed use bex's own ids, `vscode` and `zed` ([below](#vs-code)). [Spec conformance](#spec-conformance-mcp-authorization-2026-07-28) lists every requirement and the item that owns each gap.

## Render's client ids (w4/m743)

Render's MCP server offers no registration. Its authorization server publishes no `registration_endpoint`, and every agent signs in with a fixed public client id, then approves Render's authorization page. bex accepts the same ids, seeded as public PKCE clients by `scripts/ops/auth-bootstrap-client.sh`, so each Render command works with bex's URL ([ADR012 §7](ADR012-auth.md#7-oauth-21-provider-for-agents-one-dashboard-login-first-party-sessions--third-party-clients-w4m9)). Shipped on 2026-12-02 and proven end to end by `scripts/auth-oauth21-e2e.sh`'s `agent/claude` and `agent/codex` legs; the sign-in on production is w4/m743 t007.

| Client | Render's command or config | bex |
| --- | --- | --- |
| Claude Code | `claude mcp add --transport http --client-id claude render https://mcp.render.com/mcp`; the plugin sets `"oauth": {"clientId": "claude"}` | `claude mcp add --transport http --client-id claude bex https://api.bex.co/mcp` |
| claude.ai, Claude Desktop | custom connector, OAuth Client ID `claude` under Advanced settings | the same, with URL `https://api.bex.co/mcp` |
| Codex | the plugin, from `/plugins`; its `.mcp.json` sets `"oauth": {"client_id": "codex"}`. Without it, `codex mcp add render --url https://mcp.render.com/mcp --oauth-client-id codex` | bex's plugin, after `codex plugin marketplace add bex-co/bex` ([below](#codex)); without it, `codex mcp add bex --url https://api.bex.co/mcp --oauth-client-id codex` |
| Cursor | the plugin (`/add-plugin render`), whose `.mcp.json` sets `"auth": {"CLIENT_ID": "cursor"}` | bex's plugin, a local copy or a team marketplace import until it is in Cursor's marketplace ([below](#cursor)); without it, the same `mcp.json` with URL `https://api.bex.co/mcp` |
| Pi | `pi install https://github.com/render-oss/render-pi-plugin`, whose extension sets client id `pi` | `pi install https://github.com/bex-co/bex-pi-plugin` ([below](#pi)) |

The consent page still asks you to approve each client, as Render's authorization page does. It lists what the client will be granted: Codex asks for no `bex.*` scope, so its page lists the four capabilities it gets. Each client keeps its own grant in Connected Agents, so revoking `claude` signs out every Claude Code and claude.ai connection of yours at once. Render has no id for VS Code or Zed, and its pages only link to those editors' own MCP docs (read 2026-12-22), so bex seeds its own: [`vscode`](#vs-code) and [`zed`](#zed). Any other client connects with an [API key](#the-api-key-alternative-headless--ci-any-client).

## Spec conformance (MCP authorization 2026-07-28)

bex targets the current MCP authorization spec, [2026-07-28](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization). It builds on OAuth 2.1 ([draft-ietf-oauth-v2-1-13](https://datatracker.ietf.org/doc/html/draft-ietf-oauth-v2-1-13), still an IETF draft) plus RFC 6750, RFC 9728, RFC 8414, RFC 8707, RFC 9207 and the Client ID Metadata Documents draft. It ranks a client's ways to get a client id as a pre-registered id first, then a Client ID Metadata Document (SHOULD), then Dynamic Client Registration, which it marks **deprecated** and keeps only for backwards compatibility. Clients built against the earlier specs take the same steps:

- [2025-11-25](https://modelcontextprotocol.io/specification/2025-11-25/basic/authorization) has DCR as MAY, not yet deprecated, and no RFC 9207 requirement.
- [2025-06-18](https://modelcontextprotocol.io/specification/2025-06-18/basic/authorization) made DCR a SHOULD and had no Client ID Metadata Documents. The **bex** column was read on production on 2026-12-01 (`curl` against `api.bex.co` and `oauth.bex.co`).

| Requirement (spec level) | Party | bex | Gap owner |
| --- | --- | --- | --- |
| Protected-resource metadata with `authorization_servers` (RFC 9728, MUST) | bex-api | ✅ `/.well-known/oauth-protected-resource` and `/.well-known/oauth-protected-resource/mcp`, both naming `https://api.bex.co/mcp` as Render's two name `https://mcp.render.com/mcp`, and `/.well-known/oauth-protected-resource/mcp/cloud-agents` naming `https://api.bex.co/mcp/cloud-agents`: RFC 9728 §3.3 has a client refuse a document whose `resource` is not the URL it was inserted into (w37/m1144). Every token is bound to `https://api.bex.co/mcp`, which both endpoints accept | — |
| A 401 names that metadata in `WWW-Authenticate: Bearer resource_metadata=…` (one of the two discovery options, MUST) | bex-api | ✅ on `/mcp` and `/mcp/cloud-agents`, each naming its own URL as the `realm` and its own path-inserted metadata, as Render's server does (w37/m1144) | — |
| `scope` in the 401 challenge (SHOULD) | bex-api | ✅ `/mcp/cloud-agents`' 401 asks for `bex.cloud_agents`, as Devin's server, the reference for that endpoint, asks for `devin`, and its document lists only that scope, so Claude Code 2.1.358 and Codex 0.177.3 ask for `bex.cloud_agents offline_access` there and get a token holding those two alone ([w37/050](../.pm/w37/done/050.md), walked on production 2026-12-27). `/mcp`'s sends none, as Render's `/mcp` sends none: clients fall back to `scopes_supported` and ask for all four `bex.*` scopes, and consent shows each one | — |
| Authorization-server metadata: RFC 8414 or OpenID Connect Discovery (MUST, at least one) | Hydra | ✅ both served | — |
| `code_challenge_methods_supported` lists `S256` (a client MUST refuse to proceed without it) | Hydra | ✅ `plain` and `S256`; the consent route refuses an authorization-code grant without exactly one `S256` challenge, on the headless and the human path alike (w6/003, w1/m66 F8) | — |
| Pre-registered client (the client's first choice when it has one) | Hydra | ✅ Render's ids `claude`, `codex`, `cursor` and `pi`, public PKCE clients with Render's redirect URIs and the consent page shown, and bex's own `vscode` and `zed` (w4/m629), beside the platform clients (the official Render CLI, bex-mobile, bex-desktop) | — |
| A loopback redirect matches on any port, for `127.0.0.1` and `localhost` alike (RFC 8252 §7.3; Anthropic's connector docs require it for `localhost`) | Hydra | ✅ bex's Hydra build carries a one-line fosite patch, so Claude Code's `http://localhost:<random port>/callback` matches a registered `http://localhost/callback` and an unregistered path is still refused (stock v26.2.0 skips the port only for IP literals; the upstream offer waits on the user, w4/775) | — |
| Client ID Metadata Documents (SHOULD) | Hydra | ✖ not offered: no `client_id_metadata_document_supported`. Deferred: Render does not use them, and open-source Hydra cannot serve them ([ADR012 §7](ADR012-auth.md#7-oauth-21-provider-for-agents-one-dashboard-login-first-party-sessions--third-party-clients-w4m9)) | deferred |
| Dynamic Client Registration advertised as `registration_endpoint` (RFC 7591: deprecated in 2026-07-28, MAY in 2025-11-25, SHOULD in 2025-06-18) | Hydra | ✖ not offered, by decision: every documented client has a fixed id, and Render offers none either ([ADR012 §7](ADR012-auth.md#7-oauth-21-provider-for-agents-one-dashboard-login-first-party-sessions--third-party-clients-w4m9)) | — |
| `resource` on the authorize and token requests (RFC 8707: the client MUST send it; the server binds the audience when it supports it) | Hydra + dashboard consent | ◐ Hydra reads only its own `audience`. For the agents' ids the consent grants `https://api.bex.co/mcp` from `resource` (its `/cloud-agents` path or none count too), which is on each client's `audience` list so it refreshes, and answers any other `resource` with `invalid_target` | — |
| `iss` in the authorization response, advertised as `authorization_response_iss_parameter_supported` (RFC 9207, SHOULD) | Hydra | ◐ not advertised. Render's metadata says `false`, so a client treats both servers alike | — |
| The MCP server accepts only tokens issued for it (MUST) | bex-api | ✅ a non-empty `aud` must include `BEX_OAUTH_RESOURCE`; an empty `aud` passes only for a client's own `client_credentials` token (an API key's, for one) and for operator-registered platform clients (`BEX_OAUTH_REQUIRE_AUDIENCE=1`, w1/m67 F1) | — |
| Short-lived access tokens (SHOULD); refresh tokens rotate for public clients (MUST) | Hydra | ✅ 15-minute access tokens; refresh tokens rotate, with a 60 s grace period for a concurrent refresh | — |
| The bearer travels in the `Authorization` header only (MUST) | bex-api | ✅ `bearer_methods_supported: ["header"]` | — |
| `offline_access` stays out of the resource's `scopes_supported` (SHOULD NOT list it) | bex-api | ✅ only the four `bex.*` scopes are listed | — |
| No implicit grant (OAuth 2.1 removed it) | Hydra | ◐ Hydra still lists `implicit` in `grant_types_supported`. An implicit request carries no PKCE challenge, so the consent route refuses it | no item yet |

What each client does today:

| Client | Path | Today |
| --- | --- | --- |
| Claude Code (MCP TypeScript SDK) | `--client-id claude`, or bex's plugin | signs in on production (w4/m743, walked 2026-12-02): asks for the four `bex.*` scopes and `offline_access` with `prompt=consent` from `http://localhost:<random>/callback` (2.1.322, measured 2026-12-02). 2.1.358 signs in to `/mcp` and `/mcp/cloud-agents` alike, each asking for its own endpoint as `resource` (w37/m1144, walked 2026-12-26). Once `/mcp/cloud-agents`' 401 asks for `bex.cloud_agents`, it asks there for `bex.cloud_agents offline_access`, and a token it already holds with the four scopes refreshes without asking again, its refresh naming no scope (w37/050, measured 2026-12-26 against a stand-in serving the new 401 and document). On production it did so on 2026-12-27: the consent page listed `bex.cloud_agents` and `offline_access` alone, and the token refreshed by itself after its expiry and called `list_agent_sessions` (w37/050). With no client id it still stops at step 4: "Incompatible auth server: does not support dynamic client registration" |
| Codex (rmcp) | `--oauth-client-id codex`, or bex's plugin | signs in on production (w4/m743, walked 2026-12-02): asks for `offline_access offline openid` from `http://127.0.0.1:<random>/callback/<id>` (0.163.0, measured 2026-12-02), and consent grants the four capabilities. 0.177.3 asks for the four `bex.*` scopes and `offline_access`, and signs in to `/mcp` and `/mcp/cloud-agents` alike, each asking for its own endpoint as `resource` (w37/m1144, walked 2026-12-26). Once `/mcp/cloud-agents`' 401 asks for `bex.cloud_agents`, it asks there for `bex.cloud_agents offline_access`, and its refresh names the scopes it stored, so a token it already holds with the four keeps them (w37/050, measured 2026-12-26 against a stand-in). On production it did so on 2026-12-27, from `codex mcp add … --oauth-client-id codex`: it stored `bex.cloud_agents` and `offline_access` alone, refreshed after the expiry and called `list_agent_sessions` (w37/050). bex's plugin, installed from `/plugins` after `codex plugin marketplace add bex-co/bex`, signs in the same with `codex mcp login bex`, and `codex exec` called `list_workspaces` through it (w4/m745, walked 2026-12-02). With no client id it stops at step 4: "Dynamic client registration not supported" |
| Cursor | static `"auth": {"CLIENT_ID": "cursor"}`, or bex's plugin | signs in on production (w4/m743, walked 2026-12-02): asks as Claude Code does, from `http://localhost:8787/callback` (Cursor CLI 2026.09.18, measured 2026-12-02); the plugin's own `.mcp.json` signs in the same, and its token answers `list_workspaces` (w4/m745, 2026-12-02). Loading the plugin in a Cursor session needs a Cursor account and is not walked yet (w4/m745 t006). The API-key header below also works |
| claude.ai, Claude Desktop | custom connector with OAuth client id `claude` | bex's side checked on production (w4/m743, 2026-12-02): consent names Claude and the destination `https://claude.ai`, and the code exchanges and refreshes as client `claude`. A sign-in from a claude.ai account is not yet walked (w4/780) |
| Pi (pi-mcp-adapter) | bex's package, client id `pi` | signs in on production (w4/m745, walked 2026-12-02): `pi install https://github.com/bex-co/bex` loads the 20 `/skill:bex-*` and the `bex` server in Pi 1.7.0 with pi-mcp-adapter 7.0.1, and `/mcp-auth bex` asks for the four `bex.*` scopes and `offline_access` with `prompt=consent` from `http://127.0.0.1:19876/callback`. `/mcp-auth bex` reconnects the server, and the next request in that session calls `list_workspaces` (w4/781, walked 2026-12-02); from `https://github.com/bex-co/bex-pi-plugin`, Pi 1.11.0 does the same with 21 skills (w4/785, walked 2026-12-23) |
| VS Code | `"oauth": {"clientId": "vscode"}` in `mcp.json` | signs in on production (w4/m629, 1.151.1, walked 2026-12-23): asks for the four `bex.*` scopes and `offline_access` from `http://127.0.0.1:33418/`, and calls `list_workspaces` before and after the 15-minute access token expires. Its source uses a random port when 33418 is taken. When it could open no loopback port it signed in through `https://vscode.dev/redirect`, which its source always uses for a remote window (a remote window is not walked). With no client id it opens a "Dynamic Client Registration not supported" dialog |
| Zed | `"oauth": {"client_id": "zed", "client_secret": ""}` in `settings.json` | signs in on production (w4/m629, 1.33.0, walked 2026-12-23), keeps the session across a restart, and calls `list_workspaces` before and after the access token expires. It asks for the four `bex.*` scopes without `offline_access` from `http://127.0.0.1:<random>/callback`, and consent adds `offline_access` so it can refresh. With no client id it stops at step 4: "Authorization server supports neither CIMD nor DCR" |
| Any client with a bex API key | `Authorization: Bearer <key>` | works |

## Claude Code

### The bex plugin (preferred)

Render's preferred Claude Code setup is its plugin (`render.com/agents/claude.md`), and so is bex's (w4/m631). In Claude Code:

```text
/plugin marketplace add bex-co/bex-plugin-claude-code
/plugin install bex@bex-plugins
```

Or from a shell:

```bash
claude plugin marketplace add bex-co/bex-plugin-claude-code
claude plugin install bex@bex-plugins
```

Claude Code clones a marketplace's repository whole, so bex's plugin has one of its own that lists itself, as Render's does (`render-oss/render-plugin-claude-code`; w4/787). `.github/workflows/sync-plugins.yml` fills [`bex-co/bex-plugin-claude-code`](https://github.com/bex-co/bex-plugin-claude-code) from `plugins/claude-code/bex` once its tests pass on `main`. It has no tags, as Render's has none: the plugin's version is a digest of its contents, so a change reaches users at their next update. A Claude Code that already added `bex-plugins` from `bex-co/bex` keeps updating from there; to switch, run `claude plugin marketplace remove bex-plugins` first, which also uninstalls the plugin, then add and install as above.

The plugin configures the MCP server `bex` at `https://api.bex.co/mcp` with `"oauth": {"clientId": "claude"}`, as Render's plugin does (w4/m743), so Claude Code signs in on first use (`/mcp`, or `claude mcp login plugin:bex:bex`, since Claude Code names a plugin's server `plugin:<plugin>:<server>` and `claude mcp login bex` finds none) and you approve Claude on bex's consent page. Walked on production on 2026-12-02 (w4/m631 t005, Claude Code 2.1.322): it signed in as client `claude` on a consent page naming `https://api.bex.co/mcp` as where the token works, `list_workspaces` answered before and after the token refreshed, and Connected Agents' revoke ended it. From `bex-co/bex-plugin-claude-code`, Claude Code 2.1.354 signed in and called `list_workspaces` the same way (w4/787, walked 2026-12-23). The plugin also brings the 21 `bex:bex-*` skills, the `bex-assistant` agent, `/deploy-to-bex`, `/check-bex-status`, and a hook that suggests `bex blueprints validate` after Claude edits a `render.yaml` ([bex-cli.md](bex-cli.md#compatibility-and-branding-limits)).

### Without the plugin

```bash
claude mcp add --transport http --client-id claude bex https://api.bex.co/mcp
```

Render's own command with bex's URL. Claude Code auto-discovers OAuth from the 401's `resource_metadata` hint and signs in with the public client id `claude`. Trigger the login from inside a session with `/mcp`, or ahead of time with `claude mcp login bex`; both open a browser to the dashboard login and then the consent page (`--no-browser`, or a headless shell, prints the URL to open elsewhere and paste the redirect back). Without `--client-id` Claude Code tries to register itself, which bex does not offer, and stops at step 4.

The same id serves a claude.ai or Claude Desktop custom connector: Settings → Connectors → Add custom connector, URL `https://api.bex.co/mcp`, and under Advanced settings the OAuth Client ID `claude`, as `render.com/agents/claude-desktop.md` says for Render.

## Codex

### The bex plugin (preferred)

Render's preferred Codex setup is its plugin (`render.com/agents/codex.md`: "In Codex: /plugins → install Render"), and so is bex's (w4/m745). Until bex is in Codex's plugin library, add the repository's marketplace first:

```bash
codex plugin marketplace add bex-co/bex
codex plugin add bex@bex-plugins
```

Or, after `codex plugin marketplace add`, open `/plugins` in Codex and install bex from the bex marketplace. Codex reads `.agents/plugins/marketplace.json`, which lists `plugins/codex/bex`, before the repository's Claude Code and Cursor marketplaces. A sparse checkout fetches only the marketplace and the plugin:

```bash
codex plugin marketplace add bex-co/bex --sparse .agents/plugins --sparse plugins/codex
```

The plugin configures the MCP server `bex` at `https://api.bex.co/mcp` with `"oauth": {"client_id": "codex"}`, as Render's plugin does, so `codex mcp login bex` signs in on bex's sign-in and consent pages with no `codex mcp add`. Until then Codex 0.163.0 warns at startup "The bex MCP server is not logged in. Run `codex mcp login bex`." and `/mcp` shows bex needing authentication, exactly as it does for Render's plugin installed the same way (w4/m745 t005, 2026-12-02); `render.com/agents/codex.md` says the first Render tool call opens the browser instead. It also brings the 21 `bex-*` skills and `scripts/validate-render-yaml.sh`, which runs `bex blueprints validate`. Render's plugin also maps a ChatGPT app (`.app.json`); bex's has none yet.

### Without the plugin

```bash
codex mcp add bex --url https://api.bex.co/mcp --oauth-client-id codex
codex mcp login bex
```

Render's own command with bex's URL. Codex signs in with the public client id `codex` on a `127.0.0.1` callback whose path ends in an id derived from the server URL; bex registers both paths, for `/mcp` and `/mcp/cloud-agents`.

For CI or another headless caller, skip OAuth and send a bex [API key](#the-api-key-alternative-headless--ci-any-client) from the environment as the bearer, as Render's page does with `RENDER_API_KEY`:

```bash
codex mcp add bex --url https://api.bex.co/mcp --bearer-token-env-var BEX_API_KEY
```

## Cursor

### The bex plugin (preferred)

Render's preferred Cursor setup is its plugin (`render.com/agents/cursor.md`: `/add-plugin render`), and so is bex's (w4/m745). `plugins/cursor/bex` carries the 21 `bex-*` skills, two rules (bex's platform constraints and a `render.yaml` checklist), the `bex-assistant` agent, the `deploy-to-bex` and `check-bex-status` commands, a hook that suggests `bex blueprints validate` after the agent edits a `render.yaml`, and the MCP server `bex` at `https://api.bex.co/mcp` with `"auth": {"CLIENT_ID": "cursor"}`. bex is not in Cursor's marketplace yet, so `/add-plugin bex` does not find it. Until it is, install the plugin one of two ways:

- **A local plugin.** Copy `plugins/cursor/bex` to `~/.cursor/plugins/local/bex` (a copy: Cursor skips a symlink that leaves that folder), then run **Developer: Reload Window**:

  ```bash
  git clone --depth 1 --filter=blob:none --sparse https://github.com/bex-co/bex /tmp/bex-plugin
  git -C /tmp/bex-plugin sparse-checkout set plugins/cursor
  mkdir -p ~/.cursor/plugins/local
  cp -R /tmp/bex-plugin/plugins/cursor/bex ~/.cursor/plugins/local/bex
  ```

  `cursor-agent --plugin-dir ~/.cursor/plugins/local/bex` loads it for one CLI session.

- **A team marketplace** (Teams and Enterprise). An admin imports `https://github.com/bex-co/bex` under Dashboard → Plugins & MCPs → New marketplace → Import from a repository; Cursor reads `.cursor-plugin/marketplace.json`, which lists the plugin.

Cursor opens bex's sign-in and consent pages the first time a bex tool runs, or when you select Connect for bex in its MCP settings (`cursor-agent mcp login bex` from the CLI). Render's hook runs `render blueprints validate` on `afterFileEdit`, whose output Cursor does not pass to the agent; bex's runs on `postToolUse` for the `Write` tool and only suggests the command, as its Claude Code hook does.

### Without the plugin

Render's Cursor plugin signs in with the static client id `cursor`, and so does this `~/.cursor/mcp.json` (global) or `.cursor/mcp.json` (project):

```json
{
  "mcpServers": {
    "bex": {
      "url": "https://api.bex.co/mcp",
      "auth": {
        "CLIENT_ID": "cursor"
      }
    }
  }
}
```

Cursor opens the dashboard login and the consent page on first use (`cursor-agent mcp login bex` from the CLI), with its callback on `http://localhost:8787/callback`. For a headless setup, a header with a bex [API key](#the-api-key-alternative-headless--ci-any-client), which is a bearer and does not expire, works instead of `auth`: `"headers": {"Authorization": "Bearer ${env:BEX_API_KEY}"}`.

## Pi

Render's preferred Pi setup is its package (`render.com/agents/pi.md`: `pi install https://github.com/render-oss/render-pi-plugin`), and so is bex's (w4/m745):

```bash
npm install -g --ignore-scripts @earendil-works/pi-coding-agent
pi install https://github.com/bex-co/bex-pi-plugin
```

Pi installs a git source whole, so bex's package has a repository of its own, as Render's does (w4/785). `.github/workflows/sync-plugins.yml` fills [`bex-co/bex-pi-plugin`](https://github.com/bex-co/bex-pi-plugin) from `plugins/pi/bex` once its tests pass on `main`, and tags each package version for pinned installs (`pi install https://github.com/bex-co/bex-pi-plugin@v1.0.0`). Installs made from `https://github.com/bex-co/bex` still update, through that repository's root `package.json`; to switch, run `pi remove https://github.com/bex-co/bex` first. Restart Pi to load the package: it brings the 21 skills as `/skill:bex-*` and the MCP server `bex` at `https://api.bex.co/mcp` through `pi-mcp-adapter`, lazy, with Render's public client id `pi`. Run `/mcp-auth bex` in a session to sign in on bex's consent page; until then the first session reports one 401, as Render's does. Once you approve, `/mcp-auth bex` reconnects the server before it returns, and Pi holds a request typed meanwhile until then, so the next bex tool call in that session answers (pi-mcp-adapter 7.0.1, w4/781). An RPC client sends its next prompt after Pi answers the `/mcp-auth bex` prompt: a tool call from one sent earlier runs before the reconnect and answers "requires OAuth authentication". For CI, or headless Linux with no unlocked credential store, set `BEX_API_KEY` to a bex [API key](#the-api-key-alternative-headless--ci-any-client) before starting Pi, as Render's package reads `RENDER_API_KEY`: the adapter sends it as the bearer.

## VS Code

Render has no id or setup page for VS Code, so `vscode` is bex's own (w4/m629). Add the server to `.vscode/mcp.json` in a workspace, or to your user `mcp.json` (**MCP: Open User Configuration**):

```json
{
  "servers": {
    "bex": {
      "type": "http",
      "url": "https://api.bex.co/mcp",
      "oauth": {
        "clientId": "vscode"
      }
    }
  }
}
```

Run **MCP: List Servers**, choose **bex**, then **Start Server**. While the chat runs on the Copilot harness, which is the default, that list holds the Copilot session's own servers, and starting one before the first message fails with "Cannot start an MCP server before the session runtime has been created". Choose **Show locally configured servers…** in the list first (1.151.1). VS Code asks whether bex may authenticate; choose **Allow**, then **Open**, sign in at the dashboard and approve the consent page. VS Code then refreshes the token on its own.

When VS Code cannot listen on a loopback port it asks "Would you like to try a different way? (URL Handler)"; **Yes** signs in through `https://vscode.dev/redirect`, which a remote window always uses. That page hands the code to a `vscode://` address, so bex asks for your approval on every such sign-in, as it does for a loopback callback.

## Zed

Render has no id or setup page for Zed either, so `zed` is bex's own (w4/m629). This is the MCP client in the Zed you installed yourself; [opening a bex session in Zed](ADR054-open-in-zed.md) is separate. Add the server to Zed's `settings.json`:

```json
{
  "context_servers": {
    "bex": {
      "url": "https://api.bex.co/mcp",
      "oauth": {
        "client_id": "zed",
        "client_secret": ""
      }
    }
  }
}
```

Keep the empty `client_secret`: `zed` is a public client and has no secret, but without the key Zed 1.33.0 asks for one in its settings and opens no browser. Then open Settings → AI → MCP Servers, select **Authenticate** for bex, sign in at the dashboard and approve the consent page within two minutes, after which Zed stops waiting.

## OpenCode

Render's preferred OpenCode setup is its plugin installer (`render.com/agents/opencode.md`), which writes its MCP server, with an API key, into `~/.config/opencode/opencode.json` and installs its skills, commands, agent and Blueprint validation ("OAuth: Not supported yet"). bex's is the same installer with bex's names (w4/789):

```bash
curl -fsSL https://raw.githubusercontent.com/bex-co/bex-opencode-plugin/main/install.sh | bash -s -- --enable-mcp
```

It needs Node.js 18+ or Bun and curl or wget, as Render's does, and no git: it downloads the 240 KB tarball of [`bex-co/bex-opencode-plugin`](https://github.com/bex-co/bex-opencode-plugin), a repository that holds only the plugin, as `render-oss/render-opencode-plugin` does (w4/797). `.github/workflows/sync-plugins.yml` fills it from `plugins/opencode/bex` once its tests pass on `main`. The command documented before, which runs `bex-co/bex`'s own `plugins/opencode/bex/install.sh`, still works where git is installed, and either command upgrades what the other installed. Walked on production on 2026-12-23 in a container with no git: OpenCode 1.19.6 listed bex as connected and called `bex_list_workspaces`. The first start after an install takes a minute or two, for Render's plugin as for bex's, while OpenCode downloads the plugin's dependency. It copies `plugins/bex.ts`, the 21 `bex-*` skills, the `@bex` agent and the `/deploy-to-bex` and `/check-bex-status` commands into OpenCode's config directory (`$OPENCODE_CONFIG_DIR`, else `$XDG_CONFIG_HOME/opencode`, else `~/.config/opencode/`), and a rerun upgrades the files you did not change and keeps the ones you did (`--force` replaces them, `--dry-run` previews). The plugin adds the `bex_validate_blueprint` tool and runs `bex blueprints validate` after an agent writes, edits or patches a `render.yaml`, `render.yml` or `bex.yml`, as Render's runs `render blueprints validate`. `--enable-mcp` merges this entry into `opencode.json`, keeping every other setting, and keeps an existing `mcp.bex` unless `--force`:

```json
{
  "mcp": {
    "bex": {
      "type": "remote",
      "url": "https://api.bex.co/mcp",
      "enabled": true,
      "oauth": false,
      "headers": {
        "Authorization": "Bearer {env:BEX_API_KEY}"
      }
    }
  }
}
```

Set `BEX_API_KEY` to a bex [API key](#the-api-key-alternative-headless--ci-any-client) in the environment OpenCode starts in, and restart OpenCode. Without the installer, merge the same entry by hand and install the skills with `npx skills add bex-co/skills`, Render's skills fallback.

## Codex Desktop

Codex in the ChatGPT desktop app shares Codex CLI's `~/.codex/config.toml`. With Codex CLI installed, `codex plugin marketplace add bex-co/bex` makes bex's plugin appear under Plugins, and `codex mcp add` (with `--oauth-client-id codex`, or `--bearer-token-env-var BEX_API_KEY`) configures both clients, as `render.com/agents/codex-desktop.md` says for Render.

## The API-key alternative (headless / CI, any client)

Create a key in the dashboard (Settings → API Keys) or with `POST /v1/api-keys`. The answer carries the key once, as one string (`bex_<id>_<secret>`). Send it as the bearer, as a Render API key is sent (w7/m426, [ADR012 §8e](ADR012-auth.md#8e-an-api-key-is-a-bearer-token-w7m426)):

```sh
curl -H "Authorization: Bearer $BEX_API_KEY" https://api.bex.co/v1/services
```

The key is also a Hydra `client_credentials` OAuth2 client. A caller that wants a credential that expires can exchange the key's id and secret for a 15-minute access token ([ADR006-bex-api.md#auth](ADR006-bex-api.md#auth)):

```sh
TOKEN=$(curl -s -X POST https://oauth.bex.co/oauth2/token \
  -d "grant_type=client_credentials&client_id=$KEY_ID&client_secret=$KEY_SECRET" | yq .access_token)
```

Either way it hits the same `/mcp` introspection and OpenFGA authorization path a user-consented token does; the one difference is an empty `aud`, which bex-api accepts by design so plain API keys keep working ([ADR012-auth.md §7](ADR012-auth.md#7-oauth-21-provider-for-agents-one-dashboard-login-first-party-sessions--third-party-clients-w4m9)).

## Local dev: `/mcp` on a dev stack

An agent on a developer's machine connects to a dev stack's `/mcp` over HTTP, as it connects to `https://api.bex.co/mcp`. `bash scripts/dev-env.sh <N> up` starts one, with its own bex-api, control-plane database, Kratos and Hydra, and prints the API's port. Create an [API key](#the-api-key-alternative-headless--ci-any-client) on that stack, then: `claude mcp add --transport http bex-dev http://localhost:<port>/mcp --header "Authorization: Bearer $BEX_API_KEY"`. bex-api served MCP over stdio until w22/m1227: that mode ran without the control-plane database every workspace, service and membership lives in, and it is gone. `api mcp-stdio` and `BEX_MCP_STDIO` now stop bex-api at startup with a pointer here.

An agent that wants a local **stdio** server runs Render's: [render-oss/render-mcp-server](https://github.com/render-oss/render-mcp-server), unmodified, at the commit `lego/backend/internal/api/openapi/render-mcp-tools.json` pins. It reads three variables: `RENDER_API_KEY` takes a bex API key, `RENDER_HOST` names bex's API host (`api.bex.co`; Render's default is `api.render.com`), and the optional `RENDER_WORKSPACE` preselects a workspace. It always calls `https://$RENDER_HOST/v1`, so a dev stack's plain-HTTP port needs a TLS front whose certificate the server trusts. Run on 2026-12-27 (w22/m1227) at `7466ded`, through such a front, against a local bex-api with its control-plane database, an in-memory Hydra and the mock cluster's Loki: `initialize`, `tools/list` (its 56 tools), `get_selected_workspace`, `list_services`, `get_service` and `list_logs` each answered from bex with no tool error, using the same key REST answered.

## Delegating coding work: the narrow `/mcp/cloud-agents` endpoint

An orchestrator, CI bot or third-party agent that only needs to hand bex coding work does not have to load the whole catalog or ask for `bex.write` ([ADR094](ADR094-coding-agent-mcp.md)). `https://api.bex.co/mcp/cloud-agents` is the same MCP server — same auth gate, rate limiter, `workspaceId` binding and error shapes — filtered to the **Cloud Agents** toolset: `get_agent_session_capabilities`, `create_agent_session`, `wait_agent_sessions`, `get_agent_session`, `list_agent_sessions`, `send_agent_session_message`, `get_agent_session_transcript`, `get_agent_session_tool_output`, `cancel_agent_session`, plus `list_workspaces` and `list_repos` to address them. Archive, delete, attach-ticket and admin tools stay on `/mcp`.

```bash
claude mcp add --transport http bex-cloud-agents https://api.bex.co/mcp/cloud-agents
# on a dev stack (see Local dev above):
claude mcp add --transport http bex-cloud-agents-dev http://localhost:<port>/mcp/cloud-agents --header "Authorization: Bearer $BEX_API_KEY"
```

**Consent.** The endpoint's 401 asks for the scope **`bex.cloud_agents`** (`scope="bex.cloud_agents"`) and its document lists only that one, as Devin's server asks for `devin` (w37/050), so a client that follows the spec's scope selection asks for it alone: Claude Code and Codex ask for `bex.cloud_agents offline_access`, and the consent page lists and grants those two. It lets the token run cloud agents and nothing else: it satisfies the scope check for the toolset above only, never for services, databases or env vars, nor for what only a workspace admin may do (writing agent secrets or skills, taking over an automation), which needs `bex.write` (such a call answers `insufficient_token_scope` naming it; sign in to `/mcp` for those tools), and OpenFGA still decides every call (the caller needs `can_create` to start a session). The sessions it starts get the agent secrets any session gets (every workspace-scoped one, every one scoped to the session's repository and any named in `secretNames`), never a service's env vars, and the consent page's line for the scope says so (user decision 2026-12-29, [ADR094](ADR094-coding-agent-mcp.md) D9). `bex.read` / `bex.write` keep working as before, so a token that already holds the four scopes keeps them. Tokens stay audience-bound to the `BEX_OAUTH_RESOURCE` (`…/mcp`): `/.well-known/oauth-protected-resource/mcp/cloud-agents` names `https://api.bex.co/mcp/cloud-agents` (w37/m1144), and the consent page grants the `/mcp` audience for it.

**The loop.** The model should never poll:

1. `get_agent_session_capabilities` — is GitHub connected and a model ready (`ready`)?
2. `create_agent_session` with `idempotencyKey` (any unique string, 1–128 printable ASCII). A timed-out call can be retried with the same key and request: the first session comes back with `created: false` instead of a second sandbox. The same key with a different request is `409 AGENT_SESSION_IDEMPOTENCY_KEY_REUSED`; a key frees after 24 h. `branch` is optional (the server uses `bex-agent/<ags-id>`); `title` and `tags` label the session for filtering.
3. `wait_agent_sessions { ids, until: "all"|"any", timeoutSeconds ≤ 25 }` — blocks server-side until the sessions leave `state: working`. When `timedOut` is true they are still working: call again.
4. Read `outcome` (`summary`, `pullRequest`, `deliveryNote`, `failureReasonCode`) from the result or `get_agent_session`; fall back to `get_agent_session_transcript` only when the summary is not enough.
5. `send_agent_session_message` for a follow-up turn when `steerable` is true.

`state` is `working`, `succeeded`, `failed` or `canceled` (`needs_input` is reserved); a `succeeded` session usually stays `steerable`, so "finished" never means "closed".

## Troubleshooting

- **401 with a bare `WWW-Authenticate: Bearer` (no `resource_metadata`), or the `.well-known` URL 404s** — this deployment hasn't set `BEX_OAUTH_ISSUER`/`BEX_OAUTH_RESOURCE`, so there's nothing for a discovery-driven client to find. Nothing to fix agent-side: either ask the platform operator to set both, or use the [API-key path](#the-api-key-alternative-headless--ci-any-client) instead, which needs neither.
- **Claude Code says "Incompatible auth server: does not support dynamic client registration", or Codex says "Dynamic client registration not supported"** — the client was added without a client id, so it tried to register, and the authorization server's metadata (`curl -s https://oauth.bex.co/.well-known/oauth-authorization-server`) has no `registration_endpoint`: bex offers no registration. Add it with Render's id instead: `claude mcp add --transport http --client-id claude bex https://api.bex.co/mcp`, or `codex mcp add bex --url https://api.bex.co/mcp --oauth-client-id codex` ([Render's client ids](#renders-client-ids-w4m743)). VS Code's "Dynamic Client Registration not supported" dialog and Zed's "Authorization server supports neither CIMD nor DCR" mean the same: add the `oauth` block for [VS Code](#vs-code) or [Zed](#zed).
- **Zed says "A client secret is required to connect this server"** — its `oauth` block has a `client_id` and no `client_secret`. Add `"client_secret": ""` ([Zed](#zed)).
- **`invalid_client` after `claude mcp add … --client-id claude`, `codex mcp add … --oauth-client-id codex`, Cursor's `CLIENT_ID: "cursor"`, or the `vscode` or `zed` id** — the deployment has not run `scripts/ops/auth-bootstrap-client.sh` since w4/m743 (since w4/m629 for `vscode` and `zed`), so Hydra has no such client. Operator fix: run it (production's deploy does on every rollout).
- **Hydra's error page says `invalid_request` about the redirect URI after `--client-id claude`** — the Hydra running is the stock release, which matches `localhost` callbacks only on the registered port. bex's build (`deploy/hydra`, pinned in `deploy/gitops/base/values/hydra.values.yaml`) matches any port; an operator fix.
- **`error=invalid_target` back at the agent** — the client asked for a `resource` that is not this server's MCP endpoint (`https://api.bex.co/mcp`, or its `/cloud-agents` path). Check the URL the client was given.
- **503 on `/mcp` (or any route)** — Hydra or Kratos is unreachable; bex-api fails closed rather than falling through to an unauthenticated response ([ADR012-auth.md](ADR012-auth.md)). This is an operational outage, not a client misconfiguration — retry once the platform is back.
- **`404 session not found` after a successful initialize** — this identifies a pre-w2/m58 bex-api replica still serving the old stateful transport. Current releases accept the session id on any replica and share selected-workspace state through Postgres; upgrade every pod in the rollout rather than adding sticky routing.
- **`error=access_denied` back at the agent** — the consent screen was denied (by you, or by someone closing the tab on it). Re-run the connect and approve it; nothing needs fixing platform-side. Note the flow also denies when the browser that answers consent isn't the one that logged in (the session must own the authorization) — if you signed in as a different user mid-flow, sign out and start over.
- **400 `invalid_scope: … must also request at least one of bex.read, bex.write, bex.sensitive` at consent (w8-routine/m27)** — your client asked for the API **audience** without a granular **capability**. Identity-only scopes (`openid`, `offline_access`) never confer API authority, and the legacy `bex.api` alias is platform-client compatibility only — a third-party client cannot use it as an umbrella grant. Fix client-side: request at least `scope=openid offline_access bex.read` (add `bex.write` / `bex.sensitive` only if the agent must mutate or read secrets). The three capabilities are advertised in the [RFC 9728 metadata](https://api.bex.co/.well-known/oauth-protected-resource) `scopes_supported`, which the MCP authorization spec tells discovery-driven clients to honor.
- **401 on `/mcp` after a previously working connect (Connected Agents still listed) (w8-routine/m27)** — the token was minted under the round-14 `bex.api` / identity-only regime. Those grants introspect inactive immediately on deploy; listed Connected Agents entries do not self-heal. Re-run the client's connect/login so it re-consents for `bex.read` (and `bex.write` / `bex.sensitive` if needed). Official CLI and bex-mobile (platform-marked) keep working.
- **The consent screen 503s ("consent provider not configured")** — the dashboard has no `HYDRA_ADMIN_URL`, so it can't reach Hydra's admin API to complete the grant. Operator fix, not a client one.
- **The login page asks you to confirm your password even though you're already signed in** — a browser signed in at the dashboard is not asked, as on Render: the login page accepts the authorization against your session and goes straight to the consent screen (w7/079, [ADR012-auth.md §7](ADR012-auth.md#7-oauth-21-provider-for-agents-one-dashboard-login-first-party-sessions--third-party-clients-w4m9)). You are asked only when the agent itself asked for a fresh sign-in (`prompt=login`, or a `max_age` older than your session's sign-in), or when your session still owes a second factor. Confirm once and the flow continues.
- **The login page sits on a loading skeleton and the connect never completes** — a dashboard from before w4/m17. Kratos v1.3.1 answered the signed-in browser's flow request with `200 null` (it has already accepted the challenge and there is nothing to render; v26.2.0 answers `400 session_already_available`), which the login page rendered as "no flow yet", forever. Fixed by handing the challenge back to Kratos as a browser navigation; if you see this, the dashboard needs updating — signing out first is the workaround.
- **You want an agent to skip the consent screen entirely** (a first-party CI agent, say) — the operator blesses its `client_id` once: Hydra admin `PATCH` → `skip_consent: true`, or add it to the dashboard's `OAUTH_TRUSTED_CLIENTS`. It takes effect only for a confidential client or an https callback; a public client on a loopback or private-use callback still asks every time ([ADR012 §7](ADR012-auth.md#7-oauth-21-provider-for-agents-one-dashboard-login-first-party-sessions--third-party-clients-w4m9)). That is purely a convenience; unblessed clients connect fine, they just ask the user first.
- **Token works once, then 401s a few minutes later** — expected: access tokens are deliberately short-lived (15m, `ADR012-auth.md §8`). An OAuth-flow token carries a refresh token your client should use silently. A token exchanged from an API key has none: re-run the `client_credentials` exchange, or send the key itself as the bearer, which does not expire (`ADR012-auth.md §8e`).

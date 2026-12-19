# w4 · m743 — Coding agents sign in to bex's MCP with Render's client ids (`claude`, `codex`, `cursor`, `pi`), as on Render

**Worker:** worker4 **Goal:** each command and plugin config Render documents for its MCP server signs in to bex when only the URL changes: `claude mcp add --transport http --client-id claude bex https://api.bex.co/mcp`, `codex mcp add bex --url https://api.bex.co/mcp --oauth-client-id codex`, Cursor's `"auth": {"CLIENT_ID": "cursor"}`, Pi's `pi`, and a claude.ai custom connector with OAuth client id `claude`. None of them needs Dynamic Client Registration. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Hydra matches `http://localhost:<any port>` against a registered loopback redirect — **DONE** | 2h30m | — |
| [t002](done/t002.md) | Seed the public clients `claude`, `codex`, `cursor` and `pi` with Render's redirect URIs — **DONE** | 1h15m | — |
| [t003](done/t003.md) | Consent turns RFC 8707 `resource` into the access-token audience for these clients — **DONE** | 1h30m | t002 |
| [t004](done/t004.md) | A client that asks for no scope still gets a usable grant — **DONE** | 45m | t003 |
| [t005](done/t005.md) | The OAuth e2e harness signs in as `claude` and `codex` do — **DONE** | 1h | t001, t003 |
| [t006](done/t006.md) | ADR012, ADR025, ADR018 and the bex plugin say what works — **DONE** | 1h15m | t003, t004 |
| [t007](done/t007.md) | Live: Claude Code, Codex, Cursor and claude.ai sign in to production — **DONE** | 1h30m | t005, t006 |
| [t008](done/t008.md) | Render parity — **DONE** | 25m | t007 |
| [t009](done/t009.md) | Simplify — **DONE** | 15m | t008 |
| [t010](done/t010.md) | Test coverage — **DONE** | 30m | t008 |
| [t011](done/t011.md) | Closeout — **DONE** | 10m | t009, t010 |

Total: **11 tasks, about 11h05m**.

## Definition of done

- On production, a fresh Claude Code runs `claude mcp add --transport http --client-id claude bex https://api.bex.co/mcp` and signs in. It sends a `localhost` callback on a random port, the user approves bex's consent page, and `list_workspaces` answers. A call after the 15-minute access token expires still answers.
- Codex does the same with `codex mcp add bex --url https://api.bex.co/mcp --oauth-client-id codex`. Cursor (static `CLIENT_ID` `cursor`) and a claude.ai custom connector with OAuth client id `claude` do the same, or the worker host's lack of the client is recorded.
- Hydra (`GET /admin/clients/<id>`) holds `claude`, `codex`, `cursor` and `pi` as public PKCE clients with Render's redirect URIs and an `audience` of `BEX_OAUTH_RESOURCE`. None of them is in `BEX_OAUTH_PLATFORM_CLIENTS` or `OAUTH_TRUSTED_CLIENTS`, so each sees the consent page, as Render shows its own approval page.
- Their tokens carry `aud` = `https://api.bex.co/mcp`. A `resource` naming anything else gets no token. `BEX_OAUTH_REQUIRE_AUDIENCE=1` and the w1/m67 F1 rule are unchanged.
- Hydra accepts `http://localhost:<any port>/<registered path>` for a registered `http://localhost/<path>`, and still refuses an unregistered path. The upstream offer to ory/hydra is linked: [w4/775](../../blocked/775.md), waiting on the user's go-ahead to open the pull request (amended 2026-12-02: an external pull request needs the user's sign-off).
- `scripts/auth-oauth21-e2e.sh` has `claude` and `codex` legs, both passing with refresh.
- ADR012 §7 records the parity decision, ADR025 gives each client's command, ADR018 records the rows, and `plugins/claude-code/bex/.mcp.json` carries `"oauth": {"clientId": "claude"}`.

## Source + Goal linkage

- **Source:** the user's request on 2026-12-01: "Render parity 最重要，你调研一下怎么实现" ("Render parity matters most; research how to implement it"). This followed a discussion of whether bex should register one OAuth client per agent installation (DCR) or use Render's fixed client ids. Filed by `/pm them to w4`. It reverses the 2026-11-24 withdrawal of pre-registered ids from w4/m629, recorded in m629's Source line, on the user's parity-first instruction.
- **Evidence (2026-12-01):**
  - **Render's client ids and redirects.** Render's authorization server publishes no `registration_endpoint`, accepts only public PKCE clients and requires `resource=https://mcp.render.com/mcp` (`https://api.render.com/.well-known/oauth-authorization-server`, plus unauthenticated probes of its authorize endpoint). Its plugins fix the client ids:
    - `claude`: [render-plugin-claude-code `.mcp.json`](https://github.com/render-oss/render-plugin-claude-code/blob/main/.mcp.json), `"oauth":{"clientId":"claude"}`. The same id serves a claude.ai or Claude Desktop custom connector ([render.com/agents/claude-desktop.md](https://render.com/agents/claude-desktop.md)).
    - `codex`: [render-codex-plugin](https://github.com/render-oss/render-codex-plugin).
    - `cursor`: [render-cursor-plugin](https://github.com/render-oss/render-cursor-plugin), `"auth":{"CLIENT_ID":"cursor"}`.
    - `pi`: [render-pi-plugin `src/mcp.ts`](https://github.com/render-oss/render-pi-plugin/blob/main/src/mcp.ts).
    - Render also accepts `factory` and `amp`, but documents neither and their redirect URIs are unknown, so they are left out.
  - **What each client sends.**
    - Claude Code 2.1.322 sends `http://localhost:<49152–65535>/callback` and listens on 127.0.0.1 ([code.claude.com/docs/en/mcp](https://code.claude.com/docs/en/mcp)).
    - Codex sends `http://127.0.0.1:<port>/callback/<id>`, where `<id>` is `base64url(sha256(MCP URL)[:9])` ([`oauth_callback.rs`](https://github.com/openai/codex/blob/main/codex-rs/rmcp-client/src/oauth_callback.rs)). For `https://api.bex.co/mcp` that is `zJSSW76bI-Vn`, and for `…/mcp/cloud-agents` it is `FsmOuZVSGErV` (computed 2026-12-01).
    - Cursor sends `http://localhost:8787/callback` ([cursor.com/docs/mcp](https://cursor.com/docs/mcp)).
    - claude.ai sends `https://claude.ai/api/mcp/auth_callback` ([claude.com/docs/connectors/building/authentication](https://claude.com/docs/connectors/building/authentication)). That page asks servers to ignore the port on `localhost` and `127.0.0.1`.
  - **Hydra v26.2.0 cannot match Claude Code's callback.** It skips the port only for IP literals ([`fosite/authorize_helper.go:132-147`](https://github.com/ory/hydra/blob/v26.2.0/fosite/authorize_helper.go): `isLoopbackAddress` is `net.ParseIP(hostname).IsLoopback()`). So `http://localhost:<random>/callback` never matches. The comment above `bex-desktop` in `scripts/ops/auth-bootstrap-client.sh` says otherwise and is wrong for `localhost`.
  - **Hydra re-checks the audience at refresh, so each client must list it.** Consent and the code exchange do not re-check the granted audience against the client's `audience` list, but the refresh grant does (`fosite/handler/oauth2/flow_refresh.go`). A client must list `BEX_OAUTH_RESOURCE`, or its first refresh fails.
- **Goal linkage:** this advances ADR008's AI-native pillar (agents are first-class users) and the MCP surface of Render parity, the top product principle (AGENTS.md).
- **Expected outcome:** a user follows Render's agent docs or plugin configs with bex's URL and signs in with OAuth and no stored credential. Hydra keeps one client per product, not one per installation.
- **Why now:** OAuth sign-in for agents fails on production today. Registration is not discoverable (w34-routine/543), and `resource` is not turned into an audience (w4/m629 t001). This path needs no registration, so Codex, Cursor, Pi and claude.ai work on stock Hydra once t002–t003 ship, and Claude Code works once t001 does. w4/m631 (plugin) and w4/m632 (`agents.md`) wait on agent sign-in. t006 re-points their gates at this milestone's live check.
- **Relation to w4/m629 and w34-routine/543:** they stay as bex's DCR path for clients with no pre-registered id (VS Code, Zed, generic SDK clients). That path is "bex ahead" in ADR018, kept for compatibility, and the 2026-07-28 MCP spec marks DCR deprecated. t003 and m629 t001 share the consent code, and whichever lands first owns the helper.
- **Render parity:** included. This changes the OAuth sign-in surface every MCP client meets.

## Parked 2026-12-02

t001–t006 shipped in `3acf471395` (Render's four client ids, the consent's `resource` and scope rules, the Hydra build recipe) and `5685b24c77` (Hydra pinned to bex's build, the e2e legs, the docs, the plugin's `clientId`). The live check (t007) needs production to run both: the dashboard consent route and the clients `deploy.yml` seeds arrive with the platform pin, and Hydra's values reach Argo from `main`. **Gate:** pin must carry `5685b24c77`. **Next:** run t007 as written (Claude Code with `--client-id claude`, Codex with `--oauth-client-id codex`, Cursor with `CLIENT_ID` `cursor`, a claude.ai connector with client id `claude` where the worker host has one; consent, `list_workspaces`, a call after 15 minutes, revoke in Connected Agents), first confirming `GET /admin/clients/claude` on production and that `oauth.bex.co`'s Hydra reports `0b84568fffccf151dc5e6c7955fdfb738555bf4b-bex.1`; then t008–t011. Upstream offer: [w4/775](../../blocked/775.md), waiting on the user.

## Unblocked 2026-12-02

- **Affected:** w4/m743 t007–t011. **Source:** verified evidence (`/loopx w4` worker), not a user decision.
- **Gate cleared:** the newest pin on `origin/main` is `8bb04210715b` (`3de5d8b625`), and `git merge-base --is-ancestor 5685b24c77 8bb04210715b` succeeds (so does `3acf471395`). bex-api and the dashboard on the production app cluster run that pin's digests.
- **Hydra on production:** both `auth/hydra` pods run `ghcr.io/bex-co/bex-operator:hydra-26.2.0-bex.1-3acf4713…@sha256:1192c471…`, the ref `deploy/gitops/base/values/hydra.values.yaml` pins. `hydra version` in the pod prints `Version: v26.2.0`, `Git Hash: 0b84568fffccf151dc5e6c7955fdfb738555bf4b-bex.1`. The admin `/version` route reports only `v26.2.0`, so the git hash is the build's mark.
- **The four clients:** `GET /admin/clients/{claude,codex,cursor,pi}` returns each as a public client (`token_endpoint_auth_method: none`, grants `authorization_code` + `refresh_token`, `skip_consent: false`, no secret) with `audience: ["https://api.bex.co/mcp"]` and Render's redirect URIs (`claude`: `http://localhost/callback`, `http://127.0.0.1/callback`, `https://claude.ai/api/mcp/auth_callback`; `codex`: `/callback/zJSSW76bI-Vn` and `/callback/FsmOuZVSGErV` on both loopback hosts plus ChatGPT's connector callback; `cursor`: `http://localhost:8787/callback` and Cursor's two app callbacks; `pi`: `/callback` on both loopback hosts). `BEX_OAUTH_PLATFORM_CLIENTS` on bex-api and the dashboard names none of them, `OAUTH_TRUSTED_CLIENTS` is empty, `BEX_OAUTH_RESOURCE` is `https://api.bex.co/mcp` and `BEX_OAUTH_REQUIRE_AUDIENCE` is `1`.
- **Next:** t007's live sign-ins with each client's config isolated under `/tmp`, signed in as the QA user, then t008–t011.

## Closed 2026-12-02

t007–t011 done: Claude Code, Codex and Cursor sign in to production with Render's client ids and only the URL changed, call `list_workspaces` and refresh after the 15-minute token expires. bex's side of the claude.ai connector passed, and Connected Agents revokes each grant. The sign-in from a claude.ai account needs the user (w4/780), and the slow `tools/list` the walk found is w4/779.

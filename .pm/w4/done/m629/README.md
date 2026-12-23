# w4 · m629 — VS Code and Zed connect to bex's MCP with fixed OAuth client ids

**Worker:** worker4 **Goal:** a VS Code or Zed user signs in to `https://api.bex.co/mcp` through bex's OAuth with a fixed client id, as Claude Code, Codex, Cursor and Pi already do, instead of storing an API key. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Measure how VS Code and Zed sign in to an MCP server with a configured client id — **DONE** | 1h | — |
| [t002](done/t002.md) | Seed a fixed client id for each client that accepts one — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Docs give VS Code and Zed a setup that works — **DONE** | 30m | t002 |
| [t004](done/t004.md) | Live: VS Code and Zed sign in to production — **DONE** | 45m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005, t006 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t007 |

Total: **8 tasks, about 4h15m**.

## Definition of done

- For VS Code and for Zed, the README records the version measured, the callback URLs it sends and whether it accepts a configured client id.
- Each one that does signs in on production with its fixed id, `list_workspaces` answers, and a call after the 15-minute access token expires still works.
- One that does not is documented as API-key only.
- `scripts/auth-oauth21-e2e.sh` has a leg per new id and passes. bex still offers no client registration.

## Replanned 2026-12-22

This milestone was "Claude Code, Codex and Cursor connect with no flags", through client registration. The owner decided on 2026-12-22 that bex offers fixed client ids and no registration, as Render does ([ADR012 § 7](../../../../docs/ADR012-auth.md#7-oauth-21-provider-for-agents-one-dashboard-login-first-party-sessions--third-party-clients-w4m9)). Claude Code, Codex, Cursor and Pi have had fixed ids since [w4/m743](../m743/README.md), so the clients left are the ones with no id yet. None of the old tasks had started. They are replaced here, and w34-routine/543, on which they depended, is superseded. Client ID Metadata Documents may serve such clients once open-source Hydra supports them.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one more aspect of render parity for w4`, 2026-11-24 (how a coding agent connects to bex), replanned by the owner's decision of 2026-12-22.
- **Goal linkage:** ADR008 AI-native (agents are first-class users) and the MCP surface of Render parity.
- **Expected outcome:** the common MCP clients beyond Render's four connect to bex with a revocable, user-consented credential.
- **Why now:** these clients can use only an API key today. The measurement comes first because it decides whether there is anything to build.
- **Render parity:** included (MCP and OAuth surface).

## Measured (2026-12-22)

Both current releases were run on Linux arm64 with throwaway profiles against a local stack (production's Hydra git hash, the real consent page and bex-api). Both accept a configured client id, so both get one.

| | VS Code 1.151.1 | Zed 1.33.0 |
| --- | --- | --- |
| Setting | `servers.<name>.oauth.clientId` in `mcp.json` | `context_servers.<name>.oauth.client_id` in `settings.json`, or "OAuth Client ID" under Settings → AI → MCP Servers → Configure |
| Callback seen | `http://127.0.0.1:33418/` | `http://127.0.0.1:<random>/callback` |
| Callback read in the source, not seen | a random port when 33418 is taken; `https://vscode.dev/redirect` for a remote window or when no loopback port opens | none |
| Scopes | the four `bex.*` and `offline_access` | the four `bex.*`, no `offline_access` |
| `resource`, PKCE | the MCP URL, S256 | the MCP URL, S256 |
| No client id | "Dynamic Client Registration not supported" dialog naming `http://127.0.0.1:33418` and `https://vscode.dev/redirect` | "Authorization server supports neither CIMD nor DCR. Configure a pre-registered client_id in your settings" |
| Signed in locally | `list_workspaces` answered before and after a refresh | `list_workspaces` answered before and after the access token expired, and the session survived a restart |

- **Zed needs `"client_secret": ""`.** With a `client_id` alone, Authenticate in its settings page answers "A client secret is required to connect this server" and opens no browser.
- **VS Code refreshes early** (under five minutes left) and once per request in flight, so it needs the 60 s refresh grace period production has. Without it, it asked to sign in again and again; the e2e script's Hydra now has it too.
- **`https://vscode.dev/redirect` forwards the code** to the `vscode://` address in `state` (checked with curl), so a public client behind it is not identified.

## Shipped (2026-12-22)

- **Ids:** `vscode` and `zed`, public PKCE clients with the consent page shown. Render has none: its authorization server answers `invalid_client` for both, its agent pages for them answer 404, and its MCP page only links the editors' own docs (read 2026-12-22).
- **Consent:** Zed is granted `offline_access` though it does not ask, so it stays signed in past 15 minutes. A sign-in through `https://vscode.dev/redirect` asks every time.
- **`scripts/auth-oauth21-e2e.sh`** signs each id in on its own callbacks, refreshes, and calls `/mcp` and `/mcp/cloud-agents`; it passes. bex still offers no registration (its leg 6).
- **Docs:** ADR025, ADR012 § 7, two ADR018 rows and the bex-mcp skill with its generated copies. No setup contract: Render publishes none for these clients.
- **`/simplify`:** the e2e legs of the fixed-callback clients became one loop, and the skill test's three id patterns one.
- **Found on the way:** regenerating the pack undid a sentence w1/m1203 had written into the generated files by hand; it is now a packgen rule.

## Unblocked 2026-12-23

Production pin `c021b2d71208` carries `e67a5bd4dc`. `deploy.yml` seeds the clients on each deploy, and production has them: `https://oauth.bex.co/oauth2/auth` sent `vscode` (from `http://127.0.0.1:33418/` and `https://vscode.dev/redirect`) and `zed` (from `http://127.0.0.1:4567/callback`) to the login page, and an unknown id to `invalid_client`. The gate cleared.

## Live check (2026-12-23)

Walked on production as the QA user with VS Code 1.151.1 and Zed 1.33.0 on Linux arm64, each in a container with a throwaway profile and the configuration in [ADR025](../../../../docs/ADR025-connect-an-agent.md#vs-code). The access token lives 15 minutes.

| | Signed in | `list_workspaces` | After expiry | After Revoke |
| --- | --- | --- | --- | --- |
| VS Code, `http://127.0.0.1:33418/` | 22:38Z, 306 tools | answered 22:38Z | answered 22:55Z, no new sign-in | 401, and it asks to authenticate again |
| Zed, `http://127.0.0.1:<random>/callback` | 22:36Z | answered 22:37Z, after a restart that kept the session | answered 22:55Z, no new sign-in | "OAuth authorization required" |

- **How the calls were made:** VS Code's through its own MCP client from a small test extension (`vscode.lm.invokeTool`), Zed's by its agent with a stand-in model. No Copilot account was used.
- **`https://vscode.dev/redirect` works on production.** A second VS Code profile that could open no loopback port offered "try a different way? (URL Handler)" and signed in through it: consent named `https://vscode.dev` and asked although VS Code already had a grant, the page answered with a `vscode://dynamicauthprovider/…` address, and VS Code listed 306 tools. That address was handed to `code --open-url` by hand, as the container has no desktop to do it. No remote window was walked, and no call was made after expiry on this path.
- **Found and fixed in the docs:** VS Code's chat runs on the Copilot harness by default, where **MCP: List Servers** lists that session's servers and starting one before the first message fails with "Cannot start an MCP server before the session runtime has been created". ADR025 and the bex-mcp skill now say to choose **Show locally configured servers…** first. Whether the Copilot harness itself signs in to bex needs a Copilot account and is not walked.
- **Cleaned up:** both grants revoked in Connected agents (neither client had one before the walk), the QA session signed out, the containers and profiles deleted. No bex resource was created.

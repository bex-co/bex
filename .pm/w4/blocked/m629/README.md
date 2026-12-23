# w4 · m629 — VS Code and Zed connect to bex's MCP with fixed OAuth client ids

**Worker:** worker4 **Goal:** a VS Code or Zed user signs in to `https://api.bex.co/mcp` through bex's OAuth with a fixed client id, as Claude Code, Codex, Cursor and Pi already do, instead of storing an API key. **Status:** blocked (t001–t003 and t005–t007 done; t004, t008 open)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Measure how VS Code and Zed sign in to an MCP server with a configured client id — **DONE** | 1h | — |
| [t002](done/t002.md) | Seed a fixed client id for each client that accepts one — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Docs give VS Code and Zed a setup that works — **DONE** | 30m | t002 |
| [t004](t004.md) | Live: VS Code and Zed sign in to production | 45m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005, t006 |
| [t008](t008.md) | Closeout | 10m | t007 |

Total: **8 tasks, about 4h15m**.

## Definition of done

- For VS Code and for Zed, the README records the version measured, the callback URLs it sends and whether it accepts a configured client id.
- Each one that does signs in on production with its fixed id, `list_workspaces` answers, and a call after the 15-minute access token expires still works.
- One that does not is documented as API-key only.
- `scripts/auth-oauth21-e2e.sh` has a leg per new id and passes. bex still offers no client registration.

## Replanned 2026-12-22

This milestone was "Claude Code, Codex and Cursor connect with no flags", through client registration. The owner decided on 2026-12-22 that bex offers fixed client ids and no registration, as Render does ([ADR012 § 7](../../../../docs/ADR012-auth.md#7-oauth-21-provider-for-agents-one-dashboard-login-first-party-sessions--third-party-clients-w4m9)). Claude Code, Codex, Cursor and Pi have had fixed ids since [w4/m743](../../done/m743/README.md), so the clients left are the ones with no id yet. None of the old tasks had started. They are replaced here, and w34-routine/543, on which they depended, is superseded. Client ID Metadata Documents may serve such clients once open-source Hydra supports them.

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

## Gate

t004 needs production on the commit that seeds the ids (`e67a5bd4dc`). The QA sign-in works from this checkout: `bash scripts/qa-login.sh` reads `muse.env` too, and w4/760 and w4/764 signed in with it (2026-12-23).

Then a worker walks t004 with a throwaway profile of each editor and the configurations in ADR025, updates the "local stack" wording there and in ADR018, and closes with t008. `bex.co/docs/mcp-server` still says Zed cannot connect and VS Code needs an API key: [w4/861](../861.md).

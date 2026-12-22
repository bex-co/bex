# w4 · m629 — VS Code and Zed connect to bex's MCP with fixed OAuth client ids

**Worker:** worker4 **Goal:** a VS Code or Zed user signs in to `https://api.bex.co/mcp` through bex's OAuth with a fixed client id, as Claude Code, Codex, Cursor and Pi already do, instead of storing an API key. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Measure how VS Code and Zed sign in to an MCP server with a configured client id | 1h | — |
| [t002](t002.md) | Seed a fixed client id for each client that accepts one | 45m | t001 |
| [t003](t003.md) | Docs give VS Code and Zed a setup that works | 30m | t002 |
| [t004](t004.md) | Live: VS Code and Zed sign in to production | 45m | t003 |
| [t005](t005.md) | Render parity | 20m | t004 |
| [t006](t006.md) | Simplify | 15m | t005 |
| [t007](t007.md) | Test coverage | 30m | t005, t006 |
| [t008](t008.md) | Closeout | 10m | t007 |

Total: **8 tasks, about 4h15m**.

## Definition of done

- For VS Code and for Zed, the README records the version measured, the callback URLs it sends and whether it accepts a configured client id.
- Each one that does signs in on production with its fixed id, `list_workspaces` answers, and a call after the 15-minute access token expires still works.
- One that does not is documented as API-key only.
- `scripts/auth-oauth21-e2e.sh` has a leg per new id and passes. bex still offers no client registration.

## Replanned 2026-12-22

This milestone was "Claude Code, Codex and Cursor connect with no flags", through client registration. The owner decided on 2026-12-22 that bex offers fixed client ids and no registration, as Render does ([ADR012 § 7](../../../docs/ADR012-auth.md#7-oauth-21-provider-for-agents-one-dashboard-login-first-party-sessions--third-party-clients-w4m9)). Claude Code, Codex, Cursor and Pi have had fixed ids since [w4/m743](../done/m743/README.md), so the clients left are the ones with no id yet. None of the old tasks had started. They are replaced here, and w34-routine/543, on which they depended, is superseded. Client ID Metadata Documents may serve such clients once open-source Hydra supports them.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one more aspect of render parity for w4`, 2026-11-24 (how a coding agent connects to bex), replanned by the owner's decision of 2026-12-22.
- **Goal linkage:** ADR008 AI-native (agents are first-class users) and the MCP surface of Render parity.
- **Expected outcome:** the common MCP clients beyond Render's four connect to bex with a revocable, user-consented credential.
- **Why now:** these clients can use only an API key today. The measurement comes first because it decides whether there is anything to build.
- **Render parity:** included (MCP and OAuth surface).

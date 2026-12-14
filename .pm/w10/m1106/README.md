# w10 · m1106 — An Admin can change their own role, with Render's role-change confirmations

**Worker:** worker10 **Goal:** a member may change their own role, as on Render, unless that leaves the workspace with no Admin; every role change in the dashboard asks first, in Render's words. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | A member's own role change is allowed unless it leaves no Admin, on REST, GraphQL and MCP | 1h30m | — |
| [t002](t002.md) | A self-demotion takes effect at once: role tuple, cached capabilities and the caller's permissions follow | 45m | t001 |
| [t003](t003.md) | The dashboard lets you change your own role and confirms every role change with Render's dialogs | 1h30m | t001 |
| [t004](t004.md) | ADR024's invariant matrix, the team-members capture, ADR018 and the refusal parity test say so | 30m | t001 |
| [t005](t005.md) | Walk on dev-10: a second Admin steps down to Developer; the last Admin is refused everywhere | 30m | t002, t003, t004 |
| [t006](t006.md) | Render parity | 30m | t005 |
| [t007](t007.md) | Simplify | 20m | t006 |
| [t008](t008.md) | Test coverage | 40m | t006 |
| [t009](t009.md) | Closeout | 10m | t007, t008 |

Total: **9 tasks, ~6h25m**.

## Definition of done

1. With two Admins, either sets themselves to Developer through REST (both PATCH routes), GraphQL, MCP and the dashboard, and is at once unable to manage members (tests and dev-10).
2. The last Admin's own role change is refused on every surface with one stable code and "Workspaces must have at least one admin. To update your role, first assign another member the admin role."; the dashboard shows Render's last-Admin dialog.
3. Every role change in the dashboard opens Render's confirmation with the texts in t003 first.
4. `CANNOT_CHANGE_OWN_ROLE` is gone from code, ADR024, ADR018 and `docs/render-artifacts/team-members.graphql`; `CANNOT_REMOVE_SELF` stays. `go test ./...` and `yarn lint && yarn test` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w10` (2026-12-13), item 3 of the *Team members & invitations* aspect; re-verified 2026-12-14 against `bc2ee65113` and Render's bundle, then filed by `/pm` to w10.
- **Render:** the role dialog in `WorkspaceSettings-CWKEvxNl.js` (read 2026-12-13) handles the signed-in member's own row ("Update your role to `<role>`", "You will not be able to undo this action.") and refuses only the last Admin ("To update your role, first assign another member the admin role.").
- **Verified in code (`bc2ee65113`):** `lego/backend/internal/members/service.go:1072` refuses any own-role change with `CANNOT_CHANGE_OWN_ROLE` (409) on every surface; the dashboard disables your own row (`member-action-reasons.ts:14`). w5/m101 recorded it as a bex invariant with the Render side uncaptured, and `team-members.graphql:86` asks for this exact drift to be filed.
- **Goal linkage:** [ADR008 Render parity first](../../../docs/ADR008-vision.md#render-parity-first); [ADR018 identity, workspaces & account](../../../docs/ADR018/identity-workspaces-account.md) *Workspace members & roles*; [ADR024](../../../docs/ADR024-members.md).
- **Expected outcome:** an Admin hands over and steps down without asking a colleague; no role changes by a stray click.
- **Why now:** the bundle settles the question w5/m101 left open, and the role select changes roles with no confirmation today.
- **Coordination:** [w34-routine/269](../../w34-routine/269.md) edits member removal and leave gates in `members/service.go`.
- **Render parity task:** included (t006): REST, GraphQL, MCP and the dashboard change.

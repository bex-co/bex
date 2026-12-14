# w10 · m1107 — The Team page reads as Render's: one table with invites, plan-limited roles, sort and paging, `Invite <email>`, Leave in your own row

**Worker:** worker10 **Goal:** the workspace Team page offers only the roles the plan allows, lists members and invites in one sortable, paged and searchable table, asks before cancelling an invite, and puts Leave workspace in your own row, as Render's Team Members page does. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The API names the roles the workspace's plan can assign, and both role pickers offer only those, with Render's descriptions — **DONE** | 1h30m | — |
| [t002](done/t002.md) | One table lists members and invites, with Pending invite and Expires/Expired, and Cancel invite asks first — **DONE** | 1h30m | w10/m1105/t002 |
| [t003](done/t003.md) | Sort by Member email or Role, pages of 10/25/50/100, search across invites, and `Invite <email>` on a valid unmatched search — **DONE** | 1h15m | t002 |
| [t004](done/t004.md) | Your own row's menu holds Leave workspace, with Render's dialog and last-Admin variant — **DONE** | 45m | t002 |
| [t005](done/t005.md) | Walk at 390 px and desktop on dev-10 — **DONE** | 30m | t001, t003, t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 40m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

Total: **9 tasks, ~7h10m**.

## Definition of done

1. A Pro workspace's invite dialog and role selects offer Developer and Admin only, each with Render's description, from an API field; a Scale workspace offers what bex's plan allows, and the Scale conflict is filed.
2. The Team page has one table of members and invites (expired ones marked Expired), sortable by Member email and Role, paged 10/25/50/100 and searchable; a valid unmatched email offers `Invite <email>`.
3. Cancel invite and Leave workspace open Render's dialogs, and your own row's menu holds Leave workspace.
4. Walked at 390 px and desktop on dev-10; `yarn lint && yarn test` and `go test ./...` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w10` (2026-12-13), item 4 of the *Team members & invitations* aspect; re-verified 2026-12-14 against `bc2ee65113`, which found no API returns the plan's roles and the Scale evidence conflict, then filed by `/pm` to w10.
- **Render:** `WorkspaceSettings-CWKEvxNl.js` and `member-roles-BcCU4-1b.js` (read 2026-12-13), quoted in the tasks.
- **Verified in code (`bc2ee65113`):** `features/team/types.ts` `ROLES` on both pickers whatever the plan; separate invites table with no expiry shown; revoke without confirmation; no sort, paging or search; Leave in a danger-zone card.
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR018 identity, workspaces & account](../../../../docs/ADR018/identity-workspaces-account.md) *Workspace members & roles*.
- **Expected outcome:** a Render user finds the Team page where they expect it, and no picker offers a role the plan refuses.
- **Why now:** w10/m1105 returns expired invites, which the current separate table cannot show as Render does; the plan-role picker has been wrong since w6/m12 said it "matches the plan".
- **Depends on:** w10/m1105 t002 (t002 here).
- **Render parity task:** included (t006): the dashboard and one API field change.

## Closure (2026-12-14)

1. **Roles:** a Pro workspace's invite dialog and row role selects offer Developer and Admin only, each with Render's description, from `assignableRoles` on the seat-usage read (REST, GraphQL, MCP); a Scale workspace offers bex's five; the Scale (and Hobby) conflict is [w10/073](../../073.md) (t001, walked in t005).
2. **Table:** members and invites in one table, a lapsed invite's badge tooltip "Expired 2 days ago", sortable by Member email and Role, paged 10/25/50/100, searchable, `Invite <email>` on a valid unmatched address (t002, t003, walked in t005).
3. **Dialogs:** Cancel invite, Remove team member and Leave workspace open Render's dialogs, Leave sits in your own row's menu, and the only Admin gets Render's last-Admin dialog (t002, t004, walked in t005).
4. **Checks:** walked at 390 px and 1280 px on dev-10 (t005); `yarn lint`, `yarn test`, `go test ./...` (backend) pass through `scripts/ship-gates.sh`. Render parity in t006 (drift [w10/073](../../073.md), [w10/074](../../074.md)); mutations in t008.

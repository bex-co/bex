# w10 · m1107 — The Team page reads as Render's: one table with invites, plan-limited roles, sort and paging, `Invite <email>`, Leave in your own row

**Worker:** worker10 **Goal:** the workspace Team page offers only the roles the plan allows, lists members and invites in one sortable, paged and searchable table, asks before cancelling an invite, and puts Leave workspace in your own row, as Render's Team Members page does. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | The API names the roles the workspace's plan can assign, and both role pickers offer only those, with Render's descriptions | 1h30m | — |
| [t002](t002.md) | One table lists members and invites, with Pending invite and Expires/Expired, and Cancel invite asks first | 1h30m | w10/m1105/t002 |
| [t003](t003.md) | Sort by Member email or Role, pages of 10/25/50/100, search across invites, and `Invite <email>` on a valid unmatched search | 1h15m | t002 |
| [t004](t004.md) | Your own row's menu holds Leave workspace, with Render's dialog and last-Admin variant | 45m | t002 |
| [t005](t005.md) | Walk at 390 px and desktop on dev-10 | 30m | t001, t003, t004 |
| [t006](t006.md) | Render parity | 30m | t005 |
| [t007](t007.md) | Simplify | 20m | t006 |
| [t008](t008.md) | Test coverage | 40m | t006 |
| [t009](t009.md) | Closeout | 10m | t007, t008 |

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
- **Goal linkage:** [ADR008 Render parity first](../../../docs/ADR008-vision.md#render-parity-first); [ADR018 identity, workspaces & account](../../../docs/ADR018/identity-workspaces-account.md) *Workspace members & roles*.
- **Expected outcome:** a Render user finds the Team page where they expect it, and no picker offers a role the plan refuses.
- **Why now:** w10/m1105 returns expired invites, which the current separate table cannot show as Render does; the plan-role picker has been wrong since w6/m12 said it "matches the plan".
- **Depends on:** w10/m1105 t002 (t002 here).
- **Render parity task:** included (t006): the dashboard and one API field change.

# w10 · m1108 — The organization Members page reads as Render's: tabs, Invite expiry, confirmations and typed removal

**Worker:** worker10 **Goal:** the organization Members page has Render's Members and Pending invites tabs, asks before cancelling an invite or changing an Owner, uses Render's Promote to owner and Demote from owner instead of a role select, and removes a member only after `sudo remove <email>` is typed with the workspaces they lose listed. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Members and Pending invites tabs, the invites tab disabled when empty, with an Invite expiry column — **DONE** | 1h | — |
| [t002](done/t002.md) | Cancel invite, Promote to owner and Demote from owner ask first; the role select gives way to Render's menu items — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Removing a member needs `sudo remove <email>` typed and lists the organization workspaces they lose — **DONE** | 1h15m | t001 |
| [t004](done/t004.md) | Walk as an organization Owner on dev-10 — **DONE** | 30m | t002, t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 40m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

Total: **8 tasks, ~5h25m**.

## Definition of done

1. The organization Members page has Members and Pending invites tabs, the latter disabled when empty, with an Invite expiry column.
2. Cancel invite, Promote to owner and Demote from owner each open Render's dialog before acting; the role select is gone, or its one remaining use is recorded in ADR018. _Scoped 2026-12-14: Render's Demote from owner opens no dialog (`members-BIPMtibL.js`, `DEMOTE_MEMBER` calls `updateMemberRole` at once), so bex's acts at once too (t002)._
3. Removing a member needs `sudo remove <email>` typed and lists the workspaces they lose.
4. Walked on dev-10 as an Owner; `yarn lint && yarn test` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w10` (2026-12-13), item 5 of the *Team members & invitations* aspect; re-verified 2026-12-14 against `bc2ee65113`, which added the unsigned role-select divergence, then filed by `/pm` to w10.
- **Render:** `Members-DcZR5t4h.js` (read 2026-12-13), quoted in the tasks.
- **Verified in code (`bc2ee65113`):** `organization-members-card.tsx` keeps one table with invites below, changes roles and revokes invites on one click, and removes with a plain confirmation (`:185`, `:264-265`, `:295`).
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR018 identity, workspaces & account](../../../../docs/ADR018/identity-workspaces-account.md) organizations; [ADR115](../../../../docs/ADR115-organizations.md).
- **Expected outcome:** an Owner cannot remove a member or change an Owner by accident, and sees invites and their expiry as on Render.
- **Why now:** removal from an organization takes the member out of every workspace in it, and today one click on a plain dialog does that.
- **Coordination:** w10/m1105 t002 returns expired organization invites for the Invite expiry column; [w34-routine/269](../../../w34-routine/blocked/269.md) edits `RemoveFromOrganization` gates.
- **Render parity task:** included (t005): the dashboard changes; the API does not.

# w10 · m1105 — Invite several people at once with Render's per-email results, and an expired invite never blocks a new one

**Worker:** worker10 **Goal:** an Admin invites one or several emails in one action and learns per email what happened, in Render's words; an invite that lapsed stays listed as Expired, and inviting that email again replaces it, for workspace and organization invites alike. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | An expired, unaccepted invite no longer holds its workspace or organization slot: a new invite replaces it in one transaction | 45m | — |
| [t002](t002.md) | Invite lists return expired invites with their expiry, and Resend and Cancel act on them | 45m | t001 |
| [t003](t003.md) | One invite request takes several emails and answers per email, with the seat check counting all of them, on REST, GraphQL and MCP | 2h15m | t001 |
| [t004](t004.md) | The invite dialogs take several emails and show Render's results and sentences | 1h30m | t003 |
| [t005](t005.md) | Walk on dev-10: re-invite after expiry, and three emails with one member | 45m | t002, t004 |
| [t006](t006.md) | Render parity | 30m | t005 |
| [t007](t007.md) | Simplify | 20m | t006 |
| [t008](t008.md) | Test coverage | 40m | t006 |
| [t009](t009.md) | Closeout | 10m | t007, t008 |

Total: **9 tasks, ~7h40m**.

## Definition of done

1. Inviting an email whose earlier invite expired succeeds on REST, GraphQL and MCP and replaces the expired row; the same holds for an organization invite (real-Postgres tests).
2. Workspace and organization invite lists include expired invites with `expiresAt`; Resend and Cancel act on them; seat usage ignores them.
3. One request with three emails, one of them a member, sends two invites and reports the third on all three surfaces; a request beyond the seat limit sends none.
4. The dashboard's invite dialogs take several emails and show Render's sentences; walked on dev-10; `go test ./...` and `yarn lint && yarn test` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w10` (2026-12-13), item 2 of the *Team members & invitations* aspect; re-verified 2026-12-14 against `bc2ee65113`, which also found the same expired-slot bug in organization invites, then filed by `/pm` to w10.
- **Render:** `inviteUsersToTeam(teamId, emails, role)` with per-email `errors`, the sentences above, and expired invites listed as "Expired" (dashboard bundle `WorkspaceSettings-CWKEvxNl.js`, read 2026-12-13).
- **Verified in code (`bc2ee65113`):** the partial unique indexes (`migrations/0004_tenant_invites.up.sql:40-41`, `0293_organizations.up.sql:47`) exclude only accepted rows, `CreateInvite` is a plain INSERT, and the lists hide expired rows, so a lapsed invite blocks re-inviting with 400 "invite: conflict" while the Admin cannot see it. Every invite surface takes one email.
- **Goal linkage:** [ADR008 Render parity first](../../../docs/ADR008-vision.md#render-parity-first); [ADR018 identity, workspaces & account](../../../docs/ADR018/identity-workspaces-account.md) *Workspace members & roles*; [ADR024](../../../docs/ADR024-members.md).
- **Expected outcome:** an Admin re-invites anyone whose invite lapsed, and onboards a team in one action.
- **Why now:** the expired-invite conflict blocks Admins today, and the recovery bex documents (Resend) needs an id no list returns.
- **Coordination:** w10/m1107 t002 and w10/m1108 show the expired invites t002 returns. [w34-routine/264](../../w34-routine/264.md) edits invite revoke in `members/service.go`.
- **Render parity task:** included (t006): REST, GraphQL, MCP and the dashboard change.

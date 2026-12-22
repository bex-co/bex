# w10 · m1104 — An invite joins only the invited email, after the invitee clicks Join, as on Render

**Worker:** worker10 **Goal:** an invited person joins a workspace or an organization only by clicking Join workspace (or Join organization) in Render's invite dialog while signed in as the invited email; signing in no longer redeems invites, and an invite link opened by another account is refused with Render's sentence. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | ADR024, the ADR018 members row and a Render capture say an invite needs the invitee's click and the invited email — **DONE** | 30m | — |
| [t002](done/t002.md) | Signing in redeems no invite, and a signed-in person reads and accepts the invites addressed to their verified email — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | Accepting an invite addressed to another email is refused with Render's sentence on REST, GraphQL and MCP — **DONE** | 1h | t001 |
| [t004](done/t004.md) | The dashboard shows Render's invite dialog on sign-in and from the emailed link: Join, Dismiss invite, Switch accounts, the expired dialog — **DONE** | 1h45m | t002, t003 |
| [t005](done/t005.md) | Everything that relied on sign-in redemption joins by the click: signup from an invite, tests, QA scripts and the mobile handoff note — **DONE** | 45m | t004 |
| [t006](done/t006.md) | Walk on dev-10 with two identities: Join joins, another account is refused, Dismiss hides, organization invites too — **DONE** | 45m | t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 30m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 20m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 40m | t007 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t008, t009 |

Total: **10 tasks, ~7h55m**.

## Definition of done

1. On dev-10, signing in as an invited email creates no membership; Render's dialog ("`<inviter>` invited you to `<workspace>`", Join workspace, Dismiss invite, Switch accounts) shows, and Join makes the membership. An organization invite behaves the same with Join organization.
2. Accepting an invite signed in as another email returns one stable code with "This invite was sent to a different email address. Please switch accounts to accept the invite." on REST `POST /v1/invites/accept`, GraphQL `acceptWorkspaceInvite` and MCP `accept_workspace_invite`, and on the organization verbs, and writes no membership (tests).
3. Dismiss invite hides the invite in that browser only; it stays pending in the Admin's list, as on Render.
4. ADR024, the ADR018 rows and `docs/render-artifacts/team-invite-dialog-2026-12-13.md` describe this; `go test ./...` in `lego/backend` and `yarn lint && yarn test` in `dashboard/` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w10` (2026-12-13), item 1 of the *Team members & invitations* aspect; re-verified 2026-12-14 against `bc2ee65113` and Render's bundle, then filed by `/pm` to w10. The verification dropped a server-side decline: Render's Dismiss invite is client-side only.
- **Render:** the dashboard bundle (`index-C1TLYQNg.js`, read 2026-12-13) loads `user.teamInvites`, accepts with `acceptTeamInvite(code)` and `acceptOrgInvite`, and refuses another email ("This invite was sent to a different email address. Please switch accounts to accept the invite.").
- **Verified in code (`bc2ee65113`):** `lego/backend/internal/tenancy/tenancy.go:264-269` redeems every invite addressed to the email on a session cache miss (workspace and organization, `:393-394`); `lego/backend/internal/members/service.go:922-931` accepts a token from any signed-in account by design; `docs/ADR024-members.md:91` keeps both; ADR018 records no sign-off.
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR018 identity, workspaces & account](../../../../docs/ADR018/identity-workspaces-account.md) *Workspace members & roles*; [ADR024](../../../../docs/ADR024-members.md).
- **Expected outcome:** joining is the invitee's own choice and bound to the address invited; a forwarded or leaked link no longer lets another account join.
- **Why now:** the divergence stands only because an earlier design chose it, which the parity rule forbids; signup is open, so invites reach people outside the team.
- **Coordination:** [w34-routine/223](../../../w34-routine/done/223.md) (join gates) and [w34-routine/264](../../../w34-routine/blocked/264.md) (invite revoke gates) edit `members/service.go`; rebase rather than duplicate. w11/m8 (blocked) owns mobile invite acceptance.
- **Render parity task:** included (t007): REST, GraphQL, MCP and the dashboard change.

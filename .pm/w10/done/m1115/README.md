# w10 · m1115 — The emailed invite link opens Render's invite dialog over the dashboard, not a separate page

**Worker:** worker10 **Goal:** a signed-in invitee who opens an emailed workspace or organization invite link lands on the dashboard home with Render's invite, joined or expired dialog as a modal over it; an unknown or used link opens nothing; the workspace dialog names an inviter who has a name as Render does; and an organization invite to an existing member is dismissed, as on Render. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | ADR024 § Invitation journey and the Render capture say the link opens the dialog over the dashboard home — **DONE** | 30m | — |
| [t002](done/t002.md) | The invite previews and the caller's pending workspace invites carry the inviter's name, and a used link reads as used, on REST, GraphQL and MCP — **DONE** | 1h | t001 |
| [t003](done/t003.md) | A signed-in invite link opens Render's dialog over the dashboard home, and an unknown or used one opens nothing — **DONE** | 1h30m | t002 |
| [t004](done/t004.md) | The workspace dialog names the inviter by name, and an organization invite to an existing member is dismissed on Join — **DONE** | 45m | t002, t003 |
| [t005](done/t005.md) | Walk on dev-10: link dialog over the home, unknown and used links, a named inviter, an org member, the signed-out handoff — **DONE** | 45m | t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 40m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

Total: **9 tasks, ~6h10m**.

## Definition of done

1. On dev-10, a signed-in invitee who opens an emailed workspace or organization link sees the dashboard home with Render's invite dialog as a modal over it, not the `/invite` card. Join shows Render's joined dialog over the home, a lapsed invite shows the expired dialog, and Dismiss invite or the dialog's ✕ stores the dismissal and leaves the person on `/`.
2. An unknown, malformed, revoked or already-used link opens no dialog: the dashboard home shows as usual.
3. The workspace dialog, from the link and from the pending invites alike, reads "`<name>` invited you to `<workspace>`" with "`<name> (<email>)`" in its body when the inviter has a Kratos name, and the email alone otherwise. The invite preview and the caller's pending workspace invites carry `inviterName` on REST, GraphQL and MCP.
4. Join on an organization invite whose invitee is already in the organization dismisses the invite and closes the dialog, as Render's "cannot invite user that is already part of the organization" does. A workspace invite to an existing member still ends in Render's joined dialog.
5. Signed out, the link still offers sign-up and sign-in with the token kept in tab storage and never in an auth URL; after authentication (and verification) the dialog opens over the home, ahead of the payment wall.
6. ADR024 § Invitation journey and `docs/render-artifacts/team-invite-dialog-2026-12-13.md` describe this; tests cover each case above; `go test ./...` in `lego/backend` and `yarn lint && yarn test` in `dashboard/` pass.

## Source + Goal linkage

- **Source:** promoted from inbox note [w10/070](../070.md), the drift [w10/m1104](../m1104/README.md) t007 filed, 2026-12-14.
- **Render** ([render-artifacts/team-invite-dialog-2026-12-13.md](../../../../docs/render-artifacts/team-invite-dialog-2026-12-13.md)): `/team-invite/<code>` and `/org-invite/<code>` load the dashboard and show the invite dialog, or the expired one, as a modal over it; an unknown code opens nothing; the title names the inviter by name when they have one, with "`<name> (<email>)`" in the body; Dismiss invite on a link also navigates to `/`; an `acceptOrgInvite` error "cannot invite user that is already part of the organization" dismisses the invite and closes the dialog, while the team error "already part of the team" is treated as joined.
- **Verified in code at promotion** (`main` at `d9c280ee8a`, 2026-12-14):
  - **A separate page.** The root `beforeLoad` (`dashboard/src/routes/__root.tsx`) and the hydration hook (`dashboard/src/router.tsx`) send a verified session with a pending link to `/invite` (`pendingInvitationDestination`, `dashboard/src/features/invites/redirect-pending-invitation.ts`), and so does the verification page (`dashboard/src/features/auth/pages/verification-page/index.tsx:107`). `/invite` (`dashboard/src/routes/invite.tsx`) renders `InviteFallbackPage` (`dashboard/src/features/invites/invite-fallback-page.tsx`) inside `InvitationFrame`, a centered card with no dashboard chrome.
  - **Unknown or used links explain themselves.** `InviteFallbackPage` shows `invites.invalid` / `invites.storageUnavailable` when no token was captured, and `InviteDecision` shows `invites.unavailableTitle` with the error when the preview fails.
  - **A used link still reads as joined.** `PreviewInvite` (`lego/backend/internal/members/service.go`) and `PreviewOrganizationInvite` (`lego/backend/internal/members/organizations.go`) skip the accepted and expired checks when the caller is a member and answer `alreadyMember: true`, so a used link opens the joined dialog (`use-invite-redemption.ts`, `use-organization-invite-redemption.ts`: `joined = committed || details?.alreadyMember`).
  - **The inviter by email only.** `InviteDialogTitleText` and `InviteDialogBodyText` (`dashboard/src/features/invites/invite-dialog-content.tsx`) read `inviterEmail`. `members.IdentityAttrs` (`lego/backend/internal/members/service.go`) has no `Name`, and the composition root's `memberAttrs` (`lego/backend/internal/api/server.go`) drops the `Name` that `workspaces.IdentityAttrs` already reads from the Kratos trait (`lego/backend/internal/workspaces/kratos.go`, `attrs`).
  - **An org member sees the joined dialog.** `useOrganizationInviteRedemption` treats `alreadyMember` as joined, and `PendingInviteDialog` (`dashboard/src/features/invites/pending-invite-dialog.tsx`) turns `INVITE_ALREADY_ACCEPTED` into the joined dialog for both kinds.
  - **The link shape.** The emails link to `/invite#invite=<token>` (`lego/backend/internal/members/email.go:74`) and `/invite#org-invite=<token>` (`organizations.go:412`); the fragment keeps the token out of the first HTTP request and `stashInviteTokenFromURL` (`dashboard/src/common/lib/invite-token.ts`) scrubs it before any navigation.
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR024 § Invitation journey](../../../../docs/ADR024-members.md#invitation-journey-for-new-and-existing-accounts-2026-09-06); [ADR075 § Invitation precedence](../../../../docs/ADR075-user-onboarding.md#invitation-precedence-2026-09-06); the [ADR018 identity, workspaces & account](../../../../docs/ADR018/identity-workspaces-account.md) members row.
- **Expected outcome:** the emailed link behaves as Render's: the invitee meets the dialog over their dashboard, a dead link is silent, and the dialog says who invited them by name.
- **Why now:** w10/m1104 put Render's dialog content on the `/invite` card; the card itself is the remaining divergence ADR024's 2026-09-06 decision chose, which the parity rule says to amend rather than keep.
- **Render parity task:** included (t006): the preview and pending-invite reads change on REST, GraphQL and MCP, and the dashboard's invite journey changes.
- **Out of scope:** the link's URL shape (`/invite#invite=` against Render's `/team-invite/<code>`): it is not in w10/070's done-when, and t006 files it if the parity check finds it customer-visible. The mobile app's invite screen (w11/m8, blocked). Server-side decline (Render has none).

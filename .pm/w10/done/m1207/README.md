# w10 · m1207 — A signed-out invite link lands on sign-up that reads "Sign up to join `<workspace>`", as Render's does

**Worker:** worker10 **Goal:** a signed-out invitee who opens an emailed workspace or organization invite link lands on the sign-up page, which names what they were invited to ("Sign up to join **`<name>`**." with Render's recommendation sentence), and the sign-in page reads "Sign in to join **`<name>`**."; the token still never enters an auth URL, and after sign-up and verification the invite dialog opens over the dashboard home as w10/m1115 made it. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | ADR024 § Invitation journey and ADR018's members row say a signed-out link lands on sign-up naming the workspace, and what an anonymous preview answers — **DONE** | 30m | — |
| [t002](done/t002.md) | The workspace and organization invite previews answer a signed-out caller the name and the inviter, and MCP's previews answer the same fields — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | A signed-out invite link lands on sign-up reading "Sign up to join `<workspace>`", and sign-in reads "Sign in to join `<workspace>`" — **DONE** | 1h15m | t002 |
| [t004](done/t004.md) | Walk on dev-10: signed-out workspace and organization links, both sentences, verification back to the dialog, a dead link — **DONE** | 45m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 40m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

Total: **8 tasks, ~5h40m**.

## Definition of done

1. On dev-10, a signed-out visitor who opens an emailed workspace invite link lands on the sign-up page (no `/invite` card in between), which reads "Sign up to join **`<workspace>`**." and "We recommend using the email address you received your invitation with."; an organization link reads the organization's name the same way.
2. The sign-in page reached from that sign-up page (or with a pending invite in the tab) reads "Sign in to join **`<name>`**.".
3. An unknown, malformed, revoked, used or lapsed link shows the ordinary sign-up page with none of those sentences, and the anonymous preview tells such a link from a live one by the same codes the signed-in preview answers.
4. The token stays in tab-scoped storage and never appears in an auth URL, a query string or a log line; the anonymous preview takes it in the request body and is rate limited per client address.
5. After sign-up and verification (or sign-in), the invite dialog opens over the dashboard home as before (w10/m1115).
6. Tests cover the anonymous preview's fields on REST and GraphQL, the same fields on MCP's signed-in previews, the refusals, and the two pages' sentences in every locale; ADR024 § Invitation journey and ADR018's members row describe it; `go test ./...` in `lego/backend` and `yarn lint && yarn test` in `dashboard/` pass.

## Source + Goal linkage

- **Source:** promoted from inbox note [w10/076](../076.md), the drift w10/m1115's Render parity check (t006) filed, 2026-12-14.
- **Render** (entry `index-CyDLP_q0.js`, read 2026-12-14; [capture](../../../../docs/render-artifacts/team-invite-dialog-2026-12-13.md) § How an invite reaches the dialog, "Signed out"): the root route sends a signed-out visitor at `/team-invite/<code>` or `/org-invite/<code>` to `/register` (any other path to `/login`) with the link as `next`. The sign-up page loads `teamInvite(code)` (`orgInvite(code)`) without a session and, when it answers, reads "Sign up to join **`<name>`**." and "We recommend using the email address you received your invitation with."; the sign-in page reads "Sign in to join **`<name>`**.". After sign-up, a `next` that starts with an invite path goes straight back to the link. `teamInvite(code)` answers `id inviteCode teamId teamName teamEmail invitedBy invitedByEmail teamAvatarDownload { url }`, `orgInvite(code)` `id inviteCode orgId orgName`.
- **Verified in code at promotion** (`main` at `08448ebddd`, 2026-12-20):
  - **The card names nothing.** `InviteFallbackPage` (`dashboard/src/features/invites/invite-fallback-page.tsx:21`) shows a signed-out visitor a card titled "Workspace invitation" (`invites.title` / `invites.orgTitle`) with Sign up, Sign in and Not now, each with `next=/invite`, and no workspace or organization name.
  - **The previews refuse a caller without a session.** `PreviewInvite` (`lego/backend/internal/members/service.go:983`) and `PreviewOrganizationInvite` (`lego/backend/internal/members/organizations.go:440`) call `AuthorizeMintClass` and `Authorize(RelCanView)` and refuse without `core.IdentityFrom`. REST `POST /v1/invites/preview` (`lego/backend/internal/members/rest.go:31`, workspace only; there is no organization REST preview), `POST /graphql` and `/mcp` all mount behind the auth gate (`lego/backend/internal/api/server.go`, `composedMuxes`), which admits a credential-less request only for `GET /v1/git/callback` (`lego/backend/internal/api/auth.go:381`). The routes outside the gate (avatars, deploy hooks, the sandbox connect redeem) show the pattern: a bearer in the request, behind a client-address limiter.
  - **The auth pages know nothing of an invite.** The sign-up page (`dashboard/src/features/auth/pages/register-page/index.tsx:27`) and the sign-in page (`dashboard/src/features/auth/pages/login-page/index.tsx:52`) read fixed `auth.registerTitle` / `auth.registerSubtitle` and `auth.loginTitle` / `auth.loginSubtitle`. The dashboard previews an invite through GraphQL (`workspaceInvitePreview` in `dashboard/src/features/team/api/team.graphql`, `organizationInvitePreview` in `dashboard/src/features/organizations/api/organizations.graphql`).
  - **The return trip already works.** The token lives in tab `sessionStorage` (`dashboard/src/common/lib/invite-token.ts`), `next=/invite` survives the verification hop (`dashboard/src/features/auth/lib/auth-next.ts`), and a verified session with a pending token goes to `/`, where the dialog opens (`dashboard/src/features/invites/redirect-pending-invitation.ts`; ADR024 § Invitation journey).
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR024 § Invitation journey](../../../../docs/ADR024-members.md#invitation-journey-for-new-and-existing-accounts-2026-09-06); the [ADR018 identity, workspaces & account](../../../../docs/ADR018/identity-workspaces-account.md) members row.
- **Expected outcome:** the invitee who has no bex account yet sees, on the first page they meet, whose workspace they are joining and which email to use, as on Render, instead of an anonymous card.
- **Why now:** w10/m1104 and w10/m1115 made the signed-in half of the invite journey Render's; the signed-out card is the remaining customer-visible step of it with no ADR018 sign-off.
- **Open question for the work, not a gate:** which fields an anonymous preview answers. Render's answers the team's name and the inviter (`teamName`, `invitedBy`, `invitedByEmail`). The token is a 128-bit bearer, so naming the workspace to whoever holds it is what Render does; t001 records the choice, and it goes in the result's `decisions:`.
- **Render parity task:** included (t005): the invite previews change on REST, GraphQL and MCP, and the dashboard's sign-up and sign-in pages change.
- **Out of scope:** the link's URL shape (`/team-invite/<code>`, [w10/079](../../079.md)); Join for an existing member ([w10/077](../../blocked/077.md)); the order of organization and workspace dialogs ([w10/078](../../078.md)); Render's sign-up survey; the mobile app's invite screen.

# Render's team and organization invite dialogs, 2026-12-13

Read from Render's public dashboard bundle for w10/m1104: first on 2026-12-13 (entry `index-C1TLYQNg.js`), again on 2026-12-14 (entry `index-CyDLP_q0.js`, with the storage keys in its `localStorage-DP7UKzqV.js` chunk). Nothing changed between the two reads. w10/m1115 read the same entry again on 2026-12-14 for the signed-out route, the code's answers and the inviter's name, with the queries in its `user-BDCb-jwC.js` chunk. Chunk names change with each Render release, so search a later bundle for the quoted strings. No sign-in is needed, and nothing below comes from an account. render.com/docs/team-members says only that an Admin invites a member by email and role ("click _+ Invite members_. Provide the member's email address and select a role"); the dialogs below are what the invitee meets.

## How an invite reaches the dialog

- **From the emailed link.** The link opens the dashboard at `/team-invite/<code>` (organizations: `/org-invite/<code>`). The dialog loads `teamInvite(code)` (`orgInvite(code)`):
  - a valid invite opens the invite dialog;
  - an expired one opens the expired dialog;
  - an unknown one opens nothing.
- **What the code answers.** `teamInvite(code)` is a union. The dialog selects `... on TeamInvite { id inviteCode teamId teamName teamEmail invitedBy invitedByEmail teamAvatarDownload { url } }` (`orgInvite(code)`: `... on OrgInvite { id inviteCode orgId orgName }`), in the `user-*.js` chunk. The client opens the invite dialog when the answer has a `teamId` (`orgId`), the expired dialog when it is the union's other member, and nothing when it is null (`loadTeamInvite` in the entry). The bundle does not show which of these the server answers for a code that was already accepted.
- **An unknown code falls back to the pending invites.** When `teamInvite(code)` answers null and the signed-in user has an email, the same load reads `user.teamInvites` and opens the first one this browser has not dismissed, exactly as without a link.
- **Without a link, after sign-in.** When the URL carries no code and the signed-in user has an email, the dialog reads `user.teamInvites` (`user.orgInvites`) and opens the first invite whose id this browser has not dismissed.
- **Signed out.** The root route sends a signed-out visitor at `/team-invite/<code>` or `/org-invite/<code>` to `/register`, and any other path to `/login`, with the link as `next`. The sign-up page reads the code from the path or `next`, loads the invite, and when it answers reads "Sign up to join **`<name>`**." with "We recommend using the email address you received your invitation with." (the sign-in page: "Sign in to join **`<name>`**."). After sign-up, a `next` that starts with `/team-invite/` or `/org-invite/` goes straight back to the link, skipping the sign-up survey, and the dialog opens there.
- **Org invites first.** The root's modal picker shows the login-method and required-2FA messages first, then an organization invite, then a team invite (see One invite per page load, per kind).
- **Nothing joins without the click.** Only the dialog's **Join workspace** (**Join organization**) button calls `acceptTeamInvite(code)` (`acceptOrgInvite(code)`). Loading or signing in calls neither.

## The invite dialog (verbatim)

Workspace (team) invite:

- Title, under the workspace's avatar: "**`<inviter>`** invited you to **`<workspace>`**". `<inviter>` is the inviter's name, or their email when they have none (`e.invitedBy&&e.invitedBy!==""?e.invitedBy:e.invitedByEmail`).
- Body: "Join **`<workspace>`** to build and deploy apps with **`<inviter name> (<inviter email>)`** and other team members." The parenthesised form is used when the inviter has a name (`` `${e.invitedBy} (${e.invitedByEmail})` ``); otherwise it is the email alone.
- The signed-in account (avatar, email, name), then "Need to join with a different account?" and a **Switch accounts** link.
- Footer: **Dismiss invite** (secondary), **Join workspace** (primary).

Organization invite:

- Title: "You've been invited to join **`<organization>`**".
- Body: "Join **`<organization>`** to build and deploy apps with your other organization members."
- The same account row and **Switch accounts** link.
- Footer: **Dismiss invite**, **Join organization**.

## Join's outcomes (verbatim)

- **Success.** The joined dialog opens: "You’re officially part of **`<name>`**!", with **Close** and **Go to workspace** (**Go to organization**).
- **Another email.** An `acceptTeamInvite` or `acceptOrgInvite` error containing "different email address" shows: "This invite was sent to a different email address. Please switch accounts to accept the invite."
- **Already a member.** The team error "cannot invite user that is already part of the team" is treated as joined. For an organization, "cannot invite user that is already part of the organization" dismisses the invite and closes the dialog.
- **Any other failure.** "We’re sorry. We weren’t able to add you to this team. Try again?" (organizations: "…add you to this organization. Try again?").

## The expired dialog (verbatim)

A warning icon, "This invitation is no longer valid", "If you’re still expecting an invitation, contact your administrator for a new one.", and **Close**.

## Dismiss invite, closing, Switch accounts

- **Dismiss invite** stores `render-team-invite-dismissed-<invite id>` (organizations: `render-org-invite-dismissed-<invite id>`) as `"1"` in `localStorage` and closes the dialog. If the address is an invite link, it also navigates to `/`. There is no decline mutation, so the invite stays pending for the workspace's admins.
- **Closing the dialog** (its ✕) does the same as Dismiss invite.
- **Close** on the joined or the expired dialog also navigates to `/` when the address is an invite link (`clearTeamInviteURL`, `clearOrgInviteURL`); Go to workspace (organization) opens it instead.
- **Switch accounts** signs out and navigates to the invite's link, so the next sign-in returns to it.
- **Signing out** clears `localStorage` except a fixed list of kept keys (`clear()` in the storage chunk). The `-dismissed-<id>` keys are not on that list, so a sign-out forgets every dismissal.
- **One invite per page load, per kind.** Each kind's state machine (team, org) ends in `modalClosed` after any outcome, so the next pending invite of that kind is offered on the next load. The two run side by side and the root shows the org dialog first (read 2026-12-14 for w10/m1115: `willRender` is true while a machine shows a dialog), so one load can offer an org invite and then a team invite, and an org invite pending for the user opens before a team link's.

## Inviting: several emails, answered per address (read 2026-12-14, for w10/m1105)

From the same entry `index-CyDLP_q0.js`: the workspace dialog lives in the `WorkspaceSettings-*.js` chunk, the organization dialog in `Members-*.js`, and both mutations in `user-*.js`.

- **The mutations.** `inviteUsersToTeam(emails: [String!]!, role: UserRole, teamId: String!) { success errors { email error } }` and `inviteUsersToOrg(emails: [String!]!, orgId: String!) { success errors { email error } }`. `success` is a list: the dialog tests `success.length > 0`.
- **The workspace dialog.** Title "Invite team members". "Pending invites expire in 7 days." Emails are chips in one input (placeholder "sara@example.com, tom@example.com, …"), each validated as an email, beside a Role select ("Learn more about member roles."). Footer **Cancel**, **Send invite**. On a plan with limited seats: "`<n>` seats remaining. Upgrade to add more team members.", and when the seats used plus the emails entered pass the limit, "Workspace’s seat limit exceeded. Please upgrade or omit an email address." with **Send invite** disabled.
- **The organization dialog.** Title "Invite team members to `<organization>`", the same line, chip input and footer; no role.
- **Reading the answer.** Errors whose `error` is "cannot invite user that is already invited to the team" (organizations: "…to the organization") are ignored. If any other error is left and `success` is not empty, the dialog stays open with "An error occurred." / "Invites couldn’t be sent to: `<every error's email, comma-separated>`". If `success` is empty, each error is matched: "max team users reached" → "Workspace’s seat limit exceeded. Please upgrade or omit an email address."; "cannot invite user that is already part of the team" → "These user(s) are already part of the workspace."; "cannot invite to a team that needs payment info" → "Please add payment info for this team before inviting members."; organizations: "…already part of the organization" → "These user(s) are already members of your organization.", "…already invited to the organization" → "These user(s) are already invited to your organization."; anything else → "We’re sorry. We weren’t able to send these invitation(s). Try again?". Otherwise the toast "Your invites are on the way!" and the dialog closes.
- **Validation sentences.** "Please enter an email address" (no email), "Please enter a valid email address" (an invalid chip).

## A team that needs payment info (read 2026-12-14, for w10/071)

From the same entry `index-CyDLP_q0.js`. Its import map sends the `WorkspaceSettings-CWKEvxNl.js` the entry names to `WorkspaceSettings-C_-4G9AJ.js`, and `git-CJzHfYPX.js` to `git-C-AmMgyr.js`.

- **The refusal.** The server decides the refusal; the bundle only reads it. The workspace dialog's error list (`WorkspaceSettings-*.js`) matches `/cannot invite to a team that needs payment info/i`, from a per-address `error` or from a thrown GraphQL error, as `InviteUserToTeamError`. It shows "Please add payment info for this team before inviting members." under the email field, where the seat-limit sentence also goes. The organization dialog has no such entry.
- **The states.** A team's `owner.billingStatus` is one of `ACTIVE`, `FREE`, `PAYMENT_METHOD_REMOVED`, `PAYMENT_METHOD_REQUIRED`, `SUSPENDED` and `UNKNOWN` (the enum in `git-*.js`). Everywhere else the dashboard treats every status but `ACTIVE` as "billing not active": a plan with `needsPaymentInfo` cannot be picked, and the Change plan link is disabled. `SUSPENDED` is the team held for unpaid invoices: its banner lists them. The bundle does not show which statuses the server refuses invites for. `FREE` is a Hobby team, which cannot add members anyway ("You can't add team members to a Hobby workspace", render.com/docs/team-members). That leaves `PAYMENT_METHOD_REQUIRED`, `PAYMENT_METHOD_REMOVED` and `SUSPENDED`.
- **bex's matching states.**
  - `PAYMENT_METHOD_REQUIRED` matches a workspace on a paid plan (anything but Hobby) whose payment gate refuses: no payment method bound, and neither comped nor excluded. It answers `PAYMENT_REQUIRED` (402).
  - `SUSPENDED` matches billing enforcement holding the workspace (`enforcing`, `enforced` or `recovering`). It answers `BILLING_ENFORCED` (409).
  - `PAYMENT_METHOD_REMOVED` has no bex state. A card removed in the Stripe portal leaves the bound marker set ([ADR046 § 7](../ADR046-payment-onboarding-and-paid-gating.md#7-card-lifecycle-drift-is-dunnings-job)), so bex cannot see it.

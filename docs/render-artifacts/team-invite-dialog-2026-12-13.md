# Render's team and organization invite dialogs, 2026-12-13

Read from Render's public dashboard bundle for w10/m1104: first on 2026-12-13 (entry `index-C1TLYQNg.js`), again on 2026-12-14 (entry `index-CyDLP_q0.js`, with the storage keys in its `localStorage-DP7UKzqV.js` chunk). Nothing changed between the two reads. Chunk names change with each Render release, so search a later bundle for the quoted strings. No sign-in is needed, and nothing below comes from an account. render.com/docs/team-members says only that an Admin invites a member by email and role ("click _+ Invite members_. Provide the member's email address and select a role"); the dialogs below are what the invitee meets.

## How an invite reaches the dialog

- **From the emailed link.** The link opens the dashboard at `/team-invite/<code>` (organizations: `/org-invite/<code>`). The dialog loads `teamInvite(code)` (`orgInvite(code)`):
  - a valid invite opens the invite dialog;
  - an expired one opens the expired dialog;
  - an unknown one opens nothing.
- **Without a link, after sign-in.** When the URL carries no code and the signed-in user has an email, the dialog reads `user.teamInvites` (`user.orgInvites`) and opens the first invite whose id this browser has not dismissed.
- **Nothing joins without the click.** Only the dialog's **Join workspace** (**Join organization**) button calls `acceptTeamInvite(code)` (`acceptOrgInvite(code)`). Loading or signing in calls neither.

## The invite dialog (verbatim)

Workspace (team) invite:

- Title, under the workspace's avatar: "**`<inviter>`** invited you to **`<workspace>`**". `<inviter>` is the inviter's name, or their email when they have none.
- Body: "Join **`<workspace>`** to build and deploy apps with **`<inviter name> (<inviter email>)`** and other team members." The parenthesised form is used when the inviter has a name; otherwise it is the email alone.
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
- **Switch accounts** signs out and navigates to the invite's link, so the next sign-in returns to it.
- **Signing out** clears `localStorage` except a fixed list of kept keys (`clear()` in the storage chunk). The `-dismissed-<id>` keys are not on that list, so a sign-out forgets every dismissal.
- **One invite per page load.** The dialog's state machine ends in `modalClosed` after any outcome, so the next pending invite is offered on the next load.

# w1 · m755 — Turning on a login requirement checks the admin first and confirms it in Render's words

**Worker:** worker1 **Goal:** an admin who turns on Workspace Settings' 2FA or Google login requirement meets Render's flow. If they do not meet the requirement themselves, Render's precondition dialog opens instead of the confirmation. Otherwise Render's confirmation opens, with its title, description, count heading, reminder line and "Confirm and enforce", and it stays open while the setting is written. bex's list of the API keys and SSH keys that would stop working stays in it. **Status:** done (2026-12-03: every task done; t004's production step held at pin `818bc30a9576`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | GraphQL: the admin's own answer, as Render's `user.otpEnabled` and `session.hasGoogleLogin` — **DONE** | 1h15m | — |
| [t002](done/t002.md) | Dashboard: the switch opens Render's precondition dialog when the admin does not meet the requirement — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Dashboard: the confirmation in Render's words, open until the setting is written — **DONE** | 1h15m | — |
| [t004](done/t004.md) | Verify in a real browser: locally with the requirement turned on, and on production only up to Close or Cancel — **DONE** | 1h | t002, t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 45m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

Total: **8 tasks, about 6h10m**.

## Definition of done

1. GraphQL answers `user { otpEnabled }` and `session { hasGoogleLogin }` for the caller. Each answer comes from the same lock-out guard the setters run, so it cannot disagree with their 409. Backend tests cover an enrolled and an unenrolled human, a Google and a password sign-in, an API key (refused, as `user` is), and a deployment that cannot check (an error, never `false`).
2. On Workspace Settings, turning either switch on when the admin does not meet the requirement opens Render's precondition dialog and no confirmation:
   - 2FA: "You do not have two-factor authentication enabled", "You cannot enforce two-factor authentication for your team until you've enabled it for yourself.", Close, "Go to settings".
   - Google: "You haven't signed in with Google", "You cannot enforce single sign-on for your team until you've signed in with Google.", Close, "Sign in with Google".

   A `WORKSPACE_2FA_ADMIN_NOT_ENROLLED` or `WORKSPACE_GOOGLE_LOGIN_ADMIN_NOT_SIGNED_IN` refusal from Confirm opens the same dialog. The card no longer shows its inline lock-out alert.

3. When the admin meets it, the confirmation reads as Render's in both requirements: its title, its description (the "**lose access**" form, or the "going forward" form when nobody loses access), the count heading "N members will be losing access to this workspace", the 2FA reminder line, and Cancel and "Confirm and enforce". It stays open, with the button pending, until the setting is written. A failure shows in the dialog, in Render's apology for 2FA or for Google. bex's members, API key and SSH key list stays.
4. Every string is in all eight locales. Component tests cover each dialog in both requirements. At 390 px, in all eight languages, both dialogs fit and the window cannot scroll sideways. The confirmation keeps its height while the list loads.
5. ADR018's 2FA and Google login rows, and ADR012 §9a–9d, describe the flow and no longer list the drift. The ledger rows for `user` and `session` in `docs/render-artifacts/dashboard-operations.md` name the two fields.
6. Production serves the commits. As the QA user in `bex-canary`, both switches open the precondition dialog, which is closed with Close. Afterwards neither requirement is on. The confirmation itself is walked locally (t004), because the QA user meets neither requirement and must not be changed to.

## What Render does

Read 2026-11-26 and again 2026-12-03 from Render's public dashboard bundle: the `WorkspaceSettings-*.js` chunk (the Security section) and the `user-*.js` chunk (the queries). Chunk hashes change with every deploy, so find the code by the strings below. The words are also in [render-artifacts/workspace-2fa-reminders.md § Turning it on](../../../../docs/render-artifacts/workspace-2fa-reminders.md#turning-it-on).

- **The admin's own state.** The Security section runs two reads with `fetchPolicy: network-only`, skipped until the user's email is known: `query user { user { ...userFields } }`, whose fragment carries `otpEnabled`, and `query session { session { hasGoogleLogin loginMethods } }`. The members list comes from the team's members' `user.otpEnabled` and `user.hasGoogleId`. The precondition reads the session (`hasGoogleLogin`), not `hasGoogleId`.
- **The switch.** 2FA: `enforced ? UNENFORCE_2FA : user.otpEnabled ? open the confirmation : open the precondition dialog`. Google: the same with `session.hasGoogleLogin`. A read that has not answered (`null`) opens the precondition dialog.
- **The precondition dialog** is a small dialog with centred, balanced text. It has a critical warning icon (`w-6 h-6`, centred), then an `h1` heading, a paragraph and a footer with Close (secondary) and a primary action:
  - 2FA: the heading "You do not have two-factor authentication enabled" and "You cannot enforce two-factor authentication for your team until you've enabled it for yourself.". The primary button is "Go to settings", which goes to `/u/settings#security` in the app (a meta-click opens it in a new tab).
  - Google: the heading "You haven't signed in with Google" and "You cannot enforce single sign-on for your team until you've signed in with Google.". The primary button is "Sign in with Google", which calls Render's `signOut()`.
- **The confirmation.**
  - Title: "Confirm two-factor authentication requirement across team", or for Google "Confirm single sign-on with Google requirement across team".
  - Description with members missing: "Members who do not have two-factor authentication enabled will **lose access** to the workspace and its resources.", or for Google "Members who have not signed in with Google will **lose access** …". With nobody missing: "Members will need to enable two-factor authentication to access this team and its resources going forward.", or "… to sign in with Google to access …".
  - With members missing, the content opens with a `type-heading-01` line: "N members will be losing access to this workspace", or "1 member will be losing access to this workspace". For 2FA only, a secondary line follows: "Reminders to enable 2FA will be sent to these members." or "A reminder to enable 2FA will be sent to this member.". Then comes the list (a small avatar and the email, scrolling past 12.5 rem).
  - On failure the dialog stays open and reads "We're sorry. We weren't able to enforce two-factor authentication for this team. Try again?", or for Google "… enforce single sign-on with Google for this team. Try again?".
  - Footer: Cancel (secondary) and "Confirm and enforce" (primary, disabled and spinning while the mutation runs). It closes when the mutation completes. Render shows no toast on enforcing.
- **Turning it off.** Render's switch turns it off at once. A failure is a toast: "We're sorry. We weren't able to remove enforced two-factor authentication for this team. Try again?", or for Google "Couldn't stop enforcing Google sign-in. Try again.". This is outside this milestone; t005 compares it.
- **Organizations.** Render's org Settings has "Enforce Login Method": a select with Edit and Save, and a `sign-in-needed` state read from `session.hasGoogleLogin`. It has no switch with a confirmation, so bex's org Security card (w7/m466) is not changed here. t005 compares it.

## bex today

Verified 2026-12-03 on main `7801d90b34`.

- **The switch** (`dashboard/src/features/workspaces/components/workspace-login-requirement-card.tsx:117`) opens `WorkspaceLoginRequirementConfirm` (`:173`) for every admin. The confirmation is the shared `ConfirmDialog`. Its title is "Require two-factor authentication in {workspace}?" or "Require Google login in {workspace}?", with bex's own description and the button "Require" (`workspaces.requireTwoFactorConfirmTitle` … `workspaces.requireConfirmAction`, `dashboard/src/features/workspaces/locales/en.ts:673-698`). The dialog closes on confirm.
- **The list** is `LoginRequirementImpactList` (`login-requirement-impact-list.tsx`), also used by the org Security card (`dashboard/src/features/organizations/components/organization-security-card.tsx`). Inside a fixed-height scrolling region it holds the members (a "Loses access" or "Keeps access" badge, their API keys and SSH keys) and the keys no member created. For 2FA it adds Render's reminder line (`membersNote`). Google adds one line under the region.
- **The lock-out** is the setters' 409: `WORKSPACE_2FA_ADMIN_NOT_ENROLLED` (`actorEnrolled`) and `WORKSPACE_GOOGLE_LOGIN_ADMIN_NOT_SIGNED_IN` (`actorSignedInWithGoogle`), in `lego/backend/internal/workspaces/service.go:1469-1509`. It is shown only after Require, as `LoginRequirementRefusalAlert` under the switch, in bex's words with a link to set up 2FA or a Sign in with Google button (`login-requirement-refusal-alert.tsx`). Nothing reads the admin's own state before the dialog opens: bex's `User` has `id`, `themeSetting`, `logThemeSetting` and `avatarDownload` (`lego/backend/internal/appearance/graphql.go:41-50`), and there is no `session` query.
- **A small centred dialog** of Render's shape already exists: `ReminderLimitDialog` in `login-requirement-compliance.tsx`.
- **ADR018** ([identity-workspaces-account.md](../../../../docs/ADR018/identity-workspaces-account.md)) lists the drift in the 2FA row: "the confirmation's title, description and button and the precondition dialog keep w7/m471's words (w1/m755)".

## Safety

Never turn a requirement on in a shared workspace: it can lock real members out. In `bex-canary`, or any workspace the run did not create, open the dialogs only as far as Close or Cancel, never press Confirm, and check afterwards that both requirements are still off. Turning one on is done only locally (a dev-N stack or the stub), and labelled so. Do not enroll 2FA on the QA user or link Google to it.

## Source + Goal linkage

- **Source:** [w1/158](../158.md), found by w1/m647 (2026-11-26). Promoted 2026-12-03 by `/loopx w1`: matching Render's order needs a read of the admin's own state from bex-api, on top of the two dialogs in eight locales.
- **Goal linkage:** Render parity, the top product principle ([ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first)). Workspace login requirements are ADR012 §9a–9d.
- **Expected outcome:** the turn-on flow reads as Render's from the switch to the toast. An admin without 2FA learns that before reading a confirmation they cannot complete, and the rest of the flow already matches Render (w1/m647).
- **Why now:** w1/m647 left this as the last drift in the 2FA row, and the Google row shares it.
- **Render parity task included:** the milestone adds GraphQL fields and changes the dashboard. Render has no REST or MCP form of either check (its pinned OpenAPI `owner.twoFactorAuthEnabled` is the user's own state on `type=user` owners only, ADR018). So t005 checks GraphQL and the dashboard.

## Unblock (2026-12-03, pin `818bc30a9576`)

- **Affected:** w1/m755 t004 (step 3, production) and t008.
- **Source:** verified evidence for the pin.
  - **The pin carries m755.** Production's newest pin, `chore(deploy): pin platform images to 818bc30a9576` (`d5e9a3e0f3`, 2026-12-03 19:46:37Z), carries `f6922e4382` (`git merge-base --is-ancestor f6922e4382 818bc30a9576` exits 0).
  - **Its `deploy.yml` run (47182854463) deployed it.** The `build` job ran 19:15:38–19:45:13Z and the `deploy` job 19:45:20–19:52:58Z, both successful. The nine `deploy.yml` runs since, up to `2e0630eb2d`, skipped their `build` and `deploy` jobs, and none was in flight.
  - **Production serves this pin's dashboard.** At 21:45Z the live sign-in page's 11 script and style files were byte for byte those of the pinned image (`bex-dashboard@sha256:7047522e…`, its 297 asset files read from its amd64 layers), 8 of them not in the previous pin's image (`sha256:51ff2a2d…`).
- **Next:** t004 step 3 as the QA user in `bex-canary`, only as far as the precondition dialog and **Close**, with each requirement read off before and after each dialog and after a reload, then the logout (401), every result tied to one pin. Then t008 if the definition of done holds.
- **Outcome (2026-12-03):** t004 step 3 held at pin `818bc30a9576` ([t004 § Result so far](done/t004.md#result-so-far-2026-12-03)). As the QA user, an admin of `bex-canary` with no 2FA and a password sign-in, the 2FA switch opened "You do not have two-factor authentication enabled" and the Google switch "You haven't signed in with Google", each in Render's words with Close and its action and no confirmation behind it. Each was closed with **Close**, nothing was written, both requirements read off before and after each dialog and after a reload, and the logout was confirmed (401). The definition of done holds, so t008 closed the milestone.

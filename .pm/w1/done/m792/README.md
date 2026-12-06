# w1 · m792 — Org Settings' Security section requires a login method and 2FA through Render's Edit and Save controls

**Worker:** worker1 **Goal:** an Org Owner sets the org's login requirements as on Render. "Enforce Login Method" offers Email and password and Sign in with Google, alone or together. "Enforce Two-Factor Authentication (2FA)" offers Do not enforce 2FA and Enforce 2FA for all users. Each sits behind Edit and Save, with Render's check of the Owner before saving, its dialogs, its toasts and its failure lines. bex-api serves Render's `allowedLoginMethods`, `is2FARequired`, `updateOrgAllowedLoginMethods`, `updateIs2FARequiredForOrg` and `enforcedLoginCheck`, and enforces a password requirement the way it enforces Google login. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | bex-api: an org's allowed login methods (`pwd`, `google`) replace its Google login flag, with the setter's guards and audit — **DONE** | 1h30m | — |
| [t002](done/t002.md) | bex-api: the login gate enforces the org's allowed methods on sign-ins, keys and background work — **DONE** | 2h | t001 |
| [t003](done/t003.md) | GraphQL: Render's `allowedLoginMethods`, `is2FARequired`, `updateOrgAllowedLoginMethods`, `updateIs2FARequiredForOrg` and `enforcedLoginCheck` — **DONE** | 1h30m | t001, t002 |
| [t004](done/t004.md) | Dashboard: Render's "Enforce Login Method" section, its three dialogs and its toasts — **DONE** | 2h30m | t003 |
| [t005](done/t005.md) | Dashboard: Render's "Enforce Two-Factor Authentication (2FA)" section, its two dialogs and its toasts — **DONE** | 1h15m | t003 |
| [t006](done/t006.md) | Dashboard: the Security section for a Member or Guest, a member the org's login methods refuse, and a workspace's card under an org login method — **DONE** | 1h15m | t002, t003 |
| [t007](done/t007.md) | Docs: ADR012 §9c, ADR018's org row, ADR115 D10, login-settings.md § Organizations and the ledger rows — **DONE** | 45m | t004, t005, t006 |
| [t008](done/t008.md) | Verify: every state locally in eight languages, and on production in `bex-canary`'s org only as far as Cancel — **DONE** | 1h30m | t007 |
| [t009](done/t009.md) | Render parity — **DONE** | 30m | t008 |
| [t010](done/t010.md) | Simplify — **DONE** | 15m | t009 |
| [t011](done/t011.md) | Test coverage — **DONE** | 45m | t009 |
| [t012](done/t012.md) | Closeout — **DONE** | 10m | t010, t011 |

Total: **12 tasks, about 13h55m**.

## Definition of done

1. bex-api keeps an org's allowed login methods as Render's set over `pwd` and `google`. An org that required Google login before reads `["google"]`, and every other org reads `[]`. `updateOrgAllowedLoginMethods(loginMethods, orgId)` behaves as follows:
   - Only an Owner can write it, and the org's plan must allow it.
   - An unknown method is refused, and so is `saml-sso` (`.pm/DO_NOT_DO.md`).
   - A write that changes nothing writes nothing.
   - A set the acting Owner's own sign-in is not in is refused. For `["google"]` that is `WORKSPACE_GOOGLE_LOGIN_ADMIN_NOT_SIGNED_IN`, as today.
   - Each change records `ChangeOrgAllowedLoginMethodsEvent` with the old and new sets.

   `updateIs2FARequiredForOrg(enable, orgId)` is `setOrganizationRequireTwoFactor` under Render's name. Every org member and Guest can read `Organization.allowedLoginMethods` and `is2FARequired`.

2. While the set is not empty, every org workspace and the org's own pages admit:
   - a person only through a sign-in in the set: `pwd` means a password sign-in, and `google` a Google sign-in with the Google account of their email;
   - an API key or SSH key only when it was created in such a sign-in (unstamped keys are exempt, as for Google today);
   - background work by the member's own credentials.

   `["google"]` refuses exactly as the Google requirement does today (`WORKSPACE_GOOGLE_LOGIN_REQUIRED`). Any set with `pwd` refuses with one bex code that names the allowed methods. Backend tests hold every kind of principal against each of the three non-empty sets.

3. `enforcedLoginCheck(organizationId, loginTypes)` answers Render's `usersToReauth`, `usersToDowngrade` (always empty: bex has no verified org domains) and `disabledApiTokens { id ownerEmail lastUsed }`, from the gate's own assessment. Only Owners can read it.
4. For an Owner, Org Settings → Security is Render's section: "Security", "Configure additional security measures for all members in this organization.", then "Enforce Login Method" and "Enforce Two-Factor Authentication (2FA)". Each has its description, a read-only control until Edit, and Cancel and Save (disabled until the value changes) while editing. Every state follows Render's ([What Render does](#what-render-does)):
   - the sign-in check before Google alone is saved;
   - the three login-method dialogs, with their type-to-confirm phrases;
   - the 2FA precondition and confirmation;
   - the toasts and the failure lines.

   Cancel and Close put the saved value back. No switch is left.

5. A Member or Guest reads the Security section without either control, as on Render. A member the org's set refuses sees a blocked page that names the allowed methods. A workspace in an org whose set is not empty says so on its own Google login card.
6. Every string is in en, de, es, ja, ko, pt, ru and zh. The Security section's loading frame matches the ready section, for an Owner and for a Member, under these conditions:
   - at 1440 and 390 px, in all eight languages;
   - after a hover, with the org read held, and on a direct load.

   Nothing moves after mounting, each dialog fits at 390 px, and the window cannot scroll sideways. Workspace Settings' cards keep w1/216's toasts and w1/217's member avatars.

7. These describe what shipped, with Render's facts read from its bundle where they were inferred before:
   - ADR012 §9c, ADR018's Organization-enforced row and ADR115 D10;
   - `docs/render-artifacts/login-settings.md` § Organizations;
   - the ledger rows for `updateOrgAllowedLoginMethods`, `updateIs2FARequiredForOrg` and `enforcedLoginCheck`.
8. `cd lego/backend && go test ./...`, `make lint`, `yarn lint` and `yarn test` pass, and production serves the commits. As the QA user, an Owner of `bex-canary`'s org, open each section's Edit, change the selection and press Cancel, and nothing else. Do not press Save, or any dialog's Require, Allow or Enforce, so neither requirement changes. After a reload both still read as before. Every dialog is walked locally (t008).

## What Render does

Read 2026-12-06 from Render's public dashboard bundle. Render's entry page (`dashboard.render.com/`) now carries a `<script type="importmap">` with 508 entries. Each entry maps the name a chunk is imported by to the file served today:

- `/assets/Settings-eW1IeBdS.js` → `/assets/Settings-DSrRh6Q3.js` (the org Settings page)
- `/assets/user-BMje1Le7.js` → `/assets/user-BDCb-jwC.js` (the operations)
- `/assets/SudoCommand-_xj2UKIR.js` → `/assets/SudoCommand-qU22LS01.js`
- `/assets/git-CJzHfYPX.js` → `/assets/git-DfM5oVEl.js` (the `LoginType` enum)

The imported names answer 404, so read a chunk through the map. Hashes change with every deploy, so find the code by the strings below. Everything the note asked for was readable. The only text the bundle does not hold is what a non-Owner reads: the server's `permissions.manageOrganization.message`.

- **The section.** Settings has four sections: General, Security, Domains and Logs. Security reads "Security" and "Configure additional security measures for all members in this organization.". It holds:
  - for an Owner (`permissions.manageOrganization` allowed): "Enforce Login Method", then "Enforce Two-Factor Authentication (2FA)", then SAML SSO connections and SCIM tokens, which are non-goals;
  - for anyone else: only an informative inline notice with the server's message, and no state.

  Each setting is a three-column row: the heading and description in one column, the control in two.

- **Enforce Login Method.** The description is "Require members to log in using one of the selected methods.".
  - The control is a vertical list of checkboxes labelled "Login methods" (hidden label): "Email and password" (`pwd`) and "Sign in with Google" (`google`). "SAML SSO" (`saml-sso`) is listed only when the org has an SSO connection.
  - The checkboxes are disabled while idle. A ghost "Edit" button with a pencil icon starts editing. While editing, the row shows "Cancel" (secondary) and "Save" (primary), and Save is disabled while submitting or while the selection equals the saved one. An error line (`FormMessage kind=error`) sits under the buttons.
  - Render names a selection with these labels: none is "Any enabled login method"; `pwd` is "email and password"; `google` is "Google"; `pwd`+`google` is "password or Sign in with Google". SAML sets have their own labels.
- **What Save does.**
  - Google alone checks `query session { session { hasGoogleLogin loginMethods } }` (`network-only`, skipped until the user's email is known). If it is not `true` (unanswered included), the state becomes `sign-in-needed`. Otherwise it becomes `requiring`.
  - `pwd` and `pwd`+`google` go straight to `requiring`. Render's dashboard does not check the Owner for them.
  - An empty selection goes to `empty-allow`.
  - SAML alone checks `authenticatedWithSSOForOrg(orgId)`.
- **`requiring`** opens a dialog titled "Require {label}".
  - **The description.** If the impact read found anyone, it reads "Requiring {label} will cause some members to lose access to your organization.", followed by "Their API keys will also be disabled, causing disruption to services that rely on them." when keys would be disabled. Otherwise it reads "Members in your organization will be required to sign in with {label}.".
  - **The impact read.** The dialog reads `enforcedLoginCheck(organizationId, loginTypes)` (`cache-and-network`, `LoginType` `GOOGLE`, `PASSWORD`, `SAML`). Its loading and failure branches sit behind "has impact", which stays unset until data arrives, so while the read is in flight or has failed, the dialog shows the "will be required" description and no list. Render's failure line is "We're sorry. We weren't able to load your organization's members. Refresh and try again?".
  - **The tabs.** With impact, a content switcher shows these tabs:
    - Summary: "Impact of enforcing {label}", with count badges and "Members will need to re-authenticate with SSO", "Members will be downgraded to Guest" and "API keys will be **disabled**". A warning follows: "API calls using these API keys will fail while they are disabled.".
    - "Members (N)": "These members will need to re-authenticate with SSO to access to your organization and its resources.", over a sortable Email table where each row is the avatar (`medium`) and the email.
    - "Guests (N)": "These members will be downgraded to Guest because their email does not match a verified organization domain. Guests have limited access to organization resources.".
    - "API keys (N)": "These API keys will be **disabled** until the owner re-authenticates using SSO.", over an "API key owner" (avatar and email) and "Last used" table, then the warning.
  - **Type to confirm, and the buttons.** The type-to-confirm field reads "Type **sudo require {label}** below to confirm.". Its input is labelled "Sudo Command" (hidden), and the match ignores case, surrounding spaces and repeated spaces. The error line comes next. The footer has "Close" (secondary) and "Require {label}" (critical, disabled until the phrase matches, loading while saving).
- **`empty-allow`** opens a dialog titled "Allow any login method", with "Members in your organization will no longer be required to sign in with {previous label}.". The phrase is "sudo allow any login method". The footer has "Close" and "Allow any login method" (critical).
- **`sign-in-needed`** opens a dialog titled "Sign in with {label}", with "You cannot enforce single sign-on for your organization until you've signed in with {label}.". The footer has "Close" and "Sign in with {label}", which signs out.
- **The login-method write.** It is `mutation updateOrgAllowedLoginMethods($loginMethods: [String!], $orgId: String!) { updateOrgAllowedLoginMethods(loginMethods: $loginMethods, orgId: $orgId) { id } }`, after which the org is refetched.
  - On success, a toast that dismisses itself reads "{label} is now required." from `requiring`, or "{previous label} is no longer required." from `empty-allow`. The state returns to idle.
  - On failure, "We weren't able to update the required authentication method for your organization. Try again?" shows in the open dialog and under the section, and the dialog stays open.
  - Close and Cancel put the saved selection back and return to idle.
- **Enforce Two-Factor Authentication (2FA).** The description is "Choose whether members are required to log in with a second form of authentication.".
  - The control is a dropdown labelled "Require two-factor authentication" (hidden label), placeholder "Select an option", read-only while idle. It has two items: "Do not enforce 2FA" (unlocked icon) and "Enforce 2FA for all users" (protected icon). "Enforce 2FA for guest users" is defined but not offered.
  - Edit, Cancel, Save and the error line work as in the login-method section. The org's `is2FARequired` gives the value.
  - Save with Enforce reads `user { otpEnabled }` (`network-only`). If it is true, the state becomes `enforcing-for-everyone`. Otherwise (unanswered included) it becomes `two-factor-needed`. Save with Do not enforce writes at once, with no dialog.
- **The 2FA dialogs.**
  - `enforcing-for-everyone` is titled "Enforce two-factor authentication" and reads "Members will lose access to your organization and its resources until they enable two-factor authentication.". It has "Close" and "Enforce two-factor authentication" (primary). It has no list and no type-to-confirm.
  - `two-factor-needed` is titled "You do not have two-factor authentication enabled" and reads "You cannot enforce two-factor authentication for your organization until you've enabled it for yourself.". It has "Close" and "Go to settings" (account settings).
- **The 2FA write.** It is `mutation updateIs2FARequiredForOrg($enable: Boolean!, $orgId: String!) { updateIs2FARequiredForOrg(enable: $enable, orgId: $orgId) { id } }`, after which the org is refetched.
  - On success, a toast that dismisses itself reads "Enforcing two-factor authentication." or "Allowing sign-in without two-factor authentication.".
  - On failure, "We weren't able to update the two-factor authentication settings for your organization. Try again?" shows under the section, the dialog closes, and the row stays in editing.
- **The org read** (`user-*.js`) selects `allowedLoginMethods`, `ssoRequired`, `ssoEnabled` and `is2FARequired` beside `permissions { manageOrganization { message permissionLevel } … }`.

## bex today

Verified 2026-12-06 on main `2ffdf22e2c`.

- **Store.** `organizations.require_two_factor` and `require_google_login` (migration 0295). `PGStore.SetOrganizationRequireGoogleLogin` (`lego/backend/internal/store/organizations.go:582`). `store.LoginRequirements` ORs the org's settings into each workspace's.
- **Service.** `SetOrganizationRequireTwoFactor` and `SetOrganizationRequireGoogleLogin` (`lego/backend/internal/workspaces/organizations.go:398-440`) share `setOrganizationLoginRequirement`, which covers the Owner check, the plan, the lock-out guard and the audit. `OrganizationLoginRequirementImpact` is at `login_requirement_impact.go:164`.
- **Gate.** `checkGoogle` (`lego/backend/internal/twofactor/gate.go:382`) decides each principal: keys and SSH by their stamp, sessions and human tokens by `core.Identity.SignIn`, and background work by the linked Google account. `core.SignInPassword` already exists (`lego/backend/internal/core/signin.go:40`). The assess functions (`gate.go:296-330`) answer the impact reads.
- **GraphQL.** `setOrganizationRequireTwoFactor`, `setOrganizationRequireGoogleLogin` and `organizationLoginRequirementImpact` (`lego/backend/internal/workspaces/organizations_api.go`), with `{core.KeyNoGrant}` in `key_permission_ops.go:286` and `OpClassWrite` in `scope_matrix_ops.go:215`. `Query.session { hasGoogleLogin }` is at `lego/backend/internal/appearance/graphql.go:67`, and `user { otpEnabled }` also exists since w1/m755. MCP `get_organization` (`organizations_api.go:302`) carries `requireTwoFactor` and `requireGoogleLogin`.
- **Dashboard.** `OrganizationSecurityCard` (`dashboard/src/features/organizations/components/organization-security-card.tsx`) draws two switches. Turning one on opens bex's confirmation, with bex's words and w7/m471's list (`LoginRequirementImpactList` with w1/217's avatars); turning one off writes at once. Refusals show under the switch. `useSetOrganizationLoginRequirement` toasts bex's words after every write (`hooks/use-set-organization-login-requirement.ts:65`). Members and Guests see each state and "Only Owners can change these settings.". The frame is `OrganizationSettingsSkeleton` (`organization-route-skeletons.tsx:316`), and the shared parts are in `organization-settings-frame.tsx`. Workspace Settings' precondition dialog and `useOwnLoginRequirement` (w1/m755) read the two checks Render's org page reads. `SudoCommandField` (`dashboard/src/common/components/sudo-command-field.tsx`) is bex's type-to-confirm.

## Decisions (open to the user; each is reported in the result that ships it)

- **Password is enforced, not only offered.** An org can require email and password, or password or Google, as on Render. Under those sets, members who sign in with GitHub, GitLab or Bitbucket lose access until they sign in another way. Alternative: offer only "Sign in with Google" and record the missing Password choice in ADR018 with the user's sign-off.
- **The org 2FA confirmation has no list**, because Render's org 2FA dialog has none. This drops w7/m471's list from the org 2FA flow, while the workspace cards keep theirs. Alternative: keep bex's list under Render's words, recorded in ADR018.
- **The login-method dialog lists through Render's tabs and words**, "re-authenticate with SSO" included. bex adds an SSH keys tab, because its gate blocks SSH keys too. Alternative: leave SSH keys out, as Render does.
- **Members and Guests see no state**, as on Render. Render's line is the server's permission message, which the bundle does not hold, so bex keeps "Only Owners can change these settings." unless t009 finds Render's text. Alternative: keep bex's read-only state for them. t009 (2026-12-06) did not find it: Render's Security section passes the server's message with no fallback of its own.
- **"Sign in with Google" in the `sign-in-needed` dialog** signs this session in with Google and comes back, as Workspace Settings' precondition dialog does (w1/m755). Render's button signs out instead.
- **The type-to-confirm phrases stay Render's English** (`sudo require Google`) in every language, as bex's other sudo phrases do.
- **bex's own setters** (`setOrganizationRequireGoogleLogin`, `setOrganizationRequireTwoFactor`) are either kept as aliases or retired once the dashboard calls Render's. t001 and t003 decide, and the result reports which.
- **2026-12-06, [w1/219](../../done/219.md): the blocked page t006 built is now Render's dialog.** A member the org's methods refuse no longer sees t006's page ("{org} requires signing in with {methods} in all of its workspaces", "Sign in with Google", "Sign out to sign in with email and password", the switcher and Leave). They meet Render's "Sign in with {methods} to access this team" dialog, with "Go to settings" and "Sign out and sign in again", on the workspace and on the org's own pages (ADR012 §9b, §9c). The dialog was walked locally in eight languages in w1/219, so t008 walks it in place of "the blocked page". Alternative: keep t006's page and record it in ADR018 with the user's sign-off.

## Source + Goal linkage

- **Source:** [w1/218](../../done/218.md), found by w1/m755 t005 (2026-12-03). `/loopx w1` promoted it on 2026-12-06. Render's Password choice needs a new org setting in bex-api and in the login gate. On top of that come Render's five GraphQL operations, two Edit and Save sections with five dialogs in eight languages, the member's blocked page, docs and a production walk, which is more than one sitting.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)), on the org login settings ([ADR012 §9c](../../../../docs/ADR012-auth.md#9c-organization-enforced-two-factor-authentication-and-google-login-w7m466), [ADR115](../../../../docs/ADR115-organizations.md)).
- **Expected outcome:** an Owner who moves between Render and bex meets the same Security section, with the same choices, checks, dialogs, toasts and failure lines. ADR012 §9c's inferences give way to what Render's page does.
- **Why now:** w1/m755 matched the workspace flow, and w1/216–217 matched its toasts and avatars. The org card is the last login-requirement surface still in bex's own words and controls, and Render's bundle now answers every question §9c had to infer.
- **Render parity task included:** the milestone changes GraphQL, MCP's org read and the dashboard.
- **Not duplicated (checked 2026-12-06 across every workstream, open, blocked and done):** [w1/219](../../done/219.md) compares Render's "Sign in with … to access this team" dialog and `session.loginMethods`. t006 builds the blocked state the new refusal needs and leaves the words of Render's dialog to w1/219. [w7/m465](../../../w7/blocked/m465/README.md) is the workspace Google login's production walk.

## Unblocked (2026-12-06)

- **Affected:** t008–t012. **Source:** verified evidence, by `/loopx w1`.
- **Finding:** the gate cleared by itself. The newest pin on `origin/main` is `db5646ab09` (`chore(deploy): pin platform images to 915739057174`), and `git merge-base --is-ancestor 1995e08029 915739057174` holds. The pin also carries [w1/219](../../done/219.md)'s `c12509c4d7`.
- **What changed since t001–t007 shipped:** w1/219 replaced t006's blocked page with Render's "Sign in with {methods} to access this team" dialog (`login-method-required-dialog.tsx`, `workspace-login-gate.tsx`), as the decision above records. t008 walks the dialog as it is on main.
- **Remaining gates:** none. **Next:** t008's local walk of every state in eight languages at 1440 and 390 px with the frame checks, then the Cancel-only production walk in `bex-canary`'s org (never Save, Require, Allow or Enforce), then t009–t012.

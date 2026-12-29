# Render: workspace and organization login settings (2FA and Google login enforcement)

Captured 2026-11-17 for `w7/m465` (workspaces) and `w7/m466` ([Organizations](#organizations-w7m466)) from Render's public documentation. No live Render workspace was used: a capture needs a Render account, which bex does not have yet (`w10/blocked/002`). bex's design built on these sentences is [ADR012 §9a](../ADR012-auth.md#9a-workspace-enforced-two-factor-authentication-w22m402) (2FA) and [§9b](../ADR012-auth.md#9b-workspace-enforced-google-login-w7m465) (Google login).

## Sources

| Source | Read | What it settles |
| --- | --- | --- |
| [render.com/docs/login-settings](https://render.com/docs/login-settings) | 2026-11-17 | Who configures it, what a blocked member loses, API keys, email change, disconnecting Google |
| [render.com/pricing](https://render.com/pricing) ([pricing.md](pricing.md), row "Enforce 2FA & Google login") | 2026-11-16 | `— \| ✓ \| ✓ \| ✓`: Pro and higher |
| The pinned OpenAPI (`lego/backend/internal/api/openapi/render-public-api-1.json`, `auditLog.event` enum) | 2026-11-17 | `ChangeTeam2FAEnforcementEvent` and `ChangeTeamAllowedLoginMethodsEvent` |

## Render's sentences

Enforcing secure login:

- "Your workspace can require its members to use any combination of the following login practices:" two-factor authentication, Google account login, and SAML SSO ("requires a Scale or Enterprise plan").
- "Only workspace admins can configure these enforcements."

Two-factor authentication:

- "Enforce two-factor authentication (2FA) from your Workspace Settings page".
- "If you enforce 2FA, your team members can't access the workspace's resources or settings until they enable 2FA for their Render account."
- "Team members with SSH or API keys can't use these keys to access workspace resources until they enable 2FA."

Google account login:

- "Enforce Google-account-based login from your Workspace Settings page".
- "Team members can't access the workspace's resources or settings if they log in using any method besides their Google account (such as username and password)."
- "Team members can't change their Render account's associated email address."
- "Team members must sign in with the Google account that matches the invited email address." The page's example: an invitation for `person@example.com` "must be accepted by signing in with that specific Google account, not a personal Gmail address."
- "API keys must be created while signed in via Google account to access resources of a workspace that enables this feature." "API keys created before May 1, 2024 are not subject to this restriction."
- "You can't disconnect your Google account if you belong to a workspace that enforces Google-account-based login." "First, leave any such workspaces."

## What the page does not say

- **SSH keys.** For 2FA the page names SSH keys; for Google login it names only API keys. bex applies the API-key rule to SSH keys (an inference, ADR012 §9b).
- **The plan.** The page names no plan for 2FA or Google login enforcement. The pricing table's one row, "Enforce 2FA & Google login", is Pro and higher.
- **May 1, 2024.** The page does not say why that date. It is when Render shipped the setting, so the exemption covers keys older than the feature itself.
- **Error codes and wording.** Render documents no API error for a member refused by either setting. bex's codes are its own vocabulary.
- **The audit event's metadata.** The OpenAPI names `ChangeTeamAllowedLoginMethodsEvent` but no metadata keys for it.

## Organizations (w7/m466)

Captured 2026-11-17 for `w7/m466`, again from the public documentation only (no Render account, `w10/blocked/002`). bex's design is [ADR012 §9c](../ADR012-auth.md#9c-organization-enforced-two-factor-authentication-and-google-login-w7m466) and [ADR115 D10](../ADR115-organizations.md#d10--org-login-settings).

| Source | Read | What it settles |
| --- | --- | --- |
| [render.com/docs/audit-logs](https://render.com/docs/audit-logs) | 2026-11-17 | The two org events, that they are org-log events, and the org log's plan |
| [render.com/docs/saml-sso](https://render.com/docs/saml-sso) | 2026-11-17 | Where the org setting lives, who changes it, what enforcing it does to members and API keys |
| [render.com/docs/organizations](https://render.com/docs/organizations) | 2026-11-17 | An org is Scale or Enterprise; Owners manage org settings |
| [render.com/docs/login-settings](https://render.com/docs/login-settings) | 2026-11-17 | The workspace settings only (above) |

Render's sentences:

- audit-logs: "`ChangeOrgAllowedLoginMethodsEvent`: The org's set of allowed login methods was changed." "`ChangeOrg2FAEnforcementEvent`: Two-factor authentication enforcement was enabled or disabled for the org." These events appear "_only_ in audit logs exported from your org's **Settings** page", and org audit logs are "available on the Scale plan or higher".
- saml-sso: the org setting is under "**Settings** in the left pane", at "**Require Login Method** under **Security**", where you "select SAML SSO as a required login method". Only an Org Owner can do it. When SSO is enforced, "Each listed member will lose access to the org until they log in via SSO" and "Each listed API key will be invalidated until its owner logs in via SSO".

**Render's dashboard bundle, read 2026-12-06 (`w1/m792`).** Render's entry page (`dashboard.render.com/`) carries a `<script type="importmap">` mapping the names its chunks import each other by to the files it serves (the names themselves answer 404). Through it, the org Settings chunk (`Settings-*.js`), the operations chunk (`user-*.js`) and `SudoCommand-*.js` give the section word for word; hashes change with every deploy, so find the code by its strings:

- Settings has General, Security, Domains and Logs. Security reads "Security" and "Configure additional security measures for all members in this organization.". An Owner (`permissions.manageOrganization` allowed) gets "Enforce Login Method", then "Enforce Two-Factor Authentication (2FA)", then SAML SSO connections and SCIM tokens; anyone else an informative inline notice with the server's `manageOrganization.message`, which the bundle does not hold.
- "Enforce Login Method": "Require members to log in using one of the selected methods.", checkboxes "Email and password" (`pwd`) and "Sign in with Google" (`google`) under a hidden "Login methods" label (and "SAML SSO" with an SSO connection), disabled until a ghost "Edit"; while editing, "Cancel" and "Save" (disabled while saving or unchanged) and the error line under them. A selection's name: "Any enabled login method", "email and password", "Google", "password or Sign in with Google".
- Save: Google alone reads `session { hasGoogleLogin }` (`network-only`) and opens "Sign in with {label}" ("You cannot enforce single sign-on for your organization until you've signed in with {label}.", Close, and a "Sign in with {label}" that signs out) unless it is true; `pwd` and both open "Require {label}"; none opens "Allow any login method" ("Members in your organization will no longer be required to sign in with {label}.", "sudo allow any login method", Close and a critical "Allow any login method").
- "Require {label}" reads `enforcedLoginCheck(organizationId, loginTypes)` (`cache-and-network`): with impact, "Requiring {label} will cause some members to lose access to your organization." and, with keys, "Their API keys will also be disabled, causing disruption to services that rely on them."; otherwise (loading and failure included) "Members in your organization will be required to sign in with {label}.". Tabs: Summary ("Impact of enforcing {label}", counts for "Members will need to re-authenticate with SSO", "Members will be downgraded to Guest", "API keys will be **disabled**", then "API calls using these API keys will fail while they are disabled."), "Members (N)", "Guests (N)", "API keys (N)" ("API key owner", "Last used"). "Type **sudo require {label}** below to confirm." over a hidden "Sudo Command" input, matched whatever the case and spacing; Close and a critical "Require {label}".
- The write is `updateOrgAllowedLoginMethods(loginMethods: [String!], orgId: String!) { id }`, then the org is refetched. Toasts: "{label} is now required." and "{label} is no longer required."; failure: "We weren't able to update the required authentication method for your organization. Try again?" in the dialog and under the section.
- "Enforce Two-Factor Authentication (2FA)": "Choose whether members are required to log in with a second form of authentication.", a dropdown under a hidden "Require two-factor authentication" label ("Select an option"; "Do not enforce 2FA" with an unlocked icon, "Enforce 2FA for all users" with a protected one). Enforcing reads `user { otpEnabled }` and opens "Enforce two-factor authentication" ("Members will lose access to your organization and its resources until they enable two-factor authentication.", Close and a primary button) or "You do not have two-factor authentication enabled" ("You cannot enforce two-factor authentication for your organization until you've enabled it for yourself.", Close and "Go to settings"); not enforcing writes at once. The write is `updateIs2FARequiredForOrg(enable, orgId) { id }`; toasts "Enforcing two-factor authentication." and "Allowing sign-in without two-factor authentication."; failure "We weren't able to update the two-factor authentication settings for your organization. Try again?" under the section, the dialog closed, the row still editing.

What the bundle now settles of what the pages did not say: the org's set is Email and password and Google (not Google alone); org 2FA sits beside it in the same section; both confirmations' texts. What it still does not say, each a bex **inference** recorded in ADR012 §9c:

- **Scope.** Whether org enforcement binds every workspace. SSO enforcement binds "access to the org", so bex binds every org workspace, beside each workspace's own setting, and the org's own pages.
- **The 2FA confirmation's list.** Render's org 2FA dialog lists nobody, so bex's does not; w7/m471's list stays on Workspace Settings.
- **Plan.** An org is always Scale or Enterprise, above the pricing table's Pro floor, so the org setting adds no plan row.
- **Error codes, metadata.** Render documents no API refusal and no metadata keys for the two events. bex answers its own codes (`WORKSPACE_LOGIN_METHOD_REQUIRED` for a set with `pwd`) and records `metadata.from` and `metadata.to`.
- **A non-Owner's notice.** The server's message; bex's is "Only Owners can change these settings.".

## A member a login method refuses (w1/219)

Read 2026-12-06 for `w1/219` from Render's dashboard bundle, through the entry page's import map as above. The entry chunk (`index-*.js`) holds all of it. Its hash changes with every deploy, so find it by the strings below. bex's design is [ADR012 §9b](../ADR012-auth.md#9b-workspace-enforced-google-login-w7m465) and [§9c](../ADR012-auth.md#9c-organization-enforced-two-factor-authentication-and-google-login-w7m466).

- **When it shows.** The dashboard decides on its own. It reads `query session { session { hasGoogleLogin loginMethods } }` and `teamsForUser { id name email is2FARequired allowedLoginMethods loginMethodAllowed { reason allowed } avatarDownload { url } }`, both `network-only`. It shows the dialog when all of these hold:

  - the active team's `loginMethodAllowed` is not allowed, with reason `DENY_REQUIRE_LOGIN_METHOD`;
  - none of the session's methods (`pwd`, `google`, `saml-sso…`, `github`, `gitlab`, `bitbucket`) is among the team's `allowedLoginMethods`;
  - the session read did not fail, nobody is impersonating the user, and the page is not account settings (`/u/settings`, `/u/{id}`).

  It comes before every 2FA and invite dialog.

- **The dialog.** A modal (`max-w-xl`) with no header and no corner close. It shows, in order:

  - the methods' icon: a key for `pwd` alone, the Google logo for `google` alone, a sign-in arrow for several;
  - "Sign in with {methods} to access this team";
  - a bordered list holding the team, as its avatar and name;
  - "This team requires {methods}. Until you sign in with the right method, you won’t be able to access this team.";
  - a footer with "Go to settings" (secondary, `/u/settings#account-security`, on the left) and "Sign out and sign in again" (primary, signs out at once).

  Escape and the backdrop close it by going to `/u/settings#account-security`. Its modal focuses its first control.

- **The methods' names.** `{methods}` lists the team's allowed methods in Render's order (`pwd`, `google`, `saml-sso`, `github`, `gitlab`, `bitbucket`). Each reads "your email and password", "Google", "your SSO provider", "GitHub", "GitLab" or "Bitbucket", and they are joined by `Intl.ListFormat("en-US", {type: "disjunction"})`: "your email and password or Google".
- **2FA, its sibling.** The same chunk has two 2FA dialogs, read for [w1/259](#a-member-the-2fa-requirement-refuses-w1259) below.

## A member the 2FA requirement refuses (w1/259)

Read 2026-12-07 for `w1/259` from the same entry chunk, beside the login-method dialog. bex's design is [ADR012 §9a](../ADR012-auth.md#9a-workspace-enforced-two-factor-authentication-w22m402).

- **When.** The dashboard decides on its own, from `user { otpEnabled }` and `teamsForUserWithRequirements` (`teamsForUser { id name email is2FARequired … avatarDownload { url } }`), both `network-only`. Nothing shows until both have answered, or unless `otpEnabled` is `false`. Of the teams with `is2FARequired`:

  - the active team is one: the active-team dialog (`required-2fa-active-team`);
  - otherwise, with any at all: the reminder listing all of them (`required-2fa`).

  Neither shows when the path contains `/u/settings` or `/u/{userId}`.

- **Order.** One dialog at a time: the login-method dialog, then the active-team 2FA dialog, then an org invite, then a team invite, then the 2FA reminder.
- **Shape.** The login-method dialog's modal, with Render's TwoFactor icon.
- **The active-team dialog.** "Enable two-factor authentication to access this team", the team (avatar and name), "This team requires two-factor authentication. Until you enable this on your personal account, you won’t be able to access this team." and one primary "Go to settings" (`/u/settings#account-security`). Escape and the backdrop go there too.
- **The reminder.** "It’s time to set up two-factor authentication for your account", then the sentence, then the teams (the sentence sits above the list, unlike the other two dialogs). For one team: "Your team now requires two-factor authentication. Until you enable 2FA, you won’t be able to access the team and its resources." For more: "Your teams now require two-factor authentication. Until you enable 2FA, you won’t be able to access these teams and their resources." Footer: "Close" (secondary) and "Go to settings" (primary, `/u/settings#security`). None of Render's account settings sections is named Security (they are Profile, Appearance, Account Security, …, Delete Account).
- **Dismissal.** `localStorage` `render-required-2fa-dismissed`. Close, Escape and "Go to settings" on the reminder write it, and so do "Go to settings" and closing on the active-team dialog. Only the reminder reads it. It is not among the keys Render's storage clear keeps, so ending the session forgets it.
- **Two more 2FA surfaces on account settings.** bex has the warning; the refusal is a divergence the user signed off on 2026-12-29 ([ADR018](../ADR018/identity-workspaces-account.md) Workspace-enforced 2FA row). A warning "2FA required", "Enable two-factor authentication to access your teams: {names}" (three, then "+N more…"; `UserSettings-a1pPO6lZ.js` leaves the names out when there are three or fewer, which bex does not copy) with "Enable Two-Factor Authentication"; and, on turning 2FA off while a team requires it, "Your teams require two-factor authentication": "Two-factor authentication can’t be disabled because you’re a member of {one team that requires it | N teams that require it}." (`UserSettings-*.js`).

## Account providers (w7/m468)

Read 2026-11-17 from [render.com/docs/login-settings](https://render.com/docs/login-settings) for `w7/m468` (sign in with GitLab and Bitbucket). bex's design is [ADR012 §10](../ADR012-auth.md#10-social-login-sign-in-with-github-google-gitlab-and-bitbucket-kratos-oidc-w4003-w7m465-w7m468).

- The login methods, in this order: "Any of the following account providers:" Google, GitHub, GitLab, Bitbucket; then "Email and password"; then "SAML SSO (requires a Scale or Enterprise plan)".
- In Account Settings, the Account Security section lets you "Add or remove connected login methods."
- "Multiple Render accounts can't use the same provider account to log in."
- Its login and sign-up pages (dashboard.render.com/login and /register, read again 2026-11-18 for `w7/091`) lead with the form: Email, Password, "Forgot password?", "Sign in" (or "Create account"), then a divider reading "Or continue with", then GitHub · Google (· SSO on login) and "More options".
- "You can use a Git provider for deployment without using it for login (or vice versa)." "If you connect a Git provider for both login and deployment, you must use the same account for both."

What the page does not say:

- **Which GitLab and Bitbucket.** It names the providers, not self-managed GitLab or Bitbucket Data Center. bex offers gitlab.com and Bitbucket Cloud.
- **The address a provider sign-up gets.** bex takes the provider's verified email: GitLab's `email_verified`, and Bitbucket's primary confirmed address (the only one Dex's connector accepts).
- **The same account for login and deployment.** bex's Git connections are GitHub only (`.pm/DO_NOT_DO.md` rejects GitLab and Bitbucket Git connections), so the rule can only concern GitHub, which `w7/m468` does not change.

## Sign-up terms (w7/109)

Read 2026-12-14 for `w7/109` from Render's dashboard bundle (`dashboard.render.com/assets/index-CyDLP_q0.js`, the `/register` page).

- **Words.** "By signing up you agree to our terms of service and privacy policy." Each phrase is a link: "terms of service" to `render.com/terms`, "privacy policy." (the period inside the link) to `render.com/privacy`. Both open in a new tab (`target="_blank"`).
- **Place.** Inside the e-mail form, below the Email and Password fields and directly above "Create Account". It is in the form even when the user arrives from a provider and only has to confirm the e-mail.
- **Type.** Render's `type-body-01` (14 px on a 20 px line) in its secondary text colour.
- **What bex does.** The sign-up card shows the line above "Sign up" on both of Kratos's steps (e-mail and name, then the password). The links go to bex.co's Terms of Service and Privacy Policy in the reader's language, and the line is translated into all eight dashboard languages. The period sits outside the link. The card's loading skeleton keeps room for the line.

## Sign-up CAPTCHA (w7/110)

Read 2026-12-14 for `w7/110` from Render's dashboard bundle (`dashboard.render.com/assets/index-CyDLP_q0.js`, the `/register` page, and `fullPageParts-BubNBXXw.js` for the newer sign-up flow's message). bex's record of the gap is [ADR018 § Sign-up bot check](../ADR018/identity-workspaces-account.md).

- **What runs.** An invisible hCaptcha (`@hcaptcha/react-hcaptcha` with `size: invisible`) on "Create an account". When the form is submitted, the page runs the challenge and adds its answer to the `signUp` mutation as `hcaptchaToken`. The page preconnects to `js.hcaptcha.com` and `newassets.hcaptcha.com`. The sign-in page loads no captcha.
- **When the challenge fails.** The form is not sent. Above "Create Account", the page shows "There was a problem with the CAPTCHA. Please try again." The newer sign-up flow shows the same words in a critical banner.
- **The notice.** At the foot of the page, below "Already have an account? Sign in": "This site is protected by hCaptcha. Its Privacy Policy and Terms of Service apply." "hCaptcha." links to `www.hCaptcha.com`, "Privacy Policy" to `www.hcaptcha.com/privacy` and "Terms of Service" to `www.hcaptcha.com/terms`, each in a new tab.
- **What bex does.** Nothing yet: bex has no captcha. Open-source Kratos v26.2.0 offers none. Its captcha is part of the Ory Enterprise License and supports Cloudflare Turnstile. The gap is a divergence awaiting the user's sign-off (`#AUTH-UPSTREAM`), and bex's per-client "Too many attempts" budget on sign-up ([w7/m1091](../../.pm/w7/done/m1091/README.md)) is what it has instead.

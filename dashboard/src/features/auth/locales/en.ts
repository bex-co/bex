import type { TranslationEntry } from "@/i18n";

const enAuth: Record<string, TranslationEntry> = {
  "auth.loginTitle": {
    message: "Welcome back",
    description: "Login page hero title",
  },
  "auth.loginSubtitle": {
    message: "Sign in to your account",
    description: "Login page hero subtitle",
  },
  "auth.registerTitle": {
    message: "Create your account",
    description: "Registration page hero title",
  },
  "auth.registerSubtitle": {
    message: "Enter your details to get started",
    description: "Registration page hero subtitle",
  },
  "auth.alreadySignedInTitle": {
    message: "Already signed in",
    description:
      "Login, registration and forgot-password pages: heading in place of the form once the browser is signed in, usually as another account in another tab",
  },
  "auth.loginSignedInSubtitle": {
    message:
      "This browser is signed in as {email}, so this sign-in can't continue. If you use another account, this one is signed out and you sign in again.",
    description:
      'Login page: why the password was not taken, above the buttons "Continue as {email}" and "Use another account"; {email} is the account signed in to this browser',
  },
  "auth.registerSignedInSubtitle": {
    message:
      "This browser is signed in as {email}, so this sign-up can't continue. If you use another account, this one is signed out and you sign up again with a new code.",
    description:
      'Registration page: why the emailed code was not taken, above the buttons "Continue as {email}" and "Use another account"; {email} is the account signed in to this browser',
  },
  "auth.forgotPasswordTitle": {
    message: "Reset your password",
    description: "Forgot-password page hero title",
  },
  "auth.forgotPasswordSubtitle": {
    message: "Enter the email for your account to get a one-time access code",
    description: "Forgot-password page hero subtitle",
  },
  "auth.forgotPasswordSignedInSubtitle": {
    message:
      "This browser is signed in as {email}, so this password reset can't continue. Sign out first, then reset the password of this account or another one with an emailed code.",
    description:
      'Forgot-password page: why it has no form, above the buttons "Continue as {email}" and "Sign out and reset password"; {email} is the account signed in to this browser, which may be the one whose password was forgotten',
  },
  "auth.forgotPasswordSignOut": {
    message: "Sign out and reset password",
    description:
      "Forgot-password page: button that signs this browser out and opens the reset form",
  },
  "auth.resetPasswordTitle": {
    message: "Set a new password",
    description:
      "Document title for the post-recovery reset-password landing page (renders the settings flow's password field)",
  },
  "auth.registerResetPassword": {
    message: "Reset or set a password",
    description:
      "Sign-up, after the message that the email already has an account: link to forgot-password",
  },
  "auth.verificationTitle": {
    message: "Verify your email",
    description: "Verification page hero title",
  },
  "auth.verificationSubtitle": {
    message: "Enter the email address associated with your account to continue",
    description:
      "Verification page hero subtitle (email-first Ory step; code arrives after)",
  },
  "auth.verificationRequiredSubtitle": {
    message: "Verify your email address to keep using bex",
    description:
      "Verification page hero subtitle for a signed-in session whose email is not verified yet (ADR075 D8 verification wall)",
  },
  "auth.verificationWrongAccount": {
    message: "Not your account?",
    description:
      "Verification wall: lead-in before the sign-out link, shown only to a signed-in session",
  },
  "auth.verificationSignOut": {
    message: "Sign out",
    description:
      "Verification wall: sign-out link, shown only to a signed-in session",
  },
  "auth.settingsTitle": {
    message: "Settings",
    description: "Account settings page heading",
  },
  "auth.settingsSubtitle": {
    message: "Manage your identity, integrations, access, and security.",
    description: "Account settings page subheading",
  },
  "auth.settingsNavigation": {
    message: "Settings sections",
    description: "Accessible label for the settings page section navigation",
  },
  "auth.accountSection": {
    message: "Account",
    description: "Settings page account section heading and navigation label",
  },
  "auth.accountSectionSubtitle": {
    message: "Update your profile, password, and two-factor authentication.",
    description: "Settings page account section description",
  },
  "auth.appearanceSection": {
    message: "Appearance",
    description:
      "Account settings (w3/m528): Render's Appearance section heading and its rail link; a log explorer's Options > Theme Settings opens it",
  },
  "auth.appearanceSectionSubtitle": {
    message:
      "Choose how the dashboard looks. Your choices are saved on your account.",
    description: "Account settings (w3/m528): Appearance section description",
  },
  "auth.dashboardTheme": {
    message: "Dashboard Theme",
    description:
      "Account settings > Appearance (w3/m528, w3/m531): Render's Dashboard Theme setting, saved on the account; its row label and the select's accessible name",
  },
  "auth.dashboardThemeSystem": {
    message: "System (Default)",
    description:
      "Account settings > Appearance (w3/m528): the System theme option, marked as the default as Render marks it",
  },
  "auth.logExplorerTheme": {
    message: "Log Explorer Theme",
    description:
      "Account settings > Appearance (w3/m531): Render's Log Explorer Theme setting, its row label and the select's accessible name",
  },
  "auth.logExplorerThemeMatch": {
    message: "Match Dashboard (Default)",
    description:
      "Account settings > Appearance (w3/m531): the Log Explorer Theme option that follows the dashboard's theme, marked as the default as Render marks it",
  },
  "auth.highContrastMode": {
    message: "High Contrast Mode",
    description:
      "Account settings > Appearance (w3/m531): Render's High Contrast Mode setting, its row label and the switch's accessible name",
  },
  "auth.highContrastModeDescription": {
    message: "Increase the visibility of interactive elements.",
    description:
      "Account settings > Appearance (w3/m531): High Contrast Mode's description, Render's words",
  },
  "auth.highContrastEnabled": {
    message: "Enabled",
    description:
      "Account settings > Appearance (w3/m531): the text beside High Contrast Mode's switch while it is on",
  },
  "auth.highContrastDisabled": {
    message: "Disabled",
    description:
      "Account settings > Appearance (w3/m531): the text beside High Contrast Mode's switch while it is off",
  },
  "auth.appearanceEdit": {
    message: "Edit",
    description:
      "Account settings > Appearance (w3/097): the ghost button under Dashboard Theme's and Log Explorer Theme's selects that opens the row for editing, Render's words",
  },
  "auth.appearanceCancel": {
    message: "Cancel",
    description:
      "Account settings > Appearance (w3/097): the button that ends a theme row's edit unsaved and puts the saved theme back, Render's words",
  },
  "auth.appearanceSaveChanges": {
    message: "Save changes",
    description:
      "Account settings > Appearance (w3/097): the button that writes a theme row's choice to the account, Render's words",
  },
  "auth.appearanceSaving": {
    message: "Saving",
    description:
      "Account settings > Appearance (w3/097): the save button's text while the account is answering, Render's words",
  },
  "auth.integrationsSection": {
    message: "Integrations",
    description:
      "Settings page integrations section heading and navigation label",
  },
  "auth.integrationsSectionSubtitle": {
    message: "Connect source control.",
    description: "Settings page integrations section description",
  },
  "auth.accessSection": {
    message: "Access credentials",
    description: "Settings page access section heading and navigation label",
  },
  "auth.accessSectionSubtitle": {
    message: "Manage programmatic access and SSH identities.",
    description: "Settings page access section description",
  },
  "auth.securityComplianceSection": {
    message: "Security",
    description:
      "Settings page section heading grouping the account's security cards",
  },
  "auth.securityComplianceSectionSubtitle": {
    message: "Account security controls: connected agents and active sessions.",
    description: "Settings page Security & Compliance section description",
  },
  "auth.dangerZoneSection": {
    message: "Danger zone",
    description: "Account settings destructive-actions section",
  },
  "auth.dangerZoneSectionSubtitle": {
    message: "Permanently remove your account and revoke all access.",
    description: "Account deletion section description",
  },
  "auth.deleteAccountTitle": {
    message: "Delete account",
    description: "Account deletion card title",
  },
  "auth.deleteAccountDescription": {
    message:
      "This permanently deletes your identity, credentials, and sole-member workspaces. Shared workspaces remain available to their other administrators.",
    description: "Account deletion consequences",
  },
  "auth.deleteAccountWillDelete": {
    message: "These workspaces will be deleted",
    description: "Account deletion preview heading for sole-member workspaces",
  },
  "auth.deleteAccountWillLeave": {
    message: "You will leave these workspaces",
    description: "Account deletion preview heading for shared workspaces",
  },
  "auth.deleteAccountBlockedTitle": {
    message: "Resolve workspace ownership first",
    description: "Account deletion blocker heading",
  },
  "auth.deleteAccountBlockedDescription": {
    message:
      "Each workspace below has other members but no other administrator. Promote another member, remove the other members, or delete the workspace before deleting your account.",
    description: "Actionable account deletion blocker guidance",
  },
  "auth.deleteAccountBlockedAction": {
    message: "Open settings",
    description: "Link to resolve an account deletion workspace blocker",
  },
  "auth.deleteAccountBlockedOrganizationPrimary": {
    message:
      "Each workspace below is the primary workspace of an organization others still use. Promote another member of it to admin, or have another organization Owner join it as an admin, before deleting your account. If you are the only Owner, make someone else an Owner first.",
    description:
      "Account deletion blocker guidance: the workspace holds an organization other people use",
  },
  "auth.deleteAccountBlockedLastOrganizationOwner": {
    message:
      "The organization of each workspace below has no Owner but you. Make someone else an organization Owner before deleting your account.",
    description:
      "Account deletion blocker guidance: the organization would be left without an Owner",
  },
  "auth.deleteAccountBlockedOrganizationAction": {
    message: "Open organization members",
    description:
      "Link to the organization's Members page, where its Owners are chosen",
  },
  "auth.deleteAccountConfirmLabel": {
    message: "Type {phrase} below to confirm.",
    description: "Exact account deletion confirmation prompt",
  },
  "auth.deleteAccountSubmit": {
    message: "Delete my account",
    description: "Account deletion submit button",
  },
  "auth.deleteAccountErrorTitle": {
    message: "Account deletion could not start",
    description: "Account deletion mutation error heading",
  },
  "auth.deleteAccountError": {
    message: "We couldn't start account deletion. Please try again.",
    description: "Generic account deletion mutation error",
  },
  "auth.deleteAccountPreviewErrorTitle": {
    message: "Deletion preview unavailable",
    description: "Account deletion preview error heading",
  },
  "auth.deleteAccountPreviewError": {
    message:
      "We couldn't safely determine what will happen to your workspaces. Nothing has been deleted.",
    description: "Account deletion preview failure explanation",
  },
  "auth.deleteAccountRetry": {
    message: "Try again",
    description: "Account deletion preview retry button",
  },
  "auth.errorTitle": {
    message: "Something went wrong",
    description:
      "Title of /auth/error, where Kratos sends a self-service error (w5/161)",
  },
  "auth.errorSubtitle": {
    message: "We couldn't finish that step.",
    description: "Subtitle of /auth/error",
  },
  "auth.errorGeneric": {
    message:
      "The sign-in step expired or couldn't be completed. Start again from the sign-in page.",
    description:
      "/auth/error body when Kratos's error has no readable reason or the id is unknown",
  },
  "auth.errorBackToSignIn": {
    message: "Back to sign in",
    description: "/auth/error button to the sign-in page",
  },
  "auth.errorFlowExpired": {
    message:
      "That sign-in step took too long and expired. Start again from the sign-in page.",
    description: "/auth/error message for Kratos self_service_flow_expired",
  },
  "auth.errorCsrf": {
    message:
      "Your browser's security check didn't match — usually a second tab or cleared cookies. Start again from the sign-in page.",
    description: "/auth/error message for Kratos security_csrf_violation",
  },
  "auth.errorIdentityMismatch": {
    message:
      "That step belongs to a different account than the one signed in. Sign out, then start again.",
    description: "/auth/error message for Kratos security_identity_mismatch",
  },
  "auth.errorReturnToForbidden": {
    message: "The address to return to after signing in isn't allowed.",
    description:
      "/auth/error message for Kratos self_service_flow_return_to_forbidden",
  },
  "auth.accountDeletedTitle": {
    message: "Account deletion started",
    description: "Accepted account deletion terminal page title",
  },
  "auth.accountDeletedSubtitle": {
    message: "You have been signed out safely.",
    description: "Accepted account deletion terminal page subtitle",
  },
  "auth.accountDeletedStatus": {
    message:
      "Your workspaces and credentials are being removed. You can close this page; no further action is required.",
    description: "Accepted account deletion background completion status",
  },
  "auth.accountDeletedHome": {
    message: "Return to bex",
    description: "Accepted account deletion terminal page home link",
  },
  "auth.loggingOutTitle": {
    message: "Signing out...",
    description: "Logout page heading while the logout request is in flight",
  },
  "auth.loggingOutSubtitle": {
    message: "Ending your session, one moment.",
    description: "Logout page subtext while the logout request is in flight",
  },
  "auth.loggedOutTitle": {
    message: "Signed out",
    description: "Logout page heading once logout has completed",
  },
  "auth.loggedOutSubtitle": {
    message: "Redirecting to login…",
    description: "Logout page subtext once logout has completed",
  },
  "auth.logoutFailedTitle": {
    message: "Sign-out failed",
    description: "Logout page heading when the provider logout request failed",
  },
  "auth.logoutFailedSubtitle": {
    message:
      "We couldn't end your session. You may still be signed in — please try again.",
    description: "Logout page subtext when the provider logout request failed",
  },
  "auth.logoutRetry": {
    message: "Try again",
    description: "Logout page retry button after a failed sign-out",
  },
  "auth.logoutConfirmTitle": {
    message: "Sign out?",
    description:
      "Logout page heading on the confirmation screen (codex #12 CSRF logout fix)",
  },
  "auth.logoutConfirmSubtitle": {
    message: "Are you sure you want to end your session?",
    description: "Logout page subtext on the confirmation screen",
  },
  "auth.logoutConfirm": {
    message: "Sign out",
    description: "Logout page confirm button that triggers the actual logout",
  },
  "auth.logoutCancel": {
    message: "Cancel",
    description: "Logout page cancel button that returns to the dashboard",
  },
  "auth.logoutTitle": {
    message: "Sign out",
    description: "Logout page document title",
  },
  "auth.featureSecureTitle": {
    message: "Secure by default",
    description: "Auth hero feature bullet title",
  },
  "auth.featureSecureDescription": {
    message:
      "Sessions are managed by Ory Kratos — battle-tested identity infrastructure, not a hand-rolled auth system.",
    description: "Auth hero feature bullet description",
  },
  "auth.featureDashboardTitle": {
    message: "One dashboard for every service",
    description: "Auth hero feature bullet title",
  },
  "auth.featureDashboardDescription": {
    message:
      "Deploy, monitor, and manage everything running on bex from a single place.",
    description: "Auth hero feature bullet description",
  },
  "auth.featureOpenSourceTitle": {
    message: "Built in the open",
    description: "Auth hero feature bullet title",
  },
  "auth.featureOpenSourceDescription": {
    message: "bex is the open-source Render alternative.",
    description: "Auth hero feature bullet description",
  },
  "auth.consentTitle": {
    message: "Authorize access",
    description: "OAuth2 consent page hero title",
  },
  "auth.consentSubtitle": {
    message: "{client} is asking to act on your behalf in bex.",
    description: "OAuth2 consent page hero subtitle, names the OAuth client",
  },
  "auth.consentThirdPartyClient": {
    message: "{client} is not owned or operated by bex.",
    description:
      "Render's consent page: the warning under an app that is not bex's own",
  },
  "auth.consentPlatformClient": {
    message: "Approve only if you just started signing in from this app.",
    description:
      "In place of consentThirdPartyClient for bex's own apps. It never says the app is verified: another app can start this request",
  },
  "auth.consentDeviceLogin": {
    message:
      "Approve only if you just ran bex login or render login and this code matches the one in your terminal.",
    description:
      "Consent page card, a CLI sign-in: when to approve it. bex login and render login are commands, not translated. The code is shown below",
  },
  "auth.consentDeviceCode": {
    message: "Code of this sign-in",
    description:
      "Consent page, a CLI sign-in: label above the code to compare with the terminal's",
  },
  "auth.consentClientId": {
    message: "Client ID",
    description: "Label for the immutable OAuth client identifier",
  },
  "auth.consentRedirectOrigin": {
    message: "Authorization code destination",
    description: "Label for the origin that will receive the OAuth code",
  },
  "auth.consentNoRedirectOrigin": {
    message: "No redirect (device flow)",
    description: "Shown when an OAuth device flow has no redirect origin",
  },
  "auth.consentScopesTitle": {
    message: "It is requesting",
    description: "Heading above the list of requested OAuth scopes",
  },
  "auth.consentScopeOpenid": {
    message: "Confirm who you are",
    description: "Human description of the openid scope",
  },
  "auth.consentScopeOfflineAccess": {
    message: "Stay connected without asking you again (refresh token)",
    description: "Human description of the offline_access scope",
  },
  "auth.consentScopeProfile": {
    message: "Read your basic profile",
    description: "Human description of the profile scope",
  },
  "auth.consentScopeEmail": {
    message: "Read your email address",
    description: "Human description of the email scope",
  },
  "auth.consentScopeRead": {
    message: "Read ordinary workspace resources (services, logs, metrics)",
    description: "Human description of the bex.read OAuth capability",
  },
  "auth.consentScopeWrite": {
    message: "Change workspace resources (deploy, restart, create, delete)",
    description: "Human description of the bex.write OAuth capability",
  },
  "auth.consentScopeSensitive": {
    message:
      "Read secrets and connection strings (env vars, database URLs, files)",
    description: "Human description of the bex.sensitive OAuth capability",
  },
  "auth.consentScopeCloudAgents": {
    message:
      "Run cloud coding agents on your behalf (starts tasks that use compute, model credit and the workspace's agent secrets, and can push a branch)",
    description: "Human description of the bex.cloud_agents OAuth capability",
  },
  "auth.consentScopeApiCompat": {
    message: "Full control-plane access (legacy platform-client compatibility)",
    description: "Human description of the bex.api compatibility scope",
  },
  "auth.consentAudienceTitle": {
    message: "Where the token works",
    description: "Heading above the requested access-token audience",
  },
  "auth.consentRememberHint": {
    message:
      "Approving is remembered for an hour — after that this agent asks again.",
    description: "Consent page footnote about the remember window",
  },
  "auth.consentApprove": {
    message: "Approve",
    description: "OAuth2 consent page approve button",
  },
  "auth.consentDeny": {
    message: "Deny",
    description: "OAuth2 consent page deny button",
  },
  "auth.consentFailed": {
    message: "Something went wrong completing that. Try again.",
    description: "Consent page error banner after a failed accept/reject",
  },
  "auth.consentExpiredTitle": {
    message: "Authorization expired",
    description: "Consent page heading when there is no live consent request",
  },
  "auth.consentExpiredSubtitle": {
    message: "Start the connection again from the app that sent you here.",
    description:
      "Consent page subtext when there is no live consent request to decide",
  },
  "auth.consentExpiredAccountReady": {
    message:
      "Your account is ready, but the app's request has ended. Start the connection again from the app that sent you here.",
    description:
      'Subtext under "Authorization expired" on the login and sign-up pages for someone who is signed in: they often just finished signing up, and only the app\'s own sign-in is over',
  },
  "auth.consentInvalidRequestTitle": {
    message: "Invalid authorization request",
    description:
      "Consent page heading when the requesting client's authorization request fails a protocol check (PKCE or scope)",
  },
  "auth.consentPkceRequiredSubtitle": {
    message:
      "This app's request is missing required security parameters. Contact the app's developer.",
    description:
      "Consent page subtext when the authorization request lacks PKCE with S256",
  },
  "auth.consentScopeRequiredSubtitle": {
    message:
      "This app requested API access without specifying what it needs. It must request at least one of: {scopes}.",
    description:
      "Consent page subtext when an audience request lacks a granular capability scope (round-14 #1); {scopes} is the comma-separated list of accepted capability scopes",
  },
  "auth.consentUnavailableTitle": {
    message: "Authorization unavailable",
    description:
      "Consent page heading when the authorization provider is unreachable, misconfigured, or a headless accept failed",
  },
  "auth.consentUnavailableSubtitle": {
    message: "This should resolve shortly — try again in a moment.",
    description:
      "Consent page subtext when the authorization provider is unreachable, misconfigured, or a headless accept failed",
  },
  "auth.consentSwitchAccount": {
    message: "Sign out and use a different account",
    description:
      "Render's consent page: the button beside the signed-in account",
  },
  "auth.consentChooseAccountTitle": {
    message: "Choose an account",
    description:
      "Consent page step: heading when the client asked for a choice of account",
  },
  "auth.consentChooseAccountSubtitle": {
    message: "{client} gets access to the account you choose.",
    description:
      "Consent page step: who gets access to the chosen account; {client} is the app",
  },
  "auth.consentContinueAs": {
    message: "Continue as {email}",
    description:
      "Consent page step, and a sign-up in a browser that is signed in: keep the account this browser is signed in with; {email} is that account",
  },
  "auth.consentUseAnotherAccount": {
    message: "Use another account",
    description:
      "Consent page step, and a sign-up in a browser that is signed in: sign the browser out and sign in or up with another account",
  },
  "auth.consentWrongUserTitle": {
    message: "Signed in as the wrong account",
    description:
      "Consent page heading when the browser's session belongs to a different account than the one that started this authorization",
  },
  "auth.consentWrongUserSubtitle": {
    message:
      "This browser's session belongs to a different account than the one that started this authorization. Sign out and try again.",
    description:
      "Consent page subtext when the browser's session belongs to a different account than the one that started this authorization",
  },
  "auth.deviceSuccessTitle": {
    message: "Device connected",
    description: "Device authorization success page title",
  },
  "auth.deviceTitle": {
    message: "Connect a device",
    description: "Device verification route document title",
  },
  "auth.devicePairing": {
    message: "Checking your code…",
    description:
      "Device page subtitle while it pairs the code of a CLI sign-in, just before the consent page",
  },
  "auth.deviceContinue": {
    message: "Continue",
    description:
      "Device page: fallback button when the page does not move on by itself",
  },
  "auth.deviceExpiredTitle": {
    message: "Device code expired",
    description:
      "Device confirm page heading when there is no live device request",
  },
  "auth.deviceExpiredSubtitle": {
    message:
      "This page needs a device code, or the code has expired. Start sign-in again from your device.",
    description:
      "Device confirm page subtext when there is no live device request to confirm",
  },
  "auth.deviceUnavailableTitle": {
    message: "Device authorization unavailable",
    description:
      "Device confirm page heading when the authorization provider is unreachable or misconfigured",
  },
  "auth.deviceUnavailableSubtitle": {
    message: "This should resolve shortly — try again in a moment.",
    description:
      "Device confirm page subtext when the authorization provider is unreachable or misconfigured",
  },
  "auth.deviceRefusedTitle": {
    message: "Authorization refused",
    description:
      "Device confirm page heading when the device request names a client bex did not expect",
  },
  "auth.deviceRefusedSubtitle": {
    message:
      "This device request could not be verified. Start sign-in again from your device.",
    description:
      "Device confirm page subtext when the device request names a client bex did not expect",
  },
  "auth.deviceDeniedTitle": {
    message: "Sign-in not approved",
    description:
      "Heading after the person denied a CLI sign-in on the consent page",
  },
  "auth.deviceDeniedSubtitle": {
    message:
      "The device got no access to your account. The command in your terminal waits until the code expires; press Ctrl+C to stop it now.",
    description:
      "Subtext after the person denied a CLI sign-in on the consent page",
  },
  "auth.deviceSuccessSubtitle": {
    message: "Your browser authorization is complete.",
    description: "Device authorization success page subtitle",
  },
  "auth.deviceSuccessHint": {
    message: "Return to the app you're signing in to continue.",
    description: "Device authorization success page hint",
  },
  "auth.deviceSuccessWaiting": {
    message: "Waiting for browser authorization…",
    description:
      "Device success page terminal replica: the CLI line shown while it polls for tokens",
  },
  "auth.deviceSuccessDone": {
    message: "Authorization complete. You are signed in.",
    description:
      "Device success page terminal replica: the CLI success line (rendered after a ✓ glyph)",
  },
  "auth.deviceSuccessClose": {
    message: "You can close this tab.",
    description:
      "Device success page: follow-up sentence after the return-to-terminal hint",
  },
  "auth.deviceSuccessDashboard": {
    message: "Open the dashboard",
    description:
      "Device success page: quiet link to the dashboard home for users staying in the browser",
  },
  "auth.profileEmailLabel": {
    message: "Email",
    description:
      "Account settings profile form: the email field label (the identity schema title stays as Kratos uses it)",
  },
  "auth.profileEmailPlaceholder": {
    message: "Enter your email",
    description: "Account settings profile form: the email field placeholder",
  },
  "auth.profileNameLabel": {
    message: "Name",
    description:
      "Account settings profile form: the name field label (the identity schema title stays as Kratos uses it)",
  },
  "auth.profileNamePlaceholder": {
    message: "Enter your name",
    description: "Account settings profile form: the name field placeholder",
  },
  "auth.inputPlaceholder": {
    message: "Enter your {placeholder}",
    description:
      "Auth forms: the placeholder of a field with no wording of its own, e.g. the password; {placeholder} is the field's label",
  },
  "auth.showPassword": {
    message: "Show password",
    description:
      "Accessible name of the password field toggle while the password is hidden",
  },
  "auth.hidePassword": {
    message: "Hide password",
    description:
      "Accessible name of the password field toggle while the password is shown",
  },
  "auth.ssoMoreOptions": {
    message: "More options",
    description:
      "Login and sign-up: reveals the GitLab and Bitbucket sign-in buttons, as Render's More options does",
  },
  "auth.ssoContinueWith": {
    message: "Or continue with",
    description:
      "Login and sign-up: the divider between the email form and the social sign-in buttons below it, as Render's Or continue with",
  },
  "auth.emailChangeOff": {
    message: "Your email address can't be changed at the moment.",
    description:
      "Account settings: the line under the read-only email field, and the refusal of a request to change it (Kratos message 4100001)",
  },
  "auth.settingsGuardUnlinkRefused": {
    message:
      "You can't disconnect your Google account while you belong to a workspace that requires Google login. Leave these workspaces first: {workspaces}.",
    description:
      "Account settings refusal of disconnecting the Google account, or an unlink that does not name its provider (Kratos message 4100002), while the member belongs to a workspace that requires Google login; {workspaces} is the list of those workspaces (w7/m465, w7/085)",
  },
  "auth.settingsGuardLinkUnverified": {
    message:
      "Verify your email address before you connect another way to sign in.",
    description:
      "Account settings refusal of linking GitHub, Google or another sign-in provider while the account's email address is unverified (Kratos message 4100004)",
  },
  "auth.providerEmailUnverified": {
    message:
      "That account's email address isn't verified. Verify it with the provider and try again, or sign up with your email address.",
    description:
      "Sign-up through GitHub or another provider whose account email is not verified there (bex message 4100007)",
  },
  "auth.submitThrottled": {
    message: "Too many attempts. Please try again in a few minutes.",
    description:
      "Sign-in, sign-up, recovery and verification: the form's message when the edge refuses a submit past its per-client budget (Traefik's 429, bex message 4100003), as Render's \"Too many attempts. Please try again in a few minutes.\" (w7/m1091)",
  },
  "auth.submitUnanswered": {
    message: "No answer came back. Please try again in a moment.",
    description:
      "Sign-in, sign-up with its password step, recovery and verification: the form's message when nobody answered a submit in time (bex message 4100008). The submit may have done its work, so it must not say that it failed",
  },
  "auth.signedInMeanwhile": {
    message: "This browser is already signed in. Please reload the page.",
    description:
      "Sign-in and sign-up: the form's message when Kratos takes no submit because the browser was signed in meanwhile, in another tab (bex message 4100009). Shown when the page cannot name the account",
  },
  "auth.securityKeyNameMissing": {
    message: "Please enter the name of the security key and try again.",
    description:
      'Account settings: the refusal of a new security key without a name (Kratos message 4000002), under the field that Ory Elements labels "Name of the security key"; it calls the field what that label does (w28-routine/014)',
  },
  "auth.accountTwoFactorRequiredTitle": {
    message: "2FA required",
    description: "Account settings heading for a two-factor requirement",
  },
  "auth.accountTwoFactorRequiredBody": {
    message: "Enable two-factor authentication to access your teams: {teams}",
    description:
      "Account settings warning for an unenrolled member. {teams} lists requiring teams.",
  },
  "auth.accountTwoFactorMoreTeams": {
    message: "{teams}, +{count} more…",
    description:
      "The {teams} of the two-factor warning past three: {teams} is the first three names, {count} how many more require it.",
  },
  "auth.accountTwoFactorSetup": {
    message: "Enable Two-Factor Authentication",
    description: "Account settings action that jumps to two-factor enrollment",
  },
};

export default enAuth;

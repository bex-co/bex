import type { TranslationEntry } from "@/i18n";

const enOrganizations: Record<string, TranslationEntry> = {
  "organizations.switcherOrganization": {
    message: "Organization",
    description:
      "Workspace switcher: the sublabel under an organization's name, which opens the org's Workspaces page",
  },
  "organizations.navLabel": {
    message: "Organization pages",
    description:
      "Accessible name of the org page navigation (Workspaces, Members, Settings)",
  },
  "organizations.navWorkspaces": {
    message: "Workspaces",
    description: "Org page navigation: the Workspaces page",
  },
  "organizations.navMembers": {
    message: "Members",
    description: "Org page navigation: the Members page",
  },
  "organizations.navSettings": {
    message: "Settings",
    description: "Org page navigation: the Settings page",
  },
  "organizations.untitled": {
    message: "Organization",
    description: "Org page title when the organization could not be read",
  },
  "organizations.workspacesTitle": {
    message: "Organization Workspaces",
    description: "Document title of the org's Workspaces page",
  },
  "organizations.membersTitle": {
    message: "Organization Members",
    description: "Document title of the org's Members page",
  },
  "organizations.settingsTitle": {
    message: "Organization Settings",
    description: "Document title of the org's Settings page",
  },
  "organizations.workspacesDescription": {
    message:
      "An organization holds unlimited workspaces, each on the organization's plan at no additional cost.",
    description:
      "Org Workspaces page header description (Render's organizations doc)",
  },
  "organizations.membersDescription": {
    message:
      "Owners manage the organization, Members join its workspaces, and Guests reach a single workspace.",
    description: "Org Members page header description",
  },
  "organizations.settingsDescription": {
    message: "The organization's name and its audit log.",
    description: "Org Settings page header description",
  },
  "organizations.roleOwner": {
    message: "Owner",
    description: "Org role: Owner (Render's Org Owner)",
  },
  "organizations.roleMember": {
    message: "Member",
    description: "Org role: Member (a standard org member)",
  },
  "organizations.roleGuest": {
    message: "Guest",
    description: "Org role: Guest (reaches a single workspace)",
  },
  "organizations.notFoundTitle": {
    message: "Organization not found",
    description: "Org pages: ORGANIZATION_NOT_FOUND state title",
  },
  "organizations.notFoundBody": {
    message: "It doesn't exist, or you're not one of its members.",
    description: "Org pages: ORGANIZATION_NOT_FOUND state body",
  },
  "organizations.errorTitle": {
    message: "Couldn't load the organization",
    description: "Org pages: read failure state title",
  },
  "organizations.errorBody": {
    message: "Try again in a moment.",
    description: "Org pages: read failure state body",
  },

  "organizations.workspacesCardTitle": {
    message: "Workspaces",
    description: "Org Workspaces page: the workspace list card title",
  },
  "organizations.workspacesCardDescription": {
    message:
      "Any Member can join a Public workspace. An Invite-only workspace takes an invite from one of its admins.",
    description: "Org Workspaces page: the workspace list card description",
  },
  "organizations.colWorkspace": {
    message: "Workspace",
    description: "Org workspace table column: the workspace name",
  },
  "organizations.colPrivacy": {
    message: "Privacy",
    description: "Org workspace table column: Public or Invite-only",
  },
  "organizations.primary": {
    message: "Primary",
    description:
      "Badge on the org's primary workspace (the one that holds the org's plan and billing)",
  },
  "organizations.workspacesEmptyTitle": {
    message: "No workspaces to show",
    description: "Org Workspaces page: empty list title",
  },
  "organizations.workspacesEmptyBody": {
    message: "Workspaces you can see in this organization appear here.",
    description: "Org Workspaces page: empty list body",
  },
  "organizations.open": {
    message: "Open",
    description:
      "Org workspace row action: switch to a workspace the caller belongs to",
  },
  "organizations.join": {
    message: "Join",
    description:
      "Org workspace row action: a Member or Owner adds themselves to a Public workspace (Developer role)",
  },
  "organizations.joinAsAdmin": {
    message: "Join as admin",
    description:
      "Org workspace row action: an Owner adds themselves to any org workspace as admin",
  },
  "organizations.joined": {
    message: "You joined {workspace}.",
    description: "Toast after joining a Public workspace",
  },
  "organizations.joinedAsAdmin": {
    message: "You're now an admin of {workspace}.",
    description: "Toast after an Owner joins a workspace as admin",
  },
  "organizations.joinFailed": {
    message: "Couldn't join {workspace}.",
    description: "Toast when joining a workspace failed for no stated reason",
  },
  "organizations.newWorkspace": {
    message: "New Workspace",
    description:
      "Org Workspaces page: the Owner's link to /organization/<id>/new/workspace (Render: + New Workspace)",
  },
  "organizations.createDescription": {
    message:
      "You become its first admin and can start creating services right away.",
    description: "Create org workspace page description",
  },
  "organizations.fieldName": {
    message: "Name",
    description: "Create workspace / rename organization: the name field label",
  },
  "organizations.fieldOrganization": {
    message: "Organization",
    description:
      "Create org workspace page: the read-only organization field label",
  },
  "organizations.fieldPrivacy": {
    message: "Privacy",
    description: "Create org workspace page: the privacy choice's legend",
  },
  "organizations.planIncluded": {
    message: "Included in your organization's plan",
    description:
      "Create org workspace page: the new workspace takes the org's plan, no price and no payment step",
  },
  "organizations.planIncludedDetail": {
    message: "{plan} plan, at no additional cost",
    description:
      "Create org workspace page: the org's plan name under 'Included in your organization's plan'",
  },
  "organizations.createSubmit": {
    message: "Create Workspace",
    description: "Create org workspace page: submit button (Render's label)",
  },
  "organizations.createOwnerOnlyTitle": {
    message: "Only Owners can create workspaces",
    description:
      "Create org workspace page: heading shown to Members and Guests",
  },
  "organizations.createOwnerOnlyBody": {
    message:
      "Ask an organization Owner to create a workspace in this organization.",
    description:
      "Create org workspace page: explanation shown to Members and Guests",
  },
  "organizations.backToWorkspaces": {
    message: "Back to Workspaces",
    description:
      "Create org workspace page: link back to the org Workspaces list",
  },
  "organizations.cancel": {
    message: "Cancel",
    description: "Org dialogs: cancel button",
  },
  "organizations.workspaceCreated": {
    message: "Created {workspace}.",
    description: "Toast after creating an org workspace",
  },
  "organizations.createFailed": {
    message: "Couldn't create the workspace.",
    description: "Create org workspace: failure with no stated reason",
  },

  "organizations.membersCardTitle": {
    message: "Members",
    description: "Org Members page: the member list card title",
  },
  "organizations.membersCardDescription": {
    message:
      "Everyone in the organization and their organization role. Workspace roles are set in each workspace.",
    description: "Org Members page: the member list card description",
  },
  "organizations.colMember": {
    message: "Member",
    description: "Org member table column: the person",
  },
  "organizations.colRole": {
    message: "Role",
    description: "Org member table column: the org role",
  },
  "organizations.guestWorkspace": {
    message: "Workspace: {workspace}",
    description: "Org member table: the one workspace a Guest belongs to",
  },
  "organizations.guestNoWorkspace": {
    message: "Not in a workspace yet",
    description: "Org member table: a Guest who belongs to no workspace",
  },
  "organizations.removeTitle": {
    message: "Remove this member?",
    description: "Org member remove confirmation title",
  },
  "organizations.removed": {
    message: "Removed {identity} from this organization.",
    description: "Toast after removing an org member",
  },
  "organizations.removeFailed": {
    message:
      "We weren’t able to remove {identity} from this organization. Try again?",
    description: "Org member removal failure with no stated reason",
  },
  "organizations.roleChanged": {
    message: "{identity} is now {role}.",
    description: "Toast after changing an org member's role",
  },
  "organizations.roleChangeFailed": {
    message: "Couldn't change the role.",
    description: "Org role change failure with no stated reason",
  },
  "organizations.membersForbiddenTitle": {
    message: "Members are hidden from Guests",
    description:
      "Org Members page: a Guest's state (the API answers FORBIDDEN)",
  },
  "organizations.membersForbiddenBody": {
    message:
      "Only Owners and Members of the organization can see who belongs to it.",
    description: "Org Members page: a Guest's state body",
  },
  "organizations.membersErrorTitle": {
    message: "Couldn't load the members",
    description: "Org Members page: read failure title",
  },
  "organizations.invite": {
    message: "Invite",
    description: "Org Members page: the Owner's invite button",
  },
  "organizations.inviteTitle": {
    message: "Invite team members to {organization}",
    description:
      "Org invite dialog title, naming the organization (Render's words)",
  },
  "organizations.inviteDescription": {
    message: "Pending invites expire in 7 days.",
    description:
      "Invite dialog description: how long a pending invite lasts (Render's words)",
  },
  "organizations.fieldEmail": {
    message: "Email address",
    description: "Org invite dialog: email field label",
  },
  "organizations.fieldEmailInvalid": {
    message: "Please enter a valid email address",
    description:
      "Invite dialog: an entered address is malformed (Render's words)",
  },
  "organizations.fieldRole": {
    message: "Role",
    description: "Org invite dialog: role field label",
  },
  "organizations.inviteSubmit": {
    message: "Send invite",
    description: "Org invite dialog: submit button",
  },
  "organizations.inviteFailed": {
    message:
      "We’re sorry. We weren’t able to send these invitation(s). Try again?",
    description:
      "Invite dialog: nothing went out and the server gave no usable reason (Render's words)",
  },
  "organizations.pendingTitle": {
    message: "Pending invites",
    description: "Org Members page: the Pending invites tab (Render's words)",
  },
  "organizations.colEmail": {
    message: "Email",
    description: "Org pending invite table column: the invitee's email",
  },

  "organizations.nameTitle": {
    message: "Organization name",
    description: "Org Settings page: the name card title",
  },
  "organizations.nameDescription": {
    message: "Shown in the workspace dropdown to everyone in the organization.",
    description: "Org Settings page: the name card description",
  },
  "organizations.nameSave": {
    message: "Save",
    description: "Org Settings page: save the new name",
  },
  "organizations.nameSaved": {
    message: "Renamed the organization to {name}.",
    description: "Toast after renaming the org",
  },
  "organizations.renameFailed": {
    message: "Couldn't rename the organization.",
    description: "Org rename failure with no stated reason",
  },
  "organizations.nameOwnerOnly": {
    message: "Only Owners can rename the organization.",
    description:
      "Org Settings page: why the name is read-only for a Member or Guest",
  },
  "organizations.auditTitle": {
    message: "Audit Logs",
    description:
      "Org Settings page: the audit log section title (Render's label)",
  },
  "organizations.auditDescription": {
    message:
      "Export the organization's own events, such as members, workspaces and settings, as CSV. They are not in any workspace's log, and each export spans at most {days} days.",
    description: "Org Settings page: the audit log section description",
  },

  "organizations.errorNotFound": {
    message:
      "This organization doesn't exist, or you're not one of its members.",
    description: "ORGANIZATION_NOT_FOUND refusal",
  },
  "organizations.errorForbidden": {
    message: "You don't have permission to do that in this organization.",
    description: "FORBIDDEN refusal of an org action",
  },
  "organizations.errorLastOwner": {
    message:
      "An organization needs at least one Owner. Make someone else an Owner first.",
    description: "ORGANIZATION_LAST_OWNER refusal",
  },
  "organizations.errorMemberLastAdmin": {
    message:
      "They're the last admin of {workspace}. Make someone else its admin first.",
    description: "ORGANIZATION_MEMBER_LAST_ADMIN refusal, naming the workspace",
  },
  "organizations.errorAlreadyMember": {
    message: "That person is already in the organization.",
    description: "ORGANIZATION_ALREADY_MEMBER refusal of an org invite",
  },
  "organizations.errorGuestSingleWorkspace": {
    message:
      "A Guest belongs to one workspace of the organization. Make them a Member to give them more.",
    description: "ORGANIZATION_GUEST_SINGLE_WORKSPACE refusal",
  },
  "organizations.errorOwnRole": {
    message:
      "You can't change your own organization role. Ask another Owner to change it.",
    description: "CANNOT_CHANGE_OWN_ROLE refusal",
  },
  "organizations.errorRemoveSelf": {
    message: "You can't remove yourself from the organization.",
    description: "CANNOT_REMOVE_SELF refusal",
  },
  "organizations.errorInvalidPrivacy": {
    message: "Choose Public or Invite-only.",
    description: "INVALID_PRIVACY refusal",
  },
  "organizations.securityTitle": {
    message: "Security",
    description:
      "Org Settings page: title of the login requirements card (Render's section name, where it puts Require Login Method; w7/m466)",
  },
  "organizations.securityDescription": {
    message:
      "Configure additional security measures for all members in this organization.",
    description: "Org Settings page: what the Security card's settings do",
  },
  "organizations.securityOwnerOnly": {
    message: "Only Owners can change these settings.",
    description:
      "Org Settings page: why the Security settings are read-only for a Member or Guest",
  },
  "organizations.securityEdit": {
    message: "Edit",
    description:
      "Org Settings → Security: the ghost button with a pencil that starts editing a setting (Render's)",
  },
  "organizations.securitySave": {
    message: "Save",
    description:
      "Org Settings → Security: the button that saves a setting being edited (Render's)",
  },
  "organizations.loginMethodTitle": {
    message: "Enforce Login Method",
    description:
      "Org Settings → Security: heading of the login-method setting (Render's)",
  },
  "organizations.loginMethodDescription": {
    message: "Require members to log in using one of the selected methods.",
    description:
      "Org Settings → Security: what the login-method setting does (Render's)",
  },
  "organizations.loginMethodsLabel": {
    message: "Login methods",
    description:
      "Org Settings → Security: the hidden label of the login-method checkboxes (Render's)",
  },
  "organizations.loginMethodOptionPassword": {
    message: "Email and password",
    description:
      "Org Settings → Security: the checkbox that allows email and password sign-ins (Render's)",
  },
  "organizations.loginMethodOptionGoogle": {
    message: "Sign in with Google",
    description:
      "Org Settings → Security: the checkbox that allows Google sign-ins (Render's)",
  },
  "organizations.loginMethodLabelNone": {
    message: "Any enabled login method",
    description:
      "Org Settings → Security: the name of an empty login-method selection, used inside other sentences (Render's)",
  },
  "organizations.loginMethodLabelPassword": {
    message: "email and password",
    description:
      "Org Settings → Security: the name of the email-and-password selection, used inside sentences such as 'Require {label}' and '{label} is now required.' (Render's, lowercase as Render writes it)",
  },
  "organizations.loginMethodLabelGoogle": {
    message: "Google",
    description:
      "Org Settings → Security: the name of the Google-only selection, used inside sentences such as 'Require {label}' (Render's)",
  },
  "organizations.loginMethodLabelPasswordGoogle": {
    message: "password or Sign in with Google",
    description:
      "Org Settings → Security: the name of the email-and-password-or-Google selection, used inside sentences such as 'Require {label}' (Render's)",
  },
  "organizations.loginMethodRequireTitle": {
    message: "Require {label}",
    description:
      "Title and confirm button of the dialog before an Owner requires a login method; {label} is the selection's name (Render's)",
  },
  "organizations.loginMethodRequireImpact": {
    message:
      "Requiring {label} will cause some members to lose access to your organization.",
    description:
      "The require dialog's description when someone would lose access; {label} is the selection's name (Render's)",
  },
  "organizations.loginMethodRequireImpactKeys": {
    message:
      "Their API keys will also be disabled, causing disruption to services that rely on them.",
    description:
      "Second sentence of the require dialog's description when API keys would stop working (Render's)",
  },
  "organizations.loginMethodRequireNoImpact": {
    message:
      "Members in your organization will be required to sign in with {label}.",
    description:
      "The require dialog's description when nobody would lose access, or while the check loads; {label} is the selection's name (Render's)",
  },
  "organizations.loginMethodImpactSummary": {
    message: "Summary",
    description:
      "The require dialog: the first tab of who would be affected (Render's)",
  },
  "organizations.loginMethodImpactMembersTab": {
    message: "Members ({total})",
    description:
      "The require dialog: the tab listing members who would need to sign in again (Render's; {total} is the number shown in brackets, not a counted noun)",
  },
  "organizations.loginMethodImpactApiKeysTab": {
    message: "API keys ({total})",
    description:
      "The require dialog: the tab listing API keys that would stop working (Render's; {total} is the number shown in brackets, not a counted noun)",
  },
  "organizations.loginMethodImpactSshKeysTab": {
    message: "SSH keys ({total})",
    description:
      "The require dialog: the tab listing SSH keys that would stop working (bex's, beside Render's API keys tab; {total} is the number shown in brackets, not a counted noun)",
  },
  "organizations.loginMethodImpactHeading": {
    message: "Impact of enforcing {label}",
    description:
      "The require dialog's Summary tab: heading over the counts; {label} is the selection's name (Render's)",
  },
  "organizations.loginMethodImpactReauth": {
    message: "Members will need to re-authenticate with SSO",
    description:
      "The Summary tab: the row counting members who would need to sign in again (Render's words, SSO included)",
  },
  "organizations.loginMethodImpactApiKeys": {
    message: "API keys will be <critical>disabled</critical>",
    description:
      "The Summary tab: the row counting API keys that would stop working (Render's)",
  },
  "organizations.loginMethodImpactSshKeys": {
    message: "SSH keys will be <critical>disabled</critical>",
    description:
      "The Summary tab: the row counting SSH keys that would stop working (bex's, beside Render's API keys row)",
  },
  "organizations.loginMethodImpactKeysWarning": {
    message:
      "API calls using these API keys will fail while they are disabled.",
    description:
      "The require dialog: the warning under the Summary and API keys tabs (Render's)",
  },
  "organizations.loginMethodImpactMembersIntro": {
    message:
      "These members will need to re-authenticate with SSO to access to your organization and its resources.",
    description:
      "The Members tab: the sentence over the table (Render's words, as Render writes them)",
  },
  "organizations.loginMethodImpactApiKeysIntro": {
    message:
      "These API keys will be <critical>disabled</critical> until the owner re-authenticates using SSO.",
    description: "The API keys tab: the sentence over the table (Render's)",
  },
  "organizations.loginMethodImpactSshKeysIntro": {
    message:
      "These SSH keys will be <critical>disabled</critical> until their owner signs in with a required method and adds them again.",
    description: "The SSH keys tab: the sentence over the table (bex's)",
  },
  "organizations.loginMethodImpactColEmail": {
    message: "Email",
    description: "The Members tab: the table's column (Render's)",
  },
  "organizations.loginMethodImpactColApiKeyOwner": {
    message: "API key owner",
    description:
      "The API keys tab: the column naming who created each key (Render's)",
  },
  "organizations.loginMethodImpactColSshKeyOwner": {
    message: "SSH key owner",
    description: "The SSH keys tab: the column naming whose key it is (bex's)",
  },
  "organizations.loginMethodImpactColLastUsed": {
    message: "Last used",
    description:
      "The API keys tab: the column of when each key was last used (Render's)",
  },
  "organizations.loginMethodImpactColKeyName": {
    message: "Name",
    description: "The SSH keys tab: the column of each key's name",
  },
  "organizations.sudoPrompt": {
    message: "Type {phrase} below to confirm.",
    description:
      "Org Settings → Security dialogs: the instruction over the type-to-confirm field; {phrase} is the English sudo phrase, shown in bold (Render's)",
  },
  "organizations.loginMethodAllowAnyTitle": {
    message: "Allow any login method",
    description:
      "Title and confirm button of the dialog before an Owner stops requiring a login method (Render's)",
  },
  "organizations.loginMethodAllowAnyBody": {
    message:
      "Members in your organization will no longer be required to sign in with {label}.",
    description:
      "The allow-any dialog's description; {label} is the saved selection's name (Render's)",
  },
  "organizations.securityCloseModal": {
    message: "Close modal",
    description:
      "Accessible label of the corner close button in organization Security dialogs",
  },
  "organizations.loginMethodSignInTitle": {
    message: "Sign in with {label}",
    description:
      "Title and button of the dialog when an Owner who is not signed in with Google tries to require it; {label} is 'Google' (Render's)",
  },
  "organizations.loginMethodSignInBody": {
    message:
      "You cannot enforce single sign-on for your organization until you’ve signed in with {label}.",
    description:
      "The sign-in dialog's description; {label} is 'Google' (Render's)",
  },
  "organizations.loginMethodRequiredToast": {
    message: "{label} is now required.",
    description:
      "Toast after an Owner requires a login method; {label} is the selection's name, lowercase as Render writes it (Render's)",
  },
  "organizations.loginMethodNoLongerRequiredToast": {
    message: "{label} is no longer required.",
    description:
      "Toast after an Owner allows any login method again; {label} is the previous selection's name (Render's)",
  },
  "organizations.loginMethodError": {
    message:
      "We weren’t able to update the required authentication method for your organization. Try again?",
    description:
      "The failure line of a login-method change, in the dialog and under the section (Render's)",
  },
  "organizations.loginMethodErrorOwnerNotSignedIn": {
    message:
      "Sign in with {label} before requiring it in this organization, or you would lock yourself out.",
    description:
      "Refusal for code WORKSPACE_LOGIN_METHOD_ADMIN_NOT_SIGNED_IN: the acting Owner's own sign-in is not one of the methods; {label} is the selection's name (bex's)",
  },
  "organizations.loginMethodErrorUnavailable": {
    message:
      "Login method enforcement is unavailable: this installation can't check how members sign in.",
    description:
      "Refusal for codes WORKSPACE_LOGIN_METHOD_UNAVAILABLE and WORKSPACE_GOOGLE_LOGIN_UNAVAILABLE (bex's)",
  },
  "organizations.loginMethodErrorPlan": {
    message:
      "Your organization's plan doesn't include login method enforcement.",
    description:
      "Refusal for code PLAN_FEATURE_REQUIRED on the login-method setting (bex's)",
  },
  "organizations.twoFactorTitle": {
    message: "Enforce Two-Factor Authentication (2FA)",
    description:
      "Org Settings → Security: heading of the 2FA setting (Render's)",
  },
  "organizations.twoFactorDescription": {
    message:
      "Choose whether members are required to log in with a second form of authentication.",
    description:
      "Org Settings → Security: what the 2FA setting does (Render's)",
  },
  "organizations.twoFactorSelectLabel": {
    message: "Require two-factor authentication",
    description:
      "Org Settings → Security: the hidden label of the 2FA dropdown (Render's)",
  },
  "organizations.twoFactorSelectPlaceholder": {
    message: "Select an option",
    description:
      "Org Settings → Security: the 2FA dropdown with nothing chosen (Render's)",
  },
  "organizations.twoFactorChoiceNone": {
    message: "Do not enforce 2FA",
    description:
      "Org Settings → Security: the 2FA dropdown's choice that does not require 2FA (Render's)",
  },
  "organizations.twoFactorChoiceEveryone": {
    message: "Enforce 2FA for all users",
    description:
      "Org Settings → Security: the 2FA dropdown's choice that requires 2FA of everyone (Render's)",
  },
  "organizations.twoFactorEnforceTitle": {
    message: "Enforce two-factor authentication",
    description:
      "Title and confirm button of the dialog before an Owner requires 2FA (Render's)",
  },
  "organizations.twoFactorEnforceBody": {
    message:
      "Members will lose access to your organization and its resources until they enable two-factor authentication.",
    description: "The enforce-2FA dialog's description (Render's)",
  },
  "organizations.twoFactorNeededTitle": {
    message: "You do not have two-factor authentication enabled",
    description:
      "Title of the dialog when an Owner without 2FA tries to require it (Render's)",
  },
  "organizations.twoFactorNeededBody": {
    message:
      "You cannot enforce two-factor authentication for your organization until you’ve enabled it for yourself.",
    description: "The 2FA-needed dialog's description (Render's)",
  },
  "organizations.twoFactorEnforcedToast": {
    message: "Enforcing two-factor authentication.",
    description: "Toast after an Owner requires 2FA (Render's)",
  },
  "organizations.twoFactorAllowedToast": {
    message: "Allowing sign-in without two-factor authentication.",
    description: "Toast after an Owner stops requiring 2FA (Render's)",
  },
  "organizations.twoFactorError": {
    message:
      "We weren’t able to update the two-factor authentication settings for your organization. Try again?",
    description:
      "The failure line of a 2FA change, under the section (Render's)",
  },
  "organizations.auditNoPermission": {
    message: "You do not have permission to perform this action.",
    description:
      "Org Settings → Audit Logs: what a Member or Guest reads in place of the CSV export (Render's text)",
  },
  "organizations.auditKeysTitle": {
    message: "Audit Log API Keys",
    description:
      "Org Settings → Audit Logs: the API keys section heading (Render's)",
  },
  "organizations.auditKeysDescription": {
    message:
      "Create API keys with read-only access to all Audit Logs across this organization and its workspaces.",
    description:
      "Org Settings → Audit Logs: the API keys section description (Render's)",
  },
  "organizations.auditKeysCreate": {
    message: "Create API key",
    description:
      "Org Settings → Audit Logs: the button that opens the create dialog",
  },
  "organizations.auditKeysNoPermission": {
    message:
      "You do not have permission to manage this organization's API keys.",
    description:
      "Org Settings → Audit Logs: what a Member or Guest reads under the disabled Create API key button (Render's text)",
  },
  "organizations.auditKeysLoading": {
    message: "Loading API keys…",
    description: "Org Settings → Audit Logs: while the org's API keys load",
  },
  "organizations.auditKeysLoadFailed": {
    message: "Unable to load your organization's API keys.",
    description:
      "Org Settings → Audit Logs: the org's API keys could not be read",
  },
  "organizations.auditKeysRetry": {
    message: "Retry",
    description:
      "Org Settings → Audit Logs: reload the org's API keys after a failure",
  },
  "organizations.auditKeysEmpty": {
    message: "No provisioned API keys.",
    description: "Org Settings → Audit Logs: the org has no API keys",
  },
  "organizations.auditKeysColName": {
    message: "Name",
    description: "Org API keys table: the key's name column",
  },
  "organizations.auditKeysColKey": {
    message: "Key",
    description:
      "Org API keys table: the key's id column, shown truncated as Render's key prefix",
  },
  "organizations.auditKeysColCreated": {
    message: "Created",
    description: "Org API keys table: when the key was created",
  },
  "organizations.auditKeysColLastUsed": {
    message: "Last used",
    description: "Org API keys table: when the key was last used",
  },
  "organizations.auditKeysNeverUsed": {
    message: "Never",
    description: "Org API keys table: a key that has not been used",
  },
  "organizations.auditKeysActions": {
    message: "Actions for {label}",
    description: "Accessible name of an org API key row's actions menu",
  },
  "organizations.auditKeysRevoke": {
    message: "Revoke",
    description: "Org API key row menu: revoke the key",
  },
  "organizations.auditKeysRevokeTitle": {
    message: "Revoke API key",
    description: "Org API key revoke confirmation: title",
  },
  "organizations.auditKeysRevokeBody": {
    message:
      "“{label}” will no longer be able to access your organization's Audit Logs.",
    description:
      "Org API key revoke confirmation: what revoking does (Render's text)",
  },
  "organizations.auditKeysRevokeCancel": {
    message: "Cancel",
    description: "Org API key revoke confirmation: cancel",
  },
  "organizations.auditKeysRevokeConfirm": {
    message: "Revoke API key",
    description: "Org API key revoke confirmation: confirm",
  },
  "organizations.auditKeysRevokeFailed": {
    message: "Unable to revoke your API key. Please try again.",
    description: "Org API key revoke failed",
  },
  "organizations.auditKeysCreateTitle": {
    message: "Create an API key",
    description: "Org API key create dialog: title before the key exists",
  },
  "organizations.auditKeysCreatedTitle": {
    message: "API key created",
    description: "Org API key create dialog: title once the key exists",
  },
  "organizations.auditKeysCreateHint": {
    message: "Give your API key a unique name, like “agent” or “laptop”.",
    description: "Org API key create dialog: the name hint (Render's text)",
  },
  "organizations.auditKeysNameLabel": {
    message: "API key name",
    description: "Org API key create dialog: the name field's label",
  },
  "organizations.auditKeysNamePlaceholder": {
    message: "name",
    description: "Org API key create dialog: the name field's placeholder",
  },
  "organizations.auditKeysGenerate": {
    message: "Generate API key",
    description: "Org API key create dialog: submit",
  },
  "organizations.auditKeysClose": {
    message: "Close",
    description: "Org API key create dialog: close before a key exists",
  },
  "organizations.auditKeysDone": {
    message: "Done",
    description: "Org API key create dialog: close once the key is shown",
  },
  "organizations.auditKeysSaveNow": {
    message: "Save this API key now. You won’t be able to see it again.",
    description:
      "Org API key create dialog: the key is shown only once (Render's text)",
  },
  "organizations.auditKeysKeyLabel": {
    message: "API key",
    description: "Org API key create dialog: the label of the new key's field",
  },
  "organizations.auditKeysCopy": {
    message: "Copy API key",
    description: "Org API key create dialog: copy the new key",
  },
  "organizations.auditKeysCopied": {
    message: "Copied",
    description: "Org API key create dialog: the key was copied",
  },
  "organizations.auditKeysCopyFailed": {
    message: "Couldn't copy the key.",
    description: "Org API key create dialog: copying the key failed",
  },
  "organizations.auditKeysCreateFailed": {
    message: "Unable to create your API key. Please try again.",
    description: "Org API key create failed",
  },
  "organizations.auditKeysTooMany": {
    message: "You have created too many keys. Please try again later.",
    description: "Org API key create refused: too many keys (Render's text)",
  },
  "organizations.memberActions": {
    message: "Actions for {identity}",
    description: "Accessible name of an org member row's actions menu",
  },
  "organizations.viewDetails": {
    message: "View details",
    description: "Org member row menu: open the member's details",
  },
  "organizations.removeMemberItem": {
    message: "Remove member",
    description: "Org member row menu: remove the member from the org",
  },
  "organizations.membersTab": {
    message: "Members",
    description:
      "Org Members page: the tab listing the members (Render's words)",
  },
  "organizations.colInviteExpiry": {
    message: "Invite expiry",
    description:
      "Org Pending invites table column: when the invite lapses, or lapsed (Render's words)",
  },
  "organizations.inviteActions": {
    message: "Actions for {email}",
    description: "Accessible name of an org pending invite row's actions menu",
  },
  "organizations.cancelInvite": {
    message: "Cancel invite",
    description:
      "Org pending invite row menu item and the Cancel invite dialog's confirm button (Render's words)",
  },
  "organizations.cancelInviteTitle": {
    message: "Cancel invite?",
    description: "Title of Render's dialog cancelling a pending org invite",
  },
  "organizations.cancelInviteBody": {
    message:
      "If you cancel the invite sent to <b>{email}</b> they will no longer be able to join your organization.",
    description:
      "Cancel invite dialog body; <b> wraps the invitee's email (Render's words)",
  },
  "organizations.inviteCanceled": {
    message: "Canceled invite for {email}.",
    description: "Toast after cancelling an org invite (Render's words)",
  },
  "organizations.cancelInviteFailed": {
    message: "We weren’t able to cancel the invite for {email}. Try again?",
    description:
      "Cancel invite dialog: the cancellation failed with no stated reason (Render's words)",
  },
  "organizations.promoteItem": {
    message: "Promote to owner",
    description:
      "Org member row menu: make the member an Owner, after Render's dialog (Render's words)",
  },
  "organizations.demoteItem": {
    message: "Demote from owner",
    description:
      "Org member row menu: make an Owner a Member, at once as on Render (Render's words)",
  },
  "organizations.makeGuestItem": {
    message: "Make guest",
    description:
      "Org member row menu: make a Member a Guest, who reaches a single workspace (bex's own item)",
  },
  "organizations.makeMemberItem": {
    message: "Make member",
    description: "Org member row menu: make a Guest a Member (bex's own item)",
  },
  "organizations.promoteTitle": {
    message: "Promote this member?",
    description: "Title of Render's dialog promoting an org member to Owner",
  },
  "organizations.promoteDescription": {
    message: "Confirm you want to promote <who>{identity}</who>",
    description:
      "Promote dialog description; <who> wraps the member's name, drawn with their avatar (Render's words)",
  },
  "organizations.promoteBody": {
    message:
      "Promoting <b>{identity}</b> to <b>Owner</b> will give them access to sensitive organization information.",
    description:
      "Promote dialog body; <b> wraps the member's email and the role (Render's words)",
  },
  "organizations.promoteConfirm": {
    message: "Promote to Owner",
    description: "Promote dialog confirm button (Render's words)",
  },
  "organizations.promoted": {
    message: "Promoted {identity} to Owner.",
    description:
      "Toast after promoting an org member to Owner (Render's words)",
  },
  "organizations.promoteFailed": {
    message: "We weren’t able to promote {identity} to Owner. Try again?",
    description:
      "Toast when promoting an org member to Owner failed with no stated reason (Render's words)",
  },
  "organizations.demoted": {
    message: "Demoted {identity} from Owner.",
    description: "Toast after demoting an org Owner to Member (Render's words)",
  },
  "organizations.demoteFailed": {
    message: "We weren’t able to demote {identity} from Owner. Try again?",
    description:
      "Toast when demoting an org Owner failed with no stated reason (Render's words)",
  },
  "organizations.removeDescription": {
    message: "Confirm you want to remove <who>{identity}</who>",
    description:
      "Remove member dialog description; <who> wraps the member's name, drawn with their avatar (Render's words)",
  },
  "organizations.removeBody": {
    message:
      "Removing <b>{identity}</b> from your organization will also remove them from all organization workspaces:",
    description:
      "Remove member dialog: over the org workspaces the member leaves; <b> wraps their email (Render's words)",
  },
  "organizations.detailsOwner": {
    message: "Owner",
    description: "Org member details: shown under an Org Owner's name",
  },
  "organizations.detailsWorkspaces": {
    message: "Workspaces",
    description: "Org member details: the member's workspaces section heading",
  },
  "organizations.detailsNoWorkspaces": {
    message: "No workspaces",
    description: "Org member details: the member belongs to no workspace",
  },
  "organizations.detailsNoWorkspacesBody": {
    message: "This member has not been invited to a workspace.",
    description: "Org member details: the member belongs to no workspace",
  },
  "organizations.detailsLoginStatus": {
    message: "Login & Authentication Status",
    description:
      "Org member details: the login methods and 2FA section heading (Render's)",
  },
  "organizations.detailsLoginStatusLoading": {
    message: "Loading login status…",
    description: "Org member details: while the member's login status loads",
  },
  "organizations.loginMethodPassword": {
    message: "Password",
    description: "Org member details: the password login method",
  },
  "organizations.loginSignedIn": {
    message: "Signed in",
    description:
      "Org member details: the member has signed in with this method",
  },
  "organizations.loginNotSignedIn": {
    message: "Not signed in",
    description:
      "Org member details: the member has not signed in with this method",
  },
  "organizations.loginTwoFactor": {
    message: "Two-factor Authentication",
    description: "Org member details: the 2FA row",
  },
  "organizations.loginTwoFactorEnabled": {
    message: "Enabled",
    description: "Org member details: the member has 2FA",
  },
  "organizations.loginTwoFactorNotEnabled": {
    message: "Not enabled",
    description: "Org member details: the member has no 2FA",
  },
  "organizations.detailsClose": {
    message: "Close",
    description: "Org member details: close the dialog",
  },
  "organizations.fieldEmailPlaceholder": {
    message: "sara@example.com, tom@example.com, …",
    description:
      "Invite dialog email field placeholder: several addresses, comma-separated (Render's words)",
  },
  "organizations.fieldEmailRequired": {
    message: "Please enter an email address",
    description:
      "Invite dialog: Send pressed with no address entered (Render's words)",
  },
  "organizations.inviteSent": {
    message: "Your invites are on the way!",
    description: "Toast after every invite went out (Render's words)",
  },
  "organizations.inviteErrorTitle": {
    message: "An error occurred.",
    description:
      "Title of the invite dialog's inline error alert (Render's words)",
  },
  "organizations.invitePartial": {
    message: "Invites couldn’t be sent to: {emails}",
    description:
      "Invite dialog: some invites went out, these addresses' did not; {emails} is a comma-separated list (Render's words)",
  },
  "organizations.inviteAlreadyMembers": {
    message: "These user(s) are already members of your organization.",
    description:
      "Org invite dialog: nothing went out because the addresses already belong to the org (Render's words)",
  },
  "organizations.inviteAlreadyInvited": {
    message: "These user(s) are already invited to your organization.",
    description:
      "Org invite dialog: nothing went out; some addresses already hold a pending invite (Render's words)",
  },
};

export default enOrganizations;

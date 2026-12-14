import type { TranslationEntry } from "@/i18n";

const enTeam: Record<string, TranslationEntry> = {
  "team.title": {
    message: "Team",
    description: "Settings Team section card title",
  },
  "team.description": {
    message:
      "The people in this workspace and what they can do. Invite teammates by email and assign a role; roles are enforced across every resource.",
    description: "Settings Team section card description",
  },
  "team.searchLabel": {
    message: "Search members",
    description: "Accessible label for the accepted-member search field",
  },
  "team.searchPlaceholder": {
    message: "Search members",
    description: "Placeholder for the accepted-member search field",
  },
  "team.emptyTitle": {
    message: "No members yet",
    description: "Accepted-member table empty-state title",
  },
  "team.emptyBody": {
    message: "Invite someone to start collaborating in this workspace.",
    description: "Accepted-member table empty-state description",
  },
  "team.noMatchesTitle": {
    message: "No matching members",
    description: "Accepted-member search no-results title",
  },
  "team.noMatchesBody": {
    message: "Try a different email or identity.",
    description: "Accepted-member search no-results description",
  },
  "team.colMember": {
    message: "Member",
    description: "Team table column header — the member identity",
  },
  "team.colRole": {
    message: "Role",
    description: "Team table column header — the member's role",
  },
  "team.colEmail": {
    message: "Email",
    description: "Pending invites table column header",
  },
  "team.pendingTitle": {
    message: "Pending invites",
    description: "Heading above the pending-invites table",
  },
  "team.invite": {
    message: "Invite",
    description: "Button that opens the invite dialog",
  },
  "team.inviteTitle": {
    message: "Invite team members",
    description: "Invite dialog title (Render's words)",
  },
  "team.inviteDescription": {
    message: "Pending invites expire in 7 days.",
    description:
      "Invite dialog description: how long a pending invite lasts (Render's words)",
  },
  "team.fieldEmail": {
    message: "Email address",
    description: "Invite dialog email field label",
  },
  "team.fieldEmailPlaceholder": {
    message: "sara@example.com, tom@example.com, …",
    description:
      "Invite dialog email field placeholder: several addresses, comma-separated (Render's words)",
  },
  "team.fieldEmailInvalid": {
    message: "Please enter a valid email address",
    description:
      "Invite dialog: an entered address is malformed (Render's words)",
  },
  "team.fieldRole": {
    message: "Role",
    description: "Invite dialog role field label",
  },
  "team.inviteCancel": {
    message: "Cancel",
    description: "Invite dialog cancel button",
  },
  "team.inviteSubmit": {
    message: "Send invite",
    description: "Invite dialog submit button",
  },
  "team.inviteErrorPlanTitle": {
    message: "Your plan can't take this invite",
    description:
      "Title of the inline alert when the workspace plan's member cap or role set blocks an invite",
  },
  "team.inviteErrorPlanCta": {
    message: "Change plan",
    description:
      "Link from the blocked-invite alert to the workspace settings plan section",
  },
  "team.inviteErrorPlanLimitRole": {
    message:
      "The {plan} plan doesn't offer this role. Upgrade to access all roles.",
    description:
      "Plan role-gate refusal in the invite dialog — shown when the chosen role isn't available on the current plan",
  },
  "team.remove": {
    message: "Remove",
    description: "Remove-member button / confirm label",
  },
  "team.roleFor": {
    message: "Role for {identity}",
    description:
      "Accessible name of a member row's role picker, naming the member (w4/150)",
  },
  "team.removeMember": {
    message: "Remove {identity}",
    description:
      "Accessible name of a member row's remove control, naming the member (w4/150)",
  },
  "team.removeTitle": {
    message: "Remove member?",
    description: "Remove-member confirmation dialog title",
  },
  "team.removeConfirm": {
    message: "{identity} will lose access to this workspace immediately.",
    description: "Remove-member confirmation dialog body",
  },
  "team.removeRevokesKeys": {
    message:
      "This also revokes any API keys {identity} created here, which may break automation that authenticates with them.",
    description:
      "Remove-member dialog warning (w2/m163): removal disposes of the member's machine credentials, so an admin must see the cost before confirming rather than discovering it as an outage",
  },
  "team.removeCancel": {
    message: "Cancel",
    description: "Remove-member confirmation cancel button",
  },
  "team.removeSuccess": {
    message: "Member removed",
    description: "Toast after a successful remove",
  },
  "team.removeError": {
    message: "Couldn't remove that member",
    description: "Toast after a failed remove",
  },
  "team.lastAdminError": {
    message: "Workspaces must have at least one admin.",
    description: "Toast when the last-admin guard refuses a demote/remove",
  },
  "team.roleChangeTitleSelf": {
    message: "Update your role to <b>{role}</b>",
    description:
      "Title of Render's role dialog on the caller's own row; <b> marks the role",
  },
  "team.roleChangeTitleMember": {
    message: "Update this member’s role to <b>{role}</b>",
    description:
      "Title of Render's role dialog promoting another member; <b> marks the role",
  },
  "team.roleChangeToAdminSelf": {
    message:
      "Updating your role to <a>admin</a> will give you access to sensitive workspace information.",
    description:
      "Role dialog body when the caller would become Admin; <a> links the role to the members docs",
  },
  "team.roleChangeToAdminMember": {
    message:
      "Updating this member’s role to <a>admin</a> will give them access to sensitive workspace information.",
    description:
      "Role dialog body when another member would become Admin; <a> links the role to the members docs",
  },
  "team.roleChangeDemoteSelf": {
    message:
      "You will no longer be able to access sensitive workspace information as <a>{role}</a>.",
    description:
      "Role dialog body when the caller steps down; {role} is the role with its article; <a> links it to the members docs",
  },
  "team.roleChangeNoUndo": {
    message: "You will not be able to undo this action.",
    description: "Bold warning in the role dialog when the caller steps down",
  },
  "team.roleChangeConfirm": {
    message: "Update",
    description: "Confirm button of the role dialog",
  },
  "team.lastAdminTitle": {
    message: "Workspaces must have at least one admin",
    description:
      "Title of Render's dialog when the only Admin chooses another role",
  },
  "team.lastAdminRoleBody": {
    message:
      "To update your role, first assign another member the <b>admin</b> role.",
    description: "Body of the last-admin dialog; <b> marks the role name",
  },
  "team.roleChangedSelf": {
    message: "Your role is now updated to {role}.",
    description:
      "Toast after the caller changes their own role; {role} is the role in a sentence",
  },
  "team.roleChangedMember": {
    message: "{identity} now has {role} role in {workspace}.",
    description:
      "Toast after another member's role changes; {role} is the role with its article",
  },
  "team.roleChangeErrorSelf": {
    message: "We’re sorry. We weren’t able to update your role. Try again?",
    description:
      "Toast when the caller's own role change fails without a server reason",
  },
  "team.roleChangeErrorMember": {
    message:
      "We’re sorry. We weren’t able to update this member’s role. Try again?",
    description:
      "Toast when another member's role change fails without a server reason",
  },
  "team.roleLower.VIEWER": {
    message: "viewer",
    description:
      "The VIEWER role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleLower.CONTRIBUTOR": {
    message: "contributor",
    description:
      "The CONTRIBUTOR role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleLower.DEVELOPER": {
    message: "developer",
    description:
      "The DEVELOPER role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleLower.ADMIN": {
    message: "admin",
    description:
      "The ADMIN role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleLower.BILLING": {
    message: "billing",
    description:
      "The BILLING role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleWithArticle.VIEWER": {
    message: "a viewer",
    description:
      'The VIEWER role inside a sentence with its article, as in "as a developer"',
  },
  "team.roleWithArticle.CONTRIBUTOR": {
    message: "a contributor",
    description:
      'The CONTRIBUTOR role inside a sentence with its article, as in "as a developer"',
  },
  "team.roleWithArticle.DEVELOPER": {
    message: "a developer",
    description:
      'The DEVELOPER role inside a sentence with its article, as in "as a developer"',
  },
  "team.roleWithArticle.ADMIN": {
    message: "an admin",
    description:
      'The ADMIN role inside a sentence with its article, as in "as a developer"',
  },
  "team.roleWithArticle.BILLING": {
    message: "a billing",
    description:
      'The BILLING role inside a sentence with its article, as in "as a developer"',
  },
  "team.revokeInvite": {
    message: "Revoke",
    description: "Revoke pending-invite button",
  },
  "team.resendInvite": {
    message: "Resend",
    description: "Resend pending-invite button (fresh email, refreshed expiry)",
  },
  "team.resendInviteSuccess": {
    message: "Invitation re-sent to {email}",
    description: "Toast after a successful invite resend",
  },
  "team.resendInviteError": {
    message: "Couldn't resend that invitation",
    description: "Toast after a failed invite resend",
  },
  "team.seatUsage": {
    message: "{used} of {limit} seats",
    description:
      "Seat usage in the Team card title on a limited plan — accepted members plus pending invites over the plan cap",
  },
  "team.seatCount_one": {
    message: "{count} seat used",
    description:
      "Seat count in the Team card title on an unlimited plan (no cap to show, singular)",
  },
  "team.seatCount_other": {
    message: "{count} seats used",
    description:
      "Seat count in the Team card title on an unlimited plan (no cap to show, plural)",
  },
  "team.mfaEnabled": {
    message: "2FA",
    description:
      "Badge on a member row whose account has a second factor enrolled",
  },
  "team.leaveTitle": {
    message: "Leave workspace",
    description: "Title of the leave-workspace card in workspace settings",
  },
  "team.leaveDescription": {
    message:
      "Give up your membership of {workspace}. You will lose access to its services and data, and any API keys you created here stop working. An admin can invite you back.",
    description: "Description of the leave-workspace card",
  },
  "team.leaveAction": {
    message: "Leave workspace",
    description: "Label of the leave-workspace button",
  },
  "team.leaveConfirmTitle": {
    message: "Leave this workspace?",
    description: "Title of the leave-workspace confirmation dialog",
  },
  "team.leaveConfirm": {
    message:
      "You will lose access to {workspace} and the API keys you created in it will be revoked. You can only rejoin if an admin invites you.",
    description: "Body of the leave-workspace confirmation dialog",
  },
  "team.leaveCancel": {
    message: "Cancel",
    description: "Cancel label in the leave-workspace confirmation dialog",
  },
  "team.leaveErrorTitle": {
    message: "Could not leave the workspace",
    description: "Title of the inline error when leaving is refused",
  },
  "team.leaveError": {
    message: "Leaving the workspace failed. Please try again.",
    description: "Fallback message when leaving fails without a server reason",
  },
  "team.leaveLastAdminReason": {
    message:
      "You are the last admin. Make someone else an admin first, so the workspace still has one.",
    description: "Reason the Leave action is disabled for the last admin",
  },
  "team.you": {
    message: "You",
    description: "Badge marking the caller's own row in the members table",
  },
  "team.removeSelfReason": {
    message: "You cannot remove yourself. Leave the workspace instead.",
    description:
      "Reason the Remove control is disabled on the caller's own row",
  },
  "team.mfaEnabledTooltip": {
    message: "Two-factor authentication enabled",
    description: "Tooltip for the member-row 2FA badge",
  },
  "team.identityUnresolved": {
    message: "Unresolved",
    description:
      "Badge on a member row whose Kratos identity lookup missed (w4/070)",
  },
  "team.identityUnresolvedTooltip": {
    message:
      "This member's account could not be looked up. They still hold a seat until an admin removes them.",
    description: "Tooltip for the unresolved-identity member badge",
  },
  "team.inviteAcceptedAlready": {
    message: "That invitation was already used",
    description: "Toast when an invite token was already redeemed",
  },
  "team.inviteAcceptExpired": {
    message: "That invitation has expired — ask for a new one",
    description: "Toast when an invite token is past its expiry",
  },
  "team.inviteAcceptError": {
    message: "Couldn't accept that invitation",
    description: "Toast when redeeming an invite token fails",
  },
  "team.revokeInviteSuccess": {
    message: "Invitation revoked",
    description: "Toast after a successful invite revoke",
  },
  "team.revokeInviteError": {
    message: "Couldn't revoke that invitation",
    description: "Toast after a failed invite revoke",
  },
  "team.errorTitle": {
    message: "Couldn't load the team",
    description: "Team panel generic error title",
  },
  "team.errorBody": {
    message:
      "Something went wrong loading this workspace's members. Try again.",
    description: "Team panel generic error body",
  },
  "team.role.VIEWER": {
    message: "Viewer",
    description: "Role label — read-only",
  },
  "team.role.CONTRIBUTOR": {
    message: "Contributor",
    description: "Role label — works on resources, no sensitive fields",
  },
  "team.role.DEVELOPER": {
    message: "Developer",
    description: "Role label — full resource access",
  },
  "team.role.ADMIN": {
    message: "Admin",
    description: "Role label — full access incl. settings, members, billing",
  },
  "team.role.BILLING": {
    message: "Billing",
    description: "Role label — billing only",
  },
  "team.twoFactorRequiredNotEnabled": {
    message: "2FA required, not enabled",
    description:
      "Badge on a member row while the workspace requires 2FA and the member has none (w22/m402)",
  },
  "team.twoFactorRequiredNotEnabledTooltip": {
    message:
      "This workspace requires two-factor authentication. This member can't access it until they enable 2FA.",
    description: "Tooltip for the required-but-not-enabled member badge",
  },
  "team.fieldEmailRequired": {
    message: "Please enter an email address",
    description:
      "Invite dialog: Send pressed with no address entered (Render's words)",
  },
  "team.inviteSent": {
    message: "Your invites are on the way!",
    description: "Toast after every invite went out (Render's words)",
  },
  "team.inviteErrorTitle": {
    message: "An error occurred.",
    description:
      "Title of the invite dialog's inline error alert (Render's words)",
  },
  "team.invitePartial": {
    message: "Invites couldn’t be sent to: {emails}",
    description:
      "Invite dialog: some invites went out, these addresses' did not; {emails} is a comma-separated list (Render's words)",
  },
  "team.inviteFailed": {
    message:
      "We’re sorry. We weren’t able to send these invitation(s). Try again?",
    description:
      "Invite dialog: nothing went out and the server gave no usable reason (Render's words)",
  },
  "team.inviteAlreadyMembers": {
    message: "These user(s) are already part of the workspace.",
    description:
      "Invite dialog: nothing went out because the addresses already belong to the workspace (Render's words)",
  },
  "team.inviteSeatLimit": {
    message:
      "Workspace’s seat limit exceeded. Please upgrade or omit an email address.",
    description:
      "Invite dialog: the entered addresses outnumber the plan's seats left, or the server refused the invite at the seat cap (Render's words)",
  },
};

export default enTeam;

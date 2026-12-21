import type { TranslationEntry } from "@/i18n";

const enInvites: Record<string, TranslationEntry> = {
  "invites.title": {
    message: "Workspace invitation",
    description: "Invitation review: title",
  },
  "invites.join": {
    message: "Join workspace",
    description: "Invitation review: join",
  },
  "invites.continue": {
    message: "Continue to bex",
    description: "Invitation review: continue",
  },
  "invites.unavailableTitle": {
    message: "Invitation unavailable",
    description: "Invitation review: unavailableTitle",
  },
  "invites.used": {
    message:
      "This invitation has already been used. Sign in with the account that joined, or ask for a new invitation.",
    description: "Invitation review: used",
  },
  "invites.planLimit": {
    message:
      "This workspace cannot accept another member on its current plan. Ask the workspace admin to check its plan and seats, then retry.",
    description: "Invitation review: planLimit",
  },
  "invites.retryError": {
    message:
      "We couldn’t complete that request. Your invitation is saved in this tab. Please try again.",
    description: "Invitation review: retryError",
  },
  "invites.accessPending": {
    message:
      "Your membership is confirmed, but workspace access isn’t ready yet. Try opening the workspace again.",
    description: "Invitation review: accessPending",
  },
  "invites.storageUnavailable": {
    message:
      "We couldn’t save your invitation in this browser. Allow site storage, then reopen the invitation link.",
    description: "Invitation review: storageUnavailable",
  },
  "invites.retry": {
    message: "Try again",
    description: "Invitation review: retry",
  },
  "invites.orgJoin": {
    message: "Join organization",
    description: "Invitation review: orgJoin",
  },
  "invites.orgAccessPending": {
    message:
      "Your membership is confirmed, but organization access isn’t ready yet. Try opening the organization again.",
    description: "Invitation review: orgAccessPending",
  },
  "invites.invitedYouTo": {
    message: "<b>{inviter}</b> invited you to <b>{workspace}</b>",
    description:
      "Render's invite dialog title (w10/m1104): <b> marks the inviter and the workspace",
  },
  "invites.invitedYou": {
    message: "You've been invited to join <b>{workspace}</b>",
    description: "Render's invite dialog title when the inviter is unknown",
  },
  "invites.orgInvitedYou": {
    message: "You've been invited to join <b>{organization}</b>",
    description: "Render's organization invite dialog title",
  },
  "invites.joinWith": {
    message:
      "Join <b>{workspace}</b> to build and deploy apps with <b>{inviter}</b> and other team members.",
    description: "Render's invite dialog sentence under the title",
  },
  "invites.joinWithTeam": {
    message:
      "Join <b>{workspace}</b> to build and deploy apps with other team members.",
    description: "Render's invite dialog sentence when the inviter is unknown",
  },
  "invites.orgJoinWith": {
    message:
      "Join <b>{organization}</b> to build and deploy apps with your other organization members.",
    description: "Render's organization invite dialog sentence under the title",
  },
  "invites.differentAccount": {
    message: "Need to join with a different account?",
    description: "Render's invite dialog: the question beside Switch accounts",
  },
  "invites.switchAccounts": {
    message: "Switch accounts",
    description:
      "Render's invite dialog: sign out and sign in as another account",
  },
  "invites.emailMismatch": {
    message:
      "This invite was sent to a different email address. Please switch accounts to accept the invite.",
    description:
      "Render's invite dialog: Join refused because the invite was sent to another email",
  },
  "invites.joinFailed": {
    message: "We’re sorry. We weren’t able to add you to this team. Try again?",
    description: "Render's invite dialog: Join failed for a workspace invite",
  },
  "invites.orgJoinFailed": {
    message:
      "We’re sorry. We weren’t able to add you to this organization. Try again?",
    description:
      "Render's invite dialog: Join failed for an organization invite",
  },
  "invites.dismiss": {
    message: "Dismiss invite",
    description: "Render's invite dialog: hide this invite in this browser",
  },
  "invites.joinedTitle": {
    message: "You’re officially part of <b>{name}</b>!",
    description:
      "Render's joined dialog after Join; <b> marks the workspace or organization",
  },
  "invites.goToWorkspace": {
    message: "Go to workspace",
    description: "Render's joined dialog: open the workspace just joined",
  },
  "invites.goToOrganization": {
    message: "Go to organization",
    description: "Render's joined dialog: open the organization just joined",
  },
  "invites.noLongerValid": {
    message: "This invitation is no longer valid",
    description: "Render's expired invite dialog: title",
  },
  "invites.noLongerValidBody": {
    message:
      "If you’re still expecting an invitation, contact your administrator for a new one.",
    description: "Render's expired invite dialog: sentence",
  },
  "invites.signUpToJoin": {
    message: "Sign up to join <b>{name}</b>.",
    description:
      "Render's sign-up page under the title when the visitor opened an invite link (w10/m1207); <b> marks the workspace or organization",
  },
  "invites.signInToJoin": {
    message: "Sign in to join <b>{name}</b>.",
    description:
      "Render's sign-in page under the title when the visitor opened an invite link (w10/m1207); <b> marks the workspace or organization",
  },
  "invites.useInvitedEmail": {
    message:
      "We recommend using the email address you received your invitation with.",
    description:
      "Render's sign-up page under the invite sentence: which email to sign up with",
  },
};

export default enInvites;

import type { TranslationEntry } from "@/i18n";

const enInvites: Record<string, TranslationEntry> = {
  "invites.title": {
    message: "Workspace invitation",
    description: "Invitation review: title",
  },
  "invites.authenticate": {
    message:
      "Create an account or sign in to review your workspace invitation.",
    description: "Invitation review: authenticate",
  },
  "invites.signUp": {
    message: "Sign up",
    description: "Invitation review: signUp",
  },
  "invites.signIn": {
    message: "Sign in",
    description: "Invitation review: signIn",
  },
  "invites.join": {
    message: "Join workspace",
    description: "Invitation review: join",
  },
  "invites.notNow": {
    message: "Not now",
    description: "Invitation review: notNow",
  },
  "invites.continue": {
    message: "Continue to bex",
    description: "Invitation review: continue",
  },
  "invites.unavailableTitle": {
    message: "Invitation unavailable",
    description: "Invitation review: unavailableTitle",
  },
  "invites.invalid": {
    message:
      "This invitation link is invalid or was revoked. Ask the workspace admin for a new invitation.",
    description: "Invitation review: invalid",
  },
  "invites.expired": {
    message:
      "This invitation has expired. Ask the workspace admin to resend it.",
    description: "Invitation review: expired",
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
  "invites.orgTitle": {
    message: "Organization invitation",
    description: "Invitation review: orgTitle",
  },
  "invites.orgAuthenticate": {
    message:
      "Create an account or sign in to review your organization invitation.",
    description: "Invitation review: orgAuthenticate",
  },
  "invites.orgJoin": {
    message: "Join organization",
    description: "Invitation review: orgJoin",
  },
  "invites.orgInvalid": {
    message:
      "This invitation link is invalid or was revoked. Ask an organization Owner for a new invitation.",
    description: "Invitation review: orgInvalid",
  },
  "invites.orgExpired": {
    message:
      "This invitation has expired. Ask an organization Owner to invite you again.",
    description: "Invitation review: orgExpired",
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
};

export default enInvites;

import type { TranslationEntry } from "@/i18n/config";

const en: Record<string, TranslationEntry> = {
  "onboarding.passwordSetupTitle": {
    message: "Choose a password",
    description: "Title of the last step of an email sign-up (/setup/password)",
  },
  "onboarding.passwordSetupSubtitle": {
    message:
      "Your email address is verified. Choose the password you'll sign in with.",
    description:
      "Password step subtitle, above the address the person just confirmed with a code",
  },
  "onboarding.passwordSetupSubmit": {
    message: "Continue",
    description: "Password step: saves the password and goes on",
  },
  "onboarding.passwordSetupFailed": {
    message: "We couldn't save your password. Try again.",
    description:
      "Password step: the save failed for a reason the sign-in service did not give",
  },
  "onboarding.passwordSetupExpired": {
    message:
      "It's been a while since you confirmed your email address. We'll email you a new code, then you can choose a password.",
    description:
      "Password step subtitle on a later visit, when the email has to be confirmed again before a password can be set",
  },
  "onboarding.passwordSetupSendCode": {
    message: "Email me a code",
    description:
      "Password step on a later visit: signs out and emails an account recovery code",
  },
  "onboarding.passwordSetupSendCodeFailed": {
    message: "We couldn't start that. Try again.",
    description: "Password step on a later visit: the button above failed",
  },
  "onboarding.paymentSetupTitle": {
    message: "Add a payment method",
    description: "Sign-up payment wall hero title (/setup/payment)",
  },
  "onboarding.paymentSetupSubtitle": {
    message: "One last step before your workspace can run anything",
    description: "Sign-up payment wall hero subtitle",
  },
  "onboarding.paymentSetupCardTitle": {
    message: "Payment method required",
    description: "Sign-up payment wall card title",
  },
  "onboarding.paymentSetupBody": {
    message:
      "Hosted bex is a paid product: a payment method must be on file before this workspace can create or run any resource, including free-tier ones. You are only charged for what you use.",
    description:
      "Sign-up payment wall explanation (ADR075 D7: card required for all usage, free tier included)",
  },
  "onboarding.paymentSetupWorkspace": {
    message: "Workspace: {name}",
    description: "Names the workspace the payment method will be bound to",
  },
  "onboarding.paymentSetupConfirming": {
    message: "Payment method received — confirming with Stripe…",
    description:
      "Status after returning from Stripe Checkout while the webhook commit is awaited",
  },
  "onboarding.paymentSetupCancelled": {
    message: "Checkout was canceled. No payment method was added.",
    description: "Notice after returning from a canceled Stripe Checkout",
  },
  "onboarding.paymentSetupSelfHostHint": {
    message:
      "Prefer not to add a card? bex is open source — run it on your own infrastructure, free and unlimited.",
    description:
      "Lead-in to the self-host exit on the payment wall (ADR075 § Positioning)",
  },
  "onboarding.paymentSetupSelfHost": {
    message: "Delete this account and self-host",
    description:
      "Opens the confirmation dialog for the self-host exit on the payment wall",
  },
  "onboarding.paymentSetupSelfHostConfirmTitle": {
    message: "Delete this account and self-host?",
    description: "Title of the self-host exit confirmation dialog",
  },
  "onboarding.paymentSetupSelfHostConfirmBody": {
    message:
      "This permanently deletes your bex account and workspace. You were never charged, and nothing is kept. We'll send you to the self-hosting guide — bex runs free on your own infrastructure, with no limits.",
    description: "Body of the self-host exit confirmation dialog",
  },
  "onboarding.paymentSetupSelfHostConfirmAction": {
    message: "Delete account and continue",
    description: "Destructive confirm button in the self-host exit dialog",
  },
  "onboarding.paymentSetupSelfHostConfirmCancel": {
    message: "Keep my account",
    description:
      "Dismisses the self-host exit dialog without deleting anything",
  },
  "onboarding.paymentSetupSelfHostError": {
    message: "The account could not be deleted. Nothing was changed.",
    description:
      "Shown when the self-host exit's deletion fails; the wall stays put rather than forwarding",
  },
  "onboarding.paymentSetupSignOut": {
    message: "Sign out",
    description: "Sign-out link on the payment wall",
  },
  "onboarding.paymentSetupRetry": {
    message: "Try again",
    description: "Retries the billing readiness read after it failed",
  },
  "onboarding.paymentSetupContinue": {
    message: "Continue to the dashboard",
    description:
      "Escape hatch when billing readiness cannot be read; the API's own gate still applies",
  },
  "onboarding.paymentSetupContinuing": {
    message: "Continuing…",
    description:
      "Screen-reader status while the wall forwards a workspace that needs no payment step",
  },
  "onboarding.gettingStartedTitle": {
    message: "Get started with bex",
    description:
      "Getting-started checklist title on an empty workspace Overview",
  },
  "onboarding.gettingStartedSubtitle": {
    message: "A few steps to your first deploy.",
    description: "Getting-started checklist subtitle",
  },
  "onboarding.gettingStartedDismiss": {
    message: "Dismiss getting started",
    description:
      "Accessible label of the getting-started checklist's dismiss button",
  },
  "onboarding.gettingStartedDone": {
    message: "Done",
    description: "Accessible label of a completed checklist item's icon",
  },
  "onboarding.gettingStartedPending": {
    message: "Not done yet",
    description: "Accessible label of a pending checklist item's icon",
  },
  "onboarding.gettingStarted.createService": {
    message: "Create your first service",
    description: "Checklist item linking to the new-service flow",
  },
  "onboarding.gettingStarted.connectGithub": {
    message: "Connect GitHub to deploy from a repository",
    description: "Checklist item linking to Settings → Integrations",
  },
  "onboarding.gettingStarted.inviteTeammate": {
    message: "Invite a teammate",
    description: "Checklist item linking to workspace settings (team)",
  },
  "onboarding.gettingStarted.upgradeToInvite": {
    message: "Upgrade your plan to invite teammates",
    description:
      "Checklist item shown instead of Invite a teammate while every seat is used (Hobby); opens the plan change",
  },
};

export default en;

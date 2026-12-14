import type { TranslationEntry } from "@/i18n";

const deInvites: Record<string, TranslationEntry> = {
  "invites.title": {
    message: "Workspace-Einladung",
    description: "Invitation review: title",
  },
  "invites.authenticate": {
    message:
      "Erstelle einen Account oder melde dich an, um deine Workspace-Einladung zu prüfen.",
    description: "Invitation review: authenticate",
  },
  "invites.signUp": {
    message: "Registrieren",
    description: "Invitation review: signUp",
  },
  "invites.signIn": {
    message: "Anmelden",
    description: "Invitation review: signIn",
  },
  "invites.join": {
    message: "Workspace beitreten",
    description: "Invitation review: join",
  },
  "invites.notNow": {
    message: "Nicht jetzt",
    description: "Invitation review: notNow",
  },
  "invites.continue": {
    message: "Weiter zu bex",
    description: "Invitation review: continue",
  },
  "invites.unavailableTitle": {
    message: "Einladung nicht verfügbar",
    description: "Invitation review: unavailableTitle",
  },
  "invites.invalid": {
    message:
      "Dieser Einladungslink ist ungültig oder wurde widerrufen. Bitte den Workspace-Admin um eine neue Einladung.",
    description: "Invitation review: invalid",
  },
  "invites.expired": {
    message:
      "Diese Einladung ist abgelaufen. Bitte den Workspace-Admin, sie erneut zu senden.",
    description: "Invitation review: expired",
  },
  "invites.used": {
    message:
      "Diese Einladung wurde bereits verwendet. Melde dich mit dem Account an, der beigetreten ist, oder bitte um eine neue Einladung.",
    description: "Invitation review: used",
  },
  "invites.planLimit": {
    message:
      "Dieser Workspace kann mit seinem aktuellen Tarif kein weiteres Mitglied aufnehmen. Bitte den Workspace-Admin, Tarif und Plätze zu prüfen, und versuche es dann erneut.",
    description: "Invitation review: planLimit",
  },
  "invites.retryError": {
    message:
      "Wir konnten diese Anfrage nicht abschließen. Deine Einladung ist in diesem Tab gespeichert. Bitte versuche es erneut.",
    description: "Invitation review: retryError",
  },
  "invites.accessPending": {
    message:
      "Deine Mitgliedschaft ist bestätigt, aber der Workspace-Zugriff ist noch nicht bereit. Versuche, den Workspace erneut zu öffnen.",
    description: "Invitation review: accessPending",
  },
  "invites.storageUnavailable": {
    message:
      "Wir konnten deine Einladung in diesem Browser nicht speichern. Erlaube Website-Speicher und öffne den Einladungslink dann erneut.",
    description: "Invitation review: storageUnavailable",
  },
  "invites.retry": {
    message: "Erneut versuchen",
    description: "Invitation review: retry",
  },
  "invites.orgTitle": {
    message: "Organisationseinladung",
    description: "Invitation review: orgTitle",
  },
  "invites.orgAuthenticate": {
    message:
      "Erstelle ein Konto oder melde dich an, um deine Organisationseinladung anzusehen.",
    description: "Invitation review: orgAuthenticate",
  },
  "invites.orgJoin": {
    message: "Organisation beitreten",
    description: "Invitation review: orgJoin",
  },
  "invites.orgInvalid": {
    message:
      "Dieser Einladungslink ist ungültig oder wurde widerrufen. Bitte einen Inhaber der Organisation um eine neue Einladung.",
    description: "Invitation review: orgInvalid",
  },
  "invites.orgExpired": {
    message:
      "Diese Einladung ist abgelaufen. Bitte einen Inhaber der Organisation, dich erneut einzuladen.",
    description: "Invitation review: orgExpired",
  },
  "invites.orgAccessPending": {
    message:
      "Deine Mitgliedschaft ist bestätigt, aber der Zugriff auf die Organisation ist noch nicht bereit. Versuche, die Organisation erneut zu öffnen.",
    description: "Invitation review: orgAccessPending",
  },
  "invites.invitedYouTo": {
    message: "<b>{inviter}</b> hat dich zu <b>{workspace}</b> eingeladen",
    description:
      "Render's invite dialog title (w10/m1104): <b> marks the inviter and the workspace",
  },
  "invites.invitedYou": {
    message: "Du wurdest eingeladen, <b>{workspace}</b> beizutreten",
    description: "Render's invite dialog title when the inviter is unknown",
  },
  "invites.orgInvitedYou": {
    message: "Du wurdest eingeladen, <b>{organization}</b> beizutreten",
    description: "Render's organization invite dialog title",
  },
  "invites.joinWith": {
    message:
      "Tritt <b>{workspace}</b> bei, um mit <b>{inviter}</b> und anderen Teammitgliedern Apps zu entwickeln und bereitzustellen.",
    description: "Render's invite dialog sentence under the title",
  },
  "invites.joinWithTeam": {
    message:
      "Tritt <b>{workspace}</b> bei, um mit anderen Teammitgliedern Apps zu entwickeln und bereitzustellen.",
    description: "Render's invite dialog sentence when the inviter is unknown",
  },
  "invites.orgJoinWith": {
    message:
      "Tritt <b>{organization}</b> bei, um mit den anderen Mitgliedern deiner Organisation Apps zu entwickeln und bereitzustellen.",
    description: "Render's organization invite dialog sentence under the title",
  },
  "invites.differentAccount": {
    message: "Mit einem anderen Konto beitreten?",
    description: "Render's invite dialog: the question beside Switch accounts",
  },
  "invites.switchAccounts": {
    message: "Konto wechseln",
    description:
      "Render's invite dialog: sign out and sign in as another account",
  },
  "invites.emailMismatch": {
    message:
      "Diese Einladung wurde an eine andere E-Mail-Adresse gesendet. Bitte wechsle das Konto, um die Einladung anzunehmen.",
    description:
      "Render's invite dialog: Join refused because the invite was sent to another email",
  },
  "invites.joinFailed": {
    message:
      "Das tut uns leid. Wir konnten dich nicht zu diesem Team hinzufügen. Erneut versuchen?",
    description: "Render's invite dialog: Join failed for a workspace invite",
  },
  "invites.orgJoinFailed": {
    message:
      "Das tut uns leid. Wir konnten dich nicht zu dieser Organisation hinzufügen. Erneut versuchen?",
    description:
      "Render's invite dialog: Join failed for an organization invite",
  },
  "invites.dismiss": {
    message: "Einladung ausblenden",
    description: "Render's invite dialog: hide this invite in this browser",
  },
  "invites.joinedTitle": {
    message: "Du bist jetzt offiziell Teil von <b>{name}</b>!",
    description:
      "Render's joined dialog after Join; <b> marks the workspace or organization",
  },
  "invites.goToWorkspace": {
    message: "Zum Workspace",
    description: "Render's joined dialog: open the workspace just joined",
  },
  "invites.goToOrganization": {
    message: "Zur Organisation",
    description: "Render's joined dialog: open the organization just joined",
  },
  "invites.noLongerValid": {
    message: "Diese Einladung ist nicht mehr gültig",
    description: "Render's expired invite dialog: title",
  },
  "invites.noLongerValidBody": {
    message:
      "Wenn du noch eine Einladung erwartest, bitte deinen Administrator um eine neue.",
    description: "Render's expired invite dialog: sentence",
  },
};

export default deInvites;

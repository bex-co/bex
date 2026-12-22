import type { TranslationEntry } from "@/i18n";

const deTeam: Record<string, TranslationEntry> = {
  "team.title": {
    message: "Team",
    description: "Settings Team section card title",
  },
  "team.description": {
    message:
      "Die Personen in diesem Workspace und was sie tun können. Lade Teammitglieder per E-Mail ein und weise ihnen eine Rolle zu; Rollen gelten für jede Ressource.",
    description: "Settings Team section card description",
  },
  "team.searchLabel": {
    message: "Mitglieder suchen",
    description:
      "Accessible label for the member search field over the Team and org Members tables",
  },
  "team.searchPlaceholder": {
    message: "Mitglieder suchen",
    description:
      "Placeholder for the member search field over the Team and org Members tables (Render's words)",
  },
  "team.emptyTitle": {
    message: "Noch keine Mitglieder",
    description: "Accepted-member table empty-state title",
  },
  "team.emptyBody": {
    message: "Lade jemanden ein, um in diesem Workspace zusammenzuarbeiten.",
    description: "Accepted-member table empty-state description",
  },
  "team.noMatchesTitle": {
    message: "Keine passenden Ergebnisse",
    description:
      "Team or org Members table: the search matches no row (Render's words)",
  },
  "team.colMember": {
    message: "E-Mail des Mitglieds",
    description:
      "Team table column header — the member's or invite's email (Render's words)",
  },
  "team.colRole": {
    message: "Rolle",
    description: "Team table column header — the member's role",
  },
  "team.invite": {
    message: "Einladen",
    description: "Button that opens the invite dialog",
  },
  "team.inviteTitle": {
    message: "Teammitglieder einladen",
    description: "Invite dialog title (Render's words)",
  },
  "team.inviteDescription": {
    message: "Ausstehende Einladungen laufen nach 7 Tagen ab.",
    description:
      "Invite dialog description: how long a pending invite lasts (Render's words)",
  },
  "team.fieldEmail": {
    message: "E-Mail-Adresse",
    description: "Invite dialog email field label",
  },
  "team.fieldEmailPlaceholder": {
    message: "sara@example.com, tom@example.com, …",
    description:
      "Invite dialog email field placeholder: several addresses, comma-separated (Render's words)",
  },
  "team.fieldEmailInvalid": {
    message: "Bitte gib eine gültige E-Mail-Adresse ein",
    description:
      "Invite dialog: an entered address is malformed (Render's words)",
  },
  "team.fieldRole": {
    message: "Rolle",
    description: "Invite dialog role field label",
  },
  "team.inviteCancel": {
    message: "Abbrechen",
    description: "Invite dialog cancel button",
  },
  "team.inviteSubmit": {
    message: "Einladung senden",
    description: "Invite dialog submit button",
  },
  "team.inviteErrorPlanTitle": {
    message: "Dein Tarif lässt diese Einladung nicht zu",
    description:
      "Title of the inline alert when the workspace plan's member cap or role set blocks an invite",
  },
  "team.inviteErrorPlanCta": {
    message: "Tarif ändern",
    description:
      "Link from the blocked-invite alert to the workspace settings plan section",
  },
  "team.inviteErrorPlanLimitRole": {
    message:
      "Der Tarif {plan} bietet diese Rolle nicht an. Upgrade, um alle Rollen zu nutzen.",
    description:
      "Plan role-gate refusal in the invite dialog — shown when the chosen role isn't available on the current plan",
  },
  "team.roleFor": {
    message: "Rolle für {identity}",
    description:
      "Accessible name of a member row's role picker, naming the member (w4/150)",
  },
  "team.removeTitle": {
    message: "Teammitglied entfernen?",
    description: "Title of Render's dialog removing another member",
  },
  "team.removeSuccess": {
    message: "{identity} wurde aus {workspace} entfernt.",
    description: "Toast after another member is removed (Render's words)",
  },
  "team.removeError": {
    message:
      "Das tut uns leid. Wir konnten dieses Teammitglied nicht entfernen. Erneut versuchen?",
    description:
      "Remove dialog: the removal failed without a server reason (Render's words)",
  },
  "team.lastAdminError": {
    message: "Ein Workspace muss mindestens einen Admin behalten.",
    description: "Toast when the last-admin guard refuses a demote/remove",
  },
  "team.roleChangeTitleSelf": {
    message: "Deine Rolle zu <b>{role}</b> ändern",
    description:
      "Title of Render's role dialog on the caller's own row; <b> marks the role",
  },
  "team.roleChangeTitleMember": {
    message: "Rolle dieses Mitglieds zu <b>{role}</b> ändern",
    description:
      "Title of Render's role dialog promoting another member; <b> marks the role",
  },
  "team.roleChangeToAdminSelf": {
    message:
      "Mit der Rolle <a>Admin</a> erhältst du Zugriff auf sensible Workspace-Informationen.",
    description:
      "Role dialog body when the caller would become Admin; <a> links the role to the members docs",
  },
  "team.roleChangeToAdminMember": {
    message:
      "Mit der Rolle <a>Admin</a> erhält dieses Mitglied Zugriff auf sensible Workspace-Informationen.",
    description:
      "Role dialog body when another member would become Admin; <a> links the role to the members docs",
  },
  "team.roleChangeDemoteSelf": {
    message:
      "Als <a>{role}</a> kannst du nicht mehr auf sensible Workspace-Informationen zugreifen.",
    description:
      "Role dialog body when the caller steps down; {role} is the role with its article; <a> links it to the members docs",
  },
  "team.roleChangeNoUndo": {
    message: "Du kannst diese Aktion nicht rückgängig machen.",
    description: "Bold warning in the role dialog when the caller steps down",
  },
  "team.roleChangeConfirm": {
    message: "Ändern",
    description: "Confirm button of the role dialog",
  },
  "team.lastAdminTitle": {
    message: "Workspaces brauchen mindestens einen Admin",
    description:
      "Title of Render's dialog when the only Admin chooses another role",
  },
  "team.lastAdminRoleBody": {
    message:
      "Um deine Rolle zu ändern, gib zuerst einem anderen Mitglied die Rolle <b>Admin</b>.",
    description: "Body of the last-admin dialog; <b> marks the role name",
  },
  "team.roleChangedSelf": {
    message: "Deine Rolle ist jetzt {role}.",
    description:
      "Toast after the caller changes their own role; {role} is the role in a sentence",
  },
  "team.roleChangedMember": {
    message: "{identity} hat jetzt die Rolle {role} in {workspace}.",
    description:
      "Toast after another member's role changes; {role} is the role with its article",
  },
  "team.roleChangeErrorSelf": {
    message:
      "Deine Rolle konnte leider nicht geändert werden. Erneut versuchen?",
    description:
      "Toast when the caller's own role change fails without a server reason",
  },
  "team.roleChangeErrorMember": {
    message:
      "Die Rolle dieses Mitglieds konnte leider nicht geändert werden. Erneut versuchen?",
    description:
      "Toast when another member's role change fails without a server reason",
  },
  "team.roleLower.VIEWER": {
    message: "Betrachter",
    description:
      "The VIEWER role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleLower.CONTRIBUTOR": {
    message: "Contributor",
    description:
      "The CONTRIBUTOR role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleLower.DEVELOPER": {
    message: "Entwickler",
    description:
      "The DEVELOPER role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleLower.ADMIN": {
    message: "Admin",
    description:
      "The ADMIN role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleLower.BILLING": {
    message: "Abrechnung",
    description:
      "The BILLING role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleWithArticle.VIEWER": {
    message: "Betrachter",
    description:
      'The VIEWER role inside a sentence with its article, as in "as a developer"',
  },
  "team.roleWithArticle.CONTRIBUTOR": {
    message: "Contributor",
    description:
      'The CONTRIBUTOR role inside a sentence with its article, as in "as a developer"',
  },
  "team.roleWithArticle.DEVELOPER": {
    message: "Entwickler",
    description:
      'The DEVELOPER role inside a sentence with its article, as in "as a developer"',
  },
  "team.roleWithArticle.ADMIN": {
    message: "Admin",
    description:
      'The ADMIN role inside a sentence with its article, as in "as a developer"',
  },
  "team.roleWithArticle.BILLING": {
    message: "Abrechnung",
    description:
      'The BILLING role inside a sentence with its article, as in "as a developer"',
  },
  "team.resendInvite": {
    message: "Einladung erneut senden",
    description:
      "Pending invite row menu item: resend the invite (fresh email, refreshed expiry)",
  },
  "team.resendInviteSuccess": {
    message: "Einladung erneut an {email} gesendet",
    description: "Toast after a successful invite resend",
  },
  "team.resendInviteError": {
    message: "Diese Einladung konnte nicht erneut gesendet werden",
    description: "Toast after a failed invite resend",
  },
  "team.seatUsage": {
    message: "{used} von {limit} Plätzen",
    description:
      "Seat usage in the Team card title on a limited plan — accepted members plus pending invites over the plan cap",
  },
  "team.seatCount_one": {
    message: "{count} Platz belegt",
    description:
      "Seat count in the Team card title on an unlimited plan (no cap to show, singular)",
  },
  "team.seatCount_other": {
    message: "{count} Plätze belegt",
    description:
      "Seat count in the Team card title on an unlimited plan (no cap to show, plural)",
  },
  "team.mfaEnabled": {
    message: "2FA",
    description:
      "Badge on a member row whose account has a second factor enrolled",
  },
  "team.leaveTitle": {
    message: "Workspace verlassen?",
    description:
      "Title of Render's dialog leaving the workspace from your own row",
  },
  "team.leaveAction": {
    message: "Workspace verlassen",
    description:
      "Your own row's menu item and the Leave dialog's confirm button (Render's words)",
  },
  "team.leaveError": {
    message:
      "Das tut uns leid. Wir konnten dich nicht aus diesem Workspace entfernen. Erneut versuchen?",
    description:
      "Leave dialog: leaving failed without a server reason (Render's words)",
  },
  "team.you": {
    message: "Du",
    description: "Badge marking the caller's own row in the members table",
  },
  "team.mfaEnabledTooltip": {
    message: "Zwei-Faktor-Authentifizierung aktiviert",
    description: "Tooltip for the member-row 2FA badge",
  },
  "team.identityUnresolved": {
    message: "Nicht aufgelöst",
    description:
      "Badge on a member row whose Kratos identity lookup missed (w4/070)",
  },
  "team.identityUnresolvedTooltip": {
    message:
      "Das Konto dieses Mitglieds konnte nicht abgerufen werden. Es belegt weiterhin einen Platz, bis ein Admin es entfernt.",
    description: "Tooltip for the unresolved-identity member badge",
  },
  "team.inviteAcceptedAlready": {
    message: "Diese Einladung wurde bereits verwendet",
    description: "Toast when an invite token was already redeemed",
  },
  "team.inviteAcceptExpired": {
    message: "Diese Einladung ist abgelaufen — bitte um eine neue",
    description: "Toast when an invite token is past its expiry",
  },
  "team.inviteAcceptError": {
    message: "Diese Einladung konnte nicht angenommen werden",
    description: "Toast when redeeming an invite token fails",
  },
  "team.errorTitle": {
    message: "Das Team konnte nicht geladen werden",
    description: "Team panel generic error title",
  },
  "team.errorBody": {
    message:
      "Beim Laden der Mitglieder dieses Workspace ist etwas schiefgelaufen. Versuche es erneut.",
    description: "Team panel generic error body",
  },
  "team.role.VIEWER": {
    message: "Betrachter",
    description: "Role label — read-only",
  },
  "team.role.CONTRIBUTOR": {
    message: "Contributor",
    description: "Role label — works on resources, no sensitive fields",
  },
  "team.role.DEVELOPER": {
    message: "Entwickler",
    description: "Role label — full resource access",
  },
  "team.role.ADMIN": {
    message: "Admin",
    description: "Role label — full access incl. settings, members, billing",
  },
  "team.role.BILLING": {
    message: "Abrechnung",
    description: "Role label — billing only",
  },
  "team.twoFactorRequiredNotEnabled": {
    message: "2FA erforderlich, nicht aktiviert",
    description:
      "Badge on a member row while the workspace requires 2FA and the member has none (w22/m402)",
  },
  "team.twoFactorRequiredNotEnabledTooltip": {
    message:
      "Dieser Workspace erfordert Zwei-Faktor-Authentifizierung. Dieses Mitglied hat keinen Zugriff, bis es 2FA aktiviert.",
    description: "Tooltip for the required-but-not-enabled member badge",
  },
  "team.fieldEmailRequired": {
    message: "Bitte gib eine E-Mail-Adresse ein",
    description:
      "Invite dialog: Send pressed with no address entered (Render's words)",
  },
  "team.inviteSent": {
    message: "Deine Einladungen sind unterwegs!",
    description: "Toast after every invite went out (Render's words)",
  },
  "team.inviteErrorTitle": {
    message: "Ein Fehler ist aufgetreten.",
    description:
      "Title of the inline error in the invite dialog and in the Cancel invite, Leave and Remove dialogs (Render's words)",
  },
  "team.invitePartial": {
    message: "Einladungen konnten nicht gesendet werden an: {emails}",
    description:
      "Invite dialog: some invites went out, these addresses' did not; {emails} is a comma-separated list (Render's words)",
  },
  "team.inviteFailed": {
    message:
      "Das tut uns leid. Wir konnten diese Einladung(en) nicht senden. Erneut versuchen?",
    description:
      "Invite dialog: nothing went out and the server gave no usable reason (Render's words)",
  },
  "team.inviteAlreadyMembers": {
    message: "Diese Person(en) gehören bereits zum Workspace.",
    description:
      "Invite dialog: nothing went out because the addresses already belong to the workspace (Render's words)",
  },
  "team.hobbyWall": {
    message:
      "Arbeite mit unbegrenzt vielen Teammitgliedern zusammen – mit einem Upgrade auf den {plan}-Tarif.",
    description:
      "Footer of a Hobby workspace's Team card, beside the Pro badge and Upgrade, where Render hides Invite; {plan} is the Pro plan's name (Render's words, w10/081)",
  },
  "team.inviteSeatLimit": {
    message:
      "Das Platzlimit des Workspace ist überschritten. Bitte führe ein Upgrade durch oder entferne eine E-Mail-Adresse.",
    description:
      "Invite dialog: the entered addresses outnumber the plan's seats left, or the server refused the invite at the seat cap (Render's words)",
  },
  "team.invitePaymentInfo": {
    message:
      "Bitte füge Zahlungsinformationen für dieses Team hinzu, bevor du Mitglieder einlädst.",
    description:
      "Invite dialog: bex-api refused the invite because the workspace needs payment info, a paid plan with no payment method (PAYMENT_REQUIRED) or billing enforcement (BILLING_ENFORCED) (Render's words, w10/071)",
  },
  "team.youSuffix": {
    message: "(du)",
    description:
      "Muted marker after the caller's own email in the Team table (Render's words)",
  },
  "team.rowActions": {
    message: "Aktionen für {identity}",
    description:
      "Accessible name of a Team row's menu button, naming the member or invite",
  },
  "team.pendingInvite": {
    message: "Ausstehende Einladung",
    description:
      "Badge on a pending invite's row in the Team table (Render's words)",
  },
  "team.inviteExpires": {
    message: "Läuft {when} ab",
    description:
      "Pending invite badge tooltip; {when} is a relative time such as 'in 7 days' (Render's words)",
  },
  "team.inviteExpired": {
    message: "{when} abgelaufen",
    description:
      "Pending invite badge tooltip once the invite lapsed; {when} is a relative time such as '2 days ago' (Render's words)",
  },
  "team.resetSearch": {
    message: "Suche zurücksetzen",
    description:
      "Link clearing a Team or org Members search that matched nothing (Render's words)",
  },
  "team.inviteSearched": {
    message: "{email} einladen",
    description:
      "Link opening the invite dialog with the searched address when a Team search for a valid email matches nothing (Render's words)",
  },
  "team.removeAction": {
    message: "Teammitglied entfernen",
    description:
      "Another member's row menu item and the Remove dialog's confirm button (Render's words)",
  },
  "team.cancelInviteAction": {
    message: "Einladung zurückziehen",
    description:
      "Pending invite row menu item and the Cancel invite dialog's confirm button (Render's words)",
  },
  "team.cancelInviteTitle": {
    message: "Einladung zurückziehen?",
    description: "Title of Render's dialog cancelling a pending invite",
  },
  "team.cancelInviteBody": {
    message:
      "Wenn du die Einladung zurückziehst, kann <b>{email}</b> deinem Workspace nicht mehr beitreten.",
    description:
      "Body of the Cancel invite dialog; <b> marks the invited email (Render's words)",
  },
  "team.cancelInviteSuccess": {
    message: "Die Einladung für {email} zu {workspace} wurde zurückgezogen.",
    description: "Toast after a pending invite is cancelled (Render's words)",
  },
  "team.cancelInviteError": {
    message:
      "Das tut uns leid. Wir konnten diese Einladung nicht zurückziehen. Erneut versuchen?",
    description:
      "Cancel invite dialog: cancelling failed without a server reason (Render's words)",
  },
  "team.leaveBody": {
    message: "Du verlierst den Zugriff auf die Ressourcen dieses Workspace.",
    description: "Body of the Leave workspace dialog (Render's words)",
  },
  "team.leaveSuccess": {
    message: "Du hast {workspace} verlassen.",
    description: "Toast after you leave a workspace (Render's words)",
  },
  "team.removeBody": {
    message:
      "Dieses Mitglied verliert den Zugriff auf die Ressourcen in diesem Workspace.",
    description: "Body of the Remove team member dialog (Render's words)",
  },
  "team.removeKeysBody": {
    message:
      "Aktualisiere alle Services oder Workflows, die die Git-Zugangsdaten oder API-Schlüssel von <b>{identity}</b> verwenden.",
    description:
      "Remove dialog: removal also ends the member's API keys here (w2/m163), so whatever uses them must be updated; <b> marks the member (Render's words)",
  },
  "team.lastAdminLeaveBody": {
    message:
      "Um den Workspace zu verlassen, gib zuerst einem anderen Mitglied die Rolle <b>Admin</b>.",
    description:
      "Body of the last-admin dialog when the only Admin chooses Leave workspace; <b> marks the role name (Render's words)",
  },
  "team.fieldRoleHelp": {
    message: "Mehr über <a>Mitgliederrollen</a> erfahren.",
    description:
      "Help under the invite dialog's role picker; <a> links to the members docs (Render's words)",
  },
  "team.roleDescription.VIEWER": {
    message: "Hat nur Lesezugriff auf die Ressourcen des Workspace",
    description:
      "The Viewer role's description under it in the role pickers (Render's words)",
  },
  "team.roleDescription.CONTRIBUTOR": {
    message: "Hat eingeschränkten Verwaltungszugriff auf bestehende Ressourcen",
    description:
      "The Contributor role's description under it in the role pickers (Render's words)",
  },
  "team.roleDescription.DEVELOPER": {
    message:
      "Hat vollen Zugriff auf die Ressourcen des Workspace (außer in geschützten Umgebungen)",
    description:
      "The Developer role's description under it in the role pickers (Render's words)",
  },
  "team.roleDescription.ADMIN": {
    message:
      "Hat vollen Zugriff auf alle Ressourcen, Einstellungen und die Abrechnung des Workspace",
    description:
      "The Admin role's description under it in the role pickers (Render's words)",
  },
  "team.roleDescription.BILLING": {
    message: "Verwaltet die Abrechnung und die Zahlungsdaten des Workspace",
    description:
      "The Billing role's description under it in the role pickers (Render's words)",
  },
};

export default deTeam;

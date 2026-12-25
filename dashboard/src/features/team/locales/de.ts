const deTeam: Record<string, string> = {
  "team.title": "Team",
  "team.description":
    "Die Personen in diesem Workspace und was sie tun können. Lade Teammitglieder per E-Mail ein und weise ihnen eine Rolle zu; Rollen gelten für jede Ressource.",
  "team.searchLabel": "Mitglieder suchen",
  "team.searchPlaceholder": "Mitglieder suchen",
  "team.emptyTitle": "Noch keine Mitglieder",
  "team.emptyBody":
    "Lade jemanden ein, um in diesem Workspace zusammenzuarbeiten.",
  "team.noMatchesTitle": "Keine passenden Ergebnisse",
  "team.colMember": "E-Mail des Mitglieds",
  "team.colRole": "Rolle",
  "team.invite": "Einladen",
  "team.inviteTitle": "Teammitglieder einladen",
  "team.inviteDescription": "Ausstehende Einladungen laufen nach 7 Tagen ab.",
  "team.fieldEmail": "E-Mail-Adresse",
  "team.fieldEmailPlaceholder": "sara@example.com, tom@example.com, …",
  "team.fieldEmailInvalid": "Bitte gib eine gültige E-Mail-Adresse ein",
  "team.fieldRole": "Rolle",
  "team.inviteCancel": "Abbrechen",
  "team.inviteSubmit": "Einladung senden",
  "team.inviteErrorPlanTitle": "Dein Tarif lässt diese Einladung nicht zu",
  "team.inviteErrorPlanCta": "Tarif ändern",
  "team.inviteErrorPlanLimitRole":
    "Der Tarif {plan} bietet diese Rolle nicht an. Upgrade, um alle Rollen zu nutzen.",
  "team.roleFor": "Rolle für {identity}",
  "team.removeTitle": "Teammitglied entfernen?",
  "team.removeSuccess": "{identity} wurde aus {workspace} entfernt.",
  "team.removeError":
    "Das tut uns leid. Wir konnten dieses Teammitglied nicht entfernen. Erneut versuchen?",
  "team.lastAdminError": "Ein Workspace muss mindestens einen Admin behalten.",
  "team.roleChangeTitleSelf": "Deine Rolle zu <b>{role}</b> ändern",
  "team.roleChangeTitleMember":
    "Rolle dieses Mitglieds zu <b>{role}</b> ändern",
  "team.roleChangeToAdminSelf":
    "Mit der Rolle <a>Admin</a> erhältst du Zugriff auf sensible Workspace-Informationen.",
  "team.roleChangeToAdminMember":
    "Mit der Rolle <a>Admin</a> erhält dieses Mitglied Zugriff auf sensible Workspace-Informationen.",
  "team.roleChangeDemoteSelf":
    "Als <a>{role}</a> kannst du nicht mehr auf sensible Workspace-Informationen zugreifen.",
  "team.roleChangeNoUndo": "Du kannst diese Aktion nicht rückgängig machen.",
  "team.roleChangeConfirm": "Ändern",
  "team.lastAdminTitle": "Workspaces brauchen mindestens einen Admin",
  "team.lastAdminRoleBody":
    "Um deine Rolle zu ändern, gib zuerst einem anderen Mitglied die Rolle <b>Admin</b>.",
  "team.roleChangedSelf": "Deine Rolle ist jetzt {role}.",
  "team.roleChangedMember":
    "{identity} hat jetzt die Rolle {role} in {workspace}.",
  "team.roleChangeErrorSelf":
    "Deine Rolle konnte leider nicht geändert werden. Erneut versuchen?",
  "team.roleChangeErrorMember":
    "Die Rolle dieses Mitglieds konnte leider nicht geändert werden. Erneut versuchen?",
  "team.roleLower.VIEWER": "Betrachter",
  "team.roleLower.CONTRIBUTOR": "Contributor",
  "team.roleLower.DEVELOPER": "Entwickler",
  "team.roleLower.ADMIN": "Admin",
  "team.roleLower.BILLING": "Abrechnung",
  "team.roleWithArticle.VIEWER": "Betrachter",
  "team.roleWithArticle.CONTRIBUTOR": "Contributor",
  "team.roleWithArticle.DEVELOPER": "Entwickler",
  "team.roleWithArticle.ADMIN": "Admin",
  "team.roleWithArticle.BILLING": "Abrechnung",
  "team.resendInvite": "Einladung erneut senden",
  "team.resendInviteSuccess": "Einladung erneut an {email} gesendet",
  "team.resendInviteError":
    "Diese Einladung konnte nicht erneut gesendet werden",
  "team.seatUsage": "{used} von {limit} Plätzen",
  "team.seatCount_one": "{count} Platz belegt",
  "team.seatCount_other": "{count} Plätze belegt",
  "team.mfaEnabled": "2FA",
  "team.leaveTitle": "Workspace verlassen?",
  "team.leaveAction": "Workspace verlassen",
  "team.leaveError":
    "Das tut uns leid. Wir konnten dich nicht aus diesem Workspace entfernen. Erneut versuchen?",
  "team.you": "Du",
  "team.mfaEnabledTooltip": "Zwei-Faktor-Authentifizierung aktiviert",
  "team.identityUnresolved": "Nicht aufgelöst",
  "team.identityUnresolvedTooltip":
    "Das Konto dieses Mitglieds konnte nicht abgerufen werden. Es belegt weiterhin einen Platz, bis ein Admin es entfernt.",
  "team.inviteAcceptedAlready": "Diese Einladung wurde bereits verwendet",
  "team.inviteAcceptExpired":
    "Diese Einladung ist abgelaufen — bitte um eine neue",
  "team.inviteAcceptError": "Diese Einladung konnte nicht angenommen werden",
  "team.errorTitle": "Das Team konnte nicht geladen werden",
  "team.errorBody":
    "Beim Laden der Mitglieder dieses Workspace ist etwas schiefgelaufen. Versuche es erneut.",
  "team.role.VIEWER": "Betrachter",
  "team.role.CONTRIBUTOR": "Contributor",
  "team.role.DEVELOPER": "Entwickler",
  "team.role.ADMIN": "Admin",
  "team.role.BILLING": "Abrechnung",
  "team.twoFactorRequiredNotEnabled": "2FA erforderlich, nicht aktiviert",
  "team.twoFactorRequiredNotEnabledTooltip":
    "Dieser Workspace erfordert Zwei-Faktor-Authentifizierung. Dieses Mitglied hat keinen Zugriff, bis es 2FA aktiviert.",
  "team.fieldEmailRequired": "Bitte gib eine E-Mail-Adresse ein",
  "team.inviteSent": "Deine Einladungen sind unterwegs!",
  "team.inviteErrorTitle": "Ein Fehler ist aufgetreten.",
  "team.invitePartial":
    "Einladungen konnten nicht gesendet werden an: {emails}",
  "team.inviteFailed":
    "Das tut uns leid. Wir konnten diese Einladung(en) nicht senden. Erneut versuchen?",
  "team.inviteAlreadyMembers":
    "Diese Person(en) gehören bereits zum Workspace.",
  "team.hobbyWall":
    "Arbeite mit unbegrenzt vielen Teammitgliedern zusammen – mit einem Upgrade auf den {plan}-Tarif.",
  "team.inviteSeatLimit":
    "Das Platzlimit des Workspace ist überschritten. Bitte führe ein Upgrade durch oder entferne eine E-Mail-Adresse.",
  "team.invitePaymentInfo":
    "Bitte füge Zahlungsinformationen für dieses Team hinzu, bevor du Mitglieder einlädst.",
  "team.youSuffix": "(du)",
  "team.rowActions": "Aktionen für {identity}",
  "team.pendingInvite": "Ausstehende Einladung",
  "team.inviteExpires": "Läuft {when} ab",
  "team.inviteExpired": "{when} abgelaufen",
  "team.resetSearch": "Suche zurücksetzen",
  "team.inviteSearched": "{email} einladen",
  "team.removeAction": "Teammitglied entfernen",
  "team.cancelInviteAction": "Einladung zurückziehen",
  "team.cancelInviteTitle": "Einladung zurückziehen?",
  "team.cancelInviteBody":
    "Wenn du die Einladung zurückziehst, kann <b>{email}</b> deinem Workspace nicht mehr beitreten.",
  "team.cancelInviteSuccess":
    "Die Einladung für {email} zu {workspace} wurde zurückgezogen.",
  "team.cancelInviteError":
    "Das tut uns leid. Wir konnten diese Einladung nicht zurückziehen. Erneut versuchen?",
  "team.leaveBody":
    "Du verlierst den Zugriff auf die Ressourcen dieses Workspace.",
  "team.leaveSuccess": "Du hast {workspace} verlassen.",
  "team.removeBody":
    "Dieses Mitglied verliert den Zugriff auf die Ressourcen in diesem Workspace.",
  "team.removeKeysBody":
    "Aktualisiere alle Services oder Workflows, die die Git-Zugangsdaten oder API-Schlüssel von <b>{identity}</b> verwenden.",
  "team.lastAdminLeaveBody":
    "Um den Workspace zu verlassen, gib zuerst einem anderen Mitglied die Rolle <b>Admin</b>.",
  "team.fieldRoleHelp": "Mehr über <a>Mitgliederrollen</a> erfahren.",
  "team.roleDescription.VIEWER":
    "Hat nur Lesezugriff auf die Ressourcen des Workspace",
  "team.roleDescription.CONTRIBUTOR":
    "Hat eingeschränkten Verwaltungszugriff auf bestehende Ressourcen",
  "team.roleDescription.DEVELOPER":
    "Hat vollen Zugriff auf die Ressourcen des Workspace (außer in geschützten Umgebungen)",
  "team.roleDescription.ADMIN":
    "Hat vollen Zugriff auf alle Ressourcen, Einstellungen und die Abrechnung des Workspace",
  "team.roleDescription.BILLING":
    "Verwaltet die Abrechnung und die Zahlungsdaten des Workspace",
};

export default deTeam;

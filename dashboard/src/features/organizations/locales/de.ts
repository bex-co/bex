const deOrganizations: Record<string, string> = {
  "organizations.switcherOrganization": "Organisation",
  "organizations.navLabel": "Seiten der Organisation",
  "organizations.navWorkspaces": "Workspaces",
  "organizations.navMembers": "Mitglieder",
  "organizations.navSettings": "Einstellungen",
  "organizations.untitled": "Organisation",
  "organizations.workspacesTitle": "Workspaces der Organisation",
  "organizations.membersTitle": "Mitglieder der Organisation",
  "organizations.settingsTitle": "Einstellungen der Organisation",
  "organizations.workspacesDescription":
    "Eine Organisation fasst beliebig viele Workspaces, jeden im Plan der Organisation und ohne Aufpreis.",
  "organizations.membersDescription":
    "Inhaber verwalten die Organisation, Mitglieder treten ihren Workspaces bei, und Gäste erreichen einen einzigen Workspace.",
  "organizations.settingsDescription":
    "Der Name der Organisation und ihr Audit-Log.",
  "organizations.roleOwner": "Inhaber",
  "organizations.roleMember": "Mitglied",
  "organizations.roleGuest": "Gast",
  "organizations.notFoundTitle": "Organisation nicht gefunden",
  "organizations.notFoundBody":
    "Sie existiert nicht, oder du bist kein Mitglied.",
  "organizations.errorTitle": "Die Organisation konnte nicht geladen werden",
  "organizations.errorBody": "Versuche es gleich noch einmal.",

  "organizations.workspacesCardTitle": "Workspaces",
  "organizations.workspacesCardDescription":
    "Jedes Mitglied kann einem öffentlichen Workspace beitreten. Für einen Workspace nur auf Einladung braucht es die Einladung eines seiner Admins.",
  "organizations.colWorkspace": "Workspace",
  "organizations.colPrivacy": "Zugang",
  "organizations.primary": "Primär",
  "organizations.workspacesEmptyTitle": "Keine Workspaces zum Anzeigen",
  "organizations.workspacesEmptyBody":
    "Hier erscheinen die Workspaces dieser Organisation, die du sehen kannst.",
  "organizations.open": "Öffnen",
  "organizations.join": "Beitreten",
  "organizations.joinAsAdmin": "Als Admin beitreten",
  "organizations.joined": "Du bist {workspace} beigetreten.",
  "organizations.joinedAsAdmin": "Du bist jetzt Admin von {workspace}.",
  "organizations.joinFailed": "Beitritt zu {workspace} fehlgeschlagen.",
  "organizations.newWorkspace": "Neuer Workspace",
  "organizations.createDescription":
    "Du wirst sein erster Admin und kannst sofort Services anlegen.",
  "organizations.fieldName": "Name",
  "organizations.fieldOrganization": "Organisation",
  "organizations.fieldPrivacy": "Zugang",
  "organizations.planIncluded": "Im Plan deiner Organisation enthalten",
  "organizations.planIncludedDetail": "Plan {plan}, ohne Aufpreis",
  "organizations.createSubmit": "Workspace erstellen",
  "organizations.createOwnerOnlyTitle":
    "Nur Inhaber können Workspaces erstellen",
  "organizations.createOwnerOnlyBody":
    "Bitte einen Inhaber der Organisation, einen Workspace in dieser Organisation zu erstellen.",
  "organizations.backToWorkspaces": "Zurück zu Workspaces",
  "organizations.cancel": "Abbrechen",
  "organizations.workspaceCreated": "{workspace} wurde erstellt.",
  "organizations.createFailed": "Der Workspace konnte nicht erstellt werden.",

  "organizations.membersCardTitle": "Mitglieder",
  "organizations.membersCardDescription":
    "Alle Personen der Organisation mit ihrer Rolle darin. Workspace-Rollen legst du im jeweiligen Workspace fest.",
  "organizations.colMemberEmail": "E-Mail des Mitglieds",
  "organizations.colWorkspaces": "Workspaces",
  "organizations.removeTitle": "Dieses Mitglied entfernen?",
  "organizations.removed": "{identity} wurde aus dieser Organisation entfernt.",
  "organizations.removeFailed":
    "Wir konnten {identity} nicht aus dieser Organisation entfernen. Erneut versuchen?",
  "organizations.roleChanged": "{identity} ist jetzt {role}.",
  "organizations.roleChangeFailed": "Die Rolle konnte nicht geändert werden.",
  "organizations.membersForbiddenTitle": "Gäste sehen keine Mitglieder",
  "organizations.membersForbiddenBody":
    "Nur Inhaber und Mitglieder der Organisation sehen, wer dazugehört.",
  "organizations.membersErrorTitle":
    "Die Mitglieder konnten nicht geladen werden",
  "organizations.invite": "Einladen",
  "organizations.inviteTitle": "Teammitglieder zu {organization} einladen",
  "organizations.inviteDescription":
    "Ausstehende Einladungen laufen nach 7 Tagen ab.",
  "organizations.fieldEmail": "E-Mail-Adresse",
  "organizations.fieldEmailInvalid":
    "Bitte gib eine gültige E-Mail-Adresse ein",
  "organizations.inviteSubmit": "Einladung senden",
  "organizations.inviteFailed":
    "Das tut uns leid. Wir konnten diese Einladung(en) nicht senden. Erneut versuchen?",
  "organizations.pendingTitle": "Ausstehende Einladungen",
  "organizations.colEmail": "E-Mail",

  "organizations.nameTitle": "Name der Organisation",
  "organizations.nameDescription":
    "Erscheint für alle in der Organisation im Workspace-Menü.",
  "organizations.nameSaved": "Die Organisation heißt jetzt {name}.",
  "organizations.renameFailed":
    "Die Organisation konnte nicht umbenannt werden.",
  "organizations.nameOwnerOnly":
    "Nur Inhaber können die Organisation umbenennen.",
  "organizations.nameEdit": "Namen der Organisation bearbeiten",
  "organizations.auditTitle": "Audit-Logs",
  "organizations.auditDescription":
    "Exportiere die eigenen Ereignisse der Organisation, etwa zu Mitgliedern, Workspaces und Einstellungen, als CSV. Sie stehen in keinem Workspace-Log, und jeder Export umfasst höchstens {days} Tage.",

  "organizations.errorNotFound":
    "Diese Organisation existiert nicht, oder du bist kein Mitglied.",
  "organizations.errorForbidden":
    "Dazu hast du in dieser Organisation keine Berechtigung.",
  "organizations.errorLastOwner":
    "Eine Organisation braucht mindestens einen Inhaber. Mach zuerst jemand anderen zum Inhaber.",
  "organizations.errorMemberLastAdmin":
    "Diese Person ist der letzte Admin von {workspace}. Mach zuerst jemand anderen zum Admin.",
  "organizations.errorAlreadyMember":
    "Diese Person ist bereits in der Organisation.",
  "organizations.errorGuestSingleWorkspace":
    "Ein Gast gehört zu genau einem Workspace der Organisation. Mach die Person zum Mitglied, um ihr mehr zu geben.",
  "organizations.errorOwnRole":
    "Du kannst deine eigene Rolle in der Organisation nicht ändern. Bitte einen anderen Inhaber darum.",
  "organizations.errorRemoveSelf":
    "Du kannst dich nicht selbst aus der Organisation entfernen.",
  "organizations.errorInvalidPrivacy":
    "Wähle Öffentlich oder Nur auf Einladung.",
  "organizations.securityTitle": "Sicherheit",
  "organizations.securityDescription":
    "Konfiguriere zusätzliche Sicherheitsmaßnahmen für alle Mitglieder dieser Organisation.",
  "organizations.securityOwnerOnly":
    "Nur Inhaber können diese Einstellungen ändern.",
  "organizations.securityEdit": "Bearbeiten",
  "organizations.securitySave": "Speichern",
  "organizations.loginMethodTitle": "Anmeldemethode erzwingen",
  "organizations.loginMethodDescription":
    "Verlange von Mitgliedern, sich mit einer der ausgewählten Methoden anzumelden.",
  "organizations.loginMethodsLabel": "Anmeldemethoden",
  "organizations.loginMethodOptionPassword": "E-Mail und Passwort",
  "organizations.loginMethodOptionGoogle": "Mit Google anmelden",
  "organizations.loginMethodLabelNone":
    "einer beliebigen aktivierten Anmeldemethode",
  "organizations.loginMethodLabelPassword": "E-Mail und Passwort",
  "organizations.loginMethodLabelGoogle": "Google",
  "organizations.loginMethodLabelPasswordGoogle": "Passwort oder Google",
  "organizations.loginMethodRequireTitle": "Anmeldung mit {label} verlangen",
  "organizations.loginMethodRequireImpact":
    "Wenn du die Anmeldung mit {label} verlangst, verlieren einige Mitglieder den Zugriff auf deine Organisation.",
  "organizations.loginMethodRequireImpactKeys":
    "Ihre API-Schlüssel werden ebenfalls deaktiviert, was Dienste beeinträchtigt, die auf sie angewiesen sind.",
  "organizations.loginMethodRequireNoImpact":
    "Mitglieder deiner Organisation müssen sich künftig mit {label} anmelden.",
  "organizations.loginMethodImpactSummary": "Zusammenfassung",
  "organizations.loginMethodImpactMembersTab": "Mitglieder ({total})",
  "organizations.loginMethodImpactApiKeysTab": "API-Schlüssel ({total})",
  "organizations.loginMethodImpactSshKeysTab": "SSH-Schlüssel ({total})",
  "organizations.loginMethodImpactHeading":
    "Auswirkungen beim Erzwingen der Anmeldung mit {label}",
  "organizations.loginMethodImpactReauth":
    "Mitglieder müssen sich erneut per SSO authentifizieren",
  "organizations.loginMethodImpactApiKeys":
    "API-Schlüssel werden <critical>deaktiviert</critical>",
  "organizations.loginMethodImpactSshKeys":
    "SSH-Schlüssel werden <critical>deaktiviert</critical>",
  "organizations.loginMethodImpactKeysWarning":
    "API-Aufrufe mit diesen API-Schlüsseln schlagen fehl, solange sie deaktiviert sind.",
  "organizations.loginMethodImpactMembersIntro":
    "Diese Mitglieder müssen sich erneut per SSO authentifizieren, um auf deine Organisation und ihre Ressourcen zuzugreifen.",
  "organizations.loginMethodImpactApiKeysIntro":
    "Diese API-Schlüssel bleiben <critical>deaktiviert</critical>, bis ihr Besitzer sich erneut per SSO authentifiziert.",
  "organizations.loginMethodImpactSshKeysIntro":
    "Diese SSH-Schlüssel bleiben <critical>deaktiviert</critical>, bis ihr Besitzer sich mit einer erforderlichen Methode anmeldet und sie erneut hinzufügt.",
  "organizations.loginMethodImpactColEmail": "E-Mail",
  "organizations.loginMethodImpactColApiKeyOwner":
    "Besitzer des API-Schlüssels",
  "organizations.loginMethodImpactColSshKeyOwner":
    "Besitzer des SSH-Schlüssels",
  "organizations.loginMethodImpactColLastUsed": "Zuletzt verwendet",
  "organizations.loginMethodImpactColKeyName": "Name",
  "organizations.sudoPrompt": "Gib unten {phrase} ein, um zu bestätigen.",
  "organizations.loginMethodAllowAnyTitle": "Jede Anmeldemethode erlauben",
  "organizations.loginMethodAllowAnyBody":
    "Mitglieder deiner Organisation müssen sich nicht mehr mit {label} anmelden.",
  "organizations.securityCloseModal": "Dialog schließen",
  "organizations.loginMethodSignInTitle": "Mit {label} anmelden",
  "organizations.loginMethodSignInBody":
    "Du kannst Single Sign-On für deine Organisation erst erzwingen, wenn du dich mit {label} angemeldet hast.",
  "organizations.loginMethodRequiredToast":
    "Die Anmeldung mit {label} ist jetzt erforderlich.",
  "organizations.loginMethodNoLongerRequiredToast":
    "Die Anmeldung mit {label} ist nicht mehr erforderlich.",
  "organizations.loginMethodError":
    "Wir konnten die erforderliche Authentifizierungsmethode für deine Organisation nicht aktualisieren. Erneut versuchen?",
  "organizations.loginMethodErrorOwnerNotSignedIn":
    "Melde dich mit {label} an, bevor du das in dieser Organisation verlangst, sonst sperrst du dich selbst aus.",
  "organizations.loginMethodErrorUnavailable":
    "Die Erzwingung der Anmeldemethode ist nicht verfügbar: Diese Installation kann nicht prüfen, wie sich Mitglieder anmelden.",
  "organizations.loginMethodErrorPlan":
    "Der Tarif deiner Organisation enthält keine Erzwingung der Anmeldemethode.",
  "organizations.twoFactorTitle":
    "Zwei-Faktor-Authentifizierung (2FA) erzwingen",
  "organizations.twoFactorDescription":
    "Lege fest, ob sich Mitglieder mit einer zweiten Form der Authentifizierung anmelden müssen.",
  "organizations.twoFactorSelectLabel":
    "Zwei-Faktor-Authentifizierung verlangen",
  "organizations.twoFactorSelectPlaceholder": "Option auswählen",
  "organizations.twoFactorChoiceNone": "2FA nicht erzwingen",
  "organizations.twoFactorChoiceEveryone": "2FA für alle Benutzer erzwingen",
  "organizations.twoFactorEnforceTitle":
    "Zwei-Faktor-Authentifizierung erzwingen",
  "organizations.twoFactorEnforceBody":
    "Mitglieder verlieren den Zugriff auf deine Organisation und ihre Ressourcen, bis sie die Zwei-Faktor-Authentifizierung aktivieren.",
  "organizations.twoFactorNeededTitle":
    "Du hast die Zwei-Faktor-Authentifizierung nicht aktiviert",
  "organizations.twoFactorNeededBody":
    "Du kannst die Zwei-Faktor-Authentifizierung für deine Organisation erst erzwingen, wenn du sie für dich selbst aktiviert hast.",
  "organizations.twoFactorEnforcedToast":
    "Zwei-Faktor-Authentifizierung wird jetzt erzwungen.",
  "organizations.twoFactorAllowedToast":
    "Anmeldung ohne Zwei-Faktor-Authentifizierung ist jetzt erlaubt.",
  "organizations.twoFactorError":
    "Wir konnten die Einstellungen zur Zwei-Faktor-Authentifizierung für deine Organisation nicht aktualisieren. Erneut versuchen?",
  "organizations.auditNoPermission":
    "Du hast keine Berechtigung für diese Aktion.",
  "organizations.auditKeysTitle": "API-Schlüssel für Audit-Logs",
  "organizations.auditKeysDescription":
    "Erstelle API-Schlüssel mit reinem Lesezugriff auf alle Audit-Logs dieser Organisation und ihrer Workspaces.",
  "organizations.auditKeysCreate": "API-Schlüssel erstellen",
  "organizations.auditKeysNoPermission":
    "Du hast keine Berechtigung, die API-Schlüssel dieser Organisation zu verwalten.",
  "organizations.auditKeysLoading": "API-Schlüssel werden geladen…",
  "organizations.auditKeysLoadFailed":
    "Die API-Schlüssel deiner Organisation konnten nicht geladen werden.",
  "organizations.auditKeysRetry": "Erneut versuchen",
  "organizations.auditKeysEmpty": "Keine API-Schlüssel ausgestellt.",
  "organizations.auditKeysColName": "Name",
  "organizations.auditKeysColKey": "Schlüssel",
  "organizations.auditKeysColCreated": "Erstellt",
  "organizations.auditKeysColLastUsed": "Zuletzt verwendet",
  "organizations.auditKeysNeverUsed": "Nie",
  "organizations.auditKeysActions": "Aktionen für {label}",
  "organizations.auditKeysRevoke": "Widerrufen",
  "organizations.auditKeysRevokeTitle": "API-Schlüssel widerrufen",
  "organizations.auditKeysRevokeBody":
    "„{label}“ kann nicht mehr auf die Audit-Logs deiner Organisation zugreifen.",
  "organizations.auditKeysRevokeCancel": "Abbrechen",
  "organizations.auditKeysRevokeConfirm": "API-Schlüssel widerrufen",
  "organizations.auditKeysRevokeFailed":
    "Dein API-Schlüssel konnte nicht widerrufen werden. Versuche es erneut.",
  "organizations.auditKeysCreateTitle": "API-Schlüssel erstellen",
  "organizations.auditKeysCreatedTitle": "API-Schlüssel erstellt",
  "organizations.auditKeysCreateHint":
    "Gib deinem API-Schlüssel einen eindeutigen Namen, etwa „agent“ oder „laptop“.",
  "organizations.auditKeysNameLabel": "Name des API-Schlüssels",
  "organizations.auditKeysNamePlaceholder": "Name",
  "organizations.auditKeysGenerate": "API-Schlüssel generieren",
  "organizations.auditKeysClose": "Schließen",
  "organizations.auditKeysDone": "Fertig",
  "organizations.auditKeysSaveNow":
    "Speichere diesen API-Schlüssel jetzt. Du kannst ihn später nicht mehr sehen.",
  "organizations.auditKeysKeyLabel": "API-Schlüssel",
  "organizations.auditKeysCopy": "API-Schlüssel kopieren",
  "organizations.auditKeysCopied": "Kopiert",
  "organizations.auditKeysCopyFailed":
    "Der Schlüssel konnte nicht kopiert werden.",
  "organizations.auditKeysCreateFailed":
    "Dein API-Schlüssel konnte nicht erstellt werden. Versuche es erneut.",
  "organizations.auditKeysTooMany":
    "Du hast zu viele Schlüssel erstellt. Versuche es später erneut.",
  "organizations.memberActions": "Aktionen für {identity}",
  "organizations.viewDetails": "Details anzeigen",
  "organizations.removeMemberItem": "Mitglied entfernen",
  "organizations.membersTab": "Mitglieder",
  "organizations.colInviteExpiry": "Ablauf der Einladung",
  "organizations.inviteActions": "Aktionen für {email}",
  "organizations.cancelInvite": "Einladung zurückziehen",
  "organizations.cancelInviteTitle": "Einladung zurückziehen?",
  "organizations.cancelInviteBody":
    "Wenn du die an <b>{email}</b> gesendete Einladung zurückziehst, kann diese Person deiner Organisation nicht mehr beitreten.",
  "organizations.inviteCanceled": "Einladung für {email} zurückgezogen.",
  "organizations.cancelInviteFailed":
    "Wir konnten die Einladung für {email} nicht zurückziehen. Erneut versuchen?",
  "organizations.promoteItem": "Zum Inhaber machen",
  "organizations.demoteItem": "Als Inhaber zurückstufen",
  "organizations.makeGuestItem": "Zum Gast machen",
  "organizations.makeMemberItem": "Zum Mitglied machen",
  "organizations.promoteTitle": "Dieses Mitglied befördern?",
  "organizations.promoteDescription":
    "Bestätige, dass du <who>{identity}</who> befördern möchtest",
  "organizations.promoteBody":
    "Wenn du <b>{identity}</b> zum <b>Inhaber</b> machst, erhält diese Person Zugriff auf vertrauliche Informationen der Organisation.",
  "organizations.promoteConfirm": "Zum Inhaber machen",
  "organizations.promoted": "{identity} ist jetzt Inhaber.",
  "organizations.promoteFailed":
    "Wir konnten {identity} nicht zum Inhaber machen. Erneut versuchen?",
  "organizations.demoted": "{identity} ist kein Inhaber mehr.",
  "organizations.demoteFailed":
    "Wir konnten {identity} nicht als Inhaber zurückstufen. Erneut versuchen?",
  "organizations.removeDescription":
    "Bestätige, dass du <who>{identity}</who> entfernen möchtest",
  "organizations.removeBody":
    "Wenn du <b>{identity}</b> aus deiner Organisation entfernst, wird diese Person auch aus allen Workspaces der Organisation entfernt:",
  "organizations.detailsOwner": "Inhaber",
  "organizations.detailsWorkspaces": "Workspaces",
  "organizations.detailsNoWorkspaces": "Keine Workspaces",
  "organizations.detailsNoWorkspacesBody":
    "Dieses Mitglied wurde noch in keinen Workspace eingeladen.",
  "organizations.detailsLoginStatus": "Anmelde- und Authentifizierungsstatus",
  "organizations.detailsLoginStatusLoading": "Anmeldestatus wird geladen…",
  "organizations.loginMethodPassword": "Passwort",
  "organizations.loginSignedIn": "Angemeldet",
  "organizations.loginNotSignedIn": "Nicht angemeldet",
  "organizations.loginTwoFactor": "Zwei-Faktor-Authentifizierung",
  "organizations.loginTwoFactorEnabled": "Aktiviert",
  "organizations.loginTwoFactorNotEnabled": "Nicht aktiviert",
  "organizations.detailsClose": "Schließen",
  "organizations.fieldEmailPlaceholder": "sara@example.com, tom@example.com, …",
  "organizations.fieldEmailRequired": "Bitte gib eine E-Mail-Adresse ein",
  "organizations.inviteSent": "Deine Einladungen sind unterwegs!",
  "organizations.inviteErrorTitle": "Ein Fehler ist aufgetreten.",
  "organizations.invitePartial":
    "Einladungen konnten nicht gesendet werden an: {emails}",
  "organizations.inviteAlreadyMembers":
    "Diese Person(en) sind bereits Mitglieder deiner Organisation.",
  "organizations.inviteAlreadyInvited":
    "Diese Person(en) sind bereits in deine Organisation eingeladen.",
};

export default deOrganizations;

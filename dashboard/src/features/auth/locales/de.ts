const deAuth: Record<string, string> = {
  "auth.loginTitle": "Willkommen zurück",
  "auth.loginSubtitle": "Melde dich bei deinem Konto an",
  "auth.registerTitle": "Erstelle dein Konto",
  "auth.registerSubtitle": "Gib deine Daten ein, um loszulegen",
  "auth.alreadySignedInTitle": "Bereits angemeldet",
  "auth.loginSignedInSubtitle":
    "Dieser Browser ist als {email} angemeldet, daher kann diese Anmeldung nicht fortgesetzt werden. Wenn du ein anderes Konto verwendest, wird dieses abgemeldet und du meldest dich noch einmal an.",
  "auth.registerSignedInSubtitle":
    "Dieser Browser ist als {email} angemeldet, daher kann diese Registrierung nicht fortgesetzt werden. Wenn du ein anderes Konto verwendest, wird dieses abgemeldet und du registrierst dich mit einem neuen Code noch einmal.",
  "auth.forgotPasswordTitle": "Setze dein Passwort zurück",
  "auth.forgotPasswordSubtitle":
    "Gib die E-Mail-Adresse deines Kontos ein, um einen einmaligen Zugangscode zu erhalten",
  "auth.forgotPasswordSignedInSubtitle":
    "Dieser Browser ist als {email} angemeldet, daher kann dieses Zurücksetzen des Passworts nicht fortgesetzt werden. Melde dich zuerst ab und setze dann das Passwort dieses oder eines anderen Kontos mit einem Code per E-Mail zurück.",
  "auth.forgotPasswordSignOut": "Abmelden und Passwort zurücksetzen",
  "auth.resetPasswordTitle": "Neues Passwort festlegen",
  "auth.registerResetPassword": "Passwort zurücksetzen oder festlegen",
  "auth.verificationTitle": "Bestätige deine E-Mail-Adresse",
  "auth.verificationSubtitle":
    "Gib die mit deinem Konto verknüpfte E-Mail-Adresse ein, um fortzufahren",
  "auth.verificationRequiredSubtitle":
    "Bestätige deine E-Mail-Adresse, um bex weiter zu nutzen",
  "auth.verificationWrongAccount": "Nicht dein Konto?",
  "auth.verificationSignOut": "Abmelden",
  "auth.settingsTitle": "Einstellungen",
  "auth.settingsSubtitle":
    "Verwalte deine Identität, Integrationen, Zugriffe und Sicherheit.",
  "auth.settingsNavigation": "Abschnitte der Einstellungen",
  "auth.accountSection": "Konto",
  "auth.accountSectionSubtitle":
    "Aktualisiere dein Profil, dein Passwort und die Zwei-Faktor-Authentifizierung.",
  "auth.appearanceSection": "Darstellung",
  "auth.appearanceSectionSubtitle":
    "Wähle, wie das Dashboard aussieht. Deine Auswahl wird in deinem Konto gespeichert.",
  "auth.dashboardTheme": "Dashboard-Design",
  "auth.dashboardThemeSystem": "System (Standard)",
  "auth.logExplorerTheme": "Design des Log-Explorers",
  "auth.logExplorerThemeMatch": "Wie das Dashboard (Standard)",
  "auth.highContrastMode": "Modus mit hohem Kontrast",
  "auth.highContrastModeDescription":
    "Macht interaktive Elemente besser sichtbar.",
  "auth.highContrastEnabled": "Aktiviert",
  "auth.highContrastDisabled": "Deaktiviert",
  "auth.appearanceEdit": "Bearbeiten",
  "auth.appearanceCancel": "Abbrechen",
  "auth.appearanceSaveChanges": "Änderungen speichern",
  "auth.appearanceSaving": "Wird gespeichert",
  "auth.integrationsSection": "Integrationen",
  "auth.integrationsSectionSubtitle": "Verbinde die Quellcodeverwaltung.",
  "auth.accessSection": "Zugangsdaten",
  "auth.accessSectionSubtitle":
    "Verwalte programmatischen Zugriff und SSH-Identitäten.",
  "auth.securityComplianceSection": "Sicherheit",
  "auth.securityComplianceSectionSubtitle":
    "Sicherheitseinstellungen des Kontos: verbundene Agents und aktive Sitzungen.",
  "auth.dangerZoneSection": "Gefahrenzone",
  "auth.dangerZoneSectionSubtitle":
    "Entferne dein Konto dauerhaft und widerrufe alle Zugriffe.",
  "auth.deleteAccountTitle": "Konto löschen",
  "auth.deleteAccountDescription":
    "Dadurch werden deine Identität, deine Zugangsdaten und Workspaces, in denen du das einzige Mitglied bist, dauerhaft gelöscht. Geteilte Workspaces bleiben für ihre anderen Admins verfügbar.",
  "auth.deleteAccountWillDelete": "Diese Workspaces werden gelöscht",
  "auth.deleteAccountWillLeave": "Du verlässt diese Workspaces",
  "auth.deleteAccountBlockedTitle": "Kläre zuerst die Workspace-Inhaberschaft",
  "auth.deleteAccountBlockedDescription":
    "Jeder Workspace unten hat weitere Mitglieder, aber keinen weiteren Admin. Befördere ein anderes Mitglied, entferne die anderen Mitglieder oder lösche den Workspace, bevor du dein Konto löschst.",
  "auth.deleteAccountBlockedAction": "Einstellungen öffnen",
  "auth.deleteAccountBlockedOrganizationPrimary":
    "Jeder Workspace unten ist der primäre Workspace einer Organisation, die andere noch nutzen. Mach ein anderes Mitglied dort zum Admin oder lass einen anderen Inhaber der Organisation dem Workspace als Admin beitreten, bevor du dein Konto löschst. Bist du der einzige Inhaber, mach zuerst jemand anderen zum Inhaber.",
  "auth.deleteAccountBlockedLastOrganizationOwner":
    "Die Organisation jedes Workspace unten hat außer dir keinen Inhaber. Mach jemand anderen zum Inhaber der Organisation, bevor du dein Konto löschst.",
  "auth.deleteAccountBlockedOrganizationAction":
    "Mitglieder der Organisation öffnen",
  "auth.deleteAccountConfirmLabel": "Gib unten {phrase} zur Bestätigung ein.",
  "auth.deleteAccountSubmit": "Mein Konto löschen",
  "auth.deleteAccountErrorTitle":
    "Die Kontolöschung konnte nicht gestartet werden",
  "auth.deleteAccountError":
    "Wir konnten die Kontolöschung nicht starten. Bitte versuche es erneut.",
  "auth.deleteAccountPreviewErrorTitle":
    "Vorschau der Löschung nicht verfügbar",
  "auth.deleteAccountPreviewError":
    "Wir konnten nicht sicher ermitteln, was mit deinen Workspaces geschieht. Es wurde nichts gelöscht.",
  "auth.deleteAccountRetry": "Erneut versuchen",
  "auth.errorTitle": "Etwas ist schiefgelaufen",
  "auth.errorSubtitle": "Wir konnten diesen Schritt nicht abschließen.",
  "auth.errorGeneric":
    "Der Anmeldeschritt ist abgelaufen oder konnte nicht abgeschlossen werden. Beginne erneut auf der Anmeldeseite.",
  "auth.errorBackToSignIn": "Zurück zur Anmeldung",
  "auth.errorFlowExpired":
    "Dieser Anmeldeschritt hat zu lange gedauert und ist abgelaufen. Beginne erneut auf der Anmeldeseite.",
  "auth.errorCsrf":
    "Die Sicherheitsprüfung deines Browsers stimmte nicht überein — meist wegen eines zweiten Tabs oder gelöschter Cookies. Beginne erneut auf der Anmeldeseite.",
  "auth.errorIdentityMismatch":
    "Dieser Schritt gehört zu einem anderen Konto als dem angemeldeten. Melde dich ab und beginne dann erneut.",
  "auth.errorReturnToForbidden":
    "Die Adresse, zu der du nach der Anmeldung zurückkehren sollst, ist nicht erlaubt.",
  "auth.accountDeletedTitle": "Kontolöschung gestartet",
  "auth.accountDeletedSubtitle": "Du wurdest sicher abgemeldet.",
  "auth.accountDeletedStatus":
    "Deine Workspaces und Zugangsdaten werden entfernt. Du kannst diese Seite schließen; weitere Schritte sind nicht nötig.",
  "auth.accountDeletedHome": "Zurück zu bex",
  "auth.loggingOutTitle": "Abmeldung läuft...",
  "auth.loggingOutSubtitle": "Deine Sitzung wird beendet, einen Moment.",
  "auth.loggedOutTitle": "Abgemeldet",
  "auth.loggedOutSubtitle": "Weiterleitung zur Anmeldung…",
  "auth.logoutFailedTitle": "Abmeldung fehlgeschlagen",
  "auth.logoutFailedSubtitle":
    "Wir konnten deine Sitzung nicht beenden. Möglicherweise bist du noch angemeldet — bitte versuche es erneut.",
  "auth.logoutRetry": "Erneut versuchen",
  "auth.logoutConfirmTitle": "Abmelden?",
  "auth.logoutConfirmSubtitle": "Möchtest du deine Sitzung wirklich beenden?",
  "auth.logoutConfirm": "Abmelden",
  "auth.logoutCancel": "Abbrechen",
  "auth.logoutTitle": "Abmelden",
  "auth.featureSecureTitle": "Standardmäßig sicher",
  "auth.featureSecureDescription":
    "Sitzungen werden von Ory Kratos verwaltet — erprobte Identitätsinfrastruktur, kein selbstgebautes Auth-System.",
  "auth.featureDashboardTitle": "Ein Dashboard für jeden Service",
  "auth.featureDashboardDescription":
    "Deploye, überwache und verwalte alles, was auf bex läuft, an einem Ort.",
  "auth.featureOpenSourceTitle": "Offen entwickelt",
  "auth.featureOpenSourceDescription":
    "bex ist die quelloffene Render-Alternative.",
  "auth.consentTitle": "Zugriff autorisieren",
  "auth.consentSubtitle": "{client} möchte in bex in deinem Namen handeln.",
  "auth.consentThirdPartyClient":
    "{client} gehört nicht zu bex und wird nicht von bex betrieben.",
  "auth.consentPlatformClient":
    "Genehmige dies nur, wenn du die Anmeldung gerade selbst in dieser App gestartet hast.",
  "auth.consentDeviceLogin":
    "Genehmige dies nur, wenn du gerade bex login oder render login ausgeführt hast und dieser Code mit dem in deinem Terminal übereinstimmt.",
  "auth.consentDeviceCode": "Code dieser Anmeldung",
  "auth.consentClientId": "Client-ID",
  "auth.consentRedirectOrigin": "Ziel des Autorisierungscodes",
  "auth.consentNoRedirectOrigin": "Keine Weiterleitung (Device Flow)",
  "auth.consentScopesTitle": "Angefordert wird",
  "auth.consentScopeOpenid": "Bestätigen, wer du bist",
  "auth.consentScopeOfflineAccess":
    "Verbunden bleiben, ohne dich erneut zu fragen (Refresh-Token)",
  "auth.consentScopeProfile": "Dein Basisprofil lesen",
  "auth.consentScopeEmail": "Deine E-Mail-Adresse lesen",
  "auth.consentScopeRead":
    "Gewöhnliche Workspace-Ressourcen lesen (Services, Logs, Metriken)",
  "auth.consentScopeWrite":
    "Workspace-Ressourcen ändern (deployen, neu starten, erstellen, löschen)",
  "auth.consentScopeSensitive":
    "Secrets und Verbindungs-Strings lesen (Umgebungsvariablen, Datenbank-URLs, Dateien)",
  "auth.consentScopeCloudAgents":
    "Cloud-Coding-Agents in deinem Namen ausführen (startet Aufgaben, die Rechenleistung und Modellguthaben verbrauchen, die Agent-Secrets des Workspace verwenden und einen Branch pushen können)",
  "auth.consentScopeApiCompat":
    "Voller Zugriff auf die Control Plane (Kompatibilität mit älteren Plattform-Clients)",
  "auth.consentAudienceTitle": "Wo das Token funktioniert",
  "auth.consentRememberHint":
    "Die Freigabe wird eine Stunde lang gespeichert — danach fragt dieser Agent erneut.",
  "auth.consentApprove": "Genehmigen",
  "auth.consentDeny": "Ablehnen",
  "auth.consentFailed":
    "Beim Abschließen ist etwas schiefgelaufen. Versuche es erneut.",
  "auth.consentExpiredTitle": "Autorisierung abgelaufen",
  "auth.consentExpiredSubtitle":
    "Starte die Verbindung erneut in der App, die dich hierher geschickt hat.",
  "auth.consentExpiredAccountReady":
    "Dein Konto ist bereit, aber die Anfrage der App ist abgelaufen. Starte die Verbindung erneut in der App, die dich hierher geschickt hat.",
  "auth.consentInvalidRequestTitle": "Ungültige Autorisierungsanfrage",
  "auth.consentPkceRequiredSubtitle":
    "Der Anfrage dieser App fehlen erforderliche Sicherheitsparameter. Wende dich an den Entwickler der App.",
  "auth.consentScopeRequiredSubtitle":
    "Diese App hat API-Zugriff angefordert, ohne anzugeben, was sie braucht. Sie muss mindestens einen dieser Scopes anfordern: {scopes}.",
  "auth.consentUnavailableTitle": "Autorisierung nicht verfügbar",
  "auth.consentUnavailableSubtitle":
    "Das sollte sich bald beheben — versuche es gleich noch einmal.",
  "auth.consentSwitchAccount": "Abmelden und ein anderes Konto verwenden",
  "auth.consentChooseAccountTitle": "Konto auswählen",
  "auth.consentChooseAccountSubtitle":
    "{client} erhält Zugriff auf das Konto, das du auswählst.",
  "auth.consentContinueAs": "Als {email} fortfahren",
  "auth.consentUseAnotherAccount": "Anderes Konto verwenden",
  "auth.consentWrongUserTitle": "Mit dem falschen Konto angemeldet",
  "auth.consentWrongUserSubtitle":
    "Die Sitzung dieses Browsers gehört zu einem anderen Konto als dem, das diese Autorisierung gestartet hat. Melde dich ab und versuche es erneut.",
  "auth.deviceSuccessTitle": "Gerät verbunden",
  "auth.deviceTitle": "Gerät verbinden",
  "auth.devicePairing": "Dein Code wird geprüft…",
  "auth.deviceContinue": "Weiter",
  "auth.deviceExpiredTitle": "Gerätecode abgelaufen",
  "auth.deviceExpiredSubtitle":
    "Diese Seite braucht einen Gerätecode, oder der Code ist abgelaufen. Starte die Anmeldung erneut auf deinem Gerät.",
  "auth.deviceUnavailableTitle": "Geräteautorisierung nicht verfügbar",
  "auth.deviceUnavailableSubtitle":
    "Das sollte sich bald beheben — versuche es gleich noch einmal.",
  "auth.deviceRefusedTitle": "Autorisierung abgelehnt",
  "auth.deviceRefusedSubtitle":
    "Diese Geräteanfrage konnte nicht verifiziert werden. Starte die Anmeldung erneut auf deinem Gerät.",
  "auth.deviceDeniedTitle": "Anmeldung nicht genehmigt",
  "auth.deviceDeniedSubtitle":
    "Das Gerät hat keinen Zugriff auf dein Konto erhalten. Der Befehl in deinem Terminal wartet, bis der Code abläuft. Mit Strg+C beendest du ihn sofort.",
  "auth.deviceSuccessSubtitle":
    "Deine Browser-Autorisierung ist abgeschlossen.",
  "auth.deviceSuccessHint":
    "Kehre zur App zurück, bei der du dich anmeldest, um fortzufahren.",
  "auth.deviceSuccessWaiting": "Warte auf Autorisierung im Browser…",
  "auth.deviceSuccessDone": "Autorisierung abgeschlossen. Du bist angemeldet.",
  "auth.deviceSuccessClose": "Du kannst diesen Tab schließen.",
  "auth.deviceSuccessDashboard": "Dashboard öffnen",
  "auth.profileEmailLabel": "E-Mail",
  "auth.profileEmailPlaceholder": "E-Mail-Adresse eingeben",
  "auth.profileNameLabel": "Name",
  "auth.profileNamePlaceholder": "Namen eingeben",
  "auth.inputPlaceholder": "{placeholder} eingeben",
  "auth.showPassword": "Passwort anzeigen",
  "auth.hidePassword": "Passwort ausblenden",
  "auth.ssoMoreOptions": "Weitere Optionen",
  "auth.ssoContinueWith": "Oder weiter mit",
  "auth.emailChangeOff":
    "Deine E-Mail-Adresse kann derzeit nicht geändert werden.",
  "auth.settingsGuardUnlinkRefused":
    "Du kannst dein Google-Konto nicht trennen, solange du zu einem Workspace gehörst, der die Google-Anmeldung erfordert. Verlasse zuerst diese Workspaces: {workspaces}.",
  "auth.settingsGuardLinkUnverified":
    "Bestätige deine E-Mail-Adresse, bevor du eine weitere Anmeldemethode verbindest.",
  "auth.providerEmailUnverified":
    "Die E-Mail-Adresse dieses Kontos ist nicht bestätigt. Bestätige sie beim Anbieter und versuche es erneut, oder registriere dich mit deiner E-Mail-Adresse.",
  "auth.submitThrottled":
    "Zu viele Versuche. Bitte versuche es in ein paar Minuten erneut.",
  "auth.submitUnanswered":
    "Es kam keine Antwort. Bitte versuche es gleich noch einmal.",
  "auth.signedInMeanwhile":
    "Dieser Browser ist bereits angemeldet. Bitte lade die Seite neu.",
  "auth.securityKeyNameMissing":
    "Das Feld „Name des Sicherheitsschlüssels“ muss ausgefüllt werden.",
  "auth.accountTwoFactorRequiredTitle":
    "Zwei-Faktor-Authentifizierung ist erforderlich",
  "auth.accountTwoFactorRequiredBody":
    "Aktiviere die Zwei-Faktor-Authentifizierung, um auf die Teams zuzugreifen, die sie verlangen: {teams}",
  "auth.accountTwoFactorMoreTeams": "{teams}, +{count} weitere …",
  "auth.accountTwoFactorSetup": "Zwei-Faktor-Authentifizierung aktivieren",
};

export default deAuth;

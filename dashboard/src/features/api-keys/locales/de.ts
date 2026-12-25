const deApiKeys: Record<string, string> = {
  "apiKeys.title": "API-Schlüssel",
  "apiKeys.description":
    "API-Schlüssel geben Skripten und Agents Zugriff auf einen Workspace im Rahmen der Rolle der Person, die den Schlüssel erstellt hat. Du kannst deine Schlüssel workspaceübergreifend verwalten. Admins können im aktuellen Workspace auch die Schlüssel aller Mitglieder ansehen und widerrufen.",
  "apiKeys.cliGuide": "Die CLI einrichten.",
  "apiKeys.scopeLabel": "Welche API-Schlüssel angezeigt werden",
  "apiKeys.scopeOwn": "Deine Schlüssel",
  "apiKeys.scopeAll": "Schlüssel aller Mitglieder",
  "apiKeys.colWorkspace": "Workspace",
  "apiKeys.chooseWorkspace": "Wähle einen Workspace für diesen Schlüssel.",
  "apiKeys.permissionsWorkspace": "Berechtigungen für {workspace}.",
  "apiKeys.currentWorkspace": "Aktuell",
  "apiKeys.workspacesError": "Workspaces konnten nicht geladen werden.",
  "apiKeys.loadingWorkspaces": "Workspaces werden geladen …",
  "apiKeys.noWorkspaces": "Keine Workspaces verfügbar.",
  "apiKeys.createContinue": "Weiter",
  "apiKeys.colName": "Name",
  "apiKeys.colClientId": "Client-ID",
  "apiKeys.colCreated": "Erstellt",
  "apiKeys.colCreatedBy": "Erstellt von",
  "apiKeys.colLastUsed": "Zuletzt verwendet",
  "apiKeys.neverUsed": "Nie",
  "apiKeys.emptyTitle": "Keine API-Schlüssel",
  "apiKeys.emptyBody":
    "Erstelle einen Schlüssel, um ein Skript oder einen Agent zu authentifizieren.",
  "apiKeys.forbiddenTitle": "Nicht autorisiert",
  "apiKeys.forbiddenBody":
    "Du hast keine Berechtigung, die API-Schlüssel dieses Workspace zu verwalten.",
  "apiKeys.errorTitle": "API-Schlüssel konnten nicht geladen werden",
  "apiKeys.errorBody": "Etwas ist schiefgelaufen. Bitte versuche es erneut.",
  "apiKeys.create": "API-Schlüssel erstellen",
  "apiKeys.createTitle": "API-Schlüssel erstellen",
  "apiKeys.createDescription":
    "Gib diesem Schlüssel einen Namen, damit du ihn später wiedererkennst.",
  "apiKeys.fieldName": "Name",
  "apiKeys.fieldNamePlaceholder": "z. B. deploy-agent",
  "apiKeys.createCancel": "Abbrechen",
  "apiKeys.createSubmit": "API-Schlüssel generieren",
  "apiKeys.createdTitle": "API-Schlüssel erstellt",
  "apiKeys.createdWarning":
    "Kopiere den Schlüssel jetzt. Du kannst ihn danach nicht mehr einsehen.",
  "apiKeys.fieldKey": "API-Schlüssel",
  "apiKeys.copyKey": "API-Schlüssel kopieren",
  "apiKeys.keyHelp":
    "Sende ihn bei jeder Anfrage als Authorization: Bearer. Der Schlüssel darf nur die Berechtigungen nutzen, die du für ihn gewählt hast, nie mehr, als deine aktuelle Mitgliedsrolle in diesem Workspace erlaubt, behandle ihn also wie ein Passwort.",
  "apiKeys.curlTitle": "Beispielanfrage",
  "apiKeys.copyCurl": "Beispielanfrage kopieren",
  "apiKeys.oauthDetails": "OAuth-Client-Zugangsdaten",
  "apiKeys.fieldClientId": "Client-ID",
  "apiKeys.fieldSecret": "Client-Secret",
  "apiKeys.copyClientId": "Client-ID kopieren",
  "apiKeys.copyClientIdNamed": "Client-ID für {name} kopieren",
  "apiKeys.copySecret": "Client-Secret kopieren",
  "apiKeys.exchangeHelp":
    "Dieser Schlüssel funktioniert auch als OAuth2-Client. Wenn du kurzlebige Tokens bevorzugst, tausche die Client-ID und das Client-Secret unter {tokenEndpoint} gegen ein Access-Token ein:\n\ngrant_type=client_credentials&client_id=…&client_secret=…\n\nSende keinen Scope. Verwende das zurückgegebene access_token anstelle des Schlüssels als Authorization: Bearer.",
  "apiKeys.createdDone": "Fertig",
  "apiKeys.copied": "In die Zwischenablage kopiert",
  "apiKeys.copyError": "Kopieren in die Zwischenablage fehlgeschlagen",
  "apiKeys.createSuccess": "{name} erstellt",
  "apiKeys.createError": "{name} konnte nicht erstellt werden",
  "apiKeys.revoke": "Widerrufen",
  "apiKeys.revokeNamed": "API-Schlüssel {name} widerrufen",
  "apiKeys.revokeConfirmTitle": "{name} widerrufen?",
  "apiKeys.revokeConfirmBody":
    "Alles, was sich mit diesem Schlüssel authentifiziert, funktioniert sofort nicht mehr. Das lässt sich nicht rückgängig machen.",
  "apiKeys.revokeConfirmBodyOther":
    "{creator} hat diesen Schlüssel erstellt. Alles, was sich mit ihm authentifiziert, funktioniert sofort nicht mehr. Das lässt sich nicht rückgängig machen.",
  "apiKeys.revokeCancel": "Abbrechen",
  "apiKeys.revokeSuccess": "{name} widerrufen",
  "apiKeys.revokeError": "{name} konnte nicht widerrufen werden",
  "apiKeys.colPermissions": "Berechtigungen",
  "apiKeys.permSummaryAll": "Alle",
  "apiKeys.permSummaryReadOnly": "Nur lesen",
  "apiKeys.permSummaryNone": "Keine Berechtigungen",
  "apiKeys.permSummaryCustom": "Individuell",
  "apiKeys.editPermissionsNamed": "Berechtigungen von {name} ändern",
  "apiKeys.editPermissionsTitle": "Berechtigungen bearbeiten",
  "apiKeys.editPermissionsDescription":
    "Ändere, was {name} nutzen darf, und klicke dann auf Änderungen speichern. Die neuen Berechtigungen gelten sofort.",
  "apiKeys.editPermissionsCancel": "Abbrechen",
  "apiKeys.editPermissionsSave": "Änderungen speichern",
  "apiKeys.permissionsSaved": "Berechtigungen von {name} aktualisiert",
  "apiKeys.permissionsSaveError":
    "Berechtigungen von {name} konnten nicht aktualisiert werden",
  "apiKeys.permIntro":
    "Wähle die Berechtigungen, die dieser API-Schlüssel nutzen darf.",
  "apiKeys.permPresetAll": "Alle",
  "apiKeys.permPresetReadOnly": "Nur lesen",
  "apiKeys.permPresetClear": "Alle entfernen",
  "apiKeys.permAllHelp":
    "Alle gewährt jede Berechtigung, die die Mitgliedsrolle der erstellenden Person erlaubt, für jede Ressource, und folgt dieser Rolle, wenn sie sich ändert.",
  "apiKeys.permNoneHelp":
    "Keine Berechtigungen ausgewählt. Der Schlüssel kann sich nur selbst ausweisen.",
  "apiKeys.permAreaToggle": "Berechtigungen für {area} gewähren",
  "apiKeys.permLevelNone": "Keine",
  "apiKeys.permLevelGrants": "{level} gewährt:",
  "apiKeys.permRequiresRole.viewer": "{level} erfordert die Rolle Betrachter.",
  "apiKeys.permRequiresRole.contributor":
    "{level} erfordert die Rolle Contributor.",
  "apiKeys.permRequiresRole.developer":
    "{level} erfordert die Rolle Entwickler.",
  "apiKeys.permRequiresRole.admin": "{level} erfordert die Rolle Admin.",
  "apiKeys.permRequiresHigherRole":
    "{level} erfordert eine höhere Mitgliedsrolle.",
  "apiKeys.permCatalogLoading": "Berechtigungen werden geladen…",
  "apiKeys.permCatalogError":
    "Die Liste der Berechtigungen konnte nicht geladen werden.",
  "apiKeys.permSummaryCount_one": "{count} Berechtigung",
  "apiKeys.permSummaryCount_other": "{count} Berechtigungen",
};

export default deApiKeys;

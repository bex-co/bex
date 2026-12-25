const deSandboxGroups: Record<string, string> = {
  "sandboxGroups.createTitle": "Neue Sandbox-Gruppe",
  "sandboxGroups.createDescription":
    "Eine Sandbox-Gruppe begrenzt, wie viele ihrer Sandboxes gleichzeitig aktiv sein können. Gruppennamen müssen innerhalb deines Workspace eindeutig sein.",
  "sandboxGroups.fieldName": "Name",
  "sandboxGroups.fieldNamePlaceholder":
    "Ein eindeutiger Name für deine Sandbox-Gruppe",
  "sandboxGroups.projectAssignmentDescription":
    "Füge diese Sandbox-Gruppe nach der Erstellung einem Projekt und einer Umgebung hinzu.",
  "sandboxGroups.createCancel": "Abbrechen",
  "sandboxGroups.createSubmit": "Sandbox-Gruppe erstellen",
  "sandboxGroups.createError":
    "Sandbox-Gruppe konnte nicht erstellt werden. Erneut versuchen?",
  "sandboxGroups.errorNameTaken": "Name wird bereits verwendet",
  "sandboxGroups.errorNameInvalid":
    "Ein Gruppenname muss 1 bis {max} Zeichen lang sein, ohne führende oder nachgestellte Leerzeichen und ohne Steuerzeichen.",
  "sandboxGroups.errorLimitReached_one":
    "Dieser Workspace hat bereits das Maximum von {count} Sandbox-Gruppe.",
  "sandboxGroups.errorLimitReached_other":
    "Dieser Workspace hat bereits das Maximum von {count} Sandbox-Gruppen.",
  "sandboxGroups.errorLimitReachedGeneric":
    "Dieser Workspace hat sein Limit für Sandbox-Gruppen erreicht.",
  "sandboxGroups.errorLimitTitle": "Limit für Sandbox-Gruppen erreicht",
  "sandboxGroups.errorPaymentTitle": "Zahlungsmethode erforderlich",
  "sandboxGroups.errorPaymentRequired":
    "Füge diesem Workspace eine Zahlungsmethode hinzu, um Sandboxes zu erstellen.",
  "sandboxGroups.addPaymentMethodAction": "Zahlungsmethode hinzufügen",
  "sandboxGroups.previewBadge": "Vorschau",
  "sandboxGroups.createdTitle": "Sandbox-Gruppe erstellt",
  "sandboxGroups.createdDescription":
    "{name} ist bereit. Übergib ihre ID als sandboxGroupId, wenn du darin eine Sandbox erstellst.",
  "sandboxGroups.createdDone": "Fertig",
  "sandboxGroups.fieldId": "ID",
  "sandboxGroups.fieldDefault": "Standardgruppe",
  "sandboxGroups.defaultYes": "Ja",
  "sandboxGroups.defaultNo": "Nein",
  "sandboxGroups.fieldConcurrencyLimit": "Parallelitätslimit",
  "sandboxGroups.copyId": "Sandbox-Gruppen-ID kopieren",
  "sandboxGroups.copied": "Sandbox-Gruppen-ID kopiert",
  "sandboxGroups.copyError": "Sandbox-Gruppen-ID konnte nicht kopiert werden",
  "sandboxGroups.environmentLoading": "Umgebungen werden geladen",
  "sandboxGroups.environmentsError":
    "Deine Umgebungen konnten nicht geladen werden. Du kannst die Gruppe trotzdem ohne Umgebung erstellen.",
  "sandboxGroups.errorEnvironmentGone":
    "Diese Umgebung existiert nicht mehr. Wähle eine andere oder keine.",
  "sandboxGroups.pageTitle": "Sandbox-Gruppen",
  "sandboxGroups.pageDescription":
    "Verwalte Parallelitätslimits und vermittelte ausgehende Zugangsdaten für jede Gruppe.",
  "sandboxGroups.resourceType": "Sandbox-Gruppe",
  "sandboxGroups.backToList": "Zurück zu den Sandbox-Gruppen",
  "sandboxGroups.defaultBadge": "Standard",
  "sandboxGroups.statusReady": "Bereit",
  "sandboxGroups.listLoadError":
    "Sandbox-Gruppen konnten nicht geladen werden. Bitte versuche es erneut.",
  "sandboxGroups.listEmptyTitle": "Noch keine Sandbox-Gruppen",
  "sandboxGroups.listEmptyDescription":
    "Erstelle eine Sandbox-Gruppe, um Parallelitätslimits und ausgehende Zugangsdaten zu konfigurieren.",
  "sandboxGroups.manageCredentialsButton": "Zugangsdaten",
  "sandboxGroups.detailLoadError":
    "Diese Sandbox-Gruppe konnte nicht geladen werden. Bitte versuche es erneut.",
  "sandboxGroups.credColActions": "Aktionen",
  "sandboxGroups.credPageDescription":
    "Schützen Sie Ihre Geheimnisse. Zugangsdaten-Brokering fügt passenden ausgehenden Anfragen aller Sandboxes dieser Gruppe Zugangsdaten hinzu, sodass Ihr Sandbox-Code sie nie sieht.",
  "sandboxGroups.credRules": "Regeln",
  "sandboxGroups.credAddRule": "Regel hinzufügen",
  "sandboxGroups.credLimitReached":
    "Diese Gruppe hat das Limit von {max} Regeln erreicht.",
  "sandboxGroups.credSaved": "Zugangsdaten gespeichert.",
  "sandboxGroups.credRestored": "Version der Zugangsdaten wiederhergestellt.",
  "sandboxGroups.credDeleted": "Zugangsdaten gelöscht.",
  "sandboxGroups.credLoadError": "Zugangsdaten konnten nicht geladen werden.",
  "sandboxGroups.credEmptyTitle": "Noch keine Regeln",
  "sandboxGroups.credEmptyAdmin":
    "Fügen Sie eine Regel hinzu, um festzulegen, welche ausgehenden Anfragen Zugangsdaten erhalten.",
  "sandboxGroups.credEmptyReadOnly":
    "Bitten Sie einen Workspace-Admin, eine Regel für diese Sandbox-Gruppe hinzuzufügen.",
  "sandboxGroups.credNoViewPermission":
    "Sie haben keine Berechtigung, die Zugangsdaten dieser Sandbox-Gruppe anzuzeigen.",
  "sandboxGroups.credDisabled": "Deaktiviert",
  "sandboxGroups.credEnabled": "Aktiviert",
  "sandboxGroups.credAllMethods": "Alle Methoden",
  "sandboxGroups.credAllPaths": "Alle Pfade",
  "sandboxGroups.credActionsLabel": "Aktionen für {id}",
  "sandboxGroups.credMenuHistory": "Versionsverlauf",
  "sandboxGroups.credMenuEdit": "Zugangsdaten bearbeiten",
  "sandboxGroups.credMenuDelete": "Zugangsdaten löschen",
  "sandboxGroups.credDeleteTitle": "Zugangsdaten löschen?",
  "sandboxGroups.credDeleteBody":
    "Passende Anfragen erhalten diese Zugangsdaten nicht mehr. Ihre aufbewahrten Versionen werden ebenfalls gelöscht.",
  "sandboxGroups.credDeleteError":
    "Die Zugangsdaten konnten nicht gelöscht werden. Versuchen Sie es erneut.",
  "sandboxGroups.credNewRuleTitle": "Neue Regel",
  "sandboxGroups.credStepProviderHelp":
    "Um welche Art von Zugangsdaten handelt es sich?",
  "sandboxGroups.credPresetCustom": "Benutzerdefiniert",
  "sandboxGroups.credStepBasics": "Grundlagen",
  "sandboxGroups.credStepBasicsHelp":
    "Benennen Sie Ihre Zugangsdaten und fügen Sie ihren geheimen Wert hinzu.",
  "sandboxGroups.credStepMatching": "Datenverkehrsabgleich",
  "sandboxGroups.credStepMatchingHelp":
    "Wählen Sie die Anfragen aus, die Zugangsdaten erhalten sollen.",
  "sandboxGroups.credStepInjection": "Einfügen der Zugangsdaten",
  "sandboxGroups.credStepInjectionHelp":
    "Wählen Sie die Werte aus, die passenden Anfragen hinzugefügt werden.",
  "sandboxGroups.credStepReview": "Zusammenfassung",
  "sandboxGroups.credStepReviewHelp":
    "Prüfen und erstellen Sie Ihre Regel für den Datenverkehrsabgleich.",
  "sandboxGroups.credSetUpProvider": "{provider} einrichten",
  "sandboxGroups.credSetUpCustom": "Zugangsdaten einrichten",
  "sandboxGroups.credSetUpKeys":
    "Öffnen Sie <a>{name}</a> und erstellen Sie einen API-Schlüssel. Fügen Sie ihn hier ein.",
  "sandboxGroups.credKeysBex": "die bex-Kontoeinstellungen",
  "sandboxGroups.credKeysOpenAI": "das OpenAI-Dashboard",
  "sandboxGroups.credKeysGoogle": "Google AI Studio",
  "sandboxGroups.credKeysAnthropic": "die Claude Console",
  "sandboxGroups.credKeysGithub": "die GitHub-Token-Einstellungen",
  "sandboxGroups.credFieldId": "Zugangsdaten-ID",
  "sandboxGroups.credRequired": "Erforderlich",
  "sandboxGroups.credIdInvalid":
    "Verwenden Sie URL-sichere Zeichen; IDs dürfen nicht mit rnd- beginnen.",
  "sandboxGroups.credReplaceSecret": "Geheimen Wert ersetzen",
  "sandboxGroups.credFieldSecret": "Geheimer Wert",
  "sandboxGroups.credSecretHelp":
    "Werte können nur geschrieben und nicht abgerufen werden. Ein leerer Wert ist zulässig.",
  "sandboxGroups.credSecretInvalid":
    "Verwenden Sie höchstens 5 KiB ohne Zeilenumbrüche oder Nullzeichen.",
  "sandboxGroups.credHostName": "Hostname",
  "sandboxGroups.credHostHelp":
    "Exakter öffentlicher Hostname, ohne Schema, Port oder Platzhalter.",
  "sandboxGroups.credHostReadOnlyHelp":
    "Zum Ändern der Domain ist die Berechtigung zum Verwalten von Geheimnissen erforderlich.",
  "sandboxGroups.credHostInvalid":
    "Geben Sie einen Hostnamen ohne Schema, Port oder Platzhalter ein.",
  "sandboxGroups.credAdditionalConditions": "Zusätzliche Bedingungen",
  "sandboxGroups.credMethodsLegend": "HTTP-Methoden",
  "sandboxGroups.credMethodsHelp":
    "Wählen Sie, welche Anfragemethoden diese Zugangsdaten verwenden können.",
  "sandboxGroups.credPaths": "Pfade",
  "sandboxGroups.credPathsHelp":
    "Ein Pfad pro Zeile. Leer lassen, um alle Pfade zuzulassen.",
  "sandboxGroups.credPathsInvalid":
    "Verwenden Sie Pfade, die mit / beginnen, mit Platzhaltern für ein oder mehrere Segmente des Anfragepfads",
  "sandboxGroups.credPathExamples": "Pfadbeispiele",
  "sandboxGroups.credPathExamplesHelp":
    "Ein Pfad kann Platzhalter verwenden, um ein oder mehrere Segmente des Anfragepfads abzugleichen.",
  "sandboxGroups.credPathExamplesPath": "Pfad",
  "sandboxGroups.credPathExamplesDescription": "Beschreibung",
  "sandboxGroups.credPathExampleExact":
    "Trifft Anfragen an genau den Pfad <c>/user</c>.",
  "sandboxGroups.credPathExampleOne":
    "Trifft Anfragen mit genau einem Segment zwischen <c>/users</c> und <c>/repos</c> (z. B. <c>/users/example/repos</c>).",
  "sandboxGroups.credPathExampleMany":
    "Trifft Anfragen mit einem oder mehreren Segmenten zwischen <c>/users</c> und <c>/repos</c>.",
  "sandboxGroups.credValues": "Werte",
  "sandboxGroups.credValuesHelp":
    "Verwenden Sie {token} an der Stelle des Geheimnisses, zum Beispiel Bearer {token}.",
  "sandboxGroups.credInjectionType": "Einfügetyp",
  "sandboxGroups.credInjectionHeader": "Header",
  "sandboxGroups.credInjectionBasic": "Basic Auth",
  "sandboxGroups.credInjectionCookie": "HTTP-Cookie",
  "sandboxGroups.credInjectionQuery": "Abfrageparameter",
  "sandboxGroups.credHeaderName": "Header-Name",
  "sandboxGroups.credCookieName": "Cookie-Name",
  "sandboxGroups.credQueryName": "Name des Abfrageparameters",
  "sandboxGroups.credTemplate": "Wertvorlage",
  "sandboxGroups.credTemplateInvalid":
    "Verwenden Sie {token} höchstens fünfmal und ohne andere Ersetzungen.",
  "sandboxGroups.credCurrentSecret": "Aktueller geheimer Wert",
  "sandboxGroups.credMethods": "Methoden",
  "sandboxGroups.credRequestsMatching": "Passende Anfragen",
  "sandboxGroups.credEdit": "Bearbeiten",
  "sandboxGroups.credEditRequestsMatching": "Passende Anfragen bearbeiten",
  "sandboxGroups.credEditAdditionalConditions":
    "Zusätzliche Bedingungen bearbeiten",
  "sandboxGroups.credEditValues": "Werte bearbeiten",
  "sandboxGroups.credBack": "Zurück",
  "sandboxGroups.credContinue": "Weiter",
  "sandboxGroups.credCreateRule": "Regel erstellen",
  "sandboxGroups.credSave": "Speichern",
  "sandboxGroups.credSaveError":
    "Die Zugangsdaten konnten nicht gespeichert werden. Prüfen Sie die Konfiguration und Ihre Berechtigungen und versuchen Sie es erneut.",
  "sandboxGroups.credDiscardTitle": "Nicht gespeicherte Änderungen verwerfen?",
  "sandboxGroups.credDiscardBody":
    "Ihre Änderungen an diesen Zugangsdaten wurden nicht gespeichert.",
  "sandboxGroups.credKeepEditing": "Weiter bearbeiten",
  "sandboxGroups.credDiscard": "Verwerfen",
  "sandboxGroups.credUnsavedLabel": "Zugangsdaten",
  "sandboxGroups.credUpdatedOn": "Aktualisiert am {date}",
  "sandboxGroups.credNoVersion": "Keine Version verfügbar",
  "sandboxGroups.credSettingsNav": "Einstellungen der Zugangsdaten",
  "sandboxGroups.credHistoryLabel": "Verlauf für {id}",
  "sandboxGroups.credHistoryDescription":
    "Konfiguration und Versionsverlauf der Zugangsdaten. Geheime Werte werden nie angezeigt.",
  "sandboxGroups.credInjection": "Einfügen",
  "sandboxGroups.credHistoryError":
    "Der Versionsverlauf konnte nicht geladen werden.",
  "sandboxGroups.credVersionsHeading": "Versionen",
  "sandboxGroups.credVersionsHelp":
    "Beim Wiederherstellen wird eine neue Revision mit der Konfiguration und dem geheimen Wert der ausgewählten Version erstellt.",
  "sandboxGroups.credNoVersions": "Keine aufbewahrten Versionen.",
  "sandboxGroups.credVersion": "Version {version}",
  "sandboxGroups.credVersionCurrent": "Version {version} (aktuell)",
  "sandboxGroups.credRestoreVersion": "Version {version} wiederherstellen",
  "sandboxGroups.credFingerprint": "Fingerabdruck: {fingerprint}",
  "sandboxGroups.credRestoredFrom": "Wiederhergestellt aus Version {version}",
  "sandboxGroups.credRestoreTitle": "Version {version} wiederherstellen?",
  "sandboxGroups.credRestoreBody":
    "Dadurch werden die aktuelle Konfiguration und das Geheimnis für {id} ersetzt. Passende Anfragen verwenden die wiederhergestellten Zugangsdaten.",
  "sandboxGroups.credRestoreConfirm": "Version wiederherstellen",
  "sandboxGroups.credRestoreError":
    "Diese Version konnte nicht wiederhergestellt werden. Möglicherweise wird sie nicht mehr aufbewahrt. Schließen und öffnen Sie den Versionsverlauf erneut, um ihn zu aktualisieren.",
  "sandboxGroups.credErrorExists":
    "Zugangsdaten mit der ID „{id}“ existieren in dieser Gruppe bereits.",
  "sandboxGroups.credErrorBusy":
    "In dieser Gruppe läuft bereits eine andere Aktualisierung. Bitte gleich erneut versuchen.",
  "sandboxGroups.credErrorUnavailable":
    "Der Zugangsdatenspeicher ist derzeit nicht verfügbar.",
  "sandboxGroups.credErrorVersionNotFound":
    "Diese Version wird nicht mehr aufbewahrt.",
};

export default deSandboxGroups;

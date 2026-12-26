const deObservability: Record<string, string> = {
  "observability.pageTitle": "Observability",
  "observability.title": "Log-Streams",
  "observability.description":
    "Leite die Logs deiner bex-Services an einen externen Logging-Anbieter weiter. Diese Einstellungen gelten für alle Services.",
  "observability.learnMore": "Mehr erfahren.",
  "observability.defaultLabel": "Standardziel",
  "observability.defaultHelp":
    "Services im Workspace leiten ihre Logs standardmäßig an dieses Ziel weiter. Du kannst das pro Service überschreiben.",
  "observability.setDefault": "Standard festlegen",
  "observability.manage": "Log-Stream verwalten",
  "observability.edit": "Log-Stream bearbeiten",
  "observability.delete": "Log-Stream löschen",
  "observability.adminOnly": "Dafür sind Admin-Berechtigungen erforderlich",
  "observability.overridesLabel": "Überschreibungen",
  "observability.overridesHelp":
    "Für diese Services sind Log-Stream-Überschreibungen konfiguriert.",
  "observability.searchOverrides": "Überschreibungen suchen",
  "observability.colService": "Service",
  "observability.colEndpoint": "Log-Endpunkt",
  "observability.excluded": "Ausgeschlossen",
  "observability.resetToDefault": "Auf Standard zurücksetzen",
  "observability.tokenNone": "Keiner",
  "observability.fieldTokenShort": "Token",
  "observability.errorTitle": "Log-Streams konnten nicht geladen werden",
  "observability.errorBody": "Versuche es gleich noch einmal.",
  "observability.forbiddenTitle": "Du darfst Log-Streams nicht ansehen",
  "observability.forbiddenBody": "Bitte einen Workspace-Admin um Zugriff.",
  "observability.deleteTitle": "Log-Stream löschen",
  "observability.deleteBody":
    "Services leiten keine Logs mehr an {endpoint} weiter, sofern ein Service das Standardziel nicht überschreibt. Das lässt sich nicht rückgängig machen.",
  "observability.deleteConfirm": "Log-Stream löschen",
  "observability.resetTitle": "Auf Standard-Log-Stream zurücksetzen",
  "observability.resetBody":
    "{name} leitet seine Logs wieder an das Standardziel des Workspace weiter: {endpoint}.",
  "observability.resetBodyNoDefault":
    "{name} leitet keine Logs weiter, weil der Workspace kein Standardziel hat.",
  "observability.resetBodyPostgres":
    "{name} leitet seine Logs an das Ziel seiner Postgres-Datenbank weiter: {endpoint}.",
  "observability.resetBodyPostgresDrop":
    "{name} leitet keine Logs weiter, weil seine Postgres-Datenbank keine weiterleitet.",
  "observability.resetConfirm": "Bestätigen und zurücksetzen",
  "observability.addTitle": "Log-Stream hinzufügen",
  "observability.editTitle": "Log-Stream bearbeiten",
  "observability.dialogDescription":
    "Logs werden als RFC-5424-Syslog über TLS-verschlüsseltes TCP gesendet.",
  "observability.fieldEndpoint": "Log-Endpunkt",
  "observability.fieldEndpointPlaceholder":
    "z. B. logs.papertrailapp.com:34302",
  "observability.endpointInvalid":
    "Der Wert muss im Format Host:Port (z. B. logs.papertrailapp.com:34302) oder eine vollständige http(s)://-URL sein",
  "observability.fieldToken": "Token (optional)",
  "observability.fieldTokenPlaceholder": "z. B. tok_123",
  "observability.fieldTokenStoredPlaceholder": "•••••• (gespeichert)",
  "observability.fieldTokenHelp":
    "bex sendet den Token mit jeder Logzeile mit, wenn du einen festlegst.",
  "observability.fieldTokenKeep":
    "Ein Token ist gespeichert. Lass das Feld leer, um ihn zu behalten.",
  "observability.fieldTokenWillDrop":
    "Der gespeicherte Token wird entfernt, wenn sich der Endpunkt ändert. Gib einen Token ein, um weiter einen zu senden.",
  "observability.docsLink": "Mehr zu Tokens in unserer Dokumentation.",
  "observability.cancel": "Abbrechen",
  "observability.saveChanges": "Änderungen speichern",
  "observability.addStream": "Log-Stream hinzufügen",
  "observability.overrideTitle": "Standard-Log-Stream überschreiben",
  "observability.overrideDescription":
    "Wähle einen Service und dann das Ziel seiner Logs.",
  "observability.overrideDescriptionFor":
    "Wähle das Ziel für die Logs von {name}.",
  "observability.fieldService": "Service",
  "observability.fieldServicePlaceholder": "Service auswählen",
  "observability.overrideChoice":
    "An einen neuen Log-Stream senden oder Logs dieses Services verwerfen",
  "observability.choiceSend": "An ein anderes Ziel weiterleiten",
  "observability.choiceSendHint":
    "Leite die Logs des Services an einen angegebenen Log-Stream weiter und überschreibe damit das Standardziel des Workspace (falls gesetzt).",
  "observability.choiceDrop": "Logs dieses Services nicht weiterleiten",
  "observability.choiceDropHint":
    "Leite die Logs des Services an keinen Log-Stream weiter und überschreibe damit das Standardziel des Workspace (falls gesetzt).",
  "observability.planScale": "Scale",
  "observability.planPro": "Pro",
  "observability.saveOverride": "Überschreibung speichern",
  "observability.defaultSaved": "Log-Stream gespeichert",
  "observability.defaultSaveError":
    "Der Log-Stream konnte nicht gespeichert werden",
  "observability.defaultDeleted": "Log-Stream gelöscht",
  "observability.defaultDeleteError":
    "Der Log-Stream konnte nicht gelöscht werden",
  "observability.overrideSaved": "Überschreibung gespeichert",
  "observability.overrideSaveError":
    "Die Überschreibung konnte nicht gespeichert werden",
  "observability.overrideReset":
    "Auf das Standardziel des Workspace zurückgesetzt",
  "observability.overrideResetError":
    "Die Überschreibung konnte nicht zurückgesetzt werden",
  "observability.serviceTitle": "Log-Stream",
  "observability.serviceDescription":
    "Leite die Logs deiner bex-Services an deinen externen Logging-Anbieter weiter.",
  "observability.serviceDestinationLabel": "Ziel",
  "observability.serviceDestinationHelp":
    "Verwende den Standard-Log-Stream deines Workspace oder überschreibe ihn für diesen Service.",
  "observability.serviceEndpointLabel": "Log-Endpunkt",
  "observability.serviceNoneExclude": "Keiner – Logs ausschließen",
  "observability.serviceOverrides":
    "Überschreibt das Standardziel des Workspace",
  "observability.serviceSetByDefault":
    "Vom Standardziel des Workspace festgelegt",
  "observability.serviceSetByPostgres":
    "Vom Log-Stream der Postgres-Datenbank festgelegt",
  "observability.serviceUsingDefault":
    "Verwendet das Standardziel des Workspace",
  "observability.serviceMenu": "Log-Stream des Services überschreiben",
  "observability.serviceOverride": "Überschreiben",
  "observability.metricsTitle": "Metrics-Stream",
  "observability.metricsDescription":
    "Sende OpenTelemetry-formatierte Service-Metriken an deinen Observability-Anbieter.",
  "observability.metricsDestinationLabel": "Ziel",
  "observability.metricsDestinationHelp":
    "Services im Workspace senden ihre Metriken an dieses Ziel.",
  "observability.metricsAdd": "Ziel hinzufügen",
  "observability.metricsManage": "Metrics-Ziel verwalten",
  "observability.metricsEdit": "Ziel bearbeiten",
  "observability.metricsDelete": "Ziel löschen",
  "observability.metricsEndpoint": "Endpunkt",
  "observability.metricsNeedPro":
    "Sende Service-Metriken mit dem Professional-Tarif an deinen Observability-Anbieter.",
  "observability.metricsUpgrade": "Upgrade",
  "observability.metricsAddTitle": "Metrics-Stream hinzufügen",
  "observability.metricsEditTitle": "{provider}-Metrics-Stream bearbeiten",
  "observability.metricsDialogDescription":
    "bex sendet die OpenTelemetry-Metriken deiner Services innerhalb weniger Minuten an dieses Ziel.",
  "observability.metricsProvider": "Observability-Anbieter",
  "observability.metricsProviderPlaceholder": "Anbieter auswählen",
  "observability.metricsSelect": "{field} auswählen",
  "observability.metricsRequired": "Pflichtfeld",
  "observability.metricsUrlInvalid": "Keine gültige URL",
  "observability.metricsTokenStoredPlaceholder":
    "Leer lassen, um das gespeicherte Token zu behalten",
  "observability.metricsTokenKeep":
    "Ein Token ist gespeichert. Leer lassen, um es zu behalten.",
  "observability.metricsAddConfirm": "Ziel hinzufügen",
  "observability.metricsDeleteTitle": "Metrics-Stream löschen",
  "observability.metricsDeleteBody":
    "Services senden keine Metriken mehr an {provider}. Das kann nicht rückgängig gemacht werden.",
  "observability.metricsDeleteConfirm": "Metrics-Stream löschen",
  "observability.metricsAdded":
    "Metrics-Stream hinzugefügt. Dein Observability-Anbieter erhält die Service-Metriken in wenigen Minuten.",
  "observability.metricsUpdated":
    "Metrics-Stream aktualisiert. Änderungen greifen in wenigen Minuten.",
  "observability.metricsRemoved":
    "Metrics-Stream entfernt. Änderungen greifen in wenigen Minuten.",
  "observability.metricsSaveError":
    "Der Metrics-Stream konnte nicht gespeichert werden.",
  "observability.metricsDeleteError":
    "Der Metrics-Stream konnte nicht gelöscht werden.",
};

export default deObservability;

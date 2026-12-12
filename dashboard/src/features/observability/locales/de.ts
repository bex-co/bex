import type { TranslationEntry } from "@/i18n";

const deObservability: Record<string, TranslationEntry> = {
  "observability.pageTitle": {
    message: "Observability",
    description: "Integrations > Observability page title and sidebar label",
  },
  "observability.title": {
    message: "Log-Streams",
    description: "Log Streams section card title",
  },
  "observability.description": {
    message:
      "Leite die Logs deiner bex-Services an einen externen Logging-Anbieter weiter. Diese Einstellungen gelten für alle Services.",
    description: "Log Streams card description",
  },
  "observability.learnMore": {
    message: "Mehr erfahren.",
    description: "Link text after the Log Streams description",
  },
  "observability.defaultLabel": {
    message: "Standardziel",
    description: "Row label of the workspace's default log destination",
  },
  "observability.defaultHelp": {
    message:
      "Services im Workspace leiten ihre Logs standardmäßig an dieses Ziel weiter. Du kannst das pro Service überschreiben.",
    description: "Help under the default destination label",
  },
  "observability.setDefault": {
    message: "Standard festlegen",
    description: "Button that sets the default log destination",
  },
  "observability.manage": {
    message: "Log-Stream verwalten",
    description: "aria-label of the default destination's overflow menu",
  },
  "observability.edit": {
    message: "Log-Stream bearbeiten",
    description: "Overflow menu item that edits the default log stream",
  },
  "observability.delete": {
    message: "Log-Stream löschen",
    description: "Overflow menu item that deletes the default log stream",
  },
  "observability.adminOnly": {
    message: "Dafür sind Admin-Berechtigungen erforderlich",
    description: "Tooltip on a log stream control a non-admin cannot use",
  },
  "observability.overridesLabel": {
    message: "Überschreibungen",
    description: "Row label of the per-service overrides",
  },
  "observability.overridesHelp": {
    message:
      "Für diese Services sind Log-Stream-Überschreibungen konfiguriert.",
    description: "Help under the Overrides label",
  },
  "observability.overridesEmpty": {
    message: "Kein Service überschreibt das Standardziel.",
    description: "Shown when no service overrides the default",
  },
  "observability.overridesNeedPro": {
    message:
      "Das Überschreiben des Log-Streams eines Services erfordert einen Workspace ab Pro.",
    description:
      "Shown to a Hobby workspace in place of the Add override button",
  },
  "observability.addOverride": {
    message: "Überschreibung hinzufügen",
    description: "Button that adds a per-service log stream override",
  },
  "observability.searchOverrides": {
    message: "Überschreibungen suchen",
    description: "Placeholder and label of the overrides search field",
  },
  "observability.colService": {
    message: "Service",
    description: "Overrides table column header",
  },
  "observability.colEndpoint": {
    message: "Log-Endpunkt",
    description: "Overrides table column header and default card label",
  },
  "observability.colActions": {
    message: "Aktionen",
    description: "Screen-reader header of the overrides table's actions column",
  },
  "observability.excluded": {
    message: "Ausgeschlossen",
    description: "Badge on an override that forwards none of a service's logs",
  },
  "observability.rowActions": {
    message: "Aktionen für {name}",
    description:
      "aria-label of an override row's overflow menu; {name} is the service",
  },
  "observability.editOverride": {
    message: "Überschreibung bearbeiten",
    description: "Overflow menu item that edits an override",
  },
  "observability.resetToDefault": {
    message: "Auf Standard zurücksetzen",
    description: "Overflow menu item that removes an override",
  },
  "observability.tokenNone": {
    message: "Keiner",
    description: "Default card's token line when none is stored",
  },
  "observability.fieldTokenShort": {
    message: "Token",
    description: "Default card's token label",
  },
  "observability.errorTitle": {
    message: "Log-Streams konnten nicht geladen werden",
    description: "Log Streams load failure title",
  },
  "observability.errorBody": {
    message: "Versuche es gleich noch einmal.",
    description: "Log Streams load failure body",
  },
  "observability.forbiddenTitle": {
    message: "Du darfst Log-Streams nicht ansehen",
    description: "Log Streams forbidden title",
  },
  "observability.forbiddenBody": {
    message: "Bitte einen Workspace-Admin um Zugriff.",
    description: "Log Streams forbidden body",
  },
  "observability.deleteTitle": {
    message: "Log-Stream löschen",
    description: "Delete default log stream dialog title",
  },
  "observability.deleteBody": {
    message:
      "Services leiten keine Logs mehr an {endpoint} weiter, sofern ein Service das Standardziel nicht überschreibt. Das lässt sich nicht rückgängig machen.",
    description:
      "Delete default log stream dialog body; {endpoint} is the destination",
  },
  "observability.deleteConfirm": {
    message: "Log-Stream löschen",
    description: "Delete default log stream confirm button",
  },
  "observability.resetTitle": {
    message: "Auf Standard-Log-Stream zurücksetzen",
    description: "Reset override dialog title",
  },
  "observability.resetBody": {
    message:
      "{name} leitet seine Logs wieder an das Standardziel des Workspace weiter: {endpoint}.",
    description:
      "Reset override dialog body; {name} is the service, {endpoint} the default destination",
  },
  "observability.resetBodyNoDefault": {
    message:
      "{name} leitet keine Logs weiter, weil der Workspace kein Standardziel hat.",
    description:
      "Reset override dialog body when the workspace has no default; {name} is the service",
  },
  "observability.resetConfirm": {
    message: "Bestätigen und zurücksetzen",
    description: "Reset override confirm button",
  },
  "observability.addTitle": {
    message: "Log-Stream hinzufügen",
    description: "Add Log Stream dialog title",
  },
  "observability.editTitle": {
    message: "Log-Stream bearbeiten",
    description: "Edit Log Stream dialog title",
  },
  "observability.dialogDescription": {
    message:
      "Logs werden als RFC-5424-Syslog über TLS-verschlüsseltes TCP gesendet.",
    description: "Add Log Stream dialog description",
  },
  "observability.fieldEndpoint": {
    message: "Log-Endpunkt",
    description: "Log endpoint field label",
  },
  "observability.fieldEndpointPlaceholder": {
    message: "z. B. logs.papertrailapp.com:34302",
    description: "Log endpoint field placeholder (Render's example)",
  },
  "observability.endpointInvalid": {
    message:
      "Der Wert muss im Format Host:Port (z. B. logs.papertrailapp.com:34302) oder eine vollständige http(s)://-URL sein",
    description: "Error under a malformed log endpoint (Render's wording)",
  },
  "observability.fieldToken": {
    message: "Token (optional)",
    description: "Optional token field label",
  },
  "observability.fieldTokenPlaceholder": {
    message: "z. B. tok_123",
    description: "Token field placeholder",
  },
  "observability.fieldTokenStoredPlaceholder": {
    message: "•••••• (gespeichert)",
    description: "Token field placeholder when one is stored",
  },
  "observability.fieldTokenHelp": {
    message:
      "bex sendet den Token mit jeder Logzeile mit, wenn du einen festlegst.",
    description: "Help under the token field",
  },
  "observability.fieldTokenKeep": {
    message:
      "Ein Token ist gespeichert. Lass das Feld leer, um ihn zu behalten.",
    description: "Help under the token field of a stream that has a token",
  },
  "observability.fieldTokenWillDrop": {
    message:
      "Der gespeicherte Token wird entfernt, wenn sich der Endpunkt ändert. Gib einen Token ein, um weiter einen zu senden.",
    description: "Help when the endpoint changed and no new token was typed",
  },
  "observability.docsLink": {
    message: "Mehr zu Tokens in unserer Dokumentation.",
    description: "Link to the log streams docs",
  },
  "observability.cancel": {
    message: "Abbrechen",
    description: "Cancel button of the log stream dialogs",
  },
  "observability.saveChanges": {
    message: "Änderungen speichern",
    description: "Save button of the Edit Log Stream dialog",
  },
  "observability.addStream": {
    message: "Log-Stream hinzufügen",
    description: "Submit button of the Add Log Stream dialog",
  },
  "observability.overrideTitle": {
    message: "Standard-Log-Stream überschreiben",
    description: "Override dialog title",
  },
  "observability.overrideDescription": {
    message: "Wähle einen Service und dann das Ziel seiner Logs.",
    description: "Override dialog description",
  },
  "observability.overrideDescriptionFor": {
    message: "Wähle das Ziel für die Logs von {name}.",
    description:
      "Override dialog description for a known service; {name} is the service",
  },
  "observability.fieldService": {
    message: "Service",
    description: "Service picker label of the override dialog",
  },
  "observability.fieldServicePlaceholder": {
    message: "Service auswählen",
    description: "Service picker placeholder",
  },
  "observability.overrideChoice": {
    message:
      "An einen neuen Log-Stream senden oder Logs dieses Services verwerfen",
    description: "Legend of the override dialog's choice",
  },
  "observability.choiceSend": {
    message: "An ein anderes Ziel weiterleiten",
    description: "Override choice that redirects a service's logs",
  },
  "observability.choiceSendHint": {
    message:
      "Leite die Logs des Services an einen angegebenen Log-Stream weiter und überschreibe damit das Standardziel des Workspace (falls gesetzt).",
    description: "Hint of the redirect choice",
  },
  "observability.choiceDrop": {
    message: "Logs dieses Services nicht weiterleiten",
    description: "Override choice that drops a service's logs",
  },
  "observability.choiceDropHint": {
    message:
      "Leite die Logs des Services an keinen Log-Stream weiter und überschreibe damit das Standardziel des Workspace (falls gesetzt).",
    description: "Hint of the drop choice",
  },
  "observability.planScale": {
    message: "Scale",
    description: "Plan badge on the redirect choice",
  },
  "observability.planPro": {
    message: "Pro",
    description: "Plan badge on the drop choice",
  },
  "observability.saveOverride": {
    message: "Überschreibung speichern",
    description: "Save button of the override dialog",
  },
  "observability.defaultSaved": {
    message: "Log-Stream gespeichert",
    description: "Toast after the default log stream is saved",
  },
  "observability.defaultSaveError": {
    message: "Der Log-Stream konnte nicht gespeichert werden",
    description: "Fallback error when saving the default log stream fails",
  },
  "observability.defaultDeleted": {
    message: "Log-Stream gelöscht",
    description: "Toast after the default log stream is deleted",
  },
  "observability.defaultDeleteError": {
    message: "Der Log-Stream konnte nicht gelöscht werden",
    description: "Fallback error when deleting the default log stream fails",
  },
  "observability.overrideSaved": {
    message: "Überschreibung gespeichert",
    description: "Toast after an override is saved",
  },
  "observability.overrideSaveError": {
    message: "Die Überschreibung konnte nicht gespeichert werden",
    description: "Fallback error when saving an override fails",
  },
  "observability.overrideReset": {
    message: "Auf das Standardziel des Workspace zurückgesetzt",
    description: "Toast after an override is reset",
  },
  "observability.overrideResetError": {
    message: "Die Überschreibung konnte nicht zurückgesetzt werden",
    description: "Fallback error when resetting an override fails",
  },
  "observability.serviceTitle": {
    message: "Log-Stream",
    description:
      "Service Settings section title (Log Stream) and its navigation entry",
  },
  "observability.serviceDescription": {
    message:
      "Leite die Logs deiner bex-Services an deinen externen Logging-Anbieter weiter.",
    description: "Service Settings Log Stream card description",
  },
  "observability.serviceDestinationLabel": {
    message: "Ziel",
    description: "Row label of the service's log destination",
  },
  "observability.serviceDestinationHelp": {
    message:
      "Verwende den Standard-Log-Stream deines Workspace oder überschreibe ihn für diesen Service.",
    description: "Help under the service's log destination label",
  },
  "observability.serviceEndpointLabel": {
    message: "Log-Endpunkt",
    description: "Label of the endpoint on the service's log stream card",
  },
  "observability.serviceNoneExclude": {
    message: "Keiner – Logs ausschließen",
    description: "Endpoint line of a service whose override forwards no logs",
  },
  "observability.serviceOverrides": {
    message: "Überschreibt das Standardziel des Workspace",
    description:
      "Link under the card when the service overrides the workspace default",
  },
  "observability.serviceSetByDefault": {
    message: "Vom Standardziel des Workspace festgelegt",
    description:
      "Link under the card when the workspace default sets the destination",
  },
  "observability.serviceUsingDefault": {
    message: "Verwendet das Standardziel des Workspace",
    description:
      "Link under the card when the service uses the workspace default and none is set",
  },
  "observability.serviceMenu": {
    message: "Log-Stream des Services überschreiben",
    description:
      "aria-label of the service log stream card's menu (Override service log stream)",
  },
  "observability.serviceOverride": {
    message: "Überschreiben",
    description: "Menu item that overrides the service's log stream",
  },
  "observability.metricsTitle": {
    message: "Metrics-Stream",
    description: "Metrics Stream section card title",
  },
  "observability.metricsDescription": {
    message:
      "Sende OpenTelemetry-formatierte Service-Metriken an deinen Observability-Anbieter.",
    description: "Metrics Stream card description",
  },
  "observability.metricsDestinationLabel": {
    message: "Ziel",
    description: "Row label of the metrics stream destination",
  },
  "observability.metricsDestinationHelp": {
    message: "Services im Workspace senden ihre Metriken an dieses Ziel.",
    description: "Help under the metrics stream destination label",
  },
  "observability.metricsAdd": {
    message: "Ziel hinzufügen",
    description: "Button that adds the metrics stream destination",
  },
  "observability.metricsManage": {
    message: "Metrics-Ziel verwalten",
    description: "aria-label of the metrics destination card's menu",
  },
  "observability.metricsEdit": {
    message: "Ziel bearbeiten",
    description: "Menu item that edits the metrics stream",
  },
  "observability.metricsDelete": {
    message: "Ziel löschen",
    description: "Menu item that deletes the metrics stream",
  },
  "observability.metricsEndpoint": {
    message: "Endpunkt",
    description: "Metrics destination card's endpoint label",
  },
  "observability.metricsNeedPro": {
    message:
      "Sende Service-Metriken mit dem Professional-Tarif an deinen Observability-Anbieter.",
    description: "Notice on a Hobby workspace's Metrics Stream section",
  },
  "observability.metricsUpgrade": {
    message: "Upgrade",
    description: "Link to billing after the Metrics Stream plan notice",
  },
  "observability.metricsAddTitle": {
    message: "Metrics-Stream hinzufügen",
    description: "Add metrics stream dialog title",
  },
  "observability.metricsEditTitle": {
    message: "{provider}-Metrics-Stream bearbeiten",
    description:
      "Edit metrics stream dialog title; {provider} is the provider's name",
  },
  "observability.metricsDialogDescription": {
    message:
      "bex sendet die OpenTelemetry-Metriken deiner Services innerhalb weniger Minuten an dieses Ziel.",
    description: "Add and edit metrics stream dialog description",
  },
  "observability.metricsProvider": {
    message: "Observability-Anbieter",
    description: "Label of the provider dropdown",
  },
  "observability.metricsProviderPlaceholder": {
    message: "Anbieter auswählen",
    description: "Placeholder of the provider dropdown",
  },
  "observability.metricsSelect": {
    message: "{field} auswählen",
    description:
      "Placeholder of a provider's dropdown field; {field} is the field's label",
  },
  "observability.metricsRequired": {
    message: "Pflichtfeld",
    description: "Error under an empty metrics stream field",
  },
  "observability.metricsUrlInvalid": {
    message: "Keine gültige URL",
    description: "Error under a metrics stream URL that is not a URL",
  },
  "observability.metricsTokenStoredPlaceholder": {
    message: "Leer lassen, um das gespeicherte Token zu behalten",
    description: "Token placeholder when editing a metrics stream",
  },
  "observability.metricsTokenKeep": {
    message: "Ein Token ist gespeichert. Leer lassen, um es zu behalten.",
    description: "Help in the edit dialog's token field",
  },
  "observability.metricsAddConfirm": {
    message: "Ziel hinzufügen",
    description: "Add metrics stream dialog confirm button",
  },
  "observability.metricsDeleteTitle": {
    message: "Metrics-Stream löschen",
    description: "Delete metrics stream dialog title",
  },
  "observability.metricsDeleteBody": {
    message:
      "Services senden keine Metriken mehr an {provider}. Das kann nicht rückgängig gemacht werden.",
    description:
      "Delete metrics stream dialog body; {provider} is the provider's name",
  },
  "observability.metricsDeleteConfirm": {
    message: "Metrics-Stream löschen",
    description: "Delete metrics stream confirm button",
  },
  "observability.metricsAdded": {
    message:
      "Metrics-Stream hinzugefügt. Dein Observability-Anbieter erhält die Service-Metriken in wenigen Minuten.",
    description: "Toast after the metrics stream is added",
  },
  "observability.metricsUpdated": {
    message:
      "Metrics-Stream aktualisiert. Änderungen greifen in wenigen Minuten.",
    description: "Toast after the metrics stream is edited",
  },
  "observability.metricsRemoved": {
    message: "Metrics-Stream entfernt. Änderungen greifen in wenigen Minuten.",
    description: "Toast after the metrics stream is deleted",
  },
  "observability.metricsSaveError": {
    message: "Der Metrics-Stream konnte nicht gespeichert werden.",
    description: "Fallback error when saving the metrics stream fails",
  },
  "observability.metricsDeleteError": {
    message: "Der Metrics-Stream konnte nicht gelöscht werden.",
    description: "Fallback error when deleting the metrics stream fails",
  },
};

export default deObservability;

import type { TranslationEntry } from "@/i18n";

const deSandboxGroups: Record<string, TranslationEntry> = {
  "sandboxGroups.createTitle": {
    message: "Neue Sandbox-Gruppe",
    description:
      "Title of the new-sandbox-group dialog and its entry in the + New menus",
  },
  "sandboxGroups.createDescription": {
    message:
      "Eine Sandbox-Gruppe begrenzt, wie viele ihrer Sandboxes gleichzeitig aktiv sein können. Gruppennamen müssen innerhalb deines Workspace eindeutig sein.",
    description: "New-sandbox-group dialog description",
  },
  "sandboxGroups.fieldName": {
    message: "Name",
    description: "New-sandbox-group dialog name field label",
  },
  "sandboxGroups.fieldNamePlaceholder": {
    message: "Ein eindeutiger Name für deine Sandbox-Gruppe",
    description: "Placeholder for the new sandbox group's name",
  },
  "sandboxGroups.projectAssignmentDescription": {
    message:
      "Füge diese Sandbox-Gruppe nach der Erstellung einem Projekt und einer Umgebung hinzu.",
    description:
      "Description for the Project/Environment selector on the New Sandbox Group page",
  },
  "sandboxGroups.createCancel": {
    message: "Abbrechen",
    description: "Cancel button of the new-sandbox-group page",
  },
  "sandboxGroups.createSubmit": {
    message: "Sandbox-Gruppe erstellen",
    description: "Submit button of the new-sandbox-group page",
  },
  "sandboxGroups.createError": {
    message: "Sandbox-Gruppe konnte nicht erstellt werden. Erneut versuchen?",
    description: "Error shown when creating a sandbox group fails",
  },
  "sandboxGroups.errorNameTaken": {
    message: "Name wird bereits verwendet",
    description:
      "Inline error under the name field when the group name is already taken",
  },
  "sandboxGroups.errorNameInvalid": {
    message:
      "Ein Gruppenname muss 1 bis {max} Zeichen lang sein, ohne führende oder nachgestellte Leerzeichen und ohne Steuerzeichen.",
    description: "Inline error under the name field when the name is refused",
  },
  "sandboxGroups.errorLimitReached_one": {
    message:
      "Dieser Workspace hat bereits das Maximum von {count} Sandbox-Gruppe.",
    description:
      "Inline alert when the workspace is at its sandbox group limit (singular)",
  },
  "sandboxGroups.errorLimitReached_other": {
    message:
      "Dieser Workspace hat bereits das Maximum von {count} Sandbox-Gruppen.",
    description:
      "Inline alert when the workspace is at its sandbox group limit",
  },
  "sandboxGroups.errorLimitReachedGeneric": {
    message: "Dieser Workspace hat sein Limit für Sandbox-Gruppen erreicht.",
    description:
      "Inline alert for the sandbox group limit when the server names no number",
  },
  "sandboxGroups.errorLimitTitle": {
    message: "Limit für Sandbox-Gruppen erreicht",
    description: "Heading of the inline sandbox-group-limit alert",
  },
  "sandboxGroups.errorPaymentTitle": {
    message: "Zahlungsmethode erforderlich",
    description: "Heading of the inline payment-method-required alert",
  },
  "sandboxGroups.errorPaymentRequired": {
    message:
      "Füge diesem Workspace eine Zahlungsmethode hinzu, um Sandboxes zu erstellen.",
    description:
      "Inline alert when creating a sandbox group requires a payment method",
  },
  "sandboxGroups.addPaymentMethodAction": {
    message: "Zahlungsmethode hinzufügen",
    description: "Link button to workspace billing to add a payment method",
  },
  "sandboxGroups.previewBadge": {
    message: "Vorschau",
    description: "Badge labeling the decorative sandbox group preview panel",
  },
  "sandboxGroups.createdTitle": {
    message: "Sandbox-Gruppe erstellt",
    description: "Toast shown once a sandbox group has been created",
  },
  "sandboxGroups.createdDescription": {
    message:
      "{name} ist bereit. Übergib ihre ID als sandboxGroupId, wenn du darin eine Sandbox erstellst.",
    description: "Dialog description once a sandbox group has been created",
  },
  "sandboxGroups.createdDone": {
    message: "Fertig",
    description: "Button that closes the created-sandbox-group confirmation",
  },
  "sandboxGroups.fieldId": {
    message: "ID",
    description: "Label of the new sandbox group's ID in the confirmation",
  },
  "sandboxGroups.fieldDefault": {
    message: "Standardgruppe",
    description:
      "Label of the confirmation row that says whether the group is the workspace's default",
  },
  "sandboxGroups.defaultYes": {
    message: "Ja",
    description: "The created group is the workspace's default sandbox group",
  },
  "sandboxGroups.defaultNo": {
    message: "Nein",
    description:
      "The created group is not the workspace's default sandbox group",
  },
  "sandboxGroups.fieldConcurrencyLimit": {
    message: "Parallelitätslimit",
    description:
      "Label of the confirmation row with the most active sandboxes the group allows",
  },
  "sandboxGroups.copyId": {
    message: "Sandbox-Gruppen-ID kopieren",
    description: "Accessible label of the copy button next to the group's ID",
  },
  "sandboxGroups.copied": {
    message: "Sandbox-Gruppen-ID kopiert",
    description: "Toast after copying the sandbox group ID",
  },
  "sandboxGroups.copyError": {
    message: "Sandbox-Gruppen-ID konnte nicht kopiert werden",
    description: "Toast when copying the sandbox group ID fails",
  },
  "sandboxGroups.environmentLoading": {
    message: "Umgebungen werden geladen",
    description:
      "Accessible name of the loading placeholder shown where the new-sandbox-group dialog's Environment select will appear",
  },
  "sandboxGroups.environmentsError": {
    message:
      "Deine Umgebungen konnten nicht geladen werden. Du kannst die Gruppe trotzdem ohne Umgebung erstellen.",
    description:
      "Shown in the new-sandbox-group dialog when the workspace's environments could not be read; the group can still be created without one",
  },
  "sandboxGroups.errorEnvironmentGone": {
    message:
      "Diese Umgebung existiert nicht mehr. Wähle eine andere oder keine.",
    description:
      "Inline error under the Environment select when the chosen environment was deleted before the group was created",
  },
  "sandboxGroups.pageTitle": {
    message: "Sandbox-Gruppen",
    description: "Heading for the workspace sandbox groups page",
  },
  "sandboxGroups.pageDescription": {
    message:
      "Verwalte Parallelitätslimits und vermittelte ausgehende Zugangsdaten für jede Gruppe.",
    description: "Subtitle for the workspace sandbox groups page",
  },
  "sandboxGroups.resourceType": {
    message: "Sandbox-Gruppe",
    description: "Singular resource type name for a sandbox group",
  },
  "sandboxGroups.backToList": {
    message: "Zurück zu den Sandbox-Gruppen",
    description:
      "Accessible label of the back link on a sandbox group detail page",
  },
  "sandboxGroups.defaultBadge": {
    message: "Standard",
    description: "Badge indicating the workspace default sandbox group",
  },
  "sandboxGroups.statusReady": {
    message: "Bereit",
    description:
      "Status of a sandbox group row in a project environment's resource table; Render shows every group as Ready",
  },
  "sandboxGroups.listLoadError": {
    message:
      "Sandbox-Gruppen konnten nicht geladen werden. Bitte versuche es erneut.",
    description: "Error state when loading sandbox groups fails",
  },
  "sandboxGroups.listEmptyTitle": {
    message: "Noch keine Sandbox-Gruppen",
    description: "Empty state heading when the workspace has no sandbox groups",
  },
  "sandboxGroups.listEmptyDescription": {
    message:
      "Erstelle eine Sandbox-Gruppe, um Parallelitätslimits und ausgehende Zugangsdaten zu konfigurieren.",
    description: "Empty state body when the workspace has no sandbox groups",
  },
  "sandboxGroups.manageCredentialsButton": {
    message: "Zugangsdaten",
    description:
      "Button on each sandbox group row linking to its detail and credentials",
  },
  "sandboxGroups.detailLoadError": {
    message:
      "Diese Sandbox-Gruppe konnte nicht geladen werden. Bitte versuche es erneut.",
    description: "Error state when loading a single sandbox group fails",
  },
  "sandboxGroups.credColActions": {
    message: "Aktionen",
    description: "Table column header for row actions",
  },
  "sandboxGroups.credPageDescription": {
    message:
      "Schützen Sie Ihre Geheimnisse. Zugangsdaten-Brokering fügt passenden ausgehenden Anfragen aller Sandboxes dieser Gruppe Zugangsdaten hinzu, sodass Ihr Sandbox-Code sie nie sieht.",
    description:
      "Sentence under the Credentials page's heading (Render's Credential Brokering)",
  },
  "sandboxGroups.credRules": {
    message: "Regeln",
    description: "Heading of the Credentials page's list of traffic rules",
  },
  "sandboxGroups.credAddRule": {
    message: "Regel hinzufügen",
    description: "Button that starts a new traffic rule",
  },
  "sandboxGroups.credLimitReached": {
    message: "Diese Gruppe hat das Limit von {max} Regeln erreicht.",
    description: "Notice when a sandbox group has as many rules as it may hold",
  },
  "sandboxGroups.credSaved": {
    message: "Zugangsdaten gespeichert.",
    description: "Toast after a rule was saved",
  },
  "sandboxGroups.credRestored": {
    message: "Version der Zugangsdaten wiederhergestellt.",
    description: "Toast after a credential version was restored",
  },
  "sandboxGroups.credDeleted": {
    message: "Zugangsdaten gelöscht.",
    description: "Toast after a credential was deleted",
  },
  "sandboxGroups.credLoadError": {
    message: "Zugangsdaten konnten nicht geladen werden.",
    description: "Error when a sandbox group's credentials could not be read",
  },
  "sandboxGroups.credEmptyTitle": {
    message: "Noch keine Regeln",
    description:
      "Empty state heading when a sandbox group has no traffic rules",
  },
  "sandboxGroups.credEmptyAdmin": {
    message:
      "Fügen Sie eine Regel hinzu, um festzulegen, welche ausgehenden Anfragen Zugangsdaten erhalten.",
    description: "Empty state sentence for a caller who can add rules",
  },
  "sandboxGroups.credEmptyReadOnly": {
    message:
      "Bitten Sie einen Workspace-Admin, eine Regel für diese Sandbox-Gruppe hinzuzufügen.",
    description: "Empty state sentence for a caller who cannot add rules",
  },
  "sandboxGroups.credNoViewPermission": {
    message:
      "Sie haben keine Berechtigung, die Zugangsdaten dieser Sandbox-Gruppe anzuzeigen.",
    description:
      "Shown in place of the rules to a caller who may not read them",
  },
  "sandboxGroups.credDisabled": {
    message: "Deaktiviert",
    description: "Badge on a rule that is turned off",
  },
  "sandboxGroups.credEnabled": {
    message: "Aktiviert",
    description:
      "Accessible name of the switch in Edit's side panel that turns a rule on",
  },
  "sandboxGroups.credAllMethods": {
    message: "Alle Methoden",
    description: "Badge shown when a credential matches all HTTP methods",
  },
  "sandboxGroups.credAllPaths": {
    message: "Alle Pfade",
    description: "Badge shown when a credential matches all request paths",
  },
  "sandboxGroups.credActionsLabel": {
    message: "Aktionen für {id}",
    description: "Accessible label of a rule's menu",
  },
  "sandboxGroups.credMenuHistory": {
    message: "Versionsverlauf",
    description: "Rule menu item that opens its version history",
  },
  "sandboxGroups.credMenuEdit": {
    message: "Zugangsdaten bearbeiten",
    description: "Rule menu item that opens Edit",
  },
  "sandboxGroups.credMenuDelete": {
    message: "Zugangsdaten löschen",
    description:
      "Rule menu item, and the confirm button, that delete a credential",
  },
  "sandboxGroups.credDeleteTitle": {
    message: "Zugangsdaten löschen?",
    description: "Title of the confirmation that deletes a credential",
  },
  "sandboxGroups.credDeleteBody": {
    message:
      "Passende Anfragen erhalten diese Zugangsdaten nicht mehr. Ihre aufbewahrten Versionen werden ebenfalls gelöscht.",
    description: "Body of the confirmation that deletes a credential",
  },
  "sandboxGroups.credDeleteError": {
    message:
      "Die Zugangsdaten konnten nicht gelöscht werden. Versuchen Sie es erneut.",
    description: "Fallback when deleting a credential fails",
  },
  "sandboxGroups.credNewRuleTitle": {
    message: "Neue Regel",
    description:
      "Title of the rule dialog's first step, where a provider is chosen",
  },
  "sandboxGroups.credStepProviderHelp": {
    message: "Um welche Art von Zugangsdaten handelt es sich?",
    description: "First step of New Traffic Rule: choosing a provider",
  },
  "sandboxGroups.credPresetCustom": {
    message: "Benutzerdefiniert",
    description: "The provider choice for any other API",
  },
  "sandboxGroups.credStepBasics": {
    message: "Grundlagen",
    description: "Step of the rule dialog: the credential's id and secret",
  },
  "sandboxGroups.credStepBasicsHelp": {
    message:
      "Benennen Sie Ihre Zugangsdaten und fügen Sie ihren geheimen Wert hinzu.",
    description: "Sentence under the Basics step's heading",
  },
  "sandboxGroups.credStepMatching": {
    message: "Datenverkehrsabgleich",
    description: "Step of the rule dialog: which requests the rule matches",
  },
  "sandboxGroups.credStepMatchingHelp": {
    message: "Wählen Sie die Anfragen aus, die Zugangsdaten erhalten sollen.",
    description: "Sentence under the Traffic Matching step's heading",
  },
  "sandboxGroups.credStepInjection": {
    message: "Einfügen der Zugangsdaten",
    description:
      "Step of the rule dialog: how the secret is added to a request",
  },
  "sandboxGroups.credStepInjectionHelp": {
    message:
      "Wählen Sie die Werte aus, die passenden Anfragen hinzugefügt werden.",
    description: "Sentence under the Credential Injection step's heading",
  },
  "sandboxGroups.credStepReview": {
    message: "Zusammenfassung",
    description: "Last step of New Traffic Rule",
  },
  "sandboxGroups.credStepReviewHelp": {
    message:
      "Prüfen und erstellen Sie Ihre Regel für den Datenverkehrsabgleich.",
    description: "Sentence under the Summary step's heading",
  },
  "sandboxGroups.credSetUpProvider": {
    message: "{provider} einrichten",
    description: "Basics step heading after choosing a provider preset",
  },
  "sandboxGroups.credSetUpCustom": {
    message: "Zugangsdaten einrichten",
    description: "Basics step heading after choosing Custom",
  },
  "sandboxGroups.credSetUpKeys": {
    message:
      "Öffnen Sie <a>{name}</a> und erstellen Sie einen API-Schlüssel. Fügen Sie ihn hier ein.",
    description:
      "Basics' sentence after choosing a preset; <a> links to the page where the provider's keys are made, which {name} names",
  },
  "sandboxGroups.credKeysBex": {
    message: "die bex-Kontoeinstellungen",
    description:
      "The page of bex's account settings where API keys are made, linked from the bex API preset",
  },
  "sandboxGroups.credKeysOpenAI": {
    message: "das OpenAI-Dashboard",
    description:
      "OpenAI's page where API keys are made, linked from the ChatGPT preset",
  },
  "sandboxGroups.credKeysGoogle": {
    message: "Google AI Studio",
    description:
      "Google's page where API keys are made, linked from the Google preset",
  },
  "sandboxGroups.credKeysAnthropic": {
    message: "die Claude Console",
    description:
      "Anthropic's page where API keys are made, linked from the Anthropic preset",
  },
  "sandboxGroups.credKeysGithub": {
    message: "die GitHub-Token-Einstellungen",
    description:
      "GitHub's page where tokens are made, linked from the GitHub preset",
  },
  "sandboxGroups.credFieldId": {
    message: "Zugangsdaten-ID",
    description: "Form label for credential ID",
  },
  "sandboxGroups.credRequired": {
    message: "Erforderlich",
    description: "Error under a required field left empty",
  },
  "sandboxGroups.credIdInvalid": {
    message:
      "Verwenden Sie URL-sichere Zeichen; IDs dürfen nicht mit rnd- beginnen.",
    description: "Error under an invalid credential id",
  },
  "sandboxGroups.credReplaceSecret": {
    message: "Geheimen Wert ersetzen",
    description: "Checkbox in Edit that reveals a new secret value",
  },
  "sandboxGroups.credFieldSecret": {
    message: "Geheimer Wert",
    description: "Label of the write-only secret value",
  },
  "sandboxGroups.credSecretHelp": {
    message:
      "Werte können nur geschrieben und nicht abgerufen werden. Ein leerer Wert ist zulässig.",
    description: "Help under the secret value",
  },
  "sandboxGroups.credSecretInvalid": {
    message:
      "Verwenden Sie höchstens 5 KiB ohne Zeilenumbrüche oder Nullzeichen.",
    description:
      "Error under a secret value that is too long or has line breaks",
  },
  "sandboxGroups.credHostName": {
    message: "Hostname",
    description:
      "Label of the host a rule matches, and its Summary and version history row",
  },
  "sandboxGroups.credHostHelp": {
    message:
      "Exakter öffentlicher Hostname, ohne Schema, Port oder Platzhalter.",
    description: "Help under the host name",
  },
  "sandboxGroups.credHostReadOnlyHelp": {
    message:
      "Zum Ändern der Domain ist die Berechtigung zum Verwalten von Geheimnissen erforderlich.",
    description:
      "Help under the read-only host name for a caller who cannot change it",
  },
  "sandboxGroups.credHostInvalid": {
    message:
      "Geben Sie einen Hostnamen ohne Schema, Port oder Platzhalter ein.",
    description: "Error under an invalid host name",
  },
  "sandboxGroups.credAdditionalConditions": {
    message: "Zusätzliche Bedingungen",
    description:
      "Heading over the methods and paths a rule matches, and the Summary section showing them",
  },
  "sandboxGroups.credMethodsLegend": {
    message: "HTTP-Methoden",
    description: "Legend of the HTTP method checkboxes",
  },
  "sandboxGroups.credMethodsHelp": {
    message:
      "Wählen Sie, welche Anfragemethoden diese Zugangsdaten verwenden können.",
    description: "Help under the HTTP methods legend",
  },
  "sandboxGroups.credPaths": {
    message: "Pfade",
    description:
      "Label of the paths a rule matches, and its Summary and version history row",
  },
  "sandboxGroups.credPathsHelp": {
    message: "Ein Pfad pro Zeile. Leer lassen, um alle Pfade zuzulassen.",
    description: "Help under the paths",
  },
  "sandboxGroups.credPathsInvalid": {
    message:
      "Verwenden Sie Pfade, die mit / beginnen, mit Platzhaltern für ein oder mehrere Segmente des Anfragepfads",
    description: "Error under paths that are not exact absolute paths",
  },
  "sandboxGroups.credPathExamples": {
    message: "Pfadbeispiele",
    description:
      "Accessible name and title of the popover explaining path wildcards",
  },
  "sandboxGroups.credPathExamplesHelp": {
    message:
      "Ein Pfad kann Platzhalter verwenden, um ein oder mehrere Segmente des Anfragepfads abzugleichen.",
    description: "First sentence of the Path examples popover",
  },
  "sandboxGroups.credPathExamplesPath": {
    message: "Pfad",
    description: "Column header of the Path examples table: the path",
  },
  "sandboxGroups.credPathExamplesDescription": {
    message: "Beschreibung",
    description:
      "Column header of the Path examples table: what the path matches",
  },
  "sandboxGroups.credPathExampleExact": {
    message: "Trifft Anfragen an genau den Pfad <c>/user</c>.",
    description: "Path examples row; <c> marks a path, kept as it is",
  },
  "sandboxGroups.credPathExampleOne": {
    message:
      "Trifft Anfragen mit genau einem Segment zwischen <c>/users</c> und <c>/repos</c> (z. B. <c>/users/example/repos</c>).",
    description: "Path examples row; <c> marks a path, kept as it is",
  },
  "sandboxGroups.credPathExampleMany": {
    message:
      "Trifft Anfragen mit einem oder mehreren Segmenten zwischen <c>/users</c> und <c>/repos</c>.",
    description: "Path examples row; <c> marks a path, kept as it is",
  },
  "sandboxGroups.credValues": {
    message: "Werte",
    description:
      "Legend over the injection type, name and template, and the Summary section showing them",
  },
  "sandboxGroups.credValuesHelp": {
    message:
      "Verwenden Sie {token} an der Stelle des Geheimnisses, zum Beispiel Bearer {token}.",
    description:
      "Sentence under the Values legend; {token} is the secret placeholder",
  },
  "sandboxGroups.credInjectionType": {
    message: "Einfügetyp",
    description: "Hidden label of the injection type select",
  },
  "sandboxGroups.credInjectionHeader": {
    message: "Header",
    description: "Injection type: an HTTP header",
  },
  "sandboxGroups.credInjectionBasic": {
    message: "Basic Auth",
    description: "Injection type: HTTP Basic authentication",
  },
  "sandboxGroups.credInjectionCookie": {
    message: "HTTP-Cookie",
    description: "Injection type option for HTTP cookie",
  },
  "sandboxGroups.credInjectionQuery": {
    message: "Abfrageparameter",
    description: "Injection type: a URL query parameter",
  },
  "sandboxGroups.credHeaderName": {
    message: "Header-Name",
    description:
      "Hidden label and placeholder of the header a Header injection sets",
  },
  "sandboxGroups.credCookieName": {
    message: "Cookie-Name",
    description:
      "Hidden label and placeholder of the cookie a Cookie injection sets",
  },
  "sandboxGroups.credQueryName": {
    message: "Name des Abfrageparameters",
    description:
      "Hidden label and placeholder of the parameter a Query parameter injection sets",
  },
  "sandboxGroups.credTemplate": {
    message: "Wertvorlage",
    description:
      "Hidden label of the value template, and its version history row",
  },
  "sandboxGroups.credTemplateInvalid": {
    message:
      "Verwenden Sie {token} höchstens fünfmal und ohne andere Ersetzungen.",
    description:
      "Error under an invalid value template; {token} is the secret placeholder",
  },
  "sandboxGroups.credCurrentSecret": {
    message: "Aktueller geheimer Wert",
    description: "Note in Edit that the stored secret stays",
  },
  "sandboxGroups.credMethods": {
    message: "Methoden",
    description:
      "Summary and version history row: the HTTP methods a rule matches",
  },
  "sandboxGroups.credRequestsMatching": {
    message: "Passende Anfragen",
    description: "Summary section: the host a rule matches",
  },
  "sandboxGroups.credEdit": {
    message: "Bearbeiten",
    description: "Button on each Summary section that returns to its step",
  },
  "sandboxGroups.credEditRequestsMatching": {
    message: "Passende Anfragen bearbeiten",
    description:
      "Accessible name of the Summary's Edit button for Requests matching",
  },
  "sandboxGroups.credEditAdditionalConditions": {
    message: "Zusätzliche Bedingungen bearbeiten",
    description:
      "Accessible name of the Summary's Edit button for Additional conditions",
  },
  "sandboxGroups.credEditValues": {
    message: "Werte bearbeiten",
    description: "Accessible name of the Summary's Edit button for Values",
  },
  "sandboxGroups.credBack": {
    message: "Zurück",
    description: "Button that returns to the previous step",
  },
  "sandboxGroups.credContinue": {
    message: "Weiter",
    description: "Button that checks a step and opens the next",
  },
  "sandboxGroups.credCreateRule": {
    message: "Regel erstellen",
    description: "Button on Summary that creates the rule",
  },
  "sandboxGroups.credSave": {
    message: "Speichern",
    description: "Button that saves an edited credential",
  },
  "sandboxGroups.credSaveError": {
    message:
      "Die Zugangsdaten konnten nicht gespeichert werden. Prüfen Sie die Konfiguration und Ihre Berechtigungen und versuchen Sie es erneut.",
    description: "Fallback when saving a credential fails",
  },
  "sandboxGroups.credDiscardTitle": {
    message: "Nicht gespeicherte Änderungen verwerfen?",
    description: "Title asking before a dirty credential dialog closes",
  },
  "sandboxGroups.credDiscardBody": {
    message: "Ihre Änderungen an diesen Zugangsdaten wurden nicht gespeichert.",
    description: "Body asking before a dirty credential dialog closes",
  },
  "sandboxGroups.credKeepEditing": {
    message: "Weiter bearbeiten",
    description: "Button that returns to the credential dialog",
  },
  "sandboxGroups.credDiscard": {
    message: "Verwerfen",
    description: "Button that closes the credential dialog without saving",
  },
  "sandboxGroups.credUnsavedLabel": {
    message: "Zugangsdaten",
    description:
      "What the page's unsaved-changes warning names while a credential dialog has changes",
  },
  "sandboxGroups.credUpdatedOn": {
    message: "Aktualisiert am {date}",
    description:
      "Date the edited credential last changed, in Edit's side panel",
  },
  "sandboxGroups.credNoVersion": {
    message: "Keine Version verfügbar",
    description: "Edit's side panel when the credential has no version",
  },
  "sandboxGroups.credSettingsNav": {
    message: "Einstellungen der Zugangsdaten",
    description: "Accessible name of Edit's step navigation",
  },
  "sandboxGroups.credHistoryLabel": {
    message: "Verlauf für {id}",
    description: "Accessible name of a credential's version history",
  },
  "sandboxGroups.credHistoryDescription": {
    message:
      "Konfiguration und Versionsverlauf der Zugangsdaten. Geheime Werte werden nie angezeigt.",
    description: "Sentence under the version history's title",
  },
  "sandboxGroups.credInjection": {
    message: "Einfügen",
    description: "Version history row: how a credential is injected",
  },
  "sandboxGroups.credHistoryError": {
    message: "Der Versionsverlauf konnte nicht geladen werden.",
    description: "Version history when its versions could not be read",
  },
  "sandboxGroups.credVersionsHeading": {
    message: "Versionen",
    description: "Heading of a credential's retained versions",
  },
  "sandboxGroups.credVersionsHelp": {
    message:
      "Beim Wiederherstellen wird eine neue Revision mit der Konfiguration und dem geheimen Wert der ausgewählten Version erstellt.",
    description: "Sentence under the Versions heading",
  },
  "sandboxGroups.credNoVersions": {
    message: "Keine aufbewahrten Versionen.",
    description: "Version history with no retained versions",
  },
  "sandboxGroups.credVersion": {
    message: "Version {version}",
    description: "A retained version",
  },
  "sandboxGroups.credVersionCurrent": {
    message: "Version {version} (aktuell)",
    description: "The version a credential is on",
  },
  "sandboxGroups.credRestoreVersion": {
    message: "Version {version} wiederherstellen",
    description: "Button that restores a version",
  },
  "sandboxGroups.credFingerprint": {
    message: "Fingerabdruck: {fingerprint}",
    description: "A version's fingerprint",
  },
  "sandboxGroups.credRestoredFrom": {
    message: "Wiederhergestellt aus Version {version}",
    description: "The version a restored version was copied from",
  },
  "sandboxGroups.credRestoreTitle": {
    message: "Version {version} wiederherstellen?",
    description: "Title of the confirmation that restores a version",
  },
  "sandboxGroups.credRestoreBody": {
    message:
      "Dadurch werden die aktuelle Konfiguration und das Geheimnis für {id} ersetzt. Passende Anfragen verwenden die wiederhergestellten Zugangsdaten.",
    description: "Body of the confirmation that restores a version",
  },
  "sandboxGroups.credRestoreConfirm": {
    message: "Version wiederherstellen",
    description: "Button that confirms a restore",
  },
  "sandboxGroups.credRestoreError": {
    message:
      "Diese Version konnte nicht wiederhergestellt werden. Möglicherweise wird sie nicht mehr aufbewahrt. Schließen und öffnen Sie den Versionsverlauf erneut, um ihn zu aktualisieren.",
    description: "Fallback when restoring a version fails",
  },
  "sandboxGroups.credErrorExists": {
    message:
      "Zugangsdaten mit der ID „{id}“ existieren in dieser Gruppe bereits.",
    description: "Inline error when creating a duplicate credential ID",
  },
  "sandboxGroups.credErrorBusy": {
    message:
      "In dieser Gruppe läuft bereits eine andere Aktualisierung. Bitte gleich erneut versuchen.",
    description:
      "Error when concurrent credential writes contend on the group lock",
  },
  "sandboxGroups.credErrorUnavailable": {
    message: "Der Zugangsdatenspeicher ist derzeit nicht verfügbar.",
    description:
      "Error when OpenBao credential storage is unconfigured or unreachable",
  },
  "sandboxGroups.credErrorVersionNotFound": {
    message: "Diese Version wird nicht mehr aufbewahrt.",
    description: "Error when restoring an evicted or unknown version",
  },
};

export default deSandboxGroups;

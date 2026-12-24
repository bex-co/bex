import type { TranslationEntry } from "@/i18n";

const de: Record<string, TranslationEntry> = {
  "sandboxGroupPages.navSandboxes": {
    message: "Sandboxes",
    description: "Sidebar entry and heading: a sandbox group's sandboxes",
  },
  "sandboxGroupPages.navSnapshots": {
    message: "Snapshots",
    description: "Sidebar entry and heading: a sandbox group's snapshots",
  },
  "sandboxGroupPages.navImages": {
    message: "Images",
    description:
      "Sidebar entry, heading and title: the images imported into a sandbox group, in Render's word for the page",
  },
  "sandboxGroupPages.navSettings": {
    message: "Einstellungen",
    description: "Sidebar entry and heading: a sandbox group's settings",
  },
  "sandboxGroupPages.navCredentials": {
    message: "Zugangsdaten",
    description: "Sidebar entry: a sandbox group's brokered credentials",
  },
  "sandboxGroupPages.credentialsTitle": {
    message: "Zugangsdaten-Brokering",
    description: "Heading of a sandbox group's Credentials page (Render's)",
  },
  "sandboxGroupPages.statusCreating": {
    message: "Wird erstellt",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusRunning": {
    message: "Läuft",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusResuming": {
    message: "Wird fortgesetzt",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusSuspending": {
    message: "Wird pausiert",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusSuspended": {
    message: "Pausiert",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusErrored": {
    message: "Fehlerhaft",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusTerminated": {
    message: "Beendet",
    description: "Sandbox status",
  },
  "sandboxGroupPages.rangeLabel": {
    message: "Zeitraum",
    description: "Accessible name of the time range picker",
  },
  "sandboxGroupPages.rangeHour": {
    message: "Letzte Stunde",
    description: "Time range option",
  },
  "sandboxGroupPages.rangeDay": {
    message: "Letzte 24 Stunden",
    description: "Time range option",
  },
  "sandboxGroupPages.rangeWeek": {
    message: "Letzte 7 Tage",
    description: "Time range option",
  },
  "sandboxGroupPages.rangeMonth": {
    message: "Letzte 30 Tage",
    description: "Time range option",
  },
  "sandboxGroupPages.rangeAll": {
    message: "Gesamter Zeitraum",
    description: "Time range option",
  },
  "sandboxGroupPages.searchSandboxes": {
    message: "Nach Name, Sandbox-ID oder Status suchen",
    description: "Placeholder of the Sandboxes search",
  },
  "sandboxGroupPages.searchSnapshots": {
    message: "Snapshots durchsuchen",
    description: "Placeholder of the Snapshots search",
  },
  "sandboxGroupPages.searchImages": {
    message: "Images durchsuchen",
    description: "Placeholder of the Custom images search",
  },
  "sandboxGroupPages.pauseLive": {
    message: "Live-Updates pausieren",
    description: "Button that stops the list refreshing",
  },
  "sandboxGroupPages.resumeLive": {
    message: "Live-Updates fortsetzen",
    description: "Button that restarts the list refreshing",
  },
  "sandboxGroupPages.showHideColumns": {
    message: "Spalten ein- oder ausblenden",
    description: "Accessible name of the columns menu",
  },
  "sandboxGroupPages.summaryTotal": {
    message: "Gesamt",
    description: "Summary: runs that ended in the time range",
  },
  "sandboxGroupPages.summaryErrored": {
    message: "Fehlerhaft",
    description: "Summary: share of runs that ended in an error",
  },
  "sandboxGroupPages.summaryErroredTip": {
    message: "Anteil der Sandboxes im Zeitraum, die mit einem Fehler endeten.",
    description: "Tooltip of the Errored summary",
  },
  "sandboxGroupPages.summaryRunning": {
    message: "Laufend",
    description: "Summary: sandboxes active now",
  },
  "sandboxGroupPages.summaryRunningTip": {
    message:
      "Sandboxes, die gerade erstellt werden, laufen, fortgesetzt oder pausiert werden, unabhängig vom Zeitraum. Sie zählen zum Parallelitätslimit.",
    description: "Tooltip of the Running summary",
  },
  "sandboxGroupPages.loadRunsError": {
    message: "Sandbox-Läufe konnten nicht geladen werden",
    description: "The run chart failed to load",
  },
  "sandboxGroupPages.runsChartLabel": {
    message:
      "Beendete Sandbox-Läufe: {succeeded} erfolgreich, {errored} fehlerhaft",
    description: "Accessible name of the run chart",
  },
  "sandboxGroupPages.runsSucceeded": {
    message: "Erfolgreich",
    description: "Chart legend: runs that ended without an error",
  },
  "sandboxGroupPages.runsErrored": {
    message: "Fehlerhaft",
    description: "Chart legend: runs that ended in an error",
  },
  "sandboxGroupPages.selectedCount_one": {
    message: "{count} Sandbox ausgewählt",
    description: "How many rows are selected",
  },
  "sandboxGroupPages.selectedCount_other": {
    message: "{count} Sandboxes ausgewählt",
    description: "How many rows are selected",
  },
  "sandboxGroupPages.suspendSelected": {
    message: "Pausieren",
    description: "Button: suspend the selected sandboxes that are running",
  },
  "sandboxGroupPages.suspendTitle_one": {
    message: "{count} Sandbox pausieren",
    description:
      "Suspend confirmation title, and the label of its confirm button",
  },
  "sandboxGroupPages.suspendTitle_other": {
    message: "{count} Sandboxes pausieren",
    description:
      "Suspend confirmation title, and the label of its confirm button",
  },
  "sandboxGroupPages.suspendDescriptionNamed": {
    message:
      "{name} pausieren? Laufende Befehle und Shells werden getrennt. Die Dateien jeder Sandbox bleiben erhalten, ihre laufenden Befehle enden; die nächste Verbindung setzt sie fort.",
    description:
      "Suspend confirmation body for one sandbox; {name} is its name or id, in bold. bex keeps a suspended sandbox's files only, so never say its state, memory or processes are kept",
  },
  "sandboxGroupPages.suspendDescription_one": {
    message:
      "{count} Sandbox pausieren? Laufende Befehle und Shells werden getrennt. Die Dateien jeder Sandbox bleiben erhalten, ihre laufenden Befehle enden; die nächste Verbindung setzt sie fort.",
    description:
      "Suspend confirmation body for several sandboxes, above a list of them. bex keeps a suspended sandbox's files only, so never say its state, memory or processes are kept",
  },
  "sandboxGroupPages.suspendDescription_other": {
    message:
      "{count} Sandboxes pausieren? Laufende Befehle und Shells werden getrennt. Die Dateien jeder Sandbox bleiben erhalten, ihre laufenden Befehle enden; die nächste Verbindung setzt sie fort.",
    description:
      "Suspend confirmation body for several sandboxes, above a list of them. bex keeps a suspended sandbox's files only, so never say its state, memory or processes are kept",
  },
  "sandboxGroupPages.suspendRequested_one": {
    message: "Pausieren für {count} Sandbox angefordert.",
    description: "Toast: bex-api accepted this many suspensions",
  },
  "sandboxGroupPages.suspendRequested_other": {
    message: "Pausieren für {count} Sandboxes angefordert.",
    description: "Toast: bex-api accepted this many suspensions",
  },
  "sandboxGroupPages.suspendFailed_one": {
    message: "{count} Sandbox konnte nicht pausiert werden. {reason}",
    description:
      "Error in the suspend confirmation, above the sandboxes that stay in it; {reason} is bex-api's refusal or the fallback sentence",
  },
  "sandboxGroupPages.suspendFailed_other": {
    message: "{count} Sandboxes konnten nicht pausiert werden. {reason}",
    description:
      "Error in the suspend confirmation, above the sandboxes that stay in it; {reason} is bex-api's refusal or the fallback sentence",
  },
  "sandboxGroupPages.suspendErrorFallback": {
    message:
      "Die Sandbox konnte nicht pausiert werden. Versuche es gleich noch einmal.",
    description: "The {reason} of a failed suspension when bex-api gave none",
  },
  "sandboxGroupPages.sandboxNameWithId": {
    message: "{name} ({id})",
    description: "A sandbox in a list: its name, then its id",
  },
  "sandboxGroupPages.terminateSelected": {
    message: "Beenden",
    description: "Button: terminate the selected sandboxes",
  },
  "sandboxGroupPages.terminateTitle_one": {
    message: "{count} Sandbox beenden?",
    description: "Terminate confirmation title",
  },
  "sandboxGroupPages.terminateTitle_other": {
    message: "{count} Sandboxes beenden?",
    description: "Terminate confirmation title",
  },
  "sandboxGroupPages.terminateDescription_one": {
    message:
      "{count} Sandbox wird gestoppt, und alles darin, was nicht in einem Snapshot gesichert ist, geht verloren.",
    description: "Terminate confirmation body",
  },
  "sandboxGroupPages.terminateDescription_other": {
    message:
      "Die {count} Sandboxes werden gestoppt, und alles darin, was nicht in einem Snapshot gesichert ist, geht verloren.",
    description: "Terminate confirmation body",
  },
  "sandboxGroupPages.terminateConfirm": {
    message: "Beenden",
    description: "Terminate confirmation button",
  },
  "sandboxGroupPages.terminateFailed_one": {
    message:
      "{count} Sandbox konnte nicht beendet werden. Bitte versuche es erneut.",
    description: "Toast: a terminate failed",
  },
  "sandboxGroupPages.terminateFailed_other": {
    message:
      "{count} Sandboxes konnten nicht beendet werden. Bitte versuche es erneut.",
    description: "Toast: terminates failed",
  },
  "sandboxGroupPages.terminateStarted_one": {
    message: "{count} Sandbox wird beendet",
    description: "Toast: a terminate was accepted",
  },
  "sandboxGroupPages.terminateStarted_other": {
    message: "{count} Sandboxes werden beendet",
    description: "Toast: terminates were accepted",
  },
  "sandboxGroupPages.suspendSandbox": {
    message: "Sandbox pausieren",
    description: "Menu item of a sandbox's row and of its drawer",
  },
  "sandboxGroupPages.terminateSandbox": {
    message: "Sandbox beenden",
    description: "Menu item of a sandbox's row and of its drawer",
  },
  "sandboxGroupPages.sandboxActions": {
    message: "Sandbox-Aktionen",
    description:
      "Accessible name of the menu of a sandbox's row and of its drawer",
  },
  "sandboxGroupPages.loadSandboxError": {
    message: "Die Sandbox konnte nicht geladen werden",
    description: "A sandbox's drawer failed to load",
  },
  "sandboxGroupPages.loadSandboxesError": {
    message: "Sandboxes konnten nicht geladen werden",
    description: "The list failed to load",
  },
  "sandboxGroupPages.noMatchingSandboxes": {
    message: "Keine passenden Sandboxes",
    description: "Empty state with filters",
  },
  "sandboxGroupPages.noMatchingSandboxesHelp": {
    message: "Versuche eine andere Suche oder erweitere den Zeitraum.",
    description: "Empty state with filters",
  },
  "sandboxGroupPages.clearFilters": {
    message: "Filter zurücksetzen",
    description: "Button: reset the search and time range",
  },
  "sandboxGroupPages.firstSandboxTitle": {
    message: "Erstelle deine erste Sandbox",
    description: "Empty state title of the Sandboxes page",
  },
  "sandboxGroupPages.firstSandboxDescription": {
    message:
      "Starte eine Sandbox über die CLI oder richte deinen Code so ein, dass er Sandboxes programmatisch mit den SDKs für TypeScript und Python erstellt.",
    description: "Empty state body of the Sandboxes page",
  },
  "sandboxGroupPages.starterCli": {
    message: "CLI",
    description: "Starter tab: the command line",
  },
  "sandboxGroupPages.starterSdk": {
    message: "SDK",
    description: "Starter tab: the SDKs",
  },
  "sandboxGroupPages.starterInstallCli": {
    message: "Neueste CLI installieren oder aktualisieren",
    description: "Starter step",
  },
  "sandboxGroupPages.starterHomebrew": {
    message: "Homebrew",
    description: "Install method",
  },
  "sandboxGroupPages.starterDirect": {
    message: "Direkter Download",
    description: "Install method",
  },
  "sandboxGroupPages.starterLogin": {
    message: "Anmelden und diesen Workspace verwenden",
    description: "Starter step",
  },
  "sandboxGroupPages.starterCreateSandbox": {
    message: "Sandbox mit den Standardeinstellungen erstellen",
    description: "Starter step",
  },
  "sandboxGroupPages.starterApiKey": {
    message: "API-Schlüssel festlegen",
    description: "Starter step",
  },
  "sandboxGroupPages.starterApiKeyHelp": {
    message:
      "Führe dies im Terminal aus, in dem du deinen Code ausführst. Das SDK liest deinen Schlüssel aus der Umgebungsvariable RENDER_API_KEY. Ersetze den Platzhalter durch einen bex-API-Schlüssel.",
    description: "Starter step help",
  },
  "sandboxGroupPages.starterInstallSdk": {
    message: "Projekt einrichten und SDK installieren",
    description: "Starter step",
  },
  "sandboxGroupPages.starterPythonNeeds": {
    message:
      "Erfordert Python 3.10 oder neuer. -U aktualisiert ein älteres SDK; 1.4.0 und älter unterstützen keine Sandboxes.",
    description: "Starter step help",
  },
  "sandboxGroupPages.starterNodeNeeds": {
    message:
      "Erfordert Node.js 18 oder neuer. @latest aktualisiert auch ein bereits installiertes älteres SDK.",
    description: "Starter step help",
  },
  "sandboxGroupPages.starterFirstSandboxFile": {
    message: "Erste Sandbox initialisieren",
    description: "Starter step",
  },
  "sandboxGroupPages.starterRun": {
    message: "Code lokal ausführen",
    description: "Starter step",
  },
  "sandboxGroupPages.starterTypeScript": {
    message: "TypeScript",
    description: "SDK language",
  },
  "sandboxGroupPages.starterPython": {
    message: "Python",
    description: "SDK language",
  },
  "sandboxGroupPages.colSandbox": { message: "Sandbox", description: "Column" },
  "sandboxGroupPages.colStatus": { message: "Status", description: "Column" },
  "sandboxGroupPages.colCreated": {
    message: "Erstellt",
    description: "Column",
  },
  "sandboxGroupPages.colDuration": { message: "Dauer", description: "Column" },
  "sandboxGroupPages.colPlan": { message: "Tarif", description: "Column" },
  "sandboxGroupPages.colSource": {
    message: "Gestartet aus",
    description: "Column: the image or snapshot a sandbox started from",
  },
  "sandboxGroupPages.colActions": {
    message: "Aktionen",
    description: "Screen-reader name of the column that holds each row's menu",
  },
  "sandboxGroupPages.selectAll": {
    message: "Alle Sandboxes auf dieser Seite auswählen",
    description: "Accessible name of the select-all checkbox",
  },
  "sandboxGroupPages.selectSandbox": {
    message: "{name} auswählen",
    description: "Accessible name of a row's checkbox",
  },
  "sandboxGroupPages.baseImage": {
    message: "Basis-Image",
    description: "A sandbox started from the default image",
  },
  "sandboxGroupPages.importedImage": {
    message: "Importiertes Image",
    description: "A sandbox started from an imported image",
  },
  "sandboxGroupPages.previousPage": {
    message: "Zurück",
    description: "Paging button",
  },
  "sandboxGroupPages.nextPage": {
    message: "Weiter",
    description: "Paging button",
  },
  "sandboxGroupPages.switchedToRunning": {
    message:
      "Deine ausgewählte Sandbox wurde gestoppt. Es wurde zu einer laufenden gewechselt.",
    description: "Toast when the open sandbox stops",
  },
  "sandboxGroupPages.copied": { message: "Kopiert", description: "Copy toast" },
  "sandboxGroupPages.copyError": {
    message: "Kopieren fehlgeschlagen",
    description: "Copy failed toast",
  },
  "sandboxGroupPages.copySandboxId": {
    message: "Sandbox-ID kopieren",
    description: "Copy button",
  },
  "sandboxGroupPages.copySnapshotId": {
    message: "Snapshot-ID kopieren",
    description: "Copy button",
  },
  "sandboxGroupPages.tabEvents": {
    message: "Ereignisse",
    description: "Drawer tab",
  },
  "sandboxGroupPages.tabSnapshots": {
    message: "Snapshots",
    description: "Drawer tab",
  },
  "sandboxGroupPages.tabDetails": {
    message: "Details",
    description: "Drawer tab and section",
  },
  "sandboxGroupPages.tabLogs": {
    message: "Logs",
    description: "Drawer tab: the sandbox's command output (w1/m757)",
  },
  "sandboxGroupPages.tabShell": {
    message: "Shell",
    description: "Drawer tab: a web shell in the sandbox (w8-routine/m991)",
  },
  "sandboxGroupPages.shellConnecting": {
    message: "Verbindung wird hergestellt…",
    description: "Shell status while it connects, Render's words",
  },
  "sandboxGroupPages.shellConnected": {
    message: "Verbunden",
    description: "Shell status when the shell is live",
  },
  "sandboxGroupPages.shellExited": {
    message: "Die Shell wurde beendet.",
    description: "Shell status when the shell exited, Render's words",
  },
  "sandboxGroupPages.shellDisconnected": {
    message: "Die Verbindung zur Shell wurde getrennt.",
    description:
      "Shell status when the server ended the shell for a stated reason, Render's words",
  },
  "sandboxGroupPages.shellCouldNotStart": {
    message: "Die Shell konnte nicht gestartet werden.",
    description:
      "Shell status when it failed to start or connect, Render's words",
  },
  "sandboxGroupPages.shellCouldNotStartRetry": {
    message:
      "Die Shell konnte nicht gestartet werden. Versuche es gleich noch einmal.",
    description:
      "Shell error when it could not start for a reason it does not name, Render's words",
  },
  "sandboxGroupPages.shellStartNew": {
    message: "Neue Shell starten",
    description:
      "Button that opens a new shell after one ended, Render's words",
  },
  "sandboxGroupPages.shellEndRevoked": {
    message: "Dein Zugriff auf diese Sandbox wurde beendet.",
    description:
      "Shell end reason: the caller lost access to the sandbox (deliberately unspecific)",
  },
  "sandboxGroupPages.shellEndStopped": {
    message:
      "Die Sandbox läuft nicht mehr. Starte eine neue Shell, um sie fortzusetzen.",
    description:
      "Shell end reason: the sandbox stopped running (suspended or ended) under the shell",
  },
  "sandboxGroupPages.shellEndTimeout": {
    message:
      "Die Shell hat ihr Zeitlimit erreicht. Starte eine neue Shell, um weiterzuarbeiten.",
    description: "Shell end reason: it reached its time limit",
  },
  "sandboxGroupPages.shellEndUnverified": {
    message:
      "Dein Zugriff konnte nicht erneut geprüft werden, daher wurde die Shell geschlossen. Starte eine neue Shell, um es erneut zu versuchen.",
    description:
      "Shell end reason: the periodic access check could not complete",
  },
  "sandboxGroupPages.shellLimited": {
    message: "Shell-Zugriff ist eingeschränkt",
    description: "Title when the caller may not open a shell, Render's words",
  },
  "sandboxGroupPages.shellProtected": {
    message: "Geschützte Umgebung",
    description:
      "Title when a protected environment's rule refuses the shell, Render's words",
  },
  "sandboxGroupPages.shellForbidden": {
    message:
      "Du hast keine Berechtigung, eine Shell in dieser Sandbox zu öffnen.",
    description:
      "Why the caller may not open a shell in the sandbox, Render's words",
  },
  "sandboxGroupPages.shellSuspended": {
    message: "Diese Sandbox ist pausiert",
    description:
      "Shell tab of a suspended sandbox before the person resumes it, Render's words",
  },
  "sandboxGroupPages.shellResumeAndOpen": {
    message: "Fortsetzen und Shell öffnen",
    description:
      "Button that resumes a suspended sandbox and opens its shell, Render's words",
  },
  "sandboxGroupPages.shellUnavailable": {
    message:
      "Die Shell im Browser ist auf dieser Plattform nicht aktiviert. Verbinde dich stattdessen per SSH.",
    description:
      "Shell error when the browser shell is not configured on the platform",
  },
  "sandboxGroupPages.shellStillResuming": {
    message:
      "Die Sandbox wird noch fortgesetzt. Versuche es gleich noch einmal.",
    description:
      "Shell error when the sandbox did not finish resuming yet, Render's words",
  },
  "sandboxGroupPages.shellGroupLimit": {
    message:
      "Diese Gruppe hat ihr Limit von {limit} laufenden Sandboxen erreicht. Stoppe eine und versuche es dann erneut.",
    description:
      "Shell error when the sandbox's group is at its concurrency limit; {limit} is the limit, Render's words",
  },
  "sandboxGroupPages.shellGroupLimitNoCount": {
    message:
      "Diese Gruppe hat ihr Limit laufender Sandboxen erreicht. Stoppe eine und versuche es dann erneut.",
    description:
      "Shell error when the sandbox's group is at its concurrency limit and the limit is unknown, Render's words",
  },
  "sandboxGroupPages.shellSandboxEnded": {
    message: "Die Sandbox wurde beendet, daher kann keine Shell starten.",
    description: "Shell error when the sandbox has ended, Render's words",
  },
  "sandboxGroupPages.shellNotAvailable": {
    message:
      "Für diese Sandbox ist keine Shell verfügbar. Sie wurde möglicherweise beendet.",
    description: "Shell error when the sandbox is not found, Render's words",
  },
  "sandboxGroupPages.viewInLogs": {
    message: "In Logs anzeigen",
    description:
      "Execution event action: open the Logs tab on the command's run, Render's words",
  },
  "sandboxGroupPages.eventFullCommand": {
    message: "Vollständiger Befehl",
    description:
      "Execution event's code block title: a command's full command, Render's words (w1/225)",
  },
  "sandboxGroupPages.eventPath": {
    message: "Pfad",
    description:
      "Execution event's code block title: a file transfer's path, Render's words (w1/225)",
  },
  "sandboxGroupPages.copyFullCommand": {
    message: "Vollständigen Befehl kopieren",
    description: "Copy button in a command's code block, Render's words",
  },
  "sandboxGroupPages.copyPath": {
    message: "Pfad kopieren",
    description: "Copy button in a file transfer's code block, Render's words",
  },
  "sandboxGroupPages.eventExitCode": {
    message: "Exit-Code",
    description:
      "Execution event card row label: the command's exit code, Render's words",
  },
  "sandboxGroupPages.eventExecutionId": {
    message: "Ausführungs-ID",
    description:
      "Execution event card row label: the execution's id, Render's words",
  },
  "sandboxGroupPages.copyExecutionId": {
    message: "Ausführungs-ID kopieren",
    description: "Copy button beside an execution's id, Render's words",
  },
  "sandboxGroupPages.showMore": {
    message: "Mehr anzeigen",
    description: "Code block: show a long command whole, Render's words",
  },
  "sandboxGroupPages.showLess": {
    message: "Weniger anzeigen",
    description: "Code block: cut a long command back, Render's words",
  },
  "sandboxGroupPages.logsEmptyTitle": {
    message: "Keine Logs vorhanden",
    description: "Sandbox Logs tab: empty-state title, Render's",
  },
  "sandboxGroupPages.logsEmptyBody": {
    message: "Im ausgewählten Zeitraum wurden keine Logs gefunden.",
    description:
      "Sandbox Logs tab: empty-state body for a range that has ended, Render's",
  },
  "sandboxGroupPages.logsLoading": {
    message: "Logs werden geladen…",
    description: "Sandbox Logs tab: loading status",
  },
  "sandboxGroupPages.logsRangeLabel": {
    message: "Zeitraum",
    description: "Sandbox Logs tab: accessible label of the time range picker",
  },
  "sandboxGroupPages.tabVersions": {
    message: "Versionen",
    description: "Image drawer tab",
  },
  "sandboxGroupPages.sandboxGoneTitle": {
    message: "Sandbox nicht gefunden",
    description: "A sandbox that does not exist here",
  },
  "sandboxGroupPages.sandboxGoneDescription": {
    message: "{id} ist keine Sandbox, die du in dieser Gruppe sehen kannst.",
    description: "A sandbox that does not exist here",
  },
  "sandboxGroupPages.loadingEvents": {
    message: "Ereignisse werden geladen",
    description: "Events tab loading",
  },
  "sandboxGroupPages.loadEventsError": {
    message:
      "Ereignisse konnten nicht geladen werden. Versuche es gleich noch einmal.",
    description: "Events tab error",
  },
  "sandboxGroupPages.noEvents": {
    message: "Noch keine Ereignisse.",
    description: "Events tab empty",
  },
  "sandboxGroupPages.loadEarlierEvents": {
    message: "Frühere Ereignisse laden",
    description: "Button: the next page of events",
  },
  "sandboxGroupPages.loadingEarlierEvents": {
    message: "Frühere Ereignisse werden geladen",
    description: "Loading the next page of events",
  },
  "sandboxGroupPages.eventCreated": {
    message: "Erstellt",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventReady": {
    message: "Bereit",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventSuspending": {
    message: "Wird pausiert",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventSuspended": {
    message: "Pausiert",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventResuming": {
    message: "Wird fortgesetzt",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventTerminated": {
    message: "Beendet",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventErrored": {
    message: "Fehler",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventFileTransfer": {
    message: "Dateiübertragung ({operation})",
    description: "An execution event that moved a file",
  },
  "sandboxGroupPages.eventSource": {
    message: "Quelle",
    description: "Creation source in a sandbox lifecycle event",
  },
  "sandboxGroupPages.eventApiKey": {
    message: "API-Schlüssel",
    description: "API key identifier in a sandbox lifecycle event",
  },
  "sandboxGroupPages.eventSnapshotId": {
    message: "Snapshot-ID",
    description: "Snapshot identifier in the sandbox Events drawer",
  },
  "sandboxGroupPages.eventResumed": {
    message: "Fortgesetzt",
    description: "Lifecycle event: a resumed sandbox is running",
  },
  "sandboxGroupPages.eventRan": {
    message: "Ausgeführt",
    description: "Event label followed by the command it ran",
  },
  "sandboxGroupPages.eventSnapshot": {
    message: "Snapshot",
    description: "A snapshot event",
  },
  "sandboxGroupPages.viewSnapshot": {
    message: "Snapshot ansehen",
    description: "Link to a snapshot's drawer",
  },
  "sandboxGroupPages.sourceSdk": {
    message: "SDK",
    description: "Source: an SDK",
  },
  "sandboxGroupPages.sourceCli": {
    message: "CLI",
    description: "Source: the CLI",
  },
  "sandboxGroupPages.sourceApi": {
    message: "API",
    description: "Source: the API",
  },
  "sandboxGroupPages.sourceDashboard": {
    message: "Dashboard",
    description: "Source: the dashboard",
  },
  "sandboxGroupPages.triggerIdleTimeout": {
    message: "Leerlauf-Timeout",
    description: "Trigger: the idle timeout",
  },
  "sandboxGroupPages.triggerSystem": {
    message: "bex",
    description: "Trigger: the platform itself",
  },
  "sandboxGroupPages.triggerConnection": {
    message: "Neuer Befehl oder neue Dateiübertragung",
    description:
      "Trigger: a resume a command, a file transfer or a URL request started",
  },
  "sandboxGroupPages.triggerManual": {
    message: "Manuell",
    description: "Trigger: a transition a caller asked for",
  },
  "sandboxGroupPages.triggerGroupSuspended": {
    message: "Sandbox-Gruppe pausiert",
    description: "Trigger and suspend line: the sandbox's group was suspended",
  },
  "sandboxGroupPages.triggerWorkspaceSuspended": {
    message: "Workspace pausiert",
    description: "Trigger and suspend line: the workspace was suspended",
  },
  "sandboxGroupPages.sourceSsh": {
    message: "SSH",
    description: "Source: an SSH session",
  },
  "sandboxGroupPages.eventBy": {
    message: "Von",
    description:
      "Lifecycle event row: who made the transition, or the surface it came through",
  },
  "sandboxGroupPages.eventVia": {
    message: "über {source}",
    description:
      "After a person in a lifecycle event: the surface the request came through, e.g. via CLI",
  },
  "sandboxGroupPages.suspendCauseIdleTimeout": {
    message: "Konfiguriertes Leerlauf-Timeout erreicht ({timeout})",
    description: "Why a sandbox is suspended: its idle timeout, e.g. 5m",
  },
  "sandboxGroupPages.suspendCauseIdleTimeoutBare": {
    message: "Konfiguriertes Leerlauf-Timeout erreicht",
    description:
      "Why a sandbox is suspended: its idle timeout, with no value to show",
  },
  "sandboxGroupPages.suspendCauseSystem": {
    message: "Von bex pausiert",
    description: "Why a sandbox is suspended: the platform suspended it",
  },
  "sandboxGroupPages.suspendCauseWhoVia": {
    message: "{who} über {source}",
    description:
      "Why a sandbox is suspended: a person asked through a surface, e.g. ada@example.com via CLI",
  },
  "sandboxGroupPages.suspendCauseRequestedBy": {
    message: "Angefordert von {who}",
    description:
      "Why a sandbox is suspended: a person asked, through no known surface",
  },
  "sandboxGroupPages.suspendCauseRequestedVia": {
    message: "Angefordert über {source}",
    description:
      "Why a sandbox is suspended: a request through a surface, by no one shown",
  },
  "sandboxGroupPages.suspendCauseUnavailable": {
    message: "Details nicht verfügbar",
    description:
      "A suspended sandbox's status tooltip when its events could not be read",
  },
  "sandboxGroupPages.suspendCauseNone": {
    message: "Keine Ursache erfasst",
    description: "A suspended sandbox's status tooltip when no event says why",
  },
  "sandboxGroupPages.loading": {
    message: "Wird geladen",
    description: "Loading text",
  },
  "sandboxGroupPages.loadSnapshotsError": {
    message: "Snapshots konnten nicht geladen werden",
    description: "Snapshots failed to load",
  },
  "sandboxGroupPages.noSnapshotsRunning": {
    message:
      "Noch keine Snapshots dieser Sandbox. Erstelle einen mit der CLI oder einem SDK.",
    description: "Snapshots tab of a running sandbox",
  },
  "sandboxGroupPages.noSnapshotsEnded": {
    message: "Von dieser Sandbox wurden keine Snapshots erstellt.",
    description: "Snapshots tab of an ended sandbox",
  },
  "sandboxGroupPages.detailSandboxId": {
    message: "Sandbox-ID",
    description: "Detail label",
  },
  "sandboxGroupPages.detailGroup": {
    message: "Gruppe",
    description: "Detail label",
  },
  "sandboxGroupPages.detailPlan": {
    message: "Tarif",
    description: "Detail label",
  },
  "sandboxGroupPages.planSize": {
    message: "{plan} ({cpus} CPU-Kerne, {memory} GB RAM)",
    description: "A plan with its size",
  },
  "sandboxGroupPages.detailCreated": {
    message: "Erstellt",
    description: "Detail label",
  },
  "sandboxGroupPages.detailEnded": {
    message: "Beendet",
    description: "Detail label",
  },
  "sandboxGroupPages.detailCost": {
    message: "Kosten",
    description:
      "Detail label: what the bill charges the sandbox so far, in USD (Render's drawer's Cost)",
  },
  "sandboxGroupPages.detailDuration": {
    message: "Dauer",
    description: "Detail label",
  },
  "sandboxGroupPages.detailTimeout": {
    message: "Timeout",
    description: "Detail label",
  },
  "sandboxGroupPages.detailIdleTimeout": {
    message: "Leerlauf-Timeout",
    description: "Detail label",
  },
  "sandboxGroupPages.off": {
    message: "Aus",
    description: "A timeout that is off",
  },
  "sandboxGroupPages.detailNetwork": {
    message: "Netzwerk",
    description: "Detail label",
  },
  "sandboxGroupPages.networkAllowAll": {
    message: "Alles zulassen",
    description: "Network policy",
  },
  "sandboxGroupPages.networkDenyAll": {
    message: "Alles blockieren",
    description: "Network policy",
  },
  "sandboxGroupPages.networkAllowList": {
    message: "Zulassungsliste",
    description: "Network policy",
  },
  "sandboxGroupPages.detailSource": {
    message: "Gestartet aus",
    description: "Detail label",
  },
  "sandboxGroupPages.goToSnapshot": {
    message: "Zum Snapshot",
    description: "Link to the snapshot a sandbox started from",
  },
  "sandboxGroupPages.goToImage": {
    message: "Zum Image",
    description: "Link to the image a sandbox started from",
  },
  "sandboxGroupPages.detailTrigger": {
    message: "Auslöser",
    description: "Detail label: what started the sandbox",
  },
  "sandboxGroupPages.detailUser": {
    message: "Benutzer",
    description: "Detail label: who started the sandbox",
  },
  "sandboxGroupPages.detailError": {
    message: "Fehler",
    description: "Detail label",
  },
  "sandboxGroupPages.errorUnknown": {
    message:
      "bex konnte nicht feststellen, warum bei dieser Sandbox ein Fehler aufgetreten ist. Versuche es erneut oder {support} und nenne die Sandbox-ID.",
    description: "An errored sandbox with no known reason",
  },
  "sandboxGroupPages.snapshotCapturing": {
    message: "Wird erstellt",
    description: "Snapshot status",
  },
  "sandboxGroupPages.snapshotAvailable": {
    message: "Verfügbar",
    description: "Snapshot status",
  },
  "sandboxGroupPages.snapshotFailed": {
    message: "Fehlgeschlagen",
    description: "Snapshot status",
  },
  "sandboxGroupPages.snapshotFailureInternal": {
    message: "Ein interner Fehler hat die Erstellung abgebrochen.",
    description: "Snapshot failure",
  },
  "sandboxGroupPages.snapshotFailureTimeout": {
    message: "Bei dieser Erstellung ist eine Zeitüberschreitung aufgetreten.",
    description: "Snapshot failure",
  },
  "sandboxGroupPages.snapshotFailureSourceTerminated": {
    message:
      "Die Quell-Sandbox wurde beendet, bevor die Erstellung abgeschlossen war.",
    description: "Snapshot failure",
  },
  "sandboxGroupPages.snapshotFailureSourceErrored": {
    message:
      "Bei der Quell-Sandbox ist ein Fehler aufgetreten, bevor die Erstellung abgeschlossen war.",
    description: "Snapshot failure",
  },
  "sandboxGroupPages.snapshotFailedHelp": {
    message:
      "Erstelle einen neuen Snapshot, um es erneut zu versuchen. Neue Sandboxes können nicht aus diesem starten.",
    description: "After a snapshot failure",
  },
  "sandboxGroupPages.noMatchingSnapshots": {
    message: "Keine passenden Snapshots",
    description: "Empty state with filters",
  },
  "sandboxGroupPages.firstSnapshotTitle": {
    message: "Erstelle deinen ersten Snapshot",
    description: "Empty state title of the Snapshots page",
  },
  "sandboxGroupPages.firstSnapshotDescription": {
    message:
      "Erstelle einen Snapshot, um die Dateien einer Sandbox zu sichern. Starte neue Sandboxes vom selben Stand, ohne alles neu einzurichten.",
    description: "Empty state body of the Snapshots page",
  },
  "sandboxGroupPages.firstSnapshotNeedsRunning": {
    message:
      "Du brauchst eine laufende Sandbox, um einen Snapshot zu erstellen.",
    description: "Empty state note",
  },
  "sandboxGroupPages.starterSnapshotSandbox": {
    message: "Snapshot einer laufenden Sandbox erstellen",
    description: "Starter step",
  },
  "sandboxGroupPages.starterStartFromSnapshot": {
    message: "Sandboxes aus dem Snapshot erstellen",
    description: "Starter step",
  },
  "sandboxGroupPages.starterSnapshotCode": {
    message: "Code einrichten",
    description: "Starter step",
  },
  "sandboxGroupPages.colSnapshot": {
    message: "Snapshot",
    description: "Column",
  },
  "sandboxGroupPages.colSourceSandbox": {
    message: "Quell-Sandbox",
    description: "Column and detail label",
  },
  "sandboxGroupPages.colSize": {
    message: "Größe",
    description: "Column and detail label",
  },
  "sandboxGroupPages.colCaptured": {
    message: "Erfasst",
    description: "Column and detail label",
  },
  "sandboxGroupPages.colExpires": {
    message: "Läuft ab",
    description: "Column and detail label",
  },
  "sandboxGroupPages.never": {
    message: "Nie",
    description: "A snapshot that never expires",
  },
  "sandboxGroupPages.snapshotGoneTitle": {
    message: "Snapshot nicht gefunden",
    description: "A snapshot that does not exist here",
  },
  "sandboxGroupPages.snapshotGoneDescription": {
    message:
      "{id} ist kein Snapshot, den du in diesem Workspace sehen kannst. Er wurde möglicherweise gelöscht oder ist abgelaufen.",
    description: "A snapshot that does not exist here",
  },
  "sandboxGroupPages.detailType": {
    message: "Typ",
    description: "Detail label: snapshot kind",
  },
  "sandboxGroupPages.kindFilesystem": {
    message: "Dateisystem",
    description: "Snapshot kind",
  },
  "sandboxGroupPages.kindRuntime": {
    message: "Runtime",
    description: "Snapshot kind",
  },
  "sandboxGroupPages.detailResourceConstraint": {
    message: "Ressourcenbeschränkung",
    description: "Detail label: the plan a snapshot needs",
  },
  "sandboxGroupPages.detailLifecycle": {
    message: "Lebenszyklus",
    description: "Detail label",
  },
  "sandboxGroupPages.lifecycleKept": {
    message: "Bleibt bis zur Löschung erhalten",
    description: "A snapshot with no time to live",
  },
  "sandboxGroupPages.lifecycleAfterUse": {
    message: "Läuft {days} Tage nach der letzten Nutzung ab",
    description: "A snapshot's time to live",
  },
  "sandboxGroupPages.noSandboxesFromSnapshot": {
    message: "Aus diesem Snapshot wurden noch keine Sandboxes gestartet.",
    description: "Snapshot drawer's sandboxes",
  },
  "sandboxGroupPages.restoreTitle": {
    message: "Sandbox aus diesem Snapshot starten",
    description: "Snapshot drawer starter code",
  },
  "sandboxGroupPages.deleteSnapshot": {
    message: "Snapshot löschen",
    description: "Button",
  },
  "sandboxGroupPages.deleteSnapshotTitle": {
    message: "Snapshot löschen?",
    description: "Confirmation title",
  },
  "sandboxGroupPages.deleteSnapshotDescription": {
    message:
      "Dadurch wird {name} dauerhaft gelöscht. Neue Sandboxes können nicht mehr daraus starten. Bereits daraus gestartete Sandboxes laufen weiter.",
    description: "Confirmation body",
  },
  "sandboxGroupPages.deleteSnapshotError": {
    message: "Der Snapshot konnte nicht gelöscht werden. Versuche es erneut.",
    description: "Toast",
  },
  "sandboxGroupPages.snapshotDeleted": {
    message: "Snapshot {name} gelöscht",
    description: "Toast",
  },
  "sandboxGroupPages.imageQueued": {
    message: "In Warteschlange",
    description: "Image status",
  },
  "sandboxGroupPages.imageImporting": {
    message: "Wird importiert",
    description: "Image status",
  },
  "sandboxGroupPages.imageAvailable": {
    message: "Verfügbar",
    description: "Image status",
  },
  "sandboxGroupPages.imageUnavailable": {
    message: "Nicht verfügbar",
    description: "Image status: no version can start a sandbox",
  },
  "sandboxGroupPages.imageFailed": {
    message: "Fehlgeschlagen",
    description: "Image version status",
  },
  "sandboxGroupPages.imageLatest": {
    message: "Neueste",
    description: "The newest available version of an image",
  },
  "sandboxGroupPages.imageImportingHelp": {
    message:
      "Bis diese Version fertig ist, starten Sandboxes aus der neuesten verfügbaren Version.",
    description: "A version still importing",
  },
  "sandboxGroupPages.imageFailureTimeout": {
    message: "Der Import hat zu lange gedauert.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureRetries": {
    message: "Der Import ist nach mehreren Versuchen fehlgeschlagen.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureCredentials": {
    message:
      "bex konnte das Image nicht abrufen. Prüfe die Registry-Zugangsdaten.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureNotFound": {
    message: "bex konnte das Image nicht finden. Prüfe Image-Name und Tag.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailurePull": {
    message: "bex konnte das Image nicht abrufen.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailurePlatform": {
    message:
      "Das Image ist für {platform}. Sandboxes unterstützen nur linux/amd64.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureMissing": {
    message:
      "Dem Image fehlt {what}, was Sandboxes zum Starten brauchen. Verwende ein Image mit einer Shell, etwa eine slim- oder Alpine-Variante.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureConvert": {
    message:
      "bex konnte das Image nicht konvertieren. Versuche, es erneut zu importieren.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureLayers": {
    message: "bex konnte die Layer des Images nicht lesen.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureStart": {
    message: "Der Import konnte nicht gestartet werden.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureStopped": {
    message: "Der Import wurde vor dem Abschluss gestoppt.",
    description: "Image failure",
  },
  "sandboxGroupPages.loadImagesError": {
    message: "Images konnten nicht geladen werden",
    description: "Images failed to load",
  },
  "sandboxGroupPages.noMatchingImages": {
    message: "Keine passenden Images",
    description: "Empty state with a search",
  },
  "sandboxGroupPages.firstImageTitle": {
    message: "Importiere dein erstes Image",
    description: "Empty state title of the Custom images page",
  },
  "sandboxGroupPages.firstImageDescription": {
    message:
      "Importiere ein Image aus einer Registry, damit Sandboxes daraus starten können. Importiere es mit der CLI oder dem SDK und starte dann Sandboxes daraus.",
    description: "Empty state body of the Custom images page",
  },
  "sandboxGroupPages.starterImportImage": {
    message: "Image importieren (linux/amd64)",
    description: "Starter step",
  },
  "sandboxGroupPages.starterStartFromImage": {
    message: "Sandboxes aus dem Image erstellen",
    description: "Starter step",
  },
  "sandboxGroupPages.starterImportCode": {
    message: "Images importieren",
    description: "Starter step",
  },
  "sandboxGroupPages.colImage": { message: "Image", description: "Column" },
  "sandboxGroupPages.colSourceImage": {
    message: "Quelle",
    description: "Column: the registry image",
  },
  "sandboxGroupPages.colLatestAvailable": {
    message: "Neueste verfügbare",
    description: "Column: the newest available version's digest",
  },
  "sandboxGroupPages.colUpdated": {
    message: "Aktualisiert",
    description: "Column: the newest import",
  },
  "sandboxGroupPages.imageGoneTitle": {
    message: "Image nicht gefunden",
    description: "An image name with no versions",
  },
  "sandboxGroupPages.imageGoneDescription": {
    message: "Diese Gruppe hat kein Image namens {name}.",
    description: "An image name with no versions",
  },
  "sandboxGroupPages.detailLatestAvailable": {
    message: "Neueste verfügbare Version",
    description: "Detail label",
  },
  "sandboxGroupPages.detailImageSource": {
    message: "Quelle",
    description: "Detail label: the registry",
  },
  "sandboxGroupPages.detailImage": {
    message: "Image",
    description: "Detail label",
  },
  "sandboxGroupPages.detailDigest": {
    message: "Digest",
    description: "Detail label",
  },
  "sandboxGroupPages.detailVersionId": {
    message: "Versions-ID",
    description: "Detail label",
  },
  "sandboxGroupPages.noSandboxesFromImage": {
    message: "Aus diesem Image wurden noch keine Sandboxes gestartet.",
    description: "Image drawer's sandboxes",
  },
  "sandboxGroupPages.general": {
    message: "Allgemein",
    description: "Settings section",
  },
  "sandboxGroupPages.makeDefault": {
    message: "Als Standard festlegen",
    description: "Button: make this the workspace's default group",
  },
  "sandboxGroupPages.madeDefault": {
    message: "{name} ist jetzt die Standard-Sandbox-Gruppe",
    description: "Toast",
  },
  "sandboxGroupPages.nameHelp": {
    message: "Ein eindeutiger Name für deine Sandbox-Gruppe.",
    description:
      "Help under the Name row on a sandbox group's Settings page (Render's words)",
  },
  "sandboxGroupPages.namePlaceholder": {
    message: "example-agent-sandboxes",
    description:
      "Placeholder of the emptied Name field on a sandbox group's Settings page (Render's example)",
  },
  "sandboxGroupPages.nameEdit": {
    message: "Namen bearbeiten",
    description: "Accessible name of the Name row's edit (pencil) button",
  },
  "sandboxGroupPages.nameRequired": {
    message: "Erforderlich",
    description: "Error under the Name field when it is empty",
  },
  "sandboxGroupPages.nameSaved": {
    message: "Name gespeichert",
    description: "Toast after a sandbox group was renamed",
  },
  "sandboxGroupPages.limitHelp": {
    message:
      "Die maximale Anzahl an Sandboxes, die in dieser Gruppe gleichzeitig laufen können.",
    description:
      "Help under the read-only Concurrency limit row on a sandbox group's Settings page (Render's words)",
  },
  "sandboxGroupPages.customImages": {
    message: "Benutzerdefinierte Images",
    description:
      "What a group delete removes: its imported images, in Render's longer words for them there",
  },
  "sandboxGroupPages.brokeredCredentials": {
    message: "Vermittelte Zugangsdaten",
    description: "What a group delete removes",
  },
  "sandboxGroupPages.deleteRow": {
    message: "{label}: {n}",
    description:
      "One row of the delete confirmation's list: what goes with the group and how many",
  },
  "sandboxGroupPages.deleteCountActiveSuspended": {
    message: "{active} aktiv, {suspended} angehalten",
    description:
      "Count of a group's sandboxes in the delete confirmation, with suspended ones (Render's words)",
  },
  "sandboxGroupPages.deleteCountActive": {
    message: "{active} aktiv",
    description:
      "Count of a group's sandboxes in the delete confirmation, none suspended (Render's words)",
  },
  "sandboxGroupPages.deleteCountAvailable": {
    message: "{n} verfügbar",
    description:
      "Count of a group's available snapshots in the delete confirmation (Render's words)",
  },
  "sandboxGroupPages.deleteCountImages": {
    message: "{n} Image(s)",
    description:
      "Count of a group's custom images in the delete confirmation (Render's words)",
  },
  "sandboxGroupPages.deleteCountCredentials": {
    message: "{n} Zugangsdaten",
    description:
      "Count of a group's brokered credentials in the delete confirmation (Render's words)",
  },
  "sandboxGroupPages.deleteGroup": {
    message: "Sandbox-Gruppe löschen",
    description: "Button and section",
  },
  "sandboxGroupPages.deleteGroupHelp": {
    message:
      "Lösche diese Gruppe mit ihren Sandboxes, Snapshots, Images und Zugangsdaten.",
    description: "Delete section help",
  },
  "sandboxGroupPages.deleteGroupDefault": {
    message:
      "Die Standardgruppe des Workspace kann nicht gelöscht werden. Lege zuerst eine andere Gruppe als Standard fest.",
    description: "Delete section help for the default group",
  },
  "sandboxGroupPages.deleteGroupTitle": {
    message: "Sandbox-Gruppe löschen?",
    description: "Confirmation title",
  },
  "sandboxGroupPages.deleteGroupDescription": {
    message:
      "Diese Sandbox-Gruppe, {name}, wird dauerhaft gelöscht, zusammen mit ihrem Laufverlauf, ihren Logs und Einstellungen:",
    description: "Confirmation body",
  },
  "sandboxGroupPages.deleteGroupStops": {
    message:
      "Alles, was diese Gruppe über SDK, CLI oder API nutzt, funktioniert dann nicht mehr.",
    description: "Confirmation body",
  },
  "sandboxGroupPages.groupDeleted": {
    message: "Sandbox-Gruppe {name} gelöscht",
    description: "Toast",
  },
  "sandboxGroupPages.linkLoadError": {
    message:
      "Der Link konnte nicht geöffnet werden. Versuche es gleich noch einmal.",
    description: "A link by id failed to resolve",
  },
  "sandboxGroupPages.backToGroups": {
    message: "Zu den Sandbox-Gruppen",
    description: "Button",
  },
  "sandboxGroupPages.imageActions": {
    message: "Image-Aktionen",
    description: "Menu of an image's drawer, Render's words (w22/066)",
  },
  "sandboxGroupPages.versionActions": {
    message: "Versions-Aktionen",
    description: "Menu of an image version's drawer, Render's words (w22/066)",
  },
  "sandboxGroupPages.createFromLatestVersion": {
    message: "Sandbox aus der neuesten Version erstellen",
    description:
      "Image menu item: open the starter code to start a sandbox from the newest available version, Render's words",
  },
  "sandboxGroupPages.createFromThisVersion": {
    message: "Sandbox aus dieser Version erstellen",
    description:
      "Version menu item: open the starter code to start a sandbox from this version, Render's words",
  },
  "sandboxGroupPages.createFromVersionTitle": {
    message: "Sandboxes aus dieser Version erstellen",
    description:
      "Dialog title: starter code for a sandbox from one image version, Render's words",
  },
  "sandboxGroupPages.createFromImageTitle": {
    message: "Sandboxes aus diesem Image erstellen",
    description:
      "Dialog title: starter code for a sandbox from an image by name, Render's words",
  },
  "sandboxGroupPages.starterCreateFromVersion": {
    message: "Eine Sandbox aus dieser Version erstellen",
    description:
      "Starter step: the CLI command that starts a sandbox from this version",
  },
  "sandboxGroupPages.starterCreateFromImage": {
    message: "Eine Sandbox aus diesem Image erstellen",
    description:
      "Starter step: the CLI command that starts a sandbox from this image",
  },
  "sandboxGroupPages.starterSetUpCode": {
    message: "Code einrichten",
    description: "Starter step: the SDK starter file, Render's words",
  },
  "sandboxGroupPages.starterFromVersionCode": {
    message: "Hier ist Startcode, der eine Sandbox aus dieser Version startet.",
    description:
      "Starter step body: the SDK file starts a sandbox from this version",
  },
  "sandboxGroupPages.starterFromImageCode": {
    message: "Hier ist Startcode, der eine Sandbox aus diesem Image startet.",
    description:
      "Starter step body: the SDK file starts a sandbox from this image",
  },
  "sandboxGroupPages.backToImage": {
    message: "Zurück zu {name}",
    description:
      "Accessible name of the version view's back link to its image, Render's words",
  },
  "sandboxGroupPages.copyDigest": {
    message: "Digest kopieren",
    description: "Copy button: an image version's digest, Render's words",
  },
  "sandboxGroupPages.detailStarted": {
    message: "Gestartet",
    description:
      "Detail label: when an image version's import started, Render's words",
  },
  "sandboxGroupPages.detailFinished": {
    message: "Abgeschlossen",
    description:
      "Detail label: when an image version's import finished, Render's words",
  },
  "sandboxGroupPages.imageVersionInternalError": {
    message: "Ein interner Fehler hat diesen Import gestoppt.",
    description:
      "Failed version banner: a reason bex has no words for, shown beneath, Render's words",
  },
  "sandboxGroupPages.imageVersionFailed": {
    message: "Dieser Import ist fehlgeschlagen.",
    description: "Failed version banner with no reason, Render's words",
  },
};

export default de;

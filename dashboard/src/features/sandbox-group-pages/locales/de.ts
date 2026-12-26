const de: Record<string, string> = {
  "sandboxGroupPages.navSandboxes": "Sandboxes",
  "sandboxGroupPages.navSnapshots": "Snapshots",
  "sandboxGroupPages.navImages": "Images",
  "sandboxGroupPages.navSettings": "Einstellungen",
  "sandboxGroupPages.navCredentials": "Zugangsdaten",
  "sandboxGroupPages.credentialsTitle": "Zugangsdaten-Brokering",
  "sandboxGroupPages.statusCreating": "Wird erstellt",
  "sandboxGroupPages.statusRunning": "Läuft",
  "sandboxGroupPages.statusResuming": "Wird fortgesetzt",
  "sandboxGroupPages.statusSuspending": "Wird pausiert",
  "sandboxGroupPages.statusSuspended": "Pausiert",
  "sandboxGroupPages.statusErrored": "Fehlerhaft",
  "sandboxGroupPages.statusTerminated": "Beendet",
  "sandboxGroupPages.rangeLabel": "Zeitraum",
  "sandboxGroupPages.rangeHour": "Letzte Stunde",
  "sandboxGroupPages.rangeDay": "Letzte 24 Stunden",
  "sandboxGroupPages.rangeWeek": "Letzte 7 Tage",
  "sandboxGroupPages.rangeMonth": "Letzte 30 Tage",
  "sandboxGroupPages.rangeAll": "Gesamter Zeitraum",
  "sandboxGroupPages.searchSandboxes":
    "Nach Name, Sandbox-ID oder Status suchen",
  "sandboxGroupPages.searchSnapshots": "Snapshots durchsuchen",
  "sandboxGroupPages.searchImages": "Images durchsuchen",
  "sandboxGroupPages.pauseLive": "Live-Updates pausieren",
  "sandboxGroupPages.resumeLive": "Live-Updates fortsetzen",
  "sandboxGroupPages.showHideColumns": "Spalten ein- oder ausblenden",
  "sandboxGroupPages.summaryTotal": "Gesamt",
  "sandboxGroupPages.summaryErrored": "Fehlerhaft",
  "sandboxGroupPages.summaryErroredTip":
    "Anteil der Sandboxes im Zeitraum, die mit einem Fehler endeten.",
  "sandboxGroupPages.summaryRunning": "Laufend",
  "sandboxGroupPages.summaryRunningTip":
    "Sandboxes, die gerade erstellt werden, laufen, fortgesetzt oder pausiert werden, unabhängig vom Zeitraum. Sie zählen zum Parallelitätslimit.",
  "sandboxGroupPages.loadRunsError":
    "Sandbox-Läufe konnten nicht geladen werden",
  "sandboxGroupPages.runsChartLabel":
    "Beendete Sandbox-Läufe: {succeeded} erfolgreich, {errored} fehlerhaft",
  "sandboxGroupPages.runsSucceeded": "Erfolgreich",
  "sandboxGroupPages.runsErrored": "Fehlerhaft",
  "sandboxGroupPages.selectedCount_one": "{count} Sandbox ausgewählt",
  "sandboxGroupPages.selectedCount_other": "{count} Sandboxes ausgewählt",
  "sandboxGroupPages.suspendSelected": "Pausieren",
  "sandboxGroupPages.suspendTitle_one": "{count} Sandbox pausieren",
  "sandboxGroupPages.suspendTitle_other": "{count} Sandboxes pausieren",
  "sandboxGroupPages.suspendDescriptionNamed":
    "{name} pausieren? Laufende Befehle und Shells werden getrennt. Die Dateien jeder Sandbox bleiben erhalten, ihre laufenden Befehle enden; die nächste Verbindung setzt sie fort.",
  "sandboxGroupPages.suspendDescription_one":
    "{count} Sandbox pausieren? Laufende Befehle und Shells werden getrennt. Die Dateien jeder Sandbox bleiben erhalten, ihre laufenden Befehle enden; die nächste Verbindung setzt sie fort.",
  "sandboxGroupPages.suspendDescription_other":
    "{count} Sandboxes pausieren? Laufende Befehle und Shells werden getrennt. Die Dateien jeder Sandbox bleiben erhalten, ihre laufenden Befehle enden; die nächste Verbindung setzt sie fort.",
  "sandboxGroupPages.suspendRequested_one":
    "Pausieren für {count} Sandbox angefordert.",
  "sandboxGroupPages.suspendRequested_other":
    "Pausieren für {count} Sandboxes angefordert.",
  "sandboxGroupPages.suspendFailed_one":
    "{count} Sandbox konnte nicht pausiert werden. {reason}",
  "sandboxGroupPages.suspendFailed_other":
    "{count} Sandboxes konnten nicht pausiert werden. {reason}",
  "sandboxGroupPages.suspendErrorFallback":
    "Die Sandbox konnte nicht pausiert werden. Versuche es gleich noch einmal.",
  "sandboxGroupPages.sandboxNameWithId": "{name} ({id})",
  "sandboxGroupPages.terminateSelected": "Beenden",
  "sandboxGroupPages.terminateTitle_one": "{count} Sandbox beenden?",
  "sandboxGroupPages.terminateTitle_other": "{count} Sandboxes beenden?",
  "sandboxGroupPages.terminateDescription_one":
    "{count} Sandbox wird gestoppt, und alles darin, was nicht in einem Snapshot gesichert ist, geht verloren.",
  "sandboxGroupPages.terminateDescription_other":
    "Die {count} Sandboxes werden gestoppt, und alles darin, was nicht in einem Snapshot gesichert ist, geht verloren.",
  "sandboxGroupPages.terminateConfirm": "Beenden",
  "sandboxGroupPages.terminateFailed_one":
    "{count} Sandbox konnte nicht beendet werden. Bitte versuche es erneut.",
  "sandboxGroupPages.terminateFailed_other":
    "{count} Sandboxes konnten nicht beendet werden. Bitte versuche es erneut.",
  "sandboxGroupPages.terminateStarted_one": "{count} Sandbox wird beendet",
  "sandboxGroupPages.terminateStarted_other":
    "{count} Sandboxes werden beendet",
  "sandboxGroupPages.suspendSandbox": "Sandbox pausieren",
  "sandboxGroupPages.terminateSandbox": "Sandbox beenden",
  "sandboxGroupPages.sandboxActions": "Sandbox-Aktionen",
  "sandboxGroupPages.loadSandboxError":
    "Die Sandbox konnte nicht geladen werden",
  "sandboxGroupPages.loadSandboxesError":
    "Sandboxes konnten nicht geladen werden",
  "sandboxGroupPages.noMatchingSandboxes": "Keine passenden Sandboxes",
  "sandboxGroupPages.noMatchingSandboxesHelp":
    "Versuche eine andere Suche oder erweitere den Zeitraum.",
  "sandboxGroupPages.clearFilters": "Filter zurücksetzen",
  "sandboxGroupPages.firstSandboxTitle": "Erstelle deine erste Sandbox",
  "sandboxGroupPages.firstSandboxDescription":
    "Starte eine Sandbox über die CLI oder richte deinen Code so ein, dass er Sandboxes programmatisch mit den SDKs für TypeScript und Python erstellt.",
  "sandboxGroupPages.starterCli": "CLI",
  "sandboxGroupPages.starterSdk": "SDK",
  "sandboxGroupPages.starterInstallCli":
    "Neueste CLI installieren oder aktualisieren",
  "sandboxGroupPages.starterHomebrew": "Homebrew",
  "sandboxGroupPages.starterDirect": "Direkter Download",
  "sandboxGroupPages.starterLogin": "Anmelden und diesen Workspace verwenden",
  "sandboxGroupPages.starterCreateSandbox":
    "Sandbox mit den Standardeinstellungen erstellen",
  "sandboxGroupPages.starterApiKey": "API-Schlüssel festlegen",
  "sandboxGroupPages.starterApiKeyHelp":
    "Führe dies im Terminal aus, in dem du deinen Code ausführst. Das SDK liest deinen Schlüssel aus der Umgebungsvariable RENDER_API_KEY. Ersetze den Platzhalter durch einen bex-API-Schlüssel.",
  "sandboxGroupPages.starterInstallSdk":
    "Projekt einrichten und SDK installieren",
  "sandboxGroupPages.starterPythonNeeds":
    "Erfordert Python 3.10 oder neuer. -U aktualisiert ein älteres SDK; 1.4.0 und älter unterstützen keine Sandboxes.",
  "sandboxGroupPages.starterNodeNeeds":
    "Erfordert Node.js 18 oder neuer. @latest aktualisiert auch ein bereits installiertes älteres SDK.",
  "sandboxGroupPages.starterFirstSandboxFile": "Erste Sandbox initialisieren",
  "sandboxGroupPages.starterRun": "Code lokal ausführen",
  "sandboxGroupPages.starterTypeScript": "TypeScript",
  "sandboxGroupPages.starterPython": "Python",
  "sandboxGroupPages.colSandbox": "Sandbox",
  "sandboxGroupPages.colStatus": "Status",
  "sandboxGroupPages.colCreated": "Erstellt",
  "sandboxGroupPages.colDuration": "Dauer",
  "sandboxGroupPages.colPlan": "Tarif",
  "sandboxGroupPages.colSource": "Gestartet aus",
  "sandboxGroupPages.colActions": "Aktionen",
  "sandboxGroupPages.selectAll": "Alle Sandboxes auf dieser Seite auswählen",
  "sandboxGroupPages.selectSandbox": "{name} auswählen",
  "sandboxGroupPages.baseImage": "Basis-Image",
  "sandboxGroupPages.importedImage": "Importiertes Image",
  "sandboxGroupPages.previousPage": "Zurück",
  "sandboxGroupPages.nextPage": "Weiter",
  "sandboxGroupPages.switchedToRunning":
    "Deine ausgewählte Sandbox wurde gestoppt. Es wurde zu einer laufenden gewechselt.",
  "sandboxGroupPages.copied": "Kopiert",
  "sandboxGroupPages.copyError": "Kopieren fehlgeschlagen",
  "sandboxGroupPages.copySandboxId": "Sandbox-ID kopieren",
  "sandboxGroupPages.copySnapshotId": "Snapshot-ID kopieren",
  "sandboxGroupPages.tabEvents": "Ereignisse",
  "sandboxGroupPages.tabDetails": "Details",
  "sandboxGroupPages.tabLogs": "Logs",
  "sandboxGroupPages.tabShell": "Shell",
  "sandboxGroupPages.shellConnecting": "Verbindung wird hergestellt…",
  "sandboxGroupPages.shellConnected": "Verbunden",
  "sandboxGroupPages.shellExited": "Die Shell wurde beendet.",
  "sandboxGroupPages.shellDisconnected":
    "Die Verbindung zur Shell wurde getrennt.",
  "sandboxGroupPages.shellCouldNotStart":
    "Die Shell konnte nicht gestartet werden.",
  "sandboxGroupPages.shellCouldNotStartRetry":
    "Die Shell konnte nicht gestartet werden. Versuche es gleich noch einmal.",
  "sandboxGroupPages.shellStartNew": "Neue Shell starten",
  "sandboxGroupPages.shellEndRevoked":
    "Dein Zugriff auf diese Sandbox wurde beendet.",
  "sandboxGroupPages.shellEndStopped":
    "Die Sandbox läuft nicht mehr. Starte eine neue Shell, um sie fortzusetzen.",
  "sandboxGroupPages.shellEndTimeout":
    "Die Shell hat ihr Zeitlimit erreicht. Starte eine neue Shell, um weiterzuarbeiten.",
  "sandboxGroupPages.shellEndUnverified":
    "Dein Zugriff konnte nicht erneut geprüft werden, daher wurde die Shell geschlossen. Starte eine neue Shell, um es erneut zu versuchen.",
  "sandboxGroupPages.shellEndIdle":
    "Nach {duration} ohne Aktivität geschlossen, damit die Sandbox pausieren kann.",
  "sandboxGroupPages.shellLimited": "Shell-Zugriff ist eingeschränkt",
  "sandboxGroupPages.shellProtected": "Geschützte Umgebung",
  "sandboxGroupPages.shellForbidden":
    "Du hast keine Berechtigung, eine Shell in dieser Sandbox zu öffnen.",
  "sandboxGroupPages.shellSuspended": "Diese Sandbox ist pausiert",
  "sandboxGroupPages.shellResumeAndOpen": "Fortsetzen und Shell öffnen",
  "sandboxGroupPages.shellUnavailable":
    "Die Shell im Browser ist auf dieser Plattform nicht aktiviert. Verbinde dich stattdessen per SSH.",
  "sandboxGroupPages.shellStillResuming":
    "Die Sandbox wird noch fortgesetzt. Versuche es gleich noch einmal.",
  "sandboxGroupPages.shellGroupLimit":
    "Diese Gruppe hat ihr Limit von {limit} laufenden Sandboxen erreicht. Stoppe eine und versuche es dann erneut.",
  "sandboxGroupPages.shellGroupLimitNoCount":
    "Diese Gruppe hat ihr Limit laufender Sandboxen erreicht. Stoppe eine und versuche es dann erneut.",
  "sandboxGroupPages.shellSandboxEnded":
    "Die Sandbox wurde beendet, daher kann keine Shell starten.",
  "sandboxGroupPages.shellNotAvailable":
    "Für diese Sandbox ist keine Shell verfügbar. Sie wurde möglicherweise beendet.",
  "sandboxGroupPages.viewInLogs": "In Logs anzeigen",
  "sandboxGroupPages.eventFullCommand": "Vollständiger Befehl",
  "sandboxGroupPages.eventPath": "Pfad",
  "sandboxGroupPages.copyFullCommand": "Vollständigen Befehl kopieren",
  "sandboxGroupPages.copyPath": "Pfad kopieren",
  "sandboxGroupPages.eventExitCode": "Exit-Code",
  "sandboxGroupPages.eventExecutionId": "Ausführungs-ID",
  "sandboxGroupPages.copyExecutionId": "Ausführungs-ID kopieren",
  "sandboxGroupPages.showMore": "Mehr anzeigen",
  "sandboxGroupPages.showLess": "Weniger anzeigen",
  "sandboxGroupPages.logsEmptyTitle": "Keine Logs vorhanden",
  "sandboxGroupPages.logsEmptyBody":
    "Im ausgewählten Zeitraum wurden keine Logs gefunden.",
  "sandboxGroupPages.logsLoading": "Logs werden geladen…",
  "sandboxGroupPages.logsRangeLabel": "Zeitraum",
  "sandboxGroupPages.tabVersions": "Versionen",
  "sandboxGroupPages.sandboxGoneTitle": "Sandbox nicht gefunden",
  "sandboxGroupPages.sandboxGoneDescription":
    "{id} ist keine Sandbox, die du in dieser Gruppe sehen kannst.",
  "sandboxGroupPages.loadingEvents": "Ereignisse werden geladen",
  "sandboxGroupPages.loadEventsError":
    "Ereignisse konnten nicht geladen werden. Versuche es gleich noch einmal.",
  "sandboxGroupPages.noEvents": "Noch keine Ereignisse.",
  "sandboxGroupPages.loadingEarlierEvents": "Frühere Ereignisse werden geladen",
  "sandboxGroupPages.eventCreated": "Erstellt",
  "sandboxGroupPages.eventReady": "Bereit",
  "sandboxGroupPages.eventSuspending": "Wird pausiert",
  "sandboxGroupPages.eventSuspended": "Pausiert",
  "sandboxGroupPages.eventResuming": "Wird fortgesetzt",
  "sandboxGroupPages.eventTerminated": "Beendet",
  "sandboxGroupPages.eventErrored": "Fehler",
  "sandboxGroupPages.eventFileTransfer": "Dateiübertragung ({operation})",
  "sandboxGroupPages.eventSource": "Quelle",
  "sandboxGroupPages.eventApiKey": "API-Schlüssel",
  "sandboxGroupPages.eventSnapshotId": "Snapshot-ID",
  "sandboxGroupPages.eventResumed": "Fortgesetzt",
  "sandboxGroupPages.eventRan": "Ausgeführt",
  "sandboxGroupPages.eventSnapshot": "Snapshot",
  "sandboxGroupPages.viewSnapshot": "Snapshot ansehen",
  "sandboxGroupPages.sourceSdk": "SDK",
  "sandboxGroupPages.sourceCli": "CLI",
  "sandboxGroupPages.sourceApi": "API",
  "sandboxGroupPages.sourceDashboard": "Dashboard",
  "sandboxGroupPages.triggerIdleTimeout": "Leerlauf-Timeout",
  "sandboxGroupPages.triggerSystem": "bex",
  "sandboxGroupPages.triggerConnection":
    "Neuer Befehl oder neue Dateiübertragung",
  "sandboxGroupPages.triggerManual": "Manuell",
  "sandboxGroupPages.triggerGroupSuspended": "Sandbox-Gruppe pausiert",
  "sandboxGroupPages.triggerWorkspaceSuspended": "Workspace pausiert",
  "sandboxGroupPages.sourceSsh": "SSH",
  "sandboxGroupPages.eventBy": "Von",
  "sandboxGroupPages.eventVia": "über {source}",
  "sandboxGroupPages.eventRanFor": "Laufzeit",
  "sandboxGroupPages.eventTime": "Zeit",
  "sandboxGroupPages.eventFailedAttempts": "Fehlgeschlagene Versuche",
  "sandboxGroupPages.eventResumeFailed": "Fortsetzen fehlgeschlagen",
  "sandboxGroupPages.eventFailedToStart": "Start fehlgeschlagen",
  "sandboxGroupPages.eventLabelTerminated": "{label} · beendet",
  "sandboxGroupPages.suspendCauseIdleTimeout":
    "Konfiguriertes Leerlauf-Timeout erreicht ({timeout})",
  "sandboxGroupPages.suspendCauseIdleTimeoutBare":
    "Konfiguriertes Leerlauf-Timeout erreicht",
  "sandboxGroupPages.suspendCauseSystem": "Von bex pausiert",
  "sandboxGroupPages.suspendCauseWhoVia": "{who} über {source}",
  "sandboxGroupPages.suspendCauseRequestedBy": "Angefordert von {who}",
  "sandboxGroupPages.suspendCauseRequestedVia": "Angefordert über {source}",
  "sandboxGroupPages.suspendCauseUnavailable": "Details nicht verfügbar",
  "sandboxGroupPages.suspendCauseNone": "Keine Ursache erfasst",
  "sandboxGroupPages.loading": "Wird geladen",
  "sandboxGroupPages.loadSnapshotsError":
    "Snapshots konnten nicht geladen werden",
  "sandboxGroupPages.detailSandboxId": "Sandbox-ID",
  "sandboxGroupPages.detailGroup": "Gruppe",
  "sandboxGroupPages.detailPlan": "Tarif",
  "sandboxGroupPages.planSize": "{plan} ({cpus} CPU-Kerne, {memory} GB RAM)",
  "sandboxGroupPages.detailCreated": "Erstellt",
  "sandboxGroupPages.detailEnded": "Beendet",
  "sandboxGroupPages.detailCost": "Kosten",
  "sandboxGroupPages.detailDuration": "Dauer",
  "sandboxGroupPages.detailTimeout": "Timeout",
  "sandboxGroupPages.detailIdleTimeout": "Leerlauf-Timeout",
  "sandboxGroupPages.off": "Aus",
  "sandboxGroupPages.detailNetwork": "Netzwerk",
  "sandboxGroupPages.networkAllowAll": "Alles zulassen",
  "sandboxGroupPages.networkDenyAll": "Alles blockieren",
  "sandboxGroupPages.networkAllowList": "Zulassungsliste",
  "sandboxGroupPages.detailSource": "Gestartet aus",
  "sandboxGroupPages.goToSnapshot": "Zum Snapshot",
  "sandboxGroupPages.goToImage": "Zum Image",
  "sandboxGroupPages.detailTrigger": "Auslöser",
  "sandboxGroupPages.detailUser": "Benutzer",
  "sandboxGroupPages.detailError": "Fehler",
  "sandboxGroupPages.errorUnknown":
    "bex konnte nicht feststellen, warum bei dieser Sandbox ein Fehler aufgetreten ist. Versuche es erneut oder {support} und nenne die Sandbox-ID.",
  "sandboxGroupPages.snapshotCapturing": "Wird erstellt",
  "sandboxGroupPages.snapshotAvailable": "Verfügbar",
  "sandboxGroupPages.snapshotFailed": "Fehlgeschlagen",
  "sandboxGroupPages.snapshotFailureInternal":
    "Ein interner Fehler hat die Erstellung abgebrochen.",
  "sandboxGroupPages.snapshotFailureTimeout":
    "Bei dieser Erstellung ist eine Zeitüberschreitung aufgetreten.",
  "sandboxGroupPages.snapshotFailureSourceTerminated":
    "Die Quell-Sandbox wurde beendet, bevor die Erstellung abgeschlossen war.",
  "sandboxGroupPages.snapshotFailureSourceErrored":
    "Bei der Quell-Sandbox ist ein Fehler aufgetreten, bevor die Erstellung abgeschlossen war.",
  "sandboxGroupPages.snapshotFailedHelp":
    "Erstelle einen neuen Snapshot, um es erneut zu versuchen. Neue Sandboxes können nicht aus diesem starten.",
  "sandboxGroupPages.viewInTimeline": "In der Zeitleiste anzeigen",
  "sandboxGroupPages.noMatchingSnapshots": "Keine passenden Snapshots",
  "sandboxGroupPages.firstSnapshotTitle": "Erstelle deinen ersten Snapshot",
  "sandboxGroupPages.firstSnapshotDescription":
    "Erstelle einen Snapshot, um die Dateien einer Sandbox zu sichern. Starte neue Sandboxes vom selben Stand, ohne alles neu einzurichten.",
  "sandboxGroupPages.firstSnapshotNeedsRunning":
    "Du brauchst eine laufende Sandbox, um einen Snapshot zu erstellen.",
  "sandboxGroupPages.starterSnapshotSandbox":
    "Snapshot einer laufenden Sandbox erstellen",
  "sandboxGroupPages.starterStartFromSnapshot":
    "Sandboxes aus dem Snapshot erstellen",
  "sandboxGroupPages.starterSnapshotCode": "Code einrichten",
  "sandboxGroupPages.colSnapshot": "Snapshot",
  "sandboxGroupPages.colSourceSandbox": "Quell-Sandbox",
  "sandboxGroupPages.colSize": "Größe",
  "sandboxGroupPages.colCaptured": "Erfasst",
  "sandboxGroupPages.colExpires": "Läuft ab",
  "sandboxGroupPages.never": "Nie",
  "sandboxGroupPages.snapshotGoneTitle": "Snapshot nicht gefunden",
  "sandboxGroupPages.snapshotGoneDescription":
    "{id} ist kein Snapshot, den du in diesem Workspace sehen kannst. Er wurde möglicherweise gelöscht oder ist abgelaufen.",
  "sandboxGroupPages.detailType": "Typ",
  "sandboxGroupPages.kindFilesystem": "Dateisystem",
  "sandboxGroupPages.kindRuntime": "Runtime",
  "sandboxGroupPages.detailResourceConstraint": "Ressourcenbeschränkung",
  "sandboxGroupPages.detailLifecycle": "Lebenszyklus",
  "sandboxGroupPages.lifecycleKept": "Bleibt bis zur Löschung erhalten",
  "sandboxGroupPages.lifecycleAfterUse":
    "Läuft {days} Tage nach der letzten Nutzung ab",
  "sandboxGroupPages.noSandboxesFromSnapshot":
    "Aus diesem Snapshot wurden noch keine Sandboxes gestartet.",
  "sandboxGroupPages.restoreTitle": "Sandbox aus diesem Snapshot starten",
  "sandboxGroupPages.deleteSnapshot": "Snapshot löschen",
  "sandboxGroupPages.deleteSnapshotTitle": "Snapshot löschen?",
  "sandboxGroupPages.deleteSnapshotDescription":
    "Dadurch wird {name} dauerhaft gelöscht. Neue Sandboxes können nicht mehr daraus starten. Bereits daraus gestartete Sandboxes laufen weiter.",
  "sandboxGroupPages.deleteSnapshotError":
    "Der Snapshot konnte nicht gelöscht werden. Versuche es erneut.",
  "sandboxGroupPages.snapshotDeleted": "Snapshot {name} gelöscht",
  "sandboxGroupPages.imageQueued": "In Warteschlange",
  "sandboxGroupPages.imageImporting": "Wird importiert",
  "sandboxGroupPages.imageAvailable": "Verfügbar",
  "sandboxGroupPages.imageUnavailable": "Nicht verfügbar",
  "sandboxGroupPages.imageFailed": "Fehlgeschlagen",
  "sandboxGroupPages.imageLatest": "Neueste",
  "sandboxGroupPages.imageImportingHelp":
    "Bis diese Version fertig ist, starten Sandboxes aus der neuesten verfügbaren Version.",
  "sandboxGroupPages.imageFailureTimeout": "Der Import hat zu lange gedauert.",
  "sandboxGroupPages.imageFailureRetries":
    "Der Import ist nach mehreren Versuchen fehlgeschlagen.",
  "sandboxGroupPages.imageFailureCredentials":
    "bex konnte das Image nicht abrufen. Prüfe die Registry-Zugangsdaten.",
  "sandboxGroupPages.imageFailureNotFound":
    "bex konnte das Image nicht finden. Prüfe Image-Name und Tag.",
  "sandboxGroupPages.imageFailurePull": "bex konnte das Image nicht abrufen.",
  "sandboxGroupPages.imageFailurePlatform":
    "Das Image ist für {platform}. Sandboxes unterstützen nur linux/amd64.",
  "sandboxGroupPages.imageFailureMissing":
    "Dem Image fehlt {what}, was Sandboxes zum Starten brauchen. Verwende ein Image mit einer Shell, etwa eine slim- oder Alpine-Variante.",
  "sandboxGroupPages.imageFailureConvert":
    "bex konnte das Image nicht konvertieren. Versuche, es erneut zu importieren.",
  "sandboxGroupPages.imageFailureLayers":
    "bex konnte die Layer des Images nicht lesen.",
  "sandboxGroupPages.imageFailureStart":
    "Der Import konnte nicht gestartet werden.",
  "sandboxGroupPages.imageFailureStopped":
    "Der Import wurde vor dem Abschluss gestoppt.",
  "sandboxGroupPages.loadImagesError": "Images konnten nicht geladen werden",
  "sandboxGroupPages.noMatchingImages": "Keine passenden Images",
  "sandboxGroupPages.firstImageTitle": "Importiere dein erstes Image",
  "sandboxGroupPages.firstImageDescription":
    "Importiere ein Image aus einer Registry, damit Sandboxes daraus starten können. Importiere es mit der CLI oder dem SDK und starte dann Sandboxes daraus.",
  "sandboxGroupPages.starterImportImage": "Image importieren (linux/amd64)",
  "sandboxGroupPages.starterStartFromImage":
    "Sandboxes aus dem Image erstellen",
  "sandboxGroupPages.starterImportCode": "Images importieren",
  "sandboxGroupPages.colImage": "Image",
  "sandboxGroupPages.colSourceImage": "Quelle",
  "sandboxGroupPages.colLatestAvailable": "Neueste verfügbare",
  "sandboxGroupPages.colUpdated": "Aktualisiert",
  "sandboxGroupPages.imageGoneTitle": "Image nicht gefunden",
  "sandboxGroupPages.imageGoneDescription":
    "Diese Gruppe hat kein Image namens {name}.",
  "sandboxGroupPages.detailLatestAvailable": "Neueste verfügbare Version",
  "sandboxGroupPages.detailImageSource": "Quelle",
  "sandboxGroupPages.detailImage": "Image",
  "sandboxGroupPages.detailDigest": "Digest",
  "sandboxGroupPages.detailVersionId": "Versions-ID",
  "sandboxGroupPages.noSandboxesFromImage":
    "Aus diesem Image wurden noch keine Sandboxes gestartet.",
  "sandboxGroupPages.general": "Allgemein",
  "sandboxGroupPages.makeDefault": "Als Standard festlegen",
  "sandboxGroupPages.madeDefault":
    "{name} ist jetzt die Standard-Sandbox-Gruppe",
  "sandboxGroupPages.makeDefaultError":
    "{name} konnte nicht als Standard-Sandbox-Gruppe festgelegt werden. Erneut versuchen?",
  "sandboxGroupPages.nameHelp":
    "Ein eindeutiger Name für deine Sandbox-Gruppe.",
  "sandboxGroupPages.namePlaceholder": "example-agent-sandboxes",
  "sandboxGroupPages.nameEdit": "Namen bearbeiten",
  "sandboxGroupPages.nameRequired": "Erforderlich",
  "sandboxGroupPages.nameSaved": "Name gespeichert",
  "sandboxGroupPages.renameError":
    "Sandbox-Gruppe konnte nicht umbenannt werden. Erneut versuchen?",
  "sandboxGroupPages.limitHelp":
    "Die maximale Anzahl an Sandboxes, die in dieser Gruppe gleichzeitig laufen können.",
  "sandboxGroupPages.customImages": "Benutzerdefinierte Images",
  "sandboxGroupPages.brokeredCredentials": "Vermittelte Zugangsdaten",
  "sandboxGroupPages.deleteRow": "{label}: {n}",
  "sandboxGroupPages.deleteCountActiveSuspended":
    "{active} aktiv, {suspended} angehalten",
  "sandboxGroupPages.deleteCountActive": "{active} aktiv",
  "sandboxGroupPages.deleteCountAvailable": "{n} verfügbar",
  "sandboxGroupPages.deleteCountImages": "{n} Image(s)",
  "sandboxGroupPages.deleteCountCredentials": "{n} Zugangsdaten",
  "sandboxGroupPages.deleteGroup": "Sandbox-Gruppe löschen",
  "sandboxGroupPages.deleteGroupHelp":
    "Lösche diese Gruppe mit ihren Sandboxes, Snapshots, Images und Zugangsdaten.",
  "sandboxGroupPages.deleteGroupDefault":
    "Die Standardgruppe des Workspace kann nicht gelöscht werden. Lege zuerst eine andere Gruppe als Standard fest.",
  "sandboxGroupPages.deleteGroupTitle": "Sandbox-Gruppe löschen?",
  "sandboxGroupPages.deleteGroupDescription":
    "Diese Sandbox-Gruppe, {name}, wird dauerhaft gelöscht, zusammen mit ihrem Laufverlauf, ihren Logs und Einstellungen:",
  "sandboxGroupPages.deleteGroupStops":
    "Alles, was diese Gruppe über SDK, CLI oder API nutzt, funktioniert dann nicht mehr.",
  "sandboxGroupPages.groupDeleted": "Sandbox-Gruppe {name} gelöscht",
  "sandboxGroupPages.deleteGroupError":
    "Sandbox-Gruppe konnte nicht gelöscht werden. Erneut versuchen?",
  "sandboxGroupPages.linkLoadError":
    "Der Link konnte nicht geöffnet werden. Versuche es gleich noch einmal.",
  "sandboxGroupPages.backToGroups": "Zu den Sandbox-Gruppen",
  "sandboxGroupPages.imageActions": "Image-Aktionen",
  "sandboxGroupPages.versionActions": "Versions-Aktionen",
  "sandboxGroupPages.createFromLatestVersion":
    "Sandbox aus der neuesten Version erstellen",
  "sandboxGroupPages.createFromThisVersion":
    "Sandbox aus dieser Version erstellen",
  "sandboxGroupPages.createFromVersionTitle":
    "Sandboxes aus dieser Version erstellen",
  "sandboxGroupPages.createFromImageTitle":
    "Sandboxes aus diesem Image erstellen",
  "sandboxGroupPages.starterCreateFromVersion":
    "Eine Sandbox aus dieser Version erstellen",
  "sandboxGroupPages.starterCreateFromImage":
    "Eine Sandbox aus diesem Image erstellen",
  "sandboxGroupPages.starterSetUpCode": "Code einrichten",
  "sandboxGroupPages.starterFromVersionCode":
    "Hier ist Startcode, der eine Sandbox aus dieser Version startet.",
  "sandboxGroupPages.starterFromImageCode":
    "Hier ist Startcode, der eine Sandbox aus diesem Image startet.",
  "sandboxGroupPages.backToImage": "Zurück zu {name}",
  "sandboxGroupPages.copyDigest": "Digest kopieren",
  "sandboxGroupPages.detailStarted": "Gestartet",
  "sandboxGroupPages.detailFinished": "Abgeschlossen",
  "sandboxGroupPages.imageVersionInternalError":
    "Ein interner Fehler hat diesen Import gestoppt.",
  "sandboxGroupPages.imageVersionFailed": "Dieser Import ist fehlgeschlagen.",
};

export default de;

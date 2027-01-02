const deLogs: Record<string, string> = {
  "logs.rangeLabel": "Zeitraum des Log-Verlaufs",
  "logs.rangeLiveTail": "Live-Tail",
  "logs.retentionWindow_one":
    "Logs werden im {plan}-Tarif {count} Tag aufbewahrt.",
  "logs.retentionWindow_other":
    "Logs werden im {plan}-Tarif {count} Tage aufbewahrt.",
  "logs.retentionUpgrade_one":
    "Wechsle zu {plan}, um {count} Tag aufzubewahren.",
  "logs.retentionUpgrade_other":
    "Wechsle zu {plan}, um {count} Tage aufzubewahren.",
  "logs.typeLabel": "Log-Typ",
  "logs.typeAll": "Alle Logs",
  "logs.typeApplication": "Anwendungs-Logs",
  "logs.typeRequest": "Request-Logs",
  "logs.typeRequestPlanRequired": "Erfordert den Pro-Tarif oder höher.",
  "logs.typeRequestUpgrade": "Tarif upgraden",
  "logs.levelLabel": "Level",
  "logs.levelAll": "Alle Level",
  "logs.methodLabel": "Methode",
  "logs.methodAll": "Alle Methoden",
  "logs.statusCodeLabel": "Statuscode",
  "logs.statusCodeAll": "Alle Status",
  "logs.instanceLabel": "Instanz",
  "logs.instanceAll": "Alle Instanzen",
  "logs.filterByInstance": "Logs nach Instanz {instance} filtern",
  "logs.pathLabel": "Request-Pfad",
  "logs.filtersButton": "Filter",
  "logs.chipRemove": "Filter {label} entfernen",
  "logs.addFilter": "Filter hinzufügen",
  "logs.commonFilterValues": "Häufige Filterwerte",
  "logs.syntaxTips": "Syntax-Tipps",
  "logs.enterToAddFilter": "{key} drücken, um als Filter hinzuzufügen",
  "logs.enterToSearch": "{key} drücken, um zu suchen",
  "logs.arrowsToNavigate": "{key} drücken, um durch die Optionen zu navigieren",
  "logs.filterValueLabel": "Wert des Filters {label}",
  "logs.pathPlaceholder": "Nach Pfad filtern",
  "logs.hostLabel": "Request-Host",
  "logs.hostPlaceholder": "Nach Host filtern",
  "logs.liveUnsupported":
    "Live-Tail ist nicht verfügbar – Methode, Status, Pfad und Host filtern Request-Logs, daher können App-Logs damit nicht live verfolgt werden.",
  "logs.storeRequiredTitle": "Request-Logs benötigen den Log-Speicher",
  "logs.storeRequiredBody":
    "Request-Logs und die Filter für Level, Status, Methode und Pfad lesen aus dem dauerhaften Log-Speicher, der hier nicht konfiguriert ist. Sie sind verfügbar, wo der Speicher angebunden ist.",
  "logs.requestPlanTitle": "HTTP-Request-Logs erfordern den Pro-Tarif",
  "logs.requestPlanBody":
    "Request-Logs sind im Pro-Tarif und höher verfügbar. Dieser Workspace nutzt Hobby und zeigt daher nur Anwendungs- und Build-Logs.",
  "logs.searchPlaceholder": "Logs durchsuchen",
  "logs.linesLabel": "Logzeilen",
  "logs.linesKeysHint":
    "Mit den Pfeil- und Bildlauftasten scrollen, mit Tab zwischen Zeilen wechseln, mit Enter nur die Instanz dieser Zeile anzeigen und mit Umschalt+F10 ihr Menü öffnen.",
  "logs.linesKeysShort":
    "↑↓ Bild↑ Bild↓ scrollen · Tab: nächste Zeile · Enter: nur diese Instanz · Umschalt+F10: Menü",
  "logs.returnToBottom": "Zurück nach unten",
  "logs.returnToTop": "Zurück nach oben",
  "logs.newLogs": "Neue Logs",
  "logs.newLogsCount_one": "{count}+ neuer Log",
  "logs.newLogsCount_other": "{count}+ neue Logs",
  "logs.newLogsInLiveTail": "Neue Logs im Live-Tail",
  "logs.switchToLiveTail": "Zum Live-Tail wechseln",
  "logs.dismiss": "Ausblenden",
  "logs.lineMenu": "Zeilenoptionen",
  "logs.copyLogLine": "Logzeile kopieren",
  "logs.lineCopied": "Kopiert!",
  "logs.lineCopyFailed": "Logzeile konnte nicht kopiert werden",
  "logs.viewInContext": "Im Kontext anzeigen",
  "logs.sshIntoInstance": "Per SSH mit der Instanz verbinden",
  "logs.sshInstanceNotRunning":
    "Du kannst dich nur per SSH mit laufenden Instanzen verbinden. Diese ist nicht verfügbar.",
  "logs.linesKeysHintMenu":
    "Mit den Pfeil- und Bildlauftasten scrollen, mit Tab zwischen Zeilen wechseln und mit Umschalt+F10 das Menü einer Zeile öffnen.",
  "logs.linesKeysShortMenu":
    "↑↓ Bild↑ Bild↓ scrollen · Tab: nächste Zeile · Umschalt+F10: Menü",
  "logs.themeSettings": "Theme-Einstellungen",
  "logs.endOfLog": "Ende des Logs",
  "logs.loading": "Logs werden geladen…",
  "logs.loadingOlder": "Ältere Logs werden geladen…",
  "logs.loadOlder": "Ältere laden",
  "logs.truncatedNotice":
    "Nur ein Teil dieses Zeitraums ist geladen. Lade ältere Einträge, um fortzufahren.",
  "logs.partialSearchNotice":
    "Bisher wurde nur der neueste Teil dieses Zeitraums durchsucht – lade ältere Einträge, um weiterzusuchen.",
  "logs.streaming": "Live – neue Zeilen werden gestreamt",
  "logs.disconnected": "Live-Tail getrennt – Verbindung wird neu aufgebaut…",
  "logs.tailRefused": "Live-Tail beendet: {reason}",
  "logs.emptyTitle": "Keine Logs in diesem Zeitraum",
  "logs.emptyFilteredBody": "Keine Logs entsprechen diesen Filtern.",
  "logs.emptyFilteredTitle": "Keine passenden Logs",
  "logs.errorTitle": "Beim Laden deiner Logs ist ein Fehler aufgetreten",
  "logs.errorBody": "Lade die Seite neu, um es erneut zu versuchen.",
  "logs.errorTimeout":
    "Deine Suche hat das Zeitlimit überschritten. Versuche, den Zeitraum einzugrenzen.",
  "logs.errorUnavailable":
    "Logs sind vorübergehend nicht verfügbar. Versuche es in ein paar Minuten erneut.",
  "logs.errorNotFound":
    "Diese Ressource existiert nicht mehr, daher gibt es keine Logs anzuzeigen.",
  "logs.errorForbidden": "Du hast keine Berechtigung, diese Logs anzusehen.",
  "logs.errorRateLimited":
    "Zu viele Log-Anfragen. Warte einen Moment und versuche es dann erneut.",
  "logs.filtersDone": "Fertig",
  "logs.emptyBodyRange":
    "Wähle einen längeren Zeitraum oder wechsle zum Live-Tail, um auf neue Zeilen zu warten.",
  "logs.newestTitle": "Keine Logs vorhanden",
  "logs.newestBody":
    "Erweitere das Zeitfenster oder prüfe, ob dein Dienst läuft und Logs ausgibt.",
  "logs.newestCaptured": "Die neuesten Logs wurden {ago} erfasst.",
  "logs.newestCapturedJustNow":
    "Die neuesten Logs wurden vor weniger als einer Minute erfasst.",
  "logs.newestJump": "Zu den neuesten Logs springen",
  "logs.retentionEmptyTitle_one": "Keine Logs im letzten {count} Tag",
  "logs.retentionEmptyTitle_other": "Keine Logs in den letzten {count} Tagen",
  "logs.retentionEmptyBody_one":
    "Dein Workspace bewahrt Logs {count} Tag lang auf.",
  "logs.retentionEmptyBody_other":
    "Dein Workspace bewahrt Logs {count} Tage lang auf.",
  "logs.retentionEmptyUpgrade":
    "Wenn du Logs länger aufbewahren musst, erwäge {link}.",
  "logs.retentionEmptyUpgradeLink": "ein Upgrade deines Tarifs",
  "logs.retentionEmptyStream":
    "Wenn du Logs länger aufbewahren musst, erwäge {link}",
  "logs.retentionEmptyStreamLink":
    "deine Logs an einen Syslog-kompatiblen Anbieter zu streamen.",
  "logs.retentionEmptyRuntime":
    "Wenn du neue Logs erwartet hast, verhindert möglicherweise etwas, dass sie ausgegeben werden. Prüfe, ob der Dienst bereitgestellt ist und läuft.",
  "logs.rangeEmptyTitle": "Keine Logs vorhanden",
  "logs.rangeEmptyLive":
    "Neue Logeinträge, die zu deiner Suche passen, erscheinen hier.",
  "logs.rangeEmptyEnded":
    "Im ausgewählten Zeitraum wurden keine Logs gefunden.",
  "logs.rangeEmptyExpired": "Der Zeitraum liegt außerhalb deiner {link}",
  "logs.rangeEmptyExpiredLink": "Log-Aufbewahrungsdauer.",
  "logs.rangeEmptyExpiredUpgrade": "Erwäge {link}.",
  "logs.rangeEmptyExpiredUpgradeLink": "ein Upgrade deines Workspace",
  "logs.rangeEmptyExpiredStream": "Erwäge einen {stream}.",
  "logs.rangeEmptyExpiredStreamOrUpgrade":
    "Erwäge einen {stream} oder {upgrade}.",
  "logs.rangeEmptyExpiredStreamLink": "Log-Stream",
  "logs.retentionEnd":
    "Keine weiteren Logs vorhanden. Ältere Einträge liegen außerhalb der {link}",
  "logs.retentionEndLink": "Log-Aufbewahrungsdauer deines Kontos.",
  "logs.retentionEndStream": "Erwäge einen {link}",
  "logs.retentionEndStreamLink": "Log-Stream.",
  "logs.allMatchingLoadedSingle": "Alle passenden Logs geladen",
  "logs.allMatchingLoaded_one": "{count} passender Log geladen",
  "logs.allMatchingLoaded_other": "Alle {count} passenden Logs geladen",
  "logs.openInMetrics": "In Metriken öffnen",
  "logs.clearFilters": "Filter zurücksetzen",
  "logs.observabilityViewEyebrow": "Observability-Ansicht",
  "logs.applicationLogsTitle": "Anwendungs-Logs",
  "logs.requestLogsTitle": "Request-Logs",
  "logs.projectScopeEmptyTitle":
    "In dieser Ansicht gibt es noch nichts zu lesen",
  "logs.projectScopeEmptyBody":
    "Diese Ansicht liest die Dienste, Cron-Jobs, Postgres-Datenbanken und Key-Value-Instanzen des Projekts, aber noch keine davon gehört dazu.",
  "logs.projectRequestScopeEmptyBody":
    "Request-Logs lesen die Webdienste des Projekts, aber in dieser Ansicht gibt es noch keinen.",
  "logs.tooManyResourcesTitle": "Zu viele Ressourcen",
  "logs.tooManyResourcesBody":
    "Logs können bis zu 100 Ressourcen gleichzeitig anzeigen. Diese Ansicht mit Filtern nach Umgebung, Ressourcentyp oder Ressource eingrenzen.",
  "logs.projectEmptyTitle": "Keine Logs in diesem Zeitraum",
  "logs.projectEmptyBody":
    "Keine Ressource dieser Ansicht hat im gewählten Zeitraum etwas protokolliert.",
  "logs.missingViewWarning":
    "Die gespeicherte Suche konnte nicht geladen werden. Alle Logs werden angezeigt.",
  "logs.projectNoResources":
    "Dieses Projekt hat noch keine Ressourcen mit Logs.",
  "logs.newView": "Neue Ansicht",
  "logs.newViewTypeHeading": "Typ",
  "logs.editView": "Ansicht bearbeiten",
  "logs.duplicateView": "Duplizieren",
  "logs.deleteView": "Ansicht löschen",
  "logs.deleteViewBody":
    "Die Ansicht „{name}“ wird für alle im Projekt entfernt. Das lässt sich nicht rückgängig machen.",
  "logs.deleteViewConfirm": "Löschen",
  "logs.deleteViewFailed":
    "Beim Löschen dieser Ansicht ist ein Fehler aufgetreten.",
  "logs.duplicateViewFailed":
    "Diese Ansicht konnte nicht dupliziert werden. Erneut versuchen?",
  "logs.editViewTitle": "Ansicht bearbeiten",
  "logs.newViewTitle": "Neue Ansicht",
  "logs.viewNameLabel": "Name",
  "logs.viewNameRequired": "Gib der Ansicht einen Namen.",
  "logs.viewNameInUse":
    "Eine andere Ansicht in diesem Projekt hat bereits diesen Namen.",
  "logs.viewFiltersLabel": "Filter",
  "logs.viewAddFilter": "Filter hinzufügen",
  "logs.viewNoFilters": "Keine Filter. Alle Logs werden angezeigt.",
  "logs.viewFieldRequestGrouping": "Anfragegruppierung",
  "logs.viewNoFiltersMetrics":
    "Keine Filter. Alle Metriken werden mit den Standardeinstellungen angezeigt.",
  "logs.viewSharedNotice":
    "Wenn du die Filter bearbeitest, ändert sich die Ansicht für alle im Projekt.",
  "logs.viewSaveFailed":
    "Die Ansicht konnte nicht gespeichert werden. Versuch es noch einmal.",
  "logs.viewClose": "Schließen",
  "logs.viewDone": "Fertig",
  "logs.viewFilterField": "Feld",
  "logs.viewFilterOperator": "Operator",
  "logs.viewFilterValuesFor": "Werte für {field}",
  "logs.viewRemoveFilter": "Filter {field} entfernen",
  "logs.viewOperatorIs": "ist",
  "logs.viewOperatorIsOneOf": "ist eines von",
  "logs.viewOperatorIsNotOneOf": "ist keines von",
  "logs.viewOperatorContains": "enthält",
  "logs.viewValuesPlaceholder": "Auswählen…",
  "logs.viewNoResources": "Keine Ressourcen in diesem Projekt",
  "logs.viewValueSearch": "Suchen oder einen Wert eingeben",
  "logs.viewValueAdd": "„{value}“ hinzufügen",
  "logs.viewValuesLoading": "Logs des Projekts werden gelesen…",
  "logs.viewValuesUnavailable":
    "Die Logs des Projekts konnten nicht gelesen werden. Gib einen Wert ein, um ihn hinzuzufügen.",
  "logs.viewValuesNoneSeen":
    "Keine in den Logs des Projekts der letzten 7 Tage. Gib einen Wert ein, um ihn hinzuzufügen.",
  "logs.viewFieldEnvironment": "Umgebung",
  "logs.viewUnknownEnvironment": "Unbekannte Umgebung",
  "logs.viewFieldResource": "Ressource",
  "logs.viewFieldResourceType": "Ressourcentyp",
  "logs.viewFieldText": "Textsuche",
  "logs.viewFieldTimeRange": "Zeitraum",
  "logs.viewResourceTypeService": "Services",
  "logs.viewResourceTypeCronJob": "Cron-Jobs",
  "logs.viewResourceTypePostgres": "Postgres",
  "logs.viewResourceTypeKeyValue": "Key Value",
  "logs.lineLevel": "Stufe: {level}",
  "logs.copied": "Logs kopiert",
  "logs.copyFailed": "Die Logs konnten nicht kopiert werden",
  "logs.copyLogs": "Logs kopieren",
  "logs.downloadLogs": "Logs herunterladen",
  "logs.downloadedLogs": "Logs heruntergeladen",
  "logs.downloadEmpty": "Keine Logs zum Herunterladen",
  "logs.downloadFailedItem": "Herunterladen fehlgeschlagen",
  "logs.downloadFailed": "Logs konnten nicht heruntergeladen werden",
  "logs.downloadTruncated":
    "Die ersten {lines} Zeilen wurden heruntergeladen. Grenze den Zeitraum ein, um den Rest zu erhalten.",
  "logs.downloadExpired_one": "Logs laufen nach {count} Tag ab",
  "logs.downloadExpired_other": "Logs laufen nach {count} Tagen ab",
  "logs.options": "Log-Optionen",
  "logs.orderBy": "Sortieren nach",
  "logs.orderAscending": "Aufsteigend",
  "logs.orderDescending": "Absteigend",
  "logs.display": "Anzeige:",
  "logs.displaySettings": "Anzeigeeinstellungen",
  "logs.expandEverything": "Alles ausklappen",
  "logs.expandErrors": "Fehler ausklappen",
  "logs.collapseEverything": "Alles einklappen",
  "logs.maximize": "Maximieren",
  "logs.minimize": "Vollbild beenden",
  "logs.maximizeHint": "Maximieren (M)",
  "logs.minimizeHint": "Vollbild beenden (M oder Esc)",
  "logs.clearedTitle": "Logs geleert",
  "logs.clearedBody": "Neue Zeilen erscheinen hier, sobald sie eintreffen.",
  "logs.clearedRestore": "Frühere Zeilen anzeigen",
  "logs.clearLogs": "Logs leeren",
};

export default deLogs;

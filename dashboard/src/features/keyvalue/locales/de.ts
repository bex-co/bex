const deKeyValue: Record<string, string> = {
  "keyvalue.resourceType": "Key Value",
  "keyvalue.statTotal": "Key-Value-Stores gesamt",
  "keyvalue.statAvailable": "Verfügbar",
  "keyvalue.statCreating": "Wird erstellt",
  "keyvalue.cardTitle": "Key Value",
  "keyvalue.colName": "Name",
  "keyvalue.colStatus": "Status",
  "keyvalue.colPlan": "Compute-Plan",
  "keyvalue.colVersion": "Version",
  "keyvalue.colCreated": "Erstellt",
  "keyvalue.colActions": "Aktionen",
  "keyvalue.statusAvailable": "Verfügbar",
  "keyvalue.statusCreating": "Wird erstellt",
  "keyvalue.statusRestarting": "Wird neu gestartet",
  "keyvalue.statusUnavailable": "Nicht verfügbar",
  "keyvalue.statusSuspended": "Pausiert",
  "keyvalue.statusUnknown": "Unbekannt",
  "keyvalue.statusReasonStatefulSetReadFailed":
    "Der Workload-Status des Key Value konnte nicht geprüft werden.",
  "keyvalue.statusReasonStatefulSetFailed":
    "Der Workload des Key Value konnte nicht aktualisiert werden, daher wurde die letzte Änderung nicht angewendet.",
  "keyvalue.statusReasonPVCReadFailed":
    "Der Status des Speichervolumes konnte nicht geprüft werden.",
  "keyvalue.statusReasonPVCResizeFailed":
    "Das Speichervolume des Key Value konnte nicht vergrößert werden.",
  "keyvalue.statusReasonSecretFailed":
    "Die Verbindungsdetails des Key Value konnten nicht gespeichert werden.",
  "keyvalue.statusReasonCredentialSecretFailed":
    "Die Zugangsdaten des Key Value konnten nicht gespeichert werden.",
  "keyvalue.statusReasonSecretRecreateFailed":
    "Die Verbindungsdetails des Key Value konnten nicht neu aufgebaut werden.",
  "keyvalue.statusReasonServiceFailed":
    "Die interne Adresse des Key Value konnte nicht eingerichtet werden.",
  "keyvalue.statusReasonNetworkPolicyFailed":
    "Die Netzwerkrichtlinie des Key Value konnte nicht angewendet werden.",
  "keyvalue.statusReasonBackupNetworkPolicyFailed":
    "Die Netzwerkrichtlinie des Backup-Jobs konnte nicht angewendet werden.",
  "keyvalue.statusReasonBackupCronJobFailed":
    "Der Zeitplan für das tägliche Backup konnte nicht aktualisiert werden.",
  "keyvalue.statusReasonTLSIssuerMissing":
    "Öffentlicher Zugriff kann nicht aktiviert werden: Es ist kein Zertifikatsaussteller konfiguriert.",
  "keyvalue.statusReasonCertificateFailed":
    "Das Zertifikat für den öffentlichen Zugriff konnte nicht ausgestellt werden.",
  "keyvalue.statusReasonCertificateCleanupFailed":
    "Das Zertifikat für den öffentlichen Zugriff konnte nicht entfernt werden.",
  "keyvalue.statusReasonStorageClassMissing":
    "Das Speichervolume hat keine Storage-Klasse und kann daher nicht wachsen.",
  "keyvalue.statusReasonStorageClassNotFound":
    "Die Storage-Klasse des Speichervolumes wurde nicht gefunden, daher kann es nicht wachsen.",
  "keyvalue.statusReasonStorageClassNotExpandable":
    "Die Storage-Klasse des Speichervolumes erlaubt kein Wachstum.",
  "keyvalue.statusReasonStorageBlockedByQuota":
    "Das Speichervolume kann nicht wachsen: Das Speicherkontingent des Workspace hat dafür keinen Platz.",
  "keyvalue.statusReasonPersistenceTransitionFailed":
    "Die gespeicherten Daten konnten nicht für den Start vorbereitet werden; die Daten bleiben erhalten, und es wird erneut versucht.",
  "keyvalue.statusReasonPersistenceSourceUnknown":
    "Der Persistenzmodus der gespeicherten Daten ist unbekannt, daher kann der Key Value erst starten, wenn ein Plattformbetreiber ihn bestätigt. Es wurden keine Daten verändert.",
  "keyvalue.statusReasonStorageShrinkRejected":
    "Key-Value-Speicher kann nur wachsen: Das Volume kann nicht kleiner als seine aktuelle Größe werden.",
  "keyvalue.errorTitle": "Key-Value-Stores konnten nicht geladen werden",
  "keyvalue.errorBody":
    "Die Anfrage an bex-api ist fehlgeschlagen. Prüfe deine Verbindung und versuche es erneut.",
  "keyvalue.emptyTitle": "Noch keine Key-Value-Stores",
  "keyvalue.emptyBody":
    "Erstelle deinen ersten verwalteten Key-Value-Store, dann erscheint er hier.",
  "keyvalue.actionsMenu": "Aktionen für {name}",
  "keyvalue.actionDelete": "Löschen",
  "keyvalue.deleteConfirmTitle": "Key-Value-Instanz löschen",
  "keyvalue.deleteConfirmBody":
    "Diese Aktion kann nicht rückgängig gemacht werden. Möchtest du diese Key-Value-Instanz wirklich löschen?",
  "keyvalue.deleteConfirmPrompt": "Gib unten {phrase} ein, um zu bestätigen.",
  "keyvalue.deleteCancel": "Abbrechen",
  "keyvalue.deleteConfirm": "Key-Value-Instanz löschen",
  "keyvalue.deleteSuccess": "{name} wird gelöscht…",
  "keyvalue.deleteError":
    "{name} konnte nicht gelöscht werden. Bitte versuche es erneut.",
  "keyvalue.createButton": "Neuer Key Value",
  "keyvalue.createTitle": "Neuer Key Value",
  "keyvalue.createDescription":
    "Stelle eine verwaltete Valkey-Instanz (Redis-kompatibel) bereit.",
  "keyvalue.fieldName": "Name",
  "keyvalue.fieldNamePlaceholder": "example-key-value-name",
  "keyvalue.fieldNameError":
    "Gib einen Namen mit höchstens 100 Zeichen ein, ohne Zeilenumbrüche oder Steuerzeichen.",
  "keyvalue.fieldPlan": "Compute-Plan",
  "keyvalue.fieldMaxmemoryPolicy": "Maxmemory-Policy",
  "keyvalue.fieldMaxmemoryRecommended": "(empfohlen für Caches)",
  "keyvalue.fieldMaxmemoryPolicyHint":
    "Wie Keys verdrängt werden, sobald der Store sein Speicherlimit erreicht.",
  "keyvalue.fieldPersistenceMode": "Persistenzmodus",
  "keyvalue.fieldPersistenceModeHint":
    "Wie Daten auf die Disk geschrieben werden, damit sie einen Neustart überstehen.",
  "keyvalue.persistenceJournalSnapshot": "Journal + Snapshot",
  "keyvalue.persistenceSnapshot": "Nur Snapshot",
  "keyvalue.persistenceOff": "Aus",
  "keyvalue.fieldPublic": "Öffentlicher Zugriff",
  "keyvalue.fieldPublicHint":
    "Verbindungen von außerhalb Ihres privaten Netzwerks über TLS erlauben.",
  "keyvalue.createCancel": "Abbrechen",
  "keyvalue.createSubmit": "Key-Value-Instanz erstellen",
  "keyvalue.createSuccess": "{name} wird erstellt…",
  "keyvalue.createError":
    "{name} konnte nicht erstellt werden. Bitte versuche es erneut.",
  "keyvalue.capLimitTitle": "Key-Value-Limit erreicht",
  "keyvalue.capLimitUpgrade": "Tarif upgraden",
  "keyvalue.metaTitle": "Details",
  "keyvalue.metaId": "ID",
  "keyvalue.metaStatus": "Status",
  "keyvalue.metaPlan": "Compute-Plan",
  "keyvalue.metaConnectionLimit": "Verbindungslimit",
  "keyvalue.metaVersion": "Version",
  "keyvalue.metaPublic": "Öffentlicher Zugriff",
  "keyvalue.metaExternalHost": "Externer Host",
  "keyvalue.metaCreated": "Erstellt",
  "keyvalue.yes": "Ja",
  "keyvalue.publicPending":
    "Ja (externer Endpunkt wird geöffnet: Zertifikat ausstehend)",
  "keyvalue.publicFailed":
    "Ja (noch nicht erreichbar: Zertifikatsausstellung fehlgeschlagen)",
  "keyvalue.no": "Nein",
  "keyvalue.connTitle": "Verbindungen",
  "keyvalue.connDescription":
    "Verbindungs-Strings für diesen Key-Value-Store. Werden nur auf Anfrage angezeigt – nie automatisch.",
  "keyvalue.internalAuthOff": "Interne Verbindungen erfordern kein Passwort.",
  "keyvalue.internalAuthOn": "Interne Verbindungen erfordern das Passwort.",
  "keyvalue.internalAuthEnable": "Interne Authentifizierung aktivieren",
  "keyvalue.internalAuthConfirmTitle": "Interne Authentifizierung aktivieren?",
  "keyvalue.internalAuthConfirmBody":
    "Jede interne Verbindung benötigt das Passwort. Bestehende Verbindungen, die die nicht authentifizierte URL verwenden, brechen ab, und verknüpfte Services übernehmen die neue URL bei ihrem nächsten Deployment; aktualisiere sie auf die URL aus den Verbindungsinfos. Das kann nicht rückgängig gemacht werden.",
  "keyvalue.internalAuthEnabled":
    "Interne Authentifizierung für {name} aktiviert.",
  "keyvalue.internalAuthError":
    "Die interne Authentifizierung konnte nicht aktiviert werden. Bitte versuche es erneut.",
  "keyvalue.connReveal": "Verbindungsinfos anzeigen",
  "keyvalue.connHide": "Verbindungsinfos ausblenden",
  "keyvalue.connInternal": "Interne Key-Value-URL",
  "keyvalue.connExternal": "Externe Key-Value-URL",
  "keyvalue.connExternalPending":
    "Der externe Zugriff wird aktiviert: Ein öffentlich vertrauenswürdiges Zertifikat wird ausgestellt (meist wenige Minuten). Die externe URL und der CLI-Befehl verbinden, sobald der Store TLS-Verbindungen akzeptiert; bis dahin ist er nur von deinen Services aus erreichbar, mit der internen URL. Blende sie aus und wieder ein, um zu aktualisieren.",
  "keyvalue.connExternalFailed":
    "Die externe URL und der CLI-Befehl verbinden noch nicht: Die Ausstellung des öffentlich vertrauenswürdigen Zertifikats dieses Stores ist fehlgeschlagen, und bex versucht es automatisch erneut. Bis es gelingt, ist der Store nur von deinen Services aus erreichbar, mit der internen URL.",
  "keyvalue.connExternalUnavailable":
    "Nicht öffentlich. Füge unter Netzwerk eine eingehende IP-Regel hinzu, um den externen Zugriff zu aktivieren.",
  "keyvalue.connCli": "Valkey-CLI-Befehl",
  "keyvalue.connErrorTitle": "Verbindungsinfos konnten nicht geladen werden",
  "keyvalue.connErrorBody":
    "Der Store wird möglicherweise noch bereitgestellt, oder du hast keine Berechtigung, seine Zugangsdaten einzusehen.",
  "keyvalue.copied": "In die Zwischenablage kopiert",
  "keyvalue.copyError": "Kopieren in die Zwischenablage fehlgeschlagen",
  "keyvalue.dangerDelete": "Key-Value-Instanz löschen",
  "keyvalue.actionSuspend": "Key-Value-Instanz pausieren",
  "keyvalue.actionResume": "Key-Value-Instanz fortsetzen",
  "keyvalue.confirmSuspendTitle": "Key-Value-Instanz pausieren",
  "keyvalue.confirmSuspendBody":
    "Möchtest du diese Key-Value-Instanz wirklich pausieren?",
  "keyvalue.confirmSuspendDetail":
    "Bitte bestätige, dass du {name} pausieren möchtest. Aktive Verbindungen werden getrennt, und du kannst die Instanz jederzeit fortsetzen. Die Datenaufbewahrung folgt dem Persistenzmodus: Bei „Aus“ gehen alle Daten verloren; bei „Nur Snapshot“ bleiben die Daten bis zum letzten Snapshot erhalten; bei „Journal + Snapshot“ bleiben Schreibvorgänge bis etwa zur letzten Sekunde erhalten.",
  "keyvalue.confirmSuspendPrompt": "Gib unten {phrase} ein, um zu bestätigen.",
  "keyvalue.confirmCancel": "Abbrechen",
  "keyvalue.toastSuspendSuccess": "{name} wird pausiert…",
  "keyvalue.toastSuspendError":
    "{name} konnte nicht pausiert werden. Bitte versuche es erneut.",
  "keyvalue.toastResumeSuccess": "{name} wird fortgesetzt…",
  "keyvalue.toastResumeError":
    "{name} konnte nicht fortgesetzt werden. Bitte versuche es erneut.",
  "keyvalue.planTitle": "Compute-Plan",
  "keyvalue.planDescription":
    "Wechsle zu einem größeren Compute-Plan; eine Key-Value-Instanz kann nicht auf einen kleineren wechseln. Die Änderung startet den Store neu, er ist dann ein bis zwei Minuten nicht verfügbar. Daten bleiben gemäß dem Persistenzmodus erhalten; ein Store mit Persistenz „Aus“ verliert jeden Key.",
  "keyvalue.planDowngradeUnavailable":
    "Eine Key-Value-Instanz kann nicht auf einen kleineren Compute-Plan wechseln. Erstelle eine neue Instanz mit diesem Plan und verschiebe deine Daten dorthin.",
  "keyvalue.planPausedReason":
    "Der Key-Value-Tarif „{name}“ ist vorübergehend nicht verfügbar; wähle {largest} oder einen kleineren Tarif.",
  "keyvalue.planPickerSave": "Speichern",
  "keyvalue.planPickerCancel": "Abbrechen",
  "keyvalue.reviewComputeLead": "Prüfe deine Compute-Auswahl.",
  "keyvalue.reviewUnavailable":
    "Deine Key-Value-Instanz ist während der Aktualisierung nicht verfügbar.",
  "keyvalue.freePlanNote":
    "Free-Instanzen haben keine persistente Festplatte. Bei jedem Neustart einer Instanz gehen alle ihre Daten verloren. In jedem Workspace kann nur eine kostenlose Key-Value-Instanz aktiv sein.",
  "keyvalue.reviewFreeDataLoss":
    "Free-Instanzen haben keine Persistenz, daher werden alle vorhandenen Daten gelöscht.",
  "keyvalue.persistenceFreeHint":
    "Free-Instanzen haben keine persistente Festplatte, daher ist die Persistenz aus.",
  "keyvalue.reviewUpgradeCompute": "Compute upgraden",
  "keyvalue.restartConfirmDataLoss":
    "Die Persistenz ist „Aus“, daher löscht der Neustart jeden Key in {name}. Das kann nicht rückgängig gemacht werden.",
  "keyvalue.restartConfirmDataLossUnknown":
    "Der Persistenzmodus dieses Stores ist unbekannt. Wenn er „Aus“ ist, löscht der Neustart jeden Key in {name}. Das kann nicht rückgängig gemacht werden.",
  "keyvalue.planPickerSuccess": "Tarif wird auf {name} geändert…",
  "keyvalue.planPickerError":
    "Der Tarif konnte nicht geändert werden. Bitte versuche es erneut.",
  "keyvalue.maxmemoryTitle": "Maxmemory-Policy",
  "keyvalue.maxmemoryDescription":
    "Ändere, wie Keys verdrängt werden, sobald der Store sein Speicherlimit erreicht. Die neue Policy gilt für den laufenden Store ohne Neustart.",
  "keyvalue.maxmemoryLabel": "Maxmemory-Policy",
  "keyvalue.maxmemoryEdit": "Maxmemory-Policy bearbeiten",
  "keyvalue.maxmemorySuccess": "Maxmemory-Policy wird auf {policy} geändert…",
  "keyvalue.maxmemoryError":
    "Die Maxmemory-Policy konnte nicht aktualisiert werden. Bitte versuche es erneut.",
  "keyvalue.persistenceTitle": "Persistenzmodus",
  "keyvalue.persistenceDescription":
    "Beim Wechsel des Modus wird der Store neu gestartet, und Verbindungen werden unterbrochen, während die Daten vorbereitet werden. Der Wechsel zwischen „Journal + Snapshot“ und „Nur Snapshot“ erhält die Daten. Der Wechsel zu oder von „Aus“ verwirft alle Daten.",
  "keyvalue.persistenceLabel": "Persistenzmodus",
  "keyvalue.persistenceEdit": "Persistenzmodus bearbeiten",
  "keyvalue.persistenceSuccess": "Persistenzmodus wird auf {mode} geändert…",
  "keyvalue.persistenceConfirmTitle":
    "Alle Daten löschen und Persistenz ändern?",
  "keyvalue.persistenceConfirmDescription":
    "Der Wechsel zu oder von „Aus“ löscht alle Daten in {name} und startet den Store neu. Das kann nicht rückgängig gemacht werden.",
  "keyvalue.persistenceConfirmAction": "Daten löschen und Modus ändern",
  "keyvalue.persistenceError":
    "Der Persistenzmodus konnte nicht aktualisiert werden. Bitte versuche es erneut.",
  "keyvalue.networkingTitle": "Netzwerk",
  "keyvalue.networkingDescription":
    "Beschränke, welche Quell-IPs den externen Endpunkt erreichen können.",
  "keyvalue.networkingHint":
    "Das Speichern von CIDR-Regeln aktiviert den externen Zugriff für passende Quell-IPs. Das Speichern einer leeren Liste blockiert externe Verbindungen. Der interne Zugriff bleibt unverändert.",
  "keyvalue.networkingHintRestart":
    "Das Speichern von CIDR-Regeln aktiviert den externen Zugriff für passende Quell-IPs. Dieser Store hatte noch nie externen Zugriff, daher startet ihn das erste Speichern neu, und Verbindungen brechen bis zu eine Minute ab. Das Speichern einer leeren Liste blockiert externe Verbindungen.",
  "keyvalue.networkingRestartConfirmTitle":
    "Alle Daten löschen und externen Zugriff aktivieren?",
  "keyvalue.networkingRestartConfirmDescription":
    "Das Aktivieren des externen Zugriffs startet {name} zum ersten Mal neu. Sein Persistenzmodus ist „Aus“, daher löscht der Neustart alle Daten. Das kann nicht rückgängig gemacht werden.",
  "keyvalue.networkingRestartConfirmAction":
    "Daten löschen und Regeln speichern",
  "keyvalue.networkingInternalOnly":
    "Externe Verbindungen sind deaktiviert. Speichere eine oder mehrere IP-Regeln, um den Zugriff zu aktivieren.",
  "keyvalue.networkingEmpty":
    "Keine IP-Regeln. Speichere eine leere Liste, um externe Verbindungen zu blockieren.",
  "keyvalue.networkingAdd": "Hinzufügen",
  "keyvalue.networkingEntryDescription": "Beschreibung (optional)",
  "keyvalue.networkingCIDR": "Neuer CIDR-Block",
  "keyvalue.networkingCIDRRule": "CIDR-Block für Regel {number}",
  "keyvalue.networkingDescriptionLabel": "Beschreibung der neuen Regel",
  "keyvalue.networkingDescriptionRule": "Beschreibung für Regel {number}",
  "keyvalue.networkingRemove": "{cidr} entfernen",
  "keyvalue.networkingMoveUp": "{cidr} nach oben verschieben",
  "keyvalue.networkingMoveDown": "{cidr} nach unten verschieben",
  "keyvalue.networkingInvalid":
    "Gib eindeutige, gültige IPv4- oder IPv6-CIDR-Blöcke ein.",
  "keyvalue.networkingSave": "Allowlist speichern",
  "keyvalue.networkingSaved": "Allowlist aktualisiert.",
  "keyvalue.networkingError":
    "Die Allowlist konnte nicht gespeichert werden. Bitte versuche es erneut.",
  "keyvalue.nameEdit": "Key-Value-Namen bearbeiten",
  "keyvalue.nameDescription":
    "Ändere den Anzeigenamen. Die Key-Value-ID und alle Verbindungsdetails bleiben gleich.",
  "keyvalue.nameSuccess": "Key-Value-Store in {name} umbenannt.",
  "keyvalue.nameError":
    "Der Key-Value-Store konnte nicht umbenannt werden. Bitte versuche es erneut.",
  "keyvalue.nameConflict":
    "In diesem Workspace gibt es bereits einen Key-Value-Store mit diesem Namen.",
  "keyvalue.nameInvalid":
    "Gib einen Namen mit höchstens 100 Zeichen ein, ohne Zeilenumbrüche oder Steuerzeichen.",
  // --- Sidebar and page headings (w3/m649) ---
  "keyvalue.navInfo": "Info",
  "keyvalue.navLogs": "Logs",
  "keyvalue.navMetrics": "Metriken",
  "keyvalue.logsRangeLabel": "Zeitraum",
  "keyvalue.logsLoading": "Logs werden geladen…",
  "keyvalue.logsEmptyTitle": "Keine Log-Zeilen",
  "keyvalue.logsEmptyBody":
    "Keine Log-Zeilen in diesem Zeitraum. Valkey protokolliert Key-Space-Ereignisse, langsame Abfragen und Startmeldungen.",
  "keyvalue.fieldNameDescription":
    "Ein eindeutiger Name für Ihre Key-Value-Instanz.",
  "keyvalue.fieldPlanDescription":
    "Bestimmt den verfügbaren Arbeitsspeicher und das Verbindungslimit der Instanz.",
  "keyvalue.connectInternalTitle": "Interne Redis-URL",
  "keyvalue.connectExternalTitle": "Externe Redis-URL",
  "keyvalue.connectCliTitle": "Redis-CLI-Befehl",
  "keyvalue.connectExternalPending":
    "Der externe Zugriff wird aktiviert: Ein öffentlich vertrauenswürdiges Zertifikat wird ausgestellt (meist wenige Minuten). Die externe URL und der CLI-Befehl verbinden, sobald der Store TLS-Verbindungen akzeptiert; bis dahin ist er nur von deinen Services aus erreichbar, mit der internen URL. Öffne Verbinden erneut, um zu aktualisieren.",
};

export default deKeyValue;

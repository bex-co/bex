const deDatabases: Record<string, string> = {
  "databases.resourceType": "Datenbank",
  "databases.headerType": "PostgreSQL",
  "databases.statusAvailable": "Verfügbar",
  "databases.statusCreating": "Wird erstellt",
  "databases.statusRecovering": "Wiederherstellung läuft",
  "databases.statusRecoveryFailed": "Wiederherstellung fehlgeschlagen",
  "databases.statusRestarting": "Wird neu gestartet",
  "databases.statusUpgrading": "Wird aktualisiert",
  "databases.statusUnavailable": "Nicht verfügbar",
  "databases.statusSuspended": "Pausiert",
  "databases.statusUnknown": "Unbekannt",
  "databases.actionsMenu": "Aktionen für {name}",
  "databases.deleteConfirmTitle": "{name} löschen?",
  "databases.deleteConfirmBody":
    "Diese Aktion kann nicht rückgängig gemacht werden. Möchtest du diese Postgres-Instanz wirklich löschen?",
  "databases.deleteConfirmPrompt": "Gib unten {phrase} ein, um zu bestätigen.",
  "databases.deleteCancel": "Abbrechen",
  "databases.deleteConfirm": "Datenbank löschen",
  "databases.deleteSuccess": "{name} wird gelöscht…",
  "databases.deleteError":
    "{name} konnte nicht gelöscht werden. Bitte versuche es erneut.",
  "databases.createTitle": "Neues Postgres",
  "databases.createDescription":
    "Stelle eine verwaltete PostgreSQL-Instanz bereit.",
  "databases.fieldName": "Name",
  "databases.fieldNamePlaceholder": "my-database",
  "databases.fieldDatabaseName": "Datenbank",
  "databases.fieldDatabaseNamePlaceholder": "orders_data",
  "databases.fieldDatabaseUser": "Benutzer",
  "databases.fieldDatabaseUserPlaceholder": "orders_owner",
  "databases.fieldPhysicalNameReserved":
    "„{name}“ ist von PostgreSQL reserviert. Wähle einen anderen Namen.",
  "databases.fieldRoleReservedForDatadog":
    "„{name}“ ist für das Datadog-Monitoring reserviert. Wähle einen anderen Namen.",
  "databases.fieldRoleReservedByPlatform":
    "„{name}“ ist von der Plattform reserviert. Wähle einen anderen Namen.",
  "databases.fieldPhysicalNameError":
    "Verwende bis zu 63 Kleinbuchstaben, Ziffern und Unterstriche; beginne mit einem Buchstaben oder Unterstrich.",
  "databases.fieldPlan": "Compute-Plan",
  "databases.fieldVersion": "PostgreSQL-Version",
  "databases.fieldDisk": "Speicher",
  "databases.fieldDiskFixed":
    "Dieser Plan enthält eine feste Festplatte mit {size} GB. Wählen Sie einen größeren Plan, um den Speicher selbst festzulegen.",
  "databases.fieldDiskError":
    "Gib eine ganze Zahl zwischen {min} und {max} GB ein.",
  "databases.fieldPublic": "Öffentlicher Zugriff",
  "databases.fieldPublicHint":
    "Akzeptiert Verbindungen mit gültigen Zugangsdaten von jeder IP-Adresse, bis du sie unter Netzwerk einschränkst.",
  "databases.fieldPublicHintOff":
    "Externe Verbindungen sind blockiert. Services im privaten Netzwerk können weiterhin eine Verbindung herstellen.",
  "databases.monthlyTotalTitle": "Monatliche Gesamtsumme",
  "databases.monthlyTotalDescription":
    "Datenbanken werden sekundengenau anteilig abgerechnet.",
  "databases.monthlyTotalCompute": "Compute",
  "databases.monthlyTotalStorageInstances": "{size} GB (x{instances})",
  "databases.createStorageFigure": "{size} GB Speicher",
  "databases.fieldHighAvailability": "Hochverfügbarkeit",
  "databases.fieldHighAvailabilityHint":
    "Betreibe einen Standby auf einem anderen Node, der übernimmt, wenn der Primary ausfällt. Der Standby wird wie der Primary abgerechnet.",
  "databases.fieldHighAvailabilityPlanUnsupported":
    "{name} bietet keine Hochverfügbarkeit. Wähle einen Tarif mit mindestens 1 CPU.",
  "databases.fieldDiskAutoscalingPlanUnsupported":
    "{name} unterstützt kein Disk-Autoscaling. Wähle einen kostenpflichtigen Tarif.",
  "databases.createCancel": "Abbrechen",
  "databases.createSubmit": "Datenbank erstellen",
  "databases.createSuccess": "{name} wird erstellt…",
  "databases.createError":
    "{name} konnte nicht erstellt werden. Bitte versuche es erneut.",
  "databases.capLimitTitle": "Postgres-Limit erreicht",
  "databases.capLimitUpgrade": "Tarif upgraden",
  "databases.metaTitle": "Allgemein",
  "databases.statusReasonClusterFailed":
    "Der Datenbank-Cluster hat seine Konfiguration abgelehnt, daher konnte die letzte Änderung nicht angewendet werden.",
  "databases.statusReasonClusterReadFailed":
    "Der Zustand des Datenbank-Clusters konnte nicht gelesen werden.",
  "databases.statusReasonNetworkPolicyFailed":
    "Die Netzwerkrichtlinie der Datenbank konnte nicht angewendet werden.",
  "databases.statusReasonDiskAutoscalingFailed":
    "Das Disk-Autoscaling konnte nicht angewendet werden.",
  "databases.statusReasonExportFailed":
    "Ein Datenbankexport konnte nicht gestartet werden.",
  "databases.statusReasonPoolerFailed":
    "Der Connection-Pooler konnte nicht bereitgestellt werden.",
  "databases.statusReasonExtensionsFailed":
    "Die verwalteten Erweiterungen der Datenbank konnten nicht installiert werden, daher ist sie noch nicht verfügbar.",
  "databases.statusReasonPostUpgradeBackupFailed":
    "Das Backup nach dem Versions-Upgrade konnte nicht erstellt werden.",
  "databases.statusReasonMajorVersionUpgradeFailed":
    "Das Major-Version-Upgrade ist fehlgeschlagen; die Datenbank bleibt auf ihrer aktuellen Version.",
  "databases.statusReasonStorageShrinkRejected":
    "Postgres-Speicher kann nur wachsen: Die Disk darf nicht unter die zugewiesenen {size} GB sinken.",
  "databases.statusReasonRecoveryUnavailable":
    "Die Datenbank kann nicht wiederhergestellt werden: Es ist kein Backup-Speicher konfiguriert.",
  "databases.statusReasonRecoveryFailed":
    "Das Wiederherstellen des Backups der Quelldatenbank ist fehlgeschlagen, daher wurde diese Datenbank nie verfügbar. Lösche sie und starte eine neue Wiederherstellung.",
  "databases.statusReasonBackupStoreUnavailable":
    "Der Backup-Speicher der Datenbank konnte nicht eingerichtet werden.",
  "databases.statusReasonScheduledBackupFailed":
    "Das tägliche Backup konnte nicht geplant werden.",
  "databases.statusReasonScheduledBackupCleanupFailed":
    "Der Zeitplan für das tägliche Backup konnte nicht entfernt werden.",
  "databases.metaStatus": "Status",
  "databases.metaPlan": "Compute-Plan",
  "databases.metaVersion": "Version",
  "databases.versionLabel": "PostgreSQL {version}",
  "databases.versionUpgradeDowntime":
    "Die Datenbank und alle Replikate sind während des Upgrades vorübergehend nicht verfügbar.",
  "databases.versionUpgradeConfirm": "Auf PostgreSQL {version} upgraden",
  "databases.versionUpgradeAccepted":
    "Upgrade auf PostgreSQL {version} wird gestartet",
  "databases.versionUpgradeError":
    "Das PostgreSQL-Upgrade konnte nicht gestartet werden. Bitte versuche es erneut.",
  "databases.versionUpgradeDowntimeDetail":
    "Das dauert in der Regel weniger als eine Stunde. Die Datenbank und ihre Replikate sind bis zum Ende des Upgrades nicht verfügbar.",
  "databases.versionUpgradeHeading": "Postgres-Versionsupgrades",
  "databases.versionUpgradeCurrent": "Aktuelle Version: PostgreSQL {version}",
  "databases.versionUpgradeLatest":
    "Diese Datenbank läuft bereits auf der neuesten unterstützten PostgreSQL-Version.",
  "databases.versionUpgradeStepsTitle": "Schritte zum Upgrade",
  "databases.versionUpgradeStepsDocs":
    "Weitere Details zum Upgrade findest du in der {docs}.",
  "databases.versionUpgradeDocsLink": "Dokumentation",
  "databases.versionUpgradeChangesTitle":
    "Ein Upgrade nimmt diese Änderungen an deiner Datenbank vor, die sich nicht rückgängig machen lassen:",
  "databases.versionUpgradeChangePitr":
    "Point-in-Time Recovery beginnt mit dem Upgrade neu: Die Datenbank lässt sich nicht auf einen Zeitpunkt davor wiederherstellen.",
  "databases.versionUpgradeChangeExtensions":
    "Installierte Erweiterungen werden mit ALTER EXTENSION UPDATE aktualisiert.",
  "databases.versionUpgradeChangeNoDowngrade":
    "Die Datenbank kann nicht zu PostgreSQL {version} zurückkehren.",
  "databases.versionUpgradeBlockedTitle":
    "Erweiterungen blockieren das Upgrade",
  "databases.versionUpgradeBlockedBody":
    "Eine Datenbank mit diesen aktivierten Erweiterungen kann nicht upgegradet werden. Entferne sie zuerst (DROP EXTENSION):",
  "databases.versionUpgradeStepsLabel": "Upgrade-Schritte",
  "databases.versionUpgradeCloneStep":
    "Einen Klon dieser Datenbank upgraden (empfohlen)",
  "databases.versionUpgradeCloneBody":
    "Führe ein Test-Upgrade auf einer Wegwerfkopie durch, um sicherzugehen, dass es erfolgreich abschließt.",
  "databases.versionUpgradeCloneBilling":
    "Klone werden genauso abgerechnet wie jede andere Datenbank mit denselben Spezifikationen. Lösche den Klon, wenn du mit dem Testen fertig bist.",
  "databases.versionUpgradeCloneAction": "Diese Datenbank klonen",
  "databases.versionUpgradeClonePitr":
    "Du kannst die Datenbank klonen, sobald Point-in-Time Recovery bereit ist.",
  "databases.versionUpgradeCloneCreated":
    "Eine geklonte Datenbank wurde erstellt: {name}.",
  "databases.versionUpgradeCloneView": "Postgres-Klon ansehen",
  "databases.versionUpgradeCloneError":
    "Der Klon konnte nicht erstellt werden. Bitte versuche es erneut.",
  "databases.versionUpgradeThisStep": "Diese Datenbank upgraden",
  "databases.versionUpgradeRunning": "Upgrade läuft...",
  "databases.versionUpgradeNotReady":
    "Das Upgrade ist möglich, sobald die Datenbank verfügbar und Point-in-Time Recovery eingerichtet ist.",
  "databases.versionUpgradeReleaseNotes": "Versionshinweise lesen",
  "databases.versionUpgradeStatusLabel": "Upgrade-Status und Logs",
  "databases.versionUpgradeStateInProgress": "läuft",
  "databases.versionUpgradeStateSucceeded": "erfolgreich",
  "databases.versionUpgradeStateFailed": "fehlgeschlagen",
  "databases.versionUpgradeLogsEmpty":
    "Logs, die zu deinen Suchparametern passen, erscheinen hier.",
  "databases.versionUpgradeLogsEmptyRunning":
    "Logs, die zu deinen Suchparametern passen, erscheinen hier. Nach dem Start des Upgrades kann es einige Minuten dauern, bis Logs erscheinen.",
  "databases.versionUpgradeLastAttempt": "Letzter Upgrade-Versuch",
  "databases.versionUpgradeSucceededTitle": "Upgrade erfolgreich",
  "databases.versionUpgradeSucceededBody":
    "Deine Datenbank wurde auf Postgres {version} aktualisiert.",
  "databases.versionUpgradeFailedTitle": "Upgrade fehlgeschlagen",
  "databases.versionUpgradeFailedBannerTitle": "Upgrade fehlgeschlagen.",
  "databases.versionUpgradeFailedBody":
    "Deine Datenbank läuft weiterhin auf ihrer aktuellen Version. Prüfe die Upgrade-Logs, behebe das Problem und versuche es dann erneut.",
  "databases.versionUpgradeDismiss": "Fehler ausblenden",
  "databases.versionUpgradeDismissError":
    "Der Fehler konnte nicht ausgeblendet werden. Bitte versuche es erneut.",
  "databases.versionUpgradeAvailableTitle":
    "PostgreSQL {version} ist verfügbar.",
  "databases.versionUpgradeAvailableBody":
    "Upgrade für bessere Performance und zusätzliche Funktionen.",
  "databases.versionUpgradeViewOptions": "Upgrade-Optionen ansehen",
  "databases.versionUpgradeAvailableDismiss": "Ausblenden",
  "databases.versionUpgradeLink": "Version upgraden",
  "databases.versionUpgradeViewLink": "Upgrade ansehen",
  "databases.versionUpgradeReviewLink": "Versionsdetails ansehen",
  "databases.versionUpgradeCloneOf": "Diese Datenbank ist ein Klon von {name}.",
  "databases.versionUpgradeCloneOfBody":
    "Klone werden genauso abgerechnet wie jede andere Datenbank mit denselben Spezifikationen. Lösche diesen Klon, wenn du mit dem Testen fertig bist.",
  "databases.versionUpgradeDeleteClone": "Diesen Klon löschen",
  "databases.versionUpgradeGoToOriginal": "Zur ursprünglichen Datenbank",
  "databases.metaDatabaseName": "Datenbank",
  "databases.metaDatabaseUser": "Benutzer",
  "databases.metaStorage": "Speicher",
  "databases.diskAutoscalingLabel": "Disk-Autoscaling",
  "databases.diskAutoscalingSize": "{current} GB aktuell · {cap} GB max.",
  "databases.diskAutoscalingHint":
    "Bei 90 % Füllstand wächst der Speicher um 50 %, aufgerundet auf 5 GB. Vergrößerungen sind dauerhaft und nur einmal alle 6 Stunden möglich.",
  "databases.diskAutoscalingCurrentSize": "{current} GB aktuell",
  "databases.diskAutoscalingPlanUnsupported":
    "Dieser Tarif unterstützt kein Disk-Autoscaling. Eine bestehende Einstellung kann deaktiviert werden.",
  "databases.diskAutoscalingEnabled": "Disk-Autoscaling aktiviert.",
  "databases.diskAutoscalingDisabled": "Disk-Autoscaling deaktiviert.",
  "databases.diskAutoscalingError":
    "Disk-Autoscaling konnte nicht aktualisiert werden. Bitte versuche es erneut.",
  "databases.metaHighAvailability": "Hochverfügbarkeit",
  "databases.metaPublic": "Öffentlicher Zugriff",
  "databases.metaExternalHost": "Externer Host",
  "databases.metaCreated": "Erstellt",
  "databases.metaExpires": "Läuft ab",
  "databases.expirySoon":
    "Diese kostenlose Datenbank läuft am {expiresAt} ab und wird dann nicht mehr bereitgestellt.",
  "databases.expiryExpired":
    "Diese kostenlose Datenbank ist abgelaufen und pausiert. Sie und ihre Daten werden am {deleteAt} gelöscht.",
  "databases.expiryUpgrade": "Auf einen kostenpflichtigen Tarif upgraden",
  "databases.expiryHintSoon": "Läuft bald ab",
  "databases.expiryHintExpired": "Abgelaufen",
  "databases.statusReasonFreeExpired":
    "Diese kostenlose Datenbank ist abgelaufen. Upgrade sie auf einen kostenpflichtigen Tarif, um sie wiederherzustellen.",
  "databases.statusReasonStorageFull":
    "Diese Datenbank hat ihr Speicherlimit überschritten und wurde pausiert, um Datenverlust zu verhindern. Setze sie fort und vergrößere dann innerhalb von 30 Minuten ihren Speicher, sonst wird sie erneut pausiert.",
  "databases.statusReasonStorageFullUnavailable":
    "Diese Datenbank hat keinen Speicher mehr und kann nicht starten. Vergrößere ihren Speicher, sonst wird sie pausiert, um Datenverlust zu verhindern.",
  "databases.yes": "Ja",
  "databases.no": "Nein",
  "databases.connTitle": "Verbindungen",
  "databases.connDescription":
    "Verbindungs-Strings und das Datenbankpasswort. Werden nur auf Anfrage angezeigt – nie automatisch.",
  "databases.connReveal": "Verbindungsinfos anzeigen",
  "databases.connHide": "Verbindungsinfos ausblenden",
  "databases.connLogicalReplicationTitle": "Logische Replikation",
  "databases.connLogicalReplicationBody":
    "Standardmäßig aus. Ab einem Pro-Workspace kann eine Datenbank mit mindestens 10 GB Speicher ihre Änderungen an Subscriber innerhalb oder außerhalb von bex veröffentlichen. Zum Aktivieren {support} und nenne die ID dieser Datenbank, die Zugangsdaten, mit denen sich Subscriber verbinden, die Schemas, die sie lesen, und ob alle Tabellen veröffentlicht werden sollen. Erstelle danach Publikationen mit CREATE PUBLICATION … FOR TABLE als Benutzer dieser Datenbank und verbinde Subscriber mit der externen URL, nie mit der Pooler-URL. Sie kann auch eine andere Datenbank innerhalb oder außerhalb von bex abonnieren: Frag auf dieselbe Weise an, nenne die Zugangsdaten, die Subscriptions anlegen, und führe CREATE SUBSCRIPTION aus, sobald die Tabellen existieren (ein Subscriber braucht PostgreSQL 16 oder neuer, also aktualisiere eine ältere Datenbank zuerst).",
  "databases.logicalReplicationRequestSubject":
    "Logical Replication für {id} aktivieren",
  "databases.logicalReplicationRequestBody":
    "Bitte aktiviere Logical Replication für diese Datenbank.\n\nDatenbank-ID: {id}\nPublisher, Subscriber oder beides:\nRolle, mit der sich Subscriber verbinden (oder die Subscriptions anlegt):\nSchemas, die Subscriber lesen:\nAlle Tabellen veröffentlichen? (ja oder nein; wenn nein, welche):\n",
  "databases.connPassword": "Passwort",
  "databases.connShowPassword": "Passwort anzeigen",
  "databases.connHidePassword": "Passwort ausblenden",
  "databases.connInternal": "Interner Verbindungs-String",
  "databases.connExternal": "Externer Verbindungs-String",
  "databases.connReplicaInternal":
    "Interner Verbindungs-String, Lesereplikat {name}",
  "databases.connReplicaExternal":
    "Externer Verbindungs-String, Lesereplikat {name}",
  "databases.connPsql": "psql-Befehl",
  "databases.connCaLabel": "Server-CA-Zertifikat",
  "databases.connCaDownload": "CA-Zertifikat herunterladen",
  "databases.connCaHelp":
    "Externe Verbindungen prüfen das Zertifikat dieser Datenbank gegen ihre private Server-CA (sslmode=verify-full bleibt erforderlich). Lade {file} herunter und verweise deinen Client auf die gespeicherte Datei – setze dafür beim psql-Befehl oder beim externen Verbindungs-String Folgendes voran:",
  "databases.connCaSnippet":
    "Beispiel für ein Umgebungs-Präfix, das auf die heruntergeladene CA zeigt",
  "databases.connCertPendingTitle":
    "Öffentlich vertrauenswürdiges Zertifikat wird ausgestellt",
  "databases.connCertPendingBody":
    "Ein öffentlich vertrauenswürdiges Zertifikat wird ausgestellt (meist wenige Minuten). Bis dahin verbindest du dich mit der CA unten oder mit sslmode=require. Sobald es ausgestellt ist, braucht die externe URL keine CA, wie bei Render; blende sie aus und wieder ein, um zu aktualisieren.",
  "databases.connCertFailedTitle":
    "Öffentlich vertrauenswürdiges Zertifikat noch nicht ausgestellt",
  "databases.connCertFailedBody":
    "Die Ausstellung des öffentlich vertrauenswürdigen Zertifikats dieser Datenbank ist fehlgeschlagen, und bex versucht es automatisch erneut. Der CA-Weg funktioniert in der Zwischenzeit: Verbinde dich mit der CA unten oder mit sslmode=require.",
  "databases.connErrorTitle": "Verbindungsinfos konnten nicht geladen werden",
  "databases.connErrorBody":
    "Die Datenbank wird möglicherweise noch bereitgestellt, oder du hast keine Berechtigung, ihre Zugangsdaten einzusehen.",
  "databases.copied": "In die Zwischenablage kopiert",
  "databases.copyError": "Kopieren in die Zwischenablage fehlgeschlagen",
  "databases.loading": "Wird geladen…",
  "databases.dangerDelete": "Datenbank löschen",
  "databases.dangerRestart": "Datenbank neu starten",
  "databases.dangerSuspend": "Datenbank pausieren",
  "databases.dangerResume": "Datenbank fortsetzen",
  "databases.actionSuspend": "Pausieren",
  "databases.actionResume": "Fortsetzen",
  "databases.actionRestart": "Neu starten",
  "databases.suspendConfirmBody":
    "Möchtest du diese Datenbank wirklich pausieren?",
  "databases.suspendConfirmDetail":
    "Bitte bestätige, dass du {name} pausieren möchtest. Die Compute-Ressourcen werden gestoppt und die Datenbank ist nicht erreichbar, ihre Daten bleiben aber erhalten. Setze sie jederzeit fort, um sie wieder zu aktivieren.",
  "databases.suspendConfirmReplicas_one":
    "Diese Aktion pausiert auch das zugehörige Lesereplikat.",
  "databases.suspendConfirmReplicas_other":
    "Diese Aktion pausiert auch die zugehörigen Lesereplikate.",
  "databases.restartConfirmTitle": "{name} neu starten?",
  "databases.restartConfirmBody":
    "Der Primary wird neu gestartet. Verbindungen brechen kurz ab, bis er wieder da ist.",
  "databases.toastSuspendSuccess": "{name} wird pausiert…",
  "databases.toastResumeSuccess": "{name} wird fortgesetzt…",
  "databases.toastRestartSuccess": "{name} wird neu gestartet…",
  "databases.toastLifecycleError":
    "Die Aktion für {name} konnte nicht abgeschlossen werden. Bitte versuche es erneut.",
  "databases.recoveryDescription":
    "Point-in-Time-Recovery und Backups. Eine Wiederherstellung erstellt immer eine neue Datenbank – diese wird nie verändert.",
  "databases.recoveryDisabled":
    "Backups sind für diesen Tarif nicht aktiviert, daher ist keine Wiederherstellung verfügbar. Wechsle auf einen Tarif mit Backups, um Point-in-Time-Recovery zu aktivieren.",
  "databases.recoveryStoreUnavailable":
    "Backups sind nicht verfügbar, weil der Backup-Speicher dieser Datenbank nicht eingerichtet werden konnte, daher ist gerade keine Wiederherstellung möglich.",
  "databases.recoveryUnavailable":
    "Wiederherstellungsinformationen konnten nicht gelesen werden. Bitte versuche es erneut.",
  "databases.recoveryEarliest": "Frühester Wiederherstellungspunkt",
  "databases.recoveryWindowRange":
    "Du kannst jeden Zeitpunkt von da an bis vor zehn Minuten wiederherstellen.",
  "databases.recoveryWindowNotEstablished": "Noch nicht festgelegt",
  "databases.recoveryRestore": "In neue Instanz wiederherstellen",
  "databases.recoveryRestoreUnavailable":
    "Die Wiederherstellung ist verfügbar, sobald der erste Wiederherstellungspunkt festgelegt ist.",
  "databases.recoveryCreateExport": "Export erstellen",
  "databases.recoveryBackups": "Backups",
  "databases.recoveryNoBackups": "Noch keine Backups.",
  "databases.recoveryBackupStatusPending": "Ausstehend",
  "databases.recoveryBackupStatusRunning": "Läuft",
  "databases.recoveryBackupStatusCompleted": "Abgeschlossen",
  "databases.recoveryBackupStatusFailed": "Fehlgeschlagen",
  "databases.recoveryExportScope":
    "Ein Export enthält nur die Datenbank {database}. Andere in dieser Instanz erstellte Datenbanken sind nicht enthalten.",
  "databases.recoveryExports": "Exporte",
  "databases.recoveryNoExports": "Noch keine Exporte.",
  "databases.recoveryDownloadExport": "Herunterladen",
  "databases.recoveryDownloadUnavailable":
    "Dieser Export steht nicht mehr zum Download bereit.",
  "databases.recoveryDownloadError":
    "Der Download-Link konnte nicht abgerufen werden. Bitte versuche es erneut.",
  "databases.recoveryExportInProgress": "Ein Export läuft bereits.",
  "databases.recoveryExportSuspended":
    "Diese Datenbank ist pausiert. Setze sie fort, um einen Export zu erstellen.",
  "databases.recoveryExportNotAvailable":
    "Die Datenbank muss verfügbar sein, bevor du einen Export erstellen kannst.",
  "databases.recoveryExportTooLarge":
    "Exporte sind für Datenbanken deaktiviert, deren genutzter Speicherplatz 1 TB überschreitet.",
  "databases.recoveryExportPreparing": "Der Export wird noch vorbereitet.",
  "databases.recoveryExportExpired":
    "Dieser Export ist abgelaufen und sein Artefakt wurde entfernt.",
  "databases.recoveryExportUnavailable":
    "Dieser Export steht nicht zum Download bereit.",
  "databases.recoveryExportFailure": "Export fehlgeschlagen: {reason}",
  "databases.recoveryExportStatusCreated": "Erstellt",
  "databases.recoveryExportStatusRunning": "Läuft",
  "databases.recoveryExportStatusAvailable": "Verfügbar",
  "databases.recoveryExportStatusFailed": "Fehlgeschlagen",
  "databases.recoveryExportStatusExpiring": "Läuft ab",
  "databases.recoveryExportStatusExpired": "Abgelaufen",
  "databases.recoveryRestoreTitle": "In neue Datenbank wiederherstellen",
  "databases.recoveryRestoreBody":
    "Stelle eine neue Datenbank bereit, die aus den Backups dieser Datenbank wiederhergestellt wird. Die Quelle bleibt unangetastet.",
  "databases.recoveryRestoreName": "Name der neuen Datenbank",
  "databases.recoveryRestoreTime": "Zeitpunkt (optional)",
  "databases.recoveryRestoreTimeHint":
    "Lass das Feld leer, um den neuesten verfügbaren Punkt wiederherzustellen.",
  "databases.recoveryRestoreTimeZone":
    "Zeiten beziehen sich auf deine lokale Zeitzone ({zone}).",
  "databases.recoveryRestoreTimeOutOfWindow":
    "Wähle einen Zeitpunkt zwischen dem frühesten Wiederherstellungspunkt und vor zehn Minuten.",
  "databases.recoveryRetentionWindow_one":
    "Im {plan}-Tarif lässt sich jeder Zeitpunkt bis zu {count} Tag zurück wiederherstellen.",
  "databases.recoveryRetentionWindow_other":
    "Im {plan}-Tarif lässt sich jeder Zeitpunkt bis zu {count} Tage zurück wiederherstellen.",
  "databases.recoveryRetentionUpgrade_one": "{plan} reicht {count} Tag zurück.",
  "databases.recoveryRetentionUpgrade_other":
    "{plan} reicht {count} Tage zurück.",
  "databases.recoveryRestoreConfirm": "Wiederherstellung starten",
  "databases.recoveryCopySettings": "Vorhandene Einstellungen kopieren?",
  "databases.recoveryCopySettingsYes": "Ja",
  "databases.recoveryCopySettingsYesHint":
    "Die neue Datenbank verwendet den Plan und die Umgebung dieser Datenbank.",
  "databases.recoveryCopySettingsNo": "Nein",
  "databases.recoveryCopySettingsNoHint":
    "Wähle einen Plan und eine Umgebung für die neue Datenbank.",
  "databases.recoveryAllowListCopied":
    "Die IP-Zulassungsliste wird immer von dieser Datenbank übernommen.",
  "databases.recoveryCustomize": "Wiederherstellung anpassen",
  "databases.recoveryCustomizeBody":
    "Wähle den Plan und die Umgebung der neuen Datenbank. Pläne unter dem Plan dieser Datenbank werden nicht angeboten.",
  "databases.recoveryCustomizePlan": "Plan",
  "databases.recoveryCustomizeEnvironmentPick": "Umgebung auswählen",
  "databases.recoveryCustomizeProjectPick": "Projekt auswählen",
  "databases.recoveryCustomizeBack": "Zurück",
  "databases.recoveryCustomizeSourceUnavailable":
    "Die Einstellungen dieser Datenbank konnten nicht gelesen werden.",
  "databases.recoveryExportStarted": "Export gestartet.",
  "databases.recoveryExportError":
    "Der Export konnte nicht gestartet werden. Bitte versuche es erneut.",
  "databases.recoveryRestoreStarted": "Wiederherstellung in {name}…",
  "databases.recoveryRestoreError":
    "Wiederherstellung fehlgeschlagen. Bitte versuche es erneut.",
  "databases.credentialsTitle": "Zugangsdaten-Rotation",
  "databases.credentialsDescription":
    "Erstelle neue {credentials} und lösche die alten, sobald du so weit bist.",
  "databases.credentialsDescriptionLink": "Standard-Zugangsdaten",
  "databases.credentialsUnusableTitle": "Zugangsdaten",
  "databases.credentialsUntilReady":
    "Erst verfügbar, wenn die Datenbank bereit ist",
  "databases.credentialsUnread":
    "Diese Zugangsdaten konnten leider nicht geladen werden. Lade die Seite neu, um es noch einmal zu versuchen.",
  "databases.networkingTitle": "Netzwerk",
  "databases.accessAllowListHint":
    "Das Speichern von CIDR-Regeln aktiviert den externen Zugriff für passende Quell-IPs. Das Speichern einer leeren Liste blockiert externe Verbindungen. Der interne Zugriff bleibt unverändert. Die Regeln gelten auch für Abfragen über den MCP-Server: Eine abgelehnte Abfrage nennt die Adresse, die du hinzufügen musst.",
  "databases.accessAllowListInternalOnly":
    "Externe Verbindungen sind deaktiviert. Speichere eine oder mehrere IP-Regeln, um den Zugriff zu aktivieren.",
  "databases.accessAllowListEmpty":
    "Keine IP-Regeln. Speichere eine leere Liste, um externe Verbindungen zu blockieren.",
  "databases.accessAllowListAdd": "Hinzufügen",
  "databases.accessAllowListDescription": "Beschreibung (optional)",
  "databases.accessAllowListCIDR": "Neuer CIDR-Block",
  "databases.accessAllowListCIDRRule": "CIDR-Block für Regel {number}",
  "databases.accessAllowListDescriptionLabel": "Beschreibung der neuen Regel",
  "databases.accessAllowListDescriptionRule": "Beschreibung für Regel {number}",
  "databases.accessAllowListRemove": "{cidr} entfernen",
  "databases.accessAllowListMoveUp": "{cidr} nach oben verschieben",
  "databases.accessAllowListMoveDown": "{cidr} nach unten verschieben",
  "databases.accessAllowListInvalid":
    "Gib eindeutige, gültige IPv4- oder IPv6-CIDR-Blöcke ein.",
  "databases.accessAllowListSave": "Allowlist speichern",
  "databases.accessAllowListSaved": "Allowlist aktualisiert.",
  "databases.accessAllowListError":
    "Die Allowlist konnte nicht gespeichert werden. Bitte versuche es erneut.",
  "databases.accessCredentialDefault": "Standard",
  "databases.accessCredentialAdd": "Neue Standard-Zugangsdaten",
  "databases.accessCredentialName": "Benutzername",
  "databases.accessCredentialNamePlaceholder":
    "zufällig erzeugt, wenn nicht angegeben",
  "databases.accessCredentialNameTooLong":
    "Der Benutzername darf höchstens {max} Zeichen lang sein.",
  "databases.accessCredentialNameInvalid":
    "Verwende nur Kleinbuchstaben, Ziffern und Unterstriche; beginne mit einem Buchstaben oder Unterstrich.",
  "databases.accessCredentialNameTaken":
    "Dieser Benutzername existiert bereits.",
  "databases.accessCredentialCreateTitle": "Neue Standard-Zugangsdaten",
  "databases.accessCredentialCreateWarning":
    "Von einem Blueprint verwaltete Services, die auf den Verbindungsstring dieser Datenbank verweisen, wechseln nach dem nächsten Sync ihres Blueprints auf die neuen Standard-Zugangsdaten.",
  "databases.accessCredentialCreateBody":
    "Gib deinen Zugangsdaten einen eindeutigen Benutzernamen, etwa {example}. Das ist optional.",
  "databases.accessCredentialCreateConfirm": "Zugangsdaten erstellen",
  "databases.accessCredentialDelete": "{name} löschen",
  "databases.accessCredentialDeleteBody":
    "Diese Zugangsdaten werden {deleted}.",
  "databases.accessCredentialDeleteBodyDeleted": "endgültig gelöscht",
  "databases.accessCredentialDeleteImpact":
    "Services, die diese Zugangsdaten verwenden, können sich möglicherweise nicht mehr mit deiner Datenbank verbinden, und es kann zu Unterbrechungen kommen.",
  "databases.credentialOpenConnections": "Offene Verbindungen",
  "databases.credentialCreated": "Erstellt",
  "databases.credentialPasswordDefault":
    "Du findest dieses Passwort im Abschnitt {section}.",
  "databases.credentialPasswordOther":
    "Dieses Passwort kann nicht angezeigt werden.",
  "databases.accessCredentialError":
    "Die Zugangsdaten konnten nicht erstellt werden. Lade die Seite neu und versuch es noch einmal.",
  "databases.accessCredentialDeleted": "Widerruf für {name} angefordert.",
  "databases.accessCredentialDeleteError":
    "Die Zugangsdaten {name} konnten nicht gelöscht werden. Lade die Seite neu und versuch es noch einmal.",
  "databases.connPooledInternal": "Interne gepoolte Verbindung",
  "databases.poolerPlanUnsupported":
    "Dieser Tarif unterstützt kein Connection Pooling. Wähle einen Tarif, der es unterstützt, bevor du einen Pooler aktivierst.",
  "databases.connPooledExternal": "Externe gepoolte Verbindung",
  "databases.connPooledReplicaInternal":
    "Interne gepoolte Verbindung, Lesereplikat {name}",
  "databases.connPooledReplicaExternal":
    "Externe gepoolte Verbindung, Lesereplikat {name}",
  "databases.connPoolerStarting":
    "Connection Pooling wird gestartet. Sobald PgBouncer bereit ist, zeige die Verbindungsinfos erneut an, um die gepoolten Verbindungs-Strings zu erhalten.",
  "databases.poolerToggleLabel": "Connection Pool",
  "databases.poolerHint":
    "Betreibe einen Connection Pool (PgBouncer) neben deiner Instanz. Seine gepoolten Verbindungs-Strings stehen unter Verbindungen.",
  "databases.poolerEnableBody":
    "Direkte Verbindungen sind nicht betroffen, und bestehende Clients nutzen sie weiter, bis du sie auf einen gepoolten Verbindungs-String umstellst. Die gepoolten Verbindungs-Strings erscheinen unter Verbindungen, sobald PgBouncer bereit ist.",
  "databases.poolerDisableBody":
    "Direkte Verbindungen sind nicht betroffen. Die gepoolten Verbindungs-Strings funktionieren dann nicht mehr, stelle also zuvor jeden Client, der sie nutzt, auf einen direkten Verbindungs-String um.",
  "databases.poolerEnableConfirm": "Connection Pool aktivieren",
  "databases.poolerDisableConfirm": "Connection Pool deaktivieren",
  "databases.poolerEnableSuccess":
    "Connection Pooling wird für {name} aktiviert.",
  "databases.poolerDisableSuccess":
    "Connection Pooling wird für {name} deaktiviert.",
  "databases.poolerEnableError":
    "Connection Pooling konnte für {name} nicht aktiviert werden.",
  "databases.poolerDisableError":
    "Connection Pooling konnte für {name} nicht deaktiviert werden.",
  "databases.haTitle": "Hochverfügbarkeit",
  "databases.haDescription":
    "Replizierter Cluster mit automatischem Failover. Wenn aktiviert, übernimmt ein Standby, sobald der Primary 30 Sekunden lang nicht verfügbar war.",
  "databases.haStatus": "Status",
  "databases.haEnabled": "Aktiviert",
  "databases.haDisabled": "Deaktiviert",
  "databases.haFailover": "Failover auslösen",
  "databases.haFailoverConfirmTitle": "Failover auf {name} auslösen?",
  "databases.haFailoverConfirmBody":
    "Dadurch wird ein Standby zum Primary befördert. Verbindungen brechen während der Umschaltung kurz ab. Ein Failover bei funktionierendem Primary verursacht fast nie Datenverlust, aber Änderungen am Primary aus den letzten Sekunden vor dem Failover können verloren gehen.",
  "databases.haFailoverCancel": "Abbrechen",
  "databases.haFailoverConfirm": "Failover auslösen",
  "databases.haFailoverSuccess": "Failover auf {name} ausgelöst.",
  "databases.haFailoverError":
    "Failover auf {name} konnte nicht ausgelöst werden. Bitte versuche es erneut.",
  "databases.haReadReplicas": "Lesereplikate",
  "databases.haReadReplicasEmpty": "Keine benannten Lesereplikate.",
  "databases.haReplicaInternal": "Intern",
  "databases.haReplicaExternal": "Extern",
  "databases.haAddReplica": "Lesereplikat hinzufügen",
  "databases.haAddReplicaTitle": "Lesereplikat hinzufügen",
  "databases.haAddReplicaBody":
    "Ein Lesereplikat ist eine eigene, kostenpflichtige Instanz, die vom Primary streamt und schreibgeschützte Abfragen unter ihrer eigenen Adresse bedient.",
  "databases.haReplicaNameLabel": "Name",
  "databases.haReplicaNameHint":
    "Kleinbuchstaben, Ziffern und Bindestriche, bis zu {max} Zeichen. Der Name wird Teil des Hostnamens des Replikats.",
  "databases.haReplicaNameInvalid":
    "Verwende 1–{max} Kleinbuchstaben, Ziffern oder Bindestriche und beginne und ende mit einem Buchstaben oder einer Ziffer.",
  "databases.haReplicaNameDuplicate":
    "Diese Datenbank hat bereits ein Lesereplikat mit dem Namen {name}.",
  "databases.haAddReplicaSubmit": "Replikat hinzufügen",
  "databases.haAddReplicaSuccess": "Lesereplikat {name} wird erstellt.",
  "databases.haAddReplicaError":
    "Lesereplikat {name} konnte nicht hinzugefügt werden.",
  "databases.haRemoveReplica": "Entfernen",
  "databases.haRemoveReplicaTitle": "Lesereplikat {name} entfernen?",
  "databases.haRemoveReplicaBody":
    "Die Instanz wird gelöscht und ihre Verbindungs-Strings funktionieren nicht mehr. Der Primary bleibt unberührt.",
  "databases.haRemoveReplicaConfirm": "Replikat entfernen",
  "databases.haRemoveReplicaSuccess": "Lesereplikat {name} wird entfernt.",
  "databases.haRemoveReplicaError":
    "Lesereplikat {name} konnte nicht entfernt werden.",
  "databases.haReplicaPlanUnsupported":
    "Lesereplikate sind im Tarif dieser Datenbank nicht verfügbar.",
  "databases.haReplicaLimitReached":
    "Diese Datenbank hat die maximale Anzahl von {max} Lesereplikaten.",
  "databases.haReplicaStorageTooSmall":
    "Lesereplikate benötigen mindestens {min} GB Speicher; diese Datenbank hat {current} GB.",
  "databases.haNotEnabled":
    "Hochverfügbarkeit ist für diese Datenbank nicht aktiviert.",
  "databases.haPlanUnsupported":
    "Hochverfügbarkeit erfordert einen Tarif mit mindestens 1 CPU. Der Tarif dieser Datenbank bietet sie nicht.",
  "databases.haToggleLabel": "Hochverfügbarkeit",
  "databases.haStarting":
    "Ein Standby wird auf einem anderen Node gestartet. Failover ist verfügbar, sobald er bereit ist.",
  "databases.haStopping":
    "Hochverfügbarkeit wird ausgeschaltet. Der Standby wird entfernt.",
  "databases.haEnableTitle": "Hochverfügbarkeit für {name} aktivieren?",
  "databases.haEnableBody":
    "Das Aktivieren von HA erfordert einen Neustart der Datenbank. Deine Datenbank ist vorübergehend nicht verfügbar (meist weniger als fünf Minuten). Danach läuft der Standby im selben Rechenzentrum wie der Primary, auf einem anderen Node. Er hat denselben Compute-Plan und Speicher wie der Primary, übernimmt automatisch, sobald der Primary 30 Sekunden lang nicht verfügbar war, und wird wie der Primary abgerechnet.",
  "databases.haEnablePrice": "Der Standby kostet zusätzlich {price}.",
  "databases.haEnableConfirm": "HA aktivieren",
  "databases.haDisableTitle": "Hochverfügbarkeit für {name} deaktivieren?",
  "databases.haDisableBody":
    "Der Standby wird entfernt. Wenn der Primary ausfällt, ist die Datenbank nicht verfügbar, bis er sich erholt.",
  "databases.haDisableConfirm": "Hochverfügbarkeit deaktivieren",
  "databases.haEnableSuccess": "Hochverfügbarkeit wird für {name} aktiviert.",
  "databases.haDisableSuccess":
    "Hochverfügbarkeit wird für {name} deaktiviert.",
  "databases.haEnableError":
    "Hochverfügbarkeit konnte für {name} nicht aktiviert werden.",
  "databases.haDisableError":
    "Hochverfügbarkeit konnte für {name} nicht deaktiviert werden.",
  "databases.planPickerHAUnsupported":
    "{name} unterstützt keine Hochverfügbarkeit (sie erfordert mindestens 1 CPU). Deaktiviere zuerst die Hochverfügbarkeit.",
  "databases.planPickerStorageUnsupported":
    "{name} erlaubt bis zu {max} GB Speicher. Diese Datenbank hat {current} GB, was nicht reduziert werden kann. Wähle einen Tarif mit ausreichend Speicher.",
  "databases.planPickerReplicasUnsupported":
    "Limit für Lesereplikate bei {name}: {max}. Diese Datenbank hat {current}.",
  "databases.planPickerAutoscalingUnsupported":
    "{name} unterstützt kein Disk-Autoscaling. Schalte zuerst das Disk-Autoscaling aus.",
  "databases.planPickerPoolerUnsupported":
    "{name} unterstützt kein Connection Pooling. Deaktiviere zuerst den Pooler.",
  "databases.planTitle": "Compute-Plan",
  "databases.planDescription":
    "Ändere den Compute-Plan. Eine Datenbank ohne Standby wird dafür neu gestartet und ist ein bis zwei Minuten nicht verfügbar. Deine Daten bleiben erhalten.",
  "databases.planPickerSave": "Speichern",
  "databases.planPickerCancel": "Abbrechen",
  "databases.reviewComputeLead":
    "Prüfe deine Auswahl für Compute und Speicher.",
  "databases.reviewStorageLead": "Prüfe deine Speicherauswahl.",
  "databases.reviewEditHighAvailability": "Hochverfügbarkeit bearbeiten",
  "databases.reviewReplicaCount_one": "{count} Replikat",
  "databases.reviewReplicaCount_other": "{count} Replikate",
  "databases.reviewStorageInstances_one": "{size} GB (x{count} Instanz)",
  "databases.reviewStorageInstances_other": "{size} GB (x{count} Instanzen)",
  "databases.reviewUnavailableSeconds":
    "Deine Datenbank ist während der Aktualisierung einige Sekunden lang nicht verfügbar.",
  "databases.reviewUnavailableMinutes":
    "Deine Datenbank ist während der Aktualisierung einige Minuten lang nicht verfügbar.",
  "databases.reviewUnavailableReplicasSeconds":
    "Deine Datenbank und ihre Replikate sind während der Aktualisierung einige Sekunden lang nicht verfügbar.",
  "databases.reviewUnavailableReplicasMinutes":
    "Deine Datenbank und ihre Replikate sind während der Aktualisierung einige Minuten lang nicht verfügbar.",
  "databases.reviewUpdateCompute": "Compute aktualisieren",
  "databases.reviewUpdateStorage": "Speicher aktualisieren",
  "databases.planPickerSuccess": "Tarif wird auf {name} geändert…",
  "databases.planPickerError":
    "Der Tarif konnte nicht geändert werden. Bitte versuche es erneut.",
  "databases.storageTitle": "Speicher",
  "databases.storageSize": "{size} GB",
  "databases.storageFixed":
    "Kostenlose Datenbanken haben festen Speicher. Wechsle auf einen kostenpflichtigen Tarif, um Speicher hinzuzufügen.",
  "databases.storageAlmostFull":
    "Deine Datenbank ist fast voll. Das kann zu Fehlern beim Lesen oder Schreiben deiner Datenbank führen und automatische Backups verhindern. Gib Speicherplatz in deiner Datenbank frei oder {action}.",
  "databases.storageAlmostFullIncrease": "vergrößere ihren Speicher",
  "databases.storageAlmostFullUpgrade":
    "wechsle zu einem Compute-Plan mit mehr Speicher",
  "databases.storageAlmostFullSupport":
    "{support}, um einen individuellen Compute-Plan zu erstellen",
  "databases.storageFullUpgrade":
    "wechsle auf einen kostenpflichtigen Tarif und vergrößere ihren Speicher",
  "databases.storageFullTitle": "Datenbank pausiert: Speicher voll",
  "databases.storageFullSuspended":
    "Deine Datenbank hat ihr Speicherlimit überschritten und wurde pausiert, um Datenverlust zu verhindern. Klicke unten auf dieser Seite auf {resume}. Danach hast du 30 Minuten Zeit: {action}, sonst wird sie erneut pausiert.",
  "databases.storageFullUnavailableTitle":
    "Datenbank nicht verfügbar: Speicher voll",
  "databases.storageFullUnavailable":
    "Deine Datenbank hat keinen Speicher mehr und kann nicht starten. Damit sie nicht pausiert wird: {action}.",
  "databases.recoveryFailedTitle": "Wiederherstellung fehlgeschlagen",
  "databases.recoveryFailedDelete":
    "{delete} findest du unten auf dieser Seite. Die Quelldatenbank und ihre Backups bleiben unverändert.",
  "databases.storageEdit": "Bearbeiten",
  "databases.storageEditAria": "Speicher bearbeiten",
  "databases.storageEditTitle": "Speicher für {name} bearbeiten",
  "databases.storageEditBody":
    "Gib ein beliebiges Vielfaches von {step} GB ein, das größer als die aktuellen {current} GB ist. Speicher kann nach einer Vergrößerung nicht mehr verkleinert werden.",
  "databases.storageEditLabel": "Speicher (GB)",
  "databases.storageCooldownLead":
    "Der Speicher wurde kürzlich vergrößert und kann wieder vergrößert werden",
  "databases.storageEditStep":
    "Gib ein ganzzahliges Vielfaches von {step} GB ein.",
  "databases.storageEditNotGreater":
    "Gib mehr als die aktuellen {current} GB ein. Speicher kann nicht verkleinert werden.",
  "databases.storageEditTooLarge": "{name} erlaubt bis zu {max} GB Speicher.",
  "databases.storageEditSave": "Speichern",
  "databases.storageEditSuccess": "Speicher wird auf {size} GB erhöht…",
  "databases.storageEditError":
    "Der Speicher konnte nicht aktualisiert werden. Bitte versuche es erneut.",
  "databases.nameEdit": "Datenbanknamen bearbeiten",
  "databases.nameDescription":
    "Ändere den Anzeigenamen. Die Datenbank-ID und alle Verbindungsdetails bleiben gleich.",
  "databases.nameSuccess": "Datenbank in {name} umbenannt.",
  "databases.nameError":
    "Die Datenbank konnte nicht umbenannt werden. Bitte versuche es erneut.",
  "databases.nameConflict":
    "In diesem Workspace gibt es bereits eine Datenbank mit diesem Namen.",
  "databases.nameInvalid":
    "Gib einen Namen mit höchstens 100 Zeichen ein, ohne Zeilenumbrüche oder Steuerzeichen.",
  "databases.replicaNameDescription":
    "Ein eindeutiger Name für deine Datenbank.",
  "databases.replicaNameConflict":
    "Diese Postgres-Datenbank hat bereits ein Lesereplikat mit diesem Namen.",
  "databases.insightsTitle": "Insights",
  "databases.insightsDescription":
    "Live-Einblick in Prozesse, Abfrageleistung, Speicher und Konfiguration.",
  "databases.insightsRefresh": "Insights aktualisieren",
  "databases.insightsUnavailable":
    "Nicht verfügbar – diese Daten konnten nicht gelesen werden.",
  "databases.insightsSuspended":
    "Diese Datenbank ist pausiert. Setze sie fort, um ihre Einblicke zu sehen.",
  "databases.insightsCreating":
    "Diese Datenbank wird noch erstellt. Einblicke erscheinen, sobald sie verfügbar ist.",
  "databases.insightsRecovering":
    "Diese Datenbank wird noch wiederhergestellt. Einblicke erscheinen, sobald sie verfügbar ist.",
  "databases.insightsRecoveryFailed":
    "Die Wiederherstellung dieser Datenbank ist fehlgeschlagen, daher gibt es keine Einblicke. Lösche sie und starte eine neue Wiederherstellung aus der Quelldatenbank.",
  "databases.insightsUpgrading":
    "Ein Offline-Upgrade von PostgreSQL läuft. Einblicke erscheinen wieder, sobald die Datenbank verfügbar ist.",
  "databases.insightsRestarting":
    "Diese Datenbank wird neu gestartet. Einblicke erscheinen, sobald sie verfügbar ist.",
  "databases.insightsSizeTitle": "Speicher",
  "databases.insightsNoSizes": "Noch keine Größendaten.",
  "databases.insightsProcessesTitle": "Aktive Prozesse",
  "databases.insightsNoProcesses": "Keine aktiven Prozesse.",
  "databases.insightsTopQueriesTitle": "Top-Abfragen",
  "databases.insightsNoTopQueries":
    "Noch keine Abfragen. Statements, die deine Anwendung und die SQL-Konsole ausführen, erscheinen hier.",
  "databases.insightsQueryHidden": "Ausgeblendet",
  "databases.insightsMaskedNote":
    "Einige Zeilen gehören zu anderen Datenbankrollen, daher blendet PostgreSQL ihr SQL in dieser Ansicht aus. Alles andere in der Zeile ist echt.",
  "databases.insightsTableScansTitle": "Tabellen-Scans",
  "databases.insightsNoTableScans":
    "Noch keine Benutzertabellen mit Scan-Statistiken.",
  "databases.insightsParamsDeclaredValue": "Deklarierter Wert",
  "databases.insightsParamsObservedValue": "Beobachtete Einstellung",
  "databases.insightsParamsObservedHint":
    "Live-Einstellung; sie bestätigt nicht, dass der angeforderte Wert angewendet wurde.",
  "databases.insightsParamsNotObserved":
    "Angeforderte Überschreibung nicht beobachtet. Sie ist möglicherweise ausstehend oder ungültig.",
  "databases.insightsParamsObservationUnavailable":
    "Diese Überschreibung kann gerade nicht überprüft werden.",
  "databases.insightsParamsTitle": "Parameter-Überschreibungen",
  "databases.insightsParamsDescription":
    "Einstellungen, die diese Datenbank deklariert hat, bevor Parameter-Überschreibungen eingestellt wurden. Sie gelten weiterhin, können hier aber nicht mehr geändert werden; lege Sitzungs-Standardwerte mit ALTER DATABASE … SET in der SQL-Konsole fest.",
  "databases.insightsEffectiveParamsTitle": "Nicht-Standard-Parameter",
  "databases.insightsEffectiveParamsDescription":
    "Jede aktuell wirksame Einstellung, die nicht auf ihrem Standardwert steht, einschließlich der von der Plattform verwalteten. Schreibgeschützt.",
  "databases.insightsNoParams":
    "Alle Parameter stehen auf ihren Standardwerten.",
  "databases.insightsColTable": "Tabelle",
  "databases.insightsColRelation": "Tabelle oder Index",
  "databases.insightsIndexOn": "Index auf {table}",
  "databases.insightsColSize": "Größe",
  "databases.insightsColUser": "Benutzer",
  "databases.insightsColState": "Zustand",
  "databases.insightsColDuration": "Dauer",
  "databases.insightsColQuery": "Abfrage",
  "databases.insightsColCalls": "Aufrufe",
  "databases.insightsColTotalTime": "Gesamtzeit",
  "databases.insightsColMeanTime": "Mittlere Zeit",
  "databases.insightsColSeqScans": "Seq-Scans",
  "databases.insightsColIdxScans": "Index-Scans",
  "databases.insightsColLiveRows": "Live-Zeilen",
  "databases.insightsColParam": "Parameter",
  "databases.insightsColSetting": "Einstellung",
  "databases.insightsColSource": "Quelle",
  "databases.sqlTitle": "SQL-Konsole",
  "databases.sqlDescription":
    "Führe ein einzelnes SQL-Statement für diese Datenbank aus. Ergebnisse sind auf 500 Zeilen begrenzt, und Abfragen laufen nach 10 Sekunden in ein Timeout.",
  "databases.sqlEditorLabel": "SQL-Abfrage",
  "databases.sqlShortcut": "Drücke Ctrl+Enter oder ⌘+Enter zum Ausführen",
  "databases.sqlCreating":
    "Diese Datenbank wird noch erstellt. SQL läuft, sobald sie verfügbar ist; deine Abfrage und der Verlauf bleiben erhalten.",
  "databases.sqlRecovering":
    "Diese Datenbank wird noch wiederhergestellt. SQL läuft, sobald sie verfügbar ist; deine Abfrage und der Verlauf bleiben erhalten.",
  "databases.sqlRecoveryFailed":
    "Die Wiederherstellung dieser Datenbank ist fehlgeschlagen, daher kann sie kein SQL ausführen. Lösche sie und starte eine neue Wiederherstellung aus der Quelldatenbank.",
  "databases.sqlUpgrading":
    "Ein Offline-Upgrade von PostgreSQL läuft. SQL läuft wieder, sobald die Datenbank verfügbar ist; deine Abfrage und der Verlauf bleiben erhalten.",
  "databases.sqlRestarting":
    "Diese Datenbank wird neu gestartet. Warte, bis sie verfügbar ist, um SQL auszuführen; deine Abfrage und der Verlauf bleiben erhalten.",
  "databases.sqlSuspended":
    "Diese Datenbank ist pausiert. Setze sie fort, um SQL auszuführen; deine Abfrage und der Verlauf bleiben erhalten.",
  "databases.sqlRun": "Abfrage ausführen",
  "databases.sqlRunning": "Läuft…",
  "databases.sqlUnknownError":
    "Die Abfrage konnte nicht ausgeführt werden. Bitte versuche es erneut.",
  "databases.sqlReturnedRows_one": "{count} Zeile zurückgegeben",
  "databases.sqlReturnedRows_other": "{count} Zeilen zurückgegeben",
  "databases.sqlAffectedRows_one": "{count} Zeile betroffen",
  "databases.sqlAffectedRows_other": "{count} Zeilen betroffen",
  "databases.sqlTruncated": "Ergebnis auf {limit} Zeilen begrenzt",
  "databases.sqlNull": "NULL",
  "databases.sqlNullLabel": "SQL NULL (kein Wert)",
  "databases.sqlNoRows": "Die Abfrage hat keine Zeilen zurückgegeben.",
  "databases.sqlPrevious": "Zurück",
  "databases.sqlNext": "Weiter",
  "databases.sqlPage": "Seite {page} von {pages}",
  "databases.sqlHistory": "Abfrageverlauf",
  "databases.sqlClearHistory": "Leeren",
  "databases.sqlNoHistory":
    "In dieser Browser-Sitzung ausgeführte Abfragen erscheinen hier.",
  "databases.sqlConfirmTitle":
    "Ein Statement ausführen, das Daten ändern kann?",
  "databases.sqlConfirmDescription":
    "Dieses Statement wird nicht als schreibgeschützt erkannt. Es kann Datenbankdaten ändern oder löschen und kann von bex nicht rückgängig gemacht werden.",
  "databases.sqlConfirmCancel": "Abbrechen",
  "databases.sqlConfirmRun": "Statement ausführen",
  // --- Sidebar and page headings (w3/m641) ---
  "databases.navInfo": "Info",
  "databases.navLogs": "Logs",
  "databases.navMetrics": "Metriken",
  "databases.navPlan": "Plan",
  "databases.navApps": "Apps",
  "databases.navRecovery": "Wiederherstellung",
  "databases.logsRangeLabel": "Zeitraum",
  "databases.logsLoading": "Datenbank-Logs werden geladen…",
  "databases.logsEmptyTitle": "Noch keine Datenbank-Logs",
  "databases.logsEmptyBody":
    "Postgres-Ausgaben in diesem Zeitraum erscheinen hier.",
  "databases.fieldNameDescription":
    "Ein eindeutiger Name für Ihre Postgres-Instanz.",
  "databases.fieldDatabaseNameDescription":
    "Der dbname in Postgres, nur beim Erstellen festlegbar. Leer lassen, um einen zu erzeugen.",
  "databases.fieldDatabaseUserDescription":
    "Der Postgres-Benutzer, dem die Datenbank gehört, nur beim Erstellen festlegbar. Leer lassen, um einen zu erzeugen.",
  "databases.fieldPlanDescription":
    "Legen Sie RAM und CPU Ihrer Datenbank fest. Die Compute-Größe können Sie später ändern.",
  "databases.planPaymentAddTitle": "Zahlungsmethode hinzufügen",
  "databases.planPaymentUpdateTitle": "Zahlungsmethode aktualisieren",
  "databases.planPaymentAddToUpgradeTitle":
    "Für ein Upgrade eine Zahlungsmethode hinzufügen",
  "databases.planPaymentUpdateToUpgradeTitle":
    "Für ein Upgrade die Zahlungsmethode aktualisieren",
  "databases.planPaymentHeldMessage":
    "Diese Datenbank bleibt gesperrt, bis der Workspace eine gültige Karte hat.",
  "databases.planPaymentInvalidMessage":
    "Die Karte des Workspace ist nicht gültig.",
  "databases.planPaymentResumeMessage":
    "Ein Upgrade setzt diese Datenbank fort.",
  "databases.planPaymentAddCard": "Karte hinzufügen",
  "databases.planPaymentUpdateCard": "Karte aktualisieren",
  "databases.planPickerAddCardAndSave": "Karte hinzufügen und speichern",
  "databases.planPickerUpdateCardAndSave": "Karte aktualisieren und speichern",
  "databases.planCardStepAddTitle": "Für ein Upgrade eine Karte hinzufügen",
  "databases.planCardStepUpdateTitle":
    "Für ein Upgrade die Karte aktualisieren",
  "databases.planCardStepDescription":
    "{name} ist ein kostenpflichtiger Plan. Als Nächstes prüfst du den neuen Preis.",
  "databases.planCardStepWaiting":
    "Schließe den Vorgang im neuen Tab ab. Sobald deine Karte gespeichert ist, öffnet sich hier die Prüfung.",
  "databases.planPickerFree":
    "Kostenlose Datenbanken laufen nach 30 Tagen ab und sind für Tests und Prototypen gedacht.",
  "databases.fieldDiskDescription":
    "Die Kapazität Ihrer Datenbank in GB. Sie können den Speicher später vergrößern, aber nicht verkleinern.",
  "databases.fieldDiskUnit": "GB",
  "databases.fieldVersionDescription":
    "Die PostgreSQL-Hauptversion, die die Datenbank ausführt.",
  // --- Apps: admin apps (Render's Postgres Apps page, w4/m551) ---
  "databases.adminAppsDescription":
    "Stelle eine Admin-App als Webservice in der Umgebung dieser Datenbank bereit, über das private Netzwerk mit ihr verbunden.",
  "databases.adminAppsErrorTitle": "Apps konnten nicht geladen werden",
  "databases.adminAppsErrorBody":
    "Beim Laden der Apps dieser Datenbank ist ein Fehler aufgetreten. Versuche es gleich noch einmal.",
  "databases.adminAppPgAdminDescription":
    "Allgemeine PostgreSQL-Administration. Verwalte Schemas, Tabellen und Indizes. Führe einmalige Abfragen aus und sieh dir ihre Abfragepläne an.",
  "databases.adminAppPgHeroDescription":
    "Ein Performance-Dashboard für deine Datenbank. Überwache die Ressourcennutzung, analysiere aktive Verbindungen und untersuche aktuelle Abfragen, um Engpässe zu finden.",
  "databases.adminAppDocs": "Dokumentation lesen",
  "databases.adminAppDeploy": "App bereitstellen",
  "databases.adminAppOpen": "App öffnen",
  "databases.adminAppManage": "Verwalten",
  "databases.adminAppDialogTitle": "{app}-App erstellen",
  "databases.adminAppDialogDescription":
    "Dadurch wird ein neuer Webservice in derselben Umgebung wie deine Datenbank bereitgestellt. Du kannst ihn wie jeden anderen Webservice konfigurieren.",
  "databases.adminAppAuthentication": "Authentifizierung",
  "databases.adminAppAuthenticationHint":
    "Wir haben automatisch einen Benutzernamen und ein Passwort für deine {app}-Instanz erzeugt. Du kannst sie unten anpassen.",
  "databases.adminAppUsername": "Benutzername",
  "databases.adminAppPassword": "Passwort",
  "databases.adminAppShow": "{field} anzeigen",
  "databases.adminAppHide": "{field} ausblenden",
  "databases.adminAppMonthlyCharges": "Monatliche Kosten",
  "databases.adminAppMonthlyChargesHint":
    "Webservice-Instanzen werden sekundengenau anteilig abgerechnet. Die folgenden Kosten betreffen nur {app}.",
  "databases.adminAppBillingStarter": "Webservice – Starter-Instanz",
  "databases.adminAppBillingFree": "Webservice – Free-Instanz",
  "databases.adminAppBillingDisk": "Disk – {size} GB",
  "databases.adminAppBillingPrice": "${usd} / Monat",
  "databases.adminAppDeploySubmit": "{app} bereitstellen",
  "databases.adminAppDeployed": "{app} wurde als {service} bereitgestellt.",
  "databases.adminAppDeployError":
    "Die App konnte nicht erstellt werden. Erneut versuchen?",
  "databases.adminAppPaymentRequired":
    "Füge diesem Workspace eine Zahlungsmethode hinzu, um {app} bereitzustellen.",
  "databases.adminAppErrorTitle": "Fehler",
  "databases.connectInternalTitle": "Interne Datenbank-URL",
  "databases.connectExternalTitle": "Externe Datenbank-URL",
  "databases.connectCliTitle": "PSQL-Befehl",
  "databases.connectCertPendingBody":
    "Ein öffentlich vertrauenswürdiges Zertifikat wird ausgestellt (meist wenige Minuten). Bis dahin verbindest du dich mit der CA aus der Karte {link} unter Info oder mit sslmode=require. Sobald es ausgestellt ist, braucht die externe URL keine CA, wie bei Render; öffne Verbinden erneut, um zu aktualisieren.",
  "databases.connectCertFailedBody":
    "Die Ausstellung des öffentlich vertrauenswürdigen Zertifikats dieser Datenbank ist fehlgeschlagen, und bex versucht es automatisch erneut. Der CA-Weg funktioniert in der Zwischenzeit: Verbinde dich mit der CA aus der Karte {link} unter Info oder mit sslmode=require.",
  "databases.datadogKeyLabel": "Datadog-API-Schlüssel",
  "databases.datadogKeyHelp":
    "Der API-Schlüssel, mit dem Metriken an Datadog gesendet werden. Ist er gesetzt, wird die Datadog-Überwachung aktiviert.",
  "databases.datadogSiteLabel": "Datadog-Region",
  "databases.datadogSiteHelp":
    "Der Regionsschlüssel, mit dem Metriken an Datadog gesendet werden.",
  "databases.datadogSiteDefault": "{site} (Standard)",
  "databases.datadogRecoveryHint":
    "Leer lassen, um Datadog-API-Schlüssel und -Region dieser Datenbank zu übernehmen.",
  "databases.datadogConfigured": "Konfiguriert",
  "databases.datadogNotConfigured": "Nicht konfiguriert",
  "databases.datadogAddTitle": "Datadog-API-Schlüssel hinzufügen",
  "databases.datadogAddBody":
    "Mit der Datadog-Integration erhalten Sie weitere Metriken zu Host und Festplatte der Postgres-Instanzen.",
  "databases.datadogReadDocs": "Dokumentation lesen",
  "databases.datadogKeyRequired": "Ein API-Schlüssel ist erforderlich",
  "databases.datadogKeyTooLong":
    "datadogAPIKey darf höchstens {max} Zeichen lang sein",
  "databases.datadogAddErrorTitle": "Fehler:",
  "databases.datadogAddError":
    "Beim Hinzufügen des Datadog-API-Schlüssels ist ein Fehler aufgetreten.",
  "databases.datadogAddWarning":
    "Für Datadog muss Ihre Postgres-Instanz neu gestartet werden, was zu einer kurzen Ausfallzeit führt. Auch Replikate werden neu gestartet.",
  "databases.datadogAddSubmit": "Datadog aktivieren",
  "databases.datadogRemoveTitle": "Datadog-API-Schlüssel entfernen",
  "databases.datadogRemoveBody":
    "Durch das Entfernen des Datadog-API-Schlüssels wird {restart}.",
  "databases.datadogRemoveRestart": "die Datenbank neu gestartet",
  "databases.datadogRemoved": "Datadog-API-Schlüssel entfernt.",
  "databases.datadogRemoveError":
    "Beim Entfernen des Datadog-API-Schlüssels ist ein Fehler aufgetreten.",
  "databases.replicaPrimary": "Primary",
  "databases.replicaPoolTooltip":
    "Replikate übernehmen die Einstellung der primären Datenbank. Ändern Sie den Primary, um dieses Replikat zu ändern.",
  "databases.replicaInstanceTitle": "Postgres-Instanz",
  "databases.replicaComputePlan": "Compute-Plan",
  "databases.replicaComputePlanNote":
    "Replikate folgen dem Compute-Plan ihrer primären Datenbank. Um ein Replikat hochzustufen, stufen Sie den Primary hoch.",
  "databases.replicaPlanNotice":
    "Replikate folgen dem Plan ihrer primären Datenbank. Um den Plan eines Replikats hochzustufen, {link}.",
  "databases.replicaPlanNoticeLink": "stufen Sie den Plan des Primary hoch",
  "databases.replicaRecoveryNotice":
    "Backups werden nur für primäre Datenbanken erstellt.",
  "databases.replicaDelete": "Replikat löschen",
  "databases.replicaDeleteTitle": "Lesereplikat {name} löschen?",
  "databases.replicaRestart": "Replikat neu starten",
  "databases.replicaRestartBody":
    "Ihr Replikat ist während des Neustarts einige Minuten nicht verfügbar.",
};

export default deDatabases;

const deWebhooks: Record<string, string> = {
  "webhooks.title": "Webhooks",
  "webhooks.description":
    "Sende signierte Ereignisbenachrichtigungen (Deployments, Pausierungen, Neustarts, Skalierung) an deine eigenen Endpunkte — ohne Polling. Das Signing Secret jedes Webhooks findest du in seinen Einstellungen.",
  "webhooks.colEndpoint": "Endpunkt",
  "webhooks.colEvents": "Ereignisse",
  "webhooks.colEnabled": "Aktiviert",
  "webhooks.colLatest": "Letzte Zustellung",
  "webhooks.searchEndpoints": "Webhooks suchen",
  "webhooks.searchEndpointsHelp": "Nach Name, Ziel oder Ereignis suchen",
  "webhooks.searchEndpointsEmpty": "Keine Webhooks passen zu deiner Suche.",
  "webhooks.emptyTitle": "Keine Webhooks",
  "webhooks.emptyBody":
    "Füge einen Endpunkt hinzu, um benachrichtigt zu werden, wenn deine Services deployt, neu gestartet oder skaliert werden.",
  "webhooks.forbiddenTitle": "Nicht autorisiert",
  "webhooks.forbiddenBody":
    "Du hast keine Berechtigung, die Webhooks dieses Workspace anzuzeigen.",
  "webhooks.errorTitle": "Webhooks konnten nicht geladen werden",
  "webhooks.errorBody": "Etwas ist schiefgelaufen. Bitte versuche es erneut.",
  "webhooks.proOnly":
    "Webhooks erfordern den Tarif Pro oder höher. Bestehende Endpunkte werden weiterhin beliefert.",
  "webhooks.create": "Webhook hinzufügen",
  "webhooks.createTitle": "Webhook hinzufügen",
  "webhooks.createDescription":
    "bex sendet per POST eine signierte JSON-Payload an diese URL, sobald ein abonniertes Ereignis eintritt.",
  "webhooks.createEnabledHelp":
    "Sofort mit der Zustellung beginnen. Du kannst ihn später in den Einstellungen aktivieren.",
  "webhooks.fieldName": "Name",
  "webhooks.fieldNamePlaceholder": "z. B. deploy-alerts-slack-bot",
  "webhooks.fieldUrl": "Endpunkt-URL",
  "webhooks.fieldEvents": "Zu sendende Ereignisse",
  "webhooks.eventsLoading": "Ereignistypen werden geladen…",
  "webhooks.eventsLoadError":
    "Ereignistypen konnten nicht geladen werden. Versuche es erneut, bevor du speicherst.",
  "webhooks.eventsRetry": "Ereignistypen erneut laden",
  "webhooks.eventsEmpty":
    "Derzeit sind keine abonnierbaren Ereignistypen verfügbar.",
  "webhooks.formUnavailableEvents":
    "Erstellen ist erst möglich, wenn die Ereignistypen geladen sind.",
  "webhooks.formErrorsSummary":
    "Korrigiere die markierten Felder und versuche es erneut.",
  "webhooks.validation.nameRequired": "Gib einen Webhook-Namen ein.",
  "webhooks.validation.nameDuplicate":
    "Ein Webhook mit diesem Namen existiert bereits.",
  "webhooks.validation.urlRequired": "Gib eine Endpunkt-URL ein.",
  "webhooks.validation.urlHTTPS":
    "Gib eine absolute HTTPS-URL ohne eingebettete Zugangsdaten ein.",
  "webhooks.validation.urlPublic":
    "Gib eine URL ein, die über das öffentliche Internet erreichbar ist. Private, Loopback- und Link-Local-Adressen können keine Webhooks empfangen.",
  "webhooks.validation.eventsRequired": "Wähle mindestens ein Ereignis aus.",
  "webhooks.validation.eventsInvalid":
    "Die Ereignisauswahl hat sich geändert. Lade den Katalog neu und wähle erneut.",
  "webhooks.errors.planLimit":
    "Webhooks sind im Tarif Pro und höher verfügbar. Dieser Workspace nutzt Hobby und kann daher keinen Endpunkt hinzufügen.",
  "webhooks.planGate":
    "Webhooks sind im Tarif Pro und höher verfügbar. Upgrade diesen Workspace, um einen Endpunkt hinzuzufügen.",
  "webhooks.errors.planFull":
    "Dieser Arbeitsbereich hat das Webhook-Limit für {plan} ({limit}) erreicht. Lösche einen Endpunkt, um einen weiteren hinzuzufügen.",
  "webhooks.errors.endpointLimit":
    "Dieser Workspace hat sein Limit an Webhook-Endpunkten erreicht.",
  "webhooks.errors.endpointDisabled":
    "Aktiviere diesen Endpunkt, bevor du eine Zustellung erneut sendest.",
  "webhooks.errors.deliveryPending":
    "Ein Zustellversuch ist bereits in der Warteschlange. Warte, bis er abgeschlossen ist.",
  "webhooks.errors.staleState":
    "Dieser Webhook wurde geändert oder entfernt. Aktualisiere die Seite und versuche es erneut.",
  "webhooks.manageRequired":
    "Du kannst diesen Webhook einsehen, aber nur Workspace-Manager können ihn ändern.",
  "webhooks.latestNever": "Nie gesendet",
  "webhooks.latestDelivered": "Erfolgreich",
  "webhooks.latestFailed": "Fehlgeschlagen",
  "webhooks.latestRetrying": "Neuer Versuch läuft",
  "webhooks.createCancel": "Abbrechen",
  "webhooks.createSubmit": "Webhook erstellen",
  "webhooks.createSuccess": "Webhook erstellt",
  "webhooks.createError": "Der Webhook konnte nicht erstellt werden",
  "webhooks.copy": "Signing Secret kopieren",
  "webhooks.copied": "Secret in die Zwischenablage kopiert",
  "webhooks.copyError":
    "Kopieren fehlgeschlagen — markiere den Text und kopiere ihn manuell",
  "webhooks.toggle": "Aktiviert",
  "webhooks.enableSuccess": "{name} aktiviert",
  "webhooks.disableSuccess": "{name} deaktiviert",
  "webhooks.toggleError": "{name} konnte nicht aktualisiert werden",
  "webhooks.delete": "Löschen",
  "webhooks.deleteConfirmTitle": "{name} löschen?",
  "webhooks.deleteConfirmBody":
    "An diesen Endpunkt werden keine weiteren Ereignisse gesendet und sein Zustellverlauf wird entfernt.",
  "webhooks.deleteCancel": "Abbrechen",
  "webhooks.deleteSuccess": "{name} gelöscht",
  "webhooks.deleteError": "{name} konnte nicht gelöscht werden",
  "webhooks.history": "Zustellverlauf",
  "webhooks.historyTitle": "Zustellungen — {name}",
  "webhooks.historyBody":
    "Jedes an diesen Endpunkt gesendete Ereignis, neueste zuerst. Fehlgeschlagene Zustellungen werden mit exponentiellem Backoff wiederholt; bei wiederholtem Fehlschlagen wird der Endpunkt deaktiviert.",
  "webhooks.historyEmptyTitle": "Noch keine Zustellungen",
  "webhooks.historyEmptyBody":
    "Löse ein abonniertes Ereignis aus — zum Beispiel ein Deployment —, um es hier zu sehen.",
  "webhooks.historyFilteredEmptySuccessfulTitle":
    "Keine erfolgreichen Zustellungen",
  "webhooks.historyFilteredEmptyFailedTitle":
    "Keine fehlgeschlagenen Zustellungen",
  "webhooks.historyFilteredEmptyRangeTitle":
    "Keine Zustellungen in diesem Zeitraum",
  "webhooks.historyFilteredEmptyBody":
    "Andere Zustellungen passen möglicherweise zu einem anderen Status oder Zeitraum.",
  "webhooks.historyClearFilters": "Filter zurücksetzen",
  "webhooks.historyErrorTitle": "Zustellungen konnten nicht geladen werden",
  "webhooks.historyErrorBody":
    "Etwas ist schiefgelaufen. Bitte versuche es erneut.",
  "webhooks.colEvent": "Ereignis",
  "webhooks.colService": "Service",
  "webhooks.serviceDeleted": "(gelöscht)",
  "webhooks.colStatus": "Status",
  "webhooks.colAttempts": "Versuch",
  "webhooks.colResponse": "Antwort",
  "webhooks.colWhen": "Zeitpunkt",
  "webhooks.colActions": "Aktionen",
  "webhooks.status.pending": "Ausstehend",
  "webhooks.status.delivered": "Zugestellt",
  "webhooks.status.failed": "Fehlgeschlagen",
  "webhooks.httpStatus": "HTTP {status}",
  "webhooks.openSourceEvent": "{label} — Quell-Ereignis {id} öffnen",
  "webhooks.requestPayload": "Request-Payload",
  "webhooks.endpointResponse": "Antwort des Endpunkts",
  "webhooks.noRequestEvidence": "Keine Request-Daten verfügbar.",
  "webhooks.noResponseEvidence": "Es wurde keine Antwort aufgezeichnet.",
  "webhooks.attemptIdentity": "Versuch {attemptId} · Quellereignis {eventId}",
  "webhooks.parentDeliveryStatus": "Benachrichtigungsstatus: {status}",
  "webhooks.retryScheduled": "Nächster automatischer Versuch: {date}",
  "webhooks.resend": "Erneut senden",
  "webhooks.resending": "Wird erneut gesendet…",
  "webhooks.resendConfirmTitle": "Diesen Webhook erneut senden?",
  "webhooks.resendConfirmBody":
    "Dadurch wird ein neuer signierter Versuch mit demselben Quellereignis und derselben Request-Payload eingereiht.",
  "webhooks.resendCancel": "Abbrechen",
  "webhooks.resendSuccess": "Erneutes Senden des Webhooks eingereiht",
  "webhooks.resendError": "Dieser Webhook konnte nicht erneut gesendet werden",
  "webhooks.loadMore": "Mehr laden",
  "webhooks.selectedCount_one": "{count} Ereignis ausgewählt",
  "webhooks.selectedCount_other": "{count} Ereignisse ausgewählt",
  "webhooks.searchEvents": "Nach Ereignissen suchen",
  "webhooks.searchNoMatches": "Keine Ereignisse passen zu deiner Suche",
  "webhooks.allEvents": "Alle Ereignisse",
  "webhooks.groupToggle": "{group}-Ereignisse ein- oder ausklappen",
  "webhooks.group.deploy": "Deployment",
  "webhooks.group.autoDeploy": "Auto-Deploy",
  "webhooks.group.serviceAvailability": "Service-Verfügbarkeit",
  "webhooks.group.scaling": "Skalierung",
  "webhooks.group.cronJobRun": "Cron-Job-Ausführung",
  "webhooks.group.maintenance": "Wartung",
  "webhooks.group.maintenanceMode": "Wartungsmodus",
  "webhooks.group.disk": "Disk",
  "webhooks.group.postgres": "Postgres",
  "webhooks.group.keyValue": "Key Value",
  "webhooks.group.suspension": "Pausierung",
  "webhooks.group.agentSession": "Cloud-Agents",
  "webhooks.group.other": "Sonstige",
  "webhooks.event.deploy_started": "Deployment gestartet",
  "webhooks.event.branch_deleted": "Branch gelöscht",
  "webhooks.event.build_started": "Build gestartet",
  "webhooks.event.build_ended": "Build beendet",
  "webhooks.event.pre_deploy_started": "Pre-Deploy gestartet",
  "webhooks.event.pre_deploy_ended": "Pre-Deploy beendet",
  "webhooks.event.job_run_ended": "Job-Ausführung beendet",
  "webhooks.event.auto_deploy_enabled": "Auto-Deploy aktiviert",
  "webhooks.event.auto_deploy_disabled": "Auto-Deploy deaktiviert",
  "webhooks.event.deploy_ended": "Deployment beendet",
  "webhooks.event.zero_downtime_redeploy_started":
    "Unterbrechungsfreies Redeployment gestartet",
  "webhooks.event.zero_downtime_redeploy_ended":
    "Unterbrechungsfreies Redeployment beendet",
  "webhooks.event.image_pull_failed": "Image-Pull fehlgeschlagen",
  "webhooks.event.artifact_fetch_failed": "Artefaktabruf fehlgeschlagen",
  "webhooks.event.artifact_source_changed": "Build-Quelle geändert",
  "webhooks.event.pipeline_minutes_exhausted": "Pipeline-Minuten aufgebraucht",
  "webhooks.event.edge_cache_enabled": "Edge-Cache aktiviert",
  "webhooks.event.edge_cache_disabled": "Edge-Cache deaktiviert",
  "webhooks.event.edge_cache_purged": "Edge-Cache geleert",
  "webhooks.event.commit_ignored": "Commit ignoriert",
  "webhooks.event.server_failed": "Server fehlgeschlagen",
  "webhooks.event.server_hardware_failure": "Server-Hardwareausfall",
  "webhooks.event.server_available": "Server verfügbar",
  "webhooks.event.autoscaling_started": "Autoscaling gestartet",
  "webhooks.event.autoscaling_ended": "Autoscaling beendet",
  "webhooks.event.branch_changed": "Branch geändert",
  "webhooks.event.cron_job_run_started": "Cron-Job-Ausführung gestartet",
  "webhooks.event.cron_job_run_ended": "Cron-Job-Ausführung beendet",
  "webhooks.event.maintenance_started": "Wartung gestartet",
  "webhooks.event.maintenance_ended": "Wartung beendet",
  "webhooks.event.maintenance_mode_enabled": "Wartungsmodus aktiviert",
  "webhooks.event.maintenance_mode_uri_updated":
    "Wartungsmodus-URI aktualisiert",
  "webhooks.event.disk_created": "Disk erstellt",
  "webhooks.event.disk_updated": "Disk aktualisiert",
  "webhooks.event.disk_deleted": "Disk gelöscht",
  "webhooks.event.disk_snapshot_restored": "Disk-Snapshot wiederhergestellt",
  "webhooks.event.postgres_created": "Postgres erstellt",
  "webhooks.event.postgres_restarted": "Postgres neu gestartet",
  "webhooks.event.postgres_credentials_created":
    "Postgres-Zugangsdaten erstellt",
  "webhooks.event.postgres_credentials_deleted":
    "Postgres-Zugangsdaten gelöscht",
  "webhooks.event.postgres_backup_started": "Postgres-Backup gestartet",
  "webhooks.event.postgres_available": "Postgres verfügbar",
  "webhooks.event.postgres_unavailable": "Postgres nicht verfügbar",
  "webhooks.event.postgres_ha_status_changed":
    "Postgres-Hochverfügbarkeit geändert",
  "webhooks.event.postgres_cluster_leader_changed":
    "Postgres-Cluster-Leader geändert",
  "webhooks.event.workflow_version_ended": "Workflow-Version beendet",
  "webhooks.event.postgres_connection_pool_changed":
    "Postgres-Connection-Pool-Konfiguration geändert",
  "webhooks.event.postgres_connection_pool_enabled_changed":
    "Postgres-Connection-Pool geändert",
  "webhooks.event.postgres_disk_size_changed": "Postgres-Disk-Größe geändert",
  "webhooks.event.postgres_disk_autoscaling_enabled_changed":
    "Postgres-Disk-Autoscaling geändert",
  "webhooks.event.postgres_read_replicas_changed":
    "Postgres-Lesereplikate geändert",
  "webhooks.event.postgres_read_replica_stale":
    "Postgres-Lesereplikat veraltet",
  "webhooks.event.postgres_backup_completed": "Postgres-Backup abgeschlossen",
  "webhooks.event.postgres_backup_failed": "Postgres-Backup fehlgeschlagen",
  "webhooks.event.postgres_pitr_checkpoint_started":
    "Postgres-PITR-Checkpoint gestartet",
  "webhooks.event.postgres_pitr_checkpoint_completed":
    "Postgres-PITR-Checkpoint abgeschlossen",
  "webhooks.event.postgres_pitr_checkpoint_failed":
    "Postgres-PITR-Checkpoint fehlgeschlagen",
  "webhooks.event.postgres_wal_archive_failed":
    "Postgres-WAL-Archivierung fehlgeschlagen",
  "webhooks.event.postgres_restore_succeeded":
    "Postgres-Wiederherstellung erfolgreich",
  "webhooks.event.postgres_restore_failed":
    "Postgres-Wiederherstellung fehlgeschlagen",
  "webhooks.event.postgres_upgrade_started": "Postgres-Upgrade gestartet",
  "webhooks.event.postgres_upgrade_succeeded": "Postgres-Upgrade erfolgreich",
  "webhooks.event.postgres_upgrade_failed": "Postgres-Upgrade fehlgeschlagen",
  "webhooks.event.key_value_available": "Key Value verfügbar",
  "webhooks.event.key_value_unhealthy": "Key Value fehlerhaft",
  "webhooks.event.key_value_config_restart":
    "Key Value wegen Konfigurationsänderung neu gestartet",
  "webhooks.event.service_suspended": "Service pausiert",
  "webhooks.event.service_resumed": "Service fortgesetzt",
  "webhooks.event.service_hibernated": "Service ist eingeschlafen",
  "webhooks.event.service_woken": "Service ist aufgewacht",
  "webhooks.event.agent_session_turn_succeeded":
    "Agent-Sitzungsrunde erfolgreich",
  "webhooks.event.agent_session_turn_failed":
    "Agent-Sitzungsrunde fehlgeschlagen",
  "webhooks.event.agent_session_needs_input": "Agent-Sitzung benötigt Eingabe",
  "webhooks.event.service_moved": "Service verschoben",
  "webhooks.event.server_restarted": "Server neu gestartet",
  "webhooks.event.instance_count_changed": "Instanzanzahl geändert",
  "webhooks.event.autoscaling_config_changed":
    "Autoscaling-Konfiguration geändert",
  "webhooks.event.plan_changed": "Tarif geändert",
  "webhooks.newTitle": "Neuen Webhook erstellen",
  "webhooks.newMenuLabel": "Neuer Webhook",
  "webhooks.backToList": "Zurück zu den Webhooks",
  "webhooks.fieldNameHelp": "Ein eindeutiger Name für diesen Webhook.",
  "webhooks.fieldUrlHelp":
    "bex sendet jede Benachrichtigung als POST-Request an diese URL.",
  "webhooks.fieldUrlPlaceholder": "https://example.com/webhooks/bex",
  "webhooks.fieldEventsHelp":
    "Wähle, welche Ereignisse in deinem Workspace eine Webhook-Benachrichtigung auslösen.",
  "webhooks.detailKicker": "Webhook",
  "webhooks.idLabel": "Webhook-ID:",
  "webhooks.copyId": "Webhook-ID kopieren",
  "webhooks.copyUrl": "Endpunkt-URL kopieren",
  "webhooks.copiedGeneric": "In die Zwischenablage kopiert",
  "webhooks.showMore": "{count} weitere anzeigen",
  "webhooks.showLess": "Weniger anzeigen",
  "webhooks.createdByOn": "Erstellt von {creator} am {date}",
  "webhooks.createdOn": "Erstellt am {date}",
  "webhooks.tabActivity": "Aktivität",
  "webhooks.tabSettings": "Einstellungen",
  "webhooks.recentDeliveries": "Letzte Zustellungen",
  "webhooks.recentDeliveriesHint":
    "Jede Zeile ist ein Zustellversuch. Neue Versuche erscheinen automatisch, solange dieser Tab sichtbar ist.",
  "webhooks.refresh": "Aktualisieren",
  "webhooks.filterAll": "Alle",
  "webhooks.filterSuccessful": "Erfolgreich",
  "webhooks.filterFailed": "Fehlgeschlagen",
  "webhooks.sentAfter": "Gesendet nach",
  "webhooks.sentBefore": "Gesendet vor",
  "webhooks.destinationBlocked": "Ziel nicht erlaubt",
  "webhooks.destinationUnreachableNotice":
    "Diese Adresse ist aus dem Internet nicht erreichbar, daher schlägt jede Zustellung dorthin fehl. Verwende eine öffentliche HTTPS-Adresse.",
  "webhooks.transportError": "Transportfehler",
  "webhooks.enabledBadge": "Aktiviert",
  "webhooks.disabledBadge": "Deaktiviert",
  "webhooks.view": "Webhook anzeigen",
  "webhooks.settingsGeneral": "Allgemein",
  "webhooks.disabledReasonAuto":
    "Nach wiederholten Zustellfehlern automatisch deaktiviert.",
  "webhooks.settingsStatus": "Status",
  "webhooks.settingsStatusHelp":
    "Deaktivierte Webhooks senden keine Benachrichtigungen.",
  "webhooks.settingsEvents": "Abonnierte Ereignisse",
  "webhooks.saveChanges": "Änderungen speichern",
  "webhooks.updateSuccess": "Webhook aktualisiert",
  "webhooks.updateError": "Der Webhook konnte nicht aktualisiert werden",
  "webhooks.secretLabel": "Signing Secret",
  "webhooks.secretHelp":
    "Ein Token zum Signieren und Verifizieren von Request-Payloads. Nur Workspace-Admins können es sehen.",
  "webhooks.secretShow": "Secret anzeigen",
  "webhooks.secretHide": "Secret ausblenden",
  "webhooks.secretLoadError": "Das Signing Secret konnte nicht geladen werden.",
  "webhooks.deleteSection": "Webhook löschen",
  "webhooks.deleteTypeToConfirm": "Gib zur Bestätigung unten {command} ein.",
  "webhooks.deleteCommandLabel": "Bestätigung",
};

export default deWebhooks;

const deNotifications: Record<string, string> = {
  "notifications.pageDescription":
    "Wähle, welche Ereignisse dich wo erreichen: per E-Mail, in der bex-Mobile-App oder in diesem Browser.",
  "notifications.emailTitle": "E-Mail",
  "notifications.sectionNavigation": "Benachrichtigungsbereiche",
  "notifications.title": "Benachrichtigungen",
  "notifications.description":
    "Lass dir eine E-Mail schicken, wenn ein Deployment eines deiner Services fehlschlägt und wenn zur Laufzeit etwas fehlschlägt. Das sind deine eigenen Einstellungen — jedes Workspace-Mitglied legt sie unabhängig fest.",
  "notifications.deployFailed": "Fehler",
  "notifications.deployFailedHint":
    "Schick mir eine E-Mail, wenn ein Deployment fehlschlägt, ein Service fehlerhaft wird, ein Cron-Lauf fehlschlägt, ein Image-Pull fehlschlägt oder eine Blueprint-Synchronisierung fehlschlägt.",
  "notifications.errorTitle":
    "Benachrichtigungseinstellungen konnten nicht geladen werden",
  "notifications.errorBody":
    "Etwas ist schiefgelaufen. Bitte versuche es erneut.",
  "notifications.updateError":
    "Deine Einstellung konnte nicht gespeichert werden",
  "notifications.pushTitle": "Mobile Push",
  "notifications.bexExtension": "bex-Erweiterung",
  "notifications.pushDescription":
    "Steuere bex-Mobilbenachrichtigungen, Dringlichkeit, Zustellzeiten und Ausnahmen für einzelne Services. Die E-Mail-Einstellungen oben bleiben unverändert.",
  "notifications.pushEnabled": "Mobile Push aktivieren",
  "notifications.pushEnabledHint":
    "Sende Warnungen an deine registrierten bex-Mobilgeräte.",
  "notifications.pushUnavailable":
    "Push-Zustellung ist auf diesem bex-Server nicht konfiguriert",
  "notifications.pushUnavailableHint":
    "Du kannst die Richtlinie schon jetzt vorbereiten und speichern, aber registrierte Geräte erhalten erst Benachrichtigungen, wenn ein Operator den Push-Anbieter konfiguriert.",
  "notifications.webPushTitle": "Browser-Benachrichtigungen",
  "notifications.webPushDescription":
    "Erhalte dieselben Warnungen in diesem Browser. Ereignisfilter und Ruhezeiten sind die, die du unter Mobile Push festlegst — es gibt keine zweite Richtlinie.",
  "notifications.webPushUnsupported":
    "Dieser Browser unterstützt kein Web-Push.",
  "notifications.webPushUnconfigured":
    "Dieser bex-Server hat Browser-Push nicht aktiviert.",
  "notifications.webPushDenied":
    "Benachrichtigungen sind für diese Website blockiert. Erlaube sie in den Browser-Einstellungen und versuche es dann erneut.",
  "notifications.webPushError":
    "Browser-Benachrichtigungen konnten nicht aktualisiert werden. Versuche es erneut.",
  "notifications.webPushResumeRefused":
    "Browser-Benachrichtigungen wurden bei der Anmeldung nicht wieder aktiviert.",
  "notifications.webPushOn":
    "Dieser Browser erhält die Warnungen dieses Workspace.",
  "notifications.webPushOff":
    "Dieser Browser erhält die Warnungen dieses Workspace nicht.",
  "notifications.webPushEnable": "In diesem Browser aktivieren",
  "notifications.webPushDisable": "In diesem Browser deaktivieren",
  "notifications.pushEvents": "Ereignisfilter",
  "notifications.pushEventsHint":
    "Nur ausgewählte Ereignistypen ab der Mindest-Dringlichkeit können eine Push-Benachrichtigung auslösen.",
  "notifications.pushEventNotSentYet":
    "Noch nicht gesendet: Dieses Ereignis wird derzeit von nichts gesendet.",
  "notifications.pushEventNotSentYetShort": "Noch nicht gesendet",
  "notifications.pushEventFiltered":
    "Kein Push, solange die Mindest-Dringlichkeit {minimum} ist.",
  "notifications.pushFilteredTitle":
    "Einige ausgewählte Ereignisse lösen keinen Push aus",
  "notifications.pushFilteredEvent":
    "{event} ist {urgency} und löst keinen Push aus, solange die Mindest-Dringlichkeit {minimum} ist.",
  "notifications.pushFilteredServiceEvent":
    "{service}: {event} ist {urgency} und löst keinen Push aus, solange die Mindest-Dringlichkeit dieses Service {minimum} ist.",
  "notifications.pushOverrideFiltered_one":
    "{count} ausgewähltes Ereignis löst für diesen Service keinen Push aus, solange seine Mindest-Dringlichkeit {minimum} ist.",
  "notifications.pushOverrideFiltered_other":
    "{count} ausgewählte Ereignisse lösen für diesen Service keinen Push aus, solange seine Mindest-Dringlichkeit {minimum} ist.",
  "notifications.pushEventDeployFailed": "Deployment fehlgeschlagen",
  "notifications.pushEventServerFailed": "Service abgestürzt",
  "notifications.pushEventCronFailed": "Cron-Lauf fehlgeschlagen",
  "notifications.pushEventDeployStarted": "Deployment gestartet",
  "notifications.pushEventDeploySucceeded": "Deployment erfolgreich",
  "notifications.pushEventServerAvailable": "Service wiederhergestellt",
  "notifications.pushEventServiceSuspended": "Service pausiert",
  "notifications.pushEventServiceResumed": "Service fortgesetzt",
  "notifications.pushEventAgentNeedsDecision":
    "Agent braucht eine Entscheidung",
  "notifications.pushEventAgentPrReady": "Agent-PR bereit",
  "notifications.pushEventAgentFailed": "Agent-Sitzung fehlgeschlagen",
  "notifications.pushEventAgentAutomationPaused": "Automatisierung pausiert",
  "notifications.pushEventPostgresUnavailable": "Datenbank nicht verfügbar",
  "notifications.pushEventPostgresAvailable": "Datenbank wiederhergestellt",
  "notifications.pushEventKeyValueUnhealthy": "Key Value fehlerhaft",
  "notifications.pushEventKeyValueAvailable": "Key Value wiederhergestellt",
  "notifications.pushEventPostgresBackupFailed":
    "Datenbank-Backup fehlgeschlagen",
  "notifications.pushEventPostgresRestoreFailed":
    "Datenbank-Wiederherstellung fehlgeschlagen",
  "notifications.pushEventPostgresUpgradeFailed":
    "Datenbank-Upgrade fehlgeschlagen",
  "notifications.pushMinimumUrgency": "Mindest-Dringlichkeit",
  "notifications.pushUrgencyRoutine": "Routine",
  "notifications.pushUrgencyImportant": "Wichtig",
  "notifications.pushUrgencyCritical": "Kritisch",
  "notifications.pushTimezone": "IANA-Zeitzone",
  "notifications.pushTimezonePlaceholder": "America/Los_Angeles",
  "notifications.pushMaxDeferral": "Max. Verzögerung (Stunden)",
  "notifications.pushWorkingHours": "Arbeitszeiten",
  "notifications.pushWorkingHoursHint":
    "Wenn festgelegt, warten nicht kritische Warnungen bis zu einem dieser Zeiträume.",
  "notifications.pushQuietHours": "Ruhezeiten",
  "notifications.pushQuietHoursHint":
    "Nicht kritische Warnungen warten, solange ein Ruhezeitraum aktiv ist.",
  "notifications.weekdayMonday": "Mo",
  "notifications.weekdayTuesday": "Di",
  "notifications.weekdayWednesday": "Mi",
  "notifications.weekdayThursday": "Do",
  "notifications.weekdayFriday": "Fr",
  "notifications.weekdaySaturday": "Sa",
  "notifications.weekdaySunday": "So",
  "notifications.pushRangeStart": "Beginn des Zeitraums",
  "notifications.pushRangeEnd": "Ende des Zeitraums",
  "notifications.pushRemoveRange": "Zeitraum entfernen",
  "notifications.pushAddRange": "Zeitraum hinzufügen",
  "notifications.pushOverrides": "Ausnahmen pro Service",
  "notifications.pushOverridesHint":
    "Nicht angegebene Felder übernehmen die obigen Einstellungen; eine ausdrücklich leere Ereignisliste schaltet diesen Service stumm.",
  "notifications.pushRemoveOverride": "Service-Ausnahme entfernen",
  "notifications.pushOverrideEnabled": "Zustellung",
  "notifications.pushInherit": "Übernehmen",
  "notifications.pushOn": "An",
  "notifications.pushOff": "Aus",
  "notifications.pushExactEvents":
    "Mit einer eigenen Ereignisliste überschreiben",
  "notifications.pushAddOverride": "Service-Ausnahme hinzufügen…",
  "notifications.pushSave": "Push-Einstellungen speichern",
  "notifications.pushUnsaved": "Nicht gespeicherte Änderungen",
  "notifications.pushDiscardTitle":
    "Änderungen an den Push-Einstellungen verwerfen?",
  "notifications.pushDiscardBody":
    "Diese Änderungen wurden nicht gespeichert und gehen verloren, wenn du die Seite verlässt.",
  "notifications.pushKeepEditing": "Weiter bearbeiten",
  "notifications.pushDiscard": "Verwerfen und verlassen",
  "notifications.pushSaved": "Push-Einstellungen gespeichert",
  "notifications.pushUpdateError":
    "Push-Einstellungen konnten nicht gespeichert werden",
  "notifications.pushErrorTitle":
    "Push-Einstellungen konnten nicht geladen werden",
  "notifications.pushInvalidTimezone":
    "Gib eine gültige IANA-Zeitzone ein, z. B. America/Los_Angeles.",
  "notifications.pushInvalidDeferral":
    "Die maximale Verzögerung muss zwischen 0,5 und 168 Stunden liegen.",
  "notifications.pushInvalidEvents":
    "Der Ereignisfilter enthält einen nicht unterstützten Wert.",
  "notifications.pushInvalidUrgency": "Wähle eine gültige Dringlichkeit.",
  "notifications.pushInvalidRange":
    "Jeder Zeitraum braucht Wochentage, gültige Start- und Endzeiten und unterschiedliche Endpunkte.",
  "notifications.pushTooManyRules":
    "Es gibt zu viele Zeitplan-Zeiträume oder Service-Ausnahmen.",
  "notifications.pushInvalidService":
    "Service-Ausnahmen müssen eindeutig sein und auf einen gültigen Service verweisen.",
  "notifications.pushEmptyOverride":
    "Jede Service-Ausnahme muss Zustellung, Dringlichkeit oder Ereignisse ändern.",
  "notifications.workspaceTitle": "Benachrichtigungen",
  "notifications.workspaceDescription":
    "Standardwerte für jeden Service. Ein Service kann sie in seinen Einstellungen überschreiben.",
  "notifications.workspaceReadOnly":
    "Nur Workspace-Admins können diese Standardwerte ändern.",
  "notifications.workspaceEmailLabel": "E-Mail-Benachrichtigungen",
  "notifications.workspaceEmailHint":
    "Bei „Aus“ werden keine Benachrichtigungs-E-Mails gesendet, unabhängig von der Einstellung eines Service.",
  "notifications.slackLabel": "Slack",
  "notifications.slackHint":
    "Benachrichtigungen dieses Workspace in einem Slack-Kanal veröffentlichen.",
  "notifications.slackConnectedHint":
    "Veröffentlicht in #{channel} bei {team}.",
  "notifications.slackBrokenHint":
    "Slack hat die letzte Nachricht an #{channel} bei {team} abgelehnt. Verbinde Slack erneut, um fortzufahren.",
  "notifications.slackConnect": "Slack verbinden",
  "notifications.slackReconnect": "Erneut verbinden",
  "notifications.slackDisconnect": "Trennen",
  "notifications.slackDisconnectTitle": "Slack trennen?",
  "notifications.slackDisconnectBody":
    "Benachrichtigungen werden nicht mehr in #{channel} veröffentlicht, und bex löscht den gespeicherten Webhook.",
  "notifications.slackDisconnectCancel": "Abbrechen",
  "notifications.slackDisconnected": "Slack getrennt",
  "notifications.slackConnectFailed":
    "Die Slack-Verbindung konnte nicht gestartet werden. Versuche es erneut.",
  "notifications.slackDisconnectFailed":
    "Slack konnte nicht getrennt werden. Versuche es erneut.",
  "notifications.slackResultConnected": "Slack ist verbunden.",
  "notifications.slackResultDismiss": "Schließen",
  "notifications.slackErrorRestart":
    "Dieser Slack-Link ist abgelaufen, wurde bereits verwendet oder wurde von einem anderen Benutzer gestartet. Starte erneut mit „Slack verbinden“.",
  "notifications.slackErrorNotAdmin":
    "Nur Workspace-Admins können Slack verbinden.",
  "notifications.slackErrorLoginRequired":
    "Melde dich erneut bei bex mit einer Anmeldemethode an, die dieser Workspace zulässt, und starte dann erneut mit „Slack verbinden“.",
  "notifications.slackErrorDeclined":
    "Slack hat die Autorisierung nicht abgeschlossen.",
  "notifications.slackErrorFailed":
    "Slack konnte nicht verbunden werden. Versuche es erneut.",
  "notifications.workspaceLevelLabel":
    "Standard-Benachrichtigungen für Services",
  "notifications.workspaceLevelHint":
    "Was Services mit dem Workspace-Standard senden.",
  "notifications.levelAll": "Alle Benachrichtigungen",
  "notifications.levelAllHint":
    "Fehler sowie Start und Live-Gang von Deployments und Wiederherstellungen.",
  "notifications.levelFailure": "Nur Fehlerbenachrichtigungen",
  "notifications.levelFailureHint":
    "Fehlgeschlagene Deployments, fehlerhafte Services, fehlgeschlagene Cron-Läufe, volle Disks.",
  "notifications.levelNone": "Keine",
  "notifications.levelNoneHint":
    "Für diese Services keine Benachrichtigungen senden.",
  "notifications.workspaceSave": "Speichern",
  "notifications.workspaceSaved": "Benachrichtigungs-Standardwerte gespeichert",
  "notifications.workspaceSaveFailed":
    "Die Benachrichtigungs-Standardwerte konnten nicht gespeichert werden. Versuche es erneut.",
  "notifications.workspaceLoadFailed":
    "Die Benachrichtigungs-Standardwerte des Workspace konnten nicht geladen werden.",
  "notifications.workspaceRetry": "Erneut versuchen",
  "notifications.overridesTitle": "Benachrichtigungs-Ausnahmen",
  "notifications.overridesDescription":
    "Services mit einer eigenen Benachrichtigungseinstellung, die anstelle des Workspace-Standards gilt.",
  "notifications.overridesEmpty":
    "Kein Service überschreibt den Workspace-Standard.",
  "notifications.overridesError":
    "Die Services, die den Standard überschreiben, konnten nicht geladen werden.",
};

export default deNotifications;

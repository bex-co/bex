const deServices: Record<string, string> = {
  "services.protectedConfirmationTitle": "Bestätigung für geschützte Umgebung",
  "services.protectedConfirmationBody":
    "„{name}“ gehört zu einer geschützten Umgebung. Gib den exakten sudo-Befehl ein, den bex-api zurückgegeben hat, um fortzufahren.",
  "services.protectedConfirmationPrompt":
    "Gib unten {phrase} zur Bestätigung ein.",
  "services.connect": "Verbinden",
  "services.connectSSH": "SSH",
  "services.openBrowserTerminal": "Browser-Terminal öffnen",
  "services.connectInternal": "Intern",
  "services.connectInternalLead":
    "Alle deine bex-Services in diesem Workspace können über ihr privates Netzwerk intern kommunizieren, außer eine Umgebung blockiert den Datenverkehr über ihre Grenze.",
  "services.connectInternalFreeNote":
    "Kostenlose Web Services können keinen privaten Netzwerkverkehr empfangen. Upgrade deinen Tarif, um die interne Adresse zu nutzen.",
  "services.headerServiceAddress": "Service-Adresse",
  "services.openPorts": "Offene Ports",
  "services.openPortsPrimary": "primär",
  "services.internalCopy": "Interne Adresse kopieren",
  "services.internalCopied": "Interne Adresse kopiert",
  "services.internalCopyError": "Interne Adresse konnte nicht kopiert werden",
  "services.sshCopy": "SSH-Befehl kopieren",
  "services.sshCopied": "SSH-Befehl kopiert",
  "services.sshCopyError": "SSH-Befehl konnte nicht kopiert werden",
  "services.sshUnavailable": "SSH ist nicht verfügbar",
  "services.sshUnavailableHint":
    "SSH erfordert einen laufenden kostenpflichtigen Web Service, Private Service oder Background Worker und ein aktives Gateway.",
  "services.sshUnavailableSuspended":
    "Dieser Service ist pausiert. Setze ihn fort, um dich per SSH zu verbinden.",
  "services.sshUnavailableSuspendedFree":
    "Dieser Service ist pausiert, und SSH erfordert einen kostenpflichtigen Compute-Plan. Durch das Fortsetzen wird der Traffic wiederhergestellt; kostenlose Services enthalten weiterhin keinen Shell-Zugriff.",
  "services.sshUnavailableSuspendedUnpaid":
    "Dieser Service ist pausiert, und SSH erfordert einen kostenpflichtigen Compute-Plan. Durch das Fortsetzen wird der Traffic wiederhergestellt; Shell-Zugriff erfordert weiterhin einen kostenpflichtigen Compute-Plan.",
  "services.sshUnavailableFree":
    "SSH erfordert einen kostenpflichtigen Compute-Plan. Kostenlose Services enthalten keinen Shell-Zugriff.",
  "services.sshUnavailablePendingPaidPlan":
    "SSH erfordert einen kostenpflichtigen Compute-Plan, und dieser Service läuft noch auf Free. Deploye ihn, um seinen gespeicherten Compute-Plan anzuwenden.",
  "services.sshUnavailableApplyingPaidPlan":
    "SSH erfordert einen kostenpflichtigen Compute-Plan, und dieser Service läuft noch auf Free. Sein gespeicherter Compute-Plan wird wirksam, sobald das aktuelle Deployment abgeschlossen ist.",
  "services.sshRemedyResume": "Service fortsetzen",
  "services.sshRemedyChangePlan": "Compute-Plan ändern",
  "services.shellDescription":
    "Öffne von deinem Terminal aus eine Shell auf einer laufenden Service-Instanz.",
  "services.upgradeShellTitle": "Shell-Zugriff aktivieren",
  "services.upgradeDiskTitle": "Disk-Zugriff aktivieren",
  "services.upgradeDescription":
    "Upgrade deine Instanz und hol mehr aus bex heraus.",
  "services.upgradeShellUnsupported":
    "Shell wird für kostenlose Compute-Pläne nicht unterstützt.",
  "services.upgradeDiskUnsupported":
    "Disks werden für kostenlose Compute-Pläne nicht unterstützt.",
  "services.upgradeBody":
    "{unsupported} Ein Upgrade auf den Compute-Plan {plan} enthält außerdem:",
  "services.upgradeIncludesZeroDowntime": "Keine Ausfallzeit",
  "services.upgradeIncludesShell": "Web Shell und SSH-Zugriff",
  "services.upgradeIncludesDisks": "Persistente Disks",
  "services.upgradeIncludesScaling": "Skalierung",
  "services.upgradeReview": "Upgrade-Optionen ansehen",
  "services.upgradeBadgeNotice": "{link}, um diese Funktion zu nutzen.",
  "services.upgradeBadgeLink": "Upgrade deinen Compute-Plan",
  "services.shellSampleWelcome": "Willkommen bei bex Shell.",
  "services.shellSampleIntro":
    "Das kannst du mit der Shell zum Beispiel machen:",
  "services.shellSampleInteract": "Aus der Ferne mit deinem Service arbeiten",
  "services.shellSampleCareful":
    "Vorsicht, Astronaut! Du bist jetzt in einer laufenden Produktionsumgebung.",
  "services.shellManageKeys": "Öffentliche SSH-Schlüssel verwalten",
  "services.shellUnavailableTitle": "Shell-Zugriff ist nicht verfügbar",
  "services.shellUnavailableBody":
    "Shell-Zugriff erfordert einen laufenden kostenpflichtigen Web Service, Private Service oder Background Worker und ein aktives SSH-Gateway.",
  "services.shellWebTitle": "Web Shell",
  "services.shellHeaderCommand": "SSH-Befehl:",
  "services.shellHeaderWithoutSsh":
    "Führe Befehle in deinem Service aus, ohne SSH einzurichten.",
  "services.shellHeaderNeedsKey": "{intro} Um SSH verfügbar zu machen, {link}",
  "services.shellHeaderAddKeyLink":
    "füge einen öffentlichen SSH-Schlüssel hinzu.",
  "services.shellHeaderRedeploy":
    "{intro} Deploye deinen Service erneut, um den {link}-Zugriff zu aktivieren.",
  "services.shellHeaderCronRedeploy":
    "{intro} Deploye deinen Cron Job erneut, um den Shell-Zugriff zu aktivieren.",
  "services.shellHeaderOffline":
    "{intro} Du kannst dich nur per {link} mit einem laufenden Service verbinden. Dein Service läuft derzeit nicht.",
  "services.shellNoRunningInstance":
    "Der Service hat noch keine laufende Instanz.",
  "services.shellConnecting": "Verbindung wird hergestellt…",
  "services.shellStillConnecting": "Verbindung wird weiterhin hergestellt…",
  "services.shellReconnecting": "Verbindung wird wiederhergestellt…",
  "services.shellDisconnected": "Die Verbindung zur Shell wurde getrennt.",
  "services.shellExited": "Die Shell wurde beendet.",
  "services.shellExitedWithCode": "Die Shell wurde mit Code {code} beendet.",
  "services.shellNoShell":
    "Dieses Image hat kein /bin/sh, daher kann die Shell nicht starten.",
  "services.shellStartNew": "Neue Shell starten",
  "services.shellMinimize": "Minimieren",
  "services.shellConnect": "Shell starten",
  "services.shellErrorGeneric": "Die Shell konnte nicht gestartet werden.",
  "services.shellErrorUnavailable":
    "Die Shell im Browser ist auf dieser Plattform nicht aktiviert. Nutze stattdessen den SSH-Befehl oben.",
  "services.shellAccessLimited": "Shell-Zugriff ist eingeschränkt",
  "services.shellRefusedForbidden":
    "Du hast keine Berechtigung, für diesen Service eine Shell zu öffnen.",
  "services.shellRefusedGeneric":
    "Wir konnten deine Shell nicht starten. Lade die Seite neu oder deploye deinen Service noch einmal manuell.",
  "services.shellRefusedError": "Fehler: {message}",
  "services.shellInstanceLabel": "Instanz",
  "services.shellInstancePickerLabel": "Instanz auswählen",
  "services.shellInstanceOnlyOne":
    "Dieser Service hat nur eine Instanz. Wenn er hochskaliert, kannst du dich per SSH mit verschiedenen Instanzen verbinden.",
  "services.shellInstanceUnavailable": "{instance} ist nicht verfügbar.",
  "services.shellInstanceConnected": "Du bist jetzt mit {instance} verbunden.",
  "services.actions": "Aktionen",
  "services.statTotal": "Services gesamt",
  "services.statRunning": "Laufend",
  "services.statSuspended": "Pausiert",
  "services.cardTitle": "Services",
  "services.colName": "Name",
  "services.colStatus": "Status",
  "services.colUrl": "URL",
  "services.colBlueprintName": "Blueprint-Name",
  "services.blueprintNameHelp":
    "Verwende diesen unveränderlichen Namen in services[].name in deinem Blueprint-Manifest. Anzeigenamen und öffentliche Hostnamen können abweichen.",
  "services.colSlug": "Slug",
  "services.instancesSuspended": "0 ({n} nach Fortsetzen)",
  "services.instancesSleeping": "0 ({n} im aktiven Zustand)",
  "services.colInstances": "Instanzen",
  "services.colRevision": "Revision",
  "services.colCreated": "Erstellt",
  "services.colActions": "Aktionen",
  "services.statusRunning": "Läuft",
  "services.statusSuspended": "Pausiert",
  "services.statusSleeping": "Im Ruhezustand",
  "services.undeployedChangesSuspendedHint":
    "Gespeicherte Änderungen sind noch nicht live. Setze den Service fort und deploye dann, um sie anzuwenden.",
  "services.undeployedChangesHint":
    "Gespeicherte Änderungen sind noch nicht live. Nutze ein Standard-Deployment, um sie anzuwenden.",
  "services.undeployedChangesApplyingHint":
    "Gespeicherte Änderungen gehen live, sobald das aktuelle Deployment abgeschlossen ist.",
  "services.undeployedChangesOverrideHint":
    "Dieses Deployment führt {running} aus, ausgewählt für dieses Deployment. Das gespeicherte Image ist {saved}; ein Standard-Deployment kehrt dazu zurück.",
  "services.statusSleepingHint":
    "Im Ruhezustand, um Ressourcen zu sparen — wacht bei der nächsten Anfrage an die öffentliche URL auf.",
  "services.statusPending": "Ausstehend",
  "services.statusBuilding": "Build läuft",
  "services.statusDeploying": "Wird deployt",
  "services.statusCanceled": "Abgebrochen",
  "services.statusDeleting": "Wird gelöscht",
  "services.statusFailed": "Fehlgeschlagen",
  "services.statusUnknown": "Unbekannt",
  "services.actionsMenu": "Aktionen für {name}",
  "services.actionResume": "Fortsetzen",
  "services.actionRestart": "Neu starten",
  "services.confirmRestartTitle": "{name} neu starten?",
  "services.confirmRestartBody":
    "{name} wird mit dem Commit oder Image neu gestartet, der bzw. das aktuell läuft. Seitdem gepushte Commits werden nicht deployt. Neue Instanzen ersetzen die alten, sobald sie fehlerfrei laufen.",
  "services.confirmCancel": "Abbrechen",
  "services.toastResumed": "{name} wurde fortgesetzt.",
  "services.toastResumeError":
    "Beim Fortsetzen von {name} ist ein Fehler aufgetreten. Versuche es erneut.",
  "services.toastRestartSuccess": "{name} wird neu gestartet…",
  "services.toastError":
    "{name} konnte nicht aktualisiert werden. Bitte versuche es erneut.",
  "services.errorTitle": "Services konnten nicht geladen werden",
  "services.errorBody":
    "Die Anfrage an bex-api ist fehlgeschlagen. Prüfe deine Verbindung und versuche es erneut.",
  "services.emptyTitle": "Noch keine Services",
  "services.emptyBody": "Deploye deine erste App, und sie erscheint hier.",
  "services.headerServiceId": "Service-ID:",
  "services.headerServicePhase": "Service",
  "services.headerLatestDeploy": "Letztes Deployment",
  "services.headerDeployInstances": "Instanzen:",
  "services.headerDeployInstance": "Instanz:",
  "services.headerRuntime": "Runtime",
  "services.headerMoreFacts": "Einzelheiten",
  "services.headerLastRun": "Letzter erfolgreicher Lauf",
  "services.headerLastRunUtc": "UTC: {time}",
  "services.headerRuns": "Startet",
  "services.headerRunsDockerCmd": "{cmd} aus {dockerfile}",
  "services.headerNoSuccessfulRuns": "Noch keine erfolgreichen Läufe.",
  "services.suspendedNoticeManual": "Manuell pausiert",
  "services.suspendedNoticeByYou": "Von dir pausiert",
  "services.suspendedNoticeTitle": "Pausiert",
  "services.suspendedNoticeByPlatform": "Von bex pausiert",
  "services.suspendedNoticeCrashLoop":
    "Dieser Service wurde wegen wiederholter Abstürze pausiert",
  "services.suspendedNoticeBody":
    "Pausierte Services werden dir nicht berechnet.",
  "services.suspendedNoticeResume": "Service fortsetzen",
  "services.suspendedNoticeCrashLoopBody":
    "Da dein Service innerhalb von 24 Stunden mehrere Fehler gemeldet hat, haben wir ihn automatisch pausiert, damit seine Nutzung nicht weiter berechnet wird. Sieh in den Logs deines Service nach, um das Problem zu diagnostizieren. Danach kannst du den Service fortsetzen und unter Manuelles Deployment „{link}“ wählen. Bei Fragen {support}.",
  "services.suspendedNoticeViewLogs": "Service-Logs ansehen",
  "services.suspendedNoticeResumeType": "{type} fortsetzen",
  "services.suspendedNoticeFreeUsage": "Limit für kostenlose Nutzung erreicht",
  "services.suspendedNoticeFreeUsageBody":
    "Dein Service ist bis zum nächsten Abrechnungszeitraum pausiert. Um ihn sofort fortzusetzen, upgrade seinen Compute-Plan.",
  "services.suspendedNoticeUpgradePlan": "Compute-Plan upgraden",
  "services.suspendedNoticeHighEgress": "Service pausiert",
  "services.suspendedNoticeHighEgressBody":
    "Dein Service wurde wegen eines hohen Volumens an vom Service ausgehendem Traffic pausiert. Um ihn sofort fortzusetzen, upgrade seinen Compute-Plan.",
  "services.suspendedNoticeBandwidth": "Service von bex pausiert",
  "services.suspendedNoticeBandwidthBody":
    "Der Service ist pausiert, weil du die gesamte Bandbreite des Hobby-Workspace verbraucht hast",
  "services.headerCopyServiceId": "Service-ID kopieren",
  "services.headerCopyUrl": "Service-URL kopieren",
  "services.headerMoreUrls": "Weitere URLs anzeigen",
  "services.headerMoreUrlsList": "Weitere URLs",
  "services.headerInternalAddress": "Interne Adresse",
  "services.headerInternalAddresses": "Interne Adressen",
  "services.headerInternalAddressHelp":
    "Privater host:port-Wert, über den sich andere Services mit diesem Service verbinden.",
  "services.headerInternalAddressesHelp":
    "Private host:port-Werte, über die sich andere Services mit diesem Service verbinden.",
  "services.headerInternalAddressesShowMore": "{count} weitere anzeigen",
  "services.headerInternalAddressesShowLess": "Weniger anzeigen",
  "services.headerCopied": "In die Zwischenablage kopiert",
  "services.headerCopyError": "Kopieren in die Zwischenablage fehlgeschlagen",
  "services.navLogs": "Logs",
  "services.navMetrics": "Metriken",
  "services.navRedirects": "Redirects/Rewrites",
  "services.navHeaders": "Header",
  "services.scalingTitle": "Autoscaling",
  "services.autoscaleMinInstances": "Minimale Instanzen",
  "services.autoscaleMaxInstances": "Maximale Instanzen",
  "services.scalingEnabled": "Autoscaling aktivieren",
  "services.scalingMinInstances": "Min. Instanzen",
  "services.scalingMaxInstances": "Max. Instanzen",
  "services.scalingTargetCPU": "Ziel-CPU %",
  "services.scalingTargetMemory": "Ziel-Arbeitsspeicher %",
  "services.scalingValidationMinMax":
    "Min. Instanzen müssen ≤ max. Instanzen sein.",
  "services.scalingSave": "Speichern",
  "services.scalingSaved": "Autoscaling-Einstellungen gespeichert.",
  "services.scalingDisabled": "Autoscaling deaktiviert.",
  "services.scalingError":
    "Autoscaling-Einstellungen konnten nicht aktualisiert werden.",
  "services.scalingDescription":
    "Skaliere diesen Service automatisch hoch oder runter, basierend auf CPU- und Arbeitsspeicherauslastung.",
  "services.scalingOn": "Autoscaling an",
  "services.scalingPaidOnly":
    "Autoscaling ist in kostenpflichtigen Tarifen verfügbar. Upgrade deinen Tarif, um es zu aktivieren.",
  "services.computePlanPendingDeploy":
    "Derzeit läuft {runningPlan}. {savedPlan} wird beim nächsten Deployment wirksam.",
  "services.computePlanApplyingDeploy":
    "Derzeit läuft {runningPlan}. {savedPlan} wird wirksam, sobald das aktuelle Deployment abgeschlossen ist.",
  "services.scalingPendingPaidDeploy":
    "Dieser Dienst läuft noch im Free-Tarif. Stelle den gespeicherten Compute-Tarif bereit, um Autoscaling zu aktivieren.",
  "services.scalingApplyingPaidDeploy":
    "Dieser Dienst läuft noch im Free-Tarif. Der gespeicherte Compute-Tarif wird wirksam, sobald das aktuelle Deployment abgeschlossen ist.",
  "services.scalingPendingFreeDeploy":
    "Ein Downgrade auf den Free-Tarif ist für das nächste Deployment gespeichert. Autoscaling ist im Free-Tarif nicht verfügbar.",
  "services.scalingApplyingFreeDeploy":
    "Ein Downgrade auf den Free-Tarif wird wirksam, sobald das aktuelle Deployment abgeschlossen ist. Autoscaling ist im Free-Tarif nicht verfügbar.",
  "services.scalingManualPendingPaidDeploy":
    "Dieser Dienst läuft noch mit einer einzelnen Free-Instanz. Stelle den gespeicherten Compute-Tarif bereit, um auf mehrere Instanzen zu skalieren.",
  "services.scalingManualApplyingPaidDeploy":
    "Dieser Dienst läuft noch mit einer einzelnen Free-Instanz. Du kannst auf mehrere Instanzen skalieren, sobald das aktuelle Deployment abgeschlossen ist.",
  "services.scalingManualPendingFreeDeploy":
    "Ein Downgrade auf den Free-Tarif ist für das nächste Deployment gespeichert. Das Skalieren über eine Instanz hinaus ist während eines ausstehenden Free-Downgrades nicht verfügbar.",
  "services.scalingManualApplyingFreeDeploy":
    "Ein Downgrade auf den Free-Tarif wird wirksam, sobald das aktuelle Deployment abgeschlossen ist. Das Skalieren über eine Instanz hinaus ist während eines ausstehenden Free-Downgrades nicht verfügbar.",
  "services.scalingPaidOnlyInactive":
    "Autoscaling-Einstellungen sind gespeichert, im Free-Tarif aber inaktiv. Sie greifen, sobald dieser Service in einen kostenpflichtigen Tarif wechselt. Schalte Autoscaling aus, um die gespeicherten Einstellungen zu entfernen.",
  "services.scalingProPlanOnly":
    "Autoscaling ist im Pro-Workspace-Tarif und höher verfügbar. Dieser Workspace nutzt Hobby.",
  "services.scalingProPlanOnlyRunning":
    "Die automatische Skalierung erfordert den Workspace-Tarif Pro oder höher. Deaktiviere die aktive Richtlinie unten, um zur manuell festgelegten Instanzanzahl zurückzukehren.",
  "services.scalingMetricsUnavailableTitle":
    "Autoscaling ist pausiert: Auslastungsmetriken sind nicht verfügbar",
  "services.scalingMetricsUnavailableBody":
    "Der Service behält seine aktuelle Instanzanzahl, bis CPU- und Speicherauslastung wieder gelesen werden können. Deine Autoscaling-Einstellungen sind gespeichert.",
  "services.scalingOff": "Autoscaling aus",
  "services.scalingInstancesTitle": "Anzahl der Instanzen",
  "services.scalingInstancesHint":
    "bex skaliert die Anzahl der Instanzen für diesen Service innerhalb des Bereichs, den du angibst.",
  "services.scalingRunningInstances_one": "Aktuell aktiv: {count} Instanz",
  "services.scalingRunningInstances_other": "Aktuell aktiv: {count} Instanzen",
  "services.scalingCPUTitle": "Ziel-CPU-Auslastung",
  "services.scalingCPUHint":
    "Liegt die durchschnittliche CPU-Auslastung deutlich über oder unter diesem Wert, fügt bex entsprechend Instanzen hinzu oder entfernt sie.",
  "services.scalingMemoryTitle": "Ziel-Arbeitsspeicherauslastung",
  "services.scalingMemoryHint":
    "Liegt die durchschnittliche Arbeitsspeicherauslastung deutlich über oder unter diesem Wert, fügt bex entsprechend Instanzen hinzu oder entfernt sie.",
  "services.scalingCancel": "Abbrechen",
  "services.scalingSaveChanges": "Änderungen speichern",
  "services.scalingDisableConfirmTitle": "Autoscaling deaktivieren?",
  "services.scalingDisableConfirmBody":
    "Dein Service läuft mit der festen Anzahl von Instanzen, die unter „Manuelle Skalierung“ angegeben ist.",
  "services.scalingDisableConfirmAction": "Deaktivieren",
  "services.scalingEnableConfirmTitle": "Autoscaling aktivieren?",
  "services.scalingEnableConfirmBody":
    "Wenn dein Service hochskaliert, nutzt jede laufende Instanz denselben Compute-Plan und wird entsprechend abgerechnet.",
  "services.scalingEnableConfirmAction": "Aktivieren",
  "services.scalingDisableCPUConfirmBody":
    "Wenn du das CPU-gesteuerte Autoscaling deaktivierst, wird Autoscaling für diesen Service vollständig deaktiviert. Bist du sicher?",
  "services.scalingDisableMemoryConfirmBody":
    "Wenn du das arbeitsspeichergesteuerte Autoscaling deaktivierst, wird Autoscaling für diesen Service vollständig deaktiviert. Bist du sicher?",
  "services.scalingManualTitle": "Manuelle Skalierung",
  "services.scalingManualDescription":
    "Betreibe mehrere Instanzen, die automatisch lastverteilt werden. Alle Instanzen nutzen denselben Compute-Plan und werden entsprechend abgerechnet.",
  "services.scalingManualDescriptionFree":
    "Kostenlose Services laufen mit einer einzelnen Instanz. Upgrade auf einen kostenpflichtigen Tarif, um mehrere lastverteilte Instanzen zu betreiben.",
  "services.scalingManualInstances": "Instanzen",
  "services.scalingDiskUnsupported":
    "Skalierung wird für Server mit Disks nicht unterstützt.",
  "services.scalingDiskChangeSettings": "Disk-Einstellungen ändern",
  "services.scalingMetricsTitle": "Aktuelle Metriken",
  "services.scalingMetricsNote":
    "Angezeigt werden die Metriken der letzten 48 Stunden.",
  "services.scalingMetricsNoteWindow":
    "Angezeigt werden die Metriken für {window}.",
  "services.scalingMetricsViewAll": "Alle Metriken ansehen.",
  "services.scalingMetricsMemory":
    "Durchschnittliche Arbeitsspeicherauslastung",
  "services.scalingMetricsCPU": "Durchschnittliche CPU-Auslastung",
  "services.scalingMetricsAcross": "Über alle Instanzen",
  "services.scalingMetricsEmpty":
    "In den letzten 48 Stunden wurden keine Daten erfasst",
  "services.navEnvironment": "Umgebung",
  "services.envTitle": "Umgebungsvariablen",
  "services.envDescription":
    "Lege umgebungsspezifische Konfiguration und Secrets fest und lies diese Werte dann aus deinem Code.",
  "services.envColKey": "Schlüssel",
  "services.envColValue": "Wert",
  "services.envShowMore": "Mehr anzeigen",
  "services.envShowLess": "Weniger anzeigen",
  "services.envManifestManaged": "Von Blueprint verwaltet",
  "services.envManifestManagedBody":
    "Diese Variable ist in der render.yaml des Service deklariert. Du kannst sie hier ändern, aber die nächste Blueprint-Synchronisierung setzt sie auf den Wert aus der Datei zurück.",
  "services.envShowSecret": "Secret anzeigen",
  "services.envShowSecretOne": "Secret für {name} anzeigen",
  "services.envHideSecret": "Secret ausblenden",
  "services.envHideSecretOne": "Secret für {name} ausblenden",
  "services.envCopyValue": "Wert kopieren",
  "services.envCopyValueOne": "Wert für {name} kopieren",
  "services.envRevealError": "Der Wert konnte nicht geladen werden.",
  "services.envEmptyTitle": "Keine Umgebungsvariablen",
  "services.envEmptyBody":
    "Füge eine Variable hinzu, um diesen Service zu konfigurieren.",
  "services.envUnavailableTitle": "Umgebungsvariablen nicht verfügbar",
  "services.envUnavailableBody":
    "Der Secret-Speicher ist für dieses Deployment nicht konfiguriert.",
  "services.envForbiddenTitle": "Nicht berechtigt",
  "services.envForbiddenBody":
    "Du hast keine Berechtigung, die Umgebungsvariablen dieses Service einzusehen.",
  "services.envErrorTitle": "Umgebungsvariablen konnten nicht geladen werden",
  "services.envErrorBody":
    "Etwas ist schiefgelaufen. Bitte versuche es erneut.",
  "services.envAdd": "Variable hinzufügen",
  "services.envExport": "Exportieren",
  "services.envExportSuccess": "{file} heruntergeladen",
  "services.envExportError":
    "Die vollständige Umgebung konnte nicht exportiert werden. Es wurde keine Datei heruntergeladen.",
  "services.envEdit": "Bearbeiten",
  "services.envDelete": "Löschen",
  "services.envValueFor": "Wert für {name}",
  "services.envDeleteOne": "{name} löschen",
  "services.envSave": "Speichern",
  "services.envCancel": "Abbrechen",
  "services.envKeyPlaceholder": "NAME_OF_VARIABLE",
  "services.envValuePlaceholder": "Wert",
  "services.envGenerate": "Generieren",
  "services.envGeneratePlaceholder": "Wird beim Speichern sicher generiert",
  "services.envInvalidKey":
    "Verwende bis zu 253 Buchstaben, Ziffern, Punkte, Bindestriche und Unterstriche; nicht '.' und nicht mit '..' beginnend.",
  "services.envKeyRule":
    "Schlüssel von Umgebungsvariablen dürfen nur aus Buchstaben, Ziffern, '_', '-' oder '.' bestehen und nicht mit einer Ziffer beginnen.",
  "services.envKeySingle":
    "Der Schlüssel darf nicht nur aus einem einzelnen Unterstrich oder Punkt bestehen.",
  "services.envDeleteConfirmTitle": "{key} entfernen?",
  "services.envDeleteConfirmBody":
    "Der Service wird ohne diese Variable neu deployt.",
  "services.envRolloutNote":
    "Der Service wird neu deployt, um die Änderung anzuwenden.",
  "services.envSaveSuccess": "{key} gespeichert",
  "services.envSaveError": "{key} konnte nicht gespeichert werden",
  "services.envDeleteSuccess": "{key} entfernt",
  "services.envDeleteError": "{key} konnte nicht entfernt werden",
  "services.secretFilesTitle": "Secret-Dateien",
  "services.secretFilesDescription":
    "Speichere Klartextdateien mit geheimen Daten (etwa eine .env-Datei oder einen privaten Schlüssel). Du findest sie während der Builds und zur Laufzeit im Stammverzeichnis deiner App oder unter /etc/secrets/<dateiname>.",
  "services.secretFilesDescriptionBuild":
    "Speichere Klartextdateien mit geheimen Daten (etwa eine .env-Datei oder einen privaten Schlüssel). Du findest sie während der Builds im Stammverzeichnis deiner App oder unter /etc/secrets/<dateiname>.",
  "services.secretFilesDescriptionRuntime":
    "Speichere Klartextdateien mit geheimen Daten (etwa eine .env-Datei oder einen privaten Schlüssel). Du findest sie zur Laufzeit im Stammverzeichnis deiner App oder unter /etc/secrets/<dateiname>.",
  "services.secretFileColName": "Dateiname",
  "services.secretFileColContent": "Inhalt",
  "services.secretFileLoadError":
    "Der Inhalt dieser Secret-Datei konnte nicht geladen werden.",
  "services.secretFileRevealError":
    "Der Inhalt dieser Secret-Datei konnte nicht geladen werden. Schließe den Dialog und versuche es erneut.",
  "services.secretFilesEmptyTitle": "Keine Secret-Dateien",
  "services.secretFilesEmptyBody":
    "Füge eine Datei hinzu, um geheime Inhalte in diesen Service einzubinden.",
  "services.secretFilesUnavailableTitle": "Secret-Dateien nicht verfügbar",
  "services.secretFilesUnavailableBody":
    "Der Secret-Speicher ist für dieses Deployment nicht konfiguriert.",
  "services.secretFilesForbiddenTitle": "Nicht berechtigt",
  "services.secretFilesForbiddenBody":
    "Du hast keine Berechtigung, die Secret-Dateien dieses Service einzusehen.",
  "services.secretFilesErrorTitle":
    "Secret-Dateien konnten nicht geladen werden",
  "services.secretFilesErrorBody":
    "Etwas ist schiefgelaufen. Bitte versuche es erneut.",
  "services.secretFileAdd": "Secret-Datei hinzufügen",
  "services.secretFileNamePlaceholder": "dateiname.ext",
  "services.secretFileContentPlaceholder": "Dateiinhalt",
  "services.secretFileInvalidName":
    "Verwende bis zu 253 Buchstaben, Ziffern, Punkte, Bindestriche und Unterstriche; nicht '.' oder '..'.",
  "services.secretFileNameRule":
    "Dateinamen dürfen nur aus Buchstaben, Ziffern, '_', '-' oder '.' bestehen und müssen mit einem Buchstaben oder '.' beginnen.",
  "services.secretFileDeleteConfirmTitle": "{name} entfernen?",
  "services.secretFileDeleteConfirmBody":
    "Der Service wird ohne diese Datei neu deployt.",
  "services.secretFileSaveSuccess": "{name} gespeichert",
  "services.secretFileSaveError": "{name} konnte nicht gespeichert werden",
  "services.secretFileDeleteSuccess": "{name} entfernt",
  "services.secretFileDeleteError": "{name} konnte nicht entfernt werden",
  "services.envGroupsTitle": "Umgebungsgruppen",
  "services.envGroupsDescription":
    "Wiederverwendbare Bündel aus Umgebungsvariablen und Secret-Dateien, die du mit diesem und anderen Services verknüpfen kannst.",
  "services.envGroupsEmptyTitle": "Keine Umgebungsgruppen",
  "services.envGroupsEmptyBody":
    "Erstelle eine Gruppe, um Konfiguration über Services hinweg zu teilen.",
  "services.envGroupsUnavailableTitle": "Umgebungsgruppen nicht verfügbar",
  "services.envGroupsUnavailableBody":
    "Der Secret-Speicher ist für dieses Deployment nicht konfiguriert.",
  "services.envGroupsForbiddenTitle": "Nicht berechtigt",
  "services.envGroupsForbiddenBody":
    "Du hast keine Berechtigung, Umgebungsgruppen einzusehen.",
  "services.envGroupsErrorTitle":
    "Umgebungsgruppen konnten nicht geladen werden",
  "services.envGroupsErrorBody":
    "Etwas ist schiefgelaufen. Bitte versuche es erneut.",
  "services.envGroupCreateSubmit": "Erstellen",
  "services.envGroupNamePlaceholder": "gruppenname",
  "services.envGroupNameLabel": "Gruppenname",
  "services.envGroupInvalidName": "Gib einen Gruppennamen ein.",
  "services.envGroupLinked": "Verknüpft",
  "services.envGroupWorkspaceScope": "Workspace",
  "services.envGroupOutOfScope":
    "Gültig für {groupScope}, aber dieser Service gehört zu {serviceScope} — seine Variablen und Dateien gelten weiterhin.",
  "services.envGroupOutOfScopeNoEnvironment":
    "Gültig für {groupScope}, aber dieser Service hat keine Umgebung — seine Variablen und Dateien gelten weiterhin.",
  "services.envGroupEmptyContents": "Noch keine Variablen oder Dateien.",
  "services.envGroupKeyOverridden":
    "Überschrieben durch die eigene Umgebungsvariable {key} dieses Service",
  "services.envGroupFileOverridden":
    "Überschrieben durch die eigene Secret-Datei {name} dieses Service",
  "services.envGroupKeyShadowedByGroup":
    "Überschrieben von {group}, das später erstellt wurde",
  "services.envGroupFileShadowedByGroup":
    "Überschrieben von {group}, das später erstellt wurde",
  "services.envGroupOverriddenNote":
    "Durchgestrichene Schlüssel werden durch die eigenen Umgebungsvariablen dieses Service überschrieben.",
  "services.envGroupLink": "Verknüpfen",
  "services.envGroupUnlink": "Verknüpfung aufheben",
  "services.envGroupUnlinkAria": "Verknüpfung mit {name} aufheben",
  "services.envGroupLinkChoiceAria": "{choice}: {name}",
  "services.envGroupLinkOptionsAria":
    "Weitere Optionen zum Verknüpfen von {name}",
  "services.envGroupUnlinkOptionsAria":
    "Weitere Optionen zum Aufheben der Verknüpfung mit {name}",
  "services.envGroupUnlinkConfirmTitle":
    "Verknüpfung mit Umgebungsgruppe aufheben",
  "services.envGroupUnlinkConfirmBody":
    "Möchtest du die Verknüpfung mit {name} wirklich aufheben?",
  "services.linkChoiceRebuildDeploy": "Verknüpfen, neu bauen und deployen",
  "services.linkChoiceDeploy": "Verknüpfen und deployen",
  "services.linkChoiceRebuild": "Verknüpfen und neu bauen",
  "services.linkChoiceRebuildApply":
    "Verknüpfen, neu bauen und beim nächsten Lauf anwenden",
  "services.linkChoiceApply": "Verknüpfen und beim nächsten Lauf anwenden",
  "services.linkChoiceOnly": "Nur verknüpfen",
  "services.unlinkChoiceRebuildDeploy":
    "Verknüpfung aufheben, neu bauen und deployen",
  "services.unlinkChoiceDeploy": "Verknüpfung aufheben und deployen",
  "services.unlinkChoiceRebuild": "Verknüpfung aufheben und neu bauen",
  "services.unlinkChoiceRebuildApply":
    "Verknüpfung aufheben, neu bauen und beim nächsten Lauf anwenden",
  "services.unlinkChoiceApply":
    "Verknüpfung aufheben und beim nächsten Lauf anwenden",
  "services.unlinkChoiceOnly": "Nur Verknüpfung aufheben",
  "services.envGroupDelete": "Löschen",
  "services.envGroupDeleteConfirmTitle": "{name} löschen?",
  "services.envGroupDeleteConfirmBody":
    "Die Gruppe wird aus jedem Service entfernt, mit dem sie verknüpft ist. Das lässt sich nicht rückgängig machen.",
  "services.envGroupCreateSuccess": "{name} erstellt",
  "services.envGroupCreateError": "{name} konnte nicht erstellt werden",
  "services.envGroupDeleteSuccess": "Gruppe gelöscht",
  "services.envGroupDeleteError": "Die Gruppe konnte nicht gelöscht werden",
  "services.envGroupLinkSuccess": "Gruppe verknüpft",
  "services.envGroupLinkError": "Die Gruppe konnte nicht verknüpft werden",
  "services.envGroupUnlinkSuccess": "Verknüpfung mit der Gruppe aufgehoben",
  "services.envGroupUnlinkError":
    "Die Verknüpfung mit der Gruppe konnte nicht aufgehoben werden",
  "services.navSettings": "Einstellungen",
  "services.settingsNavigation": "Einstellungsbereiche",
  "services.settingsDescription":
    "Konfiguriere Name, Instanzgröße und weitere Einstellungen dieses Service.",
  "services.generalTitle": "Allgemein",
  "services.dataCenterHint":
    "Wo dein Service läuft. Jede bex-Ressource läuft in diesem Rechenzentrum, unabhängig von der Region, mit der sie erstellt wurde.",
  "services.editRowSave": "Änderungen speichern",
  "services.editRowCancel": "Abbrechen",
  "services.editRowOptional": "Optional",
  "services.displayNameLabel": "Service-Name",
  "services.displayNameHint":
    "Die Service-ID bleibt {id}; URLs und Infrastruktur ändern sich nicht.",
  "services.displayNameEdit": "Service-Namen bearbeiten",
  "services.displayNameSuccess": "Service in „{name}“ umbenannt.",
  "services.displayNameCleared": "Benutzerdefinierter Service-Name entfernt.",
  "services.displayNameRefreshFailed":
    "In „{name}“ umbenannt, aber diese Seite konnte nicht aktualisiert werden. Versuche es erneut oder lade neu, um den gespeicherten Namen zu sehen.",
  "services.displayNameUnpublished":
    "Der neue Name wurde gespeichert, konnte auf dieser Seite aber noch nicht angezeigt werden. Nutze „Erneut versuchen“ im Hinweis oder lade neu, bevor du ihn erneut bearbeitest.",
  "services.displayNameError":
    "Der Service konnte nicht umbenannt werden. Bitte versuche es erneut.",
  "services.settingsInstanceType": "Compute-Plan",
  "services.settingsNoInstanceType": "Kein Compute-Plan festgelegt",
  "services.settingsUpdate": "Ändern",
  "services.eventsTriggerPropertyMaxShutdownDelay": "Max. Shutdown-Verzögerung",
  "services.settingsHealthChecksTitle": "Health Checks",
  "services.settingsHealthChecksDescription":
    "Konfiguriere den HTTP-Pfad, den bex regelmäßig abfragt, um deinen Service zu überwachen.",
  "services.settingsHealthCheckPath": "Health-Check-Pfad",
  "services.settingsHealthCheckPathHint":
    "Ein HTTP-Pfad, den bex abfragt, um zu entscheiden, ob dein Service fehlerfrei ist; er muss innerhalb von 5 Sekunden mit 2xx oder 3xx antworten, und 60 Sekunden aufeinanderfolgender Fehler starten die Instanz neu — verweise auf eine günstige Route. Lass das Feld leer, um nur zu prüfen, ob der Prozess an seinem Port lauscht — die richtige Wahl, wenn der Service keine günstige Route hat, die 2xx zurückgibt.",
  "services.settingsHealthCheckPathPlaceholder": "Leer — nur den Port prüfen",
  "services.settingsHealthCheckPathEdit": "Health-Check-Pfad bearbeiten",
  "services.healthCheckPathSuccess":
    "Health-Check-Pfad aktualisiert. Ein neues Deployment wurde gestartet.",
  "services.healthCheckPathError":
    "Der Health-Check-Pfad konnte nicht aktualisiert werden.",
  "services.eventsTriggerPropertyPort": "Port",
  "services.settingsNotificationsTitle": "Benachrichtigungen",
  "services.settingsNotificationsDescription":
    "Wähle, welche Deployment-Benachrichtigungen du für diesen Service erhalten möchtest.",
  "services.notificationsLabel": "Service-Benachrichtigungen",
  "services.notificationsHint":
    "Lege fest, welche Benachrichtigungen du für deinen Service erhältst. Diese Einstellung überschreibt die Standardeinstellungen deines Workspaces.",
  "services.notificationsLabelCron": "Cron-Job-Benachrichtigungen",
  "services.notificationsHintCron":
    "Lege fest, welche Benachrichtigungen du für deinen Cron Job erhältst. Diese Einstellung überschreibt die Standardeinstellungen deines Workspaces.",
  "services.notificationsEdit": "Service-Benachrichtigungen bearbeiten",
  "services.notificationsEditCron": "Cron-Job-Benachrichtigungen bearbeiten",
  "services.notificationsOptionDefault":
    "Workspace-Standard verwenden ({level})",
  "services.notificationsOptionDefaultUnknown": "Workspace-Standard verwenden",
  "services.notificationsOptionAll": "Alle Benachrichtigungen",
  "services.notificationsOptionFailure": "Nur Fehlerbenachrichtigungen",
  "services.notificationsOptionNone": "Keine",
  "services.notificationsSuccess":
    "Service-Benachrichtigungseinstellung aktualisiert.",
  "services.notificationsError":
    "Die Service-Benachrichtigungseinstellung konnte nicht aktualisiert werden.",
  "services.notifyOnFailLabel":
    "Benachrichtigungen bei fehlgeschlagenem Deployment",
  "services.notifyOnFailHint":
    "Standardmäßig gilt die persönliche Benachrichtigungseinstellung jedes Mitglieds; du kannst sie nur für diesen Service erzwingen oder abschalten.",
  "services.notifyOnFailOptionDefault": "Einstellung des Mitglieds verwenden",
  "services.notifyOnFailOptionNotify": "Immer benachrichtigen",
  "services.notifyOnFailOptionIgnore": "Nie benachrichtigen",
  "services.notifyOnFailSuccess": "Benachrichtigungseinstellung aktualisiert.",
  "services.notifyOnFailError":
    "Die Benachrichtigungseinstellung konnte nicht aktualisiert werden.",
  "services.planPickerTitle": "Compute-Plan",
  "services.computeTitle": "Rechenleistung",
  "services.computeStaticSiteNoPlan":
    "Eine Static Site führt keine Compute-Instanz aus und hat daher keinen Compute-Plan.",
  "services.computePlanEdit": "Bearbeiten",
  "services.planPickerFreeGroup": "Kostenlos",
  "services.planPickerFreeSmtp":
    "Kostenlose Services können keine E-Mails über die SMTP-Ports 25, 465 oder 587 senden.",
  "services.planPickerFreeLimits":
    "Kostenlose Instanzen gehen nach Inaktivität in den Ruhezustand. Sie unterstützen weder SSH-Zugriff noch Skalierung, einmalige Jobs oder persistente Disks.",
  "services.freeSpinDownNotice":
    "Deine kostenlose Instanz geht bei Inaktivität in den Ruhezustand, wodurch sich Anfragen um 50 Sekunden oder mehr verzögern können.",
  "services.freeSpinDownUpgrade": "Jetzt upgraden",
  "services.freeUsageNotice":
    "Sieh dir deine {usage} an oder erfahre mehr über die {limits}.",
  "services.freeUsageNoticeLink": "verbleibende kostenlose Nutzung",
  "services.freeUsageNoticeLimitsLink": "Limits für kostenlose Dienste",
  "services.planPickerPaidSmtp":
    "Kostenpflichtige Services können E-Mails über Port 587 oder 2525 mit STARTTLS senden. Die Ports 25 und 465 sind in jedem Tarif nicht verfügbar.",
  "services.planPickerLegacyFreeWorker":
    "Dieser Background Worker nutzt Free, was Background Worker nicht mehr verwenden können. Er läuft weiter. Mit der Wahl eines kostenpflichtigen Compute-Plans wechselt er von Free weg und kann nicht zurück.",
  "services.planPickerUntieredWorker":
    "Dieser Background Worker hat keinen Compute-Plan, und Background Worker können Free nicht mehr verwenden. Er läuft weiter. Wähle einen kostenpflichtigen Compute-Plan, um ihm einen zuzuweisen.",
  "services.planPickerLegacyFreePrivateService":
    "Dieser Private Service nutzt Free, was Private Services nicht mehr verwenden können. Er läuft weiter. Mit der Wahl eines kostenpflichtigen Compute-Plans wechselt er von Free weg und kann nicht zurück.",
  "services.planPickerUntieredPrivateService":
    "Dieser Private Service hat keinen Compute-Plan, und Private Services können Free nicht mehr verwenden. Er läuft weiter. Wähle einen kostenpflichtigen Compute-Plan, um ihm einen zuzuweisen.",
  "services.planPickerLegacyFreeCronJob":
    "Dieser Cron Job nutzt Free, was Cron Jobs nicht mehr verwenden können. Er läuft weiter. Mit der Wahl eines kostenpflichtigen Compute-Plans wechselt er von Free weg und kann nicht zurück.",
  "services.planPickerUntieredCronJob":
    "Dieser Cron Job hat keinen Compute-Plan, und Cron Jobs können Free nicht mehr verwenden. Er läuft weiter. Wähle einen kostenpflichtigen Compute-Plan, um ihm einen zuzuweisen.",
  "services.planPickerPaidGroup": "Kostenpflichtig",
  "services.planCurrent": "Aktuell",
  "services.planPickerCancel": "Abbrechen",
  "services.planPickerSave": "Speichern",
  "services.reviewComputeLead": "Prüfe deine Compute-Auswahl.",
  "services.reviewAdditionalInstances": "Zusätzliche Instanzen",
  "services.reviewInstanceCount_one": "{count} Instanz",
  "services.reviewInstanceCount_other": "{count} Instanzen",
  "services.reviewUpdateCompute": "Compute aktualisieren",
  "services.reviewPreDeployDisabled":
    "Mit dem Wechsel zum kostenlosen Compute-Plan wird der Pre-Deploy-Befehl deines Service deaktiviert (nur in kostenpflichtigen Compute-Plänen verfügbar).",
  "services.instanceTypePausedReason":
    "„{name}“ ist vorübergehend nicht verfügbar; wähle {largest} oder einen kleineren Compute-Plan.",
  "services.createFieldPlanCronHint":
    "Ein Cron Job wird sekundengenau abgerechnet, solange ein Lauf ausgeführt wird. Der Mindestbetrag liegt bei ${minimum} pro Monat und Cron Job.",
  "services.planPickerSuccess": "Compute-Plan auf {name} aktualisiert",
  "services.planPickerError":
    "Der Compute-Plan konnte nicht aktualisiert werden. Bitte versuche es erneut.",
  "services.planPickerErrorTitle": "Compute-Pläne konnten nicht geladen werden",
  "services.planPickerErrorBody":
    "Die Anfrage an bex-api ist fehlgeschlagen. Prüfe deine Verbindung und versuche es erneut.",
  "services.domainsTitle": "Benutzerdefinierte Domains",
  "services.domainsDescription":
    "Richte Domains, die dir gehören, auf diesen Service aus.",
  "services.domainColName": "Name",
  "services.domainColVerified": "Verifizierungsstatus",
  "services.domainColCertificate": "Zertifikatsstatus",
  "services.domainColActions": "Aktionen",
  "services.domainVerified": "Verifiziert",
  "services.domainWaitingForDns": "Warten auf DNS",
  "services.domainVerificationError": "Verifizierungsfehler",
  "services.domainWaitingForVerification": "Warten auf Verifizierung",
  "services.domainCertPending": "Zertifikat ausstehend",
  "services.domainCertIssued": "Zertifikat ausgestellt",
  "services.domainCertError": "Zertifikatsfehler",
  "services.domainVerify": "Verifizieren",
  "services.domainRetryVerification": "Verifizierung wiederholen",
  "services.domainVerifying": "Wird verifiziert...",
  "services.domainVerifyAria": "{action} ({domain})",
  "services.domainViewDnsDetails": "DNS-Details anzeigen",
  "services.domainRemove": "Domain entfernen",
  "services.domainDnsRecordsTitle":
    "DNS-Einträge der benutzerdefinierten Domain",
  "services.domainDnsVerifyTitle": "Benutzerdefinierte Domain hinzufügen",
  "services.domainDnsVerifyDescription":
    "Verifiziere eine neue Domain für deinen Service.",
  "services.domainClose": "Schließen",
  "services.domainNotVerifiedNotice": "Wir konnten {name} nicht verifizieren",
  "services.domainCheckRecords":
    "Prüfe, ob deine DNS-Einträge stimmen, und beachte die besonderen Hinweise zu {aaaa} und {caa}.",
  "services.domainAaaaRecords": "AAAA-Einträge",
  "services.domainCaaRecords": "CAA-Einträge",
  "services.domainPropagationSupport":
    "Es kann 24 Stunden oder länger dauern, bis DNS-Änderungen {propagate} sind. Wenn das Problem bestehen bleibt, {support}.",
  "services.domainPropagateLink": "übernommen",
  "services.domainPropagation":
    "Die Übernahme von DNS-Änderungen kann 24 Stunden oder länger dauern.",
  "services.domainReturnAnyTime":
    "Du kannst jederzeit auf diese Seite zurückkehren, um die Verifizierung abzuschließen.",
  "services.domainVerifiedNotice": "Wir haben {name} verifiziert",
  "services.domainCertFailedNotice":
    "Wir konnten kein Zertifikat für {name} ausstellen",
  "services.domainCertIssuingNotice":
    "Wir stellen ein Zertifikat für {name} aus",
  "services.domainCertIssuedNotice":
    "Wir haben ein Zertifikat für {name} ausgestellt",
  "services.domainReadDocs": "Dokumentation lesen",
  "services.domainRemoveTitle": "Benutzerdefinierte Domain entfernen",
  "services.domainRemoveVerifyingSupport":
    "Bitte {support}, bevor du diese Domain entfernst, wenn du ungewöhnlich lange auf ihre Verifizierung wartest.",
  "services.domainRemoveVerifyingDelay":
    "Die Verifizierung deiner DNS-Einträge kann 24 Stunden oder länger dauern. Wenn du die Domain entfernst und erneut hinzufügst, kann sich das verzögern.",
  "services.domainRemoveIssuingSupport":
    "Bitte {support}, bevor du diese Domain entfernst, wenn du ungewöhnlich lange auf ihr TLS-Zertifikat wartest.",
  "services.domainRemoveIssuingDelay":
    "Die Ausstellung deines Zertifikats kann eine Stunde oder länger dauern. Wenn du die Domain entfernst und erneut hinzufügst, kann sich das verzögern.",
  "services.domainRemoveConfirmNamed":
    "Möchtest du die Domain {name} wirklich entfernen?",
  "services.domainRemoveStopsServing":
    "bex beantwortet dann keine Anfragen für {name} mehr.",
  "services.domainRemoveConfirm":
    "Möchtest du diese Domain wirklich entfernen?",
  "services.domainRemovePartner":
    "{sibling}, das auf diese Domain weiterleitet, wird mit entfernt.",
  "services.domainRemoveDnsAdvice":
    "Aus Sicherheitsgründen empfehlen wir, auch alle DNS-Einträge dieser Domain zu entfernen, die auf bex verweisen.",
  "services.domainRemoveSudoPrompt": "Gib unten {phrase} zur Bestätigung ein.",
  "services.domainCertRefreshRequested":
    "Zertifikatsaktualisierung für {name} angefordert",
  "services.domainCertRefreshError":
    "Wir konnten das Zertifikat für {name} nicht aktualisieren. Erneut versuchen?",
  "services.domainsLoadError":
    "Leider konnten wir die benutzerdefinierten Domains dieses Service nicht laden. Lade die Seite neu, um es erneut zu versuchen.",
  "services.domainActionsMenu": "Aktionen für {domain}",
  "services.domainCancel": "Abbrechen",
  "services.domainAdd": "Benutzerdefinierte Domain hinzufügen",
  "services.domainPlaceholder": "www.example.com",
  "services.domainInvalid": "Muss ein gültiger Domainname sein",
  "services.domainAddButton": "Domain hinzufügen",
  "services.domainStepChooseName": "Domainnamen wählen",
  "services.domainStepAddDns": "DNS-Einträge hinzufügen",
  "services.domainSetupProgress": "Fortschritt der Domain-Einrichtung",
  "services.domainStepCompleted": "Abgeschlossen",
  "services.domainNameLabel": "Domainname",
  "services.domainRequired": "Erforderlich",
  "services.domainRedirectPreview": "bex wird {from} auf {to} {redirect}",
  "services.domainRedirectLink": "umleiten",
  "services.domainPairRecords":
    "Um deine Root-Domain und die {www}-Subdomain zu verifizieren, musst du diese beiden DNS-Einträge hinzufügen.",
  "services.domainPairRecordsVerified":
    "Wir haben deine Root-Domain und die {www}-Subdomain über diese beiden DNS-Einträge verifiziert.",
  "services.domainSearch": "Domains durchsuchen",
  "services.domainSearchClear": "Suche löschen",
  "services.domainNoMatch": "Keine Domain entspricht deiner Suche.",
  "services.domainResetSearch": "Suche zurücksetzen",
  "services.domainAddPairSuccess": "{name} und {sibling} hinzugefügt",
  "services.domainAddSuccess": "{name} hinzugefügt",
  "services.domainAddError": "{name} konnte nicht hinzugefügt werden",
  "services.domainAddConflict":
    "{name} wird bereits von einem anderen Service verwendet",
  "services.domainAddConflictHolder":
    "Diese Domain wird bereits von {service} verwendet. Lösche sie aus diesem Service und versuche es erneut.",
  "services.domainAddReserved":
    "{name} ist ein reservierter Plattform-Hostname",
  "services.domainAddOwnPlatformHost":
    "{name} ist bereits die Plattform-Subdomain dieses Service und kann nicht als benutzerdefinierte Domain hinzugefügt werden",
  "services.domainAddPaymentRequired":
    "{name} würde die in Ihrem Plan enthaltenen benutzerdefinierten Domains überschreiten. Fügen Sie eine Zahlungsmethode hinzu, um sie hinzuzufügen.",
  "services.domainLimitBanner":
    "Sie haben {used} der in Ihrem Workspace-Plan enthaltenen {customDomains} genutzt.",
  "services.domainLimitBannerExtra":
    "Sie haben {used} der in Ihrem Workspace-Plan enthaltenen {customDomains} genutzt, plus {extra} weitere.",
  "services.domainLimitBannerExtraPriced":
    "Sie haben {used} der in Ihrem Workspace-Plan enthaltenen {customDomains} genutzt, plus {extra} weitere zu je {price} pro Monat.",
  "services.domainLimitDocsLink": "benutzerdefinierten Domains",
  "services.domainLimitHelp": "Über die Nutzung benutzerdefinierter Domains",
  "services.domainLimitWorkspace": "Dieser Workspace",
  "services.domainLimitServicesHeading":
    "Folgende Services haben benutzerdefinierte Domains:",
  "services.domainLimitServiceCount_one": "({count} Domain)",
  "services.domainLimitServiceCount_other": "({count} Domains)",
  "services.domainLimitMoreServices": "und weitere Services",
  "services.domainLimitPrice":
    "Zusätzliche benutzerdefinierte Domains kosten {price} pro Monat.",
  "services.domainLimitUpgrade":
    "Upgraden Sie Ihren Workspace-Plan, um mehr Domains inklusive zu erhalten.",
  "services.domainAdditionalChargesTitle": "Zusätzliche Kosten",
  "services.domainAdditionalCharges":
    "Sie haben {used} der in Ihrem Workspace-Plan enthaltenen benutzerdefinierten Domains genutzt. Diese Domain kostet {price} pro Monat.",
  "services.domainRefusedPayment":
    "Ihr Workspace benötigt eine Zahlungsmethode, um weitere benutzerdefinierte Domains hinzuzufügen.",
  "services.domainRefusedBilling":
    "Ihrem Workspace können derzeit keine weiteren benutzerdefinierten Domains berechnet werden.",
  "services.domainRefusedPaymentAdmin":
    "Um weitere benutzerdefinierte Domains hinzuzufügen, fügen Sie Ihrem Workspace zuerst eine Karte hinzu.",
  "services.domainRefusedPaymentMember":
    "Um weitere benutzerdefinierte Domains hinzuzufügen, bitten Sie einen Workspace-Admin, eine Zahlungsmethode hinzuzufügen.",
  "services.domainRefusedPaymentCta": "Karte hinzufügen",
  "services.domainRefusedBillingAdmin":
    "Deinem Workspace können derzeit keine weiteren benutzerdefinierten Domains berechnet werden. Prüfe deine Abrechnungseinstellungen oder {support}, falls das Problem bestehen bleibt.",
  "services.domainRefusedBillingMember":
    "Ihrem Workspace können derzeit keine weiteren benutzerdefinierten Domains berechnet werden. Bitten Sie einen Workspace-Admin, die Abrechnungseinstellungen zu prüfen.",
  "services.domainRefusedBillingCta": "Abrechnung anzeigen",
  "services.domainDeletePairSuccess": "{name} und {sibling} entfernt",
  "services.domainDeleteSuccess": "{name} entfernt",
  "services.domainDeleteError": "{name} konnte nicht entfernt werden",
  "services.domainPropagateNote":
    "DNS und das TLS-Zertifikat werden im Hintergrund verteilt.",
  "services.domainDnsSubdomainGuidance":
    "Erstelle diesen Eintrag in der Zone {zone} bei deinem DNS-Anbieter. Der Host ist relativ zu dieser Zone. Verifizierung und TLS-Zertifikat erfolgen automatisch, sobald er aufgelöst wird.",
  "services.domainDnsWildcardChallenge":
    "Eine Wildcard-Domain braucht außerdem diesen Eintrag. Damit kann bex das TLS-Zertifikat der Domain ausstellen und erneuern.",
  "services.domainDnsApexFallback":
    "Kein ALIAS/ANAME oder CNAME-Flattening? Erstelle stattdessen diesen A-Eintrag für @. Er verweist deine Root-Domain auf die IP des bex-Load-Balancers.",
  "services.domainDnsAaaaHint":
    "Entferne alle bestehenden AAAA-Einträge (IPv6) für deine Domain, damit Datenverkehr und Zertifikatsprüfung bex erreichen.",
  "services.domainDnsCaaHint":
    "Hat deine Domain CAA-Einträge, füge Einträge für die Zertifizierungsstellen von bex hinzu: Let's Encrypt (letsencrypt.org) und Google Trust Services (pki.goog). Eine Wildcard-Domain braucht für jede zusätzlich einen issuewild-Eintrag.",
  "services.domainDnsApexGuidance":
    "Apex-Domains können keinen einfachen CNAME verwenden — erstelle diesen ALIAS/ANAME-Eintrag (oder CNAME-Flattening-Eintrag) in der Zone {zone} (@ steht für den Zone-Apex). Verifizierung und TLS erfolgen automatisch, sobald er aufgelöst wird, und bex richtet die Weiterleitung www ↔ Apex für dich ein.",
  "services.domainRecordType": "Typ",
  "services.domainRecordHost": "Host",
  "services.domainRecordTarget": "Ziel",
  "services.domainCopyHost": "{type}-Host für {domain} kopieren",
  "services.domainCopyTarget": "{type}-Ziel für {domain} kopieren",
  "services.domainDnsUnavailable":
    "Das DNS-Ziel ist noch nicht verfügbar — prüfe erneut, sobald der Service läuft.",
  "services.domainCopied": "In die Zwischenablage kopiert",
  "services.domainCopyError": "Kopieren in die Zwischenablage fehlgeschlagen",
  "services.domainRedirectsTo": "leitet weiter an {canonical}",
  "services.domainVerifySuccess": "{name} verifiziert",
  "services.domainVerifyError":
    "Wir konnten {name} nicht verifizieren. Erneut versuchen?",
  "services.platformSubdomainTitle": "Plattform-Subdomain",
  "services.platformSubdomainDescription":
    "Wenn aktiviert, bleibt dein Service zusätzlich zu allen benutzerdefinierten Domains unter seiner Plattform-Subdomain erreichbar. Deaktiviere sie, um ausschließlich über benutzerdefinierte Domains auszuliefern.",
  "services.platformSubdomainEnabled": "Aktiviert",
  "services.platformSubdomainDisabled": "Deaktiviert",
  "services.platformSubdomainPending":
    "Die Plattform-URL wird zugewiesen, sobald der Service läuft.",
  "services.platformSubdomainReachable":
    "Dein Service ist erreichbar unter {url}.",
  "services.platformSubdomainNotReachable":
    "Dein Service ist nicht erreichbar unter {url}.",
  "services.platformSubdomainToggleLabel": "Plattform-Subdomain umschalten",
  "services.platformSubdomainNeedsCustomDomain":
    "Füge eine benutzerdefinierte Domain hinzu, bevor du die Plattform-Subdomain entfernst.",
  "services.platformSubdomainDisableTitle": "Plattform-Subdomain deaktivieren",
  "services.platformSubdomainEnableTitle": "Plattform-Subdomain aktivieren",
  "services.platformSubdomainDisableBody":
    "Dieser Service ist unter {url} nicht mehr aus dem öffentlichen Internet erreichbar. bex liefert weiterhin Traffic für alle benutzerdefinierten Domains aus.",
  "services.platformSubdomainEnableBody":
    "Damit wird öffentlicher Internet-Traffic zu deinem Service unter {url} wieder aufgenommen.",
  "services.platformSubdomainSudoPrompt":
    "Gib unten {phrase} zur Bestätigung ein.",
  "services.platformSubdomainItsSubdomain": "seiner Plattform-Subdomain",
  "services.subdomainPolicyEnabled":
    "Die Plattform-Subdomain wurde für {name} aktiviert.",
  "services.subdomainPolicyDisabled":
    "Die Plattform-Subdomain wurde für {name} deaktiviert.",
  "services.subdomainPolicyEnableError":
    "Beim Aktivieren der Plattform-Subdomain ist ein Fehler aufgetreten. Bitte versuche es erneut.",
  "services.subdomainPolicyDisableError":
    "Beim Deaktivieren der Plattform-Subdomain ist ein Fehler aufgetreten. Bitte versuche es erneut.",
  "services.maintenanceModeTitle": "Wartungsmodus",
  "services.maintenanceModeDescription":
    "Nimm diesen Service hinter einer Wartungsseite offline, ohne ihn zu pausieren — seine Pods laufen weiter, nur der öffentliche Traffic wird umgeleitet.",
  "services.maintenanceModeEnabled": "Aktiviert",
  "services.maintenanceModeDisabled": "Deaktiviert",
  "services.maintenanceModeSwitchHint":
    "Jeder Host, den dieser Service bedient, antwortet mit der Wartungsseite.",
  "services.maintenanceModePaidOnly":
    "Der Wartungsmodus ist nur für kostenpflichtige Instanzen verfügbar.",
  "services.paidOnlyBadge": "Kostenpflichtig",
  "services.paidOnlyUpgrade": "Upgraden",
  "services.gatedFeature": "Gesperrte Funktion",
  "services.maintenanceModePendingPaidPlan":
    "Dieser Service läuft noch auf Free. Deploye ihn, um seinen gespeicherten Compute-Plan anzuwenden, und aktiviere dann den Wartungsmodus.",
  "services.maintenanceModeApplyingPaidPlan":
    "Dieser Service läuft noch auf Free. Du kannst den Wartungsmodus aktivieren, sobald das aktuelle Deployment abgeschlossen ist.",
  "services.maintenanceModeToggleLabel": "Wartungsmodus umschalten",
  "services.maintenanceModeUriLabel":
    "URL der benutzerdefinierten Wartungsseite",
  "services.maintenanceModeUriPlaceholder":
    "https://status.example.com/maintenance (optional)",
  "services.maintenanceModeUriHint":
    "Wird abgerufen und anstelle der Standardseite ausgeliefert. Lass das Feld leer, um die Standard-Wartungsseite von bex zu verwenden. Darf nicht auf die eigene URL dieses Service zeigen.",
  "services.maintenanceModeUriEdit": "URL der Wartungsseite bearbeiten",
  "services.maintenanceModeEnableAction": "Wartungsmodus aktivieren",
  "services.confirmMaintenanceModeTitle": "Wartungsmodus aktivieren?",
  "services.confirmMaintenanceModeBody":
    "{name} zeigt jedem Besucher eine Wartungsseite, bis du dies deaktivierst. Die Pods des Service laufen weiter.",
  "services.maintenanceModeEnabledSuccess": "Wartungsmodus aktiviert.",
  "services.maintenanceModeDisabledSuccess": "Wartungsmodus deaktiviert.",
  "services.maintenancePageSavedSuccess": "Wartungsseite gespeichert.",
  "services.maintenancePageClearedSuccess":
    "Standard-Wartungsseite wiederhergestellt.",
  "services.maintenanceModeError":
    "Der Wartungsmodus konnte nicht aktualisiert werden. Versuche es erneut.",
  "services.edgeCachingTitle": "Edge-Caching",
  "services.edgeCachingDescription":
    "Liefere statische Inhalte am Edge aus, um die Performance zu verbessern und die Last auf deinem Service zu verringern.",
  "services.edgeCachingFileTypesLabel": "Cachebare Dateitypen",
  "services.edgeCachingFileTypesHelp":
    "Lege fest, welche Dateitypen bex für deinen Service cachen darf. Mit {header}-Headern kannst du dieses Verhalten feinjustieren.",
  "services.edgeCachingFileTypesEdit": "Cachebare Dateitypen bearbeiten",
  "services.edgeCachingOptionNone": "Keine",
  "services.edgeCachingOptionNoneDesc":
    "Deaktiviere Edge-Caching und liefere alle Inhalte direkt von deinem Service aus.",
  "services.edgeCachingOptionStatic": "Gängige statische Dateien",
  "services.edgeCachingOptionStaticDesc":
    "Cacht nur Dateitypen, die üblicherweise statisch sind, etwa Bilder und PDFs. Einschließlich JS und CSS, aber nicht HTML oder JSON.",
  "services.edgeCachingOptionAll": "Alle Dateien (fortgeschritten)",
  "services.edgeCachingOptionAllDesc":
    "Cacht alle Antworten dieses Service, sofern kein Cache-Control- oder Set-Cookie-Header es verhindert.",
  "services.edgeCachingPaidOnly":
    "Edge-Caching ist nur für kostenpflichtige Instanzen verfügbar.",
  "services.edgeCachingLastPurged": "Zuletzt geleert",
  "services.edgeCachingLastPurgedHelp":
    "Das Leeren des Caches macht gecachte Dateien sofort ungültig, damit die neuesten Inhalte angezeigt werden. Ideal nach Hotfixes oder bei veralteten Inhalten.",
  "services.edgeCachingLastPurgedNever": "Nie",
  "services.edgeCachingLastPurgedBy": "{time} von {member}",
  "services.edgeCachingSaveError":
    "Das Cache-Profil konnte nicht gespeichert werden. Versuche es erneut.",
  "services.edgeCachingPurgeAction": "Cache leeren",
  "services.edgeCachingPurgeConfirmTitle": "Edge-Cache leeren?",
  "services.edgeCachingPurgeConfirmBody":
    "Diese Aktion entfernt alle gecachten Dateien vom Edge, damit Nutzer die neuesten Inhalte erhalten. Du kannst diese Aktion nicht rückgängig machen.",
  "services.edgeCachingPurgeConfirmAction": "Bestätigen und leeren",
  "services.edgeCachingPurgeError":
    "Der Cache konnte nicht geleert werden. Versuche es erneut.",
  "services.edgeCachingEnableConfirmTitle": "Edge-Caching aktivieren?",
  "services.edgeCachingEnableConfirmHeaders":
    "Statische Assets werden anhand der Cache-Control-Header deiner App am Edge gecacht.",
  "services.edgeCachingEnableConfirmRedeploy":
    "Der Cache wird bei einem erneuten Deployment automatisch geleert.",
  "services.edgeCachingEnableConfirmNoteTitle": "Hinweis zu Logs und Metriken",
  "services.edgeCachingEnableConfirmNoteLead":
    "Gecachte Antworten erreichen deinen Anwendungsserver nicht. Diese Anfragen:",
  "services.edgeCachingEnableConfirmNoteAbsent":
    "erscheinen nicht in den Service-Logs oder Anfragemetriken",
  "services.edgeCachingEnableConfirmNoteLogged":
    "werden nur protokolliert, wenn sie den Cache verfehlen oder ihn ausdrücklich umgehen (z. B. Cache-Control: no-store)",
  "services.edgeCachingEnableConfirmNoteLower":
    "können das Anfragevolumen in Logs oder Dashboards niedriger erscheinen lassen",
  "services.edgeCachingEnableConfirmAction": "Bestätigen",
  "services.edgeCachingPendingActivate":
    "Wird wirksam, sobald dein nächstes Deployment den kostenpflichtigen Compute-Tarif aktiviert.",
  "services.edgeCachingApplyingActivate":
    "Wird wirksam, sobald das aktuelle Deployment abgeschlossen ist und den kostenpflichtigen Compute-Tarif aktiviert.",
  "services.edgeCachingPendingStop":
    "Edge-Caching bleibt aktiv, bis dein nächstes Deployment den Free-Tarif anwendet.",
  "services.edgeCachingApplyingStop":
    "Edge-Caching bleibt aktiv, bis das aktuelle Deployment abgeschlossen ist und den Free-Tarif anwendet.",
  "services.runtimeLabel": "Runtime",
  "services.runtimePlaceholder": "Runtime auswählen",
  "services.maintenanceModeBannerTitle": "Wartungsmodus ist aktiv",
  "services.maintenanceModeBannerBody":
    "Besucher sehen eine Wartungsseite statt dieses Service. Die Pods laufen weiter — deaktiviere den Wartungsmodus in den Einstellungen, um wieder normal auszuliefern.",
  "services.autoDeployDisabledTitle":
    "Auto-Deploy wurde deaktiviert, um versehentliche Deploys zu verhindern.",
  "services.autoDeployDisabledRollback":
    "Dieser Service wurde auf einen früheren Deploy zurückgesetzt.",
  "services.autoDeployDisabledManualDeploy":
    "Dieser Service wurde mit einem bestimmten Commit deployt.",
  "services.autoDeployDisabledSettings": "Auto-Deploy-Einstellungen",
  "services.deployTitle": "Deployment",
  "services.deployDescription": "Wie dieser Cron Job läuft.",
  "services.deploySuccess": "Cron-Job-Einstellungen gespeichert.",
  "services.cronScheduleSaved": "Der nächste Lauf folgt dem neuen Zeitplan.",
  "services.cronCommandSaved":
    "Ein Deployment wendet den neuen Befehl an; spätere Läufe verwenden ihn.",
  "services.deployError":
    "Cron-Job-Einstellungen konnten nicht gespeichert werden. Bitte versuche es erneut.",
  "services.deployRefreshFailed":
    "Cron-Job-Einstellungen gespeichert, aber diese Seite konnte nicht aktualisiert werden. Versuche es erneut oder lade neu, um die gespeicherten Einstellungen zu sehen.",
  "services.deployRefreshPending":
    "Einstellungen gespeichert — warte auf einen frischen Lesevorgang, bevor du weiter bearbeitest.",
  "services.deployScheduleLabel": "Zeitplan",
  "services.cronScheduleHelp": "Der Zeitplan für den Befehl als {link}",
  "services.cronScheduleHelpLink": "Cron-Ausdruck.",
  "services.deploySchedulePlaceholder": "*/5 * * * *",
  "services.deployScheduleEdit": "Zeitplan bearbeiten",
  "services.deployCommandEdit": "Befehl bearbeiten",
  "services.cronScheduleNeverFires":
    "Dieser Zeitplan wird nie ausgelöst: Kein Datum passt zu seinem Tag des Monats und seinem Monat (z. B. ist 31 2 der 31. Februar).",
  "services.deployScheduleError":
    "Gib einen gültigen Cron-Ausdruck mit 5 Feldern ein, z. B. 0 * * * *.",
  "services.deployScheduleRequired": "Der Zeitplan ist erforderlich.",
  "services.deployCommandLabel": "Befehl",
  "services.deployCommandPlaceholder": "z. B. python script.py",
  "services.deployCommandHint":
    "Optional: Überschreibe die CMD- und ENTRYPOINT-Anweisungen deiner Dockerfile mit einem anderen Befehl zum Starten deines Dienstes.",
  "services.deployCommandNativeHint":
    "Der Befehl, der regelmäßig ausgeführt wird.",
  "services.deployCommandRequired": "Der Befehl ist erforderlich.",
  "services.buildTitle": "Build",
  "services.buildDescription":
    "Konfiguriere, wie bex deinen Service aus deinem Repository baut.",
  "services.deploySectionTitle": "Deployment",
  "services.deploySectionDescription":
    "Konfiguriere, wie bex deinen Service deployt und ausführt.",
  "services.buildDeploySourceLabel": "Quelle",
  "services.buildDeploySourceHint":
    "Das Git-Repository, aus dem dieser Service gebaut wird. Wähle eines deiner verbundenen Repositorys oder füge eine Repository-URL ein.",
  "services.buildDeploySourcePlaceholder": "https://github.com/owner/repo",
  "services.buildDeploySourceEdit": "Quelle bearbeiten",
  "services.buildDeploySourceConfirmTitle": "Quelle auf {value} wechseln?",
  "services.buildDeployBranchLabel": "Branch",
  "services.buildDeployBranchHint":
    "Der Git-Branch, der gebaut und deployt wird.",
  "services.buildDeployBranchEmpty": "main",
  "services.buildDeployBranchPlaceholder": "main",
  "services.buildDeployBranchEdit": "Branch bearbeiten",
  "services.buildDeployBranchConfirmTitle": "Branch auf „{value}“ ändern?",
  "services.buildDeployRootDirLabel": "Stammverzeichnis",
  "services.buildDeployRootDirOptional": "Optional",
  "services.buildDeployRootDirHint":
    "Wenn festgelegt, werden Befehle aus diesem Verzeichnis statt aus dem Repository-Stammverzeichnis ausgeführt. Codeänderungen außerhalb davon lösen keinen automatischen Deploy aus, sofern sie keinem eingeschlossenen Build-Filterpfad entsprechen. Wird am häufigsten bei einem Monorepo verwendet.",
  "services.buildDeployRootDirPlaceholder": "z. B. backend",
  "services.buildDeployEdit": "Stammverzeichnis bearbeiten",
  "services.buildDeployCancel": "Abbrechen",
  "services.verifyRootDirTitle": "Einstellungen überprüfen",
  "services.verifyRootDirDescription":
    "Die folgenden Einstellungen beziehen sich auf das Stammverzeichnis. Bitte überprüfen und aktualisieren Sie sie bei Bedarf.",
  "services.verifyRootDirSubmit": "Felder aktualisieren",
  "services.buildDeploySuccess": "Stammverzeichnis aktualisiert.",
  "services.buildDeployError":
    "Das Stammverzeichnis konnte nicht aktualisiert werden. Bitte versuche es erneut.",
  "services.sourceUpdateSuccess": "Quelle aktualisiert.",
  "services.sourceUpdateDeploying":
    "Quelle aktualisiert. Neues Deployment wird gestartet.",
  "services.sourceUpdateError":
    "Die Quelle konnte nicht aktualisiert werden. Bitte versuche es erneut.",
  "services.sourceImageTitle": "Image",
  "services.sourceBuildDescription": "Die Build-Quelle für deinen {type}",
  "services.sourceCredentialLabel": "Zugangsdaten",
  "services.sourceNoCredentials": "Keine Zugangsdaten",
  "services.sourceImageDescription": "Die Image-Quelle für deinen {type}",
  "services.sourceDialogDescription":
    "Wähle ein Git-Repository, eine vorhandene Build-Quelle oder ein Docker-Image. Beim Absenden startet ein neues Deployment.",
  "services.sourceDialogDescriptionStatic":
    "Wähle ein Git-Repository für diese Static Site. Beim Absenden startet ein neues Deployment.",
  "services.sourceMissing": "Nicht konfiguriert",
  "services.sourceRepoAccessLostTitle":
    "Die GitHub-App von bex kann dieses Repository nicht lesen",
  "services.sourceRepoAccessLostBody":
    "Pushes deployen diesen Service nicht mehr. Wurde das Repository in ein anderes GitHub-Konto verschoben, installiere die GitHub-App in diesem Konto; andernfalls gib der App wieder Zugriff auf das Repository.",
  "services.sourceEdit": "Bearbeiten",
  "services.sourceDialogTitle": "Quelle aktualisieren",
  "services.sourcePickerLabel": "Quelle auswählen",
  "services.sourceBranchHint":
    "Wähle einen Branch oder gib einen ein, der nicht aufgeführt ist.",
  "services.sourceBranchEmpty":
    "Keine passenden Branches. Gib einen Branch-Namen ein.",
  "services.sourceTabBuildSource": "Build-Quelle",
  "services.sourceBuildSourceLabel": "Build-Quelle",
  "services.sourceBuildSourceBuildsFrom": "Gebaut aus",
  "services.sourceBuildSourceEmpty":
    "Dieser Workspace hat noch keine Build-Quellen. Erstelle eine über die API oder MCP und verknüpfe hier Services damit.",
  "services.sourceBuildSourceLoadError":
    "Die Build-Quellen dieses Workspace konnten nicht geladen werden. Schließe den Dialog und versuche es erneut.",
  "services.sourceBuildSourcePlaceholder": "Build-Quelle auswählen",
  "services.sourceBuildSourceStartHint":
    "Diese Build-Quelle verwendet eine native Runtime, daher braucht der Service einen eigenen Startbefehl.",
  "services.sourceBuildCommandOptionalHint":
    "Optional. Leer lassen, um die Dateien des Repositorys direkt zu veröffentlichen.",
  "services.sourcePublishDirectoryRequired":
    "Gib ein Veröffentlichungsverzeichnis ein.",
  "services.sourceDeploy": "Deployen",
  "services.sourceDeploying": "Wird deployt",
  "services.sourceConnect": "Verbinden",
  "services.sourceConnecting": "Wird verbunden",
  "services.startCommandLabel": "Startbefehl",
  "services.dockerCommandLabel": "Docker-Befehl",
  "services.startCommandHint":
    "Der Befehl, der diesen Service nach einem erfolgreichen Build startet.",
  "services.startCommandConfirmEmpty": "den Standardbefehl",
  "services.startCommandPlaceholder": "z. B. npm start",
  "services.startCommandEdit": "Startbefehl bearbeiten",
  "services.dockerCommandEdit": "Docker-Befehl bearbeiten",
  "services.dockerCommandPlaceholder": "z. B. bin/server",
  "services.startCommandConfirmTitle": "Startbefehl auf {value} ändern?",
  "services.dockerCommandConfirmTitle": "Docker-Befehl auf {value} ändern?",
  "services.startCommandConfirmBody":
    "Der Service wird mit dem neuen Befehl neu deployt. Laufende Anfragen werden beendet, bevor alte Instanzen ersetzt werden.",
  "services.startCommandConfirmBodyNeverLive":
    "Der Service wird mit dem neuen Befehl deployt. Noch wird nichts ausgeliefert — er geht live, sobald ein Deployment erfolgreich ist.",
  "services.startCommandSuccess": "Startbefehl aktualisiert.",
  "services.startCommandError":
    "Der Startbefehl konnte nicht aktualisiert werden. Bitte versuche es erneut.",
  "services.dockerCommandSuccess": "Docker-Befehl aktualisiert.",
  "services.dockerCommandError":
    "Der Docker-Befehl konnte nicht aktualisiert werden. Bitte versuche es erneut.",
  "services.buildCommandLabel": "Build-Befehl",
  "services.buildCommandHint":
    "bex führt diesen Befehl aus, um deine App vor jedem Deploy zu bauen.",
  "services.buildCommandHintStatic":
    "bex führt diesen Befehl aus, um deine App vor jedem Deploy zu bauen. Lass das Feld leer, um den Build-Befehl zu überspringen.",
  "services.buildCommandConfirmRemoveTitle": "Build-Befehl entfernen?",
  "services.buildCommandBlank": "Darf nicht leer sein",
  "services.buildCommandPlaceholder": "npm run build",
  "services.buildCommandEdit": "Build-Befehl bearbeiten",
  "services.buildCommandConfirmTitle": "Build-Befehl auf {value} ändern?",
  "services.buildCommandConfirmBody":
    "Der Service wird mit dem neuen Build-Befehl neu deployt. Bestehende Anfragen werden abgearbeitet, bevor alte Instanzen ersetzt werden.",
  "services.buildCommandConfirmBodyNeverLive":
    "Der Service wird mit dem neuen Build-Befehl gebaut und deployt. Noch wird nichts ausgeliefert — er geht live, sobald ein Deployment erfolgreich ist.",
  "services.buildCommandConfirmBodyStatic":
    "Dadurch startet ein Neu-Build mit dem neuen Build-Befehl. Deine Site liefert weiterhin ihre aktuell veröffentlichte Version aus, bis der neue Build erfolgreich veröffentlicht wurde.",
  "services.buildCommandConfirmBodyCron":
    "Dadurch startet ein Neu-Build mit dem neuen Build-Befehl. Künftige geplante Läufe verwenden den neuen Build, sobald er erfolgreich ist.",
  "services.staticBuildConfirmBodyNeverLive":
    "Dadurch startet ein Build mit der Änderung. Deine Site ist noch nicht veröffentlicht — sie geht live, sobald dieser Build erfolgreich ist.",
  "services.buildCommandSuccess": "Build-Befehl aktualisiert.",
  "services.buildCommandError":
    "Der Build-Befehl konnte nicht aktualisiert werden. Bitte versuche es erneut.",
  "services.dockerfilePathLabel": "Dockerfile-Pfad",
  "services.dockerfilePathHint":
    "Pfad zum Dockerfile, relativ zum Stammverzeichnis. Lass das Feld leer, um Dockerfile zu verwenden.",
  "services.dockerfilePathConfirmEmpty": "das Standard-Dockerfile",
  "services.dockerfilePathPlaceholder": "z. B. docker/Dockerfile.prod",
  "services.dockerfilePathEdit": "Dockerfile-Pfad bearbeiten",
  "services.dockerfilePathConfirmTitle": "Dockerfile-Pfad auf {value} ändern?",
  "services.dockerfilePathConfirmBody":
    "Der Service wird aus dem ausgewählten Dockerfile neu gebaut und das resultierende Image deployt.",
  "services.dockerfilePathSuccess": "Dockerfile-Pfad aktualisiert.",
  "services.dockerfilePathError":
    "Der Dockerfile-Pfad konnte nicht aktualisiert werden. Bitte versuche es erneut.",
  "services.dockerContextLabel": "Docker-Build-Kontextverzeichnis",
  "services.dockerContextHint":
    "Build-Kontext, relativ zum Stammverzeichnis. Lass das Feld leer, um das Stammverzeichnis zu verwenden.",
  "services.dockerContextConfirmEmpty": "das Stammverzeichnis",
  "services.dockerContextPlaceholder": "z. B. .",
  "services.dockerContextEdit": "Docker-Build-Kontextverzeichnis bearbeiten",
  "services.dockerContextConfirmTitle":
    "Docker-Build-Kontextverzeichnis auf {value} ändern?",
  "services.dockerContextConfirmBody":
    "Der Service wird mit dem neuen Build-Kontext neu gebaut und das resultierende Image deployt.",
  "services.dockerContextSuccess":
    "Docker-Build-Kontextverzeichnis aktualisiert.",
  "services.dockerContextError":
    "Das Docker-Build-Kontextverzeichnis konnte nicht aktualisiert werden. Bitte versuche es erneut.",
  "services.buildFilterLabel": "Build-Filter",
  "services.buildFilterHint":
    "Löse nur dann ein Deployment aus, wenn ein Git-Push passende Dateien ändert. Pfade sind Glob-Muster relativ zum Repository-Stamm, auch wenn ein Stammverzeichnis festgelegt ist (z. B. src/**, **/*.md).",
  "services.buildFilterIncludedTitle": "Eingeschlossene Pfade",
  "services.buildFilterIncludedHint":
    "Ein Push deployt nur, wenn eine geänderte Datei zu einem dieser Muster passt, auch außerhalb des Stammverzeichnisses. Leer bedeutet, dass jeder Pfad im Stammverzeichnis eingeschlossen ist.",
  "services.buildFilterIncludedPlaceholder": "z. B. src/**",
  "services.buildFilterAddIncluded": "Eingeschlossenen Pfad hinzufügen",
  "services.buildFilterRemoveIncluded": "Eingeschlossenen Pfad entfernen",
  "services.buildFilterIgnoredTitle": "Ignorierte Pfade",
  "services.buildFilterIgnoredHint":
    "Eine geänderte Datei, die zu einem dieser Muster passt, löst nie ein Deployment aus, auch wenn sie zugleich zu einem eingeschlossenen Pfad passt.",
  "services.buildFilterIgnoredPlaceholder": "z. B. docs/**",
  "services.buildFilterAddIgnored": "Ignorierten Pfad hinzufügen",
  "services.buildFilterRemoveIgnored": "Ignorierten Pfad entfernen",
  "services.buildPathTooLong": "Höchstens 512 Bytes",
  "services.buildPathControlChar":
    "Darf kein Steuerzeichen und keinen Tabulator enthalten",
  "services.buildPathBackslash": "Verwende / als Pfadtrenner, nicht \\",
  "services.buildPathAbsolute":
    "Muss relativ zum Repository sein und darf nicht mit / beginnen",
  "services.buildPathDotDot": "Muss im Repository bleiben: kein .. Segment",
  "services.buildPathEmptySegment":
    "Darf kein leeres Segment enthalten: kein // und kein abschließendes /",
  "services.buildFilterUnclosedClass":
    "Eine [ wird nie durch ein ] geschlossen",
  "services.healthCheckPathSlash":
    "Muss mit / beginnen oder für eine reine Port-Prüfung leer sein",
  "services.buildFilterSave": "Build-Filter speichern",
  "services.buildFilterSuccess": "Build-Filter aktualisiert.",
  "services.buildFilterError":
    "Die Build-Filter konnten nicht aktualisiert werden. Bitte versuche es erneut.",
  "services.preDeployLabel": "Pre-Deploy-Befehl",
  "services.preDeployHint":
    "Wird einmal mit dem neuen Image ausgeführt, bevor es Traffic bedient (z. B. eine Datenbankmigration). Ein Exit-Code ungleich null lässt das Deployment fehlschlagen und die vorherige Version live.",
  "services.preDeployPaidOnly":
    "Der Pre-Deploy-Befehl ist nur für kostenpflichtige Instanzen verfügbar.",
  "services.preDeployPlaceholder": "z. B. npm run migrate",
  "services.preDeployEdit": "Pre-Deploy-Befehl bearbeiten",
  "services.healthCheckPathConfirmTitle":
    "Health-Check-Pfad auf {value} ändern?",
  "services.healthCheckPathConfirmEmpty": "eine TCP-Prüfung",
  "services.preDeployConfirmTitle": "Pre-Deploy-Befehl auf {value} ändern?",
  "services.preDeployConfirmEmpty": "keinen Pre-Deploy-Befehl",
  "services.settingRedeployConfirmBody":
    "Der Service wird mit der neuen Einstellung neu deployt. Laufende Anfragen werden beendet, bevor alte Instanzen ersetzt werden.",
  "services.settingRedeployConfirmBodyNeverLive":
    "Der Service wird mit der neuen Einstellung deployt. Noch wird nichts ausgeliefert — er geht live, sobald ein Deployment erfolgreich ist.",
  "services.preDeployConfirmBody":
    "Der Service wird neu deployt, und der neue Befehl läuft, bevor das neue Release live geht. Laufende Anfragen werden beendet, bevor alte Instanzen ersetzt werden.",
  "services.preDeployConfirmBodyNeverLive":
    "Der Service wird deployt, und der neue Befehl läuft, bevor das Release live geht. Noch wird nichts ausgeliefert — er geht live, sobald ein Deployment erfolgreich ist.",
  "services.preDeploySuccess":
    "Pre-Deploy-Befehl aktualisiert. Ein neues Deployment wurde gestartet.",
  "services.preDeployError":
    "Der Pre-Deploy-Befehl konnte nicht aktualisiert werden. Bitte versuche es erneut.",
  "services.autoDeployLabel": "Auto-Deploy",
  "services.autoDeployOnCommit": "Bei Commit",
  "services.autoDeployAfterChecks": "Nach bestandenen CI-Prüfungen",
  "services.autoDeployOn": "Ein",
  "services.autoDeployOff": "Aus",
  "services.autoDeployEdit": "Auto-Deploy bearbeiten",
  "services.autoDeployViaGitHub":
    "Ein Push auf den verfolgten Branch deployt automatisch über die GitHub-App.",
  "services.autoDeployViaWebhook":
    "Ein Push deployt nur, wenn der manuelle Git-Webhook des Repositorys mit dem BEX_WEBHOOK_SECRET dieser Installation konfiguriert ist.",
  "services.autoDeployUnavailable":
    "Auto-Deploy kann für dieses Repository nicht laufen: GitHub sendet bex seine Pushes nicht. Verbinde das Repository über die GitHub-App oder löse Deployments mit dem Deploy Hook aus.",
  "services.autoDeployUnavailableCron":
    "Auto-Deploy kann für dieses Repository nicht laufen: GitHub sendet bex seine Pushes nicht. Verbinde das Repository über die GitHub-App oder deploye mit „Manueller Build“ auf der Seite „Deployments“.",
  "services.autoDeployDeliveryUnknown":
    "Es wird geprüft, wie ein Push auf den verfolgten Branch bex erreicht… Wenn das anhält, ist GitHub nicht erreichbar und die Zustellmethode kann nicht bestätigt werden.",
  "services.autoDeployOnSuccess": "Auto-Deploy eingeschaltet.",
  "services.autoDeployChecksSuccess":
    "Auto-Deploy wartet jetzt auf bestandene CI-Prüfungen.",
  "services.autoDeployOffSuccess": "Auto-Deploy ausgeschaltet.",
  "services.autoDeployError":
    "Auto-Deploy konnte nicht geändert werden. Bitte versuche es erneut.",
  "services.deployHookTitle": "Deploy Hook",
  "services.deployHookDescription":
    "Löse ein Deployment aus CI mit einer einzigen geheimen URL aus.",
  "services.deployHookURLLabel": "Deploy-Hook-URL",
  "services.deployHookReveal": "Deploy-Hook-URL anzeigen",
  "services.deployHookHide": "Deploy-Hook-URL ausblenden",
  "services.deployHookCopy": "Deploy-Hook-URL kopieren",
  "services.deployHookCopied": "Deploy-Hook-URL kopiert.",
  "services.deployHookCopyError":
    "Die Deploy-Hook-URL konnte nicht kopiert werden.",
  "services.deployHookSecretHint":
    "Halte diese URL geheim. Jeder, der sie hat, kann diesen Service ohne API-Schlüssel deployen.",
  "services.deployHookRegenerate": "Hook neu generieren",
  "services.deployHookRegenerateTitle": "Deploy Hook neu generieren?",
  "services.deployHookRegenerateWarning":
    "Die aktuelle URL funktioniert sofort nicht mehr. Aktualisiere jedes CI-System, jeden Cron Job und jede Integration, die sie verwendet.",
  "services.deployHookCancel": "Abbrechen",
  "services.deployHookRegenerateConfirm": "Neu generieren",
  "services.deployHookRegenerated":
    "Deploy Hook neu generiert. Die alte URL funktioniert nicht mehr.",
  "services.deployHookRegenerateError":
    "Der Deploy Hook konnte nicht neu generiert werden. Bitte versuche es erneut.",
  "services.deployHookLoadError":
    "Die Deploy-Hook-URL konnte nicht geladen werden.",
  "services.colType": "Typ",
  "services.typeWeb": "Web Service",
  "services.typePrivate": "Private Service",
  "services.typeWorker": "Background Worker",
  "services.typeCron": "Cron Job",
  "services.typeStatic": "Static Site",
  "services.staticCancel": "Abbrechen",
  "services.publishPathEscapes":
    "Dieser Pfad verlässt das Repository. Ein Veröffentlichungsverzeichnis wird vom Stammverzeichnis aus aufgelöst, entferne daher die .. Segmente.",
  "services.publishPathControlChar":
    "Darf kein Steuerzeichen und keinen Zeilenumbruch enthalten",
  "services.publishPathLabel": "Veröffentlichungsverzeichnis",
  "services.publishPathPlaceholder": "dist",
  "services.publishPathEdit": "Veröffentlichungsverzeichnis bearbeiten",
  "services.publishPathHint":
    "Der relative Pfad des Verzeichnisses mit den gebauten Assets, die veröffentlicht werden. Beispiele: {build}, {dist} und {frontend}.",
  "services.publishPathSaved": "Veröffentlichungsverzeichnis aktualisiert",
  "services.publishPathRepublishNote":
    "Die Site wird in Kürze neu veröffentlicht.",
  "services.publishPathError":
    "Das Veröffentlichungsverzeichnis konnte nicht aktualisiert werden",
  "services.routesTitle": "Redirects & Rewrites",
  "services.routesHint":
    "Wird der Reihe nach abgeglichen, der erste Treffer gewinnt. Ein Redirect gibt 301 zurück; ein Rewrite liefert einen anderen Pfad aus (ein SPA-Fallback schreibt /* auf /index.html um). Ein :name-Segment erfasst ein Pfadsegment, z. B. /blog/posts/:postid → /blog/:postid.",
  "services.routeAdd": "Regel hinzufügen",
  "services.routeType": "Aktion",
  "services.routeSource": "Quelle",
  "services.routeDestination": "Ziel",
  "services.routeRewrite": "Rewrite",
  "services.routeRedirect": "Redirect",
  "services.routeTypeAria": "Aktion von Regel {n}",
  "services.routeSourceAria": "Quelle von Regel {n}",
  "services.routeDestinationAria": "Ziel von Regel {n}",
  "services.routeMoveUp": "Regel {n} nach oben verschieben",
  "services.routeMoveDown": "Regel {n} nach unten verschieben",
  "services.routeRemove": "Regel {n} entfernen",
  "services.routesLimitReached": "Maximum von {max} Regeln erreicht.",
  "services.routesLimitExceeded":
    "Maximal {max} Regeln sind zulässig. Entferne überzählige Regeln zum Speichern.",
  "services.routesSave": "Routen speichern",
  "services.staticRuleRequired": "Erforderlich",
  "services.staticRulePathSlash": "Muss ein Pfad sein, der mit / beginnt",
  "services.staticRuleExternalHost":
    "Verwende eine einfache http(s)-URL mit festem Host, z. B. https://example.org/new",
  "services.staticRuleRewritePublicHost":
    "Muss ein öffentlich erreichbarer Host sein, keine private, Loopback-, Link-Local- oder interne Adresse",
  "services.staticRuleLocalPath":
    "Muss ein Pfad auf dieser Site sein, nicht //host",
  "services.staticRuleDestinationPathOrUrl":
    "Muss ein Pfad oder eine http(s)-URL sein",
  "services.staticRuleFixRows":
    "Korrigiere die markierten Zeilen, um zu speichern.",
  "services.staticRuleEmptyRow":
    "Fülle die leere Zeile aus oder entferne sie, um zu speichern.",
  "services.staticRuleRow": "Zeile {row}:",
  "services.staticRulePathTooLong": "Höchstens 2048 Bytes",
  "services.staticRuleSourceRepeatsPlaceholder":
    "Jeder :name darf in der Quelle nur einmal vorkommen",
  "services.staticRuleUndeclaredPlaceholder":
    "Verwendet einen :name, den die Quelle nicht deklariert",
  "services.staticRuleHeaderNameTooLong": "Höchstens 256 Zeichen",
  "services.staticRuleHeaderNameInvalid": "Kein gültiger HTTP-Header-Name",
  "services.staticRuleHeaderNameReserved":
    "Dieser Header wird vom Server gesetzt und kann nicht überschrieben werden",
  "services.staticRuleHeaderValueTooLong": "Höchstens 4096 Bytes",
  "services.staticRuleHeaderValueInvalid":
    "Enthält ein Zeichen, das ein Header-Wert nicht enthalten kann",
  "services.staticRuleCookieDomain":
    "Set-Cookie kann bei geteiltem Hosting keine Domain setzen",
  "services.staticRoutesSaved": "Routen aktualisiert",
  "services.staticRoutesError": "Die Routen konnten nicht aktualisiert werden",
  "services.headersTitle": "Antwort-Header",
  "services.headersHint":
    "Benutzerdefinierte Antwort-Header, die Antworten hinzugefügt werden, deren Pfad passt. Header zur Body-Rahmung und Verbindung wie Content-Length werden vom Server gesetzt und können nicht überschrieben werden. Setze Content-Encoding nur für Dateien, die tatsächlich komprimiert gespeichert sind.",
  "services.headerAdd": "Header hinzufügen",
  "services.headerPath": "Pfad",
  "services.headerName": "Name",
  "services.headerValue": "Wert",
  "services.headerPathAria": "Pfad von Header {n}",
  "services.headerNameAria": "Name von Header {n}",
  "services.headerValueAria": "Wert von Header {n}",
  "services.headerRemove": "Header {n} entfernen",
  "services.headersLimitReached": "Maximum von {max} Headern erreicht.",
  "services.headersLimitExceeded":
    "Maximal {max} Header sind zulässig. Entferne überzählige Header zum Speichern.",
  "services.headersSave": "Header speichern",
  "services.staticHeadersSaved": "Header aktualisiert",
  "services.staticHeadersError": "Die Header konnten nicht aktualisiert werden",
  "services.typeUnknown": "Service",
  "services.cronRunColDuration": "Dauer",
  "services.cronRunStatusSucceeded": "Lauf erfolgreich",
  "services.cronRunStatusFailed": "Lauf fehlgeschlagen",
  "services.cronRunStatusCanceled": "Abgebrochen",
  "services.cronRunStatusInProgress": "Läuft",
  "services.cronRunStatusLastSuccessful": "Letzter erfolgreicher Lauf",
  "services.cronRunCancel": "Abbrechen",
  "services.cronRunCancelError":
    "Der Cron-Lauf konnte nicht abgebrochen werden.",
  "services.cronTriggerRun": "Lauf auslösen",
  "services.cronTriggerError":
    "Der Lauf konnte nicht ausgelöst werden. Versuch es gleich noch einmal.",
  "services.cronTriggerForbidden":
    "Du hast keine Berechtigung, diesen Cron Job auszuführen.",
  "services.cronTriggerNoBuild":
    "Kein erfolgreicher Build gefunden. Sieh dir {deploys} an.",
  "services.cronTriggerSuspended":
    "Setze diesen Cron Job fort, um einen Lauf auszulösen.",
  "services.cronRunsLoadMore": "Mehr laden",
  "services.cronRunsLoadingMore": "Wird geladen…",
  "services.cronRunsLoadError": "Cron-Läufe konnten nicht geladen werden.",
  "services.cronRunsLoadFailed":
    "Leider konnten die Läufe dieses Cron Jobs nicht geladen werden. Lade die Seite neu und versuch es noch einmal.",
  "services.cronRunsSearchPlaceholder": "Cron-Job-Läufe durchsuchen",
  "services.cronRunsSearchClear": "Suche löschen",
  "services.cronRunsColRun": "Lauf",
  "services.cronRunsColTrigger": "Auslöser",
  "services.cronRunTitle": "Cron-Job-Lauf",
  "services.cronRunStartedAgo": "Gelaufen {timestamp}",
  "services.cronRunBy": "von {user}",
  "services.cronRunByYou": "von dir",
  "services.cronRunCanceledBy": "Abgebrochen von {user}",
  "services.cronRunCanceledByYou": "Von dir abgebrochen",
  "services.cronRunTriggerScheduled": "Geplant",
  "services.cronRunTriggerManual": "Manuell",
  "services.cronRunsNoMatchTitle": "Keine passenden Ergebnisse",
  "services.cronRunsNoMatchBody":
    "Nicht gefunden, was du suchst? Passe deine Suche an und prüfe sie auf Tippfehler.",
  "services.cronRunsResetSearch": "Suche zurücksetzen",
  "services.cronRunsEmptyRecentTitle":
    "Dieser Cron Job ist in den letzten 90 Tagen nicht gelaufen.",
  "services.cronRunsEmptyRecentBody":
    "Du kannst einen Lauf manuell auslösen oder auf den nächsten geplanten Lauf warten.",
  "services.cronRunsEmptyNeverTitle":
    "Dieser Cron Job ist noch nicht gelaufen.",
  "services.cronRunsEmptyNeverBody":
    "Er läuft, sobald sein erster Build fertig ist, oder du löst einen Lauf manuell aus.",
  "services.cronRunsCount_one": "{count} Lauf",
  "services.cronRunsCount_other": "{count} Läufe",
  "services.deleteOrSuspendTitle": "Löschen oder pausieren",
  "services.deleteConfirmPrompt": "Gib unten {phrase} zur Bestätigung ein.",
  "services.deleteCancel": "Abbrechen",
  "services.deleteServiceType": "{type} löschen",
  "services.deleteConfirmResources":
    "Alle Ressourcen von {name} funktionieren sofort nicht mehr. Diese Aktion kann nicht rückgängig gemacht werden.",
  "services.deleteConfirmQuestion":
    "Möchtest du diesen Service ({type}) wirklich löschen?",
  "services.deleteFailed":
    "Der Service konnte nicht vollständig gelöscht werden. Erneut versuchen?",
  "services.suspendServiceType": "{type} pausieren",
  "services.resumeServiceType": "{type} fortsetzen",
  "services.suspendNotBilled": "Pausierte Services werden dir nicht berechnet.",
  "services.suspendConfirmBody":
    "Bitte bestätige, dass du {name} pausieren möchtest.",
  "services.suspendConfirmPrompt": "Gib unten {phrase} zur Bestätigung ein.",
  "services.toastSuspended": "{name} wurde pausiert.",
  "services.toastSuspendError":
    "Beim Pausieren von {name} ist ein Fehler aufgetreten. Versuche es erneut.",
  "services.buildAndDeployTitle": "Build & Deployment",
  "services.deleteSuccess": "{name} gelöscht",
  "services.newServiceButton": "Neuer Service",
  "services.createTitle": "Neuer Service",
  "services.createWebTitle": "Neuer Web Service",
  "services.createWebDescription":
    "Deploye einen Web Service aus einem Git-Repository oder Docker-Image.",
  "services.createPrivateTitle": "Neuer Private Service",
  "services.createPrivateDescription":
    "Deploye einen Private Service aus einem Git-Repository oder Docker-Image.",
  "services.createWorkerTitle": "Neuer Background Worker",
  "services.createWorkerDescription":
    "Deploye einen Background Worker aus einem Git-Repository oder Docker-Image.",
  "services.createStaticTitle": "Neue Static Site",
  "services.createStaticDescription":
    "Baue und deploye eine Static Site aus einem Git-Repository.",
  "services.createCronTitle": "Neuer Cron Job",
  "services.createCronDescription":
    "Führe einen Befehl nach einem wiederkehrenden Zeitplan aus.",
  "services.createSourceTitle": "Quellcode",
  "services.createTabGitHub": "GitHub",
  "services.createTabPublicGit": "Öffentliche Git-URL",
  "services.createTabImage": "Vorhandenes Image",
  "services.createRepoSearchShort": "Suchen…",
  "services.createRepoCurrent": "Aktuell",
  "services.createRepoSearchPlaceholder": "Repositorys durchsuchen…",
  "services.createRepoPrivateBadge": "Privat",
  "services.createRepoEmpty": "Keine Repositories gefunden.",
  "services.createRepoNoMatch": "Keine Repositories passen zu deiner Suche.",
  "services.createRepoEmptyHint":
    "Gib bex auf GitHub Zugriff auf ein Repository oder verbinde ein weiteres Konto.",
  "services.createRepoLoadError":
    "Deine Repositories konnten nicht geladen werden.",
  "services.createRepoListLabel": "Repositories",
  "services.createRepoClearSearch": "Suche löschen",
  "services.sourceNoChangesDeploy": "Keine Änderungen zu deployen.",
  "services.sourceNoChangesConnect": "Keine Änderungen zu verbinden.",
  "services.sourceSelectRepo": "Wähle ein Repository aus.",
  "services.sourceSelectBuildSource": "Wähle eine Build-Quelle aus.",
  "services.sourceEnterRepoUrl": "Gib eine Repository-URL ein.",
  "services.sourceEnterImage": "Gib ein Image an.",
  "services.createRepoOpenCredentials": "Zugangsdaten öffnen",
  "services.sourcePending": "Neue Quelle: {source}",
  "services.sourceBranchLocked":
    "Verfügbar, sobald du ein Repository gewählt hast.",
  "services.sourceNoBuildSources": "Keine Build-Quelle zur Auswahl.",
  "services.sourceFixField": "Fülle die Felder oben aus, um fortzufahren.",
  "services.createRepoNoMatchHint":
    "Nicht aufgeführt? Gib bex auf GitHub Zugriff darauf oder verbinde ein weiteres Konto.",
  "services.sourceBranchLockedUrl":
    "Verfügbar, sobald du eine Repository-URL eingegeben hast.",
  "services.createGitConnectPromptTitle": "GitHub verbinden",
  "services.createGitConnectPromptBody":
    "Verbinde dein GitHub-Konto, um aus privaten oder öffentlichen Repositories zu deployen.",
  "services.createPublicUrlLabel": "Repository-URL",
  "services.createPublicUrlPlaceholder": "https://github.com/you/your-repo",
  "services.createPublicUrlError":
    "Gib eine URL mit https:// oder eine GitHub-SSH-URL (git@github.com:owner/repo.git) ein.",
  "services.createPublicUrlFileError":
    "Verwende die Repository-URL, nicht die URL einer Dateiseite.",
  "services.createImageLabel": "Image-URL",
  "services.createImagePlaceholder": "docker.io/library/nginx:latest",
  "services.imageCheckFullName":
    "Bitte gib den vollständigen Namen des Images an.",
  "services.imageCheckGitRepository":
    "Ungültige Image-URL – wolltest du stattdessen ein Git-Repository bereitstellen?",
  "services.imageUrlDescription": "Die Image-URL deines externen Images.",
  "services.imageCheckHelper":
    "Ein Image aus einer Docker-Registry bereitstellen",
  "services.imageCheckChecking": "Image wird geprüft",
  "services.imageCheckDoesNotExist":
    "Kein öffentliches Image gefunden. Vermutlich verwendest du ein privates Image – füge Zugangsdaten hinzu oder prüfe die Image-URL auf Fehler.",
  "services.imageCheckDoesNotExistWithCredential":
    "Die angegebene Image-URL und die Registry-Zugangsdaten sind ungültig.",
  "services.imageCheckInvalidUrl": "Die angegebene Image-URL ist ungültig.",
  "services.imageCheckInvalidCredential":
    "Die angegebenen Registry-Zugangsdaten sind ungültig.",
  "services.imageCheckUnsupportedPlatform":
    "Die angegebene Image-URL verweist auf ein Image mit einer ungültigen Plattform. Images müssen für die Plattform linux/amd64 gebaut sein.",
  "services.imageCheckTooLarge":
    "Die komprimierte Größe dieses Docker-Images überschreitet das zulässige Limit.",
  "services.imageCheckError": "Ein Fehler ist aufgetreten.",
  "services.imageCheckPublic":
    "Dies ist ein öffentliches Image, auf das ohne Zugangsdaten zugegriffen werden kann.",
  "services.imageCheckAuthorized":
    "Der Zugriff auf dieses Image wurde mit den ausgewählten Zugangsdaten autorisiert.",
  "services.createBlockedImageChecking": "Das Image wird geprüft …",
  "services.createBlockedImage":
    "Dieses Image kann nicht bereitgestellt werden. Prüfe die Image-URL und die Zugangsdaten.",
  "services.sourceCheckingImage": "Das Image wird geprüft …",
  "services.createRegistryCredentialLabel": "Registry-Zugangsdaten",
  "services.createRegistryCredentialPlaceholder":
    "Registry-Zugangsdaten auswählen",
  "services.createRegistryCredentialNone":
    "Keine Zugangsdaten — öffentliches Image",
  "services.createRegistryCredentialDescription":
    "Wähle gespeicherte Workspace-Zugangsdaten, wenn das Image oder das Basis-Image des Dockerfiles privat ist.",
  "services.registryCredentialEmpty":
    "Keine gespeicherten Registry-Zugangsdaten vorhanden.",
  "services.registryCredentialListError":
    "Registry-Zugangsdaten konnten nicht geladen werden.",
  "services.registryCredentialManage": "Registry-Zugangsdaten verwalten",
  "services.registryCredentialAdd": "Zugangsdaten hinzufügen",
  "services.registryCredentialSave": "Zugangsdaten speichern",
  "services.registryCredentialSaved": "Registry-Zugangsdaten aktualisiert.",
  "services.registryCredentialCleared": "Registry-Zugangsdaten entfernt.",
  "services.registryCredentialError":
    "Registry-Zugangsdaten konnten nicht aktualisiert werden.",
  "services.headerRegistryCredential": "Registry-Zugangsdaten:",
  "services.createSettingsTitle": "Einstellungen",
  "services.createFieldName": "Name",
  "services.createFieldNamePlaceholder": "my-service",
  "services.createFieldNameError":
    "Gib einen Namen mit höchstens 100 Zeichen ohne Zeilenumbrüche oder Steuerzeichen ein.",
  "services.createFieldNameResourceName": "Ressourcenname: {name}",
  "services.createFieldNameTaken": "Name wird bereits verwendet",
  "services.createFieldNameUseSuggestion": "{name} verwenden",
  "services.createFieldNameChecking": "Verfügbarkeit wird geprüft…",
  "services.createFieldBranch": "Branch",
  "services.createFieldBranchPlaceholder": "Standard-Branch des Repositorys",
  "services.createFieldRootDir": "Stammverzeichnis",
  "services.createFieldRootDirPlaceholder": "z. B. backend",
  "services.createFieldRootDirHint":
    "Unterverzeichnis, aus dem gebaut wird. Leer lassen, um das Repository-Root zu verwenden.",
  "services.createFieldRuntime": "Runtime",
  "services.createFieldBuildCommand": "Build-Befehl",
  "services.createFieldStartCommand": "Startbefehl",
  "services.createFieldDockerfilePath": "Dockerfile-Pfad",
  "services.createFieldDockerfilePathPlaceholder": "Dockerfile",
  "services.createFieldDockerfilePathHint":
    "Pfad relativ zum Stammverzeichnis. Leer lassen für Dockerfile.",
  "services.createFieldDockerCommand": "Docker-Befehl",
  "services.createFieldDockerCommandPlaceholder":
    "CMD aus dem Dockerfile verwenden",
  "services.imageCommandPlaceholder": "Standardbefehl des Images verwenden",
  "services.createRuntimeNode": "Node",
  "services.createRuntimePython": "Python 3",
  "services.createRuntimeGo": "Go",
  "services.createRuntimeRuby": "Ruby",
  "services.createRuntimeRust": "Rust",
  "services.createRuntimeElixir": "Elixir",
  "services.createRuntimeDocker": "Docker",
  "services.createFieldPlan": "Compute-Plan",
  "services.createFieldAutoDeploy": "Auto-Deploy bei Push",
  "services.createFieldAutoDeployHint":
    "Deployt automatisch neu, wenn du auf diesen Branch pushst.",
  "services.createCancel": "Abbrechen",
  "services.createSubmit": "Service deployen",
  "services.createSuccess": "{name} wird deployt…",
  "services.createError":
    "{name} konnte nicht erstellt werden. Bitte versuche es erneut.",
  "services.scaleSuccess_one": "Skalierung auf {count} Instanz…",
  "services.scaleSuccess_other": "Skalierung auf {count} Instanzen…",
  "services.scaleError": "Die Instanzanzahl konnte nicht aktualisiert werden.",
  "services.createTypePickerTitle": "Service-Typ",
  "services.createTypeWebDesc":
    "Stelle deinen Service unter einer öffentlichen URL bereit",
  "services.createTypePrivateDesc":
    "Nur innerhalb des Plattform-Netzwerks erreichbar",
  "services.createTypeWorkerDesc":
    "Führe Hintergrundverarbeitung ohne Port oder URL aus",
  "services.createTypeCronDesc":
    "Führe einen Befehl nach einem wiederkehrenden Zeitplan aus",
  "services.createTypeStaticDesc":
    "Baue eine statische Website und liefere sie aus dem Objektspeicher aus",
  "services.createFieldSchedule": "Zeitplan",
  "services.createFieldSchedulePlaceholder": "*/5 * * * *",
  "services.createFieldScheduleError":
    "Gib einen gültigen Cron-Ausdruck mit 5 Feldern ein, z. B. 0 0 * * *.",
  "services.createFieldCommand": "Befehl",
  "services.createFieldCommandPlaceholder": "python script.py",
  "services.createFieldCommandHint":
    "Der Befehl, der regelmäßig ausgeführt wird.",
  "services.createFieldPublishPath": "Veröffentlichungsverzeichnis",
  "services.createFieldPublishPathPlaceholder": "z. B. dist",
  "services.createFieldPublishPathHint":
    "Der Ordner mit Ihrer gebauten Site, relativ zum Stammverzeichnis (z. B. dist, oder . für das Stammverzeichnis selbst).",
  "services.createFieldPublishPathRequired":
    "Erforderlich. Gib das Verzeichnis mit der gebauten Ausgabe an, das als Root der Website ausgeliefert wird, relativ zum Stammverzeichnis (z. B. dist, build, public oder . für das Stammverzeichnis selbst — das Repository-Root, wenn das Stammverzeichnis leer ist).",
  "services.createNoPublicUrlNote":
    "Dieser Service-Typ hat keine öffentliche URL.",
  "services.createFieldEnvVarsTitle": "Umgebungsvariablen",
  "services.createFieldEnvVarsAdd": "Variable hinzufügen",
  "services.envRowKey": "Schlüssel von Variable {n}",
  "services.envRowValue": "Wert von Variable {n}",
  "services.envRowGenerate": "Wert für Variable {n} generieren",
  "services.envRowRemove": "Variable {n} entfernen",
  "services.fileRowName": "Dateiname für Secret-Datei {n}",
  "services.fileRowContent": "Inhalt von Secret-Datei {n}",
  "services.fileRowRemove": "Secret-Datei {n} entfernen",
  "services.createFieldEnvVarsKey": "Schlüssel",
  "services.createFieldEnvVarsValue": "Wert",
  "services.createFieldEnvVarsKeyPlaceholder": "KEY_NAME",
  "services.createFieldEnvVarsValuePlaceholder": "Wert",
  "services.createFieldSecretFilesTitle": "Secret-Dateien",
  "services.createFieldSecretFilesAdd": "Secret-Datei hinzufügen",
  "services.createFieldSecretFilesNamePlaceholder": "credentials.json",
  "services.createFieldSecretFilesContentPlaceholder":
    "Inhalt des Secrets einfügen",
  "services.createFieldEnvironmentTitle": "Projekt und Umgebung",
  "services.createFieldProject": "Projekt",
  "services.createFieldProjectNone": "Kein Projekt",
  "services.createFieldEnvironment": "Umgebung",
  "services.createFieldEnvironmentNone": "Keine Umgebung",
  "services.createFieldEnvironmentHint":
    "Wenn du eine Umgebung auswählst, wird der Service auch dem übergeordneten Projekt hinzugefügt.",
  "services.navEvents": "Ereignisse",
  "services.navDeploys": "Deployments",
  "services.navRuns": "Ausführungen",
  "services.navDisk": "Disk",
  "services.diskDescription":
    "Binde eine SSD ein, um die Dateisystemdaten deines Services über Deployments hinweg zu erhalten. Disks kosten 0,175 $/GB pro Monat.",
  "services.diskEmptyTitle": "Keine Disk angebunden",
  "services.diskEmptyBody":
    "Nur Dateien unter dem Mount-Pfad der Disk bleiben über Deployments und Neustarts hinweg erhalten.",
  "services.diskPaidOnly":
    "Disks erfordern einen kostenpflichtigen Compute-Plan. Upgrade den Tarif dieses Services, um eine Disk anzubinden.",
  "services.diskPendingPaidDeploy":
    "Dieser Dienst läuft noch im Free-Tarif. Stelle den gespeicherten Compute-Tarif bereit, bevor du eine Disk hinzufügst.",
  "services.diskApplyingPaidDeploy":
    "Dieser Dienst läuft noch im Free-Tarif. Du kannst eine Disk hinzufügen, sobald das aktuelle Deployment abgeschlossen ist.",
  "services.diskPendingFreeDeploy":
    "Ein Downgrade auf den Free-Tarif ist für das nächste Deployment gespeichert. Disks erfordern einen kostenpflichtigen Compute-Plan.",
  "services.diskApplyingFreeDeploy":
    "Ein Downgrade auf den Free-Tarif wird wirksam, sobald das aktuelle Deployment abgeschlossen ist. Disks erfordern einen kostenpflichtigen Compute-Plan.",
  "services.diskSingleInstanceOnly":
    "Dienste mit einer persistenten Disk können nur eine einzelne Instanz ausführen. Skaliere auf 1 Instanz herunter, bevor du eine Disk hinzufügst.",
  "services.diskAutoscalingUnsupported":
    "Dienste mit einer persistenten Disk können kein Autoscaling verwenden. Deaktiviere Autoscaling, bevor du eine Disk hinzufügst.",
  "services.diskAddAction": "Disk hinzufügen",
  "services.createDiskRemove": "Disk entfernen",
  "services.createEnvGroupsDescription":
    "Umgebungsgruppen sind Sammlungen von Umgebungsvariablen und Secret-Dateien, die Sie für mehrere Dienste gemeinsam nutzen können.",
  "services.createEnvGroupPlaceholder": "Umgebungsgruppe auswählen…",
  "services.createEnvGroupRowLabel": "Verknüpfte Umgebungsgruppe {n}",
  "services.createEnvGroupAddLabel": "Umgebungsgruppe verknüpfen",
  "services.diskLoadErrorTitle":
    "Die Disk dieses Services konnte nicht geladen werden",
  "services.diskWarningsTitle": "Beachte Folgendes:",
  "services.diskWarningZeroDowntime":
    "Das Anbinden einer Disk deaktiviert Zero-Downtime-Deployments für den Service.",
  "services.diskWarningSingleInstance":
    "Services mit angebundener Disk können nicht auf mehrere Instanzen skaliert werden.",
  "services.diskWarningOnePerService":
    "Du kannst höchstens eine Disk pro Service anbinden.",
  "services.diskWarningMountPathOnly":
    "Nur Dateien unter dem Mount-Pfad deiner Disk werden dauerhaft gespeichert.",
  "services.diskWarningNoSharing":
    "Andere Services können nicht auf die Disk dieses Services zugreifen.",
  "services.diskMountPathLabel": "Mount-Pfad",
  "services.diskMountPathHint":
    "Der absolute Mount-Pfad der Disk. Nur Dateien unter diesem Pfad bleiben über Deployments hinweg erhalten. Darf nicht das Root-Verzeichnis (/) sein.",
  "services.diskMountPathRequired": "Gib einen Mount-Pfad ein.",
  "services.diskMountPathAbsolute":
    "Der Mount-Pfad muss absolut sein (mit / beginnen).",
  "services.diskMountPathTooLong":
    "Der Mount-Pfad darf höchstens 255 Zeichen lang sein.",
  "services.diskMountPathNotRoot":
    "Der Mount-Pfad darf nicht das Root-Verzeichnis sein und nicht mit einem Schrägstrich enden.",
  "services.diskMountPathReserved":
    "Dieser Pfad ist von der Plattform reserviert. Binde stattdessen ein Unterverzeichnis davon ein.",
  "services.diskMountPathInvalidChars":
    "Der Mount-Pfad darf keine Doppelpunkte (:) oder Steuerzeichen enthalten.",
  "services.diskMountPathNotCanonical":
    "Der Mount-Pfad muss kanonisch sein und darf keine '//'-, '.'- oder '..'-Segmente enthalten.",
  "services.diskSizeLabel": "Größe",
  "services.diskSizeHint":
    "Du kannst die Größe später erhöhen, aber nicht verringern. Wir empfehlen, mit dem niedrigsten Wert zu beginnen, der zu deinem Anwendungsfall passt.",
  "services.diskSizeRange": "Gib eine ganze Zahl von {min} bis {max} GB ein.",
  "services.diskSizeAboveMax": "Für Größen über 1 TB bitte {support}.",
  "services.diskSizeChip": "{size} GB",
  "services.diskAddSuccess": "Disk angebunden. Der Service wird neu deployt.",
  "services.diskGrowLabel": "Größe erhöhen (GB)",
  "services.diskGrowAction": "Größe erhöhen",
  "services.diskGrowHint":
    "Die Vergrößerung verursacht keine Downtime, und der zusätzliche Speicher steht innerhalb weniger Sekunden zur Verfügung. Eine Disk kann nie verkleinert werden.",
  "services.diskResizeSuccess": "Disk-Größe erhöht.",
  "services.diskDeleteAction": "Disk löschen",
  "services.diskDeleteTitle": "Diese Disk löschen?",
  "services.diskDeleteWarning":
    "Alle Daten auf der Disk gehen verloren und der Service verliert sofort den Zugriff darauf. Auch ihre Snapshots werden gelöscht. Das kann nicht rückgängig gemacht werden.",
  "services.diskDeleteConfirm": "Disk löschen",
  "services.diskDeleteSuccess": "Disk gelöscht.",
  "services.diskSnapshotsTitle": "Snapshots",
  "services.diskSnapshotsDescription":
    "Stelle eine Disk auf einen früheren Stand wieder her. bex erstellt alle 24 Stunden einen Snapshot jeder Disk. Snapshots bleiben sieben Tage lang verfügbar. {dataLoss}",
  "services.diskSnapshotsDataLossWarning":
    "Alle Änderungen an deiner Disk, die nach dem ausgewählten Snapshot vorgenommen wurden, gehen verloren!",
  "services.diskSnapshotsCadenceNotice":
    "Disk-Snapshots werden alle 24 Stunden erstellt.",
  "services.diskSnapshotsNotConfiguredTitle":
    "Snapshots sind nicht eingerichtet",
  "services.diskSnapshotsNotConfiguredBody":
    "Diese bex-Installation hat keinen Objektspeicher für Disk-Snapshots konfiguriert, daher werden keine erstellt. Deine Daten sind davon nicht betroffen — bitte einen Operator, sie zu aktivieren.",
  "services.diskSnapshotsEmptyTitle": "Noch keine Snapshots",
  "services.diskSnapshotsEmptyBody":
    "Der erste Snapshot wird beim nächsten nächtlichen Lauf erstellt.",
  "services.diskSnapshotsFailedTitle": "Letzter Snapshot fehlgeschlagen",
  "services.diskSnapshotsFailedReadBody":
    "Ein Teil dieser Disk konnte nicht gelesen werden, daher wurde kein Snapshot erstellt und aktuelle Änderungen sind nicht gesichert. Vorhandene Snapshots sind nicht betroffen. Wenn das erneut passiert, {support}.",
  "services.diskSnapshotsFailedUploadBody":
    "Der Snapshot konnte nicht im Speicher abgelegt werden, daher sind aktuelle Änderungen nicht gesichert. Vorhandene Snapshots sind nicht betroffen; der nächste nächtliche Lauf versucht es erneut.",
  "services.diskSnapshotsFailedConfigBody":
    "Der Snapshot-Job konnte nicht korrekt starten, daher sind aktuelle Änderungen nicht gesichert. Vorhandene Snapshots sind nicht betroffen. {support}.",
  "services.diskSnapshotsFailedOtherBody":
    "Der letzte Snapshot-Versuch ist fehlgeschlagen, daher sind aktuelle Änderungen nicht gesichert. Vorhandene Snapshots sind nicht betroffen. Wenn das erneut passiert, {support}.",
  "services.diskSnapshotsOverdueTitle": "Kein aktueller Snapshot",
  "services.diskSnapshotsOverdueBody":
    "Der bis {dueBy} erwartete nächtliche Snapshot wurde nicht erstellt, daher sind aktuelle Änderungen an dieser Disk nicht gesichert. Vorhandene Snapshots sind nicht betroffen. Wenn das anhält, {support}.",
  "services.diskSnapshotsNotRunningTitle": "Snapshots laufen nicht",
  "services.diskSnapshotsNotRunningBody":
    "bex konnte die nächtlichen Snapshots dieser Disk nicht planen, daher werden neue Änderungen nicht gesichert. Vorhandene Snapshots sind nicht betroffen. {support}.",
  "services.diskSnapshotsUnavailableTitle": "Snapshots sind nicht verfügbar",
  "services.diskRestoreDatabaseWarning":
    "Stelle keine Disk wieder her, um eine darauf laufende Datenbank zu retten — das Wiederherstellen von Dateien unter einer laufenden Datenbank kann sie beschädigen. Verwende stattdessen das eigene Backup und die Wiederherstellung dieser Datenbank.",
  "services.diskRestoreAction": "Wiederherstellen",
  "services.diskRestoreTitle": "Diesen Snapshot wiederherstellen?",
  "services.diskRestoreWarning":
    "Der Service wird gestoppt, die Disk durch diesen Snapshot ersetzt und der Service neu gestartet. {dataLoss} Das kann nicht rückgängig gemacht werden.",
  "services.diskRestoreDataLossClause":
    "Alles, was nach dem Snapshot geschrieben wurde, geht verloren.",
  "services.diskRestoreConfirm": "Disk wiederherstellen",
  "services.diskUnsupportedType":
    "Persistente Disks benötigen eine dauerhaft laufende Instanz zum Einbinden, daher sind sie bei Web Services, Private Services und Background Workern verfügbar.",
  "services.diskSudoPrompt": "Zum Fortfahren gib {phrase} ein",
  "services.diskConfigTitle": "Disk-Konfiguration",
  "services.diskConfigDescription":
    "Konfiguriere Mount-Pfad und Größe dieser Disk.",
  "services.diskSizeUnit": "GB",
  "services.diskEditAction": "Bearbeiten",
  "services.diskDeleteCardTitle": "Disk löschen",
  "services.diskDeleteCardDescription":
    "Die Disk wird von diesem Service getrennt und alle Daten darauf werden dauerhaft gelöscht.",
  "services.diskRestoreStarted":
    "Disk wird wiederhergestellt. Der Service bleibt gestoppt, bis der Vorgang abgeschlossen ist.",
  "services.diskRestorePendingTitle": "Snapshot-Wiederherstellung ausstehend",
  "services.diskRestoreRunningTitle": "Snapshot-Wiederherstellung läuft",
  "services.diskRestoreActiveBody":
    "Dein Service bleibt gestoppt, während der Snapshot wiederhergestellt wird. Eine weitere Wiederherstellung kann erst nach Abschluss gestartet werden.",
  "services.diskRestoreFailedTitle":
    "Snapshot-Wiederherstellung fehlgeschlagen",
  "services.diskRestoreFailedBody":
    "Dein Service wird auf 0 Replikas gehalten, um die Disk vor unvollständigen Daten zu schützen. Wiederhole die Wiederherstellung unten oder lösche die Disk zur Wiederherstellung.",
  "services.diskRestoreSucceededTitle":
    "Snapshot-Wiederherstellung abgeschlossen",
  "services.diskRestoreSucceededBody":
    "Die letzte Snapshot-Wiederherstellung wurde um {completedAt} abgeschlossen.",
  "services.diskRestoreSucceededBodyNoTime":
    "Die letzte Snapshot-Wiederherstellung wurde abgeschlossen.",
  "services.navShell": "Shell",
  "services.navCompute": "Rechenleistung",
  "services.eventsCount_one": "{count} Ereignis",
  "services.eventsCount_other": "{count} Ereignisse",
  "services.eventsCountAtLeast_one": "{count}+ Ereignisse",
  "services.eventsCountAtLeast_other": "{count}+ Ereignisse",
  "services.eventsEmptyTitle": "Noch keine Ereignisse",
  "services.eventsEmpty": "Deployments und Service-Änderungen erscheinen hier.",
  "services.eventsErrorTitle": "Ereignisse sind nicht verfügbar",
  "services.eventsErrorDescription":
    "Die Ereignisse dieses Services konnten nicht geladen werden.",
  "services.eventsRetry": "Erneut versuchen",
  "services.eventsLoadOlder": "Ältere Ereignisse laden",
  "services.eventsLoadingOlder": "Ältere Ereignisse werden geladen…",
  "services.eventsHistoryEnd":
    "Du hast den Anfang des Verlaufs dieses Services erreicht.",
  "services.eventsFilter": "Ereignisse filtern",
  "services.eventsFilterSelected": "Ereignistypen: {count}",
  "services.eventsFilterSearch": "Ereignistypen durchsuchen",
  "services.eventsFilterShowAll": "Alle Ereignisse anzeigen",
  "services.eventsShownOf": "{shown} von {total} angezeigt",
  "services.eventsFilterAll": "Alle Ereignisse",
  "services.eventsFilterNoMatches":
    "Keine Ereignistypen passen zu deiner Suche.",
  "services.eventsFilterEmptyTitle": "Keine passenden Ereignisse",
  "services.eventsFilterEmpty":
    "Wähle weitere Ereignistypen oder lade älteren Verlauf.",
  "services.eventsFilterNoneTitle": "Keine Ereignistypen ausgewählt",
  "services.eventsFilterNone":
    "Wähle mindestens einen Typ, um Ereignisse zu sehen.",
  "services.eventsFilterGroup.deploy": "Deployment",
  "services.eventsFilterGroup.serviceStatus": "Service-Status",
  "services.eventsFilterGroup.scaling": "Skalierung",
  "services.eventsFilterGroup.maintenanceMode": "Wartungsmodus",
  "services.eventsFilterGroup.edgeCache": "Edge-Cache",
  "services.eventsFilterGroup.configuration": "Konfiguration",
  "services.eventsFilterGroup.other": "Sonstige",
  "services.eventsActor": "von {actor}",
  "services.eventsActorYou": "von dir",
  "services.eventsDeployReference": "Deployment {id}",
  "services.eventsTriggerRollback": "Rollback",
  "services.eventsTriggerApi": "Über {client} ausgelöst",
  "services.eventsTriggerApiBy": "Von {user} über {client} ausgelöst",
  "services.eventsTriggerApiByYou": "Von dir über {client} ausgelöst",
  "services.eventsTriggerManual": "Manuell über das Dashboard ausgelöst",
  "services.eventsTriggerManualByYou":
    "Von dir manuell über das Dashboard ausgelöst",
  "services.eventsTriggerManualBy":
    "Von {user} manuell über das Dashboard ausgelöst",
  "services.eventsTriggerEnvUpdated": "Umgebung aktualisiert",
  "services.eventsTriggerEnvUpdatedByYou": "Umgebung von dir aktualisiert",
  "services.eventsTriggerEnvUpdatedBy": "Umgebung von {user} aktualisiert",
  "services.eventsTriggerProperty": "{property} aktualisiert",
  "services.eventsTriggerPropertyByYou": "{property} von dir aktualisiert",
  "services.eventsTriggerPropertyBy": "{property} von {user} aktualisiert",
  "services.eventsTriggerRollbackTo": "Rollback auf {target}",
  "services.eventsTriggerRollbackToByYou": "Rollback auf {target} von dir",
  "services.eventsTriggerRollbackToBy": "Rollback auf {target} von {user}",
  "services.eventsTriggerNewCommit": "Neuer Commit per Auto-Deploy",
  "services.eventsTriggerNewBuild": "Neuer Build per Auto-Deploy",
  "services.eventsTriggerDeployHook": "Über Deploy Hook ausgelöst",
  "services.eventsTriggerClearCache": "Build-Cache geleert",
  "services.eventsTriggerDeployedByRender":
    "Die Plattform führt regelmäßig Wartungsarbeiten ohne Ausfallzeit durch.",
  "services.eventsTypeFirstDeployStarted": "Erstes Deployment gestartet",
  "services.eventsTypeFirstBuildStarted": "Erster Build gestartet",
  "services.eventsTypeFirstBuildBlocked": "Erster Build blockiert",
  "services.eventsTypeDeployStarted": "Deployment gestartet",
  "services.eventsTypeDeployFinished": "Deployment beendet",
  "services.eventsTypeZeroDowntimeRedeployStarted":
    "Unterbrechungsfreies Redeployment gestartet",
  "services.eventsTypeZeroDowntimeRedeployEnded":
    "Unterbrechungsfreies Redeployment beendet",
  "services.eventsRedeployTrigger.node_replacement": "Knoten ersetzt",
  "services.eventsRedeployTrigger.node_consolidation":
    "Knoten durch Autoscaling entfernt",
  "services.eventsTypePipelineMinutesExhausted":
    "Pipeline-Minuten aufgebraucht",
  "services.eventsTypeEdgeCacheEnabled": "Edge-Cache aktiviert",
  "services.eventsTypeEdgeCacheDisabled": "Edge-Cache deaktiviert",
  "services.eventsTypeEdgeCachePurged": "Edge-Cache geleert",
  "services.eventsTypeImagePullFailed": "Image-Pull fehlgeschlagen",
  "services.eventsTypeArtifactFetchFailed": "Artefaktabruf fehlgeschlagen",
  "services.eventsTypeArtifactSourceChanged": "Build-Quelle geändert",
  "services.eventsArtifactSourceChanged": "Build-Quelle {from} → {to}",
  "services.eventsArtifactSourceLinked": "Mit Build-Quelle {to} verknüpft",
  "services.eventsArtifactSourceUnlinked":
    "Verknüpfung mit Build-Quelle {from} getrennt",
  "services.eventsBuildReference": "Build {id}",
  "services.eventsTypeSuspended": "Pausiert",
  "services.eventsTypeResumed": "Fortgesetzt",
  "services.eventsTypeRestarted": "Server neu gestartet",
  "services.eventsTypeInstanceFailed": "Instanz fehlgeschlagen",
  "services.eventsTypeDiskUsageHigh": "Disk-Auslastung hoch",
  "services.eventsTypeDiskUsageRecovered": "Disk-Auslastung normalisiert",
  "services.eventsDiskUsage":
    "Disk {disk} unter {mountPath}: {usage} % belegt (Schwelle {threshold} %)",
  "services.eventsTypeHardwareFailure": "Hardwareausfall",
  "services.eventsTypeServiceSuspended": "Service pausiert",
  "services.eventsTypeServiceResumed": "Service fortgesetzt",
  "services.eventsTypeServiceHibernated": "Service ist eingeschlafen",
  "services.eventsTypeServiceWoken": "Service ist aufgewacht",
  "services.eventsTypeServiceRecovered": "Service erholt",
  "services.eventsTypePlanChanged": "Instanztyp geändert",
  "services.eventsTypeInstanceCountChanged": "Instanzanzahl geändert",
  "services.eventsTypeAutoscalingChanged": "Autoscaling-Konfiguration geändert",
  "services.eventsTypeAutoscalingStarted": "Autoscaling gestartet",
  "services.eventsTypeAutoscalingEnded": "Autoscaling beendet",
  "services.eventsTypeBranchChanged": "Branch geändert",
  "services.eventsTypeCommitIgnored": "Commit ignoriert",
  "services.eventsTypeJobStarted": "Job gestartet",
  "services.eventsTypeJobCanceled": "Job abgebrochen",
  "services.eventsTypeJobRunEnded": "Job beendet",
  "services.eventsTypeBuildStarted": "Build gestartet",
  "services.eventsTypeBuildEnded": "Build beendet",
  "services.eventsTypePreDeployStarted": "Pre-Deploy gestartet",
  "services.eventsTypePreDeployEnded": "Pre-Deploy beendet",
  "services.eventsTypeInitialDeployHookStarted":
    "Initial-Deploy-Hook gestartet",
  "services.eventsTypeInitialDeployHookEnded": "Initial-Deploy-Hook beendet",
  "services.eventsTypeBranchDeleted": "Branch gelöscht",
  "services.eventsTypeMaintenanceModeChanged":
    "Wartungsmodus-Konfiguration geändert",
  "services.eventsTypeMaintenanceModeUriUpdated":
    "Wartungsmodus-URI aktualisiert",
  "services.eventsInstanceReference": "Instanz {id}",
  "services.eventsReplicaChange": "Instanzen {from} → {to}",
  "services.eventsAutoscalingChange": "Autoscaling {from} → {to}",
  "services.eventsAutoscalingOff": "Aus",
  "services.eventsAutoscalingRange": "{min}–{max} Instanzen",
  "services.eventsAutoscalingRangeCPU": "{min}–{max} Instanzen, CPU {cpu} %",
  "services.eventsAutoscalingRangeMemory":
    "{min}–{max} Instanzen, Arbeitsspeicher {memory} %",
  "services.eventsAutoscalingRangeCPUMemory":
    "{min}–{max} Instanzen, CPU {cpu} %, Arbeitsspeicher {memory} %",
  "services.eventsPlanChange": "Compute-Plan {from} → {to}",
  "services.eventsBranchChange": "Branch {from} → {to}",
  "services.eventsAutoDeployDisabledReason.setting_change":
    "In den Einstellungen deaktiviert",
  "services.eventsAutoDeployDisabledReason.rollback":
    "Durch ein Rollback deaktiviert, damit spätere Pushes es nicht ersetzen",
  "services.eventsAutoDeployDisabledReason.manual_deploy":
    "Durch das Deployen eines bestimmten Commits deaktiviert, damit spätere Pushes ihn nicht ersetzen",
  "services.eventsBranchDeleted":
    "Branch {branch} gelöscht — Auto-Deploy deaktiviert",
  "services.eventsStatus.succeeded": "Erfolgreich",
  "services.eventsStatus.failed": "Fehlgeschlagen",
  "services.eventsStatus.canceled": "Abgebrochen",
  "services.eventsReason.superseded":
    "Ein neueres Deployment hat dieses Deployment ersetzt.",
  "services.eventsReason.image_pull_backoff":
    "Die Runtime konnte das konfigurierte Image nicht laden.",
  "services.eventsReason.readiness_failed":
    "Eine laufende Instanz hat ihren Health Check nicht bestanden.",
  "services.eventsReason.root_directory":
    "Keine geänderte Datei passte zum Stammverzeichnis des Services.",
  "services.eventsReason.build_filter":
    "Die geänderten Dateien haben die Build-Filter des Services nicht bestanden.",
  "services.eventsReason.skip_phrase":
    "Die Commit-Nachricht hat angefordert, dieses Deployment zu überspringen.",
  "services.eventsReason.non_zero_exit":
    "Die Ausführung wurde mit Status {exitCode} beendet.",
  "services.eventsReason.oom_killed":
    "Der Ausführung ging der Arbeitsspeicher aus und sie wurde gestoppt.",
  "services.eventsReason.instance.non_zero_exit":
    "Der Prozess der Instanz wurde mit Status {exitCode} beendet und neu gestartet.",
  "services.eventsReason.instance.oom_killed":
    "Der Instanz ging der Arbeitsspeicher aus ({memory} Limit) und sie wurde neu gestartet.",
  "services.eventsReason.instance.readiness_failed_result":
    "Eine laufende Instanz hat ihren Health Check nicht bestanden: {result}.",
  "services.eventsReason.instance.oom_killed_no_limit":
    "Der Instanz ging der Arbeitsspeicher aus und sie wurde neu gestartet.",
  "services.eventsReason.build.oom_killed":
    "Dem Build ging der Arbeitsspeicher aus (Limit {memory}).",
  "services.eventsReason.build.oom_killed_no_limit":
    "Dem Build ging der Arbeitsspeicher aus.",
  "services.eventsReason.instance.evicted":
    "Die Instanz wurde verdrängt und ersetzt.",
  "services.eventsReason.instance.evicted_reason":
    "Die Instanz wurde verdrängt und ersetzt. {result}",
  "services.eventsReason.early_exit":
    "Der Prozess der Instanz wurde beendet und neu gestartet. Ein Service soll dauerhaft laufen.",
  "services.eventsReason.disk_restore_failed":
    "Die Wiederherstellung der Disk aus einem Snapshot ist fehlgeschlagen, daher ist der Service gestoppt.",
  "services.eventsReason.health_check_restart":
    "Die Instanz hat ihren Health Check wiederholt nicht bestanden und wurde neu gestartet.",
  "services.eventsReason.instance.health_check_restart_result":
    "Die Instanz hat ihren Health Check wiederholt nicht bestanden und wurde neu gestartet. Letztes Ergebnis: {result}.",
  "services.eventsReason.instance.health_check_restart_137":
    "Exit-Code 137 (SIGKILL): Die Instanz wurde beim Neustart wegen wiederholt fehlgeschlagener Health Checks nicht ordnungsgemäß beendet.",
  "services.eventsReason.instance.health_check_restart_exit":
    "Ihr Prozess wurde beim Neustart mit Status {exitCode} beendet.",
  "services.eventsReason.evicted":
    "Die Ausführung wurde von ihrem Node verdrängt, bevor sie fertig war.",
  "services.eventsReason.timed_out":
    "Die Ausführung hat das 12-Stunden-Limit erreicht und wurde gestoppt.",
  "services.eventsReason.retries_exhausted":
    "Bei jedem Wiederholungsversuch fehlgeschlagen.",
  "services.eventsReason.job.non_zero_exit":
    "Der Job wurde mit Status {exitCode} beendet.",
  "services.eventsReason.job.oom_killed":
    "Dem Job ging der Arbeitsspeicher aus ({memory} Limit) und er wurde gestoppt.",
  "services.eventsReason.job.oom_killed_no_limit":
    "Dem Job ging der Arbeitsspeicher aus und er wurde gestoppt.",
  "services.eventsReason.job.evicted":
    "Der Job wurde von seinem Node verdrängt, bevor er fertig war.",
  "services.eventsReason.job.evicted_reason":
    "Der Job wurde von seinem Node verdrängt, bevor er fertig war. {result}",
  "services.eventsReason.job.timed_out":
    "Der Job hat das 30-Tage-Limit erreicht und wurde gestoppt.",
  "services.eventsTypeCronRunStarted": "Cron-Ausführung gestartet",
  "services.eventsTypeCronRunFinished": "Cron-Ausführung abgeschlossen",
  "services.eventsTypeEnvVarsChanged": "Umgebungsvariablen geändert",
  "services.eventsTypeEnvironmentChanged": "Umgebungskonfiguration geändert",
  "services.eventsTypeServiceMoved": "Service verschoben",
  "services.eventsProjectChange": "Projekt {from} → {to}",
  "services.eventsEnvironmentChange": "Umgebung {from} → {to}",
  "services.eventsPlacementNone": "keine",
  "services.eventsTypeEnvGroupLinked": "Umgebungsgruppe verknüpft",
  "services.eventsTypeEnvGroupUnlinked": "Umgebungsgruppe getrennt",
  "services.eventsEnvGroupLinkedNamed": "Umgebungsgruppe {name} verknüpft",
  "services.eventsEnvGroupUnlinkedNamed": "Umgebungsgruppe {name} getrennt",
  "services.eventsCustomDomainAddedNamed":
    "Benutzerdefinierte Domain {name} hinzugefügt",
  "services.eventsCustomDomainRemovedNamed":
    "Benutzerdefinierte Domain {name} entfernt",
  "services.eventsCustomDomainVerifiedNamed":
    "Benutzerdefinierte Domain {name} verifiziert",
  "services.eventsDisplayNameChange": "Name {from} → {to}",
  "services.eventsTypeAutoDeployChanged": "Auto-Deploy aktualisiert",
  "services.eventsTypeIdleTimeoutChanged": "Leerlauf-Timeout aktualisiert",
  "services.eventsTypeDisplayNameChanged": "Anzeigename geändert",
  "services.eventsTypeCustomDomainAdded":
    "Benutzerdefinierte Domain hinzugefügt",
  "services.eventsTypeCustomDomainRemoved":
    "Benutzerdefinierte Domain entfernt",
  "services.eventsTypeCustomDomainVerified":
    "Benutzerdefinierte Domain verifiziert",
  "services.eventsTypeDiskCreated": "Disk erstellt",
  "services.eventsTypeDiskUpdated": "Disk aktualisiert",
  "services.eventsTypeDiskDeleted": "Disk gelöscht",
  "services.eventsTypeDiskSnapshotRestored": "Disk-Snapshot wiederhergestellt",
  "services.eventsTypeNotificationsChanged":
    "Fehler-Benachrichtigungen aktualisiert",
  "services.eventsTypeSubdomainPolicyChanged":
    "Plattform-Subdomain aktualisiert",
  "services.eventsTypeStaticSiteChanged": "Static-Site-Einstellungen geändert",
  "services.eventsFilterType.autoDeployEnabled": "Auto-Deploy aktiviert",
  "services.eventsFilterType.autoDeployDisabled": "Auto-Deploy deaktiviert",
  "services.eventsFilterType.autoDeployChanged":
    "Auto-Deploy aktualisiert (veraltet)",
  "services.eventsFilterType.publishPathChanged":
    "Veröffentlichungsverzeichnis geändert",
  "services.eventsFilterType.routesChanged":
    "Weiterleitungen und Rewrites geändert",
  "services.eventsFilterType.headersChanged": "Header geändert",
  "services.eventsFilterType.rootDirectoryChanged": "Stammverzeichnis geändert",
  "services.eventsFilterType.dockerfilePathChanged": "Dockerfile-Pfad geändert",
  "services.eventsFilterType.dockerContextChanged":
    "Docker-Build-Kontext geändert",
  "services.eventsFilterType.buildFilterChanged": "Build-Filter geändert",
  "services.eventsFilterType.commandsChanged": "Befehle geändert",
  "services.eventsFilterType.sourceChanged": "Quelle geändert",
  "services.eventsFilterType.preDeployCommandChanged":
    "Pre-Deploy-Befehl geändert",
  "services.eventsFilterType.maxShutdownDelayChanged":
    "Maximale Shutdown-Verzögerung geändert",
  "services.eventsFilterType.deployHookRegenerated":
    "Deploy Hook neu generiert",
  "services.eventsTypeBuildSettingsChanged":
    "Build- und Deployment-Einstellungen geändert",
  "services.eventsTypePortChanged": "Port geändert",
  "services.eventsTypeServiceChanged": "Service-Einstellungen geändert",
  "services.eventsManualDeploy": "Manuelles Deployment",
  "services.deployMenuLatestCommit": "Neuesten Commit deployen",
  "services.deployMenuClearCache": "Build-Cache leeren und deployen",
  "services.deployMenuRestart": "Service neu starten",
  "services.deployMenuSpecificCommit": "Bestimmten Commit deployen",
  "services.deployCommitTitle": "Bestimmten Commit deployen",
  "services.deployCommitBody":
    "Deploye deinen Service mit einem bestimmten Commit aus einem beliebigen Branch.",
  "services.deployCommitLabel": "Commit-SHA",
  "services.deployCommitInvalid":
    "Gib einen Commit-SHA ein: 7 bis 40 Hexadezimalzeichen.",
  "services.deployCommitConfirm": "Commit deployen",
  "services.deployCommitAutoDeployWarning":
    "{autoDeploy} wird für diesen Service deaktiviert, um versehentliche Deploys zu verhindern.",
  "services.deployCommitAutoDeploy": "Auto-Deploy",
  "services.deployCommitSearchPlaceholder": "Commit-SHA eingeben …",
  "services.deployCommitListLabel": "Commit auswählen",
  "services.deployCommitColumnCommit": "Commit",
  "services.deployCommitColumnMessage": "Nachricht",
  "services.deployCommitLoadError":
    "Die neuesten Commits konnten nicht geladen werden.",
  "services.deployCommitEmpty": "Noch keine Commits auf {branch}.",
  "services.deployCommitLookupError":
    "{ref} konnte nicht nachgeschlagen werden.",
  "services.deployCommitNoMatch": "Kein Commit passt zu {ref}.",
  "services.deployCommitNotACommit":
    "Dieser Link ist kein Commit. Füge eine Commit-URL ein.",
  "services.deployCommitNoRecentMatch":
    "Kein aktueller Commit auf {branch} passt zu „{text}“. Suche nach einer SHA, um einen älteren Commit zu finden.",
  "services.deployCommitLookingUp": "{ref} wird nachgeschlagen",
  "services.deployCommitMatches_one": "{count} passender Commit",
  "services.deployCommitMatches_other": "{count} passende Commits",
  "services.deployCommitRetry": "Erneut versuchen",
  "services.deployCommitResetSearch": "Suche zurücksetzen",
  "services.restartServiceSuccess":
    "Neustart des laufenden Releases gestartet.",
  "services.restartServiceError":
    "Der Service konnte nicht neu gestartet werden.",
  "services.eventsCancelDeploy": "Abbrechen",
  "services.eventsCancelConfirmTitle": "Dieses Deployment abbrechen?",
  "services.eventsCancelConfirmBody":
    "Das laufende Deployment wird gestoppt. Wenn ein früheres Deployment erfolgreich war, bleibt es live; andernfalls wird nichts ausgeliefert. Gespeicherte Änderungen bleiben erhalten und werden mit dem nächsten Deployment ausgeliefert.",
  "services.eventsCancelConfirmBodyFirstDeploy":
    "Das laufende Deployment wird gestoppt. Dies ist das erste Deployment des Services, daher ist noch keine Version live — durch das Abbrechen liefert der Service nichts aus.",
  "services.eventsRollback": "Rollback",
  "services.eventsRollbackAria": "Rollback auf {target}",
  "services.eventsCancelDeployAria": "Deployment {target} abbrechen",
  "services.eventsDebug": "Debuggen",
  "services.eventsDebugAria": "Instanz {instance} debuggen",
  "services.eventsDebugSsh": "SSH",
  "services.eventsConfirmProceed": "Fortfahren",
  "services.eventsConfirmCancel": "Zurück",
  "services.triggerDeploySuccess": "Deployment ausgelöst.",
  "services.triggerDeployError": "Deployment konnte nicht ausgelöst werden.",
  "services.repoEmptyNoticeService":
    "Dein Service wurde nicht bereitgestellt, weil das Repository leer ist. Erstelle einen Commit und versuche es erneut.",
  "services.repoEmptyNoticeCron":
    "Dein Cron-Job wurde nicht ausgeführt, weil das Repository leer ist. Erstelle einen Commit und versuche es erneut.",
  "services.deployRepoEmptyError":
    "Dein Service konnte nicht bereitgestellt werden, weil das Git-Repository leer ist. Erstelle einen Commit und versuche es erneut.",
  "services.cancelDeploySuccess": "Deployment abgebrochen.",
  "services.cancelDeployError": "Deployment konnte nicht abgebrochen werden.",
  "services.rollbackSuccess": "Rollback ausgelöst.",
  "services.rollbackError": "Rollback ist fehlgeschlagen.",
  "services.eventsStatusLive": "Live",
  "services.eventsStatusInProgress": "In Bearbeitung",
  "services.eventsStatusFailed": "Fehlgeschlagen",
  "services.eventsStatusCanceled": "Abgebrochen",
  "services.eventsPreDeployRunning": "Pre-Deploy-Befehl läuft",
  "services.eventsPreDeploySucceeded": "Pre-Deploy-Befehl erfolgreich",
  "services.eventsPreDeployCanceled": "Pre-Deploy-Befehl abgebrochen",
  "services.eventsPreDeployFailed": "Pre-Deploy-Befehl fehlgeschlagen",
  "services.eventsRolledBackFrom": "Zurückgesetzt von {target}",
  "services.capLimitTitle": "Service-Limit erreicht",
  "services.capLimitUpgrade": "Tarif upgraden",
  "services.freeInstanceHoursExhausted":
    "Sie haben Ihr Nutzungslimit für kostenlose Instanzen in diesem Monat erreicht. Bitte wählen Sie einen kostenpflichtigen Compute-Plan, um fortzufahren.",
  "services.networkingTitle": "Netzwerk",
  "services.networkingDescription":
    "Beschränke eingehenden HTTP-Traffic auf diese Quell-CIDRs.",
  "services.networkingScalePlanOnly":
    "Eingehende IP-Regeln für Web Services und Static Sites erfordern den Tarif Scale oder höher. Bereits festgelegte Regeln bleiben aktiv und können durch die Regel „alles erlauben“ ersetzt werden.",
  "services.networkingClearAll": "Gesamten Traffic erlauben",
  "services.networkingHint":
    "Gib einen CIDR-Block ein (z. B. 203.0.113.0/24) und drücke auf Hinzufügen. Ohne Regeln wird gesamter eingehender Traffic blockiert; die Regel 0.0.0.0/0 erlaubt alle Quell-IPs.",
  "services.networkingOpen": "Offen für alle Quell-IPs",
  "services.networkingBlocked":
    "Keine Regeln: Gesamter eingehender Traffic zu diesem Service wird blockiert. Füge 0.0.0.0/0 hinzu, um alle Quell-IPs zu erlauben.",
  "services.networkingAdd": "Allowlist-Eintrag hinzufügen",
  "services.networkingEntryDescription": "Beschreibung (optional)",
  "services.networkingCIDR": "Neuer CIDR-Block",
  "services.networkingCIDRRule": "CIDR-Block für Regel {number}",
  "services.networkingDescriptionLabel": "Beschreibung der neuen Regel",
  "services.networkingDescriptionRule": "Beschreibung für Regel {number}",
  "services.networkingInvalid":
    "Gib einen gültigen IPv4- oder IPv6-CIDR-Block ein.",
  "services.networkingSave": "Allowlist speichern",
  "services.networkingRemove": "{cidr} entfernen",
  "services.networkingMoveUp": "{cidr} nach oben verschieben",
  "services.networkingMoveDown": "{cidr} nach unten verschieben",
  "services.networkingSaved": "IP-Allowlist aktualisiert",
  "services.networkingError":
    "Die IP-Allowlist konnte nicht aktualisiert werden. Bitte versuche es erneut.",
  "services.outboundIpsTitle": "Ausgehende IP-Adressen",
  "services.outboundIpsLead":
    "Netzwerkanfragen deines Service ins öffentliche Internet kommen von einer der folgenden {link}.",
  "services.outboundIpsLeadLink": "IP-Adressen oder aus einem dieser Bereiche",
  "services.outboundIpsDescription":
    "Gemeinsam genutzte Egress-Adressen für diesen Service. Es sind die aktuellen öffentlichen Node-IPs des Tenant-Pools; sie können sich ändern, wenn der Autoscaler Nodes hinzufügt oder entfernt.",
  "services.outboundIpsCopy": "Ausgehende IP-Adressen kopieren",
  "services.outboundIpsCopied": "Kopiert",
  "services.outboundIpsCopyError": "Kopieren fehlgeschlagen",
  "services.environmentPageDescription":
    "Alles, was dieser Service zur Laufzeit liest. Werte bleiben verdeckt, bis du einen anzeigst.",
  "services.environmentPageDescriptionStatic":
    "Alles, was die Builds dieser Site lesen. Werte bleiben verdeckt, bis du einen anzeigst.",
  "services.environmentEdit": "Bearbeiten",
  "services.environmentMaskedValue": "Maskierter Secret-Wert",
  "services.environmentUnchangedMasked": "Unverändert (maskiert)",
  "services.environmentDuplicateKey":
    "Doppelter Schlüssel „{key}“ ist nicht zulässig.",
  "services.environmentNameRequired": "Erforderlich",
  "services.environmentValueRequired":
    "Gib einen Wert für diese neue Variable ein.",
  "services.environmentValueNul": "Der Wert darf keine Null-Bytes enthalten",
  "services.environmentValueWhitespace":
    "Der Wert darf nicht nur aus Leerzeichen bestehen",
  "services.environmentValueTooLarge":
    "Ein KEY=value-Eintrag darf höchstens 131.071 Bytes groß sein: Ein Prozess kann mit mehr nicht starten. Verwende für große Inhalte eine Secret-Datei.",
  "services.environmentPortInvalid":
    "PORT muss eine ganze Zahl von 1 bis 65535 sein und darf nicht 18012, 18013 oder 19099 lauten, die von der Plattform reserviert sind.",
  "services.environmentLimit":
    "Umgebungsvariablen sind auf 500 und insgesamt 512 KiB pro Service oder Gruppe begrenzt.",
  "services.environmentStagedDelete": "Wird entfernt",
  "services.environmentUndo": "Rückgängig",
  "services.environmentUnsavedTitle": "Nicht gespeicherte Änderungen",
  "services.environmentRestoredTitle":
    "Nicht gespeicherte Änderungen wiederhergestellt",
  "services.environmentRestoredBody":
    "Deine nicht gespeicherten Umgebungsänderungen wurden wiederhergestellt. Prüfe sie und speichere oder verwirf sie dann.",
  "services.environmentRestoredDiscard":
    "Wiederhergestellte Änderungen verwerfen",
  "services.environmentUnsavedVariables_one": "{count} Variable geändert",
  "services.environmentUnsavedVariables_other": "{count} Variablen geändert",
  "services.environmentUnsavedFiles_one": "{count} Datei geändert",
  "services.environmentUnsavedFiles_other": "{count} Dateien geändert",
  "services.environmentSaveOptions": "Speicheroptionen für die Umgebung",
  "services.environmentSaveOnly": "Nur speichern",
  "services.environmentSaveDeploy": "Speichern und deployen",
  "services.environmentSaveRebuild": "Speichern, neu bauen und deployen",
  "services.environmentSave": "Speichern",
  "services.environmentSaveBuild": "Speichern und neu bauen",
  "services.environmentSaveRebuildApply":
    "Speichern, neu bauen und beim nächsten Lauf anwenden",
  "services.environmentSaveApply": "Speichern und beim nächsten Lauf anwenden",
  "services.envVarsUpdatedService":
    "Umgebungsvariablen für diesen Service aktualisiert.",
  "services.envVarsUpdatedWebService":
    "Umgebungsvariablen für diesen Web Service aktualisiert.",
  "services.envVarsUpdatedPrivateService":
    "Umgebungsvariablen für diesen Private Service aktualisiert.",
  "services.envVarsUpdatedBackgroundWorker":
    "Umgebungsvariablen für diesen Background Worker aktualisiert.",
  "services.envVarsUpdatedCronJob":
    "Umgebungsvariablen für diesen Cron Job aktualisiert.",
  "services.envVarsUpdatedStaticSite":
    "Umgebungsvariablen für diese Static Site aktualisiert.",
  "services.envVarsUpdatedBuildSource":
    "Umgebungsvariablen für diese Build-Quelle aktualisiert.",
  "services.envVarsUpdatedEnvGroup":
    "Umgebungsvariablen für diese Umgebungsgruppe aktualisiert.",
  "services.secretFilesUpdatedService":
    "Secret-Dateien für diesen Service aktualisiert.",
  "services.secretFilesUpdatedWebService":
    "Secret-Dateien für diesen Web Service aktualisiert.",
  "services.secretFilesUpdatedPrivateService":
    "Secret-Dateien für diesen Private Service aktualisiert.",
  "services.secretFilesUpdatedBackgroundWorker":
    "Secret-Dateien für diesen Background Worker aktualisiert.",
  "services.secretFilesUpdatedCronJob":
    "Secret-Dateien für diesen Cron Job aktualisiert.",
  "services.secretFilesUpdatedStaticSite":
    "Secret-Dateien für diese Static Site aktualisiert.",
  "services.secretFilesUpdatedBuildSource":
    "Secret-Dateien für diese Build-Quelle aktualisiert.",
  "services.secretFilesUpdatedEnvGroup":
    "Secret-Dateien für diese Umgebungsgruppe aktualisiert.",
  "services.environmentSavedRefreshFailed":
    "Umgebung gespeichert, aber diese Seite konnte nicht aktualisiert werden. Lade sie neu, um die neuesten Werte und den Deployment-Status zu prüfen.",
  "services.envVarsSaveError":
    "Die Umgebungsvariablen konnten nicht gespeichert werden. Dein Entwurf ist weiterhin vorhanden.",
  "services.secretFilesSaveError":
    "Die Secret-Dateien konnten nicht gespeichert werden. Dein Entwurf ist weiterhin vorhanden.",
  "services.environmentDraftStale":
    "Diese Umgebungsgruppe hat sich möglicherweise geändert, seit du den Entwurf begonnen hast, daher wurde der Entwurf nicht gespeichert. Kopiere, was du brauchst, verwirf den Entwurf und bearbeite erneut, um von der neuesten Version auszugehen.",
  "services.environmentDiscardTitle": "Umgebungsänderungen verwerfen?",
  "services.environmentDiscardBody":
    "Diese Änderungen sind nicht gespeichert und gehen verloren, wenn du die Seite verlässt.",
  "services.environmentKeepEditing": "Weiter bearbeiten",
  "services.environmentDiscard": "Verwerfen und verlassen",
  "services.envReveal": "Anzeigen",
  "services.envRevealOne": "{name} anzeigen",
  "services.envHideOne": "{name} ausblenden",
  "services.envHide": "Ausblenden",
  "services.envCopy": "Umgebungsvariablen kopieren",
  "services.envDownload": ".env herunterladen",
  "services.envCreateEnvGroup": "Umgebungsgruppe erstellen",
  "services.envCopySuccess": "Umgebung kopiert",
  "services.envCopyOne": "{name} kopieren",
  "services.envCopyOneSuccess": "{name} kopiert",
  "services.envCopyOneError": "Kopieren in die Zwischenablage fehlgeschlagen",
  "services.envGenerateOne": "{name} generieren",
  "services.envAddVariable": "Variable hinzufügen",
  "services.envAddGenerated": "Generiertes Secret",
  "services.envImport": "Aus .env importieren",
  "services.envAddDatastoreUrl": "Datastore-URL",
  "services.envDatastoreBack": "Zurück",
  "services.envDatastoreSelect": "Datastore auswählen",
  "services.envDatastoreSearchLabel": "Datastore-Suche",
  "services.envDatastoreSearchPlaceholder": "Suchen",
  "services.envDatastoreSearching": "Datastores werden gesucht...",
  "services.envDatastoreSameDataCenter": "Gleiches Rechenzentrum (interne URL)",
  "services.envDatastoreOtherDataCenter": "Anderes Rechenzentrum (externe URL)",
  "services.envDatastoreNoResults": "Keine Ergebnisse für „{query}“",
  "services.envDatastoreMightBe": "Dein Datastore ist möglicherweise:",
  "services.envDatastoreSuspended": "Pausiert",
  "services.envDatastoreRestricted":
    "In einer {isolated} und/oder {protected} Umgebung",
  "services.envDatastoreIsolated": "isolierten",
  "services.envDatastoreProtected": "geschützten",
  "services.envDatastoreUngrouped": "Nicht gruppierte Services",
  "services.envDatastoreUrlError":
    "Die URL dieses Datastores konnte nicht gelesen werden. Die Variable wurde ohne Wert hinzugefügt.",
  "services.envExternalUrlWarning":
    "Diese Variable verweist auf eine externe URL. Externe URLs sollten nur von {link} verwendet werden.",
  "services.envExternalUrlOutside": "Diensten außerhalb von bex",
  "services.envUseInternalUrl": "Interne URL verwenden",
  "services.envReviewFixTitle": "Korrektur prüfen",
  "services.envReviewFixUpdate": "Aktualisieren",
  "services.oidcRecommendationTitle":
    "Verwende OIDC für eine sicherere Authentifizierung",
  "services.oidcRecommendationBodyApiKeys":
    "Du verwendest langlebige API-Schlüssel von {providers}. Für mehr Sicherheit empfehlen wir, auf von bex verwaltetes OIDC umzusteigen und kurzlebige Anmeldedaten zu nutzen, die automatisch rotiert werden.",
  "services.oidcRecommendationBodyKeys":
    "Du verwendest langlebige Schlüssel von {providers}. Für mehr Sicherheit empfehlen wir, auf von bex verwaltetes OIDC umzusteigen und kurzlebige Anmeldedaten zu nutzen, die automatisch rotiert werden.",
  "services.oidcRecommendationSetUp": "OIDC einrichten",
  "services.oidcRecommendationSetUpProvider": "{provider} einrichten",
  "services.oidcRecommendationDismiss": "Schließen",
  "services.envImportTitle": "Aus .env hinzufügen",
  "services.envImportDescription":
    "Füge den Inhalt deiner .env ein, um mehrere Umgebungsvariablen auf einmal hinzuzufügen. Die korrekte Syntax steht in der {docs}.",
  "services.envImportDocsLink": "Dokumentation",
  "services.envImportTextLabel": "Dotenv-Inhalt",
  "services.envImportPlaceholder":
    "KEY_1=VALUE_1\nKEY_2=VALUE_2\nKEY_3=VALUE_3",
  "services.envImportChooseFile": "Datei auswählen",
  "services.envImportAdd": "Variablen hinzufügen",
  "services.envImportReading": "Datei wird gelesen…",
  "services.envImportFileError":
    "Wähle eine lesbare Textdatei mit höchstens 1 MiB.",
  "services.envImportInvalid": "Ungültige .env-Datei",
  "services.secretFileUpload": "Dateien hochladen",
  "services.secretFileUnreadContent":
    "Diese Datei ist größer als 10 MiB, daher wurde ihr Inhalt nicht gelesen. Entferne sie oder ersetze ihren Inhalt hier.",
  "services.secretFileContentRequired":
    "Füge Inhalt für diese neue Datei hinzu.",
  "services.secretFileLimit":
    "Secret-Dateien sind auf 500 pro Service oder Gruppe begrenzt, ihre Gesamtgröße auf 1 MiB.",
  "services.secretFileViewContent": "Inhalt anzeigen",
  "services.secretFileViewContentOne": "Inhalt von {name} anzeigen",
  "services.secretFileViewSecretFile": "Secret-Datei anzeigen",
  "services.secretFileViewSecretFileOne": "Secret-Datei {name} anzeigen",
  "services.secretFileEditContent": "Inhalt bearbeiten",
  "services.secretFileEditContentOne": "Inhalt von {name} bearbeiten",
  "services.secretFileContentDialogTitle": "Inhalt von {name}",
  "services.secretFileContentDialogDescription":
    "Diese Datei wird nach dem nächsten Deployment schreibgeschützt unter /etc/secrets eingebunden.",
  "services.secretFileContentDialogDescriptionDocker":
    "Diese Datei wird nach dem nächsten Deployment schreibgeschützt unter /etc/secrets eingebunden. Ein Docker-Build findet sie außerdem im Root seines Build-Kontexts: Trage sie in .dockerignore ein, damit sie nicht in dein Image gelangt.",
  "services.secretFileLoadingContent": "Inhalt wird geladen…",
  "services.secretFileContentDone": "Fertig",
  "services.secretFileUntitled": "unbenannte Datei",
  "services.secretFileDelete": "Secret-Datei löschen",
  "services.secretFileDeleteOne": "Secret-Datei {name} löschen",
  "services.envGroupsLinkedTitle": "Verknüpfte Umgebungsgruppen",
  "services.envGroupsLinkedCount": "Verknüpft ({count})",
  "services.envGroupsAvailableCount": "Zum Verknüpfen verfügbar ({count})",
  "services.envGroupsNoneLinked":
    "Mit diesem Service sind keine Umgebungsgruppen verknüpft.",
  "services.envGroupsAvailableTitle": "Zum Verknüpfen verfügbar",
  "services.envGroupsScopeLoading":
    "Es wird geprüft, welche Gruppen die Umgebung dieses Services teilen…",
  "services.envGroupsOrderReading":
    "Es wird bestätigt, welche verknüpfte Gruppe Vorrang hat…",
  "services.envGroupsOrderFailed":
    "Verknüpft, aber es konnte nicht bestätigt werden, welche Gruppe Vorrang hat. Lade die Reihenfolge neu, um sie zu sehen.",
  "services.envGroupsScopeError":
    "Es ließ sich nicht prüfen, welche Gruppen dieser Service verknüpfen kann.",
  "services.envGroupsScopeEnvironmentMissing":
    "Die Umgebung dieses Services ist nicht in der geladenen Umgebungsliste enthalten, daher werden keine Gruppen zum Verknüpfen angeboten. Versuche es erneut, um sie zu aktualisieren.",
  "services.envGroupsNoneInScope":
    "Keine nicht verknüpften Gruppen teilen die Umgebung dieses Services. Erstelle hier eine oder verschiebe eine Gruppe in diese Umgebung.",
  "services.envGroupsNoneAvailable":
    "Alle Umgebungsgruppen des Workspace sind bereits verknüpft.",
  "services.envGroupsNoneAvailableCreate":
    "Noch keine Umgebungsgruppen im Workspace. Erstelle eine aus den Variablen und Secret-Dateien dieses Service.",
  "services.envEditingTitle": "Umgebungsvariablen werden bearbeitet",
  "services.secretFilesEditingTitle": "Secret-Dateien werden bearbeitet",
  "services.environmentNoChanges": "Noch keine Änderungen.",
  "services.envAddOptions": "Weitere Wege, eine Variable hinzuzufügen",
  "services.secretFilesReloadWithVariables":
    "Sie werden mit den Variablen neu geladen, wenn du es oben erneut versuchst.",
  "services.createSubmitWeb": "Web Service deployen",
  "services.createSubmitPrivate": "Private Service deployen",
  "services.createSubmitWorker": "Background Worker deployen",
  "services.createSubmitCron": "Cron Job deployen",
  "services.createSubmitStatic": "Static Site deployen",
  "services.createSourceEdit": "Bearbeiten",
  "services.createSourceEditLabel": "Quelle ändern",
  "services.createBlockedSource": "Wählen Sie eine Quelle, um fortzufahren.",
  "services.createFieldNameDescription":
    "Ein eindeutiger Name für diesen Service.",
  "services.createFieldRuntimeDescription":
    "Wählen Sie die Laufzeitumgebung für diesen Service.",
  "services.createFieldBranchDescription":
    "Der Git-Branch, der gebaut und deployt wird.",
  "services.createFieldBuildCommandDescription":
    "Dieser Befehl baut Ihre App vor jedem Deploy.",
  "services.createFieldStartCommandDescription":
    "Dieser Befehl startet Ihre App bei jedem Deploy.",
  "services.createFieldDockerCommandDescription":
    "Optional: Überschreibe die CMD- und ENTRYPOINT-Anweisungen deiner Dockerfile mit einem anderen Befehl zum Starten deines Dienstes.",
  "services.createFieldPlanDescription":
    "Die Instanz, auf der Ihr Service läuft. Sie lässt sich jederzeit ändern.",
  "services.createEnvVarsDescription":
    "Legen Sie umgebungsspezifische Konfiguration und Secrets (etwa API-Schlüssel) fest und lesen Sie die Werte in Ihrem Code.",
  "services.createBlockedPublishPath":
    "Geben Sie ein Veröffentlichungsverzeichnis ein, um fortzufahren.",
  "services.createBlockedSchedule":
    "Geben Sie einen gültigen Zeitplan ein, um fortzufahren.",
  "services.createBlockedCommands":
    "Geben Sie Build- und Startbefehl ein, um fortzufahren.",
  "services.createBlockedDisk":
    "Geben Sie einen gültigen Mount-Pfad und eine gültige Größe für die Disk ein, um fortzufahren.",
  "services.createBuildSourceAutoDeployHint":
    "Deployt diesen Service automatisch, sobald ein neuer Build der verknüpften Build-Quelle erfolgreich abgeschlossen wird.",
  "services.buildSourceKindGit": "Git-Repository",
  "services.buildSourceKindImage": "Container-Image",
  "services.sourceBuildSourceIdLabel": "Build-Quellen-ID",
  "services.sourceBuildSourceIdCopied": "Build-Quellen-ID kopiert",
  "services.sourceBuildSourceIdCopyFailed":
    "Build-Quellen-ID konnte nicht kopiert werden",
  "services.deployMenuLatestReference": "Neueste Referenz deployen",
  "services.deployMenuManageBuilds": "Builds verwalten",
  "services.deployMenuMinutesUsedUp":
    "Dein Workspace hat seine Pipeline-Minuten aufgebraucht.",
  "services.deployCancelTitle": "Laufendes Deploy abbrechen?",
  "services.deployCancelBody":
    "Ein anderes {deploy} läuft gerade. Ein neues Deploy abzustoßen bricht das laufende Deploy ab.",
  "services.deployCancelDeployLink": "Deploy",
  "services.deployCancelPolicy":
    "Um stattdessen auf das Ende des laufenden Deploys zu warten, kannst du die {policy} deines Workspaces ändern.",
  "services.deployCancelPolicyLink": "Richtlinie für überlappende Deploys",
  "services.deployCancelNeverMind": "Abbrechen",
  "services.deployCancelConfirm": "Bestätigen",
  "services.deployQueuedToast":
    "Das Deploy startet, sobald das aktuelle Deploy abgeschlossen ist.",
  "services.deployQueuedView": "Deploys des Dienstes ansehen.",
  "services.deployMenuLatestBuild": "Neuesten Build deployen",
  "services.deployMenuSpecificBuild": "Bestimmten Build deployen…",
  "services.deployBuildTitle": "Bestimmten Build deployen",
  "services.deployBuildBody":
    "Wähle einen erfolgreichen Build aus der verknüpften Build-Quelle, um ihn für diesen Service zu deployen.",
  "services.deployBuildConfirm": "Build deployen",
  "services.deployBuildListLabel": "Builds der verknüpften Build-Quelle",
  "services.deployBuildEmpty":
    "Diese Build-Quelle hat noch keine Builds. Starte zuerst einen Build für die Build-Quelle.",
  "services.deployBuildLoadError":
    "Builds für diese Build-Quelle konnten nicht geladen werden.",
  "services.deployBuildNoSucceeded":
    "Es stehen noch keine erfolgreichen Builds zum Deployen bereit.",
  "services.buildStatusCreated": "In Warteschlange",
  "services.buildStatusInProgress": "Wird gebaut",
  "services.buildStatusSucceeded": "Erfolgreich",
  "services.buildStatusFailed": "Fehlgeschlagen",
  "services.buildStatusCanceled": "Abgebrochen",
  "services.navJobs": "Einmalige Jobs",
  "services.jobsEmptyTitle": "Einmalige Jobs",
  "services.jobsEmptyDescription":
    "Führen Sie eigenständige Aktionen mit dem neuesten Build-Image dieses Dienstes aus.",
  "services.jobsLearnMore": "Mehr erfahren.",
  "services.jobsEmptyLine":
    "Für diesen Dienst (Typ: {type}) gibt es keine einmaligen Jobs.",
  "services.jobsLoadFailed":
    "Beim Laden der einmaligen Jobs für diesen Dienst (Typ: {type}) ist etwas schiefgegangen.",
  "services.jobsThisService": "Dienst",
  "services.jobsMore":
    "Weitere einmalige Jobs anzeigen? Rufen Sie sie über die {link} ab.",
  "services.jobsMoreLink": "API",
  "services.jobStatusPending": "Ausstehend",
  "services.jobStatusRunning": "Läuft",
  "services.jobStatusSucceeded": "Erfolgreich",
  "services.jobStatusFailed": "Fehlgeschlagen",
  "services.jobStatusCanceled": "Abgebrochen",
  "services.jobStatusUnknown": "Unbekannt",
  "services.jobFieldId": "Job-ID",
  "services.jobFieldPlan": "Plan-ID",
  "services.jobFieldCommand": "Startbefehl",
  "services.jobFieldCreated": "Erstellt",
  "services.jobFieldStarted": "Gestartet",
  "services.jobFieldFinished": "Beendet",
  "services.jobErrorTitle": "Fehler",
  "services.jobLogsExpired_one":
    "Job-Logs werden nur {count} Tag lang aufbewahrt.",
  "services.jobLogsExpired_other":
    "Job-Logs werden nur {count} Tage lang aufbewahrt.",
  "services.jobLogsExpiredStreams":
    "Nutzen Sie {link}, um Logs in Echtzeit an Ihren Logging-Anbieter zu senden.",
  "services.jobLogsExpiredStreamsLink": "Log-Streams",
  "services.jobCopyFailed": "Kopieren in die Zwischenablage nicht möglich.",
  "services.upgradeJobsTitle": "Einmalige Jobs aktivieren",
  "services.upgradeJobsUnsupported":
    "Einmalige Jobs werden für kostenlose Compute-Pläne nicht unterstützt.",
  "services.upgradeIncludesJobs": "Einmalige Jobs",
};

export default deServices;

const deDeploys: Record<string, string> = {
  "deploys.statusCreated": "Gestartet",
  "deploys.statusQueued": "In Warteschlange",
  "deploys.statusBuildInProgress": "Build läuft",
  "deploys.statusBuildFailed": "Build fehlgeschlagen",
  "deploys.statusPreDeployInProgress": "Pre-Deploy",
  "deploys.statusPreDeployFailed": "Pre-Deploy fehlgeschlagen",
  "deploys.statusUpdateInProgress": "In Bearbeitung",
  "deploys.statusUpdateFailed": "Fehlgeschlagen",
  "deploys.statusLive": "Live",
  "deploys.statusCanceled": "Abgebrochen",
  "deploys.statusDeactivated": "Deployment erfolgreich",
  "deploys.statusDeployFailed": "Deployment fehlgeschlagen",
  "deploys.listCanceledWhenStarted":
    "Abgebrochen, als {deploy} gestartet wurde",
  "deploys.listCanceledWhenNewerStarted":
    "Abgebrochen, als ein neueres Deployment gestartet wurde",
  "deploys.statusUnknown": "Unbekannt",
  "deploys.imageDigestCopy": "Image-Digest kopieren",
  "deploys.imageDigestCopied": "Image-Digest kopiert",
  "deploys.imageDigestCopyError":
    "Kopieren in die Zwischenablage fehlgeschlagen",
  "deploys.duration": "Dauer",
  "deploys.factStatus": "Status",
  "deploys.factDeployed": "Bereitgestellt",
  "deploys.factSource": "Quelle",
  "deploys.factScaling": "Skalierung",
  "deploys.scalingInstances_one": "{deployed} von {total} Instanz",
  "deploys.scalingInstances_other": "{deployed} von {total} Instanzen",
  "deploys.factPreDeploy": "Pre-Deploy",
  "deploys.factImage": "Image",
  "deploys.preDeployRunning": "Läuft",
  "deploys.preDeploySucceeded": "Erfolgreich",
  "deploys.preDeployFailed": "Fehlgeschlagen",
  "deploys.preDeployCanceled": "Abgebrochen",
  "deploys.idLabel": "Deployment-ID",
  "deploys.idCopyFailed": "Deployment-ID konnte nicht kopiert werden",
  "deploys.loadErrorTitle": "Dieses Deployment konnte nicht geladen werden",
  "deploys.loadErrorBody":
    "Dieses Deployment konnte gerade nicht gelesen werden. Das Deployment selbst ist nicht betroffen.",
  "deploys.durationActive": "Läuft",
  "deploys.deployedAt": "Deployt {timestamp}",
  "deploys.createdAt": "Erstellt {timestamp}",
  "deploys.canceledAt": "Abgebrochen {timestamp}",
  "deploys.failedAt": "Fehlgeschlagen {timestamp}",
  "deploys.listTriggeredBy": "von {user}",
  "deploys.listTriggeredByYou": "von dir",
  "deploys.notYet": "—",
  "deploys.triggerCreate": "Erstes Deployment",
  "deploys.triggerApi": "API-Deployment",
  "deploys.triggerManual": "Manuelles Deployment",
  "deploys.triggerRollback": "Rollback auf {deployId}",
  "deploys.triggerManualBy": "Manuell über das Dashboard deployt",
  "deploys.triggerManualByYou": "Von dir manuell über das Dashboard deployt",
  "deploys.triggerApiBy": "Über die API deployt",
  "deploys.triggerApiByYou": "Von dir über die API deployt",
  "deploys.triggerRollbackBy": "Über das Dashboard zurückgerollt",
  "deploys.triggerRollbackByYou": "Von dir über das Dashboard zurückgerollt",
  "deploys.triggerApiViaClientBy": "Über {client} deployt",
  "deploys.triggerApiViaClientByYou": "Von dir über {client} deployt",
  "deploys.triggerRollbackApiBy": "Über die API zurückgerollt",
  "deploys.triggerRollbackApiByYou": "Von dir über die API zurückgerollt",
  "deploys.triggerRollbackViaClientBy": "Über {client} zurückgerollt",
  "deploys.triggerRollbackViaClientByYou":
    "Von dir über {client} zurückgerollt",
  "deploys.triggerConfigChangeBy": "Umgebung aktualisiert",
  "deploys.triggerConfigChangeByYou": "Umgebung von dir aktualisiert",
  "deploys.triggerDeployHook": "Deploy Hook",
  "deploys.triggerBlueprint": "Blueprint-Sync",
  "deploys.triggerNewCommit": "Neuer Commit",
  "deploys.triggerConfigChange": "Konfigurationsänderung",
  "deploys.triggerSettingsChange": "Änderung der Einstellungen",
  "deploys.triggerRestart": "Neustart",
  "deploys.triggerServiceResumed": "Dienst fortgesetzt",
  "deploys.triggerDeployedByRender": "Plattform-Rebuild",
  "deploys.logTypeFilter": "Log-Typ",
  "deploys.logTypeAll": "Alle Logs",
  "deploys.logTypeApp": "Anwendungs-Logs",
  "deploys.logTypeBuild": "Build-Logs",
  "deploys.buildLogsStoreUnavailable":
    "Historische Build-Logs sind nicht verfügbar",
  "deploys.buildLogsStoreUnavailableBody":
    "Dieses Dashboard ist nicht mit einem dauerhaften Log-Speicher verbunden. Anwendungs-Logs können für dieses Deployment trotzdem erscheinen.",
  "deploys.detailRefreshError":
    "Dieses Deployment konnte nicht aktualisiert werden. Die zuletzt geladenen Details werden angezeigt.",
  "deploys.logStepEndMissing":
    "Dieses Deployment wurde abgebrochen, bevor der Pre-Deploy-Schritt beendet war, und die Abschlusszeit des Schritts wurde nicht aufgezeichnet, daher liegt seine spätere Ausgabe möglicherweise außerhalb dieses Fensters. Wähle in den Log-Optionen einen größeren Zeitraum, um sie zu sehen.",
  "deploys.logStepEndUnavailable":
    "Es konnte nicht geprüft werden, wann der Pre-Deploy-Schritt dieses Deployments beendet wurde, daher liegt die spätere Ausgabe des Schritts möglicherweise außerhalb dieses Fensters. Versuche es erneut oder wähle in den Log-Optionen einen größeren Zeitraum.",
  "deploys.timelineTitle": "Status-Zeitleiste",
  "deploys.timelineCreated": "Deployment erstellt",
  "deploys.timelineStarted": "Deployment gestartet",
  "deploys.timelineInProgress": "Deployment läuft",
  "deploys.timelineLive": "Deployment live",
  "deploys.timelineFailed": "Deployment fehlgeschlagen",
  "deploys.timelineCanceled": "Deployment abgebrochen",
  "deploys.timelineDeactivated": "Deployment erfolgreich",
  "deploys.timelineEventsUnavailable":
    "Service-Ereignisse sind nicht verfügbar; es werden nur die Zeitstempel des Deployments angezeigt.",
  "deploys.deploysManualTitle": "Deployments sind manuell",
  "deploys.deploysManualBody":
    "bex empfängt die Pushes dieses Repositorys nicht, daher deployen sie diesen Service nicht. Deploye ihn manuell oder mit dem Deploy Hook, oder verbinde das Repository über die GitHub-App.",
  "deploys.deploysManualBodyCron":
    "bex empfängt die Pushes dieses Repositorys nicht, daher deployen sie diesen Cron Job nicht. Deploye ihn mit „Manueller Build“ oder verbinde das Repository über die GitHub-App.",
  "deploys.columnDeploy": "Deployment",
  "deploys.columnTrigger": "Auslöser",
  "deploys.columnDuration": "Dauer",
  "deploys.columnActions": "Aktionen",
  "deploys.listEmpty": "Noch keine Deployments.",
  "deploys.listEmptyFiltered":
    "Keine Deployments entsprechen dem ausgewählten Status.",
  "deploys.listStatusFilterLabel": "Nach Status filtern",
  "deploys.listStatusAll": "Alle Status",
  "deploys.listSearchPlaceholder": "Deployments und Commits durchsuchen",
  "deploys.listSearchLabel": "Geladene Deployments und Commits durchsuchen",
  "deploys.manualBuild": "Manueller Build",
  "deploys.listClearSearch": "Suche löschen",
  "deploys.listMatchCount": "Treffer: {matched} von {total} geladenen",
  "deploys.listLoadErrorTitle": "Deploys konnten nicht geladen werden",
  "deploys.listLoadErrorBody":
    "Deine Deploys sind nicht betroffen. Prüfe deine Verbindung und versuche es erneut.",
  "deploys.listEmptySearch":
    "Keine geladenen Deployments entsprechen deiner Suche.",
  "deploys.listCount_one": "{count} Deployment",
  "deploys.listCount_other": "{count} Deployments",
  "deploys.listCountLoaded_one": "{count} Deployment geladen",
  "deploys.listCountLoaded_other": "{count} Deployments geladen",
  "deploys.listLoadMore": "Mehr laden",
  "deploys.listLoadMoreError":
    "Ältere Deployments konnten nicht geladen werden.",
  "deploys.logRangeLabel": "Zeitraum",
  "deploys.logRangeDeploy": "Deployment-Zeitraum",
  "deploys.logRangeLast15m": "Letzte 15 Minuten",
  "deploys.logRangeLast1h": "Letzte Stunde",
  "deploys.logRangeLast6h": "Letzte 6 Stunden",
  "deploys.logRangeLast24h": "Letzte 24 Stunden",
  "deploys.logRangeLast7d": "Letzte 7 Tage",
  "deploys.logWrap": "Zeilen umbrechen",
  "deploys.logTimestamps": "Zeitstempel anzeigen",
  "deploys.reason.http_port_waiting":
    "Warten auf den Start des Containers, bevor sein HTTP-Port erkannt wird",
  "deploys.reason.http_port_detecting": "HTTP-Port des Containers wird erkannt",
  "deploys.reason.http_port_limit":
    "Der erkannte HTTP-Port überschreitet das Limit von 75 Ports des Services; setze PORT explizit",
  "deploys.reason.http_port_detected":
    "HTTP auf Port {port} erkannt; wird darüber bereitgestellt",
  "deploys.reason.http_port_not_answering":
    "Port {port} hat eine Verbindung angenommen, aber noch kein HTTP beantwortet; der Scan wird fortgesetzt, während der Container startet",
  "deploys.reason.http_port_none_yet":
    "Noch kein Port antwortet auf HTTP; der Scan wird fortgesetzt, während der Container startet",
  "deploys.reason.http_port_fallback":
    "Kein Port hat auf HTTP geantwortet; Fallback-Port {port} wird verwendet. Setze PORT auf den HTTP-Listener, falls er an einen anderen Port bindet",
  "deploys.reason.http_port_localhost_only":
    "Auf 0.0.0.0 wurde kein offener Port erkannt, aber auf localhost sind Ports offen ({ports}); binde den Server an Host 0.0.0.0. Der Scan wird fortgesetzt, während der Container startet",
  "deploys.reason.http_port_none_http":
    "Auf 0.0.0.0 sind Ports offen ({ports}), aber noch keiner antwortet auf HTTP; der Scan wird fortgesetzt, während der Container startet. Wenn der Service keinen öffentlichen HTTP-Traffic empfangen muss, erstelle stattdessen einen Private Service",
  "deploys.reason.image_not_found":
    "Das Image {image} wurde in seiner Registry nicht gefunden: Das Repository oder der Tag existiert nicht. Prüfe die Image-URL und den Tag oder deploye einen Digest, der existiert",
  "deploys.reason.image_credential_refused":
    "{host} hat die Registry-Zugangsdaten dieses Services für das Image {image} abgelehnt (HTTP {status}). Prüfe Benutzernamen und Token der Zugangsdaten oder entferne die Zugangsdaten von diesem Service, um ein öffentliches Image anonym zu pullen",
  "deploys.reason.image_access_refused":
    "Die Registry hat den Zugriff auf das Image {image} verweigert. Wenn das Image privat ist, füge diesem Service Registry-Zugangsdaten für {host} hinzu",
  "deploys.reason.image_source_credential_refused":
    "{host} hat die Registry-Zugangsdaten der Build Source dieses Services für das Image {image} abgelehnt (HTTP {status}). Prüfe Benutzernamen und Token der Zugangsdaten oder entferne die Zugangsdaten von der Build Source, um ein öffentliches Image anonym zu pullen",
  "deploys.reason.image_source_access_refused":
    "Die Registry hat den Zugriff auf das Image {image} verweigert. Wenn das Image privat ist, füge der Build Source dieses Services Registry-Zugangsdaten für {host} hinzu",
  "deploys.reason.image_read_refused":
    "Die Registry hat das Lesen des Images {image} verweigert (HTTP {status}). Prüfe die Image-URL und den Tag",
  "deploys.reason.image_registry_unreachable":
    "Die Registry {host} hat {minutes} Minuten lang nicht auf das Lesen des Images {image} geantwortet. Warte und deploye erneut, oder prüfe die Statusseite des Registry-Anbieters",
  "deploys.reason.image_registry_unavailable":
    "Die Registry {host} ist nicht verfügbar und konnte das Image {image} nicht ausliefern. Warte und deploye erneut, oder prüfe die Statusseite des Registry-Anbieters",
  "deploys.reason.image_registry_rate_limited":
    "Die Registry {host} hat das Pullen des Images {image} wegen ihres Ratenlimits abgelehnt (HTTP 429). Warte, bis das Ratenlimit zurückgesetzt ist, verwende eine Registry-Zugangsberechtigung für ein Konto mit höherem Ratenlimit, oder spiegle das Image in eine andere Registry",
  "deploys.reason.image_pull_internal_retrying":
    "Das Image {image} konnte wegen eines internen Systemfehlers nicht gepullt werden, nicht wegen deines Codes oder deiner Einstellungen. Der Pull wird wiederholt",
  "deploys.reason.image_pull_internal_failed":
    "Das Image {image} konnte wegen eines internen Systemfehlers nicht gepullt werden, nicht wegen deines Codes oder deiner Einstellungen. Deploye erneut, um es noch einmal zu versuchen",
  "deploys.reason.image_too_large":
    "Das Image {image} ist komprimiert {size} GB groß und überschreitet das Limit von 10 GB für die komprimierte Größe eines Images. Verkleinere das Image, etwa mit einem Multi-Stage-Build oder einem kleineren Basis-Image, und deploye dann erneut",
  "deploys.reason.image_platform_unsupported":
    "Das Image {image} ist nicht für {platform} gebaut, die Plattform, auf der Services laufen. Baue es für diese Plattform, etwa mit docker build --platform {platform}, pushe es und deploye dann erneut",
  "deploys.reason.image_unreadable":
    "Das Image {image} konnte nicht gelesen werden: {cause}. Prüfe das Image und seine Registry, pushe das Image erneut, falls es beschädigt ist, und deploye dann erneut",
  "deploys.reason.image_user_unknown":
    "Das Image {image} konfiguriert den Benutzer {user}, der in /etc/passwd oder /etc/group des Images nicht gefunden werden konnte. Setze USER auf eine numerische uid:gid oder auf einen im Image definierten Benutzer und deploye dann erneut",
  "deploys.reason.image_unavailable_serving":
    "{cause}. Laufende Instanzen sind nicht betroffen, aber jede Aktion, die das Image erneut pullt, etwa ein Neustart oder eine Skalierung nach oben, schlägt fehl, bis das Image wieder erreichbar ist",
  "deploys.reason.build_timed_out":
    "Der Build wurde nicht innerhalb des Build-Zeitfensters beendet; prüfe die Build-Logs",
  "deploys.reason.build_out_of_memory":
    "Beim Bauen deines Codes ging der Arbeitsspeicher aus (über {memory} belegt). Reduziere den Speicherbedarf deines Builds: Verlege Arbeit, die er nicht braucht, etwa die Typprüfung, aus dem Build heraus, oder begrenze den Heap eines Node.js-Builds mit NODE_OPTIONS=--max-old-space-size",
  "deploys.reason.pre_deploy_timed_out":
    "Der Pre-Deploy-Befehl wurde nicht innerhalb seines Zeitfensters beendet; prüfe die Pre-Deploy-Logs",
  "deploys.reason.health_timed_out":
    "Das Deployment wurde nicht innerhalb des Health-Gate-Zeitfensters gesund; prüfe die Service-Logs",
  "deploys.reason.startup_out_of_memory":
    "Der Arbeitsspeicher der Instanz ging beim Start aus (Limit {memory} für ihren Compute-Plan; Exit-Code {code}) — reduziere den Speicherverbrauch oder wähle einen größeren Compute-Plan",
  "deploys.reason.startup_crash_restarting":
    "Der Container wurde kurz nach dem Start beendet und startet wiederholt neu (letzter Exit-Code {code}) — prüfe die Service-Logs auf die Ausgabe des Absturzes.{hint}",
  "deploys.reason.startup_crash_stopped":
    "Der Container wurde kurz nach dem Start beendet und seine Instanz wurde gestoppt (letzter Exit-Code {code}) — prüfe die Service-Logs auf die Ausgabe des Absturzes.{hint}",
  "deploys.reason.startup_early_exit_restarting":
    "Der Container wurde kurz nach dem Start beendet und startet wiederholt neu (letzter Exit-Code 0): Der Prozess wurde „erfolgreich“, aber zu früh beendet. Ein Service läuft dauerhaft und darf sich erst beenden, wenn er SIGTERM erhält; nutze einen Cron Job für eine Aufgabe, die endet, sobald ihre Arbeit erledigt ist. Prüfe in den Service-Logs, warum er beendet wurde.{hint}",
  "deploys.reason.startup_early_exit_stopped":
    "Der Container wurde kurz nach dem Start beendet und seine Instanz wurde gestoppt (letzter Exit-Code 0): Der Prozess wurde „erfolgreich“, aber zu früh beendet. Ein Service läuft dauerhaft und darf sich erst beenden, wenn er SIGTERM erhält; nutze einen Cron Job für eine Aufgabe, die endet, sobald ihre Arbeit erledigt ist. Prüfe in den Service-Logs, warum er beendet wurde.{hint}",
  "deploys.reason.start_program_missing":
    "Der Container konnte nicht gestartet werden: Das Startprogramm „{program}“ ist in diesem Image nicht vorhanden. Das Programm wurde nie ausgeführt, daher gibt es in den Logs keine Ausgabe der Anwendung. Prüfe den Docker-Befehl und den Entrypoint des Images.",
  "deploys.reason.start_program_not_executable":
    "Der Container konnte nicht gestartet werden: Das Startprogramm „{program}“ ist in diesem Image nicht ausführbar. Das Programm wurde nie ausgeführt, daher gibt es in den Logs keine Ausgabe der Anwendung. Prüfe den Docker-Befehl und den Entrypoint des Images.",
  "deploys.reason.start_program_not_executed":
    "Der Container konnte nicht gestartet werden: Die Container-Runtime konnte das Startprogramm „{program}“ nicht ausführen. Das Programm wurde nie ausgeführt, daher gibt es in den Logs keine Ausgabe der Anwendung. Prüfe den Docker-Befehl und den Entrypoint des Images.",
  "deploys.reason.start_shell_missing":
    "Der Container konnte nicht gestartet werden: Das Startprogramm „{program}“ ist in diesem Image nicht vorhanden. Das Programm wurde nie ausgeführt, daher gibt es in den Logs keine Ausgabe der Anwendung. Ein Docker-Befehl läuft über {program} -c: Entferne den Docker-Befehl, um das Standardprogramm des Images zu verwenden, oder nutze ein Image, das {program} enthält.",
  "deploys.reason.start_shell_not_executable":
    "Der Container konnte nicht gestartet werden: Das Startprogramm „{program}“ ist in diesem Image nicht ausführbar. Das Programm wurde nie ausgeführt, daher gibt es in den Logs keine Ausgabe der Anwendung. Ein Docker-Befehl läuft über {program} -c: Entferne den Docker-Befehl, um das Standardprogramm des Images zu verwenden, oder nutze ein Image, das {program} enthält.",
  "deploys.reason.start_shell_not_executed":
    "Der Container konnte nicht gestartet werden: Die Container-Runtime konnte das Startprogramm „{program}“ nicht ausführen. Das Programm wurde nie ausgeführt, daher gibt es in den Logs keine Ausgabe der Anwendung. Ein Docker-Befehl läuft über {program} -c: Entferne den Docker-Befehl, um das Standardprogramm des Images zu verwenden, oder nutze ein Image, das {program} enthält.",
  "deploys.reason.start_environment_too_large":
    "Der Container konnte nicht gestartet werden: Die Umgebung ist zu groß, um „{program}“ zu starten: Eine einzelne Variable darf höchstens 128 KiB groß sein, die gesamte Umgebung etwa 2 MiB. Das Programm wurde nie ausgeführt, daher gibt es in den Logs keine Ausgabe der Anwendung. Verschiebe große Werte in Secret-Dateien oder trenne eine Umgebungsgruppe vom Service.",
  "deploys.reason.start_could_not_launch":
    "Der Container konnte nicht gestartet werden: Die Container-Runtime konnte das Startprogramm nicht starten. Das Programm wurde nie ausgeführt, daher gibt es in den Logs keine Ausgabe der Anwendung. Prüfe den Docker-Befehl und den Entrypoint des Images.",
  "deploys.reason.probe_http_waiting":
    "Der Container läuft, aber sein {kind}-Health-Check war noch nicht erfolgreich, daher wartet der Rollout: GET {path} auf Port {port}. Prüfe, ob der Pfad auf dem eigenen Port des Services einen 2xx- oder 3xx-Status zurückgibt.{hint}",
  "deploys.reason.probe_http_waiting_restarted":
    "Der Container läuft, aber sein {kind}-Health-Check war noch nicht erfolgreich, daher wartet der Rollout: GET {path} auf Port {port}. Der Liveness-Check hat den Container bereits {restarts}-mal neu gestartet, der Check schlägt also fehl und ist nicht nur langsam. Prüfe, ob der Pfad auf dem eigenen Port des Services einen 2xx- oder 3xx-Status zurückgibt.{hint}",
  "deploys.reason.probe_http_failed":
    "Der Container läuft, aber sein {kind}-Health-Check war innerhalb des Rollout-Zeitfensters nie erfolgreich, daher ist das Deployment fehlgeschlagen: GET {path} auf Port {port}. Prüfe, ob der Pfad auf dem eigenen Port des Services einen 2xx- oder 3xx-Status zurückgibt.{hint}",
  "deploys.reason.probe_http_failed_restarted":
    "Der Container läuft, aber sein {kind}-Health-Check war innerhalb des Rollout-Zeitfensters nie erfolgreich, daher ist das Deployment fehlgeschlagen: GET {path} auf Port {port}. Der Liveness-Check hat den Container bereits {restarts}-mal neu gestartet, der Check schlägt also fehl und ist nicht nur langsam. Prüfe, ob der Pfad auf dem eigenen Port des Services einen 2xx- oder 3xx-Status zurückgibt.{hint}",
  "deploys.reason.probe_tcp_waiting":
    "Der Container läuft, aber sein {kind}-Health-Check war noch nicht erfolgreich, daher wartet der Rollout: ein TCP-Connect auf Port {port}. Es ist kein Health-Check-Pfad gesetzt, daher ist der Check ein TCP-Connect, der nur fragt, ob der Prozess auf diesem Port lauscht.{hint}",
  "deploys.reason.probe_tcp_waiting_restarted":
    "Der Container läuft, aber sein {kind}-Health-Check war noch nicht erfolgreich, daher wartet der Rollout: ein TCP-Connect auf Port {port}. Der Liveness-Check hat den Container bereits {restarts}-mal neu gestartet, der Check schlägt also fehl und ist nicht nur langsam. Es ist kein Health-Check-Pfad gesetzt, daher ist der Check ein TCP-Connect, der nur fragt, ob der Prozess auf diesem Port lauscht.{hint}",
  "deploys.reason.probe_tcp_failed":
    "Der Container läuft, aber sein {kind}-Health-Check war innerhalb des Rollout-Zeitfensters nie erfolgreich, daher ist das Deployment fehlgeschlagen: ein TCP-Connect auf Port {port}. Es ist kein Health-Check-Pfad gesetzt, daher ist der Check ein TCP-Connect, der nur fragt, ob der Prozess auf diesem Port lauscht.{hint}",
  "deploys.reason.probe_tcp_failed_restarted":
    "Der Container läuft, aber sein {kind}-Health-Check war innerhalb des Rollout-Zeitfensters nie erfolgreich, daher ist das Deployment fehlgeschlagen: ein TCP-Connect auf Port {port}. Der Liveness-Check hat den Container bereits {restarts}-mal neu gestartet, der Check schlägt also fehl und ist nicht nur langsam. Es ist kein Health-Check-Pfad gesetzt, daher ist der Check ein TCP-Connect, der nur fragt, ob der Prozess auf diesem Port lauscht.{hint}",
  "deploys.reason.rollout_deadline_exceeded":
    "Der Rollout wurde nicht innerhalb der Fortschrittsfrist gesund",
  "deploys.reason.pre_deploy_window_exceeded":
    "Der Pre-Deploy-Befehl wurde nicht innerhalb seines {minutes}-Minuten-Fensters beendet; prüfe die Pre-Deploy-Logs",
  "deploys.reason.pre_deploy_out_of_memory":
    "Dem Pre-Deploy-Befehl ist der Arbeitsspeicher ausgegangen (Exit-Code {code}); prüfe die Pre-Deploy-Logs",
  "deploys.reason.pre_deploy_exited":
    "Der Pre-Deploy-Befehl wurde mit Code {code} beendet; prüfe die Pre-Deploy-Logs",
  "deploys.reason.pre_deploy_failed":
    "Der Pre-Deploy-Befehl ist fehlgeschlagen; prüfe die Pre-Deploy-Logs",
  "deploys.reason.pre_deploy_could_not_launch":
    "Der Pre-Deploy-Befehl konnte nicht gestartet werden: Die Container-Runtime konnte sein Programm nicht starten; das Programm wurde nie ausgeführt, daher gibt es keine Pre-Deploy-Logs",
  "deploys.reason.pre_deploy_program_missing":
    "Der Pre-Deploy-Befehl konnte nicht gestartet werden: Das Programm „{program}“ ist in diesem Image nicht vorhanden; das Programm wurde nie ausgeführt, daher gibt es keine Pre-Deploy-Logs",
  "deploys.reason.pre_deploy_program_not_executable":
    "Der Pre-Deploy-Befehl konnte nicht gestartet werden: Das Programm „{program}“ ist in diesem Image nicht ausführbar; das Programm wurde nie ausgeführt, daher gibt es keine Pre-Deploy-Logs",
  "deploys.reason.pre_deploy_program_not_executed":
    "Der Pre-Deploy-Befehl konnte nicht gestartet werden: Die Container-Runtime konnte „{program}“ nicht ausführen; das Programm wurde nie ausgeführt, daher gibt es keine Pre-Deploy-Logs",
  "deploys.reason.build_never_started":
    "Der Build wurde nie gestartet: {cause}",
  "deploys.reason.build_abandoned":
    "Der Build wurde nicht innerhalb des Build-Zeitfensters beendet, und der App-Datensatz dieses Services konnte nicht gelesen werden, um den Grund zu erklären",
  "deploys.reason.deploy_abandoned":
    "Das Deployment wurde nicht innerhalb seines Zeitfensters beendet, und der App-Datensatz dieses Services konnte nicht gelesen werden, um den Grund zu erklären",
  "deploys.reason.platform_error":
    "bex konnte diesen Release wegen eines Plattformfehlers nicht anwenden, nicht wegen deines Codes oder deiner Einstellungen. {support} mit der Referenz {ref}",
  "deploys.reason.canceled_suspended":
    "Abgebrochen, als der Service pausiert wurde",
  "deploys.reason.superseded_by_newer_release":
    "Durch einen neueren Release ersetzt",
  "deploys.reason.superseded_by": "Ersetzt durch {deploy}",
  "deploys.reason.canceled_by_restart":
    "Abgebrochen durch den Neustart {deploy}, der den laufenden Release beibehalten hat: Was dieses Deployment anwenden sollte, wurde nicht deployt",
  "deploys.reason.canceled_along_with": "Zusammen mit {deploy} abgebrochen",
  "deploys.reason.canceled_along_with_newer":
    "Zusammen mit einem neueren Deployment abgebrochen",
  "deploys.reason.restart_service_gone": "Der Service existiert nicht mehr",
  "deploys.reason.restart_wait_timed_out":
    "Das Deployment, auf das dieser Neustart gewartet hat, wurde nicht innerhalb von {wait} beendet",
  "deploys.reason.deploy_wait_timed_out":
    "Das Deployment, auf das dieses wartete, wurde nicht innerhalb von {wait} abgeschlossen",
  "deploys.reason.probe_other_waiting":
    "Der Container läuft, aber sein {kind}-Health-Check war noch nicht erfolgreich, daher wartet der Rollout: der konfigurierte Health-Check. Prüfe, ob der Pfad auf dem eigenen Port des Services einen 2xx- oder 3xx-Status zurückgibt.{hint}",
  "deploys.reason.probe_other_waiting_restarted":
    "Der Container läuft, aber sein {kind}-Health-Check war noch nicht erfolgreich, daher wartet der Rollout: der konfigurierte Health-Check. Der Liveness-Check hat den Container bereits {restarts}-mal neu gestartet, der Check schlägt also fehl und ist nicht nur langsam. Prüfe, ob der Pfad auf dem eigenen Port des Services einen 2xx- oder 3xx-Status zurückgibt.{hint}",
  "deploys.reason.probe_other_failed":
    "Der Container läuft, aber sein {kind}-Health-Check war innerhalb des Rollout-Zeitfensters nie erfolgreich, daher ist das Deployment fehlgeschlagen: der konfigurierte Health-Check. Prüfe, ob der Pfad auf dem eigenen Port des Services einen 2xx- oder 3xx-Status zurückgibt.{hint}",
  "deploys.reason.probe_other_failed_restarted":
    "Der Container läuft, aber sein {kind}-Health-Check war innerhalb des Rollout-Zeitfensters nie erfolgreich, daher ist das Deployment fehlgeschlagen: der konfigurierte Health-Check. Der Liveness-Check hat den Container bereits {restarts}-mal neu gestartet, der Check schlägt also fehl und ist nicht nur langsam. Prüfe, ob der Pfad auf dem eigenen Port des Services einen 2xx- oder 3xx-Status zurückgibt.{hint}",
  "deploys.reason.probe_open_port_waiting":
    "Der Container läuft, aber sein {kind}-Health-Check war noch nicht erfolgreich, daher wartet der Rollout: ein TCP-Connect auf einen beliebigen offenen Port der Instanz. Es ist kein Health-Check-Pfad gesetzt, daher ist der Check ein TCP-Connect, der nur fragt, ob der Prozess auf mindestens einem Port lauscht.{hint}",
  "deploys.reason.probe_open_port_waiting_restarted":
    "Der Container läuft, aber sein {kind}-Health-Check war noch nicht erfolgreich, daher wartet der Rollout: ein TCP-Connect auf einen beliebigen offenen Port der Instanz. Der Liveness-Check hat den Container bereits {restarts}-mal neu gestartet, der Check schlägt also fehl und ist nicht nur langsam. Es ist kein Health-Check-Pfad gesetzt, daher ist der Check ein TCP-Connect, der nur fragt, ob der Prozess auf mindestens einem Port lauscht.{hint}",
  "deploys.reason.probe_open_port_failed":
    "Der Container läuft, aber sein {kind}-Health-Check war innerhalb des Rollout-Zeitfensters nie erfolgreich, daher ist das Deployment fehlgeschlagen: ein TCP-Connect auf einen beliebigen offenen Port der Instanz. Es ist kein Health-Check-Pfad gesetzt, daher ist der Check ein TCP-Connect, der nur fragt, ob der Prozess auf mindestens einem Port lauscht.{hint}",
  "deploys.reason.probe_open_port_failed_restarted":
    "Der Container läuft, aber sein {kind}-Health-Check war innerhalb des Rollout-Zeitfensters nie erfolgreich, daher ist das Deployment fehlgeschlagen: ein TCP-Connect auf einen beliebigen offenen Port der Instanz. Der Liveness-Check hat den Container bereits {restarts}-mal neu gestartet, der Check schlägt also fehl und ist nicht nur langsam. Es ist kein Health-Check-Pfad gesetzt, daher ist der Check ein TCP-Connect, der nur fragt, ob der Prozess auf mindestens einem Port lauscht.{hint}",
  "deploys.reason.hint_image_default_port":
    " Auf Port {port} hat nichts eine TCP-Verbindung angenommen; das ist der Standard, weil das Image keine TCP-Ports deklariert. Der Server muss Host 0.0.0.0 auf dem Port in PORT ({port}) binden.",
  "deploys.reason.hint_image_declared_ports":
    " Auf Port {port} hat nichts eine TCP-Verbindung angenommen; das ist der primäre Port, der aus den deklarierten TCP-Ports des Images ({ports}) gewählt wurde. Binde den Server an 0.0.0.0 auf einem dieser Ports oder setze die Umgebungsvariable PORT auf den Port, auf dem er lauscht.",
  "deploys.reason.hint_web_image_declared_ports":
    " Auf Port {port} hat nichts eine TCP-Verbindung angenommen; das ist der primäre Port, der aus den deklarierten TCP-Ports des Images ({ports}) gewählt wurde. Der Server muss Host 0.0.0.0 auf dem Port in PORT ({env}) binden oder auf einem der deklarierten Ports des Images.",
  "deploys.reason.hint_env_port_only":
    " Auf Port {port} hat nichts eine TCP-Verbindung angenommen; er wurde durch die Umgebungsvariable PORT des Services gesetzt, und das Image deklariert keinen anderen TCP-Port. Binde den Server an 0.0.0.0 auf Port {port} oder setze die Umgebungsvariable PORT auf den Port, auf dem er lauscht.",
  "deploys.reason.hint_env_port_closed":
    " Auf Port {port} hat nichts eine TCP-Verbindung angenommen; er wurde durch die Umgebungsvariable PORT des Services gesetzt. Binde den Server an 0.0.0.0 auf Port {port}, oder ändere die Umgebungsvariable PORT auf den Port, auf dem er lauscht.",
  "deploys.reason.hint_last_result": " Letztes Ergebnis: {result}.",
  "deploys.reason.hint_configured_port_only":
    " Auf Port {port} hat nichts eine TCP-Verbindung angenommen; er wurde durch den konfigurierten Port des Services gesetzt, und das Image deklariert keinen anderen TCP-Port. Binde den Server an 0.0.0.0 auf Port {port} oder setze die Umgebungsvariable PORT auf den Port, auf dem er lauscht.",
  "deploys.reason.hint_env_port_declared":
    " Auf Port {port} hat nichts eine TCP-Verbindung angenommen; er wurde durch die Umgebungsvariable PORT des Services gesetzt, und das Image deklariert TCP-Ports ({ports}). Ändere die Umgebungsvariable PORT auf den Port, auf dem er lauscht, oder entferne sie, um den Port des Images zu verwenden.",
  "deploys.reason.hint_configured_port_declared":
    " Auf Port {port} hat nichts eine TCP-Verbindung angenommen; er wurde durch den konfigurierten Port des Services gesetzt, und das Image deklariert TCP-Ports ({ports}). Setze die Umgebungsvariable PORT auf den Port, auf dem er lauscht.",
  "deploys.reason.hint_background_worker":
    " Wenn der Service auf keinem Port Traffic empfangen muss, erstelle stattdessen einen Background Worker.",
  "deploys.reason.hint_no_http_discovered":
    " Beim Erkennen während des Starts hat kein Port auf HTTP geantwortet.",
  "deploys.reason.hint_listening": " Der Prozess lauscht auf Port {port}.",
  "deploys.reason.hint_listening_adopted":
    " Der Prozess lauscht auf Port {port}, den der Service jetzt verwendet.",
  "deploys.reason.hint_listening_ports":
    " Der Prozess lauscht auf den Ports {ports}, nicht auf Port {port}; setze die Umgebungsvariable PORT auf den, der HTTP bedient.",
  "deploys.reason.hint_listening_primary":
    " Der Prozess lauscht auf Port {port}, den der Service jetzt als primären Port verwendet.",
  "deploys.reason.hint_no_open_port":
    " Auf der Instanz wurde kein offener Port erkannt: Der Server muss Host 0.0.0.0 auf dem Port in PORT ({port}) binden.",
  "deploys.reason.hint_no_open_port_before":
    " Auf der Instanz wurde kein offener Port erkannt: Der Server muss Host 0.0.0.0 auf dem Port in PORT ({port}) binden; zuvor lauschte er auf Port {previous}.",
  "deploys.reason.hint_no_open_service_port":
    " Auf der Instanz wurde kein offener Port erkannt: Der Server muss Host 0.0.0.0 auf dem Port des Services ({port}) binden.",
  "deploys.reason.hint_no_open_port_localhost":
    " Auf 0.0.0.0 wurde kein offener Port erkannt, aber auf localhost sind Ports offen ({ports}): Der Server muss Host 0.0.0.0 auf dem Port in PORT ({port}) binden.",
  "deploys.reason.hint_no_open_http_port":
    " Auf 0.0.0.0 sind Ports offen ({ports}), aber keiner antwortet auf HTTP: Der Server muss HTTP auf dem Port in PORT ({port}) bereitstellen. Wenn der Service keinen öffentlichen HTTP-Traffic empfangen muss, erstelle stattdessen einen Private Service.",
  "deploys.reason.hint_reserved_port":
    " Der Prozess stellt HTTP auf Port {reserved} bereit, der reserviert ist: Binde den Server stattdessen an 0.0.0.0 auf dem Port in PORT ({port}). Reserviert sind die Ports 18012, 18013 und 19099.",
  "deploys.reason.hint_crash_port_bind":
    " Falls der Absturz an der Port-Bindung liegt: Der Prozess muss auf $PORT ({port}) lauschen.",
  "deploys.reason.hint_early_exit_port":
    " Der Server muss auf $PORT ({port}) lauschen, bis er SIGTERM erhält.",
  "deploys.reason.queued_build_limit":
    "{noun} hat {active}/{limit} gleichzeitige Builds aktiv; Warten auf einen freien Platz",
  "deploys.reason.queued_cluster_full":
    "Die Build-Kapazität des Clusters ist ausgelastet; Warten auf einen freien Platz",
  "deploys.reason.queued_slot_taken":
    "Ein gleichzeitiger Dispatch hat den letzten Build-Platz belegt; Warten auf einen freien Platz",
  "deploys.reason.queued_database":
    "Warten, bis die verknüpfte Datenbank {database} verfügbar ist, bevor der Build startet",
  "deploys.reason.queued_key_value":
    "Warten, bis der verknüpfte Key Value {keyvalue} verfügbar ist, bevor der Build startet",
  "deploys.reason.queued_service":
    "Warten, bis der verknüpfte Dienst {service} live ist, bevor der Build startet",
  "deploys.reason.queued_datastore":
    "Warten auf die Verbindungsdetails eines verknüpften Datastores, bevor der Build startet",
  "deploys.reason.waiting_database":
    "Warten, bis die verknüpfte Datenbank {database} verfügbar ist",
  "deploys.reason.waiting_key_value":
    "Warten, bis der verknüpfte Key Value {keyvalue} verfügbar ist",
  "deploys.reason.waiting_service":
    "Warten, bis der verknüpfte Dienst {service} live ist",
  "deploys.reason.queued_build_credential":
    "Warten, bis die Registry die Build-Zugangsdaten dieser App akzeptiert",
  "deploys.reason.queued_pull_credential":
    "Warten, bis die Registry die Pull-Zugangsdaten dieser App akzeptiert",
  "deploys.reason.queued_capacity": "Warten auf Build-Kapazität: {detail}",
  "deploys.reason.queued_capacity_pod":
    "Warten auf Build-Kapazität: Build-Job wurde abgesendet; Warten auf die Erstellung seines Build-Pods",
  "deploys.reason.queued_capacity_no_node":
    "Warten auf Build-Kapazität: Noch kein Build-Node hat dafür Platz",
  "deploys.reason.queued_capacity_short":
    "Warten auf Build-Kapazität: Noch kein Build-Node hat dafür Platz (nicht genug freie {resources})",
  "deploys.reasonParam.kind.startup": "Startup",
  "deploys.reasonParam.kind.readiness": "Readiness",
  "deploys.reasonParam.noun.workspace": "Workspace",
  "deploys.reasonWait.duration": "{units}",
  "deploys.reasonWait.hours": "{hours} Std.",
  "deploys.reasonWait.minutes": "{minutes} Min.",
  "deploys.reasonWait.seconds": "{seconds} Sek.",
  "deploys.factBuild": "Build-Ausführung",
  "deploys.factBuildSource": "Build-Quelle",
  "deploys.buildIdLabel": "Build-ID",
  "deploys.buildIdCopied": "Build-ID kopiert",
  "deploys.buildIdCopyFailed": "Build-ID konnte nicht kopiert werden",
  "deploys.buildSourceIdLabel": "Build-Quellen-ID",
  "deploys.buildSourceIdCopyFailed":
    "Build-Quellen-ID konnte nicht kopiert werden",
  "deploys.noticesTitle": "Hinweise",
  "deploys.noticeTroubleshoot":
    "In unserer {link} findest du gängige Wege, Probleme mit deinem Deploy zu beheben.",
  "deploys.noticeTroubleshootLink": "Dokumentation",
  "deploys.noticeRebuildSource":
    "Der Build dieses Deployments stammt aus der Build-Quelle {source}.",
  "deploys.noticeRebuildBody":
    "Baue den neuesten Commit neu und deploye ihn auf diesen Dienst und die anderen verknüpften Dienste.",
  "deploys.noticeBuildCacheCleared": "Build-Cache geleert",
  "deploys.noticeFreePlan": "Auf einen kostenlosen Compute-Plan umgestellt",
  "deploys.noticeMaintenance":
    "bex führt regelmäßig Wartungen ohne Ausfallzeit durch, um die Zuverlässigkeit der Plattform zu sichern.",
  "deploys.noticeRolledBackTo": "Rollback auf {deploy}",
  "deploys.noticeBuildGone":
    "Ein Rollback ist nicht möglich, weil dieser Build nicht mehr existiert.",
  "deploys.noticeSettingsGone":
    "Ein Rollback ist nicht möglich, weil die Umgebungsvariablen, Secret-Dateien und Befehle dieses Deploys nicht mehr gespeichert sind.",
  "deploys.noticeSyncedFrom": "Synchronisiert aus {blueprint}",
  "deploys.noticeCanceledByYou": "Von dir abgebrochen",
  "deploys.noticeCanceledByYouViaApi": "Von dir über die API abgebrochen",
  "deploys.noticeCanceledBy": "Abgebrochen von {user}",
  "deploys.noticeCanceledByViaApi": "Abgebrochen von {user} über die API",
  "deploys.noticeInProgress": "{deploy} läuft gerade",
  "deploys.noticeAnotherDeploy": "Ein anderes Deployment",
  "deploys.noticeCancelPolicy":
    "Damit laufende Deployments nicht abgebrochen werden, wenn neue ausgelöst werden, passe deine {policy} an.",
  "deploys.noticeQueuePolicy":
    "Damit Deployments nicht in die Warteschlange kommen, passe deine {policy} an.",
  "deploys.noticePolicyLink": "Richtlinie für überlappende Deployments",
  "deploys.noticeHealthWaiting":
    "Warte darauf, dass der interne {link} einen erfolgreichen Statuscode zurückgibt",
  "deploys.noticeHealthWaitingAt":
    "Warte darauf, dass der interne {link} einen erfolgreichen Statuscode zurückgibt, unter: {address}",
  "deploys.noticeHealthTimedOut":
    "Zeitüberschreitung beim Warten darauf, dass der interne {link} einen erfolgreichen Statuscode zurückgibt",
  "deploys.noticeHealthTimedOutAt":
    "Zeitüberschreitung beim Warten darauf, dass der interne {link} einen erfolgreichen Statuscode zurückgibt, unter: {address}",
  "deploys.noticeHealthLink": "Health Check",
  "deploys.reservedPortWarning":
    "Dein Service lauscht anscheinend auf Port {port}, einem reservierten Port für {link} Bitte konfiguriere deinen Service so, dass er auf einem Port lauscht, der nicht zu unseren reservierten Ports gehört: {ports}.",
  "deploys.reservedPortWarningLink": "kostenlose Compute-Pläne.",
  "deploys.rollbackTitle": "Rollback bestätigen",
  "deploys.rollbackLead":
    "Ein Rollback macht bestimmte Konfigurationsänderungen rückgängig.",
  "deploys.rollbackLearnMore": "Mehr erfahren.",
  "deploys.rollbackLoading": "Konfigurationsänderungen werden geladen",
  "deploys.rollbackUnavailable":
    "Die Konfiguration des aktuellen Live-Deployments konnte nicht geladen werden. Ein Rollback auf dieses Deployment könnte unerwartete Konfigurationsänderungen verursachen.",
  "deploys.rollbackNoChanges":
    "Keine Konfigurationsänderungen seit diesem Deployment.",
  "deploys.rollbackRowStartCommand": "Startbefehl",
  "deploys.rollbackRowPreDeployCommand": "Pre-Deploy-Befehl",
  "deploys.rollbackRowDockerCommand": "Docker-Befehl",
  "deploys.rollbackRowHealthCheckPath": "Health-Check-Pfad",
  "deploys.rollbackRowInstances": "Instanzen",
  "deploys.rollbackRowEnvVars": "Umgebungsvariablen",
  "deploys.rollbackRowEnvGroup": "Umgebungsgruppe",
  "deploys.rollbackRowSecretFiles": "Secret-Dateien",
  "deploys.rollbackRowPlan": "Tarif",
  "deploys.rollbackNone": "keiner",
  "deploys.rollbackChange": "Konfigurationsänderung",
  "deploys.rollbackRemoved": "Entfernt",
  "deploys.rollbackAdded": "Hinzugefügt",
  "deploys.rollbackEnvKey": "Schlüssel",
  "deploys.rollbackEnvValue": "Wert",
  "deploys.rollbackSecretFileAdded":
    "Die Secret-Datei {name} wurde nach diesem Deployment hinzugefügt. Das Rollback ignoriert sie.",
  "deploys.rollbackSecretFileDeleted":
    "Die Secret-Datei {name} wurde nach diesem Deployment gelöscht. Das Rollback stellt die Datei wieder her.",
  "deploys.rollbackSecretFileChanged":
    "Die Secret-Datei {name} wurde nach diesem Deployment geändert. Das Rollback stellt den ursprünglichen Inhalt wieder her.",
  "deploys.rollbackGroupUnlink":
    "Das Rollback trennt die Umgebungsgruppe {name}, die nach diesem Deployment mit dem Service verknüpft wurde.",
  "deploys.rollbackGroupLink":
    "Das Rollback verknüpft die Umgebungsgruppe {name} wieder, die nach diesem Deployment vom Service getrennt wurde.",
  "deploys.rollbackGroupDeleted_one":
    "Dieses Deployment war mit {n} Umgebungsgruppe verknüpft, die inzwischen gelöscht wurde. Sie kann nicht wiederhergestellt werden.",
  "deploys.rollbackGroupDeleted_other":
    "Dieses Deployment war mit {n} Umgebungsgruppen verknüpft, die inzwischen gelöscht wurden. Sie können nicht wiederhergestellt werden.",
  "deploys.rollbackGroupCurrentValues":
    "Das Rollback verwendet die aktuellen Schlüssel und Werte der Umgebungsgruppen, die mit diesem Deployment verknüpft sind.",
  "deploys.rollbackStaticGroupNotUse":
    "Das Rollback verwendet die Umgebungsgruppe {name} nicht, die nach diesem Build zur Site hinzugefügt wurde.",
  "deploys.rollbackStaticGroupUse":
    "Das Rollback verwendet die Umgebungsgruppe {name}, die nach diesem Build von der Site getrennt wurde.",
  "deploys.rollbackStaticGroupDeleted_one":
    "Dieser Build hat {n} Umgebungsgruppe verwendet, die inzwischen gelöscht wurde. Das Rollback verwendet ihre ursprünglichen Werte.",
  "deploys.rollbackStaticGroupDeleted_other":
    "Dieser Build hat {n} Umgebungsgruppen verwendet, die inzwischen gelöscht wurden. Das Rollback verwendet ihre ursprünglichen Werte.",
  "deploys.rollbackStaticGroupOriginalValues":
    "Das Rollback verwendet die ursprünglichen Werte der Umgebungsgruppen, die dieser Build verwendet hat.",
  "deploys.rollbackPlanWarning":
    "Dein aktueller Tarif bietet weniger CPU und Arbeitsspeicher als der Tarif, mit dem dieses Deployment ursprünglich lief. Möglicherweise musst du zu einem anderen Tarif wechseln, damit das Rollback gelingt.",
  "deploys.rollbackStaticNotice":
    "Änderungen an {what} werden nicht zurückgesetzt.",
  "deploys.rollbackStaticNoticeWhat": "Redirects, Rewrites und Headern",
  "deploys.rollbackAutoDeployTitle": "Auto-Deploy",
  "deploys.rollbackAutoDeployBody":
    "Es wird für diesen Service deaktiviert, um versehentliche Deployments zu verhindern.",
  "deploys.rollbackConfirm": "Rollback auf dieses Deployment",
  "deploys.rollbackCancel": "Abbrechen",
  "deploys.rollbackErrorTitle": "Fehler:",
};

export default deDeploys;

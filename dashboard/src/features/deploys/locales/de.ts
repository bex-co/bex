import type { TranslationEntry } from "@/i18n";

const deDeploys: Record<string, TranslationEntry> = {
  "deploys.statusCreated": {
    message: "Gestartet",
    description: "Deploy status: created",
  },
  "deploys.statusQueued": {
    message: "In Warteschlange",
    description: "Deploy status: queued",
  },
  "deploys.statusBuildInProgress": {
    message: "Build läuft",
    description: "Deploy status: build_in_progress",
  },
  "deploys.statusBuildFailed": {
    message: "Build fehlgeschlagen",
    description: "Deploy status: build_failed",
  },
  "deploys.statusPreDeployInProgress": {
    message: "Pre-Deploy",
    description: "Deploy status: pre_deploy_in_progress",
  },
  "deploys.statusPreDeployFailed": {
    message: "Pre-Deploy fehlgeschlagen",
    description: "Deploy status: pre_deploy_failed",
  },
  "deploys.statusUpdateInProgress": {
    message: "In Bearbeitung",
    description: "Deploy status: update_in_progress",
  },
  "deploys.statusUpdateFailed": {
    message: "Fehlgeschlagen",
    description: "Deploy status: update_failed",
  },
  "deploys.statusLive": {
    message: "Live",
    description: "Deploy status: live",
  },
  "deploys.statusCanceled": {
    message: "Abgebrochen",
    description: "Deploy status: canceled",
  },
  "deploys.statusDeactivated": {
    message: "Deployment erfolgreich",
    description: "Deploy status: deactivated",
  },
  "deploys.statusDeployFailed": {
    message: "Deployment fehlgeschlagen",
    description:
      "Deploy status in Render's words (w4/m994): any failed step, shown on the deploy page and Deploys rows; the status filter keeps one label per state",
  },
  "deploys.listCanceledWhenStarted": {
    message: "Abgebrochen, als {deploy} gestartet wurde",
    description:
      "Deploys row (w4/m994, Render's CancelReasonText): a deploy canceled when a newer one started; {deploy} is a link to that deploy",
  },
  "deploys.listCanceledWhenNewerStarted": {
    message: "Abgebrochen, als ein neueres Deployment gestartet wurde",
    description:
      "Deploys row (w4/m994, Render's CancelReasonText): a deploy canceled when a newer one started, which the cancel reason does not name",
  },
  "deploys.statusUnknown": {
    message: "Unbekannt",
    description: "Deploy status: unrecognized backend value",
  },
  "deploys.imageDigestCopy": {
    message: "Image-Digest kopieren",
    description:
      "Deploy header: accessible label of the button copying the image digest the deploy ran",
  },
  "deploys.imageDigestCopied": {
    message: "Image-Digest kopiert",
    description: "Deploy header: toast after copying the image digest",
  },
  "deploys.imageDigestCopyError": {
    message: "Kopieren in die Zwischenablage fehlgeschlagen",
    description: "Deploy header: toast when copying the image digest fails",
  },
  "deploys.duration": {
    message: "Dauer",
    description: "Deploy header: elapsed build/deploy time label",
  },
  "deploys.factStatus": {
    message: "Status",
    description:
      "Deploy page: label of the deploy's Status fact (Render's STATUS)",
  },
  "deploys.factDeployed": {
    message: "Bereitgestellt",
    description:
      "Deploy page: label of the fact giving when the deploy was created (Render's DEPLOYED)",
  },
  "deploys.factSource": {
    message: "Quelle",
    description:
      "Deploy page: label of the fact naming the commit or image the deploy ran (Render's SOURCE)",
  },
  "deploys.factScaling": {
    message: "Skalierung",
    description:
      "Deploy page (w1/m661, Render's DeployDetailsHeader): label of the fact counting the service's instances that run this deploy",
  },
  "deploys.scalingInstances_one": {
    message: "{deployed} von {total} Instanz",
    description:
      "Deploy page (w1/m661): the Scaling fact's value; {deployed} is how many of the service's instances run this deploy and {total} how many it needs, both shown as numbers (one)",
  },
  "deploys.scalingInstances_other": {
    message: "{deployed} von {total} Instanzen",
    description:
      "Deploy page (w1/m661): the Scaling fact's value; {deployed} is how many of the service's instances run this deploy and {total} how many it needs, both shown as numbers (other)",
  },
  "deploys.factPreDeploy": {
    message: "Pre-Deploy",
    description:
      "Deploy page: label of the fact giving the outcome of the deploy's pre-deploy command",
  },
  "deploys.factImage": {
    message: "Image",
    description:
      "Deploy page: label of the fact giving the image the deploy ran",
  },
  "deploys.preDeployRunning": {
    message: "Läuft",
    description:
      "Deploy page: Pre-deploy fact value while the pre-deploy command runs",
  },
  "deploys.preDeploySucceeded": {
    message: "Erfolgreich",
    description:
      "Deploy page: Pre-deploy fact value once the pre-deploy command succeeded",
  },
  "deploys.preDeployFailed": {
    message: "Fehlgeschlagen",
    description:
      "Deploy page: Pre-deploy fact value when the pre-deploy command failed",
  },
  "deploys.preDeployCanceled": {
    message: "Abgebrochen",
    description:
      "Deploy page: Pre-deploy fact value when the pre-deploy command was canceled",
  },
  "deploys.idLabel": {
    message: "Deployment-ID",
    description:
      "Deploy page: the deploy's id, named in its copy button's accessible name",
  },
  "deploys.idCopied": {
    message: "Deployment-ID kopiert",
    description: "Deploy page: toast after copying the deploy's id",
  },
  "deploys.idCopyFailed": {
    message: "Deployment-ID konnte nicht kopiert werden",
    description: "Deploy page: toast when copying the deploy's id fails",
  },
  "deploys.loadErrorTitle": {
    message: "Dieses Deployment konnte nicht geladen werden",
    description:
      "Deploy page: title of the state shown when the deploy itself could not be read",
  },
  "deploys.loadErrorBody": {
    message:
      "Dieses Deployment konnte gerade nicht gelesen werden. Das Deployment selbst ist nicht betroffen.",
    description:
      "Deploy page: body of the state shown when the deploy itself could not be read; says the deploy is unaffected",
  },
  "deploys.durationValue": {
    message: "Dauer {duration}",
    description: "Deploy row: elapsed build/deploy time",
  },
  "deploys.durationInProgress": {
    message: "Dauer läuft",
    description: "Deploy row: elapsed time is still running",
  },
  "deploys.durationActive": {
    message: "Läuft",
    description:
      "Deploys tab Duration column: bare running-elapsed marker (the column header supplies the label)",
  },
  "deploys.deployedAt": {
    message: "Deployt {timestamp}",
    description:
      'Deploy row: how long ago a live/deactivated deploy went live — {timestamp} is elapsed text like "2 hours ago" (its finish time; createdAt fallback)',
  },
  "deploys.createdAt": {
    message: "Erstellt {timestamp}",
    description:
      'Deploy row: how long ago a deploy that hasn\'t finished (created/queued/in-progress) was created — {timestamp} is elapsed text like "2 minutes ago"',
  },
  "deploys.canceledAt": {
    message: "Abgebrochen {timestamp}",
    description:
      'Deploy row: how long ago a canceled deploy was canceled — {timestamp} is elapsed text like "3 days ago" (its finish time; createdAt fallback)',
  },
  "deploys.failedAt": {
    message: "Fehlgeschlagen {timestamp}",
    description:
      'Deploy row: how long ago a build/pre-deploy/update failure landed — {timestamp} is elapsed text like "3 days ago" (its finish time; createdAt fallback)',
  },
  "deploys.listTriggeredBy": {
    message: "von {user}",
    description:
      "Deploys list row: after the row's time, the email of the person who triggered the deploy, with their avatar (Render's \"by <user>\", w1/220)",
  },
  "deploys.listTriggeredByYou": {
    message: "von dir",
    description:
      "Deploys list row: after the row's time, when the viewer triggered the deploy (Render's \"by you\", w1/220)",
  },
  "deploys.notYet": {
    message: "—",
    description:
      "Deploy header: placeholder for a timestamp that hasn't happened yet",
  },
  "deploys.triggerCreate": {
    message: "Erstes Deployment",
    description: "Deploy header: trigger=create label",
  },
  "deploys.triggerApi": {
    message: "API-Deployment",
    description: "Deploy header: trigger=api label (an API-key deploy, w4/413)",
  },
  "deploys.triggerManual": {
    message: "Manuelles Deployment",
    description:
      "Deploy header: trigger=manual label (a dashboard click, w4/413)",
  },
  "deploys.triggerRollback": {
    message: "Rollback auf {deployId}",
    description:
      "Deploy header: trigger label for a rollback deploy, naming the restored deploy (id must stay literal — never wrap in CSS capitalize)",
  },
  "deploys.triggerManualBy": {
    message: "Manuell über das Dashboard deployt",
    description:
      "Deploy page Trigger fact (w1/m756, Render's DeployDetailsHeader): what another person did on a dashboard Manual Deploy, the tooltip beside their avatar and email",
  },
  "deploys.triggerManualByYou": {
    message: "Von dir manuell über das Dashboard deployt",
    description:
      "Deploy page Trigger fact (w1/m756): the viewer's own dashboard Manual Deploy",
  },
  "deploys.triggerApiBy": {
    message: "Über die API deployt",
    description:
      "Deploy page Trigger fact (w1/m756): what another person did through the API, the tooltip beside their avatar and email",
  },
  "deploys.triggerApiByYou": {
    message: "Von dir über die API deployt",
    description:
      "Deploy page Trigger fact (w1/m756): the viewer's own deploy through the API",
  },
  "deploys.triggerRollbackBy": {
    message: "Über das Dashboard zurückgerollt",
    description:
      "Deploy page Trigger fact (w1/m756): another person's rollback, the tooltip beside their avatar and email",
  },
  "deploys.triggerRollbackByYou": {
    message: "Von dir über das Dashboard zurückgerollt",
    description:
      "Deploy page Trigger fact (w1/m756): the viewer's own rollback",
  },
  "deploys.triggerApiViaClientBy": {
    message: "Über {client} deployt",
    description:
      "Deploy page Trigger fact (w1/m805): what another person did with an API key or token, naming the client that sent it, the tooltip beside their avatar and email ({client} is the client's User-Agent as sent: keep it literal, never translate or capitalize it)",
  },
  "deploys.triggerApiViaClientByYou": {
    message: "Von dir über {client} deployt",
    description:
      "Deploy page Trigger fact (w1/m805): the viewer's own deploy with an API key or token, naming the client ({client} stays literal)",
  },
  "deploys.triggerRollbackApiBy": {
    message: "Über die API zurückgerollt",
    description:
      "Deploy page Trigger fact (w1/m805): another person's rollback through the API with no client recorded, the tooltip beside their avatar and email",
  },
  "deploys.triggerRollbackApiByYou": {
    message: "Von dir über die API zurückgerollt",
    description:
      "Deploy page Trigger fact (w1/m805): the viewer's own rollback through the API with no client recorded",
  },
  "deploys.triggerRollbackViaClientBy": {
    message: "Über {client} zurückgerollt",
    description:
      "Deploy page Trigger fact (w1/m805): another person's rollback through the API, naming the client that sent it ({client} stays literal)",
  },
  "deploys.triggerRollbackViaClientByYou": {
    message: "Von dir über {client} zurückgerollt",
    description:
      "Deploy page Trigger fact (w1/m805): the viewer's own rollback through the API, naming the client ({client} stays literal)",
  },
  "deploys.triggerConfigChangeBy": {
    message: "Umgebung aktualisiert",
    description:
      "Deploy page Trigger fact (w1/m756): another person's environment change that deployed, the tooltip beside their avatar and email",
  },
  "deploys.triggerConfigChangeByYou": {
    message: "Umgebung von dir aktualisiert",
    description:
      "Deploy page Trigger fact (w1/m756): the viewer's own environment change that deployed",
  },
  "deploys.triggerDeployHook": {
    message: "Deploy Hook",
    description: "Deploy row: trigger=deploy_hook label (secret-URL trigger)",
  },
  "deploys.triggerBlueprint": {
    message: "Blueprint-Sync",
    description: "Deploy row: trigger=blueprint label (Blueprint sync deploy)",
  },
  "deploys.triggerNewCommit": {
    message: "Neuer Commit",
    description: "Deploy row: trigger=new_commit label (git push redeploy)",
  },
  "deploys.triggerConfigChange": {
    message: "Konfigurationsänderung",
    description:
      "Deploy row: trigger=config_change label (an env var, secret file, or env-group edit that deployed)",
  },
  "deploys.triggerSettingsChange": {
    message: "Änderung der Einstellungen",
    description:
      "Deploy row: trigger=settings_change label (a Settings save that deployed, or a plan change; w8/m135)",
  },
  "deploys.triggerRestart": {
    message: "Neustart",
    description:
      "Deploy row: trigger=restart label (a Restart roll of the live release, w4/379)",
  },
  "deploys.triggerServiceResumed": {
    message: "Dienst fortgesetzt",
    description:
      "Deploy row: trigger=service_resumed label (the deploy a Resume opened on the release the service was serving, Render's service_resumed, w3/m643)",
  },
  "deploys.triggerDeployedByRender": {
    message: "Plattform-Rebuild",
    description:
      "Deploy row: trigger=deployed_by_render label (the platform rebuilt the live commit, e.g. to ship a runtime security patch)",
  },
  "deploys.logTypeFilter": {
    message: "Log-Typ",
    description:
      "Deploy log viewer: aria-label of the log-type filter dropdown (Render's All/Application/Build selector)",
  },
  "deploys.logTypeAll": {
    message: "Alle Logs",
    description: "Deploy log viewer type filter: show every log type",
  },
  "deploys.logTypeApp": {
    message: "Anwendungs-Logs",
    description:
      "Deploy log viewer type filter: app + pre-deploy lines, matching Render's Application bucket",
  },
  "deploys.logTypeBuild": {
    message: "Build-Logs",
    description: "Deploy log viewer type filter: build lines only",
  },
  "deploys.buildLogsStoreUnavailable": {
    message: "Historische Build-Logs sind nicht verfügbar",
    description:
      "Deploy detail page: title shown when the durable log store isn't wired",
  },
  "deploys.buildLogsStoreUnavailableBody": {
    message:
      "Dieses Dashboard ist nicht mit einem dauerhaften Log-Speicher verbunden. Anwendungs-Logs können für dieses Deployment trotzdem erscheinen.",
    description:
      "Deploy detail page: accurate explanation of a storeless build-log response",
  },
  "deploys.detailRefreshError": {
    message:
      "Dieses Deployment konnte nicht aktualisiert werden. Die zuletzt geladenen Details werden angezeigt.",
    description:
      "Deploy detail page: a background refresh of an already loaded deploy failed; the page keeps the last good details and offers a retry",
  },
  "deploys.logPartiallyLoaded": {
    message:
      "Nur ein Teil dieses Zeitraums ist geladen. Lade ältere Einträge, um frühere Zeilen zu durchsuchen.",
    description:
      "Deploy log viewer banner while older history remains unloaded. The panel's search and type/instance filters run over loaded lines only, so it must not claim a number of matches",
  },
  "deploys.logStepEndMissing": {
    message:
      "Dieses Deployment wurde abgebrochen, bevor der Pre-Deploy-Schritt beendet war, und die Abschlusszeit des Schritts wurde nicht aufgezeichnet, daher liegt seine spätere Ausgabe möglicherweise außerhalb dieses Fensters. Wähle in den Log-Optionen einen größeren Zeitraum, um sie zu sehen.",
    description:
      "Deploy log viewer: a canceled deploy's continued pre-deploy step has no recorded end, so the deploy window may omit its later output",
  },
  "deploys.logStepEndUnavailable": {
    message:
      "Es konnte nicht geprüft werden, wann der Pre-Deploy-Schritt dieses Deployments beendet wurde, daher liegt die spätere Ausgabe des Schritts möglicherweise außerhalb dieses Fensters. Versuche es erneut oder wähle in den Log-Optionen einen größeren Zeitraum.",
    description:
      "Deploy log viewer: reading a canceled deploy's continued pre-deploy step end failed; offers a retry",
  },
  "deploys.timelineTitle": {
    message: "Status-Zeitleiste",
    description: "Deploy detail page: status-timeline card title",
  },
  "deploys.timelineCreated": {
    message: "Deployment erstellt",
    description: "Deploy timeline: deploy row was created",
  },
  "deploys.timelineStarted": {
    message: "Deployment gestartet",
    description: "Deploy timeline: backend-provided startedAt timestamp",
  },
  "deploys.timelineInProgress": {
    message: "Deployment läuft",
    description: "Deploy timeline: current non-terminal deploy status",
  },
  "deploys.timelineLive": {
    message: "Deployment live",
    description: "Deploy timeline: successful terminal state",
  },
  "deploys.timelineFailed": {
    message: "Deployment fehlgeschlagen",
    description: "Deploy timeline: failed terminal state",
  },
  "deploys.timelineCanceled": {
    message: "Deployment abgebrochen",
    description: "Deploy timeline: canceled terminal state",
  },
  "deploys.timelineDeactivated": {
    message: "Deployment erfolgreich",
    description: "Deploy timeline: deactivated terminal state",
  },
  "deploys.timelineEventsUnavailable": {
    message:
      "Service-Ereignisse sind nicht verfügbar; es werden nur die Zeitstempel des Deployments angezeigt.",
    description:
      "Deploy timeline: graceful fallback when service-events query fails",
  },
  "deploys.autoDeployOffTitle": {
    message: "Auto-Deploy ist aus",
    description:
      "Deploys page banner title when the service's auto-deploy is off (Render, w3/064)",
  },
  "deploys.autoDeployOffBody": {
    message:
      "Pushes auf {branch} deployen diesen Service nicht. Deploye ihn manuell oder schalte Auto-Deploy wieder ein.",
    description: "Deploys page banner body; {branch} is the tracked git branch",
  },
  "deploys.autoDeployOffBodyNoBranch": {
    message:
      "Pushes deployen diesen Service nicht. Deploye ihn manuell oder schalte Auto-Deploy wieder ein.",
    description: "Deploys page banner body when the branch is unknown",
  },
  "deploys.autoDeployOffSettings": {
    message: "Auto-Deploy-Einstellungen",
    description: "Deploys page banner link to the service Settings page",
  },
  "deploys.deploysManualTitle": {
    message: "Deployments sind manuell",
    description:
      "Deploys page banner title for a repo whose pushes can't reach bex (pushDeliveryMethod unavailable)",
  },
  "deploys.deploysManualBody": {
    message:
      "bex empfängt die Pushes dieses Repositorys nicht, daher deployen sie diesen Service nicht. Deploye ihn manuell oder mit dem Deploy Hook, oder verbinde das Repository über die GitHub-App.",
    description:
      "Deploys page banner body for a repo whose pushes can't reach bex: no Auto-Deploy setting can turn deploys on push on (Render: a public Git URL must be deployed manually)",
  },
  "deploys.columnDeploy": {
    message: "Deployment",
    description:
      "Deploys tab table: first column header (status, id, commit, timestamp)",
  },
  "deploys.columnTrigger": {
    message: "Auslöser",
    description: "Deploys tab table: column header for what triggered a deploy",
  },
  "deploys.columnDuration": {
    message: "Dauer",
    description:
      "Deploys tab table: column header for elapsed build/deploy time",
  },
  "deploys.columnActions": {
    message: "Aktionen",
    description:
      "Deploys tab table: accessible-only header over the Cancel/Rollback action column",
  },
  "deploys.listEmpty": {
    message: "Noch keine Deployments.",
    description: "Deploys tab: empty state with no status filter",
  },
  "deploys.listEmptyFiltered": {
    message: "Keine Deployments entsprechen dem ausgewählten Status.",
    description: "Deploys tab: empty state while a status filter is active",
  },
  "deploys.listStatusFilterLabel": {
    message: "Nach Status filtern",
    description: "Deploys tab: aria-label of the status filter dropdown",
  },
  "deploys.listStatusAll": {
    message: "Alle Status",
    description: "Deploys tab: status filter option matching every deploy",
  },
  "deploys.listSearchPlaceholder": {
    message: "Deployments und Commits durchsuchen",
    description:
      "Placeholder of the deploy list's search field on every service's Deploys page (Render's text, w3/m555)",
  },
  "deploys.listSearchLabel": {
    message: "Geladene Deployments und Commits durchsuchen",
    description: "Deploys tab: accessible label for deploy-history search",
  },
  "deploys.manualBuild": {
    message: "Manueller Build",
    description:
      "Button beside a repo-backed cron job's deploy search that builds its latest commit and opens the new build (Render's Manual Build, w3/m555)",
  },
  "deploys.listClearSearch": {
    message: "Suche löschen",
    description:
      "Deploys tab: button under the no-match message that empties the search box",
  },
  "deploys.listMatchCount": {
    message: "Treffer: {matched} von {total} geladenen",
    description:
      "Deploys tab: count shown while a search is typed; matched = loaded deploys that match, total = loaded deploys",
  },
  "deploys.listLoadErrorTitle": {
    message: "Deploys konnten nicht geladen werden",
    description:
      "Deploys tab: heading of the error state when the deploy history could not be read; a Try again button follows",
  },
  "deploys.listLoadErrorBody": {
    message:
      "Deine Deploys sind nicht betroffen. Prüfe deine Verbindung und versuche es erneut.",
    description:
      "Deploys tab: body of the error state when the deploy history could not be read and the server gave no message; a Try again button follows",
  },
  "deploys.listEmptySearch": {
    message: "Keine geladenen Deployments entsprechen deiner Suche.",
    description:
      "Deploys tab: empty state when client-side search has no match",
  },
  "deploys.listCount_one": {
    message: "{count} Deployment",
    description: "Deploys tab: complete deploy count (singular)",
  },
  "deploys.listCount_other": {
    message: "{count} Deployments",
    description: "Deploys tab: complete deploy count (plural)",
  },
  "deploys.listCountLoaded_one": {
    message: "{count} Deployment geladen",
    description:
      "Deploys tab: loaded count when more server pages remain (singular)",
  },
  "deploys.listCountLoaded_other": {
    message: "{count} Deployments geladen",
    description:
      "Deploys tab: loaded count when more server pages remain (plural)",
  },
  "deploys.listLoadMore": {
    message: "Mehr laden",
    description: "Deploys tab: button fetching the next page of deploy history",
  },
  "deploys.listLoadMoreError": {
    message: "Ältere Deployments konnten nicht geladen werden.",
    description:
      "Deploys tab: toast when reading an older page of deploy history fails",
  },
  "deploys.logRangeLabel": {
    message: "Zeitraum",
    description:
      "Deploy log viewer options menu: heading over the time-range choices",
  },
  "deploys.logRangeDeploy": {
    message: "Deployment-Zeitraum",
    description:
      "Deploy log viewer: the default time range — the deploy's own createdAt..finishedAt window",
  },
  "deploys.logRangeLast15m": {
    message: "Letzte 15 Minuten",
    description: "Deploy log viewer: relative time-range option (?r=15m)",
  },
  "deploys.logRangeLast1h": {
    message: "Letzte Stunde",
    description: "Deploy log viewer: relative time-range option (?r=1h)",
  },
  "deploys.logRangeLast6h": {
    message: "Letzte 6 Stunden",
    description: "Deploy log viewer: relative time-range option (?r=6h)",
  },
  "deploys.logRangeLast24h": {
    message: "Letzte 24 Stunden",
    description: "Deploy log viewer: relative time-range option (?r=24h)",
  },
  "deploys.logRangeLast7d": {
    message: "Letzte 7 Tage",
    description: "Deploy log viewer: relative time-range option (?r=7d)",
  },
  "deploys.logWrap": {
    message: "Zeilen umbrechen",
    description:
      "Deploy log viewer options menu: toggle wrapping long log lines vs horizontal scroll",
  },
  "deploys.logTimestamps": {
    message: "Zeitstempel anzeigen",
    description:
      "Deploy log viewer options menu: toggle the per-line timestamp column",
  },
  "deploys.reason.http_port_waiting": {
    message:
      "Warten auf den Start des Containers, bevor sein HTTP-Port erkannt wird",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason http_port_waiting, w4/566)",
  },
  "deploys.reason.http_port_detecting": {
    message: "HTTP-Port des Containers wird erkannt",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason http_port_detecting, w4/566)",
  },
  "deploys.reason.http_port_limit": {
    message:
      "Der erkannte HTTP-Port überschreitet das Limit von 75 Ports des Services; setze PORT explizit",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason http_port_limit, w4/566)",
  },
  "deploys.reason.http_port_detected": {
    message: "HTTP auf Port {port} erkannt; wird darüber bereitgestellt",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason http_port_detected, w4/566); params are the sentence's values",
  },
  "deploys.reason.http_port_not_answering": {
    message:
      "Port {port} hat eine Verbindung angenommen, aber noch kein HTTP beantwortet; der Scan wird fortgesetzt, während der Container startet",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason http_port_not_answering, w4/566); params are the sentence's values",
  },
  "deploys.reason.http_port_none_yet": {
    message:
      "Noch kein Port antwortet auf HTTP; der Scan wird fortgesetzt, während der Container startet",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason http_port_none_yet, w4/566)",
  },
  "deploys.reason.http_port_fallback": {
    message:
      "Kein Port hat auf HTTP geantwortet; Fallback-Port {port} wird verwendet. Setze PORT auf den HTTP-Listener, falls er an einen anderen Port bindet",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason http_port_fallback, w4/566); params are the sentence's values",
  },
  "deploys.reason.http_port_localhost_only": {
    message:
      "Auf 0.0.0.0 wurde kein offener Port erkannt, aber auf localhost sind Ports offen ({ports}); binde den Server an Host 0.0.0.0. Der Scan wird fortgesetzt, während der Container startet",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason http_port_localhost_only, w8/388); params are the sentence's values: ports is the comma-separated list of ports the process listens on only at localhost",
  },
  "deploys.reason.http_port_none_http": {
    message:
      "Auf 0.0.0.0 sind Ports offen ({ports}), aber noch keiner antwortet auf HTTP; der Scan wird fortgesetzt, während der Container startet. Wenn der Service keinen öffentlichen HTTP-Traffic empfangen muss, erstelle stattdessen einen Private Service",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason http_port_none_http, w8/388); params are the sentence's values: ports is the comma-separated list of open ports that answer no HTTP",
  },
  "deploys.reason.image_not_found": {
    message:
      "Das Image {image} wurde in seiner Registry nicht gefunden: Das Repository oder der Tag existiert nicht. Prüfe die Image-URL und den Tag oder deploye einen Digest, der existiert",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason image_not_found, w4/566); params are the sentence's values",
  },
  "deploys.reason.image_credential_refused": {
    message:
      "{host} hat die Registry-Zugangsdaten dieses Services für das Image {image} abgelehnt (HTTP {status}). Prüfe Benutzernamen und Token der Zugangsdaten oder entferne die Zugangsdaten von diesem Service, um ein öffentliches Image anonym zu pullen",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason image_credential_refused, w4/566); params are the sentence's values",
  },
  "deploys.reason.image_access_refused": {
    message:
      "Die Registry hat den Zugriff auf das Image {image} verweigert. Wenn das Image privat ist, füge diesem Service Registry-Zugangsdaten für {host} hinzu",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason image_access_refused, w4/566); params are the sentence's values",
  },
  "deploys.reason.image_read_refused": {
    message:
      "Die Registry hat das Lesen des Images {image} verweigert (HTTP {status}). Prüfe die Image-URL und den Tag",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason image_read_refused, w4/566); params are the sentence's values",
  },
  "deploys.reason.image_registry_unreachable": {
    message:
      "Die Registry {host} hat {minutes} Minuten lang nicht auf das Lesen des Images {image} geantwortet. Warte und deploye erneut, oder prüfe die Statusseite des Registry-Anbieters",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason image_registry_unreachable, w4/692); params are the sentence's values",
  },
  "deploys.reason.image_registry_unavailable": {
    message:
      "Die Registry {host} ist nicht verfügbar und konnte das Image {image} nicht ausliefern. Warte und deploye erneut, oder prüfe die Statusseite des Registry-Anbieters",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason image_registry_unavailable, w4/m669): Render's Registry unavailable cause; params are the sentence's values",
  },
  "deploys.reason.image_registry_rate_limited": {
    message:
      "Die Registry {host} hat das Pullen des Images {image} wegen ihres Ratenlimits abgelehnt (HTTP 429). Warte, bis das Ratenlimit zurückgesetzt ist, verwende eine Registry-Zugangsberechtigung für ein Konto mit höherem Ratenlimit, oder spiegle das Image in eine andere Registry",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason image_registry_rate_limited, w4/m669): Render's Rate limited (429 error) cause with its three remedies; params are the sentence's values",
  },
  "deploys.reason.image_too_large": {
    message:
      "Das Image {image} ist komprimiert {size} GB groß und überschreitet das Limit von 10 GB für die komprimierte Größe eines Images. Verkleinere das Image, etwa mit einem Multi-Stage-Build oder einem kleineren Basis-Image, und deploye dann erneut",
    description:
      "A deploy failure reason by its code (bex-api DeployReason image_too_large, w4/734): a prebuilt image over Render's 10 GB compressed-size limit, refused before any pull; {size} is its compressed size in decimal GB, a number such as 10.40; params are the sentence's values",
  },
  "deploys.reason.image_user_unknown": {
    message:
      "Das Image {image} konfiguriert den Benutzer {user}, der in /etc/passwd oder /etc/group des Images nicht gefunden werden konnte. Setze USER auf eine numerische uid:gid oder auf einen im Image definierten Benutzer und deploye dann erneut",
    description:
      "A deploy failure reason by its code (bex-api DeployReason image_user_unknown, w6/m716): the image's OCI USER could not be resolved to a numeric uid:gid to initialize a newly created persistent disk; params are the sentence's values",
  },
  "deploys.reason.image_unavailable_serving": {
    message:
      "{cause}. Laufende Instanzen sind nicht betroffen, aber jede Aktion, die das Image erneut pullt, etwa ein Neustart oder eine Skalierung nach oben, schlägt fehl, bis das Image wieder erreichbar ist",
    description:
      "The Image Pull Failed message of a running service whose image its registry no longer serves, by its code (bex-api DeployReason image_unavailable_serving, w4/m671); {cause} is the image reason (image_not_found, image_credential_refused or image_access_refused), worded as its own part",
  },
  "deploys.reason.build_timed_out": {
    message:
      "Der Build wurde nicht innerhalb des Build-Zeitfensters beendet; prüfe die Build-Logs",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason build_timed_out, w4/566)",
  },
  "deploys.reason.build_out_of_memory": {
    message: "Beim Bauen deines Codes ging der Arbeitsspeicher aus (über {memory} belegt). Reduziere den Speicherbedarf deines Builds: Verlege Arbeit, die er nicht braucht, etwa die Typprüfung, aus dem Build heraus, oder begrenze den Heap eines Node.js-Builds mit NODE_OPTIONS=--max-old-space-size",
    description: "A deploy failure reason by its code (bex-api DeployReason build_out_of_memory, w33/m590): Render's sentence for a build that ran out of its memory, then the remedy; memory is the build's limit in Render's words (e.g. 8GB)",
  },
  "deploys.reason.pre_deploy_timed_out": {
    message:
      "Der Pre-Deploy-Befehl wurde nicht innerhalb seines Zeitfensters beendet; prüfe die Pre-Deploy-Logs",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason pre_deploy_timed_out, w4/566)",
  },
  "deploys.reason.health_timed_out": {
    message:
      "Das Deployment wurde nicht innerhalb des Health-Gate-Zeitfensters gesund; prüfe die Service-Logs",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason health_timed_out, w4/566)",
  },
  "deploys.reason.startup_out_of_memory": {
    message:
      "Der Arbeitsspeicher der Instanz ging beim Start aus (Limit {memory} für ihren Compute-Plan; Exit-Code {code}) — reduziere den Speicherverbrauch oder wähle einen größeren Compute-Plan",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason startup_out_of_memory, w4/630); params are the sentence's values: memory is the compute plan's memory limit (e.g. 512Mi), code the exit code",
  },
  "deploys.reason.startup_crash_restarting": {
    message:
      "Der Container wurde kurz nach dem Start beendet und startet wiederholt neu (letzter Exit-Code {code}) — prüfe die Service-Logs auf die Ausgabe des Absturzes.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason startup_crash_restarting, w8/386); params are the sentence's values: code is the exit code, hint the port advice (a part)",
  },
  "deploys.reason.startup_crash_stopped": {
    message:
      "Der Container wurde kurz nach dem Start beendet und seine Instanz wurde gestoppt (letzter Exit-Code {code}) — prüfe die Service-Logs auf die Ausgabe des Absturzes.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason startup_crash_stopped, w8/386); params are the sentence's values: code is the exit code, hint the port advice (a part)",
  },
  "deploys.reason.startup_early_exit_restarting": {
    message:
      "Der Container wurde kurz nach dem Start beendet und startet wiederholt neu (letzter Exit-Code 0): Der Prozess wurde „erfolgreich“, aber zu früh beendet. Ein Service läuft dauerhaft und darf sich erst beenden, wenn er SIGTERM erhält; nutze einen Cron Job für eine Aufgabe, die endet, sobald ihre Arbeit erledigt ist. Prüfe in den Service-Logs, warum er beendet wurde.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason startup_early_exit_restarting, w8/386); the start command exited with code 0; hint is the port advice (a part)",
  },
  "deploys.reason.startup_early_exit_stopped": {
    message:
      "Der Container wurde kurz nach dem Start beendet und seine Instanz wurde gestoppt (letzter Exit-Code 0): Der Prozess wurde „erfolgreich“, aber zu früh beendet. Ein Service läuft dauerhaft und darf sich erst beenden, wenn er SIGTERM erhält; nutze einen Cron Job für eine Aufgabe, die endet, sobald ihre Arbeit erledigt ist. Prüfe in den Service-Logs, warum er beendet wurde.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason startup_early_exit_stopped, w8/386); the start command exited with code 0; hint is the port advice (a part)",
  },
  "deploys.reason.probe_http_waiting": {
    message:
      "Der Container läuft, aber sein {kind}-Health-Check war noch nicht erfolgreich, daher wartet der Rollout: GET {path} auf Port {port}. Prüfe, ob der Pfad auf dem eigenen Port des Services einen 2xx- oder 3xx-Status zurückgibt.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_http_waiting, w4/591); params are the sentence's values",
  },
  "deploys.reason.probe_http_waiting_restarted": {
    message:
      "Der Container läuft, aber sein {kind}-Health-Check war noch nicht erfolgreich, daher wartet der Rollout: GET {path} auf Port {port}. Der Liveness-Check hat den Container bereits {restarts}-mal neu gestartet, der Check schlägt also fehl und ist nicht nur langsam. Prüfe, ob der Pfad auf dem eigenen Port des Services einen 2xx- oder 3xx-Status zurückgibt.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_http_waiting_restarted, w4/591); params are the sentence's values",
  },
  "deploys.reason.probe_http_failed": {
    message:
      "Der Container läuft, aber sein {kind}-Health-Check war innerhalb des Rollout-Zeitfensters nie erfolgreich, daher ist das Deployment fehlgeschlagen: GET {path} auf Port {port}. Prüfe, ob der Pfad auf dem eigenen Port des Services einen 2xx- oder 3xx-Status zurückgibt.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_http_failed, w4/591); params are the sentence's values",
  },
  "deploys.reason.probe_http_failed_restarted": {
    message:
      "Der Container läuft, aber sein {kind}-Health-Check war innerhalb des Rollout-Zeitfensters nie erfolgreich, daher ist das Deployment fehlgeschlagen: GET {path} auf Port {port}. Der Liveness-Check hat den Container bereits {restarts}-mal neu gestartet, der Check schlägt also fehl und ist nicht nur langsam. Prüfe, ob der Pfad auf dem eigenen Port des Services einen 2xx- oder 3xx-Status zurückgibt.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_http_failed_restarted, w4/591); params are the sentence's values",
  },
  "deploys.reason.probe_tcp_waiting": {
    message:
      "Der Container läuft, aber sein {kind}-Health-Check war noch nicht erfolgreich, daher wartet der Rollout: ein TCP-Connect auf Port {port}. Es ist kein Health-Check-Pfad gesetzt, daher ist der Check ein TCP-Connect, der nur fragt, ob der Prozess auf diesem Port lauscht.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_tcp_waiting, w4/591); params are the sentence's values",
  },
  "deploys.reason.probe_tcp_waiting_restarted": {
    message:
      "Der Container läuft, aber sein {kind}-Health-Check war noch nicht erfolgreich, daher wartet der Rollout: ein TCP-Connect auf Port {port}. Der Liveness-Check hat den Container bereits {restarts}-mal neu gestartet, der Check schlägt also fehl und ist nicht nur langsam. Es ist kein Health-Check-Pfad gesetzt, daher ist der Check ein TCP-Connect, der nur fragt, ob der Prozess auf diesem Port lauscht.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_tcp_waiting_restarted, w4/591); params are the sentence's values",
  },
  "deploys.reason.probe_tcp_failed": {
    message:
      "Der Container läuft, aber sein {kind}-Health-Check war innerhalb des Rollout-Zeitfensters nie erfolgreich, daher ist das Deployment fehlgeschlagen: ein TCP-Connect auf Port {port}. Es ist kein Health-Check-Pfad gesetzt, daher ist der Check ein TCP-Connect, der nur fragt, ob der Prozess auf diesem Port lauscht.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_tcp_failed, w4/591); params are the sentence's values",
  },
  "deploys.reason.probe_tcp_failed_restarted": {
    message:
      "Der Container läuft, aber sein {kind}-Health-Check war innerhalb des Rollout-Zeitfensters nie erfolgreich, daher ist das Deployment fehlgeschlagen: ein TCP-Connect auf Port {port}. Der Liveness-Check hat den Container bereits {restarts}-mal neu gestartet, der Check schlägt also fehl und ist nicht nur langsam. Es ist kein Health-Check-Pfad gesetzt, daher ist der Check ein TCP-Connect, der nur fragt, ob der Prozess auf diesem Port lauscht.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_tcp_failed_restarted, w4/591); params are the sentence's values",
  },
  "deploys.reason.rollout_deadline_exceeded": {
    message: "Der Rollout wurde nicht innerhalb der Fortschrittsfrist gesund",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason rollout_deadline_exceeded, w4/591)",
  },
  "deploys.reason.pre_deploy_window_exceeded": {
    message:
      "Der Pre-Deploy-Befehl wurde nicht innerhalb seines {minutes}-Minuten-Fensters beendet; prüfe die Pre-Deploy-Logs",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason pre_deploy_window_exceeded, w4/591); params are the sentence's values",
  },
  "deploys.reason.pre_deploy_out_of_memory": {
    message:
      "Dem Pre-Deploy-Befehl ist der Arbeitsspeicher ausgegangen (Exit-Code {code}); prüfe die Pre-Deploy-Logs",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason pre_deploy_out_of_memory, w4/591); params are the sentence's values",
  },
  "deploys.reason.pre_deploy_exited": {
    message:
      "Der Pre-Deploy-Befehl wurde mit Code {code} beendet; prüfe die Pre-Deploy-Logs",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason pre_deploy_exited, w4/591); params are the sentence's values",
  },
  "deploys.reason.pre_deploy_failed": {
    message:
      "Der Pre-Deploy-Befehl ist fehlgeschlagen; prüfe die Pre-Deploy-Logs",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason pre_deploy_failed, w4/591)",
  },
  "deploys.reason.pre_deploy_could_not_launch": {
    message:
      "Der Pre-Deploy-Befehl konnte nicht gestartet werden: Die Container-Runtime konnte sein Programm nicht starten; das Programm wurde nie ausgeführt, daher gibt es keine Pre-Deploy-Logs",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason pre_deploy_could_not_launch, w4/591)",
  },
  "deploys.reason.build_never_started": {
    message: "Der Build wurde nie gestartet: {cause}",
    description:
      "A deploy failure reason by its code (bex-api DeployReason build_never_started, w4/591); {cause} is the operator's wait, whose sentences are worded as parts (w5/m356)",
  },
  "deploys.reason.build_abandoned": {
    message:
      "Der Build wurde nicht innerhalb des Build-Zeitfensters beendet, und der App-Datensatz dieses Services konnte nicht gelesen werden, um den Grund zu erklären",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason build_abandoned, w4/591)",
  },
  "deploys.reason.deploy_abandoned": {
    message:
      "Das Deployment wurde nicht innerhalb seines Zeitfensters beendet, und der App-Datensatz dieses Services konnte nicht gelesen werden, um den Grund zu erklären",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason deploy_abandoned, w4/591)",
  },
  "deploys.reason.platform_error": {
    message:
      "bex konnte diesen Release wegen eines Plattformfehlers nicht anwenden, nicht wegen deines Codes oder deiner Einstellungen. Wende dich mit der Referenz {ref} an den Support",
    description:
      "A deploy failure reason by its code (bex-api DeployReason platform_error, w9/090): the platform refused one of bex's own changes; {ref} is the support reference, shown as-is",
  },
  "deploys.reason.canceled_suspended": {
    message: "Abgebrochen, als der Service pausiert wurde",
    description:
      "A canceled deploy's cancel reason by its code (bex-api DeployReason canceled_suspended, w4/591): Render's CancelReasonText for a suspend (w1/232)",
  },
  "deploys.reason.superseded_by_newer_release": {
    message: "Durch einen neueren Release ersetzt",
    description:
      "A canceled deploy's cancel reason by its code (bex-api DeployReason superseded_by_newer_release, w4/591)",
  },
  "deploys.reason.superseded_by": {
    message: "Ersetzt durch {deploy}",
    description:
      "A canceled deploy's cancel reason by its code (bex-api DeployReason superseded_by, w4/591); params are the sentence's values",
  },
  "deploys.reason.canceled_by_restart": {
    message:
      "Abgebrochen durch den Neustart {deploy}, der den laufenden Release beibehalten hat: Was dieses Deployment anwenden sollte, wurde nicht deployt",
    description:
      "A canceled deploy's cancel reason by its code (bex-api DeployReason canceled_by_restart, w4/591); params are the sentence's values",
  },
  "deploys.reason.canceled_along_with": {
    message: "Zusammen mit {deploy} abgebrochen",
    description:
      "A canceled deploy's cancel reason by its code (bex-api DeployReason canceled_along_with, w4/591); params are the sentence's values",
  },
  "deploys.reason.canceled_along_with_newer": {
    message: "Zusammen mit einem neueren Deployment abgebrochen",
    description:
      "A canceled deploy's cancel reason by its code (bex-api DeployReason canceled_along_with_newer, w4/591)",
  },
  "deploys.reason.restart_service_gone": {
    message: "Der Service existiert nicht mehr",
    description:
      "A canceled deploy's cancel reason by its code (bex-api DeployReason restart_service_gone, w4/591)",
  },
  "deploys.reason.restart_wait_timed_out": {
    message:
      "Das Deployment, auf das dieser Neustart gewartet hat, wurde nicht innerhalb von {wait} beendet",
    description:
      "A canceled deploy's cancel reason by its code (bex-api DeployReason restart_wait_timed_out, w4/591); params are the sentence's values",
  },
  "deploys.reason.deploy_wait_timed_out": {
    message:
      "Das Deployment, auf das dieses wartete, wurde nicht innerhalb von {wait} abgeschlossen",
    description:
      "A canceled deploy's cancel reason by its code (bex-api DeployReason deploy_wait_timed_out, w4/652): a Rollback or another deploy that waited for the deploy in flight; params are the sentence's values",
  },
  "deploys.reason.probe_other_waiting": {
    message:
      "Der Container läuft, aber sein {kind}-Health-Check war noch nicht erfolgreich, daher wartet der Rollout: der konfigurierte Health-Check. Prüfe, ob der Pfad auf dem eigenen Port des Services einen 2xx- oder 3xx-Status zurückgibt.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_other_waiting, w5/m356): the stall of a health check that is neither a GET nor a TCP connect; params are the sentence's values",
  },
  "deploys.reason.probe_other_waiting_restarted": {
    message:
      "Der Container läuft, aber sein {kind}-Health-Check war noch nicht erfolgreich, daher wartet der Rollout: der konfigurierte Health-Check. Der Liveness-Check hat den Container bereits {restarts}-mal neu gestartet, der Check schlägt also fehl und ist nicht nur langsam. Prüfe, ob der Pfad auf dem eigenen Port des Services einen 2xx- oder 3xx-Status zurückgibt.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_other_waiting_restarted, w5/m356): the stall of a health check that is neither a GET nor a TCP connect; params are the sentence's values",
  },
  "deploys.reason.probe_other_failed": {
    message:
      "Der Container läuft, aber sein {kind}-Health-Check war innerhalb des Rollout-Zeitfensters nie erfolgreich, daher ist das Deployment fehlgeschlagen: der konfigurierte Health-Check. Prüfe, ob der Pfad auf dem eigenen Port des Services einen 2xx- oder 3xx-Status zurückgibt.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_other_failed, w5/m356): the stall of a health check that is neither a GET nor a TCP connect; params are the sentence's values",
  },
  "deploys.reason.probe_other_failed_restarted": {
    message:
      "Der Container läuft, aber sein {kind}-Health-Check war innerhalb des Rollout-Zeitfensters nie erfolgreich, daher ist das Deployment fehlgeschlagen: der konfigurierte Health-Check. Der Liveness-Check hat den Container bereits {restarts}-mal neu gestartet, der Check schlägt also fehl und ist nicht nur langsam. Prüfe, ob der Pfad auf dem eigenen Port des Services einen 2xx- oder 3xx-Status zurückgibt.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_other_failed_restarted, w5/m356): the stall of a health check that is neither a GET nor a TCP connect; params are the sentence's values",
  },
  "deploys.reason.probe_open_port_waiting": {
    message:
      "Der Container läuft, aber sein {kind}-Health-Check war noch nicht erfolgreich, daher wartet der Rollout: ein TCP-Connect auf einen beliebigen offenen Port der Instanz. Es ist kein Health-Check-Pfad gesetzt, daher ist der Check ein TCP-Connect, der nur fragt, ob der Prozess auf mindestens einem Port lauscht.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_open_port_waiting, w8/384): the stall of Render's default check, a TCP connect to any open port, which a first web image release with no Health Check Path runs; params are the sentence's values",
  },
  "deploys.reason.probe_open_port_waiting_restarted": {
    message:
      "Der Container läuft, aber sein {kind}-Health-Check war noch nicht erfolgreich, daher wartet der Rollout: ein TCP-Connect auf einen beliebigen offenen Port der Instanz. Der Liveness-Check hat den Container bereits {restarts}-mal neu gestartet, der Check schlägt also fehl und ist nicht nur langsam. Es ist kein Health-Check-Pfad gesetzt, daher ist der Check ein TCP-Connect, der nur fragt, ob der Prozess auf mindestens einem Port lauscht.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_open_port_waiting_restarted, w8/384): the stall of Render's default check, a TCP connect to any open port, which a first web image release with no Health Check Path runs; params are the sentence's values",
  },
  "deploys.reason.probe_open_port_failed": {
    message:
      "Der Container läuft, aber sein {kind}-Health-Check war innerhalb des Rollout-Zeitfensters nie erfolgreich, daher ist das Deployment fehlgeschlagen: ein TCP-Connect auf einen beliebigen offenen Port der Instanz. Es ist kein Health-Check-Pfad gesetzt, daher ist der Check ein TCP-Connect, der nur fragt, ob der Prozess auf mindestens einem Port lauscht.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_open_port_failed, w8/384): the stall of Render's default check, a TCP connect to any open port, which a first web image release with no Health Check Path runs; params are the sentence's values",
  },
  "deploys.reason.probe_open_port_failed_restarted": {
    message:
      "Der Container läuft, aber sein {kind}-Health-Check war innerhalb des Rollout-Zeitfensters nie erfolgreich, daher ist das Deployment fehlgeschlagen: ein TCP-Connect auf einen beliebigen offenen Port der Instanz. Der Liveness-Check hat den Container bereits {restarts}-mal neu gestartet, der Check schlägt also fehl und ist nicht nur langsam. Es ist kein Health-Check-Pfad gesetzt, daher ist der Check ein TCP-Connect, der nur fragt, ob der Prozess auf mindestens einem Port lauscht.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_open_port_failed_restarted, w8/384): the stall of Render's default check, a TCP connect to any open port, which a first web image release with no Health Check Path runs; params are the sentence's values",
  },
  "deploys.reason.hint_image_default_port": {
    message:
      " Auf Port {port} hat nichts eine TCP-Verbindung angenommen; das ist der Standard, weil das Image keine TCP-Ports deklariert. Der Server muss Host 0.0.0.0 auf dem Port in PORT ({port}) binden.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_image_default_port, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_image_declared_ports": {
    message:
      " Auf Port {port} hat nichts eine TCP-Verbindung angenommen; das ist der primäre Port, der aus den deklarierten TCP-Ports des Images ({ports}) gewählt wurde. Binde den Server an 0.0.0.0 auf einem dieser Ports oder setze den Port des Services auf den, auf dem er lauscht.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_image_declared_ports, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_web_image_declared_ports": {
    message:
      " Auf Port {port} hat nichts eine TCP-Verbindung angenommen; das ist der primäre Port, der aus den deklarierten TCP-Ports des Images ({ports}) gewählt wurde. Der Server muss Host 0.0.0.0 auf dem Port in PORT ({env}) binden oder auf einem der deklarierten Ports des Images.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_web_image_declared_ports, w8-routine/431): a web service with no port of its own is given PORT whatever its image declares; en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_env_port_only": {
    message:
      " Auf Port {port} hat nichts eine TCP-Verbindung angenommen; er wurde durch die Umgebungsvariable PORT des Services gesetzt, und das Image deklariert keinen anderen TCP-Port. Binde den Server an 0.0.0.0 auf Port {port} oder ändere den Port des Services auf den, auf dem er lauscht.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_env_port_only, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_env_port_closed": {
    message:
      " Auf Port {port} hat nichts eine TCP-Verbindung angenommen; er wurde durch die Umgebungsvariable PORT des Services gesetzt. Binde den Server an 0.0.0.0 auf Port {port}, oder ändere die Umgebungsvariable PORT auf den Port, auf dem er lauscht.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_env_port_closed, w8/416): a web service's PORT names the one port Render scans; en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_last_result": {
    message: " Letztes Ergebnis: {result}.",
    description:
      'What the failing health check last got back, which the operator appends to a health-check stall (bex-api DeployReason part hint_last_result, w6/m634); {result} is Render\'s English message ("HTTP health check failed with status code 503"), shown verbatim in every language as Render shows it; en starts with the space that joins it to the sentence before',
  },
  "deploys.reason.hint_configured_port_only": {
    message:
      " Auf Port {port} hat nichts eine TCP-Verbindung angenommen; er wurde durch den konfigurierten Port des Services gesetzt, und das Image deklariert keinen anderen TCP-Port. Binde den Server an 0.0.0.0 auf Port {port} oder ändere den Port des Services auf den, auf dem er lauscht.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_configured_port_only, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_env_port_declared": {
    message:
      " Auf Port {port} hat nichts eine TCP-Verbindung angenommen; er wurde durch die Umgebungsvariable PORT des Services gesetzt, und das Image deklariert TCP-Ports ({ports}). Ändere die Umgebungsvariable PORT auf den Port, auf dem er lauscht, oder entferne sie, um den Port des Images zu verwenden.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_env_port_declared, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_configured_port_declared": {
    message:
      " Auf Port {port} hat nichts eine TCP-Verbindung angenommen; er wurde durch den konfigurierten Port des Services gesetzt, und das Image deklariert TCP-Ports ({ports}). Ändere den Port des Services in den Einstellungen auf den, auf dem er lauscht, oder entferne ihn, um den Port des Images zu verwenden.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_configured_port_declared, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_background_worker": {
    message:
      " Wenn der Service auf keinem Port Traffic empfangen muss, erstelle stattdessen einen Background Worker.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_background_worker, w5/m356); en starts with the space that joins it to the sentence before",
  },
  "deploys.reason.hint_no_http_discovered": {
    message:
      " Beim Erkennen während des Starts hat kein Port auf HTTP geantwortet.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_no_http_discovered, w5/m356); en starts with the space that joins it to the sentence before",
  },
  "deploys.reason.hint_listening": {
    message: " Der Prozess lauscht auf Port {port}.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_listening, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_listening_adopted": {
    message:
      " Der Prozess lauscht auf Port {port}, den der Service jetzt verwendet.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_listening_adopted, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_listening_ports": {
    message:
      " Der Prozess lauscht auf den Ports {ports}, nicht auf Port {port}; setze den Port des Services (oder seine Variable PORT) auf den, der HTTP bedient.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_listening_ports, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_listening_primary": {
    message:
      " Der Prozess lauscht auf Port {port}, den der Service jetzt als primären Port verwendet.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_listening_primary, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_no_open_port": {
    message:
      " Auf der Instanz wurde kein offener Port erkannt: Der Server muss Host 0.0.0.0 auf dem Port in PORT ({port}) binden.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_no_open_port, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_no_open_port_before": {
    message:
      " Auf der Instanz wurde kein offener Port erkannt: Der Server muss Host 0.0.0.0 auf dem Port in PORT ({port}) binden; zuvor lauschte er auf Port {previous}.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_no_open_port_before, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_no_open_service_port": {
    message:
      " Auf der Instanz wurde kein offener Port erkannt: Der Server muss Host 0.0.0.0 auf dem Port des Services ({port}) binden.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_no_open_service_port, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_no_open_port_localhost": {
    message:
      " Auf 0.0.0.0 wurde kein offener Port erkannt, aber auf localhost sind Ports offen ({ports}): Der Server muss Host 0.0.0.0 auf dem Port in PORT ({port}) binden.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_no_open_port_localhost, w8/388); en starts with the space that joins it to the sentence before; params are the sentence's values: ports is the comma-separated list of ports the process listens on only at localhost",
  },
  "deploys.reason.hint_no_open_http_port": {
    message:
      " Auf 0.0.0.0 sind Ports offen ({ports}), aber keiner antwortet auf HTTP: Der Server muss HTTP auf dem Port in PORT ({port}) bereitstellen. Wenn der Service keinen öffentlichen HTTP-Traffic empfangen muss, erstelle stattdessen einen Private Service.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_no_open_http_port, w8/388); en starts with the space that joins it to the sentence before; params are the sentence's values: ports is the comma-separated list of open ports that answer no HTTP",
  },
  "deploys.reason.hint_reserved_port": {
    message:
      " Der Prozess stellt HTTP auf Port {reserved} bereit, der reserviert ist: Binde den Server stattdessen an 0.0.0.0 auf dem Port in PORT ({port}). Reserviert sind die Ports 18012, 18013 und 19099.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_reserved_port, w1/m659); en starts with the space that joins it to the sentence before; params are the sentence's values: reserved is the reserved port the process serves HTTP on, port the one in PORT",
  },
  "deploys.reason.hint_crash_port_bind": {
    message:
      " Falls der Absturz an der Port-Bindung liegt: Der Prozess muss auf $PORT ({port}) lauschen.",
    description:
      "A startup crash's port advice, by its code (bex-api DeployReason part hint_crash_port_bind, w8/386); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_early_exit_port": {
    message:
      " Der Server muss auf $PORT ({port}) lauschen, bis er SIGTERM erhält.",
    description:
      "A startup crash's port advice, by its code (bex-api DeployReason part hint_early_exit_port, w8/386); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.queued_build_limit": {
    message:
      "{noun} hat {active}/{limit} gleichzeitige Builds aktiv; Warten auf einen freien Platz",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_build_limit, w5/m356): a full concurrent-build cap; {noun} is the cap's scope, worded by deploys.reasonParam.noun.*",
  },
  "deploys.reason.queued_cluster_full": {
    message:
      "Die Build-Kapazität des Clusters ist ausgelastet; Warten auf einen freien Platz",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_cluster_full, w5/m356): what the build waited on",
  },
  "deploys.reason.queued_slot_taken": {
    message:
      "Ein gleichzeitiger Dispatch hat den letzten Build-Platz belegt; Warten auf einen freien Platz",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_slot_taken, w5/m356): what the build waited on",
  },
  "deploys.reason.queued_database": {
    message:
      "Warten, bis die verknüpfte Datenbank {database} verfügbar ist, bevor der Build startet",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_database, w5/m356): what the build waited on; params are the sentence's values",
  },
  "deploys.reason.queued_key_value": {
    message:
      "Warten, bis der verknüpfte Key Value {keyvalue} verfügbar ist, bevor der Build startet",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_key_value, w6/184): what the build waited on; params are the sentence's values",
  },
  "deploys.reason.queued_service": {
    message:
      "Warten, bis der verknüpfte Dienst {service} live ist, bevor der Build startet",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_service, w6/189): what the build waited on; params are the sentence's values",
  },
  "deploys.reason.queued_datastore": {
    message:
      "Warten auf die Verbindungsdetails eines verknüpften Datastores, bevor der Build startet",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_datastore, w5/m356): what the build waited on",
  },
  "deploys.reason.waiting_database": {
    message: "Warten, bis die verknüpfte Datenbank {database} verfügbar ist",
    description:
      "A queued deploy's wait reason by its code (bex-api DeployReason waiting_database, w6/184): waiting for a linked Postgres database to finish provisioning before starting the release; params are the sentence's values",
  },
  "deploys.reason.waiting_key_value": {
    message: "Warten, bis der verknüpfte Key Value {keyvalue} verfügbar ist",
    description:
      "A queued deploy's wait reason by its code (bex-api DeployReason waiting_key_value, w6/184): waiting for a linked Key Value store to finish provisioning before starting the release; params are the sentence's values",
  },
  "deploys.reason.waiting_service": {
    message: "Warten, bis der verknüpfte Dienst {service} live ist",
    description:
      "A queued deploy's wait reason by its code (bex-api DeployReason waiting_service, w6/189): waiting for a linked Blueprint service to finish its first deploy before starting the release; params are the sentence's values",
  },
  "deploys.reason.queued_build_credential": {
    message:
      "Warten, bis die Registry die Build-Zugangsdaten dieser App akzeptiert",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_build_credential, w5/m356): what the build waited on",
  },
  "deploys.reason.queued_pull_credential": {
    message:
      "Warten, bis die Registry die Pull-Zugangsdaten dieser App akzeptiert",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_pull_credential, w5/m356): what the build waited on",
  },
  "deploys.reason.queued_capacity": {
    message: "Warten auf Build-Kapazität: {detail}",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_capacity, w5/m356): waiting for build capacity; {detail} is the build plane's own wait, shown as-is",
  },
  "deploys.reason.queued_capacity_pod": {
    message:
      "Warten auf Build-Kapazität: Build-Job wurde abgesendet; Warten auf die Erstellung seines Build-Pods",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_capacity_pod, w5/m356): what the build waited on",
  },
  "deploys.reason.queued_capacity_no_node": {
    message: "Warten auf Build-Kapazität: Noch kein Build-Node hat dafür Platz",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_capacity_no_node, w5/m356): what the build waited on",
  },
  "deploys.reason.queued_capacity_short": {
    message:
      "Warten auf Build-Kapazität: Noch kein Build-Node hat dafür Platz (nicht genug freie {resources})",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_capacity_short, w5/m356): what the build waited on; params are the sentence's values",
  },
  "deploys.reasonParam.kind.startup": {
    message: "Startup",
    description:
      "A deploy reason's {kind} value startup (w4/591): which health check a stalled rollout is waiting on",
  },
  "deploys.reasonParam.kind.readiness": {
    message: "Readiness",
    description:
      "A deploy reason's {kind} value readiness (w4/591): which health check a stalled rollout is waiting on",
  },
  "deploys.reasonParam.noun.workspace": {
    message: "Workspace",
    description:
      "A deploy reason's {noun} value workspace (w5/m356): the scope of a full concurrent-build cap",
  },
  "deploys.reasonWait.duration": {
    message: "{units}",
    description:
      "A deferred restart's wait, restart_wait_timed_out's {wait} (w5/m356): {wait} is bex-api's Go duration (3h0m0s), which en keeps so the sentence reads as the API's; {units} is the duration in words (deploys.reasonWait.hours and the rest), which other languages read",
  },
  "deploys.reasonWait.hours": {
    message: "{hours} Std.",
    description: "A deferred restart's wait in words (w5/m356): its hours",
  },
  "deploys.reasonWait.minutes": {
    message: "{minutes} Min.",
    description: "A deferred restart's wait in words (w5/m356): its minutes",
  },
  "deploys.reasonWait.seconds": {
    message: "{seconds} Sek.",
    description: "A deferred restart's wait in words (w5/m356): its seconds",
  },
  "deploys.factBuild": {
    message: "Build-Ausführung",
    description:
      "Deploy page: label of the fact naming the Build Source build ID (bld-…) this deploy ran",
  },
  "deploys.factBuildSource": {
    message: "Build-Quelle",
    description:
      "Deploy page: label of the fact naming the linked Build Source (name and bds-… ID)",
  },
  "deploys.buildIdLabel": {
    message: "Build-ID",
    description: "Deploy page: accessible field name for copying the Build ID",
  },
  "deploys.buildIdCopied": {
    message: "Build-ID kopiert",
    description: "Deploy page: toast shown after copying the Build ID",
  },
  "deploys.buildIdCopyFailed": {
    message: "Build-ID konnte nicht kopiert werden",
    description: "Deploy page: toast shown when copying the Build ID fails",
  },
  "deploys.buildSourceIdLabel": {
    message: "Build-Quellen-ID",
    description:
      "Deploy page: accessible field name for copying the Build Source ID",
  },
  "deploys.buildSourceIdCopied": {
    message: "Build-Quellen-ID kopiert",
    description: "Deploy page: toast shown after copying the Build Source ID",
  },
  "deploys.buildSourceIdCopyFailed": {
    message: "Build-Quellen-ID konnte nicht kopiert werden",
    description:
      "Deploy page: toast shown when copying the Build Source ID fails",
  },
  "deploys.noticesTitle": {
    message: "Hinweise",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): the section heading over the list, shown in small capitals",
  },
  "deploys.noticeTroubleshoot": {
    message:
      "In unserer {link} findest du gängige Wege, Probleme mit deinem Deploy zu beheben.",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): the line under a failed deploy's reason; {link} is the noticeTroubleshootLink link to bex's troubleshooting docs",
  },
  "deploys.noticeTroubleshootLink": {
    message: "Dokumentation",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): the link text inside noticeTroubleshoot",
  },
  "deploys.noticeRebuildSource": {
    message:
      "Der Build dieses Deployments stammt aus der Build-Quelle {source}.",
    description:
      "Deploy page Notices (w3/177, Render's Rebuild and deploy): first line of the entry on a failed, latest deploy whose failed build came from the Build Source the service still builds from; {source} is the Build Source's name, linking its page",
  },
  "deploys.noticeRebuildBody": {
    message:
      "Baue den neuesten Commit neu und deploye ihn auf diesen Dienst und die anderen verknüpften Dienste.",
    description:
      "Deploy page Notices (w3/177, Render's Rebuild and deploy): second line of the entry, what its Rebuild and deploy button does",
  },
  "deploys.noticeBuildCacheCleared": {
    message: "Build-Cache geleert",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): the deploy was opened with Clear build cache & deploy",
  },
  "deploys.noticeFreePlan": {
    message: "Auf einen kostenlosen Compute-Plan umgestellt",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): a settings deploy that moved the service from a paid plan to the free one",
  },
  "deploys.noticeMaintenance": {
    message:
      "bex führt regelmäßig Wartungen ohne Ausfallzeit durch, um die Zuverlässigkeit der Plattform zu sichern.",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): a deploy the platform itself started (trigger deployed_by_render)",
  },
  "deploys.noticeRolledBackTo": {
    message: "Rollback auf {deploy}",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): a rollback deploy; {deploy} is the target deploy's id, a link",
  },
  "deploys.noticeBuildGone": {
    message:
      "Ein Rollback ist nicht möglich, weil dieser Build nicht mehr existiert.",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): a past deploy whose build is no longer stored",
  },
  "deploys.noticeSyncedFrom": {
    message: "Synchronisiert aus {blueprint}",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): a deploy a Blueprint sync opened; {blueprint} is the Blueprint's id, a link",
  },
  "deploys.noticeCanceledByYou": {
    message: "Von dir abgebrochen",
    description:
      "Deploy page Notices (w1/m762, Render's CancelReasonText): a deploy the viewer canceled",
  },
  "deploys.noticeCanceledByYouViaApi": {
    message: "Von dir über die API abgebrochen",
    description:
      "Deploy page Notices (w1/m762, Render's CancelReasonText): a deploy the viewer canceled with an API key",
  },
  "deploys.noticeCanceledBy": {
    message: "Abgebrochen von {user}",
    description:
      "Deploy page Notices (w1/m762, Render's CancelReasonText): a deploy another person canceled; {user} is their avatar and email",
  },
  "deploys.noticeCanceledByViaApi": {
    message: "Abgebrochen von {user} über die API",
    description:
      "Deploy page Notices (w1/m762, Render's CancelReasonText): a deploy another person canceled with an API key; {user} is their avatar and email",
  },
  "deploys.noticeInProgress": {
    message: "{deploy} läuft gerade",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): a queued deploy; {deploy} is the noticeAnotherDeploy link to the deploy in progress",
  },
  "deploys.noticeAnotherDeploy": {
    message: "Ein anderes Deployment",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): the link text inside noticeInProgress",
  },
  "deploys.noticeCancelPolicy": {
    message:
      "Damit laufende Deployments nicht abgebrochen werden, wenn neue ausgelöst werden, passe deine {policy} an.",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): under a deploy a newer one canceled, when the workspace's Overlapping Deploy Policy is Override; {policy} is the noticePolicyLink link to Workspace Settings",
  },
  "deploys.noticeQueuePolicy": {
    message:
      "Damit Deployments nicht in die Warteschlange kommen, passe deine {policy} an.",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): under a queued deploy, when the workspace's Overlapping Deploy Policy is Wait; {policy} is the noticePolicyLink link to Workspace Settings",
  },
  "deploys.noticePolicyLink": {
    message: "Richtlinie für überlappende Deployments",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): the link text inside noticeCancelPolicy and noticeQueuePolicy, the workspace's Overlapping Deploy Policy",
  },
  "deploys.noticeHealthWaiting": {
    message:
      "Warte darauf, dass der interne {link} einen erfolgreichen Statuscode zurückgibt",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): a deploy rolling out on a service with a Health Check Path; {link} is the noticeHealthLink link to the health check docs",
  },
  "deploys.noticeHealthWaitingAt": {
    message:
      "Warte darauf, dass der interne {link} einen erfolgreichen Statuscode zurückgibt, unter: {address}",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): noticeHealthWaiting with the address checked; {address} is host:port/path in code type",
  },
  "deploys.noticeHealthTimedOut": {
    message:
      "Zeitüberschreitung beim Warten darauf, dass der interne {link} einen erfolgreichen Statuscode zurückgibt",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): a failed deploy that ran out of its rollout window, on a service with a Health Check Path; {link} as in noticeHealthWaiting",
  },
  "deploys.noticeHealthTimedOutAt": {
    message:
      "Zeitüberschreitung beim Warten darauf, dass der interne {link} einen erfolgreichen Statuscode zurückgibt, unter: {address}",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): noticeHealthTimedOut with the address checked; {address} is host:port/path in code type",
  },
  "deploys.noticeHealthLink": {
    message: "Health Check",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): the link text inside the health check notices",
  },
  "deploys.reservedPortWarning": {
    message:
      "Dein Service lauscht anscheinend auf Port {port}, einem reservierten Port für {link} Bitte konfiguriere deinen Service so, dass er auf einem Port lauscht, der nicht zu unseren reservierten Ports gehört: {ports}.",
    description:
      "Deploy page banner (w1/m659, Render's free-plan warning): the instance serves HTTP on a reserved port; {port} is that port, {link} the reservedPortWarningLink link to bex's pricing, {ports} the reserved ports",
  },
  "deploys.reservedPortWarningLink": {
    message: "kostenlose Compute-Pläne.",
    description: "The link text inside reservedPortWarning (w1/m659)",
  },
  "deploys.rollbackTitle": {
    message: "Rollback bestätigen",
    description:
      "Rollback page (w1/m646): the block's title, Render's \"Confirm Rollback\"",
  },
  "deploys.rollbackLead": {
    message:
      "Ein Rollback macht bestimmte Konfigurationsänderungen rückgängig.",
    description:
      "Rollback page: the block's lead sentence, before the Learn more link",
  },
  "deploys.rollbackLearnMore": {
    message: "Mehr erfahren.",
    description:
      "Rollback page: link to the rollbacks documentation after the lead sentence",
  },
  "deploys.rollbackLoading": {
    message: "Konfigurationsänderungen werden geladen",
    description:
      "Rollback page: accessible name of the spinner while the comparison loads",
  },
  "deploys.rollbackUnavailable": {
    message:
      "Die Konfiguration des aktuellen Live-Deployments konnte nicht geladen werden. Ein Rollback auf dieses Deployment könnte unerwartete Konfigurationsänderungen verursachen.",
    description:
      "Rollback page: Render's sentence when the comparison failed or either deploy's configuration is not recorded",
  },
  "deploys.rollbackNoChanges": {
    message: "Keine Konfigurationsänderungen seit diesem Deployment.",
    description:
      "Rollback page: nothing differs between the live deploy and this one",
  },
  "deploys.rollbackRowStartCommand": {
    message: "Startbefehl",
    description: "Rollback page: row label for a changed start command",
  },
  "deploys.rollbackRowPreDeployCommand": {
    message: "Pre-Deploy-Befehl",
    description: "Rollback page: row label for a changed pre-deploy command",
  },
  "deploys.rollbackRowDockerCommand": {
    message: "Docker-Befehl",
    description: "Rollback page: row label for a changed Docker command",
  },
  "deploys.rollbackRowHealthCheckPath": {
    message: "Health-Check-Pfad",
    description: "Rollback page: row label for a changed health check path",
  },
  "deploys.rollbackRowInstances": {
    message: "Instanzen",
    description: "Rollback page: row label for a changed instance count",
  },
  "deploys.rollbackRowEnvVars": {
    message: "Umgebungsvariablen",
    description:
      "Rollback page: row label for the changed environment variables",
  },
  "deploys.rollbackRowEnvGroup": {
    message: "Umgebungsgruppe",
    description: "Rollback page: row label for environment group changes",
  },
  "deploys.rollbackRowSecretFiles": {
    message: "Secret-Dateien",
    description: "Rollback page: row label for changed secret files",
  },
  "deploys.rollbackRowPlan": {
    message: "Tarif",
    description: "Rollback page: row label for the plan warning",
  },
  "deploys.rollbackNone": {
    message: "keiner",
    description:
      "Rollback page: a command or path that is not set, on either side of a change",
  },
  "deploys.rollbackChange": {
    message: "Konfigurationsänderung",
    description: "Rollback page: accessible name of one before/after change",
  },
  "deploys.rollbackRemoved": {
    message: "Entfernt",
    description:
      "Rollback page: accessible name of a change's minus line (the live value)",
  },
  "deploys.rollbackAdded": {
    message: "Hinzugefügt",
    description:
      "Rollback page: accessible name of a change's plus line (the value after the rollback)",
  },
  "deploys.rollbackEnvKey": {
    message: "Schlüssel",
    description:
      "Rollback page: environment variable table's key column header",
  },
  "deploys.rollbackEnvValue": {
    message: "Wert",
    description:
      "Rollback page: environment variable table's value column header; every value is masked",
  },
  "deploys.rollbackSecretFileAdded": {
    message:
      "Die Secret-Datei {name} wurde nach diesem Deployment hinzugefügt. Das Rollback ignoriert sie.",
    description:
      "Rollback page: a secret file that did not exist at this deploy; {name} is the file name",
  },
  "deploys.rollbackSecretFileDeleted": {
    message:
      "Die Secret-Datei {name} wurde nach diesem Deployment gelöscht. Das Rollback stellt die Datei wieder her.",
    description:
      "Rollback page: a secret file deleted since this deploy; {name} is the file name",
  },
  "deploys.rollbackSecretFileChanged": {
    message:
      "Die Secret-Datei {name} wurde nach diesem Deployment geändert. Das Rollback stellt den ursprünglichen Inhalt wieder her.",
    description:
      "Rollback page: a secret file whose contents changed since this deploy; {name} is the file name",
  },
  "deploys.rollbackGroupUnlink": {
    message:
      "Das Rollback trennt die Umgebungsgruppe {name}, die nach diesem Deployment mit dem Service verknüpft wurde.",
    description:
      "Rollback page: an environment group linked since this deploy; {name} is the group name",
  },
  "deploys.rollbackGroupLink": {
    message:
      "Das Rollback verknüpft die Umgebungsgruppe {name} wieder, die nach diesem Deployment vom Service getrennt wurde.",
    description:
      "Rollback page: an environment group unlinked since this deploy; {name} is the group name",
  },
  "deploys.rollbackGroupDeleted_one": {
    message:
      "Dieses Deployment war mit {n} Umgebungsgruppe verknüpft, die inzwischen gelöscht wurde. Sie kann nicht wiederhergestellt werden.",
    description:
      "Rollback page: one group this deploy linked was deleted; {n} is the count",
  },
  "deploys.rollbackGroupDeleted_other": {
    message:
      "Dieses Deployment war mit {n} Umgebungsgruppen verknüpft, die inzwischen gelöscht wurden. Sie können nicht wiederhergestellt werden.",
    description:
      "Rollback page: several groups this deploy linked were deleted; {n} is the count",
  },
  "deploys.rollbackGroupCurrentValues": {
    message:
      "Das Rollback verwendet die aktuellen Schlüssel und Werte der Umgebungsgruppen, die mit diesem Deployment verknüpft sind.",
    description:
      "Rollback page: shown whenever this deploy linked any environment group",
  },
  "deploys.rollbackStaticGroupNotUse": {
    message:
      "Das Rollback verwendet die Umgebungsgruppe {name} nicht, die nach diesem Build zur Site hinzugefügt wurde.",
    description:
      "Rollback page, static site: an environment group linked since this build, which the rollback's files never used; {name} is the group name",
  },
  "deploys.rollbackStaticGroupUse": {
    message:
      "Das Rollback verwendet die Umgebungsgruppe {name}, die nach diesem Build von der Site getrennt wurde.",
    description:
      "Rollback page, static site: an environment group unlinked since this build, whose values the rollback's files hold; {name} is the group name",
  },
  "deploys.rollbackStaticGroupDeleted_one": {
    message:
      "Dieser Build hat {n} Umgebungsgruppe verwendet, die inzwischen gelöscht wurde. Das Rollback verwendet ihre ursprünglichen Werte.",
    description:
      "Rollback page, static site: one group this build used was deleted; {n} is the count",
  },
  "deploys.rollbackStaticGroupDeleted_other": {
    message:
      "Dieser Build hat {n} Umgebungsgruppen verwendet, die inzwischen gelöscht wurden. Das Rollback verwendet ihre ursprünglichen Werte.",
    description:
      "Rollback page, static site: several groups this build used were deleted; {n} is the count",
  },
  "deploys.rollbackStaticGroupOriginalValues": {
    message:
      "Das Rollback verwendet die ursprünglichen Werte der Umgebungsgruppen, die dieser Build verwendet hat.",
    description:
      "Rollback page, static site: shown whenever this build used any environment group",
  },
  "deploys.rollbackPlanWarning": {
    message:
      "Dein aktueller Tarif bietet weniger CPU und Arbeitsspeicher als der Tarif, mit dem dieses Deployment ursprünglich lief. Möglicherweise musst du zu einem anderen Tarif wechseln, damit das Rollback gelingt.",
    description:
      "Rollback page: the saved plan is smaller than the one this deploy ran on",
  },
  "deploys.rollbackStaticNotice": {
    message: "Änderungen an {what} werden nicht zurückgesetzt.",
    description:
      "Rollback page, static site: {what} is deploys.rollbackStaticNoticeWhat, in bold",
  },
  "deploys.rollbackStaticNoticeWhat": {
    message: "Redirects, Rewrites und Headern",
    description: "Rollback page, static site: what a rollback keeps current",
  },
  "deploys.rollbackAutoDeployTitle": {
    message: "Auto-Deploy",
    description:
      "Rollback page: title of the warning that the rollback turns auto-deploy off",
  },
  "deploys.rollbackAutoDeployBody": {
    message:
      "Es wird für diesen Service deaktiviert, um versehentliche Deployments zu verhindern.",
    description:
      "Rollback page: the auto-deploy warning's text, after its title",
  },
  "deploys.rollbackConfirm": {
    message: "Rollback auf dieses Deployment",
    description: "Rollback page: the button that starts the rollback",
  },
  "deploys.rollbackCancel": {
    message: "Abbrechen",
    description:
      "Rollback page: the button that goes back to the deploy without rolling back",
  },
  "deploys.rollbackErrorTitle": {
    message: "Fehler:",
    description: "Rollback page: label before the reason a rollback failed",
  },
};

export default deDeploys;

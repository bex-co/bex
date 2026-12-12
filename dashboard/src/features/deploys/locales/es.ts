import type { TranslationEntry } from "@/i18n";

const esDeploys: Record<string, TranslationEntry> = {
  "deploys.statusCreated": {
    message: "Iniciado",
    description: "Deploy status: created",
  },
  "deploys.statusQueued": {
    message: "En cola",
    description: "Deploy status: queued",
  },
  "deploys.statusBuildInProgress": {
    message: "Compilando",
    description: "Deploy status: build_in_progress",
  },
  "deploys.statusBuildFailed": {
    message: "Build fallido",
    description: "Deploy status: build_failed",
  },
  "deploys.statusPreDeployInProgress": {
    message: "Pre-despliegue",
    description: "Deploy status: pre_deploy_in_progress",
  },
  "deploys.statusPreDeployFailed": {
    message: "Pre-despliegue fallido",
    description: "Deploy status: pre_deploy_failed",
  },
  "deploys.statusUpdateInProgress": {
    message: "En curso",
    description: "Deploy status: update_in_progress",
  },
  "deploys.statusUpdateFailed": {
    message: "Fallido",
    description: "Deploy status: update_failed",
  },
  "deploys.statusLive": {
    message: "Activo",
    description: "Deploy status: live",
  },
  "deploys.statusCanceled": {
    message: "Cancelado",
    description: "Deploy status: canceled",
  },
  "deploys.statusDeactivated": {
    message: "Despliegue exitoso",
    description: "Deploy status: deactivated",
  },
  "deploys.statusDeployFailed": {
    message: "Despliegue fallido",
    description:
      "Deploy status in Render's words (w4/m994): any failed step, shown on the deploy page and Deploys rows; the status filter keeps one label per state",
  },
  "deploys.listCanceledWhenStarted": {
    message: "Cancelado cuando se inició {deploy}",
    description:
      "Deploys row (w4/m994, Render's CancelReasonText): a deploy canceled when a newer one started; {deploy} is a link to that deploy",
  },
  "deploys.listCanceledWhenNewerStarted": {
    message: "Cancelado cuando se inició un despliegue más reciente",
    description:
      "Deploys row (w4/m994, Render's CancelReasonText): a deploy canceled when a newer one started, which the cancel reason does not name",
  },
  "deploys.statusUnknown": {
    message: "Desconocido",
    description: "Deploy status: unrecognized backend value",
  },
  "deploys.imageDigestCopy": {
    message: "Copiar digest de la imagen",
    description:
      "Deploy header: accessible label of the button copying the image digest the deploy ran",
  },
  "deploys.imageDigestCopied": {
    message: "Digest de la imagen copiado",
    description: "Deploy header: toast after copying the image digest",
  },
  "deploys.imageDigestCopyError": {
    message: "No se pudo copiar al portapapeles",
    description: "Deploy header: toast when copying the image digest fails",
  },
  "deploys.duration": {
    message: "Duración",
    description: "Deploy header: elapsed build/deploy time label",
  },
  "deploys.factStatus": {
    message: "Estado",
    description:
      "Deploy page: label of the deploy's Status fact (Render's STATUS)",
  },
  "deploys.factDeployed": {
    message: "Desplegado",
    description:
      "Deploy page: label of the fact giving when the deploy was created (Render's DEPLOYED)",
  },
  "deploys.factSource": {
    message: "Fuente",
    description:
      "Deploy page: label of the fact naming the commit or image the deploy ran (Render's SOURCE)",
  },
  "deploys.factScaling": {
    message: "Escalado",
    description:
      "Deploy page (w1/m661, Render's DeployDetailsHeader): label of the fact counting the service's instances that run this deploy",
  },
  "deploys.scalingInstances_one": {
    message: "{deployed} de {total} instancia",
    description:
      "Deploy page (w1/m661): the Scaling fact's value; {deployed} is how many of the service's instances run this deploy and {total} how many it needs, both shown as numbers (one)",
  },
  "deploys.scalingInstances_many": {
    message: "{deployed} de {total} de instancias",
    description:
      "Deploy page (w1/m661): the Scaling fact's value; {deployed} is how many of the service's instances run this deploy and {total} how many it needs, both shown as numbers (many)",
  },
  "deploys.scalingInstances_other": {
    message: "{deployed} de {total} instancias",
    description:
      "Deploy page (w1/m661): the Scaling fact's value; {deployed} is how many of the service's instances run this deploy and {total} how many it needs, both shown as numbers (other)",
  },
  "deploys.factPreDeploy": {
    message: "Previo al despliegue",
    description:
      "Deploy page: label of the fact giving the outcome of the deploy's pre-deploy command",
  },
  "deploys.factImage": {
    message: "Imagen",
    description:
      "Deploy page: label of the fact giving the image the deploy ran",
  },
  "deploys.preDeployRunning": {
    message: "En ejecución",
    description:
      "Deploy page: Pre-deploy fact value while the pre-deploy command runs",
  },
  "deploys.preDeploySucceeded": {
    message: "Completado",
    description:
      "Deploy page: Pre-deploy fact value once the pre-deploy command succeeded",
  },
  "deploys.preDeployFailed": {
    message: "Falló",
    description:
      "Deploy page: Pre-deploy fact value when the pre-deploy command failed",
  },
  "deploys.preDeployCanceled": {
    message: "Cancelado",
    description:
      "Deploy page: Pre-deploy fact value when the pre-deploy command was canceled",
  },
  "deploys.idLabel": {
    message: "ID del despliegue",
    description:
      "Deploy page: the deploy's id, named in its copy button's accessible name",
  },
  "deploys.idCopied": {
    message: "ID del despliegue copiado",
    description: "Deploy page: toast after copying the deploy's id",
  },
  "deploys.idCopyFailed": {
    message: "No se pudo copiar el ID del despliegue",
    description: "Deploy page: toast when copying the deploy's id fails",
  },
  "deploys.loadErrorTitle": {
    message: "No se pudo cargar este despliegue",
    description:
      "Deploy page: title of the state shown when the deploy itself could not be read",
  },
  "deploys.loadErrorBody": {
    message:
      "No se pudo leer este despliegue en este momento. El despliegue en sí no se ve afectado.",
    description:
      "Deploy page: body of the state shown when the deploy itself could not be read; says the deploy is unaffected",
  },
  "deploys.durationValue": {
    message: "Duración {duration}",
    description: "Deploy row: elapsed build/deploy time",
  },
  "deploys.durationInProgress": {
    message: "Duración en curso",
    description: "Deploy row: elapsed time is still running",
  },
  "deploys.durationActive": {
    message: "En curso",
    description:
      "Deploys tab Duration column: bare running-elapsed marker (the column header supplies the label)",
  },
  "deploys.deployedAt": {
    message: "Desplegado {timestamp}",
    description:
      'Deploy row: how long ago a live/deactivated deploy went live — {timestamp} is elapsed text like "2 hours ago" (its finish time; createdAt fallback)',
  },
  "deploys.createdAt": {
    message: "Creado {timestamp}",
    description:
      'Deploy row: how long ago a deploy that hasn\'t finished (created/queued/in-progress) was created — {timestamp} is elapsed text like "2 minutes ago"',
  },
  "deploys.canceledAt": {
    message: "Cancelado {timestamp}",
    description:
      'Deploy row: how long ago a canceled deploy was canceled — {timestamp} is elapsed text like "3 days ago" (its finish time; createdAt fallback)',
  },
  "deploys.failedAt": {
    message: "Falló {timestamp}",
    description:
      'Deploy row: how long ago a build/pre-deploy/update failure landed — {timestamp} is elapsed text like "3 days ago" (its finish time; createdAt fallback)',
  },
  "deploys.listTriggeredBy": {
    message: "por {user}",
    description:
      "Deploys list row: after the row's time, the email of the person who triggered the deploy, with their avatar (Render's \"by <user>\", w1/220)",
  },
  "deploys.listTriggeredByYou": {
    message: "por ti",
    description:
      "Deploys list row: after the row's time, when the viewer triggered the deploy (Render's \"by you\", w1/220)",
  },
  "deploys.notYet": {
    message: "—",
    description:
      "Deploy header: placeholder for a timestamp that hasn't happened yet",
  },
  "deploys.triggerCreate": {
    message: "Primer despliegue",
    description: "Deploy header: trigger=create label",
  },
  "deploys.triggerApi": {
    message: "Despliegue por API",
    description: "Deploy header: trigger=api label (an API-key deploy, w4/413)",
  },
  "deploys.triggerManual": {
    message: "Despliegue manual",
    description:
      "Deploy header: trigger=manual label (a dashboard click, w4/413)",
  },
  "deploys.triggerRollback": {
    message: "Reversión a {deployId}",
    description:
      "Deploy header: trigger label for a rollback deploy, naming the restored deploy (id must stay literal — never wrap in CSS capitalize)",
  },
  "deploys.triggerManualBy": {
    message: "Desplegado manualmente desde el panel",
    description:
      "Deploy page Trigger fact (w1/m756, Render's DeployDetailsHeader): what another person did on a dashboard Manual Deploy, the tooltip beside their avatar and email",
  },
  "deploys.triggerManualByYou": {
    message: "Desplegado manualmente por ti desde el panel",
    description:
      "Deploy page Trigger fact (w1/m756): the viewer's own dashboard Manual Deploy",
  },
  "deploys.triggerApiBy": {
    message: "Desplegado mediante la API",
    description:
      "Deploy page Trigger fact (w1/m756): what another person did through the API, the tooltip beside their avatar and email",
  },
  "deploys.triggerApiByYou": {
    message: "Desplegado por ti mediante la API",
    description:
      "Deploy page Trigger fact (w1/m756): the viewer's own deploy through the API",
  },
  "deploys.triggerRollbackBy": {
    message: "Revertido desde el panel",
    description:
      "Deploy page Trigger fact (w1/m756): another person's rollback, the tooltip beside their avatar and email",
  },
  "deploys.triggerRollbackByYou": {
    message: "Revertido por ti desde el panel",
    description:
      "Deploy page Trigger fact (w1/m756): the viewer's own rollback",
  },
  "deploys.triggerApiViaClientBy": {
    message: "Desplegado mediante {client}",
    description:
      "Deploy page Trigger fact (w1/m805): what another person did with an API key or token, naming the client that sent it, the tooltip beside their avatar and email ({client} is the client's User-Agent as sent: keep it literal, never translate or capitalize it)",
  },
  "deploys.triggerApiViaClientByYou": {
    message: "Desplegado por ti mediante {client}",
    description:
      "Deploy page Trigger fact (w1/m805): the viewer's own deploy with an API key or token, naming the client ({client} stays literal)",
  },
  "deploys.triggerRollbackApiBy": {
    message: "Revertido mediante la API",
    description:
      "Deploy page Trigger fact (w1/m805): another person's rollback through the API with no client recorded, the tooltip beside their avatar and email",
  },
  "deploys.triggerRollbackApiByYou": {
    message: "Revertido por ti mediante la API",
    description:
      "Deploy page Trigger fact (w1/m805): the viewer's own rollback through the API with no client recorded",
  },
  "deploys.triggerRollbackViaClientBy": {
    message: "Revertido mediante {client}",
    description:
      "Deploy page Trigger fact (w1/m805): another person's rollback through the API, naming the client that sent it ({client} stays literal)",
  },
  "deploys.triggerRollbackViaClientByYou": {
    message: "Revertido por ti mediante {client}",
    description:
      "Deploy page Trigger fact (w1/m805): the viewer's own rollback through the API, naming the client ({client} stays literal)",
  },
  "deploys.triggerConfigChangeBy": {
    message: "Entorno actualizado",
    description:
      "Deploy page Trigger fact (w1/m756): another person's environment change that deployed, the tooltip beside their avatar and email",
  },
  "deploys.triggerConfigChangeByYou": {
    message: "Entorno actualizado por ti",
    description:
      "Deploy page Trigger fact (w1/m756): the viewer's own environment change that deployed",
  },
  "deploys.triggerDeployHook": {
    message: "Deploy Hook",
    description: "Deploy row: trigger=deploy_hook label (secret-URL trigger)",
  },
  "deploys.triggerBlueprint": {
    message: "Sincronización de Blueprint",
    description: "Deploy row: trigger=blueprint label (Blueprint sync deploy)",
  },
  "deploys.triggerNewCommit": {
    message: "Nuevo commit",
    description: "Deploy row: trigger=new_commit label (git push redeploy)",
  },
  "deploys.triggerConfigChange": {
    message: "Cambio de configuración",
    description:
      "Deploy row: trigger=config_change label (an env var, secret file, or env-group edit that deployed)",
  },
  "deploys.triggerSettingsChange": {
    message: "Cambio de configuración",
    description:
      "Deploy row: trigger=settings_change label (a Settings save that deployed, or a plan change; w8/m135)",
  },
  "deploys.triggerRestart": {
    message: "Reinicio",
    description:
      "Deploy row: trigger=restart label (a Restart roll of the live release, w4/379)",
  },
  "deploys.triggerServiceResumed": {
    message: "Servicio reanudado",
    description:
      "Deploy row: trigger=service_resumed label (the deploy a Resume opened on the release the service was serving, Render's service_resumed, w3/m643)",
  },
  "deploys.triggerDeployedByRender": {
    message: "Reconstrucción de la plataforma",
    description:
      "Deploy row: trigger=deployed_by_render label (the platform rebuilt the live commit, e.g. to ship a runtime security patch)",
  },
  "deploys.logTypeFilter": {
    message: "Tipo de log",
    description:
      "Deploy log viewer: aria-label of the log-type filter dropdown (Render's All/Application/Build selector)",
  },
  "deploys.logTypeAll": {
    message: "Todos los logs",
    description: "Deploy log viewer type filter: show every log type",
  },
  "deploys.logTypeApp": {
    message: "Logs de la aplicación",
    description:
      "Deploy log viewer type filter: app + pre-deploy lines, matching Render's Application bucket",
  },
  "deploys.logTypeBuild": {
    message: "Logs de build",
    description: "Deploy log viewer type filter: build lines only",
  },
  "deploys.buildLogsStoreUnavailable": {
    message: "Los logs de build históricos no están disponibles",
    description:
      "Deploy detail page: title shown when the durable log store isn't wired",
  },
  "deploys.buildLogsStoreUnavailableBody": {
    message:
      "Este panel no está conectado a un almacenamiento de logs duradero. Aun así, pueden aparecer los logs de la aplicación de este despliegue.",
    description:
      "Deploy detail page: accurate explanation of a storeless build-log response",
  },
  "deploys.detailRefreshError": {
    message:
      "No se pudo actualizar este despliegue. Se muestran los últimos detalles cargados.",
    description:
      "Deploy detail page: a background refresh of an already loaded deploy failed; the page keeps the last good details and offers a retry",
  },
  "deploys.logPartiallyLoaded": {
    message:
      "Solo se ha cargado una parte de este intervalo de tiempo. Carga los más antiguos para buscar en líneas anteriores.",
    description:
      "Deploy log viewer banner while older history remains unloaded. The panel's search and type/instance filters run over loaded lines only, so it must not claim a number of matches",
  },
  "deploys.logStepEndMissing": {
    message:
      "Este despliegue se canceló antes de que terminara su paso de pre-despliegue y no se registró la hora de finalización del paso, por lo que su salida posterior puede quedar fuera de esta ventana. Elige un intervalo más amplio en Opciones de log para verla.",
    description:
      "Deploy log viewer: a canceled deploy's continued pre-deploy step has no recorded end, so the deploy window may omit its later output",
  },
  "deploys.logStepEndUnavailable": {
    message:
      "No se pudo comprobar cuándo terminó el paso de pre-despliegue de este despliegue, por lo que la salida posterior del paso puede quedar fuera de esta ventana. Inténtalo de nuevo o elige un intervalo más amplio en Opciones de log.",
    description:
      "Deploy log viewer: reading a canceled deploy's continued pre-deploy step end failed; offers a retry",
  },
  "deploys.timelineTitle": {
    message: "Cronología de estados",
    description: "Deploy detail page: status-timeline card title",
  },
  "deploys.timelineCreated": {
    message: "Despliegue creado",
    description: "Deploy timeline: deploy row was created",
  },
  "deploys.timelineStarted": {
    message: "Despliegue iniciado",
    description: "Deploy timeline: backend-provided startedAt timestamp",
  },
  "deploys.timelineInProgress": {
    message: "Despliegue en curso",
    description: "Deploy timeline: current non-terminal deploy status",
  },
  "deploys.timelineLive": {
    message: "Despliegue activo",
    description: "Deploy timeline: successful terminal state",
  },
  "deploys.timelineFailed": {
    message: "Despliegue fallido",
    description: "Deploy timeline: failed terminal state",
  },
  "deploys.timelineCanceled": {
    message: "Despliegue cancelado",
    description: "Deploy timeline: canceled terminal state",
  },
  "deploys.timelineDeactivated": {
    message: "Despliegue exitoso",
    description: "Deploy timeline: deactivated terminal state",
  },
  "deploys.timelineEventsUnavailable": {
    message:
      "Los eventos del servicio no están disponibles; solo se muestran las marcas de tiempo del despliegue.",
    description:
      "Deploy timeline: graceful fallback when service-events query fails",
  },
  "deploys.autoDeployOffTitle": {
    message: "El despliegue automático está desactivado",
    description:
      "Deploys page banner title when the service's auto-deploy is off (Render, w3/064)",
  },
  "deploys.autoDeployOffBody": {
    message:
      "Los push a {branch} no despliegan este servicio. Despliégalo manualmente o vuelve a activar el despliegue automático.",
    description: "Deploys page banner body; {branch} is the tracked git branch",
  },
  "deploys.autoDeployOffBodyNoBranch": {
    message:
      "Los push no despliegan este servicio. Despliégalo manualmente o vuelve a activar el despliegue automático.",
    description: "Deploys page banner body when the branch is unknown",
  },
  "deploys.autoDeployOffSettings": {
    message: "Configuración de despliegue automático",
    description: "Deploys page banner link to the service Settings page",
  },
  "deploys.deploysManualTitle": {
    message: "Los despliegues son manuales",
    description:
      "Deploys page banner title for a repo whose pushes can't reach bex (pushDeliveryMethod unavailable)",
  },
  "deploys.deploysManualBody": {
    message:
      "bex no recibe los push de este repositorio, por lo que no despliegan este servicio. Despliégalo manualmente o con el Deploy Hook, o conecta el repositorio mediante la app de GitHub.",
    description:
      "Deploys page banner body for a repo whose pushes can't reach bex: no Auto-Deploy setting can turn deploys on push on (Render: a public Git URL must be deployed manually)",
  },
  "deploys.columnDeploy": {
    message: "Despliegue",
    description:
      "Deploys tab table: first column header (status, id, commit, timestamp)",
  },
  "deploys.columnTrigger": {
    message: "Origen",
    description: "Deploys tab table: column header for what triggered a deploy",
  },
  "deploys.columnDuration": {
    message: "Duración",
    description:
      "Deploys tab table: column header for elapsed build/deploy time",
  },
  "deploys.columnActions": {
    message: "Acciones",
    description:
      "Deploys tab table: accessible-only header over the Cancel/Rollback action column",
  },
  "deploys.listEmpty": {
    message: "Aún no hay despliegues.",
    description: "Deploys tab: empty state with no status filter",
  },
  "deploys.listEmptyFiltered": {
    message: "Ningún despliegue coincide con el estado seleccionado.",
    description: "Deploys tab: empty state while a status filter is active",
  },
  "deploys.listStatusFilterLabel": {
    message: "Filtrar por estado",
    description: "Deploys tab: aria-label of the status filter dropdown",
  },
  "deploys.listStatusAll": {
    message: "Todos los estados",
    description: "Deploys tab: status filter option matching every deploy",
  },
  "deploys.listSearchPlaceholder": {
    message: "Buscar despliegues y commits",
    description:
      "Placeholder of the deploy list's search field on every service's Deploys page (Render's text, w3/m555)",
  },
  "deploys.listSearchLabel": {
    message: "Buscar en despliegues y commits cargados",
    description: "Deploys tab: accessible label for deploy-history search",
  },
  "deploys.manualBuild": {
    message: "Build manual",
    description:
      "Button beside a repo-backed cron job's deploy search that builds its latest commit and opens the new build (Render's Manual Build, w3/m555)",
  },
  "deploys.listClearSearch": {
    message: "Borrar búsqueda",
    description:
      "Deploys tab: button under the no-match message that empties the search box",
  },
  "deploys.listMatchCount": {
    message: "Coincidencias: {matched} de {total} cargados",
    description:
      "Deploys tab: count shown while a search is typed; matched = loaded deploys that match, total = loaded deploys",
  },
  "deploys.listLoadErrorTitle": {
    message: "No se pudieron cargar los despliegues",
    description:
      "Deploys tab: heading of the error state when the deploy history could not be read; a Try again button follows",
  },
  "deploys.listLoadErrorBody": {
    message:
      "Tus despliegues no se ven afectados. Revisa tu conexión e inténtalo de nuevo.",
    description:
      "Deploys tab: body of the error state when the deploy history could not be read and the server gave no message; a Try again button follows",
  },
  "deploys.listEmptySearch": {
    message: "Ningún despliegue cargado coincide con tu búsqueda.",
    description:
      "Deploys tab: empty state when client-side search has no match",
  },
  "deploys.listCount_one": {
    message: "{count} despliegue",
    description: "Deploys tab: complete deploy count (singular)",
  },
  "deploys.listCount_many": {
    message: "{count} de despliegues",
    description: "Deploys tab: complete deploy count (plural)",
  },
  "deploys.listCount_other": {
    message: "{count} despliegues",
    description: "Deploys tab: complete deploy count (plural)",
  },
  "deploys.listCountLoaded_one": {
    message: "{count} despliegue cargado",
    description:
      "Deploys tab: loaded count when more server pages remain (singular)",
  },
  "deploys.listCountLoaded_many": {
    message: "{count} de despliegues cargados",
    description:
      "Deploys tab: loaded count when more server pages remain (plural)",
  },
  "deploys.listCountLoaded_other": {
    message: "{count} despliegues cargados",
    description:
      "Deploys tab: loaded count when more server pages remain (plural)",
  },
  "deploys.listLoadMore": {
    message: "Cargar más",
    description: "Deploys tab: button fetching the next page of deploy history",
  },
  "deploys.listLoadMoreError": {
    message: "No se pudieron cargar los despliegues anteriores.",
    description:
      "Deploys tab: toast when reading an older page of deploy history fails",
  },
  "deploys.logRangeLabel": {
    message: "Intervalo de tiempo",
    description:
      "Deploy log viewer options menu: heading over the time-range choices",
  },
  "deploys.logRangeDeploy": {
    message: "Ventana del despliegue",
    description:
      "Deploy log viewer: the default time range — the deploy's own createdAt..finishedAt window",
  },
  "deploys.logRangeLast15m": {
    message: "Últimos 15 minutos",
    description: "Deploy log viewer: relative time-range option (?r=15m)",
  },
  "deploys.logRangeLast1h": {
    message: "Última hora",
    description: "Deploy log viewer: relative time-range option (?r=1h)",
  },
  "deploys.logRangeLast6h": {
    message: "Últimas 6 horas",
    description: "Deploy log viewer: relative time-range option (?r=6h)",
  },
  "deploys.logRangeLast24h": {
    message: "Últimas 24 horas",
    description: "Deploy log viewer: relative time-range option (?r=24h)",
  },
  "deploys.logRangeLast7d": {
    message: "Últimos 7 días",
    description: "Deploy log viewer: relative time-range option (?r=7d)",
  },
  "deploys.logWrap": {
    message: "Ajustar líneas",
    description:
      "Deploy log viewer options menu: toggle wrapping long log lines vs horizontal scroll",
  },
  "deploys.logTimestamps": {
    message: "Mostrar marcas de tiempo",
    description:
      "Deploy log viewer options menu: toggle the per-line timestamp column",
  },
  "deploys.reason.http_port_waiting": {
    message:
      "Esperando a que el contenedor se inicie antes de detectar su puerto HTTP",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason http_port_waiting, w4/566)",
  },
  "deploys.reason.http_port_detecting": {
    message: "Detectando el puerto HTTP del contenedor",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason http_port_detecting, w4/566)",
  },
  "deploys.reason.http_port_limit": {
    message:
      "El puerto HTTP detectado supera el límite de 75 puertos del servicio; define PORT explícitamente",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason http_port_limit, w4/566)",
  },
  "deploys.reason.http_port_detected": {
    message: "Se detectó HTTP en el puerto {port}; se está sirviendo",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason http_port_detected, w4/566); params are the sentence's values",
  },
  "deploys.reason.http_port_not_answering": {
    message:
      "El puerto {port} aceptó una conexión pero aún no ha respondido por HTTP; se sigue explorando mientras el contenedor se inicia",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason http_port_not_answering, w4/566); params are the sentence's values",
  },
  "deploys.reason.http_port_none_yet": {
    message:
      "Ningún puerto responde aún por HTTP; se sigue explorando mientras el contenedor se inicia",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason http_port_none_yet, w4/566)",
  },
  "deploys.reason.http_port_fallback": {
    message:
      "Ningún puerto respondió por HTTP; se usa el puerto alternativo {port}. Define PORT con el listener HTTP si se enlaza en otro puerto",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason http_port_fallback, w4/566); params are the sentence's values",
  },
  "deploys.reason.http_port_localhost_only": {
    message:
      "No se detectó ningún puerto abierto en 0.0.0.0, pero hay puertos abiertos en localhost ({ports}); enlaza el servidor al host 0.0.0.0. Se sigue explorando mientras el contenedor se inicia",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason http_port_localhost_only, w8/388); params are the sentence's values: ports is the comma-separated list of ports the process listens on only at localhost",
  },
  "deploys.reason.http_port_none_http": {
    message:
      "Hay puertos abiertos en 0.0.0.0 ({ports}), pero ninguno responde aún por HTTP; se sigue explorando mientras el contenedor se inicia. Si el servicio no necesita recibir tráfico HTTP público, crea un Private Service en su lugar",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason http_port_none_http, w8/388); params are the sentence's values: ports is the comma-separated list of open ports that answer no HTTP",
  },
  "deploys.reason.image_not_found": {
    message:
      "La imagen {image} no se encontró en su registro: el repositorio o la etiqueta no existe. Comprueba la URL y la etiqueta de la imagen, o despliega un digest que exista",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason image_not_found, w4/566); params are the sentence's values",
  },
  "deploys.reason.image_credential_refused": {
    message:
      "{host} rechazó la credencial de registro de este servicio para la imagen {image} (HTTP {status}). Comprueba el nombre de usuario y el token de la credencial, o quita la credencial de este servicio para descargar una imagen pública de forma anónima",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason image_credential_refused, w4/566); params are the sentence's values",
  },
  "deploys.reason.image_access_refused": {
    message:
      "El registro rechazó el acceso a la imagen {image}. Si la imagen es privada, añade una credencial de registro para {host} a este servicio",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason image_access_refused, w4/566); params are the sentence's values",
  },
  "deploys.reason.image_read_refused": {
    message:
      "El registro rechazó leer la imagen {image} (HTTP {status}). Comprueba la URL y la etiqueta de la imagen",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason image_read_refused, w4/566); params are the sentence's values",
  },
  "deploys.reason.image_registry_unreachable": {
    message:
      "El registro {host} no respondió a la lectura de la imagen {image} durante {minutes} minutos. Espera y vuelve a desplegar, o consulta la página de estado del proveedor del registro",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason image_registry_unreachable, w4/692); params are the sentence's values",
  },
  "deploys.reason.image_registry_unavailable": {
    message:
      "El registro {host} no está disponible y no pudo servir la imagen {image}. Espera y vuelve a desplegar, o consulta la página de estado del proveedor del registro",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason image_registry_unavailable, w4/m669): Render's Registry unavailable cause; params are the sentence's values",
  },
  "deploys.reason.image_registry_rate_limited": {
    message:
      "El registro {host} limitó la descarga de la imagen {image} por su límite de solicitudes (HTTP 429). Espera a que se restablezca el límite, usa una credencial de registro de una cuenta con un límite más alto o replica la imagen en otro registro",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason image_registry_rate_limited, w4/m669): Render's Rate limited (429 error) cause with its three remedies; params are the sentence's values",
  },
  "deploys.reason.image_too_large": {
    message:
      "La imagen {image} ocupa {size} GB comprimida, por encima del límite de 10 GB para el tamaño comprimido de una imagen. Reduce el tamaño de la imagen, por ejemplo con una compilación multietapa o una imagen base más pequeña, y vuelve a desplegar",
    description:
      "A deploy failure reason by its code (bex-api DeployReason image_too_large, w4/734): a prebuilt image over Render's 10 GB compressed-size limit, refused before any pull; {size} is its compressed size in decimal GB, a number such as 10.40; params are the sentence's values",
  },
  "deploys.reason.image_user_unknown": {
    message:
      "La imagen {image} configura el usuario {user}, que no se pudo encontrar en /etc/passwd ni en /etc/group de la imagen. Define USER como un uid:gid numérico o un usuario definido en la imagen, y vuelve a desplegar",
    description:
      "A deploy failure reason by its code (bex-api DeployReason image_user_unknown, w6/m716): the image's OCI USER could not be resolved to a numeric uid:gid to initialize a newly created persistent disk; params are the sentence's values",
  },
  "deploys.reason.image_unavailable_serving": {
    message:
      "{cause}. Las instancias en ejecución no se ven afectadas, pero cualquier acción que vuelva a descargar la imagen, como un reinicio o un escalado, fallará hasta que la imagen vuelva a estar accesible",
    description:
      "The Image Pull Failed message of a running service whose image its registry no longer serves, by its code (bex-api DeployReason image_unavailable_serving, w4/m671); {cause} is the image reason (image_not_found, image_credential_refused or image_access_refused), worded as its own part",
  },
  "deploys.reason.build_timed_out": {
    message:
      "El build no terminó dentro de su ventana de tiempo; revisa los logs de build",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason build_timed_out, w4/566)",
  },
  "deploys.reason.build_out_of_memory": {
    message: "Se agotó la memoria (más de {memory} en uso) al compilar tu código. Reduce la memoria que usa tu compilación: saca de ella el trabajo que no necesita, como la comprobación de tipos, o limita el heap de una compilación de Node.js con NODE_OPTIONS=--max-old-space-size",
    description: "A deploy failure reason by its code (bex-api DeployReason build_out_of_memory, w33/m590): Render's sentence for a build that ran out of its memory, then the remedy; memory is the build's limit in Render's words (e.g. 8GB)",
  },
  "deploys.reason.pre_deploy_timed_out": {
    message:
      "El comando previo al despliegue no terminó dentro de su ventana de tiempo; revisa los logs de pre-despliegue",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason pre_deploy_timed_out, w4/566)",
  },
  "deploys.reason.health_timed_out": {
    message:
      "El despliegue no pasó a estado saludable dentro de la ventana de la comprobación de estado; revisa los logs del servicio",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason health_timed_out, w4/566)",
  },
  "deploys.reason.startup_out_of_memory": {
    message:
      "La instancia se quedó sin memoria durante el arranque (límite de {memory} en su plan de cómputo; código de salida {code}): reduce el uso de memoria o elige un plan de cómputo mayor",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason startup_out_of_memory, w4/630); params are the sentence's values: memory is the compute plan's memory limit (e.g. 512Mi), code the exit code",
  },
  "deploys.reason.startup_crash_restarting": {
    message:
      "El contenedor terminó poco después de arrancar y se está reiniciando repetidamente (último código de salida {code}): revisa los logs del servicio para ver la salida del fallo.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason startup_crash_restarting, w8/386); params are the sentence's values: code is the exit code, hint the port advice (a part)",
  },
  "deploys.reason.startup_crash_stopped": {
    message:
      "El contenedor terminó poco después de arrancar y su instancia se detuvo (último código de salida {code}): revisa los logs del servicio para ver la salida del fallo.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason startup_crash_stopped, w8/386); params are the sentence's values: code is the exit code, hint the port advice (a part)",
  },
  "deploys.reason.startup_early_exit_restarting": {
    message:
      "El contenedor terminó poco después de arrancar y se está reiniciando repetidamente (último código de salida 0): el proceso terminó «correctamente», pero antes de tiempo. Un servicio se ejecuta de forma continua y no debe terminar hasta recibir SIGTERM; usa un Cron Job para una tarea que termina cuando completa su trabajo. Revisa los logs del servicio para ver por qué terminó.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason startup_early_exit_restarting, w8/386); the start command exited with code 0; hint is the port advice (a part)",
  },
  "deploys.reason.startup_early_exit_stopped": {
    message:
      "El contenedor terminó poco después de arrancar y su instancia se detuvo (último código de salida 0): el proceso terminó «correctamente», pero antes de tiempo. Un servicio se ejecuta de forma continua y no debe terminar hasta recibir SIGTERM; usa un Cron Job para una tarea que termina cuando completa su trabajo. Revisa los logs del servicio para ver por qué terminó.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason startup_early_exit_stopped, w8/386); the start command exited with code 0; hint is the port advice (a part)",
  },
  "deploys.reason.probe_http_waiting": {
    message:
      "El contenedor está en ejecución pero su comprobación de estado {kind} no ha tenido éxito, por lo que el despliegue está esperando: GET {path} en el puerto {port}. Comprueba que la ruta devuelva un estado 2xx o 3xx en el puerto propio del servicio.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_http_waiting, w4/591); params are the sentence's values",
  },
  "deploys.reason.probe_http_waiting_restarted": {
    message:
      "El contenedor está en ejecución pero su comprobación de estado {kind} no ha tenido éxito, por lo que el despliegue está esperando: GET {path} en el puerto {port}. La comprobación de liveness ya ha reiniciado el contenedor {restarts} vez/veces, por lo que la comprobación está fallando y no es simplemente lenta. Comprueba que la ruta devuelva un estado 2xx o 3xx en el puerto propio del servicio.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_http_waiting_restarted, w4/591); params are the sentence's values",
  },
  "deploys.reason.probe_http_failed": {
    message:
      "El contenedor está en ejecución pero su comprobación de estado {kind} nunca tuvo éxito dentro de la ventana del despliegue, por lo que este falló: GET {path} en el puerto {port}. Comprueba que la ruta devuelva un estado 2xx o 3xx en el puerto propio del servicio.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_http_failed, w4/591); params are the sentence's values",
  },
  "deploys.reason.probe_http_failed_restarted": {
    message:
      "El contenedor está en ejecución pero su comprobación de estado {kind} nunca tuvo éxito dentro de la ventana del despliegue, por lo que este falló: GET {path} en el puerto {port}. La comprobación de liveness ya ha reiniciado el contenedor {restarts} vez/veces, por lo que la comprobación está fallando y no es simplemente lenta. Comprueba que la ruta devuelva un estado 2xx o 3xx en el puerto propio del servicio.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_http_failed_restarted, w4/591); params are the sentence's values",
  },
  "deploys.reason.probe_tcp_waiting": {
    message:
      "El contenedor está en ejecución pero su comprobación de estado {kind} no ha tenido éxito, por lo que el despliegue está esperando: una conexión TCP al puerto {port}. No hay ninguna Health Check Path definida, así que la comprobación es una conexión TCP, que solo verifica si el proceso está escuchando en ese puerto.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_tcp_waiting, w4/591); params are the sentence's values",
  },
  "deploys.reason.probe_tcp_waiting_restarted": {
    message:
      "El contenedor está en ejecución pero su comprobación de estado {kind} no ha tenido éxito, por lo que el despliegue está esperando: una conexión TCP al puerto {port}. La comprobación de liveness ya ha reiniciado el contenedor {restarts} vez/veces, por lo que la comprobación está fallando y no es simplemente lenta. No hay ninguna Health Check Path definida, así que la comprobación es una conexión TCP, que solo verifica si el proceso está escuchando en ese puerto.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_tcp_waiting_restarted, w4/591); params are the sentence's values",
  },
  "deploys.reason.probe_tcp_failed": {
    message:
      "El contenedor está en ejecución pero su comprobación de estado {kind} nunca tuvo éxito dentro de la ventana del despliegue, por lo que este falló: una conexión TCP al puerto {port}. No hay ninguna Health Check Path definida, así que la comprobación es una conexión TCP, que solo verifica si el proceso está escuchando en ese puerto.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_tcp_failed, w4/591); params are the sentence's values",
  },
  "deploys.reason.probe_tcp_failed_restarted": {
    message:
      "El contenedor está en ejecución pero su comprobación de estado {kind} nunca tuvo éxito dentro de la ventana del despliegue, por lo que este falló: una conexión TCP al puerto {port}. La comprobación de liveness ya ha reiniciado el contenedor {restarts} vez/veces, por lo que la comprobación está fallando y no es simplemente lenta. No hay ninguna Health Check Path definida, así que la comprobación es una conexión TCP, que solo verifica si el proceso está escuchando en ese puerto.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_tcp_failed_restarted, w4/591); params are the sentence's values",
  },
  "deploys.reason.rollout_deadline_exceeded": {
    message:
      "El despliegue no pasó a estado saludable dentro del plazo de progreso",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason rollout_deadline_exceeded, w4/591)",
  },
  "deploys.reason.pre_deploy_window_exceeded": {
    message:
      "El comando previo al despliegue no terminó dentro de su ventana de {minutes} minutos; revisa los logs de pre-despliegue",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason pre_deploy_window_exceeded, w4/591); params are the sentence's values",
  },
  "deploys.reason.pre_deploy_out_of_memory": {
    message:
      "El comando previo al despliegue se quedó sin memoria (código de salida {code}); revisa los logs de pre-despliegue",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason pre_deploy_out_of_memory, w4/591); params are the sentence's values",
  },
  "deploys.reason.pre_deploy_exited": {
    message:
      "El comando previo al despliegue terminó con el código {code}; revisa los logs de pre-despliegue",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason pre_deploy_exited, w4/591); params are the sentence's values",
  },
  "deploys.reason.pre_deploy_failed": {
    message:
      "El comando previo al despliegue falló; revisa los logs de pre-despliegue",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason pre_deploy_failed, w4/591)",
  },
  "deploys.reason.pre_deploy_could_not_launch": {
    message:
      "El comando previo al despliegue no pudo iniciarse: el entorno de ejecución de contenedores no pudo lanzar su programa; el programa nunca se ejecutó, por lo que no hay logs de pre-despliegue",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason pre_deploy_could_not_launch, w4/591)",
  },
  "deploys.reason.build_never_started": {
    message: "El build nunca se inició: {cause}",
    description:
      "A deploy failure reason by its code (bex-api DeployReason build_never_started, w4/591); {cause} is the operator's wait, whose sentences are worded as parts (w5/m356)",
  },
  "deploys.reason.build_abandoned": {
    message:
      "El build no terminó dentro de su ventana de tiempo y no se pudo leer el registro App de este servicio para explicar el motivo",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason build_abandoned, w4/591)",
  },
  "deploys.reason.deploy_abandoned": {
    message:
      "El despliegue no terminó dentro de su ventana de tiempo y no se pudo leer el registro App de este servicio para explicar el motivo",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason deploy_abandoned, w4/591)",
  },
  "deploys.reason.platform_error": {
    message:
      "bex no pudo aplicar esta versión debido a un error de la plataforma, no a un problema con tu código o configuración. Contacta con soporte con la referencia {ref}",
    description:
      "A deploy failure reason by its code (bex-api DeployReason platform_error, w9/090): the platform refused one of bex's own changes; {ref} is the support reference, shown as-is",
  },
  "deploys.reason.canceled_suspended": {
    message: "Cancelado cuando se suspendió el servicio",
    description:
      "A canceled deploy's cancel reason by its code (bex-api DeployReason canceled_suspended, w4/591): Render's CancelReasonText for a suspend (w1/232)",
  },
  "deploys.reason.superseded_by_newer_release": {
    message: "Reemplazado por una versión más reciente",
    description:
      "A canceled deploy's cancel reason by its code (bex-api DeployReason superseded_by_newer_release, w4/591)",
  },
  "deploys.reason.superseded_by": {
    message: "Reemplazado por {deploy}",
    description:
      "A canceled deploy's cancel reason by its code (bex-api DeployReason superseded_by, w4/591); params are the sentence's values",
  },
  "deploys.reason.canceled_by_restart": {
    message:
      "Cancelado por el reinicio {deploy}, que mantuvo la versión en ejecución: lo que este despliegue estaba aplicando no se desplegó",
    description:
      "A canceled deploy's cancel reason by its code (bex-api DeployReason canceled_by_restart, w4/591); params are the sentence's values",
  },
  "deploys.reason.canceled_along_with": {
    message: "Cancelado junto con {deploy}",
    description:
      "A canceled deploy's cancel reason by its code (bex-api DeployReason canceled_along_with, w4/591); params are the sentence's values",
  },
  "deploys.reason.canceled_along_with_newer": {
    message: "Cancelado junto con un despliegue más reciente",
    description:
      "A canceled deploy's cancel reason by its code (bex-api DeployReason canceled_along_with_newer, w4/591)",
  },
  "deploys.reason.restart_service_gone": {
    message: "El servicio ya no existe",
    description:
      "A canceled deploy's cancel reason by its code (bex-api DeployReason restart_service_gone, w4/591)",
  },
  "deploys.reason.restart_wait_timed_out": {
    message:
      "El despliegue que este reinicio esperaba no terminó dentro de {wait}",
    description:
      "A canceled deploy's cancel reason by its code (bex-api DeployReason restart_wait_timed_out, w4/591); params are the sentence's values",
  },
  "deploys.reason.deploy_wait_timed_out": {
    message: "El despliegue que este esperaba no terminó en {wait}",
    description:
      "A canceled deploy's cancel reason by its code (bex-api DeployReason deploy_wait_timed_out, w4/652): a Rollback or another deploy that waited for the deploy in flight; params are the sentence's values",
  },
  "deploys.reason.probe_other_waiting": {
    message:
      "El contenedor está en ejecución pero su comprobación de estado {kind} no ha tenido éxito, por lo que el despliegue está esperando: la comprobación de estado configurada. Comprueba que la ruta devuelva un estado 2xx o 3xx en el puerto propio del servicio.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_other_waiting, w5/m356): the stall of a health check that is neither a GET nor a TCP connect; params are the sentence's values",
  },
  "deploys.reason.probe_other_waiting_restarted": {
    message:
      "El contenedor está en ejecución pero su comprobación de estado {kind} no ha tenido éxito, por lo que el despliegue está esperando: la comprobación de estado configurada. La comprobación de liveness ya ha reiniciado el contenedor {restarts} vez/veces, por lo que la comprobación está fallando y no es simplemente lenta. Comprueba que la ruta devuelva un estado 2xx o 3xx en el puerto propio del servicio.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_other_waiting_restarted, w5/m356): the stall of a health check that is neither a GET nor a TCP connect; params are the sentence's values",
  },
  "deploys.reason.probe_other_failed": {
    message:
      "El contenedor está en ejecución pero su comprobación de estado {kind} nunca tuvo éxito dentro de la ventana del despliegue, por lo que este falló: la comprobación de estado configurada. Comprueba que la ruta devuelva un estado 2xx o 3xx en el puerto propio del servicio.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_other_failed, w5/m356): the stall of a health check that is neither a GET nor a TCP connect; params are the sentence's values",
  },
  "deploys.reason.probe_other_failed_restarted": {
    message:
      "El contenedor está en ejecución pero su comprobación de estado {kind} nunca tuvo éxito dentro de la ventana del despliegue, por lo que este falló: la comprobación de estado configurada. La comprobación de liveness ya ha reiniciado el contenedor {restarts} vez/veces, por lo que la comprobación está fallando y no es simplemente lenta. Comprueba que la ruta devuelva un estado 2xx o 3xx en el puerto propio del servicio.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_other_failed_restarted, w5/m356): the stall of a health check that is neither a GET nor a TCP connect; params are the sentence's values",
  },
  "deploys.reason.probe_open_port_waiting": {
    message:
      "El contenedor está en ejecución pero su comprobación de estado {kind} no ha tenido éxito, por lo que el despliegue está esperando: una conexión TCP a cualquier puerto abierto de la instancia. No hay ninguna Health Check Path definida, así que la comprobación es una conexión TCP, que solo verifica si el proceso está escuchando en al menos un puerto.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_open_port_waiting, w8/384): the stall of Render's default check, a TCP connect to any open port, which a first web image release with no Health Check Path runs; params are the sentence's values",
  },
  "deploys.reason.probe_open_port_waiting_restarted": {
    message:
      "El contenedor está en ejecución pero su comprobación de estado {kind} no ha tenido éxito, por lo que el despliegue está esperando: una conexión TCP a cualquier puerto abierto de la instancia. La comprobación de liveness ya ha reiniciado el contenedor {restarts} vez/veces, por lo que la comprobación está fallando y no es simplemente lenta. No hay ninguna Health Check Path definida, así que la comprobación es una conexión TCP, que solo verifica si el proceso está escuchando en al menos un puerto.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_open_port_waiting_restarted, w8/384): the stall of Render's default check, a TCP connect to any open port, which a first web image release with no Health Check Path runs; params are the sentence's values",
  },
  "deploys.reason.probe_open_port_failed": {
    message:
      "El contenedor está en ejecución pero su comprobación de estado {kind} nunca tuvo éxito dentro de la ventana del despliegue, por lo que este falló: una conexión TCP a cualquier puerto abierto de la instancia. No hay ninguna Health Check Path definida, así que la comprobación es una conexión TCP, que solo verifica si el proceso está escuchando en al menos un puerto.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_open_port_failed, w8/384): the stall of Render's default check, a TCP connect to any open port, which a first web image release with no Health Check Path runs; params are the sentence's values",
  },
  "deploys.reason.probe_open_port_failed_restarted": {
    message:
      "El contenedor está en ejecución pero su comprobación de estado {kind} nunca tuvo éxito dentro de la ventana del despliegue, por lo que este falló: una conexión TCP a cualquier puerto abierto de la instancia. La comprobación de liveness ya ha reiniciado el contenedor {restarts} vez/veces, por lo que la comprobación está fallando y no es simplemente lenta. No hay ninguna Health Check Path definida, así que la comprobación es una conexión TCP, que solo verifica si el proceso está escuchando en al menos un puerto.{hint}",
    description:
      "A deploy failure or in-progress reason by its code (bex-api DeployReason probe_open_port_failed_restarted, w8/384): the stall of Render's default check, a TCP connect to any open port, which a first web image release with no Health Check Path runs; params are the sentence's values",
  },
  "deploys.reason.hint_image_default_port": {
    message:
      " Nada aceptó una conexión TCP en el puerto {port}, el predeterminado porque la imagen no declara puertos TCP. El servidor debe enlazarse al host 0.0.0.0 en el puerto indicado en PORT ({port}).",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_image_default_port, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_image_declared_ports": {
    message:
      " Nada aceptó una conexión TCP en el puerto {port}, el puerto principal elegido entre los puertos TCP declarados por la imagen ({ports}). Enlaza el servidor a 0.0.0.0 en uno de esos puertos o define el puerto del servicio con aquel en el que escucha.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_image_declared_ports, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_web_image_declared_ports": {
    message:
      " Nada aceptó una conexión TCP en el puerto {port}, el puerto principal elegido entre los puertos TCP declarados por la imagen ({ports}). El servidor debe enlazarse al host 0.0.0.0 en el puerto indicado en PORT ({env}) o en uno de los puertos declarados por la imagen.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_web_image_declared_ports, w8-routine/431): a web service with no port of its own is given PORT whatever its image declares; en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_env_port_only": {
    message:
      " Nada aceptó una conexión TCP en el puerto {port}, definido por la variable de entorno PORT del servicio; la imagen no declara ningún otro puerto TCP. Enlaza el servidor a 0.0.0.0 en el puerto {port} o cambia el puerto del servicio por aquel en el que escucha.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_env_port_only, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_env_port_closed": {
    message:
      " Nada aceptó una conexión TCP en el puerto {port}, definido por la variable de entorno PORT del servicio. Enlaza el servidor a 0.0.0.0 en el puerto {port} o cambia la variable de entorno PORT por el puerto en el que escucha.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_env_port_closed, w8/416): a web service's PORT names the one port Render scans; en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_last_result": {
    message: " Último resultado: {result}.",
    description:
      'What the failing health check last got back, which the operator appends to a health-check stall (bex-api DeployReason part hint_last_result, w6/m634); {result} is Render\'s English message ("HTTP health check failed with status code 503"), shown verbatim in every language as Render shows it; en starts with the space that joins it to the sentence before',
  },
  "deploys.reason.hint_configured_port_only": {
    message:
      " Nada aceptó una conexión TCP en el puerto {port}, definido por el puerto configurado del servicio; la imagen no declara ningún otro puerto TCP. Enlaza el servidor a 0.0.0.0 en el puerto {port} o cambia el puerto del servicio por aquel en el que escucha.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_configured_port_only, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_env_port_declared": {
    message:
      " Nada aceptó una conexión TCP en el puerto {port}, definido por la variable de entorno PORT del servicio; la imagen declara puertos TCP ({ports}). Cambia la variable de entorno PORT por el puerto en el que escucha o elimínala para usar el puerto de la imagen.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_env_port_declared, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_configured_port_declared": {
    message:
      " Nada aceptó una conexión TCP en el puerto {port}, definido por el puerto configurado del servicio; la imagen declara puertos TCP ({ports}). Cambia el puerto del servicio en Configuración por aquel en el que escucha o elimínalo para usar el puerto de la imagen.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_configured_port_declared, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_background_worker": {
    message:
      " Si el servicio no necesita recibir tráfico en ningún puerto, crea un Background Worker en su lugar.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_background_worker, w5/m356); en starts with the space that joins it to the sentence before",
  },
  "deploys.reason.hint_no_http_discovered": {
    message:
      " Ningún puerto respondió por HTTP durante la detección al iniciar.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_no_http_discovered, w5/m356); en starts with the space that joins it to the sentence before",
  },
  "deploys.reason.hint_listening": {
    message: " El proceso está escuchando en el puerto {port}.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_listening, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_listening_adopted": {
    message:
      " El proceso está escuchando en el puerto {port}, que el servicio usa ahora.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_listening_adopted, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_listening_ports": {
    message:
      " El proceso está escuchando en los puertos {ports}, no en el puerto {port}; define el puerto del servicio (o su variable PORT) con el que sirve HTTP.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_listening_ports, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_listening_primary": {
    message:
      " El proceso está escuchando en el puerto {port}, que el servicio usa ahora como su puerto principal.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_listening_primary, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_no_open_port": {
    message:
      " No se detectó ningún puerto abierto en la instancia: el servidor debe enlazarse al host 0.0.0.0 en el puerto indicado en PORT ({port}).",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_no_open_port, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_no_open_port_before": {
    message:
      " No se detectó ningún puerto abierto en la instancia: el servidor debe enlazarse al host 0.0.0.0 en el puerto indicado en PORT ({port}); antes escuchaba en el puerto {previous}.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_no_open_port_before, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_no_open_service_port": {
    message:
      " No se detectó ningún puerto abierto en la instancia: el servidor debe enlazarse al host 0.0.0.0 en el puerto del servicio ({port}).",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_no_open_service_port, w5/m356); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_no_open_port_localhost": {
    message:
      " No se detectó ningún puerto abierto en 0.0.0.0, pero hay puertos abiertos en localhost ({ports}): el servidor debe enlazarse al host 0.0.0.0 en el puerto indicado en PORT ({port}).",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_no_open_port_localhost, w8/388); en starts with the space that joins it to the sentence before; params are the sentence's values: ports is the comma-separated list of ports the process listens on only at localhost",
  },
  "deploys.reason.hint_no_open_http_port": {
    message:
      " Hay puertos abiertos en 0.0.0.0 ({ports}), pero ninguno responde por HTTP: el servidor debe servir HTTP en el puerto indicado en PORT ({port}). Si el servicio no necesita recibir tráfico HTTP público, crea un Private Service en su lugar.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_no_open_http_port, w8/388); en starts with the space that joins it to the sentence before; params are the sentence's values: ports is the comma-separated list of open ports that answer no HTTP",
  },
  "deploys.reason.hint_reserved_port": {
    message:
      " El proceso sirve HTTP en el puerto {reserved}, que está reservado: enlaza el servidor a 0.0.0.0 en el puerto indicado en PORT ({port}). Los puertos reservados son 18012, 18013 y 19099.",
    description:
      "A port hint the operator appends to a health-check stall, by its code (bex-api DeployReason part hint_reserved_port, w1/m659); en starts with the space that joins it to the sentence before; params are the sentence's values: reserved is the reserved port the process serves HTTP on, port the one in PORT",
  },
  "deploys.reason.hint_crash_port_bind": {
    message:
      " Si el fallo se debe al enlace del puerto: el proceso debe escuchar en $PORT ({port}).",
    description:
      "A startup crash's port advice, by its code (bex-api DeployReason part hint_crash_port_bind, w8/386); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.hint_early_exit_port": {
    message:
      " El servidor debe seguir escuchando en $PORT ({port}) hasta recibir SIGTERM.",
    description:
      "A startup crash's port advice, by its code (bex-api DeployReason part hint_early_exit_port, w8/386); en starts with the space that joins it to the sentence before; params are the sentence's values",
  },
  "deploys.reason.queued_build_limit": {
    message:
      "El {noun} tiene {active}/{limit} builds simultáneos activos; esperando un hueco",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_build_limit, w5/m356): a full concurrent-build cap; {noun} is the cap's scope, worded by deploys.reasonParam.noun.*",
  },
  "deploys.reason.queued_cluster_full": {
    message: "La capacidad de build del clúster está llena; esperando un hueco",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_cluster_full, w5/m356): what the build waited on",
  },
  "deploys.reason.queued_slot_taken": {
    message:
      "Un envío simultáneo ocupó el último hueco de build; esperando un hueco",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_slot_taken, w5/m356): what the build waited on",
  },
  "deploys.reason.queued_database": {
    message:
      "Esperando a que la base de datos vinculada {database} esté disponible antes de compilar",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_database, w5/m356): what the build waited on; params are the sentence's values",
  },
  "deploys.reason.queued_key_value": {
    message:
      "Esperando a que el Key Value vinculado {keyvalue} esté disponible antes de compilar",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_key_value, w6/184): what the build waited on; params are the sentence's values",
  },
  "deploys.reason.queued_service": {
    message:
      "Esperando a que el servicio vinculado {service} esté activo antes de compilar",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_service, w6/189): what the build waited on; params are the sentence's values",
  },
  "deploys.reason.queued_datastore": {
    message:
      "Esperando los detalles de conexión de un almacén de datos vinculado antes de compilar",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_datastore, w5/m356): what the build waited on",
  },
  "deploys.reason.waiting_database": {
    message:
      "Esperando a que la base de datos vinculada {database} esté disponible",
    description:
      "A queued deploy's wait reason by its code (bex-api DeployReason waiting_database, w6/184): waiting for a linked Postgres database to finish provisioning before starting the release; params are the sentence's values",
  },
  "deploys.reason.waiting_key_value": {
    message: "Esperando a que el Key Value vinculado {keyvalue} esté disponible",
    description:
      "A queued deploy's wait reason by its code (bex-api DeployReason waiting_key_value, w6/184): waiting for a linked Key Value store to finish provisioning before starting the release; params are the sentence's values",
  },
  "deploys.reason.waiting_service": {
    message: "Esperando a que el servicio vinculado {service} esté activo",
    description:
      "A queued deploy's wait reason by its code (bex-api DeployReason waiting_service, w6/189): waiting for a linked Blueprint service to finish its first deploy before starting the release; params are the sentence's values",
  },
  "deploys.reason.queued_build_credential": {
    message:
      "Esperando a que el registro acepte la credencial de build de esta app",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_build_credential, w5/m356): what the build waited on",
  },
  "deploys.reason.queued_pull_credential": {
    message:
      "Esperando a que el registro acepte la credencial de descarga de esta app",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_pull_credential, w5/m356): what the build waited on",
  },
  "deploys.reason.queued_capacity": {
    message: "Esperando capacidad de build: {detail}",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_capacity, w5/m356): waiting for build capacity; {detail} is the build plane's own wait, shown as-is",
  },
  "deploys.reason.queued_capacity_pod": {
    message:
      "Esperando capacidad de build: trabajo de build enviado; esperando a que se cree su pod de build",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_capacity_pod, w5/m356): what the build waited on",
  },
  "deploys.reason.queued_capacity_no_node": {
    message:
      "Esperando capacidad de build: ningún nodo de build tiene espacio todavía",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_capacity_no_node, w5/m356): what the build waited on",
  },
  "deploys.reason.queued_capacity_short": {
    message:
      "Esperando capacidad de build: ningún nodo de build tiene espacio todavía (no hay suficiente {resources} libre)",
    description:
      "A never-started build's cause by its code (bex-api DeployReason part queued_capacity_short, w5/m356): what the build waited on; params are the sentence's values",
  },
  "deploys.reasonParam.kind.startup": {
    message: "de inicio",
    description:
      "A deploy reason's {kind} value startup (w4/591): which health check a stalled rollout is waiting on",
  },
  "deploys.reasonParam.kind.readiness": {
    message: "de preparación",
    description:
      "A deploy reason's {kind} value readiness (w4/591): which health check a stalled rollout is waiting on",
  },
  "deploys.reasonParam.noun.workspace": {
    message: "espacio de trabajo",
    description:
      "A deploy reason's {noun} value workspace (w5/m356): the scope of a full concurrent-build cap",
  },
  "deploys.reasonWait.duration": {
    message: "{units}",
    description:
      "A deferred restart's wait, restart_wait_timed_out's {wait} (w5/m356): {wait} is bex-api's Go duration (3h0m0s), which en keeps so the sentence reads as the API's; {units} is the duration in words (deploys.reasonWait.hours and the rest), which other languages read",
  },
  "deploys.reasonWait.hours": {
    message: "{hours} h",
    description: "A deferred restart's wait in words (w5/m356): its hours",
  },
  "deploys.reasonWait.minutes": {
    message: "{minutes} min",
    description: "A deferred restart's wait in words (w5/m356): its minutes",
  },
  "deploys.reasonWait.seconds": {
    message: "{seconds} s",
    description: "A deferred restart's wait in words (w5/m356): its seconds",
  },
  "deploys.factBuild": {
    message: "Compilación",
    description:
      "Deploy page: label of the fact naming the Build Source build ID (bld-…) this deploy ran",
  },
  "deploys.factBuildSource": {
    message: "Origen de build",
    description:
      "Deploy page: label of the fact naming the linked Build Source (name and bds-… ID)",
  },
  "deploys.buildIdLabel": {
    message: "ID de la compilación",
    description: "Deploy page: accessible field name for copying the Build ID",
  },
  "deploys.buildIdCopied": {
    message: "ID de la compilación copiado",
    description: "Deploy page: toast shown after copying the Build ID",
  },
  "deploys.buildIdCopyFailed": {
    message: "No se pudo copiar el ID de la compilación",
    description: "Deploy page: toast shown when copying the Build ID fails",
  },
  "deploys.buildSourceIdLabel": {
    message: "ID del origen de build",
    description:
      "Deploy page: accessible field name for copying the Build Source ID",
  },
  "deploys.buildSourceIdCopied": {
    message: "ID del origen de build copiado",
    description: "Deploy page: toast shown after copying the Build Source ID",
  },
  "deploys.buildSourceIdCopyFailed": {
    message: "No se pudo copiar el ID del origen de build",
    description:
      "Deploy page: toast shown when copying the Build Source ID fails",
  },
  "deploys.noticesTitle": {
    message: "Avisos",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): the section heading over the list, shown in small capitals",
  },
  "deploys.noticeTroubleshoot": {
    message:
      "Consulta nuestra {link} para ver formas habituales de resolver problemas con tu despliegue.",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): the line under a failed deploy's reason; {link} is the noticeTroubleshootLink link to bex's troubleshooting docs",
  },
  "deploys.noticeTroubleshootLink": {
    message: "documentación",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): the link text inside noticeTroubleshoot",
  },
  "deploys.noticeRebuildSource": {
    message: "El build de este despliegue viene del origen de build {source}.",
    description:
      "Deploy page Notices (w3/177, Render's Rebuild and deploy): first line of the entry on a failed, latest deploy whose failed build came from the Build Source the service still builds from; {source} is the Build Source's name, linking its page",
  },
  "deploys.noticeRebuildBody": {
    message:
      "Recompila el último commit y despliégalo en este servicio y en los demás servicios vinculados.",
    description:
      "Deploy page Notices (w3/177, Render's Rebuild and deploy): second line of the entry, what its Rebuild and deploy button does",
  },
  "deploys.noticeBuildCacheCleared": {
    message: "Caché de build borrada",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): the deploy was opened with Clear build cache & deploy",
  },
  "deploys.noticeFreePlan": {
    message: "Cambiado a un plan de cómputo gratuito",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): a settings deploy that moved the service from a paid plan to the free one",
  },
  "deploys.noticeMaintenance": {
    message:
      "bex realiza periódicamente mantenimientos sin tiempo de inactividad para garantizar la fiabilidad de la plataforma.",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): a deploy the platform itself started (trigger deployed_by_render)",
  },
  "deploys.noticeRolledBackTo": {
    message: "Revertido a {deploy}",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): a rollback deploy; {deploy} is the target deploy's id, a link",
  },
  "deploys.noticeBuildGone": {
    message: "La reversión no está disponible porque este build ya no existe.",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): a past deploy whose build is no longer stored",
  },
  "deploys.noticeSyncedFrom": {
    message: "Sincronizado desde {blueprint}",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): a deploy a Blueprint sync opened; {blueprint} is the Blueprint's id, a link",
  },
  "deploys.noticeCanceledByYou": {
    message: "Cancelado por ti",
    description:
      "Deploy page Notices (w1/m762, Render's CancelReasonText): a deploy the viewer canceled",
  },
  "deploys.noticeCanceledByYouViaApi": {
    message: "Cancelado por ti mediante la API",
    description:
      "Deploy page Notices (w1/m762, Render's CancelReasonText): a deploy the viewer canceled with an API key",
  },
  "deploys.noticeCanceledBy": {
    message: "Cancelado por {user}",
    description:
      "Deploy page Notices (w1/m762, Render's CancelReasonText): a deploy another person canceled; {user} is their avatar and email",
  },
  "deploys.noticeCanceledByViaApi": {
    message: "Cancelado por {user} mediante la API",
    description:
      "Deploy page Notices (w1/m762, Render's CancelReasonText): a deploy another person canceled with an API key; {user} is their avatar and email",
  },
  "deploys.noticeInProgress": {
    message: "{deploy} está en curso",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): a queued deploy; {deploy} is the noticeAnotherDeploy link to the deploy in progress",
  },
  "deploys.noticeAnotherDeploy": {
    message: "Otro despliegue",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): the link text inside noticeInProgress",
  },
  "deploys.noticeCancelPolicy": {
    message:
      "Para evitar cancelar despliegues activos cuando se inician otros nuevos, ajusta tu {policy}",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): under a deploy a newer one canceled, when the workspace's Overlapping Deploy Policy is Override; {policy} is the noticePolicyLink link to Workspace Settings",
  },
  "deploys.noticeQueuePolicy": {
    message:
      "Para evitar que los despliegues queden en cola, ajusta tu {policy}",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): under a queued deploy, when the workspace's Overlapping Deploy Policy is Wait; {policy} is the noticePolicyLink link to Workspace Settings",
  },
  "deploys.noticePolicyLink": {
    message: "política de despliegues superpuestos.",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): the link text inside noticeCancelPolicy and noticeQueuePolicy, the workspace's Overlapping Deploy Policy",
  },
  "deploys.noticeHealthWaiting": {
    message:
      "Esperando a que la {link} interna devuelva un código de respuesta correcto",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): a deploy rolling out on a service with a Health Check Path; {link} is the noticeHealthLink link to the health check docs",
  },
  "deploys.noticeHealthWaitingAt": {
    message:
      "Esperando a que la {link} interna devuelva un código de respuesta correcto en: {address}",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): noticeHealthWaiting with the address checked; {address} is host:port/path in code type",
  },
  "deploys.noticeHealthTimedOut": {
    message:
      "Se agotó el tiempo esperando a que la {link} interna devolviera un código de respuesta correcto",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): a failed deploy that ran out of its rollout window, on a service with a Health Check Path; {link} as in noticeHealthWaiting",
  },
  "deploys.noticeHealthTimedOutAt": {
    message:
      "Se agotó el tiempo esperando a que la {link} interna devolviera un código de respuesta correcto en: {address}",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): noticeHealthTimedOut with the address checked; {address} is host:port/path in code type",
  },
  "deploys.noticeHealthLink": {
    message: "comprobación de estado",
    description:
      "Deploy page Notices (w1/m659, Render's DeployContainer): the link text inside the health check notices",
  },
  "deploys.reservedPortWarning": {
    message:
      "Parece que tu servicio podría estar escuchando en el puerto {port}, que es un puerto reservado para {link} Configura tu servicio para que escuche en un puerto que no esté entre nuestros puertos reservados: {ports}.",
    description:
      "Deploy page banner (w1/m659, Render's free-plan warning): the instance serves HTTP on a reserved port; {port} is that port, {link} the reservedPortWarningLink link to bex's pricing, {ports} the reserved ports",
  },
  "deploys.reservedPortWarningLink": {
    message: "planes de cómputo gratuitos.",
    description: "The link text inside reservedPortWarning (w1/m659)",
  },
  "deploys.rollbackTitle": {
    message: "Confirmar reversión",
    description:
      "Rollback page (w1/m646): the block's title, Render's \"Confirm Rollback\"",
  },
  "deploys.rollbackLead": {
    message: "Al revertir se deshacen ciertos cambios de configuración.",
    description:
      "Rollback page: the block's lead sentence, before the Learn more link",
  },
  "deploys.rollbackLearnMore": {
    message: "Más información.",
    description:
      "Rollback page: link to the rollbacks documentation after the lead sentence",
  },
  "deploys.rollbackLoading": {
    message: "Cargando los cambios de configuración",
    description:
      "Rollback page: accessible name of the spinner while the comparison loads",
  },
  "deploys.rollbackUnavailable": {
    message:
      "No se pudo cargar la configuración del despliegue activo actual. Revertir a este despliegue podría causar cambios de configuración inesperados.",
    description:
      "Rollback page: Render's sentence when the comparison failed or either deploy's configuration is not recorded",
  },
  "deploys.rollbackNoChanges": {
    message: "No hay cambios de configuración desde este despliegue.",
    description:
      "Rollback page: nothing differs between the live deploy and this one",
  },
  "deploys.rollbackRowStartCommand": {
    message: "Comando de inicio",
    description: "Rollback page: row label for a changed start command",
  },
  "deploys.rollbackRowPreDeployCommand": {
    message: "Comando previo al despliegue",
    description: "Rollback page: row label for a changed pre-deploy command",
  },
  "deploys.rollbackRowDockerCommand": {
    message: "Comando de Docker",
    description: "Rollback page: row label for a changed Docker command",
  },
  "deploys.rollbackRowHealthCheckPath": {
    message: "Ruta de comprobación de estado",
    description: "Rollback page: row label for a changed health check path",
  },
  "deploys.rollbackRowInstances": {
    message: "Instancias",
    description: "Rollback page: row label for a changed instance count",
  },
  "deploys.rollbackRowEnvVars": {
    message: "Variables de entorno",
    description:
      "Rollback page: row label for the changed environment variables",
  },
  "deploys.rollbackRowEnvGroup": {
    message: "Grupo de entorno",
    description: "Rollback page: row label for environment group changes",
  },
  "deploys.rollbackRowSecretFiles": {
    message: "Archivos secretos",
    description: "Rollback page: row label for changed secret files",
  },
  "deploys.rollbackRowPlan": {
    message: "Plan",
    description: "Rollback page: row label for the plan warning",
  },
  "deploys.rollbackNone": {
    message: "ninguno",
    description:
      "Rollback page: a command or path that is not set, on either side of a change",
  },
  "deploys.rollbackChange": {
    message: "Cambio de configuración",
    description: "Rollback page: accessible name of one before/after change",
  },
  "deploys.rollbackRemoved": {
    message: "Eliminado",
    description:
      "Rollback page: accessible name of a change's minus line (the live value)",
  },
  "deploys.rollbackAdded": {
    message: "Añadido",
    description:
      "Rollback page: accessible name of a change's plus line (the value after the rollback)",
  },
  "deploys.rollbackEnvKey": {
    message: "Clave",
    description:
      "Rollback page: environment variable table's key column header",
  },
  "deploys.rollbackEnvValue": {
    message: "Valor",
    description:
      "Rollback page: environment variable table's value column header; every value is masked",
  },
  "deploys.rollbackSecretFileAdded": {
    message:
      "El archivo secreto {name} se añadió después de este despliegue. La reversión lo ignorará.",
    description:
      "Rollback page: a secret file that did not exist at this deploy; {name} is the file name",
  },
  "deploys.rollbackSecretFileDeleted": {
    message:
      "El archivo secreto {name} se eliminó después de este despliegue. La reversión restaurará el archivo.",
    description:
      "Rollback page: a secret file deleted since this deploy; {name} is the file name",
  },
  "deploys.rollbackSecretFileChanged": {
    message:
      "El archivo secreto {name} se modificó después de este despliegue. La reversión restaurará el contenido original.",
    description:
      "Rollback page: a secret file whose contents changed since this deploy; {name} is the file name",
  },
  "deploys.rollbackGroupUnlink": {
    message:
      "La reversión desvinculará el grupo de entorno {name}, que se vinculó al servicio después de este despliegue.",
    description:
      "Rollback page: an environment group linked since this deploy; {name} is the group name",
  },
  "deploys.rollbackGroupLink": {
    message:
      "La reversión vinculará el grupo de entorno {name}, que se desvinculó del servicio después de este despliegue.",
    description:
      "Rollback page: an environment group unlinked since this deploy; {name} is the group name",
  },
  "deploys.rollbackGroupDeleted_one": {
    message:
      "Este despliegue estaba vinculado a {n} grupo de entorno que se ha eliminado desde entonces. No se puede restaurar.",
    description:
      "Rollback page: one group this deploy linked was deleted; {n} is the count",
  },
  "deploys.rollbackGroupDeleted_many": {
    message:
      "Este despliegue estaba vinculado a {n} de grupos de entorno que se han eliminado desde entonces. No se pueden restaurar.",
    description:
      "Rollback page: several groups this deploy linked were deleted; {n} is the count",
  },
  "deploys.rollbackGroupDeleted_other": {
    message:
      "Este despliegue estaba vinculado a {n} grupos de entorno que se han eliminado desde entonces. No se pueden restaurar.",
    description:
      "Rollback page: several groups this deploy linked were deleted; {n} is the count",
  },
  "deploys.rollbackGroupCurrentValues": {
    message:
      "La reversión usará las claves y los valores actuales de los grupos de entorno vinculados a este despliegue.",
    description:
      "Rollback page: shown whenever this deploy linked any environment group",
  },
  "deploys.rollbackStaticGroupNotUse": {
    message:
      "La reversión no usará el grupo de entorno {name}, que se vinculó al sitio después de esta compilación.",
    description:
      "Rollback page, static site: an environment group linked since this build, which the rollback's files never used; {name} is the group name",
  },
  "deploys.rollbackStaticGroupUse": {
    message:
      "La reversión usará el grupo de entorno {name}, que se desvinculó del sitio después de esta compilación.",
    description:
      "Rollback page, static site: an environment group unlinked since this build, whose values the rollback's files hold; {name} is the group name",
  },
  "deploys.rollbackStaticGroupDeleted_one": {
    message:
      "Esta compilación usó {n} grupo de entorno que se ha eliminado desde entonces. La reversión usará sus valores originales.",
    description:
      "Rollback page, static site: one group this build used was deleted; {n} is the count",
  },
  "deploys.rollbackStaticGroupDeleted_many": {
    message:
      "Esta compilación usó {n} de grupos de entorno que se han eliminado desde entonces. La reversión usará sus valores originales.",
    description:
      "Rollback page, static site: several groups this build used were deleted; {n} is the count",
  },
  "deploys.rollbackStaticGroupDeleted_other": {
    message:
      "Esta compilación usó {n} grupos de entorno que se han eliminado desde entonces. La reversión usará sus valores originales.",
    description:
      "Rollback page, static site: several groups this build used were deleted; {n} is the count",
  },
  "deploys.rollbackStaticGroupOriginalValues": {
    message:
      "La reversión usará los valores originales de los grupos de entorno que usó esta compilación.",
    description:
      "Rollback page, static site: shown whenever this build used any environment group",
  },
  "deploys.rollbackPlanWarning": {
    message:
      "Tu plan actual tiene asignaciones de CPU y memoria menores que el plan que usó originalmente este despliegue. Es posible que tengas que cambiar a otro plan para que la reversión tenga éxito.",
    description:
      "Rollback page: the saved plan is smaller than the one this deploy ran on",
  },
  "deploys.rollbackStaticNotice": {
    message: "Los cambios en {what} no se revertirán.",
    description:
      "Rollback page, static site: {what} is deploys.rollbackStaticNoticeWhat, in bold",
  },
  "deploys.rollbackStaticNoticeWhat": {
    message: "redirecciones, reescrituras y encabezados",
    description: "Rollback page, static site: what a rollback keeps current",
  },
  "deploys.rollbackAutoDeployTitle": {
    message: "Despliegue automático",
    description:
      "Rollback page: title of the warning that the rollback turns auto-deploy off",
  },
  "deploys.rollbackAutoDeployBody": {
    message:
      "Se desactivará en este servicio para evitar despliegues accidentales.",
    description:
      "Rollback page: the auto-deploy warning's text, after its title",
  },
  "deploys.rollbackConfirm": {
    message: "Revertir a este despliegue",
    description: "Rollback page: the button that starts the rollback",
  },
  "deploys.rollbackCancel": {
    message: "Cancelar",
    description:
      "Rollback page: the button that goes back to the deploy without rolling back",
  },
  "deploys.rollbackErrorTitle": {
    message: "Error:",
    description: "Rollback page: label before the reason a rollback failed",
  },
};

export default esDeploys;

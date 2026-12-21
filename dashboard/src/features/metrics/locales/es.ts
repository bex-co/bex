import type { TranslationEntry } from "@/i18n";

const esMetrics: Record<string, TranslationEntry> = {
  "metrics.cpuCores": {
    message: "{value} núcleos",
    description:
      "A CPU amount in cores (a limit or the latest usage); value is a decimal such as 0.100 (w4/566)",
  },
  "metrics.eventsTitle": {
    message: "Cronología de eventos",
    description:
      "Metrics-page timeline of service events in the selected range",
  },
  "metrics.eventsFilterLabel": {
    message: "Filtrar eventos",
    description: "Accessible label for the Metrics event category filter",
  },
  "metrics.eventsFilterAll": {
    message: "Todos los eventos",
    description: "All event categories",
  },
  "metrics.eventsLoading": {
    message: "Cargando eventos…",
    description: "Event timeline loading state",
  },
  "metrics.eventsError": {
    message: "No se pudieron cargar los eventos.",
    description: "Event timeline error state",
  },
  "metrics.eventsEmptyTitle": {
    message: "Sin eventos",
    description: "Event timeline empty-state title",
  },
  "metrics.eventsChanged": {
    message: "Servicio modificado",
    description: "Fallback event timeline label",
  },
  "metrics.eventMarkersLabel": {
    message: "Eventos del servicio",
    description: "Accessible label for the event-marker strip above a chart",
  },
  "metrics.eventMarkerCluster_one": {
    message: "{count} evento",
    description:
      "Accessible label for a clustered chart event marker (count badge, singular)",
  },
  "metrics.eventMarkerCluster_many": {
    message: "{count} de eventos",
    description:
      "Accessible label for a clustered chart event marker (count badge, plural)",
  },
  "metrics.eventMarkerCluster_other": {
    message: "{count} eventos",
    description:
      "Accessible label for a clustered chart event marker (count badge, plural)",
  },
  "metrics.eventMarkerClusterHint_one": {
    message: "Haz clic para ver {count} evento",
    description:
      "Footer line of a chart event cluster's hover tooltip on a page whose charts zoom: clicking the count badge zooms to the cluster's events (Render's wording, w37/m925)",
  },
  "metrics.eventMarkerClusterHint_many": {
    message: "Haz clic para ver {count} de eventos",
    description:
      "Footer line of a chart event cluster's hover tooltip on a page whose charts zoom: clicking the count badge zooms to the cluster's events (Render's wording, w37/m925)",
  },
  "metrics.eventMarkerClusterHint_other": {
    message: "Haz clic para ver {count} eventos",
    description:
      "Footer line of a chart event cluster's hover tooltip on a page whose charts zoom: clicking the count badge zooms to the cluster's events (Render's wording, w37/m925)",
  },
  "metrics.eventMarkerClusterZoom_one": {
    message: "Ampliar a {count} evento",
    description:
      "Accessible label for a chart event cluster's count badge that zooms the page's time range to the cluster's events (w37/m925)",
  },
  "metrics.eventMarkerClusterZoom_many": {
    message: "Ampliar a {count} de eventos",
    description:
      "Accessible label for a chart event cluster's count badge that zooms the page's time range to the cluster's events (w37/m925)",
  },
  "metrics.eventMarkerClusterZoom_other": {
    message: "Ampliar a {count} eventos",
    description:
      "Accessible label for a chart event cluster's count badge that zooms the page's time range to the cluster's events (w37/m925)",
  },
  "metrics.lineChartLabel_one": {
    message: "Gráfico de líneas con {count} punto de datos",
    description:
      "Accessible name of a metrics line chart; count is the number of distinct sample times (singular)",
  },
  "metrics.lineChartLabel_many": {
    message: "Gráfico de líneas con {count} de puntos de datos",
    description:
      "Accessible name of a metrics line chart; count is the number of distinct sample times (plural)",
  },
  "metrics.lineChartLabel_other": {
    message: "Gráfico de líneas con {count} puntos de datos",
    description:
      "Accessible name of a metrics line chart; count is the number of distinct sample times (plural)",
  },
  "metrics.chartClickToFilter": {
    message: "Haz clic para filtrar",
    description:
      "Tooltip hint for a request series that applies a filter when clicked",
  },
  "metrics.barChartLabel_one": {
    message: "Gráfico de barras con {count} punto de datos",
    description:
      "Accessible name of a metrics bar chart; count is the number of time buckets (singular)",
  },
  "metrics.barChartLabel_many": {
    message: "Gráfico de barras con {count} de puntos de datos",
    description:
      "Accessible name of a metrics bar chart; count is the number of time buckets (plural)",
  },
  "metrics.barChartLabel_other": {
    message: "Gráfico de barras con {count} puntos de datos",
    description:
      "Accessible name of a metrics bar chart; count is the number of time buckets (plural)",
  },
  "metrics.barValueAt": {
    message: "{value} a las {time}",
    description:
      "Accessible name of one focusable bar: its formatted value (e.g. 42 or 1.2K) and its local sample time",
  },
  "metrics.chartEmptyRange.30m": {
    message: "No se registraron datos en los últimos 30 minutos",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.1h": {
    message: "No se registraron datos en la última hora",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.4h": {
    message: "No se registraron datos en las últimas 4 horas",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.12h": {
    message: "No se registraron datos en las últimas 12 horas",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.24h": {
    message: "No se registraron datos en las últimas 24 horas",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.2d": {
    message: "No se registraron datos en los últimos 2 días",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.7d": {
    message: "No se registraron datos en los últimos 7 días",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.14d": {
    message: "No se registraron datos en los últimos 14 días",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.30d": {
    message: "No se registraron datos en los últimos 30 días",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.custom": {
    message: "No se registraron datos en el intervalo {range}",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.resetZoom": {
    message: "Restablecer zoom",
    description:
      "Button on a Recent Metrics card while a drag zooms it: returns the card to its 48 hours (Render's wording, w37/005)",
  },
  "metrics.chartEmpty": {
    message: "Sin datos en el intervalo",
    description:
      "Default empty state of a metrics chart when the settled query returned no samples in the selected time range",
  },
  "metrics.eventMarkerHint": {
    message: "Haz clic para ver los detalles del evento",
    description:
      "Footer line of a single chart event badge's tooltip on a page whose badges select their event: a click opens the event in the event timeline (Render's wording, w37/006)",
  },
  "metrics.eventMarkerDeselectHint": {
    message: "Haz clic para anular la selección",
    description:
      "Footer line of the selected chart event badge's tooltip: a second click deselects the event (Render's wording, w37/006)",
  },
  "metrics.eventTimelineBack": {
    message: "Volver a la vista general",
    description:
      "Accessible label of the event timeline's back button while it shows one event: returns to the list of events (Render's wording, w37/006)",
  },
  "metrics.eventTimelinePrevious": {
    message: "Anterior",
    description:
      "Event timeline button while it shows one event: shows the next older event (Render's wording, w37/006)",
  },
  "metrics.eventTimelineNext": {
    message: "Siguiente",
    description:
      "Event timeline button while it shows one event: shows the next newer event (Render's wording, w37/006)",
  },
  "metrics.eventTimelineViewDeployLogs": {
    message: "Ver logs del despliegue",
    description:
      "Event timeline action on a deploy's event: opens the deploy's page with its logs in a new tab (Render's wording, w37/006)",
  },
  "metrics.eventDeployStarted": {
    message: "Despliegue iniciado",
    description: "Chart event-marker label: a deploy began",
  },
  "metrics.eventDeployStartedFor": {
    message: "Despliegue iniciado para {commit}",
    description:
      "Chart event-marker label, Render's `P`: a deploy began, with its short commit SHA or image digest (w37/033)",
  },
  "metrics.eventDeployLiveFor": {
    message: "Despliegue activo para {commit}",
    description:
      "Chart event-marker label, Render's `P`: a deploy went live, with its short commit SHA or image digest (w37/033)",
  },
  "metrics.eventDeployLive": {
    message: "Despliegue activo",
    description: "Chart event-marker label: a deploy went live (no commit id)",
  },
  "metrics.eventDeployFailedFor": {
    message: "Despliegue fallido para {commit}",
    description:
      "Chart event-marker label, Render's `P`: a deploy failed, with its short commit SHA or image digest (w37/033)",
  },
  "metrics.eventDeployFailed": {
    message: "Despliegue fallido",
    description: "Chart event-marker label: a deploy failed",
  },
  "metrics.eventDeployCanceledFor": {
    message: "Despliegue cancelado para {commit}",
    description:
      "Chart event-marker label, Render's `P`: a deploy was canceled, with its short commit SHA or image digest (w37/033)",
  },
  "metrics.eventDeployCanceled": {
    message: "Despliegue cancelado",
    description: "Chart event-marker label: a deploy was canceled",
  },
  "metrics.eventDeployEnded": {
    message: "Despliegue finalizado",
    description:
      "Chart event-marker label: a deploy finished with an unrecognized status",
  },
  "metrics.eventServerFailedFor": {
    message: "Falló la instancia: {instance}",
    description:
      "Chart event-marker label, Render's `P`: an instance failed, naming its last five instance-id characters (w37/033)",
  },
  "metrics.eventCommitIgnoredFor": {
    message: "Despliegue omitido para {commit}",
    description:
      "Chart event-marker label, Render's `P`: a commit was ignored, with its short commit SHA (w37/033)",
  },
  "metrics.eventMaintenanceModeEnabled": {
    message: "Modo de mantenimiento activado",
    description:
      "Chart event-marker label and Events row title, Render's `P`: maintenance mode was turned on (w37/033, w3-routine/254)",
  },
  "metrics.eventMaintenanceModeDisabled": {
    message: "Modo de mantenimiento desactivado",
    description:
      "Chart event-marker label and Events row title, Render's `P`: maintenance mode was turned off (w37/033, w3-routine/254)",
  },
  "metrics.eventInitialDeployHookSucceeded": {
    message: "Hook de despliegue inicial correcto",
    description:
      "Chart event-marker label, Render's `P`: the initial deploy hook succeeded (w37/033)",
  },
  "metrics.eventInitialDeployHookFailed": {
    message: "Hook de despliegue inicial fallido",
    description:
      "Chart event-marker label, Render's `P`: the initial deploy hook failed (w37/033)",
  },
  "metrics.eventInitialDeployHookCanceled": {
    message: "Hook de despliegue inicial cancelado",
    description:
      "Chart event-marker label, Render's `P`: the initial deploy hook was canceled (w37/033)",
  },
  "metrics.eventBuildStarted": {
    message: "Build iniciado",
    description: "Chart event-marker label: an image build began",
  },
  "metrics.eventBuildEnded": {
    message: "Build finalizado",
    description: "Chart event-marker label: an image build finished",
  },
  "metrics.eventPreDeployStarted": {
    message: "Comando previo al despliegue iniciado",
    description: "Chart event-marker label: the pre-deploy command began",
  },
  "metrics.eventPreDeployEnded": {
    message: "Comando previo al despliegue finalizado",
    description: "Chart event-marker label: the pre-deploy command finished",
  },
  "metrics.eventJobRunEnded": {
    message: "Tarea finalizada",
    description: "Chart event-marker label: a one-off job finished",
  },
  "metrics.eventBranchDeleted": {
    message: "Rama eliminada",
    description: "Chart event-marker label: the tracked Git branch was deleted",
  },
  "metrics.eventServerRestarted": {
    message: "Servidor reiniciado",
    description: "Chart event-marker label: the service was restarted",
  },
  "metrics.eventSuspendedByYou": {
    message: "Suspendido por ti",
    description:
      "Chart event-marker label, Render's: the viewer suspended the service or database (w37/m1013, w37/032)",
  },
  "metrics.eventSuspendedByTeamMember": {
    message: "Suspendido por un miembro del equipo",
    description:
      "Chart event-marker label, Render's: another member suspended the service or database (w37/m1013, w37/032)",
  },
  "metrics.eventSuspendedByPlatform": {
    message: "Suspendido por bex",
    description:
      'Chart event-marker label: the platform suspended the service or database (Render\'s "Suspended by Render", w37/m1013, w37/032)',
  },
  "metrics.eventResumedByYou": {
    message: "Reanudado por ti",
    description:
      "Chart event-marker label, Render's: the viewer resumed the service or database (w37/m1013, w37/032)",
  },
  "metrics.eventResumedByTeamMember": {
    message: "Reanudado por un miembro del equipo",
    description:
      "Chart event-marker label, Render's: another member resumed the service or database (w37/m1013, w37/032)",
  },
  "metrics.eventResumedByPlatform": {
    message: "Reanudado por bex",
    description:
      'Chart event-marker label: the platform lifted its suspension of the service or database (Render\'s "Resumed by Render", w37/m1013, w37/032)',
  },
  "metrics.eventManuallyScaledInstances": {
    message: "Instancias escaladas manualmente",
    description:
      "Chart event-marker label, Render's `P`: manual scaling changed the instance count (w37/033)",
  },
  "metrics.eventAutoscalingStarted": {
    message: "Escalado automático iniciado",
    description:
      "Chart event-marker label: autoscaling began (no instance counts)",
  },
  "metrics.eventAutoscalingStartingUp": {
    message: "El escalador automático está comenzando a escalar hacia arriba",
    description:
      "Chart event-marker label, Render's `P`: autoscaler began scaling up (w37/033)",
  },
  "metrics.eventAutoscalingStartingDown": {
    message: "El escalador automático está comenzando a escalar hacia abajo",
    description:
      "Chart event-marker label, Render's `P`: autoscaler began scaling down (w37/033)",
  },
  "metrics.eventAutoscalingEnded": {
    message: "Escalado automático finalizado",
    description:
      "Chart event-marker label: autoscaling finished (no instance counts)",
  },
  "metrics.eventAutoscalingScaledUp": {
    message: "El escalador automático escaló hacia arriba",
    description:
      "Chart event-marker label, Render's `P`: autoscaler finished scaling up (w37/033)",
  },
  "metrics.eventAutoscalingScaledDown": {
    message: "El escalador automático escaló hacia abajo",
    description:
      "Chart event-marker label, Render's `P`: autoscaler finished scaling down (w37/033)",
  },
  "metrics.eventAutoscalingChanged": {
    message: "Configuración de escalado automático modificada",
    description: "Chart event-marker label: autoscaling settings changed",
  },
  "metrics.eventAutoscalingDisabled": {
    message: "Escalado automático desactivado",
    description:
      "Chart event-marker label, Render's `P`: autoscaling was turned off (w37/033)",
  },
  "metrics.eventPlanChanged": {
    message: "Tipo de instancia modificado",
    description: "Chart event-marker label: the service's plan changed",
  },
  "metrics.databaseEventMarkersLabel": {
    message: "Eventos de la base de datos",
    description:
      "Accessible label for the event-marker strip above a Postgres's chart (w37/m969)",
  },
  "metrics.eventDatabaseCreated": {
    message: "Base de datos creada",
    description:
      "Postgres chart event-marker label, Render's: the database was created (w37/m969)",
  },
  "metrics.eventDatabaseAvailable": {
    message: "Base de datos disponible",
    description:
      "Postgres chart event-marker label, Render's: the database became available (w37/m969)",
  },
  "metrics.eventDatabaseUnavailable": {
    message: "Base de datos no disponible",
    description:
      "Postgres chart event-marker label, Render's: the database became unavailable (w37/m969)",
  },
  "metrics.eventDatabaseUnavailableOom": {
    message: "Base de datos no disponible (OOM)",
    description:
      "Postgres chart event-marker label, Render's: the database became unavailable because it ran out of memory (w37/m969)",
  },
  "metrics.eventDatabaseRestarted": {
    message: "Base de datos reiniciada",
    description:
      "Postgres chart event-marker label, Render's: the database was restarted (w37/m969)",
  },
  "metrics.eventDatabaseBackupStarted": {
    message: "Copia de seguridad iniciada",
    description:
      "Postgres chart event-marker label, Render's: a backup (export) started (w37/m969)",
  },
  "metrics.eventDatabaseBackupCompleted": {
    message: "Copia de seguridad completada",
    description:
      "Postgres chart event-marker label, Render's: a backup (export) completed (w37/m969)",
  },
  "metrics.eventDatabaseBackupFailed": {
    message: "Copia de seguridad fallida",
    description:
      "Postgres chart event-marker label, Render's: a backup (export) failed (w37/m969)",
  },
  "metrics.eventDatabaseRestored": {
    message: "Base de datos restaurada",
    description:
      "Postgres chart event-marker label, Render's: a restore into the database succeeded (w37/m969)",
  },
  "metrics.eventDatabaseRestoreFailed": {
    message: "Restauración de la base de datos fallida",
    description:
      "Postgres chart event-marker label, Render's: a restore into the database failed (w37/m969)",
  },
  "metrics.eventDatabaseWalArchiveFailed": {
    message: "Archivado de WAL de la base de datos fallido",
    description:
      "Postgres chart event-marker label, Render's: WAL stopped reaching the archive (w37/m969)",
  },
  "metrics.eventDatabasePitrCheckpointStarted": {
    message: "Punto de control de PITR iniciado",
    description:
      "Postgres chart event-marker label, Render's: a point-in-time-recovery checkpoint (base backup) started (w37/m969)",
  },
  "metrics.eventDatabasePitrCheckpointCompleted": {
    message: "Punto de control de PITR completado",
    description:
      "Postgres chart event-marker label, Render's: a point-in-time-recovery checkpoint completed (w37/m969)",
  },
  "metrics.eventDatabasePitrCheckpointFailed": {
    message: "Punto de control de PITR fallido",
    description:
      "Postgres chart event-marker label, Render's: a point-in-time-recovery checkpoint failed (w37/m969)",
  },
  "metrics.eventDatabaseUpgradeStarted": {
    message: "Actualización de la base de datos iniciada",
    description:
      "Postgres chart event-marker label, Render's: a major-version upgrade started (w37/m969)",
  },
  "metrics.eventDatabaseUpgradeSucceeded": {
    message: "Actualización de la base de datos completada",
    description:
      "Postgres chart event-marker label, Render's: a major-version upgrade succeeded (w37/m969)",
  },
  "metrics.eventDatabaseUpgradeFailed": {
    message: "Actualización de la base de datos fallida",
    description:
      "Postgres chart event-marker label, Render's: a major-version upgrade failed (w37/m969)",
  },
  "metrics.eventDatabaseHaStatusChanged": {
    message: "Estado de HA modificado",
    description:
      "Postgres chart event-marker label, Render's: high availability was turned on or off (w37/m969)",
  },
  "metrics.eventDatabaseFailoverStarted": {
    message: "Conmutación por error de HA iniciada",
    description:
      "Postgres chart event-marker label, Render's: an HA failover started, no new primary yet (w37/m969)",
  },
  "metrics.eventDatabaseFailoverCompleted": {
    message: "Conmutación por error de HA completada",
    description:
      "Postgres chart event-marker label, Render's: an HA failover completed, a standby became the primary (w37/m969)",
  },
  "metrics.eventDatabaseReadReplicasChanged": {
    message: "Réplicas de lectura modificadas",
    description:
      "Postgres chart event-marker label, Render's: the read replicas were changed (w37/m969)",
  },
  "metrics.eventDatabaseReadReplicaStale": {
    message: "Réplica de lectura de la base de datos desactualizada",
    description:
      "Postgres chart event-marker label, Render's: a read replica stopped syncing with its primary (w37/m969)",
  },
  "metrics.eventDatabasePlanChanged": {
    message: "Plan de la base de datos modificado",
    description:
      "Postgres chart event-marker label, Render's: the database's plan changed (w37/m969)",
  },
  "metrics.eventDatabaseDiskSizeChanged": {
    message: "Tamaño del disco modificado",
    description:
      "Postgres chart event-marker label, Render's: the database's disk was resized (w37/m969)",
  },
  "metrics.eventDatabaseDiskAutoscalingEnabled": {
    message: "Escalado automático del disco de la base de datos activado",
    description:
      "Postgres chart event-marker label, Render's: disk autoscaling was turned on (w37/m969)",
  },
  "metrics.eventDatabaseDiskAutoscalingDisabled": {
    message: "Escalado automático del disco de la base de datos desactivado",
    description:
      "Postgres chart event-marker label, Render's: disk autoscaling was turned off (w37/m969)",
  },
  "metrics.eventDatabaseDiskAutoscalingChanged": {
    message: "Escalado automático del disco modificado",
    description:
      "Postgres chart event-marker label, Render's events-picker name: disk autoscaling was turned on or off, an event that did not record which (w37/m969)",
  },
  "metrics.eventDatabaseConnectionPoolEnabled": {
    message: "Grupo de conexiones de la base de datos activado",
    description:
      "Postgres chart event-marker label, Render's: the connection pool was turned on (w37/m969)",
  },
  "metrics.eventDatabaseConnectionPoolDisabled": {
    message: "Grupo de conexiones de la base de datos desactivado",
    description:
      "Postgres chart event-marker label, Render's: the connection pool was turned off (w37/m969)",
  },
  "metrics.eventDatabaseConnectionPoolToggled": {
    message: "Grupo de conexiones alternado",
    description:
      "Postgres chart event-marker label, Render's events-picker name: the connection pool was turned on or off, an event that did not record which (w37/m969)",
  },
  "metrics.eventDatabaseCredentialsCreated": {
    message: "Credenciales de la base de datos creadas",
    description:
      "Postgres chart event-marker label, Render's: database credentials were created (w37/m969)",
  },
  "metrics.eventDatabaseCredentialsDeleted": {
    message: "Credenciales de la base de datos eliminadas",
    description:
      "Postgres chart event-marker label, Render's: database credentials were deleted (w37/m969)",
  },
  "metrics.eventDatabaseChanged": {
    message: "Base de datos modificada",
    description:
      "Postgres chart event-marker fallback label for an event without a type (w37/m969)",
  },
  "metrics.networkTitle": {
    message: "Métricas de red",
    description: "Network metrics card title",
  },
  "metrics.networkDescription": {
    message: "Agregado de todas las instancias",
    description: "Network metrics card description",
  },
  "metrics.totalRequests": {
    message: "Total de solicitudes",
    description: "Network metrics chart section title",
  },
  "metrics.totalRequestsSeries": {
    message: "Total de solicitudes",
    description:
      "Name of an ungrouped Total Requests series in its tooltip and in the legend under its bars, as Render names it (w2/100)",
  },
  "metrics.responseTimes": {
    message: "Tiempos de respuesta",
    description: "Network metrics chart section title",
  },
  "metrics.percentile": {
    message: "Percentil",
    description: "Response Times section control label",
  },
  "metrics.percentileAll": {
    message: "Todos",
    description:
      "Percentile dropdown option that overlays p50/p75/p90/p99 on one chart",
  },
  "metrics.requestsCount_one": {
    message: "{formatted} solicitud",
    description:
      "Aggregate request count beside the Total Requests section title (singular; {formatted} is the locale-formatted count)",
  },
  "metrics.requestsCount_many": {
    message: "{formatted} de solicitudes",
    description:
      "Aggregate request count beside the Total Requests section title (plural; {formatted} is the locale-formatted count)",
  },
  "metrics.requestsCount_other": {
    message: "{formatted} solicitudes",
    description:
      "Aggregate request count beside the Total Requests section title (plural; {formatted} is the locale-formatted count)",
  },
  "metrics.bandwidthResolution": {
    message: "Este gráfico muestra un punto de datos por hora.",
    description: "Resolution note below the Outbound Bandwidth chart",
  },
  "metrics.outboundBandwidth": {
    message: "Ancho de banda saliente",
    description: "Network metrics chart section title",
  },
  "metrics.trafficSourceHttp": {
    message: "Respuestas HTTP",
    description:
      "Outbound Bandwidth line and Usage this month row for HTTP responses to visitors, Render's traffic type http (w6/m868)",
  },
  "metrics.trafficSourceWebsocket": {
    message: "Respuestas WebSocket",
    description:
      "Outbound Bandwidth line for WebSocket responses, Render's traffic type websocket (w6/m868)",
  },
  "metrics.trafficSourceNat": {
    message: "Iniciado por el servicio",
    description:
      "Outbound Bandwidth line and Usage this month row for traffic the service starts itself to the internet (and all of a Postgres's or Key Value's), Render's traffic type nat (w6/m868)",
  },
  "metrics.trafficSourcePrivateLink": {
    message: "Iniciado por el servicio (Private Link)",
    description:
      "Usage this month row for traffic over a private link, Render's traffic type privatelink; bex has none, so it reads 0 (w6/m868)",
  },
  "metrics.usageThisMonth": {
    message: "Uso este mes",
    description:
      "Title of the box under the Outbound Bandwidth chart; the month's total sits beside it and each traffic type's figure under it (w6/m868)",
  },
  "metrics.usageWebsocket": {
    message: "Respuestas Websocket",
    description:
      "Usage this month row for WebSocket responses; Render spells it Websocket here and WebSocket on the chart (w6/m868)",
  },
  "metrics.monthToDateBandwidthError": {
    message:
      "No se pudo cargar el ancho de banda de este mes; prueba a actualizar",
    description:
      "Month-to-date bandwidth footer when the query failed with no value — distinct from a known zero and from the chart's bandwidthError (w4/090)",
  },
  "metrics.bandwidthDegraded": {
    message: "Datos parciales",
    description:
      "Badge on the Outbound Bandwidth chart when an egress source's health check failed inside the window (w1/m50)",
  },
  "metrics.bandwidthDegradedDetail": {
    message:
      "La fuente de salida {sources} no estuvo disponible durante parte de este intervalo, por lo que el ancho de banda podría estar subestimado.",
    description:
      "Tooltip expanding the Partial data badge; {sources} is the comma-joined raw source tokens (http/websocket/direct)",
  },
  "metrics.bandwidthError": {
    message: "No se pudo cargar el ancho de banda; prueba a actualizar",
    description:
      "Bandwidth chart body when the query itself failed (network/server error, not an empty window)",
  },
  "metrics.sourceNotConfigured": {
    message: "Fuente de métricas no configurada",
    description: "Shown when bex-api reports no metrics backend is wired up",
  },
  "metrics.chartError": {
    message: "No se pudo cargar esta métrica",
    description:
      "Shown when a metrics query fails with a real error (not a 503/no-data) — distinct from the empty 'No data in range' state (w9/m86)",
  },
  "metrics.chartThrottled": {
    message: "Poniéndose al día: el tráfico se limitó brevemente",
    description:
      "Cold-load state when a metrics read was shed (RATE_LIMITED / AUTH_OVERLOADED) with no cached series — transient, not 'metrics unavailable' (w4/m100)",
  },
  "metrics.chartStaleThrottled": {
    message:
      "Mostrando datos en caché; se actualizarán tras una breve limitación",
    description:
      "Warm-cache banner when a metrics refetch was throttled; cached series remain visible but must not read as current (w4/m100)",
  },
  "metrics.applicationTitle": {
    message: "Métricas de la aplicación",
    description: "Application metrics card title",
  },
  "metrics.freeUpgradeNotice": {
    message:
      "Mejora a cualquier plan de cómputo de pago para ver {link}, como el uso de memoria y de CPU.",
    description:
      "Banner on a Free service's greyed Application Metrics card (Render's words, w4/m728); {link} is a link whose text is metrics.freeUpgradeNoticeLink, to bex's metrics docs",
  },
  "metrics.freeUpgradeNoticeLink": {
    message: "las métricas de la aplicación",
    description:
      "Link text inside metrics.freeUpgradeNotice, opening bex's metrics docs (Render's words, w4/m728)",
  },
  "metrics.freeUpgradeAction": {
    message: "Mejorar plan",
    description:
      "Button on a Free service's Application Metrics banner that opens its Compute page (Render's words, w4/m728)",
  },
  "metrics.streamPrompt": {
    message:
      "¿Quieres enviar tus métricas a otra herramienta de observabilidad?",
    description:
      "Metrics pages of services, cron jobs, Postgres and Key Value (w6/m1100, Render's words): the dismissible banner above the charts and the centred line under them",
  },
  "metrics.streamPromptAction": {
    message: "Ver integraciones",
    description:
      "Metrics pages (w6/m1100, Render's words): link after metrics.streamPrompt to the Observability page's Metrics Stream section (Render's Integrations)",
  },
  "metrics.streamPromptDismiss": {
    message: "Descartar",
    description:
      "Metrics pages (w6/m1100): accessible label of the button that hides the metrics.streamPrompt banner on every Metrics page in this browser",
  },
  "metrics.freeUpgradeBadge": {
    message: "De pago",
    description:
      "Badge on a Free service's Application Metrics banner: the metrics need a paid compute plan (Render's PAID badge, w4/m728)",
  },
  "metrics.freeKeyValueNoDisk": {
    message:
      "Las instancias gratuitas de Key Value no persisten datos en disco",
    description:
      "Empty-chart message in place of Disk Activity for an in-memory Free Key Value instance (Render's words, w5/m855)",
  },
  "metrics.freeKeyValueDiskUpgradeNotice": {
    message:
      "Mejora a un plan de cómputo de pago para desbloquear esta función.",
    description:
      "Paywall footer message beneath an in-memory Free Key Value's Disk Activity section, beside the Paid badge and Upgrade button (Render's words, w5/m855)",
  },
  "metrics.limitLink": {
    message: "Límite",
    description:
      "Link to the Compute page on the Memory/CPU chart headers, followed by the limit value when configured",
  },
  "metrics.manageScaling": {
    message: "Gestionar escalado",
    description:
      "Link to the Compute page's Manual Scaling section on the Total Instances chart header",
  },
  "metrics.noLimitConfigured": {
    message: "Sin límite configurado: el porcentaje no está definido",
    description:
      "Shown instead of a percentage chart when the App's pods declare no resource limit",
  },
  "metrics.limitsVary": {
    message: "Los límites varían",
    description:
      "Memory/CPU chart header annotation when the selected replicas declare different limits — each replica is percentized against its own limit, so no single limit value applies",
  },
  "metrics.percentageUnavailable": {
    message:
      "Porcentajes no disponibles: no hay un límite fiable para este intervalo",
    description:
      "Shown instead of a percentage chart when usage samples exist but every denominator was missing, zero, or otherwise untrustworthy (deleted pods, predated limit history, a mid-window rollout gap) — distinct from no usage samples or a source failure",
  },
  "metrics.targetLabel": {
    message: "Objetivo {value}",
    description:
      "Autoscale-target annotation on the Memory/CPU chart headers (percentage mode only), e.g. 'Target 70%'",
  },
  "metrics.diskTitle": {
    message: "Disco",
    description: "Datastore metrics panel: disk usage chart section title",
  },
  "metrics.diskCapacityLabel": {
    message: "Capacidad {value}",
    description:
      "Disk usage chart header annotation showing the datastore's billed/provisioned disk size",
  },
  "metrics.connectionsTitle": {
    message: "Conexiones activas",
    description:
      "Datastore metrics panel: active-connections chart section title (Postgres client connections; Key Value connected clients), as Render titles both",
  },
  "metrics.memoryTitle": {
    message: "Memoria",
    description:
      "Datastore metrics panel: memory chart section title (Postgres container memory; Key Value used memory)",
  },
  "metrics.datastoreCpuTitle": {
    message: "CPU",
    description: "Datastore metrics panel: CPU usage chart section title",
  },
  "metrics.datastoreLimitLabel": {
    message: "Límite {value}",
    description:
      "Datastore CPU/memory/connections chart header annotation showing the instance's configured limit (a Key Value's connection limit is its plan's)",
  },
  "metrics.replicationReplayLine": {
    message: "{replica}: retraso de reproducción",
    description: "Replica replay lag tooltip",
  },
  "metrics.replicationApplyLine": {
    message: "{replica}: retraso de aplicación",
    description: "Replica apply lag tooltip",
  },
  "metrics.replicationLagApplyHint": {
    message:
      "El retraso de aplicación puede indicar que las consultas en una réplica demoran la replicación.",
    description: "Replication Lag chart explanation",
  },
  "metrics.replicationSlotLagTitle": {
    message: "Retraso de las ranuras de replicación",
    description: "Title of the Postgres replication slot lag chart",
  },
  "metrics.replicationSlotLagDescription": {
    message:
      "Bytes de WAL que cada cliente de replicación lógica aún no ha confirmado. Un aumento sostenido puede indicar un cliente bloqueado o desconectado.",
    description: "Explains lag for logical replication slots",
  },
  "metrics.replicationSlotRetainedWalTitle": {
    message: "WAL retenido por las ranuras de replicación",
    description: "Title of the Postgres replication slot retained WAL chart",
  },
  "metrics.replicationSlotRetainedWalDescription": {
    message:
      "Bytes de WAL que se conservan en disco para cada ranura de replicación lógica. Una ranura puede quedar invalidada si supera su límite de WAL.",
    description: "Explains retained WAL for logical replication slots",
  },
  "metrics.noLogicalReplicationSlots": {
    message: "No hay ranuras de replicación lógica.",
    description: "Empty state on the logical replication slot charts",
  },
  "metrics.transactionExhaustionTitle": {
    message: "Agotamiento de ID de transacción",
    description: "Title of the Postgres transaction exhaustion chart",
  },
  "metrics.transactionExhaustionDescription": {
    message:
      "Proximidad al desbordamiento de los ID de transacción. Postgres congela filas antiguas para recuperar ID. El vacuum forzado empieza al 10% de forma predeterminada y las escrituras se detienen al 100%.",
    description: "Explains the exhaustion percentage and its effect on writes",
  },
  "metrics.forcedVacuum": {
    message: "Vacuum forzado",
    description: "Name of the forced vacuum threshold series",
  },
  "metrics.forcedVacuumValue": {
    message: "Vacuum forzado {value}",
    description: "Exhaustion chart subtitle, with a localized percentage",
  },
  "metrics.databaseSizeTitle": {
    message: "Tamaño de la base de datos",
    description: "Title of the Postgres database size chart",
  },
  "metrics.databaseIndexesLine": {
    message: "Índices de {database}",
    description: "Tooltip label for a database's index-size series",
  },
  "metrics.databaseChartPicker": {
    message: "Gráficos",
    description: "Button to pick the visible Postgres metrics charts",
  },
  "metrics.databaseChartSearch": {
    message: "Buscar gráficos",
    description: "Search field in the Postgres chart picker",
  },
  "metrics.databaseChartSearchEmpty": {
    message: "No hay gráficos que coincidan.",
    description: "Shown when no chart matches the search",
  },
  "metrics.replicationLagTitle": {
    message: "Retraso de replicación",
    description:
      "Datastore metrics panel: Postgres replication-lag chart section title",
  },
  "metrics.diskActivityTitle": {
    message: "Actividad de disco",
    description:
      "Datastore metrics panel: Render's Disk Activity chart title — bytes read from and written to the data volume per bucket (Postgres, Key Value, a service's disk; w7/m430)",
  },
  "metrics.diskOperationsTitle": {
    message: "Operaciones de disco",
    description:
      "Datastore metrics panel: Render's Disk Operations chart title — read and write operations on the data volume per bucket (Postgres, a service's disk; w7/m430)",
  },
  "metrics.networkActivityTitle": {
    message: "Actividad de red",
    description:
      "Datastore metrics panel: Render's Network Activity chart title — bytes a Postgres read from and wrote to the network per bucket (w7/m430)",
  },
  "metrics.transactionVolumeTitle": {
    message: "Volumen de transacciones",
    description:
      "Datastore metrics panel: Render's Transaction Volume chart title — transactions a Postgres executed per bucket (w7/m430)",
  },
  "metrics.lockDelayedQueriesTitle": {
    message: "Consultas retrasadas por bloqueos",
    description:
      "Datastore metrics panel: Render's Lock-Delayed Queries chart title — completed queries that waited a second or more on a lock (w7/m430)",
  },
  "metrics.queriesDelayedSeries": {
    message: "Consultas retrasadas",
    description:
      "Name of the Lock-Delayed Queries series (queries a lock delayed) in its tooltip and in the legend under its bars, as Render names it (w2/100)",
  },
  "metrics.totalTimeDelayedSeries": {
    message: "Tiempo total de retraso (s)",
    description:
      "Name of the Lock-Delayed Queries series that adds up the seconds the delayed queries waited on a lock, in its tooltip and in the legend under its bars, as Render names it; (s) is the unit, seconds (w2/104)",
  },
  "metrics.legendShowMore": {
    message: "Mostrar {count} más",
    description:
      "Link after the 25th entry of a bar chart's legend, as Render's: shows the rest; count is how many are hidden (w2/103)",
  },
  "metrics.legendShowLess": {
    message: "Mostrar menos",
    description:
      "Link at the end of an opened bar chart legend of more than 25 entries, as Render's: hides all but the first 25 again (w2/103)",
  },
  "metrics.readThroughput": {
    message: "Rendimiento de lectura",
    description:
      "Name of the read series of Disk Activity and Network Activity (bytes read or received), as Render names it (w2/103)",
  },
  "metrics.writeThroughput": {
    message: "Rendimiento de escritura",
    description:
      "Name of the write series of Disk Activity and Network Activity (bytes written or sent), as Render names it (w2/103)",
  },
  "metrics.readOperations": {
    message: "Operaciones de lectura",
    description:
      "Name of the read series of Disk Operations in its tooltip and legend, as Render names it (w2/103)",
  },
  "metrics.writeOperations": {
    message: "Operaciones de escritura",
    description:
      "Name of the write series of Disk Operations in its tooltip and legend, as Render names it (w2/103)",
  },
  "metrics.seriesInstanceLine": {
    message: "{instance} · {line}",
    description:
      "Name of a datastore chart's line when it has several instances: the instance id, then the line's name such as Working set or Read throughput (w6/m871, w2/103)",
  },
  "metrics.memoryWorkingSet": {
    message: "Conjunto de trabajo",
    description:
      "Datastore Memory chart: Render's name for the working-set line (w6/m871)",
  },
  "metrics.memoryRss": {
    message: "Tamaño del conjunto residente (RSS)",
    description:
      "Datastore Memory chart: Render's name for the resident-set line (w6/m871)",
  },
  "metrics.memoryPageCache": {
    message: "Caché de páginas",
    description:
      "Datastore Memory chart: Render's name for the page-cache line (w6/m871)",
  },
  "metrics.replicaSelectLabel": {
    message: "Primaria o réplica de lectura",
    description:
      "Datastore Metrics toolbar: accessible label of the select choosing the Postgres or one of its read replicas (w6/m871)",
  },
  "metrics.replicaPrimary": {
    message: "Primaria",
    description:
      "Datastore Metrics toolbar: the select's option reading the Postgres itself, not a read replica (w6/m871)",
  },
  "metrics.replicaOption": {
    message: "Réplica de lectura {name}",
    description:
      "Datastore Metrics toolbar: the select's option reading one read replica's metrics; name is the replica's name (w6/m871)",
  },
  "metrics.lockDelayedStoreUnavailable": {
    message:
      "Las consultas retrasadas por bloqueos requieren el almacén de logs",
    description:
      "Shown instead of the Lock-Delayed Queries chart on a deployment with no durable log store (503): the count comes from Postgres log lines",
  },
  "metrics.datastoreMetricsTitle": {
    message: "Métricas",
    description: "Database/Key Value detail page metrics panel card title",
  },
  "metrics.datastoreMetricsDescription": {
    message: "Uso de recursos en directo de esta instancia",
    description:
      "Database/Key Value detail page metrics panel card description",
  },
  "metrics.statusCode": {
    message: "Código de estado",
    description: "Toolbar filter label for HTTP status code",
  },
  "metrics.statusCodeAll": {
    message: "Todos",
    description: "Status-code filter option meaning no filtering",
  },
  "metrics.host": {
    message: "Host",
    description: "Network-card filter label for the request Host",
  },
  "metrics.hostAll": {
    message: "Todos",
    description: "Host filter option meaning no filtering",
  },
  "metrics.path": {
    message: "Ruta",
    description: "Network-card filter label for the request Path",
  },
  "metrics.statusCodeSearch": {
    message: "Buscar códigos de estado",
    description: "Placeholder of the Status Code filter's search box (w6/m870)",
  },
  "metrics.statusCodeMostCommon": {
    message: "Más comunes",
    description:
      "Caption over the Status Code filter's options, Render's (w6/m870)",
  },
  "metrics.hostSearch": {
    message: "Buscar hosts",
    description: "Placeholder of the Host filter's search box (w6/m870)",
  },
  "metrics.pathAll": {
    message: "Todas",
    description: "Path filter button value while no path is picked (w6/m870)",
  },
  "metrics.pathNoRecent": {
    message: "No hay búsquedas recientes",
    description:
      "What the Path filter's menu says with no recent or suggested path to list (w6/m870)",
  },
  "metrics.filterNoResults": {
    message: "Sin resultados",
    description:
      "A Network-card filter menu with nothing matching its search box (w6/m870)",
  },
  "metrics.filtersReset": {
    message: "Restablecer",
    description:
      "Button clearing the Status Code, Host and Path filters at once (w6/m870)",
  },
  "metrics.emptyNewServiceTitle": {
    message: "No hay actividad para mostrar",
    description:
      "A service Metrics chart with no data when the service was created under 30 minutes ago, Render's (w6/m870)",
  },
  "metrics.emptyNewServiceBody": {
    message: "La nueva actividad que coincida con tus filtros aparecerá aquí.",
    description: "Line under metrics.emptyNewServiceTitle (w6/m870)",
  },
  "metrics.emptySuspended": {
    message: "Las métricas no están disponibles para los servicios suspendidos",
    description:
      "A service Metrics chart with no data while the service is manually suspended, Render's (w6/m870)",
  },
  "metrics.hostPathStoreUnavailable": {
    message:
      "Los filtros de host y ruta, y el desglose por host, requieren el almacén de logs",
    description:
      "Per-section state when a host/path-filtered or host-grouped request metric hits a deployment with no durable log store (503) — served from the request-log store (Loki), unavailable here",
  },
  "metrics.groupBy": {
    message: "Agrupar por",
    description: "Total Requests chart control label",
  },
  "metrics.groupByAllRequests": {
    message: "Todas las solicitudes",
    description: "Group-by option: one aggregate series",
  },
  "metrics.groupByStatus": {
    message: "Código de estado",
    description: "Group-by option: one series per HTTP status code",
  },
  "metrics.groupByMethod": {
    message: "Método",
    description: "Group-by option: one series per HTTP method",
  },
  "metrics.groupByHost": {
    message: "Host",
    description: "Group-by option: one series per request host",
  },
  "metrics.memory": {
    message: "Memoria",
    description: "Application metrics stat tile label",
  },
  "metrics.cpu": {
    message: "CPU",
    description: "Application metrics stat tile label",
  },
  "metrics.totalInstances": {
    message: "Total de instancias",
    description: "Application metrics stat tile label",
  },
  "metrics.filterPercentage": {
    message: "Porcentaje",
    description: "Metrics filter tab: show values as a percentage",
  },
  "metrics.filterTotal": {
    message: "Total",
    description: "Metrics filter tab: show values as an absolute total",
  },
  "metrics.instanceFilter": {
    message: "Instancias",
    description: "Application metrics instance multi-select label",
  },
  "metrics.instanceFilterAll": {
    message: "Todas",
    description:
      "Instances filter trigger's value when no instance is picked (every instance is shown)",
  },
  "metrics.instanceShowAll": {
    message: "Mostrar todas",
    description:
      "Explicit action that clears the retained instance selection back to all instances (w5/m91)",
  },
  "metrics.instanceUnavailableSuffix": {
    message: " (no disponible)",
    description:
      "Suffix appended to a retained instance option that is no longer in the window or discovery (w5/m91)",
  },
  "metrics.instancesUnavailable_one": {
    message:
      "{count} instancia seleccionada no está disponible en este intervalo",
    description:
      "Note when one retained instance selection has no samples in the window (singular; w5/m91)",
  },
  "metrics.instancesUnavailable_many": {
    message:
      "{count} de instancias seleccionadas no están disponibles en este intervalo",
    description:
      "Note when retained instance selections have no samples in the window (plural; w5/m91)",
  },
  "metrics.instancesUnavailable_other": {
    message:
      "{count} instancias seleccionadas no están disponibles en este intervalo",
    description:
      "Note when retained instance selections have no samples in the window (plural; w5/m91)",
  },
  "metrics.noDataForSelection": {
    message: "Sin datos para las instancias seleccionadas en este intervalo",
    description:
      "Empty-result copy when an explicit instance filter yields no samples — distinct from query errors (w5/m91)",
  },
  "metrics.aggregateFilter": {
    message: "Agregación",
    description: "Application metrics replica aggregation control",
  },
  "metrics.aggregateRaw": {
    message: "Sin procesar",
    description: "Show one series per selected instance",
  },
  "metrics.aggregateMin": {
    message: "Mín.",
    description: "Minimum across selected replicas at each timestamp",
  },
  "metrics.aggregateMax": {
    message: "Máx.",
    description: "Maximum across selected replicas at each timestamp",
  },
  "metrics.aggregateAvg": {
    message: "Prom.",
    description: "Average across selected replicas at each timestamp",
  },
  "metrics.rangeLast30Minutes": {
    message: "Últimos 30 minutos",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLastHour": {
    message: "Última hora",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast4Hours": {
    message: "Últimas 4 horas",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast12Hours": {
    message: "Últimas 12 horas",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast24Hours": {
    message: "Últimas 24 horas",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast2Days": {
    message: "Últimos 2 días",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast7Days": {
    message: "Últimos 7 días",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast14Days": {
    message: "Últimos 14 días",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast30Days": {
    message: "Últimos 30 días",
    description:
      "Metrics time-range filter option (w5/m56; Render plan-gates it)",
  },
  "metrics.rangeCustom": {
    message: "Personalizado…",
    description: "Time-range dropdown option that opens the start/end picker",
  },
  "metrics.rangeCustomEdit": {
    message: "Editar intervalo personalizado",
    description:
      "Button beside the time-range dropdown that reopens the picker for the active custom range",
  },
  "metrics.rangeCustomTitle": {
    message: "Intervalo personalizado",
    description: "Custom time-range picker dialog title",
  },
  "metrics.rangeCustomDescription": {
    message:
      "Elige un inicio y un fin absolutos. No se admiten intervalos de más de 30 días.",
    description: "Custom time-range picker dialog description",
  },
  "metrics.rangeCustomStart": {
    message: "Inicio",
    description: "Custom range start datetime field label",
  },
  "metrics.rangeCustomEnd": {
    message: "Fin",
    description: "Custom range end datetime field label",
  },
  "metrics.rangeCustomApply": {
    message: "Aplicar",
    description: "Custom range apply button",
  },
  "metrics.rangeCustomCancel": {
    message: "Cancelar",
    description: "Custom range cancel button",
  },
  "metrics.openInLogs": {
    message: "Abrir en logs",
    description:
      "Metrics pages (w4/818, Render's words): link in the Custom time range dialog of a service's, Postgres's or Key Value's Metrics, opening its Logs page on the same window in a new tab",
  },
  "metrics.rangeCustomErrorOrder": {
    message: "El fin debe ser posterior al inicio.",
    description: "Custom range validation: end not after start",
  },
  "metrics.rangeCustomErrorTooLong": {
    message: "Elige un intervalo de 30 días o menos.",
    description: "Custom range validation: window exceeds the max query window",
  },
  "metrics.rangeCustomErrorTooEarly": {
    message: "El rango debe empezar el {date} o después.",
    description:
      "Custom range validation: the start is before the oldest instant the range may reach (e.g. a log plan's retention)",
  },
  "metrics.retentionWindow_one": {
    message: "Las métricas se conservan {count} día en el plan {plan}.",
    description:
      "Metrics range picker hint: how many days the workspace plan keeps metrics (w7/m427, from bex-api metricsRetention)",
  },
  "metrics.retentionWindow_many": {
    message: "Las métricas se conservan {count} de días en el plan {plan}.",
    description:
      "Metrics range picker hint: how many days the workspace plan keeps metrics (w7/m427, from bex-api metricsRetention)",
  },
  "metrics.retentionWindow_other": {
    message: "Las métricas se conservan {count} días en el plan {plan}.",
    description:
      "Metrics range picker hint: how many days the workspace plan keeps metrics (w7/m427, from bex-api metricsRetention)",
  },
  "metrics.retentionUpgrade_one": {
    message: "El plan {plan} las conserva {count} día.",
    description:
      "Metrics range picker hint: a plan that keeps metrics longer, and its days; one sentence per longer window (w7/m427)",
  },
  "metrics.retentionUpgrade_many": {
    message: "El plan {plan} las conserva {count} de días.",
    description:
      "Metrics range picker hint: a plan that keeps metrics longer, and its days; one sentence per longer window (w7/m427)",
  },
  "metrics.retentionUpgrade_other": {
    message: "El plan {plan} las conserva {count} días.",
    description:
      "Metrics range picker hint: a plan that keeps metrics longer, and its days; one sentence per longer window (w7/m427)",
  },
  "metrics.rangeLabel": {
    message: "Intervalo de tiempo",
    description: "Accessible label for the time-range dropdown",
  },
  "metrics.latencyPlanRequired": {
    message:
      "Las métricas de latencia de respuesta requieren el plan Pro o superior. Este espacio de trabajo tiene el plan Hobby.",
    description:
      "Response Times section on a Hobby workspace (PLAN_FEATURE_REQUIRED, w8/m138)",
  },
  "metrics.proPlanRequired": {
    message: "Requiere el plan Pro o superior.",
    description:
      "Tooltip on the Metrics page's disabled Host and Path filters and Group by Host option below the Pro plan, Render's words (w37/m924); followed by the metrics.proPlanUpgrade link",
  },
  "metrics.proPlanUpgrade": {
    message: "Mejora tu plan",
    description:
      "Link after metrics.proPlanRequired in the tooltip of a Metrics control the plan does not include; opens the plan page (Render's words, w37/m924)",
  },
  "metrics.requestFiltersPlanRequired": {
    message:
      "Los filtros de host y ruta, y el desglose por host, requieren el plan Pro o superior. Este espacio de trabajo tiene el plan Hobby.",
    description:
      "Total Requests section when bex-api refuses a host or path filter or the host breakdown below Pro (PLAN_FEATURE_REQUIRED requestFilters, w37/m924)",
  },
  "metrics.serviceMetricsTitle": {
    message: "Métricas de servicios",
    description:
      "A project's Service Metrics view type: New View's menu, a new view's name and its page title (w3/m508)",
  },
  "metrics.missingViewToast": {
    message:
      "No se pudo cargar esa búsqueda guardada. Se muestran los filtros predeterminados.",
    description:
      "Info toast on a Service Metrics page whose savedSearchId names no view it could load: the page opens on the default filters (Render's words, w2/086)",
  },
  "metrics.groupByResource": {
    message: "Recurso",
    description:
      "Total Requests Group by option on a project Service Metrics view: one line per resource (Render's RESOURCE, w3/m508)",
  },
  "metrics.diskUsageTitle": {
    message: "Uso de disco",
    description:
      "The Disk Usage chart's title in Application Metrics and Postgres Metrics on the project Service Metrics page (w2/m853) and on a service's Metrics page with a disk (w6/m870), as Render titles it",
  },
  "metrics.postgresMetricsTitle": {
    message: "Métricas de Postgres",
    description:
      "Project Service Metrics page: the Postgres section's title, as Render titles it (w2/m853)",
  },
  "metrics.keyValueMetricsTitle": {
    message: "Métricas de Key Value",
    description:
      "Project Service Metrics page: the Key Value section's title, as Render titles it (w2/m853); Key Value is the product name",
  },
  "metrics.projectEnvironment": {
    message: "Entorno",
    description:
      "Toolbar select on a project's Service Metrics page: the environment every chart reads (Render's Environment, w2/m854)",
  },
  "metrics.projectResourceType": {
    message: "Tipo de recurso",
    description:
      "Toolbar multi-select on a project's Service Metrics page: the resource types the sections read (Render's Resource type, w2/m854)",
  },
  "metrics.projectResourceTypeFilter": {
    message: "Filtrar",
    description:
      "Placeholder of the Filter box atop the Resource type menu on a project's Service Metrics page (Render's Filter, w2/090)",
  },
  "metrics.projectFilterAll": {
    message: "Todos",
    description:
      "Value of the Environment and Resource type controls when none is picked (Render's All, w2/m854)",
  },
  "metrics.projectAggregationNone": {
    message: "Ninguna",
    description:
      "Aggregation option on Application Metrics: each instance its own series (Render's None, w2/m854)",
  },
  "metrics.projectAggregationAverage": {
    message: "Promedio",
    description:
      "Aggregation option on Application Metrics: a resource's instances averaged (Render's Average, w2/m854)",
  },
  "metrics.projectNothingToChartTitle": {
    message: "Todavía no hay nada que graficar",
    description:
      "Project Service Metrics page for a project with no service, cron job or data store (Render's words, w2/m854)",
  },
  "metrics.projectNothingToChartBody": {
    message:
      "Este proyecto aún no tiene servicios, cron jobs ni almacenes de datos. Las métricas aparecerán aquí cuando agregues uno.",
    description:
      "Body of the Nothing to chart yet state (Render's words, w2/m854)",
  },
  "metrics.projectNoMatchTitle": {
    message: "Ningún recurso coincide con los filtros",
    description:
      "Project Service Metrics page when the Resource type control keeps no section (Render's words, w2/m854)",
  },
  "metrics.projectNoMatchBody": {
    message:
      "Este proyecto no tiene recursos de los tipos seleccionados. Restablece los filtros para graficar todo el proyecto.",
    description:
      "Body of the No resources match the filters state (Render's words, w2/m854)",
  },
  "metrics.projectNoMetricsTitle": {
    message: "Todavía no hay métricas",
    description:
      "Project Service Metrics page when every chart answered with no data (Render's words, w2/m854)",
  },
  "metrics.projectNoMetricsBody": {
    message:
      "Ningún recurso de este proyecto ha informado métricas para el rango de tiempo y los filtros seleccionados. Si todo se acaba de crear, los datos suelen aparecer poco después de que un recurso empieza a ejecutarse; si no, prueba a restablecer los filtros abajo.",
    description:
      "Body of the No metrics yet state; its button resets the filters (Render's words, w2/m854)",
  },
  "metrics.projectBackToProject": {
    message: "Volver al proyecto",
    description:
      "Button back to the project's overview from an empty or refused Service Metrics page (Render's words, w2/m854)",
  },
  "metrics.projectResetFilters": {
    message: "Restablecer filtros",
    description:
      "Button that returns the Service Metrics page's controls to their defaults (Render's words, w2/m854)",
  },
  "metrics.projectUnavailableTitle": {
    message: "Las métricas no están disponibles para este proyecto",
    description:
      "Title when a project's metrics are refused for too many resources (Render's words, w2/m854)",
  },
  "metrics.projectTooManyResourcesBody": {
    message:
      "Este proyecto todavía tiene demasiados recursos para que las métricas los cubran en una sola vista.",
    description:
      "Body when a project has more resources than one metrics read covers (Render's too_many_resources, w2/m854)",
  },
  "metrics.viewActionsFor": {
    message: "Ver acciones para {instance}",
    description:
      "Tooltip hint at the bottom of a Memory or CPU chart when hovering an instance's series (w4/717; Render's 'View actions for <slug>')",
  },
  "metrics.instanceActionsMenu": {
    message: "Acciones para la instancia {instance}",
    description:
      "Accessible name of the instance action card on Memory and CPU charts (w4/717)",
  },
  "metrics.filterToInstance": {
    message: "Filtrar por instancia",
    description:
      "Chart instance menu item: filters the Application Metrics card to this instance (w4/717; Render's 'Filter to instance')",
  },
  "metrics.resetInstanceFilter": {
    message: "Restablecer filtro de instancia",
    description:
      "Chart instance menu item: removes this instance from the card's Instances filter (w4/717; Render's 'Reset instance filter')",
  },
  "metrics.viewInstanceLogs": {
    message: "Ver logs de la instancia",
    description:
      "Chart instance menu item: opens the service's Logs tab filtered to this instance in a new tab (w4/717; Render's 'View instance logs')",
  },
  "metrics.copyInstanceId": {
    message: "Copiar ID de instancia",
    description:
      "Chart instance menu item: copies the instance's full ID to the clipboard (w4/717; Render's 'Copy instance ID')",
  },
  "metrics.instanceIdCopied": {
    message: "ID de instancia copiado",
    description:
      "Toast after Copy instance ID wrote the instance ID to the clipboard (w4/717)",
  },
  "metrics.instanceIdCopyFailed": {
    message: "No se pudo copiar el ID de la instancia",
    description: "Toast when the clipboard refused Copy instance ID (w4/717)",
  },
  "metrics.databaseEventGroup.databaseStatus": {
    message: "Estado de la base de datos",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007)",
  },
  "metrics.databaseEventGroup.backups": {
    message: "Copias de seguridad",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007)",
  },
  "metrics.databaseEventGroup.pitr": {
    message: "PITR",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007); PITR is point-in-time recovery",
  },
  "metrics.databaseEventGroup.upgrades": {
    message: "Actualizaciones",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007)",
  },
  "metrics.databaseEventGroup.highAvailability": {
    message: "Alta disponibilidad",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007)",
  },
  "metrics.databaseEventGroup.maintenance": {
    message: "Mantenimiento",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007)",
  },
  "metrics.databaseEventGroup.configuration": {
    message: "Configuración",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseAvailable": {
    message: "Base de datos disponible",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.SuspenderRemoved": {
    message: "Base de datos reanudada",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.SuspenderAdded": {
    message: "Base de datos suspendida",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseCreated": {
    message: "Base de datos creada",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseRestarted": {
    message: "Base de datos reiniciada",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseUnavailable": {
    message: "Base de datos no disponible",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseBackupStarted": {
    message: "Copia de seguridad iniciada",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseBackupCompleted": {
    message: "Copia de seguridad completada",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseBackupFailed": {
    message: "Copia de seguridad fallida",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseRestoreSucceeded": {
    message: "Restauración correcta",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseRestoreFailed": {
    message: "Restauración fallida",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseWalArchiveFailed": {
    message: "Archivado de WAL fallido",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabasePitrCheckpointStarted": {
    message: "Punto de control de PITR iniciado",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabasePitrCheckpointCompleted": {
    message: "Punto de control de PITR completado",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabasePitrCheckpointFailed": {
    message: "Punto de control de PITR fallido",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseUpgradeStarted": {
    message: "Actualización iniciada",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseUpgradeSucceeded": {
    message: "Actualización correcta",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseUpgradeFailed": {
    message: "Actualización fallida",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseClusterLeaderChanged": {
    message: "Conmutación por error de HA",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseHAStatusChanged": {
    message: "Estado de HA modificado",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseReadReplicaStale": {
    message: "Réplica de lectura desactualizada",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.ReadReplicasChanged": {
    message: "Réplicas de lectura modificadas",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.MaintenanceStarted": {
    message: "Mantenimiento iniciado",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.MaintenanceEnded": {
    message: "Mantenimiento finalizado",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseConnectionPoolChanged": {
    message: "Grupo de conexiones modificado",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseConnectionPoolEnabledChanged": {
    message: "Grupo de conexiones alternado",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseCredentialsCreated": {
    message: "Credenciales creadas",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseCredentialsDeleted": {
    message: "Credenciales eliminadas",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseDiskAutoscalingEnabledChanged": {
    message: "Escalado automático del disco modificado",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseDiskSizeGiBChanged": {
    message: "Tamaño del disco modificado",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseParameterOverridesChanged": {
    message: "Anulaciones de parámetros modificadas",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabasePlanChanged": {
    message: "Plan modificado",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.eventsPicker": {
    message: "Eventos",
    description:
      "Metrics toolbar button opening the events picker, beside the count of picked event types (Render's wording, w37/m1007)",
  },
  "metrics.eventsPickerSearch": {
    message: "Buscar eventos",
    description:
      "Search box of the Metrics events picker (Render's wording, w37/m1007)",
  },
  "metrics.eventsPickerHideGroup": {
    message: "Ocultar elementos de {group}",
    description:
      "Accessible label of the button collapsing a group of the Metrics events picker; group is the group's name (Render's wording, w37/m1007)",
  },
  "metrics.eventsPickerShowGroup": {
    message: "Mostrar elementos de {group}",
    description:
      "Accessible label of the button expanding a collapsed group of the Metrics events picker; group is the group's name (Render's wording, w37/m1007)",
  },
  "metrics.eventsPickerNoMatches": {
    message: "No hay resultados coincidentes.",
    description:
      "The Metrics events picker when its search matches no event type (Render's wording, w37/m1007)",
  },
  "metrics.eventsPickerResetSearch": {
    message: "Restablecer búsqueda",
    description:
      "Link clearing the Metrics events picker's search when it matches nothing (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineShow": {
    message: "Mostrar cronología de eventos",
    description:
      "Tooltip and accessible label of the Metrics toolbar toggle while the event timeline is hidden (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineHide": {
    message: "Ocultar cronología de eventos",
    description:
      "Tooltip and accessible label of the Metrics toolbar toggle while the event timeline shows (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineCollapse": {
    message: "Contraer cronología",
    description:
      "Accessible label of the button closing the event timeline's small-screen overlay (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.30m": {
    message: "Ha habido calma en los últimos 30 min.",
    description:
      "The event timeline's empty state under No events, for the last 30 min range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.1h": {
    message: "Ha habido calma en la última hora.",
    description:
      "The event timeline's empty state under No events, for the last hour range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.4h": {
    message: "Ha habido calma en las últimas 4 horas.",
    description:
      "The event timeline's empty state under No events, for the last 4 hours range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.12h": {
    message: "Ha habido calma en las últimas 12 horas.",
    description:
      "The event timeline's empty state under No events, for the last 12 hours range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.24h": {
    message: "Ha habido calma en las últimas 24 horas.",
    description:
      "The event timeline's empty state under No events, for the last 24 hours range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.2d": {
    message: "Ha habido calma en los últimos 2 días.",
    description:
      "The event timeline's empty state under No events, for the last 2 days range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.7d": {
    message: "Ha habido calma en los últimos 7 días.",
    description:
      "The event timeline's empty state under No events, for the last 7 days range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.14d": {
    message: "Ha habido calma en los últimos 14 días.",
    description:
      "The event timeline's empty state under No events, for the last 14 days range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.30d": {
    message: "Ha habido calma en los últimos 30 días.",
    description:
      "The event timeline's empty state under No events, for the last 30 days range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.custom": {
    message: "Ha habido calma en este intervalo de tiempo.",
    description:
      "The event timeline's empty state under No events, for a custom range (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineResetFilters": {
    message: "Restablecer filtros",
    description:
      "Link under the event timeline's empty state while the events picker picks nothing: picks every event type again (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineOlderNotLoaded": {
    message: "Eventos más antiguos no cargados",
    description:
      "Event timeline title when the 2,000 loaded events hold none of the window's older part (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineLoadedFrom": {
    message: "Los eventos cargados empiezan el {time}.",
    description:
      "Event timeline line under Older events not loaded; time is the oldest loaded event's date and time (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineBeforeNotLoaded": {
    message: "Los eventos anteriores a {time} no están cargados.",
    description:
      "Line closing an event timeline the 2,000-event cap cut short; time is the oldest loaded event's date and time (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailFrom": {
    message: "De",
    description:
      "Label of a selected database event's detail in the event timeline: the plan before the change (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailTo": {
    message: "A",
    description:
      "Label of a selected database event's detail in the event timeline: the plan after the change (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailUpdatePlan": {
    message: "Actualizar plan de cómputo",
    description:
      "Action on a selected plan change in the event timeline when the database is still on that plan: opens its plan page in a new tab (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailReason": {
    message: "Motivo",
    description:
      "Label of a selected database event's detail in the event timeline: why it happened (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailDatabaseOom": {
    message: "La base de datos se quedó sin memoria.",
    description:
      "The Reason of a selected database outage the database's running out of memory caused (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailTrigger": {
    message: "Desencadenante",
    description:
      "Label of a selected database event's detail in the event timeline: who or what started it (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailRestartedByYou": {
    message: "Reiniciada por ti",
    description:
      "The Trigger of a database restart the viewer made (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailRestartedBy": {
    message: "Reiniciada por {user}",
    description:
      "The Trigger of a database restart another member made; user is their email (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailStartedByYou": {
    message: "Iniciada por ti",
    description:
      "The Trigger of a database upgrade the viewer started (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailStartedBy": {
    message: "Iniciada por {user}",
    description:
      "The Trigger of a database upgrade or backup another member started; user is their email (Render's wording, w37/m1007, w37/m1114)",
  },
  "metrics.eventDetailChangedByYou": {
    message: "Cambiado por ti",
    description:
      "The Trigger of a database HA status change the viewer made (Render's wording, w37/m1114)",
  },
  "metrics.eventDetailChangedBy": {
    message: "Cambiado por {user}",
    description:
      "The Trigger of a database HA status change another member made; user is their email (Render's wording, w37/m1114)",
  },
  "metrics.eventDetailSystemTrigger": {
    message: "bex",
    description:
      "The Trigger of a system-initiated database HA status change (Render's 'Render' with bex for Render, w37/m1114)",
  },
  "metrics.eventDetailDuration": {
    message: "Duración",
    description:
      "Label of a selected backup or PITR checkpoint event's runtime detail in the event timeline (Render's wording, w37/m1114)",
  },
  "metrics.eventDetailBackupRetriesExhausted": {
    message: "Falló en todos los reintentos",
    description:
      "Reason row on a failed backup or PITR checkpoint event whose retries were exhausted (Render's RETRIES_EXHAUSTED wording, w37/m1114)",
  },
  "metrics.eventDetailBackupTimedOut": {
    message: "Tiempo de espera agotado",
    description:
      "Reason row on a failed backup or PITR checkpoint event that hit its deadline (Render's TIMED_OUT wording, w37/m1114)",
  },
  "metrics.eventDetailSourceDatabase": {
    message: "Base de datos de origen",
    description:
      "Label of the source database link on a selected Database restored event (Render's wording, w37/m1114)",
  },
  "metrics.eventDetailRestoredTo": {
    message: "Restaurado a",
    description:
      "Label of the point-in-time target timestamp on a selected Database restored event (Render's wording, w37/m1114)",
  },
  "metrics.eventDetailBilling": {
    message: "Facturación",
    description:
      "The Trigger of a selected database suspension billing made (Render's wording, w37/m1013)",
  },
  "metrics.eventDetailManuallySuspendedBy": {
    message: "Suspendido manualmente por {user}",
    description:
      "The Trigger of a selected database suspension a member made; user is their email, the viewer's too (Render's wording, w37/m1013)",
  },
  "metrics.eventDetailBillingSuspensionResolved": {
    message: "Suspensión por facturación resuelta",
    description:
      "The Trigger of a selected database resumption that ended a billing suspension (Render's wording, w37/m1013)",
  },
  "metrics.eventDetailManuallyResumedBy": {
    message: "Reanudado manualmente por {user}",
    description:
      "The Trigger of a selected database resumption a member made; user is their email, the viewer's too (Render's wording, w37/m1013)",
  },
  "metrics.eventDetailNewPrimary": {
    message: "Nuevo primario",
    description:
      "Label of a selected database event's detail in the event timeline: the instance a failover promoted (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailAbout": {
    message: "Información",
    description:
      "Label of a selected database event's detail in the event timeline: a note on what it means (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailWalArchiveFailed": {
    message:
      "bex no pudo archivar los archivos del registro de escritura anticipada (WAL) después de este momento. Es posible que la recuperación a un momento dado no alcance un momento posterior.",
    description:
      "The About of a selected WAL archive failure (Render's wording with bex for Render, w37/m1007)",
  },
  "metrics.eventDetailStatus": {
    message: "Estado",
    description:
      "Label of a selected deploy event's status row in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSource": {
    message: "Origen",
    description:
      "Label of a selected deploy event's commit or image source row in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployId": {
    message: "ID de despliegue",
    description:
      "Label of a selected deploy event's copyable deploy ID row in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailRollback": {
    message: "Revertir",
    description:
      "Action button on a selected deploy event in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployStatusLive": {
    message: "Activo",
    description:
      "Status badge for a live deploy in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployStatusPreviouslyLive": {
    message: "Anteriormente activo",
    description:
      "Status badge for a deactivated deploy that was previously live in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployStatusFailed": {
    message: "Fallido",
    description:
      "Status badge for a failed deploy in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployStatusCanceled": {
    message: "Cancelado",
    description:
      "Status badge for a canceled deploy in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployStatusInProgress": {
    message: "En curso",
    description:
      "Status badge for an in-progress deploy in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailBuildCacheCleared": {
    message: "(caché de compilación borrada)",
    description:
      "Suffix appended to a deploy event trigger when the build cache was cleared (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployLoadError": {
    message:
      "No se pudieron cargar el commit, el disparador y el motivo de este despliegue.",
    description:
      "Fallback notice shown in a selected deploy event when deploy details fail to load (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailCopyDeployId": {
    message: "Copiar ID de despliegue",
    description:
      "Accessible label for the copy deploy ID button in the event timeline (w37/m1064)",
  },
  "metrics.eventDetailDeployIdCopied": {
    message: "ID de despliegue copiado",
    description:
      "Toast shown after copying a deploy ID from the event timeline (w37/m1064)",
  },
  "metrics.eventDetailCopyFailed": {
    message: "No se pudo copiar al portapapeles",
    description:
      "Toast shown if copying a deploy ID from the event timeline fails (w37/m1064)",
  },
  "metrics.eventDetailCanceledViaApi": {
    message: "Cancelado mediante API",
    description:
      "Cancel reason for a deploy canceled with an API key without a named user (w37/m1064)",
  },
  "metrics.eventDetailCanceledWhenBuildStarted": {
    message: "Cancelado cuando comenzó la compilación {build}",
    description:
      "Cancel reason for a deploy superseded by a new build; build is the build ID (w37/m1064)",
  },
  "metrics.eventDetailDeployTimedOut": {
    message: "Tiempo de espera agotado tras {seconds} segundos.",
    description:
      "Fallback failure reason for a deploy that timed out; seconds is the timeout duration (w37/m1064)",
  },
  "metrics.eventDetailBuildFailed": {
    message: "La compilación {buildId} falló.",
    description:
      "Fallback failure reason when a deploy ended because a build failed; buildId is the build ID (w37/m1064)",
  },
  "metrics.eventDetailServerAvailableAbout": {
    message:
      "Las instancias que fallaron recientemente ahora informan un estado saludable.",
    description:
      "About text for a selected Service recovered event in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailViewAppLogs": {
    message: "Ver logs de la app",
    description:
      "Action button on a selected Instance failed event opening filtered app logs (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailFilterMetrics": {
    message: "Filtrar métricas",
    description:
      "Action button on a selected Instance failed event opening metrics filtered to the instance (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailOomSamplingNote": {
    message:
      "Nuestros gráficos muestrean datos cada 15 segundos. Si esta instancia se quedó sin memoria rápidamente, es posible que no veas un pico correspondiente en la memoria.",
    description:
      "Ghost notice shown on an OOM-killed Instance failed event in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSystemRedeployAbout": {
    message:
      "bex realiza periódicamente mantenimiento sin tiempo de inactividad para garantizar la fiabilidad de la plataforma.",
    description:
      "About text for a selected zero-downtime redeploy event in the event timeline (Render's wording with bex for Render, w37/m1064)",
  },
  "metrics.eventDetailSkippedCommit": {
    message: "Commit omitido",
    description:
      "Label for the skipped commit SHA row of a Commit ignored event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailCommitIgnoredAbout": {
    message:
      "Se encontró una frase de omisión en el mensaje del commit, por lo que este commit no se desplegó.",
    description:
      "About text for a selected Commit ignored event in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailManageSettings": {
    message: "Gestionar ajustes",
    description:
      "Action button opening a service's relevant Settings or Compute section from the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailViewDocs": {
    message: "Ver documentación",
    description:
      "Action button opening autoscaling documentation from a selected Autoscaling config changed event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailInstances_one": {
    message: "{count} instancia",
    description:
      "Instance count in From/To scaling event details in the event timeline (singular, w37/m1064)",
  },
  "metrics.eventDetailInstances_many": {
    message: "{count} instancias",
    description:
      "Instance count in From/To scaling event details in the event timeline (many, w37/m1064)",
  },
  "metrics.eventDetailInstances_other": {
    message: "{count} instancias",
    description:
      "Instance count in From/To scaling event details in the event timeline (plural, w37/m1064)",
  },
  "metrics.eventDetailAutoscalingCpuAboveTarget": {
    message: "CPU por encima del objetivo",
    description:
      "Autoscaling reason when CPU utilization exceeded its target (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailAutoscalingMemoryAboveTarget": {
    message: "Memoria por encima del objetivo",
    description:
      "Autoscaling reason when memory utilization exceeded its target (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailAutoscalingBelowTarget": {
    message: "Todas las métricas por debajo del objetivo",
    description:
      "Autoscaling reason when scaling down because all tracked metrics are below target (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailTargetCpu": {
    message: "Uso de CPU objetivo",
    description:
      "Label for target CPU percentage on a selected Autoscaling config changed event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailTargetMemory": {
    message: "Uso de memoria objetivo",
    description:
      "Label for target memory percentage on a selected Autoscaling config changed event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailMinInstances": {
    message: "Instancias mínimas",
    description:
      "Label for minimum instance count on a selected Autoscaling config changed event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailMaxInstances": {
    message: "Instancias máximas",
    description:
      "Label for maximum instance count on a selected Autoscaling config changed event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailNewBranch": {
    message: "Nueva rama",
    description:
      "Label for the replacement branch on a selected Branch deleted event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeletedBranch": {
    message: "Rama eliminada",
    description:
      "Label for the deleted branch on a selected Branch deleted event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailBranchDeletedAbout": {
    message:
      "Se eliminó la rama que seguía este servicio. Ahora este servicio sigue la rama {branch}.",
    description:
      "About text for a selected Branch deleted event; branch is the new branch name (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSuspenderParentService": {
    message: "Servicio principal",
    description:
      "Trigger row for a suspension caused by a parent service (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSuspenderMonthlyQuota": {
    message: "Cuota mensual superada",
    description:
      "Trigger row for a suspension caused by exceeding monthly quota (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSuspenderStuckCrashlooping": {
    message:
      "Este servicio informó varios fallos de inicio durante un período de 24 horas. Se suspendió automáticamente para pausar la facturación por su uso.",
    description:
      "Trigger row for a suspension caused by repeated startup failures (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSuspenderFreeTierEgress": {
    message: "Uso del plan gratuito superado",
    description:
      "Trigger row for a suspension caused by exceeding free tier usage (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailViewDisk": {
    message: "Ver disco",
    description:
      "Action button on a selected Disk snapshot restored event opening the Disk page (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailRestoredByYou": {
    message: "Restaurado por ti",
    description:
      "Trigger row for a disk snapshot restored by the viewer (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailRestoredBy": {
    message: "Restaurado por {user}",
    description:
      "Trigger row for a disk snapshot restored by another member; user is their email (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSnapshot": {
    message: "Instantánea",
    description:
      "Label for the snapshot timestamp row on a selected Disk snapshot restored event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSnapshotTaken": {
    message: "Tomada {time}",
    description:
      "Value for the Snapshot row on a Disk snapshot restored event; time is the snapshot creation timestamp (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailInstance": {
    message: "Instancia",
    description:
      "Label for the instance ID row on a selected Disk snapshot restored event (Render's wording, w37/m1064)",
  },
  "metrics.serviceEventGroup.deploy": {
    message: "Despliegue",
    description: "A service's Metrics events picker group, Render's (w37/020)",
  },
  "metrics.serviceEventGroup.serviceStatus": {
    message: "Estado del servicio",
    description: "A service's Metrics events picker group, Render's (w37/020)",
  },
  "metrics.serviceEventGroup.scaling": {
    message: "Escalado",
    description: "A service's Metrics events picker group, Render's (w37/020)",
  },
  "metrics.serviceEventGroup.maintenance": {
    message: "Mantenimiento",
    description: "A service's Metrics events picker group, Render's (w37/020)",
  },
  "metrics.serviceEventGroup.maintenanceMode": {
    message: "Modo de mantenimiento",
    description: "A service's Metrics events picker group, Render's (w37/020)",
  },
  "metrics.serviceEventGroup.edgeCache": {
    message: "Caché perimetral",
    description: "A service's Metrics events picker group, Render's (w37/020)",
  },
  "metrics.serviceEventType.DeployStarted": {
    message: "Despliegue iniciado",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.DeployEnded": {
    message: "Despliegue finalizado",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.InitialDeployHookStarted": {
    message: "Hook de despliegue inicial iniciado",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.InitialDeployHookEnded": {
    message: "Hook de despliegue inicial finalizado",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.SuspenderRemoved": {
    message: "Reanudado",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.SuspenderAdded": {
    message: "Suspendido",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.DiskSnapshotRestored": {
    message: "Snapshot de disco restaurado",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.ServerFailed": {
    message: "Falló la instancia",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.ServiceResumed": {
    message: "Servicio reanudado",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.ServiceSuspended": {
    message: "Servicio suspendido",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.ServerAvailable": {
    message: "Servicio recuperado",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.AutoscalingStarted": {
    message: "Escalado automático iniciado",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.AutoscalingEnded": {
    message: "Escalado automático finalizado",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.AutoscalingConfigChanged": {
    message: "Configuración de escalado automático cambiada",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.ExtraInstancesChanged": {
    message: "Número de instancias cambiado",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.BranchDeleted": {
    message: "Rama cambiada",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.CommitIgnored": {
    message: "Commit ignorado",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.PlanChanged": {
    message: "Plan de cómputo cambiado",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.MaintenanceStarted": {
    message: "Mantenimiento iniciado",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.MaintenanceEnded": {
    message: "Mantenimiento finalizado",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.SystemRedeployStarted": {
    message: "Despliegue de mantenimiento iniciado",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.SystemRedeployEnded": {
    message: "Despliegue de mantenimiento finalizado",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.MaintenanceModeEnabled": {
    message: "Configuración del modo de mantenimiento cambiada",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.MaintenanceModeURIUpdated": {
    message: "URI del modo de mantenimiento actualizada",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.EdgeCacheEnabled": {
    message: "Caché perimetral activada",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.EdgeCacheDisabled": {
    message: "Caché perimetral desactivada",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.EdgeCachePurged": {
    message: "Caché perimetral purgada",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
};

export default esMetrics;

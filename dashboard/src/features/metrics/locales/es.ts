const esMetrics: Record<string, string> = {
  "metrics.cpuCores": "{value} núcleos",
  "metrics.eventsTitle": "Cronología de eventos",
  "metrics.eventsFilterLabel": "Filtrar eventos",
  "metrics.eventsFilterAll": "Todos los eventos",
  "metrics.eventsLoading": "Cargando eventos…",
  "metrics.eventsError": "No se pudieron cargar los eventos.",
  "metrics.eventsEmptyTitle": "Sin eventos",
  "metrics.eventsChanged": "Servicio modificado",
  "metrics.eventMarkersLabel": "Eventos del servicio",
  "metrics.eventMarkerCluster_one": "{count} evento",
  "metrics.eventMarkerCluster_many": "{count} de eventos",
  "metrics.eventMarkerCluster_other": "{count} eventos",
  "metrics.eventMarkerClusterHint_one": "Haz clic para ver {count} evento",
  "metrics.eventMarkerClusterHint_many": "Haz clic para ver {count} de eventos",
  "metrics.eventMarkerClusterHint_other": "Haz clic para ver {count} eventos",
  "metrics.eventMarkerClusterZoom_one": "Ampliar a {count} evento",
  "metrics.eventMarkerClusterZoom_many": "Ampliar a {count} de eventos",
  "metrics.eventMarkerClusterZoom_other": "Ampliar a {count} eventos",
  "metrics.lineChartLabel_one": "Gráfico de líneas con {count} punto de datos",
  "metrics.lineChartLabel_many":
    "Gráfico de líneas con {count} de puntos de datos",
  "metrics.lineChartLabel_other":
    "Gráfico de líneas con {count} puntos de datos",
  "metrics.chartClickToFilter": "Haz clic para filtrar",
  "metrics.barChartLabel_one": "Gráfico de barras con {count} punto de datos",
  "metrics.barChartLabel_many":
    "Gráfico de barras con {count} de puntos de datos",
  "metrics.barChartLabel_other":
    "Gráfico de barras con {count} puntos de datos",
  "metrics.barValueAt": "{value} a las {time}",
  "metrics.chartEmptyRange.30m":
    "No se registraron datos en los últimos 30 minutos",
  "metrics.chartEmptyRange.1h": "No se registraron datos en la última hora",
  "metrics.chartEmptyRange.4h":
    "No se registraron datos en las últimas 4 horas",
  "metrics.chartEmptyRange.12h":
    "No se registraron datos en las últimas 12 horas",
  "metrics.chartEmptyRange.24h":
    "No se registraron datos en las últimas 24 horas",
  "metrics.chartEmptyRange.2d": "No se registraron datos en los últimos 2 días",
  "metrics.chartEmptyRange.7d": "No se registraron datos en los últimos 7 días",
  "metrics.chartEmptyRange.14d":
    "No se registraron datos en los últimos 14 días",
  "metrics.chartEmptyRange.30d":
    "No se registraron datos en los últimos 30 días",
  "metrics.chartEmptyRange.custom":
    "No se registraron datos en el intervalo {range}",
  "metrics.resetZoom": "Restablecer zoom",
  "metrics.chartEmpty": "Sin datos en el intervalo",
  "metrics.eventMarkerHint": "Haz clic para ver los detalles del evento",
  "metrics.eventMarkerDeselectHint": "Haz clic para anular la selección",
  "metrics.eventTimelineBack": "Volver a la vista general",
  "metrics.eventTimelinePrevious": "Anterior",
  "metrics.eventTimelineNext": "Siguiente",
  "metrics.eventTimelineViewDeployLogs": "Ver logs del despliegue",
  "metrics.eventDeployStarted": "Despliegue iniciado",
  "metrics.eventDeployStartedFor": "Despliegue iniciado para {commit}",
  "metrics.eventDeployLiveFor": "Despliegue activo para {commit}",
  "metrics.eventDeployLive": "Despliegue activo",
  "metrics.eventDeployFailedFor": "Despliegue fallido para {commit}",
  "metrics.eventDeployFailed": "Despliegue fallido",
  "metrics.eventDeployCanceledFor": "Despliegue cancelado para {commit}",
  "metrics.eventDeployCanceled": "Despliegue cancelado",
  "metrics.eventDeployEnded": "Despliegue finalizado",
  "metrics.eventServerFailedFor": "Falló la instancia: {instance}",
  "metrics.eventCommitIgnoredFor": "Despliegue omitido para {commit}",
  "metrics.eventMaintenanceModeEnabled": "Modo de mantenimiento activado",
  "metrics.eventMaintenanceModeDisabled": "Modo de mantenimiento desactivado",
  "metrics.eventInitialDeployHookSucceeded":
    "Hook de despliegue inicial correcto",
  "metrics.eventInitialDeployHookFailed": "Hook de despliegue inicial fallido",
  "metrics.eventInitialDeployHookCanceled":
    "Hook de despliegue inicial cancelado",
  "metrics.eventBuildStarted": "Build iniciado",
  "metrics.eventBuildEnded": "Build finalizado",
  "metrics.eventPreDeployStarted": "Comando previo al despliegue iniciado",
  "metrics.eventPreDeployEnded": "Comando previo al despliegue finalizado",
  "metrics.eventJobRunEnded": "Tarea finalizada",
  "metrics.eventBranchDeleted": "Rama eliminada",
  "metrics.eventServerRestarted": "Servidor reiniciado",
  "metrics.eventSuspendedByYou": "Suspendido por ti",
  "metrics.eventSuspendedByTeamMember": "Suspendido por un miembro del equipo",
  "metrics.eventSuspendedByPlatform": "Suspendido por bex",
  "metrics.eventResumedByYou": "Reanudado por ti",
  "metrics.eventResumedByTeamMember": "Reanudado por un miembro del equipo",
  "metrics.eventResumedByPlatform": "Reanudado por bex",
  "metrics.eventManuallyScaledInstances": "Instancias escaladas manualmente",
  "metrics.eventAutoscalingStarted": "Escalado automático iniciado",
  "metrics.eventAutoscalingStartingUp":
    "El escalador automático está comenzando a escalar hacia arriba",
  "metrics.eventAutoscalingStartingDown":
    "El escalador automático está comenzando a escalar hacia abajo",
  "metrics.eventAutoscalingEnded": "Escalado automático finalizado",
  "metrics.eventAutoscalingScaledUp":
    "El escalador automático escaló hacia arriba",
  "metrics.eventAutoscalingScaledDown":
    "El escalador automático escaló hacia abajo",
  "metrics.eventAutoscalingChanged":
    "Configuración de escalado automático modificada",
  "metrics.eventAutoscalingDisabled": "Escalado automático desactivado",
  "metrics.eventPlanChanged": "Tipo de instancia modificado",
  "metrics.databaseEventMarkersLabel": "Eventos de la base de datos",
  "metrics.eventDatabaseCreated": "Base de datos creada",
  "metrics.eventDatabaseAvailable": "Base de datos disponible",
  "metrics.eventDatabaseUnavailable": "Base de datos no disponible",
  "metrics.eventDatabaseUnavailableOom": "Base de datos no disponible (OOM)",
  "metrics.eventDatabaseRestarted": "Base de datos reiniciada",
  "metrics.eventDatabaseBackupStarted": "Copia de seguridad iniciada",
  "metrics.eventDatabaseBackupCompleted": "Copia de seguridad completada",
  "metrics.eventDatabaseBackupFailed": "Copia de seguridad fallida",
  "metrics.eventDatabaseRestored": "Base de datos restaurada",
  "metrics.eventDatabaseRestoreFailed":
    "Restauración de la base de datos fallida",
  "metrics.eventDatabaseWalArchiveFailed":
    "Archivado de WAL de la base de datos fallido",
  "metrics.eventDatabasePitrCheckpointStarted":
    "Punto de control de PITR iniciado",
  "metrics.eventDatabasePitrCheckpointCompleted":
    "Punto de control de PITR completado",
  "metrics.eventDatabasePitrCheckpointFailed":
    "Punto de control de PITR fallido",
  "metrics.eventDatabaseUpgradeStarted":
    "Actualización de la base de datos iniciada",
  "metrics.eventDatabaseUpgradeSucceeded":
    "Actualización de la base de datos completada",
  "metrics.eventDatabaseUpgradeFailed":
    "Actualización de la base de datos fallida",
  "metrics.eventDatabaseHaStatusChanged": "Estado de HA modificado",
  "metrics.eventDatabaseFailoverStarted":
    "Conmutación por error de HA iniciada",
  "metrics.eventDatabaseFailoverCompleted":
    "Conmutación por error de HA completada",
  "metrics.eventDatabaseReadReplicasChanged": "Réplicas de lectura modificadas",
  "metrics.eventDatabaseReadReplicaStale":
    "Réplica de lectura de la base de datos desactualizada",
  "metrics.eventDatabasePlanChanged": "Plan de la base de datos modificado",
  "metrics.eventDatabaseDiskSizeChanged": "Tamaño del disco modificado",
  "metrics.eventDatabaseDiskAutoscalingEnabled":
    "Escalado automático del disco de la base de datos activado",
  "metrics.eventDatabaseDiskAutoscalingDisabled":
    "Escalado automático del disco de la base de datos desactivado",
  "metrics.eventDatabaseDiskAutoscalingChanged":
    "Escalado automático del disco modificado",
  "metrics.eventDatabaseConnectionPoolEnabled":
    "Grupo de conexiones de la base de datos activado",
  "metrics.eventDatabaseConnectionPoolDisabled":
    "Grupo de conexiones de la base de datos desactivado",
  "metrics.eventDatabaseConnectionPoolToggled": "Grupo de conexiones alternado",
  "metrics.eventDatabaseCredentialsCreated":
    "Credenciales de la base de datos creadas",
  "metrics.eventDatabaseCredentialsDeleted":
    "Credenciales de la base de datos eliminadas",
  "metrics.eventDatabaseChanged": "Base de datos modificada",
  "metrics.networkTitle": "Métricas de red",
  "metrics.networkDescription": "Agregado de todas las instancias",
  "metrics.totalRequests": "Total de solicitudes",
  "metrics.totalRequestsSeries": "Total de solicitudes",
  "metrics.responseTimes": "Tiempos de respuesta",
  "metrics.percentile": "Percentil",
  "metrics.percentileAll": "Todos",
  "metrics.requestsCount_one": "{formatted} solicitud",
  "metrics.requestsCount_many": "{formatted} de solicitudes",
  "metrics.requestsCount_other": "{formatted} solicitudes",
  "metrics.bandwidthResolution":
    "Este gráfico muestra un punto de datos por hora.",
  "metrics.outboundBandwidth": "Ancho de banda saliente",
  "metrics.trafficSourceHttp": "Respuestas HTTP",
  "metrics.trafficSourceWebsocket": "Respuestas WebSocket",
  "metrics.trafficSourceNat": "Iniciado por el servicio",
  "metrics.trafficSourcePrivateLink": "Iniciado por el servicio (Private Link)",
  "metrics.usageThisMonth": "Uso este mes",
  "metrics.usageWebsocket": "Respuestas Websocket",
  "metrics.monthToDateBandwidthError":
    "No se pudo cargar el ancho de banda de este mes; prueba a actualizar",
  "metrics.bandwidthDegraded": "Datos parciales",
  "metrics.bandwidthDegradedDetail":
    "El ancho de banda podría estar subestimado en parte de este intervalo. Fuentes afectadas: {sources}.",
  "metrics.bandwidthError":
    "No se pudo cargar el ancho de banda; prueba a actualizar",
  "metrics.sourceNotConfigured": "Fuente de métricas no configurada",
  "metrics.chartError": "No se pudo cargar esta métrica",
  "metrics.chartThrottled":
    "Poniéndose al día: el tráfico se limitó brevemente",
  "metrics.refreshStale":
    "No se pudo actualizar. Se muestran los últimos datos cargados.",
  "metrics.chartStaleThrottled":
    "Mostrando datos en caché; se actualizarán tras una breve limitación",
  "metrics.applicationTitle": "Métricas de la aplicación",
  "metrics.freeUpgradeNotice":
    "Mejora a cualquier plan de cómputo de pago para ver {link}, como el uso de memoria y de CPU.",
  "metrics.freeUpgradeNoticeLink": "las métricas de la aplicación",
  "metrics.freeUpgradeAction": "Mejorar plan",
  "metrics.streamPrompt":
    "¿Quieres enviar tus métricas a otra herramienta de observabilidad?",
  "metrics.streamPromptAction": "Ver integraciones",
  "metrics.streamPromptDismiss": "Descartar",
  "metrics.freeUpgradeBadge": "De pago",
  "metrics.freeKeyValueNoDisk":
    "Las instancias gratuitas de Key Value no persisten datos en disco",
  "metrics.freeKeyValueDiskUpgradeNotice":
    "Mejora a un plan de cómputo de pago para desbloquear esta función.",
  "metrics.limitLink": "Límite",
  "metrics.manageScaling": "Gestionar escalado",
  "metrics.noLimitConfigured":
    "Sin límite configurado: el porcentaje no está definido",
  "metrics.limitsVary": "Los límites varían",
  "metrics.percentageUnavailable":
    "Porcentajes no disponibles: no hay un límite fiable para este intervalo",
  "metrics.targetLabel": "Objetivo {value}",
  "metrics.diskTitle": "Disco",
  "metrics.diskCapacityLabel": "Capacidad {value}",
  "metrics.connectionsTitle": "Conexiones activas",
  "metrics.memoryTitle": "Memoria",
  "metrics.datastoreCpuTitle": "CPU",
  "metrics.datastoreLimitLabel": "Límite {value}",
  "metrics.replicationReplayLine": "{replica}: retraso de reproducción",
  "metrics.replicationApplyLine": "{replica}: retraso de aplicación",
  "metrics.replicationLagApplyHint":
    "El retraso de aplicación puede indicar que las consultas en una réplica demoran la replicación.",
  "metrics.replicationSlotLagTitle": "Retraso de las ranuras de replicación",
  "metrics.replicationSlotLagDescription":
    "Bytes de WAL que cada cliente de replicación lógica aún no ha confirmado. Un aumento sostenido puede indicar un cliente bloqueado o desconectado.",
  "metrics.replicationSlotRetainedWalTitle":
    "WAL retenido por las ranuras de replicación",
  "metrics.replicationSlotRetainedWalDescription":
    "Bytes de WAL que se conservan en disco para cada ranura de replicación lógica. Una ranura puede quedar invalidada si supera su límite de WAL.",
  "metrics.noLogicalReplicationSlots": "No hay ranuras de replicación lógica.",
  "metrics.transactionExhaustionTitle": "Agotamiento de ID de transacción",
  "metrics.transactionExhaustionDescription":
    "Proximidad al desbordamiento de los ID de transacción. Postgres congela filas antiguas para recuperar ID. El vacuum forzado empieza al 10% de forma predeterminada y las escrituras se detienen al 100%.",
  "metrics.forcedVacuum": "Vacuum forzado",
  "metrics.forcedVacuumValue": "Vacuum forzado {value}",
  "metrics.databaseSizeTitle": "Tamaño de la base de datos",
  "metrics.databaseIndexesLine": "Índices de {database}",
  "metrics.databaseChartPicker": "Gráficos",
  "metrics.databaseChartSearch": "Buscar gráficos",
  "metrics.databaseChartSearchEmpty": "No hay gráficos que coincidan.",
  "metrics.replicationLagTitle": "Retraso de replicación",
  "metrics.diskActivityTitle": "Actividad de disco",
  "metrics.diskOperationsTitle": "Operaciones de disco",
  "metrics.networkActivityTitle": "Actividad de red",
  "metrics.transactionVolumeTitle": "Volumen de transacciones",
  "metrics.lockDelayedQueriesTitle": "Consultas retrasadas por bloqueos",
  "metrics.queriesDelayedSeries": "Consultas retrasadas",
  "metrics.totalTimeDelayedSeries": "Tiempo total de retraso (s)",
  "metrics.legendShowMore": "Mostrar {count} más",
  "metrics.legendShowLess": "Mostrar menos",
  "metrics.readThroughput": "Rendimiento de lectura",
  "metrics.writeThroughput": "Rendimiento de escritura",
  "metrics.readOperations": "Operaciones de lectura",
  "metrics.writeOperations": "Operaciones de escritura",
  "metrics.seriesInstanceLine": "{instance} · {line}",
  "metrics.memoryWorkingSet": "Conjunto de trabajo",
  "metrics.memoryRss": "Tamaño del conjunto residente (RSS)",
  "metrics.memoryPageCache": "Caché de páginas",
  "metrics.lockDelayedStoreUnavailable":
    "Las consultas retrasadas por bloqueos requieren el almacén de logs",
  "metrics.datastoreMetricsTitle": "Métricas",
  "metrics.datastoreMetricsDescription":
    "Uso de recursos en directo de esta instancia",
  "metrics.statusCode": "Código de estado",
  "metrics.statusCodeAll": "Todos",
  "metrics.host": "Host",
  "metrics.hostAll": "Todos",
  "metrics.path": "Ruta",
  "metrics.statusCodeSearch": "Buscar códigos de estado",
  "metrics.statusCodeMostCommon": "Más comunes",
  "metrics.hostSearch": "Buscar hosts",
  "metrics.pathAll": "Todas",
  "metrics.pathNoRecent": "No hay búsquedas recientes",
  "metrics.filterNoResults": "Sin resultados",
  "metrics.filtersReset": "Restablecer",
  "metrics.emptyNewServiceTitle": "No hay actividad para mostrar",
  "metrics.emptyNewServiceBody":
    "La nueva actividad que coincida con tus filtros aparecerá aquí.",
  "metrics.emptySuspended":
    "Las métricas no están disponibles para los servicios suspendidos",
  "metrics.hostPathStoreUnavailable":
    "Los filtros de host y ruta, y el desglose por host, requieren el almacén de logs",
  "metrics.groupBy": "Agrupar por",
  "metrics.groupByAllRequests": "Todas las solicitudes",
  "metrics.groupByStatus": "Código de estado",
  "metrics.groupByMethod": "Método",
  "metrics.groupByHost": "Host",
  "metrics.memory": "Memoria",
  "metrics.cpu": "CPU",
  "metrics.totalInstances": "Total de instancias",
  "metrics.filterPercentage": "Porcentaje",
  "metrics.filterTotal": "Total",
  "metrics.instanceFilter": "Instancias",
  "metrics.instanceFilterAll": "Todas",
  "metrics.instanceShowAll": "Mostrar todas",
  "metrics.instanceUnavailableSuffix": " (no disponible)",
  "metrics.instancesUnavailable_one":
    "{count} instancia seleccionada no está disponible en este intervalo",
  "metrics.instancesUnavailable_many":
    "{count} de instancias seleccionadas no están disponibles en este intervalo",
  "metrics.instancesUnavailable_other":
    "{count} instancias seleccionadas no están disponibles en este intervalo",
  "metrics.noDataForSelection":
    "Sin datos para las instancias seleccionadas en este intervalo",
  "metrics.aggregateFilter": "Agregación",
  "metrics.aggregateRaw": "Sin procesar",
  "metrics.aggregateMin": "Mín.",
  "metrics.aggregateMax": "Máx.",
  "metrics.aggregateAvg": "Prom.",
  "metrics.rangeLast30Minutes": "Últimos 30 minutos",
  "metrics.rangeLastHour": "Última hora",
  "metrics.rangeLast4Hours": "Últimas 4 horas",
  "metrics.rangeLast12Hours": "Últimas 12 horas",
  "metrics.rangeLast24Hours": "Últimas 24 horas",
  "metrics.rangeLast2Days": "Últimos 2 días",
  "metrics.rangeLast7Days": "Últimos 7 días",
  "metrics.rangeLast14Days": "Últimos 14 días",
  "metrics.rangeLast30Days": "Últimos 30 días",
  "metrics.rangeCustom": "Personalizado…",
  "metrics.rangeCustomEdit": "Editar intervalo personalizado",
  "metrics.rangeCustomTitle": "Intervalo personalizado",
  "metrics.rangeCustomDescription":
    "Elige un inicio y un fin absolutos. No se admiten intervalos de más de 30 días.",
  "metrics.rangeCustomStart": "Inicio",
  "metrics.rangeCustomEnd": "Fin",
  "metrics.rangeCustomApply": "Aplicar",
  "metrics.rangeCustomCancel": "Cancelar",
  "metrics.openInLogs": "Abrir en logs",
  "metrics.rangeCustomErrorOrder": "El fin debe ser posterior al inicio.",
  "metrics.rangeCustomErrorTooLong": "Elige un intervalo de 30 días o menos.",
  "metrics.rangeCustomErrorTooEarly":
    "El rango debe empezar el {date} o después.",
  "metrics.retentionWindow_one":
    "Las métricas se conservan {count} día en el plan {plan}.",
  "metrics.retentionWindow_many":
    "Las métricas se conservan {count} de días en el plan {plan}.",
  "metrics.retentionWindow_other":
    "Las métricas se conservan {count} días en el plan {plan}.",
  "metrics.retentionUpgrade_one": "El plan {plan} las conserva {count} día.",
  "metrics.retentionUpgrade_many":
    "El plan {plan} las conserva {count} de días.",
  "metrics.retentionUpgrade_other": "El plan {plan} las conserva {count} días.",
  "metrics.rangeLabel": "Intervalo de tiempo",
  "metrics.latencyPlanRequired":
    "Las métricas de latencia de respuesta requieren el plan Pro o superior. Este espacio de trabajo tiene el plan Hobby.",
  "metrics.proPlanRequired": "Requiere el plan Pro o superior.",
  "metrics.proPlanUpgrade": "Mejora tu plan",
  "metrics.requestFiltersPlanRequired":
    "Los filtros de host y ruta, y el desglose por host, requieren el plan Pro o superior. Este espacio de trabajo tiene el plan Hobby.",
  "metrics.serviceMetricsTitle": "Métricas de servicios",
  "metrics.missingViewToast":
    "No se pudo cargar esa búsqueda guardada. Se muestran los filtros predeterminados.",
  "metrics.groupByResource": "Recurso",
  "metrics.diskUsageTitle": "Uso de disco",
  "metrics.postgresMetricsTitle": "Métricas de Postgres",
  "metrics.keyValueMetricsTitle": "Métricas de Key Value",
  "metrics.projectEnvironment": "Entorno",
  "metrics.projectResourceType": "Tipo de recurso",
  "metrics.projectResourceTypeFilter": "Filtrar",
  "metrics.projectFilterAll": "Todos",
  "metrics.projectAggregationNone": "Ninguna",
  "metrics.projectAggregationAverage": "Promedio",
  "metrics.projectNothingToChartTitle": "Todavía no hay nada que graficar",
  "metrics.projectNothingToChartBody":
    "Este proyecto aún no tiene servicios, cron jobs ni almacenes de datos. Las métricas aparecerán aquí cuando agregues uno.",
  "metrics.projectNoMatchTitle": "Ningún recurso coincide con los filtros",
  "metrics.projectNoMatchBody":
    "Este proyecto no tiene recursos de los tipos seleccionados. Restablece los filtros para graficar todo el proyecto.",
  "metrics.projectNoMetricsTitle": "Todavía no hay métricas",
  "metrics.projectNoMetricsBody":
    "Ningún recurso de este proyecto ha informado métricas para el rango de tiempo y los filtros seleccionados. Si todo se acaba de crear, los datos suelen aparecer poco después de que un recurso empieza a ejecutarse; si no, prueba a restablecer los filtros abajo.",
  "metrics.projectBackToProject": "Volver al proyecto",
  "metrics.projectResetFilters": "Restablecer filtros",
  "metrics.projectUnavailableTitle":
    "Las métricas no están disponibles para este proyecto",
  "metrics.projectTooManyResourcesBody":
    "Este proyecto todavía tiene demasiados recursos para que las métricas los cubran en una sola vista.",
  "metrics.viewActionsFor": "Ver acciones para {instance}",
  "metrics.instanceActionsMenu": "Acciones para la instancia {instance}",
  "metrics.filterToInstance": "Filtrar por instancia",
  "metrics.resetInstanceFilter": "Restablecer filtro de instancia",
  "metrics.viewInstanceLogs": "Ver logs de la instancia",
  "metrics.copyInstanceId": "Copiar ID de instancia",
  "metrics.instanceIdCopied": "ID de instancia copiado",
  "metrics.instanceIdCopyFailed": "No se pudo copiar el ID de la instancia",
  "metrics.databaseEventGroup.databaseStatus": "Estado de la base de datos",
  "metrics.databaseEventGroup.backups": "Copias de seguridad",
  "metrics.databaseEventGroup.pitr": "PITR",
  "metrics.databaseEventGroup.upgrades": "Actualizaciones",
  "metrics.databaseEventGroup.highAvailability": "Alta disponibilidad",
  "metrics.databaseEventGroup.maintenance": "Mantenimiento",
  "metrics.databaseEventGroup.configuration": "Configuración",
  "metrics.databaseEventType.DatabaseAvailable": "Base de datos disponible",
  "metrics.databaseEventType.SuspenderRemoved": "Base de datos reanudada",
  "metrics.databaseEventType.SuspenderAdded": "Base de datos suspendida",
  "metrics.databaseEventType.DatabaseCreated": "Base de datos creada",
  "metrics.databaseEventType.DatabaseRestarted": "Base de datos reiniciada",
  "metrics.databaseEventType.DatabaseUnavailable":
    "Base de datos no disponible",
  "metrics.databaseEventType.DatabaseBackupStarted":
    "Copia de seguridad iniciada",
  "metrics.databaseEventType.DatabaseBackupCompleted":
    "Copia de seguridad completada",
  "metrics.databaseEventType.DatabaseBackupFailed":
    "Copia de seguridad fallida",
  "metrics.databaseEventType.DatabaseRestoreSucceeded": "Restauración correcta",
  "metrics.databaseEventType.DatabaseRestoreFailed": "Restauración fallida",
  "metrics.databaseEventType.DatabaseWalArchiveFailed":
    "Archivado de WAL fallido",
  "metrics.databaseEventType.DatabasePitrCheckpointStarted":
    "Punto de control de PITR iniciado",
  "metrics.databaseEventType.DatabasePitrCheckpointCompleted":
    "Punto de control de PITR completado",
  "metrics.databaseEventType.DatabasePitrCheckpointFailed":
    "Punto de control de PITR fallido",
  "metrics.databaseEventType.DatabaseUpgradeStarted": "Actualización iniciada",
  "metrics.databaseEventType.DatabaseUpgradeSucceeded":
    "Actualización correcta",
  "metrics.databaseEventType.DatabaseUpgradeFailed": "Actualización fallida",
  "metrics.databaseEventType.DatabaseClusterLeaderChanged":
    "Conmutación por error de HA",
  "metrics.databaseEventType.DatabaseHAStatusChanged":
    "Estado de HA modificado",
  "metrics.databaseEventType.DatabaseReadReplicaStale":
    "Réplica de lectura desactualizada",
  "metrics.databaseEventType.ReadReplicasChanged":
    "Réplicas de lectura modificadas",
  "metrics.databaseEventType.MaintenanceStarted": "Mantenimiento iniciado",
  "metrics.databaseEventType.MaintenanceEnded": "Mantenimiento finalizado",
  "metrics.databaseEventType.DatabaseConnectionPoolChanged":
    "Grupo de conexiones modificado",
  "metrics.databaseEventType.DatabaseConnectionPoolEnabledChanged":
    "Grupo de conexiones alternado",
  "metrics.databaseEventType.DatabaseCredentialsCreated":
    "Credenciales creadas",
  "metrics.databaseEventType.DatabaseCredentialsDeleted":
    "Credenciales eliminadas",
  "metrics.databaseEventType.DatabaseDiskAutoscalingEnabledChanged":
    "Escalado automático del disco modificado",
  "metrics.databaseEventType.DatabaseDiskSizeGiBChanged":
    "Tamaño del disco modificado",
  "metrics.databaseEventType.DatabaseParameterOverridesChanged":
    "Anulaciones de parámetros modificadas",
  "metrics.databaseEventType.DatabasePlanChanged": "Plan modificado",
  "metrics.eventsPicker": "Eventos",
  "metrics.eventsPickerSearch": "Buscar eventos",
  "metrics.eventsPickerHideGroup": "Ocultar elementos de {group}",
  "metrics.eventsPickerShowGroup": "Mostrar elementos de {group}",
  "metrics.eventsPickerNoMatches": "No hay resultados coincidentes.",
  "metrics.eventsPickerResetSearch": "Restablecer búsqueda",
  "metrics.eventTimelineShow": "Mostrar cronología de eventos",
  "metrics.eventTimelineHide": "Ocultar cronología de eventos",
  "metrics.eventTimelineCollapse": "Contraer cronología",
  "metrics.eventTimelineQuiet.30m": "Ha habido calma en los últimos 30 min.",
  "metrics.eventTimelineQuiet.1h": "Ha habido calma en la última hora.",
  "metrics.eventTimelineQuiet.4h": "Ha habido calma en las últimas 4 horas.",
  "metrics.eventTimelineQuiet.12h": "Ha habido calma en las últimas 12 horas.",
  "metrics.eventTimelineQuiet.24h": "Ha habido calma en las últimas 24 horas.",
  "metrics.eventTimelineQuiet.2d": "Ha habido calma en los últimos 2 días.",
  "metrics.eventTimelineQuiet.7d": "Ha habido calma en los últimos 7 días.",
  "metrics.eventTimelineQuiet.14d": "Ha habido calma en los últimos 14 días.",
  "metrics.eventTimelineQuiet.30d": "Ha habido calma en los últimos 30 días.",
  "metrics.eventTimelineQuiet.custom":
    "Ha habido calma en este intervalo de tiempo.",
  "metrics.eventTimelineResetFilters": "Restablecer filtros",
  "metrics.eventTimelineOlderNotLoaded": "Eventos más antiguos no cargados",
  "metrics.eventTimelineLoadedFrom": "Los eventos cargados empiezan el {time}.",
  "metrics.eventTimelineBeforeNotLoaded":
    "Los eventos anteriores a {time} no están cargados.",
  "metrics.eventDetailFrom": "De",
  "metrics.eventDetailTo": "A",
  "metrics.eventDetailUpdatePlan": "Actualizar plan de cómputo",
  "metrics.eventDetailReason": "Motivo",
  "metrics.eventDetailDatabaseOom": "La base de datos se quedó sin memoria.",
  "metrics.eventDetailTrigger": "Desencadenante",
  "metrics.eventDetailRestartedByYou": "Reiniciada por ti",
  "metrics.eventDetailRestartedBy": "Reiniciada por {user}",
  "metrics.eventDetailStartedByYou": "Iniciada por ti",
  "metrics.eventDetailStartedBy": "Iniciada por {user}",
  "metrics.eventDetailChangedByYou": "Cambiado por ti",
  "metrics.eventDetailChangedBy": "Cambiado por {user}",
  "metrics.eventDetailSystemTrigger": "bex",
  "metrics.eventDetailDuration": "Duración",
  "metrics.eventDetailBackupRetriesExhausted": "Falló en todos los reintentos",
  "metrics.eventDetailBackupTimedOut": "Tiempo de espera agotado",
  "metrics.eventDetailSourceDatabase": "Base de datos de origen",
  "metrics.eventDetailRestoredTo": "Restaurado a",
  "metrics.eventDetailBilling": "Facturación",
  "metrics.eventDetailManuallySuspendedBy": "Suspendido manualmente por {user}",
  "metrics.eventDetailBillingSuspensionResolved":
    "Suspensión por facturación resuelta",
  "metrics.eventDetailManuallyResumedBy": "Reanudado manualmente por {user}",
  "metrics.eventDetailNewPrimary": "Nuevo primario",
  "metrics.eventDetailAbout": "Información",
  "metrics.eventDetailWalArchiveFailed":
    "bex no pudo archivar los archivos del registro de escritura anticipada (WAL) después de este momento. Es posible que la recuperación a un momento dado no alcance un momento posterior.",
  "metrics.eventDetailStatus": "Estado",
  "metrics.eventDetailSource": "Origen",
  "metrics.eventDetailDeployId": "ID de despliegue",
  "metrics.eventDetailRollback": "Revertir",
  "metrics.eventDetailDeployStatusLive": "Activo",
  "metrics.eventDetailDeployStatusPreviouslyLive": "Anteriormente activo",
  "metrics.eventDetailDeployStatusFailed": "Fallido",
  "metrics.eventDetailDeployStatusCanceled": "Cancelado",
  "metrics.eventDetailDeployStatusInProgress": "En curso",
  "metrics.eventDetailBuildCacheCleared": "(caché de compilación borrada)",
  "metrics.eventDetailDeployLoadError":
    "No se pudieron cargar el commit, el disparador y el motivo de este despliegue.",
  "metrics.eventDetailCopyDeployId": "Copiar ID de despliegue",
  "metrics.eventDetailDeployIdCopied": "ID de despliegue copiado",
  "metrics.eventDetailCopyFailed": "No se pudo copiar al portapapeles",
  "metrics.eventDetailCanceledViaApi": "Cancelado mediante API",
  "metrics.eventDetailCanceledWhenBuildStarted":
    "Cancelado cuando comenzó la compilación {build}",
  "metrics.eventDetailDeployTimedOut":
    "Tiempo de espera agotado tras {seconds} segundos.",
  "metrics.eventDetailBuildExited": "Finalizó con el estado {exitCode} al compilar tu código.",
  "metrics.eventDetailBuildFailedUnknown": "La compilación falló y no se pudo determinar la causa.",
  "metrics.eventDetailServerAvailableAbout":
    "Las instancias que fallaron recientemente ahora informan un estado saludable.",
  "metrics.eventDetailViewAppLogs": "Ver logs de la app",
  "metrics.eventDetailFilterMetrics": "Filtrar métricas",
  "metrics.eventDetailOomSamplingNote":
    "Nuestros gráficos muestrean datos cada 15 segundos. Si esta instancia se quedó sin memoria rápidamente, es posible que no veas un pico correspondiente en la memoria.",
  "metrics.eventDetailSystemRedeployAbout":
    "bex realiza periódicamente mantenimiento sin tiempo de inactividad para garantizar la fiabilidad de la plataforma.",
  "metrics.eventDetailSkippedCommit": "Commit omitido",
  "metrics.eventDetailCommitIgnoredAbout":
    "Se encontró una {link} en el mensaje del commit, por lo que este commit no se desplegó.",
  "metrics.eventDetailCommitIgnoredSkipPhrase": "frase de omisión",
  "metrics.eventDetailManageSettings": "Gestionar ajustes",
  "metrics.eventDetailViewDocs": "Ver documentación",
  "metrics.eventDetailInstances_one": "{count} instancia",
  "metrics.eventDetailInstances_many": "{count} instancias",
  "metrics.eventDetailInstances_other": "{count} instancias",
  "metrics.eventDetailAutoscalingCpuAboveTarget": "CPU por encima del objetivo",
  "metrics.eventDetailAutoscalingMemoryAboveTarget":
    "Memoria por encima del objetivo",
  "metrics.eventDetailAutoscalingBelowTarget":
    "Todas las métricas por debajo del objetivo",
  "metrics.eventDetailTargetCpu": "Uso de CPU objetivo",
  "metrics.eventDetailTargetMemory": "Uso de memoria objetivo",
  "metrics.eventDetailMinInstances": "Instancias mínimas",
  "metrics.eventDetailMaxInstances": "Instancias máximas",
  "metrics.eventDetailNewBranch": "Nueva rama",
  "metrics.eventDetailDeletedBranch": "Rama eliminada",
  "metrics.eventDetailBranchDeletedAbout":
    "Se eliminó la rama que seguía este servicio. Ahora este servicio sigue la rama {branch}.",
  "metrics.eventDetailSuspenderParentService": "Servicio principal",
  "metrics.eventDetailSuspenderMonthlyQuota": "Cuota mensual superada",
  "metrics.eventDetailSuspenderStuckCrashlooping":
    "Este servicio informó varios fallos de inicio durante un período de 24 horas. Se suspendió automáticamente para pausar la facturación por su uso.",
  "metrics.eventDetailSuspenderFreeTierEgress":
    "Uso del plan gratuito superado",
  "metrics.eventDetailViewDisk": "Ver disco",
  "metrics.eventDetailRestoredByYou": "Restaurado por ti",
  "metrics.eventDetailRestoredBy": "Restaurado por {user}",
  "metrics.eventDetailSnapshot": "Instantánea",
  "metrics.eventDetailSnapshotTaken": "Tomada {time}",
  "metrics.eventDetailInstance": "Instancia",
  "metrics.serviceEventGroup.deploy": "Despliegue",
  "metrics.serviceEventGroup.serviceStatus": "Estado del servicio",
  "metrics.serviceEventGroup.scaling": "Escalado",
  "metrics.serviceEventGroup.maintenance": "Mantenimiento",
  "metrics.serviceEventGroup.maintenanceMode": "Modo de mantenimiento",
  "metrics.serviceEventGroup.edgeCache": "Caché perimetral",
  "metrics.serviceEventType.DeployStarted": "Despliegue iniciado",
  "metrics.serviceEventType.DeployEnded": "Despliegue finalizado",
  "metrics.serviceEventType.InitialDeployHookStarted":
    "Hook de despliegue inicial iniciado",
  "metrics.serviceEventType.InitialDeployHookEnded":
    "Hook de despliegue inicial finalizado",
  "metrics.serviceEventType.SuspenderRemoved": "Reanudado",
  "metrics.serviceEventType.SuspenderAdded": "Suspendido",
  "metrics.serviceEventType.DiskSnapshotRestored":
    "Snapshot de disco restaurado",
  "metrics.serviceEventType.ServerFailed": "Falló la instancia",
  "metrics.serviceEventType.ServiceResumed": "Servicio reanudado",
  "metrics.serviceEventType.ServiceSuspended": "Servicio suspendido",
  "metrics.serviceEventType.ServerAvailable": "Servicio recuperado",
  "metrics.serviceEventType.AutoscalingStarted": "Escalado automático iniciado",
  "metrics.serviceEventType.AutoscalingEnded": "Escalado automático finalizado",
  "metrics.serviceEventType.AutoscalingConfigChanged":
    "Configuración de escalado automático cambiada",
  "metrics.serviceEventType.ExtraInstancesChanged":
    "Número de instancias cambiado",
  "metrics.serviceEventType.BranchDeleted": "Rama cambiada",
  "metrics.serviceEventType.CommitIgnored": "Commit ignorado",
  "metrics.serviceEventType.PlanChanged": "Plan de cómputo cambiado",
  "metrics.serviceEventType.MaintenanceStarted": "Mantenimiento iniciado",
  "metrics.serviceEventType.MaintenanceEnded": "Mantenimiento finalizado",
  "metrics.serviceEventType.SystemRedeployStarted":
    "Despliegue de mantenimiento iniciado",
  "metrics.serviceEventType.SystemRedeployEnded":
    "Despliegue de mantenimiento finalizado",
  "metrics.serviceEventType.MaintenanceModeEnabled":
    "Configuración del modo de mantenimiento cambiada",
  "metrics.serviceEventType.MaintenanceModeURIUpdated":
    "URI del modo de mantenimiento actualizada",
  "metrics.serviceEventType.EdgeCacheEnabled": "Caché perimetral activada",
  "metrics.serviceEventType.EdgeCacheDisabled": "Caché perimetral desactivada",
  "metrics.serviceEventType.EdgeCachePurged": "Caché perimetral purgada",
};

export default esMetrics;

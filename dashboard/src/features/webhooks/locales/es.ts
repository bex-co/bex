const esWebhooks: Record<string, string> = {
  "webhooks.title": "Webhooks",
  "webhooks.description":
    "Envía notificaciones de eventos firmadas (despliegues, suspensiones, reinicios, escalado) a tus propios endpoints, sin sondeo. El secreto de firma de cada webhook está en su configuración.",
  "webhooks.colEndpoint": "Endpoint",
  "webhooks.colEvents": "Eventos",
  "webhooks.colEnabled": "Activado",
  "webhooks.colLatest": "Última entrega",
  "webhooks.searchEndpoints": "Buscar webhooks",
  "webhooks.searchEndpointsHelp": "Busca por nombre, destino o evento",
  "webhooks.searchEndpointsEmpty": "Ningún webhook coincide con tu búsqueda.",
  "webhooks.emptyTitle": "No hay webhooks",
  "webhooks.emptyBody":
    "Añade un endpoint para recibir notificaciones cuando tus servicios se desplieguen, se reinicien o escalen.",
  "webhooks.forbiddenTitle": "No autorizado",
  "webhooks.forbiddenBody":
    "No tienes permiso para ver los webhooks de este espacio de trabajo.",
  "webhooks.errorTitle": "No se pudieron cargar los webhooks",
  "webhooks.errorBody": "Algo salió mal. Inténtalo de nuevo.",
  "webhooks.proOnly":
    "Los webhooks requieren el plan Pro o superior. Los endpoints existentes siguen entregando.",
  "webhooks.create": "Añadir webhook",
  "webhooks.createTitle": "Añadir un webhook",
  "webhooks.createDescription":
    "bex enviará por POST una carga JSON firmada a esta URL cada vez que ocurra un evento suscrito.",
  "webhooks.createEnabledHelp":
    "Empieza a entregar de inmediato. Puedes activarlo más tarde desde la configuración.",
  "webhooks.fieldName": "Nombre",
  "webhooks.fieldNamePlaceholder": "p. ej. deploy-alerts-slack-bot",
  "webhooks.fieldUrl": "URL del endpoint",
  "webhooks.fieldEvents": "Eventos que enviar",
  "webhooks.eventsLoading": "Cargando tipos de evento…",
  "webhooks.eventsLoadError":
    "No se pudieron cargar los tipos de evento. Reintenta antes de guardar.",
  "webhooks.eventsRetry": "Reintentar tipos de evento",
  "webhooks.eventsEmpty":
    "No hay tipos de evento disponibles para suscribirse en este momento.",
  "webhooks.formUnavailableEvents":
    "No se puede crear hasta que se carguen los tipos de evento.",
  "webhooks.formErrorsSummary":
    "Corrige los campos resaltados e inténtalo de nuevo.",
  "webhooks.validation.nameRequired": "Introduce un nombre para el webhook.",
  "webhooks.validation.nameDuplicate": "Ya existe un webhook con este nombre.",
  "webhooks.validation.urlRequired": "Introduce la URL del endpoint.",
  "webhooks.validation.urlHTTPS":
    "Introduce una URL HTTPS absoluta sin credenciales incrustadas.",
  "webhooks.validation.urlPublic":
    "Introduce una URL accesible desde internet. Las direcciones privadas, de loopback y de enlace local no pueden recibir webhooks.",
  "webhooks.validation.eventsRequired": "Selecciona al menos un evento.",
  "webhooks.validation.eventsInvalid":
    "La selección de eventos cambió. Recarga el catálogo y elige de nuevo.",
  "webhooks.errors.planLimit":
    "Los webhooks están disponibles en el plan Pro y superiores. Este espacio de trabajo tiene el plan Hobby, por lo que no puede añadir un endpoint.",
  "webhooks.planGate":
    "Los webhooks están disponibles en el plan Pro y superiores. Mejora este espacio de trabajo para añadir un endpoint.",
  "webhooks.errors.planFull":
    "Este espacio de trabajo ha alcanzado el límite de webhooks del plan {plan} ({limit}). Elimina un endpoint para añadir otro.",
  "webhooks.errors.endpointLimit":
    "Este espacio de trabajo ha alcanzado su límite de endpoints de webhook.",
  "webhooks.errors.endpointDisabled":
    "Activa este endpoint antes de reenviar una entrega.",
  "webhooks.errors.deliveryPending":
    "Ya hay un intento de entrega en cola. Espera a que termine.",
  "webhooks.errors.staleState":
    "Este webhook cambió o se eliminó. Actualiza e inténtalo de nuevo.",
  "webhooks.manageRequired":
    "Puedes inspeccionar este webhook, pero solo los gestores del espacio de trabajo pueden modificarlo.",
  "webhooks.latestNever": "Nunca enviado",
  "webhooks.latestDelivered": "Correcta",
  "webhooks.latestFailed": "Fallida",
  "webhooks.latestRetrying": "Reintentando",
  "webhooks.createCancel": "Cancelar",
  "webhooks.createSubmit": "Crear webhook",
  "webhooks.createSuccess": "Webhook creado",
  "webhooks.createError": "No se pudo crear el webhook",
  "webhooks.copy": "Copiar secreto de firma",
  "webhooks.copied": "Secreto copiado al portapapeles",
  "webhooks.copyError":
    "No se pudo copiar: selecciona el texto y cópialo manualmente",
  "webhooks.toggle": "Activado",
  "webhooks.enableSuccess": "{name} activado",
  "webhooks.disableSuccess": "{name} desactivado",
  "webhooks.toggleError": "No se pudo actualizar {name}",
  "webhooks.delete": "Eliminar",
  "webhooks.deleteConfirmTitle": "¿Eliminar {name}?",
  "webhooks.deleteConfirmBody":
    "No se enviarán más eventos a este endpoint y se eliminará su historial de entregas.",
  "webhooks.deleteCancel": "Cancelar",
  "webhooks.deleteSuccess": "{name} eliminado",
  "webhooks.deleteError": "No se pudo eliminar {name}",
  "webhooks.history": "Historial de entregas",
  "webhooks.historyTitle": "Entregas — {name}",
  "webhooks.historyBody":
    "Cada evento enviado a este endpoint, del más reciente al más antiguo. Las entregas fallidas se reintentan con un retroceso exponencial; si fallan repetidamente, el endpoint se desactiva.",
  "webhooks.historyEmptyTitle": "Aún no hay entregas",
  "webhooks.historyEmptyBody":
    "Provoca un evento suscrito, por ejemplo un despliegue, para verlo aquí.",
  "webhooks.historyFilteredEmptySuccessfulTitle": "No hay entregas correctas",
  "webhooks.historyFilteredEmptyFailedTitle": "No hay entregas fallidas",
  "webhooks.historyFilteredEmptyRangeTitle":
    "No hay entregas en este intervalo",
  "webhooks.historyFilteredEmptyBody":
    "Otras entregas pueden coincidir con un estado o intervalo de tiempo distinto.",
  "webhooks.historyClearFilters": "Borrar filtros",
  "webhooks.historyErrorTitle": "No se pudieron cargar las entregas",
  "webhooks.historyErrorBody": "Algo salió mal. Inténtalo de nuevo.",
  "webhooks.colEvent": "Evento",
  "webhooks.colService": "Servicio",
  "webhooks.serviceDeleted": "(eliminado)",
  "webhooks.colStatus": "Estado",
  "webhooks.colAttempts": "Intento",
  "webhooks.colResponse": "Respuesta",
  "webhooks.colWhen": "Cuándo",
  "webhooks.colActions": "Acciones",
  "webhooks.status.pending": "Pendiente",
  "webhooks.status.delivered": "Entregado",
  "webhooks.status.failed": "Fallido",
  "webhooks.httpStatus": "HTTP {status}",
  "webhooks.openSourceEvent": "{label} — abrir evento de origen {id}",
  "webhooks.requestPayload": "Carga de la solicitud",
  "webhooks.endpointResponse": "Respuesta del endpoint",
  "webhooks.noRequestEvidence": "No hay evidencia de la solicitud disponible.",
  "webhooks.noResponseEvidence": "No se registró ninguna respuesta.",
  "webhooks.attemptIdentity":
    "Intento {attemptId} · evento de origen {eventId}",
  "webhooks.parentDeliveryStatus": "Estado de la notificación: {status}",
  "webhooks.retryScheduled": "Próximo intento automático: {date}",
  "webhooks.resend": "Reenviar",
  "webhooks.resending": "Reenviando…",
  "webhooks.resendConfirmTitle": "¿Reenviar este webhook?",
  "webhooks.resendConfirmBody":
    "Esto pone en cola un nuevo intento firmado con el mismo evento de origen y la misma carga de solicitud.",
  "webhooks.resendCancel": "Cancelar",
  "webhooks.resendSuccess": "Reenvío del webhook en cola",
  "webhooks.resendError": "No se pudo reenviar este webhook",
  "webhooks.loadMore": "Cargar más",
  "webhooks.selectedCount_one": "{count} evento seleccionado",
  "webhooks.selectedCount_many": "{count} de eventos seleccionados",
  "webhooks.selectedCount_other": "{count} eventos seleccionados",
  "webhooks.searchEvents": "Buscar eventos",
  "webhooks.searchNoMatches": "Ningún evento coincide con tu búsqueda",
  "webhooks.allEvents": "Todos los eventos",
  "webhooks.groupToggle": "Alternar los eventos de {group}",
  "webhooks.group.deploy": "Despliegue",
  "webhooks.group.autoDeploy": "Despliegue automático",
  "webhooks.group.serviceAvailability": "Disponibilidad del servicio",
  "webhooks.group.scaling": "Escalado",
  "webhooks.group.cronJobRun": "Ejecución de Cron Job",
  "webhooks.group.maintenance": "Mantenimiento",
  "webhooks.group.maintenanceMode": "Modo de mantenimiento",
  "webhooks.group.disk": "Disco",
  "webhooks.group.postgres": "Postgres",
  "webhooks.group.keyValue": "Key Value",
  "webhooks.group.suspension": "Suspensión",
  "webhooks.group.agentSession": "Agentes en la nube",
  "webhooks.group.other": "Otros",
  "webhooks.event.deploy_started": "Despliegue iniciado",
  "webhooks.event.branch_deleted": "Rama eliminada",
  "webhooks.event.build_started": "Build iniciado",
  "webhooks.event.build_ended": "Build finalizado",
  "webhooks.event.pre_deploy_started": "Predespliegue iniciado",
  "webhooks.event.pre_deploy_ended": "Predespliegue finalizado",
  "webhooks.event.job_run_ended": "Ejecución de job finalizada",
  "webhooks.event.auto_deploy_enabled": "Despliegue automático activado",
  "webhooks.event.auto_deploy_disabled": "Despliegue automático desactivado",
  "webhooks.event.deploy_ended": "Despliegue finalizado",
  "webhooks.event.zero_downtime_redeploy_started":
    "Redespliegue sin interrupciones iniciado",
  "webhooks.event.zero_downtime_redeploy_ended":
    "Redespliegue sin interrupciones finalizado",
  "webhooks.event.image_pull_failed": "Falló la descarga de la imagen",
  "webhooks.event.artifact_fetch_failed": "Error al obtener el artefacto",
  "webhooks.event.artifact_source_changed": "Origen de compilación cambiado",
  "webhooks.event.pipeline_minutes_exhausted": "Minutos de pipeline agotados",
  "webhooks.event.edge_cache_enabled": "Caché perimetral activada",
  "webhooks.event.edge_cache_disabled": "Caché perimetral desactivada",
  "webhooks.event.edge_cache_purged": "Caché perimetral purgada",
  "webhooks.event.commit_ignored": "Commit ignorado",
  "webhooks.event.server_failed": "Servidor fallido",
  "webhooks.event.server_hardware_failure": "Fallo de hardware del servidor",
  "webhooks.event.server_available": "Servidor disponible",
  "webhooks.event.autoscaling_started": "Escalado automático iniciado",
  "webhooks.event.autoscaling_ended": "Escalado automático finalizado",
  "webhooks.event.branch_changed": "Rama cambiada",
  "webhooks.event.cron_job_run_started": "Ejecución de Cron Job iniciada",
  "webhooks.event.cron_job_run_ended": "Ejecución de Cron Job finalizada",
  "webhooks.event.maintenance_started": "Mantenimiento iniciado",
  "webhooks.event.maintenance_ended": "Mantenimiento finalizado",
  "webhooks.event.maintenance_mode_enabled": "Modo de mantenimiento activado",
  "webhooks.event.maintenance_mode_uri_updated":
    "URI del modo de mantenimiento actualizada",
  "webhooks.event.disk_created": "Disco creado",
  "webhooks.event.disk_updated": "Disco actualizado",
  "webhooks.event.disk_deleted": "Disco eliminado",
  "webhooks.event.disk_snapshot_restored": "Snapshot de disco restaurado",
  "webhooks.event.postgres_created": "Postgres creado",
  "webhooks.event.postgres_restarted": "Postgres reiniciado",
  "webhooks.event.postgres_credentials_created":
    "Credenciales de Postgres creadas",
  "webhooks.event.postgres_credentials_deleted":
    "Credenciales de Postgres eliminadas",
  "webhooks.event.postgres_backup_started":
    "Copia de seguridad de Postgres iniciada",
  "webhooks.event.postgres_available": "Postgres disponible",
  "webhooks.event.postgres_unavailable": "Postgres no disponible",
  "webhooks.event.postgres_ha_status_changed":
    "Alta disponibilidad de Postgres cambiada",
  "webhooks.event.postgres_cluster_leader_changed":
    "Líder del clúster de Postgres cambiado",
  "webhooks.event.workflow_version_ended":
    "Versión del flujo de trabajo finalizada",
  "webhooks.event.postgres_connection_pool_changed":
    "Configuración del pool de conexiones de Postgres cambiada",
  "webhooks.event.postgres_connection_pool_enabled_changed":
    "Pool de conexiones de Postgres cambiado",
  "webhooks.event.postgres_disk_size_changed":
    "Tamaño de disco de Postgres cambiado",
  "webhooks.event.postgres_disk_autoscaling_enabled_changed":
    "Escalado automático de disco de Postgres cambiado",
  "webhooks.event.postgres_read_replicas_changed":
    "Réplicas de lectura de Postgres cambiadas",
  "webhooks.event.postgres_read_replica_stale":
    "Réplica de lectura de Postgres desactualizada",
  "webhooks.event.postgres_backup_completed":
    "Copia de seguridad de Postgres completada",
  "webhooks.event.postgres_backup_failed":
    "Copia de seguridad de Postgres fallida",
  "webhooks.event.postgres_pitr_checkpoint_started":
    "Checkpoint PITR de Postgres iniciado",
  "webhooks.event.postgres_pitr_checkpoint_completed":
    "Checkpoint PITR de Postgres completado",
  "webhooks.event.postgres_pitr_checkpoint_failed":
    "Checkpoint PITR de Postgres fallido",
  "webhooks.event.postgres_wal_archive_failed":
    "Archivado de WAL de Postgres fallido",
  "webhooks.event.postgres_restore_succeeded":
    "Restauración de Postgres correcta",
  "webhooks.event.postgres_restore_failed": "Restauración de Postgres fallida",
  "webhooks.event.postgres_upgrade_started":
    "Actualización de Postgres iniciada",
  "webhooks.event.postgres_upgrade_succeeded":
    "Actualización de Postgres correcta",
  "webhooks.event.postgres_upgrade_failed": "Actualización de Postgres fallida",
  "webhooks.event.key_value_available": "Key Value disponible",
  "webhooks.event.key_value_unhealthy": "Key Value en mal estado",
  "webhooks.event.key_value_config_restart":
    "Key Value reiniciado por un cambio de configuración",
  "webhooks.event.service_suspended": "Servicio suspendido",
  "webhooks.event.service_resumed": "Servicio reanudado",
  "webhooks.event.service_hibernated": "El servicio se durmió",
  "webhooks.event.service_woken": "El servicio se despertó",
  "webhooks.event.agent_session_turn_succeeded":
    "Turno de sesión de agente correcto",
  "webhooks.event.agent_session_turn_failed":
    "Turno de sesión de agente fallido",
  "webhooks.event.agent_session_needs_input":
    "La sesión de agente necesita información",
  "webhooks.event.service_moved": "Servicio movido",
  "webhooks.event.server_restarted": "Servidor reiniciado",
  "webhooks.event.instance_count_changed": "Número de instancias cambiado",
  "webhooks.event.autoscaling_config_changed":
    "Configuración de escalado automático cambiada",
  "webhooks.event.plan_changed": "Tipo de instancia cambiado",
  "webhooks.newTitle": "Crear un nuevo webhook",
  "webhooks.newMenuLabel": "Nuevo webhook",
  "webhooks.backToList": "Volver a webhooks",
  "webhooks.fieldNameHelp": "Un nombre único para este webhook.",
  "webhooks.fieldUrlHelp":
    "bex envía cada notificación a esta URL como una solicitud POST.",
  "webhooks.fieldUrlPlaceholder": "https://example.com/webhooks/bex",
  "webhooks.fieldEventsHelp":
    "Elige qué eventos de tu espacio de trabajo activarán una notificación de webhook.",
  "webhooks.detailKicker": "Webhook",
  "webhooks.idLabel": "ID del webhook:",
  "webhooks.copyId": "Copiar ID del webhook",
  "webhooks.copyUrl": "Copiar URL del endpoint",
  "webhooks.copiedGeneric": "Copiado al portapapeles",
  "webhooks.showMore": "Mostrar {count} más",
  "webhooks.showLess": "Mostrar menos",
  "webhooks.createdByOn": "Creado por {creator} el {date}",
  "webhooks.createdOn": "Creado el {date}",
  "webhooks.tabActivity": "Actividad",
  "webhooks.tabSettings": "Configuración",
  "webhooks.recentDeliveries": "Entregas recientes",
  "webhooks.recentDeliveriesHint":
    "Cada fila es un intento de entrega. Los nuevos intentos aparecen automáticamente mientras esta pestaña está visible.",
  "webhooks.refresh": "Actualizar",
  "webhooks.filterAll": "Todas",
  "webhooks.filterSuccessful": "Correctas",
  "webhooks.filterFailed": "Fallidas",
  "webhooks.sentAfter": "Enviadas después de",
  "webhooks.sentBefore": "Enviadas antes de",
  "webhooks.destinationBlocked": "Destino no permitido",
  "webhooks.destinationUnreachableNotice":
    "Esta dirección no es accesible desde internet, por lo que todas las entregas a ella fallarán. Usa una dirección HTTPS pública.",
  "webhooks.transportError": "Error de transporte",
  "webhooks.enabledBadge": "Activado",
  "webhooks.disabledBadge": "Desactivado",
  "webhooks.view": "Ver webhook",
  "webhooks.settingsGeneral": "General",
  "webhooks.disabledReasonAuto":
    "Desactivado automáticamente tras fallos de entrega repetidos.",
  "webhooks.settingsStatus": "Estado",
  "webhooks.settingsStatusHelp":
    "Mientras están desactivados, los webhooks no envían ninguna notificación.",
  "webhooks.settingsEvents": "Eventos suscritos",
  "webhooks.saveChanges": "Guardar cambios",
  "webhooks.updateSuccess": "Webhook actualizado",
  "webhooks.updateError": "No se pudo actualizar el webhook",
  "webhooks.secretLabel": "Secreto de firma",
  "webhooks.secretHelp":
    "Un token que se usa para firmar y verificar las cargas de las solicitudes. Solo los administradores del espacio de trabajo pueden verlo.",
  "webhooks.secretShow": "Mostrar secreto",
  "webhooks.secretHide": "Ocultar secreto",
  "webhooks.secretLoadError": "No se pudo cargar el secreto de firma.",
  "webhooks.deleteSection": "Eliminar webhook",
  "webhooks.deleteTypeToConfirm": "Escribe {command} abajo para confirmar.",
  "webhooks.deleteCommandLabel": "Confirmación",
};

export default esWebhooks;

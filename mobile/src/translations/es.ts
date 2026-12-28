export const es = {
  freshness: {
    notLoaded: "Esperando la primera actualización",
    current: "Al día",
    stale: "Desactualizado",
  },
  access: {
    offline: "Vuelve a conectarte para comprobar el acceso antes de continuar.",
    checking: "Comprobando el acceso…",
    unavailable: "No pudimos comprobar tu acceso. Inténtalo de nuevo.",
    changed: "Tu acceso en este espacio de trabajo ha cambiado.",
    cannotOpen: "Este elemento no está disponible con tu acceso actual.",
    restrictedTitle: "Restringido",
    backToStatus: "Volver a Estado",
  },
  navigation: {
    status: "Estado",
    activity: "Actividad",
    sessions: "Sesiones",
    notifications: "Alertas",
  },
  notifications: {
    inboxChecking: "Comprobando el acceso y actualizando las alertas…",
    inboxError:
      "No se pudieron actualizar las alertas. Comprueba tu conexión e inténtalo de nuevo.",
    benefit:
      "Recibe en tu teléfono las actualizaciones importantes de servicios y despliegues.",
    emptyTitle: "Aún no hay alertas",
    title: "Alertas",
    body: "Alertas operativas recientes de este espacio de trabajo.",
    settings: "Notificaciones push",
    permissionExplanation:
      "bex solo solicita permiso de notificaciones cuando tocas Activar. Puedes cambiar el permiso más tarde en la configuración del sistema.",
    enable: "Activar",
    disable: "Desactivar",
    recent: "Recientes (%{count})",
    markAllRead: "Marcar todo como leído",
    empty: "Las actualizaciones de servicios y despliegues aparecen aquí.",
    unread: "no leída",
    states: {
      checking: "Comprobando permiso…",
      unconfigured:
        "Las notificaciones push no están configuradas en esta compilación.",
      unavailable:
        "La entrega de notificaciones push está desactivada en este servidor de bex.",
      disabled: "Desactivadas",
      denied: "Permiso denegado",
      revoked: "El permiso se revocó en la configuración del sistema",
      enabling: "Activando…",
      enabled: "Activadas",
      offline: "Sin conexión: el registro se reparará al volver a conectarte",
      error: "No se pudo completar el registro",
    },
  },
  status: {
    overview: "Estado de los recursos",
    healthy: "Correcto",
    review: "Revisar",
    unknown: "Desconocido",
    title: "Estado",
    body: "Revisa tus servicios y detecta lo que necesita atención.",
  },
  usageGlance: {
    title: "Uso del mes hasta la fecha",
    states: {
      complete: "Datos completos",
      partial: "Datos parciales",
      unknown: "Cobertura sin confirmar",
      unavailable: "No disponible",
      "healthy-empty": "Completo · sin uso",
    },
    meters: {
      instance_seconds: "Cómputo",
      cron_instance_seconds: "Cómputo del Cron Job",
      cron_minimum_microusd: "Mínimo del Cron Job",
      egress_bytes: "Ancho de banda",
      build_seconds: "Minutos de build",
      storage_gb_seconds: "Almacenamiento de datos usado",
      storage_capacity_gb_seconds: "Almacenamiento de datos",
      disk_gb_seconds: "Disco",
      custom_domain_seconds: "Dominios personalizados fuera del plan",
      object_storage_gb_seconds: "Almacenamiento de objetos",
      object_storage_ingress_bytes:
        "Ancho de banda de entrada del almacenamiento de objetos",
      object_storage_egress_bytes:
        "Ancho de banda de salida del almacenamiento de objetos",
      sandbox_compute_seconds: "Cómputo de sandbox",
      sandbox_cpu_seconds: "CPU de sandbox",
      sandbox_memory_gb_seconds: "Memoria de sandbox",
      sandbox_snapshot_gb_seconds: "Almacenamiento de snapshots de sandbox",
      agent_model_cost_microusd: "Uso de modelos",
      agent_model_input_tokens: "Tokens de entrada",
      agent_model_output_tokens: "Tokens de salida",
      agent_model_cache_read_tokens: "Tokens de lectura de caché",
      agent_model_cache_write_tokens: "Tokens de escritura de caché",
    },
    otherMeter: "Otro uso",
    sources: {
      instance: "Cómputo",
      build: "Minutos de build",
      storage: "Almacenamiento de datos",
      disk: "Disco",
      sandbox: "Sandboxes",
      http: "Respuestas HTTP",
      websocket: "Respuestas WebSocket",
      direct: "Iniciado por el servicio",
      postgres: "Ancho de banda de Postgres",
      key_value: "Ancho de banda de Key Value",
      other: "Otras fuentes",
    },
    units: {
      hours: "%{value} h",
      minutes: "%{value} min",
      gbHours: "%{value} GB-h",
      cpuHours: "%{value} CPU-h",
      vcpuHours: "%{value} vCPU-h",
      bytes: "%{value} B",
      kilobytes: "%{value} KB",
      megabytes: "%{value} MB",
      gigabytes: "%{value} GB",
      terabytes: "%{value} TB",
    },
    empty: "Los datos completos no informan de ningún uso distinto de cero.",
    noEvidence: "Los totales de uso aún no están disponibles.",
    through: "Medido hasta %{time}",
    degraded: "Algunas fuentes de uso están retrasadas: %{sources}",
    refreshUnavailable:
      "La actualización no está disponible. Se muestran los últimos totales recibidos.",
    loading: "Cargando el uso del mes hasta la fecha…",
  },
  activity: {
    explore: "Explorar la actividad del servicio",
    title: "Actividad",
    body: "Elige un servicio para inspeccionar despliegues, eventos, métricas y logs en vivo de solo lectura.",
    timelineTitle: "Despliegues y eventos",
    deploy: "Despliegue",
    rollbackTo: "Reversión a %{deploy}",
    empty: "Aún no hay despliegues ni eventos.",
    loadMore: "Cargar actividad anterior",
  },
  resources: {
    search: "Buscar recursos",
    clearSearch: "Borrar búsqueda",
    resetFilters: "Borrar filtros",
    noMatches: "Ningún recurso coincide",
    service: "Servicio",
    unknownStatus: "desconocido",
    updatedAt: "Actualizado %{time}",
    waitingForUpdate: "Esperando la primera actualización",
    filterLabel: "Filtrar recursos por tipo",
    filters: {
      all: "Todos",
      service: "Servicios",
      database: "Postgres",
      keyValue: "Key Value",
    },
    partialError:
      "No se pudieron actualizar algunos datos de recursos. Los datos visibles pueden estar desactualizados.",
    loadError:
      "No se pudieron cargar los recursos. Desliza hacia abajo para intentarlo de nuevo.",
    loading: "Cargando el estado de los recursos…",
    emptyTitle: "No hay recursos",
    emptyBody: "Este espacio de trabajo aún no tiene recursos supervisados.",
    emptyFilter: "Ningún recurso coincide con este filtro.",
    ungrouped: "Recursos del espacio de trabajo",
    resourceAccessibility: "%{name}, %{type}, estado %{status}",
  },
  service: {
    title: "Servicio",
    overview: "Estado actual",
    region: "Región",
    replicas: "Instancias",
    instancesSuspended: "0 (%{n} al reanudar)",
    instancesSleeping: "0 (%{n} al despertar)",
    revision: "Revisión",
    latestDeploy: "Último despliegue",
    partialError:
      "No se pudo actualizar parte de la evidencia del servicio. Los datos visibles pueden estar desactualizados.",
    loadError: "No se pudo cargar la evidencia del servicio.",
    notFoundTitle: "Servicio no encontrado",
    notFoundBody:
      "Este servicio no existe en este espacio de trabajo o no tienes acceso a él.",
  },
  cron: {
    title: "Historial de ejecuciones de cron",
    description:
      "Ejecuciones recientes y sus tiempos, según el servidor. Ejecutar ahora reemplaza cualquier ejecución activa.",
    runNow: "Ejecutar ahora",
    cancelCurrent: "Cancelar ejecución actual",
    suspended:
      "Ejecutar ahora no está disponible mientras este servicio está suspendido. Aún se puede cancelar una ejecución ya activa.",
    refreshRequired:
      "Es posible que la acción anterior se haya confirmado. Actualiza el historial correctamente antes de confirmar otra acción.",
    refresh: "Actualizar historial de ejecuciones",
    refreshing: "Actualizando…",
    loadError: "No se pudo cargar el historial de ejecuciones de cron.",
    refreshError:
      "No se pudo actualizar. Se muestran las ejecuciones cargadas anteriormente.",
    empty: "Aún no hay ejecuciones de cron.",
    loadMore: "Cargar ejecuciones anteriores",
    openLogs: "Abrir los logs generales del servicio",
    started: "Inicio: %{time}",
    finished: "Fin: %{time}",
    duration: "Duración: %{duration}",
    notStarted: "no informado",
    status: {
      pending: "Pendiente",
      running: "En ejecución",
      successful: "Correcta",
      failed: "Fallida",
      canceled: "Cancelada",
      unknown: "Desconocido",
    },
    feedback: {
      ambiguous:
        "La respuesta terminó sin un resultado confirmado. Actualiza el historial de ejecuciones antes de revisar y confirmar otra acción.",
      convergenceTimeout:
        "El servidor aceptó la acción, pero el historial de ejecuciones no convergió antes de que terminara el sondeo. Actualiza el historial antes de otra acción.",
    },
  },
  // The server's own words; tokenLabel falls back to a readable token.
  vocabulary: {
    status: {
      running: "En ejecución",
      available: "Disponible",
      live: "Activo",
      succeeded: "Correcto",
      successful: "Correcto",
      failed: "Fallido",
      unavailable: "No disponible",
      error: "Error",
      recovery_failed: "Recuperación fallida",
      build_failed: "Build fallido",
      pre_deploy_failed: "Pre-despliegue fallido",
      update_failed: "Despliegue fallido",
      unsuccessful: "Fallido",
      creating: "Creándose",
      pending: "Pendiente",
      building: "Compilando",
      deploying: "Desplegando",
      deleting: "Eliminando",
      recovery_in_progress: "Recuperación en curso",
      config_restart: "Reiniciándose",
      upgrading: "Actualizándose",
      suspended: "Suspendido",
      created: "Creado",
      queued: "En cola",
      build_in_progress: "Build en curso",
      pre_deploy_in_progress: "Pre-despliegue en curso",
      update_in_progress: "Despliegue en curso",
      canceled: "Cancelado",
      deactivated: "Desactivado",
      hibernated: "En reposo",
    },
    serviceType: {
      web_service: "Servicio web",
      private_service: "Servicio privado",
      background_worker: "Worker en segundo plano",
      cron_job: "Tarea cron",
      static_site: "Sitio estático",
      build_source: "Origen de build",
    },
    prState: {
      open: "Abierta",
      merged: "Fusionada",
      closed: "Cerrada",
    },
  },
  metrics: {
    cores: "%{value} núcleos",
    title: "Resumen de métricas",
    window: "Última hora · se actualiza cada 30 segundos",
    cpu: "CPU",
    memory: "Memoria",
    network: "Red de salida",
    loading: "Cargando %{metric}",
    unavailable: "La fuente de métricas no está configurada.",
    error: "No se pudo cargar esta métrica.",
    refreshError:
      "No se pudo actualizar. Se muestran los últimos valores cargados.",
    partial: "Muestras parciales: se muestran los últimos valores válidos.",
    degraded: "Puede estar subestimado: %{sources}",
    noData: "No hay muestras en este intervalo.",
    lastSample: "Última muestra: %{time}",
    accessibilitySummary:
      "%{metric}, actual %{value}, %{points} muestras en la última hora",
  },
  events: {
    unknown: "Evento: %{type}",
    noType: "tipo desconocido",
    branchTransition: "Rama %{from} → %{to}",
    countTransition: "Instancias %{from} → %{to}",
    reason: "Motivo: %{reason}",
    reasons: {
      superseded: "Un despliegue más reciente reemplazó este despliegue.",
      image_pull_backoff:
        "El entorno de ejecución no pudo descargar la imagen configurada.",
      readiness_failed:
        "Una instancia en ejecución no superó su comprobación de estado.",
      root_directory:
        "Ningún archivo modificado coincidió con el directorio raíz del servicio.",
      build_filter:
        "Los archivos modificados no superaron los filtros de build del servicio.",
      skip_phrase: "El mensaje del commit pidió omitir este despliegue.",
      non_zero_exit: "La ejecución terminó con el estado %{exitCode}.",
      oom_killed: "La ejecución se quedó sin memoria y se detuvo.",
      early_exit:
        "El proceso de la instancia terminó y se reinició. Se espera que un servicio siga en ejecución.",
      disk_restore_failed:
        "No se pudo restaurar el disco desde una instantánea, por lo que el servicio está detenido.",
      health_check_restart:
        "La instancia no superó repetidamente su comprobación de estado y se reinició.",
      evicted: "La ejecución fue expulsada de su nodo antes de terminar.",
      timed_out: "La ejecución alcanzó el límite de 12 horas y se detuvo.",
      retries_exhausted: "Falló en todos los reintentos.",
      instance: {
        non_zero_exit:
          "El proceso de la instancia terminó con el estado %{exitCode} y se reinició.",
        oom_killed:
          "La instancia se quedó sin memoria (límite de %{memory}) y se reinició.",
        readiness_failed_result:
          "Una instancia en ejecución no superó su comprobación de estado: %{result}.",
        oom_killed_no_limit: "La instancia se quedó sin memoria y se reinició.",
        evicted: "La instancia fue expulsada y reemplazada.",
        evicted_reason: "La instancia fue expulsada y reemplazada. %{result}",
        health_check_restart_result:
          "La instancia no superó repetidamente su comprobación de estado y se reinició. Último resultado: %{result}.",
        health_check_restart_137:
          "Código de salida 137 (SIGKILL): la instancia no se cerró correctamente cuando se reinició por fallos repetidos de la comprobación de estado.",
        health_check_restart_exit:
          "Su proceso terminó con el estado %{exitCode} al reiniciarse.",
      },
      build: {
        oom_killed:
          "La compilación se quedó sin memoria (límite de %{memory}).",
        oom_killed_no_limit: "La compilación se quedó sin memoria.",
      },
      job: {
        non_zero_exit: "El job terminó con el estado %{exitCode}.",
        oom_killed:
          "El job se quedó sin memoria (límite de %{memory}) y se detuvo.",
        oom_killed_no_limit: "El job se quedó sin memoria y se detuvo.",
        evicted: "El job fue expulsado de su nodo antes de terminar.",
        evicted_reason:
          "El job fue expulsado de su nodo antes de terminar. %{result}",
        timed_out: "El job alcanzó el límite de 30 días y se detuvo.",
      },
    },
    types: {
      deploy_started: "Despliegue iniciado",
      deploy_ended: "Despliegue finalizado",
      zero_downtime_redeploy_started:
        "Redespliegue sin interrupciones iniciado",
      zero_downtime_redeploy_ended:
        "Redespliegue sin interrupciones finalizado",
      build_started: "Build iniciado",
      build_ended: "Build finalizado",
      pre_deploy_started: "Predespliegue iniciado",
      pre_deploy_ended: "Predespliegue finalizado",
      initial_deploy_hook_started: "Hook de despliegue inicial iniciado",
      initial_deploy_hook_ended: "Hook de despliegue inicial finalizado",
      image_pull_failed: "Falló la descarga de la imagen",
      artifact_fetch_failed: "Error al obtener el artefacto",
      pipeline_minutes_exhausted: "Minutos de pipeline agotados",
      cron_job_run_started: "Ejecución de cron iniciada",
      cron_job_run_ended: "Ejecución de cron finalizada",
      job_started: "Job iniciado",
      job_run_ended: "Job finalizado",
      job_canceled: "Job cancelado",
      suspender_removed: "Reanudado",
      suspender_added: "Suspendido",
      server_failed: "Falló la instancia",
      server_hardware_failure: "Fallo de hardware",
      server_restarted: "Servidor reiniciado",
      service_resumed: "Servicio reanudado",
      service_suspended: "Servicio suspendido",
      service_hibernated: "El servicio se durmió",
      service_woken: "El servicio se despertó",
      server_available: "Servicio recuperado",
      service_disk_usage_high: "Uso de disco alto",
      service_disk_usage_recovered: "Uso de disco recuperado",
      autoscaling_started: "Escalado automático iniciado",
      autoscaling_ended: "Escalado automático finalizado",
      autoscaling_config_changed:
        "Configuración de escalado automático cambiada",
      instance_count_changed: "Número de instancias cambiado",
      branch_changed: "Rama cambiada",
      branch_deleted: "Rama eliminada",
      commit_ignored: "Commit ignorado",
      plan_changed: "Tipo de instancia cambiado",
      maintenance_mode_enabled:
        "Configuración del modo de mantenimiento cambiada",
      maintenance_mode_uri_updated: "URI del modo de mantenimiento actualizada",
      edge_cache_enabled: "Caché perimetral activada",
      edge_cache_disabled: "Caché perimetral desactivada",
      edge_cache_purged: "Caché perimetral purgada",
      env_vars_changed: "Variables de entorno cambiadas",
      service_environment_changed: "Configuración del entorno cambiada",
      service_moved: "Servicio movido",
      env_group_linked: "Grupo de entorno vinculado",
      env_group_unlinked: "Grupo de entorno desvinculado",
      auto_deploy_enabled: "Despliegue automático actualizado",
      auto_deploy_disabled: "Despliegue automático actualizado",
      auto_deploy_changed: "Despliegue automático actualizado",
      idle_timeout_changed: "Tiempo de inactividad actualizado",
      root_directory_changed: "Configuración de build y despliegue cambiada",
      dockerfile_path_changed: "Configuración de build y despliegue cambiada",
      docker_context_changed: "Configuración de build y despliegue cambiada",
      port_changed: "Puerto cambiado",
      build_filter_changed: "Configuración de build y despliegue cambiada",
      commands_changed: "Configuración de build y despliegue cambiada",
      source_changed: "Configuración de build y despliegue cambiada",
      artifact_source_changed: "Origen de compilación cambiado",
      display_name_changed: "Nombre visible cambiado",
      pre_deploy_command_changed:
        "Configuración de build y despliegue cambiada",
      max_shutdown_delay_changed:
        "Configuración de build y despliegue cambiada",
      publish_path_changed: "Configuración del sitio estático cambiada",
      routes_changed: "Configuración del sitio estático cambiada",
      headers_changed: "Configuración del sitio estático cambiada",
      custom_domain_added: "Dominio personalizado añadido",
      custom_domain_removed: "Dominio personalizado eliminado",
      custom_domain_verified: "Dominio personalizado verificado",
      disk_created: "Disco creado",
      disk_updated: "Disco actualizado",
      disk_deleted: "Disco eliminado",
      disk_snapshot_restored: "Snapshot de disco restaurado",
      deploy_hook_regenerated: "Configuración de build y despliegue cambiada",
      notify_on_fail_changed: "Notificaciones de fallos actualizadas",
      subdomain_policy_changed: "Subdominio de la plataforma actualizado",
      ip_allow_list_changed: "Configuración del servicio cambiada",
    },
  },
  datastores: {
    overview: "Estado actual",
    postgres: "Postgres",
    keyValue: "Key Value",
    plan: "Plan",
    region: "Región",
    id: "ID del recurso",
    loadError:
      "No se pudo actualizar este almacén de datos. El estado visible puede estar desactualizado; desliza hacia abajo para intentarlo de nuevo.",
    notFoundTitle: "Almacén de datos no encontrado",
    notFoundBody:
      "Este almacén de datos no existe en este espacio de trabajo o no tienes acceso a él.",
  },
  postgresInsights: {
    title: "Información de Postgres",
    connection: "Accesibilidad de la base de datos",
    capacity: "Capacidad",
    logicalSize: "Tamaño lógico de la base de datos",
    diskUsed: "Disco usado",
    diskCapacity: "Capacidad del disco",
    connections: "Conexiones",
    tables: "Señales de escaneo de tablas",
    tableSummary: "%{size} · seq %{sequential} · idx %{index} · dead %{dead}",
    noTableData: "No se devolvieron observaciones de tablas.",
    sourceUnavailable: "Esta fuente de información no está configurada.",
    transportError: "Esta solicitud de información no pudo llegar al servidor.",
    blocked: {
      suspended: "Reanuda la base de datos para ver su información.",
      starting:
        "La información aparecerá cuando la base de datos esté disponible.",
    },
    state: {
      loading: "Comprobando",
      empty: "Sin observaciones",
      current: "Al día",
      stale: "Desactualizado",
      degraded: "Parcial",
      suspended: "Suspendida",
      starting: "Aún no está lista",
      "source-unavailable": "Fuente no disponible",
      "transport-error": "Error de conexión",
    },
    connectionState: {
      loading: "Comprobando la respuesta de la base de datos…",
      empty: "Sin observaciones de la base de datos",
      current: "La base de datos respondió",
      stale: "La última respuesta está desactualizada",
      degraded: "Solo se completó una parte de la comprobación",
      suspended: "La base de datos está suspendida",
      starting: "La base de datos aún no está lista",
      "source-unavailable":
        "Fuente de información de la base de datos no disponible",
      "transport-error":
        "La comprobación de la base de datos no pudo llegar al servidor",
    },
  },
  keyValueInsights: {
    title: "Información de Key Value",
    refreshing: "Actualizando la información de Key Value",
    window: "Última hora · se actualiza cada 30 segundos",
    connectionHealth: "Disponibilidad (no es un ping de protocolo)",
    storage: "Almacenamiento usado / capacidad",
    noDisk: "Las instancias gratuitas de Key Value no persisten datos en disco",
    memory: "Memoria usada",
    connections: "Clientes conectados",
    accessibilitySummary:
      "%{metric}: %{value}, basado en %{points} observaciones",
    health: {
      available: "Disponible",
      creating: "Creándose",
      restarting: "Reiniciándose",
      unavailable: "No disponible",
      suspended: "Suspendido",
      unknown: "Desconocido",
    },
  },
  safeActions: {
    cardTitle: "Acciones seguras",
    title: "Confirmar acción",
    message:
      "Confirma esta acción exacta y su objetivo. La app no reintentará una mutación automáticamente.",
    serverConfirmation:
      "Este recurso protegido requiere una segunda confirmación. Frase del servidor: %{confirmation}",
    autoDeployOff:
      "El despliegue automático se desactivará en este servicio para evitar despliegues accidentales.",
    confirm: "Confirmar",
    cancel: "Cancelar",
    pending: "Enviando…",
    accepted: "El servidor aceptó la acción. Esperando el nuevo estado…",
    noneAvailable:
      "No hay ninguna acción segura disponible en el estado actual.",
    dismiss: "Descartar",
    refreshFirst: "Actualizar primero",
    actions: {
      triggerDeploy: "Desplegar lo último",
      cancelDeploy: "Cancelar despliegue activo",
      rollbackDeploy: "Revertir despliegue",
      restartService: "Reiniciar servicio",
      suspendService: "Suspender servicio",
      resumeService: "Reanudar servicio",
      restartDatabase: "Reiniciar Postgres",
      suspendDatabase: "Suspender Postgres",
      resumeDatabase: "Reanudar Postgres",
      suspendKeyValue: "Suspender Key Value",
      resumeKeyValue: "Reanudar Key Value",
    },
    feedback: {
      success:
        "El servidor aceptó la acción. El estado actualizado seguirá refrescándose desde el servidor.",
      acceptedUnverified:
        "El servidor aceptó la acción, pero esta API no puede demostrar que la acción se completó. Sigue comprobando el estado actual.",
      authorizationDenied:
        "No tienes autorización para realizar esta acción. No se dio por hecho ningún éxito.",
      conflict:
        "El estado del recurso cambió, por lo que la acción no se envió. Actualiza y revísalo de nuevo.",
      timeoutUnknown:
        "La respuesta agotó el tiempo de espera y es posible que se haya confirmado. Actualiza el estado del servidor antes de crear otra confirmación.",
      auditPending:
        "La acción se confirmó, pero su resultado de auditoría sigue pendiente.",
      auditUnavailable:
        "El resultado de la acción está incompleto porque el estado de auditoría no está disponible.",
      failed:
        "La acción falló. El estado actual del servidor no se modificó localmente.",
      canceled: "La acción pendiente se canceló localmente.",
    },
  },
  resourceActions: {
    blocked: {
      protectedConfirmation:
        "Este recurso protegido necesita una confirmación adicional antes de poder ejecutar esta acción.",
      suspended:
        "No disponible mientras el recurso está suspendido. Reanúdalo primero.",
      alreadySuspended:
        "Este recurso ya está suspendido, así que no hay nada que suspender.",
      noActiveDeploy:
        "Ahora mismo no hay ningún despliegue activo que cancelar.",
      noActiveRun: "Ahora mismo no hay ninguna ejecución activa que cancelar.",
      noEligibleRollbackTarget:
        "Ningún despliegue anterior es apto como destino de reversión.",
      billingBlocked:
        "La facturación requiere atención antes de poder ejecutar esta acción. Resuélvelo en el panel.",
      notSuspended:
        "Este recurso no está suspendido, así que no hay nada que reanudar.",
      expired:
        "El plan gratuito venció, por lo que este recurso sigue suspendido. Cambia a un plan de pago para reanudarlo.",
      recoveryFailed:
        "La recuperación de esta base de datos falló, por lo que permanece en este estado hasta que se elimine. Elimínala e inicia una nueva recuperación.",
      freeHoursExhausted:
        "Este espacio de trabajo agotó sus horas de instancia gratuitas del mes, por lo que este servicio sigue suspendido. Los servicios gratuitos se reanudan el próximo mes, o cambia a un plan de pago para ejecutarlo ahora.",
      bandwidthExhausted:
        "Este espacio de trabajo agotó el ancho de banda incluido del mes, por lo que este servicio sigue suspendido. Los servicios se reanudan el próximo mes, o agrega un método de pago para ejecutarlos ahora.",
      highEgress:
        "Este servicio web gratuito envió un volumen inusualmente alto de tráfico a internet, por lo que sigue suspendido. Mejora su plan de cómputo para ejecutarlo.",
      paidPlanRequired:
        "El acceso Shell requiere un plan de cómputo de pago. Los servicios gratuitos no tienen SSH ni shell.",
      scalePlanRequired:
        "Las reglas de IP de entrada para servicios web y sitios estáticos requieren el plan Scale o superior.",
      noRunningInstance:
        "Este servicio aún no tiene ningún despliegue publicado. Despliégalo primero o espera a que se publique un despliegue en curso.",
      noSuccessfulBuild:
        "Aún no se detectó ninguna compilación exitosa. Espera a que el primer despliegue se publique.",
      buildSourceNotBuilt:
        "La fuente de compilación de este servicio aún no se ha compilado. Compílala primero.",
      diskAttached:
        "Este servicio ya tiene un disco. Un servicio solo puede tener uno.",
      multipleInstances:
        "Los servicios con un disco persistente solo pueden ejecutar una instancia. Reduce la escala a 1 instancia antes de añadir un disco.",
      autoscalingEnabled:
        "Los servicios con un disco persistente no pueden usar escalado automático. Desactiva el escalado automático antes de añadir un disco.",
      diskRestoreInProgress:
        "Ya se está restaurando un snapshot en este disco. Espera a que termine esa restauración.",
      unavailable:
        "El servidor no pudo confirmar esta acción en este momento. Inténtalo de nuevo.",
      generic:
        "El servidor no permite esta acción en este momento. Inténtalo de nuevo.",
    },
  },
  sessions: {
    title: "Sesiones de agente",
    body: "Asigna y supervisa el trabajo de agentes de programación desde tu teléfono.",
    gated: "Requiere la fase 1 de ADR047",
  },
  agentSessions: {
    heading: "Tus agentes, de un vistazo",
    description:
      "Sigue el progreso, revisa resultados o inicia una nueva tarea.",
    newShort: "Nueva",
    loading: "Cargando sesiones…",
    refreshError:
      "No se pudo actualizar. Se muestran las sesiones cargadas anteriormente.",
    unavailable: "No se pudieron cargar las sesiones. Inténtalo de nuevo.",
    loadMore: "Cargar más",
    emptyTitle: "Aún no hay sesiones de agente",
    emptyBody:
      "Asigna una tarea de agente de programación a un repositorio desde tu teléfono.",
    phase: {
      creating: "Iniciando",
      running: "En ejecución",
      resuming: "Reanudando",
      redispatching: "Reenviando",
      completed: "Completada",
      failed: "Fallida",
      canceling: "Cancelando",
      canceled: "Cancelada",
      unknown: "Desconocido",
    },
    composer: {
      new: "Nueva sesión",
      title: "Nueva sesión de agente",
      close: "Cerrar",
      repo: "Repositorio",
      agent: "Agente",
      agentAuto: "Auto",
      model: "Modelo",
      modelDefault: "%{model} (predeterminado)",
      sandbox: "Sandbox",
      sandboxOption: "%{name} · %{cpu} CPU, %{memory} GB de memoria",
      sandboxDefault: "%{template} (predeterminado)",
      pickerDone: "Listo",
      pickerCancel: "Cancelar",
      searchRepo: "Buscar repositorios",
      searchEmpty: "Ningún repositorio coincide",
      prompt: "Tarea",
      promptPlaceholder: "Pregunta lo que quieras",
      submit: "Asignar tarea",
      submitted: "Sesión asignada.",
      openSession: "Abrir sesión",
      reposError: "No se pudieron cargar los repositorios.",
      noRepos:
        "Aún no hay repositorios. Da a la GitHub App de bex acceso a un repositorio en el escritorio.",
      refreshError:
        "No se pudo actualizar. Se muestran las opciones cargadas anteriormente.",
      setupError:
        "No se pudo cargar la configuración. Comprueba tu conexión e inténtalo de nuevo.",
      setupTitle: "Termina la configuración en el escritorio",
      needGithub: "Conecta GitHub en el escritorio para abrir pull requests.",
      needModelKey:
        "Un administrador del espacio de trabajo debe añadir una clave de proveedor de modelos en Configuración → Agentes del espacio de trabajo en el panel web para ejecutar sesiones.",
      notEnabledTitle: "Las sesiones de agente no están configuradas",
      notEnabled:
        "Esta plataforma no ha habilitado las sesiones de agente en la nube. Pide a tu operador que configure el gateway de sesiones de agente.",
      connectGithub: "Conectar GitHub",
    },
    detail: {
      title: "Sesión",
      overview: "Resumen",
      phase: "Fase",
      updated: "Actualizado %{time}",
      unavailable: "Esta sesión no está disponible.",
      notFoundTitle: "Sesión no encontrada",
      notFoundBody:
        "Esta sesión no existe en este espacio de trabajo o no tienes acceso a ella.",
      failure: "Fallo",
      deliveryNote: "Los cambios no se entregaron por completo",
      pullRequest: "Pull request",
      draftPr: "Pull request en borrador",
      openPr: "Abrir en GitHub",
      cancel: "Cancelar sesión",
      refreshError:
        "No se pudo actualizar. Se muestran los detalles de sesión cargados anteriormente.",
      stale:
        "Los detalles de la sesión pueden estar desactualizados. Desliza hacia abajo para actualizar.",
    },
  },
  auth: {
    loadingTitle: "Abriendo bex",
    loadingBody: "Restaurando tu sesión segura.",
    signInTitle: "Inicia sesión en bex",
    signInBody:
      "Continúa en el navegador del sistema. La app nunca ve tu contraseña ni tu respuesta de MFA.",
    signInAction: "Continuar de forma segura",
    signInError:
      "El inicio de sesión no se completó. Comprueba tu conexión e inténtalo de nuevo.",
    callbackTitle: "Finalizando el inicio de sesión",
    callbackBody: "Protegiendo tu sesión y abriendo bex.",
    expiredTitle: "La sesión necesita conexión",
    expiredBody:
      "Tu token de acceso caducó mientras bex estaba sin conexión. Vuelve a conectarte para renovarlo de forma segura.",
    retry: "Reintentar",
    signOutUnconfirmed:
      "Se cerró la sesión en este dispositivo, pero bex no pudo avisar al servidor. Lo intentará de nuevo cuando recuperes la conexión. Si cierras la app antes, revoca bex mobile en Configuración → Agentes conectados, en dashboard.bex.co.",
    signOut: "Cerrar sesión",
  },
  invite: {
    title: "Invitación al espacio de trabajo",
    organizationTitle: "Invitación a la organización",
    received: {
      title: "Invitaciones para ti",
      from: "%{inviter} te invitó a %{name}",
      to: "Te han invitado a unirte a %{name}",
      open: "Ir al espacio de trabajo",
    },
    loading: "Protegiendo esta invitación en tu dispositivo.",
    signInBody:
      "Inicia sesión en el navegador del sistema con la dirección de correo que recibió esta invitación y vuelve aquí para revisarla.",
    signIn: "Inicia sesión para revisar",
    notNow: "Ahora no",
    signInError:
      "El inicio de sesión no se completó. La invitación sigue protegida en este dispositivo para que puedas intentarlo de nuevo.",
    reading: "Cargando esta invitación.",
    readyBody:
      "Al aceptar, tu cuenta actual de bex obtiene el acceso que describe este enlace de un solo uso. Solo puede aceptarla la dirección de correo a la que se envió.",
    accept: "Aceptar invitación",
    accepting: "Aceptando esta invitación una sola vez. Mantén la app abierta.",
    retryTitle: "Invitación no confirmada",
    retry: "Intentar aceptar de nuevo",
    retryable: {
      transport:
        "La respuesta terminó antes de que bex pudiera confirmar el resultado. La invitación sigue protegida; reintenta explícitamente cuando tengas conexión.",
      unavailable:
        "bex no está disponible temporalmente. La invitación sigue protegida; reintenta explícitamente cuando tengas conexión.",
    },
    acceptedTitle: "Invitación aceptada",
    acceptedBody: "Te has unido a %{name}.",
    alreadyMember: "Ya eres miembro de %{name}.",
    refreshFailed:
      "La invitación se aceptó, pero no se pudo actualizar la lista de espacios de trabajo. Al volver a abrir Estado se reintentará.",
    openWorkspace: "Abrir Estado",
    failedTitle: "Invitación no disponible",
    showWaiting: "Ver la invitación pendiente",
    empty:
      "No hay ninguna invitación pendiente. Abre el enlace de tu correo de invitación.",
    failures: {
      invalid: "Este enlace de invitación no es válido o ya no existe.",
      expired:
        "Esta invitación ha caducado. Pide a un administrador del espacio de trabajo que la reenvíe.",
      "already-accepted": "Esta invitación de un solo uso ya se aceptó.",
      "plan-limit":
        "El plan actual del espacio de trabajo o su límite de puestos no permite aceptar esta invitación. Pide a un administrador que lo resuelva y reenvíe la invitación.",
      "email-mismatch":
        "Esta invitación se envió a otra dirección de correo electrónico. Cambia de cuenta para aceptarla.",
      "email-unverified":
        "Verifica la dirección de correo de tu cuenta en dashboard.bex.co y vuelve a abrir la invitación.",
      "guest-limit":
        "Un invitado solo puede pertenecer a un espacio de trabajo de esta organización. Pide a un administrador de la organización que cambie tu acceso.",
      authorization:
        "Tu cuenta actual no está autorizada para aceptar esta invitación.",
      "subject-changed":
        "La cuenta con sesión iniciada cambió, por lo que se borró la invitación guardada. Abre de nuevo el enlace original con la cuenta prevista.",
      failed:
        "bex rechazó esta invitación. No se dio por hecha ninguna pertenencia.",
      storage:
        "Este dispositivo no pudo proteger ni borrar la invitación. La app no intentará aceptarla.",
    },
  },
  workspace: {
    current: "Espacio de trabajo",
    choose: "Elegir espacio de trabajo",
    switchLabel:
      "Cambiar de espacio de trabajo. Espacio de trabajo actual: %{name}",
    confirm: "Cambiar",
    cancel: "Cancelar",
    offline:
      "Sin conexión. Se muestra el espacio de trabajo actual sin datos del inquilino en caché.",
    loadingBody: "Comprobando tu pertenencia al espacio de trabajo de bex.",
    switchingTitle: "Cambiando de espacio de trabajo",
    switchingBody:
      "Borrando el espacio de trabajo anterior antes de abrir el siguiente.",
    emptyTitle: "Aún no hay espacio de trabajo",
    emptyBody:
      "Únete a un espacio de trabajo o crea uno en bex.co y vuelve a intentarlo.",
    errorTitle: "Espacio de trabajo no disponible",
    errorBody: "bex no pudo cargar tu espacio de trabajo. Inténtalo de nuevo.",
    offlineTitle: "El espacio de trabajo necesita conexión",
    offlineBody:
      "Vuelve a conectarte para cargar los datos del espacio de trabajo de forma segura.",
  },
  drawer: {
    openMenu: "Abrir menú",
    openMenuHint: "Muestra tus espacios de trabajo y tu cuenta",
    menuLabel: "Menú de espacio de trabajo y cuenta",
    opened: "Menú abierto",
    closeBackdrop: "Cerrar menú",
    workspaces: "Espacios de trabajo",
    workspaceRow: "%{name}, %{status}",
    noStatus: "sin rol ni plan",
    roles: {
      admin: "Administrador",
      developer: "Desarrollador",
      contributor: "Colaborador",
      viewer: "Lector",
      billing: "Facturación",
    },
    plans: {
      hobby: "Hobby",
      pro: "Pro",
      scale: "Scale",
      enterprise: "Enterprise",
      free: "Gratis",
    },
    signedIn: "Sesión iniciada",
    identityLoading: "Cargando tu cuenta…",
    identityOffline:
      "Sin conexión: los datos de la cuenta no están disponibles",
    identityUnavailable: "Datos de la cuenta no disponibles",
    identityRetry: "Reintentar",
    identityAccessibility: "Sesión iniciada como %{primary} %{secondary}",
    logout: "Cerrar sesión",
    logoutConfirmTitle: "¿Cerrar sesión?",
    logoutConfirmMessage:
      "Tendrás que volver a iniciar sesión para supervisar tus espacios de trabajo.",
  },
  settings: {
    title: "Configuración",
    open: "Abrir configuración",
    close: "Cerrar configuración",
    colorScheme: "Esquema de color",
    themeSystem: "Sistema",
    themeLight: "Claro",
    themeDark: "Oscuro",
    language: "Idioma",
    version: "Versión %{version}",
  },
  deepLink: {
    invalidTitle: "Enlace de bex no válido",
    invalidBody:
      "Este enlace no contiene un identificador de recurso de bex válido.",
    serviceTitle: "Servicio",
    serviceBody:
      "Los detalles de supervisión del servicio llegan en el próximo hito.",
    sessionTitle: "Sesión de agente",
    sessionBody:
      "Los detalles de supervisión de sesiones llegan con las operaciones de agentes.",
  },
  logs: {
    title: "Logs en vivo",
    description:
      "Ponte al día con los logs recientes de la app, el build, el predespliegue y las solicitudes, y luego sigue la salida en vivo sin abrir un shell.",
    open: "Inspeccionar logs",
    back: "Volver a la evidencia del servicio",
    searchLabel: "Buscar en los logs",
    searchPlaceholder: "Buscar mensajes, o %{example}",
    pause: "Pausar",
    follow: "Seguir",
    storeUnavailable:
      "Estos filtros de logs requieren el almacén de logs duradero.",
    unavailable:
      "Los logs no están disponibles. Comprueba tu conexión e inténtalo de nuevo.",
    empty: "No hay líneas de log en este intervalo.",
    emptySearch:
      "Ninguna línea de log de este intervalo coincide con esta búsqueda.",
    searchHelp:
      "Las palabras solo buscan en el mensaje de una línea. Filtros para el resto: %{fields}. Ejemplo: %{example}",
    searchRequests:
      "Para buscar solicitudes por ruta o estado, elige «%{type}».",
    invalidSearch:
      "Esta búsqueda no es válida. Revisa el texto después de cada dos puntos y entre barras.",
    updating: "Actualizando resultados…",
    skipped:
      "Llegaron demasiadas líneas durante la pausa. Solo se muestran las más recientes.",
    type: {
      all: "Todos",
      app: "App",
      build: "Build",
      predeploy: "Predespliegue",
      request: "Solicitud",
    },
    phase: {
      idle: "Seguimiento de logs detenido",
      catching_up: "Cargando logs recientes…",
      connecting: "Conectando con los logs en vivo…",
      live: "En vivo",
      reconnecting: "Reconectando con los logs en vivo…",
      polling: "Se actualiza cada pocos segundos",
      error: "Seguimiento de logs no disponible",
    },
  },
  common: {
    back: "Volver",
    cancel: "Cancelar",
    notFoundTitle: "Esta pantalla no existe",
    crashTitle: "Esta pantalla dejó de funcionar",
    crashBody:
      "El error es de la app, no de tus servicios. Inténtalo de nuevo.",
    backToStatus: "Volver a Estado",
    seeAll: "Ver todo",
    notEnoughChartData: "No hay datos suficientes",
  },
};

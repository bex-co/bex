const esNotifications: Record<string, string> = {
  "notifications.pageDescription":
    "Elige qué eventos te llegan y por dónde: correo electrónico, la app móvil de bex o este navegador.",
  "notifications.emailTitle": "Correo electrónico",
  "notifications.sectionNavigation": "Secciones de notificaciones",
  "notifications.title": "Notificaciones",
  "notifications.description":
    "Recibe un correo cuando un despliegue de uno de tus servicios falle, y cuando algo falle en tiempo de ejecución. Son tus propias preferencias: cada miembro del espacio de trabajo configura las suyas de forma independiente.",
  "notifications.deployFailed": "Fallos",
  "notifications.deployFailedHint":
    "Envíame un correo cuando falle un despliegue, un servicio deje de estar en buen estado, falle una ejecución de cron, falle la descarga de una imagen o falle la sincronización de un Blueprint.",
  "notifications.errorTitle":
    "No se pudo cargar la configuración de notificaciones",
  "notifications.errorBody": "Algo salió mal. Inténtalo de nuevo.",
  "notifications.updateError": "No se pudo guardar tu preferencia",
  "notifications.pushTitle": "Notificaciones push móviles",
  "notifications.bexExtension": "extensión de bex",
  "notifications.pushDescription":
    "Controla las alertas móviles de bex, su urgencia, el horario de entrega y las excepciones por servicio. Las preferencias de correo de arriba no cambian.",
  "notifications.pushEnabled": "Activar notificaciones push móviles",
  "notifications.pushEnabledHint":
    "Envía alertas a tus dispositivos móviles de bex registrados.",
  "notifications.pushUnavailable":
    "La entrega de notificaciones push no está configurada en este servidor de bex",
  "notifications.pushUnavailableHint":
    "Puedes preparar y guardar la política ahora, pero los dispositivos registrados no podrán recibir notificaciones hasta que un operador configure el proveedor de push.",
  "notifications.webPushTitle": "Notificaciones del navegador",
  "notifications.webPushDescription":
    "Recibe las mismas alertas en este navegador. Los filtros de eventos y las horas de silencio son los que definiste en Notificaciones push móviles; no hay una segunda política.",
  "notifications.webPushUnsupported":
    "Este navegador no admite notificaciones push web.",
  "notifications.webPushUnconfigured":
    "Este servidor de bex no ha activado las notificaciones push del navegador.",
  "notifications.webPushDenied":
    "Las notificaciones están bloqueadas para este sitio. Permítelas en la configuración del navegador y vuelve a intentarlo.",
  "notifications.webPushError":
    "No se pudieron actualizar las notificaciones del navegador. Inténtalo de nuevo.",
  "notifications.webPushResumeRefused":
    "Las notificaciones del navegador no se reactivaron al iniciar sesión.",
  "notifications.webPushOn":
    "Este navegador recibe las alertas de este espacio de trabajo.",
  "notifications.webPushOff":
    "Este navegador no recibe las alertas de este espacio de trabajo.",
  "notifications.webPushEnable": "Activar en este navegador",
  "notifications.webPushDisable": "Desactivar en este navegador",
  "notifications.pushEvents": "Filtros de eventos",
  "notifications.pushEventsHint":
    "Solo los tipos de evento seleccionados con una urgencia igual o superior a la urgencia mínima pueden generar una notificación push.",
  "notifications.pushEventNotSentYet":
    "Aún no se envía: hoy nada envía este evento.",
  "notifications.pushEventNotSentYetShort": "Aún no se envía",
  "notifications.pushEventFiltered":
    "No se envía por push mientras la urgencia mínima sea {minimum}.",
  "notifications.pushFilteredTitle":
    "Algunos eventos seleccionados no se enviarán por push",
  "notifications.pushFilteredEvent":
    "{event} es {urgency} y no se enviará por push mientras la urgencia mínima sea {minimum}.",
  "notifications.pushFilteredServiceEvent":
    "{service}: {event} es {urgency} y no se enviará por push mientras la urgencia mínima de este servicio sea {minimum}.",
  "notifications.pushOverrideFiltered_one":
    "{count} evento seleccionado no se enviará por push para este servicio mientras su urgencia mínima sea {minimum}.",
  "notifications.pushOverrideFiltered_many":
    "{count} de eventos seleccionados no se enviarán por push para este servicio mientras su urgencia mínima sea {minimum}.",
  "notifications.pushOverrideFiltered_other":
    "{count} eventos seleccionados no se enviarán por push para este servicio mientras su urgencia mínima sea {minimum}.",
  "notifications.pushEventDeployFailed": "Despliegue fallido",
  "notifications.pushEventServerFailed": "El servicio se bloqueó",
  "notifications.pushEventCronFailed": "Ejecución de cron fallida",
  "notifications.pushEventDeployStarted": "Despliegue iniciado",
  "notifications.pushEventDeploySucceeded": "Despliegue correcto",
  "notifications.pushEventServerAvailable": "Servicio recuperado",
  "notifications.pushEventServiceSuspended": "Servicio suspendido",
  "notifications.pushEventServiceResumed": "Servicio reanudado",
  "notifications.pushEventAgentNeedsDecision":
    "El agente necesita una decisión",
  "notifications.pushEventAgentPrReady": "PR del agente listo",
  "notifications.pushEventAgentFailed": "Sesión del agente fallida",
  "notifications.pushEventAgentAutomationPaused": "Automatización en pausa",
  "notifications.pushEventPostgresUnavailable": "Base de datos no disponible",
  "notifications.pushEventPostgresAvailable": "Base de datos recuperada",
  "notifications.pushEventKeyValueUnhealthy": "Key Value en mal estado",
  "notifications.pushEventKeyValueAvailable": "Key Value recuperado",
  "notifications.pushEventPostgresBackupFailed":
    "Falló la copia de seguridad de la base de datos",
  "notifications.pushEventPostgresRestoreFailed":
    "Falló la restauración de la base de datos",
  "notifications.pushEventPostgresUpgradeFailed":
    "Falló la actualización de la base de datos",
  "notifications.pushMinimumUrgency": "Urgencia mínima",
  "notifications.pushUrgencyRoutine": "Rutinaria",
  "notifications.pushUrgencyImportant": "Importante",
  "notifications.pushUrgencyCritical": "Crítica",
  "notifications.pushTimezone": "Zona horaria IANA",
  "notifications.pushTimezonePlaceholder": "America/Los_Angeles",
  "notifications.pushMaxDeferral": "Aplazamiento máximo (horas)",
  "notifications.pushWorkingHours": "Horario laboral",
  "notifications.pushWorkingHoursHint":
    "Si se define, las alertas no críticas esperan hasta uno de estos intervalos.",
  "notifications.pushQuietHours": "Horas de silencio",
  "notifications.pushQuietHoursHint":
    "Las alertas no críticas esperan mientras haya un intervalo de silencio activo.",
  "notifications.weekdayMonday": "Lun",
  "notifications.weekdayTuesday": "Mar",
  "notifications.weekdayWednesday": "Mié",
  "notifications.weekdayThursday": "Jue",
  "notifications.weekdayFriday": "Vie",
  "notifications.weekdaySaturday": "Sáb",
  "notifications.weekdaySunday": "Dom",
  "notifications.pushRangeStart": "Inicio del intervalo",
  "notifications.pushRangeEnd": "Fin del intervalo",
  "notifications.pushRemoveRange": "Quitar intervalo de tiempo",
  "notifications.pushAddRange": "Añadir intervalo de tiempo",
  "notifications.pushOverrides": "Excepciones por servicio",
  "notifications.pushOverridesHint":
    "Los campos omitidos heredan la configuración de arriba; una lista de eventos vacía silencia ese servicio.",
  "notifications.pushRemoveOverride": "Quitar excepción del servicio",
  "notifications.pushOverrideEnabled": "Entrega",
  "notifications.pushInherit": "Heredar",
  "notifications.pushOn": "Activada",
  "notifications.pushOff": "Desactivada",
  "notifications.pushExactEvents": "Anular con una lista exacta de eventos",
  "notifications.pushAddOverride": "Añadir una excepción de servicio…",
  "notifications.pushSave": "Guardar configuración de push",
  "notifications.pushUnsaved": "Cambios sin guardar",
  "notifications.pushDiscardTitle":
    "¿Descartar los cambios en la configuración de push?",
  "notifications.pushDiscardBody":
    "Estos cambios no se han guardado y se perderán si te vas.",
  "notifications.pushKeepEditing": "Seguir editando",
  "notifications.pushDiscard": "Descartar y salir",
  "notifications.pushSaved": "Configuración de push guardada",
  "notifications.pushUpdateError":
    "No se pudo guardar la configuración de push",
  "notifications.pushErrorTitle": "No se pudo cargar la configuración de push",
  "notifications.pushInvalidTimezone":
    "Introduce una zona horaria IANA válida, como America/Los_Angeles.",
  "notifications.pushInvalidDeferral":
    "El aplazamiento máximo debe estar entre 0.5 y 168 horas.",
  "notifications.pushInvalidEvents":
    "El filtro de eventos contiene un valor no admitido.",
  "notifications.pushInvalidUrgency": "Selecciona una urgencia válida.",
  "notifications.pushInvalidRange":
    "Cada intervalo de tiempo necesita días de la semana, horas de inicio y fin válidas, y extremos distintos.",
  "notifications.pushTooManyRules":
    "Hay demasiados intervalos de horario o excepciones de servicio.",
  "notifications.pushInvalidService":
    "Las excepciones de servicio deben ser únicas y hacer referencia a un servicio válido.",
  "notifications.pushEmptyOverride":
    "Cada excepción de servicio debe cambiar la entrega, la urgencia o los eventos.",
  "notifications.workspaceTitle": "Notificaciones",
  "notifications.workspaceDescription":
    "Valores predeterminados para todos los servicios. Un servicio puede anularlos en su configuración.",
  "notifications.workspaceReadOnly":
    "Solo los administradores del espacio de trabajo pueden cambiar estos valores predeterminados.",
  "notifications.workspaceEmailLabel": "Notificaciones por correo",
  "notifications.workspaceEmailHint":
    "Si está desactivado, no se envía ningún correo de notificación, sin importar la configuración de cada servicio.",
  "notifications.slackLabel": "Slack",
  "notifications.slackHint":
    "Publica las notificaciones de este espacio de trabajo en un canal de Slack.",
  "notifications.slackConnectedHint": "Publicando en #{channel} de {team}.",
  "notifications.slackBrokenHint":
    "Slack rechazó el último mensaje a #{channel} de {team}. Vuelve a conectar para reanudar.",
  "notifications.slackConnect": "Conectar Slack",
  "notifications.slackReconnect": "Volver a conectar",
  "notifications.slackDisconnect": "Desconectar",
  "notifications.slackDisconnectTitle": "¿Desconectar Slack?",
  "notifications.slackDisconnectBody":
    "Las notificaciones dejan de publicarse en #{channel} y bex elimina el webhook guardado.",
  "notifications.slackDisconnectCancel": "Cancelar",
  "notifications.slackDisconnected": "Slack desconectado",
  "notifications.slackConnectFailed":
    "No se pudo iniciar la conexión con Slack. Inténtalo de nuevo.",
  "notifications.slackDisconnectFailed":
    "No se pudo desconectar Slack. Inténtalo de nuevo.",
  "notifications.slackResultConnected": "Slack está conectado.",
  "notifications.slackResultDismiss": "Descartar",
  "notifications.slackErrorRestart":
    "Este enlace de Slack caducó, ya se usó o lo inició otro usuario. Empieza de nuevo con Conectar Slack.",
  "notifications.slackErrorNotAdmin":
    "Solo los administradores del espacio de trabajo pueden conectar Slack.",
  "notifications.slackErrorLoginRequired":
    "Vuelve a iniciar sesión en bex con un método de inicio de sesión que este espacio de trabajo permita y empieza de nuevo con Conectar Slack.",
  "notifications.slackErrorDeclined": "Slack no completó la autorización.",
  "notifications.slackErrorFailed":
    "No se pudo conectar Slack. Inténtalo de nuevo.",
  "notifications.workspaceLevelLabel":
    "Notificaciones predeterminadas de los servicios",
  "notifications.workspaceLevelHint":
    "Lo que envían los servicios que usan el valor predeterminado del espacio de trabajo.",
  "notifications.levelAll": "Todas las notificaciones",
  "notifications.levelAllHint":
    "Fallos, además de despliegues que comienzan y pasan a estar activos, y recuperaciones.",
  "notifications.levelFailure": "Solo notificaciones de fallos",
  "notifications.levelFailureHint":
    "Despliegues fallidos, servicios en mal estado, ejecuciones de cron fallidas y discos llenos.",
  "notifications.levelNone": "Ninguna",
  "notifications.levelNoneHint": "No enviar notificaciones de estos servicios.",
  "notifications.workspaceSave": "Guardar",
  "notifications.workspaceSaved":
    "Valores predeterminados de notificaciones guardados",
  "notifications.workspaceSaveFailed":
    "No se pudieron guardar los valores predeterminados de notificaciones. Inténtalo de nuevo.",
  "notifications.workspaceLoadFailed":
    "No se pudieron cargar los valores predeterminados de notificaciones del espacio de trabajo.",
  "notifications.workspaceRetry": "Reintentar",
  "notifications.overridesTitle": "Excepciones de notificaciones",
  "notifications.overridesDescription":
    "Servicios con su propia configuración de notificaciones, que se aplica en lugar del valor predeterminado del espacio de trabajo.",
  "notifications.overridesEmpty":
    "Ningún servicio anula el valor predeterminado del espacio de trabajo.",
  "notifications.overridesError":
    "No se pudieron cargar los servicios que anulan el valor predeterminado.",
};

export default esNotifications;

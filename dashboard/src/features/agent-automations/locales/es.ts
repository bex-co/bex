const esAgentAutomations: Record<string, string> = {
  "agentAutomations.pageTitle": "Automatizaciones",
  "agentAutomations.detailTitle": "Automatización",
  "agentAutomations.pageDescription":
    "Inicia una sesión de agente según una programación. Cada ejecución usa la tarea y la configuración que guardes aquí.",
  "agentAutomations.create": "Crear automatización",
  "agentAutomations.createTitle": "Crear automatización",
  "agentAutomations.editTitle": "Editar automatización",
  "agentAutomations.createSubmit": "Crear automatización",
  "agentAutomations.editSubmit": "Guardar cambios",
  "agentAutomations.createDenied":
    "Solo los miembros con el rol de desarrollador o superior pueden crear automatizaciones.",
  "agentAutomations.backToList": "Volver a las automatizaciones",
  "agentAutomations.backToAutomation": "Volver a la automatización",
  "agentAutomations.tabMine": "Mías",
  "agentAutomations.tabAll": "Todas",
  "agentAutomations.emptyMineTitle": "Aún no tienes automatizaciones",
  "agentAutomations.emptyAllTitle":
    "Este espacio de trabajo aún no tiene automatizaciones",
  "agentAutomations.emptyBody":
    "Una automatización inicia una sesión de agente según una programación, por ejemplo cada día laborable a las 09:00, con la tarea, el repositorio y los límites que elijas.",
  "agentAutomations.loadMore": "Cargar más",
  "agentAutomations.loadFailed": "No se pudieron cargar las automatizaciones.",
  "agentAutomations.retry": "Reintentar",
  "agentAutomations.forbidden":
    "Solo los miembros con el rol de desarrollador o superior pueden usar las automatizaciones.",
  "agentAutomations.notFound": "Esta automatización no existe o se eliminó.",
  "agentAutomations.noTrigger": "Sin programación",
  "agentAutomations.nextRun": "Próxima ejecución",
  "agentAutomations.lastRun": "Última ejecución",
  "agentAutomations.neverRun": "nunca",
  "agentAutomations.lastSession": "Ver sesión",
  "agentAutomations.pauseLabel": "Pausar {name}",
  "agentAutomations.resumeLabel": "Reanudar {name}",
  "agentAutomations.pausedBadge": "En pausa",
  "agentAutomations.ended": "Finalizada",
  "agentAutomations.active": "Activa",
  "agentAutomations.paused.repeated_failures": "En pausa: fallos repetidos",
  "agentAutomations.paused.creator_lost_access":
    "En pausa: el creador perdió el acceso",
  "agentAutomations.paused.template_invalid": "En pausa: plantilla no válida",
  "agentAutomations.paused.app_disconnected":
    "En pausa: aplicación conectada desconectada",
  "agentAutomations.paused.unknown": "En pausa por la plataforma",
  "agentAutomations.pausedExplain.repeated_failures":
    "Esta automatización se pausó tras {failures} ejecuciones fallidas seguidas. Revisa el historial de ejecuciones, corrige la causa y reanúdala.",
  "agentAutomations.pausedExplain.creator_lost_access":
    "El miembro que creó esta automatización ya no tiene acceso para iniciar sesiones. Un administrador del espacio de trabajo puede hacerse cargo de ella, lo que la reanuda.",
  "agentAutomations.pausedExplain.template_invalid":
    "La plantilla de la sesión ya no supera la validación, por ejemplo porque cambió un secreto o un ajuste del modelo. Su creador puede editarla y luego reanudarla.",
  "agentAutomations.pausedExplain.app_disconnected":
    "La aplicación conectada que creó o modificó por última vez esta automatización se desconectó. Revisa lo que ejecuta y reanúdala para que siga su programación.",
  "agentAutomations.pausedExplain.unknown":
    "La plataforma pausó esta automatización. Reanúdala cuando se haya corregido la causa.",
  "agentAutomations.pausedToast": "{name} en pausa.",
  "agentAutomations.resumedToast": "{name} reanudada.",
  "agentAutomations.resumeTimePast":
    "No se puede reanudar {name}: la hora en que debía ejecutarse ya pasó. Edítala, elige otra hora y luego reanúdala.",
  "agentAutomations.resumeEnded":
    "No se puede reanudar {name}: a su programación no le quedan ejecuciones antes de la fecha de fin. Edítala, elige una fecha de fin posterior y luego reanúdala.",
  "agentAutomations.runStartedToast": "{name} inició una sesión.",
  "agentAutomations.runSettledToast": "Se ejecutó {name}: {outcome}.",
  "agentAutomations.tookOverToast": "Ahora eres propietario de {name}.",
  "agentAutomations.deletedToast": "{name} eliminada.",
  "agentAutomations.createdToast": "{name} creada.",
  "agentAutomations.updatedToast": "{name} guardada.",
  "agentAutomations.actionFailed": "No funcionó. Inténtalo de nuevo.",
  "agentAutomations.saveFailed":
    "No se pudo guardar la automatización. Inténtalo de nuevo.",
  "agentAutomations.actionsLabel": "Acciones de la automatización",
  "agentAutomations.runNow": "Ejecutar ahora",
  "agentAutomations.runNowPausedHint":
    "Reanuda esta automatización antes de ejecutarla.",
  "agentAutomations.pause": "Pausar",
  "agentAutomations.resume": "Reanudar",
  "agentAutomations.edit": "Editar",
  "agentAutomations.editCreatorOnly":
    "Solo el miembro que creó esta automatización puede editarla.",
  "agentAutomations.takeOver": "Hacerme cargo",
  "agentAutomations.takeOverAdminOnly":
    "Solo un administrador del espacio de trabajo que no haya creado esta automatización puede hacerse cargo de ella.",
  "agentAutomations.takeOverTitle": "¿Hacerte cargo de {name}?",
  "agentAutomations.takeOverBody":
    "Las ejecuciones futuras iniciarán sesiones como tú, con tu acceso, y la plantilla se comprobará de nuevo con tu acceso. Una automatización pausada porque su creador perdió el acceso se reanuda.",
  "agentAutomations.delete": "Eliminar",
  "agentAutomations.deleteTitle": "¿Eliminar {name}?",
  "agentAutomations.deleteBody":
    "Se eliminan la automatización y su historial de ejecuciones. Las sesiones que ya inició se conservan.",
  "agentAutomations.settingsTitle": "Configuración",
  "agentAutomations.row.status": "Estado",
  "agentAutomations.row.schedule": "Programación",
  "agentAutomations.row.nextRun": "Próxima ejecución",
  "agentAutomations.row.lastRun": "Última ejecución",
  "agentAutomations.row.createdBy": "Creada por",
  "agentAutomations.row.repo": "Repositorio",
  "agentAutomations.row.agent": "Agente",
  "agentAutomations.row.spendLimit": "Límite de gasto por ejecución",
  "agentAutomations.row.emailNotifications": "Notificaciones por correo",
  "agentAutomations.row.secrets": "Secretos",
  "agentAutomations.row.skills": "Skills",
  "agentAutomations.taskTitle": "Tarea",
  "agentAutomations.noRepo": "Ninguno (sesión solo de chat)",
  "agentAutomations.noSpendLimit": "Sin límite",
  "agentAutomations.none": "Ninguno",
  "agentAutomations.runsTitle": "Historial de ejecuciones",
  "agentAutomations.runsDescription":
    "Todas las ejecuciones programadas y manuales, las más recientes primero.",
  "agentAutomations.runsEmpty": "Aún no hay ejecuciones.",
  "agentAutomations.runs.fireAt": "Hora de disparo",
  "agentAutomations.runs.outcome": "Resultado",
  "agentAutomations.runs.session": "Sesión",
  "agentAutomations.runs.missed": "Omitidas",
  "agentAutomations.runs.error": "Error",
  "agentAutomations.runs.openSession": "Abrir sesión",
  "agentAutomations.outcome.started": "Iniciada",
  "agentAutomations.outcome.claimed": "En curso",
  "agentAutomations.outcome.skipped_overlap": "Omitida",
  "agentAutomations.outcome.failed_create": "Fallida",
  "agentAutomations.outcome.denied": "Denegada",
  "agentAutomations.outcome.didNotStart": "No se inició",
  "agentAutomations.outcome.unknown": "Desconocido",
  "agentAutomations.section.details": "Detalles",
  "agentAutomations.section.schedule": "Programación",
  "agentAutomations.section.scheduleDescription":
    "Cuándo se ejecuta la automatización. La zona horaria determina qué significan las 09:00.",
  "agentAutomations.section.session": "Sesión",
  "agentAutomations.section.sessionDescription":
    "La sesión de agente que inicia cada ejecución, con las mismas opciones que una sesión nueva en la página Agentes.",
  "agentAutomations.field.name": "Nombre",
  "agentAutomations.field.frequency": "Repetir",
  "agentAutomations.field.minute": "Minuto de la hora",
  "agentAutomations.field.at": "Hora",
  "agentAutomations.field.weekdays": "Días",
  "agentAutomations.field.runAt": "Fecha y hora",
  "agentAutomations.field.cron": "Expresión cron",
  "agentAutomations.field.timezone": "Zona horaria",
  "agentAutomations.field.endsOn": "Termina el (opcional)",
  "agentAutomations.field.task": "Tarea",
  "agentAutomations.field.repo": "Repositorio",
  "agentAutomations.field.agent": "Agente",
  "agentAutomations.field.model": "Modelo",
  "agentAutomations.field.template": "Sandbox",
  "agentAutomations.field.spendLimit": "Límite de gasto por ejecución (USD)",
  "agentAutomations.field.emailNotifications": "Notificaciones por correo",
  "agentAutomations.field.secrets": "Secretos",
  "agentAutomations.field.skills": "Skills",
  "agentAutomations.frequency.hour": "Cada hora",
  "agentAutomations.frequency.day": "Cada día",
  "agentAutomations.frequency.week": "Cada semana",
  "agentAutomations.frequency.once": "Una vez",
  "agentAutomations.frequency.custom": "Personalizada (cron)",
  "agentAutomations.emailNotifications.always": "Siempre",
  "agentAutomations.emailNotifications.on_failure": "En caso de fallo",
  "agentAutomations.emailNotifications.on_success": "En caso de éxito",
  "agentAutomations.emailNotifications.never": "Nunca",
  "agentAutomations.weekday.mon": "Lun",
  "agentAutomations.weekday.tue": "Mar",
  "agentAutomations.weekday.wed": "Mié",
  "agentAutomations.weekday.thu": "Jue",
  "agentAutomations.weekday.fri": "Vie",
  "agentAutomations.weekday.sat": "Sáb",
  "agentAutomations.weekday.sun": "Dom",
  "agentAutomations.help.name":
    "Letras minúsculas, dígitos y guiones simples, hasta 64 caracteres.",
  "agentAutomations.help.minute": "De 0 a 59.",
  "agentAutomations.help.runAt":
    "Se interpreta en la zona horaria elegida abajo ({zone}).",
  "agentAutomations.help.cron":
    "Cinco campos: minuto hora día-del-mes mes día-de-la-semana. Las ejecuciones no pueden estar a menos de 5 minutos de distancia.",
  "agentAutomations.help.endsOn":
    "El último día en que puede ejecutarse. Déjalo vacío para que se ejecute hasta que lo pauses.",
  "agentAutomations.help.task":
    "Lo que el agente debe hacer en cada ejecución. Menciona el resultado que esperas.",
  "agentAutomations.help.repo":
    "Opcional. Sin repositorio, cada ejecución es una sesión solo de chat. Cada ejecución trabaja en una rama bex-agent nueva.",
  "agentAutomations.help.spendLimit":
    "Un tope de gasto del modelo para cada ejecución. Obligatorio cuando las ejecuciones usan el modelo de la plataforma.",
  "agentAutomations.help.model":
    "El modelo que usa cada ejecución. Déjalo en el predeterminado para seguir el del espacio de trabajo.",
  "agentAutomations.help.modelUnoffered":
    "{model} ya no se ofrece en este espacio de trabajo: un administrador lo desactivó o salió del catálogo de la plataforma. Las ejecuciones usan en su lugar el predeterminado del espacio de trabajo, {fallback}. Elige un modelo ofrecido para guardar los cambios.",
  "agentAutomations.help.template":
    "La máquina que recibe el sandbox de cada ejecución. El predeterminado del espacio de trabajo sigue Configuración → Agentes en cada ejecución.",
  "agentAutomations.help.githubCli":
    "Si sus sesiones reciben gh. “Heredar” sigue “GitHub CLI para automatizaciones” en Configuración → Agentes.",
  "agentAutomations.help.emailNotifications":
    "Qué ejecuciones te envían un correo. Una pausa de la plataforma siempre lo hace.",
  "agentAutomations.field.includeFinalResponse":
    "Incluir la respuesta final del agente en el correo",
  "agentAutomations.help.includeFinalResponse":
    "Añade el último mensaje del agente al correo tras una ejecución que terminó o falló. Las respuestas largas se acortan.",
  "agentAutomations.row.finalResponse": "Respuesta final en el correo",
  "agentAutomations.finalResponse.included": "Incluida",
  "agentAutomations.finalResponse.notIncluded": "No incluida",
  "agentAutomations.help.secrets":
    "Secretos del espacio de trabajo que el agente recibe como variables de entorno. Añádelos en la configuración del espacio de trabajo.",
  "agentAutomations.noSecrets": "Sin secretos",
  "agentAutomations.noSkills": "Sin skills",
  "agentAutomations.placeholder.name": "nightly-dependency-check",
  "agentAutomations.placeholder.repo": "owner/repository",
  "agentAutomations.placeholder.model": "Predeterminado del espacio de trabajo",
  "agentAutomations.placeholder.template":
    "Predeterminado del espacio de trabajo",
  "agentAutomations.summary": "Se ejecuta: {schedule}",
  "agentAutomations.schedule.hour": "Cada hora en el minuto :{minute}",
  "agentAutomations.schedule.day": "Cada día a las {at}",
  "agentAutomations.schedule.week": "Cada {days} a las {at}",
  "agentAutomations.schedule.once": "Una vez el {when}",
  "agentAutomations.schedule.custom": "Cron {cron}",
  "agentAutomations.schedule.until": "hasta el {date}",
  "agentAutomations.problem.nameRequired": "Escribe un nombre.",
  "agentAutomations.problem.nameInvalid":
    "Usa letras minúsculas, dígitos y guiones simples, hasta 64 caracteres.",
  "agentAutomations.problem.nameTaken":
    "Ya existe una automatización con este nombre en este espacio de trabajo. Elige otro nombre.",
  "agentAutomations.problem.taskRequired": "Describe la tarea.",
  "agentAutomations.problem.spendLimit":
    "Escribe una cantidad mayor que 0 y hasta 100000, o déjalo vacío.",
  "agentAutomations.problem.spendLimitRequired":
    "Escribe una cantidad mayor que 0 y hasta 100000. Las ejecuciones con el modelo de la plataforma necesitan un límite de gasto.",
  "agentAutomations.problem.skills":
    "Los argumentos de un skill deben ser una sola línea de 4 KB como máximo.",
  "agentAutomations.problem.githubCliMandatory":
    "En este espacio de trabajo la desactivación de GitHub CLI es obligatoria, así que una automatización no puede activar gh. Elige “Desactivado” o “Heredar”.",
  "agentAutomations.problem.githubCliAdminRequired":
    "Solo un administrador del espacio de trabajo puede elegir o cambiar GitHub CLI para una automatización. Déjalo como estaba.",
  "agentAutomations.problem.timezone": "Elige una zona horaria válida.",
  "agentAutomations.problem.minute": "Escribe un minuto de 0 a 59.",
  "agentAutomations.problem.at": "Escribe una hora.",
  "agentAutomations.problem.weekdays": "Elige al menos un día.",
  "agentAutomations.problem.runAtRequired": "Elige una fecha y una hora.",
  "agentAutomations.problem.runAtPast": "Elige una hora en el futuro.",
  "agentAutomations.problem.cron":
    "Escribe cinco campos: minuto hora día-del-mes mes día-de-la-semana.",
  "agentAutomations.problem.endsOn": "Escribe una fecha válida.",
  "agentAutomations.problem.endsOnPast": "Elige una fecha en el futuro.",
  "agentAutomations.problem.cronInvalid":
    "Esta expresión no es válida. Los valores son minuto 0-59, hora 0-23, día del mes 1-31, mes 1-12 y día de la semana 0-6 (0 es domingo).",
  "agentAutomations.problem.cronTooFrequent":
    "Con esta expresión hay ejecuciones con menos de 5 minutos de diferencia. Deja al menos 5 minutos entre dos ejecuciones.",
  "agentAutomations.problem.endsOnTooEarly":
    "No hay ninguna ejecución hasta esta fecha. Elige una fecha posterior o deja el campo vacío.",
  "agentAutomations.startedBy": "Iniciada por una automatización",
};

export default esAgentAutomations;

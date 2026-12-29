const esAgentSessions: Record<string, string> = {
  "agentSessions.pageTitle": "Sesiones de agente",
  "agentSessions.colTask": "Tarea",
  "agentSessions.colPhase": "Fase",
  "agentSessions.colPr": "PR",
  "agentSessions.colCreated": "Creada",
  "agentSessions.prBadge": "#{number}",
  "agentSessions.prState.open": "Abierta",
  "agentSessions.prState.merged": "Fusionada",
  "agentSessions.prState.closed": "Cerrada",
  "agentSessions.prAutoMerge": "Fusión automática",
  "agentSessions.prMergeQueued": "En cola de fusión",
  "agentSessions.prMergeQueuedHint":
    "En la cola de fusión: GitHub la fusiona cuando llegue al frente.",
  "agentSessions.prAutoMergeEnabledBy":
    "Fusión automática activada por {login}",
  "agentSessions.prAutoMergeEnabled": "Fusión automática activada",
  "agentSessions.prAutoMergeHint":
    "GitHub la fusiona cuando pasen las revisiones y comprobaciones requeridas.",
  "agentSessions.prAutoMergeMethod.merge": "Crear un commit de fusión",
  "agentSessions.prAutoMergeMethod.squash": "Squash y fusionar",
  "agentSessions.prAutoMergeMethod.rebase": "Rebase y fusionar",
  "agentSessions.prStateFilter": "Filtrar por estado del pull request",
  "agentSessions.prStateFilterAny": "Cualquiera",
  "agentSessions.errorTitle": "No se pudieron cargar las sesiones.",
  "agentSessions.retry": "Reintentar",
  "agentSessions.emptyBody": "Las sesiones que inicies aparecerán aquí.",
  "agentSessions.emptyArchivedTitle": "No hay sesiones archivadas",
  "agentSessions.emptyArchivedBody":
    "Las sesiones que archives aparecerán aquí.",
  "agentSessions.emptyFilteredTitle": "No hay sesiones que coincidan",
  "agentSessions.emptyFilteredBody":
    "Prueba con otra fase o borra los filtros.",
  "agentSessions.clearFilters": "Borrar filtros",
  "agentSessions.phase.creating": "Creando",
  "agentSessions.phase.running": "En ejecución",
  "agentSessions.phase.resuming": "Reanudando",
  "agentSessions.phase.redispatching": "Reenviando",
  "agentSessions.phase.completed": "Completada",
  "agentSessions.phase.failed": "Fallida",
  "agentSessions.phase.canceling": "Cancelando",
  "agentSessions.phase.canceled": "Cancelada",
  "agentSessions.taskLabel": "Tarea",
  "agentSessions.taskPlaceholder": "Describe una tarea de programación…",
  "agentSessions.mentionButton": "Añadir repositorio o sesión",
  "agentSessions.repoChip": "Repositorio {repo}",
  "agentSessions.keyboardHint":
    "Intro para iniciar · Mayús+Intro para una nueva línea",
  "agentSessions.connectGitHubTitle": "Conecta GitHub para empezar",
  "agentSessions.connectGitHubBody":
    "Los agentes en la nube necesitan un repositorio de GitHub conectado. Conecta la GitHub App para este espacio de trabajo y vuelve para iniciar una sesión.",
  "agentSessions.connectGitHubSettings": "Configuración de GitHub",
  "agentSessions.exampleFixTests":
    "Corrige las pruebas que fallan y abre un PR en borrador",
  "agentSessions.exampleAddReadme":
    "Añade un README que explique cómo ejecutar el proyecto",
  "agentSessions.mentionCategoryRepos": "Repositorios",
  "agentSessions.mentionCategoryReposDesc":
    "Limita la sesión a un repositorio de GitHub conectado",
  "agentSessions.mentionCategorySessions": "Sesiones",
  "agentSessions.mentionCategorySessionsDesc":
    "Usa una sesión de agente anterior como contexto",
  "agentSessions.mentionNoResults": "Sin coincidencias",
  "agentSessions.mentionReposEmpty":
    "Aún no hay repositorios. Conecta una cuenta de GitHub o da a la GitHub App de bex acceso a un repositorio.",
  "agentSessions.mentionSessionsEmpty": "Aún no hay sesiones",
  "agentSessions.mentionConnected": "Conectado mediante la GitHub App",
  "agentSessions.mentionDefaultBranch": "Rama predeterminada: {branch}",
  "agentSessions.agentLabel": "Agente",
  "agentSessions.modelLabel": "Modelo",
  "agentSessions.modelDefaultOption": "{model} (predeterminado)",
  "agentSessions.modelFixed": "Este agente siempre usa {model}",
  "agentSessions.metaModel": "Modelo: {model}",
  "agentSessions.sandboxLabel": "Sandbox",
  "agentSessions.sandboxSize": "{cpu} CPU, {memory} GB de memoria",
  "agentSessions.sandboxOption": "{name} · {size}",
  "agentSessions.sandboxDefaultOption": "{template} (predeterminado)",
  "agentSessions.sandboxWorkspaceDefault":
    "Predeterminado del espacio de trabajo ({template})",
  "agentSessions.metaSandbox": "Sandbox: {template}",
  "agentSessions.githubCliInherit": "Heredar",
  "agentSessions.githubCliInheritOn": "Heredar (activado)",
  "agentSessions.githubCliInheritOff": "Heredar (desactivado)",
  "agentSessions.githubCliOn": "Activado",
  "agentSessions.githubCliOff": "Desactivado",
  "agentSessions.githubCliOnMandatory":
    "No disponible mientras la desactivación de GitHub CLI sea obligatoria en este espacio de trabajo.",
  "agentSessions.githubCliAdminOnly":
    "Solo un administrador del espacio de trabajo puede cambiar esto.",
  "agentSessions.githubCliTitle": "GitHub CLI para esta sesión: {choice}",
  "agentSessions.errors.AGENT_SESSION_GITHUB_CLI_LOCKED":
    "En este espacio de trabajo la desactivación de GitHub CLI es obligatoria, así que una sesión no puede activar gh. Elige “Desactivado” o “Heredar”.",
  "agentSessions.errors.AGENT_SESSION_GITHUB_CLI_LOCKED_adminRequired":
    "Solo un administrador del espacio de trabajo puede elegir GitHub CLI para una sesión. Elige “Heredar”.",
  "agentSessions.agent.claude": "Claude",
  "agentSessions.agent.gemini": "Gemini",
  "agentSessions.agent.codex": "Codex",
  "agentSessions.agent.muse": "Muse Code",
  "agentSessions.agent.deepseek": "DeepSeek Harness",
  "agentSessions.submit": "Iniciar sesión de agente",
  "agentSessions.submitting": "Iniciando…",
  "agentSessions.unavailableTitle":
    "Las sesiones de agente no están configuradas",
  "agentSessions.unavailableBody":
    "Esta plataforma no ha habilitado las sesiones de agente en la nube. Pide a tu operador que configure el gateway de sesiones de agente.",
  "agentSessions.dependencyUnavailableTitle":
    "Las sesiones de agente no están disponibles temporalmente",
  "agentSessions.dependencyUnavailableBody":
    "Una dependencia de la plataforma tiene problemas en este momento. Tu configuración sigue intacta; espera un momento e inténtalo de nuevo.",
  "agentSessions.modelKeyMissingTitle":
    "Primero añade una clave de proveedor del modelo",
  "agentSessions.modelKeyMissingBody":
    "Este espacio de trabajo aún no tiene acceso a ningún modelo. Un administrador del espacio de trabajo puede añadir la clave de proveedor del modelo propia del espacio de trabajo en Configuración → Agentes y luego volver aquí.",
  "agentSessions.modelKeyMissingAction": "Abrir Configuración → Agentes",
  "agentSessions.createErrorTitle": "No se pudo iniciar la sesión",
  "agentSessions.detailTitle": "Sesión",
  "agentSessions.untitled": "Sesión sin título",
  "agentSessions.backToList": "Todas las sesiones",
  "agentSessions.detailErrorTitle": "No se pudo cargar esta sesión",
  "agentSessions.failureTitle": "La sesión falló",
  "agentSessions.deliveryNoteTitle":
    "Los cambios no se entregaron por completo",
  "agentSessions.deliveryNoteHint":
    "Envía un mensaje de seguimiento pidiendo al agente que termine de hacer commit, push y actualizar el pull request.",
  "agentSessions.failureReasonFallback": "La sesión no pudo iniciarse.",
  "agentSessions.failureRetry": "Reintentar",
  "agentSessions.failureRetrying": "Reintentando…",
  "agentSessions.capacityFailureTitle": "Sin capacidad de sandbox",
  "agentSessions.capacityFailureBody":
    "Este espacio de trabajo alcanzó el límite de sandboxes simultáneos de su plan. Mejora el plan para ejecutar más a la vez, o detén una sesión inactiva y vuelve a intentarlo.",
  "agentSessions.upgradePlan": "Mejorar plan",
  "agentSessions.failureCause.pool_full":
    "Ninguna máquina de sandbox tenía espacio",
  "agentSessions.failureCause.image_pull":
    "No se pudo descargar la imagen del sandbox",
  "agentSessions.failureCause.runtime":
    "El runtime del sandbox no pudo arrancar",
  "agentSessions.failureCause.quota":
    "La cuota de sandboxes del espacio de trabajo lo rechazó",
  "agentSessions.failureCause.unknown": "Problema de la plataforma",
  "agentSessions.failureCause.turn_timeout":
    "El turno alcanzó su duración máxima",
  "agentSessions.failureCause.no_progress": "El agente dejó de avanzar",
  "agentSessions.failureCause.tool_call_timeout":
    "Una llamada a herramienta tardó demasiado",
  "agentSessions.failureCause.max_tokens":
    "La respuesta del modelo alcanzó su límite de salida",
  "agentSessions.failureCause.max_turn_requests":
    "El agente alcanzó su límite de solicitudes al modelo",
  "agentSessions.failureCause.model_request_size":
    "La conversación es demasiado grande para una solicitud al modelo",
  "agentSessions.failureCause.model_concurrency":
    "Demasiadas solicitudes simultáneas al modelo",
  "agentSessions.failureCause.session_model_requests":
    "La sesión alcanzó su límite de solicitudes al modelo",
  "agentSessions.failureCause.workspace_model_requests":
    "El espacio de trabajo alcanzó su límite de solicitudes al modelo",
  "agentSessions.provisioning": "Iniciando el sandbox…",
  "agentSessions.metaDuration": "Duración {duration}",
  "agentSessions.metaTurns_one": "{count} turno",
  "agentSessions.metaTurns_many": "{count} de turnos",
  "agentSessions.metaTurns_other": "{count} turnos",
  "agentSessions.cancel": "Cancelar",
  "agentSessions.cancelDisabledCanceling": "La cancelación ya está en curso.",
  "agentSessions.canceling": "Cancelando…",
  "agentSessions.cancelSuccess": "Cancelando la sesión…",
  "agentSessions.cancelConfirmTitle": "¿Cancelar esta sesión?",
  "agentSessions.cancelConfirmBody":
    "Esto detiene al agente. Los commits que ya se enviaron a la rama y el PR se conservan.",
  "agentSessions.cancelConfirmDismiss": "Seguir ejecutando",
  "agentSessions.cancelConfirmProceed": "Cancelar sesión",
  "agentSessions.stopTurn": "Detener turno",
  "agentSessions.stoppingTurn": "Deteniendo…",
  "agentSessions.stopTurnHint":
    "Termina solo el turno en curso. La sesión sigue abierta y los mensajes en cola conservan su lugar. Atajo: Ctrl/Cmd+Shift+Backspace.",
  "agentSessions.stopTurnStarting":
    "El turno aún está arrancando. Podrás detenerlo cuando esté en ejecución.",
  "agentSessions.stopTurnSuccess":
    "Deteniendo el turno. Terminará en unos segundos.",
  "agentSessions.steerErrorTitle": "No se pudo enviar",
  "agentSessions.steerPlaceholderIdle":
    "Envía una instrucción de seguimiento para iniciar un nuevo turno en la misma rama.",
  "agentSessions.steerPlaceholderQueue":
    "Pon un mensaje en cola. Se ejecuta cuando termine el turno actual.",
  "agentSessions.steerHintIdle":
    "Esta sesión está inactiva: al enviar un mensaje, la conversación continúa en un sandbox nuevo en la misma rama.",
  "agentSessions.steerHintQueue":
    "El agente está trabajando. Tu mensaje queda en cola y se ejecuta como un turno propio cuando termine este.",
  "agentSessions.steerDisabledCanceling":
    "Esta sesión se está cancelando. El trabajo ya enviado se conserva.",
  "agentSessions.steerDisabledCanceled": "Esta sesión se canceló.",
  "agentSessions.steerDisabledStream":
    "El flujo de la conversación no está disponible, por lo que la orientación en vivo está en pausa.",
  "agentSessions.steerSubmit": "Enviar",
  "agentSessions.steerSending": "Enviando…",
  "agentSessions.steerSuccess": "Enviado: se está reenviando un nuevo turno.",
  "agentSessions.steerQueued":
    "En cola. Se ejecuta cuando termine el turno actual.",
  "agentSessions.queueRegion": "Mensajes en cola",
  "agentSessions.queueTitle_one": "{count} mensaje en cola",
  "agentSessions.queueTitle_many": "{count} de mensajes en cola",
  "agentSessions.queueTitle_other": "{count} mensajes en cola",
  "agentSessions.queueHint":
    "Se ejecutan uno a uno, en este orden, después del turno actual.",
  "agentSessions.queuePosition": "Lugar {position} en la cola",
  "agentSessions.queueAttachments_one": "{count} archivo adjunto",
  "agentSessions.queueAttachments_many": "{count} de archivos adjuntos",
  "agentSessions.queueAttachments_other": "{count} archivos adjuntos",
  "agentSessions.queueBlocked":
    "Aún no se pudo iniciar: {reason}. Se reintenta automáticamente.",
  "agentSessions.queueModel": "Cambia la sesión a {model}",
  "agentSessions.queueSendNow": "Enviar ahora",
  "agentSessions.queueMoveUp": "Subir",
  "agentSessions.queueMoveDown": "Bajar",
  "agentSessions.queueEdit": "Editar",
  "agentSessions.queueRemove": "Quitar",
  "agentSessions.queueEditLabel": "Editar mensaje en cola",
  "agentSessions.queueEditSave": "Guardar",
  "agentSessions.queueEditSaveSendNow": "Guardar y enviar ahora",
  "agentSessions.queueEditDiscard": "Descartar",
  "agentSessions.queueEditHint":
    "Enter guarda, Shift+Enter añade una línea, Ctrl/Cmd+Enter guarda y lo envía ahora, Esc descarta.",
  "agentSessions.queueSendNowStopping":
    "Deteniendo el turno actual. Este mensaje se ejecuta a continuación.",
  "agentSessions.queueSendNowNext": "Este mensaje se ejecuta a continuación.",
  "agentSessions.errors.AGENT_SESSION_INPUT_INVALID":
    "Esa entrada no es válida. Comprueba el repositorio, la rama y la tarea, e inténtalo de nuevo.",
  "agentSessions.errors.AGENT_SESSION_ID_INVALID":
    "Ese ID de sesión no es válido.",
  "agentSessions.errors.AGENT_SESSION_NOT_FOUND": "Esa sesión ya no existe.",
  "agentSessions.errors.AGENT_SESSION_CONFLICT":
    "Esta sesión está ocupada con otra operación. Inténtalo de nuevo en breve.",
  "agentSessions.errors.AGENT_SESSION_BRANCH_IN_USE":
    "Otra sesión ya está trabajando en esta rama. Envía un mensaje a esa sesión o usa otra rama bex-agent/.",
  "agentSessions.errors.AGENT_SESSION_FORK_REVIEW":
    "Esta sesión revisa la pull request de un fork, así que no admite mensajes. Comenta /bex review en la pull request para iniciar otra revisión.",
  "agentSessions.errors.AGENT_SESSION_NOT_STEERABLE":
    "Esta sesión no se puede orientar en su fase actual ({phase}).",
  "agentSessions.errors.AGENT_SESSION_NOT_RESUMABLE":
    "Esta sesión no se puede reanudar en su fase actual ({phase}).",
  "agentSessions.errors.AGENT_SESSION_NOT_ATTACHABLE":
    "No se puede conectar a esta sesión en su fase actual ({phase}).",
  "agentSessions.errors.AGENT_SESSION_TURN_IN_FLIGHT":
    "Ya hay un turno en ejecución. Espera a que termine antes de enviar otro.",
  "agentSessions.errors.AGENT_SESSION_QUEUE_FULL":
    "Esta sesión ya tiene {max} mensajes en cola. Espera a que se ejecute uno, o quita uno, y vuelve a enviar.",
  "agentSessions.errors.AGENT_SESSION_QUEUE_INLINE_SECRETS":
    "Un mensaje con secretos en línea no puede esperar en la cola, porque sus valores nunca se almacenan. Envíalo cuando la sesión esté inactiva o usa un secreto del espacio de trabajo.",
  "agentSessions.errors.AGENT_QUEUED_MESSAGE_DISPATCHED":
    "Ese mensaje ya empezó a ejecutarse, así que ya no se puede cambiar.",
  "agentSessions.errors.AGENT_QUEUED_MESSAGE_NOT_FOUND":
    "Ese mensaje ya no está en la cola.",
  "agentSessions.errors.AGENT_QUEUED_MESSAGE_ATTACHMENTS_OWNED":
    "Este mensaje lleva los archivos adjuntos de quien lo envió, así que solo esa persona puede editarlo. Aún puedes moverlo o quitarlo.",
  "agentSessions.errors.AGENT_SESSION_NO_TURN_RUNNING":
    "No hay ningún turno en ejecución, así que no hay nada que detener.",
  "agentSessions.errors.AGENT_SESSION_TURN_STARTING":
    "El turno aún está arrancando, así que todavía no hay nada que detener. Inténtalo de nuevo en unos segundos.",
  "agentSessions.errors.AGENT_SESSION_MODEL_ENDPOINT_INVALID":
    "El endpoint del modelo debe ser una URL HTTPS válida.",
  "agentSessions.errors.AGENT_SESSION_MODEL_NOT_OFFERED":
    "El modelo de la plataforma de este espacio de trabajo no ofrece {model}. Elige uno de la lista de modelos.",
  "agentSessions.errors.AGENT_SESSION_REPO_NOT_CONNECTED":
    "Este repositorio no está conectado a este espacio de trabajo. Conecta su cuenta de GitHub, o da acceso a la GitHub App de bex, en Configuración de la cuenta → Integraciones. Si el repositorio es público, también puedes empezar sin repositorio y pedir al agente que lo clone.",
  "agentSessions.errors.AGENT_SESSION_MODEL_PINNED":
    "Este agente solo usa {pinnedModel}.",
  "agentSessions.errors.AGENT_SESSION_EGRESS_ALLOWLIST_INVALID":
    "La entrada “{entry}” de la lista de permitidos de salida no es válida: {reason}",
  "agentSessions.errors.AGENT_SESSION_EGRESS_ALLOWLIST_INVALID_unnamed":
    "Una entrada de la lista de permitidos de salida no es válida: {reason}",
  "agentSessions.errors.AGENT_SESSION_EGRESS_ALLOWLIST_IMMUTABLE":
    "La lista de permitidos de salida no se puede cambiar después de iniciar la sesión.",
  "agentSessions.errors.AGENT_SESSION_EGRESS_PHASE_INVALID":
    "La lista de permitidos de salida no se puede establecer en la fase actual de esta sesión.",
  "agentSessions.conversationLoading": "Cargando conversación…",
  "agentSessions.conversationConnecting":
    "Conectando con el flujo de la sesión…",
  "agentSessions.conversationNotStarted":
    "La conversación aparecerá cuando el sandbox esté listo.",
  "agentSessions.conversationEmpty": "Aún no hay conversación.",
  "agentSessions.turnInterrupted":
    "El turno {turn} se interrumpió antes de terminar.",
  "agentSessions.turnRetentionSaving":
    "Guardando tus cambios para que el siguiente mensaje pueda continuar desde ellos.",
  "agentSessions.turnRetentionKept": "Tus cambios se conservan hasta {time}.",
  "agentSessions.turnRetentionKeptNoTime":
    "Tus cambios se conservan para tu siguiente mensaje.",
  "agentSessions.turnRetentionContinued":
    "El siguiente mensaje continuó desde estos cambios.",
  "agentSessions.turnRetentionLostExpired":
    "Tus cambios sin hacer push se perdieron cuando caducó el sandbox conservado.",
  "agentSessions.turnRetentionLostStorageFull":
    "Tus cambios sin hacer push no se conservaron porque el almacenamiento de sandbox del espacio de trabajo estaba lleno.",
  "agentSessions.turnRetentionLostSaveFailed":
    "No se pudieron guardar tus cambios sin hacer push y se perdieron.",
  "agentSessions.turnRetentionLostEditorOpen":
    "Tus cambios sin hacer push no se conservaron porque había un editor abierto en el sandbox.",
  "agentSessions.turnRetentionLostNotRestored":
    "No se pudieron restaurar tus cambios sin hacer push, así que el siguiente mensaje empezó desde un checkout nuevo.",
  "agentSessions.turnRetentionLost": "Tus cambios sin hacer push se perdieron.",
  "agentSessions.turnRetentionLostSandboxLost":
    "Tus cambios sin hacer push se perdieron cuando el turno falló y su sandbox ya no estaba.",
  "agentSessions.turnStakeCommits_one": "{count} commit sin hacer push",
  "agentSessions.turnStakeCommits_many": "{count} de commits sin hacer push",
  "agentSessions.turnStakeCommits_other": "{count} commits sin hacer push",
  "agentSessions.turnStakeChanges": "cambios sin confirmar",
  "agentSessions.turnError": "El turno {turn} falló",
  "agentSessions.continuitySessionLoad":
    "El agente se reanudó con el estado de conversación restaurado.",
  "agentSessions.continuityReprime":
    "El agente se reinició: el contexto se reconstruyó a partir del historial de la sesión.",
  "agentSessions.continuityTaskRedelivery":
    "El agente se reinició: se volvió a entregar la tarea original.",
  "agentSessions.conversationEndedEmpty":
    "Esta sesión terminó antes de que se registrara una conversación.",
  "agentSessions.conversationEnded": "Sesión finalizada.",
  "agentSessions.conversationIncomplete":
    "No se pudo conservar parte de la salida del asistente",
  "agentSessions.conversationUnavailable":
    "El flujo de la conversación no está disponible en este momento.",
  "agentSessions.conversationUnavailableTerminal":
    "La transcripción de la conversación no está disponible para esta sesión.",
  "agentSessions.groupThought": "Razonamiento",
  "agentSessions.groupPlan": "Plan",
  "agentSessions.planStepDone": "Hecho:",
  "agentSessions.planStepRunning": "En ejecución:",
  "agentSessions.planStepPending": "Pendiente:",
  "agentSessions.groupTerminal": "Terminal",
  "agentSessions.groupDiff": "Diff",
  "agentSessions.terminalNoOutput": "(sin salida)",
  "agentSessions.toolStateRunning": "En ejecución",
  "agentSessions.toolStateDone": "Hecho",
  "agentSessions.toolStateDenied": "Denegada",
  "agentSessions.toolStateInterrupted": "Interrumpida",
  "agentSessions.toolStateError": "Fallida",
  "agentSessions.activityEdited_one": "Editó {count} archivo",
  "agentSessions.activityEdited_many": "Editó {count} de archivos",
  "agentSessions.activityEdited_other": "Editó {count} archivos",
  "agentSessions.activityRan_one": "Ejecutó {count} comando",
  "agentSessions.activityRan_many": "Ejecutó {count} de comandos",
  "agentSessions.activityRan_other": "Ejecutó {count} comandos",
  "agentSessions.activityRead_one": "Leyó {count} archivo",
  "agentSessions.activityRead_many": "Leyó {count} de archivos",
  "agentSessions.activityRead_other": "Leyó {count} archivos",
  "agentSessions.activitySearched_one": "Buscó {count} vez",
  "agentSessions.activitySearched_many": "Buscó {count} de veces",
  "agentSessions.activitySearched_other": "Buscó {count} veces",
  "agentSessions.activitySubagents_one": "Ejecutó {count} subagente",
  "agentSessions.activitySubagents_many": "Ejecutó {count} de subagentes",
  "agentSessions.activitySubagents_other": "Ejecutó {count} subagentes",
  "agentSessions.activityTools_one": "Usó {count} herramienta",
  "agentSessions.activityTools_many": "Usó {count} de herramientas",
  "agentSessions.activityTools_other": "Usó {count} herramientas",
  "agentSessions.activityThought_one": "Razonó {count} vez",
  "agentSessions.activityThought_many": "Razonó {count} de veces",
  "agentSessions.activityThought_other": "Razonó {count} veces",
  "agentSessions.activityThinking": "Razonando…",
  "agentSessions.activityFailed_one": "{count} con error",
  "agentSessions.activityFailed_many": "{count} de con error",
  "agentSessions.activityFailed_other": "{count} con error",
  "agentSessions.outputClipped_one": "{formatted} carácter recortado",
  "agentSessions.outputClipped_many": "{formatted} de caracteres recortados",
  "agentSessions.outputClipped_other": "{formatted} caracteres recortados",
  "agentSessions.showFullOutput": "Mostrar salida completa",
  "agentSessions.hideFullOutput": "Ocultar salida completa",
  "agentSessions.fullOutputNotRetained": "La salida completa no se conservó",
  "agentSessions.fullOutputLoading": "Cargando salida completa…",
  "agentSessions.fullOutputError": "No se pudo cargar la salida completa.",
  "agentSessions.fullOutputCopy": "Copiar salida completa",
  "agentSessions.fullOutputCopied": "Salida completa copiada",
  "agentSessions.fullOutputCopyError": "No se pudo copiar la salida completa",
  "agentSessions.conversationPartial":
    "La conversación solo se cargó parcialmente.",
  "agentSessions.liveStatus": "Estado del agente",
  "agentSessions.scrollToBottom": "Ir a lo más reciente",
  "agentSessions.recentSessions": "Recientes",
  "agentSessions.sidebarEmpty": "Aún no hay sesiones",
  "agentSessions.sidebarLabel": "Sesiones de agente",
  "agentSessions.sidebarSearch": "Buscar sesiones",
  "agentSessions.sidebarSearchPlaceholder": "Buscar sesiones…",
  "agentSessions.sidebarNoMatches": "No hay sesiones que coincidan",
  "agentSessions.statusPhrase.prReady": "El PR está listo",
  "agentSessions.statusPhrase.working": "Trabajando…",
  "agentSessions.statusPhrase.waitingForSandbox":
    "Esperando una máquina de sandbox",
  "agentSessions.menuMore": "Más acciones",
  "agentSessions.openPr": "Abrir pull request",
  "agentSessions.connect": "Conectar",
  "agentSessions.openInZed": "Abrir en Zed",
  "agentSessions.openInZedHint":
    "Abre el /workspace del sandbox por SSH. Requiere el editor Zed. Un sandbox cerrado se inicia al conectarte.",
  "agentSessions.connectSSH": "SSH",
  "agentSessions.sshCopy": "Copiar comando SSH",
  "agentSessions.sshCopied": "Comando SSH copiado",
  "agentSessions.sshCopyError": "No se pudo copiar",
  "agentSessions.groupThoughtFor": "Razonó durante {duration}",
  "agentSessions.terminalStatus.completed": "El agente terminó",
  "agentSessions.terminalStatus.failed": "La sesión terminó con un error",
  "agentSessions.terminalStatus.canceled": "La sesión se canceló",
  "agentSessions.tagsLabel": "Etiquetas",
  "agentSessions.filterByTag": "Mostrar sesiones con la etiqueta {tag}",
  "agentSessions.filterTagged": "Con la etiqueta {tag}",
  "agentSessions.archive": "Archivar",
  "agentSessions.unarchive": "Desarchivar",
  "agentSessions.archiveSuccess": "Sesión archivada",
  "agentSessions.undoArchive": "Deshacer",
  "agentSessions.unarchiveSuccess": "Sesión desarchivada",
  "agentSessions.archivedBadge": "Archivada",
  "agentSessions.startedFromSnapshot": "Iniciada desde instantánea",
  "agentSessions.startedFromSnapshotTitle":
    "El último turno arrancó desde el build de entorno {id}, con los pasos de configuración ya ejecutados.",
  "agentSessions.delete": "Eliminar",
  "agentSessions.deleting": "Eliminando…",
  "agentSessions.deleteSuccess": "Sesión eliminada",
  "agentSessions.deleteConfirmTitle": "¿Eliminar esta sesión?",
  "agentSessions.deleteConfirmBody":
    "El registro de la sesión y la transcripción de su conversación se eliminarán de forma permanente. Las ramas enviadas y los pull requests en GitHub no se ven afectados. Esta acción no se puede deshacer.",
  "agentSessions.deleteConfirmDismiss": "Conservar sesión",
  "agentSessions.deleteConfirmProceed": "Eliminar sesión",
  "agentSessions.colActions": "Acciones",
  "agentSessions.filterActive": "Recientes",
  "agentSessions.filterArchived": "Archivadas",
  "agentSessions.filterAll": "Todas",
  "agentSessions.loadMore": "Cargar más",
  "agentSessions.loadingMore": "Cargando…",
  "agentSessions.attachFiles": "Adjuntar archivos",
  "agentSessions.attachmentRemove": "Quitar {name}",
  "agentSessions.attachmentTooLarge": "Supera {max}",
  "agentSessions.attachmentTooMany": "Hasta {max} archivos por mensaje",
  "agentSessions.attachmentDropHint": "Suelta los archivos para adjuntarlos",
  "agentSessions.sharedFileLabel": "Compartió un archivo",
  "agentSessions.filesButton": "Archivos",
  "agentSessions.filesTitle": "Archivos de la sesión",
  "agentSessions.filesDescription":
    "Archivos que adjuntaste y archivos que el agente compartió en esta sesión.",
  "agentSessions.filesEmpty":
    "Aún no hay archivos. Adjunta archivos a un mensaje o pide al agente que comparta uno.",
  "agentSessions.filesError":
    "No se pudieron cargar los archivos de la sesión.",
  "agentSessions.filesColumnName": "Nombre",
  "agentSessions.filesColumnFrom": "De",
  "agentSessions.filesColumnTurn": "Turno",
  "agentSessions.filesColumnSize": "Tamaño",
  "agentSessions.filesFromInput": "Tú",
  "agentSessions.filesFromOutput": "Agente",
  "agentSessions.filesLoadMore": "Cargar más",
  "agentSessions.attachmentsBlockSend":
    "Quita los archivos que no se pudieron subir para enviar",
  "agentSessions.attachmentOpen": "Abrir {name}",
  "agentSessions.attachmentDownload": "Descargar {name}",
  "agentSessions.attachmentUnavailable": "No disponible",
  "agentSessions.attachmentUploading": "Subiendo, {percent}%",
  "agentSessions.attachmentReady": "Subido",
  "agentSessions.attachmentHttpError": "La subida falló (HTTP {status})",
  "agentSessions.attachmentNetworkError": "La subida falló: error de red",
  "agentSessions.attachmentsUploading":
    "Esperando a que terminen de subirse los archivos…",
  "agentSessions.spendWarningTitle":
    "El gasto del modelo del agente está al {percent}% del límite de este mes",
  "agentSessions.spendWarningBody":
    "{used} de {cap} usados. Las nuevas solicitudes al modelo se detienen al llegar al límite.",
  "agentSessions.spendWarningBodyCharge":
    "{used} de {cap} usados más allá de los créditos de facturación. Los créditos de facturación se usan primero; cuando el gasto que los supera alcance {cap}, se cobrará a la tarjeta registrada y las sesiones seguirán ejecutándose. Las nuevas solicitudes al modelo solo se detienen si el cobro falla.",
  "agentSessions.spendWarningBodyCeiling":
    "{used} de {cap} usados más allá de los créditos de facturación. Los créditos de facturación se usan primero; las nuevas solicitudes al modelo se detienen cuando el gasto que los supera alcance {cap}.",
  "agentSessions.spendReachedTitle.cap":
    "Se alcanzó el límite mensual de gasto del modelo del agente",
  "agentSessions.spendReachedTitle.newWorkspace":
    "Se alcanzó el límite de gasto de los espacios de trabajo nuevos",
  "agentSessions.spendReachedTitle.locked":
    "El gasto del modelo del agente está retenido",
  "agentSessions.spendReachedBody.cap":
    "Este espacio de trabajo ha usado {used} de su límite mensual de {cap}, por lo que no se pueden iniciar sesiones nuevas. Un administrador del espacio de trabajo puede subir el límite, o se restablece el día 1 (UTC).",
  "agentSessions.spendReachedBody.capMax":
    "Este espacio de trabajo ha usado {used} de su límite mensual de {cap}, el máximo al que se puede establecer, por lo que no se pueden iniciar sesiones nuevas. El límite se restablece el día 1 (UTC); {support} si necesitas un límite mayor.",
  "agentSessions.spendReachedBody.newWorkspace":
    "Los espacios de trabajo nuevos pueden gastar hasta {cap} en el modelo que proporciona bex hasta su primer pago correcto. El límite sube después, o se restablece el día 1 (UTC).",
  "agentSessions.spendReachedBody.locked":
    "Un pago fallido o disputado limita a {cap} el gasto del modelo del agente de este espacio de trabajo. Resuelve el pago pendiente en Facturación y luego inicia una sesión nueva.",
  "agentSessions.spendIncreaseCap": "Aumentar límite",
  "agentSessions.spendGoToBilling": "Ir a Facturación",
  "agentSessions.spendBalanceDueTitle": "Un pago falló",
  "agentSessions.spendBalanceDueBody":
    "Las sesiones de agente con el modelo que proporciona bex están en pausa hasta que se pague la factura pendiente.",
  "agentSessions.spendReachedHiddenTitle":
    "Se alcanzó el límite de gasto del modelo del agente",
  "agentSessions.spendReachedHiddenBody":
    "Este espacio de trabajo alcanzó su límite de gasto del modelo del agente, así que no se pueden iniciar sesiones nuevas con el modelo que proporciona bex. Pregunta a un administrador del espacio de trabajo.",
  "agentSessions.errors.AGENT_SESSION_TRUST_LIMIT":
    "Los espacios de trabajo nuevos pueden ejecutar {limit} sesiones de agente a la vez con el modelo que proporciona bex hasta su primer pago correcto. Espera a que termine una sesión en ejecución o detén una, y vuelve a intentarlo.",
  "agentSessions.errors.AGENT_SESSION_TRUST_LIMIT_locked":
    "Tras un pago fallido o disputado, este espacio de trabajo puede ejecutar {limit} sesiones de agente a la vez con el modelo que proporciona bex. Resuelve el pago pendiente en Facturación para quitar el límite.",
  "agentSessions.errors.AGENT_SESSION_SPEND_LIMIT_INVALID":
    "El límite de gasto debe ser mayor que $0 y de $100,000 como máximo.",
  "agentSessions.errors.AGENT_SESSION_SPEND_LIMIT_UNAVAILABLE":
    "Un límite de gasto solo se aplica a las sesiones con el modelo que proporciona bex. Este espacio de trabajo usa su propia clave de modelo, así que borra el límite o cambia el espacio de trabajo al modelo de bex en Configuración → Agentes.",
  "agentSessions.spendLimitLabel": "Límite de gasto (USD)",
  "agentSessions.spendLimitPlaceholder": "Límite de gasto",
  "agentSessions.spendLimitHint":
    "Opcional. La sesión se detiene cuando su gasto en el modelo de bex alcanza esta cantidad (mayor que $0, máximo $100,000).",
  "agentSessions.spendLimitInvalid":
    "Introduce una cantidad mayor que $0 y de $100,000 como máximo, o déjalo en blanco.",
  "agentSessions.failureSessionSpendLimitReached":
    "Esta sesión se detuvo porque su gasto en el modelo alcanzó el límite de sesión de {limit}. Inicia una sesión nueva con un límite mayor para continuar.",
  "agentSessions.spendNote": "Gasto del modelo: {spent}",
  "agentSessions.spendNoteWithLimit":
    "Gasto del modelo: {spent} del límite de sesión de {limit}",
  "agentSessions.costNote": "Costo {total} · modelo {model}, cómputo {compute}",
  "agentSessions.costNoteWithLimit":
    "Costo {total} · modelo {model} del límite de sesión de {limit}, cómputo {compute}",
  "agentSessions.resultTitle": "Resultado",
  "agentSessions.resultDraftTitle": "Resultado preliminar",
  "agentSessions.resultDraftHint":
    "Aún no es definitivo. El agente todavía puede cambiarlo.",
  "agentSessions.resultCopy": "Copiar JSON",
  "agentSessions.resultCopied": "Copiado",
  "agentSessions.failureSpendCapReached":
    "Este espacio de trabajo alcanzó su límite de gasto del modelo del agente para el mes. Un administrador puede subir el límite en Configuración → Agentes, o se restablece el día 1 (UTC).",
  "agentSessions.failureRepoNotConnected":
    "Las conexiones de GitHub de este espacio de trabajo ya no llegan al repositorio de la sesión, así que bex no pudo clonarlo. Vuelve a conectarlo en Configuración de la cuenta → Integraciones e inténtalo de nuevo.",
  "agentSessions.failureStarterLostAccess":
    "Se detuvo porque la persona que inició este turno ya no puede iniciar turnos del agente en este espacio de trabajo. Un desarrollador o un administrador puede enviar un mensaje para continuar.",
  "agentSessions.failureBalanceDue":
    "Un pago de este espacio de trabajo falló. Paga la factura pendiente en Facturación y luego inicia una sesión nueva.",
  "agentSessions.failureProviderScheduleHint":
    "La próxima ejecución programada de la automatización se realizará como de costumbre.",
  "agentSessions.failureLimitTitle": "El turno se detuvo en un límite",
  "agentSessions.failureSetupTitle": "Falló la configuración del repositorio",
  "agentSessions.failureSetupHint":
    "Un paso de configuración del entorno de este repositorio falló, así que el agente no arrancó y no se acumuló gasto del modelo. Corrige el paso en Configuración → Agentes → Entornos de repositorio y vuelve a intentarlo.",
  "agentSessions.failureSetupAction": "Editar entorno de repositorio",
  "agentSessions.costTotal": "{amount} de costo del modelo",
  "agentSessions.costTotalAll": "{amount} de costo total",
  "agentSessions.costBreakdown": "Modelo {model} · cómputo {compute}",
  "agentSessions.costByo": "Facturado por tu proveedor",
  "agentSessions.costTitle": "Costo del modelo por turno",
  "agentSessions.costTurn": "Turno {turn}",
  "agentSessions.costSetup": "Antes del primer turno",
  "agentSessions.costTurnTokens":
    "{input} de entrada · {output} de salida · {cache} de caché (tokens)",
  "agentSessions.costTurnEstimated_one":
    "Incluye {count} solicitud detenida, cobrada según una estimación",
  "agentSessions.costTurnEstimated_many":
    "Incluye {count} de solicitudes detenidas, cobradas según una estimación",
  "agentSessions.costTurnEstimated_other":
    "Incluye {count} solicitudes detenidas, cobradas según una estimación",
  "agentSessions.costPricing":
    "Se factura al costo del proveedor del modelo + 30 %.",
  "agentSessions.secretsButton": "Secretos",
  "agentSessions.secretsButtonCount_one": "Secretos ({count} adjunto)",
  "agentSessions.secretsButtonCount_many": "Secretos ({count} de adjuntos)",
  "agentSessions.secretsButtonCount_other": "Secretos ({count} adjuntos)",
  "agentSessions.secretsTitle": "Secretos de esta sesión",
  "agentSessions.secretsDescription":
    "El agente lee cada uno como una variable de entorno. Los valores no se vuelven a mostrar y se ocultan en la transcripción.",
  "agentSessions.secretsWorkspace": "Secretos del espacio de trabajo",
  "agentSessions.secretsWorkspaceLoadFailed":
    "No se pudieron cargar los secretos de agente del espacio de trabajo.",
  "agentSessions.secretsWorkspaceEmpty":
    "Aún no hay secretos del espacio de trabajo.",
  "agentSessions.secretsManage": "Administrar en Configuración",
  "agentSessions.secretsInline": "Solo para esta sesión",
  "agentSessions.secretsRemove": "Quitar {name}",
  "agentSessions.secretsNamePlaceholder": "NOMBRE",
  "agentSessions.secretsNameLabel": "Nombre del secreto",
  "agentSessions.secretsValuePlaceholder": "Valor",
  "agentSessions.secretsValueLabel": "Valor del secreto",
  "agentSessions.secretsAdd": "Añadir",
  "agentSessions.secretsHint": "Se elimina con la sesión.",
  "agentSessions.secretsFull": "Una sesión admite como máximo 20 secretos.",
  "agentSessions.secretsDuplicate":
    "Esta sesión ya tiene un secreto con ese nombre.",
  "agentSessions.secretsScopeRepo": "Este repositorio",
  "agentSessions.secretsScopeOtherRepo": "Solo en {repo}",
  "agentSessions.appliedSecretsTitle": "Secretos del último turno",
  "agentSessions.appliedSecretSource.inline": "esta sesión",
  "agentSessions.appliedSecretSource.explicit": "seleccionado",
  "agentSessions.appliedSecretSource.repo": "repositorio",
  "agentSessions.appliedSecretSource.workspace": "espacio de trabajo",
  "agentSessions.metaSecrets_one": "{count} secreto",
  "agentSessions.metaSecrets_many": "{count} de secretos",
  "agentSessions.metaSecrets_other": "{count} secretos",
  "agentSessions.skillsButton": "Skills",
  "agentSessions.skillsButtonCount_one": "Skills ({count} elegido)",
  "agentSessions.skillsButtonCount_many": "Skills ({count} de elegidos)",
  "agentSessions.skillsButtonCount_other": "Skills ({count} elegidos)",
  "agentSessions.skillsTitle": "Skills para este turno",
  "agentSessions.skillsDescription":
    "El agente sigue cada skill elegido. Los skills habilitados también puede aplicarlos por su cuenta.",
  "agentSessions.skillsLoadFailed":
    "No se pudieron cargar los skills del espacio de trabajo.",
  "agentSessions.skillsEmpty": "Aún no hay skills en este espacio de trabajo.",
  "agentSessions.skillsManage": "Administrar skills",
  "agentSessions.skillsArgumentsLabel": "Argumentos de {name}",
  "agentSessions.skillsArgumentsPlaceholder": "Argumentos (opcional)",
  "agentSessions.skillsArgumentsInvalid":
    "Los argumentos son una sola línea, de hasta 4 KiB.",
  "agentSessions.skillsFull": "Un turno puede usar como máximo 5 skills.",
  "agentSessions.skillsHint": "Los argumentos rellenan $ARGUMENTS en el skill.",
  "agentSessions.skillsRemove": "Quitar {name}",
  "agentSessions.turnSkills": "Skills usados en este turno",
  "agentSessions.turnOrigins": "Qué orientó este turno",
  "agentSessions.turnOriginReview": "Orientado por una revisión de @{author}",
  "agentSessions.turnOriginReviewAnonymous":
    "Orientado por una revisión del PR",
  "agentSessions.turnOriginComment":
    "Orientado por un comentario de @{author} en el PR",
  "agentSessions.turnOriginCommentAnonymous":
    "Orientado por un comentario en el PR",
  "agentSessions.turnOriginCiFailure":
    "Orientado por una ejecución de CI fallida",
  "agentSessions.turnOriginCiFailureOnBase":
    "Orientado por una ejecución de CI fallida; algunas comprobaciones también fallan en {base}, no por este cambio",
  "agentSessions.turnOriginsStart": "Qué inició esta sesión",
  "agentSessions.turnOriginStartComment":
    "Iniciada desde el comentario de @{author}",
  "agentSessions.turnOriginStartCommentAnonymous":
    "Iniciada desde un comentario en el PR",
  "agentSessions.lineage.childSessions": "Sesiones hijas",
  "agentSessions.lineage.childCardTitle": "Creó una sesión",
  "agentSessions.lineage.agentsPanel": "Agentes",
  "agentSessions.lineage.viewSession": "Ver sesión",
  "agentSessions.lineage.parentSession": "Sesión padre",
  "agentSessions.lineage.collapsePanel": "Contraer el panel Agentes",
  "agentSessions.lineage.expandPanel": "Expandir el panel Agentes",
  "agentSessions.lineage.collapseChildren": "Ocultar sesiones hijas",
  "agentSessions.lineage.expandChildren": "Mostrar sesiones hijas",
  "agentSessions.lineage.status.working": "Trabajando",
  "agentSessions.lineage.status.done": "Hecha",
  "agentSessions.lineage.status.failed": "Fallida",
  "agentSessions.lineage.status.canceled": "Cancelada",
  "agentSessions.sidebarMine": "Mías",
  "agentSessions.sidebarEveryone": "Todos",
  "agentSessions.sidebarOwnerFilter": "De quién son las sesiones",
  "agentSessions.sidebarEmptyMine":
    "No hay sesiones iniciadas por ti. Las sesiones más antiguas están en Todos.",
  "agentSessions.startedByPerson": "Iniciada por {name}",
  "agentSessions.startedForPerson": "para {name}",
  "agentSessions.editTags": "Editar etiquetas",
  "agentSessions.editTagsTitle": "Editar etiquetas",
  "agentSessions.editTagsDescription":
    "Las etiquetas reemplazan las etiquetas actuales de la sesión. Sepáralas con comas o espacios; déjalo vacío para borrarlas.",
  "agentSessions.editTagsHint":
    "Hasta 20 etiquetas: letras minúsculas, dígitos, dos puntos, guion bajo o guion.",
  "agentSessions.editTagsSave": "Guardar etiquetas",
  "agentSessions.editTagsSaved": "Etiquetas guardadas",
  "agentSessions.settings": "Configuración",
  "agentSessions.settingsTitle": "Configuración de la sesión",
  "agentSessions.settingsDescription":
    "Lo que se aplica a esta sesión mientras se ejecuta. Solo un administrador del espacio de trabajo puede cambiarlo.",
  "agentSessions.settingsGithubCliHint":
    "Desactivado apaga gh para esta sesión y las sesiones que inicia desde su próxima llamada a gh. Activado o Heredar devuelve gh desde el próximo turno de la sesión.",
  "agentSessions.settingsSave": "Guardar configuración",
  "agentSessions.settingsSaved": "Configuración guardada",
  "agentSessions.terminalButton": "Terminal",
  "agentSessions.terminalTitle": "Terminal",
  "agentSessions.terminalDescription":
    "Una shell en el sandbox de esta sesión, en /workspace. Al abrirla se inicia un sandbox que se cerró.",
  "agentSessions.terminalConnecting": "Conectando con el sandbox…",
  "agentSessions.terminalStarting": "Iniciando el sandbox…",
  "agentSessions.terminalStartingDetail":
    "La shell se abre en cuanto el sandbox está activo, normalmente en menos de un minuto.",
  "agentSessions.terminalStillStarting":
    "Todavía se está iniciando el sandbox ({elapsed}). La shell se abre en cuanto esté activo.",
  "agentSessions.terminalConnected": "Conectado",
  "agentSessions.terminalClosed": "Sesión cerrada",
  "agentSessions.terminalErrorStatus": "Error de conexión",
  "agentSessions.terminalEnded": "Sesión finalizada",
  "agentSessions.terminalReconnect": "Reconectar",
  "agentSessions.terminalErrorGeneric":
    "No se pudo abrir una shell en el sandbox.",
  "agentSessions.terminalUnavailable":
    "La terminal en el navegador no está habilitada en esta plataforma. Usa Conectar para abrir el sandbox por SSH.",
  "agentSessions.terminalCanceled":
    "Esta sesión se canceló, así que no tiene un sandbox que abrir.",
  "agentSessions.terminalArchived":
    "Esta sesión está archivada y su sandbox se cerró. Desarchívala para abrir su Terminal.",
  "agentSessions.terminalCannotStart":
    "Esta sesión no se está ejecutando y su sandbox se cerró. Para volver a iniciarla, envía un mensaje a la sesión y luego abre de nuevo el Terminal.",
  "agentSessions.terminalStartRefused":
    "El sandbox no pudo iniciarse: {reason}",
  "agentSessions.terminalEndRevoked": "Tu acceso a esta sesión terminó.",
  "agentSessions.terminalEndSandboxGone":
    "El sandbox se detuvo. Reconecta para iniciarlo de nuevo.",
  "agentSessions.terminalEndTimeout":
    "El Terminal alcanzó su límite de tiempo. Reconecta para seguir trabajando.",
  "agentSessions.terminalEndUnverified":
    "No se pudo volver a comprobar tu acceso, así que el Terminal se cerró. Reconecta para intentarlo de nuevo.",
  "agentSessions.terminalEndNoSandbox":
    "El sandbox no se inició. Reconecta para intentarlo de nuevo.",
  "agentSessions.terminalEndWakeTimeout":
    "El sandbox no se inició a tiempo. Reconecta para intentarlo de nuevo.",
  "agentSessions.terminalSandboxClosed":
    "El sandbox de esta sesión se cerró. Inícialo para abrir una shell.",
  "agentSessions.terminalStartSandbox": "Iniciar el sandbox",
};

export default esAgentSessions;

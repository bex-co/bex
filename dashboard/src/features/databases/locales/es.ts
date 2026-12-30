const esDatabases: Record<string, string> = {
  "databases.resourceType": "Base de datos",
  "databases.headerType": "PostgreSQL",
  "databases.statusAvailable": "Disponible",
  "databases.statusCreating": "Creándose",
  "databases.statusRecovering": "Recuperación en curso",
  "databases.statusRecoveryFailed": "Recuperación fallida",
  "databases.statusRestarting": "Reiniciándose",
  "databases.statusUpgrading": "Actualizándose",
  "databases.statusUnavailable": "No disponible",
  "databases.statusSuspended": "Suspendida",
  "databases.statusUnknown": "Desconocido",
  "databases.actionsMenu": "Acciones para {name}",
  "databases.deleteConfirmTitle": "¿Eliminar {name}?",
  "databases.deleteConfirmBody":
    "Esta acción no se puede deshacer. ¿Seguro que quieres eliminar esta instancia de Postgres?",
  "databases.deleteConfirmPrompt":
    "Escribe {phrase} a continuación para confirmar.",
  "databases.deleteCancel": "Cancelar",
  "databases.deleteConfirm": "Eliminar base de datos",
  "databases.deleteSuccess": "Eliminando {name}…",
  "databases.deleteError": "No se pudo eliminar {name}. Inténtalo de nuevo.",
  "databases.createTitle": "Nuevo Postgres",
  "databases.createDescription":
    "Aprovisiona una instancia administrada de PostgreSQL.",
  "databases.fieldName": "Nombre",
  "databases.fieldNamePlaceholder": "my-database",
  "databases.fieldDatabaseName": "Base de datos",
  "databases.fieldDatabaseNamePlaceholder": "orders_data",
  "databases.fieldDatabaseUser": "Usuario",
  "databases.fieldDatabaseUserPlaceholder": "orders_owner",
  "databases.fieldPhysicalNameReserved":
    "“{name}” está reservado por PostgreSQL. Elige otro nombre.",
  "databases.fieldRoleReservedForDatadog":
    "“{name}” está reservado para la monitorización de Datadog. Elige otro nombre.",
  "databases.fieldRoleReservedByPlatform":
    "“{name}” está reservado por la plataforma. Elige otro nombre.",
  "databases.fieldPhysicalNameError":
    "Usa hasta 63 letras minúsculas, dígitos y guiones bajos; empieza por una letra o un guion bajo.",
  "databases.fieldPlan": "Plan de cómputo",
  "databases.fieldVersion": "Versión de PostgreSQL",
  "databases.fieldDisk": "Almacenamiento",
  "databases.fieldDiskFixed":
    "Este plan incluye un disco fijo de {size} GB. Elige un plan mayor para definir el almacenamiento tú mismo.",
  "databases.fieldDiskError":
    "Introduce un número entero entre {min} y {max} GB.",
  "databases.fieldPublic": "Acceso público",
  "databases.fieldPublicHint":
    "Acepta conexiones con credenciales válidas desde cualquier dirección IP hasta que las restrinjas en Redes.",
  "databases.fieldPublicHintOff":
    "Las conexiones externas están bloqueadas. Los servicios de la red privada aún pueden conectarse.",
  "databases.monthlyTotalTitle": "Total mensual",
  "databases.monthlyTotalDescription":
    "Las bases de datos se facturan de forma prorrateada por segundo.",
  "databases.monthlyTotalCompute": "Cómputo",
  "databases.monthlyTotalStorageInstances": "{size} GB (x{instances})",
  "databases.createStorageFigure": "{size} GB de almacenamiento",
  "databases.fieldHighAvailability": "Alta disponibilidad",
  "databases.fieldHighAvailabilityHint":
    "Ejecuta una réplica en espera en otro nodo que toma el relevo si el primario falla. La réplica en espera se factura igual que el primario.",
  "databases.fieldHighAvailabilityPlanUnsupported":
    "{name} no ofrece alta disponibilidad. Elige un plan con al menos 1 CPU.",
  "databases.fieldDiskAutoscalingPlanUnsupported":
    "{name} no admite el escalado automático del disco. Elige un plan de pago.",
  "databases.createCancel": "Cancelar",
  "databases.createSubmit": "Crear base de datos",
  "databases.createSuccess": "Creando {name}…",
  "databases.createError": "No se pudo crear {name}. Inténtalo de nuevo.",
  "databases.capLimitTitle": "Se alcanzó el límite de Postgres",
  "databases.capLimitUpgrade": "Mejorar plan",
  "databases.metaTitle": "General",
  "databases.statusReasonClusterFailed":
    "El clúster de la base de datos rechazó su configuración, por lo que no se pudo aplicar el último cambio.",
  "databases.statusReasonClusterReadFailed":
    "No se pudo leer el estado del clúster de la base de datos.",
  "databases.statusReasonNetworkPolicyFailed":
    "No se pudo aplicar la política de red de la base de datos.",
  "databases.statusReasonDiskAutoscalingFailed":
    "No se pudo aplicar el escalado automático del disco.",
  "databases.statusReasonExportFailed":
    "No se pudo iniciar una exportación de la base de datos.",
  "databases.statusReasonPoolerFailed":
    "No se pudo aprovisionar el pooler de conexiones.",
  "databases.statusReasonExtensionsFailed":
    "No se pudieron instalar las extensiones administradas de la base de datos, por lo que aún no está disponible.",
  "databases.statusReasonPostUpgradeBackupFailed":
    "No se pudo realizar la copia de seguridad posterior a la actualización de versión.",
  "databases.statusReasonMajorVersionUpgradeFailed":
    "La actualización de versión mayor falló; la base de datos permanece en su versión actual.",
  "databases.statusReasonStorageShrinkRejected":
    "El almacenamiento de Postgres solo crece: el disco no puede bajar de los {size} GB asignados.",
  "databases.statusReasonRecoveryUnavailable":
    "No se puede restaurar la base de datos: no hay ningún almacén de copias de seguridad configurado.",
  "databases.statusReasonRecoveryFailed":
    "No se pudo restaurar la copia de seguridad de la base de datos de origen, así que esta base de datos nunca llegó a estar disponible. Elimínala e inicia una nueva recuperación.",
  "databases.statusReasonBackupStoreUnavailable":
    "No se pudo configurar el almacenamiento de copias de seguridad de la base de datos.",
  "databases.statusReasonScheduledBackupFailed":
    "No se pudo programar la copia de seguridad diaria.",
  "databases.statusReasonScheduledBackupCleanupFailed":
    "No se pudo eliminar la programación de la copia de seguridad diaria.",
  "databases.metaStatus": "Estado",
  "databases.metaPlan": "Plan de cómputo",
  "databases.metaVersion": "Versión",
  "databases.versionLabel": "PostgreSQL {version}",
  "databases.versionUpgradeDowntime":
    "La base de datos y sus réplicas no estarán disponibles temporalmente durante la actualización.",
  "databases.versionUpgradeConfirm": "Actualizar a PostgreSQL {version}",
  "databases.versionUpgradeAccepted":
    "Iniciando la actualización a PostgreSQL {version}",
  "databases.versionUpgradeError":
    "No se pudo iniciar la actualización de PostgreSQL. Inténtalo de nuevo.",
  "databases.versionUpgradeDowntimeDetail":
    "Normalmente tarda menos de una hora. La base de datos y sus réplicas no estarán disponibles hasta que termine la actualización.",
  "databases.versionUpgradeHeading": "Actualizaciones de versión de Postgres",
  "databases.versionUpgradeCurrent": "Versión actual: PostgreSQL {version}",
  "databases.versionUpgradeLatest":
    "Esta base de datos ya ejecuta la última versión compatible de PostgreSQL.",
  "databases.versionUpgradeStepsTitle": "Pasos para actualizar",
  "databases.versionUpgradeStepsDocs":
    "{docs} para conocer más detalles sobre la actualización.",
  "databases.versionUpgradeDocsLink": "Consulta la documentación",
  "databases.versionUpgradeChangesTitle":
    "La actualización hace estos cambios en tu base de datos, que no se pueden deshacer:",
  "databases.versionUpgradeChangePitr":
    "La recuperación a un punto en el tiempo empieza de nuevo con la actualización: la base de datos no se puede recuperar a un momento anterior.",
  "databases.versionUpgradeChangeExtensions":
    "Las extensiones instaladas se actualizan con ALTER EXTENSION UPDATE.",
  "databases.versionUpgradeChangeNoDowngrade":
    "La base de datos no puede volver a PostgreSQL {version}.",
  "databases.versionUpgradeBlockedTitle":
    "Hay extensiones que bloquean la actualización",
  "databases.versionUpgradeBlockedBody":
    "No se puede actualizar una base de datos con estas extensiones activadas. Elimínalas primero (DROP EXTENSION):",
  "databases.versionUpgradeStepsLabel": "Pasos de la actualización",
  "databases.versionUpgradeCloneStep":
    "Actualiza un clon de esta base de datos (recomendado)",
  "databases.versionUpgradeCloneBody":
    "Haz una actualización de prueba en una copia desechable para confirmar que se completa correctamente.",
  "databases.versionUpgradeCloneBilling":
    "Los clones se facturan igual que cualquier otra base de datos con las mismas especificaciones. Recuerda eliminar el clon cuando termines de probar.",
  "databases.versionUpgradeCloneAction": "Clonar esta base de datos",
  "databases.versionUpgradeClonePitr":
    "Podrás clonar la base de datos cuando la recuperación a un punto en el tiempo esté lista.",
  "databases.versionUpgradeCloneCreated":
    "Se creó una base de datos clonada: {name}.",
  "databases.versionUpgradeCloneView": "Ver el clon de Postgres",
  "databases.versionUpgradeCloneError":
    "No se pudo crear el clon. Inténtalo de nuevo.",
  "databases.versionUpgradeThisStep": "Actualiza esta base de datos",
  "databases.versionUpgradeRunning": "Actualizando...",
  "databases.versionUpgradeNotReady":
    "La actualización estará disponible cuando la base de datos esté disponible y la recuperación a un punto en el tiempo esté inicializada.",
  "databases.versionUpgradeReleaseNotes": "Leer las notas de la versión",
  "databases.versionUpgradeStatusLabel":
    "Estado y registros de la actualización",
  "databases.versionUpgradeStateInProgress": "en curso",
  "databases.versionUpgradeStateSucceeded": "completada",
  "databases.versionUpgradeStateFailed": "fallida",
  "databases.versionUpgradeLogsEmpty":
    "Aquí aparecerán los registros que coincidan con tus parámetros de búsqueda.",
  "databases.versionUpgradeLogsEmptyRunning":
    "Aquí aparecerán los registros que coincidan con tus parámetros de búsqueda. Pueden tardar unos minutos en aparecer después de que empiece la actualización.",
  "databases.versionUpgradeLastAttempt": "Último intento de actualización",
  "databases.versionUpgradeSucceededTitle": "Actualización completada",
  "databases.versionUpgradeSucceededBody":
    "Tu base de datos se actualizó a Postgres {version}.",
  "databases.versionUpgradeFailedTitle": "La actualización falló",
  "databases.versionUpgradeFailedBannerTitle": "La actualización falló.",
  "databases.versionUpgradeFailedBody":
    "Tu base de datos sigue ejecutando su versión actual. Revisa los registros de la actualización, resuelve el problema y vuelve a intentarlo.",
  "databases.versionUpgradeDismiss": "Descartar el error",
  "databases.versionUpgradeDismissError":
    "No se pudo descartar el error. Inténtalo de nuevo.",
  "databases.versionUpgradeAvailableTitle":
    "PostgreSQL {version} está disponible.",
  "databases.versionUpgradeAvailableBody":
    "Actualiza para obtener mejor rendimiento y funciones adicionales.",
  "databases.versionUpgradeViewOptions": "Ver opciones de actualización",
  "databases.versionUpgradeAvailableDismiss": "Descartar",
  "databases.versionUpgradeLink": "Actualizar versión",
  "databases.versionUpgradeViewLink": "Ver actualización",
  "databases.versionUpgradeReviewLink": "Revisar detalles de la versión",
  "databases.versionUpgradeCloneOf": "Esta base de datos es un clon de {name}.",
  "databases.versionUpgradeCloneOfBody":
    "Los clones se facturan igual que cualquier otra base de datos con las mismas especificaciones. Recuerda eliminar este clon cuando termines de probar.",
  "databases.versionUpgradeDeleteClone": "Eliminar este clon",
  "databases.versionUpgradeGoToOriginal": "Ir a la base de datos original",
  "databases.metaDatabaseName": "Base de datos",
  "databases.metaDatabaseUser": "Usuario",
  "databases.metaStorage": "Almacenamiento",
  "databases.diskAutoscalingLabel": "Escalado automático del disco",
  "databases.diskAutoscalingSize": "{current} GB actuales · {cap} GB máx.",
  "databases.diskAutoscalingHint":
    "Cuando el disco está lleno al 90 %, el almacenamiento crece un 50 %, redondeado hacia arriba a múltiplos de 5 GB. Los aumentos son permanentes y se limitan a uno cada 6 horas.",
  "databases.diskAutoscalingCurrentSize": "{current} GB actuales",
  "databases.diskAutoscalingPlanUnsupported":
    "Este plan no admite el escalado automático del disco. Una configuración existente se puede desactivar.",
  "databases.diskAutoscalingEnabled": "Escalado automático del disco activado.",
  "databases.diskAutoscalingDisabled":
    "Escalado automático del disco desactivado.",
  "databases.diskAutoscalingError":
    "No se pudo actualizar el escalado automático del disco. Inténtalo de nuevo.",
  "databases.metaHighAvailability": "Alta disponibilidad",
  "databases.metaPublic": "Acceso público",
  "databases.metaExternalHost": "Host externo",
  "databases.metaCreated": "Creada",
  "databases.metaExpires": "Caduca",
  "databases.expirySoon":
    "Esta base de datos gratuita caduca el {expiresAt} y después dejará de funcionar.",
  "databases.expiryExpired":
    "Esta base de datos gratuita ha caducado y está suspendida. Ella y sus datos se eliminarán el {deleteAt}.",
  "databases.expiryUpgrade": "Cambiar a un plan de pago",
  "databases.expiryHintSoon": "Caduca pronto",
  "databases.expiryHintExpired": "Caducada",
  "databases.statusReasonFreeExpired":
    "Esta base de datos gratuita ha caducado. Cámbiala a un plan de pago para restaurarla.",
  "databases.statusReasonStorageFull":
    "Esta base de datos superó su límite de almacenamiento, así que se suspendió para evitar la pérdida de datos. Reanúdala y luego aumenta su almacenamiento en un plazo de 30 minutos; si no, se volverá a suspender.",
  "databases.statusReasonStorageFullUnavailable":
    "Esta base de datos se quedó sin almacenamiento y no puede iniciarse. Aumenta su almacenamiento; si no, se suspenderá para evitar la pérdida de datos.",
  "databases.yes": "Sí",
  "databases.no": "No",
  "databases.connTitle": "Conexiones",
  "databases.connDescription":
    "Cadenas de conexión y contraseña de la base de datos. Solo se muestran cuando lo pides, nunca de forma automática.",
  "databases.connReveal": "Mostrar información de conexión",
  "databases.connHide": "Ocultar información de conexión",
  "databases.connLogicalReplicationTitle": "Replicación lógica",
  "databases.connLogicalReplicationBody":
    "Desactivada de forma predeterminada. En un workspace Pro o superior, una base de datos con al menos 10 GB de almacenamiento puede publicar sus cambios a suscriptores dentro o fuera de bex. Para activarla, {support} indicando el ID de esta base de datos, la credencial con la que se conectan los suscriptores, los esquemas que leen y si se publican todas las tablas. Después crea publicaciones con CREATE PUBLICATION … FOR TABLE como usuario de esta base de datos y conecta los suscriptores a la URL externa, nunca a la del pooler. También puede suscribirse a otra base de datos dentro o fuera de bex: solicítalo de la misma forma indicando la credencial que crea las suscripciones y ejecuta CREATE SUBSCRIPTION cuando existan las tablas (un suscriptor necesita PostgreSQL 16 o posterior, así que actualiza primero una base de datos más antigua).",
  "databases.logicalReplicationRequestSubject":
    "Activar la replicación lógica para {id}",
  "databases.logicalReplicationRequestBody":
    "Por favor, activa la replicación lógica en esta base de datos.\n\nID de la base de datos: {id}\nPublicador, suscriptor o ambos:\nRol con el que se conectan los suscriptores (o que crea las suscripciones):\nEsquemas que leen los suscriptores:\n¿Publicar todas las tablas? (sí o no; si no, cuáles):\n",
  "databases.connPassword": "Contraseña",
  "databases.connShowPassword": "Mostrar contraseña",
  "databases.connHidePassword": "Ocultar contraseña",
  "databases.connInternal": "Cadena de conexión interna",
  "databases.connExternal": "Cadena de conexión externa",
  "databases.connReplicaInternal":
    "Cadena de conexión interna, réplica de lectura {name}",
  "databases.connReplicaExternal":
    "Cadena de conexión externa, réplica de lectura {name}",
  "databases.connPsql": "Comando psql",
  "databases.connCaLabel": "Certificado CA del servidor",
  "databases.connCaDownload": "Descargar certificado CA",
  "databases.connCaHelp":
    "Las conexiones externas verifican el certificado de esta base de datos con su CA de servidor privada (sslmode=verify-full sigue siendo obligatorio). Descarga {file} y apunta tu cliente al archivo guardado; para el comando psql o la cadena de conexión externa, añade este prefijo:",
  "databases.connCaSnippet":
    "Ejemplo de prefijo de entorno que apunta a la CA descargada",
  "databases.connCertPendingTitle":
    "Se está emitiendo el certificado de confianza pública",
  "databases.connCertPendingBody":
    "Se está emitiendo un certificado de confianza pública (suele tardar unos minutos). Hasta entonces, conéctate con la CA de abajo o con sslmode=require. Cuando se emita, la URL externa no necesitará CA, como en Render; oculta y vuelve a mostrar para actualizar.",
  "databases.connCertFailedTitle":
    "Aún no se emitió el certificado de confianza pública",
  "databases.connCertFailedBody":
    "Falló la emisión del certificado de confianza pública de esta base de datos, y bex lo reintenta automáticamente. Mientras tanto, la CA funciona: conéctate con la CA de abajo o con sslmode=require.",
  "databases.connErrorTitle": "No se pudo cargar la información de conexión",
  "databases.connErrorBody":
    "Puede que la base de datos aún se esté aprovisionando o que no tengas permiso para ver sus credenciales.",
  "databases.copied": "Copiado al portapapeles",
  "databases.copyError": "No se pudo copiar al portapapeles",
  "databases.loading": "Cargando…",
  "databases.dangerDelete": "Eliminar base de datos",
  "databases.dangerRestart": "Reiniciar base de datos",
  "databases.dangerSuspend": "Suspender base de datos",
  "databases.dangerResume": "Reanudar base de datos",
  "databases.actionSuspend": "Suspender",
  "databases.actionResume": "Reanudar",
  "databases.actionRestart": "Reiniciar",
  "databases.suspendConfirmBody":
    "¿Seguro que quieres suspender esta base de datos?",
  "databases.suspendConfirmDetail":
    "Confirma que quieres suspender {name}. El cómputo se detiene y la base de datos deja de ser accesible, pero sus datos se conservan. Reanúdala cuando quieras para recuperarla.",
  "databases.suspendConfirmReplicas_one":
    "Esta acción también suspenderá la réplica de lectura asociada.",
  "databases.suspendConfirmReplicas_many":
    "Esta acción también suspenderá las réplicas de lectura asociadas.",
  "databases.suspendConfirmReplicas_other":
    "Esta acción también suspenderá las réplicas de lectura asociadas.",
  "databases.restartConfirmTitle": "¿Reiniciar {name}?",
  "databases.restartConfirmBody":
    "Se reinicia el primario. Las conexiones se interrumpen brevemente mientras vuelve a estar disponible.",
  "databases.toastSuspendSuccess": "Suspendiendo {name}…",
  "databases.toastResumeSuccess": "Reanudando {name}…",
  "databases.toastRestartSuccess": "Reiniciando {name}…",
  "databases.toastLifecycleError":
    "No se pudo completar la acción en {name}. Inténtalo de nuevo.",
  "databases.recoveryDescription":
    "Recuperación a un punto en el tiempo y copias de seguridad. Restaurar siempre crea una base de datos nueva; esta nunca se modifica.",
  "databases.recoveryDisabled":
    "Las copias de seguridad no están habilitadas para este plan, por lo que la recuperación no está disponible. Cambia a un plan con copias de seguridad para habilitar la recuperación a un punto en el tiempo.",
  "databases.recoveryStoreUnavailable":
    "Las copias de seguridad no están disponibles porque no se pudo configurar el almacenamiento de copias de seguridad de esta base de datos, por lo que la recuperación no está disponible por ahora.",
  "databases.recoveryUnavailable":
    "No se pudo leer la información de recuperación. Inténtalo de nuevo.",
  "databases.recoveryEarliest": "Punto de restauración más antiguo",
  "databases.recoveryWindowRange":
    "Puedes restaurar cualquier momento desde entonces hasta hace diez minutos.",
  "databases.recoveryWindowNotEstablished": "Aún no establecido",
  "databases.recoveryRestore": "Restaurar en una instancia nueva",
  "databases.recoveryRestoreUnavailable":
    "La restauración estará disponible cuando se establezca el primer punto de recuperabilidad.",
  "databases.recoveryCreateExport": "Crear exportación",
  "databases.recoveryBackups": "Copias de seguridad",
  "databases.recoveryNoBackups": "Aún no hay copias de seguridad.",
  "databases.recoveryBackupStatusPending": "Pendiente",
  "databases.recoveryBackupStatusRunning": "En ejecución",
  "databases.recoveryBackupStatusCompleted": "Completada",
  "databases.recoveryBackupStatusFailed": "Fallida",
  "databases.recoveryExportScope":
    "Una exportación contiene solo la base de datos {database}. Las demás bases de datos creadas en esta instancia no se incluyen.",
  "databases.recoveryExports": "Exportaciones",
  "databases.recoveryNoExports": "Aún no hay exportaciones.",
  "databases.recoveryDownloadExport": "Descargar",
  "databases.recoveryDownloadUnavailable":
    "Esta exportación ya no está disponible para descargar.",
  "databases.recoveryDownloadError":
    "No se pudo obtener el enlace de descarga. Inténtalo de nuevo.",
  "databases.recoveryExportInProgress": "Ya hay una exportación en curso.",
  "databases.recoveryExportSuspended":
    "Esta base de datos está suspendida. Reanúdala para crear una exportación.",
  "databases.recoveryExportNotAvailable":
    "La base de datos debe estar disponible para poder crear una exportación.",
  "databases.recoveryExportTooLarge":
    "Las exportaciones están deshabilitadas para bases de datos que superan 1 TB de disco usado.",
  "databases.recoveryExportPreparing": "La exportación aún se está preparando.",
  "databases.recoveryExportExpired":
    "Esta exportación ha caducado y su artefacto se eliminó.",
  "databases.recoveryExportUnavailable":
    "Esta exportación no está disponible para su descarga.",
  "databases.recoveryExportFailure": "La exportación falló: {reason}",
  "databases.recoveryExportStatusCreated": "Creada",
  "databases.recoveryExportStatusRunning": "En ejecución",
  "databases.recoveryExportStatusAvailable": "Disponible",
  "databases.recoveryExportStatusFailed": "Fallida",
  "databases.recoveryExportStatusExpiring": "Por caducar",
  "databases.recoveryExportStatusExpired": "Caducada",
  "databases.recoveryRestoreTitle": "Restaurar en una base de datos nueva",
  "databases.recoveryRestoreBody":
    "Aprovisiona una base de datos nueva restaurada a partir de las copias de seguridad de esta. El origen no se modifica.",
  "databases.recoveryRestoreName": "Nombre de la nueva base de datos",
  "databases.recoveryRestoreTime": "Punto en el tiempo (opcional)",
  "databases.recoveryRestoreTimeHint":
    "Déjalo vacío para restaurar el último punto disponible.",
  "databases.recoveryRestoreTimeZone":
    "Las horas están en tu zona horaria local ({zone}).",
  "databases.recoveryRestoreTimeOutOfWindow":
    "Elige una hora entre el punto de restauración más antiguo y hace diez minutos.",
  "databases.recoveryRetentionWindow_one":
    "En el plan {plan} puedes restaurar cualquier momento del último {count} día.",
  "databases.recoveryRetentionWindow_many":
    "En el plan {plan} puedes restaurar cualquier momento de los últimos {count} de días.",
  "databases.recoveryRetentionWindow_other":
    "En el plan {plan} puedes restaurar cualquier momento de los últimos {count} días.",
  "databases.recoveryRetentionUpgrade_one": "{plan} conserva {count} día.",
  "databases.recoveryRetentionUpgrade_many": "{plan} conserva {count} de días.",
  "databases.recoveryRetentionUpgrade_other": "{plan} conserva {count} días.",
  "databases.recoveryRestoreConfirm": "Iniciar recuperación",
  "databases.recoveryCopySettings": "¿Copiar la configuración existente?",
  "databases.recoveryCopySettingsYes": "Sí",
  "databases.recoveryCopySettingsYesHint":
    "La nueva base de datos usa el plan y el entorno de esta base de datos.",
  "databases.recoveryCopySettingsNo": "No",
  "databases.recoveryCopySettingsNoHint":
    "Elige un plan y un entorno para la nueva base de datos.",
  "databases.recoveryAllowListCopied":
    "La lista de IP permitidas siempre se copia de esta base de datos.",
  "databases.recoveryCustomize": "Personalizar recuperación",
  "databases.recoveryCustomizeBody":
    "Elige el plan y el entorno de la nueva base de datos. No se ofrecen planes inferiores al de esta base de datos.",
  "databases.recoveryCustomizePlan": "Plan",
  "databases.recoveryCustomizeEnvironmentPick": "Elige un entorno",
  "databases.recoveryCustomizeProjectPick": "Elige un proyecto",
  "databases.recoveryCustomizeBack": "Atrás",
  "databases.recoveryCustomizeSourceUnavailable":
    "No se pudo leer la configuración de esta base de datos.",
  "databases.recoveryExportStarted": "Exportación iniciada.",
  "databases.recoveryExportError":
    "No se pudo iniciar la exportación. Inténtalo de nuevo.",
  "databases.recoveryRestoreStarted": "Restaurando en {name}…",
  "databases.recoveryRestoreError": "No se pudo restaurar. Inténtalo de nuevo.",
  "databases.credentialsTitle": "Rotación de credenciales",
  "databases.credentialsDescription":
    "Crea nuevas {credentials} y elimina las antiguas cuando estés listo.",
  "databases.credentialsDescriptionLink": "credenciales predeterminadas",
  "databases.credentialsUnusableTitle": "Credenciales",
  "databases.credentialsUntilReady":
    "No disponible hasta que la base de datos esté lista",
  "databases.credentialsUnread":
    "Lo sentimos, no pudimos cargar estas credenciales. Recarga la página para intentarlo de nuevo.",
  "databases.networkingTitle": "Redes",
  "databases.accessAllowListHint":
    "Guardar reglas CIDR habilita el acceso externo para las IP de origen que coincidan. Guardar una lista vacía bloquea las conexiones externas. El acceso interno no cambia. Las reglas también se aplican a las consultas a través del servidor MCP: una consulta rechazada indica la dirección que debes añadir.",
  "databases.accessAllowListInternalOnly":
    "Las conexiones externas están deshabilitadas. Guarda una o más reglas de IP para habilitar el acceso.",
  "databases.accessAllowListEmpty":
    "No hay reglas de IP. Guarda una lista vacía para bloquear las conexiones externas.",
  "databases.accessAllowListAdd": "Añadir",
  "databases.accessAllowListDescription": "Descripción (opcional)",
  "databases.accessAllowListCIDR": "Nuevo bloque CIDR",
  "databases.accessAllowListCIDRRule": "Bloque CIDR de la regla {number}",
  "databases.accessAllowListDescriptionLabel": "Descripción de la nueva regla",
  "databases.accessAllowListDescriptionRule":
    "Descripción de la regla {number}",
  "databases.accessAllowListRemove": "Quitar {cidr}",
  "databases.accessAllowListMoveUp": "Subir {cidr}",
  "databases.accessAllowListMoveDown": "Bajar {cidr}",
  "databases.accessAllowListInvalid":
    "Introduce bloques CIDR IPv4 o IPv6 válidos y únicos.",
  "databases.accessAllowListSave": "Guardar lista",
  "databases.accessAllowListSaved": "Lista actualizada.",
  "databases.accessAllowListError":
    "No se pudo guardar la lista. Inténtalo de nuevo.",
  "databases.accessCredentialDefault": "Predeterminada",
  "databases.accessCredentialAdd": "Nueva credencial predeterminada",
  "databases.accessCredentialName": "Nombre de usuario",
  "databases.accessCredentialNamePlaceholder":
    "se genera al azar si no lo indicas",
  "databases.accessCredentialNameTooLong":
    "El nombre de usuario no puede tener más de {max} caracteres.",
  "databases.accessCredentialNameInvalid":
    "Usa solo letras minúsculas, dígitos y guiones bajos; empieza por una letra o un guion bajo.",
  "databases.accessCredentialNameTaken": "El nombre de usuario ya existe.",
  "databases.accessCredentialCreateTitle": "Nueva credencial predeterminada",
  "databases.accessCredentialCreateWarning":
    "Los servicios gestionados por Blueprint que usan la cadena de conexión de esta base de datos pasarán a la nueva credencial predeterminada tras la próxima sincronización de su Blueprint.",
  "databases.accessCredentialCreateBody":
    "Dale a tu credencial un nombre de usuario único, como {example}. Es opcional.",
  "databases.accessCredentialCreateConfirm": "Crear credencial",
  "databases.accessCredentialDelete": "Eliminar {name}",
  "databases.accessCredentialDeleteBody": "Esta credencial se {deleted}.",
  "databases.accessCredentialDeleteBodyDeleted":
    "eliminará de forma permanente",
  "databases.accessCredentialDeleteImpact":
    "Es posible que los servicios que usan esta credencial no puedan conectarse a tu base de datos y sufran interrupciones.",
  "databases.credentialOpenConnections": "Conexiones abiertas",
  "databases.credentialCreated": "Creada",
  "databases.credentialPasswordDefault":
    "Puedes encontrar esta contraseña en la sección {section}.",
  "databases.credentialPasswordOther": "Esta contraseña no se puede mostrar.",
  "databases.accessCredentialError":
    "No pudimos crear esta credencial. ¿Recargas e intentas de nuevo?",
  "databases.accessCredentialDeleted": "Se solicitó la revocación de {name}.",
  "databases.accessCredentialDeleteError":
    "No pudimos eliminar la credencial {name}. ¿Recargas e intentas de nuevo?",
  "databases.connPooledInternal": "Conexión agrupada interna",
  "databases.poolerPlanUnsupported":
    "Este plan no admite la agrupación de conexiones. Elige un plan que la admita antes de habilitar un pooler.",
  "databases.connPooledExternal": "Conexión agrupada externa",
  "databases.connPooledReplicaInternal":
    "Conexión agrupada interna, réplica de lectura {name}",
  "databases.connPooledReplicaExternal":
    "Conexión agrupada externa, réplica de lectura {name}",
  "databases.connPoolerStarting":
    "La agrupación de conexiones se está iniciando. Cuando PgBouncer esté listo, vuelve a mostrar la información de conexión para obtener las cadenas de conexión agrupadas.",
  "databases.poolerToggleLabel": "Pool de conexiones",
  "databases.poolerHint":
    "Ejecuta un pool de conexiones (PgBouncer) junto a tu instancia. Sus cadenas de conexión agrupadas están en Conexiones.",
  "databases.poolerEnableBody":
    "Las conexiones directas no se ven afectadas, y los clientes existentes siguen usándolas hasta que los cambies a una cadena de conexión agrupada. Las cadenas de conexión agrupadas aparecerán en Conexiones cuando PgBouncer esté listo.",
  "databases.poolerDisableBody":
    "Las conexiones directas no se ven afectadas. Las cadenas de conexión agrupadas dejarán de funcionar, así que cambia antes a una cadena de conexión directa cualquier cliente que las use.",
  "databases.poolerEnableConfirm": "Habilitar pool de conexiones",
  "databases.poolerDisableConfirm": "Deshabilitar pool de conexiones",
  "databases.poolerEnableSuccess":
    "Se está habilitando la agrupación de conexiones para {name}.",
  "databases.poolerDisableSuccess":
    "Se está deshabilitando la agrupación de conexiones para {name}.",
  "databases.poolerEnableError":
    "No se pudo habilitar la agrupación de conexiones para {name}.",
  "databases.poolerDisableError":
    "No se pudo deshabilitar la agrupación de conexiones para {name}.",
  "databases.haTitle": "Alta disponibilidad",
  "databases.haDescription":
    "Clúster replicado con conmutación por error automática. Cuando está habilitada, una réplica en espera toma el relevo si el primario deja de estar disponible durante 30 segundos.",
  "databases.haStatus": "Estado",
  "databases.haEnabled": "Habilitada",
  "databases.haDisabled": "Deshabilitada",
  "databases.haFailover": "Activar conmutación por error",
  "databases.haFailoverConfirmTitle":
    "¿Activar la conmutación por error en {name}?",
  "databases.haFailoverConfirmBody":
    "Esto promueve una réplica en espera a primario. Las conexiones se interrumpen brevemente durante el cambio. Una conmutación por error con un primario en buen estado casi nunca pierde datos, pero los cambios hechos en el primario en los últimos segundos antes de la conmutación podrían perderse.",
  "databases.haFailoverCancel": "Cancelar",
  "databases.haFailoverConfirm": "Activar conmutación por error",
  "databases.haFailoverSuccess": "Conmutación por error activada en {name}.",
  "databases.haFailoverError":
    "No se pudo activar la conmutación por error en {name}. Inténtalo de nuevo.",
  "databases.haReadReplicas": "Réplicas de lectura",
  "databases.haReadReplicasEmpty": "No hay réplicas de lectura con nombre.",
  "databases.haReplicaInternal": "Interna",
  "databases.haReplicaExternal": "Externa",
  "databases.haAddReplica": "Añadir réplica de lectura",
  "databases.haAddReplicaTitle": "Añadir una réplica de lectura",
  "databases.haAddReplicaBody":
    "Una réplica de lectura es una instancia independiente y facturable que recibe datos del primario y atiende consultas de solo lectura en su propia dirección.",
  "databases.haReplicaNameLabel": "Nombre",
  "databases.haReplicaNameHint":
    "Letras minúsculas, dígitos y guiones, hasta {max} caracteres. Pasa a formar parte del nombre de host de la réplica.",
  "databases.haReplicaNameInvalid":
    "Usa entre 1 y {max} letras minúsculas, dígitos o guiones, empezando y terminando con una letra o un dígito.",
  "databases.haReplicaNameDuplicate":
    "Esta base de datos ya tiene una réplica de lectura llamada {name}.",
  "databases.haAddReplicaSubmit": "Añadir réplica",
  "databases.haAddReplicaSuccess":
    "Se está creando la réplica de lectura {name}.",
  "databases.haAddReplicaError":
    "No se pudo añadir la réplica de lectura {name}.",
  "databases.haRemoveReplica": "Quitar",
  "databases.haRemoveReplicaTitle": "¿Quitar la réplica de lectura {name}?",
  "databases.haRemoveReplicaBody":
    "Su instancia se elimina y sus cadenas de conexión dejan de funcionar. El primario no se ve afectado.",
  "databases.haRemoveReplicaConfirm": "Quitar réplica",
  "databases.haRemoveReplicaSuccess":
    "Se está quitando la réplica de lectura {name}.",
  "databases.haRemoveReplicaError":
    "No se pudo quitar la réplica de lectura {name}.",
  "databases.haReplicaPlanUnsupported":
    "Las réplicas de lectura no están disponibles en el plan de esta base de datos.",
  "databases.haReplicaLimitReached":
    "Esta base de datos tiene el máximo de {max} réplicas de lectura.",
  "databases.haReplicaStorageTooSmall":
    "Las réplicas de lectura necesitan al menos {min} GB de almacenamiento; esta base de datos tiene {current} GB.",
  "databases.haNotEnabled":
    "La alta disponibilidad no está habilitada para esta base de datos.",
  "databases.haPlanUnsupported":
    "La alta disponibilidad requiere un plan con al menos 1 CPU. El plan de esta base de datos no la ofrece.",
  "databases.haToggleLabel": "Alta disponibilidad",
  "databases.haStarting":
    "Se está iniciando una réplica en espera en otro nodo. La conmutación por error estará disponible cuando esté lista.",
  "databases.haStopping":
    "La alta disponibilidad se está desactivando. Se está quitando la réplica en espera.",
  "databases.haEnableTitle": "¿Habilitar la alta disponibilidad en {name}?",
  "databases.haEnableBody":
    "Habilitar HA requiere reiniciar la base de datos. Tu base de datos no estará disponible temporalmente (normalmente menos de cinco minutos). Después, la réplica en espera se ejecuta en el mismo centro de datos que el primario, en otro nodo. Tiene el mismo plan de cómputo y almacenamiento que el primario, toma el relevo automáticamente si el primario deja de estar disponible durante 30 segundos y se factura igual que el primario.",
  "databases.haEnablePrice": "La réplica en espera añade {price}.",
  "databases.haEnableConfirm": "Habilitar HA",
  "databases.haDisableTitle": "¿Deshabilitar la alta disponibilidad en {name}?",
  "databases.haDisableBody":
    "Se quita la réplica en espera. Si el primario falla, la base de datos no estará disponible hasta que se recupere.",
  "databases.haDisableConfirm": "Deshabilitar alta disponibilidad",
  "databases.haEnableSuccess":
    "Se está habilitando la alta disponibilidad en {name}.",
  "databases.haDisableSuccess":
    "Se está deshabilitando la alta disponibilidad en {name}.",
  "databases.haEnableError":
    "No se pudo habilitar la alta disponibilidad en {name}.",
  "databases.haDisableError":
    "No se pudo deshabilitar la alta disponibilidad en {name}.",
  "databases.planPickerHAUnsupported":
    "{name} no admite alta disponibilidad (requiere al menos 1 CPU). Deshabilita primero la alta disponibilidad.",
  "databases.planPickerStorageUnsupported":
    "{name} permite hasta {max} GB de almacenamiento. Esta base de datos tiene {current} GB, que no se pueden reducir. Elige un plan con suficiente almacenamiento.",
  "databases.planPickerReplicasUnsupported":
    "Límite de réplicas de lectura para {name}: {max}. Esta base de datos tiene {current}.",
  "databases.planPickerAutoscalingUnsupported":
    "{name} no admite el escalado automático del disco. Desactiva primero el escalado automático del disco.",
  "databases.planPickerPoolerUnsupported":
    "{name} no admite la agrupación de conexiones. Deshabilita primero el pooler.",
  "databases.planTitle": "Plan de cómputo",
  "databases.planDescription":
    "Cambia el plan de cómputo. Una base de datos sin réplica en espera se reinicia para aplicarlo y no está disponible durante uno o dos minutos. Tus datos se conservan.",
  "databases.planPickerSave": "Guardar",
  "databases.planPickerCancel": "Cancelar",
  "databases.reviewComputeLead":
    "Revisa tu selección de cómputo y almacenamiento.",
  "databases.reviewStorageLead": "Revisa tu selección de almacenamiento.",
  "databases.reviewEditHighAvailability": "Editar alta disponibilidad",
  "databases.reviewReplicaCount_one": "{count} réplica",
  "databases.reviewReplicaCount_many": "{count} de réplicas",
  "databases.reviewReplicaCount_other": "{count} réplicas",
  "databases.reviewStorageInstances_one": "{size} GB (x{count} instancia)",
  "databases.reviewStorageInstances_many": "{size} GB (x{count} de instancias)",
  "databases.reviewStorageInstances_other": "{size} GB (x{count} instancias)",
  "databases.reviewUnavailableSeconds":
    "Tu base de datos no estará disponible durante unos segundos mientras se actualiza.",
  "databases.reviewUnavailableMinutes":
    "Tu base de datos no estará disponible durante unos minutos mientras se actualiza.",
  "databases.reviewUnavailableReplicasSeconds":
    "Tu base de datos y sus réplicas no estarán disponibles durante unos segundos mientras se actualizan.",
  "databases.reviewUnavailableReplicasMinutes":
    "Tu base de datos y sus réplicas no estarán disponibles durante unos minutos mientras se actualizan.",
  "databases.reviewUpdateCompute": "Actualizar cómputo",
  "databases.reviewUpdateStorage": "Actualizar almacenamiento",
  "databases.planPickerSuccess": "Actualizando el plan a {name}…",
  "databases.planPickerError":
    "No se pudo actualizar el plan. Inténtalo de nuevo.",
  "databases.storageTitle": "Almacenamiento",
  "databases.storageSize": "{size} GB",
  "databases.storageFixed":
    "Las bases de datos gratuitas tienen almacenamiento fijo. Cambia a un plan de pago para añadir almacenamiento.",
  "databases.storageAlmostFull":
    "Tu base de datos está casi llena. Esto puede provocar errores al leer o escribir en tu base de datos e impedir las copias de seguridad automáticas. Considera liberar espacio en tu base de datos o {action}.",
  "databases.storageAlmostFullIncrease": "aumentar su almacenamiento",
  "databases.storageAlmostFullUpgrade":
    "cambiar a un plan de cómputo con más almacenamiento",
  "databases.storageAlmostFullSupport":
    "{support} para crear un plan de cómputo personalizado",
  "databases.storageFullUpgrade":
    "cambiar a un plan de pago y aumentar su almacenamiento",
  "databases.storageFullTitle":
    "Base de datos suspendida: almacenamiento lleno",
  "databases.storageFullSuspended":
    "Tu base de datos superó su límite de almacenamiento, así que se suspendió para evitar la pérdida de datos. Haz clic en {resume} al final de esta página. Después tienes 30 minutos para {action}; si no, se volverá a suspender.",
  "databases.storageFullUnavailableTitle":
    "Base de datos no disponible: almacenamiento lleno",
  "databases.storageFullUnavailable":
    "Tu base de datos se quedó sin almacenamiento y no puede iniciarse. Para que no se suspenda, tienes que {action}.",
  "databases.recoveryFailedTitle": "La recuperación falló",
  "databases.recoveryFailedDelete":
    "{delete} está al final de esta página. La base de datos de origen y sus copias de seguridad no cambian.",
  "databases.storageEdit": "Editar",
  "databases.storageEditAria": "Editar almacenamiento",
  "databases.storageEditTitle": "Editar el almacenamiento de {name}",
  "databases.storageEditBody":
    "Introduce cualquier múltiplo de {step} GB mayor que los {current} GB actuales. El almacenamiento no se puede reducir una vez que crece.",
  "databases.storageEditLabel": "Almacenamiento (GB)",
  "databases.storageCooldownLead":
    "El almacenamiento se aumentó recientemente y puede volver a aumentar",
  "databases.storageEditStep": "Introduce un múltiplo entero de {step} GB.",
  "databases.storageEditNotGreater":
    "Introduce un valor mayor que los {current} GB actuales. El almacenamiento no se puede reducir.",
  "databases.storageEditTooLarge":
    "{name} permite hasta {max} GB de almacenamiento.",
  "databases.storageEditSave": "Guardar",
  "databases.storageEditSuccess": "Aumentando el almacenamiento a {size} GB…",
  "databases.storageEditError":
    "No se pudo actualizar el almacenamiento. Inténtalo de nuevo.",
  "databases.nameEdit": "Editar nombre de la base de datos",
  "databases.nameDescription":
    "Cambia el nombre para mostrar. El ID de la base de datos y todos los detalles de conexión siguen igual.",
  "databases.nameSuccess": "Base de datos renombrada a {name}.",
  "databases.nameError":
    "No se pudo renombrar la base de datos. Inténtalo de nuevo.",
  "databases.nameConflict":
    "Ya existe una base de datos con ese nombre en este espacio de trabajo.",
  "databases.nameInvalid":
    "Introduce un nombre de hasta 100 caracteres, sin saltos de línea ni caracteres de control.",
  "databases.replicaNameDescription": "Un nombre único para tu base de datos.",
  "databases.replicaNameConflict":
    "Ya existe una réplica de lectura con ese nombre en este Postgres.",
  "databases.insightsTitle": "Insights",
  "databases.insightsDescription":
    "Introspección en vivo de procesos, rendimiento de consultas, almacenamiento y configuración.",
  "databases.insightsRefresh": "Actualizar insights",
  "databases.insightsUnavailable":
    "No disponible: no se pudieron leer estos datos.",
  "databases.insightsSuspended":
    "Esta base de datos está suspendida. Reanúdala para ver sus estadísticas.",
  "databases.insightsCreating":
    "Esta base de datos aún se está creando. Las estadísticas aparecerán cuando esté Disponible.",
  "databases.insightsRecovering":
    "Esta base de datos aún se está recuperando. Las estadísticas aparecerán cuando esté Disponible.",
  "databases.insightsRecoveryFailed":
    "La recuperación de esta base de datos falló, así que no tiene estadísticas. Elimínala e inicia una nueva recuperación desde la base de datos de origen.",
  "databases.insightsUpgrading":
    "Se está ejecutando una actualización de PostgreSQL sin conexión. Las estadísticas volverán cuando la base de datos esté Disponible.",
  "databases.insightsRestarting":
    "Esta base de datos se está reiniciando. Las estadísticas aparecerán cuando esté Disponible.",
  "databases.insightsSizeTitle": "Almacenamiento",
  "databases.insightsNoSizes": "Aún no hay datos de tamaño.",
  "databases.insightsProcessesTitle": "Procesos activos",
  "databases.insightsNoProcesses": "No hay procesos activos.",
  "databases.insightsTopQueriesTitle": "Consultas principales",
  "databases.insightsNoTopQueries":
    "Aún no hay consultas. Las sentencias que ejecuten tu aplicación y la consola SQL aparecerán aquí.",
  "databases.insightsQueryHidden": "Oculta",
  "databases.insightsMaskedNote":
    "Algunas filas pertenecen a otros roles de la base de datos, por lo que PostgreSQL oculta su SQL en esta vista. Todo lo demás de la fila es real.",
  "databases.insightsTableScansTitle": "Escaneos de tablas",
  "databases.insightsNoTableScans":
    "Aún no hay tablas de usuario con estadísticas de escaneo.",
  "databases.insightsParamsDeclaredValue": "Valor declarado",
  "databases.insightsParamsObservedValue": "Valor observado",
  "databases.insightsParamsObservedHint":
    "Valor en vivo; no confirma que se haya aplicado el valor solicitado.",
  "databases.insightsParamsNotObserved":
    "No se observó la anulación solicitada. Puede estar pendiente o ser inválida.",
  "databases.insightsParamsObservationUnavailable":
    "No se puede verificar esta anulación ahora.",
  "databases.insightsParamsTitle": "Anulaciones de parámetros",
  "databases.insightsParamsDescription":
    "Valores que esta base de datos declaró antes de que se retiraran las anulaciones de parámetros. Siguen aplicándose, pero ya no se pueden cambiar aquí; define valores de sesión predeterminados con ALTER DATABASE … SET en la consola SQL.",
  "databases.insightsEffectiveParamsTitle": "Parámetros no predeterminados",
  "databases.insightsEffectiveParamsDescription":
    "Todos los valores vigentes que no están en su valor predeterminado, incluidos los que gestiona la plataforma. Solo lectura.",
  "databases.insightsNoParams":
    "Todos los parámetros tienen sus valores predeterminados.",
  "databases.insightsColTable": "Tabla",
  "databases.insightsColRelation": "Tabla o índice",
  "databases.insightsIndexOn": "índice en {table}",
  "databases.insightsColSize": "Tamaño",
  "databases.insightsColUser": "Usuario",
  "databases.insightsColState": "Estado",
  "databases.insightsColDuration": "Duración",
  "databases.insightsColQuery": "Consulta",
  "databases.insightsColCalls": "Llamadas",
  "databases.insightsColTotalTime": "Tiempo total",
  "databases.insightsColMeanTime": "Tiempo medio",
  "databases.insightsColSeqScans": "Escaneos secuenciales",
  "databases.insightsColIdxScans": "Escaneos de índice",
  "databases.insightsColLiveRows": "Filas activas",
  "databases.insightsColParam": "Parámetro",
  "databases.insightsColSetting": "Valor",
  "databases.insightsColSource": "Origen",
  "databases.sqlTitle": "Consola SQL",
  "databases.sqlDescription":
    "Ejecuta una sola sentencia SQL en esta base de datos. Los resultados se limitan a 500 filas y las consultas agotan el tiempo de espera a los 10 segundos.",
  "databases.sqlEditorLabel": "Consulta SQL",
  "databases.sqlShortcut": "Pulsa Ctrl+Enter o ⌘+Enter para ejecutar",
  "databases.sqlCreating":
    "Esta base de datos aún se está creando. El SQL se podrá ejecutar cuando esté Disponible; tu consulta y el historial se conservan.",
  "databases.sqlRecovering":
    "Esta base de datos aún se está recuperando. El SQL se podrá ejecutar cuando esté Disponible; tu consulta y el historial se conservan.",
  "databases.sqlRecoveryFailed":
    "La recuperación de esta base de datos falló, así que no puede ejecutar SQL. Elimínala e inicia una nueva recuperación desde la base de datos de origen.",
  "databases.sqlUpgrading":
    "Se está ejecutando una actualización de PostgreSQL sin conexión. El SQL volverá a ejecutarse cuando la base de datos esté Disponible; tu consulta y el historial se conservan.",
  "databases.sqlRestarting":
    "Esta base de datos se está reiniciando. Espera a que esté Disponible para ejecutar SQL; tu consulta y el historial se conservan.",
  "databases.sqlSuspended":
    "Esta base de datos está suspendida. Reanúdala para ejecutar SQL; tu consulta y el historial se conservan.",
  "databases.sqlRun": "Ejecutar consulta",
  "databases.sqlRunning": "Ejecutando…",
  "databases.sqlUnknownError":
    "No se pudo ejecutar la consulta. Inténtalo de nuevo.",
  "databases.sqlReturnedRows_one": "{count} fila devuelta",
  "databases.sqlReturnedRows_many": "{count} de filas devueltas",
  "databases.sqlReturnedRows_other": "{count} filas devueltas",
  "databases.sqlAffectedRows_one": "{count} fila afectada",
  "databases.sqlAffectedRows_many": "{count} de filas afectadas",
  "databases.sqlAffectedRows_other": "{count} filas afectadas",
  "databases.sqlTruncated": "Resultado limitado a {limit} filas",
  "databases.sqlNull": "NULL",
  "databases.sqlNullLabel": "SQL NULL (sin valor)",
  "databases.sqlNoRows": "La consulta no devolvió ninguna fila.",
  "databases.sqlPrevious": "Anterior",
  "databases.sqlNext": "Siguiente",
  "databases.sqlPage": "Página {page} de {pages}",
  "databases.sqlHistory": "Historial de consultas",
  "databases.sqlClearHistory": "Borrar",
  "databases.sqlNoHistory":
    "Las consultas ejecutadas en esta sesión del navegador aparecen aquí.",
  "databases.sqlConfirmTitle":
    "¿Ejecutar una sentencia que puede modificar datos?",
  "databases.sqlConfirmDescription":
    "Esta sentencia no se reconoce como de solo lectura. Puede cambiar o eliminar datos de la base de datos y bex no puede deshacerlo.",
  "databases.sqlConfirmCancel": "Cancelar",
  "databases.sqlConfirmRun": "Ejecutar sentencia",
  // --- Sidebar and page headings (w3/m641) ---
  "databases.navInfo": "Información",
  "databases.navLogs": "Logs",
  "databases.navMetrics": "Métricas",
  "databases.navPlan": "Plan",
  "databases.navApps": "Apps",
  "databases.navRecovery": "Recuperación",
  "databases.logsRangeLabel": "Intervalo de tiempo",
  "databases.logsLoading": "Cargando logs de la base de datos…",
  "databases.logsEmptyTitle": "Aún no hay logs de la base de datos",
  "databases.logsEmptyBody":
    "La salida de Postgres de este intervalo de tiempo aparecerá aquí.",
  "databases.fieldNameDescription":
    "Un nombre único para tu instancia de Postgres.",
  "databases.fieldDatabaseNameDescription":
    "El dbname de Postgres; solo se define al crearla. Déjalo vacío para generar uno.",
  "databases.fieldDatabaseUserDescription":
    "El usuario de Postgres propietario de la base de datos; solo se define al crearla. Déjalo vacío para generar uno.",
  "databases.fieldPlanDescription":
    "Define la RAM y la CPU de tu base de datos. Puedes cambiar el cómputo más adelante.",
  "databases.planPaymentAddTitle": "Añade un método de pago",
  "databases.planPaymentUpdateTitle": "Actualiza tu método de pago",
  "databases.planPaymentAddToUpgradeTitle":
    "Añade un método de pago para mejorar el plan",
  "databases.planPaymentUpdateToUpgradeTitle":
    "Actualiza tu método de pago para mejorar el plan",
  "databases.planPaymentHeldMessage":
    "Esta base de datos seguirá suspendida hasta que tu espacio de trabajo tenga una tarjeta válida.",
  "databases.planPaymentInvalidMessage":
    "La tarjeta de tu espacio de trabajo no es válida.",
  "databases.planPaymentResumeMessage":
    "Mejorar el plan reanuda esta base de datos.",
  "databases.planPaymentAddCard": "Añadir tarjeta",
  "databases.planPaymentUpdateCard": "Actualizar tarjeta",
  "databases.planPickerAddCardAndSave": "Añadir tarjeta y guardar",
  "databases.planPickerUpdateCardAndSave": "Actualizar tarjeta y guardar",
  "databases.planCardStepAddTitle": "Añade una tarjeta para mejorar el plan",
  "databases.planCardStepUpdateTitle":
    "Actualiza tu tarjeta para mejorar el plan",
  "databases.planCardStepDescription":
    "{name} es un plan de pago. A continuación, revisarás el nuevo precio.",
  "databases.planCardStepWaiting":
    "Termina en la pestaña nueva. La revisión se abrirá aquí cuando se guarde tu tarjeta.",
  "databases.planPickerFree":
    "Las bases de datos gratuitas caducan a los 30 días y están pensadas para pruebas y prototipos.",
  "databases.fieldDiskDescription":
    "La capacidad de tu base de datos, en GB. Puedes aumentarla más adelante, pero no reducirla.",
  "databases.fieldDiskUnit": "GB",
  "databases.fieldVersionDescription":
    "La versión principal de PostgreSQL que ejecuta la base de datos.",
  // --- Apps: admin apps (Render's Postgres Apps page, w4/m551) ---
  "databases.adminAppsDescription":
    "Despliega una app de administración como servicio web en el entorno de esta base de datos, conectada a ella por la red privada.",
  "databases.adminAppsErrorTitle": "No se pudieron cargar las apps",
  "databases.adminAppsErrorBody":
    "Algo salió mal al cargar las apps de esta base de datos. Inténtalo de nuevo en un momento.",
  "databases.adminAppPgAdminDescription":
    "Administración general de PostgreSQL. Gestiona esquemas, tablas e índices. Ejecuta consultas puntuales y consulta sus planes de ejecución.",
  "databases.adminAppPgHeroDescription":
    "Un panel de rendimiento para tu base de datos. Supervisa el uso de recursos, analiza las conexiones activas e inspecciona las consultas recientes para encontrar cuellos de botella.",
  "databases.adminAppDocs": "Leer la documentación",
  "databases.adminAppDeploy": "Desplegar app",
  "databases.adminAppOpen": "Abrir app",
  "databases.adminAppManage": "Gestionar",
  "databases.adminAppDialogTitle": "Crear una app de {app}",
  "databases.adminAppDialogDescription":
    "Esto desplegará un nuevo servicio web en el mismo entorno que tu base de datos. Puedes configurarlo como cualquier otro servicio web.",
  "databases.adminAppAuthentication": "Autenticación",
  "databases.adminAppAuthenticationHint":
    "Hemos generado automáticamente un nombre de usuario y una contraseña para tu instancia de {app}. Puedes personalizarlos abajo.",
  "databases.adminAppUsername": "Nombre de usuario",
  "databases.adminAppPassword": "Contraseña",
  "databases.adminAppShow": "Mostrar {field}",
  "databases.adminAppHide": "Ocultar {field}",
  "databases.adminAppMonthlyCharges": "Cargos mensuales",
  "databases.adminAppMonthlyChargesHint":
    "Las instancias de servicio web se facturan de forma prorrateada por segundo. Los cargos de abajo solo reflejan los de {app}.",
  "databases.adminAppBillingStarter": "Servicio web - instancia Starter",
  "databases.adminAppBillingFree": "Servicio web - instancia Free",
  "databases.adminAppBillingDisk": "Disco - {size} GB",
  "databases.adminAppBillingPrice": "${usd} / mes",
  "databases.adminAppDeploySubmit": "Desplegar {app}",
  "databases.adminAppDeployed": "{app} desplegado en {service}.",
  "databases.adminAppDeployError":
    "No se pudo crear la app. ¿Intentarlo de nuevo?",
  "databases.adminAppPaymentRequired":
    "Añade un método de pago a este workspace para desplegar {app}.",
  "databases.adminAppErrorTitle": "Error",
  "databases.connectInternalTitle": "URL interna de la base de datos",
  "databases.connectExternalTitle": "URL externa de la base de datos",
  "databases.connectCliTitle": "Comando PSQL",
  "databases.connectCertPendingBody":
    "Se está emitiendo un certificado de confianza pública (suele tardar unos minutos). Hasta entonces, conéctate con la CA de la tarjeta {link} en Información o con sslmode=require. Cuando se emita, la URL externa no necesitará CA, como en Render; vuelve a abrir Conectar para actualizar.",
  "databases.connectCertFailedBody":
    "Falló la emisión del certificado de confianza pública de esta base de datos, y bex lo reintenta automáticamente. Mientras tanto, la CA funciona: conéctate con la CA de la tarjeta {link} en Información o con sslmode=require.",
  "databases.datadogKeyLabel": "Clave de API de Datadog",
  "databases.datadogKeyHelp":
    "La clave de API que se usa para enviar métricas a Datadog. Al configurarla se activa la supervisión de Datadog.",
  "databases.datadogSiteLabel": "Región de Datadog",
  "databases.datadogSiteHelp":
    "La clave de región que se usa para enviar métricas a Datadog.",
  "databases.datadogSiteDefault": "{site} (predeterminada)",
  "databases.datadogRecoveryHint":
    "Déjala vacía para copiar la clave de API y la región de Datadog de esta base de datos.",
  "databases.datadogConfigured": "Configurada",
  "databases.datadogNotConfigured": "No configurada",
  "databases.datadogAddTitle": "Añadir clave de API de Datadog",
  "databases.datadogAddBody":
    "Al activar la integración de Datadog obtendrás más métricas sobre el host y el disco de las instancias de Postgres.",
  "databases.datadogReadDocs": "Leer la documentación",
  "databases.datadogKeyRequired": "Se requiere una clave de API",
  "databases.datadogKeyTooLong":
    "datadogAPIKey debe tener como máximo {max} caracteres",
  "databases.datadogAddErrorTitle": "Error:",
  "databases.datadogAddError":
    "Se produjo un error al añadir la clave de API de Datadog.",
  "databases.datadogAddWarning":
    "Activar Datadog requiere reiniciar tu instancia de Postgres y provocará una breve interrupción. Las réplicas también se reiniciarán.",
  "databases.datadogAddSubmit": "Activar Datadog",
  "databases.datadogRemoveTitle": "Eliminar la clave de API de Datadog",
  "databases.datadogRemoveBody":
    "Eliminar la clave de API de Datadog {restart}.",
  "databases.datadogRemoveRestart": "reiniciará la base de datos",
  "databases.datadogRemoved": "Clave de API de Datadog eliminada.",
  "databases.datadogRemoveError":
    "Se produjo un error al eliminar la clave de API de Datadog.",
  "databases.replicaPrimary": "Primario",
  "databases.replicaPoolTooltip":
    "Las réplicas reflejan la configuración de la base de datos primaria. Cambia el primario para cambiar esta réplica.",
  "databases.replicaInstanceTitle": "Instancia de Postgres",
  "databases.replicaComputePlan": "Plan de cómputo",
  "databases.replicaComputePlanNote":
    "Las réplicas siguen el plan de cómputo de su base de datos primaria. Para mejorar una réplica, mejora el primario.",
  "databases.replicaPlanNotice":
    "Las réplicas siguen el plan de su base de datos primaria. Para mejorar el plan de una réplica, {link}.",
  "databases.replicaPlanNoticeLink": "mejora el plan del primario",
  "databases.replicaRecoveryNotice":
    "Solo se hacen copias de seguridad de las bases de datos primarias.",
  "databases.replicaDelete": "Eliminar réplica",
  "databases.replicaDeleteTitle": "¿Eliminar la réplica de lectura {name}?",
  "databases.replicaRestart": "Reiniciar réplica",
  "databases.replicaRestartBody":
    "Tu réplica no estará disponible durante unos minutos mientras se reinicia.",
};

export default esDatabases;

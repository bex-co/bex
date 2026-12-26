const es: Record<string, string> = {
  "sandboxGroupPages.navSandboxes": "Sandboxes",
  "sandboxGroupPages.navSnapshots": "Snapshots",
  "sandboxGroupPages.navImages": "Imágenes",
  "sandboxGroupPages.navSettings": "Configuración",
  "sandboxGroupPages.navCredentials": "Credenciales",
  "sandboxGroupPages.credentialsTitle": "Intermediación de credenciales",
  "sandboxGroupPages.statusCreating": "Creándose",
  "sandboxGroupPages.statusRunning": "En ejecución",
  "sandboxGroupPages.statusResuming": "Reanudando",
  "sandboxGroupPages.statusSuspending": "Suspendiendo",
  "sandboxGroupPages.statusSuspended": "Suspendido",
  "sandboxGroupPages.statusErrored": "Con error",
  "sandboxGroupPages.statusTerminated": "Terminado",
  "sandboxGroupPages.rangeLabel": "Intervalo de tiempo",
  "sandboxGroupPages.rangeHour": "Última hora",
  "sandboxGroupPages.rangeDay": "Últimas 24 horas",
  "sandboxGroupPages.rangeWeek": "Últimos 7 días",
  "sandboxGroupPages.rangeMonth": "Últimos 30 días",
  "sandboxGroupPages.rangeAll": "Todo el periodo",
  "sandboxGroupPages.searchSandboxes":
    "Busca por nombre, ID del sandbox o estado",
  "sandboxGroupPages.searchSnapshots": "Busca snapshots",
  "sandboxGroupPages.searchImages": "Busca imágenes",
  "sandboxGroupPages.pauseLive": "Pausar actualizaciones en vivo",
  "sandboxGroupPages.resumeLive": "Reanudar actualizaciones en vivo",
  "sandboxGroupPages.showHideColumns": "Mostrar u ocultar columnas",
  "sandboxGroupPages.summaryTotal": "Total",
  "sandboxGroupPages.summaryErrored": "Con error",
  "sandboxGroupPages.summaryErroredTip":
    "Proporción de sandboxes del intervalo de tiempo que terminaron con un error.",
  "sandboxGroupPages.summaryRunning": "En ejecución",
  "sandboxGroupPages.summaryRunningTip":
    "Creándose, en ejecución, reanudándose o suspendiéndose ahora, sea cual sea el intervalo de tiempo. Cuentan para el límite de concurrencia.",
  "sandboxGroupPages.loadRunsError":
    "No se pudieron cargar las ejecuciones de sandboxes",
  "sandboxGroupPages.runsChartLabel":
    "Ejecuciones de sandboxes finalizadas: {succeeded} correctas, {errored} con error",
  "sandboxGroupPages.runsSucceeded": "Correctas",
  "sandboxGroupPages.runsErrored": "Con error",
  "sandboxGroupPages.selectedCount_one": "{count} sandbox seleccionado",
  "sandboxGroupPages.selectedCount_many": "{count} de sandboxes seleccionados",
  "sandboxGroupPages.selectedCount_other": "{count} sandboxes seleccionados",
  "sandboxGroupPages.suspendSelected": "Suspender",
  "sandboxGroupPages.suspendTitle_one": "Suspender {count} sandbox",
  "sandboxGroupPages.suspendTitle_many": "Suspender {count} de sandboxes",
  "sandboxGroupPages.suspendTitle_other": "Suspender {count} sandboxes",
  "sandboxGroupPages.suspendDescriptionNamed":
    "¿Suspender {name}? Los comandos y shells en ejecución se desconectarán. Los archivos de cada sandbox se conservan y sus comandos en ejecución terminan; su próxima conexión lo reanuda.",
  "sandboxGroupPages.suspendDescription_one":
    "¿Suspender {count} sandbox? Los comandos y shells en ejecución se desconectarán. Los archivos de cada sandbox se conservan y sus comandos en ejecución terminan; su próxima conexión lo reanuda.",
  "sandboxGroupPages.suspendDescription_many":
    "¿Suspender {count} de sandboxes? Los comandos y shells en ejecución se desconectarán. Los archivos de cada sandbox se conservan y sus comandos en ejecución terminan; su próxima conexión lo reanuda.",
  "sandboxGroupPages.suspendDescription_other":
    "¿Suspender {count} sandboxes? Los comandos y shells en ejecución se desconectarán. Los archivos de cada sandbox se conservan y sus comandos en ejecución terminan; su próxima conexión lo reanuda.",
  "sandboxGroupPages.suspendRequested_one":
    "Suspensión solicitada para {count} sandbox.",
  "sandboxGroupPages.suspendRequested_many":
    "Suspensión solicitada para {count} de sandboxes.",
  "sandboxGroupPages.suspendRequested_other":
    "Suspensión solicitada para {count} sandboxes.",
  "sandboxGroupPages.suspendFailed_one":
    "No se pudo suspender {count} sandbox. {reason}",
  "sandboxGroupPages.suspendFailed_many":
    "No se pudieron suspender {count} de sandboxes. {reason}",
  "sandboxGroupPages.suspendFailed_other":
    "No se pudieron suspender {count} sandboxes. {reason}",
  "sandboxGroupPages.suspendErrorFallback":
    "No se pudo suspender el sandbox. Inténtalo de nuevo en breve.",
  "sandboxGroupPages.sandboxNameWithId": "{name} ({id})",
  "sandboxGroupPages.terminateSelected": "Terminar",
  "sandboxGroupPages.terminateTitle_one": "¿Terminar {count} sandbox?",
  "sandboxGroupPages.terminateTitle_many": "¿Terminar {count} de sandboxes?",
  "sandboxGroupPages.terminateTitle_other": "¿Terminar {count} sandboxes?",
  "sandboxGroupPages.terminateDescription_one":
    "{count} sandbox se detiene y se pierde todo lo que contenga que no esté en un snapshot.",
  "sandboxGroupPages.terminateDescription_many":
    "Los {count} de sandboxes se detienen y se pierde todo lo que contengan que no esté en un snapshot.",
  "sandboxGroupPages.terminateDescription_other":
    "Los {count} sandboxes se detienen y se pierde todo lo que contengan que no esté en un snapshot.",
  "sandboxGroupPages.terminateConfirm": "Terminar",
  "sandboxGroupPages.terminateFailed_one":
    "No se pudo terminar {count} sandbox. Inténtalo de nuevo.",
  "sandboxGroupPages.terminateFailed_many":
    "No se pudieron terminar {count} de sandboxes. Inténtalo de nuevo.",
  "sandboxGroupPages.terminateFailed_other":
    "No se pudieron terminar {count} sandboxes. Inténtalo de nuevo.",
  "sandboxGroupPages.terminateStarted_one": "Terminando {count} sandbox",
  "sandboxGroupPages.terminateStarted_many": "Terminando {count} de sandboxes",
  "sandboxGroupPages.terminateStarted_other": "Terminando {count} sandboxes",
  "sandboxGroupPages.suspendSandbox": "Suspender sandbox",
  "sandboxGroupPages.terminateSandbox": "Terminar sandbox",
  "sandboxGroupPages.sandboxActions": "Acciones del sandbox",
  "sandboxGroupPages.loadSandboxError": "No se pudo cargar el sandbox",
  "sandboxGroupPages.loadSandboxesError": "No se pudieron cargar los sandboxes",
  "sandboxGroupPages.noMatchingSandboxes": "No hay sandboxes que coincidan",
  "sandboxGroupPages.noMatchingSandboxesHelp":
    "Prueba otra búsqueda o amplía el intervalo de tiempo.",
  "sandboxGroupPages.clearFilters": "Borrar filtros",
  "sandboxGroupPages.firstSandboxTitle": "Crea tu primer sandbox",
  "sandboxGroupPages.firstSandboxDescription":
    "Inicia un sandbox desde la CLI o configura tu código para crear sandboxes mediante programación con los SDK de TypeScript y Python.",
  "sandboxGroupPages.starterCli": "CLI",
  "sandboxGroupPages.starterSdk": "SDK",
  "sandboxGroupPages.starterInstallCli":
    "Instala o actualiza a la última versión de la CLI",
  "sandboxGroupPages.starterHomebrew": "Homebrew",
  "sandboxGroupPages.starterDirect": "Descarga directa",
  "sandboxGroupPages.starterLogin":
    "Inicia sesión y usa este espacio de trabajo",
  "sandboxGroupPages.starterCreateSandbox":
    "Crea un sandbox con los valores predeterminados",
  "sandboxGroupPages.starterApiKey": "Configura tu clave de API",
  "sandboxGroupPages.starterApiKeyHelp":
    "Ejecuta esto en la terminal desde la que ejecutarás tu código. El SDK lee tu clave de la variable de entorno RENDER_API_KEY. Sustituye el valor de ejemplo por una clave de API de bex.",
  "sandboxGroupPages.starterInstallSdk":
    "Configura un proyecto e instala el SDK",
  "sandboxGroupPages.starterPythonNeeds":
    "Requiere Python 3.10 o posterior. -U actualiza un SDK anterior; la versión 1.4.0 y anteriores no admiten sandboxes.",
  "sandboxGroupPages.starterNodeNeeds":
    "Requiere Node.js 18 o posterior. @latest también actualiza un SDK anterior que ya esté instalado.",
  "sandboxGroupPages.starterFirstSandboxFile": "Inicializa tu primer sandbox",
  "sandboxGroupPages.starterRun": "Ejecuta tu código en local",
  "sandboxGroupPages.starterTypeScript": "TypeScript",
  "sandboxGroupPages.starterPython": "Python",
  "sandboxGroupPages.colSandbox": "Sandbox",
  "sandboxGroupPages.colStatus": "Estado",
  "sandboxGroupPages.colCreated": "Creado",
  "sandboxGroupPages.colDuration": "Duración",
  "sandboxGroupPages.colPlan": "Plan",
  "sandboxGroupPages.colSource": "Iniciado desde",
  "sandboxGroupPages.colActions": "Acciones",
  "sandboxGroupPages.selectAll":
    "Seleccionar todos los sandboxes de esta página",
  "sandboxGroupPages.selectSandbox": "Seleccionar {name}",
  "sandboxGroupPages.baseImage": "Imagen base",
  "sandboxGroupPages.importedImage": "Imagen importada",
  "sandboxGroupPages.previousPage": "Anterior",
  "sandboxGroupPages.nextPage": "Siguiente",
  "sandboxGroupPages.switchedToRunning":
    "El sandbox que seleccionaste se detuvo. Se cambió a uno en ejecución.",
  "sandboxGroupPages.copied": "Copiado",
  "sandboxGroupPages.copyError": "No se pudo copiar",
  "sandboxGroupPages.copySandboxId": "Copiar ID del sandbox",
  "sandboxGroupPages.copySnapshotId": "Copiar ID del snapshot",
  "sandboxGroupPages.tabEvents": "Eventos",
  "sandboxGroupPages.tabDetails": "Detalles",
  "sandboxGroupPages.tabLogs": "Logs",
  "sandboxGroupPages.tabShell": "Shell",
  "sandboxGroupPages.shellConnecting": "Conectando…",
  "sandboxGroupPages.shellConnected": "Conectado",
  "sandboxGroupPages.shellExited": "La shell terminó.",
  "sandboxGroupPages.shellDisconnected": "La shell se desconectó.",
  "sandboxGroupPages.shellCouldNotStart": "No se pudo iniciar la shell.",
  "sandboxGroupPages.shellCouldNotStartRetry":
    "No se pudo iniciar la shell. Vuelve a intentarlo en unos momentos.",
  "sandboxGroupPages.shellStartNew": "Iniciar una shell nueva",
  "sandboxGroupPages.shellEndRevoked": "Tu acceso a este sandbox terminó.",
  "sandboxGroupPages.shellEndStopped":
    "El sandbox dejó de ejecutarse. Inicia una shell nueva para reanudarlo.",
  "sandboxGroupPages.shellEndTimeout":
    "La shell alcanzó su límite de tiempo. Inicia una shell nueva para seguir trabajando.",
  "sandboxGroupPages.shellEndUnverified":
    "No se pudo volver a comprobar tu acceso, así que la shell se cerró. Inicia una shell nueva para intentarlo de nuevo.",
  "sandboxGroupPages.shellEndIdle":
    "Se cerró tras {duration} sin actividad para que el sandbox pueda suspenderse.",
  "sandboxGroupPages.shellLimited": "El acceso a la shell está limitado",
  "sandboxGroupPages.shellProtected": "Entorno protegido",
  "sandboxGroupPages.shellForbidden":
    "No tienes permiso para abrir una shell en este sandbox.",
  "sandboxGroupPages.shellSuspended": "Este sandbox está suspendido",
  "sandboxGroupPages.shellResumeAndOpen": "Reanudar y abrir la shell",
  "sandboxGroupPages.shellUnavailable":
    "La shell en el navegador no está habilitada en esta plataforma. Conéctate por SSH.",
  "sandboxGroupPages.shellStillResuming":
    "El sandbox todavía se está reanudando. Vuelve a intentarlo en unos momentos.",
  "sandboxGroupPages.shellGroupLimit":
    "Este grupo alcanzó su límite de {limit} sandboxes en ejecución. Detén uno y vuelve a intentarlo.",
  "sandboxGroupPages.shellGroupLimitNoCount":
    "Este grupo alcanzó su límite de sandboxes en ejecución. Detén uno y vuelve a intentarlo.",
  "sandboxGroupPages.shellSandboxEnded":
    "El sandbox terminó, así que no se puede iniciar una shell.",
  "sandboxGroupPages.shellNotAvailable":
    "No hay una shell disponible para este sandbox. Es posible que haya terminado.",
  "sandboxGroupPages.viewInLogs": "Ver en los logs",
  "sandboxGroupPages.eventFullCommand": "Comando completo",
  "sandboxGroupPages.eventPath": "Ruta",
  "sandboxGroupPages.copyFullCommand": "Copiar comando completo",
  "sandboxGroupPages.copyPath": "Copiar ruta",
  "sandboxGroupPages.eventExitCode": "Código de salida",
  "sandboxGroupPages.eventExecutionId": "ID de ejecución",
  "sandboxGroupPages.copyExecutionId": "Copiar ID de ejecución",
  "sandboxGroupPages.showMore": "Mostrar más",
  "sandboxGroupPages.showLess": "Mostrar menos",
  "sandboxGroupPages.logsEmptyTitle": "No hay logs para mostrar",
  "sandboxGroupPages.logsEmptyBody":
    "No se encontraron logs en el intervalo de tiempo seleccionado.",
  "sandboxGroupPages.logsLoading": "Cargando logs…",
  "sandboxGroupPages.logsRangeLabel": "Intervalo de tiempo",
  "sandboxGroupPages.tabVersions": "Versiones",
  "sandboxGroupPages.sandboxGoneTitle": "No se encontró el sandbox",
  "sandboxGroupPages.sandboxGoneDescription":
    "{id} no es un sandbox que puedas ver en este grupo.",
  "sandboxGroupPages.loadingEvents": "Cargando eventos",
  "sandboxGroupPages.loadEventsError":
    "No se pudieron cargar los eventos. Inténtalo de nuevo en un momento.",
  "sandboxGroupPages.noEvents": "Todavía no hay eventos.",
  "sandboxGroupPages.loadingEarlierEvents": "Cargando eventos anteriores",
  "sandboxGroupPages.eventCreated": "Creado",
  "sandboxGroupPages.eventReady": "Listo",
  "sandboxGroupPages.eventSuspending": "Suspendiendo",
  "sandboxGroupPages.eventSuspended": "Suspendido",
  "sandboxGroupPages.eventResuming": "Reanudando",
  "sandboxGroupPages.eventTerminated": "Terminado",
  "sandboxGroupPages.eventErrored": "Con error",
  "sandboxGroupPages.eventFileTransfer":
    "Transferencia de archivos ({operation})",
  "sandboxGroupPages.eventSource": "Origen",
  "sandboxGroupPages.eventApiKey": "Clave de API",
  "sandboxGroupPages.eventSnapshotId": "ID de la instantánea",
  "sandboxGroupPages.eventResumed": "Reanudado",
  "sandboxGroupPages.eventRan": "Ejecutó",
  "sandboxGroupPages.eventSnapshot": "Snapshot",
  "sandboxGroupPages.viewSnapshot": "Ver snapshot",
  "sandboxGroupPages.sourceSdk": "SDK",
  "sandboxGroupPages.sourceCli": "CLI",
  "sandboxGroupPages.sourceApi": "API",
  "sandboxGroupPages.sourceDashboard": "Panel",
  "sandboxGroupPages.triggerIdleTimeout": "Tiempo de inactividad",
  "sandboxGroupPages.triggerSystem": "bex",
  "sandboxGroupPages.triggerConnection":
    "Nuevo comando o transferencia de archivos",
  "sandboxGroupPages.triggerManual": "Manual",
  "sandboxGroupPages.triggerGroupSuspended": "Grupo de sandboxes suspendido",
  "sandboxGroupPages.triggerWorkspaceSuspended":
    "Espacio de trabajo suspendido",
  "sandboxGroupPages.sourceSsh": "SSH",
  "sandboxGroupPages.eventBy": "Por",
  "sandboxGroupPages.eventVia": "mediante {source}",
  "sandboxGroupPages.eventRanFor": "Se ejecutó durante",
  "sandboxGroupPages.eventTime": "Hora",
  "sandboxGroupPages.eventFailedAttempts": "Intentos fallidos",
  "sandboxGroupPages.eventResumeFailed": "Error al reanudar",
  "sandboxGroupPages.eventFailedToStart": "No se pudo iniciar",
  "sandboxGroupPages.eventLabelTerminated": "{label} · terminado",
  "sandboxGroupPages.suspendCauseIdleTimeout":
    "Se alcanzó el tiempo de inactividad configurado ({timeout})",
  "sandboxGroupPages.suspendCauseIdleTimeoutBare":
    "Se alcanzó el tiempo de inactividad configurado",
  "sandboxGroupPages.suspendCauseSystem": "Suspendido por bex",
  "sandboxGroupPages.suspendCauseWhoVia": "{who} mediante {source}",
  "sandboxGroupPages.suspendCauseRequestedBy": "Solicitado por {who}",
  "sandboxGroupPages.suspendCauseRequestedVia": "Solicitado mediante {source}",
  "sandboxGroupPages.suspendCauseUnavailable": "Detalles no disponibles",
  "sandboxGroupPages.suspendCauseNone": "No se registró ninguna causa",
  "sandboxGroupPages.loading": "Cargando",
  "sandboxGroupPages.loadSnapshotsError": "No se pudieron cargar los snapshots",
  "sandboxGroupPages.detailSandboxId": "ID del sandbox",
  "sandboxGroupPages.detailGroup": "Grupo",
  "sandboxGroupPages.detailPlan": "Plan",
  "sandboxGroupPages.planSize": "{plan} ({cpus} CPU, {memory} GB de memoria)",
  "sandboxGroupPages.detailCreated": "Creado",
  "sandboxGroupPages.detailEnded": "Finalizado",
  "sandboxGroupPages.detailCost": "Costo",
  "sandboxGroupPages.detailDuration": "Duración",
  "sandboxGroupPages.detailTimeout": "Tiempo de espera",
  "sandboxGroupPages.detailIdleTimeout": "Tiempo de inactividad",
  "sandboxGroupPages.off": "Desactivado",
  "sandboxGroupPages.detailNetwork": "Red",
  "sandboxGroupPages.networkAllowAll": "Permitir todo",
  "sandboxGroupPages.networkDenyAll": "Denegar todo",
  "sandboxGroupPages.networkAllowList": "Lista de permitidos",
  "sandboxGroupPages.detailSource": "Iniciado desde",
  "sandboxGroupPages.goToSnapshot": "Ir al snapshot",
  "sandboxGroupPages.goToImage": "Ir a la imagen",
  "sandboxGroupPages.detailTrigger": "Origen",
  "sandboxGroupPages.detailUser": "Usuario",
  "sandboxGroupPages.detailError": "Error",
  "sandboxGroupPages.errorUnknown":
    "bex no pudo determinar por qué falló este sandbox. Inténtalo de nuevo o {support} indicando el ID del sandbox.",
  "sandboxGroupPages.snapshotCapturing": "Capturando",
  "sandboxGroupPages.snapshotAvailable": "Disponible",
  "sandboxGroupPages.snapshotFailed": "Fallido",
  "sandboxGroupPages.snapshotFailureInternal":
    "Un error interno detuvo la captura.",
  "sandboxGroupPages.snapshotFailureTimeout":
    "Se agotó el tiempo de esta captura.",
  "sandboxGroupPages.snapshotFailureSourceTerminated":
    "El sandbox de origen se terminó antes de que finalizara la captura.",
  "sandboxGroupPages.snapshotFailureSourceErrored":
    "El sandbox de origen falló antes de que finalizara la captura.",
  "sandboxGroupPages.snapshotFailedHelp":
    "Crea un snapshot nuevo para intentarlo otra vez. Los sandboxes nuevos no pueden iniciarse desde este.",
  "sandboxGroupPages.viewInTimeline": "Ver en la cronología",
  "sandboxGroupPages.noMatchingSnapshots": "No hay snapshots que coincidan",
  "sandboxGroupPages.firstSnapshotTitle": "Crea tu primer snapshot",
  "sandboxGroupPages.firstSnapshotDescription":
    "Captura un snapshot para guardar los archivos de un sandbox. Inicia sandboxes nuevos desde el mismo punto sin tener que configurarlo todo otra vez.",
  "sandboxGroupPages.firstSnapshotNeedsRunning":
    "Necesitas un sandbox en ejecución para crear un snapshot.",
  "sandboxGroupPages.starterSnapshotSandbox":
    "Crea un snapshot de un sandbox en ejecución",
  "sandboxGroupPages.starterStartFromSnapshot":
    "Crea sandboxes a partir del snapshot",
  "sandboxGroupPages.starterSnapshotCode": "Configura tu código",
  "sandboxGroupPages.colSnapshot": "Snapshot",
  "sandboxGroupPages.colSourceSandbox": "Sandbox de origen",
  "sandboxGroupPages.colSize": "Tamaño",
  "sandboxGroupPages.colCaptured": "Capturado",
  "sandboxGroupPages.colExpires": "Caduca",
  "sandboxGroupPages.never": "Nunca",
  "sandboxGroupPages.snapshotGoneTitle": "No se encontró el snapshot",
  "sandboxGroupPages.snapshotGoneDescription":
    "{id} no es un snapshot que puedas ver en este espacio de trabajo. Puede que se haya eliminado o que haya caducado.",
  "sandboxGroupPages.detailType": "Tipo",
  "sandboxGroupPages.kindFilesystem": "Sistema de archivos",
  "sandboxGroupPages.kindRuntime": "Runtime",
  "sandboxGroupPages.detailResourceConstraint": "Restricción de recursos",
  "sandboxGroupPages.detailLifecycle": "Ciclo de vida",
  "sandboxGroupPages.lifecycleKept": "Se conserva hasta que se elimine",
  "sandboxGroupPages.lifecycleAfterUse":
    "Caduca {days} días después de su último uso",
  "sandboxGroupPages.noSandboxesFromSnapshot":
    "Ningún sandbox se ha iniciado desde este snapshot.",
  "sandboxGroupPages.restoreTitle": "Inicia un sandbox desde este snapshot",
  "sandboxGroupPages.deleteSnapshot": "Eliminar snapshot",
  "sandboxGroupPages.deleteSnapshotTitle": "¿Eliminar el snapshot?",
  "sandboxGroupPages.deleteSnapshotDescription":
    "Esto elimina {name} de forma permanente. Los sandboxes nuevos no podrán iniciarse desde él. Los sandboxes que ya se iniciaron desde él siguen en ejecución.",
  "sandboxGroupPages.deleteSnapshotError":
    "No se pudo eliminar el snapshot. Inténtalo de nuevo.",
  "sandboxGroupPages.snapshotDeleted": "Snapshot {name} eliminado",
  "sandboxGroupPages.imageQueued": "En cola",
  "sandboxGroupPages.imageImporting": "Importando",
  "sandboxGroupPages.imageAvailable": "Disponible",
  "sandboxGroupPages.imageUnavailable": "No disponible",
  "sandboxGroupPages.imageFailed": "Fallida",
  "sandboxGroupPages.imageLatest": "Más reciente",
  "sandboxGroupPages.imageImportingHelp":
    "Los sandboxes se inician desde la versión disponible más reciente hasta que esta termine.",
  "sandboxGroupPages.imageFailureTimeout": "La importación tardó demasiado.",
  "sandboxGroupPages.imageFailureRetries":
    "La importación falló tras varios intentos.",
  "sandboxGroupPages.imageFailureCredentials":
    "bex no pudo descargar la imagen. Revisa las credenciales del registro.",
  "sandboxGroupPages.imageFailureNotFound":
    "bex no encontró la imagen. Revisa el nombre y la etiqueta de la imagen.",
  "sandboxGroupPages.imageFailurePull": "bex no pudo descargar la imagen.",
  "sandboxGroupPages.imageFailurePlatform":
    "La imagen es para {platform}. Los sandboxes solo admiten linux/amd64.",
  "sandboxGroupPages.imageFailureMissing":
    "A la imagen le falta {what}, que los sandboxes necesitan para iniciarse. Usa una imagen con shell, como una variante slim o Alpine.",
  "sandboxGroupPages.imageFailureConvert":
    "bex no pudo convertir la imagen. Intenta importarla de nuevo.",
  "sandboxGroupPages.imageFailureLayers":
    "bex no pudo leer las capas de la imagen.",
  "sandboxGroupPages.imageFailureStart": "No se pudo iniciar la importación.",
  "sandboxGroupPages.imageFailureStopped":
    "La importación se detuvo antes de terminar.",
  "sandboxGroupPages.loadImagesError": "No se pudieron cargar las imágenes",
  "sandboxGroupPages.noMatchingImages": "No hay imágenes que coincidan",
  "sandboxGroupPages.firstImageTitle": "Importa tu primera imagen",
  "sandboxGroupPages.firstImageDescription":
    "Importa una imagen desde un registro para que los sandboxes puedan iniciarse desde ella. Impórtala con la CLI o el SDK y luego inicia sandboxes desde ella.",
  "sandboxGroupPages.starterImportImage": "Importa una imagen (linux/amd64)",
  "sandboxGroupPages.starterStartFromImage":
    "Crea sandboxes a partir de la imagen",
  "sandboxGroupPages.starterImportCode": "Importa imágenes",
  "sandboxGroupPages.colImage": "Imagen",
  "sandboxGroupPages.colSourceImage": "Origen",
  "sandboxGroupPages.colLatestAvailable": "Última disponible",
  "sandboxGroupPages.colUpdated": "Actualizada",
  "sandboxGroupPages.imageGoneTitle": "No se encontró la imagen",
  "sandboxGroupPages.imageGoneDescription":
    "Este grupo no tiene ninguna imagen llamada {name}.",
  "sandboxGroupPages.detailLatestAvailable": "Última versión disponible",
  "sandboxGroupPages.detailImageSource": "Origen",
  "sandboxGroupPages.detailImage": "Imagen",
  "sandboxGroupPages.detailDigest": "Digest",
  "sandboxGroupPages.detailVersionId": "ID de versión",
  "sandboxGroupPages.noSandboxesFromImage":
    "Ningún sandbox se ha iniciado desde esta imagen.",
  "sandboxGroupPages.general": "General",
  "sandboxGroupPages.makeDefault": "Establecer como predeterminado",
  "sandboxGroupPages.madeDefault":
    "{name} es ahora el grupo de sandbox predeterminado",
  "sandboxGroupPages.makeDefaultError":
    "No se pudo establecer {name} como grupo de sandbox predeterminado. ¿Intentar de nuevo?",
  "sandboxGroupPages.nameHelp": "Un nombre único para tu grupo de sandbox.",
  "sandboxGroupPages.namePlaceholder": "example-agent-sandboxes",
  "sandboxGroupPages.nameEdit": "Editar nombre",
  "sandboxGroupPages.nameRequired": "Obligatorio",
  "sandboxGroupPages.nameSaved": "Nombre guardado",
  "sandboxGroupPages.renameError":
    "No se pudo cambiar el nombre del grupo de sandbox. ¿Intentar de nuevo?",
  "sandboxGroupPages.limitHelp":
    "El número máximo de sandboxes que pueden ejecutarse al mismo tiempo en este grupo.",
  "sandboxGroupPages.customImages": "Imágenes personalizadas",
  "sandboxGroupPages.brokeredCredentials": "Credenciales intermediadas",
  "sandboxGroupPages.deleteRow": "{label}: {n}",
  "sandboxGroupPages.deleteCountActiveSuspended":
    "{active} activos, {suspended} suspendidos",
  "sandboxGroupPages.deleteCountActive": "{active} activos",
  "sandboxGroupPages.deleteCountAvailable": "{n} disponibles",
  "sandboxGroupPages.deleteCountImages": "{n} imagen(es)",
  "sandboxGroupPages.deleteCountCredentials": "{n} credencial(es)",
  "sandboxGroupPages.deleteGroup": "Eliminar grupo de sandbox",
  "sandboxGroupPages.deleteGroupHelp":
    "Elimina este grupo, con sus sandboxes, snapshots, imágenes y credenciales.",
  "sandboxGroupPages.deleteGroupDefault":
    "El grupo predeterminado del espacio de trabajo no se puede eliminar. Primero establece otro grupo como predeterminado.",
  "sandboxGroupPages.deleteGroupTitle": "¿Eliminar el grupo de sandbox?",
  "sandboxGroupPages.deleteGroupDescription":
    "Este grupo de sandbox, {name}, se eliminará de forma permanente, junto con su historial de ejecuciones, sus logs y su configuración:",
  "sandboxGroupPages.deleteGroupStops":
    "Todo lo que use este grupo mediante el SDK, la CLI o la API dejará de funcionar.",
  "sandboxGroupPages.groupDeleted": "Grupo de sandbox {name} eliminado",
  "sandboxGroupPages.deleteGroupError":
    "No se pudo eliminar el grupo de sandbox. ¿Intentar de nuevo?",
  "sandboxGroupPages.linkLoadError":
    "No se pudo abrir el enlace. Inténtalo de nuevo en un momento.",
  "sandboxGroupPages.backToGroups": "Ir a los grupos de sandbox",
  "sandboxGroupPages.imageActions": "Acciones de la imagen",
  "sandboxGroupPages.versionActions": "Acciones de la versión",
  "sandboxGroupPages.createFromLatestVersion":
    "Crear sandbox desde la versión más reciente",
  "sandboxGroupPages.createFromThisVersion": "Crear sandbox desde esta versión",
  "sandboxGroupPages.createFromVersionTitle":
    "Crear sandboxes desde esta versión",
  "sandboxGroupPages.createFromImageTitle": "Crear sandboxes desde esta imagen",
  "sandboxGroupPages.starterCreateFromVersion":
    "Crea un sandbox desde esta versión",
  "sandboxGroupPages.starterCreateFromImage":
    "Crea un sandbox desde esta imagen",
  "sandboxGroupPages.starterSetUpCode": "Configura tu código",
  "sandboxGroupPages.starterFromVersionCode":
    "Aquí tienes código inicial para iniciar un sandbox desde esta versión.",
  "sandboxGroupPages.starterFromImageCode":
    "Aquí tienes código inicial para iniciar un sandbox desde esta imagen.",
  "sandboxGroupPages.backToImage": "Volver a {name}",
  "sandboxGroupPages.copyDigest": "Copiar digest",
  "sandboxGroupPages.detailStarted": "Iniciado",
  "sandboxGroupPages.detailFinished": "Terminado",
  "sandboxGroupPages.imageVersionInternalError":
    "Un error interno detuvo esta importación.",
  "sandboxGroupPages.imageVersionFailed": "Esta importación falló.",
};

export default es;

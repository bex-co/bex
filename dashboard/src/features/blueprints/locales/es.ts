const esBlueprints: Record<string, string> = {
  "blueprints.resourceType": "Blueprint",
  "blueprints.pageTitle": "Blueprints",
  "blueprints.cardTitle": "Blueprints",
  "blueprints.colName": "Nombre",
  "blueprints.colRepo": "Repositorio",
  "blueprints.colBranch": "Rama",
  "blueprints.colStatus": "Estado",
  "blueprints.colUpdated": "Última actualización",
  "blueprints.createButton": "Nueva instancia de Blueprint",
  "blueprints.createTitle": "Nueva instancia de Blueprint",
  "blueprints.createDescription":
    "Conecta un repositorio que contenga un Blueprint render.yaml para crear y sincronizar un conjunto completo de servicios.",
  "blueprints.createSourceTitle": "Conectar un repositorio",
  "blueprints.createBranchLabel": "Rama",
  "blueprints.createBranchPlaceholder": "main",
  "blueprints.createBranchHint":
    "La rama del repositorio que contiene el archivo render.yaml.",
  "blueprints.createPathLabel": "Ruta del Blueprint",
  "blueprints.createNamePlaceholder": "my-stack",
  "blueprints.createPathPlaceholder": "render.yaml",
  "blueprints.createPathHint":
    "La ruta del archivo Blueprint en tu repositorio; sirve cualquier archivo .yaml/.yml (p. ej. infra/bex/stack.yaml). Por defecto es render.yaml en la raíz de tu repositorio.",
  "blueprints.createNameLabel": "Nombre del Blueprint",
  "blueprints.createNameTaken":
    "Ya existe un Blueprint llamado {name} en este espacio de trabajo. Elige otro nombre.",
  "blueprints.createAction": "Desplegar Blueprint",
  "blueprints.createCancel": "Cancelar",
  "blueprints.createSuccess": "Blueprint creado",
  "blueprints.createError": "Falló la creación del Blueprint",
  "blueprints.previewTitle": "Revisar la configuración del Blueprint",
  "blueprints.previewSelectSource":
    "Selecciona un repositorio y una rama para revisar su archivo Blueprint antes de desplegar.",
  "blueprints.previewLoading": "Obteniendo {path} de tu repositorio…",
  "blueprints.previewNotFoundTitle": "Archivo Blueprint no encontrado",
  "blueprints.previewNotFoundBody":
    "No se encontró el archivo Blueprint {path} en la rama {branch}.",
  "blueprints.previewFileNotFoundTitle": "Archivo Blueprint no encontrado",
  "blueprints.previewFileNotFoundBody":
    "{path} no existe en la rama {branch}. Comprueba la ruta o haz commit del archivo en esa rama.",
  "blueprints.previewFileTooLargeTitle": "Archivo Blueprint demasiado grande",
  "blueprints.previewFileTooLargeBody":
    "{path} supera el límite de 1 MiB para Blueprints. Reduce su tamaño por debajo del límite e inténtalo de nuevo.",
  "blueprints.previewBranchNotFoundTitle": "Rama no encontrada",
  "blueprints.previewBranchNotFoundBody":
    "La rama {branch} no existe en este repositorio.",
  "blueprints.previewRepoNotFoundTitle": "Repositorio no encontrado",
  "blueprints.previewRepoNotFoundBody":
    "Este repositorio no existe, o la GitHub App de bex no puede acceder a él. Comprueba el repositorio y el acceso de la app a los repositorios.",
  "blueprints.previewAccessDeniedTitle": "Acceso denegado",
  "blueprints.previewAccessDeniedBody":
    "La GitHub App de bex no está autorizada para leer este repositorio. Vuelve a comprobar la instalación y los repositorios a los que tiene acceso.",
  "blueprints.previewPublicRepoNotFoundBody":
    "Este repositorio no existe en {host}, o no es público. bex lee un Blueprint allí desde un repositorio público.",
  "blueprints.previewPublicAccessDeniedBody":
    "{host} no permitió que bex leyera este repositorio. bex lee un Blueprint allí desde un repositorio público.",
  "blueprints.previewHostUnsupportedTitle": "Host de Git no compatible",
  "blueprints.previewHostUnsupportedBody":
    "Como Render, bex lee un Blueprint desde un repositorio público en github.com, gitlab.com o bitbucket.org. {host} no es uno de ellos.",
  "blueprints.previewRateLimitedTitle":
    "{host} está limitando las solicitudes de bex",
  "blueprints.previewRateLimitedBody":
    "Hay demasiadas solicitudes a {host} en este momento. Inténtalo de nuevo en unos minutos.",
  "blueprints.previewAmbiguousTitle": "Dos archivos Blueprint",
  "blueprints.previewAmbiguousBody":
    "Este repositorio tiene render.yaml y bex.yml en la rama {branch}. Elimina uno o indica el archivo explícitamente arriba.",
  "blueprints.previewUnavailableTitle": "No se pudo conectar con {host}",
  "blueprints.previewUnavailableBody":
    "bex no pudo leer el archivo Blueprint desde {host}. Inténtalo de nuevo en unos minutos.",
  "blueprints.previewInvalidPathExtension":
    "La ruta del Blueprint debe ser un archivo .yaml o .yml.",
  "blueprints.previewInvalidPathShape":
    "La ruta del Blueprint debe ser una ruta limpia relativa al repositorio (sin barra inicial, sin ..).",
  "blueprints.previewRetry": "Reintentar",
  "blueprints.takeoverResourceTitle": "¿Hacerte cargo de “{name}”?",
  "blueprints.takeoverResourceBody":
    "{kind} “{name}” está gestionado por el Blueprint {owner}. Si continúas, se transfiere a este Blueprint. Escribe el comando de abajo para continuar.",
  "blueprints.takeoverResourceBodyOtherOwner":
    "{kind} “{name}” está gestionado por otro Blueprint. Si continúas, se transfiere a este Blueprint. Escribe el comando de abajo para continuar.",
  "blueprints.previewConflictBody":
    "Otro Blueprint ya gestiona algunos de estos recursos. Al desplegar se transfieren a este Blueprint; en el siguiente paso confirmarás exactamente qué se toma.",
  "blueprints.previewConflict":
    "Ya está gestionado: al desplegar se tomará el control",
  "blueprints.previewMatchTitle": "Coincide con recursos existentes",
  "blueprints.previewMatchBody":
    "Este Blueprint coincide con recursos que ya existen en tu espacio de trabajo. Los recursos nuevos se crearán con el sufijo “-{suffix}” añadido a cada nombre. Los recursos existentes no se modifican.",
  "blueprints.previewMatchListLabel": "Ya están en tu espacio de trabajo:",
  "blueprints.previewInvalid": "El archivo Blueprint tiene errores",
  "blueprints.fileWarnings": "El archivo Blueprint tiene advertencias",
  "blueprints.previewValid_one":
    "El archivo Blueprint se analizó correctamente: cambiará {count} recurso.",
  "blueprints.previewValid_many":
    "El archivo Blueprint se analizó correctamente: cambiarán {count} de recursos.",
  "blueprints.previewValid_other":
    "El archivo Blueprint se analizó correctamente: cambiarán {count} recursos.",
  "blueprints.previewValidEnvironments_one":
    "El archivo Blueprint se analizó correctamente: cambiará {count} entorno.",
  "blueprints.previewValidEnvironments_many":
    "El archivo Blueprint se analizó correctamente: cambiarán {count} de entornos.",
  "blueprints.previewValidEnvironments_other":
    "El archivo Blueprint se analizó correctamente: cambiarán {count} entornos.",
  "blueprints.previewValidWithEnvironments_one":
    "El archivo Blueprint se analizó correctamente: cambiarán {count} recurso y {environments}.",
  "blueprints.previewValidWithEnvironments_many":
    "El archivo Blueprint se analizó correctamente: cambiarán {count} de recursos y {environments}.",
  "blueprints.previewValidWithEnvironments_other":
    "El archivo Blueprint se analizó correctamente: cambiarán {count} recursos y {environments}.",
  "blueprints.previewEnvironmentCount_one": "{count} entorno",
  "blueprints.previewEnvironmentCount_many": "{count} de entornos",
  "blueprints.previewEnvironmentCount_other": "{count} entornos",
  "blueprints.errorAtLineColumn": "línea {line}, columna {column}",
  "blueprints.errorAtLine": "línea {line}",
  "blueprints.previewNoChanges":
    "El archivo Blueprint se analizó correctamente: sin cambios. Todos los recursos ya coinciden con este archivo.",
  "blueprints.previewOpCreate": "Crear",
  "blueprints.previewOpUpdate": "Actualizar",
  "blueprints.previewOpAssociate": "Asociar",
  "blueprints.previewOpNoop": "Sin cambios",
  "blueprints.previewOpError": "No se puede aplicar",
  "blueprints.previewChangedFields": "Cambios: {fields}",
  "blueprints.previewRenameDisk":
    "Renombrar el disco de {resource} de {from} a {to}",
  "blueprints.previewKindService": "Servicio",
  "blueprints.previewKindPostgres": "Postgres",
  "blueprints.previewKindKeyValue": "Key Value",
  "blueprints.previewKindEnvGroup": "Grupo de entorno",
  "blueprints.previewKindBuildSource": "Origen de build",
  "blueprints.previewKindEnvironment": "Entorno",
  "blueprints.previewServices": "Servicios",
  "blueprints.previewDatabases": "Bases de datos",
  "blueprints.previewKeyValue": "Key Value",
  "blueprints.previewEnvGroups": "Grupos de entorno",
  "blueprints.previewManualSyncNote":
    "bex no recibe los pushes de este repositorio, así que los cambios posteriores en tu archivo Blueprint no se sincronizarán automáticamente. Sincroniza el Blueprint después de cada cambio o conecta el repositorio mediante la GitHub App.",
  "blueprints.regionsDataCenter_one":
    "Lo que este archivo declara con {regions} se ejecuta en el centro de datos de bex en {dataCenter}.",
  "blueprints.regionsDataCenter_many":
    "Lo que este archivo declara con {regions} se ejecuta en el centro de datos de bex en {dataCenter}.",
  "blueprints.regionsDataCenter_other":
    "Lo que este archivo declara con {regions} se ejecuta en el centro de datos de bex en {dataCenter}.",
  "blueprints.previewAutoSyncNote":
    "Todas las actualizaciones futuras de tu archivo Blueprint en esta rama se sincronizarán automáticamente. Puedes pausar la sincronización automática después de la creación.",
  "blueprints.previewError": "No se pudo cargar la vista previa del Blueprint.",
  "blueprints.promptTitle": "Valores secretos",
  "blueprints.promptServiceGroup": "Valores secretos de {service}",
  "blueprints.promptHint":
    "Este Blueprint declara variables de entorno con sync: false: sus valores solo viven en bex, nunca en el repositorio. Establécelos ahora; se asignan una sola vez y las sincronizaciones posteriores nunca los sobrescriben.",
  "blueprints.promptEmptyWarning":
    "Los valores en blanco se despliegan como no establecidos: es posible que el servicio falle hasta que los establezcas en su pestaña Entorno.",
  "blueprints.promptGenerate": "Generar",
  "blueprints.promptGenerateFor": "Generar valor para {key}",
  "blueprints.promptShowValue": "Mostrar {key}",
  "blueprints.promptHideValue": "Ocultar {key}",
  "blueprints.pricingTitle": "Precio estimado",
  "blueprints.pricingSubtitle":
    "Los costos de cómputo se prorratean por segundo. La facturación se realiza al comienzo del mes.",
  "blueprints.pricingLineAmount": "({tier}) ${amount} / mes",
  "blueprints.pricingLineBreakdown":
    "Instancia ${instance} + disco ({gb} GB) ${storage}",
  "blueprints.pricingVariable": "Variable",
  "blueprints.pricingReasonAutoscaling": "Escalado automático",
  "blueprints.pricingReasonMultiInstance": "Varias instancias",
  "blueprints.pricingReasonCron": "Cron Job",
  "blueprints.pricingTotalLabel": "Total",
  "blueprints.pricingTotalAmount": "${amount}{marker} al mes",
  "blueprints.pricingExclusions": "* Sin incluir {items}.",
  "blueprints.pricingExcludeAutoscaling": "escalado automático",
  "blueprints.pricingExcludeMultiInstance": "instancias fijas adicionales",
  "blueprints.pricingExcludeCron": "Cron Jobs",
  "blueprints.pricingEstimateNote":
    "Solo es una estimación: el almacenamiento se calcula según el tamaño aprovisionado; tu factura mide el uso real.",
  "blueprints.generateButton": "Generar Blueprint",
  "blueprints.generatePageTitle":
    "Crear un nuevo Blueprint a partir de tus servicios",
  "blueprints.generatePageTitleEnvironment":
    "Crear un nuevo Blueprint a partir de {project} / {environment}",
  "blueprints.generateBreadcrumb": "Crear Blueprint",
  "blueprints.generateStepDownload": "Descargar el render.yaml generado",
  "blueprints.generateIncludes_one": "Incluye {count} servicio:",
  "blueprints.generateIncludes_many": "Incluye {count} de servicios:",
  "blueprints.generateIncludes_other": "Incluye {count} servicios:",
  "blueprints.generating": "Generando render.yaml...",
  "blueprints.generateCopiedLabel": "¡Copiado!",
  "blueprints.generateStepCommit": "Añadir render.yaml a Git",
  "blueprints.generateStepCommitBody":
    "Haz commit de render.yaml en el directorio raíz de tu repositorio y haz push a tu proveedor de Git.",
  "blueprints.generateStepConnect": "Conectar tu nuevo Blueprint",
  "blueprints.generateStepConnectBody":
    "Crea una nueva instancia de Blueprint y conecta tu repositorio.",
  "blueprints.generateSeeDocs": "Consulta la documentación.",
  "blueprints.generateConnect": "Conectar un nuevo Blueprint",
  "blueprints.generateHelpfulResources": "Recursos útiles",
  "blueprints.generateLearnBlueprints": "Más información sobre los Blueprints",
  "blueprints.snippetCopyFailed": "Error al copiar",
  "blueprints.snippetExpand": "Expandir fragmento de código",
  "blueprints.snippetExpandedTitle": "Fragmento de código",
  "blueprints.generateCopy": "Copiar",
  "blueprints.generateCopyFailed":
    "No se pudo copiar render.yaml. Permite el acceso al portapapeles e inténtalo de nuevo, o descárgalo.",
  "blueprints.generateDownload": "Descargar render.yaml",
  "blueprints.generateError": "No se pudo generar el Blueprint",
  "blueprints.emptyTitle": "Aún no has creado ninguna instancia de Blueprint.",
  "blueprints.emptyBody":
    "Los Blueprints se registran automáticamente cada vez que despliegas un render.yaml respaldado por un repositorio. Una vez desplegado, tu conjunto de servicios aparece aquí y puedes sincronizarlo o validarlo.",
  "blueprints.errorTitle": "No pudimos cargar tus Blueprints",
  "blueprints.statusActive": "Activo",
  "blueprints.statusInSync": "Sincronizado",
  "blueprints.statusSyncing": "Sincronizando",
  "blueprints.statusError": "Error",
  "blueprints.statusPaused": "En pausa",
  "blueprints.statusUnknown": "{status}",
  "blueprints.resourceSuffixLabel": "Sufijo del nombre de los recursos",
  "blueprints.metaRepo": "Repositorio",
  "blueprints.metaCreated": "Creado",
  "blueprints.metaUpdated": "Última sincronización",
  "blueprints.detailsTitle": "Detalles",
  "blueprints.settingsNameHint": "Un nombre único para tu Blueprint.",
  "blueprints.settingsRequired": "Obligatorio",
  "blueprints.settingsNameTaken": "El nombre ya está en uso",
  "blueprints.settingsAutoSync": "Sincronización automática",
  "blueprints.settingsAutoSyncHint":
    '¿Sincronizar automáticamente los cambios de tu archivo Blueprint? Selecciona "No" para gestionar las sincronizaciones manualmente.',
  "blueprints.settingsYes": "Sí",
  "blueprints.settingsNo": "No",
  "blueprints.settingsBranch": "Rama",
  "blueprints.settingsBranchHint": "La rama de Git que se compila y despliega.",
  "blueprints.settingsBranchNotFound":
    "No se encontró la rama en este repositorio. Elige otra rama.",
  "blueprints.settingsPath": "Ruta del Blueprint",
  "blueprints.settingsPathHint":
    "La ruta del archivo Blueprint en tu repositorio (p. ej., infra/render.yaml). Por defecto es render.yaml en la raíz de tu repositorio.",
  "blueprints.settingsFileNotFound":
    'No se encontró el archivo Blueprint "{path}" en la rama "{branch}". Comprueba que el archivo existe en esta rama.',
  "blueprints.settingsUpdateFailed":
    "No se pudo actualizar el Blueprint. Inténtalo de nuevo.",
  "blueprints.disconnectNoSync":
    "Los recursos dejarán de sincronizarse automáticamente desde tu archivo Blueprint.",
  "blueprints.disconnectKeeps":
    "Esto no eliminará el archivo. Esto no eliminará los recursos gestionados. Siempre puedes volver a conectar tu archivo más adelante desde la página de Blueprints.",
  "blueprints.managedWarningTitle":
    "Este recurso está administrado por un Blueprint",
  "blueprints.managedWarningBody":
    "Para evitar que este recurso se vuelva a crear después de eliminarlo, quítalo primero del Blueprint {blueprint} o desconecta el Blueprint por completo.",
  "blueprints.managedWarningProjectTitle":
    "Algunos de estos recursos están administrados por un Blueprint",
  "blueprints.managedWarningProjectBody":
    "Para evitar que estos recursos se vuelvan a crear después de eliminarlos, quítalos primero del Blueprint {blueprint} o desconecta el Blueprint por completo.",
  "blueprints.disconnectConfirm":
    "¿Seguro que quieres desconectar tu especificación de Blueprint {name}?",
  "blueprints.resourcesEmpty":
    "No hay recursos administrados por este Blueprint",
  "blueprints.resourcesRepoInaccessibleHeading":
    "bex no puede acceder al siguiente repositorio:",
  "blueprints.resourcesRepoInaccessibleBody":
    "Asegúrate de que el repositorio existe o, si es un repositorio privado, conecta tu proveedor de Git a bex.",
  "blueprints.resourcesFileProblems_one":
    "Hubo un problema al sincronizar con tu archivo de Blueprint:",
  "blueprints.resourcesFileProblems_many":
    "Hubo algunos problemas al sincronizar con tu archivo de Blueprint:",
  "blueprints.resourcesFileProblems_other":
    "Hubo algunos problemas al sincronizar con tu archivo de Blueprint:",
  "blueprints.colBuildSourceName": "Nombre de la fuente de compilación",
  "blueprints.colBuildSourceLatestBuild": "Última compilación",
  "blueprints.buildSourceUnlinked": "Sin vincular",
  "blueprints.buildSourcesUngrouped": "Sin agrupar",
  "blueprints.syncHistoryEmpty": "Aún no hay sincronizaciones.",
  "blueprints.detachPreviewTitle": "Los recursos dejarán de estar gestionados",
  "blueprints.detachEstimateNote":
    "Sus costos no están incluidos en la estimación de abajo.",
  "blueprints.detachWarning":
    "Estos recursos siguen en ejecución y pueden seguir generando cargos. Este Blueprint dejará de gestionarlos.",
  "blueprints.manifestTitle": "Manifiesto render.yaml",
  "blueprints.plannedActions": "Cambios planificados",
  "blueprints.plannedManualEnvVars":
    "Estos valores no están en el archivo Blueprint (sync: false). Introdúcelos para aprobar.",
  "blueprints.plannedManualEnvVarLabel": "{service}: {key}",
  "blueprints.plannedApprove": "Aprobar",
  "blueprints.plannedChanged":
    "Alguien volvió a planificar este Blueprint. Revisa el plan más reciente y luego apruébalo.",
  "blueprints.plannedReplanFailed":
    "No se pudo planificar una nueva sincronización",
  "blueprints.syncButton": "Sincronización manual",
  "blueprints.editField": "Editar {field}",
  "blueprints.pathInvalid":
    "Debe ser una ruta .yaml o .yml limpia relativa al repositorio (sin barra inicial, sin '..').",
  "blueprints.updateSuccess": "Blueprint actualizado",
  "blueprints.disconnectButton": "Desconectar Blueprint",
  "blueprints.disconnectTitle": "Desconectar Blueprint",
  "blueprints.disconnectAction": "Desconectar Blueprint",
  "blueprints.disconnectCancel": "Cancelar",
  "blueprints.disconnectSuccess": "Blueprint desconectado",
  "blueprints.disconnectError": "La desconexión falló",
  "blueprints.disconnectBusy":
    "Hay una sincronización aplicándose: vuelve a intentar desconectar cuando termine",
  "blueprints.validateTitle": "Validar",
  "blueprints.validateRun": "Ejecutar validación",
  "blueprints.validateValid":
    "El manifiesto es válido: no se encontraron errores.",
  "blueprints.validateInvalid": "El manifiesto tiene errores:",
  "blueprints.validateNoResult": "Aún no hay resultados.",
  "blueprints.stateCreated": "Pendiente de aprobación",
  "blueprints.stateRunning": "En ejecución",
  "blueprints.stateSuccess": "Correcto",
  "blueprints.createNameDescription":
    "Un nombre único para esta instancia de Blueprint.",
  "blueprints.createBlockedSource": "Elige un repositorio para continuar.",
  "blueprints.createBlockedBranch": "Introduce una rama para continuar.",
  "blueprints.createBlockedReviewing": "Revisando el archivo del Blueprint…",
  "blueprints.createBlockedReview":
    "Resuelve los problemas que encontró la revisión para continuar.",
  "blueprints.navResources": "Recursos",
  "blueprints.navSyncs": "Sincronizaciones",
  "blueprints.navSettings": "Configuración",
  "blueprints.resourcesViewSyncs": "Ir a Sincronizaciones",
  "blueprints.syncViewDetails": "Ver detalles",
  "blueprints.syncsLoadMore": "Cargar más",
  "blueprints.syncsLoadMoreError":
    "No se pudieron cargar las sincronizaciones anteriores.",
  "blueprints.syncPageTitle": "Sincronización: {sha}",
  "blueprints.syncPageTitleNoCommit": "Sincronización",
  "blueprints.syncDocumentTitle": "Sincronización",
  "blueprints.syncUpToDate": "Los recursos ya están actualizados",
  "blueprints.syncNotFullySynced":
    "No pudimos sincronizar completamente estos recursos.",
  "blueprints.syncNotFullySyncedBody":
    "Si sigues viendo este error, {support}.",
  "blueprints.syncActionsNotRecorded":
    "Esta sincronización se registró antes de que las sincronizaciones guardaran sus acciones, así que no se pueden mostrar.",
  "blueprints.syncActionCreate": "Crear {kind} {name}",
  "blueprints.syncActionUpdate": "Actualizar {kind} {name}",
  "blueprints.syncActionDetach": "Dejar de administrar {kind} {name}",
  "blueprints.syncActionAssociate": "Asociar {kind} {name} con este Blueprint",
  "blueprints.syncActionError": "No se puede aplicar {kind} {name}",
  "blueprints.syncActionDetachNote":
    "Sigue en ejecución y puede generar cargos.",
  "blueprints.syncActionNotApplied": "No aplicado",
  "blueprints.syncActionStateUnknown": "Estado desconocido",
  "blueprints.syncApproveFailed":
    "No se pudo aprobar esta sincronización. Inténtalo de nuevo.",
  "blueprints.syncNotFound":
    "Esta sincronización no existe. Una sincronización planificada se elimina cuando un plan más reciente la reemplaza o si no se aprueba en 24 horas.",
  "blueprints.syncErrorBannerTitle": "Error de sincronización",
  "blueprints.syncErrorBannerDismiss": "Descartar",
  "blueprints.syncErrorsIntro_one":
    "Hubo un problema al sincronizar con tu Blueprint:",
  "blueprints.syncErrorsIntro_many":
    "Hubo algunos problemas al sincronizar con tu Blueprint:",
  "blueprints.syncErrorsIntro_other":
    "Hubo algunos problemas al sincronizar con tu Blueprint:",

  // --- Sync action sentences, inline file errors & scroll (w3/m719) ---
  "blueprints.syncTypeWebService": "servicio web",
  "blueprints.syncTypePrivateService": "servicio privado",
  "blueprints.syncTypeBackgroundWorker": "worker en segundo plano",
  "blueprints.syncTypeCronJob": "tarea cron",
  "blueprints.syncTypeStaticSite": "sitio estático",
  "blueprints.syncTypeService": "servicio",
  "blueprints.syncTypePostgres": "base de datos",
  "blueprints.syncTypeBuildSource": "origen de compilación",
  "blueprints.syncTypeEnvGroup": "grupo de entorno",
  "blueprints.syncTypeEnvironment": "entorno",
  "blueprints.syncActionCreateWithBuildSource":
    "Crear {resource} usando el origen de compilación {buildSource}",
  "blueprints.syncActionUpdateFieldTo":
    "Actualizar {field} de {resource} a {value}",
  "blueprints.syncActionUpdateField": "Actualizar {field} de {resource}",
  "blueprints.syncActionRemoveReplica":
    "Eliminar la réplica de lectura {replica} de {database}",
  "blueprints.syncActionAddReplica":
    "Añadir la réplica de lectura {replica} a {database}",
  "blueprints.syncActionUpdateDiskSize":
    "Actualizar el tamaño del disco de {resource} de {from} GB a {to} GB",
  "blueprints.syncActionEnableSetting": "Habilitar {setting} en {resource}",
  "blueprints.syncActionDisableSetting": "Deshabilitar {setting} en {resource}",
  "blueprints.syncActionDefaultMaintenancePage":
    "Usar la página de mantenimiento predeterminada para {resource}",
  "blueprints.syncActionUpdateMaintenanceUri":
    "Actualizar la URI del modo de mantenimiento en {resource} a {value}",
  "blueprints.syncActionAddDisk":
    "Agregar disco a {resource} montado en {value}",
  "blueprints.syncActionUpdateDisk":
    "Actualizar el disco en {resource} para montarlo en {value}",
  "blueprints.syncActionAddAutoscaling":
    "Agregar autoescalado a {resource} · {value}",
  "blueprints.syncActionUpdateAutoscaling":
    "Actualizar autoescalado para {resource} · {value}",
  "blueprints.syncActionRemoveAutoscaling":
    "Eliminar autoescalado de {resource}",
  "blueprints.syncActionAddBuildFilter":
    "Agregar filtro de compilación a {resource}",
  "blueprints.syncActionUpdateBuildFilter":
    "Actualizar filtro de compilación para {resource}",
  "blueprints.syncActionRemoveBuildFilter":
    "Eliminar filtro de compilación de {resource}",
  "blueprints.syncActionUpdateBuildSource":
    "Actualizar el origen de compilación de {resource} a {buildSource}",
  "blueprints.syncActionRemoveBuildSource":
    "Eliminar origen de compilación {buildSource} de {resource}",
  "blueprints.syncActionUpdateImageFromTo":
    "Actualizar imagen para {resource} de {from} a {to}",
  "blueprints.syncActionUpdateImageTo":
    "Actualizar imagen para {resource} a {to}",
  "blueprints.syncActionRemoveImage": "Eliminar imagen de {resource}",
  "blueprints.syncActionUpdateBuildFromTo":
    "Actualizar compilación para {resource} de {from} a {to}",
  "blueprints.syncActionUpdateCommitFromTo":
    "Actualizar commit para {resource} de {from} al último de {branch}",
  "blueprints.syncActionAddEnvGroup":
    "Añadir el grupo de entorno {group} a {resource}",
  "blueprints.syncActionCreateEnvVar":
    "Crear la variable de entorno con la clave {key} para {resource}",
  "blueprints.syncActionUpdateEnvVar":
    "Actualizar la variable de entorno con la clave {key} para {resource}",
  "blueprints.syncActionReleaseEnvVar":
    "Dejar de gestionar {key} y conservarla en {resource}",
  "blueprints.syncActionPossibleEnvChanges":
    "Las variables de entorno de {resource} podrían cambiar",
  "blueprints.syncActionUpdateEnvVars":
    "Actualizar variables de entorno para {resource}",
  "blueprints.syncActionAddEnvironment": "Agregar {resource} al entorno {to}",
  "blueprints.syncActionUpdateEnvironment":
    "Actualizar el entorno de {resource} de {from} a {to}",
  "blueprints.syncActionRemoveEnvironment":
    "Eliminar {resource} del entorno {from}",
  "blueprints.syncActionUpdateState": "Actualizar {resource} a {value}",
  "blueprints.syncActionRename": "Renombrar {resource} de {from} a {to}",
  "blueprints.syncSecondsValue": "{seconds} segundos",
  "blueprints.syncEmptyValue": "<vacío>",
  "blueprints.syncSettingHighAvailability": "alta disponibilidad",
  "blueprints.syncSettingStorageAutoscaling": "autoescalado de almacenamiento",
  "blueprints.syncSettingConnectionPooling": "agrupación de conexiones",
  "blueprints.syncSettingSubdomain": "subdominio predeterminado",
  "blueprints.syncSettingMaintenanceMode": "modo de mantenimiento",
  "blueprints.syncFieldPlan": "plan",
  "blueprints.syncFieldRuntime": "entorno de ejecución",
  "blueprints.syncFieldRepo": "repositorio",
  "blueprints.syncFieldBranch": "rama",
  "blueprints.syncFieldBuilder": "compilador",
  "blueprints.syncFieldRootDir": "directorio raíz",
  "blueprints.syncFieldBuildCommand": "comando de compilación",
  "blueprints.syncFieldStartCommand": "comando de inicio",
  "blueprints.syncFieldPreDeployCommand": "comando previo al despliegue",
  "blueprints.syncFieldDockerCommand": "comando Docker",
  "blueprints.syncFieldDockerfilePath": "ruta del Dockerfile",
  "blueprints.syncFieldDockerContext": "directorio base",
  "blueprints.syncFieldRegistryCredential": "credencial de registro",
  "blueprints.syncFieldSchedule": "programación",
  "blueprints.syncFieldHealthCheckPath": "ruta de comprobación de estado",
  "blueprints.syncFieldStaticPublishPath": "ruta de publicación estática",
  "blueprints.syncFieldNumInstances": "número de instancias",
  "blueprints.syncFieldMaxShutdownDelay": "retraso máximo de apagado",
  "blueprints.syncFieldAutoDeploy": "configuración de despliegue automático",
  "blueprints.syncFieldAutoDeployTrigger":
    "configuración de disparador de despliegue automático",
  "blueprints.syncFieldInitialDeployHook": "hook de despliegue inicial",
  "blueprints.syncFieldPostgresVersion": "versión de Postgres",
  "blueprints.syncFieldMaxmemoryPolicy": "política de memoria máxima",
  "blueprints.syncFieldPersistenceMode": "modo de persistencia",
  "blueprints.syncFieldDiskSize": "tamaño del disco",
  "blueprints.syncFieldDisk": "disco",
  "blueprints.syncFieldAutoscaling": "autoescalado",
  "blueprints.syncFieldRoutes": "rutas",
  "blueprints.syncFieldHeaders": "encabezados",
  "blueprints.syncFieldIpAllowList": "lista de IP permitidas",
  "blueprints.syncFieldDomains": "dominios",
  "blueprints.syncFieldReadReplicas": "réplicas de lectura",
  "blueprints.syncFieldServiceType": "tipo de servicio",
  "blueprints.syncFieldImage": "imagen",
  "blueprints.syncFieldBuildSource": "origen de compilación",
  "blueprints.syncFieldEnvironment": "entorno",
  "blueprints.syncFieldNetworkIsolation": "aislamiento de red",
  "blueprints.errorFileLineSrError": "Error:",
  "blueprints.errorFileRegionLabel": "Archivo Blueprint con errores resaltados",
  "blueprints.syncsLoadingMore": "Cargando sincronizaciones anteriores…",
};

export default esBlueprints;

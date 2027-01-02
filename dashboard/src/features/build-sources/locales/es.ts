const esBuildSources: Record<string, string> = {
  "buildSources.pageTitle": "Fuentes de compilación",
  "buildSources.pageDescription":
    "Compila una vez desde un repositorio Git o una imagen Docker y despliega el artefacto en varios servicios.",
  "buildSources.resourceType": "Fuente de compilación",
  "buildSources.newButton": "Nueva fuente de compilación",
  "buildSources.backToList": "Volver a fuentes de compilación",
  "buildSources.viewAll": "Ver todas",
  "buildSources.viewBuildSources": "Ver fuentes de compilación",
  "buildSources.emptyTitle": "Aún no hay fuentes de compilación",
  "buildSources.emptyDescription":
    "Crea una fuente de compilación para compartir una compilación Git o imagen Docker entre Web Services, Private Services, Background Workers y Cron Jobs.",
  "buildSources.refreshError":
    "No se pudieron actualizar las fuentes de compilación. Mostrando resultados en caché.",
  "buildSources.searchPlaceholder":
    "Buscar por nombre, repositorio, imagen o proyecto…",
  "buildSources.searchLabel": "Buscar fuentes de compilación",
  "buildSources.resetFilters": "Restablecer filtros",
  "buildSources.filterKindLabel": "Filtrar por tipo de fuente",
  "buildSources.filterAll": "Todas",
  "buildSources.kindGit": "Git",
  "buildSources.kindImage": "Imagen Docker",
  "buildSources.noMatchesTitle": "No hay fuentes de compilación coincidentes",
  "buildSources.noMatchesDescription":
    "Prueba a ajustar tu búsqueda o borrar el filtro de tipo.",
  "buildSources.colName": "Nombre",
  "buildSources.colSource": "Fuente",
  "buildSources.colLinkedServices": "Servicios vinculados",
  "buildSources.colProject": "Proyecto",
  "buildSources.colUpdated": "Actualizado",
  "buildSources.copyId": "Copiar ID de la fuente de compilación",
  "buildSources.copied": "Copiado",
  "buildSources.copyError": "No se pudo copiar",
  "buildSources.linkedServicesCount_one": "{count} servicio",
  "buildSources.linkedServicesCount_many": "{count} de servicios",
  "buildSources.linkedServicesCount_other": "{count} servicios",
  "buildSources.workspaceScope": "Espacio de trabajo",
  "buildSources.createTitle": "Nueva fuente de compilación",
  "buildSources.createDescription":
    "Configura una compilación Git o una imagen Docker compartida desde la que varios servicios puedan desplegar.",
  "buildSources.createSubmit": "Crear fuente de compilación",
  "buildSources.createSuccess": 'Fuente de compilación "{name}" creada',
  "buildSources.createError":
    "No se pudo crear la fuente de compilación. Inténtalo de nuevo.",
  "buildSources.updateSuccess": 'Fuente de compilación "{name}" actualizada',
  "buildSources.updateError":
    "No se pudo actualizar la fuente de compilación. Inténtalo de nuevo.",
  "buildSources.deleteSuccess": 'Fuente de compilación "{name}" eliminada',
  "buildSources.deleteError":
    "No se pudo eliminar la fuente de compilación. Inténtalo de nuevo.",
  "buildSources.triggerBuildError":
    "No se pudo iniciar la compilación. Inténtalo de nuevo.",
  "buildSources.createPermissionDenied":
    "Necesitas permisos de Developer o Admin en este espacio de trabajo para crear una fuente de compilación.",
  "buildSources.createBlockedSource":
    "Elige un repositorio Git o una imagen Docker para continuar.",
  "buildSources.partiallyLinkedTitle":
    "Fuente de compilación creada con vínculos parciales",
  "buildSources.partiallyLinkedDescription":
    "Se creó la fuente de compilación {id}, pero no se pudieron vincular todos los servicios seleccionados.",
  "buildSources.partiallyLinkedSucceeded": "Vinculados: {services}",
  "buildSources.partiallyLinkedFailed": "Error al vincular: {service}",
  "buildSources.fieldSource": "Fuente",
  "buildSources.fieldSourceDescription":
    "Elige un repositorio de GitHub conectado, una URL pública de Git o una imagen Docker existente.",
  "buildSources.fieldName": "Nombre",
  "buildSources.fieldNameDescription":
    "Nombre único dentro de este espacio de trabajo.",
  "buildSources.fieldNamePlaceholder": "my-shared-api",
  "buildSources.errorNameTaken":
    'Ya existe una fuente de compilación llamada "{name}" en este espacio de trabajo.',
  "buildSources.errorNameRequired": "El nombre es obligatorio",
  "buildSources.errorBuildCommandRequired":
    "El comando de build es obligatorio",
  "buildSources.fieldProject": "Proyecto",
  "buildSources.fieldProjectDescription":
    "Opcionalmente limita esta fuente de compilación a un solo proyecto.",
  "buildSources.fieldProjectNone": "Ninguno (todo el espacio de trabajo)",
  "buildSources.fieldRuntime": "Entorno de ejecución",
  "buildSources.fieldRuntimeDescription": "Elige un entorno nativo o Docker.",
  "buildSources.fieldBranch": "Rama",
  "buildSources.fieldBranchDescription":
    "Rama Git desde la que compilar. Por defecto usa la rama principal del repositorio.",
  "buildSources.fieldGitRegistryDescription":
    "Credencial opcional para descargar imágenes base privadas durante compilaciones Docker.",
  "buildSources.fieldEnvGroups": "Grupos de entorno en compilación",
  "buildSources.fieldEnvGroupsDescription":
    "Vincula grupos de entorno a nivel de espacio de trabajo en tiempo de compilación. Los grupos limitados a un entorno no son elegibles.",
  "buildSources.fieldEnvGroupsEmpty":
    "No hay grupos de entorno a nivel de espacio de trabajo.",
  "buildSources.linkServicesTitle": "Vincular servicios existentes",
  "buildSources.linkServicesDescription":
    "Vincula opcionalmente Web Services, Private Services, Background Workers o Cron Jobs existentes. Los Static Sites no admiten fuentes de compilación.",
  "buildSources.linkServicesEmpty":
    "Aún no hay servicios vinculables en este espacio de trabajo.",
  "buildSources.projectSectionTitle": "Fuentes de compilación",
  "buildSources.projectLoadError":
    "No se pudieron cargar las fuentes de compilación de este proyecto.",
  "buildSources.projectEmptyDescription":
    "Aún no hay fuentes de compilación asociadas a este proyecto.",
  "buildSources.viewBuildSource": "Abrir fuente de compilación",
  "buildSources.detailTabsLabel": "Secciones de la fuente de compilación",
  "buildSources.tabBuilds": "Compilaciones",
  "buildSources.tabServices": "Servicios",
  "buildSources.tabEnvironment": "Entorno",
  "buildSources.tabSettings": "Configuración",
  "buildSources.triggerResultSkippedTitle_one":
    "{count} servicio vinculado omitido",
  "buildSources.triggerResultSkippedTitle_many":
    "{count} de servicios vinculados omitidos",
  "buildSources.triggerResultSkippedTitle_other":
    "{count} servicios vinculados omitidos",
  "buildSources.skippedReasonSuspended": "Suspendido",
  "buildSources.buildStatusSucceeded": "Completada",
  "buildSources.buildStatusFailed": "Fallida",
  "buildSources.buildStatusCanceled": "Cancelada",
  "buildSources.buildStatusInProgress": "Compilando",
  "buildSources.buildStatusCreated": "En cola",
  "buildSources.buildStatusUnknown": "Desconocido",
  "buildSources.buildsEmptyTitle": "Todavía no hay compilaciones",
  "buildSources.buildsEmptyGitDescription":
    "Inicia una compilación manualmente o haz push a la rama rastreada para crear tu primer artefacto.",
  "buildSources.buildsEmptyImageDescription":
    "Las fuentes de imagen Docker registran revisiones de imagen cuando se despliegan los servicios vinculados.",
  "buildSources.buildsRefreshError":
    "No se pudieron actualizar las compilaciones. Se muestran resultados en caché.",
  "buildSources.buildsLoadMore": "Cargar más compilaciones",
  "buildSources.colBuildId": "ID de compilación",
  "buildSources.colStatus": "Estado",
  "buildSources.colArtifact": "Commit / Imagen",
  "buildSources.colDuration": "Duración",
  "buildSources.colDeploys": "Despliegues",
  "buildSources.colStarted": "Iniciada",
  "buildSources.buildDeploysCount_one": "{count} despliegue",
  "buildSources.buildDeploysCount_many": "{count} de despliegues",
  "buildSources.buildDeploysCount_other": "{count} despliegues",
  "buildSources.buildSkippedCount_one": "{count} omitido",
  "buildSources.buildSkippedCount_many": "{count} de omitidos",
  "buildSources.buildSkippedCount_other": "{count} omitidos",
  "buildSources.backToBuilds": "Volver a Compilaciones",
  "buildSources.copyBuildId": "Copiar ID de compilación",
  "buildSources.buildDetailSubtitle": "Compilación de {name}",
  "buildSources.buildDetailRefreshError":
    "No se pudieron actualizar los detalles de la compilación. Se muestra el último estado cargado.",
  "buildSources.factStarted": "Iniciada",
  "buildSources.factCommit": "Confirmación",
  "buildSources.copyImageReference": "Copiar referencia de imagen",
  "buildSources.factArtifact": "Artefacto",
  "buildSources.imageBuildLogsNotice":
    "Las fuentes de imagen Docker reutilizan una imagen existente y no generan registros de compilación.",
  "buildSources.servicesTabTitle": "Servicios vinculados",
  "buildSources.servicesTabDescription":
    "Los servicios vinculados a esta fuente de compilación despliegan los artefactos generados por sus compilaciones.",
  "buildSources.servicesEmptyTitle": "Sin servicios vinculados",
  "buildSources.servicesEmptyDescription":
    "Vincula Web Services, Private Services, Background Workers o Cron Jobs existentes para compartir compilaciones de esta fuente.",
  "buildSources.autoDeployOn": "Despliegue automático activado",
  "buildSources.autoDeployOff": "Despliegue automático desactivado",
  "buildSources.changeOrUnlinkSource": "Cambiar fuente",
  "buildSources.envImageUnsupportedTitle":
    "El entorno de compilación no está disponible para fuentes de imagen Docker",
  "buildSources.envImageUnsupportedBody":
    "Solo las fuentes de compilación basadas en Git ejecutan compilaciones con variables de entorno y archivos secretos.",
  "buildSources.envSaveNote":
    "Solo guardar aplica los cambios en la próxima compilación. Guardar y recompilar la inicia ahora.",
  "buildSources.envVarsDescription":
    "Disponibles durante las compilaciones de esta fuente. Los cambios surten efecto en la próxima compilación.",
  "buildSources.envVarsEmptyBody":
    "Añade una variable para usarla en las compilaciones de esta fuente.",
  "buildSources.envVarsForbiddenBody":
    "No tienes permiso para ver las variables de entorno de esta fuente de compilación.",
  "buildSources.secretFilesEmptyBody":
    "Añade un archivo para que lo lean las compilaciones de esta fuente.",
  "buildSources.secretFilesForbiddenBody":
    "No tienes permiso para ver los archivos secretos de esta fuente de compilación.",
  "buildSources.secretFileDialogDescription":
    "Las compilaciones de esta fuente pueden leer este archivo en /etc/secrets a partir de la próxima compilación.",
  "buildSources.secretFileDialogDescriptionDocker":
    "A partir de la próxima compilación, Docker encuentra este archivo en la raíz de su contexto de compilación. Inclúyelo en .dockerignore para mantenerlo fuera de tu imagen.",
  "buildSources.envGroupsPanelDescription":
    "Grupos de entorno a nivel de espacio de trabajo vinculados a la compilación. Los cambios se aplican en la siguiente compilación sin desplegar.",
  "buildSources.envGroupsNoneLinked":
    "No hay grupos de entorno vinculados a esta fuente de compilación.",
  "buildSources.settingsIdentityTitle": "Identidad y alcance",
  "buildSources.settingsIdentityDescription":
    "Identificadores inmutables y alcance de esta fuente de compilación.",
  "buildSources.settingsFieldId": "ID de fuente de compilación",
  "buildSources.settingsConfigTitle": "Configuración de compilación",
  "buildSources.settingsNoBuildNote":
    "Guardar la configuración actualiza esta fuente de compilación sin iniciar una compilación.",
  "buildSources.settingsFieldRepoUrl": "URL del repositorio",
  "buildSources.settingsInvalidRepoUrl":
    "Introduce una URL de repositorio Git válida.",
  "buildSources.settingsInvalidImageUrl":
    "Introduce una referencia de imagen Docker válida.",
  "buildSources.settingsSaveButton": "Guardar cambios",
  "buildSources.settingsSaving": "Guardando…",
  "buildSources.dangerZoneTitle": "Zona de peligro",
  "buildSources.dangerZoneDescription":
    "Elimina permanentemente esta fuente de compilación y su configuración de compilación. Esta acción no se puede deshacer.",
  "buildSources.deleteBlockedTitle_one":
    "Desvincula {count} servicio antes de eliminar",
  "buildSources.deleteBlockedTitle_many":
    "Desvincula {count} de servicios antes de eliminar",
  "buildSources.deleteBlockedTitle_other":
    "Desvincula {count} servicios antes de eliminar",
  "buildSources.deleteBlockedDescription":
    "No se puede eliminar una fuente de compilación mientras existan servicios vinculados. Cambia primero cada servicio vinculado a otra fuente:",
  "buildSources.deleteButton": "Eliminar fuente de compilación",
  "buildSources.deleteConfirmTitle": '¿Eliminar "{name}"?',
  "buildSources.deleteConfirmBody":
    "Esto elimina permanentemente la fuente de compilación y su entorno de compilación. El historial y la configuración no se pueden recuperar.",
  "buildSources.deleteConfirmPrompt": "Escribe {phrase} abajo para confirmar.",
  "buildSources.deleteConfirmButton": "Eliminar fuente de compilación",
  "buildSources.rebuildAndDeploy": "Recompilar y desplegar",
  "buildSources.rebuildDialogDescription":
    "bex compila una vez el último commit de {name} y luego lo despliega en cada servicio que selecciones.",
  "buildSources.linkedServicesLoading": "Cargando servicios vinculados",
  "buildSources.linkedColumnBuild": "Compilación",
  "buildSources.linkedThisService": "Este servicio",
  "buildSources.linkedBuildsBehind_one": "{count} por detrás",
  "buildSources.linkedBuildsBehind_many": "{count} por detrás",
  "buildSources.linkedBuildsBehind_other": "{count} por detrás",
  "buildSources.linkedSelectService": "Desplegar en {name}",
  "buildSources.deployResultStarting": "Iniciando",
  "buildSources.deployResultStarted": "Despliegue iniciado",
  "buildSources.deployResultNotStarted": "No se inició",
  "buildSources.deployResultQueued": "En cola",
  "buildSources.deployQueuedReason":
    "Este servicio tiene un despliegue en curso. La política de despliegues superpuestos de tu espacio de trabajo es Esperar, así que este despliegue empieza cuando termine ese.",
  "buildSources.deployNotStartedSuspended":
    "Este servicio está suspendido, así que no se desplegó.",
  "buildSources.deployNotStartedShutOff":
    "Los despliegues de este servicio están desactivados ahora mismo, así que no se desplegó.",
  "buildSources.deployNotStartedUnknown":
    "No se pudo iniciar un despliegue para este servicio.",
  "buildSources.deployBlockedResumeService":
    "Reanuda este servicio para desplegar una compilación en él.",
  "buildSources.deployBlockedResumeCronJob":
    "Reanuda este Cron Job para desplegar una compilación en él.",
  "buildSources.deployBlockedByPlatformService":
    "bex suspendió este servicio, así que no se puede desplegar una compilación en él.",
  "buildSources.deployBlockedByPlatformCronJob":
    "bex suspendió este Cron Job, así que no se puede desplegar una compilación en él.",
  "buildSources.deployBlockedSuspendedService":
    "Este servicio está suspendido, así que no se puede desplegar una compilación en él.",
  "buildSources.deployBlockedSuspendedCronJob":
    "Este Cron Job está suspendido, así que no se puede desplegar una compilación en él.",
  "buildSources.rebuildBuildError": "No se pudo iniciar la compilación.",
  "buildSources.rebuildNotStarted_one": "{count} despliegue no se inició.",
  "buildSources.rebuildNotStarted_many":
    "{count} de despliegues no se iniciaron.",
  "buildSources.rebuildNotStarted_other":
    "{count} despliegues no se iniciaron.",
  "buildSources.linkedServicesLoadError":
    "No se pudieron cargar los servicios vinculados a esta fuente de compilación.",
  "buildSources.linkedServicesGone":
    "Esta fuente de compilación ya no existe o no puedes verla.",
  "buildSources.rebuildSubmitNone": "Desplegar servicios",
  "buildSources.rebuildSubmit_one": "Desplegar {count} servicio",
  "buildSources.rebuildSubmit_many": "Desplegar {count} de servicios",
  "buildSources.rebuildSubmit_other": "Desplegar {count} servicios",
  "buildSources.rebuildSubmitting": "Iniciando despliegues",
  "buildSources.rebuildStarted_one": "Se inició {count} despliegue",
  "buildSources.rebuildStarted_many": "Se iniciaron {count} de despliegues",
  "buildSources.rebuildStarted_other": "Se iniciaron {count} despliegues",
  "buildSources.rebuildQueued_one":
    "{count} despliegue en cola detrás de un despliegue en curso",
  "buildSources.rebuildQueued_many":
    "{count} de despliegues en cola detrás de despliegues en curso",
  "buildSources.rebuildQueued_other":
    "{count} despliegues en cola detrás de despliegues en curso",
  "buildSources.rebuildStartedAndQueued_one":
    "{started} y {count} en cola detrás de un despliegue en curso",
  "buildSources.rebuildStartedAndQueued_many":
    "{started} y {count} en cola detrás de despliegues en curso",
  "buildSources.rebuildStartedAndQueued_other":
    "{started} y {count} en cola detrás de despliegues en curso",
  "buildSources.rebuildStartedCount_one": "{count} despliegue iniciado",
  "buildSources.rebuildStartedCount_many": "{count} de despliegues iniciados",
  "buildSources.rebuildStartedCount_other": "{count} despliegues iniciados",
  "buildSources.linkServices": "Vincular servicios",
  "buildSources.linkCapReachedTooltip":
    "Una fuente de compilación puede tener como máximo {max} servicios vinculados.",
  "buildSources.linkServicesModalTitle": "Vincular servicios",
  "buildSources.linkServicesModalDescription":
    'Selecciona servicios para vincular a "{name}".',
  "buildSources.linkServicesLoadError":
    "No se pudieron cargar los servicios del espacio de trabajo.",
  "buildSources.linkServicesSearchPlaceholder": "Buscar servicios…",
  "buildSources.linkTableSelectAll":
    "Seleccionar todos los servicios elegibles",
  "buildSources.linkTableSelectService": "Seleccionar {name}",
  "buildSources.linkTableService": "Servicio",
  "buildSources.linkTableEnvironment": "Entorno",
  "buildSources.linkTableAutoDeploy": "Despliegue automático",
  "buildSources.linkTableAutoDeployOn": "Activado",
  "buildSources.linkTableAutoDeployOff": "Desactivado",
  "buildSources.linkServicesNoEligible":
    "No hay servicios elegibles para vincular.",
  "buildSources.linkServicesNoSearchResults": "No hay servicios que coincidan.",
  "buildSources.linkNotSeeingService": "¿No ves un servicio? {summary}",
  "buildSources.ineligibleAlreadyLinkedThis":
    "Ya está vinculado a esta fuente de compilación",
  "buildSources.ineligibleAlreadyLinkedOther":
    "Ya está vinculado a otra fuente de compilación",
  "buildSources.ineligibleDifferentProject": "Está en un proyecto diferente",
  "buildSources.ineligibleNotInProject": "No está en ningún proyecto",
  "buildSources.ineligibleDifferentRuntime":
    "Usa un entorno de ejecución diferente al de esta fuente de compilación",
  "buildSources.ineligibleNoStartCommand": "No tiene comando de inicio",
  "buildSources.ineligibleStaticSite":
    "Los sitios estáticos no se pueden vincular a una fuente de compilación",
  "buildSources.ineligibleNoPermission":
    "No tienes permiso para cambiar este servicio",
  "buildSources.linkProtectedEnvWarning":
    "Las fuentes de compilación están fuera de los controles de entorno protegido. Cualquier persona con acceso a esta fuente puede influir en lo que se despliega en {environments}.",
  "buildSources.linkFooterDeploy_one":
    "{count} servicio se desplegará de inmediato",
  "buildSources.linkFooterDeploy_many":
    "{count} servicios se desplegarán de inmediato",
  "buildSources.linkFooterDeploy_other":
    "{count} servicios se desplegarán de inmediato",
  "buildSources.linkFooterDeployNone":
    "Ningún servicio se desplegará de inmediato",
  "buildSources.linkServicesSubmit_one": "Vincular {count} servicio",
  "buildSources.linkServicesSubmit_many": "Vincular {count} servicios",
  "buildSources.linkServicesSubmit_other": "Vincular {count} servicios",
  "buildSources.linkBatchLinked_one": "{count} servicio vinculado",
  "buildSources.linkBatchLinked_many": "{count} servicios vinculados",
  "buildSources.linkBatchLinked_other": "{count} servicios vinculados",
  "buildSources.linkBatchDeploying_one": "{count} desplegándose",
  "buildSources.linkBatchDeploying_many": "{count} desplegándose",
  "buildSources.linkBatchDeploying_other": "{count} desplegándose",
  "buildSources.linkBatchAutoDeployOff_one":
    "{count} con despliegue automático desactivado",
  "buildSources.linkBatchAutoDeployOff_many":
    "{count} con despliegue automático desactivado",
  "buildSources.linkBatchAutoDeployOff_other":
    "{count} con despliegue automático desactivado",
  "buildSources.linkBatchSuspended_one": "{count} suspendido",
  "buildSources.linkBatchSuspended_many": "{count} suspendidos",
  "buildSources.linkBatchSuspended_other": "{count} suspendidos",
  "buildSources.linkBatchFailedTitle_one":
    "No se pudo vincular {count} servicio",
  "buildSources.linkBatchFailedTitle_many":
    "No se pudieron vincular {count} servicios",
  "buildSources.linkBatchFailedTitle_other":
    "No se pudieron vincular {count} servicios",
  "buildSources.manualBuild": "Compilación manual",
  "buildSources.buildLatestCommit": "Compilar el último commit",
  "buildSources.buildSpecificCommit": "Compilar un commit concreto",
  "buildSources.clearCacheAndBuild":
    "Limpiar la caché de compilación y compilar",
  "buildSources.buildCommitDescription":
    "Elige un commit de cualquier rama. Luego elige los servicios vinculados en los que desplegarlo.",
  "buildSources.buildCommitClearCache": "Limpiar caché de compilación",
  "buildSources.buildNext": "Siguiente",
  "buildSources.buildBack": "Atrás",
  "buildSources.buildCommitServicesDescription":
    "bex compila una vez el commit {commit} de {name} y luego lo despliega en cada servicio que selecciones.",
  "buildSources.clearCacheServicesDescription":
    "bex limpia la caché de compilación, compila una vez el último commit de {name} y luego lo despliega en cada servicio que selecciones.",
  "buildSources.buildAndDeploySubmit_one":
    "Compilar y desplegar en {count} servicio",
  "buildSources.buildAndDeploySubmit_many":
    "Compilar y desplegar en {count} de servicios",
  "buildSources.buildAndDeploySubmit_other":
    "Compilar y desplegar en {count} servicios",
  "buildSources.buildCommitSubmit": "Compilar commit",
  "buildSources.buildSubmit": "Compilar",
  "buildSources.buildSubmittingBuild": "Iniciando compilación",
  "buildSources.commitsTitle": "Commits",
  "buildSources.commitsSearchPlaceholder": "Buscar commits…",
  "buildSources.commitsLoading": "Cargando commits",
  "buildSources.commitsLoadErrorTitle": "No se pudieron cargar los commits",
  "buildSources.commitsLoadErrorBody": "Algo salió mal. Inténtalo de nuevo.",
  "buildSources.commitsProviderErrorBody":
    "No se pudieron obtener los commits de {branch} de tu proveedor de Git. Inténtalo de nuevo.",
  "buildSources.commitsEmptyTitle": "No se encontraron commits",
  "buildSources.commitsEmptyBody":
    "Los commits recientes de {branch} aparecerán aquí.",
  "buildSources.linkedTitle": "Servicios vinculados",
  "buildSources.linkedSearchPlaceholder": "Buscar servicios…",
  "buildSources.linkedColService": "Servicio",
  "buildSources.linkedColTrigger": "Disparador",
  "buildSources.linkedColDeployed": "Desplegado",
  "buildSources.linkedEmptyTitle": "Sin servicios vinculados",
  "buildSources.linkedEmptyBody":
    "Los servicios que desplieguen esta compilación aparecerán aquí.",
  "buildSources.linkedTriggerManual": "Manual",
  "buildSources.linkedTriggerAutoDeploy": "Despliegue automático",
  "buildSources.linkedTriggerApi": "API",
  "buildSources.linkedTriggerDeployHook": "Deploy Hook",
  "buildSources.linkedTriggerFirstDeploy": "Primer despliegue",
  "buildSources.linkedTriggerRollback": "Reversión",
  "buildSources.linkedTriggerEnvUpdated": "Entorno actualizado",
  "buildSources.linkedTriggerConfigUpdated": "Configuración actualizada",
  "buildSources.linkedTriggerMaintenance": "Mantenimiento",
  "buildSources.linkedTriggerBlueprint": "Blueprint",
  "buildSources.linkedTriggerResumed": "Reanudado",
  "buildSources.deployNoBuilds":
    "Esta fuente de compilación no tiene compilaciones para desplegar.",
  "buildSources.deployLatestInProgress":
    "La última compilación aún está en curso.",
  "buildSources.deployLatestUnavailable":
    "No se puede desplegar la última compilación. Despliega una compilación específica en su lugar.",
  "buildSources.deployBuildToServiceBody":
    "Despliega una compilación específica en {name}.",
  "buildSources.deployingBuildToast": "Desplegando la compilación en {name}.",
  "buildSources.deployingBuildView": "Ver despliegue",
};

export default esBuildSources;

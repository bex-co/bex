import type { TranslationEntry } from "@/i18n";

const esBuildSources: Record<string, TranslationEntry> = {
  "buildSources.pageTitle": {
    message: "Fuentes de compilación",
    description: "Title of the Build Sources list page",
  },
  "buildSources.pageDescription": {
    message:
      "Compila una vez desde un repositorio Git o una imagen Docker y despliega el artefacto en varios servicios.",
    description: "Subtitle of the Build Sources list page",
  },
  "buildSources.resourceType": {
    message: "Fuente de compilación",
    description: "Singular resource type label shown in global search results",
  },
  "buildSources.newButton": {
    message: "Nueva fuente de compilación",
    description: "Primary CTA button to create a new Build Source",
  },
  "buildSources.backToList": {
    message: "Volver a fuentes de compilación",
    description: "Back button label returning to /build-sources",
  },
  "buildSources.viewAll": {
    message: "Ver todas",
    description: "Link from Project Overview Build Sources section to /build-sources",
  },
  "buildSources.viewBuildSources": {
    message: "Ver fuentes de compilación",
    description: "Button in partial-link alert navigating to /build-sources",
  },
  "buildSources.emptyTitle": {
    message: "Aún no hay fuentes de compilación",
    description: "Empty state heading when the workspace has no build sources",
  },
  "buildSources.emptyDescription": {
    message:
      "Crea una fuente de compilación para compartir una compilación Git o imagen Docker entre Web Services, Private Services, Background Workers y Cron Jobs.",
    description: "Empty state explanation on /build-sources",
  },
  "buildSources.refreshError": {
    message:
      "No se pudieron actualizar las fuentes de compilación. Mostrando resultados en caché.",
    description: "Inline error banner when a background refresh fails over cached rows",
  },
  "buildSources.searchPlaceholder": {
    message: "Buscar por nombre, repositorio, imagen o proyecto…",
    description: "Placeholder for the /build-sources search input",
  },
  "buildSources.searchLabel": {
    message: "Buscar fuentes de compilación",
    description: "Accessible label for the /build-sources search input",
  },
  "buildSources.resetFilters": {
    message: "Restablecer filtros",
    description: "Button to clear active search and kind filters on /build-sources",
  },
  "buildSources.filterKindLabel": {
    message: "Filtrar por tipo de fuente",
    description: "Accessible label for the source-kind filter button group",
  },
  "buildSources.filterAll": {
    message: "Todas",
    description: "Filter button showing both Git and Docker image build sources",
  },
  "buildSources.kindGit": {
    message: "Git",
    description: "Source kind badge and filter label for Git-backed build sources",
  },
  "buildSources.kindImage": {
    message: "Imagen Docker",
    description: "Source kind badge and filter label for Docker-image-backed build sources",
  },
  "buildSources.noMatchesTitle": {
    message: "No hay fuentes de compilación coincidentes",
    description: "Heading when search or kind filter matches zero build sources",
  },
  "buildSources.noMatchesDescription": {
    message: "Prueba a ajustar tu búsqueda o borrar el filtro de tipo.",
    description: "Body copy when search or kind filter matches zero build sources",
  },
  "buildSources.colName": {
    message: "Nombre",
    description: "Table column header for Build Source name",
  },
  "buildSources.colSource": {
    message: "Fuente",
    description: "Table column header for Git repo/branch or Docker image",
  },
  "buildSources.colLinkedServices": {
    message: "Servicios vinculados",
    description: "Table column header for linked service count",
  },
  "buildSources.colProject": {
    message: "Proyecto",
    description: "Table column header for optional project scope",
  },
  "buildSources.colUpdated": {
    message: "Actualizado",
    description: "Table column header for last updated timestamp",
  },
  "buildSources.copyId": {
    message: "Copiar ID de la fuente de compilación",
    description: "Accessible label for copying a bds- ID",
  },
  "buildSources.copied": {
    message: "Copiado",
    description: "Copy button confirmation tooltip",
  },
  "buildSources.copyError": {
    message: "No se pudo copiar",
    description: "Copy button failure tooltip",
  },
  "buildSources.linkedServicesCount_one": {
    message: "{count} servicio",
    description: "Singular count of services linked to a build source",
  },
  "buildSources.linkedServicesCount_many": {
    message: "{count} de servicios",
    description: "Many count of services linked to a build source",
  },
  "buildSources.linkedServicesCount_other": {
    message: "{count} servicios",
    description: "Plural count of services linked to a build source",
  },
  "buildSources.workspaceScope": {
    message: "Espacio de trabajo",
    description: "Label when a build source is workspace-wide (not scoped to a project)",
  },
  "buildSources.createTitle": {
    message: "Nueva fuente de compilación",
    description: "Page heading of /build-sources/new",
  },
  "buildSources.createDescription": {
    message:
      "Configura una compilación Git o una imagen Docker compartida desde la que varios servicios puedan desplegar.",
    description: "Subtitle of /build-sources/new",
  },
  "buildSources.createSubmit": {
    message: "Crear fuente de compilación",
    description: "Submit button label on /build-sources/new",
  },
  "buildSources.createSuccess": {
    message: 'Fuente de compilación "{name}" creada',
    description: "Toast shown after creating a Build Source",
  },
  "buildSources.createError": {
    message: "No se pudo crear la fuente de compilación. Inténtalo de nuevo.",
    description: "Fallback error toast when createBuildSource fails",
  },
  "buildSources.updateSuccess": {
    message: 'Fuente de compilación "{name}" actualizada',
    description: "Toast shown after updating a Build Source",
  },
  "buildSources.updateError": {
    message: "No se pudo actualizar la fuente de compilación. Inténtalo de nuevo.",
    description: "Fallback error toast when updateBuildSource fails",
  },
  "buildSources.deleteSuccess": {
    message: 'Fuente de compilación "{name}" eliminada',
    description: "Toast shown after deleting a Build Source",
  },
  "buildSources.deleteError": {
    message: "No se pudo eliminar la fuente de compilación. Inténtalo de nuevo.",
    description: "Fallback error toast when deleteBuildSource fails",
  },
  "buildSources.triggerBuildError": {
    message: "No se pudo iniciar la compilación. Inténtalo de nuevo.",
    description: "Fallback error toast when triggerBuild fails",
  },
  "buildSources.createPermissionDenied": {
    message:
      "Necesitas permisos de Developer o Admin en este espacio de trabajo para crear una fuente de compilación.",
    description: "Read-only notice shown on /build-sources/new when can_create is false",
  },
  "buildSources.createBlockedSource": {
    message: "Elige un repositorio Git o una imagen Docker para continuar.",
    description: "Action bar hint while no source is selected",
  },
  "buildSources.partiallyLinkedTitle": {
    message: "Fuente de compilación creada con vínculos parciales",
    description: "Alert heading when createBuildSource returns 409 BUILD_SOURCE_PARTIALLY_LINKED",
  },
  "buildSources.partiallyLinkedDescription": {
    message:
      "Se creó la fuente de compilación {id}, pero no se pudieron vincular todos los servicios seleccionados.",
    description: "Alert summary naming the newly created bds- ID on partial link conflict",
  },
  "buildSources.partiallyLinkedSucceeded": {
    message: "Vinculados: {services}",
    description: "List of services that were successfully linked before the conflict",
  },
  "buildSources.partiallyLinkedFailed": {
    message: "Error al vincular: {service}",
    description: "The service whose link failed during create",
  },
  "buildSources.fieldSource": {
    message: "Fuente",
    description: "Create form label for Git repository vs Docker image picker",
  },
  "buildSources.fieldSourceDescription": {
    message:
      "Elige un repositorio de GitHub conectado, una URL pública de Git o una imagen Docker existente.",
    description: "Help text for the source picker row on /build-sources/new",
  },
  "buildSources.fieldName": {
    message: "Nombre",
    description: "Create form label for Build Source name",
  },
  "buildSources.fieldNameDescription": {
    message: "Nombre único dentro de este espacio de trabajo.",
    description: "Help text for Build Source name",
  },
  "buildSources.fieldNamePlaceholder": {
    message: "my-shared-api",
    description: "Placeholder for Build Source name input",
  },
  "buildSources.errorNameTaken": {
    message:
      'Ya existe una fuente de compilación llamada "{name}" en este espacio de trabajo.',
    description: "Inline error when BUILD_SOURCE_NAME_TAKEN is returned",
  },
  "buildSources.fieldProject": {
    message: "Proyecto",
    description: "Create form label for optional Project scope",
  },
  "buildSources.fieldProjectDescription": {
    message: "Opcionalmente limita esta fuente de compilación a un solo proyecto.",
    description: "Help text for optional Project selector",
  },
  "buildSources.fieldProjectNone": {
    message: "Ninguno (todo el espacio de trabajo)",
    description: "Option leaving the build source unscoped at workspace level",
  },
  "buildSources.fieldRuntime": {
    message: "Entorno de ejecución",
    description: "Create form label for Git build source runtime",
  },
  "buildSources.fieldRuntimeDescription": {
    message: "Elige un entorno nativo o Docker.",
    description: "Help text for Git build source runtime selector",
  },
  "buildSources.fieldBranch": {
    message: "Rama",
    description: "Create form label for Git branch",
  },
  "buildSources.fieldBranchDescription": {
    message:
      "Rama Git desde la que compilar. Por defecto usa la rama principal del repositorio.",
    description: "Help text for Git branch input",
  },
  "buildSources.fieldGitRegistryDescription": {
    message:
      "Credencial opcional para descargar imágenes base privadas durante compilaciones Docker.",
    description: "Help text for registry credential on Docker Git build sources",
  },
  "buildSources.fieldEnvGroups": {
    message: "Grupos de entorno en compilación",
    description: "Label for selecting workspace env groups in build-time environment",
  },
  "buildSources.fieldEnvGroupsDescription": {
    message:
      "Vincula grupos de entorno a nivel de espacio de trabajo en tiempo de compilación. Los grupos limitados a un entorno no son elegibles.",
    description: "Help text for build-time env group checkboxes",
  },
  "buildSources.fieldEnvGroupsEmpty": {
    message: "No hay grupos de entorno a nivel de espacio de trabajo.",
    description: "Empty message when no workspace-level env groups exist",
  },
  "buildSources.linkServicesTitle": {
    message: "Vincular servicios existentes",
    description: "Section heading for optional initial serviceIds linking",
  },
  "buildSources.linkServicesDescription": {
    message:
      "Vincula opcionalmente Web Services, Private Services, Background Workers o Cron Jobs existentes. Los Static Sites no admiten fuentes de compilación.",
    description: "Section description for optional initial serviceIds linking",
  },
  "buildSources.linkServicesEmpty": {
    message: "Aún no hay servicios vinculables en este espacio de trabajo.",
    description: "Empty message when workspace has no linkable services",
  },
  "buildSources.projectSectionTitle": {
    message: "Fuentes de compilación",
    description: "Heading of the Build Sources section on Project Overview",
  },
  "buildSources.projectLoadError": {
    message: "No se pudieron cargar las fuentes de compilación de este proyecto.",
    description: "Error text inside Project Overview Build Sources section",
  },
  "buildSources.projectEmptyDescription": {
    message: "Aún no hay fuentes de compilación asociadas a este proyecto.",
    description: "Empty state text inside Project Overview Build Sources section",
  },
  "buildSources.viewBuildSource": {
    message: "Abrir fuente de compilación",
    description: "Button navigating to a newly created Build Source detail page",
  },
  "buildSources.detailTabsLabel": {
    message: "Secciones de la fuente de compilación",
    description: "Accessible label for the Build Source detail tab navigation",
  },
  "buildSources.tabBuilds": {
    message: "Compilaciones",
    description: "Tab label for Build Source build history",
  },
  "buildSources.tabServices": {
    message: "Servicios",
    description: "Tab label for Build Source linked services",
  },
  "buildSources.tabEnvironment": {
    message: "Entorno",
    description: "Tab label for Build Source build-time environment",
  },
  "buildSources.tabSettings": {
    message: "Configuración",
    description: "Tab label for Build Source settings and danger zone",
  },
  "buildSources.triggerResultSkippedTitle_one": {
    message: "{count} servicio vinculado omitido",
    description: "Singular alert heading when triggerBuild returns skippedServices",
  },
  "buildSources.triggerResultSkippedTitle_many": {
    message: "{count} de servicios vinculados omitidos",
    description: "Many alert heading when triggerBuild returns skippedServices",
  },
  "buildSources.triggerResultSkippedTitle_other": {
    message: "{count} servicios vinculados omitidos",
    description: "Plural alert heading when triggerBuild returns skippedServices",
  },
  "buildSources.skippedReasonSuspended": {
    message: "Suspendido",
    description: "Badge label when a service was skipped because it is suspended",
  },
  "buildSources.buildStatusSucceeded": {
    message: "Completada",
    description: "Build status badge for succeeded builds",
  },
  "buildSources.buildStatusFailed": {
    message: "Fallida",
    description: "Build status badge for failed builds",
  },
  "buildSources.buildStatusCanceled": {
    message: "Cancelada",
    description: "Build status badge for canceled builds",
  },
  "buildSources.buildStatusInProgress": {
    message: "Compilando",
    description: "Build status badge for in-progress builds",
  },
  "buildSources.buildStatusCreated": {
    message: "En cola",
    description: "Build status badge for newly queued builds",
  },
  "buildSources.buildStatusUnknown": {
    message: "Desconocido",
    description: "Fallback build status badge",
  },
  "buildSources.buildsEmptyTitle": {
    message: "Todavía no hay compilaciones",
    description: "Empty state heading on the Builds tab",
  },
  "buildSources.buildsEmptyGitDescription": {
    message: "Inicia una compilación manualmente o haz push a la rama rastreada para crear tu primer artefacto.",
    description: "Empty state description on Builds tab for Git build sources",
  },
  "buildSources.buildsEmptyImageDescription": {
    message: "Las fuentes de imagen Docker registran revisiones de imagen cuando se despliegan los servicios vinculados.",
    description: "Empty state description on Builds tab for image build sources",
  },
  "buildSources.buildsRefreshError": {
    message: "No se pudieron actualizar las compilaciones. Se muestran resultados en caché.",
    description: "Inline error banner when polling builds fails over cached rows",
  },
  "buildSources.buildsLoadMore": {
    message: "Cargar más compilaciones",
    description: "Pagination button loading older builds",
  },
  "buildSources.colBuildId": {
    message: "ID de compilación",
    description: "Table header for build ID column",
  },
  "buildSources.colStatus": {
    message: "Estado",
    description: "Table header for build status column",
  },
  "buildSources.colArtifact": {
    message: "Commit / Imagen",
    description: "Table header for commit SHA or image digest column",
  },
  "buildSources.colDuration": {
    message: "Duración",
    description: "Table header for build duration column",
  },
  "buildSources.colDeploys": {
    message: "Despliegues",
    description: "Table header for fan-out deploys count column",
  },
  "buildSources.colStarted": {
    message: "Iniciada",
    description: "Table header for build start timestamp column",
  },
  "buildSources.buildDeploysCount_one": {
    message: "{count} despliegue",
    description: "Singular badge count of fan-out deploys on a build",
  },
  "buildSources.buildDeploysCount_many": {
    message: "{count} de despliegues",
    description: "Many badge count of fan-out deploys on a build",
  },
  "buildSources.buildDeploysCount_other": {
    message: "{count} despliegues",
    description: "Plural badge count of fan-out deploys on a build",
  },
  "buildSources.buildSkippedCount_one": {
    message: "{count} omitido",
    description: "Singular badge count of skipped services on a build",
  },
  "buildSources.buildSkippedCount_many": {
    message: "{count} de omitidos",
    description: "Many badge count of skipped services on a build",
  },
  "buildSources.buildSkippedCount_other": {
    message: "{count} omitidos",
    description: "Plural badge count of skipped services on a build",
  },
  "buildSources.backToBuilds": {
    message: "Volver a Compilaciones",
    description: "Back link from Build Detail to the Builds tab",
  },
  "buildSources.copyBuildId": {
    message: "Copiar ID de compilación",
    description: "Accessible label for copying a bld- ID",
  },
  "buildSources.buildDetailSubtitle": {
    message: "Compilación de {name}",
    description: "Subtitle under the bld- ID on Build Detail",
  },
  "buildSources.buildDetailRefreshError": {
    message: "No se pudieron actualizar los detalles de la compilación. Se muestra el último estado cargado.",
    description: "Inline error banner when build detail polling fails",
  },
  "buildSources.factStarted": {
    message: "Iniciada",
    description: "Fact label for build start timestamp",
  },
  "buildSources.factCommit": {
    message: "Confirmación",
    description: "Fact label for build commit SHA",
  },
  "buildSources.copyImageReference": {
    message: "Copiar referencia de imagen",
    description: "Accessible name for copying the full built image reference",
  },
  "buildSources.factArtifact": {
    message: "Artefacto",
    description: "Fact label for built image reference and digest",
  },
  "buildSources.imageBuildLogsNotice": {
    message: "Las fuentes de imagen Docker reutilizan una imagen existente y no generan registros de compilación.",
    description: "Notice shown on Build Detail for image-backed build sources",
  },
  "buildSources.servicesTabTitle": {
    message: "Servicios vinculados",
    description: "Heading of the Linked Services tab",
  },
  "buildSources.servicesTabDescription": {
    message: "Los servicios vinculados a esta fuente de compilación despliegan los artefactos generados por sus compilaciones.",
    description: "Description of the Linked Services tab",
  },
  "buildSources.linkExistingService": {
    message: "Vincular servicio existente",
    description: "Button opening the Link Existing Service dialog",
  },
  "buildSources.servicesEmptyTitle": {
    message: "Sin servicios vinculados",
    description: "Empty state heading on Linked Services tab",
  },
  "buildSources.servicesEmptyDescription": {
    message: "Vincula Web Services, Private Services, Background Workers o Cron Jobs existentes para compartir compilaciones de esta fuente.",
    description: "Empty state description on Linked Services tab",
  },
  "buildSources.autoDeployOn": {
    message: "Despliegue automático activado",
    description: "Badge indicating a linked service auto-deploys new builds",
  },
  "buildSources.autoDeployOff": {
    message: "Despliegue automático desactivado",
    description: "Badge indicating a linked service requires manual deploys",
  },
  "buildSources.changeOrUnlinkSource": {
    message: "Cambiar fuente",
    description: "Link to a service's settings page to switch or unlink its source",
  },
  "buildSources.linkDialogTitle": {
    message: "Vincular servicio existente",
    description: "Heading of the Link Existing Service dialog",
  },
  "buildSources.linkDialogDescription": {
    message: 'Asocia un servicio existente del espacio de trabajo a "{name}". Vincular guarda la fuente sin iniciar un despliegue.',
    description: "Description of the Link Existing Service dialog",
  },
  "buildSources.linkDialogNoEligible": {
    message: "Todos los servicios elegibles de este espacio de trabajo ya están vinculados o todavía no existe ninguno.",
    description: "Message when no linkable unlinked services exist",
  },
  "buildSources.linkDialogServiceLabel": {
    message: "Servicio",
    description: "Select label in Link Existing Service dialog",
  },
  "buildSources.linkDialogServicePlaceholder": {
    message: "Elige un servicio…",
    description: "Select placeholder in Link Existing Service dialog",
  },
  "buildSources.linkDialogStartCommandHint": {
    message: "Obligatorio para fuentes con entorno de ejecución nativo para indicar cómo inicia el servicio.",
    description: "Help text for startCommand input in Link Existing Service dialog",
  },
  "buildSources.linkDialogSubmit": {
    message: "Vincular servicio",
    description: "Submit button label in Link Existing Service dialog",
  },
  "buildSources.envImageUnsupportedTitle": {
    message: "El entorno de compilación no está disponible para fuentes de imagen Docker",
    description: "Fallback heading if an image build source visits /environment",
  },
  "buildSources.envImageUnsupportedBody": {
    message: "Solo las fuentes de compilación basadas en Git ejecutan compilaciones con variables de entorno y archivos secretos.",
    description: "Fallback body if an image build source visits /environment",
  },
  "buildSources.envSaveNote": {
    message: "Solo guardar aplica los cambios en la próxima compilación. Guardar y recompilar la inicia ahora.",
    description: "Top note on Build-time Environment tab: what its two save choices do (w1/m700)",
  },
  "buildSources.envVarsDescription": {
    message: "Disponibles durante las compilaciones de esta fuente. Los cambios surten efecto en la próxima compilación.",
    description: "Environment Variables card description on Build-time Environment tab",
  },
  "buildSources.envGroupsPanelDescription": {
    message: "Grupos de entorno a nivel de espacio de trabajo vinculados a la compilación. Los cambios se aplican en la siguiente compilación sin desplegar.",
    description: "Environment Groups card description on Build-time Environment tab",
  },
  "buildSources.envGroupsNoneLinked": {
    message: "No hay grupos de entorno vinculados a esta fuente de compilación.",
    description: "Empty state when no env groups are linked to a build source",
  },
  "buildSources.settingsIdentityTitle": {
    message: "Identidad y alcance",
    description: "Heading of read-only identity card on Settings tab",
  },
  "buildSources.settingsIdentityDescription": {
    message: "Identificadores inmutables y alcance de esta fuente de compilación.",
    description: "Description of read-only identity card on Settings tab",
  },
  "buildSources.settingsFieldId": {
    message: "ID de fuente de compilación",
    description: "Label for read-only bds- ID field on Settings tab",
  },
  "buildSources.settingsConfigTitle": {
    message: "Configuración de compilación",
    description: "Heading of editable settings card on Settings tab",
  },
  "buildSources.settingsNoBuildNote": {
    message: "Guardar la configuración actualiza esta fuente de compilación sin iniciar una compilación.",
    description: "Inline note explaining Settings edits do not rebuild",
  },
  "buildSources.settingsFieldRepoUrl": {
    message: "URL del repositorio",
    description: "Input label for Git repository URL on Settings tab",
  },
  "buildSources.settingsInvalidRepoUrl": {
    message: "Introduce una URL de repositorio Git válida.",
    description: "Validation error for malformed repo URL on Settings tab",
  },
  "buildSources.settingsInvalidImageUrl": {
    message: "Introduce una referencia de imagen Docker válida.",
    description: "Validation error for malformed image URL on Settings tab",
  },
  "buildSources.settingsSaveButton": {
    message: "Guardar cambios",
    description: "Submit button label on Settings tab",
  },
  "buildSources.settingsSaving": {
    message: "Guardando…",
    description: "Submit button label while updateBuildSource is in flight",
  },
  "buildSources.dangerZoneTitle": {
    message: "Zona de peligro",
    description: "Heading of Delete Build Source card on Settings tab",
  },
  "buildSources.dangerZoneDescription": {
    message: "Elimina permanentemente esta fuente de compilación y su configuración de compilación. Esta acción no se puede deshacer.",
    description: "Description of Delete Build Source card",
  },
  "buildSources.deleteBlockedTitle_one": {
    message: "Desvincula {count} servicio antes de eliminar",
    description: "Singular alert heading blocking delete when services remain linked",
  },
  "buildSources.deleteBlockedTitle_many": {
    message: "Desvincula {count} de servicios antes de eliminar",
    description: "Many alert heading blocking delete when services remain linked",
  },
  "buildSources.deleteBlockedTitle_other": {
    message: "Desvincula {count} servicios antes de eliminar",
    description: "Plural alert heading blocking delete when services remain linked",
  },
  "buildSources.deleteBlockedDescription": {
    message: "No se puede eliminar una fuente de compilación mientras existan servicios vinculados. Cambia primero cada servicio vinculado a otra fuente:",
    description: "Explanation under delete-blocked alert",
  },
  "buildSources.deleteButton": {
    message: "Eliminar fuente de compilación",
    description: "Destructive button opening the delete confirmation dialog",
  },
  "buildSources.deleteConfirmTitle": {
    message: '¿Eliminar "{name}"?',
    description: "Title of Delete Build Source confirmation dialog",
  },
  "buildSources.deleteConfirmBody": {
    message: "Esto elimina permanentemente la fuente de compilación y su entorno de compilación. El historial y la configuración no se pueden recuperar.",
    description: "Body of Delete Build Source confirmation dialog",
  },
  "buildSources.deleteConfirmPrompt": {
    message: "Escribe {phrase} abajo para confirmar.",
    description: "Sudo command prompt inside Delete Build Source confirmation dialog",
  },
  "buildSources.deleteConfirmButton": {
    message: "Eliminar fuente de compilación",
    description: "Confirm action label inside Delete Build Source confirmation dialog",
  },
  "buildSources.rebuildAndDeploy": {
    message: "Recompilar y desplegar",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the dialog's title, and the button on a failed build's deploy page that opens it",
  },
  "buildSources.rebuildDialogDescription": {
    message: "bex compila una vez el último commit de {name} y luego lo despliega en cada servicio que selecciones.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): what the dialog does; {name} is the Build Source's name, shown in bold",
  },
  "buildSources.linkedServicesLoading": {
    message: "Cargando servicios vinculados",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): accessible name of the linked services table while its rows load",
  },
  "buildSources.linkedColumnBuild": {
    message: "Compilación",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): column heading for the build each linked service runs now",
  },
  "buildSources.linkedThisService": {
    message: "Este servicio",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): badge beside the name of the service whose deploy page opened the dialog",
  },
  "buildSources.linkedBuildsBehind_one": {
    message: "{count} por detrás",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): badge beside a linked service's running build, counting the Build Source's newer succeeded builds",
  },
  "buildSources.linkedBuildsBehind_many": {
    message: "{count} por detrás",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): badge beside a linked service's running build, counting the Build Source's newer succeeded builds",
  },
  "buildSources.linkedBuildsBehind_other": {
    message: "{count} por detrás",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): badge beside a linked service's running build, counting the Build Source's newer succeeded builds",
  },
  "buildSources.linkedSelectService": {
    message: "Desplegar en {name}",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): accessible name of a linked service's checkbox; {name} is the service's name",
  },
  "buildSources.deployResultStarting": {
    message: "Iniciando",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): a selected service's status while the build and its deploys are being started",
  },
  "buildSources.deployResultStarted": {
    message: "Despliegue iniciado",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): a service's status once its deploy was started",
  },
  "buildSources.deployResultNotStarted": {
    message: "No se inició",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): a service's status when its deploy was not started; the reason is in its tooltip",
  },
  "buildSources.deployResultQueued": {
    message: "En cola",
    description: "Build and deploy dialogs (w41/003, Render's BuildAndDeployLinkedServices): a service's status when its deploy waits behind one in progress; the reason is in its tooltip",
  },
  "buildSources.deployQueuedReason": {
    message: "Este servicio tiene un despliegue en curso. La política de despliegues superpuestos de tu espacio de trabajo es Esperar, así que este despliegue empieza cuando termine ese.",
    description: "Build and deploy dialogs (w41/003, Render's BuildAndDeployLinkedServices): tooltip on a queued service's status, why its deploy waits",
  },
  "buildSources.deployNotStartedSuspended": {
    message: "Este servicio está suspendido, así que no se desplegó.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): why a service's deploy did not start, when the build skipped it as suspended",
  },
  "buildSources.deployNotStartedShutOff": {
    message: "Los despliegues de este servicio están desactivados ahora mismo, así que no se desplegó.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): why a service's deploy did not start, when its deploys are shut off (Render's DEPLOYS_SHUT_OFF)",
  },
  "buildSources.deployNotStartedUnknown": {
    message: "No se pudo iniciar un despliegue para este servicio.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): why a service's deploy did not start, when the answer gives no reason",
  },
  "buildSources.deployBlockedResumeService": {
    message: "Reanuda este servicio para desplegar una compilación en él.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a service its owner suspended",
  },
  "buildSources.deployBlockedResumeCronJob": {
    message: "Reanuda este Cron Job para desplegar una compilación en él.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a cron job its owner suspended",
  },
  "buildSources.deployBlockedByPlatformService": {
    message: "bex suspendió este servicio, así que no se puede desplegar una compilación en él.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a service bex suspended (billing or a crash loop)",
  },
  "buildSources.deployBlockedByPlatformCronJob": {
    message: "bex suspendió este Cron Job, así que no se puede desplegar una compilación en él.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a cron job bex suspended (billing or a crash loop)",
  },
  "buildSources.deployBlockedSuspendedService": {
    message: "Este servicio está suspendido, así que no se puede desplegar una compilación en él.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a suspended service, when nothing says who suspended it",
  },
  "buildSources.deployBlockedSuspendedCronJob": {
    message: "Este Cron Job está suspendido, así que no se puede desplegar una compilación en él.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a suspended cron job, when nothing says who suspended it",
  },
  "buildSources.rebuildBuildError": {
    message: "No se pudo iniciar la compilación.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error when the build could not be started and the server gave no reason worth showing",
  },
  "buildSources.rebuildNotStarted_one": {
    message: "{count} despliegue no se inició.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error counting the selected services whose deploy did not start",
  },
  "buildSources.rebuildNotStarted_many": {
    message: "{count} de despliegues no se iniciaron.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error counting the selected services whose deploy did not start",
  },
  "buildSources.rebuildNotStarted_other": {
    message: "{count} despliegues no se iniciaron.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error counting the selected services whose deploy did not start",
  },
  "buildSources.linkedServicesLoadError": {
    message: "No se pudieron cargar los servicios vinculados a esta fuente de compilación.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error when the linked services could not be read, beside Try again",
  },
  "buildSources.linkedServicesGone": {
    message: "Esta fuente de compilación ya no existe o no puedes verla.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error when the Build Source was deleted or the member may not read it",
  },
  "buildSources.rebuildSubmitNone": {
    message: "Desplegar servicios",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the disabled submit button when no service is selected",
  },
  "buildSources.rebuildSubmit_one": {
    message: "Desplegar {count} servicio",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the submit button, counting the selected services whose deploy has not started",
  },
  "buildSources.rebuildSubmit_many": {
    message: "Desplegar {count} de servicios",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the submit button, counting the selected services whose deploy has not started",
  },
  "buildSources.rebuildSubmit_other": {
    message: "Desplegar {count} servicios",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the submit button, counting the selected services whose deploy has not started",
  },
  "buildSources.rebuildSubmitting": {
    message: "Iniciando despliegues",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the submit button while the build and its deploys are being started",
  },
  "buildSources.rebuildStarted_one": {
    message: "Se inició {count} despliegue",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): toast after every selected service's deploy started, counting them",
  },
  "buildSources.rebuildStarted_many": {
    message: "Se iniciaron {count} de despliegues",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): toast after every selected service's deploy started, counting them",
  },
  "buildSources.rebuildStarted_other": {
    message: "Se iniciaron {count} despliegues",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): toast after every selected service's deploy started, counting them",
  },
  "buildSources.rebuildQueued_one": {
    message: "{count} despliegue en cola detrás de un despliegue en curso",
    description: "Build and deploy dialogs (w41/003, Render's toast): toast when every chosen deploy queued behind one in progress, counting them",
  },
  "buildSources.rebuildQueued_many": {
    message: "{count} de despliegues en cola detrás de despliegues en curso",
    description: "Build and deploy dialogs (w41/003, Render's toast): toast when every chosen deploy queued behind one in progress, counting them",
  },
  "buildSources.rebuildQueued_other": {
    message: "{count} despliegues en cola detrás de despliegues en curso",
    description: "Build and deploy dialogs (w41/003, Render's toast): toast when every chosen deploy queued behind one in progress, counting them",
  },
  "buildSources.rebuildStartedAndQueued_one": {
    message: "{started} y {count} en cola detrás de un despliegue en curso",
    description: "Build and deploy dialogs (w41/003, Render's toast): toast when some chosen deploys started and the rest queued behind one in progress; {started} is rebuildStartedCount, {count} the queued ones",
  },
  "buildSources.rebuildStartedAndQueued_many": {
    message: "{started} y {count} en cola detrás de despliegues en curso",
    description: "Build and deploy dialogs (w41/003, Render's toast): toast when some chosen deploys started and the rest queued behind one in progress; {started} is rebuildStartedCount, {count} the queued ones",
  },
  "buildSources.rebuildStartedAndQueued_other": {
    message: "{started} y {count} en cola detrás de despliegues en curso",
    description: "Build and deploy dialogs (w41/003, Render's toast): toast when some chosen deploys started and the rest queued behind one in progress; {started} is rebuildStartedCount, {count} the queued ones",
  },
  "buildSources.rebuildStartedCount_one": {
    message: "{count} despliegue iniciado",
    description: "Build and deploy dialogs (w41/003, Render's toast): the started deploys inside rebuildStartedAndQueued, counting them; a language may carry its verb here so it agrees with the count",
  },
  "buildSources.rebuildStartedCount_many": {
    message: "{count} de despliegues iniciados",
    description: "Build and deploy dialogs (w41/003, Render's toast): the started deploys inside rebuildStartedAndQueued, counting them; a language may carry its verb here so it agrees with the count",
  },
  "buildSources.rebuildStartedCount_other": {
    message: "{count} despliegues iniciados",
    description: "Build and deploy dialogs (w41/003, Render's toast): the started deploys inside rebuildStartedAndQueued, counting them; a language may carry its verb here so it agrees with the count",
  },
  "buildSources.linkServices": {
    message: "Vincular servicios",
    description: "Button opening Render's multi-select Link services modal on the Build Source Services tab (w36/m838)",
  },
  "buildSources.linkCapReachedTooltip": {
    message: "Una fuente de compilación puede tener como máximo {max} servicios vinculados.",
    description: "Tooltip when a Build Source has reached Render's 150-linked-services limit",
  },
  "buildSources.linkServicesModalTitle": {
    message: "Vincular servicios",
    description: "Heading of the Build Source Link services modal",
  },
  "buildSources.linkServicesModalDescription": {
    message: 'Selecciona servicios para vincular a "{name}".',
    description: "Description of the Build Source Link services modal",
  },
  "buildSources.linkServicesLoadError": {
    message: "No se pudieron cargar los servicios del espacio de trabajo.",
    description: "Error alert when the Link services modal fails to load workspace services",
  },
  "buildSources.linkServicesSearchPlaceholder": {
    message: "Buscar servicios…",
    description: "Search input placeholder in the Build Source Link services modal",
  },
  "buildSources.linkServicesClearSearch": {
    message: "Borrar búsqueda",
    description: "Accessible label for the button that clears the Link services search box",
  },
  "buildSources.linkTableSelectAll": {
    message: "Seleccionar todos los servicios elegibles",
    description: "Accessible label for the header checkbox in the Link services table",
  },
  "buildSources.linkTableSelectService": {
    message: "Seleccionar {name}",
    description: "Accessible label for a service row checkbox in the Link services table",
  },
  "buildSources.linkTableService": {
    message: "Servicio",
    description: "Service column header in the Link services modal table",
  },
  "buildSources.linkTableEnvironment": {
    message: "Entorno",
    description: "Environment column header in the Link services modal table",
  },
  "buildSources.linkTableAutoDeploy": {
    message: "Despliegue automático",
    description: "Auto-deploy column header in the Link services modal table",
  },
  "buildSources.linkTableAutoDeployOn": {
    message: "Activado",
    description: "Auto-deploy enabled badge in the Link services modal table",
  },
  "buildSources.linkTableAutoDeployOff": {
    message: "Desactivado",
    description: "Auto-deploy disabled badge in the Link services modal table",
  },
  "buildSources.linkServicesNoEligible": {
    message: "No hay servicios elegibles para vincular.",
    description: "Empty state in the unsearched Link services modal when no eligible services exist",
  },
  "buildSources.linkServicesNoSearchResults": {
    message: "No hay servicios que coincidan.",
    description: "Empty state when search matches no services in the Link services modal",
  },
  "buildSources.linkNotSeeingService": {
    message: "¿No ves un servicio? {summary}",
    description: "Summary sentence below the unsearched Link services table counting ineligible service reasons",
  },
  "buildSources.ineligibleAlreadyLinkedThis": {
    message: "Ya está vinculado a esta fuente de compilación",
    description: "Ineligibility reason when a service is already linked to the current Build Source",
  },
  "buildSources.ineligibleAlreadyLinkedOther": {
    message: "Ya está vinculado a otra fuente de compilación",
    description: "Ineligibility reason when a service is already linked to another Build Source",
  },
  "buildSources.ineligibleDifferentProject": {
    message: "Está en un proyecto diferente",
    description: "Ineligibility reason when a service belongs to a different project than a project-scoped Build Source",
  },
  "buildSources.ineligibleNotInProject": {
    message: "No está en ningún proyecto",
    description: "Ineligibility reason when a service is not in any project while the Build Source is project-scoped",
  },
  "buildSources.ineligibleDifferentRuntime": {
    message: "Usa un entorno de ejecución diferente al de esta fuente de compilación",
    description: "Ineligibility reason when a service's runtime is incompatible with the Build Source's runtime",
  },
  "buildSources.ineligibleNoStartCommand": {
    message: "No tiene comando de inicio",
    description: "Ineligibility reason when a service has no start command for a native Git Build Source",
  },
  "buildSources.ineligibleStaticSite": {
    message: "Los sitios estáticos no se pueden vincular a una fuente de compilación",
    description: "Ineligibility reason for static site services in the Link services modal",
  },
  "buildSources.ineligibleNoPermission": {
    message: "No tienes permiso para cambiar este servicio",
    description: "Ineligibility reason when the caller lacks permission to modify a service (including non-Admins on a Protected Environment)",
  },
  "buildSources.linkProtectedEnvWarning": {
    message: "Las fuentes de compilación están fuera de los controles de entorno protegido. Cualquier persona con acceso a esta fuente puede influir en lo que se despliega en {environments}.",
    description: "Inline warning banner in Link services modal when one or more selected services belong to a Protected Environment",
  },
  "buildSources.linkFooterDeploy_one": {
    message: "{count} servicio se desplegará de inmediato",
    description: "Footer status in Link services modal when 1 selected service will deploy immediately",
  },
  "buildSources.linkFooterDeploy_many": {
    message: "{count} servicios se desplegarán de inmediato",
    description: "Footer status in Link services modal when many selected services will deploy immediately",
  },
  "buildSources.linkFooterDeploy_other": {
    message: "{count} servicios se desplegarán de inmediato",
    description: "Footer status in Link services modal when multiple selected services will deploy immediately",
  },
  "buildSources.linkFooterDeployNone": {
    message: "Ningún servicio se desplegará de inmediato",
    description: "Footer status in Link services modal when no selected service will deploy immediately",
  },
  "buildSources.linkServicesSubmit_one": {
    message: "Vincular {count} servicio",
    description: "Submit button label in Link services modal when 1 service is selected",
  },
  "buildSources.linkServicesSubmit_many": {
    message: "Vincular {count} servicios",
    description: "Submit button label in Link services modal when many services are selected",
  },
  "buildSources.linkServicesSubmit_other": {
    message: "Vincular {count} servicios",
    description: "Submit button label in Link services modal when multiple services are selected",
  },
  "buildSources.linkBatchLinked_one": {
    message: "{count} servicio vinculado",
    description: "Toast title after batch-linking 1 service to a Build Source",
  },
  "buildSources.linkBatchLinked_many": {
    message: "{count} servicios vinculados",
    description: "Toast title after batch-linking many services to a Build Source",
  },
  "buildSources.linkBatchLinked_other": {
    message: "{count} servicios vinculados",
    description: "Toast title after batch-linking multiple services to a Build Source",
  },
  "buildSources.linkBatchDeploying_one": {
    message: "{count} desplegándose",
    description: "Batch link summary clause when 1 linked service started deploying",
  },
  "buildSources.linkBatchDeploying_many": {
    message: "{count} desplegándose",
    description: "Batch link summary clause when many linked services started deploying",
  },
  "buildSources.linkBatchDeploying_other": {
    message: "{count} desplegándose",
    description: "Batch link summary clause when multiple linked services started deploying",
  },
  "buildSources.linkBatchAutoDeployOff_one": {
    message: "{count} con despliegue automático desactivado",
    description: "Batch link summary clause when 1 linked service has auto-deploy disabled",
  },
  "buildSources.linkBatchAutoDeployOff_many": {
    message: "{count} con despliegue automático desactivado",
    description: "Batch link summary clause when many linked services have auto-deploy disabled",
  },
  "buildSources.linkBatchAutoDeployOff_other": {
    message: "{count} con despliegue automático desactivado",
    description: "Batch link summary clause when multiple linked services have auto-deploy disabled",
  },
  "buildSources.linkBatchSuspended_one": {
    message: "{count} suspendido",
    description: "Batch link summary clause when 1 linked service is suspended",
  },
  "buildSources.linkBatchSuspended_many": {
    message: "{count} suspendidos",
    description: "Batch link summary clause when many linked services are suspended",
  },
  "buildSources.linkBatchSuspended_other": {
    message: "{count} suspendidos",
    description: "Batch link summary clause when multiple linked services are suspended",
  },
  "buildSources.linkBatchFailedTitle_one": {
    message: "No se pudo vincular {count} servicio",
    description: "Inline error alert title when 1 service failed to link in a batch",
  },
  "buildSources.linkBatchFailedTitle_many": {
    message: "No se pudieron vincular {count} servicios",
    description: "Inline error alert title when many services failed to link in a batch",
  },
  "buildSources.linkBatchFailedTitle_other": {
    message: "No se pudieron vincular {count} servicios",
    description: "Inline error alert title when multiple services failed to link in a batch",
  },
  "buildSources.manualBuild": {
    message: "Compilación manual",
    description: "Manual Build menu (w2/m862, Render's Manual Build on a git Build Source): the menu button on a git Build Source's page",
  },
  "buildSources.buildLatestCommit": {
    message: "Compilar el último commit",
    description: "Manual Build menu (w2/m862, Render's Manual Build on a git Build Source): the entry that builds the branch's latest commit at once and deploys it to the linked services with Auto-Deploy on; also the Builds tab's empty-state button",
  },
  "buildSources.buildSpecificCommit": {
    message: "Compilar un commit concreto",
    description: "Manual Build menu (w2/m862, Render's Manual Build on a git Build Source): the entry, and the title of its dialog, that builds a chosen commit",
  },
  "buildSources.clearCacheAndBuild": {
    message: "Limpiar la caché de compilación y compilar",
    description: "Manual Build menu (w2/m862, Render's Manual Build on a git Build Source): the entry, and the title of its dialog, that builds the latest commit without the build cache",
  },
  "buildSources.buildCommitDescription": {
    message: "Elige un commit de cualquier rama. Luego elige los servicios vinculados en los que desplegarlo.",
    description: "Build a specific commit dialog (w2/m862, Render's): the commit step's description",
  },
  "buildSources.buildCommitClearCache": {
    message: "Limpiar caché de compilación",
    description: "Build a specific commit dialog (w2/m862, Render's): the checkbox that builds the chosen commit without the build cache",
  },
  "buildSources.buildNext": {
    message: "Siguiente",
    description: "Build a specific commit dialog (w2/m862, Render's): the button from the commit step to the linked services step",
  },
  "buildSources.buildBack": {
    message: "Atrás",
    description: "Build a specific commit dialog (w2/m862, Render's): the button from the linked services step back to the commit step",
  },
  "buildSources.buildCommitServicesDescription": {
    message: "bex compila una vez el commit {commit} de {name} y luego lo despliega en cada servicio que selecciones.",
    description: "Build a specific commit dialog (w2/m862, Render's): the linked services step's description; {commit} is the chosen commit's short SHA, shown as code, and {name} the Build Source's name, shown in bold",
  },
  "buildSources.clearCacheServicesDescription": {
    message: "bex limpia la caché de compilación, compila una vez el último commit de {name} y luego lo despliega en cada servicio que selecciones.",
    description: "Clear build cache & build dialog (w2/m862, Render's): the dialog's description; {name} is the Build Source's name, shown in bold",
  },
  "buildSources.buildAndDeploySubmit_one": {
    message: "Compilar y desplegar en {count} servicio",
    description: "Build a specific commit and Clear build cache & build dialogs (w2/m862, Render's): the submit button, counting the selected services the build deploys to",
  },
  "buildSources.buildAndDeploySubmit_many": {
    message: "Compilar y desplegar en {count} de servicios",
    description: "Build a specific commit and Clear build cache & build dialogs (w2/m862, Render's): the submit button, counting the selected services the build deploys to",
  },
  "buildSources.buildAndDeploySubmit_other": {
    message: "Compilar y desplegar en {count} servicios",
    description: "Build a specific commit and Clear build cache & build dialogs (w2/m862, Render's): the submit button, counting the selected services the build deploys to",
  },
  "buildSources.buildCommitSubmit": {
    message: "Compilar commit",
    description: "Build a specific commit dialog (w2/m862, Render's): the submit button when no service is selected: the commit builds and deploys nowhere",
  },
  "buildSources.buildSubmit": {
    message: "Compilar",
    description: "Clear build cache & build dialog (w2/m862, Render's): the submit button when no service is selected: the build deploys nowhere",
  },
  "buildSources.buildSubmittingBuild": {
    message: "Iniciando compilación",
    description: "Build a specific commit and Clear build cache & build dialogs (w2/m862, Render's): the submit button while a build that deploys nowhere is starting",
  },
  "buildSources.commitsTitle": {
    message: "Commits",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): the section's heading",
  },
  "buildSources.commitsSearchPlaceholder": {
    message: "Buscar commits…",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): the search box's placeholder and accessible name",
  },
  "buildSources.commitsLoading": {
    message: "Cargando commits",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): accessible name of the loading frame",
  },
  "buildSources.commitsLoadErrorTitle": {
    message: "No se pudieron cargar los commits",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): title when the commits could not be read",
  },
  "buildSources.commitsLoadErrorBody": {
    message: "Algo salió mal. Inténtalo de nuevo.",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): body when the read failed on the way to bex",
  },
  "buildSources.commitsProviderErrorBody": {
    message: "No se pudieron obtener los commits de {branch} de tu proveedor de Git. Inténtalo de nuevo.",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): body when the git provider gave no commits; {branch} is the source's branch",
  },
  "buildSources.commitsEmptyTitle": {
    message: "No se encontraron commits",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): title when the branch has no commits",
  },
  "buildSources.commitsEmptyBody": {
    message: "Los commits recientes de {branch} aparecerán aquí.",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): body when the branch has no commits; {branch} is the source's branch",
  },
  "buildSources.linkedTitle": {
    message: "Servicios vinculados",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): the section's heading",
  },
  "buildSources.linkedSearchPlaceholder": {
    message: "Buscar servicios…",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): the search box's placeholder and accessible name; it searches the services' names and triggers",
  },
  "buildSources.linkedColService": {
    message: "Servicio",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): column heading: the service the build deployed to",
  },
  "buildSources.linkedColTrigger": {
    message: "Disparador",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): column heading: what triggered the deploy",
  },
  "buildSources.linkedColDeployed": {
    message: "Desplegado",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): column heading: when the deploy was triggered",
  },
  "buildSources.linkedEmptyTitle": {
    message: "Sin servicios vinculados",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): title when no service has deployed the build",
  },
  "buildSources.linkedEmptyBody": {
    message: "Los servicios que desplieguen esta compilación aparecerán aquí.",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): body when no service has deployed the build",
  },
  "buildSources.linkedTriggerManual": {
    message: "Manual",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy a person started from the dashboard",
  },
  "buildSources.linkedTriggerAutoDeploy": {
    message: "Despliegue automático",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy a new commit started (the Auto-Deploy setting's name)",
  },
  "buildSources.linkedTriggerApi": {
    message: "API",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy started through the API when its client is unknown (keep API as is)",
  },
  "buildSources.linkedTriggerDeployHook": {
    message: "Deploy Hook",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy the service's deploy hook started",
  },
  "buildSources.linkedTriggerFirstDeploy": {
    message: "Primer despliegue",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a service's first deploy",
  },
  "buildSources.linkedTriggerRollback": {
    message: "Reversión",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a rollback",
  },
  "buildSources.linkedTriggerEnvUpdated": {
    message: "Entorno actualizado",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy an environment change started",
  },
  "buildSources.linkedTriggerConfigUpdated": {
    message: "Configuración actualizada",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy a settings change started",
  },
  "buildSources.linkedTriggerMaintenance": {
    message: "Mantenimiento",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy the platform started for maintenance",
  },
  "buildSources.linkedTriggerBlueprint": {
    message: "Blueprint",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy a Blueprint sync started",
  },
  "buildSources.linkedTriggerResumed": {
    message: "Reanudado",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy resuming a suspended service started",
  },
  "buildSources.deployNoBuilds": {
    message: "Esta fuente de compilación no tiene compilaciones para desplegar.",
    description: "Build Source Services tab row menu (w35/m1082, Render's bce): tooltip when the source has no builds yet",
  },
  "buildSources.deployLatestInProgress": {
    message: "La última compilación aún está en curso.",
    description: "Build Source Services tab row menu (w35/m1082, Render's xce): tooltip on Deploy latest build while the newest build is still running",
  },
  "buildSources.deployLatestUnavailable": {
    message: "No se puede desplegar la última compilación. Despliega una compilación específica en su lugar.",
    description: "Build Source Services tab row menu (w35/m1082, Render's xce): tooltip on Deploy latest build when the newest build failed or was canceled",
  },
  "buildSources.deployBuildToServiceBody": {
    message: "Despliega una compilación específica en {name}.",
    description: "Build Source Services tab Deploy a specific build dialog (w35/m1082, Render's xle): description naming the target service {name}",
  },
  "buildSources.deployingBuildToast": {
    message: "Desplegando la compilación en {name}.",
    description: "Build Source Services tab row menu (w35/m1082, Render's nue): success toast after deploying a build to {name}",
  },
  "buildSources.deployingBuildView": {
    message: "Ver despliegue",
    description: "Build Source Services tab row menu (w35/m1082, Render's nue): action button on the deployingBuildToast opening the new deploy",
  },
};

export default esBuildSources;

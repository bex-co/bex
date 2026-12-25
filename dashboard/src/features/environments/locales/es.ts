const esEnvironments: Record<string, string> = {
  "environments.heading": "Entornos",
  "environments.selectorLabel": "Entorno seleccionado",
  "environments.newButton": "Nuevo entorno",
  "environments.emptyBody":
    "Aún no hay entornos. Crea uno (p. ej., staging o production) para agrupar los recursos de este proyecto.",
  "environments.errorBody":
    "Algo salió mal al cargar los entornos. Inténtalo de nuevo en unos instantes.",
  "environments.refreshErrorBody":
    "No se pudieron actualizar los entornos. Se muestran los últimos datos cargados.",
  "environments.resourceCount_one": "{count} recurso",
  "environments.resourceCount_many": "{count} de recursos",
  "environments.resourceCount_other": "{count} recursos",
  "environments.moreActions": "Más acciones",
  "environments.cardEmpty": "Aún no hay recursos en este entorno.",
  "environments.createTitle": "Nuevo entorno",
  "environments.createDescription":
    "Agrupa un subconjunto de los recursos de este proyecto bajo un nombre, como staging o production.",
  "environments.fieldName": "Nombre",
  "environments.fieldNamePlaceholder": "staging",
  "environments.cancel": "Cancelar",
  "environments.createSubmit": "Crear entorno",
  "environments.createSuccess": "Entorno “{name}” creado.",
  "environments.createRefreshFailed":
    "Entorno “{name}” creado, pero no se pudo actualizar la lista. Inténtalo de nuevo o recarga para verlo.",
  "environments.createError": "No se pudo crear el entorno “{name}”.",
  "environments.deleteSuccess": "Entorno {name} eliminado correctamente.",
  "environments.deleteRefreshFailed":
    "Entorno “{name}” eliminado, pero no se pudo actualizar la lista. Inténtalo de nuevo o recarga para actualizarla.",
  "environments.moveServicesTitle": "Mover servicios",
  "environments.moveServicesDescription":
    "Mover los siguientes servicios a mi entorno {environment}.",
  "environments.moveServicesLabel": "Servicios",
  "environments.moveServicesSearch": "Busca servicios para mover…",
  "environments.moveServicesUngroupedHeading": "Servicios sin agrupar",
  "environments.moveServicesFrom": "De {project} / {environment}",
  "environments.moveServicesUngrouped": "Sin agrupar",
  "environments.moveServicesNone": "No hay servicios disponibles",
  "environments.moveServicesNoMatch":
    "No hay servicios que coincidan con “{query}”",
  "environments.moveServicesRemove": "Quitar {name}",
  "environments.moveServicesUnavailable":
    "Algunos recursos no se pudieron cargar, por lo que no se pueden mover ahora.",
  "environments.moveServicesSubmit": "Mover servicio",
  "environments.moveServicesSubmitCount_one": "Mover {count} servicio",
  "environments.moveServicesSubmitCount_other": "Mover {count} servicios",
  "environments.moveServicesSubmitCount_many": "Mover {count} de servicios",
  "environments.moveErrorTitle": "Se produjo un error.",
  "environments.moveError": "Error: {message}",
  "environments.moveRefused": "{name}: {reason}",
  "environments.moveFailed_one":
    "No se pudo mover el servicio. Inténtalo de nuevo en un momento. ¡Lo sentimos!",
  "environments.moveFailed_other":
    "No se pudieron mover los servicios. Inténtalo de nuevo en un momento. ¡Lo sentimos!",
  "environments.moveFailed_many":
    "No se pudieron mover los servicios. Inténtalo de nuevo en un momento. ¡Lo sentimos!",
  "environments.moveNeedsAdmin":
    "Solo un administrador puede sacarlo de {environment}.",
  "environments.moveRefreshFailed":
    "No se pudo actualizar dónde están ahora los servicios. Inténtalo de nuevo o recarga antes de volver a moverlos.",
  "environments.movedServiceInto":
    "{name} se movió al entorno {environment} de {project}.",
  "environments.movedServicesInto_one":
    "Se movió {count} servicio al entorno {environment} de {project}.",
  "environments.movedServicesInto_other":
    "Se movieron {count} servicios al entorno {environment} de {project}.",
  "environments.movedServicesInto_many":
    "Se movieron {count} de servicios al entorno {environment} de {project}.",
  "environments.movedServiceOut": "{name} se sacó de {project}.",
  "environments.movedServicesOut_one": "Se sacó {count} servicio de {project}.",
  "environments.movedServicesOut_other":
    "Se sacaron {count} servicios de {project}.",
  "environments.movedServicesOut_many":
    "Se sacaron {count} de servicios de {project}.",
  "environments.settingsAction": "Toda la configuración",
  "environments.protectedBadge": "Protegido",
  "environments.ipAllowListLabel": "Restricciones de IP de entrada",
  "environments.ipAllowListHint":
    "Solo los rangos CIDR de la lista pueden acceder a los servicios públicos, los Static Sites y los almacenes de datos de este entorno. Además, el origen debe cumplir las reglas de IP propias de cada recurso.",
  "environments.ipAllowListOpen":
    "Sin reglas: los miembros públicos de este entorno DENEGARÁN todo el tráfico. Añade 0.0.0.0/0 y ::/0 para permitirlo todo.",
  "environments.ipAllowListRemove": "Quitar {cidr}",
  "environments.ipAllowListRuleCIDR": "Bloque CIDR de la regla {number}",
  "environments.ipAllowListRuleDescription": "Descripción de la regla {number}",
  "environments.ipAllowListNewCIDR": "Nuevo bloque CIDR",
  "environments.ipAllowListNewDescription": "Descripción de la nueva regla",
  "environments.ipAllowListDescriptionPlaceholder": "Descripción (opcional)",
  "environments.ipAllowListScalePlanOnly":
    "Las reglas de IP de entrada para entornos requieren el plan Scale o superior. Las reglas ya definidas siguen aplicándose y se pueden restablecer.",
  "environments.ipAllowListResetAllowAll": "Restablecer para permitir todo",
  "environments.ipAllowListInvalid":
    "Introduce bloques CIDR IPv4 o IPv6 válidos y únicos.",
  "environments.ipAllowListAdd": "Añadir origen",
  "environments.resourceCountLoading": "Contando…",
  "environments.resourceCountUnknown": "Recuento no disponible",
  "environments.resourcesUnavailable":
    "Algunos recursos no se pudieron cargar, por lo que este entorno puede estar incompleto o desactualizado.",
  "environments.resourcesLoading": "Cargando recursos…",
  "environments.assignmentTitle": "Proyecto",
  "environments.assignmentProject": "Proyecto",
  "environments.assignmentProjectNone": "Sin proyecto",
  "environments.assignmentEnvironment": "Entorno",
  "environments.assignmentEnvironmentNone": "Sin entorno",
  "environments.assignmentSelectedLoading": "Cargando…",
  "environments.assignmentSelectedUnavailable":
    "Seleccionado (nombre no disponible)",
  "environments.assignmentReadError":
    "No se pudieron cargar los proyectos o entornos. Inténtalo de nuevo; tu selección se conserva.",
  "environments.assignmentHint":
    "Al crear un recurso, seleccionar un proyecto filtra sus entornos. Elige un entorno para añadir el recurso a ese proyecto. Si dejas seleccionado Sin entorno, el recurso se crea fuera de cualquier proyecto. Si el proyecto aún no tiene entornos, crea uno primero desde la página del proyecto.",
  "environments.protectedPlacementAdminOnly":
    "Solo un administrador puede crear recursos en un entorno protegido o moverlos hacia dentro o fuera de él.",
  "environments.moveLinkedEnvGroups":
    "No se puede mover un servicio con grupos de entorno vinculados. Considera crear un servicio nuevo en su lugar.",
  "environments.envGroupMoveLinkedServices":
    "No se puede mover el grupo de entorno porque tiene servicios vinculados en este entorno. Considera clonar el grupo de entorno en el entorno en su lugar.",
  "environments.protectedOptionAdminOnly":
    "{environment} (solo administradores)",
  "environments.assignmentDescription":
    "Agrégalo a un proyecto y un entorno al crearlo.",
  "environments.assignmentNoEnvironments":
    "Este proyecto aún no tiene entornos. Crea uno primero desde la página del proyecto.",
  "environments.assignmentPickEnvironment":
    "Elige un entorno para añadir el recurso a este proyecto. Con «Sin entorno», se crea fuera de cualquier proyecto.",
  "environments.assignmentEnvironmentPickProject": "Elige primero un proyecto",
  "environments.protectedDescription": "Entorno protegido",
  "environments.emptyTitle": "{name} está vacío",
  "environments.emptyBodyCreate":
    "Pon en marcha tu entorno creando un servicio nuevo.",
  "environments.emptyBodyCreateOrMove":
    "Pon en marcha tu entorno creando un servicio nuevo o moviendo uno existente.",
  "environments.createNewService": "Crear servicio nuevo",
  "environments.moveExistingServices": "Mover servicios existentes",
  "environments.noEnvGroups": "Este entorno no tiene grupos de entorno.",
  "environments.settingsPageTitle": "Configuración del entorno",
  "environments.settingsNavigation":
    "Secciones de la configuración del entorno",
  "environments.settingsEdit": "Editar",
  "environments.settingsCardSave": "Guardar",
  "environments.settingsUpdateError":
    "Se produjo un error al actualizar el entorno. Inténtalo de nuevo.",
  "environments.nameCardTitle": "Nombre",
  "environments.nameCardDescription": "Un nombre único para tu entorno",
  "environments.nameFieldLabel": "Nombre del entorno",
  "environments.nameRequired": "El nombre del entorno es obligatorio",
  "environments.nameInUse": "Otro entorno de este proyecto ya usa este nombre",
  "environments.permissionsCardTitle": "Permisos",
  "environments.permissionsDefaultBody":
    "De forma predeterminada, todos los miembros del equipo pueden eliminar y suspender recursos, mover servicios y administrar la red de las bases de datos.",
  "environments.permissionsProtectedBody":
    "Si se marca como {protectedEnvironment}, solo los administradores pueden eliminar y suspender recursos, mover servicios y administrar la red de las bases de datos.",
  "environments.permissionsProtectedLink": "entorno protegido",
  "environments.permissionsLegend": "Permisos del entorno",
  "environments.permissionsDefault": "Predeterminado",
  "environments.permissionsDefaultHint": "Para staging y desarrollo",
  "environments.permissionsProtected": "Protegido",
  "environments.permissionsProtectedHint": "Ideal para producción",
  "environments.removeRestrictionsTitle": "Quitar restricciones",
  "environments.removeProtectionBody":
    "Quitar las restricciones del entorno {name} permitirá que todos los miembros del equipo realicen acciones destructivas. ¿Seguro que quieres hacerlo?",
  "environments.removeRestrictionsConfirm": "Sí, quitar restricciones",
  "environments.connectionsNavLabel": "Conexiones",
  "environments.connectionsCardTitle": "Conexiones entre entornos",
  "environments.connectionsBody":
    "Impide que el tráfico de la red privada cruce el límite del entorno, sin dejar de permitir el tráfico entre los servicios de este entorno.",
  "environments.connectionsBodyOutside":
    "Los servicios de este entorno no podrán comunicarse con servicios de bex fuera de él.",
  "environments.connectionsLegend": "Conexiones entre entornos",
  "environments.connectionsAllowed": "Permitidas",
  "environments.connectionsAllowedHint": "Predeterminado para entornos nuevos",
  "environments.connectionsBlocked": "Bloqueadas",
  "environments.connectionsBlockedHint":
    "Recomendado para entornos de producción",
  "environments.connectionsPaywall":
    "Mejora al plan {plan} para bloquear las conexiones entre entornos.",
  "environments.permissionsPaywall":
    "Los entornos protegidos y la colaboración en equipo están disponibles en el plan {plan}.",
  "environments.upgrade": "Mejorar plan",
  "environments.isolateTitle": "Restringir conexiones",
  "environments.isolateDescription":
    "Confirma que quieres aislar las conexiones de {environment}",
  "environments.isolateRestrictBody":
    "Bloquea el tráfico de la red privada hacia y desde tus servicios de bex fuera de este entorno. Esto puede interrumpir los servicios que dependen del tráfico entre entornos.",
  "environments.isolateRestrictRestart":
    "Las conexiones de red ya abiertas no se verán afectadas. Reinicia los servicios de este entorno para asegurarte de que se cierren todas las conexiones existentes.",
  "environments.isolateRemoveBody":
    "El tráfico de la red privada hacia y desde tus servicios de bex fuera de este entorno dejará de estar bloqueado.",
  "environments.isolateQuestion": "¿Seguro que quieres hacerlo?",
  "environments.isolationBlockedToast":
    "Conexiones entre entornos bloqueadas para {name}.",
  "environments.isolationAllowedToast":
    "Conexiones entre entornos permitidas para {name}.",
  "environments.menuBlockConnections": "Bloquear conexiones entre entornos",
  "environments.menuBlockConnectionsHint":
    "Impide que el tráfico de la red privada cruce el límite del entorno.",
  "environments.menuUpgradeToUnlock": "{upgrade} para desbloquear esta función",
  "environments.envGroupsCardTitle": "Grupos de entorno",
  "environments.envGroupsNew": "Nuevo grupo de entorno",
  "environments.envGroupsSearch": "Buscar grupos de entorno",
  "environments.envGroupsNone": "No se encontraron grupos de entorno",
  "environments.networkingCardTitle": "Redes",
  "environments.ipAllowListMoveUp": "Subir {cidr}",
  "environments.ipAllowListMoveDown": "Bajar {cidr}",
  "environments.ipAllowListAllowsAll": "Abierto a todas las IP de origen",
  "environments.ipAllowListSaved":
    "Reglas de IP de entrada de {name} guardadas.",
  "environments.deleteCardTitle": "Eliminar entorno",
  "environments.deleteCardDescription":
    "Este entorno, incluidos sus servicios, se eliminará de forma permanente. Esta acción no se puede deshacer.",
  "environments.deleteLastEnvironment":
    "Este entorno no se puede eliminar porque los proyectos necesitan al menos un entorno. Considera eliminar el {project} en su lugar.",
  "environments.deleteLastEnvironmentProject": "proyecto",
  "environments.deleteButton": "Eliminar entorno",
  "environments.deleteDialogBody":
    "Este entorno se eliminará de forma permanente, junto con todos sus servicios. Para conservar algún servicio, sácalo primero del entorno.",
  "environments.deleteDialogEnvGroupsKept":
    "Sus grupos de entorno se conservan pero quedan sin asignar: dejan de pertenecer a este entorno o proyecto y permanecen en Grupos de entorno.",
  "environments.deleteFailed":
    "No se pudo eliminar el entorno. Inténtalo de nuevo en un momento. ¡Lo sentimos!",
  "environments.deleteLastEnvironmentRefused":
    "No se puede eliminar el último entorno de un proyecto. Aún puedes eliminar el proyecto completo.",
  "environments.deleteDefaultSandboxGroupRefused":
    "Este entorno contiene el grupo de sandbox predeterminado. Primero establece otro grupo como predeterminado.",
  "environments.deleteCardDenied": "Eliminación del entorno",
  "environments.protectedDeleteAdminOnly":
    "Solo un administrador puede eliminar un entorno protegido o uno con aislamiento de red o reglas de IP de entrada.",
  "environments.newMenuTrigger": "Nuevo",
  "environments.newMenuCreateNew": "Crear nuevo",
  "environments.newMenuEnvGroup": "Grupo de entorno",
  "environments.serviceLimitTitle": "Crea más servicios con un plan Pro",
  "environments.serviceLimitBody":
    "Mejora tu plan para crear servicios ilimitados y tener todas las funciones del plan Pro.",
  "environments.noEnvGroupsBody":
    "Los grupos de entorno son colecciones de variables de entorno y archivos secretos que puedes compartir entre varios servicios dentro de {name}.",
  "environments.chooserTitle": "Crear un nuevo {type}",
  "environments.chooserTypeService": "servicio",
  "environments.chooserDescription":
    "Selecciona el tipo de servicio que quieres crear",
  "environments.chooserPageTitle": "Añadir servicio nuevo",
  "environments.chooserCard.static_site.title": "Static Sites",
  "environments.chooserCard.static_site.description":
    "Contenido estático servido desde una CDN global. Ideal para frontends, blogs y sitios de contenido.",
  "environments.chooserCard.web_service.title": "Web Services",
  "environments.chooserCard.web_service.description":
    "Aplicación web dinámica. Ideal para aplicaciones full-stack, servidores de API y backends móviles.",
  "environments.chooserCard.private_service.title": "Private Services",
  "environments.chooserCard.private_service.description":
    "Aplicación web alojada en una red privada, accesible solo desde tus otros servicios de bex.",
  "environments.chooserCard.background_worker.title": "Background Workers",
  "environments.chooserCard.background_worker.description":
    "Servicios de larga duración que procesan tareas asíncronas, normalmente de una cola de trabajos.",
  "environments.chooserCard.background_worker.link": "Nuevo Worker",
  "environments.chooserCard.background_worker.type": "Worker",
  "environments.chooserCard.cron_job.title": "Cron Jobs",
  "environments.chooserCard.cron_job.description":
    "Tareas de corta duración que se ejecutan según una programación periódica.",
  "environments.chooserCard.postgres.title": "Postgres",
  "environments.chooserCard.postgres.description":
    "Almacenamiento de datos relacional. Admite recuperación a un momento dado, réplicas de lectura y alta disponibilidad.",
  "environments.chooserCard.keyvalue.title": "Key Value",
  "environments.chooserCard.keyvalue.description":
    "Almacenamiento administrado compatible con Redis®. Ideal como caché compartida, broker de mensajes o cola de trabajos.",
  "environments.chooserCard.keyvalue.link": "Nuevo Key Value Instance",
  "environments.chooserCard.keyvalue.type": "Key Value Instance",
  "environments.chooserCard.sandbox-group.title": "Grupo de sandbox",
  "environments.chooserCard.sandbox-group.description":
    "Entornos de cómputo aislados y efímeros para ejecutar código no confiable.",
  "environments.movedServiceUngrouped": "Se movió {name} a sin agrupar.",
  "environments.movedServicesUngrouped_one":
    "Se movió {count} servicio a sin agrupar.",
  "environments.movedServicesUngrouped_many":
    "Se movieron {count} servicios a sin agrupar.",
  "environments.movedServicesUngrouped_other":
    "Se movieron {count} servicios a sin agrupar.",
  "environments.movedServiceIntoNewProject":
    "Se movió {name} a un nuevo proyecto, {project}.",
  "environments.movedServicesIntoNewProject_one":
    "Se movió {count} servicio a un nuevo proyecto, {project}.",
  "environments.movedServicesIntoNewProject_many":
    "Se movieron {count} servicios a un nuevo proyecto, {project}.",
  "environments.movedServicesIntoNewProject_other":
    "Se movieron {count} servicios a un nuevo proyecto, {project}.",
  "environments.movedServiceIntoNewEnvironment":
    "Se movió {name} a un nuevo entorno, {environment}.",
  "environments.movedServicesIntoNewEnvironment_one":
    "Se movió {count} servicio a un nuevo entorno, {environment}.",
  "environments.movedServicesIntoNewEnvironment_many":
    "Se movieron {count} servicios a un nuevo entorno, {environment}.",
  "environments.movedServicesIntoNewEnvironment_other":
    "Se movieron {count} servicios a un nuevo entorno, {environment}.",
};

export default esEnvironments;

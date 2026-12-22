import type { TranslationEntry } from "@/i18n";

const esEnvironments: Record<string, TranslationEntry> = {
  "environments.heading": {
    message: "Entornos",
    description: "Section heading above a project page's environments list",
  },
  "environments.selectorLabel": {
    message: "Entorno seleccionado",
    description:
      "Accessible label for the Project overview Environment selector",
  },
  "environments.newButton": {
    message: "Nuevo entorno",
    description: "Button that opens the new-environment dialog",
  },
  "environments.emptyBody": {
    message:
      "Aún no hay entornos. Crea uno (p. ej., staging o production) para agrupar los recursos de este proyecto.",
    description: "Empty state shown when a project has no environments",
  },
  "environments.errorBody": {
    message:
      "Algo salió mal al cargar los entornos. Inténtalo de nuevo en unos instantes.",
    description: "Error state shown when the environments query fails",
  },
  "environments.refreshErrorBody": {
    message:
      "No se pudieron actualizar los entornos. Se muestran los últimos datos cargados.",
    description:
      "Inline notice when a background refresh of environments fails while the previously loaded environments stay on screen",
  },
  "environments.resourceCount_one": {
    message: "{count} recurso",
    description:
      "Count of visible services+databases+key-value instances assigned to an environment, next to its name (singular)",
  },
  "environments.resourceCount_many": {
    message: "{count} de recursos",
    description:
      "Count of visible services+databases+key-value instances assigned to an environment, next to its name (plural)",
  },
  "environments.resourceCount_other": {
    message: "{count} recursos",
    description:
      "Count of visible services+databases+key-value instances assigned to an environment, next to its name (plural)",
  },
  "environments.moreActions": {
    message: "Más acciones",
    description:
      "Accessible label for an environment card's overflow (•••) menu",
  },
  "environments.cardEmpty": {
    message: "Aún no hay recursos en este entorno.",
    description:
      "Shown inside an environment card when it has no assigned resources",
  },
  "environments.createTitle": {
    message: "Nuevo entorno",
    description: "New-environment dialog title",
  },
  "environments.createDescription": {
    message:
      "Agrupa un subconjunto de los recursos de este proyecto bajo un nombre, como staging o production.",
    description: "New-environment dialog description",
  },
  "environments.fieldName": {
    message: "Nombre",
    description: "New-environment dialog name field label",
  },
  "environments.fieldNamePlaceholder": {
    message: "staging",
    description: "New-environment dialog name field placeholder",
  },
  "environments.cancel": {
    message: "Cancelar",
    description: "Cancel button shared by the environment dialogs",
  },
  "environments.createSubmit": {
    message: "Crear entorno",
    description: "New-environment dialog submit button",
  },
  "environments.createSuccess": {
    message: "Entorno “{name}” creado.",
    description: "Toast shown after an environment is created",
  },
  "environments.createRefreshFailed": {
    message:
      "Entorno “{name}” creado, pero no se pudo actualizar la lista. Inténtalo de nuevo o recarga para verlo.",
    description:
      "Warning after the environment was created but re-reading the list failed; creation must not be retried or reported as failed (w4/231)",
  },
  "environments.createError": {
    message: "No se pudo crear el entorno “{name}”.",
    description: "Toast shown when creating an environment fails",
  },
  "environments.deleteSuccess": {
    message: "Entorno {name} eliminado correctamente.",
    description:
      "Toast shown after an environment is deleted (Render's words, w1/m683)",
  },
  "environments.deleteRefreshFailed": {
    message:
      "Entorno “{name}” eliminado, pero no se pudo actualizar la lista. Inténtalo de nuevo o recarga para actualizarla.",
    description:
      "Warning after the environment was deleted but re-reading the list failed; deletion must not be retried or reported as failed (w4/290)",
  },
  "environments.moveServicesTitle": {
    message: "Mover servicios",
    description: "Move Services modal title (Render's words, w1/m685)",
  },
  "environments.moveServicesDescription": {
    message: "Mover los siguientes servicios a mi entorno {environment}.",
    description:
      "Move Services modal description; {environment} = the environment's name as a chip that links to it",
  },
  "environments.moveServicesLabel": {
    message: "Servicios",
    description: "Move Services modal field label",
  },
  "environments.moveServicesSearch": {
    message: "Busca servicios para mover…",
    description: "Placeholder of the Move Services modal's search",
  },
  "environments.moveServicesUngroupedHeading": {
    message: "Servicios sin agrupar",
    description:
      "Move Services modal: heading over the resources that are in no project",
  },
  "environments.moveServicesFrom": {
    message: "De {project} / {environment}",
    description:
      "Tooltip of a resource chosen in the Move Services modal: where it is now",
  },
  "environments.moveServicesUngrouped": {
    message: "Sin agrupar",
    description:
      "Tooltip of a resource chosen in the Move Services modal that is in no project",
  },
  "environments.moveServicesNone": {
    message: "No hay servicios disponibles",
    description: "Move Services modal: nothing is left to choose",
  },
  "environments.moveServicesNoMatch": {
    message: "No hay servicios que coincidan con “{query}”",
    description:
      "Move Services modal: the search matches nothing; {query} = the text searched for",
  },
  "environments.moveServicesRemove": {
    message: "Quitar {name}",
    description:
      "Accessible name of the button that takes a chosen resource back out of the Move Services modal's field",
  },
  "environments.moveServicesUnavailable": {
    message:
      "Algunos recursos no se pudieron cargar, por lo que no se pueden mover ahora.",
    description:
      "Move Services modal: a list it offers resources from failed to load; offers Try again",
  },
  "environments.moveServicesSubmit": {
    message: "Mover servicio",
    description: "Move Services modal button with none or one resource chosen",
  },
  "environments.moveServicesSubmitCount_one": {
    message: "Mover {count} servicio",
    description:
      "Move Services modal button with two or more resources chosen; {count} = how many",
  },
  "environments.moveServicesSubmitCount_other": {
    message: "Mover {count} servicios",
    description:
      "Move Services modal button with two or more resources chosen; {count} = how many",
  },
  "environments.moveServicesSubmitCount_many": {
    message: "Mover {count} de servicios",
    description:
      "Move Services modal button with two or more resources chosen; {count} = how many",
  },
  "environments.moveErrorTitle": {
    message: "Se produjo un error.",
    description: "Move Services modal: title of the error box",
  },
  "environments.moveError": {
    message: "Error: {message}",
    description:
      "Move Services modal: why nothing could be moved, under the error box's title",
  },
  "environments.moveRefused": {
    message: "{name}: {reason}",
    description:
      "Move Services modal: one line per resource that did not move; {name} = the resource, {reason} = why",
  },
  "environments.moveFailed_one": {
    message:
      "No se pudo mover el servicio. Inténtalo de nuevo en un momento. ¡Lo sentimos!",
    description:
      "Why a move failed when bex-api gives no reason (Render's words); the plural is for several resources",
  },
  "environments.moveFailed_other": {
    message:
      "No se pudieron mover los servicios. Inténtalo de nuevo en un momento. ¡Lo sentimos!",
    description:
      "Why a move failed when bex-api gives no reason (Render's words); the plural is for several resources",
  },
  "environments.moveFailed_many": {
    message:
      "No se pudieron mover los servicios. Inténtalo de nuevo en un momento. ¡Lo sentimos!",
    description:
      "Why a move failed when bex-api gives no reason (Render's words); the plural is for several resources",
  },
  "environments.moveNeedsAdmin": {
    message: "Solo un administrador puede sacarlo de {environment}.",
    description:
      "Why a resource could not move: the environment it is in is isolated or restricts inbound IPs, so an admin has to move it out",
  },
  "environments.moveRefreshFailed": {
    message:
      "No se pudo actualizar dónde están ahora los servicios. Inténtalo de nuevo o recarga antes de volver a moverlos.",
    description:
      "Warning after a move whose result could not be read back; its action reads again, it never moves again",
  },
  "environments.movedServiceInto": {
    message: "{name} se movió al entorno {environment} de {project}.",
    description:
      "Toast after one resource moved into an environment; {name} and {project} link to their pages",
  },
  "environments.movedServicesInto_one": {
    message: "Se movió {count} servicio al entorno {environment} de {project}.",
    description:
      "Toast after several resources moved into an environment; {project} links to its page",
  },
  "environments.movedServicesInto_other": {
    message:
      "Se movieron {count} servicios al entorno {environment} de {project}.",
    description:
      "Toast after several resources moved into an environment; {project} links to its page",
  },
  "environments.movedServicesInto_many": {
    message:
      "Se movieron {count} de servicios al entorno {environment} de {project}.",
    description:
      "Toast after several resources moved into an environment; {project} links to its page",
  },
  "environments.movedServiceOut": {
    message: "{name} se sacó de {project}.",
    description:
      "Toast after one resource left its project; {name} and {project} link to their pages",
  },
  "environments.movedServicesOut_one": {
    message: "Se sacó {count} servicio de {project}.",
    description:
      "Toast after several resources left their project; {project} links to its page",
  },
  "environments.movedServicesOut_other": {
    message: "Se sacaron {count} servicios de {project}.",
    description:
      "Toast after several resources left their project; {project} links to its page",
  },
  "environments.movedServicesOut_many": {
    message: "Se sacaron {count} de servicios de {project}.",
    description:
      "Toast after several resources left their project; {project} links to its page",
  },
  "environments.settingsAction": {
    message: "Toda la configuración",
    description: "Environment overflow-menu action opening ACL settings",
  },
  "environments.protectedBadge": {
    message: "Protegido",
    description: "Badge shown beside a protected environment name",
  },
  "environments.ipAllowListLabel": {
    message: "Restricciones de IP de entrada",
    description: "Environment inbound-IP allowlist heading",
  },
  "environments.ipAllowListHint": {
    message:
      "Solo los rangos CIDR de la lista pueden acceder a los servicios públicos, los Static Sites y los almacenes de datos de este entorno. Además, el origen debe cumplir las reglas de IP propias de cada recurso.",
    description: "Environment inbound-IP allowlist explanation",
  },
  "environments.ipAllowListOpen": {
    message:
      "Sin reglas: los miembros públicos de este entorno DENEGARÁN todo el tráfico. Añade 0.0.0.0/0 y ::/0 para permitirlo todo.",
    description: "Empty environment inbound-IP allowlist state (deny-all)",
  },
  "environments.ipAllowListRemove": {
    message: "Quitar {cidr}",
    description: "Accessible label for an inbound-IP rule remove button",
  },
  "environments.ipAllowListRuleCIDR": {
    message: "Bloque CIDR de la regla {number}",
    description: "Accessible label for an existing inbound-IP rule CIDR",
  },
  "environments.ipAllowListRuleDescription": {
    message: "Descripción de la regla {number}",
    description: "Accessible label for an existing inbound-IP rule description",
  },
  "environments.ipAllowListNewCIDR": {
    message: "Nuevo bloque CIDR",
    description: "Accessible label for a new inbound-IP rule CIDR",
  },
  "environments.ipAllowListNewDescription": {
    message: "Descripción de la nueva regla",
    description: "Accessible label for a new inbound-IP rule description",
  },
  "environments.ipAllowListDescriptionPlaceholder": {
    message: "Descripción (opcional)",
    description: "Placeholder for an inbound-IP rule description",
  },
  "environments.ipAllowListScalePlanOnly": {
    message:
      "Las reglas de IP de entrada para entornos requieren el plan Scale o superior. Las reglas ya definidas siguen aplicándose y se pueden restablecer.",
    description:
      "Hint replacing the editable IP rules below the Scale plan (w8/m137)",
  },
  "environments.ipAllowListResetAllowAll": {
    message: "Restablecer para permitir todo",
    description:
      "Button resetting an environment's inbound IP rules to allow-all below the Scale plan (w8/m137)",
  },
  "environments.ipAllowListInvalid": {
    message: "Introduce bloques CIDR IPv4 o IPv6 válidos y únicos.",
    description:
      "Inline validation when an environment allow list block is not a unique, valid CIDR",
  },
  "environments.ipAllowListAdd": {
    message: "Añadir origen",
    description: "Button adding an inbound-IP CIDR rule",
  },
  "environments.resourceCountLoading": {
    message: "Contando…",
    description:
      "Environment card header while its resource lists are still loading, instead of a count",
  },
  "environments.resourceCountUnknown": {
    message: "Recuento no disponible",
    description:
      "Environment card header when a resource list has not answered, instead of a count",
  },
  "environments.resourcesUnavailable": {
    message:
      "Algunos recursos no se pudieron cargar, por lo que este entorno puede estar incompleto o desactualizado.",
    description:
      "Inline alert on a Project environment card when a resource list failed to load; offers Try again",
  },
  "environments.resourcesLoading": {
    message: "Cargando recursos…",
    description:
      "Environment card line while its resource lists are still loading, instead of the empty message",
  },
  "environments.assignmentTitle": {
    message: "Proyecto",
    description: "Shared create-form Project/Environment selector heading",
  },
  "environments.assignmentProject": {
    message: "Proyecto",
    description: "Accessible label for a create-form Project selector",
  },
  "environments.assignmentProjectNone": {
    message: "Sin proyecto",
    description: "Unassigned Project selector option",
  },
  "environments.assignmentEnvironment": {
    message: "Entorno",
    description: "Accessible label for a create-form Environment selector",
  },
  "environments.assignmentEnvironmentNone": {
    message: "Sin entorno",
    description: "Unassigned Environment selector option",
  },
  "environments.assignmentSelectedLoading": {
    message: "Cargando…",
    description:
      "Label for a kept Project/Environment selection while its list is still loading",
  },
  "environments.assignmentSelectedUnavailable": {
    message: "Seleccionado (nombre no disponible)",
    description:
      "Label for a kept Project/Environment selection whose list failed to load",
  },
  "environments.assignmentReadError": {
    message:
      "No se pudieron cargar los proyectos o entornos. Inténtalo de nuevo; tu selección se conserva.",
    description:
      "Inline alert when the create form's Project or Environment list fails to load; the selection is kept",
  },
  "environments.assignmentHint": {
    message:
      "Al crear un recurso, seleccionar un proyecto filtra sus entornos. Elige un entorno para añadir el recurso a ese proyecto. Si dejas seleccionado Sin entorno, el recurso se crea fuera de cualquier proyecto. Si el proyecto aún no tiene entornos, crea uno primero desde la página del proyecto.",
    description: "Shared create-form Environment-assignment hint",
  },
  "environments.protectedPlacementAdminOnly": {
    message:
      "Solo un administrador puede crear recursos en un entorno protegido o moverlos hacia dentro o fuera de él.",
    description:
      "Why a create or move control that targets (or leaves) a protected environment is disabled for a non-admin, and the message for the same server refusal (w3/m281)",
  },
  "environments.moveLinkedEnvGroups": {
    message:
      "No se puede mover un servicio con grupos de entorno vinculados. Considera crear un servicio nuevo en su lugar.",
    description:
      "Render's words for bex-api's refusal to move a service out of an environment while an env group there links it (SERVICE_MOVE_LINKED_ENV_GROUPS, w1/191)",
  },
  "environments.envGroupMoveLinkedServices": {
    message:
      "No se puede mover el grupo de entorno porque tiene servicios vinculados en este entorno. Considera clonar el grupo de entorno en el entorno en su lugar.",
    description:
      "Render's words for bex-api's refusal to move an env group out of its environment while a service there links it (ENV_GROUP_MOVE_LINKED_SERVICES, w1/191)",
  },
  "environments.protectedOptionAdminOnly": {
    message: "{environment} (solo administradores)",
    description:
      "A protected environment in a create or move picker that a non-admin cannot choose ({environment} = its name)",
  },
  "environments.assignmentDescription": {
    message: "Agrégalo a un proyecto y un entorno al crearlo.",
    description: "Shared create-form Project row description",
  },
  "environments.assignmentNoEnvironments": {
    message:
      "Este proyecto aún no tiene entornos. Crea uno primero desde la página del proyecto.",
    description:
      "Shared create-form note when the chosen Project has no Environment to add the resource to",
  },
  "environments.assignmentPickEnvironment": {
    message:
      "Elige un entorno para añadir el recurso a este proyecto. Con «Sin entorno», se crea fuera de cualquier proyecto.",
    description:
      "Shared create-form note when a Project is chosen but No environment is: only an Environment adds the resource to the Project",
  },
  "environments.assignmentEnvironmentPickProject": {
    message: "Elige primero un proyecto",
    description:
      "Shared create-form Environment select while no Project is chosen (it is disabled until one is)",
  },
  "environments.protectedDescription": {
    message: "Entorno protegido",
    description:
      "Line under a protected environment's section heading on the project page (Render's words, w1/m682); also the title of the Web Shell's permission block in a protected environment (w1/253)",
  },
  "environments.emptyTitle": {
    message: "{name} está vacío",
    description:
      "Heading of an environment section with no services, Postgres or Key Value; {name} is the environment (Render's words, w1/m682)",
  },
  "environments.emptyBodyCreate": {
    message: "Pon en marcha tu entorno creando un servicio nuevo.",
    description:
      "An empty environment's sentence when the workspace has nothing to move into it (Render's words, w1/m682)",
  },
  "environments.emptyBodyCreateOrMove": {
    message:
      "Pon en marcha tu entorno creando un servicio nuevo o moviendo uno existente.",
    description:
      "An empty environment's sentence when the workspace has resources that could move into it (Render's words, w1/m682)",
  },
  "environments.createNewService": {
    message: "Crear servicio nuevo",
    description:
      "An empty environment's button to the create flow with the project and environment chosen (Render's words, w1/m682)",
  },
  "environments.moveExistingServices": {
    message: "Mover servicios existentes",
    description:
      "An empty environment's button that moves existing resources into it (Render's words, w1/m682)",
  },
  "environments.noEnvGroups": {
    message: "Este entorno no tiene grupos de entorno.",
    description:
      "An environment section's Env Groups view when the environment has none (Render's words, w1/m682)",
  },
  "environments.settingsPageTitle": {
    message: "Configuración del entorno",
    description:
      "Heading of an environment's settings page, /project/<id>/environment/<envId>/settings (Render's words, w1/m683)",
  },
  "environments.settingsNavigation": {
    message: "Secciones de la configuración del entorno",
    description:
      "Accessible name of the environment settings page's section navigation (w1/m683)",
  },
  "environments.settingsEdit": {
    message: "Editar",
    description:
      "Button on an environment settings card that makes its field editable (Render's words, w1/m683)",
  },
  "environments.settingsCardSave": {
    message: "Guardar",
    description:
      "Button that saves an environment settings card's change (Render's words, w1/m683)",
  },
  "environments.settingsUpdateError": {
    message:
      "Se produjo un error al actualizar el entorno. Inténtalo de nuevo.",
    description:
      "Inline error on an environment settings card when the save failed for a reason the server did not name (Render's words, w1/m683)",
  },
  "environments.nameCardTitle": {
    message: "Nombre",
    description:
      "Title of the environment settings page's Name card, and its navigation entry (Render's words, w1/m683)",
  },
  "environments.nameCardDescription": {
    message: "Un nombre único para tu entorno",
    description:
      "Description of the environment settings page's Name card (Render's words, w1/m683)",
  },
  "environments.nameFieldLabel": {
    message: "Nombre del entorno",
    description:
      "Accessible label of the Name card's field (Render's words, w1/m683)",
  },
  "environments.nameRequired": {
    message: "El nombre del entorno es obligatorio",
    description:
      "Error under the Name card's field when it is saved empty (Render's words, w1/m683)",
  },
  "environments.nameInUse": {
    message: "Otro entorno de este proyecto ya usa este nombre",
    description:
      "Error under the Name card's field when another environment of the project has the name (Render's words, w1/m683)",
  },
  "environments.permissionsCardTitle": {
    message: "Permisos",
    description:
      "Title of the environment settings page's Permissions card, and its navigation entry (Render's words, w1/m683)",
  },
  "environments.permissionsDefaultBody": {
    message:
      "De forma predeterminada, todos los miembros del equipo pueden eliminar y suspender recursos, mover servicios y administrar la red de las bases de datos.",
    description:
      "First paragraph of the Permissions card (Render's words, w1/m683)",
  },
  "environments.permissionsProtectedBody": {
    message:
      "Si se marca como {protectedEnvironment}, solo los administradores pueden eliminar y suspender recursos, mover servicios y administrar la red de las bases de datos.",
    description:
      "Second paragraph of the Permissions card; {protectedEnvironment} is a link whose text is environments.permissionsProtectedLink (Render's words, w1/m683)",
  },
  "environments.permissionsProtectedLink": {
    message: "entorno protegido",
    description:
      "Link text inside environments.permissionsProtectedBody, to the projects and environments docs (Render's words, w1/m683)",
  },
  "environments.permissionsLegend": {
    message: "Permisos del entorno",
    description:
      "Accessible name of the Permissions card's Default / Protected choice (Render's words, w1/m683)",
  },
  "environments.permissionsDefault": {
    message: "Predeterminado",
    description:
      "The Permissions card's option for an unprotected environment (Render's words, w1/m683)",
  },
  "environments.permissionsDefaultHint": {
    message: "Para staging y desarrollo",
    description:
      "Line under the Permissions card's Default option (Render's words, w1/m683)",
  },
  "environments.permissionsProtected": {
    message: "Protegido",
    description:
      "The Permissions card's option for a protected environment (Render's words, w1/m683)",
  },
  "environments.permissionsProtectedHint": {
    message: "Ideal para producción",
    description:
      "Line under the Permissions card's Protected option (Render's words, w1/m683)",
  },
  "environments.removeRestrictionsTitle": {
    message: "Quitar restricciones",
    description:
      "Title of the dialog that confirms unprotecting an environment, or allowing its cross-environment connections again (Render's words, w1/m683)",
  },
  "environments.removeProtectionBody": {
    message:
      "Quitar las restricciones del entorno {name} permitirá que todos los miembros del equipo realicen acciones destructivas. ¿Seguro que quieres hacerlo?",
    description:
      "Body of the dialog that confirms unprotecting an environment; {name} is the environment (Render's words, w1/m683)",
  },
  "environments.removeRestrictionsConfirm": {
    message: "Sí, quitar restricciones",
    description:
      "Confirm button that unprotects an environment, or allows its cross-environment connections again (Render's words, w1/m683)",
  },
  "environments.connectionsNavLabel": {
    message: "Conexiones",
    description:
      "Navigation entry of the environment settings page's Cross-Environment Connections card (Render's words, w1/m683)",
  },
  "environments.connectionsCardTitle": {
    message: "Conexiones entre entornos",
    description:
      "Title of the environment settings page's connections card (Render's words, w1/m683)",
  },
  "environments.connectionsBody": {
    message:
      "Impide que el tráfico de la red privada cruce el límite del entorno, sin dejar de permitir el tráfico entre los servicios de este entorno.",
    description:
      "First paragraph of the Cross-Environment Connections card (Render's words, w1/m683)",
  },
  "environments.connectionsBodyOutside": {
    message:
      "Los servicios de este entorno no podrán comunicarse con servicios de bex fuera de él.",
    description:
      "Second paragraph of the Cross-Environment Connections card (Render's words, with bex for Render, w1/m683)",
  },
  "environments.connectionsLegend": {
    message: "Conexiones entre entornos",
    description:
      "Accessible name of the Cross-Environment Connections card's Allowed / Blocked choice (w1/m683)",
  },
  "environments.connectionsAllowed": {
    message: "Permitidas",
    description:
      "The Cross-Environment Connections card's option for an environment whose private traffic may cross its boundary (Render's words, w1/m683)",
  },
  "environments.connectionsAllowedHint": {
    message: "Predeterminado para entornos nuevos",
    description:
      "Line under the Cross-Environment Connections card's Allowed option (Render's words, w1/m683)",
  },
  "environments.connectionsBlocked": {
    message: "Bloqueadas",
    description:
      "The Cross-Environment Connections card's option for an isolated environment (Render's words, w1/m683)",
  },
  "environments.connectionsBlockedHint": {
    message: "Recomendado para entornos de producción",
    description:
      "Line under the Cross-Environment Connections card's Blocked option (Render's words, w1/m683)",
  },
  "environments.connectionsPaywall": {
    message:
      "Mejora al plan {plan} para bloquear las conexiones entre entornos.",
    description:
      "Notice on the Cross-Environment Connections card below Pro; {plan} is the Pro plan's name (Render's words, w1/m683)",
  },
  "environments.permissionsPaywall": {
    message:
      "Los entornos protegidos y la colaboración en equipo están disponibles en el plan {plan}.",
    description:
      "Notice on the Permissions card below Pro, unless the environment is already protected; {plan} is the Pro plan's name (Render's words, w41/m3)",
  },
  "environments.upgrade": {
    message: "Mejorar plan",
    description:
      "Button or link that opens Render's plan page from an environment's plan gate (Render's words, w1/m683, w3/m708)",
  },
  "environments.isolateTitle": {
    message: "Restringir conexiones",
    description:
      "Title of the dialog that confirms blocking an environment's cross-environment connections, and its confirm button (Render's words, w1/m683)",
  },
  "environments.isolateDescription": {
    message: "Confirma que quieres aislar las conexiones de {environment}",
    description:
      "Description of the dialog that confirms blocking or allowing an environment's cross-environment connections; {environment} is <project> / <environment> (Render's words, w1/m683)",
  },
  "environments.isolateRestrictBody": {
    message:
      "Bloquea el tráfico de la red privada hacia y desde tus servicios de bex fuera de este entorno. Esto puede interrumpir los servicios que dependen del tráfico entre entornos.",
    description:
      "First paragraph of the dialog that confirms blocking cross-environment connections (Render's words, with bex for Render, w1/m683)",
  },
  "environments.isolateRestrictRestart": {
    message:
      "Las conexiones de red ya abiertas no se verán afectadas. Reinicia los servicios de este entorno para asegurarte de que se cierren todas las conexiones existentes.",
    description:
      "Second paragraph of the dialog that confirms blocking cross-environment connections (Render's words, w1/m683)",
  },
  "environments.isolateRemoveBody": {
    message:
      "El tráfico de la red privada hacia y desde tus servicios de bex fuera de este entorno dejará de estar bloqueado.",
    description:
      "Body of the dialog that confirms allowing cross-environment connections again (Render's words, with bex for Render, w1/m683)",
  },
  "environments.isolateQuestion": {
    message: "¿Seguro que quieres hacerlo?",
    description:
      "Last line of the dialog that confirms blocking or allowing cross-environment connections (Render's words, w1/m683)",
  },
  "environments.isolationBlockedToast": {
    message: "Conexiones entre entornos bloqueadas para {name}.",
    description:
      "Toast after the section menu's toggle blocks an environment's cross-environment connections (Render's words, w1/m683)",
  },
  "environments.isolationAllowedToast": {
    message: "Conexiones entre entornos permitidas para {name}.",
    description:
      "Toast after the section menu's toggle allows an environment's cross-environment connections again (Render's words, w1/m683)",
  },
  "environments.menuBlockConnections": {
    message: "Bloquear conexiones entre entornos",
    description:
      "The environment section's ••• menu toggle that isolates the environment (Render's words, w1/m683)",
  },
  "environments.menuBlockConnectionsHint": {
    message:
      "Impide que el tráfico de la red privada cruce el límite del entorno.",
    description:
      "Line under the ••• menu's Block cross-environment connections toggle (Render's words, w1/m683)",
  },
  "environments.menuUpgradeToUnlock": {
    message: "{upgrade} para desbloquear esta función",
    description:
      "The ••• menu's plan gate on Block cross-environment connections below Pro; {upgrade} is a link whose text is environments.upgrade (Render's words, w1/m683)",
  },
  "environments.envGroupsCardTitle": {
    message: "Grupos de entorno",
    description:
      "Title of the environment settings page's Environment Groups card, and its navigation entry (Render's words, w1/m683)",
  },
  "environments.envGroupsNew": {
    message: "Nuevo grupo de entorno",
    description:
      "Button on the Environment Groups card that creates an env group in the environment (Render's words, w1/m683)",
  },
  "environments.envGroupsSearch": {
    message: "Buscar grupos de entorno",
    description:
      "Placeholder and accessible name of the Environment Groups card's search (Render's words, w1/m683)",
  },
  "environments.envGroupsNone": {
    message: "No se encontraron grupos de entorno",
    description:
      "The Environment Groups card when the environment has no env groups (Render's words, w1/m683)",
  },
  "environments.networkingCardTitle": {
    message: "Redes",
    description:
      "Title of the environment settings page's Networking card (inbound IP rules), and its navigation entry (Render's words, w1/m683)",
  },
  "environments.ipAllowListMoveUp": {
    message: "Subir {cidr}",
    description:
      "Accessible name of an environment IP rule's move-up button; {cidr} is the rule's CIDR block",
  },
  "environments.ipAllowListMoveDown": {
    message: "Bajar {cidr}",
    description:
      "Accessible name of an environment IP rule's move-down button; {cidr} is the rule's CIDR block",
  },
  "environments.ipAllowListAllowsAll": {
    message: "Abierto a todas las IP de origen",
    description:
      "The Networking card below Scale when the environment's rules are the allow-all pair",
  },
  "environments.ipAllowListSaved": {
    message: "Reglas de IP de entrada de {name} guardadas.",
    description:
      "Toast after the Networking card saves an environment's inbound IP rules",
  },
  "environments.deleteCardTitle": {
    message: "Eliminar entorno",
    description:
      "Title of the environment settings page's delete card, and its navigation entry (Render's words, w1/m683)",
  },
  "environments.deleteCardDescription": {
    message:
      "Este entorno, incluidos sus servicios, se eliminará de forma permanente. Esta acción no se puede deshacer.",
    description:
      "Description of the Delete Environment card (Render's words, w1/m683)",
  },
  "environments.deleteLastEnvironment": {
    message:
      "Este entorno no se puede eliminar porque los proyectos necesitan al menos un entorno. Considera eliminar el {project} en su lugar.",
    description:
      "Notice on the Delete Environment card for a project's only environment; {project} is a link whose text is environments.deleteLastEnvironmentProject (Render's words, w1/m683)",
  },
  "environments.deleteLastEnvironmentProject": {
    message: "proyecto",
    description:
      "Link text inside environments.deleteLastEnvironment, to the project's settings (Render's words, w1/m683)",
  },
  "environments.deleteButton": {
    message: "Eliminar entorno",
    description:
      "The Delete Environment card's button, the confirmation dialog's title and its confirm button (Render's words, w1/m683)",
  },
  "environments.deleteDialogBody": {
    message:
      "Este entorno se eliminará de forma permanente, junto con todos sus servicios. Para conservar algún servicio, sácalo primero del entorno.",
    description:
      "Body of the dialog that confirms deleting an environment (Render's words, w1/m683)",
  },
  "environments.deleteDialogEnvGroupsKept": {
    message:
      "Sus grupos de entorno se conservan pero quedan sin asignar: dejan de pertenecer a este entorno o proyecto y permanecen en Grupos de entorno.",
    description:
      "Added to the delete dialog's body when the environment holds env groups, which bex keeps (w1/m683)",
  },
  "environments.deleteFailed": {
    message:
      "No se pudo eliminar el entorno. Inténtalo de nuevo en un momento. ¡Lo sentimos!",
    description:
      "Error in the delete dialog when the delete failed for a reason the server did not name (Render's words, w1/m683)",
  },
  "environments.deleteLastEnvironmentRefused": {
    message:
      "No se puede eliminar el último entorno de un proyecto. Aún puedes eliminar el proyecto completo.",
    description:
      "Error in the delete dialog when bex-api refuses deleting a project's only environment (LAST_ENVIRONMENT), as after another tab deleted its other one (Render's words, w1/181)",
  },
  "environments.deleteDefaultSandboxGroupRefused": {
    message:
      "Este entorno contiene el grupo de sandbox predeterminado. Primero establece otro grupo como predeterminado.",
    description:
      "Error in the delete dialog when bex-api refuses deleting an environment that contains the workspace's default sandbox group (default_sandbox_group_not_deletable; Render's words, w22/030)",
  },
  "environments.deleteCardDenied": {
    message: "Eliminación del entorno",
    description:
      "Title of the card that replaces Delete Environment for a member who may not delete the environment (Render's words, w1/m683)",
  },
  "environments.protectedDeleteAdminOnly": {
    message:
      "Solo un administrador puede eliminar un entorno protegido o uno con aislamiento de red o reglas de IP de entrada.",
    description:
      "Why a non-Admin cannot delete an environment that is protected, isolated or has inbound IP rules (w1/m683)",
  },
  "environments.newMenuTrigger": {
    message: "Nuevo",
    description:
      "The full-width row under an environment section's resource table that opens Render's New menu (Render's words, w1/m684)",
  },
  "environments.newMenuCreateNew": {
    message: "Crear nuevo",
    description:
      "Header over the create items of an environment section's New menu (Render's words, w1/m684)",
  },
  "environments.newMenuEnvGroup": {
    message: "Grupo de entorno",
    description:
      "An environment section's New menu item that opens the New Environment Group page in that environment (Render's words, w1/m684)",
  },
  "environments.serviceLimitTitle": {
    message: "Crea más servicios con un plan Pro",
    description:
      "Title of the paywall an environment's New row opens at the plan's services per workspace (Render's words, w1/m684)",
  },
  "environments.serviceLimitBody": {
    message:
      "Mejora tu plan para crear servicios ilimitados y tener todas las funciones del plan Pro.",
    description:
      "Body of the services-per-workspace paywall (Render's words, naming bex's Pro plan, w1/m684)",
  },
  "environments.noEnvGroupsBody": {
    message:
      "Los grupos de entorno son colecciones de variables de entorno y archivos secretos que puedes compartir entre varios servicios dentro de {name}.",
    description:
      "Under an environment's 'This environment has no env groups.'; {name} is the environment, drawn in bold (Render's words, w1/m684)",
  },
  "environments.chooserTitle": {
    message: "Crear un nuevo {type}",
    description:
      "Heading of an environment's service-type chooser; {type} is 'Service' or the type under the pointer (Render's words, w1/m684)",
  },
  "environments.chooserTypeService": {
    message: "servicio",
    description:
      "The chooser heading's {type} before the pointer is on a type (Render's words, w1/m684)",
  },
  "environments.chooserDescription": {
    message: "Selecciona el tipo de servicio que quieres crear",
    description:
      "Line under the service-type chooser's heading (Render's words, w1/m684)",
  },
  "environments.chooserPageTitle": {
    message: "Añadir servicio nuevo",
    description:
      "The chooser's document title, before ' / <project> / <environment>' (Render's words, w1/m684)",
  },
  "environments.chooserCard.static_site.title": {
    message: "Static Sites",
    description:
      "Title of the chooser's static_site card (Render's words, w1/m684)",
  },
  "environments.chooserCard.static_site.description": {
    message:
      "Contenido estático servido desde una CDN global. Ideal para frontends, blogs y sitios de contenido.",
    description:
      "Description on the chooser's static_site card (Render's words, w1/m684)",
  },
  "environments.chooserCard.web_service.title": {
    message: "Web Services",
    description:
      "Title of the chooser's web_service card (Render's words, w1/m684)",
  },
  "environments.chooserCard.web_service.description": {
    message:
      "Aplicación web dinámica. Ideal para aplicaciones full-stack, servidores de API y backends móviles.",
    description:
      "Description on the chooser's web_service card (Render's words, w1/m684)",
  },
  "environments.chooserCard.private_service.title": {
    message: "Private Services",
    description:
      "Title of the chooser's private_service card (Render's words, w1/m684)",
  },
  "environments.chooserCard.private_service.description": {
    message:
      "Aplicación web alojada en una red privada, accesible solo desde tus otros servicios de bex.",
    description:
      "Description on the chooser's private_service card (Render's words, w1/m684)",
  },
  "environments.chooserCard.background_worker.title": {
    message: "Background Workers",
    description:
      "Title of the chooser's background_worker card (Render's words, w1/m684)",
  },
  "environments.chooserCard.background_worker.description": {
    message:
      "Servicios de larga duración que procesan tareas asíncronas, normalmente de una cola de trabajos.",
    description:
      "Description on the chooser's background_worker card (Render's words, w1/m684)",
  },
  "environments.chooserCard.background_worker.link": {
    message: "Nuevo Worker",
    description:
      "Link on the chooser's background_worker card, apart from the create page's heading (Render's words, w1/183)",
  },
  "environments.chooserCard.background_worker.type": {
    message: "Worker",
    description:
      "The chooser heading's {type} with the pointer on the background_worker card: its link's words after 'New' (Render's words, w1/183)",
  },
  "environments.chooserCard.cron_job.title": {
    message: "Cron Jobs",
    description:
      "Title of the chooser's cron_job card (Render's words, w1/m684)",
  },
  "environments.chooserCard.cron_job.description": {
    message:
      "Tareas de corta duración que se ejecutan según una programación periódica.",
    description:
      "Description on the chooser's cron_job card (Render's words, w1/m684)",
  },
  "environments.chooserCard.postgres.title": {
    message: "Postgres",
    description:
      "Title of the chooser's postgres card (Render's words, w1/m684)",
  },
  "environments.chooserCard.postgres.description": {
    message:
      "Almacenamiento de datos relacional. Admite recuperación a un momento dado, réplicas de lectura y alta disponibilidad.",
    description:
      "Description on the chooser's postgres card (Render's words, w1/m684)",
  },
  "environments.chooserCard.keyvalue.title": {
    message: "Key Value",
    description:
      "Title of the chooser's keyvalue card (Render's words, w1/m684)",
  },
  "environments.chooserCard.keyvalue.description": {
    message:
      "Almacenamiento administrado compatible con Redis®. Ideal como caché compartida, broker de mensajes o cola de trabajos.",
    description:
      "Description on the chooser's keyvalue card (Render's words, w1/m684)",
  },
  "environments.chooserCard.keyvalue.link": {
    message: "Nuevo Key Value Instance",
    description:
      "Link on the chooser's keyvalue card, apart from the create page's heading (Render's words, w1/183)",
  },
  "environments.chooserCard.keyvalue.type": {
    message: "Key Value Instance",
    description:
      "The chooser heading's {type} with the pointer on the keyvalue card: its link's words after 'New' (Render's words, w1/183)",
  },
  "environments.chooserCard.sandbox-group.title": {
    message: "Grupo de sandbox",
    description:
      "Title of the chooser's sandbox-group card (Render's words, w1/m684)",
  },
  "environments.chooserCard.sandbox-group.description": {
    message:
      "Entornos de cómputo aislados y efímeros para ejecutar código no confiable.",
    description:
      "Description on the chooser's sandbox-group card (Render's words, w1/m684)",
  },
  "environments.movedServiceUngrouped": {
    message: "Se movió {name} a sin agrupar.",
    description: "Toast after one resource left an unknown project (Render's words, w2/m814)",
  },
  "environments.movedServicesUngrouped_one": {
    message: "Se movió {count} servicio a sin agrupar.",
    description: "Toast after one resource left an unknown project in bulk (Render's words, w2/m814)",
  },
  "environments.movedServicesUngrouped_many": {
    message: "Se movieron {count} servicios a sin agrupar.",
    description: "Toast after many resources left an unknown project in bulk (Render's words, w2/m814)",
  },
  "environments.movedServicesUngrouped_other": {
    message: "Se movieron {count} servicios a sin agrupar.",
    description: "Toast after several resources left an unknown project in bulk (Render's words, w2/m814)",
  },
  "environments.movedServiceIntoNewProject": {
    message: "Se movió {name} a un nuevo proyecto, {project}.",
    description: "Toast after one resource moved into an inline-created project (Render's words, w2/m814)",
  },
  "environments.movedServicesIntoNewProject_one": {
    message: "Se movió {count} servicio a un nuevo proyecto, {project}.",
    description: "Toast after one resource moved into an inline-created project in bulk (Render's words, w2/m814)",
  },
  "environments.movedServicesIntoNewProject_many": {
    message: "Se movieron {count} servicios a un nuevo proyecto, {project}.",
    description: "Toast after many resources moved into an inline-created project in bulk (Render's words, w2/m814)",
  },
  "environments.movedServicesIntoNewProject_other": {
    message: "Se movieron {count} servicios a un nuevo proyecto, {project}.",
    description: "Toast after several resources moved into an inline-created project in bulk (Render's words, w2/m814)",
  },
  "environments.movedServiceIntoNewEnvironment": {
    message: "Se movió {name} a un nuevo entorno, {environment}.",
    description: "Toast after one resource moved into an inline-created environment (Render's words, w2/m814)",
  },
  "environments.movedServicesIntoNewEnvironment_one": {
    message: "Se movió {count} servicio a un nuevo entorno, {environment}.",
    description: "Toast after one resource moved into an inline-created environment in bulk (Render's words, w2/m814)",
  },
  "environments.movedServicesIntoNewEnvironment_many": {
    message: "Se movieron {count} servicios a un nuevo entorno, {environment}.",
    description: "Toast after many resources moved into an inline-created environment in bulk (Render's words, w2/m814)",
  },
  "environments.movedServicesIntoNewEnvironment_other": {
    message: "Se movieron {count} servicios a un nuevo entorno, {environment}.",
    description: "Toast after several resources moved into an inline-created environment in bulk (Render's words, w2/m814)",
  },
};

export default esEnvironments;

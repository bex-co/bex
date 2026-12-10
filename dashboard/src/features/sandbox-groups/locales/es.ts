import type { TranslationEntry } from "@/i18n";

const esSandboxGroups: Record<string, TranslationEntry> = {
  "sandboxGroups.createTitle": {
    message: "Nuevo grupo de sandbox",
    description:
      "Title of the new-sandbox-group dialog and its entry in the + New menus",
  },
  "sandboxGroups.createDescription": {
    message:
      "Un grupo de sandbox limita cuántos de sus sandboxes pueden estar activos a la vez. Los nombres de grupo deben ser únicos dentro de tu espacio de trabajo.",
    description: "New-sandbox-group dialog description",
  },
  "sandboxGroups.fieldName": {
    message: "Nombre",
    description: "New-sandbox-group dialog name field label",
  },
  "sandboxGroups.fieldNamePlaceholder": {
    message: "Un nombre único para tu grupo de sandbox",
    description: "Placeholder for the new sandbox group's name",
  },
  "sandboxGroups.projectAssignmentDescription": {
    message:
      "Añade este grupo de sandbox a un proyecto y un entorno una vez creado.",
    description:
      "Description for the Project/Environment selector on the New Sandbox Group page",
  },
  "sandboxGroups.fieldRegion": {
    message: "Región",
    description:
      "Label of the region row in the created sandbox group's confirmation",
  },
  "sandboxGroups.createCancel": {
    message: "Cancelar",
    description: "Cancel button of the new-sandbox-group page",
  },
  "sandboxGroups.createSubmit": {
    message: "Crear grupo de sandbox",
    description: "Submit button of the new-sandbox-group page",
  },
  "sandboxGroups.createError": {
    message: "No se pudo crear el grupo de sandbox. ¿Intentar de nuevo?",
    description: "Error shown when creating a sandbox group fails",
  },
  "sandboxGroups.errorNameTaken": {
    message: "El nombre ya está en uso",
    description:
      "Inline error under the name field when the group name is already taken",
  },
  "sandboxGroups.errorNameInvalid": {
    message:
      "El nombre del grupo debe tener de 1 a {max} caracteres, sin espacios al principio ni al final y sin caracteres de control.",
    description: "Inline error under the name field when the name is refused",
  },
  "sandboxGroups.errorLimitReached_one": {
    message:
      "Este espacio de trabajo ya tiene el máximo de {count} grupo de sandbox.",
    description:
      "Inline alert when the workspace is at its sandbox group limit (singular)",
  },
  "sandboxGroups.errorLimitReached_many": {
    message:
      "Este espacio de trabajo ya tiene el máximo de {count} de grupos de sandbox.",
    description:
      "Inline alert when the workspace is at its sandbox group limit",
  },
  "sandboxGroups.errorLimitReached_other": {
    message:
      "Este espacio de trabajo ya tiene el máximo de {count} grupos de sandbox.",
    description:
      "Inline alert when the workspace is at its sandbox group limit",
  },
  "sandboxGroups.errorLimitReachedGeneric": {
    message:
      "Este espacio de trabajo ha alcanzado su límite de grupos de sandbox.",
    description:
      "Inline alert for the sandbox group limit when the server names no number",
  },
  "sandboxGroups.errorLimitTitle": {
    message: "Se alcanzó el límite de grupos de sandbox",
    description: "Heading of the inline sandbox-group-limit alert",
  },
  "sandboxGroups.errorPaymentTitle": {
    message: "Se requiere un método de pago",
    description: "Heading of the inline payment-method-required alert",
  },
  "sandboxGroups.errorPaymentRequired": {
    message:
      "Añade un método de pago a este espacio de trabajo para crear sandboxes.",
    description:
      "Inline alert when creating a sandbox group requires a payment method",
  },
  "sandboxGroups.addPaymentMethodAction": {
    message: "Añadir método de pago",
    description: "Link button to workspace billing to add a payment method",
  },
  "sandboxGroups.previewBadge": {
    message: "Vista previa",
    description: "Badge labeling the decorative sandbox group preview panel",
  },
  "sandboxGroups.createdTitle": {
    message: "Grupo de sandbox creado",
    description: "Toast shown once a sandbox group has been created",
  },
  "sandboxGroups.createdDescription": {
    message:
      "{name} está listo. Pasa su ID como sandboxGroupId cuando crees un sandbox en él.",
    description: "Dialog description once a sandbox group has been created",
  },
  "sandboxGroups.createdDone": {
    message: "Listo",
    description: "Button that closes the created-sandbox-group confirmation",
  },
  "sandboxGroups.fieldId": {
    message: "ID",
    description: "Label of the new sandbox group's ID in the confirmation",
  },
  "sandboxGroups.fieldDefault": {
    message: "Grupo predeterminado",
    description:
      "Label of the confirmation row that says whether the group is the workspace's default",
  },
  "sandboxGroups.defaultYes": {
    message: "Sí",
    description: "The created group is the workspace's default sandbox group",
  },
  "sandboxGroups.defaultNo": {
    message: "No",
    description:
      "The created group is not the workspace's default sandbox group",
  },
  "sandboxGroups.fieldConcurrencyLimit": {
    message: "Límite de concurrencia",
    description:
      "Label of the confirmation row with the most active sandboxes the group allows",
  },
  "sandboxGroups.copyId": {
    message: "Copiar ID del grupo de sandbox",
    description: "Accessible label of the copy button next to the group's ID",
  },
  "sandboxGroups.copied": {
    message: "ID del grupo de sandbox copiado",
    description: "Toast after copying the sandbox group ID",
  },
  "sandboxGroups.copyError": {
    message: "No se pudo copiar el ID del grupo de sandbox",
    description: "Toast when copying the sandbox group ID fails",
  },
  "sandboxGroups.environmentLoading": {
    message: "Cargando entornos",
    description:
      "Accessible name of the loading placeholder shown where the new-sandbox-group dialog's Environment select will appear",
  },
  "sandboxGroups.environmentsError": {
    message:
      "No se pudieron cargar tus entornos. Aun así puedes crear el grupo sin entorno.",
    description:
      "Shown in the new-sandbox-group dialog when the workspace's environments could not be read; the group can still be created without one",
  },
  "sandboxGroups.errorEnvironmentGone": {
    message: "Ese entorno ya no existe. Elige otro o ninguno.",
    description:
      "Inline error under the Environment select when the chosen environment was deleted before the group was created",
  },
  "sandboxGroups.pageTitle": {
    message: "Grupos de sandbox",
    description: "Heading for the workspace sandbox groups page",
  },
  "sandboxGroups.pageDescription": {
    message:
      "Administra los límites de concurrencia y las credenciales salientes intermediadas de cada grupo.",
    description: "Subtitle for the workspace sandbox groups page",
  },
  "sandboxGroups.resourceType": {
    message: "Grupo de sandbox",
    description: "Singular resource type name for a sandbox group",
  },
  "sandboxGroups.backToList": {
    message: "Volver a los grupos de sandbox",
    description:
      "Accessible label of the back link on a sandbox group detail page",
  },
  "sandboxGroups.defaultBadge": {
    message: "Predeterminado",
    description: "Badge indicating the workspace default sandbox group",
  },
  "sandboxGroups.statusReady": {
    message: "Listo",
    description:
      "Status of a sandbox group row in a project environment's resource table; Render shows every group as Ready",
  },
  "sandboxGroups.listLoadError": {
    message: "No se pudieron cargar los grupos de sandbox. Inténtalo de nuevo.",
    description: "Error state when loading sandbox groups fails",
  },
  "sandboxGroups.listEmptyTitle": {
    message: "Todavía no hay grupos de sandbox",
    description: "Empty state heading when the workspace has no sandbox groups",
  },
  "sandboxGroups.listEmptyDescription": {
    message:
      "Crea un grupo de sandbox para definir límites de concurrencia y configurar credenciales salientes.",
    description: "Empty state body when the workspace has no sandbox groups",
  },
  "sandboxGroups.manageCredentialsButton": {
    message: "Credenciales",
    description:
      "Button on each sandbox group row linking to its detail and credentials",
  },
  "sandboxGroups.detailLoadError": {
    message: "No se pudo cargar este grupo de sandbox. Inténtalo de nuevo.",
    description: "Error state when loading a single sandbox group fails",
  },
  "sandboxGroups.credColActions": {
    message: "Acciones",
    description: "Table column header for row actions",
  },
  "sandboxGroups.credPageDescription": {
    message:
      "Añade credenciales a las solicitudes salientes que coincidan sin exponer secretos al código de tu sandbox.",
    description:
      "Sentence under the Credentials page's heading (Render's Credential Brokering)",
  },
  "sandboxGroups.credRules": {
    message: "Reglas",
    description: "Heading of the Credentials page's list of traffic rules",
  },
  "sandboxGroups.credManageSecrets": {
    message: "Administrar secretos",
    description: "Button that opens the list of a group's credential secrets",
  },
  "sandboxGroups.credAddRule": {
    message: "Añadir regla",
    description: "Button that starts a new traffic rule",
  },
  "sandboxGroups.credAddCredential": {
    message: "Añadir credencial",
    description:
      "Footer button of the Credentials (secrets) dialog that starts a new traffic rule",
  },
  "sandboxGroups.credLimitReached": {
    message: "Este grupo alcanzó el límite de {max} credenciales.",
    description:
      "Notice when a sandbox group has as many credentials as it may hold",
  },
  "sandboxGroups.credSaved": {
    message: "Credencial guardada.",
    description: "Status after a traffic rule was saved",
  },
  "sandboxGroups.credRestored": {
    message: "Versión de la credencial restaurada.",
    description: "Status after a credential version was restored",
  },
  "sandboxGroups.credDeleted": {
    message: "Credencial eliminada.",
    description: "Status after a credential was deleted",
  },
  "sandboxGroups.credLoadError": {
    message: "No se pudieron cargar las credenciales.",
    description: "Error when a sandbox group's credentials could not be read",
  },
  "sandboxGroups.credEmptyTitle": {
    message: "Aún no hay reglas",
    description:
      "Empty state heading when a sandbox group has no traffic rules",
  },
  "sandboxGroups.credEmptyAdmin": {
    message:
      "Añade una regla para elegir qué solicitudes salientes reciben una credencial.",
    description: "Empty state sentence for a caller who can add rules",
  },
  "sandboxGroups.credEmptyReadOnly": {
    message:
      "Pide a un administrador del espacio de trabajo que añada una regla para este grupo de sandboxes.",
    description: "Empty state sentence for a caller who cannot add rules",
  },
  "sandboxGroups.credNoViewPermission": {
    message:
      "No tienes permiso para ver las credenciales de este grupo de sandboxes.",
    description:
      "Shown in place of the rules to a caller who may not read them",
  },
  "sandboxGroups.credDisabled": {
    message: "Deshabilitada",
    description:
      "Badge on a rule that is turned off, and its state in the Summary",
  },
  "sandboxGroups.credEnabled": {
    message: "Habilitada",
    description:
      "Checkbox and switch that turn a rule on, and its state in the Summary",
  },
  "sandboxGroups.credAllMethods": {
    message: "Todos los métodos",
    description: "Badge shown when a credential matches all HTTP methods",
  },
  "sandboxGroups.credAllPaths": {
    message: "Todas las rutas",
    description: "Badge shown when a credential matches all request paths",
  },
  "sandboxGroups.credActionsLabel": {
    message: "Acciones para {id}",
    description: "Accessible label of a rule's menu",
  },
  "sandboxGroups.credMenuHistory": {
    message: "Historial de versiones",
    description: "Rule menu item that opens its version history",
  },
  "sandboxGroups.credMenuEdit": {
    message: "Editar credencial",
    description: "Rule menu item that opens Edit",
  },
  "sandboxGroups.credMenuDelete": {
    message: "Eliminar credencial",
    description:
      "Rule menu item, and the confirm button, that delete a credential",
  },
  "sandboxGroups.credSecretsTitle": {
    message: "Credenciales",
    description: "Title of the dialog that lists a group's credential secrets",
  },
  "sandboxGroups.credSecretsDescription": {
    message:
      "Administra los secretos que se añaden a las solicitudes que coinciden.",
    description: "Sentence under the Credentials (secrets) dialog's title",
  },
  "sandboxGroups.credSecretsEmpty": {
    message: "Aún no hay credenciales.",
    description: "Credentials (secrets) dialog with no credentials",
  },
  "sandboxGroups.credSecretsLoadError": {
    message:
      "No se pudieron cargar las credenciales. Cierra esta ventana e inténtalo de nuevo.",
    description: "Credentials (secrets) dialog when the list could not be read",
  },
  "sandboxGroups.credSecretHidden": {
    message: "Valor secreto oculto",
    description:
      "Accessible name of a masked secret, and its note in the Summary",
  },
  "sandboxGroups.credDeleteTitle": {
    message: "¿Eliminar la credencial?",
    description: "Title of the confirmation that deletes a credential",
  },
  "sandboxGroups.credDeleteBody": {
    message:
      "Las solicitudes que coincidan dejarán de recibir esta credencial. También se eliminarán sus versiones conservadas.",
    description: "Body of the confirmation that deletes a credential",
  },
  "sandboxGroups.credDeleteError": {
    message: "No se pudo eliminar la credencial. Inténtalo de nuevo.",
    description: "Fallback when deleting a credential fails",
  },
  "sandboxGroups.credNewRuleTitle": {
    message: "Nueva regla de tráfico",
    description: "Title of the dialog that creates a traffic rule",
  },
  "sandboxGroups.credEditTitle": {
    message: "Editar {id}",
    description: "Dialog title when editing a sandbox group credential",
  },
  "sandboxGroups.credStepProviderHelp": {
    message: "¿Qué tipo de credencial es?",
    description: "First step of New Traffic Rule: choosing a provider",
  },
  "sandboxGroups.credPresetCustom": {
    message: "Personalizado",
    description: "The provider choice for any other API",
  },
  "sandboxGroups.credStepBasics": {
    message: "Información básica",
    description: "Step and Summary section: the credential's id and secret",
  },
  "sandboxGroups.credStepBasicsHelp": {
    message: "Ponle nombre a tu credencial y añade su valor secreto.",
    description: "Sentence under the Basics step's heading",
  },
  "sandboxGroups.credStepMatching": {
    message: "Coincidencia de tráfico",
    description: "Step and Summary section: which requests the rule matches",
  },
  "sandboxGroups.credStepMatchingHelp": {
    message: "Elige las solicitudes que deben recibir credenciales.",
    description: "Sentence under the Traffic Matching step's heading",
  },
  "sandboxGroups.credStepInjection": {
    message: "Inyección de credenciales",
    description:
      "Step and Summary section: how the secret is added to a request",
  },
  "sandboxGroups.credStepInjectionHelp": {
    message:
      "Selecciona los valores que se añadirán a las solicitudes que coincidan.",
    description: "Sentence under the Credential Injection step's heading",
  },
  "sandboxGroups.credStepReview": {
    message: "Resumen",
    description: "Last step of New Traffic Rule",
  },
  "sandboxGroups.credStepReviewHelp": {
    message: "Revisa y crea tu regla de coincidencia de tráfico.",
    description: "Sentence under the Summary step's heading",
  },
  "sandboxGroups.credSetUpProvider": {
    message: "Configurar {provider}",
    description: "Basics step heading after choosing a provider preset",
  },
  "sandboxGroups.credSetUpCustom": {
    message: "Configurar credencial",
    description: "Basics step heading after choosing Custom",
  },
  "sandboxGroups.credFieldId": {
    message: "ID de credencial",
    description: "Form label for credential ID",
  },
  "sandboxGroups.credRequired": {
    message: "Obligatorio",
    description: "Error under a required field left empty",
  },
  "sandboxGroups.credIdInvalid": {
    message:
      "Usa caracteres seguros para URL; los ID no pueden empezar por rnd-.",
    description: "Error under an invalid credential id",
  },
  "sandboxGroups.credReplaceSecret": {
    message: "Reemplazar valor secreto",
    description: "Checkbox in Edit that reveals a new secret value",
  },
  "sandboxGroups.credFieldSecret": {
    message: "Valor secreto",
    description: "Label of the write-only secret value",
  },
  "sandboxGroups.credSecretHelp": {
    message:
      "Los valores son de solo escritura y no se pueden recuperar. Se permite un valor vacío.",
    description: "Help under the secret value",
  },
  "sandboxGroups.credSecretInvalid": {
    message: "Usa como máximo 5 KiB sin saltos de línea ni caracteres nulos.",
    description:
      "Error under a secret value that is too long or has line breaks",
  },
  "sandboxGroups.credHostName": {
    message: "Nombre de host",
    description: "Label of the host a rule matches",
  },
  "sandboxGroups.credHostHelp": {
    message: "Nombre de host público exacto, sin esquema, puerto ni comodín.",
    description: "Help under the host name",
  },
  "sandboxGroups.credHostReadOnlyHelp": {
    message:
      "Para cambiar el dominio se necesita permiso para administrar secretos.",
    description:
      "Help under the read-only host name for a caller who cannot change it",
  },
  "sandboxGroups.credHostInvalid": {
    message: "Introduce un nombre de host sin esquema, puerto ni comodín.",
    description: "Error under an invalid host name",
  },
  "sandboxGroups.credAdditionalConditions": {
    message: "Condiciones adicionales",
    description: "Heading over the methods and paths a rule matches",
  },
  "sandboxGroups.credMethodsLegend": {
    message: "Métodos HTTP",
    description: "Legend of the HTTP method checkboxes",
  },
  "sandboxGroups.credMethodsHelp": {
    message: "Elige qué métodos de solicitud pueden usar esta credencial.",
    description: "Help under the HTTP methods legend",
  },
  "sandboxGroups.credPaths": {
    message: "Rutas",
    description: "Label of the paths a rule matches",
  },
  "sandboxGroups.credPathsHelp": {
    message:
      "Una ruta absoluta exacta por línea. Déjalo en blanco para permitir todas las rutas.",
    description: "Help under the paths",
  },
  "sandboxGroups.credPathsInvalid": {
    message:
      "Usa rutas exactas que empiecen por /, sin patrones ni cadenas de consulta.",
    description: "Error under paths that are not exact absolute paths",
  },
  "sandboxGroups.credValues": {
    message: "Valores",
    description: "Heading over the injection type, name and template",
  },
  "sandboxGroups.credInjectionType": {
    message: "Tipo de inyección",
    description: "Label of the injection type select",
  },
  "sandboxGroups.credInjectionHeader": {
    message: "Encabezado",
    description: "Injection type: an HTTP header",
  },
  "sandboxGroups.credInjectionBasic": {
    message: "Autenticación básica",
    description: "Injection type: HTTP Basic authentication",
  },
  "sandboxGroups.credInjectionCookie": {
    message: "Cookie HTTP",
    description: "Injection type option for HTTP cookie",
  },
  "sandboxGroups.credInjectionQuery": {
    message: "Parámetro de consulta",
    description: "Injection type: a URL query parameter",
  },
  "sandboxGroups.credHeaderName": {
    message: "Nombre del encabezado",
    description: "Label of the header a Header injection sets",
  },
  "sandboxGroups.credCookieName": {
    message: "Nombre de la cookie",
    description: "Label of the cookie a Cookie injection sets",
  },
  "sandboxGroups.credQueryName": {
    message: "Nombre del parámetro de consulta",
    description: "Label of the parameter a Query parameter injection sets",
  },
  "sandboxGroups.credAdvanced": {
    message: "Avanzado",
    description: "Collapsible section holding the value template",
  },
  "sandboxGroups.credTemplate": {
    message: "Plantilla de valor",
    description: "Label of the value template in the rule dialog",
  },
  "sandboxGroups.credTemplateHelp": {
    message: "Usa {token} para el valor. Por ejemplo, Bearer {token}.",
    description:
      "Help under the value template; {token} is the secret placeholder",
  },
  "sandboxGroups.credTemplateInvalid": {
    message:
      "Incluye {token} como máximo cinco veces, sin otras sustituciones.",
    description:
      "Error under an invalid value template; {token} is the secret placeholder",
  },
  "sandboxGroups.credCurrentSecret": {
    message: "Valor secreto actual",
    description: "Note in Edit that the stored secret stays",
  },
  "sandboxGroups.credEditBasics": {
    message: "Editar información básica",
    description: "Summary button that returns to Basics",
  },
  "sandboxGroups.credEditMatching": {
    message: "Editar coincidencia",
    description: "Summary button that returns to Traffic Matching",
  },
  "sandboxGroups.credEditInjection": {
    message: "Editar inyección",
    description: "Summary button that returns to Credential Injection",
  },
  "sandboxGroups.credBack": {
    message: "Atrás",
    description: "Button that returns to the previous step",
  },
  "sandboxGroups.credContinue": {
    message: "Continuar",
    description: "Button that checks a step and opens the next",
  },
  "sandboxGroups.credCreateRule": {
    message: "Crear regla",
    description: "Button on Summary that creates the rule",
  },
  "sandboxGroups.credSave": {
    message: "Guardar",
    description: "Button that saves an edited credential",
  },
  "sandboxGroups.credSaveError": {
    message:
      "No se pudo guardar la credencial. Revisa la configuración y tus permisos e inténtalo de nuevo.",
    description: "Fallback when saving a credential fails",
  },
  "sandboxGroups.credDiscardTitle": {
    message: "¿Descartar los cambios sin guardar?",
    description: "Title asking before a dirty credential dialog closes",
  },
  "sandboxGroups.credDiscardBody": {
    message: "Tus cambios en esta credencial no se han guardado.",
    description: "Body asking before a dirty credential dialog closes",
  },
  "sandboxGroups.credKeepEditing": {
    message: "Seguir editando",
    description: "Button that returns to the credential dialog",
  },
  "sandboxGroups.credDiscard": {
    message: "Descartar",
    description: "Button that closes the credential dialog without saving",
  },
  "sandboxGroups.credUnsavedLabel": {
    message: "credencial",
    description:
      "What the page's unsaved-changes warning names while a credential dialog has changes",
  },
  "sandboxGroups.credUpdatedOn": {
    message: "Actualizada el {date}",
    description:
      "Date the edited credential last changed, in Edit's side panel",
  },
  "sandboxGroups.credNoVersion": {
    message: "No hay ninguna versión disponible",
    description: "Edit's side panel when the credential has no version",
  },
  "sandboxGroups.credSettingsNav": {
    message: "Configuración de la credencial",
    description: "Accessible name of Edit's step navigation",
  },
  "sandboxGroups.credHistoryLabel": {
    message: "Historial de {id}",
    description: "Accessible name of a credential's version history",
  },
  "sandboxGroups.credHistoryDescription": {
    message:
      "Configuración e historial de versiones de la credencial. Los valores secretos nunca se muestran.",
    description: "Sentence under the version history's title",
  },
  "sandboxGroups.credDomain": {
    message: "Dominio",
    description: "Version history row: the host a credential matches",
  },
  "sandboxGroups.credRequestRules": {
    message: "Reglas de solicitud",
    description:
      "Version history row: the methods and paths a credential matches",
  },
  "sandboxGroups.credInjection": {
    message: "Inyección",
    description: "Version history row: how a credential is injected",
  },
  "sandboxGroups.credHistoryTemplate": {
    message: "Plantilla",
    description: "Version history row: the credential's value template",
  },
  "sandboxGroups.credHistoryError": {
    message: "No se pudo cargar el historial de versiones.",
    description: "Version history when its versions could not be read",
  },
  "sandboxGroups.credVersionsHeading": {
    message: "Versiones",
    description: "Heading of a credential's retained versions",
  },
  "sandboxGroups.credVersionsHelp": {
    message:
      "Al restaurar se crea una nueva revisión con la configuración y el valor secreto de la versión seleccionada.",
    description: "Sentence under the Versions heading",
  },
  "sandboxGroups.credNoVersions": {
    message: "No hay versiones conservadas.",
    description: "Version history with no retained versions",
  },
  "sandboxGroups.credVersion": {
    message: "Versión {version}",
    description: "A retained version",
  },
  "sandboxGroups.credVersionCurrent": {
    message: "Versión {version} (actual)",
    description: "The version a credential is on",
  },
  "sandboxGroups.credRestoreVersion": {
    message: "Restaurar versión {version}",
    description: "Button that restores a version",
  },
  "sandboxGroups.credFingerprint": {
    message: "Huella digital: {fingerprint}",
    description: "A version's fingerprint",
  },
  "sandboxGroups.credRestoredFrom": {
    message: "Restaurada desde la versión {version}",
    description: "The version a restored version was copied from",
  },
  "sandboxGroups.credRestoreTitle": {
    message: "¿Restaurar la versión {version}?",
    description: "Title of the confirmation that restores a version",
  },
  "sandboxGroups.credRestoreBody": {
    message:
      "Esto reemplaza la configuración y el secreto actuales de {id}. Las solicitudes que coincidan usarán la credencial restaurada.",
    description: "Body of the confirmation that restores a version",
  },
  "sandboxGroups.credRestoreConfirm": {
    message: "Restaurar versión",
    description: "Button that confirms a restore",
  },
  "sandboxGroups.credRestoreError": {
    message:
      "No se pudo restaurar esta versión. Es posible que ya no se conserve. Cierra y vuelve a abrir el historial de versiones para actualizarlo.",
    description: "Fallback when restoring a version fails",
  },
  "sandboxGroups.credErrorExists": {
    message: 'Ya existe una credencial con el ID "{id}" en este grupo.',
    description: "Inline error when creating a duplicate credential ID",
  },
  "sandboxGroups.credErrorBusy": {
    message:
      "Hay otra actualización de credenciales en curso en este grupo. Reintenta en unos segundos.",
    description:
      "Error when concurrent credential writes contend on the group lock",
  },
  "sandboxGroups.credErrorUnavailable": {
    message:
      "El almacenamiento de credenciales no está disponible en este momento.",
    description:
      "Error when OpenBao credential storage is unconfigured or unreachable",
  },
  "sandboxGroups.credErrorVersionNotFound": {
    message: "Esa versión de la credencial ya no se conserva.",
    description: "Error when restoring an evicted or unknown version",
  },
};

export default esSandboxGroups;

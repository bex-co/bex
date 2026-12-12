import type { TranslationEntry } from "@/i18n";

const esObservability: Record<string, TranslationEntry> = {
  "observability.pageTitle": {
    message: "Observabilidad",
    description: "Integrations > Observability page title and sidebar label",
  },
  "observability.title": {
    message: "Flujos de registros",
    description: "Log Streams section card title",
  },
  "observability.description": {
    message:
      "Reenvía los registros de tus servicios de bex a un proveedor de registros de terceros. Estos ajustes se aplican a todos los servicios.",
    description: "Log Streams card description",
  },
  "observability.learnMore": {
    message: "Más información.",
    description: "Link text after the Log Streams description",
  },
  "observability.defaultLabel": {
    message: "Destino predeterminado",
    description: "Row label of the workspace's default log destination",
  },
  "observability.defaultHelp": {
    message:
      "Los servicios del espacio de trabajo reenviarán los registros a este destino de forma predeterminada. Puedes anularlo por servicio.",
    description: "Help under the default destination label",
  },
  "observability.setDefault": {
    message: "Establecer predeterminado",
    description: "Button that sets the default log destination",
  },
  "observability.manage": {
    message: "Administrar flujo de registros",
    description: "aria-label of the default destination's overflow menu",
  },
  "observability.edit": {
    message: "Editar flujo de registros",
    description: "Overflow menu item that edits the default log stream",
  },
  "observability.delete": {
    message: "Eliminar flujo de registros",
    description: "Overflow menu item that deletes the default log stream",
  },
  "observability.adminOnly": {
    message: "Esto requiere permisos de administrador",
    description: "Tooltip on a log stream control a non-admin cannot use",
  },
  "observability.overridesLabel": {
    message: "Anulaciones",
    description: "Row label of the per-service overrides",
  },
  "observability.overridesHelp": {
    message:
      "Estos servicios tienen anulaciones de flujo de registros configuradas.",
    description: "Help under the Overrides label",
  },
  "observability.overridesEmpty": {
    message: "Ningún servicio anula el destino predeterminado.",
    description: "Shown when no service overrides the default",
  },
  "observability.overridesNeedPro": {
    message:
      "Anular el flujo de registros de un servicio requiere un espacio de trabajo Pro o superior.",
    description:
      "Shown to a Hobby workspace in place of the Add override button",
  },
  "observability.addOverride": {
    message: "Añadir anulación",
    description: "Button that adds a per-service log stream override",
  },
  "observability.searchOverrides": {
    message: "Buscar anulaciones",
    description: "Placeholder and label of the overrides search field",
  },
  "observability.colService": {
    message: "Servicio",
    description: "Overrides table column header",
  },
  "observability.colEndpoint": {
    message: "Punto de conexión de registros",
    description: "Overrides table column header and default card label",
  },
  "observability.colActions": {
    message: "Acciones",
    description: "Screen-reader header of the overrides table's actions column",
  },
  "observability.excluded": {
    message: "Excluido",
    description: "Badge on an override that forwards none of a service's logs",
  },
  "observability.rowActions": {
    message: "Acciones para {name}",
    description:
      "aria-label of an override row's overflow menu; {name} is the service",
  },
  "observability.editOverride": {
    message: "Editar anulación",
    description: "Overflow menu item that edits an override",
  },
  "observability.resetToDefault": {
    message: "Restablecer al valor predeterminado",
    description: "Overflow menu item that removes an override",
  },
  "observability.tokenNone": {
    message: "Ninguno",
    description: "Default card's token line when none is stored",
  },
  "observability.fieldTokenShort": {
    message: "Token",
    description: "Default card's token label",
  },
  "observability.errorTitle": {
    message: "No se pudieron cargar los flujos de registros",
    description: "Log Streams load failure title",
  },
  "observability.errorBody": {
    message: "Inténtalo de nuevo en un momento.",
    description: "Log Streams load failure body",
  },
  "observability.forbiddenTitle": {
    message: "No puedes ver los flujos de registros",
    description: "Log Streams forbidden title",
  },
  "observability.forbiddenBody": {
    message: "Pide acceso a un administrador del espacio de trabajo.",
    description: "Log Streams forbidden body",
  },
  "observability.deleteTitle": {
    message: "Eliminar flujo de registros",
    description: "Delete default log stream dialog title",
  },
  "observability.deleteBody": {
    message:
      "Los servicios dejarán de reenviar registros a {endpoint}, salvo que un servicio anule el valor predeterminado. Esta acción no se puede deshacer.",
    description:
      "Delete default log stream dialog body; {endpoint} is the destination",
  },
  "observability.deleteConfirm": {
    message: "Eliminar flujo de registros",
    description: "Delete default log stream confirm button",
  },
  "observability.resetTitle": {
    message: "Restablecer al flujo de registros predeterminado",
    description: "Reset override dialog title",
  },
  "observability.resetBody": {
    message:
      "{name} reenviará sus registros al valor predeterminado del espacio de trabajo, {endpoint}.",
    description:
      "Reset override dialog body; {name} is the service, {endpoint} the default destination",
  },
  "observability.resetBodyNoDefault": {
    message:
      "{name} no reenviará registros, porque el espacio de trabajo no tiene un destino predeterminado.",
    description:
      "Reset override dialog body when the workspace has no default; {name} is the service",
  },
  "observability.resetConfirm": {
    message: "Confirmar y restablecer",
    description: "Reset override confirm button",
  },
  "observability.addTitle": {
    message: "Añadir flujo de registros",
    description: "Add Log Stream dialog title",
  },
  "observability.editTitle": {
    message: "Editar flujo de registros",
    description: "Edit Log Stream dialog title",
  },
  "observability.dialogDescription": {
    message:
      "Los endpoints syslog (HOST:PORT) reciben líneas RFC 5424 sobre TCP cifrado con TLS. Los endpoints HTTPS de Datadog y Loggly reciben JSON sobre HTTPS.",
    description: "Add Log Stream dialog description",
  },
  "observability.fieldEndpoint": {
    message: "Punto de conexión de registros",
    description: "Log endpoint field label",
  },
  "observability.fieldEndpointPlaceholder": {
    message: "p. ej., logs.papertrailapp.com:34302",
    description: "Log endpoint field placeholder (Render's example)",
  },
  "observability.endpointInvalid": {
    message:
      "El valor debe tener el formato host:puerto (p. ej., logs.papertrailapp.com:34302) o una URL http(s):// completa",
    description: "Error under a malformed log endpoint (Render's wording)",
  },
  "observability.fieldToken": {
    message: "Token (opcional)",
    description: "Optional token field label",
  },
  "observability.fieldTokenPlaceholder": {
    message: "p. ej., tok_123",
    description: "Token field placeholder",
  },
  "observability.fieldTokenStoredPlaceholder": {
    message: "•••••• (guardado)",
    description: "Token field placeholder when one is stored",
  },
  "observability.fieldTokenHelp": {
    message: "bex envía el token con cada línea de registro, si defines uno.",
    description: "Help under the token field",
  },
  "observability.fieldTokenKeep": {
    message: "Hay un token guardado. Déjalo en blanco para conservarlo.",
    description: "Help under the token field of a stream that has a token",
  },
  "observability.fieldTokenWillDrop": {
    message:
      "El token guardado se elimina al cambiar el punto de conexión. Introduce un token para seguir enviando uno.",
    description: "Help when the endpoint changed and no new token was typed",
  },
  "observability.docsLink": {
    message: "Más información sobre los tokens en nuestra documentación.",
    description: "Link to the log streams docs",
  },
  "observability.cancel": {
    message: "Cancelar",
    description: "Cancel button of the log stream dialogs",
  },
  "observability.saveChanges": {
    message: "Guardar cambios",
    description: "Save button of the Edit Log Stream dialog",
  },
  "observability.addStream": {
    message: "Añadir flujo de registros",
    description: "Submit button of the Add Log Stream dialog",
  },
  "observability.overrideTitle": {
    message: "Anular el flujo de registros predeterminado",
    description: "Override dialog title",
  },
  "observability.overrideDescription": {
    message: "Elige un servicio y luego a dónde van sus registros.",
    description: "Override dialog description",
  },
  "observability.overrideDescriptionFor": {
    message: "Elige a dónde van los registros de {name}.",
    description:
      "Override dialog description for a known service; {name} is the service",
  },
  "observability.fieldService": {
    message: "Servicio",
    description: "Service picker label of the override dialog",
  },
  "observability.fieldServicePlaceholder": {
    message: "Selecciona un servicio",
    description: "Service picker placeholder",
  },
  "observability.overrideChoice": {
    message:
      "Enviar a un nuevo flujo de registros o descartar los registros de este servicio",
    description: "Legend of the override dialog's choice",
  },
  "observability.choiceSend": {
    message: "Reenviar a un destino diferente",
    description: "Override choice that redirects a service's logs",
  },
  "observability.choiceSendHint": {
    message:
      "Reenvía los registros del servicio a un flujo de registros específico, anulando el valor predeterminado del espacio de trabajo (si está definido).",
    description: "Hint of the redirect choice",
  },
  "observability.choiceDrop": {
    message: "No reenviar los registros de este servicio",
    description: "Override choice that drops a service's logs",
  },
  "observability.choiceDropHint": {
    message:
      "No reenvíes los registros del servicio a ningún flujo, anulando el valor predeterminado del espacio de trabajo (si está definido).",
    description: "Hint of the drop choice",
  },
  "observability.planScale": {
    message: "Scale",
    description: "Plan badge on the redirect choice",
  },
  "observability.planPro": {
    message: "Pro",
    description: "Plan badge on the drop choice",
  },
  "observability.saveOverride": {
    message: "Guardar anulación",
    description: "Save button of the override dialog",
  },
  "observability.defaultSaved": {
    message: "Flujo de registros guardado",
    description: "Toast after the default log stream is saved",
  },
  "observability.defaultSaveError": {
    message: "No se pudo guardar el flujo de registros",
    description: "Fallback error when saving the default log stream fails",
  },
  "observability.defaultDeleted": {
    message: "Flujo de registros eliminado",
    description: "Toast after the default log stream is deleted",
  },
  "observability.defaultDeleteError": {
    message: "No se pudo eliminar el flujo de registros",
    description: "Fallback error when deleting the default log stream fails",
  },
  "observability.overrideSaved": {
    message: "Anulación guardada",
    description: "Toast after an override is saved",
  },
  "observability.overrideSaveError": {
    message: "No se pudo guardar la anulación",
    description: "Fallback error when saving an override fails",
  },
  "observability.overrideReset": {
    message: "Restablecido al valor predeterminado del espacio de trabajo",
    description: "Toast after an override is reset",
  },
  "observability.overrideResetError": {
    message: "No se pudo restablecer la anulación",
    description: "Fallback error when resetting an override fails",
  },
  "observability.serviceTitle": {
    message: "Flujo de registros",
    description:
      "Service Settings section title (Log Stream) and its navigation entry",
  },
  "observability.serviceDescription": {
    message:
      "Reenvía los logs de los servicios de bex a tu proveedor de registros externo.",
    description: "Service Settings Log Stream card description",
  },
  "observability.serviceDestinationLabel": {
    message: "Destino",
    description: "Row label of the service's log destination",
  },
  "observability.serviceDestinationHelp": {
    message:
      "Usa el log stream predeterminado de tu workspace o anúlalo para este servicio.",
    description: "Help under the service's log destination label",
  },
  "observability.serviceEndpointLabel": {
    message: "Endpoint de logs",
    description: "Label of the endpoint on the service's log stream card",
  },
  "observability.serviceNoneExclude": {
    message: "Ninguno: excluir logs",
    description: "Endpoint line of a service whose override forwards no logs",
  },
  "observability.serviceOverrides": {
    message: "Anula el valor predeterminado del workspace",
    description:
      "Link under the card when the service overrides the workspace default",
  },
  "observability.serviceSetByDefault": {
    message: "Definido por el valor predeterminado del workspace",
    description:
      "Link under the card when the workspace default sets the destination",
  },
  "observability.serviceUsingDefault": {
    message: "Usa el valor predeterminado del workspace",
    description:
      "Link under the card when the service uses the workspace default and none is set",
  },
  "observability.serviceMenu": {
    message: "Anular el log stream del servicio",
    description:
      "aria-label of the service log stream card's menu (Override service log stream)",
  },
  "observability.serviceOverride": {
    message: "Anular",
    description: "Menu item that overrides the service's log stream",
  },
  "observability.metricsTitle": {
    message: "Flujo de métricas",
    description: "Metrics Stream section card title",
  },
  "observability.metricsDescription": {
    message:
      "Envía las métricas de tus servicios en formato OpenTelemetry a tu proveedor de observabilidad.",
    description: "Metrics Stream card description",
  },
  "observability.metricsDestinationLabel": {
    message: "Destino",
    description: "Row label of the metrics stream destination",
  },
  "observability.metricsDestinationHelp": {
    message:
      "Los servicios del workspace enviarán sus métricas a este destino.",
    description: "Help under the metrics stream destination label",
  },
  "observability.metricsAdd": {
    message: "Añadir destino",
    description: "Button that adds the metrics stream destination",
  },
  "observability.metricsManage": {
    message: "Gestionar destino de métricas",
    description: "aria-label of the metrics destination card's menu",
  },
  "observability.metricsEdit": {
    message: "Editar destino",
    description: "Menu item that edits the metrics stream",
  },
  "observability.metricsDelete": {
    message: "Eliminar destino",
    description: "Menu item that deletes the metrics stream",
  },
  "observability.metricsEndpoint": {
    message: "Endpoint",
    description: "Metrics destination card's endpoint label",
  },
  "observability.metricsNeedPro": {
    message:
      "Envía las métricas de tus servicios a tu proveedor de observabilidad con el plan Professional.",
    description: "Notice on a Hobby workspace's Metrics Stream section",
  },
  "observability.metricsUpgrade": {
    message: "Mejorar plan",
    description: "Link to billing after the Metrics Stream plan notice",
  },
  "observability.metricsAddTitle": {
    message: "Añadir flujo de métricas",
    description: "Add metrics stream dialog title",
  },
  "observability.metricsEditTitle": {
    message: "Editar flujo de métricas de {provider}",
    description:
      "Edit metrics stream dialog title; {provider} is the provider's name",
  },
  "observability.metricsDialogDescription": {
    message:
      "bex envía las métricas OpenTelemetry de tus servicios a este destino en un par de minutos.",
    description: "Add and edit metrics stream dialog description",
  },
  "observability.metricsProvider": {
    message: "Proveedor de observabilidad",
    description: "Label of the provider dropdown",
  },
  "observability.metricsProviderPlaceholder": {
    message: "Selecciona un proveedor",
    description: "Placeholder of the provider dropdown",
  },
  "observability.metricsSelect": {
    message: "Selecciona {field}",
    description:
      "Placeholder of a provider's dropdown field; {field} is the field's label",
  },
  "observability.metricsRequired": {
    message: "Campo obligatorio",
    description: "Error under an empty metrics stream field",
  },
  "observability.metricsUrlInvalid": {
    message: "No es una URL válida",
    description: "Error under a metrics stream URL that is not a URL",
  },
  "observability.metricsTokenStoredPlaceholder": {
    message: "Déjalo en blanco para conservar el token guardado",
    description: "Token placeholder when editing a metrics stream",
  },
  "observability.metricsTokenKeep": {
    message: "Hay un token guardado. Déjalo en blanco para conservarlo.",
    description: "Help in the edit dialog's token field",
  },
  "observability.metricsAddConfirm": {
    message: "Añadir destino",
    description: "Add metrics stream dialog confirm button",
  },
  "observability.metricsDeleteTitle": {
    message: "Eliminar flujo de métricas",
    description: "Delete metrics stream dialog title",
  },
  "observability.metricsDeleteBody": {
    message:
      "Los servicios dejarán de enviar métricas a {provider}. Esta acción no se puede deshacer.",
    description:
      "Delete metrics stream dialog body; {provider} is the provider's name",
  },
  "observability.metricsDeleteConfirm": {
    message: "Eliminar flujo de métricas",
    description: "Delete metrics stream confirm button",
  },
  "observability.metricsAdded": {
    message:
      "Flujo de métricas añadido. Tu proveedor empezará a recibir las métricas en un par de minutos.",
    description: "Toast after the metrics stream is added",
  },
  "observability.metricsUpdated": {
    message:
      "Flujo de métricas actualizado. Los cambios se aplicarán en un par de minutos.",
    description: "Toast after the metrics stream is edited",
  },
  "observability.metricsRemoved": {
    message:
      "Flujo de métricas eliminado. Los cambios se aplicarán en un par de minutos.",
    description: "Toast after the metrics stream is deleted",
  },
  "observability.metricsSaveError": {
    message: "No se pudo guardar el flujo de métricas.",
    description: "Fallback error when saving the metrics stream fails",
  },
  "observability.metricsDeleteError": {
    message: "No se pudo eliminar el flujo de métricas.",
    description: "Fallback error when deleting the metrics stream fails",
  },
};

export default esObservability;

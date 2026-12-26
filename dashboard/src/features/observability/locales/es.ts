const esObservability: Record<string, string> = {
  "observability.pageTitle": "Observabilidad",
  "observability.title": "Flujos de registros",
  "observability.description":
    "Reenvía los registros de tus servicios de bex a un proveedor de registros de terceros. Estos ajustes se aplican a todos los servicios.",
  "observability.learnMore": "Más información.",
  "observability.defaultLabel": "Destino predeterminado",
  "observability.defaultHelp":
    "Los servicios del espacio de trabajo reenviarán los registros a este destino de forma predeterminada. Puedes anularlo por servicio.",
  "observability.setDefault": "Establecer predeterminado",
  "observability.manage": "Administrar flujo de registros",
  "observability.edit": "Editar flujo de registros",
  "observability.delete": "Eliminar flujo de registros",
  "observability.adminOnly": "Esto requiere permisos de administrador",
  "observability.overridesLabel": "Anulaciones",
  "observability.overridesHelp":
    "Estos servicios tienen anulaciones de flujo de registros configuradas.",
  "observability.searchOverrides": "Buscar anulaciones",
  "observability.colService": "Servicio",
  "observability.colEndpoint": "Punto de conexión de registros",
  "observability.excluded": "Excluido",
  "observability.resetToDefault": "Restablecer al valor predeterminado",
  "observability.tokenNone": "Ninguno",
  "observability.fieldTokenShort": "Token",
  "observability.errorTitle": "No se pudieron cargar los flujos de registros",
  "observability.errorBody": "Inténtalo de nuevo en un momento.",
  "observability.forbiddenTitle": "No puedes ver los flujos de registros",
  "observability.forbiddenBody":
    "Pide acceso a un administrador del espacio de trabajo.",
  "observability.deleteTitle": "Eliminar flujo de registros",
  "observability.deleteBody":
    "Los servicios dejarán de reenviar registros a {endpoint}, salvo que un servicio anule el valor predeterminado. Esta acción no se puede deshacer.",
  "observability.deleteConfirm": "Eliminar flujo de registros",
  "observability.resetTitle":
    "Restablecer al flujo de registros predeterminado",
  "observability.resetBody":
    "{name} reenviará sus registros al valor predeterminado del espacio de trabajo, {endpoint}.",
  "observability.resetBodyNoDefault":
    "{name} no reenviará registros, porque el espacio de trabajo no tiene un destino predeterminado.",
  "observability.resetBodyPostgres":
    "{name} reenviará sus registros al destino de su Postgres, {endpoint}.",
  "observability.resetBodyPostgresDrop":
    "{name} no reenviará registros, porque su Postgres no reenvía ninguno.",
  "observability.resetConfirm": "Confirmar y restablecer",
  "observability.addTitle": "Añadir flujo de registros",
  "observability.editTitle": "Editar flujo de registros",
  "observability.dialogDescription":
    "Los endpoints syslog (HOST:PORT) reciben líneas RFC 5424 sobre TCP cifrado con TLS. Los endpoints HTTPS de Datadog y Loggly reciben JSON sobre HTTPS.",
  "observability.fieldEndpoint": "Punto de conexión de registros",
  "observability.fieldEndpointPlaceholder":
    "p. ej., logs.papertrailapp.com:34302",
  "observability.endpointInvalid":
    "El valor debe tener el formato host:puerto (p. ej., logs.papertrailapp.com:34302) o una URL http(s):// completa",
  "observability.fieldToken": "Token (opcional)",
  "observability.fieldTokenPlaceholder": "p. ej., tok_123",
  "observability.fieldTokenStoredPlaceholder": "•••••• (guardado)",
  "observability.fieldTokenHelp":
    "bex envía el token con cada línea de registro, si defines uno.",
  "observability.fieldTokenKeep":
    "Hay un token guardado. Déjalo en blanco para conservarlo.",
  "observability.fieldTokenWillDrop":
    "El token guardado se elimina al cambiar el punto de conexión. Introduce un token para seguir enviando uno.",
  "observability.docsLink":
    "Más información sobre los tokens en nuestra documentación.",
  "observability.cancel": "Cancelar",
  "observability.saveChanges": "Guardar cambios",
  "observability.addStream": "Añadir flujo de registros",
  "observability.overrideTitle": "Anular el flujo de registros predeterminado",
  "observability.overrideDescription":
    "Elige un servicio y luego a dónde van sus registros.",
  "observability.overrideDescriptionFor":
    "Elige a dónde van los registros de {name}.",
  "observability.fieldService": "Servicio",
  "observability.fieldServicePlaceholder": "Selecciona un servicio",
  "observability.overrideChoice":
    "Enviar a un nuevo flujo de registros o descartar los registros de este servicio",
  "observability.choiceSend": "Reenviar a un destino diferente",
  "observability.choiceSendHint":
    "Reenvía los registros del servicio a un flujo de registros específico, anulando el valor predeterminado del espacio de trabajo (si está definido).",
  "observability.choiceDrop": "No reenviar los registros de este servicio",
  "observability.choiceDropHint":
    "No reenvíes los registros del servicio a ningún flujo, anulando el valor predeterminado del espacio de trabajo (si está definido).",
  "observability.planScale": "Scale",
  "observability.planPro": "Pro",
  "observability.saveOverride": "Guardar anulación",
  "observability.defaultSaved": "Flujo de registros guardado",
  "observability.defaultSaveError": "No se pudo guardar el flujo de registros",
  "observability.defaultDeleted": "Flujo de registros eliminado",
  "observability.defaultDeleteError":
    "No se pudo eliminar el flujo de registros",
  "observability.overrideSaved": "Anulación guardada",
  "observability.overrideSaveError": "No se pudo guardar la anulación",
  "observability.overrideReset":
    "Restablecido al valor predeterminado del espacio de trabajo",
  "observability.overrideResetError": "No se pudo restablecer la anulación",
  "observability.serviceTitle": "Flujo de registros",
  "observability.serviceDescription":
    "Reenvía los logs de los servicios de bex a tu proveedor de registros externo.",
  "observability.serviceDestinationLabel": "Destino",
  "observability.serviceDestinationHelp":
    "Usa el log stream predeterminado de tu workspace o anúlalo para este servicio.",
  "observability.serviceEndpointLabel": "Endpoint de logs",
  "observability.serviceNoneExclude": "Ninguno: excluir logs",
  "observability.serviceOverrides":
    "Anula el valor predeterminado del workspace",
  "observability.serviceSetByDefault":
    "Definido por el valor predeterminado del workspace",
  "observability.serviceSetByPostgres":
    "Definido por el flujo de logs de Postgres",
  "observability.serviceUsingDefault":
    "Usa el valor predeterminado del workspace",
  "observability.serviceMenu": "Anular el log stream del servicio",
  "observability.serviceOverride": "Anular",
  "observability.metricsTitle": "Flujo de métricas",
  "observability.metricsDescription":
    "Envía las métricas de tus servicios en formato OpenTelemetry a tu proveedor de observabilidad.",
  "observability.metricsDestinationLabel": "Destino",
  "observability.metricsDestinationHelp":
    "Los servicios del workspace enviarán sus métricas a este destino.",
  "observability.metricsAdd": "Añadir destino",
  "observability.metricsManage": "Gestionar destino de métricas",
  "observability.metricsEdit": "Editar destino",
  "observability.metricsDelete": "Eliminar destino",
  "observability.metricsEndpoint": "Endpoint",
  "observability.metricsNeedPro":
    "Envía las métricas de tus servicios a tu proveedor de observabilidad con el plan Professional.",
  "observability.metricsUpgrade": "Mejorar plan",
  "observability.metricsAddTitle": "Añadir flujo de métricas",
  "observability.metricsEditTitle": "Editar flujo de métricas de {provider}",
  "observability.metricsDialogDescription":
    "bex envía las métricas OpenTelemetry de tus servicios a este destino en un par de minutos.",
  "observability.metricsProvider": "Proveedor de observabilidad",
  "observability.metricsProviderPlaceholder": "Selecciona un proveedor",
  "observability.metricsSelect": "Selecciona {field}",
  "observability.metricsRequired": "Campo obligatorio",
  "observability.metricsUrlInvalid": "No es una URL válida",
  "observability.metricsTokenStoredPlaceholder":
    "Déjalo en blanco para conservar el token guardado",
  "observability.metricsTokenKeep":
    "Hay un token guardado. Déjalo en blanco para conservarlo.",
  "observability.metricsAddConfirm": "Añadir destino",
  "observability.metricsDeleteTitle": "Eliminar flujo de métricas",
  "observability.metricsDeleteBody":
    "Los servicios dejarán de enviar métricas a {provider}. Esta acción no se puede deshacer.",
  "observability.metricsDeleteConfirm": "Eliminar flujo de métricas",
  "observability.metricsAdded":
    "Flujo de métricas añadido. Tu proveedor empezará a recibir las métricas en un par de minutos.",
  "observability.metricsUpdated":
    "Flujo de métricas actualizado. Los cambios se aplicarán en un par de minutos.",
  "observability.metricsRemoved":
    "Flujo de métricas eliminado. Los cambios se aplicarán en un par de minutos.",
  "observability.metricsSaveError": "No se pudo guardar el flujo de métricas.",
  "observability.metricsDeleteError":
    "No se pudo eliminar el flujo de métricas.",
};

export default esObservability;

const esAudit: Record<string, string> = {
  "audit.title": "Registro de auditoría",
  "audit.description":
    "Quién hizo qué en este espacio de trabajo, permitido o denegado, de más reciente a más antiguo. Visible solo para los administradores del espacio de trabajo.",
  "audit.columnTimestamp": "Marca de tiempo",
  "audit.columnActor": "Actor",
  "audit.columnSource": "Origen",
  "audit.columnAction": "Acción",
  "audit.columnStatus": "Estado",
  "audit.columnResource": "Recurso",
  "audit.changeRename": "Nombre {from} → {to}",
  "audit.changeDomain": "Dominio {domain}",
  "audit.changeEnvGroup": "Grupo de entorno {name}",
  "audit.changeEnvVars": "Variables {keys}",
  "audit.changeSecretFiles": "Archivos secretos {names}",
  "audit.changeGrantScopes": "Scopes {scopes}",
  "audit.changeInstance": "Instancia {instance}",
  "audit.statusAllowed": "Permitida",
  "audit.statusDenied": "Denegada",
  "audit.actorUnknown": "Desconocido",
  "audit.actorOutsider": "No es miembro",
  "audit.oauthDelegation": "{client} · {scopes}",
  "audit.loadMore": "Cargar más",
  "audit.emptyTitle": "Aún no hay eventos de auditoría",
  "audit.emptyBody":
    "Las acciones de escritura en este espacio de trabajo aparecerán aquí.",
  "audit.errorTitle": "No se pudo cargar el registro de auditoría",
  "audit.errorBody":
    "Algo salió mal al cargar el registro de auditoría de este espacio de trabajo. Inténtalo de nuevo.",
  "audit.unavailableTitle": "Registro de auditoría no configurado",
  "audit.unavailableBody":
    "Este despliegue de bex no tiene configurado un almacén de registro de auditoría.",
  "audit.planTitle": "Los registros de auditoría requieren el plan Pro",
  "audit.planBody":
    "Los registros de auditoría están disponibles en el plan Pro y superiores. Este espacio de trabajo está en Hobby.",
  "audit.exportStart": "Fecha de inicio (UTC)",
  "audit.exportEnd": "Fecha de fin (UTC)",
  "audit.exportCSV": "Exportar como CSV",
  "audit.exportHint":
    "Exporta hasta {days} días de eventos: marca de tiempo, actor, evento, estado y metadatos.",
  "audit.exportRangeOrder":
    "La fecha de fin debe ser igual o posterior a la fecha de inicio.",
  "audit.exportRangeTooLong":
    "Una exportación puede abarcar como máximo {days} días.",
  "audit.exportTooLarge":
    "Este rango tiene demasiados eventos para exportarlos de una vez. Elige un rango más corto.",
  "audit.exportFailed": "La exportación falló. Inténtalo de nuevo.",
  "audit.exportRangeMissing": "Elige una fecha de inicio y una de fin.",
};

export default esAudit;

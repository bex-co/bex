const esKeyValue: Record<string, string> = {
  "keyvalue.resourceType": "Key Value",
  "keyvalue.statTotal": "Total de almacenes Key Value",
  "keyvalue.statAvailable": "Disponibles",
  "keyvalue.statCreating": "Creándose",
  "keyvalue.cardTitle": "Key Value",
  "keyvalue.colName": "Nombre",
  "keyvalue.colStatus": "Estado",
  "keyvalue.colPlan": "Plan de cómputo",
  "keyvalue.colVersion": "Versión",
  "keyvalue.colCreated": "Creado",
  "keyvalue.colActions": "Acciones",
  "keyvalue.statusAvailable": "Disponible",
  "keyvalue.statusCreating": "Creándose",
  "keyvalue.statusRestarting": "Reiniciándose",
  "keyvalue.statusUnavailable": "No disponible",
  "keyvalue.statusSuspended": "Suspendido",
  "keyvalue.statusUnknown": "Desconocido",
  "keyvalue.statusReasonStatefulSetReadFailed":
    "No se pudo comprobar el estado de la carga de trabajo del Key Value.",
  "keyvalue.statusReasonStatefulSetFailed":
    "No se pudo actualizar la carga de trabajo del Key Value, por lo que no se aplicó el último cambio.",
  "keyvalue.statusReasonPVCReadFailed":
    "No se pudo comprobar el estado del volumen de almacenamiento.",
  "keyvalue.statusReasonPVCResizeFailed":
    "No se pudo cambiar el tamaño del volumen de almacenamiento del Key Value.",
  "keyvalue.statusReasonSecretFailed":
    "No se pudieron guardar los detalles de conexión del Key Value.",
  "keyvalue.statusReasonCredentialSecretFailed":
    "No se pudieron guardar las credenciales del Key Value.",
  "keyvalue.statusReasonSecretRecreateFailed":
    "No se pudieron reconstruir los detalles de conexión del Key Value.",
  "keyvalue.statusReasonServiceFailed":
    "No se pudo configurar la dirección interna del Key Value.",
  "keyvalue.statusReasonNetworkPolicyFailed":
    "No se pudo aplicar la política de red del Key Value.",
  "keyvalue.statusReasonBackupNetworkPolicyFailed":
    "No se pudo aplicar la política de red del trabajo de copia de seguridad.",
  "keyvalue.statusReasonBackupCronJobFailed":
    "No se pudo actualizar la programación de la copia de seguridad diaria.",
  "keyvalue.statusReasonTLSIssuerMissing":
    "No se puede habilitar el acceso público: no hay ningún emisor de certificados configurado.",
  "keyvalue.statusReasonCertificateFailed":
    "No se pudo emitir el certificado para el acceso público.",
  "keyvalue.statusReasonCertificateCleanupFailed":
    "No se pudo eliminar el certificado del acceso público.",
  "keyvalue.statusReasonStorageClassMissing":
    "El volumen de almacenamiento no tiene clase de almacenamiento, por lo que no puede crecer.",
  "keyvalue.statusReasonStorageClassNotFound":
    "No se encontró la clase de almacenamiento del volumen, por lo que no puede crecer.",
  "keyvalue.statusReasonStorageClassNotExpandable":
    "La clase de almacenamiento del volumen no permite que crezca.",
  "keyvalue.statusReasonStorageBlockedByQuota":
    "El volumen de almacenamiento no puede crecer: la cuota de almacenamiento del espacio de trabajo no tiene margen.",
  "keyvalue.statusReasonPersistenceTransitionFailed":
    "Falló la preparación de los datos almacenados para el inicio; los datos se conservan y se reintentará.",
  "keyvalue.statusReasonPersistenceSourceUnknown":
    "Se desconoce el modo de persistencia de los datos almacenados, por lo que el Key Value no puede iniciarse hasta que un operador de la plataforma lo confirme. No se modificó ningún dato.",
  "keyvalue.statusReasonStorageShrinkRejected":
    "El almacenamiento de Key Value solo crece: el volumen no puede ser menor que su tamaño actual.",
  "keyvalue.errorTitle": "No se pudieron cargar los almacenes Key Value",
  "keyvalue.errorBody":
    "La solicitud a bex-api falló. Comprueba tu conexión y vuelve a intentarlo.",
  "keyvalue.emptyTitle": "Aún no hay almacenes Key Value",
  "keyvalue.emptyBody":
    "Crea tu primer almacén Key Value administrado y aparecerá aquí.",
  "keyvalue.actionsMenu": "Acciones para {name}",
  "keyvalue.actionDelete": "Eliminar",
  "keyvalue.deleteConfirmTitle": "Eliminar instancia de Key Value",
  "keyvalue.deleteConfirmBody":
    "Esta acción no se puede deshacer. ¿Seguro que quieres eliminar esta instancia de Key Value?",
  "keyvalue.deleteConfirmPrompt":
    "Escribe {phrase} a continuación para confirmar.",
  "keyvalue.deleteCancel": "Cancelar",
  "keyvalue.deleteConfirm": "Eliminar instancia de Key Value",
  "keyvalue.deleteSuccess": "Eliminando {name}…",
  "keyvalue.deleteError": "No se pudo eliminar {name}. Inténtalo de nuevo.",
  "keyvalue.createButton": "Nuevo Key Value",
  "keyvalue.createTitle": "Nuevo Key Value",
  "keyvalue.createDescription":
    "Aprovisiona una instancia administrada de Valkey (compatible con Redis).",
  "keyvalue.fieldName": "Nombre",
  "keyvalue.fieldNamePlaceholder": "example-key-value-name",
  "keyvalue.fieldNameError":
    "Introduce un nombre de hasta 100 caracteres, sin saltos de línea ni caracteres de control.",
  "keyvalue.fieldPlan": "Plan de cómputo",
  "keyvalue.fieldMaxmemoryPolicy": "Política de maxmemory",
  "keyvalue.fieldMaxmemoryRecommended": "(recomendada para cachés)",
  "keyvalue.fieldMaxmemoryPolicyHint":
    "Cómo se expulsan las claves cuando el almacén alcanza su límite de memoria.",
  "keyvalue.fieldPersistenceMode": "Modo de persistencia",
  "keyvalue.fieldPersistenceModeHint":
    "Cómo se persisten los datos en disco para que sobrevivan a un reinicio.",
  "keyvalue.persistenceJournalSnapshot": "Journal + Snapshot",
  "keyvalue.persistenceSnapshot": "Solo Snapshot",
  "keyvalue.persistenceOff": "Desactivada",
  "keyvalue.fieldPublic": "Acceso público",
  "keyvalue.fieldPublicHint":
    "Permite conexiones desde fuera de tu red privada mediante TLS.",
  "keyvalue.createCancel": "Cancelar",
  "keyvalue.createSubmit": "Crear instancia de Key Value",
  "keyvalue.createSuccess": "Creando {name}…",
  "keyvalue.createError": "No se pudo crear {name}. Inténtalo de nuevo.",
  "keyvalue.capLimitTitle": "Se alcanzó el límite de Key Value",
  "keyvalue.capLimitUpgrade": "Mejorar plan",
  "keyvalue.metaTitle": "Detalles",
  "keyvalue.metaId": "ID",
  "keyvalue.metaStatus": "Estado",
  "keyvalue.metaPlan": "Plan de cómputo",
  "keyvalue.metaConnectionLimit": "Límite de conexiones",
  "keyvalue.metaVersion": "Versión",
  "keyvalue.metaPublic": "Acceso público",
  "keyvalue.metaExternalHost": "Host externo",
  "keyvalue.metaCreated": "Creado",
  "keyvalue.yes": "Sí",
  "keyvalue.publicPending":
    "Sí (abriendo endpoint externo: certificado pendiente)",
  "keyvalue.publicFailed":
    "Sí (aún no accesible: falló la emisión del certificado)",
  "keyvalue.no": "No",
  "keyvalue.connTitle": "Conexiones",
  "keyvalue.connDescription":
    "Cadenas de conexión de este almacén Key Value. Solo se muestran cuando lo pides, nunca de forma automática.",
  "keyvalue.internalAuthOff":
    "Las conexiones internas no requieren contraseña.",
  "keyvalue.internalAuthOn": "Las conexiones internas requieren la contraseña.",
  "keyvalue.internalAuthEnable": "Habilitar autenticación interna",
  "keyvalue.internalAuthConfirmTitle": "¿Habilitar la autenticación interna?",
  "keyvalue.internalAuthConfirmBody":
    "Todas las conexiones internas necesitarán la contraseña. Las conexiones existentes que usen la URL sin autenticación dejarán de funcionar, y los servicios vinculados adoptarán la nueva URL en su próximo despliegue; actualízalos a la URL que aparece en la información de conexión. Esta acción no se puede deshacer.",
  "keyvalue.internalAuthEnabled":
    "Autenticación interna habilitada para {name}.",
  "keyvalue.internalAuthError":
    "No se pudo habilitar la autenticación interna. Inténtalo de nuevo.",
  "keyvalue.connReveal": "Mostrar información de conexión",
  "keyvalue.connHide": "Ocultar información de conexión",
  "keyvalue.connInternal": "URL interna de Key Value",
  "keyvalue.connExternal": "URL externa de Key Value",
  "keyvalue.connExternalPending":
    "Se está habilitando el acceso externo: se está emitiendo un certificado de confianza pública (suele tardar unos minutos). La URL externa y el comando de la CLI conectan cuando el almacén acepta conexiones TLS; hasta entonces solo es accesible desde tus servicios, con la URL interna. Oculta y vuelve a mostrar para actualizar.",
  "keyvalue.connExternalFailed":
    "La URL externa y el comando de la CLI aún no conectan: falló la emisión del certificado de confianza pública de este almacén, y bex lo reintenta automáticamente. Hasta que se logre, el almacén solo es accesible desde tus servicios, con la URL interna.",
  "keyvalue.connExternalUnavailable":
    "No es público. Añade una regla de IP de entrada en Redes para habilitar el acceso externo.",
  "keyvalue.connCli": "Comando de Valkey CLI",
  "keyvalue.connErrorTitle": "No se pudo cargar la información de conexión",
  "keyvalue.connErrorBody":
    "Puede que el almacén aún se esté aprovisionando o que no tengas permiso para ver sus credenciales.",
  "keyvalue.copied": "Copiado al portapapeles",
  "keyvalue.copyError": "No se pudo copiar al portapapeles",
  "keyvalue.dangerDelete": "Eliminar instancia de Key Value",
  "keyvalue.actionSuspend": "Suspender instancia de Key Value",
  "keyvalue.actionResume": "Reanudar instancia de Key Value",
  "keyvalue.confirmSuspendTitle": "Suspender instancia de Key Value",
  "keyvalue.confirmSuspendBody":
    "¿Seguro que quieres suspender esta instancia de Key Value?",
  "keyvalue.confirmSuspendDetail":
    "Confirma que quieres suspender {name}. Las conexiones activas se cerrarán y podrás reanudarla en cualquier momento. La conservación de datos depende del modo de persistencia: Desactivada pierde todos los datos; Solo Snapshot conserva los datos hasta el último snapshot; Journal + Snapshot conserva las escrituras hasta aproximadamente el último segundo.",
  "keyvalue.confirmSuspendPrompt":
    "Escribe {phrase} a continuación para confirmar.",
  "keyvalue.confirmCancel": "Cancelar",
  "keyvalue.toastSuspendSuccess": "Suspendiendo {name}…",
  "keyvalue.toastSuspendError":
    "No se pudo suspender {name}. Inténtalo de nuevo.",
  "keyvalue.toastResumeSuccess": "Reanudando {name}…",
  "keyvalue.toastResumeError":
    "No se pudo reanudar {name}. Inténtalo de nuevo.",
  "keyvalue.planTitle": "Plan de cómputo",
  "keyvalue.planDescription":
    "Cambia a un plan de cómputo mayor; una instancia de Key Value no puede pasar a una menor. El cambio reinicia el almacén, que no está disponible durante uno o dos minutos. Los datos sobreviven según el modo de persistencia; un almacén con la persistencia desactivada pierde todas las claves.",
  "keyvalue.planDowngradeUnavailable":
    "Una instancia de Key Value no puede pasar a un plan de cómputo menor. Crea una instancia nueva con este plan y traslada tus datos a ella.",
  "keyvalue.planPausedReason":
    "El plan de Key Value “{name}” no está disponible temporalmente; elige {largest} o un plan menor.",
  "keyvalue.planPickerSave": "Guardar",
  "keyvalue.planPickerCancel": "Cancelar",
  "keyvalue.reviewComputeLead": "Revisa tu selección de cómputo.",
  "keyvalue.reviewUnavailable":
    "Tu instancia de Key Value no estará disponible mientras se actualiza.",
  "keyvalue.freePlanNote":
    "Las instancias gratuitas no tienen un disco persistente. Cada vez que una instancia se reinicia, se pierden todos sus datos. Solo puede haber una instancia gratuita de Key Value activa en cada espacio de trabajo.",
  "keyvalue.reviewFreeDataLoss":
    "Las instancias gratuitas no tienen persistencia, así que se eliminarán todos los datos existentes.",
  "keyvalue.persistenceFreeHint":
    "Las instancias gratuitas no tienen un disco persistente, así que la persistencia está desactivada.",
  "keyvalue.reviewUpgradeCompute": "Mejorar cómputo",
  "keyvalue.restartConfirmDataLoss":
    "La persistencia está desactivada, por lo que el reinicio elimina todas las claves de {name}. Esta acción no se puede deshacer.",
  "keyvalue.restartConfirmDataLossUnknown":
    "Se desconoce el modo de persistencia de este almacén. Si está desactivada, el reinicio elimina todas las claves de {name}. Esta acción no se puede deshacer.",
  "keyvalue.planPickerSuccess": "Actualizando el plan a {name}…",
  "keyvalue.planPickerError":
    "No se pudo actualizar el plan. Inténtalo de nuevo.",
  "keyvalue.maxmemoryTitle": "Política de maxmemory",
  "keyvalue.maxmemoryDescription":
    "Cambia cómo se expulsan las claves cuando el almacén alcanza su límite de memoria. La nueva política se aplica al almacén en ejecución sin reiniciarlo.",
  "keyvalue.maxmemoryLabel": "Política de maxmemory",
  "keyvalue.maxmemoryEdit": "Editar política de maxmemory",
  "keyvalue.maxmemorySuccess":
    "Actualizando la política de maxmemory a {policy}…",
  "keyvalue.maxmemoryError":
    "No se pudo actualizar la política de maxmemory. Inténtalo de nuevo.",
  "keyvalue.persistenceTitle": "Modo de persistencia",
  "keyvalue.persistenceDescription":
    "Cambiar de modo reinicia el almacén e interrumpe las conexiones mientras se preparan los datos. Cambiar entre Journal + Snapshot y Solo Snapshot conserva los datos. Cambiar a Desactivada o desde ella descarta todos los datos.",
  "keyvalue.persistenceLabel": "Modo de persistencia",
  "keyvalue.persistenceEdit": "Editar modo de persistencia",
  "keyvalue.persistenceSuccess":
    "Actualizando el modo de persistencia a {mode}…",
  "keyvalue.persistenceConfirmTitle":
    "¿Eliminar todos los datos y cambiar la persistencia?",
  "keyvalue.persistenceConfirmDescription":
    "Cambiar a Desactivada o desde ella elimina todos los datos de {name} y reinicia el almacén. Esta acción no se puede deshacer.",
  "keyvalue.persistenceConfirmAction": "Eliminar datos y cambiar de modo",
  "keyvalue.persistenceError":
    "No se pudo actualizar el modo de persistencia. Inténtalo de nuevo.",
  "keyvalue.networkingTitle": "Redes",
  "keyvalue.networkingDescription":
    "Restringe qué IP de origen pueden acceder al endpoint externo.",
  "keyvalue.networkingHint":
    "Guardar reglas CIDR habilita el acceso externo para las IP de origen que coincidan. Guardar una lista vacía bloquea las conexiones externas. El acceso interno no cambia.",
  "keyvalue.networkingHintRestart":
    "Guardar reglas CIDR habilita el acceso externo para las IP de origen que coincidan. Este almacén nunca ha tenido acceso externo, por lo que el primer guardado lo reinicia y las conexiones se interrumpen hasta un minuto. Guardar una lista vacía bloquea las conexiones externas.",
  "keyvalue.networkingRestartConfirmTitle":
    "¿Eliminar todos los datos y habilitar el acceso externo?",
  "keyvalue.networkingRestartConfirmDescription":
    "Habilitar el acceso externo reinicia {name} por primera vez. Su modo de persistencia es Desactivada, por lo que el reinicio elimina todos los datos. Esta acción no se puede deshacer.",
  "keyvalue.networkingRestartConfirmAction": "Eliminar datos y guardar reglas",
  "keyvalue.networkingInternalOnly":
    "Las conexiones externas están deshabilitadas. Guarda una o más reglas de IP para habilitar el acceso.",
  "keyvalue.networkingEmpty":
    "No hay reglas de IP. Guarda una lista vacía para bloquear las conexiones externas.",
  "keyvalue.networkingAdd": "Añadir",
  "keyvalue.networkingEntryDescription": "Descripción (opcional)",
  "keyvalue.networkingCIDR": "Nuevo bloque CIDR",
  "keyvalue.networkingCIDRRule": "Bloque CIDR de la regla {number}",
  "keyvalue.networkingDescriptionLabel": "Descripción de la nueva regla",
  "keyvalue.networkingDescriptionRule": "Descripción de la regla {number}",
  "keyvalue.networkingRemove": "Quitar {cidr}",
  "keyvalue.networkingMoveUp": "Subir {cidr}",
  "keyvalue.networkingMoveDown": "Bajar {cidr}",
  "keyvalue.networkingInvalid":
    "Introduce bloques CIDR IPv4 o IPv6 válidos y únicos.",
  "keyvalue.networkingSave": "Guardar lista",
  "keyvalue.networkingSaved": "Lista actualizada.",
  "keyvalue.networkingError":
    "No se pudo guardar la lista. Inténtalo de nuevo.",
  "keyvalue.nameEdit": "Editar nombre de Key Value",
  "keyvalue.nameDescription":
    "Cambia el nombre para mostrar. El ID de Key Value y todos los detalles de conexión siguen igual.",
  "keyvalue.nameSuccess": "Almacén Key Value renombrado a {name}.",
  "keyvalue.nameError":
    "No se pudo renombrar el almacén Key Value. Inténtalo de nuevo.",
  "keyvalue.nameConflict":
    "Ya existe un almacén Key Value con ese nombre en este espacio de trabajo.",
  "keyvalue.nameInvalid":
    "Introduce un nombre de hasta 100 caracteres, sin saltos de línea ni caracteres de control.",
  // --- Sidebar and page headings (w3/m649) ---
  "keyvalue.navInfo": "Información",
  "keyvalue.navLogs": "Logs",
  "keyvalue.navMetrics": "Métricas",
  "keyvalue.logsRangeLabel": "Intervalo de tiempo",
  "keyvalue.logsLoading": "Cargando logs…",
  "keyvalue.logsEmptyTitle": "No hay líneas de log",
  "keyvalue.logsEmptyBody":
    "No hay líneas de log en este intervalo de tiempo. Valkey registra eventos del espacio de claves, consultas lentas y mensajes de inicio.",
  "keyvalue.fieldNameDescription":
    "Un nombre único para tu instancia de Key Value.",
  "keyvalue.fieldPlanDescription":
    "Determina la RAM disponible y el límite de conexiones de la instancia.",
  "keyvalue.connectInternalTitle": "URL interna de Redis",
  "keyvalue.connectExternalTitle": "URL externa de Redis",
  "keyvalue.connectCliTitle": "Comando de Redis CLI",
  "keyvalue.connectExternalPending":
    "Se está habilitando el acceso externo: se está emitiendo un certificado de confianza pública (suele tardar unos minutos). La URL externa y el comando de la CLI conectan cuando el almacén acepta conexiones TLS; hasta entonces solo es accesible desde tus servicios, con la URL interna. Vuelve a abrir Conectar para actualizar.",
};

export default esKeyValue;

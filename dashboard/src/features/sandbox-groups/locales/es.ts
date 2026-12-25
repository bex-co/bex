const esSandboxGroups: Record<string, string> = {
  "sandboxGroups.createTitle": "Nuevo grupo de sandbox",
  "sandboxGroups.createDescription":
    "Un grupo de sandbox limita cuántos de sus sandboxes pueden estar activos a la vez. Los nombres de grupo deben ser únicos dentro de tu espacio de trabajo.",
  "sandboxGroups.fieldName": "Nombre",
  "sandboxGroups.fieldNamePlaceholder":
    "Un nombre único para tu grupo de sandbox",
  "sandboxGroups.projectAssignmentDescription":
    "Añade este grupo de sandbox a un proyecto y un entorno una vez creado.",
  "sandboxGroups.createCancel": "Cancelar",
  "sandboxGroups.createSubmit": "Crear grupo de sandbox",
  "sandboxGroups.createError":
    "No se pudo crear el grupo de sandbox. ¿Intentar de nuevo?",
  "sandboxGroups.errorNameTaken": "El nombre ya está en uso",
  "sandboxGroups.errorNameInvalid":
    "El nombre del grupo debe tener de 1 a {max} caracteres, sin espacios al principio ni al final y sin caracteres de control.",
  "sandboxGroups.errorLimitReached_one":
    "Este espacio de trabajo ya tiene el máximo de {count} grupo de sandbox.",
  "sandboxGroups.errorLimitReached_many":
    "Este espacio de trabajo ya tiene el máximo de {count} de grupos de sandbox.",
  "sandboxGroups.errorLimitReached_other":
    "Este espacio de trabajo ya tiene el máximo de {count} grupos de sandbox.",
  "sandboxGroups.errorLimitReachedGeneric":
    "Este espacio de trabajo ha alcanzado su límite de grupos de sandbox.",
  "sandboxGroups.errorLimitTitle": "Se alcanzó el límite de grupos de sandbox",
  "sandboxGroups.errorPaymentTitle": "Se requiere un método de pago",
  "sandboxGroups.errorPaymentRequired":
    "Añade un método de pago a este espacio de trabajo para crear sandboxes.",
  "sandboxGroups.addPaymentMethodAction": "Añadir método de pago",
  "sandboxGroups.previewBadge": "Vista previa",
  "sandboxGroups.createdTitle": "Grupo de sandbox creado",
  "sandboxGroups.createdDescription":
    "{name} está listo. Pasa su ID como sandboxGroupId cuando crees un sandbox en él.",
  "sandboxGroups.createdDone": "Listo",
  "sandboxGroups.fieldId": "ID",
  "sandboxGroups.fieldDefault": "Grupo predeterminado",
  "sandboxGroups.defaultYes": "Sí",
  "sandboxGroups.defaultNo": "No",
  "sandboxGroups.fieldConcurrencyLimit": "Límite de concurrencia",
  "sandboxGroups.copyId": "Copiar ID del grupo de sandbox",
  "sandboxGroups.copied": "ID del grupo de sandbox copiado",
  "sandboxGroups.copyError": "No se pudo copiar el ID del grupo de sandbox",
  "sandboxGroups.environmentLoading": "Cargando entornos",
  "sandboxGroups.environmentsError":
    "No se pudieron cargar tus entornos. Aun así puedes crear el grupo sin entorno.",
  "sandboxGroups.errorEnvironmentGone":
    "Ese entorno ya no existe. Elige otro o ninguno.",
  "sandboxGroups.pageTitle": "Grupos de sandbox",
  "sandboxGroups.pageDescription":
    "Administra los límites de concurrencia y las credenciales salientes intermediadas de cada grupo.",
  "sandboxGroups.resourceType": "Grupo de sandbox",
  "sandboxGroups.backToList": "Volver a los grupos de sandbox",
  "sandboxGroups.defaultBadge": "Predeterminado",
  "sandboxGroups.statusReady": "Listo",
  "sandboxGroups.listLoadError":
    "No se pudieron cargar los grupos de sandbox. Inténtalo de nuevo.",
  "sandboxGroups.listEmptyTitle": "Todavía no hay grupos de sandbox",
  "sandboxGroups.listEmptyDescription":
    "Crea un grupo de sandbox para definir límites de concurrencia y configurar credenciales salientes.",
  "sandboxGroups.manageCredentialsButton": "Credenciales",
  "sandboxGroups.detailLoadError":
    "No se pudo cargar este grupo de sandbox. Inténtalo de nuevo.",
  "sandboxGroups.credColActions": "Acciones",
  "sandboxGroups.credPageDescription":
    "Mantén tus secretos a salvo. La intermediación de credenciales añade credenciales a las solicitudes salientes que coincidan de cada sandbox de este grupo, para que el código de tu sandbox nunca las vea.",
  "sandboxGroups.credRules": "Reglas",
  "sandboxGroups.credAddRule": "Añadir regla",
  "sandboxGroups.credLimitReached":
    "Este grupo alcanzó el límite de {max} reglas.",
  "sandboxGroups.credSaved": "Credencial guardada.",
  "sandboxGroups.credRestored": "Versión de la credencial restaurada.",
  "sandboxGroups.credDeleted": "Credencial eliminada.",
  "sandboxGroups.credLoadError": "No se pudieron cargar las credenciales.",
  "sandboxGroups.credEmptyTitle": "Aún no hay reglas",
  "sandboxGroups.credEmptyAdmin":
    "Añade una regla para elegir qué solicitudes salientes reciben una credencial.",
  "sandboxGroups.credEmptyReadOnly":
    "Pide a un administrador del espacio de trabajo que añada una regla para este grupo de sandboxes.",
  "sandboxGroups.credNoViewPermission":
    "No tienes permiso para ver las credenciales de este grupo de sandboxes.",
  "sandboxGroups.credDisabled": "Deshabilitada",
  "sandboxGroups.credEnabled": "Habilitada",
  "sandboxGroups.credAllMethods": "Todos los métodos",
  "sandboxGroups.credAllPaths": "Todas las rutas",
  "sandboxGroups.credActionsLabel": "Acciones para {id}",
  "sandboxGroups.credMenuHistory": "Historial de versiones",
  "sandboxGroups.credMenuEdit": "Editar credencial",
  "sandboxGroups.credMenuDelete": "Eliminar credencial",
  "sandboxGroups.credDeleteTitle": "¿Eliminar la credencial?",
  "sandboxGroups.credDeleteBody":
    "Las solicitudes que coincidan dejarán de recibir esta credencial. También se eliminarán sus versiones conservadas.",
  "sandboxGroups.credDeleteError":
    "No se pudo eliminar la credencial. Inténtalo de nuevo.",
  "sandboxGroups.credNewRuleTitle": "Nueva regla",
  "sandboxGroups.credStepProviderHelp": "¿Qué tipo de credencial es?",
  "sandboxGroups.credPresetCustom": "Personalizado",
  "sandboxGroups.credStepBasics": "Información básica",
  "sandboxGroups.credStepBasicsHelp":
    "Ponle nombre a tu credencial y añade su valor secreto.",
  "sandboxGroups.credStepMatching": "Coincidencia de tráfico",
  "sandboxGroups.credStepMatchingHelp":
    "Elige las solicitudes que deben recibir credenciales.",
  "sandboxGroups.credStepInjection": "Inyección de credenciales",
  "sandboxGroups.credStepInjectionHelp":
    "Selecciona los valores que se añadirán a las solicitudes que coincidan.",
  "sandboxGroups.credStepReview": "Resumen",
  "sandboxGroups.credStepReviewHelp":
    "Revisa y crea tu regla de coincidencia de tráfico.",
  "sandboxGroups.credSetUpProvider": "Configurar {provider}",
  "sandboxGroups.credSetUpCustom": "Configurar credencial",
  "sandboxGroups.credSetUpKeys":
    "Abre <a>{name}</a> y crea una clave de API. Compártela aquí.",
  "sandboxGroups.credKeysBex": "la configuración de tu cuenta de bex",
  "sandboxGroups.credKeysOpenAI": "el panel de OpenAI",
  "sandboxGroups.credKeysGoogle": "Google AI Studio",
  "sandboxGroups.credKeysAnthropic": "Claude Console",
  "sandboxGroups.credKeysGithub": "la configuración de tokens de GitHub",
  "sandboxGroups.credFieldId": "ID de credencial",
  "sandboxGroups.credRequired": "Obligatorio",
  "sandboxGroups.credIdInvalid":
    "Usa caracteres seguros para URL; los ID no pueden empezar por rnd-.",
  "sandboxGroups.credReplaceSecret": "Reemplazar valor secreto",
  "sandboxGroups.credFieldSecret": "Valor secreto",
  "sandboxGroups.credSecretHelp":
    "Los valores son de solo escritura y no se pueden recuperar. Se permite un valor vacío.",
  "sandboxGroups.credSecretInvalid":
    "Usa como máximo 5 KiB sin saltos de línea ni caracteres nulos.",
  "sandboxGroups.credHostName": "Nombre de host",
  "sandboxGroups.credHostHelp":
    "Nombre de host público exacto, sin esquema, puerto ni comodín.",
  "sandboxGroups.credHostReadOnlyHelp":
    "Para cambiar el dominio se necesita permiso para administrar secretos.",
  "sandboxGroups.credHostInvalid":
    "Introduce un nombre de host sin esquema, puerto ni comodín.",
  "sandboxGroups.credAdditionalConditions": "Condiciones adicionales",
  "sandboxGroups.credMethodsLegend": "Métodos HTTP",
  "sandboxGroups.credMethodsHelp":
    "Elige qué métodos de solicitud pueden usar esta credencial.",
  "sandboxGroups.credPaths": "Rutas",
  "sandboxGroups.credPathsHelp":
    "Una ruta por línea. Déjalo en blanco para permitir todas las rutas.",
  "sandboxGroups.credPathsInvalid":
    "Usa rutas que empiecen por /, con comodines para coincidir con uno o más segmentos de la ruta de la solicitud",
  "sandboxGroups.credPathExamples": "Ejemplos de rutas",
  "sandboxGroups.credPathExamplesHelp":
    "Una ruta puede usar comodines para coincidir con uno o más segmentos de la ruta de la solicitud.",
  "sandboxGroups.credPathExamplesPath": "Ruta",
  "sandboxGroups.credPathExamplesDescription": "Descripción",
  "sandboxGroups.credPathExampleExact":
    "Coincide con las solicitudes exactamente a la ruta <c>/user</c>.",
  "sandboxGroups.credPathExampleOne":
    "Coincide con las solicitudes con exactamente un segmento entre <c>/users</c> y <c>/repos</c> (p. ej., <c>/users/example/repos</c>).",
  "sandboxGroups.credPathExampleMany":
    "Coincide con las solicitudes con uno o más segmentos entre <c>/users</c> y <c>/repos</c>.",
  "sandboxGroups.credValues": "Valores",
  "sandboxGroups.credValuesHelp":
    "Usa {token} donde va el secreto, por ejemplo Bearer {token}.",
  "sandboxGroups.credInjectionType": "Tipo de inyección",
  "sandboxGroups.credInjectionHeader": "Encabezado",
  "sandboxGroups.credInjectionBasic": "Autenticación básica",
  "sandboxGroups.credInjectionCookie": "Cookie HTTP",
  "sandboxGroups.credInjectionQuery": "Parámetro de consulta",
  "sandboxGroups.credHeaderName": "Nombre del encabezado",
  "sandboxGroups.credCookieName": "Nombre de la cookie",
  "sandboxGroups.credQueryName": "Nombre del parámetro de consulta",
  "sandboxGroups.credTemplate": "Plantilla de valor",
  "sandboxGroups.credTemplateInvalid":
    "Incluye {token} como máximo cinco veces, sin otras sustituciones.",
  "sandboxGroups.credCurrentSecret": "Valor secreto actual",
  "sandboxGroups.credMethods": "Métodos",
  "sandboxGroups.credRequestsMatching": "Solicitudes que coinciden",
  "sandboxGroups.credEdit": "Editar",
  "sandboxGroups.credEditRequestsMatching": "Editar solicitudes que coinciden",
  "sandboxGroups.credEditAdditionalConditions":
    "Editar condiciones adicionales",
  "sandboxGroups.credEditValues": "Editar valores",
  "sandboxGroups.credBack": "Atrás",
  "sandboxGroups.credContinue": "Continuar",
  "sandboxGroups.credCreateRule": "Crear regla",
  "sandboxGroups.credSave": "Guardar",
  "sandboxGroups.credSaveError":
    "No se pudo guardar la credencial. Revisa la configuración y tus permisos e inténtalo de nuevo.",
  "sandboxGroups.credDiscardTitle": "¿Descartar los cambios sin guardar?",
  "sandboxGroups.credDiscardBody":
    "Tus cambios en esta credencial no se han guardado.",
  "sandboxGroups.credKeepEditing": "Seguir editando",
  "sandboxGroups.credDiscard": "Descartar",
  "sandboxGroups.credUnsavedLabel": "credencial",
  "sandboxGroups.credUpdatedOn": "Actualizada el {date}",
  "sandboxGroups.credNoVersion": "No hay ninguna versión disponible",
  "sandboxGroups.credSettingsNav": "Configuración de la credencial",
  "sandboxGroups.credHistoryLabel": "Historial de {id}",
  "sandboxGroups.credHistoryDescription":
    "Configuración e historial de versiones de la credencial. Los valores secretos nunca se muestran.",
  "sandboxGroups.credInjection": "Inyección",
  "sandboxGroups.credHistoryError":
    "No se pudo cargar el historial de versiones.",
  "sandboxGroups.credVersionsHeading": "Versiones",
  "sandboxGroups.credVersionsHelp":
    "Al restaurar se crea una nueva revisión con la configuración y el valor secreto de la versión seleccionada.",
  "sandboxGroups.credNoVersions": "No hay versiones conservadas.",
  "sandboxGroups.credVersion": "Versión {version}",
  "sandboxGroups.credVersionCurrent": "Versión {version} (actual)",
  "sandboxGroups.credRestoreVersion": "Restaurar versión {version}",
  "sandboxGroups.credFingerprint": "Huella digital: {fingerprint}",
  "sandboxGroups.credRestoredFrom": "Restaurada desde la versión {version}",
  "sandboxGroups.credRestoreTitle": "¿Restaurar la versión {version}?",
  "sandboxGroups.credRestoreBody":
    "Esto reemplaza la configuración y el secreto actuales de {id}. Las solicitudes que coincidan usarán la credencial restaurada.",
  "sandboxGroups.credRestoreConfirm": "Restaurar versión",
  "sandboxGroups.credRestoreError":
    "No se pudo restaurar esta versión. Es posible que ya no se conserve. Cierra y vuelve a abrir el historial de versiones para actualizarlo.",
  "sandboxGroups.credErrorExists":
    'Ya existe una credencial con el ID "{id}" en este grupo.',
  "sandboxGroups.credErrorBusy":
    "Hay otra actualización de credenciales en curso en este grupo. Reintenta en unos segundos.",
  "sandboxGroups.credErrorUnavailable":
    "El almacenamiento de credenciales no está disponible en este momento.",
  "sandboxGroups.credErrorVersionNotFound":
    "Esa versión de la credencial ya no se conserva.",
};

export default esSandboxGroups;

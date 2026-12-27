const esEnvGroups: Record<string, string> = {
  "envGroups.resourceType": "Grupo de entorno",
  "envGroups.pageTitle": "Grupos de entorno",
  "envGroups.pageDescription":
    "Comparte variables de entorno y archivos secretos entre servicios.",
  "envGroups.newButton": "Nuevo grupo de entorno",
  "envGroups.createVarsTitle": "Variables de entorno",
  "envGroups.createVarsDescription":
    "Define valores literales o genera secretos robustos durante la creación.",
  "envGroups.varKeyLabel": "Clave",
  "envGroups.varKeyPlaceholder": "API_TOKEN",
  "envGroups.varValueLabel": "Valor",
  "envGroups.varValuePlaceholder": "Valor secreto",
  "envGroups.generateValue": "Generar",
  "envGroups.addInitialVar": "Añadir variable de entorno",
  "envGroups.importEnv": "Importar desde .env",
  "envGroups.createFilesTitle": "Archivos secretos",
  "envGroups.createFilesDescription":
    "Los archivos se cifran y se montan en /etc/secrets.",
  "envGroups.fileNameLabel": "Nombre del archivo",
  "envGroups.fileNamePlaceholder": "credentials.json",
  "envGroups.fileContentLabel": "Contenido",
  "envGroups.fileContentPlaceholder": "Contenido del archivo",
  "envGroups.addInitialFile": "Añadir archivo secreto",
  "envGroups.servicesLoading": "Cargando servicios del espacio de trabajo…",
  "envGroups.invalidInitialContents":
    "Corrige las variables y los archivos marcados arriba antes de crear el grupo.",
  "envGroups.nameLabel": "Nombre del grupo",
  "envGroups.namePlaceholder": "shared-production",
  "envGroups.invalidName": "Introduce un nombre de grupo.",
  "envGroups.cancel": "Cancelar",
  "envGroups.createSubmit": "Crear grupo de entorno",
  "envGroups.emptyTitle": "No tienes grupos de entorno.",
  "envGroups.emptyBody":
    "Crea un grupo para administrar la configuración compartida antes de vincularlo a un servicio.",
  "envGroups.serviceCount_one": "{count} servicio vinculado",
  "envGroups.serviceCount_many": "{count} de servicios vinculados",
  "envGroups.serviceCount_other": "{count} servicios vinculados",
  "envGroups.metadataTitle": "Metadatos del grupo",
  "envGroups.ownerLabel": "Propietario",
  "envGroups.environmentLabel": "Entorno",
  "envGroups.workspaceLabel": "Espacio de trabajo",
  "envGroups.workspaceScope": "Espacio de trabajo (sin entorno)",
  "envGroups.environmentLookupLoading": "Cargando entorno…",
  "envGroups.environmentLookupFailed": "No se pudo cargar el entorno",
  "envGroups.unknownEnvironment": "Entorno desconocido ({id})",
  "envGroups.createdAtLabel": "Creado",
  "envGroups.updatedAtLabel": "Actualizado",
  "envGroups.availabilityLabel": "Estado",
  "envGroups.availabilityBusy": "Guardado en curso: reintenta en breve",
  "envGroups.availabilityRepairRequired":
    "Se necesita recuperación: {support} si persiste",
  "envGroups.unavailableTitle": "Grupos de entorno no disponibles",
  "envGroups.unavailableBody":
    "El almacén de secretos no está configurado para este despliegue.",
  "envGroups.forbiddenTitle": "No autorizado",
  "envGroups.forbiddenBody":
    "No tienes permiso para ver ni administrar grupos de entorno.",
  "envGroups.genericTitle": "No se pudieron cargar los grupos de entorno",
  "envGroups.genericBody": "Algo salió mal. Inténtalo de nuevo.",
  "envGroups.errorTitle": "No se pudo cargar el contenido del grupo",
  "envGroups.errorBody": "Algo salió mal. Inténtalo de nuevo.",
  "envGroups.backToList": "Volver a los grupos de entorno",
  "envGroups.renameButton": "Renombrar",
  "envGroups.manageButton": "Administrar",
  "envGroups.moveButton": "Mover grupo",
  "envGroups.moveTitle": "Mover grupo de entorno",
  "envGroups.moveDescription":
    "Elige un entorno compatible o devuelve este grupo al ámbito del espacio de trabajo.",
  "envGroups.moveSubmit": "Mover grupo",
  "envGroups.moveSuccess": "Grupo de entorno movido",
  "envGroups.moveSuccessEnvironment":
    "Se movió {name} al entorno {environment} de {project}.",
  "envGroups.moveSuccessWorkspace": "Se movió {name} a {workspace}.",
  "envGroups.moveError": "No se pudo mover el grupo",
  "envGroups.cloneButton": "Clonar grupo",
  "envGroups.cloneEnvGroupButton": "Clonar grupo de entorno",
  "envGroups.cloneTitle": "Clonar grupo de entorno",
  "envGroups.cloneDescription":
    "Copia las variables y los archivos a un grupo nuevo. Los vínculos de servicio no se copian.",
  "envGroups.cloneSubmit": "Clonar grupo",
  "envGroups.cloneSuccess": "{name} clonado",
  "envGroups.cloneSuccessEnvironment":
    "Se clonó {name} en el entorno {environment} de {project} como {cloneName}.",
  "envGroups.cloneSuccessWorkspace":
    "Se clonó {name} en {workspace} como {cloneName}.",
  "envGroups.cloneError": "No se pudo clonar el grupo",
  "envGroups.environmentPlaceholder": "Selecciona un entorno",
  "envGroups.renameTitle": "Renombrar grupo de entorno",
  "envGroups.renameDescription":
    "Renombrar conserva las variables, los archivos y los vínculos de servicio del grupo.",
  "envGroups.renameSubmit": "Guardar nombre",
  "envGroups.deleteButton": "Eliminar grupo",
  "envGroups.deleteTitle": "Eliminar grupo de entorno",
  "envGroups.deleteDescription":
    "Esta acción no se puede deshacer. ¿Seguro que quieres eliminar este grupo de entorno?",
  "envGroups.deleteDescriptionLinked":
    "Esta acción no se puede deshacer. Si eliminas este grupo, todos los servicios vinculados perderán el acceso a él. También se iniciará un despliegue en los servicios vinculados que tengan activado el despliegue automático. ¿Seguro que quieres eliminar este grupo de entorno?",
  "envGroups.deletePrompt": "Escribe {phrase} a continuación para confirmar.",
  "envGroups.deleteConfirm": "Eliminar grupo de entorno",
  "envGroups.varsTitle": "Variables de entorno",
  "envGroups.varsDescription":
    "Los valores se cifran y se aplican a todos los servicios vinculados.",
  "envGroups.varsEmptyTitle": "No hay variables de entorno",
  "envGroups.varsEmptyBody":
    "Añade una variable ahora; el grupo no necesita estar vinculado antes.",
  "envGroups.varDeleteConfirmBody":
    "Los servicios vinculados se vuelven a desplegar sin esta variable, excepto un servicio basado en repositorio con el despliegue automático desactivado, que sigue sirviendo su versión actual y aplica el cambio en su próximo despliegue.",
  "envGroups.filesTitle": "Archivos secretos",
  "envGroups.filesDescription":
    "Los archivos cifrados se montan en todos los servicios vinculados en /etc/secrets.",
  "envGroups.varsHiddenTitle": "Las variables de entorno están ocultas",
  "envGroups.filesHiddenTitle": "Los archivos secretos están ocultos",
  "envGroups.contentsHidden":
    "Las variables y los archivos secretos están ocultos.",
  "envGroups.countHidden": "Oculto",
  "envGroups.filesEmptyTitle": "No hay archivos secretos",
  "envGroups.filesEmptyBody":
    "Añade un archivo ahora; el grupo no necesita estar vinculado antes.",
  "envGroups.fileDeleteConfirmBody":
    "Los servicios vinculados se vuelven a desplegar sin este archivo, excepto un servicio basado en repositorio con el despliegue automático desactivado, que sigue sirviendo su versión actual y aplica el cambio en su próximo despliegue.",
  "envGroups.servicesTitle": "Servicios vinculados",
  "envGroups.servicesDescription":
    "Vincular o desvincular un servicio cambia su configuración: un servicio basado en repositorio con el despliegue automático desactivado lo aplica con su próximo despliegue; los demás servicios lo despliegan ahora.",
  "envGroups.selectService": "Selecciona un servicio",
  "envGroups.linkButton": "Vincular servicio",
  "envGroups.unlinkButton": "Desvincular",
  "envGroups.unlinkServiceAria": "Desvincular {name}",
  "envGroups.noLinkedServices":
    "Este grupo aún no está vinculado a ningún servicio. Sigue siendo totalmente editable.",
  "envGroups.servicesLoadError":
    "No se pudieron cargar los servicios del espacio de trabajo. Los vínculos existentes siguen disponibles abajo.",
  "envGroups.incompatibleLink": "Vinculado fuera del entorno de este grupo",
  "envGroups.searchPlaceholder": "Buscar grupos de entorno",
  "envGroups.searchLabel": "Buscar grupos de entorno por nombre o ID",
  "envGroups.resetSearch": "Restablecer búsqueda",
  "envGroups.noMatchesTitle": "Ningún grupo de entorno coincide",
  "envGroups.noMatchesBody":
    "Prueba con otro nombre o ID, o restablece la búsqueda.",
  "envGroups.colName": "Nombre del grupo de entorno",
  "envGroups.colEnvironment": "Entorno",
  "envGroups.colEnvVars": "Variables de entorno",
  "envGroups.colSecretFiles": "Archivos secretos",
  "envGroups.colUpdated": "Actualizado",
  "envGroups.rolloutNote":
    "Los servicios vinculados se están volviendo a desplegar para aplicar el cambio, excepto un servicio basado en repositorio con el despliegue automático desactivado, que lo aplica con su próximo despliegue.",
  "envGroups.linkChangeNote":
    "La configuración del servicio cambió. Un servicio basado en repositorio con el despliegue automático desactivado la aplica con su próximo despliegue; cualquier otro servicio la despliega ahora.",
  "envGroups.unlinkChangeNote":
    "La configuración del servicio cambió. Un servicio basado en repositorio con el despliegue automático desactivado la aplica con su próximo despliegue; cualquier otro servicio la despliega ahora.",
  "envGroups.createSuccess": "{name} creado",
  "envGroups.createError": "No se pudo crear {name}",
  "envGroups.renameSuccess": "Renombrado a {name}",
  "envGroups.renameError": "No se pudo renombrar el grupo",
  "envGroups.deleteSuccess": "Se eliminó {name}.",
  "envGroups.deleteError": "No se pudo eliminar el grupo",
  "envGroups.linkSuccess": "Servicio vinculado",
  "envGroups.linkError": "No se pudo vincular el servicio",
  "envGroups.unlinkSuccess": "Servicio desvinculado",
  "envGroups.unlinkError": "No se pudo desvincular el servicio",
  "envGroups.linkedToService": "{name} se vinculó a este servicio.",
  "envGroups.linkedToWebService": "{name} se vinculó a este Web Service.",
  "envGroups.linkedToPrivateService":
    "{name} se vinculó a este Private Service.",
  "envGroups.linkedToBackgroundWorker":
    "{name} se vinculó a este Background Worker.",
  "envGroups.linkedToCronJob": "{name} se vinculó a este Cron Job.",
  "envGroups.linkedToStaticSite": "{name} se vinculó a este Static Site.",
  "envGroups.linkedToBuildSource":
    "{name} se vinculó a esta fuente de compilación.",
  "envGroups.unlinkedFromService": "{name} se desvinculó de este servicio.",
  "envGroups.unlinkedFromWebService":
    "{name} se desvinculó de este Web Service.",
  "envGroups.unlinkedFromPrivateService":
    "{name} se desvinculó de este Private Service.",
  "envGroups.unlinkedFromBackgroundWorker":
    "{name} se desvinculó de este Background Worker.",
  "envGroups.unlinkedFromCronJob": "{name} se desvinculó de este Cron Job.",
  "envGroups.unlinkedFromStaticSite":
    "{name} se desvinculó de este Static Site.",
  "envGroups.unlinkedFromBuildSource":
    "{name} se desvinculó de esta fuente de compilación.",
  "envGroups.triggeringDeploy": "Iniciando un despliegue.",
  "envGroups.triggeringBuild": "Iniciando una compilación.",
  "envGroups.triggeringLinkedDeploys":
    "Iniciando un despliegue para cada recurso vinculado.",
  "envGroups.linkRefused":
    "No pudimos vincular {name} a {service}. ¿Recargas e intentas de nuevo?",
  "envGroups.unlinkRefused":
    "No pudimos desvincular {name} de {service}. ¿Recargas e intentas de nuevo?",
  "envGroups.deployNotTriggered": "No pudimos iniciar un despliegue. {reason}",
  "envGroups.buildNotTriggered": "No pudimos iniciar una compilación. {reason}",
  "envGroups.linkedDeploysNotTriggered":
    "No pudimos iniciar uno o más despliegues. {reason}",
  "envGroups.varSaveSuccess": "{key} guardada",
  "envGroups.varsSaveSuccess": "Variables de entorno guardadas",
  "envGroups.varsSaveError": "No se pudieron guardar las variables de entorno",
  "envGroups.varSaveError": "No se pudo guardar {key}",
  "envGroups.varDeleteSuccess": "{key} eliminada",
  "envGroups.varDeleteError": "No se pudo eliminar {key}",
};

export default esEnvGroups;

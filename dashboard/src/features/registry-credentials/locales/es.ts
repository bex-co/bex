const esRegistryCredentials: Record<string, string> = {
  "registryCredentials.title": "Credenciales de registro",
  "registryCredentials.description":
    "Credenciales para registros de imágenes externos privados (Docker Hub, GHCR, GitLab Container Registry, ECR, etc.), para que un servicio con imagen existente pueda descargar de ellos.",
  "registryCredentials.colName": "Nombre",
  "registryCredentials.rowCount_one": "{count} fila en total",
  "registryCredentials.rowCount_many": "{count} filas en total",
  "registryCredentials.rowCount_other": "{count} filas en total",
  "registryCredentials.colCreatedBy": "Creada por",
  "registryCredentials.colCreated": "Creada",
  "registryCredentials.colRegistry": "Registro",
  "registryCredentials.colUpdated": "Actualizada",
  "registryCredentials.actions": "Acciones de {name}",
  "registryCredentials.remove": "Eliminar",
  "registryCredentials.removeTitle": "Eliminar credencial",
  "registryCredentials.removeBody":
    "¿Seguro que quieres eliminar {name} de tus credenciales de registro?",
  "registryCredentials.removeWarning":
    "Ya no podrás usarla para acceder a imágenes privadas. Esta acción no se puede deshacer.",
  "registryCredentials.removeConfirm": "Eliminar credencial",
  "registryCredentials.removeSuccess": "{name} se eliminó correctamente",
  "registryCredentials.removeError": "No se pudo eliminar {name}",
  "registryCredentials.replaceTitle": "Reemplazar y eliminar credencial",
  "registryCredentials.replaceBody_one":
    "Esta credencial se usa en {count} servicio. Asígnale otra credencial antes de eliminarla.",
  "registryCredentials.replaceBody_many":
    "Esta credencial se usa en {count} servicios. Asígnales otra credencial antes de eliminarla.",
  "registryCredentials.replaceBody_other":
    "Esta credencial se usa en {count} servicios. Asígnales otra credencial antes de eliminarla.",
  "registryCredentials.replaceChoice": "Credencial de reemplazo",
  "registryCredentials.replaceSelect": "Selecciona una credencial",
  "registryCredentials.replaceNew": "Añadir una nueva credencial",
  "registryCredentials.replaceValidate": "Validar reemplazo",
  "registryCredentials.replaceConfirm": "Reemplazar y eliminar",
  "registryCredentials.replaceInvalidServices":
    "El reemplazo no puede descargar imágenes para {services}.",
  "registryCredentials.replaceError":
    "No se pudo reemplazar la credencial del registro.",
  "registryCredentials.replaceLoadError":
    "No se pudo comprobar qué servicios usan esta credencial.",
  "registryCredentials.replaceRetry": "Reintentar",
  "registryCredentials.replaceChange": "Cambiar reemplazo",
  "registryCredentials.replaceSuccess_one":
    "Se eliminó {name} y se actualizó {count} servicio.",
  "registryCredentials.replaceSuccess_many":
    "Se eliminó {name} y se actualizaron {count} servicios.",
  "registryCredentials.replaceSuccess_other":
    "Se eliminó {name} y se actualizaron {count} servicios.",
  "registryCredentials.emptyTitle": "Sin credenciales de registro",
  "registryCredentials.emptyBody":
    "Añade una credencial para que un servicio pueda descargar una imagen de un registro privado.",
  "registryCredentials.forbiddenTitle": "No autorizado",
  "registryCredentials.forbiddenBody":
    "No tienes permiso para gestionar las credenciales de registro de este espacio de trabajo.",
  "registryCredentials.errorTitle":
    "No se pudieron cargar las credenciales de registro",
  "registryCredentials.errorBody": "Algo salió mal. Inténtalo de nuevo.",
  "registryCredentials.create": "Añadir credencial",
  "registryCredentials.createTitle": "Añadir credencial",
  "registryCredentials.createDescription":
    "Más información sobre cómo almacenar {link} externas.",
  "registryCredentials.fieldUsername": "Nombre de usuario",
  "registryCredentials.fieldAuthToken": "Token de acceso personal",
  "registryCredentials.usernameControl":
    "No debe contener caracteres de control",
  "registryCredentials.usernameTooLong": "Máximo 253 bytes",
  "registryCredentials.authTokenTooLong": "Máximo 64 KiB",
  "registryCredentials.fieldName": "Nombre",
  "registryCredentials.createCancel": "Cancelar",
  "registryCredentials.createSubmit": "Añadir credencial",
  "registryCredentials.createSuccess": "Se añadió una credencial para {host}",
  "registryCredentials.createError":
    "No se pudo añadir la credencial de registro",
  "registryCredentials.edit": "Editar",
  "registryCredentials.editTitle": "Editar credencial de registro",
  "registryCredentials.editDescription":
    "Renombra la credencial, cambia su nombre de usuario o rota el token. El registro no se puede cambiar.",
  "registryCredentials.editSubmit": "Guardar cambios",
  "registryCredentials.fieldAuthTokenKeep":
    "Déjalo en blanco para conservar el token actual",
  "registryCredentials.fieldAuthTokenKeepHint":
    "El token almacenado nunca se muestra. Introduce un valor nuevo solo para rotarlo.",
  "registryCredentials.updateSuccess": "Credencial de registro actualizada.",
  "registryCredentials.updateError":
    "No se pudo actualizar la credencial de registro.",
  "registryCredentials.createDescriptionLink": "credenciales de registro",
  "registryCredentials.fieldNamePlaceholder": "Mi credencial",
  "registryCredentials.fieldRegistry": "Registro",
  "registryCredentials.fieldRegistryPlaceholder": "Selecciona un registro",
  "registryCredentials.fieldAuthTokenOrPassword":
    "Token de acceso personal o contraseña",
  "registryCredentials.helpGithub":
    "Necesitarás crear un token de acceso personal con el permiso {permission} en {link} {path}.",
  "registryCredentials.helpGitlab":
    "Necesitarás crear un token de acceso personal con el permiso {permission} en {link}, en {path}.",
  "registryCredentials.helpDocker":
    "Introduce tu nombre de usuario y contraseña de Docker Hub, o crea un token de acceso con permiso {permission} para usarlo en lugar de tu contraseña en {link} {path}.",
  "registryCredentials.helpGoogle":
    "Necesitarás crear una cuenta de servicio con el permiso {permission} en {link}.",
  "registryCredentials.helpEcr":
    "El nombre de usuario es el ID de la cuenta de AWS propietaria del repositorio de ECR. El token de acceso personal es la salida del comando {command}. Consulta {link} para más información.",
  "registryCredentials.helpEcrLink": "la documentación de AWS",
  "registryCredentials.fieldRegistryImmutable":
    "El registro no se puede cambiar después de la creación.",
};

export default esRegistryCredentials;

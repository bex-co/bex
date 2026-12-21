import type { TranslationEntry } from "@/i18n";

const esRegistryCredentials: Record<string, TranslationEntry> = {
  "registryCredentials.title": {
    message: "Credenciales de registro",
    description:
      "Settings Integrations → Registry Credentials section card title",
  },
  "registryCredentials.description": {
    message:
      "Credenciales para registros de imágenes externos privados (Docker Hub, GHCR, GitLab Container Registry, ECR, etc.), para que un servicio con imagen existente pueda descargar de ellos.",
    description: "Settings Registry Credentials section card description",
  },
  "registryCredentials.colName": {
    message: "Nombre",
    description: "Registry Credentials table column header",
  },
  "registryCredentials.rowCount_one": {
    message: "{count} fila en total",
    description:
      "Screen-reader words for the row count beside the Registry Credentials table's Name header (Render's DataTable, w4/857); {count} is the number of credentials",
  },
  "registryCredentials.rowCount_many": {
    message: "{count} filas en total",
    description:
      "Screen-reader words for the row count beside the Registry Credentials table's Name header (Render's DataTable, w4/857); {count} is the number of credentials",
  },
  "registryCredentials.rowCount_other": {
    message: "{count} filas en total",
    description:
      "Screen-reader words for the row count beside the Registry Credentials table's Name header (Render's DataTable, w4/857); {count} is the number of credentials",
  },
  "registryCredentials.colCreatedBy": {
    message: "Creada por",
    description:
      'Registry Credentials table column header: who added the credential, Render\'s "Created by" (w1/m756)',
  },
  "registryCredentials.colCreated": {
    message: "Creada",
    description: "Registry Credentials table column header",
  },
  "registryCredentials.colRegistry": {
    message: "Registro",
    description:
      "Registry Credentials table column header: the credential's registry (Render's \"Registry\", w1/222)",
  },
  "registryCredentials.colUpdated": {
    message: "Actualizada",
    description:
      'Registry Credentials table column header: when the credential last changed (Render\'s "Updated", w1/222)',
  },
  "registryCredentials.actions": {
    message: "Acciones de {name}",
    description:
      "aria-label of a credential row's overflow menu button; {name} is the credential's name (w1/222)",
  },
  "registryCredentials.remove": {
    message: "Eliminar",
    description:
      'Overflow menu item that opens the Remove Credential dialog (Render\'s "Remove", w1/222)',
  },
  "registryCredentials.removeTitle": {
    message: "Eliminar credencial",
    description: "Remove Credential dialog title (Render's)",
  },
  "registryCredentials.removeBody": {
    message:
      "¿Seguro que quieres eliminar {name} de tus credenciales de registro?",
    description:
      "Remove Credential dialog question; {name} is the credential's name, set in code",
  },
  "registryCredentials.removeWarning": {
    message:
      "Ya no podrás usarla para acceder a imágenes privadas. Esta acción no se puede deshacer.",
    description:
      "Remove Credential dialog warning under the question (Render's)",
  },
  "registryCredentials.removeConfirm": {
    message: "Eliminar credencial",
    description: "Remove Credential dialog confirm button (Render's)",
  },
  "registryCredentials.removeSuccess": {
    message: "{name} se eliminó correctamente",
    description:
      'Toast once a credential is removed (Render\'s "Successfully removed"); {name} is its name',
  },
  "registryCredentials.removeError": {
    message: "No se pudo eliminar {name}",
    description:
      "Shown in the Remove Credential dialog when the removal fails for no stated reason; {name} is the credential's name",
  },
  "registryCredentials.replaceTitle": {
    message: "Reemplazar y eliminar credencial",
    description: "Replacement and removal dialog title",
  },
  "registryCredentials.replaceBody_one": {
    message:
      "Esta credencial se usa en {count} servicio. Asígnale otra credencial antes de eliminarla.",
    description: "Number of services using the credential",
  },
  "registryCredentials.replaceBody_many": {
    message:
      "Esta credencial se usa en {count} servicios. Asígnales otra credencial antes de eliminarla.",
    description: "Number of services using the credential",
  },
  "registryCredentials.replaceBody_other": {
    message:
      "Esta credencial se usa en {count} servicios. Asígnales otra credencial antes de eliminarla.",
    description: "Number of services using the credential",
  },
  "registryCredentials.replaceChoice": {
    message: "Credencial de reemplazo",
    description: "Replacement credential field label",
  },
  "registryCredentials.replaceSelect": {
    message: "Selecciona una credencial",
    description: "Replacement credential picker placeholder",
  },
  "registryCredentials.replaceNew": {
    message: "Añadir una nueva credencial",
    description: "Select the new credential form",
  },
  "registryCredentials.replaceValidate": {
    message: "Validar reemplazo",
    description: "Button to validate the selected replacement",
  },
  "registryCredentials.replaceConfirm": {
    message: "Reemplazar y eliminar",
    description: "Button to move bindings and remove the old credential",
  },
  "registryCredentials.replaceInvalidServices": {
    message: "El reemplazo no puede descargar imágenes para {services}.",
    description: "Names of services the replacement cannot pull images for",
  },
  "registryCredentials.replaceError": {
    message: "No se pudo reemplazar la credencial del registro.",
    description: "Fallback replacement error",
  },
  "registryCredentials.replaceLoadError": {
    message: "No se pudo comprobar qué servicios usan esta credencial.",
    description: "Could not load the credential's service bindings",
  },
  "registryCredentials.replaceRetry": {
    message: "Reintentar",
    description: "Retry the binding lookup",
  },
  "registryCredentials.replaceChange": {
    message: "Cambiar reemplazo",
    description: "Return to choosing a replacement",
  },
  "registryCredentials.replaceSuccess_one": {
    message: "Se eliminó {name} y se actualizó {count} servicio.",
    description:
      "Success toast after moving bindings and removing the old credential",
  },
  "registryCredentials.replaceSuccess_many": {
    message: "Se eliminó {name} y se actualizaron {count} servicios.",
    description:
      "Success toast after moving bindings and removing the old credential",
  },
  "registryCredentials.replaceSuccess_other": {
    message: "Se eliminó {name} y se actualizaron {count} servicios.",
    description:
      "Success toast after moving bindings and removing the old credential",
  },
  "registryCredentials.emptyTitle": {
    message: "Sin credenciales de registro",
    description: "Registry Credentials empty-state title",
  },
  "registryCredentials.emptyBody": {
    message:
      "Añade una credencial para que un servicio pueda descargar una imagen de un registro privado.",
    description: "Registry Credentials empty-state body",
  },
  "registryCredentials.forbiddenTitle": {
    message: "No autorizado",
    description:
      "Registry Credentials state when the caller lacks permission (403)",
  },
  "registryCredentials.forbiddenBody": {
    message:
      "No tienes permiso para gestionar las credenciales de registro de este espacio de trabajo.",
    description: "Registry Credentials forbidden-state body",
  },
  "registryCredentials.errorTitle": {
    message: "No se pudieron cargar las credenciales de registro",
    description: "Registry Credentials generic error title",
  },
  "registryCredentials.errorBody": {
    message: "Algo salió mal. Inténtalo de nuevo.",
    description: "Registry Credentials generic error body",
  },
  "registryCredentials.create": {
    message: "Añadir credencial",
    description: "Button that opens the create dialog",
  },
  "registryCredentials.createTitle": {
    message: "Añadir credencial",
    description: "Add Credential dialog title (Render's)",
  },
  "registryCredentials.createDescription": {
    message: "Más información sobre cómo almacenar {link} externas.",
    description:
      "Add Credential dialog description; {link} is createDescriptionLink, linking bex's private-registry docs",
  },
  "registryCredentials.fieldHost": {
    message: "Host del registro",
    description: "Create dialog host field label",
  },
  "registryCredentials.fieldUsername": {
    message: "Nombre de usuario",
    description: "Create dialog username field label",
  },
  "registryCredentials.fieldAuthToken": {
    message: "Token de acceso personal",
    description: "Credential secret field label",
  },
  "registryCredentials.hostInvalid": {
    message:
      "Introduce un host de registro como ghcr.io o registry.example.com:5000, sin ruta.",
    description:
      "Inline error under the Registry host when it is not a bare host[:port] (w21/053)",
  },
  "registryCredentials.hostTooLong": {
    message: "Máximo 253 bytes",
    description: "Inline error under an over-long Registry host (w21/053)",
  },
  "registryCredentials.usernameControl": {
    message: "No debe contener caracteres de control",
    description:
      "Inline error under a registry username with a control character (w21/053)",
  },
  "registryCredentials.usernameTooLong": {
    message: "Máximo 253 bytes",
    description: "Inline error under an over-long registry username (w21/053)",
  },
  "registryCredentials.authTokenTooLong": {
    message: "Máximo 64 KiB",
    description:
      "Inline error under a registry password or token over the 64 KiB limit (w21/053)",
  },
  "registryCredentials.fieldName": {
    message: "Nombre",
    description: "Credential name field label (required)",
  },
  "registryCredentials.createCancel": {
    message: "Cancelar",
    description: "Create dialog cancel button",
  },
  "registryCredentials.createSubmit": {
    message: "Añadir credencial",
    description: "Add Credential dialog submit button",
  },
  "registryCredentials.createSuccess": {
    message: "Se añadió una credencial para {host}",
    description: "Toast on a successful create",
  },
  "registryCredentials.createError": {
    message: "No se pudo añadir la credencial de registro",
    description: "Toast on a failed create",
  },
  "registryCredentials.edit": {
    message: "Editar",
    description:
      "Overflow menu item that opens the edit-credential dialog (bex's own; Render has no edit)",
  },
  "registryCredentials.editTitle": {
    message: "Editar credencial de registro",
    description: "Edit-credential dialog title",
  },
  "registryCredentials.editDescription": {
    message:
      "Renombra la credencial, cambia su nombre de usuario o rota el token. El registro no se puede cambiar.",
    description: "Edit-credential dialog description",
  },
  "registryCredentials.editSubmit": {
    message: "Guardar cambios",
    description: "Edit-credential dialog submit button",
  },
  "registryCredentials.fieldAuthTokenKeep": {
    message: "Déjalo en blanco para conservar el token actual",
    description: "Placeholder for the token field in the edit dialog",
  },
  "registryCredentials.fieldAuthTokenKeepHint": {
    message:
      "El token almacenado nunca se muestra. Introduce un valor nuevo solo para rotarlo.",
    description: "Hint under the token field in the edit dialog",
  },
  "registryCredentials.updateSuccess": {
    message: "Credencial de registro actualizada.",
    description: "Toast after an edit succeeds",
  },
  "registryCredentials.updateError": {
    message: "No se pudo actualizar la credencial de registro.",
    description: "Toast after an edit fails",
  },
  "registryCredentials.createDescriptionLink": {
    message: "credenciales de registro",
    description: "Link text inside createDescription",
  },
  "registryCredentials.fieldNamePlaceholder": {
    message: "Mi credencial",
    description: "Credential name field placeholder",
  },
  "registryCredentials.fieldRegistry": {
    message: "Registro",
    description: "Add Credential dialog Registry select label",
  },
  "registryCredentials.fieldRegistryPlaceholder": {
    message: "Selecciona un registro",
    description: "Registry select placeholder before a registry is chosen",
  },
  "registryCredentials.fieldHostHint": {
    message: "El host al inicio de la URL de tu imagen, sin ruta.",
    description:
      "Hint under the Registry host field (Google Artifact and AWS ECR only)",
  },
  "registryCredentials.hostRegistryMismatch": {
    message: "Introduce un host de {registry}, como {example}.",
    description:
      "Inline error under a Registry host that belongs to another registry; {registry} is the chosen registry's name, {example} an example host",
  },
  "registryCredentials.fieldAuthTokenOrPassword": {
    message: "Token de acceso personal o contraseña",
    description:
      "Credential secret field label for Docker, which also takes a password",
  },
  "registryCredentials.helpGithub": {
    message:
      "Necesitarás crear un token de acceso personal con el permiso {permission} en {link} {path}.",
    description:
      "Help under the Registry select for GitHub; {permission} is read:packages, {link} links GitHub's new-token page, {path} is GitHub's menu path",
  },
  "registryCredentials.helpGitlab": {
    message:
      "Necesitarás crear un token de acceso personal con el permiso {permission} en {link}, en {path}.",
    description:
      "Help under the Registry select for GitLab; {permission} is read registry, {link} links GitLab's token page, {path} is GitLab's menu path",
  },
  "registryCredentials.helpDocker": {
    message:
      "Introduce tu nombre de usuario y contraseña de Docker Hub, o crea un token de acceso con permiso {permission} para usarlo en lugar de tu contraseña en {link} {path}.",
    description:
      "Help under the Registry select for Docker; {permission} is read, {link} links Docker Hub's security settings, {path} is Docker Hub's menu path",
  },
  "registryCredentials.helpGoogle": {
    message:
      "Necesitarás crear una cuenta de servicio con el permiso {permission} en {link}.",
    description:
      "Help under the Registry select for Google Artifact; {permission} is the reader role, {link} links Google Cloud's service account page",
  },
  "registryCredentials.helpEcr": {
    message:
      "El nombre de usuario es el ID de la cuenta de AWS propietaria del repositorio de ECR. El token de acceso personal es la salida del comando {command}. Consulta {link} para más información.",
    description:
      "Help under the Registry select for AWS ECR; {command} is the aws CLI command, {link} is helpEcrLink",
  },
  "registryCredentials.helpEcrLink": {
    message: "la documentación de AWS",
    description: "Link text to the AWS ECR authentication docs inside helpEcr",
  },
  "registryCredentials.fieldRegistryImmutable": {
    message: "El registro no se puede cambiar después de la creación.",
    description: "Hint under the read-only Registry in the edit dialog",
  },
};

export default esRegistryCredentials;

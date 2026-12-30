const esAuth: Record<string, string> = {
  "auth.loginTitle": "Te damos la bienvenida de nuevo",
  "auth.loginSubtitle": "Inicia sesión en tu cuenta",
  "auth.registerTitle": "Crea tu cuenta",
  "auth.registerSubtitle": "Introduce tus datos para empezar",
  "auth.alreadySignedInTitle": "Ya hay una sesión iniciada",
  "auth.loginSignedInSubtitle":
    "En este navegador hay una sesión iniciada como {email}, por lo que este inicio de sesión no puede continuar. Si usas otra cuenta, se cerrará esa sesión y volverás a iniciar sesión.",
  "auth.registerSignedInSubtitle":
    "En este navegador hay una sesión iniciada como {email}, por lo que este registro no puede continuar. Si usas otra cuenta, se cerrará esa sesión y volverás a registrarte con un código nuevo.",
  "auth.forgotPasswordTitle": "Restablece tu contraseña",
  "auth.forgotPasswordSubtitle":
    "Introduce el correo de tu cuenta para recibir un código de acceso de un solo uso",
  "auth.forgotPasswordSignedInSubtitle":
    "En este navegador hay una sesión iniciada como {email}, por lo que este restablecimiento de contraseña no puede continuar. Cierra primero la sesión y luego restablece la contraseña de esta cuenta o de otra con un código enviado por correo.",
  "auth.forgotPasswordSignOut": "Cerrar sesión y restablecer la contraseña",
  "auth.resetPasswordTitle": "Establece una nueva contraseña",
  "auth.registerResetPassword": "Restablecer o crear una contraseña",
  "auth.verificationTitle": "Verifica tu correo",
  "auth.verificationSubtitle":
    "Introduce la dirección de correo asociada a tu cuenta para continuar",
  "auth.verificationRequiredSubtitle":
    "Verifica tu dirección de correo para seguir usando bex",
  "auth.verificationWrongAccount": "¿No es tu cuenta?",
  "auth.verificationSignOut": "Cerrar sesión",
  "auth.settingsTitle": "Configuración",
  "auth.settingsSubtitle":
    "Administra tu identidad, integraciones, acceso y seguridad.",
  "auth.settingsNavigation": "Secciones de configuración",
  "auth.accountSection": "Cuenta",
  "auth.accountSectionSubtitle":
    "Actualiza tu perfil, tu contraseña y la autenticación en dos pasos.",
  "auth.appearanceSection": "Apariencia",
  "auth.appearanceSectionSubtitle":
    "Elige cómo se ve el panel. Tus preferencias se guardan en tu cuenta.",
  "auth.dashboardTheme": "Tema del panel",
  "auth.dashboardThemeSystem": "Sistema (predeterminado)",
  "auth.logExplorerTheme": "Tema del explorador de registros",
  "auth.logExplorerThemeMatch": "Igual que el panel (predeterminado)",
  "auth.highContrastMode": "Modo de alto contraste",
  "auth.highContrastModeDescription":
    "Aumenta la visibilidad de los elementos interactivos.",
  "auth.highContrastEnabled": "Activado",
  "auth.highContrastDisabled": "Desactivado",
  "auth.appearanceEdit": "Editar",
  "auth.appearanceCancel": "Cancelar",
  "auth.appearanceSaveChanges": "Guardar cambios",
  "auth.appearanceSaving": "Guardando",
  "auth.integrationsSection": "Integraciones",
  "auth.integrationsSectionSubtitle": "Conecta el control de código fuente.",
  "auth.accessSection": "Credenciales de acceso",
  "auth.accessSectionSubtitle":
    "Administra el acceso programático y las identidades SSH.",
  "auth.securityComplianceSection": "Seguridad",
  "auth.securityComplianceSectionSubtitle":
    "Controles de seguridad de la cuenta: agentes conectados y sesiones activas.",
  "auth.dangerZoneSection": "Zona de peligro",
  "auth.dangerZoneSectionSubtitle":
    "Elimina tu cuenta de forma permanente y revoca todo el acceso.",
  "auth.deleteAccountTitle": "Eliminar cuenta",
  "auth.deleteAccountDescription":
    "Esto elimina de forma permanente tu identidad, tus credenciales y los espacios de trabajo en los que eres el único miembro. Los espacios de trabajo compartidos siguen disponibles para sus otros administradores.",
  "auth.deleteAccountWillDelete": "Se eliminarán estos espacios de trabajo",
  "auth.deleteAccountWillLeave": "Saldrás de estos espacios de trabajo",
  "auth.deleteAccountBlockedTitle":
    "Resuelve primero la propiedad del espacio de trabajo",
  "auth.deleteAccountBlockedDescription":
    "Cada espacio de trabajo de abajo tiene otros miembros pero ningún otro administrador. Promueve a otro miembro, quita a los demás miembros o elimina el espacio de trabajo antes de eliminar tu cuenta.",
  "auth.deleteAccountBlockedAction": "Abrir configuración",
  "auth.deleteAccountBlockedOrganizationPrimary":
    "Cada espacio de trabajo de abajo es el principal de una organización que otras personas siguen usando. Haz administrador a otro de sus miembros, o pide a otro propietario de la organización que se una a él como administrador, antes de eliminar tu cuenta. Si eres el único propietario, primero haz propietario a otra persona.",
  "auth.deleteAccountBlockedLastOrganizationOwner":
    "La organización de cada espacio de trabajo de abajo no tiene otro propietario que tú. Haz propietario de la organización a otra persona antes de eliminar tu cuenta.",
  "auth.deleteAccountBlockedOrganizationAction":
    "Abrir miembros de la organización",
  "auth.deleteAccountConfirmLabel": "Escribe {phrase} abajo para confirmar.",
  "auth.deleteAccountSubmit": "Eliminar mi cuenta",
  "auth.deleteAccountErrorTitle":
    "No se pudo iniciar la eliminación de la cuenta",
  "auth.deleteAccountError":
    "No pudimos iniciar la eliminación de la cuenta. Inténtalo de nuevo.",
  "auth.deleteAccountPreviewErrorTitle":
    "Vista previa de la eliminación no disponible",
  "auth.deleteAccountPreviewError":
    "No pudimos determinar con seguridad qué pasará con tus espacios de trabajo. No se ha eliminado nada.",
  "auth.deleteAccountRetry": "Intentar de nuevo",
  "auth.errorTitle": "Algo salió mal",
  "auth.errorSubtitle": "No pudimos completar ese paso.",
  "auth.errorGeneric":
    "El paso de inicio de sesión caducó o no se pudo completar. Empieza de nuevo desde la página de inicio de sesión.",
  "auth.errorBackToSignIn": "Volver a iniciar sesión",
  "auth.errorFlowExpired":
    "Ese paso de inicio de sesión tardó demasiado y caducó. Empieza de nuevo desde la página de inicio de sesión.",
  "auth.errorCsrf":
    "La comprobación de seguridad de tu navegador no coincidió, normalmente por una segunda pestaña o por cookies borradas. Empieza de nuevo desde la página de inicio de sesión.",
  "auth.errorIdentityMismatch":
    "Ese paso pertenece a una cuenta distinta de la que tiene la sesión iniciada. Cierra sesión y empieza de nuevo.",
  "auth.errorReturnToForbidden":
    "La dirección a la que volver tras iniciar sesión no está permitida.",
  "auth.accountDeletedTitle": "Eliminación de la cuenta iniciada",
  "auth.accountDeletedSubtitle": "Has cerrado sesión de forma segura.",
  "auth.accountDeletedStatus":
    "Se están eliminando tus espacios de trabajo y credenciales. Puedes cerrar esta página; no hace falta ninguna otra acción.",
  "auth.accountDeletedHome": "Volver a bex",
  "auth.loggingOutTitle": "Cerrando sesión...",
  "auth.loggingOutSubtitle": "Finalizando tu sesión, un momento.",
  "auth.loggedOutTitle": "Sesión cerrada",
  "auth.loggedOutSubtitle": "Redirigiendo al inicio de sesión…",
  "auth.logoutFailedTitle": "No se pudo cerrar la sesión",
  "auth.logoutFailedSubtitle":
    "No pudimos finalizar tu sesión. Puede que sigas con la sesión iniciada; inténtalo de nuevo.",
  "auth.logoutRetry": "Intentar de nuevo",
  "auth.logoutConfirmTitle": "¿Cerrar sesión?",
  "auth.logoutConfirmSubtitle": "¿Seguro que quieres finalizar tu sesión?",
  "auth.logoutConfirm": "Cerrar sesión",
  "auth.logoutCancel": "Cancelar",
  "auth.logoutTitle": "Cerrar sesión",
  "auth.featureSecureTitle": "Seguro por defecto",
  "auth.featureSecureDescription":
    "Las sesiones las gestiona Ory Kratos, una infraestructura de identidad probada en producción, no un sistema de autenticación hecho a mano.",
  "auth.featureDashboardTitle": "Un panel para todos los servicios",
  "auth.featureDashboardDescription":
    "Despliega, supervisa y administra todo lo que se ejecuta en bex desde un solo lugar.",
  "auth.featureOpenSourceTitle": "Construido en abierto",
  "auth.featureOpenSourceDescription":
    "bex es la alternativa a Render de código abierto.",
  "auth.consentTitle": "Autorizar acceso",
  "auth.consentSubtitle": "{client} solicita actuar en tu nombre en bex.",
  "auth.consentThirdPartyClient":
    "{client} no pertenece a bex, y bex no opera esta app.",
  "auth.consentPlatformClient":
    "Aprueba solo si acabas de empezar a iniciar sesión desde esta app.",
  "auth.consentDeviceLogin":
    "Aprueba solo si acabas de ejecutar bex login o render login y este código coincide con el de tu terminal.",
  "auth.consentDeviceCode": "Código de este inicio de sesión",
  "auth.consentClientId": "ID de cliente",
  "auth.consentRedirectOrigin": "Destino del código de autorización",
  "auth.consentNoRedirectOrigin": "Sin redirección (flujo de dispositivo)",
  "auth.consentScopesTitle": "Está solicitando",
  "auth.consentScopeOpenid": "Confirmar quién eres",
  "auth.consentScopeOfflineAccess":
    "Mantener la conexión sin volver a preguntarte (refresh token)",
  "auth.consentScopeProfile": "Leer tu perfil básico",
  "auth.consentScopeEmail": "Leer tu dirección de correo",
  "auth.consentScopeRead":
    "Leer recursos ordinarios del espacio de trabajo (servicios, logs, métricas)",
  "auth.consentScopeWrite":
    "Cambiar recursos del espacio de trabajo (desplegar, reiniciar, crear, eliminar)",
  "auth.consentScopeSensitive":
    "Leer secretos y cadenas de conexión (variables de entorno, URL de bases de datos, archivos)",
  "auth.consentScopeCloudAgents":
    "Ejecutar agentes de programación en la nube en tu nombre (inicia tareas que consumen cómputo y crédito de modelo y usan los secretos de agente del espacio de trabajo, y puede enviar una rama)",
  "auth.consentScopeApiCompat":
    "Acceso completo al plano de control (compatibilidad con clientes de plataforma heredados)",
  "auth.consentAudienceTitle": "Dónde funciona el token",
  "auth.consentRememberHint":
    "Tu aprobación se recuerda durante una hora; después, este agente volverá a preguntar.",
  "auth.consentApprove": "Aprobar",
  "auth.consentDeny": "Denegar",
  "auth.consentFailed":
    "Algo salió mal al completar la acción. Inténtalo de nuevo.",
  "auth.consentExpiredTitle": "La autorización caducó",
  "auth.consentExpiredSubtitle":
    "Vuelve a iniciar la conexión desde la aplicación que te trajo aquí.",
  "auth.consentExpiredAccountReady":
    "Tu cuenta está lista, pero la solicitud de la aplicación ha caducado. Vuelve a iniciar la conexión desde la aplicación que te trajo aquí.",
  "auth.consentInvalidRequestTitle": "Solicitud de autorización no válida",
  "auth.consentPkceRequiredSubtitle":
    "A la solicitud de esta app le faltan parámetros de seguridad obligatorios. Contacta con el desarrollador de la app.",
  "auth.consentScopeRequiredSubtitle":
    "Esta app solicitó acceso a la API sin especificar qué necesita. Debe solicitar al menos uno de estos: {scopes}.",
  "auth.consentUnavailableTitle": "Autorización no disponible",
  "auth.consentUnavailableSubtitle":
    "Esto debería resolverse en breve; inténtalo de nuevo en un momento.",
  "auth.consentSwitchAccount": "Cerrar sesión y usar otra cuenta",
  "auth.consentChooseAccountTitle": "Elige una cuenta",
  "auth.consentChooseAccountSubtitle":
    "{client} tendrá acceso a la cuenta que elijas.",
  "auth.consentContinueAs": "Continuar como {email}",
  "auth.consentUseAnotherAccount": "Usar otra cuenta",
  "auth.consentWrongUserTitle": "Sesión iniciada con la cuenta equivocada",
  "auth.consentWrongUserSubtitle":
    "La sesión de este navegador pertenece a una cuenta distinta de la que inició esta autorización. Cierra sesión e inténtalo de nuevo.",
  "auth.deviceSuccessTitle": "Dispositivo conectado",
  "auth.deviceTitle": "Conectar un dispositivo",
  "auth.devicePairing": "Comprobando tu código…",
  "auth.deviceContinue": "Continuar",
  "auth.deviceExpiredTitle": "El código de dispositivo caducó",
  "auth.deviceExpiredSubtitle":
    "Esta página necesita un código de dispositivo, o el código ha caducado. Vuelve a iniciar sesión desde tu dispositivo.",
  "auth.deviceUnavailableTitle": "Autorización de dispositivo no disponible",
  "auth.deviceUnavailableSubtitle":
    "Esto debería resolverse en breve; inténtalo de nuevo en un momento.",
  "auth.deviceRefusedTitle": "Autorización rechazada",
  "auth.deviceRefusedSubtitle":
    "No se pudo verificar esta solicitud de dispositivo. Vuelve a iniciar sesión desde tu dispositivo.",
  "auth.deviceDeniedTitle": "Inicio de sesión no aprobado",
  "auth.deviceDeniedSubtitle":
    "El dispositivo no obtuvo acceso a tu cuenta. El comando de tu terminal espera hasta que caduque el código; pulsa Ctrl+C para detenerlo ya.",
  "auth.deviceSuccessSubtitle":
    "La autorización en el navegador está completa.",
  "auth.deviceSuccessHint":
    "Vuelve a la aplicación en la que estás iniciando sesión para continuar.",
  "auth.deviceSuccessWaiting": "Esperando la autorización del navegador…",
  "auth.deviceSuccessDone": "Autorización completada. Has iniciado sesión.",
  "auth.deviceSuccessClose": "Puedes cerrar esta pestaña.",
  "auth.deviceSuccessDashboard": "Abrir el panel",
  "auth.profileEmailLabel": "Correo electrónico",
  "auth.profileEmailPlaceholder": "Introduce tu correo electrónico",
  "auth.profileNameLabel": "Nombre",
  "auth.profileNamePlaceholder": "Introduce tu nombre",
  "auth.inputPlaceholder": "Introduce {placeholder}",
  "auth.showPassword": "Mostrar contraseña",
  "auth.hidePassword": "Ocultar contraseña",
  "auth.ssoMoreOptions": "Más opciones",
  "auth.ssoContinueWith": "O continúa con",
  "auth.emailChangeOff":
    "De momento no es posible cambiar tu dirección de correo electrónico.",
  "auth.settingsGuardUnlinkRefused":
    "No puedes desconectar tu cuenta de Google mientras pertenezcas a un espacio de trabajo que exige iniciar sesión con Google. Sal primero de estos espacios de trabajo: {workspaces}.",
  "auth.settingsGuardLinkUnverified":
    "Verifica tu dirección de correo electrónico antes de conectar otra forma de iniciar sesión.",
  "auth.providerEmailUnverified":
    "La dirección de correo de esa cuenta no está verificada. Verifícala con el proveedor e inténtalo de nuevo, o regístrate con tu correo electrónico.",
  "auth.submitThrottled":
    "Demasiados intentos. Vuelve a intentarlo en unos minutos.",
  "auth.submitUnanswered":
    "No llegó ninguna respuesta. Vuelve a intentarlo en un momento.",
  "auth.signedInMeanwhile":
    "En este navegador ya hay una sesión iniciada. Vuelve a cargar la página.",
  "auth.securityKeyNameMissing":
    "Introduce el nombre de la llave de seguridad y vuelve a intentarlo.",
  "auth.accountTwoFactorRequiredTitle":
    "Se requiere la autenticación de dos factores",
  "auth.accountTwoFactorRequiredBody":
    "Activa la autenticación de dos factores para acceder a los equipos que la requieren: {teams}",
  "auth.accountTwoFactorMoreTeams": "{teams}, +{count} más…",
  "auth.accountTwoFactorSetup": "Activar la autenticación de dos factores",
};

export default esAuth;

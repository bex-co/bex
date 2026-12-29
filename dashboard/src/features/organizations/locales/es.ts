const esOrganizations: Record<string, string> = {
  "organizations.switcherOrganization": "Organización",
  "organizations.navLabel": "Páginas de la organización",
  "organizations.navWorkspaces": "Espacios de trabajo",
  "organizations.navMembers": "Miembros",
  "organizations.navSettings": "Configuración",
  "organizations.untitled": "Organización",
  "organizations.workspacesTitle": "Espacios de trabajo de la organización",
  "organizations.membersTitle": "Miembros de la organización",
  "organizations.settingsTitle": "Configuración de la organización",
  "organizations.workspacesDescription":
    "Una organización admite espacios de trabajo ilimitados, cada uno con el plan de la organización y sin costo adicional.",
  "organizations.membersDescription":
    "Los propietarios administran la organización, los miembros se unen a sus espacios de trabajo y los invitados acceden a un solo espacio de trabajo.",
  "organizations.settingsDescription":
    "El nombre de la organización y su registro de auditoría.",
  "organizations.roleOwner": "Propietario",
  "organizations.roleMember": "Miembro",
  "organizations.roleGuest": "Invitado",
  "organizations.notFoundTitle": "No se encontró la organización",
  "organizations.notFoundBody": "No existe o no eres uno de sus miembros.",
  "organizations.errorTitle": "No se pudo cargar la organización",
  "organizations.errorBody": "Vuelve a intentarlo en un momento.",

  "organizations.workspacesCardTitle": "Espacios de trabajo",
  "organizations.workspacesCardDescription":
    "Cualquier miembro puede unirse a un espacio de trabajo público. Uno solo por invitación requiere la invitación de uno de sus administradores.",
  "organizations.colWorkspace": "Espacio de trabajo",
  "organizations.colPrivacy": "Privacidad",
  "organizations.primary": "Principal",
  "organizations.workspacesEmptyTitle":
    "No hay espacios de trabajo que mostrar",
  "organizations.workspacesEmptyBody":
    "Aquí aparecen los espacios de trabajo que puedes ver en esta organización.",
  "organizations.open": "Abrir",
  "organizations.join": "Unirse",
  "organizations.joinAsAdmin": "Unirse como administrador",
  "organizations.joined": "Te uniste a {workspace}.",
  "organizations.joinedAsAdmin": "Ahora eres administrador de {workspace}.",
  "organizations.joinFailed": "No se pudo unir a {workspace}.",
  "organizations.newWorkspace": "Nuevo espacio de trabajo",
  "organizations.createDescription":
    "Serás su primer administrador y podrás empezar a crear servicios de inmediato.",
  "organizations.fieldName": "Nombre",
  "organizations.fieldOrganization": "Organización",
  "organizations.fieldPrivacy": "Privacidad",
  "organizations.planIncluded": "Incluido en el plan de tu organización",
  "organizations.planIncludedDetail": "Plan {plan}, sin costo adicional",
  "organizations.createSubmit": "Crear espacio de trabajo",
  "organizations.createOwnerOnlyTitle":
    "Solo los propietarios pueden crear espacios de trabajo",
  "organizations.createOwnerOnlyBody":
    "Pide a un propietario de la organización que cree un espacio de trabajo en esta organización.",
  "organizations.backToWorkspaces": "Volver a Espacios de trabajo",
  "organizations.cancel": "Cancelar",
  "organizations.workspaceCreated": "Se creó {workspace}.",
  "organizations.createFailed": "No se pudo crear el espacio de trabajo.",

  "organizations.membersCardTitle": "Miembros",
  "organizations.membersCardDescription":
    "Todas las personas de la organización y su rol en ella. Los roles de cada espacio de trabajo se definen en ese espacio.",
  "organizations.colMemberEmail": "Correo del miembro",
  "organizations.colWorkspaces": "Espacios de trabajo",
  "organizations.removeTitle": "¿Quitar a este miembro?",
  "organizations.removed": "Se quitó a {identity} de esta organización.",
  "organizations.removeFailed":
    "No pudimos quitar a {identity} de esta organización. ¿Quieres intentarlo de nuevo?",
  "organizations.roleChanged": "Ahora {identity} es {role}.",
  "organizations.roleChangeFailed": "No se pudo cambiar el rol.",
  "organizations.membersForbiddenTitle": "Los invitados no ven a los miembros",
  "organizations.membersForbiddenBody":
    "Solo los propietarios y los miembros de la organización pueden ver quién pertenece a ella.",
  "organizations.membersErrorTitle": "No se pudieron cargar los miembros",
  "organizations.invite": "Invitar",
  "organizations.inviteTitle": "Invitar a miembros del equipo a {organization}",
  "organizations.inviteDescription":
    "Las invitaciones pendientes caducan en 7 días.",
  "organizations.fieldEmail": "Dirección de correo electrónico",
  "organizations.fieldEmailInvalid":
    "Introduce una dirección de correo electrónico válida",
  "organizations.inviteSubmit": "Enviar invitación",
  "organizations.inviteFailed":
    "Lo sentimos. No pudimos enviar estas invitaciones. ¿Quieres intentarlo de nuevo?",
  "organizations.pendingTitle": "Invitaciones pendientes",
  "organizations.colEmail": "Correo",

  "organizations.nameTitle": "Nombre de la organización",
  "organizations.nameDescription":
    "Aparece en el menú de espacios de trabajo para todas las personas de la organización.",
  "organizations.nameSaved": "La organización ahora se llama {name}.",
  "organizations.renameFailed":
    "No se pudo cambiar el nombre de la organización.",
  "organizations.nameOwnerOnly":
    "Solo los propietarios pueden cambiar el nombre de la organización.",
  "organizations.nameEdit": "Editar el nombre de la organización",
  "organizations.auditTitle": "Registros de auditoría",
  "organizations.auditDescription":
    "Exporta como CSV los eventos propios de la organización, como miembros, espacios de trabajo y configuración. No están en el registro de ningún espacio de trabajo, y cada exportación abarca como máximo {days} días.",

  "organizations.errorNotFound":
    "Esta organización no existe o no eres uno de sus miembros.",
  "organizations.errorForbidden":
    "No tienes permiso para hacer eso en esta organización.",
  "organizations.errorLastOwner":
    "Una organización necesita al menos un propietario. Primero haz propietario a otra persona.",
  "organizations.errorMemberLastAdmin":
    "Es el último administrador de {workspace}. Primero haz administrador a otra persona.",
  "organizations.errorAlreadyMember": "Esa persona ya está en la organización.",
  "organizations.errorGuestSingleWorkspace":
    "Un invitado pertenece a un solo espacio de trabajo de la organización. Hazlo miembro para darle acceso a más.",
  "organizations.errorOwnRole":
    "No puedes cambiar tu propio rol en la organización. Pídele a otro propietario que lo cambie.",
  "organizations.errorRemoveSelf":
    "No puedes quitarte a ti mismo de la organización.",
  "organizations.errorInvalidPrivacy": "Elige Público o Solo por invitación.",
  "organizations.securityTitle": "Seguridad",
  "organizations.securityDescription":
    "Configura medidas de seguridad adicionales para todos los miembros de esta organización.",
  "organizations.securityOwnerOnly":
    "Solo los propietarios pueden cambiar esta configuración.",
  "organizations.securityEdit": "Editar",
  "organizations.securitySave": "Guardar",
  "organizations.loginMethodTitle": "Exigir método de inicio de sesión",
  "organizations.loginMethodDescription":
    "Exige que los miembros inicien sesión con uno de los métodos seleccionados.",
  "organizations.loginMethodsLabel": "Métodos de inicio de sesión",
  "organizations.loginMethodOptionPassword": "Correo electrónico y contraseña",
  "organizations.loginMethodOptionGoogle": "Iniciar sesión con Google",
  "organizations.loginMethodLabelNone":
    "cualquier método de inicio de sesión activado",
  "organizations.loginMethodLabelPassword": "correo electrónico y contraseña",
  "organizations.loginMethodLabelGoogle": "Google",
  "organizations.loginMethodLabelPasswordGoogle": "contraseña o Google",
  "organizations.loginMethodRequireTitle":
    "Exigir inicio de sesión con {label}",
  "organizations.loginMethodRequireImpact":
    "Si exiges el inicio de sesión con {label}, algunos miembros perderán el acceso a tu organización.",
  "organizations.loginMethodRequireImpactKeys":
    "Sus claves de API también se desactivarán, lo que interrumpirá los servicios que dependen de ellas.",
  "organizations.loginMethodRequireNoImpact":
    "Los miembros de tu organización deberán iniciar sesión con {label}.",
  "organizations.loginMethodImpactSummary": "Resumen",
  "organizations.loginMethodImpactMembersTab": "Miembros ({total})",
  "organizations.loginMethodImpactApiKeysTab": "Claves de API ({total})",
  "organizations.loginMethodImpactSshKeysTab": "Claves SSH ({total})",
  "organizations.loginMethodImpactHeading":
    "Impacto de exigir el inicio de sesión con {label}",
  "organizations.loginMethodImpactReauth":
    "Los miembros deberán volver a autenticarse con SSO",
  "organizations.loginMethodImpactApiKeys":
    "Las claves de API <critical>se desactivarán</critical>",
  "organizations.loginMethodImpactSshKeys":
    "Las claves SSH <critical>se desactivarán</critical>",
  "organizations.loginMethodImpactKeysWarning":
    "Las llamadas a la API con estas claves de API fallarán mientras estén desactivadas.",
  "organizations.loginMethodImpactMembersIntro":
    "Estos miembros deberán volver a autenticarse con SSO para acceder a tu organización y a sus recursos.",
  "organizations.loginMethodImpactApiKeysIntro":
    "Estas claves de API estarán <critical>desactivadas</critical> hasta que su propietario vuelva a autenticarse con SSO.",
  "organizations.loginMethodImpactSshKeysIntro":
    "Estas claves SSH estarán <critical>desactivadas</critical> hasta que su propietario inicie sesión con un método exigido y vuelva a añadirlas.",
  "organizations.loginMethodImpactColEmail": "Correo",
  "organizations.loginMethodImpactColApiKeyOwner":
    "Propietario de la clave de API",
  "organizations.loginMethodImpactColSshKeyOwner":
    "Propietario de la clave SSH",
  "organizations.loginMethodImpactColLastUsed": "Último uso",
  "organizations.loginMethodImpactColKeyName": "Nombre",
  "organizations.sudoPrompt": "Escribe {phrase} a continuación para confirmar.",
  "organizations.loginMethodAllowAnyTitle":
    "Permitir cualquier método de inicio de sesión",
  "organizations.loginMethodAllowAnyBody":
    "Los miembros de tu organización ya no tendrán que iniciar sesión con {label}.",
  "organizations.securityCloseModal": "Cerrar diálogo",
  "organizations.loginMethodSignInTitle": "Iniciar sesión con {label}",
  "organizations.loginMethodSignInBody":
    "No puedes exigir el inicio de sesión único en tu organización hasta que hayas iniciado sesión con {label}.",
  "organizations.loginMethodRequiredToast":
    "Ahora se exige iniciar sesión con {label}.",
  "organizations.loginMethodNoLongerRequiredToast":
    "Ya no se exige iniciar sesión con {label}.",
  "organizations.loginMethodError":
    "No pudimos actualizar el método de autenticación exigido en tu organización. ¿Intentar de nuevo?",
  "organizations.loginMethodErrorOwnerNotSignedIn":
    "Inicia sesión con {label} antes de exigirlo en esta organización, o te quedarías fuera.",
  "organizations.loginMethodErrorUnavailable":
    "La exigencia del método de inicio de sesión no está disponible: esta instalación no puede comprobar cómo inician sesión los miembros.",
  "organizations.loginMethodErrorPlan":
    "El plan de tu organización no incluye la exigencia del método de inicio de sesión.",
  "organizations.twoFactorTitle": "Exigir autenticación de dos factores (2FA)",
  "organizations.twoFactorDescription":
    "Elige si los miembros deben iniciar sesión con una segunda forma de autenticación.",
  "organizations.twoFactorSelectLabel": "Exigir autenticación de dos factores",
  "organizations.twoFactorSelectPlaceholder": "Selecciona una opción",
  "organizations.twoFactorChoiceNone": "No exigir 2FA",
  "organizations.twoFactorChoiceEveryone": "Exigir 2FA a todos los usuarios",
  "organizations.twoFactorEnforceTitle": "Exigir autenticación de dos factores",
  "organizations.twoFactorEnforceBody":
    "Los miembros perderán el acceso a tu organización y a sus recursos hasta que activen la autenticación de dos factores.",
  "organizations.twoFactorNeededTitle":
    "No tienes activada la autenticación de dos factores",
  "organizations.twoFactorNeededBody":
    "No puedes exigir la autenticación de dos factores en tu organización hasta que la hayas activado para ti.",
  "organizations.twoFactorEnforcedToast":
    "Ahora se exige la autenticación de dos factores.",
  "organizations.twoFactorAllowedToast":
    "Ahora se permite iniciar sesión sin autenticación de dos factores.",
  "organizations.twoFactorError":
    "No pudimos actualizar la configuración de autenticación de dos factores de tu organización. ¿Intentar de nuevo?",
  "organizations.auditNoPermission":
    "No tienes permiso para realizar esta acción.",
  "organizations.auditKeysTitle": "Claves de API de registros de auditoría",
  "organizations.auditKeysDescription":
    "Crea claves de API con acceso de solo lectura a todos los registros de auditoría de esta organización y sus espacios de trabajo.",
  "organizations.auditKeysCreate": "Crear clave de API",
  "organizations.auditKeysNoPermission":
    "No tienes permiso para gestionar las claves de API de esta organización.",
  "organizations.auditKeysLoading": "Cargando claves de API…",
  "organizations.auditKeysLoadFailed":
    "No se pudieron cargar las claves de API de tu organización.",
  "organizations.auditKeysRetry": "Reintentar",
  "organizations.auditKeysEmpty": "No hay claves de API emitidas.",
  "organizations.auditKeysColName": "Nombre",
  "organizations.auditKeysColKey": "Clave",
  "organizations.auditKeysColCreated": "Creada",
  "organizations.auditKeysColLastUsed": "Último uso",
  "organizations.auditKeysNeverUsed": "Nunca",
  "organizations.auditKeysActions": "Acciones de {label}",
  "organizations.auditKeysRevoke": "Revocar",
  "organizations.auditKeysRevokeTitle": "Revocar clave de API",
  "organizations.auditKeysRevokeBody":
    "“{label}” ya no podrá acceder a los registros de auditoría de tu organización.",
  "organizations.auditKeysRevokeCancel": "Cancelar",
  "organizations.auditKeysRevokeConfirm": "Revocar clave de API",
  "organizations.auditKeysRevokeFailed":
    "No se pudo revocar tu clave de API. Inténtalo de nuevo.",
  "organizations.auditKeysCreateTitle": "Crear una clave de API",
  "organizations.auditKeysCreatedTitle": "Clave de API creada",
  "organizations.auditKeysCreateHint":
    "Dale a tu clave de API un nombre único, como “agent” o “laptop”.",
  "organizations.auditKeysNameLabel": "Nombre de la clave de API",
  "organizations.auditKeysNamePlaceholder": "nombre",
  "organizations.auditKeysGenerate": "Generar clave de API",
  "organizations.auditKeysClose": "Cerrar",
  "organizations.auditKeysDone": "Listo",
  "organizations.auditKeysSaveNow":
    "Guarda esta clave de API ahora. No podrás volver a verla.",
  "organizations.auditKeysKeyLabel": "Clave de API",
  "organizations.auditKeysCopy": "Copiar clave de API",
  "organizations.auditKeysCopied": "Copiada",
  "organizations.auditKeysCopyFailed": "No se pudo copiar la clave.",
  "organizations.auditKeysCreateFailed":
    "No se pudo crear tu clave de API. Inténtalo de nuevo.",
  "organizations.auditKeysTooMany":
    "Has creado demasiadas claves. Inténtalo de nuevo más tarde.",
  "organizations.memberActions": "Acciones de {identity}",
  "organizations.viewDetails": "Ver detalles",
  "organizations.removeMemberItem": "Quitar miembro",
  "organizations.membersTab": "Miembros",
  "organizations.colInviteExpiry": "Vencimiento de la invitación",
  "organizations.inviteActions": "Acciones de {email}",
  "organizations.cancelInvite": "Cancelar invitación",
  "organizations.cancelInviteTitle": "¿Cancelar invitación?",
  "organizations.cancelInviteBody":
    "Si cancelas la invitación enviada a <b>{email}</b>, ya no podrá unirse a tu organización.",
  "organizations.inviteCanceled": "Se canceló la invitación para {email}.",
  "organizations.cancelInviteFailed":
    "No pudimos cancelar la invitación para {email}. ¿Quieres intentarlo de nuevo?",
  "organizations.promoteItem": "Ascender a propietario",
  "organizations.demoteItem": "Quitar como propietario",
  "organizations.makeGuestItem": "Convertir en invitado",
  "organizations.makeMemberItem": "Convertir en miembro",
  "organizations.promoteTitle": "¿Ascender a este miembro?",
  "organizations.promoteDescription":
    "Confirma que quieres ascender a <who>{identity}</who>",
  "organizations.promoteBody":
    "Ascender a <b>{identity}</b> a <b>Propietario</b> le dará acceso a información confidencial de la organización.",
  "organizations.promoteConfirm": "Ascender a Propietario",
  "organizations.promoted": "Se ascendió a {identity} a Propietario.",
  "organizations.promoteFailed":
    "No pudimos ascender a {identity} a Propietario. ¿Quieres intentarlo de nuevo?",
  "organizations.demoted": "{identity} ya no es Propietario.",
  "organizations.demoteFailed":
    "No pudimos quitar a {identity} como Propietario. ¿Quieres intentarlo de nuevo?",
  "organizations.removeDescription":
    "Confirma que quieres quitar a <who>{identity}</who>",
  "organizations.removeBody":
    "Quitar a <b>{identity}</b> de tu organización también lo quitará de todos los espacios de trabajo de la organización:",
  "organizations.detailsOwner": "Propietario",
  "organizations.detailsWorkspaces": "Espacios de trabajo",
  "organizations.detailsNoWorkspaces": "Sin espacios de trabajo",
  "organizations.detailsNoWorkspacesBody":
    "Este miembro no ha sido invitado a ningún espacio de trabajo.",
  "organizations.detailsLoginStatus":
    "Estado de inicio de sesión y autenticación",
  "organizations.detailsLoginStatusLoading":
    "Cargando el estado de inicio de sesión…",
  "organizations.loginMethodPassword": "Contraseña",
  "organizations.loginSignedIn": "Ha iniciado sesión",
  "organizations.loginNotSignedIn": "No ha iniciado sesión",
  "organizations.loginTwoFactor": "Autenticación de dos factores",
  "organizations.loginTwoFactorEnabled": "Activada",
  "organizations.loginTwoFactorNotEnabled": "No activada",
  "organizations.detailsClose": "Cerrar",
  "organizations.fieldEmailPlaceholder": "sara@example.com, tom@example.com, …",
  "organizations.fieldEmailRequired":
    "Introduce una dirección de correo electrónico",
  "organizations.inviteSent": "¡Tus invitaciones están en camino!",
  "organizations.inviteErrorTitle": "Se produjo un error.",
  "organizations.invitePartial":
    "No se pudieron enviar invitaciones a: {emails}",
  "organizations.inviteAlreadyMembers":
    "Estos usuarios ya son miembros de tu organización.",
  "organizations.inviteAlreadyInvited":
    "Estos usuarios ya tienen una invitación a tu organización.",
};

export default esOrganizations;

const esWorkspaces: Record<string, string> = {
  "workspaces.idCopyFailed": "No se pudo copiar el ID del workspace",
  "workspaces.switcherEmpty": "Selecciona un espacio de trabajo",
  "workspaces.switcherLabel": "Espacios de trabajo",
  "workspaces.switcherBilling": "Facturación",
  "workspaces.switcherSettings": "Configuración del espacio de trabajo",
  "workspaces.switcherNew": "+ Nuevo espacio de trabajo",
  "workspaces.newTitle": "Nuevo espacio de trabajo",
  "workspaces.planPickerLabel": "Plan",
  "workspaces.planHobbyName": "Hobby",
  "workspaces.planHobbyBilling": "$0/mes",
  "workspaces.planHobbyDescription": "Para particulares que están empezando.",
  "workspaces.planHobbyBulletMembers": "1 miembro",
  "workspaces.planHobbyBulletServices": "Hasta 25 servicios",
  "workspaces.planHobbyBulletWorkspaces":
    "5 espacios de trabajo Hobby por usuario",
  "workspaces.planProName": "Pro",
  "workspaces.planProBilling": "$17.50/mes",
  "workspaces.planProDescription": "Para equipos pequeños que lanzan juntos.",
  "workspaces.planProBulletMembers": "Miembros ilimitados",
  "workspaces.planProBulletServices": "Servicios ilimitados",
  "workspaces.planScaleName": "Scale",
  "workspaces.planScaleBilling": "$349.30/mes por organización",
  "workspaces.planScaleDescription":
    "Para equipos en crecimiento que necesitan roles adicionales.",
  "workspaces.planScaleBulletMembers": "Miembros ilimitados",
  "workspaces.planScaleBulletServices": "Servicios ilimitados",
  "workspaces.planScaleBulletRoles":
    "Roles adicionales (Colaborador, Lector, Facturación)",
  "workspaces.planEnterpriseName": "Enterprise",
  "workspaces.planEnterpriseBilling":
    "Condiciones personalizadas por organización",
  "workspaces.planEnterpriseDescription": "Límites y soporte personalizados.",
  "workspaces.planEnterpriseBulletLimits": "Límites personalizados",
  "workspaces.planEnterpriseBulletSupport": "Soporte personalizado",
  "workspaces.planSelect": "Seleccionar plan",
  "workspaces.planSelected": "Plan seleccionado",
  "workspaces.planFeeChargedNote":
    "La cuota mensual del plan {plan} se cobra por el tiempo que el espacio de trabajo esté en él, desde el momento en que pasa al plan, y se factura al terminar cada mes.",
  "workspaces.planUsageBillingNote":
    "El uso de servicios y almacenes de datos se factura por separado según el nivel de cada recurso.",
  "workspaces.createTitle": "Crear un espacio de trabajo",
  "workspaces.createDescription":
    "Elige sus detalles, el contacto de facturación, el plan y el método de pago.",
  "workspaces.detailsTitle": "Detalles del espacio de trabajo",
  "workspaces.billingEmail": "Correo de facturación",
  "workspaces.billingEmailHelp":
    "Los recibos y avisos de facturación de este espacio de trabajo se envían aquí.",
  "workspaces.billingEmailHobbyHelp":
    "En los espacios de trabajo Hobby, el correo de facturación es el de tu cuenta.",
  "workspaces.billingEmailError": "Introduce un correo de facturación válido.",
  "workspaces.fieldSlug": "Slug del espacio de trabajo",
  "workspaces.fieldSlugHelp":
    "Una clave única para la CLI y la API. Letras minúsculas, números y guiones, de 1 a 30 caracteres.",
  "workspaces.fieldSlugError":
    "Solo letras minúsculas, números y guiones, de 1 a 30 caracteres, sin guion al principio ni al final.",
  "workspaces.paymentTitle": "Método de pago",
  "workspaces.paymentDescription":
    "La facturación es independiente en cada espacio de trabajo. Este método de pago pertenece solo al nuevo espacio de trabajo.",
  "workspaces.paymentRequired":
    "Este espacio de trabajo requiere un método de pago.",
  "workspaces.paymentOptional":
    "Añade un método de pago ahora o continúa sin él.",
  "workspaces.paymentSelfHosted":
    "El cobro de pagos está desactivado en esta instalación autoalojada.",
  "workspaces.paymentAdd": "Añadir método de pago",
  "workspaces.paymentSave": "Guardar método de pago",
  "workspaces.paymentAdded":
    "Método de pago verificado para este espacio de trabajo.",
  "workspaces.paymentError":
    "No pudimos verificar ese método de pago. Inténtalo de nuevo.",
  "workspaces.fieldName": "Nombre",
  "workspaces.fieldDisplayNamePlaceholder": "p. ej. Acme Staging",
  "workspaces.fieldNamePlaceholder": "p. ej. acme-staging",
  "workspaces.fieldNameError":
    "Introduce un nombre de 1 a 100 caracteres sin saltos de línea.",
  "workspaces.nameEdit": "Editar el nombre del espacio de trabajo",
  "workspaces.nameNoPermission":
    "Solo los administradores del espacio de trabajo pueden cambiar su nombre.",
  "workspaces.fieldPlan": "Plan",
  "workspaces.createErrorTitle": "No se pudo crear el espacio de trabajo",
  "workspaces.createCancel": "Cancelar",
  "workspaces.createCancelError":
    "No se pudo cancelar la creación del espacio de trabajo. Inténtalo de nuevo.",
  "workspaces.createSubmit": "Crear espacio de trabajo",
  "workspaces.createSuccess": "{name} creado",
  "workspaces.createError": "No se pudo crear el espacio de trabajo",
  "workspaces.creationLoadError":
    "No se pudo cargar la configuración del espacio de trabajo. Actualiza la página para intentarlo de nuevo.",
  "workspaces.settingsTitle": "Configuración del espacio de trabajo",
  "workspaces.settingsDescription":
    "Cambia el nombre de este espacio de trabajo o revisa su plan y sus metadatos.",
  "workspaces.settingsEmpty": "Ningún espacio de trabajo seleccionado.",
  "workspaces.settingsNavigation": "Secciones de configuración",
  "workspaces.fieldEmail": "Correo electrónico",
  "workspaces.fieldEmailHelp":
    "Dirección de correo para las novedades del espacio de trabajo, como las notificaciones del sistema.",
  "workspaces.fieldEmailVerified":
    "Los avisos se envían solo a una dirección que un miembro del espacio de trabajo haya verificado.",
  "workspaces.emailNoPermission":
    "Solo los administradores del espacio de trabajo pueden cambiar su correo.",
  "workspaces.emailEdit": "Editar el correo del espacio de trabajo",
  "workspaces.fieldEmailInvalid":
    "Introduce una dirección de correo electrónico válida",
  "workspaces.emailSaved": "El correo del espacio de trabajo ahora es {email}",
  "workspaces.emailError":
    "No se pudo actualizar el correo del espacio de trabajo",
  "workspaces.emailUnreadable":
    "No se pudo cargar el correo del espacio de trabajo.",
  "workspaces.renameErrorTitle":
    "No se pudo cambiar el nombre del espacio de trabajo",
  "workspaces.renameSuccess": "Nombre cambiado a {name}",
  "workspaces.renameError":
    "No se pudo cambiar el nombre del espacio de trabajo",
  "workspaces.fieldId": "ID del espacio de trabajo",
  "workspaces.fieldCreatedAt": "Creado",
  "workspaces.dangerZoneTitle": "Zona de peligro",
  "workspaces.dangerZoneDescription":
    "Esto eliminará todos los recursos y datos de tu espacio de trabajo. Se perderán todos los servicios, almacenes de datos y variables de entorno. Esta acción no se puede deshacer.",
  "workspaces.deleteConfirmLabel": "Escribe {phrase} abajo para confirmar.",
  "workspaces.deleteErrorTitle": "No se pudo eliminar el espacio de trabajo",
  "workspaces.deleteSubmit": "Eliminar espacio de trabajo",
  "workspaces.deleteNoPermission":
    "Solo los administradores del espacio de trabajo pueden eliminarlo.",
  "workspaces.deletePrimaryWorkspace":
    "No puedes eliminar el espacio de trabajo principal de tu organización. Primero cambia a un plan inferior.",
  "workspaces.deleteOnlyWorkspace":
    "No puedes eliminar tu único espacio de trabajo. Si quieres eliminar tu cuenta, ve a la configuración de tu cuenta.",
  "workspaces.deleteSuccess": "{name} eliminado",
  "workspaces.deleteError": "No se pudo eliminar el espacio de trabajo",
  "workspaces.changePlanTrigger": "Cambiar de plan",
  "workspaces.generalTitle": "General",
  "workspaces.networkAccessTitle": "Acceso a la red",
  "workspaces.networkAccessDescription":
    "Administra el acceso a la red para tu infraestructura alojada en bex.",
  "workspaces.networkAccessReadDocs": "Leer la documentación",
  "workspaces.ipRulesTitle": "Reglas de IP de entrada",
  "workspaces.ipRulesDescription":
    "Elige qué direcciones IP pueden acceder a todos los Web Services, Static Sites, bases de datos Postgres e instancias de Key Value de este espacio de trabajo. Estas reglas se aplican además de las reglas del entorno y del servicio, por lo que un origen debe estar permitido en cada nivel. Los Private Services, Background Workers y Cron Jobs no se ven afectados.",
  "workspaces.ipRulesHint":
    "Introduce un bloque CIDR (p. ej. 203.0.113.0/24) y pulsa Añadir origen. Sin reglas, se bloquea todo el tráfico entrante; 0.0.0.0/0 y ::/0 permiten todos los orígenes IPv4 e IPv6.",
  "workspaces.ipRulesBlocked":
    "Sin reglas: se bloquea todo el tráfico entrante a los servicios y almacenes de datos de este espacio de trabajo. Añade 0.0.0.0/0 y ::/0 para permitir todos los orígenes.",
  "workspaces.ipRulesOpen": "Abierto a todas las IP de origen",
  "workspaces.ipRulesScalePlanOnly":
    "Las reglas de IP de entrada de un espacio de trabajo requieren el plan Scale o superior. Las reglas ya definidas siguen aplicándose y se pueden restablecer para permitir todo.",
  "workspaces.ipRulesAdminOnly":
    "Solo los administradores del espacio de trabajo pueden cambiar estas reglas.",
  "workspaces.ipRulesPlanRefused":
    "El plan de este espacio de trabajo no incluye reglas de IP de entrada. Mejora a Scale o superior para restringir el tráfico; siempre puedes restablecer las reglas para permitir todo.",
  "workspaces.ipRulesUnreadable":
    "No se pudieron cargar las reglas de IP de entrada de este espacio de trabajo.",
  "workspaces.ipRulesResetAllowAll": "Restablecer para permitir todo",
  "workspaces.ipRulesCIDR": "Nuevo bloque CIDR",
  "workspaces.ipRulesCIDRRule": "Bloque CIDR de la regla {number}",
  "workspaces.ipRulesDescriptionLabel": "Descripción de la nueva regla",
  "workspaces.ipRulesDescriptionRule": "Descripción de la regla {number}",
  "workspaces.ipRulesDescriptionPlaceholder": "Descripción (opcional)",
  "workspaces.ipRulesAdd": "Añadir origen",
  "workspaces.ipRulesCancel": "Cancelar",
  "workspaces.ipRulesSave": "Guardar reglas",
  "workspaces.ipRulesInvalid":
    "Introduce bloques CIDR IPv4 o IPv6 válidos y únicos.",
  "workspaces.ipRulesRemove": "Quitar {cidr}",
  "workspaces.ipRulesMoveUp": "Subir {cidr}",
  "workspaces.ipRulesMoveDown": "Bajar {cidr}",
  "workspaces.ipRulesSaved": "Reglas de IP de entrada guardadas",
  "workspaces.ipRulesSaveErrorTitle":
    "No se pudieron guardar las reglas de IP de entrada",
  "workspaces.ipRulesSaveError":
    "No se pudieron guardar las reglas de IP de entrada. Inténtalo de nuevo.",
  "workspaces.twoFactorTitle": "Autenticación de dos factores",
  "workspaces.twoFactorDescription":
    "Los miembros sin autenticación de dos factores (2FA) no pueden acceder a los recursos ni a la configuración de este espacio de trabajo hasta que la activen. Sus claves de API y claves SSH también quedan bloqueadas hasta entonces.",
  "workspaces.twoFactorSwitchLabel":
    "Exigir autenticación de dos factores (2FA)",
  "workspaces.loginRequirementStatusRequired": "Requerida",
  "workspaces.loginRequirementStatusNotRequired": "No requerida",
  "workspaces.loginRequirementAdminOnly":
    "Solo los administradores del espacio de trabajo pueden cambiar este ajuste.",
  "workspaces.twoFactorProPlanOnly":
    "Exigir la autenticación de dos factores requiere el plan Pro o superior. Un espacio de trabajo que ya la exige la mantiene hasta que un administrador la desactive.",
  "workspaces.twoFactorUnenforceError":
    "Lo sentimos. No pudimos quitar la autenticación de dos factores obligatoria en este equipo. ¿Intentar de nuevo?",
  "workspaces.twoFactorErrorUnavailable":
    "La exigencia de dos factores no está disponible en esta instalación, así que no se puede activar.",
  "workspaces.googleLoginTitle": "Inicio de sesión con Google",
  "workspaces.googleLoginDescription":
    "Los miembros que no inician sesión con la cuenta de Google de su correo electrónico de bex no pueden acceder a los recursos ni a la configuración de este espacio de trabajo. Las claves de API y claves SSH creadas con otro inicio de sesión también quedan bloqueadas.",
  "workspaces.googleLoginSwitchLabel": "Exigir inicio de sesión con Google",
  "workspaces.googleLoginProPlanOnly":
    "Exigir el inicio de sesión con Google requiere el plan Pro o superior. Un espacio de trabajo que ya lo exige lo mantiene hasta que un administrador lo desactive.",
  "workspaces.googleLoginUnenforceError":
    "No se pudo dejar de exigir el inicio de sesión con Google. Inténtalo de nuevo.",
  "workspaces.googleLoginErrorUnavailable":
    "La exigencia de inicio de sesión con Google no está disponible en esta instalación, así que no se puede activar.",
  "workspaces.googleLoginSignIn": "Iniciar sesión con Google",
  "workspaces.googleLoginSignInError":
    "No se pudo empezar a iniciar sesión con Google. Inténtalo de nuevo.",
  "workspaces.loginPreconditionTitleTwoFactor":
    "No tienes activada la autenticación de dos factores",
  "workspaces.loginPreconditionBodyTwoFactor":
    "No puedes exigir la autenticación de dos factores a tu equipo hasta que la hayas activado para ti.",
  "workspaces.loginPreconditionActionTwoFactor": "Ir a la configuración",
  "workspaces.loginPreconditionTitleGoogleLogin":
    "No has iniciado sesión con Google",
  "workspaces.loginPreconditionBodyGoogleLogin":
    "No puedes exigir el inicio de sesión único a tu equipo hasta que hayas iniciado sesión con Google.",
  "workspaces.loginEnforceTitleTwoFactor":
    "Confirmar el requisito de autenticación de dos factores en todo el equipo",
  "workspaces.loginEnforceTitleGoogleLogin":
    "Confirmar el requisito de inicio de sesión único con Google en todo el equipo",
  "workspaces.loginEnforceLoseTwoFactor":
    "Los miembros que no tengan activada la autenticación de dos factores {loseAccess} al espacio de trabajo y a sus recursos.",
  "workspaces.loginEnforceLoseGoogleLogin":
    "Los miembros que no hayan iniciado sesión con Google {loseAccess} al espacio de trabajo y a sus recursos.",
  "workspaces.loginEnforceLoseAccess": "perderán el acceso",
  "workspaces.loginEnforceForwardTwoFactor":
    "A partir de ahora, los miembros deberán activar la autenticación de dos factores para acceder a este equipo y a sus recursos.",
  "workspaces.loginEnforceForwardGoogleLogin":
    "A partir de ahora, los miembros deberán iniciar sesión con Google para acceder a este equipo y a sus recursos.",
  "workspaces.loginEnforceLosing_one":
    "{count} miembro perderá el acceso a este espacio de trabajo",
  "workspaces.loginEnforceLosing_many":
    "{count} miembros perderán el acceso a este espacio de trabajo",
  "workspaces.loginEnforceLosing_other":
    "{count} miembros perderán el acceso a este espacio de trabajo",
  "workspaces.loginEnforceErrorTwoFactor":
    "Lo sentimos. No pudimos exigir la autenticación de dos factores en este equipo. ¿Intentar de nuevo?",
  "workspaces.loginEnforceErrorGoogleLogin":
    "Lo sentimos. No pudimos exigir el inicio de sesión único con Google en este equipo. ¿Intentar de nuevo?",
  "workspaces.loginEnforceAction": "Confirmar y exigir",
  "workspaces.loginImpactRegionLabel": "Quién perdería el acceso",
  "workspaces.loginImpactChecking": "Comprobando quién perdería el acceso…",
  "workspaces.loginImpactError":
    "No se pudo comprobar quién perdería el acceso. Aun así, puedes activarlo.",
  "workspaces.loginImpactNobody":
    "Nadie perdería el acceso: todos los miembros cumplen este requisito y ninguna clave de API ni clave SSH dejaría de funcionar.",
  "workspaces.loginImpactMembersTwoFactor":
    "Cada miembro de la lista perderá el acceso hasta que active la autenticación de dos factores. Cada clave de API y clave SSH de la lista dejará de funcionar hasta que su propietario la active.",
  "workspaces.loginImpactMembersGoogleLogin":
    "Cada miembro de la lista perderá el acceso hasta que inicie sesión con la cuenta de Google de su correo electrónico de bex. Cada clave de API y clave SSH de la lista dejará de funcionar; su propietario puede crear una nueva tras iniciar sesión con Google.",
  "workspaces.loginImpactLosesAccess": "Pierde el acceso",
  "workspaces.loginImpactKeepsAccess": "Mantiene el acceso",
  "workspaces.loginImpactApiKey": "Clave de API {name}",
  "workspaces.loginImpactApiKeyInWorkspace":
    "Clave de API {name} en {workspace}",
  "workspaces.loginImpactSshKey": "Clave SSH {name}",
  "workspaces.loginImpactUnattributed":
    "Las claves de API sin creador registrado, o cuyo creador ya no es miembro, dejarán de funcionar:",
  "workspaces.loginImpactGoogleSessions":
    "A los miembros que cumplen el requisito pero han iniciado sesión de otra forma se les pedirá que inicien sesión con Google.",
  "workspaces.loginNoticeMembers_one": "{count} miembro",
  "workspaces.loginNoticeMembers_many": "{count} de miembros",
  "workspaces.loginNoticeMembers_other": "{count} miembros",
  "workspaces.loginNoticeTwoFactor_one":
    "{members} de tu equipo aún no ha activado la autenticación de dos factores.",
  "workspaces.loginNoticeTwoFactor_many":
    "{members} de tu equipo aún no han activado la autenticación de dos factores.",
  "workspaces.loginNoticeTwoFactor_other":
    "{members} de tu equipo aún no han activado la autenticación de dos factores.",
  "workspaces.loginNoticeGoogleLogin_one":
    "{members} de tu equipo aún no ha iniciado sesión con Google.",
  "workspaces.loginNoticeGoogleLogin_many":
    "{members} de tu equipo aún no han iniciado sesión con Google.",
  "workspaces.loginNoticeGoogleLogin_other":
    "{members} de tu equipo aún no han iniciado sesión con Google.",
  "workspaces.loginNoticeViewMembers_one": "Ver miembro",
  "workspaces.loginNoticeViewMembers_many": "Ver miembros",
  "workspaces.loginNoticeViewMembers_other": "Ver miembros",
  "workspaces.loginNoticeAllMembers": "Todos los miembros",
  "workspaces.loginNoticeAllTwoFactor":
    "¡{members} de tu equipo han activado la autenticación de dos factores!",
  "workspaces.loginNoticeAllGoogleLogin":
    "¡{members} de tu equipo han iniciado sesión con Google!",
  "workspaces.loginMembersTitleTwoFactor":
    "Miembros sin autenticación de dos factores",
  "workspaces.loginMembersTitleGoogleLogin":
    "Miembros sin inicio de sesión con Google",
  "workspaces.loginMembersDescription_one":
    "Este miembro tiene prohibido actualmente el acceso a este espacio de trabajo del equipo y a sus recursos.",
  "workspaces.loginMembersDescription_many":
    "Estos miembros tienen prohibido actualmente el acceso a este espacio de trabajo del equipo y a sus recursos.",
  "workspaces.loginMembersDescription_other":
    "Estos miembros tienen prohibido actualmente el acceso a este espacio de trabajo del equipo y a sus recursos.",
  "workspaces.twoFactorRemindTitle_one":
    "¿Recordarle a este usuario que active la 2FA?",
  "workspaces.twoFactorRemindTitle_many":
    "¿Recordarles a estos usuarios que activen la 2FA?",
  "workspaces.twoFactorRemindTitle_other":
    "¿Recordarles a estos usuarios que activen la 2FA?",
  "workspaces.twoFactorRemindBody_one":
    "Envía un recordatorio por correo electrónico a este usuario.",
  "workspaces.twoFactorRemindBody_many":
    "Envía recordatorios por correo electrónico a estos usuarios.",
  "workspaces.twoFactorRemindBody_other":
    "Envía recordatorios por correo electrónico a estos usuarios.",
  "workspaces.twoFactorRemindAction_one": "Enviar recordatorio",
  "workspaces.twoFactorRemindAction_many": "Enviar recordatorios",
  "workspaces.twoFactorRemindAction_other": "Enviar recordatorios",
  "workspaces.twoFactorRemindError":
    "Lo sentimos. No pudimos enviar recordatorios a estos miembros del equipo. ¿Intentar de nuevo?",
  "workspaces.twoFactorRemindSentToast":
    "¡Recordatorios enviados por correo electrónico a los miembros sin autenticación de dos factores!",
  "workspaces.twoFactorRemindLimitTitle":
    "¡Se alcanzó el límite de recordatorios!",
  "workspaces.twoFactorRemindLimitBody":
    "Parece que ya enviamos recordatorios hoy. Puedes volver a enviar recordatorios mañana.",
  "workspaces.twoFactorConfirmReminder_one":
    "Se enviará un recordatorio para activar la 2FA a este miembro.",
  "workspaces.twoFactorConfirmReminder_many":
    "Se enviarán recordatorios para activar la 2FA a estos miembros.",
  "workspaces.twoFactorConfirmReminder_other":
    "Se enviarán recordatorios para activar la 2FA a estos miembros.",
  "workspaces.overlappingDeployPolicyTitle":
    "Política de despliegues superpuestos",
  "workspaces.overlappingDeployPolicyDescription":
    "Elige qué ocurre cuando se activa el despliegue de un servicio mientras otro despliegue suyo está en curso.",
  "workspaces.overlappingDeployPolicyWait": "Esperar",
  "workspaces.overlappingDeployPolicyWaitDescription":
    "Deja que termine el despliegue en curso y pasa directamente al último despliegue activado.",
  "workspaces.overlappingDeployPolicyOverride": "Reemplazar",
  "workspaces.overlappingDeployPolicyOverrideDescription":
    "Cancela de inmediato el despliegue en curso e inicia el nuevo.",
  "workspaces.overlappingDeployPolicySave": "Guardar",
  "workspaces.overlappingDeployPolicySaving": "Guardando…",
  "workspaces.overlappingDeployPolicySaved":
    "Política de despliegues superpuestos guardada",
  "workspaces.overlappingDeployPolicyError":
    "No se pudo guardar la política de despliegues superpuestos. Inténtalo de nuevo.",
  "workspaces.overlappingDeployPolicyAdminOnly":
    "Solo los administradores del espacio de trabajo pueden cambiar esta política.",
  "workspaces.orgDowngradePersonRole": "{person} ({role})",
  "workspaces.orgDowngradeIpRuleWorkspace": "este espacio de trabajo",
  "workspaces.orgDowngradeIpRuleEnvironment": "el entorno {name}",
  "workspaces.orgDowngradeIpRuleService": "el servicio {name}",
  "workspaces.orgPlanOnPrimaryError":
    "El plan de este espacio de trabajo es el de su organización. Cámbialo en el espacio de trabajo principal de la organización.",
  "workspaces.orgPlanSecondaryNote":
    "Incluido en el plan de tu organización. El espacio de trabajo principal de la organización gestiona su plan y su facturación.",
  "workspaces.orgPlanPrimarySettingsLink": "Ir al espacio de trabajo principal",
  "workspaces.orgPlanPrimaryBillingLink":
    "Ir a la facturación del espacio de trabajo principal",
  "workspaces.privacyTitle": "Privacidad del espacio de trabajo",
  "workspaces.privacyDescription":
    "Elige quién de tu organización puede unirse a este espacio de trabajo.",
  "workspaces.privacyPublic": "Público",
  "workspaces.privacyPublicDescription":
    "Cualquier miembro de tu organización puede unirse por su cuenta a este espacio de trabajo.",
  "workspaces.privacyInviteOnly": "Solo por invitación",
  "workspaces.privacyInviteOnlyDescription":
    "Solo los administradores del espacio de trabajo pueden invitar a personas a este espacio de trabajo.",
  "workspaces.privacySave": "Guardar",
  "workspaces.privacySaving": "Guardando…",
  "workspaces.privacySaved": "Privacidad del espacio de trabajo guardada",
  "workspaces.privacyError":
    "No se pudo guardar la privacidad del espacio de trabajo. Inténtalo de nuevo.",
  "workspaces.loginRequirementRequiredByOrganization":
    "Lo exige {organization} en todos sus espacios de trabajo.",
  "workspaces.loginRequirementOrganizationSettingsLink":
    "Cámbialo en la configuración de la organización",
  "workspaces.loginMethodRequiredByOrganization":
    "{organization} requiere iniciar sesión con {methods} en todos sus espacios de trabajo.",
  "workspaces.loginMethodRequiredTitle":
    "Inicia sesión con {methods} para acceder a este equipo",
  "workspaces.loginMethodRequiredBody":
    "Este equipo requiere iniciar sesión con {methods}. Hasta que inicies sesión con el método correcto, no podrás acceder a este equipo.",
  "workspaces.requiredDialogSettings": "Ir a la configuración",
  "workspaces.loginMethodRequiredSignOut": "Cerrar sesión y volver a iniciarla",
  "workspaces.twoFactorRequiredTitle":
    "Activa la autenticación de dos factores para acceder a este equipo",
  "workspaces.twoFactorRequiredBody":
    "Este equipo requiere la autenticación de dos factores. Hasta que la actives en tu cuenta personal, no podrás acceder a este equipo.",
  "workspaces.twoFactorSetupTitle":
    "Es hora de configurar la autenticación de dos factores en tu cuenta",
  "workspaces.twoFactorSetupBodyOne":
    "Tu equipo ahora requiere la autenticación de dos factores. Hasta que actives 2FA, no podrás acceder al equipo ni a sus recursos.",
  "workspaces.twoFactorSetupBodyMany":
    "Tus equipos ahora requieren la autenticación de dos factores. Hasta que actives 2FA, no podrás acceder a estos equipos ni a sus recursos.",
  "workspaces.loginMethodNamePassword": "tu correo electrónico y contraseña",
  "workspaces.loginMethodNameGoogle": "Google",
  "workspaces.updatePlanPageTitle": "Cambiar plan",
  "workspaces.updatePlanTitle": "Cambiar plan de {name}",
  "workspaces.updatePlanConfirmTitle": "Cambiar plan de {name}",
  "workspaces.updatePlanBack": "Atrás",
  "workspaces.updatePlanSelectTitle": "Selecciona un plan",
  "workspaces.updatePlanCompare":
    "Obtén más información o compara los planes en nuestra {link}.",
  "workspaces.updatePlanPricingLink": "página de precios",
  "workspaces.updatePlanPaymentTitle": "Método de pago",
  "workspaces.updatePlanCardRequired":
    "Este plan de workspace requiere una tarjeta para los servicios de pago y el cómputo.",
  "workspaces.updatePlanHowBillingWorks": "Cómo funciona la facturación",
  "workspaces.updatePlanWorkspaceBillingTitle": "Facturación del workspace",
  "workspaces.updatePlanWorkspaceBillingBody":
    "La facturación es independiente para cada workspace. Se cobrarán a tu tarjeta las tarifas de los servicios de pago o del cómputo de este workspace.",
  "workspaces.updatePlanErrorsSummary":
    "Hay algunos errores en tu selección. Revísalos y corrígelos para continuar.",
  "workspaces.updatePlanErrorPrefix": "Se produjo un error. {message}",
  "workspaces.updatePlanPaymentRequired":
    "Añade una tarjeta válida para cambiar a un plan de pago.",
  "workspaces.updatePlanServerError":
    "Error del servidor al enviar. Inténtalo de nuevo",
  "workspaces.updatePlanSubmit": "Seleccionar plan",
  "workspaces.updatePlanCancel": "Cancelar",
  "workspaces.updatePlanNoPermission":
    "Tu rol no puede cambiar el plan de este workspace. Pide ayuda a un administrador del workspace.",
  "workspaces.planCurrentBadge": "Plan actual",
  "workspaces.planNewBadge": "Nuevo plan",
  "workspaces.planContact": "Contactar",
  "workspaces.updatePlanSummaryTitle": "Resumen del nuevo plan",
  "workspaces.updatePlanConfirmDowngradeTitle":
    "Confirmar el cambio a un plan inferior",
  "workspaces.updatePlanConfirmChangesIncluding":
    "Para iniciar los cambios en tu plan, entre ellos:",
  "workspaces.updatePlanConfirmTypeAfterList":
    "Escribe {phrase} en el cuadro de texto y haz clic en el botón de confirmar.",
  "workspaces.updatePlanConfirmType":
    "Para iniciar los cambios en tu plan, escribe {phrase} en el cuadro de texto y haz clic en el botón de confirmar.",
  "workspaces.updatePlanConfirmSubmit": "Confirmar",
  "workspaces.updatePlanErrorTitle": "Se produjo un error.",
  "workspaces.updatePlanError": "Error al actualizar el plan.",
  "workspaces.updatePlanRemovesOrganization": "La organización se eliminará.",
  "workspaces.updatePlanRemovesOrganizationDetail":
    "Sus funciones de nivel de organización terminan y este workspace continúa como workspace independiente.",
  "workspaces.planEffectItemsAndMore_one": "{items} y {count} más",
  "workspaces.planEffectItemsAndMore_many": "{items} y {count} más",
  "workspaces.planEffectItemsAndMore_other": "{items} y {count} más",
  "workspaces.planEffectOrgLoginEnforcementLead":
    "Se eliminará la exigencia de inicio de sesión a nivel de organización.",
  "workspaces.planEffectOrgLoginEnforcementDetail":
    "Los miembros del equipo podrán usar otros métodos de inicio de sesión según la configuración del workspace.",
  "workspaces.planEffectLoginEnforcementLead":
    "La exigencia de inicio de sesión del espacio de trabajo se desactivará.",
  "workspaces.planEffectLoginEnforcementDetail":
    "Los miembros podrán iniciar sesión sin {list}.",
  "workspaces.planEffectLoginEnforcementTwoFactor":
    "autenticación de dos factores",
  "workspaces.planEffectLoginEnforcementGoogleLogin":
    "inicio de sesión con Google",
  "workspaces.planEffectPitrRetentionLead":
    "El periodo de retención de la recuperación puntual se reducirá de {from} días a {to} días.",
  "workspaces.planEffectPitrRetentionDetail":
    "Las bases de datos Postgres de pago solo se podrán recuperar dentro de los últimos {to} días.",
  "workspaces.planEffectPitrRetentionAffectedDetail_one":
    "Afecta a {count} base de datos ({list}).",
  "workspaces.planEffectPitrRetentionAffectedDetail_many":
    "Afecta a {count} bases de datos ({list}).",
  "workspaces.planEffectPitrRetentionAffectedDetail_other":
    "Afecta a {count} bases de datos ({list}).",
  "workspaces.planEffectLogsMetricsRetentionLead":
    "La retención de registros y métricas se reducirá de {from} días a {to} días.",
  "workspaces.planEffectLogsMetricsRetentionDetail":
    "Los registros y métricas anteriores a {to} días dejarán de estar disponibles.",
  "workspaces.planEffectKeptBuildsLead":
    "Las compilaciones retenidas para reversión instantánea se reducirán de {from} a {to}.",
  "workspaces.planEffectKeptBuildsDetail":
    "Se eliminarán las compilaciones anteriores a las {to} más recientes por servicio.",
  "workspaces.planEffectAutoscalingActiveLead":
    "Se desactivará el escalado automático",
  "workspaces.planEffectAutoscalingActiveDetail_one":
    "para {count} servicio activo ({list}). Volverá al número de instancias configurado manualmente.",
  "workspaces.planEffectAutoscalingActiveDetail_many":
    "para {count} servicios activos ({list}). Volverán a sus números de instancias configurados manualmente.",
  "workspaces.planEffectAutoscalingActiveDetail_other":
    "para {count} servicios activos ({list}). Volverán a sus números de instancias configurados manualmente.",
  "workspaces.planEffectAutoscalingUnavailableLead":
    "El autoescalado no estará disponible.",
  "workspaces.planEffectAutoscalingUnavailableDetail":
    "En adelante podrás configurar el número de instancias manualmente.",
  "workspaces.planEffectWebhooksExistingLead":
    "No se podrán crear nuevos webhooks.",
  "workspaces.planEffectWebhooksExistingDetail":
    "Los webhooks existentes ({list}) seguirán entregando eventos, pero no podrás añadir nuevos.",
  "workspaces.planEffectWebhooksUnavailableLead":
    "Los webhooks no estarán disponibles.",
  "workspaces.planEffectWebhooksUnavailableDetail":
    "No podrás añadir destinos de webhook en Hobby.",
  "workspaces.planEffectWebhooksLimitLead":
    "El límite de destinos de webhook se reducirá de {from} a {to}.",
  "workspaces.planEffectWebhooksLimitExistingDetail":
    "Los webhooks existentes ({list}) seguirán entregando eventos, pero no podrás añadir otro hasta tener menos de {to}.",
  "workspaces.planEffectWebhooksLimitOneDetail":
    "Podrás configurar hasta {to} destino de webhook.",
  "workspaces.planEffectWebhooksLimitManyDetail":
    "Podrás configurar hasta {to} destinos de webhook.",
  "workspaces.planEffectRequestLogsLead":
    "Los registros de solicitudes HTTP y las métricas de latencia no estarán disponibles.",
  "workspaces.planEffectRequestLogsDetail":
    "Los workspaces Hobby solo incluyen registros básicos de aplicación y métricas de recursos.",
  "workspaces.planEffectAuditLogsLead":
    "Los registros de auditoría del workspace no estarán disponibles.",
  "workspaces.planEffectAuditLogsDetail":
    "Si vuelves a actualizar más adelante, el historial de auditoría comenzará desde la fecha de actualización.",
  "workspaces.planEffectManagedOidcLead":
    "Los tokens de OIDC gestionado dejarán de montarse",
  "workspaces.planEffectManagedOidcDetail_one":
    "en el próximo despliegue de {count} servicio ({list}).",
  "workspaces.planEffectManagedOidcDetail_many":
    "en el próximo despliegue de {count} servicios ({list}).",
  "workspaces.planEffectManagedOidcDetail_other":
    "en el próximo despliegue de {count} servicios ({list}).",
  "workspaces.planEffectBillingEmailLead":
    "Se restablecerá el correo electrónico de facturación personalizado.",
  "workspaces.planEffectBillingEmailDetail":
    "Las facturas y avisos de facturación se enviarán al correo de la cuenta del propietario del workspace.",
  "workspaces.planEffectCustomDomainsLead":
    "Los dominios personalizados por encima de {to} se facturarán por uso.",
  "workspaces.planEffectCustomDomainsDetail":
    "Este workspace tiene actualmente {from} dominios personalizados; los dominios que superen los {to} incluidos se cobran a {price}/dominio al mes.",
  "workspaces.planEffectCustomDomainsWorkspacesDetail_one":
    "{count} workspace ({list}) supera los {to} dominios personalizados incluidos; los dominios que superen {to} por workspace se cobran a {price}/dominio al mes.",
  "workspaces.planEffectCustomDomainsWorkspacesDetail_many":
    "{count} workspaces ({list}) superan los {to} dominios personalizados incluidos; los dominios que superen {to} por workspace se cobran a {price}/dominio al mes.",
  "workspaces.planEffectCustomDomainsWorkspacesDetail_other":
    "{count} workspaces ({list}) superan los {to} dominios personalizados incluidos; los dominios que superen {to} por workspace se cobran a {price}/dominio al mes.",
  "workspaces.planEffectAgentIdleTimeoutLead":
    "Los tiempos de espera de inactividad personalizados para sesiones de agente no estarán disponibles.",
  "workspaces.planEffectAgentIdleTimeoutDetail":
    "Las nuevas sesiones de agente usarán el tiempo de inactividad predeterminado de 5 minutos.",
  "workspaces.planUpdated": "Tu workspace ahora tiene el plan {plan}.",
  "workspaces.planUpdatedWelcome": "Bienvenido al plan {plan}.",
  "workspaces.planComparisonCurrent": "Plan actual",
  "workspaces.planComparisonNew": "Nuevo plan",
  "workspaces.planComparisonHighlights": "Aspectos destacados",
  "workspaces.planComparisonMissing": "No incluido:",
  "workspaces.planHighlightJustForMe": "Solo para mí",
  "workspaces.planHighlightUnlimitedMembers": "Miembros del equipo ilimitados",
  "workspaces.planHighlightIncludedDomains":
    "{included} dominios personalizados incluidos, luego {price}/dominio",
  "workspaces.planHighlightUnlimitedDomains":
    "Dominios personalizados ilimitados",
  "workspaces.planHighlightTwoEnvironments": "2 entornos por proyecto",
  "workspaces.planHighlightUnlimitedEnvironments":
    "Proyectos y entornos ilimitados",
  "workspaces.planHighlightRetention":
    "Ventana de {days} días para registros y métricas",
  "workspaces.planHighlightBasicLogs": "Registros y métricas básicos",
  "workspaces.planHighlightRequestLogs":
    "Registros de solicitudes HTTP y métricas de tiempo de respuesta",
  "workspaces.planHighlightKeptBuilds":
    "{builds} builds conservados para reversión instantánea",
  "workspaces.planHighlightAuditLogs": "Registros de auditoría del workspace",
  "workspaces.planHighlightOrganization":
    "Una organización, con más workspaces, roles adicionales y reglas de IP entrantes",
  "workspaces.planBlockerMemberLimitTitle": "Demasiados usuarios en el equipo.",
  "workspaces.planBlockerMemberLimitOne":
    "Los workspaces {plan} solo pueden tener 1 usuario.",
  "workspaces.planBlockerMemberLimitMany":
    "Los workspaces {plan} solo pueden tener hasta {limit} usuarios.",
  "workspaces.planBlockerUpdateTeamMembers": "Actualizar miembros del equipo",
  "workspaces.planBlockerServiceLimitTitle":
    "Demasiados servicios en el workspace.",
  "workspaces.planBlockerServiceLimit":
    "Los workspaces {plan} solo pueden tener hasta {limit} servicios.",
  "workspaces.planBlockerUpdateServices": "Actualizar servicios",
  "workspaces.planBlockerWorkspaceLimitTitle": "Demasiados workspaces Hobby.",
  "workspaces.planBlockerWorkspaceLimit":
    "No puedes tener más de {limit} workspaces Hobby. Cambia a un plan superior o elimina otro workspace Hobby.",
  "workspaces.planBlockerWorkspaceLimitsDocs": "Límites de workspace",
  "workspaces.planBlockerWorkspacesTitle": "Demasiados workspaces.",
  "workspaces.planBlockerWorkspaces": "{plan} no admite más de un workspace.",
  "workspaces.planBlockerUpdateWorkspaces": "Actualizar workspaces",
  "workspaces.planBlockerOwnerTitle":
    "Solo los propietarios pueden cambiar el plan de la organización.",
  "workspaces.planBlockerOwner":
    "El plan de este espacio de trabajo es el de la organización. Pide a un propietario de la organización que lo cambie.",
  "workspaces.planBlockerViewOrgMembers": "Ver los miembros de la organización",
  "workspaces.planBlockerRolesTitle":
    "No se puede cambiar a un plan inferior mientras se usan roles no disponibles",
  "workspaces.planBlockerRolesOne":
    "{plan} no admite el rol {roles}. Para cambiar tu workspace a un plan inferior, primero cambia los miembros del equipo y las invitaciones pendientes afectados a Developer o Admin.",
  "workspaces.planBlockerRolesMany":
    "{plan} no admite los roles {roles}. Para cambiar tu workspace a un plan inferior, primero cambia los miembros del equipo y las invitaciones pendientes afectados a Developer o Admin.",
  "workspaces.planBlockerIpRulesTitle":
    "Las listas de IP permitidas deben eliminarse antes de cambiar a un plan inferior.",
  "workspaces.planBlockerIpRules":
    "Elimina todas las configuraciones de listas de IP permitidas de tu workspace, entornos y servicios antes de cambiar de plan.",
  "workspaces.planBlockerUpdateIpRules": "Actualizar reglas de IP entrantes",
  "workspaces.planBlockerOtherTitle": "Este plan aún no se puede seleccionar.",
  "workspaces.planBlockerOther":
    "Este workspace aún no cumple los límites del plan {plan}.",
  "workspaces.paywallUpgrade": "Mejorar plan",
  "workspaces.paywallLearnMore": "Más información",
};

export default esWorkspaces;

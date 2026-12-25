const esTeam: Record<string, string> = {
  "team.title": "Equipo",
  "team.description":
    "Las personas de este espacio de trabajo y lo que pueden hacer. Invita a compañeros por correo electrónico y asigna un rol; los roles se aplican en todos los recursos.",
  "team.searchLabel": "Buscar miembros",
  "team.searchPlaceholder": "Buscar miembros",
  "team.emptyTitle": "Aún no hay miembros",
  "team.emptyBody":
    "Invita a alguien para empezar a colaborar en este espacio de trabajo.",
  "team.noMatchesTitle": "No hay resultados coincidentes",
  "team.colMember": "Correo del miembro",
  "team.colRole": "Rol",
  "team.invite": "Invitar",
  "team.inviteTitle": "Invitar a miembros del equipo",
  "team.inviteDescription": "Las invitaciones pendientes caducan en 7 días.",
  "team.fieldEmail": "Dirección de correo electrónico",
  "team.fieldEmailPlaceholder": "sara@example.com, tom@example.com, …",
  "team.fieldEmailInvalid":
    "Introduce una dirección de correo electrónico válida",
  "team.fieldRole": "Rol",
  "team.inviteCancel": "Cancelar",
  "team.inviteSubmit": "Enviar invitación",
  "team.inviteErrorPlanTitle": "Tu plan no admite esta invitación",
  "team.inviteErrorPlanCta": "Cambiar de plan",
  "team.inviteErrorPlanLimitRole":
    "El plan {plan} no ofrece este rol. Mejora tu plan para acceder a todos los roles.",
  "team.roleFor": "Rol de {identity}",
  "team.removeTitle": "¿Quitar miembro del equipo?",
  "team.removeSuccess": "Se quitó a {identity} de {workspace}.",
  "team.removeError":
    "Lo sentimos. No pudimos quitar a este miembro del equipo. ¿Quieres intentarlo de nuevo?",
  "team.lastAdminError":
    "Un espacio de trabajo debe conservar al menos un administrador.",
  "team.roleChangeTitleSelf": "Cambiar tu rol a <b>{role}</b>",
  "team.roleChangeTitleMember":
    "Cambiar el rol de este miembro a <b>{role}</b>",
  "team.roleChangeToAdminSelf":
    "Con el rol de <a>administrador</a> tendrás acceso a información confidencial del espacio de trabajo.",
  "team.roleChangeToAdminMember":
    "Con el rol de <a>administrador</a>, este miembro tendrá acceso a información confidencial del espacio de trabajo.",
  "team.roleChangeDemoteSelf":
    "Ya no podrás acceder a información confidencial del espacio de trabajo como <a>{role}</a>.",
  "team.roleChangeNoUndo": "No podrás deshacer esta acción.",
  "team.roleChangeConfirm": "Actualizar",
  "team.lastAdminTitle":
    "Los espacios de trabajo deben tener al menos un administrador",
  "team.lastAdminRoleBody":
    "Para cambiar tu rol, primero asigna el rol de <b>administrador</b> a otro miembro.",
  "team.roleChangedSelf": "Tu rol ahora es {role}.",
  "team.roleChangedMember":
    "{identity} ahora tiene el rol de {role} en {workspace}.",
  "team.roleChangeErrorSelf":
    "Lo sentimos. No pudimos actualizar tu rol. ¿Intentarlo de nuevo?",
  "team.roleChangeErrorMember":
    "Lo sentimos. No pudimos actualizar el rol de este miembro. ¿Intentarlo de nuevo?",
  "team.roleLower.VIEWER": "lector",
  "team.roleLower.CONTRIBUTOR": "colaborador",
  "team.roleLower.DEVELOPER": "desarrollador",
  "team.roleLower.ADMIN": "administrador",
  "team.roleLower.BILLING": "facturación",
  "team.roleWithArticle.VIEWER": "lector",
  "team.roleWithArticle.CONTRIBUTOR": "colaborador",
  "team.roleWithArticle.DEVELOPER": "desarrollador",
  "team.roleWithArticle.ADMIN": "administrador",
  "team.roleWithArticle.BILLING": "facturación",
  "team.resendInvite": "Reenviar invitación",
  "team.resendInviteSuccess": "Invitación reenviada a {email}",
  "team.resendInviteError": "No se pudo reenviar esa invitación",
  "team.seatUsage": "{used} de {limit} puestos",
  "team.seatCount_one": "{count} puesto en uso",
  "team.seatCount_many": "{count} de puestos en uso",
  "team.seatCount_other": "{count} puestos en uso",
  "team.mfaEnabled": "2FA",
  "team.leaveTitle": "¿Salir del espacio de trabajo?",
  "team.leaveAction": "Salir del espacio de trabajo",
  "team.leaveError":
    "Lo sentimos. No pudimos sacarte de este espacio de trabajo. ¿Quieres intentarlo de nuevo?",
  "team.you": "Tú",
  "team.mfaEnabledTooltip": "Autenticación de dos factores activada",
  "team.identityUnresolved": "Sin resolver",
  "team.identityUnresolvedTooltip":
    "No se pudo consultar la cuenta de este miembro. Sigue ocupando un puesto hasta que un administrador lo quite.",
  "team.inviteAcceptedAlready": "Esa invitación ya se usó",
  "team.inviteAcceptExpired": "Esa invitación ha caducado: pide una nueva",
  "team.inviteAcceptError": "No se pudo aceptar esa invitación",
  "team.errorTitle": "No se pudo cargar el equipo",
  "team.errorBody":
    "Algo salió mal al cargar los miembros de este espacio de trabajo. Inténtalo de nuevo.",
  "team.role.VIEWER": "Lector",
  "team.role.CONTRIBUTOR": "Colaborador",
  "team.role.DEVELOPER": "Desarrollador",
  "team.role.ADMIN": "Administrador",
  "team.role.BILLING": "Facturación",
  "team.twoFactorRequiredNotEnabled": "2FA requerida, no activada",
  "team.twoFactorRequiredNotEnabledTooltip":
    "Este espacio de trabajo requiere autenticación de dos factores. Este miembro no puede acceder hasta que active 2FA.",
  "team.fieldEmailRequired": "Introduce una dirección de correo electrónico",
  "team.inviteSent": "¡Tus invitaciones están en camino!",
  "team.inviteErrorTitle": "Se produjo un error.",
  "team.invitePartial": "No se pudieron enviar invitaciones a: {emails}",
  "team.inviteFailed":
    "Lo sentimos. No pudimos enviar estas invitaciones. ¿Quieres intentarlo de nuevo?",
  "team.inviteAlreadyMembers":
    "Estos usuarios ya forman parte del espacio de trabajo.",
  "team.hobbyWall":
    "Colabora con miembros del equipo ilimitados mejorando al plan {plan}.",
  "team.inviteSeatLimit":
    "Se superó el límite de puestos del espacio de trabajo. Mejora tu plan u omite una dirección de correo electrónico.",
  "team.invitePaymentInfo":
    "Agrega la información de pago de este equipo antes de invitar a miembros.",
  "team.youSuffix": "(tú)",
  "team.rowActions": "Acciones para {identity}",
  "team.pendingInvite": "Invitación pendiente",
  "team.inviteExpires": "Caduca {when}",
  "team.inviteExpired": "Caducó {when}",
  "team.resetSearch": "Restablecer búsqueda",
  "team.inviteSearched": "Invitar a {email}",
  "team.removeAction": "Quitar miembro del equipo",
  "team.cancelInviteAction": "Cancelar invitación",
  "team.cancelInviteTitle": "¿Cancelar invitación?",
  "team.cancelInviteBody":
    "Si cancelas la invitación, <b>{email}</b> ya no podrá unirse a tu espacio de trabajo.",
  "team.cancelInviteSuccess":
    "Se canceló la invitación de {email} para unirse a {workspace}.",
  "team.cancelInviteError":
    "Lo sentimos. No pudimos cancelar esta invitación. ¿Quieres intentarlo de nuevo?",
  "team.leaveBody":
    "Perderás el acceso a los recursos de este espacio de trabajo.",
  "team.leaveSuccess": "Saliste de {workspace}.",
  "team.removeBody":
    "Este miembro perderá el acceso a los recursos de este espacio de trabajo.",
  "team.removeKeysBody":
    "Asegúrate de actualizar los servicios o flujos de trabajo que dependan de las credenciales de Git o las claves de API de <b>{identity}</b>.",
  "team.lastAdminLeaveBody":
    "Para salir del espacio de trabajo, primero asigna el rol de <b>administrador</b> a otro miembro.",
  "team.fieldRoleHelp": "Más información sobre los <a>roles de miembro</a>.",
  "team.roleDescription.VIEWER":
    "Tiene acceso de solo lectura a los recursos del espacio de trabajo",
  "team.roleDescription.CONTRIBUTOR":
    "Tiene acceso de gestión limitado a los recursos existentes",
  "team.roleDescription.DEVELOPER":
    "Tiene acceso completo a los recursos del espacio de trabajo (excepto en entornos protegidos)",
  "team.roleDescription.ADMIN":
    "Tiene acceso completo a todos los recursos, la configuración y la facturación del espacio de trabajo",
  "team.roleDescription.BILLING":
    "Gestiona la facturación y los datos de pago del espacio de trabajo",
};

export default esTeam;

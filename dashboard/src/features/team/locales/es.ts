import type { TranslationEntry } from "@/i18n";

const esTeam: Record<string, TranslationEntry> = {
  "team.title": {
    message: "Equipo",
    description: "Settings Team section card title",
  },
  "team.description": {
    message:
      "Las personas de este espacio de trabajo y lo que pueden hacer. Invita a compañeros por correo electrónico y asigna un rol; los roles se aplican en todos los recursos.",
    description: "Settings Team section card description",
  },
  "team.searchLabel": {
    message: "Buscar miembros",
    description:
      "Accessible label for the member search field over the Team and org Members tables",
  },
  "team.searchPlaceholder": {
    message: "Buscar miembros",
    description:
      "Placeholder for the member search field over the Team and org Members tables (Render's words)",
  },
  "team.emptyTitle": {
    message: "Aún no hay miembros",
    description: "Accepted-member table empty-state title",
  },
  "team.emptyBody": {
    message:
      "Invita a alguien para empezar a colaborar en este espacio de trabajo.",
    description: "Accepted-member table empty-state description",
  },
  "team.noMatchesTitle": {
    message: "No hay resultados coincidentes",
    description:
      "Team or org Members table: the search matches no row (Render's words)",
  },
  "team.colMember": {
    message: "Correo del miembro",
    description:
      "Team table column header — the member's or invite's email (Render's words)",
  },
  "team.colRole": {
    message: "Rol",
    description: "Team table column header — the member's role",
  },
  "team.invite": {
    message: "Invitar",
    description: "Button that opens the invite dialog",
  },
  "team.inviteTitle": {
    message: "Invitar a miembros del equipo",
    description: "Invite dialog title (Render's words)",
  },
  "team.inviteDescription": {
    message: "Las invitaciones pendientes caducan en 7 días.",
    description:
      "Invite dialog description: how long a pending invite lasts (Render's words)",
  },
  "team.fieldEmail": {
    message: "Dirección de correo electrónico",
    description: "Invite dialog email field label",
  },
  "team.fieldEmailPlaceholder": {
    message: "sara@example.com, tom@example.com, …",
    description:
      "Invite dialog email field placeholder: several addresses, comma-separated (Render's words)",
  },
  "team.fieldEmailInvalid": {
    message: "Introduce una dirección de correo electrónico válida",
    description:
      "Invite dialog: an entered address is malformed (Render's words)",
  },
  "team.fieldRole": {
    message: "Rol",
    description: "Invite dialog role field label",
  },
  "team.inviteCancel": {
    message: "Cancelar",
    description: "Invite dialog cancel button",
  },
  "team.inviteSubmit": {
    message: "Enviar invitación",
    description: "Invite dialog submit button",
  },
  "team.inviteErrorPlanTitle": {
    message: "Tu plan no admite esta invitación",
    description:
      "Title of the inline alert when the workspace plan's member cap or role set blocks an invite",
  },
  "team.inviteErrorPlanCta": {
    message: "Cambiar de plan",
    description:
      "Link from the blocked-invite alert to the workspace settings plan section",
  },
  "team.inviteErrorPlanLimitRole": {
    message:
      "El plan {plan} no ofrece este rol. Mejora tu plan para acceder a todos los roles.",
    description:
      "Plan role-gate refusal in the invite dialog — shown when the chosen role isn't available on the current plan",
  },
  "team.roleFor": {
    message: "Rol de {identity}",
    description:
      "Accessible name of a member row's role picker, naming the member (w4/150)",
  },
  "team.removeTitle": {
    message: "¿Quitar miembro del equipo?",
    description: "Title of Render's dialog removing another member",
  },
  "team.removeSuccess": {
    message: "Se quitó a {identity} de {workspace}.",
    description: "Toast after another member is removed (Render's words)",
  },
  "team.removeError": {
    message:
      "Lo sentimos. No pudimos quitar a este miembro del equipo. ¿Quieres intentarlo de nuevo?",
    description:
      "Remove dialog: the removal failed without a server reason (Render's words)",
  },
  "team.lastAdminError": {
    message: "Un espacio de trabajo debe conservar al menos un administrador.",
    description: "Toast when the last-admin guard refuses a demote/remove",
  },
  "team.roleChangeTitleSelf": {
    message: "Cambiar tu rol a <b>{role}</b>",
    description:
      "Title of Render's role dialog on the caller's own row; <b> marks the role",
  },
  "team.roleChangeTitleMember": {
    message: "Cambiar el rol de este miembro a <b>{role}</b>",
    description:
      "Title of Render's role dialog promoting another member; <b> marks the role",
  },
  "team.roleChangeToAdminSelf": {
    message:
      "Con el rol de <a>administrador</a> tendrás acceso a información confidencial del espacio de trabajo.",
    description:
      "Role dialog body when the caller would become Admin; <a> links the role to the members docs",
  },
  "team.roleChangeToAdminMember": {
    message:
      "Con el rol de <a>administrador</a>, este miembro tendrá acceso a información confidencial del espacio de trabajo.",
    description:
      "Role dialog body when another member would become Admin; <a> links the role to the members docs",
  },
  "team.roleChangeDemoteSelf": {
    message:
      "Ya no podrás acceder a información confidencial del espacio de trabajo como <a>{role}</a>.",
    description:
      "Role dialog body when the caller steps down; {role} is the role with its article; <a> links it to the members docs",
  },
  "team.roleChangeNoUndo": {
    message: "No podrás deshacer esta acción.",
    description: "Bold warning in the role dialog when the caller steps down",
  },
  "team.roleChangeConfirm": {
    message: "Actualizar",
    description: "Confirm button of the role dialog",
  },
  "team.lastAdminTitle": {
    message: "Los espacios de trabajo deben tener al menos un administrador",
    description:
      "Title of Render's dialog when the only Admin chooses another role",
  },
  "team.lastAdminRoleBody": {
    message:
      "Para cambiar tu rol, primero asigna el rol de <b>administrador</b> a otro miembro.",
    description: "Body of the last-admin dialog; <b> marks the role name",
  },
  "team.roleChangedSelf": {
    message: "Tu rol ahora es {role}.",
    description:
      "Toast after the caller changes their own role; {role} is the role in a sentence",
  },
  "team.roleChangedMember": {
    message: "{identity} ahora tiene el rol de {role} en {workspace}.",
    description:
      "Toast after another member's role changes; {role} is the role with its article",
  },
  "team.roleChangeErrorSelf": {
    message: "Lo sentimos. No pudimos actualizar tu rol. ¿Intentarlo de nuevo?",
    description:
      "Toast when the caller's own role change fails without a server reason",
  },
  "team.roleChangeErrorMember": {
    message:
      "Lo sentimos. No pudimos actualizar el rol de este miembro. ¿Intentarlo de nuevo?",
    description:
      "Toast when another member's role change fails without a server reason",
  },
  "team.roleLower.VIEWER": {
    message: "lector",
    description:
      "The VIEWER role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleLower.CONTRIBUTOR": {
    message: "colaborador",
    description:
      "The CONTRIBUTOR role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleLower.DEVELOPER": {
    message: "desarrollador",
    description:
      "The DEVELOPER role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleLower.ADMIN": {
    message: "administrador",
    description:
      "The ADMIN role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleLower.BILLING": {
    message: "facturación",
    description:
      "The BILLING role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleWithArticle.VIEWER": {
    message: "lector",
    description:
      'The VIEWER role inside a sentence with its article, as in "as a developer"',
  },
  "team.roleWithArticle.CONTRIBUTOR": {
    message: "colaborador",
    description:
      'The CONTRIBUTOR role inside a sentence with its article, as in "as a developer"',
  },
  "team.roleWithArticle.DEVELOPER": {
    message: "desarrollador",
    description:
      'The DEVELOPER role inside a sentence with its article, as in "as a developer"',
  },
  "team.roleWithArticle.ADMIN": {
    message: "administrador",
    description:
      'The ADMIN role inside a sentence with its article, as in "as a developer"',
  },
  "team.roleWithArticle.BILLING": {
    message: "facturación",
    description:
      'The BILLING role inside a sentence with its article, as in "as a developer"',
  },
  "team.resendInvite": {
    message: "Reenviar invitación",
    description:
      "Pending invite row menu item: resend the invite (fresh email, refreshed expiry)",
  },
  "team.resendInviteSuccess": {
    message: "Invitación reenviada a {email}",
    description: "Toast after a successful invite resend",
  },
  "team.resendInviteError": {
    message: "No se pudo reenviar esa invitación",
    description: "Toast after a failed invite resend",
  },
  "team.seatUsage": {
    message: "{used} de {limit} puestos",
    description:
      "Seat usage in the Team card title on a limited plan — accepted members plus pending invites over the plan cap",
  },
  "team.seatCount_one": {
    message: "{count} puesto en uso",
    description:
      "Seat count in the Team card title on an unlimited plan (no cap to show, singular)",
  },
  "team.seatCount_many": {
    message: "{count} de puestos en uso",
    description:
      "Seat count in the Team card title on an unlimited plan (no cap to show, plural)",
  },
  "team.seatCount_other": {
    message: "{count} puestos en uso",
    description:
      "Seat count in the Team card title on an unlimited plan (no cap to show, plural)",
  },
  "team.mfaEnabled": {
    message: "2FA",
    description:
      "Badge on a member row whose account has a second factor enrolled",
  },
  "team.leaveTitle": {
    message: "¿Salir del espacio de trabajo?",
    description:
      "Title of Render's dialog leaving the workspace from your own row",
  },
  "team.leaveAction": {
    message: "Salir del espacio de trabajo",
    description:
      "Your own row's menu item and the Leave dialog's confirm button (Render's words)",
  },
  "team.leaveError": {
    message:
      "Lo sentimos. No pudimos sacarte de este espacio de trabajo. ¿Quieres intentarlo de nuevo?",
    description:
      "Leave dialog: leaving failed without a server reason (Render's words)",
  },
  "team.you": {
    message: "Tú",
    description: "Badge marking the caller's own row in the members table",
  },
  "team.mfaEnabledTooltip": {
    message: "Autenticación de dos factores activada",
    description: "Tooltip for the member-row 2FA badge",
  },
  "team.identityUnresolved": {
    message: "Sin resolver",
    description:
      "Badge on a member row whose Kratos identity lookup missed (w4/070)",
  },
  "team.identityUnresolvedTooltip": {
    message:
      "No se pudo consultar la cuenta de este miembro. Sigue ocupando un puesto hasta que un administrador lo quite.",
    description: "Tooltip for the unresolved-identity member badge",
  },
  "team.inviteAcceptedAlready": {
    message: "Esa invitación ya se usó",
    description: "Toast when an invite token was already redeemed",
  },
  "team.inviteAcceptExpired": {
    message: "Esa invitación ha caducado: pide una nueva",
    description: "Toast when an invite token is past its expiry",
  },
  "team.inviteAcceptError": {
    message: "No se pudo aceptar esa invitación",
    description: "Toast when redeeming an invite token fails",
  },
  "team.errorTitle": {
    message: "No se pudo cargar el equipo",
    description: "Team panel generic error title",
  },
  "team.errorBody": {
    message:
      "Algo salió mal al cargar los miembros de este espacio de trabajo. Inténtalo de nuevo.",
    description: "Team panel generic error body",
  },
  "team.role.VIEWER": {
    message: "Lector",
    description: "Role label — read-only",
  },
  "team.role.CONTRIBUTOR": {
    message: "Colaborador",
    description: "Role label — works on resources, no sensitive fields",
  },
  "team.role.DEVELOPER": {
    message: "Desarrollador",
    description: "Role label — full resource access",
  },
  "team.role.ADMIN": {
    message: "Administrador",
    description: "Role label — full access incl. settings, members, billing",
  },
  "team.role.BILLING": {
    message: "Facturación",
    description: "Role label — billing only",
  },
  "team.twoFactorRequiredNotEnabled": {
    message: "2FA requerida, no activada",
    description:
      "Badge on a member row while the workspace requires 2FA and the member has none (w22/m402)",
  },
  "team.twoFactorRequiredNotEnabledTooltip": {
    message:
      "Este espacio de trabajo requiere autenticación de dos factores. Este miembro no puede acceder hasta que active 2FA.",
    description: "Tooltip for the required-but-not-enabled member badge",
  },
  "team.fieldEmailRequired": {
    message: "Introduce una dirección de correo electrónico",
    description:
      "Invite dialog: Send pressed with no address entered (Render's words)",
  },
  "team.inviteSent": {
    message: "¡Tus invitaciones están en camino!",
    description: "Toast after every invite went out (Render's words)",
  },
  "team.inviteErrorTitle": {
    message: "Se produjo un error.",
    description:
      "Title of the inline error in the invite dialog and in the Cancel invite, Leave and Remove dialogs (Render's words)",
  },
  "team.invitePartial": {
    message: "No se pudieron enviar invitaciones a: {emails}",
    description:
      "Invite dialog: some invites went out, these addresses' did not; {emails} is a comma-separated list (Render's words)",
  },
  "team.inviteFailed": {
    message:
      "Lo sentimos. No pudimos enviar estas invitaciones. ¿Quieres intentarlo de nuevo?",
    description:
      "Invite dialog: nothing went out and the server gave no usable reason (Render's words)",
  },
  "team.inviteAlreadyMembers": {
    message: "Estos usuarios ya forman parte del espacio de trabajo.",
    description:
      "Invite dialog: nothing went out because the addresses already belong to the workspace (Render's words)",
  },
  "team.hobbyWall": {
    message:
      "Colabora con miembros del equipo ilimitados mejorando al plan {plan}.",
    description:
      "Footer of a Hobby workspace's Team card, beside the Pro badge and Upgrade, where Render hides Invite; {plan} is the Pro plan's name (Render's words, w10/081)",
  },
  "team.inviteSeatLimit": {
    message:
      "Se superó el límite de puestos del espacio de trabajo. Mejora tu plan u omite una dirección de correo electrónico.",
    description:
      "Invite dialog: the entered addresses outnumber the plan's seats left, or the server refused the invite at the seat cap (Render's words)",
  },
  "team.invitePaymentInfo": {
    message:
      "Agrega la información de pago de este equipo antes de invitar a miembros.",
    description:
      "Invite dialog: bex-api refused the invite because the workspace needs payment info, a paid plan with no payment method (PAYMENT_REQUIRED) or billing enforcement (BILLING_ENFORCED) (Render's words, w10/071)",
  },
  "team.youSuffix": {
    message: "(tú)",
    description:
      "Muted marker after the caller's own email in the Team table (Render's words)",
  },
  "team.rowActions": {
    message: "Acciones para {identity}",
    description:
      "Accessible name of a Team row's menu button, naming the member or invite",
  },
  "team.pendingInvite": {
    message: "Invitación pendiente",
    description:
      "Badge on a pending invite's row in the Team table (Render's words)",
  },
  "team.inviteExpires": {
    message: "Caduca {when}",
    description:
      "Pending invite badge tooltip; {when} is a relative time such as 'in 7 days' (Render's words)",
  },
  "team.inviteExpired": {
    message: "Caducó {when}",
    description:
      "Pending invite badge tooltip once the invite lapsed; {when} is a relative time such as '2 days ago' (Render's words)",
  },
  "team.resetSearch": {
    message: "Restablecer búsqueda",
    description:
      "Link clearing a Team or org Members search that matched nothing (Render's words)",
  },
  "team.inviteSearched": {
    message: "Invitar a {email}",
    description:
      "Link opening the invite dialog with the searched address when a Team search for a valid email matches nothing (Render's words)",
  },
  "team.removeAction": {
    message: "Quitar miembro del equipo",
    description:
      "Another member's row menu item and the Remove dialog's confirm button (Render's words)",
  },
  "team.cancelInviteAction": {
    message: "Cancelar invitación",
    description:
      "Pending invite row menu item and the Cancel invite dialog's confirm button (Render's words)",
  },
  "team.cancelInviteTitle": {
    message: "¿Cancelar invitación?",
    description: "Title of Render's dialog cancelling a pending invite",
  },
  "team.cancelInviteBody": {
    message:
      "Si cancelas la invitación, <b>{email}</b> ya no podrá unirse a tu espacio de trabajo.",
    description:
      "Body of the Cancel invite dialog; <b> marks the invited email (Render's words)",
  },
  "team.cancelInviteSuccess": {
    message: "Se canceló la invitación de {email} para unirse a {workspace}.",
    description: "Toast after a pending invite is cancelled (Render's words)",
  },
  "team.cancelInviteError": {
    message:
      "Lo sentimos. No pudimos cancelar esta invitación. ¿Quieres intentarlo de nuevo?",
    description:
      "Cancel invite dialog: cancelling failed without a server reason (Render's words)",
  },
  "team.leaveBody": {
    message: "Perderás el acceso a los recursos de este espacio de trabajo.",
    description: "Body of the Leave workspace dialog (Render's words)",
  },
  "team.leaveSuccess": {
    message: "Saliste de {workspace}.",
    description: "Toast after you leave a workspace (Render's words)",
  },
  "team.removeBody": {
    message:
      "Este miembro perderá el acceso a los recursos de este espacio de trabajo.",
    description: "Body of the Remove team member dialog (Render's words)",
  },
  "team.removeKeysBody": {
    message:
      "Asegúrate de actualizar los servicios o flujos de trabajo que dependan de las credenciales de Git o las claves de API de <b>{identity}</b>.",
    description:
      "Remove dialog: removal also ends the member's API keys here (w2/m163), so whatever uses them must be updated; <b> marks the member (Render's words)",
  },
  "team.lastAdminLeaveBody": {
    message:
      "Para salir del espacio de trabajo, primero asigna el rol de <b>administrador</b> a otro miembro.",
    description:
      "Body of the last-admin dialog when the only Admin chooses Leave workspace; <b> marks the role name (Render's words)",
  },
  "team.fieldRoleHelp": {
    message: "Más información sobre los <a>roles de miembro</a>.",
    description:
      "Help under the invite dialog's role picker; <a> links to the members docs (Render's words)",
  },
  "team.roleDescription.VIEWER": {
    message:
      "Tiene acceso de solo lectura a los recursos del espacio de trabajo",
    description:
      "The Viewer role's description under it in the role pickers (Render's words)",
  },
  "team.roleDescription.CONTRIBUTOR": {
    message: "Tiene acceso de gestión limitado a los recursos existentes",
    description:
      "The Contributor role's description under it in the role pickers (Render's words)",
  },
  "team.roleDescription.DEVELOPER": {
    message:
      "Tiene acceso completo a los recursos del espacio de trabajo (excepto en entornos protegidos)",
    description:
      "The Developer role's description under it in the role pickers (Render's words)",
  },
  "team.roleDescription.ADMIN": {
    message:
      "Tiene acceso completo a todos los recursos, la configuración y la facturación del espacio de trabajo",
    description:
      "The Admin role's description under it in the role pickers (Render's words)",
  },
  "team.roleDescription.BILLING": {
    message:
      "Gestiona la facturación y los datos de pago del espacio de trabajo",
    description:
      "The Billing role's description under it in the role pickers (Render's words)",
  },
};

export default esTeam;

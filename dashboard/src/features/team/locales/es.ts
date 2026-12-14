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
    description: "Accessible label for the accepted-member search field",
  },
  "team.searchPlaceholder": {
    message: "Buscar miembros",
    description: "Placeholder for the accepted-member search field",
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
    message: "Ningún miembro coincide",
    description: "Accepted-member search no-results title",
  },
  "team.noMatchesBody": {
    message: "Prueba con otro correo electrónico o identidad.",
    description: "Accepted-member search no-results description",
  },
  "team.colMember": {
    message: "Miembro",
    description: "Team table column header — the member identity",
  },
  "team.colRole": {
    message: "Rol",
    description: "Team table column header — the member's role",
  },
  "team.colEmail": {
    message: "Correo electrónico",
    description: "Pending invites table column header",
  },
  "team.pendingTitle": {
    message: "Invitaciones pendientes",
    description: "Heading above the pending-invites table",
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
  "team.remove": {
    message: "Quitar",
    description: "Remove-member button / confirm label",
  },
  "team.roleFor": {
    message: "Rol de {identity}",
    description:
      "Accessible name of a member row's role picker, naming the member (w4/150)",
  },
  "team.removeMember": {
    message: "Quitar a {identity}",
    description:
      "Accessible name of a member row's remove control, naming the member (w4/150)",
  },
  "team.removeTitle": {
    message: "¿Quitar miembro?",
    description: "Remove-member confirmation dialog title",
  },
  "team.removeConfirm": {
    message:
      "{identity} perderá el acceso a este espacio de trabajo de inmediato.",
    description: "Remove-member confirmation dialog body",
  },
  "team.removeRevokesKeys": {
    message:
      "Esto también revoca las claves de API que {identity} creó aquí, lo que puede interrumpir las automatizaciones que se autentican con ellas.",
    description:
      "Remove-member dialog warning (w2/m163): removal disposes of the member's machine credentials, so an admin must see the cost before confirming rather than discovering it as an outage",
  },
  "team.removeCancel": {
    message: "Cancelar",
    description: "Remove-member confirmation cancel button",
  },
  "team.removeSuccess": {
    message: "Miembro quitado",
    description: "Toast after a successful remove",
  },
  "team.removeError": {
    message: "No se pudo quitar a ese miembro",
    description: "Toast after a failed remove",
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
  "team.revokeInvite": {
    message: "Revocar",
    description: "Revoke pending-invite button",
  },
  "team.resendInvite": {
    message: "Reenviar",
    description: "Resend pending-invite button (fresh email, refreshed expiry)",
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
    message: "Salir del espacio de trabajo",
    description: "Title of the leave-workspace card in workspace settings",
  },
  "team.leaveDescription": {
    message:
      "Renuncia a tu pertenencia a {workspace}. Perderás el acceso a sus servicios y datos, y las claves de API que creaste aquí dejarán de funcionar. Un administrador puede volver a invitarte.",
    description: "Description of the leave-workspace card",
  },
  "team.leaveAction": {
    message: "Salir del espacio de trabajo",
    description: "Label of the leave-workspace button",
  },
  "team.leaveConfirmTitle": {
    message: "¿Salir de este espacio de trabajo?",
    description: "Title of the leave-workspace confirmation dialog",
  },
  "team.leaveConfirm": {
    message:
      "Perderás el acceso a {workspace} y se revocarán las claves de API que creaste en él. Solo podrás volver a unirte si un administrador te invita.",
    description: "Body of the leave-workspace confirmation dialog",
  },
  "team.leaveCancel": {
    message: "Cancelar",
    description: "Cancel label in the leave-workspace confirmation dialog",
  },
  "team.leaveErrorTitle": {
    message: "No se pudo salir del espacio de trabajo",
    description: "Title of the inline error when leaving is refused",
  },
  "team.leaveError": {
    message: "No se pudo salir del espacio de trabajo. Inténtalo de nuevo.",
    description: "Fallback message when leaving fails without a server reason",
  },
  "team.leaveLastAdminReason": {
    message:
      "Eres el último administrador. Nombra primero administrador a otra persona, para que el espacio de trabajo siga teniendo uno.",
    description: "Reason the Leave action is disabled for the last admin",
  },
  "team.you": {
    message: "Tú",
    description: "Badge marking the caller's own row in the members table",
  },
  "team.removeSelfReason": {
    message:
      "No puedes quitarte a ti mismo. Sal del espacio de trabajo en su lugar.",
    description:
      "Reason the Remove control is disabled on the caller's own row",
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
  "team.revokeInviteSuccess": {
    message: "Invitación revocada",
    description: "Toast after a successful invite revoke",
  },
  "team.revokeInviteError": {
    message: "No se pudo revocar esa invitación",
    description: "Toast after a failed invite revoke",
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
      "Title of the invite dialog's inline error alert (Render's words)",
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
  "team.inviteSeatLimit": {
    message:
      "Se superó el límite de puestos del espacio de trabajo. Mejora tu plan u omite una dirección de correo electrónico.",
    description:
      "Invite dialog: the entered addresses outnumber the plan's seats left, or the server refused the invite at the seat cap (Render's words)",
  },
};

export default esTeam;

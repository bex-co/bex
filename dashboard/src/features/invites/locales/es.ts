import type { TranslationEntry } from "@/i18n";

const esInvites: Record<string, TranslationEntry> = {
  "invites.title": {
    message: "Invitación al espacio de trabajo",
    description: "Invitation review: title",
  },
  "invites.authenticate": {
    message:
      "Crea una cuenta o inicia sesión para revisar tu invitación al espacio de trabajo.",
    description: "Invitation review: authenticate",
  },
  "invites.signUp": {
    message: "Registrarse",
    description: "Invitation review: signUp",
  },
  "invites.signIn": {
    message: "Iniciar sesión",
    description: "Invitation review: signIn",
  },
  "invites.join": {
    message: "Unirse al espacio de trabajo",
    description: "Invitation review: join",
  },
  "invites.notNow": {
    message: "Ahora no",
    description: "Invitation review: notNow",
  },
  "invites.continue": {
    message: "Continuar a bex",
    description: "Invitation review: continue",
  },
  "invites.unavailableTitle": {
    message: "Invitación no disponible",
    description: "Invitation review: unavailableTitle",
  },
  "invites.invalid": {
    message:
      "Este enlace de invitación no es válido o fue revocado. Pide al administrador del espacio de trabajo una nueva invitación.",
    description: "Invitation review: invalid",
  },
  "invites.expired": {
    message:
      "Esta invitación ha caducado. Pide al administrador del espacio de trabajo que la reenvíe.",
    description: "Invitation review: expired",
  },
  "invites.used": {
    message:
      "Esta invitación ya se usó. Inicia sesión con la cuenta que se unió o pide una nueva invitación.",
    description: "Invitation review: used",
  },
  "invites.planLimit": {
    message:
      "Este espacio de trabajo no puede aceptar otro miembro con su plan actual. Pide al administrador del espacio de trabajo que revise su plan y sus plazas, y vuelve a intentarlo.",
    description: "Invitation review: planLimit",
  },
  "invites.retryError": {
    message:
      "No pudimos completar esa solicitud. Tu invitación está guardada en esta pestaña. Inténtalo de nuevo.",
    description: "Invitation review: retryError",
  },
  "invites.accessPending": {
    message:
      "Tu membresía está confirmada, pero el acceso al espacio de trabajo aún no está listo. Intenta abrir el espacio de trabajo de nuevo.",
    description: "Invitation review: accessPending",
  },
  "invites.storageUnavailable": {
    message:
      "No pudimos guardar tu invitación en este navegador. Permite el almacenamiento del sitio y vuelve a abrir el enlace de invitación.",
    description: "Invitation review: storageUnavailable",
  },
  "invites.retry": {
    message: "Reintentar",
    description: "Invitation review: retry",
  },
  "invites.orgTitle": {
    message: "Invitación a la organización",
    description: "Invitation review: orgTitle",
  },
  "invites.orgAuthenticate": {
    message:
      "Crea una cuenta o inicia sesión para revisar tu invitación a la organización.",
    description: "Invitation review: orgAuthenticate",
  },
  "invites.orgJoin": {
    message: "Unirse a la organización",
    description: "Invitation review: orgJoin",
  },
  "invites.orgInvalid": {
    message:
      "Este enlace de invitación no es válido o fue revocado. Pide una nueva invitación a un Propietario de la organización.",
    description: "Invitation review: orgInvalid",
  },
  "invites.orgExpired": {
    message:
      "Esta invitación ha caducado. Pide a un Propietario de la organización que te invite de nuevo.",
    description: "Invitation review: orgExpired",
  },
  "invites.orgAccessPending": {
    message:
      "Tu membresía está confirmada, pero el acceso a la organización aún no está listo. Intenta abrir la organización de nuevo.",
    description: "Invitation review: orgAccessPending",
  },
  "invites.invitedYouTo": {
    message: "<b>{inviter}</b> te invitó a <b>{workspace}</b>",
    description:
      "Render's invite dialog title (w10/m1104): <b> marks the inviter and the workspace",
  },
  "invites.invitedYou": {
    message: "Te han invitado a unirte a <b>{workspace}</b>",
    description: "Render's invite dialog title when the inviter is unknown",
  },
  "invites.orgInvitedYou": {
    message: "Te han invitado a unirte a <b>{organization}</b>",
    description: "Render's organization invite dialog title",
  },
  "invites.joinWith": {
    message:
      "Únete a <b>{workspace}</b> para crear y desplegar apps con <b>{inviter}</b> y otros miembros del equipo.",
    description: "Render's invite dialog sentence under the title",
  },
  "invites.joinWithTeam": {
    message:
      "Únete a <b>{workspace}</b> para crear y desplegar apps con otros miembros del equipo.",
    description: "Render's invite dialog sentence when the inviter is unknown",
  },
  "invites.orgJoinWith": {
    message:
      "Únete a <b>{organization}</b> para crear y desplegar apps con los demás miembros de tu organización.",
    description: "Render's organization invite dialog sentence under the title",
  },
  "invites.differentAccount": {
    message: "¿Necesitas unirte con otra cuenta?",
    description: "Render's invite dialog: the question beside Switch accounts",
  },
  "invites.switchAccounts": {
    message: "Cambiar de cuenta",
    description:
      "Render's invite dialog: sign out and sign in as another account",
  },
  "invites.emailMismatch": {
    message:
      "Esta invitación se envió a otra dirección de correo electrónico. Cambia de cuenta para aceptarla.",
    description:
      "Render's invite dialog: Join refused because the invite was sent to another email",
  },
  "invites.joinFailed": {
    message:
      "Lo sentimos. No pudimos añadirte a este equipo. ¿Lo intentas de nuevo?",
    description: "Render's invite dialog: Join failed for a workspace invite",
  },
  "invites.orgJoinFailed": {
    message:
      "Lo sentimos. No pudimos añadirte a esta organización. ¿Lo intentas de nuevo?",
    description:
      "Render's invite dialog: Join failed for an organization invite",
  },
  "invites.dismiss": {
    message: "Descartar invitación",
    description: "Render's invite dialog: hide this invite in this browser",
  },
  "invites.joinedTitle": {
    message: "¡Ya formas parte oficialmente de <b>{name}</b>!",
    description:
      "Render's joined dialog after Join; <b> marks the workspace or organization",
  },
  "invites.goToWorkspace": {
    message: "Ir al workspace",
    description: "Render's joined dialog: open the workspace just joined",
  },
  "invites.goToOrganization": {
    message: "Ir a la organización",
    description: "Render's joined dialog: open the organization just joined",
  },
  "invites.noLongerValid": {
    message: "Esta invitación ya no es válida",
    description: "Render's expired invite dialog: title",
  },
  "invites.noLongerValidBody": {
    message:
      "Si todavía esperas una invitación, pide una nueva a tu administrador.",
    description: "Render's expired invite dialog: sentence",
  },
};

export default esInvites;

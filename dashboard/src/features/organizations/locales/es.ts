import type { TranslationEntry } from "@/i18n";

const esOrganizations: Record<string, TranslationEntry> = {
  "organizations.switcherOrganization": {
    message: "Organización",
    description:
      "Workspace switcher: the sublabel under an organization's name, which opens the org's Workspaces page",
  },
  "organizations.navLabel": {
    message: "Páginas de la organización",
    description:
      "Accessible name of the org page navigation (Workspaces, Members, Settings)",
  },
  "organizations.navWorkspaces": {
    message: "Espacios de trabajo",
    description: "Org page navigation: the Workspaces page",
  },
  "organizations.navMembers": {
    message: "Miembros",
    description: "Org page navigation: the Members page",
  },
  "organizations.navSettings": {
    message: "Configuración",
    description: "Org page navigation: the Settings page",
  },
  "organizations.untitled": {
    message: "Organización",
    description: "Org page title when the organization could not be read",
  },
  "organizations.workspacesTitle": {
    message: "Espacios de trabajo de la organización",
    description: "Document title of the org's Workspaces page",
  },
  "organizations.membersTitle": {
    message: "Miembros de la organización",
    description: "Document title of the org's Members page",
  },
  "organizations.settingsTitle": {
    message: "Configuración de la organización",
    description: "Document title of the org's Settings page",
  },
  "organizations.workspacesDescription": {
    message:
      "Una organización admite espacios de trabajo ilimitados, cada uno con el plan de la organización y sin costo adicional.",
    description:
      "Org Workspaces page header description (Render's organizations doc)",
  },
  "organizations.membersDescription": {
    message:
      "Los propietarios administran la organización, los miembros se unen a sus espacios de trabajo y los invitados acceden a un solo espacio de trabajo.",
    description: "Org Members page header description",
  },
  "organizations.settingsDescription": {
    message: "El nombre de la organización y su registro de auditoría.",
    description: "Org Settings page header description",
  },
  "organizations.roleOwner": {
    message: "Propietario",
    description: "Org role: Owner (Render's Org Owner)",
  },
  "organizations.roleMember": {
    message: "Miembro",
    description: "Org role: Member (a standard org member)",
  },
  "organizations.roleGuest": {
    message: "Invitado",
    description: "Org role: Guest (reaches a single workspace)",
  },
  "organizations.notFoundTitle": {
    message: "No se encontró la organización",
    description: "Org pages: ORGANIZATION_NOT_FOUND state title",
  },
  "organizations.notFoundBody": {
    message: "No existe o no eres uno de sus miembros.",
    description: "Org pages: ORGANIZATION_NOT_FOUND state body",
  },
  "organizations.errorTitle": {
    message: "No se pudo cargar la organización",
    description: "Org pages: read failure state title",
  },
  "organizations.errorBody": {
    message: "Vuelve a intentarlo en un momento.",
    description: "Org pages: read failure state body",
  },

  "organizations.workspacesCardTitle": {
    message: "Espacios de trabajo",
    description: "Org Workspaces page: the workspace list card title",
  },
  "organizations.workspacesCardDescription": {
    message:
      "Cualquier miembro puede unirse a un espacio de trabajo público. Uno solo por invitación requiere la invitación de uno de sus administradores.",
    description: "Org Workspaces page: the workspace list card description",
  },
  "organizations.colWorkspace": {
    message: "Espacio de trabajo",
    description: "Org workspace table column: the workspace name",
  },
  "organizations.colPrivacy": {
    message: "Privacidad",
    description: "Org workspace table column: Public or Invite-only",
  },
  "organizations.primary": {
    message: "Principal",
    description:
      "Badge on the org's primary workspace (the one that holds the org's plan and billing)",
  },
  "organizations.workspacesEmptyTitle": {
    message: "No hay espacios de trabajo que mostrar",
    description: "Org Workspaces page: empty list title",
  },
  "organizations.workspacesEmptyBody": {
    message:
      "Aquí aparecen los espacios de trabajo que puedes ver en esta organización.",
    description: "Org Workspaces page: empty list body",
  },
  "organizations.open": {
    message: "Abrir",
    description:
      "Org workspace row action: switch to a workspace the caller belongs to",
  },
  "organizations.join": {
    message: "Unirse",
    description:
      "Org workspace row action: a Member or Owner adds themselves to a Public workspace (Developer role)",
  },
  "organizations.joinAsAdmin": {
    message: "Unirse como administrador",
    description:
      "Org workspace row action: an Owner adds themselves to any org workspace as admin",
  },
  "organizations.joined": {
    message: "Te uniste a {workspace}.",
    description: "Toast after joining a Public workspace",
  },
  "organizations.joinedAsAdmin": {
    message: "Ahora eres administrador de {workspace}.",
    description: "Toast after an Owner joins a workspace as admin",
  },
  "organizations.joinFailed": {
    message: "No se pudo unir a {workspace}.",
    description: "Toast when joining a workspace failed for no stated reason",
  },
  "organizations.newWorkspace": {
    message: "Nuevo espacio de trabajo",
    description:
      "Org Workspaces page: the Owner's link to /organization/<id>/new/workspace (Render: + New Workspace)",
  },
  "organizations.createDescription": {
    message:
      "Serás su primer administrador y podrás empezar a crear servicios de inmediato.",
    description: "Create org workspace page description",
  },
  "organizations.fieldName": {
    message: "Nombre",
    description: "Create workspace / rename organization: the name field label",
  },
  "organizations.fieldOrganization": {
    message: "Organización",
    description:
      "Create org workspace page: the read-only organization field label",
  },
  "organizations.fieldPrivacy": {
    message: "Privacidad",
    description: "Create org workspace page: the privacy choice's legend",
  },
  "organizations.planIncluded": {
    message: "Incluido en el plan de tu organización",
    description:
      "Create org workspace page: the new workspace takes the org's plan, no price and no payment step",
  },
  "organizations.planIncludedDetail": {
    message: "Plan {plan}, sin costo adicional",
    description:
      "Create org workspace page: the org's plan name under 'Included in your organization's plan'",
  },
  "organizations.createSubmit": {
    message: "Crear espacio de trabajo",
    description: "Create org workspace page: submit button (Render's label)",
  },
  "organizations.createOwnerOnlyTitle": {
    message: "Solo los propietarios pueden crear espacios de trabajo",
    description:
      "Create org workspace page: heading shown to Members and Guests",
  },
  "organizations.createOwnerOnlyBody": {
    message:
      "Pide a un propietario de la organización que cree un espacio de trabajo en esta organización.",
    description:
      "Create org workspace page: explanation shown to Members and Guests",
  },
  "organizations.backToWorkspaces": {
    message: "Volver a Espacios de trabajo",
    description:
      "Create org workspace page: link back to the org Workspaces list",
  },
  "organizations.cancel": {
    message: "Cancelar",
    description: "Org dialogs: cancel button",
  },
  "organizations.workspaceCreated": {
    message: "Se creó {workspace}.",
    description: "Toast after creating an org workspace",
  },
  "organizations.createFailed": {
    message: "No se pudo crear el espacio de trabajo.",
    description: "Create org workspace: failure with no stated reason",
  },

  "organizations.membersCardTitle": {
    message: "Miembros",
    description: "Org Members page: the member list card title",
  },
  "organizations.membersCardDescription": {
    message:
      "Todas las personas de la organización y su rol en ella. Los roles de cada espacio de trabajo se definen en ese espacio.",
    description: "Org Members page: the member list card description",
  },
  "organizations.colMember": {
    message: "Miembro",
    description: "Org member table column: the person",
  },
  "organizations.colRole": {
    message: "Rol",
    description: "Org member table column: the org role",
  },
  "organizations.guestWorkspace": {
    message: "Espacio de trabajo: {workspace}",
    description: "Org member table: the one workspace a Guest belongs to",
  },
  "organizations.guestNoWorkspace": {
    message: "Aún sin espacio de trabajo",
    description: "Org member table: a Guest who belongs to no workspace",
  },
  "organizations.removeTitle": {
    message: "¿Quitar a este miembro?",
    description: "Org member remove confirmation title",
  },
  "organizations.removed": {
    message: "Se quitó a {identity} de esta organización.",
    description: "Toast after removing an org member",
  },
  "organizations.removeFailed": {
    message:
      "No pudimos quitar a {identity} de esta organización. ¿Quieres intentarlo de nuevo?",
    description: "Org member removal failure with no stated reason",
  },
  "organizations.roleChanged": {
    message: "Ahora {identity} es {role}.",
    description: "Toast after changing an org member's role",
  },
  "organizations.roleChangeFailed": {
    message: "No se pudo cambiar el rol.",
    description: "Org role change failure with no stated reason",
  },
  "organizations.membersForbiddenTitle": {
    message: "Los invitados no ven a los miembros",
    description:
      "Org Members page: a Guest's state (the API answers FORBIDDEN)",
  },
  "organizations.membersForbiddenBody": {
    message:
      "Solo los propietarios y los miembros de la organización pueden ver quién pertenece a ella.",
    description: "Org Members page: a Guest's state body",
  },
  "organizations.membersErrorTitle": {
    message: "No se pudieron cargar los miembros",
    description: "Org Members page: read failure title",
  },
  "organizations.invite": {
    message: "Invitar",
    description: "Org Members page: the Owner's invite button",
  },
  "organizations.inviteTitle": {
    message: "Invitar a miembros del equipo a {organization}",
    description:
      "Org invite dialog title, naming the organization (Render's words)",
  },
  "organizations.inviteDescription": {
    message: "Las invitaciones pendientes caducan en 7 días.",
    description:
      "Invite dialog description: how long a pending invite lasts (Render's words)",
  },
  "organizations.fieldEmail": {
    message: "Dirección de correo electrónico",
    description: "Org invite dialog: email field label",
  },
  "organizations.fieldEmailInvalid": {
    message: "Introduce una dirección de correo electrónico válida",
    description:
      "Invite dialog: an entered address is malformed (Render's words)",
  },
  "organizations.fieldRole": {
    message: "Rol",
    description: "Org invite dialog: role field label",
  },
  "organizations.inviteSubmit": {
    message: "Enviar invitación",
    description: "Org invite dialog: submit button",
  },
  "organizations.inviteFailed": {
    message:
      "Lo sentimos. No pudimos enviar estas invitaciones. ¿Quieres intentarlo de nuevo?",
    description:
      "Invite dialog: nothing went out and the server gave no usable reason (Render's words)",
  },
  "organizations.pendingTitle": {
    message: "Invitaciones pendientes",
    description: "Org Members page: the Pending invites tab (Render's words)",
  },
  "organizations.colEmail": {
    message: "Correo",
    description: "Org pending invite table column: the invitee's email",
  },

  "organizations.nameTitle": {
    message: "Nombre de la organización",
    description: "Org Settings page: the name card title",
  },
  "organizations.nameDescription": {
    message:
      "Aparece en el menú de espacios de trabajo para todas las personas de la organización.",
    description: "Org Settings page: the name card description",
  },
  "organizations.nameSave": {
    message: "Guardar",
    description: "Org Settings page: save the new name",
  },
  "organizations.nameSaved": {
    message: "La organización ahora se llama {name}.",
    description: "Toast after renaming the org",
  },
  "organizations.renameFailed": {
    message: "No se pudo cambiar el nombre de la organización.",
    description: "Org rename failure with no stated reason",
  },
  "organizations.nameOwnerOnly": {
    message:
      "Solo los propietarios pueden cambiar el nombre de la organización.",
    description:
      "Org Settings page: why the name is read-only for a Member or Guest",
  },
  "organizations.auditTitle": {
    message: "Registros de auditoría",
    description:
      "Org Settings page: the audit log section title (Render's label)",
  },
  "organizations.auditDescription": {
    message:
      "Exporta como CSV los eventos propios de la organización, como miembros, espacios de trabajo y configuración. No están en el registro de ningún espacio de trabajo, y cada exportación abarca como máximo {days} días.",
    description: "Org Settings page: the audit log section description",
  },

  "organizations.errorNotFound": {
    message: "Esta organización no existe o no eres uno de sus miembros.",
    description: "ORGANIZATION_NOT_FOUND refusal",
  },
  "organizations.errorForbidden": {
    message: "No tienes permiso para hacer eso en esta organización.",
    description: "FORBIDDEN refusal of an org action",
  },
  "organizations.errorLastOwner": {
    message:
      "Una organización necesita al menos un propietario. Primero haz propietario a otra persona.",
    description: "ORGANIZATION_LAST_OWNER refusal",
  },
  "organizations.errorMemberLastAdmin": {
    message:
      "Es el último administrador de {workspace}. Primero haz administrador a otra persona.",
    description: "ORGANIZATION_MEMBER_LAST_ADMIN refusal, naming the workspace",
  },
  "organizations.errorAlreadyMember": {
    message: "Esa persona ya está en la organización.",
    description: "ORGANIZATION_ALREADY_MEMBER refusal of an org invite",
  },
  "organizations.errorGuestSingleWorkspace": {
    message:
      "Un invitado pertenece a un solo espacio de trabajo de la organización. Hazlo miembro para darle acceso a más.",
    description: "ORGANIZATION_GUEST_SINGLE_WORKSPACE refusal",
  },
  "organizations.errorOwnRole": {
    message:
      "No puedes cambiar tu propio rol en la organización. Pídele a otro propietario que lo cambie.",
    description: "CANNOT_CHANGE_OWN_ROLE refusal",
  },
  "organizations.errorRemoveSelf": {
    message: "No puedes quitarte a ti mismo de la organización.",
    description: "CANNOT_REMOVE_SELF refusal",
  },
  "organizations.errorInvalidPrivacy": {
    message: "Elige Público o Solo por invitación.",
    description: "INVALID_PRIVACY refusal",
  },
  "organizations.securityTitle": {
    message: "Seguridad",
    description:
      "Org Settings page: title of the login requirements card (Render's section name, where it puts Require Login Method; w7/m466)",
  },
  "organizations.securityDescription": {
    message:
      "Configura medidas de seguridad adicionales para todos los miembros de esta organización.",
    description: "Org Settings page: what the Security card's settings do",
  },
  "organizations.securityOwnerOnly": {
    message: "Solo los propietarios pueden cambiar esta configuración.",
    description:
      "Org Settings page: why the Security settings are read-only for a Member or Guest",
  },
  "organizations.securityEdit": {
    message: "Editar",
    description:
      "Org Settings → Security: the ghost button with a pencil that starts editing a setting (Render's)",
  },
  "organizations.securitySave": {
    message: "Guardar",
    description:
      "Org Settings → Security: the button that saves a setting being edited (Render's)",
  },
  "organizations.loginMethodTitle": {
    message: "Exigir método de inicio de sesión",
    description:
      "Org Settings → Security: heading of the login-method setting (Render's)",
  },
  "organizations.loginMethodDescription": {
    message:
      "Exige que los miembros inicien sesión con uno de los métodos seleccionados.",
    description:
      "Org Settings → Security: what the login-method setting does (Render's)",
  },
  "organizations.loginMethodsLabel": {
    message: "Métodos de inicio de sesión",
    description:
      "Org Settings → Security: the hidden label of the login-method checkboxes (Render's)",
  },
  "organizations.loginMethodOptionPassword": {
    message: "Correo electrónico y contraseña",
    description:
      "Org Settings → Security: the checkbox that allows email and password sign-ins (Render's)",
  },
  "organizations.loginMethodOptionGoogle": {
    message: "Iniciar sesión con Google",
    description:
      "Org Settings → Security: the checkbox that allows Google sign-ins (Render's)",
  },
  "organizations.loginMethodLabelNone": {
    message: "cualquier método de inicio de sesión activado",
    description:
      "Org Settings → Security: the name of an empty login-method selection, used inside other sentences (Render's)",
  },
  "organizations.loginMethodLabelPassword": {
    message: "correo electrónico y contraseña",
    description:
      "Org Settings → Security: the name of the email-and-password selection, used inside sentences such as 'Require {label}' and '{label} is now required.' (Render's, lowercase as Render writes it)",
  },
  "organizations.loginMethodLabelGoogle": {
    message: "Google",
    description:
      "Org Settings → Security: the name of the Google-only selection, used inside sentences such as 'Require {label}' (Render's)",
  },
  "organizations.loginMethodLabelPasswordGoogle": {
    message: "contraseña o Google",
    description:
      "Org Settings → Security: the name of the email-and-password-or-Google selection, used inside sentences such as 'Require {label}' (Render's)",
  },
  "organizations.loginMethodRequireTitle": {
    message: "Exigir inicio de sesión con {label}",
    description:
      "Title and confirm button of the dialog before an Owner requires a login method; {label} is the selection's name (Render's)",
  },
  "organizations.loginMethodRequireImpact": {
    message:
      "Si exiges el inicio de sesión con {label}, algunos miembros perderán el acceso a tu organización.",
    description:
      "The require dialog's description when someone would lose access; {label} is the selection's name (Render's)",
  },
  "organizations.loginMethodRequireImpactKeys": {
    message:
      "Sus claves de API también se desactivarán, lo que interrumpirá los servicios que dependen de ellas.",
    description:
      "Second sentence of the require dialog's description when API keys would stop working (Render's)",
  },
  "organizations.loginMethodRequireNoImpact": {
    message:
      "Los miembros de tu organización deberán iniciar sesión con {label}.",
    description:
      "The require dialog's description when nobody would lose access, or while the check loads; {label} is the selection's name (Render's)",
  },
  "organizations.loginMethodImpactSummary": {
    message: "Resumen",
    description:
      "The require dialog: the first tab of who would be affected (Render's)",
  },
  "organizations.loginMethodImpactMembersTab": {
    message: "Miembros ({total})",
    description:
      "The require dialog: the tab listing members who would need to sign in again (Render's; {total} is the number shown in brackets, not a counted noun)",
  },
  "organizations.loginMethodImpactApiKeysTab": {
    message: "Claves de API ({total})",
    description:
      "The require dialog: the tab listing API keys that would stop working (Render's; {total} is the number shown in brackets, not a counted noun)",
  },
  "organizations.loginMethodImpactSshKeysTab": {
    message: "Claves SSH ({total})",
    description:
      "The require dialog: the tab listing SSH keys that would stop working (bex's, beside Render's API keys tab; {total} is the number shown in brackets, not a counted noun)",
  },
  "organizations.loginMethodImpactHeading": {
    message: "Impacto de exigir el inicio de sesión con {label}",
    description:
      "The require dialog's Summary tab: heading over the counts; {label} is the selection's name (Render's)",
  },
  "organizations.loginMethodImpactReauth": {
    message: "Los miembros deberán volver a autenticarse con SSO",
    description:
      "The Summary tab: the row counting members who would need to sign in again (Render's words, SSO included)",
  },
  "organizations.loginMethodImpactApiKeys": {
    message: "Las claves de API <critical>se desactivarán</critical>",
    description:
      "The Summary tab: the row counting API keys that would stop working (Render's)",
  },
  "organizations.loginMethodImpactSshKeys": {
    message: "Las claves SSH <critical>se desactivarán</critical>",
    description:
      "The Summary tab: the row counting SSH keys that would stop working (bex's, beside Render's API keys row)",
  },
  "organizations.loginMethodImpactKeysWarning": {
    message:
      "Las llamadas a la API con estas claves de API fallarán mientras estén desactivadas.",
    description:
      "The require dialog: the warning under the Summary and API keys tabs (Render's)",
  },
  "organizations.loginMethodImpactMembersIntro": {
    message:
      "Estos miembros deberán volver a autenticarse con SSO para acceder a tu organización y a sus recursos.",
    description:
      "The Members tab: the sentence over the table (Render's words, as Render writes them)",
  },
  "organizations.loginMethodImpactApiKeysIntro": {
    message:
      "Estas claves de API estarán <critical>desactivadas</critical> hasta que su propietario vuelva a autenticarse con SSO.",
    description: "The API keys tab: the sentence over the table (Render's)",
  },
  "organizations.loginMethodImpactSshKeysIntro": {
    message:
      "Estas claves SSH estarán <critical>desactivadas</critical> hasta que su propietario inicie sesión con un método exigido y vuelva a añadirlas.",
    description: "The SSH keys tab: the sentence over the table (bex's)",
  },
  "organizations.loginMethodImpactColEmail": {
    message: "Correo",
    description: "The Members tab: the table's column (Render's)",
  },
  "organizations.loginMethodImpactColApiKeyOwner": {
    message: "Propietario de la clave de API",
    description:
      "The API keys tab: the column naming who created each key (Render's)",
  },
  "organizations.loginMethodImpactColSshKeyOwner": {
    message: "Propietario de la clave SSH",
    description: "The SSH keys tab: the column naming whose key it is (bex's)",
  },
  "organizations.loginMethodImpactColLastUsed": {
    message: "Último uso",
    description:
      "The API keys tab: the column of when each key was last used (Render's)",
  },
  "organizations.loginMethodImpactColKeyName": {
    message: "Nombre",
    description: "The SSH keys tab: the column of each key's name",
  },
  "organizations.sudoPrompt": {
    message: "Escribe {phrase} a continuación para confirmar.",
    description:
      "Org Settings → Security dialogs: the instruction over the type-to-confirm field; {phrase} is the English sudo phrase, shown in bold (Render's)",
  },
  "organizations.loginMethodAllowAnyTitle": {
    message: "Permitir cualquier método de inicio de sesión",
    description:
      "Title and confirm button of the dialog before an Owner stops requiring a login method (Render's)",
  },
  "organizations.loginMethodAllowAnyBody": {
    message:
      "Los miembros de tu organización ya no tendrán que iniciar sesión con {label}.",
    description:
      "The allow-any dialog's description; {label} is the saved selection's name (Render's)",
  },
  "organizations.securityCloseModal": {
    message: "Cerrar diálogo",
    description:
      "Accessible label of the corner close button in organization Security dialogs",
  },
  "organizations.loginMethodSignInTitle": {
    message: "Iniciar sesión con {label}",
    description:
      "Title and button of the dialog when an Owner who is not signed in with Google tries to require it; {label} is 'Google' (Render's)",
  },
  "organizations.loginMethodSignInBody": {
    message:
      "No puedes exigir el inicio de sesión único en tu organización hasta que hayas iniciado sesión con {label}.",
    description:
      "The sign-in dialog's description; {label} is 'Google' (Render's)",
  },
  "organizations.loginMethodRequiredToast": {
    message: "Ahora se exige iniciar sesión con {label}.",
    description:
      "Toast after an Owner requires a login method; {label} is the selection's name, lowercase as Render writes it (Render's)",
  },
  "organizations.loginMethodNoLongerRequiredToast": {
    message: "Ya no se exige iniciar sesión con {label}.",
    description:
      "Toast after an Owner allows any login method again; {label} is the previous selection's name (Render's)",
  },
  "organizations.loginMethodError": {
    message:
      "No pudimos actualizar el método de autenticación exigido en tu organización. ¿Intentar de nuevo?",
    description:
      "The failure line of a login-method change, in the dialog and under the section (Render's)",
  },
  "organizations.loginMethodErrorOwnerNotSignedIn": {
    message:
      "Inicia sesión con {label} antes de exigirlo en esta organización, o te quedarías fuera.",
    description:
      "Refusal for code WORKSPACE_LOGIN_METHOD_ADMIN_NOT_SIGNED_IN: the acting Owner's own sign-in is not one of the methods; {label} is the selection's name (bex's)",
  },
  "organizations.loginMethodErrorUnavailable": {
    message:
      "La exigencia del método de inicio de sesión no está disponible: esta instalación no puede comprobar cómo inician sesión los miembros.",
    description:
      "Refusal for codes WORKSPACE_LOGIN_METHOD_UNAVAILABLE and WORKSPACE_GOOGLE_LOGIN_UNAVAILABLE (bex's)",
  },
  "organizations.loginMethodErrorPlan": {
    message:
      "El plan de tu organización no incluye la exigencia del método de inicio de sesión.",
    description:
      "Refusal for code PLAN_FEATURE_REQUIRED on the login-method setting (bex's)",
  },
  "organizations.twoFactorTitle": {
    message: "Exigir autenticación de dos factores (2FA)",
    description:
      "Org Settings → Security: heading of the 2FA setting (Render's)",
  },
  "organizations.twoFactorDescription": {
    message:
      "Elige si los miembros deben iniciar sesión con una segunda forma de autenticación.",
    description:
      "Org Settings → Security: what the 2FA setting does (Render's)",
  },
  "organizations.twoFactorSelectLabel": {
    message: "Exigir autenticación de dos factores",
    description:
      "Org Settings → Security: the hidden label of the 2FA dropdown (Render's)",
  },
  "organizations.twoFactorSelectPlaceholder": {
    message: "Selecciona una opción",
    description:
      "Org Settings → Security: the 2FA dropdown with nothing chosen (Render's)",
  },
  "organizations.twoFactorChoiceNone": {
    message: "No exigir 2FA",
    description:
      "Org Settings → Security: the 2FA dropdown's choice that does not require 2FA (Render's)",
  },
  "organizations.twoFactorChoiceEveryone": {
    message: "Exigir 2FA a todos los usuarios",
    description:
      "Org Settings → Security: the 2FA dropdown's choice that requires 2FA of everyone (Render's)",
  },
  "organizations.twoFactorEnforceTitle": {
    message: "Exigir autenticación de dos factores",
    description:
      "Title and confirm button of the dialog before an Owner requires 2FA (Render's)",
  },
  "organizations.twoFactorEnforceBody": {
    message:
      "Los miembros perderán el acceso a tu organización y a sus recursos hasta que activen la autenticación de dos factores.",
    description: "The enforce-2FA dialog's description (Render's)",
  },
  "organizations.twoFactorNeededTitle": {
    message: "No tienes activada la autenticación de dos factores",
    description:
      "Title of the dialog when an Owner without 2FA tries to require it (Render's)",
  },
  "organizations.twoFactorNeededBody": {
    message:
      "No puedes exigir la autenticación de dos factores en tu organización hasta que la hayas activado para ti.",
    description: "The 2FA-needed dialog's description (Render's)",
  },
  "organizations.twoFactorEnforcedToast": {
    message: "Ahora se exige la autenticación de dos factores.",
    description: "Toast after an Owner requires 2FA (Render's)",
  },
  "organizations.twoFactorAllowedToast": {
    message:
      "Ahora se permite iniciar sesión sin autenticación de dos factores.",
    description: "Toast after an Owner stops requiring 2FA (Render's)",
  },
  "organizations.twoFactorError": {
    message:
      "No pudimos actualizar la configuración de autenticación de dos factores de tu organización. ¿Intentar de nuevo?",
    description:
      "The failure line of a 2FA change, under the section (Render's)",
  },
  "organizations.auditNoPermission": {
    message: "No tienes permiso para realizar esta acción.",
    description:
      "Org Settings → Audit Logs: what a Member or Guest reads in place of the CSV export (Render's text)",
  },
  "organizations.auditKeysTitle": {
    message: "Claves de API de registros de auditoría",
    description:
      "Org Settings → Audit Logs: the API keys section heading (Render's)",
  },
  "organizations.auditKeysDescription": {
    message:
      "Crea claves de API con acceso de solo lectura a todos los registros de auditoría de esta organización y sus espacios de trabajo.",
    description:
      "Org Settings → Audit Logs: the API keys section description (Render's)",
  },
  "organizations.auditKeysCreate": {
    message: "Crear clave de API",
    description:
      "Org Settings → Audit Logs: the button that opens the create dialog",
  },
  "organizations.auditKeysNoPermission": {
    message:
      "No tienes permiso para gestionar las claves de API de esta organización.",
    description:
      "Org Settings → Audit Logs: what a Member or Guest reads under the disabled Create API key button (Render's text)",
  },
  "organizations.auditKeysLoading": {
    message: "Cargando claves de API…",
    description: "Org Settings → Audit Logs: while the org's API keys load",
  },
  "organizations.auditKeysLoadFailed": {
    message: "No se pudieron cargar las claves de API de tu organización.",
    description:
      "Org Settings → Audit Logs: the org's API keys could not be read",
  },
  "organizations.auditKeysRetry": {
    message: "Reintentar",
    description:
      "Org Settings → Audit Logs: reload the org's API keys after a failure",
  },
  "organizations.auditKeysEmpty": {
    message: "No hay claves de API emitidas.",
    description: "Org Settings → Audit Logs: the org has no API keys",
  },
  "organizations.auditKeysColName": {
    message: "Nombre",
    description: "Org API keys table: the key's name column",
  },
  "organizations.auditKeysColKey": {
    message: "Clave",
    description:
      "Org API keys table: the key's id column, shown truncated as Render's key prefix",
  },
  "organizations.auditKeysColCreated": {
    message: "Creada",
    description: "Org API keys table: when the key was created",
  },
  "organizations.auditKeysColLastUsed": {
    message: "Último uso",
    description: "Org API keys table: when the key was last used",
  },
  "organizations.auditKeysNeverUsed": {
    message: "Nunca",
    description: "Org API keys table: a key that has not been used",
  },
  "organizations.auditKeysActions": {
    message: "Acciones de {label}",
    description: "Accessible name of an org API key row's actions menu",
  },
  "organizations.auditKeysRevoke": {
    message: "Revocar",
    description: "Org API key row menu: revoke the key",
  },
  "organizations.auditKeysRevokeTitle": {
    message: "Revocar clave de API",
    description: "Org API key revoke confirmation: title",
  },
  "organizations.auditKeysRevokeBody": {
    message:
      "“{label}” ya no podrá acceder a los registros de auditoría de tu organización.",
    description:
      "Org API key revoke confirmation: what revoking does (Render's text)",
  },
  "organizations.auditKeysRevokeCancel": {
    message: "Cancelar",
    description: "Org API key revoke confirmation: cancel",
  },
  "organizations.auditKeysRevokeConfirm": {
    message: "Revocar clave de API",
    description: "Org API key revoke confirmation: confirm",
  },
  "organizations.auditKeysRevokeFailed": {
    message: "No se pudo revocar tu clave de API. Inténtalo de nuevo.",
    description: "Org API key revoke failed",
  },
  "organizations.auditKeysCreateTitle": {
    message: "Crear una clave de API",
    description: "Org API key create dialog: title before the key exists",
  },
  "organizations.auditKeysCreatedTitle": {
    message: "Clave de API creada",
    description: "Org API key create dialog: title once the key exists",
  },
  "organizations.auditKeysCreateHint": {
    message: "Dale a tu clave de API un nombre único, como “agent” o “laptop”.",
    description: "Org API key create dialog: the name hint (Render's text)",
  },
  "organizations.auditKeysNameLabel": {
    message: "Nombre de la clave de API",
    description: "Org API key create dialog: the name field's label",
  },
  "organizations.auditKeysNamePlaceholder": {
    message: "nombre",
    description: "Org API key create dialog: the name field's placeholder",
  },
  "organizations.auditKeysGenerate": {
    message: "Generar clave de API",
    description: "Org API key create dialog: submit",
  },
  "organizations.auditKeysClose": {
    message: "Cerrar",
    description: "Org API key create dialog: close before a key exists",
  },
  "organizations.auditKeysDone": {
    message: "Listo",
    description: "Org API key create dialog: close once the key is shown",
  },
  "organizations.auditKeysSaveNow": {
    message: "Guarda esta clave de API ahora. No podrás volver a verla.",
    description:
      "Org API key create dialog: the key is shown only once (Render's text)",
  },
  "organizations.auditKeysKeyLabel": {
    message: "Clave de API",
    description: "Org API key create dialog: the label of the new key's field",
  },
  "organizations.auditKeysCopy": {
    message: "Copiar clave de API",
    description: "Org API key create dialog: copy the new key",
  },
  "organizations.auditKeysCopied": {
    message: "Copiada",
    description: "Org API key create dialog: the key was copied",
  },
  "organizations.auditKeysCopyFailed": {
    message: "No se pudo copiar la clave.",
    description: "Org API key create dialog: copying the key failed",
  },
  "organizations.auditKeysCreateFailed": {
    message: "No se pudo crear tu clave de API. Inténtalo de nuevo.",
    description: "Org API key create failed",
  },
  "organizations.auditKeysTooMany": {
    message: "Has creado demasiadas claves. Inténtalo de nuevo más tarde.",
    description: "Org API key create refused: too many keys (Render's text)",
  },
  "organizations.memberActions": {
    message: "Acciones de {identity}",
    description: "Accessible name of an org member row's actions menu",
  },
  "organizations.viewDetails": {
    message: "Ver detalles",
    description: "Org member row menu: open the member's details",
  },
  "organizations.removeMemberItem": {
    message: "Quitar miembro",
    description: "Org member row menu: remove the member from the org",
  },
  "organizations.membersTab": {
    message: "Miembros",
    description:
      "Org Members page: the tab listing the members (Render's words)",
  },
  "organizations.colInviteExpiry": {
    message: "Vencimiento de la invitación",
    description:
      "Org Pending invites table column: when the invite lapses, or lapsed (Render's words)",
  },
  "organizations.inviteActions": {
    message: "Acciones de {email}",
    description: "Accessible name of an org pending invite row's actions menu",
  },
  "organizations.cancelInvite": {
    message: "Cancelar invitación",
    description:
      "Org pending invite row menu item and the Cancel invite dialog's confirm button (Render's words)",
  },
  "organizations.cancelInviteTitle": {
    message: "¿Cancelar invitación?",
    description: "Title of Render's dialog cancelling a pending org invite",
  },
  "organizations.cancelInviteBody": {
    message:
      "Si cancelas la invitación enviada a <b>{email}</b>, ya no podrá unirse a tu organización.",
    description:
      "Cancel invite dialog body; <b> wraps the invitee's email (Render's words)",
  },
  "organizations.inviteCanceled": {
    message: "Se canceló la invitación para {email}.",
    description: "Toast after cancelling an org invite (Render's words)",
  },
  "organizations.cancelInviteFailed": {
    message:
      "No pudimos cancelar la invitación para {email}. ¿Quieres intentarlo de nuevo?",
    description:
      "Cancel invite dialog: the cancellation failed with no stated reason (Render's words)",
  },
  "organizations.promoteItem": {
    message: "Ascender a propietario",
    description:
      "Org member row menu: make the member an Owner, after Render's dialog (Render's words)",
  },
  "organizations.demoteItem": {
    message: "Quitar como propietario",
    description:
      "Org member row menu: make an Owner a Member, at once as on Render (Render's words)",
  },
  "organizations.makeGuestItem": {
    message: "Convertir en invitado",
    description:
      "Org member row menu: make a Member a Guest, who reaches a single workspace (bex's own item)",
  },
  "organizations.makeMemberItem": {
    message: "Convertir en miembro",
    description: "Org member row menu: make a Guest a Member (bex's own item)",
  },
  "organizations.promoteTitle": {
    message: "¿Ascender a este miembro?",
    description: "Title of Render's dialog promoting an org member to Owner",
  },
  "organizations.promoteDescription": {
    message: "Confirma que quieres ascender a <who>{identity}</who>",
    description:
      "Promote dialog description; <who> wraps the member's name, drawn with their avatar (Render's words)",
  },
  "organizations.promoteBody": {
    message:
      "Ascender a <b>{identity}</b> a <b>Propietario</b> le dará acceso a información confidencial de la organización.",
    description:
      "Promote dialog body; <b> wraps the member's email and the role (Render's words)",
  },
  "organizations.promoteConfirm": {
    message: "Ascender a Propietario",
    description: "Promote dialog confirm button (Render's words)",
  },
  "organizations.promoted": {
    message: "Se ascendió a {identity} a Propietario.",
    description:
      "Toast after promoting an org member to Owner (Render's words)",
  },
  "organizations.promoteFailed": {
    message:
      "No pudimos ascender a {identity} a Propietario. ¿Quieres intentarlo de nuevo?",
    description:
      "Toast when promoting an org member to Owner failed with no stated reason (Render's words)",
  },
  "organizations.demoted": {
    message: "{identity} ya no es Propietario.",
    description: "Toast after demoting an org Owner to Member (Render's words)",
  },
  "organizations.demoteFailed": {
    message:
      "No pudimos quitar a {identity} como Propietario. ¿Quieres intentarlo de nuevo?",
    description:
      "Toast when demoting an org Owner failed with no stated reason (Render's words)",
  },
  "organizations.removeDescription": {
    message: "Confirma que quieres quitar a <who>{identity}</who>",
    description:
      "Remove member dialog description; <who> wraps the member's name, drawn with their avatar (Render's words)",
  },
  "organizations.removeBody": {
    message:
      "Quitar a <b>{identity}</b> de tu organización también lo quitará de todos los espacios de trabajo de la organización:",
    description:
      "Remove member dialog: over the org workspaces the member leaves; <b> wraps their email (Render's words)",
  },
  "organizations.detailsOwner": {
    message: "Propietario",
    description: "Org member details: shown under an Org Owner's name",
  },
  "organizations.detailsWorkspaces": {
    message: "Espacios de trabajo",
    description: "Org member details: the member's workspaces section heading",
  },
  "organizations.detailsNoWorkspaces": {
    message: "Sin espacios de trabajo",
    description: "Org member details: the member belongs to no workspace",
  },
  "organizations.detailsNoWorkspacesBody": {
    message: "Este miembro no ha sido invitado a ningún espacio de trabajo.",
    description: "Org member details: the member belongs to no workspace",
  },
  "organizations.detailsLoginStatus": {
    message: "Estado de inicio de sesión y autenticación",
    description:
      "Org member details: the login methods and 2FA section heading (Render's)",
  },
  "organizations.detailsLoginStatusLoading": {
    message: "Cargando el estado de inicio de sesión…",
    description: "Org member details: while the member's login status loads",
  },
  "organizations.loginMethodPassword": {
    message: "Contraseña",
    description: "Org member details: the password login method",
  },
  "organizations.loginSignedIn": {
    message: "Ha iniciado sesión",
    description:
      "Org member details: the member has signed in with this method",
  },
  "organizations.loginNotSignedIn": {
    message: "No ha iniciado sesión",
    description:
      "Org member details: the member has not signed in with this method",
  },
  "organizations.loginTwoFactor": {
    message: "Autenticación de dos factores",
    description: "Org member details: the 2FA row",
  },
  "organizations.loginTwoFactorEnabled": {
    message: "Activada",
    description: "Org member details: the member has 2FA",
  },
  "organizations.loginTwoFactorNotEnabled": {
    message: "No activada",
    description: "Org member details: the member has no 2FA",
  },
  "organizations.detailsClose": {
    message: "Cerrar",
    description: "Org member details: close the dialog",
  },
  "organizations.fieldEmailPlaceholder": {
    message: "sara@example.com, tom@example.com, …",
    description:
      "Invite dialog email field placeholder: several addresses, comma-separated (Render's words)",
  },
  "organizations.fieldEmailRequired": {
    message: "Introduce una dirección de correo electrónico",
    description:
      "Invite dialog: Send pressed with no address entered (Render's words)",
  },
  "organizations.inviteSent": {
    message: "¡Tus invitaciones están en camino!",
    description: "Toast after every invite went out (Render's words)",
  },
  "organizations.inviteErrorTitle": {
    message: "Se produjo un error.",
    description:
      "Title of the invite dialog's inline error alert (Render's words)",
  },
  "organizations.invitePartial": {
    message: "No se pudieron enviar invitaciones a: {emails}",
    description:
      "Invite dialog: some invites went out, these addresses' did not; {emails} is a comma-separated list (Render's words)",
  },
  "organizations.inviteAlreadyMembers": {
    message: "Estos usuarios ya son miembros de tu organización.",
    description:
      "Org invite dialog: nothing went out because the addresses already belong to the org (Render's words)",
  },
  "organizations.inviteAlreadyInvited": {
    message: "Estos usuarios ya tienen una invitación a tu organización.",
    description:
      "Org invite dialog: nothing went out; some addresses already hold a pending invite (Render's words)",
  },
};

export default esOrganizations;

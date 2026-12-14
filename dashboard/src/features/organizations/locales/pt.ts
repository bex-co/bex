import type { TranslationEntry } from "@/i18n";

const ptOrganizations: Record<string, TranslationEntry> = {
  "organizations.switcherOrganization": {
    message: "Organização",
    description:
      "Workspace switcher: the sublabel under an organization's name, which opens the org's Workspaces page",
  },
  "organizations.navLabel": {
    message: "Páginas da organização",
    description:
      "Accessible name of the org page navigation (Workspaces, Members, Settings)",
  },
  "organizations.navWorkspaces": {
    message: "Workspaces",
    description: "Org page navigation: the Workspaces page",
  },
  "organizations.navMembers": {
    message: "Membros",
    description: "Org page navigation: the Members page",
  },
  "organizations.navSettings": {
    message: "Configurações",
    description: "Org page navigation: the Settings page",
  },
  "organizations.untitled": {
    message: "Organização",
    description: "Org page title when the organization could not be read",
  },
  "organizations.workspacesTitle": {
    message: "Workspaces da organização",
    description: "Document title of the org's Workspaces page",
  },
  "organizations.membersTitle": {
    message: "Membros da organização",
    description: "Document title of the org's Members page",
  },
  "organizations.settingsTitle": {
    message: "Configurações da organização",
    description: "Document title of the org's Settings page",
  },
  "organizations.workspacesDescription": {
    message:
      "Uma organização comporta workspaces ilimitados, cada um no plano da organização, sem custo adicional.",
    description:
      "Org Workspaces page header description (Render's organizations doc)",
  },
  "organizations.membersDescription": {
    message:
      "Proprietários gerenciam a organização, membros entram nos workspaces dela e convidados acessam um único workspace.",
    description: "Org Members page header description",
  },
  "organizations.settingsDescription": {
    message: "O nome da organização e o log de auditoria dela.",
    description: "Org Settings page header description",
  },
  "organizations.roleOwner": {
    message: "Proprietário",
    description: "Org role: Owner (Render's Org Owner)",
  },
  "organizations.roleMember": {
    message: "Membro",
    description: "Org role: Member (a standard org member)",
  },
  "organizations.roleGuest": {
    message: "Convidado",
    description: "Org role: Guest (reaches a single workspace)",
  },
  "organizations.notFoundTitle": {
    message: "Organização não encontrada",
    description: "Org pages: ORGANIZATION_NOT_FOUND state title",
  },
  "organizations.notFoundBody": {
    message: "Ela não existe ou você não é um dos membros dela.",
    description: "Org pages: ORGANIZATION_NOT_FOUND state body",
  },
  "organizations.errorTitle": {
    message: "Não foi possível carregar a organização",
    description: "Org pages: read failure state title",
  },
  "organizations.errorBody": {
    message: "Tente novamente em instantes.",
    description: "Org pages: read failure state body",
  },

  "organizations.workspacesCardTitle": {
    message: "Workspaces",
    description: "Org Workspaces page: the workspace list card title",
  },
  "organizations.workspacesCardDescription": {
    message:
      "Qualquer membro pode entrar em um workspace público. Um workspace só por convite exige o convite de um dos administradores dele.",
    description: "Org Workspaces page: the workspace list card description",
  },
  "organizations.colWorkspace": {
    message: "Workspace",
    description: "Org workspace table column: the workspace name",
  },
  "organizations.colPrivacy": {
    message: "Privacidade",
    description: "Org workspace table column: Public or Invite-only",
  },
  "organizations.primary": {
    message: "Principal",
    description:
      "Badge on the org's primary workspace (the one that holds the org's plan and billing)",
  },
  "organizations.workspacesEmptyTitle": {
    message: "Nenhum workspace para mostrar",
    description: "Org Workspaces page: empty list title",
  },
  "organizations.workspacesEmptyBody": {
    message: "Os workspaces que você pode ver nesta organização aparecem aqui.",
    description: "Org Workspaces page: empty list body",
  },
  "organizations.open": {
    message: "Abrir",
    description:
      "Org workspace row action: switch to a workspace the caller belongs to",
  },
  "organizations.join": {
    message: "Entrar",
    description:
      "Org workspace row action: a Member or Owner adds themselves to a Public workspace (Developer role)",
  },
  "organizations.joinAsAdmin": {
    message: "Entrar como administrador",
    description:
      "Org workspace row action: an Owner adds themselves to any org workspace as admin",
  },
  "organizations.joined": {
    message: "Você entrou em {workspace}.",
    description: "Toast after joining a Public workspace",
  },
  "organizations.joinedAsAdmin": {
    message: "Agora você é administrador de {workspace}.",
    description: "Toast after an Owner joins a workspace as admin",
  },
  "organizations.joinFailed": {
    message: "Não foi possível entrar em {workspace}.",
    description: "Toast when joining a workspace failed for no stated reason",
  },
  "organizations.newWorkspace": {
    message: "Novo workspace",
    description:
      "Org Workspaces page: the Owner's link to /organization/<id>/new/workspace (Render: + New Workspace)",
  },
  "organizations.createDescription": {
    message:
      "Você será o primeiro administrador e poderá começar a criar serviços na hora.",
    description: "Create org workspace page description",
  },
  "organizations.fieldName": {
    message: "Nome",
    description: "Create workspace / rename organization: the name field label",
  },
  "organizations.fieldOrganization": {
    message: "Organização",
    description:
      "Create org workspace page: the read-only organization field label",
  },
  "organizations.fieldPrivacy": {
    message: "Privacidade",
    description: "Create org workspace page: the privacy choice's legend",
  },
  "organizations.planIncluded": {
    message: "Incluído no plano da sua organização",
    description:
      "Create org workspace page: the new workspace takes the org's plan, no price and no payment step",
  },
  "organizations.planIncludedDetail": {
    message: "Plano {plan}, sem custo adicional",
    description:
      "Create org workspace page: the org's plan name under 'Included in your organization's plan'",
  },
  "organizations.createSubmit": {
    message: "Criar workspace",
    description: "Create org workspace page: submit button (Render's label)",
  },
  "organizations.createOwnerOnlyTitle": {
    message: "Somente proprietários podem criar workspaces",
    description:
      "Create org workspace page: heading shown to Members and Guests",
  },
  "organizations.createOwnerOnlyBody": {
    message:
      "Peça a um proprietário da organização para criar um workspace nesta organização.",
    description:
      "Create org workspace page: explanation shown to Members and Guests",
  },
  "organizations.backToWorkspaces": {
    message: "Voltar para Workspaces",
    description:
      "Create org workspace page: link back to the org Workspaces list",
  },
  "organizations.cancel": {
    message: "Cancelar",
    description: "Org dialogs: cancel button",
  },
  "organizations.workspaceCreated": {
    message: "{workspace} foi criado.",
    description: "Toast after creating an org workspace",
  },
  "organizations.createFailed": {
    message: "Não foi possível criar o workspace.",
    description: "Create org workspace: failure with no stated reason",
  },

  "organizations.membersCardTitle": {
    message: "Membros",
    description: "Org Members page: the member list card title",
  },
  "organizations.membersCardDescription": {
    message:
      "Todas as pessoas da organização e a função de cada uma nela. As funções de workspace são definidas em cada workspace.",
    description: "Org Members page: the member list card description",
  },
  "organizations.colMember": {
    message: "Membro",
    description: "Org member table column: the person",
  },
  "organizations.colRole": {
    message: "Função",
    description: "Org member table column: the org role",
  },
  "organizations.guestWorkspace": {
    message: "Workspace: {workspace}",
    description: "Org member table: the one workspace a Guest belongs to",
  },
  "organizations.guestNoWorkspace": {
    message: "Ainda sem workspace",
    description: "Org member table: a Guest who belongs to no workspace",
  },
  "organizations.removeTitle": {
    message: "Remover este membro?",
    description: "Org member remove confirmation title",
  },
  "organizations.removed": {
    message: "{identity} foi removido desta organização.",
    description: "Toast after removing an org member",
  },
  "organizations.removeFailed": {
    message:
      "Não foi possível remover {identity} desta organização. Tentar novamente?",
    description: "Org member removal failure with no stated reason",
  },
  "organizations.roleChanged": {
    message: "Agora {identity} é {role}.",
    description: "Toast after changing an org member's role",
  },
  "organizations.roleChangeFailed": {
    message: "Não foi possível alterar a função.",
    description: "Org role change failure with no stated reason",
  },
  "organizations.membersForbiddenTitle": {
    message: "Convidados não veem os membros",
    description:
      "Org Members page: a Guest's state (the API answers FORBIDDEN)",
  },
  "organizations.membersForbiddenBody": {
    message:
      "Só proprietários e membros da organização podem ver quem faz parte dela.",
    description: "Org Members page: a Guest's state body",
  },
  "organizations.membersErrorTitle": {
    message: "Não foi possível carregar os membros",
    description: "Org Members page: read failure title",
  },
  "organizations.invite": {
    message: "Convidar",
    description: "Org Members page: the Owner's invite button",
  },
  "organizations.inviteTitle": {
    message: "Convidar membros da equipe para {organization}",
    description:
      "Org invite dialog title, naming the organization (Render's words)",
  },
  "organizations.inviteDescription": {
    message: "Convites pendentes expiram em 7 dias.",
    description:
      "Invite dialog description: how long a pending invite lasts (Render's words)",
  },
  "organizations.fieldEmail": {
    message: "Endereço de e-mail",
    description: "Org invite dialog: email field label",
  },
  "organizations.fieldEmailInvalid": {
    message: "Informe um endereço de e-mail válido",
    description:
      "Invite dialog: an entered address is malformed (Render's words)",
  },
  "organizations.fieldRole": {
    message: "Função",
    description: "Org invite dialog: role field label",
  },
  "organizations.inviteSubmit": {
    message: "Enviar convite",
    description: "Org invite dialog: submit button",
  },
  "organizations.inviteFailed": {
    message:
      "Desculpe. Não foi possível enviar esse(s) convite(s). Tentar novamente?",
    description:
      "Invite dialog: nothing went out and the server gave no usable reason (Render's words)",
  },
  "organizations.pendingTitle": {
    message: "Convites pendentes",
    description: "Org Members page: the Pending invites tab (Render's words)",
  },
  "organizations.colEmail": {
    message: "E-mail",
    description: "Org pending invite table column: the invitee's email",
  },

  "organizations.nameTitle": {
    message: "Nome da organização",
    description: "Org Settings page: the name card title",
  },
  "organizations.nameDescription": {
    message:
      "Aparece no menu de workspaces para todas as pessoas da organização.",
    description: "Org Settings page: the name card description",
  },
  "organizations.nameSave": {
    message: "Salvar",
    description: "Org Settings page: save the new name",
  },
  "organizations.nameSaved": {
    message: "A organização agora se chama {name}.",
    description: "Toast after renaming the org",
  },
  "organizations.renameFailed": {
    message: "Não foi possível renomear a organização.",
    description: "Org rename failure with no stated reason",
  },
  "organizations.nameOwnerOnly": {
    message: "Só proprietários podem renomear a organização.",
    description:
      "Org Settings page: why the name is read-only for a Member or Guest",
  },
  "organizations.auditTitle": {
    message: "Logs de auditoria",
    description:
      "Org Settings page: the audit log section title (Render's label)",
  },
  "organizations.auditDescription": {
    message:
      "Exporte como CSV os eventos da própria organização, como membros, workspaces e configurações. Eles não estão no log de nenhum workspace, e cada exportação cobre no máximo {days} dias.",
    description: "Org Settings page: the audit log section description",
  },

  "organizations.errorNotFound": {
    message: "Esta organização não existe ou você não é um dos membros dela.",
    description: "ORGANIZATION_NOT_FOUND refusal",
  },
  "organizations.errorForbidden": {
    message: "Você não tem permissão para fazer isso nesta organização.",
    description: "FORBIDDEN refusal of an org action",
  },
  "organizations.errorLastOwner": {
    message:
      "Uma organização precisa de pelo menos um proprietário. Torne outra pessoa proprietária primeiro.",
    description: "ORGANIZATION_LAST_OWNER refusal",
  },
  "organizations.errorMemberLastAdmin": {
    message:
      "Essa pessoa é a última administradora de {workspace}. Torne outra pessoa administradora primeiro.",
    description: "ORGANIZATION_MEMBER_LAST_ADMIN refusal, naming the workspace",
  },
  "organizations.errorAlreadyMember": {
    message: "Essa pessoa já está na organização.",
    description: "ORGANIZATION_ALREADY_MEMBER refusal of an org invite",
  },
  "organizations.errorGuestSingleWorkspace": {
    message:
      "Um convidado pertence a um único workspace da organização. Torne essa pessoa membro para dar acesso a mais.",
    description: "ORGANIZATION_GUEST_SINGLE_WORKSPACE refusal",
  },
  "organizations.errorOwnRole": {
    message:
      "Você não pode alterar a sua própria função na organização. Peça a outro proprietário para alterá-la.",
    description: "CANNOT_CHANGE_OWN_ROLE refusal",
  },
  "organizations.errorRemoveSelf": {
    message: "Você não pode remover a si mesmo da organização.",
    description: "CANNOT_REMOVE_SELF refusal",
  },
  "organizations.errorInvalidPrivacy": {
    message: "Escolha Público ou Só por convite.",
    description: "INVALID_PRIVACY refusal",
  },
  "organizations.securityTitle": {
    message: "Segurança",
    description:
      "Org Settings page: title of the login requirements card (Render's section name, where it puts Require Login Method; w7/m466)",
  },
  "organizations.securityDescription": {
    message:
      "Configure medidas de segurança adicionais para todos os membros desta organização.",
    description: "Org Settings page: what the Security card's settings do",
  },
  "organizations.securityOwnerOnly": {
    message: "Só proprietários podem alterar estas configurações.",
    description:
      "Org Settings page: why the Security settings are read-only for a Member or Guest",
  },
  "organizations.securityEdit": {
    message: "Editar",
    description:
      "Org Settings → Security: the ghost button with a pencil that starts editing a setting (Render's)",
  },
  "organizations.securitySave": {
    message: "Salvar",
    description:
      "Org Settings → Security: the button that saves a setting being edited (Render's)",
  },
  "organizations.loginMethodTitle": {
    message: "Exigir método de login",
    description:
      "Org Settings → Security: heading of the login-method setting (Render's)",
  },
  "organizations.loginMethodDescription": {
    message:
      "Exija que os membros façam login usando um dos métodos selecionados.",
    description:
      "Org Settings → Security: what the login-method setting does (Render's)",
  },
  "organizations.loginMethodsLabel": {
    message: "Métodos de login",
    description:
      "Org Settings → Security: the hidden label of the login-method checkboxes (Render's)",
  },
  "organizations.loginMethodOptionPassword": {
    message: "E-mail e senha",
    description:
      "Org Settings → Security: the checkbox that allows email and password sign-ins (Render's)",
  },
  "organizations.loginMethodOptionGoogle": {
    message: "Entrar com Google",
    description:
      "Org Settings → Security: the checkbox that allows Google sign-ins (Render's)",
  },
  "organizations.loginMethodLabelNone": {
    message: "qualquer método de login ativado",
    description:
      "Org Settings → Security: the name of an empty login-method selection, used inside other sentences (Render's)",
  },
  "organizations.loginMethodLabelPassword": {
    message: "e-mail e senha",
    description:
      "Org Settings → Security: the name of the email-and-password selection, used inside sentences such as 'Require {label}' and '{label} is now required.' (Render's, lowercase as Render writes it)",
  },
  "organizations.loginMethodLabelGoogle": {
    message: "Google",
    description:
      "Org Settings → Security: the name of the Google-only selection, used inside sentences such as 'Require {label}' (Render's)",
  },
  "organizations.loginMethodLabelPasswordGoogle": {
    message: "senha ou Google",
    description:
      "Org Settings → Security: the name of the email-and-password-or-Google selection, used inside sentences such as 'Require {label}' (Render's)",
  },
  "organizations.loginMethodRequireTitle": {
    message: "Exigir login com {label}",
    description:
      "Title and confirm button of the dialog before an Owner requires a login method; {label} is the selection's name (Render's)",
  },
  "organizations.loginMethodRequireImpact": {
    message:
      "Exigir login com {label} fará com que alguns membros percam o acesso à sua organização.",
    description:
      "The require dialog's description when someone would lose access; {label} is the selection's name (Render's)",
  },
  "organizations.loginMethodRequireImpactKeys": {
    message:
      "As chaves de API deles também serão desativadas, interrompendo os serviços que dependem delas.",
    description:
      "Second sentence of the require dialog's description when API keys would stop working (Render's)",
  },
  "organizations.loginMethodRequireNoImpact": {
    message: "Os membros da sua organização precisarão entrar com {label}.",
    description:
      "The require dialog's description when nobody would lose access, or while the check loads; {label} is the selection's name (Render's)",
  },
  "organizations.loginMethodImpactSummary": {
    message: "Resumo",
    description:
      "The require dialog: the first tab of who would be affected (Render's)",
  },
  "organizations.loginMethodImpactMembersTab": {
    message: "Membros ({total})",
    description:
      "The require dialog: the tab listing members who would need to sign in again (Render's; {total} is the number shown in brackets, not a counted noun)",
  },
  "organizations.loginMethodImpactApiKeysTab": {
    message: "Chaves de API ({total})",
    description:
      "The require dialog: the tab listing API keys that would stop working (Render's; {total} is the number shown in brackets, not a counted noun)",
  },
  "organizations.loginMethodImpactSshKeysTab": {
    message: "Chaves SSH ({total})",
    description:
      "The require dialog: the tab listing SSH keys that would stop working (bex's, beside Render's API keys tab; {total} is the number shown in brackets, not a counted noun)",
  },
  "organizations.loginMethodImpactHeading": {
    message: "Impacto de exigir login com {label}",
    description:
      "The require dialog's Summary tab: heading over the counts; {label} is the selection's name (Render's)",
  },
  "organizations.loginMethodImpactReauth": {
    message: "Os membros precisarão se autenticar novamente com SSO",
    description:
      "The Summary tab: the row counting members who would need to sign in again (Render's words, SSO included)",
  },
  "organizations.loginMethodImpactApiKeys": {
    message: "As chaves de API serão <critical>desativadas</critical>",
    description:
      "The Summary tab: the row counting API keys that would stop working (Render's)",
  },
  "organizations.loginMethodImpactSshKeys": {
    message: "As chaves SSH serão <critical>desativadas</critical>",
    description:
      "The Summary tab: the row counting SSH keys that would stop working (bex's, beside Render's API keys row)",
  },
  "organizations.loginMethodImpactKeysWarning": {
    message:
      "As chamadas de API que usam essas chaves de API falharão enquanto elas estiverem desativadas.",
    description:
      "The require dialog: the warning under the Summary and API keys tabs (Render's)",
  },
  "organizations.loginMethodImpactMembersIntro": {
    message:
      "Esses membros precisarão se autenticar novamente com SSO para acessar a sua organização e os recursos dela.",
    description:
      "The Members tab: the sentence over the table (Render's words, as Render writes them)",
  },
  "organizations.loginMethodImpactApiKeysIntro": {
    message:
      "Essas chaves de API ficarão <critical>desativadas</critical> até que o dono se autentique novamente com SSO.",
    description: "The API keys tab: the sentence over the table (Render's)",
  },
  "organizations.loginMethodImpactSshKeysIntro": {
    message:
      "Essas chaves SSH ficarão <critical>desativadas</critical> até que o dono entre com um método exigido e as adicione novamente.",
    description: "The SSH keys tab: the sentence over the table (bex's)",
  },
  "organizations.loginMethodImpactColEmail": {
    message: "E-mail",
    description: "The Members tab: the table's column (Render's)",
  },
  "organizations.loginMethodImpactColApiKeyOwner": {
    message: "Dono da chave de API",
    description:
      "The API keys tab: the column naming who created each key (Render's)",
  },
  "organizations.loginMethodImpactColSshKeyOwner": {
    message: "Dono da chave SSH",
    description: "The SSH keys tab: the column naming whose key it is (bex's)",
  },
  "organizations.loginMethodImpactColLastUsed": {
    message: "Último uso",
    description:
      "The API keys tab: the column of when each key was last used (Render's)",
  },
  "organizations.loginMethodImpactColKeyName": {
    message: "Nome",
    description: "The SSH keys tab: the column of each key's name",
  },
  "organizations.sudoPrompt": {
    message: "Digite {phrase} abaixo para confirmar.",
    description:
      "Org Settings → Security dialogs: the instruction over the type-to-confirm field; {phrase} is the English sudo phrase, shown in bold (Render's)",
  },
  "organizations.loginMethodAllowAnyTitle": {
    message: "Permitir qualquer método de login",
    description:
      "Title and confirm button of the dialog before an Owner stops requiring a login method (Render's)",
  },
  "organizations.loginMethodAllowAnyBody": {
    message:
      "Os membros da sua organização não precisarão mais entrar com {label}.",
    description:
      "The allow-any dialog's description; {label} is the saved selection's name (Render's)",
  },
  "organizations.securityCloseModal": {
    message: "Fechar caixa de diálogo",
    description:
      "Accessible label of the corner close button in organization Security dialogs",
  },
  "organizations.loginMethodSignInTitle": {
    message: "Entrar com {label}",
    description:
      "Title and button of the dialog when an Owner who is not signed in with Google tries to require it; {label} is 'Google' (Render's)",
  },
  "organizations.loginMethodSignInBody": {
    message:
      "Você só pode exigir o login único da sua organização depois de entrar com {label}.",
    description:
      "The sign-in dialog's description; {label} is 'Google' (Render's)",
  },
  "organizations.loginMethodRequiredToast": {
    message: "O login com {label} agora é exigido.",
    description:
      "Toast after an Owner requires a login method; {label} is the selection's name, lowercase as Render writes it (Render's)",
  },
  "organizations.loginMethodNoLongerRequiredToast": {
    message: "O login com {label} não é mais exigido.",
    description:
      "Toast after an Owner allows any login method again; {label} is the previous selection's name (Render's)",
  },
  "organizations.loginMethodError": {
    message:
      "Não conseguimos atualizar o método de autenticação exigido para a sua organização. Tentar novamente?",
    description:
      "The failure line of a login-method change, in the dialog and under the section (Render's)",
  },
  "organizations.loginMethodErrorOwnerNotSignedIn": {
    message:
      "Entre com {label} antes de exigir esse login nesta organização, ou você ficaria sem acesso.",
    description:
      "Refusal for code WORKSPACE_LOGIN_METHOD_ADMIN_NOT_SIGNED_IN: the acting Owner's own sign-in is not one of the methods; {label} is the selection's name (bex's)",
  },
  "organizations.loginMethodErrorUnavailable": {
    message:
      "A exigência de método de login não está disponível: esta instalação não consegue verificar como os membros entram.",
    description:
      "Refusal for codes WORKSPACE_LOGIN_METHOD_UNAVAILABLE and WORKSPACE_GOOGLE_LOGIN_UNAVAILABLE (bex's)",
  },
  "organizations.loginMethodErrorPlan": {
    message:
      "O plano da sua organização não inclui a exigência de método de login.",
    description:
      "Refusal for code PLAN_FEATURE_REQUIRED on the login-method setting (bex's)",
  },
  "organizations.twoFactorTitle": {
    message: "Exigir autenticação em duas etapas (2FA)",
    description:
      "Org Settings → Security: heading of the 2FA setting (Render's)",
  },
  "organizations.twoFactorDescription": {
    message:
      "Escolha se os membros precisam fazer login com uma segunda forma de autenticação.",
    description:
      "Org Settings → Security: what the 2FA setting does (Render's)",
  },
  "organizations.twoFactorSelectLabel": {
    message: "Exigir autenticação em duas etapas",
    description:
      "Org Settings → Security: the hidden label of the 2FA dropdown (Render's)",
  },
  "organizations.twoFactorSelectPlaceholder": {
    message: "Selecione uma opção",
    description:
      "Org Settings → Security: the 2FA dropdown with nothing chosen (Render's)",
  },
  "organizations.twoFactorChoiceNone": {
    message: "Não exigir 2FA",
    description:
      "Org Settings → Security: the 2FA dropdown's choice that does not require 2FA (Render's)",
  },
  "organizations.twoFactorChoiceEveryone": {
    message: "Exigir 2FA para todos os usuários",
    description:
      "Org Settings → Security: the 2FA dropdown's choice that requires 2FA of everyone (Render's)",
  },
  "organizations.twoFactorEnforceTitle": {
    message: "Exigir autenticação em duas etapas",
    description:
      "Title and confirm button of the dialog before an Owner requires 2FA (Render's)",
  },
  "organizations.twoFactorEnforceBody": {
    message:
      "Os membros perderão o acesso à sua organização e aos recursos dela até ativarem a autenticação em duas etapas.",
    description: "The enforce-2FA dialog's description (Render's)",
  },
  "organizations.twoFactorNeededTitle": {
    message: "Você não ativou a autenticação em duas etapas",
    description:
      "Title of the dialog when an Owner without 2FA tries to require it (Render's)",
  },
  "organizations.twoFactorNeededBody": {
    message:
      "Você só pode exigir a autenticação em duas etapas da sua organização depois de ativá-la para você.",
    description: "The 2FA-needed dialog's description (Render's)",
  },
  "organizations.twoFactorEnforcedToast": {
    message: "A autenticação em duas etapas agora é exigida.",
    description: "Toast after an Owner requires 2FA (Render's)",
  },
  "organizations.twoFactorAllowedToast": {
    message: "Agora é permitido entrar sem autenticação em duas etapas.",
    description: "Toast after an Owner stops requiring 2FA (Render's)",
  },
  "organizations.twoFactorError": {
    message:
      "Não conseguimos atualizar as configurações de autenticação em duas etapas da sua organização. Tentar novamente?",
    description:
      "The failure line of a 2FA change, under the section (Render's)",
  },
  "organizations.auditNoPermission": {
    message: "Você não tem permissão para realizar esta ação.",
    description:
      "Org Settings → Audit Logs: what a Member or Guest reads in place of the CSV export (Render's text)",
  },
  "organizations.auditKeysTitle": {
    message: "Chaves de API dos logs de auditoria",
    description:
      "Org Settings → Audit Logs: the API keys section heading (Render's)",
  },
  "organizations.auditKeysDescription": {
    message:
      "Crie chaves de API com acesso somente leitura a todos os logs de auditoria desta organização e de seus workspaces.",
    description:
      "Org Settings → Audit Logs: the API keys section description (Render's)",
  },
  "organizations.auditKeysCreate": {
    message: "Criar chave de API",
    description:
      "Org Settings → Audit Logs: the button that opens the create dialog",
  },
  "organizations.auditKeysNoPermission": {
    message:
      "Você não tem permissão para gerenciar as chaves de API desta organização.",
    description:
      "Org Settings → Audit Logs: what a Member or Guest reads under the disabled Create API key button (Render's text)",
  },
  "organizations.auditKeysLoading": {
    message: "Carregando chaves de API…",
    description: "Org Settings → Audit Logs: while the org's API keys load",
  },
  "organizations.auditKeysLoadFailed": {
    message: "Não foi possível carregar as chaves de API da sua organização.",
    description:
      "Org Settings → Audit Logs: the org's API keys could not be read",
  },
  "organizations.auditKeysRetry": {
    message: "Tentar novamente",
    description:
      "Org Settings → Audit Logs: reload the org's API keys after a failure",
  },
  "organizations.auditKeysEmpty": {
    message: "Nenhuma chave de API emitida.",
    description: "Org Settings → Audit Logs: the org has no API keys",
  },
  "organizations.auditKeysColName": {
    message: "Nome",
    description: "Org API keys table: the key's name column",
  },
  "organizations.auditKeysColKey": {
    message: "Chave",
    description:
      "Org API keys table: the key's id column, shown truncated as Render's key prefix",
  },
  "organizations.auditKeysColCreated": {
    message: "Criada",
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
    message: "Ações de {label}",
    description: "Accessible name of an org API key row's actions menu",
  },
  "organizations.auditKeysRevoke": {
    message: "Revogar",
    description: "Org API key row menu: revoke the key",
  },
  "organizations.auditKeysRevokeTitle": {
    message: "Revogar chave de API",
    description: "Org API key revoke confirmation: title",
  },
  "organizations.auditKeysRevokeBody": {
    message:
      "“{label}” não poderá mais acessar os logs de auditoria da sua organização.",
    description:
      "Org API key revoke confirmation: what revoking does (Render's text)",
  },
  "organizations.auditKeysRevokeCancel": {
    message: "Cancelar",
    description: "Org API key revoke confirmation: cancel",
  },
  "organizations.auditKeysRevokeConfirm": {
    message: "Revogar chave de API",
    description: "Org API key revoke confirmation: confirm",
  },
  "organizations.auditKeysRevokeFailed": {
    message: "Não foi possível revogar sua chave de API. Tente novamente.",
    description: "Org API key revoke failed",
  },
  "organizations.auditKeysCreateTitle": {
    message: "Criar uma chave de API",
    description: "Org API key create dialog: title before the key exists",
  },
  "organizations.auditKeysCreatedTitle": {
    message: "Chave de API criada",
    description: "Org API key create dialog: title once the key exists",
  },
  "organizations.auditKeysCreateHint": {
    message: "Dê à sua chave de API um nome único, como “agent” ou “laptop”.",
    description: "Org API key create dialog: the name hint (Render's text)",
  },
  "organizations.auditKeysNameLabel": {
    message: "Nome da chave de API",
    description: "Org API key create dialog: the name field's label",
  },
  "organizations.auditKeysNamePlaceholder": {
    message: "nome",
    description: "Org API key create dialog: the name field's placeholder",
  },
  "organizations.auditKeysGenerate": {
    message: "Gerar chave de API",
    description: "Org API key create dialog: submit",
  },
  "organizations.auditKeysClose": {
    message: "Fechar",
    description: "Org API key create dialog: close before a key exists",
  },
  "organizations.auditKeysDone": {
    message: "Concluir",
    description: "Org API key create dialog: close once the key is shown",
  },
  "organizations.auditKeysSaveNow": {
    message: "Salve esta chave de API agora. Você não poderá vê-la novamente.",
    description:
      "Org API key create dialog: the key is shown only once (Render's text)",
  },
  "organizations.auditKeysKeyLabel": {
    message: "Chave de API",
    description: "Org API key create dialog: the label of the new key's field",
  },
  "organizations.auditKeysCopy": {
    message: "Copiar chave de API",
    description: "Org API key create dialog: copy the new key",
  },
  "organizations.auditKeysCopied": {
    message: "Copiada",
    description: "Org API key create dialog: the key was copied",
  },
  "organizations.auditKeysCopyFailed": {
    message: "Não foi possível copiar a chave.",
    description: "Org API key create dialog: copying the key failed",
  },
  "organizations.auditKeysCreateFailed": {
    message: "Não foi possível criar sua chave de API. Tente novamente.",
    description: "Org API key create failed",
  },
  "organizations.auditKeysTooMany": {
    message: "Você criou chaves demais. Tente novamente mais tarde.",
    description: "Org API key create refused: too many keys (Render's text)",
  },
  "organizations.memberActions": {
    message: "Ações de {identity}",
    description: "Accessible name of an org member row's actions menu",
  },
  "organizations.viewDetails": {
    message: "Ver detalhes",
    description: "Org member row menu: open the member's details",
  },
  "organizations.removeMemberItem": {
    message: "Remover membro",
    description: "Org member row menu: remove the member from the org",
  },
  "organizations.membersTab": {
    message: "Membros",
    description:
      "Org Members page: the tab listing the members (Render's words)",
  },
  "organizations.colInviteExpiry": {
    message: "Expiração do convite",
    description:
      "Org Pending invites table column: when the invite lapses, or lapsed (Render's words)",
  },
  "organizations.inviteActions": {
    message: "Ações de {email}",
    description: "Accessible name of an org pending invite row's actions menu",
  },
  "organizations.cancelInvite": {
    message: "Cancelar convite",
    description:
      "Org pending invite row menu item and the Cancel invite dialog's confirm button (Render's words)",
  },
  "organizations.cancelInviteTitle": {
    message: "Cancelar convite?",
    description: "Title of Render's dialog cancelling a pending org invite",
  },
  "organizations.cancelInviteBody": {
    message:
      "Se você cancelar o convite enviado para <b>{email}</b>, essa pessoa não poderá mais entrar na sua organização.",
    description:
      "Cancel invite dialog body; <b> wraps the invitee's email (Render's words)",
  },
  "organizations.inviteCanceled": {
    message: "Convite para {email} cancelado.",
    description: "Toast after cancelling an org invite (Render's words)",
  },
  "organizations.cancelInviteFailed": {
    message:
      "Não foi possível cancelar o convite para {email}. Tentar novamente?",
    description:
      "Cancel invite dialog: the cancellation failed with no stated reason (Render's words)",
  },
  "organizations.promoteItem": {
    message: "Promover a proprietário",
    description:
      "Org member row menu: make the member an Owner, after Render's dialog (Render's words)",
  },
  "organizations.demoteItem": {
    message: "Remover como proprietário",
    description:
      "Org member row menu: make an Owner a Member, at once as on Render (Render's words)",
  },
  "organizations.makeGuestItem": {
    message: "Tornar convidado",
    description:
      "Org member row menu: make a Member a Guest, who reaches a single workspace (bex's own item)",
  },
  "organizations.makeMemberItem": {
    message: "Tornar membro",
    description: "Org member row menu: make a Guest a Member (bex's own item)",
  },
  "organizations.promoteTitle": {
    message: "Promover este membro?",
    description: "Title of Render's dialog promoting an org member to Owner",
  },
  "organizations.promoteDescription": {
    message: "Confirme que você quer promover <who>{identity}</who>",
    description:
      "Promote dialog description; <who> wraps the member's name, drawn with their avatar (Render's words)",
  },
  "organizations.promoteBody": {
    message:
      "Promover <b>{identity}</b> a <b>Proprietário</b> dará acesso a informações confidenciais da organização.",
    description:
      "Promote dialog body; <b> wraps the member's email and the role (Render's words)",
  },
  "organizations.promoteConfirm": {
    message: "Promover a Proprietário",
    description: "Promote dialog confirm button (Render's words)",
  },
  "organizations.promoted": {
    message: "{identity} foi promovido a Proprietário.",
    description:
      "Toast after promoting an org member to Owner (Render's words)",
  },
  "organizations.promoteFailed": {
    message:
      "Não foi possível promover {identity} a Proprietário. Tentar novamente?",
    description:
      "Toast when promoting an org member to Owner failed with no stated reason (Render's words)",
  },
  "organizations.demoted": {
    message: "{identity} não é mais Proprietário.",
    description: "Toast after demoting an org Owner to Member (Render's words)",
  },
  "organizations.demoteFailed": {
    message:
      "Não foi possível remover {identity} como Proprietário. Tentar novamente?",
    description:
      "Toast when demoting an org Owner failed with no stated reason (Render's words)",
  },
  "organizations.removeDescription": {
    message: "Confirme que você quer remover <who>{identity}</who>",
    description:
      "Remove member dialog description; <who> wraps the member's name, drawn with their avatar (Render's words)",
  },
  "organizations.removeBody": {
    message:
      "Remover <b>{identity}</b> da sua organização também o removerá de todos os workspaces da organização:",
    description:
      "Remove member dialog: over the org workspaces the member leaves; <b> wraps their email (Render's words)",
  },
  "organizations.detailsOwner": {
    message: "Proprietário",
    description: "Org member details: shown under an Org Owner's name",
  },
  "organizations.detailsWorkspaces": {
    message: "Workspaces",
    description: "Org member details: the member's workspaces section heading",
  },
  "organizations.detailsNoWorkspaces": {
    message: "Nenhum workspace",
    description: "Org member details: the member belongs to no workspace",
  },
  "organizations.detailsNoWorkspacesBody": {
    message: "Este membro ainda não foi convidado para nenhum workspace.",
    description: "Org member details: the member belongs to no workspace",
  },
  "organizations.detailsLoginStatus": {
    message: "Status de login e autenticação",
    description:
      "Org member details: the login methods and 2FA section heading (Render's)",
  },
  "organizations.detailsLoginStatusLoading": {
    message: "Carregando o status de login…",
    description: "Org member details: while the member's login status loads",
  },
  "organizations.loginMethodPassword": {
    message: "Senha",
    description: "Org member details: the password login method",
  },
  "organizations.loginSignedIn": {
    message: "Fez login",
    description:
      "Org member details: the member has signed in with this method",
  },
  "organizations.loginNotSignedIn": {
    message: "Não fez login",
    description:
      "Org member details: the member has not signed in with this method",
  },
  "organizations.loginTwoFactor": {
    message: "Autenticação de dois fatores",
    description: "Org member details: the 2FA row",
  },
  "organizations.loginTwoFactorEnabled": {
    message: "Ativada",
    description: "Org member details: the member has 2FA",
  },
  "organizations.loginTwoFactorNotEnabled": {
    message: "Não ativada",
    description: "Org member details: the member has no 2FA",
  },
  "organizations.detailsClose": {
    message: "Fechar",
    description: "Org member details: close the dialog",
  },
  "organizations.fieldEmailPlaceholder": {
    message: "sara@example.com, tom@example.com, …",
    description:
      "Invite dialog email field placeholder: several addresses, comma-separated (Render's words)",
  },
  "organizations.fieldEmailRequired": {
    message: "Informe um endereço de e-mail",
    description:
      "Invite dialog: Send pressed with no address entered (Render's words)",
  },
  "organizations.inviteSent": {
    message: "Seus convites estão a caminho!",
    description: "Toast after every invite went out (Render's words)",
  },
  "organizations.inviteErrorTitle": {
    message: "Ocorreu um erro.",
    description:
      "Title of the invite dialog's inline error alert (Render's words)",
  },
  "organizations.invitePartial": {
    message: "Não foi possível enviar convites para: {emails}",
    description:
      "Invite dialog: some invites went out, these addresses' did not; {emails} is a comma-separated list (Render's words)",
  },
  "organizations.inviteAlreadyMembers": {
    message: "Esse(s) usuário(s) já é(são) membro(s) da sua organização.",
    description:
      "Org invite dialog: nothing went out because the addresses already belong to the org (Render's words)",
  },
  "organizations.inviteAlreadyInvited": {
    message:
      "Esse(s) usuário(s) já foi(foram) convidado(s) para a sua organização.",
    description:
      "Org invite dialog: nothing went out; some addresses already hold a pending invite (Render's words)",
  },
};

export default ptOrganizations;

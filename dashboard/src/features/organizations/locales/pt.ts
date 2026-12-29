const ptOrganizations: Record<string, string> = {
  "organizations.switcherOrganization": "Organização",
  "organizations.navLabel": "Páginas da organização",
  "organizations.navWorkspaces": "Workspaces",
  "organizations.navMembers": "Membros",
  "organizations.navSettings": "Configurações",
  "organizations.untitled": "Organização",
  "organizations.workspacesTitle": "Workspaces da organização",
  "organizations.membersTitle": "Membros da organização",
  "organizations.settingsTitle": "Configurações da organização",
  "organizations.workspacesDescription":
    "Uma organização comporta workspaces ilimitados, cada um no plano da organização, sem custo adicional.",
  "organizations.membersDescription":
    "Proprietários gerenciam a organização, membros entram nos workspaces dela e convidados acessam um único workspace.",
  "organizations.settingsDescription":
    "O nome da organização e o log de auditoria dela.",
  "organizations.roleOwner": "Proprietário",
  "organizations.roleMember": "Membro",
  "organizations.roleGuest": "Convidado",
  "organizations.notFoundTitle": "Organização não encontrada",
  "organizations.notFoundBody":
    "Ela não existe ou você não é um dos membros dela.",
  "organizations.errorTitle": "Não foi possível carregar a organização",
  "organizations.errorBody": "Tente novamente em instantes.",

  "organizations.workspacesCardTitle": "Workspaces",
  "organizations.workspacesCardDescription":
    "Qualquer membro pode entrar em um workspace público. Um workspace só por convite exige o convite de um dos administradores dele.",
  "organizations.colWorkspace": "Workspace",
  "organizations.colPrivacy": "Privacidade",
  "organizations.primary": "Principal",
  "organizations.workspacesEmptyTitle": "Nenhum workspace para mostrar",
  "organizations.workspacesEmptyBody":
    "Os workspaces que você pode ver nesta organização aparecem aqui.",
  "organizations.open": "Abrir",
  "organizations.join": "Entrar",
  "organizations.joinAsAdmin": "Entrar como administrador",
  "organizations.joined": "Você entrou em {workspace}.",
  "organizations.joinedAsAdmin": "Agora você é administrador de {workspace}.",
  "organizations.joinFailed": "Não foi possível entrar em {workspace}.",
  "organizations.newWorkspace": "Novo workspace",
  "organizations.createDescription":
    "Você será o primeiro administrador e poderá começar a criar serviços na hora.",
  "organizations.fieldName": "Nome",
  "organizations.fieldOrganization": "Organização",
  "organizations.fieldPrivacy": "Privacidade",
  "organizations.planIncluded": "Incluído no plano da sua organização",
  "organizations.planIncludedDetail": "Plano {plan}, sem custo adicional",
  "organizations.createSubmit": "Criar workspace",
  "organizations.createOwnerOnlyTitle":
    "Somente proprietários podem criar workspaces",
  "organizations.createOwnerOnlyBody":
    "Peça a um proprietário da organização para criar um workspace nesta organização.",
  "organizations.backToWorkspaces": "Voltar para Workspaces",
  "organizations.cancel": "Cancelar",
  "organizations.workspaceCreated": "{workspace} foi criado.",
  "organizations.createFailed": "Não foi possível criar o workspace.",

  "organizations.membersCardTitle": "Membros",
  "organizations.membersCardDescription":
    "Todas as pessoas da organização e a função de cada uma nela. As funções de workspace são definidas em cada workspace.",
  "organizations.colMemberEmail": "E-mail do membro",
  "organizations.colWorkspaces": "Workspaces",
  "organizations.removeTitle": "Remover este membro?",
  "organizations.removed": "{identity} foi removido desta organização.",
  "organizations.removeFailed":
    "Não foi possível remover {identity} desta organização. Tentar novamente?",
  "organizations.roleChanged": "Agora {identity} é {role}.",
  "organizations.roleChangeFailed": "Não foi possível alterar a função.",
  "organizations.membersForbiddenTitle": "Convidados não veem os membros",
  "organizations.membersForbiddenBody":
    "Só proprietários e membros da organização podem ver quem faz parte dela.",
  "organizations.membersErrorTitle": "Não foi possível carregar os membros",
  "organizations.invite": "Convidar",
  "organizations.inviteTitle": "Convidar membros da equipe para {organization}",
  "organizations.inviteDescription": "Convites pendentes expiram em 7 dias.",
  "organizations.fieldEmail": "Endereço de e-mail",
  "organizations.fieldEmailInvalid": "Informe um endereço de e-mail válido",
  "organizations.inviteSubmit": "Enviar convite",
  "organizations.inviteFailed":
    "Desculpe. Não foi possível enviar esse(s) convite(s). Tentar novamente?",
  "organizations.pendingTitle": "Convites pendentes",
  "organizations.colEmail": "E-mail",

  "organizations.nameTitle": "Nome da organização",
  "organizations.nameDescription":
    "Aparece no menu de workspaces para todas as pessoas da organização.",
  "organizations.nameSaved": "A organização agora se chama {name}.",
  "organizations.renameFailed": "Não foi possível renomear a organização.",
  "organizations.nameOwnerOnly":
    "Só proprietários podem renomear a organização.",
  "organizations.nameEdit": "Editar o nome da organização",
  "organizations.auditTitle": "Logs de auditoria",
  "organizations.auditDescription":
    "Exporte como CSV os eventos da própria organização, como membros, workspaces e configurações. Eles não estão no log de nenhum workspace, e cada exportação cobre no máximo {days} dias.",

  "organizations.errorNotFound":
    "Esta organização não existe ou você não é um dos membros dela.",
  "organizations.errorForbidden":
    "Você não tem permissão para fazer isso nesta organização.",
  "organizations.errorLastOwner":
    "Uma organização precisa de pelo menos um proprietário. Torne outra pessoa proprietária primeiro.",
  "organizations.errorMemberLastAdmin":
    "Essa pessoa é a última administradora de {workspace}. Torne outra pessoa administradora primeiro.",
  "organizations.errorAlreadyMember": "Essa pessoa já está na organização.",
  "organizations.errorGuestSingleWorkspace":
    "Um convidado pertence a um único workspace da organização. Torne essa pessoa membro para dar acesso a mais.",
  "organizations.errorOwnRole":
    "Você não pode alterar a sua própria função na organização. Peça a outro proprietário para alterá-la.",
  "organizations.errorRemoveSelf":
    "Você não pode remover a si mesmo da organização.",
  "organizations.errorInvalidPrivacy": "Escolha Público ou Só por convite.",
  "organizations.securityTitle": "Segurança",
  "organizations.securityDescription":
    "Configure medidas de segurança adicionais para todos os membros desta organização.",
  "organizations.securityOwnerOnly":
    "Só proprietários podem alterar estas configurações.",
  "organizations.securityEdit": "Editar",
  "organizations.securitySave": "Salvar",
  "organizations.loginMethodTitle": "Exigir método de login",
  "organizations.loginMethodDescription":
    "Exija que os membros façam login usando um dos métodos selecionados.",
  "organizations.loginMethodsLabel": "Métodos de login",
  "organizations.loginMethodOptionPassword": "E-mail e senha",
  "organizations.loginMethodOptionGoogle": "Entrar com Google",
  "organizations.loginMethodLabelNone": "qualquer método de login ativado",
  "organizations.loginMethodLabelPassword": "e-mail e senha",
  "organizations.loginMethodLabelGoogle": "Google",
  "organizations.loginMethodLabelPasswordGoogle": "senha ou Google",
  "organizations.loginMethodRequireTitle": "Exigir login com {label}",
  "organizations.loginMethodRequireImpact":
    "Exigir login com {label} fará com que alguns membros percam o acesso à sua organização.",
  "organizations.loginMethodRequireImpactKeys":
    "As chaves de API deles também serão desativadas, interrompendo os serviços que dependem delas.",
  "organizations.loginMethodRequireNoImpact":
    "Os membros da sua organização precisarão entrar com {label}.",
  "organizations.loginMethodImpactSummary": "Resumo",
  "organizations.loginMethodImpactMembersTab": "Membros ({total})",
  "organizations.loginMethodImpactApiKeysTab": "Chaves de API ({total})",
  "organizations.loginMethodImpactSshKeysTab": "Chaves SSH ({total})",
  "organizations.loginMethodImpactHeading":
    "Impacto de exigir login com {label}",
  "organizations.loginMethodImpactReauth":
    "Os membros precisarão se autenticar novamente com SSO",
  "organizations.loginMethodImpactApiKeys":
    "As chaves de API serão <critical>desativadas</critical>",
  "organizations.loginMethodImpactSshKeys":
    "As chaves SSH serão <critical>desativadas</critical>",
  "organizations.loginMethodImpactKeysWarning":
    "As chamadas de API que usam essas chaves de API falharão enquanto elas estiverem desativadas.",
  "organizations.loginMethodImpactMembersIntro":
    "Esses membros precisarão se autenticar novamente com SSO para acessar a sua organização e os recursos dela.",
  "organizations.loginMethodImpactApiKeysIntro":
    "Essas chaves de API ficarão <critical>desativadas</critical> até que o dono se autentique novamente com SSO.",
  "organizations.loginMethodImpactSshKeysIntro":
    "Essas chaves SSH ficarão <critical>desativadas</critical> até que o dono entre com um método exigido e as adicione novamente.",
  "organizations.loginMethodImpactColEmail": "E-mail",
  "organizations.loginMethodImpactColApiKeyOwner": "Dono da chave de API",
  "organizations.loginMethodImpactColSshKeyOwner": "Dono da chave SSH",
  "organizations.loginMethodImpactColLastUsed": "Último uso",
  "organizations.loginMethodImpactColKeyName": "Nome",
  "organizations.sudoPrompt": "Digite {phrase} abaixo para confirmar.",
  "organizations.loginMethodAllowAnyTitle": "Permitir qualquer método de login",
  "organizations.loginMethodAllowAnyBody":
    "Os membros da sua organização não precisarão mais entrar com {label}.",
  "organizations.securityCloseModal": "Fechar caixa de diálogo",
  "organizations.loginMethodSignInTitle": "Entrar com {label}",
  "organizations.loginMethodSignInBody":
    "Você só pode exigir o login único da sua organização depois de entrar com {label}.",
  "organizations.loginMethodRequiredToast":
    "O login com {label} agora é exigido.",
  "organizations.loginMethodNoLongerRequiredToast":
    "O login com {label} não é mais exigido.",
  "organizations.loginMethodError":
    "Não conseguimos atualizar o método de autenticação exigido para a sua organização. Tentar novamente?",
  "organizations.loginMethodErrorOwnerNotSignedIn":
    "Entre com {label} antes de exigir esse login nesta organização, ou você ficaria sem acesso.",
  "organizations.loginMethodErrorUnavailable":
    "A exigência de método de login não está disponível: esta instalação não consegue verificar como os membros entram.",
  "organizations.loginMethodErrorPlan":
    "O plano da sua organização não inclui a exigência de método de login.",
  "organizations.twoFactorTitle": "Exigir autenticação em duas etapas (2FA)",
  "organizations.twoFactorDescription":
    "Escolha se os membros precisam fazer login com uma segunda forma de autenticação.",
  "organizations.twoFactorSelectLabel": "Exigir autenticação em duas etapas",
  "organizations.twoFactorSelectPlaceholder": "Selecione uma opção",
  "organizations.twoFactorChoiceNone": "Não exigir 2FA",
  "organizations.twoFactorChoiceEveryone": "Exigir 2FA para todos os usuários",
  "organizations.twoFactorEnforceTitle": "Exigir autenticação em duas etapas",
  "organizations.twoFactorEnforceBody":
    "Os membros perderão o acesso à sua organização e aos recursos dela até ativarem a autenticação em duas etapas.",
  "organizations.twoFactorNeededTitle":
    "Você não ativou a autenticação em duas etapas",
  "organizations.twoFactorNeededBody":
    "Você só pode exigir a autenticação em duas etapas da sua organização depois de ativá-la para você.",
  "organizations.twoFactorEnforcedToast":
    "A autenticação em duas etapas agora é exigida.",
  "organizations.twoFactorAllowedToast":
    "Agora é permitido entrar sem autenticação em duas etapas.",
  "organizations.twoFactorError":
    "Não conseguimos atualizar as configurações de autenticação em duas etapas da sua organização. Tentar novamente?",
  "organizations.auditNoPermission":
    "Você não tem permissão para realizar esta ação.",
  "organizations.auditKeysTitle": "Chaves de API dos logs de auditoria",
  "organizations.auditKeysDescription":
    "Crie chaves de API com acesso somente leitura a todos os logs de auditoria desta organização e de seus workspaces.",
  "organizations.auditKeysCreate": "Criar chave de API",
  "organizations.auditKeysNoPermission":
    "Você não tem permissão para gerenciar as chaves de API desta organização.",
  "organizations.auditKeysLoading": "Carregando chaves de API…",
  "organizations.auditKeysLoadFailed":
    "Não foi possível carregar as chaves de API da sua organização.",
  "organizations.auditKeysRetry": "Tentar novamente",
  "organizations.auditKeysEmpty": "Nenhuma chave de API emitida.",
  "organizations.auditKeysColName": "Nome",
  "organizations.auditKeysColKey": "Chave",
  "organizations.auditKeysColCreated": "Criada",
  "organizations.auditKeysColLastUsed": "Último uso",
  "organizations.auditKeysNeverUsed": "Nunca",
  "organizations.auditKeysActions": "Ações de {label}",
  "organizations.auditKeysRevoke": "Revogar",
  "organizations.auditKeysRevokeTitle": "Revogar chave de API",
  "organizations.auditKeysRevokeBody":
    "“{label}” não poderá mais acessar os logs de auditoria da sua organização.",
  "organizations.auditKeysRevokeCancel": "Cancelar",
  "organizations.auditKeysRevokeConfirm": "Revogar chave de API",
  "organizations.auditKeysRevokeFailed":
    "Não foi possível revogar sua chave de API. Tente novamente.",
  "organizations.auditKeysCreateTitle": "Criar uma chave de API",
  "organizations.auditKeysCreatedTitle": "Chave de API criada",
  "organizations.auditKeysCreateHint":
    "Dê à sua chave de API um nome único, como “agent” ou “laptop”.",
  "organizations.auditKeysNameLabel": "Nome da chave de API",
  "organizations.auditKeysNamePlaceholder": "nome",
  "organizations.auditKeysGenerate": "Gerar chave de API",
  "organizations.auditKeysClose": "Fechar",
  "organizations.auditKeysDone": "Concluir",
  "organizations.auditKeysSaveNow":
    "Salve esta chave de API agora. Você não poderá vê-la novamente.",
  "organizations.auditKeysKeyLabel": "Chave de API",
  "organizations.auditKeysCopy": "Copiar chave de API",
  "organizations.auditKeysCopied": "Copiada",
  "organizations.auditKeysCopyFailed": "Não foi possível copiar a chave.",
  "organizations.auditKeysCreateFailed":
    "Não foi possível criar sua chave de API. Tente novamente.",
  "organizations.auditKeysTooMany":
    "Você criou chaves demais. Tente novamente mais tarde.",
  "organizations.memberActions": "Ações de {identity}",
  "organizations.viewDetails": "Ver detalhes",
  "organizations.removeMemberItem": "Remover membro",
  "organizations.membersTab": "Membros",
  "organizations.colInviteExpiry": "Expiração do convite",
  "organizations.inviteActions": "Ações de {email}",
  "organizations.cancelInvite": "Cancelar convite",
  "organizations.cancelInviteTitle": "Cancelar convite?",
  "organizations.cancelInviteBody":
    "Se você cancelar o convite enviado para <b>{email}</b>, essa pessoa não poderá mais entrar na sua organização.",
  "organizations.inviteCanceled": "Convite para {email} cancelado.",
  "organizations.cancelInviteFailed":
    "Não foi possível cancelar o convite para {email}. Tentar novamente?",
  "organizations.promoteItem": "Promover a proprietário",
  "organizations.demoteItem": "Remover como proprietário",
  "organizations.makeGuestItem": "Tornar convidado",
  "organizations.makeMemberItem": "Tornar membro",
  "organizations.promoteTitle": "Promover este membro?",
  "organizations.promoteDescription":
    "Confirme que você quer promover <who>{identity}</who>",
  "organizations.promoteBody":
    "Promover <b>{identity}</b> a <b>Proprietário</b> dará acesso a informações confidenciais da organização.",
  "organizations.promoteConfirm": "Promover a Proprietário",
  "organizations.promoted": "{identity} foi promovido a Proprietário.",
  "organizations.promoteFailed":
    "Não foi possível promover {identity} a Proprietário. Tentar novamente?",
  "organizations.demoted": "{identity} não é mais Proprietário.",
  "organizations.demoteFailed":
    "Não foi possível remover {identity} como Proprietário. Tentar novamente?",
  "organizations.removeDescription":
    "Confirme que você quer remover <who>{identity}</who>",
  "organizations.removeBody":
    "Remover <b>{identity}</b> da sua organização também o removerá de todos os workspaces da organização:",
  "organizations.detailsOwner": "Proprietário",
  "organizations.detailsWorkspaces": "Workspaces",
  "organizations.detailsNoWorkspaces": "Nenhum workspace",
  "organizations.detailsNoWorkspacesBody":
    "Este membro ainda não foi convidado para nenhum workspace.",
  "organizations.detailsLoginStatus": "Status de login e autenticação",
  "organizations.detailsLoginStatusLoading": "Carregando o status de login…",
  "organizations.loginMethodPassword": "Senha",
  "organizations.loginSignedIn": "Fez login",
  "organizations.loginNotSignedIn": "Não fez login",
  "organizations.loginTwoFactor": "Autenticação de dois fatores",
  "organizations.loginTwoFactorEnabled": "Ativada",
  "organizations.loginTwoFactorNotEnabled": "Não ativada",
  "organizations.detailsClose": "Fechar",
  "organizations.fieldEmailPlaceholder": "sara@example.com, tom@example.com, …",
  "organizations.fieldEmailRequired": "Informe um endereço de e-mail",
  "organizations.inviteSent": "Seus convites estão a caminho!",
  "organizations.inviteErrorTitle": "Ocorreu um erro.",
  "organizations.invitePartial":
    "Não foi possível enviar convites para: {emails}",
  "organizations.inviteAlreadyMembers":
    "Esse(s) usuário(s) já é(são) membro(s) da sua organização.",
  "organizations.inviteAlreadyInvited":
    "Esse(s) usuário(s) já foi(foram) convidado(s) para a sua organização.",
};

export default ptOrganizations;

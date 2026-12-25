const ptTeam: Record<string, string> = {
  "team.title": "Equipe",
  "team.description":
    "As pessoas deste workspace e o que elas podem fazer. Convide colegas por e-mail e atribua uma função; as funções são aplicadas em todos os recursos.",
  "team.searchLabel": "Buscar membros",
  "team.searchPlaceholder": "Buscar membros",
  "team.emptyTitle": "Ainda não há membros",
  "team.emptyBody": "Convide alguém para começar a colaborar neste workspace.",
  "team.noMatchesTitle": "Nenhum resultado correspondente",
  "team.colMember": "E-mail do membro",
  "team.colRole": "Função",
  "team.invite": "Convidar",
  "team.inviteTitle": "Convidar membros da equipe",
  "team.inviteDescription": "Convites pendentes expiram em 7 dias.",
  "team.fieldEmail": "Endereço de e-mail",
  "team.fieldEmailPlaceholder": "sara@example.com, tom@example.com, …",
  "team.fieldEmailInvalid": "Informe um endereço de e-mail válido",
  "team.fieldRole": "Função",
  "team.inviteCancel": "Cancelar",
  "team.inviteSubmit": "Enviar convite",
  "team.inviteErrorPlanTitle": "Seu plano não comporta este convite",
  "team.inviteErrorPlanCta": "Alterar plano",
  "team.inviteErrorPlanLimitRole":
    "O plano {plan} não oferece esta função. Faça upgrade para acessar todas as funções.",
  "team.roleFor": "Função de {identity}",
  "team.removeTitle": "Remover membro da equipe?",
  "team.removeSuccess": "{identity} foi removido de {workspace}.",
  "team.removeError":
    "Desculpe. Não foi possível remover este membro da equipe. Tentar novamente?",
  "team.lastAdminError":
    "Um workspace deve manter pelo menos um administrador.",
  "team.roleChangeTitleSelf": "Alterar sua função para <b>{role}</b>",
  "team.roleChangeTitleMember":
    "Alterar a função deste membro para <b>{role}</b>",
  "team.roleChangeToAdminSelf":
    "Com a função de <a>administrador</a>, você terá acesso a informações confidenciais do workspace.",
  "team.roleChangeToAdminMember":
    "Com a função de <a>administrador</a>, este membro terá acesso a informações confidenciais do workspace.",
  "team.roleChangeDemoteSelf":
    "Você não poderá mais acessar informações confidenciais do workspace como <a>{role}</a>.",
  "team.roleChangeNoUndo": "Você não poderá desfazer esta ação.",
  "team.roleChangeConfirm": "Atualizar",
  "team.lastAdminTitle": "Workspaces precisam ter pelo menos um administrador",
  "team.lastAdminRoleBody":
    "Para alterar sua função, primeiro atribua a função de <b>administrador</b> a outro membro.",
  "team.roleChangedSelf": "Sua função agora é {role}.",
  "team.roleChangedMember":
    "{identity} agora tem a função de {role} em {workspace}.",
  "team.roleChangeErrorSelf":
    "Desculpe. Não conseguimos atualizar sua função. Tentar novamente?",
  "team.roleChangeErrorMember":
    "Desculpe. Não conseguimos atualizar a função deste membro. Tentar novamente?",
  "team.roleLower.VIEWER": "visualizador",
  "team.roleLower.CONTRIBUTOR": "colaborador",
  "team.roleLower.DEVELOPER": "desenvolvedor",
  "team.roleLower.ADMIN": "administrador",
  "team.roleLower.BILLING": "faturamento",
  "team.roleWithArticle.VIEWER": "visualizador",
  "team.roleWithArticle.CONTRIBUTOR": "colaborador",
  "team.roleWithArticle.DEVELOPER": "desenvolvedor",
  "team.roleWithArticle.ADMIN": "administrador",
  "team.roleWithArticle.BILLING": "faturamento",
  "team.resendInvite": "Reenviar convite",
  "team.resendInviteSuccess": "Convite reenviado para {email}",
  "team.resendInviteError": "Não foi possível reenviar esse convite",
  "team.seatUsage": "{used} de {limit} vagas",
  "team.seatCount_one": "{count} vaga usada",
  "team.seatCount_many": "{count} de vagas usadas",
  "team.seatCount_other": "{count} vagas usadas",
  "team.mfaEnabled": "2FA",
  "team.leaveTitle": "Sair do workspace?",
  "team.leaveAction": "Sair do workspace",
  "team.leaveError":
    "Desculpe. Não foi possível remover você deste workspace. Tentar novamente?",
  "team.you": "Você",
  "team.mfaEnabledTooltip": "Autenticação de dois fatores ativada",
  "team.identityUnresolved": "Não resolvida",
  "team.identityUnresolvedTooltip":
    "Não foi possível consultar a conta deste membro. Ele continua ocupando uma vaga até que um administrador o remova.",
  "team.inviteAcceptedAlready": "Esse convite já foi usado",
  "team.inviteAcceptExpired": "Esse convite expirou — peça um novo",
  "team.inviteAcceptError": "Não foi possível aceitar esse convite",
  "team.errorTitle": "Não foi possível carregar a equipe",
  "team.errorBody":
    "Algo deu errado ao carregar os membros deste workspace. Tente novamente.",
  "team.role.VIEWER": "Visualizador",
  "team.role.CONTRIBUTOR": "Colaborador",
  "team.role.DEVELOPER": "Desenvolvedor",
  "team.role.ADMIN": "Administrador",
  "team.role.BILLING": "Faturamento",
  "team.twoFactorRequiredNotEnabled": "2FA exigida, não ativada",
  "team.twoFactorRequiredNotEnabledTooltip":
    "Este workspace exige autenticação em duas etapas. Este membro não pode acessá-lo até ativar a 2FA.",
  "team.fieldEmailRequired": "Informe um endereço de e-mail",
  "team.inviteSent": "Seus convites estão a caminho!",
  "team.inviteErrorTitle": "Ocorreu um erro.",
  "team.invitePartial": "Não foi possível enviar convites para: {emails}",
  "team.inviteFailed":
    "Desculpe. Não foi possível enviar esse(s) convite(s). Tentar novamente?",
  "team.inviteAlreadyMembers":
    "Esse(s) usuário(s) já faz(em) parte do workspace.",
  "team.hobbyWall":
    "Colabore com membros de equipe ilimitados fazendo upgrade para o plano {plan}.",
  "team.inviteSeatLimit":
    "Limite de vagas do workspace excedido. Faça upgrade ou remova um endereço de e-mail.",
  "team.invitePaymentInfo":
    "Adicione as informações de pagamento desta equipe antes de convidar membros.",
  "team.youSuffix": "(você)",
  "team.rowActions": "Ações para {identity}",
  "team.pendingInvite": "Convite pendente",
  "team.inviteExpires": "Expira {when}",
  "team.inviteExpired": "Expirou {when}",
  "team.resetSearch": "Redefinir busca",
  "team.inviteSearched": "Convidar {email}",
  "team.removeAction": "Remover membro da equipe",
  "team.cancelInviteAction": "Cancelar convite",
  "team.cancelInviteTitle": "Cancelar convite?",
  "team.cancelInviteBody":
    "Se você cancelar o convite, <b>{email}</b> não poderá mais entrar no seu workspace.",
  "team.cancelInviteSuccess":
    "O convite para {email} entrar em {workspace} foi cancelado.",
  "team.cancelInviteError":
    "Desculpe. Não foi possível cancelar este convite. Tentar novamente?",
  "team.leaveBody": "Você perderá o acesso aos recursos deste workspace.",
  "team.leaveSuccess": "Você saiu de {workspace}.",
  "team.removeBody":
    "Este membro perderá o acesso aos recursos deste workspace.",
  "team.removeKeysBody":
    "Atualize todos os serviços ou fluxos de trabalho que dependam das credenciais do Git ou das chaves de API de <b>{identity}</b>.",
  "team.lastAdminLeaveBody":
    "Para sair do workspace, primeiro atribua a função de <b>administrador</b> a outro membro.",
  "team.fieldRoleHelp": "Saiba mais sobre as <a>funções de membro</a>.",
  "team.roleDescription.VIEWER":
    "Tem acesso somente leitura aos recursos do workspace",
  "team.roleDescription.CONTRIBUTOR":
    "Tem acesso de gerenciamento limitado aos recursos existentes",
  "team.roleDescription.DEVELOPER":
    "Tem acesso total aos recursos do workspace (exceto em ambientes protegidos)",
  "team.roleDescription.ADMIN":
    "Tem acesso total a todos os recursos, configurações e faturamento do workspace",
  "team.roleDescription.BILLING":
    "Gerencia o faturamento e os dados de pagamento do workspace",
};

export default ptTeam;

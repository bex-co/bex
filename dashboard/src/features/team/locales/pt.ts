import type { TranslationEntry } from "@/i18n";

const ptTeam: Record<string, TranslationEntry> = {
  "team.title": {
    message: "Equipe",
    description: "Settings Team section card title",
  },
  "team.description": {
    message:
      "As pessoas deste workspace e o que elas podem fazer. Convide colegas por e-mail e atribua uma função; as funções são aplicadas em todos os recursos.",
    description: "Settings Team section card description",
  },
  "team.searchLabel": {
    message: "Buscar membros",
    description:
      "Accessible label for the member search field over the Team and org Members tables",
  },
  "team.searchPlaceholder": {
    message: "Buscar membros",
    description:
      "Placeholder for the member search field over the Team and org Members tables (Render's words)",
  },
  "team.emptyTitle": {
    message: "Ainda não há membros",
    description: "Accepted-member table empty-state title",
  },
  "team.emptyBody": {
    message: "Convide alguém para começar a colaborar neste workspace.",
    description: "Accepted-member table empty-state description",
  },
  "team.noMatchesTitle": {
    message: "Nenhum resultado correspondente",
    description:
      "Team or org Members table: the search matches no row (Render's words)",
  },
  "team.colMember": {
    message: "E-mail do membro",
    description:
      "Team table column header — the member's or invite's email (Render's words)",
  },
  "team.colRole": {
    message: "Função",
    description: "Team table column header — the member's role",
  },
  "team.invite": {
    message: "Convidar",
    description: "Button that opens the invite dialog",
  },
  "team.inviteTitle": {
    message: "Convidar membros da equipe",
    description: "Invite dialog title (Render's words)",
  },
  "team.inviteDescription": {
    message: "Convites pendentes expiram em 7 dias.",
    description:
      "Invite dialog description: how long a pending invite lasts (Render's words)",
  },
  "team.fieldEmail": {
    message: "Endereço de e-mail",
    description: "Invite dialog email field label",
  },
  "team.fieldEmailPlaceholder": {
    message: "sara@example.com, tom@example.com, …",
    description:
      "Invite dialog email field placeholder: several addresses, comma-separated (Render's words)",
  },
  "team.fieldEmailInvalid": {
    message: "Informe um endereço de e-mail válido",
    description:
      "Invite dialog: an entered address is malformed (Render's words)",
  },
  "team.fieldRole": {
    message: "Função",
    description: "Invite dialog role field label",
  },
  "team.inviteCancel": {
    message: "Cancelar",
    description: "Invite dialog cancel button",
  },
  "team.inviteSubmit": {
    message: "Enviar convite",
    description: "Invite dialog submit button",
  },
  "team.inviteErrorPlanTitle": {
    message: "Seu plano não comporta este convite",
    description:
      "Title of the inline alert when the workspace plan's member cap or role set blocks an invite",
  },
  "team.inviteErrorPlanCta": {
    message: "Alterar plano",
    description:
      "Link from the blocked-invite alert to the workspace settings plan section",
  },
  "team.inviteErrorPlanLimitRole": {
    message:
      "O plano {plan} não oferece esta função. Faça upgrade para acessar todas as funções.",
    description:
      "Plan role-gate refusal in the invite dialog — shown when the chosen role isn't available on the current plan",
  },
  "team.roleFor": {
    message: "Função de {identity}",
    description:
      "Accessible name of a member row's role picker, naming the member (w4/150)",
  },
  "team.removeTitle": {
    message: "Remover membro da equipe?",
    description: "Title of Render's dialog removing another member",
  },
  "team.removeSuccess": {
    message: "{identity} foi removido de {workspace}.",
    description: "Toast after another member is removed (Render's words)",
  },
  "team.removeError": {
    message:
      "Desculpe. Não foi possível remover este membro da equipe. Tentar novamente?",
    description:
      "Remove dialog: the removal failed without a server reason (Render's words)",
  },
  "team.lastAdminError": {
    message: "Um workspace deve manter pelo menos um administrador.",
    description: "Toast when the last-admin guard refuses a demote/remove",
  },
  "team.roleChangeTitleSelf": {
    message: "Alterar sua função para <b>{role}</b>",
    description:
      "Title of Render's role dialog on the caller's own row; <b> marks the role",
  },
  "team.roleChangeTitleMember": {
    message: "Alterar a função deste membro para <b>{role}</b>",
    description:
      "Title of Render's role dialog promoting another member; <b> marks the role",
  },
  "team.roleChangeToAdminSelf": {
    message:
      "Com a função de <a>administrador</a>, você terá acesso a informações confidenciais do workspace.",
    description:
      "Role dialog body when the caller would become Admin; <a> links the role to the members docs",
  },
  "team.roleChangeToAdminMember": {
    message:
      "Com a função de <a>administrador</a>, este membro terá acesso a informações confidenciais do workspace.",
    description:
      "Role dialog body when another member would become Admin; <a> links the role to the members docs",
  },
  "team.roleChangeDemoteSelf": {
    message:
      "Você não poderá mais acessar informações confidenciais do workspace como <a>{role}</a>.",
    description:
      "Role dialog body when the caller steps down; {role} is the role with its article; <a> links it to the members docs",
  },
  "team.roleChangeNoUndo": {
    message: "Você não poderá desfazer esta ação.",
    description: "Bold warning in the role dialog when the caller steps down",
  },
  "team.roleChangeConfirm": {
    message: "Atualizar",
    description: "Confirm button of the role dialog",
  },
  "team.lastAdminTitle": {
    message: "Workspaces precisam ter pelo menos um administrador",
    description:
      "Title of Render's dialog when the only Admin chooses another role",
  },
  "team.lastAdminRoleBody": {
    message:
      "Para alterar sua função, primeiro atribua a função de <b>administrador</b> a outro membro.",
    description: "Body of the last-admin dialog; <b> marks the role name",
  },
  "team.roleChangedSelf": {
    message: "Sua função agora é {role}.",
    description:
      "Toast after the caller changes their own role; {role} is the role in a sentence",
  },
  "team.roleChangedMember": {
    message: "{identity} agora tem a função de {role} em {workspace}.",
    description:
      "Toast after another member's role changes; {role} is the role with its article",
  },
  "team.roleChangeErrorSelf": {
    message:
      "Desculpe. Não conseguimos atualizar sua função. Tentar novamente?",
    description:
      "Toast when the caller's own role change fails without a server reason",
  },
  "team.roleChangeErrorMember": {
    message:
      "Desculpe. Não conseguimos atualizar a função deste membro. Tentar novamente?",
    description:
      "Toast when another member's role change fails without a server reason",
  },
  "team.roleLower.VIEWER": {
    message: "visualizador",
    description:
      "The VIEWER role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleLower.CONTRIBUTOR": {
    message: "colaborador",
    description:
      "The CONTRIBUTOR role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleLower.DEVELOPER": {
    message: "desenvolvedor",
    description:
      "The DEVELOPER role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleLower.ADMIN": {
    message: "administrador",
    description:
      "The ADMIN role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleLower.BILLING": {
    message: "faturamento",
    description:
      "The BILLING role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleWithArticle.VIEWER": {
    message: "visualizador",
    description:
      'The VIEWER role inside a sentence with its article, as in "as a developer"',
  },
  "team.roleWithArticle.CONTRIBUTOR": {
    message: "colaborador",
    description:
      'The CONTRIBUTOR role inside a sentence with its article, as in "as a developer"',
  },
  "team.roleWithArticle.DEVELOPER": {
    message: "desenvolvedor",
    description:
      'The DEVELOPER role inside a sentence with its article, as in "as a developer"',
  },
  "team.roleWithArticle.ADMIN": {
    message: "administrador",
    description:
      'The ADMIN role inside a sentence with its article, as in "as a developer"',
  },
  "team.roleWithArticle.BILLING": {
    message: "faturamento",
    description:
      'The BILLING role inside a sentence with its article, as in "as a developer"',
  },
  "team.resendInvite": {
    message: "Reenviar convite",
    description:
      "Pending invite row menu item: resend the invite (fresh email, refreshed expiry)",
  },
  "team.resendInviteSuccess": {
    message: "Convite reenviado para {email}",
    description: "Toast after a successful invite resend",
  },
  "team.resendInviteError": {
    message: "Não foi possível reenviar esse convite",
    description: "Toast after a failed invite resend",
  },
  "team.seatUsage": {
    message: "{used} de {limit} vagas",
    description:
      "Seat usage in the Team card title on a limited plan — accepted members plus pending invites over the plan cap",
  },
  "team.seatCount_one": {
    message: "{count} vaga usada",
    description:
      "Seat count in the Team card title on an unlimited plan (no cap to show, singular)",
  },
  "team.seatCount_many": {
    message: "{count} de vagas usadas",
    description:
      "Seat count in the Team card title on an unlimited plan (no cap to show, plural)",
  },
  "team.seatCount_other": {
    message: "{count} vagas usadas",
    description:
      "Seat count in the Team card title on an unlimited plan (no cap to show, plural)",
  },
  "team.mfaEnabled": {
    message: "2FA",
    description:
      "Badge on a member row whose account has a second factor enrolled",
  },
  "team.leaveTitle": {
    message: "Sair do workspace?",
    description:
      "Title of Render's dialog leaving the workspace from your own row",
  },
  "team.leaveAction": {
    message: "Sair do workspace",
    description:
      "Your own row's menu item and the Leave dialog's confirm button (Render's words)",
  },
  "team.leaveError": {
    message:
      "Desculpe. Não foi possível remover você deste workspace. Tentar novamente?",
    description:
      "Leave dialog: leaving failed without a server reason (Render's words)",
  },
  "team.you": {
    message: "Você",
    description: "Badge marking the caller's own row in the members table",
  },
  "team.mfaEnabledTooltip": {
    message: "Autenticação de dois fatores ativada",
    description: "Tooltip for the member-row 2FA badge",
  },
  "team.identityUnresolved": {
    message: "Não resolvida",
    description:
      "Badge on a member row whose Kratos identity lookup missed (w4/070)",
  },
  "team.identityUnresolvedTooltip": {
    message:
      "Não foi possível consultar a conta deste membro. Ele continua ocupando uma vaga até que um administrador o remova.",
    description: "Tooltip for the unresolved-identity member badge",
  },
  "team.inviteAcceptedAlready": {
    message: "Esse convite já foi usado",
    description: "Toast when an invite token was already redeemed",
  },
  "team.inviteAcceptExpired": {
    message: "Esse convite expirou — peça um novo",
    description: "Toast when an invite token is past its expiry",
  },
  "team.inviteAcceptError": {
    message: "Não foi possível aceitar esse convite",
    description: "Toast when redeeming an invite token fails",
  },
  "team.errorTitle": {
    message: "Não foi possível carregar a equipe",
    description: "Team panel generic error title",
  },
  "team.errorBody": {
    message:
      "Algo deu errado ao carregar os membros deste workspace. Tente novamente.",
    description: "Team panel generic error body",
  },
  "team.role.VIEWER": {
    message: "Visualizador",
    description: "Role label — read-only",
  },
  "team.role.CONTRIBUTOR": {
    message: "Colaborador",
    description: "Role label — works on resources, no sensitive fields",
  },
  "team.role.DEVELOPER": {
    message: "Desenvolvedor",
    description: "Role label — full resource access",
  },
  "team.role.ADMIN": {
    message: "Administrador",
    description: "Role label — full access incl. settings, members, billing",
  },
  "team.role.BILLING": {
    message: "Faturamento",
    description: "Role label — billing only",
  },
  "team.twoFactorRequiredNotEnabled": {
    message: "2FA exigida, não ativada",
    description:
      "Badge on a member row while the workspace requires 2FA and the member has none (w22/m402)",
  },
  "team.twoFactorRequiredNotEnabledTooltip": {
    message:
      "Este workspace exige autenticação em duas etapas. Este membro não pode acessá-lo até ativar a 2FA.",
    description: "Tooltip for the required-but-not-enabled member badge",
  },
  "team.fieldEmailRequired": {
    message: "Informe um endereço de e-mail",
    description:
      "Invite dialog: Send pressed with no address entered (Render's words)",
  },
  "team.inviteSent": {
    message: "Seus convites estão a caminho!",
    description: "Toast after every invite went out (Render's words)",
  },
  "team.inviteErrorTitle": {
    message: "Ocorreu um erro.",
    description:
      "Title of the inline error in the invite dialog and in the Cancel invite, Leave and Remove dialogs (Render's words)",
  },
  "team.invitePartial": {
    message: "Não foi possível enviar convites para: {emails}",
    description:
      "Invite dialog: some invites went out, these addresses' did not; {emails} is a comma-separated list (Render's words)",
  },
  "team.inviteFailed": {
    message:
      "Desculpe. Não foi possível enviar esse(s) convite(s). Tentar novamente?",
    description:
      "Invite dialog: nothing went out and the server gave no usable reason (Render's words)",
  },
  "team.inviteAlreadyMembers": {
    message: "Esse(s) usuário(s) já faz(em) parte do workspace.",
    description:
      "Invite dialog: nothing went out because the addresses already belong to the workspace (Render's words)",
  },
  "team.hobbyWall": {
    message:
      "Colabore com membros de equipe ilimitados fazendo upgrade para o plano {plan}.",
    description:
      "Footer of a Hobby workspace's Team card, beside the Pro badge and Upgrade, where Render hides Invite; {plan} is the Pro plan's name (Render's words, w10/081)",
  },
  "team.inviteSeatLimit": {
    message:
      "Limite de vagas do workspace excedido. Faça upgrade ou remova um endereço de e-mail.",
    description:
      "Invite dialog: the entered addresses outnumber the plan's seats left, or the server refused the invite at the seat cap (Render's words)",
  },
  "team.invitePaymentInfo": {
    message:
      "Adicione as informações de pagamento desta equipe antes de convidar membros.",
    description:
      "Invite dialog: bex-api refused the invite because the workspace needs payment info, a paid plan with no payment method (PAYMENT_REQUIRED) or billing enforcement (BILLING_ENFORCED) (Render's words, w10/071)",
  },
  "team.youSuffix": {
    message: "(você)",
    description:
      "Muted marker after the caller's own email in the Team table (Render's words)",
  },
  "team.rowActions": {
    message: "Ações para {identity}",
    description:
      "Accessible name of a Team row's menu button, naming the member or invite",
  },
  "team.pendingInvite": {
    message: "Convite pendente",
    description:
      "Badge on a pending invite's row in the Team table (Render's words)",
  },
  "team.inviteExpires": {
    message: "Expira {when}",
    description:
      "Pending invite badge tooltip; {when} is a relative time such as 'in 7 days' (Render's words)",
  },
  "team.inviteExpired": {
    message: "Expirou {when}",
    description:
      "Pending invite badge tooltip once the invite lapsed; {when} is a relative time such as '2 days ago' (Render's words)",
  },
  "team.resetSearch": {
    message: "Redefinir busca",
    description:
      "Link clearing a Team or org Members search that matched nothing (Render's words)",
  },
  "team.inviteSearched": {
    message: "Convidar {email}",
    description:
      "Link opening the invite dialog with the searched address when a Team search for a valid email matches nothing (Render's words)",
  },
  "team.removeAction": {
    message: "Remover membro da equipe",
    description:
      "Another member's row menu item and the Remove dialog's confirm button (Render's words)",
  },
  "team.cancelInviteAction": {
    message: "Cancelar convite",
    description:
      "Pending invite row menu item and the Cancel invite dialog's confirm button (Render's words)",
  },
  "team.cancelInviteTitle": {
    message: "Cancelar convite?",
    description: "Title of Render's dialog cancelling a pending invite",
  },
  "team.cancelInviteBody": {
    message:
      "Se você cancelar o convite, <b>{email}</b> não poderá mais entrar no seu workspace.",
    description:
      "Body of the Cancel invite dialog; <b> marks the invited email (Render's words)",
  },
  "team.cancelInviteSuccess": {
    message: "O convite para {email} entrar em {workspace} foi cancelado.",
    description: "Toast after a pending invite is cancelled (Render's words)",
  },
  "team.cancelInviteError": {
    message:
      "Desculpe. Não foi possível cancelar este convite. Tentar novamente?",
    description:
      "Cancel invite dialog: cancelling failed without a server reason (Render's words)",
  },
  "team.leaveBody": {
    message: "Você perderá o acesso aos recursos deste workspace.",
    description: "Body of the Leave workspace dialog (Render's words)",
  },
  "team.leaveSuccess": {
    message: "Você saiu de {workspace}.",
    description: "Toast after you leave a workspace (Render's words)",
  },
  "team.removeBody": {
    message: "Este membro perderá o acesso aos recursos deste workspace.",
    description: "Body of the Remove team member dialog (Render's words)",
  },
  "team.removeKeysBody": {
    message:
      "Atualize todos os serviços ou fluxos de trabalho que dependam das credenciais do Git ou das chaves de API de <b>{identity}</b>.",
    description:
      "Remove dialog: removal also ends the member's API keys here (w2/m163), so whatever uses them must be updated; <b> marks the member (Render's words)",
  },
  "team.lastAdminLeaveBody": {
    message:
      "Para sair do workspace, primeiro atribua a função de <b>administrador</b> a outro membro.",
    description:
      "Body of the last-admin dialog when the only Admin chooses Leave workspace; <b> marks the role name (Render's words)",
  },
  "team.fieldRoleHelp": {
    message: "Saiba mais sobre as <a>funções de membro</a>.",
    description:
      "Help under the invite dialog's role picker; <a> links to the members docs (Render's words)",
  },
  "team.roleDescription.VIEWER": {
    message: "Tem acesso somente leitura aos recursos do workspace",
    description:
      "The Viewer role's description under it in the role pickers (Render's words)",
  },
  "team.roleDescription.CONTRIBUTOR": {
    message: "Tem acesso de gerenciamento limitado aos recursos existentes",
    description:
      "The Contributor role's description under it in the role pickers (Render's words)",
  },
  "team.roleDescription.DEVELOPER": {
    message:
      "Tem acesso total aos recursos do workspace (exceto em ambientes protegidos)",
    description:
      "The Developer role's description under it in the role pickers (Render's words)",
  },
  "team.roleDescription.ADMIN": {
    message:
      "Tem acesso total a todos os recursos, configurações e faturamento do workspace",
    description:
      "The Admin role's description under it in the role pickers (Render's words)",
  },
  "team.roleDescription.BILLING": {
    message: "Gerencia o faturamento e os dados de pagamento do workspace",
    description:
      "The Billing role's description under it in the role pickers (Render's words)",
  },
};

export default ptTeam;

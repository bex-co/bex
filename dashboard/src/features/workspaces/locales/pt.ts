const ptWorkspaces: Record<string, string> = {
  "workspaces.idCopied": "ID do workspace copiado",
  "workspaces.idCopyFailed": "Não foi possível copiar o ID do workspace",
  "workspaces.switcherEmpty": "Selecione um workspace",
  "workspaces.switcherLabel": "Workspaces",
  "workspaces.switcherBilling": "Faturamento",
  "workspaces.switcherSettings": "Configurações do workspace",
  "workspaces.switcherNew": "+ Novo workspace",
  "workspaces.newTitle": "Novo workspace",
  "workspaces.planPickerLabel": "Plano",
  "workspaces.planHobbyName": "Hobby",
  "workspaces.planHobbyBilling": "$0/mês",
  "workspaces.planHobbyDescription": "Para indivíduos que estão começando.",
  "workspaces.planHobbyBulletMembers": "1 membro",
  "workspaces.planHobbyBulletServices": "Até 25 serviços",
  "workspaces.planHobbyBulletWorkspaces": "5 workspaces Hobby por usuário",
  "workspaces.planProName": "Pro",
  "workspaces.planProBilling": "$17,50/mês",
  "workspaces.planProDescription": "Para pequenas equipes que entregam juntas.",
  "workspaces.planProBulletMembers": "Membros ilimitados",
  "workspaces.planProBulletServices": "Serviços ilimitados",
  "workspaces.planScaleName": "Scale",
  "workspaces.planScaleBilling": "$349,30/mês por organização",
  "workspaces.planScaleDescription":
    "Para equipes em crescimento que precisam de funções extras.",
  "workspaces.planScaleBulletMembers": "Membros ilimitados",
  "workspaces.planScaleBulletServices": "Serviços ilimitados",
  "workspaces.planScaleBulletRoles":
    "Funções extras (Colaborador, Visualizador, Faturamento)",
  "workspaces.planEnterpriseName": "Enterprise",
  "workspaces.planEnterpriseBilling":
    "Condições personalizadas por organização",
  "workspaces.planEnterpriseDescription": "Limites e suporte personalizados.",
  "workspaces.planEnterpriseBulletLimits": "Limites personalizados",
  "workspaces.planEnterpriseBulletSupport": "Suporte personalizado",
  "workspaces.planSelect": "Selecionar plano",
  "workspaces.planSelected": "Plano selecionado",
  "workspaces.planUsageBillingNote":
    "O uso de serviços e datastores é cobrado separadamente por nível de recurso.",
  "workspaces.createTitle": "Criar um workspace",
  "workspaces.createDescription":
    "Escolha os detalhes, o contato de faturamento, o plano e a forma de pagamento.",
  "workspaces.detailsTitle": "Detalhes do workspace",
  "workspaces.billingEmail": "E-mail de faturamento",
  "workspaces.billingEmailHelp":
    "Os recibos e avisos de faturamento deste workspace são enviados para cá.",
  "workspaces.billingEmailHobbyHelp":
    "Em workspaces Hobby, o e-mail de faturamento é o e-mail da sua conta.",
  "workspaces.billingEmailError": "Informe um e-mail de faturamento válido.",
  "workspaces.fieldSlug": "Slug do workspace",
  "workspaces.fieldSlugHelp":
    "Uma chave única para a CLI e a API. Letras minúsculas, números e hifens, de 1 a 30 caracteres.",
  "workspaces.fieldSlugError":
    "Somente letras minúsculas, números e hifens, de 1 a 30 caracteres, sem hífen no início nem no fim.",
  "workspaces.paymentTitle": "Forma de pagamento",
  "workspaces.paymentDescription":
    "O faturamento é exclusivo de cada workspace. Esta forma de pagamento pertence somente ao novo workspace.",
  "workspaces.paymentRequired":
    "Uma forma de pagamento é obrigatória para este workspace.",
  "workspaces.paymentOptional":
    "Adicione uma forma de pagamento agora ou continue sem uma.",
  "workspaces.paymentSelfHosted":
    "A cobrança de pagamentos está desativada nesta instalação auto-hospedada.",
  "workspaces.paymentAdd": "Adicionar forma de pagamento",
  "workspaces.paymentSave": "Salvar forma de pagamento",
  "workspaces.paymentAdded":
    "Forma de pagamento verificada para este workspace.",
  "workspaces.paymentError":
    "Não foi possível verificar essa forma de pagamento. Tente novamente.",
  "workspaces.fieldName": "Nome",
  "workspaces.fieldDisplayNamePlaceholder": "ex.: Acme Staging",
  "workspaces.fieldNamePlaceholder": "ex.: acme-staging",
  "workspaces.fieldNameError":
    "Informe um nome de 1 a 100 caracteres, sem quebras de linha.",
  "workspaces.fieldPlan": "Plano",
  "workspaces.createErrorTitle": "Não foi possível criar o workspace",
  "workspaces.createCancel": "Cancelar",
  "workspaces.createCancelError":
    "Não foi possível cancelar a criação do workspace. Tente novamente.",
  "workspaces.createSubmit": "Criar workspace",
  "workspaces.createSuccess": "{name} criado",
  "workspaces.createError": "Não foi possível criar o workspace",
  "workspaces.creationLoadError":
    "Não foi possível carregar a configuração do workspace. Atualize a página para tentar novamente.",
  "workspaces.settingsTitle": "Configurações do workspace",
  "workspaces.settingsDescription":
    "Renomeie este workspace ou revise o plano e os metadados dele.",
  "workspaces.settingsEmpty": "Nenhum workspace selecionado.",
  "workspaces.settingsNavigation": "Seções de configurações",
  "workspaces.fieldEmail": "E-mail",
  "workspaces.fieldEmailHelp":
    "Endereço de e-mail para novidades do workspace, como notificações do sistema.",
  "workspaces.fieldEmailVerified":
    "Os avisos são enviados apenas a um endereço verificado por um membro do workspace.",
  "workspaces.emailNoPermission":
    "Somente administradores do workspace podem alterar o e-mail dele.",
  "workspaces.emailSaved": "O e-mail do workspace agora é {email}",
  "workspaces.emailError": "Não foi possível atualizar o e-mail do workspace",
  "workspaces.emailUnreadable":
    "Não foi possível carregar o e-mail do workspace.",
  "workspaces.renameSubmit": "Salvar",
  "workspaces.renameErrorTitle": "Não foi possível renomear o workspace",
  "workspaces.renameSuccess": "Renomeado para {name}",
  "workspaces.renameError": "Não foi possível renomear o workspace",
  "workspaces.fieldId": "ID do workspace",
  "workspaces.fieldCreatedAt": "Criado em",
  "workspaces.dangerZoneTitle": "Zona de perigo",
  "workspaces.dangerZoneDescription":
    "Isso excluirá todos os recursos e dados do seu workspace. Todos os serviços, datastores e variáveis de ambiente serão perdidos. Isso não pode ser desfeito.",
  "workspaces.deleteConfirmLabel": "Digite {phrase} abaixo para confirmar.",
  "workspaces.deleteErrorTitle": "Não foi possível excluir o workspace",
  "workspaces.deleteSubmit": "Excluir workspace",
  "workspaces.deleteNoPermission":
    "Somente administradores do workspace podem excluí-lo.",
  "workspaces.deletePrimaryWorkspace":
    "Você não pode excluir o workspace principal da sua organização. Faça o downgrade primeiro.",
  "workspaces.deleteOnlyWorkspace":
    "Você não pode excluir seu único workspace. Se quiser excluir sua conta, acesse as configurações da conta.",
  "workspaces.deleteSuccess": "{name} excluído",
  "workspaces.deleteError": "Não foi possível excluir o workspace",
  "workspaces.changePlanTrigger": "Alterar plano",
  "workspaces.generalTitle": "Geral",
  "workspaces.networkAccessTitle": "Acesso à rede",
  "workspaces.networkAccessDescription":
    "Gerencie o acesso à rede para sua infraestrutura hospedada no bex.",
  "workspaces.networkAccessReadDocs": "Ler a documentação",
  "workspaces.ipRulesTitle": "Regras de IP de entrada",
  "workspaces.ipRulesDescription":
    "Escolha quais endereços IP podem acessar todos os Web Services, Static Sites, bancos de dados Postgres e instâncias Key Value deste workspace. Estas regras se aplicam além das regras de ambiente e de serviço, então uma origem deve ser permitida em cada nível. Private Services, Background Workers e Cron Jobs não são afetados.",
  "workspaces.ipRulesHint":
    "Informe um bloco CIDR (ex.: 203.0.113.0/24) e pressione Adicionar origem. Sem regras, todo o tráfego de entrada é bloqueado; 0.0.0.0/0 e ::/0 permitem todas as origens IPv4 e IPv6.",
  "workspaces.ipRulesBlocked":
    "Sem regras: todo o tráfego de entrada para os serviços e datastores deste workspace está bloqueado. Adicione 0.0.0.0/0 e ::/0 para permitir todas as origens.",
  "workspaces.ipRulesOpen": "Aberto a todos os IPs de origem",
  "workspaces.ipRulesScalePlanOnly":
    "As regras de IP de entrada de um workspace exigem o plano Scale ou superior. As regras já definidas continuam em vigor e podem ser redefinidas para permitir tudo.",
  "workspaces.ipRulesAdminOnly":
    "Somente administradores do workspace podem alterar estas regras.",
  "workspaces.ipRulesPlanRefused":
    "O plano deste workspace não inclui regras de IP de entrada. Faça upgrade para Scale ou superior para restringir o tráfego; você sempre pode redefinir as regras para permitir tudo.",
  "workspaces.ipRulesUnreadable":
    "Não foi possível carregar as regras de IP de entrada deste workspace.",
  "workspaces.ipRulesResetAllowAll": "Redefinir para permitir tudo",
  "workspaces.ipRulesCIDR": "Novo bloco CIDR",
  "workspaces.ipRulesCIDRRule": "Bloco CIDR da regra {number}",
  "workspaces.ipRulesDescriptionLabel": "Descrição da nova regra",
  "workspaces.ipRulesDescriptionRule": "Descrição da regra {number}",
  "workspaces.ipRulesDescriptionPlaceholder": "Descrição (opcional)",
  "workspaces.ipRulesAdd": "Adicionar origem",
  "workspaces.ipRulesCancel": "Cancelar",
  "workspaces.ipRulesSave": "Salvar regras",
  "workspaces.ipRulesInvalid":
    "Informe blocos CIDR IPv4 ou IPv6 únicos e válidos.",
  "workspaces.ipRulesRemove": "Remover {cidr}",
  "workspaces.ipRulesMoveUp": "Mover {cidr} para cima",
  "workspaces.ipRulesMoveDown": "Mover {cidr} para baixo",
  "workspaces.ipRulesSaved": "Regras de IP de entrada salvas",
  "workspaces.ipRulesSaveErrorTitle":
    "Não foi possível salvar as regras de IP de entrada",
  "workspaces.ipRulesSaveError":
    "Não foi possível salvar as regras de IP de entrada. Tente novamente.",
  "workspaces.twoFactorTitle": "Autenticação em duas etapas",
  "workspaces.twoFactorDescription":
    "Os membros sem autenticação em duas etapas (2FA) não podem acessar os recursos nem as configurações deste workspace até ativá-la. As chaves de API e as chaves SSH deles também ficam bloqueadas até lá.",
  "workspaces.twoFactorSwitchLabel": "Exigir autenticação em duas etapas (2FA)",
  "workspaces.loginRequirementStatusRequired": "Exigida",
  "workspaces.loginRequirementStatusNotRequired": "Não exigida",
  "workspaces.loginRequirementAdminOnly":
    "Somente administradores do workspace podem alterar esta configuração.",
  "workspaces.twoFactorProPlanOnly":
    "Exigir autenticação em duas etapas requer o plano Pro ou superior. Um workspace que já a exige continua exigindo até que um administrador a desative.",
  "workspaces.twoFactorErrorTitle":
    "Não foi possível alterar a configuração de duas etapas",
  "workspaces.twoFactorError":
    "Não foi possível alterar a configuração de duas etapas. Tente novamente.",
  "workspaces.twoFactorUnenforceError":
    "Sentimos muito. Não conseguimos remover a exigência de autenticação em duas etapas nesta equipe. Tentar novamente?",
  "workspaces.twoFactorErrorUnavailable":
    "A exigência de autenticação em duas etapas não está disponível nesta instalação, então não pode ser ativada.",
  "workspaces.googleLoginTitle": "Login com Google",
  "workspaces.googleLoginDescription":
    "Os membros que não entram com a conta Google do seu e-mail do bex não podem acessar os recursos nem as configurações deste workspace. As chaves de API e as chaves SSH criadas com outro login também ficam bloqueadas.",
  "workspaces.googleLoginSwitchLabel": "Exigir login com Google",
  "workspaces.googleLoginProPlanOnly":
    "Exigir login com Google requer o plano Pro ou superior. Um workspace que já o exige continua exigindo até que um administrador o desative.",
  "workspaces.googleLoginErrorTitle":
    "Não foi possível alterar a configuração de login com Google",
  "workspaces.googleLoginError":
    "Não foi possível alterar a configuração de login com Google. Tente novamente.",
  "workspaces.googleLoginUnenforceError":
    "Não foi possível deixar de exigir o login com Google. Tente novamente.",
  "workspaces.googleLoginErrorUnavailable":
    "A exigência de login com Google não está disponível nesta instalação, então não pode ser ativada.",
  "workspaces.googleLoginSignIn": "Entrar com Google",
  "workspaces.googleLoginSignInError":
    "Não foi possível iniciar o login com Google. Tente novamente.",
  "workspaces.loginPreconditionTitleTwoFactor":
    "Você não ativou a autenticação em duas etapas",
  "workspaces.loginPreconditionBodyTwoFactor":
    "Você só pode exigir a autenticação em duas etapas da sua equipe depois de ativá-la para você.",
  "workspaces.loginPreconditionActionTwoFactor": "Ir para as configurações",
  "workspaces.loginPreconditionTitleGoogleLogin":
    "Você não fez login com o Google",
  "workspaces.loginPreconditionBodyGoogleLogin":
    "Você só pode exigir o login único da sua equipe depois de fazer login com o Google.",
  "workspaces.loginEnforceTitleTwoFactor":
    "Confirmar a exigência de autenticação em duas etapas em toda a equipe",
  "workspaces.loginEnforceTitleGoogleLogin":
    "Confirmar a exigência de login único com o Google em toda a equipe",
  "workspaces.loginEnforceLoseTwoFactor":
    "Os membros que não ativaram a autenticação em duas etapas {loseAccess} ao workspace e aos seus recursos.",
  "workspaces.loginEnforceLoseGoogleLogin":
    "Os membros que não fizeram login com o Google {loseAccess} ao workspace e aos seus recursos.",
  "workspaces.loginEnforceLoseAccess": "perderão o acesso",
  "workspaces.loginEnforceForwardTwoFactor":
    "Daqui em diante, os membros precisarão ativar a autenticação em duas etapas para acessar esta equipe e os seus recursos.",
  "workspaces.loginEnforceForwardGoogleLogin":
    "Daqui em diante, os membros precisarão fazer login com o Google para acessar esta equipe e os seus recursos.",
  "workspaces.loginEnforceLosing_one":
    "{count} membro perderá o acesso a este workspace",
  "workspaces.loginEnforceLosing_many":
    "{count} membros perderão o acesso a este workspace",
  "workspaces.loginEnforceLosing_other":
    "{count} membros perderão o acesso a este workspace",
  "workspaces.loginEnforceErrorTwoFactor":
    "Sentimos muito. Não conseguimos exigir a autenticação em duas etapas nesta equipe. Tentar novamente?",
  "workspaces.loginEnforceErrorGoogleLogin":
    "Sentimos muito. Não conseguimos exigir o login único com o Google nesta equipe. Tentar novamente?",
  "workspaces.loginEnforceAction": "Confirmar e exigir",
  "workspaces.loginImpactRegionLabel": "Quem perderia o acesso",
  "workspaces.loginImpactChecking": "Verificando quem perderia o acesso…",
  "workspaces.loginImpactError":
    "Não foi possível verificar quem perderia o acesso. Você ainda pode ativar.",
  "workspaces.loginImpactNobody":
    "Ninguém perderia o acesso: todos os membros atendem a este requisito, e nenhuma chave de API ou chave SSH deixaria de funcionar.",
  "workspaces.loginImpactMembersTwoFactor":
    "Cada membro listado perderá o acesso até ativar a autenticação em duas etapas. Cada chave de API e chave SSH listada deixará de funcionar até que o dono dela a ative.",
  "workspaces.loginImpactMembersGoogleLogin":
    "Cada membro listado perderá o acesso até entrar com a conta Google do seu e-mail do bex. Cada chave de API e chave SSH listada deixará de funcionar; o dono dela pode criar uma nova depois de entrar com Google.",
  "workspaces.loginImpactLosesAccess": "Perde o acesso",
  "workspaces.loginImpactKeepsAccess": "Mantém o acesso",
  "workspaces.loginImpactApiKey": "Chave de API {name}",
  "workspaces.loginImpactApiKeyInWorkspace":
    "Chave de API {name} em {workspace}",
  "workspaces.loginImpactSshKey": "Chave SSH {name}",
  "workspaces.loginImpactUnattributed":
    "Chaves de API sem criador registrado, ou cujo criador não é mais membro, deixarão de funcionar:",
  "workspaces.loginImpactGoogleSessions":
    "Membros que atendem ao requisito, mas entraram de outra forma agora, serão solicitados a entrar com Google.",
  "workspaces.loginNoticeMembers_one": "{count} membro",
  "workspaces.loginNoticeMembers_many": "{count} de membros",
  "workspaces.loginNoticeMembers_other": "{count} membros",
  "workspaces.loginNoticeTwoFactor_one":
    "{members} da sua equipe ainda não ativou a autenticação em duas etapas.",
  "workspaces.loginNoticeTwoFactor_many":
    "{members} da sua equipe ainda não ativaram a autenticação em duas etapas.",
  "workspaces.loginNoticeTwoFactor_other":
    "{members} da sua equipe ainda não ativaram a autenticação em duas etapas.",
  "workspaces.loginNoticeGoogleLogin_one":
    "{members} da sua equipe ainda não fez login com o Google.",
  "workspaces.loginNoticeGoogleLogin_many":
    "{members} da sua equipe ainda não fizeram login com o Google.",
  "workspaces.loginNoticeGoogleLogin_other":
    "{members} da sua equipe ainda não fizeram login com o Google.",
  "workspaces.loginNoticeViewMembers_one": "Ver membro",
  "workspaces.loginNoticeViewMembers_many": "Ver membros",
  "workspaces.loginNoticeViewMembers_other": "Ver membros",
  "workspaces.loginNoticeAllMembers": "Todos os membros",
  "workspaces.loginNoticeAllTwoFactor":
    "{members} da sua equipe ativaram a autenticação em duas etapas!",
  "workspaces.loginNoticeAllGoogleLogin":
    "{members} da sua equipe fizeram login com o Google!",
  "workspaces.loginMembersTitleTwoFactor":
    "Membros sem autenticação em duas etapas",
  "workspaces.loginMembersTitleGoogleLogin": "Membros sem login com Google",
  "workspaces.loginMembersDescription_one":
    "Este membro está proibido no momento de acessar este workspace da equipe e os recursos nele.",
  "workspaces.loginMembersDescription_many":
    "Estes membros estão proibidos no momento de acessar este workspace da equipe e os recursos nele.",
  "workspaces.loginMembersDescription_other":
    "Estes membros estão proibidos no momento de acessar este workspace da equipe e os recursos nele.",
  "workspaces.twoFactorRemindTitle_one":
    "Lembrar este usuário de ativar a 2FA?",
  "workspaces.twoFactorRemindTitle_many":
    "Lembrar estes usuários de ativar a 2FA?",
  "workspaces.twoFactorRemindTitle_other":
    "Lembrar estes usuários de ativar a 2FA?",
  "workspaces.twoFactorRemindBody_one":
    "Envie um lembrete por e-mail para este usuário.",
  "workspaces.twoFactorRemindBody_many":
    "Envie lembretes por e-mail para estes usuários.",
  "workspaces.twoFactorRemindBody_other":
    "Envie lembretes por e-mail para estes usuários.",
  "workspaces.twoFactorRemindAction_one": "Enviar lembrete",
  "workspaces.twoFactorRemindAction_many": "Enviar lembretes",
  "workspaces.twoFactorRemindAction_other": "Enviar lembretes",
  "workspaces.twoFactorRemindError":
    "Sentimos muito. Não conseguimos enviar lembretes para estes membros da equipe. Tentar novamente?",
  "workspaces.twoFactorRemindSentToast":
    "Lembretes enviados por e-mail aos membros sem autenticação em duas etapas!",
  "workspaces.twoFactorRemindLimitTitle": "O limite de lembretes foi atingido!",
  "workspaces.twoFactorRemindLimitBody":
    "Parece que já enviamos lembretes hoje. Você pode enviar lembretes novamente amanhã.",
  "workspaces.twoFactorConfirmReminder_one":
    "Um lembrete para ativar a 2FA será enviado a este membro.",
  "workspaces.twoFactorConfirmReminder_many":
    "Lembretes para ativar a 2FA serão enviados a estes membros.",
  "workspaces.twoFactorConfirmReminder_other":
    "Lembretes para ativar a 2FA serão enviados a estes membros.",
  "workspaces.overlappingDeployPolicyTitle": "Política de deploys sobrepostos",
  "workspaces.overlappingDeployPolicyDescription":
    "Escolha o que acontece quando o deploy de um serviço é disparado enquanto outro deploy dele está em andamento.",
  "workspaces.overlappingDeployPolicyWait": "Aguardar",
  "workspaces.overlappingDeployPolicyWaitDescription":
    "Permita que o deploy em andamento termine e depois siga direto para o deploy disparado mais recentemente.",
  "workspaces.overlappingDeployPolicyOverride": "Substituir",
  "workspaces.overlappingDeployPolicyOverrideDescription":
    "Cancele imediatamente o deploy em andamento e inicie o novo.",
  "workspaces.overlappingDeployPolicySave": "Salvar",
  "workspaces.overlappingDeployPolicySaving": "Salvando…",
  "workspaces.overlappingDeployPolicySaved":
    "Política de deploys sobrepostos salva",
  "workspaces.overlappingDeployPolicyError":
    "Não foi possível salvar a política de deploys sobrepostos. Tente novamente.",
  "workspaces.overlappingDeployPolicyAdminOnly":
    "Somente administradores do workspace podem alterar esta política.",
  "workspaces.orgDowngradePersonRole": "{person} ({role})",
  "workspaces.orgDowngradeIpRuleWorkspace": "este workspace",
  "workspaces.orgDowngradeIpRuleEnvironment": "o ambiente {name}",
  "workspaces.orgDowngradeIpRuleService": "o serviço {name}",
  "workspaces.orgPlanOnPrimaryError":
    "O plano deste workspace é o plano da organização. Altere-o no workspace principal da organização.",
  "workspaces.orgPlanSecondaryNote":
    "Incluído no plano da sua organização. O workspace principal da organização gerencia o plano e o faturamento.",
  "workspaces.orgPlanPrimarySettingsLink": "Ir para o workspace principal",
  "workspaces.orgPlanPrimaryBillingLink":
    "Ir para o faturamento do workspace principal",
  "workspaces.privacyTitle": "Privacidade do workspace",
  "workspaces.privacyDescription":
    "Escolha quem da sua organização pode entrar neste workspace.",
  "workspaces.privacyPublic": "Público",
  "workspaces.privacyPublicDescription":
    "Qualquer membro da sua organização pode se adicionar a este workspace.",
  "workspaces.privacyInviteOnly": "Somente por convite",
  "workspaces.privacyInviteOnlyDescription":
    "Somente administradores do workspace podem convidar pessoas para este workspace.",
  "workspaces.privacySave": "Salvar",
  "workspaces.privacySaving": "Salvando…",
  "workspaces.privacySaved": "Privacidade do workspace salva",
  "workspaces.privacyError":
    "Não foi possível salvar a privacidade do workspace. Tente novamente.",
  "workspaces.loginRequirementRequiredByOrganization":
    "Exigido por {organization} em todos os seus workspaces.",
  "workspaces.loginRequirementOrganizationSettingsLink":
    "Altere nas configurações da organização",
  "workspaces.loginMethodRequiredByOrganization":
    "{organization} exige login com {methods} em todos os seus workspaces.",
  "workspaces.loginMethodRequiredTitle":
    "Faça login com {methods} para acessar esta equipe",
  "workspaces.loginMethodRequiredBody":
    "Esta equipe exige login com {methods}. Até que você faça login com o método certo, não poderá acessar esta equipe.",
  "workspaces.requiredDialogSettings": "Ir para as configurações",
  "workspaces.loginMethodRequiredSignOut": "Sair e fazer login novamente",
  "workspaces.twoFactorRequiredTitle":
    "Ative a autenticação em duas etapas para acessar esta equipe",
  "workspaces.twoFactorRequiredBody":
    "Esta equipe exige a autenticação em duas etapas. Até que você a ative na sua conta pessoal, não poderá acessar esta equipe.",
  "workspaces.twoFactorSetupTitle":
    "É hora de configurar a autenticação em duas etapas na sua conta",
  "workspaces.twoFactorSetupBodyOne":
    "Sua equipe agora exige a autenticação em duas etapas. Até que você ative o 2FA, não poderá acessar a equipe e os recursos dela.",
  "workspaces.twoFactorSetupBodyMany":
    "Suas equipes agora exigem a autenticação em duas etapas. Até que você ative o 2FA, não poderá acessar essas equipes e os recursos delas.",
  "workspaces.loginMethodNamePassword": "seu e-mail e senha",
  "workspaces.loginMethodNameGoogle": "Google",
  "workspaces.updatePlanPageTitle": "Alterar plano",
  "workspaces.updatePlanTitle": "Alterar plano de {name}",
  "workspaces.updatePlanConfirmTitle": "Alterar plano de {name}",
  "workspaces.updatePlanBack": "Voltar",
  "workspaces.updatePlanSelectTitle": "Selecione um plano",
  "workspaces.updatePlanCompare":
    "Saiba mais ou compare os planos na nossa {link}.",
  "workspaces.updatePlanPricingLink": "página de preços",
  "workspaces.updatePlanPaymentTitle": "Forma de pagamento",
  "workspaces.updatePlanCardRequired":
    "Este plano de workspace exige um cartão para serviços pagos e computação.",
  "workspaces.updatePlanHowBillingWorks": "Como funciona a cobrança",
  "workspaces.updatePlanWorkspaceBillingTitle": "Cobrança do workspace",
  "workspaces.updatePlanWorkspaceBillingBody":
    "A cobrança é separada para cada workspace. Seu cartão será cobrado pelas taxas de serviços pagos ou computação neste workspace.",
  "workspaces.updatePlanErrorsSummary":
    "Há alguns erros na sua seleção. Revise e corrija-os para continuar.",
  "workspaces.updatePlanErrorPrefix": "Ocorreu um erro. {message}",
  "workspaces.updatePlanPaymentRequired":
    "Adicione um cartão válido para fazer upgrade para um plano pago.",
  "workspaces.updatePlanServerError":
    "Erro no servidor ao enviar. Tente novamente",
  "workspaces.updatePlanSubmit": "Selecionar plano",
  "workspaces.updatePlanCancel": "Cancelar",
  "workspaces.updatePlanNoPermission":
    "Sua função não pode alterar o plano deste workspace. Peça a um administrador do workspace.",
  "workspaces.planCurrentBadge": "Plano atual",
  "workspaces.planNewBadge": "Novo plano",
  "workspaces.planContact": "Fale conosco",
  "workspaces.updatePlanSummaryTitle": "Resumo do novo plano",
  "workspaces.updatePlanConfirmDowngradeTitle": "Confirmar downgrade",
  "workspaces.updatePlanConfirmChangesIncluding":
    "Para iniciar as alterações no seu plano, incluindo:",
  "workspaces.updatePlanConfirmTypeAfterList":
    "Digite {phrase} na caixa de texto e clique no botão de confirmar.",
  "workspaces.updatePlanConfirmType":
    "Para iniciar as alterações no seu plano, digite {phrase} na caixa de texto e clique no botão de confirmar.",
  "workspaces.updatePlanConfirmSubmit": "Confirmar",
  "workspaces.updatePlanErrorTitle": "Ocorreu um erro.",
  "workspaces.updatePlanError": "Erro ao atualizar o plano.",
  "workspaces.updatePlanRemovesOrganization": "A organização será removida.",
  "workspaces.updatePlanRemovesOrganizationDetail":
    "Os recursos de nível de organização terminam, e este workspace continua como um workspace independente.",
  "workspaces.planEffectItemsAndMore_one": "{items} e mais {count}",
  "workspaces.planEffectItemsAndMore_many": "{items} e mais {count}",
  "workspaces.planEffectItemsAndMore_other": "{items} e mais {count}",
  "workspaces.planEffectOrgLoginEnforcementLead":
    "A exigência de login no nível da organização será removida.",
  "workspaces.planEffectOrgLoginEnforcementDetail":
    "Os membros da equipe poderão usar outros métodos de login conforme as configurações do workspace.",
  "workspaces.planEffectLoginEnforcementLead":
    "A exigência de login do workspace será desativada.",
  "workspaces.planEffectLoginEnforcementDetail":
    "Os membros poderão fazer login sem {list}.",
  "workspaces.planEffectLoginEnforcementTwoFactor":
    "autenticação em duas etapas",
  "workspaces.planEffectLoginEnforcementGoogleLogin": "login com Google",
  "workspaces.planEffectPitrRetentionLead":
    "O período de retenção para recuperação pontual será reduzido de {from} dias para {to} dias.",
  "workspaces.planEffectPitrRetentionDetail":
    "Bancos de dados Postgres pagos só poderão ser recuperados nos últimos {to} dias.",
  "workspaces.planEffectPitrRetentionAffectedDetail_one":
    "Afeta {count} banco de dados ({list}).",
  "workspaces.planEffectPitrRetentionAffectedDetail_many":
    "Afeta {count} bancos de dados ({list}).",
  "workspaces.planEffectPitrRetentionAffectedDetail_other":
    "Afeta {count} bancos de dados ({list}).",
  "workspaces.planEffectLogsMetricsRetentionLead":
    "A retenção de logs e métricas será reduzida de {from} dias para {to} dias.",
  "workspaces.planEffectLogsMetricsRetentionDetail":
    "Logs e métricas com mais de {to} dias não ficarão mais disponíveis.",
  "workspaces.planEffectKeptBuildsLead":
    "As compilações retidas para rollback instantâneo serão reduzidas de {from} para {to}.",
  "workspaces.planEffectKeptBuildsDetail":
    "Compilações mais antigas além das {to} mais recentes por serviço serão removidas.",
  "workspaces.planEffectAutoscalingActiveLead":
    "O dimensionamento automático será desativado",
  "workspaces.planEffectAutoscalingActiveDetail_one":
    "para {count} serviço ativo ({list}). O serviço voltará ao número de instâncias configurado manualmente.",
  "workspaces.planEffectAutoscalingActiveDetail_many":
    "para {count} serviços ativos ({list}). Os serviços voltarão ao número de instâncias configurado manualmente.",
  "workspaces.planEffectAutoscalingActiveDetail_other":
    "para {count} serviços ativos ({list}). Os serviços voltarão ao número de instâncias configurado manualmente.",
  "workspaces.planEffectAutoscalingUnavailableLead":
    "O escalonamento automático ficará indisponível.",
  "workspaces.planEffectAutoscalingUnavailableDetail":
    "A partir de agora, você poderá configurar o número de instâncias manualmente.",
  "workspaces.planEffectWebhooksExistingLead":
    "Novos webhooks ficarão indisponíveis.",
  "workspaces.planEffectWebhooksExistingDetail":
    "Os webhooks existentes ({list}) continuam enviando eventos, mas você não poderá adicionar novos.",
  "workspaces.planEffectWebhooksUnavailableLead":
    "Webhooks ficarão indisponíveis.",
  "workspaces.planEffectWebhooksUnavailableDetail":
    "Você não poderá adicionar destinos de webhook no Hobby.",
  "workspaces.planEffectWebhooksLimitLead":
    "O limite de destinos de webhook será reduzido de {from} para {to}.",
  "workspaces.planEffectWebhooksLimitExistingDetail":
    "Os webhooks existentes ({list}) continuam enviando eventos, mas você não poderá adicionar outro até ter menos de {to}.",
  "workspaces.planEffectWebhooksLimitOneDetail":
    "Você poderá configurar até {to} destino de webhook.",
  "workspaces.planEffectWebhooksLimitManyDetail":
    "Você poderá configurar até {to} destinos de webhook.",
  "workspaces.planEffectRequestLogsLead":
    "Logs de solicitações HTTP e métricas de latência ficarão indisponíveis.",
  "workspaces.planEffectRequestLogsDetail":
    "Workspaces Hobby incluem apenas logs básicos de aplicação e métricas de recursos.",
  "workspaces.planEffectAuditLogsLead":
    "Os logs de auditoria do workspace ficarão indisponíveis.",
  "workspaces.planEffectAuditLogsDetail":
    "Fazer upgrade novamente depois inicia um novo histórico de auditoria a partir da data do upgrade.",
  "workspaces.planEffectManagedOidcLead":
    "Tokens de OIDC gerenciado deixarão de ser montados",
  "workspaces.planEffectManagedOidcDetail_one":
    "no próximo deploy de {count} serviço ({list}).",
  "workspaces.planEffectManagedOidcDetail_many":
    "no próximo deploy de {count} serviços ({list}).",
  "workspaces.planEffectManagedOidcDetail_other":
    "no próximo deploy de {count} serviços ({list}).",
  "workspaces.planEffectBillingEmailLead":
    "O e-mail de cobrança personalizado será redefinido.",
  "workspaces.planEffectBillingEmailDetail":
    "Faturas e avisos de cobrança serão enviados ao e-mail da conta do proprietário do workspace.",
  "workspaces.planEffectCustomDomainsLead":
    "Domínios personalizados acima de {to} serão cobrados por uso.",
  "workspaces.planEffectCustomDomainsDetail":
    "Este workspace tem atualmente {from} domínios personalizados; domínios além dos {to} incluídos custam {price}/domínio por mês.",
  "workspaces.planEffectCustomDomainsWorkspacesDetail_one":
    "{count} workspace ({list}) excede os {to} domínios personalizados incluídos; domínios além de {to} por workspace custam {price}/domínio por mês.",
  "workspaces.planEffectCustomDomainsWorkspacesDetail_many":
    "{count} workspaces ({list}) excedem os {to} domínios personalizados incluídos; domínios além de {to} por workspace custam {price}/domínio por mês.",
  "workspaces.planEffectCustomDomainsWorkspacesDetail_other":
    "{count} workspaces ({list}) excedem os {to} domínios personalizados incluídos; domínios além de {to} por workspace custam {price}/domínio por mês.",
  "workspaces.planEffectAgentIdleTimeoutLead":
    "Tempos limite de inatividade personalizados para sessões de agente ficarão indisponíveis.",
  "workspaces.planEffectAgentIdleTimeoutDetail":
    "Novas sessões de agente usarão o tempo limite padrão de 5 minutos.",
  "workspaces.planUpdated": "Seu workspace agora está no plano {plan}.",
  "workspaces.planUpdatedWelcome": "Boas-vindas ao plano {plan}.",
  "workspaces.planComparisonCurrent": "Plano atual",
  "workspaces.planComparisonNew": "Novo plano",
  "workspaces.planComparisonHighlights": "Destaques",
  "workspaces.planComparisonMissing": "Não incluído:",
  "workspaces.planHighlightJustForMe": "Só para mim",
  "workspaces.planHighlightUnlimitedMembers": "Membros da equipe ilimitados",
  "workspaces.planHighlightIncludedDomains":
    "{included} domínios personalizados incluídos, depois {price}/domínio",
  "workspaces.planHighlightUnlimitedDomains":
    "Domínios personalizados ilimitados",
  "workspaces.planHighlightTwoEnvironments": "2 ambientes por projeto",
  "workspaces.planHighlightUnlimitedEnvironments":
    "Projetos e ambientes ilimitados",
  "workspaces.planHighlightRetention":
    "Janela de {days} dias para logs e métricas",
  "workspaces.planHighlightBasicLogs": "Logs e métricas básicos",
  "workspaces.planHighlightRequestLogs":
    "Logs de requisições HTTP e métricas de tempo de resposta",
  "workspaces.planHighlightKeptBuilds":
    "{builds} builds mantidos para rollback instantâneo",
  "workspaces.planHighlightAuditLogs": "Logs de auditoria do workspace",
  "workspaces.planHighlightOrganization":
    "Uma organização, com mais workspaces, funções extras e regras de IP de entrada",
  "workspaces.planBlockerMemberLimitTitle": "Usuários demais na equipe.",
  "workspaces.planBlockerMemberLimitOne":
    "Workspaces {plan} só podem ter 1 usuário.",
  "workspaces.planBlockerMemberLimitMany":
    "Workspaces {plan} só podem ter até {limit} usuários.",
  "workspaces.planBlockerUpdateTeamMembers": "Atualizar membros da equipe",
  "workspaces.planBlockerServiceLimitTitle": "Serviços demais no workspace.",
  "workspaces.planBlockerServiceLimit":
    "Workspaces {plan} só podem ter até {limit} serviços.",
  "workspaces.planBlockerUpdateServices": "Atualizar serviços",
  "workspaces.planBlockerWorkspaceLimitTitle": "Workspaces Hobby demais.",
  "workspaces.planBlockerWorkspaceLimit":
    "Você não pode ter mais de {limit} workspaces Hobby. Faça upgrade ou exclua outro workspace Hobby.",
  "workspaces.planBlockerWorkspaceLimitsDocs": "Limites de workspace",
  "workspaces.planBlockerWorkspacesTitle": "Workspaces demais.",
  "workspaces.planBlockerWorkspaces":
    "{plan} não oferece suporte a mais de um workspace.",
  "workspaces.planBlockerUpdateWorkspaces": "Atualizar workspaces",
  "workspaces.planBlockerOwnerTitle":
    "Só proprietários podem alterar o plano da organização.",
  "workspaces.planBlockerOwner":
    "O plano deste workspace é o plano da organização. Peça a um proprietário da organização para alterá-lo.",
  "workspaces.planBlockerViewOrgMembers": "Ver membros da organização",
  "workspaces.planBlockerRolesTitle":
    "Não é possível fazer downgrade enquanto funções indisponíveis estiverem em uso",
  "workspaces.planBlockerRolesOne":
    "{plan} não oferece suporte à função {roles}. Para fazer downgrade do workspace, primeiro altere os membros da equipe e os convites pendentes afetados para Developer ou Admin.",
  "workspaces.planBlockerRolesMany":
    "{plan} não oferece suporte às funções {roles}. Para fazer downgrade do workspace, primeiro altere os membros da equipe e os convites pendentes afetados para Developer ou Admin.",
  "workspaces.planBlockerIpRulesTitle":
    "As listas de IPs permitidos devem ser removidas antes do downgrade.",
  "workspaces.planBlockerIpRules":
    "Remova todas as configurações de listas de IPs permitidos do workspace, dos ambientes e dos serviços antes de alterar o plano.",
  "workspaces.planBlockerUpdateIpRules": "Atualizar regras de IP de entrada",
  "workspaces.planBlockerOtherTitle":
    "Este plano ainda não pode ser selecionado.",
  "workspaces.planBlockerOther":
    "Este workspace ainda não atende aos limites do plano {plan}.",
  "workspaces.paywallUpgrade": "Fazer upgrade",
  "workspaces.paywallLearnMore": "Saiba mais",
};

export default ptWorkspaces;

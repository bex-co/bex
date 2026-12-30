const ptAuth: Record<string, string> = {
  "auth.loginTitle": "Bem-vindo de volta",
  "auth.loginSubtitle": "Entre na sua conta",
  "auth.registerTitle": "Crie sua conta",
  "auth.registerSubtitle": "Insira seus dados para começar",
  "auth.alreadySignedInTitle": "Você já está conectado",
  "auth.loginSignedInSubtitle":
    "Este navegador está conectado como {email}, por isso este login não pode continuar. Se você usar outra conta, esta será desconectada e você fará login novamente.",
  "auth.registerSignedInSubtitle":
    "Este navegador está conectado como {email}, por isso este cadastro não pode continuar. Se você usar outra conta, esta será desconectada e você fará o cadastro novamente com um novo código.",
  "auth.forgotPasswordTitle": "Redefina sua senha",
  "auth.forgotPasswordSubtitle":
    "Insira o e-mail da sua conta para receber um código de acesso de uso único",
  "auth.forgotPasswordSignedInSubtitle":
    "Este navegador está conectado como {email}, por isso esta redefinição de senha não pode continuar. Saia primeiro e depois redefina a senha desta conta ou de outra com um código enviado por e-mail.",
  "auth.forgotPasswordSignOut": "Sair e redefinir a senha",
  "auth.resetPasswordTitle": "Defina uma nova senha",
  "auth.registerResetPassword": "Redefinir ou criar uma senha",
  "auth.verificationTitle": "Verifique seu e-mail",
  "auth.verificationSubtitle":
    "Insira o endereço de e-mail associado à sua conta para continuar",
  "auth.verificationRequiredSubtitle":
    "Verifique seu endereço de e-mail para continuar usando o bex",
  "auth.verificationWrongAccount": "Não é a sua conta?",
  "auth.verificationSignOut": "Sair",
  "auth.settingsTitle": "Configurações",
  "auth.settingsSubtitle":
    "Gerencie sua identidade, integrações, acesso e segurança.",
  "auth.settingsNavigation": "Seções de configurações",
  "auth.accountSection": "Conta",
  "auth.accountSectionSubtitle":
    "Atualize seu perfil, sua senha e a autenticação em duas etapas.",
  "auth.appearanceSection": "Aparência",
  "auth.appearanceSectionSubtitle":
    "Escolha a aparência do painel. Suas escolhas ficam salvas na sua conta.",
  "auth.dashboardTheme": "Tema do painel",
  "auth.dashboardThemeSystem": "Sistema (padrão)",
  "auth.logExplorerTheme": "Tema do explorador de logs",
  "auth.logExplorerThemeMatch": "Igual ao painel (padrão)",
  "auth.highContrastMode": "Modo de alto contraste",
  "auth.highContrastModeDescription":
    "Aumenta a visibilidade dos elementos interativos.",
  "auth.highContrastEnabled": "Ativado",
  "auth.highContrastDisabled": "Desativado",
  "auth.appearanceEdit": "Editar",
  "auth.appearanceCancel": "Cancelar",
  "auth.appearanceSaveChanges": "Salvar alterações",
  "auth.appearanceSaving": "Salvando",
  "auth.integrationsSection": "Integrações",
  "auth.integrationsSectionSubtitle": "Conecte o controle de código-fonte.",
  "auth.accessSection": "Credenciais de acesso",
  "auth.accessSectionSubtitle":
    "Gerencie o acesso programático e as identidades SSH.",
  "auth.securityComplianceSection": "Segurança",
  "auth.securityComplianceSectionSubtitle":
    "Controles de segurança da conta: agentes conectados e sessões ativas.",
  "auth.dangerZoneSection": "Zona de perigo",
  "auth.dangerZoneSectionSubtitle":
    "Remova sua conta permanentemente e revogue todos os acessos.",
  "auth.deleteAccountTitle": "Excluir conta",
  "auth.deleteAccountDescription":
    "Isso exclui permanentemente sua identidade, suas credenciais e os workspaces dos quais você é o único membro. Os workspaces compartilhados continuam disponíveis para os outros administradores.",
  "auth.deleteAccountWillDelete": "Estes workspaces serão excluídos",
  "auth.deleteAccountWillLeave": "Você sairá destes workspaces",
  "auth.deleteAccountBlockedTitle":
    "Resolva primeiro a propriedade do workspace",
  "auth.deleteAccountBlockedDescription":
    "Cada workspace abaixo tem outros membros, mas nenhum outro administrador. Promova outro membro, remova os outros membros ou exclua o workspace antes de excluir sua conta.",
  "auth.deleteAccountBlockedAction": "Abrir configurações",
  "auth.deleteAccountBlockedOrganizationPrimary":
    "Cada workspace abaixo é o principal de uma organização que outras pessoas ainda usam. Torne outro membro dele administrador, ou peça a outro proprietário da organização para entrar nele como administrador, antes de excluir sua conta. Se você for o único proprietário, torne outra pessoa proprietária primeiro.",
  "auth.deleteAccountBlockedLastOrganizationOwner":
    "A organização de cada workspace abaixo não tem outro proprietário além de você. Torne outra pessoa proprietária da organização antes de excluir sua conta.",
  "auth.deleteAccountBlockedOrganizationAction": "Abrir membros da organização",
  "auth.deleteAccountConfirmLabel": "Digite {phrase} abaixo para confirmar.",
  "auth.deleteAccountSubmit": "Excluir minha conta",
  "auth.deleteAccountErrorTitle":
    "Não foi possível iniciar a exclusão da conta",
  "auth.deleteAccountError":
    "Não foi possível iniciar a exclusão da conta. Tente novamente.",
  "auth.deleteAccountPreviewErrorTitle": "Prévia da exclusão indisponível",
  "auth.deleteAccountPreviewError":
    "Não foi possível determinar com segurança o que acontecerá com seus workspaces. Nada foi excluído.",
  "auth.deleteAccountRetry": "Tentar novamente",
  "auth.errorTitle": "Algo deu errado",
  "auth.errorSubtitle": "Não foi possível concluir essa etapa.",
  "auth.errorGeneric":
    "A etapa de login expirou ou não pôde ser concluída. Comece novamente pela página de login.",
  "auth.errorBackToSignIn": "Voltar ao login",
  "auth.errorFlowExpired":
    "Essa etapa de login demorou demais e expirou. Comece novamente pela página de login.",
  "auth.errorCsrf":
    "A verificação de segurança do seu navegador não coincidiu — geralmente por causa de uma segunda aba ou de cookies apagados. Comece novamente pela página de login.",
  "auth.errorIdentityMismatch":
    "Essa etapa pertence a uma conta diferente da que está conectada. Saia e comece novamente.",
  "auth.errorReturnToForbidden":
    "O endereço para retornar após o login não é permitido.",
  "auth.accountDeletedTitle": "Exclusão da conta iniciada",
  "auth.accountDeletedSubtitle": "Você saiu com segurança.",
  "auth.accountDeletedStatus":
    "Seus workspaces e credenciais estão sendo removidos. Você pode fechar esta página; nenhuma outra ação é necessária.",
  "auth.accountDeletedHome": "Voltar ao bex",
  "auth.loggingOutTitle": "Saindo...",
  "auth.loggingOutSubtitle": "Encerrando sua sessão, só um instante.",
  "auth.loggedOutTitle": "Você saiu",
  "auth.loggedOutSubtitle": "Redirecionando para o login…",
  "auth.logoutFailedTitle": "Falha ao sair",
  "auth.logoutFailedSubtitle":
    "Não foi possível encerrar sua sessão. Você ainda pode estar conectado — tente novamente.",
  "auth.logoutRetry": "Tentar novamente",
  "auth.logoutConfirmTitle": "Sair?",
  "auth.logoutConfirmSubtitle":
    "Tem certeza de que deseja encerrar sua sessão?",
  "auth.logoutConfirm": "Sair",
  "auth.logoutCancel": "Cancelar",
  "auth.logoutTitle": "Sair",
  "auth.featureSecureTitle": "Seguro por padrão",
  "auth.featureSecureDescription":
    "As sessões são gerenciadas pelo Ory Kratos — uma infraestrutura de identidade testada em batalha, não um sistema de autenticação feito do zero.",
  "auth.featureDashboardTitle": "Um painel para todos os serviços",
  "auth.featureDashboardDescription":
    "Faça deploy, monitore e gerencie tudo o que roda no bex em um só lugar.",
  "auth.featureOpenSourceTitle": "Construído de forma aberta",
  "auth.featureOpenSourceDescription":
    "O bex é a alternativa open source ao Render.",
  "auth.consentTitle": "Autorizar acesso",
  "auth.consentSubtitle": "{client} está pedindo para agir em seu nome no bex.",
  "auth.consentThirdPartyClient":
    "{client} não pertence ao bex, e o bex não opera este app.",
  "auth.consentPlatformClient":
    "Aprove somente se você acabou de começar a entrar por este app.",
  "auth.consentDeviceLogin":
    "Aprove somente se você acabou de executar bex login ou render login e este código é igual ao do seu terminal.",
  "auth.consentDeviceCode": "Código deste login",
  "auth.consentClientId": "ID do cliente",
  "auth.consentRedirectOrigin": "Destino do código de autorização",
  "auth.consentNoRedirectOrigin": "Sem redirecionamento (fluxo de dispositivo)",
  "auth.consentScopesTitle": "Ele está solicitando",
  "auth.consentScopeOpenid": "Confirmar quem você é",
  "auth.consentScopeOfflineAccess":
    "Continuar conectado sem pedir novamente (refresh token)",
  "auth.consentScopeProfile": "Ler seu perfil básico",
  "auth.consentScopeEmail": "Ler seu endereço de e-mail",
  "auth.consentScopeRead":
    "Ler recursos comuns do workspace (serviços, logs, métricas)",
  "auth.consentScopeWrite":
    "Alterar recursos do workspace (deploy, reiniciar, criar, excluir)",
  "auth.consentScopeSensitive":
    "Ler segredos e strings de conexão (variáveis de ambiente, URLs de banco de dados, arquivos)",
  "auth.consentScopeCloudAgents":
    "Executar agentes de programação na nuvem em seu nome (inicia tarefas que consomem computação e crédito de modelo e usam os segredos do agente do workspace, e podem enviar uma branch)",
  "auth.consentScopeApiCompat":
    "Acesso total ao plano de controle (compatibilidade legada com clientes da plataforma)",
  "auth.consentAudienceTitle": "Onde o token funciona",
  "auth.consentRememberHint":
    "A aprovação é lembrada por uma hora — depois disso, este agente pergunta novamente.",
  "auth.consentApprove": "Aprovar",
  "auth.consentDeny": "Negar",
  "auth.consentFailed": "Algo deu errado ao concluir isso. Tente novamente.",
  "auth.consentExpiredTitle": "Autorização expirada",
  "auth.consentExpiredSubtitle":
    "Inicie a conexão novamente pelo app que enviou você até aqui.",
  "auth.consentExpiredAccountReady":
    "Sua conta está pronta, mas a solicitação do app expirou. Inicie a conexão novamente pelo app que enviou você até aqui.",
  "auth.consentInvalidRequestTitle": "Solicitação de autorização inválida",
  "auth.consentPkceRequiredSubtitle":
    "A solicitação deste app não tem parâmetros de segurança obrigatórios. Entre em contato com o desenvolvedor do app.",
  "auth.consentScopeRequiredSubtitle":
    "Este app solicitou acesso à API sem especificar do que precisa. Ele deve solicitar pelo menos um destes: {scopes}.",
  "auth.consentUnavailableTitle": "Autorização indisponível",
  "auth.consentUnavailableSubtitle":
    "Isso deve se resolver em breve — tente novamente daqui a pouco.",
  "auth.consentSwitchAccount": "Sair e usar outra conta",
  "auth.consentChooseAccountTitle": "Escolha uma conta",
  "auth.consentChooseAccountSubtitle":
    "{client} terá acesso à conta que você escolher.",
  "auth.consentContinueAs": "Continuar como {email}",
  "auth.consentUseAnotherAccount": "Usar outra conta",
  "auth.consentWrongUserTitle": "Conectado com a conta errada",
  "auth.consentWrongUserSubtitle":
    "A sessão deste navegador pertence a uma conta diferente da que iniciou esta autorização. Saia e tente novamente.",
  "auth.deviceSuccessTitle": "Dispositivo conectado",
  "auth.deviceTitle": "Conectar um dispositivo",
  "auth.devicePairing": "Verificando seu código…",
  "auth.deviceContinue": "Continuar",
  "auth.deviceExpiredTitle": "Código do dispositivo expirado",
  "auth.deviceExpiredSubtitle":
    "Esta página precisa de um código de dispositivo, ou o código expirou. Inicie o login novamente pelo seu dispositivo.",
  "auth.deviceUnavailableTitle": "Autorização de dispositivo indisponível",
  "auth.deviceUnavailableSubtitle":
    "Isso deve se resolver em breve — tente novamente daqui a pouco.",
  "auth.deviceRefusedTitle": "Autorização recusada",
  "auth.deviceRefusedSubtitle":
    "Não foi possível verificar esta solicitação de dispositivo. Inicie o login novamente pelo seu dispositivo.",
  "auth.deviceDeniedTitle": "Login não aprovado",
  "auth.deviceDeniedSubtitle":
    "O dispositivo não recebeu acesso à sua conta. O comando no seu terminal espera até o código expirar; pressione Ctrl+C para interrompê-lo agora.",
  "auth.deviceSuccessSubtitle": "A autorização no navegador foi concluída.",
  "auth.deviceSuccessHint":
    "Volte ao app em que você está entrando para continuar.",
  "auth.deviceSuccessWaiting": "Aguardando a autorização no navegador…",
  "auth.deviceSuccessDone": "Autorização concluída. Você está conectado.",
  "auth.deviceSuccessClose": "Você pode fechar esta aba.",
  "auth.deviceSuccessDashboard": "Abrir o painel",
  "auth.profileEmailLabel": "E-mail",
  "auth.profileEmailPlaceholder": "Insira seu e-mail",
  "auth.profileNameLabel": "Nome",
  "auth.profileNamePlaceholder": "Insira seu nome",
  "auth.inputPlaceholder": "Insira {placeholder}",
  "auth.showPassword": "Mostrar senha",
  "auth.hidePassword": "Ocultar senha",
  "auth.ssoMoreOptions": "Mais opções",
  "auth.ssoContinueWith": "Ou continue com",
  "auth.emailChangeOff":
    "No momento, não é possível alterar seu endereço de e-mail.",
  "auth.settingsGuardUnlinkRefused":
    "Você não pode desconectar sua conta do Google enquanto pertencer a um workspace que exige login com Google. Saia primeiro destes workspaces: {workspaces}.",
  "auth.settingsGuardLinkUnverified":
    "Verifique seu endereço de e-mail antes de conectar outra forma de fazer login.",
  "auth.providerEmailUnverified":
    "O endereço de e-mail dessa conta não foi verificado. Verifique-o com o provedor e tente novamente, ou cadastre-se com seu e-mail.",
  "auth.submitThrottled":
    "Muitas tentativas. Tente novamente em alguns minutos.",
  "auth.submitUnanswered":
    "Nenhuma resposta chegou. Tente novamente daqui a pouco.",
  "auth.signedInMeanwhile":
    "Este navegador já está conectado a uma conta. Recarregue a página.",
  "auth.securityKeyNameMissing":
    "Insira o nome da chave de segurança e tente novamente.",
  "auth.accountTwoFactorRequiredTitle":
    "A autenticação de dois fatores é obrigatória",
  "auth.accountTwoFactorRequiredBody":
    "Ative a autenticação de dois fatores para acessar as equipes que a exigem: {teams}",
  "auth.accountTwoFactorMoreTeams": "{teams}, +{count} mais…",
  "auth.accountTwoFactorSetup": "Ativar a autenticação de dois fatores",
};

export default ptAuth;

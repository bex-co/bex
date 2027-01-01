const ptNotifications: Record<string, string> = {
  "notifications.pageDescription":
    "Escolha quais eventos chegam até você e por onde: e-mail, o app móvel do bex ou este navegador.",
  "notifications.emailTitle": "E-mail",
  "notifications.sectionNavigation": "Seções de notificações",
  "notifications.title": "Notificações",
  "notifications.description":
    "Receba e-mails quando um deploy de um dos seus serviços falhar, e quando algo falhar em tempo de execução. Estas são suas preferências pessoais — cada membro do workspace define as suas de forma independente.",
  "notifications.deployFailed": "Falhas",
  "notifications.deployFailedHint":
    "Envie-me um e-mail quando um deploy falhar, um serviço ficar instável, uma execução de cron falhar, o pull de uma imagem falhar ou uma sincronização de Blueprint falhar.",
  "notifications.errorTitle":
    "Não foi possível carregar as configurações de notificação",
  "notifications.errorBody": "Algo deu errado. Tente novamente.",
  "notifications.updateError": "Não foi possível salvar sua preferência",
  "notifications.pushTitle": "Push no celular",
  "notifications.bexExtension": "extensão do bex",
  "notifications.pushDescription":
    "Controle os alertas do app do bex, a urgência, os horários de entrega e as exceções por serviço. As preferências de e-mail acima não são alteradas.",
  "notifications.pushEnabled": "Ativar push no celular",
  "notifications.pushEnabledHint":
    "Envie alertas para seus dispositivos móveis do bex registrados.",
  "notifications.pushUnavailable":
    "O envio de push não está configurado neste servidor bex",
  "notifications.pushUnavailableHint":
    "Você já pode preparar e salvar a política, mas os dispositivos registrados não receberão notificações até que um operador configure o provedor de push.",
  "notifications.webPushTitle": "Notificações do navegador",
  "notifications.webPushDescription":
    "Receba os mesmos alertas neste navegador. Os filtros de eventos e os horários de silêncio são os que você definiu em Push no celular — não existe uma segunda política.",
  "notifications.webPushUnsupported":
    "Este navegador não oferece suporte a web push.",
  "notifications.webPushUnconfigured":
    "Este servidor bex não ativou o push no navegador.",
  "notifications.webPushDenied":
    "As notificações estão bloqueadas para este site. Permita-as nas configurações do navegador e tente novamente.",
  "notifications.webPushError":
    "Não foi possível atualizar as notificações do navegador. Tente novamente.",
  "notifications.webPushResumeRefused":
    "As notificações do navegador não foram reativadas quando você entrou.",
  "notifications.webPushOn":
    "Este navegador recebe os alertas deste workspace.",
  "notifications.webPushOff":
    "Este navegador não recebe os alertas deste workspace.",
  "notifications.webPushEnable": "Ativar neste navegador",
  "notifications.webPushDisable": "Desativar neste navegador",
  "notifications.pushEvents": "Filtros de eventos",
  "notifications.pushEventsHint":
    "Somente os tipos de evento selecionados com urgência igual ou superior à Urgência mínima podem gerar uma notificação push.",
  "notifications.pushEventNotSentYet":
    "Ainda não enviado: nada envia este evento hoje.",
  "notifications.pushEventNotSentYetShort": "Ainda não enviado",
  "notifications.pushEventFiltered":
    "Não enviado por push enquanto a Urgência mínima for {minimum}.",
  "notifications.pushFilteredTitle":
    "Alguns eventos selecionados não serão enviados por push",
  "notifications.pushFilteredEvent":
    "{event} é {urgency} e não será enviado por push enquanto a Urgência mínima for {minimum}.",
  "notifications.pushFilteredServiceEvent":
    "{service}: {event} é {urgency} e não será enviado por push enquanto a Urgência mínima deste serviço for {minimum}.",
  "notifications.pushOverrideFiltered_one":
    "{count} evento selecionado não será enviado por push para este serviço enquanto a Urgência mínima dele for {minimum}.",
  "notifications.pushOverrideFiltered_many":
    "{count} de eventos selecionados não serão enviados por push para este serviço enquanto a Urgência mínima dele for {minimum}.",
  "notifications.pushOverrideFiltered_other":
    "{count} eventos selecionados não serão enviados por push para este serviço enquanto a Urgência mínima dele for {minimum}.",
  "notifications.pushEventDeployFailed": "Deploy com falha",
  "notifications.pushEventServerFailed": "Serviço travou",
  "notifications.pushEventCronFailed": "Execução de cron com falha",
  "notifications.pushEventDeployStarted": "Deploy iniciado",
  "notifications.pushEventDeploySucceeded": "Deploy concluído com sucesso",
  "notifications.pushEventServerAvailable": "Serviço recuperado",
  "notifications.pushEventServiceSuspended": "Serviço suspenso",
  "notifications.pushEventServiceResumed": "Serviço retomado",
  "notifications.pushEventAgentNeedsDecision":
    "O agente precisa de uma decisão",
  "notifications.pushEventAgentPrReady": "PR do agente pronto",
  "notifications.pushEventAgentFailed": "Sessão do agente com falha",
  "notifications.pushEventAgentAutomationPaused": "Automação pausada",
  "notifications.pushEventPostgresUnavailable": "Banco de dados indisponível",
  "notifications.pushEventPostgresAvailable": "Banco de dados recuperado",
  "notifications.pushEventKeyValueUnhealthy": "Key Value instável",
  "notifications.pushEventKeyValueAvailable": "Key Value recuperado",
  "notifications.pushEventPostgresBackupFailed":
    "Backup do banco de dados com falha",
  "notifications.pushEventPostgresRestoreFailed":
    "Restauração do banco de dados com falha",
  "notifications.pushEventPostgresUpgradeFailed":
    "Atualização do banco de dados com falha",
  "notifications.pushMinimumUrgency": "Urgência mínima",
  "notifications.pushUrgencyRoutine": "Rotina",
  "notifications.pushUrgencyImportant": "Importante",
  "notifications.pushUrgencyCritical": "Crítica",
  "notifications.pushTimezone": "Fuso horário IANA",
  "notifications.pushTimezonePlaceholder": "America/Los_Angeles",
  "notifications.pushMaxDeferral": "Adiamento máximo (horas)",
  "notifications.pushWorkingHours": "Horário de trabalho",
  "notifications.pushWorkingHoursHint":
    "Quando definido, alertas não críticos aguardam até um destes intervalos.",
  "notifications.pushQuietHours": "Horário de silêncio",
  "notifications.pushQuietHoursHint":
    "Alertas não críticos aguardam enquanto um intervalo de silêncio estiver ativo.",
  "notifications.weekdayMonday": "Seg",
  "notifications.weekdayTuesday": "Ter",
  "notifications.weekdayWednesday": "Qua",
  "notifications.weekdayThursday": "Qui",
  "notifications.weekdayFriday": "Sex",
  "notifications.weekdaySaturday": "Sáb",
  "notifications.weekdaySunday": "Dom",
  "notifications.pushRangeStart": "Início do intervalo",
  "notifications.pushRangeEnd": "Fim do intervalo",
  "notifications.pushRemoveRange": "Remover intervalo de tempo",
  "notifications.pushAddRange": "Adicionar intervalo de tempo",
  "notifications.pushOverrides": "Substituições por serviço",
  "notifications.pushOverridesHint":
    "Campos omitidos herdam as configurações acima; uma lista de eventos vazia e explícita silencia esse serviço.",
  "notifications.pushRemoveOverride": "Remover substituição do serviço",
  "notifications.pushOverrideEnabled": "Entrega",
  "notifications.pushInherit": "Herdar",
  "notifications.pushOn": "Ativado",
  "notifications.pushOff": "Desativado",
  "notifications.pushExactEvents": "Substituir por uma lista exata de eventos",
  "notifications.pushAddOverride": "Adicionar uma substituição de serviço…",
  "notifications.pushSave": "Salvar configurações de push",
  "notifications.pushUnsaved": "Alterações não salvas",
  "notifications.pushDiscardTitle":
    "Descartar as alterações nas configurações de push?",
  "notifications.pushDiscardBody":
    "Estas alterações não foram salvas e serão perdidas se você sair.",
  "notifications.pushKeepEditing": "Continuar editando",
  "notifications.pushDiscard": "Descartar e sair",
  "notifications.pushSaved": "Configurações de push salvas",
  "notifications.pushUpdateError":
    "Não foi possível salvar as configurações de push",
  "notifications.pushErrorTitle":
    "Não foi possível carregar as configurações de push",
  "notifications.pushInvalidTimezone":
    "Informe um fuso horário IANA válido, como America/Los_Angeles.",
  "notifications.pushInvalidDeferral":
    "O adiamento máximo deve estar entre 0,5 e 168 horas.",
  "notifications.pushInvalidEvents":
    "O filtro de eventos contém um valor não compatível.",
  "notifications.pushInvalidUrgency": "Selecione uma urgência válida.",
  "notifications.pushInvalidRange":
    "Todo intervalo de tempo precisa de dias da semana, horários de início/fim válidos e extremidades diferentes.",
  "notifications.pushTooManyRules":
    "Há intervalos de agenda ou substituições de serviço demais.",
  "notifications.pushInvalidService":
    "As substituições de serviço devem ser únicas e referenciar um serviço válido.",
  "notifications.pushEmptyOverride":
    "Cada substituição de serviço deve alterar a entrega, a urgência ou os eventos.",
  "notifications.workspaceTitle": "Notificações",
  "notifications.workspaceDescription":
    "Padrões para todos os serviços. Um serviço pode substituí-los em suas Configurações.",
  "notifications.workspaceReadOnly":
    "Somente administradores do workspace podem alterar estes padrões.",
  "notifications.workspaceEmailLabel": "Notificações por e-mail",
  "notifications.workspaceEmailHint":
    "Desativado, nenhum e-mail de notificação é enviado, independentemente da configuração de um serviço.",
  "notifications.slackLabel": "Slack",
  "notifications.slackHint":
    "Publique as notificações deste workspace em um canal do Slack.",
  "notifications.slackConnectedHint": "Publicando em #{channel} de {team}.",
  "notifications.slackBrokenHint":
    "O Slack recusou a última mensagem para #{channel} de {team}. Reconecte para retomar.",
  "notifications.slackConnect": "Conectar o Slack",
  "notifications.slackReconnect": "Reconectar",
  "notifications.slackDisconnect": "Desconectar",
  "notifications.slackDisconnectTitle": "Desconectar o Slack?",
  "notifications.slackDisconnectBody":
    "As notificações deixam de ser publicadas em #{channel} e o bex exclui o webhook armazenado.",
  "notifications.slackDisconnectCancel": "Cancelar",
  "notifications.slackDisconnected": "Slack desconectado",
  "notifications.slackConnectFailed":
    "Não foi possível iniciar a conexão com o Slack. Tente novamente.",
  "notifications.slackDisconnectFailed":
    "Não foi possível desconectar o Slack. Tente novamente.",
  "notifications.slackResultConnected": "O Slack está conectado.",
  "notifications.slackResultDismiss": "Dispensar",
  "notifications.slackErrorRestart":
    "Este link do Slack expirou, já foi usado ou foi iniciado por outro usuário. Comece de novo com Conectar o Slack.",
  "notifications.slackErrorNotAdmin":
    "Somente administradores do workspace podem conectar o Slack.",
  "notifications.slackErrorLoginRequired":
    "Entre novamente no bex com um método de login que este workspace permite e comece de novo com Conectar o Slack.",
  "notifications.slackErrorDeclined": "O Slack não concluiu a autorização.",
  "notifications.slackErrorFailed":
    "Não foi possível conectar o Slack. Tente novamente.",
  "notifications.workspaceLevelLabel": "Notificações padrão dos serviços",
  "notifications.workspaceLevelHint":
    "O que os serviços que usam o padrão do workspace enviam.",
  "notifications.levelAll": "Todas as notificações",
  "notifications.levelAllHint":
    "Falhas, além de deploys iniciando e entrando no ar, e recuperações.",
  "notifications.levelFailure": "Somente notificações de falha",
  "notifications.levelFailureHint":
    "Deploys com falha, serviços instáveis, execuções de cron com falha, discos cheios.",
  "notifications.levelNone": "Nenhuma",
  "notifications.levelNoneHint": "Não enviar notificações para estes serviços.",
  "notifications.workspaceSave": "Salvar",
  "notifications.workspaceSaved": "Padrões de notificação salvos",
  "notifications.workspaceSaveFailed":
    "Não foi possível salvar os padrões de notificação. Tente novamente.",
  "notifications.workspaceLoadFailed":
    "Não foi possível carregar os padrões de notificação do workspace.",
  "notifications.workspaceRetry": "Tentar novamente",
  "notifications.overridesTitle": "Substituições de notificação",
  "notifications.overridesDescription":
    "Serviços com uma configuração de notificação própria, usada em vez do padrão do workspace.",
  "notifications.overridesEmpty":
    "Nenhum serviço substitui o padrão do workspace.",
  "notifications.overridesError":
    "Não foi possível carregar os serviços que substituem o padrão.",
};

export default ptNotifications;

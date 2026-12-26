const ptObservability: Record<string, string> = {
  "observability.pageTitle": "Observabilidade",
  "observability.title": "Fluxos de logs",
  "observability.description":
    "Encaminhe os logs dos seus serviços bex para um provedor de logs de terceiros. Estas configurações se aplicam a todos os serviços.",
  "observability.learnMore": "Saiba mais.",
  "observability.defaultLabel": "Destino padrão",
  "observability.defaultHelp":
    "Os serviços do workspace encaminharão os logs para este destino por padrão. Você pode substituir isso por serviço.",
  "observability.setDefault": "Definir padrão",
  "observability.manage": "Gerenciar fluxo de logs",
  "observability.edit": "Editar fluxo de logs",
  "observability.delete": "Excluir fluxo de logs",
  "observability.adminOnly": "Isso requer permissões de administrador",
  "observability.overridesLabel": "Substituições",
  "observability.overridesHelp":
    "Estes serviços têm substituições de fluxo de logs configuradas.",
  "observability.searchOverrides": "Pesquisar substituições",
  "observability.colService": "Serviço",
  "observability.colEndpoint": "Endpoint de logs",
  "observability.excluded": "Excluído",
  "observability.resetToDefault": "Redefinir para o padrão",
  "observability.tokenNone": "Nenhum",
  "observability.fieldTokenShort": "Token",
  "observability.errorTitle": "Não foi possível carregar os fluxos de logs",
  "observability.errorBody": "Tente novamente em instantes.",
  "observability.forbiddenTitle": "Você não pode ver os fluxos de logs",
  "observability.forbiddenBody": "Peça acesso a um administrador do workspace.",
  "observability.deleteTitle": "Excluir fluxo de logs",
  "observability.deleteBody":
    "Os serviços deixarão de encaminhar logs para {endpoint}, a menos que um serviço substitua o padrão. Isso não pode ser desfeito.",
  "observability.deleteConfirm": "Excluir fluxo de logs",
  "observability.resetTitle": "Redefinir para o fluxo de logs padrão",
  "observability.resetBody":
    "{name} encaminhará seus logs para o padrão do workspace, {endpoint}.",
  "observability.resetBodyNoDefault":
    "{name} não encaminhará logs, porque o workspace não tem um destino padrão.",
  "observability.resetBodyPostgres":
    "{name} encaminhará seus logs para o destino do seu Postgres, {endpoint}.",
  "observability.resetBodyPostgresDrop":
    "{name} não encaminhará logs, porque seu Postgres não encaminha nenhum.",
  "observability.resetConfirm": "Confirmar e redefinir",
  "observability.addTitle": "Adicionar fluxo de logs",
  "observability.editTitle": "Editar fluxo de logs",
  "observability.dialogDescription":
    "Endpoints syslog (HOST:PORT) recebem linhas RFC 5424 sobre TCP criptografado com TLS. Endpoints HTTPS do Datadog e do Loggly recebem JSON sobre HTTPS.",
  "observability.fieldEndpoint": "Endpoint de logs",
  "observability.fieldEndpointPlaceholder":
    "por exemplo, logs.papertrailapp.com:34302",
  "observability.endpointInvalid":
    "O valor deve estar no formato host:porta (por exemplo, logs.papertrailapp.com:34302) ou ser uma URL http(s):// completa",
  "observability.fieldToken": "Token (opcional)",
  "observability.fieldTokenPlaceholder": "por exemplo, tok_123",
  "observability.fieldTokenStoredPlaceholder": "•••••• (salvo)",
  "observability.fieldTokenHelp":
    "O bex envia o token com cada linha de log, se você definir um.",
  "observability.fieldTokenKeep":
    "Há um token salvo. Deixe em branco para mantê-lo.",
  "observability.fieldTokenWillDrop":
    "O token salvo é removido quando o endpoint muda. Informe um token para continuar enviando um.",
  "observability.docsLink": "Saiba mais sobre tokens na nossa documentação.",
  "observability.cancel": "Cancelar",
  "observability.saveChanges": "Salvar alterações",
  "observability.addStream": "Adicionar fluxo de logs",
  "observability.overrideTitle": "Substituir o fluxo de logs padrão",
  "observability.overrideDescription":
    "Escolha um serviço e depois para onde vão os logs dele.",
  "observability.overrideDescriptionFor":
    "Escolha para onde vão os logs de {name}.",
  "observability.fieldService": "Serviço",
  "observability.fieldServicePlaceholder": "Selecione um serviço",
  "observability.overrideChoice":
    "Enviar para um novo fluxo de logs ou descartar os logs deste serviço",
  "observability.choiceSend": "Encaminhar para outro destino",
  "observability.choiceSendHint":
    "Encaminha os logs do serviço para um fluxo de logs específico, substituindo o padrão do workspace (se definido).",
  "observability.choiceDrop": "Não encaminhar os logs deste serviço",
  "observability.choiceDropHint":
    "Não encaminha os logs do serviço para nenhum fluxo, substituindo o padrão do workspace (se definido).",
  "observability.planScale": "Scale",
  "observability.planPro": "Pro",
  "observability.saveOverride": "Salvar substituição",
  "observability.defaultSaved": "Fluxo de logs salvo",
  "observability.defaultSaveError": "Não foi possível salvar o fluxo de logs",
  "observability.defaultDeleted": "Fluxo de logs excluído",
  "observability.defaultDeleteError":
    "Não foi possível excluir o fluxo de logs",
  "observability.overrideSaved": "Substituição salva",
  "observability.overrideSaveError": "Não foi possível salvar a substituição",
  "observability.overrideReset": "Redefinido para o padrão do workspace",
  "observability.overrideResetError":
    "Não foi possível redefinir a substituição",
  "observability.serviceTitle": "Fluxo de logs",
  "observability.serviceDescription":
    "Encaminhe os logs dos serviços do bex para o seu provedor de logs externo.",
  "observability.serviceDestinationLabel": "Destino",
  "observability.serviceDestinationHelp":
    "Use o log stream padrão do seu workspace ou substitua-o para este serviço.",
  "observability.serviceEndpointLabel": "Endpoint de logs",
  "observability.serviceNoneExclude": "Nenhum - excluir logs",
  "observability.serviceOverrides": "Substitui o padrão do workspace",
  "observability.serviceSetByDefault": "Definido pelo padrão do workspace",
  "observability.serviceSetByPostgres":
    "Definido pelo fluxo de logs do Postgres",
  "observability.serviceUsingDefault": "Usando o padrão do workspace",
  "observability.serviceMenu": "Substituir o log stream do serviço",
  "observability.serviceOverride": "Substituir",
  "observability.metricsTitle": "Stream de métricas",
  "observability.metricsDescription":
    "Envie as métricas dos seus serviços em formato OpenTelemetry para o seu provedor de observabilidade.",
  "observability.metricsDestinationLabel": "Destino",
  "observability.metricsDestinationHelp":
    "Os serviços do workspace enviarão métricas para este destino.",
  "observability.metricsAdd": "Adicionar destino",
  "observability.metricsManage": "Gerenciar destino de métricas",
  "observability.metricsEdit": "Editar destino",
  "observability.metricsDelete": "Excluir destino",
  "observability.metricsEndpoint": "Endpoint",
  "observability.metricsNeedPro":
    "Envie as métricas dos serviços ao seu provedor de observabilidade com o plano Professional.",
  "observability.metricsUpgrade": "Fazer upgrade",
  "observability.metricsAddTitle": "Adicionar stream de métricas",
  "observability.metricsEditTitle": "Editar stream de métricas do {provider}",
  "observability.metricsDialogDescription":
    "O bex envia as métricas OpenTelemetry dos seus serviços a este destino em poucos minutos.",
  "observability.metricsProvider": "Provedor de observabilidade",
  "observability.metricsProviderPlaceholder": "Selecione um provedor",
  "observability.metricsSelect": "Selecione {field}",
  "observability.metricsRequired": "Campo obrigatório",
  "observability.metricsUrlInvalid": "URL inválida",
  "observability.metricsTokenStoredPlaceholder":
    "Deixe em branco para manter o token salvo",
  "observability.metricsTokenKeep":
    "Há um token salvo. Deixe em branco para mantê-lo.",
  "observability.metricsAddConfirm": "Adicionar destino",
  "observability.metricsDeleteTitle": "Excluir stream de métricas",
  "observability.metricsDeleteBody":
    "Os serviços deixarão de enviar métricas ao {provider}. Isso não pode ser desfeito.",
  "observability.metricsDeleteConfirm": "Excluir stream de métricas",
  "observability.metricsAdded":
    "Stream de métricas adicionado. Seu provedor começará a receber as métricas em poucos minutos.",
  "observability.metricsUpdated":
    "Stream de métricas atualizado. As alterações entram em vigor em poucos minutos.",
  "observability.metricsRemoved":
    "Stream de métricas removido. As alterações entram em vigor em poucos minutos.",
  "observability.metricsSaveError":
    "Não foi possível salvar o stream de métricas.",
  "observability.metricsDeleteError":
    "Não foi possível excluir o stream de métricas.",
};

export default ptObservability;

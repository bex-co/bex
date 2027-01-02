const ptLogs: Record<string, string> = {
  "logs.rangeLabel": "Intervalo do histórico de logs",
  "logs.rangeLiveTail": "Ao vivo",
  "logs.retentionWindow_one":
    "Os logs são mantidos por {count} dia no plano {plan}.",
  "logs.retentionWindow_many":
    "Os logs são mantidos por {count} de dias no plano {plan}.",
  "logs.retentionWindow_other":
    "Os logs são mantidos por {count} dias no plano {plan}.",
  "logs.retentionUpgrade_one":
    "Faça upgrade para {plan} para manter {count} dia.",
  "logs.retentionUpgrade_many":
    "Faça upgrade para {plan} para manter {count} de dias.",
  "logs.retentionUpgrade_other":
    "Faça upgrade para {plan} para manter {count} dias.",
  "logs.typeLabel": "Tipo de log",
  "logs.typeAll": "Todos os logs",
  "logs.typeApplication": "Logs da aplicação",
  "logs.typeRequest": "Logs de requisições",
  "logs.typeRequestPlanRequired": "Requer o plano Pro ou superior.",
  "logs.typeRequestUpgrade": "Faça upgrade do plano",
  "logs.levelLabel": "Nível",
  "logs.levelAll": "Todos os níveis",
  "logs.methodLabel": "Método",
  "logs.methodAll": "Todos os métodos",
  "logs.statusCodeLabel": "Código de status",
  "logs.statusCodeAll": "Todos os status",
  "logs.instanceLabel": "Instância",
  "logs.instanceAll": "Todas as instâncias",
  "logs.filterByInstance": "Filtrar logs pela instância {instance}",
  "logs.pathLabel": "Caminho da requisição",
  "logs.filtersButton": "Filtros",
  "logs.chipRemove": "Remover filtro {label}",
  "logs.addFilter": "Adicionar um filtro",
  "logs.commonFilterValues": "Valores de filtro comuns",
  "logs.syntaxTips": "Dicas de sintaxe",
  "logs.enterToAddFilter": "Pressione {key} para adicionar como filtro",
  "logs.enterToSearch": "Pressione {key} para pesquisar",
  "logs.arrowsToNavigate": "Pressione {key} para navegar pelas opções",
  "logs.filterValueLabel": "Valor do filtro {label}",
  "logs.pathPlaceholder": "Filtrar por caminho",
  "logs.hostLabel": "Host da requisição",
  "logs.hostPlaceholder": "Filtrar por host",
  "logs.liveUnsupported":
    "O acompanhamento ao vivo não está disponível — método, status, caminho e host filtram logs de requisições, então os logs do app não podem ser acompanhados com eles.",
  "logs.storeRequiredTitle":
    "Os logs de requisições precisam do armazenamento de logs",
  "logs.storeRequiredBody":
    "Os logs de requisições e os filtros de nível/status/método/caminho leem do armazenamento de logs durável, que não está configurado aqui. Eles ficam disponíveis onde o armazenamento estiver conectado.",
  "logs.requestPlanTitle": "Os logs de requisições HTTP exigem o plano Pro",
  "logs.requestPlanBody":
    "Os logs de requisições estão disponíveis no plano Pro e superiores. Este workspace está no plano Hobby, então mostra apenas logs da aplicação e de build.",
  "logs.searchPlaceholder": "Pesquisar logs",
  "logs.linesLabel": "Linhas de log",
  "logs.linesKeysHint":
    "Use as setas e Page Up/Page Down para rolar, Tab para passar entre as linhas, Enter para mostrar só a instância dessa linha e Shift+F10 para abrir o menu dela.",
  "logs.linesKeysShort":
    "↑↓ PgUp PgDn rolar · Tab: próxima linha · Enter: só esta instância · Shift+F10: menu",
  "logs.returnToBottom": "Voltar ao fim",
  "logs.returnToTop": "Voltar ao topo",
  "logs.newLogs": "Logs novos",
  "logs.newLogsCount_one": "{count}+ log novo",
  "logs.newLogsCount_many": "{count}+ de logs novos",
  "logs.newLogsCount_other": "{count}+ logs novos",
  "logs.newLogsInLiveTail": "Há logs novos ao vivo",
  "logs.switchToLiveTail": "Mudar para Ao vivo",
  "logs.dismiss": "Dispensar",
  "logs.lineMenu": "Opções da linha",
  "logs.copyLogLine": "Copiar linha de log",
  "logs.lineCopied": "Copiado!",
  "logs.lineCopyFailed": "Não foi possível copiar a linha de log",
  "logs.viewInContext": "Ver no contexto",
  "logs.sshIntoInstance": "Acessar a instância por SSH",
  "logs.sshInstanceNotRunning":
    "Você só pode acessar por SSH instâncias em execução. Esta não está disponível.",
  "logs.linesKeysHintMenu":
    "Use as setas e Page Up/Page Down para rolar, Tab para passar entre as linhas e Shift+F10 para abrir o menu de uma linha.",
  "logs.linesKeysShortMenu":
    "↑↓ PgUp PgDn rolar · Tab: próxima linha · Shift+F10: menu",
  "logs.themeSettings": "Configurações de tema",
  "logs.endOfLog": "Fim do log",
  "logs.loading": "Carregando logs…",
  "logs.loadingOlder": "Carregando logs mais antigos…",
  "logs.loadOlder": "Carregar mais antigos",
  "logs.truncatedNotice":
    "Apenas parte deste intervalo de tempo foi carregada. Carregue os mais antigos para continuar.",
  "logs.partialSearchNotice":
    "Até agora só a parte mais recente deste intervalo foi pesquisada — carregue os mais antigos para continuar pesquisando.",
  "logs.streaming": "Ao vivo — recebendo novas linhas",
  "logs.disconnected": "Acompanhamento ao vivo desconectado — reconectando…",
  "logs.tailRefused": "Acompanhamento ao vivo interrompido: {reason}",
  "logs.emptyTitle": "Nenhum log neste intervalo de tempo",
  "logs.emptyFilteredBody": "Nenhum log corresponde a estes filtros.",
  "logs.emptyFilteredTitle": "Nenhum log correspondente",
  "logs.errorTitle": "Algo deu errado ao carregar seus logs",
  "logs.errorBody": "Atualize a página para tentar novamente.",
  "logs.errorTimeout":
    "Sua pesquisa expirou. Tente restringir o intervalo de tempo.",
  "logs.errorUnavailable":
    "Os logs estão temporariamente indisponíveis. Tente novamente em alguns minutos.",
  "logs.errorNotFound":
    "Este recurso não existe mais, então não há logs para mostrar.",
  "logs.errorForbidden": "Você não tem permissão para ver estes logs.",
  "logs.errorRateLimited":
    "Muitas solicitações de logs. Aguarde um momento e tente novamente.",
  "logs.filtersDone": "Concluído",
  "logs.emptyBodyRange":
    "Tente um intervalo maior ou mude para Ao vivo para acompanhar as novas linhas.",
  "logs.newestTitle": "Nenhum log para mostrar",
  "logs.newestBody":
    "Tente ampliar o intervalo de tempo ou confirme que o serviço está em execução e emitindo logs.",
  "logs.newestCaptured": "Os logs mais recentes foram capturados {ago}.",
  "logs.newestCapturedJustNow":
    "Os logs mais recentes foram capturados há menos de um minuto.",
  "logs.newestJump": "Ir para os logs mais recentes",
  "logs.retentionEmptyTitle_one": "Nenhum log no último {count} dia",
  "logs.retentionEmptyTitle_many": "Nenhum log nos últimos {count} dias",
  "logs.retentionEmptyTitle_other": "Nenhum log nos últimos {count} dias",
  "logs.retentionEmptyBody_one":
    "Seu workspace mantém os logs por {count} dia.",
  "logs.retentionEmptyBody_many":
    "Seu workspace mantém os logs por {count} dias.",
  "logs.retentionEmptyBody_other":
    "Seu workspace mantém os logs por {count} dias.",
  "logs.retentionEmptyUpgrade":
    "Se você precisa manter os logs por mais tempo, considere {link}.",
  "logs.retentionEmptyUpgradeLink": "fazer upgrade do plano",
  "logs.retentionEmptyStream":
    "Se você precisa manter os logs por mais tempo, considere {link}",
  "logs.retentionEmptyStreamLink":
    "enviar seus logs para um provedor compatível com syslog.",
  "logs.retentionEmptyRuntime":
    "Se você esperava ver logs recentes, algo pode estar impedindo que eles sejam emitidos. Verifique se o serviço está implantado e em execução.",
  "logs.rangeEmptyTitle": "Nenhum log para mostrar",
  "logs.rangeEmptyLive":
    "Novas entradas de log que correspondam à sua pesquisa aparecerão aqui.",
  "logs.rangeEmptyEnded":
    "Nenhum log foi encontrado no intervalo de tempo selecionado.",
  "logs.rangeEmptyExpired": "O intervalo de tempo está fora do seu {link}",
  "logs.rangeEmptyExpiredLink": "período de retenção de logs.",
  "logs.rangeEmptyExpiredUpgrade": "Considere {link}.",
  "logs.rangeEmptyExpiredUpgradeLink": "fazer upgrade do seu workspace",
  "logs.rangeEmptyExpiredStream": "Considere configurar um {stream}.",
  "logs.rangeEmptyExpiredStreamOrUpgrade":
    "Considere configurar um {stream} ou {upgrade}.",
  "logs.rangeEmptyExpiredStreamLink": "fluxo de logs",
  "logs.retentionEnd":
    "Não há mais logs para mostrar. Entradas mais antigas excedem o {link}",
  "logs.retentionEndLink": "período de retenção de logs da sua conta.",
  "logs.retentionEndStream": "Considere configurar um {link}",
  "logs.retentionEndStreamLink": "fluxo de logs.",
  "logs.allMatchingLoadedSingle":
    "Todos os logs correspondentes foram carregados",
  "logs.allMatchingLoaded_one": "{count} log correspondente carregado",
  "logs.allMatchingLoaded_many":
    "Todos os {count} de logs correspondentes foram carregados",
  "logs.allMatchingLoaded_other":
    "Todos os {count} logs correspondentes foram carregados",
  "logs.openInMetrics": "Abrir em métricas",
  "logs.clearFilters": "Limpar filtros",
  "logs.observabilityViewEyebrow": "Visualização de observabilidade",
  "logs.applicationLogsTitle": "Logs de aplicação",
  "logs.requestLogsTitle": "Logs de requisições",
  "logs.projectScopeEmptyTitle":
    "Ainda não há nada para ler nesta visualização",
  "logs.projectScopeEmptyBody":
    "Esta visualização lê os serviços, cron jobs, bancos de dados Postgres e instâncias Key Value do projeto, e ainda não inclui nenhum.",
  "logs.projectRequestScopeEmptyBody":
    "Os logs de requisições leem os serviços web do projeto, e ainda não há nenhum nesta visualização.",
  "logs.tooManyResourcesTitle": "Recursos demais",
  "logs.tooManyResourcesBody":
    "Os logs podem mostrar até 100 recursos por vez. Use filtros para restringir esta visualização por ambiente, tipo de recurso ou recurso.",
  "logs.projectEmptyTitle": "Nenhum log neste intervalo",
  "logs.projectEmptyBody":
    "Nenhum recurso desta visualização registrou nada no intervalo selecionado.",
  "logs.missingViewWarning":
    "Não foi possível carregar essa pesquisa salva. Mostrando todos os logs.",
  "logs.projectNoResources": "Este projeto ainda não tem recursos com logs.",
  "logs.newView": "Nova visualização",
  "logs.newViewTypeHeading": "Tipo",
  "logs.editView": "Editar visualização",
  "logs.duplicateView": "Duplicar",
  "logs.deleteView": "Excluir visualização",
  "logs.deleteViewBody":
    "A visualização “{name}” será removida para todos no projeto. Esta ação não pode ser desfeita.",
  "logs.deleteViewConfirm": "Excluir",
  "logs.deleteViewFailed": "Algo deu errado ao excluir esta visualização.",
  "logs.duplicateViewFailed":
    "Não foi possível duplicar esta visualização. Tentar novamente?",
  "logs.editViewTitle": "Editar visualização",
  "logs.newViewTitle": "Nova visualização",
  "logs.viewNameLabel": "Nome",
  "logs.viewNameRequired": "Dê um nome à visualização.",
  "logs.viewNameInUse": "Outra visualização deste projeto já tem este nome.",
  "logs.viewFiltersLabel": "Filtros",
  "logs.viewAddFilter": "Adicionar filtro",
  "logs.viewNoFilters": "Sem filtros. Mostrando todos os logs.",
  "logs.viewFieldRequestGrouping": "Agrupar solicitações",
  "logs.viewNoFiltersMetrics":
    "Sem filtros. Mostrando todas as métricas com as configurações padrão.",
  "logs.viewSharedNotice":
    "Editar os filtros atualizará a visualização para todos no projeto.",
  "logs.viewSaveFailed":
    "Não foi possível salvar a visualização. Tente novamente.",
  "logs.viewClose": "Fechar",
  "logs.viewDone": "Concluir",
  "logs.viewFilterField": "Campo",
  "logs.viewFilterOperator": "Operador",
  "logs.viewFilterValuesFor": "Valores de {field}",
  "logs.viewRemoveFilter": "Remover o filtro {field}",
  "logs.viewOperatorIs": "é",
  "logs.viewOperatorIsOneOf": "é um de",
  "logs.viewOperatorIsNotOneOf": "não é um de",
  "logs.viewOperatorContains": "contém",
  "logs.viewValuesPlaceholder": "Selecionar…",
  "logs.viewNoResources": "Não há recursos neste projeto",
  "logs.viewValueSearch": "Pesquise ou digite um valor",
  "logs.viewValueAdd": "Adicionar “{value}”",
  "logs.viewValuesLoading": "Lendo os logs do projeto…",
  "logs.viewValuesUnavailable":
    "Não foi possível ler os logs do projeto. Digite um valor para adicioná-lo.",
  "logs.viewValuesNoneSeen":
    "Nenhum nos logs do projeto dos últimos 7 dias. Digite um valor para adicioná-lo.",
  "logs.viewFieldEnvironment": "Ambiente",
  "logs.viewUnknownEnvironment": "Ambiente desconhecido",
  "logs.viewFieldResource": "Recurso",
  "logs.viewFieldResourceType": "Tipo de recurso",
  "logs.viewFieldText": "Busca de texto",
  "logs.viewFieldTimeRange": "Intervalo de tempo",
  "logs.viewResourceTypeService": "Serviços",
  "logs.viewResourceTypeCronJob": "Cron jobs",
  "logs.viewResourceTypePostgres": "Postgres",
  "logs.viewResourceTypeKeyValue": "Key Value",
  "logs.lineLevel": "Nível: {level}",
  "logs.copied": "Logs copiados",
  "logs.copyFailed": "Não foi possível copiar os logs",
  "logs.copyLogs": "Copiar logs",
  "logs.downloadLogs": "Baixar logs",
  "logs.downloadedLogs": "Logs baixados",
  "logs.downloadEmpty": "Nenhum log para baixar",
  "logs.downloadFailedItem": "Falha ao baixar",
  "logs.downloadFailed": "Falha ao baixar os logs",
  "logs.downloadTruncated":
    "As primeiras {lines} linhas foram baixadas. Reduza o intervalo de tempo para obter o restante.",
  "logs.downloadExpired_one": "Os logs expiram após {count} dia",
  "logs.downloadExpired_many": "Os logs expiram após {count} de dias",
  "logs.downloadExpired_other": "Os logs expiram após {count} dias",
  "logs.options": "Opções de log",
  "logs.orderBy": "Ordenar por",
  "logs.orderAscending": "Crescente",
  "logs.orderDescending": "Decrescente",
  "logs.display": "Exibição:",
  "logs.displaySettings": "Configurações de exibição",
  "logs.expandEverything": "Expandir tudo",
  "logs.expandErrors": "Expandir erros",
  "logs.collapseEverything": "Recolher tudo",
  "logs.maximize": "Maximizar",
  "logs.minimize": "Sair da tela cheia",
  "logs.maximizeHint": "Maximizar (M)",
  "logs.minimizeHint": "Sair da tela cheia (M ou Esc)",
  "logs.clearedTitle": "Logs limpos",
  "logs.clearedBody": "As novas linhas aparecem aqui conforme chegam.",
  "logs.clearedRestore": "Mostrar linhas anteriores",
  "logs.clearLogs": "Limpar logs",
};

export default ptLogs;

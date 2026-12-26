const pt: Record<string, string> = {
  "sandboxGroupPages.navSandboxes": "Sandboxes",
  "sandboxGroupPages.navSnapshots": "Snapshots",
  "sandboxGroupPages.navImages": "Imagens",
  "sandboxGroupPages.navSettings": "Configurações",
  "sandboxGroupPages.navCredentials": "Credenciais",
  "sandboxGroupPages.credentialsTitle": "Intermediação de credenciais",
  "sandboxGroupPages.statusCreating": "Criando",
  "sandboxGroupPages.statusRunning": "Em execução",
  "sandboxGroupPages.statusResuming": "Retomando",
  "sandboxGroupPages.statusSuspending": "Suspendendo",
  "sandboxGroupPages.statusSuspended": "Suspenso",
  "sandboxGroupPages.statusErrored": "Com erro",
  "sandboxGroupPages.statusTerminated": "Encerrado",
  "sandboxGroupPages.rangeLabel": "Intervalo de tempo",
  "sandboxGroupPages.rangeHour": "Última hora",
  "sandboxGroupPages.rangeDay": "Últimas 24 horas",
  "sandboxGroupPages.rangeWeek": "Últimos 7 dias",
  "sandboxGroupPages.rangeMonth": "Últimos 30 dias",
  "sandboxGroupPages.rangeAll": "Todo o período",
  "sandboxGroupPages.searchSandboxes":
    "Pesquisar por nome, ID do sandbox ou status",
  "sandboxGroupPages.searchSnapshots": "Pesquisar snapshots",
  "sandboxGroupPages.searchImages": "Pesquisar imagens",
  "sandboxGroupPages.pauseLive": "Pausar atualizações ao vivo",
  "sandboxGroupPages.resumeLive": "Retomar atualizações ao vivo",
  "sandboxGroupPages.showHideColumns": "Mostrar ou ocultar colunas",
  "sandboxGroupPages.summaryTotal": "Total",
  "sandboxGroupPages.summaryErrored": "Com erro",
  "sandboxGroupPages.summaryErroredTip":
    "Proporção de sandboxes no intervalo de tempo que terminaram com erro.",
  "sandboxGroupPages.summaryRunning": "Em execução",
  "sandboxGroupPages.summaryRunningTip":
    "Sendo criados, em execução, sendo retomados ou sendo suspensos agora, qualquer que seja o intervalo de tempo. Eles contam para o limite de concorrência.",
  "sandboxGroupPages.loadRunsError":
    "Não foi possível carregar as execuções de sandboxes",
  "sandboxGroupPages.runsChartLabel":
    "Execuções de sandboxes encerradas: {succeeded} bem-sucedidas, {errored} com erro",
  "sandboxGroupPages.runsSucceeded": "Bem-sucedidas",
  "sandboxGroupPages.runsErrored": "Com erro",
  "sandboxGroupPages.selectedCount_one": "{count} sandbox selecionado",
  "sandboxGroupPages.selectedCount_many": "{count} de sandboxes selecionados",
  "sandboxGroupPages.selectedCount_other": "{count} sandboxes selecionados",
  "sandboxGroupPages.suspendSelected": "Suspender",
  "sandboxGroupPages.suspendTitle_one": "Suspender {count} sandbox",
  "sandboxGroupPages.suspendTitle_many": "Suspender {count} de sandboxes",
  "sandboxGroupPages.suspendTitle_other": "Suspender {count} sandboxes",
  "sandboxGroupPages.suspendDescriptionNamed":
    "Suspender {name}? Os comandos e shells em execução serão desconectados. Os arquivos de cada sandbox são mantidos e seus comandos em execução são encerrados; a próxima conexão o retoma.",
  "sandboxGroupPages.suspendDescription_one":
    "Suspender {count} sandbox? Os comandos e shells em execução serão desconectados. Os arquivos de cada sandbox são mantidos e seus comandos em execução são encerrados; a próxima conexão o retoma.",
  "sandboxGroupPages.suspendDescription_many":
    "Suspender {count} de sandboxes? Os comandos e shells em execução serão desconectados. Os arquivos de cada sandbox são mantidos e seus comandos em execução são encerrados; a próxima conexão o retoma.",
  "sandboxGroupPages.suspendDescription_other":
    "Suspender {count} sandboxes? Os comandos e shells em execução serão desconectados. Os arquivos de cada sandbox são mantidos e seus comandos em execução são encerrados; a próxima conexão o retoma.",
  "sandboxGroupPages.suspendRequested_one":
    "Suspensão solicitada para {count} sandbox.",
  "sandboxGroupPages.suspendRequested_many":
    "Suspensão solicitada para {count} de sandboxes.",
  "sandboxGroupPages.suspendRequested_other":
    "Suspensão solicitada para {count} sandboxes.",
  "sandboxGroupPages.suspendFailed_one":
    "Não foi possível suspender {count} sandbox. {reason}",
  "sandboxGroupPages.suspendFailed_many":
    "Não foi possível suspender {count} de sandboxes. {reason}",
  "sandboxGroupPages.suspendFailed_other":
    "Não foi possível suspender {count} sandboxes. {reason}",
  "sandboxGroupPages.suspendErrorFallback":
    "Não foi possível suspender o sandbox. Tente novamente em instantes.",
  "sandboxGroupPages.sandboxNameWithId": "{name} ({id})",
  "sandboxGroupPages.terminateSelected": "Encerrar",
  "sandboxGroupPages.terminateTitle_one": "Encerrar {count} sandbox?",
  "sandboxGroupPages.terminateTitle_many": "Encerrar {count} de sandboxes?",
  "sandboxGroupPages.terminateTitle_other": "Encerrar {count} sandboxes?",
  "sandboxGroupPages.terminateDescription_one":
    "{count} sandbox para, e tudo o que estiver nele e não estiver em um snapshot será perdido.",
  "sandboxGroupPages.terminateDescription_many":
    "Os {count} de sandboxes param, e tudo o que estiver neles e não estiver em um snapshot será perdido.",
  "sandboxGroupPages.terminateDescription_other":
    "Os {count} sandboxes param, e tudo o que estiver neles e não estiver em um snapshot será perdido.",
  "sandboxGroupPages.terminateConfirm": "Encerrar",
  "sandboxGroupPages.terminateFailed_one":
    "Não foi possível encerrar {count} sandbox. Tente novamente.",
  "sandboxGroupPages.terminateFailed_many":
    "Não foi possível encerrar {count} de sandboxes. Tente novamente.",
  "sandboxGroupPages.terminateFailed_other":
    "Não foi possível encerrar {count} sandboxes. Tente novamente.",
  "sandboxGroupPages.terminateStarted_one": "Encerrando {count} sandbox",
  "sandboxGroupPages.terminateStarted_many": "Encerrando {count} de sandboxes",
  "sandboxGroupPages.terminateStarted_other": "Encerrando {count} sandboxes",
  "sandboxGroupPages.suspendSandbox": "Suspender sandbox",
  "sandboxGroupPages.terminateSandbox": "Encerrar sandbox",
  "sandboxGroupPages.sandboxActions": "Ações do sandbox",
  "sandboxGroupPages.loadSandboxError": "Não foi possível carregar o sandbox",
  "sandboxGroupPages.loadSandboxesError":
    "Não foi possível carregar os sandboxes",
  "sandboxGroupPages.noMatchingSandboxes": "Nenhum sandbox correspondente",
  "sandboxGroupPages.noMatchingSandboxesHelp":
    "Tente outra pesquisa ou amplie o intervalo de tempo.",
  "sandboxGroupPages.clearFilters": "Limpar filtros",
  "sandboxGroupPages.firstSandboxTitle": "Crie seu primeiro sandbox",
  "sandboxGroupPages.firstSandboxDescription":
    "Inicie um sandbox pela CLI ou configure seu código para criar sandboxes de forma programática com os SDKs de TypeScript e Python.",
  "sandboxGroupPages.starterCli": "CLI",
  "sandboxGroupPages.starterSdk": "SDK",
  "sandboxGroupPages.starterInstallCli":
    "Instale ou atualize para a CLI mais recente",
  "sandboxGroupPages.starterHomebrew": "Homebrew",
  "sandboxGroupPages.starterDirect": "Download direto",
  "sandboxGroupPages.starterLogin": "Faça login e use este workspace",
  "sandboxGroupPages.starterCreateSandbox":
    "Crie um sandbox com as configurações padrão",
  "sandboxGroupPages.starterApiKey": "Defina sua chave de API",
  "sandboxGroupPages.starterApiKeyHelp":
    "Execute isto no terminal em que você vai executar seu código. O SDK lê sua chave da variável de ambiente RENDER_API_KEY. Substitua o valor de exemplo por uma chave de API do bex.",
  "sandboxGroupPages.starterInstallSdk": "Configure um projeto e instale o SDK",
  "sandboxGroupPages.starterPythonNeeds":
    "Requer Python 3.10 ou posterior. -U atualiza um SDK mais antigo; a versão 1.4.0 e anteriores não têm suporte a sandboxes.",
  "sandboxGroupPages.starterNodeNeeds":
    "Requer Node.js 18 ou posterior. @latest também atualiza um SDK mais antigo que já esteja instalado.",
  "sandboxGroupPages.starterFirstSandboxFile":
    "Inicialize seu primeiro sandbox",
  "sandboxGroupPages.starterRun": "Execute seu código localmente",
  "sandboxGroupPages.starterTypeScript": "TypeScript",
  "sandboxGroupPages.starterPython": "Python",
  "sandboxGroupPages.colSandbox": "Sandbox",
  "sandboxGroupPages.colStatus": "Status",
  "sandboxGroupPages.colCreated": "Criado",
  "sandboxGroupPages.colDuration": "Duração",
  "sandboxGroupPages.colPlan": "Plano",
  "sandboxGroupPages.colSource": "Iniciado a partir de",
  "sandboxGroupPages.colActions": "Ações",
  "sandboxGroupPages.selectAll": "Selecionar todos os sandboxes desta página",
  "sandboxGroupPages.selectSandbox": "Selecionar {name}",
  "sandboxGroupPages.baseImage": "Imagem base",
  "sandboxGroupPages.importedImage": "Imagem importada",
  "sandboxGroupPages.previousPage": "Anterior",
  "sandboxGroupPages.nextPage": "Próxima",
  "sandboxGroupPages.switchedToRunning":
    "O sandbox selecionado parou. Mudamos para um que está em execução.",
  "sandboxGroupPages.copied": "Copiado",
  "sandboxGroupPages.copyError": "Não foi possível copiar",
  "sandboxGroupPages.copySandboxId": "Copiar ID do sandbox",
  "sandboxGroupPages.copySnapshotId": "Copiar ID do snapshot",
  "sandboxGroupPages.tabEvents": "Eventos",
  "sandboxGroupPages.tabDetails": "Detalhes",
  "sandboxGroupPages.tabLogs": "Logs",
  "sandboxGroupPages.tabShell": "Shell",
  "sandboxGroupPages.shellConnecting": "Conectando…",
  "sandboxGroupPages.shellConnected": "Conectado",
  "sandboxGroupPages.shellExited": "O shell foi encerrado.",
  "sandboxGroupPages.shellDisconnected": "O shell foi desconectado.",
  "sandboxGroupPages.shellCouldNotStart": "Não foi possível iniciar o shell.",
  "sandboxGroupPages.shellCouldNotStartRetry":
    "Não foi possível iniciar o shell. Tente novamente em instantes.",
  "sandboxGroupPages.shellStartNew": "Iniciar um novo shell",
  "sandboxGroupPages.shellEndRevoked": "Seu acesso a este sandbox terminou.",
  "sandboxGroupPages.shellEndStopped":
    "O sandbox parou de executar. Inicie um novo shell para retomá-lo.",
  "sandboxGroupPages.shellEndTimeout":
    "O shell atingiu o limite de tempo. Inicie um novo shell para continuar trabalhando.",
  "sandboxGroupPages.shellEndUnverified":
    "Não foi possível verificar seu acesso novamente, então o shell foi fechado. Inicie um novo shell para tentar de novo.",
  "sandboxGroupPages.shellEndIdle":
    "Fechado após {duration} sem atividade, para que o sandbox possa ser suspenso.",
  "sandboxGroupPages.shellLimited": "O acesso ao shell é limitado",
  "sandboxGroupPages.shellProtected": "Ambiente protegido",
  "sandboxGroupPages.shellForbidden":
    "Você não tem permissão para abrir um shell neste sandbox.",
  "sandboxGroupPages.shellSuspended": "Este sandbox está suspenso",
  "sandboxGroupPages.shellResumeAndOpen": "Retomar e abrir o shell",
  "sandboxGroupPages.shellUnavailable":
    "O shell no navegador não está ativado nesta plataforma. Conecte-se por SSH.",
  "sandboxGroupPages.shellStillResuming":
    "O sandbox ainda está sendo retomado. Tente novamente em instantes.",
  "sandboxGroupPages.shellGroupLimit":
    "Este grupo atingiu o limite de {limit} sandboxes em execução. Pare um e tente novamente.",
  "sandboxGroupPages.shellGroupLimitNoCount":
    "Este grupo atingiu o limite de sandboxes em execução. Pare um e tente novamente.",
  "sandboxGroupPages.shellSandboxEnded":
    "O sandbox foi encerrado, então não é possível iniciar um shell.",
  "sandboxGroupPages.shellNotAvailable":
    "Não há um shell disponível para este sandbox. Ele pode ter sido encerrado.",
  "sandboxGroupPages.viewInLogs": "Ver nos logs",
  "sandboxGroupPages.eventFullCommand": "Comando completo",
  "sandboxGroupPages.eventPath": "Caminho",
  "sandboxGroupPages.copyFullCommand": "Copiar comando completo",
  "sandboxGroupPages.copyPath": "Copiar caminho",
  "sandboxGroupPages.eventExitCode": "Código de saída",
  "sandboxGroupPages.eventExecutionId": "ID da execução",
  "sandboxGroupPages.copyExecutionId": "Copiar ID da execução",
  "sandboxGroupPages.showMore": "Mostrar mais",
  "sandboxGroupPages.showLess": "Mostrar menos",
  "sandboxGroupPages.logsEmptyTitle": "Nenhum log para mostrar",
  "sandboxGroupPages.logsEmptyBody":
    "Nenhum log foi encontrado no intervalo de tempo selecionado.",
  "sandboxGroupPages.logsLoading": "Carregando logs…",
  "sandboxGroupPages.logsRangeLabel": "Intervalo de tempo",
  "sandboxGroupPages.tabVersions": "Versões",
  "sandboxGroupPages.sandboxGoneTitle": "Sandbox não encontrado",
  "sandboxGroupPages.sandboxGoneDescription":
    "{id} não é um sandbox que você pode ver neste grupo.",
  "sandboxGroupPages.loadingEvents": "Carregando eventos",
  "sandboxGroupPages.loadEventsError":
    "Não foi possível carregar os eventos. Tente novamente em instantes.",
  "sandboxGroupPages.noEvents": "Nenhum evento ainda.",
  "sandboxGroupPages.loadingEarlierEvents": "Carregando eventos anteriores",
  "sandboxGroupPages.eventCreated": "Criado",
  "sandboxGroupPages.eventReady": "Pronto",
  "sandboxGroupPages.eventSuspending": "Suspendendo",
  "sandboxGroupPages.eventSuspended": "Suspenso",
  "sandboxGroupPages.eventResuming": "Retomando",
  "sandboxGroupPages.eventTerminated": "Encerrado",
  "sandboxGroupPages.eventErrored": "Com erro",
  "sandboxGroupPages.eventFileTransfer":
    "Transferência de arquivo ({operation})",
  "sandboxGroupPages.eventSource": "Origem",
  "sandboxGroupPages.eventApiKey": "Chave de API",
  "sandboxGroupPages.eventSnapshotId": "ID do snapshot",
  "sandboxGroupPages.eventResumed": "Retomado",
  "sandboxGroupPages.eventRan": "Executou",
  "sandboxGroupPages.eventSnapshot": "Snapshot",
  "sandboxGroupPages.viewSnapshot": "Ver snapshot",
  "sandboxGroupPages.sourceSdk": "SDK",
  "sandboxGroupPages.sourceCli": "CLI",
  "sandboxGroupPages.sourceApi": "API",
  "sandboxGroupPages.sourceDashboard": "Painel",
  "sandboxGroupPages.triggerIdleTimeout": "Tempo limite de inatividade",
  "sandboxGroupPages.triggerSystem": "bex",
  "sandboxGroupPages.triggerConnection":
    "Novo comando ou transferência de arquivo",
  "sandboxGroupPages.triggerManual": "Manual",
  "sandboxGroupPages.triggerGroupSuspended": "Grupo de sandboxes suspenso",
  "sandboxGroupPages.triggerWorkspaceSuspended": "Espaço de trabalho suspenso",
  "sandboxGroupPages.sourceSsh": "SSH",
  "sandboxGroupPages.eventBy": "Por",
  "sandboxGroupPages.eventVia": "via {source}",
  "sandboxGroupPages.eventRanFor": "Executou por",
  "sandboxGroupPages.eventTime": "Hora",
  "sandboxGroupPages.eventFailedAttempts": "Tentativas com falha",
  "sandboxGroupPages.eventResumeFailed": "Falha ao retomar",
  "sandboxGroupPages.eventFailedToStart": "Falha ao iniciar",
  "sandboxGroupPages.eventLabelTerminated": "{label} · encerrado",
  "sandboxGroupPages.suspendCauseIdleTimeout":
    "Tempo limite de inatividade configurado atingido ({timeout})",
  "sandboxGroupPages.suspendCauseIdleTimeoutBare":
    "Tempo limite de inatividade configurado atingido",
  "sandboxGroupPages.suspendCauseSystem": "Suspenso pelo bex",
  "sandboxGroupPages.suspendCauseWhoVia": "{who} via {source}",
  "sandboxGroupPages.suspendCauseRequestedBy": "Solicitado por {who}",
  "sandboxGroupPages.suspendCauseRequestedVia": "Solicitado via {source}",
  "sandboxGroupPages.suspendCauseUnavailable": "Detalhes indisponíveis",
  "sandboxGroupPages.suspendCauseNone": "Nenhuma causa registrada",
  "sandboxGroupPages.loading": "Carregando",
  "sandboxGroupPages.loadSnapshotsError":
    "Não foi possível carregar os snapshots",
  "sandboxGroupPages.detailSandboxId": "ID do sandbox",
  "sandboxGroupPages.detailGroup": "Grupo",
  "sandboxGroupPages.detailPlan": "Plano",
  "sandboxGroupPages.planSize": "{plan} ({cpus} CPU, {memory} GB de memória)",
  "sandboxGroupPages.detailCreated": "Criado",
  "sandboxGroupPages.detailEnded": "Encerrado",
  "sandboxGroupPages.detailCost": "Custo",
  "sandboxGroupPages.detailDuration": "Duração",
  "sandboxGroupPages.detailTimeout": "Tempo limite",
  "sandboxGroupPages.detailIdleTimeout": "Tempo limite de inatividade",
  "sandboxGroupPages.off": "Desativado",
  "sandboxGroupPages.detailNetwork": "Rede",
  "sandboxGroupPages.networkAllowAll": "Permitir tudo",
  "sandboxGroupPages.networkDenyAll": "Negar tudo",
  "sandboxGroupPages.networkAllowList": "Lista de permissões",
  "sandboxGroupPages.detailSource": "Iniciado a partir de",
  "sandboxGroupPages.goToSnapshot": "Ir para o snapshot",
  "sandboxGroupPages.goToImage": "Ir para a imagem",
  "sandboxGroupPages.detailTrigger": "Gatilho",
  "sandboxGroupPages.detailUser": "Usuário",
  "sandboxGroupPages.detailError": "Erro",
  "sandboxGroupPages.errorUnknown":
    "O bex não conseguiu identificar por que este sandbox apresentou erro. Tente novamente ou {support} informando o ID do sandbox.",
  "sandboxGroupPages.snapshotCapturing": "Capturando",
  "sandboxGroupPages.snapshotAvailable": "Disponível",
  "sandboxGroupPages.snapshotFailed": "Falhou",
  "sandboxGroupPages.snapshotFailureInternal":
    "Um erro interno interrompeu a captura.",
  "sandboxGroupPages.snapshotFailureTimeout":
    "Esta captura atingiu o tempo limite.",
  "sandboxGroupPages.snapshotFailureSourceTerminated":
    "O sandbox de origem foi encerrado antes de a captura terminar.",
  "sandboxGroupPages.snapshotFailureSourceErrored":
    "O sandbox de origem apresentou erro antes de a captura terminar.",
  "sandboxGroupPages.snapshotFailedHelp":
    "Crie um novo snapshot para tentar novamente. Novos sandboxes não podem ser iniciados a partir dele.",
  "sandboxGroupPages.viewInTimeline": "Ver na linha do tempo",
  "sandboxGroupPages.noMatchingSnapshots": "Nenhum snapshot correspondente",
  "sandboxGroupPages.firstSnapshotTitle": "Crie seu primeiro snapshot",
  "sandboxGroupPages.firstSnapshotDescription":
    "Capture um snapshot para salvar os arquivos de um sandbox. Inicie novos sandboxes a partir do mesmo ponto sem configurar tudo de novo.",
  "sandboxGroupPages.firstSnapshotNeedsRunning":
    "Você precisa de um sandbox em execução para criar um snapshot.",
  "sandboxGroupPages.starterSnapshotSandbox":
    "Faça um snapshot de um sandbox em execução",
  "sandboxGroupPages.starterStartFromSnapshot":
    "Crie sandboxes a partir do snapshot",
  "sandboxGroupPages.starterSnapshotCode": "Configure seu código",
  "sandboxGroupPages.colSnapshot": "Snapshot",
  "sandboxGroupPages.colSourceSandbox": "Sandbox de origem",
  "sandboxGroupPages.colSize": "Tamanho",
  "sandboxGroupPages.colCaptured": "Capturado",
  "sandboxGroupPages.colExpires": "Expira",
  "sandboxGroupPages.never": "Nunca",
  "sandboxGroupPages.snapshotGoneTitle": "Snapshot não encontrado",
  "sandboxGroupPages.snapshotGoneDescription":
    "{id} não é um snapshot que você pode ver neste workspace. Ele pode ter sido excluído ou ter expirado.",
  "sandboxGroupPages.detailType": "Tipo",
  "sandboxGroupPages.kindFilesystem": "Sistema de arquivos",
  "sandboxGroupPages.kindRuntime": "Runtime",
  "sandboxGroupPages.detailResourceConstraint": "Restrição de recursos",
  "sandboxGroupPages.detailLifecycle": "Ciclo de vida",
  "sandboxGroupPages.lifecycleKept": "Mantido até ser excluído",
  "sandboxGroupPages.lifecycleAfterUse": "Expira {days} dias após o último uso",
  "sandboxGroupPages.noSandboxesFromSnapshot":
    "Nenhum sandbox foi iniciado a partir deste snapshot.",
  "sandboxGroupPages.restoreTitle": "Inicie um sandbox a partir deste snapshot",
  "sandboxGroupPages.deleteSnapshot": "Excluir snapshot",
  "sandboxGroupPages.deleteSnapshotTitle": "Excluir snapshot?",
  "sandboxGroupPages.deleteSnapshotDescription":
    "Isso exclui {name} permanentemente. Novos sandboxes não poderão ser iniciados a partir dele. Os sandboxes já iniciados a partir dele continuam em execução.",
  "sandboxGroupPages.deleteSnapshotError":
    "Não foi possível excluir o snapshot. Tente novamente.",
  "sandboxGroupPages.snapshotDeleted": "Snapshot {name} excluído",
  "sandboxGroupPages.imageQueued": "Na fila",
  "sandboxGroupPages.imageImporting": "Importando",
  "sandboxGroupPages.imageAvailable": "Disponível",
  "sandboxGroupPages.imageUnavailable": "Indisponível",
  "sandboxGroupPages.imageFailed": "Falhou",
  "sandboxGroupPages.imageLatest": "Mais recente",
  "sandboxGroupPages.imageImportingHelp":
    "Os sandboxes são iniciados a partir da versão disponível mais recente até que esta termine.",
  "sandboxGroupPages.imageFailureTimeout": "A importação demorou demais.",
  "sandboxGroupPages.imageFailureRetries":
    "A importação falhou após várias tentativas.",
  "sandboxGroupPages.imageFailureCredentials":
    "O bex não conseguiu baixar a imagem. Verifique as credenciais do registro.",
  "sandboxGroupPages.imageFailureNotFound":
    "O bex não encontrou a imagem. Verifique o nome e a tag da imagem.",
  "sandboxGroupPages.imageFailurePull": "O bex não conseguiu baixar a imagem.",
  "sandboxGroupPages.imageFailurePlatform":
    "A imagem é para {platform}. Os sandboxes só são compatíveis com linux/amd64.",
  "sandboxGroupPages.imageFailureMissing":
    "Falta {what} na imagem, e os sandboxes precisam disso para iniciar. Use uma imagem com shell, como uma variante slim ou Alpine.",
  "sandboxGroupPages.imageFailureConvert":
    "O bex não conseguiu converter a imagem. Tente importá-la novamente.",
  "sandboxGroupPages.imageFailureLayers":
    "O bex não conseguiu ler as camadas da imagem.",
  "sandboxGroupPages.imageFailureStart":
    "Não foi possível iniciar a importação.",
  "sandboxGroupPages.imageFailureStopped":
    "A importação parou antes de terminar.",
  "sandboxGroupPages.loadImagesError": "Não foi possível carregar as imagens",
  "sandboxGroupPages.noMatchingImages": "Nenhuma imagem correspondente",
  "sandboxGroupPages.firstImageTitle": "Importe sua primeira imagem",
  "sandboxGroupPages.firstImageDescription":
    "Importe uma imagem de um registro para que os sandboxes possam ser iniciados a partir dela. Importe uma com a CLI ou o SDK e depois inicie sandboxes a partir dela.",
  "sandboxGroupPages.starterImportImage": "Importe uma imagem (linux/amd64)",
  "sandboxGroupPages.starterStartFromImage":
    "Crie sandboxes a partir da imagem",
  "sandboxGroupPages.starterImportCode": "Importe imagens",
  "sandboxGroupPages.colImage": "Imagem",
  "sandboxGroupPages.colSourceImage": "Origem",
  "sandboxGroupPages.colLatestAvailable": "Mais recente disponível",
  "sandboxGroupPages.colUpdated": "Atualizada",
  "sandboxGroupPages.imageGoneTitle": "Imagem não encontrada",
  "sandboxGroupPages.imageGoneDescription":
    "Este grupo não tem nenhuma imagem chamada {name}.",
  "sandboxGroupPages.detailLatestAvailable": "Versão disponível mais recente",
  "sandboxGroupPages.detailImageSource": "Origem",
  "sandboxGroupPages.detailImage": "Imagem",
  "sandboxGroupPages.detailDigest": "Digest",
  "sandboxGroupPages.detailVersionId": "ID da versão",
  "sandboxGroupPages.noSandboxesFromImage":
    "Nenhum sandbox foi iniciado a partir desta imagem.",
  "sandboxGroupPages.general": "Geral",
  "sandboxGroupPages.makeDefault": "Tornar padrão",
  "sandboxGroupPages.madeDefault": "{name} agora é o grupo de sandbox padrão",
  "sandboxGroupPages.makeDefaultError":
    "Não foi possível tornar {name} o grupo de sandbox padrão. Tentar novamente?",
  "sandboxGroupPages.nameHelp":
    "Um nome exclusivo para o seu grupo de sandbox.",
  "sandboxGroupPages.namePlaceholder": "example-agent-sandboxes",
  "sandboxGroupPages.nameEdit": "Editar nome",
  "sandboxGroupPages.nameRequired": "Obrigatório",
  "sandboxGroupPages.nameSaved": "Nome salvo",
  "sandboxGroupPages.renameError":
    "Não foi possível renomear o grupo de sandbox. Tentar novamente?",
  "sandboxGroupPages.limitHelp":
    "O número máximo de sandboxes que podem ser executados ao mesmo tempo neste grupo.",
  "sandboxGroupPages.customImages": "Imagens personalizadas",
  "sandboxGroupPages.brokeredCredentials": "Credenciais intermediadas",
  "sandboxGroupPages.deleteRow": "{label}: {n}",
  "sandboxGroupPages.deleteCountActiveSuspended":
    "{active} ativos, {suspended} suspensos",
  "sandboxGroupPages.deleteCountActive": "{active} ativos",
  "sandboxGroupPages.deleteCountAvailable": "{n} disponíveis",
  "sandboxGroupPages.deleteCountImages": "{n} imagem(ns)",
  "sandboxGroupPages.deleteCountCredentials": "{n} credencial(is)",
  "sandboxGroupPages.deleteGroup": "Excluir grupo de sandbox",
  "sandboxGroupPages.deleteGroupHelp":
    "Exclua este grupo, com seus sandboxes, snapshots, imagens e credenciais.",
  "sandboxGroupPages.deleteGroupDefault":
    "O grupo padrão do workspace não pode ser excluído. Primeiro, torne outro grupo o padrão.",
  "sandboxGroupPages.deleteGroupTitle": "Excluir grupo de sandbox?",
  "sandboxGroupPages.deleteGroupDescription":
    "Este grupo de sandbox, {name}, será excluído permanentemente, junto com o histórico de execuções, os logs e as configurações:",
  "sandboxGroupPages.deleteGroupStops":
    "Tudo o que usa este grupo via SDK, CLI ou API vai parar de funcionar.",
  "sandboxGroupPages.groupDeleted": "Grupo de sandbox {name} excluído",
  "sandboxGroupPages.deleteGroupError":
    "Não foi possível excluir o grupo de sandbox. Tentar novamente?",
  "sandboxGroupPages.linkLoadError":
    "Não foi possível abrir o link. Tente novamente em instantes.",
  "sandboxGroupPages.backToGroups": "Ir para os grupos de sandbox",
  "sandboxGroupPages.imageActions": "Ações da imagem",
  "sandboxGroupPages.versionActions": "Ações da versão",
  "sandboxGroupPages.createFromLatestVersion":
    "Criar sandbox a partir da versão mais recente",
  "sandboxGroupPages.createFromThisVersion":
    "Criar sandbox a partir desta versão",
  "sandboxGroupPages.createFromVersionTitle":
    "Criar sandboxes a partir desta versão",
  "sandboxGroupPages.createFromImageTitle":
    "Criar sandboxes a partir desta imagem",
  "sandboxGroupPages.starterCreateFromVersion":
    "Crie um sandbox a partir desta versão",
  "sandboxGroupPages.starterCreateFromImage":
    "Crie um sandbox a partir desta imagem",
  "sandboxGroupPages.starterSetUpCode": "Configure seu código",
  "sandboxGroupPages.starterFromVersionCode":
    "Aqui está um código inicial para iniciar um sandbox a partir desta versão.",
  "sandboxGroupPages.starterFromImageCode":
    "Aqui está um código inicial para iniciar um sandbox a partir desta imagem.",
  "sandboxGroupPages.backToImage": "Voltar para {name}",
  "sandboxGroupPages.copyDigest": "Copiar digest",
  "sandboxGroupPages.detailStarted": "Iniciado",
  "sandboxGroupPages.detailFinished": "Concluído",
  "sandboxGroupPages.imageVersionInternalError":
    "Um erro interno interrompeu esta importação.",
  "sandboxGroupPages.imageVersionFailed": "Esta importação falhou.",
};

export default pt;

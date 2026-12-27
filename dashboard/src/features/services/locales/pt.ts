const ptServices: Record<string, string> = {
  "services.protectedConfirmationTitle": "Confirmação de ambiente protegido",
  "services.protectedConfirmationBody":
    "“{name}” pertence a um ambiente protegido. Digite o comando sudo exato retornado pelo bex-api para continuar.",
  "services.protectedConfirmationPrompt":
    "Digite {phrase} abaixo para confirmar.",
  "services.connect": "Conectar",
  "services.connectSSH": "SSH",
  "services.openBrowserTerminal": "Abrir um terminal no navegador",
  "services.connectInternal": "Interno",
  "services.connectInternalLead":
    "Todos os seus serviços da bex neste workspace podem se comunicar internamente pela rede privada, a menos que um ambiente bloqueie o tráfego que cruza seu limite.",
  "services.connectInternalFreeNote":
    "Web Services gratuitos não podem receber tráfego de rede privada. Faça upgrade para usar o endereço interno.",
  "services.headerServiceAddress": "Endereço do serviço",
  "services.openPorts": "Portas abertas",
  "services.openPortsPrimary": "primária",
  "services.internalCopy": "Copiar endereço interno",
  "services.internalCopied": "Endereço interno copiado",
  "services.internalCopyError": "Não foi possível copiar o endereço interno",
  "services.sshCopy": "Copiar comando SSH",
  "services.sshCopied": "Comando SSH copiado",
  "services.sshCopyError": "Não foi possível copiar o comando SSH",
  "services.sshUnavailable": "SSH não está disponível",
  "services.sshUnavailableHint":
    "O SSH exige um serviço web, privado ou em segundo plano pago e em execução, além de um gateway ativo.",
  "services.sshUnavailableSuspended":
    "Este serviço está suspenso. Retome-o para conectar por SSH.",
  "services.sshUnavailableSuspendedFree":
    "Este serviço está suspenso, e o SSH exige um plano de computação pago. Retomar restaura o tráfego; serviços gratuitos continuam sem acesso ao shell.",
  "services.sshUnavailableSuspendedUnpaid":
    "Este serviço está suspenso, e o SSH exige um plano de computação pago. Retomar restaura o tráfego; o acesso ao shell continua exigindo um plano pago.",
  "services.sshUnavailableFree":
    "O SSH exige um plano de computação pago. Serviços gratuitos não incluem acesso ao shell.",
  "services.sshUnavailablePendingPaidPlan":
    "O SSH exige um plano de computação pago, e este serviço ainda roda no Free. Faça o deploy para aplicar o plano de computação salvo.",
  "services.sshUnavailableApplyingPaidPlan":
    "O SSH exige um plano de computação pago, e este serviço ainda roda no Free. O plano de computação salvo entra em vigor quando o deploy atual terminar.",
  "services.sshRemedyResume": "Retomar serviço",
  "services.sshRemedyChangePlan": "Alterar plano de computação",
  "services.shellDescription":
    "Abra um shell em uma instância de serviço em execução a partir do seu terminal.",
  "services.upgradeShellTitle": "Ativar acesso ao shell",
  "services.upgradeDiskTitle": "Ativar acesso ao disco",
  "services.upgradeDescription":
    "Faça upgrade da sua instância e aproveite mais o bex.",
  "services.upgradeShellUnsupported":
    "O shell não está disponível em planos de computação gratuitos.",
  "services.upgradeDiskUnsupported":
    "Discos não estão disponíveis em planos de computação gratuitos.",
  "services.upgradeBody":
    "{unsupported} O upgrade para o plano de computação {plan} também inclui:",
  "services.upgradeIncludesZeroDowntime": "Zero tempo de inatividade",
  "services.upgradeIncludesShell": "Web Shell e acesso SSH",
  "services.upgradeIncludesDisks": "Discos persistentes",
  "services.upgradeIncludesScaling": "Escalonamento",
  "services.upgradeReview": "Ver opções de upgrade",
  "services.upgradeBadgeNotice": "{link} para usar este recurso.",
  "services.upgradeBadgeLink": "Faça upgrade do seu plano de computação",
  "services.shellSampleWelcome": "Boas-vindas ao bex Shell.",
  "services.shellSampleIntro":
    "Veja algumas coisas que você pode fazer com o shell:",
  "services.shellSampleInteract": "Interagir remotamente com o seu serviço",
  "services.shellSampleCareful":
    "Cuidado, astronauta! Você está em um ambiente de produção ativo.",
  "services.shellManageKeys": "Gerenciar chaves públicas SSH",
  "services.shellUnavailableTitle": "O acesso ao shell não está disponível",
  "services.shellUnavailableBody":
    "O acesso ao shell exige um serviço web, privado ou em segundo plano pago e em execução, além de um gateway SSH ativo.",
  "services.shellWebTitle": "Web Shell",
  "services.shellHeaderCommand": "Comando SSH:",
  "services.shellHeaderWithoutSsh":
    "Execute comandos dentro do seu serviço sem configurar SSH.",
  "services.shellHeaderNeedsKey": "{intro} Para disponibilizar o SSH, {link}",
  "services.shellHeaderAddKeyLink": "adicione uma chave pública SSH.",
  "services.shellHeaderRedeploy":
    "{intro} Faça um novo deploy do serviço para habilitar o acesso {link}.",
  "services.shellHeaderCronRedeploy":
    "{intro} Faça um novo deploy do Cron Job para habilitar o acesso ao shell.",
  "services.shellHeaderOffline":
    "{intro} Você só pode se conectar por {link} a um serviço em execução. Seu serviço não está em execução no momento.",
  "services.shellNoRunningInstance":
    "O serviço ainda não tem nenhuma instância em execução.",
  "services.shellConnecting": "Conectando…",
  "services.shellStillConnecting": "Ainda conectando…",
  "services.shellReconnecting": "Reconectando…",
  "services.shellDisconnected": "O shell foi desconectado.",
  "services.shellExited": "O shell foi encerrado.",
  "services.shellExitedWithCode": "O shell foi encerrado com o código {code}.",
  "services.shellNoShell":
    "Esta imagem não tem /bin/sh, então o shell não pode ser iniciado.",
  "services.shellStartNew": "Iniciar um novo shell",
  "services.shellMinimize": "Minimizar",
  "services.shellConnect": "Iniciar shell",
  "services.shellErrorGeneric": "Não foi possível iniciar o shell.",
  "services.shellErrorUnavailable":
    "O shell no navegador não está ativado nesta plataforma. Use o comando SSH acima.",
  "services.shellAccessLimited": "O acesso ao shell é limitado",
  "services.shellRefusedForbidden":
    "Você não tem permissão para abrir um shell neste serviço.",
  "services.shellRefusedGeneric":
    "Não foi possível iniciar seu shell. Tente recarregar a página ou implantar seu serviço manualmente de novo.",
  "services.shellRefusedError": "Erro: {message}",
  "services.shellInstanceLabel": "Instância",
  "services.shellInstancePickerLabel": "Selecione uma instância",
  "services.shellInstanceOnlyOne":
    "Este serviço tem apenas uma instância. Se ele for escalado, você poderá acessar instâncias diferentes por SSH.",
  "services.shellInstanceUnavailable": "{instance} não está disponível.",
  "services.shellInstanceConnected": "A conexão agora é com {instance}.",
  "services.actions": "Ações",
  "services.statTotal": "Total de serviços",
  "services.statRunning": "Em execução",
  "services.statSuspended": "Suspensos",
  "services.cardTitle": "Serviços",
  "services.colName": "Nome",
  "services.colStatus": "Status",
  "services.colUrl": "URL",
  "services.colBlueprintName": "Nome no Blueprint",
  "services.blueprintNameHelp":
    "Use este nome imutável em services[].name no manifesto do seu Blueprint. Os nomes de exibição e os hostnames públicos podem ser diferentes.",
  "services.colSlug": "Slug",
  "services.instancesSuspended": "0 ({n} ao retomar)",
  "services.instancesSleeping": "0 ({n} ao despertar)",
  "services.colInstances": "Instâncias",
  "services.colRevision": "Revisão",
  "services.colCreated": "Criado em",
  "services.colActions": "Ações",
  "services.statusRunning": "Em execução",
  "services.statusSuspended": "Suspenso",
  "services.statusSleeping": "Em repouso",
  "services.undeployedChangesSuspendedHint":
    "As alterações salvas ainda não estão no ar. Retome o serviço e depois faça um deploy para aplicá-las.",
  "services.undeployedChangesHint":
    "As alterações salvas ainda não estão no ar. Use um deploy padrão para aplicá-las.",
  "services.undeployedChangesApplyingHint":
    "As alterações salvas entram no ar quando o deploy atual terminar.",
  "services.undeployedChangesOverrideHint":
    "Este deploy executa {running}, escolhida para este deploy. A imagem salva é {saved}; um deploy padrão volta a ela.",
  "services.statusSleepingHint":
    "Em repouso para economizar recursos — desperta na próxima requisição à sua URL pública.",
  "services.statusPending": "Pendente",
  "services.statusBuilding": "Em build",
  "services.statusDeploying": "Em deploy",
  "services.statusCanceled": "Cancelado",
  "services.statusDeleting": "Excluindo",
  "services.statusFailed": "Com falha",
  "services.statusUnknown": "Desconhecido",
  "services.actionsMenu": "Ações para {name}",
  "services.actionResume": "Retomar",
  "services.actionRestart": "Reiniciar",
  "services.confirmRestartTitle": "Reiniciar {name}?",
  "services.confirmRestartBody":
    "{name} reinicia no commit ou na imagem que está em execução agora. Os commits enviados desde então não passam por deploy. As novas instâncias substituem as antigas assim que estiverem saudáveis.",
  "services.confirmCancel": "Cancelar",
  "services.toastResumed": "{name} foi retomado.",
  "services.toastResumeError":
    "Ocorreu um erro ao retomar {name}. Tente novamente.",
  "services.toastRestartSuccess": "Reiniciando {name}…",
  "services.toastError": "Não foi possível atualizar {name}. Tente novamente.",
  "services.errorTitle": "Não foi possível carregar os serviços",
  "services.errorBody":
    "A requisição ao bex-api falhou. Verifique sua conexão e tente novamente.",
  "services.emptyTitle": "Nenhum serviço ainda",
  "services.emptyBody":
    "Faça o deploy do seu primeiro App e ele aparecerá aqui.",
  "services.headerServiceId": "ID do serviço:",
  "services.headerServicePhase": "Serviço",
  "services.headerLatestDeploy": "Último deploy",
  "services.headerDeployInstances": "Instâncias:",
  "services.headerDeployInstance": "Instância:",
  "services.headerRuntime": "Runtime",
  "services.headerMoreFacts": "Detalhes",
  "services.headerLastRun": "Última execução bem-sucedida",
  "services.headerLastRunUtc": "UTC: {time}",
  "services.headerRuns": "Executa",
  "services.headerRunsDockerCmd": "{cmd} do {dockerfile}",
  "services.headerNoSuccessfulRuns": "Ainda não há execuções bem-sucedidas.",
  "services.suspendedNoticeManual": "Suspenso manualmente",
  "services.suspendedNoticeByYou": "Suspenso por você",
  "services.suspendedNoticeTitle": "Suspenso",
  "services.suspendedNoticeByPlatform": "Suspenso pelo bex",
  "services.suspendedNoticeCrashLoop":
    "Este serviço foi suspenso por falhas repetidas",
  "services.suspendedNoticeBody": "Você não é cobrado por serviços suspensos.",
  "services.suspendedNoticeResume": "Retomar serviço",
  "services.suspendedNoticeCrashLoopBody":
    "Como seu serviço relatou várias falhas em um período de 24 horas, nós o suspendemos automaticamente para pausar a cobrança pelo uso. Consulte os logs do serviço para diagnosticar o problema. Depois de resolver, você pode retomar o serviço e usar o Deploy manual para {link}. Se tiver dúvidas, {support}.",
  "services.suspendedNoticeViewLogs": "Ver logs do serviço",
  "services.suspendedNoticeResumeType": "Retomar {type}",
  "services.suspendedNoticeFreeUsage": "Limite de uso gratuito atingido",
  "services.suspendedNoticeFreeUsageBody":
    "Seu serviço está suspenso até o próximo período de cobrança. Para retomá-lo imediatamente, faça upgrade do plano de computação.",
  "services.suspendedNoticeUpgradePlan": "Fazer upgrade do plano de computação",
  "services.suspendedNoticeHighEgress": "Serviço suspenso",
  "services.suspendedNoticeHighEgressBody":
    "Seu serviço foi suspenso devido a um alto volume de tráfego iniciado pelo serviço. Para retomá-lo imediatamente, faça upgrade do plano de computação.",
  "services.suspendedNoticeBandwidth": "Serviço suspenso pelo bex",
  "services.suspendedNoticeBandwidthBody":
    "O serviço está suspenso porque você usou toda a largura de banda do workspace Hobby",
  "services.headerCopyServiceId": "Copiar ID do serviço",
  "services.headerCopyUrl": "Copiar URL do serviço",
  "services.headerMoreUrls": "Mostrar mais URLs",
  "services.headerMoreUrlsList": "Mais URLs",
  "services.headerInternalAddress": "Endereço interno",
  "services.headerInternalAddresses": "Endereços internos",
  "services.headerInternalAddressHelp":
    "Valor host:port privado usado para se conectar a este serviço.",
  "services.headerInternalAddressesHelp":
    "Valores host:port privados usados para se conectar a este serviço.",
  "services.headerInternalAddressesShowMore": "Mostrar mais {count}",
  "services.headerInternalAddressesShowLess": "Mostrar menos",
  "services.headerCopied": "Copiado para a área de transferência",
  "services.headerCopyError":
    "Não foi possível copiar para a área de transferência",
  "services.navLogs": "Logs",
  "services.navMetrics": "Métricas",
  "services.navRedirects": "Redirecionamentos/Reescritas",
  "services.navHeaders": "Cabeçalhos",
  "services.scalingTitle": "Escalonamento automático",
  "services.autoscaleMinInstances": "Mínimo de instâncias",
  "services.autoscaleMaxInstances": "Máximo de instâncias",
  "services.scalingEnabled": "Ativar escalonamento automático",
  "services.scalingMinInstances": "Mín. de instâncias",
  "services.scalingMaxInstances": "Máx. de instâncias",
  "services.scalingTargetCPU": "% de CPU alvo",
  "services.scalingTargetMemory": "% de memória alvo",
  "services.scalingValidationMinMax":
    "O mín. de instâncias deve ser ≤ ao máx. de instâncias.",
  "services.scalingSave": "Salvar",
  "services.scalingSaved": "Configurações de escalonamento automático salvas.",
  "services.scalingDisabled": "Escalonamento automático desativado.",
  "services.scalingError":
    "Falha ao atualizar as configurações de escalonamento automático.",
  "services.scalingDescription":
    "Aumente ou reduza este serviço automaticamente com base na utilização de CPU e memória.",
  "services.scalingOn": "Escalonamento automático ativado",
  "services.scalingPaidOnly":
    "O escalonamento automático está disponível em planos pagos. Faça upgrade para ativá-lo.",
  "services.computePlanPendingDeploy":
    "Atualmente em execução em {runningPlan}. {savedPlan} entra em vigor no próximo deploy.",
  "services.computePlanApplyingDeploy":
    "Atualmente em execução em {runningPlan}. {savedPlan} entra em vigor quando o deploy atual terminar.",
  "services.scalingPendingPaidDeploy":
    "Este serviço ainda está rodando no plano Free. Faça o deploy do plano de computação salvo para ativar o escalonamento automático.",
  "services.scalingApplyingPaidDeploy":
    "Este serviço ainda está rodando no plano Free. O plano de computação salvo entra em vigor quando o deploy atual terminar.",
  "services.scalingPendingFreeDeploy":
    "Um downgrade para o plano Free está salvo para o próximo deploy. O escalonamento automático não está disponível no plano Free.",
  "services.scalingApplyingFreeDeploy":
    "Um downgrade para o plano Free entra em vigor quando o deploy atual terminar. O escalonamento automático não está disponível no plano Free.",
  "services.scalingManualPendingPaidDeploy":
    "Este serviço ainda está executando uma única instância Free. Faça o deploy do plano de computação salvo para escalar para várias instâncias.",
  "services.scalingManualApplyingPaidDeploy":
    "Este serviço ainda está executando uma única instância Free. Você poderá escalar para várias instâncias quando o deploy atual terminar.",
  "services.scalingManualPendingFreeDeploy":
    "Um downgrade para o plano Free está salvo para o próximo deploy. Escalar além de uma instância fica indisponível enquanto o downgrade para Free estiver pendente.",
  "services.scalingManualApplyingFreeDeploy":
    "Um downgrade para o plano Free entra em vigor quando o deploy atual terminar. Escalar além de uma instância fica indisponível enquanto o downgrade para Free estiver pendente.",
  "services.scalingPaidOnlyInactive":
    "As configurações de escalonamento automático estão salvas, mas inativas no plano Free. Elas passam a valer quando este serviço migrar para um plano pago. Desative o escalonamento automático para remover as configurações salvas.",
  "services.scalingProPlanOnly":
    "O escalonamento automático está disponível no plano de workspace Pro e superiores. Este workspace está no plano Hobby.",
  "services.scalingProPlanOnlyRunning":
    "O dimensionamento automático exige o plano Pro ou superior para o workspace. Desative a política ativa abaixo para voltar ao número de instâncias configurado manualmente.",
  "services.scalingMetricsUnavailableTitle":
    "O escalonamento automático está pausado: as métricas de utilização não estão disponíveis",
  "services.scalingMetricsUnavailableBody":
    "O serviço mantém o número atual de instâncias até que a utilização de CPU e de memória possa ser lida novamente. Suas configurações de escalonamento automático estão salvas.",
  "services.scalingOff": "Escalonamento automático desativado",
  "services.scalingInstancesTitle": "Número de instâncias",
  "services.scalingInstancesHint":
    "O bex ajusta o número de instâncias deste serviço dentro do intervalo que você especificar.",
  "services.scalingRunningInstances_one": "Em execução: {count} instância",
  "services.scalingRunningInstances_many": "Em execução: {count} de instâncias",
  "services.scalingRunningInstances_other": "Em execução: {count} instâncias",
  "services.scalingCPUTitle": "Utilização de CPU alvo",
  "services.scalingCPUHint":
    "Se a utilização média de CPU ficar bem acima ou abaixo deste valor, o bex adiciona ou remove instâncias de acordo.",
  "services.scalingMemoryTitle": "Utilização de memória alvo",
  "services.scalingMemoryHint":
    "Se a utilização média de memória ficar bem acima ou abaixo deste valor, o bex adiciona ou remove instâncias de acordo.",
  "services.scalingCancel": "Cancelar",
  "services.scalingSaveChanges": "Salvar alterações",
  "services.scalingDisableConfirmTitle":
    "Desativar o escalonamento automático?",
  "services.scalingDisableConfirmBody":
    "Seu serviço executará o número fixo de instâncias especificado em Escalonamento manual.",
  "services.scalingDisableConfirmAction": "Desativar",
  "services.scalingEnableConfirmTitle": "Ativar o escalonamento automático?",
  "services.scalingEnableConfirmBody":
    "Quando seu serviço escalar, cada instância em execução usará o mesmo plano de computação e será cobrada de acordo.",
  "services.scalingEnableConfirmAction": "Ativar",
  "services.scalingDisableCPUConfirmBody":
    "Desativar o escalonamento automático por CPU desativará completamente o escalonamento automático deste serviço. Tem certeza?",
  "services.scalingDisableMemoryConfirmBody":
    "Desativar o escalonamento automático por memória desativará completamente o escalonamento automático deste serviço. Tem certeza?",
  "services.scalingManualTitle": "Escalonamento manual",
  "services.scalingManualDescription":
    "Execute várias instâncias com balanceamento de carga automático. Todas as instâncias usam o mesmo plano de computação e são cobradas de acordo.",
  "services.scalingManualDescriptionFree":
    "Serviços gratuitos executam uma única instância. Faça upgrade para um plano pago para executar várias instâncias com balanceamento de carga.",
  "services.scalingManualInstances": "Instâncias",
  "services.scalingDiskUnsupported":
    "O escalonamento não é compatível com servidores com discos.",
  "services.scalingDiskChangeSettings": "Alterar configurações do disco",
  "services.scalingMetricsTitle": "Métricas recentes",
  "services.scalingMetricsNote": "Exibindo as métricas das últimas 48 horas.",
  "services.scalingMetricsNoteWindow": "Exibindo as métricas de {window}.",
  "services.scalingMetricsViewAll": "Ver todas as métricas.",
  "services.scalingMetricsMemory": "Utilização média de memória",
  "services.scalingMetricsCPU": "Utilização média de CPU",
  "services.scalingMetricsAcross": "Em todas as instâncias",
  "services.scalingMetricsEmpty": "Nenhum dado coletado nas últimas 48 horas",
  "services.navEnvironment": "Ambiente",
  "services.envTitle": "Variáveis de ambiente",
  "services.envDescription":
    "Defina configurações e segredos específicos do ambiente e leia esses valores no seu código.",
  "services.envColKey": "Chave",
  "services.envColValue": "Valor",
  "services.envShowMore": "Mostrar mais",
  "services.envShowLess": "Mostrar menos",
  "services.envManifestManaged": "Gerenciada pelo Blueprint",
  "services.envManifestManagedBody":
    "Esta variável é declarada no render.yaml do serviço. Você pode alterá-la aqui, mas a próxima sincronização do Blueprint a volta para o valor do arquivo.",
  "services.envShowSecret": "Mostrar segredo",
  "services.envShowSecretOne": "Mostrar segredo de {name}",
  "services.envHideSecret": "Ocultar segredo",
  "services.envHideSecretOne": "Ocultar segredo de {name}",
  "services.envCopyValue": "Copiar valor",
  "services.envCopyValueOne": "Copiar valor de {name}",
  "services.envRevealError": "Não foi possível carregar o valor.",
  "services.envEmptyTitle": "Nenhuma variável de ambiente",
  "services.envEmptyBody":
    "Adicione uma variável para configurar este serviço.",
  "services.envUnavailableTitle": "Variáveis de ambiente indisponíveis",
  "services.envUnavailableBody":
    "O armazenamento de segredos não está configurado para este deployment.",
  "services.envForbiddenTitle": "Não autorizado",
  "services.envForbiddenBody":
    "Você não tem permissão para ver as variáveis de ambiente deste serviço.",
  "services.envErrorTitle":
    "Não foi possível carregar as variáveis de ambiente",
  "services.envErrorBody": "Algo deu errado. Tente novamente.",
  "services.envAdd": "Adicionar variável",
  "services.envExport": "Exportar",
  "services.envExportSuccess": "{file} baixado",
  "services.envExportError":
    "Não foi possível exportar o ambiente completo. Nenhum arquivo foi baixado.",
  "services.envEdit": "Editar",
  "services.envDelete": "Excluir",
  "services.envValueFor": "Valor de {name}",
  "services.envDeleteOne": "Excluir {name}",
  "services.envSave": "Salvar",
  "services.envCancel": "Cancelar",
  "services.envKeyPlaceholder": "NAME_OF_VARIABLE",
  "services.envValuePlaceholder": "valor",
  "services.envGenerate": "Gerar",
  "services.envGeneratePlaceholder": "Gerado com segurança ao salvar",
  "services.envInvalidKey":
    "Use até 253 letras, dígitos, pontos, hifens e sublinhados; não use '.' nem comece com '..'.",
  "services.envKeyRule":
    "As chaves de variáveis de ambiente devem conter apenas letras, dígitos, '_', '-' ou '.', e não podem começar com um dígito.",
  "services.envKeySingle":
    "A chave não pode ser apenas um sublinhado ou um ponto.",
  "services.envDeleteConfirmTitle": "Remover {key}?",
  "services.envDeleteConfirmBody":
    "O serviço passará por um novo deploy sem esta variável.",
  "services.envRolloutNote":
    "O serviço está passando por um novo deploy para aplicar a alteração.",
  "services.envSaveSuccess": "{key} salva",
  "services.envSaveError": "Não foi possível salvar {key}",
  "services.envDeleteSuccess": "{key} removida",
  "services.envDeleteError": "Não foi possível remover {key}",
  "services.secretFilesTitle": "Arquivos secretos",
  "services.secretFilesDescription":
    "Guarde arquivos de texto simples com dados secretos (como um arquivo .env ou uma chave privada). Acesse-os durante os builds e em tempo de execução pela raiz do seu app ou por /etc/secrets/<nome-do-arquivo>.",
  "services.secretFilesDescriptionBuild":
    "Guarde arquivos de texto simples com dados secretos (como um arquivo .env ou uma chave privada). Acesse-os durante os builds pela raiz do seu app ou por /etc/secrets/<nome-do-arquivo>.",
  "services.secretFilesDescriptionRuntime":
    "Guarde arquivos de texto simples com dados secretos (como um arquivo .env ou uma chave privada). Acesse-os em tempo de execução pela raiz do seu app ou por /etc/secrets/<nome-do-arquivo>.",
  "services.secretFileColName": "Nome do arquivo",
  "services.secretFileColContent": "Conteúdo",
  "services.secretFileLoadError":
    "Não foi possível carregar o conteúdo deste arquivo secreto.",
  "services.secretFileRevealError":
    "Não foi possível carregar o conteúdo deste arquivo secreto. Feche a caixa de diálogo e tente novamente.",
  "services.secretFilesEmptyTitle": "Nenhum arquivo secreto",
  "services.secretFilesEmptyBody":
    "Adicione um arquivo para montar conteúdo secreto neste serviço.",
  "services.secretFilesUnavailableTitle": "Arquivos secretos indisponíveis",
  "services.secretFilesUnavailableBody":
    "O armazenamento de segredos não está configurado para este deployment.",
  "services.secretFilesForbiddenTitle": "Não autorizado",
  "services.secretFilesForbiddenBody":
    "Você não tem permissão para ver os arquivos secretos deste serviço.",
  "services.secretFilesErrorTitle":
    "Não foi possível carregar os arquivos secretos",
  "services.secretFilesErrorBody": "Algo deu errado. Tente novamente.",
  "services.secretFileAdd": "Adicionar arquivo secreto",
  "services.secretFileNamePlaceholder": "filename.ext",
  "services.secretFileContentPlaceholder": "conteúdo do arquivo",
  "services.secretFileInvalidName":
    "Use até 253 letras, dígitos, pontos, hifens e sublinhados; não use '.' nem '..'.",
  "services.secretFileNameRule":
    "Os nomes de arquivo devem conter apenas letras, dígitos, '_', '-' ou '.', e devem começar com uma letra ou '.'.",
  "services.secretFileDeleteConfirmTitle": "Remover {name}?",
  "services.secretFileDeleteConfirmBody":
    "O serviço passará por um novo deploy sem este arquivo.",
  "services.secretFileSaveSuccess": "{name} salvo",
  "services.secretFileSaveError": "Não foi possível salvar {name}",
  "services.secretFileDeleteSuccess": "{name} removido",
  "services.secretFileDeleteError": "Não foi possível remover {name}",
  "services.envGroupsTitle": "Grupos de ambiente",
  "services.envGroupsDescription":
    "Conjuntos reutilizáveis de variáveis de ambiente e arquivos secretos que você pode vincular a este e a outros serviços.",
  "services.envGroupsEmptyTitle": "Nenhum grupo de ambiente",
  "services.envGroupsEmptyBody":
    "Crie um grupo para compartilhar configurações entre serviços.",
  "services.envGroupsUnavailableTitle": "Grupos de ambiente indisponíveis",
  "services.envGroupsUnavailableBody":
    "O armazenamento de segredos não está configurado para este deployment.",
  "services.envGroupsForbiddenTitle": "Não autorizado",
  "services.envGroupsForbiddenBody":
    "Você não tem permissão para ver os grupos de ambiente.",
  "services.envGroupsErrorTitle":
    "Não foi possível carregar os grupos de ambiente",
  "services.envGroupsErrorBody": "Algo deu errado. Tente novamente.",
  "services.envGroupCreateSubmit": "Criar",
  "services.envGroupNamePlaceholder": "group-name",
  "services.envGroupNameLabel": "Nome do grupo",
  "services.envGroupInvalidName": "Informe um nome de grupo.",
  "services.envGroupLinked": "Vinculado",
  "services.envGroupWorkspaceScope": "Workspace",
  "services.envGroupOutOfScope":
    "Com escopo em {groupScope}, mas este serviço está em {serviceScope} — as variáveis e os arquivos dele continuam valendo.",
  "services.envGroupOutOfScopeNoEnvironment":
    "Com escopo em {groupScope}, mas este serviço não tem ambiente — as variáveis e os arquivos dele continuam valendo.",
  "services.envGroupEmptyContents": "Nenhuma variável ou arquivo ainda.",
  "services.envGroupKeyOverridden":
    "Substituída pela variável de ambiente {key} do próprio serviço",
  "services.envGroupFileOverridden":
    "Substituído pelo arquivo secreto {name} do próprio serviço",
  "services.envGroupKeyShadowedByGroup":
    "Substituída por {group}, que foi criado depois",
  "services.envGroupFileShadowedByGroup":
    "Substituído por {group}, que foi criado depois",
  "services.envGroupOverriddenNote":
    "As chaves riscadas são substituídas pelas variáveis de ambiente do próprio serviço.",
  "services.envGroupLink": "Vincular",
  "services.envGroupUnlink": "Desvincular",
  "services.envGroupUnlinkAria": "Desvincular {name}",
  "services.envGroupLinkChoiceAria": "{choice}: {name}",
  "services.envGroupLinkOptionsAria": "Mais formas de vincular {name}",
  "services.envGroupUnlinkOptionsAria": "Mais formas de desvincular {name}",
  "services.envGroupUnlinkConfirmTitle": "Desvincular grupo de ambiente",
  "services.envGroupUnlinkConfirmBody":
    "Tem certeza de que deseja desvincular {name}?",
  "services.linkChoiceRebuildDeploy":
    "Vincular, refazer o build e fazer deploy",
  "services.linkChoiceDeploy": "Vincular e fazer deploy",
  "services.linkChoiceRebuild": "Vincular e refazer o build",
  "services.linkChoiceRebuildApply":
    "Vincular, refazer o build e aplicar na próxima execução",
  "services.linkChoiceApply": "Vincular e aplicar na próxima execução",
  "services.linkChoiceOnly": "Somente vincular",
  "services.unlinkChoiceRebuildDeploy":
    "Desvincular, refazer o build e fazer deploy",
  "services.unlinkChoiceDeploy": "Desvincular e fazer deploy",
  "services.unlinkChoiceRebuild": "Desvincular e refazer o build",
  "services.unlinkChoiceRebuildApply":
    "Desvincular, refazer o build e aplicar na próxima execução",
  "services.unlinkChoiceApply": "Desvincular e aplicar na próxima execução",
  "services.unlinkChoiceOnly": "Somente desvincular",
  "services.envGroupDelete": "Excluir",
  "services.envGroupDeleteConfirmTitle": "Excluir {name}?",
  "services.envGroupDeleteConfirmBody":
    "O grupo é removido de todos os serviços aos quais está vinculado. Isso não pode ser desfeito.",
  "services.envGroupCreateSuccess": "{name} criado",
  "services.envGroupCreateError": "Não foi possível criar {name}",
  "services.envGroupDeleteSuccess": "Grupo excluído",
  "services.envGroupDeleteError": "Não foi possível excluir o grupo",
  "services.envGroupLinkSuccess": "Grupo vinculado",
  "services.envGroupLinkError": "Não foi possível vincular o grupo",
  "services.envGroupUnlinkSuccess": "Grupo desvinculado",
  "services.envGroupUnlinkError": "Não foi possível desvincular o grupo",
  "services.navSettings": "Configurações",
  "services.settingsNavigation": "Seções de configurações",
  "services.settingsDescription":
    "Configure o nome, o tamanho da instância e outras configurações deste serviço.",
  "services.generalTitle": "Geral",
  "services.dataCenterHint":
    "Onde o seu serviço é executado. Todos os recursos do bex são executados neste centro de dados, seja qual for a região com que foram criados.",
  "services.editRowSave": "Salvar alterações",
  "services.editRowCancel": "Cancelar",
  "services.editRowOptional": "Opcional",
  "services.displayNameLabel": "Nome do serviço",
  "services.displayNameHint":
    "O ID do serviço continua sendo {id}; as URLs e a infraestrutura não mudam.",
  "services.displayNameEdit": "Editar nome do serviço",
  "services.displayNameSuccess": "Serviço renomeado para “{name}”.",
  "services.displayNameCleared": "Nome personalizado do serviço removido.",
  "services.displayNameRefreshFailed":
    "Renomeado para “{name}”, mas esta página não conseguiu atualizar. Tente novamente ou recarregue para ver o nome salvo.",
  "services.displayNameUnpublished":
    "O novo nome foi salvo, mas esta página ainda não conseguiu exibi-lo. Use Tentar novamente no aviso ou recarregue antes de editá-lo de novo.",
  "services.displayNameError":
    "Não foi possível renomear o serviço. Tente novamente.",
  "services.settingsInstanceType": "Plano de computação",
  "services.settingsNoInstanceType": "Nenhum plano de computação definido",
  "services.settingsUpdate": "Atualizar",
  "services.eventsTriggerPropertyMaxShutdownDelay":
    "Atraso máximo de desligamento",
  "services.settingsHealthChecksTitle": "Health checks",
  "services.settingsHealthChecksDescription":
    "Configure o caminho HTTP que o bex consulta periodicamente para monitorar o seu serviço.",
  "services.settingsHealthCheckPath": "Caminho do health check",
  "services.settingsHealthCheckPathHint":
    "Um caminho HTTP que o bex consulta para decidir se o seu serviço está saudável; ele deve responder 2xx ou 3xx em até 5 segundos, e 60 segundos de falhas consecutivas reiniciam a instância — aponte para uma rota leve. Deixe vazio para verificar apenas se o processo está escutando na porta — a escolha certa quando o serviço não tem uma rota leve que retorne 2xx.",
  "services.settingsHealthCheckPathPlaceholder":
    "Vazio — verificar apenas a porta",
  "services.settingsHealthCheckPathEdit": "Editar caminho do health check",
  "services.healthCheckPathSuccess":
    "Caminho do health check atualizado. Um novo deploy foi iniciado.",
  "services.healthCheckPathError":
    "Não foi possível atualizar o caminho do health check.",
  "services.eventsTriggerPropertyPort": "Porta",
  "services.settingsNotificationsTitle": "Notificações",
  "services.settingsNotificationsDescription":
    "Escolha quais notificações de deploy receber para este serviço.",
  "services.notificationsLabel": "Notificações do serviço",
  "services.notificationsHint":
    "Defina as notificações que você recebe para o seu serviço. Esta configuração substitui as configurações padrão do seu workspace.",
  "services.notificationsLabelCron": "Notificações do Cron Job",
  "services.notificationsHintCron":
    "Defina as notificações que você recebe para o seu Cron Job. Esta configuração substitui as configurações padrão do seu workspace.",
  "services.notificationsEdit": "Editar notificações do serviço",
  "services.notificationsEditCron": "Editar notificações do Cron Job",
  "services.notificationsOptionDefault": "Usar o padrão do workspace ({level})",
  "services.notificationsOptionDefaultUnknown": "Usar o padrão do workspace",
  "services.notificationsOptionAll": "Todas as notificações",
  "services.notificationsOptionFailure": "Somente notificações de falha",
  "services.notificationsOptionNone": "Nenhuma",
  "services.notificationsSuccess":
    "Configuração de notificações do serviço atualizada.",
  "services.notificationsError":
    "Não foi possível atualizar a configuração de notificações do serviço.",
  "services.notifyOnFailLabel": "Notificações de falha de deploy",
  "services.notifyOnFailHint":
    "O padrão segue a preferência de notificação de cada membro; você pode forçar a ativação ou a desativação apenas para este serviço.",
  "services.notifyOnFailOptionDefault": "Usar a preferência do membro",
  "services.notifyOnFailOptionNotify": "Sempre notificar",
  "services.notifyOnFailOptionIgnore": "Nunca notificar",
  "services.notifyOnFailSuccess": "Configuração de notificações atualizada.",
  "services.notifyOnFailError":
    "Não foi possível atualizar a configuração de notificações.",
  "services.planPickerTitle": "Plano de computação",
  "services.computeTitle": "Computação",
  "services.computeStaticSiteNoPlan":
    "Um Static Site não executa nenhuma instância de computação, então não tem plano de computação.",
  "services.computePlanEdit": "Editar",
  "services.planPickerFreeGroup": "Free",
  "services.planPickerFreeSmtp":
    "Serviços gratuitos não podem enviar e-mail pelas portas SMTP 25, 465 ou 587.",
  "services.planPickerFreeLimits":
    "Instâncias gratuitas entram em repouso após períodos de inatividade. Elas não oferecem acesso SSH, escalonamento, jobs avulsos nem discos persistentes.",
  "services.freeSpinDownNotice":
    "Sua instância gratuita entrará em repouso por inatividade, o que pode atrasar requisições em 50 segundos ou mais.",
  "services.freeSpinDownUpgrade": "Fazer upgrade agora",
  "services.freeUsageNotice":
    "Veja seu {usage} ou saiba mais sobre os {limits}.",
  "services.freeUsageNoticeLink": "uso gratuito restante",
  "services.freeUsageNoticeLimitsLink": "limites dos serviços gratuitos",
  "services.planPickerPaidSmtp":
    "Serviços pagos podem enviar e-mail pela porta 587 ou 2525 com STARTTLS. As portas 25 e 465 não estão disponíveis em nenhum plano.",
  "services.planPickerLegacyFreeWorker":
    "Este Background Worker está no plano Free, que Background Workers não podem mais usar. Ele continua em execução. Escolher um plano de computação pago o tira do Free, e ele não poderá voltar.",
  "services.planPickerUntieredWorker":
    "Este Background Worker não tem plano de computação, e Background Workers não podem mais usar o Free. Ele continua em execução. Escolha um plano de computação pago para atribuir um a ele.",
  "services.planPickerLegacyFreePrivateService":
    "Este Private Service está no plano Free, que Private Services não podem mais usar. Ele continua em execução. Escolher um plano de computação pago o tira do Free, e ele não poderá voltar.",
  "services.planPickerUntieredPrivateService":
    "Este Private Service não tem plano de computação, e Private Services não podem mais usar o Free. Ele continua em execução. Escolha um plano de computação pago para atribuir um a ele.",
  "services.planPickerLegacyFreeCronJob":
    "Este Cron Job está no plano Free, que Cron Jobs não podem mais usar. Ele continua em execução. Escolher um plano de computação pago o tira do Free, e ele não poderá voltar.",
  "services.planPickerUntieredCronJob":
    "Este Cron Job não tem plano de computação, e Cron Jobs não podem mais usar o Free. Ele continua em execução. Escolha um plano de computação pago para atribuir um a ele.",
  "services.planPickerPaidGroup": "Pago",
  "services.planCurrent": "Atual",
  "services.planPickerCancel": "Cancelar",
  "services.planPickerSave": "Salvar",
  "services.reviewComputeLead": "Revise sua seleção de computação.",
  "services.reviewAdditionalInstances": "Instâncias adicionais",
  "services.reviewInstanceCount_one": "{count} instância",
  "services.reviewInstanceCount_many": "{count} de instâncias",
  "services.reviewInstanceCount_other": "{count} instâncias",
  "services.reviewUpdateCompute": "Atualizar computação",
  "services.reviewPreDeployDisabled":
    "Mudar para o plano de computação Free desativará o comando de pré-deploy do seu serviço (disponível apenas em planos de computação pagos).",
  "services.instanceTypePausedReason":
    "“{name}” está temporariamente indisponível; escolha {largest} ou um plano de computação menor.",
  "services.createFieldPlanCronHint":
    "Um Cron Job é cobrado por segundo enquanto uma execução está em andamento. A cobrança mínima é de ${minimum} por mês por Cron Job.",
  "services.planPickerSuccess": "Plano de computação atualizado para {name}",
  "services.planPickerError":
    "Não foi possível atualizar o plano de computação. Tente novamente.",
  "services.planPickerErrorTitle":
    "Não foi possível carregar os planos de computação",
  "services.planPickerErrorBody":
    "A requisição ao bex-api falhou. Verifique sua conexão e tente novamente.",
  "services.domainsTitle": "Domínios personalizados",
  "services.domainsDescription":
    "Aponte domínios personalizados que você possui para este serviço.",
  "services.domainColName": "Nome",
  "services.domainColVerified": "Status de verificação",
  "services.domainColCertificate": "Status do certificado",
  "services.domainColActions": "Ações",
  "services.domainVerified": "Verificado",
  "services.domainWaitingForDns": "Aguardando DNS",
  "services.domainVerificationError": "Erro de verificação",
  "services.domainWaitingForVerification": "Aguardando verificação",
  "services.domainCertPending": "Certificado pendente",
  "services.domainCertIssued": "Certificado emitido",
  "services.domainCertError": "Erro de certificado",
  "services.domainVerify": "Verificar",
  "services.domainRetryVerification": "Tentar verificar novamente",
  "services.domainVerifying": "Verificando...",
  "services.domainVerifyAria": "{action} ({domain})",
  "services.domainViewDnsDetails": "Ver detalhes de DNS",
  "services.domainRemove": "Remover domínio",
  "services.domainDnsRecordsTitle": "Registros DNS do domínio personalizado",
  "services.domainDnsVerifyTitle": "Adicionar domínio personalizado",
  "services.domainDnsVerifyDescription":
    "Verifique um novo domínio para o seu serviço.",
  "services.domainClose": "Fechar",
  "services.domainNotVerifiedNotice": "Não foi possível verificar {name}",
  "services.domainCheckRecords":
    "Verifique se os seus registros DNS estão corretos e siga as instruções especiais para {aaaa} e {caa}.",
  "services.domainAaaaRecords": "registros AAAA",
  "services.domainCaaRecords": "registros CAA",
  "services.domainPropagationSupport":
    "Alterações de DNS podem levar 24 horas ou mais para {propagate}. Se o problema persistir, {support}.",
  "services.domainPropagateLink": "se propagar",
  "services.domainPropagation":
    "Alterações de DNS podem levar 24 horas ou mais para se propagar.",
  "services.domainReturnAnyTime":
    "Você pode voltar a esta página a qualquer momento para concluir a verificação.",
  "services.domainVerifiedNotice": "Verificamos {name}",
  "services.domainCertFailedNotice":
    "Não foi possível emitir um certificado para {name}",
  "services.domainCertIssuingNotice":
    "Estamos emitindo um certificado para {name}",
  "services.domainCertIssuedNotice": "Emitimos um certificado para {name}",
  "services.domainReadDocs": "Ler a documentação",
  "services.domainRemoveTitle": "Remover domínio personalizado",
  "services.domainRemoveVerifyingSupport":
    "Por favor, {support} antes de remover este domínio se a verificação dele estiver demorando mais do que o esperado.",
  "services.domainRemoveVerifyingDelay":
    "A verificação dos seus registros DNS pode levar 24 horas ou mais. Remover e adicionar o domínio novamente pode atrasar esse processo.",
  "services.domainRemoveIssuingSupport":
    "Por favor, {support} antes de remover este domínio se o certificado TLS dele estiver demorando mais do que o esperado.",
  "services.domainRemoveIssuingDelay":
    "A emissão do seu certificado pode levar uma hora ou mais. Remover e adicionar o domínio novamente pode atrasar esse processo.",
  "services.domainRemoveConfirmNamed":
    "Tem certeza de que deseja remover o domínio {name}?",
  "services.domainRemoveStopsServing":
    "O bex deixará de atender todas as solicitações para {name}.",
  "services.domainRemoveConfirm":
    "Tem certeza de que deseja remover este domínio?",
  "services.domainRemovePartner":
    "{sibling}, que redireciona para este domínio, é removido junto com ele.",
  "services.domainRemoveDnsAdvice":
    "Por motivos de segurança, recomendamos que você também remova todos os registros DNS deste domínio que apontam para o bex.",
  "services.domainRemoveSudoPrompt": "Digite {phrase} abaixo para confirmar.",
  "services.domainCertRefreshRequested":
    "Atualização do certificado solicitada para {name}",
  "services.domainCertRefreshError":
    "Não foi possível atualizar o certificado de {name}. Tentar novamente?",
  "services.domainsLoadError":
    "Desculpe, não foi possível carregar os domínios personalizados deste serviço. Atualize a página para tentar novamente.",
  "services.domainActionsMenu": "Ações para {domain}",
  "services.domainCancel": "Cancelar",
  "services.domainAdd": "Adicionar domínio personalizado",
  "services.domainPlaceholder": "www.example.com",
  "services.domainInvalid": "Deve ser um nome de domínio válido",
  "services.domainAddButton": "Adicionar domínio",
  "services.domainStepChooseName": "Escolha o nome de domínio",
  "services.domainStepAddDns": "Adicione os registros DNS",
  "services.domainSetupProgress": "Progresso da configuração do domínio",
  "services.domainStepCompleted": "Concluído",
  "services.domainNameLabel": "Nome de domínio",
  "services.domainRequired": "Obrigatório",
  "services.domainRedirectPreview": "O bex vai {redirect} {from} para {to}",
  "services.domainRedirectLink": "redirecionar",
  "services.domainPairRecords":
    "Para verificar seu domínio raiz e o subdomínio {www}, precisamos que você adicione estes dois registros DNS.",
  "services.domainPairRecordsVerified":
    "Verificamos seu domínio raiz e o subdomínio {www} com estes dois registros DNS.",
  "services.domainSearch": "Pesquisar domínios",
  "services.domainSearchClear": "Limpar pesquisa",
  "services.domainNoMatch": "Nenhum domínio corresponde à sua pesquisa.",
  "services.domainResetSearch": "Redefinir pesquisa",
  "services.domainAddPairSuccess": "{name} e {sibling} adicionados",
  "services.domainAddSuccess": "{name} adicionado",
  "services.domainAddError": "Não foi possível adicionar {name}",
  "services.domainAddConflict": "{name} já está em uso por outro serviço",
  "services.domainAddConflictHolder":
    "Este domínio já está em uso em {service}. Exclua-o desse serviço e tente novamente.",
  "services.domainAddReserved": "{name} é um hostname reservado da plataforma",
  "services.domainAddOwnPlatformHost":
    "{name} já é o subdomínio da plataforma deste serviço, então não pode ser adicionado como domínio personalizado",
  "services.domainAddPaymentRequired":
    "{name} ultrapassaria os domínios personalizados incluídos no seu plano. Adicione um método de pagamento para adicioná-lo.",
  "services.domainLimitBanner":
    "Você usou {used} {customDomains} incluídos no plano do seu workspace.",
  "services.domainLimitBannerExtra":
    "Você usou {used} {customDomains} incluídos no plano do seu workspace, mais {extra} adicionais.",
  "services.domainLimitBannerExtraPriced":
    "Você usou {used} {customDomains} incluídos no plano do seu workspace, mais {extra} adicionais a {price} por mês cada.",
  "services.domainLimitDocsLink": "domínios personalizados",
  "services.domainLimitHelp": "Sobre o uso de domínios personalizados",
  "services.domainLimitWorkspace": "Este workspace",
  "services.domainLimitServicesHeading":
    "Os seguintes serviços têm domínios personalizados:",
  "services.domainLimitServiceCount_one": "({count} domínio)",
  "services.domainLimitServiceCount_many": "({count} domínios)",
  "services.domainLimitServiceCount_other": "({count} domínios)",
  "services.domainLimitMoreServices": "e mais serviços",
  "services.domainLimitPrice":
    "Domínios personalizados adicionais custam {price} por mês.",
  "services.domainLimitUpgrade":
    "Faça upgrade do plano do seu workspace para incluir mais domínios.",
  "services.domainAdditionalChargesTitle": "Cobranças adicionais",
  "services.domainAdditionalCharges":
    "Você usou {used} domínios personalizados incluídos no plano do seu workspace. Adicionar este domínio custará {price} por mês.",
  "services.domainRefusedPayment":
    "Seu workspace precisa de um método de pagamento para adicionar mais domínios personalizados.",
  "services.domainRefusedBilling":
    "No momento, não é possível cobrar mais domínios personalizados do seu workspace.",
  "services.domainRefusedPaymentAdmin":
    "Para adicionar mais domínios personalizados, primeiro adicione um cartão ao seu workspace.",
  "services.domainRefusedPaymentMember":
    "Para adicionar mais domínios personalizados, peça a um administrador do workspace que adicione um método de pagamento.",
  "services.domainRefusedPaymentCta": "Adicionar cartão",
  "services.domainRefusedBillingAdmin":
    "No momento, não é possível cobrar mais domínios personalizados do seu workspace. Verifique suas configurações de faturamento ou {support} se isso persistir.",
  "services.domainRefusedBillingMember":
    "No momento, não é possível cobrar mais domínios personalizados do seu workspace. Peça a um administrador do workspace que verifique as configurações de faturamento.",
  "services.domainRefusedBillingCta": "Ver faturamento",
  "services.domainDeletePairSuccess": "{name} e {sibling} removidos",
  "services.domainDeleteSuccess": "{name} removido",
  "services.domainDeleteError": "Não foi possível remover {name}",
  "services.domainPropagateNote":
    "O DNS e o certificado TLS se propagam em segundo plano.",
  "services.domainDnsSubdomainGuidance":
    "Crie este registro na zona {zone} no seu provedor de DNS. O Host é relativo a essa zona. A verificação e o certificado TLS acontecem automaticamente assim que ele for resolvido.",
  "services.domainDnsWildcardChallenge":
    "Um domínio curinga também precisa deste registro. Ele permite que o bex emita e renove o certificado TLS do domínio.",
  "services.domainDnsApexFallback":
    "Sem ALIAS/ANAME nem CNAME flattening? Crie este registro A para @. Ele aponta seu domínio raiz para o IP do balanceador de carga da bex.",
  "services.domainDnsAaaaHint":
    "Remova quaisquer registros AAAA (IPv6) existentes do seu domínio para que o tráfego e a validação do certificado cheguem ao bex.",
  "services.domainDnsCaaHint":
    "Se o seu domínio tiver registros CAA, adicione registros para as autoridades certificadoras do bex: Let's Encrypt (letsencrypt.org) e Google Trust Services (pki.goog). Um domínio curinga também precisa de um registro issuewild para cada uma.",
  "services.domainDnsApexGuidance":
    "Domínios apex não podem usar um CNAME simples — crie este registro ALIAS/ANAME (ou de CNAME flattening) na zona {zone} (@ significa o apex da zona). A verificação e o TLS acontecem automaticamente assim que ele for resolvido, e o bex configura o redirecionamento www ↔ apex para você.",
  "services.domainRecordType": "Tipo",
  "services.domainRecordHost": "Host",
  "services.domainRecordTarget": "Destino",
  "services.domainCopyHost": "Copiar o host {type} de {domain}",
  "services.domainCopyTarget": "Copiar o destino {type} de {domain}",
  "services.domainDnsUnavailable":
    "O destino de DNS ainda não está disponível — verifique novamente quando o serviço estiver em execução.",
  "services.domainCopied": "Copiado para a área de transferência",
  "services.domainCopyError":
    "Não foi possível copiar para a área de transferência",
  "services.domainRedirectsTo": "redireciona para {canonical}",
  "services.domainVerifySuccess": "{name} verificado",
  "services.domainVerifyError":
    "Não foi possível verificar {name}. Tentar novamente?",
  "services.platformSubdomainTitle": "Subdomínio da plataforma",
  "services.platformSubdomainDescription":
    "Se ativado, seu serviço continua acessível no subdomínio da plataforma, além de todos os domínios personalizados. Desative para servir exclusivamente por domínios personalizados.",
  "services.platformSubdomainEnabled": "Ativado",
  "services.platformSubdomainDisabled": "Desativado",
  "services.platformSubdomainPending":
    "A URL da plataforma é atribuída quando o serviço estiver em execução.",
  "services.platformSubdomainReachable": "Seu serviço está acessível em {url}.",
  "services.platformSubdomainNotReachable":
    "Seu serviço não está acessível em {url}.",
  "services.platformSubdomainToggleLabel": "Alternar subdomínio da plataforma",
  "services.platformSubdomainNeedsCustomDomain":
    "Adicione um domínio personalizado antes de remover o subdomínio da plataforma.",
  "services.platformSubdomainDisableTitle":
    "Desativar subdomínio da plataforma",
  "services.platformSubdomainEnableTitle": "Ativar subdomínio da plataforma",
  "services.platformSubdomainDisableBody":
    "Este serviço ficará inacessível pela internet pública em {url}. O bex continuará atendendo o tráfego de todos os domínios personalizados.",
  "services.platformSubdomainEnableBody":
    "Isso retomará o tráfego da internet pública para o seu serviço em {url}.",
  "services.platformSubdomainSudoPrompt":
    "Digite {phrase} abaixo para confirmar.",
  "services.platformSubdomainItsSubdomain": "seu subdomínio da plataforma",
  "services.subdomainPolicyEnabled":
    "O subdomínio da plataforma foi ativado para {name}.",
  "services.subdomainPolicyDisabled":
    "O subdomínio da plataforma foi desativado para {name}.",
  "services.subdomainPolicyEnableError":
    "Ocorreu um erro ao ativar o subdomínio da plataforma. Tente novamente.",
  "services.subdomainPolicyDisableError":
    "Ocorreu um erro ao desativar o subdomínio da plataforma. Tente novamente.",
  "services.maintenanceModeTitle": "Modo de manutenção",
  "services.maintenanceModeDescription":
    "Tire este serviço do ar atrás de uma página de manutenção sem suspendê-lo — os pods continuam em execução, apenas o tráfego público é redirecionado.",
  "services.maintenanceModeEnabled": "Ativado",
  "services.maintenanceModeDisabled": "Desativado",
  "services.maintenanceModeSwitchHint":
    "Todos os hosts servidos por este serviço responderão com a página de manutenção.",
  "services.maintenanceModePaidOnly":
    "O modo de manutenção só está disponível para instâncias pagas.",
  "services.paidOnlyBadge": "Pago",
  "services.paidOnlyUpgrade": "Fazer upgrade",
  "services.gatedFeature": "Recurso restrito",
  "services.maintenanceModePendingPaidPlan":
    "Este serviço ainda roda no Free. Faça o deploy para aplicar o plano de computação salvo e depois ative o modo de manutenção.",
  "services.maintenanceModeApplyingPaidPlan":
    "Este serviço ainda roda no Free. Você poderá ativar o modo de manutenção quando o deploy atual terminar.",
  "services.maintenanceModeToggleLabel": "Alternar modo de manutenção",
  "services.maintenanceModeUriLabel":
    "URL da página de manutenção personalizada",
  "services.maintenanceModeUriPlaceholder":
    "https://status.example.com/maintenance (opcional)",
  "services.maintenanceModeUriHint":
    "É buscada e servida no lugar da página padrão. Deixe vazio para usar a página de manutenção padrão do bex. Não pode apontar para a própria URL deste serviço.",
  "services.maintenanceModeUriEdit": "Editar URL da página de manutenção",
  "services.maintenanceModeEnableAction": "Ativar modo de manutenção",
  "services.confirmMaintenanceModeTitle": "Ativar o modo de manutenção?",
  "services.confirmMaintenanceModeBody":
    "{name} exibirá uma página de manutenção para todos os visitantes até você desativar isto. Os pods do serviço continuam em execução.",
  "services.maintenanceModeEnabledSuccess": "Modo de manutenção ativado.",
  "services.maintenanceModeDisabledSuccess": "Modo de manutenção desativado.",
  "services.maintenancePageSavedSuccess": "Página de manutenção salva.",
  "services.maintenancePageClearedSuccess":
    "Página de manutenção padrão restaurada.",
  "services.maintenanceModeError":
    "Não foi possível atualizar o modo de manutenção. Tente novamente.",
  "services.edgeCachingTitle": "Cache de borda",
  "services.edgeCachingDescription":
    "Sirva conteúdo estático a partir da borda para melhorar o desempenho e reduzir a carga do serviço.",
  "services.edgeCachingFileTypesLabel":
    "Tipos de arquivo que podem ir para o cache",
  "services.edgeCachingFileTypesHelp":
    "Especifique quais tipos de arquivo o bex pode armazenar em cache para o seu serviço. Você pode ajustar esse comportamento com cabeçalhos {header}.",
  "services.edgeCachingFileTypesEdit":
    "Editar tipos de arquivo que podem ir para o cache",
  "services.edgeCachingOptionNone": "Nenhum",
  "services.edgeCachingOptionNoneDesc":
    "Desativar o cache de borda e servir todo o conteúdo diretamente do seu serviço.",
  "services.edgeCachingOptionStatic": "Arquivos estáticos comuns",
  "services.edgeCachingOptionStaticDesc":
    "Armazenar em cache apenas tipos de arquivo que costumam ser estáticos, como imagens e PDFs. Inclui JS e CSS, mas não HTML nem JSON.",
  "services.edgeCachingOptionAll": "Todos os arquivos (avançado)",
  "services.edgeCachingOptionAllDesc":
    "Armazenar em cache todas as respostas deste serviço, a menos que um cabeçalho Cache-Control ou Set-Cookie impeça.",
  "services.edgeCachingPaidOnly":
    "O cache de borda só está disponível para instâncias pagas.",
  "services.edgeCachingLastPurged": "Última limpeza",
  "services.edgeCachingLastPurgedHelp":
    "Limpar o cache invalida instantaneamente os arquivos em cache para exibir o conteúdo mais recente. Ideal após hotfixes ou quando o conteúdo está desatualizado.",
  "services.edgeCachingLastPurgedNever": "Nunca",
  "services.edgeCachingLastPurgedBy": "{time} por {member}",
  "services.edgeCachingSaveError":
    "Não foi possível salvar o perfil de cache. Tente novamente.",
  "services.edgeCachingPurgeAction": "Limpar cache",
  "services.edgeCachingPurgeConfirmTitle": "Limpar o cache de borda?",
  "services.edgeCachingPurgeConfirmBody":
    "Esta ação removerá todos os arquivos em cache da borda para que os usuários recebam o conteúdo mais recente. Não é possível desfazer esta ação.",
  "services.edgeCachingPurgeConfirmAction": "Confirmar e limpar",
  "services.edgeCachingPurgeError":
    "Não foi possível limpar o cache. Tente novamente.",
  "services.edgeCachingEnableConfirmTitle": "Ativar o cache de borda?",
  "services.edgeCachingEnableConfirmHeaders":
    "Os recursos estáticos serão armazenados em cache na borda com base nos cabeçalhos Cache-Control do seu app.",
  "services.edgeCachingEnableConfirmRedeploy":
    "O cache será limpo automaticamente a cada novo deploy.",
  "services.edgeCachingEnableConfirmNoteTitle":
    "Observação sobre logs e métricas",
  "services.edgeCachingEnableConfirmNoteLead":
    "As respostas em cache não chegarão ao servidor da sua aplicação. Essas requisições:",
  "services.edgeCachingEnableConfirmNoteAbsent":
    "Não aparecerão nos logs do serviço nem nas métricas de requisições",
  "services.edgeCachingEnableConfirmNoteLogged":
    "Só serão registradas se não estiverem no cache ou se o ignorarem explicitamente (por exemplo, Cache-Control: no-store)",
  "services.edgeCachingEnableConfirmNoteLower":
    "Podem fazer o volume de requisições parecer menor nos logs ou painéis",
  "services.edgeCachingEnableConfirmAction": "Confirmar",
  "services.edgeCachingPendingActivate":
    "Entra em vigor após o próximo deploy ativar o plano de computação pago.",
  "services.edgeCachingApplyingActivate":
    "Entra em vigor quando o deploy atual terminar e ativar o plano de computação pago.",
  "services.edgeCachingPendingStop":
    "O cache de borda continua ativo até que o próximo deploy aplique o plano Free.",
  "services.edgeCachingApplyingStop":
    "O cache de borda continua ativo até que o deploy atual termine e aplique o plano Free.",
  "services.runtimeLabel": "Runtime",
  "services.runtimePlaceholder": "Selecione um runtime",
  "services.maintenanceModeBannerTitle": "O modo de manutenção está ativado",
  "services.maintenanceModeBannerBody":
    "Os visitantes veem uma página de manutenção no lugar deste serviço. Os pods continuam em execução — desative o modo de manutenção em Configurações para retomar o atendimento normal.",
  "services.autoDeployDisabledTitle":
    "O Auto-Deploy foi desativado para evitar deploys acidentais.",
  "services.autoDeployDisabledRollback":
    "Este serviço foi revertido para um deploy anterior.",
  "services.autoDeployDisabledManualDeploy":
    "Este serviço foi implantado com um commit específico.",
  "services.autoDeployDisabledSettings": "Configurações de Auto-Deploy",
  "services.deployTitle": "Deploy",
  "services.deployDescription": "Como este Cron Job é executado.",
  "services.deploySuccess": "Configurações do Cron Job salvas.",
  "services.cronScheduleSaved": "A próxima execução segue o novo agendamento.",
  "services.cronCommandSaved":
    "Um deploy está aplicando o novo comando; as execuções seguintes o usam.",
  "services.deployError":
    "Não foi possível salvar as configurações do Cron Job. Tente novamente.",
  "services.deployRefreshFailed":
    "Configurações do Cron Job salvas, mas esta página não conseguiu atualizar. Tente novamente ou recarregue para ver as configurações salvas.",
  "services.deployRefreshPending":
    "Configurações salvas — aguardando uma leitura atualizada antes de novas edições.",
  "services.deployScheduleLabel": "Agendamento",
  "services.cronScheduleHelp": "O agendamento do comando como {link}",
  "services.cronScheduleHelpLink": "expressão cron.",
  "services.deploySchedulePlaceholder": "*/5 * * * *",
  "services.deployScheduleEdit": "Editar agendamento",
  "services.deployCommandEdit": "Editar comando",
  "services.cronScheduleNeverFires":
    "Este agendamento nunca dispara: nenhuma data corresponde ao dia do mês e ao mês dele (ex.: 31 2 seria 31 de fevereiro).",
  "services.deployScheduleError":
    "Informe uma expressão cron válida de 5 campos, ex.: 0 * * * *.",
  "services.deployScheduleRequired": "O agendamento é obrigatório.",
  "services.deployCommandLabel": "Comando",
  "services.deployCommandPlaceholder": "ex.: python script.py",
  "services.deployCommandHint":
    "Opcional: substitua as instruções CMD e ENTRYPOINT do seu Dockerfile por outro comando para iniciar o serviço.",
  "services.deployCommandNativeHint":
    "O comando a ser executado periodicamente.",
  "services.deployCommandRequired": "O comando é obrigatório.",
  "services.buildTitle": "Build",
  "services.buildDescription":
    "Configure como o bex faz o build do seu serviço a partir do seu repositório.",
  "services.deploySectionTitle": "Deploy",
  "services.deploySectionDescription":
    "Configure como o bex faz o deploy e executa o seu serviço.",
  "services.buildDeploySourceLabel": "Origem",
  "services.buildDeploySourceHint":
    "O repositório Git a partir do qual este serviço faz o build. Escolha um dos seus repositórios conectados ou cole a URL de um repositório.",
  "services.buildDeploySourcePlaceholder": "https://github.com/owner/repo",
  "services.buildDeploySourceEdit": "Editar origem",
  "services.buildDeploySourceConfirmTitle": "Mudar a origem para {value}?",
  "services.buildDeployBranchLabel": "Branch",
  "services.buildDeployBranchHint":
    "O branch do Git a ser compilado e implantado.",
  "services.buildDeployBranchEmpty": "main",
  "services.buildDeployBranchPlaceholder": "main",
  "services.buildDeployBranchEdit": "Editar branch",
  "services.buildDeployBranchConfirmTitle": "Mudar o branch para “{value}”?",
  "services.buildDeployRootDirLabel": "Diretório raiz",
  "services.buildDeployRootDirOptional": "Opcional",
  "services.buildDeployRootDirHint":
    "Se definido, os comandos são executados a partir deste diretório em vez da raiz do repositório. Alterações de código fora dele não acionam um deploy automático, a menos que correspondam a um caminho incluído nos filtros de build. Mais usado com um monorepo.",
  "services.buildDeployRootDirPlaceholder": "ex.: backend",
  "services.buildDeployEdit": "Editar diretório raiz",
  "services.buildDeployCancel": "Cancelar",
  "services.verifyRootDirTitle": "Verificar configurações",
  "services.verifyRootDirDescription":
    "As configurações abaixo são relativas ao diretório raiz. Revise e atualize-as conforme necessário.",
  "services.verifyRootDirSubmit": "Atualizar campos",
  "services.buildDeploySuccess": "Diretório raiz atualizado.",
  "services.buildDeployError":
    "Não foi possível atualizar o diretório raiz. Tente novamente.",
  "services.sourceUpdateSuccess": "Origem atualizada.",
  "services.sourceUpdateDeploying":
    "Origem atualizada. Iniciando um novo deploy.",
  "services.sourceUpdateError":
    "Não foi possível atualizar a origem. Tente novamente.",
  "services.sourceImageTitle": "Imagem",
  "services.sourceBuildDescription": "A origem da compilação do seu {type}",
  "services.sourceCredentialLabel": "Credencial",
  "services.sourceNoCredentials": "Sem credenciais",
  "services.sourceImageDescription": "A origem da imagem do seu {type}",
  "services.sourceDialogDescription":
    "Selecione um repositório Git, uma origem de build existente ou uma imagem Docker. Enviar inicia um novo deploy.",
  "services.sourceDialogDescriptionStatic":
    "Selecione um repositório Git para este Static Site. Enviar inicia um novo deploy.",
  "services.sourceMissing": "Não configurada",
  "services.sourceRepoAccessLostTitle":
    "O app do GitHub da bex não consegue ler este repositório",
  "services.sourceRepoAccessLostBody":
    "Os pushes não implantam mais este serviço. Se o repositório foi movido para outra conta do GitHub, instale o app do GitHub nessa conta; caso contrário, conceda novamente ao app acesso ao repositório.",
  "services.sourceEdit": "Editar",
  "services.sourceDialogTitle": "Atualizar origem",
  "services.sourcePickerLabel": "Escolha uma origem",
  "services.sourceBranchHint":
    "Escolha um branch ou informe um que não esteja na lista.",
  "services.sourceBranchEmpty":
    "Nenhum branch correspondente. Informe o nome de um branch.",
  "services.sourceTabBuildSource": "Origem de build",
  "services.sourceBuildSourceLabel": "Origem de build",
  "services.sourceBuildSourceBuildsFrom": "Build a partir de",
  "services.sourceBuildSourceEmpty":
    "Este workspace ainda não tem origens de build. Crie uma pela API ou pelo MCP e vincule serviços a ela aqui.",
  "services.sourceBuildSourceLoadError":
    "Não foi possível carregar as origens de build deste workspace. Feche a caixa de diálogo e tente novamente.",
  "services.sourceBuildSourcePlaceholder": "Selecione uma origem de build",
  "services.sourceBuildSourceStartHint":
    "Esta origem de build usa um runtime nativo, então o serviço precisa do próprio comando de início.",
  "services.sourceBuildCommandOptionalHint":
    "Opcional. Deixe em branco para publicar diretamente os arquivos do repositório.",
  "services.sourcePublishDirectoryRequired":
    "Informe um diretório de publicação.",
  "services.sourceDeploy": "Fazer deploy",
  "services.sourceDeploying": "Fazendo deploy",
  "services.sourceConnect": "Conectar",
  "services.sourceConnecting": "Conectando",
  "services.startCommandLabel": "Comando de início",
  "services.dockerCommandLabel": "Comando do Docker",
  "services.startCommandHint":
    "O comando que inicia este serviço após um build bem-sucedido.",
  "services.startCommandConfirmEmpty": "o comando padrão",
  "services.startCommandPlaceholder": "ex.: npm start",
  "services.startCommandEdit": "Editar comando de início",
  "services.dockerCommandEdit": "Editar comando do Docker",
  "services.dockerCommandPlaceholder": "ex.: bin/server",
  "services.startCommandConfirmTitle":
    "Mudar o comando de início para {value}?",
  "services.dockerCommandConfirmTitle":
    "Mudar o comando do Docker para {value}?",
  "services.startCommandConfirmBody":
    "O serviço passa por um novo deploy com o novo comando. As requisições em andamento terminam antes de as instâncias antigas serem substituídas.",
  "services.startCommandConfirmBodyNeverLive":
    "O serviço passa por deploy com o novo comando. Nada está sendo servido ainda — ele entra no ar quando um deploy for bem-sucedido.",
  "services.startCommandSuccess": "Comando de início atualizado.",
  "services.startCommandError":
    "Não foi possível atualizar o comando de início. Tente novamente.",
  "services.dockerCommandSuccess": "Comando do Docker atualizado.",
  "services.dockerCommandError":
    "Não foi possível atualizar o comando do Docker. Tente novamente.",
  "services.buildCommandLabel": "Comando de build",
  "services.buildCommandHint":
    "O bex executa este comando para fazer o build do seu app antes de cada deploy.",
  "services.buildCommandHintStatic":
    "O bex executa este comando para fazer o build do seu app antes de cada deploy. Deixe em branco para pular o comando de build.",
  "services.buildCommandConfirmRemoveTitle": "Remover o comando de build?",
  "services.buildCommandBlank": "Não pode ficar em branco",
  "services.buildCommandPlaceholder": "npm run build",
  "services.buildCommandEdit": "Editar comando de build",
  "services.buildCommandConfirmTitle": "Mudar o comando de build para {value}?",
  "services.buildCommandConfirmBody":
    "O serviço passará por um novo deploy com o novo comando de build. As requisições existentes serão concluídas antes de as instâncias antigas serem substituídas.",
  "services.buildCommandConfirmBodyNeverLive":
    "O serviço faz o build e o deploy com o novo comando de build. Nada está sendo servido ainda — ele entra no ar quando um deploy for bem-sucedido.",
  "services.buildCommandConfirmBodyStatic":
    "Isso inicia um novo build com o novo comando de build. Seu site continua servindo a versão publicada atual até o novo build ser publicado com sucesso.",
  "services.buildCommandConfirmBodyCron":
    "Isso inicia um novo build com o novo comando de build. As próximas execuções agendadas usarão o novo build assim que ele for concluído com sucesso.",
  "services.staticBuildConfirmBodyNeverLive":
    "Isso inicia um build com a alteração. Seu site ainda não foi publicado — ele entra no ar quando este build for bem-sucedido.",
  "services.buildCommandSuccess": "Comando de build atualizado.",
  "services.buildCommandError":
    "Não foi possível atualizar o comando de build. Tente novamente.",
  "services.dockerfilePathLabel": "Caminho do Dockerfile",
  "services.dockerfilePathHint":
    "Caminho do Dockerfile, relativo ao diretório raiz. Deixe em branco para usar Dockerfile.",
  "services.dockerfilePathConfirmEmpty": "o Dockerfile padrão",
  "services.dockerfilePathPlaceholder": "ex.: docker/Dockerfile.prod",
  "services.dockerfilePathEdit": "Editar caminho do Dockerfile",
  "services.dockerfilePathConfirmTitle":
    "Mudar o caminho do Dockerfile para {value}?",
  "services.dockerfilePathConfirmBody":
    "O serviço refaz o build a partir do Dockerfile selecionado e implanta a imagem resultante.",
  "services.dockerfilePathSuccess": "Caminho do Dockerfile atualizado.",
  "services.dockerfilePathError":
    "Não foi possível atualizar o caminho do Dockerfile. Tente novamente.",
  "services.dockerContextLabel": "Diretório de contexto de build do Docker",
  "services.dockerContextHint":
    "Contexto de build, relativo ao diretório raiz. Deixe em branco para usar o diretório raiz.",
  "services.dockerContextConfirmEmpty": "o diretório raiz",
  "services.dockerContextPlaceholder": "ex.: .",
  "services.dockerContextEdit":
    "Editar diretório de contexto de build do Docker",
  "services.dockerContextConfirmTitle":
    "Mudar o diretório de contexto de build do Docker para {value}?",
  "services.dockerContextConfirmBody":
    "O serviço refaz o build com o novo contexto de build e implanta a imagem resultante.",
  "services.dockerContextSuccess":
    "Diretório de contexto de build do Docker atualizado.",
  "services.dockerContextError":
    "Não foi possível atualizar o diretório de contexto de build do Docker. Tente novamente.",
  "services.buildFilterLabel": "Filtros de build",
  "services.buildFilterHint":
    "Dispare um deploy somente quando um git push alterar arquivos correspondentes. Os caminhos são padrões glob relativos à raiz do repositório, mesmo com um diretório raiz definido (ex.: src/**, **/*.md).",
  "services.buildFilterIncludedTitle": "Caminhos incluídos",
  "services.buildFilterIncludedHint":
    "Um push dispara deploy somente quando um arquivo alterado corresponde a um destes, mesmo fora do diretório raiz. Vazio significa que todos os caminhos dentro do diretório raiz estão incluídos.",
  "services.buildFilterIncludedPlaceholder": "ex.: src/**",
  "services.buildFilterAddIncluded": "Adicionar caminho incluído",
  "services.buildFilterRemoveIncluded": "Remover caminho incluído",
  "services.buildFilterIgnoredTitle": "Caminhos ignorados",
  "services.buildFilterIgnoredHint":
    "Um arquivo alterado que corresponda a um destes nunca dispara um deploy, mesmo que também corresponda a um caminho incluído.",
  "services.buildFilterIgnoredPlaceholder": "ex.: docs/**",
  "services.buildFilterAddIgnored": "Adicionar caminho ignorado",
  "services.buildFilterRemoveIgnored": "Remover caminho ignorado",
  "services.buildPathTooLong": "No máximo 512 bytes",
  "services.buildPathControlChar":
    "Não pode conter um caractere de controle nem uma tabulação",
  "services.buildPathBackslash": "Use / como separador de caminho, não \\",
  "services.buildPathAbsolute":
    "Deve ser relativo ao repositório, sem começar com /",
  "services.buildPathDotDot":
    "Deve permanecer dentro do repositório: sem segmento ..",
  "services.buildPathEmptySegment":
    "Não pode ter segmento vazio: sem // e sem / no final",
  "services.buildFilterUnclosedClass": "Um [ nunca é fechado por um ]",
  "services.healthCheckPathSlash":
    "Deve começar com /, ou ficar vazio para verificar apenas a porta",
  "services.buildFilterSave": "Salvar filtros de build",
  "services.buildFilterSuccess": "Filtros de build atualizados.",
  "services.buildFilterError":
    "Não foi possível atualizar os filtros de build. Tente novamente.",
  "services.preDeployLabel": "Comando de pré-deploy",
  "services.preDeployHint":
    "Executa uma vez na nova imagem antes de ela receber tráfego (ex.: uma migração de banco de dados). Uma saída diferente de zero faz o deploy falhar e mantém a versão anterior no ar.",
  "services.preDeployPaidOnly":
    "O comando de pré-deploy só está disponível para instâncias pagas.",
  "services.preDeployPlaceholder": "ex.: npm run migrate",
  "services.preDeployEdit": "Editar comando de pré-deploy",
  "services.healthCheckPathConfirmTitle":
    "Mudar o caminho do health check para {value}?",
  "services.healthCheckPathConfirmEmpty": "uma verificação TCP",
  "services.preDeployConfirmTitle":
    "Mudar o comando de pré-deploy para {value}?",
  "services.preDeployConfirmEmpty": "nenhum comando de pré-deploy",
  "services.settingRedeployConfirmBody":
    "O serviço passa por um novo deploy com a nova configuração. As requisições em andamento terminam antes de as instâncias antigas serem substituídas.",
  "services.settingRedeployConfirmBodyNeverLive":
    "O serviço passa por deploy com a nova configuração. Nada está sendo servido ainda — ele entra no ar quando um deploy for bem-sucedido.",
  "services.preDeployConfirmBody":
    "O serviço passa por um novo deploy, e o novo comando é executado antes de a nova versão entrar no ar. As requisições em andamento terminam antes de as instâncias antigas serem substituídas.",
  "services.preDeployConfirmBodyNeverLive":
    "O serviço passa por deploy, e o novo comando é executado antes de a versão entrar no ar. Nada está sendo servido ainda — ele entra no ar quando um deploy for bem-sucedido.",
  "services.preDeploySuccess":
    "Comando de pré-deploy atualizado. Um novo deploy foi iniciado.",
  "services.preDeployError":
    "Não foi possível atualizar o comando de pré-deploy. Tente novamente.",
  "services.autoDeployLabel": "Deploy automático",
  "services.autoDeployOnCommit": "A cada commit",
  "services.autoDeployAfterChecks": "Após a aprovação nas verificações de CI",
  "services.autoDeployOn": "Ativado",
  "services.autoDeployOff": "Desativado",
  "services.autoDeployEdit": "Editar deploy automático",
  "services.autoDeployViaGitHub":
    "Um push no branch monitorado dispara um novo deploy automaticamente pelo app do GitHub.",
  "services.autoDeployViaWebhook":
    "Um push só dispara um novo deploy se o webhook git manual do repositório estiver configurado com o BEX_WEBHOOK_SECRET desta instalação.",
  "services.autoDeployUnavailable":
    "O deploy automático não pode ser executado para este repositório: o GitHub não envia os pushes dele ao bex. Conecte o repositório pelo app do GitHub ou dispare deploys com o Deploy Hook.",
  "services.autoDeployUnavailableCron":
    "O deploy automático não pode ser executado para este repositório: o GitHub não envia os pushes dele ao bex. Conecte o repositório pelo app do GitHub ou faça o deploy com Build manual na página Deploys.",
  "services.autoDeployDeliveryUnknown":
    "Verificando como um push no branch monitorado chega ao bex… Se isto persistir, o GitHub está inacessível e o método de entrega não pode ser confirmado.",
  "services.autoDeployOnSuccess": "Deploy automático ativado.",
  "services.autoDeployChecksSuccess":
    "O deploy automático agora aguarda a aprovação nas verificações de CI.",
  "services.autoDeployOffSuccess": "Deploy automático desativado.",
  "services.autoDeployError":
    "Não foi possível alterar o deploy automático. Tente novamente.",
  "services.deployHookTitle": "Deploy Hook",
  "services.deployHookDescription":
    "Dispare um deploy a partir do CI com uma única URL secreta.",
  "services.deployHookURLLabel": "URL do Deploy Hook",
  "services.deployHookReveal": "Mostrar URL do Deploy Hook",
  "services.deployHookHide": "Ocultar URL do Deploy Hook",
  "services.deployHookCopy": "Copiar URL do Deploy Hook",
  "services.deployHookCopied": "URL do Deploy Hook copiada.",
  "services.deployHookCopyError":
    "Não foi possível copiar a URL do Deploy Hook.",
  "services.deployHookSecretHint":
    "Mantenha esta URL em segredo. Quem a tiver pode fazer deploy deste serviço sem uma chave de API.",
  "services.deployHookRegenerate": "Gerar hook novamente",
  "services.deployHookRegenerateTitle": "Gerar o Deploy Hook novamente?",
  "services.deployHookRegenerateWarning":
    "A URL atual deixará de funcionar imediatamente. Atualize todos os sistemas de CI, cron jobs e integrações que a usam.",
  "services.deployHookCancel": "Cancelar",
  "services.deployHookRegenerateConfirm": "Gerar novamente",
  "services.deployHookRegenerated":
    "Deploy Hook gerado novamente. A URL antiga não funciona mais.",
  "services.deployHookRegenerateError":
    "Não foi possível gerar o Deploy Hook novamente. Tente novamente.",
  "services.deployHookLoadError":
    "Não foi possível carregar a URL do Deploy Hook.",
  "services.colType": "Tipo",
  "services.typeWeb": "Web Service",
  "services.typePrivate": "Private Service",
  "services.typeWorker": "Background Worker",
  "services.typeCron": "Cron Job",
  "services.typeStatic": "Static Site",
  "services.staticCancel": "Cancelar",
  "services.publishPathEscapes":
    "Este caminho sai do repositório. Um diretório de publicação é resolvido a partir do diretório raiz, então remova os segmentos “..”.",
  "services.publishPathControlChar":
    "Não pode conter um caractere de controle nem uma quebra de linha",
  "services.publishPathLabel": "Diretório de publicação",
  "services.publishPathPlaceholder": "dist",
  "services.publishPathEdit": "Editar diretório de publicação",
  "services.publishPathHint":
    "O caminho relativo do diretório que contém os assets compilados a publicar. Exemplos: {build}, {dist} e {frontend}.",
  "services.publishPathSaved": "Diretório de publicação atualizado",
  "services.publishPathRepublishNote":
    "O site será publicado novamente em instantes.",
  "services.publishPathError":
    "Não foi possível atualizar o diretório de publicação",
  "services.routesTitle": "Redirecionamentos e reescritas",
  "services.routesHint":
    "As regras são avaliadas em ordem, e a primeira correspondência vence. Um redirecionamento retorna 301; uma reescrita serve outro caminho (um fallback de SPA reescreve /* para /index.html). Um segmento :name captura um segmento de caminho, ex.: /blog/posts/:postid → /blog/:postid.",
  "services.routeAdd": "Adicionar regra",
  "services.routeType": "Ação",
  "services.routeSource": "Origem",
  "services.routeDestination": "Destino",
  "services.routeRewrite": "Reescrita",
  "services.routeRedirect": "Redirecionamento",
  "services.routeTypeAria": "Ação da regra {n}",
  "services.routeSourceAria": "Origem da regra {n}",
  "services.routeDestinationAria": "Destino da regra {n}",
  "services.routeMoveUp": "Mover regra {n} para cima",
  "services.routeMoveDown": "Mover regra {n} para baixo",
  "services.routeRemove": "Remover regra {n}",
  "services.routesLimitReached": "Limite máximo de {max} regras atingido.",
  "services.routesLimitExceeded":
    "São permitidas no máximo {max} regras. Remova as regras extras para salvar.",
  "services.routesSave": "Salvar rotas",
  "services.staticRuleRequired": "Obrigatório",
  "services.staticRulePathSlash": "Deve ser um caminho começando com /",
  "services.staticRuleExternalHost":
    "Use uma URL http(s) simples com um host fixo, ex.: https://example.org/new",
  "services.staticRuleRewritePublicHost":
    "Deve ser um host acessível publicamente, não um endereço privado, loopback, link-local ou interno",
  "services.staticRuleLocalPath": "Deve ser um caminho neste site, não //host",
  "services.staticRuleDestinationPathOrUrl":
    "Deve ser um caminho ou uma URL http(s)",
  "services.staticRuleFixRows": "Corrija as linhas marcadas para salvar.",
  "services.staticRuleEmptyRow":
    "Preencha ou remova a linha vazia para salvar.",
  "services.staticRuleRow": "Linha {row}:",
  "services.staticRulePathTooLong": "No máximo 2048 bytes",
  "services.staticRuleSourceRepeatsPlaceholder":
    "Cada :name pode aparecer apenas uma vez na origem",
  "services.staticRuleUndeclaredPlaceholder":
    "Usa um :name que a origem não declara",
  "services.staticRuleHeaderNameTooLong": "No máximo 256 caracteres",
  "services.staticRuleHeaderNameInvalid":
    "Não é um nome de cabeçalho HTTP válido",
  "services.staticRuleHeaderNameReserved":
    "Este cabeçalho é definido pelo servidor e não pode ser substituído",
  "services.staticRuleHeaderValueTooLong": "No máximo 4096 bytes",
  "services.staticRuleHeaderValueInvalid":
    "Contém um caractere que um valor de cabeçalho não pode ter",
  "services.staticRuleCookieDomain":
    "Set-Cookie não pode definir um Domain em hospedagem compartilhada",
  "services.staticRoutesSaved": "Rotas atualizadas",
  "services.staticRoutesError": "Não foi possível atualizar as rotas",
  "services.headersTitle": "Cabeçalhos de resposta",
  "services.headersHint":
    "Cabeçalhos de resposta personalizados adicionados às respostas cujo caminho corresponde. Cabeçalhos de enquadramento do corpo e de conexão, como Content-Length, são definidos pelo servidor e não podem ser substituídos. Defina Content-Encoding apenas em arquivos que realmente estão armazenados compactados.",
  "services.headerAdd": "Adicionar cabeçalho",
  "services.headerPath": "Caminho",
  "services.headerName": "Nome",
  "services.headerValue": "Valor",
  "services.headerPathAria": "Caminho do cabeçalho {n}",
  "services.headerNameAria": "Nome do cabeçalho {n}",
  "services.headerValueAria": "Valor do cabeçalho {n}",
  "services.headerRemove": "Remover cabeçalho {n}",
  "services.headersLimitReached": "Limite máximo de {max} cabeçalhos atingido.",
  "services.headersLimitExceeded":
    "São permitidos no máximo {max} cabeçalhos. Remova os cabeçalhos extras para salvar.",
  "services.headersSave": "Salvar cabeçalhos",
  "services.staticHeadersSaved": "Cabeçalhos atualizados",
  "services.staticHeadersError": "Não foi possível atualizar os cabeçalhos",
  "services.typeUnknown": "Serviço",
  "services.cronRunColDuration": "Duração",
  "services.cronRunStatusSucceeded": "Execução bem-sucedida",
  "services.cronRunStatusFailed": "Execução com falha",
  "services.cronRunStatusCanceled": "Cancelada",
  "services.cronRunStatusInProgress": "Em andamento",
  "services.cronRunStatusLastSuccessful": "Última execução bem-sucedida",
  "services.cronRunCancel": "Cancelar",
  "services.cronRunCancelError":
    "Não foi possível cancelar a execução do cron.",
  "services.cronTriggerRun": "Disparar execução",
  "services.cronTriggerError":
    "Não foi possível disparar uma execução. Tente novamente em instantes.",
  "services.cronTriggerForbidden":
    "Você não tem permissão para executar este Cron Job.",
  "services.cronTriggerNoBuild":
    "Nenhuma build bem-sucedida detectada. Veja {deploys}.",
  "services.cronTriggerSuspended":
    "Retome este Cron Job para disparar uma execução.",
  "services.cronRunsLoadMore": "Carregar mais",
  "services.cronRunsLoadingMore": "Carregando…",
  "services.cronRunsLoadError":
    "Não foi possível carregar as execuções do cron.",
  "services.cronRunsLoadFailed":
    "Desculpe. Não foi possível carregar as execuções deste Cron Job. Atualize e tente novamente.",
  "services.cronRunsSearchPlaceholder": "Pesquisar execuções do Cron Job",
  "services.cronRunsSearchClear": "Limpar pesquisa",
  "services.cronRunsColRun": "Execução",
  "services.cronRunsColTrigger": "Gatilho",
  "services.cronRunTitle": "Execução do Cron Job",
  "services.cronRunStartedAgo": "Executado {timestamp}",
  "services.cronRunBy": "por {user}",
  "services.cronRunByYou": "por você",
  "services.cronRunCanceledBy": "Cancelada por {user}",
  "services.cronRunCanceledByYou": "Cancelada por você",
  "services.cronRunTriggerScheduled": "Agendada",
  "services.cronRunTriggerManual": "Manual",
  "services.cronRunsNoMatchTitle": "Nenhum resultado correspondente",
  "services.cronRunsNoMatchBody":
    "Não encontrou o que procura? Tente ajustar a pesquisa e verificar se há erros de digitação.",
  "services.cronRunsResetSearch": "Redefinir pesquisa",
  "services.cronRunsEmptyRecentTitle":
    "Este Cron Job não foi executado nos últimos 90 dias.",
  "services.cronRunsEmptyRecentBody":
    "Você pode disparar uma execução manualmente ou aguardar a próxima execução agendada.",
  "services.cronRunsEmptyNeverTitle": "Este Cron Job ainda não foi executado.",
  "services.cronRunsEmptyNeverBody":
    "Ele será executado quando a primeira build terminar, ou você pode disparar uma execução manualmente.",
  "services.cronRunsCount_one": "{count} execução",
  "services.cronRunsCount_many": "{count} de execuções",
  "services.cronRunsCount_other": "{count} execuções",
  "services.deleteOrSuspendTitle": "Excluir ou suspender",
  "services.deleteConfirmPrompt": "Digite {phrase} abaixo para confirmar.",
  "services.deleteCancel": "Cancelar",
  "services.deleteServiceType": "Excluir {type}",
  "services.deleteConfirmResources":
    "Todos os recursos de {name} deixarão de funcionar imediatamente. Esta ação não pode ser desfeita.",
  "services.deleteConfirmQuestion":
    "Tem certeza de que deseja excluir este {type}?",
  "services.deleteFailed":
    "Não foi possível excluir o serviço por completo. Tentar novamente?",
  "services.suspendServiceType": "Suspender {type}",
  "services.resumeServiceType": "Retomar {type}",
  "services.suspendNotBilled": "Você não será cobrado por serviços suspensos.",
  "services.suspendConfirmBody": "Confirme que deseja suspender {name}.",
  "services.suspendConfirmPrompt": "Digite {phrase} abaixo para confirmar.",
  "services.toastSuspended": "{name} foi suspenso.",
  "services.toastSuspendError":
    "Ocorreu um erro ao suspender {name}. Tente novamente.",
  "services.buildAndDeployTitle": "Build e deploy",
  "services.deleteSuccess": "{name} excluído",
  "services.newServiceButton": "Novo serviço",
  "services.createTitle": "Novo serviço",
  "services.createWebTitle": "Novo Web Service",
  "services.createWebDescription":
    "Faça o deploy de um serviço web a partir de um repositório Git ou de uma imagem Docker.",
  "services.createPrivateTitle": "Novo Private Service",
  "services.createPrivateDescription":
    "Faça o deploy de um serviço privado a partir de um repositório Git ou de uma imagem Docker.",
  "services.createWorkerTitle": "Novo Background Worker",
  "services.createWorkerDescription":
    "Faça o deploy de um worker em segundo plano a partir de um repositório Git ou de uma imagem Docker.",
  "services.createStaticTitle": "Novo Static Site",
  "services.createStaticDescription":
    "Faça o build e o deploy de um site estático a partir de um repositório Git.",
  "services.createCronTitle": "Novo Cron Job",
  "services.createCronDescription":
    "Execute um comando em um agendamento recorrente.",
  "services.createSourceTitle": "Código-fonte",
  "services.createTabGitHub": "GitHub",
  "services.createTabPublicGit": "URL Git pública",
  "services.createTabImage": "Imagem existente",
  "services.createRepoSearchShort": "Buscar…",
  "services.createRepoCurrent": "Atual",
  "services.createRepoSearchPlaceholder": "Pesquisar repositórios…",
  "services.createRepoPrivateBadge": "Privado",
  "services.createRepoEmpty": "Nenhum repositório encontrado.",
  "services.createRepoNoMatch": "Nenhum repositório corresponde à sua busca.",
  "services.createRepoEmptyHint":
    "Dê ao bex acesso a um repositório no GitHub ou conecte outra conta.",
  "services.createRepoLoadError":
    "Não foi possível carregar seus repositórios.",
  "services.createRepoListLabel": "Repositórios",
  "services.createRepoClearSearch": "Limpar busca",
  "services.sourceNoChangesDeploy": "Nenhuma alteração para fazer deploy.",
  "services.sourceNoChangesConnect": "Nenhuma alteração para conectar.",
  "services.sourceSelectRepo": "Selecione um repositório.",
  "services.sourceSelectBuildSource": "Selecione uma origem de build.",
  "services.sourceEnterRepoUrl": "Informe a URL de um repositório.",
  "services.sourceEnterImage": "Informe uma imagem.",
  "services.createRepoOpenCredentials": "Abrir Credenciais",
  "services.sourcePending": "Nova origem: {source}",
  "services.sourceBranchLocked":
    "Disponível quando você escolher um repositório.",
  "services.sourceNoBuildSources": "Nenhuma origem de build para escolher.",
  "services.sourceFixField": "Preencha os campos acima para continuar.",
  "services.createRepoNoMatchHint":
    "Não está na lista? Dê ao bex acesso a ele no GitHub ou conecte outra conta.",
  "services.sourceBranchLockedUrl":
    "Disponível quando você informar a URL de um repositório.",
  "services.createGitConnectPromptTitle": "Conectar GitHub",
  "services.createGitConnectPromptBody":
    "Conecte sua conta do GitHub para fazer deploy de repositórios privados ou públicos.",
  "services.createPublicUrlLabel": "URL do repositório",
  "services.createPublicUrlPlaceholder": "https://github.com/you/your-repo",
  "services.createPublicUrlError":
    "Informe uma URL https:// ou uma URL SSH do GitHub (git@github.com:owner/repo.git).",
  "services.createPublicUrlFileError":
    "Use a URL do repositório, não a de uma página de arquivo.",
  "services.createImageLabel": "URL da imagem",
  "services.createImagePlaceholder": "docker.io/library/nginx:latest",
  "services.imageCheckFullName": "Informe o nome completo da imagem.",
  "services.imageCheckGitRepository":
    "URL de imagem inválida – você queria implantar um repositório Git em vez disso?",
  "services.imageUrlDescription": "A URL da sua imagem externa.",
  "services.imageCheckHelper": "Implante uma imagem de um registro Docker",
  "services.imageCheckChecking": "Verificando a imagem",
  "services.imageCheckDoesNotExist":
    "Nenhuma imagem pública encontrada. Parece que você está usando uma imagem privada: adicione uma credencial ou verifique se há erros na URL da imagem.",
  "services.imageCheckDoesNotExistWithCredential":
    "A URL da imagem e a credencial de registro informadas são inválidas.",
  "services.imageCheckInvalidUrl": "A URL da imagem informada é inválida.",
  "services.imageCheckInvalidCredential":
    "A credencial de registro informada é inválida.",
  "services.imageCheckUnsupportedPlatform":
    "A URL informada aponta para uma imagem com uma plataforma inválida. As imagens devem ser compiladas para a plataforma linux/amd64.",
  "services.imageCheckTooLarge":
    "O tamanho compactado desta imagem Docker é maior que o limite permitido.",
  "services.imageCheckError": "Ocorreu um erro.",
  "services.imageCheckPublic":
    "Esta é uma imagem pública que pode ser acessada sem credenciais.",
  "services.imageCheckAuthorized":
    "Conseguimos autorizar o acesso a esta imagem com a credencial selecionada.",
  "services.createBlockedImageChecking": "Verificando a imagem…",
  "services.createBlockedImage":
    "Não é possível implantar esta imagem. Verifique a URL da imagem e a credencial.",
  "services.sourceCheckingImage": "Verificando a imagem…",
  "services.createRegistryCredentialLabel": "Credencial de registro",
  "services.createRegistryCredentialPlaceholder":
    "Selecione uma credencial de registro",
  "services.createRegistryCredentialNone":
    "Nenhuma credencial — imagem pública",
  "services.createRegistryCredentialDescription":
    "Escolha uma credencial armazenada do workspace quando a imagem ou a imagem base do Dockerfile for privada.",
  "services.registryCredentialEmpty":
    "Não há credenciais de registro armazenadas disponíveis.",
  "services.registryCredentialListError":
    "Não foi possível carregar as credenciais de registro.",
  "services.registryCredentialManage": "Gerenciar credenciais de registro",
  "services.registryCredentialAdd": "Adicionar credencial",
  "services.registryCredentialSave": "Salvar credencial",
  "services.registryCredentialSaved": "Credencial de registro atualizada.",
  "services.registryCredentialCleared": "Credencial de registro removida.",
  "services.registryCredentialError":
    "Não foi possível atualizar a credencial de registro.",
  "services.headerRegistryCredential": "Credencial de registro:",
  "services.createSettingsTitle": "Configurações",
  "services.createFieldName": "Nome",
  "services.createFieldNamePlaceholder": "my-service",
  "services.createFieldNameError":
    "Informe um nome de até 100 caracteres, sem quebras de linha nem caracteres de controle.",
  "services.createFieldNameResourceName": "Nome do recurso: {name}",
  "services.createFieldNameTaken": "O nome já está em uso",
  "services.createFieldNameUseSuggestion": "Usar {name}",
  "services.createFieldNameChecking": "Verificando disponibilidade…",
  "services.createFieldBranch": "Branch",
  "services.createFieldBranchPlaceholder": "Branch padrão do repositório",
  "services.createFieldRootDir": "Diretório raiz",
  "services.createFieldRootDirPlaceholder": "ex.: backend",
  "services.createFieldRootDirHint":
    "Subdiretório a partir do qual fazer o build. Deixe em branco para usar a raiz do repositório.",
  "services.createFieldRuntime": "Runtime",
  "services.createFieldBuildCommand": "Comando de build",
  "services.createFieldStartCommand": "Comando de início",
  "services.createFieldDockerfilePath": "Caminho do Dockerfile",
  "services.createFieldDockerfilePathPlaceholder": "Dockerfile",
  "services.createFieldDockerfilePathHint":
    "Caminho relativo ao Diretório raiz. Deixe em branco para Dockerfile.",
  "services.createFieldDockerCommand": "Comando Docker",
  "services.createFieldDockerCommandPlaceholder": "Usar o CMD do Dockerfile",
  "services.imageCommandPlaceholder": "Usar o comando padrão da imagem",
  "services.createRuntimeNode": "Node",
  "services.createRuntimePython": "Python 3",
  "services.createRuntimeGo": "Go",
  "services.createRuntimeRuby": "Ruby",
  "services.createRuntimeRust": "Rust",
  "services.createRuntimeElixir": "Elixir",
  "services.createRuntimeDocker": "Docker",
  "services.createFieldPlan": "Plano de computação",
  "services.createFieldAutoDeploy": "Deploy automático a cada push",
  "services.createFieldAutoDeployHint":
    "Faz um novo deploy automaticamente quando você faz push para este branch.",
  "services.createCancel": "Cancelar",
  "services.createSubmit": "Fazer deploy do serviço",
  "services.createSuccess": "Fazendo deploy de {name}…",
  "services.createError": "Não foi possível criar {name}. Tente novamente.",
  "services.scaleSuccess_one": "Escalando para {count} instância…",
  "services.scaleSuccess_many": "Escalando para {count} de instâncias…",
  "services.scaleSuccess_other": "Escalando para {count} instâncias…",
  "services.scaleError": "Falha ao atualizar o número de instâncias.",
  "services.createTypePickerTitle": "Tipo de serviço",
  "services.createTypeWebDesc": "Exponha seu serviço em uma URL pública",
  "services.createTypePrivateDesc":
    "Acessível somente dentro da rede da plataforma",
  "services.createTypeWorkerDesc":
    "Execute processamento em segundo plano sem porta nem URL",
  "services.createTypeCronDesc":
    "Execute um comando em um agendamento recorrente",
  "services.createTypeStaticDesc":
    "Faça o build e sirva um site estático a partir de armazenamento de objetos",
  "services.createFieldSchedule": "Agendamento",
  "services.createFieldSchedulePlaceholder": "*/5 * * * *",
  "services.createFieldScheduleError":
    "Informe uma expressão cron válida de 5 campos, ex.: 0 0 * * *.",
  "services.createFieldCommand": "Comando",
  "services.createFieldCommandPlaceholder": "python script.py",
  "services.createFieldCommandHint":
    "O comando a ser executado periodicamente.",
  "services.createFieldPublishPath": "Diretório de publicação",
  "services.createFieldPublishPathPlaceholder": "ex.: dist",
  "services.createFieldPublishPathHint":
    "A pasta com o site compilado, relativa ao diretório raiz (ex.: dist, ou . para o próprio diretório raiz).",
  "services.createFieldPublishPathRequired":
    "Obrigatório. Informe o diretório de saída do build a servir como raiz do site, relativo ao Diretório raiz (ex.: dist, build, public, ou . para o próprio Diretório raiz — a raiz do repositório quando o Diretório raiz está em branco).",
  "services.createNoPublicUrlNote": "Este tipo de serviço não tem URL pública.",
  "services.createFieldEnvVarsTitle": "Variáveis de ambiente",
  "services.createFieldEnvVarsAdd": "Adicionar variável",
  "services.envRowKey": "Chave da variável {n}",
  "services.envRowValue": "Valor da variável {n}",
  "services.envRowGenerate": "Gerar valor para a variável {n}",
  "services.envRowRemove": "Remover variável {n}",
  "services.fileRowName": "Nome do arquivo secreto {n}",
  "services.fileRowContent": "Conteúdo do arquivo secreto {n}",
  "services.fileRowRemove": "Remover arquivo secreto {n}",
  "services.createFieldEnvVarsKey": "Chave",
  "services.createFieldEnvVarsValue": "Valor",
  "services.createFieldEnvVarsKeyPlaceholder": "KEY_NAME",
  "services.createFieldEnvVarsValuePlaceholder": "valor",
  "services.createFieldSecretFilesTitle": "Arquivos secretos",
  "services.createFieldSecretFilesAdd": "Adicionar arquivo secreto",
  "services.createFieldSecretFilesNamePlaceholder": "credentials.json",
  "services.createFieldSecretFilesContentPlaceholder":
    "Cole o conteúdo secreto",
  "services.createFieldEnvironmentTitle": "Projeto e ambiente",
  "services.createFieldProject": "Projeto",
  "services.createFieldProjectNone": "Sem projeto",
  "services.createFieldEnvironment": "Ambiente",
  "services.createFieldEnvironmentNone": "Sem ambiente",
  "services.createFieldEnvironmentHint":
    "Selecionar um ambiente também adiciona o serviço ao projeto pai dele.",
  "services.navEvents": "Eventos",
  "services.navDeploys": "Deploys",
  "services.navRuns": "Execuções",
  "services.navDisk": "Disco",
  "services.diskDescription":
    "Anexe um SSD para manter os dados do sistema de arquivos do seu serviço entre deploys. Os discos são cobrados a US$ 0,175/GB por mês.",
  "services.diskEmptyTitle": "Nenhum disco anexado",
  "services.diskEmptyBody":
    "Somente os arquivos no caminho de montagem do disco são preservados entre deploys e reinicializações.",
  "services.diskPaidOnly":
    "Discos exigem um plano de computação pago. Faça upgrade do plano deste serviço para anexar um.",
  "services.diskPendingPaidDeploy":
    "Este serviço ainda está em execução no plano Free. Faça o deploy do plano de computação salvo antes de adicionar um disco.",
  "services.diskApplyingPaidDeploy":
    "Este serviço ainda está em execução no plano Free. Você poderá adicionar um disco quando o deploy atual terminar.",
  "services.diskPendingFreeDeploy":
    "Um downgrade para o plano Free está salvo para o próximo deploy. Discos exigem um plano de computação pago.",
  "services.diskApplyingFreeDeploy":
    "Um downgrade para o plano Free entra em vigor quando o deploy atual terminar. Discos exigem um plano de computação pago.",
  "services.diskSingleInstanceOnly":
    "Serviços com disco persistente podem executar apenas uma única instância. Reduza para 1 instância antes de adicionar um disco.",
  "services.diskAutoscalingUnsupported":
    "Serviços com disco persistente não podem usar escalonamento automático. Desative o escalonamento automático antes de adicionar um disco.",
  "services.diskAddAction": "Adicionar disco",
  "services.createDiskRemove": "Remover disco",
  "services.createEnvGroupsDescription":
    "Grupos de ambiente são coleções de variáveis de ambiente e arquivos secretos que você pode compartilhar entre vários serviços.",
  "services.createEnvGroupPlaceholder": "Selecione um grupo de ambiente…",
  "services.createEnvGroupRowLabel": "Grupo de ambiente vinculado {n}",
  "services.createEnvGroupAddLabel": "Vincular um grupo de ambiente",
  "services.diskLoadErrorTitle":
    "Não foi possível carregar o disco deste serviço",
  "services.diskWarningsTitle": "Observe o seguinte:",
  "services.diskWarningZeroDowntime":
    "Anexar um disco desativa os deploys sem downtime para o serviço.",
  "services.diskWarningSingleInstance":
    "Serviços com um disco anexado não podem escalar para várias instâncias.",
  "services.diskWarningOnePerService":
    "Você pode anexar no máximo um disco por serviço.",
  "services.diskWarningMountPathOnly":
    "Somente os arquivos no caminho de montagem do seu disco são mantidos.",
  "services.diskWarningNoSharing":
    "Outros serviços não podem acessar o disco deste serviço.",
  "services.diskMountPathLabel": "Caminho de montagem",
  "services.diskMountPathHint":
    "O caminho de montagem absoluto do disco. Somente os arquivos neste caminho são mantidos entre deploys. Não pode ser o diretório raiz (/).",
  "services.diskMountPathRequired": "Informe um caminho de montagem.",
  "services.diskMountPathAbsolute":
    "O caminho de montagem deve ser absoluto (começar com /).",
  "services.diskMountPathTooLong":
    "O caminho de montagem deve ter no máximo 255 caracteres.",
  "services.diskMountPathNotRoot":
    "O caminho de montagem não pode ser o diretório raiz nem terminar com barra.",
  "services.diskMountPathReserved":
    "Esse caminho é reservado pela plataforma. Monte um subdiretório dele.",
  "services.diskMountPathInvalidChars":
    "O caminho de montagem não pode conter dois-pontos (:) nem caracteres de controle.",
  "services.diskMountPathNotCanonical":
    "O caminho de montagem deve ser canônico, sem segmentos '//', '.' ou '..'.",
  "services.diskSizeLabel": "Tamanho",
  "services.diskSizeHint":
    "Você pode aumentar o tamanho depois, mas não pode diminuí-lo. Recomendamos começar com o menor valor que atenda ao seu caso de uso.",
  "services.diskSizeRange":
    "Insira um número inteiro de GB entre {min} e {max}.",
  "services.diskSizeAboveMax": "Para tamanhos maiores que 1 TB, {support}.",
  "services.diskSizeChip": "{size} GB",
  "services.diskAddSuccess":
    "Disco anexado. O serviço está sendo reimplantado.",
  "services.diskGrowLabel": "Aumentar tamanho (GB)",
  "services.diskGrowAction": "Aumentar tamanho",
  "services.diskGrowHint":
    "O aumento de tamanho não causa downtime, e o armazenamento adicional fica disponível em poucos segundos. Um disco nunca pode ser reduzido.",
  "services.diskResizeSuccess": "Tamanho do disco aumentado.",
  "services.diskDeleteAction": "Excluir disco",
  "services.diskDeleteTitle": "Excluir este disco?",
  "services.diskDeleteWarning":
    "Todos os dados do disco serão perdidos e o serviço perderá o acesso a ele imediatamente. Os snapshots dele também serão excluídos. Isso não pode ser desfeito.",
  "services.diskDeleteConfirm": "Excluir disco",
  "services.diskDeleteSuccess": "Disco excluído.",
  "services.diskSnapshotsTitle": "Snapshots",
  "services.diskSnapshotsDescription":
    "Restaure um disco para um estado capturado anteriormente. O bex captura um snapshot de cada disco a cada 24 horas. Os snapshots ficam disponíveis por sete dias após a captura. {dataLoss}",
  "services.diskSnapshotsDataLossWarning":
    "Todas as alterações feitas no seu disco após o snapshot selecionado serão perdidas!",
  "services.diskSnapshotsCadenceNotice":
    "Os snapshots de disco são feitos a cada 24 horas.",
  "services.diskSnapshotsNotConfiguredTitle":
    "Os snapshots não estão configurados",
  "services.diskSnapshotsNotConfiguredBody":
    "Este deploy do bex não foi configurado com um armazenamento de objetos para snapshots de disco, então nenhum está sendo feito. Seus dados não são afetados — peça a um operador para ativá-los.",
  "services.diskSnapshotsEmptyTitle": "Ainda não há snapshots",
  "services.diskSnapshotsEmptyBody":
    "O primeiro snapshot é feito na próxima execução noturna.",
  "services.diskSnapshotsFailedTitle": "O último snapshot falhou",
  "services.diskSnapshotsFailedReadBody":
    "Parte deste disco não pôde ser lida, então nenhum snapshot foi feito e as alterações recentes não têm backup. Os snapshots existentes não são afetados. Se acontecer de novo, {support}.",
  "services.diskSnapshotsFailedUploadBody":
    "O snapshot não pôde ser salvo no armazenamento, então as alterações recentes não têm backup. Os snapshots existentes não são afetados; a próxima execução noturna tentará novamente.",
  "services.diskSnapshotsFailedConfigBody":
    "O job de snapshot não pôde ser iniciado corretamente, então as alterações recentes não têm backup. Os snapshots existentes não são afetados. {support}.",
  "services.diskSnapshotsFailedOtherBody":
    "A última tentativa de snapshot falhou, então as alterações recentes não têm backup. Os snapshots existentes não são afetados. Se acontecer de novo, {support}.",
  "services.diskSnapshotsOverdueTitle": "Nenhum snapshot recente",
  "services.diskSnapshotsOverdueBody":
    "O snapshot noturno esperado até {dueBy} não foi feito, então as alterações recentes neste disco não têm backup. Os snapshots existentes não são afetados. Se isso persistir, {support}.",
  "services.diskSnapshotsNotRunningTitle": "Os snapshots não estão em execução",
  "services.diskSnapshotsNotRunningBody":
    "O bex não conseguiu agendar os snapshots noturnos deste disco, então as novas alterações não estão tendo backup. Os snapshots existentes não são afetados. {support}.",
  "services.diskSnapshotsUnavailableTitle": "Os snapshots estão indisponíveis",
  "services.diskRestoreDatabaseWarning":
    "Não restaure um disco para recuperar um banco de dados que roda nele — restaurar arquivos por baixo de um banco de dados em execução pode corrompê-lo. Use o backup e a restauração do próprio banco de dados.",
  "services.diskRestoreAction": "Restaurar",
  "services.diskRestoreTitle": "Restaurar este snapshot?",
  "services.diskRestoreWarning":
    "O serviço é interrompido, o disco é substituído por este snapshot e o serviço é reiniciado. {dataLoss} Isso não pode ser desfeito.",
  "services.diskRestoreDataLossClause":
    "Tudo o que foi gravado após o snapshot é perdido.",
  "services.diskRestoreConfirm": "Restaurar disco",
  "services.diskUnsupportedType":
    "Discos persistentes precisam de uma instância de longa duração para serem montados, então estão disponíveis em Web Services, Private Services e Background Workers.",
  "services.diskSudoPrompt": "Para continuar, digite {phrase}",
  "services.diskConfigTitle": "Configuração do disco",
  "services.diskConfigDescription":
    "Configure o caminho de montagem e o tamanho deste disco.",
  "services.diskSizeUnit": "GB",
  "services.diskEditAction": "Editar",
  "services.diskDeleteCardTitle": "Excluir disco",
  "services.diskDeleteCardDescription":
    "O disco será desanexado deste serviço e todos os dados nele serão excluídos permanentemente.",
  "services.diskRestoreStarted":
    "Restaurando o disco. O serviço fica parado até a conclusão.",
  "services.diskRestorePendingTitle": "Restauração de snapshot pendente",
  "services.diskRestoreRunningTitle": "Restauração de snapshot em andamento",
  "services.diskRestoreActiveBody":
    "Seu serviço permanece parado enquanto o snapshot é restaurado. Outra restauração não pode começar até esta terminar.",
  "services.diskRestoreFailedTitle": "Falha ao restaurar snapshot",
  "services.diskRestoreFailedBody":
    "Seu serviço está mantido em 0 réplicas para proteger o disco contra dados parciais. Tente restaurar um snapshot abaixo novamente ou exclua o disco para recuperar.",
  "services.diskRestoreSucceededTitle": "Restauração de snapshot concluída",
  "services.diskRestoreSucceededBody":
    "A última restauração de snapshot terminou em {completedAt}.",
  "services.diskRestoreSucceededBodyNoTime":
    "A última restauração de snapshot terminou.",
  "services.navShell": "Shell",
  "services.navCompute": "Computação",
  "services.eventsCount_one": "{count} evento",
  "services.eventsCount_many": "{count} de eventos",
  "services.eventsCount_other": "{count} eventos",
  "services.eventsCountAtLeast_one": "{count}+ eventos",
  "services.eventsCountAtLeast_many": "{count}+ eventos",
  "services.eventsCountAtLeast_other": "{count}+ eventos",
  "services.eventsEmptyTitle": "Ainda não há eventos",
  "services.eventsEmpty":
    "Os deploys e as alterações do serviço aparecerão aqui.",
  "services.eventsErrorTitle": "Os eventos não estão disponíveis",
  "services.eventsErrorDescription":
    "Não foi possível carregar os eventos deste serviço.",
  "services.eventsRetry": "Tentar novamente",
  "services.eventsLoadOlder": "Carregar eventos mais antigos",
  "services.eventsLoadingOlder": "Carregando eventos mais antigos…",
  "services.eventsHistoryEnd":
    "Você chegou ao início do histórico deste serviço.",
  "services.eventsFilter": "Filtrar eventos",
  "services.eventsFilterSelected": "Tipos de evento: {count}",
  "services.eventsFilterSearch": "Buscar tipos de evento",
  "services.eventsFilterShowAll": "Mostrar todos os eventos",
  "services.eventsShownOf": "Mostrando {shown} de {total}",
  "services.eventsFilterAll": "Todos os eventos",
  "services.eventsFilterNoMatches":
    "Nenhum tipo de evento corresponde à sua busca.",
  "services.eventsFilterEmptyTitle": "Nenhum evento correspondente",
  "services.eventsFilterEmpty":
    "Escolha mais tipos de evento ou carregue um histórico mais antigo.",
  "services.eventsFilterNoneTitle": "Nenhum tipo de evento selecionado",
  "services.eventsFilterNone": "Escolha pelo menos um tipo para ver eventos.",
  "services.eventsFilterGroup.deploy": "Deploy",
  "services.eventsFilterGroup.serviceStatus": "Status do serviço",
  "services.eventsFilterGroup.scaling": "Escalonamento",
  "services.eventsFilterGroup.maintenanceMode": "Modo de manutenção",
  "services.eventsFilterGroup.edgeCache": "Cache de borda",
  "services.eventsFilterGroup.configuration": "Configuração",
  "services.eventsFilterGroup.other": "Outros",
  "services.eventsActor": "por {actor}",
  "services.eventsActorYou": "por você",
  "services.eventsDeployReference": "Deploy {id}",
  "services.eventsTriggerRollback": "Rollback",
  "services.eventsTriggerApi": "Disparado via {client}",
  "services.eventsTriggerApiBy": "Disparado por {user} via {client}",
  "services.eventsTriggerApiByYou": "Disparado por você via {client}",
  "services.eventsTriggerManual": "Disparado manualmente pelo painel",
  "services.eventsTriggerManualByYou":
    "Disparado manualmente por você pelo painel",
  "services.eventsTriggerManualBy":
    "Disparado manualmente por {user} pelo painel",
  "services.eventsTriggerEnvUpdated": "Ambiente atualizado",
  "services.eventsTriggerEnvUpdatedByYou": "Ambiente atualizado por você",
  "services.eventsTriggerEnvUpdatedBy": "Ambiente atualizado por {user}",
  "services.eventsTriggerProperty": "Atualização de {property}",
  "services.eventsTriggerPropertyByYou": "Você atualizou {property}",
  "services.eventsTriggerPropertyBy": "{user} atualizou {property}",
  "services.eventsTriggerRollbackTo": "Reversão para {target}",
  "services.eventsTriggerRollbackToByYou": "Você reverteu para {target}",
  "services.eventsTriggerRollbackToBy": "{user} reverteu para {target}",
  "services.eventsTriggerNewCommit": "Novo commit via deploy automático",
  "services.eventsTriggerNewBuild": "Novo build via deploy automático",
  "services.eventsTriggerDeployHook": "Disparado via Deploy Hook",
  "services.eventsTriggerClearCache": "Cache de build limpo",
  "services.eventsTriggerDeployedByRender":
    "A plataforma faz manutenção periódica sem tempo de inatividade.",
  "services.eventsTypeFirstDeployStarted": "Primeiro deploy iniciado",
  "services.eventsTypeFirstBuildStarted": "Primeiro build iniciado",
  "services.eventsTypeFirstBuildBlocked": "Primeiro build bloqueado",
  "services.eventsTypeDeployStarted": "Deploy iniciado",
  "services.eventsTypeDeployFinished": "Deploy concluído",
  "services.eventsTypeZeroDowntimeRedeployStarted":
    "Reimplantação sem tempo de inatividade iniciada",
  "services.eventsTypeZeroDowntimeRedeployEnded":
    "Reimplantação sem tempo de inatividade concluída",
  "services.eventsRedeployTrigger.node_replacement": "Nó substituído",
  "services.eventsRedeployTrigger.node_consolidation":
    "Nó removido pelo escalonamento automático",
  "services.eventsTypePipelineMinutesExhausted":
    "Minutos de pipeline esgotados",
  "services.eventsTypeEdgeCacheEnabled": "Cache de borda ativado",
  "services.eventsTypeEdgeCacheDisabled": "Cache de borda desativado",
  "services.eventsTypeEdgeCachePurged": "Cache de borda limpo",
  "services.eventsTypeImagePullFailed": "Falha ao baixar a imagem",
  "services.eventsTypeArtifactFetchFailed": "Falha ao obter artefato",
  "services.eventsTypeArtifactSourceChanged": "Origem de build alterada",
  "services.eventsArtifactSourceChanged": "Origem de build {from} → {to}",
  "services.eventsArtifactSourceLinked": "Vinculado à origem de build {to}",
  "services.eventsArtifactSourceUnlinked":
    "Desvinculado da origem de build {from}",
  "services.eventsBuildReference": "Build {id}",
  "services.eventsTypeSuspended": "Suspenso",
  "services.eventsTypeResumed": "Retomado",
  "services.eventsTypeRestarted": "Servidor reiniciado",
  "services.eventsTypeInstanceFailed": "Falha na instância",
  "services.eventsTypeDiskUsageHigh": "Uso de disco alto",
  "services.eventsTypeDiskUsageRecovered": "Uso de disco normalizado",
  "services.eventsDiskUsage":
    "Disco {disk} em {mountPath}: {usage}% usado (limite {threshold}%)",
  "services.eventsTypeHardwareFailure": "Falha de hardware",
  "services.eventsTypeServiceSuspended": "Serviço suspenso",
  "services.eventsTypeServiceResumed": "Serviço retomado",
  "services.eventsTypeServiceHibernated": "O serviço entrou em repouso",
  "services.eventsTypeServiceWoken": "O serviço acordou",
  "services.eventsTypeServiceRecovered": "Serviço recuperado",
  "services.eventsTypePlanChanged": "Tipo de instância alterado",
  "services.eventsTypeInstanceCountChanged": "Número de instâncias alterado",
  "services.eventsTypeAutoscalingChanged":
    "Configuração de escalonamento automático alterada",
  "services.eventsTypeAutoscalingStarted": "Escalonamento automático iniciado",
  "services.eventsTypeAutoscalingEnded": "Escalonamento automático concluído",
  "services.eventsTypeBranchChanged": "Branch alterado",
  "services.eventsTypeCommitIgnored": "Commit ignorado",
  "services.eventsTypeJobStarted": "Job iniciado",
  "services.eventsTypeJobCanceled": "Job cancelado",
  "services.eventsTypeJobRunEnded": "Job concluído",
  "services.eventsTypeBuildStarted": "Build iniciado",
  "services.eventsTypeBuildEnded": "Build concluído",
  "services.eventsTypePreDeployStarted": "Pré-deploy iniciado",
  "services.eventsTypePreDeployEnded": "Pré-deploy concluído",
  "services.eventsTypeInitialDeployHookStarted":
    "Hook de deploy inicial iniciado",
  "services.eventsTypeInitialDeployHookEnded":
    "Hook de deploy inicial concluído",
  "services.eventsTypeBranchDeleted": "Branch excluído",
  "services.eventsTypeMaintenanceModeChanged":
    "Configuração do modo de manutenção alterada",
  "services.eventsTypeMaintenanceModeUriUpdated":
    "URI do modo de manutenção atualizada",
  "services.eventsInstanceReference": "Instância {id}",
  "services.eventsReplicaChange": "Instâncias {from} → {to}",
  "services.eventsAutoscalingChange": "Escalonamento automático {from} → {to}",
  "services.eventsAutoscalingOff": "Desativado",
  "services.eventsAutoscalingRange": "{min}–{max} instâncias",
  "services.eventsAutoscalingRangeCPU": "{min}–{max} instâncias, CPU {cpu}%",
  "services.eventsAutoscalingRangeMemory":
    "{min}–{max} instâncias, memória {memory}%",
  "services.eventsAutoscalingRangeCPUMemory":
    "{min}–{max} instâncias, CPU {cpu}%, memória {memory}%",
  "services.eventsPlanChange": "Plano de computação {from} → {to}",
  "services.eventsBranchChange": "Branch {from} → {to}",
  "services.eventsAutoDeployDisabledReason.setting_change":
    "Desativado nas configurações",
  "services.eventsAutoDeployDisabledReason.rollback":
    "Desativado por um rollback, para que pushes posteriores não o substituam",
  "services.eventsAutoDeployDisabledReason.manual_deploy":
    "Desativado pelo deploy de um commit específico, para que pushes posteriores não o substituam",
  "services.eventsBranchDeleted":
    "Branch {branch} excluído — deploy automático desativado",
  "services.eventsStatus.succeeded": "Bem-sucedido",
  "services.eventsStatus.failed": "Falhou",
  "services.eventsStatus.canceled": "Cancelado",
  "services.eventsReason.superseded":
    "Um deploy mais recente substituiu este deploy.",
  "services.eventsReason.image_pull_backoff":
    "O runtime não conseguiu baixar a imagem configurada.",
  "services.eventsReason.readiness_failed":
    "Uma instância em execução falhou no health check.",
  "services.eventsReason.root_directory":
    "Nenhum arquivo alterado correspondeu ao diretório raiz do serviço.",
  "services.eventsReason.build_filter":
    "Os arquivos alterados não passaram pelos filtros de build do serviço.",
  "services.eventsReason.skip_phrase":
    "A mensagem do commit pediu que este deploy fosse ignorado.",
  "services.eventsReason.non_zero_exit":
    "A execução terminou com o status {exitCode}.",
  "services.eventsReason.oom_killed":
    "A execução ficou sem memória e foi interrompida.",
  "services.eventsReason.instance.non_zero_exit":
    "O processo da instância terminou com o status {exitCode} e foi reiniciado.",
  "services.eventsReason.instance.oom_killed":
    "A instância ficou sem memória (limite de {memory}) e foi reiniciada.",
  "services.eventsReason.instance.readiness_failed_result":
    "Uma instância em execução falhou no health check: {result}.",
  "services.eventsReason.instance.oom_killed_no_limit":
    "A instância ficou sem memória e foi reiniciada.",
  "services.eventsReason.build.oom_killed":
    "O build ficou sem memória (limite de {memory}).",
  "services.eventsReason.build.oom_killed_no_limit":
    "O build ficou sem memória.",
  "services.eventsReason.instance.evicted":
    "A instância foi removida e substituída.",
  "services.eventsReason.instance.evicted_reason":
    "A instância foi removida e substituída. {result}",
  "services.eventsReason.early_exit":
    "O processo da instância terminou e foi reiniciado. Espera-se que um serviço continue em execução.",
  "services.eventsReason.disk_restore_failed":
    "A restauração do disco a partir de um snapshot falhou, por isso o serviço está parado.",
  "services.eventsReason.health_check_restart":
    "A instância falhou repetidamente no health check e foi reiniciada.",
  "services.eventsReason.instance.health_check_restart_result":
    "A instância falhou repetidamente no health check e foi reiniciada. Último resultado: {result}.",
  "services.eventsReason.instance.health_check_restart_137":
    "Código de saída 137 (SIGKILL): a instância não foi encerrada corretamente quando foi reiniciada por falhas repetidas no health check.",
  "services.eventsReason.instance.health_check_restart_exit":
    "Seu processo terminou com o status {exitCode} ao ser reiniciado.",
  "services.eventsReason.evicted":
    "A execução foi removida do nó antes de terminar.",
  "services.eventsReason.timed_out":
    "A execução atingiu o limite de 12 horas e foi interrompida.",
  "services.eventsReason.retries_exhausted": "Falhou em todas as tentativas.",
  "services.eventsReason.job.non_zero_exit":
    "O job terminou com o status {exitCode}.",
  "services.eventsReason.job.oom_killed":
    "O job ficou sem memória (limite de {memory}) e foi interrompido.",
  "services.eventsReason.job.oom_killed_no_limit":
    "O job ficou sem memória e foi interrompido.",
  "services.eventsReason.job.evicted":
    "O job foi removido do nó antes de terminar.",
  "services.eventsReason.job.evicted_reason":
    "O job foi removido do nó antes de terminar. {result}",
  "services.eventsReason.job.timed_out":
    "O job atingiu o limite de 30 dias e foi interrompido.",
  "services.eventsTypeCronRunStarted": "Execução do cron iniciada",
  "services.eventsTypeCronRunFinished": "Execução do cron concluída",
  "services.eventsTypeEnvVarsChanged": "Variáveis de ambiente alteradas",
  "services.eventsTypeEnvironmentChanged": "Configuração do ambiente alterada",
  "services.eventsTypeServiceMoved": "Serviço movido",
  "services.eventsProjectChange": "Projeto {from} → {to}",
  "services.eventsEnvironmentChange": "Ambiente {from} → {to}",
  "services.eventsPlacementNone": "nenhum",
  "services.eventsTypeEnvGroupLinked": "Grupo de ambiente vinculado",
  "services.eventsTypeEnvGroupUnlinked": "Grupo de ambiente desvinculado",
  "services.eventsEnvGroupLinkedNamed": "Grupo de ambiente {name} vinculado",
  "services.eventsEnvGroupUnlinkedNamed":
    "Grupo de ambiente {name} desvinculado",
  "services.eventsCustomDomainAddedNamed":
    "Domínio personalizado {name} adicionado",
  "services.eventsCustomDomainRemovedNamed":
    "Domínio personalizado {name} removido",
  "services.eventsCustomDomainVerifiedNamed":
    "Domínio personalizado {name} verificado",
  "services.eventsDisplayNameChange": "Nome {from} → {to}",
  "services.eventsTypeAutoDeployChanged": "Deploy automático atualizado",
  "services.eventsTypeIdleTimeoutChanged": "Timeout de inatividade atualizado",
  "services.eventsTypeDisplayNameChanged": "Nome de exibição alterado",
  "services.eventsTypeCustomDomainAdded": "Domínio personalizado adicionado",
  "services.eventsTypeCustomDomainRemoved": "Domínio personalizado removido",
  "services.eventsTypeCustomDomainVerified": "Domínio personalizado verificado",
  "services.eventsTypeDiskCreated": "Disco criado",
  "services.eventsTypeDiskUpdated": "Disco atualizado",
  "services.eventsTypeDiskDeleted": "Disco excluído",
  "services.eventsTypeDiskSnapshotRestored": "Snapshot do disco restaurado",
  "services.eventsTypeNotificationsChanged":
    "Notificações de falha atualizadas",
  "services.eventsTypeSubdomainPolicyChanged":
    "Subdomínio da plataforma atualizado",
  "services.eventsTypeStaticSiteChanged":
    "Configurações do site estático alteradas",
  "services.eventsFilterType.autoDeployEnabled": "Deploy automático ativado",
  "services.eventsFilterType.autoDeployDisabled":
    "Deploy automático desativado",
  "services.eventsFilterType.autoDeployChanged":
    "Deploy automático atualizado (legado)",
  "services.eventsFilterType.publishPathChanged":
    "Diretório de publicação alterado",
  "services.eventsFilterType.routesChanged":
    "Redirecionamentos e reescritas alterados",
  "services.eventsFilterType.headersChanged": "Headers alterados",
  "services.eventsFilterType.rootDirectoryChanged": "Diretório raiz alterado",
  "services.eventsFilterType.dockerfilePathChanged":
    "Caminho do Dockerfile alterado",
  "services.eventsFilterType.dockerContextChanged":
    "Contexto de build do Docker alterado",
  "services.eventsFilterType.buildFilterChanged": "Filtro de build alterado",
  "services.eventsFilterType.commandsChanged": "Comandos alterados",
  "services.eventsFilterType.sourceChanged": "Origem alterada",
  "services.eventsFilterType.preDeployCommandChanged":
    "Comando de pré-deploy alterado",
  "services.eventsFilterType.maxShutdownDelayChanged":
    "Atraso máximo de encerramento alterado",
  "services.eventsFilterType.deployHookRegenerated": "Deploy hook regenerado",
  "services.eventsTypeBuildSettingsChanged":
    "Configurações de build e deploy alteradas",
  "services.eventsTypePortChanged": "Porta alterada",
  "services.eventsTypeServiceChanged": "Configurações do serviço alteradas",
  "services.eventsManualDeploy": "Deploy manual",
  "services.deployMenuLatestCommit": "Fazer deploy do último commit",
  "services.deployMenuClearCache": "Limpar cache de build e fazer deploy",
  "services.deployMenuRestart": "Reiniciar serviço",
  "services.deployMenuSpecificCommit": "Fazer deploy de um commit específico",
  "services.deployCommitTitle": "Fazer deploy de um commit específico",
  "services.deployCommitBody":
    "Faça deploy do seu serviço em um commit específico de qualquer branch.",
  "services.deployCommitLabel": "SHA do commit",
  "services.deployCommitInvalid":
    "Informe um SHA de commit: de 7 a 40 caracteres hexadecimais.",
  "services.deployCommitConfirm": "Fazer deploy do commit",
  "services.deployCommitAutoDeployWarning":
    "O {autoDeploy} será desativado neste serviço para evitar deploys acidentais.",
  "services.deployCommitAutoDeploy": "Deploy automático",
  "services.deployCommitSearchPlaceholder": "Informe o SHA do commit...",
  "services.deployCommitListLabel": "Selecione um commit",
  "services.deployCommitColumnCommit": "Commit",
  "services.deployCommitColumnMessage": "Mensagem",
  "services.deployCommitLoadError":
    "Não foi possível carregar os commits mais recentes.",
  "services.deployCommitEmpty": "Ainda não há commits em {branch}.",
  "services.deployCommitLookupError": "Não foi possível consultar {ref}.",
  "services.deployCommitNoMatch": "Nenhum commit corresponde a {ref}.",
  "services.deployCommitNotACommit":
    "Esse link não é de um commit. Cole a URL de um commit.",
  "services.deployCommitNoRecentMatch":
    "Nenhum commit recente em {branch} corresponde a “{text}”. Pesquise um SHA para encontrar um commit mais antigo.",
  "services.deployCommitLookingUp": "Consultando {ref}",
  "services.deployCommitMatches_one": "{count} commit correspondente",
  "services.deployCommitMatches_many": "{count} commits correspondentes",
  "services.deployCommitMatches_other": "{count} commits correspondentes",
  "services.deployCommitRetry": "Tentar novamente",
  "services.deployCommitResetSearch": "Limpar pesquisa",
  "services.restartServiceSuccess":
    "Reinicialização iniciada na versão em execução.",
  "services.restartServiceError": "Não foi possível reiniciar o serviço.",
  "services.eventsCancelDeploy": "Cancelar",
  "services.eventsCancelConfirmTitle": "Cancelar este deploy?",
  "services.eventsCancelConfirmBody":
    "O deploy em andamento será interrompido. Se um deploy anterior foi bem-sucedido, ele continua no ar; caso contrário, nada estará sendo servido. As alterações que você salvou continuam salvas e serão aplicadas no próximo deploy.",
  "services.eventsCancelConfirmBodyFirstDeploy":
    "O deploy em andamento será interrompido. Este é o primeiro deploy do serviço, então nenhuma versão está no ar ainda — cancelar deixa o serviço sem nada sendo servido.",
  "services.eventsRollback": "Rollback",
  "services.eventsRollbackAria": "Rollback para {target}",
  "services.eventsCancelDeployAria": "Cancelar deploy {target}",
  "services.eventsDebug": "Depurar",
  "services.eventsDebugAria": "Depurar instância {instance}",
  "services.eventsDebugSsh": "SSH",
  "services.eventsConfirmProceed": "Continuar",
  "services.eventsConfirmCancel": "Voltar",
  "services.triggerDeploySuccess": "Deploy acionado.",
  "services.triggerDeployError": "Não foi possível acionar o deploy.",
  "services.repoEmptyNoticeService":
    "Seu serviço não foi implantado porque o repositório está vazio. Faça um commit antes de tentar novamente.",
  "services.repoEmptyNoticeCron":
    "Seu cron job não foi executado porque o repositório está vazio. Faça um commit antes de tentar novamente.",
  "services.deployRepoEmptyError":
    "Não foi possível implantar seu serviço porque o repositório Git está vazio. Faça um commit antes de tentar novamente.",
  "services.cancelDeploySuccess": "Deploy cancelado.",
  "services.cancelDeployError": "Não foi possível cancelar o deploy.",
  "services.rollbackSuccess": "Rollback acionado.",
  "services.rollbackError": "Não foi possível fazer o rollback.",
  "services.eventsStatusLive": "No ar",
  "services.eventsStatusInProgress": "Em andamento",
  "services.eventsStatusFailed": "Falhou",
  "services.eventsStatusCanceled": "Cancelado",
  "services.eventsPreDeployRunning": "Comando de pré-deploy em execução",
  "services.eventsPreDeploySucceeded": "Comando de pré-deploy bem-sucedido",
  "services.eventsPreDeployCanceled": "Comando de pré-deploy cancelado",
  "services.eventsPreDeployFailed": "Comando de pré-deploy falhou",
  "services.eventsRolledBackFrom": "Rollback de {target}",
  "services.capLimitTitle": "Limite de serviços atingido",
  "services.capLimitUpgrade": "Fazer upgrade do plano",
  "services.freeInstanceHoursExhausted":
    "Você atingiu seu limite de uso de instâncias gratuitas deste mês. Selecione um plano de computação pago para continuar.",
  "services.networkingTitle": "Rede",
  "services.networkingDescription":
    "Restrinja o tráfego HTTP de entrada a estes CIDRs de origem.",
  "services.networkingScalePlanOnly":
    "As regras de IP de entrada para Web Services e Static Sites exigem o plano Scale ou superior. As regras já definidas continuam em vigor e podem ser substituídas pela regra de permitir tudo.",
  "services.networkingClearAll": "Permitir todo o tráfego",
  "services.networkingHint":
    "Informe um bloco CIDR (ex.: 203.0.113.0/24) e pressione Adicionar. Sem regras, todo o tráfego de entrada é bloqueado; a regra 0.0.0.0/0 permite todos os IPs de origem.",
  "services.networkingOpen": "Aberto a todos os IPs de origem",
  "services.networkingBlocked":
    "Sem regras: todo o tráfego de entrada para este serviço está bloqueado. Adicione 0.0.0.0/0 para permitir todos os IPs de origem.",
  "services.networkingAdd": "Adicionar entrada à lista de permissões",
  "services.networkingEntryDescription": "Descrição (opcional)",
  "services.networkingCIDR": "Novo bloco CIDR",
  "services.networkingCIDRRule": "Bloco CIDR da regra {number}",
  "services.networkingDescriptionLabel": "Descrição da nova regra",
  "services.networkingDescriptionRule": "Descrição da regra {number}",
  "services.networkingInvalid": "Informe um bloco CIDR IPv4 ou IPv6 válido.",
  "services.networkingSave": "Salvar lista de permissões",
  "services.networkingRemove": "Remover {cidr}",
  "services.networkingMoveUp": "Mover {cidr} para cima",
  "services.networkingMoveDown": "Mover {cidr} para baixo",
  "services.networkingSaved": "Lista de permissões de IP atualizada",
  "services.networkingError":
    "Falha ao atualizar a lista de permissões de IP. Tente novamente.",
  "services.outboundIpsTitle": "Endereços IP de saída",
  "services.outboundIpsLead":
    "As solicitações de rede do seu serviço para a internet pública sairão de um dos seguintes {link}.",
  "services.outboundIpsLeadLink": "endereços IP ou intervalos",
  "services.outboundIpsDescription":
    "Endereços de saída compartilhados deste serviço. São os IPs públicos atuais dos nós do pool do tenant e podem mudar conforme o autoscaler adiciona ou remove nós.",
  "services.outboundIpsCopy": "Copiar endereços IP de saída",
  "services.outboundIpsCopied": "Copiado",
  "services.outboundIpsCopyError": "Não foi possível copiar",
  "services.environmentPageDescription":
    "Tudo o que este serviço lê em tempo de execução. Os valores ficam ocultos até você revelar um.",
  "services.environmentPageDescriptionStatic":
    "Tudo o que os builds deste site leem. Os valores ficam ocultos até você revelar um.",
  "services.environmentEdit": "Editar",
  "services.environmentMaskedValue": "Valor secreto mascarado",
  "services.environmentUnchangedMasked": "Sem alteração (mascarado)",
  "services.environmentDuplicateKey":
    'A chave duplicada "{key}" não é permitida.',
  "services.environmentNameRequired": "Obrigatório",
  "services.environmentValueRequired":
    "Informe um valor para esta nova variável.",
  "services.environmentValueNul": "O valor não pode conter bytes nulos",
  "services.environmentValueWhitespace":
    "O valor não pode conter apenas espaços em branco",
  "services.environmentValueTooLarge":
    "Uma entrada KEY=value pode ter no máximo 131.071 bytes: um processo não consegue iniciar com mais que isso. Use um arquivo secreto para conteúdos grandes.",
  "services.environmentPortInvalid":
    "PORT deve ser um número inteiro de 1 a 65535 e não pode ser 18012, 18013 ou 19099, que a plataforma reserva.",
  "services.environmentLimit":
    "As variáveis de ambiente são limitadas a 500 e 512 KiB no total por serviço ou grupo.",
  "services.environmentStagedDelete": "Será removida",
  "services.environmentUndo": "Desfazer",
  "services.environmentUnsavedTitle": "Alterações não salvas",
  "services.environmentRestoredTitle": "Alterações não salvas restauradas",
  "services.environmentRestoredBody":
    "Suas edições de ambiente não salvas foram restauradas. Revise-as e depois salve ou descarte.",
  "services.environmentRestoredDiscard": "Descartar alterações restauradas",
  "services.environmentUnsavedVariables_one": "{count} variável alterada",
  "services.environmentUnsavedVariables_many": "{count} de variáveis alteradas",
  "services.environmentUnsavedVariables_other": "{count} variáveis alteradas",
  "services.environmentUnsavedFiles_one": "{count} arquivo alterado",
  "services.environmentUnsavedFiles_many": "{count} de arquivos alterados",
  "services.environmentUnsavedFiles_other": "{count} arquivos alterados",
  "services.environmentSaveOptions": "Opções para salvar o ambiente",
  "services.environmentSaveOnly": "Somente salvar",
  "services.environmentSaveDeploy": "Salvar e fazer deploy",
  "services.environmentSaveRebuild": "Salvar, refazer o build e fazer deploy",
  "services.environmentSave": "Salvar",
  "services.environmentSaveBuild": "Salvar e refazer o build",
  "services.environmentSaveRebuildApply":
    "Salvar, refazer o build e aplicar na próxima execução",
  "services.environmentSaveApply": "Salvar e aplicar na próxima execução",
  "services.envVarsUpdatedService":
    "As variáveis de ambiente deste serviço foram atualizadas.",
  "services.envVarsUpdatedWebService":
    "As variáveis de ambiente deste Web Service foram atualizadas.",
  "services.envVarsUpdatedPrivateService":
    "As variáveis de ambiente deste Private Service foram atualizadas.",
  "services.envVarsUpdatedBackgroundWorker":
    "As variáveis de ambiente deste Background Worker foram atualizadas.",
  "services.envVarsUpdatedCronJob":
    "As variáveis de ambiente deste Cron Job foram atualizadas.",
  "services.envVarsUpdatedStaticSite":
    "As variáveis de ambiente deste Static Site foram atualizadas.",
  "services.envVarsUpdatedBuildSource":
    "As variáveis de ambiente desta fonte de build foram atualizadas.",
  "services.envVarsUpdatedEnvGroup":
    "As variáveis de ambiente deste grupo de ambiente foram atualizadas.",
  "services.secretFilesUpdatedService":
    "Os arquivos secretos deste serviço foram atualizados.",
  "services.secretFilesUpdatedWebService":
    "Os arquivos secretos deste Web Service foram atualizados.",
  "services.secretFilesUpdatedPrivateService":
    "Os arquivos secretos deste Private Service foram atualizados.",
  "services.secretFilesUpdatedBackgroundWorker":
    "Os arquivos secretos deste Background Worker foram atualizados.",
  "services.secretFilesUpdatedCronJob":
    "Os arquivos secretos deste Cron Job foram atualizados.",
  "services.secretFilesUpdatedStaticSite":
    "Os arquivos secretos deste Static Site foram atualizados.",
  "services.secretFilesUpdatedBuildSource":
    "Os arquivos secretos desta fonte de build foram atualizados.",
  "services.secretFilesUpdatedEnvGroup":
    "Os arquivos secretos deste grupo de ambiente foram atualizados.",
  "services.environmentSavedRefreshFailed":
    "Ambiente salvo, mas esta página não conseguiu atualizar. Recarregue para conferir os valores mais recentes e o status do deploy.",
  "services.envVarsSaveError":
    "Não foi possível salvar as variáveis de ambiente. Seu rascunho continua aqui.",
  "services.secretFilesSaveError":
    "Não foi possível salvar os arquivos secretos. Seu rascunho continua aqui.",
  "services.environmentDraftStale":
    "Este grupo de ambiente pode ter mudado desde que seu rascunho começou, então o rascunho não foi salvo. Copie o que precisar, descarte o rascunho e edite novamente para partir da versão mais recente.",
  "services.environmentDiscardTitle": "Descartar alterações de ambiente?",
  "services.environmentDiscardBody":
    "Estas alterações não foram salvas e serão perdidas se você sair.",
  "services.environmentKeepEditing": "Continuar editando",
  "services.environmentDiscard": "Descartar e sair",
  "services.envReveal": "Revelar",
  "services.envRevealOne": "Revelar {name}",
  "services.envHideOne": "Ocultar {name}",
  "services.envHide": "Ocultar",
  "services.envCopy": "Copiar variáveis de ambiente",
  "services.envDownload": "Baixar .env",
  "services.envCreateEnvGroup": "Criar grupo de ambiente",
  "services.envCopySuccess": "Ambiente copiado",
  "services.envCopyOne": "Copiar {name}",
  "services.envCopyOneSuccess": "{name} copiado",
  "services.envCopyOneError":
    "Não foi possível copiar para a área de transferência",
  "services.envGenerateOne": "Gerar {name}",
  "services.envAddVariable": "Adicionar variável",
  "services.envAddGenerated": "Segredo gerado",
  "services.envImport": "Importar de .env",
  "services.envAddDatastoreUrl": "URL do datastore",
  "services.envDatastoreBack": "Voltar",
  "services.envDatastoreSelect": "Selecione um datastore",
  "services.envDatastoreSearchLabel": "Busca de datastores",
  "services.envDatastoreSearchPlaceholder": "Buscar",
  "services.envDatastoreSearching": "Buscando datastores...",
  "services.envDatastoreSameDataCenter": "Mesmo centro de dados (URL interna)",
  "services.envDatastoreOtherDataCenter": "Outro centro de dados (URL externa)",
  "services.envDatastoreNoResults": "Nenhum resultado para “{query}”",
  "services.envDatastoreMightBe": "Seu datastore pode estar:",
  "services.envDatastoreSuspended": "Suspenso",
  "services.envDatastoreRestricted":
    "Em um ambiente {isolated} e/ou {protected}",
  "services.envDatastoreIsolated": "isolado",
  "services.envDatastoreProtected": "protegido",
  "services.envDatastoreUngrouped": "Serviços não agrupados",
  "services.envDatastoreUrlError":
    "Não foi possível ler a URL deste datastore, então a variável foi adicionada sem valor.",
  "services.envExternalUrlWarning":
    "Esta variável faz referência a uma URL externa. URLs externas só devem ser usadas a partir de {link}.",
  "services.envExternalUrlOutside": "serviços fora do bex",
  "services.envUseInternalUrl": "Usar URL interna",
  "services.envReviewFixTitle": "Revisar correção",
  "services.envReviewFixUpdate": "Atualizar",
  "services.oidcRecommendationTitle":
    "Use OIDC para uma autenticação mais segura",
  "services.oidcRecommendationBodyApiKeys":
    "Você está usando chaves de API de longa duração de {providers}. Para mais segurança, recomendamos mudar para o OIDC gerenciado pelo bex e usar credenciais de curta duração que são trocadas automaticamente.",
  "services.oidcRecommendationBodyKeys":
    "Você está usando chaves de longa duração de {providers}. Para mais segurança, recomendamos mudar para o OIDC gerenciado pelo bex e usar credenciais de curta duração que são trocadas automaticamente.",
  "services.oidcRecommendationSetUp": "Configurar OIDC",
  "services.oidcRecommendationSetUpProvider": "Configurar {provider}",
  "services.oidcRecommendationDismiss": "Dispensar",
  "services.envImportTitle": "Adicionar de .env",
  "services.envImportDescription":
    "Cole o conteúdo do seu .env para adicionar várias variáveis de ambiente de uma vez. Leia a {docs} para ver a sintaxe correta.",
  "services.envImportDocsLink": "documentação",
  "services.envImportTextLabel": "Conteúdo do dotenv",
  "services.envImportPlaceholder":
    "KEY_1=VALUE_1\nKEY_2=VALUE_2\nKEY_3=VALUE_3",
  "services.envImportChooseFile": "Escolher um arquivo",
  "services.envImportAdd": "Adicionar variáveis",
  "services.envImportReading": "Lendo arquivo…",
  "services.envImportFileError":
    "Escolha um arquivo de texto legível de no máximo 1 MiB.",
  "services.envImportInvalid": "Arquivo .env inválido",
  "services.secretFileUpload": "Enviar arquivos",
  "services.secretFileUnreadContent":
    "Este arquivo é maior que 10 MiB, então seu conteúdo não foi lido. Remova-o ou substitua seu conteúdo aqui.",
  "services.secretFileContentRequired":
    "Adicione o conteúdo deste novo arquivo.",
  "services.secretFileLimit":
    "Os arquivos secretos são limitados a 500 por serviço ou grupo, e o tamanho combinado deles a 1 MiB.",
  "services.secretFileViewContent": "Ver conteúdo",
  "services.secretFileViewContentOne": "Ver conteúdo de {name}",
  "services.secretFileViewSecretFile": "Ver arquivo secreto",
  "services.secretFileViewSecretFileOne": "Ver arquivo secreto {name}",
  "services.secretFileEditContent": "Editar conteúdo",
  "services.secretFileEditContentOne": "Editar conteúdo de {name}",
  "services.secretFileContentDialogTitle": "Conteúdo de {name}",
  "services.secretFileContentDialogDescription":
    "Este arquivo é montado como somente leitura em /etc/secrets após o próximo deploy.",
  "services.secretFileContentDialogDescriptionDocker":
    "Este arquivo é montado como somente leitura em /etc/secrets após o próximo deploy. Um build Docker também o encontra na raiz do contexto de build: liste-o em .dockerignore para mantê-lo fora da sua imagem.",
  "services.secretFileLoadingContent": "Carregando conteúdo…",
  "services.secretFileContentDone": "Concluir",
  "services.secretFileUntitled": "arquivo sem nome",
  "services.secretFileDelete": "Excluir arquivo secreto",
  "services.secretFileDeleteOne": "Excluir arquivo secreto {name}",
  "services.envGroupsLinkedTitle": "Grupos de ambiente vinculados",
  "services.envGroupsLinkedCount": "Vinculados ({count})",
  "services.envGroupsAvailableCount": "Disponíveis para vincular ({count})",
  "services.envGroupsNoneLinked":
    "Nenhum grupo de ambiente está vinculado a este serviço.",
  "services.envGroupsAvailableTitle": "Disponíveis para vincular",
  "services.envGroupsScopeLoading":
    "Verificando quais grupos compartilham o ambiente deste serviço…",
  "services.envGroupsOrderReading": "Confirmando qual grupo prevalece…",
  "services.envGroupsOrderFailed":
    "Vinculado, mas não foi possível confirmar qual grupo prevalece. Recarregue a ordem para vê-la.",
  "services.envGroupsScopeError":
    "Não foi possível verificar quais grupos este serviço pode vincular.",
  "services.envGroupsScopeEnvironmentMissing":
    "O ambiente deste serviço não está na lista de ambientes carregada, então nenhum grupo é oferecido para vincular. Tente novamente para atualizá-la.",
  "services.envGroupsNoneInScope":
    "Nenhum grupo desvinculado compartilha o ambiente deste serviço. Crie um aqui ou mova um grupo para este ambiente.",
  "services.envGroupsNoneAvailable":
    "Todos os grupos de ambiente do workspace já estão vinculados.",
  "services.envGroupsNoneAvailableCreate":
    "Ainda não há grupos de ambiente no workspace. Crie um a partir das variáveis e dos arquivos secretos deste serviço.",
  "services.envEditingTitle": "Editando variáveis de ambiente",
  "services.secretFilesEditingTitle": "Editando arquivos secretos",
  "services.environmentNoChanges": "Ainda não há alterações.",
  "services.envAddOptions": "Mais formas de adicionar uma variável",
  "services.secretFilesReloadWithVariables":
    "Eles são recarregados com as variáveis quando você tenta de novo acima.",
  "services.createSubmitWeb": "Fazer deploy do Web Service",
  "services.createSubmitPrivate": "Fazer deploy do Private Service",
  "services.createSubmitWorker": "Fazer deploy do Background Worker",
  "services.createSubmitCron": "Fazer deploy do Cron Job",
  "services.createSubmitStatic": "Fazer deploy do Static Site",
  "services.createSourceEdit": "Editar",
  "services.createSourceEditLabel": "Alterar a origem",
  "services.createBlockedSource": "Escolha uma origem para continuar.",
  "services.createFieldNameDescription": "Um nome único para este serviço.",
  "services.createFieldRuntimeDescription":
    "Escolha o ambiente de runtime deste serviço.",
  "services.createFieldBranchDescription":
    "O branch do Git a ser compilado e implantado.",
  "services.createFieldBuildCommandDescription":
    "Este comando compila seu app antes de cada deploy.",
  "services.createFieldStartCommandDescription":
    "Este comando inicia seu app a cada deploy.",
  "services.createFieldDockerCommandDescription":
    "Opcional: substitua as instruções CMD e ENTRYPOINT do seu Dockerfile por outro comando para iniciar o serviço.",
  "services.createFieldPlanDescription":
    "A instância em que seu serviço roda. Você pode alterá-la a qualquer momento.",
  "services.createEnvVarsDescription":
    "Defina configurações e segredos específicos do ambiente (como chaves de API) e leia esses valores no seu código.",
  "services.createBlockedPublishPath":
    "Insira um diretório de publicação para continuar.",
  "services.createBlockedSchedule":
    "Insira um agendamento válido para continuar.",
  "services.createBlockedCommands":
    "Insira os comandos de build e de início para continuar.",
  "services.createBlockedDisk":
    "Insira um caminho de montagem e um tamanho de disco válidos para continuar.",
  "services.createBuildSourceAutoDeployHint":
    "Faz deploy deste serviço automaticamente sempre que uma nova compilação da origem de build vinculada for concluída com sucesso.",
  "services.buildSourceKindGit": "Repositório Git",
  "services.buildSourceKindImage": "Imagem de contêiner",
  "services.sourceBuildSourceIdLabel": "ID da origem de build",
  "services.sourceBuildSourceIdCopied": "ID da origem de build copiado",
  "services.sourceBuildSourceIdCopyFailed":
    "Não foi possível copiar o ID da origem de build",
  "services.deployMenuLatestReference": "Implantar a referência mais recente",
  "services.deployMenuManageBuilds": "Gerenciar builds",
  "services.deployMenuMinutesUsedUp":
    "Seu workspace usou todos os minutos de pipeline.",
  "services.deployCancelTitle": "Cancelar a implantação em andamento?",
  "services.deployCancelBody":
    "Outra {deploy} está em andamento. Iniciar uma nova implantação cancelará a implantação em andamento.",
  "services.deployCancelDeployLink": "implantação",
  "services.deployCancelPolicy":
    "Para, em vez disso, esperar a implantação em andamento terminar, você pode alterar a {policy} do seu workspace.",
  "services.deployCancelPolicyLink": "política de implantações sobrepostas",
  "services.deployCancelNeverMind": "Cancelar",
  "services.deployCancelConfirm": "Confirmar",
  "services.deployQueuedToast":
    "A implantação começará depois que a implantação atual terminar.",
  "services.deployQueuedView": "Ver as implantações do serviço.",
  "services.deployMenuLatestBuild": "Fazer deploy do último build",
  "services.deployMenuSpecificBuild": "Fazer deploy de um build específico…",
  "services.deployBuildTitle": "Fazer deploy de um build específico",
  "services.deployBuildBody":
    "Escolha um build bem-sucedido da origem de build vinculada para fazer deploy neste serviço.",
  "services.deployBuildConfirm": "Fazer deploy do build",
  "services.deployBuildListLabel": "Builds da origem de build vinculada",
  "services.deployBuildEmpty":
    "Esta origem de build ainda não tem builds. Dispare primeiro um build na origem de build.",
  "services.deployBuildLoadError":
    "Não foi possível carregar os builds desta origem de build.",
  "services.deployBuildNoSucceeded":
    "Ainda não há builds bem-sucedidos prontos para deploy.",
  "services.buildStatusCreated": "Na fila",
  "services.buildStatusInProgress": "Compilando",
  "services.buildStatusSucceeded": "Concluído",
  "services.buildStatusFailed": "Falhou",
  "services.buildStatusCanceled": "Cancelado",
  "services.navJobs": "Jobs avulsos",
  "services.jobsEmptyTitle": "Jobs avulsos",
  "services.jobsEmptyDescription":
    "Execute ações independentes usando a imagem de build mais recente deste serviço.",
  "services.jobsLearnMore": "Saiba mais.",
  "services.jobsEmptyLine": "Não há jobs avulsos para este serviço ({type}).",
  "services.jobsLoadFailed":
    "Algo deu errado ao carregar os jobs avulsos deste serviço ({type}).",
  "services.jobsThisService": "serviço",
  "services.jobsMore": "Quer ver mais jobs avulsos? Busque-os pela {link}.",
  "services.jobsMoreLink": "API",
  "services.jobStatusPending": "Pendente",
  "services.jobStatusRunning": "Em execução",
  "services.jobStatusSucceeded": "Concluído",
  "services.jobStatusFailed": "Com falha",
  "services.jobStatusCanceled": "Cancelado",
  "services.jobStatusUnknown": "Desconhecido",
  "services.jobFieldId": "ID do job",
  "services.jobFieldPlan": "ID do plano",
  "services.jobFieldCommand": "Comando de início",
  "services.jobFieldCreated": "Criado",
  "services.jobFieldStarted": "Iniciado",
  "services.jobFieldFinished": "Finalizado",
  "services.jobErrorTitle": "Erro",
  "services.jobLogsExpired_one":
    "Os logs de jobs só são mantidos por {count} dia.",
  "services.jobLogsExpired_many":
    "Os logs de jobs só são mantidos por {count} dias.",
  "services.jobLogsExpired_other":
    "Os logs de jobs só são mantidos por {count} dias.",
  "services.jobLogsExpiredStreams":
    "Use {link} para enviar os logs em tempo real ao seu provedor de logs.",
  "services.jobLogsExpiredStreamsLink": "Fluxos de logs",
  "services.jobCopyFailed":
    "Não foi possível copiar para a área de transferência.",
  "services.upgradeJobsTitle": "Ativar jobs avulsos",
  "services.upgradeJobsUnsupported":
    "Jobs avulsos não são compatíveis com planos de computação gratuitos.",
  "services.upgradeIncludesJobs": "Jobs avulsos",
};

export default ptServices;

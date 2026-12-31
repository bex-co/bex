const ptBlueprints: Record<string, string> = {
  "blueprints.resourceType": "Blueprint",
  "blueprints.pageTitle": "Blueprints",
  "blueprints.cardTitle": "Blueprints",
  "blueprints.colName": "Nome",
  "blueprints.colRepo": "Repositório",
  "blueprints.colBranch": "Branch",
  "blueprints.colStatus": "Status",
  "blueprints.colUpdated": "Última atualização",
  "blueprints.createButton": "Nova instância de Blueprint",
  "blueprints.createTitle": "Nova instância de Blueprint",
  "blueprints.createDescription":
    "Conecte um repositório que contenha um Blueprint render.yaml para criar e sincronizar uma stack completa de serviços.",
  "blueprints.createSourceTitle": "Conectar um repositório",
  "blueprints.createBranchLabel": "Branch",
  "blueprints.createBranchPlaceholder": "main",
  "blueprints.createBranchHint":
    "A branch do repositório com o arquivo render.yaml.",
  "blueprints.createPathLabel": "Caminho do Blueprint",
  "blueprints.createNamePlaceholder": "my-stack",
  "blueprints.createPathPlaceholder": "render.yaml",
  "blueprints.createPathHint":
    "O caminho do arquivo de Blueprint no seu repositório — qualquer arquivo .yaml/.yml funciona (ex.: infra/bex/stack.yaml). O padrão é render.yaml na raiz do repositório.",
  "blueprints.createNameLabel": "Nome do Blueprint",
  "blueprints.createNameTaken":
    "Já existe um Blueprint chamado {name} neste workspace. Escolha outro nome.",
  "blueprints.createAction": "Fazer deploy do Blueprint",
  "blueprints.createCancel": "Cancelar",
  "blueprints.createSuccess": "Blueprint criado",
  "blueprints.createError": "Falha ao criar o Blueprint",
  "blueprints.previewTitle": "Revisar a configuração do Blueprint",
  "blueprints.previewSelectSource":
    "Selecione um repositório e uma branch para revisar o arquivo de Blueprint antes do deploy.",
  "blueprints.previewLoading": "Buscando {path} no seu repositório…",
  "blueprints.previewNotFoundTitle": "Arquivo de Blueprint não encontrado",
  "blueprints.previewNotFoundBody":
    "Arquivo de Blueprint {path} não encontrado na branch {branch}.",
  "blueprints.previewFileNotFoundTitle": "Arquivo de Blueprint não encontrado",
  "blueprints.previewFileNotFoundBody":
    "{path} não existe na branch {branch}. Verifique o caminho ou faça commit do arquivo nessa branch.",
  "blueprints.previewFileTooLargeTitle": "Arquivo Blueprint grande demais",
  "blueprints.previewFileTooLargeBody":
    "{path} excede o limite de 1 MiB para Blueprints. Reduza-o para abaixo do limite e tente novamente.",
  "blueprints.previewBranchNotFoundTitle": "Branch não encontrada",
  "blueprints.previewBranchNotFoundBody":
    "A branch {branch} não existe neste repositório.",
  "blueprints.previewRepoNotFoundTitle": "Repositório não encontrado",
  "blueprints.previewRepoNotFoundBody":
    "Este repositório não existe, ou o app do GitHub do bex não consegue acessá-lo. Verifique o repositório e o acesso do app aos repositórios.",
  "blueprints.previewAccessDeniedTitle": "Acesso negado",
  "blueprints.previewAccessDeniedBody":
    "O app do GitHub do bex não está autorizado a ler este repositório. Verifique novamente a instalação e os repositórios aos quais ela tem acesso.",
  "blueprints.previewPublicRepoNotFoundBody":
    "Este repositório não existe em {host}, ou não é público. O bex lê um Blueprint lá a partir de um repositório público.",
  "blueprints.previewPublicAccessDeniedBody":
    "{host} não permitiu que o bex lesse este repositório. O bex lê um Blueprint lá a partir de um repositório público.",
  "blueprints.previewHostUnsupportedTitle": "Host Git não suportado",
  "blueprints.previewHostUnsupportedBody":
    "Como o Render, o bex lê um Blueprint de um repositório público no github.com, gitlab.com ou bitbucket.org. {host} não é um deles.",
  "blueprints.previewRateLimitedTitle":
    "{host} está limitando as requisições do bex",
  "blueprints.previewRateLimitedBody":
    "Há requisições demais para {host} no momento. Tente novamente em alguns minutos.",
  "blueprints.previewAmbiguousTitle": "Dois arquivos de Blueprint",
  "blueprints.previewAmbiguousBody":
    "Este repositório tem render.yaml e bex.yml na branch {branch}. Remova um deles ou informe o arquivo explicitamente acima.",
  "blueprints.previewUnavailableTitle": "Não foi possível acessar {host}",
  "blueprints.previewUnavailableBody":
    "O bex não conseguiu ler o arquivo de Blueprint em {host}. Tente novamente em alguns minutos.",
  "blueprints.previewInvalidPathExtension":
    "O caminho do Blueprint deve ser um arquivo .yaml ou .yml.",
  "blueprints.previewInvalidPathShape":
    "O caminho do Blueprint deve ser um caminho limpo, relativo ao repositório (sem barra inicial e sem ..).",
  "blueprints.previewRetry": "Tentar novamente",
  "blueprints.takeoverResourceTitle": "Assumir “{name}”?",
  "blueprints.takeoverResourceBody":
    "{kind} “{name}” é gerenciado pelo Blueprint {owner}. Continuar o transfere para este Blueprint. Digite o comando abaixo para continuar.",
  "blueprints.takeoverResourceBodyOtherOwner":
    "{kind} “{name}” é gerenciado por outro Blueprint. Continuar o transfere para este Blueprint. Digite o comando abaixo para continuar.",
  "blueprints.previewConflictBody":
    "Outro Blueprint já gerencia alguns destes recursos. O deploy os transfere para este Blueprint; você confirmará exatamente o que será assumido na próxima etapa.",
  "blueprints.previewConflict": "Já gerenciado — o deploy irá assumi-lo",
  "blueprints.previewMatchTitle": "Corresponde a recursos existentes",
  "blueprints.previewMatchBody":
    "Este Blueprint corresponde a recursos que já existem no seu workspace. Os novos recursos serão criados com o sufixo “-{suffix}” adicionado a cada nome. Os recursos existentes não são alterados.",
  "blueprints.previewMatchListLabel": "Já no seu workspace:",
  "blueprints.previewInvalid": "O arquivo de Blueprint tem erros",
  "blueprints.fileWarnings": "O arquivo de Blueprint tem avisos",
  "blueprints.previewValid_one":
    "Arquivo de Blueprint analisado com sucesso — {count} recurso será alterado.",
  "blueprints.previewValid_many":
    "Arquivo de Blueprint analisado com sucesso — {count} de recursos serão alterados.",
  "blueprints.previewValid_other":
    "Arquivo de Blueprint analisado com sucesso — {count} recursos serão alterados.",
  "blueprints.previewValidEnvironments_one":
    "Arquivo de Blueprint analisado com sucesso — {count} ambiente será alterado.",
  "blueprints.previewValidEnvironments_many":
    "Arquivo de Blueprint analisado com sucesso — {count} de ambientes serão alterados.",
  "blueprints.previewValidEnvironments_other":
    "Arquivo de Blueprint analisado com sucesso — {count} ambientes serão alterados.",
  "blueprints.previewValidWithEnvironments_one":
    "Arquivo de Blueprint analisado com sucesso — {count} recurso e {environments} serão alterados.",
  "blueprints.previewValidWithEnvironments_many":
    "Arquivo de Blueprint analisado com sucesso — {count} de recursos e {environments} serão alterados.",
  "blueprints.previewValidWithEnvironments_other":
    "Arquivo de Blueprint analisado com sucesso — {count} recursos e {environments} serão alterados.",
  "blueprints.previewEnvironmentCount_one": "{count} ambiente",
  "blueprints.previewEnvironmentCount_many": "{count} de ambientes",
  "blueprints.previewEnvironmentCount_other": "{count} ambientes",
  "blueprints.errorAtLineColumn": "linha {line}, coluna {column}",
  "blueprints.errorAtLine": "linha {line}",
  "blueprints.previewNoChanges":
    "Arquivo de Blueprint analisado com sucesso — sem alterações. Todos os recursos já correspondem a este arquivo.",
  "blueprints.previewOpCreate": "Criar",
  "blueprints.previewOpUpdate": "Atualizar",
  "blueprints.previewOpAssociate": "Associar",
  "blueprints.previewOpNoop": "Sem alteração",
  "blueprints.previewOpError": "Não é possível aplicar",
  "blueprints.previewChangedFields": "Alterações: {fields}",
  "blueprints.previewRenameDisk":
    "Renomear o disco de {resource} de {from} para {to}",
  "blueprints.previewKindService": "Serviço",
  "blueprints.previewKindPostgres": "Postgres",
  "blueprints.previewKindKeyValue": "Key Value",
  "blueprints.previewKindEnvGroup": "Grupo de ambiente",
  "blueprints.previewKindBuildSource": "Origem do build",
  "blueprints.previewKindEnvironment": "Ambiente",
  "blueprints.previewServices": "Serviços",
  "blueprints.previewDatabases": "Bancos de dados",
  "blueprints.previewKeyValue": "Key Value",
  "blueprints.previewEnvGroups": "Grupos de ambiente",
  "blueprints.previewManualSyncNote":
    "O bex não recebe os pushes deste repositório, então as alterações futuras no seu arquivo de Blueprint não serão sincronizadas automaticamente. Sincronize o Blueprint após cada alteração, ou conecte o repositório pelo app do GitHub.",
  "blueprints.regionsDataCenter_one":
    "O que este arquivo declara com {regions} é executado no centro de dados do bex em {dataCenter}.",
  "blueprints.regionsDataCenter_many":
    "O que este arquivo declara com {regions} é executado no centro de dados do bex em {dataCenter}.",
  "blueprints.regionsDataCenter_other":
    "O que este arquivo declara com {regions} é executado no centro de dados do bex em {dataCenter}.",
  "blueprints.previewAutoSyncNote":
    "Todas as atualizações futuras do seu arquivo de Blueprint nesta branch serão sincronizadas automaticamente. Você pode pausar a sincronização automática depois da criação.",
  "blueprints.previewError": "Não foi possível carregar a prévia do Blueprint.",
  "blueprints.promptTitle": "Valores secretos",
  "blueprints.promptServiceGroup": "Valores secretos de {service}",
  "blueprints.promptHint":
    "Este Blueprint declara variáveis de ambiente com sync: false — os valores delas ficam apenas no bex, nunca no repositório. Defina-os agora; eles são definidos uma única vez e as sincronizações seguintes nunca os sobrescrevem.",
  "blueprints.promptEmptyWarning":
    "Valores em branco são implantados como não definidos — o serviço pode falhar até você defini-los na aba Ambiente dele.",
  "blueprints.promptGenerate": "Gerar",
  "blueprints.promptGenerateFor": "Gerar valor para {key}",
  "blueprints.promptShowValue": "Mostrar {key}",
  "blueprints.promptHideValue": "Ocultar {key}",
  "blueprints.pricingTitle": "Preço estimado",
  "blueprints.pricingSubtitle":
    "Os custos de computação são calculados proporcionalmente por segundo. A cobrança ocorre no início do mês.",
  "blueprints.pricingLineAmount": "({tier}) ${amount} / mês",
  "blueprints.pricingLineBreakdown":
    "Instância ${instance} + Disco ({gb} GB) ${storage}",
  "blueprints.pricingVariable": "Variável",
  "blueprints.pricingReasonAutoscaling": "Escalonamento automático",
  "blueprints.pricingReasonMultiInstance": "Várias instâncias",
  "blueprints.pricingReasonCron": "Cron Job",
  "blueprints.pricingTotalLabel": "Total",
  "blueprints.pricingTotalAmount": "${amount}{marker} por mês",
  "blueprints.pricingExclusions": "* Exceto {items}.",
  "blueprints.pricingExcludeAutoscaling": "escalonamento automático",
  "blueprints.pricingExcludeMultiInstance": "instâncias fixas adicionais",
  "blueprints.pricingExcludeCron": "Cron Jobs",
  "blueprints.pricingEstimateNote":
    "Apenas uma estimativa — o armazenamento é cobrado pelo tamanho provisionado; sua fatura mede o uso real.",
  "blueprints.generateButton": "Gerar Blueprint",
  "blueprints.generatePageTitle":
    "Criar um novo Blueprint a partir dos seus serviços",
  "blueprints.generatePageTitleEnvironment":
    "Criar um novo Blueprint a partir de {project} / {environment}",
  "blueprints.generateBreadcrumb": "Criar Blueprint",
  "blueprints.generateStepDownload": "Baixar o render.yaml gerado",
  "blueprints.generateIncludes_one": "Inclui {count} serviço:",
  "blueprints.generateIncludes_many": "Inclui {count} de serviços:",
  "blueprints.generateIncludes_other": "Inclui {count} serviços:",
  "blueprints.generating": "Gerando render.yaml...",
  "blueprints.generateCopiedLabel": "Copiado!",
  "blueprints.generateStepCommit": "Adicionar render.yaml ao Git",
  "blueprints.generateStepCommitBody":
    "Faça commit do render.yaml no diretório raiz do seu repositório e faça push para o seu provedor Git.",
  "blueprints.generateStepConnect": "Conectar seu novo Blueprint",
  "blueprints.generateStepConnectBody":
    "Crie uma nova instância de Blueprint e conecte seu repositório.",
  "blueprints.generateSeeDocs": "Consulte a documentação.",
  "blueprints.generateConnect": "Conectar um novo Blueprint",
  "blueprints.generateHelpfulResources": "Recursos úteis",
  "blueprints.generateLearnBlueprints": "Saiba mais sobre Blueprints",
  "blueprints.snippetCopyFailed": "Falha ao copiar",
  "blueprints.snippetExpand": "Expandir trecho de código",
  "blueprints.snippetExpandedTitle": "Trecho de código",
  "blueprints.generateCopy": "Copiar",
  "blueprints.generateCopyFailed":
    "Não foi possível copiar o render.yaml. Permita o acesso à área de transferência e tente novamente, ou baixe o arquivo.",
  "blueprints.generateDownload": "Baixar render.yaml",
  "blueprints.generateError": "Não foi possível gerar o Blueprint",
  "blueprints.emptyTitle":
    "Você ainda não criou nenhuma instância de Blueprint.",
  "blueprints.emptyBody":
    "Os Blueprints são registrados automaticamente sempre que você faz deploy de um render.yaml hospedado em repositório. Depois do deploy, sua stack aparece aqui e você pode sincronizá-la ou validá-la.",
  "blueprints.errorTitle": "Não foi possível carregar seus Blueprints",
  "blueprints.statusActive": "Ativo",
  "blueprints.statusInSync": "Sincronizado",
  "blueprints.statusSyncing": "Sincronizando",
  "blueprints.statusError": "Erro",
  "blueprints.statusPaused": "Pausado",
  "blueprints.statusUnknown": "{status}",
  "blueprints.resourceSuffixLabel": "Sufixo do nome do recurso",
  "blueprints.metaRepo": "Repositório",
  "blueprints.metaCreated": "Criado",
  "blueprints.metaUpdated": "Última sincronização",
  "blueprints.detailsTitle": "Detalhes",
  "blueprints.settingsNameHint": "Um nome exclusivo para o seu Blueprint.",
  "blueprints.settingsRequired": "Obrigatório",
  "blueprints.settingsNameTaken": "Nome já em uso",
  "blueprints.settingsAutoSync": "Sincronização automática",
  "blueprints.settingsAutoSyncHint":
    'Sincronizar automaticamente as alterações no seu arquivo de Blueprint? Selecione "Não" para fazer as sincronizações manualmente.',
  "blueprints.settingsYes": "Sim",
  "blueprints.settingsNo": "Não",
  "blueprints.settingsBranch": "Branch",
  "blueprints.settingsBranchHint":
    "O branch do Git a ser compilado e implantado.",
  "blueprints.settingsBranchNotFound":
    "Branch não encontrado neste repositório. Escolha outro branch.",
  "blueprints.settingsPath": "Caminho do Blueprint",
  "blueprints.settingsPathHint":
    "O caminho do arquivo de Blueprint no seu repositório (ex.: infra/render.yaml). O padrão é render.yaml na raiz do repositório.",
  "blueprints.settingsFileNotFound":
    'Arquivo de Blueprint "{path}" não encontrado no branch "{branch}". Verifique se o arquivo existe neste branch.',
  "blueprints.settingsUpdateFailed":
    "Não foi possível atualizar o Blueprint. Tente novamente.",
  "blueprints.disconnectNoSync":
    "Os recursos deixarão de ser sincronizados automaticamente a partir do seu arquivo de Blueprint.",
  "blueprints.disconnectKeeps":
    "Isso não exclui o arquivo em si. Isso não exclui os recursos gerenciados. Você pode conectar seu arquivo novamente a qualquer momento pela página de Blueprints.",
  "blueprints.managedWarningTitle":
    "Este recurso é gerenciado por um Blueprint",
  "blueprints.managedWarningBody":
    "Para evitar que este recurso seja recriado após a exclusão, remova-o primeiro do Blueprint {blueprint} ou desconecte o Blueprint por completo.",
  "blueprints.managedWarningProjectTitle":
    "Alguns destes recursos são gerenciados por um Blueprint",
  "blueprints.managedWarningProjectBody":
    "Para evitar que estes recursos sejam recriados após a exclusão, remova-os primeiro do Blueprint {blueprint} ou desconecte o Blueprint por completo.",
  "blueprints.disconnectConfirm":
    "Tem certeza de que deseja desconectar a especificação de Blueprint {name}?",
  "blueprints.resourcesEmpty": "Nenhum recurso gerenciado por este Blueprint",
  "blueprints.resourcesRepoInaccessibleHeading":
    "O bex não consegue acessar o seguinte repositório:",
  "blueprints.resourcesRepoInaccessibleBody":
    "Verifique se o repositório existe ou, se for um repositório privado, conecte seu provedor Git ao bex.",
  "blueprints.resourcesFileProblems_one":
    "Houve um problema ao sincronizar com seu arquivo de Blueprint:",
  "blueprints.resourcesFileProblems_many":
    "Houve alguns problemas ao sincronizar com seu arquivo de Blueprint:",
  "blueprints.resourcesFileProblems_other":
    "Houve alguns problemas ao sincronizar com seu arquivo de Blueprint:",
  "blueprints.colBuildSourceName": "Nome da fonte de build",
  "blueprints.colBuildSourceLatestBuild": "Último build",
  "blueprints.buildSourceUnlinked": "Não vinculado",
  "blueprints.buildSourcesUngrouped": "Sem grupo",
  "blueprints.syncHistoryEmpty": "Nenhuma sincronização ainda.",
  "blueprints.detachPreviewTitle": "Os recursos deixarão de ser gerenciados",
  "blueprints.detachEstimateNote":
    "Os custos deles não estão incluídos na estimativa abaixo.",
  "blueprints.detachWarning":
    "Estes recursos continuam em execução e podem continuar gerando cobranças. Este Blueprint não os gerenciará mais.",
  "blueprints.manifestTitle": "Manifesto render.yaml",
  "blueprints.plannedActions": "Alterações planejadas",
  "blueprints.plannedManualEnvVars":
    "Estes valores não estão no arquivo de Blueprint (sync: false). Insira-os para aprovar.",
  "blueprints.plannedManualEnvVarLabel": "{service}: {key}",
  "blueprints.plannedApprove": "Aprovar",
  "blueprints.plannedChanged":
    "Alguém planejou este Blueprint novamente. Revise o plano mais recente e depois aprove-o.",
  "blueprints.plannedReplanFailed":
    "Não foi possível planejar uma nova sincronização",
  "blueprints.syncButton": "Sincronização manual",
  "blueprints.editField": "Editar {field}",
  "blueprints.pathInvalid":
    "Deve ser um caminho .yaml ou .yml limpo, relativo ao repositório (sem barra inicial e sem '..').",
  "blueprints.updateSuccess": "Blueprint atualizado",
  "blueprints.disconnectButton": "Desconectar Blueprint",
  "blueprints.disconnectTitle": "Desconectar Blueprint",
  "blueprints.disconnectAction": "Desconectar Blueprint",
  "blueprints.disconnectCancel": "Cancelar",
  "blueprints.disconnectSuccess": "Blueprint desconectado",
  "blueprints.disconnectError": "Falha ao desconectar",
  "blueprints.disconnectBusy":
    "Uma sincronização está sendo aplicada — tente desconectar novamente quando ela terminar",
  "blueprints.validateTitle": "Validar",
  "blueprints.validateRun": "Executar validação",
  "blueprints.validateValid": "O manifesto é válido — nenhum erro encontrado.",
  "blueprints.validateInvalid": "O manifesto tem erros:",
  "blueprints.validateNoResult": "Nenhum resultado ainda.",
  "blueprints.stateCreated": "Aguardando aprovação",
  "blueprints.stateRunning": "Em execução",
  "blueprints.stateSuccess": "Sucesso",
  "blueprints.createNameDescription":
    "Um nome único para esta instância do Blueprint.",
  "blueprints.createBlockedSource": "Escolha um repositório para continuar.",
  "blueprints.createBlockedBranch": "Insira uma branch para continuar.",
  "blueprints.createBlockedReviewing": "Revisando o arquivo do Blueprint…",
  "blueprints.createBlockedReview":
    "Resolva os problemas encontrados na revisão para continuar.",
  "blueprints.navResources": "Recursos",
  "blueprints.navSyncs": "Sincronizações",
  "blueprints.navSettings": "Configurações",
  "blueprints.resourcesViewSyncs": "Ir para Sincronizações",
  "blueprints.syncViewDetails": "Ver detalhes",
  "blueprints.syncsLoadMore": "Carregar mais",
  "blueprints.syncsLoadMoreError":
    "Não foi possível carregar as sincronizações anteriores.",
  "blueprints.syncPageTitle": "Sincronização: {sha}",
  "blueprints.syncPageTitleNoCommit": "Sincronização",
  "blueprints.syncDocumentTitle": "Sincronização",
  "blueprints.syncUpToDate": "Os recursos já estão atualizados",
  "blueprints.syncNotFullySynced":
    "Não conseguimos sincronizar completamente estes recursos.",
  "blueprints.syncNotFullySyncedBody":
    "Se continuar vendo este erro, {support}.",
  "blueprints.syncActionsNotRecorded":
    "Esta sincronização foi registrada antes de as sincronizações guardarem suas ações, por isso elas não podem ser exibidas.",
  "blueprints.syncActionCreate": "Criar {kind} {name}",
  "blueprints.syncActionUpdate": "Atualizar {kind} {name}",
  "blueprints.syncActionDetach": "Deixar de gerenciar {kind} {name}",
  "blueprints.syncActionAssociate": "Associar {kind} {name} a este Blueprint",
  "blueprints.syncActionError": "Não é possível aplicar {kind} {name}",
  "blueprints.syncActionDetachNote":
    "Ele continua em execução e pode gerar cobranças.",
  "blueprints.syncActionNotApplied": "Não aplicado",
  "blueprints.syncActionStateUnknown": "Estado desconhecido",
  "blueprints.syncApproveFailed":
    "Não foi possível aprovar esta sincronização. Tente novamente.",
  "blueprints.syncNotFound":
    "Esta sincronização não existe. Uma sincronização planejada é excluída quando um plano mais recente a substitui ou se não for aprovada em 24 horas.",
  "blueprints.syncErrorBannerTitle": "Erro de sincronização",
  "blueprints.syncErrorBannerDismiss": "Dispensar",
  "blueprints.syncErrorsIntro_one":
    "Houve um problema ao sincronizar com seu Blueprint:",
  "blueprints.syncErrorsIntro_many":
    "Houve alguns problemas ao sincronizar com seu Blueprint:",
  "blueprints.syncErrorsIntro_other":
    "Houve alguns problemas ao sincronizar com seu Blueprint:",

  // --- Sync action sentences, inline file errors & scroll (w3/m719) ---
  "blueprints.syncTypeWebService": "serviço web",
  "blueprints.syncTypePrivateService": "serviço privado",
  "blueprints.syncTypeBackgroundWorker": "worker em segundo plano",
  "blueprints.syncTypeCronJob": "tarefa cron",
  "blueprints.syncTypeStaticSite": "site estático",
  "blueprints.syncTypeService": "serviço",
  "blueprints.syncTypePostgres": "banco de dados",
  "blueprints.syncTypeBuildSource": "origem de build",
  "blueprints.syncTypeEnvGroup": "grupo de ambiente",
  "blueprints.syncTypeEnvironment": "ambiente",
  "blueprints.syncActionCreateWithBuildSource":
    "Criar {resource} usando a origem de build {buildSource}",
  "blueprints.syncActionUpdateFieldTo":
    "Atualizar {field} de {resource} para {value}",
  "blueprints.syncActionUpdateField": "Atualizar {field} de {resource}",
  "blueprints.syncActionRemoveReplica":
    "Remover a réplica de leitura {replica} de {database}",
  "blueprints.syncActionAddReplica":
    "Adicionar a réplica de leitura {replica} a {database}",
  "blueprints.syncActionUpdateDiskSize":
    "Atualizar tamanho do disco de {resource} de {from} GB para {to} GB",
  "blueprints.syncActionEnableSetting": "Ativar {setting} em {resource}",
  "blueprints.syncActionDisableSetting": "Desativar {setting} em {resource}",
  "blueprints.syncActionDefaultMaintenancePage":
    "Usar a página de manutenção padrão para {resource}",
  "blueprints.syncActionUpdateMaintenanceUri":
    "Atualizar URI do modo de manutenção em {resource} para {value}",
  "blueprints.syncActionAddDisk":
    "Adicionar disco a {resource} montado em {value}",
  "blueprints.syncActionUpdateDisk":
    "Atualizar disco em {resource} para montar em {value}",
  "blueprints.syncActionAddAutoscaling":
    "Adicionar escalonamento automático a {resource} · {value}",
  "blueprints.syncActionUpdateAutoscaling":
    "Atualizar escalonamento automático de {resource} · {value}",
  "blueprints.syncActionRemoveAutoscaling":
    "Remover escalonamento automático de {resource}",
  "blueprints.syncActionAddBuildFilter":
    "Adicionar filtro de build a {resource}",
  "blueprints.syncActionUpdateBuildFilter":
    "Atualizar filtro de build de {resource}",
  "blueprints.syncActionRemoveBuildFilter":
    "Remover filtro de build de {resource}",
  "blueprints.syncActionUpdateBuildSource":
    "Atualizar origem de build de {resource} para {buildSource}",
  "blueprints.syncActionRemoveBuildSource":
    "Remover origem de build {buildSource} de {resource}",
  "blueprints.syncActionUpdateImageFromTo":
    "Atualizar imagem de {resource} de {from} para {to}",
  "blueprints.syncActionUpdateImageTo":
    "Atualizar imagem de {resource} para {to}",
  "blueprints.syncActionRemoveImage": "Remover imagem de {resource}",
  "blueprints.syncActionUpdateBuildFromTo":
    "Atualizar build de {resource} de {from} para {to}",
  "blueprints.syncActionUpdateCommitFromTo":
    "Atualizar commit de {resource} de {from} para o último de {branch}",
  "blueprints.syncActionAddEnvGroup":
    "Adicionar o grupo de ambiente {group} a {resource}",
  "blueprints.syncActionCreateEnvVar":
    "Criar a variável de ambiente com a chave {key} para {resource}",
  "blueprints.syncActionUpdateEnvVar":
    "Atualizar a variável de ambiente com a chave {key} para {resource}",
  "blueprints.syncActionReleaseEnvVar":
    "Parar de gerenciar {key} e mantê-la em {resource}",
  "blueprints.syncActionPossibleEnvChanges":
    "As variáveis de ambiente de {resource} podem mudar",
  "blueprints.syncActionUpdateEnvVars":
    "Atualizar variáveis de ambiente de {resource}",
  "blueprints.syncActionAddEnvironment":
    "Adicionar {resource} ao ambiente {to}",
  "blueprints.syncActionUpdateEnvironment":
    "Atualizar ambiente de {resource} de {from} para {to}",
  "blueprints.syncActionRemoveEnvironment":
    "Remover {resource} do ambiente {from}",
  "blueprints.syncActionUpdateState": "Atualizar {resource} para {value}",
  "blueprints.syncActionRename": "Renomear {resource} de {from} para {to}",
  "blueprints.syncSecondsValue": "{seconds} segundos",
  "blueprints.syncEmptyValue": "<vazio>",
  "blueprints.syncSettingHighAvailability": "alta disponibilidade",
  "blueprints.syncSettingStorageAutoscaling":
    "escalonamento automático de armazenamento",
  "blueprints.syncSettingConnectionPooling": "pool de conexões",
  "blueprints.syncSettingSubdomain": "subdomínio padrão",
  "blueprints.syncSettingMaintenanceMode": "modo de manutenção",
  "blueprints.syncFieldPlan": "plano",
  "blueprints.syncFieldRuntime": "runtime",
  "blueprints.syncFieldRepo": "repositório",
  "blueprints.syncFieldBranch": "branch",
  "blueprints.syncFieldBuilder": "builder",
  "blueprints.syncFieldRootDir": "diretório raiz",
  "blueprints.syncFieldBuildCommand": "comando de build",
  "blueprints.syncFieldStartCommand": "comando de início",
  "blueprints.syncFieldPreDeployCommand": "comando pré-deploy",
  "blueprints.syncFieldDockerCommand": "comando Docker",
  "blueprints.syncFieldDockerfilePath": "caminho do Dockerfile",
  "blueprints.syncFieldDockerContext": "diretório base",
  "blueprints.syncFieldRegistryCredential": "credencial de registro",
  "blueprints.syncFieldSchedule": "agendamento",
  "blueprints.syncFieldHealthCheckPath":
    "caminho de verificação de integridade",
  "blueprints.syncFieldStaticPublishPath": "caminho de publicação estática",
  "blueprints.syncFieldNumInstances": "número de instâncias",
  "blueprints.syncFieldMaxShutdownDelay": "atraso máximo de desligamento",
  "blueprints.syncFieldAutoDeploy": "configuração de deploy automático",
  "blueprints.syncFieldAutoDeployTrigger":
    "configuração de gatilho de deploy automático",
  "blueprints.syncFieldInitialDeployHook": "hook de deploy inicial",
  "blueprints.syncFieldPostgresVersion": "versão do Postgres",
  "blueprints.syncFieldMaxmemoryPolicy": "política de memória máxima",
  "blueprints.syncFieldPersistenceMode": "modo de persistência",
  "blueprints.syncFieldDiskSize": "tamanho do disco",
  "blueprints.syncFieldDisk": "disco",
  "blueprints.syncFieldAutoscaling": "escalonamento automático",
  "blueprints.syncFieldRoutes": "rotas",
  "blueprints.syncFieldHeaders": "cabeçalhos",
  "blueprints.syncFieldIpAllowList": "lista de IPs permitidos",
  "blueprints.syncFieldDomains": "domínios",
  "blueprints.syncFieldReadReplicas": "réplicas de leitura",
  "blueprints.syncFieldServiceType": "tipo de serviço",
  "blueprints.syncFieldImage": "imagem",
  "blueprints.syncFieldBuildSource": "origem de build",
  "blueprints.syncFieldEnvironment": "ambiente",
  "blueprints.syncFieldNetworkIsolation": "isolamento de rede",
  "blueprints.errorFileLineSrError": "Erro:",
  "blueprints.errorFileRegionLabel": "Arquivo Blueprint com erros destacados",
  "blueprints.syncsLoadingMore": "Carregando sincronizações anteriores…",
};

export default ptBlueprints;

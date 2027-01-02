const ptBuildSources: Record<string, string> = {
  "buildSources.pageTitle": "Fontes de build",
  "buildSources.pageDescription":
    "Compile uma vez a partir de um repositório Git ou imagem Docker e implante o artefato em vários serviços.",
  "buildSources.resourceType": "Fonte de build",
  "buildSources.newButton": "Nova fonte de build",
  "buildSources.backToList": "Voltar para fontes de build",
  "buildSources.viewAll": "Ver todas",
  "buildSources.viewBuildSources": "Ver fontes de build",
  "buildSources.emptyTitle": "Nenhuma fonte de build ainda",
  "buildSources.emptyDescription":
    "Crie uma fonte de build para compartilhar um único build Git ou imagem Docker entre Web Services, Private Services, Background Workers e Cron Jobs.",
  "buildSources.refreshError":
    "Não foi possível atualizar as fontes de build. Exibindo resultados em cache.",
  "buildSources.searchPlaceholder":
    "Buscar por nome, repositório, imagem ou projeto…",
  "buildSources.searchLabel": "Buscar fontes de build",
  "buildSources.resetFilters": "Limpar filtros",
  "buildSources.filterKindLabel": "Filtrar por tipo de fonte",
  "buildSources.filterAll": "Todas",
  "buildSources.kindGit": "Git",
  "buildSources.kindImage": "Imagem Docker",
  "buildSources.noMatchesTitle": "Nenhuma fonte de build encontrada",
  "buildSources.noMatchesDescription":
    "Tente ajustar sua busca ou limpar o filtro de tipo de fonte.",
  "buildSources.colName": "Nome",
  "buildSources.colSource": "Fonte",
  "buildSources.colLinkedServices": "Serviços vinculados",
  "buildSources.colProject": "Projeto",
  "buildSources.colUpdated": "Atualizado",
  "buildSources.copyId": "Copiar ID da fonte de build",
  "buildSources.copied": "Copiado",
  "buildSources.copyError": "Não foi possível copiar",
  "buildSources.linkedServicesCount_one": "{count} serviço",
  "buildSources.linkedServicesCount_many": "{count} de serviços",
  "buildSources.linkedServicesCount_other": "{count} serviços",
  "buildSources.workspaceScope": "Workspace",
  "buildSources.createTitle": "Nova fonte de build",
  "buildSources.createDescription":
    "Configure um build de repositório Git ou imagem Docker compartilhada para vários serviços.",
  "buildSources.createSubmit": "Criar fonte de build",
  "buildSources.createSuccess": 'Fonte de build "{name}" criada',
  "buildSources.createError":
    "Não foi possível criar a fonte de build. Tente novamente.",
  "buildSources.updateSuccess": 'Fonte de build "{name}" atualizada',
  "buildSources.updateError":
    "Não foi possível atualizar a fonte de build. Tente novamente.",
  "buildSources.deleteSuccess": 'Fonte de build "{name}" excluída',
  "buildSources.deleteError":
    "Não foi possível excluir a fonte de build. Tente novamente.",
  "buildSources.triggerBuildError":
    "Não foi possível iniciar o build. Tente novamente.",
  "buildSources.createPermissionDenied":
    "Você precisa de permissão de Developer ou Admin neste workspace para criar uma fonte de build.",
  "buildSources.createBlockedSource":
    "Escolha um repositório Git ou imagem Docker para continuar.",
  "buildSources.partiallyLinkedTitle":
    "Fonte de build criada com vínculos parciais",
  "buildSources.partiallyLinkedDescription":
    "A fonte de build {id} foi criada, mas nem todos os serviços selecionados puderam ser vinculados.",
  "buildSources.partiallyLinkedSucceeded": "Vinculados: {services}",
  "buildSources.partiallyLinkedFailed": "Falha ao vincular: {service}",
  "buildSources.fieldSource": "Fonte",
  "buildSources.fieldSourceDescription":
    "Escolha um repositório GitHub conectado, uma URL Git pública ou uma imagem Docker existente.",
  "buildSources.fieldName": "Nome",
  "buildSources.fieldNameDescription": "Nome único dentro deste workspace.",
  "buildSources.fieldNamePlaceholder": "my-shared-api",
  "buildSources.errorNameTaken":
    'Já existe uma fonte de build chamada "{name}" neste workspace.',
  "buildSources.errorNameRequired": "O nome é obrigatório",
  "buildSources.errorBuildCommandRequired": "O comando de build é obrigatório",
  "buildSources.fieldProject": "Projeto",
  "buildSources.fieldProjectDescription":
    "Opcionalmente restrinja esta fonte de build a um único projeto.",
  "buildSources.fieldProjectNone": "Nenhum (todo o workspace)",
  "buildSources.fieldRuntime": "Runtime",
  "buildSources.fieldRuntimeDescription":
    "Escolha um runtime nativo ou Docker.",
  "buildSources.fieldBranch": "Branch",
  "buildSources.fieldBranchDescription":
    "Branch Git usada para compilar. Por padrão usa a branch principal do repositório.",
  "buildSources.fieldGitRegistryDescription":
    "Credencial opcional para baixar imagens base privadas durante builds Docker.",
  "buildSources.fieldEnvGroups": "Grupos de ambiente no build",
  "buildSources.fieldEnvGroupsDescription":
    "Vincule grupos de ambiente no nível do workspace durante o build. Grupos restritos a um ambiente não são elegíveis.",
  "buildSources.fieldEnvGroupsEmpty":
    "Nenhum grupo de ambiente no nível do workspace disponível.",
  "buildSources.linkServicesTitle": "Vincular serviços existentes",
  "buildSources.linkServicesDescription":
    "Vincule opcionalmente Web Services, Private Services, Background Workers ou Cron Jobs existentes. Static Sites não aceitam fontes de build.",
  "buildSources.linkServicesEmpty":
    "Ainda não há serviços vinculáveis neste workspace.",
  "buildSources.projectSectionTitle": "Fontes de build",
  "buildSources.projectLoadError":
    "Não foi possível carregar as fontes de build deste projeto.",
  "buildSources.projectEmptyDescription":
    "Ainda não há fontes de build vinculadas a este projeto.",
  "buildSources.viewBuildSource": "Abrir fonte de build",
  "buildSources.detailTabsLabel": "Seções da fonte de build",
  "buildSources.tabBuilds": "Compilações",
  "buildSources.tabServices": "Serviços",
  "buildSources.tabEnvironment": "Ambiente",
  "buildSources.tabSettings": "Configurações",
  "buildSources.triggerResultSkippedTitle_one":
    "{count} serviço vinculado ignorado",
  "buildSources.triggerResultSkippedTitle_many":
    "{count} de serviços vinculados ignorados",
  "buildSources.triggerResultSkippedTitle_other":
    "{count} serviços vinculados ignorados",
  "buildSources.skippedReasonSuspended": "Suspenso",
  "buildSources.buildStatusSucceeded": "Concluído",
  "buildSources.buildStatusFailed": "Falhou",
  "buildSources.buildStatusCanceled": "Cancelado",
  "buildSources.buildStatusInProgress": "Compilando",
  "buildSources.buildStatusCreated": "Na fila",
  "buildSources.buildStatusUnknown": "Desconhecido",
  "buildSources.buildsEmptyTitle": "Nenhum build ainda",
  "buildSources.buildsEmptyGitDescription":
    "Inicie um build manualmente ou faça push para a branch acompanhada para gerar o primeiro artefato.",
  "buildSources.buildsEmptyImageDescription":
    "Fontes de imagem Docker registram revisões de imagem quando os serviços vinculados são implantados.",
  "buildSources.buildsRefreshError":
    "Não foi possível atualizar os builds. Exibindo resultados em cache.",
  "buildSources.buildsLoadMore": "Carregar mais builds",
  "buildSources.colBuildId": "ID do build",
  "buildSources.colStatus": "Situação",
  "buildSources.colArtifact": "Commit / Imagem",
  "buildSources.colDuration": "Duração",
  "buildSources.colDeploys": "Implantações",
  "buildSources.colStarted": "Iniciado",
  "buildSources.buildDeploysCount_one": "{count} implantação",
  "buildSources.buildDeploysCount_many": "{count} de implantações",
  "buildSources.buildDeploysCount_other": "{count} implantações",
  "buildSources.buildSkippedCount_one": "{count} ignorado",
  "buildSources.buildSkippedCount_many": "{count} de ignorados",
  "buildSources.buildSkippedCount_other": "{count} ignorados",
  "buildSources.backToBuilds": "Voltar para Compilações",
  "buildSources.copyBuildId": "Copiar ID do build",
  "buildSources.buildDetailSubtitle": "Build de {name}",
  "buildSources.buildDetailRefreshError":
    "Não foi possível atualizar os detalhes do build. Exibindo o último estado carregado.",
  "buildSources.factStarted": "Iniciado",
  "buildSources.factCommit": "Revisão Git",
  "buildSources.copyImageReference": "Copiar referência da imagem",
  "buildSources.factArtifact": "Artefato",
  "buildSources.imageBuildLogsNotice":
    "Fontes de imagem Docker reutilizam uma imagem existente e não geram logs de build.",
  "buildSources.servicesTabTitle": "Serviços vinculados",
  "buildSources.servicesTabDescription":
    "Os serviços vinculados a esta fonte de build implantam os artefatos produzidos pelos seus builds.",
  "buildSources.servicesEmptyTitle": "Nenhum serviço vinculado",
  "buildSources.servicesEmptyDescription":
    "Vincule Web Services, Private Services, Background Workers ou Cron Jobs existentes para compartilhar builds desta fonte.",
  "buildSources.autoDeployOn": "Auto-deploy ativado",
  "buildSources.autoDeployOff": "Auto-deploy desativado",
  "buildSources.changeOrUnlinkSource": "Alterar origem",
  "buildSources.envImageUnsupportedTitle":
    "O ambiente de build não está disponível para fontes de imagem Docker",
  "buildSources.envImageUnsupportedBody":
    "Apenas fontes de build baseadas em Git executam builds com variáveis de ambiente e arquivos secretos.",
  "buildSources.envSaveNote":
    "Somente salvar aplica as alterações no próximo build. Salvar e refazer o build inicia um agora.",
  "buildSources.envVarsDescription":
    "Disponíveis durante os builds desta fonte. As alterações entram em vigor no próximo build.",
  "buildSources.envVarsEmptyBody":
    "Adicione uma variável para usar nos builds desta fonte.",
  "buildSources.envVarsForbiddenBody":
    "Você não tem permissão para ver as variáveis de ambiente desta fonte de build.",
  "buildSources.secretFilesEmptyBody":
    "Adicione um arquivo para os builds desta fonte lerem.",
  "buildSources.secretFilesForbiddenBody":
    "Você não tem permissão para ver os arquivos secretos desta fonte de build.",
  "buildSources.secretFileDialogDescription":
    "Os builds desta fonte podem ler este arquivo em /etc/secrets a partir do próximo build.",
  "buildSources.secretFileDialogDescriptionDocker":
    "A partir do próximo build, o Docker encontra este arquivo na raiz do contexto de build. Liste-o em .dockerignore para mantê-lo fora da sua imagem.",
  "buildSources.envGroupsPanelDescription":
    "Grupos de ambiente do espaço de trabalho vinculados ao build. As alterações se aplicam no próximo build sem implantar.",
  "buildSources.envGroupsNoneLinked":
    "Nenhum grupo de ambiente está vinculado a esta fonte de build.",
  "buildSources.settingsIdentityTitle": "Identidade e escopo",
  "buildSources.settingsIdentityDescription":
    "Identificadores imutáveis e escopo desta fonte de build.",
  "buildSources.settingsFieldId": "ID da fonte de build",
  "buildSources.settingsConfigTitle": "Configuração de build",
  "buildSources.settingsNoBuildNote":
    "Salvar as configurações atualiza esta fonte de build sem iniciar um build.",
  "buildSources.settingsFieldRepoUrl": "URL do repositório",
  "buildSources.settingsInvalidRepoUrl":
    "Informe uma URL de repositório Git válida.",
  "buildSources.settingsInvalidImageUrl":
    "Informe uma referência de imagem Docker válida.",
  "buildSources.settingsSaveButton": "Salvar alterações",
  "buildSources.settingsSaving": "Salvando…",
  "buildSources.dangerZoneTitle": "Zona de perigo",
  "buildSources.dangerZoneDescription":
    "Exclua permanentemente esta fonte de build e sua configuração de build. Esta ação não pode ser desfeita.",
  "buildSources.deleteBlockedTitle_one":
    "Desvincule {count} serviço antes de excluir",
  "buildSources.deleteBlockedTitle_many":
    "Desvincule {count} de serviços antes de excluir",
  "buildSources.deleteBlockedTitle_other":
    "Desvincule {count} serviços antes de excluir",
  "buildSources.deleteBlockedDescription":
    "Uma fonte de build não pode ser excluída enquanto houver serviços vinculados a ela. Mude primeiro cada serviço vinculado para outra origem:",
  "buildSources.deleteButton": "Excluir fonte de build",
  "buildSources.deleteConfirmTitle": 'Excluir "{name}"?',
  "buildSources.deleteConfirmBody":
    "Isso exclui permanentemente a fonte de build e seu ambiente de build. O histórico e a configuração não podem ser recuperados.",
  "buildSources.deleteConfirmPrompt": "Digite {phrase} abaixo para confirmar.",
  "buildSources.deleteConfirmButton": "Excluir fonte de build",
  "buildSources.rebuildAndDeploy": "Refazer build e implantar",
  "buildSources.rebuildDialogDescription":
    "O bex faz o build do último commit de {name} uma vez e depois o implanta em cada serviço que você selecionar.",
  "buildSources.linkedServicesLoading": "Carregando serviços vinculados",
  "buildSources.linkedColumnBuild": "Build",
  "buildSources.linkedThisService": "Este serviço",
  "buildSources.linkedBuildsBehind_one": "{count} atrás",
  "buildSources.linkedBuildsBehind_many": "{count} atrás",
  "buildSources.linkedBuildsBehind_other": "{count} atrás",
  "buildSources.linkedSelectService": "Implantar em {name}",
  "buildSources.deployResultStarting": "Iniciando",
  "buildSources.deployResultStarted": "Implantação iniciada",
  "buildSources.deployResultNotStarted": "Não iniciou",
  "buildSources.deployResultQueued": "Na fila",
  "buildSources.deployQueuedReason":
    "Este serviço tem uma implantação em andamento. A política de deploys sobrepostos do seu workspace é Aguardar, então esta implantação começa quando aquela terminar.",
  "buildSources.deployNotStartedSuspended":
    "Este serviço está suspenso, por isso não foi implantado.",
  "buildSources.deployNotStartedShutOff":
    "As implantações deste serviço estão desativadas no momento, por isso ele não foi implantado.",
  "buildSources.deployNotStartedUnknown":
    "Não foi possível iniciar uma implantação para este serviço.",
  "buildSources.deployBlockedResumeService":
    "Retome este serviço para implantar um build nele.",
  "buildSources.deployBlockedResumeCronJob":
    "Retome este Cron Job para implantar um build nele.",
  "buildSources.deployBlockedByPlatformService":
    "O bex suspendeu este serviço, por isso não é possível implantar um build nele.",
  "buildSources.deployBlockedByPlatformCronJob":
    "O bex suspendeu este Cron Job, por isso não é possível implantar um build nele.",
  "buildSources.deployBlockedSuspendedService":
    "Este serviço está suspenso, por isso não é possível implantar um build nele.",
  "buildSources.deployBlockedSuspendedCronJob":
    "Este Cron Job está suspenso, por isso não é possível implantar um build nele.",
  "buildSources.rebuildBuildError": "Não foi possível iniciar o build.",
  "buildSources.rebuildNotStarted_one": "{count} implantação não foi iniciada.",
  "buildSources.rebuildNotStarted_many":
    "{count} de implantações não foram iniciadas.",
  "buildSources.rebuildNotStarted_other":
    "{count} implantações não foram iniciadas.",
  "buildSources.linkedServicesLoadError":
    "Não foi possível carregar os serviços vinculados a esta fonte de build.",
  "buildSources.linkedServicesGone":
    "Esta fonte de build não existe mais ou você não pode vê-la.",
  "buildSources.rebuildSubmitNone": "Implantar serviços",
  "buildSources.rebuildSubmit_one": "Implantar {count} serviço",
  "buildSources.rebuildSubmit_many": "Implantar {count} de serviços",
  "buildSources.rebuildSubmit_other": "Implantar {count} serviços",
  "buildSources.rebuildSubmitting": "Iniciando implantações",
  "buildSources.rebuildStarted_one": "{count} implantação iniciada",
  "buildSources.rebuildStarted_many": "{count} de implantações iniciadas",
  "buildSources.rebuildStarted_other": "{count} implantações iniciadas",
  "buildSources.rebuildQueued_one":
    "{count} implantação na fila atrás de uma implantação em andamento",
  "buildSources.rebuildQueued_many":
    "{count} de implantações na fila atrás de implantações em andamento",
  "buildSources.rebuildQueued_other":
    "{count} implantações na fila atrás de implantações em andamento",
  "buildSources.rebuildStartedAndQueued_one":
    "{started} e {count} na fila atrás de uma implantação em andamento",
  "buildSources.rebuildStartedAndQueued_many":
    "{started} e {count} na fila atrás de implantações em andamento",
  "buildSources.rebuildStartedAndQueued_other":
    "{started} e {count} na fila atrás de implantações em andamento",
  "buildSources.rebuildStartedCount_one": "{count} implantação iniciada",
  "buildSources.rebuildStartedCount_many": "{count} de implantações iniciadas",
  "buildSources.rebuildStartedCount_other": "{count} implantações iniciadas",
  "buildSources.linkServices": "Vincular serviços",
  "buildSources.linkCapReachedTooltip":
    "Uma fonte de build pode ter no máximo {max} serviços vinculados.",
  "buildSources.linkServicesModalTitle": "Vincular serviços",
  "buildSources.linkServicesModalDescription":
    'Selecione serviços para vincular a "{name}".',
  "buildSources.linkServicesLoadError":
    "Não foi possível carregar os serviços do espaço de trabalho.",
  "buildSources.linkServicesSearchPlaceholder": "Pesquisar serviços…",
  "buildSources.linkTableSelectAll": "Selecionar todos os serviços elegíveis",
  "buildSources.linkTableSelectService": "Selecionar {name}",
  "buildSources.linkTableService": "Serviço",
  "buildSources.linkTableEnvironment": "Ambiente",
  "buildSources.linkTableAutoDeploy": "Implantação automática",
  "buildSources.linkTableAutoDeployOn": "Ativada",
  "buildSources.linkTableAutoDeployOff": "Desativada",
  "buildSources.linkServicesNoEligible":
    "Não há serviços elegíveis para vincular.",
  "buildSources.linkServicesNoSearchResults": "Nenhum serviço correspondente.",
  "buildSources.linkNotSeeingService": "Não está vendo um serviço? {summary}",
  "buildSources.ineligibleAlreadyLinkedThis":
    "Já vinculado a esta fonte de build",
  "buildSources.ineligibleAlreadyLinkedOther":
    "Já vinculado a outra fonte de build",
  "buildSources.ineligibleDifferentProject": "Em um projeto diferente",
  "buildSources.ineligibleNotInProject": "Não está em nenhum projeto",
  "buildSources.ineligibleDifferentRuntime":
    "Usa um runtime diferente desta fonte de build",
  "buildSources.ineligibleNoStartCommand": "Não tem comando de inicialização",
  "buildSources.ineligibleStaticSite":
    "Sites estáticos não podem ser vinculados a uma fonte de build",
  "buildSources.ineligibleNoPermission":
    "Você não tem permissão para alterar este serviço",
  "buildSources.linkProtectedEnvWarning":
    "Fontes de build ficam fora dos controles de ambiente protegido. Qualquer pessoa com acesso a esta fonte pode influenciar o que é implantado em {environments}.",
  "buildSources.linkFooterDeploy_one":
    "{count} serviço será implantado imediatamente",
  "buildSources.linkFooterDeploy_many":
    "{count} serviços serão implantados imediatamente",
  "buildSources.linkFooterDeploy_other":
    "{count} serviços serão implantados imediatamente",
  "buildSources.linkFooterDeployNone":
    "Nenhum serviço será implantado imediatamente",
  "buildSources.linkServicesSubmit_one": "Vincular {count} serviço",
  "buildSources.linkServicesSubmit_many": "Vincular {count} serviços",
  "buildSources.linkServicesSubmit_other": "Vincular {count} serviços",
  "buildSources.linkBatchLinked_one": "{count} serviço vinculado",
  "buildSources.linkBatchLinked_many": "{count} serviços vinculados",
  "buildSources.linkBatchLinked_other": "{count} serviços vinculados",
  "buildSources.linkBatchDeploying_one": "{count} implantando",
  "buildSources.linkBatchDeploying_many": "{count} implantando",
  "buildSources.linkBatchDeploying_other": "{count} implantando",
  "buildSources.linkBatchAutoDeployOff_one":
    "{count} com implantação automática desativada",
  "buildSources.linkBatchAutoDeployOff_many":
    "{count} com implantação automática desativada",
  "buildSources.linkBatchAutoDeployOff_other":
    "{count} com implantação automática desativada",
  "buildSources.linkBatchSuspended_one": "{count} suspenso",
  "buildSources.linkBatchSuspended_many": "{count} suspensos",
  "buildSources.linkBatchSuspended_other": "{count} suspensos",
  "buildSources.linkBatchFailedTitle_one":
    "Não foi possível vincular {count} serviço",
  "buildSources.linkBatchFailedTitle_many":
    "Não foi possível vincular {count} serviços",
  "buildSources.linkBatchFailedTitle_other":
    "Não foi possível vincular {count} serviços",
  "buildSources.manualBuild": "Build manual",
  "buildSources.buildLatestCommit": "Fazer build do último commit",
  "buildSources.buildSpecificCommit": "Fazer build de um commit específico",
  "buildSources.clearCacheAndBuild": "Limpar cache de build e fazer build",
  "buildSources.buildCommitDescription":
    "Escolha um commit de qualquer branch. Depois escolha os serviços vinculados em que ele será implantado.",
  "buildSources.buildCommitClearCache": "Limpar cache de build",
  "buildSources.buildNext": "Próximo",
  "buildSources.buildBack": "Voltar",
  "buildSources.buildCommitServicesDescription":
    "O bex faz o build do commit {commit} de {name} uma vez e depois o implanta em cada serviço que você selecionar.",
  "buildSources.clearCacheServicesDescription":
    "O bex limpa o cache de build, faz o build do último commit de {name} uma vez e depois o implanta em cada serviço que você selecionar.",
  "buildSources.buildAndDeploySubmit_one":
    "Fazer build e implantar em {count} serviço",
  "buildSources.buildAndDeploySubmit_many":
    "Fazer build e implantar em {count} de serviços",
  "buildSources.buildAndDeploySubmit_other":
    "Fazer build e implantar em {count} serviços",
  "buildSources.buildCommitSubmit": "Fazer build do commit",
  "buildSources.buildSubmit": "Fazer build",
  "buildSources.buildSubmittingBuild": "Iniciando build",
  "buildSources.commitsTitle": "Commits",
  "buildSources.commitsSearchPlaceholder": "Pesquisar commits…",
  "buildSources.commitsLoading": "Carregando commits",
  "buildSources.commitsLoadErrorTitle": "Não foi possível carregar os commits",
  "buildSources.commitsLoadErrorBody": "Algo deu errado. Tente novamente.",
  "buildSources.commitsProviderErrorBody":
    "Não foi possível buscar os commits de {branch} no seu provedor Git. Tente novamente.",
  "buildSources.commitsEmptyTitle": "Nenhum commit encontrado",
  "buildSources.commitsEmptyBody":
    "Os commits recentes de {branch} aparecerão aqui.",
  "buildSources.linkedTitle": "Serviços vinculados",
  "buildSources.linkedSearchPlaceholder": "Pesquisar serviços…",
  "buildSources.linkedColService": "Serviço",
  "buildSources.linkedColTrigger": "Gatilho",
  "buildSources.linkedColDeployed": "Implantado",
  "buildSources.linkedEmptyTitle": "Nenhum serviço vinculado",
  "buildSources.linkedEmptyBody":
    "Os serviços que implantarem este build aparecerão aqui.",
  "buildSources.linkedTriggerManual": "Manual",
  "buildSources.linkedTriggerAutoDeploy": "Deploy automático",
  "buildSources.linkedTriggerApi": "API",
  "buildSources.linkedTriggerDeployHook": "Deploy Hook",
  "buildSources.linkedTriggerFirstDeploy": "Primeira implantação",
  "buildSources.linkedTriggerRollback": "Rollback",
  "buildSources.linkedTriggerEnvUpdated": "Ambiente atualizado",
  "buildSources.linkedTriggerConfigUpdated": "Configuração atualizada",
  "buildSources.linkedTriggerMaintenance": "Manutenção",
  "buildSources.linkedTriggerBlueprint": "Blueprint",
  "buildSources.linkedTriggerResumed": "Retomado",
  "buildSources.deployNoBuilds":
    "Esta fonte de build não tem builds para implantar.",
  "buildSources.deployLatestInProgress":
    "O build mais recente ainda está em andamento.",
  "buildSources.deployLatestUnavailable":
    "O build mais recente não pode ser implantado. Em vez disso, implante um build específico.",
  "buildSources.deployBuildToServiceBody":
    "Implante um build específico em {name}.",
  "buildSources.deployingBuildToast": "Implantando o build em {name}.",
  "buildSources.deployingBuildView": "Ver implantação",
};

export default ptBuildSources;

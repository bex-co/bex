const ptEnvironments: Record<string, string> = {
  "environments.heading": "Ambientes",
  "environments.selectorLabel": "Ambiente selecionado",
  "environments.newButton": "Novo ambiente",
  "environments.emptyBody":
    "Nenhum ambiente ainda. Crie um (ex.: staging ou production) para agrupar os recursos deste projeto.",
  "environments.errorBody":
    "Algo deu errado ao carregar os ambientes. Tente novamente em instantes.",
  "environments.refreshErrorBody":
    "Não foi possível atualizar os ambientes. Exibindo os últimos dados carregados.",
  "environments.resourceCount_one": "{count} recurso",
  "environments.resourceCount_many": "{count} de recursos",
  "environments.resourceCount_other": "{count} recursos",
  "environments.moreActions": "Mais ações",
  "environments.cardEmpty": "Nenhum recurso neste ambiente ainda.",
  "environments.createTitle": "Novo ambiente",
  "environments.createDescription":
    "Agrupe um subconjunto dos recursos deste projeto sob um nome, como staging ou production.",
  "environments.fieldName": "Nome",
  "environments.fieldNamePlaceholder": "staging",
  "environments.cancel": "Cancelar",
  "environments.createSubmit": "Criar ambiente",
  "environments.createSuccess": "Ambiente “{name}” criado.",
  "environments.createRefreshFailed":
    "Ambiente “{name}” criado, mas não foi possível atualizar a lista. Tente novamente ou recarregue para vê-lo.",
  "environments.createError": "Falha ao criar o ambiente “{name}”.",
  "environments.deleteSuccess": "Ambiente {name} excluído com sucesso.",
  "environments.deleteRefreshFailed":
    "Ambiente “{name}” excluído, mas não foi possível atualizar a lista. Tente novamente ou recarregue para atualizá-la.",
  "environments.moveServicesTitle": "Mover serviços",
  "environments.moveServicesDescription":
    "Mover os seguintes serviços para o meu ambiente {environment}.",
  "environments.moveServicesLabel": "Serviços",
  "environments.moveServicesSearch": "Buscar serviços para mover…",
  "environments.moveServicesUngroupedHeading": "Serviços não agrupados",
  "environments.moveServicesFrom": "De {project} / {environment}",
  "environments.moveServicesUngrouped": "Não agrupado",
  "environments.moveServicesNone": "Nenhum serviço disponível",
  "environments.moveServicesNoMatch": "Nenhum serviço corresponde a “{query}”",
  "environments.moveServicesRemove": "Remover {name}",
  "environments.moveServicesUnavailable":
    "Alguns recursos não puderam ser carregados, então não podem ser movidos agora.",
  "environments.moveServicesSubmit": "Mover serviço",
  "environments.moveServicesSubmitCount_one": "Mover {count} serviço",
  "environments.moveServicesSubmitCount_other": "Mover {count} serviços",
  "environments.moveServicesSubmitCount_many": "Mover {count} de serviços",
  "environments.moveErrorTitle": "Ocorreu um erro.",
  "environments.moveError": "Erro: {message}",
  "environments.moveRefused": "{name}: {reason}",
  "environments.moveFailed_one":
    "Não foi possível mover o serviço. Tente novamente daqui a pouco. Desculpe!",
  "environments.moveFailed_other":
    "Não foi possível mover os serviços. Tente novamente daqui a pouco. Desculpe!",
  "environments.moveFailed_many":
    "Não foi possível mover os serviços. Tente novamente daqui a pouco. Desculpe!",
  "environments.moveNeedsAdmin":
    "Somente um administrador pode tirá-lo de {environment}.",
  "environments.moveRefreshFailed":
    "Não foi possível atualizar onde os serviços estão agora. Tente novamente ou recarregue antes de movê-los de novo.",
  "environments.movedServiceInto":
    "{name} foi movido para o ambiente {environment} de {project}.",
  "environments.movedServicesInto_one":
    "{count} serviço foi movido para o ambiente {environment} de {project}.",
  "environments.movedServicesInto_other":
    "{count} serviços foram movidos para o ambiente {environment} de {project}.",
  "environments.movedServicesInto_many":
    "{count} de serviços foram movidos para o ambiente {environment} de {project}.",
  "environments.movedServiceOut": "{name} foi tirado de {project}.",
  "environments.movedServicesOut_one":
    "{count} serviço foi tirado de {project}.",
  "environments.movedServicesOut_other":
    "{count} serviços foram tirados de {project}.",
  "environments.movedServicesOut_many":
    "{count} de serviços foram tirados de {project}.",
  "environments.settingsAction": "Todas as configurações",
  "environments.protectedBadge": "Protegido",
  "environments.ipAllowListLabel": "Restrições de IP de entrada",
  "environments.ipAllowListHint":
    "Somente os intervalos CIDR listados podem acessar os serviços públicos, Static Sites e datastores deste ambiente. Uma origem também precisa passar pelas regras de IP de cada recurso.",
  "environments.ipAllowListOpen":
    "Nenhuma regra — os membros públicos deste ambiente vão NEGAR todo o tráfego. Adicione 0.0.0.0/0 e ::/0 para permitir tudo.",
  "environments.ipAllowListRemove": "Remover {cidr}",
  "environments.ipAllowListRuleCIDR": "Bloco CIDR da regra {number}",
  "environments.ipAllowListRuleDescription": "Descrição da regra {number}",
  "environments.ipAllowListNewCIDR": "Novo bloco CIDR",
  "environments.ipAllowListNewDescription": "Descrição da nova regra",
  "environments.ipAllowListDescriptionPlaceholder": "Descrição (opcional)",
  "environments.ipAllowListScalePlanOnly":
    "As regras de IP de entrada para ambientes exigem o plano Scale ou superior. As regras já definidas continuam sendo aplicadas e podem ser redefinidas.",
  "environments.ipAllowListResetAllowAll": "Redefinir para permitir tudo",
  "environments.ipAllowListInvalid":
    "Informe blocos CIDR IPv4 ou IPv6 válidos e únicos.",
  "environments.ipAllowListAdd": "Adicionar origem",
  "environments.resourceCountLoading": "Contando…",
  "environments.resourceCountUnknown": "Contagem indisponível",
  "environments.resourcesUnavailable":
    "Alguns recursos não puderam ser carregados, então este ambiente pode estar incompleto ou desatualizado.",
  "environments.resourcesLoading": "Carregando recursos…",
  "environments.assignmentTitle": "Projeto",
  "environments.assignmentProject": "Projeto",
  "environments.assignmentProjectNone": "Nenhum projeto",
  "environments.assignmentEnvironment": "Ambiente",
  "environments.assignmentEnvironmentNone": "Nenhum ambiente",
  "environments.assignmentSelectedLoading": "Carregando…",
  "environments.assignmentSelectedUnavailable":
    "Selecionado (nome indisponível)",
  "environments.assignmentReadError":
    "Não foi possível carregar os projetos ou ambientes. Tente novamente; qualquer seleção que você fez é mantida.",
  "environments.assignmentHint":
    "Ao criar um recurso, selecionar um projeto filtra os ambientes dele. Escolha um ambiente para adicionar o recurso a esse projeto. Deixar Nenhum ambiente selecionado cria o recurso fora de qualquer projeto. Se o projeto ainda não tem ambiente, crie um primeiro na página do projeto.",
  "environments.protectedPlacementAdminOnly":
    "Somente um administrador pode criar recursos em um ambiente protegido ou movê-los para dentro ou para fora dele.",
  "environments.moveLinkedEnvGroups":
    "Não é possível mover um serviço com grupos de ambiente vinculados. Considere criar um novo serviço em vez disso.",
  "environments.envGroupMoveLinkedServices":
    "Não é possível mover o grupo de ambiente porque ele tem serviços vinculados neste ambiente. Considere clonar o grupo de ambiente para o ambiente em vez disso.",
  "environments.protectedOptionAdminOnly":
    "{environment} (somente administradores)",
  "environments.assignmentDescription":
    "Adicione-o a um projeto e a um ambiente quando for criado.",
  "environments.assignmentNoEnvironments":
    "Este projeto ainda não tem ambientes. Crie um primeiro na página do projeto.",
  "environments.assignmentPickEnvironment":
    "Escolha um ambiente para adicionar o recurso a este projeto. Com “Nenhum ambiente”, ele é criado fora de qualquer projeto.",
  "environments.assignmentEnvironmentPickProject":
    "Escolha um projeto primeiro",
  "environments.protectedDescription": "Ambiente protegido",
  "environments.emptyTitle": "{name} está vazio",
  "environments.emptyBodyCreate":
    "Comece seu ambiente criando um novo serviço.",
  "environments.emptyBodyCreateOrMove":
    "Comece seu ambiente criando um novo serviço ou movendo um existente.",
  "environments.createNewService": "Criar novo serviço",
  "environments.moveExistingServices": "Mover serviços existentes",
  "environments.noEnvGroups": "Este ambiente não tem grupos de ambiente.",
  "environments.settingsPageTitle": "Configurações do ambiente",
  "environments.settingsNavigation": "Seções das configurações do ambiente",
  "environments.settingsEdit": "Editar",
  "environments.settingsCardSave": "Salvar",
  "environments.settingsUpdateError":
    "Ocorreu um erro ao atualizar o ambiente. Tente novamente.",
  "environments.nameCardTitle": "Nome",
  "environments.nameCardDescription": "Um nome exclusivo para o seu ambiente",
  "environments.nameFieldLabel": "Nome do ambiente",
  "environments.nameRequired": "O nome do ambiente é obrigatório",
  "environments.nameInUse":
    "O nome já está em uso por outro ambiente neste projeto",
  "environments.permissionsCardTitle": "Permissões",
  "environments.permissionsDefaultBody":
    "Por padrão, todos os membros da equipe podem excluir e suspender recursos, mover serviços e gerenciar a rede dos bancos de dados.",
  "environments.permissionsProtectedBody":
    "Se marcado como {protectedEnvironment}, somente administradores podem excluir e suspender recursos, mover serviços e gerenciar a rede dos bancos de dados.",
  "environments.permissionsProtectedLink": "ambiente protegido",
  "environments.permissionsLegend": "Permissões do ambiente",
  "environments.permissionsDefault": "Padrão",
  "environments.permissionsDefaultHint": "Para staging e desenvolvimento",
  "environments.permissionsProtected": "Protegido",
  "environments.permissionsProtectedHint": "Ideal para produção",
  "environments.removeRestrictionsTitle": "Remover restrições",
  "environments.removeProtectionBody":
    "Remover as restrições do ambiente {name} permitirá que todos os membros da equipe executem ações destrutivas. Tem certeza de que deseja fazer isso?",
  "environments.removeRestrictionsConfirm": "Sim, remover restrições",
  "environments.connectionsNavLabel": "Conexões",
  "environments.connectionsCardTitle": "Conexões entre ambientes",
  "environments.connectionsBody":
    "Impeça que o tráfego da rede privada cruze o limite do ambiente, mantendo permitido o tráfego entre os serviços deste ambiente.",
  "environments.connectionsBodyOutside":
    "Os serviços deste ambiente não poderão se comunicar com serviços do bex fora dele.",
  "environments.connectionsLegend": "Conexões entre ambientes",
  "environments.connectionsAllowed": "Permitidas",
  "environments.connectionsAllowedHint": "Padrão para novos ambientes",
  "environments.connectionsBlocked": "Bloqueadas",
  "environments.connectionsBlockedHint":
    "Recomendado para ambientes de produção",
  "environments.connectionsPaywall":
    "Bloqueie conexões entre ambientes fazendo upgrade para o plano {plan}.",
  "environments.permissionsPaywall":
    "Ambientes protegidos e colaboração em equipe estão disponíveis no plano {plan}.",
  "environments.upgrade": "Fazer upgrade",
  "environments.isolateTitle": "Restringir conexões",
  "environments.isolateDescription":
    "Confirme que deseja isolar as conexões de {environment}",
  "environments.isolateRestrictBody":
    "Bloqueie o tráfego da rede privada de e para seus serviços do bex fora deste ambiente. Isso pode interromper serviços que dependem de tráfego entre ambientes.",
  "environments.isolateRestrictRestart":
    "As conexões de rede já abertas não serão afetadas. Reinicie os serviços deste ambiente para garantir que todas as conexões existentes sejam encerradas.",
  "environments.isolateRemoveBody":
    "O tráfego da rede privada de e para seus serviços do bex fora deste ambiente deixará de ser bloqueado.",
  "environments.isolateQuestion": "Tem certeza de que deseja fazer isso?",
  "environments.isolationBlockedToast":
    "Conexões entre ambientes bloqueadas para {name}.",
  "environments.isolationAllowedToast":
    "Conexões entre ambientes permitidas para {name}.",
  "environments.menuBlockConnections": "Bloquear conexões entre ambientes",
  "environments.menuBlockConnectionsHint":
    "Impeça que o tráfego da rede privada cruze o limite do ambiente.",
  "environments.menuUpgradeToUnlock": "{upgrade} para desbloquear este recurso",
  "environments.envGroupsCardTitle": "Grupos de ambiente",
  "environments.envGroupsNew": "Novo grupo de ambiente",
  "environments.envGroupsSearch": "Pesquisar grupos de ambiente",
  "environments.envGroupsNone": "Nenhum grupo de ambiente encontrado",
  "environments.networkingCardTitle": "Rede",
  "environments.ipAllowListMoveUp": "Mover {cidr} para cima",
  "environments.ipAllowListMoveDown": "Mover {cidr} para baixo",
  "environments.ipAllowListAllowsAll": "Aberto a todos os IPs de origem",
  "environments.ipAllowListSaved": "Regras de IP de entrada de {name} salvas.",
  "environments.deleteCardTitle": "Excluir ambiente",
  "environments.deleteCardDescription":
    "Este ambiente, incluindo seus serviços, será excluído permanentemente. Esta ação não pode ser desfeita.",
  "environments.deleteLastEnvironment":
    "Este ambiente não pode ser excluído, pois os projetos exigem pelo menos um ambiente. Considere excluir o {project} em vez disso.",
  "environments.deleteLastEnvironmentProject": "projeto",
  "environments.deleteButton": "Excluir ambiente",
  "environments.deleteDialogBody":
    "Este ambiente será excluído permanentemente, junto com todos os seus serviços. Para manter algum serviço, mova-o para fora do ambiente primeiro.",
  "environments.deleteDialogEnvGroupsKept":
    "Os grupos de ambiente dele são mantidos, mas ficam sem atribuição: deixam de pertencer a este ambiente ou projeto e permanecem em Grupos de ambiente.",
  "environments.deleteFailed":
    "Não foi possível excluir o ambiente. Tente novamente daqui a pouco. Desculpe!",
  "environments.deleteLastEnvironmentRefused":
    "Não é possível excluir o último ambiente de um projeto. Você ainda pode excluir o projeto inteiro.",
  "environments.deleteDefaultSandboxGroupRefused":
    "Este ambiente contém o grupo de sandbox padrão. Primeiro, torne outro grupo o padrão.",
  "environments.deleteCardDenied": "Exclusão do ambiente",
  "environments.protectedDeleteAdminOnly":
    "Somente um administrador pode excluir um ambiente protegido ou um com isolamento de rede ou regras de IP de entrada.",
  "environments.newMenuTrigger": "Novo",
  "environments.newMenuCreateNew": "Criar novo",
  "environments.newMenuEnvGroup": "Grupo de ambiente",
  "environments.serviceLimitTitle": "Crie mais serviços com um plano Pro",
  "environments.serviceLimitBody":
    "Faça upgrade para criar serviços ilimitados e ter todos os recursos do plano Pro.",
  "environments.noEnvGroupsBody":
    "Grupos de ambiente são coleções de variáveis de ambiente e arquivos secretos que você pode compartilhar entre vários serviços dentro de {name}.",
  "environments.chooserTitle": "Criar um novo {type}",
  "environments.chooserTypeService": "serviço",
  "environments.chooserDescription":
    "Selecione o tipo de serviço que você quer criar",
  "environments.chooserPageTitle": "Adicionar novo serviço",
  "environments.chooserCard.static_site.title": "Static Sites",
  "environments.chooserCard.static_site.description":
    "Conteúdo estático servido por uma CDN global. Ideal para frontends, blogs e sites de conteúdo.",
  "environments.chooserCard.web_service.title": "Web Services",
  "environments.chooserCard.web_service.description":
    "Aplicativo web dinâmico. Ideal para aplicativos full-stack, servidores de API e backends móveis.",
  "environments.chooserCard.private_service.title": "Private Services",
  "environments.chooserCard.private_service.description":
    "Aplicativo web hospedado em uma rede privada, acessível apenas pelos seus outros serviços da bex.",
  "environments.chooserCard.background_worker.title": "Background Workers",
  "environments.chooserCard.background_worker.description":
    "Serviços de longa duração que processam tarefas assíncronas, geralmente de uma fila de jobs.",
  "environments.chooserCard.background_worker.link": "Novo Worker",
  "environments.chooserCard.background_worker.type": "Worker",
  "environments.chooserCard.cron_job.title": "Cron Jobs",
  "environments.chooserCard.cron_job.description":
    "Tarefas de curta duração que são executadas em um agendamento periódico.",
  "environments.chooserCard.postgres.title": "Postgres",
  "environments.chooserCard.postgres.description":
    "Armazenamento de dados relacional. Oferece recuperação pontual, réplicas de leitura e alta disponibilidade.",
  "environments.chooserCard.keyvalue.title": "Key Value",
  "environments.chooserCard.keyvalue.description":
    "Armazenamento gerenciado compatível com Redis®. Ideal como cache compartilhado, broker de mensagens ou fila de jobs.",
  "environments.chooserCard.keyvalue.link": "Novo Key Value Instance",
  "environments.chooserCard.keyvalue.type": "Key Value Instance",
  "environments.chooserCard.sandbox-group.title": "Grupo de sandbox",
  "environments.chooserCard.sandbox-group.description":
    "Ambientes de computação isolados e efêmeros para executar código não confiável.",
  "environments.movedServiceUngrouped": "{name} foi movido para sem grupo.",
  "environments.movedServicesUngrouped_one":
    "{count} serviço foi movido para sem grupo.",
  "environments.movedServicesUngrouped_many":
    "{count} serviços foram movidos para sem grupo.",
  "environments.movedServicesUngrouped_other":
    "{count} serviços foram movidos para sem grupo.",
  "environments.movedServiceIntoNewProject":
    "{name} foi movido para um novo projeto, {project}.",
  "environments.movedServicesIntoNewProject_one":
    "{count} serviço foi movido para um novo projeto, {project}.",
  "environments.movedServicesIntoNewProject_many":
    "{count} serviços foram movidos para um novo projeto, {project}.",
  "environments.movedServicesIntoNewProject_other":
    "{count} serviços foram movidos para um novo projeto, {project}.",
  "environments.movedServiceIntoNewEnvironment":
    "{name} foi movido para um novo ambiente, {environment}.",
  "environments.movedServicesIntoNewEnvironment_one":
    "{count} serviço foi movido para um novo ambiente, {environment}.",
  "environments.movedServicesIntoNewEnvironment_many":
    "{count} serviços foram movidos para um novo ambiente, {environment}.",
  "environments.movedServicesIntoNewEnvironment_other":
    "{count} serviços foram movidos para um novo ambiente, {environment}.",
};

export default ptEnvironments;

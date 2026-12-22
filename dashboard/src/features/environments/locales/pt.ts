import type { TranslationEntry } from "@/i18n";

const ptEnvironments: Record<string, TranslationEntry> = {
  "environments.heading": {
    message: "Ambientes",
    description: "Section heading above a project page's environments list",
  },
  "environments.selectorLabel": {
    message: "Ambiente selecionado",
    description:
      "Accessible label for the Project overview Environment selector",
  },
  "environments.newButton": {
    message: "Novo ambiente",
    description: "Button that opens the new-environment dialog",
  },
  "environments.emptyBody": {
    message:
      "Nenhum ambiente ainda. Crie um (ex.: staging ou production) para agrupar os recursos deste projeto.",
    description: "Empty state shown when a project has no environments",
  },
  "environments.errorBody": {
    message:
      "Algo deu errado ao carregar os ambientes. Tente novamente em instantes.",
    description: "Error state shown when the environments query fails",
  },
  "environments.refreshErrorBody": {
    message:
      "Não foi possível atualizar os ambientes. Exibindo os últimos dados carregados.",
    description:
      "Inline notice when a background refresh of environments fails while the previously loaded environments stay on screen",
  },
  "environments.resourceCount_one": {
    message: "{count} recurso",
    description:
      "Count of visible services+databases+key-value instances assigned to an environment, next to its name (singular)",
  },
  "environments.resourceCount_many": {
    message: "{count} de recursos",
    description:
      "Count of visible services+databases+key-value instances assigned to an environment, next to its name (plural)",
  },
  "environments.resourceCount_other": {
    message: "{count} recursos",
    description:
      "Count of visible services+databases+key-value instances assigned to an environment, next to its name (plural)",
  },
  "environments.moreActions": {
    message: "Mais ações",
    description:
      "Accessible label for an environment card's overflow (•••) menu",
  },
  "environments.cardEmpty": {
    message: "Nenhum recurso neste ambiente ainda.",
    description:
      "Shown inside an environment card when it has no assigned resources",
  },
  "environments.createTitle": {
    message: "Novo ambiente",
    description: "New-environment dialog title",
  },
  "environments.createDescription": {
    message:
      "Agrupe um subconjunto dos recursos deste projeto sob um nome, como staging ou production.",
    description: "New-environment dialog description",
  },
  "environments.fieldName": {
    message: "Nome",
    description: "New-environment dialog name field label",
  },
  "environments.fieldNamePlaceholder": {
    message: "staging",
    description: "New-environment dialog name field placeholder",
  },
  "environments.cancel": {
    message: "Cancelar",
    description: "Cancel button shared by the environment dialogs",
  },
  "environments.createSubmit": {
    message: "Criar ambiente",
    description: "New-environment dialog submit button",
  },
  "environments.createSuccess": {
    message: "Ambiente “{name}” criado.",
    description: "Toast shown after an environment is created",
  },
  "environments.createRefreshFailed": {
    message:
      "Ambiente “{name}” criado, mas não foi possível atualizar a lista. Tente novamente ou recarregue para vê-lo.",
    description:
      "Warning after the environment was created but re-reading the list failed; creation must not be retried or reported as failed (w4/231)",
  },
  "environments.createError": {
    message: "Falha ao criar o ambiente “{name}”.",
    description: "Toast shown when creating an environment fails",
  },
  "environments.deleteSuccess": {
    message: "Ambiente {name} excluído com sucesso.",
    description:
      "Toast shown after an environment is deleted (Render's words, w1/m683)",
  },
  "environments.deleteRefreshFailed": {
    message:
      "Ambiente “{name}” excluído, mas não foi possível atualizar a lista. Tente novamente ou recarregue para atualizá-la.",
    description:
      "Warning after the environment was deleted but re-reading the list failed; deletion must not be retried or reported as failed (w4/290)",
  },
  "environments.moveServicesTitle": {
    message: "Mover serviços",
    description: "Move Services modal title (Render's words, w1/m685)",
  },
  "environments.moveServicesDescription": {
    message: "Mover os seguintes serviços para o meu ambiente {environment}.",
    description:
      "Move Services modal description; {environment} = the environment's name as a chip that links to it",
  },
  "environments.moveServicesLabel": {
    message: "Serviços",
    description: "Move Services modal field label",
  },
  "environments.moveServicesSearch": {
    message: "Buscar serviços para mover…",
    description: "Placeholder of the Move Services modal's search",
  },
  "environments.moveServicesUngroupedHeading": {
    message: "Serviços não agrupados",
    description:
      "Move Services modal: heading over the resources that are in no project",
  },
  "environments.moveServicesFrom": {
    message: "De {project} / {environment}",
    description:
      "Tooltip of a resource chosen in the Move Services modal: where it is now",
  },
  "environments.moveServicesUngrouped": {
    message: "Não agrupado",
    description:
      "Tooltip of a resource chosen in the Move Services modal that is in no project",
  },
  "environments.moveServicesNone": {
    message: "Nenhum serviço disponível",
    description: "Move Services modal: nothing is left to choose",
  },
  "environments.moveServicesNoMatch": {
    message: "Nenhum serviço corresponde a “{query}”",
    description:
      "Move Services modal: the search matches nothing; {query} = the text searched for",
  },
  "environments.moveServicesRemove": {
    message: "Remover {name}",
    description:
      "Accessible name of the button that takes a chosen resource back out of the Move Services modal's field",
  },
  "environments.moveServicesUnavailable": {
    message:
      "Alguns recursos não puderam ser carregados, então não podem ser movidos agora.",
    description:
      "Move Services modal: a list it offers resources from failed to load; offers Try again",
  },
  "environments.moveServicesSubmit": {
    message: "Mover serviço",
    description: "Move Services modal button with none or one resource chosen",
  },
  "environments.moveServicesSubmitCount_one": {
    message: "Mover {count} serviço",
    description:
      "Move Services modal button with two or more resources chosen; {count} = how many",
  },
  "environments.moveServicesSubmitCount_other": {
    message: "Mover {count} serviços",
    description:
      "Move Services modal button with two or more resources chosen; {count} = how many",
  },
  "environments.moveServicesSubmitCount_many": {
    message: "Mover {count} de serviços",
    description:
      "Move Services modal button with two or more resources chosen; {count} = how many",
  },
  "environments.moveErrorTitle": {
    message: "Ocorreu um erro.",
    description: "Move Services modal: title of the error box",
  },
  "environments.moveError": {
    message: "Erro: {message}",
    description:
      "Move Services modal: why nothing could be moved, under the error box's title",
  },
  "environments.moveRefused": {
    message: "{name}: {reason}",
    description:
      "Move Services modal: one line per resource that did not move; {name} = the resource, {reason} = why",
  },
  "environments.moveFailed_one": {
    message:
      "Não foi possível mover o serviço. Tente novamente daqui a pouco. Desculpe!",
    description:
      "Why a move failed when bex-api gives no reason (Render's words); the plural is for several resources",
  },
  "environments.moveFailed_other": {
    message:
      "Não foi possível mover os serviços. Tente novamente daqui a pouco. Desculpe!",
    description:
      "Why a move failed when bex-api gives no reason (Render's words); the plural is for several resources",
  },
  "environments.moveFailed_many": {
    message:
      "Não foi possível mover os serviços. Tente novamente daqui a pouco. Desculpe!",
    description:
      "Why a move failed when bex-api gives no reason (Render's words); the plural is for several resources",
  },
  "environments.moveNeedsAdmin": {
    message: "Somente um administrador pode tirá-lo de {environment}.",
    description:
      "Why a resource could not move: the environment it is in is isolated or restricts inbound IPs, so an admin has to move it out",
  },
  "environments.moveRefreshFailed": {
    message:
      "Não foi possível atualizar onde os serviços estão agora. Tente novamente ou recarregue antes de movê-los de novo.",
    description:
      "Warning after a move whose result could not be read back; its action reads again, it never moves again",
  },
  "environments.movedServiceInto": {
    message: "{name} foi movido para o ambiente {environment} de {project}.",
    description:
      "Toast after one resource moved into an environment; {name} and {project} link to their pages",
  },
  "environments.movedServicesInto_one": {
    message:
      "{count} serviço foi movido para o ambiente {environment} de {project}.",
    description:
      "Toast after several resources moved into an environment; {project} links to its page",
  },
  "environments.movedServicesInto_other": {
    message:
      "{count} serviços foram movidos para o ambiente {environment} de {project}.",
    description:
      "Toast after several resources moved into an environment; {project} links to its page",
  },
  "environments.movedServicesInto_many": {
    message:
      "{count} de serviços foram movidos para o ambiente {environment} de {project}.",
    description:
      "Toast after several resources moved into an environment; {project} links to its page",
  },
  "environments.movedServiceOut": {
    message: "{name} foi tirado de {project}.",
    description:
      "Toast after one resource left its project; {name} and {project} link to their pages",
  },
  "environments.movedServicesOut_one": {
    message: "{count} serviço foi tirado de {project}.",
    description:
      "Toast after several resources left their project; {project} links to its page",
  },
  "environments.movedServicesOut_other": {
    message: "{count} serviços foram tirados de {project}.",
    description:
      "Toast after several resources left their project; {project} links to its page",
  },
  "environments.movedServicesOut_many": {
    message: "{count} de serviços foram tirados de {project}.",
    description:
      "Toast after several resources left their project; {project} links to its page",
  },
  "environments.settingsAction": {
    message: "Todas as configurações",
    description: "Environment overflow-menu action opening ACL settings",
  },
  "environments.protectedBadge": {
    message: "Protegido",
    description: "Badge shown beside a protected environment name",
  },
  "environments.ipAllowListLabel": {
    message: "Restrições de IP de entrada",
    description: "Environment inbound-IP allowlist heading",
  },
  "environments.ipAllowListHint": {
    message:
      "Somente os intervalos CIDR listados podem acessar os serviços públicos, Static Sites e datastores deste ambiente. Uma origem também precisa passar pelas regras de IP de cada recurso.",
    description: "Environment inbound-IP allowlist explanation",
  },
  "environments.ipAllowListOpen": {
    message:
      "Nenhuma regra — os membros públicos deste ambiente vão NEGAR todo o tráfego. Adicione 0.0.0.0/0 e ::/0 para permitir tudo.",
    description: "Empty environment inbound-IP allowlist state (deny-all)",
  },
  "environments.ipAllowListRemove": {
    message: "Remover {cidr}",
    description: "Accessible label for an inbound-IP rule remove button",
  },
  "environments.ipAllowListRuleCIDR": {
    message: "Bloco CIDR da regra {number}",
    description: "Accessible label for an existing inbound-IP rule CIDR",
  },
  "environments.ipAllowListRuleDescription": {
    message: "Descrição da regra {number}",
    description: "Accessible label for an existing inbound-IP rule description",
  },
  "environments.ipAllowListNewCIDR": {
    message: "Novo bloco CIDR",
    description: "Accessible label for a new inbound-IP rule CIDR",
  },
  "environments.ipAllowListNewDescription": {
    message: "Descrição da nova regra",
    description: "Accessible label for a new inbound-IP rule description",
  },
  "environments.ipAllowListDescriptionPlaceholder": {
    message: "Descrição (opcional)",
    description: "Placeholder for an inbound-IP rule description",
  },
  "environments.ipAllowListScalePlanOnly": {
    message:
      "As regras de IP de entrada para ambientes exigem o plano Scale ou superior. As regras já definidas continuam sendo aplicadas e podem ser redefinidas.",
    description:
      "Hint replacing the editable IP rules below the Scale plan (w8/m137)",
  },
  "environments.ipAllowListResetAllowAll": {
    message: "Redefinir para permitir tudo",
    description:
      "Button resetting an environment's inbound IP rules to allow-all below the Scale plan (w8/m137)",
  },
  "environments.ipAllowListInvalid": {
    message: "Informe blocos CIDR IPv4 ou IPv6 válidos e únicos.",
    description:
      "Inline validation when an environment allow list block is not a unique, valid CIDR",
  },
  "environments.ipAllowListAdd": {
    message: "Adicionar origem",
    description: "Button adding an inbound-IP CIDR rule",
  },
  "environments.resourceCountLoading": {
    message: "Contando…",
    description:
      "Environment card header while its resource lists are still loading, instead of a count",
  },
  "environments.resourceCountUnknown": {
    message: "Contagem indisponível",
    description:
      "Environment card header when a resource list has not answered, instead of a count",
  },
  "environments.resourcesUnavailable": {
    message:
      "Alguns recursos não puderam ser carregados, então este ambiente pode estar incompleto ou desatualizado.",
    description:
      "Inline alert on a Project environment card when a resource list failed to load; offers Try again",
  },
  "environments.resourcesLoading": {
    message: "Carregando recursos…",
    description:
      "Environment card line while its resource lists are still loading, instead of the empty message",
  },
  "environments.assignmentTitle": {
    message: "Projeto",
    description: "Shared create-form Project/Environment selector heading",
  },
  "environments.assignmentProject": {
    message: "Projeto",
    description: "Accessible label for a create-form Project selector",
  },
  "environments.assignmentProjectNone": {
    message: "Nenhum projeto",
    description: "Unassigned Project selector option",
  },
  "environments.assignmentEnvironment": {
    message: "Ambiente",
    description: "Accessible label for a create-form Environment selector",
  },
  "environments.assignmentEnvironmentNone": {
    message: "Nenhum ambiente",
    description: "Unassigned Environment selector option",
  },
  "environments.assignmentSelectedLoading": {
    message: "Carregando…",
    description:
      "Label for a kept Project/Environment selection while its list is still loading",
  },
  "environments.assignmentSelectedUnavailable": {
    message: "Selecionado (nome indisponível)",
    description:
      "Label for a kept Project/Environment selection whose list failed to load",
  },
  "environments.assignmentReadError": {
    message:
      "Não foi possível carregar os projetos ou ambientes. Tente novamente; qualquer seleção que você fez é mantida.",
    description:
      "Inline alert when the create form's Project or Environment list fails to load; the selection is kept",
  },
  "environments.assignmentHint": {
    message:
      "Ao criar um recurso, selecionar um projeto filtra os ambientes dele. Escolha um ambiente para adicionar o recurso a esse projeto. Deixar Nenhum ambiente selecionado cria o recurso fora de qualquer projeto. Se o projeto ainda não tem ambiente, crie um primeiro na página do projeto.",
    description: "Shared create-form Environment-assignment hint",
  },
  "environments.protectedPlacementAdminOnly": {
    message:
      "Somente um administrador pode criar recursos em um ambiente protegido ou movê-los para dentro ou para fora dele.",
    description:
      "Why a create or move control that targets (or leaves) a protected environment is disabled for a non-admin, and the message for the same server refusal (w3/m281)",
  },
  "environments.moveLinkedEnvGroups": {
    message:
      "Não é possível mover um serviço com grupos de ambiente vinculados. Considere criar um novo serviço em vez disso.",
    description:
      "Render's words for bex-api's refusal to move a service out of an environment while an env group there links it (SERVICE_MOVE_LINKED_ENV_GROUPS, w1/191)",
  },
  "environments.envGroupMoveLinkedServices": {
    message:
      "Não é possível mover o grupo de ambiente porque ele tem serviços vinculados neste ambiente. Considere clonar o grupo de ambiente para o ambiente em vez disso.",
    description:
      "Render's words for bex-api's refusal to move an env group out of its environment while a service there links it (ENV_GROUP_MOVE_LINKED_SERVICES, w1/191)",
  },
  "environments.protectedOptionAdminOnly": {
    message: "{environment} (somente administradores)",
    description:
      "A protected environment in a create or move picker that a non-admin cannot choose ({environment} = its name)",
  },
  "environments.assignmentDescription": {
    message: "Adicione-o a um projeto e a um ambiente quando for criado.",
    description: "Shared create-form Project row description",
  },
  "environments.assignmentNoEnvironments": {
    message:
      "Este projeto ainda não tem ambientes. Crie um primeiro na página do projeto.",
    description:
      "Shared create-form note when the chosen Project has no Environment to add the resource to",
  },
  "environments.assignmentPickEnvironment": {
    message:
      "Escolha um ambiente para adicionar o recurso a este projeto. Com “Nenhum ambiente”, ele é criado fora de qualquer projeto.",
    description:
      "Shared create-form note when a Project is chosen but No environment is: only an Environment adds the resource to the Project",
  },
  "environments.assignmentEnvironmentPickProject": {
    message: "Escolha um projeto primeiro",
    description:
      "Shared create-form Environment select while no Project is chosen (it is disabled until one is)",
  },
  "environments.protectedDescription": {
    message: "Ambiente protegido",
    description:
      "Line under a protected environment's section heading on the project page (Render's words, w1/m682); also the title of the Web Shell's permission block in a protected environment (w1/253)",
  },
  "environments.emptyTitle": {
    message: "{name} está vazio",
    description:
      "Heading of an environment section with no services, Postgres or Key Value; {name} is the environment (Render's words, w1/m682)",
  },
  "environments.emptyBodyCreate": {
    message: "Comece seu ambiente criando um novo serviço.",
    description:
      "An empty environment's sentence when the workspace has nothing to move into it (Render's words, w1/m682)",
  },
  "environments.emptyBodyCreateOrMove": {
    message:
      "Comece seu ambiente criando um novo serviço ou movendo um existente.",
    description:
      "An empty environment's sentence when the workspace has resources that could move into it (Render's words, w1/m682)",
  },
  "environments.createNewService": {
    message: "Criar novo serviço",
    description:
      "An empty environment's button to the create flow with the project and environment chosen (Render's words, w1/m682)",
  },
  "environments.moveExistingServices": {
    message: "Mover serviços existentes",
    description:
      "An empty environment's button that moves existing resources into it (Render's words, w1/m682)",
  },
  "environments.noEnvGroups": {
    message: "Este ambiente não tem grupos de ambiente.",
    description:
      "An environment section's Env Groups view when the environment has none (Render's words, w1/m682)",
  },
  "environments.settingsPageTitle": {
    message: "Configurações do ambiente",
    description:
      "Heading of an environment's settings page, /project/<id>/environment/<envId>/settings (Render's words, w1/m683)",
  },
  "environments.settingsNavigation": {
    message: "Seções das configurações do ambiente",
    description:
      "Accessible name of the environment settings page's section navigation (w1/m683)",
  },
  "environments.settingsEdit": {
    message: "Editar",
    description:
      "Button on an environment settings card that makes its field editable (Render's words, w1/m683)",
  },
  "environments.settingsCardSave": {
    message: "Salvar",
    description:
      "Button that saves an environment settings card's change (Render's words, w1/m683)",
  },
  "environments.settingsUpdateError": {
    message: "Ocorreu um erro ao atualizar o ambiente. Tente novamente.",
    description:
      "Inline error on an environment settings card when the save failed for a reason the server did not name (Render's words, w1/m683)",
  },
  "environments.nameCardTitle": {
    message: "Nome",
    description:
      "Title of the environment settings page's Name card, and its navigation entry (Render's words, w1/m683)",
  },
  "environments.nameCardDescription": {
    message: "Um nome exclusivo para o seu ambiente",
    description:
      "Description of the environment settings page's Name card (Render's words, w1/m683)",
  },
  "environments.nameFieldLabel": {
    message: "Nome do ambiente",
    description:
      "Accessible label of the Name card's field (Render's words, w1/m683)",
  },
  "environments.nameRequired": {
    message: "O nome do ambiente é obrigatório",
    description:
      "Error under the Name card's field when it is saved empty (Render's words, w1/m683)",
  },
  "environments.nameInUse": {
    message: "O nome já está em uso por outro ambiente neste projeto",
    description:
      "Error under the Name card's field when another environment of the project has the name (Render's words, w1/m683)",
  },
  "environments.permissionsCardTitle": {
    message: "Permissões",
    description:
      "Title of the environment settings page's Permissions card, and its navigation entry (Render's words, w1/m683)",
  },
  "environments.permissionsDefaultBody": {
    message:
      "Por padrão, todos os membros da equipe podem excluir e suspender recursos, mover serviços e gerenciar a rede dos bancos de dados.",
    description:
      "First paragraph of the Permissions card (Render's words, w1/m683)",
  },
  "environments.permissionsProtectedBody": {
    message:
      "Se marcado como {protectedEnvironment}, somente administradores podem excluir e suspender recursos, mover serviços e gerenciar a rede dos bancos de dados.",
    description:
      "Second paragraph of the Permissions card; {protectedEnvironment} is a link whose text is environments.permissionsProtectedLink (Render's words, w1/m683)",
  },
  "environments.permissionsProtectedLink": {
    message: "ambiente protegido",
    description:
      "Link text inside environments.permissionsProtectedBody, to the projects and environments docs (Render's words, w1/m683)",
  },
  "environments.permissionsLegend": {
    message: "Permissões do ambiente",
    description:
      "Accessible name of the Permissions card's Default / Protected choice (Render's words, w1/m683)",
  },
  "environments.permissionsDefault": {
    message: "Padrão",
    description:
      "The Permissions card's option for an unprotected environment (Render's words, w1/m683)",
  },
  "environments.permissionsDefaultHint": {
    message: "Para staging e desenvolvimento",
    description:
      "Line under the Permissions card's Default option (Render's words, w1/m683)",
  },
  "environments.permissionsProtected": {
    message: "Protegido",
    description:
      "The Permissions card's option for a protected environment (Render's words, w1/m683)",
  },
  "environments.permissionsProtectedHint": {
    message: "Ideal para produção",
    description:
      "Line under the Permissions card's Protected option (Render's words, w1/m683)",
  },
  "environments.removeRestrictionsTitle": {
    message: "Remover restrições",
    description:
      "Title of the dialog that confirms unprotecting an environment, or allowing its cross-environment connections again (Render's words, w1/m683)",
  },
  "environments.removeProtectionBody": {
    message:
      "Remover as restrições do ambiente {name} permitirá que todos os membros da equipe executem ações destrutivas. Tem certeza de que deseja fazer isso?",
    description:
      "Body of the dialog that confirms unprotecting an environment; {name} is the environment (Render's words, w1/m683)",
  },
  "environments.removeRestrictionsConfirm": {
    message: "Sim, remover restrições",
    description:
      "Confirm button that unprotects an environment, or allows its cross-environment connections again (Render's words, w1/m683)",
  },
  "environments.connectionsNavLabel": {
    message: "Conexões",
    description:
      "Navigation entry of the environment settings page's Cross-Environment Connections card (Render's words, w1/m683)",
  },
  "environments.connectionsCardTitle": {
    message: "Conexões entre ambientes",
    description:
      "Title of the environment settings page's connections card (Render's words, w1/m683)",
  },
  "environments.connectionsBody": {
    message:
      "Impeça que o tráfego da rede privada cruze o limite do ambiente, mantendo permitido o tráfego entre os serviços deste ambiente.",
    description:
      "First paragraph of the Cross-Environment Connections card (Render's words, w1/m683)",
  },
  "environments.connectionsBodyOutside": {
    message:
      "Os serviços deste ambiente não poderão se comunicar com serviços do bex fora dele.",
    description:
      "Second paragraph of the Cross-Environment Connections card (Render's words, with bex for Render, w1/m683)",
  },
  "environments.connectionsLegend": {
    message: "Conexões entre ambientes",
    description:
      "Accessible name of the Cross-Environment Connections card's Allowed / Blocked choice (w1/m683)",
  },
  "environments.connectionsAllowed": {
    message: "Permitidas",
    description:
      "The Cross-Environment Connections card's option for an environment whose private traffic may cross its boundary (Render's words, w1/m683)",
  },
  "environments.connectionsAllowedHint": {
    message: "Padrão para novos ambientes",
    description:
      "Line under the Cross-Environment Connections card's Allowed option (Render's words, w1/m683)",
  },
  "environments.connectionsBlocked": {
    message: "Bloqueadas",
    description:
      "The Cross-Environment Connections card's option for an isolated environment (Render's words, w1/m683)",
  },
  "environments.connectionsBlockedHint": {
    message: "Recomendado para ambientes de produção",
    description:
      "Line under the Cross-Environment Connections card's Blocked option (Render's words, w1/m683)",
  },
  "environments.connectionsPaywall": {
    message:
      "Bloqueie conexões entre ambientes fazendo upgrade para o plano {plan}.",
    description:
      "Notice on the Cross-Environment Connections card below Pro; {plan} is the Pro plan's name (Render's words, w1/m683)",
  },
  "environments.permissionsPaywall": {
    message:
      "Ambientes protegidos e colaboração em equipe estão disponíveis no plano {plan}.",
    description:
      "Notice on the Permissions card below Pro, unless the environment is already protected; {plan} is the Pro plan's name (Render's words, w41/m3)",
  },
  "environments.upgrade": {
    message: "Fazer upgrade",
    description:
      "Button or link that opens Render's plan page from an environment's plan gate (Render's words, w1/m683, w3/m708)",
  },
  "environments.isolateTitle": {
    message: "Restringir conexões",
    description:
      "Title of the dialog that confirms blocking an environment's cross-environment connections, and its confirm button (Render's words, w1/m683)",
  },
  "environments.isolateDescription": {
    message: "Confirme que deseja isolar as conexões de {environment}",
    description:
      "Description of the dialog that confirms blocking or allowing an environment's cross-environment connections; {environment} is <project> / <environment> (Render's words, w1/m683)",
  },
  "environments.isolateRestrictBody": {
    message:
      "Bloqueie o tráfego da rede privada de e para seus serviços do bex fora deste ambiente. Isso pode interromper serviços que dependem de tráfego entre ambientes.",
    description:
      "First paragraph of the dialog that confirms blocking cross-environment connections (Render's words, with bex for Render, w1/m683)",
  },
  "environments.isolateRestrictRestart": {
    message:
      "As conexões de rede já abertas não serão afetadas. Reinicie os serviços deste ambiente para garantir que todas as conexões existentes sejam encerradas.",
    description:
      "Second paragraph of the dialog that confirms blocking cross-environment connections (Render's words, w1/m683)",
  },
  "environments.isolateRemoveBody": {
    message:
      "O tráfego da rede privada de e para seus serviços do bex fora deste ambiente deixará de ser bloqueado.",
    description:
      "Body of the dialog that confirms allowing cross-environment connections again (Render's words, with bex for Render, w1/m683)",
  },
  "environments.isolateQuestion": {
    message: "Tem certeza de que deseja fazer isso?",
    description:
      "Last line of the dialog that confirms blocking or allowing cross-environment connections (Render's words, w1/m683)",
  },
  "environments.isolationBlockedToast": {
    message: "Conexões entre ambientes bloqueadas para {name}.",
    description:
      "Toast after the section menu's toggle blocks an environment's cross-environment connections (Render's words, w1/m683)",
  },
  "environments.isolationAllowedToast": {
    message: "Conexões entre ambientes permitidas para {name}.",
    description:
      "Toast after the section menu's toggle allows an environment's cross-environment connections again (Render's words, w1/m683)",
  },
  "environments.menuBlockConnections": {
    message: "Bloquear conexões entre ambientes",
    description:
      "The environment section's ••• menu toggle that isolates the environment (Render's words, w1/m683)",
  },
  "environments.menuBlockConnectionsHint": {
    message: "Impeça que o tráfego da rede privada cruze o limite do ambiente.",
    description:
      "Line under the ••• menu's Block cross-environment connections toggle (Render's words, w1/m683)",
  },
  "environments.menuUpgradeToUnlock": {
    message: "{upgrade} para desbloquear este recurso",
    description:
      "The ••• menu's plan gate on Block cross-environment connections below Pro; {upgrade} is a link whose text is environments.upgrade (Render's words, w1/m683)",
  },
  "environments.envGroupsCardTitle": {
    message: "Grupos de ambiente",
    description:
      "Title of the environment settings page's Environment Groups card, and its navigation entry (Render's words, w1/m683)",
  },
  "environments.envGroupsNew": {
    message: "Novo grupo de ambiente",
    description:
      "Button on the Environment Groups card that creates an env group in the environment (Render's words, w1/m683)",
  },
  "environments.envGroupsSearch": {
    message: "Pesquisar grupos de ambiente",
    description:
      "Placeholder and accessible name of the Environment Groups card's search (Render's words, w1/m683)",
  },
  "environments.envGroupsNone": {
    message: "Nenhum grupo de ambiente encontrado",
    description:
      "The Environment Groups card when the environment has no env groups (Render's words, w1/m683)",
  },
  "environments.networkingCardTitle": {
    message: "Rede",
    description:
      "Title of the environment settings page's Networking card (inbound IP rules), and its navigation entry (Render's words, w1/m683)",
  },
  "environments.ipAllowListMoveUp": {
    message: "Mover {cidr} para cima",
    description:
      "Accessible name of an environment IP rule's move-up button; {cidr} is the rule's CIDR block",
  },
  "environments.ipAllowListMoveDown": {
    message: "Mover {cidr} para baixo",
    description:
      "Accessible name of an environment IP rule's move-down button; {cidr} is the rule's CIDR block",
  },
  "environments.ipAllowListAllowsAll": {
    message: "Aberto a todos os IPs de origem",
    description:
      "The Networking card below Scale when the environment's rules are the allow-all pair",
  },
  "environments.ipAllowListSaved": {
    message: "Regras de IP de entrada de {name} salvas.",
    description:
      "Toast after the Networking card saves an environment's inbound IP rules",
  },
  "environments.deleteCardTitle": {
    message: "Excluir ambiente",
    description:
      "Title of the environment settings page's delete card, and its navigation entry (Render's words, w1/m683)",
  },
  "environments.deleteCardDescription": {
    message:
      "Este ambiente, incluindo seus serviços, será excluído permanentemente. Esta ação não pode ser desfeita.",
    description:
      "Description of the Delete Environment card (Render's words, w1/m683)",
  },
  "environments.deleteLastEnvironment": {
    message:
      "Este ambiente não pode ser excluído, pois os projetos exigem pelo menos um ambiente. Considere excluir o {project} em vez disso.",
    description:
      "Notice on the Delete Environment card for a project's only environment; {project} is a link whose text is environments.deleteLastEnvironmentProject (Render's words, w1/m683)",
  },
  "environments.deleteLastEnvironmentProject": {
    message: "projeto",
    description:
      "Link text inside environments.deleteLastEnvironment, to the project's settings (Render's words, w1/m683)",
  },
  "environments.deleteButton": {
    message: "Excluir ambiente",
    description:
      "The Delete Environment card's button, the confirmation dialog's title and its confirm button (Render's words, w1/m683)",
  },
  "environments.deleteDialogBody": {
    message:
      "Este ambiente será excluído permanentemente, junto com todos os seus serviços. Para manter algum serviço, mova-o para fora do ambiente primeiro.",
    description:
      "Body of the dialog that confirms deleting an environment (Render's words, w1/m683)",
  },
  "environments.deleteDialogEnvGroupsKept": {
    message:
      "Os grupos de ambiente dele são mantidos, mas ficam sem atribuição: deixam de pertencer a este ambiente ou projeto e permanecem em Grupos de ambiente.",
    description:
      "Added to the delete dialog's body when the environment holds env groups, which bex keeps (w1/m683)",
  },
  "environments.deleteFailed": {
    message:
      "Não foi possível excluir o ambiente. Tente novamente daqui a pouco. Desculpe!",
    description:
      "Error in the delete dialog when the delete failed for a reason the server did not name (Render's words, w1/m683)",
  },
  "environments.deleteLastEnvironmentRefused": {
    message:
      "Não é possível excluir o último ambiente de um projeto. Você ainda pode excluir o projeto inteiro.",
    description:
      "Error in the delete dialog when bex-api refuses deleting a project's only environment (LAST_ENVIRONMENT), as after another tab deleted its other one (Render's words, w1/181)",
  },
  "environments.deleteDefaultSandboxGroupRefused": {
    message:
      "Este ambiente contém o grupo de sandbox padrão. Primeiro, torne outro grupo o padrão.",
    description:
      "Error in the delete dialog when bex-api refuses deleting an environment that contains the workspace's default sandbox group (default_sandbox_group_not_deletable; Render's words, w22/030)",
  },
  "environments.deleteCardDenied": {
    message: "Exclusão do ambiente",
    description:
      "Title of the card that replaces Delete Environment for a member who may not delete the environment (Render's words, w1/m683)",
  },
  "environments.protectedDeleteAdminOnly": {
    message:
      "Somente um administrador pode excluir um ambiente protegido ou um com isolamento de rede ou regras de IP de entrada.",
    description:
      "Why a non-Admin cannot delete an environment that is protected, isolated or has inbound IP rules (w1/m683)",
  },
  "environments.newMenuTrigger": {
    message: "Novo",
    description:
      "The full-width row under an environment section's resource table that opens Render's New menu (Render's words, w1/m684)",
  },
  "environments.newMenuCreateNew": {
    message: "Criar novo",
    description:
      "Header over the create items of an environment section's New menu (Render's words, w1/m684)",
  },
  "environments.newMenuEnvGroup": {
    message: "Grupo de ambiente",
    description:
      "An environment section's New menu item that opens the New Environment Group page in that environment (Render's words, w1/m684)",
  },
  "environments.serviceLimitTitle": {
    message: "Crie mais serviços com um plano Pro",
    description:
      "Title of the paywall an environment's New row opens at the plan's services per workspace (Render's words, w1/m684)",
  },
  "environments.serviceLimitBody": {
    message:
      "Faça upgrade para criar serviços ilimitados e ter todos os recursos do plano Pro.",
    description:
      "Body of the services-per-workspace paywall (Render's words, naming bex's Pro plan, w1/m684)",
  },
  "environments.noEnvGroupsBody": {
    message:
      "Grupos de ambiente são coleções de variáveis de ambiente e arquivos secretos que você pode compartilhar entre vários serviços dentro de {name}.",
    description:
      "Under an environment's 'This environment has no env groups.'; {name} is the environment, drawn in bold (Render's words, w1/m684)",
  },
  "environments.chooserTitle": {
    message: "Criar um novo {type}",
    description:
      "Heading of an environment's service-type chooser; {type} is 'Service' or the type under the pointer (Render's words, w1/m684)",
  },
  "environments.chooserTypeService": {
    message: "serviço",
    description:
      "The chooser heading's {type} before the pointer is on a type (Render's words, w1/m684)",
  },
  "environments.chooserDescription": {
    message: "Selecione o tipo de serviço que você quer criar",
    description:
      "Line under the service-type chooser's heading (Render's words, w1/m684)",
  },
  "environments.chooserPageTitle": {
    message: "Adicionar novo serviço",
    description:
      "The chooser's document title, before ' / <project> / <environment>' (Render's words, w1/m684)",
  },
  "environments.chooserCard.static_site.title": {
    message: "Static Sites",
    description:
      "Title of the chooser's static_site card (Render's words, w1/m684)",
  },
  "environments.chooserCard.static_site.description": {
    message:
      "Conteúdo estático servido por uma CDN global. Ideal para frontends, blogs e sites de conteúdo.",
    description:
      "Description on the chooser's static_site card (Render's words, w1/m684)",
  },
  "environments.chooserCard.web_service.title": {
    message: "Web Services",
    description:
      "Title of the chooser's web_service card (Render's words, w1/m684)",
  },
  "environments.chooserCard.web_service.description": {
    message:
      "Aplicativo web dinâmico. Ideal para aplicativos full-stack, servidores de API e backends móveis.",
    description:
      "Description on the chooser's web_service card (Render's words, w1/m684)",
  },
  "environments.chooserCard.private_service.title": {
    message: "Private Services",
    description:
      "Title of the chooser's private_service card (Render's words, w1/m684)",
  },
  "environments.chooserCard.private_service.description": {
    message:
      "Aplicativo web hospedado em uma rede privada, acessível apenas pelos seus outros serviços da bex.",
    description:
      "Description on the chooser's private_service card (Render's words, w1/m684)",
  },
  "environments.chooserCard.background_worker.title": {
    message: "Background Workers",
    description:
      "Title of the chooser's background_worker card (Render's words, w1/m684)",
  },
  "environments.chooserCard.background_worker.description": {
    message:
      "Serviços de longa duração que processam tarefas assíncronas, geralmente de uma fila de jobs.",
    description:
      "Description on the chooser's background_worker card (Render's words, w1/m684)",
  },
  "environments.chooserCard.background_worker.link": {
    message: "Novo Worker",
    description:
      "Link on the chooser's background_worker card, apart from the create page's heading (Render's words, w1/183)",
  },
  "environments.chooserCard.background_worker.type": {
    message: "Worker",
    description:
      "The chooser heading's {type} with the pointer on the background_worker card: its link's words after 'New' (Render's words, w1/183)",
  },
  "environments.chooserCard.cron_job.title": {
    message: "Cron Jobs",
    description:
      "Title of the chooser's cron_job card (Render's words, w1/m684)",
  },
  "environments.chooserCard.cron_job.description": {
    message:
      "Tarefas de curta duração que são executadas em um agendamento periódico.",
    description:
      "Description on the chooser's cron_job card (Render's words, w1/m684)",
  },
  "environments.chooserCard.postgres.title": {
    message: "Postgres",
    description:
      "Title of the chooser's postgres card (Render's words, w1/m684)",
  },
  "environments.chooserCard.postgres.description": {
    message:
      "Armazenamento de dados relacional. Oferece recuperação pontual, réplicas de leitura e alta disponibilidade.",
    description:
      "Description on the chooser's postgres card (Render's words, w1/m684)",
  },
  "environments.chooserCard.keyvalue.title": {
    message: "Key Value",
    description:
      "Title of the chooser's keyvalue card (Render's words, w1/m684)",
  },
  "environments.chooserCard.keyvalue.description": {
    message:
      "Armazenamento gerenciado compatível com Redis®. Ideal como cache compartilhado, broker de mensagens ou fila de jobs.",
    description:
      "Description on the chooser's keyvalue card (Render's words, w1/m684)",
  },
  "environments.chooserCard.keyvalue.link": {
    message: "Novo Key Value Instance",
    description:
      "Link on the chooser's keyvalue card, apart from the create page's heading (Render's words, w1/183)",
  },
  "environments.chooserCard.keyvalue.type": {
    message: "Key Value Instance",
    description:
      "The chooser heading's {type} with the pointer on the keyvalue card: its link's words after 'New' (Render's words, w1/183)",
  },
  "environments.chooserCard.sandbox-group.title": {
    message: "Grupo de sandbox",
    description:
      "Title of the chooser's sandbox-group card (Render's words, w1/m684)",
  },
  "environments.chooserCard.sandbox-group.description": {
    message:
      "Ambientes de computação isolados e efêmeros para executar código não confiável.",
    description:
      "Description on the chooser's sandbox-group card (Render's words, w1/m684)",
  },
  "environments.movedServiceUngrouped": {
    message: "{name} foi movido para sem grupo.",
    description: "Toast after one resource left an unknown project (Render's words, w2/m814)",
  },
  "environments.movedServicesUngrouped_one": {
    message: "{count} serviço foi movido para sem grupo.",
    description: "Toast after one resource left an unknown project in bulk (Render's words, w2/m814)",
  },
  "environments.movedServicesUngrouped_many": {
    message: "{count} serviços foram movidos para sem grupo.",
    description: "Toast after many resources left an unknown project in bulk (Render's words, w2/m814)",
  },
  "environments.movedServicesUngrouped_other": {
    message: "{count} serviços foram movidos para sem grupo.",
    description: "Toast after several resources left an unknown project in bulk (Render's words, w2/m814)",
  },
  "environments.movedServiceIntoNewProject": {
    message: "{name} foi movido para um novo projeto, {project}.",
    description: "Toast after one resource moved into an inline-created project (Render's words, w2/m814)",
  },
  "environments.movedServicesIntoNewProject_one": {
    message: "{count} serviço foi movido para um novo projeto, {project}.",
    description: "Toast after one resource moved into an inline-created project in bulk (Render's words, w2/m814)",
  },
  "environments.movedServicesIntoNewProject_many": {
    message: "{count} serviços foram movidos para um novo projeto, {project}.",
    description: "Toast after many resources moved into an inline-created project in bulk (Render's words, w2/m814)",
  },
  "environments.movedServicesIntoNewProject_other": {
    message: "{count} serviços foram movidos para um novo projeto, {project}.",
    description: "Toast after several resources moved into an inline-created project in bulk (Render's words, w2/m814)",
  },
  "environments.movedServiceIntoNewEnvironment": {
    message: "{name} foi movido para um novo ambiente, {environment}.",
    description: "Toast after one resource moved into an inline-created environment (Render's words, w2/m814)",
  },
  "environments.movedServicesIntoNewEnvironment_one": {
    message: "{count} serviço foi movido para um novo ambiente, {environment}.",
    description: "Toast after one resource moved into an inline-created environment in bulk (Render's words, w2/m814)",
  },
  "environments.movedServicesIntoNewEnvironment_many": {
    message: "{count} serviços foram movidos para um novo ambiente, {environment}.",
    description: "Toast after many resources moved into an inline-created environment in bulk (Render's words, w2/m814)",
  },
  "environments.movedServicesIntoNewEnvironment_other": {
    message: "{count} serviços foram movidos para um novo ambiente, {environment}.",
    description: "Toast after several resources moved into an inline-created environment in bulk (Render's words, w2/m814)",
  },
};

export default ptEnvironments;

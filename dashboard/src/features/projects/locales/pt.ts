import type { TranslationEntry } from "@/i18n";

const ptProjects: Record<string, TranslationEntry> = {
  "projects.overviewTitle": {
    message: "Visão geral",
    description: "Page title of the Overview page (workspace homepage)",
  },
  "projects.projectsHeading": {
    message: "Projetos",
    description: "Section heading above the Overview page's project grid",
  },
  "projects.ungroupedHeading": {
    message: "Recursos sem grupo",
    description:
      "Section heading above the Overview page's ungrouped resource table",
  },
  "projects.allResourcesHeading": {
    message: "Todos os recursos",
    description:
      "Heading above a project page's full resource table, below the environments section",
  },
  "projects.filterTypeLabel": {
    message: "Tipo de recurso",
    description: "Accessible label for project environment type filters",
  },
  "projects.filterAll": {
    message: "Todos",
    description: "All project environment resource types",
  },
  "projects.filterServices": {
    message: "Serviços",
    description: "Service resource filter",
  },
  "projects.filterDatabases": {
    message: "Bancos de dados",
    description: "Database resource filter",
  },
  "projects.filterKeyValues": {
    message: "Key Values",
    description: "Key-value resource filter",
  },
  "projects.filterEnvGroups": {
    message: "Grupos de ambiente",
    description: "Environment-group resource filter",
  },
  "projects.searchLabel": {
    message: "Pesquisar recursos em {environment}",
    description: "Accessible project environment resource-search label",
  },
  "projects.searchPlaceholder": {
    message: "Pesquisar recursos em {environment}",
    description: "Project environment resource-search placeholder",
  },
  "projects.noMatchesTitle": {
    message: "Nenhum recurso correspondente",
    description: "Project environment filtered no-results title",
  },
  "projects.noMatchesBody": {
    message: "Tente outra pesquisa ou outro tipo de recurso.",
    description: "Project environment filtered no-results body",
  },
  "projects.eyebrow": {
    message: "Projeto",
    description: "Small uppercase label above a project page's name heading",
  },
  "projects.cardEmpty": {
    message: "Nenhum recurso ainda",
    description: "Project card status line when the project has no resources",
  },
  "projects.cardHealthy": {
    message: "Todos os recursos em execução",
    description: "Project card status line when every resource is healthy",
  },
  "projects.cardInProgress_one": {
    message: "{count} recurso em andamento",
    description:
      "Project card status line when resources are provisioning or deploying without a failure (singular)",
  },
  "projects.cardInProgress_many": {
    message: "{count} de recursos em andamento",
    description:
      "Project card status line when resources are provisioning or deploying without a failure (plural)",
  },
  "projects.cardInProgress_other": {
    message: "{count} recursos em andamento",
    description:
      "Project card status line when resources are provisioning or deploying without a failure (plural)",
  },
  "projects.cardUnhealthy_one": {
    message: "{count} recurso precisa de atenção",
    description: "Project card status line when one resource is unhealthy",
  },
  "projects.cardUnhealthy_many": {
    message: "{count} de recursos precisam de atenção",
    description:
      "Project card status line when more than one resource is unhealthy",
  },
  "projects.cardUnhealthy_other": {
    message: "{count} recursos precisam de atenção",
    description:
      "Project card status line when more than one resource is unhealthy",
  },
  "projects.newProjectCard": {
    message: "Criar novo projeto",
    description:
      'The dashed "+ create project" tile at the end of the project grid',
  },
  "projects.errorTitle": {
    message: "Não foi possível carregar os recursos",
    description: "Error state heading on the unified Projects page",
  },
  "projects.errorBody": {
    message:
      "Algo deu errado ao carregar seus recursos. Tente novamente em instantes.",
    description: "Error state body on the unified Projects page",
  },
  "projects.emptyTitle": {
    message: "Nenhum recurso ainda",
    description: "Empty state heading on the unified Projects page",
  },
  "projects.emptyBody": {
    message: "Crie um serviço, um banco de dados ou um Key Value para começar.",
    description: "Empty state body on the unified Projects page",
  },
  "projects.emptyCreateService": {
    message: "Criar um serviço",
    description: "Primary action of the empty Projects page (ADR075 D1)",
  },
  "projects.newButton": {
    message: "Novo",
    description: "Button that opens the new-resource menu",
  },
  "projects.newDatabase": {
    message: "Novo banco de dados",
    description: "New-resource menu item that opens the database create dialog",
  },
  "projects.newKeyValue": {
    message: "Novo Key Value",
    description: "New-resource menu item that starts the key value create form",
  },
  "projects.colServiceName": {
    message: "Nome do serviço",
    description:
      "Merged resource table primary column header (Render's ServicesTable, w3/m721)",
  },
  "projects.blueprintBadge": {
    message: "Blueprint",
    description:
      "Inline badge beside Service Name when the resource is managed by a Blueprint (w3/m721)",
  },
  "projects.blueprintManagedTooltip": {
    message: "Gerenciado por um Blueprint",
    description:
      "Tooltip for the Blueprint badge beside a Blueprint-managed resource's name (w3/m721)",
  },
  "projects.rowActionMetrics": {
    message: "Métricas",
    description:
      "Resource row menu item linking to the resource's Metrics page (w3/m721)",
  },
  "projects.rowActionSettings": {
    message: "Configurações",
    description:
      "Resource row menu item linking to the resource's Settings page (w3/m721)",
  },
  "projects.rowActionSuspend": {
    message: "Suspender",
    description: "Resource row menu item that suspends the resource (w3/m721)",
  },
  "projects.rowActionResume": {
    message: "Retomar",
    description: "Resource row menu item that resumes the resource (w3/m721)",
  },
  "projects.colType": {
    message: "Tipo",
    description: "Merged resource table column header",
  },
  "projects.colStatus": {
    message: "Status",
    description: "Merged resource table column header",
  },
  "projects.colRuntime": {
    message: "Runtime",
    description:
      "Authoritative runtime/product column in a Project resource table",
  },
  "projects.colRegion": {
    message: "Região",
    description:
      "Explicit installation placement column in a Project resource table",
  },
  "projects.colUpdated": {
    message: "Atualizado em",
    description:
      "Authoritative resource update-time column in a Project resource table",
  },
  "projects.colActions": {
    message: "Ações",
    description: "Merged resource table column header (screen-reader only)",
  },
  "projects.typeService": {
    message: "Serviço",
    description: "Type badge for a service row in the merged resource table",
  },
  "projects.typeDatabase": {
    message: "Banco de dados",
    description: "Type badge for a database row in the merged resource table",
  },
  "projects.typeKeyValue": {
    message: "Key Value",
    description: "Type badge for a key value row in the merged resource table",
  },
  "projects.typeEnvGroup": {
    message: "Grupo de ambiente",
    description: "Type badge for an environment-group row",
  },
  "projects.metadataNotApplicable": {
    message: "Não se aplica",
    description:
      "Accessible label for a status, runtime or region cell on an environment group row, which has none of them (w4/549)",
  },
  "projects.metadataUnavailable": {
    message: "Não disponível",
    description:
      "Accessible label for an unavailable runtime, region, status, or timestamp",
  },
  "projects.selectAllVisible": {
    message: "Selecionar todos os recursos visíveis",
    description: "Accessible label for the Project table header checkbox",
  },
  "projects.selectResource": {
    message: "Selecionar {name}",
    description: "Accessible label for one Project resource row checkbox",
  },
  "projects.selectedCount": {
    message: "Selecionados: {count}",
    description: "Bulk action toolbar selection count",
  },
  "projects.moveSelected": {
    message: "Mover",
    description:
      "Bulk action that moves selected resources to another Environment",
  },
  "projects.bulkResume": {
    message: "Retomar",
    description:
      "Selection toolbar action that resumes every selected suspended resource (Render's bulk Resume, w4/m550)",
  },
  "projects.bulkSuspend": {
    message: "Suspender",
    description:
      "Selection toolbar action that suspends every selected running resource (Render's bulk Suspend, w4/m550)",
  },
  "projects.bulkSuspendTitle": {
    message: "Suspender serviços",
    description: "Title of the bulk Suspend dialog",
  },
  "projects.bulkSuspendBody": {
    message:
      "Os serviços a seguir serão suspensos e deixarão de funcionar imediatamente. Você pode desfazer isso retomando os serviços.",
    description:
      "Body of the bulk Suspend dialog, above the list of resources it suspends",
  },
  "projects.bulkSuspendConfirm": {
    message: "Suspender serviços",
    description: "Confirm button of the bulk Suspend dialog",
  },
  "projects.bulkResumeTitle": {
    message: "Retomar serviços",
    description: "Title of the bulk Resume dialog",
  },
  "projects.bulkResumeBody": {
    message: "Os serviços a seguir serão retomados:",
    description:
      "Body of the bulk Resume dialog, above the list of resources it resumes",
  },
  "projects.bulkResumeConfirm": {
    message: "Retomar serviços",
    description: "Confirm button of the bulk Resume dialog",
  },
  "projects.bulkRetry": {
    message: "Tentar novamente",
    description:
      "Button on a bulk Suspend/Resume row whose call failed; runs that row again",
  },
  "projects.bulkRetryRow": {
    message: "Tentar {name} novamente",
    description:
      "Accessible label of a row's Retry button ({name} = the resource)",
  },
  "projects.bulkRowSuspending": {
    message: "Suspendendo",
    description:
      "Screen-reader state of a bulk Suspend row whose call is in flight",
  },
  "projects.bulkRowSuspended": {
    message: "Suspenso",
    description: "Screen-reader state of a bulk Suspend row that succeeded",
  },
  "projects.bulkRowResuming": {
    message: "Retomando",
    description:
      "Screen-reader state of a bulk Resume row whose call is in flight",
  },
  "projects.bulkRowResumed": {
    message: "Retomado",
    description: "Screen-reader state of a bulk Resume row that succeeded",
  },
  "projects.bulkRowError": {
    message: "A solicitação falhou. Tente novamente.",
    description:
      "Fallback reason on a bulk Suspend/Resume row whose call failed without a server reason",
  },
  "projects.newProjectButton": {
    message: "Novo projeto",
    description: "Button that opens the new-project dialog",
  },
  "projects.createTitle": {
    message: "Novo projeto",
    description: "New-project dialog title",
  },
  "projects.createDescription": {
    message:
      "Agrupe serviços, bancos de dados e Key Values. Todo projeto começa com um ambiente.",
    description: "New-project dialog description",
  },
  "projects.fieldName": {
    message: "Nome",
    description: "New-project dialog name field label",
  },
  "projects.fieldFirstEnvironment": {
    message: "Nome do primeiro ambiente",
    description:
      "New-project dialog: name of the environment created with the project (w4/m264, Render parity)",
  },
  "projects.fieldNamePlaceholder": {
    message: "my-project",
    description: "New-project dialog name field placeholder",
  },
  "projects.createCancel": {
    message: "Cancelar",
    description: "New-project dialog cancel button",
  },
  "projects.createSubmit": {
    message: "Criar projeto",
    description: "New-project dialog submit button",
  },
  "projects.createSuccess": {
    message: "Projeto “{name}” criado.",
    description: "Toast shown after a project is created",
  },
  "projects.createError": {
    message: "Falha ao criar o projeto “{name}”.",
    description: "Toast shown when creating a project fails",
  },
  "projects.editNameButton": {
    message: "Editar",
    description:
      "Accessible label for the project page's inline pencil-edit button, and the Settings page's Project Name \"Edit\" button",
  },
  "projects.renameFieldLabel": {
    message: "Nome do projeto",
    description:
      'Accessible/visible label for the project rename field, on both the overview dialog and the Settings card. Deliberately more specific than projects.fieldName\'s bare "Name": these controls are identified by value alone otherwise (w4/134)',
  },
  "projects.renameTitle": {
    message: "Renomear projeto",
    description: "Rename-project dialog title",
  },
  "projects.renameSubmit": {
    message: "Salvar",
    description: "Rename-project dialog submit button",
  },
  "projects.renameSuccess": {
    message: "Projeto renomeado para “{name}”.",
    description: "Toast shown after a project is renamed",
  },
  "projects.renameRefreshFailed": {
    message:
      "Projeto renomeado para “{name}”, mas esta página não conseguiu atualizar. Tente novamente ou recarregue para ver o nome salvo.",
    description:
      "Warning after the rename saved but re-reading the project failed; the rename must not be retried or reported as failed (w4/m186)",
  },
  "projects.renameError": {
    message: "Falha ao renomear o projeto para “{name}”.",
    description: "Toast shown when renaming a project fails",
  },
  "projects.settingsTitle": {
    message: "Configurações do projeto",
    description: "Project settings page heading",
  },
  "projects.nameCardTitle": {
    message: "Nome do projeto",
    description: "Project settings page's name card title",
  },
  "projects.nameCardDescription": {
    message: "Um nome exclusivo para o seu projeto",
    description: "Project settings page's name card description",
  },
  "projects.deleteCardTitle": {
    message: "Excluir projeto",
    description: "Project settings page's danger-zone card title",
  },
  "projects.deleteCardDescription": {
    message:
      "Seus ambientes e todos os serviços, bancos de dados, Key Values e grupos de sandbox não padrão deles são excluídos junto. Seus grupos de ambiente ficam sem atribuição. Esta ação não pode ser desfeita.",
    description: "Project settings page's danger-zone card description",
  },
  "projects.deleteCardButton": {
    message: "Excluir projeto",
    description:
      "Project settings page's danger-zone card button, and the delete-confirmation dialog's confirm button",
  },
  "projects.deleteConfirmTitle": {
    message: "Excluir o projeto “{name}”?",
    description: "Delete-project confirmation dialog title",
  },
  "projects.deleteConfirmBody": {
    message:
      "Seus ambientes, as configurações deles e quaisquer grupos de sandbox não padrão neles são excluídos. Seus grupos de ambiente ficam sem atribuição, não são excluídos.",
    description: "Delete-project confirmation dialog body",
  },
  "projects.deleteConfirmBodyResources": {
    message:
      "Excluir este projeto exclui todos os seus ambientes e os serviços, bancos de dados e Key Values deles: {resources}, além de quaisquer grupos de sandbox não padrão neles. Seus grupos de ambiente ficam sem atribuição, não são excluídos. Esta ação não pode ser desfeita.",
    description:
      "Delete-project confirmation body naming every service, database and key value store it deletes, as the environment delete does (w4/m264, w6/m290, w4/542, w22/044)",
  },
  "projects.deleteSuccess": {
    message: "Projeto “{name}” excluído.",
    description: "Toast shown after a project is deleted",
  },
  "projects.deleteError": {
    message: "Falha ao excluir o projeto “{name}”.",
    description: "Toast shown when deleting a project fails",
  },
  "projects.deleteDefaultSandboxGroupRefused": {
    message:
      "Este projeto contém o grupo de sandbox padrão. Primeiro, torne outro grupo o padrão.",
    description:
      "Toast shown when bex-api refuses deleting a project one of whose environments contains the workspace's default sandbox group (default_sandbox_group_not_deletable; Render's words, w22/030)",
  },
  "projects.moveToProject": {
    message: "Mover",
    description:
      "Row menu submenu that moves a resource into one of a project's environments, or out of its project (Render's Move, w1/m764)",
  },
  "projects.moveMenuProjects": {
    message: "Projetos",
    description:
      "Heading over the projects in a row menu's Move (Render's words, w1/m764)",
  },
  "projects.moveMenuEnvironments": {
    message: "Ambientes",
    description:
      "Heading over a project's environments in a row menu's Move (Render's words, w1/m764)",
  },
  "projects.moveMenuNoEnvironments": {
    message: "Nenhum ambiente",
    description:
      "A project with no environment to move a resource into, in a row menu's Move",
  },
  "projects.moveMenuLoading": {
    message: "Carregando projetos…",
    description:
      "A row menu's Move while the workspace's projects and environments load",
  },
  "projects.moveMenuUnavailable": {
    message: "Não foi possível carregar os projetos.",
    description:
      "A row menu's Move when the workspace's projects and environments could not be read; a Try again item follows",
  },
  "projects.editProjectName": {
    message: "Editar nome do projeto",
    description:
      "Screen-reader text of the project page's name link, which opens Project Settings with the Name card editing (Render's words, w1/m682)",
  },
  "projects.addEnvironment": {
    message: "Adicionar ambiente",
    description:
      "The project page header's button and the card under a project's only environment that open the new-environment dialog (Render's words, w1/m682)",
  },
  "projects.environmentLimitTitle": {
    message: "Tenha mais ambientes com o {plan}",
    description:
      "Title of the paywall Add environment opens at the plan's environments per project; {plan} is the plan name (Render's words, w1/m682)",
  },
  "projects.environmentLimitBody": {
    message:
      "Faça upgrade para ter ambientes ilimitados e todos os recursos do plano {plan}.",
    description:
      "Body of the environments-per-project paywall; {plan} is the plan name (Render's words, w1/m682)",
  },
  "projects.moveMenuNoProject": {
    message: "Sem projeto",
    description: "Fallback workspace label in OverflowMove when the workspace name is unknown (Render's words, w2/m814)",
  },
  "projects.createNewProject": {
    message: "Criar novo projeto",
    description: "Action in OverflowMove Step 1 to create a new project and move selected resource(s) into it (Render's words, w2/m814)",
  },
  "projects.createNewEnvironment": {
    message: "Criar novo ambiente",
    description: "Action in OverflowMove Step 2 to create a new environment and move selected resource(s) into it (Render's words, w2/m814)",
  },
  "projects.projectLimitReached": {
    message: "Limite de projetos atingido",
    description: "Disabled label replacing Create new project in OverflowMove when the workspace is at its plan's project cap (Render's words, w2/m814)",
  },
  "projects.projectLimitDescription": {
    message: "Seu plano atual é limitado a {limit} projetos. Faça upgrade para criar mais.",
    description: "Plan-limit guidance under Project limit reached in OverflowMove (Render's words, w2/m814)",
  },
  "projects.environmentLimitReached": {
    message: "Limite de ambientes atingido",
    description: "Disabled label replacing Create new environment in OverflowMove when the project is at its plan's environment cap (Render's words, w2/m814)",
  },
  "projects.environmentLimitDescription": {
    message: "Seu plano atual é limitado a {limit} ambientes. Faça upgrade para criar mais.",
    description: "Plan-limit guidance under Environment limit reached in OverflowMove (Render's words, w2/m814)",
  },
  "projects.moveService_one": {
    message: "Mover serviço",
    description: "Primary confirm button in OverflowMove and protected Build Source confirmation for one resource (Render's words, w2/m814)",
  },
  "projects.moveService_many": {
    message: "Mover {count} serviços",
    description: "Primary confirm button in OverflowMove and protected Build Source confirmation for many resources (Render's words, w2/m814)",
  },
  "projects.moveService_other": {
    message: "Mover {count} serviços",
    description: "Primary confirm button in OverflowMove and protected Build Source confirmation for multiple resources (Render's words, w2/m814)",
  },
  "projects.buildSourceProtectedMoveTitle": {
    message: "Mover para ambiente protegido",
    description: "Title of confirmation dialog before moving a Build-Source-linked service into a protected environment (w2/m814)",
  },
  "projects.buildSourceProtectedMoveDescription_one": {
    message: "O seguinte serviço será movido para o ambiente protegido {environment}.",
    description: "Description of confirmation dialog for one Build-Source-linked service entering a protected environment (Render's words, w2/m814)",
  },
  "projects.buildSourceProtectedMoveDescription_many": {
    message: "Os seguintes serviços serão movidos para o ambiente protegido {environment}.",
    description: "Description of confirmation dialog for many Build-Source-linked services entering a protected environment (Render's words, w2/m814)",
  },
  "projects.buildSourceProtectedMoveDescription_other": {
    message: "Os seguintes serviços serão movidos para o ambiente protegido {environment}.",
    description: "Description of confirmation dialog for multiple Build-Source-linked services entering a protected environment (Render's words, w2/m814)",
  },
  "projects.buildSourceProtectedMoveWarning_one": {
    message: "Este serviço não pode ser totalmente protegido porque está usando uma fonte de build.",
    description: "Warning callout in confirmation dialog for one Build-Source-linked service entering a protected environment (Render's words, w2/m814)",
  },
  "projects.buildSourceProtectedMoveWarning_many": {
    message: "Estes serviços não podem ser totalmente protegidos porque estão usando uma fonte de build.",
    description: "Warning callout in confirmation dialog for many Build-Source-linked services entering a protected environment (Render's words, w2/m814)",
  },
  "projects.buildSourceProtectedMoveWarning_other": {
    message: "Estes serviços não podem ser totalmente protegidos porque estão usando uma fonte de build.",
    description: "Warning callout in confirmation dialog for multiple Build-Source-linked services entering a protected environment (Render's words, w2/m814)",
  },
};

export default ptProjects;

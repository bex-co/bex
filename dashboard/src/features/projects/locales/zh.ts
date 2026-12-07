import type { TranslationEntry } from "@/i18n";

const zhProjects: Record<string, TranslationEntry> = {
  "projects.overviewTitle": {
    message: "概览",
    description: "Page title of the Overview page (workspace homepage)",
  },
  "projects.projectsHeading": {
    message: "项目",
    description: "Section heading above the Overview page's project grid",
  },
  "projects.ungroupedHeading": {
    message: "未分组资源",
    description:
      "Section heading above the Overview page's ungrouped resource table",
  },
  "projects.allResourcesHeading": {
    message: "所有资源",
    description:
      "Heading above a project page's full resource table, below the environments section",
  },
  "projects.filterTypeLabel": {
    message: "资源类型",
    description: "Accessible label for project environment type filters",
  },
  "projects.filterAll": {
    message: "全部",
    description: "All project environment resource types",
  },
  "projects.filterServices": {
    message: "服务",
    description: "Service resource filter",
  },
  "projects.filterDatabases": {
    message: "数据库",
    description: "Database resource filter",
  },
  "projects.filterKeyValues": {
    message: "Key Value",
    description: "Key-value resource filter",
  },
  "projects.filterEnvGroups": {
    message: "环境组",
    description: "Environment-group resource filter",
  },
  "projects.searchLabel": {
    message: "搜索 {environment} 中的资源",
    description: "Accessible project environment resource-search label",
  },
  "projects.searchPlaceholder": {
    message: "搜索 {environment} 中的资源",
    description: "Project environment resource-search placeholder",
  },
  "projects.noMatchesTitle": {
    message: "没有匹配的资源",
    description: "Project environment filtered no-results title",
  },
  "projects.noMatchesBody": {
    message: "请尝试其他搜索词或资源类型。",
    description: "Project environment filtered no-results body",
  },
  "projects.eyebrow": {
    message: "项目",
    description: "Small uppercase label above a project page's name heading",
  },
  "projects.cardEmpty": {
    message: "暂无资源",
    description: "Project card status line when the project has no resources",
  },
  "projects.cardHealthy": {
    message: "所有资源运行正常",
    description: "Project card status line when every resource is healthy",
  },
  "projects.cardInProgress_other": {
    message: "{count} 项资源正在进行中",
    description:
      "Project card status line when resources are provisioning or deploying without a failure",
  },
  "projects.cardUnhealthy_other": {
    message: "{count} 项资源需要处理",
    description:
      "Project card status line when one or more resources are unhealthy",
  },
  "projects.newProjectCard": {
    message: "创建新项目",
    description:
      'The dashed "+ create project" tile at the end of the project grid',
  },
  "projects.errorTitle": {
    message: "资源加载失败",
    description: "Error state heading on the unified Projects page",
  },
  "projects.errorBody": {
    message: "加载资源时出错，请稍后重试。",
    description: "Error state body on the unified Projects page",
  },
  "projects.emptyTitle": {
    message: "暂无资源",
    description: "Empty state heading on the unified Projects page",
  },
  "projects.emptyBody": {
    message: "创建一个服务、数据库或 Key Value 以开始使用。",
    description: "Empty state body on the unified Projects page",
  },
  "projects.emptyCreateService": {
    message: "创建服务",
    description: "Primary action of the empty Projects page (ADR075 D1)",
  },
  "projects.newButton": {
    message: "新建",
    description: "Button that opens the new-resource menu",
  },
  "projects.newDatabase": {
    message: "新建数据库",
    description: "New-resource menu item that opens the database create dialog",
  },
  "projects.newKeyValue": {
    message: "新建 Key Value",
    description: "New-resource menu item that starts the key value create form",
  },
  "projects.colServiceName": {
    message: "服务名称",
    description:
      "Merged resource table primary column header (Render's ServicesTable, w3/m721)",
  },
  "projects.blueprintBadge": {
    message: "Blueprint",
    description:
      "Inline badge beside Service Name when the resource is managed by a Blueprint (w3/m721)",
  },
  "projects.blueprintManagedTooltip": {
    message: "由 Blueprint 管理",
    description:
      "Tooltip for the Blueprint badge beside a Blueprint-managed resource's name (w3/m721)",
  },
  "projects.rowActionMetrics": {
    message: "指标",
    description:
      "Resource row menu item linking to the resource's Metrics page (w3/m721)",
  },
  "projects.rowActionSettings": {
    message: "设置",
    description:
      "Resource row menu item linking to the resource's Settings page (w3/m721)",
  },
  "projects.rowActionSuspend": {
    message: "暂停",
    description: "Resource row menu item that suspends the resource (w3/m721)",
  },
  "projects.rowActionResume": {
    message: "恢复",
    description: "Resource row menu item that resumes the resource (w3/m721)",
  },
  "projects.colType": {
    message: "类型",
    description: "Merged resource table column header",
  },
  "projects.colStatus": {
    message: "状态",
    description: "Merged resource table column header",
  },
  "projects.colRuntime": {
    message: "运行时",
    description:
      "Authoritative runtime/product column in a Project resource table",
  },
  "projects.colRegion": {
    message: "区域",
    description:
      "Explicit installation placement column in a Project resource table",
  },
  "projects.colUpdated": {
    message: "更新时间",
    description:
      "Authoritative resource update-time column in a Project resource table",
  },
  "projects.colActions": {
    message: "操作",
    description: "Merged resource table column header (screen-reader only)",
  },
  "projects.typeService": {
    message: "服务",
    description: "Type badge for a service row in the merged resource table",
  },
  "projects.typeDatabase": {
    message: "数据库",
    description: "Type badge for a database row in the merged resource table",
  },
  "projects.typeKeyValue": {
    message: "Key Value",
    description: "Type badge for a key value row in the merged resource table",
  },
  "projects.typeEnvGroup": {
    message: "环境组",
    description: "Type badge for an environment-group row",
  },
  "projects.metadataNotApplicable": {
    message: "不适用",
    description:
      "Accessible label for a status, runtime or region cell on an environment group row, which has none of them (w4/549)",
  },
  "projects.metadataUnavailable": {
    message: "不可用",
    description:
      "Accessible label for an unavailable runtime, region, status, or timestamp",
  },
  "projects.selectAllVisible": {
    message: "选择所有可见资源",
    description: "Accessible label for the Project table header checkbox",
  },
  "projects.selectResource": {
    message: "选择 {name}",
    description: "Accessible label for one Project resource row checkbox",
  },
  "projects.selectedCount": {
    message: "已选择：{count}",
    description: "Bulk action toolbar selection count",
  },
  "projects.moveSelected": {
    message: "移动",
    description:
      "Bulk action that moves selected resources to another Environment",
  },
  "projects.bulkResume": {
    message: "恢复",
    description:
      "Selection toolbar action that resumes every selected suspended resource (Render's bulk Resume, w4/m550)",
  },
  "projects.bulkSuspend": {
    message: "暂停",
    description:
      "Selection toolbar action that suspends every selected running resource (Render's bulk Suspend, w4/m550)",
  },
  "projects.bulkSuspendTitle": {
    message: "暂停服务",
    description: "Title of the bulk Suspend dialog",
  },
  "projects.bulkSuspendBody": {
    message: "以下服务将被暂停并立即停止运行。恢复这些服务即可撤销此操作。",
    description:
      "Body of the bulk Suspend dialog, above the list of resources it suspends",
  },
  "projects.bulkSuspendConfirm": {
    message: "暂停服务",
    description: "Confirm button of the bulk Suspend dialog",
  },
  "projects.bulkResumeTitle": {
    message: "恢复服务",
    description: "Title of the bulk Resume dialog",
  },
  "projects.bulkResumeBody": {
    message: "以下服务将被恢复：",
    description:
      "Body of the bulk Resume dialog, above the list of resources it resumes",
  },
  "projects.bulkResumeConfirm": {
    message: "恢复服务",
    description: "Confirm button of the bulk Resume dialog",
  },
  "projects.bulkRetry": {
    message: "重试",
    description:
      "Button on a bulk Suspend/Resume row whose call failed; runs that row again",
  },
  "projects.bulkRetryRow": {
    message: "重试 {name}",
    description:
      "Accessible label of a row's Retry button ({name} = the resource)",
  },
  "projects.bulkRowSuspending": {
    message: "正在暂停",
    description:
      "Screen-reader state of a bulk Suspend row whose call is in flight",
  },
  "projects.bulkRowSuspended": {
    message: "已暂停",
    description: "Screen-reader state of a bulk Suspend row that succeeded",
  },
  "projects.bulkRowResuming": {
    message: "正在恢复",
    description:
      "Screen-reader state of a bulk Resume row whose call is in flight",
  },
  "projects.bulkRowResumed": {
    message: "已恢复",
    description: "Screen-reader state of a bulk Resume row that succeeded",
  },
  "projects.bulkRowError": {
    message: "请求失败，请重试。",
    description:
      "Fallback reason on a bulk Suspend/Resume row whose call failed without a server reason",
  },
  "projects.newProjectButton": {
    message: "新建项目",
    description: "Button that opens the new-project dialog",
  },
  "projects.createTitle": {
    message: "新建项目",
    description: "New-project dialog title",
  },
  "projects.createDescription": {
    message:
      "将服务、数据库和 Key Value 归类到一起。每个项目都从一个环境开始。",
    description: "New-project dialog description",
  },
  "projects.fieldName": {
    message: "名称",
    description: "New-project dialog name field label",
  },
  "projects.fieldFirstEnvironment": {
    message: "首个环境名称",
    description:
      "New-project dialog: name of the environment created with the project (w4/m264, Render parity)",
  },
  "projects.fieldNamePlaceholder": {
    message: "my-project",
    description: "New-project dialog name field placeholder",
  },
  "projects.createCancel": {
    message: "取消",
    description: "New-project dialog cancel button",
  },
  "projects.createSubmit": {
    message: "创建项目",
    description: "New-project dialog submit button",
  },
  "projects.createSuccess": {
    message: "项目「{name}」已创建。",
    description: "Toast shown after a project is created",
  },
  "projects.createError": {
    message: "创建项目「{name}」失败。",
    description: "Toast shown when creating a project fails",
  },
  "projects.editNameButton": {
    message: "编辑",
    description:
      "Accessible label for the project page's inline pencil-edit button, and the Settings page's Project Name \"Edit\" button",
  },
  "projects.renameFieldLabel": {
    message: "项目名称",
    description:
      'Accessible/visible label for the project rename field, on both the overview dialog and the Settings card. Deliberately more specific than projects.fieldName\'s bare "Name": these controls are identified by value alone otherwise (w4/134)',
  },
  "projects.renameTitle": {
    message: "重命名项目",
    description: "Rename-project dialog title",
  },
  "projects.renameSubmit": {
    message: "保存",
    description: "Rename-project dialog submit button",
  },
  "projects.renameSuccess": {
    message: "项目已重命名为「{name}」。",
    description: "Toast shown after a project is renamed",
  },
  "projects.renameRefreshFailed": {
    message:
      "项目已重命名为「{name}」，但页面刷新失败。请重试或重新加载以查看已保存的名称。",
    description:
      "Warning after the rename saved but re-reading the project failed; the rename must not be retried or reported as failed (w4/m186)",
  },
  "projects.renameError": {
    message: "重命名项目为「{name}」失败。",
    description: "Toast shown when renaming a project fails",
  },
  "projects.settingsTitle": {
    message: "项目设置",
    description: "Project settings page heading",
  },
  "projects.nameCardTitle": {
    message: "项目名称",
    description: "Project settings page's name card title",
  },
  "projects.nameCardDescription": {
    message: "项目的唯一名称",
    description: "Project settings page's name card description",
  },
  "projects.deleteCardTitle": {
    message: "删除项目",
    description: "Project settings page's danger-zone card title",
  },
  "projects.deleteCardDescription": {
    message:
      "项目下的环境及其中的服务、数据库、Key Value 和非默认沙箱组将一并删除。其环境组将变为未分组状态。此操作无法撤销。",
    description: "Project settings page's danger-zone card description",
  },
  "projects.deleteCardButton": {
    message: "删除项目",
    description:
      "Project settings page's danger-zone card button, and the delete-confirmation dialog's confirm button",
  },
  "projects.deleteConfirmTitle": {
    message: "删除项目「{name}」？",
    description: "Delete-project confirmation dialog title",
  },
  "projects.deleteConfirmBody": {
    message:
      "项目下的环境、其配置及其中所有非默认沙箱组将被删除。其环境组将变为未分组状态，不会被删除。",
    description: "Delete-project confirmation dialog body",
  },
  "projects.deleteConfirmBodyResources": {
    message:
      "删除此项目会同时删除其所有环境及其中的服务、数据库和 Key Value：{resources}，以及其中所有非默认沙箱组。其环境组将变为未分组状态，不会被删除。此操作无法撤销。",
    description:
      "Delete-project confirmation body naming every service, database and key value store it deletes, as the environment delete does (w4/m264, w6/m290, w4/542, w22/044)",
  },
  "projects.deleteSuccess": {
    message: "项目「{name}」已删除。",
    description: "Toast shown after a project is deleted",
  },
  "projects.deleteError": {
    message: "删除项目「{name}」失败。",
    description: "Toast shown when deleting a project fails",
  },
  "projects.deleteDefaultSandboxGroupRefused": {
    message: "此项目包含默认沙箱组。请先将另一个组设为默认组。",
    description:
      "Toast shown when bex-api refuses deleting a project one of whose environments contains the workspace's default sandbox group (default_sandbox_group_not_deletable; Render's words, w22/030)",
  },
  "projects.moveToProject": {
    message: "移动",
    description:
      "Row menu submenu that moves a resource into one of a project's environments, or out of its project (Render's Move, w1/m764)",
  },
  "projects.moveMenuProjects": {
    message: "项目",
    description:
      "Heading over the projects in a row menu's Move (Render's words, w1/m764)",
  },
  "projects.moveMenuEnvironments": {
    message: "环境",
    description:
      "Heading over a project's environments in a row menu's Move (Render's words, w1/m764)",
  },
  "projects.moveMenuNoEnvironments": {
    message: "没有环境",
    description:
      "A project with no environment to move a resource into, in a row menu's Move",
  },
  "projects.moveMenuLoading": {
    message: "正在加载项目…",
    description:
      "A row menu's Move while the workspace's projects and environments load",
  },
  "projects.moveMenuUnavailable": {
    message: "无法加载项目。",
    description:
      "A row menu's Move when the workspace's projects and environments could not be read; a Try again item follows",
  },
  "projects.editProjectName": {
    message: "编辑项目名称",
    description:
      "Screen-reader text of the project page's name link, which opens Project Settings with the Name card editing (Render's words, w1/m682)",
  },
  "projects.addEnvironment": {
    message: "添加环境",
    description:
      "The project page header's button and the card under a project's only environment that open the new-environment dialog (Render's words, w1/m682)",
  },
  "projects.environmentLimitTitle": {
    message: "升级到 {plan}，获得更多环境",
    description:
      "Title of the paywall Add environment opens at the plan's environments per project; {plan} is the plan name (Render's words, w1/m682)",
  },
  "projects.environmentLimitBody": {
    message: "升级即可使用无限个环境，以及 {plan} 套餐的全部功能。",
    description:
      "Body of the environments-per-project paywall; {plan} is the plan name (Render's words, w1/m682)",
  },
  "projects.moveMenuNoProject": {
    message: "无项目",
    description: "Fallback workspace label in OverflowMove when the workspace name is unknown (Render's words, w2/m814)",
  },
  "projects.createNewProject": {
    message: "创建新项目",
    description: "Action in OverflowMove Step 1 to create a new project and move selected resource(s) into it (Render's words, w2/m814)",
  },
  "projects.createNewEnvironment": {
    message: "创建新环境",
    description: "Action in OverflowMove Step 2 to create a new environment and move selected resource(s) into it (Render's words, w2/m814)",
  },
  "projects.projectLimitReached": {
    message: "已达到项目上限",
    description: "Disabled label replacing Create new project in OverflowMove when the workspace is at its plan's project cap (Render's words, w2/m814)",
  },
  "projects.projectLimitDescription": {
    message: "你当前的套餐最多可创建 {limit} 个项目。升级套餐以创建更多项目。",
    description: "Plan-limit guidance under Project limit reached in OverflowMove (Render's words, w2/m814)",
  },
  "projects.environmentLimitReached": {
    message: "已达到环境上限",
    description: "Disabled label replacing Create new environment in OverflowMove when the project is at its plan's environment cap (Render's words, w2/m814)",
  },
  "projects.environmentLimitDescription": {
    message: "你当前的套餐每个项目最多可创建 {limit} 个环境。升级套餐以创建更多环境。",
    description: "Plan-limit guidance under Environment limit reached in OverflowMove (Render's words, w2/m814)",
  },
  "projects.moveService_other": {
    message: "移动 {count} 个服务",
    description: "Primary confirm button in OverflowMove and protected Build Source confirmation (Render's words, w2/m814)",
  },
  "projects.buildSourceProtectedMoveTitle": {
    message: "移至受保护环境",
    description: "Title of confirmation dialog before moving a Build-Source-linked service into a protected environment (w2/m814)",
  },
  "projects.buildSourceProtectedMoveDescription_other": {
    message: "以下服务将被移至受保护环境 {environment}。",
    description: "Description of confirmation dialog for Build-Source-linked services entering a protected environment (Render's words, w2/m814)",
  },
  "projects.buildSourceProtectedMoveWarning_other": {
    message: "由于使用了构建源，无法完全保护这些服务。",
    description: "Warning callout in confirmation dialog for Build-Source-linked services entering a protected environment (Render's words, w2/m814)",
  },
};

export default zhProjects;

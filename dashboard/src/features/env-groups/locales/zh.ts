import type { TranslationEntry } from "@/i18n";

const zhEnvGroups: Record<string, TranslationEntry> = {
  "envGroups.resourceType": {
    message: "环境组",
    description: "Environment Group resource type used in document titles",
  },
  "envGroups.pageTitle": {
    message: "环境组",
    description: "Workspace env-groups page title",
  },
  "envGroups.pageDescription": {
    message: "在多个服务之间共享环境变量和机密文件。",
    description: "Workspace env-groups page subtitle",
  },
  "envGroups.newButton": {
    message: "新建环境组",
    description: "Open the create env-group dialog",
  },
  "envGroups.createVarsTitle": {
    message: "环境变量",
    description: "Initial environment variables section title",
  },
  "envGroups.createVarsDescription": {
    message: "在创建时设置值或生成高强度密钥。",
    description: "Initial environment variables section description",
  },
  "envGroups.varKeyLabel": {
    message: "键",
    description: "Initial environment variable key label",
  },
  "envGroups.varKeyPlaceholder": {
    message: "API_TOKEN",
    description: "Initial environment variable key placeholder",
  },
  "envGroups.varValueLabel": {
    message: "值",
    description: "Initial environment variable value label",
  },
  "envGroups.varValuePlaceholder": {
    message: "密钥值",
    description: "Initial environment variable value placeholder",
  },
  "envGroups.generateValue": {
    message: "生成",
    description: "Generate an initial environment variable value",
  },
  "envGroups.addInitialVar": {
    message: "添加环境变量",
    description: "Add an initial environment variable row",
  },
  "envGroups.importEnv": {
    message: "从 .env 导入",
    description:
      "Import initial environment variables from dotenv text or file",
  },
  "envGroups.createFilesTitle": {
    message: "机密文件",
    description: "Initial secret files section title",
  },
  "envGroups.createFilesDescription": {
    message: "文件会被加密并挂载到 /etc/secrets。",
    description: "Initial secret files section description",
  },
  "envGroups.fileNameLabel": {
    message: "文件名",
    description: "Initial secret file name label",
  },
  "envGroups.fileNamePlaceholder": {
    message: "credentials.json",
    description: "Initial secret file name placeholder",
  },
  "envGroups.fileContentLabel": {
    message: "内容",
    description: "Initial secret file contents label",
  },
  "envGroups.fileContentPlaceholder": {
    message: "文件内容",
    description: "Initial secret file contents placeholder",
  },
  "envGroups.addInitialFile": {
    message: "添加机密文件",
    description: "Add an initial secret file row",
  },
  "envGroups.servicesLoading": {
    message: "正在加载工作区服务…",
    description: "Initial service links loading state",
  },
  "envGroups.invalidInitialContents": {
    message: "请先修正上方标出的变量和文件。",
    description:
      "Invalid initial env-group contents message: a row above shows what is wrong",
  },
  "envGroups.nameLabel": {
    message: "组名称",
    description: "Env-group name field label",
  },
  "envGroups.namePlaceholder": {
    message: "shared-production",
    description: "Env-group name placeholder",
  },
  "envGroups.invalidName": {
    message: "请输入组名称。",
    description: "Invalid env-group name message",
  },
  "envGroups.cancel": {
    message: "取消",
    description: "Cancel an env-group dialog",
  },
  "envGroups.createSubmit": {
    message: "创建环境组",
    description: "Create env-group submit button",
  },
  "envGroups.emptyTitle": {
    message: "你还没有环境组。",
    description: "Workspace env-groups empty-state title",
  },
  "envGroups.emptyBody": {
    message: "创建一个组，即使尚未关联服务，也可以先管理共享配置。",
    description: "Workspace env-groups empty-state body",
  },
  "envGroups.serviceCount_other": {
    message: "{count} 个关联服务",
    description: "Env-group linked-service count",
  },
  "envGroups.metadataTitle": {
    message: "组元数据",
    description: "Env-group metadata card title",
  },
  "envGroups.ownerLabel": {
    message: "所有者",
    description: "Env-group owner id label",
  },
  "envGroups.environmentLabel": {
    message: "环境",
    description: "Environment Group scope label",
  },
  "envGroups.workspaceLabel": {
    message: "工作区",
    description: "Destination workspace label",
  },
  "envGroups.workspaceScope": {
    message: "工作区（无环境）",
    description: "Standalone Environment Group scope",
  },
  "envGroups.environmentLookupLoading": {
    message: "正在加载环境…",
    description:
      "Group metadata Environment value while the scope lookup is still loading",
  },
  "envGroups.environmentLookupFailed": {
    message: "无法加载环境",
    description:
      "Group metadata Environment value when the scope lookup request failed",
  },
  "envGroups.unknownEnvironment": {
    message: "未知环境（{id}）",
    description: "Deleted or inaccessible Environment fallback",
  },
  "envGroups.createdAtLabel": {
    message: "创建时间",
    description: "Env-group created timestamp label",
  },
  "envGroups.updatedAtLabel": {
    message: "更新时间",
    description: "Env-group updated timestamp label",
  },
  "envGroups.availabilityLabel": {
    message: "状态",
    description: "Env-group availability label when busy or repair-required",
  },
  "envGroups.availabilityBusy": {
    message: "正在保存 — 请稍后重试",
    description: "Busy environment-group availability message",
  },
  "envGroups.availabilityRepairRequired": {
    message: "需要恢复 — 若持续请{support}",
    description: "Repair-required environment-group availability message",
  },
  "envGroups.unavailableTitle": {
    message: "环境组不可用",
    description: "Secret store unavailable state title",
  },
  "envGroups.unavailableBody": {
    message: "此部署未配置密钥存储。",
    description: "Secret store unavailable state body",
  },
  "envGroups.forbiddenTitle": {
    message: "无权访问",
    description: "Env-group forbidden state title",
  },
  "envGroups.forbiddenBody": {
    message: "你没有查看或管理环境组的权限。",
    description: "Env-group forbidden state body",
  },
  "envGroups.genericTitle": {
    message: "无法加载环境组",
    description: "Env-group generic query error title",
  },
  "envGroups.genericBody": {
    message: "出错了，请重试。",
    description: "Env-group generic query error body",
  },
  "envGroups.errorTitle": {
    message: "无法加载组内容",
    description: "Env-group editor error title",
  },
  "envGroups.errorBody": {
    message: "出错了，请重试。",
    description: "Env-group editor error body",
  },
  "envGroups.backToList": {
    message: "返回环境组",
    description: "Detail-page back button label",
  },
  "envGroups.renameButton": {
    message: "重命名",
    description: "Open rename env-group dialog",
  },
  "envGroups.manageButton": {
    message: "管理",
    description: "Open Environment Group management menu",
  },
  "envGroups.moveButton": {
    message: "移动组",
    description: "Open Environment Group move dialog",
  },
  "envGroups.moveTitle": {
    message: "移动环境组",
    description: "Environment Group move dialog title",
  },
  "envGroups.moveDescription": {
    message: "选择兼容的环境，或将此组移回工作区范围。",
    description: "Environment Group move dialog description",
  },
  "envGroups.moveSubmit": {
    message: "移动组",
    description: "Submit Environment Group move",
  },
  "envGroups.moveSuccess": {
    message: "环境组已移动",
    description: "Environment Group move success toast fallback",
  },
  "envGroups.moveSuccessEnvironment": {
    message: "已将 {name} 移动到 {project} 的 {environment} 环境。",
    description:
      "Environment Group move success toast naming the destination environment and project",
  },
  "envGroups.moveSuccessWorkspace": {
    message: "已将 {name} 移动到 {workspace}。",
    description:
      "Environment Group move success toast naming the destination workspace",
  },
  "envGroups.moveError": {
    message: "无法移动该组",
    description: "Environment Group move error toast",
  },
  "envGroups.cloneButton": {
    message: "克隆组",
    description: "Open Environment Group clone dialog",
  },
  "envGroups.cloneEnvGroupButton": {
    message: "克隆环境组",
    description: "Bottom-of-page button to clone an environment group",
  },
  "envGroups.cloneTitle": {
    message: "克隆环境组",
    description: "Environment Group clone dialog title",
  },
  "envGroups.cloneDescription": {
    message: "将变量和文件复制到新组。服务关联不会被复制。",
    description: "Environment Group clone dialog description",
  },
  "envGroups.cloneSubmit": {
    message: "克隆组",
    description: "Submit Environment Group clone",
  },
  "envGroups.cloneSuccess": {
    message: "已克隆 {name}",
    description: "Environment Group clone success toast fallback",
  },
  "envGroups.cloneSuccessEnvironment": {
    message:
      "已将 {name} 克隆到 {project} 的 {environment} 环境，名称为 {cloneName}。",
    description:
      "Environment Group clone success toast naming the destination environment, project, and new group name",
  },
  "envGroups.cloneSuccessWorkspace": {
    message: "已将 {name} 克隆到 {workspace}，名称为 {cloneName}。",
    description:
      "Environment Group clone success toast naming the destination workspace and new group name",
  },
  "envGroups.cloneError": {
    message: "无法克隆该组",
    description: "Environment Group clone error toast",
  },
  "envGroups.environmentPlaceholder": {
    message: "选择环境",
    description: "Environment scope selector placeholder",
  },
  "envGroups.renameTitle": {
    message: "重命名环境组",
    description: "Rename env-group dialog title",
  },
  "envGroups.renameDescription": {
    message: "重命名会保留组的变量、文件和服务关联。",
    description: "Rename env-group dialog description",
  },
  "envGroups.renameSubmit": {
    message: "保存名称",
    description: "Rename env-group submit button",
  },
  "envGroups.deleteButton": {
    message: "删除组",
    description: "Open delete env-group dialog",
  },
  "envGroups.deleteTitle": {
    message: "删除环境组",
    description: "Delete env-group dialog title",
  },
  "envGroups.deleteDescription": {
    message: "此操作无法撤销。确定要删除此环境组吗？",
    description: "Delete env-group dialog warning (Render-style copy)",
  },
  "envGroups.deleteDescriptionLinked": {
    message:
      "此操作无法撤销。删除此组后，所有关联的服务都将无法再访问它。对于开启了自动部署的关联服务，这还会触发一次部署。确定要删除此环境组吗？",
    description:
      "Env-group delete dialog when the group has linked services: Render's text (w4/m740)",
  },
  "envGroups.deletePrompt": {
    message: "在下方输入 {phrase} 以确认。",
    description:
      "Body prompt naming the exact 'sudo delete <name>' phrase (rendered bold by SudoCommandField)",
  },
  "envGroups.deleteConfirm": {
    message: "删除环境组",
    description: "Delete env-group confirm button",
  },
  "envGroups.varsTitle": {
    message: "环境变量",
    description: "Env-group variable editor title",
  },
  "envGroups.varsDescription": {
    message: "变量值会被加密，并应用到每个关联服务。",
    description: "Env-group variable editor description",
  },
  "envGroups.varsEmptyTitle": {
    message: "暂无环境变量",
    description: "Env-group variable editor empty title",
  },
  "envGroups.varsEmptyBody": {
    message: "现在即可添加变量，无需先关联服务。",
    description: "Env-group variable editor empty body",
  },
  "envGroups.varDeleteConfirmBody": {
    message:
      "关联服务将在没有此变量的情况下重新部署；基于代码仓库且已关闭自动部署的服务除外，它会继续运行当前版本，并在下次部署时应用此更改。",
    description: "Delete env-group variable warning",
  },
  "envGroups.filesTitle": {
    message: "机密文件",
    description: "Env-group secret-file editor title",
  },
  "envGroups.filesDescription": {
    message: "加密文件会挂载到每个关联服务的 /etc/secrets。",
    description: "Env-group secret-file editor description",
  },
  "envGroups.filesEmptyTitle": {
    message: "暂无机密文件",
    description: "Env-group secret-file editor empty title",
  },
  "envGroups.filesEmptyBody": {
    message: "现在即可添加文件，无需先关联服务。",
    description: "Env-group secret-file editor empty body",
  },
  "envGroups.fileDeleteConfirmBody": {
    message:
      "关联服务将在没有此文件的情况下重新部署；基于代码仓库且已关闭自动部署的服务除外，它会继续运行当前版本，并在下次部署时应用此更改。",
    description: "Delete env-group secret-file warning",
  },
  "envGroups.servicesTitle": {
    message: "关联服务",
    description: "Env-group linked-services card title",
  },
  "envGroups.servicesDescription": {
    message:
      "关联或取消关联会更改服务配置：基于代码仓库且已关闭自动部署的服务会在下一次部署时应用更改；其他服务会立即部署此更改。",
    description: "Env-group linked-services card description",
  },
  "envGroups.selectService": {
    message: "选择服务",
    description: "Link-service selector placeholder",
  },
  "envGroups.linkButton": {
    message: "关联服务",
    description: "Link selected service to env group",
  },
  "envGroups.unlinkButton": {
    message: "取消关联",
    description: "Unlink service from env group",
  },
  "envGroups.unlinkServiceAria": {
    message: "取消关联 {name}",
    description:
      "Accessible name of a linked-service row's Unlink control, naming the service (w4/150)",
  },
  "envGroups.noLinkedServices": {
    message: "此组尚未关联任何服务，但仍可完整编辑。",
    description: "No linked services state",
  },
  "envGroups.servicesLoadError": {
    message: "无法加载工作区服务。现有关联仍显示在下方。",
    description: "Linked-services inventory error",
  },
  "envGroups.incompatibleLink": {
    message: "关联不在此组的环境范围内",
    description: "Warning on an existing incompatible Environment Group link",
  },
  "envGroups.searchPlaceholder": {
    message: "搜索环境组",
    description: "Environment Group list search placeholder",
  },
  "envGroups.searchLabel": {
    message: "按名称或 ID 搜索环境组",
    description: "Accessible Environment Group search label",
  },
  "envGroups.resetSearch": {
    message: "重置搜索",
    description: "Clear Environment Group search",
  },
  "envGroups.noMatchesTitle": {
    message: "没有匹配的环境组",
    description: "Environment Group search empty-state title",
  },
  "envGroups.noMatchesBody": {
    message: "请尝试其他名称或 ID，或重置搜索。",
    description: "Environment Group search empty-state body",
  },
  "envGroups.colName": {
    message: "环境组名称",
    description: "Environment Group table name column",
  },
  "envGroups.colEnvironment": {
    message: "环境",
    description: "Environment Group table Environment column",
  },
  "envGroups.colEnvVars": {
    message: "环境变量",
    description: "Environment Group table variable-count column",
  },
  "envGroups.colSecretFiles": {
    message: "机密文件",
    description: "Environment Group table secret-file-count column",
  },
  "envGroups.colUpdated": {
    message: "更新时间",
    description: "Environment Group table updated-time column",
  },
  "envGroups.rolloutNote": {
    message:
      "关联服务正在重新部署以应用更改；基于代码仓库且已关闭自动部署的服务除外，它会在下一次部署时应用更改。",
    description: "Env-group write rollout toast detail",
  },
  "envGroups.linkChangeNote": {
    message:
      "服务配置已更改。基于代码仓库且已关闭自动部署的服务会在下一次部署时应用更改；其他服务会立即部署此更改。",
    description: "Env-group link success toast detail",
  },
  "envGroups.unlinkChangeNote": {
    message:
      "服务配置已更改。基于代码仓库且已关闭自动部署的服务会在下一次部署时应用更改；其他服务会立即部署此更改。",
    description: "Env-group unlink success toast detail",
  },
  "envGroups.createSuccess": {
    message: "已创建 {name}",
    description: "Env-group create success toast",
  },
  "envGroups.createError": {
    message: "无法创建 {name}",
    description: "Env-group create error toast",
  },
  "envGroups.renameSuccess": {
    message: "已重命名为 {name}",
    description: "Env-group rename success toast",
  },
  "envGroups.renameError": {
    message: "无法重命名该组",
    description: "Env-group rename error toast",
  },
  "envGroups.deleteSuccess": {
    message: "已删除 {name}。",
    description: "Env-group delete success toast",
  },
  "envGroups.deleteError": {
    message: "无法删除该组",
    description: "Env-group delete error toast",
  },
  "envGroups.linkSuccess": {
    message: "服务已关联",
    description: "Env-group link success toast",
  },
  "envGroups.linkError": {
    message: "无法关联服务",
    description: "Env-group link error toast",
  },
  "envGroups.unlinkSuccess": {
    message: "服务已取消关联",
    description: "Env-group unlink success toast",
  },
  "envGroups.unlinkError": {
    message: "无法取消关联服务",
    description: "Env-group unlink error toast",
  },
  "envGroups.linkedToService": {
    message: "已将 {name} 关联到此服务。",
    description:
      "Toast after a link from the Environment page of a service whose type is unknown, Render's fallback; {name} is the group (w4/m740)",
  },
  "envGroups.linkedToWebService": {
    message: "已将 {name} 关联到此 Web 服务。",
    description:
      "Toast after a link from a web service's Environment page, Render's; {name} is the group (w4/773)",
  },
  "envGroups.linkedToPrivateService": {
    message: "已将 {name} 关联到此私有服务。",
    description:
      "Toast after a link from a private service's Environment page, Render's; {name} is the group (w4/773)",
  },
  "envGroups.linkedToBackgroundWorker": {
    message: "已将 {name} 关联到此后台工作进程。",
    description:
      "Toast after a link from a background worker's Environment page, Render's; {name} is the group (w4/773)",
  },
  "envGroups.linkedToCronJob": {
    message: "已将 {name} 关联到此定时任务。",
    description:
      "Toast after a link from a cron job's Environment page, Render's; {name} is the group (w4/773)",
  },
  "envGroups.linkedToStaticSite": {
    message: "已将 {name} 关联到此静态站点。",
    description:
      "Toast after a link from a static site's Environment page, Render's; {name} is the group (w4/773)",
  },
  "envGroups.linkedToBuildSource": {
    message: "已将 {name} 关联到此构建源。",
    description:
      "Toast after a link from a build source's Environment tab, Render's; {name} is the group (w4/m740)",
  },
  "envGroups.unlinkedFromService": {
    message: "已取消 {name} 与此服务的关联。",
    description:
      "Toast after an unlink from the Environment page of a service whose type is unknown, Render's fallback; {name} is the group (w4/m740)",
  },
  "envGroups.unlinkedFromWebService": {
    message: "已取消 {name} 与此 Web 服务的关联。",
    description:
      "Toast after an unlink from a web service's Environment page, Render's; {name} is the group (w4/773)",
  },
  "envGroups.unlinkedFromPrivateService": {
    message: "已取消 {name} 与此私有服务的关联。",
    description:
      "Toast after an unlink from a private service's Environment page, Render's; {name} is the group (w4/773)",
  },
  "envGroups.unlinkedFromBackgroundWorker": {
    message: "已取消 {name} 与此后台工作进程的关联。",
    description:
      "Toast after an unlink from a background worker's Environment page, Render's; {name} is the group (w4/773)",
  },
  "envGroups.unlinkedFromCronJob": {
    message: "已取消 {name} 与此定时任务的关联。",
    description:
      "Toast after an unlink from a cron job's Environment page, Render's; {name} is the group (w4/773)",
  },
  "envGroups.unlinkedFromStaticSite": {
    message: "已取消 {name} 与此静态站点的关联。",
    description:
      "Toast after an unlink from a static site's Environment page, Render's; {name} is the group (w4/773)",
  },
  "envGroups.unlinkedFromBuildSource": {
    message: "已取消 {name} 与此构建源的关联。",
    description:
      "Toast after an unlink from a build source's Environment tab, Render's; {name} is the group (w4/m740)",
  },
  "envGroups.triggeringDeploy": {
    message: "正在触发部署。",
    description:
      "Second line of a link or unlink toast when the choice deploys, Render's (w4/m740)",
  },
  "envGroups.triggeringBuild": {
    message: "正在触发构建。",
    description:
      "Second line of a link or unlink toast when the choice rebuilds, Render's (w4/m740)",
  },
  "envGroups.triggeringLinkedDeploys": {
    message: "正在为每个关联的资源触发部署。",
    description:
      "Second line of an environment group's save toast when the choice deploys and a deploy started, Render's (w4/801)",
  },
  "envGroups.linkRefused": {
    message: "无法将 {name} 关联到 {service}。要刷新后重试吗？",
    description:
      "Warning after a link from the Environment page that did not happen, Render's; {name} is the group, {service} the service or build source (w4/777)",
  },
  "envGroups.unlinkRefused": {
    message: "无法取消 {name} 与 {service} 的关联。要刷新后重试吗？",
    description:
      "Warning after an unlink from the Environment page that did not happen, Render's; {name} is the group, {service} the service or build source (w4/777)",
  },
  "envGroups.deployNotTriggered": {
    message: "无法触发部署。{reason}",
    description:
      "Second line of a link or unlink warning when the change stood but the deploy it asked for was refused, Render's; {reason} is bex-api's (w4/777)",
  },
  "envGroups.buildNotTriggered": {
    message: "无法触发构建。{reason}",
    description:
      "Second line of a link or unlink warning when the change stood but the build it asked for was refused, Render's; {reason} is bex-api's (w4/777)",
  },
  "envGroups.linkedDeploysNotTriggered": {
    message: "无法触发一个或多个部署。{reason}",
    description:
      "Second line of an environment group's save warning when the save stood but a linked service's deploy was refused, Render's; {reason} is bex-api's (w4/801)",
  },
  "envGroups.varSaveSuccess": {
    message: "已保存 {key}",
    description: "Env-group variable save success toast",
  },
  "envGroups.varsSaveSuccess": {
    message: "环境变量已保存",
    description: "Env-group replace-all variables success toast",
  },
  "envGroups.varsSaveError": {
    message: "无法保存环境变量",
    description: "Env-group replace-all variables error toast",
  },
  "envGroups.varSaveError": {
    message: "无法保存 {key}",
    description: "Env-group variable save error toast",
  },
  "envGroups.varDeleteSuccess": {
    message: "已删除 {key}",
    description: "Env-group variable delete success toast",
  },
  "envGroups.varDeleteError": {
    message: "无法删除 {key}",
    description: "Env-group variable delete error toast",
  },
};

export default zhEnvGroups;

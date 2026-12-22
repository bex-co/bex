import type { TranslationEntry } from "@/i18n";

const zhBuildSources: Record<string, TranslationEntry> = {
  "buildSources.pageTitle": {
    message: "构建源",
    description: "Title of the Build Sources list page",
  },
  "buildSources.pageDescription": {
    message: "从 Git 仓库或 Docker 镜像构建一次，并在多个服务间共享部署产物。",
    description: "Subtitle of the Build Sources list page",
  },
  "buildSources.resourceType": {
    message: "构建源",
    description: "Singular resource type label shown in global search results",
  },
  "buildSources.newButton": {
    message: "新建构建源",
    description: "Primary CTA button to create a new Build Source",
  },
  "buildSources.backToList": {
    message: "返回构建源列表",
    description: "Back button label returning to /build-sources",
  },
  "buildSources.viewAll": {
    message: "查看全部",
    description: "Link from Project Overview Build Sources section to /build-sources",
  },
  "buildSources.viewBuildSources": {
    message: "查看构建源",
    description: "Button in partial-link alert navigating to /build-sources",
  },
  "buildSources.emptyTitle": {
    message: "暂无构建源",
    description: "Empty state heading when the workspace has no build sources",
  },
  "buildSources.emptyDescription": {
    message:
      "创建构建源以在 Web 服务、私有服务、后台工作进程和定时任务之间共享同一次 Git 构建或 Docker 镜像。",
    description: "Empty state explanation on /build-sources",
  },
  "buildSources.refreshError": {
    message: "无法刷新构建源列表，当前显示缓存结果。",
    description: "Inline error banner when a background refresh fails over cached rows",
  },
  "buildSources.searchPlaceholder": {
    message: "按名称、仓库、镜像或项目搜索…",
    description: "Placeholder for the /build-sources search input",
  },
  "buildSources.searchLabel": {
    message: "搜索构建源",
    description: "Accessible label for the /build-sources search input",
  },
  "buildSources.resetFilters": {
    message: "重置筛选",
    description: "Button to clear active search and kind filters on /build-sources",
  },
  "buildSources.filterKindLabel": {
    message: "按来源类型筛选",
    description: "Accessible label for the source-kind filter button group",
  },
  "buildSources.filterAll": {
    message: "全部",
    description: "Filter button showing both Git and Docker image build sources",
  },
  "buildSources.kindGit": {
    message: "Git",
    description: "Source kind badge and filter label for Git-backed build sources",
  },
  "buildSources.kindImage": {
    message: "Docker 镜像",
    description: "Source kind badge and filter label for Docker-image-backed build sources",
  },
  "buildSources.noMatchesTitle": {
    message: "没有匹配的构建源",
    description: "Heading when search or kind filter matches zero build sources",
  },
  "buildSources.noMatchesDescription": {
    message: "请尝试调整搜索词或清除来源类型筛选。",
    description: "Body copy when search or kind filter matches zero build sources",
  },
  "buildSources.colName": {
    message: "名称",
    description: "Table column header for Build Source name",
  },
  "buildSources.colSource": {
    message: "来源",
    description: "Table column header for Git repo/branch or Docker image",
  },
  "buildSources.colLinkedServices": {
    message: "已关联服务",
    description: "Table column header for linked service count",
  },
  "buildSources.colProject": {
    message: "项目",
    description: "Table column header for optional project scope",
  },
  "buildSources.colUpdated": {
    message: "更新时间",
    description: "Table column header for last updated timestamp",
  },
  "buildSources.copyId": {
    message: "复制构建源 ID",
    description: "Accessible label for copying a bds- ID",
  },
  "buildSources.copied": {
    message: "已复制",
    description: "Copy button confirmation tooltip",
  },
  "buildSources.copyError": {
    message: "复制失败",
    description: "Copy button failure tooltip",
  },
  "buildSources.linkedServicesCount_other": {
    message: "{count} 个服务",
    description: "Count of services linked to a build source",
  },
  "buildSources.workspaceScope": {
    message: "工作区",
    description: "Label when a build source is workspace-wide (not scoped to a project)",
  },
  "buildSources.createTitle": {
    message: "新建构建源",
    description: "Page heading of /build-sources/new",
  },
  "buildSources.createDescription": {
    message: "配置可供多个服务共享部署的 Git 仓库构建或 Docker 镜像。",
    description: "Subtitle of /build-sources/new",
  },
  "buildSources.createSubmit": {
    message: "创建构建源",
    description: "Submit button label on /build-sources/new",
  },
  "buildSources.createSuccess": {
    message: "已创建构建源“{name}”",
    description: "Toast shown after creating a Build Source",
  },
  "buildSources.createError": {
    message: "无法创建构建源，请重试。",
    description: "Fallback error toast when createBuildSource fails",
  },
  "buildSources.updateSuccess": {
    message: "已更新构建源“{name}”",
    description: "Toast shown after updating a Build Source",
  },
  "buildSources.updateError": {
    message: "无法更新构建源，请重试。",
    description: "Fallback error toast when updateBuildSource fails",
  },
  "buildSources.deleteSuccess": {
    message: "已删除构建源“{name}”",
    description: "Toast shown after deleting a Build Source",
  },
  "buildSources.deleteError": {
    message: "无法删除构建源，请重试。",
    description: "Fallback error toast when deleteBuildSource fails",
  },
  "buildSources.triggerBuildError": {
    message: "无法触发构建，请重试。",
    description: "Fallback error toast when triggerBuild fails",
  },
  "buildSources.createPermissionDenied": {
    message: "你需要此工作区的开发者或管理员权限才能创建构建源。",
    description: "Read-only notice shown on /build-sources/new when can_create is false",
  },
  "buildSources.createBlockedSource": {
    message: "请先选择一个 Git 仓库或 Docker 镜像以继续。",
    description: "Action bar hint while no source is selected",
  },
  "buildSources.partiallyLinkedTitle": {
    message: "构建源已创建，但部分服务关联失败",
    description: "Alert heading when createBuildSource returns 409 BUILD_SOURCE_PARTIALLY_LINKED",
  },
  "buildSources.partiallyLinkedDescription": {
    message: "构建源 {id} 已创建，但未能关联所有选中的服务。",
    description: "Alert summary naming the newly created bds- ID on partial link conflict",
  },
  "buildSources.partiallyLinkedSucceeded": {
    message: "已关联：{services}",
    description: "List of services that were successfully linked before the conflict",
  },
  "buildSources.partiallyLinkedFailed": {
    message: "关联失败：{service}",
    description: "The service whose link failed during create",
  },
  "buildSources.fieldSource": {
    message: "来源",
    description: "Create form label for Git repository vs Docker image picker",
  },
  "buildSources.fieldSourceDescription": {
    message: "选择已连接的 GitHub 仓库、公开 Git 地址或已有 Docker 镜像。",
    description: "Help text for the source picker row on /build-sources/new",
  },
  "buildSources.fieldName": {
    message: "名称",
    description: "Create form label for Build Source name",
  },
  "buildSources.fieldNameDescription": {
    message: "在当前工作区内唯一的名称。",
    description: "Help text for Build Source name",
  },
  "buildSources.fieldNamePlaceholder": {
    message: "my-shared-api",
    description: "Placeholder for Build Source name input",
  },
  "buildSources.errorNameTaken": {
    message: "当前工作区已存在名为“{name}”的构建源。",
    description: "Inline error when BUILD_SOURCE_NAME_TAKEN is returned",
  },
  "buildSources.fieldProject": {
    message: "项目",
    description: "Create form label for optional Project scope",
  },
  "buildSources.fieldProjectDescription": {
    message: "可选：将此构建源限定到单个项目。",
    description: "Help text for optional Project selector",
  },
  "buildSources.fieldProjectNone": {
    message: "无（工作区级）",
    description: "Option leaving the build source unscoped at workspace level",
  },
  "buildSources.fieldRuntime": {
    message: "运行时",
    description: "Create form label for Git build source runtime",
  },
  "buildSources.fieldRuntimeDescription": {
    message: "选择原生运行时或 Docker。",
    description: "Help text for Git build source runtime selector",
  },
  "buildSources.fieldBranch": {
    message: "分支",
    description: "Create form label for Git branch",
  },
  "buildSources.fieldBranchDescription": {
    message: "用于构建的 Git 分支，默认使用仓库的默认分支。",
    description: "Help text for Git branch input",
  },
  "buildSources.fieldGitRegistryDescription": {
    message: "可选：用于在 Docker 构建期间拉取私有基础镜像的凭据。",
    description: "Help text for registry credential on Docker Git build sources",
  },
  "buildSources.fieldEnvGroups": {
    message: "构建时环境组",
    description: "Label for selecting workspace env groups in build-time environment",
  },
  "buildSources.fieldEnvGroupsDescription": {
    message: "将工作区级环境组关联到构建环境中；限定于特定环境的环境组不可用。",
    description: "Help text for build-time env group checkboxes",
  },
  "buildSources.fieldEnvGroupsEmpty": {
    message: "暂无可用的工作区级环境组。",
    description: "Empty message when no workspace-level env groups exist",
  },
  "buildSources.linkServicesTitle": {
    message: "关联现有服务",
    description: "Section heading for optional initial serviceIds linking",
  },
  "buildSources.linkServicesDescription": {
    message:
      "可选：立即关联现有的 Web 服务、私有服务、后台工作进程或定时任务。静态站点不支持使用构建源。",
    description: "Section description for optional initial serviceIds linking",
  },
  "buildSources.linkServicesEmpty": {
    message: "此工作区暂无可关联的服务。",
    description: "Empty message when workspace has no linkable services",
  },
  "buildSources.projectSectionTitle": {
    message: "构建源",
    description: "Heading of the Build Sources section on Project Overview",
  },
  "buildSources.projectLoadError": {
    message: "无法加载此项目的构建源。",
    description: "Error text inside Project Overview Build Sources section",
  },
  "buildSources.projectEmptyDescription": {
    message: "此项目下暂无构建源。",
    description: "Empty state text inside Project Overview Build Sources section",
  },
  "buildSources.viewBuildSource": {
    message: "打开构建源",
    description: "Button navigating to a newly created Build Source detail page",
  },
  "buildSources.detailTabsLabel": {
    message: "构建源分区",
    description: "Accessible label for the Build Source detail tab navigation",
  },
  "buildSources.tabBuilds": {
    message: "构建",
    description: "Tab label for Build Source build history",
  },
  "buildSources.tabServices": {
    message: "服务",
    description: "Tab label for Build Source linked services",
  },
  "buildSources.tabEnvironment": {
    message: "环境变量",
    description: "Tab label for Build Source build-time environment",
  },
  "buildSources.tabSettings": {
    message: "设置",
    description: "Tab label for Build Source settings and danger zone",
  },
  "buildSources.triggerResultSkippedTitle_other": {
    message: "已跳过 {count} 个关联服务",
    description: "Plural alert heading when triggerBuild returns skippedServices",
  },
  "buildSources.skippedReasonSuspended": {
    message: "已暂停",
    description: "Badge label when a service was skipped because it is suspended",
  },
  "buildSources.buildStatusSucceeded": {
    message: "成功",
    description: "Build status badge for succeeded builds",
  },
  "buildSources.buildStatusFailed": {
    message: "失败",
    description: "Build status badge for failed builds",
  },
  "buildSources.buildStatusCanceled": {
    message: "已取消",
    description: "Build status badge for canceled builds",
  },
  "buildSources.buildStatusInProgress": {
    message: "构建中",
    description: "Build status badge for in-progress builds",
  },
  "buildSources.buildStatusCreated": {
    message: "排队中",
    description: "Build status badge for newly queued builds",
  },
  "buildSources.buildStatusUnknown": {
    message: "未知",
    description: "Fallback build status badge",
  },
  "buildSources.buildsEmptyTitle": {
    message: "暂无构建记录",
    description: "Empty state heading on the Builds tab",
  },
  "buildSources.buildsEmptyGitDescription": {
    message: "手动触发构建或推送到跟踪分支，即可生成首个构建产物。",
    description: "Empty state description on Builds tab for Git build sources",
  },
  "buildSources.buildsEmptyImageDescription": {
    message: "Docker 镜像构建源会在关联服务部署时记录镜像版本。",
    description: "Empty state description on Builds tab for image build sources",
  },
  "buildSources.buildsRefreshError": {
    message: "无法刷新构建列表，当前显示缓存结果。",
    description: "Inline error banner when polling builds fails over cached rows",
  },
  "buildSources.buildsLoadMore": {
    message: "加载更多构建",
    description: "Pagination button loading older builds",
  },
  "buildSources.colBuildId": {
    message: "构建 ID",
    description: "Table header for build ID column",
  },
  "buildSources.colStatus": {
    message: "状态",
    description: "Table header for build status column",
  },
  "buildSources.colArtifact": {
    message: "提交 / 镜像",
    description: "Table header for commit SHA or image digest column",
  },
  "buildSources.colDuration": {
    message: "耗时",
    description: "Table header for build duration column",
  },
  "buildSources.colDeploys": {
    message: "部署",
    description: "Table header for fan-out deploys count column",
  },
  "buildSources.colStarted": {
    message: "开始时间",
    description: "Table header for build start timestamp column",
  },
  "buildSources.buildDeploysCount_other": {
    message: "{count} 次部署",
    description: "Plural badge count of fan-out deploys on a build",
  },
  "buildSources.buildSkippedCount_other": {
    message: "跳过 {count} 个",
    description: "Plural badge count of skipped services on a build",
  },
  "buildSources.backToBuilds": {
    message: "返回构建列表",
    description: "Back link from Build Detail to the Builds tab",
  },
  "buildSources.copyBuildId": {
    message: "复制构建 ID",
    description: "Accessible label for copying a bld- ID",
  },
  "buildSources.buildDetailSubtitle": {
    message: "{name} 的构建",
    description: "Subtitle under the bld- ID on Build Detail",
  },
  "buildSources.buildDetailRefreshError": {
    message: "无法刷新构建详情，当前显示上次加载的状态。",
    description: "Inline error banner when build detail polling fails",
  },
  "buildSources.factStarted": {
    message: "开始时间",
    description: "Fact label for build start timestamp",
  },
  "buildSources.factCommit": {
    message: "提交",
    description: "Fact label for build commit SHA",
  },
  "buildSources.copyImageReference": {
    message: "复制镜像引用",
    description: "Accessible name for copying the full built image reference",
  },
  "buildSources.factArtifact": {
    message: "产物",
    description: "Fact label for built image reference and digest",
  },
  "buildSources.imageBuildLogsNotice": {
    message: "Docker 镜像构建源直接复用已有镜像，不会产生构建日志。",
    description: "Notice shown on Build Detail for image-backed build sources",
  },
  "buildSources.servicesTabTitle": {
    message: "关联服务",
    description: "Heading of the Linked Services tab",
  },
  "buildSources.servicesTabDescription": {
    message: "关联到此构建源的服务将部署其构建生成的产物。",
    description: "Description of the Linked Services tab",
  },
  "buildSources.linkExistingService": {
    message: "关联现有服务",
    description: "Button opening the Link Existing Service dialog",
  },
  "buildSources.servicesEmptyTitle": {
    message: "暂无关联服务",
    description: "Empty state heading on Linked Services tab",
  },
  "buildSources.servicesEmptyDescription": {
    message: "将现有的 Web 服务、私有服务、后台工作进程或定时任务关联到此构建源以共享构建。",
    description: "Empty state description on Linked Services tab",
  },
  "buildSources.autoDeployOn": {
    message: "自动部署已开启",
    description: "Badge indicating a linked service auto-deploys new builds",
  },
  "buildSources.autoDeployOff": {
    message: "自动部署已关闭",
    description: "Badge indicating a linked service requires manual deploys",
  },
  "buildSources.changeOrUnlinkSource": {
    message: "更改来源",
    description: "Link to a service's settings page to switch or unlink its source",
  },
  "buildSources.linkDialogTitle": {
    message: "关联现有服务",
    description: "Heading of the Link Existing Service dialog",
  },
  "buildSources.linkDialogDescription": {
    message: "将工作区中的现有服务关联到“{name}”。关联操作仅保存配置，不会立即触发部署。",
    description: "Description of the Link Existing Service dialog",
  },
  "buildSources.linkDialogNoEligible": {
    message: "此工作区中所有符合条件的服务均已关联，或尚无可用服务。",
    description: "Message when no linkable unlinked services exist",
  },
  "buildSources.linkDialogServiceLabel": {
    message: "服务",
    description: "Select label in Link Existing Service dialog",
  },
  "buildSources.linkDialogServicePlaceholder": {
    message: "选择一个服务…",
    description: "Select placeholder in Link Existing Service dialog",
  },
  "buildSources.linkDialogStartCommandHint": {
    message: "原生运行时构建源必填，用于指定服务的启动命令。",
    description: "Help text for startCommand input in Link Existing Service dialog",
  },
  "buildSources.linkDialogSubmit": {
    message: "关联服务",
    description: "Submit button label in Link Existing Service dialog",
  },
  "buildSources.envImageUnsupportedTitle": {
    message: "Docker 镜像构建源不支持构建时环境配置",
    description: "Fallback heading if an image build source visits /environment",
  },
  "buildSources.envImageUnsupportedBody": {
    message: "只有基于 Git 的构建源会在构建时使用环境变量和机密文件。",
    description: "Fallback body if an image build source visits /environment",
  },
  "buildSources.envSaveNote": {
    message: "“仅保存”会在下次构建时应用更改，“保存并重新构建”会立即开始构建。",
    description: "Top note on Build-time Environment tab: what its two save choices do (w1/m700)",
  },
  "buildSources.envVarsDescription": {
    message: "在此构建源执行构建时可用，更改将在下次构建时生效。",
    description: "Environment Variables card description on Build-time Environment tab",
  },
  "buildSources.envGroupsPanelDescription": {
    message: "关联到构建时的工作区级环境组。更改将在下次构建时生效，不会触发部署。",
    description: "Environment Groups card description on Build-time Environment tab",
  },
  "buildSources.envGroupsNoneLinked": {
    message: "此构建源尚未关联任何环境组。",
    description: "Empty state when no env groups are linked to a build source",
  },
  "buildSources.settingsIdentityTitle": {
    message: "标识与范围",
    description: "Heading of read-only identity card on Settings tab",
  },
  "buildSources.settingsIdentityDescription": {
    message: "此构建源的不可变标识与所属范围。",
    description: "Description of read-only identity card on Settings tab",
  },
  "buildSources.settingsFieldId": {
    message: "构建源 ID",
    description: "Label for read-only bds- ID field on Settings tab",
  },
  "buildSources.settingsConfigTitle": {
    message: "构建配置",
    description: "Heading of editable settings card on Settings tab",
  },
  "buildSources.settingsNoBuildNote": {
    message: "保存设置只会更新此构建源，不会自动触发构建。",
    description: "Inline note explaining Settings edits do not rebuild",
  },
  "buildSources.settingsFieldRepoUrl": {
    message: "仓库 URL",
    description: "Input label for Git repository URL on Settings tab",
  },
  "buildSources.settingsInvalidRepoUrl": {
    message: "请输入有效的 Git 仓库 URL。",
    description: "Validation error for malformed repo URL on Settings tab",
  },
  "buildSources.settingsInvalidImageUrl": {
    message: "请输入有效的 Docker 镜像地址。",
    description: "Validation error for malformed image URL on Settings tab",
  },
  "buildSources.settingsSaveButton": {
    message: "保存更改",
    description: "Submit button label on Settings tab",
  },
  "buildSources.settingsSaving": {
    message: "正在保存…",
    description: "Submit button label while updateBuildSource is in flight",
  },
  "buildSources.dangerZoneTitle": {
    message: "危险区域",
    description: "Heading of Delete Build Source card on Settings tab",
  },
  "buildSources.dangerZoneDescription": {
    message: "永久删除此构建源及其构建时配置。此操作无法撤销。",
    description: "Description of Delete Build Source card",
  },
  "buildSources.deleteBlockedTitle_other": {
    message: "请先取消关联 {count} 个服务再删除",
    description: "Plural alert heading blocking delete when services remain linked",
  },
  "buildSources.deleteBlockedDescription": {
    message: "当仍有服务引用此构建源时无法删除。请先将每个关联服务切换到其他来源：",
    description: "Explanation under delete-blocked alert",
  },
  "buildSources.deleteButton": {
    message: "删除构建源",
    description: "Destructive button opening the delete confirmation dialog",
  },
  "buildSources.deleteConfirmTitle": {
    message: "删除“{name}”？",
    description: "Title of Delete Build Source confirmation dialog",
  },
  "buildSources.deleteConfirmBody": {
    message: "此操作将永久删除该构建源及其构建时环境，构建记录和相关配置均无法恢复。",
    description: "Body of Delete Build Source confirmation dialog",
  },
  "buildSources.deleteConfirmPrompt": {
    message: "请在下方输入 {phrase} 以确认。",
    description: "Sudo command prompt inside Delete Build Source confirmation dialog",
  },
  "buildSources.deleteConfirmButton": {
    message: "删除构建源",
    description: "Confirm action label inside Delete Build Source confirmation dialog",
  },
  "buildSources.rebuildAndDeploy": {
    message: "重新构建并部署",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the dialog's title, and the button on a failed build's deploy page that opens it",
  },
  "buildSources.rebuildDialogDescription": {
    message: "bex 会将 {name} 的最新提交构建一次，然后部署到你选择的每个服务。",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): what the dialog does; {name} is the Build Source's name, shown in bold",
  },
  "buildSources.linkedServicesLoading": {
    message: "正在加载关联服务",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): accessible name of the linked services table while its rows load",
  },
  "buildSources.linkedColumnBuild": {
    message: "构建",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): column heading for the build each linked service runs now",
  },
  "buildSources.linkedThisService": {
    message: "此服务",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): badge beside the name of the service whose deploy page opened the dialog",
  },
  "buildSources.linkedBuildsBehind_other": {
    message: "落后 {count} 个",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): badge beside a linked service's running build, counting the Build Source's newer succeeded builds",
  },
  "buildSources.linkedSelectService": {
    message: "部署到 {name}",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): accessible name of a linked service's checkbox; {name} is the service's name",
  },
  "buildSources.deployResultStarting": {
    message: "正在启动",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): a selected service's status while the build and its deploys are being started",
  },
  "buildSources.deployResultStarted": {
    message: "部署已开始",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): a service's status once its deploy was started",
  },
  "buildSources.deployResultNotStarted": {
    message: "未开始",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): a service's status when its deploy was not started; the reason is in its tooltip",
  },
  "buildSources.deployResultQueued": {
    message: "排队中",
    description: "Build and deploy dialogs (w41/003, Render's BuildAndDeployLinkedServices): a service's status when its deploy waits behind one in progress; the reason is in its tooltip",
  },
  "buildSources.deployQueuedReason": {
    message: "此服务有一个正在进行的部署。工作区的重叠部署策略为“等待”，因此此部署会在那个部署结束后开始。",
    description: "Build and deploy dialogs (w41/003, Render's BuildAndDeployLinkedServices): tooltip on a queued service's status, why its deploy waits",
  },
  "buildSources.deployNotStartedSuspended": {
    message: "此服务已暂停，因此未部署。",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): why a service's deploy did not start, when the build skipped it as suspended",
  },
  "buildSources.deployNotStartedShutOff": {
    message: "此服务目前已停用部署，因此未部署。",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): why a service's deploy did not start, when its deploys are shut off (Render's DEPLOYS_SHUT_OFF)",
  },
  "buildSources.deployNotStartedUnknown": {
    message: "无法为此服务启动部署。",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): why a service's deploy did not start, when the answer gives no reason",
  },
  "buildSources.deployBlockedResumeService": {
    message: "恢复此服务后才能向其部署构建。",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a service its owner suspended",
  },
  "buildSources.deployBlockedResumeCronJob": {
    message: "恢复此定时任务后才能向其部署构建。",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a cron job its owner suspended",
  },
  "buildSources.deployBlockedByPlatformService": {
    message: "bex 已暂停此服务，因此无法向其部署构建。",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a service bex suspended (billing or a crash loop)",
  },
  "buildSources.deployBlockedByPlatformCronJob": {
    message: "bex 已暂停此定时任务，因此无法向其部署构建。",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a cron job bex suspended (billing or a crash loop)",
  },
  "buildSources.deployBlockedSuspendedService": {
    message: "此服务已暂停，因此无法向其部署构建。",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a suspended service, when nothing says who suspended it",
  },
  "buildSources.deployBlockedSuspendedCronJob": {
    message: "此定时任务已暂停，因此无法向其部署构建。",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a suspended cron job, when nothing says who suspended it",
  },
  "buildSources.rebuildBuildError": {
    message: "无法启动构建。",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error when the build could not be started and the server gave no reason worth showing",
  },
  "buildSources.rebuildNotStarted_other": {
    message: "{count} 个部署未开始。",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error counting the selected services whose deploy did not start",
  },
  "buildSources.linkedServicesLoadError": {
    message: "无法加载关联到此构建源的服务。",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error when the linked services could not be read, beside Try again",
  },
  "buildSources.linkedServicesGone": {
    message: "此构建源已不存在，或你无权查看。",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error when the Build Source was deleted or the member may not read it",
  },
  "buildSources.rebuildSubmitNone": {
    message: "部署服务",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the disabled submit button when no service is selected",
  },
  "buildSources.rebuildSubmit_other": {
    message: "部署 {count} 个服务",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the submit button, counting the selected services whose deploy has not started",
  },
  "buildSources.rebuildSubmitting": {
    message: "正在启动部署",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the submit button while the build and its deploys are being started",
  },
  "buildSources.rebuildStarted_other": {
    message: "已开始 {count} 个部署",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): toast after every selected service's deploy started, counting them",
  },
  "buildSources.rebuildQueued_other": {
    message: "已将 {count} 个部署排在进行中的部署之后",
    description: "Build and deploy dialogs (w41/003, Render's toast): toast when every chosen deploy queued behind one in progress, counting them",
  },
  "buildSources.rebuildStartedAndQueued_other": {
    message: "已开始 {started}，并将 {count} 个排在进行中的部署之后",
    description: "Build and deploy dialogs (w41/003, Render's toast): toast when some chosen deploys started and the rest queued behind one in progress; {started} is rebuildStartedCount, {count} the queued ones",
  },
  "buildSources.rebuildStartedCount_other": {
    message: "{count} 个部署",
    description: "Build and deploy dialogs (w41/003, Render's toast): the started deploys inside rebuildStartedAndQueued, counting them; a language may carry its verb here so it agrees with the count",
  },
  "buildSources.linkServices": {
    message: "关联服务",
    description: "Button opening Render's multi-select Link services modal on the Build Source Services tab (w36/m838)",
  },
  "buildSources.linkCapReachedTooltip": {
    message: "一个构建源最多可关联 {max} 个服务。",
    description: "Tooltip when a Build Source has reached Render's 150-linked-services limit",
  },
  "buildSources.linkServicesModalTitle": {
    message: "关联服务",
    description: "Heading of the Build Source Link services modal",
  },
  "buildSources.linkServicesModalDescription": {
    message: "选择要关联到“{name}”的服务。",
    description: "Description of the Build Source Link services modal",
  },
  "buildSources.linkServicesLoadError": {
    message: "无法加载工作区服务。",
    description: "Error alert when the Link services modal fails to load workspace services",
  },
  "buildSources.linkServicesSearchPlaceholder": {
    message: "搜索服务…",
    description: "Search input placeholder in the Build Source Link services modal",
  },
  "buildSources.linkServicesClearSearch": {
    message: "清除搜索",
    description: "Accessible label for the button that clears the Link services search box",
  },
  "buildSources.linkTableSelectAll": {
    message: "全选符合条件的服务",
    description: "Accessible label for the header checkbox in the Link services table",
  },
  "buildSources.linkTableSelectService": {
    message: "选择 {name}",
    description: "Accessible label for a service row checkbox in the Link services table",
  },
  "buildSources.linkTableService": {
    message: "服务",
    description: "Service column header in the Link services modal table",
  },
  "buildSources.linkTableEnvironment": {
    message: "环境",
    description: "Environment column header in the Link services modal table",
  },
  "buildSources.linkTableAutoDeploy": {
    message: "自动部署",
    description: "Auto-deploy column header in the Link services modal table",
  },
  "buildSources.linkTableAutoDeployOn": {
    message: "开启",
    description: "Auto-deploy enabled badge in the Link services modal table",
  },
  "buildSources.linkTableAutoDeployOff": {
    message: "关闭",
    description: "Auto-deploy disabled badge in the Link services modal table",
  },
  "buildSources.linkServicesNoEligible": {
    message: "没有可关联的服务。",
    description: "Empty state in the unsearched Link services modal when no eligible services exist",
  },
  "buildSources.linkServicesNoSearchResults": {
    message: "没有匹配的服务。",
    description: "Empty state when search matches no services in the Link services modal",
  },
  "buildSources.linkNotSeeingService": {
    message: "没有看到某个服务？{summary}",
    description: "Summary sentence below the unsearched Link services table counting ineligible service reasons",
  },
  "buildSources.ineligibleAlreadyLinkedThis": {
    message: "已关联到此构建源",
    description: "Ineligibility reason when a service is already linked to the current Build Source",
  },
  "buildSources.ineligibleAlreadyLinkedOther": {
    message: "已关联到其他构建源",
    description: "Ineligibility reason when a service is already linked to another Build Source",
  },
  "buildSources.ineligibleDifferentProject": {
    message: "位于其他项目中",
    description: "Ineligibility reason when a service belongs to a different project than a project-scoped Build Source",
  },
  "buildSources.ineligibleNotInProject": {
    message: "不在任何项目中",
    description: "Ineligibility reason when a service is not in any project while the Build Source is project-scoped",
  },
  "buildSources.ineligibleDifferentRuntime": {
    message: "使用的运行时与此构建源不同",
    description: "Ineligibility reason when a service's runtime is incompatible with the Build Source's runtime",
  },
  "buildSources.ineligibleNoStartCommand": {
    message: "没有启动命令",
    description: "Ineligibility reason when a service has no start command for a native Git Build Source",
  },
  "buildSources.ineligibleStaticSite": {
    message: "静态站点无法关联到构建源",
    description: "Ineligibility reason for static site services in the Link services modal",
  },
  "buildSources.ineligibleNoPermission": {
    message: "你没有权限更改此服务",
    description: "Ineligibility reason when the caller lacks permission to modify a service (including non-Admins on a Protected Environment)",
  },
  "buildSources.linkProtectedEnvWarning": {
    message: "构建源不受受保护环境控制约束。任何有权访问此构建源的成员都可以影响 {environments} 中的部署内容。",
    description: "Inline warning banner in Link services modal when one or more selected services belong to a Protected Environment",
  },
  "buildSources.linkFooterDeploy_other": {
    message: "{count} 个服务将立即部署",
    description: "Footer status in Link services modal when selected services will deploy immediately",
  },
  "buildSources.linkFooterDeployNone": {
    message: "没有服务会立即部署",
    description: "Footer status in Link services modal when no selected service will deploy immediately",
  },
  "buildSources.linkServicesSubmit_other": {
    message: "关联 {count} 个服务",
    description: "Submit button label in Link services modal when services are selected",
  },
  "buildSources.linkBatchLinked_other": {
    message: "已关联 {count} 个服务",
    description: "Toast title after batch-linking services to a Build Source",
  },
  "buildSources.linkBatchDeploying_other": {
    message: "{count} 个正在部署",
    description: "Batch link summary clause when linked services started deploying",
  },
  "buildSources.linkBatchAutoDeployOff_other": {
    message: "{count} 个未开启自动部署",
    description: "Batch link summary clause when linked services have auto-deploy disabled",
  },
  "buildSources.linkBatchSuspended_other": {
    message: "{count} 个已暂停",
    description: "Batch link summary clause when linked services are suspended",
  },
  "buildSources.linkBatchFailedTitle_other": {
    message: "{count} 个服务未能关联",
    description: "Inline error alert title when services failed to link in a batch",
  },
  "buildSources.manualBuild": {
    message: "手动构建",
    description: "Manual Build menu (w2/m862, Render's Manual Build on a git Build Source): the menu button on a git Build Source's page",
  },
  "buildSources.buildLatestCommit": {
    message: "构建最新提交",
    description: "Manual Build menu (w2/m862, Render's Manual Build on a git Build Source): the entry that builds the branch's latest commit at once and deploys it to the linked services with Auto-Deploy on; also the Builds tab's empty-state button",
  },
  "buildSources.buildSpecificCommit": {
    message: "构建指定提交",
    description: "Manual Build menu (w2/m862, Render's Manual Build on a git Build Source): the entry, and the title of its dialog, that builds a chosen commit",
  },
  "buildSources.clearCacheAndBuild": {
    message: "清除构建缓存并构建",
    description: "Manual Build menu (w2/m862, Render's Manual Build on a git Build Source): the entry, and the title of its dialog, that builds the latest commit without the build cache",
  },
  "buildSources.buildCommitDescription": {
    message: "从任意分支选择一个提交，然后选择要将它部署到的关联服务。",
    description: "Build a specific commit dialog (w2/m862, Render's): the commit step's description",
  },
  "buildSources.buildCommitClearCache": {
    message: "清除构建缓存",
    description: "Build a specific commit dialog (w2/m862, Render's): the checkbox that builds the chosen commit without the build cache",
  },
  "buildSources.buildNext": {
    message: "下一步",
    description: "Build a specific commit dialog (w2/m862, Render's): the button from the commit step to the linked services step",
  },
  "buildSources.buildBack": {
    message: "返回",
    description: "Build a specific commit dialog (w2/m862, Render's): the button from the linked services step back to the commit step",
  },
  "buildSources.buildCommitServicesDescription": {
    message: "bex 会将 {name} 的提交 {commit} 构建一次，然后部署到你选择的每个服务。",
    description: "Build a specific commit dialog (w2/m862, Render's): the linked services step's description; {commit} is the chosen commit's short SHA, shown as code, and {name} the Build Source's name, shown in bold",
  },
  "buildSources.clearCacheServicesDescription": {
    message: "bex 会清除构建缓存，将 {name} 的最新提交构建一次，然后部署到你选择的每个服务。",
    description: "Clear build cache & build dialog (w2/m862, Render's): the dialog's description; {name} is the Build Source's name, shown in bold",
  },
  "buildSources.buildAndDeploySubmit_other": {
    message: "构建并部署到 {count} 个服务",
    description: "Build a specific commit and Clear build cache & build dialogs (w2/m862, Render's): the submit button, counting the selected services the build deploys to",
  },
  "buildSources.buildCommitSubmit": {
    message: "构建提交",
    description: "Build a specific commit dialog (w2/m862, Render's): the submit button when no service is selected: the commit builds and deploys nowhere",
  },
  "buildSources.buildSubmit": {
    message: "构建",
    description: "Clear build cache & build dialog (w2/m862, Render's): the submit button when no service is selected: the build deploys nowhere",
  },
  "buildSources.buildSubmittingBuild": {
    message: "正在启动构建",
    description: "Build a specific commit and Clear build cache & build dialogs (w2/m862, Render's): the submit button while a build that deploys nowhere is starting",
  },
  "buildSources.commitsTitle": {
    message: "提交",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): the section's heading",
  },
  "buildSources.commitsSearchPlaceholder": {
    message: "搜索提交…",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): the search box's placeholder and accessible name",
  },
  "buildSources.commitsLoading": {
    message: "正在加载提交",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): accessible name of the loading frame",
  },
  "buildSources.commitsLoadErrorTitle": {
    message: "无法加载提交",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): title when the commits could not be read",
  },
  "buildSources.commitsLoadErrorBody": {
    message: "出了点问题，请重试。",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): body when the read failed on the way to bex",
  },
  "buildSources.commitsProviderErrorBody": {
    message: "无法从你的 Git 提供商获取 {branch} 上的提交，请重试。",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): body when the git provider gave no commits; {branch} is the source's branch",
  },
  "buildSources.commitsEmptyTitle": {
    message: "未找到提交",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): title when the branch has no commits",
  },
  "buildSources.commitsEmptyBody": {
    message: "{branch} 上的最近提交将显示在这里。",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): body when the branch has no commits; {branch} is the source's branch",
  },
  "buildSources.linkedTitle": {
    message: "关联服务",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): the section's heading",
  },
  "buildSources.linkedSearchPlaceholder": {
    message: "搜索服务…",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): the search box's placeholder and accessible name; it searches the services' names and triggers",
  },
  "buildSources.linkedColService": {
    message: "服务",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): column heading: the service the build deployed to",
  },
  "buildSources.linkedColTrigger": {
    message: "触发方式",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): column heading: what triggered the deploy",
  },
  "buildSources.linkedColDeployed": {
    message: "部署时间",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): column heading: when the deploy was triggered",
  },
  "buildSources.linkedEmptyTitle": {
    message: "暂无关联服务",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): title when no service has deployed the build",
  },
  "buildSources.linkedEmptyBody": {
    message: "部署此构建的服务将显示在这里。",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): body when no service has deployed the build",
  },
  "buildSources.linkedTriggerManual": {
    message: "手动",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy a person started from the dashboard",
  },
  "buildSources.linkedTriggerAutoDeploy": {
    message: "自动部署",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy a new commit started (the Auto-Deploy setting's name)",
  },
  "buildSources.linkedTriggerApi": {
    message: "API",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy started through the API when its client is unknown (keep API as is)",
  },
  "buildSources.linkedTriggerDeployHook": {
    message: "部署钩子",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy the service's deploy hook started",
  },
  "buildSources.linkedTriggerFirstDeploy": {
    message: "首次部署",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a service's first deploy",
  },
  "buildSources.linkedTriggerRollback": {
    message: "回滚",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a rollback",
  },
  "buildSources.linkedTriggerEnvUpdated": {
    message: "环境已更新",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy an environment change started",
  },
  "buildSources.linkedTriggerConfigUpdated": {
    message: "配置已更新",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy a settings change started",
  },
  "buildSources.linkedTriggerMaintenance": {
    message: "维护",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy the platform started for maintenance",
  },
  "buildSources.linkedTriggerBlueprint": {
    message: "Blueprint",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy a Blueprint sync started",
  },
  "buildSources.linkedTriggerResumed": {
    message: "已恢复",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy resuming a suspended service started",
  },
  "buildSources.deployNoBuilds": {
    message: "此构建源还没有可部署的构建。",
    description: "Build Source Services tab row menu (w35/m1082, Render's bce): tooltip when the source has no builds yet",
  },
  "buildSources.deployLatestInProgress": {
    message: "最新构建仍在进行中。",
    description: "Build Source Services tab row menu (w35/m1082, Render's xce): tooltip on Deploy latest build while the newest build is still running",
  },
  "buildSources.deployLatestUnavailable": {
    message: "无法部署最新构建。请改为部署特定构建。",
    description: "Build Source Services tab row menu (w35/m1082, Render's xce): tooltip on Deploy latest build when the newest build failed or was canceled",
  },
  "buildSources.deployBuildToServiceBody": {
    message: "向 {name} 部署特定构建。",
    description: "Build Source Services tab Deploy a specific build dialog (w35/m1082, Render's xle): description naming the target service {name}",
  },
  "buildSources.deployingBuildToast": {
    message: "正在将构建部署到 {name}。",
    description: "Build Source Services tab row menu (w35/m1082, Render's nue): success toast after deploying a build to {name}",
  },
  "buildSources.deployingBuildView": {
    message: "查看部署",
    description: "Build Source Services tab row menu (w35/m1082, Render's nue): action button on the deployingBuildToast opening the new deploy",
  },
};

export default zhBuildSources;

const zhBlueprints: Record<string, string> = {
  "blueprints.resourceType": "蓝图",
  // --- List page ---
  "blueprints.pageTitle": "蓝图",
  "blueprints.cardTitle": "蓝图",
  "blueprints.colName": "名称",
  "blueprints.colRepo": "仓库",
  "blueprints.colBranch": "分支",
  "blueprints.colStatus": "状态",
  "blueprints.colUpdated": "最近更新",
  // --- Create action ---
  "blueprints.createButton": "新建蓝图实例",
  "blueprints.createTitle": "新建蓝图实例",
  "blueprints.createDescription":
    "连接一个包含 render.yaml 的仓库，创建并同步整套服务堆栈。",
  "blueprints.createSourceTitle": "连接仓库",
  "blueprints.createBranchLabel": "分支",
  "blueprints.createBranchPlaceholder": "main",
  "blueprints.createBranchHint": "包含 render.yaml 文件的仓库分支。",
  "blueprints.createPathLabel": "蓝图路径",
  "blueprints.createNamePlaceholder": "my-stack",
  "blueprints.createPathPlaceholder": "render.yaml",
  "blueprints.createPathHint":
    "蓝图文件在仓库中的路径——任何 .yaml/.yml 文件均可（例如 infra/bex/stack.yaml）。默认为仓库根目录下的 render.yaml。",
  "blueprints.createNameLabel": "蓝图名称",
  "blueprints.createNameTaken":
    "此工作区中已有名为 {name} 的蓝图。请换一个名称。",
  "blueprints.createAction": "部署蓝图",
  "blueprints.createCancel": "取消",
  "blueprints.createSuccess": "蓝图已创建",
  "blueprints.createError": "蓝图创建失败",
  // --- Pre-create review (Render's "Review Blueprint configurations") ---
  "blueprints.previewTitle": "预览蓝图配置",
  "blueprints.previewSelectSource":
    "选择仓库与分支后，可在部署前预览蓝图文件。",
  "blueprints.previewLoading": "正在从仓库获取 {path}…",
  "blueprints.previewNotFoundTitle": "未找到蓝图文件",
  "blueprints.previewNotFoundBody": "在 {branch} 分支上未找到蓝图文件 {path}。",
  "blueprints.previewFileNotFoundTitle": "未找到 Blueprint 文件",
  "blueprints.previewFileNotFoundBody":
    "分支 {branch} 上不存在 {path}。请检查路径，或将该文件提交到该分支。",
  "blueprints.previewFileTooLargeTitle": "Blueprint 文件过大",
  "blueprints.previewFileTooLargeBody":
    "{path} 超过 1 MiB 的 Blueprint 大小上限。请将其缩小到上限以下，然后重试。",
  "blueprints.previewBranchNotFoundTitle": "未找到分支",
  "blueprints.previewBranchNotFoundBody": "该仓库中不存在分支 {branch}。",
  "blueprints.previewRepoNotFoundTitle": "未找到仓库",
  "blueprints.previewRepoNotFoundBody":
    "该仓库不存在，或 bex 的 GitHub 应用无权访问。请检查仓库以及该应用被授予的仓库范围。",
  "blueprints.previewAccessDeniedTitle": "访问被拒绝",
  "blueprints.previewAccessDeniedBody":
    "bex 的 GitHub 应用无权读取该仓库。请重新检查安装及其授权的仓库。",
  "blueprints.previewPublicRepoNotFoundBody":
    "该仓库在 {host} 上不存在，或不是公开仓库。bex 在该平台上只从公开仓库读取 Blueprint。",
  "blueprints.previewPublicAccessDeniedBody":
    "{host} 拒绝了 bex 读取该仓库。bex 在该平台上只从公开仓库读取 Blueprint。",
  "blueprints.previewHostUnsupportedTitle": "不支持的 Git 托管平台",
  "blueprints.previewHostUnsupportedBody":
    "与 Render 一样，bex 从 github.com、gitlab.com 或 bitbucket.org 上的公开仓库读取 Blueprint。{host} 不在其中。",
  "blueprints.previewRateLimitedTitle": "{host} 正在限流 bex",
  "blueprints.previewRateLimitedBody":
    "当前对 {host} 的请求过多，请几分钟后重试。",
  "blueprints.previewAmbiguousTitle": "存在两个 Blueprint 文件",
  "blueprints.previewAmbiguousBody":
    "该仓库在分支 {branch} 上同时存在 render.yaml 和 bex.yml。请删除其中一个，或在上方显式指定文件。",
  "blueprints.previewUnavailableTitle": "无法连接 {host}",
  "blueprints.previewUnavailableBody":
    "bex 无法从 {host} 读取 Blueprint 文件，请几分钟后重试。",
  "blueprints.previewInvalidPathExtension":
    "Blueprint 路径必须是 .yaml 或 .yml 文件。",
  "blueprints.previewInvalidPathShape":
    "Blueprint 路径必须是干净的仓库相对路径（不能以斜杠开头，不能包含 ..）。",
  "blueprints.previewRetry": "重试",
  "blueprints.takeoverResourceTitle": "接管 “{name}”？",
  "blueprints.takeoverResourceBody":
    "{kind} “{name}” 由 Blueprint {owner} 管理。继续将把它转移到此 Blueprint。请输入下方命令以继续。",
  "blueprints.takeoverResourceBodyOtherOwner":
    "{kind} “{name}” 由另一个 Blueprint 管理。继续将把它转移到此 Blueprint。请输入下方命令以继续。",
  "blueprints.previewConflictBody":
    "其中部分资源已由另一个 Blueprint 管理。部署会把它们转移到此 Blueprint；下一步会确认具体接管的内容。",
  "blueprints.previewConflict": "已被占用 — 部署将接管",
  "blueprints.previewMatchTitle": "工作区中已有同名资源",
  "blueprints.previewMatchBody":
    "此蓝图中的部分资源与工作区中已有的资源同名。部署时会新建资源，并在每个名称后加上后缀“-{suffix}”，已有的资源不会改动。",
  "blueprints.previewMatchListLabel": "工作区中已有：",
  "blueprints.previewInvalid": "蓝图文件存在错误",
  "blueprints.fileWarnings": "蓝图文件存在警告",
  "blueprints.previewValid_other": "蓝图文件解析成功 — 将变更 {count} 个资源。",
  "blueprints.previewValidEnvironments_other":
    "蓝图文件解析成功 — 将变更 {count} 个环境。",
  "blueprints.previewValidWithEnvironments_other":
    "蓝图文件解析成功 — 将变更 {count} 个资源和{environments}。",
  "blueprints.previewEnvironmentCount_other": "{count} 个环境",
  "blueprints.errorAtLineColumn": "第 {line} 行，第 {column} 列",
  "blueprints.errorAtLine": "第 {line} 行",
  "blueprints.previewNoChanges":
    "蓝图文件解析成功 — 没有变更，所有资源都已与此文件一致。",
  "blueprints.previewOpCreate": "创建",
  "blueprints.previewOpUpdate": "更新",
  "blueprints.previewOpAssociate": "关联",
  "blueprints.previewOpNoop": "无变更",
  "blueprints.previewOpError": "无法应用",
  "blueprints.previewChangedFields": "变更：{fields}",
  "blueprints.previewRenameDisk": "将 {resource} 的磁盘从 {from} 重命名为 {to}",
  "blueprints.previewKindService": "服务",
  "blueprints.previewKindPostgres": "Postgres",
  "blueprints.previewKindKeyValue": "Key Value",
  "blueprints.previewKindEnvGroup": "环境组",
  "blueprints.previewKindBuildSource": "构建源",
  "blueprints.previewKindEnvironment": "环境",
  "blueprints.previewServices": "服务",
  "blueprints.previewDatabases": "数据库",
  "blueprints.previewKeyValue": "Key Value",
  "blueprints.previewEnvGroups": "环境组",
  "blueprints.previewManualSyncNote":
    "bex 收不到此仓库的推送，此后蓝图文件的更改不会自动同步。请在每次更改后同步蓝图，或通过 GitHub 应用连接此仓库。",
  "blueprints.regionsDataCenter_other":
    "此文件中设为 {regions} 的资源都在 bex 位于{dataCenter}的数据中心运行。",
  "blueprints.previewAutoSyncNote":
    "此后该分支上蓝图文件的所有更新都会自动同步。创建后可暂停自动同步。",
  "blueprints.previewError": "无法加载蓝图预览。",
  // --- sync:false secret prompts (w8/m21, Render's create-time prompt) ---
  "blueprints.promptTitle": "机密值",
  "blueprints.promptServiceGroup": "{service} 机密值",
  "blueprints.promptHint":
    "此蓝图声明了 sync: false 的环境变量——其值只存于 bex，不入仓库。现在填写；仅在首次创建时写入，后续同步不会覆盖。",
  "blueprints.promptEmptyWarning":
    "留空的值将不会设置——服务可能启动失败，可稍后在其 Environment 页补填。",
  "blueprints.promptGenerate": "生成",
  "blueprints.promptGenerateFor": "为 {key} 生成值",
  "blueprints.promptShowValue": "显示 {key}",
  "blueprints.promptHideValue": "隐藏 {key}",
  // --- Estimated pricing (Render's Blueprint pricing panel, w8/m18) ---
  "blueprints.pricingTitle": "预估价格",
  "blueprints.pricingSubtitle": "计算费用按秒计费。账单在每月初生成。",
  "blueprints.pricingLineAmount": "({tier}) ${amount} / 月",
  "blueprints.pricingLineBreakdown":
    "实例 ${instance} + 磁盘（{gb} GB）${storage}",
  "blueprints.pricingVariable": "浮动",
  "blueprints.pricingReasonAutoscaling": "自动扩缩容",
  "blueprints.pricingReasonMultiInstance": "多实例",
  "blueprints.pricingReasonCron": "定时任务",
  "blueprints.pricingTotalLabel": "合计",
  "blueprints.pricingTotalAmount": "${amount}{marker} / 月",
  "blueprints.pricingExclusions": "* 不含{items}。",
  "blueprints.pricingExcludeAutoscaling": "自动扩缩容",
  "blueprints.pricingExcludeMultiInstance": "额外固定实例",
  "blueprints.pricingExcludeCron": "定时任务",
  "blueprints.pricingEstimateNote":
    "仅为预估——存储按预配容量估算；实际账单按用量计费。",
  "blueprints.generateButton": "生成蓝图",
  "blueprints.generatePageTitle": "从你的服务创建新蓝图",
  "blueprints.generatePageTitleEnvironment":
    "从 {project} / {environment} 创建新蓝图",
  "blueprints.generateBreadcrumb": "创建蓝图",
  "blueprints.generateStepDownload": "下载生成的 render.yaml",
  "blueprints.generateIncludes_other": "包含 {count} 个服务：",
  "blueprints.generating": "正在生成 render.yaml...",
  "blueprints.generateCopiedLabel": "已复制！",
  "blueprints.generateStepCommit": "将 render.yaml 添加到 Git",
  "blueprints.generateStepCommitBody":
    "将 render.yaml 提交到仓库的根目录，并推送到你的 Git 提供商。",
  "blueprints.generateStepConnect": "连接你的新蓝图",
  "blueprints.generateStepConnectBody": "创建新的蓝图实例并连接你的仓库。",
  "blueprints.generateSeeDocs": "查看文档。",
  "blueprints.generateConnect": "连接新蓝图",
  "blueprints.generateHelpfulResources": "实用资源",
  "blueprints.generateLearnBlueprints": "了解蓝图",
  "blueprints.snippetCopyFailed": "复制失败",
  "blueprints.snippetExpand": "展开代码片段",
  "blueprints.snippetExpandedTitle": "代码片段",
  "blueprints.generateCopy": "复制",
  "blueprints.generateCopyFailed":
    "无法复制 render.yaml。请允许访问剪贴板后重试，或直接下载。",
  "blueprints.generateDownload": "下载 render.yaml",
  "blueprints.generateError": "无法生成蓝图",
  // --- Empty state ---
  "blueprints.emptyTitle": "你还没有创建任何蓝图实例。",
  "blueprints.emptyBody":
    "每次部署含仓库来源的 render.yaml 时，蓝图将自动注册。部署完成后，你的堆栈将显示在此处，你可以对其进行同步或验证。",
  // --- Loading / error ---
  "blueprints.errorTitle": "无法加载你的蓝图",
  // --- Status badges ---
  "blueprints.statusActive": "活跃",
  "blueprints.statusInSync": "已同步",
  "blueprints.statusSyncing": "同步中",
  "blueprints.statusError": "错误",
  "blueprints.statusPaused": "已暂停",
  "blueprints.statusUnknown": "{status}",
  "blueprints.resourceSuffixLabel": "资源名称后缀",
  // --- Detail page ---
  "blueprints.metaRepo": "仓库",
  "blueprints.metaCreated": "创建时间",
  "blueprints.metaUpdated": "最近同步",
  "blueprints.detailsTitle": "详情",
  "blueprints.settingsNameHint": "蓝图的唯一名称。",
  "blueprints.settingsRequired": "必填",
  "blueprints.settingsNameTaken": "名称已被使用",
  "blueprints.settingsAutoSync": "自动同步",
  "blueprints.settingsAutoSyncHint":
    "自动同步蓝图文件的更改？选择“否”以手动处理同步。",
  "blueprints.settingsYes": "是",
  "blueprints.settingsNo": "否",
  "blueprints.settingsBranch": "分支",
  "blueprints.settingsBranchHint": "构建和部署所用的 Git 分支。",
  "blueprints.settingsBranchNotFound": "此仓库中找不到该分支。请选择其他分支。",
  "blueprints.settingsPath": "蓝图路径",
  "blueprints.settingsPathHint":
    "蓝图文件在仓库中的路径（例如 infra/render.yaml）。默认为仓库根目录下的 render.yaml。",
  "blueprints.settingsFileNotFound":
    "在“{branch}”分支上找不到蓝图文件“{path}”。请检查该分支上是否存在此文件。",
  "blueprints.settingsUpdateFailed": "更新蓝图失败。请重试。",
  "blueprints.disconnectNoSync": "资源将不再从蓝图文件自动同步。",
  "blueprints.disconnectKeeps":
    "这不会删除文件本身，也不会删除托管的资源。你随时可以稍后在蓝图页面重新连接文件。",
  "blueprints.managedWarningTitle": "此资源由 Blueprint 管理",
  "blueprints.managedWarningBody":
    "为防止此资源在删除后被重新创建，请先将其从 Blueprint {blueprint} 中移除，或完全断开该 Blueprint 的连接。",
  "blueprints.managedWarningProjectTitle": "其中部分资源由 Blueprint 管理",
  "blueprints.managedWarningProjectBody":
    "为防止这些资源在删除后被重新创建，请先将它们从 Blueprint {blueprint} 中移除，或完全断开该 Blueprint 的连接。",
  "blueprints.disconnectConfirm": "确定要断开蓝图规范 {name} 的连接吗？",
  "blueprints.resourcesEmpty": "此 Blueprint 未管理任何资源",
  "blueprints.resourcesRepoInaccessibleHeading": "bex 无法访问以下仓库：",
  "blueprints.resourcesRepoInaccessibleBody":
    "请确认该仓库存在；如果这是私有仓库，请将你的 Git 提供商连接到 bex。",
  "blueprints.resourcesFileProblems_other":
    "与你的 Blueprint 文件同步时出现问题：",
  "blueprints.colBuildSourceName": "构建源名称",
  "blueprints.colBuildSourceLatestBuild": "最新构建",
  "blueprints.buildSourceUnlinked": "未关联",
  "blueprints.buildSourcesUngrouped": "未分组",
  // --- Syncs (w3/m678) ---
  "blueprints.syncHistoryEmpty": "暂无同步记录。",
  "blueprints.detachPreviewTitle": "资源将不再受此蓝图管理",
  "blueprints.detachEstimateNote": "下方的费用估算不包含这些资源。",
  "blueprints.detachWarning":
    "这些资源将继续运行，并可能继续产生费用。此蓝图将不再管理它们。",
  "blueprints.manifestTitle": "render.yaml 清单",
  // --- A sync's page (w3/m678) ---
  "blueprints.plannedActions": "计划的变更",
  "blueprints.plannedManualEnvVars":
    "这些值不在 Blueprint 文件中（sync: false）。请输入它们以批准。",
  "blueprints.plannedManualEnvVarLabel": "{service}：{key}",
  "blueprints.plannedApprove": "批准",
  "blueprints.plannedChanged":
    "有人重新规划了此 Blueprint。请查看最新的计划后再批准。",
  "blueprints.plannedReplanFailed": "无法计划新的同步",
  // --- Sync action ---
  "blueprints.syncButton": "手动同步",
  // --- Update action ---
  "blueprints.editField": "编辑{field}",
  "blueprints.pathInvalid":
    "必须是干净的仓库相对 .yaml/.yml 路径（不能以 / 开头，不能包含 ..）。",
  "blueprints.updateSuccess": "蓝图已更新",
  // --- Disconnect action ---
  "blueprints.disconnectButton": "断开蓝图连接",
  "blueprints.disconnectTitle": "断开蓝图连接",
  "blueprints.disconnectAction": "断开蓝图连接",
  "blueprints.disconnectCancel": "取消",
  "blueprints.disconnectSuccess": "蓝图已断开连接",
  "blueprints.disconnectError": "断开连接失败",
  "blueprints.disconnectBusy": "同步正在应用中——待其完成后重试断开连接",
  // --- Validate action ---
  "blueprints.validateTitle": "验证",
  "blueprints.validateRun": "运行验证",
  "blueprints.validateValid": "清单有效——未发现错误。",
  "blueprints.validateInvalid": "清单存在错误：",
  "blueprints.validateNoResult": "尚无结果。",
  "blueprints.stateCreated": "待批准",
  "blueprints.stateRunning": "进行中",
  "blueprints.stateSuccess": "成功",
  "blueprints.createNameDescription": "此蓝图实例的唯一名称。",
  "blueprints.createBlockedSource": "请选择仓库后继续。",
  "blueprints.createBlockedBranch": "请输入分支后继续。",
  "blueprints.createBlockedReviewing": "正在检查蓝图文件…",
  "blueprints.createBlockedReview": "请先解决检查发现的问题再继续。",
  "blueprints.navResources": "资源",
  "blueprints.navSyncs": "同步记录",
  "blueprints.navSettings": "设置",
  "blueprints.resourcesViewSyncs": "前往同步记录",
  "blueprints.syncViewDetails": "查看详情",
  "blueprints.syncsLoadMore": "加载更多",
  "blueprints.syncsLoadMoreError": "无法加载更早的同步。",
  "blueprints.syncPageTitle": "同步：{sha}",
  "blueprints.syncPageTitleNoCommit": "同步",
  "blueprints.syncDocumentTitle": "同步",
  "blueprints.syncUpToDate": "资源已是最新",
  "blueprints.syncNotFullySynced": "我们未能完全同步这些资源。",
  "blueprints.syncNotFullySyncedBody": "如果此错误持续出现，请{support}。",
  "blueprints.syncActionsNotRecorded":
    "此同步记录于同步开始保存其操作之前，因此无法显示其操作。",
  "blueprints.syncActionCreate": "创建{kind} {name}",
  "blueprints.syncActionUpdate": "更新{kind} {name}",
  "blueprints.syncActionDetach": "停止管理{kind} {name}",
  "blueprints.syncActionAssociate": "将{kind} {name}关联到此 Blueprint",
  "blueprints.syncActionError": "无法应用{kind} {name}",
  "blueprints.syncActionDetachNote": "它会继续运行，并可能产生费用。",
  "blueprints.syncActionNotApplied": "未应用",
  "blueprints.syncActionStateUnknown": "状态未知",
  "blueprints.syncApproveFailed": "无法批准此同步，请重试。",
  "blueprints.syncNotFound":
    "此同步不存在。计划同步被更新的计划取代，或 24 小时内未获批准时，会被删除。",
  "blueprints.syncErrorBannerTitle": "同步错误",
  "blueprints.syncErrorBannerDismiss": "关闭",
  "blueprints.syncErrorsIntro_other": "与你的 Blueprint 同步时出现问题：",

  // --- Sync action sentences, inline file errors & scroll (w3/m719) ---
  "blueprints.syncTypeWebService": "Web 服务",
  "blueprints.syncTypePrivateService": "私有服务",
  "blueprints.syncTypeBackgroundWorker": "后台 Worker",
  "blueprints.syncTypeCronJob": "定时任务",
  "blueprints.syncTypeStaticSite": "静态站点",
  "blueprints.syncTypeService": "服务",
  "blueprints.syncTypePostgres": "数据库",
  "blueprints.syncTypeBuildSource": "构建源",
  "blueprints.syncTypeEnvGroup": "环境组",
  "blueprints.syncTypeEnvironment": "环境",
  "blueprints.syncActionCreateWithBuildSource":
    "使用构建源 {buildSource} 创建 {resource}",
  "blueprints.syncActionUpdateFieldTo":
    "将 {resource} 的 {field} 更新为 {value}",
  "blueprints.syncActionUpdateField": "更新 {resource} 的 {field}",
  "blueprints.syncActionRemoveReplica": "从 {database} 移除只读副本 {replica}",
  "blueprints.syncActionAddReplica": "向 {database} 添加只读副本 {replica}",
  "blueprints.syncActionUpdateDiskSize":
    "将 {resource} 的磁盘大小从 {from} GB 更新为 {to} GB",
  "blueprints.syncActionEnableSetting": "在 {resource} 上启用 {setting}",
  "blueprints.syncActionDisableSetting": "在 {resource} 上禁用 {setting}",
  "blueprints.syncActionDefaultMaintenancePage":
    "为 {resource} 使用默认维护页面",
  "blueprints.syncActionUpdateMaintenanceUri":
    "将 {resource} 的维护模式 URI 更新为 {value}",
  "blueprints.syncActionAddDisk": "为 {resource} 添加挂载于 {value} 的磁盘",
  "blueprints.syncActionUpdateDisk": "将 {resource} 的磁盘挂载点更新为 {value}",
  "blueprints.syncActionAddAutoscaling": "为 {resource} 添加自动扩缩 · {value}",
  "blueprints.syncActionUpdateAutoscaling":
    "更新 {resource} 的自动扩缩 · {value}",
  "blueprints.syncActionRemoveAutoscaling": "从 {resource} 移除自动扩缩",
  "blueprints.syncActionAddBuildFilter": "为 {resource} 添加构建过滤器",
  "blueprints.syncActionUpdateBuildFilter": "更新 {resource} 的构建过滤器",
  "blueprints.syncActionRemoveBuildFilter": "从 {resource} 移除构建过滤器",
  "blueprints.syncActionUpdateBuildSource":
    "将 {resource} 的构建源更新为 {buildSource}",
  "blueprints.syncActionRemoveBuildSource":
    "从 {resource} 移除构建源 {buildSource}",
  "blueprints.syncActionUpdateImageFromTo":
    "将 {resource} 的镜像从 {from} 更新为 {to}",
  "blueprints.syncActionUpdateImageTo": "将 {resource} 的镜像更新为 {to}",
  "blueprints.syncActionRemoveImage": "从 {resource} 移除镜像",
  "blueprints.syncActionUpdateBuildFromTo":
    "将 {resource} 的构建从 {from} 更新为 {to}",
  "blueprints.syncActionUpdateCommitFromTo":
    "将 {resource} 的提交从 {from} 更新为 {branch} 上的最新提交",
  "blueprints.syncActionAddEnvGroup": "为{resource}添加环境组 {group}",
  "blueprints.syncActionCreateEnvVar": "为{resource}创建键为 {key} 的环境变量",
  "blueprints.syncActionUpdateEnvVar": "为{resource}更新键为 {key} 的环境变量",
  "blueprints.syncActionReleaseEnvVar":
    "停止管理 {key}，并将其保留在{resource}上",
  "blueprints.syncActionPossibleEnvChanges": "{resource}的环境变量可能会更改",
  "blueprints.syncActionUpdateEnvVars": "更新 {resource} 的环境变量",
  "blueprints.syncActionAddEnvironment": "将 {resource} 添加到 {to} 环境",
  "blueprints.syncActionUpdateEnvironment":
    "将 {resource} 的环境从 {from} 更新为 {to}",
  "blueprints.syncActionRemoveEnvironment":
    "将 {resource} 从 {from} 环境中移除",
  "blueprints.syncActionUpdateState": "将 {resource} 更新为 {value}",
  "blueprints.syncActionRename": "将 {resource} 从 {from} 重命名为 {to}",
  "blueprints.syncSecondsValue": "{seconds} 秒",
  "blueprints.syncEmptyValue": "<空>",
  "blueprints.syncSettingHighAvailability": "高可用性",
  "blueprints.syncSettingStorageAutoscaling": "存储自动扩容",
  "blueprints.syncSettingConnectionPooling": "连接池",
  "blueprints.syncSettingSubdomain": "默认子域名",
  "blueprints.syncSettingMaintenanceMode": "维护模式",
  "blueprints.syncFieldPlan": "套餐",
  "blueprints.syncFieldRuntime": "运行时",
  "blueprints.syncFieldRepo": "仓库",
  "blueprints.syncFieldBranch": "分支",
  "blueprints.syncFieldBuilder": "构建器",
  "blueprints.syncFieldRootDir": "根目录",
  "blueprints.syncFieldBuildCommand": "构建命令",
  "blueprints.syncFieldStartCommand": "启动命令",
  "blueprints.syncFieldPreDeployCommand": "预部署命令",
  "blueprints.syncFieldDockerCommand": "Docker 命令",
  "blueprints.syncFieldDockerfilePath": "Dockerfile 路径",
  "blueprints.syncFieldDockerContext": "基础目录",
  "blueprints.syncFieldRegistryCredential": "镜像仓库凭证",
  "blueprints.syncFieldSchedule": "计划",
  "blueprints.syncFieldHealthCheckPath": "健康检查路径",
  "blueprints.syncFieldStaticPublishPath": "静态发布路径",
  "blueprints.syncFieldNumInstances": "实例数量",
  "blueprints.syncFieldMaxShutdownDelay": "最大关闭延迟",
  "blueprints.syncFieldAutoDeploy": "自动部署设置",
  "blueprints.syncFieldAutoDeployTrigger": "自动部署触发设置",
  "blueprints.syncFieldInitialDeployHook": "首次部署钩子",
  "blueprints.syncFieldPostgresVersion": "Postgres 版本",
  "blueprints.syncFieldMaxmemoryPolicy": "最大内存策略",
  "blueprints.syncFieldPersistenceMode": "持久化模式",
  "blueprints.syncFieldDiskSize": "磁盘大小",
  "blueprints.syncFieldDisk": "磁盘",
  "blueprints.syncFieldAutoscaling": "自动扩缩",
  "blueprints.syncFieldRoutes": "路由",
  "blueprints.syncFieldHeaders": "响应头",
  "blueprints.syncFieldIpAllowList": "IP 白名单",
  "blueprints.syncFieldDomains": "域名",
  "blueprints.syncFieldReadReplicas": "只读副本",
  "blueprints.syncFieldServiceType": "服务类型",
  "blueprints.syncFieldImage": "镜像",
  "blueprints.syncFieldBuildSource": "构建源",
  "blueprints.syncFieldEnvironment": "环境",
  "blueprints.syncFieldNetworkIsolation": "网络隔离",
  "blueprints.errorFileLineSrError": "错误：",
  "blueprints.errorFileRegionLabel": "标出错误的 Blueprint 文件",
  "blueprints.syncsLoadingMore": "正在加载更早的同步记录…",
};

export default zhBlueprints;

const zhDatabases: Record<string, string> = {
  "databases.resourceType": "数据库",
  "databases.headerType": "PostgreSQL",
  // --- Status badges ---
  "databases.statusAvailable": "可用",
  "databases.statusCreating": "创建中",
  "databases.statusRecovering": "正在恢复",
  "databases.statusRecoveryFailed": "恢复失败",
  "databases.statusRestarting": "重启中",
  "databases.statusUpgrading": "升级中",
  "databases.statusUnavailable": "不可用",
  "databases.statusSuspended": "已暂停",
  "databases.statusUnknown": "未知",
  // --- Row actions / delete ---
  "databases.actionsMenu": "{name} 的操作",
  "databases.deleteConfirmTitle": "删除 {name}？",
  "databases.deleteConfirmBody":
    "此操作无法撤销。确定要删除此 Postgres 实例吗？",
  "databases.deleteConfirmPrompt": "在下方输入 {phrase} 以确认。",
  "databases.deleteCancel": "取消",
  "databases.deleteConfirm": "删除数据库",
  "databases.deleteSuccess": "正在删除 {name}…",
  "databases.deleteError": "无法删除 {name}。请重试。",
  // --- Create dialog ---
  "databases.createTitle": "新建 Postgres 数据库",
  "databases.createDescription": "创建一个托管的 PostgreSQL 实例。",
  "databases.fieldName": "名称",
  "databases.fieldNamePlaceholder": "my-database",
  "databases.fieldDatabaseName": "数据库",
  "databases.fieldDatabaseNamePlaceholder": "orders_data",
  "databases.fieldDatabaseUser": "用户",
  "databases.fieldDatabaseUserPlaceholder": "orders_owner",
  "databases.fieldPhysicalNameReserved":
    "“{name}” 是 PostgreSQL 保留的名称，请换一个名称。",
  "databases.fieldRoleReservedForDatadog":
    "“{name}” 已保留给 Datadog 监控使用，请换一个名称。",
  "databases.fieldRoleReservedByPlatform":
    "“{name}” 是平台保留的名称，请换一个名称。",
  "databases.fieldPhysicalNameError":
    "请使用最多 63 个小写字母、数字和下划线，并以字母或下划线开头。",
  "databases.fieldPlan": "计算套餐",
  "databases.fieldVersion": "PostgreSQL 版本",
  "databases.fieldDisk": "存储",
  "databases.fieldDiskFixed":
    "此套餐包含固定的 {size} GB 磁盘。选择更大的套餐即可自行设置存储。",
  "databases.fieldDiskError": "请输入 {min} 到 {max} GB 之间的整数。",
  "databases.fieldPublic": "公网访问",
  "databases.fieldPublicHint":
    "在“网络”中加以限制之前，持有效凭据即可从任意 IP 地址连接。",
  "databases.fieldPublicHintOff":
    "外部连接已被阻止，私有网络中的服务仍可连接。",
  "databases.monthlyTotalTitle": "每月总计",
  "databases.monthlyTotalDescription": "数据库按秒计费并按比例折算。",
  "databases.monthlyTotalCompute": "计算",
  "databases.monthlyTotalStorageInstances": "{size} GB（x{instances}）",
  "databases.createStorageFigure": "{size} GB 存储",
  "databases.fieldHighAvailability": "高可用",
  "databases.fieldHighAvailabilityHint":
    "在另一节点上运行备用实例，主实例故障时自动接管。备用实例按主实例同等价格计费。",
  "databases.fieldHighAvailabilityPlanUnsupported":
    "{name} 不支持高可用。请选择至少 1 个 CPU 的规格。",
  "databases.fieldDiskAutoscalingPlanUnsupported":
    "{name} 不支持磁盘自动扩容。请选择付费规格。",
  "databases.createCancel": "取消",
  "databases.createSubmit": "创建数据库",
  "databases.createSuccess": "正在创建 {name}…",
  "databases.createError": "无法创建 {name}。请重试。",
  "databases.capLimitTitle": "已达到 Postgres 上限",
  "databases.capLimitUpgrade": "升级套餐",
  // --- Detail metadata ---
  "databases.metaTitle": "常规",
  "databases.statusReasonClusterFailed":
    "数据库集群拒绝了该配置，最近的更改未能生效。",
  "databases.statusReasonClusterReadFailed": "无法读取数据库集群的状态。",
  "databases.statusReasonNetworkPolicyFailed": "无法应用数据库的网络策略。",
  "databases.statusReasonDiskAutoscalingFailed": "无法应用磁盘自动扩容。",
  "databases.statusReasonExportFailed": "无法创建数据库导出。",
  "databases.statusReasonPoolerFailed": "无法预配连接池。",
  "databases.statusReasonExtensionsFailed":
    "数据库的托管扩展无法安装，因此暂不可用。",
  "databases.statusReasonPostUpgradeBackupFailed": "版本升级后的备份未能完成。",
  "databases.statusReasonMajorVersionUpgradeFailed":
    "主版本升级失败；数据库仍保持当前版本。",
  "databases.statusReasonStorageShrinkRejected":
    "Postgres 存储只能扩容：磁盘容量不能低于已分配的 {size} GB。",
  "databases.statusReasonRecoveryUnavailable":
    "无法恢复数据库：未配置备份存储。",
  "databases.statusReasonRecoveryFailed":
    "源数据库的备份恢复失败，因此该数据库从未变为可用。请删除它并重新发起恢复。",
  "databases.statusReasonBackupStoreUnavailable": "无法设置数据库的备份存储。",
  "databases.statusReasonScheduledBackupFailed": "无法安排每日备份。",
  "databases.statusReasonScheduledBackupCleanupFailed":
    "无法移除每日备份计划。",
  "databases.metaStatus": "状态",
  "databases.metaPlan": "计算套餐",
  "databases.metaVersion": "版本",
  "databases.versionLabel": "PostgreSQL {version}",
  "databases.versionUpgradeDowntime":
    "升级期间，数据库及其所有副本将暂时不可用。",
  "databases.versionUpgradeConfirm": "升级到 PostgreSQL {version}",
  "databases.versionUpgradeAccepted": "正在开始升级到 PostgreSQL {version}",
  "databases.versionUpgradeError": "无法开始 PostgreSQL 升级。请重试。",
  "databases.versionUpgradeDowntimeDetail":
    "通常不到一小时即可完成。升级完成前，数据库及其副本将不可用。",
  "databases.versionUpgradeHeading": "Postgres 版本升级",
  "databases.versionUpgradeCurrent": "当前版本：PostgreSQL {version}",
  "databases.versionUpgradeLatest":
    "此数据库已在运行受支持的最新 PostgreSQL 版本。",
  "databases.versionUpgradeStepsTitle": "升级步骤",
  "databases.versionUpgradeStepsDocs": "有关升级的更多详情，请{docs}。",
  "databases.versionUpgradeDocsLink": "查看文档",
  "databases.versionUpgradeChangesTitle":
    "升级会对数据库做出以下无法撤销的更改：",
  "databases.versionUpgradeChangePitr":
    "时间点恢复将从升级时重新开始：数据库无法恢复到升级之前的时间点。",
  "databases.versionUpgradeChangeExtensions":
    "已安装的扩展将通过 ALTER EXTENSION UPDATE 更新。",
  "databases.versionUpgradeChangeNoDowngrade":
    "数据库无法退回到 PostgreSQL {version}。",
  "databases.versionUpgradeBlockedTitle": "扩展阻止了升级",
  "databases.versionUpgradeBlockedBody":
    "启用了以下扩展的数据库无法升级。请先删除它们（DROP EXTENSION）：",
  "databases.versionUpgradeStepsLabel": "升级步骤",
  "databases.versionUpgradeCloneStep": "升级此数据库的克隆（推荐）",
  "databases.versionUpgradeCloneBody":
    "先在一次性副本上进行测试升级，确认升级能够顺利完成。",
  "databases.versionUpgradeCloneBilling":
    "克隆与其他相同规格的数据库按相同方式计费。测试完成后请务必删除克隆。",
  "databases.versionUpgradeCloneAction": "克隆此数据库",
  "databases.versionUpgradeClonePitr": "时间点恢复就绪后，即可克隆数据库。",
  "databases.versionUpgradeCloneCreated": "已创建克隆数据库：{name}。",
  "databases.versionUpgradeCloneView": "查看 Postgres 克隆",
  "databases.versionUpgradeCloneError": "无法创建克隆，请重试。",
  "databases.versionUpgradeThisStep": "升级此数据库",
  "databases.versionUpgradeRunning": "正在升级...",
  "databases.versionUpgradeNotReady":
    "数据库可用且时间点恢复初始化完成后，即可升级。",
  "databases.versionUpgradeReleaseNotes": "阅读发行说明",
  "databases.versionUpgradeStatusLabel": "升级状态与日志",
  "databases.versionUpgradeStateInProgress": "进行中",
  "databases.versionUpgradeStateSucceeded": "成功",
  "databases.versionUpgradeStateFailed": "失败",
  "databases.versionUpgradeLogsEmpty": "符合搜索条件的日志将显示在这里。",
  "databases.versionUpgradeLogsEmptyRunning":
    "符合搜索条件的日志将显示在这里。升级开始后，日志可能需要几分钟才会出现。",
  "databases.versionUpgradeLastAttempt": "上次升级尝试",
  "databases.versionUpgradeSucceededTitle": "升级成功",
  "databases.versionUpgradeSucceededBody":
    "数据库已更新到 Postgres {version}。",
  "databases.versionUpgradeFailedTitle": "升级失败",
  "databases.versionUpgradeFailedBannerTitle": "升级失败。",
  "databases.versionUpgradeFailedBody":
    "数据库仍在运行当前版本。请查看升级日志，解决问题后再试。",
  "databases.versionUpgradeDismiss": "关闭错误",
  "databases.versionUpgradeDismissError": "无法关闭错误，请重试。",
  "databases.versionUpgradeAvailableTitle": "PostgreSQL {version} 已可用。",
  "databases.versionUpgradeAvailableBody": "升级可获得更好的性能和更多功能。",
  "databases.versionUpgradeViewOptions": "查看升级选项",
  "databases.versionUpgradeAvailableDismiss": "关闭",
  "databases.versionUpgradeLink": "升级版本",
  "databases.versionUpgradeViewLink": "查看升级",
  "databases.versionUpgradeReviewLink": "查看版本详情",
  "databases.versionUpgradeCloneOf": "此数据库是 {name} 的克隆。",
  "databases.versionUpgradeCloneOfBody":
    "克隆与其他相同规格的数据库按相同方式计费。测试完成后请务必删除此克隆。",
  "databases.versionUpgradeDeleteClone": "删除此克隆",
  "databases.versionUpgradeGoToOriginal": "前往原始数据库",
  "databases.metaDatabaseName": "数据库",
  "databases.metaDatabaseUser": "用户",
  "databases.metaStorage": "存储",
  "databases.diskAutoscalingLabel": "磁盘自动扩容",
  "databases.diskAutoscalingSize": "当前 {current} GB · 上限 {cap} GB",
  "databases.diskAutoscalingHint":
    "使用率达到 90% 时，存储将增加 50% 并向上取整到 5 GB。扩容不可逆，且每 6 小时最多一次。",
  "databases.diskAutoscalingCurrentSize": "当前 {current} GB",
  "databases.diskAutoscalingPlanUnsupported":
    "当前规格不支持磁盘自动扩容。已启用的设置仍可关闭。",
  "databases.diskAutoscalingEnabled": "已启用磁盘自动扩容。",
  "databases.diskAutoscalingDisabled": "已停用磁盘自动扩容。",
  "databases.diskAutoscalingError": "无法更新磁盘自动扩容设置。请重试。",
  "databases.metaHighAvailability": "高可用",
  "databases.metaPublic": "公网访问",
  "databases.metaExternalHost": "外部主机",
  "databases.metaCreated": "创建时间",
  "databases.metaExpires": "到期时间",
  "databases.expirySoon": "该免费数据库将于 {expiresAt} 到期，届时将停止服务。",
  "databases.expiryExpired":
    "该免费数据库已到期并被暂停。它及其数据将于 {deleteAt} 被删除。",
  "databases.expiryUpgrade": "升级到付费规格",
  "databases.expiryHintSoon": "即将到期",
  "databases.expiryHintExpired": "已到期",
  "databases.statusReasonFreeExpired":
    "该免费数据库已到期。升级到付费规格即可恢复。",
  "databases.statusReasonStorageFull":
    "该数据库超出了存储上限，为防止数据丢失已被暂停。请恢复它，然后在 30 分钟内增加它的存储，否则它会再次被暂停。",
  "databases.statusReasonStorageFullUnavailable":
    "该数据库的存储已用尽，无法启动。请增加它的存储，否则为防止数据丢失它会被暂停。",
  "databases.yes": "是",
  "databases.no": "否",
  // --- Connection info panel ---
  "databases.connTitle": "连接",
  "databases.connDescription":
    "连接字符串与数据库密码。仅在你请求时才会显示——绝不会自动展示。",
  "databases.connReveal": "显示连接信息",
  "databases.connHide": "隐藏连接信息",
  "databases.connLogicalReplicationTitle": "逻辑复制",
  "databases.connLogicalReplicationBody":
    "默认关闭。在 Pro 及以上的工作区中，存储至少 10 GB 的数据库可以向 bex 内外的订阅端发布变更。如需开启，请{support}，并提供此数据库的 ID、订阅端连接所用的凭据、订阅端读取的 schema，以及是否发布所有表。之后以此数据库的用户身份用 CREATE PUBLICATION … FOR TABLE 创建发布，并让订阅端连接外部 URL，而不是连接池 URL。它也可以订阅 bex 内外的另一个数据库：以同样方式申请，并提供创建订阅所用的凭据，在表建好之后运行 CREATE SUBSCRIPTION（订阅端需要 PostgreSQL 16 或更高版本，较旧的数据库请先升级）。",
  "databases.logicalReplicationRequestSubject": "为 {id} 启用逻辑复制",
  "databases.logicalReplicationRequestBody":
    "请为此数据库启用逻辑复制。\n\n数据库 ID：{id}\n发布端、订阅端，或两者：\n订阅端连接所用的角色（或创建订阅的角色）：\n订阅端读取的 schema：\n是否发布所有表？（是或否；如果否，请列出哪些表）：\n",
  "databases.connPassword": "密码",
  "databases.connShowPassword": "显示密码",
  "databases.connHidePassword": "隐藏密码",
  "databases.connInternal": "内部连接字符串",
  "databases.connExternal": "外部连接字符串",
  "databases.connReplicaInternal": "内部连接字符串(只读副本 {name})",
  "databases.connReplicaExternal": "外部连接字符串(只读副本 {name})",
  "databases.connPsql": "psql 命令",
  "databases.connCaLabel": "服务器 CA 证书",
  "databases.connCaDownload": "下载 CA 证书",
  "databases.connCaHelp":
    "外部连接会使用此数据库的私有服务器 CA 验证证书（仍需保持 sslmode=verify-full）。下载 {file} 后，将客户端指向保存的文件——对 psql 命令或外部连接字符串，加上以下前缀：",
  "databases.connCaSnippet": "指向已下载 CA 的环境变量前缀示例",
  "databases.connCertPendingTitle": "正在签发公共受信任证书",
  "databases.connCertPendingBody":
    "正在签发公共受信任证书（通常需要几分钟）。在此之前，请使用下方的 CA 或 sslmode=require 连接。签发完成后，外部 URL 无需 CA，与 Render 一致；可隐藏后重新显示以刷新。",
  "databases.connCertFailedTitle": "公共受信任证书尚未签发",
  "databases.connCertFailedBody":
    "此数据库的公共受信任证书签发失败，bex 会自动重试。在此期间 CA 方式仍可使用：请使用下方的 CA 或 sslmode=require 连接。",
  "databases.connErrorTitle": "无法加载连接信息",
  "databases.connErrorBody":
    "数据库可能仍在创建中，或者你没有查看其凭据的权限。",
  "databases.copied": "已复制到剪贴板",
  "databases.copyError": "无法复制到剪贴板",
  "databases.loading": "加载中…",
  // --- Bottom action row (Render parity: Info page footer buttons) ---
  "databases.dangerDelete": "删除数据库",
  "databases.dangerRestart": "重启数据库",
  "databases.dangerSuspend": "暂停数据库",
  "databases.dangerResume": "恢复数据库",
  // --- Lifecycle actions (suspend / resume / restart) ---
  "databases.actionSuspend": "暂停",
  "databases.actionResume": "恢复",
  "databases.actionRestart": "重启",
  "databases.suspendConfirmBody": "确定要暂停此数据库吗？",
  "databases.suspendConfirmDetail":
    "请确认要暂停 {name}。计算将停止、数据库将不可访问，但数据会保留。可随时恢复。",
  "databases.suspendConfirmReplicas_other": "此操作还会暂停关联的只读副本。",
  "databases.restartConfirmTitle": "重启 {name}？",
  "databases.restartConfirmBody": "主实例将重启，恢复期间连接会短暂中断。",
  "databases.toastSuspendSuccess": "正在暂停 {name}…",
  "databases.toastResumeSuccess": "正在恢复 {name}…",
  "databases.toastRestartSuccess": "正在重启 {name}…",
  "databases.toastLifecycleError": "无法对 {name} 执行该操作，请重试。",
  // --- Recovery panel ---
  "databases.recoveryDescription":
    "时间点恢复与备份。恢复始终创建新数据库，本数据库不会被修改。",
  "databases.recoveryDisabled":
    "当前套餐未启用备份，无法恢复。升级到含备份的套餐以启用时间点恢复。",
  "databases.recoveryStoreUnavailable":
    "无法设置此数据库的备份存储，因此备份不可用，目前无法恢复。",
  "databases.recoveryUnavailable": "无法读取恢复信息，请重试。",
  "databases.recoveryEarliest": "最早恢复点",
  "databases.recoveryWindowRange":
    "可恢复到从该时间点到十分钟前之间的任意时间。",
  "databases.recoveryWindowNotEstablished": "尚未建立",
  "databases.recoveryRestore": "恢复到新实例",
  "databases.recoveryRestoreUnavailable":
    "建立首个可恢复时间点后即可进行恢复。",
  "databases.recoveryCreateExport": "创建导出",
  "databases.recoveryBackups": "备份",
  "databases.recoveryNoBackups": "尚无备份。",
  "databases.recoveryBackupStatusPending": "等待中",
  "databases.recoveryBackupStatusRunning": "进行中",
  "databases.recoveryBackupStatusCompleted": "已完成",
  "databases.recoveryBackupStatusFailed": "失败",
  "databases.recoveryExportScope":
    "导出只包含数据库 {database}。在此实例中创建的其他数据库不包含在内。",
  "databases.recoveryExports": "导出",
  "databases.recoveryNoExports": "尚无导出。",
  "databases.recoveryDownloadExport": "下载",
  "databases.recoveryDownloadUnavailable": "此导出已无法下载。",
  "databases.recoveryDownloadError": "无法获取下载链接，请重试。",
  "databases.recoveryExportInProgress": "已有导出正在进行。",
  "databases.recoveryExportSuspended": "此数据库已暂停。恢复后即可创建导出。",
  "databases.recoveryExportNotAvailable": "数据库可用后才能创建导出。",
  "databases.recoveryExportTooLarge":
    "已使用磁盘空间超过 1TB 的数据库已禁用导出。",
  "databases.recoveryExportPreparing": "导出仍在准备中。",
  "databases.recoveryExportExpired": "此导出已过期，文件已删除。",
  "databases.recoveryExportUnavailable": "此导出暂不可下载。",
  "databases.recoveryExportFailure": "导出失败：{reason}",
  "databases.recoveryExportStatusCreated": "已创建",
  "databases.recoveryExportStatusRunning": "进行中",
  "databases.recoveryExportStatusAvailable": "可用",
  "databases.recoveryExportStatusFailed": "失败",
  "databases.recoveryExportStatusExpiring": "正在过期",
  "databases.recoveryExportStatusExpired": "已过期",
  "databases.recoveryRestoreTitle": "恢复到新数据库",
  "databases.recoveryRestoreBody":
    "从本数据库的备份创建一个新数据库进行恢复，源数据库保持不变。",
  "databases.recoveryRestoreName": "新数据库名称",
  "databases.recoveryRestoreTime": "时间点（可选）",
  "databases.recoveryRestoreTimeHint": "留空则恢复到最新可用时间点。",
  "databases.recoveryRestoreTimeZone": "时间按你的本地时区（{zone}）计算。",
  "databases.recoveryRestoreTimeOutOfWindow":
    "请选择最早恢复点与十分钟前之间的时间。",
  "databases.recoveryRetentionWindow_other":
    "{plan} 套餐可恢复到过去 {count} 天内的任意时间点。",
  "databases.recoveryRetentionUpgrade_other": "{plan} 套餐可恢复 {count} 天。",
  "databases.recoveryRestoreConfirm": "开始恢复",
  "databases.recoveryCopySettings": "复制现有设置？",
  "databases.recoveryCopySettingsYes": "是",
  "databases.recoveryCopySettingsYesHint": "新数据库使用此数据库的套餐和环境。",
  "databases.recoveryCopySettingsNo": "否",
  "databases.recoveryCopySettingsNoHint": "为新数据库选择套餐和环境。",
  "databases.recoveryAllowListCopied": "IP 允许列表始终从此数据库复制。",
  "databases.recoveryCustomize": "自定义恢复",
  "databases.recoveryCustomizeBody":
    "选择新数据库的套餐和环境。不提供低于此数据库套餐的选项。",
  "databases.recoveryCustomizePlan": "套餐",
  "databases.recoveryCustomizeEnvironmentPick": "选择环境",
  "databases.recoveryCustomizeProjectPick": "选择项目",
  "databases.recoveryCustomizeBack": "返回",
  "databases.recoveryCustomizeSourceUnavailable": "无法读取此数据库的设置。",
  "databases.recoveryExportStarted": "导出已开始。",
  "databases.recoveryExportError": "无法开始导出，请重试。",
  "databases.recoveryRestoreStarted": "正在恢复到 {name}…",
  "databases.recoveryRestoreError": "无法恢复，请重试。",
  // --- Access control panel ---
  "databases.credentialsTitle": "凭据轮换",
  "databases.credentialsDescription":
    "新建{credentials}，准备就绪后再删除旧凭据。",
  "databases.credentialsDescriptionLink": "默认凭据",
  "databases.credentialsUnusableTitle": "凭据",
  "databases.credentialsUntilReady": "数据库就绪后才可使用",
  "databases.credentialsUnread": "抱歉，无法加载这些凭据。请刷新页面后重试。",
  "databases.networkingTitle": "网络",
  "databases.accessAllowListHint":
    "保存 CIDR 规则后，匹配的来源 IP 可从外部连接。保存空列表将禁止外部连接。内部访问不受影响。规则同样适用于通过 MCP 服务器进行的查询：查询被拒绝时，返回的信息会指明需要添加的地址。",
  "databases.accessAllowListInternalOnly":
    "外部连接已禁用。保存一条或多条 IP 规则可启用外部访问。",
  "databases.accessAllowListEmpty": "暂无 IP 规则。保存空列表将禁止外部连接。",
  "databases.accessAllowListAdd": "添加",
  "databases.accessAllowListDescription": "描述（可选）",
  "databases.accessAllowListCIDR": "新 CIDR 网段",
  "databases.accessAllowListCIDRRule": "规则 {number} 的 CIDR 网段",
  "databases.accessAllowListDescriptionLabel": "新规则描述",
  "databases.accessAllowListDescriptionRule": "规则 {number} 的描述",
  "databases.accessAllowListRemove": "移除 {cidr}",
  "databases.accessAllowListMoveUp": "上移 {cidr}",
  "databases.accessAllowListMoveDown": "下移 {cidr}",
  "databases.accessAllowListInvalid": "请输入唯一且有效的 IPv4 或 IPv6 CIDR。",
  "databases.accessAllowListSave": "保存允许列表",
  "databases.accessAllowListSaved": "允许列表已更新。",
  "databases.accessAllowListError": "无法保存允许列表，请重试。",
  "databases.accessCredentialDefault": "默认",
  "databases.accessCredentialAdd": "新建默认凭据",
  "databases.accessCredentialName": "用户名",
  "databases.accessCredentialNamePlaceholder": "未指定时随机生成",
  "databases.accessCredentialNameTooLong": "用户名不能超过 {max} 个字符。",
  "databases.accessCredentialNameInvalid":
    "只能使用小写字母、数字和下划线，并以字母或下划线开头。",
  "databases.accessCredentialNameTaken": "用户名已存在。",
  "databases.accessCredentialCreateTitle": "新建默认凭据",
  "databases.accessCredentialCreateWarning":
    "引用此数据库连接字符串的 Blueprint 托管服务，会在其 Blueprint 下次同步后改用新的默认凭据。",
  "databases.accessCredentialCreateBody":
    "为凭据指定一个唯一的用户名，例如 {example}。此项可选。",
  "databases.accessCredentialCreateConfirm": "创建凭据",
  "databases.accessCredentialDelete": "删除 {name}",
  "databases.accessCredentialDeleteBody": "此凭据将被{deleted}。",
  "databases.accessCredentialDeleteBodyDeleted": "永久删除",
  "databases.accessCredentialDeleteImpact":
    "使用此凭据的服务可能无法连接到你的数据库，并可能出现中断。",
  "databases.credentialOpenConnections": "打开的连接数",
  "databases.credentialCreated": "创建时间",
  "databases.credentialPasswordDefault":
    "你可以在「{section}」部分找到此密码。",
  "databases.credentialPasswordOther": "此密码无法显示。",
  "databases.accessCredentialError": "无法创建此凭据。要刷新后重试吗？",
  "databases.accessCredentialDeleted": "已请求撤销 {name} 的访问权限。",
  "databases.accessCredentialDeleteError":
    "无法删除凭据 {name}。要刷新后重试吗？",
  "databases.connPooledInternal": "内部连接池连接",
  "databases.poolerPlanUnsupported":
    "当前规格不支持连接池。请先选择支持连接池的规格，再启用连接池。",
  "databases.connPooledExternal": "外部连接池连接",
  "databases.connPooledReplicaInternal": "内部连接池连接(只读副本 {name})",
  "databases.connPooledReplicaExternal": "外部连接池连接(只读副本 {name})",
  "databases.connPoolerStarting":
    "连接池正在启动。PgBouncer 就绪后，请再次显示连接信息以获取连接池连接字符串。",
  "databases.poolerToggleLabel": "连接池",
  "databases.poolerHint":
    "在实例旁运行连接池（PgBouncer）。其连接池连接字符串位于“连接”中。",
  "databases.poolerEnableBody":
    "直接连接不受影响，现有客户端会继续使用直接连接，直到你将其切换到连接池连接字符串。PgBouncer 就绪后，连接池连接字符串会显示在“连接”中。",
  "databases.poolerDisableBody":
    "直接连接不受影响。连接池连接字符串将失效，请先将使用它们的客户端切换到直接连接字符串。",
  "databases.poolerEnableConfirm": "启用连接池",
  "databases.poolerDisableConfirm": "关闭连接池",
  "databases.poolerEnableSuccess": "正在为 {name} 启用连接池。",
  "databases.poolerDisableSuccess": "正在为 {name} 关闭连接池。",
  "databases.poolerEnableError": "无法为 {name} 启用连接池。",
  "databases.poolerDisableError": "无法为 {name} 关闭连接池。",
  // --- HA panel (w1/m22) ---
  "databases.haTitle": "高可用",
  "databases.haDescription":
    "具备自动故障切换的复制集群。启用后，主实例不可用达 30 秒时，备用实例会自动接管。",
  "databases.haStatus": "状态",
  "databases.haEnabled": "已启用",
  "databases.haDisabled": "未启用",
  "databases.haFailover": "触发故障切换",
  "databases.haFailoverConfirmTitle": "触发 {name} 的故障切换？",
  "databases.haFailoverConfirmBody":
    "这将把备节点提升为主节点。切换期间连接会短暂中断。在主节点正常时执行故障转移几乎不会丢失数据，但故障转移前最后几秒内对主节点的更改可能会丢失。",
  "databases.haFailoverCancel": "取消",
  "databases.haFailoverConfirm": "触发故障切换",
  "databases.haFailoverSuccess": "已触发 {name} 的故障切换。",
  "databases.haFailoverError": "无法触发 {name} 的故障切换，请重试。",
  "databases.haReadReplicas": "只读副本",
  "databases.haReadReplicasEmpty": "暂无命名只读副本。",
  "databases.haReplicaInternal": "内部",
  "databases.haReplicaExternal": "外部",
  "databases.haAddReplica": "添加只读副本",
  "databases.haAddReplicaTitle": "添加只读副本",
  "databases.haAddReplicaBody":
    "只读副本是一个单独计费的实例，从主库同步数据，并在自己的地址上提供只读查询。",
  "databases.haReplicaNameLabel": "名称",
  "databases.haReplicaNameHint":
    "小写字母、数字和连字符，最多 {max} 个字符。名称会成为副本主机名的一部分。",
  "databases.haReplicaNameInvalid":
    "请使用 1–{max} 个小写字母、数字或连字符，并以字母或数字开头和结尾。",
  "databases.haReplicaNameDuplicate": "此数据库已有名为 {name} 的只读副本。",
  "databases.haAddReplicaSubmit": "添加副本",
  "databases.haAddReplicaSuccess": "正在创建只读副本 {name}。",
  "databases.haAddReplicaError": "无法添加只读副本 {name}。",
  "databases.haRemoveReplica": "移除",
  "databases.haRemoveReplicaTitle": "移除只读副本 {name}？",
  "databases.haRemoveReplicaBody":
    "该副本的实例将被删除，其连接字符串将失效。主库不受影响。",
  "databases.haRemoveReplicaConfirm": "移除副本",
  "databases.haRemoveReplicaSuccess": "正在移除只读副本 {name}。",
  "databases.haRemoveReplicaError": "无法移除只读副本 {name}。",
  "databases.haReplicaPlanUnsupported": "此数据库的套餐不支持只读副本。",
  "databases.haReplicaLimitReached": "此数据库已达到 {max} 个只读副本的上限。",
  "databases.haReplicaStorageTooSmall":
    "只读副本至少需要 {min} GB 存储；此数据库为 {current} GB。",
  "databases.haNotEnabled": "该数据库未启用高可用。",
  "databases.haPlanUnsupported":
    "高可用需要至少 1 个 CPU 的规格，当前规格不支持。",
  "databases.haToggleLabel": "高可用",
  "databases.haStarting":
    "备用实例正在另一节点上启动，就绪后即可进行故障切换。",
  "databases.haStopping": "正在关闭高可用，备用实例将被移除。",
  "databases.haEnableTitle": "为 {name} 启用高可用？",
  "databases.haEnableBody":
    "启用 HA 需要重启数据库。数据库将暂时不可用（通常不超过五分钟）。之后，备用实例将在与主实例同一数据中心的另一节点上运行。其计算套餐和存储与主实例相同，主实例不可用达 30 秒时自动接管，并按主实例同等价格计费。",
  "databases.haEnablePrice": "备用实例费用为 {price}。",
  "databases.haEnableConfirm": "启用 HA",
  "databases.haDisableTitle": "为 {name} 关闭高可用？",
  "databases.haDisableBody":
    "备用实例将被移除。主实例故障时，数据库将不可用，直到其恢复。",
  "databases.haDisableConfirm": "关闭高可用",
  "databases.haEnableSuccess": "正在为 {name} 启用高可用。",
  "databases.haDisableSuccess": "正在为 {name} 关闭高可用。",
  "databases.haEnableError": "无法为 {name} 启用高可用。",
  "databases.haDisableError": "无法为 {name} 关闭高可用。",
  "databases.planPickerHAUnsupported":
    "{name} 不支持高可用（需要至少 1 个 CPU）。请先关闭高可用。",
  "databases.planPickerStorageUnsupported":
    "{name} 最多支持 {max} GB 存储。该数据库已有 {current} GB，且无法缩容。请选择存储容量足够的规格。",
  "databases.planPickerReplicasUnsupported":
    "{name} 的只读副本上限为 {max}，该数据库当前有 {current} 个。",
  "databases.planPickerAutoscalingUnsupported":
    "{name} 不支持磁盘自动扩容。请先关闭磁盘自动扩容。",
  "databases.planPickerPoolerUnsupported":
    "{name} 不支持连接池。请先关闭连接池。",
  // --- Plan section (m16) ---
  "databases.planTitle": "计算套餐",
  "databases.planDescription":
    "更改计算套餐。没有备用实例的数据库会重启以应用更改，期间约一到两分钟不可用。数据会保留。",
  "databases.planPickerSave": "保存",
  "databases.planPickerCancel": "取消",
  "databases.reviewComputeLead": "检查你选择的计算和存储。",
  "databases.reviewStorageLead": "检查你选择的存储。",
  "databases.reviewEditHighAvailability": "编辑高可用",
  "databases.reviewReplicaCount_other": "{count} 个副本",
  "databases.reviewStorageInstances_other": "{size} GB（{count} 个实例）",
  "databases.reviewUnavailableSeconds":
    "更新期间，你的数据库将有几秒钟不可用。",
  "databases.reviewUnavailableMinutes":
    "更新期间，你的数据库将有几分钟不可用。",
  "databases.reviewUnavailableReplicasSeconds":
    "更新期间，你的数据库及其副本将有几秒钟不可用。",
  "databases.reviewUnavailableReplicasMinutes":
    "更新期间，你的数据库及其副本将有几分钟不可用。",
  "databases.reviewUpdateCompute": "更新计算",
  "databases.reviewUpdateStorage": "更新存储",
  "databases.planPickerSuccess": "正在更新规格至 {name}……",
  "databases.planPickerError": "无法更新规格，请重试。",
  "databases.storageTitle": "存储",
  "databases.storageSize": "{size} GB",
  "databases.storageFixed":
    "免费数据库的存储容量固定。升级到付费规格即可增加存储。",
  "databases.storageAlmostFull":
    "你的数据库即将存满。这可能导致数据库读写出错，还可能导致自动备份无法进行。请考虑清理数据库中的部分空间，或{action}。",
  "databases.storageAlmostFullIncrease": "增加它的存储",
  "databases.storageAlmostFullUpgrade": "升级到存储更大的计算套餐",
  "databases.storageAlmostFullSupport": "{support}创建自定义计算套餐",
  "databases.storageFullUpgrade": "升级到付费规格并增加它的存储",
  "databases.storageFullTitle": "数据库已暂停：存储已满",
  "databases.storageFullSuspended":
    "你的数据库超出了存储上限，为防止数据丢失已被暂停。请点击本页底部的{resume}，然后在 30 分钟内{action}，否则它会再次被暂停。",
  "databases.storageFullUnavailableTitle": "数据库不可用：存储已满",
  "databases.storageFullUnavailable":
    "你的数据库的存储已用尽，无法启动。为避免它被暂停，请{action}。",
  "databases.recoveryFailedTitle": "恢复失败",
  "databases.recoveryFailedDelete":
    "{delete} 位于本页底部。源数据库及其备份不受影响。",
  "databases.storageEdit": "编辑",
  "databases.storageEditAria": "编辑存储",
  "databases.storageEditTitle": "编辑 {name} 的存储",
  "databases.storageEditBody":
    "请输入大于当前 {current} GB 的 {step} GB 整数倍。存储扩容后无法缩减。",
  "databases.storageEditLabel": "存储（GB）",
  "databases.storageCooldownLead": "存储最近已扩容，可以再次扩容",
  "databases.storageEditStep": "请输入 {step} GB 的整数倍。",
  "databases.storageEditNotGreater":
    "请输入大于当前 {current} GB 的值。存储无法缩减。",
  "databases.storageEditTooLarge": "{name} 最多支持 {max} GB 存储。",
  "databases.storageEditSave": "保存",
  "databases.storageEditSuccess": "正在将存储扩容至 {size} GB…",
  "databases.storageEditError": "无法更新存储，请重试。",
  // --- Name row (w9/m3; edit-in-place w5/m55) ---
  "databases.nameEdit": "编辑数据库名称",
  "databases.nameDescription":
    "更改显示名称。数据库 ID 和所有连接信息保持不变。",
  "databases.nameSuccess": "数据库已重命名为 {name}。",
  "databases.nameError": "无法重命名数据库，请重试。",
  "databases.nameConflict": "此工作区中已存在同名数据库。",
  "databases.nameInvalid":
    "请输入最多 100 个字符的名称，不能包含换行或控制字符。",
  "databases.replicaNameDescription": "数据库的唯一名称。",
  "databases.replicaNameConflict": "此 Postgres 中已存在同名只读副本。",
  // --- Insights panel (w2/m25) ---
  "databases.insightsTitle": "洞察",
  "databases.insightsDescription": "进程、查询性能、存储及配置的实时内省。",
  "databases.insightsRefresh": "刷新洞察",
  "databases.insightsUnavailable": "不可用 — 无法读取这些数据。",
  "databases.insightsSuspended": "此数据库已暂停。恢复后即可查看洞察。",
  "databases.insightsCreating":
    "此数据库仍在创建中。状态变为“可用”后将显示洞察。",
  "databases.insightsRecovering":
    "此数据库仍在恢复中。状态变为“可用”后将显示洞察。",
  "databases.insightsRecoveryFailed":
    "此数据库的恢复失败，没有洞察数据。请删除它，然后从源数据库重新发起恢复。",
  "databases.insightsUpgrading":
    "正在进行离线 PostgreSQL 升级。数据库恢复“可用”后将再次显示洞察。",
  "databases.insightsRestarting":
    "此数据库正在重启。状态变为“可用”后将显示洞察。",
  "databases.insightsSizeTitle": "存储",
  "databases.insightsNoSizes": "暂无存储数据。",
  "databases.insightsProcessesTitle": "活跃进程",
  "databases.insightsNoProcesses": "没有活跃进程。",
  "databases.insightsTopQueriesTitle": "热门查询",
  "databases.insightsNoTopQueries":
    "暂无查询。你的应用和 SQL 控制台运行的语句会显示在这里。",
  "databases.insightsQueryHidden": "已隐藏",
  "databases.insightsMaskedNote":
    "部分记录属于其他数据库角色，PostgreSQL 不向此视图显示它们的 SQL。该行的其余信息均为真实数据。",
  "databases.insightsTableScansTitle": "表扫描",
  "databases.insightsNoTableScans": "暂无用户表扫描统计。",
  "databases.insightsParamsDeclaredValue": "声明值",
  "databases.insightsParamsObservedValue": "观测设置",
  "databases.insightsParamsObservedHint":
    "实时设置；这并不确认请求的值已生效。",
  "databases.insightsParamsNotObserved":
    "尚未观测到请求的覆盖配置，可能正在等待生效或配置无效。",
  "databases.insightsParamsObservationUnavailable": "目前无法验证此覆盖配置。",
  "databases.insightsParamsTitle": "参数覆盖",
  "databases.insightsParamsDescription":
    "此数据库在参数覆盖下线前声明的设置。它们仍然生效，但无法再在此修改；如需设置会话默认值，请在 SQL 控制台使用 ALTER DATABASE … SET。",
  "databases.insightsEffectiveParamsTitle": "非默认参数",
  "databases.insightsEffectiveParamsDescription":
    "当前生效且非默认的所有设置，包括由平台管理的设置。只读。",
  "databases.insightsNoParams": "所有参数均为默认值。",
  "databases.insightsColTable": "表",
  "databases.insightsColRelation": "表或索引",
  "databases.insightsIndexOn": "{table} 的索引",
  "databases.insightsColSize": "大小",
  "databases.insightsColUser": "用户",
  "databases.insightsColState": "状态",
  "databases.insightsColDuration": "持续时间",
  "databases.insightsColQuery": "查询",
  "databases.insightsColCalls": "调用次数",
  "databases.insightsColTotalTime": "总耗时",
  "databases.insightsColMeanTime": "平均耗时",
  "databases.insightsColSeqScans": "顺序扫描",
  "databases.insightsColIdxScans": "索引扫描",
  "databases.insightsColLiveRows": "活跃行数",
  "databases.insightsColParam": "参数",
  "databases.insightsColSetting": "值",
  "databases.insightsColSource": "来源",
  "databases.sqlTitle": "SQL 控制台",
  "databases.sqlDescription":
    "对该数据库运行一条 SQL 语句。结果最多返回 500 行，查询将在 10 秒后超时。",
  "databases.sqlEditorLabel": "SQL 查询",
  "databases.sqlShortcut": "按 Ctrl+Enter 或 ⌘+Enter 运行",
  "databases.sqlCreating":
    "此数据库仍在创建中。状态变为“可用”后即可运行 SQL；你的查询和历史记录会保留。",
  "databases.sqlRecovering":
    "此数据库仍在恢复中。状态变为“可用”后即可运行 SQL；你的查询和历史记录会保留。",
  "databases.sqlRecoveryFailed":
    "此数据库的恢复失败，无法运行 SQL。请删除它，然后从源数据库重新发起恢复。",
  "databases.sqlUpgrading":
    "正在进行离线 PostgreSQL 升级。数据库恢复“可用”后即可再次运行 SQL；你的查询和历史记录会保留。",
  "databases.sqlRestarting":
    "此数据库正在重启。请等待其变为“可用”后再运行 SQL；你的查询和历史记录会保留。",
  "databases.sqlSuspended":
    "此数据库已暂停。请恢复后再运行 SQL；你的查询和历史记录会保留。",
  "databases.sqlRun": "运行查询",
  "databases.sqlRunning": "运行中…",
  "databases.sqlUnknownError": "无法运行查询，请重试。",
  "databases.sqlReturnedRows_other": "返回 {count} 行",
  "databases.sqlAffectedRows_other": "影响 {count} 行",
  "databases.sqlTruncated": "结果已限制为 {limit} 行",
  "databases.sqlNull": "NULL",
  "databases.sqlNullLabel": "SQL NULL（无值）",
  "databases.sqlNoRows": "查询未返回任何行。",
  "databases.sqlPrevious": "上一页",
  "databases.sqlNext": "下一页",
  "databases.sqlPage": "第 {page} 页，共 {pages} 页",
  "databases.sqlHistory": "查询历史",
  "databases.sqlClearHistory": "清除",
  "databases.sqlNoHistory": "本次浏览器会话中运行的查询会显示在这里。",
  "databases.sqlConfirmTitle": "运行可能修改数据的语句？",
  "databases.sqlConfirmDescription":
    "该语句未被识别为只读语句。它可能更改或删除数据库数据，且 bex 无法撤销。",
  "databases.sqlConfirmCancel": "取消",
  "databases.sqlConfirmRun": "运行语句",
  // --- Sidebar and page headings (w3/m641) ---
  "databases.navInfo": "信息",
  "databases.navLogs": "日志",
  "databases.navMetrics": "指标",
  "databases.navPlan": "套餐",
  "databases.navApps": "应用",
  "databases.navRecovery": "恢复",
  "databases.logsRangeLabel": "时间范围",
  "databases.logsLoading": "正在加载数据库日志…",
  "databases.logsEmptyTitle": "暂无数据库日志",
  "databases.logsEmptyBody": "此时间范围内的 Postgres 输出将显示在这里。",
  "databases.fieldNameDescription": "Postgres 实例的唯一名称。",
  "databases.fieldDatabaseNameDescription":
    "Postgres 的 dbname，仅能在创建时设置。留空则自动生成。",
  "databases.fieldDatabaseUserDescription":
    "拥有该数据库的 Postgres 用户，仅能在创建时设置。留空则自动生成。",
  "databases.fieldPlanDescription":
    "设置数据库的内存和 CPU，之后可以更改计算套餐。",
  "databases.planPaymentAddTitle": "添加付款方式",
  "databases.planPaymentUpdateTitle": "更新付款方式",
  "databases.planPaymentAddToUpgradeTitle": "添加付款方式以升级",
  "databases.planPaymentUpdateToUpgradeTitle": "更新付款方式以升级",
  "databases.planPaymentHeldMessage":
    "在工作区拥有有效的银行卡之前，此数据库将保持暂停状态。",
  "databases.planPaymentInvalidMessage": "工作区的银行卡无效。",
  "databases.planPaymentResumeMessage": "升级后此数据库将恢复运行。",
  "databases.planPaymentAddCard": "添加银行卡",
  "databases.planPaymentUpdateCard": "更新银行卡",
  "databases.planPickerAddCardAndSave": "添加银行卡并保存",
  "databases.planPickerUpdateCardAndSave": "更新银行卡并保存",
  "databases.planCardStepAddTitle": "添加银行卡以升级",
  "databases.planCardStepUpdateTitle": "更新银行卡以升级",
  "databases.planCardStepDescription":
    "{name} 是付费套餐。接下来你将查看新的价格。",
  "databases.planCardStepWaiting":
    "请在新标签页中完成。银行卡保存后，此处会打开价格确认。",
  "databases.planPickerFree":
    "免费数据库会在 30 天后过期，仅适用于测试和原型开发。",
  "databases.fieldDiskDescription":
    "数据库容量（GB）。之后可以扩容，但不能缩小。",
  "databases.fieldDiskUnit": "GB",
  "databases.fieldVersionDescription": "数据库运行的 PostgreSQL 主版本。",
  // --- Apps: admin apps (Render's Postgres Apps page, w4/m551) ---
  "databases.adminAppsDescription":
    "在此数据库所在的环境中将管理应用部署为 Web 服务，并通过专用网络连接到数据库。",
  "databases.adminAppsErrorTitle": "无法加载应用",
  "databases.adminAppsErrorBody": "加载此数据库的应用时出错，请稍后重试。",
  "databases.adminAppPgAdminDescription":
    "通用的 PostgreSQL 管理工具。管理模式、表和索引，运行一次性查询并查看其执行过程（EXPLAIN）。",
  "databases.adminAppPgHeroDescription":
    "数据库的性能仪表板。监控资源使用情况，分析活动连接，并检查最近的查询以找出瓶颈。",
  "databases.adminAppDocs": "阅读文档",
  "databases.adminAppDeploy": "部署应用",
  "databases.adminAppOpen": "打开应用",
  "databases.adminAppManage": "管理",
  "databases.adminAppDialogTitle": "创建 {app} 应用",
  "databases.adminAppDialogDescription":
    "这将在与数据库相同的环境中部署一个新的 Web 服务。你可以像配置其他 Web 服务一样配置它。",
  "databases.adminAppAuthentication": "身份验证",
  "databases.adminAppAuthenticationHint":
    "我们已为你的 {app} 实例自动生成用户名和密码，你可以在下方修改。",
  "databases.adminAppUsername": "用户名",
  "databases.adminAppPassword": "密码",
  "databases.adminAppShow": "显示{field}",
  "databases.adminAppHide": "隐藏{field}",
  "databases.adminAppMonthlyCharges": "每月费用",
  "databases.adminAppMonthlyChargesHint":
    "Web 服务实例按秒计费并按比例折算。下方仅列出 {app} 的费用。",
  "databases.adminAppBillingStarter": "Web 服务 - Starter 实例",
  "databases.adminAppBillingFree": "Web 服务 - Free 实例",
  "databases.adminAppBillingDisk": "磁盘 - {size}GB",
  "databases.adminAppBillingPrice": "${usd} / 月",
  "databases.adminAppDeploySubmit": "部署 {app}",
  "databases.adminAppDeployed": "已将 {app} 部署为 {service}。",
  "databases.adminAppDeployError": "无法创建应用，要重试吗？",
  "databases.adminAppPaymentRequired": "请为此工作区添加付款方式以部署 {app}。",
  "databases.adminAppErrorTitle": "错误",
  "databases.connectInternalTitle": "内部数据库 URL",
  "databases.connectExternalTitle": "外部数据库 URL",
  "databases.connectCliTitle": "PSQL 命令",
  "databases.connectCertPendingBody":
    "正在签发公共受信任证书（通常需要几分钟）。在此之前，请使用「信息」页「{link}」卡片中的 CA 或 sslmode=require 连接。签发完成后，外部 URL 无需 CA，与 Render 一致；重新打开「连接」即可刷新。",
  "databases.connectCertFailedBody":
    "此数据库的公共受信任证书签发失败，bex 会自动重试。在此期间 CA 方式仍可使用：请使用「信息」页「{link}」卡片中的 CA 或 sslmode=require 连接。",
  "databases.datadogKeyLabel": "Datadog API 密钥",
  "databases.datadogKeyHelp":
    "用于向 Datadog 发送指标的 API 密钥。设置后将启用 Datadog 监控。",
  "databases.datadogSiteLabel": "Datadog 区域",
  "databases.datadogSiteHelp": "用于向 Datadog 发送指标的区域代码。",
  "databases.datadogSiteDefault": "{site}（默认）",
  "databases.datadogRecoveryHint":
    "留空则复制此数据库的 Datadog API 密钥和区域。",
  "databases.datadogConfigured": "已配置",
  "databases.datadogNotConfigured": "未配置",
  "databases.datadogAddTitle": "添加 Datadog API 密钥",
  "databases.datadogAddBody":
    "启用 Datadog 集成后，你将获得更多关于 Postgres 实例主机和磁盘的指标。",
  "databases.datadogReadDocs": "阅读文档",
  "databases.datadogKeyRequired": "需要 API 密钥",
  "databases.datadogKeyTooLong": "datadogAPIKey 最多 {max} 个字符",
  "databases.datadogAddErrorTitle": "错误：",
  "databases.datadogAddError": "添加 Datadog API 密钥时出错。",
  "databases.datadogAddWarning":
    "启用 Datadog 需要重启你的 Postgres 实例，会造成短暂停机。副本也会被重启。",
  "databases.datadogAddSubmit": "启用 Datadog",
  "databases.datadogRemoveTitle": "移除 Datadog API 密钥",
  "databases.datadogRemoveBody": "移除 Datadog API 密钥将{restart}。",
  "databases.datadogRemoveRestart": "重启数据库",
  "databases.datadogRemoved": "已移除 Datadog API 密钥。",
  "databases.datadogRemoveError": "移除 Datadog API 密钥时出错。",
  "databases.replicaPrimary": "主库",
  "databases.replicaPoolTooltip":
    "副本沿用主库的设置。如需更改此副本，请更改主库。",
  "databases.replicaInstanceTitle": "Postgres 实例",
  "databases.replicaComputePlan": "计算套餐",
  "databases.replicaComputePlanNote":
    "副本始终使用其主库的计算套餐。如需升级副本，请升级主库。",
  "databases.replicaPlanNotice":
    "副本始终使用其主库的套餐。如需升级副本的套餐，请{link}。",
  "databases.replicaPlanNoticeLink": "升级主库的套餐",
  "databases.replicaRecoveryNotice": "仅为主库创建备份。",
  "databases.replicaDelete": "删除副本",
  "databases.replicaDeleteTitle": "删除只读副本 {name}？",
  "databases.replicaRestart": "重启副本",
  "databases.replicaRestartBody": "重启期间，副本将在几分钟内不可用。",
};

export default zhDatabases;

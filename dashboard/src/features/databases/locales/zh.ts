import type { TranslationEntry } from "@/i18n";

const zhDatabases: Record<string, TranslationEntry> = {
  "databases.resourceType": {
    message: "数据库",
    description: "Managed Postgres resource type used in document titles",
  },
  "databases.headerType": {
    message: "PostgreSQL",
    description:
      "Small-caps resource type eyebrow above the database name in the header (Render's POSTGRESQL, w3/133)",
  },
  // --- List page stat tiles ---
  "databases.statTotal": {
    message: "数据库总数",
    description: "Databases page stat card label",
  },
  "databases.statAvailable": {
    message: "可用",
    description: "Databases page stat card label (healthy databases)",
  },
  "databases.statCreating": {
    message: "创建中",
    description: "Databases page stat card label (provisioning databases)",
  },
  // --- List table ---
  "databases.cardTitle": {
    message: "数据库",
    description: "Databases table card title",
  },
  "databases.colName": {
    message: "名称",
    description: "Databases table column header",
  },
  "databases.colStatus": {
    message: "状态",
    description: "Databases table column header",
  },
  "databases.colPlan": {
    message: "实例类型",
    description: "Databases table column header (compute plan / tier)",
  },
  "databases.colVersion": {
    message: "版本",
    description: "Databases table column header (PostgreSQL major version)",
  },
  "databases.colStorage": {
    message: "存储",
    description: "Databases table column header (disk size)",
  },
  "databases.colCreated": {
    message: "创建时间",
    description: "Databases table column header (relative age from createdAt)",
  },
  "databases.colActions": {
    message: "操作",
    description: "Databases table actions column header (screen-reader only)",
  },
  // --- Status badges ---
  "databases.statusAvailable": {
    message: "可用",
    description: "Database status badge (CNPG cluster healthy)",
  },
  "databases.statusCreating": {
    message: "创建中",
    description: "Database status badge (provisioning)",
  },
  "databases.statusRecovering": {
    message: "正在恢复",
    description:
      "Database status badge (Render's recovery_in_progress: a point-in-time recovery's new database while its backup is restored, before Creating; w6/m731)",
  },
  "databases.statusRecoveryFailed": {
    message: "恢复失败",
    description:
      "Database status badge (Render's recovery_failed: a point-in-time recovery whose restore failed; it never becomes available and is deleted to try again; w6/m731)",
  },
  "databases.statusRestarting": {
    message: "重启中",
    description:
      "Database status badge (Render's config_restart: an established store restarting after a config change, restart, or resume — not a first provision)",
  },
  "databases.statusUpgrading": {
    message: "升级中",
    description: "Database status badge (offline PostgreSQL major upgrade)",
  },
  "databases.statusUnavailable": {
    message: "不可用",
    description: "Database status badge (provisioning failed)",
  },
  "databases.statusSuspended": {
    message: "已暂停",
    description:
      "Database status badge (hibernated; suspension wins over the status enum)",
  },
  "databases.statusUnknown": {
    message: "未知",
    description: "Database status badge for an unrecognized status",
  },
  // --- List states ---
  "databases.errorTitle": {
    message: "无法加载数据库",
    description: "Databases list error card title",
  },
  "databases.errorBody": {
    message: "对 bex-api 的请求失败。请检查网络连接后重试。",
    description: "Databases list error card body",
  },
  "databases.emptyTitle": {
    message: "还没有数据库",
    description: "Databases list empty state title",
  },
  "databases.emptyBody": {
    message: "创建你的第一个托管 Postgres，它会显示在这里。",
    description: "Databases list empty state body",
  },
  // --- Row actions / delete ---
  "databases.actionsMenu": {
    message: "{name} 的操作",
    description: "Accessible label for the per-row actions trigger",
  },
  "databases.actionDelete": {
    message: "删除",
    description: "Row action: permanently delete the database",
  },
  "databases.deleteConfirmTitle": {
    message: "删除 {name}？",
    description: "Delete-confirmation dialog title",
  },
  "databases.deleteConfirmBody": {
    message: "此操作无法撤销。确定要删除此 Postgres 实例吗？",
    description: "Delete-confirmation dialog body (Render-style copy)",
  },
  "databases.deleteConfirmPrompt": {
    message: "在下方输入 {phrase} 以确认。",
    description:
      "Body prompt naming the exact 'sudo delete postgres <name>' phrase (rendered bold by SudoCommandField)",
  },
  "databases.deleteCancel": {
    message: "取消",
    description: "Delete-confirmation dialog cancel button",
  },
  "databases.deleteConfirm": {
    message: "删除数据库",
    description: "Delete-confirmation dialog confirm button",
  },
  "databases.deleteSuccess": {
    message: "正在删除 {name}…",
    description: "Toast after a delete request is accepted",
  },
  "databases.deleteError": {
    message: "无法删除 {name}。请重试。",
    description: "Toast when a delete request fails",
  },
  // --- Create dialog ---
  "databases.createTitle": {
    message: "新建 Postgres 数据库",
    description: "Create-database dialog title",
  },
  "databases.createDescription": {
    message: "创建一个托管的 PostgreSQL 实例。",
    description: "Create-database dialog description",
  },
  "databases.fieldName": {
    message: "名称",
    description: "Create-database form field label (database name)",
  },
  "databases.fieldNamePlaceholder": {
    message: "my-database",
    description: "Create-database name input placeholder",
  },
  "databases.fieldNameError": {
    message: "请输入最多 100 个字符的名称，不能包含换行或控制字符。",
    description: "Create-database name validation message",
  },
  "databases.fieldDatabaseName": {
    message: "数据库",
    description: "Create-database physical PostgreSQL database label",
  },
  "databases.fieldDatabaseNamePlaceholder": {
    message: "orders_data",
    description: "Create-database physical PostgreSQL database placeholder",
  },
  "databases.fieldDatabaseUser": {
    message: "用户",
    description: "Create-database physical PostgreSQL owner-role label",
  },
  "databases.fieldDatabaseUserPlaceholder": {
    message: "orders_owner",
    description: "Create-database physical PostgreSQL owner-role placeholder",
  },
  "databases.fieldPhysicalNameReserved": {
    message: "“{name}” 是 PostgreSQL 保留的名称，请换一个名称。",
    description:
      "Create-database / add-user validation for a name the managed PostgreSQL service reserves (postgres, template0/1, streaming_replica, public, none, pg_*, cnpg_*)",
  },
  "databases.fieldRoleReservedForDatadog": {
    message: "“{name}” 已保留给 Datadog 监控使用，请换一个名称。",
    description:
      "Create-database / add-user validation for datadog, the role Datadog monitoring's agent reads the database as (w6/m1097, w6/290)",
  },
  "databases.fieldRoleReservedByPlatform": {
    message: "“{name}” 是平台保留的名称，请换一个名称。",
    description:
      "Add-user validation for primaryuser and render, which Render's add-user form refuses for a new credential (w6/290)",
  },
  "databases.fieldPhysicalNameError": {
    message: "请使用最多 63 个小写字母、数字和下划线，并以字母或下划线开头。",
    description: "Create-database physical PostgreSQL identifier validation",
  },
  "databases.fieldPlan": {
    message: "计算套餐",
    description: "Create-database form field label (plan / tier)",
  },
  "databases.fieldVersion": {
    message: "PostgreSQL 版本",
    description: "Create-database form field label (major version)",
  },
  "databases.fieldDisk": {
    message: "存储",
    description: "Create-database form field label (storage size)",
  },
  "databases.fieldDiskFixed": {
    message:
      "此套餐包含固定的 {size} GB 磁盘。选择更大的套餐即可自行设置存储。",
    description:
      "Create-database hint under a plan's fixed disk size, e.g. Free (w4/376)",
  },
  "databases.fieldDiskError": {
    message: "请输入 {min} 到 {max} GB 之间的整数。",
    description:
      "Create-database validation message when the disk size is below the plan floor or above the volume cap",
  },
  "databases.fieldPublic": {
    message: "公网访问",
    description: "Create-database form field label (external endpoint toggle)",
  },
  "databases.fieldPublicHint": {
    message: "在“访问控制”中加以限制之前，持有效凭据即可从任意 IP 地址连接。",
    description:
      "Create-database public toggle helper text; the toggle starts on, as a Render database is reachable by default (w4/553)",
  },
  "databases.fieldPublicHintOff": {
    message: "外部连接已被阻止，私有网络中的服务仍可连接。",
    description:
      "Create-database public toggle helper text once switched off: the database is created private (w4/553)",
  },
  "databases.fieldHighAvailability": {
    message: "高可用",
    description: "Create-database high availability toggle label (w2/m171)",
  },
  "databases.fieldHighAvailabilityHint": {
    message:
      "在另一节点上运行备用实例，主实例故障时自动接管。备用实例按主实例同等价格计费。",
    description:
      "Create-database HA toggle helper text on a plan that offers HA",
  },
  "databases.fieldHighAvailabilityPlanUnsupported": {
    message: "{name} 不支持高可用。请选择至少 1 个 CPU 的规格。",
    description:
      "Create-database HA toggle helper text when the selected plan is below 1 CPU (Render's rule)",
  },
  "databases.createCancel": {
    message: "取消",
    description: "Create-database dialog cancel button",
  },
  "databases.createSubmit": {
    message: "创建数据库",
    description: "Create-database dialog submit button",
  },
  "databases.createSuccess": {
    message: "正在创建 {name}…",
    description:
      "Toast after a create request is accepted (provisioning is async)",
  },
  "databases.createError": {
    message: "无法创建 {name}。请重试。",
    description: "Toast when a create request fails",
  },
  "databases.capLimitTitle": {
    message: "已达到 Postgres 上限",
    description:
      "Alert title when the workspace's Postgres creation cap is hit (w7/m9)",
  },
  "databases.capLimitUpgrade": {
    message: "升级套餐",
    description:
      "Upgrade CTA button inside the Postgres cap-limit Alert (w7/m9)",
  },
  // --- Detail metadata ---
  "databases.metaTitle": {
    message: "常规",
    description: "Info page's General card title (Render's General, w6/m1096)",
  },
  "databases.statusReasonClusterFailed": {
    message: "数据库集群拒绝了该配置，最近的更改未能生效。",
    description:
      "Why an unavailable database is unavailable: the operator's ClusterFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonClusterReadFailed": {
    message: "无法读取数据库集群的状态。",
    description:
      "Why an unavailable database is unavailable: the operator's ClusterReadFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonNetworkPolicyFailed": {
    message: "无法应用数据库的网络策略。",
    description:
      "Why an unavailable database is unavailable: the operator's NetworkPolicyFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonDiskAutoscalingFailed": {
    message: "无法应用磁盘自动扩容。",
    description:
      "Why an unavailable database is unavailable: the operator's DiskAutoscalingFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonExportFailed": {
    message: "无法创建数据库导出。",
    description:
      "Why an unavailable database is unavailable: the operator's ExportFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonPoolerFailed": {
    message: "无法预配连接池。",
    description:
      "Why an unavailable database is unavailable: the operator's PoolerFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonExtensionsFailed": {
    message: "数据库的托管扩展无法安装，因此暂不可用。",
    description:
      "Why an unavailable database is unavailable: the operator's ExtensionsFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonPostUpgradeBackupFailed": {
    message: "版本升级后的备份未能完成。",
    description:
      "Why an unavailable database is unavailable: the operator's PostUpgradeBackupFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonMajorVersionUpgradeFailed": {
    message: "主版本升级失败；数据库仍保持当前版本。",
    description:
      "Why an unavailable database is unavailable: the operator's MajorVersionUpgradeFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonStorageShrinkRejected": {
    message: "Postgres 存储只能扩容：磁盘容量不能低于已分配的 {size} GB。",
    description:
      "Why an unavailable database is unavailable: the operator's StorageShrinkRejected Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonRecoveryUnavailable": {
    message: "无法恢复数据库：未配置备份存储。",
    description:
      "Why an unavailable database is unavailable: the operator's RecoveryUnavailable Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonRecoveryFailed": {
    message:
      "源数据库的备份恢复失败，因此该数据库从未变为可用。请删除它并重新发起恢复。",
    description:
      "Why a failed recovery failed: the operator's RecoveryFailed Ready reason (bex-api statusReasonCode, w6/m731)",
  },
  "databases.statusReasonBackupStoreUnavailable": {
    message: "无法设置数据库的备份存储。",
    description:
      "Why an unavailable database is unavailable: the operator's BackupStoreUnavailable Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonScheduledBackupFailed": {
    message: "无法安排每日备份。",
    description:
      "Why an unavailable database is unavailable: the operator's ScheduledBackupFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonScheduledBackupCleanupFailed": {
    message: "无法移除每日备份计划。",
    description:
      "Why an unavailable database is unavailable: the operator's ScheduledBackupCleanupFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.metaStatus": {
    message: "状态",
    description: "Database detail metadata row label",
  },
  "databases.metaPlan": {
    message: "计算套餐",
    description: "Database detail metadata row label",
  },
  "databases.metaVersion": {
    message: "版本",
    description: "Database detail metadata row label",
  },
  "databases.versionLabel": {
    message: "PostgreSQL {version}",
    description: "Formatted PostgreSQL major version label",
  },
  "databases.versionUpgradeDowntime": {
    message: "升级期间，数据库及其所有副本将暂时不可用。",
    description:
      "Version upgrade page: first sentence of the downtime notice under Upgrade this database",
  },
  "databases.versionUpgradeConfirm": {
    message: "升级到 PostgreSQL {version}",
    description:
      "Version upgrade page: the button that starts the upgrade of this database",
  },
  "databases.versionUpgradeAccepted": {
    message: "正在开始升级到 PostgreSQL {version}",
    description: "Toast after a PostgreSQL major-version upgrade is accepted",
  },
  "databases.versionUpgradeError": {
    message: "无法开始 PostgreSQL 升级。请重试。",
    description: "Fallback error when the PostgreSQL upgrade mutation fails",
  },
  "databases.versionUpgradeDowntimeDetail": {
    message: "通常不到一小时即可完成。升级完成前，数据库及其副本将不可用。",
    description: "Version upgrade page: second sentence of the downtime notice",
  },
  "databases.versionUpgradeHeading": {
    message: "Postgres 版本升级",
    description:
      "Version upgrade page title and document title (Render: Postgres Version Upgrades)",
  },
  "databases.versionUpgradeCurrent": {
    message: "当前版本：PostgreSQL {version}",
    description:
      "Version upgrade page: badge naming the database's current major version",
  },
  "databases.versionUpgradeLatest": {
    message: "此数据库已在运行受支持的最新 PostgreSQL 版本。",
    description:
      "Version upgrade page: shown when the database already runs the latest major",
  },
  "databases.versionUpgradeStepsTitle": {
    message: "升级步骤",
    description: "Version upgrade page: heading over the upgrade steps",
  },
  "databases.versionUpgradeStepsDocs": {
    message: "有关升级的更多详情，请{docs}。",
    description:
      "Version upgrade page: sentence after the steps heading; {docs} is the See the docs link",
  },
  "databases.versionUpgradeDocsLink": {
    message: "查看文档",
    description: "Version upgrade page: link to the upgrade documentation",
  },
  "databases.versionUpgradeChangesTitle": {
    message: "升级会对数据库做出以下无法撤销的更改：",
    description:
      "Version upgrade page: title of the list of changes an upgrade makes for good",
  },
  "databases.versionUpgradeChangePitr": {
    message: "时间点恢复将从升级时重新开始：数据库无法恢复到升级之前的时间点。",
    description:
      "Version upgrade page: irreversible change — point-in-time recovery restarts at the upgrade",
  },
  "databases.versionUpgradeChangeExtensions": {
    message: "已安装的扩展将通过 ALTER EXTENSION UPDATE 更新。",
    description:
      "Version upgrade page: irreversible change — installed extensions are updated with ALTER EXTENSION UPDATE",
  },
  "databases.versionUpgradeChangeNoDowngrade": {
    message: "数据库无法退回到 PostgreSQL {version}。",
    description:
      "Version upgrade page: irreversible change — no return to the current major",
  },
  "databases.versionUpgradeBlockedTitle": {
    message: "扩展阻止了升级",
    description:
      "Version upgrade page: title of the notice listing extensions that block the upgrade",
  },
  "databases.versionUpgradeBlockedBody": {
    message: "启用了以下扩展的数据库无法升级。请先删除它们（DROP EXTENSION）：",
    description:
      "Version upgrade page: explanation above the list of blocking extensions",
  },
  "databases.versionUpgradeStepsLabel": {
    message: "升级步骤",
    description:
      "Version upgrade page: accessible name of the ordered list of upgrade steps",
  },
  "databases.versionUpgradeCloneStep": {
    message: "升级此数据库的克隆（推荐）",
    description:
      "Version upgrade page: title of the first step (Render: Upgrade a clone of this database (recommended))",
  },
  "databases.versionUpgradeCloneBody": {
    message: "先在一次性副本上进行测试升级，确认升级能够顺利完成。",
    description: "Version upgrade page: why to clone first",
  },
  "databases.versionUpgradeCloneBilling": {
    message:
      "克隆与其他相同规格的数据库按相同方式计费。测试完成后请务必删除克隆。",
    description: "Version upgrade page: clone billing reminder",
  },
  "databases.versionUpgradeCloneAction": {
    message: "克隆此数据库",
    description:
      "Version upgrade page: button that creates the point-in-time clone",
  },
  "databases.versionUpgradeClonePitr": {
    message: "时间点恢复就绪后，即可克隆数据库。",
    description:
      "Version upgrade page: tooltip while the clone button waits for point-in-time recovery",
  },
  "databases.versionUpgradeCloneCreated": {
    message: "已创建克隆数据库：{name}。",
    description:
      "Version upgrade page: toast after the clone is created; {name} is the clone",
  },
  "databases.versionUpgradeCloneView": {
    message: "查看 Postgres 克隆",
    description: "Version upgrade page: link to the clone's own upgrade page",
  },
  "databases.versionUpgradeCloneError": {
    message: "无法创建克隆，请重试。",
    description:
      "Version upgrade page: fallback error when the clone cannot be created",
  },
  "databases.versionUpgradeThisStep": {
    message: "升级此数据库",
    description:
      "Version upgrade page: title of the step that upgrades this database",
  },
  "databases.versionUpgradeRunning": {
    message: "正在升级...",
    description:
      "Version upgrade page: upgrade button label while the upgrade runs",
  },
  "databases.versionUpgradeNotReady": {
    message: "数据库可用且时间点恢复初始化完成后，即可升级。",
    description:
      "Version upgrade page: tooltip while the upgrade button waits for the database and point-in-time recovery",
  },
  "databases.versionUpgradeReleaseNotes": {
    message: "阅读发行说明",
    description:
      "Version upgrade page: link to PostgreSQL's release notes for the target major",
  },
  "databases.versionUpgradeStatusLabel": {
    message: "升级状态与日志",
    description:
      "Version upgrade page: accessible name of a run's status and logs section",
  },
  "databases.versionUpgradeStateInProgress": {
    message: "进行中",
    description: "Version upgrade page: run state badge",
  },
  "databases.versionUpgradeStateSucceeded": {
    message: "成功",
    description: "Version upgrade page: run state badge",
  },
  "databases.versionUpgradeStateFailed": {
    message: "失败",
    description: "Version upgrade page: run state badge",
  },
  "databases.versionUpgradeLogsEmpty": {
    message: "符合搜索条件的日志将显示在这里。",
    description:
      "Version upgrade page: empty logs explanation for a finished run",
  },
  "databases.versionUpgradeLogsEmptyRunning": {
    message:
      "符合搜索条件的日志将显示在这里。升级开始后，日志可能需要几分钟才会出现。",
    description:
      "Version upgrade page: empty logs explanation while the run is in progress",
  },
  "databases.versionUpgradeLastAttempt": {
    message: "上次升级尝试",
    description:
      "Version upgrade page: title of the card holding the last finished run",
  },
  "databases.versionUpgradeSucceededTitle": {
    message: "升级成功",
    description: "Toast title when an upgrade the page watched succeeds",
  },
  "databases.versionUpgradeSucceededBody": {
    message: "数据库已更新到 Postgres {version}。",
    description: "Toast body when an upgrade the page watched succeeds",
  },
  "databases.versionUpgradeFailedTitle": {
    message: "升级失败",
    description: "Toast title when an upgrade the page watched fails",
  },
  "databases.versionUpgradeFailedBannerTitle": {
    message: "升级失败。",
    description:
      "Banner title on Info and the upgrade page for a failed upgrade nobody dismissed",
  },
  "databases.versionUpgradeFailedBody": {
    message: "数据库仍在运行当前版本。请查看升级日志，解决问题后再试。",
    description: "Banner and toast body for a failed upgrade",
  },
  "databases.versionUpgradeDismiss": {
    message: "关闭错误",
    description:
      "Button that acknowledges a failed upgrade (Render: Dismiss error)",
  },
  "databases.versionUpgradeDismissError": {
    message: "无法关闭错误，请重试。",
    description: "Fallback error when acknowledging a failed upgrade fails",
  },
  "databases.versionUpgradeAvailableTitle": {
    message: "PostgreSQL {version} 已可用。",
    description: "Info banner title when a newer PostgreSQL major is available",
  },
  "databases.versionUpgradeAvailableBody": {
    message: "升级可获得更好的性能和更多功能。",
    description: "Info banner body when a newer PostgreSQL major is available",
  },
  "databases.versionUpgradeViewOptions": {
    message: "查看升级选项",
    description: "Info banner button that opens the version upgrade page",
  },
  "databases.versionUpgradeAvailableDismiss": {
    message: "关闭",
    description:
      "Accessible name of the button that dismisses the newer-major banner",
  },
  "databases.versionUpgradeLink": {
    message: "升级版本",
    description:
      "Info Version row link when a newer major is available (Render: Upgrade version)",
  },
  "databases.versionUpgradeViewLink": {
    message: "查看升级",
    description:
      "Info Version row link while an upgrade runs (Render: View upgrade)",
  },
  "databases.versionUpgradeReviewLink": {
    message: "查看版本详情",
    description:
      "Info Version row link on the latest major (Render: Review version details)",
  },
  "databases.versionUpgradeCloneOf": {
    message: "此数据库是 {name} 的克隆。",
    description:
      "Banner title on a clone made for a test upgrade; {name} is its source database",
  },
  "databases.versionUpgradeCloneOfBody": {
    message:
      "克隆与其他相同规格的数据库按相同方式计费。测试完成后请务必删除此克隆。",
    description: "Banner body on a clone made for a test upgrade",
  },
  "databases.versionUpgradeDeleteClone": {
    message: "删除此克隆",
    description: "Clone banner button that opens the clone's delete action",
  },
  "databases.versionUpgradeGoToOriginal": {
    message: "前往原始数据库",
    description: "Clone banner link to the source database's upgrade page",
  },
  "databases.metaDatabaseName": {
    message: "数据库",
    description: "Database detail metadata row label (the normalized db name)",
  },
  "databases.metaDatabaseUser": {
    message: "用户",
    description: "Database detail metadata row label (owner role)",
  },
  "databases.metaStorage": {
    message: "存储",
    description: "Database detail metadata row label (disk size)",
  },
  "databases.diskAutoscalingLabel": {
    message: "磁盘自动扩容",
    description: "Label beside the database disk-usage chart toggle",
  },
  "databases.diskAutoscalingSize": {
    message: "当前 {current} GB · 上限 {cap} GB",
    description: "Current and maximum Postgres disk size beside autoscaling",
  },
  "databases.diskAutoscalingHint": {
    message:
      "使用率达到 90% 时，存储将增加 50% 并向上取整到 5 GB。扩容不可逆，且每 6 小时最多一次。",
    description: "Accessible explanation of Postgres disk autoscaling",
  },
  "databases.diskAutoscalingCurrentSize": {
    message: "当前 {current} GB",
    description: "Current disk size while plan limits are unavailable",
  },
  "databases.diskAutoscalingPlanUnsupported": {
    message: "当前规格不支持磁盘自动扩容。已启用的设置仍可关闭。",
    description: "Plan restriction beside the disk autoscaling switch",
  },
  "databases.diskAutoscalingEnabled": {
    message: "已启用磁盘自动扩容。",
    description: "Toast after enabling Postgres disk autoscaling",
  },
  "databases.diskAutoscalingDisabled": {
    message: "已停用磁盘自动扩容。",
    description: "Toast after disabling Postgres disk autoscaling",
  },
  "databases.diskAutoscalingError": {
    message: "无法更新磁盘自动扩容设置。请重试。",
    description: "Toast when the disk-autoscaling mutation fails",
  },
  "databases.metaHighAvailability": {
    message: "高可用",
    description:
      "Database detail metadata row label (HA — single-instance MVP is No)",
  },
  "databases.metaPublic": {
    message: "公网访问",
    description: "Database detail metadata row label (external endpoint)",
  },
  "databases.metaExternalHost": {
    message: "外部主机",
    description: "Database detail metadata row label (SNI hostname)",
  },
  "databases.metaCreated": {
    message: "创建时间",
    description: "Database detail metadata row label (relative age)",
  },
  "databases.metaExpires": {
    message: "到期时间",
    description:
      "Details row: when a free database expires (Render's expiresAt, w8/m126)",
  },
  "databases.expirySoon": {
    message: "该免费数据库将于 {expiresAt} 到期，届时将停止服务。",
    description: "Warning within 7 days of a free database's expiry",
  },
  "databases.expiryExpired": {
    message: "该免费数据库已到期并被暂停。它及其数据将于 {deleteAt} 被删除。",
    description:
      "Warning on an expired free database during its 14-day grace period",
  },
  "databases.expiryUpgrade": {
    message: "升级到付费规格",
    description: "Link from the expiry warning to the Plan section",
  },
  "databases.expiryHintSoon": {
    message: "即将到期",
    description: "List-row hint on a free database within 7 days of expiry",
  },
  "databases.expiryHintExpired": {
    message: "已到期",
    description: "List-row hint on an expired free database",
  },
  "databases.statusReasonFreeExpired": {
    message: "该免费数据库已到期。升级到付费规格即可恢复。",
    description:
      "Why a suspended database is suspended: its free plan expired (bex-api statusReasonCode POSTGRES_FREE_EXPIRED, w8/m126)",
  },
  "databases.statusReasonStorageFull": {
    message:
      "该数据库超出了存储上限，为防止数据丢失已被暂停。请恢复它，然后在 30 分钟内增加它的存储，否则它会再次被暂停。",
    description:
      "Why a suspended database is suspended: its storage was full (bex-api statusReasonCode POSTGRES_STORAGE_FULL, w6/m730). The window is the operator's 30-minute grace after a resume",
  },
  "databases.statusReasonStorageFullUnavailable": {
    message:
      "该数据库的存储已用尽，无法启动。请增加它的存储，否则为防止数据丢失它会被暂停。",
    description:
      "Why a database is unavailable: the operator found its storage full and it is down, typically after Resume Database while CloudNativePG cannot start PostgreSQL without a free WAL segment (bex-api statusReasonCode POSTGRES_STORAGE_FULL_UNAVAILABLE, w6/m730 t005)",
  },
  "databases.yes": {
    message: "是",
    description: "Metadata value for a true boolean field",
  },
  "databases.no": {
    message: "否",
    description: "Metadata value for a false boolean field",
  },
  // --- Connection info panel ---
  "databases.connTitle": {
    message: "连接",
    description: "Connection-info panel card title",
  },
  "databases.connDescription": {
    message: "连接字符串与数据库密码。仅在你请求时才会显示——绝不会自动展示。",
    description: "Connection-info panel card description",
  },
  "databases.connReveal": {
    message: "显示连接信息",
    description: "Button that fetches the connection info on demand",
  },
  "databases.connHide": {
    message: "隐藏连接信息",
    description: "Button that clears the revealed connection info",
  },
  "databases.connLogicalReplicationTitle": {
    message: "逻辑复制",
    description:
      "Heading of the logical-replication note on the Connections card",
  },
  "databases.connLogicalReplicationBody": {
    message:
      "默认关闭。在 Pro 及以上的工作区中，存储至少 10 GB 的数据库可以向 bex 内外的订阅端发布变更。如需开启，请{support}，并提供此数据库的 ID、订阅端连接所用的凭据、订阅端读取的 schema，以及是否发布所有表。之后以此数据库的用户身份用 CREATE PUBLICATION … FOR TABLE 创建发布，并让订阅端连接外部 URL，而不是连接池 URL。它也可以订阅 bex 内外的另一个数据库：以同样方式申请，并提供创建订阅所用的凭据，在表建好之后运行 CREATE SUBSCRIPTION（订阅端需要 PostgreSQL 16 或更高版本，较旧的数据库请先升级）。",
    description:
      "Logical-replication note on the Connections card: off by default, enabled on request (Render's rules)",
  },
  "databases.logicalReplicationRequestSubject": {
    message: "为 {id} 启用逻辑复制",
    description:
      "Subject of the mail to bex's support that the logical-replication note's link opens; {id} is the database's dpg- id (w2/m1124)",
  },
  "databases.logicalReplicationRequestBody": {
    message:
      "请为此数据库启用逻辑复制。\n\n数据库 ID：{id}\n发布端、订阅端，或两者：\n订阅端连接所用的角色（或创建订阅的角色）：\n订阅端读取的 schema：\n是否发布所有表？（是或否；如果否，请列出哪些表）：\n",
    description:
      "Body of that mail: the four inputs Render's support asks for when a logical-replication request is made, as blanks to fill; {id} is the database's dpg- id (w2/m1124)",
  },
  "databases.connPassword": {
    message: "密码",
    description: "Connection-info field label (database password)",
  },
  "databases.connShowPassword": {
    message: "显示密码",
    description: "Accessible label to unmask the password",
  },
  "databases.connHidePassword": {
    message: "隐藏密码",
    description: "Accessible label to re-mask the password",
  },
  "databases.connInternal": {
    message: "内部连接字符串",
    description: "Connection-info field label (in-cluster URL)",
  },
  "databases.connExternal": {
    message: "外部连接字符串",
    description: "Connection-info field label (public URL, TLS)",
  },
  "databases.connReplicaInternal": {
    message: "内部连接字符串(只读副本 {name})",
    description:
      "Connection-info field label for a read replica's in-cluster URL (w5/m1055)",
  },
  "databases.connReplicaExternal": {
    message: "外部连接字符串(只读副本 {name})",
    description:
      "Connection-info field label for a read replica's public URL (w5/m1055)",
  },
  "databases.connPsql": {
    message: "psql 命令",
    description: "Connection-info field label (ready-to-run psql command)",
  },
  "databases.connCaLabel": {
    message: "服务器 CA 证书",
    description: "Connection-info field label (private server CA bundle)",
  },
  "databases.connCaDownload": {
    message: "下载 CA 证书",
    description: "Button downloading the server CA PEM file",
  },
  "databases.connCaHelp": {
    message:
      "外部连接会使用此数据库的私有服务器 CA 验证证书（仍需保持 sslmode=verify-full）。下载 {file} 后，将客户端指向保存的文件——对 psql 命令或外部连接字符串，加上以下前缀：",
    description:
      "Explanation above the PGSSLROOTCERT example; {file} is the downloaded CA filename",
  },
  "databases.connCaSnippet": {
    message: "指向已下载 CA 的环境变量前缀示例",
    description:
      "Accessible label for the copyable PGSSLROOTCERT example snippet",
  },
  "databases.connCertPendingTitle": {
    message: "正在签发公共受信任证书",
    description:
      "Connections card note title while a public database's Let's Encrypt certificate is still pending (w4/m357)",
  },
  "databases.connCertPendingBody": {
    message:
      "正在签发公共受信任证书（通常需要几分钟）。在此之前，请使用下方的 CA 或 sslmode=require 连接。签发完成后，外部 URL 无需 CA，与 Render 一致；可隐藏后重新显示以刷新。",
    description:
      "Connections card note body while the public database certificate is pending",
  },
  "databases.connCertFailedTitle": {
    message: "公共受信任证书尚未签发",
    description:
      "Connections card note title when issuing a public database's certificate failed (w4/m357)",
  },
  "databases.connCertFailedBody": {
    message:
      "此数据库的公共受信任证书签发失败，bex 会自动重试。在此期间 CA 方式仍可使用：请使用下方的 CA 或 sslmode=require 连接。",
    description:
      "Connections card note body when the public database certificate failed to issue",
  },
  "databases.connErrorTitle": {
    message: "无法加载连接信息",
    description: "Connection-info panel error title",
  },
  "databases.connErrorBody": {
    message: "数据库可能仍在创建中，或者你没有查看其凭据的权限。",
    description: "Connection-info panel error body",
  },
  "databases.copied": {
    message: "已复制到剪贴板",
    description: "Toast after copying a connection field",
  },
  "databases.copyError": {
    message: "无法复制到剪贴板",
    description: "Toast when clipboard copy fails",
  },
  "databases.loading": {
    message: "加载中…",
    description: "Generic loading placeholder in a detail panel",
  },
  // --- Bottom action row (Render parity: Info page footer buttons) ---
  "databases.dangerDelete": {
    message: "删除数据库",
    description: "Detail-page bottom action: permanently delete the database",
  },
  "databases.dangerRestart": {
    message: "重启数据库",
    description: "Detail-page bottom action: rolling restart of the primary",
  },
  "databases.dangerSuspend": {
    message: "暂停数据库",
    description:
      "Detail-page bottom action: hibernate the database (stop compute, keep data)",
  },
  "databases.dangerResume": {
    message: "恢复数据库",
    description: "Detail-page bottom action: wake a suspended database",
  },
  // --- Lifecycle actions (suspend / resume / restart) ---
  "databases.actionSuspend": {
    message: "暂停",
    description: "Row action: hibernate the database (stop compute, keep data)",
  },
  "databases.actionResume": {
    message: "恢复",
    description: "Row action: wake a suspended database",
  },
  "databases.actionRestart": {
    message: "重启",
    description: "Row action: rolling restart of the primary",
  },
  "databases.suspendConfirmTitle": {
    message: "暂停 {name}？",
    description: "Suspend-confirmation dialog title",
  },
  "databases.suspendConfirmBody": {
    message: "计算将停止、数据库将不可访问，但数据会保留。可随时恢复。",
    description: "Suspend-confirmation dialog body",
  },
  "databases.restartConfirmTitle": {
    message: "重启 {name}？",
    description: "Restart-confirmation dialog title",
  },
  "databases.restartConfirmBody": {
    message: "主实例将重启，恢复期间连接会短暂中断。",
    description: "Restart-confirmation dialog body",
  },
  "databases.toastSuspendSuccess": {
    message: "正在暂停 {name}…",
    description: "Toast after a suspend request is accepted",
  },
  "databases.toastResumeSuccess": {
    message: "正在恢复 {name}…",
    description: "Toast after a resume request is accepted",
  },
  "databases.toastRestartSuccess": {
    message: "正在重启 {name}…",
    description: "Toast after a restart request is accepted",
  },
  "databases.toastLifecycleError": {
    message: "无法对 {name} 执行该操作，请重试。",
    description: "Toast when a lifecycle verb fails",
  },
  // --- Recovery panel ---
  "databases.recoveryTitle": {
    message: "恢复",
    description: "Recovery panel card title",
  },
  "databases.recoveryDescription": {
    message: "时间点恢复与备份。恢复始终创建新数据库，本数据库不会被修改。",
    description: "Recovery panel card description",
  },
  "databases.recoveryDisabled": {
    message:
      "当前套餐未启用备份，无法恢复。升级到含备份的套餐以启用时间点恢复。",
    description: "Recovery panel state when the plan has no backups",
  },
  "databases.recoveryStoreUnavailable": {
    message: "无法设置此数据库的备份存储，因此备份不可用，目前无法恢复。",
    description:
      "Recovery panel state when the plan includes backups but the database's backup storage could not be set up (statusReasonCode BackupStoreUnavailable, w6/305)",
  },
  "databases.recoveryUnavailable": {
    message: "无法读取恢复信息，请重试。",
    description: "Recovery panel state when backup metadata could not be read",
  },
  "databases.recoveryEarliest": {
    message: "最早恢复点",
    description: "Recovery panel field (earliest recoverable time)",
  },
  "databases.recoveryWindowRange": {
    message: "可恢复到从该时间点到十分钟前之间的任意时间。",
    description:
      "Recovery panel text under the earliest restore point: how late a restore can go (ten minutes before now, w7/m453)",
  },
  "databases.recoveryWindowNotEstablished": {
    message: "尚未建立",
    description: "Recovery panel value before the PITR window is established",
  },
  "databases.recoveryRestore": {
    message: "恢复到新实例",
    description: "Recovery panel button that opens the restore dialog",
  },
  "databases.recoveryRestoreUnavailable": {
    message: "建立首个可恢复时间点后即可进行恢复。",
    description: "Reason restore is disabled before the PITR window opens",
  },
  "databases.recoveryCreateExport": {
    message: "创建导出",
    description: "Recovery panel button that triggers an on-demand export",
  },
  "databases.recoveryBackups": {
    message: "备份",
    description: "Recovery panel backup-list heading",
  },
  "databases.recoveryNoBackups": {
    message: "尚无备份。",
    description: "Recovery panel empty backup list",
  },
  "databases.recoveryExportScope": {
    message:
      "导出只包含数据库 {database}。在此实例中创建的其他数据库不包含在内。",
    description:
      "Recovery panel note naming the one database a logical export contains (w8/258)",
  },
  "databases.recoveryExports": {
    message: "导出",
    description: "Recovery panel export-list heading",
  },
  "databases.recoveryNoExports": {
    message: "尚无导出。",
    description: "Recovery panel empty export list",
  },
  "databases.recoveryDownloadExport": {
    message: "下载",
    description: "Download an available logical database export",
  },
  "databases.recoveryDownloadUnavailable": {
    message: "此导出已无法下载。",
    description: "Toast when Download finds the export is no longer available",
  },
  "databases.recoveryDownloadError": {
    message: "无法获取下载链接，请重试。",
    description: "Toast when the download link of an export cannot be fetched",
  },
  "databases.recoveryExportInProgress": {
    message: "已有导出正在进行。",
    description: "Reason the create-export button is disabled",
  },
  "databases.recoveryExportTooLarge": {
    message: "已使用磁盘空间超过 1TB 的数据库已禁用导出。",
    description:
      "Render's tooltip when Create export is disabled because the database uses more than 1 TiB of disk (w3/130)",
  },
  "databases.recoveryExportPreparing": {
    message: "导出仍在准备中。",
    description: "Reason an in-progress export cannot be downloaded",
  },
  "databases.recoveryExportExpired": {
    message: "此导出已过期，文件已删除。",
    description: "Reason an expired export cannot be downloaded",
  },
  "databases.recoveryExportUnavailable": {
    message: "此导出暂不可下载。",
    description: "Fallback reason an export cannot be downloaded",
  },
  "databases.recoveryExportFailure": {
    message: "导出失败：{reason}",
    description: "Logical export failure reason",
  },
  "databases.recoveryExportStatusCreated": {
    message: "已创建",
    description: "Logical export status",
  },
  "databases.recoveryExportStatusRunning": {
    message: "进行中",
    description: "Logical export status",
  },
  "databases.recoveryExportStatusAvailable": {
    message: "可用",
    description: "Logical export status",
  },
  "databases.recoveryExportStatusFailed": {
    message: "失败",
    description: "Logical export status",
  },
  "databases.recoveryExportStatusExpiring": {
    message: "正在过期",
    description: "Logical export status",
  },
  "databases.recoveryExportStatusExpired": {
    message: "已过期",
    description: "Logical export status",
  },
  "databases.recoveryRestoreTitle": {
    message: "恢复到新数据库",
    description: "Restore dialog title",
  },
  "databases.recoveryRestoreBody": {
    message: "从本数据库的备份创建一个新数据库进行恢复，源数据库保持不变。",
    description: "Restore dialog body",
  },
  "databases.recoveryRestoreName": {
    message: "新数据库名称",
    description: "Restore dialog field label",
  },
  "databases.recoveryRestoreTime": {
    message: "时间点（可选）",
    description: "Restore dialog target-time field label",
  },
  "databases.recoveryRestoreTimeHint": {
    message: "留空则恢复到最新可用时间点。",
    description: "Restore dialog target-time helper text",
  },
  "databases.recoveryRestoreTimeZone": {
    message: "时间按你的本地时区（{zone}）计算。",
    description: "Restore dialog target-time zone note",
  },
  "databases.recoveryRestoreTimeOutOfWindow": {
    message: "请选择最早恢复点与十分钟前之间的时间。",
    description:
      "Restore dialog target-time out-of-window error (the window ends ten minutes before now, w7/m453)",
  },
  "databases.recoveryRetentionWindow_other": {
    message: "{plan} 套餐可恢复到过去 {count} 天内的任意时间点。",
    description:
      "Recovery panel hint: how far back the workspace plan may restore a Postgres (w7/m453, from bex-api databaseRecoveryInfo.retention)",
  },
  "databases.recoveryRetentionUpgrade_other": {
    message: "{plan} 套餐可恢复 {count} 天。",
    description:
      "Recovery panel hint: the cheapest plan that restores further back, and its days (w7/m453)",
  },
  "databases.recoveryRestoreConfirm": {
    message: "开始恢复",
    description:
      "Restore dialog confirm button (Render's Start Recovery, w6/m732)",
  },
  "databases.recoveryCopySettings": {
    message: "复制现有设置？",
    description:
      "Restore dialog question (Render's Copy Existing Settings, w6/m732)",
  },
  "databases.recoveryCopySettingsYes": {
    message: "是",
    description: "Restore dialog Copy Existing Settings answer",
  },
  "databases.recoveryCopySettingsYesHint": {
    message: "新数据库使用此数据库的套餐和环境。",
    description:
      "Restore dialog: what Yes to Copy Existing Settings does (w6/m732)",
  },
  "databases.recoveryCopySettingsNo": {
    message: "否",
    description: "Restore dialog Copy Existing Settings answer",
  },
  "databases.recoveryCopySettingsNoHint": {
    message: "为新数据库选择套餐和环境。",
    description:
      "Restore dialog: what No to Copy Existing Settings does (w6/m732)",
  },
  "databases.recoveryAllowListCopied": {
    message: "IP 允许列表始终从此数据库复制。",
    description:
      "Restore dialog note: Render always copies the source's IP allow list to a recovery (w6/m732)",
  },
  "databases.recoveryCustomize": {
    message: "自定义恢复",
    description:
      "Restore dialog button after No, and the title of the step it opens (Render's Customize Recovery, w6/m732)",
  },
  "databases.recoveryCustomizeBody": {
    message: "选择新数据库的套餐和环境。不提供低于此数据库套餐的选项。",
    description:
      "Customize Recovery description: plan and environment, never a plan below the source's (w6/m732)",
  },
  "databases.recoveryCustomizePlan": {
    message: "套餐",
    description: "Customize Recovery plan list label",
  },
  "databases.recoveryCustomizeEnvironmentPick": {
    message: "选择环境",
    description: "Customize Recovery environment select placeholder",
  },
  "databases.recoveryCustomizeProjectPick": {
    message: "选择项目",
    description: "Customize Recovery project select placeholder",
  },
  "databases.recoveryCustomizeBack": {
    message: "返回",
    description:
      "Customize Recovery button back to the restore dialog's first step",
  },
  "databases.recoveryCustomizeSourceUnavailable": {
    message: "无法读取此数据库的设置。",
    description:
      "Customize Recovery error when the source database's plan and placement cannot be read",
  },
  "databases.recoveryExportStarted": {
    message: "导出已开始。",
    description: "Toast after an export is triggered",
  },
  "databases.recoveryExportError": {
    message: "无法开始导出，请重试。",
    description: "Toast when an export request fails",
  },
  "databases.recoveryRestoreStarted": {
    message: "正在恢复到 {name}…",
    description: "Toast after a restore request is accepted",
  },
  "databases.recoveryRestoreError": {
    message: "无法恢复，请重试。",
    description: "Toast when a restore request fails",
  },
  // --- Access control panel ---
  "databases.accessTitle": {
    message: "访问控制",
    description: "Access-control panel card title",
  },
  "databases.accessDescription": {
    message: "限制外部访问，以及管理数据库用户。",
    description: "Access-control panel card description",
  },
  "databases.accessAllowList": {
    message: "IP 允许列表",
    description:
      "Access panel section heading (external-endpoint CIDR allowlist)",
  },
  "databases.accessAllowListHint": {
    message:
      "保存 CIDR 规则后，匹配的来源 IP 可从外部连接。保存空列表将禁止外部连接。内部访问不受影响。",
    description: "Access panel IP allowlist helper text",
  },
  "databases.accessAllowListInternalOnly": {
    message: "外部连接已禁用。保存一条或多条 IP 规则可启用外部访问。",
    description: "External access is disabled; saving rules enables it",
  },
  "databases.accessAllowListEmpty": {
    message: "暂无 IP 规则。保存空列表将禁止外部连接。",
    description: "Empty datastore allowlist draft and the effect of saving it",
  },
  "databases.accessAllowListAdd": {
    message: "添加",
    description: "Access panel button to add a CIDR to the draft allowlist",
  },
  "databases.accessAllowListDescription": {
    message: "描述（可选）",
    description:
      "Placeholder for the optional per-entry allowlist description input",
  },
  "databases.accessAllowListCIDR": {
    message: "新 CIDR 网段",
    description: "Accessible label for the add-row CIDR input",
  },
  "databases.accessAllowListCIDRRule": {
    message: "规则 {number} 的 CIDR 网段",
    description: "Accessible label for an existing allowlist CIDR row",
  },
  "databases.accessAllowListDescriptionLabel": {
    message: "新规则描述",
    description: "Accessible label for the add-row description input",
  },
  "databases.accessAllowListDescriptionRule": {
    message: "规则 {number} 的描述",
    description: "Accessible label for an existing allowlist description row",
  },
  "databases.accessAllowListRemove": {
    message: "移除 {cidr}",
    description: "Accessible label to remove a CIDR chip",
  },
  "databases.accessAllowListMoveUp": {
    message: "上移 {cidr}",
    description: "Accessible label to move an allowlist entry earlier",
  },
  "databases.accessAllowListMoveDown": {
    message: "下移 {cidr}",
    description: "Accessible label to move an allowlist entry later",
  },
  "databases.accessAllowListInvalid": {
    message: "请输入唯一且有效的 IPv4 或 IPv6 CIDR。",
    description: "Validation error for database allowlist entries",
  },
  "databases.accessAllowListSave": {
    message: "保存允许列表",
    description: "Access panel button to persist the allowlist",
  },
  "databases.accessAllowListSaved": {
    message: "允许列表已更新。",
    description: "Toast after saving the IP allowlist",
  },
  "databases.accessAllowListError": {
    message: "无法保存允许列表，请重试。",
    description: "Toast when saving the allowlist fails",
  },
  "databases.accessCredentials": {
    message: "凭据",
    description:
      "Access panel section heading (Postgres credentials, Render's Credentials section)",
  },
  "databases.accessCredentialsHint": {
    message:
      "新建默认凭据即可轮换数据库密码。连接信息会立即改用新凭据，关联的服务在下次 Blueprint 同步时改用它。旧凭据在删除前仍可使用。用户名可以留空，系统会为你生成一个。",
    description: "Access panel credentials helper text",
  },
  "databases.accessCredentialDefault": {
    message: "默认",
    description: "Badge on the database's default credential",
  },
  "databases.accessCredentialAdd": {
    message: "新建默认凭据",
    description:
      "Access panel button to create a credential that becomes the default",
  },
  "databases.accessCredentialName": {
    message: "新凭据用户名",
    description: "Accessible label for the new-credential username input",
  },
  "databases.accessCredentialNamePlaceholder": {
    message: "用户名（可选）",
    description:
      "Placeholder of the new-credential username input: it may stay blank, and a username is generated (Render, w6/197)",
  },
  "databases.accessCredentialNameTooLong": {
    message: "用户名不能超过 {max} 个字符。",
    description:
      "Add-user validation: Render's add-user form takes a username of at most {max} (50) characters (w6/290)",
  },
  "databases.accessCredentialDelete": {
    message: "删除 {name}",
    description: "Accessible label to delete a database credential",
  },
  "databases.accessCredentialDeleteTitle": {
    message: "删除凭据 {name}？",
    description:
      "Title of the confirmation before deleting a database credential (w4/551)",
  },
  "databases.accessCredentialDeleteBody": {
    message:
      "所有使用 {name} 的连接都会立即失败，包括环境变量中保存其连接字符串的服务。此操作无法撤销。",
    description:
      "Body of the credential delete confirmation: retiring the login breaks its clients at once (w4/551)",
  },
  "databases.accessCredentialDeleteConfirm": {
    message: "删除凭据",
    description:
      "Confirm button of the credential delete confirmation (w4/551)",
  },
  "databases.accessCredentialDefaultLocked": {
    message: "默认凭据不能删除，请先新建一个默认凭据。",
    description: "Why the delete button is disabled on the default credential",
  },
  "databases.accessCredentialCreated": {
    message: "{name} 已成为默认凭据，其密码可在连接信息中查看。",
    description: "Toast after creating a credential",
  },
  "databases.accessCredentialCreatedSuspended": {
    message: "{name} 已成为默认凭据。恢复数据库后，连接信息会切换到该凭据。",
    description:
      "Toast after creating a credential on a suspended database: connection info keeps the previous default until a resume applies the new one",
  },
  "databases.accessCredentialError": {
    message: "无法创建凭据，请重试。",
    description: "Toast when creating a credential fails",
  },
  "databases.accessCredentialDeleted": {
    message: "已请求撤销 {name} 的访问权限。",
    description:
      "Toast after deleting a credential: the login is retired asynchronously on the next reconcile, so this confirms accepted intent, not a completed revocation",
  },
  "databases.accessCredentialDeleteError": {
    message: "无法删除 {name}，请重试。",
    description: "Toast when deleting a credential fails",
  },
  "databases.connPooledInternal": {
    message: "内部连接池连接",
    description:
      "Connections card: the pooled-string label (in-cluster, w6/m1096)",
  },
  "databases.poolerPlanUnsupported": {
    message: "当前规格不支持连接池。请先选择支持连接池的规格，再启用连接池。",
    description:
      "General card: under the Connection Pool switch on a plan that cannot pool (w6/m1096)",
  },
  "databases.connPooledExternal": {
    message: "外部连接池连接",
    description: "Connections card: the pooled-string label (public, w6/m1096)",
  },
  "databases.connPooledReplicaInternal": {
    message: "内部连接池连接(只读副本 {name})",
    description:
      "Connections card: a read replica's in-cluster pooled-string label (w6/m458, w6/m1096)",
  },
  "databases.connPooledReplicaExternal": {
    message: "外部连接池连接(只读副本 {name})",
    description:
      "Connections card: a read replica's public pooled-string label (w6/m458, w6/m1096)",
  },
  "databases.connPoolerStarting": {
    message:
      "连接池正在启动。PgBouncer 就绪后，请再次显示连接信息以获取连接池连接字符串。",
    description:
      "Connections card, after a reveal, when pooling is on but the operator has not published the pooler hosts yet (w2/m307, w6/m1096)",
  },
  "databases.poolerToggleLabel": {
    message: "连接池",
    description:
      "General card: the Connection Pool switch's label (Render's Info > General > Connection Pool, w2/m307, w6/m1096)",
  },
  "databases.poolerHint": {
    message:
      "在实例旁运行连接池（PgBouncer）。其连接池连接字符串位于“连接”中。",
    description:
      "General card: help under the Connection Pool switch's label, Render's 'Run a connection pool alongside your instance.' (w6/m1096)",
  },
  "databases.poolerEnableTitle": {
    message: "为 {name} 启用连接池？",
    description:
      "Connection-pool enable confirmation title; {name} is the database",
  },
  "databases.poolerDisableTitle": {
    message: "为 {name} 关闭连接池？",
    description:
      "Connection-pool disable confirmation title; {name} is the database",
  },
  "databases.poolerEnableBody": {
    message:
      "直接连接不受影响，现有客户端会继续使用直接连接，直到你将其切换到连接池连接字符串。PgBouncer 就绪后，连接池连接字符串会显示在“连接”中。",
    description:
      "Connection-pool enable confirmation body. bex creates PgBouncer and restarts nothing, where Render restarts or fails over (docs/ADR018/bex-ahead-of-render.md, w6/m1093); the pooled strings are on the Connections card (w6/m1096)",
  },
  "databases.poolerDisableBody": {
    message:
      "直接连接不受影响。连接池连接字符串将失效，请先将使用它们的客户端切换到直接连接字符串。",
    description:
      "Connection-pool disable confirmation body. bex deletes PgBouncer and restarts nothing (w6/m1093)",
  },
  "databases.poolerEnableConfirm": {
    message: "启用连接池",
    description: "Connection-pool enable confirmation button (Render's label)",
  },
  "databases.poolerDisableConfirm": {
    message: "关闭连接池",
    description: "Connection-pool disable confirmation button",
  },
  "databases.poolerEnableSuccess": {
    message: "正在为 {name} 启用连接池。",
    description: "Toast after the connection-pool enable was accepted",
  },
  "databases.poolerDisableSuccess": {
    message: "正在为 {name} 关闭连接池。",
    description: "Toast after the connection-pool disable was accepted",
  },
  "databases.poolerEnableError": {
    message: "无法为 {name} 启用连接池。",
    description: "Fallback toast when enabling the connection pool fails",
  },
  "databases.poolerDisableError": {
    message: "无法为 {name} 关闭连接池。",
    description: "Fallback toast when disabling the connection pool fails",
  },
  // --- HA panel (w1/m22) ---
  "databases.haTitle": {
    message: "高可用",
    description: "HA panel card title",
  },
  "databases.haDescription": {
    message: "具备自动故障切换的复制集群。启用后，备节点随时准备接管主节点。",
    description: "HA panel card description",
  },
  "databases.haStatus": {
    message: "状态",
    description: "HA panel status row label",
  },
  "databases.haEnabled": {
    message: "已启用",
    description: "HA panel status value when HA is active",
  },
  "databases.haDisabled": {
    message: "未启用",
    description: "HA panel status value when HA is off",
  },
  "databases.haFailover": {
    message: "触发故障切换",
    description: "HA panel button to initiate a planned switchover",
  },
  "databases.haFailoverConfirmTitle": {
    message: "触发 {name} 的故障切换？",
    description: "Failover-confirmation dialog title",
  },
  "databases.haFailoverConfirmBody": {
    message:
      "这将把备节点提升为主节点。切换期间连接会短暂中断。在主节点正常时执行故障转移几乎不会丢失数据，但故障转移前最后几秒内对主节点的更改可能会丢失。",
    description:
      "Failover-confirmation dialog body; Render's caveat that a failover almost never loses data (w6/m1093)",
  },
  "databases.haFailoverCancel": {
    message: "取消",
    description: "Failover-confirmation dialog cancel button",
  },
  "databases.haFailoverConfirm": {
    message: "触发故障切换",
    description: "Failover-confirmation dialog confirm button",
  },
  "databases.haFailoverSuccess": {
    message: "已触发 {name} 的故障切换。",
    description: "Toast after a failover request is accepted",
  },
  "databases.haFailoverError": {
    message: "无法触发 {name} 的故障切换，请重试。",
    description: "Toast when a failover request fails",
  },
  "databases.haReadReplicas": {
    message: "只读副本",
    description: "HA panel section heading for named read replicas",
  },
  "databases.haReadReplicasEmpty": {
    message: "暂无命名只读副本。",
    description: "HA panel empty state for read replicas",
  },
  "databases.haReplicaInternal": {
    message: "内部",
    description: "HA panel replica connection label (in-cluster host)",
  },
  "databases.haReplicaExternal": {
    message: "外部",
    description: "HA panel replica connection label (public SNI host)",
  },
  "databases.haAddReplica": {
    message: "添加只读副本",
    description:
      "HA panel button that opens the add-read-replica dialog (w5/m138)",
  },
  "databases.haAddReplicaTitle": {
    message: "添加只读副本",
    description: "Add-read-replica dialog title",
  },
  "databases.haAddReplicaBody": {
    message:
      "只读副本是一个单独计费的实例，从主库同步数据，并在自己的地址上提供只读查询。",
    description: "Add-read-replica dialog description",
  },
  "databases.haReplicaNameLabel": {
    message: "名称",
    description: "Add-read-replica dialog name field label",
  },
  "databases.haReplicaNameHint": {
    message:
      "小写字母、数字和连字符，最多 {max} 个字符。名称会成为副本主机名的一部分。",
    description: "Add-read-replica name hint; max is the API's length limit",
  },
  "databases.haReplicaNameInvalid": {
    message:
      "请使用 1–{max} 个小写字母、数字或连字符，并以字母或数字开头和结尾。",
    description:
      "Add-read-replica name error; mirrors the API's POSTGRES_READ_REPLICA_NAME_INVALID",
  },
  "databases.haReplicaNameDuplicate": {
    message: "此数据库已有名为 {name} 的只读副本。",
    description: "Add-read-replica name error for a name already in use",
  },
  "databases.haAddReplicaSubmit": {
    message: "添加副本",
    description: "Add-read-replica dialog submit button",
  },
  "databases.haAddReplicaSuccess": {
    message: "正在创建只读副本 {name}。",
    description: "Toast after a read replica is added",
  },
  "databases.haAddReplicaError": {
    message: "无法添加只读副本 {name}。",
    description: "Toast when adding a read replica fails",
  },
  "databases.haRemoveReplica": {
    message: "移除",
    description: "HA panel per-replica remove button",
  },
  "databases.haRemoveReplicaTitle": {
    message: "移除只读副本 {name}？",
    description: "Remove-read-replica confirmation title",
  },
  "databases.haRemoveReplicaBody": {
    message: "该副本的实例将被删除，其连接字符串将失效。主库不受影响。",
    description: "Remove-read-replica confirmation body",
  },
  "databases.haRemoveReplicaConfirm": {
    message: "移除副本",
    description: "Remove-read-replica confirm button",
  },
  "databases.haRemoveReplicaSuccess": {
    message: "正在移除只读副本 {name}。",
    description: "Toast after a read replica is removed",
  },
  "databases.haRemoveReplicaError": {
    message: "无法移除只读副本 {name}。",
    description: "Toast when removing a read replica fails",
  },
  "databases.haReplicaPlanUnsupported": {
    message: "此数据库的套餐不支持只读副本。",
    description: "Why Add read replica is disabled: the plan allows none",
  },
  "databases.haReplicaLimitReached": {
    message: "此数据库已达到 {max} 个只读副本的上限。",
    description:
      "Why Add read replica is disabled: the plan's replica limit is reached",
  },
  "databases.haReplicaStorageTooSmall": {
    message: "只读副本至少需要 {min} GB 存储；此数据库为 {current} GB。",
    description:
      "Why Add read replica is disabled: storage is below the replica minimum",
  },
  "databases.haNotEnabled": {
    message: "该数据库未启用高可用。",
    description: "HA panel line when HA is off on a plan that offers it",
  },
  "databases.haPlanUnsupported": {
    message: "高可用需要至少 1 个 CPU 的规格，当前规格不支持。",
    description:
      "HA panel state when HA is off and the current plan is below 1 CPU (w8/m43, Render's rule)",
  },
  "databases.haToggleLabel": {
    message: "高可用",
    description: "Accessible name of the HA panel's on/off switch (w2/m171)",
  },
  "databases.haStarting": {
    message: "备用实例正在另一节点上启动，就绪后即可进行故障切换。",
    description:
      "HA panel line while HA is on but the standby is not ready yet",
  },
  "databases.haStopping": {
    message: "正在关闭高可用，备用实例将被移除。",
    description: "HA panel line while HA is off but the standby still runs",
  },
  "databases.haEnableTitle": {
    message: "为 {name} 启用高可用？",
    description: "HA enable confirmation title",
  },
  "databases.haEnableBody": {
    message:
      "启用 HA 需要重启数据库。数据库将暂时不可用（通常不超过五分钟）。之后，备用实例将在另一节点上运行，计算套餐和存储与主实例相同，主实例故障时自动接管，并按主实例同等价格计费。",
    description:
      "HA enable confirmation body: Render's restart warning, then the standby's plan and storage (w6/m1093)",
  },
  "databases.haEnablePrice": {
    message: "备用实例费用为 {price}。",
    description:
      "HA enable confirmation price note; {price} is a formatted monthly price: the standby's plan plus its own storage, as the plan review prices it (w6/m1093)",
  },
  "databases.haEnableConfirm": {
    message: "启用 HA",
    description: "HA enable confirmation button (Render's label)",
  },
  "databases.haDisableTitle": {
    message: "为 {name} 关闭高可用？",
    description: "HA disable confirmation title",
  },
  "databases.haDisableBody": {
    message: "备用实例将被移除。主实例故障时，数据库将不可用，直到其恢复。",
    description: "HA disable confirmation body",
  },
  "databases.haDisableConfirm": {
    message: "关闭高可用",
    description: "HA disable confirmation button",
  },
  "databases.haEnableSuccess": {
    message: "正在为 {name} 启用高可用。",
    description: "Toast after HA was enabled",
  },
  "databases.haDisableSuccess": {
    message: "正在为 {name} 关闭高可用。",
    description: "Toast after HA was disabled",
  },
  "databases.haEnableError": {
    message: "无法为 {name} 启用高可用。",
    description: "Fallback toast when enabling HA fails",
  },
  "databases.haDisableError": {
    message: "无法为 {name} 关闭高可用。",
    description: "Fallback toast when disabling HA fails",
  },
  "databases.planPickerHAUnsupported": {
    message: "{name} 不支持高可用（需要至少 1 个 CPU）。请先关闭高可用。",
    description:
      "Plan picker refusal when an HA database selects a plan below 1 CPU; mirrors the API message (w8/m43)",
  },
  "databases.planPickerStorageUnsupported": {
    message:
      "{name} 最多支持 {max} GB 存储。该数据库已有 {current} GB，且无法缩容。请选择存储容量足够的规格。",
    description: "Plan change blocked by the database's existing storage",
  },
  "databases.planPickerReplicasUnsupported": {
    message: "{name} 的只读副本上限为 {max}，该数据库当前有 {current} 个。",
    description: "Plan change blocked by the database's read replicas",
  },
  "databases.planPickerAutoscalingUnsupported": {
    message: "{name} 不支持磁盘自动扩容。请先关闭磁盘自动扩容。",
    description: "Plan change blocked while disk autoscaling is enabled",
  },
  "databases.planPickerPoolerUnsupported": {
    message: "{name} 不支持连接池。请先关闭连接池。",
    description: "Plan change blocked while a connection pooler is enabled",
  },
  // --- Plan section (m16) ---
  "databases.planTitle": {
    message: "计算套餐",
    description: "Database detail plan-picker card title",
  },
  "databases.planDescription": {
    message:
      "更改计算套餐。没有备用实例的数据库会重启以应用更改，期间约一到两分钟不可用。数据会保留。",
    description: "Database detail plan-picker card description",
  },
  "databases.planPickerSave": {
    message: "保存",
    description: "Database plan-picker save button",
  },
  "databases.planPickerCancel": {
    message: "取消",
    description: "Database plan-picker cancel / reset button",
  },
  "databases.reviewComputeLead": {
    message: "检查你选择的计算和存储。",
    description:
      "Postgres plan review: the lead of a compute plan change's review (Render's copy)",
  },
  "databases.reviewStorageLead": {
    message: "检查你选择的存储。",
    description:
      "Postgres plan review: the lead of a storage change's review (Render's copy)",
  },
  "databases.reviewEditHighAvailability": {
    message: "编辑高可用",
    description:
      "Postgres plan review: accessible name of the High availability line's Edit button, which goes to the High Availability section",
  },
  "databases.reviewReplicaCount_other": {
    message: "{count} 个副本",
    description:
      "Postgres plan review: the Read replicas line's figure, the database's replica count",
  },
  "databases.reviewStorageInstances_other": {
    message: "{size} GB（{count} 个实例）",
    description:
      'Postgres plan review: the Storage line\'s figure when the size is billed on several instances (primary, HA standby, read replicas); Render writes "GB (x3 instances)"',
  },
  "databases.reviewUnavailableSeconds": {
    message: "更新期间，你的数据库将有几秒钟不可用。",
    description:
      "Postgres plan review warning: a database with high availability fails over to its standby, so the outage is seconds (Render's copy)",
  },
  "databases.reviewUnavailableMinutes": {
    message: "更新期间，你的数据库将有几分钟不可用。",
    description:
      "Postgres plan review warning: a database without high availability restarts its only instance, so the outage is minutes (Render's copy)",
  },
  "databases.reviewUnavailableReplicasSeconds": {
    message: "更新期间，你的数据库及其副本将有几秒钟不可用。",
    description:
      "Postgres plan review warning: as reviewUnavailableSeconds, for a database with read replicas, which restart too (Render's copy)",
  },
  "databases.reviewUnavailableReplicasMinutes": {
    message: "更新期间，你的数据库及其副本将有几分钟不可用。",
    description:
      "Postgres plan review warning: as reviewUnavailableMinutes, for a database with read replicas, which restart too (Render's copy)",
  },
  "databases.reviewUpdateCompute": {
    message: "更新计算",
    description:
      "Postgres plan review: the button that applies a compute plan change (Render's copy)",
  },
  "databases.reviewUpdateStorage": {
    message: "更新存储",
    description:
      "Postgres plan review: the button that applies a storage change (Render's copy)",
  },
  "databases.planPickerSuccess": {
    message: "正在更新规格至 {name}……",
    description: "Toast after a plan update is accepted",
  },
  "databases.planPickerError": {
    message: "无法更新规格，请重试。",
    description: "Toast when a plan update fails",
  },
  "databases.storageTitle": {
    message: "存储",
    description:
      "Plan section Storage row heading (Render's Plan page Storage section, w2/m307)",
  },
  "databases.storageSize": {
    message: "{size} GB",
    description: "Plan section Storage row: the allocated storage",
  },
  "databases.storageFixed": {
    message: "免费数据库的存储容量固定。升级到付费规格即可增加存储。",
    description:
      "Why the Storage Edit button is disabled on a free database (bex-api POSTGRES_STORAGE_PLAN_UNSUPPORTED)",
  },
  "databases.storageAlmostFull": {
    message:
      "你的数据库即将存满。这可能导致数据库读写出错，还可能导致自动备份无法进行。请考虑清理数据库中的部分空间，或{action}。",
    description:
      "Render's almost-full warning at the top of a Postgres database's Info, Plan and Recovery pages (w3/m656): more than 80% of its storage used and less than 5 GiB left. {action} is databases.storageAlmostFullIncrease or databases.storageAlmostFullUpgrade, drawn as a link to the Plan page, or databases.storageAlmostFullSupport",
  },
  "databases.storageAlmostFullIncrease": {
    message: "增加它的存储",
    description:
      "The almost-full warning's ending for storage that can grow: a link to the Plan page's Storage control (Render's copy)",
  },
  "databases.storageAlmostFullUpgrade": {
    message: "升级到存储更大的计算套餐",
    description:
      "The almost-full warning's ending for a plan whose storage is fixed: a link to the Plan page's plan picker (Render's copy)",
  },
  "databases.storageAlmostFullSupport": {
    message: "{support}创建自定义计算套餐",
    description:
      "The almost-full warning's ending for storage already at its plan's maximum, which no plan grows further (Render's copy); plain text",
  },
  "databases.storageFullTitle": {
    message: "数据库已暂停：存储已满",
    description:
      "Title of the notice at the top of a database's Info page when bex suspended it because its storage was full (w6/m730)",
  },
  "databases.storageFullSuspended": {
    message:
      "你的数据库超出了存储上限，为防止数据丢失已被暂停。请点击本页底部的{resume}，然后在 30 分钟内{action}，否则它会再次被暂停。",
    description:
      "Body of that notice: Render's 'Running out of storage' steps. {resume} is databases.dangerResume, drawn as a link to the danger zone's button at the bottom of the page; {action} is databases.storageAlmostFullIncrease or databases.storageAlmostFullUpgrade, drawn as a link to the Plan page, or databases.storageAlmostFullSupport",
  },
  "databases.storageFullUnavailableTitle": {
    message: "数据库不可用：存储已满",
    description:
      "Title of the notice at the top of a database's Info page while it is unavailable because its storage is full (w6/m730 t005)",
  },
  "databases.storageFullUnavailable": {
    message: "你的数据库的存储已用尽，无法启动。为避免它被暂停，请{action}。",
    description:
      "Body of that notice: Render's 'becomes unhealthy' until storage is added. {action} is databases.storageAlmostFullIncrease or databases.storageAlmostFullUpgrade, drawn as a link to the Plan page, or databases.storageAlmostFullSupport",
  },
  "databases.recoveryFailedTitle": {
    message: "恢复失败",
    description:
      "Title of the notice at the top of a failed point-in-time recovery's Info page (w6/m731)",
  },
  "databases.recoveryFailedDelete": {
    message: "{delete} 位于本页底部。源数据库及其备份不受影响。",
    description:
      "Last line of that notice. {delete} is databases.dangerDelete, drawn as a link to the danger zone's button at the bottom of the page",
  },
  "databases.storageEdit": {
    message: "编辑",
    description:
      "Plan section Storage row button that opens the storage dialog",
  },
  "databases.storageEditAria": {
    message: "编辑存储",
    description: "Accessible name of the Storage row's Edit button",
  },
  "databases.storageEditTitle": {
    message: "编辑 {name} 的存储",
    description: "Storage dialog title; {name} is the database",
  },
  "databases.storageEditBody": {
    message:
      "请输入大于当前 {current} GB 的 {step} GB 整数倍。存储扩容后无法缩减。",
    description:
      "Storage dialog description (Render: storage only grows, in 5 GB steps)",
  },
  "databases.storageEditLabel": {
    message: "存储（GB）",
    description: "Storage dialog size field label",
  },
  "databases.storageCooldownLead": {
    message: "存储最近已扩容，可以再次扩容",
    description:
      'Plan page note while the server\'s 6-hour storage cooldown runs; a relative time ("in 3 hours") follows the sentence',
  },
  "databases.storageEditStep": {
    message: "请输入 {step} GB 的整数倍。",
    description: "Storage dialog validation: not a whole multiple of 5 GB",
  },
  "databases.storageEditNotGreater": {
    message: "请输入大于当前 {current} GB 的值。存储无法缩减。",
    description:
      "Storage dialog validation: the size is not above the current storage",
  },
  "databases.storageEditTooLarge": {
    message: "{name} 最多支持 {max} GB 存储。",
    description:
      "Storage dialog validation: the size is above the plan's maximum; {name} is the plan",
  },
  "databases.storageEditSave": {
    message: "保存",
    description: "Storage dialog submit button",
  },
  "databases.storageEditSuccess": {
    message: "正在将存储扩容至 {size} GB…",
    description: "Toast after a storage increase is accepted",
  },
  "databases.storageEditError": {
    message: "无法更新存储，请重试。",
    description:
      "Storage dialog fallback error when the server gives no reason",
  },
  // --- Name row (w9/m3; edit-in-place w5/m55) ---
  "databases.nameEdit": {
    message: "编辑数据库名称",
    description: "Accessible label for the database-name edit-in-place pencil",
  },
  "databases.nameDescription": {
    message: "更改显示名称。数据库 ID 和所有连接信息保持不变。",
    description: "Database detail rename row description",
  },
  "databases.nameSuccess": {
    message: "数据库已重命名为 {name}。",
    description: "Toast after a database rename succeeds",
  },
  "databases.nameError": {
    message: "无法重命名数据库，请重试。",
    description: "Toast when a database rename fails unexpectedly",
  },
  "databases.nameConflict": {
    message: "此工作区中已存在同名数据库。",
    description: "Toast when a database rename collides with another name",
  },
  "databases.nameInvalid": {
    message: "请输入最多 100 个字符的名称，不能包含换行或控制字符。",
    description: "Database rename validation message",
  },
  "databases.replicaNameDescription": {
    message: "数据库的唯一名称。",
    description:
      "Render's helper under a read replica's Name on its Info (w6/m1160)",
  },
  "databases.replicaNameConflict": {
    message: "此 Postgres 中已存在同名只读副本。",
    description:
      "Inline error when a read replica rename collides with another replica of the same Postgres",
  },
  // --- Insights panel (w2/m25) ---
  "databases.insightsTitle": {
    message: "洞察",
    description: "Database insights panel card title",
  },
  "databases.insightsDescription": {
    message: "进程、查询性能、存储及配置的实时内省。",
    description: "Database insights panel card description",
  },
  "databases.insightsRefresh": {
    message: "刷新洞察",
    description: "Accessible label for the insights refresh button",
  },
  "databases.insightsUnavailable": {
    message: "不可用 — 无法读取这些数据。",
    description:
      "Insights sub-section error state: the read failed although the database should answer",
  },
  "databases.insightsSuspended": {
    message: "此数据库已暂停。恢复后即可查看洞察。",
    description: "Insights notice while the database is suspended",
  },
  "databases.insightsCreating": {
    message: "此数据库仍在创建中。状态变为“可用”后将显示洞察。",
    description: "Insights notice while the database is being created",
  },
  "databases.insightsRecovering": {
    message: "此数据库仍在恢复中。状态变为“可用”后将显示洞察。",
    description:
      "Insights notice while a point-in-time recovery restores its backup",
  },
  "databases.insightsRecoveryFailed": {
    message:
      "此数据库的恢复失败，没有洞察数据。请删除它，然后从源数据库重新发起恢复。",
    description:
      "Insights notice on a failed point-in-time recovery, which stays failed until it is deleted",
  },
  "databases.insightsUpgrading": {
    message: "正在进行离线 PostgreSQL 升级。数据库恢复“可用”后将再次显示洞察。",
    description: "Insights notice while the database is upgrading offline",
  },
  "databases.insightsRestarting": {
    message: "此数据库正在重启。状态变为“可用”后将显示洞察。",
    description:
      "Insights notice while the database is restarting, which includes a resume",
  },
  "databases.insightsSizeTitle": {
    message: "存储",
    description: "Insights panel — database/table sizes sub-section heading",
  },
  "databases.insightsNoSizes": {
    message: "暂无存储数据。",
    description: "Insights storage empty state",
  },
  "databases.insightsProcessesTitle": {
    message: "活跃进程",
    description: "Insights panel — pg_stat_activity sub-section heading",
  },
  "databases.insightsNoProcesses": {
    message: "没有活跃进程。",
    description: "Insights processes empty state",
  },
  "databases.insightsTopQueriesTitle": {
    message: "热门查询",
    description: "Insights panel — pg_stat_statements sub-section heading",
  },
  "databases.insightsNoTopQueries": {
    message: "暂无查询。你的应用和 SQL 控制台运行的语句会显示在这里。",
    description:
      "Insights top-queries empty state: the read succeeded and nothing the owner ran is in the list. A failed read, including a missing pg_stat_statements, shows insightsUnavailable instead, so this text must not blame the extension",
  },
  "databases.insightsQueryHidden": {
    message: "已隐藏",
    description:
      "Insights — query cell for a row whose SQL PostgreSQL hides from the reading role",
  },
  "databases.insightsMaskedNote": {
    message:
      "部分记录属于其他数据库角色，PostgreSQL 不向此视图显示它们的 SQL。该行的其余信息均为真实数据。",
    description:
      "Insights — explanation shown when at least one process or top-query row has masked SQL",
  },
  "databases.insightsTableScansTitle": {
    message: "表扫描",
    description: "Insights panel — pg_stat_user_tables sub-section heading",
  },
  "databases.insightsNoTableScans": {
    message: "暂无用户表扫描统计。",
    description: "Insights table-scans empty state",
  },
  "databases.insightsParamsDeclaredValue": {
    message: "声明值",
    description: "Declared PostgreSQL parameter observation diagnostic.",
  },
  "databases.insightsParamsObservedValue": {
    message: "观测设置",
    description: "Declared PostgreSQL parameter observation diagnostic.",
  },
  "databases.insightsParamsObservedHint": {
    message: "实时设置；这并不确认请求的值已生效。",
    description: "Declared PostgreSQL parameter observation diagnostic.",
  },
  "databases.insightsParamsNotObserved": {
    message: "尚未观测到请求的覆盖配置，可能正在等待生效或配置无效。",
    description: "Declared PostgreSQL parameter observation diagnostic.",
  },
  "databases.insightsParamsObservationUnavailable": {
    message: "目前无法验证此覆盖配置。",
    description: "Declared PostgreSQL parameter observation diagnostic.",
  },
  "databases.insightsParamsTitle": {
    message: "参数覆盖",
    description:
      "Insights panel — heading for the parameters this database declares (read-only)",
  },
  "databases.insightsParamsDescription": {
    message:
      "此数据库在参数覆盖下线前声明的设置。它们仍然生效，但无法再在此修改；如需设置会话默认值，请在 SQL 控制台使用 ALTER DATABASE … SET。",
    description:
      "Explains that the declared parameters are read-only legacy settings that still apply, and how to set session defaults instead",
  },
  "databases.insightsEffectiveParamsTitle": {
    message: "非默认参数",
    description: "Insights panel — pg_settings sub-section heading",
  },
  "databases.insightsEffectiveParamsDescription": {
    message: "当前生效且非默认的所有设置，包括由平台管理的设置。只读。",
    description:
      "Explains that the pg_settings table is observed configuration, mostly platform-owned, and cannot be edited",
  },
  "databases.insightsNoParams": {
    message: "所有参数均为默认值。",
    description: "Insights parameter-overrides empty state",
  },
  "databases.insightsColTable": {
    message: "表",
    description: "Insights table column header (table name)",
  },
  "databases.insightsColRelation": {
    message: "表或索引",
    description:
      "Insights sizes column header (a table's or an index's name; tables and indexes are listed together)",
  },
  "databases.insightsIndexOn": {
    message: "{table} 的索引",
    description:
      "Insights sizes: suffix naming the table an index row belongs to; {table} is the quoted schema-qualified table name",
  },
  "databases.insightsColSize": {
    message: "大小",
    description: "Insights table column header (relation size)",
  },
  "databases.insightsColUser": {
    message: "用户",
    description: "Insights processes column header (pg role)",
  },
  "databases.insightsColState": {
    message: "状态",
    description: "Insights processes column header (active/idle/…)",
  },
  "databases.insightsColDuration": {
    message: "持续时间",
    description: "Insights processes column header (seconds since query start)",
  },
  "databases.insightsColQuery": {
    message: "查询",
    description: "Insights column header (SQL text, truncated)",
  },
  "databases.insightsColCalls": {
    message: "调用次数",
    description: "Insights top-queries column header (invocation count)",
  },
  "databases.insightsColTotalTime": {
    message: "总耗时",
    description: "Insights top-queries column header (total exec time)",
  },
  "databases.insightsColMeanTime": {
    message: "平均耗时",
    description: "Insights top-queries column header (mean exec time per call)",
  },
  "databases.insightsColSeqScans": {
    message: "顺序扫描",
    description: "Insights table-scans column header (sequential scan count)",
  },
  "databases.insightsColIdxScans": {
    message: "索引扫描",
    description: "Insights table-scans column header (index scan count)",
  },
  "databases.insightsColLiveRows": {
    message: "活跃行数",
    description:
      "Insights table-scans column header (estimated live row count)",
  },
  "databases.insightsColParam": {
    message: "参数",
    description:
      "Insights parameter-overrides column header (pg_settings.name)",
  },
  "databases.insightsColSetting": {
    message: "值",
    description:
      "Insights parameter-overrides column header (pg_settings.setting)",
  },
  "databases.insightsColSource": {
    message: "来源",
    description:
      "Insights parameter-overrides column header (pg_settings.source)",
  },
  "databases.sqlTitle": {
    message: "SQL 控制台",
    description: "Database detail SQL console card title",
  },
  "databases.sqlDescription": {
    message:
      "对该数据库运行一条 SQL 语句。结果最多返回 500 行，查询将在 10 秒后超时。",
    description: "Database SQL console safety summary",
  },
  "databases.sqlEditorLabel": {
    message: "SQL 查询",
    description: "Accessible label for the SQL editor",
  },
  "databases.sqlShortcut": {
    message: "按 Ctrl+Enter 或 ⌘+Enter 运行",
    description: "SQL console keyboard shortcut hint",
  },
  "databases.sqlCreating": {
    message:
      "此数据库仍在创建中。状态变为“可用”后即可运行 SQL；你的查询和历史记录会保留。",
    description: "SQL console notice while the database is creating (w4/177)",
  },
  "databases.sqlRecovering": {
    message:
      "此数据库仍在恢复中。状态变为“可用”后即可运行 SQL；你的查询和历史记录会保留。",
    description:
      "SQL console notice while a point-in-time recovery restores its backup (w6/m731)",
  },
  "databases.sqlRecoveryFailed": {
    message:
      "此数据库的恢复失败，无法运行 SQL。请删除它，然后从源数据库重新发起恢复。",
    description:
      "SQL console notice on a failed point-in-time recovery, which stays failed until it is deleted (w6/203)",
  },
  "databases.sqlUpgrading": {
    message:
      "正在进行离线 PostgreSQL 升级。数据库恢复“可用”后即可再次运行 SQL；你的查询和历史记录会保留。",
    description: "SQL console notice while the database is upgrading (w4/177)",
  },
  "databases.sqlRestarting": {
    message:
      "此数据库正在重启。请等待其变为“可用”后再运行 SQL；你的查询和历史记录会保留。",
    description: "SQL console notice while the database is restarting (w4/177)",
  },
  "databases.sqlSuspended": {
    message: "此数据库已暂停。请恢复后再运行 SQL；你的查询和历史记录会保留。",
    description: "SQL console notice while the database is suspended",
  },
  "databases.sqlRun": {
    message: "运行查询",
    description: "SQL console run button",
  },
  "databases.sqlRunning": {
    message: "运行中…",
    description: "SQL console run button while a query is executing",
  },
  "databases.sqlUnknownError": {
    message: "无法运行查询，请重试。",
    description: "SQL console fallback error",
  },
  "databases.sqlReturnedRows_other": {
    message: "返回 {count} 行",
    description: "SQL console SELECT result count",
  },
  "databases.sqlAffectedRows_other": {
    message: "影响 {count} 行",
    description: "SQL console write result count",
  },
  "databases.sqlTruncated": {
    message: "结果已限制为 {limit} 行",
    description: "SQL console backend row-cap notice",
  },
  "databases.sqlNull": {
    message: "NULL",
    description: "SQL console null cell value",
  },
  "databases.sqlNullLabel": {
    message: "SQL NULL（无值）",
    description:
      "SQL console accessible meaning of a null cell, distinct from the literal text NULL",
  },
  "databases.sqlNoRows": {
    message: "查询未返回任何行。",
    description: "SQL console empty result message",
  },
  "databases.sqlPrevious": {
    message: "上一页",
    description: "SQL result pagination previous button",
  },
  "databases.sqlNext": {
    message: "下一页",
    description: "SQL result pagination next button",
  },
  "databases.sqlPage": {
    message: "第 {page} 页，共 {pages} 页",
    description: "SQL result pagination position",
  },
  "databases.sqlHistory": {
    message: "查询历史",
    description: "SQL console session history heading",
  },
  "databases.sqlClearHistory": {
    message: "清除",
    description: "SQL console clear-history button",
  },
  "databases.sqlNoHistory": {
    message: "本次浏览器会话中运行的查询会显示在这里。",
    description: "SQL console empty history message",
  },
  "databases.sqlConfirmTitle": {
    message: "运行可能修改数据的语句？",
    description: "SQL console write confirmation title",
  },
  "databases.sqlConfirmDescription": {
    message:
      "该语句未被识别为只读语句。它可能更改或删除数据库数据，且 bex 无法撤销。",
    description: "SQL console write confirmation warning",
  },
  "databases.sqlConfirmCancel": {
    message: "取消",
    description: "SQL console write confirmation cancel button",
  },
  "databases.sqlConfirmRun": {
    message: "运行语句",
    description: "SQL console confirmed write action",
  },
  // --- Sidebar and page headings (w3/m641) ---
  "databases.navInfo": {
    message: "信息",
    description:
      "Postgres sidebar entry and page heading: the database's Info page (general details, connections, access, SQL console)",
  },
  "databases.navLogs": {
    message: "日志",
    description:
      "Postgres sidebar entry and page heading: the database's Logs page",
  },
  "databases.navMetrics": {
    message: "指标",
    description:
      "Postgres sidebar entry and page heading: the database's Metrics page",
  },
  "databases.navPlan": {
    message: "套餐",
    description:
      "Postgres sidebar entry and page heading: the database's Plan page (compute plan, storage, high availability)",
  },
  "databases.navApps": {
    message: "应用",
    description:
      "Postgres sidebar entry and page heading: the database's Apps page (pgAdmin, PgHero)",
  },
  "databases.navRecovery": {
    message: "恢复",
    description:
      "Postgres sidebar entry and page heading: the database's Recovery page (point-in-time recovery, exports)",
  },
  "databases.logsRangeLabel": {
    message: "时间范围",
    description: "Managed Postgres log range filter label",
  },
  "databases.logsLoading": {
    message: "正在加载数据库日志…",
    description: "Managed Postgres logs loading state",
  },
  "databases.logsEmptyTitle": {
    message: "暂无数据库日志",
    description: "Managed Postgres logs empty-state title",
  },
  "databases.logsEmptyBody": {
    message: "此时间范围内的 Postgres 输出将显示在这里。",
    description: "Managed Postgres logs empty-state body",
  },
  "databases.fieldNameDescription": {
    message: "Postgres 实例的唯一名称。",
    description: "Create-Postgres Name row description",
  },
  "databases.fieldDatabaseNameDescription": {
    message: "Postgres 的 dbname，仅能在创建时设置。留空则自动生成。",
    description:
      "Create-Postgres Database row description: the physical dbname, create-time only",
  },
  "databases.fieldDatabaseUserDescription": {
    message: "拥有该数据库的 Postgres 用户，仅能在创建时设置。留空则自动生成。",
    description:
      "Create-Postgres User row description: the physical owner role, create-time only",
  },
  "databases.fieldPlanDescription": {
    message: "设置数据库的内存和 CPU，之后可以更改计算套餐。",
    description: "Create-Postgres plan row description (Render's Compute)",
  },
  "databases.planPickerFree": {
    message: "免费数据库会在 30 天后过期，仅适用于测试和原型开发。",
    description:
      "Render's Free note on the Postgres plan pickers (its `freePlanNotice` for Postgres), above the create page plan list and below an existing database's Plan list when Free is selected (w4/m727)",
  },
  "databases.fieldDiskDescription": {
    message: "数据库容量（GB）。之后可以扩容，但不能缩小。",
    description:
      "Create-Postgres Storage row description (Render: storage only grows)",
  },
  "databases.fieldDiskUnit": {
    message: "GB",
    description: "Unit after the create-Postgres storage input",
  },
  "databases.fieldVersionDescription": {
    message: "数据库运行的 PostgreSQL 主版本。",
    description: "Create-Postgres version row description",
  },
  // --- Apps: admin apps (Render's Postgres Apps page, w4/m551) ---
  "databases.adminAppsTitle": {
    message: "应用",
    description:
      "Database page Apps section title and navigation label (Render's Postgres Apps page)",
  },
  "databases.adminAppsDescription": {
    message:
      "在此数据库所在的环境中将管理应用部署为 Web 服务，并通过专用网络连接到数据库。",
    description:
      "Database page Apps section description; names no region, which in bex places nothing (ADR128 D7, w10/064)",
  },
  "databases.adminAppsErrorTitle": {
    message: "无法加载应用",
    description: "Database Apps section load error title",
  },
  "databases.adminAppsErrorBody": {
    message: "加载此数据库的应用时出错，请稍后重试。",
    description: "Database Apps section load error body",
  },
  "databases.adminAppPgAdminDescription": {
    message:
      "通用的 PostgreSQL 管理工具。管理模式、表和索引，运行一次性查询并查看其执行过程（EXPLAIN）。",
    description: "pgAdmin card description (Render's copy)",
  },
  "databases.adminAppPgHeroDescription": {
    message:
      "数据库的性能仪表板。监控资源使用情况，分析活动连接，并检查最近的查询以找出瓶颈。",
    description: "PgHero card description (Render's copy)",
  },
  "databases.adminAppDocs": {
    message: "阅读文档",
    description: "Admin app card link to the app's documentation",
  },
  "databases.adminAppDeploy": {
    message: "部署应用",
    description: "Admin app card button that opens the deploy dialog",
  },
  "databases.adminAppOpen": {
    message: "打开应用",
    description:
      "Deployed admin app card button that opens the app in a new tab",
  },
  "databases.adminAppManage": {
    message: "管理",
    description: "Deployed admin app card link to its service page",
  },
  "databases.adminAppDialogTitle": {
    message: "创建 {app} 应用",
    description: "Admin app deploy dialog title; {app} is pgAdmin or PgHero",
  },
  "databases.adminAppDialogDescription": {
    message:
      "这将在与数据库相同的环境中部署一个新的 Web 服务。你可以像配置其他 Web 服务一样配置它。",
    description:
      "Admin app deploy dialog body: Render's sentence without the word region, which in bex places nothing (ADR128 D7, w10/064)",
  },
  "databases.adminAppAuthentication": {
    message: "身份验证",
    description: "Admin app deploy dialog login section heading",
  },
  "databases.adminAppAuthenticationHint": {
    message: "我们已为你的 {app} 实例自动生成用户名和密码，你可以在下方修改。",
    description:
      "Admin app deploy dialog login section text; {app} is the app name",
  },
  "databases.adminAppUsername": {
    message: "用户名",
    description: "Admin app deploy dialog username field label",
  },
  "databases.adminAppPassword": {
    message: "密码",
    description: "Admin app deploy dialog password field label",
  },
  "databases.adminAppShow": {
    message: "显示{field}",
    description:
      "Accessible label of the button that unmasks a login field; {field} is its label",
  },
  "databases.adminAppHide": {
    message: "隐藏{field}",
    description:
      "Accessible label of the button that masks a login field; {field} is its label",
  },
  "databases.adminAppMonthlyCharges": {
    message: "每月费用",
    description: "Admin app deploy dialog billing section heading",
  },
  "databases.adminAppMonthlyChargesHint": {
    message: "Web 服务实例按秒计费并按比例折算。下方仅列出 {app} 的费用。",
    description:
      "Admin app deploy dialog billing section text; {app} is the app name",
  },
  "databases.adminAppBillingStarter": {
    message: "Web 服务 - Starter 实例",
    description:
      "Admin app deploy dialog billing line for a Starter web service",
  },
  "databases.adminAppBillingFree": {
    message: "Web 服务 - Free 实例",
    description: "Admin app deploy dialog billing line for a Free web service",
  },
  "databases.adminAppBillingDisk": {
    message: "磁盘 - {size}GB",
    description:
      "Admin app deploy dialog billing line for its disk; {size} is in GB",
  },
  "databases.adminAppBillingPrice": {
    message: "${usd} / 月",
    description:
      "Admin app deploy dialog billing line price; {usd} is a dollar amount",
  },
  "databases.adminAppDeploySubmit": {
    message: "部署 {app}",
    description: "Admin app deploy dialog submit button; {app} is the app name",
  },
  "databases.adminAppDeployed": {
    message: "已将 {app} 部署为 {service}。",
    description:
      "Toast after an admin app deploys; {service} is its new service's name",
  },
  "databases.adminAppDeployError": {
    message: "无法创建应用，要重试吗？",
    description: "Admin app deploy dialog generic failure",
  },
  "databases.adminAppPaymentRequired": {
    message: "请为此工作区添加付款方式以部署 {app}。",
    description:
      "Admin app deploy dialog message when billing onboarding was closed without a payment method",
  },
  "databases.adminAppErrorTitle": {
    message: "错误",
    description: "Admin app deploy dialog error title",
  },
  "databases.connectInternalTitle": {
    message: "内部数据库 URL",
    description:
      "Header Connect menu, Internal tab: the private-network URL's title (Render's copy, w3/m675)",
  },
  "databases.connectExternalTitle": {
    message: "外部数据库 URL",
    description:
      "Header Connect menu, External tab: the public URL's title (Render's copy, w3/m675)",
  },
  "databases.connectCliTitle": {
    message: "PSQL 命令",
    description:
      "Header Connect menu, External tab: the `bex psql <id>` command's title (Render's copy, w3/m675)",
  },
  "databases.connectCertPendingBody": {
    message:
      "正在签发公共受信任证书（通常需要几分钟）。在此之前，请使用「信息」页「{link}」卡片中的 CA 或 sslmode=require 连接。签发完成后，外部 URL 无需 CA，与 Render 一致；重新打开「连接」即可刷新。",
    description:
      "Header Connect menu, External tab: the note above the external URL while the public database's certificate is pending (w3-routine/247); {link} is databases.connTitle, linking Info's Connections card, where the CA is",
  },
  "databases.connectCertFailedBody": {
    message:
      "此数据库的公共受信任证书签发失败，bex 会自动重试。在此期间 CA 方式仍可使用：请使用「信息」页「{link}」卡片中的 CA 或 sslmode=require 连接。",
    description:
      "Header Connect menu, External tab: the note above the external URL when the public database's certificate failed to issue (w3-routine/247); {link} is databases.connTitle, linking Info's Connections card, where the CA is",
  },
  "databases.datadogKeyLabel": {
    message: "Datadog API 密钥",
    description:
      "Datadog API Key field label on the create form, the Add Datadog API Key dialog, Info's General row and Customize recovery (Render's words, w6/m1098)",
  },
  "databases.datadogKeyHelp": {
    message: "用于向 Datadog 发送指标的 API 密钥。设置后将启用 Datadog 监控。",
    description:
      "Help under the Datadog API Key field on the create form and Customize recovery (Render's words, w6/m1098)",
  },
  "databases.datadogSiteLabel": {
    message: "Datadog 区域",
    description:
      "Datadog site select label on the create form, the Add Datadog API Key dialog and Customize recovery (Render's words, w6/m1098)",
  },
  "databases.datadogSiteHelp": {
    message: "用于向 Datadog 发送指标的区域代码。",
    description:
      "Help under the Datadog Region select on the create form and Customize recovery (Render's words, w6/m1098)",
  },
  "databases.datadogSiteDefault": {
    message: "{site}（默认）",
    description:
      "The default Datadog site's option; {site} is its id, US1 (Render's \"US1 (default)\", w6/m1098)",
  },
  "databases.datadogRecoveryHint": {
    message: "留空则复制此数据库的 Datadog API 密钥和区域。",
    description:
      "Customize recovery hint: an empty Datadog API key copies the source's key and region (w6/m1098)",
  },
  "databases.datadogConfigured": {
    message: "已配置",
    description:
      "Info › General's Datadog API Key toggle when a key is set (Render's words, w6/m1098)",
  },
  "databases.datadogNotConfigured": {
    message: "未配置",
    description:
      "Info › General's Datadog API Key toggle when no key is set (Render's words, w6/m1098)",
  },
  "databases.datadogAddTitle": {
    message: "添加 Datadog API 密钥",
    description:
      "Title of the dialog the Datadog API Key toggle opens (Render's words, w6/m1098)",
  },
  "databases.datadogAddBody": {
    message:
      "启用 Datadog 集成后，你将获得更多关于 Postgres 实例主机和磁盘的指标。",
    description:
      "Add Datadog API Key dialog body, before its Read the docs link (Render's words, w6/m1098)",
  },
  "databases.datadogReadDocs": {
    message: "阅读文档",
    description:
      "Add Datadog API Key dialog link to the Datadog docs (Render's words, w6/m1098)",
  },
  "databases.datadogKeyRequired": {
    message: "需要 API 密钥",
    description:
      "Add Datadog API Key dialog: submitted without a key (Render's words, w6/m1098)",
  },
  "databases.datadogKeyTooLong": {
    message: "datadogAPIKey 最多 {max} 个字符",
    description:
      "Add Datadog API Key dialog: the key is longer than {max} characters (Render's words, naming its form field datadogAPIKey, which is not translated; w6/322)",
  },
  "databases.datadogAddErrorTitle": {
    message: "错误：",
    description:
      "Add Datadog API Key dialog: the title before the server's refusal (Render's words, w6/m1098)",
  },
  "databases.datadogAddError": {
    message: "添加 Datadog API 密钥时出错。",
    description:
      "Add Datadog API Key dialog: the fallback when the server's refusal has no message (w6/m1098)",
  },
  "databases.datadogAddWarning": {
    message:
      "启用 Datadog 需要重启你的 Postgres 实例，会造成短暂停机。副本也会被重启。",
    description:
      "Add Datadog API Key dialog warning about the restart (Render's words, w6/m1098)",
  },
  "databases.datadogAddSubmit": {
    message: "启用 Datadog",
    description:
      "Add Datadog API Key dialog submit button (Render's words, w6/m1098)",
  },
  "databases.datadogRemoveTitle": {
    message: "移除 Datadog API 密钥",
    description:
      "Title and confirm button of the confirmation the Datadog API Key toggle opens when a key is set (Render's words, w6/m1098)",
  },
  "databases.datadogRemoveBody": {
    message: "移除 Datadog API 密钥将{restart}。",
    description:
      "Remove Datadog API key confirmation body; {restart} is databases.datadogRemoveRestart, in bold (Render's words, w6/m1098)",
  },
  "databases.datadogRemoveRestart": {
    message: "重启数据库",
    description:
      "The bold end of databases.datadogRemoveBody (Render's words, w6/m1098)",
  },
  "databases.datadogRemoved": {
    message: "已移除 Datadog API 密钥。",
    description:
      "Toast after the Datadog API key is removed (Render's words, w6/m1098)",
  },
  "databases.datadogRemoveError": {
    message: "移除 Datadog API 密钥时出错。",
    description:
      "Toast when removing the Datadog API key fails (Render's words, w6/m1098)",
  },
  "databases.replicaPrimary": {
    message: "主库",
    description:
      "A read replica's General card: the label of the field linking its Postgres's Info, Render's 'Primary' (w6/m1158)",
  },
  "databases.replicaPoolTooltip": {
    message: "副本沿用主库的设置。如需更改此副本，请更改主库。",
    description:
      "A read replica's General card: the tooltip on its disabled Connection Pool switch, Render's words (w6/m1158)",
  },
  "databases.replicaInstanceTitle": {
    message: "Postgres 实例",
    description:
      "A read replica's Info: the title of the card showing its compute plan, Render's 'Postgres Instance' (w6/m1158)",
  },
  "databases.replicaComputePlan": {
    message: "计算套餐",
    description:
      "A read replica's Postgres Instance card: the label of its compute plan row, Render's 'Compute Plan' (w6/m1158)",
  },
  "databases.replicaComputePlanNote": {
    message: "副本始终使用其主库的计算套餐。如需升级副本，请升级主库。",
    description:
      "A read replica's Postgres Instance card: why its plan cannot change there, Render's words (w6/m1158)",
  },
  "databases.replicaPlanNotice": {
    message: "副本始终使用其主库的套餐。如需升级副本的套餐，请{link}。",
    description:
      "A read replica's Plan page: Render's one line for a replica; {link} is databases.replicaPlanNoticeLink, linking the primary's Plan (w6/m1158)",
  },
  "databases.replicaPlanNoticeLink": {
    message: "升级主库的套餐",
    description:
      "A read replica's Plan page: the link text in databases.replicaPlanNotice, opening the primary's Plan (w6/m1158)",
  },
  "databases.replicaRecoveryNotice": {
    message: "仅为主库创建备份。",
    description:
      "A read replica's Recovery page: Render's one line for a replica (w6/m1158)",
  },
  "databases.replicaDelete": {
    message: "删除副本",
    description:
      "A read replica's Info: the button deleting the replica, and its dialog's confirm button, Render's 'Delete Replica' (w6/m1158)",
  },
  "databases.replicaDeleteTitle": {
    message: "删除只读副本 {name}？",
    description:
      "A read replica's Info: the title of the dialog confirming Delete Replica (w6/m1158)",
  },
  "databases.replicaRestart": {
    message: "重启副本",
    description:
      "A read replica's Info: the button restarting the replica alone, Render's 'Restart Replica' (w6/m1158)",
  },
  "databases.replicaRestartBody": {
    message: "重启期间，副本将在几分钟内不可用。",
    description:
      "A read replica's Info: Restart Replica's confirmation body, Render's words (w6/m1158)",
  },
};

export default zhDatabases;

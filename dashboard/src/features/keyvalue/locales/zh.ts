const zhKeyValue: Record<string, string> = {
  "keyvalue.resourceType": "Key Value",
  // --- List page stat tiles ---
  "keyvalue.statTotal": "Key Value 总数",
  "keyvalue.statAvailable": "可用",
  "keyvalue.statCreating": "创建中",
  // --- List table ---
  "keyvalue.cardTitle": "Key Value",
  "keyvalue.colName": "名称",
  "keyvalue.colStatus": "状态",
  "keyvalue.colPlan": "计算套餐",
  "keyvalue.colVersion": "版本",
  "keyvalue.colCreated": "创建时间",
  "keyvalue.colActions": "操作",
  // --- Status badges ---
  "keyvalue.statusAvailable": "可用",
  "keyvalue.statusCreating": "创建中",
  "keyvalue.statusRestarting": "重启中",
  "keyvalue.statusUnavailable": "不可用",
  "keyvalue.statusSuspended": "已暂停",
  "keyvalue.statusUnknown": "未知",
  "keyvalue.statusReasonStatefulSetReadFailed":
    "无法检查 Key Value 的工作负载状态。",
  "keyvalue.statusReasonStatefulSetFailed":
    "无法更新 Key Value 的工作负载，最近的更改未能生效。",
  "keyvalue.statusReasonPVCReadFailed": "无法检查存储卷的状态。",
  "keyvalue.statusReasonPVCResizeFailed": "无法调整 Key Value 存储卷的大小。",
  "keyvalue.statusReasonSecretFailed": "无法保存 Key Value 的连接信息。",
  "keyvalue.statusReasonCredentialSecretFailed": "无法保存 Key Value 的凭据。",
  "keyvalue.statusReasonSecretRecreateFailed":
    "无法重建 Key Value 的连接信息。",
  "keyvalue.statusReasonServiceFailed": "无法设置 Key Value 的内部地址。",
  "keyvalue.statusReasonNetworkPolicyFailed": "无法应用 Key Value 的网络策略。",
  "keyvalue.statusReasonBackupNetworkPolicyFailed":
    "无法应用备份任务的网络策略。",
  "keyvalue.statusReasonBackupCronJobFailed": "无法更新每日备份计划。",
  "keyvalue.statusReasonTLSIssuerMissing":
    "无法启用公网访问：未配置证书签发者。",
  "keyvalue.statusReasonCertificateFailed": "无法为公网访问签发证书。",
  "keyvalue.statusReasonCertificateCleanupFailed": "无法移除公网访问的证书。",
  "keyvalue.statusReasonStorageClassMissing":
    "存储卷没有存储类，因此无法扩容。",
  "keyvalue.statusReasonStorageClassNotFound":
    "找不到存储卷的存储类，因此无法扩容。",
  "keyvalue.statusReasonStorageClassNotExpandable":
    "存储卷的存储类不允许扩容。",
  "keyvalue.statusReasonStorageBlockedByQuota":
    "存储卷无法扩容：工作区的存储配额不足。",
  "keyvalue.statusReasonPersistenceTransitionFailed":
    "启动前准备已存储的数据失败；数据会保留，并将重试。",
  "keyvalue.statusReasonPersistenceSourceUnknown":
    "已存储数据的持久化模式未知，在平台运维人员确认之前 Key Value 无法启动。数据未作任何更改。",
  "keyvalue.statusReasonStorageShrinkRejected":
    "Key Value 存储只能扩容：存储卷不能小于当前大小。",
  // --- List states ---
  "keyvalue.errorTitle": "无法加载 Key Value",
  "keyvalue.errorBody": "对 bex-api 的请求失败。请检查网络连接后重试。",
  "keyvalue.emptyTitle": "还没有 Key Value",
  "keyvalue.emptyBody": "创建你的第一个托管 Key Value，它会显示在这里。",
  // --- Row actions / delete ---
  "keyvalue.actionsMenu": "{name} 的操作",
  "keyvalue.actionDelete": "删除",
  "keyvalue.deleteConfirmTitle": "删除 Key Value 实例",
  "keyvalue.deleteConfirmBody":
    "此操作无法撤销。确定要删除此 Key Value 实例吗？",
  "keyvalue.deleteConfirmPrompt": "在下方输入 {phrase} 以确认。",
  "keyvalue.deleteCancel": "取消",
  "keyvalue.deleteConfirm": "删除 Key Value 实例",
  "keyvalue.deleteSuccess": "正在删除 {name}…",
  "keyvalue.deleteError": "无法删除 {name}。请重试。",
  // --- Create form ---
  "keyvalue.createButton": "新建 Key Value",
  "keyvalue.createTitle": "新建 Key Value",
  "keyvalue.createDescription": "创建一个托管的 Valkey（兼容 Redis）实例。",
  "keyvalue.fieldName": "名称",
  "keyvalue.fieldNamePlaceholder": "example-key-value-name",
  "keyvalue.fieldNameError":
    "请输入最多 100 个字符的名称，不能包含换行或控制字符。",
  "keyvalue.fieldPlan": "计算套餐",
  "keyvalue.fieldMaxmemoryPolicy": "内存淘汰策略",
  "keyvalue.fieldMaxmemoryRecommended": "（缓存推荐）",
  "keyvalue.fieldMaxmemoryPolicyHint": "当存储达到内存上限时如何淘汰键。",
  "keyvalue.fieldPersistenceMode": "持久化模式",
  "keyvalue.fieldPersistenceModeHint":
    "如何将数据持久化到磁盘，以便在重启后保留。",
  "keyvalue.persistenceJournalSnapshot": "日志 + 快照",
  "keyvalue.persistenceSnapshot": "仅快照",
  "keyvalue.persistenceOff": "关闭",
  "keyvalue.fieldPublic": "公网访问",
  "keyvalue.fieldPublicHint": "允许通过 TLS 从你的私有网络外部连接。",
  "keyvalue.createCancel": "取消",
  "keyvalue.createSubmit": "创建 Key Value 实例",
  "keyvalue.createSuccess": "正在创建 {name}…",
  "keyvalue.createError": "无法创建 {name}。请重试。",
  "keyvalue.capLimitTitle": "已达到 Key Value 上限",
  "keyvalue.capLimitUpgrade": "升级套餐",
  // --- Detail metadata ---
  "keyvalue.metaTitle": "详情",
  "keyvalue.metaId": "ID",
  "keyvalue.metaStatus": "状态",
  "keyvalue.metaPlan": "计算套餐",
  "keyvalue.metaConnectionLimit": "连接数上限",
  "keyvalue.metaVersion": "版本",
  "keyvalue.metaPublic": "公网访问",
  "keyvalue.metaExternalHost": "外部主机",
  "keyvalue.metaCreated": "创建时间",
  "keyvalue.yes": "是",
  "keyvalue.publicPending": "是（外部端点开启中：证书签发中）",
  "keyvalue.publicFailed": "是（暂不可访问：证书签发失败）",
  "keyvalue.no": "否",
  // --- Connection info panel ---
  "keyvalue.connTitle": "连接",
  "keyvalue.connDescription":
    "该 Key Value 的连接字符串。仅在你请求时才会显示——绝不会自动展示。",
  "keyvalue.internalAuthOff": "内部连接无需密码。",
  "keyvalue.internalAuthOn": "内部连接需要密码。",
  "keyvalue.internalAuthEnable": "启用内部认证",
  "keyvalue.internalAuthConfirmTitle": "启用内部认证？",
  "keyvalue.internalAuthConfirmBody":
    "之后所有内部连接都需要密码。使用无认证 URL 的现有连接会断开，关联的服务在下次部署时改用新 URL；请把它们改为连接信息中显示的 URL。此操作无法撤销。",
  "keyvalue.internalAuthEnabled": "已为 {name} 启用内部认证。",
  "keyvalue.internalAuthError": "无法启用内部认证，请重试。",
  "keyvalue.connReveal": "显示连接信息",
  "keyvalue.connHide": "隐藏连接信息",
  "keyvalue.connInternal": "内部 Key Value URL",
  "keyvalue.connExternal": "外部 Key Value URL",
  "keyvalue.connExternalPending":
    "正在开启外部访问：正在签发公共受信任证书（通常需要几分钟）。存储开始接受 TLS 连接后，外部 URL 和 CLI 命令即可连接；在此之前只能从你的服务通过内部 URL 访问。可隐藏后重新显示以刷新。",
  "keyvalue.connExternalFailed":
    "外部 URL 和 CLI 命令暂时无法连接：此存储的公共受信任证书签发失败，bex 会自动重试。成功之前只能从你的服务通过内部 URL 访问。",
  "keyvalue.connExternalUnavailable":
    "未公开。在「网络」中添加入站 IP 规则即可启用外部访问。",
  "keyvalue.connCli": "Valkey CLI 命令",
  "keyvalue.connErrorTitle": "无法加载连接信息",
  "keyvalue.connErrorBody":
    "该存储可能仍在创建中，或者你没有查看其凭据的权限。",
  "keyvalue.copied": "已复制到剪贴板",
  "keyvalue.copyError": "无法复制到剪贴板",
  // --- Suspend / resume ---
  "keyvalue.dangerDelete": "删除 Key Value 实例",
  "keyvalue.actionSuspend": "暂停 Key Value 实例",
  "keyvalue.actionResume": "恢复 Key Value 实例",
  "keyvalue.confirmSuspendTitle": "暂停 Key Value 实例",
  "keyvalue.confirmSuspendBody": "确定要暂停此 Key Value 实例吗？",
  "keyvalue.confirmSuspendDetail":
    "请确认你要暂停 {name}。所有活动连接都将断开，你可以随时恢复。数据保留取决于持久化模式：关闭时会丢失所有数据；仅快照保留截至最近一次快照的数据；日志 + 快照保留约截至最后一秒的写入。",
  "keyvalue.confirmSuspendPrompt": "在下方输入 {phrase} 以确认。",
  "keyvalue.confirmCancel": "取消",
  "keyvalue.toastSuspendSuccess": "正在暂停 {name}…",
  "keyvalue.toastSuspendError": "无法暂停 {name}。请重试。",
  "keyvalue.toastResumeSuccess": "正在恢复 {name}…",
  "keyvalue.toastResumeError": "无法恢复 {name}。请重试。",
  // --- Plan section (m16) ---
  "keyvalue.planTitle": "计算套餐",
  "keyvalue.planDescription":
    "可升级到更大的计算套餐；Key Value 实例无法降到更小的规格。更改会重启存储，期间约一到两分钟不可用。数据是否保留取决于持久化模式；持久化为“关闭”的存储会丢失所有键。",
  "keyvalue.planDowngradeUnavailable":
    "Key Value 实例无法降到更小的计算套餐。请用该规格新建一个实例，再把数据迁移过去。",
  "keyvalue.planPausedReason":
    "Key Value 实例规格“{name}”暂不可用，请选择 {largest} 或更小的规格。",
  "keyvalue.planPickerSave": "保存",
  "keyvalue.planPickerCancel": "取消",
  "keyvalue.reviewComputeLead": "检查你选择的计算。",
  "keyvalue.reviewUnavailable": "更新期间，你的 Key Value 实例将不可用。",
  "keyvalue.freePlanNote":
    "免费实例没有持久化磁盘支持。实例每次重启，其所有数据都会丢失。每个工作区只能有一个处于活动状态的免费 Key Value 实例。",
  "keyvalue.reviewFreeDataLoss":
    "免费实例没有持久化，因此所有现有数据都将被删除。",
  "keyvalue.persistenceFreeHint":
    "免费实例没有持久化磁盘，因此持久化处于关闭状态。",
  "keyvalue.reviewUpgradeCompute": "升级计算",
  "keyvalue.restartConfirmDataLoss":
    "持久化为“关闭”，重启会删除 {name} 中的所有键，且无法撤销。",
  "keyvalue.restartConfirmDataLossUnknown":
    "无法确认此存储的持久化模式。若持久化为“关闭”，重启会删除 {name} 中的所有键，且无法撤销。",
  "keyvalue.planPickerSuccess": "正在更新规格至 {name}……",
  "keyvalue.planPickerError": "无法更新规格，请重试。",
  // --- Maxmemory (eviction) policy section (w7/007) ---
  "keyvalue.maxmemoryTitle": "内存淘汰策略",
  "keyvalue.maxmemoryDescription":
    "更改存储达到内存上限后淘汰键的方式。新策略会直接应用到运行中的存储，无需重启。",
  "keyvalue.maxmemoryLabel": "内存淘汰策略",
  "keyvalue.maxmemoryEdit": "编辑内存淘汰策略",
  "keyvalue.maxmemorySuccess": "正在将内存淘汰策略更新为 {policy}……",
  "keyvalue.maxmemoryError": "无法更新内存淘汰策略，请重试。",
  // --- Persistence mode section (w4/066) ---
  "keyvalue.persistenceTitle": "持久化模式",
  "keyvalue.persistenceDescription":
    "更改模式会重启存储，数据准备期间连接会中断。在“日志 + 快照”和“仅快照”之间切换会保留数据。切换到或从“关闭”模式切换会丢弃所有数据。",
  "keyvalue.persistenceLabel": "持久化模式",
  "keyvalue.persistenceEdit": "编辑持久化模式",
  "keyvalue.persistenceSuccess": "正在将持久化模式更新为 {mode}……",
  "keyvalue.persistenceConfirmTitle": "删除所有数据并更改持久化模式？",
  "keyvalue.persistenceConfirmDescription":
    "切换到“关闭”或从“关闭”切换到其他模式会删除 {name} 中的所有数据并重启存储。此操作无法撤销。",
  "keyvalue.persistenceConfirmAction": "删除数据并更改模式",
  "keyvalue.persistenceError": "无法更新持久化模式，请重试。",
  // --- Networking (external-endpoint IP allowlist) ---
  "keyvalue.networkingTitle": "网络",
  "keyvalue.networkingDescription": "限制可访问外部端点的来源 IP。",
  "keyvalue.networkingHint":
    "保存 CIDR 规则后，匹配的来源 IP 可从外部连接。保存空列表将禁止外部连接。内部访问不受影响。",
  "keyvalue.networkingHintRestart":
    "保存 CIDR 规则后，匹配的来源 IP 可从外部连接。此存储从未开启过外部访问，首次保存会重启它，连接最多中断一分钟。保存空列表将禁止外部连接。",
  "keyvalue.networkingRestartConfirmTitle": "删除所有数据并开启外部访问？",
  "keyvalue.networkingRestartConfirmDescription":
    "开启外部访问会首次重启 {name}。它的持久化模式为关闭，重启将删除所有数据。此操作无法撤销。",
  "keyvalue.networkingRestartConfirmAction": "删除数据并保存规则",
  "keyvalue.networkingInternalOnly":
    "外部连接已禁用。保存一条或多条 IP 规则可启用外部访问。",
  "keyvalue.networkingEmpty": "暂无 IP 规则。保存空列表将禁止外部连接。",
  "keyvalue.networkingAdd": "添加",
  "keyvalue.networkingEntryDescription": "描述（可选）",
  "keyvalue.networkingCIDR": "新 CIDR 网段",
  "keyvalue.networkingCIDRRule": "规则 {number} 的 CIDR 网段",
  "keyvalue.networkingDescriptionLabel": "新规则描述",
  "keyvalue.networkingDescriptionRule": "规则 {number} 的描述",
  "keyvalue.networkingRemove": "移除 {cidr}",
  "keyvalue.networkingMoveUp": "上移 {cidr}",
  "keyvalue.networkingMoveDown": "下移 {cidr}",
  "keyvalue.networkingInvalid": "请输入唯一且有效的 IPv4 或 IPv6 CIDR。",
  "keyvalue.networkingSave": "保存允许列表",
  "keyvalue.networkingSaved": "允许列表已更新。",
  "keyvalue.networkingError": "无法保存允许列表，请重试。",
  // --- Name row (rename control; edit-in-place w5/m55) ---
  "keyvalue.nameEdit": "编辑 Key Value 名称",
  "keyvalue.nameDescription":
    "更改显示名称。Key Value ID 和所有连接信息保持不变。",
  "keyvalue.nameSuccess": "Key Value 存储已重命名为 {name}。",
  "keyvalue.nameError": "无法重命名 Key Value 存储，请重试。",
  "keyvalue.nameConflict": "此工作区中已存在同名的 Key Value 存储。",
  "keyvalue.nameInvalid":
    "请输入最多 100 个字符的名称，不能包含换行或控制字符。",
  // --- Sidebar and page headings (w3/m649) ---
  "keyvalue.navInfo": "信息",
  "keyvalue.navLogs": "日志",
  "keyvalue.navMetrics": "指标",
  // --- Logs viewer ---
  "keyvalue.logsRangeLabel": "时间范围",
  "keyvalue.logsLoading": "加载日志中…",
  "keyvalue.logsEmptyTitle": "暂无日志",
  "keyvalue.logsEmptyBody":
    "此时间范围内没有日志。Valkey 会记录键空间事件、慢查询和启动消息。",
  "keyvalue.fieldNameDescription": "Key Value 实例的唯一名称。",
  "keyvalue.fieldPlanDescription": "决定实例可用的内存和连接数上限。",
  "keyvalue.connectInternalTitle": "内部 Redis URL",
  "keyvalue.connectExternalTitle": "外部 Redis URL",
  "keyvalue.connectCliTitle": "Redis CLI 命令",
  "keyvalue.connectExternalPending":
    "正在开启外部访问：正在签发公共受信任证书（通常需要几分钟）。存储开始接受 TLS 连接后，外部 URL 和 CLI 命令即可连接；在此之前只能从你的服务通过内部 URL 访问。重新打开「连接」即可刷新。",
};

export default zhKeyValue;

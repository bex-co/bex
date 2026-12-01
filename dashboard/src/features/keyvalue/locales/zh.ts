import type { TranslationEntry } from "@/i18n";

const zhKeyValue: Record<string, TranslationEntry> = {
  "keyvalue.resourceType": {
    message: "Key Value",
    description: "Key Value resource type used in document titles",
  },
  // --- List page stat tiles ---
  "keyvalue.statTotal": {
    message: "Key Value 总数",
    description: "Key Value page stat card label",
  },
  "keyvalue.statAvailable": {
    message: "可用",
    description: "Key Value page stat card label (healthy stores)",
  },
  "keyvalue.statCreating": {
    message: "创建中",
    description: "Key Value page stat card label (provisioning stores)",
  },
  // --- List table ---
  "keyvalue.cardTitle": {
    message: "Key Value",
    description: "Key Value table card title",
  },
  "keyvalue.colName": {
    message: "名称",
    description: "Key Value table column header",
  },
  "keyvalue.colStatus": {
    message: "状态",
    description: "Key Value table column header",
  },
  "keyvalue.colPlan": {
    message: "计算套餐",
    description: "Key Value table column header (plan / tier)",
  },
  "keyvalue.colVersion": {
    message: "版本",
    description: "Key Value table column header (Valkey version)",
  },
  "keyvalue.colCreated": {
    message: "创建时间",
    description: "Key Value table column header (relative age from createdAt)",
  },
  "keyvalue.colActions": {
    message: "操作",
    description: "Key Value table actions column header (screen-reader only)",
  },
  // --- Status badges ---
  "keyvalue.statusAvailable": {
    message: "可用",
    description: "Key Value status badge (Valkey instance healthy)",
  },
  "keyvalue.statusCreating": {
    message: "创建中",
    description: "Key Value status badge (provisioning)",
  },
  "keyvalue.statusRestarting": {
    message: "重启中",
    description:
      "Key Value status badge (Render's config_restart: an established store restarting after a config change, restart, or resume — not a first provision)",
  },
  "keyvalue.statusUnavailable": {
    message: "不可用",
    description: "Key Value status badge (provisioning failed)",
  },
  "keyvalue.statusSuspended": {
    message: "已暂停",
    description:
      "Key Value status badge (hibernated; suspension wins over the status enum)",
  },
  "keyvalue.statusUnknown": {
    message: "未知",
    description: "Key Value status badge for an unrecognized status",
  },
  "keyvalue.statusReasonStatefulSetReadFailed": {
    message: "无法检查 Key Value 的工作负载状态。",
    description:
      "Why an unavailable Key Value is unavailable: the operator's StatefulSetReadFailed Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonStatefulSetFailed": {
    message: "无法更新 Key Value 的工作负载，最近的更改未能生效。",
    description:
      "Why an unavailable Key Value is unavailable: the operator's StatefulSetFailed Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonPVCReadFailed": {
    message: "无法检查存储卷的状态。",
    description:
      "Why an unavailable Key Value is unavailable: the operator's PVCReadFailed Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonPVCResizeFailed": {
    message: "无法调整 Key Value 存储卷的大小。",
    description:
      "Why an unavailable Key Value is unavailable: the operator's PVCResizeFailed Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonSecretFailed": {
    message: "无法保存 Key Value 的连接信息。",
    description:
      "Why an unavailable Key Value is unavailable: the operator's SecretFailed Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonCredentialSecretFailed": {
    message: "无法保存 Key Value 的凭据。",
    description:
      "Why an unavailable Key Value is unavailable: the operator's CredentialSecretFailed Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonSecretRecreateFailed": {
    message: "无法重建 Key Value 的连接信息。",
    description:
      "Why an unavailable Key Value is unavailable: the operator's SecretRecreateFailed Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonServiceFailed": {
    message: "无法设置 Key Value 的内部地址。",
    description:
      "Why an unavailable Key Value is unavailable: the operator's ServiceFailed Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonNetworkPolicyFailed": {
    message: "无法应用 Key Value 的网络策略。",
    description:
      "Why an unavailable Key Value is unavailable: the operator's NetworkPolicyFailed Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonBackupNetworkPolicyFailed": {
    message: "无法应用备份任务的网络策略。",
    description:
      "Why an unavailable Key Value is unavailable: the operator's BackupNetworkPolicyFailed Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonBackupCronJobFailed": {
    message: "无法更新每日备份计划。",
    description:
      "Why an unavailable Key Value is unavailable: the operator's BackupCronJobFailed Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonTLSIssuerMissing": {
    message: "无法启用公网访问：未配置证书签发者。",
    description:
      "Why an unavailable Key Value is unavailable: the operator's TLSIssuerMissing Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonCertificateFailed": {
    message: "无法为公网访问签发证书。",
    description:
      "Why an unavailable Key Value is unavailable: the operator's CertificateFailed Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonCertificateCleanupFailed": {
    message: "无法移除公网访问的证书。",
    description:
      "Why an unavailable Key Value is unavailable: the operator's CertificateCleanupFailed Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonStorageClassMissing": {
    message: "存储卷没有存储类，因此无法扩容。",
    description:
      "Why an unavailable Key Value is unavailable: the operator's StorageClassMissing Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonStorageClassNotFound": {
    message: "找不到存储卷的存储类，因此无法扩容。",
    description:
      "Why an unavailable Key Value is unavailable: the operator's StorageClassNotFound Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonStorageClassNotExpandable": {
    message: "存储卷的存储类不允许扩容。",
    description:
      "Why an unavailable Key Value is unavailable: the operator's StorageClassNotExpandable Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonStorageBlockedByQuota": {
    message: "存储卷无法扩容：工作区的存储配额不足。",
    description:
      "Why an unavailable Key Value is unavailable: the operator's StorageBlockedByQuota Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonPersistenceTransitionFailed": {
    message: "启动前准备已存储的数据失败；数据会保留，并将重试。",
    description:
      "Why an unavailable Key Value is unavailable: the operator's PersistenceTransitionFailed Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonPersistenceSourceUnknown": {
    message:
      "已存储数据的持久化模式未知，在平台运维人员确认之前 Key Value 无法启动。数据未作任何更改。",
    description:
      "Why an unavailable Key Value is unavailable: the operator's PersistenceSourceUnknown Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonStorageShrinkRejected": {
    message: "Key Value 存储只能扩容：存储卷不能小于当前大小。",
    description:
      "Why an unavailable Key Value is unavailable: the operator's StorageShrinkRejected Ready reason (bex-api statusReasonCode)",
  },
  // --- List states ---
  "keyvalue.errorTitle": {
    message: "无法加载 Key Value",
    description: "Key Value list error card title",
  },
  "keyvalue.errorBody": {
    message: "对 bex-api 的请求失败。请检查网络连接后重试。",
    description: "Key Value list error card body",
  },
  "keyvalue.emptyTitle": {
    message: "还没有 Key Value",
    description: "Key Value list empty state title",
  },
  "keyvalue.emptyBody": {
    message: "创建你的第一个托管 Key Value，它会显示在这里。",
    description: "Key Value list empty state body",
  },
  // --- Row actions / delete ---
  "keyvalue.actionsMenu": {
    message: "{name} 的操作",
    description: "Accessible label for the per-row actions trigger",
  },
  "keyvalue.actionDelete": {
    message: "删除",
    description: "Row action: permanently delete the Key Value store",
  },
  "keyvalue.deleteConfirmTitle": {
    message: "删除 Key Value 实例",
    description: "Delete-confirmation dialog title",
  },
  "keyvalue.deleteConfirmBody": {
    message: "此操作无法撤销。确定要删除此 Key Value 实例吗？",
    description:
      "Delete-confirmation dialog body (verbatim Render copy, docs/render-artifacts/key-value.md)",
  },
  "keyvalue.deleteConfirmPrompt": {
    message: "在下方输入 {phrase} 以确认。",
    description:
      "Body prompt naming Render's exact sudo delete phrase (rendered bold by SudoCommandField)",
  },
  "keyvalue.deleteCancel": {
    message: "取消",
    description: "Delete-confirmation dialog cancel button",
  },
  "keyvalue.deleteConfirm": {
    message: "删除 Key Value 实例",
    description: "Delete-confirmation dialog confirm button",
  },
  "keyvalue.deleteSuccess": {
    message: "正在删除 {name}…",
    description: "Toast after a delete request is accepted",
  },
  "keyvalue.deleteError": {
    message: "无法删除 {name}。请重试。",
    description: "Toast when a delete request fails",
  },
  // --- Create form ---
  "keyvalue.createButton": {
    message: "新建 Key Value",
    description: "Button that navigates to the create-Key-Value page",
  },
  "keyvalue.createTitle": {
    message: "新建 Key Value",
    description: "Create-Key-Value page title",
  },
  "keyvalue.createDescription": {
    message: "创建一个托管的 Valkey（兼容 Redis）实例。",
    description: "Create-Key-Value page description",
  },
  "keyvalue.fieldName": {
    message: "名称",
    description: "Create-Key-Value form field label (store name)",
  },
  "keyvalue.fieldNamePlaceholder": {
    message: "example-key-value-name",
    description: "Create-Key-Value name input placeholder",
  },
  "keyvalue.fieldNameError": {
    message: "请输入最多 100 个字符的名称，不能包含换行或控制字符。",
    description: "Create-Key-Value name validation message",
  },
  "keyvalue.fieldPlan": {
    message: "计算套餐",
    description: "Create-Key-Value form field label (plan / tier)",
  },
  "keyvalue.fieldMaxmemoryPolicy": {
    message: "内存淘汰策略",
    description: "Create-Key-Value form field label (eviction policy)",
  },
  "keyvalue.fieldMaxmemoryRecommended": {
    message: "（缓存推荐）",
    description:
      "Suffix on the recommended maxmemory policy option (allkeys-lru)",
  },
  "keyvalue.fieldMaxmemoryPolicyHint": {
    message: "当存储达到内存上限时如何淘汰键。",
    description: "Create-Key-Value maxmemory policy helper text",
  },
  "keyvalue.fieldPersistenceMode": {
    message: "持久化模式",
    description: "Create-Key-Value form field label (persistence)",
  },
  "keyvalue.fieldPersistenceModeHint": {
    message: "如何将数据持久化到磁盘，以便在重启后保留。",
    description: "Create-Key-Value persistence mode helper text",
  },
  "keyvalue.persistenceJournalSnapshot": {
    message: "日志 + 快照",
    description: "Persistence mode option: AOF journal plus RDB snapshots",
  },
  "keyvalue.persistenceSnapshot": {
    message: "仅快照",
    description: "Persistence mode option: RDB snapshots only",
  },
  "keyvalue.persistenceOff": {
    message: "关闭",
    description: "Persistence mode option: no persistence",
  },
  "keyvalue.fieldPublic": {
    message: "公网访问",
    description: "Create-Key-Value form field label (external endpoint toggle)",
  },
  "keyvalue.fieldPublicHint": {
    message: "允许通过 TLS 从你的私有网络外部连接。",
    description: "Create-Key-Value public toggle helper text",
  },
  "keyvalue.createCancel": {
    message: "取消",
    description: "Create-Key-Value page cancel button",
  },
  "keyvalue.createSubmit": {
    message: "创建 Key Value 实例",
    description: "Create-Key-Value page submit button",
  },
  "keyvalue.createSuccess": {
    message: "正在创建 {name}…",
    description:
      "Toast after a create request is accepted (provisioning is async)",
  },
  "keyvalue.createError": {
    message: "无法创建 {name}。请重试。",
    description: "Toast when a create request fails",
  },
  "keyvalue.capLimitTitle": {
    message: "已达到 Key Value 上限",
    description:
      "Alert title when the workspace's KV creation cap is hit (w7/m9)",
  },
  "keyvalue.capLimitUpgrade": {
    message: "升级套餐",
    description: "Upgrade CTA button inside the KV cap-limit Alert (w7/m9)",
  },
  // --- Detail metadata ---
  "keyvalue.metaTitle": {
    message: "详情",
    description: "Key Value detail metadata card title",
  },
  "keyvalue.metaId": {
    message: "ID",
    description: "Key Value detail metadata row label (immutable red- id)",
  },
  "keyvalue.metaStatus": {
    message: "状态",
    description: "Key Value detail metadata row label",
  },
  "keyvalue.metaPlan": {
    message: "计算套餐",
    description: "Key Value detail metadata row label",
  },
  "keyvalue.metaConnectionLimit": {
    message: "连接数上限",
    description:
      "Key Value detail Details card row label: the plan's client connection limit, as Render's Key Value Instance card shows it",
  },
  "keyvalue.metaVersion": {
    message: "版本",
    description: "Key Value detail metadata row label",
  },
  "keyvalue.metaPublic": {
    message: "公网访问",
    description: "Key Value detail metadata row label (external endpoint)",
  },
  "keyvalue.metaExternalHost": {
    message: "外部主机",
    description: "Key Value detail metadata row label (SNI hostname)",
  },
  "keyvalue.metaRegion": {
    message: "区域",
    description: "Key Value detail metadata row label (platform placement)",
  },
  "keyvalue.metaCreated": {
    message: "创建时间",
    description: "Key Value detail metadata row label (relative age)",
  },
  "keyvalue.yes": {
    message: "是",
    description: "Metadata value for a true boolean field",
  },
  "keyvalue.publicPending": {
    message: "是（外部端点开启中：证书签发中）",
    description:
      "Details value for Public access while the store's certificate is pending, so it does not read as reachable (w4/m357)",
  },
  "keyvalue.publicFailed": {
    message: "是（暂不可访问：证书签发失败）",
    description:
      "Details value for Public access when the store's certificate failed to issue (w4/m357)",
  },
  "keyvalue.no": {
    message: "否",
    description: "Metadata value for a false boolean field",
  },
  // --- Connection info panel ---
  "keyvalue.connTitle": {
    message: "连接",
    description: "Connection-info panel card title",
  },
  "keyvalue.connDescription": {
    message:
      "该 Key Value 的连接字符串。仅在你请求时才会显示——绝不会自动展示。",
    description: "Connection-info panel card description",
  },
  "keyvalue.internalAuthOff": {
    message: "内部连接无需密码。",
    description: "Connections panel: internal auth off",
  },
  "keyvalue.internalAuthOn": {
    message: "内部连接需要密码。",
    description: "Connections panel: internal auth on",
  },
  "keyvalue.internalAuthEnable": {
    message: "启用内部认证",
    description: "Button and confirm label (Render's wording)",
  },
  "keyvalue.internalAuthConfirmTitle": {
    message: "启用内部认证？",
    description: "Confirm dialog title",
  },
  "keyvalue.internalAuthConfirmBody": {
    message:
      "之后所有内部连接都需要密码。使用无认证 URL 的现有连接会断开，关联的服务在下次部署时改用新 URL；请把它们改为连接信息中显示的 URL。此操作无法撤销。",
    description: "Confirm dialog body",
  },
  "keyvalue.internalAuthEnabled": {
    message: "已为 {name} 启用内部认证。",
    description: "Toast after enabling",
  },
  "keyvalue.internalAuthError": {
    message: "无法启用内部认证，请重试。",
    description: "Toast when enabling fails",
  },
  "keyvalue.connReveal": {
    message: "显示连接信息",
    description: "Button that fetches the connection info on demand",
  },
  "keyvalue.connHide": {
    message: "隐藏连接信息",
    description: "Button that clears the revealed connection info",
  },
  "keyvalue.connInternal": {
    message: "内部 Key Value URL",
    description: "Connection-info field label (in-cluster redis:// URL)",
  },
  "keyvalue.connExternal": {
    message: "外部 Key Value URL",
    description: "Connection-info field label (public rediss:// URL)",
  },
  "keyvalue.connExternalPending": {
    message:
      "正在开启外部访问：正在签发公共受信任证书（通常需要几分钟）。存储开始接受 TLS 连接后，外部 URL 和 CLI 命令即可连接；在此之前只能从你的服务通过内部 URL 访问。可隐藏后重新显示以刷新。",
    description:
      "Shown under the external URL while a public store's TLS listener is still opening (w9/m521)",
  },
  "keyvalue.connExternalFailed": {
    message:
      "外部 URL 和 CLI 命令暂时无法连接：此存储的公共受信任证书签发失败，bex 会自动重试。成功之前只能从你的服务通过内部 URL 访问。",
    description:
      "Shown under the external URL when a public store's certificate failed to issue (w4/m357, w9/m521)",
  },
  "keyvalue.connExternalUnavailable": {
    message: "未公开。在「网络」中添加入站 IP 规则即可启用外部访问。",
    description:
      "Shown instead of the external URL and the CLI command when the store isn't public (w9/134)",
  },
  "keyvalue.connCli": {
    message: "Valkey CLI 命令",
    description:
      "Connection-info field label (ready-to-run valkey-cli command)",
  },
  "keyvalue.connErrorTitle": {
    message: "无法加载连接信息",
    description: "Connection-info panel error title",
  },
  "keyvalue.connErrorBody": {
    message: "该存储可能仍在创建中，或者你没有查看其凭据的权限。",
    description: "Connection-info panel error body",
  },
  "keyvalue.copied": {
    message: "已复制到剪贴板",
    description: "Toast after copying a connection field",
  },
  "keyvalue.copyError": {
    message: "无法复制到剪贴板",
    description: "Toast when clipboard copy fails",
  },
  // --- Suspend / resume ---
  "keyvalue.dangerDelete": {
    message: "删除 Key Value 实例",
    description: "Discoverable delete action at the bottom of Key Value Info",
  },
  "keyvalue.actionSuspend": {
    message: "暂停 Key Value 实例",
    description: "Suspend action button label",
  },
  "keyvalue.actionResume": {
    message: "恢复 Key Value 实例",
    description: "Resume action button label",
  },
  "keyvalue.confirmSuspendTitle": {
    message: "暂停 Key Value 实例",
    description: "Suspend-confirmation dialog title",
  },
  "keyvalue.confirmSuspendBody": {
    message: "确定要暂停此 Key Value 实例吗？",
    description: "Suspend-confirmation dialog description",
  },
  "keyvalue.confirmSuspendDetail": {
    message:
      "请确认你要暂停 {name}。所有活动连接都将断开，你可以随时恢复。数据保留取决于持久化模式：关闭时会丢失所有数据；仅快照保留截至最近一次快照的数据；日志 + 快照保留约截至最后一秒的写入。",
    description: "Suspend-confirmation consequences and named instance",
  },
  "keyvalue.confirmSuspendPrompt": {
    message: "在下方输入 {phrase} 以确认。",
    description:
      "Body prompt naming Render's exact Key Value suspend phrase (rendered bold by SudoCommandField)",
  },
  "keyvalue.confirmCancel": {
    message: "取消",
    description: "Suspend-confirmation dialog cancel button",
  },
  "keyvalue.toastSuspendSuccess": {
    message: "正在暂停 {name}…",
    description: "Toast after a suspend request is accepted",
  },
  "keyvalue.toastSuspendError": {
    message: "无法暂停 {name}。请重试。",
    description: "Toast when a suspend request fails",
  },
  "keyvalue.toastResumeSuccess": {
    message: "正在恢复 {name}…",
    description: "Toast after a resume request is accepted",
  },
  "keyvalue.toastResumeError": {
    message: "无法恢复 {name}。请重试。",
    description: "Toast when a resume request fails",
  },
  // --- Plan section (m16) ---
  "keyvalue.planTitle": {
    message: "计算套餐",
    description: "Key Value detail plan-picker card title",
  },
  "keyvalue.planDescription": {
    message:
      "可升级到更大的计算套餐；Key Value 实例无法降到更小的规格。更改会重启存储，期间约一到两分钟不可用。数据是否保留取决于持久化模式；持久化为“关闭”的存储会丢失所有键。",
    description: "Key Value detail plan-picker card description",
  },
  "keyvalue.planDowngradeUnavailable": {
    message:
      "Key Value 实例无法降到更小的计算套餐。请用该规格新建一个实例，再把数据迁移过去。",
    description:
      "Tooltip on a disabled plan card smaller than the store's current plan: Render does not downgrade a Key Value instance (w8/249)",
  },
  "keyvalue.planPausedReason": {
    message:
      "Key Value 实例规格“{name}”暂不可用，请选择 {largest} 或更小的规格。",
    description:
      "A paused Key Value plan's tooltip and screen-reader reason, composed in the dashboard's language; matches bex-api's English unavailableReason (w4/552)",
  },
  "keyvalue.planPickerSave": {
    message: "保存",
    description: "Key Value plan-picker save button",
  },
  "keyvalue.planPickerCancel": {
    message: "取消",
    description: "Key Value plan-picker cancel / reset button",
  },
  "keyvalue.reviewComputeLead": {
    message: "检查你选择的计算。",
    description:
      "Key Value plan review: the lead of a compute plan change's review (Render's copy)",
  },
  "keyvalue.reviewUnavailable": {
    message: "更新期间，你的 Key Value 实例将不可用。",
    description:
      "Key Value plan review warning: the store restarts to apply the plan (Render's copy); the data-loss sentence follows it when persistence is Off",
  },
  "keyvalue.freePlanNote": {
    message:
      "免费实例没有持久化磁盘支持。实例每次重启，其所有数据都会丢失。每个工作区只能有一个处于活动状态的免费 Key Value 实例。",
    description:
      "Render's Free Key Value plan note (render.com/docs/free), under the plan list where Free is the plan: the create page with Free chosen, an in-memory Free store's Compute section (w4/m726)",
  },
  "keyvalue.reviewFreeDataLoss": {
    message: "免费实例没有持久化，因此所有现有数据都将被删除。",
    description:
      "Key Value plan review: Render's data-loss sentence after the unavailable warning when an in-memory Free store upgrades (w4/m726)",
  },
  "keyvalue.persistenceFreeHint": {
    message: "免费实例没有持久化磁盘，因此持久化处于关闭状态。",
    description:
      "Key Value persistence helper text where Free locks persistence at Off: the create page with Free chosen, an in-memory Free store's Persistence Mode card (w4/m726)",
  },
  "keyvalue.reviewUpgradeCompute": {
    message: "升级计算",
    description:
      "Key Value plan review: the button that applies a plan change (Render's copy; Key Value plans only go up)",
  },
  "keyvalue.restartConfirmDataLoss": {
    message: "持久化为“关闭”，重启会删除 {name} 中的所有键，且无法撤销。",
    description:
      "Restart confirm (plan change): a Persistence Off store loses all data on the restart (w4/m263)",
  },
  "keyvalue.restartConfirmDataLossUnknown": {
    message:
      "无法确认此存储的持久化模式。若持久化为“关闭”，重启会删除 {name} 中的所有键，且无法撤销。",
    description:
      "Restart confirm when the persistence mode could not be read: the typed phrase is still required",
  },
  "keyvalue.planPickerSuccess": {
    message: "正在更新规格至 {name}……",
    description: "Toast after a plan update is accepted",
  },
  "keyvalue.planPickerError": {
    message: "无法更新规格，请重试。",
    description: "Toast when a plan update fails",
  },
  // --- Maxmemory (eviction) policy section (w7/007) ---
  "keyvalue.maxmemoryTitle": {
    message: "内存淘汰策略",
    description: "Key Value detail eviction-policy card title",
  },
  "keyvalue.maxmemoryDescription": {
    message:
      "更改存储达到内存上限后淘汰键的方式。新策略会直接应用到运行中的存储，无需重启。",
    description: "Key Value detail eviction-policy card description",
  },
  "keyvalue.maxmemoryLabel": {
    message: "内存淘汰策略",
    description: "Accessible label for the eviction-policy select",
  },
  "keyvalue.maxmemoryEdit": {
    message: "编辑内存淘汰策略",
    description:
      "Accessible label for the maxmemory-policy edit-in-place pencil",
  },
  "keyvalue.maxmemorySuccess": {
    message: "正在将内存淘汰策略更新为 {policy}……",
    description: "Toast after an eviction-policy update is accepted",
  },
  "keyvalue.maxmemoryError": {
    message: "无法更新内存淘汰策略，请重试。",
    description: "Toast when an eviction-policy update fails",
  },
  // --- Persistence mode section (w4/066) ---
  "keyvalue.persistenceTitle": {
    message: "持久化模式",
    description: "Key Value detail persistence-mode card title",
  },
  "keyvalue.persistenceDescription": {
    message:
      "更改模式会重启存储，数据准备期间连接会中断。在“日志 + 快照”和“仅快照”之间切换会保留数据。切换到或从“关闭”模式切换会丢弃所有数据。",
    description: "Key Value detail persistence-mode card description",
  },
  "keyvalue.persistenceLabel": {
    message: "持久化模式",
    description: "Accessible label for the persistence-mode select",
  },
  "keyvalue.persistenceEdit": {
    message: "编辑持久化模式",
    description:
      "Accessible label for the persistence-mode edit-in-place pencil",
  },
  "keyvalue.persistenceSuccess": {
    message: "正在将持久化模式更新为 {mode}……",
    description: "Toast after a persistence-mode update is accepted",
  },
  "keyvalue.persistenceConfirmTitle": {
    message: "删除所有数据并更改持久化模式？",
    description: "Destructive persistence-mode confirmation title",
  },
  "keyvalue.persistenceConfirmDescription": {
    message:
      "切换到“关闭”或从“关闭”切换到其他模式会删除 {name} 中的所有数据并重启存储。此操作无法撤销。",
    description: "Destructive persistence-mode confirmation description",
  },
  "keyvalue.persistenceConfirmAction": {
    message: "删除数据并更改模式",
    description: "Destructive persistence-mode confirmation action",
  },
  "keyvalue.persistenceError": {
    message: "无法更新持久化模式，请重试。",
    description: "Toast when a persistence-mode update fails",
  },
  // --- Networking (external-endpoint IP allowlist) ---
  "keyvalue.networkingTitle": {
    message: "网络",
    description: "Detail-page Networking card title (IP allowlist)",
  },
  "keyvalue.networkingDescription": {
    message: "限制可访问外部端点的来源 IP。",
    description: "Networking card subtitle",
  },
  "keyvalue.networkingHint": {
    message:
      "保存 CIDR 规则后，匹配的来源 IP 可从外部连接。保存空列表将禁止外部连接。内部访问不受影响。",
    description: "Networking IP allowlist helper text",
  },
  "keyvalue.networkingHintRestart": {
    message:
      "保存 CIDR 规则后，匹配的来源 IP 可从外部连接。此存储从未开启过外部访问，首次保存会重启它，连接最多中断一分钟。保存空列表将禁止外部连接。",
    description:
      "Networking IP allowlist helper text when enabling external access restarts the store (its first enable)",
  },
  "keyvalue.networkingRestartConfirmTitle": {
    message: "删除所有数据并开启外部访问？",
    description:
      "Confirmation title when a first external-access enable restarts a persistence-Off store",
  },
  "keyvalue.networkingRestartConfirmDescription": {
    message:
      "开启外部访问会首次重启 {name}。它的持久化模式为关闭，重启将删除所有数据。此操作无法撤销。",
    description:
      "Confirmation description when a first external-access enable restarts a persistence-Off store",
  },
  "keyvalue.networkingRestartConfirmAction": {
    message: "删除数据并保存规则",
    description:
      "Confirmation action when a first external-access enable restarts a persistence-Off store",
  },
  "keyvalue.networkingInternalOnly": {
    message: "外部连接已禁用。保存一条或多条 IP 规则可启用外部访问。",
    description: "External access is disabled; saving rules enables it",
  },
  "keyvalue.networkingEmpty": {
    message: "暂无 IP 规则。保存空列表将禁止外部连接。",
    description: "Empty datastore allowlist draft and the effect of saving it",
  },
  "keyvalue.networkingAdd": {
    message: "添加",
    description: "Networking button to add a CIDR to the draft allowlist",
  },
  "keyvalue.networkingEntryDescription": {
    message: "描述（可选）",
    description:
      "Placeholder for the optional per-entry allowlist description input",
  },
  "keyvalue.networkingCIDR": {
    message: "新 CIDR 网段",
    description: "Accessible label for the add-row CIDR input",
  },
  "keyvalue.networkingCIDRRule": {
    message: "规则 {number} 的 CIDR 网段",
    description: "Accessible label for an existing allowlist CIDR row",
  },
  "keyvalue.networkingDescriptionLabel": {
    message: "新规则描述",
    description: "Accessible label for the add-row description input",
  },
  "keyvalue.networkingDescriptionRule": {
    message: "规则 {number} 的描述",
    description: "Accessible label for an existing allowlist description row",
  },
  "keyvalue.networkingRemove": {
    message: "移除 {cidr}",
    description: "Accessible label to remove a CIDR chip",
  },
  "keyvalue.networkingMoveUp": {
    message: "上移 {cidr}",
    description: "Accessible label to move an allowlist entry earlier",
  },
  "keyvalue.networkingMoveDown": {
    message: "下移 {cidr}",
    description: "Accessible label to move an allowlist entry later",
  },
  "keyvalue.networkingInvalid": {
    message: "请输入唯一且有效的 IPv4 或 IPv6 CIDR。",
    description: "Validation error for Key Value allowlist entries",
  },
  "keyvalue.networkingSave": {
    message: "保存允许列表",
    description: "Networking button to persist the allowlist",
  },
  "keyvalue.networkingSaved": {
    message: "允许列表已更新。",
    description: "Toast after saving the IP allowlist",
  },
  "keyvalue.networkingError": {
    message: "无法保存允许列表，请重试。",
    description: "Toast when saving the allowlist fails",
  },
  // --- Name row (rename control; edit-in-place w5/m55) ---
  "keyvalue.nameEdit": {
    message: "编辑 Key Value 名称",
    description: "Accessible label for the Key Value name edit-in-place pencil",
  },
  "keyvalue.nameDescription": {
    message: "更改显示名称。Key Value ID 和所有连接信息保持不变。",
    description: "Key Value detail rename row description",
  },
  "keyvalue.nameSuccess": {
    message: "Key Value 存储已重命名为 {name}。",
    description: "Toast after a Key Value rename succeeds",
  },
  "keyvalue.nameError": {
    message: "无法重命名 Key Value 存储，请重试。",
    description: "Toast when a Key Value rename fails unexpectedly",
  },
  "keyvalue.nameConflict": {
    message: "此工作区中已存在同名的 Key Value 存储。",
    description: "Toast when a Key Value rename collides with another name",
  },
  "keyvalue.nameInvalid": {
    message: "请输入最多 100 个字符的名称，不能包含换行或控制字符。",
    description: "Key Value rename validation message",
  },
  // --- Sidebar and page headings (w3/m649) ---
  "keyvalue.navInfo": {
    message: "信息",
    description:
      "Key Value sidebar entry and page heading: the instance's Info page (general details, plan, connections, networking)",
  },
  "keyvalue.navLogs": {
    message: "日志",
    description:
      "Key Value sidebar entry and page heading: the instance's Logs page",
  },
  "keyvalue.navMetrics": {
    message: "指标",
    description:
      "Key Value sidebar entry and page heading: the instance's Metrics page",
  },
  // --- Logs viewer ---
  "keyvalue.logsRangeLabel": {
    message: "时间范围",
    description: "Accessible label for the log time-range select",
  },
  "keyvalue.logsAllInstances": {
    message: "所有实例",
    description: "Default option in the instance filter (no filter applied)",
  },
  "keyvalue.logsSearchPlaceholder": {
    message: "搜索日志…",
    description: "Placeholder for the log text-search input",
  },
  "keyvalue.logsLoading": {
    message: "加载日志中…",
    description: "Loading state message while fetching logs",
  },
  "keyvalue.logsEmptyTitle": {
    message: "暂无日志",
    description: "Empty state title when no log lines are returned",
  },
  "keyvalue.logsEmptyBody": {
    message:
      "此时间范围内没有日志。Valkey 会记录键空间事件、慢查询和启动消息。",
    description: "Empty state body when no log lines and no filters active",
  },
  "keyvalue.logsUnavailableTitle": {
    message: "日志不可用",
    description: "Empty state title when the logs source is not configured",
  },
  "keyvalue.logsUnavailableBody": {
    message: "平台日志源未配置。请联系平台管理员启用 BEX_LOKI_URL。",
    description: "Empty state body when BEX_LOKI_URL is not set",
  },
  "keyvalue.logsUnauthorizedTitle": {
    message: "访问被拒绝",
    description: "Empty state title when the caller lacks can_view_logs",
  },
  "keyvalue.logsUnauthorizedBody": {
    message: "你没有权限查看此 Key Value 存储的日志。",
    description: "Empty state body for a 403 on the logs query",
  },
  "keyvalue.fieldNameDescription": {
    message: "Key Value 实例的唯一名称。",
    description: "Create-Key-Value Name row description",
  },
  "keyvalue.fieldPlanDescription": {
    message: "决定实例可用的内存和连接数上限。",
    description:
      "Create-Key-Value plan row description (Render: the plan determines RAM and connection limit)",
  },
  "keyvalue.connectInternalTitle": {
    message: "内部 Redis URL",
    description:
      "Header Connect menu, Internal tab: the private-network URL's title (Render's copy, which names Key Value by its type name Redis, w3/m675)",
  },
  "keyvalue.connectExternalTitle": {
    message: "外部 Redis URL",
    description:
      "Header Connect menu, External tab: the public URL's title (Render's copy, w3/m675)",
  },
  "keyvalue.connectCliTitle": {
    message: "Redis CLI 命令",
    description:
      "Header Connect menu, External tab: the `bex kv-cli <id>` command's title (Render's copy, w3/m675)",
  },
};

export default zhKeyValue;

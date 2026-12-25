const zhEnvironments: Record<string, string> = {
  "environments.heading": "环境",
  "environments.selectorLabel": "所选环境",
  "environments.newButton": "新建环境",
  "environments.emptyBody":
    "暂无环境。创建一个环境（如预发布或生产）以分组此项目的资源。",
  "environments.errorBody": "加载环境时出错，请稍后重试。",
  "environments.refreshErrorBody": "无法刷新环境，正在显示上次加载的数据。",
  "environments.resourceCount_other": "{count} 项资源",
  "environments.moreActions": "更多操作",
  "environments.cardEmpty": "此环境暂无资源。",
  "environments.createTitle": "新建环境",
  "environments.createDescription":
    "以名称（如预发布或生产）分组此项目的部分资源。",
  "environments.fieldName": "名称",
  "environments.fieldNamePlaceholder": "staging",
  "environments.cancel": "取消",
  "environments.createSubmit": "创建环境",
  "environments.createSuccess": "已创建环境“{name}”。",
  "environments.createRefreshFailed":
    "环境“{name}”已创建，但列表刷新失败。请重试或重新加载以查看。",
  "environments.createError": "创建环境“{name}”失败。",
  "environments.deleteSuccess": "已成功删除环境 {name}。",
  "environments.deleteRefreshFailed":
    "环境“{name}”已删除，但列表刷新失败。请重试或重新加载以更新。",
  "environments.moveServicesTitle": "移入服务",
  "environments.moveServicesDescription":
    "将以下服务移入我的 {environment} 环境。",
  "environments.moveServicesLabel": "服务",
  "environments.moveServicesSearch": "搜索要移动的服务…",
  "environments.moveServicesUngroupedHeading": "未分组的服务",
  "environments.moveServicesFrom": "来自 {project} / {environment}",
  "environments.moveServicesUngrouped": "未分组",
  "environments.moveServicesNone": "没有可用的服务",
  "environments.moveServicesNoMatch": "没有与“{query}”匹配的服务",
  "environments.moveServicesRemove": "移除 {name}",
  "environments.moveServicesUnavailable": "部分资源加载失败，暂时无法移动。",
  "environments.moveServicesSubmit": "移入服务",
  "environments.moveServicesSubmitCount_other": "移入 {count} 个服务",
  "environments.moveErrorTitle": "出错了。",
  "environments.moveError": "错误：{message}",
  "environments.moveRefused": "{name}：{reason}",
  "environments.moveFailed_other": "无法移动服务。抱歉，请稍后重试！",
  "environments.moveNeedsAdmin": "只有管理员可以将其移出 {environment}。",
  "environments.moveRefreshFailed":
    "无法刷新服务当前所在的位置。请重试或重新加载页面，然后再移动它们。",
  "environments.movedServiceInto":
    "已将 {name} 移入 {project} 的 {environment} 环境。",
  "environments.movedServicesInto_other":
    "已将 {count} 个服务移入 {project} 的 {environment} 环境。",
  "environments.movedServiceOut": "已将 {name} 移出 {project}。",
  "environments.movedServicesOut_other": "已将 {count} 个服务移出 {project}。",
  "environments.settingsAction": "所有设置",
  "environments.protectedBadge": "受保护",
  "environments.ipAllowListLabel": "入站 IP 限制",
  "environments.ipAllowListHint":
    "只有列出的 CIDR 网段才能访问该环境的公开服务、静态站点和数据存储。来源还必须通过每个资源自身的 IP 规则。",
  "environments.ipAllowListOpen":
    "没有规则 — 该环境的公开成员将拒绝所有流量。添加 0.0.0.0/0 和 ::/0 可允许全部来源。",
  "environments.ipAllowListRemove": "移除 {cidr}",
  "environments.ipAllowListRuleCIDR": "规则 {number} 的 CIDR 网段",
  "environments.ipAllowListRuleDescription": "规则 {number} 的描述",
  "environments.ipAllowListNewCIDR": "新 CIDR 网段",
  "environments.ipAllowListNewDescription": "新规则描述",
  "environments.ipAllowListDescriptionPlaceholder": "描述（可选）",
  "environments.ipAllowListScalePlanOnly":
    "环境的入站 IP 规则需要 Scale 或更高套餐。已设置的规则继续生效，可以重置。",
  "environments.ipAllowListResetAllowAll": "重置为允许全部",
  "environments.ipAllowListInvalid": "请输入唯一且有效的 IPv4 或 IPv6 CIDR。",
  "environments.ipAllowListAdd": "添加来源",
  "environments.resourceCountLoading": "正在统计…",
  "environments.resourceCountUnknown": "数量不可用",
  "environments.resourcesUnavailable":
    "部分资源加载失败，此环境的内容可能不完整或已过期。",
  "environments.resourcesLoading": "正在加载资源…",
  "environments.assignmentTitle": "项目",
  "environments.assignmentProject": "项目",
  "environments.assignmentProjectNone": "无项目",
  "environments.assignmentEnvironment": "环境",
  "environments.assignmentEnvironmentNone": "无环境",
  "environments.assignmentSelectedLoading": "加载中…",
  "environments.assignmentSelectedUnavailable": "已选择（名称不可用）",
  "environments.assignmentReadError":
    "项目或环境加载失败。请重试；你已做的选择会保留。",
  "environments.assignmentHint":
    "创建资源时，选择项目只会筛选其环境列表。选择一个环境，资源才会加入该环境所属的项目。保持“无环境”会在所有项目之外创建资源。如果项目还没有环境，请先在项目页面创建一个。",
  "environments.protectedPlacementAdminOnly":
    "只有管理员可以在受保护的环境中创建资源，或将资源移入或移出该环境。",
  "environments.moveLinkedEnvGroups":
    "无法移动关联了环境组的服务。请考虑改为创建一个新服务。",
  "environments.envGroupMoveLinkedServices":
    "该环境组在此环境中有关联的服务，因此无法移动。请考虑改为将环境组克隆到目标环境中。",
  "environments.protectedOptionAdminOnly": "{environment}（仅限管理员）",
  "environments.assignmentDescription": "创建后将其加入一个项目和环境。",
  "environments.assignmentNoEnvironments":
    "此项目还没有环境。请先在项目页面创建一个环境。",
  "environments.assignmentPickEnvironment":
    "选择一个环境才能将资源加入此项目；若选择“无环境”，资源将创建在所有项目之外。",
  "environments.assignmentEnvironmentPickProject": "请先选择项目",
  "environments.protectedDescription": "受保护的环境",
  "environments.emptyTitle": "{name} 为空",
  "environments.emptyBodyCreate": "新建一个服务，开始使用你的环境。",
  "environments.emptyBodyCreateOrMove":
    "新建一个服务，或移入一个已有服务，开始使用你的环境。",
  "environments.createNewService": "新建服务",
  "environments.moveExistingServices": "移入已有服务",
  "environments.noEnvGroups": "此环境没有环境组。",
  "environments.settingsPageTitle": "环境设置",
  "environments.settingsNavigation": "环境设置区块",
  "environments.settingsEdit": "编辑",
  "environments.settingsCardSave": "保存",
  "environments.settingsUpdateError": "更新环境时出错，请重试。",
  "environments.nameCardTitle": "名称",
  "environments.nameCardDescription": "环境的唯一名称",
  "environments.nameFieldLabel": "环境名称",
  "environments.nameRequired": "环境名称为必填项",
  "environments.nameInUse": "此项目中的另一个环境已使用该名称",
  "environments.permissionsCardTitle": "权限",
  "environments.permissionsDefaultBody":
    "默认情况下，所有团队成员都可以删除和暂停资源、移动服务以及管理数据库网络。",
  "environments.permissionsProtectedBody":
    "如果标记为{protectedEnvironment}，则只有管理员可以删除和暂停资源、移动服务以及管理数据库网络。",
  "environments.permissionsProtectedLink": "受保护环境",
  "environments.permissionsLegend": "环境权限",
  "environments.permissionsDefault": "默认",
  "environments.permissionsDefaultHint": "适用于预发布和开发",
  "environments.permissionsProtected": "受保护",
  "environments.permissionsProtectedHint": "最适合生产环境",
  "environments.removeRestrictionsTitle": "解除限制",
  "environments.removeProtectionBody":
    "解除 {name} 环境的限制后，所有团队成员都将可以执行破坏性操作。确定要这样做吗？",
  "environments.removeRestrictionsConfirm": "是，解除限制",
  "environments.connectionsNavLabel": "连接",
  "environments.connectionsCardTitle": "跨环境连接",
  "environments.connectionsBody":
    "阻止私有网络流量跨越环境边界，同时允许此环境内服务之间的流量。",
  "environments.connectionsBodyOutside":
    "此环境中的服务将无法与环境之外的 bex 服务通信。",
  "environments.connectionsLegend": "跨环境连接",
  "environments.connectionsAllowed": "允许",
  "environments.connectionsAllowedHint": "新环境的默认设置",
  "environments.connectionsBlocked": "阻止",
  "environments.connectionsBlockedHint": "推荐用于生产环境",
  "environments.connectionsPaywall": "升级到 {plan} 套餐即可阻止跨环境连接。",
  "environments.permissionsPaywall":
    "受保护环境和团队协作在 {plan} 套餐中提供。",
  "environments.upgrade": "升级",
  "environments.isolateTitle": "限制连接",
  "environments.isolateDescription": "确认要隔离 {environment} 的连接",
  "environments.isolateRestrictBody":
    "阻止此环境与其外部的 bex 服务之间的私有网络流量。这可能会中断依赖跨边界流量的服务。",
  "environments.isolateRestrictRestart":
    "已打开的现有网络连接不受影响。重启此环境中的服务，以确保关闭所有现有连接。",
  "environments.isolateRemoveBody":
    "此环境与其外部的 bex 服务之间的私有网络流量将不再被阻止。",
  "environments.isolateQuestion": "确定要这样做吗？",
  "environments.isolationBlockedToast": "已阻止 {name} 的跨环境连接。",
  "environments.isolationAllowedToast": "已允许 {name} 的跨环境连接。",
  "environments.menuBlockConnections": "阻止跨环境连接",
  "environments.menuBlockConnectionsHint": "阻止私有网络流量跨越环境边界。",
  "environments.menuUpgradeToUnlock": "{upgrade}即可解锁此功能",
  "environments.envGroupsCardTitle": "环境组",
  "environments.envGroupsNew": "新建环境组",
  "environments.envGroupsSearch": "搜索环境组",
  "environments.envGroupsNone": "未找到环境组",
  "environments.networkingCardTitle": "网络",
  "environments.ipAllowListMoveUp": "上移 {cidr}",
  "environments.ipAllowListMoveDown": "下移 {cidr}",
  "environments.ipAllowListAllowsAll": "对所有源 IP 开放",
  "environments.ipAllowListSaved": "已保存 {name} 的入站 IP 规则。",
  "environments.deleteCardTitle": "删除环境",
  "environments.deleteCardDescription":
    "此环境（包括其中的服务）将被永久删除。此操作无法撤销。",
  "environments.deleteLastEnvironment":
    "项目至少需要一个环境，因此无法删除此环境。可以考虑改为删除{project}。",
  "environments.deleteLastEnvironmentProject": "项目",
  "environments.deleteButton": "删除环境",
  "environments.deleteDialogBody":
    "此环境及其所有服务将被永久删除。如需保留某些服务，请先将它们移出此环境。",
  "environments.deleteDialogEnvGroupsKept":
    "其环境组会保留但变为未分配：不再属于此环境或项目，仍可在“环境组”中找到。",
  "environments.deleteFailed": "无法删除环境，请稍后重试。抱歉！",
  "environments.deleteLastEnvironmentRefused":
    "无法删除项目中的最后一个环境。你仍然可以删除整个项目。",
  "environments.deleteDefaultSandboxGroupRefused":
    "此环境包含默认沙箱组。请先将另一个组设为默认组。",
  "environments.deleteCardDenied": "环境删除",
  "environments.protectedDeleteAdminOnly":
    "只有管理员可以删除受保护的环境，或启用了网络隔离或入站 IP 规则的环境。",
  "environments.newMenuTrigger": "新建",
  "environments.newMenuCreateNew": "新建",
  "environments.newMenuEnvGroup": "环境组",
  "environments.serviceLimitTitle": "升级到 Pro 套餐，创建更多服务",
  "environments.serviceLimitBody":
    "升级即可创建无限个服务，并使用 Pro 套餐的全部功能。",
  "environments.noEnvGroupsBody":
    "环境组是一组环境变量和机密文件，可在 {name} 中的多个服务之间共享。",
  "environments.chooserTitle": "新建{type}",
  "environments.chooserTypeService": "服务",
  "environments.chooserDescription": "选择要创建的服务类型",
  "environments.chooserPageTitle": "添加新服务",
  "environments.chooserCard.static_site.title": "静态站点",
  "environments.chooserCard.static_site.description":
    "通过全球 CDN 分发的静态内容。适合前端、博客和内容站点。",
  "environments.chooserCard.web_service.title": "Web 服务",
  "environments.chooserCard.web_service.description":
    "动态 Web 应用。适合全栈应用、API 服务器和移动后端。",
  "environments.chooserCard.private_service.title": "私有服务",
  "environments.chooserCard.private_service.description":
    "托管在私有网络中的 Web 应用，只能从你的其他 bex 服务访问。",
  "environments.chooserCard.background_worker.title": "后台工作进程",
  "environments.chooserCard.background_worker.description":
    "长期运行的服务，处理异步任务，任务通常来自任务队列。",
  "environments.chooserCard.background_worker.link": "新建工作进程",
  "environments.chooserCard.background_worker.type": "工作进程",
  "environments.chooserCard.cron_job.title": "定时任务",
  "environments.chooserCard.cron_job.description": "按周期计划运行的短时任务。",
  "environments.chooserCard.postgres.title": "Postgres",
  "environments.chooserCard.postgres.description":
    "关系型数据存储。支持时间点恢复、只读副本和高可用。",
  "environments.chooserCard.keyvalue.title": "Key Value",
  "environments.chooserCard.keyvalue.description":
    "托管的 Redis® 兼容存储。适合用作共享缓存、消息代理或任务队列。",
  "environments.chooserCard.keyvalue.link": "新建 Key Value 实例",
  "environments.chooserCard.keyvalue.type": "Key Value 实例",
  "environments.chooserCard.sandbox-group.title": "沙箱组",
  "environments.chooserCard.sandbox-group.description":
    "用于运行不受信任代码的隔离式临时计算环境。",
  "environments.movedServiceUngrouped": "已将 {name} 移至未分组。",
  "environments.movedServicesUngrouped_other":
    "已将 {count} 个服务移至未分组。",
  "environments.movedServiceIntoNewProject":
    "已将 {name} 移入新项目 {project}。",
  "environments.movedServicesIntoNewProject_other":
    "已将 {count} 个服务移入新项目 {project}。",
  "environments.movedServiceIntoNewEnvironment":
    "已将 {name} 移入新环境 {environment}。",
  "environments.movedServicesIntoNewEnvironment_other":
    "已将 {count} 个服务移入新环境 {environment}。",
};

export default zhEnvironments;

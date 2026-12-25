const zhWorkspaces: Record<string, string> = {
  "workspaces.idCopied": "已复制工作区 ID",
  "workspaces.idCopyFailed": "无法复制工作区 ID",
  "workspaces.switcherEmpty": "选择工作区",
  "workspaces.switcherLabel": "工作区",
  "workspaces.switcherBilling": "账单",
  "workspaces.switcherSettings": "工作区设置",
  "workspaces.switcherNew": "+ 新建工作区",
  "workspaces.newTitle": "新建工作区",
  "workspaces.planPickerLabel": "套餐",
  "workspaces.planHobbyName": "Hobby",
  "workspaces.planHobbyBilling": "$0/月",
  "workspaces.planHobbyDescription": "适合刚起步的个人。",
  "workspaces.planHobbyBulletMembers": "1 名成员",
  "workspaces.planHobbyBulletServices": "最多 25 个服务",
  "workspaces.planHobbyBulletWorkspaces": "每位用户最多 5 个 Hobby 工作区",
  "workspaces.planProName": "Pro",
  "workspaces.planProBilling": "$17.50/月",
  "workspaces.planProDescription": "适合一起交付的小团队。",
  "workspaces.planProBulletMembers": "成员数量不限",
  "workspaces.planProBulletServices": "服务数量不限",
  "workspaces.planScaleName": "Scale",
  "workspaces.planScaleBilling": "每个组织 $349.30/月",
  "workspaces.planScaleDescription": "适合需要更多角色的成长团队。",
  "workspaces.planScaleBulletMembers": "成员数量不限",
  "workspaces.planScaleBulletServices": "服务数量不限",
  "workspaces.planScaleBulletRoles": "额外角色（Contributor、Viewer、Billing）",
  "workspaces.planEnterpriseName": "Enterprise",
  "workspaces.planEnterpriseBilling": "每个组织定制条款",
  "workspaces.planEnterpriseDescription": "定制额度与支持。",
  "workspaces.planEnterpriseBulletLimits": "定制额度",
  "workspaces.planEnterpriseBulletSupport": "定制支持",
  "workspaces.planSelect": "选择套餐",
  "workspaces.planSelected": "已选择此套餐",
  "workspaces.planUsageBillingNote": "服务和数据存储用量按资源层级另行计费。",
  "workspaces.createTitle": "创建工作区",
  "workspaces.createDescription":
    "选择工作区详情、账单联系人、套餐和付款方式。",
  "workspaces.detailsTitle": "工作区详情",
  "workspaces.billingEmail": "账单邮箱",
  "workspaces.billingEmailHelp": "此工作区的收据和账单通知将发送到这里。",
  "workspaces.billingEmailHobbyHelp":
    "Hobby 工作区的账单邮箱必须是你的账户邮箱。",
  "workspaces.billingEmailError": "请输入有效的账单邮箱。",
  "workspaces.fieldSlug": "工作区 slug",
  "workspaces.fieldSlugHelp":
    "CLI 和 API 使用的唯一标识。仅限小写字母、数字和连字符，1–30 个字符。",
  "workspaces.fieldSlugError":
    "仅限小写字母、数字和连字符，1-30 个字符，首尾不能是连字符。",
  "workspaces.paymentTitle": "付款方式",
  "workspaces.paymentDescription":
    "每个工作区独立计费。此付款方式仅属于即将创建的工作区。",
  "workspaces.paymentRequired": "此工作区必须添加付款方式。",
  "workspaces.paymentOptional": "你可以现在添加付款方式，也可以暂时跳过。",
  "workspaces.paymentSelfHosted": "此自托管安装未启用付款收集。",
  "workspaces.paymentAdd": "添加付款方式",
  "workspaces.paymentSave": "保存付款方式",
  "workspaces.paymentAdded": "已验证此工作区的付款方式。",
  "workspaces.paymentError": "无法验证该付款方式，请重试。",
  "workspaces.fieldName": "名称",
  "workspaces.fieldDisplayNamePlaceholder": "例如：Acme 预发环境",
  "workspaces.fieldNamePlaceholder": "例如 acme-staging",
  "workspaces.fieldNameError": "请输入 1–100 个字符的名称，不能包含换行。",
  "workspaces.fieldPlan": "套餐",
  "workspaces.createErrorTitle": "创建工作区失败",
  "workspaces.createCancel": "取消",
  "workspaces.createCancelError": "取消创建工作区失败，请重试。",
  "workspaces.createSubmit": "创建工作区",
  "workspaces.createSuccess": "已创建 {name}",
  "workspaces.createError": "无法创建工作区",
  "workspaces.creationLoadError": "无法加载工作区创建信息。请刷新页面重试。",
  "workspaces.settingsTitle": "工作区设置",
  "workspaces.settingsDescription": "重命名此工作区，或查看其套餐与元数据。",
  "workspaces.settingsEmpty": "未选择工作区。",
  "workspaces.settingsNavigation": "设置区块",
  "workspaces.fieldEmail": "邮箱",
  "workspaces.fieldEmailHelp": "用于接收工作区动态（例如系统通知）的邮箱地址。",
  "workspaces.fieldEmailVerified": "只有工作区成员验证过的地址才会收到通知。",
  "workspaces.emailNoPermission": "只有工作区管理员可以更改工作区邮箱。",
  "workspaces.emailSaved": "工作区邮箱已设为 {email}",
  "workspaces.emailError": "无法更新工作区邮箱",
  "workspaces.emailUnreadable": "无法加载工作区邮箱。",
  "workspaces.renameSubmit": "保存",
  "workspaces.renameErrorTitle": "重命名工作区失败",
  "workspaces.renameSuccess": "已重命名为 {name}",
  "workspaces.renameError": "无法重命名工作区",
  "workspaces.fieldId": "工作区 ID",
  "workspaces.fieldCreatedAt": "创建时间",
  "workspaces.dangerZoneTitle": "危险区域",
  "workspaces.dangerZoneDescription":
    "此操作将删除该工作区的所有资源和数据。所有服务、数据存储和环境变量都将丢失，且无法撤销。",
  "workspaces.deleteConfirmLabel": "在下方输入 {phrase} 以确认。",
  "workspaces.deleteErrorTitle": "删除工作区失败",
  "workspaces.deleteSubmit": "删除工作区",
  "workspaces.deleteNoPermission": "只有工作区管理员可以删除此工作区。",
  "workspaces.deletePrimaryWorkspace": "你无法删除组织的主工作区。请先降级。",
  "workspaces.deleteOnlyWorkspace":
    "你无法删除你唯一的工作区。如果你想删除账户，请前往账户设置。",
  "workspaces.deleteSuccess": "已删除 {name}",
  "workspaces.deleteError": "无法删除工作区",
  "workspaces.changePlanTrigger": "更改套餐",
  "workspaces.generalTitle": "常规",
  "workspaces.networkAccessTitle": "网络访问",
  "workspaces.networkAccessDescription":
    "管理托管在 bex 上的基础设施的网络访问。",
  "workspaces.networkAccessReadDocs": "阅读文档",
  "workspaces.ipRulesTitle": "入站 IP 规则",
  "workspaces.ipRulesDescription":
    "选择哪些 IP 地址可以访问此工作区中的所有 Web 服务、静态站点、Postgres 数据库和 Key Value 实例。这些规则叠加在环境和服务规则之上，来源必须在每一层都被允许。私有服务、后台 Worker 和 Cron 任务不受影响。",
  "workspaces.ipRulesHint":
    "输入 CIDR（例如 203.0.113.0/24）并点击添加来源。没有任何规则时，所有入站流量都会被拦截；0.0.0.0/0 和 ::/0 允许所有 IPv4 和 IPv6 来源。",
  "workspaces.ipRulesBlocked":
    "没有规则：此工作区服务和数据存储的所有入站流量都会被拦截。添加 0.0.0.0/0 和 ::/0 可允许所有来源。",
  "workspaces.ipRulesOpen": "向所有源 IP 开放",
  "workspaces.ipRulesScalePlanOnly":
    "工作区的入站 IP 规则需要 Scale 或更高套餐。已设置的规则继续生效，可以重置为允许全部。",
  "workspaces.ipRulesAdminOnly": "只有工作区管理员可以更改这些规则。",
  "workspaces.ipRulesPlanRefused":
    "此工作区的套餐不包含入站 IP 规则。升级到 Scale 或更高套餐即可限制流量；你随时可以将规则重置为允许全部。",
  "workspaces.ipRulesUnreadable": "无法加载此工作区的入站 IP 规则。",
  "workspaces.ipRulesResetAllowAll": "重置为允许全部",
  "workspaces.ipRulesCIDR": "新 CIDR 网段",
  "workspaces.ipRulesCIDRRule": "规则 {number} 的 CIDR 网段",
  "workspaces.ipRulesDescriptionLabel": "新规则描述",
  "workspaces.ipRulesDescriptionRule": "规则 {number} 的描述",
  "workspaces.ipRulesDescriptionPlaceholder": "描述（可选）",
  "workspaces.ipRulesAdd": "添加来源",
  "workspaces.ipRulesCancel": "取消",
  "workspaces.ipRulesSave": "保存规则",
  "workspaces.ipRulesInvalid": "请输入唯一且有效的 IPv4 或 IPv6 CIDR。",
  "workspaces.ipRulesRemove": "移除 {cidr}",
  "workspaces.ipRulesMoveUp": "上移 {cidr}",
  "workspaces.ipRulesMoveDown": "下移 {cidr}",
  "workspaces.ipRulesSaved": "入站 IP 规则已保存",
  "workspaces.ipRulesSaveErrorTitle": "无法保存入站 IP 规则",
  "workspaces.ipRulesSaveError": "无法保存入站 IP 规则，请重试。",
  "workspaces.twoFactorTitle": "两步验证",
  "workspaces.twoFactorDescription":
    "未启用两步验证（2FA）的成员在启用之前无法访问此工作区的资源或设置，其 API 密钥和 SSH 密钥在此之前也会被阻止。",
  "workspaces.twoFactorSwitchLabel": "强制启用两步验证（2FA）",
  "workspaces.loginRequirementStatusRequired": "已要求",
  "workspaces.loginRequirementStatusNotRequired": "未要求",
  "workspaces.loginRequirementAdminOnly": "只有工作区管理员可以更改此设置。",
  "workspaces.twoFactorProPlanOnly":
    "强制启用两步验证需要 Pro 或更高套餐。已经强制启用的工作区会保留该设置，直到管理员将其关闭。",
  "workspaces.twoFactorErrorTitle": "无法更改两步验证设置",
  "workspaces.twoFactorError": "无法更改两步验证设置，请重试。",
  "workspaces.twoFactorUnenforceError":
    "抱歉，我们无法为此团队取消强制两步验证。要重试吗？",
  "workspaces.twoFactorErrorUnavailable":
    "此部署不支持强制两步验证，因此无法开启。",
  "workspaces.googleLoginTitle": "Google 登录",
  "workspaces.googleLoginDescription":
    "未使用其 bex 邮箱对应的 Google 账号登录的成员无法访问此工作区的资源或设置。以其他方式登录时创建的 API 密钥和 SSH 密钥也会被阻止。",
  "workspaces.googleLoginSwitchLabel": "强制使用 Google 登录",
  "workspaces.googleLoginProPlanOnly":
    "强制使用 Google 登录需要 Pro 或更高套餐。已经强制启用的工作区会保留该设置，直到管理员将其关闭。",
  "workspaces.googleLoginErrorTitle": "无法更改 Google 登录设置",
  "workspaces.googleLoginError": "无法更改 Google 登录设置，请重试。",
  "workspaces.googleLoginUnenforceError": "无法停止强制 Google 登录，请重试。",
  "workspaces.googleLoginErrorUnavailable":
    "此部署不支持强制 Google 登录，因此无法开启。",
  "workspaces.googleLoginSignIn": "使用 Google 登录",
  "workspaces.googleLoginSignInError": "无法开始使用 Google 登录，请重试。",
  "workspaces.loginPreconditionTitleTwoFactor": "你尚未启用两步验证",
  "workspaces.loginPreconditionBodyTwoFactor":
    "在为自己启用两步验证之前，你无法为团队强制启用两步验证。",
  "workspaces.loginPreconditionActionTwoFactor": "前往设置",
  "workspaces.loginPreconditionTitleGoogleLogin": "你尚未使用 Google 登录",
  "workspaces.loginPreconditionBodyGoogleLogin":
    "在使用 Google 登录之前，你无法为团队强制启用单点登录。",
  "workspaces.loginEnforceTitleTwoFactor": "确认在整个团队中要求两步验证",
  "workspaces.loginEnforceTitleGoogleLogin":
    "确认在整个团队中要求使用 Google 单点登录",
  "workspaces.loginEnforceLoseTwoFactor":
    "未启用两步验证的成员将{loseAccess}，无法使用此工作区及其资源。",
  "workspaces.loginEnforceLoseGoogleLogin":
    "未使用 Google 登录的成员将{loseAccess}，无法使用此工作区及其资源。",
  "workspaces.loginEnforceLoseAccess": "失去访问权限",
  "workspaces.loginEnforceForwardTwoFactor":
    "今后，成员需要启用两步验证才能访问此团队及其资源。",
  "workspaces.loginEnforceForwardGoogleLogin":
    "今后，成员需要使用 Google 登录才能访问此团队及其资源。",
  "workspaces.loginEnforceLosing_other":
    "{count} 名成员将失去对此工作区的访问权限",
  "workspaces.loginEnforceErrorTwoFactor":
    "抱歉，我们无法为此团队强制启用两步验证。要重试吗？",
  "workspaces.loginEnforceErrorGoogleLogin":
    "抱歉，我们无法为此团队强制启用 Google 单点登录。要重试吗？",
  "workspaces.loginEnforceAction": "确认并强制启用",
  "workspaces.loginImpactRegionLabel": "谁将失去访问权限",
  "workspaces.loginImpactChecking": "正在检查谁将失去访问权限…",
  "workspaces.loginImpactError":
    "无法检查谁将失去访问权限。你仍然可以开启此设置。",
  "workspaces.loginImpactNobody":
    "没有人会失去访问权限：每位成员都满足此要求，也没有 API 密钥或 SSH 密钥会停止工作。",
  "workspaces.loginImpactMembersTwoFactor":
    "列出的每位成员将失去访问权限，直到他们启用两步验证。列出的每个 API 密钥和 SSH 密钥将停止工作，直到其所有者启用为止。",
  "workspaces.loginImpactMembersGoogleLogin":
    "列出的每位成员将失去访问权限，直到他们使用其 bex 邮箱对应的 Google 账号登录。列出的每个 API 密钥和 SSH 密钥将停止工作；其所有者可以在使用 Google 登录后创建新的密钥。",
  "workspaces.loginImpactLosesAccess": "失去访问权限",
  "workspaces.loginImpactKeepsAccess": "保留访问权限",
  "workspaces.loginImpactApiKey": "API 密钥 {name}",
  "workspaces.loginImpactApiKeyInWorkspace": "{workspace} 中的 API 密钥 {name}",
  "workspaces.loginImpactSshKey": "SSH 密钥 {name}",
  "workspaces.loginImpactUnattributed":
    "没有记录创建者、或创建者已不再是成员的 API 密钥将停止工作：",
  "workspaces.loginImpactGoogleSessions":
    "满足要求但当前以其他方式登录的成员将被要求使用 Google 登录。",
  "workspaces.loginNoticeMembers_other": "{count} 名成员",
  "workspaces.loginNoticeTwoFactor_other":
    "团队中有 {members}尚未启用两步验证。",
  "workspaces.loginNoticeGoogleLogin_other":
    "团队中有 {members}尚未使用 Google 登录。",
  "workspaces.loginNoticeViewMembers_other": "查看成员",
  "workspaces.loginNoticeAllMembers": "所有成员",
  "workspaces.loginNoticeAllTwoFactor": "团队{members}均已启用两步验证！",
  "workspaces.loginNoticeAllGoogleLogin": "团队{members}均已使用 Google 登录！",
  "workspaces.loginMembersTitleTwoFactor": "未启用两步验证的成员",
  "workspaces.loginMembersTitleGoogleLogin": "未使用 Google 登录的成员",
  "workspaces.loginMembersDescription_other":
    "列出的成员目前被禁止访问此团队工作区及其中的资源。",
  "workspaces.twoFactorRemindTitle_other": "发送启用 2FA 的提醒？",
  "workspaces.twoFactorRemindBody_other": "通过电子邮件发送提醒。",
  "workspaces.twoFactorRemindAction_other": "发送提醒",
  "workspaces.twoFactorRemindError":
    "抱歉，我们无法向这些团队成员发送提醒。要重试吗？",
  "workspaces.twoFactorRemindSentToast":
    "已向未启用两步验证的成员发送电子邮件提醒！",
  "workspaces.twoFactorRemindLimitTitle": "已达到提醒次数上限！",
  "workspaces.twoFactorRemindLimitBody":
    "今天似乎已经发送过提醒了。你明天可以再次发送提醒。",
  "workspaces.twoFactorConfirmReminder_other":
    "将向列出的成员发送启用 2FA 的提醒。",
  "workspaces.overlappingDeployPolicyTitle": "重叠部署策略",
  "workspaces.overlappingDeployPolicyDescription":
    "选择当某个服务已有部署正在进行时，再次触发部署会发生什么。",
  "workspaces.overlappingDeployPolicyWait": "等待",
  "workspaces.overlappingDeployPolicyWaitDescription":
    "让正在进行的部署完成，然后直接进行最近一次触发的部署。",
  "workspaces.overlappingDeployPolicyOverride": "覆盖",
  "workspaces.overlappingDeployPolicyOverrideDescription":
    "立即取消正在进行的部署，并开始新的部署。",
  "workspaces.overlappingDeployPolicySave": "保存",
  "workspaces.overlappingDeployPolicySaving": "正在保存…",
  "workspaces.overlappingDeployPolicySaved": "重叠部署策略已保存",
  "workspaces.overlappingDeployPolicyError": "无法保存重叠部署策略，请重试。",
  "workspaces.overlappingDeployPolicyAdminOnly":
    "只有工作区管理员可以更改此策略。",
  "workspaces.orgDowngradePersonRole": "{person}（{role}）",
  "workspaces.orgDowngradeIpRuleWorkspace": "此工作区",
  "workspaces.orgDowngradeIpRuleEnvironment": "环境 {name}",
  "workspaces.orgDowngradeIpRuleService": "服务 {name}",
  "workspaces.orgPlanOnPrimaryError":
    "此工作区的套餐是其组织的套餐，请在组织的主工作区中更改。",
  "workspaces.orgPlanSecondaryNote":
    "已包含在你的组织套餐中。组织的主工作区管理套餐和账单。",
  "workspaces.orgPlanPrimarySettingsLink": "前往主工作区",
  "workspaces.orgPlanPrimaryBillingLink": "前往主工作区的账单",
  "workspaces.privacyTitle": "工作区隐私",
  "workspaces.privacyDescription": "选择组织中哪些人可以加入此工作区。",
  "workspaces.privacyPublic": "公开",
  "workspaces.privacyPublicDescription":
    "组织的任何成员都可以自行加入此工作区。",
  "workspaces.privacyInviteOnly": "仅限邀请",
  "workspaces.privacyInviteOnlyDescription":
    "只有工作区管理员可以邀请他人加入此工作区。",
  "workspaces.privacySave": "保存",
  "workspaces.privacySaving": "正在保存…",
  "workspaces.privacySaved": "工作区隐私已保存",
  "workspaces.privacyError": "无法保存工作区隐私，请重试。",
  "workspaces.loginRequirementRequiredByOrganization":
    "{organization} 要求其所有工作区启用此项。",
  "workspaces.loginRequirementOrganizationSettingsLink": "在组织设置中更改",
  "workspaces.loginMethodRequiredByOrganization":
    "{organization} 要求在其所有工作区中以{methods}作为登录方式。",
  "workspaces.loginMethodRequiredTitle": "使用{methods}登录以访问此团队",
  "workspaces.loginMethodRequiredBody":
    "此团队要求使用{methods}登录。在你使用正确的方式登录之前，你将无法访问此团队。",
  "workspaces.requiredDialogSettings": "前往设置",
  "workspaces.loginMethodRequiredSignOut": "退出登录并重新登录",
  "workspaces.twoFactorRequiredTitle": "启用两步验证以访问此团队",
  "workspaces.twoFactorRequiredBody":
    "此团队要求启用两步验证。在你的个人账户启用之前，你将无法访问此团队。",
  "workspaces.twoFactorSetupTitle": "是时候为你的账户设置两步验证了",
  "workspaces.twoFactorSetupBodyOne":
    "你的团队现在要求启用两步验证。在启用 2FA 之前，你将无法访问该团队及其资源。",
  "workspaces.twoFactorSetupBodyMany":
    "你的多个团队现在要求启用两步验证。在启用 2FA 之前，你将无法访问这些团队及其资源。",
  "workspaces.loginMethodNamePassword": "邮箱和密码",
  "workspaces.loginMethodNameGoogle": "Google",
  "workspaces.updatePlanPageTitle": "更改套餐",
  "workspaces.updatePlanTitle": "更改 {name} 的套餐",
  "workspaces.updatePlanConfirmTitle": "更改 {name} 的套餐",
  "workspaces.updatePlanBack": "返回",
  "workspaces.updatePlanSelectTitle": "选择套餐",
  "workspaces.updatePlanCompare": "访问我们的{link}，了解或比较各套餐。",
  "workspaces.updatePlanPricingLink": "价格页面",
  "workspaces.updatePlanPaymentTitle": "付款方式",
  "workspaces.updatePlanCardRequired":
    "此工作区套餐需要绑定银行卡，用于付费服务和计算资源。",
  "workspaces.updatePlanHowBillingWorks": "计费方式说明",
  "workspaces.updatePlanWorkspaceBillingTitle": "工作区计费",
  "workspaces.updatePlanWorkspaceBillingBody":
    "每个工作区单独计费。此工作区中付费服务或计算资源产生的费用将从你的银行卡扣除。",
  "workspaces.updatePlanErrorsSummary":
    "你的选择存在一些问题，请检查并修正后继续。",
  "workspaces.updatePlanErrorPrefix": "发生错误。{message}",
  "workspaces.updatePlanPaymentRequired":
    "请添加有效的银行卡以升级到付费套餐。",
  "workspaces.updatePlanServerError": "提交时服务器出错，请重试",
  "workspaces.updatePlanSubmit": "选择套餐",
  "workspaces.updatePlanCancel": "取消",
  "workspaces.updatePlanNoPermission":
    "你的角色无法更改此工作区的套餐。请联系工作区管理员。",
  "workspaces.planCurrentBadge": "当前套餐",
  "workspaces.planNewBadge": "新套餐",
  "workspaces.planContact": "联系我们",
  "workspaces.updatePlanSummaryTitle": "新套餐摘要",
  "workspaces.updatePlanConfirmDowngradeTitle": "确认降级",
  "workspaces.updatePlanConfirmChangesIncluding":
    "要开始更改你的套餐（包括以下内容）：",
  "workspaces.updatePlanConfirmTypeAfterList":
    "在文本框中输入 {phrase}，然后点击确认按钮。",
  "workspaces.updatePlanConfirmType":
    "要开始更改你的套餐，请在文本框中输入 {phrase}，然后点击确认按钮。",
  "workspaces.updatePlanConfirmSubmit": "确认",
  "workspaces.updatePlanErrorTitle": "发生错误。",
  "workspaces.updatePlanError": "更新套餐时出错。",
  "workspaces.updatePlanRemovesOrganization": "该组织将被移除。",
  "workspaces.updatePlanRemovesOrganizationDetail":
    "组织级功能将终止，此工作区将作为独立工作区继续存在。",
  "workspaces.planEffectItemsAndMore_other": "{items} 以及另外 {count} 项",
  "workspaces.planEffectOrgLoginEnforcementLead":
    "组织级登录强制要求将被移除。",
  "workspaces.planEffectOrgLoginEnforcementDetail":
    "团队成员将可根据工作区的登录强制设置使用其他登录方式。",
  "workspaces.planEffectLoginEnforcementLead": "工作区的登录强制要求将被关闭。",
  "workspaces.planEffectLoginEnforcementDetail": "成员无需 {list} 即可登录。",
  "workspaces.planEffectLoginEnforcementTwoFactor": "两步验证",
  "workspaces.planEffectLoginEnforcementGoogleLogin": "Google 登录",
  "workspaces.planEffectPitrRetentionLead":
    "时间点恢复（PITR）保留期将从 {from} 天缩短为 {to} 天。",
  "workspaces.planEffectPitrRetentionDetail":
    "付费 Postgres 数据库将只能恢复到最近 {to} 天内的时间点。",
  "workspaces.planEffectPitrRetentionAffectedDetail_other":
    "影响 {count} 个数据库（{list}）。",
  "workspaces.planEffectLogsMetricsRetentionLead":
    "日志和指标保留期将从 {from} 天缩短为 {to} 天。",
  "workspaces.planEffectLogsMetricsRetentionDetail":
    "超过 {to} 天的日志和指标将不再可用。",
  "workspaces.planEffectKeptBuildsLead":
    "用于即时回滚的保留构建数将从 {from} 个减少到 {to} 个。",
  "workspaces.planEffectKeptBuildsDetail":
    "每个服务超出最近 {to} 次构建的较早构建将被清理。",
  "workspaces.planEffectAutoscalingActiveLead": "将关闭自动扩缩容",
  "workspaces.planEffectAutoscalingActiveDetail_other":
    "涉及 {count} 个活跃服务（{list}）。各服务将恢复为手动设置的实例数。",
  "workspaces.planEffectAutoscalingUnavailableLead": "自动扩缩容将不可用。",
  "workspaces.planEffectAutoscalingUnavailableDetail":
    "今后你可以手动配置实例数量。",
  "workspaces.planEffectWebhooksExistingLead": "将无法添加新的 Webhook。",
  "workspaces.planEffectWebhooksExistingDetail":
    "现有的 Webhook（{list}）会继续投递，但你将无法添加新的 Webhook。",
  "workspaces.planEffectWebhooksUnavailableLead": "Webhook 将不可用。",
  "workspaces.planEffectWebhooksUnavailableDetail":
    "Hobby 工作区不支持添加 Webhook 目标。",
  "workspaces.planEffectWebhooksLimitLead":
    "Webhook 目标数量上限将从 {from} 降至 {to}。",
  "workspaces.planEffectWebhooksLimitExistingDetail":
    "现有的 Webhook（{list}）会继续投递，但在数量少于 {to} 之前你将无法再添加新的。",
  "workspaces.planEffectWebhooksLimitOneDetail":
    "你最多可配置 {to} 个 Webhook 目标。",
  "workspaces.planEffectWebhooksLimitManyDetail":
    "你最多可配置 {to} 个 Webhook 目标。",
  "workspaces.planEffectRequestLogsLead":
    "HTTP 请求日志和响应延迟指标将不可用。",
  "workspaces.planEffectRequestLogsDetail":
    "Hobby 工作区仅包含基础应用日志和资源指标。",
  "workspaces.planEffectAuditLogsLead": "工作区审计日志将不可用。",
  "workspaces.planEffectAuditLogsDetail":
    "之后重新升级时，审计日志历史将从升级日期起重新开始记录。",
  "workspaces.planEffectManagedOidcLead": "托管 OIDC 令牌将停止挂载",
  "workspaces.planEffectManagedOidcDetail_other":
    "在 {count} 个服务（{list}）的下次部署时生效。",
  "workspaces.planEffectBillingEmailLead": "自定义账单邮箱将被重置。",
  "workspaces.planEffectBillingEmailDetail":
    "发票和账单通知将发送至工作区所有者的账户邮箱。",
  "workspaces.planEffectCustomDomainsLead":
    "超过 {to} 个自定义域名将按量计费。",
  "workspaces.planEffectCustomDomainsDetail":
    "此工作区当前有 {from} 个自定义域名；超出所含 {to} 个的部分将按每个域名每月 {price} 计费。",
  "workspaces.planEffectCustomDomainsWorkspacesDetail_other":
    "{count} 个工作区（{list}）超出了所含的 {to} 个自定义域名；每个工作区超出 {to} 个的部分将按每个域名每月 {price} 计费。",
  "workspaces.planEffectAgentIdleTimeoutLead":
    "自定义 Agent 会话空闲超时将不可用。",
  "workspaces.planEffectAgentIdleTimeoutDetail":
    "新的 Agent 会话将使用默认的 5 分钟空闲超时。",
  "workspaces.planUpdated": "你的工作区现已切换到 {plan} 套餐。",
  "workspaces.planUpdatedWelcome": "欢迎使用 {plan} 套餐。",
  "workspaces.planComparisonCurrent": "当前套餐",
  "workspaces.planComparisonNew": "新套餐",
  "workspaces.planComparisonHighlights": "亮点",
  "workspaces.planComparisonMissing": "不包含：",
  "workspaces.planHighlightJustForMe": "仅限本人",
  "workspaces.planHighlightUnlimitedMembers": "团队成员不限",
  "workspaces.planHighlightIncludedDomains":
    "含 {included} 个自定义域名，超出后每个 {price}",
  "workspaces.planHighlightUnlimitedDomains": "自定义域名不限",
  "workspaces.planHighlightTwoEnvironments": "每个项目 2 个环境",
  "workspaces.planHighlightUnlimitedEnvironments": "项目和环境不限",
  "workspaces.planHighlightRetention": "日志和指标保留 {days} 天",
  "workspaces.planHighlightBasicLogs": "基础日志和指标",
  "workspaces.planHighlightRequestLogs": "HTTP 请求日志和响应时间指标",
  "workspaces.planHighlightKeptBuilds": "保留 {builds} 个构建用于即时回滚",
  "workspaces.planHighlightAuditLogs": "工作区审计日志",
  "workspaces.planHighlightOrganization":
    "组织：更多工作区、额外角色和入站 IP 规则",
  "workspaces.planBlockerMemberLimitTitle": "团队用户过多。",
  "workspaces.planBlockerMemberLimitOne": "{plan} 工作区只能有 1 名用户。",
  "workspaces.planBlockerMemberLimitMany":
    "{plan} 工作区最多只能有 {limit} 名用户。",
  "workspaces.planBlockerUpdateTeamMembers": "更新团队成员",
  "workspaces.planBlockerServiceLimitTitle": "工作区服务过多。",
  "workspaces.planBlockerServiceLimit":
    "{plan} 工作区最多只能有 {limit} 个服务。",
  "workspaces.planBlockerUpdateServices": "更新服务",
  "workspaces.planBlockerWorkspaceLimitTitle": "Hobby 工作区过多。",
  "workspaces.planBlockerWorkspaceLimit":
    "Hobby 工作区不能超过 {limit} 个。请升级套餐或删除另一个 Hobby 工作区。",
  "workspaces.planBlockerWorkspaceLimitsDocs": "工作区限制",
  "workspaces.planBlockerWorkspacesTitle": "工作区过多。",
  "workspaces.planBlockerWorkspaces": "{plan} 不支持多个工作区。",
  "workspaces.planBlockerUpdateWorkspaces": "更新工作区",
  "workspaces.planBlockerOwnerTitle": "只有所有者可以更改组织的套餐。",
  "workspaces.planBlockerOwner":
    "此工作区的套餐就是组织的套餐。请联系组织所有者进行更改。",
  "workspaces.planBlockerViewOrgMembers": "查看组织成员",
  "workspaces.planBlockerRolesTitle": "使用不可用角色时无法降级",
  "workspaces.planBlockerRolesOne":
    "{plan} 不支持 {roles} 角色。要降级工作区，请先将受影响的团队成员和待处理邀请改为 Developer 或 Admin。",
  "workspaces.planBlockerRolesMany":
    "{plan} 不支持 {roles} 角色。要降级工作区，请先将受影响的团队成员和待处理邀请改为 Developer 或 Admin。",
  "workspaces.planBlockerIpRulesTitle": "降级前必须移除 IP 允许列表。",
  "workspaces.planBlockerIpRules":
    "更改套餐前，请从工作区、环境和服务中移除所有 IP 允许列表配置。",
  "workspaces.planBlockerUpdateIpRules": "更新入站 IP 规则",
  "workspaces.planBlockerOtherTitle": "暂时无法选择此套餐。",
  "workspaces.planBlockerOther": "此工作区尚未满足 {plan} 套餐的限制。",
  "workspaces.paywallUpgrade": "升级",
  "workspaces.paywallLearnMore": "了解更多",
};

export default zhWorkspaces;

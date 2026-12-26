const zhAgentEnvironment: Record<string, string> = {
  "agentEnvironment.title": "智能体",
  "agentEnvironment.description":
    "此工作区中的智能体会话如何访问网络以及使用哪个模型。适用于所有新会话。",
  "agentEnvironment.loadFailed": "无法加载智能体设置。",
  "agentEnvironment.retry": "重试",
  "agentEnvironment.readOnlyNote": "只有工作区管理员可以更改智能体设置。",
  "agentEnvironment.networkTitle": "网络访问",
  "agentEnvironment.networkDescription":
    "GitHub 和模型提供方始终可访问。选择智能体沙箱还能访问哪些地址。",
  "agentEnvironment.tierRegistriesTitle": "软件包仓库（推荐）",
  "agentEnvironment.tierRegistriesDescription":
    "智能体可以从 npm、PyPI、Go、Maven、crates、RubyGems、Docker Hub、Quay、GitHub Container Registry 和 Alpine 安装依赖，从而构建和测试你的代码。",
  "agentEnvironment.tierCustomTitle": "自定义",
  "agentEnvironment.tierCustomDescription":
    "软件包仓库，加上你在下方列出的主机名。",
  "agentEnvironment.tierFullTitle": "完整互联网",
  "agentEnvironment.tierFullDescription":
    "可通过 bex 出站代理以 HTTP(S) 访问任何公共网站。直接调用模型提供商 API 仍被屏蔽（智能体自身的模型不受影响），且不支持 SSH 及其他非 HTTP 协议。",
  "agentEnvironment.registryHostsSummary_other":
    "包含的软件包仓库（{count} 个主机）",
  "agentEnvironment.hostsLabel": "额外主机名",
  "agentEnvironment.hostsHelp":
    "每行一个主机名，最多 {max} 个。仅限精确名称：不含协议、端口、路径或通配符。",
  "agentEnvironment.hostsError.too_many_entries":
    "最多只能列出 {max} 个主机名。",
  "agentEnvironment.hostsError.empty": "主机名不能为空。",
  "agentEnvironment.hostsError.whitespace": "“{entry}”前后含有空格。",
  "agentEnvironment.hostsError.not_a_hostname":
    "“{entry}”不是精确的主机名。请使用 api.example.com 这样的名称，不要包含协议、端口、路径或通配符。",
  "agentEnvironment.hostsError.ip_literal":
    "“{entry}”是 IP 地址。请改用主机名。",
  "agentEnvironment.hostsError.private_name":
    "“{entry}”是私有或集群内部名称，无法放行。",
  "agentEnvironment.hostsError.already_baseline":
    "“{entry}”已可访问（或只能通过模型代理访问）。请将其从列表中移除。",
  "agentEnvironment.hostsError.duplicate": "“{entry}”重复列出。",
  "agentEnvironment.hostsError.invalid": "主机名列表无效。",
  "agentEnvironment.modelLabel": "默认模型",
  "agentEnvironment.modelPlaceholder": "提供方默认",
  "agentEnvironment.modelHelp":
    "新会话使用的模型 ID，例如 claude-sonnet-4-5。留空则使用提供方默认模型。",
  "agentEnvironment.modelPlatformDefault": "平台默认（{model}）",
  "agentEnvironment.modelCatalogHelp":
    "未指定模型的新会话和自动化将使用此模型。成员仍可为单个会话选择平台目录中的其他模型。",
  "agentEnvironment.modelInvalid":
    "请使用不含空格的模型 ID（最多 255 个字符）。",
  "agentEnvironment.modelNotOfferedError":
    "平台模型不提供 {model}。请从列表中选择。",
  "agentEnvironment.templateLabel": "默认沙箱",
  "agentEnvironment.templateHelp":
    "未指定沙箱的新会话和自动化将在此沙箱上运行。仅对之后启动的会话生效；成员仍可为单个会话选择其他沙箱。",
  "agentEnvironment.templateInvalidError":
    "{template} 不是沙箱模板。请从以下模板中选择：{templates}。",
  "agentEnvironment.tierInvalid": "不支持该网络访问选项。",
  "agentEnvironment.forbidden": "只有工作区管理员可以更改智能体设置。",
  "agentEnvironment.saveFailed": "无法保存智能体设置，请重试。",
  "agentEnvironment.saveFailedReason": "无法保存智能体设置：{reason}",
  "agentEnvironment.save": "保存",
  "agentEnvironment.saved": "智能体设置已保存",
  "agentEnvironment.modelKeyTitle": "模型提供方",
  "agentEnvironment.modelKeyDescription":
    "除非工作区添加了自己的提供方密钥，否则智能体会话使用 bex 提供的模型。使用你自己的密钥时，会话直接调用你的提供方，bex 只收取沙箱计算费用。",
  "agentEnvironment.modelSourceLabel": "模型来源：",
  "agentEnvironment.modelSourcePlatform":
    "bex 提供（按模型提供方成价 + 30% 计费）",
  "agentEnvironment.modelSourceByo": "你自己的密钥（bex 不收取 token 费用）",
  "agentEnvironment.modelSourceNone": "无：添加提供方密钥后才能启动智能体会话",
  "agentEnvironment.modelKeyLabel": "提供方 API 密钥",
  "agentEnvironment.modelKeyReplaceLabel": "替换提供方 API 密钥",
  "agentEnvironment.modelKeyPlaceholder": "sk-ant-…",
  "agentEnvironment.modelKeyPlaceholderSet": "已保存密钥；输入新密钥以替换",
  "agentEnvironment.modelKeyHelp":
    "仅可写入：密钥会被安全存储，之后不会再显示。",
  "agentEnvironment.modelKeySave": "保存密钥",
  "agentEnvironment.modelKeyClear": "移除密钥",
  "agentEnvironment.modelKeyClearTitle": "移除模型提供方密钥？",
  "agentEnvironment.modelKeyClearBody":
    "智能体会话将从下一次模型请求起停止使用此密钥。密钥无法再次显示，如需恢复，需要重新粘贴。",
  "agentEnvironment.modelKeyClearConfirm": "移除密钥",
  "agentEnvironment.modelKeySaved": "模型密钥已保存",
  "agentEnvironment.modelKeyCleared": "模型密钥已移除",
  "agentEnvironment.modelKeyInvalid":
    "请输入不含空格的密钥（最多 4,096 个字符）。",
  "agentEnvironment.modelKeySaveFailed": "无法保存模型密钥，请重试。",
  "agentEnvironment.spendTitle": "智能体模型支出",
  "agentEnvironment.spendPricing":
    "按模型提供方成本 + 30% 计费。达到上限后，本月剩余时间内不再发起新的模型请求。",
  "agentEnvironment.spendSummary": "本月 {used} / {cap}",
  "agentEnvironment.spendSummaryCeiling":
    "超出 billing credits 的部分 {used} / {cap}，本月共 {total}",
  "agentEnvironment.spendMeterValue": "已用 {used}，上限 {cap}",
  "agentEnvironment.spendUnavailable": "暂时无法获取支出数据。",
  "agentEnvironment.spendTierNextCharge":
    "信任等级 {tier}：智能体模型支出先用 billing credits 抵扣；credits 抵扣不了的部分达到 {amount} 时从你的卡中扣款。",
  "agentEnvironment.spendTierNextChargeCredit":
    "信任等级 {tier}：本账单周期内，billing credits 先抵扣前 {credit} 的智能体模型支出；超出部分达到 {amount} 时从你的卡中扣款。",
  "agentEnvironment.spendTierMonthEnd":
    "信任等级 {tier}：智能体模型支出在月底结算。",
  "agentEnvironment.spendTierNoCharge":
    "信任等级 {tier}：智能体模型支出不会在周期中途从卡中扣款。",
  "agentEnvironment.spendTierNew":
    "新工作区的智能体模型支出先用 billing credits 抵扣，超出部分达到 {amount} 时会当场扣款；扣款成功后会话继续运行，上限提高到套餐上限。",
  "agentEnvironment.spendTierLocked":
    "由于付款失败或存在争议，此工作区受到限制；请在账单页面结清后解除限制。",
  "agentEnvironment.spendCapLabel": "每月支出上限（美元）",
  "agentEnvironment.spendCapSave": "保存上限",
  "agentEnvironment.spendCapReset": "恢复为套餐默认值",
  "agentEnvironment.spendCapHelp":
    "套餐默认值 {plan}。管理员最高可设置为 {max}。",
  "agentEnvironment.spendCapInvalid": "请输入大于 $0 且不超过 {max} 的金额。",
  "agentEnvironment.spendCapSaved": "支出上限已保存",
  "agentEnvironment.spendCapResetDone": "支出上限已恢复为套餐默认值",
  "agentEnvironment.spendCapSaveFailed": "无法保存支出上限，请重试。",
  "agentEnvironment.secrets.title": "智能体密钥",
  "agentEnvironment.secrets.description":
    "可以作为环境变量提供给会话的 API 密钥和令牌。值只能写入：任何人都无法读回，并会从对话记录中隐去。",
  "agentEnvironment.secrets.loadFailed": "无法加载智能体密钥。",
  "agentEnvironment.secrets.empty": "还没有智能体密钥。",
  "agentEnvironment.secrets.deleteLabel": "删除 {name}",
  "agentEnvironment.secrets.deleteTitle": "删除 {name}？",
  "agentEnvironment.secrets.deleteBody":
    "使用此密钥的会话在重新设置之前，下一轮将会失败。",
  "agentEnvironment.secrets.deleteConfirm": "删除密钥",
  "agentEnvironment.secrets.nameLabel": "密钥名称",
  "agentEnvironment.secrets.namePlaceholder": "STRIPE_API_KEY",
  "agentEnvironment.secrets.valueLabel": "密钥值",
  "agentEnvironment.secrets.valuePlaceholder": "值",
  "agentEnvironment.secrets.save": "保存",
  "agentEnvironment.secrets.help":
    "保存已有名称会替换其值。会话从下一轮开始使用更改。",
  "agentEnvironment.secrets.readOnly":
    "只有工作区管理员可以添加、更改或删除智能体密钥。",
  "agentEnvironment.secrets.saved": "已保存 {name}",
  "agentEnvironment.secrets.deleted": "已删除 {name}",
  "agentEnvironment.secrets.nameInvalid":
    "请使用字母、数字和 _，并以字母或 _ 开头（最多 128 个字符）。",
  "agentEnvironment.secrets.nameReserved":
    "bex 会自行设置此环境变量，因此密钥不能使用该名称。",
  "agentEnvironment.secrets.valueRequired": "请输入值。",
  "agentEnvironment.secrets.valueInvalid": "值最多为 32 KiB。",
  "agentEnvironment.secrets.limitExceeded": "已达到智能体密钥数量上限。",
  "agentEnvironment.secrets.notFound": "该密钥已不存在，可能刚被其他人删除。",
  "agentEnvironment.secrets.unavailable": "此部署不支持智能体密钥。",
  "agentEnvironment.secrets.forbidden": "只有工作区管理员可以更改智能体密钥。",
  "agentEnvironment.secrets.saveFailed": "无法保存更改，请重试。",
  "agentEnvironment.secrets.valueKeepPlaceholder": "保留当前值",
  "agentEnvironment.secrets.editLabel": "编辑 {name}",
  "agentEnvironment.secrets.scopeLabel": "范围",
  "agentEnvironment.secrets.scopeWorkspace": "所有会话",
  "agentEnvironment.secrets.scopeRepo": "单个仓库",
  "agentEnvironment.secrets.scopeExplicit": "仅在选中时",
  "agentEnvironment.secrets.scopeBadgeRepo": "仓库：{repo}",
  "agentEnvironment.secrets.repoLabel": "仓库",
  "agentEnvironment.secrets.repoPlaceholder": "owner/name",
  "agentEnvironment.secrets.repoEmpty": "没有匹配的已连接仓库。",
  "agentEnvironment.secrets.repoInvalid": "请以 owner/name 的形式输入仓库。",
  "agentEnvironment.repoEnvs.title": "仓库环境",
  "agentEnvironment.repoEnvs.description":
    "智能体会话如何准备每个仓库。设置步骤会在每个会话的智能体启动前，从仓库根目录按顺序运行，并带有该会话的密钥。检查是智能体在交付前运行的命令，例如 lint 和 test。",
  "agentEnvironment.repoEnvs.loadFailed": "无法加载仓库环境。",
  "agentEnvironment.repoEnvs.emptyList": "还没有仓库环境。",
  "agentEnvironment.repoEnvs.setupSummary": "设置：{names}",
  "agentEnvironment.repoEnvs.checksSummary": "检查：{names}",
  "agentEnvironment.repoEnvs.noSetup": "没有设置步骤",
  "agentEnvironment.repoEnvs.noChecks": "没有检查",
  "agentEnvironment.repoEnvs.noEnvironmentSummary":
    "没有环境 · 会话从它的克隆启动",
  "agentEnvironment.repoEnvs.editLabel": "编辑 {repo}",
  "agentEnvironment.repoEnvs.viewLabel": "查看 {repo}",
  "agentEnvironment.repoEnvs.deleteLabel": "删除 {repo} 的环境",
  "agentEnvironment.repoEnvs.deleteTitle": "删除 {repo} 的环境？",
  "agentEnvironment.repoEnvs.deleteBody":
    "从下一轮开始，此仓库上的会话将不再运行其设置步骤，也不再知道其检查。",
  "agentEnvironment.repoEnvs.deleteConfirm": "删除环境",
  "agentEnvironment.repoEnvs.add": "添加环境",
  "agentEnvironment.repoEnvs.help":
    "保存会替换该仓库的整个环境。会话从下一轮开始使用更改。",
  "agentEnvironment.repoEnvs.readOnly":
    "只有工作区管理员可以添加、更改或删除仓库环境。",
  "agentEnvironment.repoEnvs.saved": "已保存 {repo} 的环境",
  "agentEnvironment.repoEnvs.deleted": "已删除 {repo} 的环境",
  "agentEnvironment.repoEnvs.createTitle": "添加仓库环境",
  "agentEnvironment.repoEnvs.editTitle": "编辑 {repo}",
  "agentEnvironment.repoEnvs.dialogDescription":
    "设置步骤会在每个会话的智能体启动前，从仓库根目录按顺序运行，并带有该会话的密钥。任何一步失败都会在智能体启动前结束本轮。检查是智能体在交付前运行的命令。",
  "agentEnvironment.repoEnvs.repoLabel": "仓库",
  "agentEnvironment.repoEnvs.repoPlaceholder": "owner/name",
  "agentEnvironment.repoEnvs.repoEmpty": "没有匹配的已连接仓库。",
  "agentEnvironment.repoEnvs.setupTitle": "设置步骤",
  "agentEnvironment.repoEnvs.setupHint":
    "安装工具和依赖。每一步用 bash 按顺序运行；最多 10 步，每步最多 10 分钟。",
  "agentEnvironment.repoEnvs.checksTitle": "检查",
  "agentEnvironment.repoEnvs.checksHint":
    "例如 lint、test 和 build 等命令。智能体会在交付前从仓库根目录运行每一项并报告结果；bex 本身不会运行它们。最多 10 项。",
  "agentEnvironment.repoEnvs.addSetup": "添加设置步骤",
  "agentEnvironment.repoEnvs.addCheck": "添加检查",
  "agentEnvironment.repoEnvs.setupNameLabel": "设置步骤 {position} 的名称",
  "agentEnvironment.repoEnvs.setupRunLabel": "设置步骤 {position} 的命令",
  "agentEnvironment.repoEnvs.setupMoveUp": "上移设置步骤 {position}",
  "agentEnvironment.repoEnvs.setupMoveDown": "下移设置步骤 {position}",
  "agentEnvironment.repoEnvs.setupRemove": "移除设置步骤 {position}",
  "agentEnvironment.repoEnvs.checkNameLabel": "检查 {position} 的名称",
  "agentEnvironment.repoEnvs.checkRunLabel": "检查 {position} 的命令",
  "agentEnvironment.repoEnvs.checkMoveUp": "上移检查 {position}",
  "agentEnvironment.repoEnvs.checkMoveDown": "下移检查 {position}",
  "agentEnvironment.repoEnvs.checkRemove": "移除检查 {position}",
  "agentEnvironment.repoEnvs.setupNamePlaceholder": "deps",
  "agentEnvironment.repoEnvs.setupRunPlaceholder": "例如 npm ci",
  "agentEnvironment.repoEnvs.checkNamePlaceholder": "test",
  "agentEnvironment.repoEnvs.checkRunPlaceholder": "例如 npm test",
  "agentEnvironment.repoEnvs.close": "关闭",
  "agentEnvironment.repoEnvs.cancel": "取消",
  "agentEnvironment.repoEnvs.save": "保存",
  "agentEnvironment.repoEnvs.nameRequired": "请输入名称。",
  "agentEnvironment.repoEnvs.nameInvalid":
    "名称须以字母或数字开头，只能包含字母、数字、空格、“.”、“_” 或 “-”（最多 64 个字符）。",
  "agentEnvironment.repoEnvs.nameDuplicate": "此列表中已有其他行使用这个名称。",
  "agentEnvironment.repoEnvs.runRequired": "请输入命令。",
  "agentEnvironment.repoEnvs.setupRunTooLong": "设置命令最多 8 KiB。",
  "agentEnvironment.repoEnvs.checkRunTooLong": "检查命令最多 2 KiB。",
  "agentEnvironment.repoEnvs.setupTooMany": "一个环境最多有 10 个设置步骤。",
  "agentEnvironment.repoEnvs.checksTooMany": "一个环境最多有 10 项检查。",
  "agentEnvironment.repoEnvs.environmentEmpty":
    "请至少添加一个设置步骤或检查。如需全部移除，请改为删除该环境。",
  "agentEnvironment.repoEnvs.environmentTooLarge":
    "环境的命令总计最多为 64 KiB。请缩短命令后再保存。",
  "agentEnvironment.repoEnvs.repoInvalid": "请以 owner/name 的形式输入仓库。",
  "agentEnvironment.repoEnvs.repoExists":
    "此仓库已有环境。请改为在列表中编辑它。",
  "agentEnvironment.repoEnvs.setupRefused":
    "有设置步骤被拒绝。请检查每个名称是否有效且不重复，每条命令是否不超过 8 KiB。",
  "agentEnvironment.repoEnvs.checksRefused":
    "有检查被拒绝。请检查每个名称是否有效且不重复，每条命令是否不超过 2 KiB。",
  "agentEnvironment.repoEnvs.invalid":
    "此环境被拒绝。请检查其仓库、设置步骤和检查。",
  "agentEnvironment.repoEnvs.limitExceeded":
    "此工作区已达到 50 个仓库环境的上限。请先删除一个再添加。",
  "agentEnvironment.repoEnvs.notFound":
    "此仓库已没有环境；可能有人刚刚删除了它。",
  "agentEnvironment.repoEnvs.unavailable": "此部署不支持仓库环境。",
  "agentEnvironment.repoEnvs.forbidden": "只有工作区管理员可以更改仓库环境。",
  "agentEnvironment.repoEnvs.saveFailed": "无法保存更改，请重试。",
  "agentEnvironment.repoEnvs.builds.status.queued": "排队中",
  "agentEnvironment.repoEnvs.builds.status.building": "构建中",
  "agentEnvironment.repoEnvs.builds.status.success": "就绪",
  "agentEnvironment.repoEnvs.builds.status.failed": "失败",
  "agentEnvironment.repoEnvs.builds.status.cancelled": "已取消",
  "agentEnvironment.repoEnvs.builds.trigger.environmentSaved": "设置步骤已更改",
  "agentEnvironment.repoEnvs.builds.trigger.secretChanged": "仓库密钥已更改",
  "agentEnvironment.repoEnvs.builds.trigger.manual": "手动构建",
  "agentEnvironment.repoEnvs.builds.trigger.refresh": "每日刷新",
  "agentEnvironment.repoEnvs.builds.trigger.firstUse": "首次会话",
  "agentEnvironment.repoEnvs.builds.failure.setupFailed":
    "某个设置步骤失败了。",
  "agentEnvironment.repoEnvs.builds.failure.stepTimeout":
    "某个设置步骤超过了 3 小时的时限。",
  "agentEnvironment.repoEnvs.builds.failure.buildTimeout":
    "构建超过了 3 小时的时限。",
  "agentEnvironment.repoEnvs.builds.failure.checkoutFailed":
    "无法检出该仓库的默认分支。",
  "agentEnvironment.repoEnvs.builds.failure.storageLimitReached":
    "快照会超出此工作区的沙箱存储上限。",
  "agentEnvironment.repoEnvs.builds.failure.internalError":
    "bex 这边未能完成构建，请重试。",
  "agentEnvironment.repoEnvs.builds.failure.unknown": "构建失败。",
  "agentEnvironment.repoEnvs.builds.title": "{repo} 的构建",
  "agentEnvironment.repoEnvs.builds.openLabel": "{repo} 的构建",
  "agentEnvironment.repoEnvs.builds.description":
    "会话从设置步骤与当前一致的最新成功构建启动；若没有匹配的构建，则改为在每轮开始时运行设置步骤。",
  "agentEnvironment.repoEnvs.builds.buildNow": "立即构建",
  "agentEnvironment.repoEnvs.builds.snapshotNote":
    "设置步骤写入的文件会保留在快照中，因此不要把凭据写入文件。密钥以环境变量的形式提供给各步骤，不会保留在快照中。",
  "agentEnvironment.repoEnvs.builds.readOnly": "只有工作区管理员可以启动构建。",
  "agentEnvironment.repoEnvs.builds.forbidden":
    "只有工作区管理员可以启动构建。",
  "agentEnvironment.repoEnvs.builds.queued": "已将 {repo} 的构建加入队列",
  "agentEnvironment.repoEnvs.builds.rateLimited":
    "此仓库在过去 24 小时内已启动 12 次构建，请稍后再试。",
  "agentEnvironment.repoEnvs.builds.rateLimitedUntil":
    "此仓库在过去 24 小时内已启动 12 次构建，下一次构建可在 {time} 开始。",
  "agentEnvironment.repoEnvs.builds.unavailable": "此部署不支持环境构建。",
  "agentEnvironment.repoEnvs.builds.buildFailed": "无法启动构建，请重试。",
  "agentEnvironment.repoEnvs.builds.loadFailed": "无法加载构建记录。",
  "agentEnvironment.repoEnvs.builds.none": "暂无构建。",
  "agentEnvironment.repoEnvs.builds.noneLog":
    "此仓库尚未构建。“立即构建”会克隆它，运行其设置步骤（如有），并将结果保存为快照。",
  "agentEnvironment.repoEnvs.builds.historyLabel": "构建历史",
  "agentEnvironment.repoEnvs.builds.logTitle": "构建日志",
  "agentEnvironment.repoEnvs.builds.logFailed": "无法加载此构建的日志。",
  "agentEnvironment.repoEnvs.builds.took": "耗时 {duration}",
  "agentEnvironment.repoEnvs.builds.imageRemoved": "快照已删除",
  "agentEnvironment.repoEnvs.builds.notBuilt": "尚未构建",
  "agentEnvironment.repoEnvs.builds.noSteps.queued":
    "此构建正在等待启动。构建与会话共享工作区的智能体沙箱上限。",
  "agentEnvironment.repoEnvs.builds.noSteps.building":
    "设置步骤正在运行，构建完成后日志会显示在这里。",
  "agentEnvironment.repoEnvs.builds.noSteps.success":
    "此构建没有运行设置步骤：其快照是仓库的克隆。",
  "agentEnvironment.repoEnvs.builds.noSteps.cancelled":
    "此构建已取消：被更新的构建取代，或其环境已被删除或不再有设置步骤。",
  "agentEnvironment.repoEnvs.builds.noSteps.failed": "没有运行任何设置步骤。",
  "agentEnvironment.repoEnvs.builds.noSteps.other": "此构建没有记录任何步骤。",
  "agentEnvironment.repoEnvs.builds.stepExit": "退出码 {code}",
  "agentEnvironment.repoEnvs.builds.stepKilled": "已中止",
  "agentEnvironment.repoEnvs.builds.noOutput": "无输出。",
  "agentEnvironment.skills.title": "智能体技能",
  "agentEnvironment.skills.description":
    "以 SKILL.md 文件形式保存的可复用指令，本工作区的每个智能体会话都会收到。智能体会在任务合适时自动使用技能，或只在被要求时使用。",
  "agentEnvironment.skills.loadFailed": "无法加载智能体技能。",
  "agentEnvironment.skills.empty": "还没有智能体技能。",
  "agentEnvironment.skills.onlyWhenAsked": "仅在要求时",
  "agentEnvironment.skills.enabledLabel": "启用 {name}",
  "agentEnvironment.skills.editLabel": "编辑 {name}",
  "agentEnvironment.skills.viewLabel": "查看 {name}",
  "agentEnvironment.skills.exportLabel": "将 {name} 下载为 SKILL.md",
  "agentEnvironment.skills.deleteLabel": "删除 {name}",
  "agentEnvironment.skills.deleteTitle": "删除技能 {name}？",
  "agentEnvironment.skills.deleteBody":
    "新的智能体轮次将不再收到它。已运行的会话保留其记录。",
  "agentEnvironment.skills.deleteConfirm": "删除技能",
  "agentEnvironment.skills.new": "新建技能",
  "agentEnvironment.skills.import": "导入 SKILL.md",
  "agentEnvironment.skills.help":
    "成员可以使用技能；只有管理员可以添加或修改。",
  "agentEnvironment.skills.readOnly":
    "只有工作区管理员可以添加或修改智能体技能。",
  "agentEnvironment.skills.createTitle": "新建技能",
  "agentEnvironment.skills.editTitle": "编辑 {name}",
  "agentEnvironment.skills.viewTitle": "{name}",
  "agentEnvironment.skills.dialogDescription":
    "智能体根据描述判断何时适用该技能，并在适用时按指令执行。",
  "agentEnvironment.skills.nameLabel": "名称",
  "agentEnvironment.skills.namePlaceholder": "run-integration-tests",
  "agentEnvironment.skills.descriptionLabel": "描述",
  "agentEnvironment.skills.descriptionPlaceholder": "一句话说明何时使用该技能",
  "agentEnvironment.skills.onlyWhenAskedLabel": "仅在我要求时使用",
  "agentEnvironment.skills.onlyWhenAskedHint":
    "可在输入框中选择，或在提示中写 @skills:名称 来调用。",
  "agentEnvironment.skills.bodyLabel": "指令",
  "agentEnvironment.skills.bodyPlaceholder": "智能体要执行的步骤（Markdown）。",
  "agentEnvironment.skills.contentLabel": "SKILL.md",
  "agentEnvironment.skills.editAsFile": "以 SKILL.md 编辑",
  "agentEnvironment.skills.editAsFields": "按字段编辑",
  "agentEnvironment.skills.history.tab": "版本历史",
  "agentEnvironment.skills.history.editTab": "编辑",
  "agentEnvironment.skills.history.current": "当前",
  "agentEnvironment.skills.history.changes": "变更",
  "agentEnvironment.skills.history.content": "内容",
  "agentEnvironment.skills.history.load": "载入编辑器",
  "agentEnvironment.skills.history.loadMore": "加载更多",
  "agentEnvironment.skills.history.noChanges": "此版本没有任何变更。",
  "agentEnvironment.skills.history.loadFailed": "无法加载版本历史。",
  "agentEnvironment.skills.history.versionFailed": "无法加载此版本。",
  "agentEnvironment.skills.history.loadedNotice":
    "已载入版本 {version}。保存后将作为新版本保留。",
  "agentEnvironment.skills.viewTab": "预览",
  "agentEnvironment.skills.save": "保存技能",
  "agentEnvironment.skills.cancel": "取消",
  "agentEnvironment.skills.close": "关闭",
  "agentEnvironment.skills.saved": "已保存 {name}",
  "agentEnvironment.skills.deleted": "已删除 {name}",
  "agentEnvironment.skills.readFailed": "无法打开该技能，请重试。",
  "agentEnvironment.skills.importFailed": "无法读取该文件。",
  "agentEnvironment.skills.nameRequired": "请输入名称。",
  "agentEnvironment.skills.nameInvalid":
    "请使用小写字母、数字和单个连字符，最多 64 个字符。",
  "agentEnvironment.skills.descriptionRequired": "请输入一行描述。",
  "agentEnvironment.skills.descriptionInvalid":
    "描述须为一行，最多 1,024 个字符。",
  "agentEnvironment.skills.bodyInvalid": "指令最多 64 KiB。",
  "agentEnvironment.skills.invalid": "技能无效，请检查名称、描述和指令。",
  "agentEnvironment.skills.limitExceeded":
    "已达到智能体技能上限（每个工作区 100 个，启用总量 1 MiB）。",
  "agentEnvironment.skills.conflict":
    "该技能在你打开后已被修改，或名称已被占用。请关闭后重新打开查看最新内容。",
  "agentEnvironment.skills.notFound": "该技能已不存在。",
  "agentEnvironment.skills.unavailable": "此部署不支持智能体技能。",
  "agentEnvironment.skills.forbidden": "只有工作区管理员可以修改智能体技能。",
  "agentEnvironment.skills.saveFailed": "无法保存更改，请重试。",
  "agentEnvironment.agentsTitle": "可用的智能体",
  "agentEnvironment.agentsDescription":
    "选择成员可以用来启动会话的智能体。关闭某个智能体后，正在运行的会话会继续运行。",
  "agentEnvironment.agentsDataUseNote":
    "其模型提供方可能使用会话发送的内容训练模型。",
  "agentEnvironment.agentsDataUseTitle": "开启 {agent}？",
  "agentEnvironment.agentsDataUseBody":
    "该智能体的模型提供方可能使用其会话发送的提示词、代码、文件和上下文以及返回的回复来训练其模型。开启它即表示你作为管理员代表工作区确认这一点。",
  "agentEnvironment.agentsDataUseConfirm": "确认并开启",
  "agentEnvironment.agentsSaved": "可用的智能体已更新",
  "agentEnvironment.agentsSaveFailed": "无法更新可用的智能体，请重试。",
  "agentEnvironment.githubCliLabel": "GitHub CLI（gh）",
  "agentEnvironment.githubCliHelp":
    "关闭后，此工作区的所有智能体会话（包括正在运行的会话）都将无法使用 gh；推送到会话分支的 Git 操作和 bex 的拉取请求工具仍可正常使用。",
  "agentEnvironment.githubCliTurnedOn": "已为智能体会话开启 GitHub CLI",
  "agentEnvironment.githubCliTurnedOff": "已为智能体会话关闭 GitHub CLI",
  "agentEnvironment.githubCliSaveFailed": "无法更改 GitHub CLI 设置，请重试。",
  "agentEnvironment.githubCliMandatoryLabel": "强制保持关闭",
  "agentEnvironment.githubCliMandatoryHelp":
    "在 GitHub CLI 关闭期间生效：此时任何自动化或会话都无法重新开启 gh。",
  "agentEnvironment.githubCliMandatoryTurnedOn": "已强制保持 GitHub CLI 关闭",
  "agentEnvironment.githubCliMandatoryTurnedOff":
    "已取消强制保持 GitHub CLI 关闭",
  "agentEnvironment.githubCliMandatorySaveFailed":
    "无法更改是否强制保持 GitHub CLI 关闭，请重试。",
  "agentEnvironment.githubCliAutomationsLabel": "自动化的 GitHub CLI",
  "agentEnvironment.githubCliAutomationsHelp":
    "自动化启动的会话所用的 gh，除非某个自动化自行设置。“继承”跟随上方的开关。",
  "agentEnvironment.githubCliAutomationsInherited":
    "自动化现在继承 GitHub CLI 设置",
  "agentEnvironment.githubCliAutomationsTurnedOn": "已为自动化开启 GitHub CLI",
  "agentEnvironment.githubCliAutomationsTurnedOff": "已为自动化关闭 GitHub CLI",
  "agentEnvironment.githubCliAutomationsSaveFailed":
    "无法更改自动化的 GitHub CLI，请重试。",
  "agentEnvironment.githubCliAutomationsLocked":
    "已强制保持 GitHub CLI 关闭，因此自动化无法开启 gh。",
  "agentEnvironment.modelsTitle": "成员可选的模型",
  "agentEnvironment.modelsDescription":
    "选择成员在会话、消息和自动化中可以选用的平台模型：全部模型，或按模型、按提供商只允许其中一部分。已在使用被你关闭的模型的会话或自动化，会从下一轮起改用默认模型。",
  "agentEnvironment.modelsDefaultLocked":
    "平台的默认模型始终保持开启，因为会话会回退到它。",
  "agentEnvironment.modelsNew": "目录中新增",
  "agentEnvironment.modelsTurnedOn": "已为成员开启 {model}",
  "agentEnvironment.modelsTurnedOff": "已为成员关闭 {model}",
  "agentEnvironment.modelsInvalid":
    "无法更新模型：平台的默认模型必须保持开启，且列表只能包含平台目录中的模型。请刷新页面查看当前目录。",
  "agentEnvironment.modelsSaveFailed": "无法更新成员可选的模型，请重试。",
  "agentEnvironment.modelsFilterLabel": "筛选成员可选用的模型的方式",
  "agentEnvironment.modelsAll": "全部模型",
  "agentEnvironment.modelsByModel": "按模型",
  "agentEnvironment.modelsByProvider": "按提供商",
  "agentEnvironment.modelsAllHelp":
    "成员可以选用所有平台模型，包括之后加入平台的模型。若要关闭某些模型，请按模型或按提供商筛选。",
  "agentEnvironment.modelsByModelHelp":
    "成员只能选用此处开启的模型。之后加入平台的模型会保持关闭，直到你将其开启，即使此处的模型已全部开启。",
  "agentEnvironment.modelsByProviderHelp":
    "成员可以选用你允许的提供商的所有模型，包括之后加入平台的模型。其他提供商的模型保持关闭。",
  "agentEnvironment.modelsProviderDefault": "{model}（默认模型，始终开启）",
  "agentEnvironment.modelsProviderLastLocked":
    "至少保留一个允许的提供商。若只提供默认模型，请改为按模型筛选。",
  "agentEnvironment.modelsProviderTurnedOn": "已为成员开启 {provider} 的模型",
  "agentEnvironment.modelsProviderTurnedOff": "已为成员关闭 {provider} 的模型",
  "agentEnvironment.modelsAllowedAll":
    "成员现在可以从所有模型中选用，包括之后加入平台的模型",
  "agentEnvironment.modelsFilteredByProvider":
    "成员现在从你允许的提供商的模型中选用",
  "agentEnvironment.modelsFilteredByModel": "成员现在从你允许的模型中选用",
  "agentEnvironment.modelsProvidersInvalid":
    "无法更新提供商：列表必须至少包含一个平台目录中的提供商。请刷新页面查看当前目录。",
  "agentEnvironment.modelsAllowAllInvalid":
    "无法更改成员可选的模型：此工作区已不再使用平台模型目录。请刷新页面查看当前设置。",
  "agentEnvironment.modelOffOption": "{model}（已关闭）",
  "agentEnvironment.modelDefaultOffNote":
    "{model} 已关闭，因此未指定模型的会话和自动化将使用平台默认模型 {fallback}，直到管理员选择一个已开启的模型，或重新开启 {model}。",
  "agentEnvironment.modelDefaultRetiredNote":
    "{model} 已不在平台目录中，因此未指定模型的会话和自动化将使用平台默认模型 {fallback}，直到管理员选择其他模型。",
  "agentEnvironment.idleTimeoutTitle": "空闲超时",
  "agentEnvironment.idleTimeoutDescription":
    "会话的沙箱在其轮次结束或最后一个编辑器断开后保持运行的时长。向已关闭的会话发送消息会启动一个新的沙箱并继续对话。自动化的会话以及由其他会话启动的会话，其沙箱会在轮次结束后立即关闭。",
  "agentEnvironment.idleTimeoutLabel": "分钟",
  "agentEnvironment.idleTimeoutSave": "保存超时",
  "agentEnvironment.idleTimeoutHelp":
    "{min} 到 {max} 分钟。未设置的工作区使用 {min} 分钟。",
  "agentEnvironment.idleTimeoutInvalid":
    "请输入 {min} 到 {max} 之间的整数分钟数。",
  "agentEnvironment.idleTimeoutEnterpriseOnly":
    "只有 Enterprise 工作区可以更改空闲超时。",
  "agentEnvironment.idleTimeoutSaved": "空闲超时已设为 {minutes} 分钟",
  "agentEnvironment.idleTimeoutSaveFailed": "无法保存空闲超时，请重试。",
};

export default zhAgentEnvironment;

import type { TranslationEntry } from "@/i18n";

const zhSandboxGroups: Record<string, TranslationEntry> = {
  "sandboxGroups.createTitle": {
    message: "新建沙箱组",
    description:
      "Title of the new-sandbox-group dialog and its entry in the + New menus",
  },
  "sandboxGroups.createDescription": {
    message:
      "沙箱组限制其中同时处于活动状态的沙箱数量。沙箱组名称在你的工作区内必须唯一。",
    description: "New-sandbox-group dialog description",
  },
  "sandboxGroups.fieldName": {
    message: "名称",
    description: "New-sandbox-group dialog name field label",
  },
  "sandboxGroups.fieldNamePlaceholder": {
    message: "为你的沙箱组输入唯一名称",
    description: "Placeholder for the new sandbox group's name",
  },
  "sandboxGroups.projectAssignmentDescription": {
    message: "创建后将此沙箱组添加到项目和环境中。",
    description:
      "Description for the Project/Environment selector on the New Sandbox Group page",
  },
  "sandboxGroups.createCancel": {
    message: "取消",
    description: "Cancel button of the new-sandbox-group page",
  },
  "sandboxGroups.createSubmit": {
    message: "创建沙箱组",
    description: "Submit button of the new-sandbox-group page",
  },
  "sandboxGroups.createError": {
    message: "无法创建沙箱组。要重试吗？",
    description: "Error shown when creating a sandbox group fails",
  },
  "sandboxGroups.errorNameTaken": {
    message: "名称已被使用",
    description:
      "Inline error under the name field when the group name is already taken",
  },
  "sandboxGroups.errorNameInvalid": {
    message:
      "沙箱组名称必须为 1 到 {max} 个字符，且不能以空格开头或结尾，也不能包含控制字符。",
    description: "Inline error under the name field when the name is refused",
  },
  "sandboxGroups.errorLimitReached_other": {
    message: "此工作区的沙箱组数量已达上限（{count} 个）。",
    description:
      "Inline alert when the workspace is at its sandbox group limit",
  },
  "sandboxGroups.errorLimitReachedGeneric": {
    message: "此工作区的沙箱组数量已达上限。",
    description:
      "Inline alert for the sandbox group limit when the server names no number",
  },
  "sandboxGroups.errorLimitTitle": {
    message: "已达沙箱组上限",
    description: "Heading of the inline sandbox-group-limit alert",
  },
  "sandboxGroups.errorPaymentTitle": {
    message: "需要付款方式",
    description: "Heading of the inline payment-method-required alert",
  },
  "sandboxGroups.errorPaymentRequired": {
    message: "请为此工作区添加付款方式以创建沙箱。",
    description:
      "Inline alert when creating a sandbox group requires a payment method",
  },
  "sandboxGroups.addPaymentMethodAction": {
    message: "添加付款方式",
    description: "Link button to workspace billing to add a payment method",
  },
  "sandboxGroups.previewBadge": {
    message: "预览",
    description: "Badge labeling the decorative sandbox group preview panel",
  },
  "sandboxGroups.createdTitle": {
    message: "沙箱组已创建",
    description: "Toast shown once a sandbox group has been created",
  },
  "sandboxGroups.createdDescription": {
    message:
      "{name} 已就绪。在其中创建沙箱时，请将其 ID 作为 sandboxGroupId 传入。",
    description: "Dialog description once a sandbox group has been created",
  },
  "sandboxGroups.createdDone": {
    message: "完成",
    description: "Button that closes the created-sandbox-group confirmation",
  },
  "sandboxGroups.fieldId": {
    message: "ID",
    description: "Label of the new sandbox group's ID in the confirmation",
  },
  "sandboxGroups.fieldDefault": {
    message: "默认组",
    description:
      "Label of the confirmation row that says whether the group is the workspace's default",
  },
  "sandboxGroups.defaultYes": {
    message: "是",
    description: "The created group is the workspace's default sandbox group",
  },
  "sandboxGroups.defaultNo": {
    message: "否",
    description:
      "The created group is not the workspace's default sandbox group",
  },
  "sandboxGroups.fieldConcurrencyLimit": {
    message: "并发上限",
    description:
      "Label of the confirmation row with the most active sandboxes the group allows",
  },
  "sandboxGroups.copyId": {
    message: "复制沙箱组 ID",
    description: "Accessible label of the copy button next to the group's ID",
  },
  "sandboxGroups.copied": {
    message: "已复制沙箱组 ID",
    description: "Toast after copying the sandbox group ID",
  },
  "sandboxGroups.copyError": {
    message: "无法复制沙箱组 ID",
    description: "Toast when copying the sandbox group ID fails",
  },
  "sandboxGroups.environmentLoading": {
    message: "正在加载环境",
    description:
      "Accessible name of the loading placeholder shown where the new-sandbox-group dialog's Environment select will appear",
  },
  "sandboxGroups.environmentsError": {
    message: "无法加载你的环境。你仍然可以不指定环境来创建沙箱组。",
    description:
      "Shown in the new-sandbox-group dialog when the workspace's environments could not be read; the group can still be created without one",
  },
  "sandboxGroups.errorEnvironmentGone": {
    message: "该环境已不存在。请选择其他环境或不选择环境。",
    description:
      "Inline error under the Environment select when the chosen environment was deleted before the group was created",
  },
  "sandboxGroups.pageTitle": {
    message: "沙箱组",
    description: "Heading for the workspace sandbox groups page",
  },
  "sandboxGroups.pageDescription": {
    message: "管理每个沙箱组的并发上限与出站代理凭据。",
    description: "Subtitle for the workspace sandbox groups page",
  },
  "sandboxGroups.resourceType": {
    message: "沙箱组",
    description: "Singular resource type name for a sandbox group",
  },
  "sandboxGroups.backToList": {
    message: "返回沙箱组列表",
    description:
      "Accessible label of the back link on a sandbox group detail page",
  },
  "sandboxGroups.defaultBadge": {
    message: "默认",
    description: "Badge indicating the workspace default sandbox group",
  },
  "sandboxGroups.statusReady": {
    message: "就绪",
    description:
      "Status of a sandbox group row in a project environment's resource table; Render shows every group as Ready",
  },
  "sandboxGroups.listLoadError": {
    message: "无法加载沙箱组，请重试。",
    description: "Error state when loading sandbox groups fails",
  },
  "sandboxGroups.listEmptyTitle": {
    message: "暂无沙箱组",
    description: "Empty state heading when the workspace has no sandbox groups",
  },
  "sandboxGroups.listEmptyDescription": {
    message: "创建一个沙箱组来设置并发上限并配置出站代理凭据。",
    description: "Empty state body when the workspace has no sandbox groups",
  },
  "sandboxGroups.manageCredentialsButton": {
    message: "凭据",
    description:
      "Button on each sandbox group row linking to its detail and credentials",
  },
  "sandboxGroups.detailLoadError": {
    message: "无法加载此沙箱组，请重试。",
    description: "Error state when loading a single sandbox group fails",
  },
  "sandboxGroups.credColActions": {
    message: "操作",
    description: "Table column header for row actions",
  },
  "sandboxGroups.credPageDescription": {
    message:
      "保护密钥安全。凭据代理会为此组中每个沙盒发出的匹配出站请求添加凭据，因此沙盒代码永远看不到它们。",
    description:
      "Sentence under the Credentials page's heading (Render's Credential Brokering)",
  },
  "sandboxGroups.credRules": {
    message: "规则",
    description: "Heading of the Credentials page's list of traffic rules",
  },
  "sandboxGroups.credAddRule": {
    message: "添加规则",
    description: "Button that starts a new traffic rule",
  },
  "sandboxGroups.credLimitReached": {
    message: "此组已达到 {max} 条规则的上限。",
    description: "Notice when a sandbox group has as many rules as it may hold",
  },
  "sandboxGroups.credSaved": {
    message: "凭据已保存。",
    description: "Toast after a rule was saved",
  },
  "sandboxGroups.credRestored": {
    message: "凭据版本已恢复。",
    description: "Toast after a credential version was restored",
  },
  "sandboxGroups.credDeleted": {
    message: "凭据已删除。",
    description: "Toast after a credential was deleted",
  },
  "sandboxGroups.credLoadError": {
    message: "无法加载凭据。",
    description: "Error when a sandbox group's credentials could not be read",
  },
  "sandboxGroups.credEmptyTitle": {
    message: "暂无规则",
    description:
      "Empty state heading when a sandbox group has no traffic rules",
  },
  "sandboxGroups.credEmptyAdmin": {
    message: "添加规则以选择哪些出站请求接收凭据。",
    description: "Empty state sentence for a caller who can add rules",
  },
  "sandboxGroups.credEmptyReadOnly": {
    message: "请让工作区管理员为此沙盒组添加规则。",
    description: "Empty state sentence for a caller who cannot add rules",
  },
  "sandboxGroups.credNoViewPermission": {
    message: "你没有权限查看此沙盒组的凭据。",
    description:
      "Shown in place of the rules to a caller who may not read them",
  },
  "sandboxGroups.credDisabled": {
    message: "已禁用",
    description: "Badge on a rule that is turned off",
  },
  "sandboxGroups.credEnabled": {
    message: "已启用",
    description:
      "Accessible name of the switch in Edit's side panel that turns a rule on",
  },
  "sandboxGroups.credAllMethods": {
    message: "全部方法",
    description: "Badge shown when a credential matches all HTTP methods",
  },
  "sandboxGroups.credAllPaths": {
    message: "全部路径",
    description: "Badge shown when a credential matches all request paths",
  },
  "sandboxGroups.credActionsLabel": {
    message: "{id} 的操作",
    description: "Accessible label of a rule's menu",
  },
  "sandboxGroups.credMenuHistory": {
    message: "版本历史",
    description: "Rule menu item that opens its version history",
  },
  "sandboxGroups.credMenuEdit": {
    message: "编辑凭据",
    description: "Rule menu item that opens Edit",
  },
  "sandboxGroups.credMenuDelete": {
    message: "删除凭据",
    description:
      "Rule menu item, and the confirm button, that delete a credential",
  },
  "sandboxGroups.credDeleteTitle": {
    message: "删除凭据？",
    description: "Title of the confirmation that deletes a credential",
  },
  "sandboxGroups.credDeleteBody": {
    message: "匹配的请求将不再接收此凭据。其保留的版本也将被删除。",
    description: "Body of the confirmation that deletes a credential",
  },
  "sandboxGroups.credDeleteError": {
    message: "无法删除凭据。请重试。",
    description: "Fallback when deleting a credential fails",
  },
  "sandboxGroups.credNewRuleTitle": {
    message: "新建规则",
    description:
      "Title of the rule dialog's first step, where a provider is chosen",
  },
  "sandboxGroups.credStepProviderHelp": {
    message: "这是哪种凭据？",
    description: "First step of New Traffic Rule: choosing a provider",
  },
  "sandboxGroups.credPresetCustom": {
    message: "自定义",
    description: "The provider choice for any other API",
  },
  "sandboxGroups.credStepBasics": {
    message: "基本信息",
    description: "Step of the rule dialog: the credential's id and secret",
  },
  "sandboxGroups.credStepBasicsHelp": {
    message: "为凭据命名并添加其密钥值。",
    description: "Sentence under the Basics step's heading",
  },
  "sandboxGroups.credStepMatching": {
    message: "流量匹配",
    description: "Step of the rule dialog: which requests the rule matches",
  },
  "sandboxGroups.credStepMatchingHelp": {
    message: "选择应接收凭据的请求。",
    description: "Sentence under the Traffic Matching step's heading",
  },
  "sandboxGroups.credStepInjection": {
    message: "凭据注入",
    description:
      "Step of the rule dialog: how the secret is added to a request",
  },
  "sandboxGroups.credStepInjectionHelp": {
    message: "选择要添加到匹配请求中的值。",
    description: "Sentence under the Credential Injection step's heading",
  },
  "sandboxGroups.credStepReview": {
    message: "摘要",
    description: "Last step of New Traffic Rule",
  },
  "sandboxGroups.credStepReviewHelp": {
    message: "检查并创建你的流量匹配规则。",
    description: "Sentence under the Summary step's heading",
  },
  "sandboxGroups.credSetUpProvider": {
    message: "设置 {provider}",
    description: "Basics step heading after choosing a provider preset",
  },
  "sandboxGroups.credSetUpCustom": {
    message: "设置凭据",
    description: "Basics step heading after choosing Custom",
  },
  "sandboxGroups.credSetUpKeys": {
    message: "前往<a>{name}</a>创建 API 密钥，然后在此处提供。",
    description:
      "Basics' sentence after choosing a preset; <a> links to the page where the provider's keys are made, which {name} names",
  },
  "sandboxGroups.credKeysBex": {
    message: "bex 账户设置",
    description:
      "The page of bex's account settings where API keys are made, linked from the bex API preset",
  },
  "sandboxGroups.credKeysOpenAI": {
    message: "OpenAI 控制台",
    description:
      "OpenAI's page where API keys are made, linked from the ChatGPT preset",
  },
  "sandboxGroups.credKeysGoogle": {
    message: "Google AI Studio",
    description:
      "Google's page where API keys are made, linked from the Google preset",
  },
  "sandboxGroups.credKeysAnthropic": {
    message: "Claude Console",
    description:
      "Anthropic's page where API keys are made, linked from the Anthropic preset",
  },
  "sandboxGroups.credKeysGithub": {
    message: "GitHub 令牌设置",
    description:
      "GitHub's page where tokens are made, linked from the GitHub preset",
  },
  "sandboxGroups.credFieldId": {
    message: "凭据 ID",
    description: "Form label for credential ID",
  },
  "sandboxGroups.credRequired": {
    message: "必填",
    description: "Error under a required field left empty",
  },
  "sandboxGroups.credIdInvalid": {
    message: "请使用 URL 安全字符；ID 不能以 rnd- 开头。",
    description: "Error under an invalid credential id",
  },
  "sandboxGroups.credReplaceSecret": {
    message: "替换密钥值",
    description: "Checkbox in Edit that reveals a new secret value",
  },
  "sandboxGroups.credFieldSecret": {
    message: "密钥值",
    description: "Label of the write-only secret value",
  },
  "sandboxGroups.credSecretHelp": {
    message: "值为只写，无法检索。允许使用空值。",
    description: "Help under the secret value",
  },
  "sandboxGroups.credSecretInvalid": {
    message: "最多 5 KiB，且不含换行符或空字符。",
    description:
      "Error under a secret value that is too long or has line breaks",
  },
  "sandboxGroups.credHostName": {
    message: "主机名",
    description:
      "Label of the host a rule matches, and its Summary and version history row",
  },
  "sandboxGroups.credHostHelp": {
    message: "精确的公共主机名，不含协议、端口或通配符。",
    description: "Help under the host name",
  },
  "sandboxGroups.credHostReadOnlyHelp": {
    message: "更改域名需要管理密钥的权限。",
    description:
      "Help under the read-only host name for a caller who cannot change it",
  },
  "sandboxGroups.credHostInvalid": {
    message: "请输入不含协议、端口或通配符的主机名。",
    description: "Error under an invalid host name",
  },
  "sandboxGroups.credAdditionalConditions": {
    message: "附加条件",
    description:
      "Heading over the methods and paths a rule matches, and the Summary section showing them",
  },
  "sandboxGroups.credMethodsLegend": {
    message: "HTTP 方法",
    description: "Legend of the HTTP method checkboxes",
  },
  "sandboxGroups.credMethodsHelp": {
    message: "选择哪些请求方法可以使用此凭据。",
    description: "Help under the HTTP methods legend",
  },
  "sandboxGroups.credPaths": {
    message: "路径",
    description:
      "Label of the paths a rule matches, and its Summary and version history row",
  },
  "sandboxGroups.credPathsHelp": {
    message: "每行一个路径。留空则允许所有路径。",
    description: "Help under the paths",
  },
  "sandboxGroups.credPathsInvalid": {
    message: "请使用以 / 开头的路径，可用通配符匹配请求路径中的一个或多个段",
    description: "Error under paths that are not exact absolute paths",
  },
  "sandboxGroups.credPathExamples": {
    message: "路径示例",
    description:
      "Accessible name and title of the popover explaining path wildcards",
  },
  "sandboxGroups.credPathExamplesHelp": {
    message: "路径可以使用通配符匹配请求路径中的一个或多个段。",
    description: "First sentence of the Path examples popover",
  },
  "sandboxGroups.credPathExamplesPath": {
    message: "路径",
    description: "Column header of the Path examples table: the path",
  },
  "sandboxGroups.credPathExamplesDescription": {
    message: "说明",
    description:
      "Column header of the Path examples table: what the path matches",
  },
  "sandboxGroups.credPathExampleExact": {
    message: "匹配路径恰好为 <c>/user</c> 的请求。",
    description: "Path examples row; <c> marks a path, kept as it is",
  },
  "sandboxGroups.credPathExampleOne": {
    message:
      "匹配在 <c>/users</c> 与 <c>/repos</c> 之间恰好有一个段的请求（例如 <c>/users/example/repos</c>）。",
    description: "Path examples row; <c> marks a path, kept as it is",
  },
  "sandboxGroups.credPathExampleMany": {
    message: "匹配在 <c>/users</c> 与 <c>/repos</c> 之间有一个或多个段的请求。",
    description: "Path examples row; <c> marks a path, kept as it is",
  },
  "sandboxGroups.credValues": {
    message: "值",
    description:
      "Legend over the injection type, name and template, and the Summary section showing them",
  },
  "sandboxGroups.credValuesHelp": {
    message: "在密钥所在的位置使用 {token}，例如 Bearer {token}。",
    description:
      "Sentence under the Values legend; {token} is the secret placeholder",
  },
  "sandboxGroups.credInjectionType": {
    message: "注入类型",
    description: "Hidden label of the injection type select",
  },
  "sandboxGroups.credInjectionHeader": {
    message: "请求头",
    description: "Injection type: an HTTP header",
  },
  "sandboxGroups.credInjectionBasic": {
    message: "Basic 认证",
    description: "Injection type: HTTP Basic authentication",
  },
  "sandboxGroups.credInjectionCookie": {
    message: "Cookie 项",
    description: "Injection type option for HTTP cookie",
  },
  "sandboxGroups.credInjectionQuery": {
    message: "查询参数",
    description: "Injection type: a URL query parameter",
  },
  "sandboxGroups.credHeaderName": {
    message: "请求头名称",
    description:
      "Hidden label and placeholder of the header a Header injection sets",
  },
  "sandboxGroups.credCookieName": {
    message: "Cookie 名称",
    description:
      "Hidden label and placeholder of the cookie a Cookie injection sets",
  },
  "sandboxGroups.credQueryName": {
    message: "查询参数名称",
    description:
      "Hidden label and placeholder of the parameter a Query parameter injection sets",
  },
  "sandboxGroups.credTemplate": {
    message: "值模板",
    description:
      "Hidden label of the value template, and its version history row",
  },
  "sandboxGroups.credTemplateInvalid": {
    message: "最多包含 5 次 {token}，且不含其他替换。",
    description:
      "Error under an invalid value template; {token} is the secret placeholder",
  },
  "sandboxGroups.credCurrentSecret": {
    message: "当前密钥值",
    description: "Note in Edit that the stored secret stays",
  },
  "sandboxGroups.credMethods": {
    message: "方法",
    description:
      "Summary and version history row: the HTTP methods a rule matches",
  },
  "sandboxGroups.credRequestsMatching": {
    message: "匹配的请求",
    description: "Summary section: the host a rule matches",
  },
  "sandboxGroups.credEdit": {
    message: "编辑",
    description: "Button on each Summary section that returns to its step",
  },
  "sandboxGroups.credEditRequestsMatching": {
    message: "编辑匹配的请求",
    description:
      "Accessible name of the Summary's Edit button for Requests matching",
  },
  "sandboxGroups.credEditAdditionalConditions": {
    message: "编辑附加条件",
    description:
      "Accessible name of the Summary's Edit button for Additional conditions",
  },
  "sandboxGroups.credEditValues": {
    message: "编辑值",
    description: "Accessible name of the Summary's Edit button for Values",
  },
  "sandboxGroups.credBack": {
    message: "返回",
    description: "Button that returns to the previous step",
  },
  "sandboxGroups.credContinue": {
    message: "继续",
    description: "Button that checks a step and opens the next",
  },
  "sandboxGroups.credCreateRule": {
    message: "创建规则",
    description: "Button on Summary that creates the rule",
  },
  "sandboxGroups.credSave": {
    message: "保存",
    description: "Button that saves an edited credential",
  },
  "sandboxGroups.credSaveError": {
    message: "无法保存凭据。请检查配置和你的权限，然后重试。",
    description: "Fallback when saving a credential fails",
  },
  "sandboxGroups.credDiscardTitle": {
    message: "放弃未保存的更改？",
    description: "Title asking before a dirty credential dialog closes",
  },
  "sandboxGroups.credDiscardBody": {
    message: "你对此凭据的更改尚未保存。",
    description: "Body asking before a dirty credential dialog closes",
  },
  "sandboxGroups.credKeepEditing": {
    message: "继续编辑",
    description: "Button that returns to the credential dialog",
  },
  "sandboxGroups.credDiscard": {
    message: "放弃",
    description: "Button that closes the credential dialog without saving",
  },
  "sandboxGroups.credUnsavedLabel": {
    message: "凭据",
    description:
      "What the page's unsaved-changes warning names while a credential dialog has changes",
  },
  "sandboxGroups.credUpdatedOn": {
    message: "更新于 {date}",
    description:
      "Date the edited credential last changed, in Edit's side panel",
  },
  "sandboxGroups.credNoVersion": {
    message: "没有可用版本",
    description: "Edit's side panel when the credential has no version",
  },
  "sandboxGroups.credSettingsNav": {
    message: "凭据设置",
    description: "Accessible name of Edit's step navigation",
  },
  "sandboxGroups.credHistoryLabel": {
    message: "{id} 的历史记录",
    description: "Accessible name of a credential's version history",
  },
  "sandboxGroups.credHistoryDescription": {
    message: "凭据配置和版本历史。密钥值从不显示。",
    description: "Sentence under the version history's title",
  },
  "sandboxGroups.credInjection": {
    message: "注入",
    description: "Version history row: how a credential is injected",
  },
  "sandboxGroups.credHistoryError": {
    message: "无法加载版本历史。",
    description: "Version history when its versions could not be read",
  },
  "sandboxGroups.credVersionsHeading": {
    message: "版本",
    description: "Heading of a credential's retained versions",
  },
  "sandboxGroups.credVersionsHelp": {
    message: "恢复会使用所选版本的配置和密钥值创建一个新修订。",
    description: "Sentence under the Versions heading",
  },
  "sandboxGroups.credNoVersions": {
    message: "没有保留的版本。",
    description: "Version history with no retained versions",
  },
  "sandboxGroups.credVersion": {
    message: "版本 {version}",
    description: "A retained version",
  },
  "sandboxGroups.credVersionCurrent": {
    message: "版本 {version}（当前）",
    description: "The version a credential is on",
  },
  "sandboxGroups.credRestoreVersion": {
    message: "恢复版本 {version}",
    description: "Button that restores a version",
  },
  "sandboxGroups.credFingerprint": {
    message: "指纹：{fingerprint}",
    description: "A version's fingerprint",
  },
  "sandboxGroups.credRestoredFrom": {
    message: "从版本 {version} 恢复",
    description: "The version a restored version was copied from",
  },
  "sandboxGroups.credRestoreTitle": {
    message: "恢复版本 {version}？",
    description: "Title of the confirmation that restores a version",
  },
  "sandboxGroups.credRestoreBody": {
    message: "这将替换 {id} 的当前配置和密钥。匹配的请求将使用恢复的凭据。",
    description: "Body of the confirmation that restores a version",
  },
  "sandboxGroups.credRestoreConfirm": {
    message: "恢复版本",
    description: "Button that confirms a restore",
  },
  "sandboxGroups.credRestoreError": {
    message:
      "无法恢复此版本。它可能已不再保留。请关闭并重新打开版本历史以刷新。",
    description: "Fallback when restoring a version fails",
  },
  "sandboxGroups.credErrorExists": {
    message: "此沙箱组中已存在 ID 为“{id}”的凭据。",
    description: "Inline error when creating a duplicate credential ID",
  },
  "sandboxGroups.credErrorBusy": {
    message: "该沙箱组有另一项凭据更新正在进行，请稍后重试。",
    description:
      "Error when concurrent credential writes contend on the group lock",
  },
  "sandboxGroups.credErrorUnavailable": {
    message: "凭据存储当前不可用。",
    description:
      "Error when OpenBao credential storage is unconfigured or unreachable",
  },
  "sandboxGroups.credErrorVersionNotFound": {
    message: "该凭据版本已不再保留。",
    description: "Error when restoring an evicted or unknown version",
  },
};

export default zhSandboxGroups;

import type { TranslationEntry } from "@/i18n";

const zhBlueprints: Record<string, TranslationEntry> = {
  "blueprints.resourceType": {
    message: "蓝图",
    description: "Blueprint resource type used in document titles",
  },
  // --- List page ---
  "blueprints.pageTitle": {
    message: "蓝图",
    description: "Blueprints list page heading and document title",
  },
  "blueprints.cardTitle": {
    message: "蓝图",
    description: "Blueprints table card title",
  },
  "blueprints.colName": {
    message: "名称",
    description:
      "Blueprints table column header — blueprint name (derived from repo)",
  },
  "blueprints.colRepo": {
    message: "仓库",
    description: "Blueprints table column header — source repo URL",
  },
  "blueprints.colBranch": {
    message: "分支",
    description: "Blueprints table column header — tracked branch",
  },
  "blueprints.colStatus": {
    message: "状态",
    description: "Blueprints table column header",
  },
  "blueprints.colUpdated": {
    message: "最近更新",
    description: "Blueprints table column header — updatedAt relative age",
  },
  // --- Create action ---
  "blueprints.createButton": {
    message: "新建蓝图实例",
    description: "Button label that opens the New Blueprint dialog",
  },
  "blueprints.createTitle": {
    message: "新建蓝图实例",
    description: "New Blueprint page title",
  },
  "blueprints.createDescription": {
    message: "连接一个包含 render.yaml 的仓库，创建并同步整套服务堆栈。",
    description: "New Blueprint page subtitle under the title",
  },
  "blueprints.createSourceTitle": {
    message: "连接仓库",
    description:
      "New Blueprint page — heading above the GitHub/Public Git source tabs (Render parity)",
  },
  "blueprints.createBranchLabel": {
    message: "分支",
    description: "New Blueprint page — branch combobox label",
  },
  "blueprints.createBranchPlaceholder": {
    message: "main",
    description: "New Blueprint page — branch combobox placeholder",
  },
  "blueprints.createBranchHint": {
    message: "包含 render.yaml 文件的仓库分支。",
    description: "New Blueprint page — branch field helper text",
  },
  "blueprints.createPathLabel": {
    message: "蓝图路径",
    description: "New Blueprint page — render.yaml path input label",
  },
  "blueprints.createNamePlaceholder": {
    message: "my-stack",
    description: "New Blueprint page — blueprint name placeholder",
  },
  "blueprints.createPathPlaceholder": {
    message: "render.yaml",
    description: "New Blueprint page — manifest path placeholder",
  },
  "blueprints.createPathHint": {
    message:
      "蓝图文件在仓库中的路径——任何 .yaml/.yml 文件均可（例如 infra/bex/stack.yaml）。默认为仓库根目录下的 render.yaml。",
    description: "New Blueprint page — manifest path helper text",
  },
  "blueprints.createNameLabel": {
    message: "蓝图名称",
    description: "New Blueprint page — name input label",
  },
  "blueprints.createNameTaken": {
    message: "此工作区中已有名为 {name} 的蓝图。请换一个名称。",
    description:
      "New Blueprint page — shown under the name field when Deploy was refused because an approved Blueprint already has the name (w8/250)",
  },
  "blueprints.createAction": {
    message: "部署蓝图",
    description: "New Blueprint dialog submit button label",
  },
  "blueprints.createCancel": {
    message: "取消",
    description: "New Blueprint dialog cancel button label",
  },
  "blueprints.createSuccess": {
    message: "蓝图已创建",
    description: "Toast shown after a successful createBlueprint call",
  },
  "blueprints.createError": {
    message: "蓝图创建失败",
    description: "Toast shown when createBlueprint returns an error",
  },
  // --- Pre-create review (Render's "Review Blueprint configurations") ---
  "blueprints.previewTitle": {
    message: "预览蓝图配置",
    description:
      "New Blueprint page — heading of the pre-create fetch + validate section",
  },
  "blueprints.previewSelectSource": {
    message: "选择仓库与分支后，可在部署前预览蓝图文件。",
    description: "Review section placeholder before a source is chosen",
  },
  "blueprints.previewLoading": {
    message: "正在从仓库获取 {path}…",
    description: "Review section loading text while the manifest is fetched",
  },
  "blueprints.previewNotFoundTitle": {
    message: "未找到蓝图文件",
    description: "Review section error title when the manifest fetch fails",
  },
  "blueprints.previewNotFoundBody": {
    message: "在 {branch} 分支上未找到蓝图文件 {path}。",
    description:
      "Review section fallback error body when the backend returns no message",
  },
  "blueprints.previewFileNotFoundTitle": {
    message: "未找到 Blueprint 文件",
    description:
      "Preview failure title: the repo and branch resolved, the file did not",
  },
  "blueprints.previewFileNotFoundBody": {
    message:
      "分支 {branch} 上不存在 {path}。请检查路径，或将该文件提交到该分支。",
    description: "Preview failure body for file_not_found",
  },
  "blueprints.previewFileTooLargeTitle": {
    message: "Blueprint 文件过大",
    description: "Preview failure title for file_too_large",
  },
  "blueprints.previewFileTooLargeBody": {
    message:
      "{path} 超过 1 MiB 的 Blueprint 大小上限。请将其缩小到上限以下，然后重试。",
    description: "Preview failure body for file_too_large",
  },
  "blueprints.previewBranchNotFoundTitle": {
    message: "未找到分支",
    description: "Preview failure title for branch_not_found",
  },
  "blueprints.previewBranchNotFoundBody": {
    message: "该仓库中不存在分支 {branch}。",
    description: "Preview failure body for branch_not_found",
  },
  "blueprints.previewRepoNotFoundTitle": {
    message: "未找到仓库",
    description: "Preview failure title for repo_not_found_or_no_access",
  },
  "blueprints.previewRepoNotFoundBody": {
    message:
      "该仓库不存在，或 bex 的 GitHub 应用无权访问。请检查仓库以及该应用被授予的仓库范围。",
    description: "Preview failure body for repo_not_found_or_no_access",
  },
  "blueprints.previewAccessDeniedTitle": {
    message: "访问被拒绝",
    description: "Preview failure title for access_denied",
  },
  "blueprints.previewAccessDeniedBody": {
    message: "bex 的 GitHub 应用无权读取该仓库。请重新检查安装及其授权的仓库。",
    description: "Preview failure body for access_denied",
  },
  "blueprints.previewPublicRepoNotFoundBody": {
    message:
      "该仓库在 {host} 上不存在，或不是公开仓库。bex 在该平台上只从公开仓库读取 Blueprint。",
    description:
      "Preview failure body for repo_not_found_or_no_access on gitlab.com or bitbucket.org, read anonymously; {host} is that host",
  },
  "blueprints.previewPublicAccessDeniedBody": {
    message:
      "{host} 拒绝了 bex 读取该仓库。bex 在该平台上只从公开仓库读取 Blueprint。",
    description:
      "Preview failure body for access_denied on gitlab.com or bitbucket.org, read anonymously; {host} is that host",
  },
  "blueprints.previewHostUnsupportedTitle": {
    message: "不支持的 Git 托管平台",
    description:
      "Preview failure title for a repository on a Git host bex reads no Blueprint from",
  },
  "blueprints.previewHostUnsupportedBody": {
    message:
      "与 Render 一样，bex 从 github.com、gitlab.com 或 bitbucket.org 上的公开仓库读取 Blueprint。{host} 不在其中。",
    description:
      "Preview failure body for a repository on a Git host bex reads no Blueprint from; {host} is that host",
  },
  "blueprints.previewRateLimitedTitle": {
    message: "{host} 正在限流 bex",
    description:
      "Preview failure title for rate_limited; {host} is GitHub or the repository's host",
  },
  "blueprints.previewRateLimitedBody": {
    message: "当前对 {host} 的请求过多，请几分钟后重试。",
    description:
      "Preview failure body for rate_limited; {host} is GitHub or the repository's host",
  },
  "blueprints.previewAmbiguousTitle": {
    message: "存在两个 Blueprint 文件",
    description: "Preview failure title for ambiguous_filename",
  },
  "blueprints.previewAmbiguousBody": {
    message:
      "该仓库在分支 {branch} 上同时存在 render.yaml 和 bex.yml。请删除其中一个，或在上方显式指定文件。",
    description: "Preview failure body for ambiguous_filename",
  },
  "blueprints.previewUnavailableTitle": {
    message: "无法连接 {host}",
    description:
      "Preview failure title for unavailable; {host} is GitHub or the repository's host",
  },
  "blueprints.previewUnavailableBody": {
    message: "bex 无法从 {host} 读取 Blueprint 文件，请几分钟后重试。",
    description:
      "Preview failure body for unavailable; {host} is GitHub or the repository's host",
  },
  "blueprints.previewInvalidPathExtension": {
    message: "Blueprint 路径必须是 .yaml 或 .yml 文件。",
    description: "Inline path-field error for invalid_path, wrong extension",
  },
  "blueprints.previewInvalidPathShape": {
    message:
      "Blueprint 路径必须是干净的仓库相对路径（不能以斜杠开头，不能包含 ..）。",
    description: "Inline path-field error for invalid_path, bad shape",
  },
  "blueprints.previewRetry": {
    message: "重试",
    description: "Review section retry button after a failed manifest fetch",
  },
  "blueprints.takeoverResourceTitle": {
    message: "接管 “{name}”？",
    description:
      "Takeover dialog title when a resource is managed by another Blueprint (BLUEPRINT_RESOURCE_CONFLICT)",
  },
  "blueprints.takeoverResourceBody": {
    message:
      "{kind} “{name}” 由 Blueprint {owner} 管理。继续将把它转移到此 Blueprint。请输入下方命令以继续。",
    description: "Takeover dialog body for a Blueprint resource conflict",
  },
  "blueprints.takeoverResourceBodyOtherOwner": {
    message:
      "{kind} “{name}” 由另一个 Blueprint 管理。继续将把它转移到此 Blueprint。请输入下方命令以继续。",
    description:
      "Takeover dialog body for a Blueprint resource conflict whose owning Blueprint bex-api could not name",
  },
  "blueprints.previewConflictBody": {
    message:
      "其中部分资源已由另一个 Blueprint 管理。部署会把它们转移到此 Blueprint；下一步会确认具体接管的内容。",
    description:
      "Preview alert body on /blueprint/new when the only problem is a takeover conflict (replaces the raw API message)",
  },
  "blueprints.previewConflict": {
    message: "已被占用 — 部署将接管",
    description:
      "Alert title on /blueprint/new when the only preview problem is a resource another Blueprint manages, which an explicit takeover confirmation resolves (w4/m125)",
  },
  "blueprints.previewMatchTitle": {
    message: "工作区中已有同名资源",
    description:
      "Notice title on /blueprint/new when the Blueprint file names resources that already exist in the workspace (w8/m153, Render parity)",
  },
  "blueprints.previewMatchBody": {
    message:
      "此蓝图中的部分资源与工作区中已有的资源同名。部署时会新建资源，并在每个名称后加上后缀“-{suffix}”，已有的资源不会改动。",
    description:
      "Notice body on /blueprint/new for matched resources; {suffix} is the four-character resource name suffix, shown after a hyphen as it appears in a name",
  },
  "blueprints.previewMatchListLabel": {
    message: "工作区中已有：",
    description:
      "Notice on /blueprint/new — label above the list of existing resources the Blueprint file matches",
  },
  "blueprints.previewInvalid": {
    message: "蓝图文件存在错误",
    description:
      "Review section error title when the fetched manifest fails validation",
  },
  "blueprints.previewValid_other": {
    message: "蓝图文件解析成功 — 将变更 {count} 个资源。",
    description:
      "Review section success line, with the plan's total resource count",
  },
  "blueprints.previewValidEnvironments_other": {
    message: "蓝图文件解析成功 — 将变更 {count} 个环境。",
    description:
      "Review section success line when only environments change (w9/095, plural)",
  },
  "blueprints.previewValidWithEnvironments_other": {
    message: "蓝图文件解析成功 — 将变更 {count} 个资源和{environments}。",
    description:
      "Review section success line: changing resources (plural) and blueprints.previewEnvironmentCount (w9/095)",
  },
  "blueprints.previewEnvironmentCount_other": {
    message: "{count} 个环境",
    description:
      "The changing environments inside blueprints.previewValidWithEnvironments (plural)",
  },
  "blueprints.errorAtLineColumn": {
    message: "第 {line} 行，第 {column} 列",
    description: "Source location beside a Blueprint validation error (w4/151)",
  },
  "blueprints.errorAtLine": {
    message: "第 {line} 行",
    description:
      "Source location beside a Blueprint validation error when only the line is known (w4/151)",
  },
  "blueprints.previewNoChanges": {
    message: "蓝图文件解析成功 — 没有变更，所有资源都已与此文件一致。",
    description:
      "Review section success line when every planned action is a no-op (w4/m138)",
  },
  "blueprints.previewOpCreate": {
    message: "创建",
    description:
      "Plan row badge: the resource does not exist yet and will be created",
  },
  "blueprints.previewOpUpdate": {
    message: "更新",
    description: "Plan row badge: an existing resource will be changed",
  },
  "blueprints.previewOpAssociate": {
    message: "关联",
    description:
      "Plan row badge: an existing resource no Blueprint manages will be associated with this one (w36/m950)",
  },
  "blueprints.previewOpNoop": {
    message: "无变更",
    description: "Plan row badge: the resource already matches the file",
  },
  "blueprints.previewOpError": {
    message: "无法应用",
    description:
      "Plan row badge: the planner refused this resource (reason below)",
  },
  "blueprints.previewChangedFields": {
    message: "变更：{fields}",
    description:
      "Plan row detail for an update: the changed field paths (never values)",
  },
  "blueprints.previewKindService": {
    message: "服务",
    description: "Plan row resource kind",
  },
  "blueprints.previewKindPostgres": {
    message: "Postgres",
    description: "Plan row resource kind",
  },
  "blueprints.previewKindKeyValue": {
    message: "Key Value",
    description: "Plan row resource kind",
  },
  "blueprints.previewKindEnvGroup": {
    message: "环境组",
    description: "Plan row resource kind",
  },
  "blueprints.previewKindBuildSource": {
    message: "构建源",
    description: "Plan row resource kind",
  },
  "blueprints.previewKindEnvironment": {
    message: "环境",
    description: "Plan row resource kind: a projects[].environments[] entry",
  },
  "blueprints.previewServices": {
    message: "服务",
    description: "Review section plan group label — services in the manifest",
  },
  "blueprints.previewDatabases": {
    message: "数据库",
    description: "Review section plan group label — databases in the manifest",
  },
  "blueprints.previewKeyValue": {
    message: "Key Value",
    description:
      "Review section plan group label — key-value instances in the manifest",
  },
  "blueprints.previewEnvGroups": {
    message: "环境组",
    description: "Review section plan group label — env groups in the manifest",
  },
  "blueprints.previewManualSyncNote": {
    message:
      "bex 收不到此仓库的推送，此后蓝图文件的更改不会自动同步。请在每次更改后同步蓝图，或通过 GitHub 应用连接此仓库。",
    description:
      "Review section note for a repo whose pushes can't reach bex (the preview's autoSync is false): the Blueprint is created without auto-sync",
  },
  "blueprints.regionsDataCenter_other": {
    message:
      "此文件中设为 {regions} 的资源都在 bex 位于{dataCenter}的数据中心运行。",
    description:
      "Blueprint plan (the new Blueprint review, a sync waiting for approval): says once where the resources run whose Render region the file names. {regions} is the region slugs in code style, the first written `region: <slug>`; {dataCenter} is the data center's name (w10/m1021, ADR128)",
  },
  "blueprints.previewAutoSyncNote": {
    message:
      "此后该分支上蓝图文件的所有更新都会自动同步。创建后可暂停自动同步。",
    description:
      "Review section note about auto-sync being enabled by default (Render parity)",
  },
  "blueprints.previewError": {
    message: "无法加载蓝图预览。",
    description:
      "Review section error shown when the preview query itself fails (network)",
  },
  // --- sync:false secret prompts (w8/m21, Render's create-time prompt) ---
  "blueprints.promptTitle": {
    message: "机密值",
    description:
      "Review section — heading for the sync:false env var prompt inputs",
  },
  "blueprints.promptServiceGroup": {
    message: "{service} 机密值",
    description:
      "Accessible fieldset label grouping one service's sync:false env var inputs under its create row",
  },
  "blueprints.promptHint": {
    message:
      "此蓝图声明了 sync: false 的环境变量——其值只存于 bex，不入仓库。现在填写；仅在首次创建时写入，后续同步不会覆盖。",
    description: "sync:false prompt section helper text",
  },
  "blueprints.promptEmptyWarning": {
    message:
      "留空的值将不会设置——服务可能启动失败，可稍后在其 Environment 页补填。",
    description:
      "Warning below the sync:false inputs when at least one is blank",
  },
  "blueprints.promptGenerate": {
    message: "生成",
    description:
      "Button beside an empty sync:false input to populate a random secret value (w6/196)",
  },
  "blueprints.promptGenerateFor": {
    message: "为 {key} 生成值",
    description:
      "Accessible name of the Generate button beside an empty sync:false input; includes the visible Generate text (w6/196)",
  },
  "blueprints.promptShowValue": {
    message: "显示 {key}",
    description:
      "Accessible name of the toggle button that reveals a masked sync:false input value (w6/196)",
  },
  "blueprints.promptHideValue": {
    message: "隐藏 {key}",
    description:
      "Accessible name of the toggle button that masks a revealed sync:false input value (w6/196)",
  },
  // --- Estimated pricing (Render's Blueprint pricing panel, w8/m18) ---
  "blueprints.pricingTitle": {
    message: "预估价格",
    description: "Review section — estimated-pricing panel heading",
  },
  "blueprints.pricingSubtitle": {
    message: "计算费用按秒计费。账单在每月初生成。",
    description:
      "Estimated-pricing panel subtitle explaining billing semantics (Render parity)",
  },
  "blueprints.pricingLineAmount": {
    message: "({tier}) ${amount} / 月",
    description:
      "Estimated-pricing row amount — plan label + monthly dollar cost",
  },
  "blueprints.pricingLineBreakdown": {
    message: "实例 ${instance} + 磁盘（{gb} GB）${storage}",
    description:
      "Estimated-pricing datastore row sub-line — instance vs provisioned-storage cost breakdown",
  },
  "blueprints.pricingVariable": {
    message: "浮动",
    description:
      "Estimated-pricing row amount for resources whose cost depends on runtime behavior",
  },
  "blueprints.pricingReasonAutoscaling": {
    message: "自动扩缩容",
    description:
      "Estimated-pricing variable-row badge — service has autoscaling enabled",
  },
  "blueprints.pricingReasonMultiInstance": {
    message: "多实例",
    description:
      "Estimated-pricing variable-row badge — service declares numInstances > 1",
  },
  "blueprints.pricingReasonCron": {
    message: "定时任务",
    description:
      "Estimated-pricing variable-row badge — cron jobs bill only while runs execute",
  },
  "blueprints.pricingTotalLabel": {
    message: "合计",
    description: "Estimated-pricing panel total row label",
  },
  "blueprints.pricingTotalAmount": {
    message: "${amount}{marker} / 月",
    description:
      "Estimated-pricing panel total amount; marker is an asterisk when variable costs are excluded",
  },
  "blueprints.pricingExclusions": {
    message: "* 不含{items}。",
    description:
      "Estimated-pricing footnote listing the variable costs excluded from the total",
  },
  "blueprints.pricingExcludeAutoscaling": {
    message: "自动扩缩容",
    description: "Excluded-cost phrase in the estimated-pricing footnote",
  },
  "blueprints.pricingExcludeMultiInstance": {
    message: "额外固定实例",
    description: "Excluded-cost phrase in the estimated-pricing footnote",
  },
  "blueprints.pricingExcludeCron": {
    message: "定时任务",
    description: "Excluded-cost phrase in the estimated-pricing footnote",
  },
  "blueprints.pricingEstimateNote": {
    message: "仅为预估——存储按预配容量估算；实际账单按用量计费。",
    description:
      "Estimated-pricing disclaimer: forward estimate is an upper bound of metered billing",
  },
  "blueprints.generateButton": {
    message: "生成蓝图",
    description:
      "Generate Blueprint: the selection bar's, a resource row menu's and a project environment menu's entry that opens the Create Blueprint page (w3/m681)",
  },
  "blueprints.generatePageTitle": {
    message: "从你的服务创建新蓝图",
    description:
      "Create Blueprint page title and document title, opened from a selection bar or a resource row's menu (w3/m681)",
  },
  "blueprints.generatePageTitleEnvironment": {
    message: "从 {project} / {environment} 创建新蓝图",
    description:
      "Create Blueprint page title and document title, opened from a project environment's menu: the project and environment names",
  },
  "blueprints.generateBreadcrumb": {
    message: "创建蓝图",
    description:
      "Topbar breadcrumb of the Create Blueprint page (/blueprint/generate)",
  },
  "blueprints.generateStepDownload": {
    message: "下载生成的 render.yaml",
    description: "Create Blueprint page: step 1 title",
  },
  "blueprints.generateIncludes_other": {
    message: "包含 {count} 个服务：",
    description:
      "Create Blueprint page: step 1 sentence before the list of exported resource names (services, databases and Key Value all count)",
  },
  "blueprints.generating": {
    message: "正在生成 render.yaml...",
    description: "Create Blueprint page: step 1 while render.yaml is generated",
  },
  "blueprints.generateCopiedLabel": {
    message: "已复制！",
    description:
      "Create Blueprint page: the Copy button's label for 2 seconds after copying render.yaml",
  },
  "blueprints.generateStepCommit": {
    message: "将 render.yaml 添加到 Git",
    description: "Create Blueprint page: step 2 title",
  },
  "blueprints.generateStepCommitBody": {
    message: "将 render.yaml 提交到仓库的根目录，并推送到你的 Git 提供商。",
    description: "Create Blueprint page: step 2 text above the git commands",
  },
  "blueprints.generateStepConnect": {
    message: "连接你的新蓝图",
    description: "Create Blueprint page: step 3 title",
  },
  "blueprints.generateStepConnectBody": {
    message: "创建新的蓝图实例并连接你的仓库。",
    description: "Create Blueprint page: step 3 text, followed by a docs link",
  },
  "blueprints.generateSeeDocs": {
    message: "查看文档。",
    description: "Create Blueprint page: step 3 link to the Blueprint docs",
  },
  "blueprints.generateConnect": {
    message: "连接新蓝图",
    description:
      "Create Blueprint page: step 3 button, opens the New Blueprint Instance page in a new tab",
  },
  "blueprints.generateHelpfulResources": {
    message: "实用资源",
    description:
      "Create Blueprint page: heading of the links card beside the steps",
  },
  "blueprints.generateLearnBlueprints": {
    message: "了解蓝图",
    description:
      "Create Blueprint page: link to the Blueprint docs in the Helpful Resources card",
  },
  "blueprints.snippetCopyFailed": {
    message: "复制失败",
    description:
      "Code snippet copy button tooltip for 2 seconds when clipboard write fails (Render CodeSnippet, w3/145)",
  },
  "blueprints.snippetExpand": {
    message: "展开代码片段",
    description:
      "Accessible name of the button that opens a code snippet full height in a dialog (Render CodeSnippet, w3/145)",
  },
  "blueprints.snippetExpandedTitle": {
    message: "代码片段",
    description:
      "Fallback dialog title when expanding a code snippet without a filename (w3/145)",
  },
  "blueprints.generateCopy": {
    message: "复制",
    description: "Generate dialog — copy the yaml to the clipboard",
  },
  "blueprints.generateCopyFailed": {
    message: "无法复制 render.yaml。请允许访问剪贴板后重试，或直接下载。",
    description:
      "Toast when the browser refuses to copy the generated manifest to the clipboard",
  },
  "blueprints.generateDownload": {
    message: "下载 render.yaml",
    description: "Generate dialog — download the manifest file",
  },
  "blueprints.generateError": {
    message: "无法生成蓝图",
    description: "Toast when the generate query fails",
  },
  // --- Empty state ---
  "blueprints.emptyTitle": {
    message: "你还没有创建任何蓝图实例。",
    description: "Blueprints list empty-state heading",
  },
  "blueprints.emptyBody": {
    message:
      "每次部署含仓库来源的 render.yaml 时，蓝图将自动注册。部署完成后，你的堆栈将显示在此处，你可以对其进行同步或验证。",
    description:
      "Blueprints list empty-state body explaining auto-registration",
  },
  // --- Loading / error ---
  "blueprints.loadingBody": {
    message: "正在加载蓝图…",
    description: "Blueprints list loading state label",
  },
  "blueprints.errorTitle": {
    message: "无法加载蓝图",
    description: "Blueprints list error state heading",
  },
  // --- Status badges ---
  "blueprints.statusActive": {
    message: "活跃",
    description: "Blueprint status badge — row is active",
  },
  "blueprints.statusInSync": {
    message: "已同步",
    description: "Blueprint status badge — git-connected and in sync",
  },
  "blueprints.statusSyncing": {
    message: "同步中",
    description: "Blueprint status badge — sync in progress",
  },
  "blueprints.statusError": {
    message: "错误",
    description: "Blueprint status badge — last sync failed",
  },
  "blueprints.statusPaused": {
    message: "已暂停",
    description: "Blueprint status badge — auto-sync paused",
  },
  "blueprints.statusUnknown": {
    message: "{status}",
    description: "Blueprint status badge fallback — raw status value",
  },
  "blueprints.resourceSuffixLabel": {
    message: "资源名称后缀",
    description:
      "Tooltip and screen-reader label of the suffix shown beside a Blueprint's name in the list and on its detail page (w8/m153)",
  },
  // --- Detail page ---
  "blueprints.detailTitle": {
    message: "{name} · 蓝图",
    description: "Blueprint detail page document title",
  },
  "blueprints.metaRepo": {
    message: "仓库",
    description: "Blueprint detail metadata label",
  },
  "blueprints.metaCreated": {
    message: "创建时间",
    description: "Blueprint detail metadata label",
  },
  "blueprints.metaUpdated": {
    message: "最近同步",
    description: "Blueprint detail metadata label",
  },
  "blueprints.detailsTitle": {
    message: "详情",
    description:
      "Blueprint Settings page: title of bex's card of read-only facts (repository, created, last synced) under Render's Settings card (w3/m679)",
  },
  "blueprints.settingsNameHint": {
    message: "蓝图的唯一名称。",
    description:
      "Blueprint Settings card: help under Blueprint Name (Render's copy, w3/m679)",
  },
  "blueprints.settingsRequired": {
    message: "必填",
    description:
      "Blueprint Settings card: shown under a row left empty (Render's copy, w3/m679)",
  },
  "blueprints.settingsNameTaken": {
    message: "名称已被使用",
    description:
      "Blueprint Settings card: shown under Blueprint Name when another Blueprint of the workspace has the name (Render's copy, w3/m679)",
  },
  "blueprints.settingsAutoSync": {
    message: "自动同步",
    description:
      "Blueprint Settings card: the Auto Sync row's label (Render's copy, w3/m679)",
  },
  "blueprints.settingsAutoSyncHint": {
    message: "自动同步蓝图文件的更改？选择“否”以手动处理同步。",
    description:
      "Blueprint Settings card: help under Auto Sync; quotes the No option (Render's copy, w3/m679)",
  },
  "blueprints.settingsYes": {
    message: "是",
    description:
      "Blueprint Settings card: Auto Sync option, on (Render's copy, w3/m679)",
  },
  "blueprints.settingsNo": {
    message: "否",
    description:
      "Blueprint Settings card: Auto Sync option, off (Render's copy, w3/m679)",
  },
  "blueprints.settingsBranch": {
    message: "分支",
    description: "Blueprint Settings card: the Branch row's label (w3/m679)",
  },
  "blueprints.settingsBranchHint": {
    message: "构建和部署所用的 Git 分支。",
    description:
      "Blueprint Settings card: help under Branch (Render's copy, w3/m679)",
  },
  "blueprints.settingsBranchNotFound": {
    message: "此仓库中找不到该分支。请选择其他分支。",
    description:
      "Blueprint Settings card: shown under Branch when the repository has no such branch (Render's copy, w3/m679)",
  },
  "blueprints.settingsPath": {
    message: "蓝图路径",
    description:
      "Blueprint Settings card: the Blueprint Path row's label (Render's copy, w3/m679)",
  },
  "blueprints.settingsPathHint": {
    message:
      "蓝图文件在仓库中的路径（例如 infra/render.yaml）。默认为仓库根目录下的 render.yaml。",
    description:
      "Blueprint Settings card: help under Blueprint Path (Render's copy, w3/m679)",
  },
  "blueprints.settingsFileNotFound": {
    message:
      "在“{branch}”分支上找不到蓝图文件“{path}”。请检查该分支上是否存在此文件。",
    description:
      "Blueprint Settings card: shown under Branch or Blueprint Path when the Blueprint file is not at that path on that branch (Render's copy, w3/m679)",
  },
  "blueprints.settingsUpdateFailed": {
    message: "更新蓝图失败。请重试。",
    description:
      "Blueprint Settings card: shown under a row whose save failed with no reason from the server (Render's copy, w3/m679)",
  },
  "blueprints.disconnectNoSync": {
    message: "资源将不再从蓝图文件自动同步。",
    description:
      "Disconnect Blueprint modal: first sentence (Render's copy, w3/m679)",
  },
  "blueprints.disconnectKeeps": {
    message:
      "这不会删除文件本身，也不会删除托管的资源。你随时可以稍后在蓝图页面重新连接文件。",
    description:
      "Disconnect Blueprint modal: second sentence (Render's copy, w3/m679)",
  },
  "blueprints.managedWarningTitle": {
    message: "此资源由 Blueprint 管理",
    description:
      "Title of the warning in the delete dialog of a resource a Blueprint manages (Render's copy, w1/294)",
  },
  "blueprints.managedWarningBody": {
    message:
      "为防止此资源在删除后被重新创建，请先将其从 Blueprint {blueprint} 中移除，或完全断开该 Blueprint 的连接。",
    description:
      "Body of that warning; {blueprint} is a link to the Blueprint, by its name",
  },
  "blueprints.disconnectConfirm": {
    message: "确定要断开蓝图规范 {name} 的连接吗？",
    description:
      "Disconnect Blueprint modal: the question, with the Blueprint's name in bold (Render's copy, w3/m679)",
  },
  "blueprints.resourcesEmpty": {
    message: "此 Blueprint 未管理任何资源",
    description:
      "A Blueprint's Resources page when it manages nothing, Render's words (w3/m680)",
  },
  "blueprints.resourcesRepoInaccessibleHeading": {
    message: "bex 无法访问以下仓库：",
    description:
      "A Blueprint's Resources page when its newest sync failed because the repository is gone or unreadable (Render's 'Render cannot access the following repo:', w3/143)",
  },
  "blueprints.resourcesRepoInaccessibleBody": {
    message:
      "请确认该仓库存在；如果这是私有仓库，请将你的 Git 提供商连接到 bex。",
    description:
      "A Blueprint's Resources page when its newest sync failed because the repository is gone or unreadable, below the repository URL (Render's copy, w3/143)",
  },
  "blueprints.resourcesFileProblems_other": {
    message: "与你的 Blueprint 文件同步时出现问题：",
    description:
      "A Blueprint's Resources page when its newest sync failed on its file: the line above the file's errors, Render's 'There was a problem' / 'There were a few problems' (w3/m680)",
  },
  "blueprints.colBuildSourceName": {
    message: "构建源名称",
    description:
      "A Blueprint's Resources page: the Build Sources table's name column, Render's 'Build Source Name' (w3/m680)",
  },
  "blueprints.colBuildSourceLatestBuild": {
    message: "最新构建",
    description:
      "A Blueprint's Resources page: the Build Sources table's latest build column, Render's 'Latest build' (w3/142)",
  },
  "blueprints.buildSourceUnlinked": {
    message: "未关联",
    description:
      "A Blueprint's Build Sources table: badge on a build source no service builds from, Render's 'Unlinked' (w3/m680)",
  },
  "blueprints.buildSourcesUngrouped": {
    message: "未分组",
    description:
      "A Blueprint's Build Sources table: the row over the build sources in no project, Render's 'Ungrouped' (w3/m680)",
  },
  // --- Syncs (w3/m678) ---
  "blueprints.syncHistoryEmpty": {
    message: "暂无同步记录。",
    description: "Syncs page: no syncs yet, Render's wording (w3/m678)",
  },
  "blueprints.detachPreviewTitle": {
    message: "资源将不再受此蓝图管理",
    description: "Blueprint resource detachment notice.",
  },
  "blueprints.detachEstimateNote": {
    message: "下方的费用估算不包含这些资源。",
    description:
      "Detached resources are outside the proposed manifest estimate.",
  },
  "blueprints.detachWarning": {
    message: "这些资源将继续运行，并可能继续产生费用。此蓝图将不再管理它们。",
    description: "Blueprint resource detachment notice.",
  },
  "blueprints.manifestTitle": {
    message: "render.yaml 清单",
    description: "Blueprint detail section heading for the stored manifest",
  },
  // --- A sync's page (w3/m678) ---
  "blueprints.plannedActions": {
    message: "计划的变更",
    description:
      "A sync's page: accessible label of its list of planned actions (w3/m678)",
  },
  "blueprints.plannedAction": {
    message: "{operation} {kind} {name}",
    description:
      "Planned-sync card: one plan action, e.g. 'create service api'",
  },
  "blueprints.plannedManualEnvVars": {
    message: "这些值不在 Blueprint 文件中（sync: false）。请输入它们以批准。",
    description:
      "A waiting sync's page: intro to the fields for the sync: false values approving it needs (w3/m678)",
  },
  "blueprints.plannedManualEnvVarLabel": {
    message: "{service}：{key}",
    description:
      "A waiting sync's page: label of one sync: false value's field (w3/m678)",
  },
  "blueprints.plannedApprove": {
    message: "批准",
    description:
      "A waiting sync's page: the button that applies the planned sync, Render's Approve (w3/m678)",
  },
  "blueprints.plannedChanged": {
    message: "有人重新规划了此 Blueprint。请查看最新的计划后再批准。",
    description:
      "A sync's page: inline alert when the plan on screen was replaced before it was approved (BLUEPRINT_PLAN_CHANGED)",
  },
  "blueprints.plannedReplanFailed": {
    message: "无法计划新的同步",
    description:
      "Sync Error banner: Manual sync could not plan a sync and the server gave no reason (w3/m678)",
  },
  // --- Sync action ---
  "blueprints.syncButton": {
    message: "手动同步",
    description:
      "The Blueprint header's one action, Render's Manual sync: plans a sync and opens its page (w3/m678)",
  },
  // --- Update action ---
  "blueprints.editField": {
    message: "编辑{field}",
    description: "Aria label for the inline-edit pencil button",
  },
  "blueprints.pathInvalid": {
    message:
      "必须是干净的仓库相对 .yaml/.yml 路径（不能以 / 开头，不能包含 ..）。",
    description: "Inline path editor client-side validation message",
  },
  "blueprints.updateSuccess": {
    message: "蓝图已更新",
    description: "Toast shown after a successful updateBlueprint call",
  },
  // --- Disconnect action ---
  "blueprints.disconnectButton": {
    message: "断开蓝图连接",
    description:
      "Blueprint Settings page: the critical button that opens the Disconnect Blueprint modal (Render's copy, w3/m679)",
  },
  "blueprints.disconnectTitle": {
    message: "断开蓝图连接",
    description: "Disconnect Blueprint modal title (Render's copy, w3/m679)",
  },
  "blueprints.disconnectAction": {
    message: "断开蓝图连接",
    description:
      "Disconnect Blueprint modal: the critical confirm button (Render's copy, w3/m679)",
  },
  "blueprints.disconnectCancel": {
    message: "取消",
    description: "Disconnect confirm dialog cancel button label",
  },
  "blueprints.disconnectSuccess": {
    message: "蓝图已断开连接",
    description: "Toast shown after a successful disconnectBlueprint call",
  },
  "blueprints.disconnectError": {
    message: "断开连接失败",
    description: "Toast shown when disconnectBlueprint returns an error",
  },
  "blueprints.disconnectBusy": {
    message: "同步正在应用中——待其完成后重试断开连接",
    description:
      "Toast shown when disconnectBlueprint refuses with BLUEPRINT_SYNC_BUSY",
  },
  // --- Validate action ---
  "blueprints.validateTitle": {
    message: "验证",
    description: "Validate panel section heading",
  },
  "blueprints.validateRun": {
    message: "运行验证",
    description: "Validate panel button label",
  },
  "blueprints.validateValid": {
    message: "清单有效——未发现错误。",
    description: "Validate result: manifest parsed successfully",
  },
  "blueprints.validateInvalid": {
    message: "清单存在错误：",
    description:
      "Validate result: manifest has parse errors — followed by the error list",
  },
  "blueprints.validateNoResult": {
    message: "尚无结果。",
    description: "Validate panel placeholder before first run",
  },
  "blueprints.stateCreated": {
    message: "待批准",
    description:
      "Sync state (and Blueprint status) created: a planned sync waiting for approval (w2/m256); never a queued run.",
  },
  "blueprints.stateRunning": {
    message: "进行中",
    description: "Sync-run state: the run is in progress.",
  },
  "blueprints.stateSuccess": {
    message: "成功",
    description: "Sync-run state: the run completed successfully.",
  },
  "blueprints.createNameDescription": {
    message: "此蓝图实例的唯一名称。",
    description: "Create-Blueprint Name row description",
  },
  "blueprints.createBlockedSource": {
    message: "请选择仓库后继续。",
    description:
      "Create-Blueprint action bar: why Deploy is held while no repository is chosen",
  },
  "blueprints.createBlockedBranch": {
    message: "请输入分支后继续。",
    description:
      "Create-Blueprint action bar: why Deploy is held while the branch is empty",
  },
  "blueprints.createBlockedReviewing": {
    message: "正在检查蓝图文件…",
    description:
      "Create-Blueprint action bar: why Deploy is held while the Blueprint file is being reviewed",
  },
  "blueprints.createBlockedReview": {
    message: "请先解决检查发现的问题再继续。",
    description:
      "Create-Blueprint action bar: why Deploy is held while the review found problems in the Blueprint file",
  },
  "blueprints.navResources": {
    message: "资源",
    description:
      "Blueprint sidebar entry and page heading for the resources the Blueprint manages (Render's Resources, /blueprints/<id>/resources, w3/m677)",
  },
  "blueprints.navSyncs": {
    message: "同步记录",
    description:
      "Blueprint sidebar entry and page heading for the Blueprint's syncs (Render's Syncs, /blueprints/<id>/syncs, w3/m677)",
  },
  "blueprints.navSettings": {
    message: "设置",
    description:
      "Blueprint sidebar entry and page heading for the Blueprint's settings (Render's Settings, /blueprints/<id>/settings, w3/m677)",
  },
  "blueprints.resourcesViewSyncs": {
    message: "前往同步记录",
    description:
      "Link from a Blueprint's empty Resources page to its Syncs page, where the waiting plan or the failed sync is (w3/m677)",
  },
  "blueprints.syncViewDetails": {
    message: "查看详情",
    description:
      "Sync card: link to the sync's own page (Render's View details, w3/m678)",
  },
  "blueprints.syncsLoadMore": {
    message: "加载更多",
    description:
      "Syncs page: button reading the next page of older syncs (w3/m678)",
  },
  "blueprints.syncsLoadMoreError": {
    message: "无法加载更早的同步。",
    description:
      "Syncs page: toast when reading an older page of syncs fails (w3/m678)",
  },
  "blueprints.syncPageTitle": {
    message: "同步：{sha}",
    description:
      "A sync's page heading, Render's 'Sync: <short commit id>'; {sha} is the 7-character commit id (w3/m678)",
  },
  "blueprints.syncPageTitleNoCommit": {
    message: "同步",
    description:
      "A sync's page heading when the sync read no commit, Render's 'Sync' (w3/m678)",
  },
  "blueprints.syncDocumentTitle": {
    message: "同步",
    description:
      "Document title's page name on a sync's page: 'Sync ・ <name> ・ Blueprint' (w3/m678)",
  },
  "blueprints.syncUpToDate": {
    message: "资源已是最新",
    description:
      "A sync's page when its plan has no actions, Render's wording (w3/m678)",
  },
  "blueprints.syncNotFullySynced": {
    message: "我们未能完全同步这些资源。",
    description:
      "A failed sync's page with no actions and no errors, Render's critical line (w3/m678)",
  },
  "blueprints.syncNotFullySyncedBody": {
    message: "如果此错误持续出现，请{support}。",
    description:
      "Under blueprints.syncNotFullySynced: what to do if it keeps happening (w3/m678)",
  },
  "blueprints.syncActionsNotRecorded": {
    message: "此同步记录于同步开始保存其操作之前，因此无法显示其操作。",
    description:
      "A sync's page for a sync recorded before every sync kept its actions (w3/m678)",
  },
  "blueprints.syncActionCreate": {
    message: "创建{kind} {name}",
    description:
      "A sync's planned action: create a resource; {kind} is its kind label, {name} its name, drawn bold (w3/m678)",
  },
  "blueprints.syncActionUpdate": {
    message: "更新{kind} {name}",
    description:
      "A sync's planned action: change a resource; {kind} is its kind label, {name} its name (w3/m678)",
  },
  "blueprints.syncActionDetach": {
    message: "停止管理{kind} {name}",
    description:
      "A sync's planned action: stop managing a resource the file no longer names; {kind}, {name} (w3/m678)",
  },
  "blueprints.syncActionAssociate": {
    message: "将{kind} {name}关联到此 Blueprint",
    description:
      "A sync's planned action: bring an existing resource no Blueprint manages under this one, Render's Capture* sentence; {kind} is its kind label, {name} its name (w36/m950)",
  },
  "blueprints.syncActionError": {
    message: "无法应用{kind} {name}",
    description:
      "A sync's planned action the planner refused; {kind}, {name}; the reason follows (w3/m678)",
  },
  "blueprints.syncActionDetachNote": {
    message: "它会继续运行，并可能产生费用。",
    description:
      "Under a 'stop managing' action: the resource is not deleted (w3/m678)",
  },
  "blueprints.syncActionStateUnknown": {
    message: "状态未知",
    description:
      "Accessible name of a planned action's state icon when bex can't say which state it reached (a failed sync's actions, w3/m678)",
  },
  "blueprints.syncApproveFailed": {
    message: "无法批准此同步，请重试。",
    description:
      "A sync's page: inline alert when Approve fails without the server's reason, Render's wording (w3/m678)",
  },
  "blueprints.syncNotFound": {
    message:
      "此同步不存在。计划同步被更新的计划取代，或 24 小时内未获批准时，会被删除。",
    description:
      "A sync's page for an id that is not one of this Blueprint's syncs, e.g. a plan a newer plan replaced or one deleted after 24 hours (w3/m678, w34-routine/245)",
  },
  "blueprints.syncErrorBannerTitle": {
    message: "同步错误",
    description:
      "Title of Render's dismissible banner when Manual sync could not plan a sync (w3/m678)",
  },
  "blueprints.syncErrorBannerDismiss": {
    message: "关闭",
    description:
      "Accessible name of the Sync Error banner's close button (w3/m678)",
  },
  "blueprints.syncErrorsIntro_other": {
    message: "与你的 Blueprint 同步时出现问题：",
    description:
      "A sync's page: the line above its errors, Render's 'There was a problem' / 'There were a few problems' (w3/m678)",
  },

  // --- Sync action sentences, inline file errors & scroll (w3/m719) ---
  "blueprints.syncTypeWebService": {
    message: "Web 服务",
    description:
      "Sync action sentence: service type label for web_service (Render lowercase, w3/m719)",
  },
  "blueprints.syncTypePrivateService": {
    message: "私有服务",
    description:
      "Sync action sentence: service type label for private_service (Render lowercase, w3/m719)",
  },
  "blueprints.syncTypeBackgroundWorker": {
    message: "后台 Worker",
    description:
      "Sync action sentence: service type label for background_worker (Render lowercase, w3/m719)",
  },
  "blueprints.syncTypeCronJob": {
    message: "定时任务",
    description:
      "Sync action sentence: service type label for cron_job (Render lowercase, w3/m719)",
  },
  "blueprints.syncTypeStaticSite": {
    message: "静态站点",
    description:
      "Sync action sentence: service type label for static_site (Render lowercase, w3/m719)",
  },
  "blueprints.syncTypeService": {
    message: "服务",
    description:
      "Sync action sentence: fallback service type label when serviceType is unknown (w3/m719)",
  },
  "blueprints.syncTypePostgres": {
    message: "数据库",
    description:
      "Sync action sentence: resource kind label for Postgres (Render's 'database', w3/m719)",
  },
  "blueprints.syncTypeBuildSource": {
    message: "构建源",
    description:
      "Sync action sentence: resource kind label for build source (w3/m719)",
  },
  "blueprints.syncTypeEnvGroup": {
    message: "环境组",
    description:
      "Sync action sentence: resource kind label for environment group (w3/m719)",
  },
  "blueprints.syncTypeEnvironment": {
    message: "环境",
    description:
      "Sync action sentence: resource kind label for environment (w3/m719)",
  },
  "blueprints.syncActionCreateWithBuildSource": {
    message: "使用构建源 {buildSource} 创建 {resource}",
    description:
      "Sync action sentence: create a service linked to a build source (Render JL, w3/m719)",
  },
  "blueprints.syncActionUpdateFieldTo": {
    message: "将 {resource} 的 {field} 更新为 {value}",
    description:
      "Sync action sentence: update a resource field to a non-secret value (Render _L, w3/m719)",
  },
  "blueprints.syncActionUpdateField": {
    message: "更新 {resource} 的 {field}",
    description:
      "Sync action sentence: update a resource field without a target value (Render WR / pre-t002 fallback, w3/m719)",
  },
  "blueprints.syncActionRemoveReplica": {
    message: "从 {database} 移除只读副本 {replica}",
    description: "Remove a named Postgres read replica during a Blueprint sync",
  },
  "blueprints.syncActionAddReplica": {
    message: "向 {database} 添加只读副本 {replica}",
    description: "Add a named Postgres read replica during a Blueprint sync",
  },
  "blueprints.syncActionUpdateDiskSize": {
    message: "将 {resource} 的磁盘大小从 {from} GB 更新为 {to} GB",
    description:
      "Sync action sentence: grow Postgres disk size from X GB to Y GB (Render PL, w3/m719)",
  },
  "blueprints.syncActionEnableSetting": {
    message: "在 {resource} 上启用 {setting}",
    description:
      "Sync action sentence: enable a boolean feature on a resource (Render NL/RL/zL/gR/hR, w3/m719)",
  },
  "blueprints.syncActionDisableSetting": {
    message: "在 {resource} 上禁用 {setting}",
    description:
      "Sync action sentence: disable a boolean feature on a resource (Render NL/RL/zL/gR/hR, w3/m719)",
  },
  "blueprints.syncActionDefaultMaintenancePage": {
    message: "为 {resource} 使用默认维护页面",
    description:
      "Blueprint sync action shown when a service returns to the default maintenance page",
  },
  "blueprints.syncActionUpdateMaintenanceUri": {
    message: "将 {resource} 的维护模式 URI 更新为 {value}",
    description:
      "Sync action sentence: update maintenance mode URI (Render _R, w3/m719)",
  },
  "blueprints.syncActionAddDisk": {
    message: "为 {resource} 添加挂载于 {value} 的磁盘",
    description:
      "Sync action sentence: add disk mounted at path (Render bR, w3/m719)",
  },
  "blueprints.syncActionUpdateDisk": {
    message: "将 {resource} 的磁盘挂载点更新为 {value}",
    description:
      "Sync action sentence: update disk mount path (Render xR, w3/m719)",
  },
  "blueprints.syncActionAddAutoscaling": {
    message: "为 {resource} 添加自动扩缩 · {value}",
    description:
      "Sync action sentence: add autoscaling policy (Render ER, w3/m719)",
  },
  "blueprints.syncActionUpdateAutoscaling": {
    message: "更新 {resource} 的自动扩缩 · {value}",
    description:
      "Sync action sentence: update autoscaling policy (Render DR, w3/m719)",
  },
  "blueprints.syncActionRemoveAutoscaling": {
    message: "从 {resource} 移除自动扩缩",
    description:
      "Sync action sentence: remove autoscaling policy (Render DR, w3/m719)",
  },
  "blueprints.syncActionAddBuildFilter": {
    message: "为 {resource} 添加构建过滤器",
    description: "Sync action sentence: add build filter (Render CR, w3/m719)",
  },
  "blueprints.syncActionUpdateBuildFilter": {
    message: "更新 {resource} 的构建过滤器",
    description:
      "Sync action sentence: update build filter (Render wR, w3/m719)",
  },
  "blueprints.syncActionRemoveBuildFilter": {
    message: "从 {resource} 移除构建过滤器",
    description:
      "Sync action sentence: remove build filter (Render wR, w3/m719)",
  },
  "blueprints.syncActionUpdateBuildSource": {
    message: "将 {resource} 的构建源更新为 {buildSource}",
    description:
      "Sync action sentence: link service to build source (Render SL, w3/m719)",
  },
  "blueprints.syncActionRemoveBuildSource": {
    message: "从 {resource} 移除构建源 {buildSource}",
    description:
      "Sync action sentence: detach build source from service (Render CL, w3/m719)",
  },
  "blueprints.syncActionUpdateImageFromTo": {
    message: "将 {resource} 的镜像从 {from} 更新为 {to}",
    description:
      "Sync action sentence: update service image from before to after (Render UpdateServiceImage, w3/m719)",
  },
  "blueprints.syncActionUpdateImageTo": {
    message: "将 {resource} 的镜像更新为 {to}",
    description:
      "Sync action sentence: update service image to target URL (Render UpdateServiceImage, w3/m719)",
  },
  "blueprints.syncActionRemoveImage": {
    message: "从 {resource} 移除镜像",
    description:
      "Sync action sentence: remove image from service (Render UpdateServiceImage, w3/m719)",
  },
  "blueprints.syncActionAddEnvGroup": {
    message: "为{resource}添加环境组 {group}",
    description: "Service environment change in a Blueprint sync review",
  },
  "blueprints.syncActionCreateEnvVar": {
    message: "为{resource}创建键为 {key} 的环境变量",
    description: "Service environment change in a Blueprint sync review",
  },
  "blueprints.syncActionUpdateEnvVar": {
    message: "为{resource}更新键为 {key} 的环境变量",
    description: "Service environment change in a Blueprint sync review",
  },
  "blueprints.syncActionReleaseEnvVar": {
    message: "停止管理 {key}，并将其保留在{resource}上",
    description: "Service environment change in a Blueprint sync review",
  },
  "blueprints.syncActionPossibleEnvChanges": {
    message: "{resource}的环境变量可能会更改",
    description: "Service environment change in a Blueprint sync review",
  },
  "blueprints.syncActionUpdateEnvVars": {
    message: "更新 {resource} 的环境变量",
    description:
      "Sync action sentence: update environment variables without revealing values (w3/m719)",
  },
  "blueprints.syncActionAddEnvironment": {
    message: "将 {resource} 添加到 {to} 环境",
    description:
      "Sync action sentence: add resource to an environment (Render kL, w3/m719)",
  },
  "blueprints.syncActionUpdateEnvironment": {
    message: "将 {resource} 的环境从 {from} 更新为 {to}",
    description:
      "Sync action sentence: move resource between environments (Render kL, w3/m719)",
  },
  "blueprints.syncActionRemoveEnvironment": {
    message: "将 {resource} 从 {from} 环境中移除",
    description:
      "Sync action sentence: remove resource from its environment (Render kL, w3/m719)",
  },
  "blueprints.syncActionUpdateState": {
    message: "将 {resource} 更新为 {value}",
    description:
      "Sync action sentence: update environment state to isolated/unisolated/protected/unprotected (Render FR/IR, w3/m719)",
  },
  "blueprints.syncActionRename": {
    message: "将 {resource} 从 {from} 重命名为 {to}",
    description:
      "Sync action sentence: restore a renamed env group back to its declared name (w3/m719)",
  },
  "blueprints.syncSecondsValue": {
    message: "{seconds} 秒",
    description:
      "Sync action inline value: max shutdown delay in seconds (Render vR, w3/m719)",
  },
  "blueprints.syncEmptyValue": {
    message: "<空>",
    description:
      "Sync action inline value: empty string marker (Render _L, w3/m719)",
  },
  "blueprints.syncSettingHighAvailability": {
    message: "高可用性",
    description:
      "Sync action toggle setting name: high availability (Render NL, w3/m719)",
  },
  "blueprints.syncSettingStorageAutoscaling": {
    message: "存储自动扩容",
    description:
      "Sync action toggle setting name: storage autoscaling (Render RL, w3/m719)",
  },
  "blueprints.syncSettingConnectionPooling": {
    message: "连接池",
    description:
      "Sync action toggle setting name: connection pooling (Render zL, w3/m719)",
  },
  "blueprints.syncSettingSubdomain": {
    message: "默认子域名",
    description:
      "Sync action toggle setting name: default subdomain (Render hR equivalent, w3/m719)",
  },
  "blueprints.syncSettingMaintenanceMode": {
    message: "维护模式",
    description:
      "Sync action toggle setting name: maintenance mode (Render gR, w3/m719)",
  },
  "blueprints.syncFieldPlan": {
    message: "套餐",
    description: "Sync action field label: plan (w3/m719)",
  },
  "blueprints.syncFieldRuntime": {
    message: "运行时",
    description: "Sync action field label: runtime (w3/m719)",
  },
  "blueprints.syncFieldRepo": {
    message: "仓库",
    description: "Sync action field label: repo (w3/m719)",
  },
  "blueprints.syncFieldBranch": {
    message: "分支",
    description: "Sync action field label: branch (w3/m719)",
  },
  "blueprints.syncFieldBuilder": {
    message: "构建器",
    description: "Sync action field label: builder (w3/m719)",
  },
  "blueprints.syncFieldRootDir": {
    message: "根目录",
    description: "Sync action field label: root directory (w3/m719)",
  },
  "blueprints.syncFieldBuildCommand": {
    message: "构建命令",
    description: "Sync action field label: build command (w3/m719)",
  },
  "blueprints.syncFieldStartCommand": {
    message: "启动命令",
    description: "Sync action field label: start command (w3/m719)",
  },
  "blueprints.syncFieldPreDeployCommand": {
    message: "预部署命令",
    description: "Sync action field label: pre-deploy command (w3/m719)",
  },
  "blueprints.syncFieldDockerCommand": {
    message: "Docker 命令",
    description: "Sync action field label: Docker command (w3/m719)",
  },
  "blueprints.syncFieldDockerfilePath": {
    message: "Dockerfile 路径",
    description: "Sync action field label: Dockerfile path (w3/m719)",
  },
  "blueprints.syncFieldDockerContext": {
    message: "基础目录",
    description:
      "Sync action field label: base directory / Docker context (w3/m719)",
  },
  "blueprints.syncFieldRegistryCredential": {
    message: "镜像仓库凭证",
    description: "Sync action field label: registry credential (w3/m719)",
  },
  "blueprints.syncFieldSchedule": {
    message: "计划",
    description: "Sync action field label: schedule (w3/m719)",
  },
  "blueprints.syncFieldHealthCheckPath": {
    message: "健康检查路径",
    description: "Sync action field label: health check path (w3/m719)",
  },
  "blueprints.syncFieldStaticPublishPath": {
    message: "静态发布路径",
    description: "Sync action field label: static publish path (w3/m719)",
  },
  "blueprints.syncFieldNumInstances": {
    message: "实例数量",
    description: "Sync action field label: number of instances (w3/m719)",
  },
  "blueprints.syncFieldMaxShutdownDelay": {
    message: "最大关闭延迟",
    description: "Sync action field label: max shutdown delay (w3/m719)",
  },
  "blueprints.syncFieldAutoDeploy": {
    message: "自动部署设置",
    description: "Sync action field label: auto-deploy setting (w3/m719)",
  },
  "blueprints.syncFieldAutoDeployTrigger": {
    message: "自动部署触发设置",
    description:
      "Sync action field label: auto-deploy-trigger setting (Render WR, w3/m719)",
  },
  "blueprints.syncFieldInitialDeployHook": {
    message: "首次部署钩子",
    description: "Sync action field label: initial deploy hook (w3/m719)",
  },
  "blueprints.syncFieldPostgresVersion": {
    message: "Postgres 版本",
    description: "Sync action field label: Postgres major version (w3/m719)",
  },
  "blueprints.syncFieldMaxmemoryPolicy": {
    message: "最大内存策略",
    description: "Sync action field label: maxmemory policy (w3/m719)",
  },
  "blueprints.syncFieldPersistenceMode": {
    message: "持久化模式",
    description: "Sync action field label: persistence mode (w3/m719)",
  },
  "blueprints.syncFieldDiskSize": {
    message: "磁盘大小",
    description: "Sync action field label: disk size (w3/m719)",
  },
  "blueprints.syncFieldDisk": {
    message: "磁盘",
    description: "Sync action field label: disk (w3/m719)",
  },
  "blueprints.syncFieldAutoscaling": {
    message: "自动扩缩",
    description: "Sync action field label: autoscaling (w3/m719)",
  },
  "blueprints.syncFieldRoutes": {
    message: "路由",
    description: "Sync action field label: routes (w3/m719)",
  },
  "blueprints.syncFieldHeaders": {
    message: "响应头",
    description: "Sync action field label: headers (w3/m719)",
  },
  "blueprints.syncFieldIpAllowList": {
    message: "IP 白名单",
    description: "Sync action field label: IP allowlist (w3/m719)",
  },
  "blueprints.syncFieldDomains": {
    message: "域名",
    description: "Sync action field label: domains (w3/m719)",
  },
  "blueprints.syncFieldReadReplicas": {
    message: "只读副本",
    description: "Sync action field label: read replicas (w3/m719)",
  },
  "blueprints.syncFieldServiceType": {
    message: "服务类型",
    description: "Sync action field label: service type (w3/m719)",
  },
  "blueprints.syncFieldImage": {
    message: "镜像",
    description: "Sync action field label: image (w3/m719)",
  },
  "blueprints.syncFieldBuildSource": {
    message: "构建源",
    description: "Sync action field label: build source (w3/m719)",
  },
  "blueprints.syncFieldEnvironment": {
    message: "环境",
    description: "Sync action field label: environment (w3/m719)",
  },
  "blueprints.syncFieldNetworkIsolation": {
    message: "网络隔离",
    description: "Sync action field label: network isolation (w3/m719)",
  },
  "blueprints.errorFileLineSrError": {
    message: "错误：",
    description:
      "Screen-reader prefix before an inline error message on a YAML line (Render CodeSnippet, w3/m719)",
  },
  "blueprints.errorFileRegionLabel": {
    message: "标出错误的 Blueprint 文件",
    description:
      "Accessible label for the Blueprint file inline error viewer (w3/m719)",
  },
  "blueprints.syncsLoadingMore": {
    message: "正在加载更早的同步记录…",
    description:
      "Syncs page: status text while infinite scroll fetches older syncs (w3/m719)",
  },
};

export default zhBlueprints;

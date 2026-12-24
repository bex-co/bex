import type { TranslationEntry } from "@/i18n";

const zh: Record<string, TranslationEntry> = {
  "sandboxGroupPages.navSandboxes": {
    message: "沙箱",
    description: "Sidebar entry and heading: a sandbox group's sandboxes",
  },
  "sandboxGroupPages.navSnapshots": {
    message: "快照",
    description: "Sidebar entry and heading: a sandbox group's snapshots",
  },
  "sandboxGroupPages.navImages": {
    message: "镜像",
    description:
      "Sidebar entry, heading and title: the images imported into a sandbox group, in Render's word for the page",
  },
  "sandboxGroupPages.navSettings": {
    message: "设置",
    description: "Sidebar entry and heading: a sandbox group's settings",
  },
  "sandboxGroupPages.navCredentials": {
    message: "凭据",
    description: "Sidebar entry: a sandbox group's brokered credentials",
  },
  "sandboxGroupPages.credentialsTitle": {
    message: "凭据代理",
    description: "Heading of a sandbox group's Credentials page (Render's)",
  },
  "sandboxGroupPages.statusCreating": {
    message: "创建中",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusRunning": {
    message: "运行中",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusResuming": {
    message: "恢复中",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusSuspending": {
    message: "正在暂停",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusSuspended": {
    message: "已暂停",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusErrored": {
    message: "出错",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusTerminated": {
    message: "已终止",
    description: "Sandbox status",
  },
  "sandboxGroupPages.rangeLabel": {
    message: "时间范围",
    description: "Accessible name of the time range picker",
  },
  "sandboxGroupPages.rangeHour": {
    message: "最近 1 小时",
    description: "Time range option",
  },
  "sandboxGroupPages.rangeDay": {
    message: "最近 24 小时",
    description: "Time range option",
  },
  "sandboxGroupPages.rangeWeek": {
    message: "最近 7 天",
    description: "Time range option",
  },
  "sandboxGroupPages.rangeMonth": {
    message: "最近 30 天",
    description: "Time range option",
  },
  "sandboxGroupPages.rangeAll": {
    message: "全部时间",
    description: "Time range option",
  },
  "sandboxGroupPages.searchSandboxes": {
    message: "按名称、沙箱 ID 或状态搜索",
    description: "Placeholder of the Sandboxes search",
  },
  "sandboxGroupPages.searchSnapshots": {
    message: "搜索快照",
    description: "Placeholder of the Snapshots search",
  },
  "sandboxGroupPages.searchImages": {
    message: "搜索镜像",
    description: "Placeholder of the Custom images search",
  },
  "sandboxGroupPages.pauseLive": {
    message: "暂停实时更新",
    description: "Button that stops the list refreshing",
  },
  "sandboxGroupPages.resumeLive": {
    message: "恢复实时更新",
    description: "Button that restarts the list refreshing",
  },
  "sandboxGroupPages.showHideColumns": {
    message: "显示或隐藏列",
    description: "Accessible name of the columns menu",
  },
  "sandboxGroupPages.summaryTotal": {
    message: "总计",
    description: "Summary: runs that ended in the time range",
  },
  "sandboxGroupPages.summaryErrored": {
    message: "出错",
    description: "Summary: share of runs that ended in an error",
  },
  "sandboxGroupPages.summaryErroredTip": {
    message: "时间范围内以出错结束的沙箱所占的比例。",
    description: "Tooltip of the Errored summary",
  },
  "sandboxGroupPages.summaryRunning": {
    message: "运行中",
    description: "Summary: sandboxes active now",
  },
  "sandboxGroupPages.summaryRunningTip": {
    message:
      "当前正在创建、运行、恢复或暂停的沙箱，与时间范围无关。它们计入并发上限。",
    description: "Tooltip of the Running summary",
  },
  "sandboxGroupPages.loadRunsError": {
    message: "无法加载沙箱运行记录",
    description: "The run chart failed to load",
  },
  "sandboxGroupPages.runsChartLabel": {
    message: "已结束的沙箱运行：{succeeded} 次成功，{errored} 次出错",
    description: "Accessible name of the run chart",
  },
  "sandboxGroupPages.runsSucceeded": {
    message: "成功",
    description: "Chart legend: runs that ended without an error",
  },
  "sandboxGroupPages.runsErrored": {
    message: "出错",
    description: "Chart legend: runs that ended in an error",
  },
  "sandboxGroupPages.selectedCount_other": {
    message: "已选择 {count} 个沙箱",
    description: "How many rows are selected",
  },
  "sandboxGroupPages.suspendSelected": {
    message: "暂停",
    description: "Button: suspend the selected sandboxes that are running",
  },
  "sandboxGroupPages.suspendTitle_other": {
    message: "暂停 {count} 个沙箱",
    description:
      "Suspend confirmation title, and the label of its confirm button",
  },
  "sandboxGroupPages.suspendDescriptionNamed": {
    message:
      "暂停 {name}？正在运行的命令和 shell 将断开连接。每个沙箱的文件都会保留，正在运行的命令会结束；下次连接时沙箱会恢复运行。",
    description:
      "Suspend confirmation body for one sandbox; {name} is its name or id, in bold. bex keeps a suspended sandbox's files only, so never say its state, memory or processes are kept",
  },
  "sandboxGroupPages.suspendDescription_other": {
    message:
      "暂停 {count} 个沙箱？正在运行的命令和 shell 将断开连接。每个沙箱的文件都会保留，正在运行的命令会结束；下次连接时沙箱会恢复运行。",
    description:
      "Suspend confirmation body for several sandboxes, above a list of them. bex keeps a suspended sandbox's files only, so never say its state, memory or processes are kept",
  },
  "sandboxGroupPages.suspendRequested_other": {
    message: "已请求暂停 {count} 个沙箱。",
    description: "Toast: bex-api accepted this many suspensions",
  },
  "sandboxGroupPages.suspendFailed_other": {
    message: "{count} 个沙箱无法暂停。{reason}",
    description:
      "Error in the suspend confirmation, above the sandboxes that stay in it; {reason} is bex-api's refusal or the fallback sentence",
  },
  "sandboxGroupPages.suspendErrorFallback": {
    message: "无法暂停该沙箱，请稍后重试。",
    description: "The {reason} of a failed suspension when bex-api gave none",
  },
  "sandboxGroupPages.sandboxNameWithId": {
    message: "{name}（{id}）",
    description: "A sandbox in a list: its name, then its id",
  },
  "sandboxGroupPages.terminateSelected": {
    message: "终止",
    description: "Button: terminate the selected sandboxes",
  },
  "sandboxGroupPages.terminateTitle_other": {
    message: "终止 {count} 个沙箱？",
    description: "Terminate confirmation title",
  },
  "sandboxGroupPages.terminateDescription_other": {
    message: "这 {count} 个沙箱将停止，其中未保存到快照的内容都会丢失。",
    description: "Terminate confirmation body",
  },
  "sandboxGroupPages.terminateConfirm": {
    message: "终止",
    description: "Terminate confirmation button",
  },
  "sandboxGroupPages.terminateFailed_other": {
    message: "无法终止 {count} 个沙箱，请重试。",
    description: "Toast: terminates failed",
  },
  "sandboxGroupPages.terminateStarted_other": {
    message: "正在终止 {count} 个沙箱",
    description: "Toast: terminates were accepted",
  },
  "sandboxGroupPages.suspendSandbox": {
    message: "暂停沙箱",
    description: "Menu item of a sandbox's row and of its drawer",
  },
  "sandboxGroupPages.terminateSandbox": {
    message: "终止沙箱",
    description: "Menu item of a sandbox's row and of its drawer",
  },
  "sandboxGroupPages.sandboxActions": {
    message: "沙箱操作",
    description:
      "Accessible name of the menu of a sandbox's row and of its drawer",
  },
  "sandboxGroupPages.loadSandboxError": {
    message: "无法加载该沙箱",
    description: "A sandbox's drawer failed to load",
  },
  "sandboxGroupPages.loadSandboxesError": {
    message: "无法加载沙箱",
    description: "The list failed to load",
  },
  "sandboxGroupPages.noMatchingSandboxes": {
    message: "没有匹配的沙箱",
    description: "Empty state with filters",
  },
  "sandboxGroupPages.noMatchingSandboxesHelp": {
    message: "换个搜索词，或扩大时间范围。",
    description: "Empty state with filters",
  },
  "sandboxGroupPages.clearFilters": {
    message: "清除筛选",
    description: "Button: reset the search and time range",
  },
  "sandboxGroupPages.firstSandboxTitle": {
    message: "创建你的第一个沙箱",
    description: "Empty state title of the Sandboxes page",
  },
  "sandboxGroupPages.firstSandboxDescription": {
    message:
      "用 CLI 启动一个沙箱，或者配置你的代码，通过 TypeScript 和 Python SDK 以编程方式创建沙箱。",
    description: "Empty state body of the Sandboxes page",
  },
  "sandboxGroupPages.starterCli": {
    message: "CLI",
    description: "Starter tab: the command line",
  },
  "sandboxGroupPages.starterSdk": {
    message: "SDK",
    description: "Starter tab: the SDKs",
  },
  "sandboxGroupPages.starterInstallCli": {
    message: "安装或更新到最新版 CLI",
    description: "Starter step",
  },
  "sandboxGroupPages.starterHomebrew": {
    message: "Homebrew",
    description: "Install method",
  },
  "sandboxGroupPages.starterDirect": {
    message: "直接下载",
    description: "Install method",
  },
  "sandboxGroupPages.starterLogin": {
    message: "登录并使用此工作区",
    description: "Starter step",
  },
  "sandboxGroupPages.starterCreateSandbox": {
    message: "使用默认设置创建沙箱",
    description: "Starter step",
  },
  "sandboxGroupPages.starterApiKey": {
    message: "设置你的 API 密钥",
    description: "Starter step",
  },
  "sandboxGroupPages.starterApiKeyHelp": {
    message:
      "在你将要运行代码的终端中执行此命令。SDK 会从 RENDER_API_KEY 环境变量读取你的密钥。请将占位值替换为 bex API 密钥。",
    description: "Starter step help",
  },
  "sandboxGroupPages.starterInstallSdk": {
    message: "创建项目并安装 SDK",
    description: "Starter step",
  },
  "sandboxGroupPages.starterPythonNeeds": {
    message:
      "需要 Python 3.10 或更高版本。-U 会升级旧版 SDK；1.4.0 及更早版本不支持沙箱。",
    description: "Starter step help",
  },
  "sandboxGroupPages.starterNodeNeeds": {
    message: "需要 Node.js 18 或更高版本。@latest 也会升级已安装的旧版 SDK。",
    description: "Starter step help",
  },
  "sandboxGroupPages.starterFirstSandboxFile": {
    message: "初始化你的第一个沙箱",
    description: "Starter step",
  },
  "sandboxGroupPages.starterRun": {
    message: "在本地运行你的代码",
    description: "Starter step",
  },
  "sandboxGroupPages.starterTypeScript": {
    message: "TypeScript",
    description: "SDK language",
  },
  "sandboxGroupPages.starterPython": {
    message: "Python",
    description: "SDK language",
  },
  "sandboxGroupPages.colSandbox": { message: "沙箱", description: "Column" },
  "sandboxGroupPages.colStatus": { message: "状态", description: "Column" },
  "sandboxGroupPages.colCreated": {
    message: "创建时间",
    description: "Column",
  },
  "sandboxGroupPages.colDuration": {
    message: "持续时间",
    description: "Column",
  },
  "sandboxGroupPages.colPlan": { message: "套餐", description: "Column" },
  "sandboxGroupPages.colSource": {
    message: "启动来源",
    description: "Column: the image or snapshot a sandbox started from",
  },
  "sandboxGroupPages.colActions": {
    message: "操作",
    description: "Screen-reader name of the column that holds each row's menu",
  },
  "sandboxGroupPages.selectAll": {
    message: "选择此页上的所有沙箱",
    description: "Accessible name of the select-all checkbox",
  },
  "sandboxGroupPages.selectSandbox": {
    message: "选择 {name}",
    description: "Accessible name of a row's checkbox",
  },
  "sandboxGroupPages.baseImage": {
    message: "基础镜像",
    description: "A sandbox started from the default image",
  },
  "sandboxGroupPages.importedImage": {
    message: "导入的镜像",
    description: "A sandbox started from an imported image",
  },
  "sandboxGroupPages.previousPage": {
    message: "上一页",
    description: "Paging button",
  },
  "sandboxGroupPages.nextPage": {
    message: "下一页",
    description: "Paging button",
  },
  "sandboxGroupPages.switchedToRunning": {
    message: "你选中的沙箱已停止，已切换到一个正在运行的沙箱。",
    description: "Toast when the open sandbox stops",
  },
  "sandboxGroupPages.copied": { message: "已复制", description: "Copy toast" },
  "sandboxGroupPages.copyError": {
    message: "复制失败",
    description: "Copy failed toast",
  },
  "sandboxGroupPages.copySandboxId": {
    message: "复制沙箱 ID",
    description: "Copy button",
  },
  "sandboxGroupPages.copySnapshotId": {
    message: "复制快照 ID",
    description: "Copy button",
  },
  "sandboxGroupPages.tabEvents": { message: "事件", description: "Drawer tab" },
  "sandboxGroupPages.tabSnapshots": {
    message: "快照",
    description: "Drawer tab",
  },
  "sandboxGroupPages.tabDetails": {
    message: "详情",
    description: "Drawer tab and section",
  },
  "sandboxGroupPages.tabLogs": {
    message: "日志",
    description: "Drawer tab: the sandbox's command output (w1/m757)",
  },
  "sandboxGroupPages.tabShell": {
    message: "Shell",
    description: "Drawer tab: a web shell in the sandbox (w8-routine/m991)",
  },
  "sandboxGroupPages.shellConnecting": {
    message: "正在连接…",
    description: "Shell status while it connects, Render's words",
  },
  "sandboxGroupPages.shellConnected": {
    message: "已连接",
    description: "Shell status when the shell is live",
  },
  "sandboxGroupPages.shellExited": {
    message: "Shell 已退出。",
    description: "Shell status when the shell exited, Render's words",
  },
  "sandboxGroupPages.shellDisconnected": {
    message: "Shell 已断开连接。",
    description:
      "Shell status when the server ended the shell for a stated reason, Render's words",
  },
  "sandboxGroupPages.shellCouldNotStart": {
    message: "Shell 无法启动。",
    description:
      "Shell status when it failed to start or connect, Render's words",
  },
  "sandboxGroupPages.shellCouldNotStartRetry": {
    message: "Shell 无法启动。请稍后再试。",
    description:
      "Shell error when it could not start for a reason it does not name, Render's words",
  },
  "sandboxGroupPages.shellStartNew": {
    message: "启动新的 Shell",
    description:
      "Button that opens a new shell after one ended, Render's words",
  },
  "sandboxGroupPages.shellEndRevoked": {
    message: "你对此沙箱的访问已结束。",
    description:
      "Shell end reason: the caller lost access to the sandbox (deliberately unspecific)",
  },
  "sandboxGroupPages.shellEndStopped": {
    message: "沙箱已停止运行。启动新的 Shell 即可恢复它。",
    description:
      "Shell end reason: the sandbox stopped running (suspended or ended) under the shell",
  },
  "sandboxGroupPages.shellEndTimeout": {
    message: "Shell 已达到时间上限。启动新的 Shell 以继续工作。",
    description: "Shell end reason: it reached its time limit",
  },
  "sandboxGroupPages.shellEndUnverified": {
    message:
      "无法重新核实你的访问权限，因此 Shell 已关闭。启动新的 Shell 以重试。",
    description:
      "Shell end reason: the periodic access check could not complete",
  },
  "sandboxGroupPages.shellLimited": {
    message: "Shell 访问受限",
    description: "Title when the caller may not open a shell, Render's words",
  },
  "sandboxGroupPages.shellProtected": {
    message: "受保护的环境",
    description:
      "Title when a protected environment's rule refuses the shell, Render's words",
  },
  "sandboxGroupPages.shellForbidden": {
    message: "你没有在此沙箱中打开 Shell 的权限。",
    description:
      "Why the caller may not open a shell in the sandbox, Render's words",
  },
  "sandboxGroupPages.shellSuspended": {
    message: "此沙箱已暂停",
    description:
      "Shell tab of a suspended sandbox before the person resumes it, Render's words",
  },
  "sandboxGroupPages.shellResumeAndOpen": {
    message: "恢复并打开 Shell",
    description:
      "Button that resumes a suspended sandbox and opens its shell, Render's words",
  },
  "sandboxGroupPages.shellUnavailable": {
    message: "此平台未启用浏览器内的 Shell。请改用 SSH 连接。",
    description:
      "Shell error when the browser shell is not configured on the platform",
  },
  "sandboxGroupPages.shellStillResuming": {
    message: "沙箱仍在恢复中。请稍后再试。",
    description:
      "Shell error when the sandbox did not finish resuming yet, Render's words",
  },
  "sandboxGroupPages.shellGroupLimit": {
    message: "此组已达到 {limit} 个运行中沙箱的上限。请停止一个后重试。",
    description:
      "Shell error when the sandbox's group is at its concurrency limit; {limit} is the limit, Render's words",
  },
  "sandboxGroupPages.shellGroupLimitNoCount": {
    message: "此组已达到运行中沙箱的上限。请停止一个后重试。",
    description:
      "Shell error when the sandbox's group is at its concurrency limit and the limit is unknown, Render's words",
  },
  "sandboxGroupPages.shellSandboxEnded": {
    message: "沙箱已结束，因此无法启动 Shell。",
    description: "Shell error when the sandbox has ended, Render's words",
  },
  "sandboxGroupPages.shellNotAvailable": {
    message: "此沙箱没有可用的 Shell。它可能已结束。",
    description: "Shell error when the sandbox is not found, Render's words",
  },
  "sandboxGroupPages.viewInLogs": {
    message: "在日志中查看",
    description:
      "Execution event action: open the Logs tab on the command's run, Render's words",
  },
  "sandboxGroupPages.eventFullCommand": {
    message: "完整命令",
    description:
      "Execution event's code block title: a command's full command, Render's words (w1/225)",
  },
  "sandboxGroupPages.eventPath": {
    message: "路径",
    description:
      "Execution event's code block title: a file transfer's path, Render's words (w1/225)",
  },
  "sandboxGroupPages.copyFullCommand": {
    message: "复制完整命令",
    description: "Copy button in a command's code block, Render's words",
  },
  "sandboxGroupPages.copyPath": {
    message: "复制路径",
    description: "Copy button in a file transfer's code block, Render's words",
  },
  "sandboxGroupPages.eventExitCode": {
    message: "退出码",
    description:
      "Execution event card row label: the command's exit code, Render's words",
  },
  "sandboxGroupPages.eventExecutionId": {
    message: "执行 ID",
    description:
      "Execution event card row label: the execution's id, Render's words",
  },
  "sandboxGroupPages.copyExecutionId": {
    message: "复制执行 ID",
    description: "Copy button beside an execution's id, Render's words",
  },
  "sandboxGroupPages.showMore": {
    message: "显示更多",
    description: "Code block: show a long command whole, Render's words",
  },
  "sandboxGroupPages.showLess": {
    message: "收起",
    description: "Code block: cut a long command back, Render's words",
  },
  "sandboxGroupPages.logsEmptyTitle": {
    message: "没有可显示的日志",
    description: "Sandbox Logs tab: empty-state title, Render's",
  },
  "sandboxGroupPages.logsEmptyBody": {
    message: "所选时间范围内没有找到日志。",
    description:
      "Sandbox Logs tab: empty-state body for a range that has ended, Render's",
  },
  "sandboxGroupPages.logsLoading": {
    message: "加载日志中…",
    description: "Sandbox Logs tab: loading status",
  },
  "sandboxGroupPages.logsRangeLabel": {
    message: "时间范围",
    description: "Sandbox Logs tab: accessible label of the time range picker",
  },
  "sandboxGroupPages.tabVersions": {
    message: "版本",
    description: "Image drawer tab",
  },
  "sandboxGroupPages.sandboxGoneTitle": {
    message: "未找到沙箱",
    description: "A sandbox that does not exist here",
  },
  "sandboxGroupPages.sandboxGoneDescription": {
    message: "{id} 不是你在此组中可以查看的沙箱。",
    description: "A sandbox that does not exist here",
  },
  "sandboxGroupPages.loadingEvents": {
    message: "正在加载事件",
    description: "Events tab loading",
  },
  "sandboxGroupPages.loadEventsError": {
    message: "无法加载事件，请稍后再试。",
    description: "Events tab error",
  },
  "sandboxGroupPages.noEvents": {
    message: "暂无事件。",
    description: "Events tab empty",
  },
  "sandboxGroupPages.loadEarlierEvents": {
    message: "加载更早的事件",
    description: "Button: the next page of events",
  },
  "sandboxGroupPages.loadingEarlierEvents": {
    message: "正在加载更早的事件",
    description: "Loading the next page of events",
  },
  "sandboxGroupPages.eventCreated": {
    message: "已创建",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventReady": {
    message: "就绪",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventSuspending": {
    message: "正在暂停",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventSuspended": {
    message: "已暂停",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventResuming": {
    message: "恢复中",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventTerminated": {
    message: "已终止",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventErrored": {
    message: "出错",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventFileTransfer": {
    message: "文件传输（{operation}）",
    description: "An execution event that moved a file",
  },
  "sandboxGroupPages.eventSource": {
    message: "来源",
    description: "Creation source in a sandbox lifecycle event",
  },
  "sandboxGroupPages.eventApiKey": {
    message: "API 密钥",
    description: "API key identifier in a sandbox lifecycle event",
  },
  "sandboxGroupPages.eventSnapshotId": {
    message: "快照 ID",
    description: "Snapshot identifier in the sandbox Events drawer",
  },
  "sandboxGroupPages.eventResumed": {
    message: "已恢复",
    description: "Lifecycle event: a resumed sandbox is running",
  },
  "sandboxGroupPages.eventRan": {
    message: "已运行",
    description: "Event label followed by the command it ran",
  },
  "sandboxGroupPages.eventSnapshot": {
    message: "快照",
    description: "A snapshot event",
  },
  "sandboxGroupPages.viewSnapshot": {
    message: "查看快照",
    description: "Link to a snapshot's drawer",
  },
  "sandboxGroupPages.sourceSdk": {
    message: "SDK",
    description: "Source: an SDK",
  },
  "sandboxGroupPages.sourceCli": {
    message: "CLI",
    description: "Source: the CLI",
  },
  "sandboxGroupPages.sourceApi": {
    message: "API",
    description: "Source: the API",
  },
  "sandboxGroupPages.sourceDashboard": {
    message: "控制台",
    description: "Source: the dashboard",
  },
  "sandboxGroupPages.triggerIdleTimeout": {
    message: "空闲超时",
    description: "Trigger: the idle timeout",
  },
  "sandboxGroupPages.triggerSystem": {
    message: "bex",
    description: "Trigger: the platform itself",
  },
  "sandboxGroupPages.triggerConnection": {
    message: "新命令或文件传输",
    description:
      "Trigger: a resume a command, a file transfer or a URL request started",
  },
  "sandboxGroupPages.triggerManual": {
    message: "手动",
    description: "Trigger: a transition a caller asked for",
  },
  "sandboxGroupPages.triggerGroupSuspended": {
    message: "沙盒组已暂停",
    description: "Trigger and suspend line: the sandbox's group was suspended",
  },
  "sandboxGroupPages.triggerWorkspaceSuspended": {
    message: "工作区已暂停",
    description: "Trigger and suspend line: the workspace was suspended",
  },
  "sandboxGroupPages.sourceSsh": {
    message: "SSH",
    description: "Source: an SSH session",
  },
  "sandboxGroupPages.eventBy": {
    message: "操作者",
    description:
      "Lifecycle event row: who made the transition, or the surface it came through",
  },
  "sandboxGroupPages.eventVia": {
    message: "通过 {source}",
    description:
      "After a person in a lifecycle event: the surface the request came through, e.g. via CLI",
  },
  "sandboxGroupPages.suspendCauseIdleTimeout": {
    message: "已达到配置的空闲超时 ({timeout})",
    description: "Why a sandbox is suspended: its idle timeout, e.g. 5m",
  },
  "sandboxGroupPages.suspendCauseIdleTimeoutBare": {
    message: "已达到配置的空闲超时",
    description:
      "Why a sandbox is suspended: its idle timeout, with no value to show",
  },
  "sandboxGroupPages.suspendCauseSystem": {
    message: "已由 bex 暂停",
    description: "Why a sandbox is suspended: the platform suspended it",
  },
  "sandboxGroupPages.suspendCauseWhoVia": {
    message: "{who} 通过 {source}",
    description:
      "Why a sandbox is suspended: a person asked through a surface, e.g. ada@example.com via CLI",
  },
  "sandboxGroupPages.suspendCauseRequestedBy": {
    message: "由 {who} 请求",
    description:
      "Why a sandbox is suspended: a person asked, through no known surface",
  },
  "sandboxGroupPages.suspendCauseRequestedVia": {
    message: "通过 {source} 请求",
    description:
      "Why a sandbox is suspended: a request through a surface, by no one shown",
  },
  "sandboxGroupPages.suspendCauseUnavailable": {
    message: "详情不可用",
    description:
      "A suspended sandbox's status tooltip when its events could not be read",
  },
  "sandboxGroupPages.suspendCauseNone": {
    message: "未记录原因",
    description: "A suspended sandbox's status tooltip when no event says why",
  },
  "sandboxGroupPages.loading": {
    message: "正在加载",
    description: "Loading text",
  },
  "sandboxGroupPages.loadSnapshotsError": {
    message: "无法加载快照",
    description: "Snapshots failed to load",
  },
  "sandboxGroupPages.noSnapshotsRunning": {
    message: "此沙箱还没有快照。可以用 CLI 或 SDK 捕获一个。",
    description: "Snapshots tab of a running sandbox",
  },
  "sandboxGroupPages.noSnapshotsEnded": {
    message: "此沙箱没有创建过快照。",
    description: "Snapshots tab of an ended sandbox",
  },
  "sandboxGroupPages.detailSandboxId": {
    message: "沙箱 ID",
    description: "Detail label",
  },
  "sandboxGroupPages.detailGroup": {
    message: "组",
    description: "Detail label",
  },
  "sandboxGroupPages.detailPlan": {
    message: "套餐",
    description: "Detail label",
  },
  "sandboxGroupPages.planSize": {
    message: "{plan}（{cpus} 核 CPU，{memory} GB 内存）",
    description: "A plan with its size",
  },
  "sandboxGroupPages.detailCreated": {
    message: "创建时间",
    description: "Detail label",
  },
  "sandboxGroupPages.detailEnded": {
    message: "结束时间",
    description: "Detail label",
  },
  "sandboxGroupPages.detailCost": {
    message: "费用",
    description:
      "Detail label: what the bill charges the sandbox so far, in USD (Render's drawer's Cost)",
  },
  "sandboxGroupPages.detailDuration": {
    message: "持续时间",
    description: "Detail label",
  },
  "sandboxGroupPages.detailTimeout": {
    message: "超时",
    description: "Detail label",
  },
  "sandboxGroupPages.detailIdleTimeout": {
    message: "空闲超时",
    description: "Detail label",
  },
  "sandboxGroupPages.off": {
    message: "关闭",
    description: "A timeout that is off",
  },
  "sandboxGroupPages.detailNetwork": {
    message: "网络",
    description: "Detail label",
  },
  "sandboxGroupPages.networkAllowAll": {
    message: "全部允许",
    description: "Network policy",
  },
  "sandboxGroupPages.networkDenyAll": {
    message: "全部拒绝",
    description: "Network policy",
  },
  "sandboxGroupPages.networkAllowList": {
    message: "允许列表",
    description: "Network policy",
  },
  "sandboxGroupPages.detailSource": {
    message: "启动来源",
    description: "Detail label",
  },
  "sandboxGroupPages.goToSnapshot": {
    message: "前往快照",
    description: "Link to the snapshot a sandbox started from",
  },
  "sandboxGroupPages.goToImage": {
    message: "前往镜像",
    description: "Link to the image a sandbox started from",
  },
  "sandboxGroupPages.detailTrigger": {
    message: "触发方式",
    description: "Detail label: what started the sandbox",
  },
  "sandboxGroupPages.detailUser": {
    message: "用户",
    description: "Detail label: who started the sandbox",
  },
  "sandboxGroupPages.detailError": {
    message: "错误",
    description: "Detail label",
  },
  "sandboxGroupPages.errorUnknown": {
    message: "bex 无法确定此沙箱出错的原因。请重试，或带上沙箱 ID {support}。",
    description: "An errored sandbox with no known reason",
  },
  "sandboxGroupPages.snapshotCapturing": {
    message: "捕获中",
    description: "Snapshot status",
  },
  "sandboxGroupPages.snapshotAvailable": {
    message: "可用",
    description: "Snapshot status",
  },
  "sandboxGroupPages.snapshotFailed": {
    message: "失败",
    description: "Snapshot status",
  },
  "sandboxGroupPages.snapshotFailureInternal": {
    message: "内部错误导致捕获中止。",
    description: "Snapshot failure",
  },
  "sandboxGroupPages.snapshotFailureTimeout": {
    message: "此次捕获超时。",
    description: "Snapshot failure",
  },
  "sandboxGroupPages.snapshotFailureSourceTerminated": {
    message: "源沙箱在捕获完成前已被终止。",
    description: "Snapshot failure",
  },
  "sandboxGroupPages.snapshotFailureSourceErrored": {
    message: "源沙箱在捕获完成前出错。",
    description: "Snapshot failure",
  },
  "sandboxGroupPages.snapshotFailedHelp": {
    message: "请创建新快照重试。新沙箱无法从此快照启动。",
    description: "After a snapshot failure",
  },
  "sandboxGroupPages.noMatchingSnapshots": {
    message: "没有匹配的快照",
    description: "Empty state with filters",
  },
  "sandboxGroupPages.firstSnapshotTitle": {
    message: "创建你的第一个快照",
    description: "Empty state title of the Snapshots page",
  },
  "sandboxGroupPages.firstSnapshotDescription": {
    message:
      "捕获快照以保存沙箱的文件。之后可以从同一状态启动新沙箱，无需重新完成所有设置。",
    description: "Empty state body of the Snapshots page",
  },
  "sandboxGroupPages.firstSnapshotNeedsRunning": {
    message: "你需要一个正在运行的沙箱才能创建快照。",
    description: "Empty state note",
  },
  "sandboxGroupPages.starterSnapshotSandbox": {
    message: "为正在运行的沙箱创建快照",
    description: "Starter step",
  },
  "sandboxGroupPages.starterStartFromSnapshot": {
    message: "从快照创建沙箱",
    description: "Starter step",
  },
  "sandboxGroupPages.starterSnapshotCode": {
    message: "配置你的代码",
    description: "Starter step",
  },
  "sandboxGroupPages.colSnapshot": { message: "快照", description: "Column" },
  "sandboxGroupPages.colSourceSandbox": {
    message: "源沙箱",
    description: "Column and detail label",
  },
  "sandboxGroupPages.colSize": {
    message: "大小",
    description: "Column and detail label",
  },
  "sandboxGroupPages.colCaptured": {
    message: "捕获时间",
    description: "Column and detail label",
  },
  "sandboxGroupPages.colExpires": {
    message: "到期时间",
    description: "Column and detail label",
  },
  "sandboxGroupPages.never": {
    message: "永不",
    description: "A snapshot that never expires",
  },
  "sandboxGroupPages.snapshotGoneTitle": {
    message: "未找到快照",
    description: "A snapshot that does not exist here",
  },
  "sandboxGroupPages.snapshotGoneDescription": {
    message: "{id} 不是你在此工作区中可以查看的快照。它可能已被删除或已过期。",
    description: "A snapshot that does not exist here",
  },
  "sandboxGroupPages.detailType": {
    message: "类型",
    description: "Detail label: snapshot kind",
  },
  "sandboxGroupPages.kindFilesystem": {
    message: "文件系统",
    description: "Snapshot kind",
  },
  "sandboxGroupPages.kindRuntime": {
    message: "运行时",
    description: "Snapshot kind",
  },
  "sandboxGroupPages.detailResourceConstraint": {
    message: "资源约束",
    description: "Detail label: the plan a snapshot needs",
  },
  "sandboxGroupPages.detailLifecycle": {
    message: "生命周期",
    description: "Detail label",
  },
  "sandboxGroupPages.lifecycleKept": {
    message: "保留至删除",
    description: "A snapshot with no time to live",
  },
  "sandboxGroupPages.lifecycleAfterUse": {
    message: "最后一次使用 {days} 天后过期",
    description: "A snapshot's time to live",
  },
  "sandboxGroupPages.noSandboxesFromSnapshot": {
    message: "还没有从此快照启动的沙箱。",
    description: "Snapshot drawer's sandboxes",
  },
  "sandboxGroupPages.restoreTitle": {
    message: "从此快照启动沙箱",
    description: "Snapshot drawer starter code",
  },
  "sandboxGroupPages.deleteSnapshot": {
    message: "删除快照",
    description: "Button",
  },
  "sandboxGroupPages.deleteSnapshotTitle": {
    message: "删除快照？",
    description: "Confirmation title",
  },
  "sandboxGroupPages.deleteSnapshotDescription": {
    message:
      "这将永久删除 {name}。新沙箱将无法从它启动，已从它启动的沙箱会继续运行。",
    description: "Confirmation body",
  },
  "sandboxGroupPages.deleteSnapshotError": {
    message: "无法删除快照，请重试。",
    description: "Toast",
  },
  "sandboxGroupPages.snapshotDeleted": {
    message: "已删除快照 {name}",
    description: "Toast",
  },
  "sandboxGroupPages.imageQueued": {
    message: "排队中",
    description: "Image status",
  },
  "sandboxGroupPages.imageImporting": {
    message: "导入中",
    description: "Image status",
  },
  "sandboxGroupPages.imageAvailable": {
    message: "可用",
    description: "Image status",
  },
  "sandboxGroupPages.imageUnavailable": {
    message: "不可用",
    description: "Image status: no version can start a sandbox",
  },
  "sandboxGroupPages.imageFailed": {
    message: "失败",
    description: "Image version status",
  },
  "sandboxGroupPages.imageLatest": {
    message: "最新",
    description: "The newest available version of an image",
  },
  "sandboxGroupPages.imageImportingHelp": {
    message: "在此版本导入完成前，沙箱会从最新的可用版本启动。",
    description: "A version still importing",
  },
  "sandboxGroupPages.imageFailureTimeout": {
    message: "导入耗时过长。",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureRetries": {
    message: "多次尝试后导入仍然失败。",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureCredentials": {
    message: "bex 无法拉取该镜像。请检查镜像仓库凭据。",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureNotFound": {
    message: "bex 找不到该镜像。请检查镜像名称和标签。",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailurePull": {
    message: "bex 无法拉取该镜像。",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailurePlatform": {
    message: "该镜像适用于 {platform}。沙箱仅支持 linux/amd64。",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureMissing": {
    message:
      "该镜像缺少 {what}，而沙箱启动需要它。请使用带 shell 的镜像，例如 slim 或 Alpine 变体。",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureConvert": {
    message: "bex 无法转换该镜像。请尝试重新导入。",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureLayers": {
    message: "bex 无法读取该镜像的层。",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureStart": {
    message: "导入无法启动。",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureStopped": {
    message: "导入在完成前停止了。",
    description: "Image failure",
  },
  "sandboxGroupPages.loadImagesError": {
    message: "无法加载镜像",
    description: "Images failed to load",
  },
  "sandboxGroupPages.noMatchingImages": {
    message: "没有匹配的镜像",
    description: "Empty state with a search",
  },
  "sandboxGroupPages.firstImageTitle": {
    message: "导入你的第一个镜像",
    description: "Empty state title of the Custom images page",
  },
  "sandboxGroupPages.firstImageDescription": {
    message:
      "从镜像仓库导入镜像，沙箱即可从它启动。用 CLI 或 SDK 导入一个镜像，然后从它启动沙箱。",
    description: "Empty state body of the Custom images page",
  },
  "sandboxGroupPages.starterImportImage": {
    message: "导入镜像（linux/amd64）",
    description: "Starter step",
  },
  "sandboxGroupPages.starterStartFromImage": {
    message: "从镜像创建沙箱",
    description: "Starter step",
  },
  "sandboxGroupPages.starterImportCode": {
    message: "导入镜像",
    description: "Starter step",
  },
  "sandboxGroupPages.colImage": { message: "镜像", description: "Column" },
  "sandboxGroupPages.colSourceImage": {
    message: "来源",
    description: "Column: the registry image",
  },
  "sandboxGroupPages.colLatestAvailable": {
    message: "最新可用版本",
    description: "Column: the newest available version's digest",
  },
  "sandboxGroupPages.colUpdated": {
    message: "更新时间",
    description: "Column: the newest import",
  },
  "sandboxGroupPages.imageGoneTitle": {
    message: "未找到镜像",
    description: "An image name with no versions",
  },
  "sandboxGroupPages.imageGoneDescription": {
    message: "此组中没有名为 {name} 的镜像。",
    description: "An image name with no versions",
  },
  "sandboxGroupPages.detailLatestAvailable": {
    message: "最新可用版本",
    description: "Detail label",
  },
  "sandboxGroupPages.detailImageSource": {
    message: "来源",
    description: "Detail label: the registry",
  },
  "sandboxGroupPages.detailImage": {
    message: "镜像",
    description: "Detail label",
  },
  "sandboxGroupPages.detailDigest": {
    message: "摘要",
    description: "Detail label",
  },
  "sandboxGroupPages.detailVersionId": {
    message: "版本 ID",
    description: "Detail label",
  },
  "sandboxGroupPages.noSandboxesFromImage": {
    message: "还没有从此镜像启动的沙箱。",
    description: "Image drawer's sandboxes",
  },
  "sandboxGroupPages.general": {
    message: "常规",
    description: "Settings section",
  },
  "sandboxGroupPages.makeDefault": {
    message: "设为默认",
    description: "Button: make this the workspace's default group",
  },
  "sandboxGroupPages.madeDefault": {
    message: "{name} 现在是默认沙箱组",
    description: "Toast",
  },
  "sandboxGroupPages.nameHelp": {
    message: "沙箱组的唯一名称。",
    description:
      "Help under the Name row on a sandbox group's Settings page (Render's words)",
  },
  "sandboxGroupPages.namePlaceholder": {
    message: "example-agent-sandboxes",
    description:
      "Placeholder of the emptied Name field on a sandbox group's Settings page (Render's example)",
  },
  "sandboxGroupPages.nameEdit": {
    message: "编辑名称",
    description: "Accessible name of the Name row's edit (pencil) button",
  },
  "sandboxGroupPages.nameRequired": {
    message: "必填",
    description: "Error under the Name field when it is empty",
  },
  "sandboxGroupPages.nameSaved": {
    message: "已保存名称",
    description: "Toast after a sandbox group was renamed",
  },
  "sandboxGroupPages.limitHelp": {
    message: "此组中可同时运行的沙箱数量上限。",
    description:
      "Help under the read-only Concurrency limit row on a sandbox group's Settings page (Render's words)",
  },
  "sandboxGroupPages.customImages": {
    message: "自定义镜像",
    description:
      "What a group delete removes: its imported images, in Render's longer words for them there",
  },
  "sandboxGroupPages.brokeredCredentials": {
    message: "代理凭据",
    description: "What a group delete removes",
  },
  "sandboxGroupPages.deleteRow": {
    message: "{label}: {n}",
    description:
      "One row of the delete confirmation's list: what goes with the group and how many",
  },
  "sandboxGroupPages.deleteCountActiveSuspended": {
    message: "{active} 个活动，{suspended} 个已挂起",
    description:
      "Count of a group's sandboxes in the delete confirmation, with suspended ones (Render's words)",
  },
  "sandboxGroupPages.deleteCountActive": {
    message: "{active} 个活动",
    description:
      "Count of a group's sandboxes in the delete confirmation, none suspended (Render's words)",
  },
  "sandboxGroupPages.deleteCountAvailable": {
    message: "{n} 个可用",
    description:
      "Count of a group's available snapshots in the delete confirmation (Render's words)",
  },
  "sandboxGroupPages.deleteCountImages": {
    message: "{n} 个镜像",
    description:
      "Count of a group's custom images in the delete confirmation (Render's words)",
  },
  "sandboxGroupPages.deleteCountCredentials": {
    message: "{n} 个凭据",
    description:
      "Count of a group's brokered credentials in the delete confirmation (Render's words)",
  },
  "sandboxGroupPages.deleteGroup": {
    message: "删除沙箱组",
    description: "Button and section",
  },
  "sandboxGroupPages.deleteGroupHelp": {
    message: "删除此组及其沙箱、快照、镜像和凭据。",
    description: "Delete section help",
  },
  "sandboxGroupPages.deleteGroupDefault": {
    message: "工作区的默认组无法删除。请先将另一个组设为默认组。",
    description: "Delete section help for the default group",
  },
  "sandboxGroupPages.deleteGroupTitle": {
    message: "删除沙箱组？",
    description: "Confirmation title",
  },
  "sandboxGroupPages.deleteGroupDescription": {
    message: "沙箱组 {name} 将被永久删除，其运行历史、日志和设置也会一并删除：",
    description: "Confirmation body",
  },
  "sandboxGroupPages.deleteGroupStops": {
    message: "通过 SDK、CLI 或 API 使用此组的一切都将停止工作。",
    description: "Confirmation body",
  },
  "sandboxGroupPages.groupDeleted": {
    message: "已删除沙箱组 {name}",
    description: "Toast",
  },
  "sandboxGroupPages.linkLoadError": {
    message: "无法打开链接，请稍后再试。",
    description: "A link by id failed to resolve",
  },
  "sandboxGroupPages.backToGroups": {
    message: "前往沙箱组",
    description: "Button",
  },
  "sandboxGroupPages.imageActions": {
    message: "镜像操作",
    description: "Menu of an image's drawer, Render's words (w22/066)",
  },
  "sandboxGroupPages.versionActions": {
    message: "版本操作",
    description: "Menu of an image version's drawer, Render's words (w22/066)",
  },
  "sandboxGroupPages.createFromLatestVersion": {
    message: "从最新版本创建沙箱",
    description:
      "Image menu item: open the starter code to start a sandbox from the newest available version, Render's words",
  },
  "sandboxGroupPages.createFromThisVersion": {
    message: "从此版本创建沙箱",
    description:
      "Version menu item: open the starter code to start a sandbox from this version, Render's words",
  },
  "sandboxGroupPages.createFromVersionTitle": {
    message: "从此版本创建沙箱",
    description:
      "Dialog title: starter code for a sandbox from one image version, Render's words",
  },
  "sandboxGroupPages.createFromImageTitle": {
    message: "从此镜像创建沙箱",
    description:
      "Dialog title: starter code for a sandbox from an image by name, Render's words",
  },
  "sandboxGroupPages.starterCreateFromVersion": {
    message: "从此版本创建沙箱",
    description:
      "Starter step: the CLI command that starts a sandbox from this version",
  },
  "sandboxGroupPages.starterCreateFromImage": {
    message: "从此镜像创建沙箱",
    description:
      "Starter step: the CLI command that starts a sandbox from this image",
  },
  "sandboxGroupPages.starterSetUpCode": {
    message: "设置代码",
    description: "Starter step: the SDK starter file, Render's words",
  },
  "sandboxGroupPages.starterFromVersionCode": {
    message: "以下是从此版本启动沙箱的入门代码。",
    description:
      "Starter step body: the SDK file starts a sandbox from this version",
  },
  "sandboxGroupPages.starterFromImageCode": {
    message: "以下是从此镜像启动沙箱的入门代码。",
    description:
      "Starter step body: the SDK file starts a sandbox from this image",
  },
  "sandboxGroupPages.backToImage": {
    message: "返回 {name}",
    description:
      "Accessible name of the version view's back link to its image, Render's words",
  },
  "sandboxGroupPages.copyDigest": {
    message: "复制摘要",
    description: "Copy button: an image version's digest, Render's words",
  },
  "sandboxGroupPages.detailStarted": {
    message: "开始时间",
    description:
      "Detail label: when an image version's import started, Render's words",
  },
  "sandboxGroupPages.detailFinished": {
    message: "完成时间",
    description:
      "Detail label: when an image version's import finished, Render's words",
  },
  "sandboxGroupPages.imageVersionInternalError": {
    message: "内部错误导致此导入停止。",
    description:
      "Failed version banner: a reason bex has no words for, shown beneath, Render's words",
  },
  "sandboxGroupPages.imageVersionFailed": {
    message: "此导入失败。",
    description: "Failed version banner with no reason, Render's words",
  },
};

export default zh;

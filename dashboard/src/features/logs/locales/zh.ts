import type { TranslationEntry } from "@/i18n";

const zhLogs: Record<string, TranslationEntry> = {
  "logs.rangeLabel": {
    message: "日志历史范围",
    description: "Accessible label for the relative log-history range controls",
  },
  "logs.rangeLiveTail": {
    message: "实时日志",
    description:
      "Log explorers (w3/m537): the first entry of the time range picker, Render's Live tail; picking it streams new lines, and every other range is a snapshot",
  },
  "logs.retentionWindow_other": {
    message: "{plan} 套餐保留 {count} 天的日志。",
    description:
      "Log range picker hint: how many days the workspace plan keeps logs (w9/m389, from bex-api logRetention)",
  },
  "logs.retentionUpgrade_other": {
    message: "升级到 {plan} 可保留 {count} 天。",
    description:
      "Log range picker hint: the cheapest plan that keeps logs longer, and its days (w9/m389)",
  },
  "logs.typeLabel": {
    message: "日志类型",
    description: "Accessible label for the log-type filter dropdown",
  },
  "logs.typeAll": {
    message: "全部日志",
    description: "Log-type filter option: no type filter",
  },
  "logs.typeApplication": {
    message: "应用日志",
    description: "Log-type filter option: application (app) logs",
  },
  "logs.typeRequest": {
    message: "请求日志",
    description:
      "Log-type filter option: request logs (Traefik access lines, from the durable store)",
  },
  "logs.typeRequestPlanRequired": {
    message: "需要 Pro 或更高套餐。",
    description:
      "Tooltip on the disabled Request logs option of a web service's Log type dropdown on a plan without request logs (Hobby), Render's words (w3/122); followed by the logs.typeRequestUpgrade link",
  },
  "logs.typeRequestUpgrade": {
    message: "升级套餐",
    description:
      "Link after logs.typeRequestPlanRequired in the disabled Request logs option's tooltip; opens the plan page (Render's words, w3/122)",
  },
  "logs.levelLabel": {
    message: "级别",
    description: "Accessible label for the log-level filter dropdown",
  },
  "logs.levelAll": {
    message: "全部级别",
    description: "Level filter option: no level filter",
  },
  "logs.methodLabel": {
    message: "方法",
    description: "Accessible label for the HTTP-method filter dropdown",
  },
  "logs.methodAll": {
    message: "全部方法",
    description: "Method filter option: no method filter",
  },
  "logs.statusCodeLabel": {
    message: "状态码",
    description: "Accessible label for the HTTP-status filter dropdown",
  },
  "logs.statusCodeAll": {
    message: "全部状态",
    description: "Status-code filter option: no status filter",
  },
  "logs.instanceLabel": {
    message: "实例",
    description: "Accessible label for the instance (replica) filter dropdown",
  },
  "logs.instanceAll": {
    message: "全部实例",
    description: "Instance filter option: no instance filter",
  },
  "logs.filterByInstance": {
    message: "按实例 {instance} 筛选日志",
    description:
      "Accessible label for the clickable instance slug on an application log line",
  },
  "logs.pathLabel": {
    message: "请求路径",
    description: "Accessible label for the request-path filter input",
  },
  "logs.filtersButton": {
    message: "筛选",
    description:
      "Trigger for the structured-filters popover (level/method/status/instance/path)",
  },
  "logs.chipRemove": {
    message: "移除{label}筛选",
    description:
      "Accessible label for an active-filter chip's clear button; {label} is the filter's field name",
  },
  "logs.addFilter": {
    message: "添加筛选条件",
    description:
      "Search box menu (w4/m887): Render's heading over the fields a search can filter on (level:, status_code:, ...)",
  },
  "logs.commonFilterValues": {
    message: "常用筛选值",
    description:
      "Search box (w4/m887): Render's heading over the values a filter chip being edited can take",
  },
  "logs.syntaxTips": {
    message: "语法提示",
    description:
      "Search box menu (w4/m887): Render's link to the logging docs on wildcards and regular expressions",
  },
  "logs.enterToAddFilter": {
    message: "按 {key} 添加为筛选条件",
    description:
      "Search box menu (w4/m887): hint on the highlighted field; {key} is the Enter key drawn as a key cap",
  },
  "logs.enterToSearch": {
    message: "按 {key} 搜索",
    description:
      "Search box (w4/m887): hint on a filter chip's highlighted value; {key} is the Enter key drawn as a key cap",
  },
  "logs.arrowsToNavigate": {
    message: "按 {key} 浏览选项",
    description:
      "Search box menus (w4/m887): footer hint; {key} is the up and down arrow keys drawn as key caps",
  },
  "logs.filterValueLabel": {
    message: "{label} 筛选条件的值",
    description:
      "Search box (w4/m887): accessible name of the value field inside a filter chip; {label} is the field's name, such as level or status_code",
  },
  "logs.pathPlaceholder": {
    message: "按路径筛选",
    description: "Placeholder for the request-path filter input",
  },
  "logs.hostLabel": {
    message: "请求主机",
    description:
      "Accessible label for the request-host filter input and its chip (Render's host log filter, w4/538)",
  },
  "logs.hostPlaceholder": {
    message: "按主机筛选",
    description: "Placeholder for the request-host filter input",
  },
  "logs.liveUnsupported": {
    message:
      "实时日志不可用——方法、状态码、路径和主机只筛选请求日志，应用日志无法按这些条件实时跟踪。",
    description:
      "Note when the chosen log type cannot carry an active filter, so live tail is off (a request filter on app logs)",
  },
  "logs.storeRequiredTitle": {
    message: "请求日志需要日志存储",
    description:
      "Empty-state title when a request/structured-filter query hits a deployment with no durable store (503)",
  },
  "logs.storeRequiredBody": {
    message:
      "请求日志以及级别/状态/方法/路径筛选需从持久化日志存储读取，而此环境未配置该存储。在已接入存储的环境中可用。",
    description: "Empty-state body for the store-unavailable (503) state",
  },
  "logs.requestPlanTitle": {
    message: "HTTP 请求日志需要 Pro 套餐",
    description:
      "Notice title in place of Request logs on a Hobby workspace (PLAN_FEATURE_REQUIRED, w8/m138)",
  },
  "logs.requestPlanBody": {
    message:
      "请求日志仅在 Pro 及更高套餐中提供。此工作区为 Hobby 套餐，因此只显示应用日志和构建日志。",
    description:
      "Notice body in place of Request logs on a Hobby workspace (w8/m138)",
  },
  "logs.searchPlaceholder": {
    message: "搜索日志",
    description: "Placeholder for the log search box (text filter)",
  },
  "logs.linesLabel": {
    message: "日志行",
    description:
      "Accessible name of the scrollable log list, which takes keyboard focus so arrow keys and Page Up/Down scroll it",
  },
  "logs.linesKeysHint": {
    message:
      "使用方向键和 Page Up/Page Down 滚动，按 Tab 在行间移动，按 Enter 仅显示该行的实例，按 Shift+F10 打开其菜单。",
    description:
      "Log list: screen-reader description of the focused log list's keys (w4/m887) - the arrow and Page keys scroll it as Render's do, Tab moves between the lines in view, Enter shows only the focused line's instance, Shift+F10 opens its menu",
  },
  "logs.linesKeysShort": {
    message:
      "↑↓ PgUp PgDn 滚动 · Tab：下一行 · Enter：仅显示此实例 · Shift+F10：菜单",
    description:
      "Log list: the keys of the focused log list, shown in its corner while it has keyboard focus (w4/m887) - the arrow and Page keys scroll, Tab moves to the next line, Enter shows only that line's instance, Shift+F10 opens the line's menu",
  },
  "logs.returnToBottom": {
    message: "返回底部",
    description:
      "Log list (w3/m528): accessible name and tooltip of Render's icon-only Return to Bottom button, shown while the reader is scrolled away from the newest line (ascending order)",
  },
  "logs.returnToTop": {
    message: "返回顶部",
    description:
      "Log list (w3/m528): accessible name and tooltip of Render's icon-only Return to Top button, shown while the reader is scrolled away from the newest line (descending order)",
  },
  "logs.newLogs": {
    message: "新日志",
    description:
      "Log list (w3/m528): Render's held-lines button while a live tail holds fewer than 10 new lines back from a reader scrolled away",
  },
  "logs.newLogsCount_other": {
    message: "{count}+ 条新日志",
    description:
      "Log list (w3/m528): Render's held-lines button for 10 or more held lines; count is the held count rounded up to a multiple of 5, at most 100, followed by a plus sign",
  },
  "logs.newLogsInLiveTail": {
    message: "实时日志中有新日志",
    description:
      "Log list (w3/m528): Render's button on a preset range when a new line arrived; clicking it picks Live tail (w3/m537)",
  },
  "logs.switchToLiveTail": {
    message: "切换到实时",
    description:
      "Log list (w3/m528): tooltip of the New logs in Live Tail button",
  },
  "logs.dismiss": {
    message: "关闭",
    description:
      "Log list (w3/m528): accessible name of the x that hides the New logs in Live Tail button",
  },
  "logs.lineMenu": {
    message: "日志行选项",
    description:
      "Log list (w3/m528): accessible name and tooltip of the row menu button (...) on a hovered log line",
  },
  "logs.copyLogLine": {
    message: "复制日志行",
    description:
      "Log row menu (w3/m528): copies the line without its time, as Render's Copy log line",
  },
  "logs.lineCopied": {
    message: "已复制！",
    description:
      "Log row menu (w3/m528): toast after Copy log line, Render's 'Copied!'",
  },
  "logs.lineCopyFailed": {
    message: "无法复制日志行",
    description:
      "Log row menu (w3/m528): toast when the clipboard refused the copied line",
  },
  "logs.viewInContext": {
    message: "查看上下文",
    description:
      "Log row menu (w3/m528): opens a new tab on the same explorer, unfiltered, 10 minutes either side of the line",
  },
  "logs.sshIntoInstance": {
    message: "SSH 连接到实例",
    description:
      "Log row menu (w3/m528): opens the service's Shell on the line's instance in a new tab",
  },
  "logs.sshInstanceNotRunning": {
    message: "只能 SSH 连接到正在运行的实例。这个实例不可用。",
    description:
      "Log row menu (w3/m528): Render's tooltip on a disabled SSH into instance item, for an instance that is no longer running",
  },
  "logs.linesKeysHintMenu": {
    message:
      "使用方向键和 Page Up/Page Down 滚动，按 Tab 在行间移动，按 Shift+F10 打开该行的菜单。",
    description:
      "Log list without an instance filter: screen-reader description of its keys (w4/m887) - the arrow and Page keys scroll, Tab moves between lines, Shift+F10 opens the line's menu",
  },
  "logs.linesKeysShortMenu": {
    message: "↑↓ PgUp PgDn 滚动 · Tab：下一行 · Shift+F10：菜单",
    description:
      "Log list without an instance filter: its keys, shown in its corner while it has keyboard focus (w4/m887)",
  },
  "logs.themeSettings": {
    message: "主题设置",
    description:
      "Log explorer Options menu (w3/m528): Render's last item, a link to the Appearance section of account Settings",
  },
  "logs.endOfLog": {
    message: "日志结束",
    description:
      "Closing line after the last row of a log that will not grow (a finished deploy's), so a short log reads as complete",
  },
  "logs.loading": {
    message: "正在加载日志……",
    description: "Shown while the first historical page is loading",
  },
  "logs.loadingOlder": {
    message: "正在加载更早的日志……",
    description:
      "Shown at the top of the pane while a page-back request is in flight",
  },
  "logs.loadOlder": {
    message: "加载更早的日志",
    description:
      "Button in the truncation notice that fetches the next older page — the keyboard/underfilled-pane path to what scrolling to the top does",
  },
  "logs.truncatedNotice": {
    message: "此时间范围仅加载了一部分。加载更早的日志以继续。",
    description:
      "Banner when hasMore is true: more of the selected range remains unloaded, however many older pages are already shown, so it names no line count (w4/280)",
  },
  "logs.partialSearchNotice": {
    message: "目前只搜索了此范围内最新的一部分——加载更早的日志以继续搜索。",
    description:
      "Banner when a time-boxed search returned less than a page but hasMore is true: the older part of the range is unsearched, not empty (w4/m140)",
  },
  "logs.streaming": {
    message: "实时——正在接收新日志",
    description: "Status under the log list when the SSE tail is connected",
  },
  "logs.disconnected": {
    message: "实时日志已断开——正在重连……",
    description: "Banner when the SSE stream drops",
  },
  "logs.emptyTitle": {
    message: "此时间范围内暂无日志",
    description:
      "Empty-state title when the selected (always-bounded) history range holds no lines. Never claims the service has never logged — the range can't establish that (w6/m111)",
  },
  "logs.emptyBody": {
    message: "所选时间范围内没有日志。",
    description:
      "Empty-state body with no filters applied — honest about the bounded window, not the service's whole history (w6/m111)",
  },
  "logs.emptyFilteredBody": {
    message: "没有匹配这些筛选条件的日志。",
    description:
      "Empty-state body when a type/text/structured filter yields nothing",
  },
  "logs.emptyFilteredTitle": {
    message: "没有匹配的日志",
    description:
      "Empty-state title when a type/text/structured filter yields nothing",
  },
  "logs.errorTitle": {
    message: "加载日志时出了问题",
    description:
      "Log explorer: title when a log read fails, whatever the reason, Render's (w4/821)",
  },
  "logs.errorBody": {
    message: "请刷新页面重试。",
    description:
      "Log explorer: body under logs.errorTitle when the read has no reason to show (a transport failure, an internal error)",
  },
  "logs.errorTimeout": {
    message: "你的搜索已超时。请尝试缩小时间范围。",
    description:
      "Log explorer: body under logs.errorTitle when the search ran out of the server's time budget (QUERY_TIMEOUT), Render's (w4/821)",
  },
  "logs.errorUnavailable": {
    message: "日志暂时不可用。请几分钟后再试。",
    description:
      "Log explorer: body under logs.errorTitle when the log source is unavailable (a 502 to 504, or no log source), Render's (w4/821)",
  },
  "logs.errorNotFound": {
    message: "此资源已不存在，因此没有可显示的日志。",
    description:
      "Log explorer: body under logs.errorTitle when the resource is gone (NOT_FOUND), Render's (w4/821)",
  },
  "logs.errorForbidden": {
    message: "你没有查看这些日志的权限。",
    description:
      "Log explorer: body under logs.errorTitle when the caller may not read the logs (FORBIDDEN), Render's (w4/821)",
  },
  "logs.errorRateLimited": {
    message: "日志请求过多。请稍等片刻，然后重试。",
    description:
      "Log explorer: body under logs.errorTitle when the read was rate limited (a 429), Render's (w4/821)",
  },
  "logs.filtersDone": {
    message: "完成",
    description: "Logs tab: button closing the Filters panel",
  },
  "logs.emptyBodyRange": {
    message: "请选择更长的时间范围，或切换到实时日志以查看新日志。",
    description:
      "Logs tab: body when the chosen range holds no lines, under logs.emptyTitle \u2014 what to try next",
  },
  "logs.newestTitle": {
    message: "暂无可显示的日志",
    description:
      "Log explorers (w4/m884, Render's words): title of the empty state on a preset range with no lines and no search, while the newest line in the explorer's scope is read or once it is found",
  },
  "logs.newestBody": {
    message: "请尝试扩大时间范围，或确认你的服务正在运行并输出日志。",
    description:
      "Log explorers (w4/m884, Render's words): first line of the body under logs.newestTitle",
  },
  "logs.newestCaptured": {
    message: "最近的日志采集于{ago}。",
    description:
      'Log explorers (w4/m884, Render\'s words): second line of the body under logs.newestTitle; ago is how long ago the newest line was captured, already worded with its direction ("3 hours ago", "vor 3 Stunden")',
  },
  "logs.newestCapturedJustNow": {
    message: "最近的日志采集于不到 1 分钟前。",
    description:
      "Log explorers (w4/m884, Render's words): logs.newestCaptured when the newest line is under a minute old",
  },
  "logs.newestJump": {
    message: "跳转到最近的日志",
    description:
      "Log explorers (w4/m884, Render's words): button under logs.newestTitle that switches to the shortest time range showing the newest line, keeping every filter",
  },
  "logs.retentionEmptyTitle_other": {
    message: "过去 {count} 天内没有日志",
    description:
      "Log explorers (w4/m884, Render's words): title of the empty state when the workspace plan's log window holds no line in the explorer's scope; count is the plan's days",
  },
  "logs.retentionEmptyBody_other": {
    message: "你的工作区保留 {count} 天的日志。",
    description:
      "Log explorers (w4/m884, Render's words): body under logs.retentionEmptyTitle; count is the plan's days",
  },
  "logs.retentionEmptyUpgrade": {
    message: "如需更长的保留期，可以考虑{link}。",
    description:
      "Log explorers (w4/m884, Render's words): sentence after logs.retentionEmptyBody on a plan with a longer-keeping plan above it; link is a link to the plan page whose text is logs.retentionEmptyUpgradeLink",
  },
  "logs.retentionEmptyUpgradeLink": {
    message: "升级套餐",
    description:
      "Log explorers (w4/m884): the link text inside logs.retentionEmptyUpgrade, opening the plan page",
  },
  "logs.retentionEmptyStream": {
    message: "如需更长的保留期，可以考虑{link}",
    description:
      "Log explorers (w6/m1100, Render's words): sentence after logs.retentionEmptyBody on the plan that keeps logs longest (Render: Scale and higher); link is a link to the log streams docs whose text is logs.retentionEmptyStreamLink",
  },
  "logs.retentionEmptyStreamLink": {
    message: "将日志流式传输到兼容 syslog 的服务商。",
    description:
      "Log explorers (w6/m1100, Render's words): the link text inside logs.retentionEmptyStream, opening the log streams docs; Render's link text ends with the sentence's full stop",
  },
  "logs.retentionEmptyRuntime": {
    message:
      "如果你预期能看到最近的日志，可能有原因阻止了日志输出。请确认服务已部署并在运行。",
    description:
      "Log explorers (w4/m884, Render's words): last line of the body under logs.retentionEmptyTitle",
  },
  "logs.rangeEmptyTitle": {
    message: "没有可显示的日志",
    description:
      "Log explorers (w4/819, Render's words): title of the empty state on Live tail or a custom range with no lines and no search",
  },
  "logs.rangeEmptyLive": {
    message: "符合搜索条件的新日志条目将显示在这里。",
    description:
      "Log explorers (w4/819, Render's words): body under logs.rangeEmptyTitle on Live tail, and on a custom range that has not ended",
  },
  "logs.rangeEmptyEnded": {
    message: "所选时间范围内没有找到日志。",
    description:
      "Log explorers (w4/819, Render's words): body under logs.rangeEmptyTitle on a custom range that has ended",
  },
  "logs.rangeEmptyExpired": {
    message: "该时间范围超出了{link}",
    description:
      "Log explorers (w4/819, Render's words): body under logs.rangeEmptyTitle on a custom range that ended before the workspace plan's log window; link is a link to the logging docs whose text is logs.rangeEmptyExpiredLink",
  },
  "logs.rangeEmptyExpiredLink": {
    message: "日志保留期。",
    description:
      "Log explorers (w4/819, Render's words): the link text inside logs.rangeEmptyExpired, opening the logging docs; Render's link text ends with the sentence's full stop",
  },
  "logs.rangeEmptyExpiredUpgrade": {
    message: "可以考虑{link}。",
    description:
      "Log explorers (w4/819, Render's words): sentence after logs.rangeEmptyExpired on a plan with a longer-keeping plan above it; link is a link to the plan page whose text is logs.rangeEmptyExpiredUpgradeLink",
  },
  "logs.rangeEmptyExpiredUpgradeLink": {
    message: "升级工作区",
    description:
      "Log explorers (w4/819, Render's words): the link text inside logs.rangeEmptyExpiredUpgrade, opening the plan page",
  },
  "logs.rangeEmptyExpiredStream": {
    message: "可以考虑设置{stream}。",
    description:
      "Log explorers (w6/m1100, Render's words): sentence after logs.rangeEmptyExpired when the workspace has no default log stream, on the plan that keeps logs longest; stream is a link to the log streams docs whose text is logs.rangeEmptyExpiredStreamLink",
  },
  "logs.rangeEmptyExpiredStreamOrUpgrade": {
    message: "可以考虑设置{stream}或{upgrade}。",
    description:
      "Log explorers (w6/m1100, Render's words): sentence after logs.rangeEmptyExpired when the workspace has no default log stream, below the plan that keeps logs longest; stream is a link to the log streams docs whose text is logs.rangeEmptyExpiredStreamLink, upgrade a link to the plan page whose text is logs.rangeEmptyExpiredUpgradeLink",
  },
  "logs.rangeEmptyExpiredStreamLink": {
    message: "日志流",
    description:
      "Log explorers (w6/m1100, Render's words): the link text inside logs.rangeEmptyExpiredStream and logs.rangeEmptyExpiredStreamOrUpgrade, opening the log streams docs",
  },
  "logs.retentionEnd": {
    message: "没有更多日志可显示。更早的条目已超出你账户的{link}",
    description:
      "Log explorers (w6/m1100, Render's words): the line in place of Load older once paging back reaches the workspace plan's retention floor; link is a link to the logging docs whose text is logs.retentionEndLink",
  },
  "logs.retentionEndLink": {
    message: "日志保留期。",
    description:
      "Log explorers (w6/m1100, Render's words): the link text inside logs.retentionEnd, opening the logging docs; Render's link text ends with the sentence's full stop",
  },
  "logs.retentionEndStream": {
    message: "可以考虑设置{link}",
    description:
      "Log explorers (w6/m1100, Render's words): sentence after logs.retentionEnd when the workspace has no default log stream; link is a link to the log streams docs whose text is logs.retentionEndStreamLink",
  },
  "logs.retentionEndStreamLink": {
    message: "日志流。",
    description:
      "Log explorers (w6/m1100, Render's words): the link text inside logs.retentionEndStream, opening the log streams docs; Render's link text ends with the sentence's full stop",
  },
  "logs.allMatchingLoadedSingle": {
    message: "已加载全部匹配的日志",
    description:
      "Log explorers (w6/302, Render's words): the dashed row that ends a list with no older page left while a search narrows it, for a single line (Render leaves the count out)",
  },
  "logs.allMatchingLoaded_other": {
    message: "已加载全部 {count} 条匹配的日志",
    description:
      "Log explorers (w6/302, Render's words): the dashed row that ends a list with no older page left while a search narrows it; count is the lines loaded, at least 2 (one line reads logs.allMatchingLoadedSingle)",
  },
  "logs.openInMetrics": {
    message: "在指标中打开",
    description:
      "Log explorers (w4/m884, Render's words): link in the Custom time range dialog of a service's, Postgres's or Key Value's Logs, opening its Metrics page on the same window in a new tab",
  },
  "logs.clearFilters": {
    message: "清除筛选",
    description:
      "Logs tab: button in the no-match state that clears the search and every filter",
  },
  "logs.observabilityViewEyebrow": {
    message: "可观测性视图",
    description:
      "Eyebrow over a project observability view's name (Render's OBSERVABILITY VIEW, w3/m505)",
  },
  "logs.applicationLogsTitle": {
    message: "应用日志",
    description:
      "Document title part for a project's Application Logs view page (w3/m505)",
  },
  "logs.requestLogsTitle": {
    message: "请求日志",
    description:
      "Document title part for a project's Request Logs view page (w3/m505)",
  },
  "logs.projectScopeEmptyTitle": {
    message: "此视图中暂无可读取的内容",
    description:
      "Project log view state: the view's scope holds no resource to read (w3/m505)",
  },
  "logs.projectScopeEmptyBody": {
    message:
      "此视图读取项目的服务、定时任务、Postgres 数据库和 Key Value 实例，但目前其中还没有任何资源。",
    description:
      "Project Application Logs view with no service, cron job, Postgres or Key Value in it (w3/m505)",
  },
  "logs.projectRequestScopeEmptyBody": {
    message: "请求日志读取项目的 Web 服务，但此视图中目前还没有。",
    description:
      "Project Request Logs view with no web service in it (w3/m505)",
  },
  "logs.tooManyResourcesTitle": {
    message: "资源过多",
    description:
      "Project log view state: the view covers more resources than one log read does (Render's Too many resources, w4/m886)",
  },
  "logs.tooManyResourcesBody": {
    message:
      "日志一次最多可显示 100 个资源。请使用筛选器按环境、资源类型或资源缩小此视图。",
    description:
      "Body of the Too many resources state, in Render's words: the cap and the filters that narrow the view (w4/m886)",
  },
  "logs.projectEmptyTitle": {
    message: "此时间范围内没有日志",
    description:
      "Project log view state: its resources logged nothing in the selected range (w3/m505)",
  },
  "logs.projectEmptyBody": {
    message: "此视图中的资源在所选时间范围内没有记录任何日志。",
    description:
      "Project log view state body: no line in the range from any of its resources (w3/m505)",
  },
  "logs.missingViewWarning": {
    message: "无法加载该已保存的搜索。正在显示所有日志。",
    description:
      "Inline warning over a project log view page whose savedSearchId names no view it could load: the page shows all of the project's logs (Render's words, w2/086)",
  },
  "logs.projectNoResources": {
    message: "此项目还没有包含日志的资源。",
    description:
      "A project log view page when the project has no resources: Render's one sentence in place of the page (w2/086)",
  },
  "logs.newView": {
    message: "新建视图",
    description:
      "Project sidebar button that opens the TYPE menu for a new observability view (w3/m507, Render's '+ New View')",
  },
  "logs.newViewTypeHeading": {
    message: "类型",
    description:
      "Heading of the New View menu listing view types (Render's TYPE)",
  },
  "logs.editView": {
    message: "编辑视图",
    description:
      "Observability view header button that opens the Edit view modal (w3/m507)",
  },
  "logs.duplicateView": {
    message: "复制",
    description:
      "Observability view header button that copies the view (w3/m507)",
  },
  "logs.deleteView": {
    message: "删除视图",
    description:
      "Accessible name of the observability view's trash button (w3/m507) and title of its confirmation, Render's `Delete view` (w2/093)",
  },
  "logs.deleteViewBody": {
    message: "视图“{name}”将对项目中的所有人移除。此操作无法撤销。",
    description:
      "Body of the delete-view confirmation, Render's sentence: views are shared by the whole project (w3/m507, w2/093); name is the view's name",
  },
  "logs.deleteViewConfirm": {
    message: "删除",
    description:
      "Confirm button of the delete-view confirmation, Render's plain `Delete` (w2/093)",
  },
  "logs.deleteViewFailed": {
    message: "删除此视图时出错。",
    description:
      "Inline error in the delete-view confirmation when deleting failed without a server reason (Render's words, w2/086)",
  },
  "logs.duplicateViewFailed": {
    message: "无法复制此视图，要重试吗？",
    description:
      "Toast when duplicating an observability view failed without a server reason, Render's sentence (w2/098)",
  },
  "logs.editViewTitle": {
    message: "编辑视图",
    description: "Title of Render's Edit view modal (w3/m507)",
  },
  "logs.newViewTitle": {
    message: "新建视图",
    description: "Title of the view modal when New View opened it (w3/m507)",
  },
  "logs.viewNameLabel": {
    message: "名称",
    description: "Label of the view name field in the Edit view modal",
  },
  "logs.viewNameRequired": {
    message: "请为视图命名。",
    description: "Inline refusal of a blank view name",
  },
  "logs.viewFiltersLabel": {
    message: "筛选条件",
    description: "Heading of the filter rows in the Edit view modal",
  },
  "logs.viewAddFilter": {
    message: "添加筛选条件",
    description: "Accessible name of the Edit view modal's add (+) button",
  },
  "logs.viewNoFilters": {
    message: "没有筛选条件。显示所有日志。",
    description:
      "Edit view modal of a log view with every row removed: the view shows every log (Render's words, w2/090)",
  },
  "logs.viewFieldRequestGrouping": {
    message: "请求分组",
    description:
      "Edit view field of a Service Metrics view: Total Requests' Group by, kept as display.requestGroupBy (Render's Request Grouping, w2/m854)",
  },
  "logs.viewNoFiltersMetrics": {
    message: "没有筛选条件。以默认设置显示所有指标。",
    description:
      "Edit view modal of a Service Metrics view with no rows: the page opens on its defaults (Render's words, w2/m854)",
  },
  "logs.viewSharedNotice": {
    message: "编辑筛选条件会为项目中的所有人更新该视图。",
    description:
      "Render's notice under the Edit view filters: a view is shared by the whole project",
  },
  "logs.viewSaveFailed": {
    message: "无法保存视图。请重试。",
    description:
      "Edit view modal error when saving failed without a server reason",
  },
  "logs.viewClose": {
    message: "关闭",
    description:
      "Edit view modal button that discards the changes (Render's Close)",
  },
  "logs.viewDone": {
    message: "完成",
    description: "Edit view modal button that saves the view (Render's Done)",
  },
  "logs.viewFilterField": {
    message: "字段",
    description: "Accessible name of a filter row's Field picker",
  },
  "logs.viewFilterOperator": {
    message: "运算符",
    description: "Accessible name of a filter row's Operator picker",
  },
  "logs.viewFilterValuesFor": {
    message: "{field} 的值",
    description:
      "Accessible name of a filter row's Values picker; field is the row's field",
  },
  "logs.viewRemoveFilter": {
    message: "移除 {field} 筛选条件",
    description:
      "Accessible name of a filter row's trash button; field is the row's field",
  },
  "logs.viewOperatorIs": {
    message: "是",
    description:
      "Filter operator IS for a single-valued field (Environment, Time Range)",
  },
  "logs.viewOperatorIsOneOf": {
    message: "属于",
    description: "Filter operator IS for a field that takes several values",
  },
  "logs.viewOperatorIsNotOneOf": {
    message: "不属于",
    description: "Filter operator IS_NOT",
  },
  "logs.viewOperatorContains": {
    message: "包含",
    description: "Filter operator CONTAINS, Text Search's only operator",
  },
  "logs.viewValuesPlaceholder": {
    message: "选择…",
    description:
      "Placeholder of a filter row's value picker with nothing chosen (Render's Select…, w2/086)",
  },
  "logs.viewNoResources": {
    message: "此项目中没有资源",
    description:
      "Resource picker of a project with no resource the view can read",
  },
  "logs.viewValueSearch": {
    message: "搜索或输入一个值",
    description:
      "Placeholder of the search box in a filter's value picker fed by the project's logs (Level, Instance, Method, Status Code, Host, Path)",
  },
  "logs.viewValueAdd": {
    message: "添加“{value}”",
    description:
      "Picker item that adds the typed text as a filter value; value is the typed text",
  },
  "logs.viewValuesLoading": {
    message: "正在读取项目日志…",
    description:
      "Value picker status while the project's logs are read for the field's values",
  },
  "logs.viewValuesUnavailable": {
    message: "无法读取项目日志。输入一个值即可添加。",
    description:
      "Value picker status when the project's logs could not be read for the field's values",
  },
  "logs.viewValuesNoneSeen": {
    message: "过去 7 天的项目日志中没有。输入一个值即可添加。",
    description:
      "Value picker status when the project's logs hold no value of the field in the last 7 days",
  },
  "logs.viewFieldEnvironment": {
    message: "环境",
    description: "Filter field Environment in the Edit view modal",
  },
  "logs.viewUnknownEnvironment": {
    message: "未知环境",
    description:
      "Edit view of a Service Metrics view: its Environment value when the project no longer has that environment (Render's words, w2/090)",
  },
  "logs.viewFieldResource": {
    message: "资源",
    description: "Filter field Resource in the Edit view modal",
  },
  "logs.viewFieldResourceType": {
    message: "资源类型",
    description: "Filter field Resource Type in the Edit view modal",
  },
  "logs.viewFieldText": {
    message: "文本搜索",
    description: "Filter field Text Search in the Edit view modal",
  },
  "logs.viewFieldTimeRange": {
    message: "时间范围",
    description: "Filter field Time Range in the Edit view modal",
  },
  "logs.viewResourceTypeService": {
    message: "服务",
    description: "Resource Type value Services",
  },
  "logs.viewResourceTypeCronJob": {
    message: "Cron 任务",
    description: "Resource Type value Cron jobs",
  },
  "logs.viewResourceTypePostgres": {
    message: "Postgres",
    description: "Resource Type value Postgres",
  },
  "logs.viewResourceTypeKeyValue": {
    message: "Key Value",
    description: "Resource Type value Key Value (the product name)",
  },
  "logs.lineLevel": {
    message: "级别：{level}",
    description:
      "Log line level gutter (w3/m509): accessible name and hover text of the level icon leading a log row; {level} is the line's level word (info, warning, error, \u2026)",
  },
  "logs.copied": {
    message: "已复制日志",
    description:
      "Log explorer (w3/m509): toast after Options > Copy logs wrote the lines shown to the clipboard",
  },
  "logs.copyFailed": {
    message: "无法复制日志",
    description:
      "Log explorer (w3/m509): toast when the clipboard refused the copied logs",
  },
  "logs.copyLogs": {
    message: "复制日志",
    description:
      "Log explorer Options menu (w3/m509): item copying every line shown to the clipboard (Render's Copy logs)",
  },
  "logs.downloadLogs": {
    message: "下载日志",
    description:
      "Log explorer Options menu (w4/m885): item saving a deploy's or a build's logs as a .log file (Render's Download logs); also its title while the file is read",
  },
  "logs.downloadedLogs": {
    message: "已下载日志",
    description:
      "Log explorer Options menu (w4/m885): Download logs item's title for two seconds after the file was saved (Render's Downloaded logs)",
  },
  "logs.downloadEmpty": {
    message: "没有可下载的日志",
    description:
      "Log explorer Options menu (w4/m885): Download logs item's title for two seconds when the deploy's or build's window held no line (Render's No logs to download)",
  },
  "logs.downloadFailedItem": {
    message: "下载失败",
    description:
      "Log explorer Options menu (w4/m885): Download logs item's title for two seconds when reading the logs failed (Render's Failed to download)",
  },
  "logs.downloadFailed": {
    message: "无法下载日志",
    description:
      "Log explorer Options menu (w4/m885): error toast when reading the logs for Download logs failed (Render's Failed to download logs)",
  },
  "logs.downloadTruncated": {
    message: "已下载前 {lines} 行。缩小时间范围以获取其余部分。",
    description:
      "Log explorer Options menu (w4/m885): warning toast when a download stopped at its line cap; {lines} is the cap, 200,000, formatted in the dashboard language (Render's Downloaded the first 200,000 lines. Narrow the time range to get the rest.)",
  },
  "logs.downloadExpired_other": {
    message: "日志在 {count} 天后过期",
    description:
      "Log explorer Options menu (w4/m885): tooltip of the disabled Download logs item when the deploy or build ended before the workspace plan's log window; {count} is the plan's days (Render's Logs expire after N days)",
  },
  "logs.options": {
    message: "日志选项",
    description:
      "Log explorer (w3/m509): accessible name and tooltip of the Options (\u2026) menu button",
  },
  "logs.orderBy": {
    message: "排序",
    description:
      "Log explorer Options menu (w3/m509): heading of the line order choice (Render's Order by)",
  },
  "logs.orderAscending": {
    message: "升序",
    description:
      "Log explorer Options menu (w3/m509): order choice, oldest line first and the newest at the bottom",
  },
  "logs.orderDescending": {
    message: "降序",
    description:
      "Log explorer Options menu (w3/m509): order choice, newest line first at the top",
  },
  "logs.display": {
    message: "显示：",
    description:
      "Log explorer Options menu (w3/088): the Display submenu's label, before the chosen display in bold (Render's `Display: Expand everything`)",
  },
  "logs.displaySettings": {
    message: "显示设置",
    description:
      "Log explorer Options menu (w3/088): heading of the Display choices (Render's Display settings)",
  },
  "logs.expandEverything": {
    message: "全部展开",
    description:
      "Log explorer Options ▸ Display (w3/088): every log line shown whole, the default (Render's Expand everything)",
  },
  "logs.expandErrors": {
    message: "展开错误",
    description:
      "Log explorer Options ▸ Display (w3/088): error, critical, alert and emergency lines shown whole, every other line on one line (Render's Expand errors)",
  },
  "logs.collapseEverything": {
    message: "全部收起",
    description:
      "Log explorer Options ▸ Display (w3/088): every log line on one line, cut off with an ellipsis (Render's Collapse everything)",
  },
  "logs.maximize": {
    message: "最大化",
    description:
      "Log explorer (w3/m509): button and menu item expanding the log to fill the screen (Render's Maximize)",
  },
  "logs.minimize": {
    message: "退出全屏",
    description:
      "Log explorer (w3/m509): button and menu item restoring the maximized log to its place in the page",
  },
  "logs.maximizeHint": {
    message: "最大化 (M)",
    description:
      "Log explorer (w3/m509): tooltip of the Maximize button, naming its M shortcut",
  },
  "logs.minimizeHint": {
    message: "退出全屏 (M 或 Esc)",
    description:
      "Log explorer (w3/m509): tooltip of the button leaving full screen, naming the M and Escape keys that also leave it",
  },
  "logs.clearedTitle": {
    message: "日志已清空",
    description:
      "Log explorer (w3/m509): title over a live tail whose lines the reader cleared with Shift+L",
  },
  "logs.clearedBody": {
    message: "新的日志行到达后会显示在这里。",
    description:
      "Log explorer (w3/m509): body under the cleared live tail's title",
  },
  "logs.clearedRestore": {
    message: "显示之前的日志行",
    description:
      "Log explorer (w3/m509): button under a cleared live tail bringing back the lines Shift+L cleared",
  },
  "logs.clearLogs": {
    message: "清空日志",
    description:
      "Log explorer Options menu (w3/092): item clearing a live tail's lines, as Shift+L does (Render's Clear logs); offered only while the tail is live",
  },
};

export default zhLogs;

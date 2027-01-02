import type { TranslationEntry } from "@/i18n";

const enLogs: Record<string, TranslationEntry> = {
  "logs.rangeLabel": {
    message: "Log history range",
    description: "Accessible label for the relative log-history range controls",
  },
  "logs.rangeLiveTail": {
    message: "Live tail",
    description:
      "Log explorers (w3/m537): the first entry of the time range picker, Render's Live tail; picking it streams new lines, and every other range is a snapshot",
  },
  "logs.retentionWindow_one": {
    message: "Logs are kept for {count} day on the {plan} plan.",
    description:
      "Log range picker hint: how many days the workspace plan keeps logs (w9/m389, from bex-api logRetention)",
  },
  "logs.retentionWindow_other": {
    message: "Logs are kept for {count} days on the {plan} plan.",
    description:
      "Log range picker hint: how many days the workspace plan keeps logs (w9/m389, from bex-api logRetention)",
  },
  "logs.retentionUpgrade_one": {
    message: "Upgrade to {plan} to keep {count} day.",
    description:
      "Log range picker hint: the cheapest plan that keeps logs longer, and its days (w9/m389)",
  },
  "logs.retentionUpgrade_other": {
    message: "Upgrade to {plan} to keep {count} days.",
    description:
      "Log range picker hint: the cheapest plan that keeps logs longer, and its days (w9/m389)",
  },
  "logs.typeLabel": {
    message: "Log type",
    description: "Accessible label for the log-type filter dropdown",
  },
  "logs.typeAll": {
    message: "All logs",
    description: "Log-type filter option: no type filter",
  },
  "logs.typeApplication": {
    message: "Application logs",
    description: "Log-type filter option: application (app) logs",
  },
  "logs.typeRequest": {
    message: "Request logs",
    description:
      "Log-type filter option: request logs (Traefik access lines, from the durable store)",
  },
  "logs.typeRequestPlanRequired": {
    message: "Requires a Pro plan or higher.",
    description:
      "Tooltip on the disabled Request logs option of a web service's Log type dropdown on a plan without request logs (Hobby), Render's words (w3/122); followed by the logs.typeRequestUpgrade link",
  },
  "logs.typeRequestUpgrade": {
    message: "Upgrade your plan",
    description:
      "Link after logs.typeRequestPlanRequired in the disabled Request logs option's tooltip; opens the plan page (Render's words, w3/122)",
  },
  "logs.levelLabel": {
    message: "Level",
    description: "Accessible label for the log-level filter dropdown",
  },
  "logs.levelAll": {
    message: "All levels",
    description: "Level filter option: no level filter",
  },
  "logs.methodLabel": {
    message: "Method",
    description: "Accessible label for the HTTP-method filter dropdown",
  },
  "logs.methodAll": {
    message: "All methods",
    description: "Method filter option: no method filter",
  },
  "logs.statusCodeLabel": {
    message: "Status code",
    description: "Accessible label for the HTTP-status filter dropdown",
  },
  "logs.statusCodeAll": {
    message: "All statuses",
    description: "Status-code filter option: no status filter",
  },
  "logs.instanceLabel": {
    message: "Instance",
    description: "Accessible label for the instance (replica) filter dropdown",
  },
  "logs.instanceAll": {
    message: "All instances",
    description: "Instance filter option: no instance filter",
  },
  "logs.filterByInstance": {
    message: "Filter logs by instance {instance}",
    description:
      "Accessible label for the clickable instance slug on an application log line",
  },
  "logs.pathLabel": {
    message: "Request path",
    description: "Accessible label for the request-path filter input",
  },
  "logs.filtersButton": {
    message: "Filters",
    description:
      "Trigger for the structured-filters popover (level/method/status/instance/path)",
  },
  "logs.chipRemove": {
    message: "Remove {label} filter",
    description:
      "Accessible label for an active-filter chip's clear button; {label} is the filter's field name",
  },
  "logs.addFilter": {
    message: "Add a filter",
    description:
      "Search box menu (w4/m887): Render's heading over the fields a search can filter on (level:, status_code:, ...)",
  },
  "logs.commonFilterValues": {
    message: "Common filter values",
    description:
      "Search box (w4/m887): Render's heading over the values a filter chip being edited can take",
  },
  "logs.syntaxTips": {
    message: "Syntax tips",
    description:
      "Search box menu (w4/m887): Render's link to the logging docs on wildcards and regular expressions",
  },
  "logs.enterToAddFilter": {
    message: "Press {key} to add as a filter",
    description:
      "Search box menu (w4/m887): hint on the highlighted field; {key} is the Enter key drawn as a key cap",
  },
  "logs.enterToSearch": {
    message: "Press {key} to search",
    description:
      "Search box (w4/m887): hint on a filter chip's highlighted value; {key} is the Enter key drawn as a key cap",
  },
  "logs.arrowsToNavigate": {
    message: "Press {key} to navigate options",
    description:
      "Search box menus (w4/m887): footer hint; {key} is the up and down arrow keys drawn as key caps",
  },
  "logs.filterValueLabel": {
    message: "Value of the {label} filter",
    description:
      "Search box (w4/m887): accessible name of the value field inside a filter chip; {label} is the field's name, such as level or status_code",
  },
  "logs.pathPlaceholder": {
    message: "Filter by path",
    description: "Placeholder for the request-path filter input",
  },
  "logs.hostLabel": {
    message: "Request host",
    description:
      "Accessible label for the request-host filter input and its chip (Render's host log filter, w4/538)",
  },
  "logs.hostPlaceholder": {
    message: "Filter by host",
    description: "Placeholder for the request-host filter input",
  },
  "logs.liveUnsupported": {
    message:
      "Live tail is unavailable — method, status, path and host filter request logs, so app logs can't be tailed with them.",
    description:
      "Note when the chosen log type cannot carry an active filter, so live tail is off (a request filter on app logs)",
  },
  "logs.storeRequiredTitle": {
    message: "Request logs need the log store",
    description:
      "Empty-state title when a request/structured-filter query hits a deployment with no durable store (503)",
  },
  "logs.storeRequiredBody": {
    message:
      "Request logs and level/status/method/path filters read from the durable log store, which isn't configured here. They're available where the store is wired.",
    description: "Empty-state body for the store-unavailable (503) state",
  },
  "logs.requestPlanTitle": {
    message: "HTTP request logs require the Pro plan",
    description:
      "Notice title in place of Request logs on a Hobby workspace (PLAN_FEATURE_REQUIRED, w8/m138)",
  },
  "logs.requestPlanBody": {
    message:
      "Request logs are available on the Pro plan and higher. This workspace is on Hobby, so it shows application and build logs only.",
    description:
      "Notice body in place of Request logs on a Hobby workspace (w8/m138)",
  },
  "logs.searchPlaceholder": {
    message: "Search logs",
    description: "Placeholder for the log search box (text filter)",
  },
  "logs.linesLabel": {
    message: "Log lines",
    description:
      "Accessible name of the scrollable log list, which takes keyboard focus so arrow keys and Page Up/Down scroll it",
  },
  "logs.linesKeysHint": {
    message:
      "Use the arrow and Page keys to scroll, Tab to move between lines, Enter to show only that line's instance, and Shift+F10 to open its menu.",
    description:
      "Log list: screen-reader description of the focused log list's keys (w4/m887) - the arrow and Page keys scroll it as Render's do, Tab moves between the lines in view, Enter shows only the focused line's instance, Shift+F10 opens its menu",
  },
  "logs.linesKeysShort": {
    message:
      "↑↓ PgUp PgDn scroll · Tab: next line · Enter: only this instance · Shift+F10: menu",
    description:
      "Log list: the keys of the focused log list, shown in its corner while it has keyboard focus (w4/m887) - the arrow and Page keys scroll, Tab moves to the next line, Enter shows only that line's instance, Shift+F10 opens the line's menu",
  },
  "logs.returnToBottom": {
    message: "Return to Bottom",
    description:
      "Log list (w3/m528): accessible name and tooltip of Render's icon-only Return to Bottom button, shown while the reader is scrolled away from the newest line (ascending order)",
  },
  "logs.returnToTop": {
    message: "Return to Top",
    description:
      "Log list (w3/m528): accessible name and tooltip of Render's icon-only Return to Top button, shown while the reader is scrolled away from the newest line (descending order)",
  },
  "logs.newLogs": {
    message: "New logs",
    description:
      "Log list (w3/m528): Render's held-lines button while a live tail holds fewer than 10 new lines back from a reader scrolled away",
  },
  "logs.newLogsCount_one": {
    message: "{count}+ new log",
    description:
      "Log list (w3/m528): Render's held-lines button for 10 or more held lines; count is the held count rounded up to a multiple of 5, at most 100, followed by a plus sign",
  },
  "logs.newLogsCount_other": {
    message: "{count}+ new logs",
    description:
      "Log list (w3/m528): Render's held-lines button for 10 or more held lines; count is the held count rounded up to a multiple of 5, at most 100, followed by a plus sign",
  },
  "logs.newLogsInLiveTail": {
    message: "New logs in Live Tail",
    description:
      "Log list (w3/m528): Render's button on a preset range when a new line arrived; clicking it picks Live tail (w3/m537)",
  },
  "logs.switchToLiveTail": {
    message: "Switch to Live Tail",
    description:
      "Log list (w3/m528): tooltip of the New logs in Live Tail button",
  },
  "logs.dismiss": {
    message: "Dismiss",
    description:
      "Log list (w3/m528): accessible name of the x that hides the New logs in Live Tail button",
  },
  "logs.lineMenu": {
    message: "Log line options",
    description:
      "Log list (w3/m528): accessible name and tooltip of the row menu button (...) on a hovered log line",
  },
  "logs.copyLogLine": {
    message: "Copy log line",
    description:
      "Log row menu (w3/m528): copies the line without its time, as Render's Copy log line",
  },
  "logs.lineCopied": {
    message: "Copied!",
    description:
      "Log row menu (w3/m528): toast after Copy log line, Render's 'Copied!'",
  },
  "logs.lineCopyFailed": {
    message: "Couldn't copy the log line",
    description:
      "Log row menu (w3/m528): toast when the clipboard refused the copied line",
  },
  "logs.viewInContext": {
    message: "View in context",
    description:
      "Log row menu (w3/m528): opens a new tab on the same explorer, unfiltered, 10 minutes either side of the line",
  },
  "logs.sshIntoInstance": {
    message: "SSH into instance",
    description:
      "Log row menu (w3/m528): opens the service's Shell on the line's instance in a new tab",
  },
  "logs.sshInstanceNotRunning": {
    message:
      "You can only SSH into running instances. This one is not available.",
    description:
      "Log row menu (w3/m528): Render's tooltip on a disabled SSH into instance item, for an instance that is no longer running",
  },
  "logs.linesKeysHintMenu": {
    message:
      "Use the arrow and Page keys to scroll, Tab to move between lines, and Shift+F10 to open a line's menu.",
    description:
      "Log list without an instance filter: screen-reader description of its keys (w4/m887) - the arrow and Page keys scroll, Tab moves between lines, Shift+F10 opens the line's menu",
  },
  "logs.linesKeysShortMenu": {
    message: "↑↓ PgUp PgDn scroll · Tab: next line · Shift+F10: menu",
    description:
      "Log list without an instance filter: its keys, shown in its corner while it has keyboard focus (w4/m887)",
  },
  "logs.themeSettings": {
    message: "Theme Settings",
    description:
      "Log explorer Options menu (w3/m528): Render's last item, a link to the Appearance section of account Settings",
  },
  "logs.endOfLog": {
    message: "End of log",
    description:
      "Closing line after the last row of a log that will not grow (a finished deploy's), so a short log reads as complete",
  },
  "logs.loading": {
    message: "Loading logs…",
    description: "Shown while the first historical page is loading",
  },
  "logs.loadingOlder": {
    message: "Loading older logs…",
    description:
      "Shown at the top of the pane while a page-back request is in flight",
  },
  "logs.loadOlder": {
    message: "Load older",
    description:
      "Button in the truncation notice that fetches the next older page — the keyboard/underfilled-pane path to what scrolling to the top does",
  },
  "logs.truncatedNotice": {
    message: "Only part of this time range is loaded. Load older to continue.",
    description:
      "Banner when hasMore is true: more of the selected range remains unloaded, however many older pages are already shown, so it names no line count (w4/280)",
  },
  "logs.partialSearchNotice": {
    message:
      "Only the newest part of this range has been searched so far — load older to keep searching.",
    description:
      "Banner when a time-boxed search returned less than a page but hasMore is true: the older part of the range is unsearched, not empty (w4/m140)",
  },
  "logs.streaming": {
    message: "Live — streaming new lines",
    description: "Status under the log list when the SSE tail is connected",
  },
  "logs.disconnected": {
    message: "Live tail disconnected — reconnecting…",
    description: "Banner when the SSE stream drops",
  },
  "logs.tailRefused": {
    message: "Live tail stopped: {reason}",
    description:
      "Banner when the server refuses the live tail for a reason that trying again cannot mend; reason is a full sentence, such as logs.errorForbidden (w4/875)",
  },
  "logs.emptyTitle": {
    message: "No logs in this time range",
    description:
      "Empty-state title when the selected (always-bounded) history range holds no lines. Never claims the service has never logged — the range can't establish that (w6/m111)",
  },
  "logs.emptyFilteredBody": {
    message: "No logs match these filters.",
    description:
      "Empty-state body when a type/text/structured filter yields nothing",
  },
  "logs.emptyFilteredTitle": {
    message: "No matching logs",
    description:
      "Empty-state title when a type/text/structured filter yields nothing",
  },
  "logs.errorTitle": {
    message: "Something went wrong while loading your logs",
    description:
      "Log explorer: title when a log read fails, whatever the reason, Render's (w4/821)",
  },
  "logs.errorBody": {
    message: "Refresh the page to try again.",
    description:
      "Log explorer: body under logs.errorTitle when the read has no reason to show (a transport failure, an internal error)",
  },
  "logs.errorTimeout": {
    message: "Your search timed out. Try narrowing the time range.",
    description:
      "Log explorer: body under logs.errorTitle when the search ran out of the server's time budget (QUERY_TIMEOUT), Render's (w4/821)",
  },
  "logs.errorUnavailable": {
    message: "Logs are temporarily unavailable. Try again in a few minutes.",
    description:
      "Log explorer: body under logs.errorTitle when the log source is unavailable (a 502 to 504, or no log source), Render's (w4/821)",
  },
  "logs.errorNotFound": {
    message: "This resource no longer exists, so it has no logs to show.",
    description:
      "Log explorer: body under logs.errorTitle when the resource is gone (NOT_FOUND), Render's (w4/821)",
  },
  "logs.errorForbidden": {
    message: "You don't have permission to view these logs.",
    description:
      "Log explorer: body under logs.errorTitle when the caller may not read the logs (FORBIDDEN), Render's (w4/821)",
  },
  "logs.errorRateLimited": {
    message: "Too many log requests. Wait a moment, then try again.",
    description:
      "Log explorer: body under logs.errorTitle when the read was rate limited (a 429), Render's (w4/821)",
  },
  "logs.filtersDone": {
    message: "Done",
    description: "Logs tab: button closing the Filters panel",
  },
  "logs.emptyBodyRange": {
    message:
      "Try a longer time range, or pick Live tail to watch for new lines.",
    description:
      "Logs tab: body when the chosen range holds no lines, under logs.emptyTitle \u2014 what to try next",
  },
  "logs.newestTitle": {
    message: "No logs to show",
    description:
      "Log explorers (w4/m884, Render's words): title of the empty state on a preset range with no lines and no search, while the newest line in the explorer's scope is read or once it is found",
  },
  "logs.newestBody": {
    message:
      "Try expanding your time window or confirm your service is running and emitting logs.",
    description:
      "Log explorers (w4/m884, Render's words): first line of the body under logs.newestTitle",
  },
  "logs.newestCaptured": {
    message: "The most recent logs were captured {ago}.",
    description:
      'Log explorers (w4/m884, Render\'s words): second line of the body under logs.newestTitle; ago is how long ago the newest line was captured, already worded with its direction ("3 hours ago", "vor 3 Stunden")',
  },
  "logs.newestCapturedJustNow": {
    message: "The most recent logs were captured less than a minute ago.",
    description:
      "Log explorers (w4/m884, Render's words): logs.newestCaptured when the newest line is under a minute old",
  },
  "logs.newestJump": {
    message: "Jump to most recent logs",
    description:
      "Log explorers (w4/m884, Render's words): button under logs.newestTitle that switches to the shortest time range showing the newest line, keeping every filter",
  },
  "logs.retentionEmptyTitle_one": {
    message: "No logs in the past {count} day",
    description:
      "Log explorers (w4/m884, Render's words): title of the empty state when the workspace plan's log window holds no line in the explorer's scope; count is the plan's days",
  },
  "logs.retentionEmptyTitle_other": {
    message: "No logs in the past {count} days",
    description:
      "Log explorers (w4/m884, Render's words): title of the empty state when the workspace plan's log window holds no line in the explorer's scope; count is the plan's days",
  },
  "logs.retentionEmptyBody_one": {
    message: "Your workspace retains logs for {count} day.",
    description:
      "Log explorers (w4/m884, Render's words): body under logs.retentionEmptyTitle; count is the plan's days",
  },
  "logs.retentionEmptyBody_other": {
    message: "Your workspace retains logs for {count} days.",
    description:
      "Log explorers (w4/m884, Render's words): body under logs.retentionEmptyTitle; count is the plan's days",
  },
  "logs.retentionEmptyUpgrade": {
    message: "If you need longer retention windows, consider {link}.",
    description:
      "Log explorers (w4/m884, Render's words): sentence after logs.retentionEmptyBody on a plan with a longer-keeping plan above it; link is a link to the plan page whose text is logs.retentionEmptyUpgradeLink",
  },
  "logs.retentionEmptyUpgradeLink": {
    message: "upgrading your plan",
    description:
      "Log explorers (w4/m884): the link text inside logs.retentionEmptyUpgrade, opening the plan page",
  },
  "logs.retentionEmptyStream": {
    message: "If you need longer retention windows, consider {link}",
    description:
      "Log explorers (w6/m1100, Render's words): sentence after logs.retentionEmptyBody on the plan that keeps logs longest (Render: Scale and higher); link is a link to the log streams docs whose text is logs.retentionEmptyStreamLink",
  },
  "logs.retentionEmptyStreamLink": {
    message: "streaming your logs to a syslog-compatible provider.",
    description:
      "Log explorers (w6/m1100, Render's words): the link text inside logs.retentionEmptyStream, opening the log streams docs; Render's link text ends with the sentence's full stop",
  },
  "logs.retentionEmptyRuntime": {
    message:
      "If you expected to see recent logs, something may be preventing them from being emitted. Check that the service is deployed and running.",
    description:
      "Log explorers (w4/m884, Render's words): last line of the body under logs.retentionEmptyTitle",
  },
  "logs.rangeEmptyTitle": {
    message: "No logs to show",
    description:
      "Log explorers (w4/819, Render's words): title of the empty state on Live tail or a custom range with no lines and no search",
  },
  "logs.rangeEmptyLive": {
    message:
      "New log entries that match your search parameters will appear here.",
    description:
      "Log explorers (w4/819, Render's words): body under logs.rangeEmptyTitle on Live tail, and on a custom range that has not ended",
  },
  "logs.rangeEmptyEnded": {
    message: "No logs were found in the selected time range.",
    description:
      "Log explorers (w4/819, Render's words): body under logs.rangeEmptyTitle on a custom range that has ended",
  },
  "logs.rangeEmptyExpired": {
    message: "The time range is outside your {link}",
    description:
      "Log explorers (w4/819, Render's words): body under logs.rangeEmptyTitle on a custom range that ended before the workspace plan's log window; link is a link to the logging docs whose text is logs.rangeEmptyExpiredLink",
  },
  "logs.rangeEmptyExpiredLink": {
    message: "log retention period.",
    description:
      "Log explorers (w4/819, Render's words): the link text inside logs.rangeEmptyExpired, opening the logging docs; Render's link text ends with the sentence's full stop",
  },
  "logs.rangeEmptyExpiredUpgrade": {
    message: "Consider {link}.",
    description:
      "Log explorers (w4/819, Render's words): sentence after logs.rangeEmptyExpired on a plan with a longer-keeping plan above it; link is a link to the plan page whose text is logs.rangeEmptyExpiredUpgradeLink",
  },
  "logs.rangeEmptyExpiredUpgradeLink": {
    message: "upgrading your workspace",
    description:
      "Log explorers (w4/819, Render's words): the link text inside logs.rangeEmptyExpiredUpgrade, opening the plan page",
  },
  "logs.rangeEmptyExpiredStream": {
    message: "Consider setting up a {stream}.",
    description:
      "Log explorers (w6/m1100, Render's words): sentence after logs.rangeEmptyExpired when the workspace has no default log stream, on the plan that keeps logs longest; stream is a link to the log streams docs whose text is logs.rangeEmptyExpiredStreamLink",
  },
  "logs.rangeEmptyExpiredStreamOrUpgrade": {
    message: "Consider setting up a {stream} or {upgrade}.",
    description:
      "Log explorers (w6/m1100, Render's words): sentence after logs.rangeEmptyExpired when the workspace has no default log stream, below the plan that keeps logs longest; stream is a link to the log streams docs whose text is logs.rangeEmptyExpiredStreamLink, upgrade a link to the plan page whose text is logs.rangeEmptyExpiredUpgradeLink",
  },
  "logs.rangeEmptyExpiredStreamLink": {
    message: "log stream",
    description:
      "Log explorers (w6/m1100, Render's words): the link text inside logs.rangeEmptyExpiredStream and logs.rangeEmptyExpiredStreamOrUpgrade, opening the log streams docs",
  },
  "logs.retentionEnd": {
    message:
      "No more logs to show. Any older entries exceed your account's {link}",
    description:
      "Log explorers (w6/m1100, Render's words): the line in place of Load older once paging back reaches the workspace plan's retention floor; link is a link to the logging docs whose text is logs.retentionEndLink",
  },
  "logs.retentionEndLink": {
    message: "log retention period.",
    description:
      "Log explorers (w6/m1100, Render's words): the link text inside logs.retentionEnd, opening the logging docs; Render's link text ends with the sentence's full stop",
  },
  "logs.retentionEndStream": {
    message: "Consider setting up a {link}",
    description:
      "Log explorers (w6/m1100, Render's words): sentence after logs.retentionEnd when the workspace has no default log stream; link is a link to the log streams docs whose text is logs.retentionEndStreamLink",
  },
  "logs.retentionEndStreamLink": {
    message: "log stream.",
    description:
      "Log explorers (w6/m1100, Render's words): the link text inside logs.retentionEndStream, opening the log streams docs; Render's link text ends with the sentence's full stop",
  },
  "logs.allMatchingLoadedSingle": {
    message: "All matching logs loaded",
    description:
      "Log explorers (w6/302, Render's words): the dashed row that ends a list with no older page left while a search narrows it, for a single line (Render leaves the count out)",
  },
  "logs.allMatchingLoaded_one": {
    message: "All {count} matching log loaded",
    description:
      "Log explorers (w6/302, Render's words): the dashed row that ends a list with no older page left while a search narrows it; count is the lines loaded, at least 2 (one line reads logs.allMatchingLoadedSingle)",
  },
  "logs.allMatchingLoaded_other": {
    message: "All {count} matching logs loaded",
    description:
      "Log explorers (w6/302, Render's words): the dashed row that ends a list with no older page left while a search narrows it; count is the lines loaded, at least 2 (one line reads logs.allMatchingLoadedSingle)",
  },
  "logs.openInMetrics": {
    message: "Open in metrics",
    description:
      "Log explorers (w4/m884, Render's words): link in the Custom time range dialog of a service's, Postgres's or Key Value's Logs, opening its Metrics page on the same window in a new tab",
  },
  "logs.clearFilters": {
    message: "Clear filters",
    description:
      "Logs tab: button in the no-match state that clears the search and every filter",
  },
  "logs.observabilityViewEyebrow": {
    message: "Observability view",
    description:
      "Eyebrow over a project observability view's name (Render's OBSERVABILITY VIEW, w3/m505)",
  },
  "logs.applicationLogsTitle": {
    message: "Application Logs",
    description:
      "Document title part for a project's Application Logs view page (w3/m505)",
  },
  "logs.requestLogsTitle": {
    message: "Request Logs",
    description:
      "Document title part for a project's Request Logs view page (w3/m505)",
  },
  "logs.projectScopeEmptyTitle": {
    message: "Nothing to read in this view yet",
    description:
      "Project log view state: the view's scope holds no resource to read (w3/m505)",
  },
  "logs.projectScopeEmptyBody": {
    message:
      "This view reads the project's services, cron jobs, Postgres databases and Key Value instances, and there are none in it yet.",
    description:
      "Project Application Logs view with no service, cron job, Postgres or Key Value in it (w3/m505)",
  },
  "logs.projectRequestScopeEmptyBody": {
    message:
      "Request Logs read the project's web services, and there are none in this view yet.",
    description:
      "Project Request Logs view with no web service in it (w3/m505)",
  },
  "logs.tooManyResourcesTitle": {
    message: "Too many resources",
    description:
      "Project log view state: the view covers more resources than one log read does (Render's Too many resources, w4/m886)",
  },
  "logs.tooManyResourcesBody": {
    message:
      "Logs can show up to 100 resources at a time. Use filters to narrow this view by environment, resource type, or resource.",
    description:
      "Body of the Too many resources state, in Render's words: the cap and the filters that narrow the view (w4/m886)",
  },
  "logs.projectEmptyTitle": {
    message: "No logs in this range",
    description:
      "Project log view state: its resources logged nothing in the selected range (w3/m505)",
  },
  "logs.projectEmptyBody": {
    message:
      "None of the resources in this view logged anything in the selected range.",
    description:
      "Project log view state body: no line in the range from any of its resources (w3/m505)",
  },
  "logs.missingViewWarning": {
    message: "Couldn't load that saved search. Showing all logs.",
    description:
      "Inline warning over a project log view page whose savedSearchId names no view it could load: the page shows all of the project's logs (Render's words, w2/086)",
  },
  "logs.projectNoResources": {
    message: "This project has no resources with logs yet.",
    description:
      "A project log view page when the project has no resources: Render's one sentence in place of the page (w2/086)",
  },
  "logs.newView": {
    message: "New View",
    description:
      "Project sidebar button that opens the TYPE menu for a new observability view (w3/m507, Render's '+ New View')",
  },
  "logs.newViewTypeHeading": {
    message: "Type",
    description:
      "Heading of the New View menu listing view types (Render's TYPE)",
  },
  "logs.editView": {
    message: "Edit view",
    description:
      "Observability view header button that opens the Edit view modal (w3/m507)",
  },
  "logs.duplicateView": {
    message: "Duplicate",
    description:
      "Observability view header button that copies the view (w3/m507)",
  },
  "logs.deleteView": {
    message: "Delete view",
    description:
      "Accessible name of the observability view's trash button (w3/m507) and title of its confirmation, Render's `Delete view` (w2/093)",
  },
  "logs.deleteViewBody": {
    message:
      "“{name}” will be removed for everyone on the project. This can’t be undone.",
    description:
      "Body of the delete-view confirmation, Render's sentence: views are shared by the whole project (w3/m507, w2/093); name is the view's name",
  },
  "logs.deleteViewConfirm": {
    message: "Delete",
    description:
      "Confirm button of the delete-view confirmation, Render's plain `Delete` (w2/093)",
  },
  "logs.deleteViewFailed": {
    message: "Something went wrong deleting this view.",
    description:
      "Inline error in the delete-view confirmation when deleting failed without a server reason (Render's words, w2/086)",
  },
  "logs.duplicateViewFailed": {
    message: "Couldn't duplicate this view. Try again?",
    description:
      "Toast when duplicating an observability view failed without a server reason, Render's sentence (w2/098)",
  },
  "logs.editViewTitle": {
    message: "Edit view",
    description: "Title of Render's Edit view modal (w3/m507)",
  },
  "logs.newViewTitle": {
    message: "New view",
    description: "Title of the view modal when New View opened it (w3/m507)",
  },
  "logs.viewNameLabel": {
    message: "Name",
    description: "Label of the view name field in the Edit view modal",
  },
  "logs.viewNameRequired": {
    message: "Name the view.",
    description: "Inline refusal of a blank view name",
  },
  "logs.viewNameInUse": {
    message: "Another view in this project already has this name.",
    description:
      "Error under the Edit view modal's Name when another view of the project has it (Render's words, w3-routine/402)",
  },
  "logs.viewFiltersLabel": {
    message: "Filters",
    description: "Heading of the filter rows in the Edit view modal",
  },
  "logs.viewAddFilter": {
    message: "Add filter",
    description: "Accessible name of the Edit view modal's add (+) button",
  },
  "logs.viewNoFilters": {
    message: "No filters. Showing all logs.",
    description:
      "Edit view modal of a log view with every row removed: the view shows every log (Render's words, w2/090)",
  },
  "logs.viewFieldRequestGrouping": {
    message: "Request Grouping",
    description:
      "Edit view field of a Service Metrics view: Total Requests' Group by, kept as display.requestGroupBy (Render's Request Grouping, w2/m854)",
  },
  "logs.viewNoFiltersMetrics": {
    message: "No filters. Showing all metrics with default settings.",
    description:
      "Edit view modal of a Service Metrics view with no rows: the page opens on its defaults (Render's words, w2/m854)",
  },
  "logs.viewSharedNotice": {
    message:
      "Editing filters will update the view for everyone on the project.",
    description:
      "Render's notice under the Edit view filters: a view is shared by the whole project",
  },
  "logs.viewSaveFailed": {
    message: "Couldn't save the view. Try again.",
    description:
      "Edit view modal error when saving failed without a server reason",
  },
  "logs.viewClose": {
    message: "Close",
    description:
      "Edit view modal button that discards the changes (Render's Close)",
  },
  "logs.viewDone": {
    message: "Done",
    description: "Edit view modal button that saves the view (Render's Done)",
  },
  "logs.viewFilterField": {
    message: "Field",
    description: "Accessible name of a filter row's Field picker",
  },
  "logs.viewFilterOperator": {
    message: "Operator",
    description: "Accessible name of a filter row's Operator picker",
  },
  "logs.viewFilterValuesFor": {
    message: "Values for {field}",
    description:
      "Accessible name of a filter row's Values picker; field is the row's field",
  },
  "logs.viewRemoveFilter": {
    message: "Remove {field} filter",
    description:
      "Accessible name of a filter row's trash button; field is the row's field",
  },
  "logs.viewOperatorIs": {
    message: "is",
    description:
      "Filter operator IS for a single-valued field (Environment, Time Range)",
  },
  "logs.viewOperatorIsOneOf": {
    message: "is one of",
    description: "Filter operator IS for a field that takes several values",
  },
  "logs.viewOperatorIsNotOneOf": {
    message: "is not one of",
    description: "Filter operator IS_NOT",
  },
  "logs.viewOperatorContains": {
    message: "contains",
    description: "Filter operator CONTAINS, Text Search's only operator",
  },
  "logs.viewValuesPlaceholder": {
    message: "Select…",
    description:
      "Placeholder of a filter row's value picker with nothing chosen (Render's Select…, w2/086)",
  },
  "logs.viewNoResources": {
    message: "No resources in this project",
    description:
      "Resource picker of a project with no resource the view can read",
  },
  "logs.viewValueSearch": {
    message: "Search, or type a value",
    description:
      "Placeholder of the search box in a filter's value picker fed by the project's logs (Level, Instance, Method, Status Code, Host, Path)",
  },
  "logs.viewValueAdd": {
    message: "Add “{value}”",
    description:
      "Picker item that adds the typed text as a filter value; value is the typed text",
  },
  "logs.viewValuesLoading": {
    message: "Reading the project's logs…",
    description:
      "Value picker status while the project's logs are read for the field's values",
  },
  "logs.viewValuesUnavailable": {
    message: "Couldn't read the project's logs. Type a value to add it.",
    description:
      "Value picker status when the project's logs could not be read for the field's values",
  },
  "logs.viewValuesNoneSeen": {
    message:
      "None in the project's logs from the last 7 days. Type a value to add it.",
    description:
      "Value picker status when the project's logs hold no value of the field in the last 7 days",
  },
  "logs.viewFieldEnvironment": {
    message: "Environment",
    description: "Filter field Environment in the Edit view modal",
  },
  "logs.viewUnknownEnvironment": {
    message: "Unknown environment",
    description:
      "Edit view of a Service Metrics view: its Environment value when the project no longer has that environment (Render's words, w2/090)",
  },
  "logs.viewFieldResource": {
    message: "Resource",
    description: "Filter field Resource in the Edit view modal",
  },
  "logs.viewFieldResourceType": {
    message: "Resource Type",
    description: "Filter field Resource Type in the Edit view modal",
  },
  "logs.viewFieldText": {
    message: "Text Search",
    description: "Filter field Text Search in the Edit view modal",
  },
  "logs.viewFieldTimeRange": {
    message: "Time Range",
    description: "Filter field Time Range in the Edit view modal",
  },
  "logs.viewResourceTypeService": {
    message: "Services",
    description: "Resource Type value Services",
  },
  "logs.viewResourceTypeCronJob": {
    message: "Cron jobs",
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
    message: "Level: {level}",
    description:
      "Log line level gutter (w3/m509): accessible name and hover text of the level icon leading a log row; {level} is the line's level word (info, warning, error, \u2026)",
  },
  "logs.copied": {
    message: "Copied logs",
    description:
      "Log explorer (w3/m509): toast after Options > Copy logs wrote the lines shown to the clipboard",
  },
  "logs.copyFailed": {
    message: "Couldn't copy logs",
    description:
      "Log explorer (w3/m509): toast when the clipboard refused the copied logs",
  },
  "logs.copyLogs": {
    message: "Copy logs",
    description:
      "Log explorer Options menu (w3/m509): item copying every line shown to the clipboard (Render's Copy logs)",
  },
  "logs.downloadLogs": {
    message: "Download logs",
    description:
      "Log explorer Options menu (w4/m885): item saving a deploy's or a build's logs as a .log file (Render's Download logs); also its title while the file is read",
  },
  "logs.downloadedLogs": {
    message: "Downloaded logs",
    description:
      "Log explorer Options menu (w4/m885): Download logs item's title for two seconds after the file was saved (Render's Downloaded logs)",
  },
  "logs.downloadEmpty": {
    message: "No logs to download",
    description:
      "Log explorer Options menu (w4/m885): Download logs item's title for two seconds when the deploy's or build's window held no line (Render's No logs to download)",
  },
  "logs.downloadFailedItem": {
    message: "Failed to download",
    description:
      "Log explorer Options menu (w4/m885): Download logs item's title for two seconds when reading the logs failed (Render's Failed to download)",
  },
  "logs.downloadFailed": {
    message: "Failed to download logs",
    description:
      "Log explorer Options menu (w4/m885): error toast when reading the logs for Download logs failed (Render's Failed to download logs)",
  },
  "logs.downloadTruncated": {
    message:
      "Downloaded the first {lines} lines. Narrow the time range to get the rest.",
    description:
      "Log explorer Options menu (w4/m885): warning toast when a download stopped at its line cap; {lines} is the cap, 200,000, formatted in the dashboard language (Render's Downloaded the first 200,000 lines. Narrow the time range to get the rest.)",
  },
  "logs.downloadExpired_one": {
    message: "Logs expire after {count} day",
    description:
      "Log explorer Options menu (w4/m885): tooltip of the disabled Download logs item when the deploy or build ended before the workspace plan's log window; {count} is the plan's days (Render's Logs expire after N days)",
  },
  "logs.downloadExpired_other": {
    message: "Logs expire after {count} days",
    description:
      "Log explorer Options menu (w4/m885): tooltip of the disabled Download logs item when the deploy or build ended before the workspace plan's log window; {count} is the plan's days (Render's Logs expire after N days)",
  },
  "logs.options": {
    message: "Log options",
    description:
      "Log explorer (w3/m509): accessible name and tooltip of the Options (\u2026) menu button",
  },
  "logs.orderBy": {
    message: "Order by",
    description:
      "Log explorer Options menu (w3/m509): heading of the line order choice (Render's Order by)",
  },
  "logs.orderAscending": {
    message: "Ascending",
    description:
      "Log explorer Options menu (w3/m509): order choice, oldest line first and the newest at the bottom",
  },
  "logs.orderDescending": {
    message: "Descending",
    description:
      "Log explorer Options menu (w3/m509): order choice, newest line first at the top",
  },
  "logs.display": {
    message: "Display:",
    description:
      "Log explorer Options menu (w3/088): the Display submenu's label, before the chosen display in bold (Render's `Display: Expand everything`)",
  },
  "logs.displaySettings": {
    message: "Display settings",
    description:
      "Log explorer Options menu (w3/088): heading of the Display choices (Render's Display settings)",
  },
  "logs.expandEverything": {
    message: "Expand everything",
    description:
      "Log explorer Options ▸ Display (w3/088): every log line shown whole, the default (Render's Expand everything)",
  },
  "logs.expandErrors": {
    message: "Expand errors",
    description:
      "Log explorer Options ▸ Display (w3/088): error, critical, alert and emergency lines shown whole, every other line on one line (Render's Expand errors)",
  },
  "logs.collapseEverything": {
    message: "Collapse everything",
    description:
      "Log explorer Options ▸ Display (w3/088): every log line on one line, cut off with an ellipsis (Render's Collapse everything)",
  },
  "logs.maximize": {
    message: "Maximize",
    description:
      "Log explorer (w3/m509): button and menu item expanding the log to fill the screen (Render's Maximize)",
  },
  "logs.minimize": {
    message: "Exit full screen",
    description:
      "Log explorer (w3/m509): button and menu item restoring the maximized log to its place in the page",
  },
  "logs.maximizeHint": {
    message: "Maximize (M)",
    description:
      "Log explorer (w3/m509): tooltip of the Maximize button, naming its M shortcut",
  },
  "logs.minimizeHint": {
    message: "Exit full screen (M or Esc)",
    description:
      "Log explorer (w3/m509): tooltip of the button leaving full screen, naming the M and Escape keys that also leave it",
  },
  "logs.clearedTitle": {
    message: "Logs cleared",
    description:
      "Log explorer (w3/m509): title over a live tail whose lines the reader cleared with Shift+L",
  },
  "logs.clearedBody": {
    message: "New lines appear here as they arrive.",
    description:
      "Log explorer (w3/m509): body under the cleared live tail's title",
  },
  "logs.clearedRestore": {
    message: "Show earlier lines",
    description:
      "Log explorer (w3/m509): button under a cleared live tail bringing back the lines Shift+L cleared",
  },
  "logs.clearLogs": {
    message: "Clear logs",
    description:
      "Log explorer Options menu (w3/092): item clearing a live tail's lines, as Shift+L does (Render's Clear logs); offered only while the tail is live",
  },
};

export default enLogs;

import type { TranslationEntry } from "@/i18n";

const jaLogs: Record<string, TranslationEntry> = {
  "logs.rangeLabel": {
    message: "ログ履歴の期間",
    description: "Accessible label for the relative log-history range controls",
  },
  "logs.rangeLiveTail": {
    message: "ライブテール",
    description:
      "Log explorers (w3/m537): the first entry of the time range picker, Render's Live tail; picking it streams new lines, and every other range is a snapshot",
  },
  "logs.retentionWindow_other": {
    message: "{plan} プランではログを {count} 日間保持します。",
    description:
      "Log range picker hint: how many days the workspace plan keeps logs (w9/m389, from bex-api logRetention)",
  },
  "logs.retentionUpgrade_other": {
    message: "{plan} にアップグレードすると {count} 日間保持できます。",
    description:
      "Log range picker hint: the cheapest plan that keeps logs longer, and its days (w9/m389)",
  },
  "logs.typeLabel": {
    message: "ログの種類",
    description: "Accessible label for the log-type filter dropdown",
  },
  "logs.typeAll": {
    message: "すべてのログ",
    description: "Log-type filter option: no type filter",
  },
  "logs.typeApplication": {
    message: "アプリケーションログ",
    description: "Log-type filter option: application (app) logs",
  },
  "logs.typeRequest": {
    message: "リクエストログ",
    description:
      "Log-type filter option: request logs (Traefik access lines, from the durable store)",
  },
  "logs.typeRequestPlanRequired": {
    message: "Pro プラン以上が必要です。",
    description:
      "Tooltip on the disabled Request logs option of a web service's Log type dropdown on a plan without request logs (Hobby), Render's words (w3/122); followed by the logs.typeRequestUpgrade link",
  },
  "logs.typeRequestUpgrade": {
    message: "プランをアップグレード",
    description:
      "Link after logs.typeRequestPlanRequired in the disabled Request logs option's tooltip; opens the plan page (Render's words, w3/122)",
  },
  "logs.levelLabel": {
    message: "レベル",
    description: "Accessible label for the log-level filter dropdown",
  },
  "logs.levelAll": {
    message: "すべてのレベル",
    description: "Level filter option: no level filter",
  },
  "logs.methodLabel": {
    message: "メソッド",
    description: "Accessible label for the HTTP-method filter dropdown",
  },
  "logs.methodAll": {
    message: "すべてのメソッド",
    description: "Method filter option: no method filter",
  },
  "logs.statusCodeLabel": {
    message: "ステータスコード",
    description: "Accessible label for the HTTP-status filter dropdown",
  },
  "logs.statusCodeAll": {
    message: "すべてのステータス",
    description: "Status-code filter option: no status filter",
  },
  "logs.instanceLabel": {
    message: "インスタンス",
    description: "Accessible label for the instance (replica) filter dropdown",
  },
  "logs.instanceAll": {
    message: "すべてのインスタンス",
    description: "Instance filter option: no instance filter",
  },
  "logs.filterByInstance": {
    message: "インスタンス {instance} でログを絞り込み",
    description:
      "Accessible label for the clickable instance slug on an application log line",
  },
  "logs.pathLabel": {
    message: "リクエストパス",
    description: "Accessible label for the request-path filter input",
  },
  "logs.filtersButton": {
    message: "フィルター",
    description:
      "Trigger for the structured-filters popover (level/method/status/instance/path)",
  },
  "logs.chipRemove": {
    message: "{label} フィルターを削除",
    description:
      "Accessible label for an active-filter chip's clear button; {label} is the filter's field name",
  },
  "logs.addFilter": {
    message: "フィルターを追加",
    description:
      "Search box menu (w4/m887): Render's heading over the fields a search can filter on (level:, status_code:, ...)",
  },
  "logs.commonFilterValues": {
    message: "よく使われるフィルター値",
    description:
      "Search box (w4/m887): Render's heading over the values a filter chip being edited can take",
  },
  "logs.syntaxTips": {
    message: "構文のヒント",
    description:
      "Search box menu (w4/m887): Render's link to the logging docs on wildcards and regular expressions",
  },
  "logs.enterToAddFilter": {
    message: "{key} でフィルターとして追加",
    description:
      "Search box menu (w4/m887): hint on the highlighted field; {key} is the Enter key drawn as a key cap",
  },
  "logs.enterToSearch": {
    message: "{key} で検索",
    description:
      "Search box (w4/m887): hint on a filter chip's highlighted value; {key} is the Enter key drawn as a key cap",
  },
  "logs.arrowsToNavigate": {
    message: "{key} でオプションを移動",
    description:
      "Search box menus (w4/m887): footer hint; {key} is the up and down arrow keys drawn as key caps",
  },
  "logs.filterValueLabel": {
    message: "{label} フィルターの値",
    description:
      "Search box (w4/m887): accessible name of the value field inside a filter chip; {label} is the field's name, such as level or status_code",
  },
  "logs.pathPlaceholder": {
    message: "パスで絞り込み",
    description: "Placeholder for the request-path filter input",
  },
  "logs.hostLabel": {
    message: "リクエストホスト",
    description:
      "Accessible label for the request-host filter input and its chip (Render's host log filter, w4/538)",
  },
  "logs.hostPlaceholder": {
    message: "ホストで絞り込み",
    description: "Placeholder for the request-host filter input",
  },
  "logs.liveUnsupported": {
    message:
      "ライブテールは使用できません。メソッド、ステータス、パス、ホストはリクエストログを絞り込むため、これらを指定するとアプリケーションログはテールできません。",
    description:
      "Note when the chosen log type cannot carry an active filter, so live tail is off (a request filter on app logs)",
  },
  "logs.storeRequiredTitle": {
    message: "リクエストログにはログストアが必要です",
    description:
      "Empty-state title when a request/structured-filter query hits a deployment with no durable store (503)",
  },
  "logs.storeRequiredBody": {
    message:
      "リクエストログと、レベル・ステータス・メソッド・パスのフィルターは、永続ログストアから読み取りますが、ここでは設定されていません。ストアが接続されている環境で利用できます。",
    description: "Empty-state body for the store-unavailable (503) state",
  },
  "logs.requestPlanTitle": {
    message: "HTTP リクエストログには Pro プランが必要です",
    description:
      "Notice title in place of Request logs on a Hobby workspace (PLAN_FEATURE_REQUIRED, w8/m138)",
  },
  "logs.requestPlanBody": {
    message:
      "リクエストログは Pro プラン以上で利用できます。このワークスペースは Hobby のため、アプリケーションログとビルドログのみ表示されます。",
    description:
      "Notice body in place of Request logs on a Hobby workspace (w8/m138)",
  },
  "logs.searchPlaceholder": {
    message: "ログを検索",
    description: "Placeholder for the log search box (text filter)",
  },
  "logs.linesLabel": {
    message: "ログの行",
    description:
      "Accessible name of the scrollable log list, which takes keyboard focus so arrow keys and Page Up/Down scroll it",
  },
  "logs.linesKeysHint": {
    message:
      "矢印キーと Page Up/Page Down でスクロールし、Tab で行を移動、Enter でその行のインスタンスのみ表示、Shift+F10 でメニューを開きます。",
    description:
      "Log list: screen-reader description of the focused log list's keys (w4/m887) - the arrow and Page keys scroll it as Render's do, Tab moves between the lines in view, Enter shows only the focused line's instance, Shift+F10 opens its menu",
  },
  "logs.linesKeysShort": {
    message:
      "↑↓ PgUp PgDn スクロール · Tab: 次の行 · Enter: このインスタンスのみ表示 · Shift+F10: メニュー",
    description:
      "Log list: the keys of the focused log list, shown in its corner while it has keyboard focus (w4/m887) - the arrow and Page keys scroll, Tab moves to the next line, Enter shows only that line's instance, Shift+F10 opens the line's menu",
  },
  "logs.returnToBottom": {
    message: "一番下に戻る",
    description:
      "Log list (w3/m528): accessible name and tooltip of Render's icon-only Return to Bottom button, shown while the reader is scrolled away from the newest line (ascending order)",
  },
  "logs.returnToTop": {
    message: "一番上に戻る",
    description:
      "Log list (w3/m528): accessible name and tooltip of Render's icon-only Return to Top button, shown while the reader is scrolled away from the newest line (descending order)",
  },
  "logs.newLogs": {
    message: "新しいログ",
    description:
      "Log list (w3/m528): Render's held-lines button while a live tail holds fewer than 10 new lines back from a reader scrolled away",
  },
  "logs.newLogsCount_other": {
    message: "新しいログ {count}+ 件",
    description:
      "Log list (w3/m528): Render's held-lines button for 10 or more held lines; count is the held count rounded up to a multiple of 5, at most 100, followed by a plus sign",
  },
  "logs.newLogsInLiveTail": {
    message: "ライブテールに新しいログがあります",
    description:
      "Log list (w3/m528): Render's button on a preset range when a new line arrived; clicking it picks Live tail (w3/m537)",
  },
  "logs.switchToLiveTail": {
    message: "ライブテールに切り替える",
    description:
      "Log list (w3/m528): tooltip of the New logs in Live Tail button",
  },
  "logs.dismiss": {
    message: "閉じる",
    description:
      "Log list (w3/m528): accessible name of the x that hides the New logs in Live Tail button",
  },
  "logs.lineMenu": {
    message: "ログ行のオプション",
    description:
      "Log list (w3/m528): accessible name and tooltip of the row menu button (...) on a hovered log line",
  },
  "logs.copyLogLine": {
    message: "ログ行をコピー",
    description:
      "Log row menu (w3/m528): copies the line without its time, as Render's Copy log line",
  },
  "logs.lineCopied": {
    message: "コピーしました！",
    description:
      "Log row menu (w3/m528): toast after Copy log line, Render's 'Copied!'",
  },
  "logs.lineCopyFailed": {
    message: "ログ行をコピーできませんでした",
    description:
      "Log row menu (w3/m528): toast when the clipboard refused the copied line",
  },
  "logs.viewInContext": {
    message: "前後のログを表示",
    description:
      "Log row menu (w3/m528): opens a new tab on the same explorer, unfiltered, 10 minutes either side of the line",
  },
  "logs.sshIntoInstance": {
    message: "インスタンスに SSH 接続",
    description:
      "Log row menu (w3/m528): opens the service's Shell on the line's instance in a new tab",
  },
  "logs.sshInstanceNotRunning": {
    message:
      "SSH 接続できるのは実行中のインスタンスだけです。このインスタンスは利用できません。",
    description:
      "Log row menu (w3/m528): Render's tooltip on a disabled SSH into instance item, for an instance that is no longer running",
  },
  "logs.linesKeysHintMenu": {
    message:
      "矢印キーと Page Up/Page Down でスクロールし、Tab で行を移動、Shift+F10 でその行のメニューを開きます。",
    description:
      "Log list without an instance filter: screen-reader description of its keys (w4/m887) - the arrow and Page keys scroll, Tab moves between lines, Shift+F10 opens the line's menu",
  },
  "logs.linesKeysShortMenu": {
    message: "↑↓ PgUp PgDn スクロール · Tab: 次の行 · Shift+F10: メニュー",
    description:
      "Log list without an instance filter: its keys, shown in its corner while it has keyboard focus (w4/m887)",
  },
  "logs.themeSettings": {
    message: "テーマ設定",
    description:
      "Log explorer Options menu (w3/m528): Render's last item, a link to the Appearance section of account Settings",
  },
  "logs.endOfLog": {
    message: "ログの終わり",
    description:
      "Closing line after the last row of a log that will not grow (a finished deploy's), so a short log reads as complete",
  },
  "logs.loading": {
    message: "ログを読み込み中…",
    description: "Shown while the first historical page is loading",
  },
  "logs.loadingOlder": {
    message: "古いログを読み込み中…",
    description:
      "Shown at the top of the pane while a page-back request is in flight",
  },
  "logs.loadOlder": {
    message: "古いログを読み込む",
    description:
      "Button in the truncation notice that fetches the next older page — the keyboard/underfilled-pane path to what scrolling to the top does",
  },
  "logs.truncatedNotice": {
    message:
      "この期間の一部のみ読み込まれています。続けるには、古いログを読み込んでください。",
    description:
      "Banner when hasMore is true: more of the selected range remains unloaded, however many older pages are already shown, so it names no line count (w4/280)",
  },
  "logs.partialSearchNotice": {
    message:
      "この期間の最新の部分のみを検索しました。検索を続けるには、古いログを読み込んでください。",
    description:
      "Banner when a time-boxed search returned less than a page but hasMore is true: the older part of the range is unsearched, not empty (w4/m140)",
  },
  "logs.streaming": {
    message: "ライブ — 新しい行をストリーミング中",
    description: "Status under the log list when the SSE tail is connected",
  },
  "logs.disconnected": {
    message: "ライブテールが切断されました。再接続しています…",
    description: "Banner when the SSE stream drops",
  },
  "logs.emptyTitle": {
    message: "この期間にログはありません",
    description:
      "Empty-state title when the selected (always-bounded) history range holds no lines. Never claims the service has never logged — the range can't establish that (w6/m111)",
  },
  "logs.emptyBody": {
    message: "この期間に該当するログ行はありません。",
    description:
      "Empty-state body with no filters applied — honest about the bounded window, not the service's whole history (w6/m111)",
  },
  "logs.emptyFilteredBody": {
    message: "これらのフィルターに一致するログはありません。",
    description:
      "Empty-state body when a type/text/structured filter yields nothing",
  },
  "logs.emptyFilteredTitle": {
    message: "一致するログはありません",
    description:
      "Empty-state title when a type/text/structured filter yields nothing",
  },
  "logs.errorTitle": {
    message: "ログの読み込み中に問題が発生しました",
    description:
      "Log explorer: title when a log read fails, whatever the reason, Render's (w4/821)",
  },
  "logs.errorBody": {
    message: "ページを更新して、もう一度お試しください。",
    description:
      "Log explorer: body under logs.errorTitle when the read has no reason to show (a transport failure, an internal error)",
  },
  "logs.errorTimeout": {
    message: "検索がタイムアウトしました。期間を絞り込んでみてください。",
    description:
      "Log explorer: body under logs.errorTitle when the search ran out of the server's time budget (QUERY_TIMEOUT), Render's (w4/821)",
  },
  "logs.errorUnavailable": {
    message: "ログは一時的に利用できません。数分後にもう一度お試しください。",
    description:
      "Log explorer: body under logs.errorTitle when the log source is unavailable (a 502 to 504, or no log source), Render's (w4/821)",
  },
  "logs.errorNotFound": {
    message: "このリソースはもう存在しないため、表示するログはありません。",
    description:
      "Log explorer: body under logs.errorTitle when the resource is gone (NOT_FOUND), Render's (w4/821)",
  },
  "logs.errorForbidden": {
    message: "このログを表示する権限がありません。",
    description:
      "Log explorer: body under logs.errorTitle when the caller may not read the logs (FORBIDDEN), Render's (w4/821)",
  },
  "logs.errorRateLimited": {
    message:
      "ログのリクエストが多すぎます。少し待ってから、もう一度お試しください。",
    description:
      "Log explorer: body under logs.errorTitle when the read was rate limited (a 429), Render's (w4/821)",
  },
  "logs.filtersDone": {
    message: "完了",
    description: "Logs tab: button closing the Filters panel",
  },
  "logs.emptyBodyRange": {
    message: "期間を長くするか、ライブテールに切り替えて新しい行を待ちます。",
    description:
      "Logs tab: body when the chosen range holds no lines, under logs.emptyTitle \u2014 what to try next",
  },
  "logs.newestTitle": {
    message: "表示するログはありません",
    description:
      "Log explorers (w4/m884, Render's words): title of the empty state on a preset range with no lines and no search, while the newest line in the explorer's scope is read or once it is found",
  },
  "logs.newestBody": {
    message:
      "期間を広げるか、サービスが稼働してログを出力していることを確認してください。",
    description:
      "Log explorers (w4/m884, Render's words): first line of the body under logs.newestTitle",
  },
  "logs.newestCaptured": {
    message: "最新のログは{ago}に記録されました。",
    description:
      'Log explorers (w4/m884, Render\'s words): second line of the body under logs.newestTitle; ago is how long ago the newest line was captured, already worded with its direction ("3 hours ago", "vor 3 Stunden")',
  },
  "logs.newestCapturedJustNow": {
    message: "最新のログは 1 分以内に記録されました。",
    description:
      "Log explorers (w4/m884, Render's words): logs.newestCaptured when the newest line is under a minute old",
  },
  "logs.newestJump": {
    message: "最新のログへ移動",
    description:
      "Log explorers (w4/m884, Render's words): button under logs.newestTitle that switches to the shortest time range showing the newest line, keeping every filter",
  },
  "logs.retentionEmptyTitle_other": {
    message: "過去 {count} 日間にログはありません",
    description:
      "Log explorers (w4/m884, Render's words): title of the empty state when the workspace plan's log window holds no line in the explorer's scope; count is the plan's days",
  },
  "logs.retentionEmptyBody_other": {
    message: "このワークスペースではログを {count} 日間保持します。",
    description:
      "Log explorers (w4/m884, Render's words): body under logs.retentionEmptyTitle; count is the plan's days",
  },
  "logs.retentionEmptyUpgrade": {
    message: "より長く保持する必要がある場合は、{link}をご検討ください。",
    description:
      "Log explorers (w4/m884, Render's words): sentence after logs.retentionEmptyBody on a plan with a longer-keeping plan above it; link is a link to the plan page whose text is logs.retentionEmptyUpgradeLink",
  },
  "logs.retentionEmptyUpgradeLink": {
    message: "プランのアップグレード",
    description:
      "Log explorers (w4/m884): the link text inside logs.retentionEmptyUpgrade, opening the plan page",
  },
  "logs.retentionEmptyStream": {
    message: "より長く保持する必要がある場合は、{link}",
    description:
      "Log explorers (w6/m1100, Render's words): sentence after logs.retentionEmptyBody on the plan that keeps logs longest (Render: Scale and higher); link is a link to the log streams docs whose text is logs.retentionEmptyStreamLink",
  },
  "logs.retentionEmptyStreamLink": {
    message:
      "syslog 互換のプロバイダーへのログのストリーミングをご検討ください。",
    description:
      "Log explorers (w6/m1100, Render's words): the link text inside logs.retentionEmptyStream, opening the log streams docs; Render's link text ends with the sentence's full stop",
  },
  "logs.retentionEmptyRuntime": {
    message:
      "最近のログが表示されるはずだった場合は、何らかの原因でログが出力されていない可能性があります。サービスがデプロイされ、稼働していることを確認してください。",
    description:
      "Log explorers (w4/m884, Render's words): last line of the body under logs.retentionEmptyTitle",
  },
  "logs.rangeEmptyTitle": {
    message: "表示するログはありません",
    description:
      "Log explorers (w4/819, Render's words): title of the empty state on Live tail or a custom range with no lines and no search",
  },
  "logs.rangeEmptyLive": {
    message: "検索条件に一致する新しいログはここに表示されます。",
    description:
      "Log explorers (w4/819, Render's words): body under logs.rangeEmptyTitle on Live tail, and on a custom range that has not ended",
  },
  "logs.rangeEmptyEnded": {
    message: "選択した期間にログは見つかりませんでした。",
    description:
      "Log explorers (w4/819, Render's words): body under logs.rangeEmptyTitle on a custom range that has ended",
  },
  "logs.rangeEmptyExpired": {
    message: "この期間は{link}の範囲外です。",
    description:
      "Log explorers (w4/819, Render's words): body under logs.rangeEmptyTitle on a custom range that ended before the workspace plan's log window; link is a link to the logging docs whose text is logs.rangeEmptyExpiredLink",
  },
  "logs.rangeEmptyExpiredLink": {
    message: "ログの保持期間",
    description:
      "Log explorers (w4/819, Render's words): the link text inside logs.rangeEmptyExpired, opening the logging docs; Render's link text ends with the sentence's full stop",
  },
  "logs.rangeEmptyExpiredUpgrade": {
    message: "{link}をご検討ください。",
    description:
      "Log explorers (w4/819, Render's words): sentence after logs.rangeEmptyExpired on a plan with a longer-keeping plan above it; link is a link to the plan page whose text is logs.rangeEmptyExpiredUpgradeLink",
  },
  "logs.rangeEmptyExpiredUpgradeLink": {
    message: "ワークスペースのアップグレード",
    description:
      "Log explorers (w4/819, Render's words): the link text inside logs.rangeEmptyExpiredUpgrade, opening the plan page",
  },
  "logs.rangeEmptyExpiredStream": {
    message: "{stream}の設定をご検討ください。",
    description:
      "Log explorers (w6/m1100, Render's words): sentence after logs.rangeEmptyExpired when the workspace has no default log stream, on the plan that keeps logs longest; stream is a link to the log streams docs whose text is logs.rangeEmptyExpiredStreamLink",
  },
  "logs.rangeEmptyExpiredStreamOrUpgrade": {
    message: "{stream}の設定または{upgrade}をご検討ください。",
    description:
      "Log explorers (w6/m1100, Render's words): sentence after logs.rangeEmptyExpired when the workspace has no default log stream, below the plan that keeps logs longest; stream is a link to the log streams docs whose text is logs.rangeEmptyExpiredStreamLink, upgrade a link to the plan page whose text is logs.rangeEmptyExpiredUpgradeLink",
  },
  "logs.rangeEmptyExpiredStreamLink": {
    message: "ログストリーム",
    description:
      "Log explorers (w6/m1100, Render's words): the link text inside logs.rangeEmptyExpiredStream and logs.rangeEmptyExpiredStreamOrUpgrade, opening the log streams docs",
  },
  "logs.retentionEnd": {
    message:
      "表示するログはこれ以上ありません。これより古いエントリは、アカウントの{link}",
    description:
      "Log explorers (w6/m1100, Render's words): the line in place of Load older once paging back reaches the workspace plan's retention floor; link is a link to the logging docs whose text is logs.retentionEndLink",
  },
  "logs.retentionEndLink": {
    message: "ログの保持期間を過ぎています。",
    description:
      "Log explorers (w6/m1100, Render's words): the link text inside logs.retentionEnd, opening the logging docs; Render's link text ends with the sentence's full stop",
  },
  "logs.retentionEndStream": {
    message: "{link}の設定をご検討ください。",
    description:
      "Log explorers (w6/m1100, Render's words): sentence after logs.retentionEnd when the workspace has no default log stream; link is a link to the log streams docs whose text is logs.retentionEndStreamLink",
  },
  "logs.retentionEndStreamLink": {
    message: "ログストリーム",
    description:
      "Log explorers (w6/m1100, Render's words): the link text inside logs.retentionEndStream, opening the log streams docs; Render's link text ends with the sentence's full stop",
  },
  "logs.allMatchingLoadedSingle": {
    message: "一致するログをすべて読み込みました",
    description:
      "Log explorers (w6/302, Render's words): the dashed row that ends a list with no older page left while a search narrows it, for a single line (Render leaves the count out)",
  },
  "logs.allMatchingLoaded_other": {
    message: "一致するログ {count} 件をすべて読み込みました",
    description:
      "Log explorers (w6/302, Render's words): the dashed row that ends a list with no older page left while a search narrows it; count is the lines loaded, at least 2 (one line reads logs.allMatchingLoadedSingle)",
  },
  "logs.openInMetrics": {
    message: "メトリクスで開く",
    description:
      "Log explorers (w4/m884, Render's words): link in the Custom time range dialog of a service's, Postgres's or Key Value's Logs, opening its Metrics page on the same window in a new tab",
  },
  "logs.clearFilters": {
    message: "フィルターをクリア",
    description:
      "Logs tab: button in the no-match state that clears the search and every filter",
  },
  "logs.observabilityViewEyebrow": {
    message: "オブザーバビリティビュー",
    description:
      "Eyebrow over a project observability view's name (Render's OBSERVABILITY VIEW, w3/m505)",
  },
  "logs.applicationLogsTitle": {
    message: "アプリケーションログ",
    description:
      "Document title part for a project's Application Logs view page (w3/m505)",
  },
  "logs.requestLogsTitle": {
    message: "リクエストログ",
    description:
      "Document title part for a project's Request Logs view page (w3/m505)",
  },
  "logs.projectScopeEmptyTitle": {
    message: "このビューにはまだ読み取るものがありません",
    description:
      "Project log view state: the view's scope holds no resource to read (w3/m505)",
  },
  "logs.projectScopeEmptyBody": {
    message:
      "このビューはプロジェクトのサービス、cron ジョブ、Postgres データベース、Key Value インスタンスを読み取りますが、まだ何も含まれていません。",
    description:
      "Project Application Logs view with no service, cron job, Postgres or Key Value in it (w3/m505)",
  },
  "logs.projectRequestScopeEmptyBody": {
    message:
      "リクエストログはプロジェクトの Web サービスを読み取りますが、このビューにはまだありません。",
    description:
      "Project Request Logs view with no web service in it (w3/m505)",
  },
  "logs.tooManyResourcesTitle": {
    message: "リソースが多すぎます",
    description:
      "Project log view state: the view covers more resources than one log read does (Render's Too many resources, w4/m886)",
  },
  "logs.tooManyResourcesBody": {
    message:
      "ログに一度に表示できるリソースは 100 件までです。フィルターで環境、リソースタイプ、リソースを指定して、このビューを絞り込んでください。",
    description:
      "Body of the Too many resources state, in Render's words: the cap and the filters that narrow the view (w4/m886)",
  },
  "logs.projectEmptyTitle": {
    message: "この期間のログはありません",
    description:
      "Project log view state: its resources logged nothing in the selected range (w3/m505)",
  },
  "logs.projectEmptyBody": {
    message:
      "このビューのリソースは、選択した期間に何もログを記録していません。",
    description:
      "Project log view state body: no line in the range from any of its resources (w3/m505)",
  },
  "logs.missingViewWarning": {
    message:
      "その保存済み検索を読み込めませんでした。すべてのログを表示しています。",
    description:
      "Inline warning over a project log view page whose savedSearchId names no view it could load: the page shows all of the project's logs (Render's words, w2/086)",
  },
  "logs.projectNoResources": {
    message: "このプロジェクトにはまだログのあるリソースがありません。",
    description:
      "A project log view page when the project has no resources: Render's one sentence in place of the page (w2/086)",
  },
  "logs.newView": {
    message: "新しいビュー",
    description:
      "Project sidebar button that opens the TYPE menu for a new observability view (w3/m507, Render's '+ New View')",
  },
  "logs.newViewTypeHeading": {
    message: "タイプ",
    description:
      "Heading of the New View menu listing view types (Render's TYPE)",
  },
  "logs.editView": {
    message: "ビューを編集",
    description:
      "Observability view header button that opens the Edit view modal (w3/m507)",
  },
  "logs.duplicateView": {
    message: "複製",
    description:
      "Observability view header button that copies the view (w3/m507)",
  },
  "logs.deleteView": {
    message: "ビューを削除",
    description:
      "Accessible name of the observability view's trash button (w3/m507) and title of its confirmation, Render's `Delete view` (w2/093)",
  },
  "logs.deleteViewBody": {
    message:
      "ビュー「{name}」はプロジェクトの全員から削除されます。この操作は元に戻せません。",
    description:
      "Body of the delete-view confirmation, Render's sentence: views are shared by the whole project (w3/m507, w2/093); name is the view's name",
  },
  "logs.deleteViewConfirm": {
    message: "削除",
    description:
      "Confirm button of the delete-view confirmation, Render's plain `Delete` (w2/093)",
  },
  "logs.deleteViewFailed": {
    message: "このビューの削除中に問題が発生しました。",
    description:
      "Inline error in the delete-view confirmation when deleting failed without a server reason (Render's words, w2/086)",
  },
  "logs.duplicateViewFailed": {
    message: "このビューを複製できませんでした。もう一度お試しください。",
    description:
      "Toast when duplicating an observability view failed without a server reason, Render's sentence (w2/098)",
  },
  "logs.editViewTitle": {
    message: "ビューを編集",
    description: "Title of Render's Edit view modal (w3/m507)",
  },
  "logs.newViewTitle": {
    message: "新しいビュー",
    description: "Title of the view modal when New View opened it (w3/m507)",
  },
  "logs.viewNameLabel": {
    message: "名前",
    description: "Label of the view name field in the Edit view modal",
  },
  "logs.viewNameRequired": {
    message: "ビューの名前を入力してください。",
    description: "Inline refusal of a blank view name",
  },
  "logs.viewFiltersLabel": {
    message: "フィルター",
    description: "Heading of the filter rows in the Edit view modal",
  },
  "logs.viewAddFilter": {
    message: "フィルターを追加",
    description: "Accessible name of the Edit view modal's add (+) button",
  },
  "logs.viewNoFilters": {
    message: "フィルターはありません。すべてのログを表示します。",
    description:
      "Edit view modal of a log view with every row removed: the view shows every log (Render's words, w2/090)",
  },
  "logs.viewFieldRequestGrouping": {
    message: "リクエストのグループ化",
    description:
      "Edit view field of a Service Metrics view: Total Requests' Group by, kept as display.requestGroupBy (Render's Request Grouping, w2/m854)",
  },
  "logs.viewNoFiltersMetrics": {
    message:
      "フィルターはありません。すべてのメトリクスをデフォルト設定で表示します。",
    description:
      "Edit view modal of a Service Metrics view with no rows: the page opens on its defaults (Render's words, w2/m854)",
  },
  "logs.viewSharedNotice": {
    message:
      "フィルターを編集すると、プロジェクトの全員に対してビューが更新されます。",
    description:
      "Render's notice under the Edit view filters: a view is shared by the whole project",
  },
  "logs.viewSaveFailed": {
    message: "ビューを保存できませんでした。もう一度お試しください。",
    description:
      "Edit view modal error when saving failed without a server reason",
  },
  "logs.viewClose": {
    message: "閉じる",
    description:
      "Edit view modal button that discards the changes (Render's Close)",
  },
  "logs.viewDone": {
    message: "完了",
    description: "Edit view modal button that saves the view (Render's Done)",
  },
  "logs.viewFilterField": {
    message: "フィールド",
    description: "Accessible name of a filter row's Field picker",
  },
  "logs.viewFilterOperator": {
    message: "演算子",
    description: "Accessible name of a filter row's Operator picker",
  },
  "logs.viewFilterValuesFor": {
    message: "{field} の値",
    description:
      "Accessible name of a filter row's Values picker; field is the row's field",
  },
  "logs.viewRemoveFilter": {
    message: "{field} フィルターを削除",
    description:
      "Accessible name of a filter row's trash button; field is the row's field",
  },
  "logs.viewOperatorIs": {
    message: "等しい",
    description:
      "Filter operator IS for a single-valued field (Environment, Time Range)",
  },
  "logs.viewOperatorIsOneOf": {
    message: "次のいずれか",
    description: "Filter operator IS for a field that takes several values",
  },
  "logs.viewOperatorIsNotOneOf": {
    message: "次のいずれでもない",
    description: "Filter operator IS_NOT",
  },
  "logs.viewOperatorContains": {
    message: "次を含む",
    description: "Filter operator CONTAINS, Text Search's only operator",
  },
  "logs.viewValuesPlaceholder": {
    message: "選択…",
    description:
      "Placeholder of a filter row's value picker with nothing chosen (Render's Select…, w2/086)",
  },
  "logs.viewNoResources": {
    message: "このプロジェクトにリソースはありません",
    description:
      "Resource picker of a project with no resource the view can read",
  },
  "logs.viewValueSearch": {
    message: "検索するか値を入力",
    description:
      "Placeholder of the search box in a filter's value picker fed by the project's logs (Level, Instance, Method, Status Code, Host, Path)",
  },
  "logs.viewValueAdd": {
    message: "「{value}」を追加",
    description:
      "Picker item that adds the typed text as a filter value; value is the typed text",
  },
  "logs.viewValuesLoading": {
    message: "プロジェクトのログを読み込み中…",
    description:
      "Value picker status while the project's logs are read for the field's values",
  },
  "logs.viewValuesUnavailable": {
    message:
      "プロジェクトのログを読み込めませんでした。値を入力して追加してください。",
    description:
      "Value picker status when the project's logs could not be read for the field's values",
  },
  "logs.viewValuesNoneSeen": {
    message:
      "過去 7 日間のプロジェクトのログにはありません。値を入力して追加してください。",
    description:
      "Value picker status when the project's logs hold no value of the field in the last 7 days",
  },
  "logs.viewFieldEnvironment": {
    message: "環境",
    description: "Filter field Environment in the Edit view modal",
  },
  "logs.viewUnknownEnvironment": {
    message: "不明な環境",
    description:
      "Edit view of a Service Metrics view: its Environment value when the project no longer has that environment (Render's words, w2/090)",
  },
  "logs.viewFieldResource": {
    message: "リソース",
    description: "Filter field Resource in the Edit view modal",
  },
  "logs.viewFieldResourceType": {
    message: "リソースタイプ",
    description: "Filter field Resource Type in the Edit view modal",
  },
  "logs.viewFieldText": {
    message: "テキスト検索",
    description: "Filter field Text Search in the Edit view modal",
  },
  "logs.viewFieldTimeRange": {
    message: "時間範囲",
    description: "Filter field Time Range in the Edit view modal",
  },
  "logs.viewResourceTypeService": {
    message: "サービス",
    description: "Resource Type value Services",
  },
  "logs.viewResourceTypeCronJob": {
    message: "Cron ジョブ",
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
    message: "レベル: {level}",
    description:
      "Log line level gutter (w3/m509): accessible name and hover text of the level icon leading a log row; {level} is the line's level word (info, warning, error, \u2026)",
  },
  "logs.copied": {
    message: "ログをコピーしました",
    description:
      "Log explorer (w3/m509): toast after Options > Copy logs wrote the lines shown to the clipboard",
  },
  "logs.copyFailed": {
    message: "ログをコピーできませんでした",
    description:
      "Log explorer (w3/m509): toast when the clipboard refused the copied logs",
  },
  "logs.copyLogs": {
    message: "ログをコピー",
    description:
      "Log explorer Options menu (w3/m509): item copying every line shown to the clipboard (Render's Copy logs)",
  },
  "logs.downloadLogs": {
    message: "ログをダウンロード",
    description:
      "Log explorer Options menu (w4/m885): item saving a deploy's or a build's logs as a .log file (Render's Download logs); also its title while the file is read",
  },
  "logs.downloadedLogs": {
    message: "ログをダウンロードしました",
    description:
      "Log explorer Options menu (w4/m885): Download logs item's title for two seconds after the file was saved (Render's Downloaded logs)",
  },
  "logs.downloadEmpty": {
    message: "ダウンロードするログがありません",
    description:
      "Log explorer Options menu (w4/m885): Download logs item's title for two seconds when the deploy's or build's window held no line (Render's No logs to download)",
  },
  "logs.downloadFailedItem": {
    message: "ダウンロードに失敗しました",
    description:
      "Log explorer Options menu (w4/m885): Download logs item's title for two seconds when reading the logs failed (Render's Failed to download)",
  },
  "logs.downloadFailed": {
    message: "ログをダウンロードできませんでした",
    description:
      "Log explorer Options menu (w4/m885): error toast when reading the logs for Download logs failed (Render's Failed to download logs)",
  },
  "logs.downloadTruncated": {
    message:
      "最初の {lines} 行をダウンロードしました。残りを取得するには期間を絞り込んでください。",
    description:
      "Log explorer Options menu (w4/m885): warning toast when a download stopped at its line cap; {lines} is the cap, 200,000, formatted in the dashboard language (Render's Downloaded the first 200,000 lines. Narrow the time range to get the rest.)",
  },
  "logs.downloadExpired_other": {
    message: "ログは {count} 日後に期限切れになります",
    description:
      "Log explorer Options menu (w4/m885): tooltip of the disabled Download logs item when the deploy or build ended before the workspace plan's log window; {count} is the plan's days (Render's Logs expire after N days)",
  },
  "logs.options": {
    message: "ログのオプション",
    description:
      "Log explorer (w3/m509): accessible name and tooltip of the Options (\u2026) menu button",
  },
  "logs.orderBy": {
    message: "並び順",
    description:
      "Log explorer Options menu (w3/m509): heading of the line order choice (Render's Order by)",
  },
  "logs.orderAscending": {
    message: "昇順",
    description:
      "Log explorer Options menu (w3/m509): order choice, oldest line first and the newest at the bottom",
  },
  "logs.orderDescending": {
    message: "降順",
    description:
      "Log explorer Options menu (w3/m509): order choice, newest line first at the top",
  },
  "logs.display": {
    message: "表示:",
    description:
      "Log explorer Options menu (w3/088): the Display submenu's label, before the chosen display in bold (Render's `Display: Expand everything`)",
  },
  "logs.displaySettings": {
    message: "表示設定",
    description:
      "Log explorer Options menu (w3/088): heading of the Display choices (Render's Display settings)",
  },
  "logs.expandEverything": {
    message: "すべて展開",
    description:
      "Log explorer Options ▸ Display (w3/088): every log line shown whole, the default (Render's Expand everything)",
  },
  "logs.expandErrors": {
    message: "エラーを展開",
    description:
      "Log explorer Options ▸ Display (w3/088): error, critical, alert and emergency lines shown whole, every other line on one line (Render's Expand errors)",
  },
  "logs.collapseEverything": {
    message: "すべて折りたたむ",
    description:
      "Log explorer Options ▸ Display (w3/088): every log line on one line, cut off with an ellipsis (Render's Collapse everything)",
  },
  "logs.maximize": {
    message: "最大化",
    description:
      "Log explorer (w3/m509): button and menu item expanding the log to fill the screen (Render's Maximize)",
  },
  "logs.minimize": {
    message: "全画面表示を終了",
    description:
      "Log explorer (w3/m509): button and menu item restoring the maximized log to its place in the page",
  },
  "logs.maximizeHint": {
    message: "最大化 (M)",
    description:
      "Log explorer (w3/m509): tooltip of the Maximize button, naming its M shortcut",
  },
  "logs.minimizeHint": {
    message: "全画面表示を終了 (M または Esc)",
    description:
      "Log explorer (w3/m509): tooltip of the button leaving full screen, naming the M and Escape keys that also leave it",
  },
  "logs.clearedTitle": {
    message: "ログをクリアしました",
    description:
      "Log explorer (w3/m509): title over a live tail whose lines the reader cleared with Shift+L",
  },
  "logs.clearedBody": {
    message: "新しい行は届きしだいここに表示されます。",
    description:
      "Log explorer (w3/m509): body under the cleared live tail's title",
  },
  "logs.clearedRestore": {
    message: "以前の行を表示",
    description:
      "Log explorer (w3/m509): button under a cleared live tail bringing back the lines Shift+L cleared",
  },
  "logs.clearLogs": {
    message: "ログをクリア",
    description:
      "Log explorer Options menu (w3/092): item clearing a live tail's lines, as Shift+L does (Render's Clear logs); offered only while the tail is live",
  },
};

export default jaLogs;

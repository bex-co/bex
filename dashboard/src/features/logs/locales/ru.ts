import type { TranslationEntry } from "@/i18n";

const ruLogs: Record<string, TranslationEntry> = {
  "logs.rangeLabel": {
    message: "Период истории логов",
    description: "Accessible label for the relative log-history range controls",
  },
  "logs.rangeLiveTail": {
    message: "В реальном времени",
    description:
      "Log explorers (w3/m537): the first entry of the time range picker, Render's Live tail; picking it streams new lines, and every other range is a snapshot",
  },
  "logs.retentionWindow_one": {
    message: "На тарифе {plan} логи хранятся {count} день.",
    description:
      "Log range picker hint: how many days the workspace plan keeps logs (w9/m389, from bex-api logRetention)",
  },
  "logs.retentionWindow_few": {
    message: "На тарифе {plan} логи хранятся {count} дня.",
    description:
      "Log range picker hint: how many days the workspace plan keeps logs (w9/m389, from bex-api logRetention)",
  },
  "logs.retentionWindow_many": {
    message: "На тарифе {plan} логи хранятся {count} дней.",
    description:
      "Log range picker hint: how many days the workspace plan keeps logs (w9/m389, from bex-api logRetention)",
  },
  "logs.retentionWindow_other": {
    message: "На тарифе {plan} логи хранятся {count} дня.",
    description:
      "Log range picker hint: how many days the workspace plan keeps logs (w9/m389, from bex-api logRetention)",
  },
  "logs.retentionUpgrade_one": {
    message: "Перейдите на {plan}, чтобы хранить логи {count} день.",
    description:
      "Log range picker hint: the cheapest plan that keeps logs longer, and its days (w9/m389)",
  },
  "logs.retentionUpgrade_few": {
    message: "Перейдите на {plan}, чтобы хранить логи {count} дня.",
    description:
      "Log range picker hint: the cheapest plan that keeps logs longer, and its days (w9/m389)",
  },
  "logs.retentionUpgrade_many": {
    message: "Перейдите на {plan}, чтобы хранить логи {count} дней.",
    description:
      "Log range picker hint: the cheapest plan that keeps logs longer, and its days (w9/m389)",
  },
  "logs.retentionUpgrade_other": {
    message: "Перейдите на {plan}, чтобы хранить логи {count} дня.",
    description:
      "Log range picker hint: the cheapest plan that keeps logs longer, and its days (w9/m389)",
  },
  "logs.typeLabel": {
    message: "Тип логов",
    description: "Accessible label for the log-type filter dropdown",
  },
  "logs.typeAll": {
    message: "Все логи",
    description: "Log-type filter option: no type filter",
  },
  "logs.typeApplication": {
    message: "Логи приложения",
    description: "Log-type filter option: application (app) logs",
  },
  "logs.typeRequest": {
    message: "Логи запросов",
    description:
      "Log-type filter option: request logs (Traefik access lines, from the durable store)",
  },
  "logs.typeRequestPlanRequired": {
    message: "Нужен тариф Pro или выше.",
    description:
      "Tooltip on the disabled Request logs option of a web service's Log type dropdown on a plan without request logs (Hobby), Render's words (w3/122); followed by the logs.typeRequestUpgrade link",
  },
  "logs.typeRequestUpgrade": {
    message: "Повысить тариф",
    description:
      "Link after logs.typeRequestPlanRequired in the disabled Request logs option's tooltip; opens the plan page (Render's words, w3/122)",
  },
  "logs.levelLabel": {
    message: "Уровень",
    description: "Accessible label for the log-level filter dropdown",
  },
  "logs.levelAll": {
    message: "Все уровни",
    description: "Level filter option: no level filter",
  },
  "logs.methodLabel": {
    message: "Метод",
    description: "Accessible label for the HTTP-method filter dropdown",
  },
  "logs.methodAll": {
    message: "Все методы",
    description: "Method filter option: no method filter",
  },
  "logs.statusCodeLabel": {
    message: "Код статуса",
    description: "Accessible label for the HTTP-status filter dropdown",
  },
  "logs.statusCodeAll": {
    message: "Все статусы",
    description: "Status-code filter option: no status filter",
  },
  "logs.instanceLabel": {
    message: "Инстанс",
    description: "Accessible label for the instance (replica) filter dropdown",
  },
  "logs.instanceAll": {
    message: "Все инстансы",
    description: "Instance filter option: no instance filter",
  },
  "logs.filterByInstance": {
    message: "Фильтровать логи по инстансу {instance}",
    description:
      "Accessible label for the clickable instance slug on an application log line",
  },
  "logs.pathLabel": {
    message: "Путь запроса",
    description: "Accessible label for the request-path filter input",
  },
  "logs.filtersButton": {
    message: "Фильтры",
    description:
      "Trigger for the structured-filters popover (level/method/status/instance/path)",
  },
  "logs.chipRemove": {
    message: "Убрать фильтр {label}",
    description:
      "Accessible label for an active-filter chip's clear button; {label} is the filter's field name",
  },
  "logs.addFilter": {
    message: "Добавить фильтр",
    description:
      "Search box menu (w4/m887): Render's heading over the fields a search can filter on (level:, status_code:, ...)",
  },
  "logs.commonFilterValues": {
    message: "Частые значения фильтра",
    description:
      "Search box (w4/m887): Render's heading over the values a filter chip being edited can take",
  },
  "logs.syntaxTips": {
    message: "Подсказки по синтаксису",
    description:
      "Search box menu (w4/m887): Render's link to the logging docs on wildcards and regular expressions",
  },
  "logs.enterToAddFilter": {
    message: "Нажмите {key}, чтобы добавить фильтр",
    description:
      "Search box menu (w4/m887): hint on the highlighted field; {key} is the Enter key drawn as a key cap",
  },
  "logs.enterToSearch": {
    message: "Нажмите {key} для поиска",
    description:
      "Search box (w4/m887): hint on a filter chip's highlighted value; {key} is the Enter key drawn as a key cap",
  },
  "logs.arrowsToNavigate": {
    message: "Нажмите {key} для перехода по вариантам",
    description:
      "Search box menus (w4/m887): footer hint; {key} is the up and down arrow keys drawn as key caps",
  },
  "logs.filterValueLabel": {
    message: "Значение фильтра {label}",
    description:
      "Search box (w4/m887): accessible name of the value field inside a filter chip; {label} is the field's name, such as level or status_code",
  },
  "logs.pathPlaceholder": {
    message: "Фильтр по пути",
    description: "Placeholder for the request-path filter input",
  },
  "logs.hostLabel": {
    message: "Хост запроса",
    description:
      "Accessible label for the request-host filter input and its chip (Render's host log filter, w4/538)",
  },
  "logs.hostPlaceholder": {
    message: "Фильтр по хосту",
    description: "Placeholder for the request-host filter input",
  },
  "logs.liveUnsupported": {
    message:
      "Просмотр в реальном времени недоступен — метод, статус, путь и хост фильтруют логи запросов, поэтому логи приложения с ними отслеживать нельзя.",
    description:
      "Note when the chosen log type cannot carry an active filter, so live tail is off (a request filter on app logs)",
  },
  "logs.storeRequiredTitle": {
    message: "Для логов запросов нужно хранилище логов",
    description:
      "Empty-state title when a request/structured-filter query hits a deployment with no durable store (503)",
  },
  "logs.storeRequiredBody": {
    message:
      "Логи запросов и фильтры по уровню, статусу, методу и пути читаются из постоянного хранилища логов, которое здесь не настроено. Они доступны там, где хранилище подключено.",
    description: "Empty-state body for the store-unavailable (503) state",
  },
  "logs.requestPlanTitle": {
    message: "Для HTTP-логов запросов нужен тариф Pro",
    description:
      "Notice title in place of Request logs on a Hobby workspace (PLAN_FEATURE_REQUIRED, w8/m138)",
  },
  "logs.requestPlanBody": {
    message:
      "Логи запросов доступны на тарифе Pro и выше. Это рабочее пространство на тарифе Hobby, поэтому показываются только логи приложения и сборки.",
    description:
      "Notice body in place of Request logs on a Hobby workspace (w8/m138)",
  },
  "logs.searchPlaceholder": {
    message: "Поиск по логам",
    description: "Placeholder for the log search box (text filter)",
  },
  "logs.linesLabel": {
    message: "Строки логов",
    description:
      "Accessible name of the scrollable log list, which takes keyboard focus so arrow keys and Page Up/Down scroll it",
  },
  "logs.linesKeysHint": {
    message:
      "Прокручивайте стрелками и клавишами Page Up/Page Down, переходите между строками клавишей Tab, нажмите Enter, чтобы показать только экземпляр этой строки, и Shift+F10, чтобы открыть её меню.",
    description:
      "Log list: screen-reader description of the focused log list's keys (w4/m887) - the arrow and Page keys scroll it as Render's do, Tab moves between the lines in view, Enter shows only the focused line's instance, Shift+F10 opens its menu",
  },
  "logs.linesKeysShort": {
    message:
      "↑↓ PgUp PgDn прокрутка · Tab: следующая строка · Enter: только этот экземпляр · Shift+F10: меню",
    description:
      "Log list: the keys of the focused log list, shown in its corner while it has keyboard focus (w4/m887) - the arrow and Page keys scroll, Tab moves to the next line, Enter shows only that line's instance, Shift+F10 opens the line's menu",
  },
  "logs.returnToBottom": {
    message: "Вернуться вниз",
    description:
      "Log list (w3/m528): accessible name and tooltip of Render's icon-only Return to Bottom button, shown while the reader is scrolled away from the newest line (ascending order)",
  },
  "logs.returnToTop": {
    message: "Вернуться наверх",
    description:
      "Log list (w3/m528): accessible name and tooltip of Render's icon-only Return to Top button, shown while the reader is scrolled away from the newest line (descending order)",
  },
  "logs.newLogs": {
    message: "Новые логи",
    description:
      "Log list (w3/m528): Render's held-lines button while a live tail holds fewer than 10 new lines back from a reader scrolled away",
  },
  "logs.newLogsCount_one": {
    message: "{count}+ новый лог",
    description:
      "Log list (w3/m528): Render's held-lines button for 10 or more held lines; count is the held count rounded up to a multiple of 5, at most 100, followed by a plus sign",
  },
  "logs.newLogsCount_few": {
    message: "{count}+ новых лога",
    description:
      "Log list (w3/m528): Render's held-lines button for 10 or more held lines; count is the held count rounded up to a multiple of 5, at most 100, followed by a plus sign",
  },
  "logs.newLogsCount_many": {
    message: "{count}+ новых логов",
    description:
      "Log list (w3/m528): Render's held-lines button for 10 or more held lines; count is the held count rounded up to a multiple of 5, at most 100, followed by a plus sign",
  },
  "logs.newLogsCount_other": {
    message: "{count}+ нового лога",
    description:
      "Log list (w3/m528): Render's held-lines button for 10 or more held lines; count is the held count rounded up to a multiple of 5, at most 100, followed by a plus sign",
  },
  "logs.newLogsInLiveTail": {
    message: "Новые логи в реальном времени",
    description:
      "Log list (w3/m528): Render's button on a preset range when a new line arrived; clicking it picks Live tail (w3/m537)",
  },
  "logs.switchToLiveTail": {
    message: "Перейти в режим реального времени",
    description:
      "Log list (w3/m528): tooltip of the New logs in Live Tail button",
  },
  "logs.dismiss": {
    message: "Скрыть",
    description:
      "Log list (w3/m528): accessible name of the x that hides the New logs in Live Tail button",
  },
  "logs.lineMenu": {
    message: "Действия со строкой",
    description:
      "Log list (w3/m528): accessible name and tooltip of the row menu button (...) on a hovered log line",
  },
  "logs.copyLogLine": {
    message: "Копировать строку лога",
    description:
      "Log row menu (w3/m528): copies the line without its time, as Render's Copy log line",
  },
  "logs.lineCopied": {
    message: "Скопировано!",
    description:
      "Log row menu (w3/m528): toast after Copy log line, Render's 'Copied!'",
  },
  "logs.lineCopyFailed": {
    message: "Не удалось скопировать строку лога",
    description:
      "Log row menu (w3/m528): toast when the clipboard refused the copied line",
  },
  "logs.viewInContext": {
    message: "Показать в контексте",
    description:
      "Log row menu (w3/m528): opens a new tab on the same explorer, unfiltered, 10 minutes either side of the line",
  },
  "logs.sshIntoInstance": {
    message: "Подключиться к экземпляру по SSH",
    description:
      "Log row menu (w3/m528): opens the service's Shell on the line's instance in a new tab",
  },
  "logs.sshInstanceNotRunning": {
    message:
      "По SSH можно подключиться только к работающим экземплярам. Этот недоступен.",
    description:
      "Log row menu (w3/m528): Render's tooltip on a disabled SSH into instance item, for an instance that is no longer running",
  },
  "logs.linesKeysHintMenu": {
    message:
      "Прокручивайте стрелками и клавишами Page Up/Page Down, переходите между строками клавишей Tab, а Shift+F10 открывайте меню строки.",
    description:
      "Log list without an instance filter: screen-reader description of its keys (w4/m887) - the arrow and Page keys scroll, Tab moves between lines, Shift+F10 opens the line's menu",
  },
  "logs.linesKeysShortMenu": {
    message: "↑↓ PgUp PgDn прокрутка · Tab: следующая строка · Shift+F10: меню",
    description:
      "Log list without an instance filter: its keys, shown in its corner while it has keyboard focus (w4/m887)",
  },
  "logs.themeSettings": {
    message: "Настройки темы",
    description:
      "Log explorer Options menu (w3/m528): Render's last item, a link to the Appearance section of account Settings",
  },
  "logs.endOfLog": {
    message: "Конец лога",
    description:
      "Closing line after the last row of a log that will not grow (a finished deploy's), so a short log reads as complete",
  },
  "logs.loading": {
    message: "Загрузка логов…",
    description: "Shown while the first historical page is loading",
  },
  "logs.loadingOlder": {
    message: "Загрузка более ранних логов…",
    description:
      "Shown at the top of the pane while a page-back request is in flight",
  },
  "logs.loadOlder": {
    message: "Загрузить более ранние",
    description:
      "Button in the truncation notice that fetches the next older page — the keyboard/underfilled-pane path to what scrolling to the top does",
  },
  "logs.truncatedNotice": {
    message:
      "Загружена только часть этого периода. Загрузите более ранние записи, чтобы продолжить.",
    description:
      "Banner when hasMore is true: more of the selected range remains unloaded, however many older pages are already shown, so it names no line count (w4/280)",
  },
  "logs.partialSearchNotice": {
    message:
      "Пока просмотрена только самая новая часть этого периода — загрузите более ранние записи, чтобы продолжить поиск.",
    description:
      "Banner when a time-boxed search returned less than a page but hasMore is true: the older part of the range is unsearched, not empty (w4/m140)",
  },
  "logs.streaming": {
    message: "В реальном времени — поступают новые строки",
    description: "Status under the log list when the SSE tail is connected",
  },
  "logs.disconnected": {
    message: "Просмотр в реальном времени отключён — повторное подключение…",
    description: "Banner when the SSE stream drops",
  },
  "logs.emptyTitle": {
    message: "В этом периоде нет логов",
    description:
      "Empty-state title when the selected (always-bounded) history range holds no lines. Never claims the service has never logged — the range can't establish that (w6/m111)",
  },
  "logs.emptyBody": {
    message: "В этом периоде нет строк логов.",
    description:
      "Empty-state body with no filters applied — honest about the bounded window, not the service's whole history (w6/m111)",
  },
  "logs.emptyFilteredBody": {
    message: "Нет логов, соответствующих этим фильтрам.",
    description:
      "Empty-state body when a type/text/structured filter yields nothing",
  },
  "logs.emptyFilteredTitle": {
    message: "Подходящих логов нет",
    description:
      "Empty-state title when a type/text/structured filter yields nothing",
  },
  "logs.errorTitle": {
    message: "При загрузке логов что-то пошло не так",
    description:
      "Log explorer: title when a log read fails, whatever the reason, Render's (w4/821)",
  },
  "logs.errorBody": {
    message: "Обновите страницу и повторите попытку.",
    description:
      "Log explorer: body under logs.errorTitle when the read has no reason to show (a transport failure, an internal error)",
  },
  "logs.errorTimeout": {
    message: "Время поиска истекло. Попробуйте сузить период.",
    description:
      "Log explorer: body under logs.errorTitle when the search ran out of the server's time budget (QUERY_TIMEOUT), Render's (w4/821)",
  },
  "logs.errorUnavailable": {
    message:
      "Логи временно недоступны. Повторите попытку через несколько минут.",
    description:
      "Log explorer: body under logs.errorTitle when the log source is unavailable (a 502 to 504, or no log source), Render's (w4/821)",
  },
  "logs.errorNotFound": {
    message: "Этот ресурс больше не существует, поэтому логов для показа нет.",
    description:
      "Log explorer: body under logs.errorTitle when the resource is gone (NOT_FOUND), Render's (w4/821)",
  },
  "logs.errorForbidden": {
    message: "У вас нет прав на просмотр этих логов.",
    description:
      "Log explorer: body under logs.errorTitle when the caller may not read the logs (FORBIDDEN), Render's (w4/821)",
  },
  "logs.errorRateLimited": {
    message:
      "Слишком много запросов логов. Подождите немного и повторите попытку.",
    description:
      "Log explorer: body under logs.errorTitle when the read was rate limited (a 429), Render's (w4/821)",
  },
  "logs.filtersDone": {
    message: "Готово",
    description: "Logs tab: button closing the Filters panel",
  },
  "logs.emptyBodyRange": {
    message:
      "Выберите более длинный период или перейдите в режим «В реальном времени», чтобы видеть новые строки.",
    description:
      "Logs tab: body when the chosen range holds no lines, under logs.emptyTitle \u2014 what to try next",
  },
  "logs.newestTitle": {
    message: "Нет логов для показа",
    description:
      "Log explorers (w4/m884, Render's words): title of the empty state on a preset range with no lines and no search, while the newest line in the explorer's scope is read or once it is found",
  },
  "logs.newestBody": {
    message:
      "Попробуйте расширить период или убедитесь, что сервис запущен и пишет логи.",
    description:
      "Log explorers (w4/m884, Render's words): first line of the body under logs.newestTitle",
  },
  "logs.newestCaptured": {
    message: "Последние логи получены {ago}.",
    description:
      'Log explorers (w4/m884, Render\'s words): second line of the body under logs.newestTitle; ago is how long ago the newest line was captured, already worded with its direction ("3 hours ago", "vor 3 Stunden")',
  },
  "logs.newestCapturedJustNow": {
    message: "Последние логи получены меньше минуты назад.",
    description:
      "Log explorers (w4/m884, Render's words): logs.newestCaptured when the newest line is under a minute old",
  },
  "logs.newestJump": {
    message: "Перейти к последним логам",
    description:
      "Log explorers (w4/m884, Render's words): button under logs.newestTitle that switches to the shortest time range showing the newest line, keeping every filter",
  },
  "logs.retentionEmptyTitle_one": {
    message: "Нет логов за последний {count} день",
    description:
      "Log explorers (w4/m884, Render's words): title of the empty state when the workspace plan's log window holds no line in the explorer's scope; count is the plan's days",
  },
  "logs.retentionEmptyTitle_few": {
    message: "Нет логов за последние {count} дня",
    description:
      "Log explorers (w4/m884, Render's words): title of the empty state when the workspace plan's log window holds no line in the explorer's scope; count is the plan's days",
  },
  "logs.retentionEmptyTitle_many": {
    message: "Нет логов за последние {count} дней",
    description:
      "Log explorers (w4/m884, Render's words): title of the empty state when the workspace plan's log window holds no line in the explorer's scope; count is the plan's days",
  },
  "logs.retentionEmptyTitle_other": {
    message: "Нет логов за последние {count} дня",
    description:
      "Log explorers (w4/m884, Render's words): title of the empty state when the workspace plan's log window holds no line in the explorer's scope; count is the plan's days",
  },
  "logs.retentionEmptyBody_one": {
    message: "Ваше рабочее пространство хранит логи {count} день.",
    description:
      "Log explorers (w4/m884, Render's words): body under logs.retentionEmptyTitle; count is the plan's days",
  },
  "logs.retentionEmptyBody_few": {
    message: "Ваше рабочее пространство хранит логи {count} дня.",
    description:
      "Log explorers (w4/m884, Render's words): body under logs.retentionEmptyTitle; count is the plan's days",
  },
  "logs.retentionEmptyBody_many": {
    message: "Ваше рабочее пространство хранит логи {count} дней.",
    description:
      "Log explorers (w4/m884, Render's words): body under logs.retentionEmptyTitle; count is the plan's days",
  },
  "logs.retentionEmptyBody_other": {
    message: "Ваше рабочее пространство хранит логи {count} дня.",
    description:
      "Log explorers (w4/m884, Render's words): body under logs.retentionEmptyTitle; count is the plan's days",
  },
  "logs.retentionEmptyUpgrade": {
    message: "Если логи нужно хранить дольше, рассмотрите {link}.",
    description:
      "Log explorers (w4/m884, Render's words): sentence after logs.retentionEmptyBody on a plan with a longer-keeping plan above it; link is a link to the plan page whose text is logs.retentionEmptyUpgradeLink",
  },
  "logs.retentionEmptyUpgradeLink": {
    message: "повышение тарифа",
    description:
      "Log explorers (w4/m884): the link text inside logs.retentionEmptyUpgrade, opening the plan page",
  },
  "logs.retentionEmptyStream": {
    message: "Если логи нужно хранить дольше, рассмотрите {link}",
    description:
      "Log explorers (w6/m1100, Render's words): sentence after logs.retentionEmptyBody on the plan that keeps logs longest (Render: Scale and higher); link is a link to the log streams docs whose text is logs.retentionEmptyStreamLink",
  },
  "logs.retentionEmptyStreamLink": {
    message: "отправку логов в сервис, совместимый с syslog.",
    description:
      "Log explorers (w6/m1100, Render's words): the link text inside logs.retentionEmptyStream, opening the log streams docs; Render's link text ends with the sentence's full stop",
  },
  "logs.retentionEmptyRuntime": {
    message:
      "Если вы ожидали увидеть свежие логи, возможно, что-то мешает их записи. Проверьте, что сервис развёрнут и работает.",
    description:
      "Log explorers (w4/m884, Render's words): last line of the body under logs.retentionEmptyTitle",
  },
  "logs.rangeEmptyTitle": {
    message: "Нет логов для показа",
    description:
      "Log explorers (w4/819, Render's words): title of the empty state on Live tail or a custom range with no lines and no search",
  },
  "logs.rangeEmptyLive": {
    message: "Здесь появятся новые записи логов, подходящие под ваш поиск.",
    description:
      "Log explorers (w4/819, Render's words): body under logs.rangeEmptyTitle on Live tail, and on a custom range that has not ended",
  },
  "logs.rangeEmptyEnded": {
    message: "В выбранном периоде логи не найдены.",
    description:
      "Log explorers (w4/819, Render's words): body under logs.rangeEmptyTitle on a custom range that has ended",
  },
  "logs.rangeEmptyExpired": {
    message: "Этот период выходит за пределы {link}",
    description:
      "Log explorers (w4/819, Render's words): body under logs.rangeEmptyTitle on a custom range that ended before the workspace plan's log window; link is a link to the logging docs whose text is logs.rangeEmptyExpiredLink",
  },
  "logs.rangeEmptyExpiredLink": {
    message: "срока хранения логов.",
    description:
      "Log explorers (w4/819, Render's words): the link text inside logs.rangeEmptyExpired, opening the logging docs; Render's link text ends with the sentence's full stop",
  },
  "logs.rangeEmptyExpiredUpgrade": {
    message: "Рассмотрите {link}.",
    description:
      "Log explorers (w4/819, Render's words): sentence after logs.rangeEmptyExpired on a plan with a longer-keeping plan above it; link is a link to the plan page whose text is logs.rangeEmptyExpiredUpgradeLink",
  },
  "logs.rangeEmptyExpiredUpgradeLink": {
    message: "повышение тарифа рабочего пространства",
    description:
      "Log explorers (w4/819, Render's words): the link text inside logs.rangeEmptyExpiredUpgrade, opening the plan page",
  },
  "logs.rangeEmptyExpiredStream": {
    message: "Рассмотрите настройку {stream}.",
    description:
      "Log explorers (w6/m1100, Render's words): sentence after logs.rangeEmptyExpired when the workspace has no default log stream, on the plan that keeps logs longest; stream is a link to the log streams docs whose text is logs.rangeEmptyExpiredStreamLink",
  },
  "logs.rangeEmptyExpiredStreamOrUpgrade": {
    message: "Рассмотрите настройку {stream} или {upgrade}.",
    description:
      "Log explorers (w6/m1100, Render's words): sentence after logs.rangeEmptyExpired when the workspace has no default log stream, below the plan that keeps logs longest; stream is a link to the log streams docs whose text is logs.rangeEmptyExpiredStreamLink, upgrade a link to the plan page whose text is logs.rangeEmptyExpiredUpgradeLink",
  },
  "logs.rangeEmptyExpiredStreamLink": {
    message: "потока логов",
    description:
      "Log explorers (w6/m1100, Render's words): the link text inside logs.rangeEmptyExpiredStream and logs.rangeEmptyExpiredStreamOrUpgrade, opening the log streams docs",
  },
  "logs.retentionEnd": {
    message: "Больше логов нет. Более старые записи выходят за пределы {link}",
    description:
      "Log explorers (w6/m1100, Render's words): the line in place of Load older once paging back reaches the workspace plan's retention floor; link is a link to the logging docs whose text is logs.retentionEndLink",
  },
  "logs.retentionEndLink": {
    message: "срока хранения логов вашего аккаунта.",
    description:
      "Log explorers (w6/m1100, Render's words): the link text inside logs.retentionEnd, opening the logging docs; Render's link text ends with the sentence's full stop",
  },
  "logs.retentionEndStream": {
    message: "Рассмотрите настройку {link}",
    description:
      "Log explorers (w6/m1100, Render's words): sentence after logs.retentionEnd when the workspace has no default log stream; link is a link to the log streams docs whose text is logs.retentionEndStreamLink",
  },
  "logs.retentionEndStreamLink": {
    message: "потока логов.",
    description:
      "Log explorers (w6/m1100, Render's words): the link text inside logs.retentionEndStream, opening the log streams docs; Render's link text ends with the sentence's full stop",
  },
  "logs.allMatchingLoadedSingle": {
    message: "Все подходящие логи загружены",
    description:
      "Log explorers (w6/302, Render's words): the dashed row that ends a list with no older page left while a search narrows it, for a single line (Render leaves the count out)",
  },
  "logs.allMatchingLoaded_one": {
    message: "Загружены все подходящие логи: {count}",
    description:
      "Log explorers (w6/302, Render's words): the dashed row that ends a list with no older page left while a search narrows it; count is the lines loaded, at least 2 (one line reads logs.allMatchingLoadedSingle)",
  },
  "logs.allMatchingLoaded_few": {
    message: "Загружены все подходящие логи: {count}",
    description:
      "Log explorers (w6/302, Render's words): the dashed row that ends a list with no older page left while a search narrows it; count is the lines loaded, at least 2 (one line reads logs.allMatchingLoadedSingle)",
  },
  "logs.allMatchingLoaded_many": {
    message: "Загружены все подходящие логи: {count}",
    description:
      "Log explorers (w6/302, Render's words): the dashed row that ends a list with no older page left while a search narrows it; count is the lines loaded, at least 2 (one line reads logs.allMatchingLoadedSingle)",
  },
  "logs.allMatchingLoaded_other": {
    message: "Загружены все подходящие логи: {count}",
    description:
      "Log explorers (w6/302, Render's words): the dashed row that ends a list with no older page left while a search narrows it; count is the lines loaded, at least 2 (one line reads logs.allMatchingLoadedSingle)",
  },
  "logs.openInMetrics": {
    message: "Открыть в метриках",
    description:
      "Log explorers (w4/m884, Render's words): link in the Custom time range dialog of a service's, Postgres's or Key Value's Logs, opening its Metrics page on the same window in a new tab",
  },
  "logs.clearFilters": {
    message: "Сбросить фильтры",
    description:
      "Logs tab: button in the no-match state that clears the search and every filter",
  },
  "logs.observabilityViewEyebrow": {
    message: "Представление наблюдаемости",
    description:
      "Eyebrow over a project observability view's name (Render's OBSERVABILITY VIEW, w3/m505)",
  },
  "logs.applicationLogsTitle": {
    message: "Логи приложений",
    description:
      "Document title part for a project's Application Logs view page (w3/m505)",
  },
  "logs.requestLogsTitle": {
    message: "Логи запросов",
    description:
      "Document title part for a project's Request Logs view page (w3/m505)",
  },
  "logs.projectScopeEmptyTitle": {
    message: "В этом представлении пока нечего читать",
    description:
      "Project log view state: the view's scope holds no resource to read (w3/m505)",
  },
  "logs.projectScopeEmptyBody": {
    message:
      "Это представление читает сервисы, cron-задания, базы данных Postgres и экземпляры Key Value проекта, но их пока нет.",
    description:
      "Project Application Logs view with no service, cron job, Postgres or Key Value in it (w3/m505)",
  },
  "logs.projectRequestScopeEmptyBody": {
    message:
      "Логи запросов читают веб-сервисы проекта, но в этом представлении их пока нет.",
    description:
      "Project Request Logs view with no web service in it (w3/m505)",
  },
  "logs.tooManyResourcesTitle": {
    message: "Слишком много ресурсов",
    description:
      "Project log view state: the view covers more resources than one log read does (Render's Too many resources, w4/m886)",
  },
  "logs.tooManyResourcesBody": {
    message:
      "Логи могут показывать не более 100 ресурсов одновременно. Сузьте это представление фильтрами по окружению, типу ресурса или ресурсу.",
    description:
      "Body of the Too many resources state, in Render's words: the cap and the filters that narrow the view (w4/m886)",
  },
  "logs.projectEmptyTitle": {
    message: "Нет логов за этот период",
    description:
      "Project log view state: its resources logged nothing in the selected range (w3/m505)",
  },
  "logs.projectEmptyBody": {
    message:
      "Ни один ресурс этого представления ничего не записал за выбранный период.",
    description:
      "Project log view state body: no line in the range from any of its resources (w3/m505)",
  },
  "logs.missingViewWarning": {
    message: "Не удалось загрузить сохранённый поиск. Показаны все логи.",
    description:
      "Inline warning over a project log view page whose savedSearchId names no view it could load: the page shows all of the project's logs (Render's words, w2/086)",
  },
  "logs.projectNoResources": {
    message: "В этом проекте пока нет ресурсов с логами.",
    description:
      "A project log view page when the project has no resources: Render's one sentence in place of the page (w2/086)",
  },
  "logs.newView": {
    message: "Новое представление",
    description:
      "Project sidebar button that opens the TYPE menu for a new observability view (w3/m507, Render's '+ New View')",
  },
  "logs.newViewTypeHeading": {
    message: "Тип",
    description:
      "Heading of the New View menu listing view types (Render's TYPE)",
  },
  "logs.editView": {
    message: "Изменить представление",
    description:
      "Observability view header button that opens the Edit view modal (w3/m507)",
  },
  "logs.duplicateView": {
    message: "Дублировать",
    description:
      "Observability view header button that copies the view (w3/m507)",
  },
  "logs.deleteView": {
    message: "Удалить представление",
    description:
      "Accessible name of the observability view's trash button (w3/m507) and title of its confirmation, Render's `Delete view` (w2/093)",
  },
  "logs.deleteViewBody": {
    message:
      "Представление «{name}» будет удалено для всех участников проекта. Это действие нельзя отменить.",
    description:
      "Body of the delete-view confirmation, Render's sentence: views are shared by the whole project (w3/m507, w2/093); name is the view's name",
  },
  "logs.deleteViewConfirm": {
    message: "Удалить",
    description:
      "Confirm button of the delete-view confirmation, Render's plain `Delete` (w2/093)",
  },
  "logs.deleteViewFailed": {
    message: "При удалении этого представления что-то пошло не так.",
    description:
      "Inline error in the delete-view confirmation when deleting failed without a server reason (Render's words, w2/086)",
  },
  "logs.duplicateViewFailed": {
    message: "Не удалось дублировать это представление. Повторить?",
    description:
      "Toast when duplicating an observability view failed without a server reason, Render's sentence (w2/098)",
  },
  "logs.editViewTitle": {
    message: "Изменить представление",
    description: "Title of Render's Edit view modal (w3/m507)",
  },
  "logs.newViewTitle": {
    message: "Новое представление",
    description: "Title of the view modal when New View opened it (w3/m507)",
  },
  "logs.viewNameLabel": {
    message: "Название",
    description: "Label of the view name field in the Edit view modal",
  },
  "logs.viewNameRequired": {
    message: "Укажите название представления.",
    description: "Inline refusal of a blank view name",
  },
  "logs.viewFiltersLabel": {
    message: "Фильтры",
    description: "Heading of the filter rows in the Edit view modal",
  },
  "logs.viewAddFilter": {
    message: "Добавить фильтр",
    description: "Accessible name of the Edit view modal's add (+) button",
  },
  "logs.viewNoFilters": {
    message: "Без фильтров. Показаны все логи.",
    description:
      "Edit view modal of a log view with every row removed: the view shows every log (Render's words, w2/090)",
  },
  "logs.viewFieldRequestGrouping": {
    message: "Группировка запросов",
    description:
      "Edit view field of a Service Metrics view: Total Requests' Group by, kept as display.requestGroupBy (Render's Request Grouping, w2/m854)",
  },
  "logs.viewNoFiltersMetrics": {
    message: "Без фильтров. Показаны все метрики с настройками по умолчанию.",
    description:
      "Edit view modal of a Service Metrics view with no rows: the page opens on its defaults (Render's words, w2/m854)",
  },
  "logs.viewSharedNotice": {
    message:
      "Изменение фильтров обновит представление для всех участников проекта.",
    description:
      "Render's notice under the Edit view filters: a view is shared by the whole project",
  },
  "logs.viewSaveFailed": {
    message: "Не удалось сохранить представление. Попробуйте ещё раз.",
    description:
      "Edit view modal error when saving failed without a server reason",
  },
  "logs.viewClose": {
    message: "Закрыть",
    description:
      "Edit view modal button that discards the changes (Render's Close)",
  },
  "logs.viewDone": {
    message: "Готово",
    description: "Edit view modal button that saves the view (Render's Done)",
  },
  "logs.viewFilterField": {
    message: "Поле",
    description: "Accessible name of a filter row's Field picker",
  },
  "logs.viewFilterOperator": {
    message: "Оператор",
    description: "Accessible name of a filter row's Operator picker",
  },
  "logs.viewFilterValuesFor": {
    message: "Значения для {field}",
    description:
      "Accessible name of a filter row's Values picker; field is the row's field",
  },
  "logs.viewRemoveFilter": {
    message: "Удалить фильтр {field}",
    description:
      "Accessible name of a filter row's trash button; field is the row's field",
  },
  "logs.viewOperatorIs": {
    message: "равно",
    description:
      "Filter operator IS for a single-valued field (Environment, Time Range)",
  },
  "logs.viewOperatorIsOneOf": {
    message: "одно из",
    description: "Filter operator IS for a field that takes several values",
  },
  "logs.viewOperatorIsNotOneOf": {
    message: "не одно из",
    description: "Filter operator IS_NOT",
  },
  "logs.viewOperatorContains": {
    message: "содержит",
    description: "Filter operator CONTAINS, Text Search's only operator",
  },
  "logs.viewValuesPlaceholder": {
    message: "Выбрать…",
    description:
      "Placeholder of a filter row's value picker with nothing chosen (Render's Select…, w2/086)",
  },
  "logs.viewNoResources": {
    message: "В этом проекте нет ресурсов",
    description:
      "Resource picker of a project with no resource the view can read",
  },
  "logs.viewValueSearch": {
    message: "Найдите или введите значение",
    description:
      "Placeholder of the search box in a filter's value picker fed by the project's logs (Level, Instance, Method, Status Code, Host, Path)",
  },
  "logs.viewValueAdd": {
    message: "Добавить «{value}»",
    description:
      "Picker item that adds the typed text as a filter value; value is the typed text",
  },
  "logs.viewValuesLoading": {
    message: "Чтение логов проекта…",
    description:
      "Value picker status while the project's logs are read for the field's values",
  },
  "logs.viewValuesUnavailable": {
    message:
      "Не удалось прочитать логи проекта. Введите значение, чтобы добавить его.",
    description:
      "Value picker status when the project's logs could not be read for the field's values",
  },
  "logs.viewValuesNoneSeen": {
    message:
      "В логах проекта за последние 7 дней ничего нет. Введите значение, чтобы добавить его.",
    description:
      "Value picker status when the project's logs hold no value of the field in the last 7 days",
  },
  "logs.viewFieldEnvironment": {
    message: "Окружение",
    description: "Filter field Environment in the Edit view modal",
  },
  "logs.viewUnknownEnvironment": {
    message: "Неизвестное окружение",
    description:
      "Edit view of a Service Metrics view: its Environment value when the project no longer has that environment (Render's words, w2/090)",
  },
  "logs.viewFieldResource": {
    message: "Ресурс",
    description: "Filter field Resource in the Edit view modal",
  },
  "logs.viewFieldResourceType": {
    message: "Тип ресурса",
    description: "Filter field Resource Type in the Edit view modal",
  },
  "logs.viewFieldText": {
    message: "Поиск по тексту",
    description: "Filter field Text Search in the Edit view modal",
  },
  "logs.viewFieldTimeRange": {
    message: "Диапазон времени",
    description: "Filter field Time Range in the Edit view modal",
  },
  "logs.viewResourceTypeService": {
    message: "Сервисы",
    description: "Resource Type value Services",
  },
  "logs.viewResourceTypeCronJob": {
    message: "Cron-задачи",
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
    message: "Уровень: {level}",
    description:
      "Log line level gutter (w3/m509): accessible name and hover text of the level icon leading a log row; {level} is the line's level word (info, warning, error, \u2026)",
  },
  "logs.copied": {
    message: "Логи скопированы",
    description:
      "Log explorer (w3/m509): toast after Options > Copy logs wrote the lines shown to the clipboard",
  },
  "logs.copyFailed": {
    message: "Не удалось скопировать логи",
    description:
      "Log explorer (w3/m509): toast when the clipboard refused the copied logs",
  },
  "logs.copyLogs": {
    message: "Скопировать логи",
    description:
      "Log explorer Options menu (w3/m509): item copying every line shown to the clipboard (Render's Copy logs)",
  },
  "logs.downloadLogs": {
    message: "Скачать логи",
    description:
      "Log explorer Options menu (w4/m885): item saving a deploy's or a build's logs as a .log file (Render's Download logs); also its title while the file is read",
  },
  "logs.downloadedLogs": {
    message: "Логи скачаны",
    description:
      "Log explorer Options menu (w4/m885): Download logs item's title for two seconds after the file was saved (Render's Downloaded logs)",
  },
  "logs.downloadEmpty": {
    message: "Нет логов для скачивания",
    description:
      "Log explorer Options menu (w4/m885): Download logs item's title for two seconds when the deploy's or build's window held no line (Render's No logs to download)",
  },
  "logs.downloadFailedItem": {
    message: "Не удалось скачать",
    description:
      "Log explorer Options menu (w4/m885): Download logs item's title for two seconds when reading the logs failed (Render's Failed to download)",
  },
  "logs.downloadFailed": {
    message: "Не удалось скачать логи",
    description:
      "Log explorer Options menu (w4/m885): error toast when reading the logs for Download logs failed (Render's Failed to download logs)",
  },
  "logs.downloadTruncated": {
    message:
      "Скачаны первые {lines} строк. Сузьте период, чтобы получить остальные.",
    description:
      "Log explorer Options menu (w4/m885): warning toast when a download stopped at its line cap; {lines} is the cap, 200,000, formatted in the dashboard language (Render's Downloaded the first 200,000 lines. Narrow the time range to get the rest.)",
  },
  "logs.downloadExpired_one": {
    message: "Логи удаляются через {count} день",
    description:
      "Log explorer Options menu (w4/m885): tooltip of the disabled Download logs item when the deploy or build ended before the workspace plan's log window; {count} is the plan's days (Render's Logs expire after N days)",
  },
  "logs.downloadExpired_few": {
    message: "Логи удаляются через {count} дня",
    description:
      "Log explorer Options menu (w4/m885): tooltip of the disabled Download logs item when the deploy or build ended before the workspace plan's log window; {count} is the plan's days (Render's Logs expire after N days)",
  },
  "logs.downloadExpired_many": {
    message: "Логи удаляются через {count} дней",
    description:
      "Log explorer Options menu (w4/m885): tooltip of the disabled Download logs item when the deploy or build ended before the workspace plan's log window; {count} is the plan's days (Render's Logs expire after N days)",
  },
  "logs.downloadExpired_other": {
    message: "Логи удаляются через {count} дня",
    description:
      "Log explorer Options menu (w4/m885): tooltip of the disabled Download logs item when the deploy or build ended before the workspace plan's log window; {count} is the plan's days (Render's Logs expire after N days)",
  },
  "logs.options": {
    message: "Параметры логов",
    description:
      "Log explorer (w3/m509): accessible name and tooltip of the Options (\u2026) menu button",
  },
  "logs.orderBy": {
    message: "Порядок",
    description:
      "Log explorer Options menu (w3/m509): heading of the line order choice (Render's Order by)",
  },
  "logs.orderAscending": {
    message: "По возрастанию",
    description:
      "Log explorer Options menu (w3/m509): order choice, oldest line first and the newest at the bottom",
  },
  "logs.orderDescending": {
    message: "По убыванию",
    description:
      "Log explorer Options menu (w3/m509): order choice, newest line first at the top",
  },
  "logs.display": {
    message: "Отображение:",
    description:
      "Log explorer Options menu (w3/088): the Display submenu's label, before the chosen display in bold (Render's `Display: Expand everything`)",
  },
  "logs.displaySettings": {
    message: "Настройки отображения",
    description:
      "Log explorer Options menu (w3/088): heading of the Display choices (Render's Display settings)",
  },
  "logs.expandEverything": {
    message: "Развернуть всё",
    description:
      "Log explorer Options ▸ Display (w3/088): every log line shown whole, the default (Render's Expand everything)",
  },
  "logs.expandErrors": {
    message: "Развернуть ошибки",
    description:
      "Log explorer Options ▸ Display (w3/088): error, critical, alert and emergency lines shown whole, every other line on one line (Render's Expand errors)",
  },
  "logs.collapseEverything": {
    message: "Свернуть всё",
    description:
      "Log explorer Options ▸ Display (w3/088): every log line on one line, cut off with an ellipsis (Render's Collapse everything)",
  },
  "logs.maximize": {
    message: "Развернуть",
    description:
      "Log explorer (w3/m509): button and menu item expanding the log to fill the screen (Render's Maximize)",
  },
  "logs.minimize": {
    message: "Выйти из полноэкранного режима",
    description:
      "Log explorer (w3/m509): button and menu item restoring the maximized log to its place in the page",
  },
  "logs.maximizeHint": {
    message: "Развернуть (M)",
    description:
      "Log explorer (w3/m509): tooltip of the Maximize button, naming its M shortcut",
  },
  "logs.minimizeHint": {
    message: "Выйти из полноэкранного режима (M или Esc)",
    description:
      "Log explorer (w3/m509): tooltip of the button leaving full screen, naming the M and Escape keys that also leave it",
  },
  "logs.clearedTitle": {
    message: "Логи очищены",
    description:
      "Log explorer (w3/m509): title over a live tail whose lines the reader cleared with Shift+L",
  },
  "logs.clearedBody": {
    message: "Новые строки появятся здесь по мере поступления.",
    description:
      "Log explorer (w3/m509): body under the cleared live tail's title",
  },
  "logs.clearedRestore": {
    message: "Показать прежние строки",
    description:
      "Log explorer (w3/m509): button under a cleared live tail bringing back the lines Shift+L cleared",
  },
  "logs.clearLogs": {
    message: "Очистить логи",
    description:
      "Log explorer Options menu (w3/092): item clearing a live tail's lines, as Shift+L does (Render's Clear logs); offered only while the tail is live",
  },
};

export default ruLogs;

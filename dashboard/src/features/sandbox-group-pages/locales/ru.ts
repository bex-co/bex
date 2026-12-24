import type { TranslationEntry } from "@/i18n";

const ru: Record<string, TranslationEntry> = {
  "sandboxGroupPages.navSandboxes": {
    message: "Песочницы",
    description: "Sidebar entry and heading: a sandbox group's sandboxes",
  },
  "sandboxGroupPages.navSnapshots": {
    message: "Снимки",
    description: "Sidebar entry and heading: a sandbox group's snapshots",
  },
  "sandboxGroupPages.navImages": {
    message: "Образы",
    description:
      "Sidebar entry, heading and title: the images imported into a sandbox group, in Render's word for the page",
  },
  "sandboxGroupPages.navSettings": {
    message: "Настройки",
    description: "Sidebar entry and heading: a sandbox group's settings",
  },
  "sandboxGroupPages.navCredentials": {
    message: "Учётные данные",
    description: "Sidebar entry: a sandbox group's brokered credentials",
  },
  "sandboxGroupPages.credentialsTitle": {
    message: "Брокер учётных данных",
    description: "Heading of a sandbox group's Credentials page (Render's)",
  },
  "sandboxGroupPages.statusCreating": {
    message: "Создаётся",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusRunning": {
    message: "Выполняется",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusResuming": {
    message: "Возобновляется",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusSuspending": {
    message: "Приостанавливается",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusSuspended": {
    message: "Приостановлена",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusErrored": {
    message: "Ошибка",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusTerminated": {
    message: "Завершена",
    description: "Sandbox status",
  },
  "sandboxGroupPages.rangeLabel": {
    message: "Период времени",
    description: "Accessible name of the time range picker",
  },
  "sandboxGroupPages.rangeHour": {
    message: "Последний час",
    description: "Time range option",
  },
  "sandboxGroupPages.rangeDay": {
    message: "Последние 24 часа",
    description: "Time range option",
  },
  "sandboxGroupPages.rangeWeek": {
    message: "Последние 7 дней",
    description: "Time range option",
  },
  "sandboxGroupPages.rangeMonth": {
    message: "Последние 30 дней",
    description: "Time range option",
  },
  "sandboxGroupPages.rangeAll": {
    message: "За всё время",
    description: "Time range option",
  },
  "sandboxGroupPages.searchSandboxes": {
    message: "Поиск по имени, ID песочницы или статусу",
    description: "Placeholder of the Sandboxes search",
  },
  "sandboxGroupPages.searchSnapshots": {
    message: "Поиск снимков",
    description: "Placeholder of the Snapshots search",
  },
  "sandboxGroupPages.searchImages": {
    message: "Поиск образов",
    description: "Placeholder of the Custom images search",
  },
  "sandboxGroupPages.pauseLive": {
    message: "Приостановить обновление в реальном времени",
    description: "Button that stops the list refreshing",
  },
  "sandboxGroupPages.resumeLive": {
    message: "Возобновить обновление в реальном времени",
    description: "Button that restarts the list refreshing",
  },
  "sandboxGroupPages.showHideColumns": {
    message: "Показать или скрыть столбцы",
    description: "Accessible name of the columns menu",
  },
  "sandboxGroupPages.summaryTotal": {
    message: "Всего",
    description: "Summary: runs that ended in the time range",
  },
  "sandboxGroupPages.summaryErrored": {
    message: "С ошибкой",
    description: "Summary: share of runs that ended in an error",
  },
  "sandboxGroupPages.summaryErroredTip": {
    message: "Доля песочниц за выбранный период, завершившихся с ошибкой.",
    description: "Tooltip of the Errored summary",
  },
  "sandboxGroupPages.summaryRunning": {
    message: "Выполняются",
    description: "Summary: sandboxes active now",
  },
  "sandboxGroupPages.summaryRunningTip": {
    message:
      "Песочницы, которые сейчас создаются, выполняются, возобновляются или приостанавливаются, независимо от периода. Они учитываются в лимите параллельных песочниц.",
    description: "Tooltip of the Running summary",
  },
  "sandboxGroupPages.loadRunsError": {
    message: "Не удалось загрузить запуски песочниц",
    description: "The run chart failed to load",
  },
  "sandboxGroupPages.runsChartLabel": {
    message:
      "Завершённые запуски песочниц: успешно — {succeeded}, с ошибкой — {errored}",
    description: "Accessible name of the run chart",
  },
  "sandboxGroupPages.runsSucceeded": {
    message: "Успешно",
    description: "Chart legend: runs that ended without an error",
  },
  "sandboxGroupPages.runsErrored": {
    message: "С ошибкой",
    description: "Chart legend: runs that ended in an error",
  },
  "sandboxGroupPages.selectedCount_one": {
    message: "Выбрана {count} песочница",
    description: "How many rows are selected",
  },
  "sandboxGroupPages.selectedCount_few": {
    message: "Выбрано {count} песочницы",
    description: "How many rows are selected",
  },
  "sandboxGroupPages.selectedCount_many": {
    message: "Выбрано {count} песочниц",
    description: "How many rows are selected",
  },
  "sandboxGroupPages.selectedCount_other": {
    message: "Выбрано {count} песочницы",
    description: "How many rows are selected",
  },
  "sandboxGroupPages.suspendSelected": {
    message: "Приостановить",
    description: "Button: suspend the selected sandboxes that are running",
  },
  "sandboxGroupPages.suspendTitle_one": {
    message: "Приостановить {count} песочницу",
    description:
      "Suspend confirmation title, and the label of its confirm button",
  },
  "sandboxGroupPages.suspendTitle_few": {
    message: "Приостановить {count} песочницы",
    description:
      "Suspend confirmation title, and the label of its confirm button",
  },
  "sandboxGroupPages.suspendTitle_many": {
    message: "Приостановить {count} песочниц",
    description:
      "Suspend confirmation title, and the label of its confirm button",
  },
  "sandboxGroupPages.suspendTitle_other": {
    message: "Приостановить {count} песочницы",
    description:
      "Suspend confirmation title, and the label of its confirm button",
  },
  "sandboxGroupPages.suspendDescriptionNamed": {
    message:
      "Приостановить {name}? Запущенные команды и оболочки будут отключены. Файлы каждой песочницы сохраняются, а запущенные в ней команды завершаются; следующее подключение возобновит её работу.",
    description:
      "Suspend confirmation body for one sandbox; {name} is its name or id, in bold. bex keeps a suspended sandbox's files only, so never say its state, memory or processes are kept",
  },
  "sandboxGroupPages.suspendDescription_one": {
    message:
      "Приостановить {count} песочницу? Запущенные команды и оболочки будут отключены. Файлы каждой песочницы сохраняются, а запущенные в ней команды завершаются; следующее подключение возобновит её работу.",
    description:
      "Suspend confirmation body for several sandboxes, above a list of them. bex keeps a suspended sandbox's files only, so never say its state, memory or processes are kept",
  },
  "sandboxGroupPages.suspendDescription_few": {
    message:
      "Приостановить {count} песочницы? Запущенные команды и оболочки будут отключены. Файлы каждой песочницы сохраняются, а запущенные в ней команды завершаются; следующее подключение возобновит её работу.",
    description:
      "Suspend confirmation body for several sandboxes, above a list of them. bex keeps a suspended sandbox's files only, so never say its state, memory or processes are kept",
  },
  "sandboxGroupPages.suspendDescription_many": {
    message:
      "Приостановить {count} песочниц? Запущенные команды и оболочки будут отключены. Файлы каждой песочницы сохраняются, а запущенные в ней команды завершаются; следующее подключение возобновит её работу.",
    description:
      "Suspend confirmation body for several sandboxes, above a list of them. bex keeps a suspended sandbox's files only, so never say its state, memory or processes are kept",
  },
  "sandboxGroupPages.suspendDescription_other": {
    message:
      "Приостановить {count} песочницы? Запущенные команды и оболочки будут отключены. Файлы каждой песочницы сохраняются, а запущенные в ней команды завершаются; следующее подключение возобновит её работу.",
    description:
      "Suspend confirmation body for several sandboxes, above a list of them. bex keeps a suspended sandbox's files only, so never say its state, memory or processes are kept",
  },
  "sandboxGroupPages.suspendRequested_one": {
    message: "Запрошена приостановка {count} песочницы.",
    description: "Toast: bex-api accepted this many suspensions",
  },
  "sandboxGroupPages.suspendRequested_few": {
    message: "Запрошена приостановка {count} песочниц.",
    description: "Toast: bex-api accepted this many suspensions",
  },
  "sandboxGroupPages.suspendRequested_many": {
    message: "Запрошена приостановка {count} песочниц.",
    description: "Toast: bex-api accepted this many suspensions",
  },
  "sandboxGroupPages.suspendRequested_other": {
    message: "Запрошена приостановка {count} песочницы.",
    description: "Toast: bex-api accepted this many suspensions",
  },
  "sandboxGroupPages.suspendFailed_one": {
    message: "Не удалось приостановить {count} песочницу. {reason}",
    description:
      "Error in the suspend confirmation, above the sandboxes that stay in it; {reason} is bex-api's refusal or the fallback sentence",
  },
  "sandboxGroupPages.suspendFailed_few": {
    message: "Не удалось приостановить {count} песочницы. {reason}",
    description:
      "Error in the suspend confirmation, above the sandboxes that stay in it; {reason} is bex-api's refusal or the fallback sentence",
  },
  "sandboxGroupPages.suspendFailed_many": {
    message: "Не удалось приостановить {count} песочниц. {reason}",
    description:
      "Error in the suspend confirmation, above the sandboxes that stay in it; {reason} is bex-api's refusal or the fallback sentence",
  },
  "sandboxGroupPages.suspendFailed_other": {
    message: "Не удалось приостановить {count} песочницы. {reason}",
    description:
      "Error in the suspend confirmation, above the sandboxes that stay in it; {reason} is bex-api's refusal or the fallback sentence",
  },
  "sandboxGroupPages.suspendErrorFallback": {
    message:
      "Не удалось приостановить песочницу. Повторите попытку чуть позже.",
    description: "The {reason} of a failed suspension when bex-api gave none",
  },
  "sandboxGroupPages.sandboxNameWithId": {
    message: "{name} ({id})",
    description: "A sandbox in a list: its name, then its id",
  },
  "sandboxGroupPages.terminateSelected": {
    message: "Завершить",
    description: "Button: terminate the selected sandboxes",
  },
  "sandboxGroupPages.terminateTitle_one": {
    message: "Завершить {count} песочницу?",
    description: "Terminate confirmation title",
  },
  "sandboxGroupPages.terminateTitle_few": {
    message: "Завершить {count} песочницы?",
    description: "Terminate confirmation title",
  },
  "sandboxGroupPages.terminateTitle_many": {
    message: "Завершить {count} песочниц?",
    description: "Terminate confirmation title",
  },
  "sandboxGroupPages.terminateTitle_other": {
    message: "Завершить {count} песочницы?",
    description: "Terminate confirmation title",
  },
  "sandboxGroupPages.terminateDescription_one": {
    message:
      "{count} песочница будет остановлена, и всё, что в ней не сохранено в снимке, будет потеряно.",
    description: "Terminate confirmation body",
  },
  "sandboxGroupPages.terminateDescription_few": {
    message:
      "{count} песочницы будут остановлены, и всё, что в них не сохранено в снимке, будет потеряно.",
    description: "Terminate confirmation body",
  },
  "sandboxGroupPages.terminateDescription_many": {
    message:
      "{count} песочниц будут остановлены, и всё, что в них не сохранено в снимке, будет потеряно.",
    description: "Terminate confirmation body",
  },
  "sandboxGroupPages.terminateDescription_other": {
    message:
      "{count} песочницы будут остановлены, и всё, что в них не сохранено в снимке, будет потеряно.",
    description: "Terminate confirmation body",
  },
  "sandboxGroupPages.terminateConfirm": {
    message: "Завершить",
    description: "Terminate confirmation button",
  },
  "sandboxGroupPages.terminateFailed_one": {
    message: "Не удалось завершить {count} песочницу. Попробуйте ещё раз.",
    description: "Toast: a terminate failed",
  },
  "sandboxGroupPages.terminateFailed_few": {
    message: "Не удалось завершить {count} песочницы. Попробуйте ещё раз.",
    description: "Toast: terminates failed",
  },
  "sandboxGroupPages.terminateFailed_many": {
    message: "Не удалось завершить {count} песочниц. Попробуйте ещё раз.",
    description: "Toast: terminates failed",
  },
  "sandboxGroupPages.terminateFailed_other": {
    message: "Не удалось завершить {count} песочницы. Попробуйте ещё раз.",
    description: "Toast: terminates failed",
  },
  "sandboxGroupPages.terminateStarted_one": {
    message: "Завершается {count} песочница",
    description: "Toast: a terminate was accepted",
  },
  "sandboxGroupPages.terminateStarted_few": {
    message: "Завершаются {count} песочницы",
    description: "Toast: terminates were accepted",
  },
  "sandboxGroupPages.terminateStarted_many": {
    message: "Завершается {count} песочниц",
    description: "Toast: terminates were accepted",
  },
  "sandboxGroupPages.terminateStarted_other": {
    message: "Завершаются {count} песочницы",
    description: "Toast: terminates were accepted",
  },
  "sandboxGroupPages.suspendSandbox": {
    message: "Приостановить песочницу",
    description: "Menu item of a sandbox's row and of its drawer",
  },
  "sandboxGroupPages.terminateSandbox": {
    message: "Завершить песочницу",
    description: "Menu item of a sandbox's row and of its drawer",
  },
  "sandboxGroupPages.sandboxActions": {
    message: "Действия с песочницей",
    description:
      "Accessible name of the menu of a sandbox's row and of its drawer",
  },
  "sandboxGroupPages.loadSandboxError": {
    message: "Не удалось загрузить песочницу",
    description: "A sandbox's drawer failed to load",
  },
  "sandboxGroupPages.loadSandboxesError": {
    message: "Не удалось загрузить песочницы",
    description: "The list failed to load",
  },
  "sandboxGroupPages.noMatchingSandboxes": {
    message: "Нет подходящих песочниц",
    description: "Empty state with filters",
  },
  "sandboxGroupPages.noMatchingSandboxesHelp": {
    message: "Попробуйте другой запрос или расширьте период.",
    description: "Empty state with filters",
  },
  "sandboxGroupPages.clearFilters": {
    message: "Сбросить фильтры",
    description: "Button: reset the search and time range",
  },
  "sandboxGroupPages.firstSandboxTitle": {
    message: "Создайте первую песочницу",
    description: "Empty state title of the Sandboxes page",
  },
  "sandboxGroupPages.firstSandboxDescription": {
    message:
      "Запустите песочницу из CLI или настройте код, чтобы создавать песочницы программно с помощью SDK для TypeScript и Python.",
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
    message: "Установите или обновите CLI до последней версии",
    description: "Starter step",
  },
  "sandboxGroupPages.starterHomebrew": {
    message: "Homebrew",
    description: "Install method",
  },
  "sandboxGroupPages.starterDirect": {
    message: "Прямая загрузка",
    description: "Install method",
  },
  "sandboxGroupPages.starterLogin": {
    message: "Войдите и выберите это рабочее пространство",
    description: "Starter step",
  },
  "sandboxGroupPages.starterCreateSandbox": {
    message: "Создайте песочницу с настройками по умолчанию",
    description: "Starter step",
  },
  "sandboxGroupPages.starterApiKey": {
    message: "Задайте API-ключ",
    description: "Starter step",
  },
  "sandboxGroupPages.starterApiKeyHelp": {
    message:
      "Выполните это в терминале, из которого будете запускать код. SDK читает ключ из переменной окружения RENDER_API_KEY. Замените значение-заглушку на API-ключ bex.",
    description: "Starter step help",
  },
  "sandboxGroupPages.starterInstallSdk": {
    message: "Настройте проект и установите SDK",
    description: "Starter step",
  },
  "sandboxGroupPages.starterPythonNeeds": {
    message:
      "Нужен Python 3.10 или новее. -U обновляет старую версию SDK; версии 1.4.0 и ниже не поддерживают песочницы.",
    description: "Starter step help",
  },
  "sandboxGroupPages.starterNodeNeeds": {
    message:
      "Нужен Node.js 18 или новее. @latest также обновляет уже установленную старую версию SDK.",
    description: "Starter step help",
  },
  "sandboxGroupPages.starterFirstSandboxFile": {
    message: "Инициализируйте первую песочницу",
    description: "Starter step",
  },
  "sandboxGroupPages.starterRun": {
    message: "Запустите код локально",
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
  "sandboxGroupPages.colSandbox": {
    message: "Песочница",
    description: "Column",
  },
  "sandboxGroupPages.colStatus": { message: "Статус", description: "Column" },
  "sandboxGroupPages.colCreated": { message: "Создана", description: "Column" },
  "sandboxGroupPages.colDuration": {
    message: "Длительность",
    description: "Column",
  },
  "sandboxGroupPages.colPlan": { message: "Тариф", description: "Column" },
  "sandboxGroupPages.colSource": {
    message: "Источник запуска",
    description: "Column: the image or snapshot a sandbox started from",
  },
  "sandboxGroupPages.colActions": {
    message: "Действия",
    description: "Screen-reader name of the column that holds each row's menu",
  },
  "sandboxGroupPages.selectAll": {
    message: "Выбрать все песочницы на этой странице",
    description: "Accessible name of the select-all checkbox",
  },
  "sandboxGroupPages.selectSandbox": {
    message: "Выбрать {name}",
    description: "Accessible name of a row's checkbox",
  },
  "sandboxGroupPages.baseImage": {
    message: "Базовый образ",
    description: "A sandbox started from the default image",
  },
  "sandboxGroupPages.importedImage": {
    message: "Импортированный образ",
    description: "A sandbox started from an imported image",
  },
  "sandboxGroupPages.previousPage": {
    message: "Назад",
    description: "Paging button",
  },
  "sandboxGroupPages.nextPage": {
    message: "Далее",
    description: "Paging button",
  },
  "sandboxGroupPages.switchedToRunning": {
    message:
      "Выбранная песочница остановилась. Открыта другая, работающая песочница.",
    description: "Toast when the open sandbox stops",
  },
  "sandboxGroupPages.copied": {
    message: "Скопировано",
    description: "Copy toast",
  },
  "sandboxGroupPages.copyError": {
    message: "Не удалось скопировать",
    description: "Copy failed toast",
  },
  "sandboxGroupPages.copySandboxId": {
    message: "Копировать ID песочницы",
    description: "Copy button",
  },
  "sandboxGroupPages.copySnapshotId": {
    message: "Копировать ID снимка",
    description: "Copy button",
  },
  "sandboxGroupPages.tabEvents": {
    message: "События",
    description: "Drawer tab",
  },
  "sandboxGroupPages.tabSnapshots": {
    message: "Снимки",
    description: "Drawer tab",
  },
  "sandboxGroupPages.tabDetails": {
    message: "Сведения",
    description: "Drawer tab and section",
  },
  "sandboxGroupPages.tabLogs": {
    message: "Логи",
    description: "Drawer tab: the sandbox's command output (w1/m757)",
  },
  "sandboxGroupPages.tabShell": {
    message: "Оболочка",
    description: "Drawer tab: a web shell in the sandbox (w8-routine/m991)",
  },
  "sandboxGroupPages.shellConnecting": {
    message: "Подключение…",
    description: "Shell status while it connects, Render's words",
  },
  "sandboxGroupPages.shellConnected": {
    message: "Подключено",
    description: "Shell status when the shell is live",
  },
  "sandboxGroupPages.shellExited": {
    message: "Оболочка завершилась.",
    description: "Shell status when the shell exited, Render's words",
  },
  "sandboxGroupPages.shellDisconnected": {
    message: "Оболочка отключилась.",
    description:
      "Shell status when the server ended the shell for a stated reason, Render's words",
  },
  "sandboxGroupPages.shellCouldNotStart": {
    message: "Не удалось запустить оболочку.",
    description:
      "Shell status when it failed to start or connect, Render's words",
  },
  "sandboxGroupPages.shellCouldNotStartRetry": {
    message: "Не удалось запустить оболочку. Повторите попытку чуть позже.",
    description:
      "Shell error when it could not start for a reason it does not name, Render's words",
  },
  "sandboxGroupPages.shellStartNew": {
    message: "Запустить новую оболочку",
    description:
      "Button that opens a new shell after one ended, Render's words",
  },
  "sandboxGroupPages.shellEndRevoked": {
    message: "Ваш доступ к этой песочнице прекращён.",
    description:
      "Shell end reason: the caller lost access to the sandbox (deliberately unspecific)",
  },
  "sandboxGroupPages.shellEndStopped": {
    message:
      "Песочница перестала работать. Запустите новую оболочку, чтобы возобновить её.",
    description:
      "Shell end reason: the sandbox stopped running (suspended or ended) under the shell",
  },
  "sandboxGroupPages.shellEndTimeout": {
    message:
      "Оболочка достигла ограничения по времени. Запустите новую оболочку, чтобы продолжить работу.",
    description: "Shell end reason: it reached its time limit",
  },
  "sandboxGroupPages.shellEndUnverified": {
    message:
      "Не удалось повторно проверить ваш доступ, поэтому оболочка закрылась. Запустите новую оболочку, чтобы повторить попытку.",
    description:
      "Shell end reason: the periodic access check could not complete",
  },
  "sandboxGroupPages.shellLimited": {
    message: "Доступ к оболочке ограничен",
    description: "Title when the caller may not open a shell, Render's words",
  },
  "sandboxGroupPages.shellProtected": {
    message: "Защищённое окружение",
    description:
      "Title when a protected environment's rule refuses the shell, Render's words",
  },
  "sandboxGroupPages.shellForbidden": {
    message: "У вас нет прав открывать оболочку в этой песочнице.",
    description:
      "Why the caller may not open a shell in the sandbox, Render's words",
  },
  "sandboxGroupPages.shellSuspended": {
    message: "Эта песочница приостановлена",
    description:
      "Shell tab of a suspended sandbox before the person resumes it, Render's words",
  },
  "sandboxGroupPages.shellResumeAndOpen": {
    message: "Возобновить и открыть оболочку",
    description:
      "Button that resumes a suspended sandbox and opens its shell, Render's words",
  },
  "sandboxGroupPages.shellUnavailable": {
    message:
      "Оболочка в браузере не включена на этой платформе. Подключитесь по SSH.",
    description:
      "Shell error when the browser shell is not configured on the platform",
  },
  "sandboxGroupPages.shellStillResuming": {
    message: "Песочница ещё возобновляется. Повторите попытку чуть позже.",
    description:
      "Shell error when the sandbox did not finish resuming yet, Render's words",
  },
  "sandboxGroupPages.shellGroupLimit": {
    message:
      "Эта группа достигла ограничения в {limit} работающих песочниц. Остановите одну и повторите попытку.",
    description:
      "Shell error when the sandbox's group is at its concurrency limit; {limit} is the limit, Render's words",
  },
  "sandboxGroupPages.shellGroupLimitNoCount": {
    message:
      "Эта группа достигла ограничения работающих песочниц. Остановите одну и повторите попытку.",
    description:
      "Shell error when the sandbox's group is at its concurrency limit and the limit is unknown, Render's words",
  },
  "sandboxGroupPages.shellSandboxEnded": {
    message: "Песочница завершена, поэтому оболочку запустить нельзя.",
    description: "Shell error when the sandbox has ended, Render's words",
  },
  "sandboxGroupPages.shellNotAvailable": {
    message:
      "Для этой песочницы нет доступной оболочки. Возможно, она завершена.",
    description: "Shell error when the sandbox is not found, Render's words",
  },
  "sandboxGroupPages.viewInLogs": {
    message: "Открыть в логах",
    description:
      "Execution event action: open the Logs tab on the command's run, Render's words",
  },
  "sandboxGroupPages.eventFullCommand": {
    message: "Полная команда",
    description:
      "Execution event's code block title: a command's full command, Render's words (w1/225)",
  },
  "sandboxGroupPages.eventPath": {
    message: "Путь",
    description:
      "Execution event's code block title: a file transfer's path, Render's words (w1/225)",
  },
  "sandboxGroupPages.copyFullCommand": {
    message: "Копировать полную команду",
    description: "Copy button in a command's code block, Render's words",
  },
  "sandboxGroupPages.copyPath": {
    message: "Копировать путь",
    description: "Copy button in a file transfer's code block, Render's words",
  },
  "sandboxGroupPages.eventExitCode": {
    message: "Код выхода",
    description:
      "Execution event card row label: the command's exit code, Render's words",
  },
  "sandboxGroupPages.eventExecutionId": {
    message: "ID выполнения",
    description:
      "Execution event card row label: the execution's id, Render's words",
  },
  "sandboxGroupPages.copyExecutionId": {
    message: "Копировать ID выполнения",
    description: "Copy button beside an execution's id, Render's words",
  },
  "sandboxGroupPages.showMore": {
    message: "Показать больше",
    description: "Code block: show a long command whole, Render's words",
  },
  "sandboxGroupPages.showLess": {
    message: "Показать меньше",
    description: "Code block: cut a long command back, Render's words",
  },
  "sandboxGroupPages.logsEmptyTitle": {
    message: "Нет логов для показа",
    description: "Sandbox Logs tab: empty-state title, Render's",
  },
  "sandboxGroupPages.logsEmptyBody": {
    message: "В выбранном периоде логи не найдены.",
    description:
      "Sandbox Logs tab: empty-state body for a range that has ended, Render's",
  },
  "sandboxGroupPages.logsLoading": {
    message: "Загрузка логов…",
    description: "Sandbox Logs tab: loading status",
  },
  "sandboxGroupPages.logsRangeLabel": {
    message: "Период времени",
    description: "Sandbox Logs tab: accessible label of the time range picker",
  },
  "sandboxGroupPages.tabVersions": {
    message: "Версии",
    description: "Image drawer tab",
  },
  "sandboxGroupPages.sandboxGoneTitle": {
    message: "Песочница не найдена",
    description: "A sandbox that does not exist here",
  },
  "sandboxGroupPages.sandboxGoneDescription": {
    message: "Песочница {id} недоступна вам в этой группе.",
    description: "A sandbox that does not exist here",
  },
  "sandboxGroupPages.loadingEvents": {
    message: "Загрузка событий",
    description: "Events tab loading",
  },
  "sandboxGroupPages.loadEventsError": {
    message: "Не удалось загрузить события. Попробуйте ещё раз чуть позже.",
    description: "Events tab error",
  },
  "sandboxGroupPages.noEvents": {
    message: "Событий пока нет.",
    description: "Events tab empty",
  },
  "sandboxGroupPages.loadEarlierEvents": {
    message: "Загрузить более ранние события",
    description: "Button: the next page of events",
  },
  "sandboxGroupPages.loadingEarlierEvents": {
    message: "Загрузка более ранних событий",
    description: "Loading the next page of events",
  },
  "sandboxGroupPages.eventCreated": {
    message: "Создана",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventReady": {
    message: "Готова",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventSuspending": {
    message: "Приостанавливается",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventSuspended": {
    message: "Приостановлена",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventResuming": {
    message: "Возобновляется",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventTerminated": {
    message: "Завершена",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventErrored": {
    message: "Ошибка",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventFileTransfer": {
    message: "Передача файлов ({operation})",
    description: "An execution event that moved a file",
  },
  "sandboxGroupPages.eventSource": {
    message: "Источник",
    description: "Creation source in a sandbox lifecycle event",
  },
  "sandboxGroupPages.eventApiKey": {
    message: "Ключ API",
    description: "API key identifier in a sandbox lifecycle event",
  },
  "sandboxGroupPages.eventSnapshotId": {
    message: "ID снимка",
    description: "Snapshot identifier in the sandbox Events drawer",
  },
  "sandboxGroupPages.eventResumed": {
    message: "Возобновлён",
    description: "Lifecycle event: a resumed sandbox is running",
  },
  "sandboxGroupPages.eventRan": {
    message: "Выполнена команда",
    description: "Event label followed by the command it ran",
  },
  "sandboxGroupPages.eventSnapshot": {
    message: "Снимок",
    description: "A snapshot event",
  },
  "sandboxGroupPages.viewSnapshot": {
    message: "Открыть снимок",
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
    message: "Панель",
    description: "Source: the dashboard",
  },
  "sandboxGroupPages.triggerIdleTimeout": {
    message: "Тайм-аут простоя",
    description: "Trigger: the idle timeout",
  },
  "sandboxGroupPages.triggerSystem": {
    message: "bex",
    description: "Trigger: the platform itself",
  },
  "sandboxGroupPages.triggerConnection": {
    message: "Новая команда или передача файлов",
    description:
      "Trigger: a resume a command, a file transfer or a URL request started",
  },
  "sandboxGroupPages.triggerManual": {
    message: "Вручную",
    description: "Trigger: a transition a caller asked for",
  },
  "sandboxGroupPages.triggerGroupSuspended": {
    message: "Группа песочниц приостановлена",
    description: "Trigger and suspend line: the sandbox's group was suspended",
  },
  "sandboxGroupPages.triggerWorkspaceSuspended": {
    message: "Рабочее пространство приостановлено",
    description: "Trigger and suspend line: the workspace was suspended",
  },
  "sandboxGroupPages.sourceSsh": {
    message: "SSH",
    description: "Source: an SSH session",
  },
  "sandboxGroupPages.eventBy": {
    message: "Кем",
    description:
      "Lifecycle event row: who made the transition, or the surface it came through",
  },
  "sandboxGroupPages.eventVia": {
    message: "через {source}",
    description:
      "After a person in a lifecycle event: the surface the request came through, e.g. via CLI",
  },
  "sandboxGroupPages.suspendCauseIdleTimeout": {
    message: "Достигнут настроенный тайм-аут простоя ({timeout})",
    description: "Why a sandbox is suspended: its idle timeout, e.g. 5m",
  },
  "sandboxGroupPages.suspendCauseIdleTimeoutBare": {
    message: "Достигнут настроенный тайм-аут простоя",
    description:
      "Why a sandbox is suspended: its idle timeout, with no value to show",
  },
  "sandboxGroupPages.suspendCauseSystem": {
    message: "Приостановлена bex",
    description: "Why a sandbox is suspended: the platform suspended it",
  },
  "sandboxGroupPages.suspendCauseWhoVia": {
    message: "{who} через {source}",
    description:
      "Why a sandbox is suspended: a person asked through a surface, e.g. ada@example.com via CLI",
  },
  "sandboxGroupPages.suspendCauseRequestedBy": {
    message: "Запрошено {who}",
    description:
      "Why a sandbox is suspended: a person asked, through no known surface",
  },
  "sandboxGroupPages.suspendCauseRequestedVia": {
    message: "Запрошено через {source}",
    description:
      "Why a sandbox is suspended: a request through a surface, by no one shown",
  },
  "sandboxGroupPages.suspendCauseUnavailable": {
    message: "Подробности недоступны",
    description:
      "A suspended sandbox's status tooltip when its events could not be read",
  },
  "sandboxGroupPages.suspendCauseNone": {
    message: "Причина не записана",
    description: "A suspended sandbox's status tooltip when no event says why",
  },
  "sandboxGroupPages.loading": {
    message: "Загрузка",
    description: "Loading text",
  },
  "sandboxGroupPages.loadSnapshotsError": {
    message: "Не удалось загрузить снимки",
    description: "Snapshots failed to load",
  },
  "sandboxGroupPages.noSnapshotsRunning": {
    message:
      "У этой песочницы пока нет снимков. Создайте снимок с помощью CLI или SDK.",
    description: "Snapshots tab of a running sandbox",
  },
  "sandboxGroupPages.noSnapshotsEnded": {
    message: "Снимки этой песочницы не создавались.",
    description: "Snapshots tab of an ended sandbox",
  },
  "sandboxGroupPages.detailSandboxId": {
    message: "ID песочницы",
    description: "Detail label",
  },
  "sandboxGroupPages.detailGroup": {
    message: "Группа",
    description: "Detail label",
  },
  "sandboxGroupPages.detailPlan": {
    message: "Тариф",
    description: "Detail label",
  },
  "sandboxGroupPages.planSize": {
    message: "{plan} ({cpus} CPU, {memory} ГБ памяти)",
    description: "A plan with its size",
  },
  "sandboxGroupPages.detailCreated": {
    message: "Создана",
    description: "Detail label",
  },
  "sandboxGroupPages.detailEnded": {
    message: "Завершена",
    description: "Detail label",
  },
  "sandboxGroupPages.detailCost": {
    message: "Стоимость",
    description:
      "Detail label: what the bill charges the sandbox so far, in USD (Render's drawer's Cost)",
  },
  "sandboxGroupPages.detailDuration": {
    message: "Длительность",
    description: "Detail label",
  },
  "sandboxGroupPages.detailTimeout": {
    message: "Тайм-аут",
    description: "Detail label",
  },
  "sandboxGroupPages.detailIdleTimeout": {
    message: "Тайм-аут простоя",
    description: "Detail label",
  },
  "sandboxGroupPages.off": {
    message: "Выкл.",
    description: "A timeout that is off",
  },
  "sandboxGroupPages.detailNetwork": {
    message: "Сеть",
    description: "Detail label",
  },
  "sandboxGroupPages.networkAllowAll": {
    message: "Разрешить всё",
    description: "Network policy",
  },
  "sandboxGroupPages.networkDenyAll": {
    message: "Запретить всё",
    description: "Network policy",
  },
  "sandboxGroupPages.networkAllowList": {
    message: "Список разрешённых",
    description: "Network policy",
  },
  "sandboxGroupPages.detailSource": {
    message: "Источник запуска",
    description: "Detail label",
  },
  "sandboxGroupPages.goToSnapshot": {
    message: "Перейти к снимку",
    description: "Link to the snapshot a sandbox started from",
  },
  "sandboxGroupPages.goToImage": {
    message: "Перейти к образу",
    description: "Link to the image a sandbox started from",
  },
  "sandboxGroupPages.detailTrigger": {
    message: "Триггер",
    description: "Detail label: what started the sandbox",
  },
  "sandboxGroupPages.detailUser": {
    message: "Пользователь",
    description: "Detail label: who started the sandbox",
  },
  "sandboxGroupPages.detailError": {
    message: "Ошибка",
    description: "Detail label",
  },
  "sandboxGroupPages.errorUnknown": {
    message:
      "bex не удалось определить, почему в этой песочнице произошла ошибка. Попробуйте ещё раз или {support}, указав ID песочницы.",
    description: "An errored sandbox with no known reason",
  },
  "sandboxGroupPages.snapshotCapturing": {
    message: "Создаётся",
    description: "Snapshot status",
  },
  "sandboxGroupPages.snapshotAvailable": {
    message: "Доступен",
    description: "Snapshot status",
  },
  "sandboxGroupPages.snapshotFailed": {
    message: "Сбой",
    description: "Snapshot status",
  },
  "sandboxGroupPages.snapshotFailureInternal": {
    message: "Создание снимка прервано внутренней ошибкой.",
    description: "Snapshot failure",
  },
  "sandboxGroupPages.snapshotFailureTimeout": {
    message: "Время создания снимка истекло.",
    description: "Snapshot failure",
  },
  "sandboxGroupPages.snapshotFailureSourceTerminated": {
    message: "Исходная песочница была завершена до окончания создания снимка.",
    description: "Snapshot failure",
  },
  "sandboxGroupPages.snapshotFailureSourceErrored": {
    message:
      "В исходной песочнице произошла ошибка до окончания создания снимка.",
    description: "Snapshot failure",
  },
  "sandboxGroupPages.snapshotFailedHelp": {
    message:
      "Чтобы повторить попытку, создайте новый снимок. Из этого снимка нельзя запускать новые песочницы.",
    description: "After a snapshot failure",
  },
  "sandboxGroupPages.noMatchingSnapshots": {
    message: "Нет подходящих снимков",
    description: "Empty state with filters",
  },
  "sandboxGroupPages.firstSnapshotTitle": {
    message: "Создайте первый снимок",
    description: "Empty state title of the Snapshots page",
  },
  "sandboxGroupPages.firstSnapshotDescription": {
    message:
      "Создайте снимок, чтобы сохранить файлы песочницы. Запускайте новые песочницы с того же состояния, не настраивая всё заново.",
    description: "Empty state body of the Snapshots page",
  },
  "sandboxGroupPages.firstSnapshotNeedsRunning": {
    message: "Чтобы создать снимок, нужна работающая песочница.",
    description: "Empty state note",
  },
  "sandboxGroupPages.starterSnapshotSandbox": {
    message: "Создайте снимок работающей песочницы",
    description: "Starter step",
  },
  "sandboxGroupPages.starterStartFromSnapshot": {
    message: "Создайте песочницы из снимка",
    description: "Starter step",
  },
  "sandboxGroupPages.starterSnapshotCode": {
    message: "Настройте код",
    description: "Starter step",
  },
  "sandboxGroupPages.colSnapshot": { message: "Снимок", description: "Column" },
  "sandboxGroupPages.colSourceSandbox": {
    message: "Исходная песочница",
    description: "Column and detail label",
  },
  "sandboxGroupPages.colSize": {
    message: "Размер",
    description: "Column and detail label",
  },
  "sandboxGroupPages.colCaptured": {
    message: "Создан",
    description: "Column and detail label",
  },
  "sandboxGroupPages.colExpires": {
    message: "Истекает",
    description: "Column and detail label",
  },
  "sandboxGroupPages.never": {
    message: "Никогда",
    description: "A snapshot that never expires",
  },
  "sandboxGroupPages.snapshotGoneTitle": {
    message: "Снимок не найден",
    description: "A snapshot that does not exist here",
  },
  "sandboxGroupPages.snapshotGoneDescription": {
    message:
      "Снимок {id} недоступен вам в этом рабочем пространстве. Возможно, он был удалён или истёк его срок хранения.",
    description: "A snapshot that does not exist here",
  },
  "sandboxGroupPages.detailType": {
    message: "Тип",
    description: "Detail label: snapshot kind",
  },
  "sandboxGroupPages.kindFilesystem": {
    message: "Файловая система",
    description: "Snapshot kind",
  },
  "sandboxGroupPages.kindRuntime": {
    message: "Среда выполнения",
    description: "Snapshot kind",
  },
  "sandboxGroupPages.detailResourceConstraint": {
    message: "Ограничение ресурсов",
    description: "Detail label: the plan a snapshot needs",
  },
  "sandboxGroupPages.detailLifecycle": {
    message: "Жизненный цикл",
    description: "Detail label",
  },
  "sandboxGroupPages.lifecycleKept": {
    message: "Хранится до удаления",
    description: "A snapshot with no time to live",
  },
  "sandboxGroupPages.lifecycleAfterUse": {
    message: "Истекает через {days} дн. после последнего использования",
    description: "A snapshot's time to live",
  },
  "sandboxGroupPages.noSandboxesFromSnapshot": {
    message: "Из этого снимка ещё не запускались песочницы.",
    description: "Snapshot drawer's sandboxes",
  },
  "sandboxGroupPages.restoreTitle": {
    message: "Запустите песочницу из этого снимка",
    description: "Snapshot drawer starter code",
  },
  "sandboxGroupPages.deleteSnapshot": {
    message: "Удалить снимок",
    description: "Button",
  },
  "sandboxGroupPages.deleteSnapshotTitle": {
    message: "Удалить снимок?",
    description: "Confirmation title",
  },
  "sandboxGroupPages.deleteSnapshotDescription": {
    message:
      "Снимок {name} будет удалён безвозвратно. Новые песочницы нельзя будет запустить из него. Песочницы, уже запущенные из него, продолжат работать.",
    description: "Confirmation body",
  },
  "sandboxGroupPages.deleteSnapshotError": {
    message: "Не удалось удалить снимок. Попробуйте ещё раз.",
    description: "Toast",
  },
  "sandboxGroupPages.snapshotDeleted": {
    message: "Снимок {name} удалён",
    description: "Toast",
  },
  "sandboxGroupPages.imageQueued": {
    message: "В очереди",
    description: "Image status",
  },
  "sandboxGroupPages.imageImporting": {
    message: "Импортируется",
    description: "Image status",
  },
  "sandboxGroupPages.imageAvailable": {
    message: "Доступен",
    description: "Image status",
  },
  "sandboxGroupPages.imageUnavailable": {
    message: "Недоступен",
    description: "Image status: no version can start a sandbox",
  },
  "sandboxGroupPages.imageFailed": {
    message: "Сбой",
    description: "Image version status",
  },
  "sandboxGroupPages.imageLatest": {
    message: "Последняя",
    description: "The newest available version of an image",
  },
  "sandboxGroupPages.imageImportingHelp": {
    message:
      "Пока импорт этой версии не завершится, песочницы запускаются из последней доступной версии.",
    description: "A version still importing",
  },
  "sandboxGroupPages.imageFailureTimeout": {
    message: "Импорт занял слишком много времени.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureRetries": {
    message: "Импорт не удался после нескольких попыток.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureCredentials": {
    message:
      "bex не удалось загрузить образ. Проверьте учётные данные реестра.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureNotFound": {
    message: "bex не удалось найти образ. Проверьте имя и тег образа.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailurePull": {
    message: "bex не удалось загрузить образ.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailurePlatform": {
    message:
      "Образ предназначен для {platform}. Песочницы поддерживают только linux/amd64.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureMissing": {
    message:
      "В образе нет {what}, без чего песочницы не запускаются. Используйте образ с оболочкой, например вариант slim или Alpine.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureConvert": {
    message:
      "bex не удалось преобразовать образ. Попробуйте импортировать его ещё раз.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureLayers": {
    message: "bex не удалось прочитать слои образа.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureStart": {
    message: "Не удалось начать импорт.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureStopped": {
    message: "Импорт остановился, не завершившись.",
    description: "Image failure",
  },
  "sandboxGroupPages.loadImagesError": {
    message: "Не удалось загрузить образы",
    description: "Images failed to load",
  },
  "sandboxGroupPages.noMatchingImages": {
    message: "Нет подходящих образов",
    description: "Empty state with a search",
  },
  "sandboxGroupPages.firstImageTitle": {
    message: "Импортируйте первый образ",
    description: "Empty state title of the Custom images page",
  },
  "sandboxGroupPages.firstImageDescription": {
    message:
      "Импортируйте образ из реестра, чтобы запускать из него песочницы. Импортируйте его с помощью CLI или SDK, а затем запускайте из него песочницы.",
    description: "Empty state body of the Custom images page",
  },
  "sandboxGroupPages.starterImportImage": {
    message: "Импортируйте образ (linux/amd64)",
    description: "Starter step",
  },
  "sandboxGroupPages.starterStartFromImage": {
    message: "Создайте песочницы из образа",
    description: "Starter step",
  },
  "sandboxGroupPages.starterImportCode": {
    message: "Импортируйте образы",
    description: "Starter step",
  },
  "sandboxGroupPages.colImage": { message: "Образ", description: "Column" },
  "sandboxGroupPages.colSourceImage": {
    message: "Источник",
    description: "Column: the registry image",
  },
  "sandboxGroupPages.colLatestAvailable": {
    message: "Последняя доступная",
    description: "Column: the newest available version's digest",
  },
  "sandboxGroupPages.colUpdated": {
    message: "Обновлён",
    description: "Column: the newest import",
  },
  "sandboxGroupPages.imageGoneTitle": {
    message: "Образ не найден",
    description: "An image name with no versions",
  },
  "sandboxGroupPages.imageGoneDescription": {
    message: "В этой группе нет образа с именем {name}.",
    description: "An image name with no versions",
  },
  "sandboxGroupPages.detailLatestAvailable": {
    message: "Последняя доступная версия",
    description: "Detail label",
  },
  "sandboxGroupPages.detailImageSource": {
    message: "Источник",
    description: "Detail label: the registry",
  },
  "sandboxGroupPages.detailImage": {
    message: "Образ",
    description: "Detail label",
  },
  "sandboxGroupPages.detailDigest": {
    message: "Дайджест",
    description: "Detail label",
  },
  "sandboxGroupPages.detailVersionId": {
    message: "ID версии",
    description: "Detail label",
  },
  "sandboxGroupPages.noSandboxesFromImage": {
    message: "Из этого образа ещё не запускались песочницы.",
    description: "Image drawer's sandboxes",
  },
  "sandboxGroupPages.general": {
    message: "Общие",
    description: "Settings section",
  },
  "sandboxGroupPages.makeDefault": {
    message: "Сделать группой по умолчанию",
    description: "Button: make this the workspace's default group",
  },
  "sandboxGroupPages.madeDefault": {
    message: "{name} теперь группа песочниц по умолчанию",
    description: "Toast",
  },
  "sandboxGroupPages.nameHelp": {
    message: "Уникальное название вашей группы песочниц.",
    description:
      "Help under the Name row on a sandbox group's Settings page (Render's words)",
  },
  "sandboxGroupPages.namePlaceholder": {
    message: "example-agent-sandboxes",
    description:
      "Placeholder of the emptied Name field on a sandbox group's Settings page (Render's example)",
  },
  "sandboxGroupPages.nameEdit": {
    message: "Изменить название",
    description: "Accessible name of the Name row's edit (pencil) button",
  },
  "sandboxGroupPages.nameRequired": {
    message: "Обязательно",
    description: "Error under the Name field when it is empty",
  },
  "sandboxGroupPages.nameSaved": {
    message: "Название сохранено",
    description: "Toast after a sandbox group was renamed",
  },
  "sandboxGroupPages.limitHelp": {
    message:
      "Максимальное число песочниц, которые могут работать в этой группе одновременно.",
    description:
      "Help under the read-only Concurrency limit row on a sandbox group's Settings page (Render's words)",
  },
  "sandboxGroupPages.customImages": {
    message: "Пользовательские образы",
    description:
      "What a group delete removes: its imported images, in Render's longer words for them there",
  },
  "sandboxGroupPages.brokeredCredentials": {
    message: "Исходящие учётные данные",
    description: "What a group delete removes",
  },
  "sandboxGroupPages.deleteRow": {
    message: "{label}: {n}",
    description:
      "One row of the delete confirmation's list: what goes with the group and how many",
  },
  "sandboxGroupPages.deleteCountActiveSuspended": {
    message: "активных: {active}, приостановленных: {suspended}",
    description:
      "Count of a group's sandboxes in the delete confirmation, with suspended ones (Render's words)",
  },
  "sandboxGroupPages.deleteCountActive": {
    message: "активных: {active}",
    description:
      "Count of a group's sandboxes in the delete confirmation, none suspended (Render's words)",
  },
  "sandboxGroupPages.deleteCountAvailable": {
    message: "доступно: {n}",
    description:
      "Count of a group's available snapshots in the delete confirmation (Render's words)",
  },
  "sandboxGroupPages.deleteCountImages": {
    message: "образов: {n}",
    description:
      "Count of a group's custom images in the delete confirmation (Render's words)",
  },
  "sandboxGroupPages.deleteCountCredentials": {
    message: "учётных данных: {n}",
    description:
      "Count of a group's brokered credentials in the delete confirmation (Render's words)",
  },
  "sandboxGroupPages.deleteGroup": {
    message: "Удалить группу песочниц",
    description: "Button and section",
  },
  "sandboxGroupPages.deleteGroupHelp": {
    message:
      "Удаляет эту группу вместе с её песочницами, снимками, образами и учётными данными.",
    description: "Delete section help",
  },
  "sandboxGroupPages.deleteGroupDefault": {
    message:
      "Группу по умолчанию рабочего пространства нельзя удалить. Сначала сделайте группой по умолчанию другую группу.",
    description: "Delete section help for the default group",
  },
  "sandboxGroupPages.deleteGroupTitle": {
    message: "Удалить группу песочниц?",
    description: "Confirmation title",
  },
  "sandboxGroupPages.deleteGroupDescription": {
    message:
      "Группа песочниц {name} будет удалена безвозвратно вместе с историей запусков, логами и настройками:",
    description: "Confirmation body",
  },
  "sandboxGroupPages.deleteGroupStops": {
    message:
      "Всё, что использует эту группу через SDK, CLI или API, перестанет работать.",
    description: "Confirmation body",
  },
  "sandboxGroupPages.groupDeleted": {
    message: "Группа песочниц {name} удалена",
    description: "Toast",
  },
  "sandboxGroupPages.linkLoadError": {
    message: "Не удалось открыть ссылку. Попробуйте ещё раз чуть позже.",
    description: "A link by id failed to resolve",
  },
  "sandboxGroupPages.backToGroups": {
    message: "Перейти к группам песочниц",
    description: "Button",
  },
  "sandboxGroupPages.imageActions": {
    message: "Действия с образом",
    description: "Menu of an image's drawer, Render's words (w22/066)",
  },
  "sandboxGroupPages.versionActions": {
    message: "Действия с версией",
    description: "Menu of an image version's drawer, Render's words (w22/066)",
  },
  "sandboxGroupPages.createFromLatestVersion": {
    message: "Создать песочницу из последней версии",
    description:
      "Image menu item: open the starter code to start a sandbox from the newest available version, Render's words",
  },
  "sandboxGroupPages.createFromThisVersion": {
    message: "Создать песочницу из этой версии",
    description:
      "Version menu item: open the starter code to start a sandbox from this version, Render's words",
  },
  "sandboxGroupPages.createFromVersionTitle": {
    message: "Создание песочниц из этой версии",
    description:
      "Dialog title: starter code for a sandbox from one image version, Render's words",
  },
  "sandboxGroupPages.createFromImageTitle": {
    message: "Создание песочниц из этого образа",
    description:
      "Dialog title: starter code for a sandbox from an image by name, Render's words",
  },
  "sandboxGroupPages.starterCreateFromVersion": {
    message: "Создайте песочницу из этой версии",
    description:
      "Starter step: the CLI command that starts a sandbox from this version",
  },
  "sandboxGroupPages.starterCreateFromImage": {
    message: "Создайте песочницу из этого образа",
    description:
      "Starter step: the CLI command that starts a sandbox from this image",
  },
  "sandboxGroupPages.starterSetUpCode": {
    message: "Настройте код",
    description: "Starter step: the SDK starter file, Render's words",
  },
  "sandboxGroupPages.starterFromVersionCode": {
    message: "Вот стартовый код, который запускает песочницу из этой версии.",
    description:
      "Starter step body: the SDK file starts a sandbox from this version",
  },
  "sandboxGroupPages.starterFromImageCode": {
    message: "Вот стартовый код, который запускает песочницу из этого образа.",
    description:
      "Starter step body: the SDK file starts a sandbox from this image",
  },
  "sandboxGroupPages.backToImage": {
    message: "Назад к {name}",
    description:
      "Accessible name of the version view's back link to its image, Render's words",
  },
  "sandboxGroupPages.copyDigest": {
    message: "Копировать дайджест",
    description: "Copy button: an image version's digest, Render's words",
  },
  "sandboxGroupPages.detailStarted": {
    message: "Начат",
    description:
      "Detail label: when an image version's import started, Render's words",
  },
  "sandboxGroupPages.detailFinished": {
    message: "Завершён",
    description:
      "Detail label: when an image version's import finished, Render's words",
  },
  "sandboxGroupPages.imageVersionInternalError": {
    message: "Внутренняя ошибка остановила этот импорт.",
    description:
      "Failed version banner: a reason bex has no words for, shown beneath, Render's words",
  },
  "sandboxGroupPages.imageVersionFailed": {
    message: "Этот импорт завершился ошибкой.",
    description: "Failed version banner with no reason, Render's words",
  },
};

export default ru;

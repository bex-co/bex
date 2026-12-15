import type { TranslationEntry } from "@/i18n";

const ruServices: Record<string, TranslationEntry> = {
  "services.protectedConfirmationTitle": {
    message: "Подтверждение для защищённого окружения",
    description: "Title of a protected-service destructive-action retry dialog",
  },
  "services.protectedConfirmationBody": {
    message:
      "Сервис «{name}» относится к защищённому окружению. Чтобы продолжить, введите точную команду sudo, полученную от bex-api.",
    description: "Body of a protected-service destructive-action retry dialog",
  },
  "services.protectedConfirmationPrompt": {
    message: "Введите {phrase} ниже для подтверждения.",
    description:
      "Body prompt naming the exact protected-action confirmation phrase (rendered bold by SudoCommandField)",
  },
  "services.connect": {
    message: "Подключиться",
    description: "Open the service connection menu",
  },
  "services.connectSSH": {
    message: "SSH",
    description: "SSH section label in the service connection menu",
  },
  "services.openBrowserTerminal": {
    message: "Открыть терминал в браузере",
    description:
      "RequiresSshKey gate — zero-setup second door to the Web Shell (no SSH key)",
  },
  "services.connectInternal": {
    message: "Внутренний",
    description:
      "Internal-address section label in the service connection menu (Render's Connect → Internal tab)",
  },
  "services.connectInternalLead": {
    message:
      "Все ваши сервисы bex в этом рабочем пространстве могут взаимодействовать друг с другом по частной сети, если окружение не блокирует трафик через свою границу.",
    description:
      "Connect menu's Internal section, under its title: Render's line on its Connect → Internal tab, with bex's network scope in place of Render's 'in the same region'. The private network is one per workspace, and an environment that blocks traffic across its boundary is its own (ADR128 D5, w10/064)",
  },
  "services.connectInternalFreeNote": {
    message:
      "Бесплатные Web Service не могут принимать трафик из приватной сети. Перейдите на платный тариф, чтобы использовать внутренний адрес.",
    description:
      "Connect → Internal note for a free public web service: Render's Free plan does not support receiving private network traffic, so a sibling's internal call never reaches it (w8/m130)",
  },
  "services.headerServiceAddress": {
    message: "Адрес сервиса",
    description:
      "Label before a private service's internal address in the detail header (Render's private-service wording)",
  },
  "services.openPorts": {
    message: "Открытые порты",
    description:
      "Label before the TCP ports a private service's hostname serves, beside its Service Address and in Connect → Internal (Render's serviceDetails.openPorts, w6/m148)",
  },
  "services.openPortsPrimary": {
    message: "основной",
    description:
      "Marker on the open port that is the service's primary port — the <slug>:<port> suffix of its Service Address (w6/m148)",
  },
  "services.internalCopy": {
    message: "Копировать внутренний адрес",
    description: "Copy service internal address button",
  },
  "services.internalCopied": {
    message: "Внутренний адрес скопирован",
    description: "Successful internal address copy",
  },
  "services.internalCopyError": {
    message: "Не удалось скопировать внутренний адрес",
    description: "Failed internal address copy",
  },
  "services.sshCopy": {
    message: "Копировать команду SSH",
    description: "Copy service SSH command button",
  },
  "services.sshCopied": {
    message: "Команда SSH скопирована",
    description: "Successful SSH command copy",
  },
  "services.sshCopyError": {
    message: "Не удалось скопировать команду SSH",
    description: "Failed SSH command copy",
  },
  "services.sshUnavailable": {
    message: "SSH недоступен",
    description: "Service header state when no SSH address is advertised",
  },
  "services.sshUnavailableHint": {
    message:
      "SSH требует работающего платного Web Service, Private Service или Background Worker и активного шлюза.",
    description: "Explanation for a service without an SSH address",
  },
  "services.sshUnavailableSuspended": {
    message:
      "Этот сервис приостановлен. Возобновите его, чтобы подключаться по SSH.",
    description: "Why SSH is unavailable on a suspended service (w4/143)",
  },
  "services.sshUnavailableSuspendedFree": {
    message:
      "Этот сервис приостановлен, а для SSH нужен платный тариф вычислений. Возобновление восстановит трафик, но бесплатные сервисы по-прежнему не включают доступ к оболочке.",
    description:
      "Why SSH is unavailable on a suspended Free service: both blockers, without implying a resume grants SSH (w4/m183)",
  },
  "services.sshUnavailableFree": {
    message:
      "Для SSH нужен платный тариф вычислений. Бесплатные сервисы не включают доступ к оболочке.",
    description: "Why SSH is unavailable on a Free-plan service (w4/143)",
  },
  "services.sshRemedyResume": {
    message: "Возобновить сервис",
    description:
      "Link from an SSH-unavailable state to the service's suspend/resume setting (w4/143)",
  },
  "services.sshRemedyChangePlan": {
    message: "Изменить тариф вычислений",
    description:
      "Link from an SSH-unavailable state on a Free service to its compute-plan page (w4/143)",
  },
  "services.shellDescription": {
    message:
      "Откройте оболочку на работающем инстансе сервиса из вашего терминала.",
    description: "Running-instance SSH connection page description",
  },
  "services.upgradeShellTitle": {
    message: "Включить доступ к оболочке",
    description:
      "Title of the upgrade dialog a Free service's Shell tab opens (Render's \"Enable Shell Access\", w1/m693)",
  },
  "services.upgradeDiskTitle": {
    message: "Включить доступ к диску",
    description:
      "Title of the upgrade dialog a Free service's Disk tab opens (Render's \"Enable Disk Access\", w1/m693)",
  },
  "services.upgradeDescription": {
    message: "Улучшите инстанс и получите от bex больше.",
    description:
      "Description under the upgrade dialog's title on a Free service's Shell and Disk tabs (Render's words with bex's name, w1/m693)",
  },
  "services.upgradeShellUnsupported": {
    message: "Оболочка недоступна на бесплатных тарифах вычислений.",
    description:
      "Why a Free service has no Shell, the first sentence of the Shell's upgrade dialog (Render's words, w1/m693); fills {unsupported} in services.upgradeBody",
  },
  "services.upgradeDiskUnsupported": {
    message: "Диски недоступны на бесплатных тарифах вычислений.",
    description:
      "Why a Free service has no disk, the first sentence of the Disk tab's upgrade dialog (Render's words, w1/m693); fills {unsupported} in services.upgradeBody",
  },
  "services.upgradeBody": {
    message: "{unsupported} Переход на тариф вычислений {plan} также включает:",
    description:
      "The upgrade dialog's sentence above its list (Render's words, w1/m693): {unsupported} is services.upgradeShellUnsupported or services.upgradeDiskUnsupported, {plan} is the plan's name, Starter, in bold",
  },
  "services.upgradeIncludesZeroDowntime": {
    message: "Работу без простоя",
    description:
      'List line in the upgrade dialog: a Starter service never spins down (Render\'s "Zero downtime", w1/m693)',
  },
  "services.upgradeIncludesShell": {
    message: "Веб-оболочку и доступ по SSH",
    description:
      'List line in the upgrade dialog: Starter has the Shell and SSH (Render\'s "Web shell and SSH access", w1/m693)',
  },
  "services.upgradeIncludesDisks": {
    message: "Постоянные диски",
    description:
      'List line in the upgrade dialog: Starter can attach a persistent disk (Render\'s "Persistent Disks", w1/m693)',
  },
  "services.upgradeIncludesScaling": {
    message: "Масштабирование",
    description:
      'List line in the upgrade dialog: Starter scales past one instance (Render\'s "Scaling", w1/m693)',
  },
  "services.upgradeReview": {
    message: "Посмотреть варианты улучшения",
    description:
      "The upgrade dialog's primary button, which opens the service's Compute page (Render's words, w1/m693)",
  },
  "services.upgradeBadgeNotice": {
    message: "{link}, чтобы использовать эту функцию.",
    description:
      "Popover of the upgrade badge beside a Free service's Shell and Disk sidebar items (Render's words, w1/m693); {link} is a link whose text is services.upgradeBadgeLink, to the service's Compute page",
  },
  "services.upgradeBadgeLink": {
    message: "Улучшите тариф вычислений",
    description:
      "Link text inside services.upgradeBadgeNotice, opening the service's Compute page (Render's words, w1/m693)",
  },
  "services.shellSampleWelcome": {
    message: "Добро пожаловать в bex Shell.",
    description:
      "First line of the sample terminal behind a Free service's Shell upgrade dialog, after a green ==> (Render's \"Welcome to Render Shell.\" with bex's name, w1/m693)",
  },
  "services.shellSampleIntro": {
    message: "Вот что можно делать в оболочке:",
    description:
      "Line of the sample terminal behind a Free service's Shell upgrade dialog (Render's words, w1/m693)",
  },
  "services.shellSampleInteract": {
    message: "Удалённо работать со своим сервисом",
    description:
      "Bullet line of the sample terminal behind a Free service's Shell upgrade dialog, after \" - \" (Render's words, w1/m693)",
  },
  "services.shellSampleCareful": {
    message:
      "Осторожно, астронавт! Вы находитесь в рабочей производственной среде.",
    description:
      "Line of the sample terminal behind a Free service's Shell upgrade dialog, after an astronaut emoji (Render's words, w1/m693)",
  },
  "services.shellManageKeys": {
    message: "Управление публичными SSH-ключами",
    description: "Link from a service shell page to account SSH key settings",
  },
  "services.shellUnavailableTitle": {
    message: "Доступ к оболочке недоступен",
    description: "Unavailable SSH connection card title",
  },
  "services.shellUnavailableBody": {
    message:
      "Для доступа к оболочке нужны работающий платный Web Service, Private Service или Background Worker и активный SSH-шлюз.",
    description: "Unavailable SSH connection card explanation",
  },
  "services.shellWebTitle": {
    message: "Веб-оболочка",
    description: "In-browser terminal card title",
  },
  "services.shellHeaderCommand": {
    message: "Команда SSH:",
    description:
      "Label before the copy-ready ssh command in the Shell page's header line (Render's \"SSH command:\", w1/198)",
  },
  "services.shellHeaderWithoutSsh": {
    message: "Выполняйте команды внутри сервиса без настройки SSH.",
    description:
      "The Shell page's header line when the caller may not open a shell, so no ssh command is shown (Render's words, w1/198)",
  },
  "services.shellHeaderNeedsKey": {
    message: "{intro} Чтобы SSH стал доступен, {link}",
    description:
      "The Shell page's header line when the caller has no SSH key (Render's words, w1/198); {link} is a link whose text is services.shellHeaderAddKeyLink, to the add-key form in Settings",
  },
  "services.shellHeaderAddKeyLink": {
    message: "добавьте публичный SSH-ключ.",
    description:
      "Link text inside services.shellHeaderNeedsKey, opening the add-key form in Settings (Render's words, w1/198)",
  },
  "services.shellHeaderRedeploy": {
    message:
      "{intro} Разверните сервис заново, чтобы включить доступ по {link}.",
    description:
      "The Shell page's header line when the caller may use the shell but no release of the service has gone live (Render's words, w1/251); {link} is a link reading SSH, to the SSH docs",
  },
  "services.shellHeaderCronRedeploy": {
    message:
      "{intro} Разверните Cron Job заново, чтобы включить доступ к оболочке.",
    description:
      "The Shell page's header line for a cron job when the caller may use the shell but no release has gone live (w38/m1053; cron jobs do not support SSH)",
  },
  "services.shellHeaderOffline": {
    message:
      "{intro} Подключение по {link} возможно только к запущенному сервису. Сейчас ваш сервис не запущен.",
    description:
      "Shell header for a released service with no ready instance. {link} is SSH documentation.",
  },
  "services.shellNoRunningInstance": {
    message: "У сервиса пока нет запущенного инстанса.",
    description: "Reason in the Shell terminal when no release has gone live.",
  },
  "services.shellConnecting": {
    message: "Подключение…",
    description:
      "Web shell: beside the spinner at the terminal's cursor while a session starts (Render's words, w1/203)",
  },
  "services.shellStillConnecting": {
    message: "Подключение всё ещё идёт…",
    description:
      "Web shell: replaces services.shellConnecting beside the spinner once a session has been starting for 6 seconds (Render's words, w1/203)",
  },
  "services.shellReconnecting": {
    message: "Повторное подключение…",
    description:
      "Web shell status bar while a dropped session tries again (Render's words)",
  },
  "services.shellDisconnected": {
    message: "Соединение с оболочкой прервано.",
    description:
      "Web shell status bar line after the last reconnect try failed (Render's words)",
  },
  "services.shellExited": {
    message: "Оболочка завершилась.",
    description:
      "Web shell status bar line when the shell exited cleanly (Render's words)",
  },
  "services.shellExitedWithCode": {
    message: "Оболочка завершилась с кодом {code}.",
    description:
      "Web shell status bar line when the shell exited with a non-zero code; {code} is the exit code (Render's words)",
  },
  "services.shellNoShell": {
    message: "В этом образе нет /bin/sh, поэтому оболочку нельзя запустить.",
    description:
      "Web shell status bar line when the service's image has no /bin/sh; the session ends for good (Render's words)",
  },
  // "New shell", without the verb: the button shares one line with the end
  // line, and "Запустить новую оболочку" left it no room on a phone (w1/252).
  "services.shellStartNew": {
    message: "Новая оболочка",
    description:
      "Button beside a web shell end line that opens a new session in the same terminal (Render's words)",
  },
  "services.shellMinimize": {
    message: "Свернуть",
    description:
      "Button that takes a maximized web shell terminal back into the page, beside its Maximize (Render's word)",
  },
  "services.shellConnect": {
    message: "Запустить оболочку",
    description: "Button that opens a web shell session",
  },
  "services.shellErrorGeneric": {
    message: "Не удалось запустить оболочку.",
    description:
      "Web shell status bar line when the last reconnect try's shell never started (Render's words)",
  },
  "services.shellErrorUnavailable": {
    message:
      "Оболочка в браузере не включена на этой платформе. Используйте команду SSH выше.",
    description:
      "Web shell: the reason shown as services.shellRefusedError's {message} when the browser transport is unconfigured (503); the SSH command is in the header above the terminal",
  },
  "services.shellAccessLimited": {
    message: "Доступ к оболочке ограничен",
    description:
      "Web shell: title of the permission block in the terminal's place for a caller who may not open a shell, over the reason (Render's words, w1/253); a protected environment's refusal is titled environments.protectedDescription instead",
  },
  "services.shellRefusedForbidden": {
    message: "У вас нет прав на открытие оболочки для этого сервиса.",
    description:
      "Web shell: in the terminal's place when bex-api refused the caller a shell ticket (Render's words, w1/203)",
  },
  "services.shellRefusedGeneric": {
    message:
      "Не удалось запустить оболочку. Обновите страницу или снова разверните сервис вручную.",
    description:
      "Web shell: in the terminal's place when bex-api refused a shell ticket for any other reason (Render's words, w1/203)",
  },
  "services.shellRefusedError": {
    message: "Ошибка: {message}",
    description:
      "Web shell: under services.shellRefusedGeneric; {message} is the server's reason for refusing the shell ticket (Render's words, w1/203)",
  },
  "services.shellInstanceLabel": {
    message: "Инстанс",
    description:
      "Words inside the Web Shell's instance picker, before the instance's suffix, as Render's button reads (w1/199)",
  },
  "services.shellInstancePickerLabel": {
    message: "Выберите инстанс",
    description:
      "The Web Shell's instance picker's label, read only by assistive technology (Render's visually hidden words, w1/199)",
  },
  "services.shellInstanceOnlyOne": {
    message:
      "У этого сервиса только один инстанс. Если масштабировать сервис, по SSH можно будет подключаться к разным инстансам.",
    description:
      "Tooltip on the Web Shell's read-only instance picker when the service runs one instance (Render's words)",
  },
  "services.shellInstanceUnavailable": {
    message: "{instance} недоступен.",
    description:
      "Toast title when the instance the Shell was asked for, or was on, is gone; {instance} is the instance id's last part (Render's words)",
  },
  "services.shellInstanceConnected": {
    message: "Теперь вы подключены к {instance}.",
    description:
      "Toast text under shellInstanceUnavailable: the instance the Shell went to instead (Render's words)",
  },
  "services.actions": {
    message: "Действия",
    description: "Accessible heading for service configuration row actions",
  },
  "services.statTotal": {
    message: "Всего сервисов",
    description: "Services page stat card label",
  },
  "services.statRunning": {
    message: "Работают",
    description: "Services page stat card label",
  },
  "services.statSuspended": {
    message: "Приостановлены",
    description: "Services page stat card label",
  },
  "services.cardTitle": {
    message: "Сервисы",
    description:
      "Services table card title, also used as the metrics page back-link",
  },
  "services.colName": {
    message: "Название",
    description: "Services table column header",
  },
  "services.colStatus": {
    message: "Статус",
    description: "Services table column header",
  },
  "services.colUrl": {
    message: "URL",
    description: "Services table column header",
  },
  "services.colBlueprintName": {
    message: "Название в Blueprint",
    description: "Immutable service name used to match Blueprint resources.",
  },
  "services.blueprintNameHelp": {
    message:
      "Используйте это неизменяемое название в services[].name в манифесте Blueprint. Отображаемые названия и публичные имена хостов могут отличаться.",
    description: "Immutable service name used to match Blueprint resources.",
  },
  "services.colSlug": {
    message: "Slug",
    description:
      "Service detail header fact (globally-unique platform-host segment, Render's slug field)",
  },
  "services.instancesSuspended": {
    message: "0 ({n} после возобновления)",
    description:
      "The header's Instances fact for a suspended service, which runs none; n is its configured count (w4/547)",
  },
  "services.instancesSleeping": {
    message: "0 ({n} после пробуждения)",
    description:
      "The header's Instances fact for a sleeping Free service, which runs none; n is its configured count (w4/547)",
  },
  "services.colInstances": {
    message: "Инстансы",
    description: "Services table column header (replica count — bex-native)",
  },
  "services.colRevision": {
    message: "Ревизия",
    description: "Services table column header (active revision — bex-native)",
  },
  "services.colCreated": {
    message: "Создан",
    description: "Services table column header (relative age from createdAt)",
  },
  "services.colActions": {
    message: "Действия",
    description: "Services table actions column header (screen-reader only)",
  },
  "services.statusRunning": {
    message: "Работает",
    description: "Services table status badge",
  },
  "services.statusSuspended": {
    message: "Приостановлен",
    description: "Services table status badge",
  },
  "services.statusSleeping": {
    message: "Спит",
    description:
      "Services status badge: a free-tier App auto-hibernated after idle (bex extension)",
  },
  "services.undeployedChangesSuspendedHint": {
    message:
      "Сохранённые изменения ещё не применены. Возобновите сервис, затем выполните деплой, чтобы применить их.",
    description:
      "Notice when a suspended service has saved settings that differ from the release it serves: no deploy can run until it resumes",
  },
  "services.undeployedChangesHint": {
    message:
      "Сохранённые изменения ещё не применены. Выполните обычный деплой, чтобы применить их.",
    description:
      "Notice when saved settings differ from the running release, including Save only, cancellation, rollback or restart",
  },
  "services.undeployedChangesApplyingHint": {
    message:
      "Сохранённые изменения вступят в силу, когда завершится текущий деплой.",
    description:
      "Notice while an in-flight deploy already carries the saved settings, so no further deploy is needed (w4/m184)",
  },
  "services.undeployedChangesOverrideHint": {
    message:
      "Этот деплой запускает {running}, выбранный для него. Сохранённый образ — {saved}; обычный деплой вернётся к нему.",
    description:
      "Notice when a per-deploy image override (imageUrl/imgURL) runs a different image than the saved one: nothing was saved, and a standard deploy reverts to the saved image (w4/414)",
  },
  "services.statusSleepingHint": {
    message:
      "Спит для экономии ресурсов — проснётся при следующем запросе к публичному URL.",
    description:
      "Hint next to the Sleeping badge explaining free-tier auto-sleep + wake-on-request",
  },
  "services.statusPending": {
    message: "В ожидании",
    description: "Services table status badge",
  },
  "services.statusBuilding": {
    message: "Сборка",
    description: "Services table status badge",
  },
  "services.statusDeploying": {
    message: "Деплой",
    description: "Services table status badge",
  },
  "services.statusCanceled": {
    message: "Отменён",
    description:
      "Services table status badge for a service whose first-ever deploy the user canceled",
  },
  "services.statusDeleting": {
    message: "Удаление",
    description:
      "Services status badge for a service whose deletion is finalizing",
  },
  "services.statusFailed": {
    message: "Ошибка",
    description: "Services table status badge",
  },
  "services.statusUnknown": {
    message: "Неизвестно",
    description: "Services table status badge for an unrecognized phase",
  },
  "services.actionsMenu": {
    message: "Действия для {name}",
    description: "Accessible label for the per-row actions trigger",
  },
  "services.actionSuspend": {
    message: "Приостановить",
    description: "Row action: park the service",
  },
  "services.actionResume": {
    message: "Возобновить",
    description: "Row action: bring a suspended service back",
  },
  "services.actionRestart": {
    message: "Перезапустить",
    description:
      "Row action: restart the service on the commit or image it is running",
  },
  "services.confirmSuspendTitle": {
    message: "Приостановить {name}?",
    description: "Suspend confirmation dialog title",
  },
  "services.confirmSuspendBody": {
    message:
      "Сервис масштабируется до нуля и перестаёт обслуживать трафик. Его URL и сертификаты сохраняются, и вы можете возобновить его в любой момент.",
    description:
      "Suspend confirmation dialog body, for the types served at a public host",
  },
  "services.confirmSuspendBodyNoUrl": {
    message:
      "Сервис масштабируется до нуля и перестаёт работать. Вы можете возобновить его в любой момент.",
    description:
      "Suspend confirmation dialog body, for private services and background workers — neither has a public URL or certificates to keep",
  },
  "services.confirmSuspendBodyStatic": {
    message:
      "Пока сайт приостановлен, он не отдаёт содержимое и отвечает 503. Его URL и сертификаты сохраняются, и вы можете возобновить его в любой момент.",
    description:
      "Suspend confirmation dialog body for a static site, which has no instances to scale to zero (w4/380)",
  },
  "services.suspendCronDescription": {
    message:
      "Приостановка этого Cron Job отменяет текущий запуск и приостанавливает будущие запуски по расписанию. Вы можете возобновить его в любой момент.",
    description:
      "Cron suspension explanation in Settings and suspend confirmations; a suspend cancels the run in progress, as Render's does (w5/m775)",
  },
  "services.confirmRestartTitle": {
    message: "Перезапустить {name}?",
    description: "Restart confirmation dialog title",
  },
  "services.confirmRestartBody": {
    message:
      "{name} перезапустится на коммите или образе, которые работают сейчас. Отправленные позже коммиты не развёртываются. Новые инстансы заменят старые, когда станут работоспособными.",
    description:
      "Restart confirmation dialog body (service header and services list). A restart keeps the running release, as on Render; it never picks up newer commits",
  },
  "services.confirmCancel": {
    message: "Отменить",
    description: "Confirmation dialog cancel button",
  },
  "services.toastSuspendSuccess": {
    message: "Приостанавливаем {name}…",
    description: "Toast shown after a suspend request is accepted",
  },
  "services.toastResumed": {
    message: "Сервис {name} возобновлён.",
    description:
      "Toast after a resume is accepted, Render's words (w3/m643); {name} is drawn in bold",
  },
  "services.toastResumeError": {
    message: "При возобновлении {name} произошла ошибка. Попробуйте ещё раз.",
    description:
      "Toast when a resume fails and the server names no reason, Render's words (w3/m643); {name} is drawn in bold",
  },
  "services.toastRestartSuccess": {
    message: "Перезапускаем {name}…",
    description: "Toast shown after a restart request is accepted",
  },
  "services.toastError": {
    message: "Не удалось обновить {name}. Попробуйте ещё раз.",
    description: "Toast shown when a lifecycle action fails",
  },
  "services.errorTitle": {
    message: "Не удалось загрузить сервисы",
    description: "Services list error card title",
  },
  "services.errorBody": {
    message:
      "Запрос к bex-api не удался. Проверьте подключение и повторите попытку.",
    description: "Services list error card body",
  },
  "services.emptyTitle": {
    message: "Сервисов пока нет",
    description: "Services list empty state title",
  },
  "services.emptyBody": {
    message: "Разверните своё первое приложение, и оно появится здесь.",
    description: "Services list empty state body",
  },
  "services.headerServiceId": {
    message: "ID сервиса:",
    description: "Service-detail header metadata label for the service id",
  },
  "services.headerServicePhase": {
    message: "Сервис",
    description:
      "Service-detail header label distinguishing operator/App phase from deploy status",
  },
  "services.headerLatestDeploy": {
    message: "Последний деплой",
    description: "Service-detail header label for the newest deploy status",
  },
  "services.headerDeployInstances": {
    message: "Инстансы:",
    description:
      "Service-detail header (w1/168, Render's most-recent-deploy bar): label before how many of the service's instances run its latest deploy, shown as \"1 / 2\"",
  },
  "services.headerDeployInstance": {
    message: "Инстанс:",
    description:
      'Service-detail header (w1/168): the same label when the service needs one instance in all ("1 / 1")',
  },
  "services.headerRuntime": {
    message: "Среда выполнения",
    description: "Service-detail header label for the selected runtime",
  },
  "services.headerMoreFacts": {
    message: "Сведения",
    description:
      "Service-detail header toggle, phones only, that shows or hides the slug, instances, revision and age line",
  },
  "services.headerLastRun": {
    message: "Последний успешный запуск",
    description:
      "Service-detail header: a cron job's second fact line, before the last successful run's date (Render's \"Last successful run <date>\", w3/m555)",
  },
  "services.headerLastRunUtc": {
    message: "UTC: {time}",
    description:
      'Service-detail header: the tooltip on a cron job\'s last successful run date, shown only when the viewer\'s zone is not UTC; {time} is the instant in UTC as "Nov 21 05:00:00 PM" (Render\'s "UTC: <date>", w3/m643)',
  },
  "services.headerRuns": {
    message: "Запускает",
    description:
      "Service-detail header: the word before a cron job's command on its first fact line (Render's \"Runs <command> <schedule>\", w3/m555)",
  },
  "services.headerRunsDockerCmd": {
    message: "{cmd} из {dockerfile}",
    description:
      "Service-detail header: what a Docker or image cron job with no command override runs; {cmd} is the code word CMD and {dockerfile} the Dockerfile's path, both shown as code (Render's \"CMD in Dockerfile\", w3/m555)",
  },
  "services.headerNoSuccessfulRuns": {
    message: "Успешных запусков пока нет.",
    description:
      "Service-detail header: a cron job's second fact line before its first successful run (Render's text, w3/m555)",
  },
  "services.suspendedNoticeManual": {
    message: "Приостановлен вручную",
    description:
      "Title of the notice under a suspended service's header when its owner suspended it (Render's \"Manually suspended\", w3/m555, w3/107)",
  },
  "services.suspendedNoticeByYou": {
    message: "Приостановлен вами",
    description:
      "Title of the notice under a suspended service's header when its owner suspended it in a Hobby workspace; every other plan reads services.suspendedNoticeManual (Render's \"Suspended by you\", w3/m643)",
  },
  "services.suspendedNoticeTitle": {
    message: "Приостановлен",
    description:
      "Title of the notice under a suspended service's header when no suspender is known (Render's fallback \"Suspended\", w3/m555, w3/107)",
  },
  "services.suspendedNoticeByPlatform": {
    message: "Приостановлен bex",
    description:
      "Title of the notice under a suspended service's header when the platform suspended it for billing and the answer names no allowance (Render's \"Suspended by Render\", w3/107, w3/125)",
  },
  "services.suspendedNoticeCrashLoop": {
    message: "Этот сервис приостановлен из-за повторяющихся сбоев",
    description:
      "Title of the notice under a suspended service's header when the platform suspended it for a crash loop (stuck_crashlooping; Render's title, w3/107)",
  },
  "services.suspendedNoticeBody": {
    message: "За приостановленные сервисы плата не взимается.",
    description:
      "Body of the notice under a suspended service's header (Render's text, w3/m555, w3/107)",
  },
  "services.suspendedNoticeResume": {
    message: "Возобновить сервис",
    description:
      "The notice's inline action that resumes a suspended service (Render's \"Resume service\", w3/m555, w3/107)",
  },
  "services.suspendedNoticeCrashLoopBody": {
    message:
      "Ваш сервис несколько раз сообщил о сбоях за 24 часа, поэтому мы автоматически приостановили его, чтобы остановить списание платы за использование. Изучите логи сервиса, чтобы диагностировать проблему. Устранив её, вы можете возобновить сервис и с помощью ручного деплоя выполнить «{link}». Если у вас есть вопросы, {support}.",
    description:
      "Message of the notice under a crash-looped service's header ({link} = services.deployMenuClearCache, a link to bex's build-cache docs; Render's Stuck Crashlooping banner, w3/125)",
  },
  "services.suspendedNoticeViewLogs": {
    message: "Открыть логи сервиса",
    description:
      "A crash-looped service's notice action that opens its Logs (Render's \"View Service Logs\", w3/125)",
  },
  "services.suspendedNoticeResumeType": {
    message: "Возобновить {type}",
    description:
      "A crash-looped service's notice action that resumes it ({type} = the service-type badge label, e.g. Web Service; Render's \"Resume <type>\", w3/125)",
  },
  "services.suspendedNoticeFreeUsage": {
    message: "Достигнут лимит бесплатного использования",
    description:
      "Title of the notice under a service's header when spent Free instance hours suspended it (Render's Free Tier Usage Exceeded banner, w3/125)",
  },
  "services.suspendedNoticeFreeUsageBody": {
    message:
      "Сервис приостановлен до следующего расчётного периода. Чтобы возобновить его сразу, повысьте его тариф вычислений.",
    description:
      "Message of the notice for a service spent Free instance hours suspended (Render's text, w3/125)",
  },
  "services.suspendedNoticeUpgradePlan": {
    message: "Повысить тариф вычислений",
    description:
      "The free-usage notice's action that opens the service's compute plan (Render's \"Upgrade compute plan\", w3/125)",
  },
  "services.suspendedNoticeHighEgress": {
    message: "Сервис приостановлен",
    description:
      "Title of the notice under a Free web service's header when its traffic to the public internet suspended it (Render's \"Service suspended\", Free Tier High Egress, w5/m777)",
  },
  "services.suspendedNoticeHighEgressBody": {
    message:
      "Сервис приостановлен из-за большого объёма трафика, инициированного сервисом. Чтобы возобновить его сразу, повысьте его тариф вычислений.",
    description:
      'Message of the high-egress notice (Render\'s text, whose "service-initiated traffic" links to its Free docs; bex has no such page, so it is plain text, w5/m777)',
  },
  "services.suspendedNoticeBandwidth": {
    message: "Сервис приостановлен bex",
    description:
      "Title of the notice under a service's header when its workspace used its included bandwidth without a payment method (Render's \"Service suspended by Render\", Monthly Quota Exceeded, w3/125)",
  },
  "services.suspendedNoticeBandwidthBody": {
    message:
      "Сервис приостановлен, потому что вы израсходовали весь трафик рабочего пространства Hobby",
    description:
      "Message of the bandwidth notice (Render's text, which names the Hobby plan, w3/125)",
  },
  "services.headerCopyServiceId": {
    message: "Копировать ID сервиса",
    description: "Accessible label for the header's service-id copy button",
  },
  "services.headerCopyUrl": {
    message: "Копировать URL сервиса",
    description: "Accessible label for the header's live-URL copy button",
  },
  "services.headerMoreUrls": {
    message: "Показать другие URL",
    description:
      "Accessible label for the header's button that lists a service's other URLs (Render's \"Show more URLs\")",
  },
  "services.headerMoreUrlsList": {
    message: "Другие URL",
    description:
      "Accessible name of the header's list of a service's other URLs",
  },
  "services.headerInternalAddress": {
    message: "Внутренний адрес",
    description:
      "Label before a paid public service's internal <slug>:<port> under its URLs in the detail header, when it lists more than one (Render's \"Internal Address\", w4/835)",
  },
  "services.headerInternalAddresses": {
    message: "Внутренние адреса",
    description:
      'The same label when the service has more than one open port (Render\'s "Internal Addresses", w4/835)',
  },
  "services.headerInternalAddressHelp": {
    message: "Частное значение host:port для подключения к этому сервису.",
    description:
      "Tooltip on the info icon beside the header's Internal Address label (Render's note, w4/835)",
  },
  "services.headerInternalAddressesHelp": {
    message: "Частные значения host:port для подключения к этому сервису.",
    description:
      "The same tooltip when the service has more than one open port (Render's note, w4/835)",
  },
  "services.headerInternalAddressesShowMore": {
    message: "Показать ещё {count}",
    description:
      "After the header's first 12 internal addresses, as Render's: shows the rest; count is how many are hidden (w4/835)",
  },
  "services.headerInternalAddressesShowLess": {
    message: "Показать меньше",
    description:
      "At the end of the header's opened internal-address list of more than 12, as Render's: hides all but the first 12 again (w4/835)",
  },
  "services.headerCopied": {
    message: "Скопировано в буфер обмена",
    description: "Toast after copying a value from the service-detail header",
  },
  "services.headerCopyError": {
    message: "Не удалось скопировать в буфер обмена",
    description: "Toast when a service-detail header copy fails",
  },
  "services.navLogs": {
    message: "Логи",
    description: "Service-detail nav item (logs tab)",
  },
  "services.navMetrics": {
    message: "Метрики",
    description: "Service-detail nav item (metrics tab)",
  },
  "services.navRedirects": {
    message: "Редиректы/Рерайты",
    description:
      "Service-detail nav item (static-site route rules page, Render's label)",
  },
  "services.navHeaders": {
    message: "Заголовки",
    description:
      "Service-detail nav item (static-site response headers page, Render's label)",
  },
  "services.scalingTitle": {
    message: "Автомасштабирование",
    description: "Scaling tab section heading",
  },
  "services.autoscaleMinInstances": {
    message: "Минимум инстансов",
    description:
      "Accessible name of the minimum-instances number input beside the autoscaling range slider",
  },
  "services.autoscaleMaxInstances": {
    message: "Максимум инстансов",
    description:
      "Accessible name of the maximum-instances number input beside the autoscaling range slider",
  },
  "services.scalingEnabled": {
    message: "Включить автомасштабирование",
    description: "Autoscaling enable/disable toggle label",
  },
  "services.scalingMinInstances": {
    message: "Мин. инстансов",
    description: "Autoscaling min instances input label",
  },
  "services.scalingMaxInstances": {
    message: "Макс. инстансов",
    description: "Autoscaling max instances input label",
  },
  "services.scalingTargetCPU": {
    message: "Целевой CPU, %",
    description: "Autoscaling target CPU utilization input label",
  },
  "services.scalingTargetMemory": {
    message: "Целевая память, %",
    description: "Autoscaling target memory utilization input label",
  },
  "services.scalingValidationMinMax": {
    message: "Мин. число инстансов не должно превышать макс. число.",
    description: "Autoscaling form validation when min exceeds max",
  },
  "services.scalingSave": {
    message: "Сохранить",
    description: "Autoscaling form save button",
  },
  "services.scalingSaved": {
    message: "Настройки автомасштабирования сохранены.",
    description: "Autoscaling save success toast",
  },
  "services.scalingDisabled": {
    message: "Автомасштабирование отключено.",
    description: "Autoscaling disable success toast",
  },
  "services.scalingError": {
    message: "Не удалось обновить настройки автомасштабирования.",
    description: "Autoscaling save error toast",
  },
  "services.scalingDescription": {
    message:
      "Автоматически увеличивайте или уменьшайте масштаб этого сервиса в зависимости от загрузки CPU и памяти.",
    description: "Autoscaling card description",
  },
  "services.scalingOn": {
    message: "Автомасштабирование включено",
    description: "Autoscaling main toggle label when enabled",
  },
  "services.scalingPaidOnly": {
    message:
      "Автомасштабирование доступно на платных тарифах. Перейдите на платный тариф, чтобы включить его.",
    description: "Autoscaling card explanation for a free service",
  },
  "services.computePlanPendingDeploy": {
    message:
      "Сейчас работает тариф {runningPlan}. Тариф {savedPlan} вступит в силу при следующем деплое.",
    description:
      "Notice in the Compute section when a save-only compute plan change awaits deploy (w6/m795)",
  },
  "services.scalingPendingPaidDeploy": {
    message:
      "Этот сервис всё ещё работает на тарифе Free. Выполните деплой сохранённого вычислительного тарифа, чтобы включить автомасштабирование.",
    description:
      "Autoscaling card explanation when a Free-running service has a saved paid upgrade awaiting deploy (w6/m795)",
  },
  "services.scalingPendingFreeDeploy": {
    message:
      "Понижение до тарифа Free сохранено для следующего деплоя. Автомасштабирование недоступно на тарифе Free.",
    description:
      "Autoscaling card explanation when a paid-running service has a saved Free downgrade awaiting deploy (w6/m795)",
  },
  "services.scalingManualPendingPaidDeploy": {
    message:
      "Этот сервис всё ещё работает на одном инстансе Free. Выполните деплой сохранённого вычислительного тарифа, чтобы масштабировать сервис до нескольких инстансов.",
    description:
      "Manual Scaling card description when a Free-running service has a saved paid upgrade awaiting deploy (w6/m795)",
  },
  "services.scalingManualPendingFreeDeploy": {
    message:
      "Понижение до тарифа Free сохранено для следующего деплоя. Масштабирование более чем до одного инстанса недоступно, пока ожидается переход на Free.",
    description:
      "Manual Scaling card description when a paid-running service has a saved Free downgrade awaiting deploy (w6/m795)",
  },
  "services.scalingPaidOnlyInactive": {
    message:
      "Настройки автомасштабирования сохранены, но на бесплатном тарифе не действуют. Они вступят в силу, когда сервис перейдёт на платный тариф. Выключите автомасштабирование, чтобы удалить сохранённые настройки.",
    description:
      "Autoscaling card explanation for a free service carrying a stored autoscaling config (w4/365)",
  },
  "services.scalingProPlanOnly": {
    message:
      "Автомасштабирование доступно на тарифе рабочего пространства Pro и выше. Это рабочее пространство на тарифе Hobby.",
    description:
      "Autoscaling card notice on a Hobby workspace, followed by an Open Billing link (w7/m429)",
  },
  "services.scalingProPlanOnlyRunning": {
    message:
      "Для автомасштабирования нужен тариф рабочей области Pro или выше. Отключите активное правило ниже, чтобы вернуться к заданному вручную числу экземпляров.",
    description:
      "Autoscaling card notice on a Hobby workspace whose service already autoscales, followed by an Open Billing link (w7/m429)",
  },
  "services.scalingMetricsUnavailableTitle": {
    message: "Автомасштабирование приостановлено: метрики загрузки недоступны",
    description:
      "Autoscaling card notice title while the operator cannot read the service's CPU and memory utilization (w4/m364)",
  },
  "services.scalingMetricsUnavailableBody": {
    message:
      "Сервис сохраняет текущее число инстансов, пока снова нельзя будет считать загрузку CPU и памяти. Ваши настройки автомасштабирования сохранены.",
    description:
      "Autoscaling card notice body while utilization metrics are unavailable (w4/m364)",
  },
  "services.scalingOff": {
    message: "Автомасштабирование выключено",
    description: "Autoscaling main toggle label when disabled",
  },
  "services.scalingInstancesTitle": {
    message: "Количество инстансов",
    description: "Autoscaling instances range-slider section heading",
  },
  "services.scalingInstancesHint": {
    message:
      "bex масштабирует количество инстансов этого сервиса в заданном вами диапазоне.",
    description: "Autoscaling instances range-slider section description",
  },
  "services.scalingRunningInstances_one": {
    message: "Сейчас запущен: {count} инстанс",
    description:
      "Autoscaling card indicator showing the live running instance count (w10/m802)",
  },
  "services.scalingRunningInstances_few": {
    message: "Сейчас запущено: {count} инстанса",
    description:
      "Autoscaling card indicator showing the live running instance count (w10/m802)",
  },
  "services.scalingRunningInstances_many": {
    message: "Сейчас запущено: {count} инстансов",
    description:
      "Autoscaling card indicator showing the live running instance count (w10/m802)",
  },
  "services.scalingRunningInstances_other": {
    message: "Сейчас запущено: {count} инстанса",
    description:
      "Autoscaling card indicator showing the live running instance count (w10/m802)",
  },
  "services.scalingCPUTitle": {
    message: "Целевая загрузка CPU",
    description: "Autoscaling CPU metric section heading",
  },
  "services.scalingCPUHint": {
    message:
      "Если средняя загрузка CPU заметно выше или ниже этого значения, bex соответственно добавляет или убирает инстансы.",
    description: "Autoscaling CPU metric section description",
  },
  "services.scalingMemoryTitle": {
    message: "Целевая загрузка памяти",
    description: "Autoscaling memory metric section heading",
  },
  "services.scalingMemoryHint": {
    message:
      "Если средняя загрузка памяти заметно выше или ниже этого значения, bex соответственно добавляет или убирает инстансы.",
    description: "Autoscaling memory metric section description",
  },
  "services.scalingCancel": {
    message: "Отменить",
    description: "Autoscaling form cancel button",
  },
  "services.scalingSaveChanges": {
    message: "Сохранить изменения",
    description: "Autoscaling form save-changes button",
  },
  "services.scalingDisableConfirmTitle": {
    message: "Отключить автомасштабирование?",
    description: "Autoscaling disable confirmation dialog title (w7/m43)",
  },
  "services.scalingDisableConfirmBody": {
    message:
      "Ваш сервис будет работать на фиксированном числе инстансов, заданном в разделе «Ручное масштабирование».",
    description: "Autoscaling disable confirmation dialog body",
  },
  "services.scalingDisableConfirmAction": {
    message: "Отключить",
    description: "Autoscaling disable confirmation dialog confirm button",
  },
  "services.scalingEnableConfirmTitle": {
    message: "Включить автомасштабирование?",
    description:
      "Autoscaling enable confirmation dialog title, Render's (w4/m696)",
  },
  "services.scalingEnableConfirmBody": {
    message:
      "Когда сервис масштабируется вверх, каждый работающий инстанс использует тот же тариф вычислений и оплачивается соответственно.",
    description:
      "Autoscaling enable confirmation dialog body: the billing note, Render's wording (w4/m696)",
  },
  "services.scalingEnableConfirmAction": {
    message: "Включить",
    description: "Autoscaling enable confirmation dialog confirm button",
  },
  "services.scalingDisableCPUConfirmBody": {
    message:
      "Отключение автомасштабирования по CPU полностью отключит автомасштабирование этого сервиса. Вы уверены?",
    description:
      "Autoscaling disable confirmation dialog body when the user turns off Target CPU while Target Memory is already off (w4/m696)",
  },
  "services.scalingDisableMemoryConfirmBody": {
    message:
      "Отключение автомасштабирования по памяти полностью отключит автомасштабирование этого сервиса. Вы уверены?",
    description:
      "Autoscaling disable confirmation dialog body when the user turns off Target Memory while Target CPU is already off (w4/m696)",
  },
  "services.scalingManualTitle": {
    message: "Ручное масштабирование",
    description: "Scaling page: manual instance-count card title (w7/m43)",
  },
  "services.scalingManualDescription": {
    message:
      "Запускайте несколько инстансов с автоматической балансировкой нагрузки. Все инстансы используют один тариф вычислений и оплачиваются соответственно.",
    description: "Scaling page: manual instance-count card description",
  },
  "services.scalingManualDescriptionFree": {
    message:
      "Бесплатные сервисы работают на одном инстансе. Перейдите на платный тариф, чтобы запускать несколько инстансов с балансировкой нагрузки.",
    description:
      "Scaling page: manual instance-count card description on the free plan",
  },
  "services.scalingManualInstances": {
    message: "Инстансы",
    description: "Scaling page: manual instance-count slider label",
  },
  "services.scalingDiskUnsupported": {
    message: "Масштабирование не поддерживается для серверов с дисками.",
    description:
      "Compute page notice replacing Autoscaling and Manual Scaling on a disk-backed service, Render's copy (w4/753)",
  },
  "services.scalingDiskChangeSettings": {
    message: "Изменить настройки диска",
    description:
      "Link after scalingDiskUnsupported to the service's Disk page, Render's copy (w4/753)",
  },
  "services.scalingMetricsTitle": {
    message: "Недавние метрики",
    description: "Scaling page: recent-metrics section title (w7/m43)",
  },
  "services.scalingMetricsNote": {
    message: "Показаны метрики за последние 48 часов.",
    description: "Scaling page: recent-metrics window note",
  },
  "services.scalingMetricsNoteWindow": {
    message: "Показаны метрики за {window}.",
    description:
      "Scaling page: recent-metrics window note while a drag zooms the card; window is the zoomed span, e.g. Dec 9, 3:04 PM – 5:10 PM (Render's wording, w37/005)",
  },
  "services.scalingMetricsViewAll": {
    message: "Все метрики.",
    description: "Scaling page: link to the full Metrics tab",
  },
  "services.scalingMetricsMemory": {
    message: "Средняя загрузка памяти",
    description: "Scaling page: averaged memory utilization chart title",
  },
  "services.scalingMetricsCPU": {
    message: "Средняя загрузка CPU",
    description: "Scaling page: averaged CPU utilization chart title",
  },
  "services.scalingMetricsAcross": {
    message: "По всем инстансам",
    description: "Scaling page: recent-metrics chart subtitle",
  },
  "services.scalingMetricsEmpty": {
    message: "Нет данных за последние 48 часов",
    description: "Scaling page: recent-metrics empty state",
  },
  "services.navEnvironment": {
    message: "Окружение",
    description: "Service-detail nav item (environment variables tab)",
  },
  "services.envTitle": {
    message: "Переменные окружения",
    description: "Environment tab card title",
  },
  "services.envDescription": {
    message:
      "Задавайте конфигурацию и секреты для окружения, а затем читайте эти значения из своего кода.",
    description: "Environment tab card description",
  },
  "services.envColKey": {
    message: "Ключ",
    description: "Environment table column header (variable name)",
  },
  "services.envColValue": {
    message: "Значение",
    description: "Environment table column header (variable value)",
  },
  "services.envShowMore": {
    message: "Показать больше",
    description:
      "Under an environment list of 10 or more rows: opens the list, which scrolls in a capped box until then",
  },
  "services.envShowLess": {
    message: "Показать меньше",
    description:
      "Under an opened environment list of 10 or more rows: caps its height again",
  },
  "services.envManifestManaged": {
    message: "Управляется Blueprint",
    description:
      "Badge on an environment row the service's render.yaml declares with a value, which the next Blueprint sync writes back",
  },
  "services.envManifestManagedBody": {
    message:
      "Эта переменная объявлена в render.yaml сервиса. Её можно изменить здесь, но следующая синхронизация Blueprint вернёт значение из файла.",
    description:
      "Note under an environment row the service's render.yaml declares: it can be edited here, and the next Blueprint sync restores the file's value",
  },
  "services.envShowSecret": {
    message: "Показать секрет",
    description:
      "Linked environment group row button to reveal a masked value (Render's Show secret)",
  },
  "services.envShowSecretOne": {
    message: "Показать секрет для {name}",
    description:
      "Accessible name of a linked environment group row's Show secret button naming the variable",
  },
  "services.envHideSecret": {
    message: "Скрыть секрет",
    description:
      "Linked environment group row button to re-mask a revealed value (Render's Hide secret)",
  },
  "services.envHideSecretOne": {
    message: "Скрыть секрет для {name}",
    description:
      "Accessible name of a linked environment group row's Hide secret button naming the variable",
  },
  "services.envCopyValue": {
    message: "Копировать значение",
    description:
      "Linked environment group row button to copy one variable's value (Render's Copy value)",
  },
  "services.envCopyValueOne": {
    message: "Копировать значение для {name}",
    description:
      "Accessible name of a linked environment group row's Copy value button naming the variable",
  },
  "services.envRevealError": {
    message: "Не удалось загрузить значение.",
    description: "Environment row inline error when a value reveal fails",
  },
  "services.envEmptyTitle": {
    message: "Нет переменных окружения",
    description: "Environment tab empty-state title",
  },
  "services.envEmptyBody": {
    message: "Добавьте переменную, чтобы настроить этот сервис.",
    description: "Environment tab empty-state body",
  },
  "services.envUnavailableTitle": {
    message: "Переменные окружения недоступны",
    description:
      "Environment tab state when the secret store is unconfigured (503)",
  },
  "services.envUnavailableBody": {
    message: "Хранилище секретов не настроено для этого развёртывания.",
    description: "Environment tab unavailable-state body",
  },
  "services.envForbiddenTitle": {
    message: "Нет доступа",
    description: "Environment tab state when the caller lacks permission (403)",
  },
  "services.envForbiddenBody": {
    message: "У вас нет прав просматривать переменные окружения этого сервиса.",
    description: "Environment tab forbidden-state body",
  },
  "services.envErrorTitle": {
    message: "Не удалось загрузить переменные окружения",
    description: "Environment tab generic error title",
  },
  "services.envErrorBody": {
    message: "Что-то пошло не так. Попробуйте ещё раз.",
    description: "Environment tab generic error body",
  },
  "services.envAdd": {
    message: "Добавить переменную",
    description: "Environment tab button to open the add-variable form",
  },
  "services.envExport": {
    message: "Экспортировать",
    description:
      "Environment tab button that downloads all service variables as dotenv",
  },
  "services.envExportSuccess": {
    message: "Файл {file} скачан",
    description:
      'Toast after Download .env saved the file, naming it, in Render\'s words ("Downloaded <file>", w4/771); {file} is the file name',
  },
  "services.envExportError": {
    message: "Не удалось экспортировать окружение целиком. Файл не скачан.",
    description:
      "Fail-closed toast when any environment value cannot be revealed",
  },
  "services.envEdit": {
    message: "Изменить",
    description: "Environment row button to edit a variable's value",
  },
  "services.envDelete": {
    message: "Удалить",
    description: "Environment row button to remove a variable",
  },
  "services.envValueFor": {
    message: "Значение для {name}",
    description:
      "Accessible name for a Value textbox once its Key is set (m101/t013)",
  },
  "services.envDeleteOne": {
    message: "Удалить {name}",
    description:
      "Accessible name for a Delete button once its Key is set (m101/t013)",
  },
  "services.envSave": {
    message: "Сохранить",
    description: "Environment add/edit form save button",
  },
  "services.envCancel": {
    message: "Отменить",
    description: "Environment add/edit form cancel button",
  },
  "services.envKeyPlaceholder": {
    message: "NAME_OF_VARIABLE",
    description: "Environment add-variable key input placeholder",
  },
  "services.envValuePlaceholder": {
    message: "значение",
    description: "Environment value input placeholder",
  },
  "services.envGenerate": {
    message: "Сгенерировать",
    description: "Generate a cryptographically random environment value",
  },
  "services.envGeneratePlaceholder": {
    message: "Будет безопасно сгенерировано при сохранении",
    description:
      "Environment value placeholder while server generation is selected",
  },
  "services.envInvalidKey": {
    message:
      "Используйте до 253 букв, цифр, точек, дефисов и подчёркиваний; не '.' и не начиная с '..'.",
    description:
      "Environment add-variable validation message for an invalid key",
  },
  "services.envKeyRule": {
    message:
      "Ключи переменных окружения могут содержать только латинские буквы, цифры, '_', '-' или '.' и не должны начинаться с цифры.",
    description:
      "Environment add-variable validation message: Render's key rule (no leading digit), in Render's words (w4/m739)",
  },
  "services.envKeySingle": {
    message:
      "Ключ не может состоять из одного символа подчёркивания или одной точки.",
    description:
      "Environment add-variable validation message: a key that is a lone _ or . (Render's rule, w4/m739)",
  },
  "services.envDeleteConfirmTitle": {
    message: "Удалить {key}?",
    description: "Environment delete-confirmation dialog title",
  },
  "services.envDeleteConfirmBody": {
    message: "Сервис будет повторно развёрнут без этой переменной.",
    description: "Environment delete-confirmation dialog body",
  },
  "services.envRolloutNote": {
    message: "Сервис разворачивается заново, чтобы применить изменение.",
    description:
      "Toast description after an env-var write (bex rolls the pods)",
  },
  "services.envSaveSuccess": {
    message: "{key} сохранена",
    description: "Toast on a successful env-var add/update",
  },
  "services.envSaveError": {
    message: "Не удалось сохранить {key}",
    description: "Toast on a failed env-var add/update",
  },
  "services.envDeleteSuccess": {
    message: "{key} удалена",
    description: "Toast on a successful env-var delete",
  },
  "services.envDeleteError": {
    message: "Не удалось удалить {key}",
    description: "Toast on a failed env-var delete",
  },
  "services.secretFilesTitle": {
    message: "Секретные файлы",
    description: "Environment tab secret-files section title",
  },
  "services.secretFilesDescription": {
    message:
      "Храните текстовые файлы с секретными данными (например, файл .env или закрытый ключ). Они доступны во время сборки и выполнения из корневого каталога приложения или по пути /etc/secrets/<имя-файла>.",
    description:
      "Environment tab secret-files section description: Render's Secret Files card for a service that has its files during builds and at runtime (w4/m738)",
  },
  "services.secretFilesDescriptionBuild": {
    message:
      "Храните текстовые файлы с секретными данными (например, файл .env или закрытый ключ). Они доступны во время сборки из корневого каталога приложения или по пути /etc/secrets/<имя-файла>.",
    description:
      "Secret Files description for a static site or a build source, which have their files during builds only, as Render's card says (w4/m738)",
  },
  "services.secretFilesDescriptionRuntime": {
    message:
      "Храните текстовые файлы с секретными данными (например, файл .env или закрытый ключ). Они доступны во время выполнения из корневого каталога приложения или по пути /etc/secrets/<имя-файла>.",
    description:
      "Secret Files description for an image service or a service a build source builds, which have their files at runtime only, as Render's card says (w4/m738)",
  },
  "services.secretFileColName": {
    message: "Имя файла",
    description: "Secret-files table column header (file name)",
  },
  "services.secretFileColContent": {
    message: "Содержимое",
    description: "Secret-files table column header (file body)",
  },
  "services.secretFileLoadError": {
    message: "Не удалось загрузить содержимое этого секретного файла.",
    description:
      "Toast when one secret file's contents cannot be read outside its dialog",
  },
  "services.secretFileRevealError": {
    message:
      "Не удалось загрузить содержимое этого секретного файла. Закройте диалог и попробуйте ещё раз.",
    description:
      "Shown in the secret-file dialog when reading the stored contents fails.",
  },
  "services.secretFilesEmptyTitle": {
    message: "Нет секретных файлов",
    description: "Secret-files empty-state title",
  },
  "services.secretFilesEmptyBody": {
    message:
      "Добавьте файл, чтобы смонтировать секретное содержимое в этот сервис.",
    description: "Secret-files empty-state body",
  },
  "services.secretFilesUnavailableTitle": {
    message: "Секретные файлы недоступны",
    description:
      "Secret-files state when the secret store is unconfigured (503)",
  },
  "services.secretFilesUnavailableBody": {
    message: "Хранилище секретов не настроено для этого развёртывания.",
    description: "Secret-files unavailable-state body",
  },
  "services.secretFilesForbiddenTitle": {
    message: "Нет доступа",
    description: "Secret-files state when the caller lacks permission (403)",
  },
  "services.secretFilesForbiddenBody": {
    message: "У вас нет прав просматривать секретные файлы этого сервиса.",
    description: "Secret-files forbidden-state body",
  },
  "services.secretFilesErrorTitle": {
    message: "Не удалось загрузить секретные файлы",
    description: "Secret-files generic error title",
  },
  "services.secretFilesErrorBody": {
    message: "Что-то пошло не так. Попробуйте ещё раз.",
    description: "Secret-files generic error body",
  },
  "services.secretFileAdd": {
    message: "Добавить секретный файл",
    description: "Secret-files button to open the add-file form",
  },
  "services.secretFileNamePlaceholder": {
    message: "filename.ext",
    description: "Secret-files add-file name input placeholder",
  },
  "services.secretFileContentPlaceholder": {
    message: "содержимое файла",
    description: "Secret-files content input placeholder",
  },
  "services.secretFileInvalidName": {
    message:
      "Используйте до 253 букв, цифр, точек, дефисов и подчёркиваний; не '.' и не '..'.",
    description: "Secret-files add-file validation message for an invalid name",
  },
  "services.secretFileNameRule": {
    message:
      "Имена файлов могут содержать только латинские буквы, цифры, '_', '-' или '.' и должны начинаться с буквы или '.'.",
    description:
      "Secret-file name rule (starts with a letter or .), in Render's words: the validation message, and the neutral hint under a new row before the user types (w4/m739)",
  },
  "services.secretFileDeleteConfirmTitle": {
    message: "Удалить {name}?",
    description: "Secret-file delete-confirmation dialog title",
  },
  "services.secretFileDeleteConfirmBody": {
    message: "Сервис будет повторно развёрнут без этого файла.",
    description: "Secret-file delete-confirmation dialog body",
  },
  "services.secretFileSaveSuccess": {
    message: "{name} сохранён",
    description: "Toast on a successful secret-file add/update",
  },
  "services.secretFileSaveError": {
    message: "Не удалось сохранить {name}",
    description: "Toast on a failed secret-file add/update",
  },
  "services.secretFileDeleteSuccess": {
    message: "{name} удалён",
    description: "Toast on a successful secret-file delete",
  },
  "services.secretFileDeleteError": {
    message: "Не удалось удалить {name}",
    description: "Toast on a failed secret-file delete",
  },
  "services.envGroupsTitle": {
    message: "Группы окружения",
    description: "Environment tab env-groups section title",
  },
  "services.envGroupsDescription": {
    message:
      "Переиспользуемые наборы переменных окружения и секретных файлов, которые можно привязать к этому и другим сервисам.",
    description: "Environment tab env-groups section description",
  },
  "services.envGroupsEmptyTitle": {
    message: "Нет групп окружения",
    description: "Env-groups empty-state title",
  },
  "services.envGroupsEmptyBody": {
    message: "Создайте группу, чтобы делиться конфигурацией между сервисами.",
    description: "Env-groups empty-state body",
  },
  "services.envGroupsUnavailableTitle": {
    message: "Группы окружения недоступны",
    description: "Env-groups state when the secret store is unconfigured (503)",
  },
  "services.envGroupsUnavailableBody": {
    message: "Хранилище секретов не настроено для этого развёртывания.",
    description: "Env-groups unavailable-state body",
  },
  "services.envGroupsForbiddenTitle": {
    message: "Нет доступа",
    description: "Env-groups state when the caller lacks permission (403)",
  },
  "services.envGroupsForbiddenBody": {
    message: "У вас нет прав просматривать группы окружения.",
    description: "Env-groups forbidden-state body",
  },
  "services.envGroupsErrorTitle": {
    message: "Не удалось загрузить группы окружения",
    description: "Env-groups generic error title",
  },
  "services.envGroupsErrorBody": {
    message: "Что-то пошло не так. Попробуйте ещё раз.",
    description: "Env-groups generic error body",
  },
  "services.envGroupCreateSubmit": {
    message: "Создать",
    description: "Env-groups create-group form submit button",
  },
  "services.envGroupNamePlaceholder": {
    message: "group-name",
    description: "Env-groups create-group name input placeholder",
  },
  "services.envGroupNameLabel": {
    message: "Название группы",
    description: "Env-groups create-group name input accessible label",
  },
  "services.envGroupInvalidName": {
    message: "Введите название группы.",
    description:
      "Env-groups create-group validation message for an invalid name",
  },
  "services.envGroupLinked": {
    message: "Привязана",
    description:
      "Env-groups badge: this group is linked to the current service",
  },
  "services.envGroupWorkspaceScope": {
    message: "Рабочее пространство",
    description: "Scope label for a workspace-scoped environment group",
  },
  "services.envGroupOutOfScope": {
    message:
      "Область действия — {groupScope}, но этот сервис находится в {serviceScope} — её переменные и файлы всё равно применяются.",
    description:
      "Notice on a linked group whose scope no longer matches the service (w4/m238)",
  },
  "services.envGroupOutOfScopeNoEnvironment": {
    message:
      "Область действия — {groupScope}, но у этого сервиса нет окружения — её переменные и файлы всё равно применяются.",
    description:
      "Notice on a linked group scoped to an environment while the service has none (w4/m238)",
  },
  "services.envGroupEmptyContents": {
    message: "Пока нет переменных и файлов.",
    description: "Env-groups: shown when a group has no vars or secret files",
  },
  "services.envGroupKeyOverridden": {
    message:
      "Переопределена собственной переменной окружения {key} этого сервиса",
    description:
      "Tooltip on a linked group's key badge when a service variable of the same name shadows it at runtime (service wins)",
  },
  "services.envGroupFileOverridden": {
    message: "Переопределён собственным секретным файлом {name} этого сервиса",
    description:
      "Tooltip on a linked group's secret-file badge when a service secret file of the same name shadows it at runtime (service wins)",
  },
  "services.envGroupKeyShadowedByGroup": {
    message: "Переопределено группой {group}, созданной позже",
    description:
      "Tooltip on a linked group's key badge when a MORE recently created linked group defines the same key and wins it",
  },
  "services.envGroupFileShadowedByGroup": {
    message: "Переопределено группой {group}, созданной позже",
    description:
      "Tooltip on a linked group's secret-file badge when a MORE recently created linked group defines the same file name and wins it",
  },
  "services.envGroupOverriddenNote": {
    message:
      "Зачёркнутые ключи переопределены собственными переменными окружения этого сервиса.",
    description:
      "Legend under a linked group's key list when at least one key is shadowed by a service variable",
  },
  "services.envGroupLink": {
    message: "Привязать",
    description: "Env-groups button: attach this group to the current service",
  },
  "services.envGroupUnlink": {
    message: "Отвязать",
    description:
      "Env-groups button: detach this group from the current service",
  },
  "services.envGroupUnlinkAria": {
    message: "Отвязать {name}",
    description:
      "Accessible name of an env-group row's Unlink button on the service Environment tab, naming the group (w4/537)",
  },
  "services.envGroupLinkChoiceAria": {
    message: "{choice}: {name}",
    description:
      "Accessible name of the Link control's face and of a suspended service's plain Link/Unlink button: the choice it shows, then the group it acts on (w4/m740, w4/537)",
  },
  "services.envGroupLinkOptionsAria": {
    message: "Другие способы привязать {name}",
    description:
      "Accessible name of the chevron that opens the Link control's other choices (w4/m740)",
  },
  "services.envGroupUnlinkOptionsAria": {
    message: "Другие способы отвязать {name}",
    description:
      "Accessible name of the chevron that opens the Unlink dialog's other choices (w4/m740)",
  },
  "services.envGroupUnlinkConfirmTitle": {
    message: "Отвязать группу окружения",
    description:
      'Title of the dialog an Unlink opens first, Render\'s "Unlink Environment Group" (w4/m740)',
  },
  "services.envGroupUnlinkConfirmBody": {
    message: "Вы уверены, что хотите отвязать {name}?",
    description:
      "Body of the Unlink dialog, Render's; {name} is the group, shown bold (w4/m740)",
  },
  "services.linkChoiceRebuildDeploy": {
    message: "Привязать, пересобрать и развернуть",
    description:
      "Link control choice, Render's: links (or unlinks) the group, rebuilds the service and deploys it (w4/m740)",
  },
  "services.linkChoiceDeploy": {
    message: "Привязать и развернуть",
    description:
      "Link control choice, Render's: links (or unlinks) the group and deploys the build the service serves (a static site rebuilds) (w4/m740)",
  },
  "services.linkChoiceRebuild": {
    message: "Привязать и пересобрать",
    description:
      "Link control choice, Render's: a build source's choice: links (or unlinks) the group and builds the source (w4/m740)",
  },
  "services.linkChoiceRebuildApply": {
    message: "Привязать, пересобрать и применить при следующем запуске",
    description:
      "Link control choice, Render's: a cron job's choice: links (or unlinks) the group, rebuilds, and the next run uses it (w4/m740)",
  },
  "services.linkChoiceApply": {
    message: "Привязать и применить при следующем запуске",
    description:
      "Link control choice, Render's: a cron job's choice: links (or unlinks) the group and the next run uses it (w4/m740)",
  },
  "services.linkChoiceOnly": {
    message: "Только привязать",
    description:
      "Link control choice, Render's: links (or unlinks) the group with no deploy; the service takes it at its next deploy (w4/m740)",
  },
  "services.unlinkChoiceRebuildDeploy": {
    message: "Отвязать, пересобрать и развернуть",
    description:
      "Unlink dialog choice, Render's: links (or unlinks) the group, rebuilds the service and deploys it (w4/m740)",
  },
  "services.unlinkChoiceDeploy": {
    message: "Отвязать и развернуть",
    description:
      "Unlink dialog choice, Render's: links (or unlinks) the group and deploys the build the service serves (a static site rebuilds) (w4/m740)",
  },
  "services.unlinkChoiceRebuild": {
    message: "Отвязать и пересобрать",
    description:
      "Unlink dialog choice, Render's: a build source's choice: links (or unlinks) the group and builds the source (w4/m740)",
  },
  "services.unlinkChoiceRebuildApply": {
    message: "Отвязать, пересобрать и применить при следующем запуске",
    description:
      "Unlink dialog choice, Render's: a cron job's choice: links (or unlinks) the group, rebuilds, and the next run uses it (w4/m740)",
  },
  "services.unlinkChoiceApply": {
    message: "Отвязать и применить при следующем запуске",
    description:
      "Unlink dialog choice, Render's: a cron job's choice: links (or unlinks) the group and the next run uses it (w4/m740)",
  },
  "services.unlinkChoiceOnly": {
    message: "Только отвязать",
    description:
      "Unlink dialog choice, Render's: links (or unlinks) the group with no deploy; the service takes it at its next deploy (w4/m740)",
  },
  "services.envGroupDelete": {
    message: "Удалить",
    description: "Env-groups action: delete the group",
  },
  "services.envGroupDeleteConfirmTitle": {
    message: "Удалить {name}?",
    description: "Env-group delete-confirmation dialog title",
  },
  "services.envGroupDeleteConfirmBody": {
    message:
      "Группа будет убрана из всех сервисов, к которым она привязана. Это действие нельзя отменить.",
    description: "Env-group delete-confirmation dialog body",
  },
  "services.envGroupCreateSuccess": {
    message: "{name} создана",
    description: "Toast on a successful env-group create",
  },
  "services.envGroupCreateError": {
    message: "Не удалось создать {name}",
    description: "Toast on a failed env-group create",
  },
  "services.envGroupDeleteSuccess": {
    message: "Группа удалена",
    description: "Toast on a successful env-group delete",
  },
  "services.envGroupDeleteError": {
    message: "Не удалось удалить группу",
    description: "Toast on a failed env-group delete",
  },
  "services.envGroupLinkSuccess": {
    message: "Группа привязана",
    description: "Toast on a successful env-group link",
  },
  "services.envGroupLinkError": {
    message: "Не удалось привязать группу",
    description: "Toast on a failed env-group link",
  },
  "services.envGroupUnlinkSuccess": {
    message: "Группа отвязана",
    description: "Toast on a successful env-group unlink",
  },
  "services.envGroupUnlinkError": {
    message: "Не удалось отвязать группу",
    description: "Toast on a failed env-group unlink",
  },
  "services.navSettings": {
    message: "Настройки",
    description: "Service-detail nav item (settings tab)",
  },
  "services.settingsNavigation": {
    message: "Разделы настроек",
    description: "Accessible label for the service settings section navigation",
  },
  "services.settingsDescription": {
    message:
      "Настройте название этого сервиса, размер инстанса и другие параметры.",
    description: "Settings tab card description",
  },
  "services.generalTitle": {
    message: "Общие",
    description:
      "Settings tab: first card heading, Render's 'General' section (w5/m52)",
  },
  "services.dataCenterHint": {
    message:
      "Где работает ваш сервис. Все ресурсы bex работают в этом дата-центре, независимо от региона, указанного при создании.",
    description:
      "Hint under the service Settings → General card's read-only Data center row, which replaces Render's Region row (w10/m1021, ADR128)",
  },
  "services.editRowSave": {
    message: "Сохранить изменения",
    description:
      "Shared editable-field row: save button shown while editing (Render parity)",
  },
  "services.editRowCancel": {
    message: "Отменить",
    description: "Shared editable-field row: cancel button shown while editing",
  },
  "services.editRowOptional": {
    message: "Необязательно",
    description:
      "Shared editable-field row: badge next to a label for an optional field",
  },
  "services.displayNameLabel": {
    message: "Название сервиса",
    description:
      "Settings tab row label for the mutable human-facing service name",
  },
  "services.displayNameHint": {
    message: "ID сервиса остаётся {id}; URL и инфраструктура не меняются.",
    description:
      "Settings tab explanation that a display-name change preserves identity",
  },
  "services.displayNameEdit": {
    message: "Изменить название сервиса",
    description: "Accessible label for the service-name edit button",
  },
  "services.displayNameSuccess": {
    message: "Сервис переименован в «{name}».",
    description: "Toast after setDisplayName succeeds",
  },
  "services.displayNameCleared": {
    message: "Пользовательское название сервиса сброшено.",
    description: "Toast after clearing displayName",
  },
  "services.displayNameRefreshFailed": {
    message:
      "Сервис переименован в «{name}», но эту страницу не удалось обновить. Повторите попытку или перезагрузите страницу, чтобы увидеть сохранённое название.",
    description:
      "Warning after a service rename committed but the page could not re-read the saved name; offers Try again",
  },
  "services.displayNameUnpublished": {
    message:
      "Новое название сохранено, но эта страница пока не смогла его показать. Нажмите «Повторить» в уведомлении или перезагрузите страницу, прежде чем изменять название снова.",
    description:
      "Why the service name row is locked after a rename saved but its re-read failed",
  },
  "services.displayNameError": {
    message: "Не удалось переименовать сервис. Попробуйте ещё раз.",
    description: "Toast after setDisplayName fails",
  },
  "services.settingsInstanceType": {
    message: "Тариф вычислений",
    description: "Settings tab row label for the App's current plan/tier",
  },
  "services.settingsNoInstanceType": {
    message: "Тариф вычислений не задан",
    description: "Settings tab state for an untiered (bare-CR) App",
  },
  "services.settingsUpdate": {
    message: "Изменить",
    description: "Settings tab link to the compute-plan picker",
  },
  "services.settingsMaxShutdownDelay": {
    message: "Макс. задержка остановки",
    description: "Settings row label for the graceful SIGTERM window",
  },
  "services.settingsMaxShutdownDelayHint": {
    message:
      "Ждать от 1 до 300 секунд после SIGTERM, прежде чем принудительно остановить процесс (по умолчанию 30).",
    description: "Settings row help for the shutdown-delay range",
  },
  "services.maxShutdownDelayDiskReason": {
    message:
      "Задержку остановки нельзя изменить для сервиса с постоянным диском.",
    description:
      "Settings hint replacing the range on a service with a disk (Render's rule, render.com/docs/disks); a link to the Disk tab follows",
  },
  "services.maxShutdownDelayDiskLink": {
    message: "Открыть диск",
    description:
      "Link after maxShutdownDelayDiskReason to the service's Disk tab",
  },
  "services.maxShutdownDelayEdit": {
    message: "Изменить макс. задержку остановки",
    description: "Accessible label for the shutdown-delay edit button",
  },
  "services.maxShutdownDelaySuccess": {
    message: "Макс. задержка остановки обновлена. Запущен новый деплой.",
    description: "Toast after setMaxShutdownDelay succeeds",
  },
  "services.maxShutdownDelayRangeError": {
    message: "Введите целое число секунд от {min} до {max}.",
    description:
      "Inline validation message for a max shutdown delay outside 1–300 or not a whole number (w4/494)",
  },
  "services.maxShutdownDelayError": {
    message: "Не удалось обновить макс. задержку остановки.",
    description: "Toast after setMaxShutdownDelay fails",
  },
  "services.settingsHealthChecksTitle": {
    message: "Проверки работоспособности",
    description: "Settings tab: Health Checks section card title",
  },
  "services.settingsHealthChecksDescription": {
    message:
      "Задайте HTTP-путь, который bex периодически опрашивает для мониторинга вашего сервиса.",
    description: "Settings tab: Health Checks section card description",
  },
  "services.settingsHealthCheckPath": {
    message: "Путь проверки работоспособности",
    description: "Settings tab: health-check path row label",
  },
  "services.settingsHealthCheckPathHint": {
    message:
      "HTTP-путь, который bex опрашивает, чтобы определить, работоспособен ли сервис; он должен отвечать 2xx или 3xx в течение 5 секунд, а 60 секунд подряд идущих сбоев перезапускают инстанс — укажите недорогой маршрут. Оставьте поле пустым, чтобы проверять только то, что процесс слушает свой порт — это правильный выбор, если у сервиса нет недорогого маршрута с ответом 2xx.",
    description: "Settings tab: health-check path row hint text",
  },
  "services.settingsHealthCheckPathPlaceholder": {
    message: "Пусто — проверять только порт",
    description: "Settings tab: health-check path input placeholder",
  },
  "services.settingsHealthCheckPathEdit": {
    message: "Изменить путь проверки работоспособности",
    description:
      "Settings tab: accessible label for the health-check path edit-pencil button",
  },
  "services.healthCheckPathSuccess": {
    message: "Путь проверки работоспособности обновлён. Запущен новый деплой.",
    description: "Toast after setHealthCheckPath succeeds",
  },
  "services.healthCheckPathError": {
    message: "Не удалось обновить путь проверки работоспособности.",
    description: "Toast after setHealthCheckPath fails",
  },
  "services.settingsPortTitle": {
    message: "Порт",
    description: "Settings tab: Port section card title",
  },
  "services.settingsPortDescription": {
    message:
      "Порт, который слушает ваш контейнер. bex направляет на него трафик и передаёт его как $PORT.",
    description: "Settings tab: Port section card description",
  },
  "services.settingsPort": {
    message: "Порт",
    description: "Settings tab: service port row label",
  },
  "services.settingsPortHint": {
    message:
      "Порт, который слушает ваш контейнер (по умолчанию {port}). bex направляет на него трафик и передаёт его как $PORT. Переменная окружения PORT у сервиса переопределяет его, как и на Render. Сохранение запускает новый деплой и перезапускает инстансы.",
    description: "Settings tab: service port row hint text",
  },
  "services.settingsPortDetected": {
    message: "Обнаружен: {port}",
    description:
      "Settings tab: port placeholder for a service whose serving port bex detected from the listener its process binds, while it names no port of its own (w8/338)",
  },
  "services.settingsPortDetectedHint": {
    message:
      "bex обнаружил, что ваш сервис слушает порт {port}, и направляет на него трафик. $PORT остаётся {defaultPort}, как и на Render. Введите порт, чтобы задать его явно: bex будет направлять на него трафик и передавать его как $PORT. Сохранение запускает новый деплой и перезапускает инстансы.",
    description:
      "Settings tab: service port row hint for a service serving on a detected port; PORT stays the default (w8/177, w8/267, w8/338)",
  },
  "services.settingsPortImageHint": {
    message:
      "Этот сервис берёт порты из инструкций EXPOSE своего образа. Порт, заданный здесь, выбирает основной слушатель — порт, на который bex направляет трафик, проверяет его работоспособность и передаёт как $PORT, — а остальные объявленные в образе TCP-порты остаются опубликованными. Очистите поле, чтобы снова использовать порт образа. Сохранение запускает новый деплой и перезапускает инстансы.",
    description:
      "Settings tab: service port row hint for an image-port service (a Docker-built or prebuilt-image web or private service) whose ports come from its image's EXPOSE instructions; a blank port returns it to the image's (w6/m148, w4/m243, w4/m323)",
  },
  "services.settingsPortEdit": {
    message: "Изменить порт",
    description:
      "Settings tab: accessible label for the service port edit-pencil button",
  },
  "services.portRangeError": {
    message: "Введите порт от {min} до {max}.",
    description:
      "Validation message for a port outside the range the container can bind",
  },
  "services.portSuccess": {
    message: "Порт обновлён. Выкатывается новый деплой.",
    description: "Toast after setPort succeeds",
  },
  "services.portError": {
    message: "Не удалось обновить порт.",
    description: "Toast after setPort fails",
  },
  "services.settingsNotificationsTitle": {
    message: "Уведомления",
    description: "Settings tab: Notifications section card title",
  },
  "services.settingsNotificationsDescription": {
    message:
      "Выберите, какие уведомления о деплоях получать для этого сервиса.",
    description: "Settings tab: Notifications section card description",
  },
  "services.notificationsLabel": {
    message: "Уведомления сервиса",
    description: "Settings tab: service notification policy label",
  },
  "services.notificationsHint": {
    message:
      "Выберите, какие уведомления получать для вашего сервиса. Эта настройка переопределяет настройки рабочего пространства по умолчанию.",
    description:
      "Settings tab: the service notification row's help, Render's words for every type but a cron job (w1/m1125)",
  },
  "services.notificationsLabelCron": {
    message: "Уведомления Cron Job",
    description:
      "Settings tab: a cron job's notification row label, Render's \"Cron Job Notifications\" (w1/m1125)",
  },
  "services.notificationsHintCron": {
    message:
      "Выберите, какие уведомления получать для вашего Cron Job. Эта настройка переопределяет настройки рабочего пространства по умолчанию.",
    description:
      "Settings tab: a cron job's notification row help, Render's words (w1/m1125)",
  },
  "services.notificationsEdit": {
    message: "Изменить уведомления сервиса",
    description: "Accessible label for the service-notifications edit button",
  },
  "services.notificationsEditCron": {
    message: "Изменить уведомления Cron Job",
    description:
      "Accessible label for a cron job's notification row edit button (w1/m1125)",
  },
  "services.notificationsOptionDefault": {
    message: "Использовать значение рабочего пространства ({level})",
    description:
      "Service notification option: inherit workspace default; {level} is the workspace's saved level (e.g. Only failure notifications)",
  },
  "services.notificationsOptionDefaultUnknown": {
    message: "Использовать значение рабочего пространства",
    description:
      "Service notification option: inherit workspace default, while the workspace level is loading or unreadable",
  },
  "services.notificationsOptionAll": {
    message: "Все уведомления",
    description: "Service notification option: all lifecycle mail",
  },
  "services.notificationsOptionFailure": {
    message: "Только уведомления о сбоях",
    description: "Service notification option: failures only",
  },
  "services.notificationsOptionNone": {
    message: "Нет",
    description: "Service notification option: no mail",
  },
  "services.notificationsSuccess": {
    message: "Настройка уведомлений сервиса обновлена.",
    description: "Toast after notification policy update succeeds",
  },
  "services.notificationsError": {
    message: "Не удалось обновить настройку уведомлений сервиса.",
    description: "Toast after notification policy update fails",
  },
  "services.notifyOnFailLabel": {
    message: "Уведомления о сбоях деплоя",
    description: "Settings tab: notifyOnFail row label",
  },
  "services.notifyOnFailHint": {
    message:
      "По умолчанию действует личная настройка уведомлений каждого участника; для этого сервиса вы можете принудительно включить или выключить их.",
    description: "Settings tab: notifyOnFail row hint text",
  },
  "services.notifyOnFailOptionDefault": {
    message: "Использовать настройку участника",
    description: "notifyOnFail select option: default",
  },
  "services.notifyOnFailOptionNotify": {
    message: "Всегда уведомлять",
    description: "notifyOnFail select option: notify",
  },
  "services.notifyOnFailOptionIgnore": {
    message: "Никогда не уведомлять",
    description: "notifyOnFail select option: ignore",
  },
  "services.notifyOnFailSuccess": {
    message: "Настройка уведомлений обновлена.",
    description: "Toast after setNotifyOnFail succeeds",
  },
  "services.notifyOnFailError": {
    message: "Не удалось обновить настройку уведомлений.",
    description: "Toast after setNotifyOnFail fails",
  },
  "services.planPickerTitle": {
    message: "Тариф вычислений",
    description:
      "Accessible name of the Compute section's plan cards, shown after Edit (w6/m483)",
  },
  "services.computeTitle": {
    message: "Вычисления",
    description:
      "Compute page: title of the section holding the service's compute plan (Render: 'Under Compute, click Edit', w6/m483)",
  },
  "services.computeStaticSiteNoPlan": {
    message:
      "Static Site не запускает вычислительный инстанс, поэтому у него нет вычислительного плана.",
    description:
      "Compute page: a static site's Compute section in place of its plan and Edit; bex-api refuses a static site a plan (w4/840)",
  },
  "services.computePlanEdit": {
    message: "Изменить",
    description:
      "Compute section button that opens the compute plan cards (w6/m483)",
  },
  "services.planPickerFreeGroup": {
    message: "Бесплатные",
    description:
      "Plan-picker section label separating the Free tier from paid tiers",
  },
  "services.planPickerFreeSmtp": {
    message:
      "Бесплатные сервисы не могут отправлять почту через SMTP-порты 25, 465 и 587.",
    description:
      "Plan picker note under the Free group: free instances are refused outbound SMTP, as on Render (w8/m127)",
  },
  "services.planPickerFreeLimits": {
    message:
      "Бесплатные инстансы засыпают после периодов простоя. Они не поддерживают доступ по SSH, масштабирование, разовые задания и постоянные диски.",
    description:
      "Render's Free note on the web service plan pickers (its `freePlanNotice` for servers, without Render's \"one-off jobs\", which bex does not offer): beside the Free group's SMTP note on the Compute page, above the plan list on the create page with Free chosen (w4/m727)",
  },
  "services.freeSpinDownNotice": {
    message:
      "Ваш бесплатный инстанс засыпает при простое, из-за чего запросы могут задерживаться на 50 секунд и более.",
    description:
      "Render's notice at the top of a Free, not suspended web service's Events and Deploys pages (component `qN` in Render's dashboard bundle, w4/m727)",
  },
  "services.freeSpinDownUpgrade": {
    message: "Повысить тариф",
    description:
      "The spin-down notice's action, Render's \"Upgrade now\": opens the service's Compute page (w4/m727)",
  },
  "services.freeUsageNotice": {
    message: "Посмотрите {link}.",
    description:
      "Render's notice on a Free service's Settings → General, under its compute plan. {link} is services.freeUsageNoticeLink, a link to the Billing page's included usage. Render's sentence goes on \", or learn about free service limits\" with a link to its Free docs page, which bex's docs do not have yet (w4/m727)",
  },
  "services.freeUsageNoticeLink": {
    message: "оставшийся бесплатный лимит",
    description:
      "The link in services.freeUsageNotice, Render's \"remaining free usage\": the Billing page's included usage (w4/m727)",
  },
  "services.planPickerPaidSmtp": {
    message:
      "Платные сервисы могут отправлять почту через порт 587 или 2525 с STARTTLS. Порты 25 и 465 недоступны ни на одном тарифе.",
    description:
      "Plan picker note under the Paid group: outbound SMTP ports paid services may use (w8/m127)",
  },
  "services.planPickerLegacyFreeWorker": {
    message:
      "Этот Background Worker работает на бесплатном тарифе, который Background Worker больше не могут использовать. Он продолжает работать. Выбор платного тарифа вычислений переведёт его с бесплатного тарифа, и вернуться на него будет нельзя.",
    description:
      "Plan picker notice: this legacy service type is still on Free, which is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerUntieredWorker": {
    message:
      "У этого Background Worker нет тарифа вычислений, а бесплатный тариф для Background Worker больше недоступен. Он продолжает работать. Выберите платный тариф вычислений, чтобы задать его.",
    description:
      "Plan picker notice: this service type has no compute plan, and Free is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerLegacyFreePrivateService": {
    message:
      "Этот Private Service работает на бесплатном тарифе, который Private Service больше не могут использовать. Он продолжает работать. Выбор платного тарифа вычислений переведёт его с бесплатного тарифа, и вернуться на него будет нельзя.",
    description:
      "Plan picker notice: this legacy service type is still on Free, which is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerUntieredPrivateService": {
    message:
      "У этого Private Service нет тарифа вычислений, а бесплатный тариф для Private Service больше недоступен. Он продолжает работать. Выберите платный тариф вычислений, чтобы задать его.",
    description:
      "Plan picker notice: this service type has no compute plan, and Free is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerLegacyFreeCronJob": {
    message:
      "Этот Cron Job работает на бесплатном тарифе, который Cron Job больше не могут использовать. Он продолжает работать. Выбор платного тарифа вычислений переведёт его с бесплатного тарифа, и вернуться на него будет нельзя.",
    description:
      "Plan picker notice: this legacy service type is still on Free, which is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerUntieredCronJob": {
    message:
      "У этого Cron Job нет тарифа вычислений, а бесплатный тариф для Cron Job больше недоступен. Он продолжает работать. Выберите платный тариф вычислений, чтобы задать его.",
    description:
      "Plan picker notice: this service type has no compute plan, and Free is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerPaidGroup": {
    message: "Платные",
    description: "Plan-picker section label for the paid tier ladder",
  },
  "services.planCurrent": {
    message: "Текущий",
    description:
      "Plan picker: badge on the instance type the service is on now",
  },
  "services.planPickerCancel": {
    message: "Отменить",
    description: "Plan-picker footer button: discard the selection",
  },
  "services.planPickerSave": {
    message: "Сохранить",
    description:
      'Compute section footer button: confirm the plan change ("Select a new compute plan and click Save", render.com/docs/compute-plans)',
  },
  "services.reviewComputeLead": {
    message: "Проверьте выбранные параметры вычислений.",
    description:
      "Service and cron job plan review: the lead of a compute plan change's review (Render's copy, w3/132)",
  },
  "services.reviewAdditionalInstances": {
    message: "Дополнительные инстансы",
    description:
      "Service plan review: label of the line item pricing every fixed instance beyond the first (Render's copy, w3/132)",
  },
  "services.reviewInstanceCount_one": {
    message: "{count} инстанс",
    description:
      "Service plan review: the Additional instances line's figure, the count of instances beyond the first (Render's copy, w3/132)",
  },
  "services.reviewInstanceCount_few": {
    message: "{count} инстанса",
    description:
      "Service plan review: the Additional instances line's figure, the count of instances beyond the first (Render's copy, w3/132)",
  },
  "services.reviewInstanceCount_many": {
    message: "{count} инстансов",
    description:
      "Service plan review: the Additional instances line's figure, the count of instances beyond the first (Render's copy, w3/132)",
  },
  "services.reviewInstanceCount_other": {
    message: "{count} инстанса",
    description:
      "Service plan review: the Additional instances line's figure, the count of instances beyond the first (Render's copy, w3/132)",
  },
  "services.reviewUpdateCompute": {
    message: "Обновить вычисления",
    description:
      "Service and cron job plan review: the button that applies a compute plan change (Render's copy, w3/132)",
  },
  "services.reviewPreDeployDisabled": {
    message:
      "При переходе на бесплатный тариф вычислений команда перед деплоем вашего сервиса будет отключена (она доступна только на платных тарифах вычислений).",
    description:
      "Service plan review: the warning shown when a paid service with a pre-deploy command moves to Free, which clears the command (Render's copy, its ServerUpdatePlan dialog, w4/762)",
  },
  "services.instanceTypePausedReason": {
    message:
      "«{name}» временно недоступен; выберите {largest} или меньший тариф вычислений.",
    description:
      "A paused compute plan's tooltip and screen-reader reason, composed in the dashboard's language from the tier and the largest still offered; matches bex-api's English unavailableReason (w4/552)",
  },
  "services.createFieldPlanCronHint": {
    message:
      "Cron Job оплачивается посекундно на время выполнения запуска. Минимальная плата — ${minimum} в месяц за каждый Cron Job.",
    description:
      "Under the create form's compute plans for a cron job, which are priced per minute of run time (w4/546); minimum is the cron job minimum in USD without the currency symbol (w9/m448)",
  },
  "services.planPickerSuccess": {
    message: "Тариф вычислений изменён на {name}",
    description: "Toast on a successful plan change",
  },
  "services.planPickerError": {
    message: "Не удалось изменить тариф вычислений. Попробуйте ещё раз.",
    description: "Toast on a failed plan change",
  },
  "services.planPickerErrorTitle": {
    message: "Не удалось загрузить тарифы вычислений",
    description: "Plan-picker error state title (instanceTypes query failed)",
  },
  "services.planPickerErrorBody": {
    message:
      "Запрос к bex-api не удался. Проверьте подключение и повторите попытку.",
    description: "Plan-picker error state body",
  },
  "services.domainsTitle": {
    message: "Пользовательские домены",
    description: "Settings tab custom-domains section title",
  },
  "services.domainsDescription": {
    message:
      "Направьте принадлежащие вам пользовательские домены на этот сервис.",
    description: "Settings tab custom-domains section description",
  },
  "services.domainColName": {
    message: "Название",
    description: "Custom-domains table column header (the FQDN)",
  },
  "services.domainColVerified": {
    message: "Статус проверки",
    description: "Custom-domains table column header (DNS verification)",
  },
  "services.domainColCertificate": {
    message: "Статус сертификата",
    description:
      "Custom-domains table column header (TLS certificate serving state)",
  },
  "services.domainColActions": {
    message: "Действия",
    description:
      "Custom-domains table actions column header (screen-reader only)",
  },
  "services.domainVerified": {
    message: "Проверен",
    description:
      "Custom-domains status badge: DNS or TLS verification is complete",
  },
  "services.domainWaitingForDns": {
    message: "Ожидание DNS",
    description:
      "Custom-domains Verified Status badge while the traffic DNS record does not point at the service yet (Render's word, w4/m968)",
  },
  "services.domainVerificationError": {
    message: "Ошибка проверки",
    description:
      "Custom-domains Verified Status badge once a check found a conflicting record or left the domain unverified (Render's word, w4/m968)",
  },
  "services.domainWaitingForVerification": {
    message: "Ожидание проверки",
    description:
      "Custom-domains Certificate Status badge while the domain's DNS is not verified (Render's word, w4/m968)",
  },
  "services.domainCertPending": {
    message: "Сертификат ожидается",
    description:
      "Custom-domains Certificate Status badge while the TLS certificate is being issued (Render's word, w4/m968)",
  },
  "services.domainCertIssued": {
    message: "Сертификат выпущен",
    description:
      "Custom-domains Certificate Status badge once the TLS certificate is issued (Render's word, w4/m968)",
  },
  "services.domainCertError": {
    message: "Ошибка сертификата",
    description:
      "Custom-domains Certificate Status badge when TLS issuance failed (Render's word, w4/m968)",
  },
  "services.domainVerify": {
    message: "Проверить",
    description:
      "Tooltip of a custom domain's Verify control and the DNS details' button, on an unverified domain (Render's word, w4/m968)",
  },
  "services.domainRetryVerification": {
    message: "Повторить проверку",
    description:
      "Tooltip of a custom domain's Verify control and the DNS details' button once verification or the certificate failed (Render's words, w4/m968)",
  },
  "services.domainVerifying": {
    message: "Проверка...",
    description:
      "Tooltip of a custom domain's Verify control while its check runs (Render's word, w4/m968)",
  },
  "services.domainVerifyAria": {
    message: "{action} ({domain})",
    description:
      "Accessible name of a custom domain's Verify control: its tooltip (Verify, Retry Verification or Verifying...) and the domain it checks (w4/m968)",
  },
  "services.domainViewDnsDetails": {
    message: "Показать настройки DNS",
    description:
      "Custom-domain row menu item that opens the domain's DNS details (Render's words, w4/m968)",
  },
  "services.domainRemove": {
    message: "Удалить домен",
    description:
      "Custom-domain row menu item that removes the domain; absent on the redirecting half of a www/apex pair (Render's words, w4/m968)",
  },
  "services.domainDnsRecordsTitle": {
    message: "DNS-записи пользовательского домена",
    description:
      "Title of a verified custom domain's DNS details dialog (Render's words, w4/m968)",
  },
  "services.domainDnsVerifyTitle": {
    message: "Добавить пользовательский домен",
    description:
      "Title of the Add Custom Domain dialog and of an unverified custom domain's DNS details (Render's words, w4/m968, w4/m989)",
  },
  "services.domainDnsVerifyDescription": {
    message: "Проверьте новый домен для вашего сервиса.",
    description:
      "Description of the Add Custom Domain dialog and of an unverified custom domain's DNS details (Render's words, w4/m968, w4/m989)",
  },
  "services.domainClose": {
    message: "Закрыть",
    description:
      "Button closing a custom domain's DNS details dialog (w4/m968)",
  },
  "services.domainNotVerifiedNotice": {
    message: "Не удалось проверить {name}",
    description:
      "DNS details notice once a check left the domain unverified; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainCheckRecords": {
    message:
      "Проверьте, что DNS-записи указаны верно, и следуйте особым инструкциям для {aaaa} и {caa}.",
    description:
      "DNS details troubleshooting line; aaaa and caa are links to the custom-domains docs (Render's words, w4/m968)",
  },
  "services.domainAaaaRecords": {
    message: "записей AAAA",
    description:
      "Link text inside services.domainCheckRecords to the docs on AAAA records (w4/m968)",
  },
  "services.domainCaaRecords": {
    message: "записей CAA",
    description:
      "Link text inside services.domainCheckRecords to the docs on CAA records (w4/m968)",
  },
  "services.domainPropagationSupport": {
    message:
      "Изменения DNS могут {propagate} 24 часа или дольше. Если проблема не исчезнет, {support}.",
    description:
      "DNS details troubleshooting line after a failed check (Render's words, w4/m968)",
  },
  "services.domainPropagateLink": {
    message: "распространяться",
    description:
      "Link text for {propagate} in the DNS details line; opens the custom-domains docs section on speeding up verification (w4/848)",
  },
  "services.domainPropagation": {
    message: "Изменения DNS могут распространяться 24 часа или дольше.",
    description:
      "DNS details notice, in bold, while a domain waits for its DNS (Render's words, w4/m968)",
  },
  "services.domainReturnAnyTime": {
    message:
      "Вы можете вернуться на эту страницу в любой момент, чтобы завершить проверку.",
    description:
      "DNS details notice while a domain waits for its DNS (Render's words, w4/m968)",
  },
  "services.domainVerifiedNotice": {
    message: "Домен {name} проверен",
    description:
      "DNS details notice once the domain is verified; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainCertFailedNotice": {
    message: "Не удалось выпустить сертификат для {name}",
    description:
      "DNS details notice when TLS issuance failed; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainCertIssuingNotice": {
    message: "Выпускаем сертификат для {name}",
    description:
      "DNS details notice while the TLS certificate is issued; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainCertIssuedNotice": {
    message: "Сертификат для {name} выпущен",
    description:
      "DNS details notice once the TLS certificate is issued; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainReadDocs": {
    message: "Читать документацию",
    description:
      "Button in a DNS details notice that opens the custom-domains docs (Render's words, w4/m968)",
  },
  "services.domainRemoveTitle": {
    message: "Удалить пользовательский домен",
    description:
      "Title and confirm button of the typed custom-domain removal (Render's words, w4/m968)",
  },
  "services.domainRemoveVerifyingSupport": {
    message:
      "Если проверка домена длится неожиданно долго, {support}, прежде чем удалять его.",
    description:
      "Removal dialog, an unverified domain: first line (Render's words, w4/m968)",
  },
  "services.domainRemoveVerifyingDelay": {
    message:
      "Проверка DNS-записей может занять 24 часа или дольше. Если удалить домен и добавить его снова, процесс может затянуться.",
    description:
      "Removal dialog, an unverified domain: second line (Render's words, w4/m968)",
  },
  "services.domainRemoveIssuingSupport": {
    message:
      "Если TLS-сертификат для домена выпускается неожиданно долго, {support}, прежде чем удалять домен.",
    description:
      "Removal dialog, a verified domain whose certificate is not issued: first line (Render's words, w4/m968)",
  },
  "services.domainRemoveIssuingDelay": {
    message:
      "Выпуск сертификата может занять час или дольше. Если удалить домен и добавить его снова, процесс может затянуться.",
    description:
      "Removal dialog, a verified domain whose certificate is not issued: second line (Render's words, w4/m968)",
  },
  "services.domainRemoveConfirmNamed": {
    message: "Вы уверены, что хотите удалить домен {name}?",
    description:
      "Removal dialog, a domain not yet serving: last line; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainRemoveStopsServing": {
    message: "bex перестанет обслуживать все запросы к {name}.",
    description:
      "Removal dialog, a domain with an issued certificate: first line; name is the domain, in bold (Render's words with bex for Render, w4/m968)",
  },
  "services.domainRemoveConfirm": {
    message: "Вы уверены, что хотите удалить этот домен?",
    description:
      "Removal dialog, a domain with an issued certificate: last line (Render's words, w4/m968)",
  },
  "services.domainRemovePartner": {
    message:
      "{sibling}, который перенаправляет на этот домен, будет удалён вместе с ним.",
    description:
      "Removal dialog, a domain whose auto-added www/apex partner redirects to it: bex-api removes the partner too; sibling is the partner, in bold (w4/m968)",
  },
  "services.domainRemoveDnsAdvice": {
    message:
      "В целях безопасности рекомендуем также удалить все DNS-записи этого домена, указывающие на bex.",
    description:
      "Removal dialog: the advice to remove the domain's DNS records (Render's words with bex for Render, w4/m968)",
  },
  "services.domainRemoveSudoPrompt": {
    message: "Введите {phrase} ниже для подтверждения.",
    description:
      "Removal dialog: the instruction naming the exact sudo remove <name> phrase (rendered bold by SudoCommandField, w4/m968)",
  },
  "services.domainCertRefreshRequested": {
    message: "Запрошено обновление сертификата для {name}",
    description:
      "Toast when Verify on a verified domain asked for its certificate again (Render's words, w4/m968)",
  },
  "services.domainCertRefreshError": {
    message: "Не удалось обновить сертификат для {name}. Попробовать снова?",
    description:
      "Toast when Verify on a verified domain failed (Render's words, w4/m968)",
  },
  "services.domainsLoadError": {
    message:
      "К сожалению, не удалось загрузить пользовательские домены этого сервиса. Обновите страницу, чтобы попробовать снова.",
    description:
      "Custom-domains section when the list cannot be read (Render's words, w4/m968)",
  },
  "services.domainActionsMenu": {
    message: "Действия для {domain}",
    description: "Accessible label for the per-domain actions trigger",
  },
  "services.domainCancel": {
    message: "Отменить",
    description: "Custom-domains dialog cancel button",
  },
  "services.domainAdd": {
    message: "Добавить пользовательский домен",
    description: "Custom-domains button to open the add-domain dialog",
  },
  "services.domainPlaceholder": {
    message: "www.example.com",
    description: "Add-domain FQDN input placeholder",
  },
  "services.domainInvalid": {
    message: "Должно быть действительным доменным именем",
    description:
      "Add Custom Domain validation message for a name that is not a domain (Render's words, w4/m989)",
  },
  "services.domainAddButton": {
    message: "Добавить домен",
    description: "Add-domain dialog submit button",
  },
  "services.domainStepChooseName": {
    message: "Выберите доменное имя",
    description:
      "First step of the Add Custom Domain stepper (Render's words, w4/m989)",
  },
  "services.domainStepAddDns": {
    message: "Добавьте DNS-записи",
    description:
      "Second step of the Add Custom Domain stepper, shown in an unverified domain's DNS details (Render's words, w4/m989)",
  },
  "services.domainSetupProgress": {
    message: "Ход настройки домена",
    description:
      "Accessible name of the Add Custom Domain stepper (Render's words, w4/m989)",
  },
  "services.domainStepCompleted": {
    message: "Завершено",
    description:
      "Screen-reader note after a completed step of the Add Custom Domain stepper (w4/m989)",
  },
  "services.domainNameLabel": {
    message: "Доменное имя",
    description:
      "Label of the Add Custom Domain dialog's field (Render's words, w4/m989)",
  },
  "services.domainRequired": {
    message: "Обязательное поле",
    description:
      "Add Custom Domain validation message for an empty field (Render's word, w4/m989)",
  },
  "services.domainRedirectPreview": {
    message: "bex {redirect} {from} на {to}",
    description:
      "Add Custom Domain dialog, before submit, for an apex or www name: the www/apex redirect the add will create; redirect is services.domainRedirectLink, linked to the custom-domains docs, and from and to are domain names (Render's words with bex for Render, w4/m989)",
  },
  "services.domainRedirectLink": {
    message: "перенаправит",
    description:
      "The linked verb inside services.domainRedirectPreview (Render's word, w4/m989)",
  },
  "services.domainPairRecords": {
    message:
      "Чтобы проверить корневой домен и поддомен {www}, добавьте эти две DNS-записи.",
    description:
      "DNS details of a www/apex pair not yet verified: the line above both domains' records; www is the word www in code style (Render's words, w4/m989)",
  },
  "services.domainPairRecordsVerified": {
    message:
      "Мы проверили корневой домен и поддомен {www} по этим двум DNS-записям.",
    description:
      "DNS details of a verified www/apex pair: the line above both domains' records; www is the word www in code style (Render's words, w4/m989)",
  },
  "services.domainSearch": {
    message: "Поиск доменов",
    description:
      "Custom Domains list: the search field's placeholder and name (Render's words, w4/m989)",
  },
  "services.domainSearchClear": {
    message: "Очистить поиск",
    description:
      "Custom Domains list: the search field's clear button, for assistive tech (w4/m989)",
  },
  "services.domainNoMatch": {
    message: "Нет доменов, соответствующих поиску.",
    description:
      "Custom Domains list when the search matches no domain (Render's words, w4/m989)",
  },
  "services.domainResetSearch": {
    message: "Сбросить поиск",
    description:
      "Custom Domains list: the link that clears a search that matched nothing (Render's words, w4/m989)",
  },
  "services.domainAddPairSuccess": {
    message: "Добавлены {name} и {sibling}",
    description:
      "Toast on a custom-domain add that auto-paired its www/apex sibling (w4/618)",
  },
  "services.domainAddSuccess": {
    message: "Добавлен {name}",
    description: "Toast on a successful custom-domain add",
  },
  "services.domainAddError": {
    message: "Не удалось добавить {name}",
    description: "Toast on a failed custom-domain add",
  },
  "services.domainAddConflict": {
    message: "{name} уже используется другим сервисом",
    description:
      "Toast when a custom-domain add is rejected because the host is registered on another service (409)",
  },
  "services.domainAddConflictHolder": {
    message:
      "Этот домен уже используется сервисом {service}. Удалите его из этого сервиса и попробуйте ещё раз.",
    description:
      "Inline error in the Add Custom Domain dialog when another service in the workspace already holds the domain (Render's sentence); {service} is that service's name, linked to its page",
  },
  "services.domainAddReserved": {
    message: "{name} — зарезервированное имя хоста платформы",
    description:
      "Toast when a custom-domain add is rejected because the host is a platform-owned name (400)",
  },
  "services.domainAddOwnPlatformHost": {
    message:
      "{name} уже является поддоменом платформы этого сервиса, поэтому его нельзя добавить как пользовательский домен",
    description:
      "Toast when a custom-domain add names the service's own platform subdomain (400 CUSTOM_DOMAIN_OWN_PLATFORM_HOST, w4/558)",
  },
  "services.domainAddPaymentRequired": {
    message:
      "{name} превысит число пользовательских доменов, включённых в ваш тариф. Добавьте способ оплаты, чтобы добавить его.",
    description:
      "Inline error in the Add Custom Domain dialog when the add would be charged past the plan's included custom domains and the workspace has no payment method (402 payment_info_required, w33/m919); followed by an Open Billing link",
  },
  "services.domainLimitBanner": {
    message:
      "Вы использовали {used} {customDomains}, включённых в план вашего воркспейса.",
    description:
      "Render's Custom Domains usage line once every included domain is used (w4/m967); {used} is the bold 'N / N', {customDomains} the linked domainLimitDocsLink",
  },
  "services.domainLimitBannerExtra": {
    message:
      "Вы использовали {used} {customDomains}, включённых в план вашего воркспейса, и ещё {extra}.",
    description:
      "Usage line with domains past the plan while bex charges none for them (w4/m967); {extra} is how many more, bold",
  },
  "services.domainLimitBannerExtraPriced": {
    message:
      "Вы использовали {used} {customDomains}, включённых в план вашего воркспейса, и ещё {extra} по {price} в месяц за каждый.",
    description:
      "Usage line with domains past the plan and their price (w4/m967); {price} is a dollar amount like $0.175, bold",
  },
  "services.domainLimitDocsLink": {
    message: "пользовательских доменов",
    description:
      "Link text inside the custom-domain usage line, to the custom domains docs (w4/m967)",
  },
  "services.domainLimitHelp": {
    message: "Об использовании пользовательских доменов",
    description:
      "Accessible name of the help button beside the custom-domain usage line (w4/m967)",
  },
  "services.domainLimitWorkspace": {
    message: "Этот воркспейс",
    description:
      "Popover title when the workspace's name is not loaded (w4/m967)",
  },
  "services.domainLimitServicesHeading": {
    message: "Пользовательские домены есть у следующих сервисов:",
    description:
      "Custom-domain popover: heading of the list of services that have custom domains (w4/m967)",
  },
  "services.domainLimitServiceCount_one": {
    message: "({count} домен)",
    description:
      "Custom-domain popover: how many custom domains a listed service has (w4/m967)",
  },
  "services.domainLimitServiceCount_few": {
    message: "({count} домена)",
    description:
      "Custom-domain popover: how many custom domains a listed service has (w4/m967)",
  },
  "services.domainLimitServiceCount_many": {
    message: "({count} доменов)",
    description:
      "Custom-domain popover: how many custom domains a listed service has (w4/m967)",
  },
  "services.domainLimitServiceCount_other": {
    message: "({count} домена)",
    description:
      "Custom-domain popover: how many custom domains a listed service has (w4/m967)",
  },
  "services.domainLimitMoreServices": {
    message: "и другие сервисы",
    description:
      "Custom-domain popover: shown after the first ten services (w4/m967)",
  },
  "services.domainLimitPrice": {
    message: "Дополнительные пользовательские домены стоят {price} в месяц.",
    description:
      "Custom-domain popover: what each domain past the plan costs; {price} is a dollar amount, bold (w4/m967)",
  },
  "services.domainLimitUpgrade": {
    message:
      "Перейдите на более высокий план воркспейса, чтобы получить больше включённых доменов.",
    description: "Custom-domain popover on Hobby and Pro (w4/m967)",
  },
  "services.domainAdditionalChargesTitle": {
    message: "Дополнительные расходы",
    description:
      "Add Custom Domain dialog: heading of Render's Additional Charges box (w4/m967)",
  },
  "services.domainAdditionalCharges": {
    message:
      "Вы использовали {used} пользовательских доменов, включённых в план вашего воркспейса. Этот домен будет стоить {price} в месяц.",
    description:
      "Add Custom Domain dialog: the domain about to be added will be charged; {used} is the bold 'N / N', {price} a dollar amount (w4/m967)",
  },
  "services.domainRefusedPayment": {
    message:
      "Чтобы добавить больше пользовательских доменов, вашему воркспейсу нужен способ оплаты.",
    description:
      "Replaces the Add button when an add would need a payment method (PAYMENT_METHOD_REQUIRED, w4/m967); followed by an Open Billing link",
  },
  "services.domainRefusedBilling": {
    message:
      "Сейчас вашему воркспейсу нельзя выставить счёт за дополнительные пользовательские домены.",
    description:
      "Replaces the Add button when billing refuses an add (BILLING_BLOCKED, w4/m967); followed by an Open Billing link",
  },
  "services.domainRefusedPaymentAdmin": {
    message:
      "Чтобы добавить больше пользовательских доменов, сначала добавьте карту в воркспейс.",
    description:
      "Popover of a refused Add Custom Domain button, to a billing manager: a payment method is needed (w4/m967)",
  },
  "services.domainRefusedPaymentMember": {
    message:
      "Чтобы добавить больше пользовательских доменов, попросите администратора воркспейса добавить способ оплаты.",
    description:
      "Popover of a refused Add Custom Domain button, to a member who cannot manage billing (w4/m967)",
  },
  "services.domainRefusedPaymentCta": {
    message: "Добавить карту",
    description:
      "Button in the refused-add popover that opens Billing to add a card (w4/m967)",
  },
  "services.domainRefusedBillingAdmin": {
    message:
      "Сейчас вашему воркспейсу нельзя выставить счёт за дополнительные пользовательские домены. Проверьте настройки оплаты или {support}, если проблема сохраняется.",
    description:
      "Popover of a refused Add Custom Domain button under billing enforcement, to a billing manager (w4/m967)",
  },
  "services.domainRefusedBillingMember": {
    message:
      "Сейчас вашему воркспейсу нельзя выставить счёт за дополнительные пользовательские домены. Попросите администратора воркспейса проверить настройки оплаты.",
    description:
      "Popover of a refused Add Custom Domain button under billing enforcement, to a member (w4/m967)",
  },
  "services.domainRefusedBillingCta": {
    message: "Открыть оплату",
    description:
      "Button in the refused-add popover that opens Billing (w4/m967)",
  },
  "services.domainDeletePairSuccess": {
    message: "Удалены {name} и {sibling}",
    description:
      "Toast on a custom-domain delete that also removed its auto-paired sibling (w4/618)",
  },
  "services.domainDeleteSuccess": {
    message: "Удалён {name}",
    description: "Toast on a successful custom-domain delete",
  },
  "services.domainDeleteError": {
    message: "Не удалось удалить {name}",
    description: "Toast on a failed custom-domain delete",
  },
  "services.domainPropagateNote": {
    message: "DNS и TLS-сертификат распространяются в фоновом режиме.",
    description:
      "Toast description after a custom-domain add (async convergence)",
  },
  "services.domainDnsSubdomainGuidance": {
    message:
      "Создайте эту запись в зоне {zone} у вашего DNS-провайдера. Host указывается относительно этой зоны. Проверка и выпуск TLS-сертификата произойдут автоматически, как только запись начнёт разрешаться.",
    description:
      "Guidance line above the DNS record for a subdomain — names the zone Host is relative to (w4/092)",
  },
  "services.domainDnsWildcardChallenge": {
    message:
      "Для домена с подстановочным символом (wildcard) нужна также эта запись. Она позволяет bex выпускать и продлевать TLS-сертификат домена.",
    description:
      "Above a wildcard custom domain's second DNS record, its _acme-challenge CNAME (w4/m326; Render's docs say it enables certificate issuance and renewal)",
  },
  "services.domainDnsApexFallback": {
    message:
      "Нет ALIAS/ANAME или CNAME flattening? Создайте вместо этого эту A-запись для @. Она направляет корневой домен на IP балансировщика нагрузки bex.",
    description:
      "A-record fallback under an apex domain's DNS instructions, shown with the one committed edge address, bex's load balancer IP, as Render's DNS pages name 216.24.57.1 (w4/740)",
  },
  "services.domainDnsAaaaHint": {
    message:
      "Удалите все существующие записи AAAA (IPv6) для вашего домена, чтобы трафик и проверка сертификата доходили до bex.",
    description:
      "Under every custom domain's DNS records: Render's DNS guides tell tenants to remove existing AAAA records (w6/237; the bex-domains CLI skill says the same)",
  },
  "services.domainDnsCaaHint": {
    message:
      "Если у вашего домена есть CAA-записи, добавьте записи для центров сертификации bex: Let's Encrypt (letsencrypt.org) и Google Trust Services (pki.goog). Для wildcard-домена также нужна запись issuewild для каждого из них.",
    description:
      "Under every custom domain's DNS records: the CAA values bex's two certificate authorities need, as Render's custom-domains page names its own (w21/m618; the bex-domains CLI skill says the same)",
  },
  "services.domainDnsApexGuidance": {
    message:
      "Корневые домены не могут использовать обычный CNAME — создайте эту запись ALIAS/ANAME (или CNAME flattening) в зоне {zone} (@ означает корень зоны). Проверка и TLS произойдут автоматически, как только запись начнёт разрешаться, а редирект www ↔ корневой домен bex настроит за вас.",
    description:
      "Guidance line above the DNS record for an apex domain — names the zone Host is relative to (w4/092)",
  },
  "services.domainRecordType": {
    message: "Тип",
    description: "Label for the DNS record type field (CNAME/ALIAS)",
  },
  "services.domainRecordHost": {
    message: "Host",
    description: "Label for the DNS record host/name field",
  },
  "services.domainRecordTarget": {
    message: "Target",
    description: "Label for the DNS record target/value field",
  },
  "services.domainCopyHost": {
    message: "Копировать host ({type}) для {domain}",
    description: "Accessible label for copying a DNS host field",
  },
  "services.domainCopyTarget": {
    message: "Копировать target ({type}) для {domain}",
    description: "Accessible label for copying a DNS target/value field",
  },
  "services.domainDnsUnavailable": {
    message:
      "Цель DNS пока недоступна — проверьте снова, когда сервис будет запущен.",
    description: "Shown when the backend couldn't derive the DNS record target",
  },
  "services.domainCopied": {
    message: "Скопировано в буфер обмена",
    description: "Toast when a DNS record value is copied",
  },
  "services.domainCopyError": {
    message: "Не удалось скопировать в буфер обмена",
    description: "Toast when copying a DNS record value fails",
  },
  "services.domainRedirectsTo": {
    message: "перенаправляет на {canonical}",
    description:
      "Note under an auto-paired sibling domain showing its canonical redirect target",
  },
  "services.domainVerifySuccess": {
    message: "{name} проверен",
    description:
      "Toast when Verify verified the domain (Render's words, w4/m968)",
  },
  "services.domainVerifyError": {
    message: "Не удалось проверить {name}. Попробовать снова?",
    description:
      "Toast when Verify on an unverified domain failed (Render's words, w4/m968)",
  },
  "services.platformSubdomainTitle": {
    message: "Поддомен платформы",
    description: "Settings tab platform-subdomain section title",
  },
  "services.platformSubdomainDescription": {
    message:
      "Если включено, ваш сервис остаётся доступным на поддомене платформы в дополнение ко всем пользовательским доменам. Отключите, чтобы обслуживать только через пользовательские домены.",
    description: "Settings tab platform-subdomain section description",
  },
  "services.platformSubdomainEnabled": {
    message: "Включён",
    description: "Platform-subdomain toggle label when the subdomain is active",
  },
  "services.platformSubdomainDisabled": {
    message: "Отключён",
    description:
      "Platform-subdomain toggle label when the subdomain is disabled",
  },
  "services.platformSubdomainPending": {
    message: "URL платформы будет назначен, когда сервис запустится.",
    description: "Platform-subdomain state when the service has no URL yet",
  },
  "services.platformSubdomainReachable": {
    message: "Ваш сервис доступен по адресу {url}.",
    description:
      'Line under the platform-subdomain switch while the subdomain is on; {url} is the platform URL, a link (Render\'s "Your service is reachable at <url>.", w4/844)',
  },
  "services.platformSubdomainNotReachable": {
    message: "Ваш сервис недоступен по адресу {url}.",
    description:
      'Line under the platform-subdomain switch while the subdomain is off; {url} is the platform URL, still a link (Render\'s "Your service is not reachable at <url>.", w4/844)',
  },
  "services.platformSubdomainToggleLabel": {
    message: "Переключить поддомен платформы",
    description: "Accessible label for the platform-subdomain Switch",
  },
  "services.platformSubdomainNeedsCustomDomain": {
    message:
      "Добавьте пользовательский домен, прежде чем удалять поддомен платформы.",
    description:
      'Hint beside the platform-subdomain switch when the service has no custom domain, Render\'s "Add a custom domain before removing the Render subdomain." (w4/m965)',
  },
  "services.platformSubdomainDisableTitle": {
    message: "Отключить поддомен платформы",
    description:
      'Title and confirm button of the typed confirmation that turns the platform subdomain off, Render\'s "Disable Render Subdomain" (w4/m965)',
  },
  "services.platformSubdomainEnableTitle": {
    message: "Включить поддомен платформы",
    description:
      'Title and confirm button of the typed confirmation that turns the platform subdomain back on, Render\'s "Enable Render Subdomain" (w4/m965)',
  },
  "services.platformSubdomainDisableBody": {
    message:
      "Этот сервис станет недоступен из публичного интернета по адресу {url}. bex продолжит обслуживать трафик всех пользовательских доменов.",
    description:
      "Body of the disable confirmation; {url} is the platform URL, or platformSubdomainItsSubdomain when the service has none yet (w4/m965)",
  },
  "services.platformSubdomainEnableBody": {
    message:
      "Публичный интернет-трафик к вашему сервису по адресу {url} будет возобновлён.",
    description:
      "Body of the enable confirmation; {url} is the platform URL, or platformSubdomainItsSubdomain when the service has none yet (w4/m965)",
  },
  "services.platformSubdomainSudoPrompt": {
    message: "Введите {phrase} ниже для подтверждения.",
    description:
      "Prompt naming Render's exact 'sudo subdomain <type> <name>' phrase (rendered bold by SudoCommandField)",
  },
  "services.platformSubdomainItsSubdomain": {
    message: "поддомена платформы",
    description:
      "Stands in for {url} in the platform-subdomain confirmation bodies when the service has no URL yet",
  },
  "services.subdomainPolicyEnabled": {
    message: "Поддомен платформы включён для {name}.",
    description:
      'Toast after the platform subdomain is enabled; {name} is the service name (Render\'s "Render subdomain has been enabled for <name>.", w4/844)',
  },
  "services.subdomainPolicyDisabled": {
    message: "Поддомен платформы отключён для {name}.",
    description:
      'Toast after the platform subdomain is disabled; {name} is the service name (Render\'s "Render subdomain has been disabled for <name>.", w4/844)',
  },
  "services.subdomainPolicyEnableError": {
    message:
      "Произошла ошибка при включении поддомена платформы. Попробуйте ещё раз.",
    description:
      "Inline error under the platform-subdomain switch when enabling fails and the server gave no reason (w4/844)",
  },
  "services.subdomainPolicyDisableError": {
    message:
      "Произошла ошибка при отключении поддомена платформы. Попробуйте ещё раз.",
    description:
      "Inline error under the platform-subdomain switch when disabling fails and the server gave no reason (w4/844)",
  },
  "services.maintenanceModeTitle": {
    message: "Режим обслуживания",
    description: "Settings tab maintenance-mode section title",
  },
  "services.maintenanceModeDescription": {
    message:
      "Выведите этот сервис из работы за страницей обслуживания, не приостанавливая его — его поды продолжают работать, перенаправляется только публичный трафик.",
    description: "Settings tab maintenance-mode section description",
  },
  "services.maintenanceModeEnabled": {
    message: "Включён",
    description: "Maintenance-mode toggle label when active",
  },
  "services.maintenanceModeDisabled": {
    message: "Отключён",
    description: "Maintenance-mode toggle label when inactive",
  },
  "services.maintenanceModeSwitchHint": {
    message:
      "Каждый хост, который обслуживает этот сервис, будет отвечать страницей обслуживания.",
    description: "Maintenance-mode section hint text next to the switch",
  },
  "services.maintenanceModePaidOnly": {
    message: "Режим обслуживания доступен только для платных инстансов.",
    description:
      "Footer of a Free web service's Maintenance Mode section, beside the Paid badge and Upgrade (Render's words, w1/m1126)",
  },
  "services.paidOnlyBadge": {
    message: "Платный",
    description:
      "Badge in the footer of a Free service's paid-only Settings section (Render's PAID badge, w1/m1126)",
  },
  "services.paidOnlyUpgrade": {
    message: "Повысить тариф",
    description:
      "Button in the footer of a Free service's paid-only Settings section that opens its Compute page (Render's words, w1/m1126)",
  },
  "services.gatedFeature": {
    message: "Недоступная функция",
    description:
      "Accessible name of the lock inside a Settings field that the service's plan does not allow (Render's GatedInput, w1/m1126)",
  },
  "services.maintenanceModeToggleLabel": {
    message: "Переключить режим обслуживания",
    description: "Accessible label for the maintenance-mode Switch",
  },
  "services.maintenanceModeUriLabel": {
    message: "URL своей страницы обслуживания",
    description: "Label for the maintenance-mode custom-page URL field",
  },
  "services.maintenanceModeUriPlaceholder": {
    message: "https://status.example.com/maintenance (необязательно)",
    description: "Placeholder for the maintenance-mode custom-page URL field",
  },
  "services.maintenanceModeUriHint": {
    message:
      "Загружается и отдаётся вместо страницы по умолчанию. Оставьте пустым, чтобы использовать страницу обслуживания bex по умолчанию. Не должен указывать на собственный URL этого сервиса.",
    description: "Hint text under the maintenance-mode custom-page URL field",
  },
  "services.maintenanceModeUriEdit": {
    message: "Изменить URL страницы обслуживания",
    description:
      "Accessible label for the maintenance-page URL edit-pencil button",
  },
  "services.maintenanceModeEnableAction": {
    message: "Включить режим обслуживания",
    description: "Confirm-dialog action button for enabling maintenance mode",
  },
  "services.confirmMaintenanceModeTitle": {
    message: "Включить режим обслуживания?",
    description: "Confirm-dialog title for enabling maintenance mode",
  },
  "services.confirmMaintenanceModeBody": {
    message:
      "{name} будет показывать страницу обслуживания каждому посетителю, пока вы не отключите режим. Поды сервиса продолжают работать.",
    description: "Confirm-dialog body for enabling maintenance mode",
  },
  "services.maintenanceModeEnabledSuccess": {
    message: "Режим обслуживания включён.",
    description: "Toast on successfully enabling maintenance mode",
  },
  "services.maintenanceModeDisabledSuccess": {
    message: "Режим обслуживания отключён.",
    description: "Toast on successfully disabling maintenance mode",
  },
  "services.maintenancePageSavedSuccess": {
    message: "Страница обслуживания сохранена.",
    description: "Toast on saving only the custom maintenance page URL",
  },
  "services.maintenancePageClearedSuccess": {
    message: "Страница обслуживания по умолчанию восстановлена.",
    description: "Toast on clearing the custom maintenance page URL",
  },
  "services.maintenanceModeError": {
    message: "Не удалось обновить режим обслуживания. Попробуйте ещё раз.",
    description: "Toast on failed setMaintenanceMode mutation",
  },
  "services.edgeCachingTitle": {
    message: "Edge-кеширование",
    description: "Settings tab edge-caching section title (Render parity)",
  },
  "services.edgeCachingDescription": {
    message:
      "Отдавайте статический контент с edge, чтобы повысить производительность и снизить нагрузку на сервис.",
    description:
      "Settings tab edge-caching section description (Render's words, w1/m1127)",
  },
  "services.edgeCachingFileTypesLabel": {
    message: "Кешируемые типы файлов",
    description: "Edge-caching radio group label",
  },
  "services.edgeCachingFileTypesHelp": {
    message:
      "Укажите, какие типы файлов bex может кешировать для вашего сервиса. Это поведение можно тонко настроить заголовками {header}.",
    description:
      "Help under the Cacheable File Types label (Render's words with bex for Render, w1/m1127); {header} is the code-formatted Cache-Control header name",
  },
  "services.edgeCachingFileTypesEdit": {
    message: "Изменить кешируемые типы файлов",
    description:
      "Accessible label for the Cacheable File Types edit-pencil button",
  },
  "services.edgeCachingOptionNone": {
    message: "Нет",
    description: "Edge-caching option: no-cache profile",
  },
  "services.edgeCachingOptionNoneDesc": {
    message:
      "Отключить edge-кеширование и отдавать весь контент напрямую из вашего сервиса.",
    description:
      "Edge-caching no-cache option description in the open list (Render's words)",
  },
  "services.edgeCachingOptionStatic": {
    message: "Распространённые статические файлы",
    description: "Edge-caching option: origin-controlled profile",
  },
  "services.edgeCachingOptionStaticDesc": {
    message:
      "Кешировать только обычно статические типы файлов, например изображения и PDF. Включая JS и CSS, но не HTML и JSON.",
    description:
      "Edge-caching origin-controlled option description in the open list (Render's words)",
  },
  "services.edgeCachingOptionAll": {
    message: "Все файлы (расширенный режим)",
    description:
      "Edge-caching option: origin-controlled-all profile (Render's words)",
  },
  "services.edgeCachingOptionAllDesc": {
    message:
      "Кешировать все ответы этого сервиса, если этому не мешает заголовок Cache-Control или Set-Cookie.",
    description:
      "Edge-caching origin-controlled-all option description in the open list (Render's words)",
  },
  "services.edgeCachingPaidOnly": {
    message: "Edge-кеширование доступно только для платных инстансов.",
    description:
      "Footer of a Free web service's Edge Caching section, beside the Paid badge and Upgrade (Render's words, w1/m1126)",
  },
  "services.edgeCachingLastPurged": {
    message: "Последняя очистка",
    description:
      "Label of the row beside Purge cache that says when the edge cache was last purged (Render's words, w1/m1127)",
  },
  "services.edgeCachingLastPurgedHelp": {
    message:
      "Очистка кеша мгновенно делает кешированные файлы недействительными, чтобы показывать актуальный контент. Удобно после хотфиксов или когда контент устарел.",
    description: "Tooltip on the Last purged label (Render's words, w1/m1127)",
  },
  "services.edgeCachingLastPurgedNever": {
    message: "Никогда",
    description:
      "Last purged value when nothing has purged the cache since caching was turned on (Render's words)",
  },
  "services.edgeCachingLastPurgedBy": {
    message: "{time}, {member}",
    description:
      'Last purged value after a member purged the cache or deployed by hand: {time} is a relative time such as "2 minutes ago", {member} the member\'s avatar and email',
  },
  "services.edgeCachingSaved": {
    message: "Edge-кеширование обновлено.",
    description: "Toast on successful setCacheProfile mutation",
  },
  "services.edgeCachingError": {
    message: "Не удалось обновить edge-кеширование. Попробуйте ещё раз.",
    description: "Toast on failed setCacheProfile mutation",
  },
  "services.edgeCachingPurgeAction": {
    message: "Очистить кеш",
    description: "Edge-caching purge button and confirm action",
  },
  "services.edgeCachingPurgeConfirmTitle": {
    message: "Очистить edge-кеш?",
    description: "Confirm-dialog title for purging the edge cache",
  },
  "services.edgeCachingPurgeConfirmBody": {
    message:
      "Это действие удалит все кешированные файлы с edge, чтобы пользователи получали актуальный контент. Это действие нельзя отменить.",
    description:
      "Confirm-dialog body for purging the edge cache (Render's words)",
  },
  "services.edgeCachingPurgeConfirmAction": {
    message: "Подтвердить и очистить",
    description: "Primary button of the purge confirm dialog (Render's words)",
  },
  "services.edgeCachingPurged": {
    message: "Очистка кеша запущена.",
    description: "Toast on successful purgeServiceCache mutation",
  },
  "services.edgeCachingPurgeError": {
    message: "Не удалось очистить кеш. Попробуйте ещё раз.",
    description: "Toast on failed purgeServiceCache mutation",
  },
  "services.edgeCachingEnableConfirmTitle": {
    message: "Включить edge-кеширование?",
    description:
      "Confirm-dialog title when enabling edge caching from no-cache",
  },
  "services.edgeCachingEnableConfirmHeaders": {
    message:
      "Статические ресурсы будут кешироваться на edge в соответствии с заголовками Cache-Control вашего приложения.",
    description:
      "First paragraph of the Enable edge caching? dialog (Render's words)",
  },
  "services.edgeCachingEnableConfirmRedeploy": {
    message: "Кеш будет автоматически очищаться при повторном деплое.",
    description:
      "Second paragraph of the Enable edge caching? dialog (Render's words)",
  },
  "services.edgeCachingEnableConfirmOrigin": {
    message:
      "Кешированные ответы не будут доходить до сервера вашего приложения.",
    description:
      "Third paragraph of the Enable edge caching? dialog: Render's one sentence of its Note on Logs and Metrics that is true of bex, whose request logs and metrics still count cached hits (w1/m1127)",
  },
  "services.edgeCachingEnableConfirmAction": {
    message: "Подтвердить",
    description:
      "Primary button of the Enable edge caching? dialog (Render's words); the choice is then saved with Save changes",
  },
  "services.edgeCachingPendingActivate": {
    message:
      "Вступит в силу после того, как следующий деплой применит платный тариф вычислений.",
    description:
      "Notice when an edge-caching profile is saved while the service still runs Free awaiting a paid-plan deploy",
  },
  "services.edgeCachingPendingStop": {
    message:
      "Edge-кеширование остаётся активным, пока следующий деплой не применит тариф Free.",
    description:
      "Notice when a paid-running service with active edge caching has a saved downgrade to Free",
  },
  "services.runtimeLabel": {
    message: "Среда выполнения",
    description: "Settings runtime select label",
  },
  "services.runtimeNote": {
    message:
      "Смена среды выполнения пересобирает и повторно развёртывает сервис. Нативные среды выполнения используют команду сборки и команду запуска ниже.",
    description: "Note beside the Settings runtime select",
  },
  "services.runtimePlaceholder": {
    message: "Выберите среду выполнения",
    description:
      "Settings runtime select placeholder for a legacy service with no runtime recorded",
  },
  "services.runtimeSave": {
    message: "Сохранить среду выполнения",
    description: "Settings runtime save button",
  },
  "services.runtimeSaving": {
    message: "Сохранение…",
    description: "Settings runtime save button while the mutation is in flight",
  },
  "services.runtimeConfirmTitle": {
    message: "Сменить среду выполнения на {runtime}?",
    description: "Confirm-dialog title for changing a service's runtime",
  },
  "services.runtimeConfirmBody": {
    message:
      "Сервис будет пересобран со средой выполнения {runtime} и развёрнут заново. Это запустит новый деплой.",
    description: "Confirm-dialog body for changing a service's runtime",
  },
  "services.runtimeConfirmAction": {
    message: "Сменить среду выполнения",
    description: "Confirm-dialog action for changing a service's runtime",
  },
  "services.runtimeSaved": {
    message: "Среда выполнения обновлена. Запущен новый деплой.",
    description: "Toast on successful setRuntime mutation",
  },
  "services.runtimeError": {
    message: "Не удалось сменить среду выполнения. Попробуйте ещё раз.",
    description: "Toast on failed setRuntime mutation without a server message",
  },
  "services.maintenanceModeBannerTitle": {
    message: "Режим обслуживания включён",
    description: "Service-detail header banner title while in maintenance",
  },
  "services.maintenanceModeBannerBody": {
    message:
      "Посетители видят страницу обслуживания вместо этого сервиса. Поды всё ещё работают — отключите режим обслуживания в настройках, чтобы вернуться к обычной работе.",
    description: "Service-detail header banner body while in maintenance",
  },
  "services.autoDeployDisabledTitle": {
    message: "Auto-Deploy отключён, чтобы предотвратить случайные деплои.",
    description:
      "Service-detail header banner title when a rollback or specific-commit deploy turned auto-deploy off (Render parity)",
  },
  "services.autoDeployDisabledRollback": {
    message: "Этот сервис был откачен к предыдущему деплою.",
    description: "Banner body after a dashboard rollback",
  },
  "services.autoDeployDisabledManualDeploy": {
    message: "Этот сервис был задеплоен с конкретным коммитом.",
    description: "Banner body after a dashboard deploy of a specific commit",
  },
  "services.autoDeployDisabledSettings": {
    message: "Настройки Auto-Deploy",
    description: "Banner button to the Deploy section of Settings",
  },
  "services.deployTitle": {
    message: "Деплой",
    description: "Cron job Settings tab: Deploy section title (Render parity)",
  },
  "services.deployDescription": {
    message: "Как запускается этот Cron Job.",
    description: "Cron job Settings tab: Deploy section description",
  },
  "services.deploySuccess": {
    message: "Настройки Cron Job сохранены.",
    description: "Toast after updateCronJob succeeds",
  },
  "services.cronScheduleSaved": {
    message: "Следующий запуск пройдёт по новому расписанию.",
    description:
      "Toast description after saving a cron job's schedule alone: the next run follows it, nothing deploys (w4/593)",
  },
  "services.cronCommandSaved": {
    message:
      "Новая команда применяется деплоем; запуски после него будут её использовать.",
    description:
      "Toast description after saving a cron job's command: the save rolls a deploy that applies it (w4/593)",
  },
  "services.deployError": {
    message: "Не удалось сохранить настройки Cron Job. Попробуйте ещё раз.",
    description: "Toast after updateCronJob fails",
  },
  "services.deployRefreshFailed": {
    message:
      "Настройки Cron Job сохранены, но эту страницу не удалось обновить. Повторите попытку или перезагрузите страницу, чтобы увидеть сохранённые настройки.",
    description:
      "Warning after a cron save committed but its authoritative re-read failed; the save must not be retried or reported as failed (w4/276)",
  },
  "services.deployRefreshPending": {
    message:
      "Настройки сохранены — ожидаем свежие данные, прежде чем разрешить дальнейшие изменения.",
    description:
      "Reason shown while cron rows stay unwritable after a committed save whose refresh failed (w4/276)",
  },
  "services.deployScheduleLabel": {
    message: "Расписание",
    description: "Cron job Settings tab: Deploy section schedule field label",
  },
  "services.cronScheduleHelp": {
    message: "Расписание запуска команды в формате {link}",
    description:
      "Cron schedule field help text with a link to Wikipedia's cron expression section",
  },
  "services.cronScheduleHelpLink": {
    message: "cron-выражения.",
    description:
      "Link text inside services.cronScheduleHelp pointing to Wikipedia's cron expression section",
  },
  "services.deploySchedulePlaceholder": {
    message: "*/5 * * * *",
    description: "Cron job Deploy section: schedule input placeholder",
  },
  "services.deployScheduleEdit": {
    message: "Изменить расписание",
    description: "Accessible label for the cron schedule edit button",
  },
  "services.deployCommandEdit": {
    message: "Изменить команду",
    description: "Accessible label for the cron command edit button",
  },
  "services.cronScheduleNeverFires": {
    message:
      "Это расписание никогда не сработает: ни одна дата не соответствует его дню месяца и месяцу (напр. 31 2 — это 31 февраля).",
    description:
      "Cron schedule validation error when the schedule parses but no date ever matches (w4/197)",
  },
  "services.deployScheduleError": {
    message: "Введите корректное cron-выражение из 5 полей, напр. 0 * * * *.",
    description: "Cron job Deploy section: schedule validation error",
  },
  "services.deployScheduleRequired": {
    message: "Укажите расписание.",
    description: "Cron job Deploy section: schedule required validation error",
  },
  "services.deployCommandLabel": {
    message: "Команда",
    description: "Cron job Settings tab: Deploy section command field label",
  },
  "services.deployCommandPlaceholder": {
    message: "напр. python script.py",
    description: "Cron job Deploy section: command input placeholder",
  },
  "services.deployCommandHint": {
    message:
      "Необязательно: переопределите инструкции CMD и ENTRYPOINT в Dockerfile другой командой запуска сервиса.",
    description: "Cron job Deploy section: command field help text",
  },
  "services.deployCommandNativeHint": {
    message: "Команда для периодического запуска.",
    description:
      "Cron job Deploy section: command field help text for a native-runtime cron, whose command is its start command (w8/m69)",
  },
  "services.deployCommandRequired": {
    message: "Укажите команду.",
    description:
      "Cron job Deploy section: command required validation error for a native-runtime cron (w8/m69)",
  },
  "services.buildTitle": {
    message: "Сборка",
    description:
      "Settings tab: Build card title, Render's split Build section (w5/m52)",
  },
  "services.buildDescription": {
    message: "Настройте, как bex собирает ваш сервис из репозитория.",
    description: "Settings tab: Build card description",
  },
  "services.deploySectionTitle": {
    message: "Деплой",
    description:
      "Settings tab: Deploy card title, Render's split Deploy section (w5/m52)",
  },
  "services.deploySectionDescription": {
    message: "Настройте, как bex разворачивает и запускает ваш сервис.",
    description: "Settings tab: Deploy card description",
  },
  "services.buildDeploySourceLabel": {
    message: "Источник",
    description: "Build & Deploy: repo field label",
  },
  "services.buildDeploySourceHint": {
    message:
      "Git-репозиторий, из которого собирается этот сервис. Выберите один из подключённых репозиториев или вставьте URL репозитория.",
    description: "Build & Deploy: Source (repo) field help text (w5/m54)",
  },
  "services.buildDeploySourcePlaceholder": {
    message: "https://github.com/owner/repo",
    description: "Build & Deploy: Source combobox input placeholder",
  },
  "services.buildDeploySourceEdit": {
    message: "Изменить источник",
    description: "Accessible label for the Source edit-pencil button",
  },
  "services.buildDeploySourceConfirmTitle": {
    message: "Сменить источник на {value}?",
    description: "Build & Deploy: Source-change confirm dialog title",
  },
  "services.buildDeployBranchLabel": {
    message: "Ветка",
    description: "Build & Deploy: branch field label",
  },
  "services.buildDeployBranchHint": {
    message: "Git-ветка для сборки и деплоя.",
    description: "Build & Deploy: branch field hint (Render's copy)",
  },
  "services.buildDeployBranchEmpty": {
    message: "main",
    description:
      "Build & Deploy: branch value shown when unset (the backend default)",
  },
  "services.buildDeployBranchPlaceholder": {
    message: "main",
    description: "Build & Deploy: branch input placeholder",
  },
  "services.buildDeployBranchEdit": {
    message: "Изменить ветку",
    description: "Build & Deploy: branch edit-button aria label",
  },
  "services.buildDeployBranchConfirmTitle": {
    message: "Сменить ветку на «{value}»?",
    description: "Build & Deploy: branch confirm-dialog title",
  },
  "services.buildDeployRootDirLabel": {
    message: "Корневой каталог",
    description: "Build & Deploy: root-directory field label",
  },
  "services.buildDeployRootDirOptional": {
    message: "Необязательно",
    description:
      "Build & Deploy: badge next to the Root Directory label (Render parity)",
  },
  "services.buildDeployRootDirHint": {
    message:
      "Если задан, команды выполняются из этого каталога, а не из корня репозитория. Изменения кода вне его не запускают автодеплой, если они не соответствуют включаемому пути фильтров сборки. Чаще всего используется с монорепозиторием.",
    description: "Build & Deploy: root-directory field help text",
  },
  "services.buildDeployRootDirPlaceholder": {
    message: "напр. backend",
    description: "Build & Deploy: root-directory input placeholder",
  },
  "services.buildDeployEdit": {
    message: "Изменить корневой каталог",
    description: "Build & Deploy: accessible label for the edit-pencil button",
  },
  "services.buildDeployCancel": {
    message: "Отменить",
    description: "Build & Deploy: root-directory inline-edit cancel button",
  },
  "services.verifyRootDirTitle": {
    message: "Проверка настроек",
    description:
      "Verify Settings dialog title opened when changing Root Directory (Render parity, w35/m1081)",
  },
  "services.verifyRootDirDescription": {
    message:
      "Настройки ниже заданы относительно корневого каталога. Проверьте и при необходимости обновите их.",
    description:
      "Verify Settings dialog description explaining fields run relative to the root directory (Render parity, w35/m1081)",
  },
  "services.verifyRootDirSubmit": {
    message: "Обновить поля",
    description:
      "Primary submit button label in the Root Directory Verify Settings dialog (Render parity, w35/m1081)",
  },
  "services.buildDeploySuccess": {
    message: "Корневой каталог обновлён.",
    description: "Toast after setRootDir succeeds",
  },
  "services.buildDeployError": {
    message: "Не удалось обновить корневой каталог. Попробуйте ещё раз.",
    description: "Toast after setRootDir fails",
  },
  "services.sourceUpdateSuccess": {
    message: "Источник обновлён.",
    description:
      "Toast after a repository, branch, or image source update saves without triggering a deploy (e.g. suspended service or unbuilt build source)",
  },
  "services.sourceUpdateDeploying": {
    message: "Источник обновлён. Запускается новый деплой.",
    description:
      "Toast after Update Source saves and immediately triggers a new deploy",
  },
  "services.sourceUpdateError": {
    message: "Не удалось обновить источник. Попробуйте ещё раз.",
    description:
      "Fallback toast when a source update fails without a server reason",
  },
  "services.sourceImageTitle": {
    message: "Образ",
    description:
      "Settings section heading for a service deployed from an image",
  },
  "services.sourceBuildDescription": {
    message: "Источник сборки для вашего {type}",
    description:
      "Settings Source row help for a repository or linked build source",
  },
  "services.sourceCredentialLabel": {
    message: "Учётные данные",
    description:
      "Settings Image section: the registry credential used by the service",
  },
  "services.sourceNoCredentials": {
    message: "Нет учётных данных",
    description: "Settings Image section: no registry credential is attached",
  },
  "services.sourceImageDescription": {
    message: "Источник образа, который использует ваш {type}",
    description:
      "Settings' Source card description for an image-backed service ({type} = the service-type badge label, e.g. Web Service; Render's Settings > Image > Source help text: 'The image source for your <userFacingType>', without a full stop, w1/234)",
  },
  "services.sourceDialogDescription": {
    message:
      "Выберите Git-репозиторий, существующий источник сборки или Docker-образ. Отправка запустит новый деплой.",
    description:
      "Update Source dialog description for non-static services (Render parity)",
  },
  "services.sourceDialogDescriptionStatic": {
    message:
      "Выберите Git-репозиторий для этого Static Site. Отправка запустит новый деплой.",
    description:
      "Update Source dialog description for static sites (Render parity)",
  },
  "services.sourceMissing": {
    message: "Не настроено",
    description: "Source card fallback when no source value is available",
  },
  "services.sourceRepoAccessLostTitle": {
    message: "GitHub-приложение bex не может прочитать этот репозиторий",
    description:
      "Settings → Source warning title: the GitHub App connected this service's repository and can no longer read it (repoAccessLost, w10/m490)",
  },
  "services.sourceRepoAccessLostBody": {
    message:
      "Пуши больше не развёртывают этот сервис. Если репозиторий перенесён в другой аккаунт GitHub, установите GitHub-приложение в этот аккаунт; иначе снова откройте приложению доступ к репозиторию.",
    description:
      "Settings → Source warning body: pushes stop reaching bex once the GitHub App loses the repository (moved to an account without the app, or the grant was revoked); what to do (w10/m490)",
  },
  "services.sourceEdit": {
    message: "Изменить",
    description: "Button opening the Update Source dialog",
  },
  "services.sourceDialogTitle": {
    message: "Обновить источник",
    description: "Update Source dialog title",
  },
  "services.sourcePickerLabel": {
    message: "Выберите источник",
    description: "Label above the source kind picker in Update Source",
  },
  "services.sourceBranchHint": {
    message: "Выберите ветку или введите ту, которой нет в списке.",
    description: "Branch picker free-text fallback hint",
  },
  "services.sourceBranchEmpty": {
    message: "Подходящих веток нет. Введите название ветки.",
    description: "Empty state for the Update Source branch picker",
  },
  "services.sourceTabBuildSource": {
    message: "Источник сборки",
    description: "Update Source tab: build the service from a build source",
  },
  "services.sourceBuildSourceLabel": {
    message: "Источник сборки",
    description: "Source card and Update Source: build source field label",
  },
  "services.sourceBuildSourceBuildsFrom": {
    message: "Собирается из",
    description:
      "Source card: the repository or image the linked build source builds from",
  },
  "services.sourceBuildSourceEmpty": {
    message:
      "В этом рабочем пространстве пока нет источников сборки. Создайте один через API или MCP, затем привяжите к нему сервисы здесь.",
    description: "Update Source build source tab: empty state",
  },
  "services.sourceBuildSourceLoadError": {
    message:
      "Не удалось загрузить источники сборки этого рабочего пространства. Закройте диалог и попробуйте ещё раз.",
    description: "Update Source build source tab: the list failed to load",
  },
  "services.sourceBuildSourcePlaceholder": {
    message: "Выберите источник сборки",
    description: "Update Source build source picker placeholder",
  },
  "services.sourceBuildSourceStartHint": {
    message:
      "Этот источник сборки использует нативную среду выполнения, поэтому сервису нужна собственная команда запуска.",
    description:
      "Update Source: why a native-runtime build source needs a start command",
  },
  "services.sourceBuildCommandOptionalHint": {
    message:
      "Необязательно. Оставьте пустым, чтобы публиковать файлы репозитория напрямую.",
    description:
      "Update Source static-site Build Command helper: build command is optional",
  },
  "services.sourcePublishDirectoryRequired": {
    message: "Укажите каталог публикации.",
    description:
      "Update Source static-site Publish Directory validation error when blank",
  },
  "services.sourceDeploy": {
    message: "Задеплоить",
    description:
      "Primary submit button in Update Source for Git and Build Source tabs",
  },
  "services.sourceDeploying": {
    message: "Идёт деплой",
    description:
      "In-flight submit button label in Update Source for Git and Build Source tabs",
  },
  "services.sourceConnect": {
    message: "Подключить",
    description:
      "Primary submit button in Update Source for the Existing Image tab",
  },
  "services.sourceConnecting": {
    message: "Подключение",
    description:
      "In-flight submit button label in Update Source for the Existing Image tab",
  },
  "services.startCommandLabel": {
    message: "Команда запуска",
    description: "Build & Deploy: native-runtime start-command label",
  },
  "services.dockerCommandLabel": {
    message: "Команда Docker",
    description: "Build & Deploy: Docker CMD override label (Render wording)",
  },
  "services.startCommandHint": {
    message: "Команда, которая запускает этот сервис после успешной сборки.",
    description: "Build & Deploy: native start-command help text",
  },
  "services.dockerCommandHint": {
    message:
      "Переопределяет CMD в Dockerfile. Оставьте пустым, чтобы использовать команду образа по умолчанию.",
    description: "Build & Deploy: Docker Command help text",
  },
  "services.startCommandConfirmEmpty": {
    message: "команда по умолчанию",
    description: "Build & Deploy: empty command phrase in confirmation title",
  },
  "services.startCommandPlaceholder": {
    message: "напр. npm start",
    description: "Build & Deploy: start-command input placeholder",
  },
  "services.startCommandEdit": {
    message: "Изменить команду запуска",
    description: "Build & Deploy: accessible command edit button label",
  },
  "services.dockerCommandEdit": {
    message: "Изменить команду Docker",
    description: "Build & Deploy: accessible Docker Command edit button label",
  },
  "services.dockerCommandPlaceholder": {
    message: "напр. bin/server",
    description: "Build & Deploy: Docker Command input placeholder",
  },
  "services.startCommandConfirmTitle": {
    message: "Сменить команду запуска на {value}?",
    description: "Build & Deploy: command-change confirmation title",
  },
  "services.dockerCommandConfirmTitle": {
    message: "Сменить команду Docker на {value}?",
    description: "Build & Deploy: Docker Command confirmation title",
  },
  "services.startCommandConfirmBody": {
    message:
      "Сервис будет развёрнут заново с новой командой. Текущие запросы завершатся до замены старых инстансов.",
    description: "Build & Deploy: command-change confirmation body",
  },
  "services.startCommandConfirmBodyNeverLive": {
    message:
      "Сервис будет развёрнут с новой командой. Пока ничего не обслуживается — он запустится, когда деплой завершится успешно.",
    description:
      "Deploy: command change confirm body for a service that has never gone live (w4/548)",
  },
  "services.startCommandSuccess": {
    message: "Команда запуска обновлена.",
    description: "Toast after setStartCommand succeeds",
  },
  "services.startCommandError": {
    message: "Не удалось обновить команду запуска. Попробуйте ещё раз.",
    description: "Toast after setStartCommand fails",
  },
  "services.dockerCommandSuccess": {
    message: "Команда Docker обновлена.",
    description:
      "Toast after a Dockerfile or Existing Image service's Docker Command is saved",
  },
  "services.dockerCommandError": {
    message: "Не удалось обновить команду Docker. Попробуйте ещё раз.",
    description:
      "Toast when saving a Dockerfile or Existing Image service's Docker Command fails",
  },
  "services.buildCommandLabel": {
    message: "Команда сборки",
    description:
      "Build & Deploy: build-command field label (all service types' settings + the New Service form)",
  },
  "services.buildCommandHint": {
    message:
      "Команда, которая собирает ваш сервис (напр. npm run build). Оставьте пустым, чтобы использовать значение среды выполнения по умолчанию.",
    description:
      "Build & Deploy: build-command help text — shown for every service type, so it must not assume static-site output",
  },
  "services.buildCommandConfirmEmpty": {
    message: "Значение среды выполнения по умолчанию",
    description:
      "Build & Deploy: empty build-command phrase in confirmation title",
  },
  "services.buildCommandBlank": {
    message: "Не может быть пустым",
    description:
      "Build & Deploy: inline error when a non-static service's build command is saved blank (Render's \"Cannot be blank\")",
  },
  "services.buildCommandPlaceholder": {
    message: "npm run build",
    description: "Build & Deploy: build-command input placeholder",
  },
  "services.buildCommandEdit": {
    message: "Изменить команду сборки",
    description: "Build & Deploy: accessible build-command edit button label",
  },
  "services.buildCommandConfirmTitle": {
    message: "Сменить команду сборки на {value}?",
    description: "Build & Deploy: build-command change confirmation title",
  },
  "services.buildCommandConfirmBody": {
    message:
      "Сервис будет развёрнут заново с новой командой сборки. Текущие запросы будут завершены до замены старых инстансов.",
    description: "Build & Deploy: build-command change confirmation body",
  },
  "services.buildCommandConfirmBodyNeverLive": {
    message:
      "Сервис будет собран и развёрнут с новой командой сборки. Пока ничего не обслуживается — он запустится, когда деплой завершится успешно.",
    description:
      "Build & Deploy: build-command change confirm body for a service that has never gone live (w4/548)",
  },
  "services.buildCommandConfirmBodyStatic": {
    message:
      "Это запустит пересборку с новой командой сборки. Ваш сайт продолжит отдавать текущую опубликованную версию, пока новая сборка не будет успешно опубликована.",
    description:
      "Build & Deploy: static-site build-command change confirmation body (atomic publish, no instances)",
  },
  "services.buildCommandConfirmBodyCron": {
    message:
      "Это запустит пересборку с новой командой сборки. Последующие запуски по расписанию будут использовать новую сборку после её успешного завершения.",
    description:
      "Build & Deploy: cron-job build-command change confirmation body (no long-running instances to drain)",
  },
  "services.staticBuildConfirmBodyNeverLive": {
    message:
      "Это запустит сборку с этим изменением. Ваш сайт ещё не опубликован — он запустится, когда эта сборка завершится успешно.",
    description:
      "Build & Deploy: a static site's build-command or root-directory change confirm body when the site has never been published (w4/548)",
  },
  "services.buildCommandSuccess": {
    message: "Команда сборки обновлена.",
    description: "Toast after setBuildCommand succeeds",
  },
  "services.buildCommandError": {
    message: "Не удалось обновить команду сборки. Попробуйте ещё раз.",
    description: "Toast after setBuildCommand fails",
  },
  "services.dockerfilePathLabel": {
    message: "Путь к Dockerfile",
    description: "Build & Deploy: Dockerfile-path field label",
  },
  "services.dockerfilePathHint": {
    message:
      "Путь к Dockerfile относительно корневого каталога. Оставьте пустым, чтобы использовать Dockerfile.",
    description: "Build & Deploy: Dockerfile-path help text",
  },
  "services.dockerfilePathConfirmEmpty": {
    message: "Dockerfile по умолчанию",
    description: "Build & Deploy: empty Dockerfile-path confirmation phrase",
  },
  "services.dockerfilePathPlaceholder": {
    message: "напр. docker/Dockerfile.prod",
    description: "Build & Deploy: Dockerfile-path input placeholder",
  },
  "services.dockerfilePathEdit": {
    message: "Изменить путь к Dockerfile",
    description: "Build & Deploy: accessible Dockerfile-path edit label",
  },
  "services.dockerfilePathConfirmTitle": {
    message: "Сменить путь к Dockerfile на {value}?",
    description: "Build & Deploy: Dockerfile-path confirmation title",
  },
  "services.dockerfilePathConfirmBody": {
    message:
      "Сервис будет пересобран из выбранного Dockerfile, а полученный образ — развёрнут.",
    description: "Build & Deploy: Dockerfile-path confirmation body",
  },
  "services.dockerfilePathSuccess": {
    message: "Путь к Dockerfile обновлён.",
    description: "Toast after setDockerfilePath succeeds",
  },
  "services.dockerfilePathError": {
    message: "Не удалось обновить путь к Dockerfile. Попробуйте ещё раз.",
    description: "Toast after setDockerfilePath fails",
  },
  "services.dockerContextLabel": {
    message: "Каталог контекста сборки Docker",
    description: "Build & Deploy: Docker build context field label (w8/m128)",
  },
  "services.dockerContextHint": {
    message:
      "Контекст сборки относительно корневого каталога. Оставьте пустым, чтобы использовать корневой каталог.",
    description: "Build & Deploy: Docker build context help text",
  },
  "services.dockerContextConfirmEmpty": {
    message: "корневой каталог",
    description:
      "Build & Deploy: empty Docker build context confirmation phrase",
  },
  "services.dockerContextPlaceholder": {
    message: "напр. .",
    description: "Build & Deploy: Docker build context input placeholder",
  },
  "services.dockerContextEdit": {
    message: "Изменить каталог контекста сборки Docker",
    description: "Build & Deploy: accessible Docker build context edit label",
  },
  "services.dockerContextConfirmTitle": {
    message: "Сменить каталог контекста сборки Docker на {value}?",
    description: "Build & Deploy: Docker build context confirmation title",
  },
  "services.dockerContextConfirmBody": {
    message:
      "Сервис будет пересобран с новым контекстом сборки, а полученный образ — развёрнут.",
    description: "Build & Deploy: Docker build context confirmation body",
  },
  "services.dockerContextSuccess": {
    message: "Каталог контекста сборки Docker обновлён.",
    description: "Toast after setDockerContext succeeds",
  },
  "services.dockerContextError": {
    message:
      "Не удалось обновить каталог контекста сборки Docker. Попробуйте ещё раз.",
    description: "Toast after setDockerContext fails",
  },
  "services.buildFilterLabel": {
    message: "Фильтры сборки",
    description: "Build & Deploy: label for the build-filters editor",
  },
  "services.buildFilterHint": {
    message:
      "Запускать деплой, только когда git push изменяет подходящие файлы. Пути — это glob-шаблоны относительно корня репозитория, даже если задан корневой каталог (напр. src/**, **/*.md).",
    description: "Build & Deploy: help text for the build-filters editor",
  },
  "services.buildFilterIncludedTitle": {
    message: "Включаемые пути",
    description: "Build & Deploy: title for the included-paths list",
  },
  "services.buildFilterIncludedHint": {
    message:
      "Push запускает деплой, только если изменённый файл соответствует одному из них, даже вне корневого каталога. Пустой список означает, что включены все пути внутри корневого каталога.",
    description: "Build & Deploy: help text for the included-paths list",
  },
  "services.buildFilterIncludedPlaceholder": {
    message: "напр. src/**",
    description: "Build & Deploy: placeholder for an included-path input",
  },
  "services.buildFilterAddIncluded": {
    message: "Добавить включаемый путь",
    description: "Build & Deploy: add-row button for the included-paths list",
  },
  "services.buildFilterRemoveIncluded": {
    message: "Удалить включаемый путь",
    description: "Build & Deploy: remove-row label for an included path",
  },
  "services.buildFilterIgnoredTitle": {
    message: "Игнорируемые пути",
    description: "Build & Deploy: title for the ignored-paths list",
  },
  "services.buildFilterIgnoredHint": {
    message:
      "Изменённый файл, соответствующий одному из них, никогда не запускает деплой, даже если он соответствует и включаемому пути.",
    description: "Build & Deploy: help text for the ignored-paths list",
  },
  "services.buildFilterIgnoredPlaceholder": {
    message: "напр. docs/**",
    description: "Build & Deploy: placeholder for an ignored-path input",
  },
  "services.buildFilterAddIgnored": {
    message: "Добавить игнорируемый путь",
    description: "Build & Deploy: add-row button for the ignored-paths list",
  },
  "services.buildFilterRemoveIgnored": {
    message: "Удалить игнорируемый путь",
    description: "Build & Deploy: remove-row label for an ignored path",
  },
  "services.buildPathTooLong": {
    message: "Не более 512 байт",
    description:
      "Inline error under a Root Directory, Dockerfile Path, Docker Build Context or Build Filter pattern over the server's 512-byte limit; a Chinese character is 3 bytes (w21/045)",
  },
  "services.buildPathControlChar": {
    message: "Не должно содержать управляющий символ или табуляцию",
    description:
      "Inline error under a build path or Build Filter pattern with a control character (w21/045)",
  },
  "services.buildPathBackslash": {
    message: "Используйте / как разделитель пути, а не \\",
    description:
      "Inline error under a build path or Build Filter pattern with a backslash (w21/045)",
  },
  "services.buildPathAbsolute": {
    message: "Путь должен быть относительным к репозиторию и не начинаться с /",
    description:
      "Inline error under a build path or Build Filter pattern that starts with / (w21/045)",
  },
  "services.buildPathDotDot": {
    message: "Путь должен оставаться внутри репозитория: без сегмента ..",
    description:
      "Inline error under a build path or Build Filter pattern with a .. segment (w21/045)",
  },
  "services.buildPathEmptySegment": {
    message: "Не должно быть пустых сегментов: без // и без / в конце",
    description:
      "Inline error under a Dockerfile Path or Docker Build Context with an empty path segment; the Root Directory normalizes these away (w21/045)",
  },
  "services.buildFilterUnclosedClass": {
    message: "Символ [ нигде не закрыт символом ]",
    description:
      "Inline error under a Build Filter glob with an unclosed character class (w21/045)",
  },
  "services.healthCheckPathSlash": {
    message: "Должен начинаться с / или быть пустым для проверки только порта",
    description:
      "Inline error under a Health Check Path that does not start with / (w21/045)",
  },
  "services.buildFilterSave": {
    message: "Сохранить фильтры сборки",
    description: "Build & Deploy: save button for the build-filters editor",
  },
  "services.buildFilterSuccess": {
    message: "Фильтры сборки обновлены.",
    description: "Toast after setBuildFilter succeeds",
  },
  "services.buildFilterError": {
    message: "Не удалось обновить фильтры сборки. Попробуйте ещё раз.",
    description: "Toast after setBuildFilter fails",
  },
  "services.preDeployLabel": {
    message: "Команда перед деплоем",
    description: "Build & Deploy: label for the pre-deploy command field",
  },
  "services.preDeployHint": {
    message:
      "Выполняется один раз на новом образе до того, как он начнёт обслуживать трафик (напр. миграция базы данных). Ненулевой код завершения приводит к ошибке деплоя, и предыдущая версия остаётся в работе.",
    description: "Build & Deploy: help text for the pre-deploy command field",
  },
  "services.preDeployPaidOnly": {
    message: "Команда перед деплоем доступна только для платных инстансов.",
    description:
      "Tooltip on the lock of a Free service's Pre-Deploy Command field, and the create form's note under it (Render's words; paid web services, private services and background workers, w8/m131, w1/m1126)",
  },
  "services.preDeployPlaceholder": {
    message: "напр. npm run migrate",
    description: "Build & Deploy: placeholder for the pre-deploy command input",
  },
  "services.preDeployEdit": {
    message: "Изменить команду перед деплоем",
    description:
      "Build & Deploy: accessible label for the pre-deploy edit-pencil button",
  },
  "services.healthCheckPathConfirmTitle": {
    message: "Сменить путь проверки работоспособности на {value}?",
    description:
      "Settings: Health Check Path change confirmation title (w4/616)",
  },
  "services.healthCheckPathConfirmEmpty": {
    message: "TCP-проверка",
    description:
      "Settings: empty Health Check Path phrase in its confirmation title",
  },
  "services.maxShutdownDelayConfirmTitle": {
    message: "Изменить макс. задержку остановки на {value} с?",
    description:
      "Settings: Max shutdown delay change confirmation title (w4/616)",
  },
  "services.preDeployConfirmTitle": {
    message: "Сменить команду перед деплоем на {value}?",
    description:
      "Settings: Pre-Deploy Command change confirmation title (w4/616)",
  },
  "services.preDeployConfirmEmpty": {
    message: "без команды перед деплоем",
    description:
      "Settings: empty Pre-Deploy Command phrase in its confirmation title",
  },
  "services.settingRedeployConfirmBody": {
    message:
      "Сервис будет развёрнут заново с новой настройкой. Текущие запросы завершатся до замены старых инстансов.",
    description:
      "Settings: confirmation body for a setting whose save starts a deploy (w4/616)",
  },
  "services.settingRedeployConfirmBodyNeverLive": {
    message:
      "Сервис будет развёрнут с новой настройкой. Пока ничего не обслуживается — он запустится, когда деплой завершится успешно.",
    description:
      "Settings: deploying-setting confirmation body for a service that has never gone live (w4/616)",
  },
  "services.preDeployConfirmBody": {
    message:
      "Сервис будет развёрнут заново, а новая команда выполнится до запуска нового релиза. Текущие запросы завершатся до замены старых инстансов.",
    description:
      "Settings: Pre-Deploy Command change confirmation body (w4/616)",
  },
  "services.preDeployConfirmBodyNeverLive": {
    message:
      "Сервис будет развёрнут, а новая команда выполнится до запуска релиза. Пока ничего не обслуживается — он запустится, когда деплой завершится успешно.",
    description:
      "Settings: Pre-Deploy Command confirmation body for a service that has never gone live (w4/616)",
  },
  "services.preDeploySuccess": {
    message: "Команда перед деплоем обновлена. Запущен новый деплой.",
    description: "Toast after setPreDeployCommand succeeds",
  },
  "services.preDeployError": {
    message: "Не удалось обновить команду перед деплоем. Попробуйте ещё раз.",
    description: "Toast after setPreDeployCommand fails",
  },
  "services.autoDeployLabel": {
    message: "Автодеплой",
    description: "Build & Deploy: label for the auto-deploy toggle",
  },
  "services.autoDeployOnCommit": {
    message: "При коммите",
    description:
      "Auto-Deploy select option: redeploy on every matching git push (Render's autoDeployTrigger 'commit', w5/m53)",
  },
  "services.autoDeployAfterChecks": {
    message: "После успешных проверок CI",
    description:
      "Auto-Deploy select option: redeploy a pushed commit once all its GitHub checks pass (Render's autoDeployTrigger 'checksPass', w1/m181)",
  },
  "services.autoDeployOn": {
    message: "Вкл.",
    description:
      "Auto-Deploy select option for a Build-Source-linked service: deploy whenever a new build of the Build Source succeeds",
  },
  "services.autoDeployOff": {
    message: "Выкл.",
    description:
      "Auto-Deploy select option: never redeploy on push (Render's autoDeployTrigger 'off')",
  },
  "services.autoDeployEdit": {
    message: "Изменить автодеплой",
    description:
      "Accessible label for the Auto-Deploy select's edit-pencil button",
  },
  "services.autoDeployViaGitHub": {
    message:
      "Push в отслеживаемую ветку автоматически запускает повторный деплой через приложение GitHub.",
    description:
      "Build & Deploy: source indicator when the connected GitHub App installation grants THIS repo (pushDeliveryMethod github_app)",
  },
  "services.autoDeployViaWebhook": {
    message:
      "Push запускает повторный деплой, только если ручной git-вебхук репозитория настроен с BEX_WEBHOOK_SECRET этой установки.",
    description:
      "Build & Deploy: source indicator when the GitHub App cannot deliver a push for this repo — no connection, another git host, or a repo the installation does not grant (pushDeliveryMethod manual_webhook)",
  },
  "services.autoDeployUnavailable": {
    message:
      "Автодеплой не может работать для этого репозитория: GitHub не отправляет bex свои push-события. Подключите репозиторий через приложение GitHub или запускайте деплои через Deploy Hook.",
    description:
      "Build & Deploy: source indicator when no push can reach bex for this repo — the GitHub App does not cover it and this install rejects the shared manual webhook key (pushDeliveryMethod unavailable, w4/483)",
  },
  "services.autoDeployDeliveryUnknown": {
    message:
      "Проверяем, как push в отслеживаемую ветку доходит до bex… Если это не заканчивается, GitHub недоступен, и способ доставки не удаётся подтвердить.",
    description:
      "Build & Deploy: source indicator while the per-repo push-delivery check is loading or returned unknown (GitHub unreachable) — states the uncertainty instead of naming a mechanism (w6/m99)",
  },
  "services.autoDeployOnSuccess": {
    message: "Автодеплой включён.",
    description: "Toast after enabling auto-deploy",
  },
  "services.autoDeployChecksSuccess": {
    message: "Автодеплой теперь ждёт успешного прохождения проверок CI.",
    description: "Toast after choosing After CI Checks Pass",
  },
  "services.autoDeployOffSuccess": {
    message: "Автодеплой выключен.",
    description: "Toast after disabling auto-deploy",
  },
  "services.autoDeployError": {
    message: "Не удалось изменить автодеплой. Попробуйте ещё раз.",
    description: "Toast after setAutoDeploy fails",
  },
  "services.deployHookTitle": {
    message: "Deploy Hook",
    description: "Settings tab: secret Deploy Hook section title",
  },
  "services.deployHookDescription": {
    message: "Запускайте деплой из CI с помощью одного секретного URL.",
    description: "Settings tab: Deploy Hook section description",
  },
  "services.deployHookURLLabel": {
    message: "URL Deploy Hook",
    description: "Accessible label for the secret Deploy Hook URL field",
  },
  "services.deployHookReveal": {
    message: "Показать URL Deploy Hook",
    description: "Accessible label for the reveal-secret button",
  },
  "services.deployHookHide": {
    message: "Скрыть URL Deploy Hook",
    description: "Accessible label for the hide-secret button",
  },
  "services.deployHookCopy": {
    message: "Копировать URL Deploy Hook",
    description: "Accessible label for the Deploy Hook copy button",
  },
  "services.deployHookCopied": {
    message: "URL Deploy Hook скопирован.",
    description: "Toast after copying the Deploy Hook URL",
  },
  "services.deployHookCopyError": {
    message: "Не удалось скопировать URL Deploy Hook.",
    description: "Toast after Deploy Hook URL clipboard failure",
  },
  "services.deployHookSecretHint": {
    message:
      "Держите этот URL в секрете. Любой, у кого он есть, может развернуть этот сервис без API-ключа.",
    description: "Security warning below the Deploy Hook URL",
  },
  "services.deployHookRegenerate": {
    message: "Пересоздать хук",
    description: "Deploy Hook rotation button",
  },
  "services.deployHookRegenerateTitle": {
    message: "Пересоздать Deploy Hook?",
    description: "Deploy Hook rotation confirmation title",
  },
  "services.deployHookRegenerateWarning": {
    message:
      "Текущий URL перестанет работать немедленно. Обновите все системы CI, cron-задания и интеграции, которые его используют.",
    description: "Deploy Hook rotation confirmation warning",
  },
  "services.deployHookCancel": {
    message: "Отменить",
    description: "Deploy Hook rotation confirmation cancel button",
  },
  "services.deployHookRegenerateConfirm": {
    message: "Пересоздать",
    description: "Deploy Hook rotation confirmation action",
  },
  "services.deployHookRegenerated": {
    message: "Deploy Hook пересоздан. Старый URL больше не работает.",
    description: "Toast after successful Deploy Hook rotation",
  },
  "services.deployHookRegenerateError": {
    message: "Не удалось пересоздать Deploy Hook. Попробуйте ещё раз.",
    description: "Toast after Deploy Hook rotation fails",
  },
  "services.deployHookLoadError": {
    message: "Не удалось загрузить URL Deploy Hook.",
    description: "Deploy Hook section query error",
  },
  "services.colType": {
    message: "Тип",
    description: "Services table column header (service type)",
  },
  "services.typeWeb": {
    message: "Web Service",
    description: "Service-type badge: an HTTP service exposed at a URL",
  },
  "services.typePrivate": {
    message: "Private Service",
    description:
      "Service-type badge: an HTTP service reachable only in-cluster",
  },
  "services.typeWorker": {
    message: "Background Worker",
    description: "Service-type badge: runs with no HTTP port/URL",
  },
  "services.typeCron": {
    message: "Cron Job",
    description: "Service-type badge: runs a command on a schedule",
  },
  "services.typeStatic": {
    message: "Static Site",
    description:
      "Service-type badge: built output served from the object-store origin",
  },
  "services.staticTitle": {
    message: "Static Site",
    description:
      "Settings section title for a static site's publish dir + edge rules",
  },
  "services.staticDescription": {
    message:
      "Каталог опубликованного вывода и правила edge, применяемые при его отдаче.",
    description: "Static Site settings section description",
  },
  "services.staticEdgeRulesHint": {
    message:
      "У редиректов/рерайтов и заголовков ответа есть отдельные страницы:",
    description:
      "Settings hint pointing at the dedicated Redirects/Rewrites + Headers pages",
  },
  "services.staticCancel": {
    message: "Отменить",
    description: "Cancel an inline edit",
  },
  "services.publishPathEscapes": {
    message:
      "Этот путь выходит за пределы репозитория. Каталог публикации определяется относительно корневого каталога, поэтому уберите сегменты ...",
    description:
      "Inline error under a repo-backed static site's publish directory whose .. segments leave the checkout (w21/050)",
  },
  "services.publishPathControlChar": {
    message: "Не должно содержать управляющий символ или перевод строки",
    description:
      "Inline error under a static site's publish directory with a control character (w21/050)",
  },
  "services.publishPathLabel": {
    message: "Каталог публикации",
    description: "Label for a static site's publishPath",
  },
  "services.publishPathPlaceholder": {
    message: "dist",
    description: "Placeholder for the publish directory input",
  },
  "services.publishPathEdit": {
    message: "Изменить каталог публикации",
    description:
      "Accessible label for the publish-directory edit-pencil button",
  },
  "services.publishPathHint": {
    message:
      "Каталог собранного вывода, который отдаётся как корень сайта (напр. dist, build, public). Его изменение публикует сайт заново.",
    description: "Help text under the publish directory field",
  },
  "services.publishPathSaved": {
    message: "Каталог публикации обновлён",
    description: "Toast after saving a static site's publishPath",
  },
  "services.publishPathRepublishNote": {
    message: "Сайт скоро будет опубликован заново.",
    description: "Toast description after changing publishPath",
  },
  "services.publishPathError": {
    message: "Не удалось обновить каталог публикации",
    description: "Error toast for a failed publishPath change",
  },
  "services.routesTitle": {
    message: "Редиректы и рерайты",
    description: "Title for the static-site routes editor",
  },
  "services.routesHint": {
    message:
      "Правила сопоставляются по порядку, побеждает первое совпадение. Редирект возвращает 301; рерайт отдаёт другой путь (SPA-фолбэк переписывает /* на /index.html). Сегмент :name захватывает один сегмент пути, напр. /blog/posts/:postid → /blog/:postid.",
    description: "Help text for the routes editor",
  },
  "services.routeAdd": {
    message: "Добавить правило",
    description: "Add a route rule",
  },
  "services.routeType": {
    message: "Действие",
    description: "Route action column (Redirect or Rewrite)",
  },
  "services.routeSource": {
    message: "Источник",
    description: "Route source-path column",
  },
  "services.routeDestination": {
    message: "Назначение",
    description: "Route destination-path column",
  },
  "services.routeRewrite": {
    message: "Рерайт",
    description: "Route type: rewrite",
  },
  "services.routeRedirect": {
    message: "Редирект",
    description: "Route type: redirect",
  },
  "services.routeTypeAria": {
    message: "Действие правила {n}",
    description:
      "A route rule's action select (aria-label), named by its row as Remove rule {n} is (w4/541)",
  },
  "services.routeSourceAria": {
    message: "Источник правила {n}",
    description:
      "A route rule's source field (aria-label), named by its row (w4/541)",
  },
  "services.routeDestinationAria": {
    message: "Назначение правила {n}",
    description:
      "A route rule's destination field (aria-label), named by its row (w4/541)",
  },
  "services.routeMoveUp": {
    message: "Переместить правило {n} выше",
    description: "Move a route rule higher in priority order (aria-label)",
  },
  "services.routeMoveDown": {
    message: "Переместить правило {n} ниже",
    description: "Move a route rule lower in priority order (aria-label)",
  },
  "services.routeRemove": {
    message: "Удалить правило {n}",
    description: "Remove a route rule (aria-label)",
  },
  "services.routesLimitReached": {
    message: "Достигнут лимит: {max} правил.",
    description:
      "Helper note shown when the static-site routes editor reaches the 100-rule limit",
  },
  "services.routesLimitExceeded": {
    message:
      "Допускается не более {max} правил. Удалите лишние правила для сохранения.",
    description:
      "Inline error blocking Save when a static-site routes draft exceeds the 100-rule limit",
  },
  "services.routesSave": {
    message: "Сохранить маршруты",
    description: "Save the routes list",
  },
  "services.staticRuleRequired": {
    message: "Обязательное поле",
    description: "Inline error under an empty static-site rule field (w4/145)",
  },
  "services.staticRulePathSlash": {
    message: "Должен быть путь, начинающийся с /",
    description:
      "Inline error under a static-site rule path that doesn't start with / (w4/145)",
  },
  "services.staticRuleExternalHost": {
    message:
      "Используйте обычный http(s) URL с фиксированным хостом, напр. https://example.org/new",
    description:
      "Inline error under a redirect destination that is an absolute URL without a literal host (w8/162)",
  },
  "services.staticRuleRewritePublicHost": {
    message:
      "Должен быть публично доступный хост, а не приватный, локальный (loopback), link-local или внутренний адрес",
    description:
      "Inline error under an external rewrite destination targeting a non-public or cluster-internal host (ADR103 #4)",
  },
  "services.staticRuleLocalPath": {
    message: "Должен быть путь на этом сайте, а не //host",
    description:
      "Inline error under a redirect/rewrite destination that is a network-path reference (w4/145)",
  },
  "services.staticRuleDestinationPathOrUrl": {
    message: "Должен быть путь или URL http(s)",
    description:
      "Inline error under a redirect/rewrite destination whose first segment reads as a scheme other than http(s), such as javascript: (w33/007)",
  },
  "services.staticRuleFixRows": {
    message: "Исправьте отмеченные строки, чтобы сохранить.",
    description:
      "Note beside a disabled Save while a static-site rule row is invalid (w4/145)",
  },
  "services.staticRuleEmptyRow": {
    message: "Заполните или удалите пустую строку, чтобы сохранить.",
    description:
      "Note beside a disabled Save while a static-site rule row is still completely empty (w4/145)",
  },
  "services.staticRuleRow": {
    message: "Строка {row}:",
    description:
      "Prefix naming the 1-based rule row in a server refusal, replacing its zero-based wire index (w4/145)",
  },
  "services.staticRulePathTooLong": {
    message: "Не более 2048 байт",
    description:
      "Inline error under an over-long static-site rule path; the server counts UTF-8 bytes, so a Chinese character is 3 (w4/402, w21/043)",
  },
  "services.staticRuleSourceRepeatsPlaceholder": {
    message: "Каждый :name может встречаться в источнике только один раз",
    description:
      "Inline error under a redirect/rewrite source that declares the same :name placeholder twice (w21/043)",
  },
  "services.staticRuleUndeclaredPlaceholder": {
    message: "Использует :name, который не объявлен в источнике",
    description:
      "Inline error under a redirect/rewrite destination whose :name placeholder (other than :splat) the source never declares (w21/043)",
  },
  "services.staticRuleHeaderNameTooLong": {
    message: "Не более 256 символов",
    description: "Inline error under an over-long header name (w4/402)",
  },
  "services.staticRuleHeaderNameInvalid": {
    message: "Недопустимое имя HTTP-заголовка",
    description:
      "Inline error under a header name with characters a header name can't hold (w4/402)",
  },
  "services.staticRuleHeaderNameReserved": {
    message:
      "Этот заголовок устанавливается сервером и не может быть переопределён",
    description:
      "Inline error under a reserved header name such as Content-Length (w4/402)",
  },
  "services.staticRuleHeaderValueTooLong": {
    message: "Не более 4096 байт",
    description: "Inline error under an over-long header value (w4/402)",
  },
  "services.staticRuleHeaderValueInvalid": {
    message: "Содержит символ, недопустимый в значении заголовка",
    description:
      "Inline error under a header value with a control character (w4/402)",
  },
  "services.staticRuleCookieDomain": {
    message: "Set-Cookie не может задавать Domain на общем хостинге",
    description:
      "Inline error under a Set-Cookie value carrying a Domain attribute (w4/402)",
  },
  "services.staticRoutesSaved": {
    message: "Маршруты обновлены",
    description: "Toast after saving routes",
  },
  "services.staticRoutesError": {
    message: "Не удалось обновить маршруты",
    description: "Error toast for a failed routes save",
  },
  "services.headersTitle": {
    message: "Заголовки ответа",
    description: "Title for the static-site custom-headers editor",
  },
  "services.headersHint": {
    message:
      "Пользовательские заголовки ответа добавляются к ответам с подходящим путём. Заголовки обрамления тела и соединения, такие как Content-Length, устанавливаются сервером и не могут быть переопределены. Задавайте Content-Encoding только для файлов, которые действительно хранятся в сжатом виде.",
    description: "Help text for the headers editor",
  },
  "services.headerAdd": {
    message: "Добавить заголовок",
    description: "Add a custom header",
  },
  "services.headerPath": {
    message: "Путь",
    description: "Header path column",
  },
  "services.headerName": {
    message: "Название",
    description: "Header name column",
  },
  "services.headerValue": {
    message: "Значение",
    description: "Header value column",
  },
  "services.headerPathAria": {
    message: "Путь заголовка {n}",
    description:
      "A header rule's path field (aria-label), named by its row as Remove header {n} is (w4/541)",
  },
  "services.headerNameAria": {
    message: "Название заголовка {n}",
    description:
      "A header rule's name field (aria-label), named by its row (w4/541)",
  },
  "services.headerValueAria": {
    message: "Значение заголовка {n}",
    description:
      "A header rule's value field (aria-label), named by its row (w4/541)",
  },
  "services.headerRemove": {
    message: "Удалить заголовок {n}",
    description: "Remove a header (aria-label)",
  },
  "services.headersLimitReached": {
    message: "Достигнут лимит: {max} заголовков.",
    description:
      "Helper note shown when the static-site headers editor reaches the 100-header limit",
  },
  "services.headersLimitExceeded": {
    message:
      "Допускается не более {max} заголовков. Удалите лишние заголовки для сохранения.",
    description:
      "Inline error blocking Save when a static-site headers draft exceeds the 100-header limit",
  },
  "services.headersSave": {
    message: "Сохранить заголовки",
    description: "Save the headers list",
  },
  "services.staticHeadersSaved": {
    message: "Заголовки обновлены",
    description: "Toast after saving headers",
  },
  "services.staticHeadersError": {
    message: "Не удалось обновить заголовки",
    description: "Error toast for a failed headers save",
  },
  "services.typeUnknown": {
    message: "Сервис",
    description: "Service-type badge fallback for an unrecognized type",
  },
  "services.cronRunColDuration": {
    message: "Длительность",
    description:
      "Cron Runs page: the Duration column's header, and a row's duration for assistive tech (Render's DURATION, w3/m556)",
  },
  "services.cronRunStatusSucceeded": {
    message: "Запуск успешен",
    description:
      "Cron Runs page: a successful run's status, in its icon's tooltip (Render's text, w3/m556)",
  },
  "services.cronRunStatusFailed": {
    message: "Запуск не удался",
    description:
      "Cron Runs page: a failed run's status, in its icon's tooltip (Render's text, w3/m556)",
  },
  "services.cronRunStatusCanceled": {
    message: "Отменён",
    description:
      "Cron Runs page: a canceled run's status in its icon's tooltip, and its line when no one is named as canceling it (Render's text, w3/m556)",
  },
  "services.cronRunStatusInProgress": {
    message: "Выполняется",
    description:
      "Cron Runs page: the status of a run that has not ended, started or not, in its icon's tooltip (Render's text, w3/m556)",
  },
  "services.cronRunStatusLastSuccessful": {
    message: "Последний успешный запуск",
    description:
      "Cron Runs page: the newest successful run's status, in its icon's tooltip (Render's text, w3/m556)",
  },
  "services.cronRunCancel": {
    message: "Отменить",
    description:
      "Cron Runs page: a run in progress's Cancel button, which cancels it at once (Render's text, w3/m556)",
  },
  "services.cronRunCancelError": {
    message: "Не удалось отменить запуск Cron Job.",
    description: "Toast after cron run cancellation fails",
  },
  "services.cronTriggerRun": {
    message: "Запустить сейчас",
    description: "Button that fires an immediate cron run (Render parity)",
  },
  "services.cronTriggerError": {
    message: "Не удалось инициировать запуск. Попробуйте ещё раз чуть позже.",
    description:
      "Toast, kept until dismissed, when Trigger Run fails and the server gave no message (Render's text, w3/m555)",
  },
  "services.cronTriggerForbidden": {
    message: "У вас нет прав на запуск этого Cron Job.",
    description:
      "Toast, kept until dismissed, when Trigger Run is refused for permission (Render's text, w3/m555)",
  },
  "services.cronTriggerNoBuild": {
    message: "Успешная сборка не найдена. Откройте {deploys}.",
    description:
      "Tooltip of a disabled Trigger Run on a repo-backed cron job whose build never succeeded; {deploys} is a link to its Deploys page, named by services.navDeploys (Render's text, w3/m555)",
  },
  "services.cronTriggerSuspended": {
    message: "Возобновите этот Cron Job, чтобы запустить его.",
    description:
      "Tooltip of a disabled Trigger Run while the cron job is suspended, shown in the Runs page's empty states (Render's text, w3/m556)",
  },
  "services.cronRunsLoadMore": {
    message: "Загрузить ещё",
    description: "Cron run history pagination button",
  },
  "services.cronRunsLoadingMore": {
    message: "Загрузка…",
    description: "Cron run history pagination busy label",
  },
  "services.cronRunsLoadError": {
    message: "Не удалось загрузить запуски Cron Job.",
    description: "Cron run history read error",
  },
  "services.cronRunsLoadFailed": {
    message:
      "К сожалению, не удалось загрузить запуски этого Cron Job. Обновите страницу и попробуйте ещё раз.",
    description:
      "Cron Runs page: the warning shown in place of the list when the runs could not be read (Render's text, w3/m556)",
  },
  "services.cronRunsSearchPlaceholder": {
    message: "Поиск запусков Cron Job",
    description:
      "Cron Runs page: the search field's placeholder and name (Render's text, w3/m556)",
  },
  "services.cronRunsSearchClear": {
    message: "Очистить поиск",
    description:
      "Cron Runs page: the search field's clear button, for assistive tech (w3/m556)",
  },
  "services.cronRunsColRun": {
    message: "Запуск",
    description:
      "Cron Runs page: the list's first column header, before the count (Render's RUN, w3/m556)",
  },
  "services.cronRunsColTrigger": {
    message: "Триггер",
    description:
      "Cron Runs page: the Trigger column's header, and a row's trigger for assistive tech (Render's TRIGGER, w3/m556)",
  },
  "services.cronRunTitle": {
    message: "Запуск Cron Job",
    description: "Cron Runs page: a run row's title (Render's text, w3/m556)",
  },
  "services.cronRunStartedAgo": {
    message: "Запущен {timestamp}",
    description:
      'Cron Runs page: when a run started, under its title; {timestamp} is elapsed text like "2 hours ago" (Render\'s "Run 21h ago", w3/m556)',
  },
  "services.cronRunBy": {
    message: "пользователем {user}",
    description:
      'Cron Runs page: after when a run started, the email of the user who triggered it (Render\'s "by <user>", w3/m556)',
  },
  "services.cronRunByYou": {
    message: "вами",
    description:
      'Cron Runs page: after when a run started, when the viewer triggered it (Render\'s "by you", w3/m556)',
  },
  "services.cronRunCanceledBy": {
    message: "Отменён пользователем {user}",
    description:
      "Cron Runs page: a canceled run's line naming the email of the user who canceled it (Render's text, w3/m556)",
  },
  "services.cronRunCanceledByYou": {
    message: "Отменён вами",
    description:
      "Cron Runs page: a canceled run's line when the viewer canceled it (Render's \"Canceled by you\", w3/m556)",
  },
  "services.cronRunTriggerScheduled": {
    message: "По расписанию",
    description:
      "Cron Runs page: the trigger of a run the schedule started (Render's text, w3/m556)",
  },
  "services.cronRunTriggerManual": {
    message: "Вручную",
    description:
      "Cron Runs page: the trigger of a run a user started (Render's text, w3/m556)",
  },
  "services.cronRunsNoMatchTitle": {
    message: "Ничего не найдено",
    description:
      "Cron Runs page: title when the search matches none of the loaded runs (Render's text, w3/m556)",
  },
  "services.cronRunsNoMatchBody": {
    message: "Не нашли нужное? Измените запрос и проверьте, нет ли опечаток.",
    description:
      "Cron Runs page: body when the search matches none of the loaded runs (Render's text, w3/m556)",
  },
  "services.cronRunsResetSearch": {
    message: "Сбросить поиск",
    description:
      "Cron Runs page: the button that clears a search that matched nothing (Render's text, w3/m556)",
  },
  "services.cronRunsEmptyRecentTitle": {
    message: "Этот Cron Job не запускался последние 90 дней.",
    description:
      "Cron Runs page: title when a cron job whose build succeeded lists no runs (Render's text, w3/m556)",
  },
  "services.cronRunsEmptyRecentBody": {
    message:
      "Можно запустить его вручную или дождаться следующего запуска по расписанию.",
    description:
      "Cron Runs page: body when a cron job whose build succeeded lists no runs, above Trigger Run (Render's text, w3/m556)",
  },
  "services.cronRunsEmptyNeverTitle": {
    message: "Этот Cron Job ещё не запускался.",
    description:
      "Cron Runs page: title when a cron job whose build never succeeded has no runs (Render's text, w3/m556)",
  },
  "services.cronRunsEmptyNeverBody": {
    message:
      "Он запустится после завершения первой сборки, или его можно запустить вручную.",
    description:
      "Cron Runs page: body when a cron job whose build never succeeded has no runs, above Trigger Run (Render's text, w3/m556)",
  },
  "services.cronRunsCount_one": {
    message: "{count} запуск",
    description:
      "Cron Runs page: the list's count, for assistive tech, beside RUN (Render's \"30 runs\", w3/m556)",
  },
  "services.cronRunsCount_few": {
    message: "{count} запуска",
    description:
      "Cron Runs page: the list's count, for assistive tech, beside RUN (Render's \"30 runs\", w3/m556)",
  },
  "services.cronRunsCount_many": {
    message: "{count} запусков",
    description:
      "Cron Runs page: the list's count, for assistive tech, beside RUN (Render's \"30 runs\", w3/m556)",
  },
  "services.cronRunsCount_other": {
    message: "{count} запуска",
    description:
      "Cron Runs page: the list's count, for assistive tech, beside RUN (Render's \"30 runs\", w3/m556)",
  },
  "services.suspendCardDescription": {
    message:
      "Приостановка завершит работу вашего сервиса и остановит обслуживание трафика. Его URL и сертификаты сохраняются, и вы можете возобновить его в любой момент.",
    description:
      "Settings tab suspend section description, for the types served at a public host",
  },
  "services.suspendCardDescriptionNoUrl": {
    message:
      "Приостановка завершит работу вашего сервиса. Вы можете возобновить его в любой момент.",
    description:
      "Settings tab suspend section description, for private services and background workers — neither has a public URL or certificates to keep",
  },
  "services.resumeCardDescription": {
    message:
      "Возобновление вернёт ваш сервис в работу, и он снова начнёт обслуживать трафик.",
    description: "Settings tab resume section description",
  },
  "services.resumeCardDescriptionCrashLoop": {
    message:
      "Мы приостановили этот сервис, потому что в течение 24 часов он многократно не мог запуститься и стать работоспособным. Частые причины — ошибка конфигурации, ошибка в коде приложения или слишком малый тариф вычислений. Устраните причину, затем возобновите сервис, чтобы вернуть его в работу.",
    description:
      "Settings tab resume section description for a service the platform suspended for a crash loop (stuck_crashlooping)",
  },
  "services.resumeCardDescriptionCron": {
    message: "Возобновление этого Cron Job возобновит запуски по расписанию.",
    description: "Settings tab resume section description for a cron job",
  },
  "services.deleteOrSuspendTitle": {
    message: "Удалить или приостановить",
    description:
      "Settings tab: the last section's title, Render's \"Delete or suspend\": the delete row, then the suspend or resume row (w1/m1125)",
  },
  "services.dangerZoneDescription": {
    message:
      "Удаление сервиса безвозвратно удаляет его, его деплой и его URL. Это действие нельзя отменить.",
    description:
      "Settings tab delete section description, for the types served at a public host",
  },
  "services.dangerZoneDescriptionNoUrl": {
    message:
      "Удаление сервиса безвозвратно удаляет его и его деплой. Это действие нельзя отменить.",
    description:
      "Settings tab delete section description, for private services, background workers and cron jobs — none of which have a URL to remove",
  },
  "services.deleteButton": {
    message: "Удалить сервис",
    description: "Danger-zone button that opens the delete-confirm dialog",
  },
  "services.deleteConfirmTitle": {
    message: "Удалить {name}?",
    description: "Delete-confirm dialog title",
  },
  "services.deleteConfirmBody": {
    message:
      "Это действие нельзя отменить. Вы уверены, что хотите удалить этот сервис ({type})?",
    description:
      "Delete-confirm dialog body ({type} = lowercase Render type words, e.g. 'web service')",
  },
  "services.deleteConfirmPrompt": {
    message: "Введите {phrase} ниже для подтверждения.",
    description:
      "Body prompt naming Render's exact 'sudo delete <type> <name>' phrase (rendered bold by SudoCommandField)",
  },
  "services.deleteCancel": {
    message: "Отменить",
    description: "Delete-confirm dialog cancel button",
  },
  "services.deleteConfirm": {
    message: "Удалить сервис",
    description:
      "Delete-confirm dialog submit button (armed once the name matches)",
  },
  "services.deleteSuccess": {
    message: "{name} удалён",
    description: "Toast on a successful service delete",
  },
  "services.deleteError": {
    message: "Не удалось удалить {name}",
    description: "Toast on a failed service delete",
  },
  "services.newServiceButton": {
    message: "Новый сервис",
    description:
      "Button on the services list page that opens the create wizard",
  },
  "services.createTitle": {
    message: "Новый сервис",
    description: "Create-wizard page title",
  },
  "services.createWebTitle": {
    message: "Новый Web Service",
    description:
      "Create-wizard page title when the web_service type is selected",
  },
  "services.createWebDescription": {
    message: "Разверните Web Service из Git-репозитория или образа Docker.",
    description:
      "Create-wizard page subtitle when the web_service type is selected",
  },
  "services.createPrivateTitle": {
    message: "Новый Private Service",
    description:
      "Create-wizard page title when the private_service type is selected",
  },
  "services.createPrivateDescription": {
    message: "Разверните Private Service из Git-репозитория или образа Docker.",
    description:
      "Create-wizard page subtitle when the private_service type is selected",
  },
  "services.createWorkerTitle": {
    message: "Новый Background Worker",
    description:
      "Create-wizard page title when the background_worker type is selected",
  },
  "services.createWorkerDescription": {
    message:
      "Разверните Background Worker из Git-репозитория или образа Docker.",
    description:
      "Create-wizard page subtitle when the background_worker type is selected",
  },
  "services.createStaticTitle": {
    message: "Новый Static Site",
    description:
      "Create-wizard page title when the static_site type is selected",
  },
  "services.createStaticDescription": {
    message: "Соберите и разверните Static Site из Git-репозитория.",
    description:
      "Create-wizard page subtitle when the static_site type is selected",
  },
  "services.createCronTitle": {
    message: "Новый Cron Job",
    description: "Create-wizard page title when the cron_job type is selected",
  },
  "services.createCronDescription": {
    message: "Запускайте команду по повторяющемуся расписанию.",
    description:
      "Create-wizard page subtitle when the cron_job type is selected",
  },
  "services.createSourceTitle": {
    message: "Исходный код",
    description: "Create-wizard source-picker section label",
  },
  "services.createTabGitHub": {
    message: "GitHub",
    description: "Create-wizard source-tab label for connected GitHub repos",
  },
  "services.createTabPublicGit": {
    message: "Публичный Git URL",
    description: "Create-wizard source-tab label for a public git URL",
  },
  "services.createTabImage": {
    message: "Готовый образ",
    description: "Create-wizard source-tab label for a pre-built Docker image",
  },
  "services.createRepoSearchShort": {
    message: "Поиск…",
    description:
      "Repository search placeholder where the field is narrow (a phone); the field keeps its full accessible name",
  },
  "services.createRepoCurrent": {
    message: "Текущий",
    description:
      "Update Source repository list: tag on the repository the service uses now, shown once another one is chosen",
  },
  "services.createRepoSearchPlaceholder": {
    message: "Поиск репозиториев…",
    description: "Create-wizard GitHub tab repo-search input placeholder",
  },
  "services.createRepoPrivateBadge": {
    message: "Приватный",
    description: "Badge on a private GitHub repo row in the repo picker",
  },
  "services.createRepoEmpty": {
    message: "Репозитории не найдены.",
    description:
      "Create-wizard GitHub tab empty state (no repos in the installation)",
  },
  "services.createRepoNoMatch": {
    message: "Нет репозиториев, соответствующих вашему запросу.",
    description:
      "Create-wizard GitHub tab empty state when the search filter returns nothing",
  },
  "services.createRepoEmptyHint": {
    message:
      "Дайте bex доступ к репозиторию на GitHub или подключите другой аккаунт.",
    description:
      "Source picker GitHub tab, under the empty state: what to do when the connected accounts grant no repository. Credentials is the menu beside the search field",
  },
  "services.createRepoLoadError": {
    message: "Не удалось загрузить ваши репозитории.",
    description:
      "Source picker GitHub tab: the repository list could not be read, shown with a Try again button. Not the same as having no repositories",
  },
  "services.createRepoListLabel": {
    message: "Репозитории",
    description:
      "Accessible name of the repository list in the source picker's GitHub tab",
  },
  "services.createRepoClearSearch": {
    message: "Сбросить поиск",
    description:
      "Source picker GitHub tab: button under the no-match message that empties the repository search field",
  },
  "services.sourceNoChangesDeploy": {
    message: "Нет изменений для деплоя.",
    description:
      "Update Source dialog footer, beside a disabled Deploy button (the GitHub, Public Git and Build source tabs): the dialog still shows the service's current source and build settings, so there is nothing to deploy",
  },
  "services.sourceNoChangesConnect": {
    message: "Нет изменений для подключения.",
    description:
      "Update Source dialog footer, beside a disabled Connect button (the Existing Image tab): the dialog still shows the image and registry credential the service already runs, so there is nothing to connect",
  },
  "services.sourceSelectRepo": {
    message: "Выберите репозиторий.",
    description:
      "Update Source dialog footer: why Deploy is disabled on the GitHub tab before a repository is picked",
  },
  "services.sourceSelectBuildSource": {
    message: "Выберите источник сборки.",
    description:
      "Update Source dialog footer: why Deploy is disabled on the Build source tab before one is picked",
  },
  "services.sourceEnterRepoUrl": {
    message: "Введите URL репозитория.",
    description:
      "Update Source dialog footer: why Deploy is disabled on the Public Git URL tab while the URL field is empty",
  },
  "services.sourceEnterImage": {
    message: "Введите образ.",
    description:
      "Update Source dialog footer: why Connect is disabled on the Existing Image tab while the image field is empty",
  },
  "services.createRepoOpenCredentials": {
    message: "Открыть «Учётные данные»",
    description:
      "Source picker GitHub tab: button under the empty repository list that opens the Credentials menu beside the search field",
  },
  "services.sourcePending": {
    message: "Новый источник: {source}",
    description:
      "Update Source dialog footer: names what the primary button (Deploy, or Connect on the Existing Image tab) will deploy. {source} is a repository and branch, an image, or a build source's name",
  },
  "services.sourceBranchLocked": {
    message: "Доступно после выбора репозитория.",
    description:
      "Update Source dialog: helper under the disabled Branch field before a repository is picked or a valid URL entered",
  },
  "services.sourceNoBuildSources": {
    message: "Нет источников сборки для выбора.",
    description:
      "Update Source dialog footer: why Deploy is disabled on the Build source tab when the workspace has no build sources",
  },
  "services.sourceFixField": {
    message: "Заполните поля выше, чтобы продолжить.",
    description:
      "Update Source dialog footer: why the primary button (Deploy, or Connect on the Existing Image tab) is disabled while a field is malformed (its own message is under it) or a required one is empty",
  },
  "services.createRepoNoMatchHint": {
    message:
      "Нет в списке? Дайте bex доступ к нему на GitHub или подключите другой аккаунт.",
    description:
      "Source picker GitHub tab, under the no-match message: the usual cause is a repository the connected accounts do not grant. Shown with Clear search and Open Credentials buttons",
  },
  "services.sourceBranchLockedUrl": {
    message: "Доступно после ввода URL репозитория.",
    description:
      "Update Source dialog, Public Git URL tab: helper under the disabled Branch field before a valid URL is entered",
  },
  "services.createGitConnectPromptTitle": {
    message: "Подключить GitHub",
    description:
      "Create-wizard GitHub tab connect-prompt heading (no GitHub connection yet)",
  },
  "services.createGitConnectPromptBody": {
    message:
      "Подключите аккаунт GitHub, чтобы разворачивать сервисы из приватных или публичных репозиториев.",
    description:
      "Create-wizard GitHub tab connect-prompt body (no GitHub connection yet)",
  },
  "services.createPublicUrlLabel": {
    message: "URL репозитория",
    description: "Create-wizard Public Git URL tab input label",
  },
  "services.createPublicUrlPlaceholder": {
    message: "https://github.com/you/your-repo",
    description: "Create-wizard Public Git URL tab input placeholder",
  },
  "services.createPublicUrlError": {
    message:
      "Введите URL с https:// или SSH-URL GitHub (git@github.com:owner/repo.git).",
    description: "Create-wizard Public Git URL tab validation message",
  },
  "services.createPublicUrlFileError": {
    message: "Укажите URL репозитория, а не страницы файла.",
    description:
      "Create-wizard Public Git URL: a GitHub file (blob) page was pasted, which names no repository to build (w4/576)",
  },
  "services.createImageLabel": {
    message: "URL образа",
    description:
      "Image URL label: the Existing Image tab input in the create form, Settings' Update Source and a new Build Source, and a Build Source's Settings input (Render's 'Image URL', w1/173, w1/234)",
  },
  "services.createImagePlaceholder": {
    message: "docker.io/library/nginx:latest",
    description: "Create-wizard Existing Image tab input placeholder",
  },
  "services.createImagePortHint": {
    message:
      "bex использует порт, объявленный в образе (EXPOSE). Укажите порт ниже, только если образ слушает порт, который не объявлен.",
    description:
      "Create-wizard Existing Image tab hint: set the port below to the one the image listens on (w9/011, w6/m149)",
  },
  "services.imageCheckFullName": {
    message: "Укажите полное имя образа.",
    description:
      "Under the Image URL field: the value is not an image reference, so it is not checked (Render's 'Please supply the full name of the image.', w1/173)",
  },
  "services.imageCheckGitRepository": {
    message:
      "Недействительный URL образа — возможно, вы хотели развернуть Git-репозиторий?",
    description:
      "Settings > Update Source, under the Image URL field: a refused URL that looks like a GitHub or GitLab repository (Render's Update Image hint, w1/173)",
  },
  "services.imageUrlDescription": {
    message: "URL вашего внешнего образа.",
    description:
      "Settings > Update Source, under the Image URL label (Render's Update Image dialog: 'The image URL for your external image.', w1/173)",
  },
  "services.imageCheckHelper": {
    message: "Разверните образ из реестра Docker",
    description:
      "Helper line under the Image URL field of the create form's Existing Image tab (Render's 'Deploy an image from a Docker registry', w1/m673)",
  },
  "services.imageCheckChecking": {
    message: "Проверяем образ",
    description:
      "Accessible name of the spinner at the end of the Image URL field while bex reads the image from its registry (w1/m673)",
  },
  "services.imageCheckDoesNotExist": {
    message:
      "Публичный образ не найден. Похоже, вы используете приватный образ: добавьте учётные данные или проверьте URL образа на ошибки.",
    description:
      "Under the Image URL field: the registry has no public image at this URL and no credential is chosen (Render's does_not_exist, w1/m673)",
  },
  "services.imageCheckDoesNotExistWithCredential": {
    message: "Указанные URL образа и учётные данные реестра недействительны.",
    description:
      "Under the Image URL field: with the chosen credential the registry still has no image at this URL (Render's does_not_exist with a credential, w1/m673)",
  },
  "services.imageCheckInvalidUrl": {
    message: "Указанный URL образа недействителен.",
    description:
      "Under the Image URL field: the URL cannot name an image bex may pull (Render's invalid_input_url, w1/m673), also said without a check for a reference over 512 bytes or with a private registry host (w1/173)",
  },
  "services.imageCheckInvalidCredential": {
    message: "Указанные учётные данные реестра недействительны.",
    description:
      "Under the Image URL field: the registry refused the chosen credential (Render's invalid_registry_credential, w1/m673)",
  },
  "services.imageCheckUnsupportedPlatform": {
    message:
      "Указанный URL ведёт к образу для недопустимой платформы. Образы должны быть собраны для платформы linux/amd64.",
    description:
      "Under the Image URL field: the image is not built for linux/amd64 (Render's unsupported_platform; keep 'linux/amd64' as is, w1/m673)",
  },
  "services.imageCheckTooLarge": {
    message: "Сжатый размер этого Docker-образа превышает допустимый лимит.",
    description:
      "Under the Image URL field: the image's compressed size is over the 10 GB limit (Render's image_too_large, w1/m673)",
  },
  "services.imageCheckError": {
    message: "Произошла ошибка.",
    description:
      "Under the Image URL field: the image check failed in a way none of the specific messages names (Render's 'An error occurred.', w1/m673)",
  },
  "services.imageCheckPublic": {
    message: "Это публичный образ, доступный без учётных данных.",
    description:
      "Settings > Update source, under the Image URL field: the image is public and deployable with no credential (w1/m673)",
  },
  "services.imageCheckAuthorized": {
    message:
      "Нам удалось получить доступ к этому образу с выбранными учётными данными.",
    description:
      "Settings > Update source, under the Image URL field: the chosen credential can pull the image (w1/m673)",
  },
  "services.createBlockedImageChecking": {
    message: "Проверяем образ…",
    description:
      "Create-wizard action bar: why Deploy is held while bex checks the image against its registry (w1/m673)",
  },
  "services.createBlockedImage": {
    message:
      "Этот образ нельзя развернуть. Проверьте URL образа и учётные данные.",
    description:
      "Create-wizard action bar: why Deploy is held after the image check failed (w1/m673)",
  },
  "services.sourceCheckingImage": {
    message: "Проверяем образ…",
    description:
      "Settings > Update source footer: why Connect is held while bex checks the image against its registry (w1/m673)",
  },
  "services.createFieldPort": {
    message: "Порт",
    description: "Create wizard: service port field label",
  },
  "services.createFieldPortFromImage": {
    message: "Из образа",
    description:
      "Create wizard: port placeholder for an image-port service (a Docker-built or prebuilt-image web or private service), whose ports come from its image (w6/m148, w4/m243, w4/m323)",
  },
  "services.createFieldPortImageHint": {
    message: "Если оставить пустым, $PORT станет портом, объявленным в образе.",
    description:
      "Create wizard: port hint for an image-port private service (Docker-built or prebuilt image), whose primary is also its $PORT — blank takes the image's declared ports (w6/m148, w4/m323, w4/615)",
  },
  "services.createFieldPortImageHintWeb": {
    message:
      "Оставьте пустым, чтобы направлять трафик на порт, объявленный в образе; переменная $PORT остаётся 10000, пока вы не зададите порт.",
    description:
      "Create wizard: port hint for an image-port web service (Docker-built or prebuilt image) — the selected port gets the traffic, while $PORT stays Render's 10000 unless set (w4/m243, w4/615)",
  },
  "services.createFieldPortHint": {
    message:
      "Контейнер должен слушать порт {port}; bex направляет туда трафик и задаёт его как $PORT.",
    description: "Create wizard: service port field hint",
  },
  "services.createRegistryCredentialLabel": {
    message: "Учётные данные реестра",
    description: "Create-wizard private-image registry credential label",
  },
  "services.createRegistryCredentialPlaceholder": {
    message: "Выберите учётные данные реестра",
    description: "Create-wizard registry credential picker placeholder",
  },
  "services.createRegistryCredentialNone": {
    message: "Без учётных данных — публичный образ",
    description: "Create-wizard registry credential picker empty option",
  },
  "services.createRegistryCredentialDescription": {
    message:
      "Выберите сохранённые учётные данные рабочего пространства, если образ или базовый образ Dockerfile приватный.",
    description: "Create-wizard registry credential picker help text",
  },
  "services.registryCredentialEmpty": {
    message: "Нет сохранённых учётных данных реестра.",
    description: "Registry credential selector empty state",
  },
  "services.registryCredentialListError": {
    message: "Не удалось загрузить учётные данные реестра.",
    description: "Registry credential selector load error",
  },
  "services.registryCredentialManage": {
    message: "Управление учётными данными реестра",
    description: "Link from a service credential selector to account settings",
  },
  "services.registryCredentialAdd": {
    message: "Добавить учётные данные",
    description:
      "First item of every Credential dropdown: opens the Add Credential dialog in place (w4/m670)",
  },
  "services.registryCredentialSave": {
    message: "Сохранить учётные данные",
    description: "Service Settings registry credential save action",
  },
  "services.registryCredentialSaved": {
    message: "Учётные данные реестра обновлены.",
    description: "Toast after attaching or changing a registry credential",
  },
  "services.registryCredentialCleared": {
    message: "Учётные данные реестра удалены.",
    description: "Toast after clearing a registry credential",
  },
  "services.registryCredentialError": {
    message: "Не удалось обновить учётные данные реестра.",
    description: "Toast after a registry credential update fails",
  },
  "services.headerRegistryCredential": {
    message: "Учётные данные реестра:",
    description: "Service detail header label for a bound registry credential",
  },
  "services.createSettingsTitle": {
    message: "Настройки",
    description: "Create-wizard settings section heading",
  },
  "services.createFieldName": {
    message: "Название",
    description: "Create-wizard name input label",
  },
  "services.createFieldNamePlaceholder": {
    message: "my-service",
    description: "Create-wizard name input placeholder",
  },
  "services.createFieldNameError": {
    message:
      "Введите название не длиннее 100 символов, без переводов строки и управляющих символов.",
    description: "Create-wizard name validation message",
  },
  "services.createFieldNameResourceName": {
    message: "Имя ресурса: {name}",
    description:
      "Create-wizard preview of the resource name (slug) bex derives from a free-form service name (w5/m153)",
  },
  "services.createFieldNameTaken": {
    message: "Название уже используется",
    description:
      "Create-wizard inline error when the service name is already taken in the current workspace (w4/m19)",
  },
  "services.createFieldNameUseSuggestion": {
    message: "Использовать {name}",
    description:
      "Create-wizard button offering the suggested free name in place of a taken one (w4/m19)",
  },
  "services.createFieldNameChecking": {
    message: "Проверка доступности…",
    description:
      "Create-wizard transient message while the debounced name-availability check is in flight (w4/m19)",
  },
  "services.createFieldBranch": {
    message: "Ветка",
    description: "Create-wizard branch input label (git sources)",
  },
  "services.createFieldBranchPlaceholder": {
    message: "Ветка репозитория по умолчанию",
    description:
      "Create-wizard branch input placeholder when the repo's default is not known client-side: a blank branch builds the repository's default branch (w8/m76)",
  },
  "services.createFieldRootDir": {
    message: "Корневой каталог",
    description: "Create-wizard root-directory input label",
  },
  "services.createFieldRootDirPlaceholder": {
    message: "напр. backend",
    description: "Create-wizard root-directory input placeholder",
  },
  "services.createFieldRootDirHint": {
    message:
      "Подкаталог, из которого выполняется сборка. Оставьте пустым, чтобы использовать корень репозитория.",
    description: "Create-wizard root-directory input hint text",
  },
  "services.createFieldRuntime": {
    message: "Среда выполнения",
    description: "Create-wizard Render-compatible runtime selector label",
  },
  "services.createFieldBuildCommand": {
    message: "Команда сборки",
    description: "Create-wizard Render-compatible build command label",
  },
  "services.createFieldStartCommand": {
    message: "Команда запуска",
    description: "Create-wizard Render-compatible start command label",
  },
  "services.createFieldDockerfilePath": {
    message: "Путь к Dockerfile",
    description: "Create-wizard Dockerfile-path label for the Docker runtime",
  },
  "services.createFieldDockerfilePathPlaceholder": {
    message: "Dockerfile",
    description: "Create-wizard Dockerfile-path placeholder",
  },
  "services.createFieldDockerfilePathHint": {
    message:
      "Путь относительно корневого каталога. Оставьте пустым для Dockerfile.",
    description: "Create-wizard Dockerfile-path help text",
  },
  "services.createFieldDockerCommand": {
    message: "Docker-команда",
    description: "Create-wizard Docker CMD override label (Render wording)",
  },
  "services.createFieldDockerCommandPlaceholder": {
    message: "Использовать CMD из Dockerfile",
    description: "Create-wizard optional Docker Command placeholder",
  },
  "services.imageCommandPlaceholder": {
    message: "Использовать команду образа по умолчанию",
    description:
      "Create-wizard and settings placeholder for an Existing Image service's optional Docker Command",
  },
  "services.imageCommandHint": {
    message:
      "Переопределяет команду образа по умолчанию (его CMD). Оставьте пустым, чтобы использовать её.",
    description: "Existing Image service Settings: Docker Command help text",
  },
  "services.createRuntimeNode": {
    message: "Node",
    description: "Create-wizard Node runtime option",
  },
  "services.createRuntimePython": {
    message: "Python 3",
    description: "Create-wizard Python runtime option",
  },
  "services.createRuntimeGo": {
    message: "Go",
    description: "Create-wizard Go runtime option",
  },
  "services.createRuntimeRuby": {
    message: "Ruby",
    description: "Create-wizard Ruby runtime option",
  },
  "services.createRuntimeRust": {
    message: "Rust",
    description: "Create-wizard Rust runtime option",
  },
  "services.createRuntimeElixir": {
    message: "Elixir",
    description: "Create-wizard Elixir runtime option",
  },
  "services.createRuntimeDocker": {
    message: "Docker",
    description: "Create-wizard Docker runtime option",
  },
  "services.createFieldPlan": {
    message: "Тариф вычислений",
    description: "Create-wizard plan-picker section label",
  },
  "services.createFieldAutoDeploy": {
    message: "Автодеплой при push",
    description: "Create-wizard auto-deploy toggle label",
  },
  "services.createFieldAutoDeployHint": {
    message: "Автоматически разворачивать заново при push в эту ветку.",
    description: "Create-wizard auto-deploy toggle hint text",
  },
  "services.createCancel": {
    message: "Отмена",
    description: "Create-wizard cancel button",
  },
  "services.createSubmit": {
    message: "Развернуть сервис",
    description: "Create-wizard submit button",
  },
  "services.createSuccess": {
    message: "Развёртывание {name}…",
    description: "Toast shown after createService succeeds",
  },
  "services.createError": {
    message: "Не удалось создать {name}. Повторите попытку.",
    description: "Toast shown after createService fails",
  },
  "services.scaleSuccess_one": {
    message: "Масштабирование до {count} инстанса…",
    description:
      "Toast acknowledging that scaleService accepted the desired count; convergence is still asynchronous (singular)",
  },
  "services.scaleSuccess_few": {
    message: "Масштабирование до {count} инстансов…",
    description:
      "Toast acknowledging that scaleService accepted the desired count; convergence is still asynchronous (plural)",
  },
  "services.scaleSuccess_many": {
    message: "Масштабирование до {count} инстансов…",
    description:
      "Toast acknowledging that scaleService accepted the desired count; convergence is still asynchronous (plural)",
  },
  "services.scaleSuccess_other": {
    message: "Масштабирование до {count} инстанса…",
    description:
      "Toast acknowledging that scaleService accepted the desired count; convergence is still asynchronous (plural)",
  },
  "services.scaleError": {
    message: "Не удалось изменить число инстансов.",
    description: "Toast shown after scaleService fails",
  },
  "services.createTypePickerTitle": {
    message: "Тип сервиса",
    description: "Label above the service type picker in the create wizard",
  },
  "services.createTypeWebDesc": {
    message: "Откройте сервис по публичному URL",
    description:
      "Description shown under the Web Service type card in the create wizard",
  },
  "services.createTypePrivateDesc": {
    message: "Доступен только внутри сети платформы",
    description: "Description shown under the Private Service type card",
  },
  "services.createTypeWorkerDesc": {
    message: "Фоновая обработка без порта и URL",
    description: "Description shown under the Background Worker type card",
  },
  "services.createTypeCronDesc": {
    message: "Запуск команды по расписанию",
    description: "Description shown under the Cron Job type card",
  },
  "services.createTypeStaticDesc": {
    message: "Сборка и раздача статического сайта из объектного хранилища",
    description: "Description shown under the Static Site type card",
  },
  "services.createFieldSchedule": {
    message: "Расписание",
    description: "Label for the cron schedule field in the create wizard",
  },
  "services.createFieldSchedulePlaceholder": {
    message: "*/5 * * * *",
    description: "Placeholder for the cron schedule field",
  },
  "services.createFieldScheduleError": {
    message: "Введите корректное cron-выражение из 5 полей, напр. 0 0 * * *.",
    description: "Validation error for an invalid cron expression",
  },
  "services.createFieldCommand": {
    message: "Команда",
    description: "Label for the command field in the create wizard",
  },
  "services.createFieldCommandPlaceholder": {
    message: "python script.py",
    description: "Placeholder for the command field",
  },
  "services.createFieldCommandHint": {
    message: "Команда для периодического запуска.",
    description: "Hint text under the command field",
  },
  "services.createFieldPublishPath": {
    message: "Каталог публикации",
    description: "Label for the publish directory field in the create wizard",
  },
  "services.createFieldPublishPathPlaceholder": {
    message: "например, dist",
    description: "Placeholder for the publish directory field",
  },
  "services.createFieldPublishPathHint": {
    message:
      "Папка с собранным сайтом относительно корневого каталога (например, dist или . для самого корневого каталога).",
    description: "Hint text under the publish directory field",
  },
  "services.createFieldPublishPathRequired": {
    message:
      "Обязательное поле. Укажите каталог с результатом сборки, который будет корнем сайта, относительно корневого каталога (напр. dist, build, public или . для самого корневого каталога — корня репозитория, если корневой каталог пуст).",
    description:
      "Hint under the publish directory field while it is blank: the field is required, the placeholder is only an example",
  },
  "services.createNoPublicUrlNote": {
    message: "У этого типа сервиса нет публичного URL.",
    description:
      "Note shown for private/worker types that don't produce a public URL",
  },
  "services.createFieldEnvVarsTitle": {
    message: "Переменные окружения",
    description: "Section heading for env vars in the create wizard",
  },
  "services.createFieldEnvVarsAdd": {
    message: "Добавить переменную",
    description: "Button to add an env var row in the create wizard",
  },
  "services.envRowKey": {
    message: "Ключ переменной {n}",
    description:
      "A create-flow variable row's key field (aria-label), named by its row as its Remove button is (w4/544)",
  },
  "services.envRowValue": {
    message: "Значение переменной {n}",
    description:
      "A create-flow variable row's value field (aria-label), named by its row (w4/544)",
  },
  "services.envRowGenerate": {
    message: "Сгенерировать значение для переменной {n}",
    description:
      "A create-flow variable row's Generate button (aria-label), named by its row (w4/544)",
  },
  "services.envRowRemove": {
    message: "Удалить переменную {n}",
    description:
      "A create-flow variable row's Remove button (aria-label), named by its row (w4/544)",
  },
  "services.fileRowName": {
    message: "Имя файла для секретного файла {n}",
    description:
      "A create-flow secret file row's name field (aria-label), named by its row and starting with the dialog's visible \"File name\" label (w4/544)",
  },
  "services.fileRowContent": {
    message: "Содержимое секретного файла {n}",
    description:
      "A create-flow secret file row's contents field (aria-label), named by its row (w4/544)",
  },
  "services.fileRowRemove": {
    message: "Удалить секретный файл {n}",
    description:
      "A create-flow secret file row's Remove button (aria-label), named by its row (w4/544)",
  },
  "services.createFieldEnvVarsKey": {
    message: "Ключ",
    description: "Label for the env var key column in the create wizard",
  },
  "services.createFieldEnvVarsValue": {
    message: "Значение",
    description: "Label for the env var value column in the create wizard",
  },
  "services.createFieldEnvVarsKeyPlaceholder": {
    message: "KEY_NAME",
    description: "Placeholder for the env var key input in the create wizard",
  },
  "services.createFieldEnvVarsValuePlaceholder": {
    message: "значение",
    description: "Placeholder for the env var value input in the create wizard",
  },
  "services.createFieldSecretFilesTitle": {
    message: "Секретные файлы",
    description: "Section heading for secret files in the create wizard",
  },
  "services.createFieldSecretFilesAdd": {
    message: "Добавить секретный файл",
    description: "Button to add a create-time secret file",
  },
  "services.createFieldSecretFilesNamePlaceholder": {
    message: "credentials.json",
    description: "Placeholder for a secret file name",
  },
  "services.createFieldSecretFilesContentPlaceholder": {
    message: "Вставьте содержимое секрета",
    description: "Placeholder for secret file contents",
  },
  "services.createFieldEnvironmentTitle": {
    message: "Проект и окружение",
    description: "Create wizard grouping section title",
  },
  "services.createFieldProject": {
    message: "Проект",
    description: "Accessible label for the create project picker",
  },
  "services.createFieldProjectNone": {
    message: "Без проекта",
    description: "Unassigned option in the project picker",
  },
  "services.createFieldEnvironment": {
    message: "Окружение",
    description: "Accessible label for the create environment picker",
  },
  "services.createFieldEnvironmentNone": {
    message: "Без окружения",
    description: "Unassigned option in the environment picker",
  },
  "services.createFieldEnvironmentHint": {
    message:
      "При выборе окружения сервис также добавляется в его родительский проект.",
    description: "Hint for create-time environment assignment",
  },
  "services.navEvents": {
    message: "События",
    description: "Service-detail nav item (events tab)",
  },
  "services.navDeploys": {
    message: "Деплои",
    description:
      "Service-detail nav item (dedicated deploy-history tab, w9/002)",
  },
  "services.navRuns": {
    message: "Запуски",
    description:
      "Service-detail nav item for a cron job: its run history, Render's Runs page (w2/m360)",
  },
  "services.navDisk": {
    message: "Диск",
    description:
      "Service-detail nav item (persistent disk page); Render's label is singular",
  },
  "services.diskDescription": {
    message:
      "Подключите SSD, чтобы данные файловой системы сервиса сохранялись между деплоями. Диски тарифицируются по $0.175 за ГБ в месяц.",
    description:
      "Disk tab card description; bex's rate is 30% below Render's $0.25",
  },
  "services.diskEmptyTitle": {
    message: "Диск не подключён",
    description: "Disk tab empty state title",
  },
  "services.diskEmptyBody": {
    message:
      "Между деплоями и перезапусками сохраняются только файлы по пути монтирования диска.",
    description: "Disk tab empty state body",
  },
  "services.diskPaidOnly": {
    message:
      "Для дисков нужен платный тариф вычислений. Перейдите на другой тариф сервиса, чтобы подключить диск.",
    description: "Shown instead of the add button on a free service",
  },
  "services.diskPendingPaidDeploy": {
    message:
      "Этот сервис всё ещё работает на тарифе Free. Выполните деплой сохранённого вычислительного тарифа перед добавлением диска.",
    description:
      "Disk tab explanation when a Free-running service has a saved paid upgrade awaiting deploy (w35/m825)",
  },
  "services.diskPendingFreeDeploy": {
    message:
      "Понижение до тарифа Free сохранено для следующего деплоя. Для дисков нужен платный тариф вычислений.",
    description:
      "Disk tab explanation when a paid-running service has a saved Free downgrade awaiting deploy (w35/m825)",
  },
  "services.diskSingleInstanceOnly": {
    message:
      "Сервисы с постоянным диском могут работать только в одном экземпляре. Уменьшите количество экземпляров до 1 перед добавлением диска.",
    description:
      "Disk tab explanation when a service has more than one instance configured (w35/m825)",
  },
  "services.diskAutoscalingUnsupported": {
    message:
      "Сервисы с постоянным диском не поддерживают автомасштабирование. Отключите автомасштабирование перед добавлением диска.",
    description:
      "Disk tab explanation when a service has autoscaling enabled (w35/m825)",
  },
  "services.diskAddAction": {
    message: "Добавить диск",
    description: "Button that opens and submits the add-disk form",
  },
  "services.createDiskRemove": {
    message: "Убрать диск",
    description:
      "Create form Advanced: drops the drafted disk (Render's 'Remove disk', w4/m652)",
  },
  "services.createEnvGroupsDescription": {
    message:
      "Группы окружения — это наборы переменных окружения и секретных файлов, которые можно использовать в нескольких сервисах.",
    description:
      "Create form Advanced: Linked Environment Groups' description, Render's copy (w4/731)",
  },
  "services.createEnvGroupPlaceholder": {
    message: "Выберите группу окружения…",
    description:
      "Create form Advanced: placeholder of a Linked Environment Groups picker with no group chosen (Render's 'Select an environment group…', w4/731)",
  },
  "services.createEnvGroupRowLabel": {
    message: "Подключённая группа окружения {n}",
    description:
      "Create form Advanced: accessible name of the picker holding the nth linked environment group (w4/731)",
  },
  "services.createEnvGroupAddLabel": {
    message: "Подключить группу окружения",
    description:
      "Create form Advanced: accessible name of the empty picker that links one more environment group (w4/731)",
  },
  "services.diskLoadErrorTitle": {
    message: "Не удалось загрузить диск этого сервиса",
    description: "Disk tab error state title",
  },
  "services.diskWarningsTitle": {
    message: "Обратите внимание:",
    description: "Heading above the five add-disk warnings (Render's wording)",
  },
  "services.diskWarningZeroDowntime": {
    message: "Подключение диска отключает деплои без простоя для сервиса.",
    description: "Add-disk warning 1",
  },
  "services.diskWarningSingleInstance": {
    message:
      "Сервисы с подключённым диском нельзя масштабировать на несколько инстансов.",
    description: "Add-disk warning 2",
  },
  "services.diskWarningOnePerService": {
    message: "К одному сервису можно подключить не более одного диска.",
    description: "Add-disk warning 3",
  },
  "services.diskWarningMountPathOnly": {
    message: "Сохраняются только файлы по пути монтирования диска.",
    description: "Add-disk warning 4",
  },
  "services.diskWarningNoSharing": {
    message: "Другие сервисы не имеют доступа к диску этого сервиса.",
    description: "Add-disk warning 5",
  },
  "services.diskMountPathLabel": {
    message: "Путь монтирования",
    description: "Add-disk form field label",
  },
  "services.diskMountPathHint": {
    message:
      "Абсолютный путь монтирования диска. Между деплоями сохраняются только файлы по этому пути. Не может быть корневым каталогом (/).",
    description: "Add-disk mount path helper text",
  },
  "services.diskMountPathRequired": {
    message: "Введите путь монтирования.",
    description: "Client-side validation: empty mount path",
  },
  "services.diskMountPathAbsolute": {
    message: "Путь монтирования должен быть абсолютным (начинаться с /).",
    description: "Client-side validation: relative mount path",
  },
  "services.diskMountPathTooLong": {
    message: "Путь монтирования должен содержать не более 255 символов.",
    description: "Client-side validation: mount path over bex-api's length cap",
  },
  "services.diskMountPathNotRoot": {
    message:
      "Путь монтирования не может быть корневым каталогом или заканчиваться слэшем.",
    description: "Client-side validation: root or trailing slash",
  },
  "services.diskMountPathReserved": {
    message:
      "Этот путь зарезервирован платформой. Смонтируйте вместо него его подкаталог.",
    description: "Client-side validation: reserved mount path",
  },
  "services.diskMountPathInvalidChars": {
    message:
      "Путь монтирования не может содержать двоеточия (:) или управляющие символы.",
    description:
      "Client-side validation: mount path contains a colon or ASCII control character",
  },
  "services.diskMountPathNotCanonical": {
    message:
      "Путь монтирования должен быть каноническим и не содержать сегментов '//', '.' или '..'.",
    description:
      "Client-side validation: mount path contains duplicate slashes or relative dot segments",
  },
  "services.diskSizeLabel": {
    message: "Размер",
    description: "Add-disk size field label",
  },
  "services.diskSizeHint": {
    message:
      "Размер можно увеличить позже, но нельзя уменьшить. Рекомендуем начать с наименьшего значения, подходящего для вашей задачи.",
    description: "Add-disk size helper text (Render's wording)",
  },
  "services.diskSizeRange": {
    message: "Укажите целое число ГБ от {min} до {max}.",
    description:
      "Create form: the disk size is not a whole number in bex-api's range",
  },
  "services.diskSizeAboveMax": {
    message: "Для размера больше 1 ТБ {support}.",
    description:
      "Disk size above Render's 1 TB cap, on the create form and the Disk page (Render's words); {support} links bex's support contact (w2/m1124)",
  },
  "services.diskSizeChip": {
    message: "{size} ГБ",
    description: "Size quick-select chip and size display",
  },
  "services.diskAddSuccess": {
    message: "Диск подключён. Сервис разворачивается заново.",
    description: "Toast after a disk is attached",
  },
  "services.diskGrowLabel": {
    message: "Увеличить размер (ГБ)",
    description: "Grow control label on an attached disk",
  },
  "services.diskGrowAction": {
    message: "Увеличить размер",
    description: "Grow button",
  },
  "services.diskGrowHint": {
    message:
      "Увеличение размера не вызывает простоя, а добавленное место становится доступно в течение нескольких секунд. Уменьшить диск нельзя.",
    description: "Grow helper text in Render's wording",
  },
  "services.diskResizeSuccess": {
    message: "Размер диска увеличен.",
    description: "Toast after a successful grow",
  },
  "services.diskDeleteAction": {
    message: "Удалить диск",
    description: "Destructive action on an attached disk",
  },
  "services.diskDeleteTitle": {
    message: "Удалить этот диск?",
    description: "Delete confirmation title",
  },
  "services.diskDeleteWarning": {
    message:
      "Все данные на диске будут потеряны, а сервис сразу потеряет к нему доступ. Его снимки тоже будут удалены. Это действие нельзя отменить.",
    description: "Delete confirmation body",
  },
  "services.diskDeleteConfirm": {
    message: "Удалить диск",
    description: "Delete confirmation action",
  },
  "services.diskDeleteSuccess": {
    message: "Диск удалён.",
    description: "Toast after a disk is deleted",
  },
  "services.diskSnapshotsTitle": {
    message: "Снимки",
    description: "Snapshots card title",
  },
  "services.diskSnapshotsDescription": {
    message:
      "Восстановите диск до ранее сохранённого состояния. bex создаёт снимок каждого диска раз в 24 часа. Снимки доступны в течение семи дней после создания. {dataLoss}",
    description:
      "Snapshots card description; {dataLoss} is rendered bold as diskSnapshotsDataLossWarning (w35/m827)",
  },
  "services.diskSnapshotsDataLossWarning": {
    message:
      "Все изменения на диске, произошедшие после выбранного снимка, будут потеряны!",
    description:
      "Bold post-snapshot data-loss warning inside the Snapshots card description, Render's wording (w35/m827)",
  },
  "services.diskSnapshotsCadenceNotice": {
    message: "Снимки диска создаются каждые 24 часа.",
    description:
      "Info banner inside the Snapshots card stating the automatic snapshot cadence, Render's wording (w35/m827)",
  },
  "services.diskSnapshotsNotConfiguredTitle": {
    message: "Снимки не настроены",
    description:
      "Snapshots card heading when the deployment has no snapshot object store configured (not a failure).",
  },
  "services.diskSnapshotsNotConfiguredBody": {
    message:
      "В этой установке bex не настроено объектное хранилище для снимков дисков, поэтому снимки не создаются. Ваши данные не затронуты — попросите оператора включить снимки.",
    description:
      "Explains that snapshots are unconfigured rather than broken, and that an operator enables them.",
  },
  "services.diskSnapshotsEmptyTitle": {
    message: "Снимков пока нет",
    description: "Snapshots empty state title",
  },
  "services.diskSnapshotsEmptyBody": {
    message: "Первый снимок будет создан при следующем ночном запуске.",
    description: "Snapshots empty state body",
  },
  "services.diskSnapshotsFailedTitle": {
    message: "Не удалось создать последний снимок",
    description: "A disk's most recent nightly snapshot attempt failed",
  },
  "services.diskSnapshotsFailedReadBody": {
    message:
      "Часть этого диска не удалось прочитать, поэтому снимок не создан и последние изменения не защищены резервной копией. Существующие снимки не затронуты. Если ошибка повторится, {support}.",
    description: "Failed snapshot: the volume could not be read",
  },
  "services.diskSnapshotsFailedUploadBody": {
    message:
      "Не удалось сохранить снимок в хранилище, поэтому последние изменения не защищены резервной копией. Существующие снимки не затронуты; при следующем ночном запуске будет новая попытка.",
    description: "Failed snapshot: the object store did not accept it",
  },
  "services.diskSnapshotsFailedConfigBody": {
    message:
      "Задача создания снимка не смогла корректно запуститься, поэтому последние изменения не защищены резервной копией. Существующие снимки не затронуты. {support}.",
    description: "Failed snapshot: the job was misconfigured",
  },
  "services.diskSnapshotsFailedOtherBody": {
    message:
      "Последняя попытка создать снимок не удалась, поэтому последние изменения не защищены резервной копией. Существующие снимки не затронуты. Если ошибка повторится, {support}.",
    description: "Failed snapshot: an unrecognized stage",
  },
  "services.diskSnapshotsOverdueTitle": {
    message: "Нет свежего снимка",
    description: "A disk's nightly snapshot did not arrive when expected",
  },
  "services.diskSnapshotsOverdueBody": {
    message:
      "Ночной снимок, ожидавшийся к {dueBy}, не создан, поэтому последние изменения этого диска не защищены резервной копией. Существующие снимки не затронуты. Если проблема не исчезнет, {support}.",
    description:
      "Explains an overdue nightly snapshot; {dueBy} is a local date/time",
  },
  "services.diskSnapshotsNotRunningTitle": {
    message: "Снимки не создаются",
    description:
      "The platform could not schedule this disk's nightly snapshots",
  },
  "services.diskSnapshotsNotRunningBody": {
    message:
      "bex не удалось запланировать ночные снимки этого диска, поэтому новые изменения не защищены резервной копией. Существующие снимки не затронуты. {support}.",
    description:
      "Explains that nightly snapshots cannot be scheduled and whom to contact",
  },
  "services.diskSnapshotsUnavailableTitle": {
    message: "Снимки недоступны",
    description: "Snapshots error state title",
  },
  "services.diskRestoreDatabaseWarning": {
    message:
      "Не восстанавливайте диск, чтобы вернуть базу данных, которая на нём работает, — подмена файлов под работающей базой может её повредить. Используйте резервное копирование и восстановление самой базы данных.",
    description:
      "Render's database-recovery warning, carried verbatim in meaning",
  },
  "services.diskRestoreAction": {
    message: "Восстановить",
    description: "Restore button on a snapshot row",
  },
  "services.diskRestoreTitle": {
    message: "Восстановить из этого снимка?",
    description: "Restore confirmation title",
  },
  "services.diskRestoreWarning": {
    message:
      "Сервис остановится, диск будет заменён этим снимком, и сервис перезапустится. {dataLoss} Это действие нельзя отменить.",
    description:
      "Restore confirmation body; {dataLoss} is rendered bold as diskRestoreDataLossClause (w35/m827)",
  },
  "services.diskRestoreDataLossClause": {
    message: "Всё, что записано после снимка, будет потеряно.",
    description:
      "Bold post-snapshot data-loss sentence inside the restore confirmation dialog (w35/m827)",
  },
  "services.diskRestoreConfirm": {
    message: "Восстановить диск",
    description: "Restore confirmation action",
  },
  "services.diskUnsupportedType": {
    message:
      "Для постоянных дисков нужен долгоживущий инстанс, к которому их можно примонтировать, поэтому они доступны для Web Service, Private Service и Background Worker.",
    description:
      "Empty-state body on the Disk tab for a service type that cannot have a disk.",
  },
  "services.diskSudoPrompt": {
    message: "Чтобы продолжить, введите {phrase}",
    description:
      "Label above the typed-confirmation input for an irreversible disk action.",
  },
  "services.diskConfigTitle": {
    message: "Конфигурация диска",
    description:
      "Heading of the card holding the disk's mount path and size settings.",
  },
  "services.diskConfigDescription": {
    message: "Настройте путь монтирования и размер этого диска.",
    description: "Subtitle of the disk configuration card.",
  },
  "services.diskSizeUnit": {
    message: "ГБ",
    description: "Unit suffix shown beside the disk size input.",
  },
  "services.diskEditAction": {
    message: "Изменить",
    description: "Button that unlocks the disk size field for editing.",
  },
  "services.diskDeleteCardTitle": {
    message: "Удалить диск",
    description:
      "Heading of the delete-disk card. Distinct from diskDeleteTitle, which is the confirmation dialog's question.",
  },
  "services.diskDeleteCardDescription": {
    message:
      "Диск будет отключён от этого сервиса, а все данные на нём будут удалены без возможности восстановления.",
    description: "Subtitle of the delete-disk card, stating what is lost.",
  },
  "services.diskRestoreStarted": {
    message: "Диск восстанавливается. Сервис остановлен до завершения.",
    description: "Toast after a restore is requested",
  },
  "services.diskRestorePendingTitle": {
    message: "Восстановление снимка ожидает запуска",
    description:
      "Status alert title while a disk snapshot restore is queued or stopping the service",
  },
  "services.diskRestoreRunningTitle": {
    message: "Идёт восстановление снимка",
    description:
      "Status alert title while a disk snapshot restore Job is actively writing the volume",
  },
  "services.diskRestoreActiveBody": {
    message:
      "Сервис остановлен на время восстановления снимка. Новое восстановление нельзя запустить до завершения текущего.",
    description:
      "Status alert body while a disk snapshot restore is pending or running",
  },
  "services.diskRestoreFailedTitle": {
    message: "Не удалось восстановить снимок",
    description: "Status alert title when a disk snapshot restore failed",
  },
  "services.diskRestoreFailedBody": {
    message:
      "Сервис удерживается на 0 репликах, чтобы защитить диск от неполных данных. Повторите восстановление снимка ниже или удалите диск для восстановления.",
    description:
      "Status alert body explaining 0-replica hold and recovery actions after a failed disk restore",
  },
  "services.diskRestoreSucceededTitle": {
    message: "Восстановление снимка завершено",
    description:
      "Status alert title after the latest disk snapshot restore succeeded",
  },
  "services.diskRestoreSucceededBody": {
    message: "Последнее восстановление снимка завершилось {completedAt}.",
    description:
      "Status alert body with completion timestamp after a disk snapshot restore succeeded",
  },
  "services.diskRestoreSucceededBodyNoTime": {
    message: "Последнее восстановление снимка завершилось.",
    description:
      "Status alert body without timestamp after a disk snapshot restore succeeded",
  },
  "services.navShell": {
    message: "Shell",
    description: "Service-detail nav item (running-instance SSH page)",
  },
  "services.navCompute": {
    message: "Вычисления",
    description:
      "Service sidebar link to the Compute page: the compute plan, manual scaling and autoscaling, as on Render (w6/m483)",
  },
  "services.eventsCount_one": {
    message: "{count} событие",
    description:
      "Accessible label for the number of visible service events (singular)",
  },
  "services.eventsCount_few": {
    message: "{count} события",
    description:
      "Accessible label for the number of visible service events (plural)",
  },
  "services.eventsCount_many": {
    message: "{count} событий",
    description:
      "Accessible label for the number of visible service events (plural)",
  },
  "services.eventsCount_other": {
    message: "{count} события",
    description:
      "Accessible label for the number of visible service events (plural)",
  },
  "services.eventsCountAtLeast_one": {
    message: "{count}+ событие",
    description:
      "Accessible label for the event count badge while older events remain unread (singular)",
  },
  "services.eventsCountAtLeast_few": {
    message: "{count}+ события",
    description:
      "Accessible label for the event count badge while older events remain unread (plural)",
  },
  "services.eventsCountAtLeast_many": {
    message: "{count}+ событий",
    description:
      "Accessible label for the event count badge while older events remain unread (plural)",
  },
  "services.eventsCountAtLeast_other": {
    message: "{count}+ события",
    description:
      "Accessible label for the event count badge while older events remain unread (plural)",
  },
  "services.eventsEmptyTitle": {
    message: "Событий пока нет",
    description: "Events tab empty-state title",
  },
  "services.eventsEmpty": {
    message: "Здесь появятся деплои и изменения сервиса.",
    description: "Events tab empty-state description",
  },
  "services.eventsErrorTitle": {
    message: "События недоступны",
    description: "Events tab query-error title",
  },
  "services.eventsErrorDescription": {
    message: "Не удалось загрузить события этого сервиса.",
    description: "Events tab query-error description",
  },
  "services.eventsRetry": {
    message: "Повторить",
    description: "Events tab query-error retry button",
  },
  "services.eventsLoadOlder": {
    message: "Загрузить более старые события",
    description: "Button that loads the next page or earlier event window",
  },
  "services.eventsLoadingOlder": {
    message: "Загрузка более старых событий…",
    description: "Busy label while an older service-event page is loading",
  },
  "services.eventsHistoryEnd": {
    message: "Вы дошли до начала истории этого сервиса.",
    description: "Terminal label after all retained service events are loaded",
  },
  "services.eventsFilter": {
    message: "Фильтр событий",
    description: "Button opening the service event-type filter",
  },
  "services.eventsFilterSelected": {
    message: "Типы событий: {count}",
    description: "Event filter button with selected-type count",
  },
  "services.eventsFilterSearch": {
    message: "Поиск типов событий",
    description: "Search input for service event types",
  },
  "services.eventsFilterShowAll": {
    message: "Показать все события",
    description:
      "Events tab: button in the filtered-to-nothing state that shows every event type again",
  },
  "services.eventsShownOf": {
    message: "Показано {shown} из {total}",
    description:
      "Events tab: count over the feed while a filter hides some rows; {total} is the loaded count, '20+' while older events remain",
  },
  "services.eventsFilterAll": {
    message: "Все события",
    description: "Master service event filter option",
  },
  "services.eventsFilterNoMatches": {
    message: "Нет типов событий, соответствующих вашему запросу.",
    description: "Empty search result in the event filter",
  },
  "services.eventsFilterEmptyTitle": {
    message: "Нет подходящих событий",
    description: "Title when loaded history has no selected event types",
  },
  "services.eventsFilterEmpty": {
    message:
      "Выберите больше типов событий или загрузите более старую историю.",
    description: "Body when loaded history has no selected event types",
  },
  "services.eventsFilterNoneTitle": {
    message: "Не выбран ни один тип событий",
    description:
      "Events tab: title when the filter has every event type deselected",
  },
  "services.eventsFilterNone": {
    message: "Выберите хотя бы один тип, чтобы увидеть события.",
    description:
      "Events tab: body when the filter has every event type deselected",
  },
  "services.eventsFilterGroup.deploy": {
    message: "Деплой",
    description: "Deploy event filter group",
  },
  "services.eventsFilterGroup.serviceStatus": {
    message: "Статус сервиса",
    description: "Service-status event filter group",
  },
  "services.eventsFilterGroup.scaling": {
    message: "Масштабирование",
    description: "Scaling event filter group",
  },
  "services.eventsFilterGroup.maintenanceMode": {
    message: "Режим обслуживания",
    description: "Maintenance-mode event filter group",
  },
  "services.eventsFilterGroup.edgeCache": {
    message: "Edge-кеш",
    description: "Edge-cache event filter group",
  },
  "services.eventsFilterGroup.configuration": {
    message: "Конфигурация",
    description: "bex configuration event filter group",
  },
  "services.eventsFilterGroup.other": {
    message: "Другое",
    description:
      "Event filter group holding types the API returned that the dashboard catalog does not know yet",
  },
  "services.eventsActor": {
    message: "— {actor}",
    description: "Actor attribution shown on a service event",
  },
  "services.eventsActorYou": {
    message: "— вами",
    description:
      'Actor attribution shown on a service event when the viewer acted (Render\'s "Suspended by you", w3-routine/246); another member reads services.eventsActor',
  },
  "services.eventsDeployReference": {
    message: "Деплой {id}",
    description: "Deploy identifier shown on a deploy activity row",
  },
  "services.eventsTriggerRollback": {
    message: "Откат",
    description: "Deploy event trigger: rollback",
  },
  "services.eventsTriggerApi": {
    message: "Запущено через {client}",
    description:
      "Deploy event trigger (w1/260): opened with an API key or token by no known person ({client} is the client's User-Agent as sent, or API: keep it literal)",
  },
  "services.eventsTriggerApiBy": {
    message: "Запущено пользователем {user} через {client}",
    description:
      "Deploy event trigger (w1/260): another person's deploy with an API key or token ({user} is their email, {client} stays literal)",
  },
  "services.eventsTriggerApiByYou": {
    message: "Запущено вами через {client}",
    description:
      "Deploy event trigger (w1/260): the viewer's own deploy with an API key or token ({client} stays literal)",
  },
  "services.eventsTriggerManual": {
    message: "Запущено вручную из панели управления",
    description: "Cause of a manual Dashboard deployment",
  },
  "services.eventsTriggerManualByYou": {
    message: "Вы запустили вручную из панели управления",
    description: "Cause of the viewer's manual Dashboard deployment",
  },
  "services.eventsTriggerManualBy": {
    message: "Запущено вручную пользователем {user} из панели управления",
    description: "Cause of a manual Dashboard deployment by {user}",
  },
  "services.eventsTriggerEnvUpdated": {
    message: "Окружение обновлено",
    description: "Cause of a deployment from an environment change",
  },
  "services.eventsTriggerEnvUpdatedByYou": {
    message: "Вы обновили окружение",
    description: "Cause of a deployment from the viewer's environment change",
  },
  "services.eventsTriggerEnvUpdatedBy": {
    message: "Окружение обновлено пользователем {user}",
    description: "Cause of a deployment from an environment change by {user}",
  },
  "services.eventsTriggerProperty": {
    message: "Обновлён параметр «{property}»",
    description: "The {property} setting that triggered deployment",
  },
  "services.eventsTriggerPropertyByYou": {
    message: "Вы обновили параметр «{property}»",
    description: "The {property} the viewer changed",
  },
  "services.eventsTriggerPropertyBy": {
    message: "Параметр «{property}» обновлён пользователем {user}",
    description: "The {property} that {user} changed",
  },
  "services.eventsTriggerRollbackTo": {
    message: "Откат к {target}",
    description: "The rollback destination, where {target} is a deploy ID",
  },
  "services.eventsTriggerRollbackToByYou": {
    message: "Вы выполнили откат к {target}",
    description: "The viewer's rollback to deploy {target}",
  },
  "services.eventsTriggerRollbackToBy": {
    message: "Откат к {target} выполнен пользователем {user}",
    description: "The rollback to deploy {target} by {user}",
  },
  "services.eventsTriggerNewCommit": {
    message: "Автодеплой нового коммита",
    description: "Cause of an automatic deployment from a commit",
  },
  "services.eventsTriggerNewBuild": {
    message: "Автодеплой новой сборки",
    description: "Cause of an automatic deployment using a linked build",
  },
  "services.eventsTriggerDeployHook": {
    message: "Запущено через Deploy Hook",
    description: "Cause of a deployment from a Deploy Hook",
  },
  "services.eventsTriggerClearCache": {
    message: "Кэш сборки очищен",
    description:
      "Independent notice that the deployment cleared its build cache",
  },
  "services.eventsTriggerDeployedByRender": {
    message: "Платформа регулярно выполняет обслуживание без простоя.",
    description: "Cause of a platform maintenance deployment",
  },
  "services.eventsTypeFirstDeployStarted": {
    message: "Первый деплой запущен",
    description: "Event title when the first deploy starts",
  },
  "services.eventsTypeFirstBuildStarted": {
    message: "Первая сборка запущена",
    description: "Event title when the first build starts",
  },
  "services.eventsTypeFirstBuildBlocked": {
    message: "Первая сборка заблокирована",
    description: "Event title when the first build is blocked",
  },
  "services.eventsTypeDeployStarted": {
    message: "Деплой начат",
    description: "Service activity type: deploy started",
  },
  "services.eventsTypeDeployFinished": {
    message: "Деплой завершён",
    description: "Service activity type: deploy finished",
  },
  "services.eventsTypeZeroDowntimeRedeployStarted": {
    message: "Начат повторный деплой без простоя",
    description:
      "Service activity type: a Bex-initiated zero-downtime deploy started for a service",
  },
  "services.eventsTypeZeroDowntimeRedeployEnded": {
    message: "Завершён повторный деплой без простоя",
    description:
      "Service activity type: a Bex-initiated zero-downtime deploy completed for a service",
  },
  "services.eventsRedeployTrigger.node_replacement": {
    message: "Узел заменён",
    description:
      "zero_downtime_redeploy_started trigger: drain-guard rolled the service off a node being replaced",
  },
  "services.eventsRedeployTrigger.node_consolidation": {
    message: "Узел удалён автомасштабированием",
    description:
      "zero_downtime_redeploy_started trigger: drain-guard rolled the service off a node marked for Cluster Autoscaler scale-down",
  },
  "services.eventsTypePipelineMinutesExhausted": {
    message: "Минуты пайплайна исчерпаны",
    description:
      "Service activity type: a build refused because the workspace used its pipeline minutes",
  },
  "services.eventsTypeEdgeCacheEnabled": {
    message: "Edge-кеш включён",
    description: "Service activity type: edge caching turned on",
  },
  "services.eventsTypeEdgeCacheDisabled": {
    message: "Edge-кеш отключён",
    description: "Service activity type: edge caching turned off",
  },
  "services.eventsTypeEdgeCachePurged": {
    message: "Edge-кеш очищен",
    description: "Service activity type: edge cache purged",
  },
  "services.eventsTypeImagePullFailed": {
    message: "Не удалось загрузить образ",
    description: "Service activity type: image pull failed",
  },
  "services.eventsTypeArtifactFetchFailed": {
    message: "Не удалось получить артефакт",
    description:
      "Service activity type: a build published by a build source could not be fetched",
  },
  "services.eventsTypeArtifactSourceChanged": {
    message: "Источник сборки изменён",
    description:
      "Service activity type: the service's linked build source changed",
  },
  "services.eventsArtifactSourceChanged": {
    message: "Источник сборки {from} → {to}",
    description:
      "Detail line on artifact_source_changed when switching between two build sources",
  },
  "services.eventsArtifactSourceLinked": {
    message: "Привязан источник сборки {to}",
    description:
      "Detail line on artifact_source_changed when newly linked to a build source",
  },
  "services.eventsArtifactSourceUnlinked": {
    message: "Отвязан источник сборки {from}",
    description:
      "Detail line on artifact_source_changed when detached from a build source",
  },
  "services.eventsBuildReference": {
    message: "Сборка {id}",
    description:
      "Build identifier shown on an artifact_fetch_failed activity row",
  },
  "services.eventsTypeSuspended": {
    message: "Приостановлен",
    description: "Service activity type: service suspended",
  },
  "services.eventsTypeResumed": {
    message: "Возобновлён",
    description: "Service activity type: service resumed",
  },
  "services.eventsTypeRestarted": {
    message: "Сервер перезапущен",
    description: "Service activity type: service restarted",
  },
  "services.eventsTypeInstanceFailed": {
    message: "Сбой инстанса",
    description: "Service activity type: running instance became unhealthy",
  },
  "services.eventsTypeDiskUsageHigh": {
    message: "Высокое использование диска",
    description:
      "Service activity type: a service disk is over 80% full (service_disk_usage_high)",
  },
  "services.eventsTypeDiskUsageRecovered": {
    message: "Использование диска пришло в норму",
    description:
      "Service activity type: a service disk dropped back below 80% (service_disk_usage_recovered)",
  },
  "services.eventsDiskUsage": {
    message:
      "Диск {disk} в {mountPath}: использовано {usage}% (порог {threshold}%)",
    description: "Disk usage event detail line",
  },
  "services.eventsTypeHardwareFailure": {
    message: "Аппаратный сбой",
    description:
      "Service activity type: an instance was lost with the machine it ran on",
  },
  "services.eventsTypeServiceSuspended": {
    message: "Сервис приостановлен",
    description: "Service activity type: suspension converged",
  },
  "services.eventsTypeServiceResumed": {
    message: "Сервис возобновлён",
    description: "Service activity type: resume converged",
  },
  "services.eventsTypeServiceHibernated": {
    message: "Сервис уснул",
    description:
      "Service activity type: free-tier idle auto-hibernation — deliberately worded apart from a user-driven suspension",
  },
  "services.eventsTypeServiceWoken": {
    message: "Сервис проснулся",
    description:
      "Service activity type: a sleeping free-tier service woke on an incoming request",
  },
  "services.eventsTypeServiceRecovered": {
    message: "Сервис восстановлен",
    description: "Service activity type: unhealthy service recovered",
  },
  "services.eventsTypePlanChanged": {
    message: "Тип инстанса изменён",
    description: "Service activity type: plan changed",
  },
  "services.eventsTypeInstanceCountChanged": {
    message: "Число инстансов изменено",
    description: "Service activity type: manual scale",
  },
  "services.eventsTypeAutoscalingChanged": {
    message: "Конфигурация автомасштабирования изменена",
    description: "Service activity type: autoscaling configuration changed",
  },
  "services.eventsTypeAutoscalingStarted": {
    message: "Автомасштабирование началось",
    description: "Service activity type: autoscaler began a replica change",
  },
  "services.eventsTypeAutoscalingEnded": {
    message: "Автомасштабирование завершено",
    description: "Service activity type: autoscaler replica change converged",
  },
  "services.eventsTypeBranchChanged": {
    message: "Ветка изменена",
    description: "Service activity type: tracked Git branch changed",
  },
  "services.eventsTypeCommitIgnored": {
    message: "Коммит проигнорирован",
    description: "Service activity type: matching Git push did not deploy",
  },
  "services.eventsTypeJobStarted": {
    message: "Задача запущена",
    description: "Service activity type: one-off job started",
  },
  "services.eventsTypeJobCanceled": {
    message: "Задача отменена",
    description: "Service activity type: one-off job canceled",
  },
  "services.eventsTypeJobRunEnded": {
    message: "Задача завершена",
    description: "Service activity type: one-off job finished",
  },
  "services.eventsTypeBuildStarted": {
    message: "Сборка начата",
    description: "Service activity type: image build started",
  },
  "services.eventsTypeBuildEnded": {
    message: "Сборка завершена",
    description: "Service activity type: image build finished",
  },
  "services.eventsTypePreDeployStarted": {
    message: "Команда перед деплоем запущена",
    description: "Service activity type: pre-deploy command started",
  },
  "services.eventsTypePreDeployEnded": {
    message: "Команда перед деплоем завершена",
    description: "Service activity type: pre-deploy command finished",
  },
  "services.eventsTypeInitialDeployHookStarted": {
    message: "Хук первого деплоя запущен",
    description: "Service activity type: initial deploy hook started",
  },
  "services.eventsTypeInitialDeployHookEnded": {
    message: "Хук первого деплоя завершён",
    description: "Service activity type: initial deploy hook finished",
  },
  "services.eventsTypeBranchDeleted": {
    message: "Ветка удалена",
    description: "Service activity type: tracked Git branch deleted",
  },
  "services.eventsTypeMaintenanceModeChanged": {
    message: "Конфигурация режима обслуживания изменена",
    description: "Service activity type: maintenance mode setting changed",
  },
  "services.eventsTypeMaintenanceModeUriUpdated": {
    message: "URI режима обслуживания обновлён",
    description: "Service activity type: maintenance mode URI changed",
  },
  "services.eventsInstanceReference": {
    message: "Инстанс {id}",
    description: "Instance identifier shown on a service event",
  },
  "services.eventsReplicaChange": {
    message: "Инстансы {from} → {to}",
    description:
      "Instance count from/to summary: an autoscaling start/end's replicas or an instance_count_changed event's counts",
  },
  "services.eventsAutoscalingChange": {
    message: "Автомасштабирование {from} → {to}",
    description:
      "autoscaling_config_changed detail line; from/to are services.eventsAutoscalingOff or services.eventsAutoscalingRange (w4/568)",
  },
  "services.eventsAutoscalingOff": {
    message: "Выкл.",
    description: "One side of an autoscaling change: autoscaling off (w4/568)",
  },
  "services.eventsAutoscalingRange": {
    message: "{min}–{max} инстансов",
    description:
      "One side of an autoscaling change: its minimum–maximum instances (w4/568)",
  },
  "services.eventsAutoscalingRangeCPU": {
    message: "{min}–{max} инстансов, CPU {cpu}%",
    description:
      "One side of an autoscaling change: its instance range and CPU target (w4/m335)",
  },
  "services.eventsAutoscalingRangeMemory": {
    message: "{min}–{max} инстансов, память {memory}%",
    description:
      "One side of an autoscaling change: its instance range and memory target (w4/m335)",
  },
  "services.eventsAutoscalingRangeCPUMemory": {
    message: "{min}–{max} инстансов, CPU {cpu}%, память {memory}%",
    description:
      "One side of an autoscaling change: its instance range and both targets (w4/m335)",
  },
  "services.eventsPlanChange": {
    message: "Тариф вычислений {from} → {to}",
    description:
      "plan_changed detail line, by the compute plans' names (w4/568, w6/m483)",
  },
  "services.eventsBranchChange": {
    message: "Ветка {from} → {to}",
    description: "Tracked branch from/to summary",
  },
  "services.eventsAutoDeployDisabledReason.setting_change": {
    message: "Отключено в настройках",
    description:
      "auto_deploy_disabled reason: the auto-deploy setting was turned off (w4/m431)",
  },
  "services.eventsAutoDeployDisabledReason.rollback": {
    message: "Отключено откатом, чтобы последующие пуши его не заменили",
    description:
      "auto_deploy_disabled reason: a dashboard rollback turned auto-deploy off (w4/m431)",
  },
  "services.eventsAutoDeployDisabledReason.manual_deploy": {
    message:
      "Отключено деплоем конкретного коммита, чтобы последующие пуши его не заменили",
    description:
      "auto_deploy_disabled reason: a deploy of a specific commit from the dashboard or a deploy hook turned auto-deploy off (w4/m431)",
  },
  "services.eventsBranchDeleted": {
    message: "Ветка {branch} удалена — автодеплой отключён",
    description: "Deleted tracked branch summary",
  },
  "services.eventsStatus.succeeded": {
    message: "Успешно",
    description: "Lifecycle-step outcome badge: succeeded",
  },
  "services.eventsStatus.failed": {
    message: "Сбой",
    description: "Lifecycle-step outcome badge: failed",
  },
  "services.eventsStatus.canceled": {
    message: "Отменено",
    description: "Lifecycle-step outcome badge: canceled",
  },
  "services.eventsReason.superseded": {
    message: "Этот деплой заменён более новым.",
    description:
      "Deploy/build ended reason: a newer deploy superseded this one",
  },
  "services.eventsReason.image_pull_backoff": {
    message: "Среде выполнения не удалось загрузить указанный образ.",
    description: "Bounded public image-pull failure reason",
  },
  "services.eventsReason.readiness_failed": {
    message: "Запущенный инстанс не прошёл проверку работоспособности.",
    description:
      "Bounded public readiness failure reason; names the health check, as Settings and REST do (w4/m327)",
  },
  "services.eventsReason.root_directory": {
    message:
      "Ни один изменённый файл не относится к корневому каталогу сервиса.",
    description: "Commit ignored because of root-directory scoping",
  },
  "services.eventsReason.build_filter": {
    message: "Изменённые файлы не прошли фильтры сборки сервиса.",
    description: "Commit ignored because of build filters",
  },
  "services.eventsReason.skip_phrase": {
    message: "Сообщение коммита запрашивает пропустить этот деплой.",
    description: "Commit ignored because of a Render skip phrase",
  },
  "services.eventsReason.non_zero_exit": {
    message: "Запуск завершился со статусом {exitCode}.",
    description:
      "Cron run failure reason: the container exited non-zero (w4/m114)",
  },
  "services.eventsReason.oom_killed": {
    message: "Запуску не хватило памяти, и он был остановлен.",
    description:
      "Cron run failure reason: the container was OOM-killed (w4/m114)",
  },
  "services.eventsReason.instance.non_zero_exit": {
    message:
      "Процесс инстанса завершился со статусом {exitCode} и был перезапущен.",
    description:
      "Instance failed reason for a running service: its process crashed (w8/m158)",
  },
  "services.eventsReason.instance.oom_killed": {
    message:
      "Инстансу не хватило памяти (лимит {memory}), и он был перезапущен.",
    description:
      "Instance failed reason for a running service: killed at its plan's memory limit (w8/m158)",
  },
  "services.eventsReason.instance.readiness_failed_result": {
    message:
      "Запущенный инстанс не прошёл проверку работоспособности: {result}.",
    description:
      'Instance failed reason for a running service whose health check failed, naming what the check got back (w6/m634); {result} is Render\'s English message ("HTTP health check failed with status code 503"), shown verbatim in every language as Render shows it',
  },
  "services.eventsReason.instance.oom_killed_no_limit": {
    message: "Инстансу не хватило памяти, и он был перезапущен.",
    description:
      "Instance failed reason for a running service: killed for memory, limit unknown (w8/m158)",
  },
  "services.eventsReason.build.oom_killed": {
    message: "Сборке не хватило памяти (лимит {memory}).",
    description:
      "Build ended reason: the build ran out of its memory limit, {memory} (w33/m590)",
  },
  "services.eventsReason.build.oom_killed_no_limit": {
    message: "Сборке не хватило памяти.",
    description:
      "Build ended reason: the build ran out of memory, limit unknown (w33/m590)",
  },
  "services.eventsReason.instance.evicted": {
    message: "Инстанс был вытеснен и заменён.",
    description:
      "Instance failed reason for a running service: the kubelet evicted the instance and a replacement started, no reason recorded (w10/m780)",
  },
  "services.eventsReason.instance.evicted_reason": {
    message: "Инстанс был вытеснен и заменён. {result}",
    description:
      'Instance failed reason for a running service the kubelet evicted, naming why (w10/m780); {result} is Render\'s English evictionReason ("Size of ephemeral filesystem exceeded the limit of 1GB."), shown verbatim in every language as Render shows it',
  },
  "services.eventsReason.early_exit": {
    message:
      "Процесс инстанса завершился и был перезапущен. Сервис должен работать постоянно.",
    description:
      "Instance failed reason for a running service: its process ended with status 0 (w8/m158)",
  },
  "services.eventsReason.health_check_restart": {
    message:
      "Инстанс раз за разом не проходил проверку работоспособности и был перезапущен.",
    description:
      "Instance failed reason for a running service: the platform restarted an instance that had been serving because its health check kept failing (w5/m816)",
  },
  "services.eventsReason.instance.health_check_restart_result": {
    message:
      "Инстанс раз за разом не проходил проверку работоспособности и был перезапущен. Последний результат: {result}.",
    description:
      'Instance failed reason for a running service restarted for its failing health check, naming what the check last got back (w5/m816); {result} is Render\'s English message ("HTTP health check failed with status code 500"), shown verbatim in every language as Render shows it',
  },
  "services.eventsReason.instance.health_check_restart_137": {
    message:
      "Код выхода 137 (SIGKILL): инстанс не завершился корректно при перезапуске из-за повторяющихся сбоев проверки работоспособности.",
    description:
      "How an instance restarted for its failing health check answered the restart when it exited with 137 (w5/m816): Render's own reading of exit code 137 on render.com/docs/troubleshooting-deploys",
  },
  "services.eventsReason.instance.health_check_restart_exit": {
    message: "При перезапуске его процесс завершился с кодом {exitCode}.",
    description:
      "How an instance restarted for its failing health check answered the restart when it exited with a status other than 0 or 137 (w5/m816)",
  },
  "services.eventsReason.evicted": {
    message: "Запуск был вытеснен с узла до завершения.",
    description: "Cron run failure reason: the run's pod was evicted (w4/m114)",
  },
  "services.eventsReason.timed_out": {
    message: "Запуск достиг 12-часового лимита и был остановлен.",
    description:
      "Cron run failure reason: the run exceeded its deadline (w4/m114)",
  },
  "services.eventsReason.retries_exhausted": {
    message: "Ошибка при каждой повторной попытке.",
    description: "Backup failure reason: all retry attempts failed (w37/m1114)",
  },
  "services.eventsReason.job.non_zero_exit": {
    message: "Задача завершилась со статусом {exitCode}.",
    description:
      "One-off job failure reason: the container exited non-zero (w38/m1052)",
  },
  "services.eventsReason.job.oom_killed": {
    message:
      "Задаче не хватило памяти (лимит {memory}), и она была остановлена.",
    description:
      "One-off job failure reason: killed at its container memory limit, {memory} (w38/m1052)",
  },
  "services.eventsReason.job.oom_killed_no_limit": {
    message: "Задаче не хватило памяти, и она была остановлена.",
    description:
      "One-off job failure reason: killed for memory, limit unknown (w38/m1052)",
  },
  "services.eventsReason.job.evicted": {
    message: "Задача была вытеснена с узла до завершения.",
    description:
      "One-off job failure reason: the job's pod was evicted, no reason recorded (w38/m1052)",
  },
  "services.eventsReason.job.evicted_reason": {
    message: "Задача была вытеснена с узла до завершения. {result}",
    description:
      "One-off job failure reason: the job's pod was evicted, naming why (w38/m1052); {result} is Render's English evictionReason (\"Size of ephemeral filesystem exceeded the limit of 1GB.\"), shown verbatim in every language as Render shows it",
  },
  "services.eventsReason.job.timed_out": {
    message: "Задача достигла 30-дневного лимита и была остановлена.",
    description:
      "One-off job failure reason: the job exceeded Render's 30-day deadline (w38/m1052)",
  },
  "services.eventsTypeCronRunStarted": {
    message: "Запуск Cron начат",
    description: "Service activity type: cron run started",
  },
  "services.eventsTypeCronRunFinished": {
    message: "Запуск Cron завершён",
    description: "Service activity type: cron run finished",
  },
  "services.eventsTypeEnvVarsChanged": {
    message: "Переменные окружения изменены",
    description: "Service activity type: environment variables changed",
  },
  "services.eventsTypeEnvironmentChanged": {
    message: "Конфигурация окружения изменена",
    description:
      "Service activity type: environment variables and secret files changed",
  },
  "services.eventsTypeServiceMoved": {
    message: "Сервис перемещён",
    description:
      "Service activity type: the service was reassigned between projects or environments (service_moved) — distinct from the env-var fact above",
  },
  "services.eventsProjectChange": {
    message: "Проект {from} → {to}",
    description:
      "service_moved detail line: previous and new project name (its id once it no longer exists), or the placement-none placeholder (w4/561)",
  },
  "services.eventsEnvironmentChange": {
    message: "Окружение {from} → {to}",
    description:
      "service_moved detail line: previous and new environment name (its id once it no longer exists), or the placement-none placeholder (w4/561)",
  },
  "services.eventsPlacementNone": {
    message: "нет",
    description:
      "Placeholder for an absent side of a service_moved event (assigned from / removed to nothing) or of a plan_changed event (no plan before)",
  },
  "services.eventsTypeEnvGroupLinked": {
    message: "Группа окружения подключена",
    description: "Service activity type: environment group linked",
  },
  "services.eventsTypeEnvGroupUnlinked": {
    message: "Группа окружения отключена",
    description: "Service activity type: environment group unlinked",
  },
  "services.eventsEnvGroupLinkedNamed": {
    message: "Группа окружения {name} подключена",
    description:
      "Service activity title for env_group_linked naming the group, by its name at the time (w4/563)",
  },
  "services.eventsEnvGroupUnlinkedNamed": {
    message: "Группа окружения {name} отключена",
    description:
      "Service activity title for env_group_unlinked naming the group, by its name at the time (w4/563)",
  },
  "services.eventsCustomDomainAddedNamed": {
    message: "Пользовательский домен {name} добавлен",
    description:
      "Service activity title for custom_domain_added naming the domain's hostname (w4/m337)",
  },
  "services.eventsCustomDomainRemovedNamed": {
    message: "Пользовательский домен {name} удалён",
    description:
      "Service activity title for custom_domain_removed naming the domain's hostname (w4/m337)",
  },
  "services.eventsCustomDomainVerifiedNamed": {
    message: "Пользовательский домен {name} подтверждён",
    description:
      "Service activity title for custom_domain_verified naming the domain's hostname (w4/m337)",
  },
  "services.eventsDisplayNameChange": {
    message: "Название {from} → {to}",
    description:
      "display_name_changed detail line: the service's name before and after the rename (w4/m337)",
  },
  "services.eventsTypeAutoDeployChanged": {
    message: "Автодеплой обновлён",
    description: "Service activity type: auto-deploy setting changed",
  },
  "services.eventsTypeIdleTimeoutChanged": {
    message: "Тайм-аут простоя обновлён",
    description: "Service activity type: idle timeout changed",
  },
  "services.eventsTypeDisplayNameChanged": {
    message: "Отображаемое название изменено",
    description: "Service activity type: display name changed",
  },
  "services.eventsTypeCustomDomainAdded": {
    message: "Пользовательский домен добавлен",
    description: "Service activity type: custom domain added",
  },
  "services.eventsTypeCustomDomainRemoved": {
    message: "Пользовательский домен удалён",
    description: "Service activity type: custom domain removed",
  },
  "services.eventsTypeCustomDomainVerified": {
    message: "Пользовательский домен подтверждён",
    description: "Service activity type: custom domain verified",
  },
  "services.eventsTypeDiskCreated": {
    message: "Диск создан",
    description: "Service activity type: persistent disk created",
  },
  "services.eventsTypeDiskUpdated": {
    message: "Диск обновлён",
    description: "Service activity type: persistent disk updated",
  },
  "services.eventsTypeDiskDeleted": {
    message: "Диск удалён",
    description: "Service activity type: persistent disk deleted",
  },
  "services.eventsTypeDiskSnapshotRestored": {
    message: "Снимок диска восстановлен",
    description:
      "Service activity type: persistent disk restored from a snapshot",
  },
  "services.eventsTypeNotificationsChanged": {
    message: "Уведомления о сбоях обновлены",
    description: "Service activity type: failure notification setting changed",
  },
  "services.eventsTypeSubdomainPolicyChanged": {
    message: "Поддомен платформы обновлён",
    description: "Service activity type: platform subdomain policy changed",
  },
  "services.eventsTypeStaticSiteChanged": {
    message: "Настройки Static Site изменены",
    description: "Service activity type: static-site configuration changed",
  },
  "services.eventsFilterType.autoDeployEnabled": {
    message: "Автодеплой включён",
    description: "Events filter option for the auto deploy enabled event type",
  },
  "services.eventsFilterType.autoDeployDisabled": {
    message: "Автодеплой отключён",
    description: "Events filter option for the auto deploy disabled event type",
  },
  "services.eventsFilterType.autoDeployChanged": {
    message: "Автодеплой обновлён (устар.)",
    description: "Events filter option for the auto deploy changed event type",
  },
  "services.eventsFilterType.publishPathChanged": {
    message: "Каталог публикации изменён",
    description: "Events filter option for the publish path changed event type",
  },
  "services.eventsFilterType.routesChanged": {
    message: "Редиректы и перезаписи изменены",
    description: "Events filter option for the routes changed event type",
  },
  "services.eventsFilterType.headersChanged": {
    message: "Заголовки изменены",
    description: "Events filter option for the headers changed event type",
  },
  "services.eventsFilterType.rootDirectoryChanged": {
    message: "Корневой каталог изменён",
    description:
      "Events filter option for the root directory changed event type",
  },
  "services.eventsFilterType.dockerfilePathChanged": {
    message: "Путь к Dockerfile изменён",
    description:
      "Events filter option for the dockerfile path changed event type",
  },
  "services.eventsFilterType.dockerContextChanged": {
    message: "Контекст сборки Docker изменён",
    description:
      "Events filter option for the docker context changed event type (w8/m128)",
  },
  "services.eventsFilterType.buildFilterChanged": {
    message: "Фильтр сборки изменён",
    description: "Events filter option for the build filter changed event type",
  },
  "services.eventsFilterType.commandsChanged": {
    message: "Команды изменены",
    description: "Events filter option for the commands changed event type",
  },
  "services.eventsFilterType.sourceChanged": {
    message: "Источник изменён",
    description: "Events filter option for the source changed event type",
  },
  "services.eventsFilterType.preDeployCommandChanged": {
    message: "Команда перед деплоем изменена",
    description:
      "Events filter option for the pre deploy command changed event type",
  },
  "services.eventsFilterType.maxShutdownDelayChanged": {
    message: "Максимальная задержка остановки изменена",
    description:
      "Events filter option for the max shutdown delay changed event type",
  },
  "services.eventsFilterType.deployHookRegenerated": {
    message: "Деплой-хук создан заново",
    description:
      "Events filter option for the deploy hook regenerated event type",
  },
  "services.eventsTypeBuildSettingsChanged": {
    message: "Настройки сборки и деплоя изменены",
    description: "Service activity type: build or deploy configuration changed",
  },
  "services.eventsTypePortChanged": {
    message: "Порт изменён",
    description: "Service activity type: the service's listening port changed",
  },
  "services.eventsTypeServiceChanged": {
    message: "Настройки сервиса изменены",
    description: "Fallback service activity type",
  },
  "services.eventsManualDeploy": {
    message: "Ручной деплой",
    description: "Button to trigger a new deploy",
  },
  "services.deployMenuLatestCommit": {
    message: "Развернуть последний коммит",
    description:
      "Manual Deploy dropdown item, repo-backed service: rebuild and redeploy from the branch's HEAD",
  },
  "services.deployMenuClearCache": {
    message: "Очистить кеш сборки и развернуть",
    description:
      "Manual Deploy dropdown item (Render parity): rebuild without importing prior build-cache layers when registry caching is enabled; still exports a fresh cache for later deploys",
  },
  "services.deployMenuRestart": {
    message: "Перезапустить сервис",
    description:
      "Manual Deploy dropdown item: restart on the commit or image that is running; never deploys newer commits",
  },
  "services.deployMenuSpecificCommit": {
    message: "Развернуть конкретный коммит",
    description:
      "Manual Deploy dropdown item, repo-backed service (Render parity): deploy a commit by SHA and turn auto-deploy off",
  },
  "services.deployCommitTitle": {
    message: "Развернуть конкретный коммит",
    description: "Title of the dialog that deploys a commit by SHA",
  },
  "services.deployCommitBody": {
    message: "Разверните сервис на указанном коммите из любой ветки.",
    description:
      "Body of the deploy-a-specific-commit dialog. Render's dashboard disables automatic deploys when a specific commit is deployed",
  },
  "services.deployCommitLabel": {
    message: "SHA коммита",
    description:
      "Label of the commit SHA input in the deploy-a-specific-commit dialog",
  },
  "services.deployCommitInvalid": {
    message: "Введите SHA коммита: от 7 до 40 шестнадцатеричных символов.",
    description: "Inline error when the entered commit SHA is malformed",
  },
  "services.deployCommitConfirm": {
    message: "Развернуть коммит",
    description: "Confirm button of the deploy-a-specific-commit dialog",
  },
  "services.deployCommitAutoDeployWarning": {
    message:
      "{autoDeploy} для этого сервиса будет отключён, чтобы избежать случайных развёртываний.",
    description:
      "The dialog's warning while auto-deploy is on (Render's copy); {autoDeploy} is the bolded services.deployCommitAutoDeploy",
  },
  "services.deployCommitAutoDeploy": {
    message: "Автодеплой",
    description:
      "The setting's name, bolded inside services.deployCommitAutoDeployWarning",
  },
  "services.deployCommitSearchPlaceholder": {
    message: "Введите SHA коммита...",
    description:
      "Placeholder of the deploy-a-specific-commit picker's search field (Render's copy)",
  },
  "services.deployCommitListLabel": {
    message: "Выберите коммит",
    description: "Accessible name of the picker's list of commits",
  },
  "services.deployCommitColumnCommit": {
    message: "Коммит",
    description: "Column header of the picker's short commit SHA",
  },
  "services.deployCommitColumnMessage": {
    message: "Сообщение",
    description: "Column header of the picker's commit message",
  },
  "services.deployCommitLoadError": {
    message: "Не удалось загрузить последние коммиты.",
    description:
      "The picker could not read the branch's latest commits; a Retry button follows",
  },
  "services.deployCommitEmpty": {
    message: "В {branch} пока нет коммитов.",
    description:
      "The branch has no commits; {branch} is the branch name, set as code",
  },
  "services.deployCommitLookupError": {
    message: "Не удалось найти {ref}.",
    description:
      "Looking up a typed SHA or ref failed; {ref} is the typed text, set as code; a Retry button follows",
  },
  "services.deployCommitNoMatch": {
    message: "Нет коммита, соответствующего {ref}.",
    description:
      "The repository has no commit for the typed SHA or ref; {ref} is set as code",
  },
  "services.deployCommitNotACommit": {
    message: "Эта ссылка не ведёт на коммит. Вставьте URL коммита.",
    description: "The pasted link is not a commit URL",
  },
  "services.deployCommitNoRecentMatch": {
    message:
      "Ни один недавний коммит в {branch} не соответствует «{text}». Найдите более старый коммит по SHA.",
    description:
      "No listed commit matches the typed words; {branch} is set as code, {text} is the typed text",
  },
  "services.deployCommitLookingUp": {
    message: "Поиск {ref}",
    description: "Screen-reader status while a typed SHA or ref is looked up",
  },
  "services.deployCommitMatches_one": {
    message: "{count} подходящий коммит",
    description:
      "Screen-reader status: how many listed commits match the search (one)",
  },
  "services.deployCommitMatches_few": {
    message: "{count} подходящих коммита",
    description:
      "Screen-reader status: how many listed commits match the search (few)",
  },
  "services.deployCommitMatches_many": {
    message: "{count} подходящих коммитов",
    description:
      "Screen-reader status: how many listed commits match the search (many)",
  },
  "services.deployCommitMatches_other": {
    message: "{count} подходящего коммита",
    description:
      "Screen-reader status: how many listed commits match the search (other)",
  },
  "services.deployCommitRetry": {
    message: "Повторить",
    description: "Button that reads the commits again after a failure",
  },
  "services.deployCommitResetSearch": {
    message: "Сбросить поиск",
    description: "Button that clears the picker's search",
  },
  "services.restartServiceSuccess": {
    message: "Перезапуск текущего релиза начат.",
    description: "Toast after the header's Restart service is accepted",
  },
  "services.restartServiceError": {
    message: "Не удалось перезапустить сервис.",
    description:
      "Toast when the header's Restart service fails and the server gave no reason",
  },
  "services.eventsCancelDeploy": {
    message: "Отменить",
    description: "Button to cancel an in-progress deploy",
  },
  "services.eventsCancelConfirmTitle": {
    message: "Отменить этот деплой?",
    description: "Cancel deploy confirm dialog title",
  },
  "services.eventsCancelConfirmBody": {
    message:
      "Выполняемый деплой будет остановлен. Если предыдущий деплой был успешным, он останется активным; иначе сервис ничего не будет отдавать. Сохранённые изменения останутся и попадут в следующий деплой.",
    description:
      "Cancel deploy confirm dialog body when it is unknown whether an earlier deploy is live, so both outcomes are stated (w4/334)",
  },
  "services.eventsCancelConfirmBodyFirstDeploy": {
    message:
      "Выполняемый деплой будет остановлен. Это первый деплой сервиса, активной версии пока нет — после отмены сервис ничего не будет отдавать.",
    description:
      "Cancel deploy confirm dialog body — the service's first deploy, nothing is serving yet (w4/103)",
  },
  "services.eventsRollback": {
    message: "Откатить",
    description: "Button to roll back to a specific deploy",
  },
  "services.eventsRollbackAria": {
    message: "Откатиться к {target}",
    description:
      "Accessible name of a deploy row's Rollback control, naming the deploy it restores (w4/m141)",
  },
  "services.eventsCancelDeployAria": {
    message: "Отменить деплой {target}",
    description:
      "Accessible name of a deploy row's Cancel control, naming the deploy (w4/m141)",
  },
  "services.eventsDebug": {
    message: "Отладка",
    description:
      "Dropdown trigger on an Instance failed event row opening Logs, Metrics and SSH for that instance (w3/162)",
  },
  "services.eventsDebugAria": {
    message: "Отладка экземпляра {instance}",
    description:
      "Accessible name of an Instance failed row's Debug dropdown trigger, naming the instance (w3/162)",
  },
  "services.eventsDebugSsh": {
    message: "SSH",
    description:
      "SSH shell menu item inside an Instance failed event's Debug dropdown (w3/162)",
  },
  "services.eventsConfirmProceed": {
    message: "Продолжить",
    description: "Confirm dialog proceed button",
  },
  "services.eventsConfirmCancel": {
    message: "Назад",
    description: "Confirm dialog cancel button",
  },
  "services.triggerDeploySuccess": {
    message: "Деплой запущен.",
    description: "Toast after triggerDeploy succeeds",
  },
  "services.triggerDeployError": {
    message: "Не удалось запустить деплой.",
    description: "Toast after triggerDeploy fails",
  },
  "services.cancelDeploySuccess": {
    message: "Деплой отменён.",
    description: "Toast after cancelDeploy succeeds",
  },
  "services.cancelDeployError": {
    message: "Не удалось отменить деплой.",
    description: "Toast after cancelDeploy fails",
  },
  "services.rollbackSuccess": {
    message: "Откат запущен.",
    description: "Toast after rollbackService succeeds",
  },
  "services.rollbackError": {
    message: "Не удалось выполнить откат.",
    description: "Toast after rollbackService fails",
  },
  "services.eventsStatusLive": {
    message: "Активен",
    description: "Deploy status: live",
  },
  "services.eventsStatusInProgress": {
    message: "Выполняется",
    description: "Deploy status: update_in_progress",
  },
  "services.eventsStatusFailed": {
    message: "Сбой",
    description: "Deploy status: update_failed",
  },
  "services.eventsStatusCanceled": {
    message: "Отменён",
    description: "Deploy status: canceled",
  },
  "services.eventsPreDeployRunning": {
    message: "Команда перед деплоем выполняется",
    description: "Deploy row: the pre-deploy step is in progress",
  },
  "services.eventsPreDeploySucceeded": {
    message: "Команда перед деплоем выполнена успешно",
    description: "Deploy row: the pre-deploy step passed",
  },
  "services.eventsPreDeployCanceled": {
    message: "Команда перед деплоем отменена",
    description:
      "Deploy row: the deploy ended (superseded or canceled) while its pre-deploy step was still running",
  },
  "services.eventsPreDeployFailed": {
    message: "Команда перед деплоем завершилась сбоем",
    description:
      "Deploy row: the pre-deploy step failed (distinct from a health-check failure)",
  },
  "services.eventsRolledBackFrom": {
    message: "Откат с {target}",
    description: "Deploy row: provenance note when trigger=rollback",
  },
  "services.capLimitTitle": {
    message: "Достигнут лимит сервисов",
    description:
      "Alert title when the workspace's service creation cap is hit (w7/m9)",
  },
  "services.capLimitUpgrade": {
    message: "Сменить тариф",
    description: "Upgrade CTA button inside the cap-limit Alert (w7/m9)",
  },
  "services.freeInstanceHoursExhausted": {
    message:
      "Вы достигли лимита использования бесплатных инстансов в этом месяце. Выберите платный тариф вычислений, чтобы продолжить.",
    description:
      "Create page's form-level error, and the plan review's error on a move to Free, when the workspace's Free instance hours for the month are spent (FREE_INSTANCE_HOURS_EXHAUSTED), Render's own sentence (w4/m725)",
  },
  "services.networkingTitle": {
    message: "Сеть",
    description: "Settings Networking card title (w7/m32)",
  },
  "services.networkingDescription": {
    message: "Ограничьте входящий HTTP-трафик этими исходными CIDR.",
    description: "Settings Networking card description (w7/m32)",
  },
  "services.networkingScalePlanOnly": {
    message:
      "Правила входящих IP для Web Service и Static Site доступны на тарифе Scale и выше. Уже заданные правила продолжают действовать и могут быть заменены правилом «разрешить всё».",
    description:
      "Hint replacing the editable IP rules below the Scale plan (w8/m137)",
  },
  "services.networkingClearAll": {
    message: "Разрешить весь трафик",
    description:
      "Button replacing every inbound IP rule with the allow-all rule below the Scale plan (w8/m137, w8/m157)",
  },
  "services.networkingHint": {
    message:
      "Введите блок CIDR (напр. 203.0.113.0/24) и нажмите «Добавить». Без правил весь входящий трафик блокируется; правило 0.0.0.0/0 разрешает все исходные IP.",
    description: "Hint below the CIDR list in the Networking card (w7/m32)",
  },
  "services.networkingOpen": {
    message: "Открыт для всех исходных IP",
    description:
      "Shown below the Scale plan when the service has only the allow-all rule (Render default, w7/m32, w8/m157)",
  },
  "services.networkingBlocked": {
    message:
      "Нет правил: весь входящий трафик к этому сервису заблокирован. Добавьте 0.0.0.0/0, чтобы разрешить все исходные IP.",
    description:
      "Warning shown when a service's inbound IP rule list is empty, saved or about to be saved (w8/m157)",
  },
  "services.networkingAdd": {
    message: "Добавить запись в список разрешённых",
    description: "Button to add a CIDR to the draft list (w7/m32)",
  },
  "services.networkingEntryDescription": {
    message: "Описание (необязательно)",
    description: "Placeholder for a service allowlist entry description",
  },
  "services.networkingCIDR": {
    message: "Новый блок CIDR",
    description: "Accessible label for the add-row CIDR input",
  },
  "services.networkingCIDRRule": {
    message: "Блок CIDR для правила {number}",
    description: "Accessible label for an existing allowlist CIDR row",
  },
  "services.networkingDescriptionLabel": {
    message: "Описание нового правила",
    description: "Accessible label for the add-row description input",
  },
  "services.networkingDescriptionRule": {
    message: "Описание для правила {number}",
    description: "Accessible label for an existing allowlist description row",
  },
  "services.networkingInvalid": {
    message: "Введите корректный блок CIDR IPv4 или IPv6.",
    description: "Validation error for an invalid service allowlist CIDR",
  },
  "services.networkingSave": {
    message: "Сохранить список",
    description: "Button to persist the CIDR list (w7/m32)",
  },
  "services.networkingRemove": {
    message: "Удалить {cidr}",
    description:
      "Accessible label on the trash icon next to a CIDR tag (w7/m32)",
  },
  "services.networkingMoveUp": {
    message: "Переместить {cidr} вверх",
    description: "Accessible label to move an allowlist entry earlier",
  },
  "services.networkingMoveDown": {
    message: "Переместить {cidr} вниз",
    description: "Accessible label to move an allowlist entry later",
  },
  "services.networkingSaved": {
    message: "Список разрешённых IP обновлён",
    description: "Toast on successful setServiceIpAllowList mutation (w7/m32)",
  },
  "services.networkingError": {
    message: "Не удалось обновить список разрешённых IP. Повторите попытку.",
    description: "Toast on failed setServiceIpAllowList mutation (w7/m32)",
  },
  "services.outboundIpsTitle": {
    message: "Исходящие IP-адреса",
    description:
      "Title of the Connect menu's Outbound section, Render's Connect → Outbound tab (w4/m711)",
  },
  "services.outboundIpsLead": {
    message:
      "Сетевые запросы вашего сервиса в публичный интернет будут исходить с одного из следующих IP-адресов или диапазонов.",
    description:
      "First line of the Connect menu's Outbound section, Render's words (w4/m711)",
  },
  "services.outboundIpsDescription": {
    message:
      "Общие адреса исходящего трафика этого сервиса. Это текущие публичные IP узлов пула арендатора, и они могут меняться, когда автомасштабирование добавляет или удаляет узлы.",
    description:
      "Second line of the Connect menu's Outbound section: where bex's shared egress addresses come from (w8/010, w4/m711)",
  },
  "services.outboundIpsCopy": {
    message: "Копировать исходящие IP-адреса",
    description:
      "Accessible label on the copy button for the whole outbound IP list in the Connect menu (w4/m711)",
  },
  "services.outboundIpsCopied": {
    message: "Скопировано",
    description: "Toast after copying the outbound IP addresses (w8/010)",
  },
  "services.outboundIpsCopyError": {
    message: "Не удалось скопировать",
    description:
      "Toast when clipboard write fails for the outbound IP addresses (w8/010)",
  },
  "services.environmentPageDescription": {
    message:
      "Всё, что этот сервис читает во время работы. Значения скрыты, пока вы их не покажете.",
    description: "Service Environment page introduction",
  },
  "services.environmentEdit": {
    message: "Изменить",
    description: "Enter the coherent service environment draft",
  },
  "services.environmentMaskedValue": {
    message: "Скрытое значение секрета",
    description: "Accessible label for an unrevealed secret",
  },
  "services.environmentUnchangedMasked": {
    message: "Без изменений (скрыто)",
    description: "Placeholder for an opaque unchanged draft value",
  },
  "services.environmentDuplicateKey": {
    message: "Повторяющийся ключ «{key}» недопустим.",
    description:
      "Draft validation for a variable key or secret file name another row repeats, in Render's words (w4/771); {key} is the repeated name",
  },
  "services.environmentNameRequired": {
    message: "Обязательное поле",
    description:
      "Draft validation for a blank variable key or secret file name, in Render's words (w4/771)",
  },
  "services.environmentValueRequired": {
    message: "Введите значение для этой новой переменной.",
    description: "Draft validation for a new variable without a value",
  },
  "services.environmentValueNul": {
    message: "Значение не может содержать нулевые байты",
    description:
      "Draft validation under an environment variable value with a NUL byte, in Render's words (w21/047, w4/m739)",
  },
  "services.environmentValueWhitespace": {
    message: "Значение не может состоять только из пробельных символов",
    description:
      "Draft validation under an environment variable value of only whitespace, in Render's words (w4/m739)",
  },
  "services.environmentValueTooLarge": {
    message:
      "Запись KEY=value может занимать не более 131 071 байт: процесс не запустится с большим размером. Для больших данных используйте секретный файл.",
    description:
      "Draft validation under an environment variable whose KEY=value entry is over the process limit; the server counts UTF-8 bytes, so a Chinese character is 3 (w21/047)",
  },
  "services.environmentPortInvalid": {
    message:
      "PORT должен быть целым числом от 1 до 65535 и не быть 18012, 18013 или 19099 — эти порты зарезервированы платформой.",
    description:
      "Draft validation under a PORT environment variable the operator would ignore (w21/047)",
  },
  "services.environmentLimit": {
    message:
      "Для сервиса или группы допускается не более 500 переменных окружения и 512 КиБ в сумме.",
    description:
      "Draft validation when the environment variables would exceed bex-api's per-service quota",
  },
  "services.environmentStagedDelete": {
    message: "Будет удалено",
    description: "Badge on a staged environment deletion",
  },
  "services.environmentUndo": {
    message: "Отменить",
    description: "Undo a staged environment deletion",
  },
  "services.environmentUnsavedTitle": {
    message: "Несохранённые изменения",
    description: "Combined draft save bar heading",
  },
  "services.environmentRestoredTitle": {
    message: "Несохранённые изменения восстановлены",
    description:
      "Heading of the banner shown when an unsaved env draft is recovered in this tab, after a reload or a session-expiry sign-in (w3/m80)",
  },
  "services.environmentRestoredBody": {
    message:
      "Ваши несохранённые правки окружения восстановлены. Проверьте их, затем сохраните или отмените.",
    description:
      "Body of the restored-draft banner. Names no cause: an ordinary reload restores the draft as a sign-in does (w4/337)",
  },
  "services.environmentRestoredDiscard": {
    message: "Отменить восстановленные изменения",
    description: "Button that throws away a recovered env draft",
  },
  "services.environmentUnsavedVariables_one": {
    message: "Изменена {count} переменная",
    description:
      "Draft variable-operation count, composed with the file count at the call site (singular)",
  },
  "services.environmentUnsavedVariables_few": {
    message: "Изменены {count} переменные",
    description:
      "Draft variable-operation count, composed with the file count at the call site (plural)",
  },
  "services.environmentUnsavedVariables_many": {
    message: "Изменено {count} переменных",
    description:
      "Draft variable-operation count, composed with the file count at the call site (plural)",
  },
  "services.environmentUnsavedVariables_other": {
    message: "Изменено {count} переменной",
    description:
      "Draft variable-operation count, composed with the file count at the call site (plural)",
  },
  "services.environmentUnsavedFiles_one": {
    message: "Изменён {count} файл",
    description:
      "Draft file-operation count, composed with the variable count at the call site (singular)",
  },
  "services.environmentUnsavedFiles_few": {
    message: "Изменены {count} файла",
    description:
      "Draft file-operation count, composed with the variable count at the call site (plural)",
  },
  "services.environmentUnsavedFiles_many": {
    message: "Изменено {count} файлов",
    description:
      "Draft file-operation count, composed with the variable count at the call site (plural)",
  },
  "services.environmentUnsavedFiles_other": {
    message: "Изменено {count} файла",
    description:
      "Draft file-operation count, composed with the variable count at the call site (plural)",
  },
  "services.environmentSaveOptions": {
    message: "Параметры сохранения окружения",
    description: "Accessible label for the split save menu",
  },
  "services.environmentSaveOnly": {
    message: "Только сохранить",
    description: "Persist and project without rolling the service",
  },
  "services.environmentSaveDeploy": {
    message: "Сохранить и развернуть",
    description: "Persist and roll the current image once",
  },
  "services.environmentSaveRebuild": {
    message: "Сохранить, пересобрать и развернуть",
    description: "Persist then start one source build and deploy",
  },
  "services.environmentSave": {
    message: "Сохранить",
    description:
      "The one save button of a suspended service's Environment, which saves without deploying (Render's plain Save, w1/m700)",
  },
  "services.environmentSaveBuild": {
    message: "Сохранить и пересобрать",
    description:
      "Build source Environment save choice: persist, then start one build of the build source (Render's Save and rebuild, w1/m700)",
  },
  "services.environmentSaveRebuildApply": {
    message: "Сохранить, пересобрать и применить при следующем запуске",
    description:
      "Cron job Environment save choice: persist, rebuild from source, and use the new values from the next run (w1/m700)",
  },
  "services.environmentSaveApply": {
    message: "Сохранить и применить при следующем запуске",
    description:
      "Cron job Environment save choice: persist and use the new values from the next run, without a source build (w1/m700)",
  },
  "services.envVarsUpdatedService": {
    message: "Переменные окружения этого сервиса обновлены.",
    description:
      "Toast after an Environment save that changed the variables of a service whose type is unknown, Render's fallback; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedWebService": {
    message: "Переменные окружения этого Web Service обновлены.",
    description:
      "Toast after an Environment save that changed the variables of a web service, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedPrivateService": {
    message: "Переменные окружения этого Private Service обновлены.",
    description:
      "Toast after an Environment save that changed the variables of a private service, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedBackgroundWorker": {
    message: "Переменные окружения этого Background Worker обновлены.",
    description:
      "Toast after an Environment save that changed the variables of a background worker, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedCronJob": {
    message: "Переменные окружения этого Cron Job обновлены.",
    description:
      "Toast after an Environment save that changed the variables of a cron job, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedStaticSite": {
    message: "Переменные окружения этого Static Site обновлены.",
    description:
      "Toast after an Environment save that changed the variables of a static site, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedBuildSource": {
    message: "Переменные окружения этого источника сборки обновлены.",
    description:
      "Toast after an Environment save that changed the variables of a build source, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedEnvGroup": {
    message: "Переменные окружения этой группы окружения обновлены.",
    description:
      "Toast after an environment group's save that changed its variables, Render's; a second line says what the save started or why it could not (w4/801)",
  },
  "services.secretFilesUpdatedService": {
    message: "Секретные файлы этого сервиса обновлены.",
    description:
      "Toast after an Environment save that changed only the secret files of a service whose type is unknown, Render's fallback; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedWebService": {
    message: "Секретные файлы этого Web Service обновлены.",
    description:
      "Toast after an Environment save that changed only the secret files of a web service, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedPrivateService": {
    message: "Секретные файлы этого Private Service обновлены.",
    description:
      "Toast after an Environment save that changed only the secret files of a private service, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedBackgroundWorker": {
    message: "Секретные файлы этого Background Worker обновлены.",
    description:
      "Toast after an Environment save that changed only the secret files of a background worker, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedCronJob": {
    message: "Секретные файлы этого Cron Job обновлены.",
    description:
      "Toast after an Environment save that changed only the secret files of a cron job, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedStaticSite": {
    message: "Секретные файлы этого Static Site обновлены.",
    description:
      "Toast after an Environment save that changed only the secret files of a static site, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedBuildSource": {
    message: "Секретные файлы этого источника сборки обновлены.",
    description:
      "Toast after an Environment save that changed only the secret files of a build source, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedEnvGroup": {
    message: "Секретные файлы этой группы окружения обновлены.",
    description:
      "Toast after an environment group's save that changed only its secret files, Render's; a second line says what the save started or why it could not (w4/801)",
  },
  "services.environmentSavedRefreshFailed": {
    message:
      "Окружение сохранено, но не удалось обновить страницу. Перезагрузите её, чтобы проверить актуальные значения и статус деплоя.",
    description:
      "A committed environment patch must not be retried because a follow-up read failed",
  },
  "services.envVarsSaveError": {
    message:
      "Не удалось сохранить переменные окружения. Ваш черновик сохранён на странице.",
    description: "Variables card save failure",
  },
  "services.secretFilesSaveError": {
    message:
      "Не удалось сохранить секретные файлы. Ваш черновик сохранён на странице.",
    description: "Secret Files card save failure",
  },
  "services.environmentDraftStale": {
    message:
      "Эта группа окружения могла измениться с момента начала вашего черновика, поэтому черновик не сохранён. Скопируйте нужное, отмените черновик и начните правку заново с актуальной версии.",
    description:
      "Refusal when a group draft's base revision is no longer current (ENV_GROUP_REVISION_CONFLICT) or predates revision tracking (w4/m161)",
  },
  "services.environmentDiscardTitle": {
    message: "Отменить изменения окружения?",
    description: "Dirty navigation guard title",
  },
  "services.environmentDiscardBody": {
    message: "Эти изменения не сохранены и будут потеряны, если вы уйдёте.",
    description: "Dirty navigation guard explanation",
  },
  "services.environmentKeepEditing": {
    message: "Продолжить редактирование",
    description: "Cancel dirty navigation",
  },
  "services.environmentDiscard": {
    message: "Отменить и уйти",
    description: "Confirm dirty navigation",
  },
  "services.envReveal": {
    message: "Показать",
    description: "Reveal one masked environment value",
  },
  "services.envRevealOne": {
    message: "Показать {name}",
    description:
      'aria-label of the per-row Reveal button for one env var or secret file; starts with the visible text "Reveal" (w4/499)',
  },
  "services.envHideOne": {
    message: "Скрыть {name}",
    description:
      'aria-label of the per-row Hide button for one env var or secret file; starts with the visible text "Hide" (w4/499)',
  },
  "services.envHide": {
    message: "Скрыть",
    description: "Mask one revealed environment value",
  },
  "services.envCopy": {
    message: "Копировать переменные окружения",
    description: "Copy the complete dotenv export",
  },
  "services.envDownload": {
    message: "Скачать .env",
    description: "Download the complete dotenv export",
  },
  "services.envCreateEnvGroup": {
    message: "Создать группу окружения",
    description:
      "Export menu item: open New Environment Group filled with this service's variables, as Render's does (w4/m739)",
  },
  "services.envCopySuccess": {
    message: "Окружение скопировано",
    description: "Toast after the complete dotenv export is copied",
  },
  "services.envCopyOne": {
    message: "Копировать {name}",
    description:
      "aria-label of the per-row copy button for one env var or secret file — distinct from the bulk envCopy dotenv export",
  },
  "services.envCopyOneSuccess": {
    message: "{name} скопировано",
    description:
      "Toast after one env var value or secret file's contents is copied — distinct from the bulk envCopySuccess",
  },
  "services.envCopyOneError": {
    message: "Не удалось скопировать в буфер обмена",
    description: "Toast when the clipboard refuses one copied value",
  },
  "services.envGenerateOne": {
    message: "Сгенерировать {name}",
    description: "aria-label of one row's Generate button",
  },
  "services.envAddVariable": {
    message: "Добавить переменную",
    description: "Add one blank draft variable",
  },
  "services.envAddGenerated": {
    message: "Сгенерированный секрет",
    description: "Add one previewable generated secret",
  },
  "services.envImport": {
    message: "Импорт из .env",
    description: "Open the dotenv import dialog",
  },
  "services.envAddDatastoreUrl": {
    message: "URL хранилища данных",
    description:
      "Add variable menu item that opens Render's datastore picker, which adds a Postgres or Key Value URL as a variable (Render's \"Datastore URL\", w4/m1190)",
  },
  "services.envDatastoreBack": {
    message: "Назад",
    description:
      "Accessible name of the datastore picker's back button, which returns to the Add variable menu (w4/m1190)",
  },
  "services.envDatastoreSelect": {
    message: "Выберите хранилище данных",
    description:
      "Heading of the Add variable › Datastore URL picker (Render's words, w4/m1190)",
  },
  "services.envDatastoreSearchLabel": {
    message: "Поиск хранилищ данных",
    description:
      "Accessible name of the datastore picker's search field (Render's label, w4/m1190)",
  },
  "services.envDatastoreSearchPlaceholder": {
    message: "Поиск",
    description:
      "Placeholder of the datastore picker's search field (w4/m1190)",
  },
  "services.envDatastoreSearching": {
    message: "Поиск хранилищ данных...",
    description:
      "Datastore picker while the workspace's Postgres and Key Value lists load (Render's words, w4/m1190)",
  },
  "services.envDatastoreSameDataCenter": {
    message: "Тот же дата-центр (внутренний URL)",
    description:
      "Datastore picker group: datastores in the service's data center, which add their Internal URL. Render's \"Same region (internal URL)\", naming the data center as bex's dashboard does where Render's names a region (ADR128, w4/m1190)",
  },
  "services.envDatastoreOtherDataCenter": {
    message: "Другой дата-центр (внешний URL)",
    description:
      'Datastore picker group: datastores in another data center, which add their External URL. Render\'s "Cross-region (external URL)" (ADR128, w4/m1190)',
  },
  "services.envDatastoreNoResults": {
    message: "Нет результатов для «{query}»",
    description:
      "Datastore picker empty state heading when a search matches nothing; {query} is the search text (Render's words, w4/m1190)",
  },
  "services.envDatastoreMightBe": {
    message: "Возможно, ваше хранилище данных:",
    description:
      "Datastore picker empty state: lead-in to the reasons a datastore is not listed (Render's words, w4/m1190)",
  },
  "services.envDatastoreSuspended": {
    message: "Приостановлено",
    description:
      "Datastore picker empty state reason: the datastore is suspended (w4/m1190)",
  },
  "services.envDatastoreRestricted": {
    message: "В {isolated} и/или {protected} окружении",
    description:
      "Datastore picker empty state reason (Render's words, w4/m1190); {isolated} is envDatastoreIsolated and {protected} envDatastoreProtected, each linked to the projects and environments docs",
  },
  "services.envDatastoreIsolated": {
    message: "изолированном",
    description:
      "Linked word in envDatastoreRestricted: an environment that blocks cross-environment traffic (w4/m1190)",
  },
  "services.envDatastoreProtected": {
    message: "защищённом",
    description:
      "Linked word in envDatastoreRestricted: a protected environment, whose datastores only an Admin may read (w4/m1190)",
  },
  "services.envDatastoreUngrouped": {
    message: "Сервисы вне проектов",
    description:
      "Datastore picker row: the datastore is in no project or environment (Render's words, w4/m1190)",
  },
  "services.envDatastoreUrlError": {
    message:
      "Не удалось прочитать URL этого хранилища данных, поэтому переменная добавлена без значения.",
    description:
      "Toast when reading a chosen datastore's connection URL failed: its variable is added without a value, as Render's editor adds it (w4/m1190)",
  },
  "services.envExternalUrlWarning": {
    message:
      "Эта переменная ссылается на внешний URL. Внешние URL следует использовать только из {link}.",
    description:
      "Warning under an Environment Variables row whose value holds a bex Postgres or Key Value External URL in the service's own region, Render's sentence with bex for Render (w1/m699); {link} is envExternalUrlOutside, linked to the datastore docs' external connections section",
  },
  "services.envExternalUrlOutside": {
    message: "сервисов вне bex",
    description:
      "The linked words in envExternalUrlWarning (Render links these two words); in other languages, whatever phrase reads naturally as the link",
  },
  "services.envUseInternalUrl": {
    message: "Использовать внутренний URL",
    description:
      "Button beside the External URL warning: opens Review fix, which offers the datastore's Internal URL (w1/m699)",
  },
  "services.envReviewFixTitle": {
    message: "Проверить исправление",
    description:
      "Title of the dialog showing a variable's current value over the Internal URL that would replace it (w1/m699)",
  },
  "services.envReviewFixUpdate": {
    message: "Обновить",
    description:
      "Review fix dialog's confirm button: puts the Internal URL in the draft; the editor's Save writes it",
  },
  "services.oidcRecommendationTitle": {
    message: "Используйте OIDC для более надёжной аутентификации",
    description:
      "Title of the Managed OIDC recommendation under an Environment card holding long-lived OpenAI, Anthropic, AWS or Google Cloud credentials, Render's words (w1/m701)",
  },
  "services.oidcRecommendationBodyApiKeys": {
    message:
      "Вы используете долгоживущие API-ключи {providers}. Для большей безопасности рекомендуем перейти на OIDC под управлением bex и использовать краткосрочные учётные данные, которые меняются автоматически.",
    description:
      "The recommendation's text when every provider found is OpenAI or Anthropic (Render says \"API keys\" then); {providers} is the providers' names joined in the viewer's language, e.g. \"OpenAI and Anthropic\"; Render's sentence with bex for Render (w1/m701)",
  },
  "services.oidcRecommendationBodyKeys": {
    message:
      "Вы используете долгоживущие ключи {providers}. Для большей безопасности рекомендуем перейти на OIDC под управлением bex и использовать краткосрочные учётные данные, которые меняются автоматически.",
    description:
      "The recommendation's text when an AWS or Google Cloud credential is among those found (Render says \"keys\" then); {providers} is the providers' names joined in the viewer's language, e.g. \"AWS, Google Cloud, and OpenAI\"; Render's sentence with bex for Render (w1/m701)",
  },
  "services.oidcRecommendationSetUp": {
    message: "Настроить OIDC",
    description:
      "The recommendation's link to bex's Managed OIDC setup page when one provider is found (w1/m701)",
  },
  "services.oidcRecommendationSetUpProvider": {
    message: "Настроить {provider}",
    description:
      "One link per provider to its section of bex's Managed OIDC setup page when several are found; {provider} is the provider's name, e.g. AWS (w1/m701)",
  },
  "services.oidcRecommendationDismiss": {
    message: "Закрыть",
    description:
      "Accessible name of the button that dismisses the OIDC recommendation for the providers it names, in this browser (w1/m701)",
  },
  "services.envImportTitle": {
    message: "Добавить из .env",
    description: "Dotenv import dialog title, Render's (w4/771)",
  },
  "services.envImportDescription": {
    message:
      "Вставьте содержимое .env, чтобы добавить сразу несколько переменных окружения. Правильный синтаксис описан в {docs}.",
    description:
      "Dotenv import dialog explanation, Render's sentence (w4/771); {docs} is the envImportDocsLink link to the environment variables docs",
  },
  "services.envImportDocsLink": {
    message: "документации",
    description:
      "Dotenv import dialog: the link text of envImportDescription's {docs}, opening the environment variables docs (w4/771)",
  },
  "services.envImportTextLabel": {
    message: "Содержимое dotenv",
    description: "Accessible label for the dotenv import textarea",
  },
  "services.envImportPlaceholder": {
    message: "KEY_1=VALUE_1\nKEY_2=VALUE_2\nKEY_3=VALUE_3",
    description: "Dotenv import textarea placeholder, Render's (w4/771)",
  },
  "services.envImportChooseFile": {
    message: "Выбрать файл",
    description: "Dotenv file picker button",
  },
  "services.envImportAdd": {
    message: "Добавить переменные",
    description: "Stage parsed dotenv variables",
  },
  "services.envImportReading": {
    message: "Чтение файла…",
    description:
      "Status while a chosen dotenv file is being read; Add waits for it",
  },
  "services.envImportFileError": {
    message: "Выберите читаемый текстовый файл размером не более 1 МиБ.",
    description: "Dotenv file read or size error",
  },
  "services.envImportInvalid": {
    message: "Недопустимый файл .env",
    description:
      "Dotenv import error: no line of the text is an assignment, in Render's words (w4/m739)",
  },
  "services.secretFileUpload": {
    message: "Загрузить файлы",
    description: "Stage multiple local text files",
  },
  "services.secretFileUnreadContent": {
    message:
      "Этот файл больше 10 МиБ, поэтому его содержимое не прочитано. Удалите файл или замените его содержимое здесь.",
    description:
      "Secret-file contents dialog: an uploaded file over the 10 MiB read guard was added unread (w4/804)",
  },
  "services.secretFileContentRequired": {
    message: "Добавьте содержимое для этого нового файла.",
    description: "Draft validation for missing new-file content",
  },
  "services.secretFileLimit": {
    message:
      "Секретных файлов может быть не более 500 на сервис или группу, а их общий размер не должен превышать 1 MiB.",
    description:
      "Draft validation when the secret files would exceed bex-api's per-service quota: 500 files, 1 MiB of contents (names not counted), Render's 1 MB (w4/m363)",
  },
  "services.secretFileViewContent": {
    message: "Показать содержимое",
    description: "Reveal or inspect secret-file contents in a dialog",
  },
  "services.secretFileViewContentOne": {
    message: "Показать содержимое {name}",
    description:
      "Accessible name for View contents once the file has a name (m101/t013)",
  },
  "services.secretFileViewSecretFile": {
    message: "Просмотреть секретный файл",
    description:
      "Read-only linked environment group row button to open a secret file's contents (Render's View secret file)",
  },
  "services.secretFileViewSecretFileOne": {
    message: "Просмотреть секретный файл {name}",
    description:
      "Accessible name for View secret file naming the file (starts with the visible label)",
  },
  "services.secretFileEditContent": {
    message: "Изменить содержимое",
    description: "Edit staged secret-file contents in a dialog",
  },
  "services.secretFileEditContentOne": {
    message: "Изменить содержимое {name}",
    description:
      "Accessible name for Edit contents once the file has a name (m101/t013)",
  },
  "services.secretFileContentDialogTitle": {
    message: "Содержимое {name}",
    description: "Secret-file content dialog title",
  },
  "services.secretFileContentDialogDescription": {
    message:
      "Этот файл будет примонтирован только для чтения в /etc/secrets после следующего деплоя.",
    description: "Secret-file content dialog explanation",
  },
  "services.secretFileContentDialogDescriptionDocker": {
    message:
      "Этот файл будет примонтирован только для чтения в /etc/secrets после следующего деплоя. Сборка Docker также найдёт его в корне контекста сборки: добавьте его в .dockerignore, чтобы он не попал в образ.",
    description:
      "Secret-file content dialog explanation for a Docker-runtime service: the build context also receives the file, as on Render (w8/253)",
  },
  "services.secretFileLoadingContent": {
    message: "Загрузка содержимого…",
    description: "Secret-file content reveal progress",
  },
  "services.secretFileContentDone": {
    message: "Готово",
    description: "Close and stage secret-file content edits",
  },
  "services.secretFileUntitled": {
    message: "файл без названия",
    description: "Fallback title for a new unnamed secret file",
  },
  "services.secretFileDelete": {
    message: "Удалить секретный файл",
    description: "Accessible label for a staged secret-file deletion",
  },
  "services.secretFileDeleteOne": {
    message: "Удалить секретный файл {name}",
    description:
      "Accessible name for Delete secret file once the file has a name (m101/t013)",
  },
  "services.envGroupsLinkedTitle": {
    message: "Подключённые группы окружения",
    description: "Service-side environment group card title",
  },
  "services.envGroupsLinkedCount": {
    message: "Подключено ({count})",
    description: "Count of groups linked to this service",
  },
  "services.envGroupsAvailableCount": {
    message: "Доступно для подключения ({count})",
    description: "Count of groups available to link",
  },
  "services.envGroupsNoneLinked": {
    message: "К этому сервису не подключено ни одной группы окружения.",
    description: "Service group empty linked state",
  },
  "services.envGroupsAvailableTitle": {
    message: "Доступно для подключения",
    description:
      "Available-groups heading while the service's environment is still resolving (no count yet)",
  },
  "services.envGroupsScopeLoading": {
    message: "Проверяем, какие группы относятся к окружению этого сервиса…",
    description:
      "Available groups wait for the service's environment scope (w4/217)",
  },
  "services.envGroupsOrderReading": {
    message: "Уточняем, какая из подключённых групп имеет приоритет…",
    description:
      "Link order is being re-read after a link change; no winner is claimed until it lands (w4/322)",
  },
  "services.envGroupsOrderFailed": {
    message:
      "Группа подключена, но не удалось уточнить, какая из групп имеет приоритет. Перезагрузите порядок, чтобы увидеть его.",
    description:
      "The post-write Server read failed; the write stands, precedence stays unclaimed until a retry succeeds (w4/322)",
  },
  "services.envGroupsScopeError": {
    message:
      "Не удалось проверить, какие группы можно подключить к этому сервису.",
    description:
      "Scope index failed; nothing is offered until a retry succeeds (w4/217)",
  },
  "services.envGroupsScopeEnvironmentMissing": {
    message:
      "Окружения этого сервиса нет в загруженном списке окружений, поэтому группы для подключения не предлагаются. Повторите попытку, чтобы обновить список.",
    description:
      "The service reports an Environment the authorized scope index lacks even after a refresh; never falls back to Workspace (w4/220)",
  },
  "services.envGroupsNoneInScope": {
    message:
      "Нет неподключённых групп в окружении этого сервиса. Создайте группу здесь или переместите группу в это окружение.",
    description:
      "Unlinked groups exist, but none in this service's environment scope (w4/217)",
  },
  "services.envGroupsNoneAvailable": {
    message: "Все группы окружения рабочего пространства уже подключены.",
    description: "Service group empty available state",
  },
  "services.envGroupsNoneAvailableCreate": {
    message:
      "В рабочем пространстве пока нет групп окружения. Создайте группу из переменных и секретных файлов этого сервиса.",
    description: "Service group create-first empty state",
  },
  "services.envEditingTitle": {
    message: "Редактирование переменных окружения",
    description:
      "Variables card footer title while the draft is open and holds no change yet (says Unsaved changes once it does)",
  },
  "services.secretFilesEditingTitle": {
    message: "Редактирование секретных файлов",
    description:
      "Secret Files card footer title while the draft is open and holds no change yet (says Unsaved changes once it does)",
  },
  "services.environmentNoChanges": {
    message: "Изменений пока нет.",
    description:
      "Edit bar line while the open environment draft holds no change: what to do next",
  },
  "services.envAddOptions": {
    message: "Другие способы добавить переменную",
    description:
      "Accessible name of the chevron beside Add variable that opens the other ways to add (generated secret, .env import)",
  },
  "services.secretFilesReloadWithVariables": {
    message:
      "Они загрузятся вместе с переменными, когда вы повторите попытку выше.",
    description:
      "Secret Files card line when both lists failed to load: the variables card's Try again reloads the files too, so this card has no button of its own",
  },
  "services.createSubmitWeb": {
    message: "Развернуть Web Service",
    description:
      "Create-wizard submit button for a web service (Render's 'Deploy web service')",
  },
  "services.createSubmitPrivate": {
    message: "Развернуть Private Service",
    description: "Create-wizard submit button for a private service",
  },
  "services.createSubmitWorker": {
    message: "Развернуть Background Worker",
    description: "Create-wizard submit button for a background worker",
  },
  "services.createSubmitCron": {
    message: "Развернуть Cron Job",
    description:
      "Create-wizard submit button for a cron job (Render's 'Deploy cron job')",
  },
  "services.createSubmitStatic": {
    message: "Развернуть Static Site",
    description: "Create-wizard submit button for a static site",
  },
  "services.createSourceEdit": {
    message: "Изменить",
    description:
      "Button on the chosen repository's summary row that reopens the source picker",
  },
  "services.createSourceEditLabel": {
    message: "Изменить источник",
    description:
      "Accessible name of the Edit button on the chosen repository's summary row ({repo} = owner/name)",
  },
  "services.createBlockedSource": {
    message: "Выберите источник, чтобы продолжить.",
    description:
      "Create-wizard action bar: why Deploy is held while no source is chosen",
  },
  "services.createFieldNameDescription": {
    message: "Уникальное название этого сервиса.",
    description: "Create-wizard Name row description",
  },
  "services.createFieldRuntimeDescription": {
    message: "Выберите среду выполнения для этого сервиса.",
    description: "Create-wizard Language/runtime row description",
  },
  "services.createFieldBranchDescription": {
    message: "Ветка Git, которую нужно собрать и развернуть.",
    description: "Create-wizard Branch row description",
  },
  "services.createFieldBuildCommandDescription": {
    message: "Эта команда собирает приложение перед каждым развёртыванием.",
    description:
      "Create-wizard Build Command row description (native runtimes)",
  },
  "services.createFieldStartCommandDescription": {
    message: "Эта команда запускает приложение при каждом развёртывании.",
    description: "Create-wizard Start Command row description",
  },
  "services.createFieldDockerCommandDescription": {
    message:
      "Необязательно: переопределите инструкции CMD и ENTRYPOINT в Dockerfile другой командой запуска сервиса.",
    description: "Create-wizard Docker Command row description (Advanced)",
  },
  "services.createFieldPlanDescription": {
    message:
      "Инстанс, на котором работает сервис. Его можно сменить в любой момент.",
    description: "Create-wizard compute plan row description",
  },
  "services.createEnvVarsDescription": {
    message:
      "Задайте настройки и секреты для окружения (например, API-ключи) и читайте эти значения в коде.",
    description: "Create-wizard Environment Variables card description",
  },
  "services.createBlockedPublishPath": {
    message: "Укажите каталог публикации, чтобы продолжить.",
    description:
      "Create-wizard action bar: Deploy is held until a static site has a publish directory",
  },
  "services.createBlockedSchedule": {
    message: "Укажите корректное расписание, чтобы продолжить.",
    description:
      "Create-wizard action bar: Deploy is held until a cron job has a valid schedule",
  },
  "services.createBlockedCommands": {
    message: "Укажите команды сборки и запуска, чтобы продолжить.",
    description:
      "Create-wizard action bar: Deploy is held until the native runtime's build and start commands are filled",
  },
  "services.createBlockedPort": {
    message: "Укажите корректный порт, чтобы продолжить.",
    description:
      "Create-wizard action bar: Deploy is held while the port is out of range",
  },
  "services.createBlockedDisk": {
    message:
      "Укажите корректный путь монтирования и размер диска, чтобы продолжить.",
    description:
      "Create-wizard action bar: Deploy is held while a drafted disk has no valid mount path or size (w4/m652)",
  },
  "services.createBuildSourceAutoDeployHint": {
    message:
      "Автоматически разворачивать этот сервис после каждой успешной сборки привязанного источника сборки.",
    description:
      "Create service wizard: Auto-Deploy toggle description when creating from a Build Source",
  },
  "services.buildSourceKindGit": {
    message: "Git-репозиторий",
    description: "Badge or label for a git-backed Build Source",
  },
  "services.buildSourceKindImage": {
    message: "Образ контейнера",
    description: "Badge or label for an image-backed Build Source",
  },
  "services.sourceBuildSourceIdLabel": {
    message: "ID источника сборки",
    description: "Accessible field name for copying a Build Source ID",
  },
  "services.sourceBuildSourceIdCopied": {
    message: "ID источника сборки скопирован",
    description: "Toast shown after copying a Build Source ID",
  },
  "services.sourceBuildSourceIdCopyFailed": {
    message: "Не удалось скопировать ID источника сборки",
    description: "Toast shown when copying a Build Source ID fails",
  },
  "services.deployMenuLatestReference": {
    message: "Развернуть последнюю ссылку",
    description:
      'Manual Deploy dropdown item, image-backed service (Render\'s "Deploy latest reference"): re-pull the saved image tag',
  },
  "services.deployMenuManageBuilds": {
    message: "Управление сборками",
    description:
      "Manual Deploy dropdown item for a Build-Source-linked service: a link to its Build Source's builds",
  },
  "services.deployMenuMinutesUsedUp": {
    message: "В вашем рабочем пространстве закончились минуты конвейера.",
    description:
      "Tooltip on a Manual Deploy item disabled because the workspace's pipeline minutes are spent, for a Build-Source-linked service (Render's text)",
  },
  "services.deployCancelTitle": {
    message: "Отменить текущий деплой?",
    description:
      "Title of the dialog Manual Deploy opens under the Override policy while a deploy is in progress",
  },
  "services.deployCancelBody": {
    message:
      "Уже идёт другой {deploy}. Запуск нового деплоя отменит текущий деплой.",
    description:
      "Body of that dialog; {deploy} is a link to the in-progress deploy named by services.deployCancelDeployLink",
  },
  "services.deployCancelDeployLink": {
    message: "деплой",
    description: "The link text inside services.deployCancelBody",
  },
  "services.deployCancelPolicy": {
    message:
      "Чтобы вместо этого дождаться завершения текущего деплоя, измените {policy} вашего рабочего пространства.",
    description:
      "Second line of that dialog; {policy} is a link to Workspace Settings named by services.deployCancelPolicyLink",
  },
  "services.deployCancelPolicyLink": {
    message: "политику перекрывающихся деплоев",
    description: "The link text inside services.deployCancelPolicy",
  },
  "services.deployCancelNeverMind": {
    message: "Не нужно",
    description: "Cancel button of that dialog: triggers nothing",
  },
  "services.deployCancelConfirm": {
    message: "Подтвердить",
    description:
      "Confirm button of that dialog: triggers the deploy and cancels the one in progress",
  },
  "services.deployQueuedToast": {
    message: "Деплой начнётся после завершения текущего деплоя.",
    description:
      "Info toast when Manual Deploy's deploy waits behind the one in progress (Overlapping Deploy Policy Wait)",
  },
  "services.deployQueuedView": {
    message: "Посмотреть деплои сервиса.",
    description: "Action on that toast: opens the service's Deploys list",
  },
  "services.deployMenuLatestBuild": {
    message: "Развернуть последнюю сборку",
    description:
      "Manual Deploy dropdown item for a Build-Source-linked service: deploy the latest succeeded build from the Build Source",
  },
  "services.deployMenuSpecificBuild": {
    message: "Развернуть конкретную сборку…",
    description:
      "Manual Deploy dropdown item for a Build-Source-linked service: pick a specific succeeded build (bld-…) to deploy",
  },
  "services.deployBuildTitle": {
    message: "Развернуть конкретную сборку",
    description: "Title of the dialog to pick a specific Build Source build",
  },
  "services.deployBuildBody": {
    message:
      "Выберите успешную сборку привязанного источника сборки для развертывания в этом сервисе.",
    description:
      "Description in the dialog to pick a specific Build Source build",
  },
  "services.deployBuildConfirm": {
    message: "Развернуть сборку",
    description: "Confirm button label in the deploy-a-specific-build dialog",
  },
  "services.deployBuildListLabel": {
    message: "Сборки привязанного источника сборки",
    description:
      "Accessible label for the build list inside the deploy-a-specific-build dialog",
  },
  "services.deployBuildEmpty": {
    message:
      "У этого источника сборки еще нет сборок. Сначала запустите сборку в источнике сборки.",
    description:
      "Empty state in the deploy-a-specific-build dialog when no builds exist",
  },
  "services.deployBuildLoadError": {
    message: "Не удалось загрузить сборки для этого источника сборки.",
    description:
      "Error message in the deploy-a-specific-build dialog when fetching builds fails",
  },
  "services.deployBuildNoSucceeded": {
    message: "Пока нет успешных сборок, готовых к развертыванию.",
    description:
      "Notice in the deploy-a-specific-build dialog when builds exist but none succeeded",
  },
  "services.buildStatusCreated": {
    message: "В очереди",
    description: "Build Source build status badge: created/queued",
  },
  "services.buildStatusInProgress": {
    message: "Сборка",
    description: "Build Source build status badge: in_progress",
  },
  "services.buildStatusSucceeded": {
    message: "Успешно",
    description: "Build Source build status badge: succeeded",
  },
  "services.buildStatusFailed": {
    message: "Ошибка",
    description: "Build Source build status badge: failed",
  },
  "services.buildStatusCanceled": {
    message: "Отменено",
    description: "Build Source build status badge: canceled",
  },
  "services.navJobs": {
    message: "Разовые задания",
    description:
      "Service-detail nav item: Render's One-Off Jobs page, under Manage (w6/m999)",
  },
  "services.jobsEmptyTitle": {
    message: "Разовые задания",
    description:
      "Title of the One-Off Jobs page's empty state (Render's words, w6/m999)",
  },
  "services.jobsEmptyDescription": {
    message:
      "Запускайте отдельные действия на основе последнего образа сборки этого сервиса.",
    description:
      "First sentence of the One-Off Jobs empty state, before its Learn more link (Render's words, w6/m999)",
  },
  "services.jobsLearnMore": {
    message: "Подробнее.",
    description:
      "Link in the One-Off Jobs empty state to the docs (Render's words, w6/m999)",
  },
  "services.jobsEmptyLine": {
    message: "Для этого сервиса ({type}) нет разовых заданий.",
    description:
      "Second line of the One-Off Jobs empty state; {type} is the service type's name in lower case (Render's words, w6/m999)",
  },
  "services.jobsLoadFailed": {
    message: "Не удалось загрузить разовые задания этого сервиса ({type}).",
    description:
      "Warning on the One-Off Jobs page when the list could not be read; {type} is the service type's name (Render's words, w6/m999)",
  },
  "services.jobsThisService": {
    message: "сервиса",
    description:
      "The word for the service while its type is not known yet, in services.jobsLoadFailed (w6/m999)",
  },
  "services.jobsMore": {
    message: "Хотите увидеть больше разовых заданий? Получите их через {link}.",
    description:
      "Note under a full page of 100 jobs (Render's words, w6/m999); {link} is a link whose text is services.jobsMoreLink",
  },
  "services.jobsMoreLink": {
    message: "API",
    description:
      "Link text inside services.jobsMore, to the list-jobs API docs (w6/m999)",
  },
  "services.jobStatusPending": {
    message: "Ожидает",
    description:
      "One-off job status badge: created, not started (Render's words, w6/m999)",
  },
  "services.jobStatusRunning": {
    message: "Выполняется",
    description:
      "One-off job status badge: started, not finished (Render's words, w6/m999)",
  },
  "services.jobStatusSucceeded": {
    message: "Выполнено",
    description:
      "One-off job status badge: finished with exit 0 (Render's words, w6/m999)",
  },
  "services.jobStatusFailed": {
    message: "Ошибка",
    description:
      "One-off job status badge: finished with an error (Render's words, w6/m999)",
  },
  "services.jobStatusCanceled": {
    message: "Отменено",
    description: "One-off job status badge: canceled (Render's words, w6/m999)",
  },
  "services.jobStatusUnknown": {
    message: "Неизвестно",
    description:
      "One-off job status badge: finished with a status the page does not know (Render's words, w6/m999)",
  },
  "services.jobFieldId": {
    message: "ID задания",
    description:
      "Label of a one-off job's id in its open row (Render's words, w6/m999)",
  },
  "services.jobFieldPlan": {
    message: "ID плана",
    description:
      "Label of a one-off job's plan id in its open row (Render's words, w6/m999)",
  },
  "services.jobFieldCommand": {
    message: "Команда запуска",
    description:
      "Label of a one-off job's start command in its open row (Render's words, w6/m999)",
  },
  "services.jobFieldCreated": {
    message: "Создано",
    description:
      "Label of when a one-off job was created in its open row (Render's words, w6/m999)",
  },
  "services.jobFieldStarted": {
    message: "Запущено",
    description:
      "Label of when a one-off job started in its open row (Render's words, w6/m999)",
  },
  "services.jobFieldFinished": {
    message: "Завершено",
    description:
      "Label of when a one-off job finished in its open row (Render's words, w6/m999)",
  },
  "services.jobErrorTitle": {
    message: "Ошибка",
    description:
      "Label of the critical notice above a failed one-off job's logs, carrying the job's failure reason (Render's word, w6/265)",
  },
  "services.jobLogsExpired_one": {
    message: "Логи задач хранятся только {count} день.",
    description:
      "Notice in a one-off job's open row in place of its logs when the job is older than the workspace plan's log retention; count is that plan's days (w6/265, after Render's 7-day notice)",
  },
  "services.jobLogsExpired_few": {
    message: "Логи задач хранятся только {count} дня.",
    description:
      "Notice in a one-off job's open row in place of its logs when the job is older than the workspace plan's log retention; count is that plan's days (w6/265, after Render's 7-day notice)",
  },
  "services.jobLogsExpired_many": {
    message: "Логи задач хранятся только {count} дней.",
    description:
      "Notice in a one-off job's open row in place of its logs when the job is older than the workspace plan's log retention; count is that plan's days (w6/265, after Render's 7-day notice)",
  },
  "services.jobLogsExpired_other": {
    message: "Логи задач хранятся только {count} дня.",
    description:
      "Notice in a one-off job's open row in place of its logs when the job is older than the workspace plan's log retention; count is that plan's days (w6/265, after Render's 7-day notice)",
  },
  "services.jobLogsExpiredStreams": {
    message:
      "Используйте {link}, чтобы отправлять логи своему провайдеру логирования в реальном времени.",
    description:
      "Second sentence of the expired-logs notice in a one-off job's open row, after Render's 'Use Log Streams to ship logs in real time to your logging provider.' (w2/m1102); {link} is services.jobLogsExpiredStreamsLink, linking /observability#log-streams",
  },
  "services.jobLogsExpiredStreamsLink": {
    message: "потоки логов",
    description:
      "Link text inside services.jobLogsExpiredStreams: Render's name for the Log Streams page",
  },
  "services.jobCopyFailed": {
    message: "Не удалось скопировать в буфер обмена.",
    description: "Toast when copying a one-off job's field failed (w6/m999)",
  },
  "services.upgradeJobsTitle": {
    message: "Включить разовые задания",
    description:
      "Title of the upgrade dialog a Free service's One-Off Jobs tab opens (Render's \"Enable One-Off Jobs\", w6/m999)",
  },
  "services.upgradeJobsUnsupported": {
    message: "Разовые задания не поддерживаются на бесплатных тарифах.",
    description:
      "Why a Free service has no one-off jobs, the first sentence of the One-Off Jobs tab's upgrade dialog (Render's words, w6/m999); fills {unsupported} in services.upgradeBody",
  },
  "services.upgradeIncludesJobs": {
    message: "Разовые задания",
    description:
      'List line in the upgrade dialog: Starter can run one-off jobs (Render\'s "One-off jobs", w6/m999)',
  },
};

export default ruServices;

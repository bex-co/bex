const ruServices: Record<string, string> = {
  "services.protectedConfirmationTitle":
    "Подтверждение для защищённого окружения",
  "services.protectedConfirmationBody":
    "Сервис «{name}» относится к защищённому окружению. Чтобы продолжить, введите точную команду sudo, полученную от bex-api.",
  "services.protectedConfirmationPrompt":
    "Введите {phrase} ниже для подтверждения.",
  "services.connect": "Подключиться",
  "services.connectSSH": "SSH",
  "services.openBrowserTerminal": "Открыть терминал в браузере",
  "services.connectInternal": "Внутренний",
  "services.connectInternalLead":
    "Все ваши сервисы bex в этом рабочем пространстве могут взаимодействовать друг с другом по частной сети, если окружение не блокирует трафик через свою границу.",
  "services.connectInternalFreeNote":
    "Бесплатные Web Service не могут принимать трафик из приватной сети. Перейдите на платный тариф, чтобы использовать внутренний адрес.",
  "services.headerServiceAddress": "Адрес сервиса",
  "services.openPorts": "Открытые порты",
  "services.openPortsPrimary": "основной",
  "services.internalCopy": "Копировать внутренний адрес",
  "services.internalCopied": "Внутренний адрес скопирован",
  "services.internalCopyError": "Не удалось скопировать внутренний адрес",
  "services.sshCopy": "Копировать команду SSH",
  "services.sshCopied": "Команда SSH скопирована",
  "services.sshCopyError": "Не удалось скопировать команду SSH",
  "services.sshUnavailable": "SSH недоступен",
  "services.sshUnavailableHint":
    "SSH требует работающего платного Web Service, Private Service или Background Worker и активного шлюза.",
  "services.sshUnavailableSuspended":
    "Этот сервис приостановлен. Возобновите его, чтобы подключаться по SSH.",
  "services.sshUnavailableSuspendedFree":
    "Этот сервис приостановлен, а для SSH нужен платный тариф вычислений. Возобновление восстановит трафик, но бесплатные сервисы по-прежнему не включают доступ к оболочке.",
  "services.sshUnavailableSuspendedUnpaid":
    "Этот сервис приостановлен, а для SSH нужен платный тариф вычислений. Возобновление восстановит трафик, но доступ к оболочке по-прежнему требует платного плана.",
  "services.sshUnavailableFree":
    "Для SSH нужен платный тариф вычислений. Бесплатные сервисы не включают доступ к оболочке.",
  "services.sshUnavailablePendingPaidPlan":
    "Для SSH нужен платный тариф вычислений, а этот сервис пока работает на Free. Выполните деплой, чтобы применить сохранённый тариф.",
  "services.sshUnavailableApplyingPaidPlan":
    "Для SSH нужен платный тариф вычислений, а этот сервис пока работает на Free. Сохранённый тариф вступит в силу, когда завершится текущий деплой.",
  "services.sshRemedyResume": "Возобновить сервис",
  "services.sshRemedyChangePlan": "Изменить тариф вычислений",
  "services.shellDescription":
    "Откройте оболочку на работающем инстансе сервиса из вашего терминала.",
  "services.upgradeShellTitle": "Включить доступ к оболочке",
  "services.upgradeDiskTitle": "Включить доступ к диску",
  "services.upgradeDescription": "Улучшите инстанс и получите от bex больше.",
  "services.upgradeShellUnsupported":
    "Оболочка недоступна на бесплатных тарифах вычислений.",
  "services.upgradeDiskUnsupported":
    "Диски недоступны на бесплатных тарифах вычислений.",
  "services.upgradeBody":
    "{unsupported} Переход на тариф вычислений {plan} также включает:",
  "services.upgradeIncludesZeroDowntime": "Работу без простоя",
  "services.upgradeIncludesShell": "Веб-оболочку и доступ по SSH",
  "services.upgradeIncludesDisks": "Постоянные диски",
  "services.upgradeIncludesScaling": "Масштабирование",
  "services.upgradeReview": "Посмотреть варианты улучшения",
  "services.upgradeBadgeNotice": "{link}, чтобы использовать эту функцию.",
  "services.upgradeBadgeLink": "Улучшите тариф вычислений",
  "services.shellSampleWelcome": "Добро пожаловать в bex Shell.",
  "services.shellSampleIntro": "Вот что можно делать в оболочке:",
  "services.shellSampleInteract": "Удалённо работать со своим сервисом",
  "services.shellSampleCareful":
    "Осторожно, астронавт! Вы находитесь в рабочей производственной среде.",
  "services.shellManageKeys": "Управление публичными SSH-ключами",
  "services.shellUnavailableTitle": "Доступ к оболочке недоступен",
  "services.shellUnavailableBody":
    "Для доступа к оболочке нужны работающий платный Web Service, Private Service или Background Worker и активный SSH-шлюз.",
  "services.shellWebTitle": "Веб-оболочка",
  "services.shellHeaderCommand": "Команда SSH:",
  "services.shellHeaderWithoutSsh":
    "Выполняйте команды внутри сервиса без настройки SSH.",
  "services.shellHeaderNeedsKey": "{intro} Чтобы SSH стал доступен, {link}",
  "services.shellHeaderAddKeyLink": "добавьте публичный SSH-ключ.",
  "services.shellHeaderRedeploy":
    "{intro} Разверните сервис заново, чтобы включить доступ по {link}.",
  "services.shellHeaderCronRedeploy":
    "{intro} Разверните Cron Job заново, чтобы включить доступ к оболочке.",
  "services.shellHeaderOffline":
    "{intro} Подключение по {link} возможно только к запущенному сервису. Сейчас ваш сервис не запущен.",
  "services.shellNoRunningInstance": "У сервиса пока нет запущенного инстанса.",
  "services.shellConnecting": "Подключение…",
  "services.shellStillConnecting": "Подключение всё ещё идёт…",
  "services.shellReconnecting": "Повторное подключение…",
  "services.shellDisconnected": "Соединение с оболочкой прервано.",
  "services.shellExited": "Оболочка завершилась.",
  "services.shellExitedWithCode": "Оболочка завершилась с кодом {code}.",
  "services.shellNoShell":
    "В этом образе нет /bin/sh, поэтому оболочку нельзя запустить.",
  // "New shell", without the verb: the button shares one line with the end
  // line, and "Запустить новую оболочку" left it no room on a phone (w1/252).
  "services.shellStartNew": "Новая оболочка",
  "services.shellMinimize": "Свернуть",
  "services.shellConnect": "Запустить оболочку",
  "services.shellErrorGeneric": "Не удалось запустить оболочку.",
  "services.shellErrorUnavailable":
    "Оболочка в браузере не включена на этой платформе. Используйте команду SSH выше.",
  "services.shellAccessLimited": "Доступ к оболочке ограничен",
  "services.shellRefusedForbidden":
    "У вас нет прав на открытие оболочки для этого сервиса.",
  "services.shellRefusedGeneric":
    "Не удалось запустить оболочку. Обновите страницу или снова разверните сервис вручную.",
  "services.shellRefusedError": "Ошибка: {message}",
  "services.shellInstanceLabel": "Инстанс",
  "services.shellInstancePickerLabel": "Выберите инстанс",
  "services.shellInstanceOnlyOne":
    "У этого сервиса только один инстанс. Если масштабировать сервис, по SSH можно будет подключаться к разным инстансам.",
  "services.shellInstanceUnavailable": "{instance} недоступен.",
  "services.shellInstanceConnected": "Теперь вы подключены к {instance}.",
  "services.actions": "Действия",
  "services.statTotal": "Всего сервисов",
  "services.statRunning": "Работают",
  "services.statSuspended": "Приостановлены",
  "services.cardTitle": "Сервисы",
  "services.colName": "Название",
  "services.colStatus": "Статус",
  "services.colUrl": "URL",
  "services.colBlueprintName": "Название в Blueprint",
  "services.blueprintNameHelp":
    "Используйте это неизменяемое название в services[].name в манифесте Blueprint. Отображаемые названия и публичные имена хостов могут отличаться.",
  "services.colSlug": "Slug",
  "services.instancesSuspended": "0 ({n} после возобновления)",
  "services.instancesSleeping": "0 ({n} после пробуждения)",
  "services.colInstances": "Инстансы",
  "services.colRevision": "Ревизия",
  "services.colCreated": "Создан",
  "services.colActions": "Действия",
  "services.statusRunning": "Работает",
  "services.statusSuspended": "Приостановлен",
  "services.statusSleeping": "Спит",
  "services.undeployedChangesSuspendedHint":
    "Сохранённые изменения ещё не применены. Возобновите сервис, затем выполните деплой, чтобы применить их.",
  "services.undeployedChangesHint":
    "Сохранённые изменения ещё не применены. Выполните обычный деплой, чтобы применить их.",
  "services.undeployedChangesApplyingHint":
    "Сохранённые изменения вступят в силу, когда завершится текущий деплой.",
  "services.undeployedChangesOverrideHint":
    "Этот деплой запускает {running}, выбранный для него. Сохранённый образ — {saved}; обычный деплой вернётся к нему.",
  "services.statusSleepingHint":
    "Спит для экономии ресурсов — проснётся при следующем запросе к публичному URL.",
  "services.statusPending": "В ожидании",
  "services.statusBuilding": "Сборка",
  "services.statusDeploying": "Деплой",
  "services.statusCanceled": "Отменён",
  "services.statusDeleting": "Удаление",
  "services.statusFailed": "Ошибка",
  "services.statusUnknown": "Неизвестно",
  "services.actionsMenu": "Действия для {name}",
  "services.actionResume": "Возобновить",
  "services.actionRestart": "Перезапустить",
  "services.confirmRestartTitle": "Перезапустить {name}?",
  "services.confirmRestartBody":
    "{name} перезапустится на коммите или образе, которые работают сейчас. Отправленные позже коммиты не развёртываются. Новые инстансы заменят старые, когда станут работоспособными.",
  "services.confirmCancel": "Отменить",
  "services.toastResumed": "Сервис {name} возобновлён.",
  "services.toastResumeError":
    "При возобновлении {name} произошла ошибка. Попробуйте ещё раз.",
  "services.toastRestartSuccess": "Перезапускаем {name}…",
  "services.toastError": "Не удалось обновить {name}. Попробуйте ещё раз.",
  "services.errorTitle": "Не удалось загрузить сервисы",
  "services.errorBody":
    "Запрос к bex-api не удался. Проверьте подключение и повторите попытку.",
  "services.emptyTitle": "Сервисов пока нет",
  "services.emptyBody":
    "Разверните своё первое приложение, и оно появится здесь.",
  "services.headerServiceId": "ID сервиса:",
  "services.headerServicePhase": "Сервис",
  "services.headerLatestDeploy": "Последний деплой",
  "services.headerDeployInstances": "Инстансы:",
  "services.headerDeployInstance": "Инстанс:",
  "services.headerRuntime": "Среда выполнения",
  "services.headerMoreFacts": "Сведения",
  "services.headerLastRun": "Последний успешный запуск",
  "services.headerLastRunUtc": "UTC: {time}",
  "services.headerRuns": "Запускает",
  "services.headerRunsDockerCmd": "{cmd} из {dockerfile}",
  "services.headerNoSuccessfulRuns": "Успешных запусков пока нет.",
  "services.suspendedNoticeManual": "Приостановлен вручную",
  "services.suspendedNoticeByYou": "Приостановлен вами",
  "services.suspendedNoticeTitle": "Приостановлен",
  "services.suspendedNoticeByPlatform": "Приостановлен bex",
  "services.suspendedNoticeCrashLoop":
    "Этот сервис приостановлен из-за повторяющихся сбоев",
  "services.suspendedNoticeBody":
    "За приостановленные сервисы плата не взимается.",
  "services.suspendedNoticeResume": "Возобновить сервис",
  "services.suspendedNoticeCrashLoopBody":
    "Ваш сервис несколько раз сообщил о сбоях за 24 часа, поэтому мы автоматически приостановили его, чтобы остановить списание платы за использование. Изучите логи сервиса, чтобы диагностировать проблему. Устранив её, вы можете возобновить сервис и с помощью ручного деплоя выполнить «{link}». Если у вас есть вопросы, {support}.",
  "services.suspendedNoticeViewLogs": "Открыть логи сервиса",
  "services.suspendedNoticeResumeType": "Возобновить {type}",
  "services.suspendedNoticeFreeUsage":
    "Достигнут лимит бесплатного использования",
  "services.suspendedNoticeFreeUsageBody":
    "Сервис приостановлен до следующего расчётного периода. Чтобы возобновить его сразу, повысьте его тариф вычислений.",
  "services.suspendedNoticeUpgradePlan": "Повысить тариф вычислений",
  "services.suspendedNoticeHighEgress": "Сервис приостановлен",
  "services.suspendedNoticeHighEgressBody":
    "Сервис приостановлен из-за большого объёма трафика, инициированного сервисом. Чтобы возобновить его сразу, повысьте его тариф вычислений.",
  "services.suspendedNoticeBandwidth": "Сервис приостановлен bex",
  "services.suspendedNoticeBandwidthBody":
    "Сервис приостановлен, потому что вы израсходовали весь трафик рабочего пространства Hobby",
  "services.headerCopyServiceId": "Копировать ID сервиса",
  "services.headerCopyUrl": "Копировать URL сервиса",
  "services.headerMoreUrls": "Показать другие URL",
  "services.headerMoreUrlsList": "Другие URL",
  "services.headerInternalAddress": "Внутренний адрес",
  "services.headerInternalAddresses": "Внутренние адреса",
  "services.headerInternalAddressHelp":
    "Частное значение host:port для подключения к этому сервису.",
  "services.headerInternalAddressesHelp":
    "Частные значения host:port для подключения к этому сервису.",
  "services.headerInternalAddressesShowMore": "Показать ещё {count}",
  "services.headerInternalAddressesShowLess": "Показать меньше",
  "services.headerCopied": "Скопировано в буфер обмена",
  "services.headerCopyError": "Не удалось скопировать в буфер обмена",
  "services.navLogs": "Логи",
  "services.navMetrics": "Метрики",
  "services.navRedirects": "Редиректы/Рерайты",
  "services.navHeaders": "Заголовки",
  "services.scalingTitle": "Автомасштабирование",
  "services.autoscaleMinInstances": "Минимум инстансов",
  "services.autoscaleMaxInstances": "Максимум инстансов",
  "services.scalingEnabled": "Включить автомасштабирование",
  "services.scalingMinInstances": "Мин. инстансов",
  "services.scalingMaxInstances": "Макс. инстансов",
  "services.scalingTargetCPU": "Целевой CPU, %",
  "services.scalingTargetMemory": "Целевая память, %",
  "services.scalingValidationMinMax":
    "Мин. число инстансов не должно превышать макс. число.",
  "services.scalingSave": "Сохранить",
  "services.scalingSaved": "Настройки автомасштабирования сохранены.",
  "services.scalingDisabled": "Автомасштабирование отключено.",
  "services.scalingError": "Не удалось обновить настройки автомасштабирования.",
  "services.scalingDescription":
    "Автоматически увеличивайте или уменьшайте масштаб этого сервиса в зависимости от загрузки CPU и памяти.",
  "services.scalingOn": "Автомасштабирование включено",
  "services.scalingPaidOnly":
    "Автомасштабирование доступно на платных тарифах. Перейдите на платный тариф, чтобы включить его.",
  "services.computePlanPendingDeploy":
    "Сейчас работает тариф {runningPlan}. Тариф {savedPlan} вступит в силу при следующем деплое.",
  "services.computePlanApplyingDeploy":
    "Сейчас работает тариф {runningPlan}. Тариф {savedPlan} вступит в силу, когда завершится текущий деплой.",
  "services.scalingPendingPaidDeploy":
    "Этот сервис всё ещё работает на тарифе Free. Выполните деплой сохранённого вычислительного тарифа, чтобы включить автомасштабирование.",
  "services.scalingApplyingPaidDeploy":
    "Этот сервис всё ещё работает на тарифе Free. Сохранённый вычислительный тариф вступит в силу, когда завершится текущий деплой.",
  "services.scalingPendingFreeDeploy":
    "Понижение до тарифа Free сохранено для следующего деплоя. Автомасштабирование недоступно на тарифе Free.",
  "services.scalingApplyingFreeDeploy":
    "Понижение до тарифа Free вступит в силу, когда завершится текущий деплой. Автомасштабирование недоступно на тарифе Free.",
  "services.scalingManualPendingPaidDeploy":
    "Этот сервис всё ещё работает на одном инстансе Free. Выполните деплой сохранённого вычислительного тарифа, чтобы масштабировать сервис до нескольких инстансов.",
  "services.scalingManualApplyingPaidDeploy":
    "Этот сервис всё ещё работает на одном инстансе Free. Масштабировать его до нескольких инстансов можно будет, когда завершится текущий деплой.",
  "services.scalingManualPendingFreeDeploy":
    "Понижение до тарифа Free сохранено для следующего деплоя. Масштабирование более чем до одного инстанса недоступно, пока ожидается переход на Free.",
  "services.scalingManualApplyingFreeDeploy":
    "Понижение до тарифа Free вступит в силу, когда завершится текущий деплой. Масштабирование более чем до одного инстанса недоступно, пока ожидается переход на Free.",
  "services.scalingPaidOnlyInactive":
    "Настройки автомасштабирования сохранены, но на бесплатном тарифе не действуют. Они вступят в силу, когда сервис перейдёт на платный тариф. Выключите автомасштабирование, чтобы удалить сохранённые настройки.",
  "services.scalingProPlanOnly":
    "Автомасштабирование доступно на тарифе рабочего пространства Pro и выше. Это рабочее пространство на тарифе Hobby.",
  "services.scalingProPlanOnlyRunning":
    "Для автомасштабирования нужен тариф рабочей области Pro или выше. Отключите активное правило ниже, чтобы вернуться к заданному вручную числу экземпляров.",
  "services.scalingMetricsUnavailableTitle":
    "Автомасштабирование приостановлено: метрики загрузки недоступны",
  "services.scalingMetricsUnavailableBody":
    "Сервис сохраняет текущее число инстансов, пока снова нельзя будет считать загрузку CPU и памяти. Ваши настройки автомасштабирования сохранены.",
  "services.scalingOff": "Автомасштабирование выключено",
  "services.scalingInstancesTitle": "Количество инстансов",
  "services.scalingInstancesHint":
    "bex масштабирует количество инстансов этого сервиса в заданном вами диапазоне.",
  "services.scalingRunningInstances_one": "Сейчас запущен: {count} инстанс",
  "services.scalingRunningInstances_few": "Сейчас запущено: {count} инстанса",
  "services.scalingRunningInstances_many": "Сейчас запущено: {count} инстансов",
  "services.scalingRunningInstances_other": "Сейчас запущено: {count} инстанса",
  "services.scalingCPUTitle": "Целевая загрузка CPU",
  "services.scalingCPUHint":
    "Если средняя загрузка CPU заметно выше или ниже этого значения, bex соответственно добавляет или убирает инстансы.",
  "services.scalingMemoryTitle": "Целевая загрузка памяти",
  "services.scalingMemoryHint":
    "Если средняя загрузка памяти заметно выше или ниже этого значения, bex соответственно добавляет или убирает инстансы.",
  "services.scalingCancel": "Отменить",
  "services.scalingSaveChanges": "Сохранить изменения",
  "services.scalingDisableConfirmTitle": "Отключить автомасштабирование?",
  "services.scalingDisableConfirmBody":
    "Ваш сервис будет работать на фиксированном числе инстансов, заданном в разделе «Ручное масштабирование».",
  "services.scalingDisableConfirmAction": "Отключить",
  "services.scalingEnableConfirmTitle": "Включить автомасштабирование?",
  "services.scalingEnableConfirmBody":
    "Когда сервис масштабируется вверх, каждый работающий инстанс использует тот же тариф вычислений и оплачивается соответственно.",
  "services.scalingEnableConfirmAction": "Включить",
  "services.scalingDisableCPUConfirmBody":
    "Отключение автомасштабирования по CPU полностью отключит автомасштабирование этого сервиса. Вы уверены?",
  "services.scalingDisableMemoryConfirmBody":
    "Отключение автомасштабирования по памяти полностью отключит автомасштабирование этого сервиса. Вы уверены?",
  "services.scalingManualTitle": "Ручное масштабирование",
  "services.scalingManualDescription":
    "Запускайте несколько инстансов с автоматической балансировкой нагрузки. Все инстансы используют один тариф вычислений и оплачиваются соответственно.",
  "services.scalingManualDescriptionFree":
    "Бесплатные сервисы работают на одном инстансе. Перейдите на платный тариф, чтобы запускать несколько инстансов с балансировкой нагрузки.",
  "services.scalingManualInstances": "Инстансы",
  "services.scalingDiskUnsupported":
    "Масштабирование не поддерживается для серверов с дисками.",
  "services.scalingDiskChangeSettings": "Изменить настройки диска",
  "services.scalingMetricsTitle": "Недавние метрики",
  "services.scalingMetricsNote": "Показаны метрики за последние 48 часов.",
  "services.scalingMetricsNoteWindow": "Показаны метрики за {window}.",
  "services.scalingMetricsViewAll": "Все метрики.",
  "services.scalingMetricsMemory": "Средняя загрузка памяти",
  "services.scalingMetricsCPU": "Средняя загрузка CPU",
  "services.scalingMetricsAcross": "По всем инстансам",
  "services.scalingMetricsEmpty": "Нет данных за последние 48 часов",
  "services.navEnvironment": "Окружение",
  "services.envTitle": "Переменные окружения",
  "services.envDescription":
    "Задавайте конфигурацию и секреты для окружения, а затем читайте эти значения из своего кода.",
  "services.envColKey": "Ключ",
  "services.envColValue": "Значение",
  "services.envShowMore": "Показать больше",
  "services.envShowLess": "Показать меньше",
  "services.envManifestManaged": "Управляется Blueprint",
  "services.envManifestManagedBody":
    "Эта переменная объявлена в render.yaml сервиса. Её можно изменить здесь, но следующая синхронизация Blueprint вернёт значение из файла.",
  "services.envShowSecret": "Показать секрет",
  "services.envShowSecretOne": "Показать секрет для {name}",
  "services.envHideSecret": "Скрыть секрет",
  "services.envHideSecretOne": "Скрыть секрет для {name}",
  "services.envCopyValue": "Копировать значение",
  "services.envCopyValueOne": "Копировать значение для {name}",
  "services.envRevealError": "Не удалось загрузить значение.",
  "services.envEmptyTitle": "Нет переменных окружения",
  "services.envEmptyBody": "Добавьте переменную, чтобы настроить этот сервис.",
  "services.envUnavailableTitle": "Переменные окружения недоступны",
  "services.envUnavailableBody":
    "Хранилище секретов не настроено для этого развёртывания.",
  "services.envForbiddenTitle": "Нет доступа",
  "services.envForbiddenBody":
    "У вас нет прав просматривать переменные окружения этого сервиса.",
  "services.envErrorTitle": "Не удалось загрузить переменные окружения",
  "services.envErrorBody": "Что-то пошло не так. Попробуйте ещё раз.",
  "services.envAdd": "Добавить переменную",
  "services.envExport": "Экспортировать",
  "services.envExportSuccess": "Файл {file} скачан",
  "services.envExportError":
    "Не удалось экспортировать окружение целиком. Файл не скачан.",
  "services.envEdit": "Изменить",
  "services.envDelete": "Удалить",
  "services.envValueFor": "Значение для {name}",
  "services.envDeleteOne": "Удалить {name}",
  "services.envSave": "Сохранить",
  "services.envCancel": "Отменить",
  "services.envKeyPlaceholder": "NAME_OF_VARIABLE",
  "services.envValuePlaceholder": "значение",
  "services.envGenerate": "Сгенерировать",
  "services.envGeneratePlaceholder":
    "Будет безопасно сгенерировано при сохранении",
  "services.envInvalidKey":
    "Используйте до 253 букв, цифр, точек, дефисов и подчёркиваний; не '.' и не начиная с '..'.",
  "services.envKeyRule":
    "Ключи переменных окружения могут содержать только латинские буквы, цифры, '_', '-' или '.' и не должны начинаться с цифры.",
  "services.envKeySingle":
    "Ключ не может состоять из одного символа подчёркивания или одной точки.",
  "services.envDeleteConfirmTitle": "Удалить {key}?",
  "services.envDeleteConfirmBody":
    "Сервис будет повторно развёрнут без этой переменной.",
  "services.envRolloutNote":
    "Сервис разворачивается заново, чтобы применить изменение.",
  "services.envSaveSuccess": "{key} сохранена",
  "services.envSaveError": "Не удалось сохранить {key}",
  "services.envDeleteSuccess": "{key} удалена",
  "services.envDeleteError": "Не удалось удалить {key}",
  "services.secretFilesTitle": "Секретные файлы",
  "services.secretFilesDescription":
    "Храните текстовые файлы с секретными данными (например, файл .env или закрытый ключ). Они доступны во время сборки и выполнения из корневого каталога приложения или по пути /etc/secrets/<имя-файла>.",
  "services.secretFilesDescriptionBuild":
    "Храните текстовые файлы с секретными данными (например, файл .env или закрытый ключ). Они доступны во время сборки из корневого каталога приложения или по пути /etc/secrets/<имя-файла>.",
  "services.secretFilesDescriptionRuntime":
    "Храните текстовые файлы с секретными данными (например, файл .env или закрытый ключ). Они доступны во время выполнения из корневого каталога приложения или по пути /etc/secrets/<имя-файла>.",
  "services.secretFileColName": "Имя файла",
  "services.secretFileColContent": "Содержимое",
  "services.secretFileLoadError":
    "Не удалось загрузить содержимое этого секретного файла.",
  "services.secretFileRevealError":
    "Не удалось загрузить содержимое этого секретного файла. Закройте диалог и попробуйте ещё раз.",
  "services.secretFilesEmptyTitle": "Нет секретных файлов",
  "services.secretFilesEmptyBody":
    "Добавьте файл, чтобы смонтировать секретное содержимое в этот сервис.",
  "services.secretFilesUnavailableTitle": "Секретные файлы недоступны",
  "services.secretFilesUnavailableBody":
    "Хранилище секретов не настроено для этого развёртывания.",
  "services.secretFilesForbiddenTitle": "Нет доступа",
  "services.secretFilesForbiddenBody":
    "У вас нет прав просматривать секретные файлы этого сервиса.",
  "services.secretFilesErrorTitle": "Не удалось загрузить секретные файлы",
  "services.secretFilesErrorBody": "Что-то пошло не так. Попробуйте ещё раз.",
  "services.secretFileAdd": "Добавить секретный файл",
  "services.secretFileNamePlaceholder": "filename.ext",
  "services.secretFileContentPlaceholder": "содержимое файла",
  "services.secretFileInvalidName":
    "Используйте до 253 букв, цифр, точек, дефисов и подчёркиваний; не '.' и не '..'.",
  "services.secretFileNameRule":
    "Имена файлов могут содержать только латинские буквы, цифры, '_', '-' или '.' и должны начинаться с буквы или '.'.",
  "services.secretFileDeleteConfirmTitle": "Удалить {name}?",
  "services.secretFileDeleteConfirmBody":
    "Сервис будет повторно развёрнут без этого файла.",
  "services.secretFileSaveSuccess": "{name} сохранён",
  "services.secretFileSaveError": "Не удалось сохранить {name}",
  "services.secretFileDeleteSuccess": "{name} удалён",
  "services.secretFileDeleteError": "Не удалось удалить {name}",
  "services.envGroupsTitle": "Группы окружения",
  "services.envGroupsDescription":
    "Переиспользуемые наборы переменных окружения и секретных файлов, которые можно привязать к этому и другим сервисам.",
  "services.envGroupsEmptyTitle": "Нет групп окружения",
  "services.envGroupsEmptyBody":
    "Создайте группу, чтобы делиться конфигурацией между сервисами.",
  "services.envGroupsUnavailableTitle": "Группы окружения недоступны",
  "services.envGroupsUnavailableBody":
    "Хранилище секретов не настроено для этого развёртывания.",
  "services.envGroupsForbiddenTitle": "Нет доступа",
  "services.envGroupsForbiddenBody":
    "У вас нет прав просматривать группы окружения.",
  "services.envGroupsErrorTitle": "Не удалось загрузить группы окружения",
  "services.envGroupsErrorBody": "Что-то пошло не так. Попробуйте ещё раз.",
  "services.envGroupCreateSubmit": "Создать",
  "services.envGroupNamePlaceholder": "group-name",
  "services.envGroupNameLabel": "Название группы",
  "services.envGroupInvalidName": "Введите название группы.",
  "services.envGroupLinked": "Привязана",
  "services.envGroupWorkspaceScope": "Рабочее пространство",
  "services.envGroupOutOfScope":
    "Область действия — {groupScope}, но этот сервис находится в {serviceScope} — её переменные и файлы всё равно применяются.",
  "services.envGroupOutOfScopeNoEnvironment":
    "Область действия — {groupScope}, но у этого сервиса нет окружения — её переменные и файлы всё равно применяются.",
  "services.envGroupEmptyContents": "Пока нет переменных и файлов.",
  "services.envGroupKeyOverridden":
    "Переопределена собственной переменной окружения {key} этого сервиса",
  "services.envGroupFileOverridden":
    "Переопределён собственным секретным файлом {name} этого сервиса",
  "services.envGroupKeyShadowedByGroup":
    "Переопределено группой {group}, созданной позже",
  "services.envGroupFileShadowedByGroup":
    "Переопределено группой {group}, созданной позже",
  "services.envGroupOverriddenNote":
    "Зачёркнутые ключи переопределены собственными переменными окружения этого сервиса.",
  "services.envGroupLink": "Привязать",
  "services.envGroupUnlink": "Отвязать",
  "services.envGroupUnlinkAria": "Отвязать {name}",
  "services.envGroupLinkChoiceAria": "{choice}: {name}",
  "services.envGroupLinkOptionsAria": "Другие способы привязать {name}",
  "services.envGroupUnlinkOptionsAria": "Другие способы отвязать {name}",
  "services.envGroupUnlinkConfirmTitle": "Отвязать группу окружения",
  "services.envGroupUnlinkConfirmBody":
    "Вы уверены, что хотите отвязать {name}?",
  "services.linkChoiceRebuildDeploy": "Привязать, пересобрать и развернуть",
  "services.linkChoiceDeploy": "Привязать и развернуть",
  "services.linkChoiceRebuild": "Привязать и пересобрать",
  "services.linkChoiceRebuildApply":
    "Привязать, пересобрать и применить при следующем запуске",
  "services.linkChoiceApply": "Привязать и применить при следующем запуске",
  "services.linkChoiceOnly": "Только привязать",
  "services.unlinkChoiceRebuildDeploy": "Отвязать, пересобрать и развернуть",
  "services.unlinkChoiceDeploy": "Отвязать и развернуть",
  "services.unlinkChoiceRebuild": "Отвязать и пересобрать",
  "services.unlinkChoiceRebuildApply":
    "Отвязать, пересобрать и применить при следующем запуске",
  "services.unlinkChoiceApply": "Отвязать и применить при следующем запуске",
  "services.unlinkChoiceOnly": "Только отвязать",
  "services.envGroupDelete": "Удалить",
  "services.envGroupDeleteConfirmTitle": "Удалить {name}?",
  "services.envGroupDeleteConfirmBody":
    "Группа будет убрана из всех сервисов, к которым она привязана. Это действие нельзя отменить.",
  "services.envGroupCreateSuccess": "{name} создана",
  "services.envGroupCreateError": "Не удалось создать {name}",
  "services.envGroupDeleteSuccess": "Группа удалена",
  "services.envGroupDeleteError": "Не удалось удалить группу",
  "services.envGroupLinkSuccess": "Группа привязана",
  "services.envGroupLinkError": "Не удалось привязать группу",
  "services.envGroupUnlinkSuccess": "Группа отвязана",
  "services.envGroupUnlinkError": "Не удалось отвязать группу",
  "services.navSettings": "Настройки",
  "services.settingsNavigation": "Разделы настроек",
  "services.settingsDescription":
    "Настройте название этого сервиса, размер инстанса и другие параметры.",
  "services.generalTitle": "Общие",
  "services.dataCenterHint":
    "Где работает ваш сервис. Все ресурсы bex работают в этом дата-центре, независимо от региона, указанного при создании.",
  "services.editRowSave": "Сохранить изменения",
  "services.editRowCancel": "Отменить",
  "services.editRowOptional": "Необязательно",
  "services.displayNameLabel": "Название сервиса",
  "services.displayNameHint":
    "ID сервиса остаётся {id}; URL и инфраструктура не меняются.",
  "services.displayNameEdit": "Изменить название сервиса",
  "services.displayNameSuccess": "Сервис переименован в «{name}».",
  "services.displayNameCleared": "Пользовательское название сервиса сброшено.",
  "services.displayNameRefreshFailed":
    "Сервис переименован в «{name}», но эту страницу не удалось обновить. Повторите попытку или перезагрузите страницу, чтобы увидеть сохранённое название.",
  "services.displayNameUnpublished":
    "Новое название сохранено, но эта страница пока не смогла его показать. Нажмите «Повторить» в уведомлении или перезагрузите страницу, прежде чем изменять название снова.",
  "services.displayNameError":
    "Не удалось переименовать сервис. Попробуйте ещё раз.",
  "services.settingsInstanceType": "Тариф вычислений",
  "services.settingsNoInstanceType": "Тариф вычислений не задан",
  "services.settingsUpdate": "Изменить",
  "services.eventsTriggerPropertyMaxShutdownDelay": "Макс. задержка остановки",
  "services.settingsHealthChecksTitle": "Проверки работоспособности",
  "services.settingsHealthChecksDescription":
    "Задайте HTTP-путь, который bex периодически опрашивает для мониторинга вашего сервиса.",
  "services.settingsHealthCheckPath": "Путь проверки работоспособности",
  "services.settingsHealthCheckPathHint":
    "HTTP-путь, который bex опрашивает, чтобы определить, работоспособен ли сервис; он должен отвечать 2xx или 3xx в течение 5 секунд, а 60 секунд подряд идущих сбоев перезапускают инстанс — укажите недорогой маршрут. Оставьте поле пустым, чтобы проверять только то, что процесс слушает свой порт — это правильный выбор, если у сервиса нет недорогого маршрута с ответом 2xx.",
  "services.settingsHealthCheckPathPlaceholder":
    "Пусто — проверять только порт",
  "services.settingsHealthCheckPathEdit":
    "Изменить путь проверки работоспособности",
  "services.healthCheckPathSuccess":
    "Путь проверки работоспособности обновлён. Запущен новый деплой.",
  "services.healthCheckPathError":
    "Не удалось обновить путь проверки работоспособности.",
  "services.eventsTriggerPropertyPort": "Порт",
  "services.settingsNotificationsTitle": "Уведомления",
  "services.settingsNotificationsDescription":
    "Выберите, какие уведомления о деплоях получать для этого сервиса.",
  "services.notificationsLabel": "Уведомления сервиса",
  "services.notificationsHint":
    "Выберите, какие уведомления получать для вашего сервиса. Эта настройка переопределяет настройки рабочего пространства по умолчанию.",
  "services.notificationsLabelCron": "Уведомления Cron Job",
  "services.notificationsHintCron":
    "Выберите, какие уведомления получать для вашего Cron Job. Эта настройка переопределяет настройки рабочего пространства по умолчанию.",
  "services.notificationsEdit": "Изменить уведомления сервиса",
  "services.notificationsEditCron": "Изменить уведомления Cron Job",
  "services.notificationsOptionDefault":
    "Использовать значение рабочего пространства ({level})",
  "services.notificationsOptionDefaultUnknown":
    "Использовать значение рабочего пространства",
  "services.notificationsOptionAll": "Все уведомления",
  "services.notificationsOptionFailure": "Только уведомления о сбоях",
  "services.notificationsOptionNone": "Нет",
  "services.notificationsSuccess": "Настройка уведомлений сервиса обновлена.",
  "services.notificationsError":
    "Не удалось обновить настройку уведомлений сервиса.",
  "services.notifyOnFailLabel": "Уведомления о сбоях деплоя",
  "services.notifyOnFailHint":
    "По умолчанию действует личная настройка уведомлений каждого участника; для этого сервиса вы можете принудительно включить или выключить их.",
  "services.notifyOnFailOptionDefault": "Использовать настройку участника",
  "services.notifyOnFailOptionNotify": "Всегда уведомлять",
  "services.notifyOnFailOptionIgnore": "Никогда не уведомлять",
  "services.notifyOnFailSuccess": "Настройка уведомлений обновлена.",
  "services.notifyOnFailError": "Не удалось обновить настройку уведомлений.",
  "services.planPickerTitle": "Тариф вычислений",
  "services.computeTitle": "Вычисления",
  "services.computeStaticSiteNoPlan":
    "Static Site не запускает вычислительный инстанс, поэтому у него нет вычислительного плана.",
  "services.computePlanEdit": "Изменить",
  "services.planPickerFreeGroup": "Бесплатные",
  "services.planPickerFreeSmtp":
    "Бесплатные сервисы не могут отправлять почту через SMTP-порты 25, 465 и 587.",
  "services.planPickerFreeLimits":
    "Бесплатные инстансы засыпают после периодов простоя. Они не поддерживают доступ по SSH, масштабирование, разовые задания и постоянные диски.",
  "services.freeSpinDownNotice":
    "Ваш бесплатный инстанс засыпает при простое, из-за чего запросы могут задерживаться на 50 секунд и более.",
  "services.freeSpinDownUpgrade": "Повысить тариф",
  "services.freeUsageNotice": "Посмотрите {usage} или узнайте об {limits}.",
  "services.freeUsageNoticeLink": "оставшийся бесплатный лимит",
  "services.freeUsageNoticeLimitsLink": "ограничениях бесплатных сервисов",
  "services.planPickerPaidSmtp":
    "Платные сервисы могут отправлять почту через порт 587 или 2525 с STARTTLS. Порты 25 и 465 недоступны ни на одном тарифе.",
  "services.planPickerLegacyFreeWorker":
    "Этот Background Worker работает на бесплатном тарифе, который Background Worker больше не могут использовать. Он продолжает работать. Выбор платного тарифа вычислений переведёт его с бесплатного тарифа, и вернуться на него будет нельзя.",
  "services.planPickerUntieredWorker":
    "У этого Background Worker нет тарифа вычислений, а бесплатный тариф для Background Worker больше недоступен. Он продолжает работать. Выберите платный тариф вычислений, чтобы задать его.",
  "services.planPickerLegacyFreePrivateService":
    "Этот Private Service работает на бесплатном тарифе, который Private Service больше не могут использовать. Он продолжает работать. Выбор платного тарифа вычислений переведёт его с бесплатного тарифа, и вернуться на него будет нельзя.",
  "services.planPickerUntieredPrivateService":
    "У этого Private Service нет тарифа вычислений, а бесплатный тариф для Private Service больше недоступен. Он продолжает работать. Выберите платный тариф вычислений, чтобы задать его.",
  "services.planPickerLegacyFreeCronJob":
    "Этот Cron Job работает на бесплатном тарифе, который Cron Job больше не могут использовать. Он продолжает работать. Выбор платного тарифа вычислений переведёт его с бесплатного тарифа, и вернуться на него будет нельзя.",
  "services.planPickerUntieredCronJob":
    "У этого Cron Job нет тарифа вычислений, а бесплатный тариф для Cron Job больше недоступен. Он продолжает работать. Выберите платный тариф вычислений, чтобы задать его.",
  "services.planPickerPaidGroup": "Платные",
  "services.planCurrent": "Текущий",
  "services.planPickerCancel": "Отменить",
  "services.planPickerSave": "Сохранить",
  "services.reviewComputeLead": "Проверьте выбранные параметры вычислений.",
  "services.reviewAdditionalInstances": "Дополнительные инстансы",
  "services.reviewInstanceCount_one": "{count} инстанс",
  "services.reviewInstanceCount_few": "{count} инстанса",
  "services.reviewInstanceCount_many": "{count} инстансов",
  "services.reviewInstanceCount_other": "{count} инстанса",
  "services.reviewUpdateCompute": "Обновить вычисления",
  "services.reviewPreDeployDisabled":
    "При переходе на бесплатный тариф вычислений команда перед деплоем вашего сервиса будет отключена (она доступна только на платных тарифах вычислений).",
  "services.instanceTypePausedReason":
    "«{name}» временно недоступен; выберите {largest} или меньший тариф вычислений.",
  "services.createFieldPlanCronHint":
    "Cron Job оплачивается посекундно на время выполнения запуска. Минимальная плата — ${minimum} в месяц за каждый Cron Job.",
  "services.planPickerSuccess": "Тариф вычислений изменён на {name}",
  "services.planPickerError":
    "Не удалось изменить тариф вычислений. Попробуйте ещё раз.",
  "services.planPickerErrorTitle": "Не удалось загрузить тарифы вычислений",
  "services.planPickerErrorBody":
    "Запрос к bex-api не удался. Проверьте подключение и повторите попытку.",
  "services.domainsTitle": "Пользовательские домены",
  "services.domainsDescription":
    "Направьте принадлежащие вам пользовательские домены на этот сервис.",
  "services.domainColName": "Название",
  "services.domainColVerified": "Статус проверки",
  "services.domainColCertificate": "Статус сертификата",
  "services.domainColActions": "Действия",
  "services.domainVerified": "Проверен",
  "services.domainWaitingForDns": "Ожидание DNS",
  "services.domainVerificationError": "Ошибка проверки",
  "services.domainWaitingForVerification": "Ожидание проверки",
  "services.domainCertPending": "Сертификат ожидается",
  "services.domainCertIssued": "Сертификат выпущен",
  "services.domainCertError": "Ошибка сертификата",
  "services.domainVerify": "Проверить",
  "services.domainRetryVerification": "Повторить проверку",
  "services.domainVerifying": "Проверка...",
  "services.domainVerifyAria": "{action} ({domain})",
  "services.domainViewDnsDetails": "Показать настройки DNS",
  "services.domainRemove": "Удалить домен",
  "services.domainDnsRecordsTitle": "DNS-записи пользовательского домена",
  "services.domainDnsVerifyTitle": "Добавить пользовательский домен",
  "services.domainDnsVerifyDescription":
    "Проверьте новый домен для вашего сервиса.",
  "services.domainClose": "Закрыть",
  "services.domainNotVerifiedNotice": "Не удалось проверить {name}",
  "services.domainCheckRecords":
    "Проверьте, что DNS-записи указаны верно, и следуйте особым инструкциям для {aaaa} и {caa}.",
  "services.domainAaaaRecords": "записей AAAA",
  "services.domainCaaRecords": "записей CAA",
  "services.domainPropagationSupport":
    "Изменения DNS могут {propagate} 24 часа или дольше. Если проблема не исчезнет, {support}.",
  "services.domainPropagateLink": "распространяться",
  "services.domainPropagation":
    "Изменения DNS могут распространяться 24 часа или дольше.",
  "services.domainReturnAnyTime":
    "Вы можете вернуться на эту страницу в любой момент, чтобы завершить проверку.",
  "services.domainVerifiedNotice": "Домен {name} проверен",
  "services.domainCertFailedNotice":
    "Не удалось выпустить сертификат для {name}",
  "services.domainCertIssuingNotice": "Выпускаем сертификат для {name}",
  "services.domainCertIssuedNotice": "Сертификат для {name} выпущен",
  "services.domainReadDocs": "Читать документацию",
  "services.domainRemoveTitle": "Удалить пользовательский домен",
  "services.domainRemoveVerifyingSupport":
    "Если проверка домена длится неожиданно долго, {support}, прежде чем удалять его.",
  "services.domainRemoveVerifyingDelay":
    "Проверка DNS-записей может занять 24 часа или дольше. Если удалить домен и добавить его снова, процесс может затянуться.",
  "services.domainRemoveIssuingSupport":
    "Если TLS-сертификат для домена выпускается неожиданно долго, {support}, прежде чем удалять домен.",
  "services.domainRemoveIssuingDelay":
    "Выпуск сертификата может занять час или дольше. Если удалить домен и добавить его снова, процесс может затянуться.",
  "services.domainRemoveConfirmNamed":
    "Вы уверены, что хотите удалить домен {name}?",
  "services.domainRemoveStopsServing":
    "bex перестанет обслуживать все запросы к {name}.",
  "services.domainRemoveConfirm": "Вы уверены, что хотите удалить этот домен?",
  "services.domainRemovePartner":
    "{sibling}, который перенаправляет на этот домен, будет удалён вместе с ним.",
  "services.domainRemoveDnsAdvice":
    "В целях безопасности рекомендуем также удалить все DNS-записи этого домена, указывающие на bex.",
  "services.domainRemoveSudoPrompt": "Введите {phrase} ниже для подтверждения.",
  "services.domainCertRefreshRequested":
    "Запрошено обновление сертификата для {name}",
  "services.domainCertRefreshError":
    "Не удалось обновить сертификат для {name}. Попробовать снова?",
  "services.domainsLoadError":
    "К сожалению, не удалось загрузить пользовательские домены этого сервиса. Обновите страницу, чтобы попробовать снова.",
  "services.domainActionsMenu": "Действия для {domain}",
  "services.domainCancel": "Отменить",
  "services.domainAdd": "Добавить пользовательский домен",
  "services.domainPlaceholder": "www.example.com",
  "services.domainInvalid": "Должно быть действительным доменным именем",
  "services.domainAddButton": "Добавить домен",
  "services.domainStepChooseName": "Выберите доменное имя",
  "services.domainStepAddDns": "Добавьте DNS-записи",
  "services.domainSetupProgress": "Ход настройки домена",
  "services.domainStepCompleted": "Завершено",
  "services.domainNameLabel": "Доменное имя",
  "services.domainRequired": "Обязательное поле",
  "services.domainRedirectPreview": "bex {redirect} {from} на {to}",
  "services.domainRedirectLink": "перенаправит",
  "services.domainPairRecords":
    "Чтобы проверить корневой домен и поддомен {www}, добавьте эти две DNS-записи.",
  "services.domainPairRecordsVerified":
    "Мы проверили корневой домен и поддомен {www} по этим двум DNS-записям.",
  "services.domainSearch": "Поиск доменов",
  "services.domainSearchClear": "Очистить поиск",
  "services.domainNoMatch": "Нет доменов, соответствующих поиску.",
  "services.domainResetSearch": "Сбросить поиск",
  "services.domainAddPairSuccess": "Добавлены {name} и {sibling}",
  "services.domainAddSuccess": "Добавлен {name}",
  "services.domainAddError": "Не удалось добавить {name}",
  "services.domainAddConflict": "{name} уже используется другим сервисом",
  "services.domainAddConflictHolder":
    "Этот домен уже используется сервисом {service}. Удалите его из этого сервиса и попробуйте ещё раз.",
  "services.domainAddReserved":
    "{name} — зарезервированное имя хоста платформы",
  "services.domainAddOwnPlatformHost":
    "{name} уже является поддоменом платформы этого сервиса, поэтому его нельзя добавить как пользовательский домен",
  "services.domainAddPaymentRequired":
    "{name} превысит число пользовательских доменов, включённых в ваш тариф. Добавьте способ оплаты, чтобы добавить его.",
  "services.domainLimitBanner":
    "Вы использовали {used} {customDomains}, включённых в план вашего воркспейса.",
  "services.domainLimitBannerExtra":
    "Вы использовали {used} {customDomains}, включённых в план вашего воркспейса, и ещё {extra}.",
  "services.domainLimitBannerExtraPriced":
    "Вы использовали {used} {customDomains}, включённых в план вашего воркспейса, и ещё {extra} по {price} в месяц за каждый.",
  "services.domainLimitDocsLink": "пользовательских доменов",
  "services.domainLimitHelp": "Об использовании пользовательских доменов",
  "services.domainLimitWorkspace": "Этот воркспейс",
  "services.domainLimitServicesHeading":
    "Пользовательские домены есть у следующих сервисов:",
  "services.domainLimitServiceCount_one": "({count} домен)",
  "services.domainLimitServiceCount_few": "({count} домена)",
  "services.domainLimitServiceCount_many": "({count} доменов)",
  "services.domainLimitServiceCount_other": "({count} домена)",
  "services.domainLimitMoreServices": "и другие сервисы",
  "services.domainLimitPrice":
    "Дополнительные пользовательские домены стоят {price} в месяц.",
  "services.domainLimitUpgrade":
    "Перейдите на более высокий план воркспейса, чтобы получить больше включённых доменов.",
  "services.domainAdditionalChargesTitle": "Дополнительные расходы",
  "services.domainAdditionalCharges":
    "Вы использовали {used} пользовательских доменов, включённых в план вашего воркспейса. Этот домен будет стоить {price} в месяц.",
  "services.domainRefusedPayment":
    "Чтобы добавить больше пользовательских доменов, вашему воркспейсу нужен способ оплаты.",
  "services.domainRefusedBilling":
    "Сейчас вашему воркспейсу нельзя выставить счёт за дополнительные пользовательские домены.",
  "services.domainRefusedPaymentAdmin":
    "Чтобы добавить больше пользовательских доменов, сначала добавьте карту в воркспейс.",
  "services.domainRefusedPaymentMember":
    "Чтобы добавить больше пользовательских доменов, попросите администратора воркспейса добавить способ оплаты.",
  "services.domainRefusedPaymentCta": "Добавить карту",
  "services.domainRefusedBillingAdmin":
    "Сейчас вашему воркспейсу нельзя выставить счёт за дополнительные пользовательские домены. Проверьте настройки оплаты или {support}, если проблема сохраняется.",
  "services.domainRefusedBillingMember":
    "Сейчас вашему воркспейсу нельзя выставить счёт за дополнительные пользовательские домены. Попросите администратора воркспейса проверить настройки оплаты.",
  "services.domainRefusedBillingCta": "Открыть оплату",
  "services.domainDeletePairSuccess": "Удалены {name} и {sibling}",
  "services.domainDeleteSuccess": "Удалён {name}",
  "services.domainDeleteError": "Не удалось удалить {name}",
  "services.domainPropagateNote":
    "DNS и TLS-сертификат распространяются в фоновом режиме.",
  "services.domainDnsSubdomainGuidance":
    "Создайте эту запись в зоне {zone} у вашего DNS-провайдера. Host указывается относительно этой зоны. Проверка и выпуск TLS-сертификата произойдут автоматически, как только запись начнёт разрешаться.",
  "services.domainDnsWildcardChallenge":
    "Для домена с подстановочным символом (wildcard) нужна также эта запись. Она позволяет bex выпускать и продлевать TLS-сертификат домена.",
  "services.domainDnsApexFallback":
    "Нет ALIAS/ANAME или CNAME flattening? Создайте вместо этого эту A-запись для @. Она направляет корневой домен на IP балансировщика нагрузки bex.",
  "services.domainDnsAaaaHint":
    "Удалите все существующие записи AAAA (IPv6) для вашего домена, чтобы трафик и проверка сертификата доходили до bex.",
  "services.domainDnsCaaHint":
    "Если у вашего домена есть CAA-записи, добавьте записи для центров сертификации bex: Let's Encrypt (letsencrypt.org) и Google Trust Services (pki.goog). Для wildcard-домена также нужна запись issuewild для каждого из них.",
  "services.domainDnsApexGuidance":
    "Корневые домены не могут использовать обычный CNAME — создайте эту запись ALIAS/ANAME (или CNAME flattening) в зоне {zone} (@ означает корень зоны). Проверка и TLS произойдут автоматически, как только запись начнёт разрешаться, а редирект www ↔ корневой домен bex настроит за вас.",
  "services.domainRecordType": "Тип",
  "services.domainRecordHost": "Host",
  "services.domainRecordTarget": "Target",
  "services.domainCopyHost": "Копировать host ({type}) для {domain}",
  "services.domainCopyTarget": "Копировать target ({type}) для {domain}",
  "services.domainDnsUnavailable":
    "Цель DNS пока недоступна — проверьте снова, когда сервис будет запущен.",
  "services.domainCopied": "Скопировано в буфер обмена",
  "services.domainCopyError": "Не удалось скопировать в буфер обмена",
  "services.domainRedirectsTo": "перенаправляет на {canonical}",
  "services.domainVerifySuccess": "{name} проверен",
  "services.domainVerifyError":
    "Не удалось проверить {name}. Попробовать снова?",
  "services.platformSubdomainTitle": "Поддомен платформы",
  "services.platformSubdomainDescription":
    "Если включено, ваш сервис остаётся доступным на поддомене платформы в дополнение ко всем пользовательским доменам. Отключите, чтобы обслуживать только через пользовательские домены.",
  "services.platformSubdomainEnabled": "Включён",
  "services.platformSubdomainDisabled": "Отключён",
  "services.platformSubdomainPending":
    "URL платформы будет назначен, когда сервис запустится.",
  "services.platformSubdomainReachable": "Ваш сервис доступен по адресу {url}.",
  "services.platformSubdomainNotReachable":
    "Ваш сервис недоступен по адресу {url}.",
  "services.platformSubdomainToggleLabel": "Переключить поддомен платформы",
  "services.platformSubdomainNeedsCustomDomain":
    "Добавьте пользовательский домен, прежде чем удалять поддомен платформы.",
  "services.platformSubdomainDisableTitle": "Отключить поддомен платформы",
  "services.platformSubdomainEnableTitle": "Включить поддомен платформы",
  "services.platformSubdomainDisableBody":
    "Этот сервис станет недоступен из публичного интернета по адресу {url}. bex продолжит обслуживать трафик всех пользовательских доменов.",
  "services.platformSubdomainEnableBody":
    "Публичный интернет-трафик к вашему сервису по адресу {url} будет возобновлён.",
  "services.platformSubdomainSudoPrompt":
    "Введите {phrase} ниже для подтверждения.",
  "services.platformSubdomainItsSubdomain": "поддомена платформы",
  "services.subdomainPolicyEnabled": "Поддомен платформы включён для {name}.",
  "services.subdomainPolicyDisabled": "Поддомен платформы отключён для {name}.",
  "services.subdomainPolicyEnableError":
    "Произошла ошибка при включении поддомена платформы. Попробуйте ещё раз.",
  "services.subdomainPolicyDisableError":
    "Произошла ошибка при отключении поддомена платформы. Попробуйте ещё раз.",
  "services.maintenanceModeTitle": "Режим обслуживания",
  "services.maintenanceModeDescription":
    "Выведите этот сервис из работы за страницей обслуживания, не приостанавливая его — его поды продолжают работать, перенаправляется только публичный трафик.",
  "services.maintenanceModeEnabled": "Включён",
  "services.maintenanceModeDisabled": "Отключён",
  "services.maintenanceModeSwitchHint":
    "Каждый хост, который обслуживает этот сервис, будет отвечать страницей обслуживания.",
  "services.maintenanceModePaidOnly":
    "Режим обслуживания доступен только для платных инстансов.",
  "services.paidOnlyBadge": "Платный",
  "services.paidOnlyUpgrade": "Повысить тариф",
  "services.gatedFeature": "Недоступная функция",
  "services.maintenanceModePendingPaidPlan":
    "Этот сервис пока работает на Free. Выполните деплой, чтобы применить сохранённый тариф, затем включите режим обслуживания.",
  "services.maintenanceModeApplyingPaidPlan":
    "Этот сервис пока работает на Free. Включить режим обслуживания можно будет, когда завершится текущий деплой.",
  "services.maintenanceModeToggleLabel": "Переключить режим обслуживания",
  "services.maintenanceModeUriLabel": "URL своей страницы обслуживания",
  "services.maintenanceModeUriPlaceholder":
    "https://status.example.com/maintenance (необязательно)",
  "services.maintenanceModeUriHint":
    "Загружается и отдаётся вместо страницы по умолчанию. Оставьте пустым, чтобы использовать страницу обслуживания bex по умолчанию. Не должен указывать на собственный URL этого сервиса.",
  "services.maintenanceModeUriEdit": "Изменить URL страницы обслуживания",
  "services.maintenanceModeEnableAction": "Включить режим обслуживания",
  "services.confirmMaintenanceModeTitle": "Включить режим обслуживания?",
  "services.confirmMaintenanceModeBody":
    "{name} будет показывать страницу обслуживания каждому посетителю, пока вы не отключите режим. Поды сервиса продолжают работать.",
  "services.maintenanceModeEnabledSuccess": "Режим обслуживания включён.",
  "services.maintenanceModeDisabledSuccess": "Режим обслуживания отключён.",
  "services.maintenancePageSavedSuccess": "Страница обслуживания сохранена.",
  "services.maintenancePageClearedSuccess":
    "Страница обслуживания по умолчанию восстановлена.",
  "services.maintenanceModeError":
    "Не удалось обновить режим обслуживания. Попробуйте ещё раз.",
  "services.edgeCachingTitle": "Edge-кеширование",
  "services.edgeCachingDescription":
    "Отдавайте статический контент с edge, чтобы повысить производительность и снизить нагрузку на сервис.",
  "services.edgeCachingFileTypesLabel": "Кешируемые типы файлов",
  "services.edgeCachingFileTypesHelp":
    "Укажите, какие типы файлов bex может кешировать для вашего сервиса. Это поведение можно тонко настроить заголовками {header}.",
  "services.edgeCachingFileTypesEdit": "Изменить кешируемые типы файлов",
  "services.edgeCachingOptionNone": "Нет",
  "services.edgeCachingOptionNoneDesc":
    "Отключить edge-кеширование и отдавать весь контент напрямую из вашего сервиса.",
  "services.edgeCachingOptionStatic": "Распространённые статические файлы",
  "services.edgeCachingOptionStaticDesc":
    "Кешировать только обычно статические типы файлов, например изображения и PDF. Включая JS и CSS, но не HTML и JSON.",
  "services.edgeCachingOptionAll": "Все файлы (расширенный режим)",
  "services.edgeCachingOptionAllDesc":
    "Кешировать все ответы этого сервиса, если этому не мешает заголовок Cache-Control или Set-Cookie.",
  "services.edgeCachingPaidOnly":
    "Edge-кеширование доступно только для платных инстансов.",
  "services.edgeCachingLastPurged": "Последняя очистка",
  "services.edgeCachingLastPurgedHelp":
    "Очистка кеша мгновенно делает кешированные файлы недействительными, чтобы показывать актуальный контент. Удобно после хотфиксов или когда контент устарел.",
  "services.edgeCachingLastPurgedNever": "Никогда",
  "services.edgeCachingLastPurgedBy": "{time}, {member}",
  "services.edgeCachingSaveError":
    "Не удалось сохранить профиль кеша. Попробуйте ещё раз.",
  "services.edgeCachingPurgeAction": "Очистить кеш",
  "services.edgeCachingPurgeConfirmTitle": "Очистить edge-кеш?",
  "services.edgeCachingPurgeConfirmBody":
    "Это действие удалит все кешированные файлы с edge, чтобы пользователи получали актуальный контент. Это действие нельзя отменить.",
  "services.edgeCachingPurgeConfirmAction": "Подтвердить и очистить",
  "services.edgeCachingPurgeError":
    "Не удалось очистить кеш. Попробуйте ещё раз.",
  "services.edgeCachingEnableConfirmTitle": "Включить edge-кеширование?",
  "services.edgeCachingEnableConfirmHeaders":
    "Статические ресурсы будут кешироваться на edge в соответствии с заголовками Cache-Control вашего приложения.",
  "services.edgeCachingEnableConfirmRedeploy":
    "Кеш будет автоматически очищаться при повторном деплое.",
  "services.edgeCachingEnableConfirmNoteTitle": "Примечание о логах и метриках",
  "services.edgeCachingEnableConfirmNoteLead":
    "Кешированные ответы не будут доходить до сервера вашего приложения. Такие запросы:",
  "services.edgeCachingEnableConfirmNoteAbsent":
    "Не будут отображаться в логах сервиса и метриках запросов",
  "services.edgeCachingEnableConfirmNoteLogged":
    "Будут записываться в логи только при промахе кеша или явном обходе кеша (например, Cache-Control: no-store)",
  "services.edgeCachingEnableConfirmNoteLower":
    "Могут привести к тому, что объём запросов в логах или на панелях будет казаться ниже",
  "services.edgeCachingEnableConfirmAction": "Подтвердить",
  "services.edgeCachingPendingActivate":
    "Вступит в силу после того, как следующий деплой применит платный тариф вычислений.",
  "services.edgeCachingApplyingActivate":
    "Вступит в силу, когда текущий деплой завершится и применит платный тариф вычислений.",
  "services.edgeCachingPendingStop":
    "Edge-кеширование остаётся активным, пока следующий деплой не применит тариф Free.",
  "services.edgeCachingApplyingStop":
    "Edge-кеширование остаётся активным, пока текущий деплой не завершится и не применит тариф Free.",
  "services.runtimeLabel": "Среда выполнения",
  "services.runtimePlaceholder": "Выберите среду выполнения",
  "services.maintenanceModeBannerTitle": "Режим обслуживания включён",
  "services.maintenanceModeBannerBody":
    "Посетители видят страницу обслуживания вместо этого сервиса. Поды всё ещё работают — отключите режим обслуживания в настройках, чтобы вернуться к обычной работе.",
  "services.autoDeployDisabledTitle":
    "Auto-Deploy отключён, чтобы предотвратить случайные деплои.",
  "services.autoDeployDisabledRollback":
    "Этот сервис был откачен к предыдущему деплою.",
  "services.autoDeployDisabledManualDeploy":
    "Этот сервис был задеплоен с конкретным коммитом.",
  "services.autoDeployDisabledSettings": "Настройки Auto-Deploy",
  "services.deployTitle": "Деплой",
  "services.deployDescription": "Как запускается этот Cron Job.",
  "services.deploySuccess": "Настройки Cron Job сохранены.",
  "services.cronScheduleSaved":
    "Следующий запуск пройдёт по новому расписанию.",
  "services.cronCommandSaved":
    "Новая команда применяется деплоем; запуски после него будут её использовать.",
  "services.deployError":
    "Не удалось сохранить настройки Cron Job. Попробуйте ещё раз.",
  "services.deployRefreshFailed":
    "Настройки Cron Job сохранены, но эту страницу не удалось обновить. Повторите попытку или перезагрузите страницу, чтобы увидеть сохранённые настройки.",
  "services.deployRefreshPending":
    "Настройки сохранены — ожидаем свежие данные, прежде чем разрешить дальнейшие изменения.",
  "services.deployScheduleLabel": "Расписание",
  "services.cronScheduleHelp": "Расписание запуска команды в формате {link}",
  "services.cronScheduleHelpLink": "cron-выражения.",
  "services.deploySchedulePlaceholder": "*/5 * * * *",
  "services.deployScheduleEdit": "Изменить расписание",
  "services.deployCommandEdit": "Изменить команду",
  "services.cronScheduleNeverFires":
    "Это расписание никогда не сработает: ни одна дата не соответствует его дню месяца и месяцу (напр. 31 2 — это 31 февраля).",
  "services.deployScheduleError":
    "Введите корректное cron-выражение из 5 полей, напр. 0 * * * *.",
  "services.deployScheduleRequired": "Укажите расписание.",
  "services.deployCommandLabel": "Команда",
  "services.deployCommandPlaceholder": "напр. python script.py",
  "services.deployCommandHint":
    "Необязательно: переопределите инструкции CMD и ENTRYPOINT в Dockerfile другой командой запуска сервиса.",
  "services.deployCommandNativeHint": "Команда для периодического запуска.",
  "services.deployCommandRequired": "Укажите команду.",
  "services.buildTitle": "Сборка",
  "services.buildDescription":
    "Настройте, как bex собирает ваш сервис из репозитория.",
  "services.deploySectionTitle": "Деплой",
  "services.deploySectionDescription":
    "Настройте, как bex разворачивает и запускает ваш сервис.",
  "services.buildDeploySourceLabel": "Источник",
  "services.buildDeploySourceHint":
    "Git-репозиторий, из которого собирается этот сервис. Выберите один из подключённых репозиториев или вставьте URL репозитория.",
  "services.buildDeploySourcePlaceholder": "https://github.com/owner/repo",
  "services.buildDeploySourceEdit": "Изменить источник",
  "services.buildDeploySourceConfirmTitle": "Сменить источник на {value}?",
  "services.buildDeployBranchLabel": "Ветка",
  "services.buildDeployBranchHint": "Git-ветка для сборки и деплоя.",
  "services.buildDeployBranchEmpty": "main",
  "services.buildDeployBranchPlaceholder": "main",
  "services.buildDeployBranchEdit": "Изменить ветку",
  "services.buildDeployBranchConfirmTitle": "Сменить ветку на «{value}»?",
  "services.buildDeployRootDirLabel": "Корневой каталог",
  "services.buildDeployRootDirOptional": "Необязательно",
  "services.buildDeployRootDirHint":
    "Если задан, команды выполняются из этого каталога, а не из корня репозитория. Изменения кода вне его не запускают автодеплой, если они не соответствуют включаемому пути фильтров сборки. Чаще всего используется с монорепозиторием.",
  "services.buildDeployRootDirPlaceholder": "напр. backend",
  "services.buildDeployEdit": "Изменить корневой каталог",
  "services.buildDeployCancel": "Отменить",
  "services.verifyRootDirTitle": "Проверка настроек",
  "services.verifyRootDirDescription":
    "Настройки ниже заданы относительно корневого каталога. Проверьте и при необходимости обновите их.",
  "services.verifyRootDirSubmit": "Обновить поля",
  "services.buildDeploySuccess": "Корневой каталог обновлён.",
  "services.buildDeployError":
    "Не удалось обновить корневой каталог. Попробуйте ещё раз.",
  "services.sourceUpdateSuccess": "Источник обновлён.",
  "services.sourceUpdateDeploying":
    "Источник обновлён. Запускается новый деплой.",
  "services.sourceUpdateError":
    "Не удалось обновить источник. Попробуйте ещё раз.",
  "services.sourceImageTitle": "Образ",
  "services.sourceBuildDescription": "Источник сборки для вашего {type}",
  "services.sourceCredentialLabel": "Учётные данные",
  "services.sourceNoCredentials": "Нет учётных данных",
  "services.sourceImageDescription":
    "Источник образа, который использует ваш {type}",
  "services.sourceDialogDescription":
    "Выберите Git-репозиторий, существующий источник сборки или Docker-образ. Отправка запустит новый деплой.",
  "services.sourceDialogDescriptionStatic":
    "Выберите Git-репозиторий для этого Static Site. Отправка запустит новый деплой.",
  "services.sourceMissing": "Не настроено",
  "services.sourceRepoAccessLostTitle":
    "GitHub-приложение bex не может прочитать этот репозиторий",
  "services.sourceRepoAccessLostBody":
    "Пуши больше не развёртывают этот сервис. Если репозиторий перенесён в другой аккаунт GitHub, установите GitHub-приложение в этот аккаунт; иначе снова откройте приложению доступ к репозиторию.",
  "services.sourceEdit": "Изменить",
  "services.sourceDialogTitle": "Обновить источник",
  "services.sourcePickerLabel": "Выберите источник",
  "services.sourceBranchHint":
    "Выберите ветку или введите ту, которой нет в списке.",
  "services.sourceBranchEmpty": "Подходящих веток нет. Введите название ветки.",
  "services.sourceTabBuildSource": "Источник сборки",
  "services.sourceBuildSourceLabel": "Источник сборки",
  "services.sourceBuildSourceBuildsFrom": "Собирается из",
  "services.sourceBuildSourceEmpty":
    "В этом рабочем пространстве пока нет источников сборки. Создайте один через API или MCP, затем привяжите к нему сервисы здесь.",
  "services.sourceBuildSourceLoadError":
    "Не удалось загрузить источники сборки этого рабочего пространства. Закройте диалог и попробуйте ещё раз.",
  "services.sourceBuildSourcePlaceholder": "Выберите источник сборки",
  "services.sourceBuildSourceStartHint":
    "Этот источник сборки использует нативную среду выполнения, поэтому сервису нужна собственная команда запуска.",
  "services.sourceBuildCommandOptionalHint":
    "Необязательно. Оставьте пустым, чтобы публиковать файлы репозитория напрямую.",
  "services.sourcePublishDirectoryRequired": "Укажите каталог публикации.",
  "services.sourceDeploy": "Задеплоить",
  "services.sourceDeploying": "Идёт деплой",
  "services.sourceConnect": "Подключить",
  "services.sourceConnecting": "Подключение",
  "services.startCommandLabel": "Команда запуска",
  "services.dockerCommandLabel": "Команда Docker",
  "services.startCommandHint":
    "Команда, которая запускает этот сервис после успешной сборки.",
  "services.startCommandConfirmEmpty": "команда по умолчанию",
  "services.startCommandPlaceholder": "напр. npm start",
  "services.startCommandEdit": "Изменить команду запуска",
  "services.dockerCommandEdit": "Изменить команду Docker",
  "services.dockerCommandPlaceholder": "напр. bin/server",
  "services.startCommandConfirmTitle": "Сменить команду запуска на {value}?",
  "services.dockerCommandConfirmTitle": "Сменить команду Docker на {value}?",
  "services.startCommandConfirmBody":
    "Сервис будет развёрнут заново с новой командой. Текущие запросы завершатся до замены старых инстансов.",
  "services.startCommandConfirmBodyNeverLive":
    "Сервис будет развёрнут с новой командой. Пока ничего не обслуживается — он запустится, когда деплой завершится успешно.",
  "services.startCommandSuccess": "Команда запуска обновлена.",
  "services.startCommandError":
    "Не удалось обновить команду запуска. Попробуйте ещё раз.",
  "services.dockerCommandSuccess": "Команда Docker обновлена.",
  "services.dockerCommandError":
    "Не удалось обновить команду Docker. Попробуйте ещё раз.",
  "services.buildCommandLabel": "Команда сборки",
  "services.buildCommandHint":
    "bex выполняет эту команду, чтобы собрать ваше приложение перед каждым деплоем.",
  "services.buildCommandHintStatic":
    "bex выполняет эту команду, чтобы собрать ваше приложение перед каждым деплоем. Оставьте пустым, чтобы пропустить команду сборки.",
  "services.buildCommandConfirmRemoveTitle": "Удалить команду сборки?",
  "services.buildCommandBlank": "Не может быть пустым",
  "services.buildCommandPlaceholder": "npm run build",
  "services.buildCommandEdit": "Изменить команду сборки",
  "services.buildCommandConfirmTitle": "Сменить команду сборки на {value}?",
  "services.buildCommandConfirmBody":
    "Сервис будет развёрнут заново с новой командой сборки. Текущие запросы будут завершены до замены старых инстансов.",
  "services.buildCommandConfirmBodyNeverLive":
    "Сервис будет собран и развёрнут с новой командой сборки. Пока ничего не обслуживается — он запустится, когда деплой завершится успешно.",
  "services.buildCommandConfirmBodyStatic":
    "Это запустит пересборку с новой командой сборки. Ваш сайт продолжит отдавать текущую опубликованную версию, пока новая сборка не будет успешно опубликована.",
  "services.buildCommandConfirmBodyCron":
    "Это запустит пересборку с новой командой сборки. Последующие запуски по расписанию будут использовать новую сборку после её успешного завершения.",
  "services.staticBuildConfirmBodyNeverLive":
    "Это запустит сборку с этим изменением. Ваш сайт ещё не опубликован — он запустится, когда эта сборка завершится успешно.",
  "services.buildCommandSuccess": "Команда сборки обновлена.",
  "services.buildCommandError":
    "Не удалось обновить команду сборки. Попробуйте ещё раз.",
  "services.dockerfilePathLabel": "Путь к Dockerfile",
  "services.dockerfilePathHint":
    "Путь к Dockerfile относительно корневого каталога. Оставьте пустым, чтобы использовать Dockerfile.",
  "services.dockerfilePathConfirmEmpty": "Dockerfile по умолчанию",
  "services.dockerfilePathPlaceholder": "напр. docker/Dockerfile.prod",
  "services.dockerfilePathEdit": "Изменить путь к Dockerfile",
  "services.dockerfilePathConfirmTitle":
    "Сменить путь к Dockerfile на {value}?",
  "services.dockerfilePathConfirmBody":
    "Сервис будет пересобран из выбранного Dockerfile, а полученный образ — развёрнут.",
  "services.dockerfilePathSuccess": "Путь к Dockerfile обновлён.",
  "services.dockerfilePathError":
    "Не удалось обновить путь к Dockerfile. Попробуйте ещё раз.",
  "services.dockerContextLabel": "Каталог контекста сборки Docker",
  "services.dockerContextHint":
    "Контекст сборки относительно корневого каталога. Оставьте пустым, чтобы использовать корневой каталог.",
  "services.dockerContextConfirmEmpty": "корневой каталог",
  "services.dockerContextPlaceholder": "напр. .",
  "services.dockerContextEdit": "Изменить каталог контекста сборки Docker",
  "services.dockerContextConfirmTitle":
    "Сменить каталог контекста сборки Docker на {value}?",
  "services.dockerContextConfirmBody":
    "Сервис будет пересобран с новым контекстом сборки, а полученный образ — развёрнут.",
  "services.dockerContextSuccess": "Каталог контекста сборки Docker обновлён.",
  "services.dockerContextError":
    "Не удалось обновить каталог контекста сборки Docker. Попробуйте ещё раз.",
  "services.buildFilterLabel": "Фильтры сборки",
  "services.buildFilterHint":
    "Запускать деплой, только когда git push изменяет подходящие файлы. Пути — это glob-шаблоны относительно корня репозитория, даже если задан корневой каталог (напр. src/**, **/*.md).",
  "services.buildFilterIncludedTitle": "Включаемые пути",
  "services.buildFilterIncludedHint":
    "Push запускает деплой, только если изменённый файл соответствует одному из них, даже вне корневого каталога. Пустой список означает, что включены все пути внутри корневого каталога.",
  "services.buildFilterIncludedPlaceholder": "напр. src/**",
  "services.buildFilterAddIncluded": "Добавить включаемый путь",
  "services.buildFilterRemoveIncluded": "Удалить включаемый путь",
  "services.buildFilterIgnoredTitle": "Игнорируемые пути",
  "services.buildFilterIgnoredHint":
    "Изменённый файл, соответствующий одному из них, никогда не запускает деплой, даже если он соответствует и включаемому пути.",
  "services.buildFilterIgnoredPlaceholder": "напр. docs/**",
  "services.buildFilterAddIgnored": "Добавить игнорируемый путь",
  "services.buildFilterRemoveIgnored": "Удалить игнорируемый путь",
  "services.buildPathTooLong": "Не более 512 байт",
  "services.buildPathControlChar":
    "Не должно содержать управляющий символ или табуляцию",
  "services.buildPathBackslash": "Используйте / как разделитель пути, а не \\",
  "services.buildPathAbsolute":
    "Путь должен быть относительным к репозиторию и не начинаться с /",
  "services.buildPathDotDot":
    "Путь должен оставаться внутри репозитория: без сегмента ..",
  "services.buildPathEmptySegment":
    "Не должно быть пустых сегментов: без // и без / в конце",
  "services.buildFilterUnclosedClass": "Символ [ нигде не закрыт символом ]",
  "services.healthCheckPathSlash":
    "Должен начинаться с / или быть пустым для проверки только порта",
  "services.buildFilterSave": "Сохранить фильтры сборки",
  "services.buildFilterSuccess": "Фильтры сборки обновлены.",
  "services.buildFilterError":
    "Не удалось обновить фильтры сборки. Попробуйте ещё раз.",
  "services.preDeployLabel": "Команда перед деплоем",
  "services.preDeployHint":
    "Выполняется один раз на новом образе до того, как он начнёт обслуживать трафик (напр. миграция базы данных). Ненулевой код завершения приводит к ошибке деплоя, и предыдущая версия остаётся в работе.",
  "services.preDeployPaidOnly":
    "Команда перед деплоем доступна только для платных инстансов.",
  "services.preDeployPlaceholder": "напр. npm run migrate",
  "services.preDeployEdit": "Изменить команду перед деплоем",
  "services.healthCheckPathConfirmTitle":
    "Сменить путь проверки работоспособности на {value}?",
  "services.healthCheckPathConfirmEmpty": "TCP-проверка",
  "services.preDeployConfirmTitle": "Сменить команду перед деплоем на {value}?",
  "services.preDeployConfirmEmpty": "без команды перед деплоем",
  "services.settingRedeployConfirmBody":
    "Сервис будет развёрнут заново с новой настройкой. Текущие запросы завершатся до замены старых инстансов.",
  "services.settingRedeployConfirmBodyNeverLive":
    "Сервис будет развёрнут с новой настройкой. Пока ничего не обслуживается — он запустится, когда деплой завершится успешно.",
  "services.preDeployConfirmBody":
    "Сервис будет развёрнут заново, а новая команда выполнится до запуска нового релиза. Текущие запросы завершатся до замены старых инстансов.",
  "services.preDeployConfirmBodyNeverLive":
    "Сервис будет развёрнут, а новая команда выполнится до запуска релиза. Пока ничего не обслуживается — он запустится, когда деплой завершится успешно.",
  "services.preDeploySuccess":
    "Команда перед деплоем обновлена. Запущен новый деплой.",
  "services.preDeployError":
    "Не удалось обновить команду перед деплоем. Попробуйте ещё раз.",
  "services.autoDeployLabel": "Автодеплой",
  "services.autoDeployOnCommit": "При коммите",
  "services.autoDeployAfterChecks": "После успешных проверок CI",
  "services.autoDeployOn": "Вкл.",
  "services.autoDeployOff": "Выкл.",
  "services.autoDeployEdit": "Изменить автодеплой",
  "services.autoDeployViaGitHub":
    "Push в отслеживаемую ветку автоматически запускает повторный деплой через приложение GitHub.",
  "services.autoDeployViaWebhook":
    "Push запускает повторный деплой, только если ручной git-вебхук репозитория настроен с BEX_WEBHOOK_SECRET этой установки.",
  "services.autoDeployUnavailable":
    "Автодеплой не может работать для этого репозитория: GitHub не отправляет bex свои push-события. Подключите репозиторий через приложение GitHub или запускайте деплои через Deploy Hook.",
  "services.autoDeployUnavailableCron":
    "Автодеплой не может работать для этого репозитория: GitHub не отправляет bex свои push-события. Подключите репозиторий через приложение GitHub или выполните деплой кнопкой «Ручная сборка» на странице «Деплои».",
  "services.autoDeployDeliveryUnknown":
    "Проверяем, как push в отслеживаемую ветку доходит до bex… Если это не заканчивается, GitHub недоступен, и способ доставки не удаётся подтвердить.",
  "services.autoDeployOnSuccess": "Автодеплой включён.",
  "services.autoDeployChecksSuccess":
    "Автодеплой теперь ждёт успешного прохождения проверок CI.",
  "services.autoDeployOffSuccess": "Автодеплой выключен.",
  "services.autoDeployError":
    "Не удалось изменить автодеплой. Попробуйте ещё раз.",
  "services.deployHookTitle": "Deploy Hook",
  "services.deployHookDescription":
    "Запускайте деплой из CI с помощью одного секретного URL.",
  "services.deployHookURLLabel": "URL Deploy Hook",
  "services.deployHookReveal": "Показать URL Deploy Hook",
  "services.deployHookHide": "Скрыть URL Deploy Hook",
  "services.deployHookCopy": "Копировать URL Deploy Hook",
  "services.deployHookCopied": "URL Deploy Hook скопирован.",
  "services.deployHookCopyError": "Не удалось скопировать URL Deploy Hook.",
  "services.deployHookSecretHint":
    "Держите этот URL в секрете. Любой, у кого он есть, может развернуть этот сервис без API-ключа.",
  "services.deployHookRegenerate": "Пересоздать хук",
  "services.deployHookRegenerateTitle": "Пересоздать Deploy Hook?",
  "services.deployHookRegenerateWarning":
    "Текущий URL перестанет работать немедленно. Обновите все системы CI, cron-задания и интеграции, которые его используют.",
  "services.deployHookCancel": "Отменить",
  "services.deployHookRegenerateConfirm": "Пересоздать",
  "services.deployHookRegenerated":
    "Deploy Hook пересоздан. Старый URL больше не работает.",
  "services.deployHookRegenerateError":
    "Не удалось пересоздать Deploy Hook. Попробуйте ещё раз.",
  "services.deployHookLoadError": "Не удалось загрузить URL Deploy Hook.",
  "services.colType": "Тип",
  "services.typeWeb": "Web Service",
  "services.typePrivate": "Private Service",
  "services.typeWorker": "Background Worker",
  "services.typeCron": "Cron Job",
  "services.typeStatic": "Static Site",
  "services.staticCancel": "Отменить",
  "services.publishPathEscapes":
    "Этот путь выходит за пределы репозитория. Каталог публикации определяется относительно корневого каталога, поэтому уберите сегменты ...",
  "services.publishPathControlChar":
    "Не должно содержать управляющий символ или перевод строки",
  "services.publishPathLabel": "Каталог публикации",
  "services.publishPathPlaceholder": "dist",
  "services.publishPathEdit": "Изменить каталог публикации",
  "services.publishPathHint":
    "Относительный путь к каталогу с собранными ресурсами для публикации. Примеры: {build}, {dist} и {frontend}.",
  "services.publishPathSaved": "Каталог публикации обновлён",
  "services.publishPathRepublishNote": "Сайт скоро будет опубликован заново.",
  "services.publishPathError": "Не удалось обновить каталог публикации",
  "services.routesTitle": "Редиректы и рерайты",
  "services.routesHint":
    "Правила сопоставляются по порядку, побеждает первое совпадение. Редирект возвращает 301; рерайт отдаёт другой путь (SPA-фолбэк переписывает /* на /index.html). Сегмент :name захватывает один сегмент пути, напр. /blog/posts/:postid → /blog/:postid.",
  "services.routeAdd": "Добавить правило",
  "services.routeType": "Действие",
  "services.routeSource": "Источник",
  "services.routeDestination": "Назначение",
  "services.routeRewrite": "Рерайт",
  "services.routeRedirect": "Редирект",
  "services.routeTypeAria": "Действие правила {n}",
  "services.routeSourceAria": "Источник правила {n}",
  "services.routeDestinationAria": "Назначение правила {n}",
  "services.routeMoveUp": "Переместить правило {n} выше",
  "services.routeMoveDown": "Переместить правило {n} ниже",
  "services.routeRemove": "Удалить правило {n}",
  "services.routesLimitReached": "Достигнут лимит: {max} правил.",
  "services.routesLimitExceeded":
    "Допускается не более {max} правил. Удалите лишние правила для сохранения.",
  "services.routesSave": "Сохранить маршруты",
  "services.staticRuleRequired": "Обязательное поле",
  "services.staticRulePathSlash": "Должен быть путь, начинающийся с /",
  "services.staticRuleExternalHost":
    "Используйте обычный http(s) URL с фиксированным хостом, напр. https://example.org/new",
  "services.staticRuleRewritePublicHost":
    "Должен быть публично доступный хост, а не приватный, локальный (loopback), link-local или внутренний адрес",
  "services.staticRuleLocalPath": "Должен быть путь на этом сайте, а не //host",
  "services.staticRuleDestinationPathOrUrl": "Должен быть путь или URL http(s)",
  "services.staticRuleFixRows": "Исправьте отмеченные строки, чтобы сохранить.",
  "services.staticRuleEmptyRow":
    "Заполните или удалите пустую строку, чтобы сохранить.",
  "services.staticRuleRow": "Строка {row}:",
  "services.staticRulePathTooLong": "Не более 2048 байт",
  "services.staticRuleSourceRepeatsPlaceholder":
    "Каждый :name может встречаться в источнике только один раз",
  "services.staticRuleUndeclaredPlaceholder":
    "Использует :name, который не объявлен в источнике",
  "services.staticRuleHeaderNameTooLong": "Не более 256 символов",
  "services.staticRuleHeaderNameInvalid": "Недопустимое имя HTTP-заголовка",
  "services.staticRuleHeaderNameReserved":
    "Этот заголовок устанавливается сервером и не может быть переопределён",
  "services.staticRuleHeaderValueTooLong": "Не более 4096 байт",
  "services.staticRuleHeaderValueInvalid":
    "Содержит символ, недопустимый в значении заголовка",
  "services.staticRuleCookieDomain":
    "Set-Cookie не может задавать Domain на общем хостинге",
  "services.staticRoutesSaved": "Маршруты обновлены",
  "services.staticRoutesError": "Не удалось обновить маршруты",
  "services.headersTitle": "Заголовки ответа",
  "services.headersHint":
    "Пользовательские заголовки ответа добавляются к ответам с подходящим путём. Заголовки обрамления тела и соединения, такие как Content-Length, устанавливаются сервером и не могут быть переопределены. Задавайте Content-Encoding только для файлов, которые действительно хранятся в сжатом виде.",
  "services.headerAdd": "Добавить заголовок",
  "services.headerPath": "Путь",
  "services.headerName": "Название",
  "services.headerValue": "Значение",
  "services.headerPathAria": "Путь заголовка {n}",
  "services.headerNameAria": "Название заголовка {n}",
  "services.headerValueAria": "Значение заголовка {n}",
  "services.headerRemove": "Удалить заголовок {n}",
  "services.headersLimitReached": "Достигнут лимит: {max} заголовков.",
  "services.headersLimitExceeded":
    "Допускается не более {max} заголовков. Удалите лишние заголовки для сохранения.",
  "services.headersSave": "Сохранить заголовки",
  "services.staticHeadersSaved": "Заголовки обновлены",
  "services.staticHeadersError": "Не удалось обновить заголовки",
  "services.typeUnknown": "Сервис",
  "services.cronRunColDuration": "Длительность",
  "services.cronRunStatusSucceeded": "Запуск успешен",
  "services.cronRunStatusFailed": "Запуск не удался",
  "services.cronRunStatusCanceled": "Отменён",
  "services.cronRunStatusInProgress": "Выполняется",
  "services.cronRunStatusLastSuccessful": "Последний успешный запуск",
  "services.cronRunCancel": "Отменить",
  "services.cronRunCancelError": "Не удалось отменить запуск Cron Job.",
  "services.cronTriggerRun": "Запустить сейчас",
  "services.cronTriggerError":
    "Не удалось инициировать запуск. Попробуйте ещё раз чуть позже.",
  "services.cronTriggerForbidden": "У вас нет прав на запуск этого Cron Job.",
  "services.cronTriggerNoBuild":
    "Успешная сборка не найдена. Откройте {deploys}.",
  "services.cronTriggerSuspended":
    "Возобновите этот Cron Job, чтобы запустить его.",
  "services.cronRunsLoadMore": "Загрузить ещё",
  "services.cronRunsLoadingMore": "Загрузка…",
  "services.cronRunsLoadError": "Не удалось загрузить запуски Cron Job.",
  "services.cronRunsLoadFailed":
    "К сожалению, не удалось загрузить запуски этого Cron Job. Обновите страницу и попробуйте ещё раз.",
  "services.cronRunsSearchPlaceholder": "Поиск запусков Cron Job",
  "services.cronRunsSearchClear": "Очистить поиск",
  "services.cronRunsColRun": "Запуск",
  "services.cronRunsColTrigger": "Триггер",
  "services.cronRunTitle": "Запуск Cron Job",
  "services.cronRunStartedAgo": "Запущен {timestamp}",
  "services.cronRunBy": "пользователем {user}",
  "services.cronRunByYou": "вами",
  "services.cronRunCanceledBy": "Отменён пользователем {user}",
  "services.cronRunCanceledByYou": "Отменён вами",
  "services.cronRunTriggerScheduled": "По расписанию",
  "services.cronRunTriggerManual": "Вручную",
  "services.cronRunsNoMatchTitle": "Ничего не найдено",
  "services.cronRunsNoMatchBody":
    "Не нашли нужное? Измените запрос и проверьте, нет ли опечаток.",
  "services.cronRunsResetSearch": "Сбросить поиск",
  "services.cronRunsEmptyRecentTitle":
    "Этот Cron Job не запускался последние 90 дней.",
  "services.cronRunsEmptyRecentBody":
    "Можно запустить его вручную или дождаться следующего запуска по расписанию.",
  "services.cronRunsEmptyNeverTitle": "Этот Cron Job ещё не запускался.",
  "services.cronRunsEmptyNeverBody":
    "Он запустится после завершения первой сборки, или его можно запустить вручную.",
  "services.cronRunsCount_one": "{count} запуск",
  "services.cronRunsCount_few": "{count} запуска",
  "services.cronRunsCount_many": "{count} запусков",
  "services.cronRunsCount_other": "{count} запуска",
  "services.deleteOrSuspendTitle": "Удалить или приостановить",
  "services.deleteConfirmPrompt": "Введите {phrase} ниже для подтверждения.",
  "services.deleteCancel": "Отменить",
  "services.deleteServiceType": "Удалить {type}",
  "services.deleteConfirmResources":
    "Все ресурсы {name} немедленно перестанут работать. Это действие нельзя отменить.",
  "services.deleteConfirmQuestion":
    "Вы уверены, что хотите удалить этот сервис ({type})?",
  "services.deleteFailed":
    "Не удалось полностью удалить сервис. Попробовать ещё раз?",
  "services.suspendServiceType": "Приостановить {type}",
  "services.resumeServiceType": "Возобновить {type}",
  "services.suspendNotBilled": "Приостановленные сервисы не оплачиваются.",
  "services.suspendConfirmBody":
    "Подтвердите, что хотите приостановить {name}.",
  "services.suspendConfirmPrompt": "Введите {phrase} ниже для подтверждения.",
  "services.toastSuspended": "Сервис {name} приостановлен.",
  "services.toastSuspendError":
    "При приостановке {name} произошла ошибка. Попробуйте ещё раз.",
  "services.buildAndDeployTitle": "Сборка и деплой",
  "services.deleteSuccess": "{name} удалён",
  "services.newServiceButton": "Новый сервис",
  "services.createTitle": "Новый сервис",
  "services.createWebTitle": "Новый Web Service",
  "services.createWebDescription":
    "Разверните Web Service из Git-репозитория или образа Docker.",
  "services.createPrivateTitle": "Новый Private Service",
  "services.createPrivateDescription":
    "Разверните Private Service из Git-репозитория или образа Docker.",
  "services.createWorkerTitle": "Новый Background Worker",
  "services.createWorkerDescription":
    "Разверните Background Worker из Git-репозитория или образа Docker.",
  "services.createStaticTitle": "Новый Static Site",
  "services.createStaticDescription":
    "Соберите и разверните Static Site из Git-репозитория.",
  "services.createCronTitle": "Новый Cron Job",
  "services.createCronDescription":
    "Запускайте команду по повторяющемуся расписанию.",
  "services.createSourceTitle": "Исходный код",
  "services.createTabGitHub": "GitHub",
  "services.createTabPublicGit": "Публичный Git URL",
  "services.createTabImage": "Готовый образ",
  "services.createRepoSearchShort": "Поиск…",
  "services.createRepoCurrent": "Текущий",
  "services.createRepoSearchPlaceholder": "Поиск репозиториев…",
  "services.createRepoPrivateBadge": "Приватный",
  "services.createRepoEmpty": "Репозитории не найдены.",
  "services.createRepoNoMatch":
    "Нет репозиториев, соответствующих вашему запросу.",
  "services.createRepoEmptyHint":
    "Дайте bex доступ к репозиторию на GitHub или подключите другой аккаунт.",
  "services.createRepoLoadError": "Не удалось загрузить ваши репозитории.",
  "services.createRepoListLabel": "Репозитории",
  "services.createRepoClearSearch": "Сбросить поиск",
  "services.sourceNoChangesDeploy": "Нет изменений для деплоя.",
  "services.sourceNoChangesConnect": "Нет изменений для подключения.",
  "services.sourceSelectRepo": "Выберите репозиторий.",
  "services.sourceSelectBuildSource": "Выберите источник сборки.",
  "services.sourceEnterRepoUrl": "Введите URL репозитория.",
  "services.sourceEnterImage": "Введите образ.",
  "services.createRepoOpenCredentials": "Открыть «Учётные данные»",
  "services.sourcePending": "Новый источник: {source}",
  "services.sourceBranchLocked": "Доступно после выбора репозитория.",
  "services.sourceNoBuildSources": "Нет источников сборки для выбора.",
  "services.sourceFixField": "Заполните поля выше, чтобы продолжить.",
  "services.createRepoNoMatchHint":
    "Нет в списке? Дайте bex доступ к нему на GitHub или подключите другой аккаунт.",
  "services.sourceBranchLockedUrl": "Доступно после ввода URL репозитория.",
  "services.createGitConnectPromptTitle": "Подключить GitHub",
  "services.createGitConnectPromptBody":
    "Подключите аккаунт GitHub, чтобы разворачивать сервисы из приватных или публичных репозиториев.",
  "services.createPublicUrlLabel": "URL репозитория",
  "services.createPublicUrlPlaceholder": "https://github.com/you/your-repo",
  "services.createPublicUrlError":
    "Введите URL с https:// или SSH-URL GitHub (git@github.com:owner/repo.git).",
  "services.createPublicUrlFileError":
    "Укажите URL репозитория, а не страницы файла.",
  "services.createImageLabel": "URL образа",
  "services.createImagePlaceholder": "docker.io/library/nginx:latest",
  "services.imageCheckFullName": "Укажите полное имя образа.",
  "services.imageCheckGitRepository":
    "Недействительный URL образа — возможно, вы хотели развернуть Git-репозиторий?",
  "services.imageUrlDescription": "URL вашего внешнего образа.",
  "services.imageCheckHelper": "Разверните образ из реестра Docker",
  "services.imageCheckChecking": "Проверяем образ",
  "services.imageCheckDoesNotExist":
    "Публичный образ не найден. Похоже, вы используете приватный образ: добавьте учётные данные или проверьте URL образа на ошибки.",
  "services.imageCheckDoesNotExistWithCredential":
    "Указанные URL образа и учётные данные реестра недействительны.",
  "services.imageCheckInvalidUrl": "Указанный URL образа недействителен.",
  "services.imageCheckInvalidCredential":
    "Указанные учётные данные реестра недействительны.",
  "services.imageCheckUnsupportedPlatform":
    "Указанный URL ведёт к образу для недопустимой платформы. Образы должны быть собраны для платформы linux/amd64.",
  "services.imageCheckTooLarge":
    "Сжатый размер этого Docker-образа превышает допустимый лимит.",
  "services.imageCheckError": "Произошла ошибка.",
  "services.imageCheckPublic":
    "Это публичный образ, доступный без учётных данных.",
  "services.imageCheckAuthorized":
    "Нам удалось получить доступ к этому образу с выбранными учётными данными.",
  "services.createBlockedImageChecking": "Проверяем образ…",
  "services.createBlockedImage":
    "Этот образ нельзя развернуть. Проверьте URL образа и учётные данные.",
  "services.sourceCheckingImage": "Проверяем образ…",
  "services.createRegistryCredentialLabel": "Учётные данные реестра",
  "services.createRegistryCredentialPlaceholder":
    "Выберите учётные данные реестра",
  "services.createRegistryCredentialNone":
    "Без учётных данных — публичный образ",
  "services.createRegistryCredentialDescription":
    "Выберите сохранённые учётные данные рабочего пространства, если образ или базовый образ Dockerfile приватный.",
  "services.registryCredentialEmpty": "Нет сохранённых учётных данных реестра.",
  "services.registryCredentialListError":
    "Не удалось загрузить учётные данные реестра.",
  "services.registryCredentialManage": "Управление учётными данными реестра",
  "services.registryCredentialAdd": "Добавить учётные данные",
  "services.registryCredentialSave": "Сохранить учётные данные",
  "services.registryCredentialSaved": "Учётные данные реестра обновлены.",
  "services.registryCredentialCleared": "Учётные данные реестра удалены.",
  "services.registryCredentialError":
    "Не удалось обновить учётные данные реестра.",
  "services.headerRegistryCredential": "Учётные данные реестра:",
  "services.createSettingsTitle": "Настройки",
  "services.createFieldName": "Название",
  "services.createFieldNamePlaceholder": "my-service",
  "services.createFieldNameError":
    "Введите название не длиннее 100 символов, без переводов строки и управляющих символов.",
  "services.createFieldNameResourceName": "Имя ресурса: {name}",
  "services.createFieldNameTaken": "Название уже используется",
  "services.createFieldNameUseSuggestion": "Использовать {name}",
  "services.createFieldNameChecking": "Проверка доступности…",
  "services.createFieldBranch": "Ветка",
  "services.createFieldBranchPlaceholder": "Ветка репозитория по умолчанию",
  "services.createFieldRootDir": "Корневой каталог",
  "services.createFieldRootDirPlaceholder": "напр. backend",
  "services.createFieldRootDirHint":
    "Подкаталог, из которого выполняется сборка. Оставьте пустым, чтобы использовать корень репозитория.",
  "services.createFieldRuntime": "Среда выполнения",
  "services.createFieldBuildCommand": "Команда сборки",
  "services.createFieldStartCommand": "Команда запуска",
  "services.createFieldDockerfilePath": "Путь к Dockerfile",
  "services.createFieldDockerfilePathPlaceholder": "Dockerfile",
  "services.createFieldDockerfilePathHint":
    "Путь относительно корневого каталога. Оставьте пустым для Dockerfile.",
  "services.createFieldDockerCommand": "Docker-команда",
  "services.createFieldDockerCommandPlaceholder":
    "Использовать CMD из Dockerfile",
  "services.imageCommandPlaceholder":
    "Использовать команду образа по умолчанию",
  "services.createRuntimeNode": "Node",
  "services.createRuntimePython": "Python 3",
  "services.createRuntimeGo": "Go",
  "services.createRuntimeRuby": "Ruby",
  "services.createRuntimeRust": "Rust",
  "services.createRuntimeElixir": "Elixir",
  "services.createRuntimeDocker": "Docker",
  "services.createFieldPlan": "Тариф вычислений",
  "services.createFieldAutoDeploy": "Автодеплой при push",
  "services.createFieldAutoDeployHint":
    "Автоматически разворачивать заново при push в эту ветку.",
  "services.createCancel": "Отмена",
  "services.createSubmit": "Развернуть сервис",
  "services.createSuccess": "Развёртывание {name}…",
  "services.createError": "Не удалось создать {name}. Повторите попытку.",
  "services.scaleSuccess_one": "Масштабирование до {count} инстанса…",
  "services.scaleSuccess_few": "Масштабирование до {count} инстансов…",
  "services.scaleSuccess_many": "Масштабирование до {count} инстансов…",
  "services.scaleSuccess_other": "Масштабирование до {count} инстанса…",
  "services.scaleError": "Не удалось изменить число инстансов.",
  "services.createTypePickerTitle": "Тип сервиса",
  "services.createTypeWebDesc": "Откройте сервис по публичному URL",
  "services.createTypePrivateDesc": "Доступен только внутри сети платформы",
  "services.createTypeWorkerDesc": "Фоновая обработка без порта и URL",
  "services.createTypeCronDesc": "Запуск команды по расписанию",
  "services.createTypeStaticDesc":
    "Сборка и раздача статического сайта из объектного хранилища",
  "services.createFieldSchedule": "Расписание",
  "services.createFieldSchedulePlaceholder": "*/5 * * * *",
  "services.createFieldScheduleError":
    "Введите корректное cron-выражение из 5 полей, напр. 0 0 * * *.",
  "services.createFieldCommand": "Команда",
  "services.createFieldCommandPlaceholder": "python script.py",
  "services.createFieldCommandHint": "Команда для периодического запуска.",
  "services.createFieldPublishPath": "Каталог публикации",
  "services.createFieldPublishPathPlaceholder": "например, dist",
  "services.createFieldPublishPathHint":
    "Папка с собранным сайтом относительно корневого каталога (например, dist или . для самого корневого каталога).",
  "services.createFieldPublishPathRequired":
    "Обязательное поле. Укажите каталог с результатом сборки, который будет корнем сайта, относительно корневого каталога (напр. dist, build, public или . для самого корневого каталога — корня репозитория, если корневой каталог пуст).",
  "services.createNoPublicUrlNote": "У этого типа сервиса нет публичного URL.",
  "services.createFieldEnvVarsTitle": "Переменные окружения",
  "services.createFieldEnvVarsAdd": "Добавить переменную",
  "services.envRowKey": "Ключ переменной {n}",
  "services.envRowValue": "Значение переменной {n}",
  "services.envRowGenerate": "Сгенерировать значение для переменной {n}",
  "services.envRowRemove": "Удалить переменную {n}",
  "services.fileRowName": "Имя файла для секретного файла {n}",
  "services.fileRowContent": "Содержимое секретного файла {n}",
  "services.fileRowRemove": "Удалить секретный файл {n}",
  "services.createFieldEnvVarsKey": "Ключ",
  "services.createFieldEnvVarsValue": "Значение",
  "services.createFieldEnvVarsKeyPlaceholder": "KEY_NAME",
  "services.createFieldEnvVarsValuePlaceholder": "значение",
  "services.createFieldSecretFilesTitle": "Секретные файлы",
  "services.createFieldSecretFilesAdd": "Добавить секретный файл",
  "services.createFieldSecretFilesNamePlaceholder": "credentials.json",
  "services.createFieldSecretFilesContentPlaceholder":
    "Вставьте содержимое секрета",
  "services.createFieldEnvironmentTitle": "Проект и окружение",
  "services.createFieldProject": "Проект",
  "services.createFieldProjectNone": "Без проекта",
  "services.createFieldEnvironment": "Окружение",
  "services.createFieldEnvironmentNone": "Без окружения",
  "services.createFieldEnvironmentHint":
    "При выборе окружения сервис также добавляется в его родительский проект.",
  "services.navEvents": "События",
  "services.navDeploys": "Деплои",
  "services.navRuns": "Запуски",
  "services.navDisk": "Диск",
  "services.diskDescription":
    "Подключите SSD, чтобы данные файловой системы сервиса сохранялись между деплоями. Диски тарифицируются по $0.175 за ГБ в месяц.",
  "services.diskEmptyTitle": "Диск не подключён",
  "services.diskEmptyBody":
    "Между деплоями и перезапусками сохраняются только файлы по пути монтирования диска.",
  "services.diskPaidOnly":
    "Для дисков нужен платный тариф вычислений. Перейдите на другой тариф сервиса, чтобы подключить диск.",
  "services.diskPendingPaidDeploy":
    "Этот сервис всё ещё работает на тарифе Free. Выполните деплой сохранённого вычислительного тарифа перед добавлением диска.",
  "services.diskApplyingPaidDeploy":
    "Этот сервис всё ещё работает на тарифе Free. Добавить диск можно будет, когда завершится текущий деплой.",
  "services.diskPendingFreeDeploy":
    "Понижение до тарифа Free сохранено для следующего деплоя. Для дисков нужен платный тариф вычислений.",
  "services.diskApplyingFreeDeploy":
    "Понижение до тарифа Free вступит в силу, когда завершится текущий деплой. Для дисков нужен платный тариф вычислений.",
  "services.diskSingleInstanceOnly":
    "Сервисы с постоянным диском могут работать только в одном экземпляре. Уменьшите количество экземпляров до 1 перед добавлением диска.",
  "services.diskAutoscalingUnsupported":
    "Сервисы с постоянным диском не поддерживают автомасштабирование. Отключите автомасштабирование перед добавлением диска.",
  "services.diskAddAction": "Добавить диск",
  "services.createDiskRemove": "Убрать диск",
  "services.createEnvGroupsDescription":
    "Группы окружения — это наборы переменных окружения и секретных файлов, которые можно использовать в нескольких сервисах.",
  "services.createEnvGroupPlaceholder": "Выберите группу окружения…",
  "services.createEnvGroupRowLabel": "Подключённая группа окружения {n}",
  "services.createEnvGroupAddLabel": "Подключить группу окружения",
  "services.diskLoadErrorTitle": "Не удалось загрузить диск этого сервиса",
  "services.diskWarningsTitle": "Обратите внимание:",
  "services.diskWarningZeroDowntime":
    "Подключение диска отключает деплои без простоя для сервиса.",
  "services.diskWarningSingleInstance":
    "Сервисы с подключённым диском нельзя масштабировать на несколько инстансов.",
  "services.diskWarningOnePerService":
    "К одному сервису можно подключить не более одного диска.",
  "services.diskWarningMountPathOnly":
    "Сохраняются только файлы по пути монтирования диска.",
  "services.diskWarningNoSharing":
    "Другие сервисы не имеют доступа к диску этого сервиса.",
  "services.diskMountPathLabel": "Путь монтирования",
  "services.diskMountPathHint":
    "Абсолютный путь монтирования диска. Между деплоями сохраняются только файлы по этому пути. Не может быть корневым каталогом (/).",
  "services.diskMountPathRequired": "Введите путь монтирования.",
  "services.diskMountPathAbsolute":
    "Путь монтирования должен быть абсолютным (начинаться с /).",
  "services.diskMountPathTooLong":
    "Путь монтирования должен содержать не более 255 символов.",
  "services.diskMountPathNotRoot":
    "Путь монтирования не может быть корневым каталогом или заканчиваться слэшем.",
  "services.diskMountPathReserved":
    "Этот путь зарезервирован платформой. Смонтируйте вместо него его подкаталог.",
  "services.diskMountPathInvalidChars":
    "Путь монтирования не может содержать двоеточия (:) или управляющие символы.",
  "services.diskMountPathNotCanonical":
    "Путь монтирования должен быть каноническим и не содержать сегментов '//', '.' или '..'.",
  "services.diskSizeLabel": "Размер",
  "services.diskSizeHint":
    "Размер можно увеличить позже, но нельзя уменьшить. Рекомендуем начать с наименьшего значения, подходящего для вашей задачи.",
  "services.diskSizeRange": "Укажите целое число ГБ от {min} до {max}.",
  "services.diskSizeAboveMax": "Для размера больше 1 ТБ {support}.",
  "services.diskSizeChip": "{size} ГБ",
  "services.diskAddSuccess": "Диск подключён. Сервис разворачивается заново.",
  "services.diskGrowLabel": "Увеличить размер (ГБ)",
  "services.diskGrowAction": "Увеличить размер",
  "services.diskGrowHint":
    "Увеличение размера не вызывает простоя, а добавленное место становится доступно в течение нескольких секунд. Уменьшить диск нельзя.",
  "services.diskResizeSuccess": "Размер диска увеличен.",
  "services.diskDeleteAction": "Удалить диск",
  "services.diskDeleteTitle": "Удалить этот диск?",
  "services.diskDeleteWarning":
    "Все данные на диске будут потеряны, а сервис сразу потеряет к нему доступ. Его снимки тоже будут удалены. Это действие нельзя отменить.",
  "services.diskDeleteConfirm": "Удалить диск",
  "services.diskDeleteSuccess": "Диск удалён.",
  "services.diskSnapshotsTitle": "Снимки",
  "services.diskSnapshotsDescription":
    "Восстановите диск до ранее сохранённого состояния. bex создаёт снимок каждого диска раз в 24 часа. Снимки доступны в течение семи дней после создания. {dataLoss}",
  "services.diskSnapshotsDataLossWarning":
    "Все изменения на диске, произошедшие после выбранного снимка, будут потеряны!",
  "services.diskSnapshotsCadenceNotice":
    "Снимки диска создаются каждые 24 часа.",
  "services.diskSnapshotsNotConfiguredTitle": "Снимки не настроены",
  "services.diskSnapshotsNotConfiguredBody":
    "В этой установке bex не настроено объектное хранилище для снимков дисков, поэтому снимки не создаются. Ваши данные не затронуты — попросите оператора включить снимки.",
  "services.diskSnapshotsEmptyTitle": "Снимков пока нет",
  "services.diskSnapshotsEmptyBody":
    "Первый снимок будет создан при следующем ночном запуске.",
  "services.diskSnapshotsFailedTitle": "Не удалось создать последний снимок",
  "services.diskSnapshotsFailedReadBody":
    "Часть этого диска не удалось прочитать, поэтому снимок не создан и последние изменения не защищены резервной копией. Существующие снимки не затронуты. Если ошибка повторится, {support}.",
  "services.diskSnapshotsFailedUploadBody":
    "Не удалось сохранить снимок в хранилище, поэтому последние изменения не защищены резервной копией. Существующие снимки не затронуты; при следующем ночном запуске будет новая попытка.",
  "services.diskSnapshotsFailedConfigBody":
    "Задача создания снимка не смогла корректно запуститься, поэтому последние изменения не защищены резервной копией. Существующие снимки не затронуты. {support}.",
  "services.diskSnapshotsFailedOtherBody":
    "Последняя попытка создать снимок не удалась, поэтому последние изменения не защищены резервной копией. Существующие снимки не затронуты. Если ошибка повторится, {support}.",
  "services.diskSnapshotsOverdueTitle": "Нет свежего снимка",
  "services.diskSnapshotsOverdueBody":
    "Ночной снимок, ожидавшийся к {dueBy}, не создан, поэтому последние изменения этого диска не защищены резервной копией. Существующие снимки не затронуты. Если проблема не исчезнет, {support}.",
  "services.diskSnapshotsNotRunningTitle": "Снимки не создаются",
  "services.diskSnapshotsNotRunningBody":
    "bex не удалось запланировать ночные снимки этого диска, поэтому новые изменения не защищены резервной копией. Существующие снимки не затронуты. {support}.",
  "services.diskSnapshotsUnavailableTitle": "Снимки недоступны",
  "services.diskRestoreDatabaseWarning":
    "Не восстанавливайте диск, чтобы вернуть базу данных, которая на нём работает, — подмена файлов под работающей базой может её повредить. Используйте резервное копирование и восстановление самой базы данных.",
  "services.diskRestoreAction": "Восстановить",
  "services.diskRestoreTitle": "Восстановить из этого снимка?",
  "services.diskRestoreWarning":
    "Сервис остановится, диск будет заменён этим снимком, и сервис перезапустится. {dataLoss} Это действие нельзя отменить.",
  "services.diskRestoreDataLossClause":
    "Всё, что записано после снимка, будет потеряно.",
  "services.diskRestoreConfirm": "Восстановить диск",
  "services.diskUnsupportedType":
    "Для постоянных дисков нужен долгоживущий инстанс, к которому их можно примонтировать, поэтому они доступны для Web Service, Private Service и Background Worker.",
  "services.diskSudoPrompt": "Чтобы продолжить, введите {phrase}",
  "services.diskConfigTitle": "Конфигурация диска",
  "services.diskConfigDescription":
    "Настройте путь монтирования и размер этого диска.",
  "services.diskSizeUnit": "ГБ",
  "services.diskEditAction": "Изменить",
  "services.diskDeleteCardTitle": "Удалить диск",
  "services.diskDeleteCardDescription":
    "Диск будет отключён от этого сервиса, а все данные на нём будут удалены без возможности восстановления.",
  "services.diskRestoreStarted":
    "Диск восстанавливается. Сервис остановлен до завершения.",
  "services.diskRestorePendingTitle": "Восстановление снимка ожидает запуска",
  "services.diskRestoreRunningTitle": "Идёт восстановление снимка",
  "services.diskRestoreActiveBody":
    "Сервис остановлен на время восстановления снимка. Новое восстановление нельзя запустить до завершения текущего.",
  "services.diskRestoreFailedTitle": "Не удалось восстановить снимок",
  "services.diskRestoreFailedBody":
    "Сервис удерживается на 0 репликах, чтобы защитить диск от неполных данных. Повторите восстановление снимка ниже или удалите диск для восстановления.",
  "services.diskRestoreSucceededTitle": "Восстановление снимка завершено",
  "services.diskRestoreSucceededBody":
    "Последнее восстановление снимка завершилось {completedAt}.",
  "services.diskRestoreSucceededBodyNoTime":
    "Последнее восстановление снимка завершилось.",
  "services.navShell": "Shell",
  "services.navCompute": "Вычисления",
  "services.eventsCount_one": "{count} событие",
  "services.eventsCount_few": "{count} события",
  "services.eventsCount_many": "{count} событий",
  "services.eventsCount_other": "{count} события",
  "services.eventsCountAtLeast_one": "{count}+ событие",
  "services.eventsCountAtLeast_few": "{count}+ события",
  "services.eventsCountAtLeast_many": "{count}+ событий",
  "services.eventsCountAtLeast_other": "{count}+ события",
  "services.eventsEmptyTitle": "Событий пока нет",
  "services.eventsEmpty": "Здесь появятся деплои и изменения сервиса.",
  "services.eventsErrorTitle": "События недоступны",
  "services.eventsErrorDescription":
    "Не удалось загрузить события этого сервиса.",
  "services.eventsRetry": "Повторить",
  "services.eventsLoadOlder": "Загрузить более старые события",
  "services.eventsLoadingOlder": "Загрузка более старых событий…",
  "services.eventsHistoryEnd": "Вы дошли до начала истории этого сервиса.",
  "services.eventsFilter": "Фильтр событий",
  "services.eventsFilterSelected": "Типы событий: {count}",
  "services.eventsFilterSearch": "Поиск типов событий",
  "services.eventsFilterShowAll": "Показать все события",
  "services.eventsShownOf": "Показано {shown} из {total}",
  "services.eventsFilterAll": "Все события",
  "services.eventsFilterNoMatches":
    "Нет типов событий, соответствующих вашему запросу.",
  "services.eventsFilterEmptyTitle": "Нет подходящих событий",
  "services.eventsFilterEmpty":
    "Выберите больше типов событий или загрузите более старую историю.",
  "services.eventsFilterNoneTitle": "Не выбран ни один тип событий",
  "services.eventsFilterNone":
    "Выберите хотя бы один тип, чтобы увидеть события.",
  "services.eventsFilterGroup.deploy": "Деплой",
  "services.eventsFilterGroup.serviceStatus": "Статус сервиса",
  "services.eventsFilterGroup.scaling": "Масштабирование",
  "services.eventsFilterGroup.maintenanceMode": "Режим обслуживания",
  "services.eventsFilterGroup.edgeCache": "Edge-кеш",
  "services.eventsFilterGroup.configuration": "Конфигурация",
  "services.eventsFilterGroup.other": "Другое",
  "services.eventsActor": "— {actor}",
  "services.eventsActorYou": "— вами",
  "services.eventsDeployReference": "Деплой {id}",
  "services.eventsTriggerRollback": "Откат",
  "services.eventsTriggerApi": "Запущено через {client}",
  "services.eventsTriggerApiBy": "Запущено пользователем {user} через {client}",
  "services.eventsTriggerApiByYou": "Запущено вами через {client}",
  "services.eventsTriggerManual": "Запущено вручную из панели управления",
  "services.eventsTriggerManualByYou":
    "Вы запустили вручную из панели управления",
  "services.eventsTriggerManualBy":
    "Запущено вручную пользователем {user} из панели управления",
  "services.eventsTriggerEnvUpdated": "Окружение обновлено",
  "services.eventsTriggerEnvUpdatedByYou": "Вы обновили окружение",
  "services.eventsTriggerEnvUpdatedBy":
    "Окружение обновлено пользователем {user}",
  "services.eventsTriggerProperty": "Обновлён параметр «{property}»",
  "services.eventsTriggerPropertyByYou": "Вы обновили параметр «{property}»",
  "services.eventsTriggerPropertyBy":
    "Параметр «{property}» обновлён пользователем {user}",
  "services.eventsTriggerRollbackTo": "Откат к {target}",
  "services.eventsTriggerRollbackToByYou": "Вы выполнили откат к {target}",
  "services.eventsTriggerRollbackToBy":
    "Откат к {target} выполнен пользователем {user}",
  "services.eventsTriggerNewCommit": "Автодеплой нового коммита",
  "services.eventsTriggerNewBuild": "Автодеплой новой сборки",
  "services.eventsTriggerDeployHook": "Запущено через Deploy Hook",
  "services.eventsTriggerClearCache": "Кэш сборки очищен",
  "services.eventsTriggerDeployedByRender":
    "Платформа регулярно выполняет обслуживание без простоя.",
  "services.eventsTypeFirstDeployStarted": "Первый деплой запущен",
  "services.eventsTypeFirstBuildStarted": "Первая сборка запущена",
  "services.eventsTypeFirstBuildBlocked": "Первая сборка заблокирована",
  "services.eventsTypeDeployStarted": "Деплой начат",
  "services.eventsTypeDeployFinished": "Деплой завершён",
  "services.eventsTypeZeroDowntimeRedeployStarted":
    "Начат повторный деплой без простоя",
  "services.eventsTypeZeroDowntimeRedeployEnded":
    "Завершён повторный деплой без простоя",
  "services.eventsRedeployTrigger.node_replacement": "Узел заменён",
  "services.eventsRedeployTrigger.node_consolidation":
    "Узел удалён автомасштабированием",
  "services.eventsTypePipelineMinutesExhausted": "Минуты пайплайна исчерпаны",
  "services.eventsTypeEdgeCacheEnabled": "Edge-кеш включён",
  "services.eventsTypeEdgeCacheDisabled": "Edge-кеш отключён",
  "services.eventsTypeEdgeCachePurged": "Edge-кеш очищен",
  "services.eventsTypeImagePullFailed": "Не удалось загрузить образ",
  "services.eventsTypeArtifactFetchFailed": "Не удалось получить артефакт",
  "services.eventsTypeArtifactSourceChanged": "Источник сборки изменён",
  "services.eventsArtifactSourceChanged": "Источник сборки {from} → {to}",
  "services.eventsArtifactSourceLinked": "Привязан источник сборки {to}",
  "services.eventsArtifactSourceUnlinked": "Отвязан источник сборки {from}",
  "services.eventsBuildReference": "Сборка {id}",
  "services.eventsTypeSuspended": "Приостановлен",
  "services.eventsTypeResumed": "Возобновлён",
  "services.eventsTypeRestarted": "Сервер перезапущен",
  "services.eventsTypeInstanceFailed": "Сбой инстанса",
  "services.eventsTypeDiskUsageHigh": "Высокое использование диска",
  "services.eventsTypeDiskUsageRecovered": "Использование диска пришло в норму",
  "services.eventsDiskUsage":
    "Диск {disk} в {mountPath}: использовано {usage}% (порог {threshold}%)",
  "services.eventsTypeHardwareFailure": "Аппаратный сбой",
  "services.eventsTypeServiceSuspended": "Сервис приостановлен",
  "services.eventsTypeServiceResumed": "Сервис возобновлён",
  "services.eventsTypeServiceHibernated": "Сервис уснул",
  "services.eventsTypeServiceWoken": "Сервис проснулся",
  "services.eventsTypeServiceRecovered": "Сервис восстановлен",
  "services.eventsTypePlanChanged": "Тип инстанса изменён",
  "services.eventsTypeInstanceCountChanged": "Число инстансов изменено",
  "services.eventsTypeAutoscalingChanged":
    "Конфигурация автомасштабирования изменена",
  "services.eventsTypeAutoscalingStarted": "Автомасштабирование началось",
  "services.eventsTypeAutoscalingEnded": "Автомасштабирование завершено",
  "services.eventsTypeBranchChanged": "Ветка изменена",
  "services.eventsTypeCommitIgnored": "Коммит проигнорирован",
  "services.eventsTypeJobStarted": "Задача запущена",
  "services.eventsTypeJobCanceled": "Задача отменена",
  "services.eventsTypeJobRunEnded": "Задача завершена",
  "services.eventsTypeBuildStarted": "Сборка начата",
  "services.eventsTypeBuildEnded": "Сборка завершена",
  "services.eventsTypePreDeployStarted": "Команда перед деплоем запущена",
  "services.eventsTypePreDeployEnded": "Команда перед деплоем завершена",
  "services.eventsTypeInitialDeployHookStarted": "Хук первого деплоя запущен",
  "services.eventsTypeInitialDeployHookEnded": "Хук первого деплоя завершён",
  "services.eventsTypeBranchDeleted": "Ветка удалена",
  "services.eventsTypeMaintenanceModeChanged":
    "Конфигурация режима обслуживания изменена",
  "services.eventsTypeMaintenanceModeUriUpdated":
    "URI режима обслуживания обновлён",
  "services.eventsInstanceReference": "Инстанс {id}",
  "services.eventsReplicaChange": "Инстансы {from} → {to}",
  "services.eventsAutoscalingChange": "Автомасштабирование {from} → {to}",
  "services.eventsAutoscalingOff": "Выкл.",
  "services.eventsAutoscalingRange": "{min}–{max} инстансов",
  "services.eventsAutoscalingRangeCPU": "{min}–{max} инстансов, CPU {cpu}%",
  "services.eventsAutoscalingRangeMemory":
    "{min}–{max} инстансов, память {memory}%",
  "services.eventsAutoscalingRangeCPUMemory":
    "{min}–{max} инстансов, CPU {cpu}%, память {memory}%",
  "services.eventsPlanChange": "Тариф вычислений {from} → {to}",
  "services.eventsBranchChange": "Ветка {from} → {to}",
  "services.eventsAutoDeployDisabledReason.setting_change":
    "Отключено в настройках",
  "services.eventsAutoDeployDisabledReason.rollback":
    "Отключено откатом, чтобы последующие пуши его не заменили",
  "services.eventsAutoDeployDisabledReason.manual_deploy":
    "Отключено деплоем конкретного коммита, чтобы последующие пуши его не заменили",
  "services.eventsBranchDeleted":
    "Ветка {branch} удалена — автодеплой отключён",
  "services.eventsStatus.succeeded": "Успешно",
  "services.eventsStatus.failed": "Сбой",
  "services.eventsStatus.canceled": "Отменено",
  "services.eventsReason.superseded": "Этот деплой заменён более новым.",
  "services.eventsReason.image_pull_backoff":
    "Среде выполнения не удалось загрузить указанный образ.",
  "services.eventsReason.readiness_failed":
    "Запущенный инстанс не прошёл проверку работоспособности.",
  "services.eventsReason.root_directory":
    "Ни один изменённый файл не относится к корневому каталогу сервиса.",
  "services.eventsReason.build_filter":
    "Изменённые файлы не прошли фильтры сборки сервиса.",
  "services.eventsReason.skip_phrase":
    "Сообщение коммита запрашивает пропустить этот деплой.",
  "services.eventsReason.non_zero_exit":
    "Запуск завершился со статусом {exitCode}.",
  "services.eventsReason.oom_killed":
    "Запуску не хватило памяти, и он был остановлен.",
  "services.eventsReason.instance.non_zero_exit":
    "Процесс инстанса завершился со статусом {exitCode} и был перезапущен.",
  "services.eventsReason.instance.oom_killed":
    "Инстансу не хватило памяти (лимит {memory}), и он был перезапущен.",
  "services.eventsReason.instance.readiness_failed_result":
    "Запущенный инстанс не прошёл проверку работоспособности: {result}.",
  "services.eventsReason.instance.oom_killed_no_limit":
    "Инстансу не хватило памяти, и он был перезапущен.",
  "services.eventsReason.build.oom_killed":
    "Сборке не хватило памяти (лимит {memory}).",
  "services.eventsReason.build.oom_killed_no_limit":
    "Сборке не хватило памяти.",
  "services.eventsReason.instance.evicted": "Инстанс был вытеснен и заменён.",
  "services.eventsReason.instance.evicted_reason":
    "Инстанс был вытеснен и заменён. {result}",
  "services.eventsReason.early_exit":
    "Процесс инстанса завершился и был перезапущен. Сервис должен работать постоянно.",
  "services.eventsReason.disk_restore_failed":
    "Не удалось восстановить диск из снимка, поэтому сервис остановлен.",
  "services.eventsReason.health_check_restart":
    "Инстанс раз за разом не проходил проверку работоспособности и был перезапущен.",
  "services.eventsReason.instance.health_check_restart_result":
    "Инстанс раз за разом не проходил проверку работоспособности и был перезапущен. Последний результат: {result}.",
  "services.eventsReason.instance.health_check_restart_137":
    "Код выхода 137 (SIGKILL): инстанс не завершился корректно при перезапуске из-за повторяющихся сбоев проверки работоспособности.",
  "services.eventsReason.instance.health_check_restart_exit":
    "При перезапуске его процесс завершился с кодом {exitCode}.",
  "services.eventsReason.evicted": "Запуск был вытеснен с узла до завершения.",
  "services.eventsReason.timed_out":
    "Запуск достиг 12-часового лимита и был остановлен.",
  "services.eventsReason.retries_exhausted":
    "Ошибка при каждой повторной попытке.",
  "services.eventsReason.job.non_zero_exit":
    "Задача завершилась со статусом {exitCode}.",
  "services.eventsReason.job.oom_killed":
    "Задаче не хватило памяти (лимит {memory}), и она была остановлена.",
  "services.eventsReason.job.oom_killed_no_limit":
    "Задаче не хватило памяти, и она была остановлена.",
  "services.eventsReason.job.evicted":
    "Задача была вытеснена с узла до завершения.",
  "services.eventsReason.job.evicted_reason":
    "Задача была вытеснена с узла до завершения. {result}",
  "services.eventsReason.job.timed_out":
    "Задача достигла 30-дневного лимита и была остановлена.",
  "services.eventsTypeCronRunStarted": "Запуск Cron начат",
  "services.eventsTypeCronRunFinished": "Запуск Cron завершён",
  "services.eventsTypeEnvVarsChanged": "Переменные окружения изменены",
  "services.eventsTypeEnvironmentChanged": "Конфигурация окружения изменена",
  "services.eventsTypeServiceMoved": "Сервис перемещён",
  "services.eventsProjectChange": "Проект {from} → {to}",
  "services.eventsEnvironmentChange": "Окружение {from} → {to}",
  "services.eventsPlacementNone": "нет",
  "services.eventsTypeEnvGroupLinked": "Группа окружения подключена",
  "services.eventsTypeEnvGroupUnlinked": "Группа окружения отключена",
  "services.eventsEnvGroupLinkedNamed": "Группа окружения {name} подключена",
  "services.eventsEnvGroupUnlinkedNamed": "Группа окружения {name} отключена",
  "services.eventsCustomDomainAddedNamed":
    "Пользовательский домен {name} добавлен",
  "services.eventsCustomDomainRemovedNamed":
    "Пользовательский домен {name} удалён",
  "services.eventsCustomDomainVerifiedNamed":
    "Пользовательский домен {name} подтверждён",
  "services.eventsDisplayNameChange": "Название {from} → {to}",
  "services.eventsTypeAutoDeployChanged": "Автодеплой обновлён",
  "services.eventsTypeIdleTimeoutChanged": "Тайм-аут простоя обновлён",
  "services.eventsTypeDisplayNameChanged": "Отображаемое название изменено",
  "services.eventsTypeCustomDomainAdded": "Пользовательский домен добавлен",
  "services.eventsTypeCustomDomainRemoved": "Пользовательский домен удалён",
  "services.eventsTypeCustomDomainVerified":
    "Пользовательский домен подтверждён",
  "services.eventsTypeDiskCreated": "Диск создан",
  "services.eventsTypeDiskUpdated": "Диск обновлён",
  "services.eventsTypeDiskDeleted": "Диск удалён",
  "services.eventsTypeDiskSnapshotRestored": "Снимок диска восстановлен",
  "services.eventsTypeNotificationsChanged": "Уведомления о сбоях обновлены",
  "services.eventsTypeSubdomainPolicyChanged": "Поддомен платформы обновлён",
  "services.eventsTypeStaticSiteChanged": "Настройки Static Site изменены",
  "services.eventsFilterType.autoDeployEnabled": "Автодеплой включён",
  "services.eventsFilterType.autoDeployDisabled": "Автодеплой отключён",
  "services.eventsFilterType.autoDeployChanged": "Автодеплой обновлён (устар.)",
  "services.eventsFilterType.publishPathChanged": "Каталог публикации изменён",
  "services.eventsFilterType.routesChanged": "Редиректы и перезаписи изменены",
  "services.eventsFilterType.headersChanged": "Заголовки изменены",
  "services.eventsFilterType.rootDirectoryChanged": "Корневой каталог изменён",
  "services.eventsFilterType.dockerfilePathChanged":
    "Путь к Dockerfile изменён",
  "services.eventsFilterType.dockerContextChanged":
    "Контекст сборки Docker изменён",
  "services.eventsFilterType.buildFilterChanged": "Фильтр сборки изменён",
  "services.eventsFilterType.commandsChanged": "Команды изменены",
  "services.eventsFilterType.sourceChanged": "Источник изменён",
  "services.eventsFilterType.preDeployCommandChanged":
    "Команда перед деплоем изменена",
  "services.eventsFilterType.maxShutdownDelayChanged":
    "Максимальная задержка остановки изменена",
  "services.eventsFilterType.deployHookRegenerated": "Деплой-хук создан заново",
  "services.eventsTypeBuildSettingsChanged":
    "Настройки сборки и деплоя изменены",
  "services.eventsTypePortChanged": "Порт изменён",
  "services.eventsTypeServiceChanged": "Настройки сервиса изменены",
  "services.eventsManualDeploy": "Ручной деплой",
  "services.deployMenuLatestCommit": "Развернуть последний коммит",
  "services.deployMenuClearCache": "Очистить кеш сборки и развернуть",
  "services.deployMenuRestart": "Перезапустить сервис",
  "services.deployMenuSpecificCommit": "Развернуть конкретный коммит",
  "services.deployCommitTitle": "Развернуть конкретный коммит",
  "services.deployCommitBody":
    "Разверните сервис на указанном коммите из любой ветки.",
  "services.deployCommitLabel": "SHA коммита",
  "services.deployCommitInvalid":
    "Введите SHA коммита: от 7 до 40 шестнадцатеричных символов.",
  "services.deployCommitConfirm": "Развернуть коммит",
  "services.deployCommitAutoDeployWarning":
    "{autoDeploy} для этого сервиса будет отключён, чтобы избежать случайных развёртываний.",
  "services.deployCommitAutoDeploy": "Автодеплой",
  "services.deployCommitSearchPlaceholder": "Введите SHA коммита...",
  "services.deployCommitListLabel": "Выберите коммит",
  "services.deployCommitColumnCommit": "Коммит",
  "services.deployCommitColumnMessage": "Сообщение",
  "services.deployCommitLoadError": "Не удалось загрузить последние коммиты.",
  "services.deployCommitEmpty": "В {branch} пока нет коммитов.",
  "services.deployCommitLookupError": "Не удалось найти {ref}.",
  "services.deployCommitNoMatch": "Нет коммита, соответствующего {ref}.",
  "services.deployCommitNotACommit":
    "Эта ссылка не ведёт на коммит. Вставьте URL коммита.",
  "services.deployCommitNoRecentMatch":
    "Ни один недавний коммит в {branch} не соответствует «{text}». Найдите более старый коммит по SHA.",
  "services.deployCommitLookingUp": "Поиск {ref}",
  "services.deployCommitMatches_one": "{count} подходящий коммит",
  "services.deployCommitMatches_few": "{count} подходящих коммита",
  "services.deployCommitMatches_many": "{count} подходящих коммитов",
  "services.deployCommitMatches_other": "{count} подходящего коммита",
  "services.deployCommitRetry": "Повторить",
  "services.deployCommitResetSearch": "Сбросить поиск",
  "services.restartServiceSuccess": "Перезапуск текущего релиза начат.",
  "services.restartServiceError": "Не удалось перезапустить сервис.",
  "services.eventsCancelDeploy": "Отменить",
  "services.eventsCancelConfirmTitle": "Отменить этот деплой?",
  "services.eventsCancelConfirmBody":
    "Выполняемый деплой будет остановлен. Если предыдущий деплой был успешным, он останется активным; иначе сервис ничего не будет отдавать. Сохранённые изменения останутся и попадут в следующий деплой.",
  "services.eventsCancelConfirmBodyFirstDeploy":
    "Выполняемый деплой будет остановлен. Это первый деплой сервиса, активной версии пока нет — после отмены сервис ничего не будет отдавать.",
  "services.eventsRollback": "Откатить",
  "services.eventsRollbackAria": "Откатиться к {target}",
  "services.eventsCancelDeployAria": "Отменить деплой {target}",
  "services.eventsDebug": "Отладка",
  "services.eventsDebugAria": "Отладка экземпляра {instance}",
  "services.eventsDebugSsh": "SSH",
  "services.eventsConfirmProceed": "Продолжить",
  "services.eventsConfirmCancel": "Назад",
  "services.triggerDeploySuccess": "Деплой запущен.",
  "services.triggerDeployError": "Не удалось запустить деплой.",
  "services.repoEmptyNoticeService":
    "Ваш сервис не был развёрнут, так как репозиторий пуст. Сделайте коммит и повторите попытку.",
  "services.repoEmptyNoticeCron":
    "Ваше cron-задание не было выполнено, так как репозиторий пуст. Сделайте коммит и повторите попытку.",
  "services.deployRepoEmptyError":
    "Не удалось развернуть ваш сервис, так как Git-репозиторий пуст. Сделайте коммит и повторите попытку.",
  "services.cancelDeploySuccess": "Деплой отменён.",
  "services.cancelDeployError": "Не удалось отменить деплой.",
  "services.rollbackSuccess": "Откат запущен.",
  "services.rollbackError": "Не удалось выполнить откат.",
  "services.eventsStatusLive": "Активен",
  "services.eventsStatusInProgress": "Выполняется",
  "services.eventsStatusFailed": "Сбой",
  "services.eventsStatusCanceled": "Отменён",
  "services.eventsPreDeployRunning": "Команда перед деплоем выполняется",
  "services.eventsPreDeploySucceeded":
    "Команда перед деплоем выполнена успешно",
  "services.eventsPreDeployCanceled": "Команда перед деплоем отменена",
  "services.eventsPreDeployFailed": "Команда перед деплоем завершилась сбоем",
  "services.eventsRolledBackFrom": "Откат с {target}",
  "services.capLimitTitle": "Достигнут лимит сервисов",
  "services.capLimitUpgrade": "Сменить тариф",
  "services.freeInstanceHoursExhausted":
    "Вы достигли лимита использования бесплатных инстансов в этом месяце. Выберите платный тариф вычислений, чтобы продолжить.",
  "services.networkingTitle": "Сеть",
  "services.networkingDescription":
    "Ограничьте входящий HTTP-трафик этими исходными CIDR.",
  "services.networkingScalePlanOnly":
    "Правила входящих IP для Web Service и Static Site доступны на тарифе Scale и выше. Уже заданные правила продолжают действовать и могут быть заменены правилом «разрешить всё».",
  "services.networkingClearAll": "Разрешить весь трафик",
  "services.networkingHint":
    "Введите блок CIDR (напр. 203.0.113.0/24) и нажмите «Добавить». Без правил весь входящий трафик блокируется; правило 0.0.0.0/0 разрешает все исходные IP.",
  "services.networkingOpen": "Открыт для всех исходных IP",
  "services.networkingBlocked":
    "Нет правил: весь входящий трафик к этому сервису заблокирован. Добавьте 0.0.0.0/0, чтобы разрешить все исходные IP.",
  "services.networkingAdd": "Добавить запись в список разрешённых",
  "services.networkingEntryDescription": "Описание (необязательно)",
  "services.networkingCIDR": "Новый блок CIDR",
  "services.networkingCIDRRule": "Блок CIDR для правила {number}",
  "services.networkingDescriptionLabel": "Описание нового правила",
  "services.networkingDescriptionRule": "Описание для правила {number}",
  "services.networkingInvalid": "Введите корректный блок CIDR IPv4 или IPv6.",
  "services.networkingSave": "Сохранить список",
  "services.networkingRemove": "Удалить {cidr}",
  "services.networkingMoveUp": "Переместить {cidr} вверх",
  "services.networkingMoveDown": "Переместить {cidr} вниз",
  "services.networkingSaved": "Список разрешённых IP обновлён",
  "services.networkingError":
    "Не удалось обновить список разрешённых IP. Повторите попытку.",
  "services.outboundIpsTitle": "Исходящие IP-адреса",
  "services.outboundIpsLead":
    "Сетевые запросы вашего сервиса в публичный интернет будут исходить с одного из следующих {link}.",
  "services.outboundIpsLeadLink": "IP-адресов или диапазонов",
  "services.outboundIpsDescription":
    "Общие адреса исходящего трафика этого сервиса. Это текущие публичные IP узлов пула арендатора, и они могут меняться, когда автомасштабирование добавляет или удаляет узлы.",
  "services.outboundIpsCopy": "Копировать исходящие IP-адреса",
  "services.outboundIpsCopied": "Скопировано",
  "services.outboundIpsCopyError": "Не удалось скопировать",
  "services.environmentPageDescription":
    "Всё, что этот сервис читает во время работы. Значения скрыты, пока вы их не покажете.",
  "services.environmentPageDescriptionStatic":
    "Всё, что читают сборки этого сайта. Значения скрыты, пока вы их не покажете.",
  "services.environmentEdit": "Изменить",
  "services.environmentMaskedValue": "Скрытое значение секрета",
  "services.environmentUnchangedMasked": "Без изменений (скрыто)",
  "services.environmentDuplicateKey": "Повторяющийся ключ «{key}» недопустим.",
  "services.environmentNameRequired": "Обязательное поле",
  "services.environmentValueRequired":
    "Введите значение для этой новой переменной.",
  "services.environmentValueNul": "Значение не может содержать нулевые байты",
  "services.environmentValueWhitespace":
    "Значение не может состоять только из пробельных символов",
  "services.environmentValueTooLarge":
    "Запись KEY=value может занимать не более 131 071 байт: процесс не запустится с большим размером. Для больших данных используйте секретный файл.",
  "services.environmentPortInvalid":
    "PORT должен быть целым числом от 1 до 65535 и не быть 18012, 18013 или 19099 — эти порты зарезервированы платформой.",
  "services.environmentLimit":
    "Для сервиса или группы допускается не более 500 переменных окружения и 512 КиБ в сумме.",
  "services.environmentStagedDelete": "Будет удалено",
  "services.environmentUndo": "Отменить",
  "services.environmentUnsavedTitle": "Несохранённые изменения",
  "services.environmentRestoredTitle": "Несохранённые изменения восстановлены",
  "services.environmentRestoredBody":
    "Ваши несохранённые правки окружения восстановлены. Проверьте их, затем сохраните или отмените.",
  "services.environmentRestoredDiscard": "Отменить восстановленные изменения",
  "services.environmentUnsavedVariables_one": "Изменена {count} переменная",
  "services.environmentUnsavedVariables_few": "Изменены {count} переменные",
  "services.environmentUnsavedVariables_many": "Изменено {count} переменных",
  "services.environmentUnsavedVariables_other": "Изменено {count} переменной",
  "services.environmentUnsavedFiles_one": "Изменён {count} файл",
  "services.environmentUnsavedFiles_few": "Изменены {count} файла",
  "services.environmentUnsavedFiles_many": "Изменено {count} файлов",
  "services.environmentUnsavedFiles_other": "Изменено {count} файла",
  "services.environmentSaveOptions": "Параметры сохранения окружения",
  "services.environmentSaveOnly": "Только сохранить",
  "services.environmentSaveDeploy": "Сохранить и развернуть",
  "services.environmentSaveRebuild": "Сохранить, пересобрать и развернуть",
  "services.environmentSave": "Сохранить",
  "services.environmentSaveBuild": "Сохранить и пересобрать",
  "services.environmentSaveRebuildApply":
    "Сохранить, пересобрать и применить при следующем запуске",
  "services.environmentSaveApply":
    "Сохранить и применить при следующем запуске",
  "services.envVarsUpdatedService":
    "Переменные окружения этого сервиса обновлены.",
  "services.envVarsUpdatedWebService":
    "Переменные окружения этого Web Service обновлены.",
  "services.envVarsUpdatedPrivateService":
    "Переменные окружения этого Private Service обновлены.",
  "services.envVarsUpdatedBackgroundWorker":
    "Переменные окружения этого Background Worker обновлены.",
  "services.envVarsUpdatedCronJob":
    "Переменные окружения этого Cron Job обновлены.",
  "services.envVarsUpdatedStaticSite":
    "Переменные окружения этого Static Site обновлены.",
  "services.envVarsUpdatedBuildSource":
    "Переменные окружения этого источника сборки обновлены.",
  "services.envVarsUpdatedEnvGroup":
    "Переменные окружения этой группы окружения обновлены.",
  "services.secretFilesUpdatedService":
    "Секретные файлы этого сервиса обновлены.",
  "services.secretFilesUpdatedWebService":
    "Секретные файлы этого Web Service обновлены.",
  "services.secretFilesUpdatedPrivateService":
    "Секретные файлы этого Private Service обновлены.",
  "services.secretFilesUpdatedBackgroundWorker":
    "Секретные файлы этого Background Worker обновлены.",
  "services.secretFilesUpdatedCronJob":
    "Секретные файлы этого Cron Job обновлены.",
  "services.secretFilesUpdatedStaticSite":
    "Секретные файлы этого Static Site обновлены.",
  "services.secretFilesUpdatedBuildSource":
    "Секретные файлы этого источника сборки обновлены.",
  "services.secretFilesUpdatedEnvGroup":
    "Секретные файлы этой группы окружения обновлены.",
  "services.environmentSavedRefreshFailed":
    "Окружение сохранено, но не удалось обновить страницу. Перезагрузите её, чтобы проверить актуальные значения и статус деплоя.",
  "services.envVarsSaveError":
    "Не удалось сохранить переменные окружения. Ваш черновик сохранён на странице.",
  "services.secretFilesSaveError":
    "Не удалось сохранить секретные файлы. Ваш черновик сохранён на странице.",
  "services.environmentDraftStale":
    "Эта группа окружения могла измениться с момента начала вашего черновика, поэтому черновик не сохранён. Скопируйте нужное, отмените черновик и начните правку заново с актуальной версии.",
  "services.environmentDiscardTitle": "Отменить изменения окружения?",
  "services.environmentDiscardBody":
    "Эти изменения не сохранены и будут потеряны, если вы уйдёте.",
  "services.environmentKeepEditing": "Продолжить редактирование",
  "services.environmentDiscard": "Отменить и уйти",
  "services.envReveal": "Показать",
  "services.envRevealOne": "Показать {name}",
  "services.envHideOne": "Скрыть {name}",
  "services.envHide": "Скрыть",
  "services.envCopy": "Копировать переменные окружения",
  "services.envDownload": "Скачать .env",
  "services.envCreateEnvGroup": "Создать группу окружения",
  "services.envCopySuccess": "Окружение скопировано",
  "services.envCopyOne": "Копировать {name}",
  "services.envCopyOneSuccess": "{name} скопировано",
  "services.envCopyOneError": "Не удалось скопировать в буфер обмена",
  "services.envGenerateOne": "Сгенерировать {name}",
  "services.envAddVariable": "Добавить переменную",
  "services.envAddGenerated": "Сгенерированный секрет",
  "services.envImport": "Импорт из .env",
  "services.envAddDatastoreUrl": "URL хранилища данных",
  "services.envDatastoreBack": "Назад",
  "services.envDatastoreSelect": "Выберите хранилище данных",
  "services.envDatastoreSearchLabel": "Поиск хранилищ данных",
  "services.envDatastoreSearchPlaceholder": "Поиск",
  "services.envDatastoreSearching": "Поиск хранилищ данных...",
  "services.envDatastoreSameDataCenter": "Тот же дата-центр (внутренний URL)",
  "services.envDatastoreOtherDataCenter": "Другой дата-центр (внешний URL)",
  "services.envDatastoreNoResults": "Нет результатов для «{query}»",
  "services.envDatastoreMightBe": "Возможно, ваше хранилище данных:",
  "services.envDatastoreSuspended": "Приостановлено",
  "services.envDatastoreRestricted": "В {isolated} и/или {protected} окружении",
  "services.envDatastoreIsolated": "изолированном",
  "services.envDatastoreProtected": "защищённом",
  "services.envDatastoreUngrouped": "Сервисы вне проектов",
  "services.envDatastoreUrlError":
    "Не удалось прочитать URL этого хранилища данных, поэтому переменная добавлена без значения.",
  "services.envExternalUrlWarning":
    "Эта переменная ссылается на внешний URL. Внешние URL следует использовать только из {link}.",
  "services.envExternalUrlOutside": "сервисов вне bex",
  "services.envUseInternalUrl": "Использовать внутренний URL",
  "services.envReviewFixTitle": "Проверить исправление",
  "services.envReviewFixUpdate": "Обновить",
  "services.oidcRecommendationTitle":
    "Используйте OIDC для более надёжной аутентификации",
  "services.oidcRecommendationBodyApiKeys":
    "Вы используете долгоживущие API-ключи {providers}. Для большей безопасности рекомендуем перейти на OIDC под управлением bex и использовать краткосрочные учётные данные, которые меняются автоматически.",
  "services.oidcRecommendationBodyKeys":
    "Вы используете долгоживущие ключи {providers}. Для большей безопасности рекомендуем перейти на OIDC под управлением bex и использовать краткосрочные учётные данные, которые меняются автоматически.",
  "services.oidcRecommendationSetUp": "Настроить OIDC",
  "services.oidcRecommendationSetUpProvider": "Настроить {provider}",
  "services.oidcRecommendationDismiss": "Закрыть",
  "services.envImportTitle": "Добавить из .env",
  "services.envImportDescription":
    "Вставьте содержимое .env, чтобы добавить сразу несколько переменных окружения. Правильный синтаксис описан в {docs}.",
  "services.envImportDocsLink": "документации",
  "services.envImportTextLabel": "Содержимое dotenv",
  "services.envImportPlaceholder":
    "KEY_1=VALUE_1\nKEY_2=VALUE_2\nKEY_3=VALUE_3",
  "services.envImportChooseFile": "Выбрать файл",
  "services.envImportAdd": "Добавить переменные",
  "services.envImportReading": "Чтение файла…",
  "services.envImportFileError":
    "Выберите читаемый текстовый файл размером не более 1 МиБ.",
  "services.envImportInvalid": "Недопустимый файл .env",
  "services.secretFileUpload": "Загрузить файлы",
  "services.secretFileUnreadContent":
    "Этот файл больше 10 МиБ, поэтому его содержимое не прочитано. Удалите файл или замените его содержимое здесь.",
  "services.secretFileContentRequired":
    "Добавьте содержимое для этого нового файла.",
  "services.secretFileLimit":
    "Секретных файлов может быть не более 500 на сервис или группу, а их общий размер не должен превышать 1 MiB.",
  "services.secretFileViewContent": "Показать содержимое",
  "services.secretFileViewContentOne": "Показать содержимое {name}",
  "services.secretFileViewSecretFile": "Просмотреть секретный файл",
  "services.secretFileViewSecretFileOne": "Просмотреть секретный файл {name}",
  "services.secretFileEditContent": "Изменить содержимое",
  "services.secretFileEditContentOne": "Изменить содержимое {name}",
  "services.secretFileContentDialogTitle": "Содержимое {name}",
  "services.secretFileContentDialogDescription":
    "Этот файл будет примонтирован только для чтения в /etc/secrets после следующего деплоя.",
  "services.secretFileContentDialogDescriptionDocker":
    "Этот файл будет примонтирован только для чтения в /etc/secrets после следующего деплоя. Сборка Docker также найдёт его в корне контекста сборки: добавьте его в .dockerignore, чтобы он не попал в образ.",
  "services.secretFileLoadingContent": "Загрузка содержимого…",
  "services.secretFileContentDone": "Готово",
  "services.secretFileUntitled": "файл без названия",
  "services.secretFileDelete": "Удалить секретный файл",
  "services.secretFileDeleteOne": "Удалить секретный файл {name}",
  "services.envGroupsLinkedTitle": "Подключённые группы окружения",
  "services.envGroupsLinkedCount": "Подключено ({count})",
  "services.envGroupsAvailableCount": "Доступно для подключения ({count})",
  "services.envGroupsNoneLinked":
    "К этому сервису не подключено ни одной группы окружения.",
  "services.envGroupsAvailableTitle": "Доступно для подключения",
  "services.envGroupsScopeLoading":
    "Проверяем, какие группы относятся к окружению этого сервиса…",
  "services.envGroupsOrderReading":
    "Уточняем, какая из подключённых групп имеет приоритет…",
  "services.envGroupsOrderFailed":
    "Группа подключена, но не удалось уточнить, какая из групп имеет приоритет. Перезагрузите порядок, чтобы увидеть его.",
  "services.envGroupsScopeError":
    "Не удалось проверить, какие группы можно подключить к этому сервису.",
  "services.envGroupsScopeEnvironmentMissing":
    "Окружения этого сервиса нет в загруженном списке окружений, поэтому группы для подключения не предлагаются. Повторите попытку, чтобы обновить список.",
  "services.envGroupsNoneInScope":
    "Нет неподключённых групп в окружении этого сервиса. Создайте группу здесь или переместите группу в это окружение.",
  "services.envGroupsNoneAvailable":
    "Все группы окружения рабочего пространства уже подключены.",
  "services.envGroupsNoneAvailableCreate":
    "В рабочем пространстве пока нет групп окружения. Создайте группу из переменных и секретных файлов этого сервиса.",
  "services.envEditingTitle": "Редактирование переменных окружения",
  "services.secretFilesEditingTitle": "Редактирование секретных файлов",
  "services.environmentNoChanges": "Изменений пока нет.",
  "services.envAddOptions": "Другие способы добавить переменную",
  "services.secretFilesReloadWithVariables":
    "Они загрузятся вместе с переменными, когда вы повторите попытку выше.",
  "services.createSubmitWeb": "Развернуть Web Service",
  "services.createSubmitPrivate": "Развернуть Private Service",
  "services.createSubmitWorker": "Развернуть Background Worker",
  "services.createSubmitCron": "Развернуть Cron Job",
  "services.createSubmitStatic": "Развернуть Static Site",
  "services.createSourceEdit": "Изменить",
  "services.createSourceEditLabel": "Изменить источник",
  "services.createBlockedSource": "Выберите источник, чтобы продолжить.",
  "services.createFieldNameDescription": "Уникальное название этого сервиса.",
  "services.createFieldRuntimeDescription":
    "Выберите среду выполнения для этого сервиса.",
  "services.createFieldBranchDescription":
    "Ветка Git, которую нужно собрать и развернуть.",
  "services.createFieldBuildCommandDescription":
    "Эта команда собирает приложение перед каждым развёртыванием.",
  "services.createFieldStartCommandDescription":
    "Эта команда запускает приложение при каждом развёртывании.",
  "services.createFieldDockerCommandDescription":
    "Необязательно: переопределите инструкции CMD и ENTRYPOINT в Dockerfile другой командой запуска сервиса.",
  "services.createFieldPlanDescription":
    "Инстанс, на котором работает сервис. Его можно сменить в любой момент.",
  "services.createEnvVarsDescription":
    "Задайте настройки и секреты для окружения (например, API-ключи) и читайте эти значения в коде.",
  "services.createBlockedPublishPath":
    "Укажите каталог публикации, чтобы продолжить.",
  "services.createBlockedSchedule":
    "Укажите корректное расписание, чтобы продолжить.",
  "services.createBlockedCommands":
    "Укажите команды сборки и запуска, чтобы продолжить.",
  "services.createBlockedDisk":
    "Укажите корректный путь монтирования и размер диска, чтобы продолжить.",
  "services.createBuildSourceAutoDeployHint":
    "Автоматически разворачивать этот сервис после каждой успешной сборки привязанного источника сборки.",
  "services.buildSourceKindGit": "Git-репозиторий",
  "services.buildSourceKindImage": "Образ контейнера",
  "services.sourceBuildSourceIdLabel": "ID источника сборки",
  "services.sourceBuildSourceIdCopied": "ID источника сборки скопирован",
  "services.sourceBuildSourceIdCopyFailed":
    "Не удалось скопировать ID источника сборки",
  "services.deployMenuLatestReference": "Развернуть последнюю ссылку",
  "services.deployMenuManageBuilds": "Управление сборками",
  "services.deployMenuMinutesUsedUp":
    "В вашем рабочем пространстве закончились минуты конвейера.",
  "services.deployCancelTitle": "Отменить текущий деплой?",
  "services.deployCancelBody":
    "Уже идёт другой {deploy}. Запуск нового деплоя отменит текущий деплой.",
  "services.deployCancelDeployLink": "деплой",
  "services.deployCancelPolicy":
    "Чтобы вместо этого дождаться завершения текущего деплоя, измените {policy} вашего рабочего пространства.",
  "services.deployCancelPolicyLink": "политику перекрывающихся деплоев",
  "services.deployCancelNeverMind": "Не нужно",
  "services.deployCancelConfirm": "Подтвердить",
  "services.deployQueuedToast":
    "Деплой начнётся после завершения текущего деплоя.",
  "services.deployQueuedView": "Посмотреть деплои сервиса.",
  "services.deployMenuLatestBuild": "Развернуть последнюю сборку",
  "services.deployMenuSpecificBuild": "Развернуть конкретную сборку…",
  "services.deployBuildTitle": "Развернуть конкретную сборку",
  "services.deployBuildBody":
    "Выберите успешную сборку привязанного источника сборки для развертывания в этом сервисе.",
  "services.deployBuildConfirm": "Развернуть сборку",
  "services.deployBuildListLabel": "Сборки привязанного источника сборки",
  "services.deployBuildEmpty":
    "У этого источника сборки еще нет сборок. Сначала запустите сборку в источнике сборки.",
  "services.deployBuildLoadError":
    "Не удалось загрузить сборки для этого источника сборки.",
  "services.deployBuildNoSucceeded":
    "Пока нет успешных сборок, готовых к развертыванию.",
  "services.buildStatusCreated": "В очереди",
  "services.buildStatusInProgress": "Сборка",
  "services.buildStatusSucceeded": "Успешно",
  "services.buildStatusFailed": "Ошибка",
  "services.buildStatusCanceled": "Отменено",
  "services.navJobs": "Разовые задания",
  "services.jobsEmptyTitle": "Разовые задания",
  "services.jobsEmptyDescription":
    "Запускайте отдельные действия на основе последнего образа сборки этого сервиса.",
  "services.jobsLearnMore": "Подробнее.",
  "services.jobsEmptyLine": "Для этого сервиса ({type}) нет разовых заданий.",
  "services.jobsLoadFailed":
    "Не удалось загрузить разовые задания этого сервиса ({type}).",
  "services.jobsThisService": "сервиса",
  "services.jobsMore":
    "Хотите увидеть больше разовых заданий? Получите их через {link}.",
  "services.jobsMoreLink": "API",
  "services.jobStatusPending": "Ожидает",
  "services.jobStatusRunning": "Выполняется",
  "services.jobStatusSucceeded": "Выполнено",
  "services.jobStatusFailed": "Ошибка",
  "services.jobStatusCanceled": "Отменено",
  "services.jobStatusUnknown": "Неизвестно",
  "services.jobFieldId": "ID задания",
  "services.jobFieldPlan": "ID плана",
  "services.jobFieldCommand": "Команда запуска",
  "services.jobFieldCreated": "Создано",
  "services.jobFieldStarted": "Запущено",
  "services.jobFieldFinished": "Завершено",
  "services.jobErrorTitle": "Ошибка",
  "services.jobLogsExpired_one": "Логи задач хранятся только {count} день.",
  "services.jobLogsExpired_few": "Логи задач хранятся только {count} дня.",
  "services.jobLogsExpired_many": "Логи задач хранятся только {count} дней.",
  "services.jobLogsExpired_other": "Логи задач хранятся только {count} дня.",
  "services.jobLogsExpiredStreams":
    "Используйте {link}, чтобы отправлять логи своему провайдеру логирования в реальном времени.",
  "services.jobLogsExpiredStreamsLink": "потоки логов",
  "services.jobCopyFailed": "Не удалось скопировать в буфер обмена.",
  "services.upgradeJobsTitle": "Включить разовые задания",
  "services.upgradeJobsUnsupported":
    "Разовые задания не поддерживаются на бесплатных тарифах.",
  "services.upgradeIncludesJobs": "Разовые задания",
};

export default ruServices;

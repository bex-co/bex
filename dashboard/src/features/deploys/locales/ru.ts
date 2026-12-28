const ruDeploys: Record<string, string> = {
  "deploys.statusCreated": "Запущен",
  "deploys.statusQueued": "В очереди",
  "deploys.statusBuildInProgress": "Идёт сборка",
  "deploys.statusBuildFailed": "Сборка не удалась",
  "deploys.statusPreDeployInProgress": "Предварительный деплой",
  "deploys.statusPreDeployFailed": "Предварительный деплой не удался",
  "deploys.statusUpdateInProgress": "Выполняется",
  "deploys.statusUpdateFailed": "Не удался",
  "deploys.statusLive": "Работает",
  "deploys.statusCanceled": "Отменён",
  "deploys.statusDeactivated": "Деплой выполнен",
  "deploys.statusDeployFailed": "Деплой не удался",
  "deploys.listCanceledWhenStarted": "Отменён при запуске {deploy}",
  "deploys.listCanceledWhenNewerStarted":
    "Отменён при запуске более нового деплоя",
  "deploys.statusUnknown": "Неизвестно",
  "deploys.imageDigestCopy": "Копировать дайджест образа",
  "deploys.imageDigestCopied": "Дайджест образа скопирован",
  "deploys.imageDigestCopyError": "Не удалось скопировать в буфер обмена",
  "deploys.duration": "Длительность",
  "deploys.factStatus": "Статус",
  "deploys.factDeployed": "Развёрнут",
  "deploys.factSource": "Источник",
  "deploys.factScaling": "Масштабирование",
  "deploys.scalingInstances_one": "{deployed} из {total} инстанса",
  "deploys.scalingInstances_few": "{deployed} из {total} инстансов",
  "deploys.scalingInstances_many": "{deployed} из {total} инстансов",
  "deploys.scalingInstances_other": "{deployed} из {total} инстанса",
  "deploys.factPreDeploy": "Перед деплоем",
  "deploys.factImage": "Образ",
  "deploys.preDeployRunning": "Выполняется",
  "deploys.preDeploySucceeded": "Успешно",
  "deploys.preDeployFailed": "Ошибка",
  "deploys.preDeployCanceled": "Отменён",
  "deploys.idLabel": "ID деплоя",
  "deploys.idCopyFailed": "Не удалось скопировать ID деплоя",
  "deploys.loadErrorTitle": "Не удалось загрузить этот деплой",
  "deploys.loadErrorBody":
    "Сейчас не удалось прочитать этот деплой. Сам деплой не затронут.",
  "deploys.durationActive": "Выполняется",
  "deploys.deployedAt": "Развёрнут {timestamp}",
  "deploys.createdAt": "Создан {timestamp}",
  "deploys.canceledAt": "Отменён {timestamp}",
  "deploys.failedAt": "Не удался {timestamp}",
  "deploys.listTriggeredBy": "пользователем {user}",
  "deploys.listTriggeredByYou": "вами",
  "deploys.notYet": "—",
  "deploys.triggerCreate": "Первый деплой",
  "deploys.triggerApi": "Деплой через API",
  "deploys.triggerManual": "Ручной деплой",
  "deploys.triggerRollback": "Откат к {deployId}",
  "deploys.triggerManualBy": "Задеплоено вручную через панель",
  "deploys.triggerManualByYou": "Задеплоено вручную вами через панель",
  "deploys.triggerApiBy": "Задеплоено через API",
  "deploys.triggerApiByYou": "Задеплоено вами через API",
  "deploys.triggerRollbackBy": "Откачено через панель",
  "deploys.triggerRollbackByYou": "Откачено вами через панель",
  "deploys.triggerApiViaClientBy": "Задеплоено через {client}",
  "deploys.triggerApiViaClientByYou": "Задеплоено вами через {client}",
  "deploys.triggerRollbackApiBy": "Откачено через API",
  "deploys.triggerRollbackApiByYou": "Откачено вами через API",
  "deploys.triggerRollbackViaClientBy": "Откачено через {client}",
  "deploys.triggerRollbackViaClientByYou": "Откачено вами через {client}",
  "deploys.triggerConfigChangeBy": "Окружение обновлено",
  "deploys.triggerConfigChangeByYou": "Окружение обновлено вами",
  "deploys.triggerDeployHook": "Deploy Hook",
  "deploys.triggerBlueprint": "Синхронизация Blueprint",
  "deploys.triggerNewCommit": "Новый коммит",
  "deploys.triggerConfigChange": "Изменение конфигурации",
  "deploys.triggerSettingsChange": "Изменение настроек",
  "deploys.triggerRestart": "Перезапуск",
  "deploys.triggerServiceResumed": "Сервис возобновлён",
  "deploys.triggerDeployedByRender": "Пересборка платформой",
  "deploys.logTypeFilter": "Тип логов",
  "deploys.logTypeAll": "Все логи",
  "deploys.logTypeApp": "Логи приложения",
  "deploys.logTypeBuild": "Логи сборки",
  "deploys.buildLogsStoreUnavailable": "История логов сборки недоступна",
  "deploys.buildLogsStoreUnavailableBody":
    "Эта панель не подключена к постоянному хранилищу логов. Логи приложения для этого деплоя всё равно могут отображаться.",
  "deploys.detailRefreshError":
    "Не удалось обновить этот деплой. Показаны последние загруженные сведения.",
  "deploys.logStepEndMissing":
    "Этот деплой был отменён до завершения шага предварительного деплоя, а время завершения шага не записано, поэтому его более поздний вывод может выходить за пределы этого окна. Выберите более широкий период в разделе «Параметры логов», чтобы увидеть его.",
  "deploys.logStepEndUnavailable":
    "Не удалось определить, когда завершился шаг предварительного деплоя, поэтому более поздний вывод шага может выходить за пределы этого окна. Повторите попытку или выберите более широкий период в разделе «Параметры логов».",
  "deploys.timelineTitle": "Хронология статусов",
  "deploys.timelineCreated": "Деплой создан",
  "deploys.timelineStarted": "Деплой запущен",
  "deploys.timelineInProgress": "Деплой выполняется",
  "deploys.timelineLive": "Деплой работает",
  "deploys.timelineFailed": "Деплой не удался",
  "deploys.timelineCanceled": "Деплой отменён",
  "deploys.timelineDeactivated": "Деплой выполнен",
  "deploys.timelineEventsUnavailable":
    "События сервиса недоступны; показаны только временные метки деплоя.",
  "deploys.deploysManualTitle": "Деплои запускаются вручную",
  "deploys.deploysManualBody":
    "bex не получает пуши этого репозитория, поэтому они не запускают деплой этого сервиса. Разверните его вручную или через Deploy Hook либо подключите репозиторий через приложение GitHub.",
  "deploys.deploysManualBodyCron":
    "bex не получает пуши этого репозитория, поэтому они не запускают деплой этого Cron Job. Разверните его кнопкой «Ручная сборка» либо подключите репозиторий через приложение GitHub.",
  "deploys.columnDeploy": "Деплой",
  "deploys.columnTrigger": "Триггер",
  "deploys.columnDuration": "Длительность",
  "deploys.columnActions": "Действия",
  "deploys.listEmpty": "Деплоев пока нет.",
  "deploys.listEmptyFiltered": "Нет деплоев с выбранным статусом.",
  "deploys.listStatusFilterLabel": "Фильтр по статусу",
  "deploys.listStatusAll": "Все статусы",
  "deploys.listSearchPlaceholder": "Поиск по деплоям и коммитам",
  "deploys.listSearchLabel": "Поиск по загруженным деплоям и коммитам",
  "deploys.manualBuild": "Ручная сборка",
  "deploys.listClearSearch": "Очистить поиск",
  "deploys.listMatchCount": "Совпадений: {matched} из {total} загруженных",
  "deploys.listLoadErrorTitle": "Не удалось загрузить деплои",
  "deploys.listLoadErrorBody":
    "На сами деплои это не влияет. Проверьте подключение и повторите попытку.",
  "deploys.listEmptySearch":
    "Среди загруженных деплоев нет подходящих под ваш запрос.",
  "deploys.listCount_one": "{count} деплой",
  "deploys.listCount_few": "{count} деплоя",
  "deploys.listCount_many": "{count} деплоев",
  "deploys.listCount_other": "{count} деплоя",
  "deploys.listCountLoaded_one": "Загружен {count} деплой",
  "deploys.listCountLoaded_few": "Загружено {count} деплоя",
  "deploys.listCountLoaded_many": "Загружено {count} деплоев",
  "deploys.listCountLoaded_other": "Загружено {count} деплоя",
  "deploys.listLoadMore": "Загрузить ещё",
  "deploys.listLoadMoreError": "Не удалось загрузить более ранние деплои.",
  "deploys.logRangeLabel": "Период времени",
  "deploys.logRangeDeploy": "Окно деплоя",
  "deploys.logRangeLast15m": "Последние 15 минут",
  "deploys.logRangeLast1h": "Последний час",
  "deploys.logRangeLast6h": "Последние 6 часов",
  "deploys.logRangeLast24h": "Последние 24 часа",
  "deploys.logRangeLast7d": "Последние 7 дней",
  "deploys.logWrap": "Переносить строки",
  "deploys.logTimestamps": "Показывать временные метки",
  "deploys.reason.http_port_waiting":
    "Ожидание запуска контейнера перед определением его HTTP-порта",
  "deploys.reason.http_port_detecting": "Определение HTTP-порта контейнера",
  "deploys.reason.http_port_limit":
    "Обнаруженный HTTP-порт превышает лимит сервиса в 75 портов; задайте PORT явно",
  "deploys.reason.http_port_detected":
    "Обнаружен HTTP на порту {port}; он используется для трафика",
  "deploys.reason.http_port_not_answering":
    "Порт {port} принял подключение, но ещё не ответил по HTTP; сканирование продолжается, пока запускается контейнер",
  "deploys.reason.http_port_none_yet":
    "Ни один порт пока не отвечает по HTTP; сканирование продолжается, пока запускается контейнер",
  "deploys.reason.http_port_fallback":
    "Ни один порт не ответил по HTTP; используется резервный порт {port}. Задайте PORT, если HTTP-слушатель привязан к другому порту",
  "deploys.reason.http_port_localhost_only":
    "На 0.0.0.0 не обнаружено открытых портов, но на localhost порты открыты ({ports}); сервер должен слушать хост 0.0.0.0. Сканирование продолжается, пока запускается контейнер",
  "deploys.reason.http_port_none_http":
    "На 0.0.0.0 открыты порты ({ports}), но ни один пока не отвечает по HTTP; сканирование продолжается, пока запускается контейнер. Если сервису не нужно принимать публичный HTTP-трафик, создайте вместо него Private Service",
  "deploys.reason.image_not_found":
    "Образ {image} не найден в его реестре: репозиторий или тег не существует. Проверьте URL и тег образа или разверните существующий дайджест",
  "deploys.reason.image_credential_refused":
    "{host} отклонил учётные данные реестра этого сервиса для образа {image} (HTTP {status}). Проверьте имя пользователя и токен либо удалите учётные данные из этого сервиса, чтобы скачать публичный образ анонимно",
  "deploys.reason.image_access_refused":
    "Реестр отказал в доступе к образу {image}. Если образ приватный, добавьте для этого сервиса учётные данные реестра для {host}",
  "deploys.reason.image_source_credential_refused":
    "{host} отклонил учётные данные реестра источника сборки этого сервиса для образа {image} (HTTP {status}). Проверьте имя пользователя и токен либо удалите учётные данные из источника сборки, чтобы скачать публичный образ анонимно",
  "deploys.reason.image_source_access_refused":
    "Реестр отказал в доступе к образу {image}. Если образ приватный, добавьте для источника сборки этого сервиса учётные данные реестра для {host}",
  "deploys.reason.image_read_refused":
    "Реестр отказался читать образ {image} (HTTP {status}). Проверьте URL и тег образа",
  "deploys.reason.image_registry_unreachable":
    "Реестр {host} не отвечал на чтение образа {image} в течение {minutes} минут. Подождите и выполните деплой снова или проверьте страницу статуса провайдера реестра",
  "deploys.reason.image_registry_unavailable":
    "Реестр {host} недоступен и не смог отдать образ {image}. Подождите и выполните деплой снова или проверьте страницу статуса провайдера реестра",
  "deploys.reason.image_registry_rate_limited":
    "Реестр {host} отклонил загрузку образа {image} из-за лимита запросов (HTTP 429). Подождите, пока лимит сбросится, используйте учётные данные реестра от аккаунта с более высоким лимитом или скопируйте образ в другой реестр",
  "deploys.reason.image_pull_internal_retrying":
    "Не удалось загрузить образ {image} из-за внутренней ошибки системы, а не из-за вашего кода или настроек. Загрузка повторяется",
  "deploys.reason.image_pull_internal_failed":
    "Не удалось загрузить образ {image} из-за внутренней ошибки системы, а не из-за вашего кода или настроек. Выполните деплой снова, чтобы повторить попытку",
  "deploys.reason.image_too_large":
    "Образ {image} занимает {size} ГБ в сжатом виде, что превышает лимит 10 ГБ на сжатый размер образа. Уменьшите размер образа, например с помощью многоэтапной сборки или меньшего базового образа, и выполните деплой снова",
  "deploys.reason.image_platform_unsupported":
    "Образ {image} не собран для {platform} — платформы, на которой работают сервисы. Соберите его для этой платформы, например командой docker build --platform {platform}, отправьте в реестр и выполните деплой снова",
  "deploys.reason.image_unreadable":
    "Не удалось прочитать образ {image}: {cause}. Проверьте образ и его реестр, отправьте образ заново, если он повреждён, и выполните деплой снова",
  "deploys.reason.image_user_unknown":
    "В образе {image} задан пользователь {user}, которого не удалось найти в /etc/passwd или /etc/group образа. Укажите в USER числовые uid:gid или пользователя, определённого в образе, и выполните деплой снова",
  "deploys.reason.image_unavailable_serving":
    "{cause}. Работающие инстансы не затронуты, но любое действие, которое заново загружает образ, например перезапуск или масштабирование, завершится ошибкой, пока образ снова не станет доступен",
  "deploys.reason.build_timed_out":
    "Сборка не завершилась в отведённое время; проверьте логи сборки",
  "deploys.reason.build_out_of_memory":
    "При сборке вашего кода закончилась память (использовано больше {memory}). Сократите потребление памяти сборкой: вынесите из неё ненужную работу, например проверку типов, или ограничьте кучу сборки Node.js через NODE_OPTIONS=--max-old-space-size",
  "deploys.reason.pre_deploy_timed_out":
    "Команда перед деплоем не завершилась в отведённое время; проверьте логи предварительного деплоя",
  "deploys.reason.health_timed_out":
    "Деплой не стал работоспособным в отведённое для проверки время; проверьте логи сервиса",
  "deploys.reason.startup_out_of_memory":
    "Инстанс исчерпал память при запуске (лимит {memory} для его тарифа вычислений; код выхода {code}) — сократите использование памяти или выберите более крупный тариф вычислений",
  "deploys.reason.startup_crash_restarting":
    "Контейнер завершился вскоре после запуска и многократно перезапускается (последний код выхода {code}) — проверьте логи сервиса, чтобы увидеть вывод сбоя.{hint}",
  "deploys.reason.startup_crash_stopped":
    "Контейнер завершился вскоре после запуска, и его инстанс остановлен (последний код выхода {code}) — проверьте логи сервиса, чтобы увидеть вывод сбоя.{hint}",
  "deploys.reason.startup_early_exit_restarting":
    "Контейнер завершился вскоре после запуска и многократно перезапускается (последний код выхода 0): процесс завершился «успешно», но слишком рано. Сервис работает непрерывно и не должен завершаться, пока не получит SIGTERM; для задачи, которая завершается по окончании работы, используйте Cron Job. Проверьте в логах сервиса, почему процесс завершился.{hint}",
  "deploys.reason.startup_early_exit_stopped":
    "Контейнер завершился вскоре после запуска, и его инстанс остановлен (последний код выхода 0): процесс завершился «успешно», но слишком рано. Сервис работает непрерывно и не должен завершаться, пока не получит SIGTERM; для задачи, которая завершается по окончании работы, используйте Cron Job. Проверьте в логах сервиса, почему процесс завершился.{hint}",
  "deploys.reason.start_program_missing":
    "Не удалось запустить контейнер: стартовой программы «{program}» нет в этом образе. Программа не выполнялась, поэтому в логах нет вывода приложения. Проверьте команду Docker и точку входа (entrypoint) образа.",
  "deploys.reason.start_program_not_executable":
    "Не удалось запустить контейнер: стартовая программа «{program}» не является исполняемой в этом образе. Программа не выполнялась, поэтому в логах нет вывода приложения. Проверьте команду Docker и точку входа (entrypoint) образа.",
  "deploys.reason.start_program_not_executed":
    "Не удалось запустить контейнер: среда выполнения контейнера не смогла выполнить стартовую программу «{program}». Программа не выполнялась, поэтому в логах нет вывода приложения. Проверьте команду Docker и точку входа (entrypoint) образа.",
  "deploys.reason.start_shell_missing":
    "Не удалось запустить контейнер: стартовой программы «{program}» нет в этом образе. Программа не выполнялась, поэтому в логах нет вывода приложения. Команда Docker выполняется через {program} -c: очистите команду Docker, чтобы использовать программу образа по умолчанию, или возьмите образ, в котором есть {program}.",
  "deploys.reason.start_shell_not_executable":
    "Не удалось запустить контейнер: стартовая программа «{program}» не является исполняемой в этом образе. Программа не выполнялась, поэтому в логах нет вывода приложения. Команда Docker выполняется через {program} -c: очистите команду Docker, чтобы использовать программу образа по умолчанию, или возьмите образ, в котором есть {program}.",
  "deploys.reason.start_shell_not_executed":
    "Не удалось запустить контейнер: среда выполнения контейнера не смогла выполнить стартовую программу «{program}». Программа не выполнялась, поэтому в логах нет вывода приложения. Команда Docker выполняется через {program} -c: очистите команду Docker, чтобы использовать программу образа по умолчанию, или возьмите образ, в котором есть {program}.",
  "deploys.reason.start_environment_too_large":
    "Не удалось запустить контейнер: окружение слишком велико, чтобы запустить «{program}»: одна переменная может занимать не более 128 KiB, а всё окружение — около 2 MiB. Программа не выполнялась, поэтому в логах нет вывода приложения. Перенесите большие значения в секретные файлы или отвяжите группу окружения.",
  "deploys.reason.start_could_not_launch":
    "Не удалось запустить контейнер: среда выполнения контейнера не смогла запустить стартовую программу. Программа не выполнялась, поэтому в логах нет вывода приложения. Проверьте команду Docker и точку входа (entrypoint) образа.",
  "deploys.reason.probe_http_waiting":
    "Контейнер запущен, но его проверка {kind} ещё не пройдена, поэтому выкатка ожидает: GET {path} на порту {port}. Убедитесь, что путь возвращает статус 2xx или 3xx на собственном порту сервиса.{hint}",
  "deploys.reason.probe_http_waiting_restarted":
    "Контейнер запущен, но его проверка {kind} ещё не пройдена, поэтому выкатка ожидает: GET {path} на порту {port}. Проверка liveness уже перезапускала контейнер (раз: {restarts}), так что проверка не проходит, а не просто выполняется медленно. Убедитесь, что путь возвращает статус 2xx или 3xx на собственном порту сервиса.{hint}",
  "deploys.reason.probe_http_failed":
    "Контейнер запущен, но его проверка {kind} так и не была пройдена в отведённое для выкатки время, поэтому деплой не удался: GET {path} на порту {port}. Убедитесь, что путь возвращает статус 2xx или 3xx на собственном порту сервиса.{hint}",
  "deploys.reason.probe_http_failed_restarted":
    "Контейнер запущен, но его проверка {kind} так и не была пройдена в отведённое для выкатки время, поэтому деплой не удался: GET {path} на порту {port}. Проверка liveness уже перезапускала контейнер (раз: {restarts}), так что проверка не проходит, а не просто выполняется медленно. Убедитесь, что путь возвращает статус 2xx или 3xx на собственном порту сервиса.{hint}",
  "deploys.reason.probe_tcp_waiting":
    "Контейнер запущен, но его проверка {kind} ещё не пройдена, поэтому выкатка ожидает: TCP-подключение к порту {port}. Путь проверки работоспособности не задан, поэтому используется TCP-подключение, которое лишь проверяет, слушает ли процесс этот порт.{hint}",
  "deploys.reason.probe_tcp_waiting_restarted":
    "Контейнер запущен, но его проверка {kind} ещё не пройдена, поэтому выкатка ожидает: TCP-подключение к порту {port}. Проверка liveness уже перезапускала контейнер (раз: {restarts}), так что проверка не проходит, а не просто выполняется медленно. Путь проверки работоспособности не задан, поэтому используется TCP-подключение, которое лишь проверяет, слушает ли процесс этот порт.{hint}",
  "deploys.reason.probe_tcp_failed":
    "Контейнер запущен, но его проверка {kind} так и не была пройдена в отведённое для выкатки время, поэтому деплой не удался: TCP-подключение к порту {port}. Путь проверки работоспособности не задан, поэтому используется TCP-подключение, которое лишь проверяет, слушает ли процесс этот порт.{hint}",
  "deploys.reason.probe_tcp_failed_restarted":
    "Контейнер запущен, но его проверка {kind} так и не была пройдена в отведённое для выкатки время, поэтому деплой не удался: TCP-подключение к порту {port}. Проверка liveness уже перезапускала контейнер (раз: {restarts}), так что проверка не проходит, а не просто выполняется медленно. Путь проверки работоспособности не задан, поэтому используется TCP-подключение, которое лишь проверяет, слушает ли процесс этот порт.{hint}",
  "deploys.reason.rollout_deadline_exceeded":
    "Выкатка не стала работоспособной в пределах допустимого срока",
  "deploys.reason.pre_deploy_window_exceeded":
    "Команда перед деплоем не завершилась в отведённое время ({minutes} мин); проверьте логи предварительного деплоя",
  "deploys.reason.pre_deploy_out_of_memory":
    "Команде перед деплоем не хватило памяти (код выхода {code}); проверьте логи предварительного деплоя",
  "deploys.reason.pre_deploy_exited":
    "Команда перед деплоем завершилась с кодом {code}; проверьте логи предварительного деплоя",
  "deploys.reason.pre_deploy_failed":
    "Команда перед деплоем завершилась с ошибкой; проверьте логи предварительного деплоя",
  "deploys.reason.pre_deploy_could_not_launch":
    "Команду перед деплоем не удалось запустить: среда выполнения контейнера не смогла запустить её программу; программа не выполнялась, поэтому логов предварительного деплоя нет",
  "deploys.reason.pre_deploy_program_missing":
    "Команду перед деплоем не удалось запустить: программы «{program}» нет в этом образе; программа не выполнялась, поэтому логов предварительного деплоя нет",
  "deploys.reason.pre_deploy_program_not_executable":
    "Команду перед деплоем не удалось запустить: программа «{program}» не является исполняемой в этом образе; программа не выполнялась, поэтому логов предварительного деплоя нет",
  "deploys.reason.pre_deploy_program_not_executed":
    "Команду перед деплоем не удалось запустить: среда выполнения контейнера не смогла выполнить «{program}»; программа не выполнялась, поэтому логов предварительного деплоя нет",
  "deploys.reason.build_never_started": "Сборка не началась: {cause}",
  "deploys.reason.build_abandoned":
    "Сборка не завершилась в отведённое время, а запись App этого сервиса не удалось прочитать, чтобы объяснить причину",
  "deploys.reason.deploy_abandoned":
    "Деплой не завершился в отведённое время, а запись App этого сервиса не удалось прочитать, чтобы объяснить причину",
  "deploys.reason.platform_error":
    "bex не смог применить этот релиз из-за ошибки платформы, а не из-за вашего кода или настроек. {support}, указав ссылку {ref}",
  "deploys.reason.canceled_suspended": "Отменён при приостановке сервиса",
  "deploys.reason.superseded_by_newer_release": "Заменён более новым релизом",
  "deploys.reason.superseded_by": "Заменён деплоем {deploy}",
  "deploys.reason.canceled_by_restart":
    "Отменён перезапуском {deploy}, который сохранил работающий релиз: то, что применял этот деплой, не было развёрнуто",
  "deploys.reason.canceled_along_with": "Отменён вместе с {deploy}",
  "deploys.reason.canceled_along_with_newer":
    "Отменён вместе с более новым деплоем",
  "deploys.reason.restart_service_gone": "Сервис больше не существует",
  "deploys.reason.restart_wait_timed_out":
    "Деплой, которого ожидал этот перезапуск, не завершился за {wait}",
  "deploys.reason.deploy_wait_timed_out":
    "Деплой, которого ожидал этот, не завершился за {wait}",
  "deploys.reason.probe_other_waiting":
    "Контейнер запущен, но его проверка {kind} ещё не пройдена, поэтому выкатка ожидает: настроенная проверка работоспособности. Убедитесь, что путь возвращает статус 2xx или 3xx на собственном порту сервиса.{hint}",
  "deploys.reason.probe_other_waiting_restarted":
    "Контейнер запущен, но его проверка {kind} ещё не пройдена, поэтому выкатка ожидает: настроенная проверка работоспособности. Проверка liveness уже перезапускала контейнер (раз: {restarts}), так что проверка не проходит, а не просто выполняется медленно. Убедитесь, что путь возвращает статус 2xx или 3xx на собственном порту сервиса.{hint}",
  "deploys.reason.probe_other_failed":
    "Контейнер запущен, но его проверка {kind} так и не была пройдена в отведённое для выкатки время, поэтому деплой не удался: настроенная проверка работоспособности. Убедитесь, что путь возвращает статус 2xx или 3xx на собственном порту сервиса.{hint}",
  "deploys.reason.probe_other_failed_restarted":
    "Контейнер запущен, но его проверка {kind} так и не была пройдена в отведённое для выкатки время, поэтому деплой не удался: настроенная проверка работоспособности. Проверка liveness уже перезапускала контейнер (раз: {restarts}), так что проверка не проходит, а не просто выполняется медленно. Убедитесь, что путь возвращает статус 2xx или 3xx на собственном порту сервиса.{hint}",
  "deploys.reason.probe_open_port_waiting":
    "Контейнер запущен, но его проверка {kind} ещё не пройдена, поэтому выкатка ожидает: TCP-подключение к любому открытому порту экземпляра. Путь проверки работоспособности не задан, поэтому используется TCP-подключение, которое лишь проверяет, слушает ли процесс хотя бы один порт.{hint}",
  "deploys.reason.probe_open_port_waiting_restarted":
    "Контейнер запущен, но его проверка {kind} ещё не пройдена, поэтому выкатка ожидает: TCP-подключение к любому открытому порту экземпляра. Проверка liveness уже перезапускала контейнер (раз: {restarts}), так что проверка не проходит, а не просто выполняется медленно. Путь проверки работоспособности не задан, поэтому используется TCP-подключение, которое лишь проверяет, слушает ли процесс хотя бы один порт.{hint}",
  "deploys.reason.probe_open_port_failed":
    "Контейнер запущен, но его проверка {kind} так и не была пройдена в отведённое для выкатки время, поэтому деплой не удался: TCP-подключение к любому открытому порту экземпляра. Путь проверки работоспособности не задан, поэтому используется TCP-подключение, которое лишь проверяет, слушает ли процесс хотя бы один порт.{hint}",
  "deploys.reason.probe_open_port_failed_restarted":
    "Контейнер запущен, но его проверка {kind} так и не была пройдена в отведённое для выкатки время, поэтому деплой не удался: TCP-подключение к любому открытому порту экземпляра. Проверка liveness уже перезапускала контейнер (раз: {restarts}), так что проверка не проходит, а не просто выполняется медленно. Путь проверки работоспособности не задан, поэтому используется TCP-подключение, которое лишь проверяет, слушает ли процесс хотя бы один порт.{hint}",
  "deploys.reason.hint_image_default_port":
    " Ничто не приняло TCP-подключение на порту {port}, который выбран по умолчанию, так как образ не объявляет TCP-портов. Сервер должен слушать хост 0.0.0.0 на порту из PORT ({port}).",
  "deploys.reason.hint_image_declared_ports":
    " Ничто не приняло TCP-подключение на порту {port}, основном порту, выбранном из объявленных образом TCP-портов ({ports}). Привяжите сервер к 0.0.0.0 на одном из этих портов или задайте переменной окружения PORT порт, который он слушает.",
  "deploys.reason.hint_web_image_declared_ports":
    " Ничто не приняло TCP-подключение на порту {port}, основном порту, выбранном из объявленных образом TCP-портов ({ports}). Сервер должен слушать хост 0.0.0.0 на порту из PORT ({env}) или на одном из объявленных образом портов.",
  "deploys.reason.hint_env_port_only":
    " Ничто не приняло TCP-подключение на порту {port}, заданном переменной окружения PORT сервиса; образ не объявляет других TCP-портов. Привяжите сервер к 0.0.0.0 на порту {port} или задайте переменной окружения PORT порт, который он слушает.",
  "deploys.reason.hint_env_port_closed":
    " Ничто не приняло TCP-подключение на порту {port}, заданном переменной окружения PORT сервиса. Привяжите сервер к 0.0.0.0 на порту {port} или измените переменную окружения PORT на порт, который сервис слушает.",
  "deploys.reason.hint_last_result": " Последний результат: {result}.",
  "deploys.reason.hint_configured_port_only":
    " Ничто не приняло TCP-подключение на порту {port}, заданном в настройках порта сервиса; образ не объявляет других TCP-портов. Привяжите сервер к 0.0.0.0 на порту {port} или задайте переменной окружения PORT порт, который он слушает.",
  "deploys.reason.hint_env_port_declared":
    " Ничто не приняло TCP-подключение на порту {port}, заданном переменной окружения PORT сервиса; образ объявляет TCP-порты ({ports}). Измените переменную окружения PORT на порт, который сервис слушает, или удалите её, чтобы использовать порт образа.",
  "deploys.reason.hint_configured_port_declared":
    " Ничто не приняло TCP-подключение на порту {port}, заданном в настройках порта сервиса; образ объявляет TCP-порты ({ports}). Задайте переменной окружения PORT порт, который он слушает.",
  "deploys.reason.hint_background_worker":
    " Если сервису не нужно принимать трафик ни на каком порту, создайте вместо него Background Worker.",
  "deploys.reason.hint_no_http_discovered":
    " Ни один порт не ответил по HTTP при обнаружении во время запуска.",
  "deploys.reason.hint_listening": " Процесс слушает порт {port}.",
  "deploys.reason.hint_listening_adopted":
    " Процесс слушает порт {port}, который теперь использует сервис.",
  "deploys.reason.hint_listening_ports":
    " Процесс слушает порты {ports}, а не порт {port}; задайте переменной окружения PORT тот порт, который обслуживает HTTP.",
  "deploys.reason.hint_listening_primary":
    " Процесс слушает порт {port}, который теперь использует сервис как основной.",
  "deploys.reason.hint_no_open_port":
    " На инстансе не обнаружено открытых портов: сервер должен слушать хост 0.0.0.0 на порту из PORT ({port}).",
  "deploys.reason.hint_no_open_port_before":
    " На инстансе не обнаружено открытых портов: сервер должен слушать хост 0.0.0.0 на порту из PORT ({port}); ранее он слушал порт {previous}.",
  "deploys.reason.hint_no_open_service_port":
    " На инстансе не обнаружено открытых портов: сервер должен слушать хост 0.0.0.0 на порту сервиса ({port}).",
  "deploys.reason.hint_no_open_port_localhost":
    " На 0.0.0.0 не обнаружено открытых портов, но на localhost порты открыты ({ports}): сервер должен слушать хост 0.0.0.0 на порту из PORT ({port}).",
  "deploys.reason.hint_no_open_http_port":
    " На 0.0.0.0 открыты порты ({ports}), но ни один не отвечает по HTTP: сервер должен отдавать HTTP на порту из PORT ({port}). Если сервису не нужно принимать публичный HTTP-трафик, создайте вместо него Private Service.",
  "deploys.reason.hint_reserved_port":
    " Процесс отдаёт HTTP на порту {reserved}, а он зарезервирован: привяжите сервер к 0.0.0.0 на порту из PORT ({port}). Зарезервированы порты 18012, 18013 и 19099.",
  "deploys.reason.hint_crash_port_bind":
    " Если сбой связан с привязкой порта: процесс должен слушать $PORT ({port}).",
  "deploys.reason.hint_early_exit_port":
    " Сервер должен слушать $PORT ({port}), пока не получит SIGTERM.",
  "deploys.reason.queued_build_limit":
    "{noun}: активно {active} из {limit} одновременных сборок; ожидание свободного слота",
  "deploys.reason.queued_cluster_full":
    "Ёмкость кластера для сборок исчерпана; ожидание свободного слота",
  "deploys.reason.queued_slot_taken":
    "Параллельный запуск занял последний слот сборки; ожидание свободного слота",
  "deploys.reason.queued_database":
    "Ожидание, пока связанная база данных {database} станет доступной, перед сборкой",
  "deploys.reason.queued_key_value":
    "Ожидание, пока связанный Key Value {keyvalue} станет доступен, перед сборкой",
  "deploys.reason.queued_service":
    "Ожидание, пока связанный сервис {service} перейдёт в статус Live, перед сборкой",
  "deploys.reason.queued_datastore":
    "Ожидание данных подключения связанного хранилища данных перед сборкой",
  "deploys.reason.waiting_database":
    "Ожидание, пока связанная база данных {database} станет доступной",
  "deploys.reason.waiting_key_value":
    "Ожидание, пока связанный Key Value {keyvalue} станет доступен",
  "deploys.reason.waiting_service":
    "Ожидание, пока связанный сервис {service} перейдёт в статус Live",
  "deploys.reason.queued_build_credential":
    "Ожидание, пока реестр примет учётные данные сборки этого приложения",
  "deploys.reason.queued_pull_credential":
    "Ожидание, пока реестр примет учётные данные для скачивания образа этого приложения",
  "deploys.reason.queued_capacity": "Ожидание ресурсов для сборки: {detail}",
  "deploys.reason.queued_capacity_pod":
    "Ожидание ресурсов для сборки: задание сборки отправлено; ожидание создания пода сборки",
  "deploys.reason.queued_capacity_no_node":
    "Ожидание ресурсов для сборки: пока нет узла сборки со свободными ресурсами",
  "deploys.reason.queued_capacity_short":
    "Ожидание ресурсов для сборки: пока нет узла сборки со свободными ресурсами (не хватает свободных ресурсов: {resources})",
  "deploys.reasonParam.kind.startup": "запуска",
  "deploys.reasonParam.kind.readiness": "готовности",
  "deploys.reasonParam.noun.workspace": "рабочее пространство",
  "deploys.reasonWait.duration": "{units}",
  "deploys.reasonWait.hours": "{hours} ч",
  "deploys.reasonWait.minutes": "{minutes} мин",
  "deploys.reasonWait.seconds": "{seconds} с",
  "deploys.factBuild": "Сборка",
  "deploys.factBuildSource": "Источник сборки",
  "deploys.buildIdLabel": "ID сборки",
  "deploys.buildIdCopied": "ID сборки скопирован",
  "deploys.buildIdCopyFailed": "Не удалось скопировать ID сборки",
  "deploys.buildSourceIdLabel": "ID источника сборки",
  "deploys.buildSourceIdCopyFailed":
    "Не удалось скопировать ID источника сборки",
  "deploys.noticesTitle": "Уведомления",
  "deploys.noticeTroubleshoot":
    "Типичные способы решить проблемы с деплоем описаны в нашей {link}.",
  "deploys.noticeTroubleshootLink": "документации",
  "deploys.noticeRebuildSource":
    "Сборка этого деплоя взята из источника сборки {source}.",
  "deploys.noticeRebuildBody":
    "Пересоберите последний коммит и разверните его в этом сервисе и в остальных связанных сервисах.",
  "deploys.noticeBuildCacheCleared": "Кеш сборки очищен",
  "deploys.noticeFreePlan": "Переведено на бесплатный вычислительный план",
  "deploys.noticeMaintenance":
    "bex периодически проводит обслуживание без простоя, чтобы платформа работала надёжно.",
  "deploys.noticeRolledBackTo": "Откат к {deploy}",
  "deploys.noticeBuildGone":
    "Откат недоступен, потому что эта сборка больше не существует.",
  "deploys.noticeSettingsGone":
    "Откат недоступен, потому что переменные окружения, секретные файлы и команды этого деплоя больше не хранятся.",
  "deploys.noticeSyncedFrom": "Синхронизировано из {blueprint}",
  "deploys.noticeCanceledByYou": "Отменён вами",
  "deploys.noticeCanceledByYouViaApi": "Отменён вами через API",
  "deploys.noticeCanceledBy": "Отменён пользователем {user}",
  "deploys.noticeCanceledByViaApi": "Отменён пользователем {user} через API",
  "deploys.noticeInProgress": "{deploy} выполняется",
  "deploys.noticeAnotherDeploy": "Другой деплой",
  "deploys.noticeCancelPolicy":
    "Чтобы новые деплои не отменяли выполняющиеся, измените {policy}",
  "deploys.noticeQueuePolicy":
    "Чтобы деплои не вставали в очередь, измените {policy}",
  "deploys.noticePolicyLink": "политику перекрывающихся деплоев.",
  "deploys.noticeHealthWaiting":
    "Ожидание, пока внутренняя {link} вернёт успешный код ответа",
  "deploys.noticeHealthWaitingAt":
    "Ожидание, пока внутренняя {link} вернёт успешный код ответа по адресу: {address}",
  "deploys.noticeHealthTimedOut":
    "Время ожидания истекло: внутренняя {link} не вернула успешный код ответа",
  "deploys.noticeHealthTimedOutAt":
    "Время ожидания истекло: внутренняя {link} не вернула успешный код ответа по адресу: {address}",
  "deploys.noticeHealthLink": "проверка работоспособности",
  "deploys.reservedPortWarning":
    "Похоже, ваш сервис слушает порт {port}, а это зарезервированный порт для {link} Настройте сервис так, чтобы он слушал порт, не входящий в наши зарезервированные порты: {ports}.",
  "deploys.reservedPortWarningLink": "бесплатных вычислительных планов.",
  "deploys.rollbackTitle": "Подтверждение отката",
  "deploys.rollbackLead": "Откат отменяет некоторые изменения конфигурации.",
  "deploys.rollbackLearnMore": "Подробнее.",
  "deploys.rollbackLoading": "Загрузка изменений конфигурации",
  "deploys.rollbackUnavailable":
    "Не удалось загрузить конфигурацию текущего работающего деплоя. Откат к этому деплою может привести к непредвиденным изменениям конфигурации.",
  "deploys.rollbackNoChanges":
    "С момента этого деплоя конфигурация не менялась.",
  "deploys.rollbackRowStartCommand": "Команда запуска",
  "deploys.rollbackRowPreDeployCommand": "Команда перед деплоем",
  "deploys.rollbackRowDockerCommand": "Команда Docker",
  "deploys.rollbackRowHealthCheckPath": "Путь проверки работоспособности",
  "deploys.rollbackRowInstances": "Инстансы",
  "deploys.rollbackRowEnvVars": "Переменные окружения",
  "deploys.rollbackRowEnvGroup": "Группа окружения",
  "deploys.rollbackRowSecretFiles": "Секретные файлы",
  "deploys.rollbackRowPlan": "Тариф",
  "deploys.rollbackNone": "нет",
  "deploys.rollbackChange": "Изменение конфигурации",
  "deploys.rollbackRemoved": "Удалено",
  "deploys.rollbackAdded": "Добавлено",
  "deploys.rollbackEnvKey": "Ключ",
  "deploys.rollbackEnvValue": "Значение",
  "deploys.rollbackSecretFileAdded":
    "Секретный файл {name} был добавлен после этого деплоя. Откат его проигнорирует.",
  "deploys.rollbackSecretFileDeleted":
    "Секретный файл {name} был удалён после этого деплоя. Откат восстановит файл.",
  "deploys.rollbackSecretFileChanged":
    "Секретный файл {name} был изменён после этого деплоя. Откат вернёт исходное содержимое.",
  "deploys.rollbackGroupUnlink":
    "Откат отвяжет группу окружения {name}, которая была подключена к сервису после этого деплоя.",
  "deploys.rollbackGroupLink":
    "Откат подключит группу окружения {name}, которая была отвязана от сервиса после этого деплоя.",
  "deploys.rollbackGroupDeleted_one":
    "Этот деплой был связан с {n} группой окружения, которая с тех пор удалена. Её нельзя восстановить.",
  "deploys.rollbackGroupDeleted_few":
    "Этот деплой был связан с {n} группами окружения, которые с тех пор удалены. Их нельзя восстановить.",
  "deploys.rollbackGroupDeleted_many":
    "Этот деплой был связан с {n} группами окружения, которые с тех пор удалены. Их нельзя восстановить.",
  "deploys.rollbackGroupDeleted_other":
    "Этот деплой был связан с {n} группами окружения, которые с тех пор удалены. Их нельзя восстановить.",
  "deploys.rollbackGroupCurrentValues":
    "Откат будет использовать текущие ключи и значения групп окружения, подключённых к этому деплою.",
  "deploys.rollbackStaticGroupNotUse":
    "Откат не будет использовать группу окружения {name}, которая была подключена к сайту после этой сборки.",
  "deploys.rollbackStaticGroupUse":
    "Откат будет использовать группу окружения {name}, которая была отвязана от сайта после этой сборки.",
  "deploys.rollbackStaticGroupDeleted_one":
    "Эта сборка использовала {n} группу окружения, которая с тех пор удалена. Откат будет использовать её исходные значения.",
  "deploys.rollbackStaticGroupDeleted_few":
    "Эта сборка использовала {n} группы окружения, которые с тех пор удалены. Откат будет использовать их исходные значения.",
  "deploys.rollbackStaticGroupDeleted_many":
    "Эта сборка использовала {n} групп окружения, которые с тех пор удалены. Откат будет использовать их исходные значения.",
  "deploys.rollbackStaticGroupDeleted_other":
    "Эта сборка использовала {n} группы окружения, которые с тех пор удалены. Откат будет использовать их исходные значения.",
  "deploys.rollbackStaticGroupOriginalValues":
    "Откат будет использовать исходные значения групп окружения, которые использовала эта сборка.",
  "deploys.rollbackPlanWarning":
    "В вашем текущем тарифе меньше CPU и памяти, чем в тарифе, на котором изначально работал этот деплой. Чтобы откат прошёл успешно, возможно, потребуется перейти на другой тариф.",
  "deploys.rollbackStaticNotice": "Откат не затронет изменения {what}.",
  "deploys.rollbackStaticNoticeWhat": "редиректов, рерайтов и заголовков",
  "deploys.rollbackAutoDeployTitle": "Автодеплой",
  "deploys.rollbackAutoDeployBody":
    "Будет отключён для этого сервиса, чтобы избежать случайных деплоев.",
  "deploys.rollbackConfirm": "Откатиться к этому деплою",
  "deploys.rollbackCancel": "Отменить",
  "deploys.rollbackErrorTitle": "Ошибка:",
};

export default ruDeploys;

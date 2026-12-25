const ruWebhooks: Record<string, string> = {
  "webhooks.title": "Вебхуки",
  "webhooks.description":
    "Отправляйте подписанные уведомления о событиях (деплои, приостановки, перезапуски, масштабирование) на ваши эндпоинты — без опроса. Секрет подписи каждого вебхука находится в его настройках.",
  "webhooks.colEndpoint": "Эндпоинт",
  "webhooks.colEvents": "События",
  "webhooks.colEnabled": "Включён",
  "webhooks.colLatest": "Последняя доставка",
  "webhooks.searchEndpoints": "Поиск вебхуков",
  "webhooks.searchEndpointsHelp":
    "Поиск по названию, адресу назначения или событию",
  "webhooks.searchEndpointsEmpty":
    "Нет вебхуков, соответствующих вашему запросу.",
  "webhooks.emptyTitle": "Нет вебхуков",
  "webhooks.emptyBody":
    "Добавьте эндпоинт, чтобы получать уведомления, когда ваши сервисы разворачиваются, перезапускаются или масштабируются.",
  "webhooks.forbiddenTitle": "Нет доступа",
  "webhooks.forbiddenBody":
    "У вас нет прав на просмотр вебхуков этого рабочего пространства.",
  "webhooks.errorTitle": "Не удалось загрузить вебхуки",
  "webhooks.errorBody": "Что-то пошло не так. Повторите попытку.",
  "webhooks.proOnly":
    "Вебхуки доступны на тарифе Pro и выше. Существующие эндпоинты продолжают получать доставки.",
  "webhooks.create": "Добавить вебхук",
  "webhooks.createTitle": "Добавить вебхук",
  "webhooks.createDescription":
    "bex будет отправлять POST-запрос с подписанным JSON на этот URL при каждом событии, на которое оформлена подписка.",
  "webhooks.createEnabledHelp":
    "Начать доставку сразу. Включить её можно позже в настройках.",
  "webhooks.fieldName": "Название",
  "webhooks.fieldNamePlaceholder": "напр. deploy-alerts-slack-bot",
  "webhooks.fieldUrl": "URL эндпоинта",
  "webhooks.fieldEvents": "События для отправки",
  "webhooks.eventsLoading": "Загрузка типов событий…",
  "webhooks.eventsLoadError":
    "Не удалось загрузить типы событий. Повторите попытку перед сохранением.",
  "webhooks.eventsRetry": "Повторить загрузку типов событий",
  "webhooks.eventsEmpty":
    "Сейчас нет типов событий, на которые можно подписаться.",
  "webhooks.formUnavailableEvents":
    "Создание недоступно, пока не загружены типы событий.",
  "webhooks.formErrorsSummary":
    "Исправьте выделенные поля и повторите попытку.",
  "webhooks.validation.nameRequired": "Введите название вебхука.",
  "webhooks.validation.nameDuplicate":
    "Вебхук с таким названием уже существует.",
  "webhooks.validation.urlRequired": "Введите URL эндпоинта.",
  "webhooks.validation.urlHTTPS":
    "Введите абсолютный HTTPS-URL без встроенных учётных данных.",
  "webhooks.validation.urlPublic":
    "Введите URL, доступный из публичного интернета. Частные, loopback- и link-local-адреса не могут принимать вебхуки.",
  "webhooks.validation.eventsRequired": "Выберите хотя бы одно событие.",
  "webhooks.validation.eventsInvalid":
    "Выбор событий изменился. Перезагрузите каталог и выберите снова.",
  "webhooks.errors.planLimit":
    "Вебхуки доступны на тарифе Pro и выше. Это рабочее пространство на тарифе Hobby, поэтому добавить эндпоинт нельзя.",
  "webhooks.planGate":
    "Вебхуки доступны на тарифе Pro и выше. Перейдите на другой тариф, чтобы добавить эндпоинт.",
  "webhooks.errors.planFull":
    "В этом рабочем пространстве достигнут лимит вебхуков для тарифа {plan} ({limit}). Чтобы добавить новую конечную точку, удалите одну из существующих.",
  "webhooks.errors.endpointLimit":
    "Это рабочее пространство достигло лимита эндпоинтов вебхуков.",
  "webhooks.errors.endpointDisabled":
    "Включите этот эндпоинт, прежде чем повторно отправлять доставку.",
  "webhooks.errors.deliveryPending":
    "Попытка доставки уже в очереди. Дождитесь её завершения.",
  "webhooks.errors.staleState":
    "Этот вебхук был изменён или удалён. Обновите страницу и повторите попытку.",
  "webhooks.manageRequired":
    "Вы можете просматривать этот вебхук, но изменять его могут только менеджеры рабочего пространства.",
  "webhooks.latestNever": "Не отправлялся",
  "webhooks.latestDelivered": "Успешно",
  "webhooks.latestFailed": "Сбой",
  "webhooks.latestRetrying": "Повторная попытка",
  "webhooks.createCancel": "Отмена",
  "webhooks.createSubmit": "Создать вебхук",
  "webhooks.createSuccess": "Вебхук создан",
  "webhooks.createError": "Не удалось создать вебхук",
  "webhooks.copy": "Копировать секрет подписи",
  "webhooks.copied": "Секрет скопирован в буфер обмена",
  "webhooks.copyError":
    "Не удалось скопировать — выделите текст и скопируйте вручную",
  "webhooks.toggle": "Включён",
  "webhooks.enableSuccess": "{name} включён",
  "webhooks.disableSuccess": "{name} отключён",
  "webhooks.toggleError": "Не удалось обновить {name}",
  "webhooks.delete": "Удалить",
  "webhooks.deleteConfirmTitle": "Удалить {name}?",
  "webhooks.deleteConfirmBody":
    "Новые события на этот эндпоинт отправляться не будут, а история его доставок будет удалена.",
  "webhooks.deleteCancel": "Отмена",
  "webhooks.deleteSuccess": "{name} удалён",
  "webhooks.deleteError": "Не удалось удалить {name}",
  "webhooks.history": "История доставок",
  "webhooks.historyTitle": "Доставки — {name}",
  "webhooks.historyBody":
    "Каждое событие, отправленное на этот эндпоинт, сначала новые. Неудачные доставки повторяются с экспоненциальной задержкой; при повторяющихся сбоях эндпоинт отключается.",
  "webhooks.historyEmptyTitle": "Доставок пока нет",
  "webhooks.historyEmptyBody":
    "Вызовите событие, на которое оформлена подписка, например деплой, и оно появится здесь.",
  "webhooks.historyFilteredEmptySuccessfulTitle": "Нет успешных доставок",
  "webhooks.historyFilteredEmptyFailedTitle": "Нет неудачных доставок",
  "webhooks.historyFilteredEmptyRangeTitle": "Нет доставок в этом диапазоне",
  "webhooks.historyFilteredEmptyBody":
    "Другие доставки могут относиться к другому статусу или периоду времени.",
  "webhooks.historyClearFilters": "Сбросить фильтры",
  "webhooks.historyErrorTitle": "Не удалось загрузить доставки",
  "webhooks.historyErrorBody": "Что-то пошло не так. Повторите попытку.",
  "webhooks.colEvent": "Событие",
  "webhooks.colService": "Сервис",
  "webhooks.serviceDeleted": "(удалён)",
  "webhooks.colStatus": "Статус",
  "webhooks.colAttempts": "Попытка",
  "webhooks.colResponse": "Ответ",
  "webhooks.colWhen": "Когда",
  "webhooks.colActions": "Действия",
  "webhooks.status.pending": "Ожидает",
  "webhooks.status.delivered": "Доставлено",
  "webhooks.status.failed": "Сбой",
  "webhooks.httpStatus": "HTTP {status}",
  "webhooks.openSourceEvent": "{label} — открыть исходное событие {id}",
  "webhooks.requestPayload": "Тело запроса",
  "webhooks.endpointResponse": "Ответ эндпоинта",
  "webhooks.noRequestEvidence": "Данных о запросе нет.",
  "webhooks.noResponseEvidence": "Ответ не был записан.",
  "webhooks.attemptIdentity":
    "Попытка {attemptId} · исходное событие {eventId}",
  "webhooks.parentDeliveryStatus": "Состояние уведомления: {status}",
  "webhooks.retryScheduled": "Следующая автоматическая попытка: {date}",
  "webhooks.resend": "Отправить повторно",
  "webhooks.resending": "Повторная отправка…",
  "webhooks.resendConfirmTitle": "Отправить этот вебхук повторно?",
  "webhooks.resendConfirmBody":
    "В очередь будет поставлена новая подписанная попытка с тем же исходным событием и телом запроса.",
  "webhooks.resendCancel": "Отмена",
  "webhooks.resendSuccess": "Повторная отправка вебхука поставлена в очередь",
  "webhooks.resendError": "Не удалось повторно отправить этот вебхук",
  "webhooks.loadMore": "Загрузить ещё",
  "webhooks.selectedCount_one": "Выбрано {count} событие",
  "webhooks.selectedCount_few": "Выбрано {count} события",
  "webhooks.selectedCount_many": "Выбрано {count} событий",
  "webhooks.selectedCount_other": "Выбрано {count} события",
  "webhooks.searchEvents": "Поиск событий",
  "webhooks.searchNoMatches": "Нет событий, соответствующих запросу",
  "webhooks.allEvents": "Все события",
  "webhooks.groupToggle": "Переключить события: {group}",
  "webhooks.group.deploy": "Деплой",
  "webhooks.group.autoDeploy": "Автодеплой",
  "webhooks.group.serviceAvailability": "Доступность сервиса",
  "webhooks.group.scaling": "Масштабирование",
  "webhooks.group.cronJobRun": "Запуск Cron Job",
  "webhooks.group.maintenance": "Обслуживание",
  "webhooks.group.maintenanceMode": "Режим обслуживания",
  "webhooks.group.disk": "Диск",
  "webhooks.group.postgres": "Postgres",
  "webhooks.group.keyValue": "Key Value",
  "webhooks.group.suspension": "Приостановка",
  "webhooks.group.agentSession": "Облачные агенты",
  "webhooks.group.other": "Другое",
  "webhooks.event.deploy_started": "Деплой начат",
  "webhooks.event.branch_deleted": "Ветка удалена",
  "webhooks.event.build_started": "Сборка начата",
  "webhooks.event.build_ended": "Сборка завершена",
  "webhooks.event.pre_deploy_started": "Команда перед деплоем начата",
  "webhooks.event.pre_deploy_ended": "Команда перед деплоем завершена",
  "webhooks.event.job_run_ended": "Запуск задачи завершён",
  "webhooks.event.auto_deploy_enabled": "Автодеплой включён",
  "webhooks.event.auto_deploy_disabled": "Автодеплой отключён",
  "webhooks.event.deploy_ended": "Деплой завершён",
  "webhooks.event.zero_downtime_redeploy_started":
    "Начат повторный деплой без простоя",
  "webhooks.event.zero_downtime_redeploy_ended":
    "Завершён повторный деплой без простоя",
  "webhooks.event.image_pull_failed": "Не удалось загрузить образ",
  "webhooks.event.artifact_fetch_failed": "Ошибка получения артефакта",
  "webhooks.event.artifact_source_changed": "Источник сборки изменён",
  "webhooks.event.pipeline_minutes_exhausted": "Минуты пайплайна исчерпаны",
  "webhooks.event.edge_cache_enabled": "Edge-кеш включён",
  "webhooks.event.edge_cache_disabled": "Edge-кеш отключён",
  "webhooks.event.edge_cache_purged": "Edge-кеш очищен",
  "webhooks.event.commit_ignored": "Коммит проигнорирован",
  "webhooks.event.server_failed": "Сбой сервера",
  "webhooks.event.server_hardware_failure": "Аппаратный сбой сервера",
  "webhooks.event.server_available": "Сервер доступен",
  "webhooks.event.autoscaling_started": "Автомасштабирование началось",
  "webhooks.event.autoscaling_ended": "Автомасштабирование завершено",
  "webhooks.event.branch_changed": "Ветка изменена",
  "webhooks.event.cron_job_run_started": "Запуск Cron Job начат",
  "webhooks.event.cron_job_run_ended": "Запуск Cron Job завершён",
  "webhooks.event.maintenance_started": "Обслуживание начато",
  "webhooks.event.maintenance_ended": "Обслуживание завершено",
  "webhooks.event.maintenance_mode_enabled": "Режим обслуживания включён",
  "webhooks.event.maintenance_mode_uri_updated":
    "URI режима обслуживания обновлён",
  "webhooks.event.disk_created": "Диск создан",
  "webhooks.event.disk_updated": "Диск обновлён",
  "webhooks.event.disk_deleted": "Диск удалён",
  "webhooks.event.disk_snapshot_restored": "Снимок диска восстановлен",
  "webhooks.event.postgres_created": "Postgres создан",
  "webhooks.event.postgres_restarted": "Postgres перезапущен",
  "webhooks.event.postgres_credentials_created":
    "Учётные данные Postgres созданы",
  "webhooks.event.postgres_credentials_deleted":
    "Учётные данные Postgres удалены",
  "webhooks.event.postgres_backup_started":
    "Резервное копирование Postgres начато",
  "webhooks.event.postgres_available": "Postgres доступен",
  "webhooks.event.postgres_unavailable": "Postgres недоступен",
  "webhooks.event.postgres_ha_status_changed":
    "Высокая доступность Postgres изменена",
  "webhooks.event.postgres_cluster_leader_changed":
    "Лидер кластера Postgres изменён",
  "webhooks.event.workflow_version_ended":
    "Выполнение версии рабочего процесса завершено",
  "webhooks.event.postgres_connection_pool_changed":
    "Конфигурация пула подключений Postgres изменена",
  "webhooks.event.postgres_connection_pool_enabled_changed":
    "Пул подключений Postgres изменён",
  "webhooks.event.postgres_disk_size_changed": "Размер диска Postgres изменён",
  "webhooks.event.postgres_disk_autoscaling_enabled_changed":
    "Автомасштабирование диска Postgres изменено",
  "webhooks.event.postgres_read_replicas_changed":
    "Реплики Postgres для чтения изменены",
  "webhooks.event.postgres_read_replica_stale":
    "Реплика Postgres для чтения устарела",
  "webhooks.event.postgres_backup_completed":
    "Резервное копирование Postgres завершено",
  "webhooks.event.postgres_backup_failed":
    "Сбой резервного копирования Postgres",
  "webhooks.event.postgres_pitr_checkpoint_started":
    "Контрольная точка PITR Postgres начата",
  "webhooks.event.postgres_pitr_checkpoint_completed":
    "Контрольная точка PITR Postgres завершена",
  "webhooks.event.postgres_pitr_checkpoint_failed":
    "Сбой контрольной точки PITR Postgres",
  "webhooks.event.postgres_wal_archive_failed": "Сбой архивации WAL Postgres",
  "webhooks.event.postgres_restore_succeeded":
    "Восстановление Postgres выполнено",
  "webhooks.event.postgres_restore_failed": "Сбой восстановления Postgres",
  "webhooks.event.postgres_upgrade_started": "Обновление Postgres начато",
  "webhooks.event.postgres_upgrade_succeeded": "Обновление Postgres выполнено",
  "webhooks.event.postgres_upgrade_failed": "Сбой обновления Postgres",
  "webhooks.event.key_value_available": "Key Value доступен",
  "webhooks.event.key_value_unhealthy": "Key Value неработоспособен",
  "webhooks.event.key_value_config_restart":
    "Key Value перезапущен из-за изменения конфигурации",
  "webhooks.event.service_suspended": "Сервис приостановлен",
  "webhooks.event.service_resumed": "Сервис возобновлён",
  "webhooks.event.service_hibernated": "Сервис уснул",
  "webhooks.event.service_woken": "Сервис проснулся",
  "webhooks.event.agent_session_turn_succeeded":
    "Ход сессии агента выполнен успешно",
  "webhooks.event.agent_session_turn_failed": "Сбой хода сессии агента",
  "webhooks.event.agent_session_needs_input": "Сессии агента нужен ввод",
  "webhooks.event.service_moved": "Сервис перемещён",
  "webhooks.event.server_restarted": "Сервер перезапущен",
  "webhooks.event.instance_count_changed": "Число инстансов изменено",
  "webhooks.event.autoscaling_config_changed":
    "Конфигурация автомасштабирования изменена",
  "webhooks.event.plan_changed": "Тип инстанса изменён",
  "webhooks.newTitle": "Создать новый вебхук",
  "webhooks.newMenuLabel": "Новый вебхук",
  "webhooks.backToList": "Назад к вебхукам",
  "webhooks.fieldNameHelp": "Уникальное название этого вебхука.",
  "webhooks.fieldUrlHelp":
    "bex отправляет каждое уведомление на этот URL POST-запросом.",
  "webhooks.fieldUrlPlaceholder": "https://example.com/webhooks/bex",
  "webhooks.fieldEventsHelp":
    "Выберите, какие события в вашем рабочем пространстве будут вызывать уведомление вебхука.",
  "webhooks.detailKicker": "Вебхук",
  "webhooks.idLabel": "ID вебхука:",
  "webhooks.copyId": "Копировать ID вебхука",
  "webhooks.copyUrl": "Копировать URL эндпоинта",
  "webhooks.copiedGeneric": "Скопировано в буфер обмена",
  "webhooks.showMore": "Показать ещё {count}",
  "webhooks.showLess": "Показать меньше",
  "webhooks.createdByOn": "Создал {creator}, {date}",
  "webhooks.createdOn": "Создан {date}",
  "webhooks.tabActivity": "Активность",
  "webhooks.tabSettings": "Настройки",
  "webhooks.recentDeliveries": "Недавние доставки",
  "webhooks.recentDeliveriesHint":
    "Каждая строка — одна попытка доставки. Новые попытки появляются автоматически, пока эта вкладка открыта.",
  "webhooks.refresh": "Обновить",
  "webhooks.filterAll": "Все",
  "webhooks.filterSuccessful": "Успешные",
  "webhooks.filterFailed": "Неудачные",
  "webhooks.sentAfter": "Отправлено после",
  "webhooks.sentBefore": "Отправлено до",
  "webhooks.destinationBlocked": "Адрес назначения не разрешён",
  "webhooks.destinationUnreachableNotice":
    "Этот адрес недоступен из интернета, поэтому все доставки на него будут завершаться сбоем. Используйте публичный HTTPS-адрес.",
  "webhooks.transportError": "Ошибка транспорта",
  "webhooks.enabledBadge": "Включён",
  "webhooks.disabledBadge": "Отключён",
  "webhooks.view": "Открыть вебхук",
  "webhooks.settingsGeneral": "Общие",
  "webhooks.disabledReasonAuto":
    "Отключён автоматически после повторяющихся сбоев доставки.",
  "webhooks.settingsStatus": "Статус",
  "webhooks.settingsStatusHelp":
    "Пока вебхук отключён, он не отправляет уведомления.",
  "webhooks.settingsEvents": "События подписки",
  "webhooks.saveChanges": "Сохранить изменения",
  "webhooks.updateSuccess": "Вебхук обновлён",
  "webhooks.updateError": "Не удалось обновить вебхук",
  "webhooks.secretLabel": "Секрет подписи",
  "webhooks.secretHelp":
    "Токен для подписи и проверки тел запросов. Просматривать его могут только администраторы рабочего пространства.",
  "webhooks.secretShow": "Показать секрет",
  "webhooks.secretHide": "Скрыть секрет",
  "webhooks.secretLoadError": "Не удалось загрузить секрет подписи.",
  "webhooks.deleteSection": "Удалить вебхук",
  "webhooks.deleteTypeToConfirm": "Введите {command} ниже для подтверждения.",
  "webhooks.deleteCommandLabel": "Подтверждение",
};

export default ruWebhooks;

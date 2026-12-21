import type { TranslationEntry } from "@/i18n";

const ruMetrics: Record<string, TranslationEntry> = {
  "metrics.cpuCores": {
    message: "{value} ядер",
    description:
      "A CPU amount in cores (a limit or the latest usage); value is a decimal such as 0.100 (w4/566)",
  },
  "metrics.eventsTitle": {
    message: "Лента событий",
    description:
      "Metrics-page timeline of service events in the selected range",
  },
  "metrics.eventsFilterLabel": {
    message: "Фильтр событий",
    description: "Accessible label for the Metrics event category filter",
  },
  "metrics.eventsFilterAll": {
    message: "Все события",
    description: "All event categories",
  },
  "metrics.eventsLoading": {
    message: "Загрузка событий…",
    description: "Event timeline loading state",
  },
  "metrics.eventsError": {
    message: "Не удалось загрузить события.",
    description: "Event timeline error state",
  },
  "metrics.eventsEmptyTitle": {
    message: "Нет событий",
    description: "Event timeline empty-state title",
  },
  "metrics.eventsChanged": {
    message: "Сервис изменён",
    description: "Fallback event timeline label",
  },
  "metrics.eventMarkersLabel": {
    message: "События сервиса",
    description: "Accessible label for the event-marker strip above a chart",
  },
  "metrics.eventMarkerCluster_one": {
    message: "{count} событие",
    description:
      "Accessible label for a clustered chart event marker (count badge, singular)",
  },
  "metrics.eventMarkerCluster_few": {
    message: "{count} события",
    description:
      "Accessible label for a clustered chart event marker (count badge, plural)",
  },
  "metrics.eventMarkerCluster_many": {
    message: "{count} событий",
    description:
      "Accessible label for a clustered chart event marker (count badge, plural)",
  },
  "metrics.eventMarkerCluster_other": {
    message: "{count} события",
    description:
      "Accessible label for a clustered chart event marker (count badge, plural)",
  },
  "metrics.eventMarkerClusterHint_one": {
    message: "Нажмите, чтобы посмотреть {count} событие",
    description:
      "Footer line of a chart event cluster's hover tooltip on a page whose charts zoom: clicking the count badge zooms to the cluster's events (Render's wording, w37/m925)",
  },
  "metrics.eventMarkerClusterHint_few": {
    message: "Нажмите, чтобы посмотреть {count} события",
    description:
      "Footer line of a chart event cluster's hover tooltip on a page whose charts zoom: clicking the count badge zooms to the cluster's events (Render's wording, w37/m925)",
  },
  "metrics.eventMarkerClusterHint_many": {
    message: "Нажмите, чтобы посмотреть {count} событий",
    description:
      "Footer line of a chart event cluster's hover tooltip on a page whose charts zoom: clicking the count badge zooms to the cluster's events (Render's wording, w37/m925)",
  },
  "metrics.eventMarkerClusterHint_other": {
    message: "Нажмите, чтобы посмотреть {count} события",
    description:
      "Footer line of a chart event cluster's hover tooltip on a page whose charts zoom: clicking the count badge zooms to the cluster's events (Render's wording, w37/m925)",
  },
  "metrics.eventMarkerClusterZoom_one": {
    message: "Увеличить масштаб: {count} событие",
    description:
      "Accessible label for a chart event cluster's count badge that zooms the page's time range to the cluster's events (w37/m925)",
  },
  "metrics.eventMarkerClusterZoom_few": {
    message: "Увеличить масштаб: {count} события",
    description:
      "Accessible label for a chart event cluster's count badge that zooms the page's time range to the cluster's events (w37/m925)",
  },
  "metrics.eventMarkerClusterZoom_many": {
    message: "Увеличить масштаб: {count} событий",
    description:
      "Accessible label for a chart event cluster's count badge that zooms the page's time range to the cluster's events (w37/m925)",
  },
  "metrics.eventMarkerClusterZoom_other": {
    message: "Увеличить масштаб: {count} события",
    description:
      "Accessible label for a chart event cluster's count badge that zooms the page's time range to the cluster's events (w37/m925)",
  },
  "metrics.lineChartLabel_one": {
    message: "Линейный график с {count} точкой данных",
    description:
      "Accessible name of a metrics line chart; count is the number of distinct sample times (singular)",
  },
  "metrics.lineChartLabel_few": {
    message: "Линейный график с {count} точками данных",
    description:
      "Accessible name of a metrics line chart; count is the number of distinct sample times (plural)",
  },
  "metrics.lineChartLabel_many": {
    message: "Линейный график с {count} точками данных",
    description:
      "Accessible name of a metrics line chart; count is the number of distinct sample times (plural)",
  },
  "metrics.lineChartLabel_other": {
    message: "Линейный график с {count} точки данных",
    description:
      "Accessible name of a metrics line chart; count is the number of distinct sample times (plural)",
  },
  "metrics.chartClickToFilter": {
    message: "Нажмите, чтобы отфильтровать",
    description:
      "Tooltip hint for a request series that applies a filter when clicked",
  },
  "metrics.barChartLabel_one": {
    message: "Столбчатая диаграмма с {count} точкой данных",
    description:
      "Accessible name of a metrics bar chart; count is the number of time buckets (singular)",
  },
  "metrics.barChartLabel_few": {
    message: "Столбчатая диаграмма с {count} точками данных",
    description:
      "Accessible name of a metrics bar chart; count is the number of time buckets (plural)",
  },
  "metrics.barChartLabel_many": {
    message: "Столбчатая диаграмма с {count} точками данных",
    description:
      "Accessible name of a metrics bar chart; count is the number of time buckets (plural)",
  },
  "metrics.barChartLabel_other": {
    message: "Столбчатая диаграмма с {count} точки данных",
    description:
      "Accessible name of a metrics bar chart; count is the number of time buckets (plural)",
  },
  "metrics.barValueAt": {
    message: "{value} в {time}",
    description:
      "Accessible name of one focusable bar: its formatted value (e.g. 42 or 1.2K) and its local sample time",
  },
  "metrics.chartEmptyRange.30m": {
    message: "За последние 30 минут данные не собраны",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.1h": {
    message: "За последний час данные не собраны",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.4h": {
    message: "За последние 4 часа данные не собраны",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.12h": {
    message: "За последние 12 часов данные не собраны",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.24h": {
    message: "За последние 24 часа данные не собраны",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.2d": {
    message: "За последние 2 дня данные не собраны",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.7d": {
    message: "За последние 7 дней данные не собраны",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.14d": {
    message: "За последние 14 дней данные не собраны",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.30d": {
    message: "За последние 30 дней данные не собраны",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.custom": {
    message: "За период {range} данные не собраны",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.resetZoom": {
    message: "Сбросить масштаб",
    description:
      "Button on a Recent Metrics card while a drag zooms it: returns the card to its 48 hours (Render's wording, w37/005)",
  },
  "metrics.chartEmpty": {
    message: "Нет данных за период",
    description:
      "Default empty state of a metrics chart when the settled query returned no samples in the selected time range",
  },
  "metrics.eventMarkerHint": {
    message: "Нажмите, чтобы посмотреть подробности события",
    description:
      "Footer line of a single chart event badge's tooltip on a page whose badges select their event: a click opens the event in the event timeline (Render's wording, w37/006)",
  },
  "metrics.eventMarkerDeselectHint": {
    message: "Нажмите, чтобы снять выбор",
    description:
      "Footer line of the selected chart event badge's tooltip: a second click deselects the event (Render's wording, w37/006)",
  },
  "metrics.eventTimelineBack": {
    message: "Вернуться к обзору",
    description:
      "Accessible label of the event timeline's back button while it shows one event: returns to the list of events (Render's wording, w37/006)",
  },
  "metrics.eventTimelinePrevious": {
    message: "Предыдущее",
    description:
      "Event timeline button while it shows one event: shows the next older event (Render's wording, w37/006)",
  },
  "metrics.eventTimelineNext": {
    message: "Следующее",
    description:
      "Event timeline button while it shows one event: shows the next newer event (Render's wording, w37/006)",
  },
  "metrics.eventTimelineViewDeployLogs": {
    message: "Посмотреть логи деплоя",
    description:
      "Event timeline action on a deploy's event: opens the deploy's page with its logs in a new tab (Render's wording, w37/006)",
  },
  "metrics.eventDeployStarted": {
    message: "Деплой начался",
    description: "Chart event-marker label: a deploy began",
  },
  "metrics.eventDeployStartedFor": {
    message: "Деплой начался для {commit}",
    description:
      "Chart event-marker label, Render's `P`: a deploy began, with its short commit SHA or image digest (w37/033)",
  },
  "metrics.eventDeployLiveFor": {
    message: "Деплой запущен для {commit}",
    description:
      "Chart event-marker label, Render's `P`: a deploy went live, with its short commit SHA or image digest (w37/033)",
  },
  "metrics.eventDeployLive": {
    message: "Деплой запущен",
    description: "Chart event-marker label: a deploy went live (no commit id)",
  },
  "metrics.eventDeployFailedFor": {
    message: "Деплой завершился с ошибкой для {commit}",
    description:
      "Chart event-marker label, Render's `P`: a deploy failed, with its short commit SHA or image digest (w37/033)",
  },
  "metrics.eventDeployFailed": {
    message: "Деплой завершился с ошибкой",
    description: "Chart event-marker label: a deploy failed",
  },
  "metrics.eventDeployCanceledFor": {
    message: "Деплой отменён для {commit}",
    description:
      "Chart event-marker label, Render's `P`: a deploy was canceled, with its short commit SHA or image digest (w37/033)",
  },
  "metrics.eventDeployCanceled": {
    message: "Деплой отменён",
    description: "Chart event-marker label: a deploy was canceled",
  },
  "metrics.eventDeployEnded": {
    message: "Деплой завершён",
    description:
      "Chart event-marker label: a deploy finished with an unrecognized status",
  },
  "metrics.eventServerFailedFor": {
    message: "Сбой инстанса: {instance}",
    description:
      "Chart event-marker label, Render's `P`: an instance failed, naming its last five instance-id characters (w37/033)",
  },
  "metrics.eventCommitIgnoredFor": {
    message: "Деплой пропущен для {commit}",
    description:
      "Chart event-marker label, Render's `P`: a commit was ignored, with its short commit SHA (w37/033)",
  },
  "metrics.eventMaintenanceModeEnabled": {
    message: "Режим обслуживания включён",
    description:
      "Chart event-marker label and Events row title, Render's `P`: maintenance mode was turned on (w37/033, w3-routine/254)",
  },
  "metrics.eventMaintenanceModeDisabled": {
    message: "Режим обслуживания отключён",
    description:
      "Chart event-marker label and Events row title, Render's `P`: maintenance mode was turned off (w37/033, w3-routine/254)",
  },
  "metrics.eventInitialDeployHookSucceeded": {
    message: "Хук первого деплоя выполнен успешно",
    description:
      "Chart event-marker label, Render's `P`: the initial deploy hook succeeded (w37/033)",
  },
  "metrics.eventInitialDeployHookFailed": {
    message: "Сбой хука первого деплоя",
    description:
      "Chart event-marker label, Render's `P`: the initial deploy hook failed (w37/033)",
  },
  "metrics.eventInitialDeployHookCanceled": {
    message: "Хук первого деплоя отменён",
    description:
      "Chart event-marker label, Render's `P`: the initial deploy hook was canceled (w37/033)",
  },
  "metrics.eventBuildStarted": {
    message: "Сборка началась",
    description: "Chart event-marker label: an image build began",
  },
  "metrics.eventBuildEnded": {
    message: "Сборка завершена",
    description: "Chart event-marker label: an image build finished",
  },
  "metrics.eventPreDeployStarted": {
    message: "Pre-deploy начался",
    description: "Chart event-marker label: the pre-deploy command began",
  },
  "metrics.eventPreDeployEnded": {
    message: "Pre-deploy завершён",
    description: "Chart event-marker label: the pre-deploy command finished",
  },
  "metrics.eventJobRunEnded": {
    message: "Задание завершено",
    description: "Chart event-marker label: a one-off job finished",
  },
  "metrics.eventBranchDeleted": {
    message: "Ветка удалена",
    description: "Chart event-marker label: the tracked Git branch was deleted",
  },
  "metrics.eventServerRestarted": {
    message: "Сервер перезапущен",
    description: "Chart event-marker label: the service was restarted",
  },
  "metrics.eventSuspendedByYou": {
    message: "Приостановлен вами",
    description:
      "Chart event-marker label, Render's: the viewer suspended the service or database (w37/m1013, w37/032)",
  },
  "metrics.eventSuspendedByTeamMember": {
    message: "Приостановлен участником команды",
    description:
      "Chart event-marker label, Render's: another member suspended the service or database (w37/m1013, w37/032)",
  },
  "metrics.eventSuspendedByPlatform": {
    message: "Приостановлен bex",
    description:
      'Chart event-marker label: the platform suspended the service or database (Render\'s "Suspended by Render", w37/m1013, w37/032)',
  },
  "metrics.eventResumedByYou": {
    message: "Возобновлён вами",
    description:
      "Chart event-marker label, Render's: the viewer resumed the service or database (w37/m1013, w37/032)",
  },
  "metrics.eventResumedByTeamMember": {
    message: "Возобновлён участником команды",
    description:
      "Chart event-marker label, Render's: another member resumed the service or database (w37/m1013, w37/032)",
  },
  "metrics.eventResumedByPlatform": {
    message: "Возобновлён bex",
    description:
      'Chart event-marker label: the platform lifted its suspension of the service or database (Render\'s "Resumed by Render", w37/m1013, w37/032)',
  },
  "metrics.eventManuallyScaledInstances": {
    message: "Инстансы масштабированы вручную",
    description:
      "Chart event-marker label, Render's `P`: manual scaling changed the instance count (w37/033)",
  },
  "metrics.eventAutoscalingStarted": {
    message: "Автомасштабирование началось",
    description:
      "Chart event-marker label: autoscaling began (no instance counts)",
  },
  "metrics.eventAutoscalingStartingUp": {
    message: "Автомасштабирование начинает увеличение",
    description:
      "Chart event-marker label, Render's `P`: autoscaler began scaling up (w37/033)",
  },
  "metrics.eventAutoscalingStartingDown": {
    message: "Автомасштабирование начинает уменьшение",
    description:
      "Chart event-marker label, Render's `P`: autoscaler began scaling down (w37/033)",
  },
  "metrics.eventAutoscalingEnded": {
    message: "Автомасштабирование завершено",
    description:
      "Chart event-marker label: autoscaling finished (no instance counts)",
  },
  "metrics.eventAutoscalingScaledUp": {
    message: "Автомасштабирование увеличило число инстансов",
    description:
      "Chart event-marker label, Render's `P`: autoscaler finished scaling up (w37/033)",
  },
  "metrics.eventAutoscalingScaledDown": {
    message: "Автомасштабирование уменьшило число инстансов",
    description:
      "Chart event-marker label, Render's `P`: autoscaler finished scaling down (w37/033)",
  },
  "metrics.eventAutoscalingChanged": {
    message: "Конфигурация автомасштабирования изменена",
    description: "Chart event-marker label: autoscaling settings changed",
  },
  "metrics.eventAutoscalingDisabled": {
    message: "Автомасштабирование отключено",
    description:
      "Chart event-marker label, Render's `P`: autoscaling was turned off (w37/033)",
  },
  "metrics.eventPlanChanged": {
    message: "Тип инстанса изменён",
    description: "Chart event-marker label: the service's plan changed",
  },
  "metrics.databaseEventMarkersLabel": {
    message: "События базы данных",
    description:
      "Accessible label for the event-marker strip above a Postgres's chart (w37/m969)",
  },
  "metrics.eventDatabaseCreated": {
    message: "База данных создана",
    description:
      "Postgres chart event-marker label, Render's: the database was created (w37/m969)",
  },
  "metrics.eventDatabaseAvailable": {
    message: "База данных доступна",
    description:
      "Postgres chart event-marker label, Render's: the database became available (w37/m969)",
  },
  "metrics.eventDatabaseUnavailable": {
    message: "База данных недоступна",
    description:
      "Postgres chart event-marker label, Render's: the database became unavailable (w37/m969)",
  },
  "metrics.eventDatabaseUnavailableOom": {
    message: "База данных недоступна (OOM)",
    description:
      "Postgres chart event-marker label, Render's: the database became unavailable because it ran out of memory (w37/m969)",
  },
  "metrics.eventDatabaseRestarted": {
    message: "База данных перезапущена",
    description:
      "Postgres chart event-marker label, Render's: the database was restarted (w37/m969)",
  },
  "metrics.eventDatabaseBackupStarted": {
    message: "Резервное копирование начато",
    description:
      "Postgres chart event-marker label, Render's: a backup (export) started (w37/m969)",
  },
  "metrics.eventDatabaseBackupCompleted": {
    message: "Резервное копирование завершено",
    description:
      "Postgres chart event-marker label, Render's: a backup (export) completed (w37/m969)",
  },
  "metrics.eventDatabaseBackupFailed": {
    message: "Резервное копирование не удалось",
    description:
      "Postgres chart event-marker label, Render's: a backup (export) failed (w37/m969)",
  },
  "metrics.eventDatabaseRestored": {
    message: "База данных восстановлена",
    description:
      "Postgres chart event-marker label, Render's: a restore into the database succeeded (w37/m969)",
  },
  "metrics.eventDatabaseRestoreFailed": {
    message: "Восстановление базы данных не удалось",
    description:
      "Postgres chart event-marker label, Render's: a restore into the database failed (w37/m969)",
  },
  "metrics.eventDatabaseWalArchiveFailed": {
    message: "Архивирование WAL базы данных не удалось",
    description:
      "Postgres chart event-marker label, Render's: WAL stopped reaching the archive (w37/m969)",
  },
  "metrics.eventDatabasePitrCheckpointStarted": {
    message: "Контрольная точка PITR начата",
    description:
      "Postgres chart event-marker label, Render's: a point-in-time-recovery checkpoint (base backup) started (w37/m969)",
  },
  "metrics.eventDatabasePitrCheckpointCompleted": {
    message: "Контрольная точка PITR завершена",
    description:
      "Postgres chart event-marker label, Render's: a point-in-time-recovery checkpoint completed (w37/m969)",
  },
  "metrics.eventDatabasePitrCheckpointFailed": {
    message: "Контрольная точка PITR не удалась",
    description:
      "Postgres chart event-marker label, Render's: a point-in-time-recovery checkpoint failed (w37/m969)",
  },
  "metrics.eventDatabaseUpgradeStarted": {
    message: "Обновление базы данных начато",
    description:
      "Postgres chart event-marker label, Render's: a major-version upgrade started (w37/m969)",
  },
  "metrics.eventDatabaseUpgradeSucceeded": {
    message: "Обновление базы данных выполнено",
    description:
      "Postgres chart event-marker label, Render's: a major-version upgrade succeeded (w37/m969)",
  },
  "metrics.eventDatabaseUpgradeFailed": {
    message: "Обновление базы данных не удалось",
    description:
      "Postgres chart event-marker label, Render's: a major-version upgrade failed (w37/m969)",
  },
  "metrics.eventDatabaseHaStatusChanged": {
    message: "Статус HA изменён",
    description:
      "Postgres chart event-marker label, Render's: high availability was turned on or off (w37/m969)",
  },
  "metrics.eventDatabaseFailoverStarted": {
    message: "Переключение HA начато",
    description:
      "Postgres chart event-marker label, Render's: an HA failover started, no new primary yet (w37/m969)",
  },
  "metrics.eventDatabaseFailoverCompleted": {
    message: "Переключение HA завершено",
    description:
      "Postgres chart event-marker label, Render's: an HA failover completed, a standby became the primary (w37/m969)",
  },
  "metrics.eventDatabaseReadReplicasChanged": {
    message: "Реплики для чтения изменены",
    description:
      "Postgres chart event-marker label, Render's: the read replicas were changed (w37/m969)",
  },
  "metrics.eventDatabaseReadReplicaStale": {
    message: "Реплика для чтения базы данных отстала",
    description:
      "Postgres chart event-marker label, Render's: a read replica stopped syncing with its primary (w37/m969)",
  },
  "metrics.eventDatabasePlanChanged": {
    message: "План базы данных изменён",
    description:
      "Postgres chart event-marker label, Render's: the database's plan changed (w37/m969)",
  },
  "metrics.eventDatabaseDiskSizeChanged": {
    message: "Размер диска изменён",
    description:
      "Postgres chart event-marker label, Render's: the database's disk was resized (w37/m969)",
  },
  "metrics.eventDatabaseDiskAutoscalingEnabled": {
    message: "Автомасштабирование диска базы данных включено",
    description:
      "Postgres chart event-marker label, Render's: disk autoscaling was turned on (w37/m969)",
  },
  "metrics.eventDatabaseDiskAutoscalingDisabled": {
    message: "Автомасштабирование диска базы данных отключено",
    description:
      "Postgres chart event-marker label, Render's: disk autoscaling was turned off (w37/m969)",
  },
  "metrics.eventDatabaseDiskAutoscalingChanged": {
    message: "Автомасштабирование диска изменено",
    description:
      "Postgres chart event-marker label, Render's events-picker name: disk autoscaling was turned on or off, an event that did not record which (w37/m969)",
  },
  "metrics.eventDatabaseConnectionPoolEnabled": {
    message: "Пул соединений базы данных включён",
    description:
      "Postgres chart event-marker label, Render's: the connection pool was turned on (w37/m969)",
  },
  "metrics.eventDatabaseConnectionPoolDisabled": {
    message: "Пул соединений базы данных отключён",
    description:
      "Postgres chart event-marker label, Render's: the connection pool was turned off (w37/m969)",
  },
  "metrics.eventDatabaseConnectionPoolToggled": {
    message: "Пул соединений переключён",
    description:
      "Postgres chart event-marker label, Render's events-picker name: the connection pool was turned on or off, an event that did not record which (w37/m969)",
  },
  "metrics.eventDatabaseCredentialsCreated": {
    message: "Учётные данные базы данных созданы",
    description:
      "Postgres chart event-marker label, Render's: database credentials were created (w37/m969)",
  },
  "metrics.eventDatabaseCredentialsDeleted": {
    message: "Учётные данные базы данных удалены",
    description:
      "Postgres chart event-marker label, Render's: database credentials were deleted (w37/m969)",
  },
  "metrics.eventDatabaseChanged": {
    message: "База данных изменена",
    description:
      "Postgres chart event-marker fallback label for an event without a type (w37/m969)",
  },
  "metrics.networkTitle": {
    message: "Сетевые метрики",
    description: "Network metrics card title",
  },
  "metrics.networkDescription": {
    message: "Суммарно по всем инстансам",
    description: "Network metrics card description",
  },
  "metrics.totalRequests": {
    message: "Всего запросов",
    description: "Network metrics chart section title",
  },
  "metrics.totalRequestsSeries": {
    message: "Всего запросов",
    description:
      "Name of an ungrouped Total Requests series in its tooltip and in the legend under its bars, as Render names it (w2/100)",
  },
  "metrics.responseTimes": {
    message: "Время ответа",
    description: "Network metrics chart section title",
  },
  "metrics.percentile": {
    message: "Перцентиль",
    description: "Response Times section control label",
  },
  "metrics.percentileAll": {
    message: "Все",
    description:
      "Percentile dropdown option that overlays p50/p75/p90/p99 on one chart",
  },
  "metrics.requestsCount_one": {
    message: "{formatted} запрос",
    description:
      "Aggregate request count beside the Total Requests section title (singular; {formatted} is the locale-formatted count)",
  },
  "metrics.requestsCount_few": {
    message: "{formatted} запроса",
    description:
      "Aggregate request count beside the Total Requests section title (plural; {formatted} is the locale-formatted count)",
  },
  "metrics.requestsCount_many": {
    message: "{formatted} запросов",
    description:
      "Aggregate request count beside the Total Requests section title (plural; {formatted} is the locale-formatted count)",
  },
  "metrics.requestsCount_other": {
    message: "{formatted} запроса",
    description:
      "Aggregate request count beside the Total Requests section title (plural; {formatted} is the locale-formatted count)",
  },
  "metrics.bandwidthResolution": {
    message: "На этом графике отображается одна точка данных в час.",
    description: "Resolution note below the Outbound Bandwidth chart",
  },
  "metrics.outboundBandwidth": {
    message: "Исходящий трафик",
    description: "Network metrics chart section title",
  },
  "metrics.trafficSourceHttp": {
    message: "HTTP-ответы",
    description:
      "Outbound Bandwidth line and Usage this month row for HTTP responses to visitors, Render's traffic type http (w6/m868)",
  },
  "metrics.trafficSourceWebsocket": {
    message: "Ответы WebSocket",
    description:
      "Outbound Bandwidth line for WebSocket responses, Render's traffic type websocket (w6/m868)",
  },
  "metrics.trafficSourceNat": {
    message: "Инициировано сервисом",
    description:
      "Outbound Bandwidth line and Usage this month row for traffic the service starts itself to the internet (and all of a Postgres's or Key Value's), Render's traffic type nat (w6/m868)",
  },
  "metrics.trafficSourcePrivateLink": {
    message: "Инициировано сервисом (Private Link)",
    description:
      "Usage this month row for traffic over a private link, Render's traffic type privatelink; bex has none, so it reads 0 (w6/m868)",
  },
  "metrics.usageThisMonth": {
    message: "Использовано в этом месяце",
    description:
      "Title of the box under the Outbound Bandwidth chart; the month's total sits beside it and each traffic type's figure under it (w6/m868)",
  },
  "metrics.usageWebsocket": {
    message: "Ответы Websocket",
    description:
      "Usage this month row for WebSocket responses; Render spells it Websocket here and WebSocket on the chart (w6/m868)",
  },
  "metrics.monthToDateBandwidthError": {
    message:
      "Не удалось загрузить трафик за этот месяц — попробуйте обновить страницу",
    description:
      "Month-to-date bandwidth footer when the query failed with no value — distinct from a known zero and from the chart's bandwidthError (w4/090)",
  },
  "metrics.bandwidthDegraded": {
    message: "Неполные данные",
    description:
      "Badge on the Outbound Bandwidth chart when an egress source's health check failed inside the window (w1/m50)",
  },
  "metrics.bandwidthDegradedDetail": {
    message:
      "Источник исходящего трафика {sources} был недоступен в части этого периода — трафик мог быть занижен.",
    description:
      "Tooltip expanding the Partial data badge; {sources} is the comma-joined raw source tokens (http/websocket/direct)",
  },
  "metrics.bandwidthError": {
    message: "Не удалось загрузить трафик — попробуйте обновить страницу",
    description:
      "Bandwidth chart body when the query itself failed (network/server error, not an empty window)",
  },
  "metrics.sourceNotConfigured": {
    message: "Источник метрик не настроен",
    description: "Shown when bex-api reports no metrics backend is wired up",
  },
  "metrics.chartError": {
    message: "Не удалось загрузить эту метрику",
    description:
      "Shown when a metrics query fails with a real error (not a 503/no-data) — distinct from the empty 'No data in range' state (w9/m86)",
  },
  "metrics.chartThrottled": {
    message: "Обновляем данные — трафик был ненадолго ограничен",
    description:
      "Cold-load state when a metrics read was shed (RATE_LIMITED / AUTH_OVERLOADED) with no cached series — transient, not 'metrics unavailable' (w4/m100)",
  },
  "metrics.chartStaleThrottled": {
    message:
      "Показаны кешированные данные — обновление после краткого ограничения",
    description:
      "Warm-cache banner when a metrics refetch was throttled; cached series remain visible but must not read as current (w4/m100)",
  },
  "metrics.applicationTitle": {
    message: "Метрики приложения",
    description: "Application metrics card title",
  },
  "metrics.freeUpgradeNotice": {
    message:
      "Перейдите на любой платный тариф вычислений, чтобы видеть {link}, например использование памяти и CPU.",
    description:
      "Banner on a Free service's greyed Application Metrics card (Render's words, w4/m728); {link} is a link whose text is metrics.freeUpgradeNoticeLink, to bex's metrics docs",
  },
  "metrics.freeUpgradeNoticeLink": {
    message: "метрики приложения",
    description:
      "Link text inside metrics.freeUpgradeNotice, opening bex's metrics docs (Render's words, w4/m728)",
  },
  "metrics.freeUpgradeAction": {
    message: "Повысить тариф",
    description:
      "Button on a Free service's Application Metrics banner that opens its Compute page (Render's words, w4/m728)",
  },
  "metrics.streamPrompt": {
    message: "Хотите передавать метрики в другой инструмент наблюдаемости?",
    description:
      "Metrics pages of services, cron jobs, Postgres and Key Value (w6/m1100, Render's words): the dismissible banner above the charts and the centred line under them",
  },
  "metrics.streamPromptAction": {
    message: "Перейти к интеграциям",
    description:
      "Metrics pages (w6/m1100, Render's words): link after metrics.streamPrompt to the Observability page's Metrics Stream section (Render's Integrations)",
  },
  "metrics.streamPromptDismiss": {
    message: "Закрыть",
    description:
      "Metrics pages (w6/m1100): accessible label of the button that hides the metrics.streamPrompt banner on every Metrics page in this browser",
  },
  "metrics.freeUpgradeBadge": {
    message: "Платный",
    description:
      "Badge on a Free service's Application Metrics banner: the metrics need a paid compute plan (Render's PAID badge, w4/m728)",
  },
  "metrics.freeKeyValueNoDisk": {
    message: "Бесплатные инстансы Key Value не сохраняют данные на диск",
    description:
      "Empty-chart message in place of Disk Activity for an in-memory Free Key Value instance (Render's words, w5/m855)",
  },
  "metrics.freeKeyValueDiskUpgradeNotice": {
    message:
      "Перейдите на платный тариф вычислений, чтобы разблокировать эту функцию.",
    description:
      "Paywall footer message beneath an in-memory Free Key Value's Disk Activity section, beside the Paid badge and Upgrade button (Render's words, w5/m855)",
  },
  "metrics.limitLink": {
    message: "Лимит",
    description:
      "Link to the Compute page on the Memory/CPU chart headers, followed by the limit value when configured",
  },
  "metrics.manageScaling": {
    message: "Управление масштабированием",
    description:
      "Link to the Compute page's Manual Scaling section on the Total Instances chart header",
  },
  "metrics.noLimitConfigured": {
    message: "Лимит не задан — процент не определён",
    description:
      "Shown instead of a percentage chart when the App's pods declare no resource limit",
  },
  "metrics.limitsVary": {
    message: "Лимиты различаются",
    description:
      "Memory/CPU chart header annotation when the selected replicas declare different limits — each replica is percentized against its own limit, so no single limit value applies",
  },
  "metrics.percentageUnavailable": {
    message: "Проценты недоступны — для этого периода нет надёжного лимита",
    description:
      "Shown instead of a percentage chart when usage samples exist but every denominator was missing, zero, or otherwise untrustworthy (deleted pods, predated limit history, a mid-window rollout gap) — distinct from no usage samples or a source failure",
  },
  "metrics.targetLabel": {
    message: "Цель {value}",
    description:
      "Autoscale-target annotation on the Memory/CPU chart headers (percentage mode only), e.g. 'Target 70%'",
  },
  "metrics.diskTitle": {
    message: "Диск",
    description: "Datastore metrics panel: disk usage chart section title",
  },
  "metrics.diskCapacityLabel": {
    message: "Объём {value}",
    description:
      "Disk usage chart header annotation showing the datastore's billed/provisioned disk size",
  },
  "metrics.connectionsTitle": {
    message: "Активные подключения",
    description:
      "Datastore metrics panel: active-connections chart section title (Postgres client connections; Key Value connected clients), as Render titles both",
  },
  "metrics.memoryTitle": {
    message: "Память",
    description:
      "Datastore metrics panel: memory chart section title (Postgres container memory; Key Value used memory)",
  },
  "metrics.datastoreCpuTitle": {
    message: "CPU",
    description: "Datastore metrics panel: CPU usage chart section title",
  },
  "metrics.datastoreLimitLabel": {
    message: "Лимит {value}",
    description:
      "Datastore CPU/memory/connections chart header annotation showing the instance's configured limit (a Key Value's connection limit is its plan's)",
  },
  "metrics.replicationReplayLine": {
    message: "{replica}: задержка воспроизведения",
    description: "Replica replay lag tooltip",
  },
  "metrics.replicationApplyLine": {
    message: "{replica}: задержка применения",
    description: "Replica apply lag tooltip",
  },
  "metrics.replicationLagApplyHint": {
    message:
      "Задержка применения может указывать на то, что запросы на реплике замедляют репликацию.",
    description: "Replication Lag chart explanation",
  },
  "metrics.replicationSlotLagTitle": {
    message: "Отставание слотов репликации",
    description: "Title of the Postgres replication slot lag chart",
  },
  "metrics.replicationSlotLagDescription": {
    message:
      "Байты WAL, которые клиенты логической репликации ещё не подтвердили. Постоянный рост может означать остановку или отключение клиента.",
    description: "Explains lag for logical replication slots",
  },
  "metrics.replicationSlotRetainedWalTitle": {
    message: "WAL, удерживаемый слотами репликации",
    description: "Title of the Postgres replication slot retained WAL chart",
  },
  "metrics.replicationSlotRetainedWalDescription": {
    message:
      "Байты WAL, которые хранятся на диске для каждого слота логической репликации. При превышении лимита WAL слот может стать недействительным.",
    description: "Explains retained WAL for logical replication slots",
  },
  "metrics.noLogicalReplicationSlots": {
    message: "Нет слотов логической репликации.",
    description: "Empty state on the logical replication slot charts",
  },
  "metrics.transactionExhaustionTitle": {
    message: "Исчерпание идентификаторов транзакций",
    description: "Title of the Postgres transaction exhaustion chart",
  },
  "metrics.transactionExhaustionDescription": {
    message:
      "Приближение к переполнению идентификаторов транзакций. Postgres замораживает старые строки для повторного использования ID. По умолчанию принудительный VACUUM запускается при 10%, а запись прекращается при 100%.",
    description: "Explains the exhaustion percentage and its effect on writes",
  },
  "metrics.forcedVacuum": {
    message: "Принудительный VACUUM",
    description: "Name of the forced vacuum threshold series",
  },
  "metrics.forcedVacuumValue": {
    message: "Принудительный VACUUM {value}",
    description: "Exhaustion chart subtitle, with a localized percentage",
  },
  "metrics.databaseSizeTitle": {
    message: "Размер базы данных",
    description: "Title of the Postgres database size chart",
  },
  "metrics.databaseIndexesLine": {
    message: "Индексы {database}",
    description: "Tooltip label for a database's index-size series",
  },
  "metrics.databaseChartPicker": {
    message: "Графики",
    description: "Button to pick the visible Postgres metrics charts",
  },
  "metrics.databaseChartSearch": {
    message: "Поиск графиков",
    description: "Search field in the Postgres chart picker",
  },
  "metrics.databaseChartSearchEmpty": {
    message: "Подходящих графиков нет.",
    description: "Shown when no chart matches the search",
  },
  "metrics.replicationLagTitle": {
    message: "Задержка репликации",
    description:
      "Datastore metrics panel: Postgres replication-lag chart section title",
  },
  "metrics.diskActivityTitle": {
    message: "Активность диска",
    description:
      "Datastore metrics panel: Render's Disk Activity chart title — bytes read from and written to the data volume per bucket (Postgres, Key Value, a service's disk; w7/m430)",
  },
  "metrics.diskOperationsTitle": {
    message: "Операции с диском",
    description:
      "Datastore metrics panel: Render's Disk Operations chart title — read and write operations on the data volume per bucket (Postgres, a service's disk; w7/m430)",
  },
  "metrics.networkActivityTitle": {
    message: "Сетевая активность",
    description:
      "Datastore metrics panel: Render's Network Activity chart title — bytes a Postgres read from and wrote to the network per bucket (w7/m430)",
  },
  "metrics.transactionVolumeTitle": {
    message: "Объём транзакций",
    description:
      "Datastore metrics panel: Render's Transaction Volume chart title — transactions a Postgres executed per bucket (w7/m430)",
  },
  "metrics.lockDelayedQueriesTitle": {
    message: "Запросы, задержанные блокировками",
    description:
      "Datastore metrics panel: Render's Lock-Delayed Queries chart title — completed queries that waited a second or more on a lock (w7/m430)",
  },
  "metrics.queriesDelayedSeries": {
    message: "Задержанные запросы",
    description:
      "Name of the Lock-Delayed Queries series (queries a lock delayed) in its tooltip and in the legend under its bars, as Render names it (w2/100)",
  },
  "metrics.totalTimeDelayedSeries": {
    message: "Общее время задержки (с)",
    description:
      "Name of the Lock-Delayed Queries series that adds up the seconds the delayed queries waited on a lock, in its tooltip and in the legend under its bars, as Render names it; (s) is the unit, seconds (w2/104)",
  },
  "metrics.legendShowMore": {
    message: "Показать ещё {count}",
    description:
      "Link after the 25th entry of a bar chart's legend, as Render's: shows the rest; count is how many are hidden (w2/103)",
  },
  "metrics.legendShowLess": {
    message: "Показать меньше",
    description:
      "Link at the end of an opened bar chart legend of more than 25 entries, as Render's: hides all but the first 25 again (w2/103)",
  },
  "metrics.readThroughput": {
    message: "Пропускная способность чтения",
    description:
      "Name of the read series of Disk Activity and Network Activity (bytes read or received), as Render names it (w2/103)",
  },
  "metrics.writeThroughput": {
    message: "Пропускная способность записи",
    description:
      "Name of the write series of Disk Activity and Network Activity (bytes written or sent), as Render names it (w2/103)",
  },
  "metrics.readOperations": {
    message: "Операции чтения",
    description:
      "Name of the read series of Disk Operations in its tooltip and legend, as Render names it (w2/103)",
  },
  "metrics.writeOperations": {
    message: "Операции записи",
    description:
      "Name of the write series of Disk Operations in its tooltip and legend, as Render names it (w2/103)",
  },
  "metrics.seriesInstanceLine": {
    message: "{instance} · {line}",
    description:
      "Name of a datastore chart's line when it has several instances: the instance id, then the line's name such as Working set or Read throughput (w6/m871, w2/103)",
  },
  "metrics.memoryWorkingSet": {
    message: "Рабочий набор",
    description:
      "Datastore Memory chart: Render's name for the working-set line (w6/m871)",
  },
  "metrics.memoryRss": {
    message: "Резидентная память (RSS)",
    description:
      "Datastore Memory chart: Render's name for the resident-set line (w6/m871)",
  },
  "metrics.memoryPageCache": {
    message: "Страничный кэш",
    description:
      "Datastore Memory chart: Render's name for the page-cache line (w6/m871)",
  },
  "metrics.replicaSelectLabel": {
    message: "Основная база или реплика чтения",
    description:
      "Datastore Metrics toolbar: accessible label of the select choosing the Postgres or one of its read replicas (w6/m871)",
  },
  "metrics.replicaPrimary": {
    message: "Основная база",
    description:
      "Datastore Metrics toolbar: the select's option reading the Postgres itself, not a read replica (w6/m871)",
  },
  "metrics.replicaOption": {
    message: "Реплика чтения {name}",
    description:
      "Datastore Metrics toolbar: the select's option reading one read replica's metrics; name is the replica's name (w6/m871)",
  },
  "metrics.lockDelayedStoreUnavailable": {
    message: "Запросы, задержанные блокировками, требуют хранилища логов",
    description:
      "Shown instead of the Lock-Delayed Queries chart on a deployment with no durable log store (503): the count comes from Postgres log lines",
  },
  "metrics.datastoreMetricsTitle": {
    message: "Метрики",
    description: "Database/Key Value detail page metrics panel card title",
  },
  "metrics.datastoreMetricsDescription": {
    message: "Текущее использование ресурсов этим инстансом",
    description:
      "Database/Key Value detail page metrics panel card description",
  },
  "metrics.statusCode": {
    message: "Код статуса",
    description: "Toolbar filter label for HTTP status code",
  },
  "metrics.statusCodeAll": {
    message: "Все",
    description: "Status-code filter option meaning no filtering",
  },
  "metrics.host": {
    message: "Хост",
    description: "Network-card filter label for the request Host",
  },
  "metrics.hostAll": {
    message: "Все",
    description: "Host filter option meaning no filtering",
  },
  "metrics.path": {
    message: "Путь",
    description: "Network-card filter label for the request Path",
  },
  "metrics.statusCodeSearch": {
    message: "Поиск кодов состояния",
    description: "Placeholder of the Status Code filter's search box (w6/m870)",
  },
  "metrics.statusCodeMostCommon": {
    message: "Самые частые",
    description:
      "Caption over the Status Code filter's options, Render's (w6/m870)",
  },
  "metrics.hostSearch": {
    message: "Поиск хостов",
    description: "Placeholder of the Host filter's search box (w6/m870)",
  },
  "metrics.pathAll": {
    message: "Все",
    description: "Path filter button value while no path is picked (w6/m870)",
  },
  "metrics.pathNoRecent": {
    message: "Нет недавних запросов",
    description:
      "What the Path filter's menu says with no recent or suggested path to list (w6/m870)",
  },
  "metrics.filterNoResults": {
    message: "Нет результатов",
    description:
      "A Network-card filter menu with nothing matching its search box (w6/m870)",
  },
  "metrics.filtersReset": {
    message: "Сбросить",
    description:
      "Button clearing the Status Code, Host and Path filters at once (w6/m870)",
  },
  "metrics.emptyNewServiceTitle": {
    message: "Нет активности",
    description:
      "A service Metrics chart with no data when the service was created under 30 minutes ago, Render's (w6/m870)",
  },
  "metrics.emptyNewServiceBody": {
    message: "Здесь появится новая активность, соответствующая вашим фильтрам.",
    description: "Line under metrics.emptyNewServiceTitle (w6/m870)",
  },
  "metrics.emptySuspended": {
    message: "Метрики недоступны для приостановленных сервисов",
    description:
      "A service Metrics chart with no data while the service is manually suspended, Render's (w6/m870)",
  },
  "metrics.hostPathStoreUnavailable": {
    message:
      "Фильтры по хосту и пути и разбивка по хостам требуют хранилища логов",
    description:
      "Per-section state when a host/path-filtered or host-grouped request metric hits a deployment with no durable log store (503) — served from the request-log store (Loki), unavailable here",
  },
  "metrics.groupBy": {
    message: "Группировать по",
    description: "Total Requests chart control label",
  },
  "metrics.groupByAllRequests": {
    message: "Все запросы",
    description: "Group-by option: one aggregate series",
  },
  "metrics.groupByStatus": {
    message: "Код статуса",
    description: "Group-by option: one series per HTTP status code",
  },
  "metrics.groupByMethod": {
    message: "Метод",
    description: "Group-by option: one series per HTTP method",
  },
  "metrics.groupByHost": {
    message: "Хост",
    description: "Group-by option: one series per request host",
  },
  "metrics.memory": {
    message: "Память",
    description: "Application metrics stat tile label",
  },
  "metrics.cpu": {
    message: "CPU",
    description: "Application metrics stat tile label",
  },
  "metrics.totalInstances": {
    message: "Всего инстансов",
    description: "Application metrics stat tile label",
  },
  "metrics.filterPercentage": {
    message: "Проценты",
    description: "Metrics filter tab: show values as a percentage",
  },
  "metrics.filterTotal": {
    message: "Всего",
    description: "Metrics filter tab: show values as an absolute total",
  },
  "metrics.instanceFilter": {
    message: "Инстансы",
    description: "Application metrics instance multi-select label",
  },
  "metrics.instanceFilterAll": {
    message: "Все",
    description:
      "Instances filter trigger's value when no instance is picked (every instance is shown)",
  },
  "metrics.instanceShowAll": {
    message: "Показать все",
    description:
      "Explicit action that clears the retained instance selection back to all instances (w5/m91)",
  },
  "metrics.instanceUnavailableSuffix": {
    message: " (недоступен)",
    description:
      "Suffix appended to a retained instance option that is no longer in the window or discovery (w5/m91)",
  },
  "metrics.instancesUnavailable_one": {
    message: "{count} выбранный инстанс недоступен в этом периоде",
    description:
      "Note when one retained instance selection has no samples in the window (singular; w5/m91)",
  },
  "metrics.instancesUnavailable_few": {
    message: "{count} выбранных инстанса недоступны в этом периоде",
    description:
      "Note when retained instance selections have no samples in the window (plural; w5/m91)",
  },
  "metrics.instancesUnavailable_many": {
    message: "{count} выбранных инстансов недоступны в этом периоде",
    description:
      "Note when retained instance selections have no samples in the window (plural; w5/m91)",
  },
  "metrics.instancesUnavailable_other": {
    message: "{count} выбранных инстанса недоступны в этом периоде",
    description:
      "Note when retained instance selections have no samples in the window (plural; w5/m91)",
  },
  "metrics.noDataForSelection": {
    message: "Нет данных по выбранным инстансам за этот период",
    description:
      "Empty-result copy when an explicit instance filter yields no samples — distinct from query errors (w5/m91)",
  },
  "metrics.aggregateFilter": {
    message: "Агрегация",
    description: "Application metrics replica aggregation control",
  },
  "metrics.aggregateRaw": {
    message: "Без агрегации",
    description: "Show one series per selected instance",
  },
  "metrics.aggregateMin": {
    message: "Мин.",
    description: "Minimum across selected replicas at each timestamp",
  },
  "metrics.aggregateMax": {
    message: "Макс.",
    description: "Maximum across selected replicas at each timestamp",
  },
  "metrics.aggregateAvg": {
    message: "Сред.",
    description: "Average across selected replicas at each timestamp",
  },
  "metrics.rangeLast30Minutes": {
    message: "Последние 30 минут",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLastHour": {
    message: "Последний час",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast4Hours": {
    message: "Последние 4 часа",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast12Hours": {
    message: "Последние 12 часов",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast24Hours": {
    message: "Последние 24 часа",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast2Days": {
    message: "Последние 2 дня",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast7Days": {
    message: "Последние 7 дней",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast14Days": {
    message: "Последние 14 дней",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast30Days": {
    message: "Последние 30 дней",
    description:
      "Metrics time-range filter option (w5/m56; Render plan-gates it)",
  },
  "metrics.rangeCustom": {
    message: "Свой период…",
    description: "Time-range dropdown option that opens the start/end picker",
  },
  "metrics.rangeCustomEdit": {
    message: "Изменить свой период",
    description:
      "Button beside the time-range dropdown that reopens the picker for the active custom range",
  },
  "metrics.rangeCustomTitle": {
    message: "Свой период",
    description: "Custom time-range picker dialog title",
  },
  "metrics.rangeCustomDescription": {
    message:
      "Укажите начало и конец периода. Периоды длиннее 30 дней недоступны.",
    description: "Custom time-range picker dialog description",
  },
  "metrics.rangeCustomStart": {
    message: "Начало",
    description: "Custom range start datetime field label",
  },
  "metrics.rangeCustomEnd": {
    message: "Конец",
    description: "Custom range end datetime field label",
  },
  "metrics.rangeCustomApply": {
    message: "Применить",
    description: "Custom range apply button",
  },
  "metrics.rangeCustomCancel": {
    message: "Отменить",
    description: "Custom range cancel button",
  },
  "metrics.openInLogs": {
    message: "Открыть в логах",
    description:
      "Metrics pages (w4/818, Render's words): link in the Custom time range dialog of a service's, Postgres's or Key Value's Metrics, opening its Logs page on the same window in a new tab",
  },
  "metrics.rangeCustomErrorOrder": {
    message: "Конец должен быть позже начала.",
    description: "Custom range validation: end not after start",
  },
  "metrics.rangeCustomErrorTooLong": {
    message: "Выберите период не длиннее 30 дней.",
    description: "Custom range validation: window exceeds the max query window",
  },
  "metrics.rangeCustomErrorTooEarly": {
    message: "Диапазон должен начинаться не раньше {date}.",
    description:
      "Custom range validation: the start is before the oldest instant the range may reach (e.g. a log plan's retention)",
  },
  "metrics.retentionWindow_one": {
    message: "На тарифе {plan} метрики хранятся {count} день.",
    description:
      "Metrics range picker hint: how many days the workspace plan keeps metrics (w7/m427, from bex-api metricsRetention)",
  },
  "metrics.retentionWindow_few": {
    message: "На тарифе {plan} метрики хранятся {count} дня.",
    description:
      "Metrics range picker hint: how many days the workspace plan keeps metrics (w7/m427, from bex-api metricsRetention)",
  },
  "metrics.retentionWindow_many": {
    message: "На тарифе {plan} метрики хранятся {count} дней.",
    description:
      "Metrics range picker hint: how many days the workspace plan keeps metrics (w7/m427, from bex-api metricsRetention)",
  },
  "metrics.retentionWindow_other": {
    message: "На тарифе {plan} метрики хранятся {count} дня.",
    description:
      "Metrics range picker hint: how many days the workspace plan keeps metrics (w7/m427, from bex-api metricsRetention)",
  },
  "metrics.retentionUpgrade_one": {
    message: "На тарифе {plan} они хранятся {count} день.",
    description:
      "Metrics range picker hint: a plan that keeps metrics longer, and its days; one sentence per longer window (w7/m427)",
  },
  "metrics.retentionUpgrade_few": {
    message: "На тарифе {plan} они хранятся {count} дня.",
    description:
      "Metrics range picker hint: a plan that keeps metrics longer, and its days; one sentence per longer window (w7/m427)",
  },
  "metrics.retentionUpgrade_many": {
    message: "На тарифе {plan} они хранятся {count} дней.",
    description:
      "Metrics range picker hint: a plan that keeps metrics longer, and its days; one sentence per longer window (w7/m427)",
  },
  "metrics.retentionUpgrade_other": {
    message: "На тарифе {plan} они хранятся {count} дня.",
    description:
      "Metrics range picker hint: a plan that keeps metrics longer, and its days; one sentence per longer window (w7/m427)",
  },
  "metrics.rangeLabel": {
    message: "Период",
    description: "Accessible label for the time-range dropdown",
  },
  "metrics.latencyPlanRequired": {
    message:
      "Метрики времени ответа доступны на тарифе Pro и выше. Это рабочее пространство использует тариф Hobby.",
    description:
      "Response Times section on a Hobby workspace (PLAN_FEATURE_REQUIRED, w8/m138)",
  },
  "metrics.proPlanRequired": {
    message: "Нужен тариф Pro или выше.",
    description:
      "Tooltip on the Metrics page's disabled Host and Path filters and Group by Host option below the Pro plan, Render's words (w37/m924); followed by the metrics.proPlanUpgrade link",
  },
  "metrics.proPlanUpgrade": {
    message: "Повысить тариф",
    description:
      "Link after metrics.proPlanRequired in the tooltip of a Metrics control the plan does not include; opens the plan page (Render's words, w37/m924)",
  },
  "metrics.requestFiltersPlanRequired": {
    message:
      "Фильтры по хосту и пути и разбивка по хостам доступны на тарифе Pro и выше. Это рабочее пространство использует тариф Hobby.",
    description:
      "Total Requests section when bex-api refuses a host or path filter or the host breakdown below Pro (PLAN_FEATURE_REQUIRED requestFilters, w37/m924)",
  },
  "metrics.serviceMetricsTitle": {
    message: "Метрики сервисов",
    description:
      "A project's Service Metrics view type: New View's menu, a new view's name and its page title (w3/m508)",
  },
  "metrics.missingViewToast": {
    message:
      "Не удалось загрузить сохранённый поиск. Показаны фильтры по умолчанию.",
    description:
      "Info toast on a Service Metrics page whose savedSearchId names no view it could load: the page opens on the default filters (Render's words, w2/086)",
  },
  "metrics.groupByResource": {
    message: "Ресурс",
    description:
      "Total Requests Group by option on a project Service Metrics view: one line per resource (Render's RESOURCE, w3/m508)",
  },
  "metrics.diskUsageTitle": {
    message: "Использование диска",
    description:
      "The Disk Usage chart's title in Application Metrics and Postgres Metrics on the project Service Metrics page (w2/m853) and on a service's Metrics page with a disk (w6/m870), as Render titles it",
  },
  "metrics.postgresMetricsTitle": {
    message: "Метрики Postgres",
    description:
      "Project Service Metrics page: the Postgres section's title, as Render titles it (w2/m853)",
  },
  "metrics.keyValueMetricsTitle": {
    message: "Метрики Key Value",
    description:
      "Project Service Metrics page: the Key Value section's title, as Render titles it (w2/m853); Key Value is the product name",
  },
  "metrics.projectEnvironment": {
    message: "Окружение",
    description:
      "Toolbar select on a project's Service Metrics page: the environment every chart reads (Render's Environment, w2/m854)",
  },
  "metrics.projectResourceType": {
    message: "Тип ресурса",
    description:
      "Toolbar multi-select on a project's Service Metrics page: the resource types the sections read (Render's Resource type, w2/m854)",
  },
  "metrics.projectResourceTypeFilter": {
    message: "Фильтр",
    description:
      "Placeholder of the Filter box atop the Resource type menu on a project's Service Metrics page (Render's Filter, w2/090)",
  },
  "metrics.projectFilterAll": {
    message: "Все",
    description:
      "Value of the Environment and Resource type controls when none is picked (Render's All, w2/m854)",
  },
  "metrics.projectAggregationNone": {
    message: "Нет",
    description:
      "Aggregation option on Application Metrics: each instance its own series (Render's None, w2/m854)",
  },
  "metrics.projectAggregationAverage": {
    message: "Среднее",
    description:
      "Aggregation option on Application Metrics: a resource's instances averaged (Render's Average, w2/m854)",
  },
  "metrics.projectNothingToChartTitle": {
    message: "Пока нечего показать на графиках",
    description:
      "Project Service Metrics page for a project with no service, cron job or data store (Render's words, w2/m854)",
  },
  "metrics.projectNothingToChartBody": {
    message:
      "В этом проекте пока нет сервисов, cron-задач или хранилищ данных. Метрики появятся здесь, когда вы добавите хотя бы один.",
    description:
      "Body of the Nothing to chart yet state (Render's words, w2/m854)",
  },
  "metrics.projectNoMatchTitle": {
    message: "Нет ресурсов, подходящих под фильтры",
    description:
      "Project Service Metrics page when the Resource type control keeps no section (Render's words, w2/m854)",
  },
  "metrics.projectNoMatchBody": {
    message:
      "В этом проекте нет ресурсов выбранных типов. Сбросьте фильтры, чтобы показать на графиках весь проект.",
    description:
      "Body of the No resources match the filters state (Render's words, w2/m854)",
  },
  "metrics.projectNoMetricsTitle": {
    message: "Метрик пока нет",
    description:
      "Project Service Metrics page when every chart answered with no data (Render's words, w2/m854)",
  },
  "metrics.projectNoMetricsBody": {
    message:
      "Ни один ресурс этого проекта не прислал метрик за выбранный диапазон времени с этими фильтрами. Если всё только что создано, данные обычно появляются вскоре после запуска ресурса; иначе попробуйте сбросить фильтры ниже.",
    description:
      "Body of the No metrics yet state; its button resets the filters (Render's words, w2/m854)",
  },
  "metrics.projectBackToProject": {
    message: "Вернуться к проекту",
    description:
      "Button back to the project's overview from an empty or refused Service Metrics page (Render's words, w2/m854)",
  },
  "metrics.projectResetFilters": {
    message: "Сбросить фильтры",
    description:
      "Button that returns the Service Metrics page's controls to their defaults (Render's words, w2/m854)",
  },
  "metrics.projectUnavailableTitle": {
    message: "Метрики для этого проекта недоступны",
    description:
      "Title when a project's metrics are refused for too many resources (Render's words, w2/m854)",
  },
  "metrics.projectTooManyResourcesBody": {
    message:
      "В этом проекте пока слишком много ресурсов, чтобы показать их метрики в одном представлении.",
    description:
      "Body when a project has more resources than one metrics read covers (Render's too_many_resources, w2/m854)",
  },
  "metrics.viewActionsFor": {
    message: "Показать действия для {instance}",
    description:
      "Tooltip hint at the bottom of a Memory or CPU chart when hovering an instance's series (w4/717; Render's 'View actions for <slug>')",
  },
  "metrics.instanceActionsMenu": {
    message: "Действия для инстанса {instance}",
    description:
      "Accessible name of the instance action card on Memory and CPU charts (w4/717)",
  },
  "metrics.filterToInstance": {
    message: "Фильтровать по инстансу",
    description:
      "Chart instance menu item: filters the Application Metrics card to this instance (w4/717; Render's 'Filter to instance')",
  },
  "metrics.resetInstanceFilter": {
    message: "Сбросить фильтр по инстансу",
    description:
      "Chart instance menu item: removes this instance from the card's Instances filter (w4/717; Render's 'Reset instance filter')",
  },
  "metrics.viewInstanceLogs": {
    message: "Открыть логи инстанса",
    description:
      "Chart instance menu item: opens the service's Logs tab filtered to this instance in a new tab (w4/717; Render's 'View instance logs')",
  },
  "metrics.copyInstanceId": {
    message: "Скопировать ID инстанса",
    description:
      "Chart instance menu item: copies the instance's full ID to the clipboard (w4/717; Render's 'Copy instance ID')",
  },
  "metrics.instanceIdCopied": {
    message: "ID инстанса скопирован",
    description:
      "Toast after Copy instance ID wrote the instance ID to the clipboard (w4/717)",
  },
  "metrics.instanceIdCopyFailed": {
    message: "Не удалось скопировать ID инстанса",
    description: "Toast when the clipboard refused Copy instance ID (w4/717)",
  },
  "metrics.databaseEventGroup.databaseStatus": {
    message: "Статус базы данных",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007)",
  },
  "metrics.databaseEventGroup.backups": {
    message: "Резервные копии",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007)",
  },
  "metrics.databaseEventGroup.pitr": {
    message: "PITR",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007); PITR is point-in-time recovery",
  },
  "metrics.databaseEventGroup.upgrades": {
    message: "Обновления",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007)",
  },
  "metrics.databaseEventGroup.highAvailability": {
    message: "Высокая доступность",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007)",
  },
  "metrics.databaseEventGroup.maintenance": {
    message: "Обслуживание",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007)",
  },
  "metrics.databaseEventGroup.configuration": {
    message: "Конфигурация",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseAvailable": {
    message: "База данных доступна",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.SuspenderRemoved": {
    message: "База данных возобновлена",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.SuspenderAdded": {
    message: "База данных приостановлена",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseCreated": {
    message: "База данных создана",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseRestarted": {
    message: "База данных перезапущена",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseUnavailable": {
    message: "База данных недоступна",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseBackupStarted": {
    message: "Резервное копирование начато",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseBackupCompleted": {
    message: "Резервное копирование завершено",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseBackupFailed": {
    message: "Резервное копирование не удалось",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseRestoreSucceeded": {
    message: "Восстановление выполнено",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseRestoreFailed": {
    message: "Восстановление не удалось",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseWalArchiveFailed": {
    message: "Архивирование WAL не удалось",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabasePitrCheckpointStarted": {
    message: "Контрольная точка PITR начата",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabasePitrCheckpointCompleted": {
    message: "Контрольная точка PITR завершена",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabasePitrCheckpointFailed": {
    message: "Контрольная точка PITR не удалась",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseUpgradeStarted": {
    message: "Обновление начато",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseUpgradeSucceeded": {
    message: "Обновление выполнено",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseUpgradeFailed": {
    message: "Обновление не удалось",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseClusterLeaderChanged": {
    message: "Переключение HA",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseHAStatusChanged": {
    message: "Статус HA изменён",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseReadReplicaStale": {
    message: "Реплика чтения отстаёт",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.ReadReplicasChanged": {
    message: "Реплики чтения изменены",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.MaintenanceStarted": {
    message: "Обслуживание начато",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.MaintenanceEnded": {
    message: "Обслуживание завершено",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseConnectionPoolChanged": {
    message: "Пул соединений изменён",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseConnectionPoolEnabledChanged": {
    message: "Пул соединений переключён",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseCredentialsCreated": {
    message: "Учётные данные созданы",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseCredentialsDeleted": {
    message: "Учётные данные удалены",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseDiskAutoscalingEnabledChanged": {
    message: "Автомасштабирование диска изменено",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseDiskSizeGiBChanged": {
    message: "Размер диска изменён",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseParameterOverridesChanged": {
    message: "Переопределения параметров изменены",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabasePlanChanged": {
    message: "Тариф изменён",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.eventsPicker": {
    message: "События",
    description:
      "Metrics toolbar button opening the events picker, beside the count of picked event types (Render's wording, w37/m1007)",
  },
  "metrics.eventsPickerSearch": {
    message: "Поиск событий",
    description:
      "Search box of the Metrics events picker (Render's wording, w37/m1007)",
  },
  "metrics.eventsPickerHideGroup": {
    message: "Скрыть элементы «{group}»",
    description:
      "Accessible label of the button collapsing a group of the Metrics events picker; group is the group's name (Render's wording, w37/m1007)",
  },
  "metrics.eventsPickerShowGroup": {
    message: "Показать элементы «{group}»",
    description:
      "Accessible label of the button expanding a collapsed group of the Metrics events picker; group is the group's name (Render's wording, w37/m1007)",
  },
  "metrics.eventsPickerNoMatches": {
    message: "Нет совпадений.",
    description:
      "The Metrics events picker when its search matches no event type (Render's wording, w37/m1007)",
  },
  "metrics.eventsPickerResetSearch": {
    message: "Сбросить поиск",
    description:
      "Link clearing the Metrics events picker's search when it matches nothing (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineShow": {
    message: "Показать ленту событий",
    description:
      "Tooltip and accessible label of the Metrics toolbar toggle while the event timeline is hidden (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineHide": {
    message: "Скрыть ленту событий",
    description:
      "Tooltip and accessible label of the Metrics toolbar toggle while the event timeline shows (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineCollapse": {
    message: "Свернуть ленту",
    description:
      "Accessible label of the button closing the event timeline's small-screen overlay (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.30m": {
    message: "За последние 30 минут ничего не происходило.",
    description:
      "The event timeline's empty state under No events, for the last 30 min range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.1h": {
    message: "За последний час ничего не происходило.",
    description:
      "The event timeline's empty state under No events, for the last hour range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.4h": {
    message: "За последние 4 часа ничего не происходило.",
    description:
      "The event timeline's empty state under No events, for the last 4 hours range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.12h": {
    message: "За последние 12 часов ничего не происходило.",
    description:
      "The event timeline's empty state under No events, for the last 12 hours range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.24h": {
    message: "За последние 24 часа ничего не происходило.",
    description:
      "The event timeline's empty state under No events, for the last 24 hours range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.2d": {
    message: "За последние 2 дня ничего не происходило.",
    description:
      "The event timeline's empty state under No events, for the last 2 days range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.7d": {
    message: "За последние 7 дней ничего не происходило.",
    description:
      "The event timeline's empty state under No events, for the last 7 days range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.14d": {
    message: "За последние 14 дней ничего не происходило.",
    description:
      "The event timeline's empty state under No events, for the last 14 days range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.30d": {
    message: "За последние 30 дней ничего не происходило.",
    description:
      "The event timeline's empty state under No events, for the last 30 days range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.custom": {
    message: "За этот период ничего не происходило.",
    description:
      "The event timeline's empty state under No events, for a custom range (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineResetFilters": {
    message: "Сбросить фильтры",
    description:
      "Link under the event timeline's empty state while the events picker picks nothing: picks every event type again (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineOlderNotLoaded": {
    message: "Более ранние события не загружены",
    description:
      "Event timeline title when the 2,000 loaded events hold none of the window's older part (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineLoadedFrom": {
    message: "Загруженные события начинаются с {time}.",
    description:
      "Event timeline line under Older events not loaded; time is the oldest loaded event's date and time (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineBeforeNotLoaded": {
    message: "События до {time} не загружены.",
    description:
      "Line closing an event timeline the 2,000-event cap cut short; time is the oldest loaded event's date and time (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailFrom": {
    message: "Было",
    description:
      "Label of a selected database event's detail in the event timeline: the plan before the change (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailTo": {
    message: "Стало",
    description:
      "Label of a selected database event's detail in the event timeline: the plan after the change (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailUpdatePlan": {
    message: "Изменить вычислительный тариф",
    description:
      "Action on a selected plan change in the event timeline when the database is still on that plan: opens its plan page in a new tab (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailReason": {
    message: "Причина",
    description:
      "Label of a selected database event's detail in the event timeline: why it happened (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailDatabaseOom": {
    message: "У базы данных закончилась память.",
    description:
      "The Reason of a selected database outage the database's running out of memory caused (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailTrigger": {
    message: "Инициатор",
    description:
      "Label of a selected database event's detail in the event timeline: who or what started it (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailRestartedByYou": {
    message: "Перезапущено вами",
    description:
      "The Trigger of a database restart the viewer made (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailRestartedBy": {
    message: "Перезапущено пользователем {user}",
    description:
      "The Trigger of a database restart another member made; user is their email (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailStartedByYou": {
    message: "Запущено вами",
    description:
      "The Trigger of a database upgrade the viewer started (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailStartedBy": {
    message: "Запущено пользователем {user}",
    description:
      "The Trigger of a database upgrade or backup another member started; user is their email (Render's wording, w37/m1007, w37/m1114)",
  },
  "metrics.eventDetailChangedByYou": {
    message: "Изменено вами",
    description:
      "The Trigger of a database HA status change the viewer made (Render's wording, w37/m1114)",
  },
  "metrics.eventDetailChangedBy": {
    message: "Изменено пользователем {user}",
    description:
      "The Trigger of a database HA status change another member made; user is their email (Render's wording, w37/m1114)",
  },
  "metrics.eventDetailSystemTrigger": {
    message: "bex",
    description:
      "The Trigger of a system-initiated database HA status change (Render's 'Render' with bex for Render, w37/m1114)",
  },
  "metrics.eventDetailDuration": {
    message: "Длительность",
    description:
      "Label of a selected backup or PITR checkpoint event's runtime detail in the event timeline (Render's wording, w37/m1114)",
  },
  "metrics.eventDetailBackupRetriesExhausted": {
    message: "Ошибка при всех повторных попытках",
    description:
      "Reason row on a failed backup or PITR checkpoint event whose retries were exhausted (Render's RETRIES_EXHAUSTED wording, w37/m1114)",
  },
  "metrics.eventDetailBackupTimedOut": {
    message: "Время ожидания истекло",
    description:
      "Reason row on a failed backup or PITR checkpoint event that hit its deadline (Render's TIMED_OUT wording, w37/m1114)",
  },
  "metrics.eventDetailSourceDatabase": {
    message: "Исходная база данных",
    description:
      "Label of the source database link on a selected Database restored event (Render's wording, w37/m1114)",
  },
  "metrics.eventDetailRestoredTo": {
    message: "Восстановлено на",
    description:
      "Label of the point-in-time target timestamp on a selected Database restored event (Render's wording, w37/m1114)",
  },
  "metrics.eventDetailBilling": {
    message: "Оплата",
    description:
      "The Trigger of a selected database suspension billing made (Render's wording, w37/m1013)",
  },
  "metrics.eventDetailManuallySuspendedBy": {
    message: "Вручную приостановил {user}",
    description:
      "The Trigger of a selected database suspension a member made; user is their email, the viewer's too (Render's wording, w37/m1013)",
  },
  "metrics.eventDetailBillingSuspensionResolved": {
    message: "Приостановка за неоплату снята",
    description:
      "The Trigger of a selected database resumption that ended a billing suspension (Render's wording, w37/m1013)",
  },
  "metrics.eventDetailManuallyResumedBy": {
    message: "Вручную возобновил {user}",
    description:
      "The Trigger of a selected database resumption a member made; user is their email, the viewer's too (Render's wording, w37/m1013)",
  },
  "metrics.eventDetailNewPrimary": {
    message: "Новый основной узел",
    description:
      "Label of a selected database event's detail in the event timeline: the instance a failover promoted (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailAbout": {
    message: "Описание",
    description:
      "Label of a selected database event's detail in the event timeline: a note on what it means (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailWalArchiveFailed": {
    message:
      "bex не удалось архивировать файлы журнала упреждающей записи (WAL) после этого момента. Восстановление на момент времени может не достичь более позднего момента.",
    description:
      "The About of a selected WAL archive failure (Render's wording with bex for Render, w37/m1007)",
  },
  "metrics.eventDetailStatus": {
    message: "Статус",
    description:
      "Label of a selected deploy event's status row in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSource": {
    message: "Источник",
    description:
      "Label of a selected deploy event's commit or image source row in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployId": {
    message: "ID деплоя",
    description:
      "Label of a selected deploy event's copyable deploy ID row in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailRollback": {
    message: "Откат",
    description:
      "Action button on a selected deploy event in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployStatusLive": {
    message: "Активен",
    description:
      "Status badge for a live deploy in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployStatusPreviouslyLive": {
    message: "Ранее активен",
    description:
      "Status badge for a deactivated deploy that was previously live in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployStatusFailed": {
    message: "Ошибка",
    description:
      "Status badge for a failed deploy in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployStatusCanceled": {
    message: "Отменён",
    description:
      "Status badge for a canceled deploy in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployStatusInProgress": {
    message: "Выполняется",
    description:
      "Status badge for an in-progress deploy in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailBuildCacheCleared": {
    message: "(кэш сборки очищен)",
    description:
      "Suffix appended to a deploy event trigger when the build cache was cleared (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployLoadError": {
    message: "Не удалось загрузить коммит, триггер и причину этого деплоя.",
    description:
      "Fallback notice shown in a selected deploy event when deploy details fail to load (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailCopyDeployId": {
    message: "Скопировать ID деплоя",
    description:
      "Accessible label for the copy deploy ID button in the event timeline (w37/m1064)",
  },
  "metrics.eventDetailDeployIdCopied": {
    message: "ID деплоя скопирован",
    description:
      "Toast shown after copying a deploy ID from the event timeline (w37/m1064)",
  },
  "metrics.eventDetailCopyFailed": {
    message: "Не удалось скопировать в буфер обмена",
    description:
      "Toast shown if copying a deploy ID from the event timeline fails (w37/m1064)",
  },
  "metrics.eventDetailCanceledViaApi": {
    message: "Отменено через API",
    description:
      "Cancel reason for a deploy canceled with an API key without a named user (w37/m1064)",
  },
  "metrics.eventDetailCanceledWhenBuildStarted": {
    message: "Отменено при запуске сборки {build}",
    description:
      "Cancel reason for a deploy superseded by a new build; build is the build ID (w37/m1064)",
  },
  "metrics.eventDetailDeployTimedOut": {
    message: "Время ожидания истекло через {seconds} сек.",
    description:
      "Fallback failure reason for a deploy that timed out; seconds is the timeout duration (w37/m1064)",
  },
  "metrics.eventDetailBuildFailed": {
    message: "Сборка {buildId} завершилась с ошибкой.",
    description:
      "Fallback failure reason when a deploy ended because a build failed; buildId is the build ID (w37/m1064)",
  },
  "metrics.eventDetailServerAvailableAbout": {
    message: "Недавно сбойнувшие экземпляры теперь снова работают исправно.",
    description:
      "About text for a selected Service recovered event in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailViewAppLogs": {
    message: "Открыть логи приложения",
    description:
      "Action button on a selected Instance failed event opening filtered app logs (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailFilterMetrics": {
    message: "Фильтровать метрики",
    description:
      "Action button on a selected Instance failed event opening metrics filtered to the instance (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailOomSamplingNote": {
    message:
      "Графики собирают данные каждые 15 секунд. Если у этого экземпляра память закончилась быстро, соответствующий скачок памяти может не отобразиться.",
    description:
      "Ghost notice shown on an OOM-killed Instance failed event in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSystemRedeployAbout": {
    message:
      "bex периодически выполняет обслуживание без простоев для обеспечения надёжности платформы.",
    description:
      "About text for a selected zero-downtime redeploy event in the event timeline (Render's wording with bex for Render, w37/m1064)",
  },
  "metrics.eventDetailSkippedCommit": {
    message: "Пропущенный коммит",
    description:
      "Label for the skipped commit SHA row of a Commit ignored event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailCommitIgnoredAbout": {
    message:
      "В сообщении коммита обнаружена фраза пропуска, поэтому этот коммит не был развёрнут.",
    description:
      "About text for a selected Commit ignored event in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailManageSettings": {
    message: "Настройки",
    description:
      "Action button opening a service's relevant Settings or Compute section from the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailViewDocs": {
    message: "Открыть документацию",
    description:
      "Action button opening autoscaling documentation from a selected Autoscaling config changed event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailInstances_one": {
    message: "{count} экземпляр",
    description:
      "Instance count in From/To scaling event details in the event timeline (singular, w37/m1064)",
  },
  "metrics.eventDetailInstances_few": {
    message: "{count} экземпляра",
    description:
      "Instance count in From/To scaling event details in the event timeline (few, w37/m1064)",
  },
  "metrics.eventDetailInstances_many": {
    message: "{count} экземпляров",
    description:
      "Instance count in From/To scaling event details in the event timeline (many, w37/m1064)",
  },
  "metrics.eventDetailInstances_other": {
    message: "{count} экземпляра",
    description:
      "Instance count in From/To scaling event details in the event timeline (other, w37/m1064)",
  },
  "metrics.eventDetailAutoscalingCpuAboveTarget": {
    message: "ЦП выше целевого значения",
    description:
      "Autoscaling reason when CPU utilization exceeded its target (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailAutoscalingMemoryAboveTarget": {
    message: "Память выше целевого значения",
    description:
      "Autoscaling reason when memory utilization exceeded its target (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailAutoscalingBelowTarget": {
    message: "Все метрики ниже целевого значения",
    description:
      "Autoscaling reason when scaling down because all tracked metrics are below target (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailTargetCpu": {
    message: "Целевая загрузка ЦП",
    description:
      "Label for target CPU percentage on a selected Autoscaling config changed event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailTargetMemory": {
    message: "Целевое использование памяти",
    description:
      "Label for target memory percentage on a selected Autoscaling config changed event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailMinInstances": {
    message: "Мин. экземпляров",
    description:
      "Label for minimum instance count on a selected Autoscaling config changed event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailMaxInstances": {
    message: "Макс. экземпляров",
    description:
      "Label for maximum instance count on a selected Autoscaling config changed event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailNewBranch": {
    message: "Новая ветка",
    description:
      "Label for the replacement branch on a selected Branch deleted event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeletedBranch": {
    message: "Удалённая ветка",
    description:
      "Label for the deleted branch on a selected Branch deleted event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailBranchDeletedAbout": {
    message:
      "Ветка, которую отслеживал этот сервис, была удалена. Теперь этот сервис отслеживает ветку {branch}.",
    description:
      "About text for a selected Branch deleted event; branch is the new branch name (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSuspenderParentService": {
    message: "Родительский сервис",
    description:
      "Trigger row for a suspension caused by a parent service (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSuspenderMonthlyQuota": {
    message: "Превышена месячная квота",
    description:
      "Trigger row for a suspension caused by exceeding monthly quota (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSuspenderStuckCrashlooping": {
    message:
      "Этот сервис сообщил о нескольких сбоях запуска за 24 часа. Он был автоматически приостановлен, чтобы остановить списание за использование.",
    description:
      "Trigger row for a suspension caused by repeated startup failures (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSuspenderFreeTierEgress": {
    message: "Превышен лимит бесплатного тарифа",
    description:
      "Trigger row for a suspension caused by exceeding free tier usage (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailViewDisk": {
    message: "Открыть диск",
    description:
      "Action button on a selected Disk snapshot restored event opening the Disk page (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailRestoredByYou": {
    message: "Восстановлено вами",
    description:
      "Trigger row for a disk snapshot restored by the viewer (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailRestoredBy": {
    message: "Восстановлено пользователем {user}",
    description:
      "Trigger row for a disk snapshot restored by another member; user is their email (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSnapshot": {
    message: "Снимок",
    description:
      "Label for the snapshot timestamp row on a selected Disk snapshot restored event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSnapshotTaken": {
    message: "Создан {time}",
    description:
      "Value for the Snapshot row on a Disk snapshot restored event; time is the snapshot creation timestamp (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailInstance": {
    message: "Экземпляр",
    description:
      "Label for the instance ID row on a selected Disk snapshot restored event (Render's wording, w37/m1064)",
  },
  "metrics.serviceEventGroup.deploy": {
    message: "Деплой",
    description: "A service's Metrics events picker group, Render's (w37/020)",
  },
  "metrics.serviceEventGroup.serviceStatus": {
    message: "Статус сервиса",
    description: "A service's Metrics events picker group, Render's (w37/020)",
  },
  "metrics.serviceEventGroup.scaling": {
    message: "Масштабирование",
    description: "A service's Metrics events picker group, Render's (w37/020)",
  },
  "metrics.serviceEventGroup.maintenance": {
    message: "Обслуживание",
    description: "A service's Metrics events picker group, Render's (w37/020)",
  },
  "metrics.serviceEventGroup.maintenanceMode": {
    message: "Режим обслуживания",
    description: "A service's Metrics events picker group, Render's (w37/020)",
  },
  "metrics.serviceEventGroup.edgeCache": {
    message: "Edge-кеш",
    description: "A service's Metrics events picker group, Render's (w37/020)",
  },
  "metrics.serviceEventType.DeployStarted": {
    message: "Деплой начат",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.DeployEnded": {
    message: "Деплой завершён",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.InitialDeployHookStarted": {
    message: "Хук первого деплоя запущен",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.InitialDeployHookEnded": {
    message: "Хук первого деплоя завершён",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.SuspenderRemoved": {
    message: "Возобновлён",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.SuspenderAdded": {
    message: "Приостановлен",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.DiskSnapshotRestored": {
    message: "Снимок диска восстановлен",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.ServerFailed": {
    message: "Сбой инстанса",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.ServiceResumed": {
    message: "Сервис возобновлён",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.ServiceSuspended": {
    message: "Сервис приостановлен",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.ServerAvailable": {
    message: "Сервис восстановлен",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.AutoscalingStarted": {
    message: "Автомасштабирование началось",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.AutoscalingEnded": {
    message: "Автомасштабирование завершено",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.AutoscalingConfigChanged": {
    message: "Конфигурация автомасштабирования изменена",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.ExtraInstancesChanged": {
    message: "Число инстансов изменено",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.BranchDeleted": {
    message: "Ветка изменена",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.CommitIgnored": {
    message: "Коммит проигнорирован",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.PlanChanged": {
    message: "Тариф вычислений изменён",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.MaintenanceStarted": {
    message: "Обслуживание начато",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.MaintenanceEnded": {
    message: "Обслуживание завершено",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.SystemRedeployStarted": {
    message: "Деплой обслуживания начат",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.SystemRedeployEnded": {
    message: "Деплой обслуживания завершён",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.MaintenanceModeEnabled": {
    message: "Конфигурация режима обслуживания изменена",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.MaintenanceModeURIUpdated": {
    message: "URI режима обслуживания обновлён",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.EdgeCacheEnabled": {
    message: "Edge-кеш включён",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.EdgeCacheDisabled": {
    message: "Edge-кеш отключён",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.EdgeCachePurged": {
    message: "Edge-кеш очищен",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
};

export default ruMetrics;

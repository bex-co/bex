const ruDatabases: Record<string, string> = {
  "databases.resourceType": "База данных",
  "databases.headerType": "PostgreSQL",
  "databases.statusAvailable": "Доступна",
  "databases.statusCreating": "Создаётся",
  "databases.statusRecovering": "Восстановление выполняется",
  "databases.statusRecoveryFailed": "Сбой восстановления",
  "databases.statusRestarting": "Перезапускается",
  "databases.statusUpgrading": "Обновляется",
  "databases.statusUnavailable": "Недоступна",
  "databases.statusSuspended": "Приостановлена",
  "databases.statusUnknown": "Неизвестно",
  "databases.actionsMenu": "Действия для {name}",
  "databases.deleteConfirmTitle": "Удалить {name}?",
  "databases.deleteConfirmBody":
    "Это действие нельзя отменить. Вы уверены, что хотите удалить этот инстанс Postgres?",
  "databases.deleteConfirmPrompt": "Введите {phrase} ниже для подтверждения.",
  "databases.deleteCancel": "Отмена",
  "databases.deleteConfirm": "Удалить базу данных",
  "databases.deleteSuccess": "Удаление {name}…",
  "databases.deleteError": "Не удалось удалить {name}. Попробуйте ещё раз.",
  "databases.createTitle": "Новая база Postgres",
  "databases.createDescription": "Создайте управляемый инстанс PostgreSQL.",
  "databases.fieldName": "Название",
  "databases.fieldNamePlaceholder": "my-database",
  "databases.fieldDatabaseName": "База данных",
  "databases.fieldDatabaseNamePlaceholder": "orders_data",
  "databases.fieldDatabaseUser": "Пользователь",
  "databases.fieldDatabaseUserPlaceholder": "orders_owner",
  "databases.fieldPhysicalNameReserved":
    "«{name}» зарезервировано PostgreSQL. Выберите другое имя.",
  "databases.fieldRoleReservedForDatadog":
    "«{name}» зарезервировано для мониторинга Datadog. Выберите другое имя.",
  "databases.fieldRoleReservedByPlatform":
    "«{name}» зарезервировано платформой. Выберите другое имя.",
  "databases.fieldPhysicalNameError":
    "Используйте до 63 строчных букв, цифр и символов подчёркивания; имя должно начинаться с буквы или подчёркивания.",
  "databases.fieldPlan": "Тариф вычислений",
  "databases.fieldVersion": "Версия PostgreSQL",
  "databases.fieldDisk": "Хранилище",
  "databases.fieldDiskFixed":
    "Этот тариф включает фиксированный диск на {size} ГБ. Чтобы задать объём самостоятельно, выберите тариф побольше.",
  "databases.fieldDiskError": "Введите целое число от {min} до {max} ГБ.",
  "databases.fieldPublic": "Публичный доступ",
  "databases.fieldPublicHint":
    "Принимает подключения с верными учётными данными с любого IP-адреса, пока вы не ограничите их в разделе «Сеть».",
  "databases.fieldPublicHintOff":
    "Внешние подключения заблокированы. Сервисы в частной сети по-прежнему могут подключаться.",
  "databases.monthlyTotalTitle": "Итого в месяц",
  "databases.monthlyTotalDescription":
    "Базы данных оплачиваются пропорционально, посекундно.",
  "databases.monthlyTotalCompute": "Вычисления",
  "databases.monthlyTotalStorageInstances": "{size} ГБ (x{instances})",
  "databases.createStorageFigure": "{size} ГБ хранилища",
  "databases.fieldHighAvailability": "Высокая доступность",
  "databases.fieldHighAvailabilityHint":
    "Запускает резервный инстанс на другом узле, который берёт нагрузку на себя при сбое основного. Резервный инстанс оплачивается так же, как основной.",
  "databases.fieldHighAvailabilityPlanUnsupported":
    "{name} не поддерживает высокую доступность. Выберите тариф минимум с 1 CPU.",
  "databases.fieldDiskAutoscalingPlanUnsupported":
    "{name} не поддерживает автомасштабирование диска. Выберите платный тариф.",
  "databases.createCancel": "Отмена",
  "databases.createSubmit": "Создать базу данных",
  "databases.createSuccess": "Создание {name}…",
  "databases.createError": "Не удалось создать {name}. Попробуйте ещё раз.",
  "databases.capLimitTitle": "Достигнут лимит Postgres",
  "databases.capLimitUpgrade": "Перейти на другой тариф",
  "databases.metaTitle": "Общие",
  "databases.statusReasonClusterFailed":
    "Кластер базы данных отклонил конфигурацию, поэтому последнее изменение не удалось применить.",
  "databases.statusReasonClusterReadFailed":
    "Не удалось прочитать состояние кластера базы данных.",
  "databases.statusReasonNetworkPolicyFailed":
    "Не удалось применить сетевую политику базы данных.",
  "databases.statusReasonDiskAutoscalingFailed":
    "Не удалось применить автомасштабирование диска.",
  "databases.statusReasonExportFailed":
    "Не удалось запустить экспорт базы данных.",
  "databases.statusReasonPoolerFailed": "Не удалось создать пулер подключений.",
  "databases.statusReasonExtensionsFailed":
    "Не удалось установить управляемые расширения базы данных, поэтому она пока недоступна.",
  "databases.statusReasonPostUpgradeBackupFailed":
    "Не удалось создать резервную копию после обновления версии.",
  "databases.statusReasonMajorVersionUpgradeFailed":
    "Обновление основной версии не удалось; база данных остаётся на текущей версии.",
  "databases.statusReasonStorageShrinkRejected":
    "Хранилище Postgres можно только увеличивать: диск не может быть меньше выделенных {size} ГБ.",
  "databases.statusReasonRecoveryUnavailable":
    "Базу данных нельзя восстановить: хранилище резервных копий не настроено.",
  "databases.statusReasonRecoveryFailed":
    "Не удалось восстановить резервную копию исходной базы данных, поэтому эта база данных так и не стала доступной. Удалите её и запустите новое восстановление.",
  "databases.statusReasonBackupStoreUnavailable":
    "Не удалось настроить хранилище резервных копий базы данных.",
  "databases.statusReasonScheduledBackupFailed":
    "Не удалось запланировать ежедневное резервное копирование.",
  "databases.statusReasonScheduledBackupCleanupFailed":
    "Не удалось удалить расписание ежедневного резервного копирования.",
  "databases.metaStatus": "Статус",
  "databases.metaPlan": "Тариф вычислений",
  "databases.metaVersion": "Версия",
  "databases.versionLabel": "PostgreSQL {version}",
  "databases.versionUpgradeDowntime":
    "Во время обновления база данных и все реплики будут временно недоступны.",
  "databases.versionUpgradeConfirm": "Обновить до PostgreSQL {version}",
  "databases.versionUpgradeAccepted":
    "Запускается обновление до PostgreSQL {version}",
  "databases.versionUpgradeError":
    "Не удалось запустить обновление PostgreSQL. Попробуйте ещё раз.",
  "databases.versionUpgradeDowntimeDetail":
    "Обычно это занимает меньше часа. База данных и реплики будут недоступны, пока обновление не завершится.",
  "databases.versionUpgradeHeading": "Обновления версии Postgres",
  "databases.versionUpgradeCurrent": "Текущая версия: PostgreSQL {version}",
  "databases.versionUpgradeLatest":
    "Эта база данных уже работает на последней поддерживаемой версии PostgreSQL.",
  "databases.versionUpgradeStepsTitle": "Шаги обновления",
  "databases.versionUpgradeStepsDocs": "Подробнее об обновлении — в {docs}.",
  "databases.versionUpgradeDocsLink": "документации",
  "databases.versionUpgradeChangesTitle":
    "Обновление вносит в базу данных изменения, которые нельзя отменить:",
  "databases.versionUpgradeChangePitr":
    "Восстановление на момент времени начинается заново с обновления: базу данных нельзя восстановить на момент до него.",
  "databases.versionUpgradeChangeExtensions":
    "Установленные расширения обновляются с помощью ALTER EXTENSION UPDATE.",
  "databases.versionUpgradeChangeNoDowngrade":
    "Вернуть базу данных на PostgreSQL {version} будет нельзя.",
  "databases.versionUpgradeBlockedTitle": "Расширения блокируют обновление",
  "databases.versionUpgradeBlockedBody":
    "Базу данных с этими расширениями нельзя обновить. Сначала удалите их (DROP EXTENSION):",
  "databases.versionUpgradeStepsLabel": "Шаги обновления",
  "databases.versionUpgradeCloneStep":
    "Обновите клон этой базы данных (рекомендуется)",
  "databases.versionUpgradeCloneBody":
    "Выполните пробное обновление на одноразовой копии, чтобы убедиться, что оно проходит успешно.",
  "databases.versionUpgradeCloneBilling":
    "Клоны оплачиваются так же, как любая другая база данных с теми же характеристиками. Не забудьте удалить клон после проверки.",
  "databases.versionUpgradeCloneAction": "Клонировать эту базу данных",
  "databases.versionUpgradeClonePitr":
    "Клонировать базу данных можно, когда будет готово восстановление на момент времени.",
  "databases.versionUpgradeCloneCreated": "Создан клон базы данных: {name}.",
  "databases.versionUpgradeCloneView": "Открыть клон Postgres",
  "databases.versionUpgradeCloneError":
    "Не удалось создать клон. Попробуйте ещё раз.",
  "databases.versionUpgradeThisStep": "Обновите эту базу данных",
  "databases.versionUpgradeRunning": "Обновление...",
  "databases.versionUpgradeNotReady":
    "Обновление станет доступно, когда база данных будет доступна и восстановление на момент времени будет инициализировано.",
  "databases.versionUpgradeReleaseNotes": "Читать примечания к выпуску",
  "databases.versionUpgradeStatusLabel": "Статус и журналы обновления",
  "databases.versionUpgradeStateInProgress": "выполняется",
  "databases.versionUpgradeStateSucceeded": "успешно",
  "databases.versionUpgradeStateFailed": "не удалось",
  "databases.versionUpgradeLogsEmpty":
    "Здесь появятся журналы, соответствующие параметрам поиска.",
  "databases.versionUpgradeLogsEmptyRunning":
    "Здесь появятся журналы, соответствующие параметрам поиска. После начала обновления они могут появиться через несколько минут.",
  "databases.versionUpgradeLastAttempt": "Последняя попытка обновления",
  "databases.versionUpgradeSucceededTitle": "Обновление выполнено",
  "databases.versionUpgradeSucceededBody":
    "База данных обновлена до Postgres {version}.",
  "databases.versionUpgradeFailedTitle": "Обновление не удалось",
  "databases.versionUpgradeFailedBannerTitle": "Обновление не удалось.",
  "databases.versionUpgradeFailedBody":
    "База данных по-прежнему работает на текущей версии. Изучите журналы обновления, устраните проблему и попробуйте снова.",
  "databases.versionUpgradeDismiss": "Скрыть ошибку",
  "databases.versionUpgradeDismissError":
    "Не удалось скрыть ошибку. Попробуйте ещё раз.",
  "databases.versionUpgradeAvailableTitle": "Доступен PostgreSQL {version}.",
  "databases.versionUpgradeAvailableBody":
    "Обновитесь, чтобы получить более высокую производительность и новые возможности.",
  "databases.versionUpgradeViewOptions": "Варианты обновления",
  "databases.versionUpgradeAvailableDismiss": "Скрыть",
  "databases.versionUpgradeLink": "Обновить версию",
  "databases.versionUpgradeViewLink": "Открыть обновление",
  "databases.versionUpgradeReviewLink": "Сведения о версии",
  "databases.versionUpgradeCloneOf": "Эта база данных — клон {name}.",
  "databases.versionUpgradeCloneOfBody":
    "Клоны оплачиваются так же, как любая другая база данных с теми же характеристиками. Не забудьте удалить этот клон после проверки.",
  "databases.versionUpgradeDeleteClone": "Удалить этот клон",
  "databases.versionUpgradeGoToOriginal": "К исходной базе данных",
  "databases.metaDatabaseName": "База данных",
  "databases.metaDatabaseUser": "Пользователь",
  "databases.metaStorage": "Хранилище",
  "databases.diskAutoscalingLabel": "Автомасштабирование диска",
  "databases.diskAutoscalingSize": "Сейчас {current} ГБ · максимум {cap} ГБ",
  "databases.diskAutoscalingHint":
    "При заполнении на 90% хранилище увеличивается на 50% с округлением вверх до 5 ГБ. Увеличение необратимо и выполняется не чаще одного раза в 6 часов.",
  "databases.diskAutoscalingCurrentSize": "Сейчас {current} ГБ",
  "databases.diskAutoscalingPlanUnsupported":
    "Этот тариф не поддерживает автомасштабирование диска. Существующую настройку можно отключить.",
  "databases.diskAutoscalingEnabled": "Автомасштабирование диска включено.",
  "databases.diskAutoscalingDisabled": "Автомасштабирование диска отключено.",
  "databases.diskAutoscalingError":
    "Не удалось обновить автомасштабирование диска. Попробуйте ещё раз.",
  "databases.metaHighAvailability": "Высокая доступность",
  "databases.metaPublic": "Публичный доступ",
  "databases.metaExternalHost": "Внешний хост",
  "databases.metaCreated": "Создана",
  "databases.metaExpires": "Истекает",
  "databases.expirySoon":
    "Срок действия этой бесплатной базы данных истекает {expiresAt}, после чего она перестанет работать.",
  "databases.expiryExpired":
    "Срок действия этой бесплатной базы данных истёк, она приостановлена. Она и её данные будут удалены {deleteAt}.",
  "databases.expiryUpgrade": "Перейти на платный тариф",
  "databases.expiryHintSoon": "Скоро истекает",
  "databases.expiryHintExpired": "Истекла",
  "databases.statusReasonFreeExpired":
    "Срок действия этой бесплатной базы данных истёк. Перейдите на платный тариф, чтобы восстановить её.",
  "databases.statusReasonStorageFull":
    "База данных превысила лимит хранилища и была приостановлена, чтобы не допустить потери данных. Возобновите её, а затем в течение 30 минут увеличьте её хранилище, иначе она будет снова приостановлена.",
  "databases.statusReasonStorageFullUnavailable":
    "В базе данных закончилось место в хранилище, и она не может запуститься. Увеличьте её хранилище, иначе она будет приостановлена, чтобы не допустить потери данных.",
  "databases.yes": "Да",
  "databases.no": "Нет",
  "databases.connTitle": "Подключения",
  "databases.connDescription":
    "Строки подключения и пароль базы данных. Показываются только по запросу, автоматически никогда.",
  "databases.connReveal": "Показать данные подключения",
  "databases.connHide": "Скрыть данные подключения",
  "databases.connLogicalReplicationTitle": "Логическая репликация",
  "databases.connLogicalReplicationBody":
    "По умолчанию выключена. В рабочем пространстве Pro и выше база данных с хранилищем не меньше 10 ГБ может публиковать изменения для подписчиков внутри bex и за его пределами. Чтобы включить её, {support} и укажите ID этой базы данных, учётные данные, с которыми подключаются подписчики, схемы, которые они читают, и нужно ли публиковать все таблицы. Затем создавайте публикации командой CREATE PUBLICATION … FOR TABLE от имени пользователя этой базы данных и подключайте подписчиков к внешнему URL, а не к URL пулера. Она также может подписаться на другую базу данных внутри bex или за его пределами: запросите это так же, указав учётные данные, которые создают подписки, и выполните CREATE SUBSCRIPTION, когда таблицы будут созданы (подписчику нужен PostgreSQL 16 или новее, поэтому сначала обновите более старую базу данных).",
  "databases.logicalReplicationRequestSubject":
    "Включить логическую репликацию для {id}",
  "databases.logicalReplicationRequestBody":
    "Пожалуйста, включите логическую репликацию для этой базы данных.\n\nID базы данных: {id}\nИздатель, подписчик или оба:\nРоль, с которой подключаются подписчики (или которая создаёт подписки):\nСхемы, которые читают подписчики:\nПубликовать все таблицы? (да или нет; если нет, какие):\n",
  "databases.connPassword": "Пароль",
  "databases.connShowPassword": "Показать пароль",
  "databases.connHidePassword": "Скрыть пароль",
  "databases.connInternal": "Внутренняя строка подключения",
  "databases.connExternal": "Внешняя строка подключения",
  "databases.connReplicaInternal":
    "Внутренняя строка подключения, реплика для чтения {name}",
  "databases.connReplicaExternal":
    "Внешняя строка подключения, реплика для чтения {name}",
  "databases.connPsql": "Команда psql",
  "databases.connCaLabel": "Сертификат CA сервера",
  "databases.connCaDownload": "Скачать сертификат CA",
  "databases.connCaHelp":
    "Внешние подключения проверяют сертификат этой базы данных по её закрытому серверному CA (sslmode=verify-full по-прежнему обязателен). Скачайте {file}, затем укажите клиенту путь к сохранённому файлу: для команды psql или внешней строки подключения добавьте в начало:",
  "databases.connCaSnippet":
    "Пример префикса переменной окружения, указывающей на скачанный CA",
  "databases.connCertPendingTitle":
    "Публично доверенный сертификат выпускается",
  "databases.connCertPendingBody":
    "Публично доверенный сертификат выпускается (обычно несколько минут). До этого подключайтесь с CA ниже или с sslmode=require. После выпуска внешнему URL CA не нужен, как на Render; скройте и покажите снова, чтобы обновить.",
  "databases.connCertFailedTitle":
    "Публично доверенный сертификат ещё не выпущен",
  "databases.connCertFailedBody":
    "Не удалось выпустить публично доверенный сертификат этой базы данных, и bex повторяет попытку автоматически. Пока что работает способ с CA: подключайтесь с CA ниже или с sslmode=require.",
  "databases.connErrorTitle": "Не удалось загрузить данные подключения",
  "databases.connErrorBody":
    "Возможно, база данных ещё создаётся или у вас нет прав на просмотр её учётных данных.",
  "databases.copied": "Скопировано в буфер обмена",
  "databases.copyError": "Не удалось скопировать в буфер обмена",
  "databases.loading": "Загрузка…",
  "databases.dangerDelete": "Удалить базу данных",
  "databases.dangerRestart": "Перезапустить базу данных",
  "databases.dangerSuspend": "Приостановить базу данных",
  "databases.dangerResume": "Возобновить базу данных",
  "databases.actionSuspend": "Приостановить",
  "databases.actionResume": "Возобновить",
  "databases.actionRestart": "Перезапустить",
  "databases.suspendConfirmBody":
    "Вы уверены, что хотите приостановить эту базу данных?",
  "databases.suspendConfirmDetail":
    "Подтвердите, что хотите приостановить {name}. Вычисления останавливаются, и база данных становится недоступной, но её данные сохраняются. Возобновите её в любой момент, чтобы вернуть в работу.",
  "databases.suspendConfirmReplicas_one":
    "Это действие также приостановит связанную реплику для чтения.",
  "databases.suspendConfirmReplicas_few":
    "Это действие также приостановит связанные реплики для чтения.",
  "databases.suspendConfirmReplicas_many":
    "Это действие также приостановит связанные реплики для чтения.",
  "databases.suspendConfirmReplicas_other":
    "Это действие также приостановит связанные реплики для чтения.",
  "databases.restartConfirmTitle": "Перезапустить {name}?",
  "databases.restartConfirmBody":
    "Основной инстанс будет перезапущен. Подключения ненадолго прервутся, пока он возвращается в работу.",
  "databases.toastSuspendSuccess": "Приостановка {name}…",
  "databases.toastResumeSuccess": "Возобновление {name}…",
  "databases.toastRestartSuccess": "Перезапуск {name}…",
  "databases.toastLifecycleError":
    "Не удалось выполнить действие для {name}. Попробуйте ещё раз.",
  "databases.recoveryDescription":
    "Восстановление на момент времени и резервные копии. Восстановление всегда создаёт новую базу данных, а эта никогда не изменяется.",
  "databases.recoveryDisabled":
    "Для этого тарифа резервное копирование не включено, поэтому восстановление недоступно. Перейдите на тариф с резервными копиями, чтобы включить восстановление на момент времени.",
  "databases.recoveryStoreUnavailable":
    "Резервные копии недоступны, так как не удалось настроить хранилище резервных копий этой базы данных, поэтому восстановление сейчас недоступно.",
  "databases.recoveryUnavailable":
    "Не удалось прочитать данные о восстановлении. Попробуйте ещё раз.",
  "databases.recoveryEarliest": "Самая ранняя точка восстановления",
  "databases.recoveryWindowRange":
    "Базу можно восстановить на любой момент с этой точки и до момента десять минут назад.",
  "databases.recoveryWindowNotEstablished": "Ещё не определена",
  "databases.recoveryRestore": "Восстановить в новый инстанс",
  "databases.recoveryRestoreUnavailable":
    "Восстановление станет доступно после появления первой точки восстановления.",
  "databases.recoveryCreateExport": "Создать экспорт",
  "databases.recoveryBackups": "Резервные копии",
  "databases.recoveryNoBackups": "Резервных копий пока нет.",
  "databases.recoveryBackupStatusPending": "Ожидает",
  "databases.recoveryBackupStatusRunning": "Выполняется",
  "databases.recoveryBackupStatusCompleted": "Завершена",
  "databases.recoveryBackupStatusFailed": "Не удалась",
  "databases.recoveryExportScope":
    "Экспорт содержит только базу данных {database}. Другие базы данных, созданные в этом инстансе, не включаются.",
  "databases.recoveryExports": "Экспорты",
  "databases.recoveryNoExports": "Экспортов пока нет.",
  "databases.recoveryDownloadExport": "Скачать",
  "databases.recoveryDownloadUnavailable":
    "Этот экспорт больше недоступен для скачивания.",
  "databases.recoveryDownloadError":
    "Не удалось получить ссылку для скачивания. Повторите попытку.",
  "databases.recoveryExportInProgress": "Экспорт уже выполняется.",
  "databases.recoveryExportSuspended":
    "Эта база данных приостановлена. Возобновите её, чтобы создать экспорт.",
  "databases.recoveryExportNotAvailable":
    "Чтобы создать экспорт, база данных должна быть доступна.",
  "databases.recoveryExportTooLarge":
    "Экспорт отключён для баз данных с использованием диска более 1 ТБ.",
  "databases.recoveryExportPreparing": "Экспорт ещё готовится.",
  "databases.recoveryExportExpired":
    "Срок действия этого экспорта истёк, его файл удалён.",
  "databases.recoveryExportUnavailable":
    "Этот экспорт недоступен для скачивания.",
  "databases.recoveryExportFailure": "Экспорт не удался: {reason}",
  "databases.recoveryExportStatusCreated": "Создан",
  "databases.recoveryExportStatusRunning": "Выполняется",
  "databases.recoveryExportStatusAvailable": "Доступен",
  "databases.recoveryExportStatusFailed": "Не удался",
  "databases.recoveryExportStatusExpiring": "Скоро истекает",
  "databases.recoveryExportStatusExpired": "Истёк",
  "databases.recoveryRestoreTitle": "Восстановить в новую базу данных",
  "databases.recoveryRestoreBody":
    "Создайте новую базу данных, восстановленную из резервных копий этой. Источник остаётся нетронутым.",
  "databases.recoveryRestoreName": "Название новой базы данных",
  "databases.recoveryRestoreTime": "Момент времени (необязательно)",
  "databases.recoveryRestoreTimeHint":
    "Оставьте пустым, чтобы восстановить последнюю доступную точку.",
  "databases.recoveryRestoreTimeZone":
    "Время указано в вашем часовом поясе ({zone}).",
  "databases.recoveryRestoreTimeOutOfWindow":
    "Выберите время между самой ранней точкой восстановления и моментом десять минут назад.",
  "databases.recoveryRetentionWindow_one":
    "На тарифе {plan} базу можно восстановить на любой момент за последний {count} день.",
  "databases.recoveryRetentionWindow_few":
    "На тарифе {plan} базу можно восстановить на любой момент за последние {count} дня.",
  "databases.recoveryRetentionWindow_many":
    "На тарифе {plan} базу можно восстановить на любой момент за последние {count} дней.",
  "databases.recoveryRetentionWindow_other":
    "На тарифе {plan} базу можно восстановить на любой момент за последние {count} дня.",
  "databases.recoveryRetentionUpgrade_one": "На {plan} — {count} день.",
  "databases.recoveryRetentionUpgrade_few": "На {plan} — {count} дня.",
  "databases.recoveryRetentionUpgrade_many": "На {plan} — {count} дней.",
  "databases.recoveryRetentionUpgrade_other": "На {plan} — {count} дня.",
  "databases.recoveryRestoreConfirm": "Начать восстановление",
  "databases.recoveryCopySettings": "Скопировать текущие настройки?",
  "databases.recoveryCopySettingsYes": "Да",
  "databases.recoveryCopySettingsYesHint":
    "Новая база данных использует тариф и окружение этой базы данных.",
  "databases.recoveryCopySettingsNo": "Нет",
  "databases.recoveryCopySettingsNoHint":
    "Выберите тариф и окружение для новой базы данных.",
  "databases.recoveryAllowListCopied":
    "Список разрешённых IP-адресов всегда копируется из этой базы данных.",
  "databases.recoveryCustomize": "Настроить восстановление",
  "databases.recoveryCustomizeBody":
    "Выберите тариф и окружение новой базы данных. Тарифы ниже тарифа этой базы данных не предлагаются.",
  "databases.recoveryCustomizePlan": "Тариф",
  "databases.recoveryCustomizeEnvironmentPick": "Выберите окружение",
  "databases.recoveryCustomizeProjectPick": "Выберите проект",
  "databases.recoveryCustomizeBack": "Назад",
  "databases.recoveryCustomizeSourceUnavailable":
    "Не удалось прочитать настройки этой базы данных.",
  "databases.recoveryExportStarted": "Экспорт запущен.",
  "databases.recoveryExportError":
    "Не удалось запустить экспорт. Попробуйте ещё раз.",
  "databases.recoveryRestoreStarted": "Восстановление в {name}…",
  "databases.recoveryRestoreError":
    "Не удалось выполнить восстановление. Попробуйте ещё раз.",
  "databases.credentialsTitle": "Ротация учётных данных",
  "databases.credentialsDescription":
    "Создайте новые {credentials} и удалите старые, когда будете готовы.",
  "databases.credentialsDescriptionLink": "учётные данные по умолчанию",
  "databases.credentialsUnusableTitle": "Учётные данные",
  "databases.credentialsUntilReady": "Недоступно, пока база данных не готова",
  "databases.credentialsUnread":
    "Не удалось загрузить эти учётные данные. Обновите страницу, чтобы попробовать ещё раз.",
  "databases.networkingTitle": "Сеть",
  "databases.accessAllowListHint":
    "Сохранение правил CIDR включает внешний доступ для подходящих исходных IP. Сохранение пустого списка блокирует внешние подключения. Внутренний доступ не меняется. Правила действуют и для запросов через MCP-сервер: в ответе на отклонённый запрос указан адрес, который нужно добавить.",
  "databases.accessAllowListInternalOnly":
    "Внешние подключения отключены. Сохраните одно или несколько правил IP, чтобы включить доступ.",
  "databases.accessAllowListEmpty":
    "Правил IP нет. Сохраните пустой список, чтобы заблокировать внешние подключения.",
  "databases.accessAllowListAdd": "Добавить",
  "databases.accessAllowListDescription": "Описание (необязательно)",
  "databases.accessAllowListCIDR": "Новый блок CIDR",
  "databases.accessAllowListCIDRRule": "Блок CIDR для правила {number}",
  "databases.accessAllowListDescriptionLabel": "Описание нового правила",
  "databases.accessAllowListDescriptionRule": "Описание для правила {number}",
  "databases.accessAllowListRemove": "Удалить {cidr}",
  "databases.accessAllowListMoveUp": "Переместить {cidr} выше",
  "databases.accessAllowListMoveDown": "Переместить {cidr} ниже",
  "databases.accessAllowListInvalid":
    "Введите уникальные корректные блоки CIDR IPv4 или IPv6.",
  "databases.accessAllowListSave": "Сохранить список",
  "databases.accessAllowListSaved": "Список обновлён.",
  "databases.accessAllowListError":
    "Не удалось сохранить список. Попробуйте ещё раз.",
  "databases.accessCredentialDefault": "По умолчанию",
  "databases.accessCredentialAdd": "Новые учётные данные по умолчанию",
  "databases.accessCredentialName": "Имя пользователя",
  "databases.accessCredentialNamePlaceholder":
    "генерируется случайно, если не указано",
  "databases.accessCredentialNameTooLong":
    "Имя пользователя не может быть длиннее {max} символов.",
  "databases.accessCredentialNameInvalid":
    "Используйте только строчные буквы, цифры и символы подчёркивания; имя должно начинаться с буквы или подчёркивания.",
  "databases.accessCredentialNameTaken":
    "Такое имя пользователя уже существует.",
  "databases.accessCredentialCreateTitle": "Новые учётные данные по умолчанию",
  "databases.accessCredentialCreateWarning":
    "Сервисы под управлением Blueprint, ссылающиеся на строку подключения этой базы данных, перейдут на новые учётные данные по умолчанию после следующей синхронизации своего Blueprint.",
  "databases.accessCredentialCreateBody":
    "Задайте для учётных данных уникальное имя пользователя, например {example}. Это необязательно.",
  "databases.accessCredentialCreateConfirm": "Создать учётные данные",
  "databases.accessCredentialDelete": "Удалить {name}",
  "databases.accessCredentialDeleteBody": "Эти учётные данные будут {deleted}.",
  "databases.accessCredentialDeleteBodyDeleted":
    "удалены без возможности восстановления",
  "databases.accessCredentialDeleteImpact":
    "Сервисы, использующие эти учётные данные, могут потерять возможность подключаться к вашей базе данных, и в их работе возможны перебои.",
  "databases.credentialOpenConnections": "Открытые подключения",
  "databases.credentialCreated": "Создано",
  "databases.credentialPasswordDefault":
    "Этот пароль можно найти в разделе «{section}».",
  "databases.credentialPasswordOther": "Этот пароль нельзя показать.",
  "databases.accessCredentialError":
    "Не удалось создать эти учётные данные. Обновите страницу и попробуйте ещё раз.",
  "databases.accessCredentialDeleted": "Отзыв {name} запрошен.",
  "databases.accessCredentialDeleteError":
    "Не удалось удалить учётные данные {name}. Обновите страницу и попробуйте ещё раз.",
  "databases.connPooledInternal": "Внутреннее подключение через пул",
  "databases.poolerPlanUnsupported":
    "Этот тариф не поддерживает пул подключений. Выберите тариф с такой поддержкой, прежде чем включать пулер.",
  "databases.connPooledExternal": "Внешнее подключение через пул",
  "databases.connPooledReplicaInternal":
    "Внутреннее подключение через пул, реплика для чтения {name}",
  "databases.connPooledReplicaExternal":
    "Внешнее подключение через пул, реплика для чтения {name}",
  "databases.connPoolerStarting":
    "Пул подключений запускается. Когда PgBouncer будет готов, снова откройте данные подключения, чтобы получить строки подключения через пул.",
  "databases.poolerToggleLabel": "Пул подключений",
  "databases.poolerHint":
    "Запускайте пул подключений (PgBouncer) рядом с вашим экземпляром. Его строки подключения находятся в разделе «Подключения».",
  "databases.poolerEnableBody":
    "Прямые подключения не затрагиваются: существующие клиенты продолжают использовать их, пока вы не переведёте их на строку подключения через пул. Строки подключения через пул появятся в разделе «Подключения», когда PgBouncer будет готов.",
  "databases.poolerDisableBody":
    "Прямые подключения не затрагиваются. Строки подключения через пул перестанут работать, поэтому сначала переведите использующих их клиентов на прямую строку подключения.",
  "databases.poolerEnableConfirm": "Включить пул подключений",
  "databases.poolerDisableConfirm": "Отключить пул подключений",
  "databases.poolerEnableSuccess": "Пул подключений для {name} включается.",
  "databases.poolerDisableSuccess": "Пул подключений для {name} отключается.",
  "databases.poolerEnableError":
    "Не удалось включить пул подключений для {name}.",
  "databases.poolerDisableError":
    "Не удалось отключить пул подключений для {name}.",
  "databases.haTitle": "Высокая доступность",
  "databases.haDescription":
    "Реплицируемый кластер с автоматическим переключением при сбое. Когда функция включена, резервный инстанс берёт нагрузку на себя, если основной недоступен в течение 30 секунд.",
  "databases.haStatus": "Статус",
  "databases.haEnabled": "Включена",
  "databases.haDisabled": "Отключена",
  "databases.haFailover": "Запустить переключение",
  "databases.haFailoverConfirmTitle": "Запустить переключение для {name}?",
  "databases.haFailoverConfirmBody":
    "Резервный инстанс станет основным. Во время переключения подключения ненадолго прервутся. Переключение при исправном основном инстансе почти никогда не приводит к потере данных, но изменения, внесённые в основной инстанс за последние несколько секунд до переключения, могут быть потеряны.",
  "databases.haFailoverCancel": "Отмена",
  "databases.haFailoverConfirm": "Запустить переключение",
  "databases.haFailoverSuccess": "Переключение для {name} запущено.",
  "databases.haFailoverError":
    "Не удалось запустить переключение для {name}. Попробуйте ещё раз.",
  "databases.haReadReplicas": "Реплики для чтения",
  "databases.haReadReplicasEmpty": "Именованных реплик для чтения нет.",
  "databases.haReplicaInternal": "Внутренний",
  "databases.haReplicaExternal": "Внешний",
  "databases.haAddReplica": "Добавить реплику для чтения",
  "databases.haAddReplicaTitle": "Добавить реплику для чтения",
  "databases.haAddReplicaBody":
    "Реплика для чтения — это отдельный оплачиваемый инстанс, который получает данные от основного и обрабатывает запросы только на чтение по собственному адресу.",
  "databases.haReplicaNameLabel": "Название",
  "databases.haReplicaNameHint":
    "Строчные буквы, цифры и дефисы, до {max} символов. Название становится частью имени хоста реплики.",
  "databases.haReplicaNameInvalid":
    "Используйте от 1 до {max} строчных букв, цифр или дефисов; имя должно начинаться и заканчиваться буквой или цифрой.",
  "databases.haReplicaNameDuplicate":
    "У этой базы данных уже есть реплика для чтения с названием {name}.",
  "databases.haAddReplicaSubmit": "Добавить реплику",
  "databases.haAddReplicaSuccess": "Реплика для чтения {name} создаётся.",
  "databases.haAddReplicaError":
    "Не удалось добавить реплику для чтения {name}.",
  "databases.haRemoveReplica": "Удалить",
  "databases.haRemoveReplicaTitle": "Удалить реплику для чтения {name}?",
  "databases.haRemoveReplicaBody":
    "Её инстанс будет удалён, а строки подключения перестанут работать. Основной инстанс не затрагивается.",
  "databases.haRemoveReplicaConfirm": "Удалить реплику",
  "databases.haRemoveReplicaSuccess": "Реплика для чтения {name} удаляется.",
  "databases.haRemoveReplicaError":
    "Не удалось удалить реплику для чтения {name}.",
  "databases.haReplicaPlanUnsupported":
    "Реплики для чтения недоступны на тарифе этой базы данных.",
  "databases.haReplicaLimitReached":
    "У этой базы данных максимальное число реплик для чтения: {max}.",
  "databases.haReplicaStorageTooSmall":
    "Для реплик для чтения нужно минимум {min} ГБ хранилища; у этой базы данных {current} ГБ.",
  "databases.haNotEnabled":
    "Высокая доступность для этой базы данных не включена.",
  "databases.haPlanUnsupported":
    "Для высокой доступности нужен тариф минимум с 1 CPU. Тариф этой базы данных её не поддерживает.",
  "databases.haToggleLabel": "Высокая доступность",
  "databases.haStarting":
    "Резервный инстанс запускается на другом узле. Переключение станет доступно, когда он будет готов.",
  "databases.haStopping":
    "Высокая доступность отключается. Резервный инстанс удаляется.",
  "databases.haEnableTitle": "Включить высокую доступность для {name}?",
  "databases.haEnableBody":
    "Для включения HA требуется перезапуск базы данных. База данных будет временно недоступна (обычно менее пяти минут). Затем резервный инстанс работает в том же дата-центре, что и основной, на другом узле. У него тот же вычислительный план и то же хранилище, что и у основного; он автоматически берёт нагрузку на себя, если основной недоступен в течение 30 секунд, и оплачивается так же, как основной.",
  "databases.haEnablePrice": "Резервный инстанс добавит {price}.",
  "databases.haEnableConfirm": "Включить HA",
  "databases.haDisableTitle": "Отключить высокую доступность для {name}?",
  "databases.haDisableBody":
    "Резервный инстанс удаляется. Если основной откажет, база данных будет недоступна до восстановления.",
  "databases.haDisableConfirm": "Отключить высокую доступность",
  "databases.haEnableSuccess": "Высокая доступность для {name} включается.",
  "databases.haDisableSuccess": "Высокая доступность для {name} отключается.",
  "databases.haEnableError":
    "Не удалось включить высокую доступность для {name}.",
  "databases.haDisableError":
    "Не удалось отключить высокую доступность для {name}.",
  "databases.planPickerHAUnsupported":
    "{name} не поддерживает высокую доступность (нужно минимум 1 CPU). Сначала отключите высокую доступность.",
  "databases.planPickerStorageUnsupported":
    "{name} допускает до {max} ГБ хранилища. У этой базы данных {current} ГБ, и уменьшить их нельзя. Выберите тариф с достаточным объёмом хранилища.",
  "databases.planPickerReplicasUnsupported":
    "Лимит реплик для чтения на {name}: {max}. У этой базы данных их {current}.",
  "databases.planPickerAutoscalingUnsupported":
    "{name} не поддерживает автомасштабирование диска. Сначала отключите автомасштабирование диска.",
  "databases.planPickerPoolerUnsupported":
    "{name} не поддерживает пул подключений. Сначала отключите пулер.",
  "databases.planTitle": "Тариф вычислений",
  "databases.planDescription":
    "Измените тариф вычислений. База данных без резервного инстанса перезапускается для применения изменения и будет недоступна минуту-две. Ваши данные сохраняются.",
  "databases.planPickerSave": "Сохранить",
  "databases.planPickerCancel": "Отмена",
  "databases.reviewComputeLead":
    "Проверьте выбранные параметры вычислений и хранилища.",
  "databases.reviewStorageLead": "Проверьте выбранный объём хранилища.",
  "databases.reviewEditHighAvailability": "Изменить высокую доступность",
  "databases.reviewReplicaCount_one": "{count} реплика",
  "databases.reviewReplicaCount_few": "{count} реплики",
  "databases.reviewReplicaCount_many": "{count} реплик",
  "databases.reviewReplicaCount_other": "{count} реплики",
  "databases.reviewStorageInstances_one": "{size} ГБ (x{count} инстанс)",
  "databases.reviewStorageInstances_few": "{size} ГБ (x{count} инстанса)",
  "databases.reviewStorageInstances_many": "{size} ГБ (x{count} инстансов)",
  "databases.reviewStorageInstances_other": "{size} ГБ (x{count} инстанса)",
  "databases.reviewUnavailableSeconds":
    "Во время обновления база данных будет недоступна несколько секунд.",
  "databases.reviewUnavailableMinutes":
    "Во время обновления база данных будет недоступна несколько минут.",
  "databases.reviewUnavailableReplicasSeconds":
    "Во время обновления база данных и её реплики будут недоступны несколько секунд.",
  "databases.reviewUnavailableReplicasMinutes":
    "Во время обновления база данных и её реплики будут недоступны несколько минут.",
  "databases.reviewUpdateCompute": "Обновить вычисления",
  "databases.reviewUpdateStorage": "Обновить хранилище",
  "databases.planPickerSuccess": "Обновление тарифа до {name}…",
  "databases.planPickerError": "Не удалось обновить тариф. Попробуйте ещё раз.",
  "databases.storageTitle": "Хранилище",
  "databases.storageSize": "{size} ГБ",
  "databases.storageFixed":
    "У бесплатных баз данных фиксированное хранилище. Перейдите на платный тариф, чтобы увеличить его.",
  "databases.storageAlmostFull":
    "База данных почти заполнена. Это может привести к ошибкам чтения и записи и помешать автоматическому резервному копированию. Попробуйте освободить место в базе данных или {action}.",
  "databases.storageAlmostFullIncrease": "увеличить её хранилище",
  "databases.storageAlmostFullUpgrade":
    "перейти на тариф вычислений с большим объёмом хранилища",
  "databases.storageAlmostFullSupport":
    "{support}, чтобы создать индивидуальный тариф вычислений",
  "databases.storageFullUpgrade":
    "перейти на платный тариф и увеличить её хранилище",
  "databases.storageFullTitle":
    "База данных приостановлена: хранилище заполнено",
  "databases.storageFullSuspended":
    "База данных превысила лимит хранилища и была приостановлена, чтобы не допустить потери данных. Нажмите {resume} внизу этой страницы. После этого у вас есть 30 минут, чтобы {action}, иначе она будет снова приостановлена.",
  "databases.storageFullUnavailableTitle":
    "База данных недоступна: хранилище заполнено",
  "databases.storageFullUnavailable":
    "В базе данных закончилось место в хранилище, и она не может запуститься. Чтобы её не приостановили, нужно {action}.",
  "databases.recoveryFailedTitle": "Восстановление не удалось",
  "databases.recoveryFailedDelete":
    "Кнопка {delete} находится внизу этой страницы. Исходная база данных и её резервные копии не меняются.",
  "databases.storageEdit": "Изменить",
  "databases.storageEditAria": "Изменить хранилище",
  "databases.storageEditTitle": "Изменить хранилище для {name}",
  "databases.storageEditBody":
    "Введите любое число, кратное {step} ГБ и превышающее текущие {current} ГБ. После увеличения хранилище нельзя уменьшить.",
  "databases.storageEditLabel": "Хранилище (ГБ)",
  "databases.storageCooldownLead":
    "Хранилище недавно увеличили, повторное увеличение возможно",
  "databases.storageEditStep": "Введите целое число, кратное {step} ГБ.",
  "databases.storageEditNotGreater":
    "Введите значение больше текущих {current} ГБ. Хранилище нельзя уменьшить.",
  "databases.storageEditTooLarge": "{name} допускает до {max} ГБ хранилища.",
  "databases.storageEditSave": "Сохранить",
  "databases.storageEditSuccess": "Увеличение хранилища до {size} ГБ…",
  "databases.storageEditError":
    "Не удалось обновить хранилище. Попробуйте ещё раз.",
  "databases.nameEdit": "Изменить название базы данных",
  "databases.nameDescription":
    "Измените отображаемое название. ID базы данных и все данные подключения остаются прежними.",
  "databases.nameSuccess": "База данных переименована в {name}.",
  "databases.nameError":
    "Не удалось переименовать базу данных. Попробуйте ещё раз.",
  "databases.nameConflict":
    "База данных с таким названием уже существует в этом рабочем пространстве.",
  "databases.nameInvalid":
    "Введите название длиной до 100 символов без переводов строк и управляющих символов.",
  "databases.replicaNameDescription": "Уникальное название вашей базы данных.",
  "databases.replicaNameConflict":
    "У этого Postgres уже есть реплика для чтения с таким названием.",
  "databases.insightsTitle": "Аналитика",
  "databases.insightsDescription":
    "Данные о процессах, производительности запросов, хранилище и конфигурации в реальном времени.",
  "databases.insightsRefresh": "Обновить аналитику",
  "databases.insightsUnavailable":
    "Недоступно: не удалось прочитать эти данные.",
  "databases.insightsSuspended":
    "Эта база данных приостановлена. Возобновите её, чтобы увидеть аналитику.",
  "databases.insightsCreating":
    "Эта база данных ещё создаётся. Аналитика появится, когда она станет доступной.",
  "databases.insightsRecovering":
    "Эта база данных ещё восстанавливается. Аналитика появится, когда она станет доступной.",
  "databases.insightsRecoveryFailed":
    "Восстановление этой базы данных не удалось, поэтому аналитики нет. Удалите её и запустите новое восстановление из исходной базы данных.",
  "databases.insightsUpgrading":
    "Выполняется офлайн-обновление PostgreSQL. Аналитика вернётся, когда база данных станет доступной.",
  "databases.insightsRestarting":
    "Эта база данных перезапускается. Аналитика появится, когда она станет доступной.",
  "databases.insightsSizeTitle": "Хранилище",
  "databases.insightsNoSizes": "Данных о размерах пока нет.",
  "databases.insightsProcessesTitle": "Активные процессы",
  "databases.insightsNoProcesses": "Активных процессов нет.",
  "databases.insightsTopQueriesTitle": "Самые затратные запросы",
  "databases.insightsNoTopQueries":
    "Запросов пока нет. Здесь появятся инструкции, которые выполняют ваше приложение и консоль SQL.",
  "databases.insightsQueryHidden": "Скрыто",
  "databases.insightsMaskedNote":
    "Некоторые строки принадлежат другим ролям базы данных, поэтому PostgreSQL скрывает их SQL в этом представлении. Всё остальное в строке настоящее.",
  "databases.insightsTableScansTitle": "Сканирования таблиц",
  "databases.insightsNoTableScans":
    "Статистики сканирования пользовательских таблиц пока нет.",
  "databases.insightsParamsDeclaredValue": "Заданное значение",
  "databases.insightsParamsObservedValue": "Наблюдаемое значение",
  "databases.insightsParamsObservedHint":
    "Текущее значение; оно не подтверждает, что запрошенное значение применено.",
  "databases.insightsParamsNotObserved":
    "Запрошенное переопределение не наблюдается. Возможно, оно ещё не применено или недопустимо.",
  "databases.insightsParamsObservationUnavailable":
    "Сейчас не удаётся проверить это переопределение.",
  "databases.insightsParamsTitle": "Переопределения параметров",
  "databases.insightsParamsDescription":
    "Настройки, заданные для этой базы данных до отмены переопределений параметров. Они по-прежнему действуют, но изменить их здесь больше нельзя; задавайте значения по умолчанию для сеанса через ALTER DATABASE … SET в консоли SQL.",
  "databases.insightsEffectiveParamsTitle": "Параметры не по умолчанию",
  "databases.insightsEffectiveParamsDescription":
    "Все действующие сейчас настройки, отличающиеся от значений по умолчанию, включая управляемые платформой. Только для чтения.",
  "databases.insightsNoParams": "Все параметры имеют значения по умолчанию.",
  "databases.insightsColTable": "Таблица",
  "databases.insightsColRelation": "Таблица или индекс",
  "databases.insightsIndexOn": "индекс таблицы {table}",
  "databases.insightsColSize": "Размер",
  "databases.insightsColUser": "Пользователь",
  "databases.insightsColState": "Состояние",
  "databases.insightsColDuration": "Длительность",
  "databases.insightsColQuery": "Запрос",
  "databases.insightsColCalls": "Вызовы",
  "databases.insightsColTotalTime": "Общее время",
  "databases.insightsColMeanTime": "Среднее время",
  "databases.insightsColSeqScans": "Послед. сканирования",
  "databases.insightsColIdxScans": "Индексные сканирования",
  "databases.insightsColLiveRows": "Активные строки",
  "databases.insightsColParam": "Параметр",
  "databases.insightsColSetting": "Значение",
  "databases.insightsColSource": "Источник",
  "databases.sqlTitle": "Консоль SQL",
  "databases.sqlDescription":
    "Выполните одну инструкцию SQL в этой базе данных. Результаты ограничены 500 строками, а запросы прерываются по тайм-ауту через 10 секунд.",
  "databases.sqlEditorLabel": "SQL-запрос",
  "databases.sqlShortcut": "Нажмите Ctrl+Enter или ⌘+Enter для запуска",
  "databases.sqlCreating":
    "Эта база данных ещё создаётся. SQL заработает, когда она станет доступной; ваш запрос и история сохраняются.",
  "databases.sqlRecovering":
    "Эта база данных ещё восстанавливается. SQL заработает, когда она станет доступной; ваш запрос и история сохраняются.",
  "databases.sqlRecoveryFailed":
    "Восстановление этой базы данных не удалось, поэтому она не может выполнять SQL. Удалите её и запустите новое восстановление из исходной базы данных.",
  "databases.sqlUpgrading":
    "Выполняется офлайн-обновление PostgreSQL. SQL заработает снова, когда база данных станет доступной; ваш запрос и история сохраняются.",
  "databases.sqlRestarting":
    "Эта база данных перезапускается. Дождитесь, пока она станет доступной, чтобы выполнять SQL; ваш запрос и история сохраняются.",
  "databases.sqlSuspended":
    "Эта база данных приостановлена. Возобновите её, чтобы выполнять SQL; ваш запрос и история сохраняются.",
  "databases.sqlRun": "Выполнить запрос",
  "databases.sqlRunning": "Выполняется…",
  "databases.sqlUnknownError":
    "Не удалось выполнить запрос. Попробуйте ещё раз.",
  "databases.sqlReturnedRows_one": "Возвращена {count} строка",
  "databases.sqlReturnedRows_few": "Возвращено {count} строки",
  "databases.sqlReturnedRows_many": "Возвращено {count} строк",
  "databases.sqlReturnedRows_other": "Возвращено {count} строки",
  "databases.sqlAffectedRows_one": "Затронута {count} строка",
  "databases.sqlAffectedRows_few": "Затронуто {count} строки",
  "databases.sqlAffectedRows_many": "Затронуто {count} строк",
  "databases.sqlAffectedRows_other": "Затронуто {count} строки",
  "databases.sqlTruncated": "Результат ограничен {limit} строками",
  "databases.sqlNull": "NULL",
  "databases.sqlNullLabel": "SQL NULL (нет значения)",
  "databases.sqlNoRows": "Запрос не вернул строк.",
  "databases.sqlPrevious": "Назад",
  "databases.sqlNext": "Далее",
  "databases.sqlPage": "Страница {page} из {pages}",
  "databases.sqlHistory": "История запросов",
  "databases.sqlClearHistory": "Очистить",
  "databases.sqlNoHistory":
    "Здесь появятся запросы, выполненные в этом сеансе браузера.",
  "databases.sqlConfirmTitle":
    "Выполнить инструкцию, которая может изменить данные?",
  "databases.sqlConfirmDescription":
    "Эта инструкция не распознана как инструкция только для чтения. Она может изменить или удалить данные базы данных, и bex не сможет это отменить.",
  "databases.sqlConfirmCancel": "Отмена",
  "databases.sqlConfirmRun": "Выполнить инструкцию",
  // --- Sidebar and page headings (w3/m641) ---
  "databases.navInfo": "Информация",
  "databases.navLogs": "Логи",
  "databases.navMetrics": "Метрики",
  "databases.navPlan": "Тариф",
  "databases.navApps": "Приложения",
  "databases.navRecovery": "Восстановление",
  "databases.logsRangeLabel": "Период времени",
  "databases.logsLoading": "Загрузка логов базы данных…",
  "databases.logsEmptyTitle": "Логов базы данных пока нет",
  "databases.logsEmptyBody":
    "Здесь появится вывод Postgres за выбранный период.",
  "databases.fieldNameDescription": "Уникальное название инстанса Postgres.",
  "databases.fieldDatabaseNameDescription":
    "Имя базы (dbname) в Postgres, задаётся только при создании. Оставьте пустым, чтобы сгенерировать его.",
  "databases.fieldDatabaseUserDescription":
    "Пользователь Postgres, которому принадлежит база, задаётся только при создании. Оставьте пустым, чтобы сгенерировать его.",
  "databases.fieldPlanDescription":
    "Задайте память и CPU базы данных. Тариф вычислений можно сменить позже.",
  "databases.planPaymentAddTitle": "Добавьте способ оплаты",
  "databases.planPaymentUpdateTitle": "Обновите способ оплаты",
  "databases.planPaymentAddToUpgradeTitle":
    "Добавьте способ оплаты, чтобы повысить тариф",
  "databases.planPaymentUpdateToUpgradeTitle":
    "Обновите способ оплаты, чтобы повысить тариф",
  "databases.planPaymentHeldMessage":
    "База данных останется приостановленной, пока у рабочего пространства не будет действительной карты.",
  "databases.planPaymentInvalidMessage":
    "Карта рабочего пространства недействительна.",
  "databases.planPaymentResumeMessage":
    "Повышение тарифа возобновит работу этой базы данных.",
  "databases.planPaymentAddCard": "Добавить карту",
  "databases.planPaymentUpdateCard": "Обновить карту",
  "databases.planPickerAddCardAndSave": "Добавить карту и сохранить",
  "databases.planPickerUpdateCardAndSave": "Обновить карту и сохранить",
  "databases.planCardStepAddTitle": "Добавьте карту, чтобы повысить тариф",
  "databases.planCardStepUpdateTitle": "Обновите карту, чтобы повысить тариф",
  "databases.planCardStepDescription":
    "{name} — платный тариф. Далее вы проверите новую цену.",
  "databases.planCardStepWaiting":
    "Завершите в новой вкладке. Когда карта будет сохранена, здесь откроется проверка.",
  "databases.planPickerFree":
    "Бесплатные базы данных истекают через 30 дней и предназначены для тестирования и прототипирования.",
  "databases.fieldDiskDescription":
    "Ёмкость базы данных в ГБ. Позже её можно увеличить, но не уменьшить.",
  "databases.fieldDiskUnit": "ГБ",
  "databases.fieldVersionDescription":
    "Основная версия PostgreSQL, на которой работает база данных.",
  // --- Apps: admin apps (Render's Postgres Apps page, w4/m551) ---
  "databases.adminAppsDescription":
    "Разверните приложение для администрирования как веб-сервис в окружении этой базы данных, подключённое к ней по частной сети.",
  "databases.adminAppsErrorTitle": "Не удалось загрузить приложения",
  "databases.adminAppsErrorBody":
    "При загрузке приложений этой базы данных что-то пошло не так. Повторите попытку чуть позже.",
  "databases.adminAppPgAdminDescription":
    "Универсальное администрирование PostgreSQL. Управляйте схемами, таблицами и индексами. Выполняйте разовые запросы и смотрите их планы.",
  "databases.adminAppPgHeroDescription":
    "Панель производительности вашей базы данных. Следите за использованием ресурсов, анализируйте активные подключения и изучайте недавние запросы, чтобы найти узкие места.",
  "databases.adminAppDocs": "Документация",
  "databases.adminAppDeploy": "Развернуть приложение",
  "databases.adminAppOpen": "Открыть приложение",
  "databases.adminAppManage": "Управлять",
  "databases.adminAppDialogTitle": "Создать приложение {app}",
  "databases.adminAppDialogDescription":
    "Будет развёрнут новый веб-сервис в том же окружении, что и ваша база данных. Его можно настраивать как любой другой веб-сервис.",
  "databases.adminAppAuthentication": "Аутентификация",
  "databases.adminAppAuthenticationHint":
    "Мы автоматически сгенерировали имя пользователя и пароль для вашего экземпляра {app}. Их можно изменить ниже.",
  "databases.adminAppUsername": "Имя пользователя",
  "databases.adminAppPassword": "Пароль",
  "databases.adminAppShow": "Показать: {field}",
  "databases.adminAppHide": "Скрыть: {field}",
  "databases.adminAppMonthlyCharges": "Ежемесячные платежи",
  "databases.adminAppMonthlyChargesHint":
    "Экземпляры веб-сервисов оплачиваются пропорционально, посекундно. Ниже указаны только платежи за {app}.",
  "databases.adminAppBillingStarter": "Веб-сервис — экземпляр Starter",
  "databases.adminAppBillingFree": "Веб-сервис — экземпляр Free",
  "databases.adminAppBillingDisk": "Диск — {size} ГБ",
  "databases.adminAppBillingPrice": "${usd} / мес.",
  "databases.adminAppDeploySubmit": "Развернуть {app}",
  "databases.adminAppDeployed": "{app} развёрнут как {service}.",
  "databases.adminAppDeployError": "Не удалось создать приложение. Повторить?",
  "databases.adminAppPaymentRequired":
    "Добавьте способ оплаты в это рабочее пространство, чтобы развернуть {app}.",
  "databases.adminAppErrorTitle": "Ошибка",
  "databases.connectInternalTitle": "Внутренний URL базы данных",
  "databases.connectExternalTitle": "Внешний URL базы данных",
  "databases.connectCliTitle": "Команда PSQL",
  "databases.connectCertPendingBody":
    "Публично доверенный сертификат выпускается (обычно несколько минут). До этого подключайтесь с CA из карточки «{link}» на странице «Информация» или с sslmode=require. После выпуска внешнему URL CA не нужен, как на Render; откройте «Подключиться» снова, чтобы обновить.",
  "databases.connectCertFailedBody":
    "Не удалось выпустить публично доверенный сертификат этой базы данных, и bex повторяет попытку автоматически. Пока что работает способ с CA: подключайтесь с CA из карточки «{link}» на странице «Информация» или с sslmode=require.",
  "databases.datadogKeyLabel": "API-ключ Datadog",
  "databases.datadogKeyHelp":
    "API-ключ для отправки метрик в Datadog. Если он задан, включается мониторинг Datadog.",
  "databases.datadogSiteLabel": "Регион Datadog",
  "databases.datadogSiteHelp": "Ключ региона для отправки метрик в Datadog.",
  "databases.datadogSiteDefault": "{site} (по умолчанию)",
  "databases.datadogRecoveryHint":
    "Оставьте пустым, чтобы скопировать API-ключ и регион Datadog этой базы данных.",
  "databases.datadogConfigured": "Настроен",
  "databases.datadogNotConfigured": "Не настроен",
  "databases.datadogAddTitle": "Добавить API-ключ Datadog",
  "databases.datadogAddBody":
    "Интеграция с Datadog даст вам больше метрик о хосте и диске экземпляров Postgres.",
  "databases.datadogReadDocs": "Читать документацию",
  "databases.datadogKeyRequired": "Требуется API-ключ",
  "databases.datadogKeyTooLong":
    "datadogAPIKey должен содержать не более {max} символов",
  "databases.datadogAddErrorTitle": "Ошибка:",
  "databases.datadogAddError":
    "При добавлении API-ключа Datadog произошла ошибка.",
  "databases.datadogAddWarning":
    "Для включения Datadog нужно перезапустить экземпляр Postgres, что приведёт к кратковременному простою. Реплики тоже будут перезапущены.",
  "databases.datadogAddSubmit": "Включить Datadog",
  "databases.datadogRemoveTitle": "Удалить API-ключ Datadog",
  "databases.datadogRemoveBody": "Удаление API-ключа Datadog {restart}.",
  "databases.datadogRemoveRestart": "перезапустит базу данных",
  "databases.datadogRemoved": "API-ключ Datadog удалён.",
  "databases.datadogRemoveError":
    "При удалении API-ключа Datadog произошла ошибка.",
  "databases.replicaPrimary": "Основной инстанс",
  "databases.replicaPoolTooltip":
    "Реплики повторяют настройку основной базы данных. Чтобы изменить эту реплику, измените основной инстанс.",
  "databases.replicaInstanceTitle": "Инстанс Postgres",
  "databases.replicaComputePlan": "Тариф вычислений",
  "databases.replicaComputePlanNote":
    "Реплики следуют тарифу вычислений основной базы данных. Чтобы повысить тариф реплики, повысьте тариф основного инстанса.",
  "databases.replicaPlanNotice":
    "Реплики следуют тарифу основной базы данных. Чтобы повысить тариф реплики, {link}.",
  "databases.replicaPlanNoticeLink": "повысьте тариф основного инстанса",
  "databases.replicaRecoveryNotice":
    "Резервные копии создаются только для основных баз данных.",
  "databases.replicaDelete": "Удалить реплику",
  "databases.replicaDeleteTitle": "Удалить реплику для чтения {name}?",
  "databases.replicaRestart": "Перезапустить реплику",
  "databases.replicaRestartBody":
    "Во время перезапуска реплика будет недоступна несколько минут.",
};

export default ruDatabases;

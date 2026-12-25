import type { TranslationEntry } from "@/i18n";

const ruDatabases: Record<string, TranslationEntry> = {
  "databases.resourceType": {
    message: "База данных",
    description: "Managed Postgres resource type used in document titles",
  },
  "databases.headerType": {
    message: "PostgreSQL",
    description:
      "Small-caps resource type eyebrow above the database name in the header (Render's POSTGRESQL, w3/133)",
  },
  "databases.statTotal": {
    message: "Всего баз данных",
    description: "Databases page stat card label",
  },
  "databases.statAvailable": {
    message: "Доступны",
    description: "Databases page stat card label (healthy databases)",
  },
  "databases.statCreating": {
    message: "Создаются",
    description: "Databases page stat card label (provisioning databases)",
  },
  "databases.cardTitle": {
    message: "Базы данных",
    description: "Databases table card title",
  },
  "databases.colName": {
    message: "Название",
    description: "Databases table column header",
  },
  "databases.colStatus": {
    message: "Статус",
    description: "Databases table column header",
  },
  "databases.colPlan": {
    message: "Тариф",
    description: "Databases table column header (compute plan / tier)",
  },
  "databases.colVersion": {
    message: "Версия",
    description: "Databases table column header (PostgreSQL major version)",
  },
  "databases.colStorage": {
    message: "Хранилище",
    description: "Databases table column header (disk size)",
  },
  "databases.colCreated": {
    message: "Создана",
    description: "Databases table column header (relative age from createdAt)",
  },
  "databases.colActions": {
    message: "Действия",
    description: "Databases table actions column header (screen-reader only)",
  },
  "databases.statusAvailable": {
    message: "Доступна",
    description: "Database status badge (CNPG cluster healthy)",
  },
  "databases.statusCreating": {
    message: "Создаётся",
    description: "Database status badge (provisioning)",
  },
  "databases.statusRecovering": {
    message: "Восстановление выполняется",
    description:
      "Database status badge (Render's recovery_in_progress: a point-in-time recovery's new database while its backup is restored, before Creating; w6/m731)",
  },
  "databases.statusRecoveryFailed": {
    message: "Сбой восстановления",
    description:
      "Database status badge (Render's recovery_failed: a point-in-time recovery whose restore failed; it never becomes available and is deleted to try again; w6/m731)",
  },
  "databases.statusRestarting": {
    message: "Перезапускается",
    description:
      "Database status badge (Render's config_restart: an established store restarting after a config change, restart, or resume — not a first provision)",
  },
  "databases.statusUpgrading": {
    message: "Обновляется",
    description: "Database status badge (offline PostgreSQL major upgrade)",
  },
  "databases.statusUnavailable": {
    message: "Недоступна",
    description: "Database status badge (provisioning failed)",
  },
  "databases.statusSuspended": {
    message: "Приостановлена",
    description:
      "Database status badge (hibernated; suspension wins over the status enum)",
  },
  "databases.statusUnknown": {
    message: "Неизвестно",
    description: "Database status badge for an unrecognized status",
  },
  "databases.errorTitle": {
    message: "Не удалось загрузить базы данных",
    description: "Databases list error card title",
  },
  "databases.errorBody": {
    message:
      "Запрос к bex-api не выполнен. Проверьте подключение и повторите попытку.",
    description: "Databases list error card body",
  },
  "databases.emptyTitle": {
    message: "Баз данных пока нет",
    description: "Databases list empty state title",
  },
  "databases.emptyBody": {
    message: "Создайте первую управляемую базу Postgres, и она появится здесь.",
    description: "Databases list empty state body",
  },
  "databases.actionsMenu": {
    message: "Действия для {name}",
    description: "Accessible label for the per-row actions trigger",
  },
  "databases.actionDelete": {
    message: "Удалить",
    description: "Row action: permanently delete the database",
  },
  "databases.deleteConfirmTitle": {
    message: "Удалить {name}?",
    description: "Delete-confirmation dialog title",
  },
  "databases.deleteConfirmBody": {
    message:
      "Это действие нельзя отменить. Вы уверены, что хотите удалить этот инстанс Postgres?",
    description: "Delete-confirmation dialog body (Render-style copy)",
  },
  "databases.deleteConfirmPrompt": {
    message: "Введите {phrase} ниже для подтверждения.",
    description:
      "Body prompt naming the exact 'sudo delete postgres <name>' phrase (rendered bold by SudoCommandField)",
  },
  "databases.deleteCancel": {
    message: "Отмена",
    description: "Delete-confirmation dialog cancel button",
  },
  "databases.deleteConfirm": {
    message: "Удалить базу данных",
    description: "Delete-confirmation dialog confirm button",
  },
  "databases.deleteSuccess": {
    message: "Удаление {name}…",
    description: "Toast after a delete request is accepted",
  },
  "databases.deleteError": {
    message: "Не удалось удалить {name}. Попробуйте ещё раз.",
    description: "Toast when a delete request fails",
  },
  "databases.createTitle": {
    message: "Новая база Postgres",
    description: "Create-database dialog title",
  },
  "databases.createDescription": {
    message: "Создайте управляемый инстанс PostgreSQL.",
    description: "Create-database dialog description",
  },
  "databases.fieldName": {
    message: "Название",
    description: "Create-database form field label (database name)",
  },
  "databases.fieldNamePlaceholder": {
    message: "my-database",
    description: "Create-database name input placeholder",
  },
  "databases.fieldNameError": {
    message:
      "Введите название длиной до 100 символов без переводов строк и управляющих символов.",
    description: "Create-database name validation message",
  },
  "databases.fieldDatabaseName": {
    message: "База данных",
    description: "Create-database physical PostgreSQL database label",
  },
  "databases.fieldDatabaseNamePlaceholder": {
    message: "orders_data",
    description: "Create-database physical PostgreSQL database placeholder",
  },
  "databases.fieldDatabaseUser": {
    message: "Пользователь",
    description: "Create-database physical PostgreSQL owner-role label",
  },
  "databases.fieldDatabaseUserPlaceholder": {
    message: "orders_owner",
    description: "Create-database physical PostgreSQL owner-role placeholder",
  },
  "databases.fieldPhysicalNameReserved": {
    message: "«{name}» зарезервировано PostgreSQL. Выберите другое имя.",
    description:
      "Create-database / add-user validation for a name the managed PostgreSQL service reserves (postgres, template0/1, streaming_replica, public, none, pg_*, cnpg_*)",
  },
  "databases.fieldRoleReservedForDatadog": {
    message:
      "«{name}» зарезервировано для мониторинга Datadog. Выберите другое имя.",
    description:
      "Create-database / add-user validation for datadog, the role Datadog monitoring's agent reads the database as (w6/m1097, w6/290)",
  },
  "databases.fieldRoleReservedByPlatform": {
    message: "«{name}» зарезервировано платформой. Выберите другое имя.",
    description:
      "Add-user validation for primaryuser and render, which Render's add-user form refuses for a new credential (w6/290)",
  },
  "databases.fieldPhysicalNameError": {
    message:
      "Используйте до 63 строчных букв, цифр и символов подчёркивания; имя должно начинаться с буквы или подчёркивания.",
    description: "Create-database physical PostgreSQL identifier validation",
  },
  "databases.fieldPlan": {
    message: "Тариф вычислений",
    description: "Create-database form field label (plan / tier)",
  },
  "databases.fieldVersion": {
    message: "Версия PostgreSQL",
    description: "Create-database form field label (major version)",
  },
  "databases.fieldDisk": {
    message: "Хранилище",
    description: "Create-database form field label (storage size)",
  },
  "databases.fieldDiskFixed": {
    message:
      "Этот тариф включает фиксированный диск на {size} ГБ. Чтобы задать объём самостоятельно, выберите тариф побольше.",
    description:
      "Create-database hint under a plan's fixed disk size, e.g. Free (w4/376)",
  },
  "databases.fieldDiskError": {
    message: "Введите целое число от {min} до {max} ГБ.",
    description:
      "Create-database validation message when the disk size is below the plan floor or above the volume cap",
  },
  "databases.fieldPublic": {
    message: "Публичный доступ",
    description: "Create-database form field label (external endpoint toggle)",
  },
  "databases.fieldPublicHint": {
    message:
      "Принимает подключения с верными учётными данными с любого IP-адреса, пока вы не ограничите их в разделе «Контроль доступа».",
    description:
      "Create-database public toggle helper text; the toggle starts on, as a Render database is reachable by default (w4/553)",
  },
  "databases.fieldPublicHintOff": {
    message:
      "Внешние подключения заблокированы. Сервисы в частной сети по-прежнему могут подключаться.",
    description:
      "Create-database public toggle helper text once switched off: the database is created private (w4/553)",
  },
  "databases.fieldHighAvailability": {
    message: "Высокая доступность",
    description: "Create-database high availability toggle label (w2/m171)",
  },
  "databases.fieldHighAvailabilityHint": {
    message:
      "Запускает резервный инстанс на другом узле, который берёт нагрузку на себя при сбое основного. Резервный инстанс оплачивается так же, как основной.",
    description:
      "Create-database HA toggle helper text on a plan that offers HA",
  },
  "databases.fieldHighAvailabilityPlanUnsupported": {
    message:
      "{name} не поддерживает высокую доступность. Выберите тариф минимум с 1 CPU.",
    description:
      "Create-database HA toggle helper text when the selected plan is below 1 CPU (Render's rule)",
  },
  "databases.createCancel": {
    message: "Отмена",
    description: "Create-database dialog cancel button",
  },
  "databases.createSubmit": {
    message: "Создать базу данных",
    description: "Create-database dialog submit button",
  },
  "databases.createSuccess": {
    message: "Создание {name}…",
    description:
      "Toast after a create request is accepted (provisioning is async)",
  },
  "databases.createError": {
    message: "Не удалось создать {name}. Попробуйте ещё раз.",
    description: "Toast when a create request fails",
  },
  "databases.capLimitTitle": {
    message: "Достигнут лимит Postgres",
    description:
      "Alert title when the workspace's Postgres creation cap is hit (w7/m9)",
  },
  "databases.capLimitUpgrade": {
    message: "Перейти на другой тариф",
    description:
      "Upgrade CTA button inside the Postgres cap-limit Alert (w7/m9)",
  },
  "databases.metaTitle": {
    message: "Общие",
    description: "Info page's General card title (Render's General, w6/m1096)",
  },
  "databases.statusReasonClusterFailed": {
    message:
      "Кластер базы данных отклонил конфигурацию, поэтому последнее изменение не удалось применить.",
    description:
      "Why an unavailable database is unavailable: the operator's ClusterFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonClusterReadFailed": {
    message: "Не удалось прочитать состояние кластера базы данных.",
    description:
      "Why an unavailable database is unavailable: the operator's ClusterReadFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonNetworkPolicyFailed": {
    message: "Не удалось применить сетевую политику базы данных.",
    description:
      "Why an unavailable database is unavailable: the operator's NetworkPolicyFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonDiskAutoscalingFailed": {
    message: "Не удалось применить автомасштабирование диска.",
    description:
      "Why an unavailable database is unavailable: the operator's DiskAutoscalingFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonExportFailed": {
    message: "Не удалось запустить экспорт базы данных.",
    description:
      "Why an unavailable database is unavailable: the operator's ExportFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonPoolerFailed": {
    message: "Не удалось создать пулер подключений.",
    description:
      "Why an unavailable database is unavailable: the operator's PoolerFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonExtensionsFailed": {
    message:
      "Не удалось установить управляемые расширения базы данных, поэтому она пока недоступна.",
    description:
      "Why an unavailable database is unavailable: the operator's ExtensionsFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonPostUpgradeBackupFailed": {
    message: "Не удалось создать резервную копию после обновления версии.",
    description:
      "Why an unavailable database is unavailable: the operator's PostUpgradeBackupFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonMajorVersionUpgradeFailed": {
    message:
      "Обновление основной версии не удалось; база данных остаётся на текущей версии.",
    description:
      "Why an unavailable database is unavailable: the operator's MajorVersionUpgradeFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonStorageShrinkRejected": {
    message:
      "Хранилище Postgres можно только увеличивать: диск не может быть меньше выделенных {size} ГБ.",
    description:
      "Why an unavailable database is unavailable: the operator's StorageShrinkRejected Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonRecoveryUnavailable": {
    message:
      "Базу данных нельзя восстановить: хранилище резервных копий не настроено.",
    description:
      "Why an unavailable database is unavailable: the operator's RecoveryUnavailable Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonRecoveryFailed": {
    message:
      "Не удалось восстановить резервную копию исходной базы данных, поэтому эта база данных так и не стала доступной. Удалите её и запустите новое восстановление.",
    description:
      "Why a failed recovery failed: the operator's RecoveryFailed Ready reason (bex-api statusReasonCode, w6/m731)",
  },
  "databases.statusReasonBackupStoreUnavailable": {
    message: "Не удалось настроить хранилище резервных копий базы данных.",
    description:
      "Why an unavailable database is unavailable: the operator's BackupStoreUnavailable Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonScheduledBackupFailed": {
    message: "Не удалось запланировать ежедневное резервное копирование.",
    description:
      "Why an unavailable database is unavailable: the operator's ScheduledBackupFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonScheduledBackupCleanupFailed": {
    message:
      "Не удалось удалить расписание ежедневного резервного копирования.",
    description:
      "Why an unavailable database is unavailable: the operator's ScheduledBackupCleanupFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.metaStatus": {
    message: "Статус",
    description: "Database detail metadata row label",
  },
  "databases.metaPlan": {
    message: "Тариф вычислений",
    description: "Database detail metadata row label",
  },
  "databases.metaVersion": {
    message: "Версия",
    description: "Database detail metadata row label",
  },
  "databases.versionLabel": {
    message: "PostgreSQL {version}",
    description: "Formatted PostgreSQL major version label",
  },
  "databases.versionUpgradeDowntime": {
    message:
      "Во время обновления база данных и все реплики будут временно недоступны.",
    description:
      "Version upgrade page: first sentence of the downtime notice under Upgrade this database",
  },
  "databases.versionUpgradeConfirm": {
    message: "Обновить до PostgreSQL {version}",
    description:
      "Version upgrade page: the button that starts the upgrade of this database",
  },
  "databases.versionUpgradeAccepted": {
    message: "Запускается обновление до PostgreSQL {version}",
    description: "Toast after a PostgreSQL major-version upgrade is accepted",
  },
  "databases.versionUpgradeError": {
    message: "Не удалось запустить обновление PostgreSQL. Попробуйте ещё раз.",
    description: "Fallback error when the PostgreSQL upgrade mutation fails",
  },
  "databases.versionUpgradeDowntimeDetail": {
    message:
      "Обычно это занимает меньше часа. База данных и реплики будут недоступны, пока обновление не завершится.",
    description: "Version upgrade page: second sentence of the downtime notice",
  },
  "databases.versionUpgradeHeading": {
    message: "Обновления версии Postgres",
    description:
      "Version upgrade page title and document title (Render: Postgres Version Upgrades)",
  },
  "databases.versionUpgradeCurrent": {
    message: "Текущая версия: PostgreSQL {version}",
    description:
      "Version upgrade page: badge naming the database's current major version",
  },
  "databases.versionUpgradeLatest": {
    message:
      "Эта база данных уже работает на последней поддерживаемой версии PostgreSQL.",
    description:
      "Version upgrade page: shown when the database already runs the latest major",
  },
  "databases.versionUpgradeStepsTitle": {
    message: "Шаги обновления",
    description: "Version upgrade page: heading over the upgrade steps",
  },
  "databases.versionUpgradeStepsDocs": {
    message: "Подробнее об обновлении — в {docs}.",
    description:
      "Version upgrade page: sentence after the steps heading; {docs} is the See the docs link",
  },
  "databases.versionUpgradeDocsLink": {
    message: "документации",
    description: "Version upgrade page: link to the upgrade documentation",
  },
  "databases.versionUpgradeChangesTitle": {
    message:
      "Обновление вносит в базу данных изменения, которые нельзя отменить:",
    description:
      "Version upgrade page: title of the list of changes an upgrade makes for good",
  },
  "databases.versionUpgradeChangePitr": {
    message:
      "Восстановление на момент времени начинается заново с обновления: базу данных нельзя восстановить на момент до него.",
    description:
      "Version upgrade page: irreversible change — point-in-time recovery restarts at the upgrade",
  },
  "databases.versionUpgradeChangeExtensions": {
    message:
      "Установленные расширения обновляются с помощью ALTER EXTENSION UPDATE.",
    description:
      "Version upgrade page: irreversible change — installed extensions are updated with ALTER EXTENSION UPDATE",
  },
  "databases.versionUpgradeChangeNoDowngrade": {
    message: "Вернуть базу данных на PostgreSQL {version} будет нельзя.",
    description:
      "Version upgrade page: irreversible change — no return to the current major",
  },
  "databases.versionUpgradeBlockedTitle": {
    message: "Расширения блокируют обновление",
    description:
      "Version upgrade page: title of the notice listing extensions that block the upgrade",
  },
  "databases.versionUpgradeBlockedBody": {
    message:
      "Базу данных с этими расширениями нельзя обновить. Сначала удалите их (DROP EXTENSION):",
    description:
      "Version upgrade page: explanation above the list of blocking extensions",
  },
  "databases.versionUpgradeStepsLabel": {
    message: "Шаги обновления",
    description:
      "Version upgrade page: accessible name of the ordered list of upgrade steps",
  },
  "databases.versionUpgradeCloneStep": {
    message: "Обновите клон этой базы данных (рекомендуется)",
    description:
      "Version upgrade page: title of the first step (Render: Upgrade a clone of this database (recommended))",
  },
  "databases.versionUpgradeCloneBody": {
    message:
      "Выполните пробное обновление на одноразовой копии, чтобы убедиться, что оно проходит успешно.",
    description: "Version upgrade page: why to clone first",
  },
  "databases.versionUpgradeCloneBilling": {
    message:
      "Клоны оплачиваются так же, как любая другая база данных с теми же характеристиками. Не забудьте удалить клон после проверки.",
    description: "Version upgrade page: clone billing reminder",
  },
  "databases.versionUpgradeCloneAction": {
    message: "Клонировать эту базу данных",
    description:
      "Version upgrade page: button that creates the point-in-time clone",
  },
  "databases.versionUpgradeClonePitr": {
    message:
      "Клонировать базу данных можно, когда будет готово восстановление на момент времени.",
    description:
      "Version upgrade page: tooltip while the clone button waits for point-in-time recovery",
  },
  "databases.versionUpgradeCloneCreated": {
    message: "Создан клон базы данных: {name}.",
    description:
      "Version upgrade page: toast after the clone is created; {name} is the clone",
  },
  "databases.versionUpgradeCloneView": {
    message: "Открыть клон Postgres",
    description: "Version upgrade page: link to the clone's own upgrade page",
  },
  "databases.versionUpgradeCloneError": {
    message: "Не удалось создать клон. Попробуйте ещё раз.",
    description:
      "Version upgrade page: fallback error when the clone cannot be created",
  },
  "databases.versionUpgradeThisStep": {
    message: "Обновите эту базу данных",
    description:
      "Version upgrade page: title of the step that upgrades this database",
  },
  "databases.versionUpgradeRunning": {
    message: "Обновление...",
    description:
      "Version upgrade page: upgrade button label while the upgrade runs",
  },
  "databases.versionUpgradeNotReady": {
    message:
      "Обновление станет доступно, когда база данных будет доступна и восстановление на момент времени будет инициализировано.",
    description:
      "Version upgrade page: tooltip while the upgrade button waits for the database and point-in-time recovery",
  },
  "databases.versionUpgradeReleaseNotes": {
    message: "Читать примечания к выпуску",
    description:
      "Version upgrade page: link to PostgreSQL's release notes for the target major",
  },
  "databases.versionUpgradeStatusLabel": {
    message: "Статус и журналы обновления",
    description:
      "Version upgrade page: accessible name of a run's status and logs section",
  },
  "databases.versionUpgradeStateInProgress": {
    message: "выполняется",
    description: "Version upgrade page: run state badge",
  },
  "databases.versionUpgradeStateSucceeded": {
    message: "успешно",
    description: "Version upgrade page: run state badge",
  },
  "databases.versionUpgradeStateFailed": {
    message: "не удалось",
    description: "Version upgrade page: run state badge",
  },
  "databases.versionUpgradeLogsEmpty": {
    message: "Здесь появятся журналы, соответствующие параметрам поиска.",
    description:
      "Version upgrade page: empty logs explanation for a finished run",
  },
  "databases.versionUpgradeLogsEmptyRunning": {
    message:
      "Здесь появятся журналы, соответствующие параметрам поиска. После начала обновления они могут появиться через несколько минут.",
    description:
      "Version upgrade page: empty logs explanation while the run is in progress",
  },
  "databases.versionUpgradeLastAttempt": {
    message: "Последняя попытка обновления",
    description:
      "Version upgrade page: title of the card holding the last finished run",
  },
  "databases.versionUpgradeSucceededTitle": {
    message: "Обновление выполнено",
    description: "Toast title when an upgrade the page watched succeeds",
  },
  "databases.versionUpgradeSucceededBody": {
    message: "База данных обновлена до Postgres {version}.",
    description: "Toast body when an upgrade the page watched succeeds",
  },
  "databases.versionUpgradeFailedTitle": {
    message: "Обновление не удалось",
    description: "Toast title when an upgrade the page watched fails",
  },
  "databases.versionUpgradeFailedBannerTitle": {
    message: "Обновление не удалось.",
    description:
      "Banner title on Info and the upgrade page for a failed upgrade nobody dismissed",
  },
  "databases.versionUpgradeFailedBody": {
    message:
      "База данных по-прежнему работает на текущей версии. Изучите журналы обновления, устраните проблему и попробуйте снова.",
    description: "Banner and toast body for a failed upgrade",
  },
  "databases.versionUpgradeDismiss": {
    message: "Скрыть ошибку",
    description:
      "Button that acknowledges a failed upgrade (Render: Dismiss error)",
  },
  "databases.versionUpgradeDismissError": {
    message: "Не удалось скрыть ошибку. Попробуйте ещё раз.",
    description: "Fallback error when acknowledging a failed upgrade fails",
  },
  "databases.versionUpgradeAvailableTitle": {
    message: "Доступен PostgreSQL {version}.",
    description: "Info banner title when a newer PostgreSQL major is available",
  },
  "databases.versionUpgradeAvailableBody": {
    message:
      "Обновитесь, чтобы получить более высокую производительность и новые возможности.",
    description: "Info banner body when a newer PostgreSQL major is available",
  },
  "databases.versionUpgradeViewOptions": {
    message: "Варианты обновления",
    description: "Info banner button that opens the version upgrade page",
  },
  "databases.versionUpgradeAvailableDismiss": {
    message: "Скрыть",
    description:
      "Accessible name of the button that dismisses the newer-major banner",
  },
  "databases.versionUpgradeLink": {
    message: "Обновить версию",
    description:
      "Info Version row link when a newer major is available (Render: Upgrade version)",
  },
  "databases.versionUpgradeViewLink": {
    message: "Открыть обновление",
    description:
      "Info Version row link while an upgrade runs (Render: View upgrade)",
  },
  "databases.versionUpgradeReviewLink": {
    message: "Сведения о версии",
    description:
      "Info Version row link on the latest major (Render: Review version details)",
  },
  "databases.versionUpgradeCloneOf": {
    message: "Эта база данных — клон {name}.",
    description:
      "Banner title on a clone made for a test upgrade; {name} is its source database",
  },
  "databases.versionUpgradeCloneOfBody": {
    message:
      "Клоны оплачиваются так же, как любая другая база данных с теми же характеристиками. Не забудьте удалить этот клон после проверки.",
    description: "Banner body on a clone made for a test upgrade",
  },
  "databases.versionUpgradeDeleteClone": {
    message: "Удалить этот клон",
    description: "Clone banner button that opens the clone's delete action",
  },
  "databases.versionUpgradeGoToOriginal": {
    message: "К исходной базе данных",
    description: "Clone banner link to the source database's upgrade page",
  },
  "databases.metaDatabaseName": {
    message: "База данных",
    description: "Database detail metadata row label (the normalized db name)",
  },
  "databases.metaDatabaseUser": {
    message: "Пользователь",
    description: "Database detail metadata row label (owner role)",
  },
  "databases.metaStorage": {
    message: "Хранилище",
    description: "Database detail metadata row label (disk size)",
  },
  "databases.diskAutoscalingLabel": {
    message: "Автомасштабирование диска",
    description: "Label beside the database disk-usage chart toggle",
  },
  "databases.diskAutoscalingSize": {
    message: "Сейчас {current} ГБ · максимум {cap} ГБ",
    description: "Current and maximum Postgres disk size beside autoscaling",
  },
  "databases.diskAutoscalingHint": {
    message:
      "При заполнении на 90% хранилище увеличивается на 50% с округлением вверх до 5 ГБ. Увеличение необратимо и выполняется не чаще одного раза в 6 часов.",
    description: "Accessible explanation of Postgres disk autoscaling",
  },
  "databases.diskAutoscalingCurrentSize": {
    message: "Сейчас {current} ГБ",
    description: "Current disk size while plan limits are unavailable",
  },
  "databases.diskAutoscalingPlanUnsupported": {
    message:
      "Этот тариф не поддерживает автомасштабирование диска. Существующую настройку можно отключить.",
    description: "Plan restriction beside the disk autoscaling switch",
  },
  "databases.diskAutoscalingEnabled": {
    message: "Автомасштабирование диска включено.",
    description: "Toast after enabling Postgres disk autoscaling",
  },
  "databases.diskAutoscalingDisabled": {
    message: "Автомасштабирование диска отключено.",
    description: "Toast after disabling Postgres disk autoscaling",
  },
  "databases.diskAutoscalingError": {
    message:
      "Не удалось обновить автомасштабирование диска. Попробуйте ещё раз.",
    description: "Toast when the disk-autoscaling mutation fails",
  },
  "databases.metaHighAvailability": {
    message: "Высокая доступность",
    description:
      "Database detail metadata row label (HA — single-instance MVP is No)",
  },
  "databases.metaPublic": {
    message: "Публичный доступ",
    description: "Database detail metadata row label (external endpoint)",
  },
  "databases.metaExternalHost": {
    message: "Внешний хост",
    description: "Database detail metadata row label (SNI hostname)",
  },
  "databases.metaCreated": {
    message: "Создана",
    description: "Database detail metadata row label (relative age)",
  },
  "databases.metaExpires": {
    message: "Истекает",
    description:
      "Details row: when a free database expires (Render's expiresAt, w8/m126)",
  },
  "databases.expirySoon": {
    message:
      "Срок действия этой бесплатной базы данных истекает {expiresAt}, после чего она перестанет работать.",
    description: "Warning within 7 days of a free database's expiry",
  },
  "databases.expiryExpired": {
    message:
      "Срок действия этой бесплатной базы данных истёк, она приостановлена. Она и её данные будут удалены {deleteAt}.",
    description:
      "Warning on an expired free database during its 14-day grace period",
  },
  "databases.expiryUpgrade": {
    message: "Перейти на платный тариф",
    description: "Link from the expiry warning to the Plan section",
  },
  "databases.expiryHintSoon": {
    message: "Скоро истекает",
    description: "List-row hint on a free database within 7 days of expiry",
  },
  "databases.expiryHintExpired": {
    message: "Истекла",
    description: "List-row hint on an expired free database",
  },
  "databases.statusReasonFreeExpired": {
    message:
      "Срок действия этой бесплатной базы данных истёк. Перейдите на платный тариф, чтобы восстановить её.",
    description:
      "Why a suspended database is suspended: its free plan expired (bex-api statusReasonCode POSTGRES_FREE_EXPIRED, w8/m126)",
  },
  "databases.statusReasonStorageFull": {
    message:
      "База данных превысила лимит хранилища и была приостановлена, чтобы не допустить потери данных. Возобновите её, а затем в течение 30 минут увеличьте её хранилище, иначе она будет снова приостановлена.",
    description:
      "Why a suspended database is suspended: its storage was full (bex-api statusReasonCode POSTGRES_STORAGE_FULL, w6/m730). The window is the operator's 30-minute grace after a resume",
  },
  "databases.statusReasonStorageFullUnavailable": {
    message:
      "В базе данных закончилось место в хранилище, и она не может запуститься. Увеличьте её хранилище, иначе она будет приостановлена, чтобы не допустить потери данных.",
    description:
      "Why a database is unavailable: the operator found its storage full and it is down, typically after Resume Database while CloudNativePG cannot start PostgreSQL without a free WAL segment (bex-api statusReasonCode POSTGRES_STORAGE_FULL_UNAVAILABLE, w6/m730 t005)",
  },
  "databases.yes": {
    message: "Да",
    description: "Metadata value for a true boolean field",
  },
  "databases.no": {
    message: "Нет",
    description: "Metadata value for a false boolean field",
  },
  "databases.connTitle": {
    message: "Подключения",
    description: "Connection-info panel card title",
  },
  "databases.connDescription": {
    message:
      "Строки подключения и пароль базы данных. Показываются только по запросу, автоматически никогда.",
    description: "Connection-info panel card description",
  },
  "databases.connReveal": {
    message: "Показать данные подключения",
    description: "Button that fetches the connection info on demand",
  },
  "databases.connHide": {
    message: "Скрыть данные подключения",
    description: "Button that clears the revealed connection info",
  },
  "databases.connLogicalReplicationTitle": {
    message: "Логическая репликация",
    description:
      "Heading of the logical-replication note on the Connections card",
  },
  "databases.connLogicalReplicationBody": {
    message:
      "По умолчанию выключена. В рабочем пространстве Pro и выше база данных с хранилищем не меньше 10 ГБ может публиковать изменения для подписчиков внутри bex и за его пределами. Чтобы включить её, {support} и укажите ID этой базы данных, учётные данные, с которыми подключаются подписчики, схемы, которые они читают, и нужно ли публиковать все таблицы. Затем создавайте публикации командой CREATE PUBLICATION … FOR TABLE от имени пользователя этой базы данных и подключайте подписчиков к внешнему URL, а не к URL пулера. Она также может подписаться на другую базу данных внутри bex или за его пределами: запросите это так же, указав учётные данные, которые создают подписки, и выполните CREATE SUBSCRIPTION, когда таблицы будут созданы (подписчику нужен PostgreSQL 16 или новее, поэтому сначала обновите более старую базу данных).",
    description:
      "Logical-replication note on the Connections card: off by default, enabled on request (Render's rules)",
  },
  "databases.logicalReplicationRequestSubject": {
    message: "Включить логическую репликацию для {id}",
    description:
      "Subject of the mail to bex's support that the logical-replication note's link opens; {id} is the database's dpg- id (w2/m1124)",
  },
  "databases.logicalReplicationRequestBody": {
    message:
      "Пожалуйста, включите логическую репликацию для этой базы данных.\n\nID базы данных: {id}\nИздатель, подписчик или оба:\nРоль, с которой подключаются подписчики (или которая создаёт подписки):\nСхемы, которые читают подписчики:\nПубликовать все таблицы? (да или нет; если нет, какие):\n",
    description:
      "Body of that mail: the four inputs Render's support asks for when a logical-replication request is made, as blanks to fill; {id} is the database's dpg- id (w2/m1124)",
  },
  "databases.connPassword": {
    message: "Пароль",
    description: "Connection-info field label (database password)",
  },
  "databases.connShowPassword": {
    message: "Показать пароль",
    description: "Accessible label to unmask the password",
  },
  "databases.connHidePassword": {
    message: "Скрыть пароль",
    description: "Accessible label to re-mask the password",
  },
  "databases.connInternal": {
    message: "Внутренняя строка подключения",
    description: "Connection-info field label (in-cluster URL)",
  },
  "databases.connExternal": {
    message: "Внешняя строка подключения",
    description: "Connection-info field label (public URL, TLS)",
  },
  "databases.connReplicaInternal": {
    message: "Внутренняя строка подключения, реплика для чтения {name}",
    description:
      "Connection-info field label for a read replica's in-cluster URL (w5/m1055)",
  },
  "databases.connReplicaExternal": {
    message: "Внешняя строка подключения, реплика для чтения {name}",
    description:
      "Connection-info field label for a read replica's public URL (w5/m1055)",
  },
  "databases.connPsql": {
    message: "Команда psql",
    description: "Connection-info field label (ready-to-run psql command)",
  },
  "databases.connCaLabel": {
    message: "Сертификат CA сервера",
    description: "Connection-info field label (private server CA bundle)",
  },
  "databases.connCaDownload": {
    message: "Скачать сертификат CA",
    description: "Button downloading the server CA PEM file",
  },
  "databases.connCaHelp": {
    message:
      "Внешние подключения проверяют сертификат этой базы данных по её закрытому серверному CA (sslmode=verify-full по-прежнему обязателен). Скачайте {file}, затем укажите клиенту путь к сохранённому файлу: для команды psql или внешней строки подключения добавьте в начало:",
    description:
      "Explanation above the PGSSLROOTCERT example; {file} is the downloaded CA filename",
  },
  "databases.connCaSnippet": {
    message:
      "Пример префикса переменной окружения, указывающей на скачанный CA",
    description:
      "Accessible label for the copyable PGSSLROOTCERT example snippet",
  },
  "databases.connCertPendingTitle": {
    message: "Публично доверенный сертификат выпускается",
    description:
      "Connections card note title while a public database's Let's Encrypt certificate is still pending (w4/m357)",
  },
  "databases.connCertPendingBody": {
    message:
      "Публично доверенный сертификат выпускается (обычно несколько минут). До этого подключайтесь с CA ниже или с sslmode=require. После выпуска внешнему URL CA не нужен, как на Render; скройте и покажите снова, чтобы обновить.",
    description:
      "Connections card note body while the public database certificate is pending",
  },
  "databases.connCertFailedTitle": {
    message: "Публично доверенный сертификат ещё не выпущен",
    description:
      "Connections card note title when issuing a public database's certificate failed (w4/m357)",
  },
  "databases.connCertFailedBody": {
    message:
      "Не удалось выпустить публично доверенный сертификат этой базы данных, и bex повторяет попытку автоматически. Пока что работает способ с CA: подключайтесь с CA ниже или с sslmode=require.",
    description:
      "Connections card note body when the public database certificate failed to issue",
  },
  "databases.connErrorTitle": {
    message: "Не удалось загрузить данные подключения",
    description: "Connection-info panel error title",
  },
  "databases.connErrorBody": {
    message:
      "Возможно, база данных ещё создаётся или у вас нет прав на просмотр её учётных данных.",
    description: "Connection-info panel error body",
  },
  "databases.copied": {
    message: "Скопировано в буфер обмена",
    description: "Toast after copying a connection field",
  },
  "databases.copyError": {
    message: "Не удалось скопировать в буфер обмена",
    description: "Toast when clipboard copy fails",
  },
  "databases.loading": {
    message: "Загрузка…",
    description: "Generic loading placeholder in a detail panel",
  },
  "databases.dangerDelete": {
    message: "Удалить базу данных",
    description: "Detail-page bottom action: permanently delete the database",
  },
  "databases.dangerRestart": {
    message: "Перезапустить базу данных",
    description: "Detail-page bottom action: rolling restart of the primary",
  },
  "databases.dangerSuspend": {
    message: "Приостановить базу данных",
    description:
      "Detail-page bottom action: hibernate the database (stop compute, keep data)",
  },
  "databases.dangerResume": {
    message: "Возобновить базу данных",
    description: "Detail-page bottom action: wake a suspended database",
  },
  "databases.actionSuspend": {
    message: "Приостановить",
    description: "Row action: hibernate the database (stop compute, keep data)",
  },
  "databases.actionResume": {
    message: "Возобновить",
    description: "Row action: wake a suspended database",
  },
  "databases.actionRestart": {
    message: "Перезапустить",
    description: "Row action: rolling restart of the primary",
  },
  "databases.suspendConfirmTitle": {
    message: "Приостановить {name}?",
    description: "Suspend-confirmation dialog title",
  },
  "databases.suspendConfirmBody": {
    message:
      "Вычисления останавливаются, и база данных становится недоступной, но её данные сохраняются. Возобновите её в любой момент, чтобы вернуть в работу.",
    description: "Suspend-confirmation dialog body",
  },
  "databases.restartConfirmTitle": {
    message: "Перезапустить {name}?",
    description: "Restart-confirmation dialog title",
  },
  "databases.restartConfirmBody": {
    message:
      "Основной инстанс будет перезапущен. Подключения ненадолго прервутся, пока он возвращается в работу.",
    description: "Restart-confirmation dialog body",
  },
  "databases.toastSuspendSuccess": {
    message: "Приостановка {name}…",
    description: "Toast after a suspend request is accepted",
  },
  "databases.toastResumeSuccess": {
    message: "Возобновление {name}…",
    description: "Toast after a resume request is accepted",
  },
  "databases.toastRestartSuccess": {
    message: "Перезапуск {name}…",
    description: "Toast after a restart request is accepted",
  },
  "databases.toastLifecycleError": {
    message: "Не удалось выполнить действие для {name}. Попробуйте ещё раз.",
    description: "Toast when a lifecycle verb fails",
  },
  "databases.recoveryTitle": {
    message: "Восстановление",
    description: "Recovery panel card title",
  },
  "databases.recoveryDescription": {
    message:
      "Восстановление на момент времени и резервные копии. Восстановление всегда создаёт новую базу данных, а эта никогда не изменяется.",
    description: "Recovery panel card description",
  },
  "databases.recoveryDisabled": {
    message:
      "Для этого тарифа резервное копирование не включено, поэтому восстановление недоступно. Перейдите на тариф с резервными копиями, чтобы включить восстановление на момент времени.",
    description: "Recovery panel state when the plan has no backups",
  },
  "databases.recoveryStoreUnavailable": {
    message:
      "Резервные копии недоступны, так как не удалось настроить хранилище резервных копий этой базы данных, поэтому восстановление сейчас недоступно.",
    description:
      "Recovery panel state when the plan includes backups but the database's backup storage could not be set up (statusReasonCode BackupStoreUnavailable, w6/305)",
  },
  "databases.recoveryUnavailable": {
    message:
      "Не удалось прочитать данные о восстановлении. Попробуйте ещё раз.",
    description: "Recovery panel state when backup metadata could not be read",
  },
  "databases.recoveryEarliest": {
    message: "Самая ранняя точка восстановления",
    description: "Recovery panel field (earliest recoverable time)",
  },
  "databases.recoveryWindowRange": {
    message:
      "Базу можно восстановить на любой момент с этой точки и до момента десять минут назад.",
    description:
      "Recovery panel text under the earliest restore point: how late a restore can go (ten minutes before now, w7/m453)",
  },
  "databases.recoveryWindowNotEstablished": {
    message: "Ещё не определена",
    description: "Recovery panel value before the PITR window is established",
  },
  "databases.recoveryRestore": {
    message: "Восстановить в новый инстанс",
    description: "Recovery panel button that opens the restore dialog",
  },
  "databases.recoveryRestoreUnavailable": {
    message:
      "Восстановление станет доступно после появления первой точки восстановления.",
    description: "Reason restore is disabled before the PITR window opens",
  },
  "databases.recoveryCreateExport": {
    message: "Создать экспорт",
    description: "Recovery panel button that triggers an on-demand export",
  },
  "databases.recoveryBackups": {
    message: "Резервные копии",
    description: "Recovery panel backup-list heading",
  },
  "databases.recoveryNoBackups": {
    message: "Резервных копий пока нет.",
    description: "Recovery panel empty backup list",
  },
  "databases.recoveryExportScope": {
    message:
      "Экспорт содержит только базу данных {database}. Другие базы данных, созданные в этом инстансе, не включаются.",
    description:
      "Recovery panel note naming the one database a logical export contains (w8/258)",
  },
  "databases.recoveryExports": {
    message: "Экспорты",
    description: "Recovery panel export-list heading",
  },
  "databases.recoveryNoExports": {
    message: "Экспортов пока нет.",
    description: "Recovery panel empty export list",
  },
  "databases.recoveryDownloadExport": {
    message: "Скачать",
    description: "Download an available logical database export",
  },
  "databases.recoveryDownloadUnavailable": {
    message: "Этот экспорт больше недоступен для скачивания.",
    description: "Toast when Download finds the export is no longer available",
  },
  "databases.recoveryDownloadError": {
    message: "Не удалось получить ссылку для скачивания. Повторите попытку.",
    description: "Toast when the download link of an export cannot be fetched",
  },
  "databases.recoveryExportInProgress": {
    message: "Экспорт уже выполняется.",
    description: "Reason the create-export button is disabled",
  },
  "databases.recoveryExportTooLarge": {
    message:
      "Экспорт отключён для баз данных с использованием диска более 1 ТБ.",
    description:
      "Render's tooltip when Create export is disabled because the database uses more than 1 TiB of disk (w3/130)",
  },
  "databases.recoveryExportPreparing": {
    message: "Экспорт ещё готовится.",
    description: "Reason an in-progress export cannot be downloaded",
  },
  "databases.recoveryExportExpired": {
    message: "Срок действия этого экспорта истёк, его файл удалён.",
    description: "Reason an expired export cannot be downloaded",
  },
  "databases.recoveryExportUnavailable": {
    message: "Этот экспорт недоступен для скачивания.",
    description: "Fallback reason an export cannot be downloaded",
  },
  "databases.recoveryExportFailure": {
    message: "Экспорт не удался: {reason}",
    description: "Logical export failure reason",
  },
  "databases.recoveryExportStatusCreated": {
    message: "Создан",
    description: "Logical export status",
  },
  "databases.recoveryExportStatusRunning": {
    message: "Выполняется",
    description: "Logical export status",
  },
  "databases.recoveryExportStatusAvailable": {
    message: "Доступен",
    description: "Logical export status",
  },
  "databases.recoveryExportStatusFailed": {
    message: "Не удался",
    description: "Logical export status",
  },
  "databases.recoveryExportStatusExpiring": {
    message: "Скоро истекает",
    description: "Logical export status",
  },
  "databases.recoveryExportStatusExpired": {
    message: "Истёк",
    description: "Logical export status",
  },
  "databases.recoveryRestoreTitle": {
    message: "Восстановить в новую базу данных",
    description: "Restore dialog title",
  },
  "databases.recoveryRestoreBody": {
    message:
      "Создайте новую базу данных, восстановленную из резервных копий этой. Источник остаётся нетронутым.",
    description: "Restore dialog body",
  },
  "databases.recoveryRestoreName": {
    message: "Название новой базы данных",
    description: "Restore dialog field label",
  },
  "databases.recoveryRestoreTime": {
    message: "Момент времени (необязательно)",
    description: "Restore dialog target-time field label",
  },
  "databases.recoveryRestoreTimeHint": {
    message: "Оставьте пустым, чтобы восстановить последнюю доступную точку.",
    description: "Restore dialog target-time helper text",
  },
  "databases.recoveryRestoreTimeZone": {
    message: "Время указано в вашем часовом поясе ({zone}).",
    description: "Restore dialog target-time zone note",
  },
  "databases.recoveryRestoreTimeOutOfWindow": {
    message:
      "Выберите время между самой ранней точкой восстановления и моментом десять минут назад.",
    description:
      "Restore dialog target-time out-of-window error (the window ends ten minutes before now, w7/m453)",
  },
  "databases.recoveryRetentionWindow_one": {
    message:
      "На тарифе {plan} базу можно восстановить на любой момент за последний {count} день.",
    description:
      "Recovery panel hint: how far back the workspace plan may restore a Postgres (w7/m453, from bex-api databaseRecoveryInfo.retention)",
  },
  "databases.recoveryRetentionWindow_few": {
    message:
      "На тарифе {plan} базу можно восстановить на любой момент за последние {count} дня.",
    description:
      "Recovery panel hint: how far back the workspace plan may restore a Postgres (w7/m453, from bex-api databaseRecoveryInfo.retention)",
  },
  "databases.recoveryRetentionWindow_many": {
    message:
      "На тарифе {plan} базу можно восстановить на любой момент за последние {count} дней.",
    description:
      "Recovery panel hint: how far back the workspace plan may restore a Postgres (w7/m453, from bex-api databaseRecoveryInfo.retention)",
  },
  "databases.recoveryRetentionWindow_other": {
    message:
      "На тарифе {plan} базу можно восстановить на любой момент за последние {count} дня.",
    description:
      "Recovery panel hint: how far back the workspace plan may restore a Postgres (w7/m453, from bex-api databaseRecoveryInfo.retention)",
  },
  "databases.recoveryRetentionUpgrade_one": {
    message: "На {plan} — {count} день.",
    description:
      "Recovery panel hint: the cheapest plan that restores further back, and its days (w7/m453)",
  },
  "databases.recoveryRetentionUpgrade_few": {
    message: "На {plan} — {count} дня.",
    description:
      "Recovery panel hint: the cheapest plan that restores further back, and its days (w7/m453)",
  },
  "databases.recoveryRetentionUpgrade_many": {
    message: "На {plan} — {count} дней.",
    description:
      "Recovery panel hint: the cheapest plan that restores further back, and its days (w7/m453)",
  },
  "databases.recoveryRetentionUpgrade_other": {
    message: "На {plan} — {count} дня.",
    description:
      "Recovery panel hint: the cheapest plan that restores further back, and its days (w7/m453)",
  },
  "databases.recoveryRestoreConfirm": {
    message: "Начать восстановление",
    description:
      "Restore dialog confirm button (Render's Start Recovery, w6/m732)",
  },
  "databases.recoveryCopySettings": {
    message: "Скопировать текущие настройки?",
    description:
      "Restore dialog question (Render's Copy Existing Settings, w6/m732)",
  },
  "databases.recoveryCopySettingsYes": {
    message: "Да",
    description: "Restore dialog Copy Existing Settings answer",
  },
  "databases.recoveryCopySettingsYesHint": {
    message: "Новая база данных использует тариф и окружение этой базы данных.",
    description:
      "Restore dialog: what Yes to Copy Existing Settings does (w6/m732)",
  },
  "databases.recoveryCopySettingsNo": {
    message: "Нет",
    description: "Restore dialog Copy Existing Settings answer",
  },
  "databases.recoveryCopySettingsNoHint": {
    message: "Выберите тариф и окружение для новой базы данных.",
    description:
      "Restore dialog: what No to Copy Existing Settings does (w6/m732)",
  },
  "databases.recoveryAllowListCopied": {
    message:
      "Список разрешённых IP-адресов всегда копируется из этой базы данных.",
    description:
      "Restore dialog note: Render always copies the source's IP allow list to a recovery (w6/m732)",
  },
  "databases.recoveryCustomize": {
    message: "Настроить восстановление",
    description:
      "Restore dialog button after No, and the title of the step it opens (Render's Customize Recovery, w6/m732)",
  },
  "databases.recoveryCustomizeBody": {
    message:
      "Выберите тариф и окружение новой базы данных. Тарифы ниже тарифа этой базы данных не предлагаются.",
    description:
      "Customize Recovery description: plan and environment, never a plan below the source's (w6/m732)",
  },
  "databases.recoveryCustomizePlan": {
    message: "Тариф",
    description: "Customize Recovery plan list label",
  },
  "databases.recoveryCustomizeEnvironmentPick": {
    message: "Выберите окружение",
    description: "Customize Recovery environment select placeholder",
  },
  "databases.recoveryCustomizeProjectPick": {
    message: "Выберите проект",
    description: "Customize Recovery project select placeholder",
  },
  "databases.recoveryCustomizeBack": {
    message: "Назад",
    description:
      "Customize Recovery button back to the restore dialog's first step",
  },
  "databases.recoveryCustomizeSourceUnavailable": {
    message: "Не удалось прочитать настройки этой базы данных.",
    description:
      "Customize Recovery error when the source database's plan and placement cannot be read",
  },
  "databases.recoveryExportStarted": {
    message: "Экспорт запущен.",
    description: "Toast after an export is triggered",
  },
  "databases.recoveryExportError": {
    message: "Не удалось запустить экспорт. Попробуйте ещё раз.",
    description: "Toast when an export request fails",
  },
  "databases.recoveryRestoreStarted": {
    message: "Восстановление в {name}…",
    description: "Toast after a restore request is accepted",
  },
  "databases.recoveryRestoreError": {
    message: "Не удалось выполнить восстановление. Попробуйте ещё раз.",
    description: "Toast when a restore request fails",
  },
  "databases.accessTitle": {
    message: "Контроль доступа",
    description: "Access-control panel card title",
  },
  "databases.accessDescription": {
    message:
      "Ограничивайте внешнюю точку доступа и управляйте пользователями базы данных.",
    description: "Access-control panel card description",
  },
  "databases.accessAllowList": {
    message: "Список разрешённых IP",
    description:
      "Access panel section heading (external-endpoint CIDR allowlist)",
  },
  "databases.accessAllowListHint": {
    message:
      "Сохранение правил CIDR включает внешний доступ для подходящих исходных IP. Сохранение пустого списка блокирует внешние подключения. Внутренний доступ не меняется.",
    description: "Access panel IP allowlist helper text",
  },
  "databases.accessAllowListInternalOnly": {
    message:
      "Внешние подключения отключены. Сохраните одно или несколько правил IP, чтобы включить доступ.",
    description: "External access is disabled; saving rules enables it",
  },
  "databases.accessAllowListEmpty": {
    message:
      "Правил IP нет. Сохраните пустой список, чтобы заблокировать внешние подключения.",
    description: "Empty datastore allowlist draft and the effect of saving it",
  },
  "databases.accessAllowListAdd": {
    message: "Добавить",
    description: "Access panel button to add a CIDR to the draft allowlist",
  },
  "databases.accessAllowListDescription": {
    message: "Описание (необязательно)",
    description:
      "Placeholder for the optional per-entry allowlist description input",
  },
  "databases.accessAllowListCIDR": {
    message: "Новый блок CIDR",
    description: "Accessible label for the add-row CIDR input",
  },
  "databases.accessAllowListCIDRRule": {
    message: "Блок CIDR для правила {number}",
    description: "Accessible label for an existing allowlist CIDR row",
  },
  "databases.accessAllowListDescriptionLabel": {
    message: "Описание нового правила",
    description: "Accessible label for the add-row description input",
  },
  "databases.accessAllowListDescriptionRule": {
    message: "Описание для правила {number}",
    description: "Accessible label for an existing allowlist description row",
  },
  "databases.accessAllowListRemove": {
    message: "Удалить {cidr}",
    description: "Accessible label to remove a CIDR chip",
  },
  "databases.accessAllowListMoveUp": {
    message: "Переместить {cidr} выше",
    description: "Accessible label to move an allowlist entry earlier",
  },
  "databases.accessAllowListMoveDown": {
    message: "Переместить {cidr} ниже",
    description: "Accessible label to move an allowlist entry later",
  },
  "databases.accessAllowListInvalid": {
    message: "Введите уникальные корректные блоки CIDR IPv4 или IPv6.",
    description: "Validation error for database allowlist entries",
  },
  "databases.accessAllowListSave": {
    message: "Сохранить список",
    description: "Access panel button to persist the allowlist",
  },
  "databases.accessAllowListSaved": {
    message: "Список обновлён.",
    description: "Toast after saving the IP allowlist",
  },
  "databases.accessAllowListError": {
    message: "Не удалось сохранить список. Попробуйте ещё раз.",
    description: "Toast when saving the allowlist fails",
  },
  "databases.accessCredentials": {
    message: "Учётные данные",
    description:
      "Access panel section heading (Postgres credentials, Render's Credentials section)",
  },
  "databases.accessCredentialsHint": {
    message:
      "Добавьте новые учётные данные по умолчанию, чтобы сменить пароль базы данных. Данные подключения переключатся на них, а связанные сервисы подхватят их при следующей синхронизации Blueprint. Старые учётные данные работают, пока вы их не удалите. Оставьте имя пользователя пустым, и оно будет создано автоматически.",
    description: "Access panel credentials helper text",
  },
  "databases.accessCredentialDefault": {
    message: "По умолчанию",
    description: "Badge on the database's default credential",
  },
  "databases.accessCredentialAdd": {
    message: "Новые учётные данные по умолчанию",
    description:
      "Access panel button to create a credential that becomes the default",
  },
  "databases.accessCredentialName": {
    message: "Имя пользователя для новых учётных данных",
    description: "Accessible label for the new-credential username input",
  },
  "databases.accessCredentialNamePlaceholder": {
    message: "Имя пользователя (необязательно)",
    description:
      "Placeholder of the new-credential username input: it may stay blank, and a username is generated (Render, w6/197)",
  },
  "databases.accessCredentialNameTooLong": {
    message: "Имя пользователя не может быть длиннее {max} символов.",
    description:
      "Add-user validation: Render's add-user form takes a username of at most {max} (50) characters (w6/290)",
  },
  "databases.accessCredentialDelete": {
    message: "Удалить {name}",
    description: "Accessible label to delete a database credential",
  },
  "databases.accessCredentialDeleteTitle": {
    message: "Удалить учётные данные {name}?",
    description:
      "Title of the confirmation before deleting a database credential (w4/551)",
  },
  "databases.accessCredentialDeleteBody": {
    message:
      "Все подключения, использующие {name}, немедленно перестанут работать, включая сервисы, в переменных окружения которых хранится строка подключения с ними. Это действие нельзя отменить.",
    description:
      "Body of the credential delete confirmation: retiring the login breaks its clients at once (w4/551)",
  },
  "databases.accessCredentialDeleteConfirm": {
    message: "Удалить учётные данные",
    description:
      "Confirm button of the credential delete confirmation (w4/551)",
  },
  "databases.accessCredentialDefaultLocked": {
    message:
      "Учётные данные по умолчанию удалить нельзя. Сначала добавьте новые учётные данные по умолчанию.",
    description: "Why the delete button is disabled on the default credential",
  },
  "databases.accessCredentialCreated": {
    message:
      "{name} теперь используется по умолчанию. Пароль указан в данных подключения.",
    description: "Toast after creating a credential",
  },
  "databases.accessCredentialCreatedSuspended": {
    message:
      "{name} теперь используется по умолчанию. Данные подключения переключатся на эти учётные данные, когда вы возобновите базу данных.",
    description:
      "Toast after creating a credential on a suspended database: connection info keeps the previous default until a resume applies the new one",
  },
  "databases.accessCredentialError": {
    message: "Не удалось создать учётные данные. Попробуйте ещё раз.",
    description: "Toast when creating a credential fails",
  },
  "databases.accessCredentialDeleted": {
    message: "Отзыв {name} запрошен.",
    description:
      "Toast after deleting a credential: the login is retired asynchronously on the next reconcile, so this confirms accepted intent, not a completed revocation",
  },
  "databases.accessCredentialDeleteError": {
    message: "Не удалось удалить {name}. Попробуйте ещё раз.",
    description: "Toast when deleting a credential fails",
  },
  "databases.connPooledInternal": {
    message: "Внутреннее подключение через пул",
    description:
      "Connections card: the pooled-string label (in-cluster, w6/m1096)",
  },
  "databases.poolerPlanUnsupported": {
    message:
      "Этот тариф не поддерживает пул подключений. Выберите тариф с такой поддержкой, прежде чем включать пулер.",
    description:
      "General card: under the Connection Pool switch on a plan that cannot pool (w6/m1096)",
  },
  "databases.connPooledExternal": {
    message: "Внешнее подключение через пул",
    description: "Connections card: the pooled-string label (public, w6/m1096)",
  },
  "databases.connPooledReplicaInternal": {
    message: "Внутреннее подключение через пул, реплика для чтения {name}",
    description:
      "Connections card: a read replica's in-cluster pooled-string label (w6/m458, w6/m1096)",
  },
  "databases.connPooledReplicaExternal": {
    message: "Внешнее подключение через пул, реплика для чтения {name}",
    description:
      "Connections card: a read replica's public pooled-string label (w6/m458, w6/m1096)",
  },
  "databases.connPoolerStarting": {
    message:
      "Пул подключений запускается. Когда PgBouncer будет готов, снова откройте данные подключения, чтобы получить строки подключения через пул.",
    description:
      "Connections card, after a reveal, when pooling is on but the operator has not published the pooler hosts yet (w2/m307, w6/m1096)",
  },
  "databases.poolerToggleLabel": {
    message: "Пул подключений",
    description:
      "General card: the Connection Pool switch's label (Render's Info > General > Connection Pool, w2/m307, w6/m1096)",
  },
  "databases.poolerHint": {
    message:
      "Запускайте пул подключений (PgBouncer) рядом с вашим экземпляром. Его строки подключения находятся в разделе «Подключения».",
    description:
      "General card: help under the Connection Pool switch's label, Render's 'Run a connection pool alongside your instance.' (w6/m1096)",
  },
  "databases.poolerEnableTitle": {
    message: "Включить пул подключений для {name}?",
    description:
      "Connection-pool enable confirmation title; {name} is the database",
  },
  "databases.poolerDisableTitle": {
    message: "Отключить пул подключений для {name}?",
    description:
      "Connection-pool disable confirmation title; {name} is the database",
  },
  "databases.poolerEnableBody": {
    message:
      "Прямые подключения не затрагиваются: существующие клиенты продолжают использовать их, пока вы не переведёте их на строку подключения через пул. Строки подключения через пул появятся в разделе «Подключения», когда PgBouncer будет готов.",
    description:
      "Connection-pool enable confirmation body. bex creates PgBouncer and restarts nothing, where Render restarts or fails over (docs/ADR018/bex-ahead-of-render.md, w6/m1093); the pooled strings are on the Connections card (w6/m1096)",
  },
  "databases.poolerDisableBody": {
    message:
      "Прямые подключения не затрагиваются. Строки подключения через пул перестанут работать, поэтому сначала переведите использующих их клиентов на прямую строку подключения.",
    description:
      "Connection-pool disable confirmation body. bex deletes PgBouncer and restarts nothing (w6/m1093)",
  },
  "databases.poolerEnableConfirm": {
    message: "Включить пул подключений",
    description: "Connection-pool enable confirmation button (Render's label)",
  },
  "databases.poolerDisableConfirm": {
    message: "Отключить пул подключений",
    description: "Connection-pool disable confirmation button",
  },
  "databases.poolerEnableSuccess": {
    message: "Пул подключений для {name} включается.",
    description: "Toast after the connection-pool enable was accepted",
  },
  "databases.poolerDisableSuccess": {
    message: "Пул подключений для {name} отключается.",
    description: "Toast after the connection-pool disable was accepted",
  },
  "databases.poolerEnableError": {
    message: "Не удалось включить пул подключений для {name}.",
    description: "Fallback toast when enabling the connection pool fails",
  },
  "databases.poolerDisableError": {
    message: "Не удалось отключить пул подключений для {name}.",
    description: "Fallback toast when disabling the connection pool fails",
  },
  "databases.haTitle": {
    message: "Высокая доступность",
    description: "HA panel card title",
  },
  "databases.haDescription": {
    message:
      "Реплицируемый кластер с автоматическим переключением при сбое. Когда функция включена, резервный инстанс всегда готов взять нагрузку на себя.",
    description: "HA panel card description",
  },
  "databases.haStatus": {
    message: "Статус",
    description: "HA panel status row label",
  },
  "databases.haEnabled": {
    message: "Включена",
    description: "HA panel status value when HA is active",
  },
  "databases.haDisabled": {
    message: "Отключена",
    description: "HA panel status value when HA is off",
  },
  "databases.haFailover": {
    message: "Запустить переключение",
    description: "HA panel button to initiate a planned switchover",
  },
  "databases.haFailoverConfirmTitle": {
    message: "Запустить переключение для {name}?",
    description: "Failover-confirmation dialog title",
  },
  "databases.haFailoverConfirmBody": {
    message:
      "Резервный инстанс станет основным. Во время переключения подключения ненадолго прервутся. Переключение при исправном основном инстансе почти никогда не приводит к потере данных, но изменения, внесённые в основной инстанс за последние несколько секунд до переключения, могут быть потеряны.",
    description:
      "Failover-confirmation dialog body; Render's caveat that a failover almost never loses data (w6/m1093)",
  },
  "databases.haFailoverCancel": {
    message: "Отмена",
    description: "Failover-confirmation dialog cancel button",
  },
  "databases.haFailoverConfirm": {
    message: "Запустить переключение",
    description: "Failover-confirmation dialog confirm button",
  },
  "databases.haFailoverSuccess": {
    message: "Переключение для {name} запущено.",
    description: "Toast after a failover request is accepted",
  },
  "databases.haFailoverError": {
    message:
      "Не удалось запустить переключение для {name}. Попробуйте ещё раз.",
    description: "Toast when a failover request fails",
  },
  "databases.haReadReplicas": {
    message: "Реплики для чтения",
    description: "HA panel section heading for named read replicas",
  },
  "databases.haReadReplicasEmpty": {
    message: "Именованных реплик для чтения нет.",
    description: "HA panel empty state for read replicas",
  },
  "databases.haReplicaInternal": {
    message: "Внутренний",
    description: "HA panel replica connection label (in-cluster host)",
  },
  "databases.haReplicaExternal": {
    message: "Внешний",
    description: "HA panel replica connection label (public SNI host)",
  },
  "databases.haAddReplica": {
    message: "Добавить реплику для чтения",
    description:
      "HA panel button that opens the add-read-replica dialog (w5/m138)",
  },
  "databases.haAddReplicaTitle": {
    message: "Добавить реплику для чтения",
    description: "Add-read-replica dialog title",
  },
  "databases.haAddReplicaBody": {
    message:
      "Реплика для чтения — это отдельный оплачиваемый инстанс, который получает данные от основного и обрабатывает запросы только на чтение по собственному адресу.",
    description: "Add-read-replica dialog description",
  },
  "databases.haReplicaNameLabel": {
    message: "Название",
    description: "Add-read-replica dialog name field label",
  },
  "databases.haReplicaNameHint": {
    message:
      "Строчные буквы, цифры и дефисы, до {max} символов. Название становится частью имени хоста реплики.",
    description: "Add-read-replica name hint; max is the API's length limit",
  },
  "databases.haReplicaNameInvalid": {
    message:
      "Используйте от 1 до {max} строчных букв, цифр или дефисов; имя должно начинаться и заканчиваться буквой или цифрой.",
    description:
      "Add-read-replica name error; mirrors the API's POSTGRES_READ_REPLICA_NAME_INVALID",
  },
  "databases.haReplicaNameDuplicate": {
    message:
      "У этой базы данных уже есть реплика для чтения с названием {name}.",
    description: "Add-read-replica name error for a name already in use",
  },
  "databases.haAddReplicaSubmit": {
    message: "Добавить реплику",
    description: "Add-read-replica dialog submit button",
  },
  "databases.haAddReplicaSuccess": {
    message: "Реплика для чтения {name} создаётся.",
    description: "Toast after a read replica is added",
  },
  "databases.haAddReplicaError": {
    message: "Не удалось добавить реплику для чтения {name}.",
    description: "Toast when adding a read replica fails",
  },
  "databases.haRemoveReplica": {
    message: "Удалить",
    description: "HA panel per-replica remove button",
  },
  "databases.haRemoveReplicaTitle": {
    message: "Удалить реплику для чтения {name}?",
    description: "Remove-read-replica confirmation title",
  },
  "databases.haRemoveReplicaBody": {
    message:
      "Её инстанс будет удалён, а строки подключения перестанут работать. Основной инстанс не затрагивается.",
    description: "Remove-read-replica confirmation body",
  },
  "databases.haRemoveReplicaConfirm": {
    message: "Удалить реплику",
    description: "Remove-read-replica confirm button",
  },
  "databases.haRemoveReplicaSuccess": {
    message: "Реплика для чтения {name} удаляется.",
    description: "Toast after a read replica is removed",
  },
  "databases.haRemoveReplicaError": {
    message: "Не удалось удалить реплику для чтения {name}.",
    description: "Toast when removing a read replica fails",
  },
  "databases.haReplicaPlanUnsupported": {
    message: "Реплики для чтения недоступны на тарифе этой базы данных.",
    description: "Why Add read replica is disabled: the plan allows none",
  },
  "databases.haReplicaLimitReached": {
    message: "У этой базы данных максимальное число реплик для чтения: {max}.",
    description:
      "Why Add read replica is disabled: the plan's replica limit is reached",
  },
  "databases.haReplicaStorageTooSmall": {
    message:
      "Для реплик для чтения нужно минимум {min} ГБ хранилища; у этой базы данных {current} ГБ.",
    description:
      "Why Add read replica is disabled: storage is below the replica minimum",
  },
  "databases.haNotEnabled": {
    message: "Высокая доступность для этой базы данных не включена.",
    description: "HA panel line when HA is off on a plan that offers it",
  },
  "databases.haPlanUnsupported": {
    message:
      "Для высокой доступности нужен тариф минимум с 1 CPU. Тариф этой базы данных её не поддерживает.",
    description:
      "HA panel state when HA is off and the current plan is below 1 CPU (w8/m43, Render's rule)",
  },
  "databases.haToggleLabel": {
    message: "Высокая доступность",
    description: "Accessible name of the HA panel's on/off switch (w2/m171)",
  },
  "databases.haStarting": {
    message:
      "Резервный инстанс запускается на другом узле. Переключение станет доступно, когда он будет готов.",
    description:
      "HA panel line while HA is on but the standby is not ready yet",
  },
  "databases.haStopping": {
    message: "Высокая доступность отключается. Резервный инстанс удаляется.",
    description: "HA panel line while HA is off but the standby still runs",
  },
  "databases.haEnableTitle": {
    message: "Включить высокую доступность для {name}?",
    description: "HA enable confirmation title",
  },
  "databases.haEnableBody": {
    message:
      "Для включения HA требуется перезапуск базы данных. База данных будет временно недоступна (обычно менее пяти минут). Затем на другом узле работает резервный инстанс с тем же вычислительным планом и хранилищем, что и основной; он автоматически берёт нагрузку на себя при сбое основного и оплачивается так же, как основной.",
    description:
      "HA enable confirmation body: Render's restart warning, then the standby's plan and storage (w6/m1093)",
  },
  "databases.haEnablePrice": {
    message: "Резервный инстанс добавит {price}.",
    description:
      "HA enable confirmation price note; {price} is a formatted monthly price: the standby's plan plus its own storage, as the plan review prices it (w6/m1093)",
  },
  "databases.haEnableConfirm": {
    message: "Включить HA",
    description: "HA enable confirmation button (Render's label)",
  },
  "databases.haDisableTitle": {
    message: "Отключить высокую доступность для {name}?",
    description: "HA disable confirmation title",
  },
  "databases.haDisableBody": {
    message:
      "Резервный инстанс удаляется. Если основной откажет, база данных будет недоступна до восстановления.",
    description: "HA disable confirmation body",
  },
  "databases.haDisableConfirm": {
    message: "Отключить высокую доступность",
    description: "HA disable confirmation button",
  },
  "databases.haEnableSuccess": {
    message: "Высокая доступность для {name} включается.",
    description: "Toast after HA was enabled",
  },
  "databases.haDisableSuccess": {
    message: "Высокая доступность для {name} отключается.",
    description: "Toast after HA was disabled",
  },
  "databases.haEnableError": {
    message: "Не удалось включить высокую доступность для {name}.",
    description: "Fallback toast when enabling HA fails",
  },
  "databases.haDisableError": {
    message: "Не удалось отключить высокую доступность для {name}.",
    description: "Fallback toast when disabling HA fails",
  },
  "databases.planPickerHAUnsupported": {
    message:
      "{name} не поддерживает высокую доступность (нужно минимум 1 CPU). Сначала отключите высокую доступность.",
    description:
      "Plan picker refusal when an HA database selects a plan below 1 CPU; mirrors the API message (w8/m43)",
  },
  "databases.planPickerStorageUnsupported": {
    message:
      "{name} допускает до {max} ГБ хранилища. У этой базы данных {current} ГБ, и уменьшить их нельзя. Выберите тариф с достаточным объёмом хранилища.",
    description: "Plan change blocked by the database's existing storage",
  },
  "databases.planPickerReplicasUnsupported": {
    message:
      "Лимит реплик для чтения на {name}: {max}. У этой базы данных их {current}.",
    description: "Plan change blocked by the database's read replicas",
  },
  "databases.planPickerAutoscalingUnsupported": {
    message:
      "{name} не поддерживает автомасштабирование диска. Сначала отключите автомасштабирование диска.",
    description: "Plan change blocked while disk autoscaling is enabled",
  },
  "databases.planPickerPoolerUnsupported": {
    message: "{name} не поддерживает пул подключений. Сначала отключите пулер.",
    description: "Plan change blocked while a connection pooler is enabled",
  },
  "databases.planTitle": {
    message: "Тариф вычислений",
    description: "Database detail plan-picker card title",
  },
  "databases.planDescription": {
    message:
      "Измените тариф вычислений. База данных без резервного инстанса перезапускается для применения изменения и будет недоступна минуту-две. Ваши данные сохраняются.",
    description: "Database detail plan-picker card description",
  },
  "databases.planPickerSave": {
    message: "Сохранить",
    description: "Database plan-picker save button",
  },
  "databases.planPickerCancel": {
    message: "Отмена",
    description: "Database plan-picker cancel / reset button",
  },
  "databases.reviewComputeLead": {
    message: "Проверьте выбранные параметры вычислений и хранилища.",
    description:
      "Postgres plan review: the lead of a compute plan change's review (Render's copy)",
  },
  "databases.reviewStorageLead": {
    message: "Проверьте выбранный объём хранилища.",
    description:
      "Postgres plan review: the lead of a storage change's review (Render's copy)",
  },
  "databases.reviewEditHighAvailability": {
    message: "Изменить высокую доступность",
    description:
      "Postgres plan review: accessible name of the High availability line's Edit button, which goes to the High Availability section",
  },
  "databases.reviewReplicaCount_one": {
    message: "{count} реплика",
    description:
      "Postgres plan review: the Read replicas line's figure, the database's replica count",
  },
  "databases.reviewReplicaCount_few": {
    message: "{count} реплики",
    description:
      "Postgres plan review: the Read replicas line's figure, the database's replica count",
  },
  "databases.reviewReplicaCount_many": {
    message: "{count} реплик",
    description:
      "Postgres plan review: the Read replicas line's figure, the database's replica count",
  },
  "databases.reviewReplicaCount_other": {
    message: "{count} реплики",
    description:
      "Postgres plan review: the Read replicas line's figure, the database's replica count",
  },
  "databases.reviewStorageInstances_one": {
    message: "{size} ГБ (x{count} инстанс)",
    description:
      'Postgres plan review: the Storage line\'s figure when the size is billed on several instances (primary, HA standby, read replicas); Render writes "GB (x3 instances)"',
  },
  "databases.reviewStorageInstances_few": {
    message: "{size} ГБ (x{count} инстанса)",
    description:
      'Postgres plan review: the Storage line\'s figure when the size is billed on several instances (primary, HA standby, read replicas); Render writes "GB (x3 instances)"',
  },
  "databases.reviewStorageInstances_many": {
    message: "{size} ГБ (x{count} инстансов)",
    description:
      'Postgres plan review: the Storage line\'s figure when the size is billed on several instances (primary, HA standby, read replicas); Render writes "GB (x3 instances)"',
  },
  "databases.reviewStorageInstances_other": {
    message: "{size} ГБ (x{count} инстанса)",
    description:
      'Postgres plan review: the Storage line\'s figure when the size is billed on several instances (primary, HA standby, read replicas); Render writes "GB (x3 instances)"',
  },
  "databases.reviewUnavailableSeconds": {
    message:
      "Во время обновления база данных будет недоступна несколько секунд.",
    description:
      "Postgres plan review warning: a database with high availability fails over to its standby, so the outage is seconds (Render's copy)",
  },
  "databases.reviewUnavailableMinutes": {
    message:
      "Во время обновления база данных будет недоступна несколько минут.",
    description:
      "Postgres plan review warning: a database without high availability restarts its only instance, so the outage is minutes (Render's copy)",
  },
  "databases.reviewUnavailableReplicasSeconds": {
    message:
      "Во время обновления база данных и её реплики будут недоступны несколько секунд.",
    description:
      "Postgres plan review warning: as reviewUnavailableSeconds, for a database with read replicas, which restart too (Render's copy)",
  },
  "databases.reviewUnavailableReplicasMinutes": {
    message:
      "Во время обновления база данных и её реплики будут недоступны несколько минут.",
    description:
      "Postgres plan review warning: as reviewUnavailableMinutes, for a database with read replicas, which restart too (Render's copy)",
  },
  "databases.reviewUpdateCompute": {
    message: "Обновить вычисления",
    description:
      "Postgres plan review: the button that applies a compute plan change (Render's copy)",
  },
  "databases.reviewUpdateStorage": {
    message: "Обновить хранилище",
    description:
      "Postgres plan review: the button that applies a storage change (Render's copy)",
  },
  "databases.planPickerSuccess": {
    message: "Обновление тарифа до {name}…",
    description: "Toast after a plan update is accepted",
  },
  "databases.planPickerError": {
    message: "Не удалось обновить тариф. Попробуйте ещё раз.",
    description: "Toast when a plan update fails",
  },
  "databases.storageTitle": {
    message: "Хранилище",
    description:
      "Plan section Storage row heading (Render's Plan page Storage section, w2/m307)",
  },
  "databases.storageSize": {
    message: "{size} ГБ",
    description: "Plan section Storage row: the allocated storage",
  },
  "databases.storageFixed": {
    message:
      "У бесплатных баз данных фиксированное хранилище. Перейдите на платный тариф, чтобы увеличить его.",
    description:
      "Why the Storage Edit button is disabled on a free database (bex-api POSTGRES_STORAGE_PLAN_UNSUPPORTED)",
  },
  "databases.storageAlmostFull": {
    message:
      "База данных почти заполнена. Это может привести к ошибкам чтения и записи и помешать автоматическому резервному копированию. Попробуйте освободить место в базе данных или {action}.",
    description:
      "Render's almost-full warning at the top of a Postgres database's Info, Plan and Recovery pages (w3/m656): more than 80% of its storage used and less than 5 GiB left. {action} is databases.storageAlmostFullIncrease or databases.storageAlmostFullUpgrade, drawn as a link to the Plan page, or databases.storageAlmostFullSupport",
  },
  "databases.storageAlmostFullIncrease": {
    message: "увеличить её хранилище",
    description:
      "The almost-full warning's ending for storage that can grow: a link to the Plan page's Storage control (Render's copy)",
  },
  "databases.storageAlmostFullUpgrade": {
    message: "перейти на тариф вычислений с большим объёмом хранилища",
    description:
      "The almost-full warning's ending for a plan whose storage is fixed: a link to the Plan page's plan picker (Render's copy)",
  },
  "databases.storageAlmostFullSupport": {
    message: "{support}, чтобы создать индивидуальный тариф вычислений",
    description:
      "The almost-full warning's ending for storage already at its plan's maximum, which no plan grows further (Render's copy); plain text",
  },
  "databases.storageFullTitle": {
    message: "База данных приостановлена: хранилище заполнено",
    description:
      "Title of the notice at the top of a database's Info page when bex suspended it because its storage was full (w6/m730)",
  },
  "databases.storageFullSuspended": {
    message:
      "База данных превысила лимит хранилища и была приостановлена, чтобы не допустить потери данных. Нажмите {resume} внизу этой страницы. После этого у вас есть 30 минут, чтобы {action}, иначе она будет снова приостановлена.",
    description:
      "Body of that notice: Render's 'Running out of storage' steps. {resume} is databases.dangerResume, drawn as a link to the danger zone's button at the bottom of the page; {action} is databases.storageAlmostFullIncrease or databases.storageAlmostFullUpgrade, drawn as a link to the Plan page, or databases.storageAlmostFullSupport",
  },
  "databases.storageFullUnavailableTitle": {
    message: "База данных недоступна: хранилище заполнено",
    description:
      "Title of the notice at the top of a database's Info page while it is unavailable because its storage is full (w6/m730 t005)",
  },
  "databases.storageFullUnavailable": {
    message:
      "В базе данных закончилось место в хранилище, и она не может запуститься. Чтобы её не приостановили, нужно {action}.",
    description:
      "Body of that notice: Render's 'becomes unhealthy' until storage is added. {action} is databases.storageAlmostFullIncrease or databases.storageAlmostFullUpgrade, drawn as a link to the Plan page, or databases.storageAlmostFullSupport",
  },
  "databases.recoveryFailedTitle": {
    message: "Восстановление не удалось",
    description:
      "Title of the notice at the top of a failed point-in-time recovery's Info page (w6/m731)",
  },
  "databases.recoveryFailedDelete": {
    message:
      "Кнопка {delete} находится внизу этой страницы. Исходная база данных и её резервные копии не меняются.",
    description:
      "Last line of that notice. {delete} is databases.dangerDelete, drawn as a link to the danger zone's button at the bottom of the page",
  },
  "databases.storageEdit": {
    message: "Изменить",
    description:
      "Plan section Storage row button that opens the storage dialog",
  },
  "databases.storageEditAria": {
    message: "Изменить хранилище",
    description: "Accessible name of the Storage row's Edit button",
  },
  "databases.storageEditTitle": {
    message: "Изменить хранилище для {name}",
    description: "Storage dialog title; {name} is the database",
  },
  "databases.storageEditBody": {
    message:
      "Введите любое число, кратное {step} ГБ и превышающее текущие {current} ГБ. После увеличения хранилище нельзя уменьшить.",
    description:
      "Storage dialog description (Render: storage only grows, in 5 GB steps)",
  },
  "databases.storageEditLabel": {
    message: "Хранилище (ГБ)",
    description: "Storage dialog size field label",
  },
  "databases.storageCooldownLead": {
    message: "Хранилище недавно увеличили, повторное увеличение возможно",
    description:
      'Plan page note while the server\'s 6-hour storage cooldown runs; a relative time ("in 3 hours") follows the sentence',
  },
  "databases.storageEditStep": {
    message: "Введите целое число, кратное {step} ГБ.",
    description: "Storage dialog validation: not a whole multiple of 5 GB",
  },
  "databases.storageEditNotGreater": {
    message:
      "Введите значение больше текущих {current} ГБ. Хранилище нельзя уменьшить.",
    description:
      "Storage dialog validation: the size is not above the current storage",
  },
  "databases.storageEditTooLarge": {
    message: "{name} допускает до {max} ГБ хранилища.",
    description:
      "Storage dialog validation: the size is above the plan's maximum; {name} is the plan",
  },
  "databases.storageEditSave": {
    message: "Сохранить",
    description: "Storage dialog submit button",
  },
  "databases.storageEditSuccess": {
    message: "Увеличение хранилища до {size} ГБ…",
    description: "Toast after a storage increase is accepted",
  },
  "databases.storageEditError": {
    message: "Не удалось обновить хранилище. Попробуйте ещё раз.",
    description:
      "Storage dialog fallback error when the server gives no reason",
  },
  "databases.nameEdit": {
    message: "Изменить название базы данных",
    description: "Accessible label for the database-name edit-in-place pencil",
  },
  "databases.nameDescription": {
    message:
      "Измените отображаемое название. ID базы данных и все данные подключения остаются прежними.",
    description: "Database detail rename row description",
  },
  "databases.nameSuccess": {
    message: "База данных переименована в {name}.",
    description: "Toast after a database rename succeeds",
  },
  "databases.nameError": {
    message: "Не удалось переименовать базу данных. Попробуйте ещё раз.",
    description: "Toast when a database rename fails unexpectedly",
  },
  "databases.nameConflict": {
    message:
      "База данных с таким названием уже существует в этом рабочем пространстве.",
    description: "Toast when a database rename collides with another name",
  },
  "databases.nameInvalid": {
    message:
      "Введите название длиной до 100 символов без переводов строк и управляющих символов.",
    description: "Database rename validation message",
  },
  "databases.replicaNameDescription": {
    message: "Уникальное название вашей базы данных.",
    description:
      "Render's helper under a read replica's Name on its Info (w6/m1160)",
  },
  "databases.replicaNameConflict": {
    message: "У этого Postgres уже есть реплика для чтения с таким названием.",
    description:
      "Inline error when a read replica rename collides with another replica of the same Postgres",
  },
  "databases.insightsTitle": {
    message: "Аналитика",
    description: "Database insights panel card title",
  },
  "databases.insightsDescription": {
    message:
      "Данные о процессах, производительности запросов, хранилище и конфигурации в реальном времени.",
    description: "Database insights panel card description",
  },
  "databases.insightsRefresh": {
    message: "Обновить аналитику",
    description: "Accessible label for the insights refresh button",
  },
  "databases.insightsUnavailable": {
    message: "Недоступно: не удалось прочитать эти данные.",
    description:
      "Insights sub-section error state: the read failed although the database should answer",
  },
  "databases.insightsSuspended": {
    message:
      "Эта база данных приостановлена. Возобновите её, чтобы увидеть аналитику.",
    description: "Insights notice while the database is suspended",
  },
  "databases.insightsCreating": {
    message:
      "Эта база данных ещё создаётся. Аналитика появится, когда она станет доступной.",
    description: "Insights notice while the database is being created",
  },
  "databases.insightsRecovering": {
    message:
      "Эта база данных ещё восстанавливается. Аналитика появится, когда она станет доступной.",
    description:
      "Insights notice while a point-in-time recovery restores its backup",
  },
  "databases.insightsRecoveryFailed": {
    message:
      "Восстановление этой базы данных не удалось, поэтому аналитики нет. Удалите её и запустите новое восстановление из исходной базы данных.",
    description:
      "Insights notice on a failed point-in-time recovery, which stays failed until it is deleted",
  },
  "databases.insightsUpgrading": {
    message:
      "Выполняется офлайн-обновление PostgreSQL. Аналитика вернётся, когда база данных станет доступной.",
    description: "Insights notice while the database is upgrading offline",
  },
  "databases.insightsRestarting": {
    message:
      "Эта база данных перезапускается. Аналитика появится, когда она станет доступной.",
    description:
      "Insights notice while the database is restarting, which includes a resume",
  },
  "databases.insightsSizeTitle": {
    message: "Хранилище",
    description: "Insights panel — database/table sizes sub-section heading",
  },
  "databases.insightsNoSizes": {
    message: "Данных о размерах пока нет.",
    description: "Insights storage empty state",
  },
  "databases.insightsProcessesTitle": {
    message: "Активные процессы",
    description: "Insights panel — pg_stat_activity sub-section heading",
  },
  "databases.insightsNoProcesses": {
    message: "Активных процессов нет.",
    description: "Insights processes empty state",
  },
  "databases.insightsTopQueriesTitle": {
    message: "Самые затратные запросы",
    description: "Insights panel — pg_stat_statements sub-section heading",
  },
  "databases.insightsNoTopQueries": {
    message:
      "Запросов пока нет. Здесь появятся инструкции, которые выполняют ваше приложение и консоль SQL.",
    description:
      "Insights top-queries empty state: the read succeeded and nothing the owner ran is in the list. A failed read, including a missing pg_stat_statements, shows insightsUnavailable instead, so this text must not blame the extension",
  },
  "databases.insightsQueryHidden": {
    message: "Скрыто",
    description:
      "Insights — query cell for a row whose SQL PostgreSQL hides from the reading role",
  },
  "databases.insightsMaskedNote": {
    message:
      "Некоторые строки принадлежат другим ролям базы данных, поэтому PostgreSQL скрывает их SQL в этом представлении. Всё остальное в строке настоящее.",
    description:
      "Insights — explanation shown when at least one process or top-query row has masked SQL",
  },
  "databases.insightsTableScansTitle": {
    message: "Сканирования таблиц",
    description: "Insights panel — pg_stat_user_tables sub-section heading",
  },
  "databases.insightsNoTableScans": {
    message: "Статистики сканирования пользовательских таблиц пока нет.",
    description: "Insights table-scans empty state",
  },
  "databases.insightsParamsDeclaredValue": {
    message: "Заданное значение",
    description: "Declared PostgreSQL parameter observation diagnostic.",
  },
  "databases.insightsParamsObservedValue": {
    message: "Наблюдаемое значение",
    description: "Declared PostgreSQL parameter observation diagnostic.",
  },
  "databases.insightsParamsObservedHint": {
    message:
      "Текущее значение; оно не подтверждает, что запрошенное значение применено.",
    description: "Declared PostgreSQL parameter observation diagnostic.",
  },
  "databases.insightsParamsNotObserved": {
    message:
      "Запрошенное переопределение не наблюдается. Возможно, оно ещё не применено или недопустимо.",
    description: "Declared PostgreSQL parameter observation diagnostic.",
  },
  "databases.insightsParamsObservationUnavailable": {
    message: "Сейчас не удаётся проверить это переопределение.",
    description: "Declared PostgreSQL parameter observation diagnostic.",
  },
  "databases.insightsParamsTitle": {
    message: "Переопределения параметров",
    description:
      "Insights panel — heading for the parameters this database declares (read-only)",
  },
  "databases.insightsParamsDescription": {
    message:
      "Настройки, заданные для этой базы данных до отмены переопределений параметров. Они по-прежнему действуют, но изменить их здесь больше нельзя; задавайте значения по умолчанию для сеанса через ALTER DATABASE … SET в консоли SQL.",
    description:
      "Explains that the declared parameters are read-only legacy settings that still apply, and how to set session defaults instead",
  },
  "databases.insightsEffectiveParamsTitle": {
    message: "Параметры не по умолчанию",
    description: "Insights panel — pg_settings sub-section heading",
  },
  "databases.insightsEffectiveParamsDescription": {
    message:
      "Все действующие сейчас настройки, отличающиеся от значений по умолчанию, включая управляемые платформой. Только для чтения.",
    description:
      "Explains that the pg_settings table is observed configuration, mostly platform-owned, and cannot be edited",
  },
  "databases.insightsNoParams": {
    message: "Все параметры имеют значения по умолчанию.",
    description: "Insights parameter-overrides empty state",
  },
  "databases.insightsColTable": {
    message: "Таблица",
    description: "Insights table column header (table name)",
  },
  "databases.insightsColRelation": {
    message: "Таблица или индекс",
    description:
      "Insights sizes column header (a table's or an index's name; tables and indexes are listed together)",
  },
  "databases.insightsIndexOn": {
    message: "индекс таблицы {table}",
    description:
      "Insights sizes: suffix naming the table an index row belongs to; {table} is the quoted schema-qualified table name",
  },
  "databases.insightsColSize": {
    message: "Размер",
    description: "Insights table column header (relation size)",
  },
  "databases.insightsColUser": {
    message: "Пользователь",
    description: "Insights processes column header (pg role)",
  },
  "databases.insightsColState": {
    message: "Состояние",
    description: "Insights processes column header (active/idle/…)",
  },
  "databases.insightsColDuration": {
    message: "Длительность",
    description: "Insights processes column header (seconds since query start)",
  },
  "databases.insightsColQuery": {
    message: "Запрос",
    description: "Insights column header (SQL text, truncated)",
  },
  "databases.insightsColCalls": {
    message: "Вызовы",
    description: "Insights top-queries column header (invocation count)",
  },
  "databases.insightsColTotalTime": {
    message: "Общее время",
    description: "Insights top-queries column header (total exec time)",
  },
  "databases.insightsColMeanTime": {
    message: "Среднее время",
    description: "Insights top-queries column header (mean exec time per call)",
  },
  "databases.insightsColSeqScans": {
    message: "Послед. сканирования",
    description: "Insights table-scans column header (sequential scan count)",
  },
  "databases.insightsColIdxScans": {
    message: "Индексные сканирования",
    description: "Insights table-scans column header (index scan count)",
  },
  "databases.insightsColLiveRows": {
    message: "Активные строки",
    description:
      "Insights table-scans column header (estimated live row count)",
  },
  "databases.insightsColParam": {
    message: "Параметр",
    description:
      "Insights parameter-overrides column header (pg_settings.name)",
  },
  "databases.insightsColSetting": {
    message: "Значение",
    description:
      "Insights parameter-overrides column header (pg_settings.setting)",
  },
  "databases.insightsColSource": {
    message: "Источник",
    description:
      "Insights parameter-overrides column header (pg_settings.source)",
  },
  "databases.sqlTitle": {
    message: "Консоль SQL",
    description: "Database detail SQL console card title",
  },
  "databases.sqlDescription": {
    message:
      "Выполните одну инструкцию SQL в этой базе данных. Результаты ограничены 500 строками, а запросы прерываются по тайм-ауту через 10 секунд.",
    description: "Database SQL console safety summary",
  },
  "databases.sqlEditorLabel": {
    message: "SQL-запрос",
    description: "Accessible label for the SQL editor",
  },
  "databases.sqlShortcut": {
    message: "Нажмите Ctrl+Enter или ⌘+Enter для запуска",
    description: "SQL console keyboard shortcut hint",
  },
  "databases.sqlCreating": {
    message:
      "Эта база данных ещё создаётся. SQL заработает, когда она станет доступной; ваш запрос и история сохраняются.",
    description: "SQL console notice while the database is creating (w4/177)",
  },
  "databases.sqlRecovering": {
    message:
      "Эта база данных ещё восстанавливается. SQL заработает, когда она станет доступной; ваш запрос и история сохраняются.",
    description:
      "SQL console notice while a point-in-time recovery restores its backup (w6/m731)",
  },
  "databases.sqlRecoveryFailed": {
    message:
      "Восстановление этой базы данных не удалось, поэтому она не может выполнять SQL. Удалите её и запустите новое восстановление из исходной базы данных.",
    description:
      "SQL console notice on a failed point-in-time recovery, which stays failed until it is deleted (w6/203)",
  },
  "databases.sqlUpgrading": {
    message:
      "Выполняется офлайн-обновление PostgreSQL. SQL заработает снова, когда база данных станет доступной; ваш запрос и история сохраняются.",
    description: "SQL console notice while the database is upgrading (w4/177)",
  },
  "databases.sqlRestarting": {
    message:
      "Эта база данных перезапускается. Дождитесь, пока она станет доступной, чтобы выполнять SQL; ваш запрос и история сохраняются.",
    description: "SQL console notice while the database is restarting (w4/177)",
  },
  "databases.sqlSuspended": {
    message:
      "Эта база данных приостановлена. Возобновите её, чтобы выполнять SQL; ваш запрос и история сохраняются.",
    description: "SQL console notice while the database is suspended",
  },
  "databases.sqlRun": {
    message: "Выполнить запрос",
    description: "SQL console run button",
  },
  "databases.sqlRunning": {
    message: "Выполняется…",
    description: "SQL console run button while a query is executing",
  },
  "databases.sqlUnknownError": {
    message: "Не удалось выполнить запрос. Попробуйте ещё раз.",
    description: "SQL console fallback error",
  },
  "databases.sqlReturnedRows_one": {
    message: "Возвращена {count} строка",
    description: "SQL console SELECT result count (singular)",
  },
  "databases.sqlReturnedRows_few": {
    message: "Возвращено {count} строки",
    description: "SQL console SELECT result count (plural)",
  },
  "databases.sqlReturnedRows_many": {
    message: "Возвращено {count} строк",
    description: "SQL console SELECT result count (plural)",
  },
  "databases.sqlReturnedRows_other": {
    message: "Возвращено {count} строки",
    description: "SQL console SELECT result count (plural)",
  },
  "databases.sqlAffectedRows_one": {
    message: "Затронута {count} строка",
    description: "SQL console write result count (singular)",
  },
  "databases.sqlAffectedRows_few": {
    message: "Затронуто {count} строки",
    description: "SQL console write result count (plural)",
  },
  "databases.sqlAffectedRows_many": {
    message: "Затронуто {count} строк",
    description: "SQL console write result count (plural)",
  },
  "databases.sqlAffectedRows_other": {
    message: "Затронуто {count} строки",
    description: "SQL console write result count (plural)",
  },
  "databases.sqlTruncated": {
    message: "Результат ограничен {limit} строками",
    description: "SQL console backend row-cap notice",
  },
  "databases.sqlNull": {
    message: "NULL",
    description: "SQL console null cell value",
  },
  "databases.sqlNullLabel": {
    message: "SQL NULL (нет значения)",
    description:
      "SQL console accessible meaning of a null cell, distinct from the literal text NULL",
  },
  "databases.sqlNoRows": {
    message: "Запрос не вернул строк.",
    description: "SQL console empty result message",
  },
  "databases.sqlPrevious": {
    message: "Назад",
    description: "SQL result pagination previous button",
  },
  "databases.sqlNext": {
    message: "Далее",
    description: "SQL result pagination next button",
  },
  "databases.sqlPage": {
    message: "Страница {page} из {pages}",
    description: "SQL result pagination position",
  },
  "databases.sqlHistory": {
    message: "История запросов",
    description: "SQL console session history heading",
  },
  "databases.sqlClearHistory": {
    message: "Очистить",
    description: "SQL console clear-history button",
  },
  "databases.sqlNoHistory": {
    message: "Здесь появятся запросы, выполненные в этом сеансе браузера.",
    description: "SQL console empty history message",
  },
  "databases.sqlConfirmTitle": {
    message: "Выполнить инструкцию, которая может изменить данные?",
    description: "SQL console write confirmation title",
  },
  "databases.sqlConfirmDescription": {
    message:
      "Эта инструкция не распознана как инструкция только для чтения. Она может изменить или удалить данные базы данных, и bex не сможет это отменить.",
    description: "SQL console write confirmation warning",
  },
  "databases.sqlConfirmCancel": {
    message: "Отмена",
    description: "SQL console write confirmation cancel button",
  },
  "databases.sqlConfirmRun": {
    message: "Выполнить инструкцию",
    description: "SQL console confirmed write action",
  },
  // --- Sidebar and page headings (w3/m641) ---
  "databases.navInfo": {
    message: "Информация",
    description:
      "Postgres sidebar entry and page heading: the database's Info page (general details, connections, access, SQL console)",
  },
  "databases.navLogs": {
    message: "Логи",
    description:
      "Postgres sidebar entry and page heading: the database's Logs page",
  },
  "databases.navMetrics": {
    message: "Метрики",
    description:
      "Postgres sidebar entry and page heading: the database's Metrics page",
  },
  "databases.navPlan": {
    message: "Тариф",
    description:
      "Postgres sidebar entry and page heading: the database's Plan page (compute plan, storage, high availability)",
  },
  "databases.navApps": {
    message: "Приложения",
    description:
      "Postgres sidebar entry and page heading: the database's Apps page (pgAdmin, PgHero)",
  },
  "databases.navRecovery": {
    message: "Восстановление",
    description:
      "Postgres sidebar entry and page heading: the database's Recovery page (point-in-time recovery, exports)",
  },
  "databases.logsRangeLabel": {
    message: "Период времени",
    description: "Managed Postgres log range filter label",
  },
  "databases.logsLoading": {
    message: "Загрузка логов базы данных…",
    description: "Managed Postgres logs loading state",
  },
  "databases.logsEmptyTitle": {
    message: "Логов базы данных пока нет",
    description: "Managed Postgres logs empty-state title",
  },
  "databases.logsEmptyBody": {
    message: "Здесь появится вывод Postgres за выбранный период.",
    description: "Managed Postgres logs empty-state body",
  },
  "databases.fieldNameDescription": {
    message: "Уникальное название инстанса Postgres.",
    description: "Create-Postgres Name row description",
  },
  "databases.fieldDatabaseNameDescription": {
    message:
      "Имя базы (dbname) в Postgres, задаётся только при создании. Оставьте пустым, чтобы сгенерировать его.",
    description:
      "Create-Postgres Database row description: the physical dbname, create-time only",
  },
  "databases.fieldDatabaseUserDescription": {
    message:
      "Пользователь Postgres, которому принадлежит база, задаётся только при создании. Оставьте пустым, чтобы сгенерировать его.",
    description:
      "Create-Postgres User row description: the physical owner role, create-time only",
  },
  "databases.fieldPlanDescription": {
    message:
      "Задайте память и CPU базы данных. Тариф вычислений можно сменить позже.",
    description: "Create-Postgres plan row description (Render's Compute)",
  },
  "databases.planPickerFree": {
    message:
      "Бесплатные базы данных истекают через 30 дней и предназначены для тестирования и прототипирования.",
    description:
      "Render's Free note on the Postgres plan pickers (its `freePlanNotice` for Postgres), above the create page plan list and below an existing database's Plan list when Free is selected (w4/m727)",
  },
  "databases.fieldDiskDescription": {
    message:
      "Ёмкость базы данных в ГБ. Позже её можно увеличить, но не уменьшить.",
    description:
      "Create-Postgres Storage row description (Render: storage only grows)",
  },
  "databases.fieldDiskUnit": {
    message: "ГБ",
    description: "Unit after the create-Postgres storage input",
  },
  "databases.fieldVersionDescription": {
    message: "Основная версия PostgreSQL, на которой работает база данных.",
    description: "Create-Postgres version row description",
  },
  // --- Apps: admin apps (Render's Postgres Apps page, w4/m551) ---
  "databases.adminAppsTitle": {
    message: "Приложения",
    description:
      "Database page Apps section title and navigation label (Render's Postgres Apps page)",
  },
  "databases.adminAppsDescription": {
    message:
      "Разверните приложение для администрирования как веб-сервис в окружении этой базы данных, подключённое к ней по частной сети.",
    description:
      "Database page Apps section description; names no region, which in bex places nothing (ADR128 D7, w10/064)",
  },
  "databases.adminAppsErrorTitle": {
    message: "Не удалось загрузить приложения",
    description: "Database Apps section load error title",
  },
  "databases.adminAppsErrorBody": {
    message:
      "При загрузке приложений этой базы данных что-то пошло не так. Повторите попытку чуть позже.",
    description: "Database Apps section load error body",
  },
  "databases.adminAppPgAdminDescription": {
    message:
      "Универсальное администрирование PostgreSQL. Управляйте схемами, таблицами и индексами. Выполняйте разовые запросы и смотрите их планы.",
    description: "pgAdmin card description (Render's copy)",
  },
  "databases.adminAppPgHeroDescription": {
    message:
      "Панель производительности вашей базы данных. Следите за использованием ресурсов, анализируйте активные подключения и изучайте недавние запросы, чтобы найти узкие места.",
    description: "PgHero card description (Render's copy)",
  },
  "databases.adminAppDocs": {
    message: "Документация",
    description: "Admin app card link to the app's documentation",
  },
  "databases.adminAppDeploy": {
    message: "Развернуть приложение",
    description: "Admin app card button that opens the deploy dialog",
  },
  "databases.adminAppOpen": {
    message: "Открыть приложение",
    description:
      "Deployed admin app card button that opens the app in a new tab",
  },
  "databases.adminAppManage": {
    message: "Управлять",
    description: "Deployed admin app card link to its service page",
  },
  "databases.adminAppDialogTitle": {
    message: "Создать приложение {app}",
    description: "Admin app deploy dialog title; {app} is pgAdmin or PgHero",
  },
  "databases.adminAppDialogDescription": {
    message:
      "Будет развёрнут новый веб-сервис в том же окружении, что и ваша база данных. Его можно настраивать как любой другой веб-сервис.",
    description:
      "Admin app deploy dialog body: Render's sentence without the word region, which in bex places nothing (ADR128 D7, w10/064)",
  },
  "databases.adminAppAuthentication": {
    message: "Аутентификация",
    description: "Admin app deploy dialog login section heading",
  },
  "databases.adminAppAuthenticationHint": {
    message:
      "Мы автоматически сгенерировали имя пользователя и пароль для вашего экземпляра {app}. Их можно изменить ниже.",
    description:
      "Admin app deploy dialog login section text; {app} is the app name",
  },
  "databases.adminAppUsername": {
    message: "Имя пользователя",
    description: "Admin app deploy dialog username field label",
  },
  "databases.adminAppPassword": {
    message: "Пароль",
    description: "Admin app deploy dialog password field label",
  },
  "databases.adminAppShow": {
    message: "Показать: {field}",
    description:
      "Accessible label of the button that unmasks a login field; {field} is its label",
  },
  "databases.adminAppHide": {
    message: "Скрыть: {field}",
    description:
      "Accessible label of the button that masks a login field; {field} is its label",
  },
  "databases.adminAppMonthlyCharges": {
    message: "Ежемесячные платежи",
    description: "Admin app deploy dialog billing section heading",
  },
  "databases.adminAppMonthlyChargesHint": {
    message:
      "Экземпляры веб-сервисов оплачиваются пропорционально, посекундно. Ниже указаны только платежи за {app}.",
    description:
      "Admin app deploy dialog billing section text; {app} is the app name",
  },
  "databases.adminAppBillingStarter": {
    message: "Веб-сервис — экземпляр Starter",
    description:
      "Admin app deploy dialog billing line for a Starter web service",
  },
  "databases.adminAppBillingFree": {
    message: "Веб-сервис — экземпляр Free",
    description: "Admin app deploy dialog billing line for a Free web service",
  },
  "databases.adminAppBillingDisk": {
    message: "Диск — {size} ГБ",
    description:
      "Admin app deploy dialog billing line for its disk; {size} is in GB",
  },
  "databases.adminAppBillingPrice": {
    message: "${usd} / мес.",
    description:
      "Admin app deploy dialog billing line price; {usd} is a dollar amount",
  },
  "databases.adminAppDeploySubmit": {
    message: "Развернуть {app}",
    description: "Admin app deploy dialog submit button; {app} is the app name",
  },
  "databases.adminAppDeployed": {
    message: "{app} развёрнут как {service}.",
    description:
      "Toast after an admin app deploys; {service} is its new service's name",
  },
  "databases.adminAppDeployError": {
    message: "Не удалось создать приложение. Повторить?",
    description: "Admin app deploy dialog generic failure",
  },
  "databases.adminAppPaymentRequired": {
    message:
      "Добавьте способ оплаты в это рабочее пространство, чтобы развернуть {app}.",
    description:
      "Admin app deploy dialog message when billing onboarding was closed without a payment method",
  },
  "databases.adminAppErrorTitle": {
    message: "Ошибка",
    description: "Admin app deploy dialog error title",
  },
  "databases.connectInternalTitle": {
    message: "Внутренний URL базы данных",
    description:
      "Header Connect menu, Internal tab: the private-network URL's title (Render's copy, w3/m675)",
  },
  "databases.connectExternalTitle": {
    message: "Внешний URL базы данных",
    description:
      "Header Connect menu, External tab: the public URL's title (Render's copy, w3/m675)",
  },
  "databases.connectCliTitle": {
    message: "Команда PSQL",
    description:
      "Header Connect menu, External tab: the `bex psql <id>` command's title (Render's copy, w3/m675)",
  },
  "databases.connectCertPendingBody": {
    message:
      "Публично доверенный сертификат выпускается (обычно несколько минут). До этого подключайтесь с CA из карточки «{link}» на странице «Информация» или с sslmode=require. После выпуска внешнему URL CA не нужен, как на Render; откройте «Подключиться» снова, чтобы обновить.",
    description:
      "Header Connect menu, External tab: the note above the external URL while the public database's certificate is pending (w3-routine/247); {link} is databases.connTitle, linking Info's Connections card, where the CA is",
  },
  "databases.connectCertFailedBody": {
    message:
      "Не удалось выпустить публично доверенный сертификат этой базы данных, и bex повторяет попытку автоматически. Пока что работает способ с CA: подключайтесь с CA из карточки «{link}» на странице «Информация» или с sslmode=require.",
    description:
      "Header Connect menu, External tab: the note above the external URL when the public database's certificate failed to issue (w3-routine/247); {link} is databases.connTitle, linking Info's Connections card, where the CA is",
  },
  "databases.datadogKeyLabel": {
    message: "API-ключ Datadog",
    description:
      "Datadog API Key field label on the create form, the Add Datadog API Key dialog, Info's General row and Customize recovery (Render's words, w6/m1098)",
  },
  "databases.datadogKeyHelp": {
    message:
      "API-ключ для отправки метрик в Datadog. Если он задан, включается мониторинг Datadog.",
    description:
      "Help under the Datadog API Key field on the create form and Customize recovery (Render's words, w6/m1098)",
  },
  "databases.datadogSiteLabel": {
    message: "Регион Datadog",
    description:
      "Datadog site select label on the create form, the Add Datadog API Key dialog and Customize recovery (Render's words, w6/m1098)",
  },
  "databases.datadogSiteHelp": {
    message: "Ключ региона для отправки метрик в Datadog.",
    description:
      "Help under the Datadog Region select on the create form and Customize recovery (Render's words, w6/m1098)",
  },
  "databases.datadogSiteDefault": {
    message: "{site} (по умолчанию)",
    description:
      "The default Datadog site's option; {site} is its id, US1 (Render's \"US1 (default)\", w6/m1098)",
  },
  "databases.datadogRecoveryHint": {
    message:
      "Оставьте пустым, чтобы скопировать API-ключ и регион Datadog этой базы данных.",
    description:
      "Customize recovery hint: an empty Datadog API key copies the source's key and region (w6/m1098)",
  },
  "databases.datadogConfigured": {
    message: "Настроен",
    description:
      "Info › General's Datadog API Key toggle when a key is set (Render's words, w6/m1098)",
  },
  "databases.datadogNotConfigured": {
    message: "Не настроен",
    description:
      "Info › General's Datadog API Key toggle when no key is set (Render's words, w6/m1098)",
  },
  "databases.datadogAddTitle": {
    message: "Добавить API-ключ Datadog",
    description:
      "Title of the dialog the Datadog API Key toggle opens (Render's words, w6/m1098)",
  },
  "databases.datadogAddBody": {
    message:
      "Интеграция с Datadog даст вам больше метрик о хосте и диске экземпляров Postgres.",
    description:
      "Add Datadog API Key dialog body, before its Read the docs link (Render's words, w6/m1098)",
  },
  "databases.datadogReadDocs": {
    message: "Читать документацию",
    description:
      "Add Datadog API Key dialog link to the Datadog docs (Render's words, w6/m1098)",
  },
  "databases.datadogKeyRequired": {
    message: "Требуется API-ключ",
    description:
      "Add Datadog API Key dialog: submitted without a key (Render's words, w6/m1098)",
  },
  "databases.datadogKeyTooLong": {
    message: "datadogAPIKey должен содержать не более {max} символов",
    description:
      "Add Datadog API Key dialog: the key is longer than {max} characters (Render's words, naming its form field datadogAPIKey, which is not translated; w6/322)",
  },
  "databases.datadogAddErrorTitle": {
    message: "Ошибка:",
    description:
      "Add Datadog API Key dialog: the title before the server's refusal (Render's words, w6/m1098)",
  },
  "databases.datadogAddError": {
    message: "При добавлении API-ключа Datadog произошла ошибка.",
    description:
      "Add Datadog API Key dialog: the fallback when the server's refusal has no message (w6/m1098)",
  },
  "databases.datadogAddWarning": {
    message:
      "Для включения Datadog нужно перезапустить экземпляр Postgres, что приведёт к кратковременному простою. Реплики тоже будут перезапущены.",
    description:
      "Add Datadog API Key dialog warning about the restart (Render's words, w6/m1098)",
  },
  "databases.datadogAddSubmit": {
    message: "Включить Datadog",
    description:
      "Add Datadog API Key dialog submit button (Render's words, w6/m1098)",
  },
  "databases.datadogRemoveTitle": {
    message: "Удалить API-ключ Datadog",
    description:
      "Title and confirm button of the confirmation the Datadog API Key toggle opens when a key is set (Render's words, w6/m1098)",
  },
  "databases.datadogRemoveBody": {
    message: "Удаление API-ключа Datadog {restart}.",
    description:
      "Remove Datadog API key confirmation body; {restart} is databases.datadogRemoveRestart, in bold (Render's words, w6/m1098)",
  },
  "databases.datadogRemoveRestart": {
    message: "перезапустит базу данных",
    description:
      "The bold end of databases.datadogRemoveBody (Render's words, w6/m1098)",
  },
  "databases.datadogRemoved": {
    message: "API-ключ Datadog удалён.",
    description:
      "Toast after the Datadog API key is removed (Render's words, w6/m1098)",
  },
  "databases.datadogRemoveError": {
    message: "При удалении API-ключа Datadog произошла ошибка.",
    description:
      "Toast when removing the Datadog API key fails (Render's words, w6/m1098)",
  },
  "databases.replicaPrimary": {
    message: "Основной инстанс",
    description:
      "A read replica's General card: the label of the field linking its Postgres's Info, Render's 'Primary' (w6/m1158)",
  },
  "databases.replicaPoolTooltip": {
    message:
      "Реплики повторяют настройку основной базы данных. Чтобы изменить эту реплику, измените основной инстанс.",
    description:
      "A read replica's General card: the tooltip on its disabled Connection Pool switch, Render's words (w6/m1158)",
  },
  "databases.replicaInstanceTitle": {
    message: "Инстанс Postgres",
    description:
      "A read replica's Info: the title of the card showing its compute plan, Render's 'Postgres Instance' (w6/m1158)",
  },
  "databases.replicaComputePlan": {
    message: "Тариф вычислений",
    description:
      "A read replica's Postgres Instance card: the label of its compute plan row, Render's 'Compute Plan' (w6/m1158)",
  },
  "databases.replicaComputePlanNote": {
    message:
      "Реплики следуют тарифу вычислений основной базы данных. Чтобы повысить тариф реплики, повысьте тариф основного инстанса.",
    description:
      "A read replica's Postgres Instance card: why its plan cannot change there, Render's words (w6/m1158)",
  },
  "databases.replicaPlanNotice": {
    message:
      "Реплики следуют тарифу основной базы данных. Чтобы повысить тариф реплики, {link}.",
    description:
      "A read replica's Plan page: Render's one line for a replica; {link} is databases.replicaPlanNoticeLink, linking the primary's Plan (w6/m1158)",
  },
  "databases.replicaPlanNoticeLink": {
    message: "повысьте тариф основного инстанса",
    description:
      "A read replica's Plan page: the link text in databases.replicaPlanNotice, opening the primary's Plan (w6/m1158)",
  },
  "databases.replicaRecoveryNotice": {
    message: "Резервные копии создаются только для основных баз данных.",
    description:
      "A read replica's Recovery page: Render's one line for a replica (w6/m1158)",
  },
  "databases.replicaDelete": {
    message: "Удалить реплику",
    description:
      "A read replica's Info: the button deleting the replica, and its dialog's confirm button, Render's 'Delete Replica' (w6/m1158)",
  },
  "databases.replicaDeleteTitle": {
    message: "Удалить реплику для чтения {name}?",
    description:
      "A read replica's Info: the title of the dialog confirming Delete Replica (w6/m1158)",
  },
  "databases.replicaRestart": {
    message: "Перезапустить реплику",
    description:
      "A read replica's Info: the button restarting the replica alone, Render's 'Restart Replica' (w6/m1158)",
  },
  "databases.replicaRestartBody": {
    message: "Во время перезапуска реплика будет недоступна несколько минут.",
    description:
      "A read replica's Info: Restart Replica's confirmation body, Render's words (w6/m1158)",
  },
};

export default ruDatabases;

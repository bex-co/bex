const ruBlueprints: Record<string, string> = {
  "blueprints.resourceType": "Blueprint",
  "blueprints.pageTitle": "Blueprints",
  "blueprints.cardTitle": "Blueprints",
  "blueprints.colName": "Название",
  "blueprints.colRepo": "Репозиторий",
  "blueprints.colBranch": "Ветка",
  "blueprints.colStatus": "Статус",
  "blueprints.colUpdated": "Последнее обновление",
  "blueprints.createButton": "Новый экземпляр Blueprint",
  "blueprints.createTitle": "Новый экземпляр Blueprint",
  "blueprints.createDescription":
    "Подключите репозиторий с Blueprint-файлом render.yaml, чтобы создать и синхронизировать целый набор сервисов.",
  "blueprints.createSourceTitle": "Подключите репозиторий",
  "blueprints.createBranchLabel": "Ветка",
  "blueprints.createBranchPlaceholder": "main",
  "blueprints.createBranchHint": "Ветка репозитория с файлом render.yaml.",
  "blueprints.createPathLabel": "Путь к Blueprint",
  "blueprints.createNamePlaceholder": "my-stack",
  "blueprints.createPathPlaceholder": "render.yaml",
  "blueprints.createPathHint":
    "Путь к файлу Blueprint в вашем репозитории — подойдёт любой файл .yaml/.yml (напр. infra/bex/stack.yaml). По умолчанию — render.yaml в корне репозитория.",
  "blueprints.createNameLabel": "Название Blueprint",
  "blueprints.createNameTaken":
    "Blueprint с названием {name} уже существует в этом рабочем пространстве. Выберите другое название.",
  "blueprints.createAction": "Развернуть Blueprint",
  "blueprints.createCancel": "Отменить",
  "blueprints.createSuccess": "Blueprint создан",
  "blueprints.createError": "Не удалось создать Blueprint",
  "blueprints.previewTitle": "Проверка конфигурации Blueprint",
  "blueprints.previewSelectSource":
    "Выберите репозиторий и ветку, чтобы проверить файл Blueprint перед развёртыванием.",
  "blueprints.previewLoading": "Получение {path} из вашего репозитория…",
  "blueprints.previewNotFoundTitle": "Файл Blueprint не найден",
  "blueprints.previewNotFoundBody":
    "Файл Blueprint {path} не найден в ветке {branch}.",
  "blueprints.previewFileNotFoundTitle": "Файл Blueprint не найден",
  "blueprints.previewFileNotFoundBody":
    "{path} не существует в ветке {branch}. Проверьте путь или закоммитьте файл в эту ветку.",
  "blueprints.previewFileTooLargeTitle": "Файл Blueprint слишком большой",
  "blueprints.previewFileTooLargeBody":
    "{path} превышает лимит размера Blueprint в 1 МиБ. Уменьшите файл ниже лимита и попробуйте снова.",
  "blueprints.previewBranchNotFoundTitle": "Ветка не найдена",
  "blueprints.previewBranchNotFoundBody":
    "Ветка {branch} не существует в этом репозитории.",
  "blueprints.previewRepoNotFoundTitle": "Репозиторий не найден",
  "blueprints.previewRepoNotFoundBody":
    "Этот репозиторий не существует, или у GitHub App bex нет к нему доступа. Проверьте репозиторий и доступ приложения к репозиториям.",
  "blueprints.previewAccessDeniedTitle": "Доступ запрещён",
  "blueprints.previewAccessDeniedBody":
    "GitHub App bex не имеет права читать этот репозиторий. Проверьте установку и репозитории, к которым предоставлен доступ.",
  "blueprints.previewPublicRepoNotFoundBody":
    "Этот репозиторий не существует на {host} или не является публичным. bex читает Blueprint оттуда только из публичного репозитория.",
  "blueprints.previewPublicAccessDeniedBody":
    "{host} не разрешил bex прочитать этот репозиторий. bex читает Blueprint оттуда только из публичного репозитория.",
  "blueprints.previewHostUnsupportedTitle": "Git-хостинг не поддерживается",
  "blueprints.previewHostUnsupportedBody":
    "Как и Render, bex читает Blueprint из публичного репозитория на github.com, gitlab.com или bitbucket.org. {host} к ним не относится.",
  "blueprints.previewRateLimitedTitle": "{host} ограничивает запросы от bex",
  "blueprints.previewRateLimitedBody":
    "Сейчас слишком много запросов к {host}. Повторите попытку через несколько минут.",
  "blueprints.previewAmbiguousTitle": "Два файла Blueprint",
  "blueprints.previewAmbiguousBody":
    "В этом репозитории в ветке {branch} есть и render.yaml, и bex.yml. Удалите один из них или явно укажите файл выше.",
  "blueprints.previewUnavailableTitle": "Не удалось связаться с {host}",
  "blueprints.previewUnavailableBody":
    "bex не удалось прочитать файл Blueprint из {host}. Повторите попытку через несколько минут.",
  "blueprints.previewInvalidPathExtension":
    "Путь к Blueprint должен указывать на файл .yaml или .yml.",
  "blueprints.previewInvalidPathShape":
    "Путь к Blueprint должен быть чистым путём относительно репозитория (без начального слеша и без ..).",
  "blueprints.previewRetry": "Повторить",
  "blueprints.takeoverResourceTitle": "Перехватить «{name}»?",
  "blueprints.takeoverResourceBody":
    "{kind} «{name}» управляется Blueprint {owner}. Если продолжить, он будет передан этому Blueprint. Введите команду ниже, чтобы продолжить.",
  "blueprints.takeoverResourceBodyOtherOwner":
    "{kind} «{name}» управляется другим Blueprint. Если продолжить, он будет передан этому Blueprint. Введите команду ниже, чтобы продолжить.",
  "blueprints.previewConflictBody":
    "Некоторыми из этих ресурсов уже управляет другой Blueprint. Развёртывание передаст их этому Blueprint; на следующем шаге вы подтвердите, что именно будет перехвачено.",
  "blueprints.previewConflict":
    "Уже управляется — развёртывание перехватит его",
  "blueprints.previewMatchTitle": "Совпадает с существующими ресурсами",
  "blueprints.previewMatchBody":
    "Этот Blueprint совпадает с ресурсами, которые уже есть в вашем рабочем пространстве. Новые ресурсы будут созданы с суффиксом «-{suffix}» в названии. Существующие ресурсы не изменятся.",
  "blueprints.previewMatchListLabel": "Уже есть в вашем рабочем пространстве:",
  "blueprints.previewInvalid": "В файле Blueprint есть ошибки",
  "blueprints.fileWarnings": "В файле Blueprint есть предупреждения",
  "blueprints.previewValid_one":
    "Файл Blueprint успешно разобран — изменится {count} ресурс.",
  "blueprints.previewValid_few":
    "Файл Blueprint успешно разобран — изменятся {count} ресурса.",
  "blueprints.previewValid_many":
    "Файл Blueprint успешно разобран — изменятся {count} ресурсов.",
  "blueprints.previewValid_other":
    "Файл Blueprint успешно разобран — изменятся {count} ресурса.",
  "blueprints.previewValidEnvironments_one":
    "Файл Blueprint успешно разобран — изменится {count} окружение.",
  "blueprints.previewValidEnvironments_few":
    "Файл Blueprint успешно разобран — изменятся {count} окружения.",
  "blueprints.previewValidEnvironments_many":
    "Файл Blueprint успешно разобран — изменятся {count} окружений.",
  "blueprints.previewValidEnvironments_other":
    "Файл Blueprint успешно разобран — изменятся {count} окружения.",
  "blueprints.previewValidWithEnvironments_one":
    "Файл Blueprint успешно разобран — будут затронуты: {count} ресурс и {environments}.",
  "blueprints.previewValidWithEnvironments_few":
    "Файл Blueprint успешно разобран — будут затронуты: {count} ресурса и {environments}.",
  "blueprints.previewValidWithEnvironments_many":
    "Файл Blueprint успешно разобран — будут затронуты: {count} ресурсов и {environments}.",
  "blueprints.previewValidWithEnvironments_other":
    "Файл Blueprint успешно разобран — будут затронуты: {count} ресурса и {environments}.",
  "blueprints.previewEnvironmentCount_one": "{count} окружение",
  "blueprints.previewEnvironmentCount_few": "{count} окружения",
  "blueprints.previewEnvironmentCount_many": "{count} окружений",
  "blueprints.previewEnvironmentCount_other": "{count} окружения",
  "blueprints.errorAtLineColumn": "строка {line}, столбец {column}",
  "blueprints.errorAtLine": "строка {line}",
  "blueprints.previewNoChanges":
    "Файл Blueprint успешно разобран — изменений нет. Все ресурсы уже соответствуют этому файлу.",
  "blueprints.previewOpCreate": "Создать",
  "blueprints.previewOpUpdate": "Обновить",
  "blueprints.previewOpAssociate": "Связать",
  "blueprints.previewOpNoop": "Без изменений",
  "blueprints.previewOpError": "Нельзя применить",
  "blueprints.previewChangedFields": "Изменения: {fields}",
  "blueprints.previewRenameDisk":
    "Переименовать диск {resource} с {from} на {to}",
  "blueprints.previewKindService": "Сервис",
  "blueprints.previewKindPostgres": "Postgres",
  "blueprints.previewKindKeyValue": "Key Value",
  "blueprints.previewKindEnvGroup": "Группа окружения",
  "blueprints.previewKindBuildSource": "Источник сборки",
  "blueprints.previewKindEnvironment": "Окружение",
  "blueprints.previewServices": "Сервисы",
  "blueprints.previewDatabases": "Базы данных",
  "blueprints.previewKeyValue": "Key Value",
  "blueprints.previewEnvGroups": "Группы окружения",
  "blueprints.previewManualSyncNote":
    "bex не получает push-события этого репозитория, поэтому последующие изменения файла Blueprint не будут синхронизироваться автоматически. Синхронизируйте Blueprint после каждого изменения или подключите репозиторий через GitHub App.",
  "blueprints.regionsDataCenter_one":
    "Всё, что в этом файле объявлено с {regions}, работает в дата-центре bex ({dataCenter}).",
  "blueprints.regionsDataCenter_few":
    "Всё, что в этом файле объявлено с {regions}, работает в дата-центре bex ({dataCenter}).",
  "blueprints.regionsDataCenter_many":
    "Всё, что в этом файле объявлено с {regions}, работает в дата-центре bex ({dataCenter}).",
  "blueprints.regionsDataCenter_other":
    "Всё, что в этом файле объявлено с {regions}, работает в дата-центре bex ({dataCenter}).",
  "blueprints.previewAutoSyncNote":
    "Все будущие изменения файла Blueprint в этой ветке будут синхронизироваться автоматически. Автосинхронизацию можно приостановить после создания.",
  "blueprints.previewError":
    "Не удалось загрузить предварительный просмотр Blueprint.",
  "blueprints.promptTitle": "Значения секретов",
  "blueprints.promptServiceGroup": "Значения секретов для {service}",
  "blueprints.promptHint":
    "Этот Blueprint объявляет переменные окружения с sync: false — их значения хранятся только в bex, а не в репозитории. Задайте их сейчас; они записываются один раз, и последующие синхронизации их не перезаписывают.",
  "blueprints.promptEmptyWarning":
    "Пустые значения разворачиваются как незаданные — сервис может не запуститься, пока вы не зададите их на вкладке «Окружение».",
  "blueprints.promptGenerate": "Сгенерировать",
  "blueprints.promptGenerateFor": "Сгенерировать значение для {key}",
  "blueprints.promptShowValue": "Показать {key}",
  "blueprints.promptHideValue": "Скрыть {key}",
  "blueprints.pricingTitle": "Ориентировочная стоимость",
  "blueprints.pricingSubtitle":
    "Стоимость вычислений рассчитывается посекундно. Оплата списывается в начале месяца.",
  "blueprints.pricingLineAmount": "({tier}) ${amount} / мес.",
  "blueprints.pricingLineBreakdown":
    "Инстанс ${instance} + диск ({gb} ГБ) ${storage}",
  "blueprints.pricingVariable": "Переменная",
  "blueprints.pricingReasonAutoscaling": "Автомасштабирование",
  "blueprints.pricingReasonMultiInstance": "Несколько инстансов",
  "blueprints.pricingReasonCron": "Cron Job",
  "blueprints.pricingTotalLabel": "Итого",
  "blueprints.pricingTotalAmount": "${amount}{marker} в месяц",
  "blueprints.pricingExclusions": "* Без учёта: {items}.",
  "blueprints.pricingExcludeAutoscaling": "автомасштабирования",
  "blueprints.pricingExcludeMultiInstance":
    "дополнительных фиксированных инстансов",
  "blueprints.pricingExcludeCron": "Cron Job",
  "blueprints.pricingEstimateNote":
    "Только оценка — хранилище оценивается по выделенному размеру; в счёте учитывается фактическое использование.",
  "blueprints.generateButton": "Сгенерировать Blueprint",
  "blueprints.generatePageTitle": "Создать новый Blueprint из ваших сервисов",
  "blueprints.generatePageTitleEnvironment":
    "Создать новый Blueprint из {project} / {environment}",
  "blueprints.generateBreadcrumb": "Создание Blueprint",
  "blueprints.generateStepDownload": "Скачайте сгенерированный render.yaml",
  "blueprints.generateIncludes_one": "Включает {count} сервис:",
  "blueprints.generateIncludes_few": "Включает {count} сервиса:",
  "blueprints.generateIncludes_many": "Включает {count} сервисов:",
  "blueprints.generateIncludes_other": "Включает {count} сервиса:",
  "blueprints.generating": "Генерация render.yaml...",
  "blueprints.generateCopiedLabel": "Скопировано!",
  "blueprints.generateStepCommit": "Добавьте render.yaml в Git",
  "blueprints.generateStepCommitBody":
    "Закоммитьте render.yaml в корневой каталог репозитория и отправьте изменения своему Git-провайдеру.",
  "blueprints.generateStepConnect": "Подключите новый Blueprint",
  "blueprints.generateStepConnectBody":
    "Создайте новый экземпляр Blueprint и подключите свой репозиторий.",
  "blueprints.generateSeeDocs": "См. документацию.",
  "blueprints.generateConnect": "Подключить новый Blueprint",
  "blueprints.generateHelpfulResources": "Полезные ресурсы",
  "blueprints.generateLearnBlueprints": "Подробнее о Blueprint",
  "blueprints.snippetCopyFailed": "Не удалось скопировать",
  "blueprints.snippetExpand": "Развернуть фрагмент кода",
  "blueprints.snippetExpandedTitle": "Фрагмент кода",
  "blueprints.generateCopy": "Копировать",
  "blueprints.generateCopyFailed":
    "Не удалось скопировать render.yaml. Разрешите доступ к буферу обмена и повторите попытку или скачайте файл.",
  "blueprints.generateDownload": "Скачать render.yaml",
  "blueprints.generateError": "Не удалось сгенерировать Blueprint",
  "blueprints.emptyTitle": "Вы ещё не создали ни одного экземпляра Blueprint.",
  "blueprints.emptyBody":
    "Blueprints регистрируются автоматически при каждом развёртывании render.yaml из репозитория. После развёртывания ваш набор сервисов появится здесь, и вы сможете синхронизировать или проверить его.",
  "blueprints.errorTitle": "Не удалось загрузить Blueprints",
  "blueprints.statusActive": "Активен",
  "blueprints.statusInSync": "Синхронизирован",
  "blueprints.statusSyncing": "Синхронизация",
  "blueprints.statusError": "Ошибка",
  "blueprints.statusPaused": "Приостановлен",
  "blueprints.statusUnknown": "{status}",
  "blueprints.resourceSuffixLabel": "Суффикс названия ресурса",
  "blueprints.metaRepo": "Репозиторий",
  "blueprints.metaCreated": "Создан",
  "blueprints.metaUpdated": "Последняя синхронизация",
  "blueprints.detailsTitle": "Сведения",
  "blueprints.settingsNameHint": "Уникальное название вашего Blueprint.",
  "blueprints.settingsRequired": "Обязательно",
  "blueprints.settingsNameTaken": "Название уже используется",
  "blueprints.settingsAutoSync": "Автосинхронизация",
  "blueprints.settingsAutoSyncHint":
    "Автоматически синхронизировать изменения файла Blueprint? Выберите «Нет», чтобы запускать синхронизацию вручную.",
  "blueprints.settingsYes": "Да",
  "blueprints.settingsNo": "Нет",
  "blueprints.settingsBranch": "Ветка",
  "blueprints.settingsBranchHint": "Git-ветка для сборки и деплоя.",
  "blueprints.settingsBranchNotFound":
    "Ветка не найдена в этом репозитории. Выберите другую ветку.",
  "blueprints.settingsPath": "Путь к Blueprint",
  "blueprints.settingsPathHint":
    "Путь к файлу Blueprint в вашем репозитории (напр. infra/render.yaml). По умолчанию — render.yaml в корне репозитория.",
  "blueprints.settingsFileNotFound":
    "Файл Blueprint «{path}» не найден в ветке «{branch}». Проверьте, что файл есть в этой ветке.",
  "blueprints.settingsUpdateFailed":
    "Не удалось обновить Blueprint. Попробуйте ещё раз.",
  "blueprints.disconnectNoSync":
    "Ресурсы больше не будут автоматически синхронизироваться из файла Blueprint.",
  "blueprints.disconnectKeeps":
    "Сам файл не будет удалён. Управляемые ресурсы не будут удалены. Вы всегда сможете снова подключить файл позже на странице Blueprints.",
  "blueprints.managedWarningTitle": "Этот ресурс управляется через Blueprint",
  "blueprints.managedWarningBody":
    "Чтобы этот ресурс не был создан снова после удаления, сначала уберите его из Blueprint {blueprint} или полностью отключите Blueprint.",
  "blueprints.managedWarningProjectTitle":
    "Некоторые из этих ресурсов управляются через Blueprint",
  "blueprints.managedWarningProjectBody":
    "Чтобы эти ресурсы не были созданы снова после удаления, сначала уберите их из Blueprint {blueprint} или полностью отключите Blueprint.",
  "blueprints.disconnectConfirm":
    "Вы уверены, что хотите отключить спецификацию Blueprint {name}?",
  "blueprints.resourcesEmpty": "Этот Blueprint не управляет ни одним ресурсом",
  "blueprints.resourcesRepoInaccessibleHeading":
    "bex не может получить доступ к следующему репозиторию:",
  "blueprints.resourcesRepoInaccessibleBody":
    "Убедитесь, что репозиторий существует, или, если это приватный репозиторий, подключите свой Git-провайдер к bex.",
  "blueprints.resourcesFileProblems_one":
    "При синхронизации с файлом Blueprint возникла проблема:",
  "blueprints.resourcesFileProblems_few":
    "При синхронизации с файлом Blueprint возникло несколько проблем:",
  "blueprints.resourcesFileProblems_many":
    "При синхронизации с файлом Blueprint возникло несколько проблем:",
  "blueprints.resourcesFileProblems_other":
    "При синхронизации с файлом Blueprint возникло несколько проблем:",
  "blueprints.colBuildSourceName": "Название источника сборки",
  "blueprints.colBuildSourceLatestBuild": "Последняя сборка",
  "blueprints.buildSourceUnlinked": "Не связан",
  "blueprints.buildSourcesUngrouped": "Без проекта",
  "blueprints.syncHistoryEmpty": "Синхронизаций пока нет.",
  "blueprints.detachPreviewTitle": "Ресурсы перестанут управляться",
  "blueprints.detachEstimateNote": "Их стоимость не включена в оценку ниже.",
  "blueprints.detachWarning":
    "Эти ресурсы продолжат работать и могут продолжать начислять плату. Этот Blueprint больше не будет ими управлять.",
  "blueprints.manifestTitle": "Манифест render.yaml",
  "blueprints.plannedActions": "Запланированные изменения",
  "blueprints.plannedManualEnvVars":
    "Этих значений нет в файле Blueprint (sync: false). Введите их, чтобы подтвердить.",
  "blueprints.plannedManualEnvVarLabel": "{service}: {key}",
  "blueprints.plannedApprove": "Подтвердить",
  "blueprints.plannedChanged":
    "Кто-то заново составил план для этого Blueprint. Проверьте новейший план, затем подтвердите его.",
  "blueprints.plannedReplanFailed":
    "Не удалось запланировать новую синхронизацию",
  "blueprints.syncButton": "Ручная синхронизация",
  "blueprints.editField": "Редактировать: {field}",
  "blueprints.pathInvalid":
    "Должен быть чистым путём к файлу .yaml или .yml относительно репозитория (без начального слеша и без '..').",
  "blueprints.updateSuccess": "Blueprint обновлён",
  "blueprints.disconnectButton": "Отключить Blueprint",
  "blueprints.disconnectTitle": "Отключить Blueprint",
  "blueprints.disconnectAction": "Отключить Blueprint",
  "blueprints.disconnectCancel": "Отмена",
  "blueprints.disconnectSuccess": "Blueprint отключён",
  "blueprints.disconnectError": "Не удалось отключить",
  "blueprints.disconnectBusy":
    "Сейчас применяется синхронизация — повторите отключение после её завершения",
  "blueprints.validateTitle": "Проверка",
  "blueprints.validateRun": "Запустить проверку",
  "blueprints.validateValid": "Манифест корректен — ошибок не найдено.",
  "blueprints.validateInvalid": "В манифесте есть ошибки:",
  "blueprints.validateNoResult": "Результатов пока нет.",
  "blueprints.stateCreated": "Ожидает подтверждения",
  "blueprints.stateRunning": "Выполняется",
  "blueprints.stateSuccess": "Успешно",
  "blueprints.createNameDescription":
    "Уникальное название этого экземпляра Blueprint.",
  "blueprints.createBlockedSource": "Выберите репозиторий, чтобы продолжить.",
  "blueprints.createBlockedBranch": "Укажите ветку, чтобы продолжить.",
  "blueprints.createBlockedReviewing": "Проверяем файл Blueprint…",
  "blueprints.createBlockedReview":
    "Устраните проблемы, найденные при проверке, чтобы продолжить.",
  "blueprints.navResources": "Ресурсы",
  "blueprints.navSyncs": "Синхронизации",
  "blueprints.navSettings": "Настройки",
  "blueprints.resourcesViewSyncs": "Перейти к синхронизациям",
  "blueprints.syncViewDetails": "Подробнее",
  "blueprints.syncsLoadMore": "Загрузить ещё",
  "blueprints.syncsLoadMoreError":
    "Не удалось загрузить более ранние синхронизации.",
  "blueprints.syncPageTitle": "Синхронизация: {sha}",
  "blueprints.syncPageTitleNoCommit": "Синхронизация",
  "blueprints.syncDocumentTitle": "Синхронизация",
  "blueprints.syncUpToDate": "Ресурсы уже в актуальном состоянии",
  "blueprints.syncNotFullySynced":
    "Не удалось полностью синхронизировать эти ресурсы.",
  "blueprints.syncNotFullySyncedBody": "Если ошибка повторяется, {support}.",
  "blueprints.syncActionsNotRecorded":
    "Эта синхронизация записана до того, как синхронизации стали сохранять свои действия, поэтому их нельзя показать.",
  "blueprints.syncActionCreate": "Создать {kind} {name}",
  "blueprints.syncActionUpdate": "Обновить {kind} {name}",
  "blueprints.syncActionDetach": "Прекратить управление: {kind} {name}",
  "blueprints.syncActionAssociate": "Связать с этим Blueprint: {kind} {name}",
  "blueprints.syncActionError": "Невозможно применить {kind} {name}",
  "blueprints.syncActionDetachNote":
    "Ресурс продолжит работать, и за него может взиматься плата.",
  "blueprints.syncActionNotApplied": "Не применено",
  "blueprints.syncActionStateUnknown": "Состояние неизвестно",
  "blueprints.syncApproveFailed":
    "Не удалось одобрить эту синхронизацию. Попробуйте ещё раз.",
  "blueprints.syncNotFound":
    "Такой синхронизации нет. Запланированная синхронизация удаляется, когда её заменяет более новый план или если она не одобрена в течение 24 часов.",
  "blueprints.syncErrorBannerTitle": "Ошибка синхронизации",
  "blueprints.syncErrorBannerDismiss": "Закрыть",
  "blueprints.syncErrorsIntro_one":
    "При синхронизации с вашим Blueprint возникла проблема:",
  "blueprints.syncErrorsIntro_few":
    "При синхронизации с вашим Blueprint возникло несколько проблем:",
  "blueprints.syncErrorsIntro_many":
    "При синхронизации с вашим Blueprint возникло несколько проблем:",
  "blueprints.syncErrorsIntro_other":
    "При синхронизации с вашим Blueprint возникло несколько проблем:",

  // --- Sync action sentences, inline file errors & scroll (w3/m719) ---
  "blueprints.syncTypeWebService": "веб-сервис",
  "blueprints.syncTypePrivateService": "приватный сервис",
  "blueprints.syncTypeBackgroundWorker": "фоновый воркер",
  "blueprints.syncTypeCronJob": "cron-задача",
  "blueprints.syncTypeStaticSite": "статический сайт",
  "blueprints.syncTypeService": "сервис",
  "blueprints.syncTypePostgres": "база данных",
  "blueprints.syncTypeBuildSource": "источник сборки",
  "blueprints.syncTypeEnvGroup": "группа окружения",
  "blueprints.syncTypeEnvironment": "окружение",
  "blueprints.syncActionCreateWithBuildSource":
    "Создать {resource} с источником сборки {buildSource}",
  "blueprints.syncActionUpdateFieldTo":
    "Обновить {field} для {resource} на {value}",
  "blueprints.syncActionUpdateField": "Обновить {field} для {resource}",
  "blueprints.syncActionRemoveReplica":
    "Удалить реплику для чтения {replica} из {database}",
  "blueprints.syncActionAddReplica":
    "Добавить реплику для чтения {replica} в {database}",
  "blueprints.syncActionUpdateDiskSize":
    "Обновить размер диска {resource} с {from} ГБ до {to} ГБ",
  "blueprints.syncActionEnableSetting": "Включить {setting} для {resource}",
  "blueprints.syncActionDisableSetting": "Отключить {setting} для {resource}",
  "blueprints.syncActionDefaultMaintenancePage":
    "Использовать стандартную страницу обслуживания для {resource}",
  "blueprints.syncActionUpdateMaintenanceUri":
    "Обновить URI режима обслуживания для {resource} на {value}",
  "blueprints.syncActionAddDisk":
    "Добавить диск к {resource} с точкой монтирования {value}",
  "blueprints.syncActionUpdateDisk":
    "Обновить точку монтирования диска {resource} на {value}",
  "blueprints.syncActionAddAutoscaling":
    "Добавить автомасштабирование для {resource} · {value}",
  "blueprints.syncActionUpdateAutoscaling":
    "Обновить автомасштабирование для {resource} · {value}",
  "blueprints.syncActionRemoveAutoscaling":
    "Удалить автомасштабирование у {resource}",
  "blueprints.syncActionAddBuildFilter":
    "Добавить фильтр сборки для {resource}",
  "blueprints.syncActionUpdateBuildFilter":
    "Обновить фильтр сборки для {resource}",
  "blueprints.syncActionRemoveBuildFilter":
    "Удалить фильтр сборки у {resource}",
  "blueprints.syncActionUpdateBuildSource":
    "Обновить источник сборки {resource} на {buildSource}",
  "blueprints.syncActionRemoveBuildSource":
    "Удалить источник сборки {buildSource} у {resource}",
  "blueprints.syncActionUpdateImageFromTo":
    "Обновить образ для {resource} с {from} на {to}",
  "blueprints.syncActionUpdateImageTo": "Обновить образ для {resource} на {to}",
  "blueprints.syncActionRemoveImage": "Удалить образ у {resource}",
  "blueprints.syncActionUpdateBuildFromTo":
    "Обновить сборку для {resource} с {from} на {to}",
  "blueprints.syncActionUpdateCommitFromTo":
    "Обновить коммит для {resource} с {from} на последний в {branch}",
  "blueprints.syncActionAddEnvGroup":
    "Добавить группу окружения {group} к ресурсу {resource}",
  "blueprints.syncActionCreateEnvVar":
    "Создать переменную окружения с ключом {key} для ресурса {resource}",
  "blueprints.syncActionUpdateEnvVar":
    "Обновить переменную окружения с ключом {key} для ресурса {resource}",
  "blueprints.syncActionReleaseEnvVar":
    "Прекратить управление переменной {key} и сохранить её на ресурсе {resource}",
  "blueprints.syncActionPossibleEnvChanges":
    "Переменные окружения ресурса {resource} могут измениться",
  "blueprints.syncActionUpdateEnvVars":
    "Обновить переменные окружения для {resource}",
  "blueprints.syncActionAddEnvironment": "Добавить {resource} в окружение {to}",
  "blueprints.syncActionUpdateEnvironment":
    "Переместить {resource} из окружения {from} в {to}",
  "blueprints.syncActionRemoveEnvironment":
    "Удалить {resource} из окружения {from}",
  "blueprints.syncActionUpdateState": "Обновить {resource} на {value}",
  "blueprints.syncActionRename": "Переименовать {resource} с {from} на {to}",
  "blueprints.syncSecondsValue": "{seconds} сек.",
  "blueprints.syncEmptyValue": "<пусто>",
  "blueprints.syncSettingHighAvailability": "высокую доступность",
  "blueprints.syncSettingStorageAutoscaling": "автомасштабирование хранилища",
  "blueprints.syncSettingConnectionPooling": "пул соединений",
  "blueprints.syncSettingSubdomain": "поддомен по умолчанию",
  "blueprints.syncSettingMaintenanceMode": "режим обслуживания",
  "blueprints.syncFieldPlan": "тариф",
  "blueprints.syncFieldRuntime": "среду выполнения",
  "blueprints.syncFieldRepo": "репозиторий",
  "blueprints.syncFieldBranch": "ветку",
  "blueprints.syncFieldBuilder": "сборщик",
  "blueprints.syncFieldRootDir": "корневую директорию",
  "blueprints.syncFieldBuildCommand": "команду сборки",
  "blueprints.syncFieldStartCommand": "команду запуска",
  "blueprints.syncFieldPreDeployCommand": "команду перед деплоем",
  "blueprints.syncFieldDockerCommand": "команду Docker",
  "blueprints.syncFieldDockerfilePath": "путь к Dockerfile",
  "blueprints.syncFieldDockerContext": "базовую директорию",
  "blueprints.syncFieldRegistryCredential": "учётные данные реестра",
  "blueprints.syncFieldSchedule": "расписание",
  "blueprints.syncFieldHealthCheckPath": "путь проверки работоспособности",
  "blueprints.syncFieldStaticPublishPath": "путь статической публикации",
  "blueprints.syncFieldNumInstances": "число инстансов",
  "blueprints.syncFieldMaxShutdownDelay": "макс. задержку остановки",
  "blueprints.syncFieldAutoDeploy": "настройку автодеплоя",
  "blueprints.syncFieldAutoDeployTrigger": "триггер автодеплоя",
  "blueprints.syncFieldInitialDeployHook": "хук первого деплоя",
  "blueprints.syncFieldPostgresVersion": "версию Postgres",
  "blueprints.syncFieldMaxmemoryPolicy": "политику maxmemory",
  "blueprints.syncFieldPersistenceMode": "режим персистентности",
  "blueprints.syncFieldDiskSize": "размер диска",
  "blueprints.syncFieldDisk": "диск",
  "blueprints.syncFieldAutoscaling": "автомасштабирование",
  "blueprints.syncFieldRoutes": "маршруты",
  "blueprints.syncFieldHeaders": "заголовки",
  "blueprints.syncFieldIpAllowList": "список разрешённых IP",
  "blueprints.syncFieldDomains": "домены",
  "blueprints.syncFieldReadReplicas": "реплики чтения",
  "blueprints.syncFieldServiceType": "тип сервиса",
  "blueprints.syncFieldImage": "образ",
  "blueprints.syncFieldBuildSource": "источник сборки",
  "blueprints.syncFieldEnvironment": "окружение",
  "blueprints.syncFieldNetworkIsolation": "сетевую изоляцию",
  "blueprints.errorFileLineSrError": "Ошибка:",
  "blueprints.errorFileRegionLabel": "Файл Blueprint с выделенными ошибками",
  "blueprints.syncsLoadingMore": "Загрузка более ранних синхронизаций…",
};

export default ruBlueprints;

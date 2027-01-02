const ruBuildSources: Record<string, string> = {
  "buildSources.pageTitle": "Источники сборки",
  "buildSources.pageDescription":
    "Собирайте один раз из репозитория Git или образа Docker и разворачивайте артефакт сразу на нескольких сервисах.",
  "buildSources.resourceType": "Источник сборки",
  "buildSources.newButton": "Новый источник сборки",
  "buildSources.backToList": "Назад к источникам сборки",
  "buildSources.viewAll": "Показать все",
  "buildSources.viewBuildSources": "Открыть источники сборки",
  "buildSources.emptyTitle": "Источников сборки пока нет",
  "buildSources.emptyDescription":
    "Создайте источник сборки, чтобы использовать одну сборку Git или образ Docker сразу для Web Service, Private Service, Background Worker и Cron Job.",
  "buildSources.refreshError":
    "Не удалось обновить источники сборки. Показаны кэшированные данные.",
  "buildSources.searchPlaceholder":
    "Поиск по имени, репозиторию, образу или проекту…",
  "buildSources.searchLabel": "Поиск источников сборки",
  "buildSources.resetFilters": "Сбросить фильтры",
  "buildSources.filterKindLabel": "Фильтр по типу источника",
  "buildSources.filterAll": "Все",
  "buildSources.kindGit": "Git",
  "buildSources.kindImage": "Образ Docker",
  "buildSources.noMatchesTitle": "Подходящих источников сборки нет",
  "buildSources.noMatchesDescription":
    "Попробуйте изменить поисковый запрос или сбросить фильтр типа.",
  "buildSources.colName": "Имя",
  "buildSources.colSource": "Источник",
  "buildSources.colLinkedServices": "Связанные сервисы",
  "buildSources.colProject": "Проект",
  "buildSources.colUpdated": "Обновлено",
  "buildSources.copyId": "Скопировать ID источника сборки",
  "buildSources.copied": "Скопировано",
  "buildSources.copyError": "Не удалось скопировать",
  "buildSources.linkedServicesCount_one": "{count} сервис",
  "buildSources.linkedServicesCount_few": "{count} сервиса",
  "buildSources.linkedServicesCount_many": "{count} сервисов",
  "buildSources.linkedServicesCount_other": "{count} сервиса",
  "buildSources.workspaceScope": "Рабочее пространство",
  "buildSources.createTitle": "Новый источник сборки",
  "buildSources.createDescription":
    "Настройте общую сборку из репозитория Git или образ Docker, из которого смогут разворачиваться несколько сервисов.",
  "buildSources.createSubmit": "Создать источник сборки",
  "buildSources.createSuccess": "Источник сборки «{name}» создан",
  "buildSources.createError":
    "Не удалось создать источник сборки. Попробуйте снова.",
  "buildSources.updateSuccess": "Источник сборки «{name}» обновлён",
  "buildSources.updateError":
    "Не удалось обновить источник сборки. Попробуйте снова.",
  "buildSources.deleteSuccess": "Источник сборки «{name}» удалён",
  "buildSources.deleteError":
    "Не удалось удалить источник сборки. Попробуйте снова.",
  "buildSources.triggerBuildError":
    "Не удалось запустить сборку. Попробуйте снова.",
  "buildSources.createPermissionDenied":
    "Для создания источника сборки требуются права Developer или Admin в этом рабочем пространстве.",
  "buildSources.createBlockedSource":
    "Выберите репозиторий Git или образ Docker, чтобы продолжить.",
  "buildSources.partiallyLinkedTitle":
    "Источник сборки создан с частичной привязкой сервисов",
  "buildSources.partiallyLinkedDescription":
    "Источник сборки {id} создан, но привязать все выбранные сервисы не удалось.",
  "buildSources.partiallyLinkedSucceeded": "Привязаны: {services}",
  "buildSources.partiallyLinkedFailed": "Ошибка привязки: {service}",
  "buildSources.fieldSource": "Источник",
  "buildSources.fieldSourceDescription":
    "Выберите подключённый репозиторий GitHub, публичный URL Git или существующий образ Docker.",
  "buildSources.fieldName": "Имя",
  "buildSources.fieldNameDescription":
    "Уникальное имя в пределах этого рабочего пространства.",
  "buildSources.fieldNamePlaceholder": "my-shared-api",
  "buildSources.errorNameTaken":
    "Источник сборки с именем «{name}» уже существует в этом рабочем пространстве.",
  "buildSources.errorNameRequired": "Укажите название",
  "buildSources.errorBuildCommandRequired": "Укажите команду сборки",
  "buildSources.fieldProject": "Проект",
  "buildSources.fieldProjectDescription":
    "При необходимости ограничьте источник сборки одним проектом.",
  "buildSources.fieldProjectNone": "Нет (на всё рабочее пространство)",
  "buildSources.fieldRuntime": "Среда выполнения",
  "buildSources.fieldRuntimeDescription":
    "Выберите встроенную среду выполнения или Docker.",
  "buildSources.fieldBranch": "Ветка",
  "buildSources.fieldBranchDescription":
    "Ветка Git для сборки. По умолчанию используется основная ветка репозитория.",
  "buildSources.fieldGitRegistryDescription":
    "Необязательные учётные данные для загрузки приватных базовых образов при сборке Docker.",
  "buildSources.fieldEnvGroups": "Группы окружения для сборки",
  "buildSources.fieldEnvGroupsDescription":
    "Подключите группы окружения уровня рабочего пространства к среде сборки. Группы, привязанные к окружению, недоступны.",
  "buildSources.fieldEnvGroupsEmpty":
    "Групп окружения уровня рабочего пространства нет.",
  "buildSources.linkServicesTitle": "Привязать существующие сервисы",
  "buildSources.linkServicesDescription":
    "При необходимости привяжите существующие Web Service, Private Service, Background Worker или Cron Job. Static Site не поддерживают источники сборки.",
  "buildSources.linkServicesEmpty":
    "В этом рабочем пространстве пока нет сервисов для привязки.",
  "buildSources.projectSectionTitle": "Источники сборки",
  "buildSources.projectLoadError":
    "Не удалось загрузить источники сборки для этого проекта.",
  "buildSources.projectEmptyDescription":
    "К этому проекту пока не привязаны источники сборки.",
  "buildSources.viewBuildSource": "Открыть источник сборки",
  "buildSources.detailTabsLabel": "Разделы источника сборки",
  "buildSources.tabBuilds": "Сборки",
  "buildSources.tabServices": "Сервисы",
  "buildSources.tabEnvironment": "Окружение",
  "buildSources.tabSettings": "Настройки",
  "buildSources.triggerResultSkippedTitle_one":
    "Пропущен {count} связанный сервис",
  "buildSources.triggerResultSkippedTitle_few":
    "Пропущено {count} связанных сервиса",
  "buildSources.triggerResultSkippedTitle_many":
    "Пропущено {count} связанных сервисов",
  "buildSources.triggerResultSkippedTitle_other":
    "Пропущено {count} связанных сервисов",
  "buildSources.skippedReasonSuspended": "Приостановлен",
  "buildSources.buildStatusSucceeded": "Успешно",
  "buildSources.buildStatusFailed": "Ошибка",
  "buildSources.buildStatusCanceled": "Отменена",
  "buildSources.buildStatusInProgress": "Сборка",
  "buildSources.buildStatusCreated": "В очереди",
  "buildSources.buildStatusUnknown": "Неизвестно",
  "buildSources.buildsEmptyTitle": "Сборок пока нет",
  "buildSources.buildsEmptyGitDescription":
    "Запустите сборку вручную или отправьте изменения в отслеживаемую ветку, чтобы получить первый артефакт.",
  "buildSources.buildsEmptyImageDescription":
    "Источники сборки из Docker-образа фиксируют версии образов при развёртывании связанных сервисов.",
  "buildSources.buildsRefreshError":
    "Не удалось обновить список сборок. Показаны кешированные данные.",
  "buildSources.buildsLoadMore": "Загрузить ещё сборки",
  "buildSources.colBuildId": "ID сборки",
  "buildSources.colStatus": "Статус",
  "buildSources.colArtifact": "Коммит / Образ",
  "buildSources.colDuration": "Длительность",
  "buildSources.colDeploys": "Развёртывания",
  "buildSources.colStarted": "Запущена",
  "buildSources.buildDeploysCount_one": "{count} развёртывание",
  "buildSources.buildDeploysCount_few": "{count} развёртывания",
  "buildSources.buildDeploysCount_many": "{count} развёртываний",
  "buildSources.buildDeploysCount_other": "{count} развёртывания",
  "buildSources.buildSkippedCount_one": "пропущен {count}",
  "buildSources.buildSkippedCount_few": "пропущено {count}",
  "buildSources.buildSkippedCount_many": "пропущено {count}",
  "buildSources.buildSkippedCount_other": "пропущено {count}",
  "buildSources.backToBuilds": "Назад к сборкам",
  "buildSources.copyBuildId": "Скопировать ID сборки",
  "buildSources.buildDetailSubtitle": "Сборка для {name}",
  "buildSources.buildDetailRefreshError":
    "Не удалось обновить сведения о сборке. Показано последнее загруженное состояние.",
  "buildSources.factStarted": "Запущена",
  "buildSources.factCommit": "Коммит",
  "buildSources.copyImageReference": "Копировать ссылку на образ",
  "buildSources.factArtifact": "Артефакт",
  "buildSources.imageBuildLogsNotice":
    "Источники сборки из Docker-образа используют готовый образ и не создают логов сборки.",
  "buildSources.servicesTabTitle": "Связанные сервисы",
  "buildSources.servicesTabDescription":
    "Сервисы, привязанные к этому источнику сборки, развёртывают артефакты его сборок.",
  "buildSources.servicesEmptyTitle": "Нет связанных сервисов",
  "buildSources.servicesEmptyDescription":
    "Привяжите существующие Web Service, Private Service, Background Worker или Cron Job, чтобы использовать общие сборки.",
  "buildSources.autoDeployOn": "Авторазвёртывание вкл.",
  "buildSources.autoDeployOff": "Авторазвёртывание выкл.",
  "buildSources.changeOrUnlinkSource": "Изменить источник",
  "buildSources.envImageUnsupportedTitle":
    "Окружение сборки недоступно для источников из Docker-образа",
  "buildSources.envImageUnsupportedBody":
    "Переменные окружения и секретные файлы сборки поддерживаются только для Git-источников сборки.",
  "buildSources.envSaveNote":
    "«Только сохранить» применяет изменения при следующей сборке. «Сохранить и пересобрать» запускает её сейчас.",
  "buildSources.envVarsDescription":
    "Доступны во время сборок этого источника. Изменения вступят в силу при следующей сборке.",
  "buildSources.envVarsEmptyBody":
    "Добавьте переменную, чтобы использовать её в сборках этого источника.",
  "buildSources.envVarsForbiddenBody":
    "У вас нет прав просматривать переменные окружения этого источника сборки.",
  "buildSources.secretFilesEmptyBody":
    "Добавьте файл, чтобы сборки этого источника могли его читать.",
  "buildSources.secretFilesForbiddenBody":
    "У вас нет прав просматривать секретные файлы этого источника сборки.",
  "buildSources.secretFileDialogDescription":
    "Начиная со следующей сборки, сборки этого источника могут читать этот файл в /etc/secrets.",
  "buildSources.secretFileDialogDescriptionDocker":
    "Начиная со следующей сборки, Docker найдёт этот файл в корне контекста сборки. Добавьте его в .dockerignore, чтобы он не попал в образ.",
  "buildSources.envGroupsPanelDescription":
    "Группы окружения уровня рабочего пространства для этапа сборки. Изменения применяются при следующей сборке без развёртывания.",
  "buildSources.envGroupsNoneLinked":
    "К этому источнику сборки не привязана ни одна группа окружения.",
  "buildSources.settingsIdentityTitle": "Идентификация и область",
  "buildSources.settingsIdentityDescription":
    "Неизменяемые идентификаторы и область действия этого источника сборки.",
  "buildSources.settingsFieldId": "ID источника сборки",
  "buildSources.settingsConfigTitle": "Конфигурация сборки",
  "buildSources.settingsNoBuildNote":
    "Сохранение настроек обновляет источник сборки без запуска сборки.",
  "buildSources.settingsFieldRepoUrl": "URL репозитория",
  "buildSources.settingsInvalidRepoUrl":
    "Введите корректный URL Git-репозитория.",
  "buildSources.settingsInvalidImageUrl":
    "Введите корректную ссылку на Docker-образ.",
  "buildSources.settingsSaveButton": "Сохранить изменения",
  "buildSources.settingsSaving": "Сохранение…",
  "buildSources.dangerZoneTitle": "Опасная зона",
  "buildSources.dangerZoneDescription":
    "Безвозвратно удалите этот источник сборки и его конфигурацию сборки. Это действие нельзя отменить.",
  "buildSources.deleteBlockedTitle_one":
    "Отвяжите {count} сервис перед удалением",
  "buildSources.deleteBlockedTitle_few":
    "Отвяжите {count} сервиса перед удалением",
  "buildSources.deleteBlockedTitle_many":
    "Отвяжите {count} сервисов перед удалением",
  "buildSources.deleteBlockedTitle_other":
    "Отвяжите {count} сервисов перед удалением",
  "buildSources.deleteBlockedDescription":
    "Источник сборки нельзя удалить, пока на него ссылаются сервисы. Сначала переключите каждый связанный сервис на другой источник:",
  "buildSources.deleteButton": "Удалить источник сборки",
  "buildSources.deleteConfirmTitle": "Удалить «{name}»?",
  "buildSources.deleteConfirmBody":
    "Источник сборки и его окружение сборки будут безвозвратно удалены. Историю сборок и настройки восстановить не удастся.",
  "buildSources.deleteConfirmPrompt":
    "Введите {phrase} ниже для подтверждения.",
  "buildSources.deleteConfirmButton": "Удалить источник сборки",
  "buildSources.rebuildAndDeploy": "Пересобрать и развернуть",
  "buildSources.rebuildDialogDescription":
    "bex один раз соберёт последний коммит {name}, а затем развернёт его в каждом выбранном вами сервисе.",
  "buildSources.linkedServicesLoading": "Загрузка связанных сервисов",
  "buildSources.linkedColumnBuild": "Сборка",
  "buildSources.linkedThisService": "Этот сервис",
  "buildSources.linkedBuildsBehind_one": "отстаёт на {count} сборку",
  "buildSources.linkedBuildsBehind_few": "отстаёт на {count} сборки",
  "buildSources.linkedBuildsBehind_many": "отстаёт на {count} сборок",
  "buildSources.linkedBuildsBehind_other": "отстаёт на {count} сборки",
  "buildSources.linkedSelectService": "Развернуть в {name}",
  "buildSources.deployResultStarting": "Запуск",
  "buildSources.deployResultStarted": "Развёртывание запущено",
  "buildSources.deployResultNotStarted": "Не запущено",
  "buildSources.deployResultQueued": "В очереди",
  "buildSources.deployQueuedReason":
    "У этого сервиса идёт развёртывание. Политика перекрывающихся деплоев рабочего пространства — «Ожидание», поэтому это развёртывание начнётся, когда текущее завершится.",
  "buildSources.deployNotStartedSuspended":
    "Этот сервис приостановлен, поэтому он не был развёрнут.",
  "buildSources.deployNotStartedShutOff":
    "Развёртывания для этого сервиса сейчас отключены, поэтому он не был развёрнут.",
  "buildSources.deployNotStartedUnknown":
    "Не удалось запустить развёртывание этого сервиса.",
  "buildSources.deployBlockedResumeService":
    "Возобновите этот сервис, чтобы развернуть в нём сборку.",
  "buildSources.deployBlockedResumeCronJob":
    "Возобновите этот Cron Job, чтобы развернуть в нём сборку.",
  "buildSources.deployBlockedByPlatformService":
    "bex приостановил этот сервис, поэтому развернуть в нём сборку нельзя.",
  "buildSources.deployBlockedByPlatformCronJob":
    "bex приостановил этот Cron Job, поэтому развернуть в нём сборку нельзя.",
  "buildSources.deployBlockedSuspendedService":
    "Этот сервис приостановлен, поэтому развернуть в нём сборку нельзя.",
  "buildSources.deployBlockedSuspendedCronJob":
    "Этот Cron Job приостановлен, поэтому развернуть в нём сборку нельзя.",
  "buildSources.rebuildBuildError": "Не удалось запустить сборку.",
  "buildSources.rebuildNotStarted_one": "{count} развёртывание не запущено.",
  "buildSources.rebuildNotStarted_few": "{count} развёртывания не запущены.",
  "buildSources.rebuildNotStarted_many": "{count} развёртываний не запущено.",
  "buildSources.rebuildNotStarted_other": "{count} развёртывания не запущено.",
  "buildSources.linkedServicesLoadError":
    "Не удалось загрузить сервисы, привязанные к этому источнику сборки.",
  "buildSources.linkedServicesGone":
    "Этот источник сборки больше не существует, или вы не можете его просматривать.",
  "buildSources.rebuildSubmitNone": "Развернуть сервисы",
  "buildSources.rebuildSubmit_one": "Развернуть {count} сервис",
  "buildSources.rebuildSubmit_few": "Развернуть {count} сервиса",
  "buildSources.rebuildSubmit_many": "Развернуть {count} сервисов",
  "buildSources.rebuildSubmit_other": "Развернуть {count} сервиса",
  "buildSources.rebuildSubmitting": "Запуск развёртываний",
  "buildSources.rebuildStarted_one": "Запущено {count} развёртывание",
  "buildSources.rebuildStarted_few": "Запущено {count} развёртывания",
  "buildSources.rebuildStarted_many": "Запущено {count} развёртываний",
  "buildSources.rebuildStarted_other": "Запущено {count} развёртывания",
  "buildSources.rebuildQueued_one":
    "{count} развёртывание поставлено в очередь за текущим развёртыванием",
  "buildSources.rebuildQueued_few":
    "{count} развёртывания поставлены в очередь за текущими развёртываниями",
  "buildSources.rebuildQueued_many":
    "{count} развёртываний поставлено в очередь за текущими развёртываниями",
  "buildSources.rebuildQueued_other":
    "{count} развёртывания поставлено в очередь за текущими развёртываниями",
  "buildSources.rebuildStartedAndQueued_one":
    "{started}, ещё {count} — в очереди за текущим развёртыванием",
  "buildSources.rebuildStartedAndQueued_few":
    "{started}, ещё {count} — в очереди за текущими развёртываниями",
  "buildSources.rebuildStartedAndQueued_many":
    "{started}, ещё {count} — в очереди за текущими развёртываниями",
  "buildSources.rebuildStartedAndQueued_other":
    "{started}, ещё {count} — в очереди за текущими развёртываниями",
  "buildSources.rebuildStartedCount_one": "Запущено {count} развёртывание",
  "buildSources.rebuildStartedCount_few": "Запущено {count} развёртывания",
  "buildSources.rebuildStartedCount_many": "Запущено {count} развёртываний",
  "buildSources.rebuildStartedCount_other": "Запущено {count} развёртывания",
  "buildSources.linkServices": "Привязать сервисы",
  "buildSources.linkCapReachedTooltip":
    "К одному источнику сборки можно привязать не более {max} сервисов.",
  "buildSources.linkServicesModalTitle": "Привязать сервисы",
  "buildSources.linkServicesModalDescription":
    "Выберите сервисы для привязки к «{name}».",
  "buildSources.linkServicesLoadError":
    "Не удалось загрузить сервисы рабочего пространства.",
  "buildSources.linkServicesSearchPlaceholder": "Поиск сервисов…",
  "buildSources.linkTableSelectAll": "Выбрать все доступные сервисы",
  "buildSources.linkTableSelectService": "Выбрать {name}",
  "buildSources.linkTableService": "Сервис",
  "buildSources.linkTableEnvironment": "Окружение",
  "buildSources.linkTableAutoDeploy": "Авторазвёртывание",
  "buildSources.linkTableAutoDeployOn": "Вкл",
  "buildSources.linkTableAutoDeployOff": "Выкл",
  "buildSources.linkServicesNoEligible":
    "Нет подходящих сервисов для привязки.",
  "buildSources.linkServicesNoSearchResults": "Подходящих сервисов не найдено.",
  "buildSources.linkNotSeeingService": "Не видите сервис? {summary}",
  "buildSources.ineligibleAlreadyLinkedThis":
    "Уже привязан к этому источнику сборки",
  "buildSources.ineligibleAlreadyLinkedOther":
    "Уже привязан к другому источнику сборки",
  "buildSources.ineligibleDifferentProject": "Находится в другом проекте",
  "buildSources.ineligibleNotInProject": "Не состоит ни в одном проекте",
  "buildSources.ineligibleDifferentRuntime":
    "Использует другую среду выполнения, чем этот источник сборки",
  "buildSources.ineligibleNoStartCommand": "Нет команды запуска",
  "buildSources.ineligibleStaticSite":
    "Статические сайты нельзя привязать к источнику сборки",
  "buildSources.ineligibleNoPermission":
    "У вас нет прав на изменение этого сервиса",
  "buildSources.linkProtectedEnvWarning":
    "Источники сборки находятся вне контроля защищённых окружений. Любой, у кого есть доступ к этому источнику, может повлиять на то, что разворачивается в {environments}.",
  "buildSources.linkFooterDeploy_one": "{count} сервис развернётся сразу",
  "buildSources.linkFooterDeploy_few": "{count} сервиса развернутся сразу",
  "buildSources.linkFooterDeploy_many": "{count} сервисов развернутся сразу",
  "buildSources.linkFooterDeploy_other": "{count} сервисов развернутся сразу",
  "buildSources.linkFooterDeployNone": "Ни один сервис не развернётся сразу",
  "buildSources.linkServicesSubmit_one": "Привязать {count} сервис",
  "buildSources.linkServicesSubmit_few": "Привязать {count} сервиса",
  "buildSources.linkServicesSubmit_many": "Привязать {count} сервисов",
  "buildSources.linkServicesSubmit_other": "Привязать {count} сервисов",
  "buildSources.linkBatchLinked_one": "Привязан {count} сервис",
  "buildSources.linkBatchLinked_few": "Привязаны {count} сервиса",
  "buildSources.linkBatchLinked_many": "Привязано {count} сервисов",
  "buildSources.linkBatchLinked_other": "Привязано {count} сервисов",
  "buildSources.linkBatchDeploying_one": "{count} разворачивается",
  "buildSources.linkBatchDeploying_few": "{count} разворачиваются",
  "buildSources.linkBatchDeploying_many": "{count} разворачиваются",
  "buildSources.linkBatchDeploying_other": "{count} разворачиваются",
  "buildSources.linkBatchAutoDeployOff_one":
    "{count} с выключенным авторазвёртыванием",
  "buildSources.linkBatchAutoDeployOff_few":
    "{count} с выключенным авторазвёртыванием",
  "buildSources.linkBatchAutoDeployOff_many":
    "{count} с выключенным авторазвёртыванием",
  "buildSources.linkBatchAutoDeployOff_other":
    "{count} с выключенным авторазвёртыванием",
  "buildSources.linkBatchSuspended_one": "{count} приостановлен",
  "buildSources.linkBatchSuspended_few": "{count} приостановлены",
  "buildSources.linkBatchSuspended_many": "{count} приостановлено",
  "buildSources.linkBatchSuspended_other": "{count} приостановлено",
  "buildSources.linkBatchFailedTitle_one":
    "Не удалось привязать {count} сервис",
  "buildSources.linkBatchFailedTitle_few":
    "Не удалось привязать {count} сервиса",
  "buildSources.linkBatchFailedTitle_many":
    "Не удалось привязать {count} сервисов",
  "buildSources.linkBatchFailedTitle_other":
    "Не удалось привязать {count} сервисов",
  "buildSources.manualBuild": "Ручная сборка",
  "buildSources.buildLatestCommit": "Собрать последний коммит",
  "buildSources.buildSpecificCommit": "Собрать конкретный коммит",
  "buildSources.clearCacheAndBuild": "Очистить кеш сборки и собрать",
  "buildSources.buildCommitDescription":
    "Выберите коммит из любой ветки. Затем выберите связанные сервисы, в которых его развернуть.",
  "buildSources.buildCommitClearCache": "Очистить кеш сборки",
  "buildSources.buildNext": "Далее",
  "buildSources.buildBack": "Назад",
  "buildSources.buildCommitServicesDescription":
    "bex один раз соберёт коммит {commit} из {name}, а затем развернёт его в каждом выбранном вами сервисе.",
  "buildSources.clearCacheServicesDescription":
    "bex очистит кеш сборки, один раз соберёт последний коммит {name}, а затем развернёт его в каждом выбранном вами сервисе.",
  "buildSources.buildAndDeploySubmit_one":
    "Собрать и развернуть в {count} сервисе",
  "buildSources.buildAndDeploySubmit_few":
    "Собрать и развернуть в {count} сервисах",
  "buildSources.buildAndDeploySubmit_many":
    "Собрать и развернуть в {count} сервисах",
  "buildSources.buildAndDeploySubmit_other":
    "Собрать и развернуть в {count} сервиса",
  "buildSources.buildCommitSubmit": "Собрать коммит",
  "buildSources.buildSubmit": "Собрать",
  "buildSources.buildSubmittingBuild": "Запуск сборки",
  "buildSources.commitsTitle": "Коммиты",
  "buildSources.commitsSearchPlaceholder": "Поиск коммитов…",
  "buildSources.commitsLoading": "Загрузка коммитов",
  "buildSources.commitsLoadErrorTitle": "Не удалось загрузить коммиты",
  "buildSources.commitsLoadErrorBody": "Что-то пошло не так. Попробуйте снова.",
  "buildSources.commitsProviderErrorBody":
    "Не удалось получить коммиты {branch} от вашего Git-провайдера. Попробуйте снова.",
  "buildSources.commitsEmptyTitle": "Коммиты не найдены",
  "buildSources.commitsEmptyBody": "Здесь появятся последние коммиты {branch}.",
  "buildSources.linkedTitle": "Связанные сервисы",
  "buildSources.linkedSearchPlaceholder": "Поиск сервисов…",
  "buildSources.linkedColService": "Сервис",
  "buildSources.linkedColTrigger": "Триггер",
  "buildSources.linkedColDeployed": "Развёрнуто",
  "buildSources.linkedEmptyTitle": "Нет связанных сервисов",
  "buildSources.linkedEmptyBody":
    "Здесь появятся сервисы, которые развёртывают эту сборку.",
  "buildSources.linkedTriggerManual": "Вручную",
  "buildSources.linkedTriggerAutoDeploy": "Автодеплой",
  "buildSources.linkedTriggerApi": "API",
  "buildSources.linkedTriggerDeployHook": "Deploy Hook",
  "buildSources.linkedTriggerFirstDeploy": "Первое развёртывание",
  "buildSources.linkedTriggerRollback": "Откат",
  "buildSources.linkedTriggerEnvUpdated": "Окружение обновлено",
  "buildSources.linkedTriggerConfigUpdated": "Конфигурация обновлена",
  "buildSources.linkedTriggerMaintenance": "Обслуживание",
  "buildSources.linkedTriggerBlueprint": "Blueprint",
  "buildSources.linkedTriggerResumed": "Возобновлено",
  "buildSources.deployNoBuilds":
    "У этого источника сборки нет сборок для деплоя.",
  "buildSources.deployLatestInProgress": "Последняя сборка ещё выполняется.",
  "buildSources.deployLatestUnavailable":
    "Последнюю сборку нельзя развернуть. Вместо этого разверните конкретную сборку.",
  "buildSources.deployBuildToServiceBody":
    "Развернуть конкретную сборку в {name}.",
  "buildSources.deployingBuildToast": "Деплой сборки в {name}.",
  "buildSources.deployingBuildView": "Открыть деплой",
};

export default ruBuildSources;

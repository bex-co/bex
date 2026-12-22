import type { TranslationEntry } from "@/i18n";

const ruBuildSources: Record<string, TranslationEntry> = {
  "buildSources.pageTitle": {
    message: "Источники сборки",
    description: "Title of the Build Sources list page",
  },
  "buildSources.pageDescription": {
    message:
      "Собирайте один раз из репозитория Git или образа Docker и разворачивайте артефакт сразу на нескольких сервисах.",
    description: "Subtitle of the Build Sources list page",
  },
  "buildSources.resourceType": {
    message: "Источник сборки",
    description: "Singular resource type label shown in global search results",
  },
  "buildSources.newButton": {
    message: "Новый источник сборки",
    description: "Primary CTA button to create a new Build Source",
  },
  "buildSources.backToList": {
    message: "Назад к источникам сборки",
    description: "Back button label returning to /build-sources",
  },
  "buildSources.viewAll": {
    message: "Показать все",
    description: "Link from Project Overview Build Sources section to /build-sources",
  },
  "buildSources.viewBuildSources": {
    message: "Открыть источники сборки",
    description: "Button in partial-link alert navigating to /build-sources",
  },
  "buildSources.emptyTitle": {
    message: "Источников сборки пока нет",
    description: "Empty state heading when the workspace has no build sources",
  },
  "buildSources.emptyDescription": {
    message:
      "Создайте источник сборки, чтобы использовать одну сборку Git или образ Docker сразу для Web Service, Private Service, Background Worker и Cron Job.",
    description: "Empty state explanation on /build-sources",
  },
  "buildSources.refreshError": {
    message:
      "Не удалось обновить источники сборки. Показаны кэшированные данные.",
    description: "Inline error banner when a background refresh fails over cached rows",
  },
  "buildSources.searchPlaceholder": {
    message: "Поиск по имени, репозиторию, образу или проекту…",
    description: "Placeholder for the /build-sources search input",
  },
  "buildSources.searchLabel": {
    message: "Поиск источников сборки",
    description: "Accessible label for the /build-sources search input",
  },
  "buildSources.resetFilters": {
    message: "Сбросить фильтры",
    description: "Button to clear active search and kind filters on /build-sources",
  },
  "buildSources.filterKindLabel": {
    message: "Фильтр по типу источника",
    description: "Accessible label for the source-kind filter button group",
  },
  "buildSources.filterAll": {
    message: "Все",
    description: "Filter button showing both Git and Docker image build sources",
  },
  "buildSources.kindGit": {
    message: "Git",
    description: "Source kind badge and filter label for Git-backed build sources",
  },
  "buildSources.kindImage": {
    message: "Образ Docker",
    description: "Source kind badge and filter label for Docker-image-backed build sources",
  },
  "buildSources.noMatchesTitle": {
    message: "Подходящих источников сборки нет",
    description: "Heading when search or kind filter matches zero build sources",
  },
  "buildSources.noMatchesDescription": {
    message: "Попробуйте изменить поисковый запрос или сбросить фильтр типа.",
    description: "Body copy when search or kind filter matches zero build sources",
  },
  "buildSources.colName": {
    message: "Имя",
    description: "Table column header for Build Source name",
  },
  "buildSources.colSource": {
    message: "Источник",
    description: "Table column header for Git repo/branch or Docker image",
  },
  "buildSources.colLinkedServices": {
    message: "Связанные сервисы",
    description: "Table column header for linked service count",
  },
  "buildSources.colProject": {
    message: "Проект",
    description: "Table column header for optional project scope",
  },
  "buildSources.colUpdated": {
    message: "Обновлено",
    description: "Table column header for last updated timestamp",
  },
  "buildSources.copyId": {
    message: "Скопировать ID источника сборки",
    description: "Accessible label for copying a bds- ID",
  },
  "buildSources.copied": {
    message: "Скопировано",
    description: "Copy button confirmation tooltip",
  },
  "buildSources.copyError": {
    message: "Не удалось скопировать",
    description: "Copy button failure tooltip",
  },
  "buildSources.linkedServicesCount_one": {
    message: "{count} сервис",
    description: "One linked service",
  },
  "buildSources.linkedServicesCount_few": {
    message: "{count} сервиса",
    description: "Few linked services",
  },
  "buildSources.linkedServicesCount_many": {
    message: "{count} сервисов",
    description: "Many linked services",
  },
  "buildSources.linkedServicesCount_other": {
    message: "{count} сервиса",
    description: "Other linked services",
  },
  "buildSources.workspaceScope": {
    message: "Рабочее пространство",
    description: "Label when a build source is workspace-wide (not scoped to a project)",
  },
  "buildSources.createTitle": {
    message: "Новый источник сборки",
    description: "Page heading of /build-sources/new",
  },
  "buildSources.createDescription": {
    message:
      "Настройте общую сборку из репозитория Git или образ Docker, из которого смогут разворачиваться несколько сервисов.",
    description: "Subtitle of /build-sources/new",
  },
  "buildSources.createSubmit": {
    message: "Создать источник сборки",
    description: "Submit button label on /build-sources/new",
  },
  "buildSources.createSuccess": {
    message: 'Источник сборки «{name}» создан',
    description: "Toast shown after creating a Build Source",
  },
  "buildSources.createError": {
    message: "Не удалось создать источник сборки. Попробуйте снова.",
    description: "Fallback error toast when createBuildSource fails",
  },
  "buildSources.updateSuccess": {
    message: 'Источник сборки «{name}» обновлён',
    description: "Toast shown after updating a Build Source",
  },
  "buildSources.updateError": {
    message: "Не удалось обновить источник сборки. Попробуйте снова.",
    description: "Fallback error toast when updateBuildSource fails",
  },
  "buildSources.deleteSuccess": {
    message: 'Источник сборки «{name}» удалён',
    description: "Toast shown after deleting a Build Source",
  },
  "buildSources.deleteError": {
    message: "Не удалось удалить источник сборки. Попробуйте снова.",
    description: "Fallback error toast when deleteBuildSource fails",
  },
  "buildSources.triggerBuildError": {
    message: "Не удалось запустить сборку. Попробуйте снова.",
    description: "Fallback error toast when triggerBuild fails",
  },
  "buildSources.createPermissionDenied": {
    message:
      "Для создания источника сборки требуются права Developer или Admin в этом рабочем пространстве.",
    description: "Read-only notice shown on /build-sources/new when can_create is false",
  },
  "buildSources.createBlockedSource": {
    message: "Выберите репозиторий Git или образ Docker, чтобы продолжить.",
    description: "Action bar hint while no source is selected",
  },
  "buildSources.partiallyLinkedTitle": {
    message: "Источник сборки создан с частичной привязкой сервисов",
    description: "Alert heading when createBuildSource returns 409 BUILD_SOURCE_PARTIALLY_LINKED",
  },
  "buildSources.partiallyLinkedDescription": {
    message:
      "Источник сборки {id} создан, но привязать все выбранные сервисы не удалось.",
    description: "Alert summary naming the newly created bds- ID on partial link conflict",
  },
  "buildSources.partiallyLinkedSucceeded": {
    message: "Привязаны: {services}",
    description: "List of services that were successfully linked before the conflict",
  },
  "buildSources.partiallyLinkedFailed": {
    message: "Ошибка привязки: {service}",
    description: "The service whose link failed during create",
  },
  "buildSources.fieldSource": {
    message: "Источник",
    description: "Create form label for Git repository vs Docker image picker",
  },
  "buildSources.fieldSourceDescription": {
    message:
      "Выберите подключённый репозиторий GitHub, публичный URL Git или существующий образ Docker.",
    description: "Help text for the source picker row on /build-sources/new",
  },
  "buildSources.fieldName": {
    message: "Имя",
    description: "Create form label for Build Source name",
  },
  "buildSources.fieldNameDescription": {
    message: "Уникальное имя в пределах этого рабочего пространства.",
    description: "Help text for Build Source name",
  },
  "buildSources.fieldNamePlaceholder": {
    message: "my-shared-api",
    description: "Placeholder for Build Source name input",
  },
  "buildSources.errorNameTaken": {
    message:
      'Источник сборки с именем «{name}» уже существует в этом рабочем пространстве.',
    description: "Inline error when BUILD_SOURCE_NAME_TAKEN is returned",
  },
  "buildSources.fieldProject": {
    message: "Проект",
    description: "Create form label for optional Project scope",
  },
  "buildSources.fieldProjectDescription": {
    message: "При необходимости ограничьте источник сборки одним проектом.",
    description: "Help text for optional Project selector",
  },
  "buildSources.fieldProjectNone": {
    message: "Нет (на всё рабочее пространство)",
    description: "Option leaving the build source unscoped at workspace level",
  },
  "buildSources.fieldRuntime": {
    message: "Среда выполнения",
    description: "Create form label for Git build source runtime",
  },
  "buildSources.fieldRuntimeDescription": {
    message: "Выберите встроенную среду выполнения или Docker.",
    description: "Help text for Git build source runtime selector",
  },
  "buildSources.fieldBranch": {
    message: "Ветка",
    description: "Create form label for Git branch",
  },
  "buildSources.fieldBranchDescription": {
    message:
      "Ветка Git для сборки. По умолчанию используется основная ветка репозитория.",
    description: "Help text for Git branch input",
  },
  "buildSources.fieldGitRegistryDescription": {
    message:
      "Необязательные учётные данные для загрузки приватных базовых образов при сборке Docker.",
    description: "Help text for registry credential on Docker Git build sources",
  },
  "buildSources.fieldEnvGroups": {
    message: "Группы окружения для сборки",
    description: "Label for selecting workspace env groups in build-time environment",
  },
  "buildSources.fieldEnvGroupsDescription": {
    message:
      "Подключите группы окружения уровня рабочего пространства к среде сборки. Группы, привязанные к окружению, недоступны.",
    description: "Help text for build-time env group checkboxes",
  },
  "buildSources.fieldEnvGroupsEmpty": {
    message: "Групп окружения уровня рабочего пространства нет.",
    description: "Empty message when no workspace-level env groups exist",
  },
  "buildSources.linkServicesTitle": {
    message: "Привязать существующие сервисы",
    description: "Section heading for optional initial serviceIds linking",
  },
  "buildSources.linkServicesDescription": {
    message:
      "При необходимости привяжите существующие Web Service, Private Service, Background Worker или Cron Job. Static Site не поддерживают источники сборки.",
    description: "Section description for optional initial serviceIds linking",
  },
  "buildSources.linkServicesEmpty": {
    message: "В этом рабочем пространстве пока нет сервисов для привязки.",
    description: "Empty message when workspace has no linkable services",
  },
  "buildSources.projectSectionTitle": {
    message: "Источники сборки",
    description: "Heading of the Build Sources section on Project Overview",
  },
  "buildSources.projectLoadError": {
    message: "Не удалось загрузить источники сборки для этого проекта.",
    description: "Error text inside Project Overview Build Sources section",
  },
  "buildSources.projectEmptyDescription": {
    message: "К этому проекту пока не привязаны источники сборки.",
    description: "Empty state text inside Project Overview Build Sources section",
  },
  "buildSources.viewBuildSource": {
    message: "Открыть источник сборки",
    description: "Button navigating to a newly created Build Source detail page",
  },
  "buildSources.detailTabsLabel": {
    message: "Разделы источника сборки",
    description: "Accessible label for the Build Source detail tab navigation",
  },
  "buildSources.tabBuilds": {
    message: "Сборки",
    description: "Tab label for Build Source build history",
  },
  "buildSources.tabServices": {
    message: "Сервисы",
    description: "Tab label for Build Source linked services",
  },
  "buildSources.tabEnvironment": {
    message: "Окружение",
    description: "Tab label for Build Source build-time environment",
  },
  "buildSources.tabSettings": {
    message: "Настройки",
    description: "Tab label for Build Source settings and danger zone",
  },
  "buildSources.triggerResultSkippedTitle_one": {
    message: "Пропущен {count} связанный сервис",
    description: "Singular alert heading when triggerBuild returns skippedServices",
  },
  "buildSources.triggerResultSkippedTitle_few": {
    message: "Пропущено {count} связанных сервиса",
    description: "Few alert heading when triggerBuild returns skippedServices",
  },
  "buildSources.triggerResultSkippedTitle_many": {
    message: "Пропущено {count} связанных сервисов",
    description: "Many alert heading when triggerBuild returns skippedServices",
  },
  "buildSources.triggerResultSkippedTitle_other": {
    message: "Пропущено {count} связанных сервисов",
    description: "Other alert heading when triggerBuild returns skippedServices",
  },
  "buildSources.skippedReasonSuspended": {
    message: "Приостановлен",
    description: "Badge label when a service was skipped because it is suspended",
  },
  "buildSources.buildStatusSucceeded": {
    message: "Успешно",
    description: "Build status badge for succeeded builds",
  },
  "buildSources.buildStatusFailed": {
    message: "Ошибка",
    description: "Build status badge for failed builds",
  },
  "buildSources.buildStatusCanceled": {
    message: "Отменена",
    description: "Build status badge for canceled builds",
  },
  "buildSources.buildStatusInProgress": {
    message: "Сборка",
    description: "Build status badge for in-progress builds",
  },
  "buildSources.buildStatusCreated": {
    message: "В очереди",
    description: "Build status badge for newly queued builds",
  },
  "buildSources.buildStatusUnknown": {
    message: "Неизвестно",
    description: "Fallback build status badge",
  },
  "buildSources.buildsEmptyTitle": {
    message: "Сборок пока нет",
    description: "Empty state heading on the Builds tab",
  },
  "buildSources.buildsEmptyGitDescription": {
    message: "Запустите сборку вручную или отправьте изменения в отслеживаемую ветку, чтобы получить первый артефакт.",
    description: "Empty state description on Builds tab for Git build sources",
  },
  "buildSources.buildsEmptyImageDescription": {
    message: "Источники сборки из Docker-образа фиксируют версии образов при развёртывании связанных сервисов.",
    description: "Empty state description on Builds tab for image build sources",
  },
  "buildSources.buildsRefreshError": {
    message: "Не удалось обновить список сборок. Показаны кешированные данные.",
    description: "Inline error banner when polling builds fails over cached rows",
  },
  "buildSources.buildsLoadMore": {
    message: "Загрузить ещё сборки",
    description: "Pagination button loading older builds",
  },
  "buildSources.colBuildId": {
    message: "ID сборки",
    description: "Table header for build ID column",
  },
  "buildSources.colStatus": {
    message: "Статус",
    description: "Table header for build status column",
  },
  "buildSources.colArtifact": {
    message: "Коммит / Образ",
    description: "Table header for commit SHA or image digest column",
  },
  "buildSources.colDuration": {
    message: "Длительность",
    description: "Table header for build duration column",
  },
  "buildSources.colDeploys": {
    message: "Развёртывания",
    description: "Table header for fan-out deploys count column",
  },
  "buildSources.colStarted": {
    message: "Запущена",
    description: "Table header for build start timestamp column",
  },
  "buildSources.buildDeploysCount_one": {
    message: "{count} развёртывание",
    description: "Singular badge count of fan-out deploys on a build",
  },
  "buildSources.buildDeploysCount_few": {
    message: "{count} развёртывания",
    description: "Few badge count of fan-out deploys on a build",
  },
  "buildSources.buildDeploysCount_many": {
    message: "{count} развёртываний",
    description: "Many badge count of fan-out deploys on a build",
  },
  "buildSources.buildDeploysCount_other": {
    message: "{count} развёртывания",
    description: "Other badge count of fan-out deploys on a build",
  },
  "buildSources.buildSkippedCount_one": {
    message: "пропущен {count}",
    description: "Singular badge count of skipped services on a build",
  },
  "buildSources.buildSkippedCount_few": {
    message: "пропущено {count}",
    description: "Few badge count of skipped services on a build",
  },
  "buildSources.buildSkippedCount_many": {
    message: "пропущено {count}",
    description: "Many badge count of skipped services on a build",
  },
  "buildSources.buildSkippedCount_other": {
    message: "пропущено {count}",
    description: "Other badge count of skipped services on a build",
  },
  "buildSources.backToBuilds": {
    message: "Назад к сборкам",
    description: "Back link from Build Detail to the Builds tab",
  },
  "buildSources.copyBuildId": {
    message: "Скопировать ID сборки",
    description: "Accessible label for copying a bld- ID",
  },
  "buildSources.buildDetailSubtitle": {
    message: "Сборка для {name}",
    description: "Subtitle under the bld- ID on Build Detail",
  },
  "buildSources.buildDetailRefreshError": {
    message: "Не удалось обновить сведения о сборке. Показано последнее загруженное состояние.",
    description: "Inline error banner when build detail polling fails",
  },
  "buildSources.factStarted": {
    message: "Запущена",
    description: "Fact label for build start timestamp",
  },
  "buildSources.factCommit": {
    message: "Коммит",
    description: "Fact label for build commit SHA",
  },
  "buildSources.copyImageReference": {
    message: "Копировать ссылку на образ",
    description: "Accessible name for copying the full built image reference",
  },
  "buildSources.factArtifact": {
    message: "Артефакт",
    description: "Fact label for built image reference and digest",
  },
  "buildSources.imageBuildLogsNotice": {
    message: "Источники сборки из Docker-образа используют готовый образ и не создают логов сборки.",
    description: "Notice shown on Build Detail for image-backed build sources",
  },
  "buildSources.servicesTabTitle": {
    message: "Связанные сервисы",
    description: "Heading of the Linked Services tab",
  },
  "buildSources.servicesTabDescription": {
    message: "Сервисы, привязанные к этому источнику сборки, развёртывают артефакты его сборок.",
    description: "Description of the Linked Services tab",
  },
  "buildSources.linkExistingService": {
    message: "Привязать существующий сервис",
    description: "Button opening the Link Existing Service dialog",
  },
  "buildSources.servicesEmptyTitle": {
    message: "Нет связанных сервисов",
    description: "Empty state heading on Linked Services tab",
  },
  "buildSources.servicesEmptyDescription": {
    message: "Привяжите существующие Web Service, Private Service, Background Worker или Cron Job, чтобы использовать общие сборки.",
    description: "Empty state description on Linked Services tab",
  },
  "buildSources.autoDeployOn": {
    message: "Авторазвёртывание вкл.",
    description: "Badge indicating a linked service auto-deploys new builds",
  },
  "buildSources.autoDeployOff": {
    message: "Авторазвёртывание выкл.",
    description: "Badge indicating a linked service requires manual deploys",
  },
  "buildSources.changeOrUnlinkSource": {
    message: "Изменить источник",
    description: "Link to a service's settings page to switch or unlink its source",
  },
  "buildSources.linkDialogTitle": {
    message: "Привязать существующий сервис",
    description: "Heading of the Link Existing Service dialog",
  },
  "buildSources.linkDialogDescription": {
    message: "Привяжите существующий сервис рабочего пространства к «{name}». Привязка сохраняет источник без запуска развёртывания.",
    description: "Description of the Link Existing Service dialog",
  },
  "buildSources.linkDialogNoEligible": {
    message: "Все подходящие сервисы в этом рабочем пространстве уже привязаны или ещё не созданы.",
    description: "Message when no linkable unlinked services exist",
  },
  "buildSources.linkDialogServiceLabel": {
    message: "Сервис",
    description: "Select label in Link Existing Service dialog",
  },
  "buildSources.linkDialogServicePlaceholder": {
    message: "Выберите сервис…",
    description: "Select placeholder in Link Existing Service dialog",
  },
  "buildSources.linkDialogStartCommandHint": {
    message: "Обязательно для источников с нативной средой выполнения, чтобы сервис знал, как запускаться.",
    description: "Help text for startCommand input in Link Existing Service dialog",
  },
  "buildSources.linkDialogSubmit": {
    message: "Привязать сервис",
    description: "Submit button label in Link Existing Service dialog",
  },
  "buildSources.envImageUnsupportedTitle": {
    message: "Окружение сборки недоступно для источников из Docker-образа",
    description: "Fallback heading if an image build source visits /environment",
  },
  "buildSources.envImageUnsupportedBody": {
    message: "Переменные окружения и секретные файлы сборки поддерживаются только для Git-источников сборки.",
    description: "Fallback body if an image build source visits /environment",
  },
  "buildSources.envSaveNote": {
    message: "«Только сохранить» применяет изменения при следующей сборке. «Сохранить и пересобрать» запускает её сейчас.",
    description: "Top note on Build-time Environment tab: what its two save choices do (w1/m700)",
  },
  "buildSources.envVarsDescription": {
    message: "Доступны во время сборок этого источника. Изменения вступят в силу при следующей сборке.",
    description: "Environment Variables card description on Build-time Environment tab",
  },
  "buildSources.envGroupsPanelDescription": {
    message: "Группы окружения уровня рабочего пространства для этапа сборки. Изменения применяются при следующей сборке без развёртывания.",
    description: "Environment Groups card description on Build-time Environment tab",
  },
  "buildSources.envGroupsNoneLinked": {
    message: "К этому источнику сборки не привязана ни одна группа окружения.",
    description: "Empty state when no env groups are linked to a build source",
  },
  "buildSources.settingsIdentityTitle": {
    message: "Идентификация и область",
    description: "Heading of read-only identity card on Settings tab",
  },
  "buildSources.settingsIdentityDescription": {
    message: "Неизменяемые идентификаторы и область действия этого источника сборки.",
    description: "Description of read-only identity card on Settings tab",
  },
  "buildSources.settingsFieldId": {
    message: "ID источника сборки",
    description: "Label for read-only bds- ID field on Settings tab",
  },
  "buildSources.settingsConfigTitle": {
    message: "Конфигурация сборки",
    description: "Heading of editable settings card on Settings tab",
  },
  "buildSources.settingsNoBuildNote": {
    message: "Сохранение настроек обновляет источник сборки без запуска сборки.",
    description: "Inline note explaining Settings edits do not rebuild",
  },
  "buildSources.settingsFieldRepoUrl": {
    message: "URL репозитория",
    description: "Input label for Git repository URL on Settings tab",
  },
  "buildSources.settingsInvalidRepoUrl": {
    message: "Введите корректный URL Git-репозитория.",
    description: "Validation error for malformed repo URL on Settings tab",
  },
  "buildSources.settingsInvalidImageUrl": {
    message: "Введите корректную ссылку на Docker-образ.",
    description: "Validation error for malformed image URL on Settings tab",
  },
  "buildSources.settingsSaveButton": {
    message: "Сохранить изменения",
    description: "Submit button label on Settings tab",
  },
  "buildSources.settingsSaving": {
    message: "Сохранение…",
    description: "Submit button label while updateBuildSource is in flight",
  },
  "buildSources.dangerZoneTitle": {
    message: "Опасная зона",
    description: "Heading of Delete Build Source card on Settings tab",
  },
  "buildSources.dangerZoneDescription": {
    message: "Безвозвратно удалите этот источник сборки и его конфигурацию сборки. Это действие нельзя отменить.",
    description: "Description of Delete Build Source card",
  },
  "buildSources.deleteBlockedTitle_one": {
    message: "Отвяжите {count} сервис перед удалением",
    description: "Singular alert heading blocking delete when services remain linked",
  },
  "buildSources.deleteBlockedTitle_few": {
    message: "Отвяжите {count} сервиса перед удалением",
    description: "Few alert heading blocking delete when services remain linked",
  },
  "buildSources.deleteBlockedTitle_many": {
    message: "Отвяжите {count} сервисов перед удалением",
    description: "Many alert heading blocking delete when services remain linked",
  },
  "buildSources.deleteBlockedTitle_other": {
    message: "Отвяжите {count} сервисов перед удалением",
    description: "Other alert heading blocking delete when services remain linked",
  },
  "buildSources.deleteBlockedDescription": {
    message: "Источник сборки нельзя удалить, пока на него ссылаются сервисы. Сначала переключите каждый связанный сервис на другой источник:",
    description: "Explanation under delete-blocked alert",
  },
  "buildSources.deleteButton": {
    message: "Удалить источник сборки",
    description: "Destructive button opening the delete confirmation dialog",
  },
  "buildSources.deleteConfirmTitle": {
    message: "Удалить «{name}»?",
    description: "Title of Delete Build Source confirmation dialog",
  },
  "buildSources.deleteConfirmBody": {
    message: "Источник сборки и его окружение сборки будут безвозвратно удалены. Историю сборок и настройки восстановить не удастся.",
    description: "Body of Delete Build Source confirmation dialog",
  },
  "buildSources.deleteConfirmPrompt": {
    message: "Введите {phrase} ниже для подтверждения.",
    description: "Sudo command prompt inside Delete Build Source confirmation dialog",
  },
  "buildSources.deleteConfirmButton": {
    message: "Удалить источник сборки",
    description: "Confirm action label inside Delete Build Source confirmation dialog",
  },
  "buildSources.rebuildAndDeploy": {
    message: "Пересобрать и развернуть",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the dialog's title, and the button on a failed build's deploy page that opens it",
  },
  "buildSources.rebuildDialogDescription": {
    message: "bex один раз соберёт последний коммит {name}, а затем развернёт его в каждом выбранном вами сервисе.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): what the dialog does; {name} is the Build Source's name, shown in bold",
  },
  "buildSources.linkedServicesLoading": {
    message: "Загрузка связанных сервисов",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): accessible name of the linked services table while its rows load",
  },
  "buildSources.linkedColumnBuild": {
    message: "Сборка",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): column heading for the build each linked service runs now",
  },
  "buildSources.linkedThisService": {
    message: "Этот сервис",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): badge beside the name of the service whose deploy page opened the dialog",
  },
  "buildSources.linkedBuildsBehind_one": {
    message: "отстаёт на {count} сборку",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): badge beside a linked service's running build, counting the Build Source's newer succeeded builds",
  },
  "buildSources.linkedBuildsBehind_few": {
    message: "отстаёт на {count} сборки",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): badge beside a linked service's running build, counting the Build Source's newer succeeded builds",
  },
  "buildSources.linkedBuildsBehind_many": {
    message: "отстаёт на {count} сборок",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): badge beside a linked service's running build, counting the Build Source's newer succeeded builds",
  },
  "buildSources.linkedBuildsBehind_other": {
    message: "отстаёт на {count} сборки",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): badge beside a linked service's running build, counting the Build Source's newer succeeded builds",
  },
  "buildSources.linkedSelectService": {
    message: "Развернуть в {name}",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): accessible name of a linked service's checkbox; {name} is the service's name",
  },
  "buildSources.deployResultStarting": {
    message: "Запуск",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): a selected service's status while the build and its deploys are being started",
  },
  "buildSources.deployResultStarted": {
    message: "Развёртывание запущено",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): a service's status once its deploy was started",
  },
  "buildSources.deployResultNotStarted": {
    message: "Не запущено",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): a service's status when its deploy was not started; the reason is in its tooltip",
  },
  "buildSources.deployResultQueued": {
    message: "В очереди",
    description: "Build and deploy dialogs (w41/003, Render's BuildAndDeployLinkedServices): a service's status when its deploy waits behind one in progress; the reason is in its tooltip",
  },
  "buildSources.deployQueuedReason": {
    message: "У этого сервиса идёт развёртывание. Политика перекрывающихся деплоев рабочего пространства — «Ожидание», поэтому это развёртывание начнётся, когда текущее завершится.",
    description: "Build and deploy dialogs (w41/003, Render's BuildAndDeployLinkedServices): tooltip on a queued service's status, why its deploy waits",
  },
  "buildSources.deployNotStartedSuspended": {
    message: "Этот сервис приостановлен, поэтому он не был развёрнут.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): why a service's deploy did not start, when the build skipped it as suspended",
  },
  "buildSources.deployNotStartedShutOff": {
    message: "Развёртывания для этого сервиса сейчас отключены, поэтому он не был развёрнут.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): why a service's deploy did not start, when its deploys are shut off (Render's DEPLOYS_SHUT_OFF)",
  },
  "buildSources.deployNotStartedUnknown": {
    message: "Не удалось запустить развёртывание этого сервиса.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): why a service's deploy did not start, when the answer gives no reason",
  },
  "buildSources.deployBlockedResumeService": {
    message: "Возобновите этот сервис, чтобы развернуть в нём сборку.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a service its owner suspended",
  },
  "buildSources.deployBlockedResumeCronJob": {
    message: "Возобновите этот Cron Job, чтобы развернуть в нём сборку.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a cron job its owner suspended",
  },
  "buildSources.deployBlockedByPlatformService": {
    message: "bex приостановил этот сервис, поэтому развернуть в нём сборку нельзя.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a service bex suspended (billing or a crash loop)",
  },
  "buildSources.deployBlockedByPlatformCronJob": {
    message: "bex приостановил этот Cron Job, поэтому развернуть в нём сборку нельзя.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a cron job bex suspended (billing or a crash loop)",
  },
  "buildSources.deployBlockedSuspendedService": {
    message: "Этот сервис приостановлен, поэтому развернуть в нём сборку нельзя.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a suspended service, when nothing says who suspended it",
  },
  "buildSources.deployBlockedSuspendedCronJob": {
    message: "Этот Cron Job приостановлен, поэтому развернуть в нём сборку нельзя.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a suspended cron job, when nothing says who suspended it",
  },
  "buildSources.rebuildBuildError": {
    message: "Не удалось запустить сборку.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error when the build could not be started and the server gave no reason worth showing",
  },
  "buildSources.rebuildNotStarted_one": {
    message: "{count} развёртывание не запущено.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error counting the selected services whose deploy did not start",
  },
  "buildSources.rebuildNotStarted_few": {
    message: "{count} развёртывания не запущены.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error counting the selected services whose deploy did not start",
  },
  "buildSources.rebuildNotStarted_many": {
    message: "{count} развёртываний не запущено.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error counting the selected services whose deploy did not start",
  },
  "buildSources.rebuildNotStarted_other": {
    message: "{count} развёртывания не запущено.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error counting the selected services whose deploy did not start",
  },
  "buildSources.linkedServicesLoadError": {
    message: "Не удалось загрузить сервисы, привязанные к этому источнику сборки.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error when the linked services could not be read, beside Try again",
  },
  "buildSources.linkedServicesGone": {
    message: "Этот источник сборки больше не существует, или вы не можете его просматривать.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error when the Build Source was deleted or the member may not read it",
  },
  "buildSources.rebuildSubmitNone": {
    message: "Развернуть сервисы",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the disabled submit button when no service is selected",
  },
  "buildSources.rebuildSubmit_one": {
    message: "Развернуть {count} сервис",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the submit button, counting the selected services whose deploy has not started",
  },
  "buildSources.rebuildSubmit_few": {
    message: "Развернуть {count} сервиса",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the submit button, counting the selected services whose deploy has not started",
  },
  "buildSources.rebuildSubmit_many": {
    message: "Развернуть {count} сервисов",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the submit button, counting the selected services whose deploy has not started",
  },
  "buildSources.rebuildSubmit_other": {
    message: "Развернуть {count} сервиса",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the submit button, counting the selected services whose deploy has not started",
  },
  "buildSources.rebuildSubmitting": {
    message: "Запуск развёртываний",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the submit button while the build and its deploys are being started",
  },
  "buildSources.rebuildStarted_one": {
    message: "Запущено {count} развёртывание",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): toast after every selected service's deploy started, counting them",
  },
  "buildSources.rebuildStarted_few": {
    message: "Запущено {count} развёртывания",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): toast after every selected service's deploy started, counting them",
  },
  "buildSources.rebuildStarted_many": {
    message: "Запущено {count} развёртываний",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): toast after every selected service's deploy started, counting them",
  },
  "buildSources.rebuildStarted_other": {
    message: "Запущено {count} развёртывания",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): toast after every selected service's deploy started, counting them",
  },
  "buildSources.rebuildQueued_one": {
    message: "{count} развёртывание поставлено в очередь за текущим развёртыванием",
    description: "Build and deploy dialogs (w41/003, Render's toast): toast when every chosen deploy queued behind one in progress, counting them",
  },
  "buildSources.rebuildQueued_few": {
    message: "{count} развёртывания поставлены в очередь за текущими развёртываниями",
    description: "Build and deploy dialogs (w41/003, Render's toast): toast when every chosen deploy queued behind one in progress, counting them",
  },
  "buildSources.rebuildQueued_many": {
    message: "{count} развёртываний поставлено в очередь за текущими развёртываниями",
    description: "Build and deploy dialogs (w41/003, Render's toast): toast when every chosen deploy queued behind one in progress, counting them",
  },
  "buildSources.rebuildQueued_other": {
    message: "{count} развёртывания поставлено в очередь за текущими развёртываниями",
    description: "Build and deploy dialogs (w41/003, Render's toast): toast when every chosen deploy queued behind one in progress, counting them",
  },
  "buildSources.rebuildStartedAndQueued_one": {
    message: "{started}, ещё {count} — в очереди за текущим развёртыванием",
    description: "Build and deploy dialogs (w41/003, Render's toast): toast when some chosen deploys started and the rest queued behind one in progress; {started} is rebuildStartedCount, {count} the queued ones",
  },
  "buildSources.rebuildStartedAndQueued_few": {
    message: "{started}, ещё {count} — в очереди за текущими развёртываниями",
    description: "Build and deploy dialogs (w41/003, Render's toast): toast when some chosen deploys started and the rest queued behind one in progress; {started} is rebuildStartedCount, {count} the queued ones",
  },
  "buildSources.rebuildStartedAndQueued_many": {
    message: "{started}, ещё {count} — в очереди за текущими развёртываниями",
    description: "Build and deploy dialogs (w41/003, Render's toast): toast when some chosen deploys started and the rest queued behind one in progress; {started} is rebuildStartedCount, {count} the queued ones",
  },
  "buildSources.rebuildStartedAndQueued_other": {
    message: "{started}, ещё {count} — в очереди за текущими развёртываниями",
    description: "Build and deploy dialogs (w41/003, Render's toast): toast when some chosen deploys started and the rest queued behind one in progress; {started} is rebuildStartedCount, {count} the queued ones",
  },
  "buildSources.rebuildStartedCount_one": {
    message: "Запущено {count} развёртывание",
    description: "Build and deploy dialogs (w41/003, Render's toast): the started deploys inside rebuildStartedAndQueued, counting them; a language may carry its verb here so it agrees with the count",
  },
  "buildSources.rebuildStartedCount_few": {
    message: "Запущено {count} развёртывания",
    description: "Build and deploy dialogs (w41/003, Render's toast): the started deploys inside rebuildStartedAndQueued, counting them; a language may carry its verb here so it agrees with the count",
  },
  "buildSources.rebuildStartedCount_many": {
    message: "Запущено {count} развёртываний",
    description: "Build and deploy dialogs (w41/003, Render's toast): the started deploys inside rebuildStartedAndQueued, counting them; a language may carry its verb here so it agrees with the count",
  },
  "buildSources.rebuildStartedCount_other": {
    message: "Запущено {count} развёртывания",
    description: "Build and deploy dialogs (w41/003, Render's toast): the started deploys inside rebuildStartedAndQueued, counting them; a language may carry its verb here so it agrees with the count",
  },
  "buildSources.linkServices": {
    message: "Привязать сервисы",
    description: "Button opening Render's multi-select Link services modal on the Build Source Services tab (w36/m838)",
  },
  "buildSources.linkCapReachedTooltip": {
    message: "К одному источнику сборки можно привязать не более {max} сервисов.",
    description: "Tooltip when a Build Source has reached Render's 150-linked-services limit",
  },
  "buildSources.linkServicesModalTitle": {
    message: "Привязать сервисы",
    description: "Heading of the Build Source Link services modal",
  },
  "buildSources.linkServicesModalDescription": {
    message: "Выберите сервисы для привязки к «{name}».",
    description: "Description of the Build Source Link services modal",
  },
  "buildSources.linkServicesLoadError": {
    message: "Не удалось загрузить сервисы рабочего пространства.",
    description: "Error alert when the Link services modal fails to load workspace services",
  },
  "buildSources.linkServicesSearchPlaceholder": {
    message: "Поиск сервисов…",
    description: "Search input placeholder in the Build Source Link services modal",
  },
  "buildSources.linkServicesClearSearch": {
    message: "Очистить поиск",
    description: "Accessible label for the button that clears the Link services search box",
  },
  "buildSources.linkTableSelectAll": {
    message: "Выбрать все доступные сервисы",
    description: "Accessible label for the header checkbox in the Link services table",
  },
  "buildSources.linkTableSelectService": {
    message: "Выбрать {name}",
    description: "Accessible label for a service row checkbox in the Link services table",
  },
  "buildSources.linkTableService": {
    message: "Сервис",
    description: "Service column header in the Link services modal table",
  },
  "buildSources.linkTableEnvironment": {
    message: "Окружение",
    description: "Environment column header in the Link services modal table",
  },
  "buildSources.linkTableAutoDeploy": {
    message: "Авторазвёртывание",
    description: "Auto-deploy column header in the Link services modal table",
  },
  "buildSources.linkTableAutoDeployOn": {
    message: "Вкл",
    description: "Auto-deploy enabled badge in the Link services modal table",
  },
  "buildSources.linkTableAutoDeployOff": {
    message: "Выкл",
    description: "Auto-deploy disabled badge in the Link services modal table",
  },
  "buildSources.linkServicesNoEligible": {
    message: "Нет подходящих сервисов для привязки.",
    description: "Empty state in the unsearched Link services modal when no eligible services exist",
  },
  "buildSources.linkServicesNoSearchResults": {
    message: "Подходящих сервисов не найдено.",
    description: "Empty state when search matches no services in the Link services modal",
  },
  "buildSources.linkNotSeeingService": {
    message: "Не видите сервис? {summary}",
    description: "Summary sentence below the unsearched Link services table counting ineligible service reasons",
  },
  "buildSources.ineligibleAlreadyLinkedThis": {
    message: "Уже привязан к этому источнику сборки",
    description: "Ineligibility reason when a service is already linked to the current Build Source",
  },
  "buildSources.ineligibleAlreadyLinkedOther": {
    message: "Уже привязан к другому источнику сборки",
    description: "Ineligibility reason when a service is already linked to another Build Source",
  },
  "buildSources.ineligibleDifferentProject": {
    message: "Находится в другом проекте",
    description: "Ineligibility reason when a service belongs to a different project than a project-scoped Build Source",
  },
  "buildSources.ineligibleNotInProject": {
    message: "Не состоит ни в одном проекте",
    description: "Ineligibility reason when a service is not in any project while the Build Source is project-scoped",
  },
  "buildSources.ineligibleDifferentRuntime": {
    message: "Использует другую среду выполнения, чем этот источник сборки",
    description: "Ineligibility reason when a service's runtime is incompatible with the Build Source's runtime",
  },
  "buildSources.ineligibleNoStartCommand": {
    message: "Нет команды запуска",
    description: "Ineligibility reason when a service has no start command for a native Git Build Source",
  },
  "buildSources.ineligibleStaticSite": {
    message: "Статические сайты нельзя привязать к источнику сборки",
    description: "Ineligibility reason for static site services in the Link services modal",
  },
  "buildSources.ineligibleNoPermission": {
    message: "У вас нет прав на изменение этого сервиса",
    description: "Ineligibility reason when the caller lacks permission to modify a service (including non-Admins on a Protected Environment)",
  },
  "buildSources.linkProtectedEnvWarning": {
    message: "Источники сборки находятся вне контроля защищённых окружений. Любой, у кого есть доступ к этому источнику, может повлиять на то, что разворачивается в {environments}.",
    description: "Inline warning banner in Link services modal when one or more selected services belong to a Protected Environment",
  },
  "buildSources.linkFooterDeploy_one": {
    message: "{count} сервис развернётся сразу",
    description: "Footer status in Link services modal when 1 selected service will deploy immediately",
  },
  "buildSources.linkFooterDeploy_few": {
    message: "{count} сервиса развернутся сразу",
    description: "Footer status in Link services modal when a few selected services will deploy immediately",
  },
  "buildSources.linkFooterDeploy_many": {
    message: "{count} сервисов развернутся сразу",
    description: "Footer status in Link services modal when many selected services will deploy immediately",
  },
  "buildSources.linkFooterDeploy_other": {
    message: "{count} сервисов развернутся сразу",
    description: "Footer status in Link services modal when selected services will deploy immediately",
  },
  "buildSources.linkFooterDeployNone": {
    message: "Ни один сервис не развернётся сразу",
    description: "Footer status in Link services modal when no selected service will deploy immediately",
  },
  "buildSources.linkServicesSubmit_one": {
    message: "Привязать {count} сервис",
    description: "Submit button label in Link services modal when 1 service is selected",
  },
  "buildSources.linkServicesSubmit_few": {
    message: "Привязать {count} сервиса",
    description: "Submit button label in Link services modal when a few services are selected",
  },
  "buildSources.linkServicesSubmit_many": {
    message: "Привязать {count} сервисов",
    description: "Submit button label in Link services modal when many services are selected",
  },
  "buildSources.linkServicesSubmit_other": {
    message: "Привязать {count} сервисов",
    description: "Submit button label in Link services modal when services are selected",
  },
  "buildSources.linkBatchLinked_one": {
    message: "Привязан {count} сервис",
    description: "Toast title after batch-linking 1 service to a Build Source",
  },
  "buildSources.linkBatchLinked_few": {
    message: "Привязаны {count} сервиса",
    description: "Toast title after batch-linking a few services to a Build Source",
  },
  "buildSources.linkBatchLinked_many": {
    message: "Привязано {count} сервисов",
    description: "Toast title after batch-linking many services to a Build Source",
  },
  "buildSources.linkBatchLinked_other": {
    message: "Привязано {count} сервисов",
    description: "Toast title after batch-linking services to a Build Source",
  },
  "buildSources.linkBatchDeploying_one": {
    message: "{count} разворачивается",
    description: "Batch link summary clause when 1 linked service started deploying",
  },
  "buildSources.linkBatchDeploying_few": {
    message: "{count} разворачиваются",
    description: "Batch link summary clause when a few linked services started deploying",
  },
  "buildSources.linkBatchDeploying_many": {
    message: "{count} разворачиваются",
    description: "Batch link summary clause when many linked services started deploying",
  },
  "buildSources.linkBatchDeploying_other": {
    message: "{count} разворачиваются",
    description: "Batch link summary clause when linked services started deploying",
  },
  "buildSources.linkBatchAutoDeployOff_one": {
    message: "{count} с выключенным авторазвёртыванием",
    description: "Batch link summary clause when 1 linked service has auto-deploy disabled",
  },
  "buildSources.linkBatchAutoDeployOff_few": {
    message: "{count} с выключенным авторазвёртыванием",
    description: "Batch link summary clause when a few linked services have auto-deploy disabled",
  },
  "buildSources.linkBatchAutoDeployOff_many": {
    message: "{count} с выключенным авторазвёртыванием",
    description: "Batch link summary clause when many linked services have auto-deploy disabled",
  },
  "buildSources.linkBatchAutoDeployOff_other": {
    message: "{count} с выключенным авторазвёртыванием",
    description: "Batch link summary clause when linked services have auto-deploy disabled",
  },
  "buildSources.linkBatchSuspended_one": {
    message: "{count} приостановлен",
    description: "Batch link summary clause when 1 linked service is suspended",
  },
  "buildSources.linkBatchSuspended_few": {
    message: "{count} приостановлены",
    description: "Batch link summary clause when a few linked services are suspended",
  },
  "buildSources.linkBatchSuspended_many": {
    message: "{count} приостановлено",
    description: "Batch link summary clause when many linked services are suspended",
  },
  "buildSources.linkBatchSuspended_other": {
    message: "{count} приостановлено",
    description: "Batch link summary clause when linked services are suspended",
  },
  "buildSources.linkBatchFailedTitle_one": {
    message: "Не удалось привязать {count} сервис",
    description: "Inline error alert title when 1 service failed to link in a batch",
  },
  "buildSources.linkBatchFailedTitle_few": {
    message: "Не удалось привязать {count} сервиса",
    description: "Inline error alert title when a few services failed to link in a batch",
  },
  "buildSources.linkBatchFailedTitle_many": {
    message: "Не удалось привязать {count} сервисов",
    description: "Inline error alert title when many services failed to link in a batch",
  },
  "buildSources.linkBatchFailedTitle_other": {
    message: "Не удалось привязать {count} сервисов",
    description: "Inline error alert title when services failed to link in a batch",
  },
  "buildSources.manualBuild": {
    message: "Ручная сборка",
    description: "Manual Build menu (w2/m862, Render's Manual Build on a git Build Source): the menu button on a git Build Source's page",
  },
  "buildSources.buildLatestCommit": {
    message: "Собрать последний коммит",
    description: "Manual Build menu (w2/m862, Render's Manual Build on a git Build Source): the entry that builds the branch's latest commit at once and deploys it to the linked services with Auto-Deploy on; also the Builds tab's empty-state button",
  },
  "buildSources.buildSpecificCommit": {
    message: "Собрать конкретный коммит",
    description: "Manual Build menu (w2/m862, Render's Manual Build on a git Build Source): the entry, and the title of its dialog, that builds a chosen commit",
  },
  "buildSources.clearCacheAndBuild": {
    message: "Очистить кеш сборки и собрать",
    description: "Manual Build menu (w2/m862, Render's Manual Build on a git Build Source): the entry, and the title of its dialog, that builds the latest commit without the build cache",
  },
  "buildSources.buildCommitDescription": {
    message: "Выберите коммит из любой ветки. Затем выберите связанные сервисы, в которых его развернуть.",
    description: "Build a specific commit dialog (w2/m862, Render's): the commit step's description",
  },
  "buildSources.buildCommitClearCache": {
    message: "Очистить кеш сборки",
    description: "Build a specific commit dialog (w2/m862, Render's): the checkbox that builds the chosen commit without the build cache",
  },
  "buildSources.buildNext": {
    message: "Далее",
    description: "Build a specific commit dialog (w2/m862, Render's): the button from the commit step to the linked services step",
  },
  "buildSources.buildBack": {
    message: "Назад",
    description: "Build a specific commit dialog (w2/m862, Render's): the button from the linked services step back to the commit step",
  },
  "buildSources.buildCommitServicesDescription": {
    message: "bex один раз соберёт коммит {commit} из {name}, а затем развернёт его в каждом выбранном вами сервисе.",
    description: "Build a specific commit dialog (w2/m862, Render's): the linked services step's description; {commit} is the chosen commit's short SHA, shown as code, and {name} the Build Source's name, shown in bold",
  },
  "buildSources.clearCacheServicesDescription": {
    message: "bex очистит кеш сборки, один раз соберёт последний коммит {name}, а затем развернёт его в каждом выбранном вами сервисе.",
    description: "Clear build cache & build dialog (w2/m862, Render's): the dialog's description; {name} is the Build Source's name, shown in bold",
  },
  "buildSources.buildAndDeploySubmit_one": {
    message: "Собрать и развернуть в {count} сервисе",
    description: "Build a specific commit and Clear build cache & build dialogs (w2/m862, Render's): the submit button, counting the selected services the build deploys to",
  },
  "buildSources.buildAndDeploySubmit_few": {
    message: "Собрать и развернуть в {count} сервисах",
    description: "Build a specific commit and Clear build cache & build dialogs (w2/m862, Render's): the submit button, counting the selected services the build deploys to",
  },
  "buildSources.buildAndDeploySubmit_many": {
    message: "Собрать и развернуть в {count} сервисах",
    description: "Build a specific commit and Clear build cache & build dialogs (w2/m862, Render's): the submit button, counting the selected services the build deploys to",
  },
  "buildSources.buildAndDeploySubmit_other": {
    message: "Собрать и развернуть в {count} сервиса",
    description: "Build a specific commit and Clear build cache & build dialogs (w2/m862, Render's): the submit button, counting the selected services the build deploys to",
  },
  "buildSources.buildCommitSubmit": {
    message: "Собрать коммит",
    description: "Build a specific commit dialog (w2/m862, Render's): the submit button when no service is selected: the commit builds and deploys nowhere",
  },
  "buildSources.buildSubmit": {
    message: "Собрать",
    description: "Clear build cache & build dialog (w2/m862, Render's): the submit button when no service is selected: the build deploys nowhere",
  },
  "buildSources.buildSubmittingBuild": {
    message: "Запуск сборки",
    description: "Build a specific commit and Clear build cache & build dialogs (w2/m862, Render's): the submit button while a build that deploys nowhere is starting",
  },
  "buildSources.commitsTitle": {
    message: "Коммиты",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): the section's heading",
  },
  "buildSources.commitsSearchPlaceholder": {
    message: "Поиск коммитов…",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): the search box's placeholder and accessible name",
  },
  "buildSources.commitsLoading": {
    message: "Загрузка коммитов",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): accessible name of the loading frame",
  },
  "buildSources.commitsLoadErrorTitle": {
    message: "Не удалось загрузить коммиты",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): title when the commits could not be read",
  },
  "buildSources.commitsLoadErrorBody": {
    message: "Что-то пошло не так. Попробуйте снова.",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): body when the read failed on the way to bex",
  },
  "buildSources.commitsProviderErrorBody": {
    message: "Не удалось получить коммиты {branch} от вашего Git-провайдера. Попробуйте снова.",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): body when the git provider gave no commits; {branch} is the source's branch",
  },
  "buildSources.commitsEmptyTitle": {
    message: "Коммиты не найдены",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): title when the branch has no commits",
  },
  "buildSources.commitsEmptyBody": {
    message: "Здесь появятся последние коммиты {branch}.",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): body when the branch has no commits; {branch} is the source's branch",
  },
  "buildSources.linkedTitle": {
    message: "Связанные сервисы",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): the section's heading",
  },
  "buildSources.linkedSearchPlaceholder": {
    message: "Поиск сервисов…",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): the search box's placeholder and accessible name; it searches the services' names and triggers",
  },
  "buildSources.linkedColService": {
    message: "Сервис",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): column heading: the service the build deployed to",
  },
  "buildSources.linkedColTrigger": {
    message: "Триггер",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): column heading: what triggered the deploy",
  },
  "buildSources.linkedColDeployed": {
    message: "Развёрнуто",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): column heading: when the deploy was triggered",
  },
  "buildSources.linkedEmptyTitle": {
    message: "Нет связанных сервисов",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): title when no service has deployed the build",
  },
  "buildSources.linkedEmptyBody": {
    message: "Здесь появятся сервисы, которые развёртывают эту сборку.",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): body when no service has deployed the build",
  },
  "buildSources.linkedTriggerManual": {
    message: "Вручную",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy a person started from the dashboard",
  },
  "buildSources.linkedTriggerAutoDeploy": {
    message: "Автодеплой",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy a new commit started (the Auto-Deploy setting's name)",
  },
  "buildSources.linkedTriggerApi": {
    message: "API",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy started through the API when its client is unknown (keep API as is)",
  },
  "buildSources.linkedTriggerDeployHook": {
    message: "Deploy Hook",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy the service's deploy hook started",
  },
  "buildSources.linkedTriggerFirstDeploy": {
    message: "Первое развёртывание",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a service's first deploy",
  },
  "buildSources.linkedTriggerRollback": {
    message: "Откат",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a rollback",
  },
  "buildSources.linkedTriggerEnvUpdated": {
    message: "Окружение обновлено",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy an environment change started",
  },
  "buildSources.linkedTriggerConfigUpdated": {
    message: "Конфигурация обновлена",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy a settings change started",
  },
  "buildSources.linkedTriggerMaintenance": {
    message: "Обслуживание",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy the platform started for maintenance",
  },
  "buildSources.linkedTriggerBlueprint": {
    message: "Blueprint",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy a Blueprint sync started",
  },
  "buildSources.linkedTriggerResumed": {
    message: "Возобновлено",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy resuming a suspended service started",
  },
  "buildSources.deployNoBuilds": {
    message: "У этого источника сборки нет сборок для деплоя.",
    description: "Build Source Services tab row menu (w35/m1082, Render's bce): tooltip when the source has no builds yet",
  },
  "buildSources.deployLatestInProgress": {
    message: "Последняя сборка ещё выполняется.",
    description: "Build Source Services tab row menu (w35/m1082, Render's xce): tooltip on Deploy latest build while the newest build is still running",
  },
  "buildSources.deployLatestUnavailable": {
    message: "Последнюю сборку нельзя развернуть. Вместо этого разверните конкретную сборку.",
    description: "Build Source Services tab row menu (w35/m1082, Render's xce): tooltip on Deploy latest build when the newest build failed or was canceled",
  },
  "buildSources.deployBuildToServiceBody": {
    message: "Развернуть конкретную сборку в {name}.",
    description: "Build Source Services tab Deploy a specific build dialog (w35/m1082, Render's xle): description naming the target service {name}",
  },
  "buildSources.deployingBuildToast": {
    message: "Деплой сборки в {name}.",
    description: "Build Source Services tab row menu (w35/m1082, Render's nue): success toast after deploying a build to {name}",
  },
  "buildSources.deployingBuildView": {
    message: "Открыть деплой",
    description: "Build Source Services tab row menu (w35/m1082, Render's nue): action button on the deployingBuildToast opening the new deploy",
  },
};

export default ruBuildSources;

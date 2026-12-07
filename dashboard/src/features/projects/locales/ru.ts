import type { TranslationEntry } from "@/i18n";

const ruProjects: Record<string, TranslationEntry> = {
  "projects.overviewTitle": {
    message: "Обзор",
    description: "Page title of the Overview page (workspace homepage)",
  },
  "projects.projectsHeading": {
    message: "Проекты",
    description: "Section heading above the Overview page's project grid",
  },
  "projects.ungroupedHeading": {
    message: "Ресурсы без проекта",
    description:
      "Section heading above the Overview page's ungrouped resource table",
  },
  "projects.allResourcesHeading": {
    message: "Все ресурсы",
    description:
      "Heading above a project page's full resource table, below the environments section",
  },
  "projects.filterTypeLabel": {
    message: "Тип ресурса",
    description: "Accessible label for project environment type filters",
  },
  "projects.filterAll": {
    message: "Все",
    description: "All project environment resource types",
  },
  "projects.filterServices": {
    message: "Сервисы",
    description: "Service resource filter",
  },
  "projects.filterDatabases": {
    message: "Базы данных",
    description: "Database resource filter",
  },
  "projects.filterKeyValues": {
    message: "Key Value",
    description: "Key-value resource filter",
  },
  "projects.filterEnvGroups": {
    message: "Группы окружения",
    description: "Environment-group resource filter",
  },
  "projects.searchLabel": {
    message: "Поиск ресурсов в окружении {environment}",
    description: "Accessible project environment resource-search label",
  },
  "projects.searchPlaceholder": {
    message: "Поиск ресурсов в окружении {environment}",
    description: "Project environment resource-search placeholder",
  },
  "projects.noMatchesTitle": {
    message: "Подходящих ресурсов нет",
    description: "Project environment filtered no-results title",
  },
  "projects.noMatchesBody": {
    message: "Попробуйте другой запрос или тип ресурса.",
    description: "Project environment filtered no-results body",
  },
  "projects.eyebrow": {
    message: "Проект",
    description: "Small uppercase label above a project page's name heading",
  },
  "projects.cardEmpty": {
    message: "Ресурсов пока нет",
    description: "Project card status line when the project has no resources",
  },
  "projects.cardHealthy": {
    message: "Все ресурсы работают",
    description: "Project card status line when every resource is healthy",
  },
  "projects.cardInProgress_one": {
    message: "{count} ресурс в процессе",
    description:
      "Project card status line when resources are provisioning or deploying without a failure (singular)",
  },
  "projects.cardInProgress_few": {
    message: "{count} ресурса в процессе",
    description:
      "Project card status line when resources are provisioning or deploying without a failure (plural)",
  },
  "projects.cardInProgress_many": {
    message: "{count} ресурсов в процессе",
    description:
      "Project card status line when resources are provisioning or deploying without a failure (plural)",
  },
  "projects.cardInProgress_other": {
    message: "{count} ресурса в процессе",
    description:
      "Project card status line when resources are provisioning or deploying without a failure (plural)",
  },
  "projects.cardUnhealthy_one": {
    message: "{count} ресурс требует внимания",
    description: "Project card status line when one resource is unhealthy",
  },
  "projects.cardUnhealthy_few": {
    message: "{count} ресурса требуют внимания",
    description:
      "Project card status line when more than one resource is unhealthy",
  },
  "projects.cardUnhealthy_many": {
    message: "{count} ресурсов требуют внимания",
    description:
      "Project card status line when more than one resource is unhealthy",
  },
  "projects.cardUnhealthy_other": {
    message: "{count} ресурса требуют внимания",
    description:
      "Project card status line when more than one resource is unhealthy",
  },
  "projects.newProjectCard": {
    message: "Создать новый проект",
    description:
      'The dashed "+ create project" tile at the end of the project grid',
  },
  "projects.errorTitle": {
    message: "Не удалось загрузить ресурсы",
    description: "Error state heading on the unified Projects page",
  },
  "projects.errorBody": {
    message:
      "Не удалось загрузить ваши ресурсы. Попробуйте ещё раз чуть позже.",
    description: "Error state body on the unified Projects page",
  },
  "projects.emptyTitle": {
    message: "Ресурсов пока нет",
    description: "Empty state heading on the unified Projects page",
  },
  "projects.emptyBody": {
    message:
      "Создайте сервис, базу данных или хранилище Key Value, чтобы начать.",
    description: "Empty state body on the unified Projects page",
  },
  "projects.emptyCreateService": {
    message: "Создать сервис",
    description: "Primary action of the empty Projects page (ADR075 D1)",
  },
  "projects.newButton": {
    message: "Создать",
    description: "Button that opens the new-resource menu",
  },
  "projects.newDatabase": {
    message: "Новая база данных",
    description: "New-resource menu item that opens the database create dialog",
  },
  "projects.newKeyValue": {
    message: "Новый Key Value",
    description: "New-resource menu item that starts the key value create form",
  },
  "projects.colServiceName": {
    message: "Имя сервиса",
    description:
      "Merged resource table primary column header (Render's ServicesTable, w3/m721)",
  },
  "projects.blueprintBadge": {
    message: "Blueprint",
    description:
      "Inline badge beside Service Name when the resource is managed by a Blueprint (w3/m721)",
  },
  "projects.blueprintManagedTooltip": {
    message: "Управляется через Blueprint",
    description:
      "Tooltip for the Blueprint badge beside a Blueprint-managed resource's name (w3/m721)",
  },
  "projects.rowActionMetrics": {
    message: "Метрики",
    description:
      "Resource row menu item linking to the resource's Metrics page (w3/m721)",
  },
  "projects.rowActionSettings": {
    message: "Настройки",
    description:
      "Resource row menu item linking to the resource's Settings page (w3/m721)",
  },
  "projects.rowActionSuspend": {
    message: "Приостановить",
    description: "Resource row menu item that suspends the resource (w3/m721)",
  },
  "projects.rowActionResume": {
    message: "Возобновить",
    description: "Resource row menu item that resumes the resource (w3/m721)",
  },
  "projects.colType": {
    message: "Тип",
    description: "Merged resource table column header",
  },
  "projects.colStatus": {
    message: "Статус",
    description: "Merged resource table column header",
  },
  "projects.colRuntime": {
    message: "Среда выполнения",
    description:
      "Authoritative runtime/product column in a Project resource table",
  },
  "projects.colRegion": {
    message: "Регион",
    description:
      "Explicit installation placement column in a Project resource table",
  },
  "projects.colUpdated": {
    message: "Обновлён",
    description:
      "Authoritative resource update-time column in a Project resource table",
  },
  "projects.colActions": {
    message: "Действия",
    description: "Merged resource table column header (screen-reader only)",
  },
  "projects.typeService": {
    message: "Сервис",
    description: "Type badge for a service row in the merged resource table",
  },
  "projects.typeDatabase": {
    message: "База данных",
    description: "Type badge for a database row in the merged resource table",
  },
  "projects.typeKeyValue": {
    message: "Key Value",
    description: "Type badge for a key value row in the merged resource table",
  },
  "projects.typeEnvGroup": {
    message: "Группа окружения",
    description: "Type badge for an environment-group row",
  },
  "projects.metadataNotApplicable": {
    message: "Неприменимо",
    description:
      "Accessible label for a status, runtime or region cell on an environment group row, which has none of them (w4/549)",
  },
  "projects.metadataUnavailable": {
    message: "Недоступно",
    description:
      "Accessible label for an unavailable runtime, region, status, or timestamp",
  },
  "projects.selectAllVisible": {
    message: "Выбрать все видимые ресурсы",
    description: "Accessible label for the Project table header checkbox",
  },
  "projects.selectResource": {
    message: "Выбрать {name}",
    description: "Accessible label for one Project resource row checkbox",
  },
  "projects.selectedCount": {
    message: "Выбрано: {count}",
    description: "Bulk action toolbar selection count",
  },
  "projects.moveSelected": {
    message: "Переместить",
    description:
      "Bulk action that moves selected resources to another Environment",
  },
  "projects.bulkResume": {
    message: "Возобновить",
    description:
      "Selection toolbar action that resumes every selected suspended resource (Render's bulk Resume, w4/m550)",
  },
  "projects.bulkSuspend": {
    message: "Приостановить",
    description:
      "Selection toolbar action that suspends every selected running resource (Render's bulk Suspend, w4/m550)",
  },
  "projects.bulkSuspendTitle": {
    message: "Приостановить сервисы",
    description: "Title of the bulk Suspend dialog",
  },
  "projects.bulkSuspendBody": {
    message:
      "Следующие сервисы будут приостановлены и сразу перестанут работать. Это можно отменить, возобновив сервисы.",
    description:
      "Body of the bulk Suspend dialog, above the list of resources it suspends",
  },
  "projects.bulkSuspendConfirm": {
    message: "Приостановить сервисы",
    description: "Confirm button of the bulk Suspend dialog",
  },
  "projects.bulkResumeTitle": {
    message: "Возобновить сервисы",
    description: "Title of the bulk Resume dialog",
  },
  "projects.bulkResumeBody": {
    message: "Следующие сервисы будут возобновлены:",
    description:
      "Body of the bulk Resume dialog, above the list of resources it resumes",
  },
  "projects.bulkResumeConfirm": {
    message: "Возобновить сервисы",
    description: "Confirm button of the bulk Resume dialog",
  },
  "projects.bulkRetry": {
    message: "Повторить",
    description:
      "Button on a bulk Suspend/Resume row whose call failed; runs that row again",
  },
  "projects.bulkRetryRow": {
    message: "Повторить для {name}",
    description:
      "Accessible label of a row's Retry button ({name} = the resource)",
  },
  "projects.bulkRowSuspending": {
    message: "Приостанавливается",
    description:
      "Screen-reader state of a bulk Suspend row whose call is in flight",
  },
  "projects.bulkRowSuspended": {
    message: "Приостановлен",
    description: "Screen-reader state of a bulk Suspend row that succeeded",
  },
  "projects.bulkRowResuming": {
    message: "Возобновляется",
    description:
      "Screen-reader state of a bulk Resume row whose call is in flight",
  },
  "projects.bulkRowResumed": {
    message: "Возобновлён",
    description: "Screen-reader state of a bulk Resume row that succeeded",
  },
  "projects.bulkRowError": {
    message: "Запрос не выполнен. Повторите попытку.",
    description:
      "Fallback reason on a bulk Suspend/Resume row whose call failed without a server reason",
  },
  "projects.newProjectButton": {
    message: "Новый проект",
    description: "Button that opens the new-project dialog",
  },
  "projects.createTitle": {
    message: "Новый проект",
    description: "New-project dialog title",
  },
  "projects.createDescription": {
    message:
      "Объединяйте сервисы, базы данных и хранилища Key Value. Каждый проект начинается с окружения.",
    description: "New-project dialog description",
  },
  "projects.fieldName": {
    message: "Название",
    description: "New-project dialog name field label",
  },
  "projects.fieldFirstEnvironment": {
    message: "Название первого окружения",
    description:
      "New-project dialog: name of the environment created with the project (w4/m264, Render parity)",
  },
  "projects.fieldNamePlaceholder": {
    message: "my-project",
    description: "New-project dialog name field placeholder",
  },
  "projects.createCancel": {
    message: "Отменить",
    description: "New-project dialog cancel button",
  },
  "projects.createSubmit": {
    message: "Создать проект",
    description: "New-project dialog submit button",
  },
  "projects.createSuccess": {
    message: "Проект «{name}» создан.",
    description: "Toast shown after a project is created",
  },
  "projects.createError": {
    message: "Не удалось создать проект «{name}».",
    description: "Toast shown when creating a project fails",
  },
  "projects.editNameButton": {
    message: "Изменить",
    description:
      "Accessible label for the project page's inline pencil-edit button, and the Settings page's Project Name \"Edit\" button",
  },
  "projects.renameFieldLabel": {
    message: "Название проекта",
    description:
      'Accessible/visible label for the project rename field, on both the overview dialog and the Settings card. Deliberately more specific than projects.fieldName\'s bare "Name": these controls are identified by value alone otherwise (w4/134)',
  },
  "projects.renameTitle": {
    message: "Переименовать проект",
    description: "Rename-project dialog title",
  },
  "projects.renameSubmit": {
    message: "Сохранить",
    description: "Rename-project dialog submit button",
  },
  "projects.renameSuccess": {
    message: "Проект переименован в «{name}».",
    description: "Toast shown after a project is renamed",
  },
  "projects.renameRefreshFailed": {
    message:
      "Проект переименован в «{name}», но эту страницу не удалось обновить. Повторите попытку или перезагрузите страницу, чтобы увидеть сохранённое название.",
    description:
      "Warning after the rename saved but re-reading the project failed; the rename must not be retried or reported as failed (w4/m186)",
  },
  "projects.renameError": {
    message: "Не удалось переименовать проект в «{name}».",
    description: "Toast shown when renaming a project fails",
  },
  "projects.settingsTitle": {
    message: "Настройки проекта",
    description: "Project settings page heading",
  },
  "projects.nameCardTitle": {
    message: "Название проекта",
    description: "Project settings page's name card title",
  },
  "projects.nameCardDescription": {
    message: "Уникальное название вашего проекта",
    description: "Project settings page's name card description",
  },
  "projects.deleteCardTitle": {
    message: "Удалить проект",
    description: "Project settings page's danger-zone card title",
  },
  "projects.deleteCardDescription": {
    message:
      "Вместе с ним удаляются его окружения и все их сервисы, базы данных, хранилища Key Value и не используемые по умолчанию группы песочниц. Его группы окружения становятся неназначенными. Это действие нельзя отменить.",
    description: "Project settings page's danger-zone card description",
  },
  "projects.deleteCardButton": {
    message: "Удалить проект",
    description:
      "Project settings page's danger-zone card button, and the delete-confirmation dialog's confirm button",
  },
  "projects.deleteConfirmTitle": {
    message: "Удалить проект «{name}»?",
    description: "Delete-project confirmation dialog title",
  },
  "projects.deleteConfirmBody": {
    message:
      "Его окружения, их конфигурация и все не используемые по умолчанию группы песочниц в них будут удалены. Его группы окружения становятся неназначенными, но не удаляются.",
    description: "Delete-project confirmation dialog body",
  },
  "projects.deleteConfirmBodyResources": {
    message:
      "Удаление этого проекта удалит все его окружения и их сервисы, базы данных и хранилища Key Value: {resources}, а также все не используемые по умолчанию группы песочниц в них. Его группы окружения станут неназначенными, но не будут удалены. Это действие нельзя отменить.",
    description:
      "Delete-project confirmation body naming every service, database and key value store it deletes, as the environment delete does (w4/m264, w6/m290, w4/542, w22/044)",
  },
  "projects.deleteSuccess": {
    message: "Проект «{name}» удалён.",
    description: "Toast shown after a project is deleted",
  },
  "projects.deleteError": {
    message: "Не удалось удалить проект «{name}».",
    description: "Toast shown when deleting a project fails",
  },
  "projects.deleteDefaultSandboxGroupRefused": {
    message:
      "Этот проект содержит группу песочниц по умолчанию. Сначала сделайте группой по умолчанию другую группу.",
    description:
      "Toast shown when bex-api refuses deleting a project one of whose environments contains the workspace's default sandbox group (default_sandbox_group_not_deletable; Render's words, w22/030)",
  },
  "projects.moveToProject": {
    message: "Переместить",
    description:
      "Row menu submenu that moves a resource into one of a project's environments, or out of its project (Render's Move, w1/m764)",
  },
  "projects.moveMenuProjects": {
    message: "Проекты",
    description:
      "Heading over the projects in a row menu's Move (Render's words, w1/m764)",
  },
  "projects.moveMenuEnvironments": {
    message: "Окружения",
    description:
      "Heading over a project's environments in a row menu's Move (Render's words, w1/m764)",
  },
  "projects.moveMenuNoEnvironments": {
    message: "Нет окружений",
    description:
      "A project with no environment to move a resource into, in a row menu's Move",
  },
  "projects.moveMenuLoading": {
    message: "Загрузка проектов…",
    description:
      "A row menu's Move while the workspace's projects and environments load",
  },
  "projects.moveMenuUnavailable": {
    message: "Не удалось загрузить проекты.",
    description:
      "A row menu's Move when the workspace's projects and environments could not be read; a Try again item follows",
  },
  "projects.editProjectName": {
    message: "Изменить название проекта",
    description:
      "Screen-reader text of the project page's name link, which opens Project Settings with the Name card editing (Render's words, w1/m682)",
  },
  "projects.addEnvironment": {
    message: "Добавить окружение",
    description:
      "The project page header's button and the card under a project's only environment that open the new-environment dialog (Render's words, w1/m682)",
  },
  "projects.environmentLimitTitle": {
    message: "Больше окружений с тарифом {plan}",
    description:
      "Title of the paywall Add environment opens at the plan's environments per project; {plan} is the plan name (Render's words, w1/m682)",
  },
  "projects.environmentLimitBody": {
    message:
      "Повысьте тариф, чтобы получить неограниченное число окружений и все возможности тарифа {plan}.",
    description:
      "Body of the environments-per-project paywall; {plan} is the plan name (Render's words, w1/m682)",
  },
  "projects.moveMenuNoProject": {
    message: "Без проекта",
    description: "Fallback workspace label in OverflowMove when the workspace name is unknown (Render's words, w2/m814)",
  },
  "projects.createNewProject": {
    message: "Создать новый проект",
    description: "Action in OverflowMove Step 1 to create a new project and move selected resource(s) into it (Render's words, w2/m814)",
  },
  "projects.createNewEnvironment": {
    message: "Создать новое окружение",
    description: "Action in OverflowMove Step 2 to create a new environment and move selected resource(s) into it (Render's words, w2/m814)",
  },
  "projects.projectLimitReached": {
    message: "Достигнут лимит проектов",
    description: "Disabled label replacing Create new project in OverflowMove when the workspace is at its plan's project cap (Render's words, w2/m814)",
  },
  "projects.projectLimitDescription": {
    message: "Ваш текущий тариф ограничен {limit} проектами. Перейдите на более высокий тариф, чтобы создать больше.",
    description: "Plan-limit guidance under Project limit reached in OverflowMove (Render's words, w2/m814)",
  },
  "projects.environmentLimitReached": {
    message: "Достигнут лимит окружений",
    description: "Disabled label replacing Create new environment in OverflowMove when the project is at its plan's environment cap (Render's words, w2/m814)",
  },
  "projects.environmentLimitDescription": {
    message: "Ваш текущий тариф ограничен {limit} окружениями. Перейдите на более высокий тариф, чтобы создать больше.",
    description: "Plan-limit guidance under Environment limit reached in OverflowMove (Render's words, w2/m814)",
  },
  "projects.moveService_one": {
    message: "Переместить сервис",
    description: "Primary confirm button in OverflowMove and protected Build Source confirmation for one resource (Render's words, w2/m814)",
  },
  "projects.moveService_few": {
    message: "Переместить {count} сервиса",
    description: "Primary confirm button in OverflowMove and protected Build Source confirmation for few resources (Render's words, w2/m814)",
  },
  "projects.moveService_many": {
    message: "Переместить {count} сервисов",
    description: "Primary confirm button in OverflowMove and protected Build Source confirmation for many resources (Render's words, w2/m814)",
  },
  "projects.moveService_other": {
    message: "Переместить {count} сервиса",
    description: "Primary confirm button in OverflowMove and protected Build Source confirmation for other counts (Render's words, w2/m814)",
  },
  "projects.buildSourceProtectedMoveTitle": {
    message: "Перемещение в защищённое окружение",
    description: "Title of confirmation dialog before moving a Build-Source-linked service into a protected environment (w2/m814)",
  },
  "projects.buildSourceProtectedMoveDescription_one": {
    message: "Следующий сервис будет перемещён в защищённое окружение {environment}.",
    description: "Description of confirmation dialog for one Build-Source-linked service entering a protected environment (Render's words, w2/m814)",
  },
  "projects.buildSourceProtectedMoveDescription_few": {
    message: "Следующие сервисы будут перемещены в защищённое окружение {environment}.",
    description: "Description of confirmation dialog for few Build-Source-linked services entering a protected environment (Render's words, w2/m814)",
  },
  "projects.buildSourceProtectedMoveDescription_many": {
    message: "Следующие сервисы будут перемещены в защищённое окружение {environment}.",
    description: "Description of confirmation dialog for many Build-Source-linked services entering a protected environment (Render's words, w2/m814)",
  },
  "projects.buildSourceProtectedMoveDescription_other": {
    message: "Следующие сервисы будут перемещены в защищённое окружение {environment}.",
    description: "Description of confirmation dialog for other counts of Build-Source-linked services entering a protected environment (Render's words, w2/m814)",
  },
  "projects.buildSourceProtectedMoveWarning_one": {
    message: "Этот сервис не может быть полностью защищён, так как использует источник сборки.",
    description: "Warning callout in confirmation dialog for one Build-Source-linked service entering a protected environment (Render's words, w2/m814)",
  },
  "projects.buildSourceProtectedMoveWarning_few": {
    message: "Эти сервисы не могут быть полностью защищены, так как используют источник сборки.",
    description: "Warning callout in confirmation dialog for few Build-Source-linked services entering a protected environment (Render's words, w2/m814)",
  },
  "projects.buildSourceProtectedMoveWarning_many": {
    message: "Эти сервисы не могут быть полностью защищены, так как используют источник сборки.",
    description: "Warning callout in confirmation dialog for many Build-Source-linked services entering a protected environment (Render's words, w2/m814)",
  },
  "projects.buildSourceProtectedMoveWarning_other": {
    message: "Эти сервисы не могут быть полностью защищены, так как используют источник сборки.",
    description: "Warning callout in confirmation dialog for other counts of Build-Source-linked services entering a protected environment (Render's words, w2/m814)",
  },
};

export default ruProjects;

import type { TranslationEntry } from "@/i18n";

const ruSandboxGroups: Record<string, TranslationEntry> = {
  "sandboxGroups.createTitle": {
    message: "Новая группа песочниц",
    description:
      "Title of the new-sandbox-group dialog and its entry in the + New menus",
  },
  "sandboxGroups.createDescription": {
    message:
      "Группа песочниц ограничивает, сколько её песочниц могут быть активны одновременно. Названия групп должны быть уникальными в вашем рабочем пространстве.",
    description: "New-sandbox-group dialog description",
  },
  "sandboxGroups.fieldName": {
    message: "Название",
    description: "New-sandbox-group dialog name field label",
  },
  "sandboxGroups.fieldNamePlaceholder": {
    message: "Уникальное название для вашей группы песочниц",
    description: "Placeholder for the new sandbox group's name",
  },
  "sandboxGroups.projectAssignmentDescription": {
    message:
      "Добавьте эту группу песочниц в проект и окружение после создания.",
    description:
      "Description for the Project/Environment selector on the New Sandbox Group page",
  },
  "sandboxGroups.fieldRegion": {
    message: "Регион",
    description:
      "Label of the region row in the created sandbox group's confirmation",
  },
  "sandboxGroups.createCancel": {
    message: "Отменить",
    description: "Cancel button of the new-sandbox-group page",
  },
  "sandboxGroups.createSubmit": {
    message: "Создать группу песочниц",
    description: "Submit button of the new-sandbox-group page",
  },
  "sandboxGroups.createError": {
    message: "Не удалось создать группу песочниц. Попробовать ещё раз?",
    description: "Error shown when creating a sandbox group fails",
  },
  "sandboxGroups.errorNameTaken": {
    message: "Название уже используется",
    description:
      "Inline error under the name field when the group name is already taken",
  },
  "sandboxGroups.errorNameInvalid": {
    message:
      "Название группы должно содержать от 1 до {max} символов, без пробелов в начале и в конце и без управляющих символов.",
    description: "Inline error under the name field when the name is refused",
  },
  "sandboxGroups.errorLimitReached_one": {
    message:
      "В этом рабочем пространстве уже максимальное число групп песочниц: {count}.",
    description:
      "Inline alert when the workspace is at its sandbox group limit (singular)",
  },
  "sandboxGroups.errorLimitReached_few": {
    message:
      "В этом рабочем пространстве уже максимальное число групп песочниц: {count}.",
    description:
      "Inline alert when the workspace is at its sandbox group limit",
  },
  "sandboxGroups.errorLimitReached_many": {
    message:
      "В этом рабочем пространстве уже максимальное число групп песочниц: {count}.",
    description:
      "Inline alert when the workspace is at its sandbox group limit",
  },
  "sandboxGroups.errorLimitReached_other": {
    message:
      "В этом рабочем пространстве уже максимальное число групп песочниц: {count}.",
    description:
      "Inline alert when the workspace is at its sandbox group limit",
  },
  "sandboxGroups.errorLimitReachedGeneric": {
    message: "Это рабочее пространство достигло лимита групп песочниц.",
    description:
      "Inline alert for the sandbox group limit when the server names no number",
  },
  "sandboxGroups.errorLimitTitle": {
    message: "Достигнут лимит групп песочниц",
    description: "Heading of the inline sandbox-group-limit alert",
  },
  "sandboxGroups.errorPaymentTitle": {
    message: "Требуется способ оплаты",
    description: "Heading of the inline payment-method-required alert",
  },
  "sandboxGroups.errorPaymentRequired": {
    message:
      "Добавьте способ оплаты в это рабочее пространство, чтобы создавать песочницы.",
    description:
      "Inline alert when creating a sandbox group requires a payment method",
  },
  "sandboxGroups.addPaymentMethodAction": {
    message: "Добавить способ оплаты",
    description: "Link button to workspace billing to add a payment method",
  },
  "sandboxGroups.previewBadge": {
    message: "Предпросмотр",
    description: "Badge labeling the decorative sandbox group preview panel",
  },
  "sandboxGroups.createdTitle": {
    message: "Группа песочниц создана",
    description: "Toast shown once a sandbox group has been created",
  },
  "sandboxGroups.createdDescription": {
    message:
      "{name} готова. Передайте её ID как sandboxGroupId при создании песочницы в этой группе.",
    description: "Dialog description once a sandbox group has been created",
  },
  "sandboxGroups.createdDone": {
    message: "Готово",
    description: "Button that closes the created-sandbox-group confirmation",
  },
  "sandboxGroups.fieldId": {
    message: "ID",
    description: "Label of the new sandbox group's ID in the confirmation",
  },
  "sandboxGroups.fieldDefault": {
    message: "Группа по умолчанию",
    description:
      "Label of the confirmation row that says whether the group is the workspace's default",
  },
  "sandboxGroups.defaultYes": {
    message: "Да",
    description: "The created group is the workspace's default sandbox group",
  },
  "sandboxGroups.defaultNo": {
    message: "Нет",
    description:
      "The created group is not the workspace's default sandbox group",
  },
  "sandboxGroups.fieldConcurrencyLimit": {
    message: "Лимит параллельных песочниц",
    description:
      "Label of the confirmation row with the most active sandboxes the group allows",
  },
  "sandboxGroups.copyId": {
    message: "Копировать ID группы песочниц",
    description: "Accessible label of the copy button next to the group's ID",
  },
  "sandboxGroups.copied": {
    message: "ID группы песочниц скопирован",
    description: "Toast after copying the sandbox group ID",
  },
  "sandboxGroups.copyError": {
    message: "Не удалось скопировать ID группы песочниц",
    description: "Toast when copying the sandbox group ID fails",
  },
  "sandboxGroups.environmentLoading": {
    message: "Загрузка окружений",
    description:
      "Accessible name of the loading placeholder shown where the new-sandbox-group dialog's Environment select will appear",
  },
  "sandboxGroups.environmentsError": {
    message:
      "Не удалось загрузить ваши окружения. Группу всё равно можно создать без окружения.",
    description:
      "Shown in the new-sandbox-group dialog when the workspace's environments could not be read; the group can still be created without one",
  },
  "sandboxGroups.errorEnvironmentGone": {
    message:
      "Это окружение больше не существует. Выберите другое или создайте группу без окружения.",
    description:
      "Inline error under the Environment select when the chosen environment was deleted before the group was created",
  },
  "sandboxGroups.pageTitle": {
    message: "Группы песочниц",
    description: "Heading for the workspace sandbox groups page",
  },
  "sandboxGroups.pageDescription": {
    message:
      "Управляйте лимитами параллельных запусков и исходящими учетными данными для каждой группы.",
    description: "Subtitle for the workspace sandbox groups page",
  },
  "sandboxGroups.resourceType": {
    message: "Группа песочниц",
    description: "Singular resource type name for a sandbox group",
  },
  "sandboxGroups.backToList": {
    message: "Назад к группам песочниц",
    description:
      "Accessible label of the back link on a sandbox group detail page",
  },
  "sandboxGroups.defaultBadge": {
    message: "По умолчанию",
    description: "Badge indicating the workspace default sandbox group",
  },
  "sandboxGroups.statusReady": {
    message: "Готово",
    description:
      "Status of a sandbox group row in a project environment's resource table; Render shows every group as Ready",
  },
  "sandboxGroups.listLoadError": {
    message: "Не удалось загрузить группы песочниц. Попробуйте снова.",
    description: "Error state when loading sandbox groups fails",
  },
  "sandboxGroups.listEmptyTitle": {
    message: "Групп песочниц пока нет",
    description: "Empty state heading when the workspace has no sandbox groups",
  },
  "sandboxGroups.listEmptyDescription": {
    message:
      "Создайте группу песочниц, чтобы задать лимиты параллельности и настроить исходящие учетные данные.",
    description: "Empty state body when the workspace has no sandbox groups",
  },
  "sandboxGroups.manageCredentialsButton": {
    message: "Учетные данные",
    description:
      "Button on each sandbox group row linking to its detail and credentials",
  },
  "sandboxGroups.detailLoadError": {
    message: "Не удалось загрузить эту группу песочниц. Попробуйте снова.",
    description: "Error state when loading a single sandbox group fails",
  },
  "sandboxGroups.credColActions": {
    message: "Действия",
    description: "Table column header for row actions",
  },
  "sandboxGroups.credPageDescription": {
    message:
      "Добавляйте учётные данные к подходящим исходящим запросам, не раскрывая секреты коду песочницы.",
    description:
      "Sentence under the Credentials page's heading (Render's Credential Brokering)",
  },
  "sandboxGroups.credRules": {
    message: "Правила",
    description: "Heading of the Credentials page's list of traffic rules",
  },
  "sandboxGroups.credManageSecrets": {
    message: "Управление секретами",
    description: "Button that opens the list of a group's credential secrets",
  },
  "sandboxGroups.credAddRule": {
    message: "Добавить правило",
    description: "Button that starts a new traffic rule",
  },
  "sandboxGroups.credAddCredential": {
    message: "Добавить учётные данные",
    description:
      "Footer button of the Credentials (secrets) dialog that starts a new traffic rule",
  },
  "sandboxGroups.credLimitReached": {
    message: "Эта группа достигла лимита учётных данных: {max}.",
    description:
      "Notice when a sandbox group has as many credentials as it may hold",
  },
  "sandboxGroups.credSaved": {
    message: "Учётные данные сохранены.",
    description: "Status after a traffic rule was saved",
  },
  "sandboxGroups.credRestored": {
    message: "Версия учётных данных восстановлена.",
    description: "Status after a credential version was restored",
  },
  "sandboxGroups.credDeleted": {
    message: "Учётные данные удалены.",
    description: "Status after a credential was deleted",
  },
  "sandboxGroups.credLoadError": {
    message: "Не удалось загрузить учётные данные.",
    description: "Error when a sandbox group's credentials could not be read",
  },
  "sandboxGroups.credEmptyTitle": {
    message: "Правил пока нет",
    description:
      "Empty state heading when a sandbox group has no traffic rules",
  },
  "sandboxGroups.credEmptyAdmin": {
    message:
      "Добавьте правило, чтобы выбрать, какие исходящие запросы получают учётные данные.",
    description: "Empty state sentence for a caller who can add rules",
  },
  "sandboxGroups.credEmptyReadOnly": {
    message:
      "Попросите администратора рабочего пространства добавить правило для этой группы песочниц.",
    description: "Empty state sentence for a caller who cannot add rules",
  },
  "sandboxGroups.credNoViewPermission": {
    message:
      "У вас нет разрешения на просмотр учётных данных этой группы песочниц.",
    description:
      "Shown in place of the rules to a caller who may not read them",
  },
  "sandboxGroups.credDisabled": {
    message: "Отключено",
    description:
      "Badge on a rule that is turned off, and its state in the Summary",
  },
  "sandboxGroups.credEnabled": {
    message: "Включено",
    description:
      "Checkbox and switch that turn a rule on, and its state in the Summary",
  },
  "sandboxGroups.credAllMethods": {
    message: "Все методы",
    description: "Badge shown when a credential matches all HTTP methods",
  },
  "sandboxGroups.credAllPaths": {
    message: "Все пути",
    description: "Badge shown when a credential matches all request paths",
  },
  "sandboxGroups.credActionsLabel": {
    message: "Действия для {id}",
    description: "Accessible label of a rule's menu",
  },
  "sandboxGroups.credMenuHistory": {
    message: "История версий",
    description: "Rule menu item that opens its version history",
  },
  "sandboxGroups.credMenuEdit": {
    message: "Изменить учётные данные",
    description: "Rule menu item that opens Edit",
  },
  "sandboxGroups.credMenuDelete": {
    message: "Удалить учётные данные",
    description:
      "Rule menu item, and the confirm button, that delete a credential",
  },
  "sandboxGroups.credSecretsTitle": {
    message: "Учётные данные",
    description: "Title of the dialog that lists a group's credential secrets",
  },
  "sandboxGroups.credSecretsDescription": {
    message: "Управляйте секретами, которые добавляются к подходящим запросам.",
    description: "Sentence under the Credentials (secrets) dialog's title",
  },
  "sandboxGroups.credSecretsEmpty": {
    message: "Учётных данных пока нет.",
    description: "Credentials (secrets) dialog with no credentials",
  },
  "sandboxGroups.credSecretsLoadError": {
    message:
      "Не удалось загрузить учётные данные. Закройте это окно и повторите попытку.",
    description: "Credentials (secrets) dialog when the list could not be read",
  },
  "sandboxGroups.credSecretHidden": {
    message: "Значение секрета скрыто",
    description:
      "Accessible name of a masked secret, and its note in the Summary",
  },
  "sandboxGroups.credDeleteTitle": {
    message: "Удалить учётные данные?",
    description: "Title of the confirmation that deletes a credential",
  },
  "sandboxGroups.credDeleteBody": {
    message:
      "Подходящие запросы больше не будут получать эти учётные данные. Сохранённые версии также будут удалены.",
    description: "Body of the confirmation that deletes a credential",
  },
  "sandboxGroups.credDeleteError": {
    message: "Не удалось удалить учётные данные. Повторите попытку.",
    description: "Fallback when deleting a credential fails",
  },
  "sandboxGroups.credNewRuleTitle": {
    message: "Новое правило трафика",
    description: "Title of the dialog that creates a traffic rule",
  },
  "sandboxGroups.credEditTitle": {
    message: "Редактировать {id}",
    description: "Dialog title when editing a sandbox group credential",
  },
  "sandboxGroups.credStepProviderHelp": {
    message: "Какой это тип учётных данных?",
    description: "First step of New Traffic Rule: choosing a provider",
  },
  "sandboxGroups.credPresetCustom": {
    message: "Другое",
    description: "The provider choice for any other API",
  },
  "sandboxGroups.credStepBasics": {
    message: "Основное",
    description: "Step and Summary section: the credential's id and secret",
  },
  "sandboxGroups.credStepBasicsHelp": {
    message: "Назовите учётные данные и добавьте значение секрета.",
    description: "Sentence under the Basics step's heading",
  },
  "sandboxGroups.credStepMatching": {
    message: "Сопоставление трафика",
    description: "Step and Summary section: which requests the rule matches",
  },
  "sandboxGroups.credStepMatchingHelp": {
    message: "Выберите запросы, которые должны получать учётные данные.",
    description: "Sentence under the Traffic Matching step's heading",
  },
  "sandboxGroups.credStepInjection": {
    message: "Подстановка учётных данных",
    description:
      "Step and Summary section: how the secret is added to a request",
  },
  "sandboxGroups.credStepInjectionHelp": {
    message:
      "Выберите значения, которые будут добавлены к подходящим запросам.",
    description: "Sentence under the Credential Injection step's heading",
  },
  "sandboxGroups.credStepReview": {
    message: "Сводка",
    description: "Last step of New Traffic Rule",
  },
  "sandboxGroups.credStepReviewHelp": {
    message: "Проверьте и создайте правило сопоставления трафика.",
    description: "Sentence under the Summary step's heading",
  },
  "sandboxGroups.credSetUpProvider": {
    message: "Настройка {provider}",
    description: "Basics step heading after choosing a provider preset",
  },
  "sandboxGroups.credSetUpCustom": {
    message: "Настройка учётных данных",
    description: "Basics step heading after choosing Custom",
  },
  "sandboxGroups.credFieldId": {
    message: "ID учетных данных",
    description: "Form label for credential ID",
  },
  "sandboxGroups.credRequired": {
    message: "Обязательно",
    description: "Error under a required field left empty",
  },
  "sandboxGroups.credIdInvalid": {
    message:
      "Используйте символы, допустимые в URL; ID не может начинаться с rnd-.",
    description: "Error under an invalid credential id",
  },
  "sandboxGroups.credReplaceSecret": {
    message: "Заменить значение секрета",
    description: "Checkbox in Edit that reveals a new secret value",
  },
  "sandboxGroups.credFieldSecret": {
    message: "Значение секрета",
    description: "Label of the write-only secret value",
  },
  "sandboxGroups.credSecretHelp": {
    message:
      "Значения доступны только для записи и не могут быть получены. Пустое значение допускается.",
    description: "Help under the secret value",
  },
  "sandboxGroups.credSecretInvalid": {
    message: "Не более 5 КиБ, без переносов строк и нулевых символов.",
    description:
      "Error under a secret value that is too long or has line breaks",
  },
  "sandboxGroups.credHostName": {
    message: "Имя хоста",
    description: "Label of the host a rule matches",
  },
  "sandboxGroups.credHostHelp": {
    message:
      "Точное публичное имя хоста без схемы, порта и подстановочных знаков.",
    description: "Help under the host name",
  },
  "sandboxGroups.credHostReadOnlyHelp": {
    message: "Для изменения домена нужно разрешение на управление секретами.",
    description:
      "Help under the read-only host name for a caller who cannot change it",
  },
  "sandboxGroups.credHostInvalid": {
    message: "Введите имя хоста без схемы, порта и подстановочных знаков.",
    description: "Error under an invalid host name",
  },
  "sandboxGroups.credAdditionalConditions": {
    message: "Дополнительные условия",
    description: "Heading over the methods and paths a rule matches",
  },
  "sandboxGroups.credMethodsLegend": {
    message: "Методы HTTP",
    description: "Legend of the HTTP method checkboxes",
  },
  "sandboxGroups.credMethodsHelp": {
    message:
      "Выберите, какие методы запросов могут использовать эти учётные данные.",
    description: "Help under the HTTP methods legend",
  },
  "sandboxGroups.credPaths": {
    message: "Пути",
    description: "Label of the paths a rule matches",
  },
  "sandboxGroups.credPathsHelp": {
    message:
      "Один точный абсолютный путь на строку. Оставьте пустым, чтобы разрешить все пути.",
    description: "Help under the paths",
  },
  "sandboxGroups.credPathsInvalid": {
    message:
      "Используйте точные пути, начинающиеся с /, без шаблонов и строк запроса.",
    description: "Error under paths that are not exact absolute paths",
  },
  "sandboxGroups.credValues": {
    message: "Значения",
    description: "Heading over the injection type, name and template",
  },
  "sandboxGroups.credInjectionType": {
    message: "Тип подстановки",
    description: "Label of the injection type select",
  },
  "sandboxGroups.credInjectionHeader": {
    message: "Заголовок",
    description: "Injection type: an HTTP header",
  },
  "sandboxGroups.credInjectionBasic": {
    message: "Basic-аутентификация",
    description: "Injection type: HTTP Basic authentication",
  },
  "sandboxGroups.credInjectionCookie": {
    message: "Куки HTTP",
    description: "Injection type option for HTTP cookie",
  },
  "sandboxGroups.credInjectionQuery": {
    message: "Параметр запроса",
    description: "Injection type: a URL query parameter",
  },
  "sandboxGroups.credHeaderName": {
    message: "Имя заголовка",
    description: "Label of the header a Header injection sets",
  },
  "sandboxGroups.credCookieName": {
    message: "Имя cookie",
    description: "Label of the cookie a Cookie injection sets",
  },
  "sandboxGroups.credQueryName": {
    message: "Имя параметра запроса",
    description: "Label of the parameter a Query parameter injection sets",
  },
  "sandboxGroups.credAdvanced": {
    message: "Дополнительно",
    description: "Collapsible section holding the value template",
  },
  "sandboxGroups.credTemplate": {
    message: "Шаблон значения",
    description: "Label of the value template in the rule dialog",
  },
  "sandboxGroups.credTemplateHelp": {
    message: "Используйте {token} для значения. Например, Bearer {token}.",
    description:
      "Help under the value template; {token} is the secret placeholder",
  },
  "sandboxGroups.credTemplateInvalid": {
    message: "Используйте {token} не более пяти раз и без других подстановок.",
    description:
      "Error under an invalid value template; {token} is the secret placeholder",
  },
  "sandboxGroups.credCurrentSecret": {
    message: "Текущее значение секрета",
    description: "Note in Edit that the stored secret stays",
  },
  "sandboxGroups.credEditBasics": {
    message: "Изменить основное",
    description: "Summary button that returns to Basics",
  },
  "sandboxGroups.credEditMatching": {
    message: "Изменить сопоставление",
    description: "Summary button that returns to Traffic Matching",
  },
  "sandboxGroups.credEditInjection": {
    message: "Изменить подстановку",
    description: "Summary button that returns to Credential Injection",
  },
  "sandboxGroups.credBack": {
    message: "Назад",
    description: "Button that returns to the previous step",
  },
  "sandboxGroups.credContinue": {
    message: "Продолжить",
    description: "Button that checks a step and opens the next",
  },
  "sandboxGroups.credCreateRule": {
    message: "Создать правило",
    description: "Button on Summary that creates the rule",
  },
  "sandboxGroups.credSave": {
    message: "Сохранить",
    description: "Button that saves an edited credential",
  },
  "sandboxGroups.credSaveError": {
    message:
      "Не удалось сохранить учётные данные. Проверьте настройки и свои разрешения и повторите попытку.",
    description: "Fallback when saving a credential fails",
  },
  "sandboxGroups.credDiscardTitle": {
    message: "Отменить несохранённые изменения?",
    description: "Title asking before a dirty credential dialog closes",
  },
  "sandboxGroups.credDiscardBody": {
    message: "Изменения этих учётных данных не сохранены.",
    description: "Body asking before a dirty credential dialog closes",
  },
  "sandboxGroups.credKeepEditing": {
    message: "Продолжить редактирование",
    description: "Button that returns to the credential dialog",
  },
  "sandboxGroups.credDiscard": {
    message: "Отменить",
    description: "Button that closes the credential dialog without saving",
  },
  "sandboxGroups.credUnsavedLabel": {
    message: "учётных данных",
    description:
      "What the page's unsaved-changes warning names while a credential dialog has changes",
  },
  "sandboxGroups.credUpdatedOn": {
    message: "Обновлено {date}",
    description:
      "Date the edited credential last changed, in Edit's side panel",
  },
  "sandboxGroups.credNoVersion": {
    message: "Нет доступной версии",
    description: "Edit's side panel when the credential has no version",
  },
  "sandboxGroups.credSettingsNav": {
    message: "Настройки учётных данных",
    description: "Accessible name of Edit's step navigation",
  },
  "sandboxGroups.credHistoryLabel": {
    message: "История {id}",
    description: "Accessible name of a credential's version history",
  },
  "sandboxGroups.credHistoryDescription": {
    message:
      "Настройки и история версий учётных данных. Значения секретов никогда не отображаются.",
    description: "Sentence under the version history's title",
  },
  "sandboxGroups.credDomain": {
    message: "Домен",
    description: "Version history row: the host a credential matches",
  },
  "sandboxGroups.credRequestRules": {
    message: "Правила запросов",
    description:
      "Version history row: the methods and paths a credential matches",
  },
  "sandboxGroups.credInjection": {
    message: "Подстановка",
    description: "Version history row: how a credential is injected",
  },
  "sandboxGroups.credHistoryTemplate": {
    message: "Шаблон",
    description: "Version history row: the credential's value template",
  },
  "sandboxGroups.credHistoryError": {
    message: "Не удалось загрузить историю версий.",
    description: "Version history when its versions could not be read",
  },
  "sandboxGroups.credVersionsHeading": {
    message: "Версии",
    description: "Heading of a credential's retained versions",
  },
  "sandboxGroups.credVersionsHelp": {
    message:
      "При восстановлении создаётся новая ревизия с настройками и значением секрета выбранной версии.",
    description: "Sentence under the Versions heading",
  },
  "sandboxGroups.credNoVersions": {
    message: "Нет сохранённых версий.",
    description: "Version history with no retained versions",
  },
  "sandboxGroups.credVersion": {
    message: "Версия {version}",
    description: "A retained version",
  },
  "sandboxGroups.credVersionCurrent": {
    message: "Версия {version} (текущая)",
    description: "The version a credential is on",
  },
  "sandboxGroups.credRestoreVersion": {
    message: "Восстановить версию {version}",
    description: "Button that restores a version",
  },
  "sandboxGroups.credFingerprint": {
    message: "Отпечаток: {fingerprint}",
    description: "A version's fingerprint",
  },
  "sandboxGroups.credRestoredFrom": {
    message: "Восстановлено из версии {version}",
    description: "The version a restored version was copied from",
  },
  "sandboxGroups.credRestoreTitle": {
    message: "Восстановить версию {version}?",
    description: "Title of the confirmation that restores a version",
  },
  "sandboxGroups.credRestoreBody": {
    message:
      "Текущие настройки и секрет {id} будут заменены. Подходящие запросы будут использовать восстановленные учётные данные.",
    description: "Body of the confirmation that restores a version",
  },
  "sandboxGroups.credRestoreConfirm": {
    message: "Восстановить версию",
    description: "Button that confirms a restore",
  },
  "sandboxGroups.credRestoreError": {
    message:
      "Не удалось восстановить эту версию. Возможно, она больше не хранится. Закройте и снова откройте историю версий, чтобы обновить её.",
    description: "Fallback when restoring a version fails",
  },
  "sandboxGroups.credErrorExists": {
    message: "В этой группе уже существуют учетные данные с ID «{id}».",
    description: "Inline error when creating a duplicate credential ID",
  },
  "sandboxGroups.credErrorBusy": {
    message:
      "В этой группе выполняется другое обновление учетных данных. Повторите попытку позже.",
    description:
      "Error when concurrent credential writes contend on the group lock",
  },
  "sandboxGroups.credErrorUnavailable": {
    message: "Хранилище учетных данных сейчас недоступно.",
    description:
      "Error when OpenBao credential storage is unconfigured or unreachable",
  },
  "sandboxGroups.credErrorVersionNotFound": {
    message: "Эта версия учетных данных больше не хранится.",
    description: "Error when restoring an evicted or unknown version",
  },
};

export default ruSandboxGroups;

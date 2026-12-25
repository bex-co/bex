const ruSandboxGroups: Record<string, string> = {
  "sandboxGroups.createTitle": "Новая группа песочниц",
  "sandboxGroups.createDescription":
    "Группа песочниц ограничивает, сколько её песочниц могут быть активны одновременно. Названия групп должны быть уникальными в вашем рабочем пространстве.",
  "sandboxGroups.fieldName": "Название",
  "sandboxGroups.fieldNamePlaceholder":
    "Уникальное название для вашей группы песочниц",
  "sandboxGroups.projectAssignmentDescription":
    "Добавьте эту группу песочниц в проект и окружение после создания.",
  "sandboxGroups.createCancel": "Отменить",
  "sandboxGroups.createSubmit": "Создать группу песочниц",
  "sandboxGroups.createError":
    "Не удалось создать группу песочниц. Попробовать ещё раз?",
  "sandboxGroups.errorNameTaken": "Название уже используется",
  "sandboxGroups.errorNameInvalid":
    "Название группы должно содержать от 1 до {max} символов, без пробелов в начале и в конце и без управляющих символов.",
  "sandboxGroups.errorLimitReached_one":
    "В этом рабочем пространстве уже максимальное число групп песочниц: {count}.",
  "sandboxGroups.errorLimitReached_few":
    "В этом рабочем пространстве уже максимальное число групп песочниц: {count}.",
  "sandboxGroups.errorLimitReached_many":
    "В этом рабочем пространстве уже максимальное число групп песочниц: {count}.",
  "sandboxGroups.errorLimitReached_other":
    "В этом рабочем пространстве уже максимальное число групп песочниц: {count}.",
  "sandboxGroups.errorLimitReachedGeneric":
    "Это рабочее пространство достигло лимита групп песочниц.",
  "sandboxGroups.errorLimitTitle": "Достигнут лимит групп песочниц",
  "sandboxGroups.errorPaymentTitle": "Требуется способ оплаты",
  "sandboxGroups.errorPaymentRequired":
    "Добавьте способ оплаты в это рабочее пространство, чтобы создавать песочницы.",
  "sandboxGroups.addPaymentMethodAction": "Добавить способ оплаты",
  "sandboxGroups.previewBadge": "Предпросмотр",
  "sandboxGroups.createdTitle": "Группа песочниц создана",
  "sandboxGroups.createdDescription":
    "{name} готова. Передайте её ID как sandboxGroupId при создании песочницы в этой группе.",
  "sandboxGroups.createdDone": "Готово",
  "sandboxGroups.fieldId": "ID",
  "sandboxGroups.fieldDefault": "Группа по умолчанию",
  "sandboxGroups.defaultYes": "Да",
  "sandboxGroups.defaultNo": "Нет",
  "sandboxGroups.fieldConcurrencyLimit": "Лимит параллельных песочниц",
  "sandboxGroups.copyId": "Копировать ID группы песочниц",
  "sandboxGroups.copied": "ID группы песочниц скопирован",
  "sandboxGroups.copyError": "Не удалось скопировать ID группы песочниц",
  "sandboxGroups.environmentLoading": "Загрузка окружений",
  "sandboxGroups.environmentsError":
    "Не удалось загрузить ваши окружения. Группу всё равно можно создать без окружения.",
  "sandboxGroups.errorEnvironmentGone":
    "Это окружение больше не существует. Выберите другое или создайте группу без окружения.",
  "sandboxGroups.pageTitle": "Группы песочниц",
  "sandboxGroups.pageDescription":
    "Управляйте лимитами параллельных запусков и исходящими учетными данными для каждой группы.",
  "sandboxGroups.resourceType": "Группа песочниц",
  "sandboxGroups.backToList": "Назад к группам песочниц",
  "sandboxGroups.defaultBadge": "По умолчанию",
  "sandboxGroups.statusReady": "Готово",
  "sandboxGroups.listLoadError":
    "Не удалось загрузить группы песочниц. Попробуйте снова.",
  "sandboxGroups.listEmptyTitle": "Групп песочниц пока нет",
  "sandboxGroups.listEmptyDescription":
    "Создайте группу песочниц, чтобы задать лимиты параллельности и настроить исходящие учетные данные.",
  "sandboxGroups.manageCredentialsButton": "Учетные данные",
  "sandboxGroups.detailLoadError":
    "Не удалось загрузить эту группу песочниц. Попробуйте снова.",
  "sandboxGroups.credColActions": "Действия",
  "sandboxGroups.credPageDescription":
    "Храните секреты в безопасности. Брокер учётных данных добавляет учётные данные к подходящим исходящим запросам из всех песочниц этой группы, так что код песочницы их никогда не видит.",
  "sandboxGroups.credRules": "Правила",
  "sandboxGroups.credAddRule": "Добавить правило",
  "sandboxGroups.credLimitReached": "Эта группа достигла лимита правил: {max}.",
  "sandboxGroups.credSaved": "Учётные данные сохранены.",
  "sandboxGroups.credRestored": "Версия учётных данных восстановлена.",
  "sandboxGroups.credDeleted": "Учётные данные удалены.",
  "sandboxGroups.credLoadError": "Не удалось загрузить учётные данные.",
  "sandboxGroups.credEmptyTitle": "Правил пока нет",
  "sandboxGroups.credEmptyAdmin":
    "Добавьте правило, чтобы выбрать, какие исходящие запросы получают учётные данные.",
  "sandboxGroups.credEmptyReadOnly":
    "Попросите администратора рабочего пространства добавить правило для этой группы песочниц.",
  "sandboxGroups.credNoViewPermission":
    "У вас нет разрешения на просмотр учётных данных этой группы песочниц.",
  "sandboxGroups.credDisabled": "Отключено",
  "sandboxGroups.credEnabled": "Включено",
  "sandboxGroups.credAllMethods": "Все методы",
  "sandboxGroups.credAllPaths": "Все пути",
  "sandboxGroups.credActionsLabel": "Действия для {id}",
  "sandboxGroups.credMenuHistory": "История версий",
  "sandboxGroups.credMenuEdit": "Изменить учётные данные",
  "sandboxGroups.credMenuDelete": "Удалить учётные данные",
  "sandboxGroups.credDeleteTitle": "Удалить учётные данные?",
  "sandboxGroups.credDeleteBody":
    "Подходящие запросы больше не будут получать эти учётные данные. Сохранённые версии также будут удалены.",
  "sandboxGroups.credDeleteError":
    "Не удалось удалить учётные данные. Повторите попытку.",
  "sandboxGroups.credNewRuleTitle": "Новое правило",
  "sandboxGroups.credStepProviderHelp": "Какой это тип учётных данных?",
  "sandboxGroups.credPresetCustom": "Другое",
  "sandboxGroups.credStepBasics": "Основное",
  "sandboxGroups.credStepBasicsHelp":
    "Назовите учётные данные и добавьте значение секрета.",
  "sandboxGroups.credStepMatching": "Сопоставление трафика",
  "sandboxGroups.credStepMatchingHelp":
    "Выберите запросы, которые должны получать учётные данные.",
  "sandboxGroups.credStepInjection": "Подстановка учётных данных",
  "sandboxGroups.credStepInjectionHelp":
    "Выберите значения, которые будут добавлены к подходящим запросам.",
  "sandboxGroups.credStepReview": "Сводка",
  "sandboxGroups.credStepReviewHelp":
    "Проверьте и создайте правило сопоставления трафика.",
  "sandboxGroups.credSetUpProvider": "Настройка {provider}",
  "sandboxGroups.credSetUpCustom": "Настройка учётных данных",
  "sandboxGroups.credSetUpKeys":
    "Откройте <a>{name}</a> и создайте ключ API. Укажите его здесь.",
  "sandboxGroups.credKeysBex": "настройки аккаунта bex",
  "sandboxGroups.credKeysOpenAI": "панель OpenAI",
  "sandboxGroups.credKeysGoogle": "Google AI Studio",
  "sandboxGroups.credKeysAnthropic": "Claude Console",
  "sandboxGroups.credKeysGithub": "настройки токенов GitHub",
  "sandboxGroups.credFieldId": "ID учетных данных",
  "sandboxGroups.credRequired": "Обязательно",
  "sandboxGroups.credIdInvalid":
    "Используйте символы, допустимые в URL; ID не может начинаться с rnd-.",
  "sandboxGroups.credReplaceSecret": "Заменить значение секрета",
  "sandboxGroups.credFieldSecret": "Значение секрета",
  "sandboxGroups.credSecretHelp":
    "Значения доступны только для записи и не могут быть получены. Пустое значение допускается.",
  "sandboxGroups.credSecretInvalid":
    "Не более 5 КиБ, без переносов строк и нулевых символов.",
  "sandboxGroups.credHostName": "Имя хоста",
  "sandboxGroups.credHostHelp":
    "Точное публичное имя хоста без схемы, порта и подстановочных знаков.",
  "sandboxGroups.credHostReadOnlyHelp":
    "Для изменения домена нужно разрешение на управление секретами.",
  "sandboxGroups.credHostInvalid":
    "Введите имя хоста без схемы, порта и подстановочных знаков.",
  "sandboxGroups.credAdditionalConditions": "Дополнительные условия",
  "sandboxGroups.credMethodsLegend": "Методы HTTP",
  "sandboxGroups.credMethodsHelp":
    "Выберите, какие методы запросов могут использовать эти учётные данные.",
  "sandboxGroups.credPaths": "Пути",
  "sandboxGroups.credPathsHelp":
    "Один путь на строку. Оставьте пустым, чтобы разрешить все пути.",
  "sandboxGroups.credPathsInvalid":
    "Используйте пути, начинающиеся с /, с подстановочными знаками для одного или нескольких сегментов пути запроса",
  "sandboxGroups.credPathExamples": "Примеры путей",
  "sandboxGroups.credPathExamplesHelp":
    "Путь может содержать подстановочные знаки, соответствующие одному или нескольким сегментам пути запроса.",
  "sandboxGroups.credPathExamplesPath": "Путь",
  "sandboxGroups.credPathExamplesDescription": "Описание",
  "sandboxGroups.credPathExampleExact":
    "Соответствует запросам точно к пути <c>/user</c>.",
  "sandboxGroups.credPathExampleOne":
    "Соответствует запросам ровно с одним сегментом между <c>/users</c> и <c>/repos</c> (например, <c>/users/example/repos</c>).",
  "sandboxGroups.credPathExampleMany":
    "Соответствует запросам с одним или несколькими сегментами между <c>/users</c> и <c>/repos</c>.",
  "sandboxGroups.credValues": "Значения",
  "sandboxGroups.credValuesHelp":
    "Используйте {token} там, где должен быть секрет, например Bearer {token}.",
  "sandboxGroups.credInjectionType": "Тип подстановки",
  "sandboxGroups.credInjectionHeader": "Заголовок",
  "sandboxGroups.credInjectionBasic": "Basic-аутентификация",
  "sandboxGroups.credInjectionCookie": "Куки HTTP",
  "sandboxGroups.credInjectionQuery": "Параметр запроса",
  "sandboxGroups.credHeaderName": "Имя заголовка",
  "sandboxGroups.credCookieName": "Имя cookie",
  "sandboxGroups.credQueryName": "Имя параметра запроса",
  "sandboxGroups.credTemplate": "Шаблон значения",
  "sandboxGroups.credTemplateInvalid":
    "Используйте {token} не более пяти раз и без других подстановок.",
  "sandboxGroups.credCurrentSecret": "Текущее значение секрета",
  "sandboxGroups.credMethods": "Методы",
  "sandboxGroups.credRequestsMatching": "Подходящие запросы",
  "sandboxGroups.credEdit": "Изменить",
  "sandboxGroups.credEditRequestsMatching": "Изменить подходящие запросы",
  "sandboxGroups.credEditAdditionalConditions":
    "Изменить дополнительные условия",
  "sandboxGroups.credEditValues": "Изменить значения",
  "sandboxGroups.credBack": "Назад",
  "sandboxGroups.credContinue": "Продолжить",
  "sandboxGroups.credCreateRule": "Создать правило",
  "sandboxGroups.credSave": "Сохранить",
  "sandboxGroups.credSaveError":
    "Не удалось сохранить учётные данные. Проверьте настройки и свои разрешения и повторите попытку.",
  "sandboxGroups.credDiscardTitle": "Отменить несохранённые изменения?",
  "sandboxGroups.credDiscardBody":
    "Изменения этих учётных данных не сохранены.",
  "sandboxGroups.credKeepEditing": "Продолжить редактирование",
  "sandboxGroups.credDiscard": "Отменить",
  "sandboxGroups.credUnsavedLabel": "учётных данных",
  "sandboxGroups.credUpdatedOn": "Обновлено {date}",
  "sandboxGroups.credNoVersion": "Нет доступной версии",
  "sandboxGroups.credSettingsNav": "Настройки учётных данных",
  "sandboxGroups.credHistoryLabel": "История {id}",
  "sandboxGroups.credHistoryDescription":
    "Настройки и история версий учётных данных. Значения секретов никогда не отображаются.",
  "sandboxGroups.credInjection": "Подстановка",
  "sandboxGroups.credHistoryError": "Не удалось загрузить историю версий.",
  "sandboxGroups.credVersionsHeading": "Версии",
  "sandboxGroups.credVersionsHelp":
    "При восстановлении создаётся новая ревизия с настройками и значением секрета выбранной версии.",
  "sandboxGroups.credNoVersions": "Нет сохранённых версий.",
  "sandboxGroups.credVersion": "Версия {version}",
  "sandboxGroups.credVersionCurrent": "Версия {version} (текущая)",
  "sandboxGroups.credRestoreVersion": "Восстановить версию {version}",
  "sandboxGroups.credFingerprint": "Отпечаток: {fingerprint}",
  "sandboxGroups.credRestoredFrom": "Восстановлено из версии {version}",
  "sandboxGroups.credRestoreTitle": "Восстановить версию {version}?",
  "sandboxGroups.credRestoreBody":
    "Текущие настройки и секрет {id} будут заменены. Подходящие запросы будут использовать восстановленные учётные данные.",
  "sandboxGroups.credRestoreConfirm": "Восстановить версию",
  "sandboxGroups.credRestoreError":
    "Не удалось восстановить эту версию. Возможно, она больше не хранится. Закройте и снова откройте историю версий, чтобы обновить её.",
  "sandboxGroups.credErrorExists":
    "В этой группе уже существуют учетные данные с ID «{id}».",
  "sandboxGroups.credErrorBusy":
    "В этой группе выполняется другое обновление учетных данных. Повторите попытку позже.",
  "sandboxGroups.credErrorUnavailable":
    "Хранилище учетных данных сейчас недоступно.",
  "sandboxGroups.credErrorVersionNotFound":
    "Эта версия учетных данных больше не хранится.",
};

export default ruSandboxGroups;

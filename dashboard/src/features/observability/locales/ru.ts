const ruObservability: Record<string, string> = {
  "observability.pageTitle": "Наблюдаемость",
  "observability.title": "Потоки логов",
  "observability.description":
    "Пересылайте логи ваших сервисов bex стороннему провайдеру логов. Эти настройки действуют для всех сервисов.",
  "observability.learnMore": "Подробнее.",
  "observability.defaultLabel": "Назначение по умолчанию",
  "observability.defaultHelp":
    "Сервисы рабочего пространства по умолчанию пересылают логи в это назначение. Для отдельного сервиса его можно переопределить.",
  "observability.setDefault": "Задать по умолчанию",
  "observability.manage": "Управление потоком логов",
  "observability.edit": "Изменить поток логов",
  "observability.delete": "Удалить поток логов",
  "observability.adminOnly": "Требуются права администратора",
  "observability.overridesLabel": "Переопределения",
  "observability.overridesHelp":
    "Для этих сервисов настроены переопределения потока логов.",
  "observability.searchOverrides": "Поиск переопределений",
  "observability.colService": "Сервис",
  "observability.colEndpoint": "Конечная точка логов",
  "observability.excluded": "Исключён",
  "observability.resetToDefault": "Сбросить к значению по умолчанию",
  "observability.tokenNone": "Нет",
  "observability.fieldTokenShort": "Токен",
  "observability.errorTitle": "Не удалось загрузить потоки логов",
  "observability.errorBody": "Повторите попытку чуть позже.",
  "observability.forbiddenTitle": "Нет доступа к потокам логов",
  "observability.forbiddenBody":
    "Попросите доступ у администратора рабочего пространства.",
  "observability.deleteTitle": "Удалить поток логов",
  "observability.deleteBody":
    "Сервисы перестанут пересылать логи в {endpoint}, если сервис не переопределил значение по умолчанию. Это действие нельзя отменить.",
  "observability.deleteConfirm": "Удалить поток логов",
  "observability.resetTitle": "Сбросить к потоку логов по умолчанию",
  "observability.resetBody":
    "{name} будет пересылать логи в назначение рабочего пространства по умолчанию: {endpoint}.",
  "observability.resetBodyNoDefault":
    "{name} не будет пересылать логи: у рабочего пространства нет назначения по умолчанию.",
  "observability.resetBodyPostgres":
    "{name} будет пересылать логи в назначение своей базы Postgres: {endpoint}.",
  "observability.resetBodyPostgresDrop":
    "{name} не будет пересылать логи: его база Postgres их не пересылает.",
  "observability.resetConfirm": "Подтвердить и сбросить",
  "observability.addTitle": "Добавить поток логов",
  "observability.editTitle": "Изменить поток логов",
  "observability.dialogDescription":
    "Конечные точки syslog (HOST:PORT) получают строки RFC 5424 по TCP с шифрованием TLS. Конечные точки HTTPS Datadog и Loggly получают JSON по HTTPS.",
  "observability.fieldEndpoint": "Конечная точка логов",
  "observability.fieldEndpointPlaceholder":
    "например, logs.papertrailapp.com:34302",
  "observability.endpointInvalid":
    "Значение должно быть в формате host:port (например, logs.papertrailapp.com:34302) или полным URL http(s)://",
  "observability.fieldToken": "Токен (необязательно)",
  "observability.fieldTokenPlaceholder": "например, tok_123",
  "observability.fieldTokenStoredPlaceholder": "•••••• (сохранён)",
  "observability.fieldTokenHelp":
    "Если задать токен, bex отправляет его с каждой строкой лога.",
  "observability.fieldTokenKeep":
    "Токен сохранён. Оставьте поле пустым, чтобы сохранить его.",
  "observability.fieldTokenWillDrop":
    "При смене конечной точки сохранённый токен удаляется. Введите токен, чтобы продолжить его отправку.",
  "observability.docsLink": "Подробнее о токенах — в нашей документации.",
  "observability.cancel": "Отмена",
  "observability.saveChanges": "Сохранить изменения",
  "observability.addStream": "Добавить поток логов",
  "observability.overrideTitle": "Переопределить поток логов по умолчанию",
  "observability.overrideDescription":
    "Выберите сервис, затем назначение его логов.",
  "observability.overrideDescriptionFor":
    "Выберите, куда отправлять логи {name}.",
  "observability.fieldService": "Сервис",
  "observability.fieldServicePlaceholder": "Выберите сервис",
  "observability.overrideChoice":
    "Отправлять в новый поток логов или отбрасывать логи этого сервиса",
  "observability.choiceSend": "Пересылать в другое назначение",
  "observability.choiceSendHint":
    "Пересылает логи сервиса в указанный поток, переопределяя назначение рабочего пространства по умолчанию (если оно задано).",
  "observability.choiceDrop": "Не пересылать логи этого сервиса",
  "observability.choiceDropHint":
    "Не пересылает логи сервиса ни в один поток, переопределяя назначение рабочего пространства по умолчанию (если оно задано).",
  "observability.planScale": "Scale",
  "observability.planPro": "Pro",
  "observability.saveOverride": "Сохранить переопределение",
  "observability.defaultSaved": "Поток логов сохранён",
  "observability.defaultSaveError": "Не удалось сохранить поток логов",
  "observability.defaultDeleted": "Поток логов удалён",
  "observability.defaultDeleteError": "Не удалось удалить поток логов",
  "observability.overrideSaved": "Переопределение сохранено",
  "observability.overrideSaveError": "Не удалось сохранить переопределение",
  "observability.overrideReset":
    "Сброшено к значению рабочего пространства по умолчанию",
  "observability.overrideResetError": "Не удалось сбросить переопределение",
  "observability.serviceTitle": "Лог-стрим",
  "observability.serviceDescription":
    "Пересылайте логи сервисов bex стороннему провайдеру логов.",
  "observability.serviceDestinationLabel": "Назначение",
  "observability.serviceDestinationHelp":
    "Используйте лог-стрим рабочего пространства по умолчанию или переопределите его для этого сервиса.",
  "observability.serviceEndpointLabel": "Эндпоинт логов",
  "observability.serviceNoneExclude": "Нет — исключить логи",
  "observability.serviceOverrides":
    "Переопределяет значение рабочего пространства по умолчанию",
  "observability.serviceSetByDefault":
    "Задано значением рабочего пространства по умолчанию",
  "observability.serviceSetByPostgres": "Задано потоком логов Postgres",
  "observability.serviceUsingDefault":
    "Используется значение рабочего пространства по умолчанию",
  "observability.serviceMenu": "Переопределить лог-стрим сервиса",
  "observability.serviceOverride": "Переопределить",
  "observability.metricsTitle": "Поток метрик",
  "observability.metricsDescription":
    "Отправляйте метрики сервисов в формате OpenTelemetry своему провайдеру наблюдаемости.",
  "observability.metricsDestinationLabel": "Назначение",
  "observability.metricsDestinationHelp":
    "Сервисы рабочего пространства будут отправлять метрики в это назначение.",
  "observability.metricsAdd": "Добавить назначение",
  "observability.metricsManage": "Управление назначением метрик",
  "observability.metricsEdit": "Изменить назначение",
  "observability.metricsDelete": "Удалить назначение",
  "observability.metricsEndpoint": "Эндпоинт",
  "observability.metricsNeedPro":
    "На тарифе Professional метрики сервисов можно отправлять провайдеру наблюдаемости.",
  "observability.metricsUpgrade": "Повысить тариф",
  "observability.metricsAddTitle": "Добавить поток метрик",
  "observability.metricsEditTitle": "Изменить поток метрик {provider}",
  "observability.metricsDialogDescription":
    "bex отправляет метрики OpenTelemetry ваших сервисов в это назначение в течение нескольких минут.",
  "observability.metricsProvider": "Провайдер наблюдаемости",
  "observability.metricsProviderPlaceholder": "Выберите провайдера",
  "observability.metricsSelect": "Выберите: {field}",
  "observability.metricsRequired": "Обязательное поле",
  "observability.metricsUrlInvalid": "Некорректный URL",
  "observability.metricsTokenStoredPlaceholder":
    "Оставьте пустым, чтобы сохранить текущий токен",
  "observability.metricsTokenKeep":
    "Токен сохранён. Оставьте поле пустым, чтобы сохранить его.",
  "observability.metricsAddConfirm": "Добавить назначение",
  "observability.metricsDeleteTitle": "Удалить поток метрик",
  "observability.metricsDeleteBody":
    "Сервисы перестанут отправлять метрики в {provider}. Это нельзя отменить.",
  "observability.metricsDeleteConfirm": "Удалить поток метрик",
  "observability.metricsAdded":
    "Поток метрик добавлен. Провайдер начнёт получать метрики в течение нескольких минут.",
  "observability.metricsUpdated":
    "Поток метрик обновлён. Изменения вступят в силу в течение нескольких минут.",
  "observability.metricsRemoved":
    "Поток метрик удалён. Изменения вступят в силу в течение нескольких минут.",
  "observability.metricsSaveError": "Не удалось сохранить поток метрик.",
  "observability.metricsDeleteError": "Не удалось удалить поток метрик.",
};

export default ruObservability;

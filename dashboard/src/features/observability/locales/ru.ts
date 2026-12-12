import type { TranslationEntry } from "@/i18n";

const ruObservability: Record<string, TranslationEntry> = {
  "observability.pageTitle": {
    message: "Наблюдаемость",
    description: "Integrations > Observability page title and sidebar label",
  },
  "observability.title": {
    message: "Потоки логов",
    description: "Log Streams section card title",
  },
  "observability.description": {
    message:
      "Пересылайте логи ваших сервисов bex стороннему провайдеру логов. Эти настройки действуют для всех сервисов.",
    description: "Log Streams card description",
  },
  "observability.learnMore": {
    message: "Подробнее.",
    description: "Link text after the Log Streams description",
  },
  "observability.defaultLabel": {
    message: "Назначение по умолчанию",
    description: "Row label of the workspace's default log destination",
  },
  "observability.defaultHelp": {
    message:
      "Сервисы рабочего пространства по умолчанию пересылают логи в это назначение. Для отдельного сервиса его можно переопределить.",
    description: "Help under the default destination label",
  },
  "observability.setDefault": {
    message: "Задать по умолчанию",
    description: "Button that sets the default log destination",
  },
  "observability.manage": {
    message: "Управление потоком логов",
    description: "aria-label of the default destination's overflow menu",
  },
  "observability.edit": {
    message: "Изменить поток логов",
    description: "Overflow menu item that edits the default log stream",
  },
  "observability.delete": {
    message: "Удалить поток логов",
    description: "Overflow menu item that deletes the default log stream",
  },
  "observability.adminOnly": {
    message: "Требуются права администратора",
    description: "Tooltip on a log stream control a non-admin cannot use",
  },
  "observability.overridesLabel": {
    message: "Переопределения",
    description: "Row label of the per-service overrides",
  },
  "observability.overridesHelp": {
    message: "Для этих сервисов настроены переопределения потока логов.",
    description: "Help under the Overrides label",
  },
  "observability.overridesEmpty": {
    message: "Ни один сервис не переопределяет значение по умолчанию.",
    description: "Shown when no service overrides the default",
  },
  "observability.overridesNeedPro": {
    message:
      "Для переопределения потока логов сервиса нужно рабочее пространство Pro или выше.",
    description:
      "Shown to a Hobby workspace in place of the Add override button",
  },
  "observability.addOverride": {
    message: "Добавить переопределение",
    description: "Button that adds a per-service log stream override",
  },
  "observability.searchOverrides": {
    message: "Поиск переопределений",
    description: "Placeholder and label of the overrides search field",
  },
  "observability.colService": {
    message: "Сервис",
    description: "Overrides table column header",
  },
  "observability.colEndpoint": {
    message: "Конечная точка логов",
    description: "Overrides table column header and default card label",
  },
  "observability.colActions": {
    message: "Действия",
    description: "Screen-reader header of the overrides table's actions column",
  },
  "observability.excluded": {
    message: "Исключён",
    description: "Badge on an override that forwards none of a service's logs",
  },
  "observability.rowActions": {
    message: "Действия для {name}",
    description:
      "aria-label of an override row's overflow menu; {name} is the service",
  },
  "observability.editOverride": {
    message: "Изменить переопределение",
    description: "Overflow menu item that edits an override",
  },
  "observability.resetToDefault": {
    message: "Сбросить к значению по умолчанию",
    description: "Overflow menu item that removes an override",
  },
  "observability.tokenNone": {
    message: "Нет",
    description: "Default card's token line when none is stored",
  },
  "observability.fieldTokenShort": {
    message: "Токен",
    description: "Default card's token label",
  },
  "observability.errorTitle": {
    message: "Не удалось загрузить потоки логов",
    description: "Log Streams load failure title",
  },
  "observability.errorBody": {
    message: "Повторите попытку чуть позже.",
    description: "Log Streams load failure body",
  },
  "observability.forbiddenTitle": {
    message: "Нет доступа к потокам логов",
    description: "Log Streams forbidden title",
  },
  "observability.forbiddenBody": {
    message: "Попросите доступ у администратора рабочего пространства.",
    description: "Log Streams forbidden body",
  },
  "observability.deleteTitle": {
    message: "Удалить поток логов",
    description: "Delete default log stream dialog title",
  },
  "observability.deleteBody": {
    message:
      "Сервисы перестанут пересылать логи в {endpoint}, если сервис не переопределил значение по умолчанию. Это действие нельзя отменить.",
    description:
      "Delete default log stream dialog body; {endpoint} is the destination",
  },
  "observability.deleteConfirm": {
    message: "Удалить поток логов",
    description: "Delete default log stream confirm button",
  },
  "observability.resetTitle": {
    message: "Сбросить к потоку логов по умолчанию",
    description: "Reset override dialog title",
  },
  "observability.resetBody": {
    message:
      "{name} будет пересылать логи в назначение рабочего пространства по умолчанию: {endpoint}.",
    description:
      "Reset override dialog body; {name} is the service, {endpoint} the default destination",
  },
  "observability.resetBodyNoDefault": {
    message:
      "{name} не будет пересылать логи: у рабочего пространства нет назначения по умолчанию.",
    description:
      "Reset override dialog body when the workspace has no default; {name} is the service",
  },
  "observability.resetConfirm": {
    message: "Подтвердить и сбросить",
    description: "Reset override confirm button",
  },
  "observability.addTitle": {
    message: "Добавить поток логов",
    description: "Add Log Stream dialog title",
  },
  "observability.editTitle": {
    message: "Изменить поток логов",
    description: "Edit Log Stream dialog title",
  },
  "observability.dialogDescription": {
    message:
      "Конечные точки syslog (HOST:PORT) получают строки RFC 5424 по TCP с шифрованием TLS. Конечные точки HTTPS Datadog и Loggly получают JSON по HTTPS.",
    description: "Add Log Stream dialog description",
  },
  "observability.fieldEndpoint": {
    message: "Конечная точка логов",
    description: "Log endpoint field label",
  },
  "observability.fieldEndpointPlaceholder": {
    message: "например, logs.papertrailapp.com:34302",
    description: "Log endpoint field placeholder (Render's example)",
  },
  "observability.endpointInvalid": {
    message:
      "Значение должно быть в формате host:port (например, logs.papertrailapp.com:34302) или полным URL http(s)://",
    description: "Error under a malformed log endpoint (Render's wording)",
  },
  "observability.fieldToken": {
    message: "Токен (необязательно)",
    description: "Optional token field label",
  },
  "observability.fieldTokenPlaceholder": {
    message: "например, tok_123",
    description: "Token field placeholder",
  },
  "observability.fieldTokenStoredPlaceholder": {
    message: "•••••• (сохранён)",
    description: "Token field placeholder when one is stored",
  },
  "observability.fieldTokenHelp": {
    message: "Если задать токен, bex отправляет его с каждой строкой лога.",
    description: "Help under the token field",
  },
  "observability.fieldTokenKeep": {
    message: "Токен сохранён. Оставьте поле пустым, чтобы сохранить его.",
    description: "Help under the token field of a stream that has a token",
  },
  "observability.fieldTokenWillDrop": {
    message:
      "При смене конечной точки сохранённый токен удаляется. Введите токен, чтобы продолжить его отправку.",
    description: "Help when the endpoint changed and no new token was typed",
  },
  "observability.docsLink": {
    message: "Подробнее о токенах — в нашей документации.",
    description: "Link to the log streams docs",
  },
  "observability.cancel": {
    message: "Отмена",
    description: "Cancel button of the log stream dialogs",
  },
  "observability.saveChanges": {
    message: "Сохранить изменения",
    description: "Save button of the Edit Log Stream dialog",
  },
  "observability.addStream": {
    message: "Добавить поток логов",
    description: "Submit button of the Add Log Stream dialog",
  },
  "observability.overrideTitle": {
    message: "Переопределить поток логов по умолчанию",
    description: "Override dialog title",
  },
  "observability.overrideDescription": {
    message: "Выберите сервис, затем назначение его логов.",
    description: "Override dialog description",
  },
  "observability.overrideDescriptionFor": {
    message: "Выберите, куда отправлять логи {name}.",
    description:
      "Override dialog description for a known service; {name} is the service",
  },
  "observability.fieldService": {
    message: "Сервис",
    description: "Service picker label of the override dialog",
  },
  "observability.fieldServicePlaceholder": {
    message: "Выберите сервис",
    description: "Service picker placeholder",
  },
  "observability.overrideChoice": {
    message:
      "Отправлять в новый поток логов или отбрасывать логи этого сервиса",
    description: "Legend of the override dialog's choice",
  },
  "observability.choiceSend": {
    message: "Пересылать в другое назначение",
    description: "Override choice that redirects a service's logs",
  },
  "observability.choiceSendHint": {
    message:
      "Пересылает логи сервиса в указанный поток, переопределяя назначение рабочего пространства по умолчанию (если оно задано).",
    description: "Hint of the redirect choice",
  },
  "observability.choiceDrop": {
    message: "Не пересылать логи этого сервиса",
    description: "Override choice that drops a service's logs",
  },
  "observability.choiceDropHint": {
    message:
      "Не пересылает логи сервиса ни в один поток, переопределяя назначение рабочего пространства по умолчанию (если оно задано).",
    description: "Hint of the drop choice",
  },
  "observability.planScale": {
    message: "Scale",
    description: "Plan badge on the redirect choice",
  },
  "observability.planPro": {
    message: "Pro",
    description: "Plan badge on the drop choice",
  },
  "observability.saveOverride": {
    message: "Сохранить переопределение",
    description: "Save button of the override dialog",
  },
  "observability.defaultSaved": {
    message: "Поток логов сохранён",
    description: "Toast after the default log stream is saved",
  },
  "observability.defaultSaveError": {
    message: "Не удалось сохранить поток логов",
    description: "Fallback error when saving the default log stream fails",
  },
  "observability.defaultDeleted": {
    message: "Поток логов удалён",
    description: "Toast after the default log stream is deleted",
  },
  "observability.defaultDeleteError": {
    message: "Не удалось удалить поток логов",
    description: "Fallback error when deleting the default log stream fails",
  },
  "observability.overrideSaved": {
    message: "Переопределение сохранено",
    description: "Toast after an override is saved",
  },
  "observability.overrideSaveError": {
    message: "Не удалось сохранить переопределение",
    description: "Fallback error when saving an override fails",
  },
  "observability.overrideReset": {
    message: "Сброшено к значению рабочего пространства по умолчанию",
    description: "Toast after an override is reset",
  },
  "observability.overrideResetError": {
    message: "Не удалось сбросить переопределение",
    description: "Fallback error when resetting an override fails",
  },
  "observability.serviceTitle": {
    message: "Лог-стрим",
    description:
      "Service Settings section title (Log Stream) and its navigation entry",
  },
  "observability.serviceDescription": {
    message: "Пересылайте логи сервисов bex стороннему провайдеру логов.",
    description: "Service Settings Log Stream card description",
  },
  "observability.serviceDestinationLabel": {
    message: "Назначение",
    description: "Row label of the service's log destination",
  },
  "observability.serviceDestinationHelp": {
    message:
      "Используйте лог-стрим рабочего пространства по умолчанию или переопределите его для этого сервиса.",
    description: "Help under the service's log destination label",
  },
  "observability.serviceEndpointLabel": {
    message: "Эндпоинт логов",
    description: "Label of the endpoint on the service's log stream card",
  },
  "observability.serviceNoneExclude": {
    message: "Нет — исключить логи",
    description: "Endpoint line of a service whose override forwards no logs",
  },
  "observability.serviceOverrides": {
    message: "Переопределяет значение рабочего пространства по умолчанию",
    description:
      "Link under the card when the service overrides the workspace default",
  },
  "observability.serviceSetByDefault": {
    message: "Задано значением рабочего пространства по умолчанию",
    description:
      "Link under the card when the workspace default sets the destination",
  },
  "observability.serviceUsingDefault": {
    message: "Используется значение рабочего пространства по умолчанию",
    description:
      "Link under the card when the service uses the workspace default and none is set",
  },
  "observability.serviceMenu": {
    message: "Переопределить лог-стрим сервиса",
    description:
      "aria-label of the service log stream card's menu (Override service log stream)",
  },
  "observability.serviceOverride": {
    message: "Переопределить",
    description: "Menu item that overrides the service's log stream",
  },
  "observability.metricsTitle": {
    message: "Поток метрик",
    description: "Metrics Stream section card title",
  },
  "observability.metricsDescription": {
    message:
      "Отправляйте метрики сервисов в формате OpenTelemetry своему провайдеру наблюдаемости.",
    description: "Metrics Stream card description",
  },
  "observability.metricsDestinationLabel": {
    message: "Назначение",
    description: "Row label of the metrics stream destination",
  },
  "observability.metricsDestinationHelp": {
    message:
      "Сервисы рабочего пространства будут отправлять метрики в это назначение.",
    description: "Help under the metrics stream destination label",
  },
  "observability.metricsAdd": {
    message: "Добавить назначение",
    description: "Button that adds the metrics stream destination",
  },
  "observability.metricsManage": {
    message: "Управление назначением метрик",
    description: "aria-label of the metrics destination card's menu",
  },
  "observability.metricsEdit": {
    message: "Изменить назначение",
    description: "Menu item that edits the metrics stream",
  },
  "observability.metricsDelete": {
    message: "Удалить назначение",
    description: "Menu item that deletes the metrics stream",
  },
  "observability.metricsEndpoint": {
    message: "Эндпоинт",
    description: "Metrics destination card's endpoint label",
  },
  "observability.metricsNeedPro": {
    message:
      "На тарифе Professional метрики сервисов можно отправлять провайдеру наблюдаемости.",
    description: "Notice on a Hobby workspace's Metrics Stream section",
  },
  "observability.metricsUpgrade": {
    message: "Повысить тариф",
    description: "Link to billing after the Metrics Stream plan notice",
  },
  "observability.metricsAddTitle": {
    message: "Добавить поток метрик",
    description: "Add metrics stream dialog title",
  },
  "observability.metricsEditTitle": {
    message: "Изменить поток метрик {provider}",
    description:
      "Edit metrics stream dialog title; {provider} is the provider's name",
  },
  "observability.metricsDialogDescription": {
    message:
      "bex отправляет метрики OpenTelemetry ваших сервисов в это назначение в течение нескольких минут.",
    description: "Add and edit metrics stream dialog description",
  },
  "observability.metricsProvider": {
    message: "Провайдер наблюдаемости",
    description: "Label of the provider dropdown",
  },
  "observability.metricsProviderPlaceholder": {
    message: "Выберите провайдера",
    description: "Placeholder of the provider dropdown",
  },
  "observability.metricsSelect": {
    message: "Выберите: {field}",
    description:
      "Placeholder of a provider's dropdown field; {field} is the field's label",
  },
  "observability.metricsRequired": {
    message: "Обязательное поле",
    description: "Error under an empty metrics stream field",
  },
  "observability.metricsUrlInvalid": {
    message: "Некорректный URL",
    description: "Error under a metrics stream URL that is not a URL",
  },
  "observability.metricsTokenStoredPlaceholder": {
    message: "Оставьте пустым, чтобы сохранить текущий токен",
    description: "Token placeholder when editing a metrics stream",
  },
  "observability.metricsTokenKeep": {
    message: "Токен сохранён. Оставьте поле пустым, чтобы сохранить его.",
    description: "Help in the edit dialog's token field",
  },
  "observability.metricsAddConfirm": {
    message: "Добавить назначение",
    description: "Add metrics stream dialog confirm button",
  },
  "observability.metricsDeleteTitle": {
    message: "Удалить поток метрик",
    description: "Delete metrics stream dialog title",
  },
  "observability.metricsDeleteBody": {
    message:
      "Сервисы перестанут отправлять метрики в {provider}. Это нельзя отменить.",
    description:
      "Delete metrics stream dialog body; {provider} is the provider's name",
  },
  "observability.metricsDeleteConfirm": {
    message: "Удалить поток метрик",
    description: "Delete metrics stream confirm button",
  },
  "observability.metricsAdded": {
    message:
      "Поток метрик добавлен. Провайдер начнёт получать метрики в течение нескольких минут.",
    description: "Toast after the metrics stream is added",
  },
  "observability.metricsUpdated": {
    message:
      "Поток метрик обновлён. Изменения вступят в силу в течение нескольких минут.",
    description: "Toast after the metrics stream is edited",
  },
  "observability.metricsRemoved": {
    message:
      "Поток метрик удалён. Изменения вступят в силу в течение нескольких минут.",
    description: "Toast after the metrics stream is deleted",
  },
  "observability.metricsSaveError": {
    message: "Не удалось сохранить поток метрик.",
    description: "Fallback error when saving the metrics stream fails",
  },
  "observability.metricsDeleteError": {
    message: "Не удалось удалить поток метрик.",
    description: "Fallback error when deleting the metrics stream fails",
  },
};

export default ruObservability;

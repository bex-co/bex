const ruNotifications: Record<string, string> = {
  "notifications.pageDescription":
    "Выберите, о каких событиях и где получать уведомления: по электронной почте, в мобильном приложении bex или в этом браузере.",
  "notifications.emailTitle": "Электронная почта",
  "notifications.sectionNavigation": "Разделы уведомлений",
  "notifications.title": "Уведомления",
  "notifications.description":
    "Получайте письма, когда деплой одного из ваших сервисов завершается ошибкой, а также когда что-то ломается во время работы. Это ваши личные настройки — каждый участник рабочего пространства задаёт их независимо.",
  "notifications.deployFailed": "Сбои",
  "notifications.deployFailedHint":
    "Присылать письмо, когда деплой завершается ошибкой, сервис становится неработоспособным, запуск Cron Job завершается ошибкой, не удаётся загрузить образ или не удаётся синхронизировать Blueprint.",
  "notifications.errorTitle": "Не удалось загрузить настройки уведомлений",
  "notifications.errorBody": "Что-то пошло не так. Попробуйте ещё раз.",
  "notifications.updateError": "Не удалось сохранить ваши настройки",
  "notifications.pushTitle": "Мобильные push-уведомления",
  "notifications.bexExtension": "расширение bex",
  "notifications.pushDescription":
    "Управляйте мобильными оповещениями bex, их срочностью, часами доставки и исключениями для отдельных сервисов. Настройки почты выше не меняются.",
  "notifications.pushEnabled": "Включить мобильные push-уведомления",
  "notifications.pushEnabledHint":
    "Отправлять оповещения на ваши зарегистрированные мобильные устройства bex.",
  "notifications.pushUnavailable":
    "На этом сервере bex не настроена доставка push-уведомлений",
  "notifications.pushUnavailableHint":
    "Вы можете подготовить и сохранить политику уже сейчас, но зарегистрированные устройства не смогут получать уведомления, пока оператор не настроит push-провайдера.",
  "notifications.webPushTitle": "Уведомления в браузере",
  "notifications.webPushDescription":
    "Получайте те же оповещения в этом браузере. Фильтры событий и тихие часы — те, что вы задали в разделе «Мобильные push-уведомления»; отдельной политики нет.",
  "notifications.webPushUnsupported": "Этот браузер не поддерживает web push.",
  "notifications.webPushUnconfigured":
    "На этом сервере bex не включены push-уведомления в браузере.",
  "notifications.webPushDenied":
    "Уведомления для этого сайта заблокированы. Разрешите их в настройках браузера и повторите попытку.",
  "notifications.webPushError":
    "Не удалось обновить уведомления в браузере. Попробуйте ещё раз.",
  "notifications.webPushResumeRefused":
    "Уведомления в браузере не включились снова при входе.",
  "notifications.webPushOn":
    "Этот браузер получает оповещения этого рабочего пространства.",
  "notifications.webPushOff":
    "Этот браузер не получает оповещения этого рабочего пространства.",
  "notifications.webPushEnable": "Включить в этом браузере",
  "notifications.webPushDisable": "Отключить в этом браузере",
  "notifications.pushEvents": "Фильтры событий",
  "notifications.pushEventsHint":
    "Push-уведомление могут вызвать только выбранные типы событий с срочностью не ниже минимальной.",
  "notifications.pushEventNotSentYet":
    "Пока не отправляется: сейчас ничто не отправляет это событие.",
  "notifications.pushEventNotSentYetShort": "Пока не отправляется",
  "notifications.pushEventFiltered":
    "Не отправляется при минимальной срочности «{minimum}».",
  "notifications.pushFilteredTitle":
    "Некоторые выбранные события не будут отправлены",
  "notifications.pushFilteredEvent":
    "Событие «{event}» имеет срочность «{urgency}» и не будет отправлено при минимальной срочности «{minimum}».",
  "notifications.pushFilteredServiceEvent":
    "{service}: событие «{event}» имеет срочность «{urgency}» и не будет отправлено при минимальной срочности «{minimum}» для этого сервиса.",
  "notifications.pushOverrideFiltered_one":
    "{count} выбранное событие не будет отправлено для этого сервиса при его минимальной срочности «{minimum}».",
  "notifications.pushOverrideFiltered_few":
    "{count} выбранных события не будут отправлены для этого сервиса при его минимальной срочности «{minimum}».",
  "notifications.pushOverrideFiltered_many":
    "{count} выбранных событий не будут отправлены для этого сервиса при его минимальной срочности «{minimum}».",
  "notifications.pushOverrideFiltered_other":
    "{count} выбранного события не будут отправлены для этого сервиса при его минимальной срочности «{minimum}».",
  "notifications.pushEventDeployFailed": "Деплой завершился с ошибкой",
  "notifications.pushEventServerFailed": "Сервис упал",
  "notifications.pushEventCronFailed": "Запуск Cron Job завершился с ошибкой",
  "notifications.pushEventDeployStarted": "Деплой начался",
  "notifications.pushEventDeploySucceeded": "Деплой прошёл успешно",
  "notifications.pushEventServerAvailable": "Сервис восстановлен",
  "notifications.pushEventServiceSuspended": "Сервис приостановлен",
  "notifications.pushEventServiceResumed": "Сервис возобновлён",
  "notifications.pushEventAgentNeedsDecision": "Агенту нужно решение",
  "notifications.pushEventAgentPrReady": "PR агента готов",
  "notifications.pushEventAgentFailed": "Сессия агента завершилась ошибкой",
  "notifications.pushEventAgentAutomationPaused":
    "Автоматизация приостановлена",
  "notifications.pushEventPostgresUnavailable": "База данных недоступна",
  "notifications.pushEventPostgresAvailable": "База данных восстановлена",
  "notifications.pushEventKeyValueUnhealthy": "Key Value неработоспособен",
  "notifications.pushEventKeyValueAvailable": "Key Value восстановлен",
  "notifications.pushEventPostgresBackupFailed":
    "Не удалось создать резервную копию базы данных",
  "notifications.pushEventPostgresRestoreFailed":
    "Не удалось восстановить базу данных",
  "notifications.pushEventPostgresUpgradeFailed":
    "Не удалось обновить базу данных",
  "notifications.pushMinimumUrgency": "Минимальная срочность",
  "notifications.pushUrgencyRoutine": "Обычная",
  "notifications.pushUrgencyImportant": "Важная",
  "notifications.pushUrgencyCritical": "Критическая",
  "notifications.pushTimezone": "Часовой пояс IANA",
  "notifications.pushTimezonePlaceholder": "America/Los_Angeles",
  "notifications.pushMaxDeferral": "Макс. отсрочка (часы)",
  "notifications.pushWorkingHours": "Рабочие часы",
  "notifications.pushWorkingHoursHint":
    "Если задано, некритичные оповещения ждут начала одного из этих интервалов.",
  "notifications.pushQuietHours": "Тихие часы",
  "notifications.pushQuietHoursHint":
    "Некритичные оповещения ждут, пока действует тихий интервал.",
  "notifications.weekdayMonday": "Пн",
  "notifications.weekdayTuesday": "Вт",
  "notifications.weekdayWednesday": "Ср",
  "notifications.weekdayThursday": "Чт",
  "notifications.weekdayFriday": "Пт",
  "notifications.weekdaySaturday": "Сб",
  "notifications.weekdaySunday": "Вс",
  "notifications.pushRangeStart": "Начало интервала",
  "notifications.pushRangeEnd": "Конец интервала",
  "notifications.pushRemoveRange": "Удалить интервал",
  "notifications.pushAddRange": "Добавить интервал",
  "notifications.pushOverrides": "Переопределения для сервисов",
  "notifications.pushOverridesHint":
    "Незаданные поля наследуют настройки выше; пустой список событий отключает этот сервис.",
  "notifications.pushRemoveOverride": "Удалить переопределение для сервиса",
  "notifications.pushOverrideEnabled": "Доставка",
  "notifications.pushInherit": "Наследовать",
  "notifications.pushOn": "Вкл.",
  "notifications.pushOff": "Выкл.",
  "notifications.pushExactEvents": "Переопределить точным списком событий",
  "notifications.pushAddOverride": "Добавить переопределение для сервиса…",
  "notifications.pushSave": "Сохранить настройки push",
  "notifications.pushUnsaved": "Есть несохранённые изменения",
  "notifications.pushDiscardTitle": "Отменить изменения настроек push?",
  "notifications.pushDiscardBody":
    "Эти изменения не сохранены и будут потеряны, если вы уйдёте.",
  "notifications.pushKeepEditing": "Продолжить редактирование",
  "notifications.pushDiscard": "Отменить и уйти",
  "notifications.pushSaved": "Настройки push сохранены",
  "notifications.pushUpdateError": "Не удалось сохранить настройки push",
  "notifications.pushErrorTitle": "Не удалось загрузить настройки push",
  "notifications.pushInvalidTimezone":
    "Введите корректный часовой пояс IANA, например America/Los_Angeles.",
  "notifications.pushInvalidDeferral":
    "Максимальная отсрочка должна быть от 0.5 до 168 часов.",
  "notifications.pushInvalidEvents":
    "Фильтр событий содержит неподдерживаемое значение.",
  "notifications.pushInvalidUrgency": "Выберите корректную срочность.",
  "notifications.pushInvalidRange":
    "Для каждого интервала нужны дни недели, корректное время начала и конца, и они не должны совпадать.",
  "notifications.pushTooManyRules":
    "Слишком много интервалов расписания или переопределений для сервисов.",
  "notifications.pushInvalidService":
    "Переопределения для сервисов должны быть уникальными и ссылаться на существующий сервис.",
  "notifications.pushEmptyOverride":
    "Каждое переопределение для сервиса должно менять доставку, срочность или события.",
  "notifications.workspaceTitle": "Уведомления",
  "notifications.workspaceDescription":
    "Значения по умолчанию для всех сервисов. Сервис может переопределить их в своих настройках.",
  "notifications.workspaceReadOnly":
    "Изменять эти значения по умолчанию могут только администраторы рабочего пространства.",
  "notifications.workspaceEmailLabel": "Уведомления по почте",
  "notifications.workspaceEmailHint":
    "Если выключено, письма с уведомлениями не отправляются независимо от настроек сервиса.",
  "notifications.slackLabel": "Slack",
  "notifications.slackHint":
    "Публикуйте уведомления этого рабочего пространства в канале Slack.",
  "notifications.slackConnectedHint": "Публикация в #{channel} ({team}).",
  "notifications.slackBrokenHint":
    "Slack отклонил последнее сообщение в #{channel} ({team}). Подключите заново, чтобы продолжить.",
  "notifications.slackConnect": "Подключить Slack",
  "notifications.slackReconnect": "Подключить заново",
  "notifications.slackDisconnect": "Отключить",
  "notifications.slackDisconnectTitle": "Отключить Slack?",
  "notifications.slackDisconnectBody":
    "Уведомления перестанут публиковаться в #{channel}, а bex удалит сохранённый вебхук.",
  "notifications.slackDisconnectCancel": "Отмена",
  "notifications.slackDisconnected": "Slack отключён",
  "notifications.slackConnectFailed":
    "Не удалось начать подключение Slack. Повторите попытку.",
  "notifications.slackDisconnectFailed":
    "Не удалось отключить Slack. Повторите попытку.",
  "notifications.slackResultConnected": "Slack подключён.",
  "notifications.slackResultDismiss": "Закрыть",
  "notifications.slackErrorRestart":
    "Эта ссылка Slack устарела, уже использована или начата другим пользователем. Начните заново с «Подключить Slack».",
  "notifications.slackErrorNotAdmin":
    "Подключить Slack могут только администраторы рабочего пространства.",
  "notifications.slackErrorLoginRequired":
    "Снова войдите в bex способом входа, который разрешён в этом рабочем пространстве, и начните заново с «Подключить Slack».",
  "notifications.slackErrorDeclined": "Slack не завершил авторизацию.",
  "notifications.slackErrorFailed":
    "Не удалось подключить Slack. Повторите попытку.",
  "notifications.workspaceLevelLabel": "Уведомления сервисов по умолчанию",
  "notifications.workspaceLevelHint":
    "Что отправляют сервисы рабочего пространства по умолчанию.",
  "notifications.levelAll": "Все уведомления",
  "notifications.levelAllHint":
    "Сбои, а также начало и запуск деплоев и восстановления.",
  "notifications.levelFailure": "Только уведомления о сбоях",
  "notifications.levelFailureHint":
    "Неудачные деплои, неработоспособные сервисы, неудачные запуски Cron Job, переполненные диски.",
  "notifications.levelNone": "Нет",
  "notifications.levelNoneHint": "Не отправлять уведомления для этих сервисов.",
  "notifications.workspaceSave": "Сохранить",
  "notifications.workspaceSaved":
    "Значения по умолчанию для уведомлений сохранены",
  "notifications.workspaceSaveFailed":
    "Не удалось сохранить значения по умолчанию для уведомлений. Попробуйте ещё раз.",
  "notifications.workspaceLoadFailed":
    "Не удалось загрузить значения по умолчанию для уведомлений рабочего пространства.",
  "notifications.workspaceRetry": "Повторить",
  "notifications.overridesTitle": "Переопределения уведомлений",
  "notifications.overridesDescription":
    "Сервисы с собственной настройкой уведомлений, которая действует вместо значения по умолчанию для рабочего пространства.",
  "notifications.overridesEmpty":
    "Ни один сервис не переопределяет значение по умолчанию для рабочего пространства.",
  "notifications.overridesError":
    "Не удалось загрузить сервисы, переопределяющие значение по умолчанию.",
};

export default ruNotifications;

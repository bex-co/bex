const ruAgentAutomations: Record<string, string> = {
  "agentAutomations.pageTitle": "Автоматизации",
  "agentAutomations.detailTitle": "Автоматизация",
  "agentAutomations.pageDescription":
    "Запускайте сессию агента по расписанию. Каждый запуск использует задачу и настройки, которые вы сохранили здесь.",
  "agentAutomations.create": "Создать автоматизацию",
  "agentAutomations.createTitle": "Создание автоматизации",
  "agentAutomations.editTitle": "Редактирование автоматизации",
  "agentAutomations.createSubmit": "Создать автоматизацию",
  "agentAutomations.editSubmit": "Сохранить изменения",
  "agentAutomations.createDenied":
    "Создавать автоматизации могут только участники с ролью разработчика или выше.",
  "agentAutomations.backToList": "Назад к автоматизациям",
  "agentAutomations.backToAutomation": "Назад к автоматизации",
  "agentAutomations.tabMine": "Мои",
  "agentAutomations.tabAll": "Все",
  "agentAutomations.emptyMineTitle": "У вас пока нет автоматизаций",
  "agentAutomations.emptyAllTitle":
    "В этом рабочем пространстве пока нет автоматизаций",
  "agentAutomations.emptyBody":
    "Автоматизация запускает сессию агента по расписанию, например каждый будний день в 09:00, с выбранными вами задачей, репозиторием и лимитами.",
  "agentAutomations.loadMore": "Показать ещё",
  "agentAutomations.loadFailed": "Не удалось загрузить автоматизации.",
  "agentAutomations.retry": "Повторить",
  "agentAutomations.forbidden":
    "Использовать автоматизации могут только участники с ролью разработчика или выше.",
  "agentAutomations.notFound":
    "Эта автоматизация не существует или была удалена.",
  "agentAutomations.noTrigger": "Нет расписания",
  "agentAutomations.nextRun": "Следующий запуск",
  "agentAutomations.lastRun": "Последний запуск",
  "agentAutomations.neverRun": "никогда",
  "agentAutomations.lastSession": "Открыть сессию",
  "agentAutomations.pauseLabel": "Приостановить {name}",
  "agentAutomations.resumeLabel": "Возобновить {name}",
  "agentAutomations.pausedBadge": "Приостановлена",
  "agentAutomations.ended": "Завершена",
  "agentAutomations.active": "Активна",
  "agentAutomations.paused.repeated_failures":
    "Приостановлена: повторяющиеся сбои",
  "agentAutomations.paused.creator_lost_access":
    "Приостановлена: создатель потерял доступ",
  "agentAutomations.paused.template_invalid":
    "Приостановлена: шаблон недопустим",
  "agentAutomations.paused.app_disconnected":
    "Приостановлена: подключённое приложение отключено",
  "agentAutomations.paused.unknown": "Приостановлена платформой",
  "agentAutomations.pausedExplain.repeated_failures":
    "Эта автоматизация приостановлена после {failures} неудачных запусков подряд. Проверьте историю запусков, устраните причину и возобновите её.",
  "agentAutomations.pausedExplain.creator_lost_access":
    "У участника, создавшего эту автоматизацию, больше нет доступа к запуску сессий. Администратор рабочего пространства может перехватить её, после чего она возобновится.",
  "agentAutomations.pausedExplain.template_invalid":
    "Шаблон сессии больше не проходит проверку, например из-за изменения секрета или настройки модели. Его создатель может отредактировать шаблон и затем возобновить автоматизацию.",
  "agentAutomations.pausedExplain.app_disconnected":
    "Подключённое приложение, которое создало или последним изменило эту автоматизацию, было отключено. Проверьте, что она запускает, и возобновите её, чтобы она продолжила работать по расписанию.",
  "agentAutomations.pausedExplain.unknown":
    "Платформа приостановила эту автоматизацию. Возобновите её, когда причина будет устранена.",
  "agentAutomations.pausedToast": "{name} приостановлена.",
  "agentAutomations.resumedToast": "{name} возобновлена.",
  "agentAutomations.resumeTimePast":
    "Не удалось возобновить {name}: назначенное время запуска уже прошло. Отредактируйте автоматизацию, выберите другое время и затем возобновите её.",
  "agentAutomations.resumeEnded":
    "Не удалось возобновить {name}: до даты завершения расписания запусков не осталось. Отредактируйте автоматизацию, выберите более позднюю дату завершения и затем возобновите её.",
  "agentAutomations.runStartedToast": "{name} запустила сессию.",
  "agentAutomations.runSettledToast": "Запуск {name}: {outcome}.",
  "agentAutomations.tookOverToast": "Теперь {name} принадлежит вам.",
  "agentAutomations.deletedToast": "{name} удалена.",
  "agentAutomations.createdToast": "{name} создана.",
  "agentAutomations.updatedToast": "{name} сохранена.",
  "agentAutomations.actionFailed": "Не получилось. Повторите попытку.",
  "agentAutomations.saveFailed":
    "Не удалось сохранить автоматизацию. Повторите попытку.",
  "agentAutomations.actionsLabel": "Действия с автоматизацией",
  "agentAutomations.runNow": "Запустить сейчас",
  "agentAutomations.runNowPausedHint":
    "Возобновите эту автоматизацию, прежде чем запускать её.",
  "agentAutomations.pause": "Приостановить",
  "agentAutomations.resume": "Возобновить",
  "agentAutomations.edit": "Редактировать",
  "agentAutomations.editCreatorOnly":
    "Редактировать эту автоматизацию может только создавший её участник.",
  "agentAutomations.takeOver": "Перехватить",
  "agentAutomations.takeOverAdminOnly":
    "Перехватить эту автоматизацию может только администратор рабочего пространства, не создававший её.",
  "agentAutomations.takeOverTitle": "Перехватить {name}?",
  "agentAutomations.takeOverBody":
    "Следующие запуски будут создавать сессии от вашего имени и с вашим доступом, а шаблон будет проверен заново с учётом вашего доступа. Автоматизация, приостановленная из-за потери доступа создателем, возобновится.",
  "agentAutomations.delete": "Удалить",
  "agentAutomations.deleteTitle": "Удалить {name}?",
  "agentAutomations.deleteBody":
    "Автоматизация и история её запусков будут удалены. Уже запущенные ею сессии сохранятся.",
  "agentAutomations.settingsTitle": "Настройки",
  "agentAutomations.row.status": "Статус",
  "agentAutomations.row.schedule": "Расписание",
  "agentAutomations.row.nextRun": "Следующий запуск",
  "agentAutomations.row.lastRun": "Последний запуск",
  "agentAutomations.row.createdBy": "Создал(а)",
  "agentAutomations.row.repo": "Репозиторий",
  "agentAutomations.row.agent": "Агент",
  "agentAutomations.row.spendLimit": "Лимит расходов на запуск",
  "agentAutomations.row.emailNotifications": "Уведомления по эл. почте",
  "agentAutomations.row.secrets": "Секреты",
  "agentAutomations.row.skills": "Навыки",
  "agentAutomations.taskTitle": "Задача",
  "agentAutomations.noRepo": "Нет (сессия только в чате)",
  "agentAutomations.noSpendLimit": "Без лимита",
  "agentAutomations.none": "Нет",
  "agentAutomations.runsTitle": "История запусков",
  "agentAutomations.runsDescription":
    "Все запуски по расписанию и вручную, сначала новые.",
  "agentAutomations.runsEmpty": "Запусков пока нет.",
  "agentAutomations.runs.fireAt": "Время запуска",
  "agentAutomations.runs.outcome": "Результат",
  "agentAutomations.runs.session": "Сессия",
  "agentAutomations.runs.missed": "Пропущено",
  "agentAutomations.runs.error": "Ошибка",
  "agentAutomations.runs.openSession": "Открыть сессию",
  "agentAutomations.outcome.started": "Запущена",
  "agentAutomations.outcome.claimed": "Выполняется",
  "agentAutomations.outcome.skipped_overlap": "Пропущена",
  "agentAutomations.outcome.failed_create": "Сбой",
  "agentAutomations.outcome.denied": "Отклонена",
  "agentAutomations.outcome.didNotStart": "Не запустилась",
  "agentAutomations.outcome.unknown": "Неизвестно",
  "agentAutomations.section.details": "Подробности",
  "agentAutomations.section.schedule": "Расписание",
  "agentAutomations.section.scheduleDescription":
    "Когда запускается автоматизация. Часовой пояс определяет, что означает 09:00.",
  "agentAutomations.section.session": "Сессия",
  "agentAutomations.section.sessionDescription":
    "Сессия агента, которую запускает каждый запуск, с теми же параметрами, что и у новой сессии на странице «Агенты».",
  "agentAutomations.field.name": "Название",
  "agentAutomations.field.frequency": "Повтор",
  "agentAutomations.field.minute": "Минута часа",
  "agentAutomations.field.at": "Время",
  "agentAutomations.field.weekdays": "Дни",
  "agentAutomations.field.runAt": "Дата и время",
  "agentAutomations.field.cron": "Выражение cron",
  "agentAutomations.field.timezone": "Часовой пояс",
  "agentAutomations.field.endsOn": "Завершить (необязательно)",
  "agentAutomations.field.task": "Задача",
  "agentAutomations.field.repo": "Репозиторий",
  "agentAutomations.field.agent": "Агент",
  "agentAutomations.field.model": "Модель",
  "agentAutomations.field.template": "Песочница",
  "agentAutomations.field.spendLimit": "Лимит расходов на запуск (USD)",
  "agentAutomations.field.emailNotifications": "Уведомления по эл. почте",
  "agentAutomations.field.secrets": "Секреты",
  "agentAutomations.field.skills": "Навыки",
  "agentAutomations.frequency.hour": "Каждый час",
  "agentAutomations.frequency.day": "Каждый день",
  "agentAutomations.frequency.week": "Каждую неделю",
  "agentAutomations.frequency.once": "Один раз",
  "agentAutomations.frequency.custom": "Своё (cron)",
  "agentAutomations.emailNotifications.always": "Всегда",
  "agentAutomations.emailNotifications.on_failure": "При сбое",
  "agentAutomations.emailNotifications.on_success": "При успехе",
  "agentAutomations.emailNotifications.never": "Никогда",
  "agentAutomations.weekday.mon": "Пн",
  "agentAutomations.weekday.tue": "Вт",
  "agentAutomations.weekday.wed": "Ср",
  "agentAutomations.weekday.thu": "Чт",
  "agentAutomations.weekday.fri": "Пт",
  "agentAutomations.weekday.sat": "Сб",
  "agentAutomations.weekday.sun": "Вс",
  "agentAutomations.help.name":
    "Строчные буквы, цифры и одиночные дефисы, до 64 символов.",
  "agentAutomations.help.minute": "От 0 до 59.",
  "agentAutomations.help.runAt":
    "Учитывается часовой пояс, выбранный ниже ({zone}).",
  "agentAutomations.help.cron":
    "Пять полей: минута час день-месяца месяц день-недели. Интервал между запусками не может быть меньше 5 минут.",
  "agentAutomations.help.endsOn":
    "Последний день, в который возможен запуск. Оставьте пустым, чтобы запускать, пока вы не приостановите автоматизацию.",
  "agentAutomations.help.task":
    "Что агент должен делать при каждом запуске. Укажите ожидаемый результат.",
  "agentAutomations.help.repo":
    "Необязательно. Без репозитория каждый запуск — сессия только в чате. Каждый запуск работает в новой ветке bex-agent.",
  "agentAutomations.help.spendLimit":
    "Верхний предел расходов на модель за каждый запуск. Обязателен, если запуски используют модель платформы.",
  "agentAutomations.help.model":
    "Модель для каждого запуска. Оставьте значение по умолчанию, чтобы следовать настройке рабочего пространства.",
  "agentAutomations.help.modelUnoffered":
    "Модель {model} больше не доступна в этом рабочем пространстве: администратор её отключил или она исчезла из каталога платформы. Вместо неё запуски используют модель рабочего пространства по умолчанию {fallback}. Чтобы сохранить изменения, выберите доступную модель.",
  "agentAutomations.help.template":
    "Машина, которую получает песочница каждого запуска. Значение по умолчанию для рабочего пространства берётся из «Настройки → Агенты» при каждом запуске.",
  "agentAutomations.help.githubCli":
    "Получают ли её сессии gh. «Наследовать» следует настройке «GitHub CLI для автоматизаций» в «Настройки → Агенты».",
  "agentAutomations.help.emailNotifications":
    "О каких запусках вам приходят письма. О приостановке платформой — всегда.",
  "agentAutomations.field.includeFinalResponse":
    "Включать итоговый ответ агента в письмо",
  "agentAutomations.help.includeFinalResponse":
    "Добавляет последнее сообщение агента в письмо после завершённого или неудачного запуска. Длинные ответы сокращаются.",
  "agentAutomations.row.finalResponse": "Итоговый ответ в письме",
  "agentAutomations.finalResponse.included": "Включён",
  "agentAutomations.finalResponse.notIncluded": "Не включён",
  "agentAutomations.help.secrets":
    "Секреты рабочего пространства, которые агент получает как переменные окружения. Добавьте их в настройках рабочего пространства.",
  "agentAutomations.noSecrets": "Нет секретов",
  "agentAutomations.noSkills": "Нет навыков",
  "agentAutomations.placeholder.name": "nightly-dependency-check",
  "agentAutomations.placeholder.repo": "owner/repository",
  "agentAutomations.placeholder.model":
    "По умолчанию для рабочего пространства",
  "agentAutomations.placeholder.template":
    "По умолчанию для рабочего пространства",
  "agentAutomations.summary": "Запуски: {schedule}",
  "agentAutomations.schedule.hour": "Каждый час в :{minute}",
  "agentAutomations.schedule.day": "Каждый день в {at}",
  "agentAutomations.schedule.week": "Каждую неделю ({days}) в {at}",
  "agentAutomations.schedule.once": "Один раз: {when}",
  "agentAutomations.schedule.custom": "Cron {cron}",
  "agentAutomations.schedule.until": "до {date}",
  "agentAutomations.problem.nameRequired": "Введите название.",
  "agentAutomations.problem.nameInvalid":
    "Используйте строчные буквы, цифры и одиночные дефисы, до 64 символов.",
  "agentAutomations.problem.nameTaken":
    "Автоматизация с таким названием уже существует в этом рабочем пространстве. Выберите другое название.",
  "agentAutomations.problem.taskRequired": "Опишите задачу.",
  "agentAutomations.problem.spendLimit":
    "Введите сумму больше 0 и не более 100000 или оставьте поле пустым.",
  "agentAutomations.problem.spendLimitRequired":
    "Введите сумму больше 0 и не более 100000. Для запусков на модели платформы нужен лимит расходов.",
  "agentAutomations.problem.skills":
    "Аргументы навыка должны быть одной строкой не длиннее 4 КБ.",
  "agentAutomations.problem.githubCliMandatory":
    "В этом рабочем пространстве выключение GitHub CLI обязательно, поэтому автоматизация не может включить gh. Выберите «Выкл.» или «Наследовать».",
  "agentAutomations.problem.githubCliAdminRequired":
    "Выбрать или изменить GitHub CLI для автоматизации может только администратор рабочего пространства. Оставьте прежний выбор.",
  "agentAutomations.problem.timezone": "Выберите допустимый часовой пояс.",
  "agentAutomations.problem.minute": "Введите минуту от 0 до 59.",
  "agentAutomations.problem.at": "Введите время.",
  "agentAutomations.problem.weekdays": "Выберите хотя бы один день.",
  "agentAutomations.problem.runAtRequired": "Выберите дату и время.",
  "agentAutomations.problem.runAtPast": "Выберите время в будущем.",
  "agentAutomations.problem.cron":
    "Введите пять полей: минута час день-месяца месяц день-недели.",
  "agentAutomations.problem.endsOn": "Введите допустимую дату.",
  "agentAutomations.problem.endsOnPast": "Выберите дату в будущем.",
  "agentAutomations.problem.cronInvalid":
    "Недопустимое выражение. Возможные значения: минута 0–59, час 0–23, день месяца 1–31, месяц 1–12 и день недели 0–6 (0 — воскресенье).",
  "agentAutomations.problem.cronTooFrequent":
    "При этом выражении между запусками проходит меньше 5 минут. Оставьте между запусками не менее 5 минут.",
  "agentAutomations.problem.endsOnTooEarly":
    "По эту дату включительно запусков нет. Выберите более позднюю дату или оставьте поле пустым.",
  "agentAutomations.startedBy": "Запущена автоматизацией",
};

export default ruAgentAutomations;

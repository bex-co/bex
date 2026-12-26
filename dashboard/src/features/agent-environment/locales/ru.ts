const ruAgentEnvironment: Record<string, string> = {
  "agentEnvironment.title": "Агенты",
  "agentEnvironment.description":
    "Как сессии агентов в этом рабочем пространстве получают доступ к сети и какую модель используют. Применяется к каждой новой сессии.",
  "agentEnvironment.loadFailed": "Не удалось загрузить настройки агентов.",
  "agentEnvironment.retry": "Повторить",
  "agentEnvironment.readOnlyNote":
    "Изменять настройки агентов могут только администраторы рабочего пространства.",
  "agentEnvironment.networkTitle": "Доступ к сети",
  "agentEnvironment.networkDescription":
    "GitHub и поставщик модели доступны всегда. Выберите, что ещё доступно песочнице агента.",
  "agentEnvironment.tierRegistriesTitle": "Реестры пакетов (рекомендуется)",
  "agentEnvironment.tierRegistriesDescription":
    "Агент может устанавливать зависимости из npm, PyPI, Go, Maven, crates, RubyGems, Docker Hub, Quay, GitHub Container Registry и Alpine, чтобы собирать и тестировать ваш код.",
  "agentEnvironment.tierCustomTitle": "Свой набор",
  "agentEnvironment.tierCustomDescription":
    "Реестры пакетов и имена хостов, которые вы укажете ниже.",
  "agentEnvironment.tierFullTitle": "Полный доступ в интернет",
  "agentEnvironment.tierFullDescription":
    "Любой публичный сайт по HTTP(S) через egress-прокси bex. Прямые обращения к API поставщиков моделей остаются заблокированными (собственная модель агента продолжает работать), а SSH и другие протоколы, кроме HTTP, недоступны.",
  "agentEnvironment.registryHostsSummary_one":
    "Включённые реестры пакетов ({count} хост)",
  "agentEnvironment.registryHostsSummary_few":
    "Включённые реестры пакетов ({count} хоста)",
  "agentEnvironment.registryHostsSummary_many":
    "Включённые реестры пакетов ({count} хостов)",
  "agentEnvironment.registryHostsSummary_other":
    "Включённые реестры пакетов ({count} хоста)",
  "agentEnvironment.hostsLabel": "Дополнительные имена хостов",
  "agentEnvironment.hostsHelp":
    "По одному имени хоста на строку, не более {max}. Только точные имена: без схемы, порта, пути и подстановочных знаков.",
  "agentEnvironment.hostsError.too_many_entries":
    "Укажите не более {max} имён хостов.",
  "agentEnvironment.hostsError.empty": "Имена хостов не могут быть пустыми.",
  "agentEnvironment.hostsError.whitespace":
    "«{entry}» содержит пробелы по краям.",
  "agentEnvironment.hostsError.not_a_hostname":
    "«{entry}» не является точным именем хоста. Используйте имя вида api.example.com без схемы, порта, пути и подстановочных знаков.",
  "agentEnvironment.hostsError.ip_literal":
    "«{entry}» — IP-адрес. Используйте вместо него имя хоста.",
  "agentEnvironment.hostsError.private_name":
    "«{entry}» — частное имя или имя внутри кластера, его нельзя разрешить.",
  "agentEnvironment.hostsError.already_baseline":
    "«{entry}» уже доступен (или доступен только через прокси модели). Удалите его из списка.",
  "agentEnvironment.hostsError.duplicate":
    "«{entry}» указан более одного раза.",
  "agentEnvironment.hostsError.invalid": "Список имён хостов недопустим.",
  "agentEnvironment.modelLabel": "Модель по умолчанию",
  "agentEnvironment.modelPlaceholder": "По умолчанию у поставщика",
  "agentEnvironment.modelHelp":
    "Идентификатор модели для новых сессий, например claude-sonnet-4-5. Оставьте пустым, чтобы использовать модель поставщика по умолчанию.",
  "agentEnvironment.modelPlatformDefault": "По умолчанию платформы ({model})",
  "agentEnvironment.modelCatalogHelp":
    "Новые сессии и автоматизации без указанной модели используют эту. Участники по-прежнему могут выбрать для сессии другую модель из каталога платформы.",
  "agentEnvironment.modelInvalid":
    "Используйте идентификатор модели без пробелов (не более 255 символов).",
  "agentEnvironment.modelNotOfferedError":
    "Модель платформы не предлагает {model}. Выберите модель из списка.",
  "agentEnvironment.templateLabel": "Песочница по умолчанию",
  "agentEnvironment.templateHelp":
    "Новые сессии и автоматизации без указанной песочницы запускаются на этой. Действует для сессий, начатых после изменения; участники по-прежнему могут выбрать другую для сессии.",
  "agentEnvironment.templateInvalidError":
    "{template} — не шаблон песочницы. Выберите один из: {templates}.",
  "agentEnvironment.tierInvalid":
    "Этот вариант доступа к сети не поддерживается.",
  "agentEnvironment.forbidden":
    "Изменять настройки агентов могут только администраторы рабочего пространства.",
  "agentEnvironment.saveFailed":
    "Не удалось сохранить настройки агентов. Повторите попытку.",
  "agentEnvironment.saveFailedReason":
    "Не удалось сохранить настройки агентов: {reason}",
  "agentEnvironment.save": "Сохранить",
  "agentEnvironment.saved": "Настройки агентов сохранены",
  "agentEnvironment.modelKeyTitle": "Поставщик модели",
  "agentEnvironment.modelKeyDescription":
    "Сессии агентов используют модель от bex, пока рабочее пространство не добавит собственный ключ поставщика. С вашим ключом сессии обращаются к поставщику напрямую, а bex взимает плату только за вычисления в песочнице.",
  "agentEnvironment.modelSourceLabel": "Источник модели:",
  "agentEnvironment.modelSourcePlatform":
    "от bex (оплата по стоимости поставщика модели + 30%)",
  "agentEnvironment.modelSourceByo":
    "Ваш собственный ключ (bex не взимает плату за токены)",
  "agentEnvironment.modelSourceNone":
    "Нет: добавьте ключ поставщика, чтобы запускать сессии агентов",
  "agentEnvironment.modelKeyLabel": "API-ключ поставщика",
  "agentEnvironment.modelKeyReplaceLabel": "Заменить API-ключ поставщика",
  "agentEnvironment.modelKeyPlaceholder": "sk-ant-…",
  "agentEnvironment.modelKeyPlaceholderSet":
    "Ключ сохранён; введите новый, чтобы заменить его",
  "agentEnvironment.modelKeyHelp":
    "Только запись: ключ надёжно хранится и больше не отображается.",
  "agentEnvironment.modelKeySave": "Сохранить ключ",
  "agentEnvironment.modelKeyClear": "Удалить ключ",
  "agentEnvironment.modelKeyClearTitle": "Удалить ключ поставщика модели?",
  "agentEnvironment.modelKeyClearBody":
    "Сессии агентов перестанут использовать этот ключ со своего следующего запроса к модели. Ключ нельзя показать снова, поэтому для восстановления его нужно будет вставить заново.",
  "agentEnvironment.modelKeyClearConfirm": "Удалить ключ",
  "agentEnvironment.modelKeySaved": "Ключ модели сохранён",
  "agentEnvironment.modelKeyCleared": "Ключ модели удалён",
  "agentEnvironment.modelKeyInvalid":
    "Введите ключ без пробелов (не более 4096 символов).",
  "agentEnvironment.modelKeySaveFailed":
    "Не удалось сохранить ключ модели. Повторите попытку.",
  "agentEnvironment.spendTitle": "Расходы на модель агентов",
  "agentEnvironment.spendPricing":
    "Оплата по стоимости поставщика модели + 30%. По достижении лимита новые запросы к модели блокируются до конца месяца.",
  "agentEnvironment.spendSummary": "{used} из {cap} в этом месяце",
  "agentEnvironment.spendSummaryCeiling":
    "{used} из {cap} сверх кредитов на оплату, {total} в этом месяце",
  "agentEnvironment.spendMeterValue": "{used} из {cap}",
  "agentEnvironment.spendUnavailable": "Данные о расходах сейчас недоступны.",
  "agentEnvironment.spendTierNextCharge":
    "Уровень доверия {tier}: расходы на модель агентов сначала покрываются кредитами на оплату; с вашей карты списывается сумма, когда остаток расходов достигает {amount}.",
  "agentEnvironment.spendTierNextChargeCredit":
    "Уровень доверия {tier}: кредиты на оплату покрывают первые {credit} расходов на модель агентов в этом расчётном периоде; с вашей карты списывается сумма, когда расходы сверх этого достигают {amount}.",
  "agentEnvironment.spendTierMonthEnd":
    "Уровень доверия {tier}: расходы на модель агентов списываются в конце месяца.",
  "agentEnvironment.spendTierNoCharge":
    "Уровень доверия {tier}: расходы на модель агентов не списываются с карты в середине цикла.",
  "agentEnvironment.spendTierNew":
    "Для новых рабочих пространств плата списывается, когда расходы на модель агентов сверх кредитов на оплату достигают {amount}: с карты списывается сумма сразу, сессии продолжают работать после успешного списания, а лимит повышается до предела вашего тарифа.",
  "agentEnvironment.spendTierLocked":
    "Неудачный или оспоренный платёж ограничивает это рабочее пространство; урегулируйте его в разделе «Оплата», чтобы снять ограничение.",
  "agentEnvironment.spendCapLabel": "Месячный лимит расходов (USD)",
  "agentEnvironment.spendCapSave": "Сохранить лимит",
  "agentEnvironment.spendCapReset": "Сбросить до значения тарифа",
  "agentEnvironment.spendCapHelp":
    "По умолчанию для тарифа: {plan}. Администраторы могут задать не более {max}.",
  "agentEnvironment.spendCapInvalid":
    "Введите сумму больше $0 и не более {max}.",
  "agentEnvironment.spendCapSaved": "Лимит расходов сохранён",
  "agentEnvironment.spendCapResetDone":
    "Лимит расходов сброшен до значения тарифа",
  "agentEnvironment.spendCapSaveFailed":
    "Не удалось сохранить лимит расходов. Повторите попытку.",
  "agentEnvironment.secrets.title": "Секреты агентов",
  "agentEnvironment.secrets.description":
    "API-ключи и токены, которые можно передать сессии как переменные окружения. Значения доступны только для записи: прочитать их обратно нельзя, а в транскриптах они скрываются.",
  "agentEnvironment.secrets.loadFailed":
    "Не удалось загрузить секреты агентов.",
  "agentEnvironment.secrets.empty": "Секретов агентов пока нет.",
  "agentEnvironment.secrets.deleteLabel": "Удалить {name}",
  "agentEnvironment.secrets.deleteTitle": "Удалить {name}?",
  "agentEnvironment.secrets.deleteBody":
    "Сессии, использующие этот секрет, будут завершаться ошибкой на следующем ходе, пока он не будет задан снова.",
  "agentEnvironment.secrets.deleteConfirm": "Удалить секрет",
  "agentEnvironment.secrets.nameLabel": "Название секрета",
  "agentEnvironment.secrets.namePlaceholder": "STRIPE_API_KEY",
  "agentEnvironment.secrets.valueLabel": "Значение секрета",
  "agentEnvironment.secrets.valuePlaceholder": "Значение",
  "agentEnvironment.secrets.save": "Сохранить",
  "agentEnvironment.secrets.help":
    "Сохранение с существующим названием заменяет его значение. Сессии подхватывают изменения со следующего хода.",
  "agentEnvironment.secrets.readOnly":
    "Добавлять, изменять и удалять секреты агентов могут только администраторы рабочего пространства.",
  "agentEnvironment.secrets.saved": "{name} сохранён",
  "agentEnvironment.secrets.deleted": "{name} удалён",
  "agentEnvironment.secrets.nameInvalid":
    "Используйте буквы, цифры и _; начинайте с буквы или _ (не более 128 символов).",
  "agentEnvironment.secrets.nameReserved":
    "bex сам задаёт эту переменную окружения, поэтому секрет не может использовать это название.",
  "agentEnvironment.secrets.valueRequired": "Введите значение.",
  "agentEnvironment.secrets.valueInvalid":
    "Значение может занимать не более 32 КиБ.",
  "agentEnvironment.secrets.limitExceeded": "Достигнут лимит секретов агентов.",
  "agentEnvironment.secrets.notFound":
    "Этого секрета больше нет; возможно, его только что удалили.",
  "agentEnvironment.secrets.unavailable":
    "Секреты агентов недоступны в этом развёртывании.",
  "agentEnvironment.secrets.forbidden":
    "Изменять секреты агентов могут только администраторы рабочего пространства.",
  "agentEnvironment.secrets.saveFailed":
    "Не удалось сохранить изменение. Повторите попытку.",
  "agentEnvironment.secrets.valueKeepPlaceholder": "Оставить текущее значение",
  "agentEnvironment.secrets.editLabel": "Редактировать {name}",
  "agentEnvironment.secrets.scopeLabel": "Область действия",
  "agentEnvironment.secrets.scopeWorkspace": "Все сессии",
  "agentEnvironment.secrets.scopeRepo": "Один репозиторий",
  "agentEnvironment.secrets.scopeExplicit": "Только при выборе",
  "agentEnvironment.secrets.scopeBadgeRepo": "Репозиторий: {repo}",
  "agentEnvironment.secrets.repoLabel": "Репозиторий",
  "agentEnvironment.secrets.repoPlaceholder": "owner/name",
  "agentEnvironment.secrets.repoEmpty":
    "Подходящих подключённых репозиториев нет.",
  "agentEnvironment.secrets.repoInvalid":
    "Введите репозиторий в формате owner/name.",
  "agentEnvironment.repoEnvs.title": "Окружения репозиториев",
  "agentEnvironment.repoEnvs.description":
    "Как сессии агентов подготавливают каждый репозиторий. Шаги настройки выполняются по порядку из корня репозитория перед запуском агента каждой сессии, с секретами этой сессии. Проверки — это команды, которые агент запускает перед сдачей работы, например линтер и тесты.",
  "agentEnvironment.repoEnvs.loadFailed":
    "Не удалось загрузить окружения репозиториев.",
  "agentEnvironment.repoEnvs.emptyList": "Окружений репозиториев пока нет.",
  "agentEnvironment.repoEnvs.setupSummary": "Настройка: {names}",
  "agentEnvironment.repoEnvs.checksSummary": "Проверки: {names}",
  "agentEnvironment.repoEnvs.noSetup": "Нет шагов настройки",
  "agentEnvironment.repoEnvs.noChecks": "Нет проверок",
  "agentEnvironment.repoEnvs.noEnvironmentSummary":
    "Нет окружения · сессии запускаются из его клона",
  "agentEnvironment.repoEnvs.editLabel": "Редактировать {repo}",
  "agentEnvironment.repoEnvs.viewLabel": "Просмотреть {repo}",
  "agentEnvironment.repoEnvs.deleteLabel": "Удалить окружение для {repo}",
  "agentEnvironment.repoEnvs.deleteTitle": "Удалить окружение для {repo}?",
  "agentEnvironment.repoEnvs.deleteBody":
    "Со следующего хода сессии в этом репозитории будут запускаться без его шагов настройки и проверок.",
  "agentEnvironment.repoEnvs.deleteConfirm": "Удалить окружение",
  "agentEnvironment.repoEnvs.add": "Добавить окружение",
  "agentEnvironment.repoEnvs.help":
    "Сохранение заменяет всё окружение репозитория целиком. Сессии подхватывают изменения со следующего хода.",
  "agentEnvironment.repoEnvs.readOnly":
    "Добавлять, изменять и удалять окружения репозиториев могут только администраторы рабочего пространства.",
  "agentEnvironment.repoEnvs.saved": "Окружение для {repo} сохранено",
  "agentEnvironment.repoEnvs.deleted": "Окружение для {repo} удалено",
  "agentEnvironment.repoEnvs.createTitle": "Добавление окружения репозитория",
  "agentEnvironment.repoEnvs.editTitle": "Редактирование {repo}",
  "agentEnvironment.repoEnvs.dialogDescription":
    "Шаги настройки выполняются по порядку из корня репозитория перед запуском агента каждой сессии, с секретами этой сессии. Если шаг завершается ошибкой, ход заканчивается до запуска агента. Проверки — это то, что агент запускает перед сдачей работы.",
  "agentEnvironment.repoEnvs.repoLabel": "Репозиторий",
  "agentEnvironment.repoEnvs.repoPlaceholder": "owner/name",
  "agentEnvironment.repoEnvs.repoEmpty":
    "Подходящих подключённых репозиториев нет.",
  "agentEnvironment.repoEnvs.setupTitle": "Шаги настройки",
  "agentEnvironment.repoEnvs.setupHint":
    "Установите инструменты и зависимости. Каждый шаг выполняется через bash по порядку; не более 10 шагов, по 10 минут на каждый.",
  "agentEnvironment.repoEnvs.checksTitle": "Проверки",
  "agentEnvironment.repoEnvs.checksHint":
    "Команды вроде линтера, тестов и сборки. Агент запускает каждую из корня репозитория перед сдачей работы и сообщает результаты; сам bex их не запускает. Не более 10.",
  "agentEnvironment.repoEnvs.addSetup": "Добавить шаг настройки",
  "agentEnvironment.repoEnvs.addCheck": "Добавить проверку",
  "agentEnvironment.repoEnvs.setupNameLabel":
    "Название шага настройки {position}",
  "agentEnvironment.repoEnvs.setupRunLabel":
    "Команда шага настройки {position}",
  "agentEnvironment.repoEnvs.setupMoveUp":
    "Переместить шаг настройки {position} выше",
  "agentEnvironment.repoEnvs.setupMoveDown":
    "Переместить шаг настройки {position} ниже",
  "agentEnvironment.repoEnvs.setupRemove": "Удалить шаг настройки {position}",
  "agentEnvironment.repoEnvs.checkNameLabel": "Название проверки {position}",
  "agentEnvironment.repoEnvs.checkRunLabel": "Команда проверки {position}",
  "agentEnvironment.repoEnvs.checkMoveUp":
    "Переместить проверку {position} выше",
  "agentEnvironment.repoEnvs.checkMoveDown":
    "Переместить проверку {position} ниже",
  "agentEnvironment.repoEnvs.checkRemove": "Удалить проверку {position}",
  "agentEnvironment.repoEnvs.setupNamePlaceholder": "deps",
  "agentEnvironment.repoEnvs.setupRunPlaceholder": "npm ci",
  "agentEnvironment.repoEnvs.checkNamePlaceholder": "test",
  "agentEnvironment.repoEnvs.checkRunPlaceholder": "npm test",
  "agentEnvironment.repoEnvs.close": "Закрыть",
  "agentEnvironment.repoEnvs.cancel": "Отменить",
  "agentEnvironment.repoEnvs.save": "Сохранить",
  "agentEnvironment.repoEnvs.nameRequired": "Введите название.",
  "agentEnvironment.repoEnvs.nameInvalid":
    "Название начинается с буквы или цифры и состоит из букв, цифр, пробелов, «.», «_» или «-» (не более 64 символов).",
  "agentEnvironment.repoEnvs.nameDuplicate":
    "Другая строка в этом списке уже использует это название.",
  "agentEnvironment.repoEnvs.runRequired": "Введите команду.",
  "agentEnvironment.repoEnvs.setupRunTooLong":
    "Команда настройки может занимать не более 8 КиБ.",
  "agentEnvironment.repoEnvs.checkRunTooLong":
    "Команда проверки может занимать не более 2 КиБ.",
  "agentEnvironment.repoEnvs.setupTooMany":
    "В окружении может быть не более 10 шагов настройки.",
  "agentEnvironment.repoEnvs.checksTooMany":
    "В окружении может быть не более 10 проверок.",
  "agentEnvironment.repoEnvs.environmentEmpty":
    "Добавьте хотя бы один шаг настройки или проверку. Чтобы удалить их все, удалите окружение целиком.",
  "agentEnvironment.repoEnvs.environmentTooLarge":
    "Команды окружения в сумме занимают не более 64 КиБ. Сократите команду, чтобы сохранить.",
  "agentEnvironment.repoEnvs.repoInvalid":
    "Введите репозиторий в формате owner/name.",
  "agentEnvironment.repoEnvs.repoExists":
    "У этого репозитория уже есть окружение. Отредактируйте его в списке.",
  "agentEnvironment.repoEnvs.setupRefused":
    "Шаг настройки отклонён. Проверьте, что каждое название допустимо и уникально, а каждая команда не превышает 8 КиБ.",
  "agentEnvironment.repoEnvs.checksRefused":
    "Проверка отклонена. Проверьте, что каждое название допустимо и уникально, а каждая команда не превышает 2 КиБ.",
  "agentEnvironment.repoEnvs.invalid":
    "Это окружение отклонено. Проверьте его репозиторий, шаги настройки и проверки.",
  "agentEnvironment.repoEnvs.limitExceeded":
    "Это рабочее пространство достигло лимита в 50 окружений репозиториев. Удалите одно, чтобы добавить другое.",
  "agentEnvironment.repoEnvs.notFound":
    "У этого репозитория больше нет окружения; возможно, его только что удалили.",
  "agentEnvironment.repoEnvs.unavailable":
    "Окружения репозиториев недоступны в этом развёртывании.",
  "agentEnvironment.repoEnvs.forbidden":
    "Изменять окружения репозиториев могут только администраторы рабочего пространства.",
  "agentEnvironment.repoEnvs.saveFailed":
    "Не удалось сохранить изменение. Повторите попытку.",
  "agentEnvironment.repoEnvs.builds.status.queued": "В очереди",
  "agentEnvironment.repoEnvs.builds.status.building": "Сборка",
  "agentEnvironment.repoEnvs.builds.status.success": "Готово",
  "agentEnvironment.repoEnvs.builds.status.failed": "Сбой",
  "agentEnvironment.repoEnvs.builds.status.cancelled": "Отменена",
  "agentEnvironment.repoEnvs.builds.trigger.environmentSaved":
    "Шаги настройки изменены",
  "agentEnvironment.repoEnvs.builds.trigger.secretChanged":
    "Секрет репозитория изменён",
  "agentEnvironment.repoEnvs.builds.trigger.manual": "Ручная сборка",
  "agentEnvironment.repoEnvs.builds.trigger.refresh": "Ежедневное обновление",
  "agentEnvironment.repoEnvs.builds.trigger.firstUse": "Первая сессия",
  "agentEnvironment.repoEnvs.builds.failure.setupFailed":
    "Один из шагов настройки завершился сбоем.",
  "agentEnvironment.repoEnvs.builds.failure.stepTimeout":
    "Один из шагов настройки превысил лимит в 3 часа.",
  "agentEnvironment.repoEnvs.builds.failure.buildTimeout":
    "Сборка превысила лимит в 3 часа.",
  "agentEnvironment.repoEnvs.builds.failure.checkoutFailed":
    "Не удалось получить ветку репозитория по умолчанию.",
  "agentEnvironment.repoEnvs.builds.failure.storageLimitReached":
    "Снимок превысил бы лимит хранилища песочниц этого рабочего пространства.",
  "agentEnvironment.repoEnvs.builds.failure.internalError":
    "bex не смог завершить сборку на своей стороне. Повторите попытку.",
  "agentEnvironment.repoEnvs.builds.failure.unknown":
    "Сборка завершилась сбоем.",
  "agentEnvironment.repoEnvs.builds.title": "Сборки {repo}",
  "agentEnvironment.repoEnvs.builds.openLabel": "Сборки {repo}",
  "agentEnvironment.repoEnvs.builds.description":
    "Сессии запускаются из новейшей успешной сборки, шаги настройки которой совпадают с текущими. Если такой сборки нет, они выполняют шаги настройки в начале каждого хода.",
  "agentEnvironment.repoEnvs.builds.buildNow": "Собрать сейчас",
  "agentEnvironment.repoEnvs.builds.snapshotNote":
    "Файлы, которые записывают шаги настройки, сохраняются в снимке, поэтому не записывайте учётные данные в файлы. Секреты передаются шагам как переменные окружения, которые не сохраняются.",
  "agentEnvironment.repoEnvs.builds.readOnly":
    "Запускать сборку могут только администраторы рабочего пространства.",
  "agentEnvironment.repoEnvs.builds.forbidden":
    "Запускать сборку могут только администраторы рабочего пространства.",
  "agentEnvironment.repoEnvs.builds.queued":
    "Сборка {repo} поставлена в очередь",
  "agentEnvironment.repoEnvs.builds.rateLimited":
    "Этот репозиторий уже запустил 12 сборок за последние 24 часа. Повторите попытку позже.",
  "agentEnvironment.repoEnvs.builds.rateLimitedUntil":
    "Этот репозиторий уже запустил 12 сборок за последние 24 часа. Следующую сборку можно запустить в {time}.",
  "agentEnvironment.repoEnvs.builds.unavailable":
    "Сборки окружений недоступны в этом развёртывании.",
  "agentEnvironment.repoEnvs.builds.buildFailed":
    "Не удалось запустить сборку. Повторите попытку.",
  "agentEnvironment.repoEnvs.builds.loadFailed": "Не удалось загрузить сборки.",
  "agentEnvironment.repoEnvs.builds.none": "Сборок пока нет.",
  "agentEnvironment.repoEnvs.builds.noneLog":
    "Этот репозиторий ещё не собирался. «Собрать сейчас» клонирует его, выполнит шаги настройки, если они есть, и сохранит результат как снимок.",
  "agentEnvironment.repoEnvs.builds.historyLabel": "История сборок",
  "agentEnvironment.repoEnvs.builds.logTitle": "Лог сборки",
  "agentEnvironment.repoEnvs.builds.logFailed":
    "Не удалось загрузить лог этой сборки.",
  "agentEnvironment.repoEnvs.builds.took": "заняла {duration}",
  "agentEnvironment.repoEnvs.builds.imageRemoved": "снимок удалён",
  "agentEnvironment.repoEnvs.builds.notBuilt": "Ещё не собрано",
  "agentEnvironment.repoEnvs.builds.noSteps.queued":
    "Эта сборка ожидает запуска. Сборки делят с сессиями лимит песочниц агентов рабочего пространства.",
  "agentEnvironment.repoEnvs.builds.noSteps.building":
    "Шаги настройки выполняются. Их лог появится здесь, когда сборка завершится.",
  "agentEnvironment.repoEnvs.builds.noSteps.success":
    "Эта сборка не выполняла шагов настройки: её снимок — клон репозитория.",
  "agentEnvironment.repoEnvs.builds.noSteps.cancelled":
    "Эта сборка отменена: её заменила более новая сборка, либо её окружение было удалено или в нём больше нет шагов настройки.",
  "agentEnvironment.repoEnvs.builds.noSteps.failed":
    "Ни один шаг настройки не выполнялся.",
  "agentEnvironment.repoEnvs.builds.noSteps.other":
    "Для этой сборки не записано ни одного шага.",
  "agentEnvironment.repoEnvs.builds.stepExit": "код выхода {code}",
  "agentEnvironment.repoEnvs.builds.stepKilled": "остановлен",
  "agentEnvironment.repoEnvs.builds.noOutput": "Нет вывода.",
  "agentEnvironment.skills.title": "Навыки агентов",
  "agentEnvironment.skills.description":
    "Повторно используемые инструкции в виде файлов SKILL.md, которые получает каждая сессия агента в этом рабочем пространстве. Агент применяет навык, когда он подходит к задаче, или только по запросу.",
  "agentEnvironment.skills.loadFailed": "Не удалось загрузить навыки агентов.",
  "agentEnvironment.skills.empty": "Навыков агентов пока нет.",
  "agentEnvironment.skills.onlyWhenAsked": "Только по запросу",
  "agentEnvironment.skills.enabledLabel": "Включить {name}",
  "agentEnvironment.skills.editLabel": "Редактировать {name}",
  "agentEnvironment.skills.viewLabel": "Просмотреть {name}",
  "agentEnvironment.skills.exportLabel": "Скачать {name} как SKILL.md",
  "agentEnvironment.skills.deleteLabel": "Удалить {name}",
  "agentEnvironment.skills.deleteTitle": "Удалить навык {name}?",
  "agentEnvironment.skills.deleteBody":
    "Новые ходы агента перестанут его получать. Уже выполненные сессии сохранят свой транскрипт.",
  "agentEnvironment.skills.deleteConfirm": "Удалить навык",
  "agentEnvironment.skills.new": "Новый навык",
  "agentEnvironment.skills.import": "Импортировать SKILL.md",
  "agentEnvironment.skills.help":
    "Участники могут использовать навыки; добавлять и изменять их могут только администраторы.",
  "agentEnvironment.skills.readOnly":
    "Добавлять и изменять навыки агентов могут только администраторы рабочего пространства.",
  "agentEnvironment.skills.createTitle": "Новый навык",
  "agentEnvironment.skills.editTitle": "Редактирование {name}",
  "agentEnvironment.skills.viewTitle": "{name}",
  "agentEnvironment.skills.dialogDescription":
    "Агент читает описание, чтобы решить, когда применять навык, и следует инструкциям, когда он применяется.",
  "agentEnvironment.skills.nameLabel": "Название",
  "agentEnvironment.skills.namePlaceholder": "run-integration-tests",
  "agentEnvironment.skills.descriptionLabel": "Описание",
  "agentEnvironment.skills.descriptionPlaceholder":
    "Когда использовать этот навык, одной строкой",
  "agentEnvironment.skills.onlyWhenAskedLabel": "Только по моему запросу",
  "agentEnvironment.skills.onlyWhenAskedHint":
    "Вызывайте его из поля ввода или через @skills:name в запросе.",
  "agentEnvironment.skills.bodyLabel": "Инструкции",
  "agentEnvironment.skills.bodyPlaceholder":
    "Шаги, которым следует агент, в формате Markdown.",
  "agentEnvironment.skills.contentLabel": "SKILL.md",
  "agentEnvironment.skills.editAsFile": "Редактировать как SKILL.md",
  "agentEnvironment.skills.editAsFields": "Редактировать по полям",
  "agentEnvironment.skills.history.tab": "История версий",
  "agentEnvironment.skills.history.editTab": "Редактирование",
  "agentEnvironment.skills.history.current": "Текущая",
  "agentEnvironment.skills.history.changes": "Изменения",
  "agentEnvironment.skills.history.content": "Содержимое",
  "agentEnvironment.skills.history.load": "Загрузить в редактор",
  "agentEnvironment.skills.history.loadMore": "Показать ещё",
  "agentEnvironment.skills.history.noChanges":
    "В этой версии ничего не изменилось.",
  "agentEnvironment.skills.history.loadFailed":
    "Не удалось загрузить историю версий.",
  "agentEnvironment.skills.history.versionFailed":
    "Не удалось загрузить эту версию.",
  "agentEnvironment.skills.history.loadedNotice":
    "Загружена версия {version}. Сохраните, чтобы оставить её как новую версию.",
  "agentEnvironment.skills.viewTab": "Просмотр",
  "agentEnvironment.skills.save": "Сохранить навык",
  "agentEnvironment.skills.cancel": "Отменить",
  "agentEnvironment.skills.close": "Закрыть",
  "agentEnvironment.skills.saved": "{name} сохранён",
  "agentEnvironment.skills.deleted": "{name} удалён",
  "agentEnvironment.skills.readFailed":
    "Не удалось открыть навык. Повторите попытку.",
  "agentEnvironment.skills.importFailed": "Не удалось прочитать этот файл.",
  "agentEnvironment.skills.nameRequired": "Введите название.",
  "agentEnvironment.skills.nameInvalid":
    "Используйте строчные буквы, цифры и одиночные дефисы, до 64 символов.",
  "agentEnvironment.skills.descriptionRequired":
    "Введите описание в одну строку.",
  "agentEnvironment.skills.descriptionInvalid":
    "Описание должно быть одной строкой не длиннее 1024 символов.",
  "agentEnvironment.skills.bodyInvalid": "Инструкции ограничены 64 КиБ.",
  "agentEnvironment.skills.invalid":
    "Навык недопустим. Проверьте его название, описание и инструкции.",
  "agentEnvironment.skills.limitExceeded":
    "Достигнут лимит навыков агентов (100 на рабочее пространство, 1 МиБ включённых в сумме).",
  "agentEnvironment.skills.conflict":
    "Этот навык изменился после того, как вы его открыли, или название занято. Закройте и откройте его снова, чтобы увидеть актуальную версию.",
  "agentEnvironment.skills.notFound": "Этого навыка больше нет.",
  "agentEnvironment.skills.unavailable":
    "Навыки агентов недоступны в этом развёртывании.",
  "agentEnvironment.skills.forbidden":
    "Изменять навыки агентов могут только администраторы рабочего пространства.",
  "agentEnvironment.skills.saveFailed":
    "Не удалось сохранить изменение. Повторите попытку.",
  "agentEnvironment.agentsTitle": "Доступные агенты",
  "agentEnvironment.agentsDescription":
    "Выберите агентов, с которыми участники могут запускать сессии. Выполняющиеся сессии продолжат работу, если вы отключите агента.",
  "agentEnvironment.agentsDataUseNote":
    "Его поставщик модели может обучаться на данных, которые отправляют сессии.",
  "agentEnvironment.agentsDataUseTitle": "Включить {agent}?",
  "agentEnvironment.agentsDataUseBody":
    "Поставщик модели этого агента может использовать запросы, код, файлы и контекст, которые отправляют его сессии, а также полученные ответы для обучения своих моделей. Включение фиксирует, что вы как администратор подтверждаете это для рабочего пространства.",
  "agentEnvironment.agentsDataUseConfirm": "Принять и включить",
  "agentEnvironment.agentsSaved": "Доступные агенты обновлены",
  "agentEnvironment.agentsSaveFailed":
    "Не удалось обновить доступных агентов. Повторите попытку.",
  "agentEnvironment.githubCliLabel": "GitHub CLI (gh)",
  "agentEnvironment.githubCliHelp":
    "Если выключить, gh станет недоступен во всех сессиях агентов этого рабочего пространства, включая выполняющиеся; git push в ветку сессии и инструменты bex для pull request продолжат работать.",
  "agentEnvironment.githubCliTurnedOn": "GitHub CLI включён для сессий агентов",
  "agentEnvironment.githubCliTurnedOff":
    "GitHub CLI выключен для сессий агентов",
  "agentEnvironment.githubCliSaveFailed":
    "Не удалось изменить настройку GitHub CLI. Повторите попытку.",
  "agentEnvironment.githubCliMandatoryLabel": "Сделать выключение обязательным",
  "agentEnvironment.githubCliMandatoryHelp":
    "Действует, пока GitHub CLI выключен: тогда ни одна автоматизация и ни одна сессия не смогут снова включить gh.",
  "agentEnvironment.githubCliMandatoryTurnedOn":
    "Выключение GitHub CLI теперь обязательно",
  "agentEnvironment.githubCliMandatoryTurnedOff":
    "Выключение GitHub CLI больше не обязательно",
  "agentEnvironment.githubCliMandatorySaveFailed":
    "Не удалось изменить обязательность выключения GitHub CLI. Повторите попытку.",
  "agentEnvironment.githubCliAutomationsLabel": "GitHub CLI для автоматизаций",
  "agentEnvironment.githubCliAutomationsHelp":
    "gh в сессиях, которые запускают автоматизации, если автоматизация не задаёт свой. «Наследовать» следует переключателю выше.",
  "agentEnvironment.githubCliAutomationsInherited":
    "Автоматизации теперь наследуют настройку GitHub CLI",
  "agentEnvironment.githubCliAutomationsTurnedOn":
    "GitHub CLI включён для автоматизаций",
  "agentEnvironment.githubCliAutomationsTurnedOff":
    "GitHub CLI выключен для автоматизаций",
  "agentEnvironment.githubCliAutomationsSaveFailed":
    "Не удалось изменить GitHub CLI для автоматизаций. Повторите попытку.",
  "agentEnvironment.githubCliAutomationsLocked":
    "Выключение GitHub CLI обязательно, поэтому автоматизации не могут включить gh.",
  "agentEnvironment.modelsTitle": "Модели, доступные участникам",
  "agentEnvironment.modelsDescription":
    "Выберите, какие модели платформы участники могут выбирать для сессий, сообщений и автоматизаций: все модели или только некоторые, по модели или по провайдеру. Сессия или автоматизация, которая уже использует отключённую вами модель, со следующего хода перейдёт на модель по умолчанию.",
  "agentEnvironment.modelsDefaultLocked":
    "Модель платформы по умолчанию всегда остаётся включённой: на неё переключаются сессии.",
  "agentEnvironment.modelsNew": "Новая в каталоге",
  "agentEnvironment.modelsTurnedOn": "Модель {model} включена для участников",
  "agentEnvironment.modelsTurnedOff": "Модель {model} отключена для участников",
  "agentEnvironment.modelsInvalid":
    "Не удалось обновить модели: модель платформы по умолчанию должна оставаться включённой, а в списке могут быть только модели из каталога платформы. Перезагрузите страницу, чтобы увидеть текущий каталог.",
  "agentEnvironment.modelsSaveFailed":
    "Не удалось обновить модели, доступные участникам. Повторите попытку.",
  "agentEnvironment.modelsFilterLabel":
    "Как отбирать модели, доступные участникам",
  "agentEnvironment.modelsAll": "Все модели",
  "agentEnvironment.modelsByModel": "По модели",
  "agentEnvironment.modelsByProvider": "По провайдеру",
  "agentEnvironment.modelsAllHelp":
    "Участники могут выбрать любую модель платформы, в том числе модели, которые платформа добавит позже. Чтобы отключить модели, отбирайте по модели или по провайдеру.",
  "agentEnvironment.modelsByModelHelp":
    "Участники могут выбрать только модели, включённые здесь. Модель, которую платформа добавит позже, остаётся отключённой, пока вы её не включите, даже если здесь включены все модели.",
  "agentEnvironment.modelsByProviderHelp":
    "Участники могут выбрать любую модель разрешённых провайдеров, в том числе модели, которые платформа добавит позже. Модели других провайдеров остаются отключёнными.",
  "agentEnvironment.modelsProviderDefault":
    "{model} (по умолчанию, всегда включена)",
  "agentEnvironment.modelsProviderLastLocked":
    "Хотя бы один провайдер остаётся разрешённым. Чтобы оставить только модель по умолчанию, отбирайте по модели.",
  "agentEnvironment.modelsProviderTurnedOn":
    "Модели {provider} включены для участников",
  "agentEnvironment.modelsProviderTurnedOff":
    "Модели {provider} отключены для участников",
  "agentEnvironment.modelsAllowedAll":
    "Теперь участники выбирают из всех моделей, в том числе из тех, что платформа добавит позже",
  "agentEnvironment.modelsFilteredByProvider":
    "Теперь участники выбирают из моделей разрешённых провайдеров",
  "agentEnvironment.modelsFilteredByModel":
    "Теперь участники выбирают из разрешённых моделей",
  "agentEnvironment.modelsProvidersInvalid":
    "Не удалось обновить провайдеров: в списке должен быть хотя бы один провайдер из каталога платформы. Перезагрузите страницу, чтобы увидеть текущий каталог.",
  "agentEnvironment.modelsAllowAllInvalid":
    "Не удалось изменить модели, доступные участникам: это рабочее пространство больше не использует каталог моделей платформы. Перезагрузите страницу, чтобы увидеть текущие настройки.",
  "agentEnvironment.modelOffOption": "{model} (отключена)",
  "agentEnvironment.modelDefaultOffNote":
    "Модель {model} отключена, поэтому сессии и автоматизации без указанной модели используют модель платформы по умолчанию {fallback}, пока администратор не выберет включённую модель или снова не включит {model}.",
  "agentEnvironment.modelDefaultRetiredNote":
    "Модели {model} больше нет в каталоге платформы, поэтому сессии и автоматизации без указанной модели используют модель платформы по умолчанию {fallback}, пока администратор не выберет другую модель.",
  "agentEnvironment.idleTimeoutTitle": "Тайм-аут простоя",
  "agentEnvironment.idleTimeoutDescription":
    "Сколько времени песочница сессии остаётся запущенной после окончания хода или отключения последнего редактора. Сообщение в закрытую сессию запускает новую песочницу, которая продолжает разговор. Песочницы автоматизаций и сессий, запущенных другой сессией, закрываются сразу после окончания хода.",
  "agentEnvironment.idleTimeoutLabel": "Минуты",
  "agentEnvironment.idleTimeoutSave": "Сохранить тайм-аут",
  "agentEnvironment.idleTimeoutHelp":
    "От {min} до {max} минут. Рабочие пространства без своего значения используют {min}.",
  "agentEnvironment.idleTimeoutInvalid":
    "Введите целое число минут от {min} до {max}.",
  "agentEnvironment.idleTimeoutEnterpriseOnly":
    "Изменять тайм-аут простоя могут только рабочие пространства Enterprise.",
  "agentEnvironment.idleTimeoutSaved": "Тайм-аут простоя: {minutes} мин.",
  "agentEnvironment.idleTimeoutSaveFailed":
    "Не удалось сохранить тайм-аут простоя. Попробуйте ещё раз.",
};

export default ruAgentEnvironment;

const ruEnvironments: Record<string, string> = {
  "environments.heading": "Окружения",
  "environments.selectorLabel": "Выбранное окружение",
  "environments.newButton": "Новое окружение",
  "environments.emptyBody":
    "Окружений пока нет. Создайте одно (например, staging или production), чтобы сгруппировать ресурсы этого проекта.",
  "environments.errorBody":
    "Не удалось загрузить окружения. Повторите попытку чуть позже.",
  "environments.refreshErrorBody":
    "Не удалось обновить окружения. Показаны последние загруженные данные.",
  "environments.resourceCount_one": "{count} ресурс",
  "environments.resourceCount_few": "{count} ресурса",
  "environments.resourceCount_many": "{count} ресурсов",
  "environments.resourceCount_other": "{count} ресурса",
  "environments.moreActions": "Другие действия",
  "environments.cardEmpty": "В этом окружении пока нет ресурсов.",
  "environments.createTitle": "Новое окружение",
  "environments.createDescription":
    "Сгруппируйте часть ресурсов этого проекта под одним названием, например staging или production.",
  "environments.fieldName": "Название",
  "environments.fieldNamePlaceholder": "staging",
  "environments.cancel": "Отмена",
  "environments.createSubmit": "Создать окружение",
  "environments.createSuccess": "Окружение «{name}» создано.",
  "environments.createRefreshFailed":
    "Окружение «{name}» создано, но список не удалось обновить. Повторите попытку или перезагрузите страницу, чтобы увидеть его.",
  "environments.createError": "Не удалось создать окружение «{name}».",
  "environments.deleteSuccess": "Окружение {name} успешно удалено.",
  "environments.deleteRefreshFailed":
    "Окружение «{name}» удалено, но список не удалось обновить. Повторите попытку или перезагрузите страницу, чтобы обновить его.",
  "environments.moveServicesTitle": "Перенос сервисов",
  "environments.moveServicesDescription":
    "Перенести следующие сервисы в моё окружение {environment}.",
  "environments.moveServicesLabel": "Сервисы",
  "environments.moveServicesSearch": "Найдите сервисы для переноса…",
  "environments.moveServicesUngroupedHeading": "Сервисы вне проектов",
  "environments.moveServicesFrom": "Из {project} / {environment}",
  "environments.moveServicesUngrouped": "Вне проектов",
  "environments.moveServicesNone": "Нет доступных сервисов",
  "environments.moveServicesNoMatch": "Нет сервисов по запросу «{query}»",
  "environments.moveServicesRemove": "Удалить {name}",
  "environments.moveServicesUnavailable":
    "Некоторые ресурсы не удалось загрузить, поэтому сейчас их нельзя перенести.",
  "environments.moveServicesSubmit": "Перенести сервис",
  "environments.moveServicesSubmitCount_one": "Перенести {count} сервис",
  "environments.moveServicesSubmitCount_other": "Перенести {count} сервиса",
  "environments.moveServicesSubmitCount_many": "Перенести {count} сервисов",
  "environments.moveServicesSubmitCount_few": "Перенести {count} сервиса",
  "environments.moveErrorTitle": "Произошла ошибка.",
  "environments.moveError": "Ошибка: {message}",
  "environments.moveRefused": "{name}: {reason}",
  "environments.moveFailed_one":
    "Перенос не удался. Попробуйте ещё раз чуть позже. Извините!",
  "environments.moveFailed_other":
    "Перенос не удался. Попробуйте ещё раз чуть позже. Извините!",
  "environments.moveFailed_many":
    "Перенос не удался. Попробуйте ещё раз чуть позже. Извините!",
  "environments.moveFailed_few":
    "Перенос не удался. Попробуйте ещё раз чуть позже. Извините!",
  "environments.moveNeedsAdmin":
    "Вывести его из {environment} может только администратор.",
  "environments.moveRefreshFailed":
    "Не удалось обновить, где сейчас находятся сервисы. Повторите попытку или перезагрузите страницу, прежде чем переносить их снова.",
  "environments.movedServiceInto":
    "{name} теперь в окружении {environment} проекта {project}.",
  "environments.movedServicesInto_one":
    "{count} сервис теперь в окружении {environment} проекта {project}.",
  "environments.movedServicesInto_other":
    "{count} сервиса теперь в окружении {environment} проекта {project}.",
  "environments.movedServicesInto_many":
    "{count} сервисов теперь в окружении {environment} проекта {project}.",
  "environments.movedServicesInto_few":
    "{count} сервиса теперь в окружении {environment} проекта {project}.",
  "environments.movedServiceOut": "{name} больше не в проекте {project}.",
  "environments.movedServicesOut_one":
    "{count} сервис больше не в проекте {project}.",
  "environments.movedServicesOut_other":
    "{count} сервиса больше не в проекте {project}.",
  "environments.movedServicesOut_many":
    "{count} сервисов больше не в проекте {project}.",
  "environments.movedServicesOut_few":
    "{count} сервиса больше не в проекте {project}.",
  "environments.settingsAction": "Все настройки",
  "environments.protectedBadge": "Защищено",
  "environments.ipAllowListLabel": "Ограничения входящих IP",
  "environments.ipAllowListHint":
    "Только перечисленные диапазоны CIDR могут обращаться к публичным сервисам, Static Site и хранилищам данных этого окружения. Источник также должен соответствовать собственным правилам IP каждого ресурса.",
  "environments.ipAllowListOpen":
    "Правил нет — публичные ресурсы этого окружения будут БЛОКИРОВАТЬ весь трафик. Добавьте 0.0.0.0/0 и ::/0, чтобы разрешить всё.",
  "environments.ipAllowListRemove": "Удалить {cidr}",
  "environments.ipAllowListRuleCIDR": "Блок CIDR для правила {number}",
  "environments.ipAllowListRuleDescription": "Описание для правила {number}",
  "environments.ipAllowListNewCIDR": "Новый блок CIDR",
  "environments.ipAllowListNewDescription": "Описание нового правила",
  "environments.ipAllowListDescriptionPlaceholder": "Описание (необязательно)",
  "environments.ipAllowListScalePlanOnly":
    "Правила входящих IP для окружений требуют тарифа Scale или выше. Уже заданные правила продолжают действовать и могут быть сброшены.",
  "environments.ipAllowListResetAllowAll": "Сбросить и разрешить всё",
  "environments.ipAllowListInvalid":
    "Введите уникальные корректные блоки CIDR IPv4 или IPv6.",
  "environments.ipAllowListAdd": "Добавить источник",
  "environments.resourceCountLoading": "Подсчёт…",
  "environments.resourceCountUnknown": "Количество недоступно",
  "environments.resourcesUnavailable":
    "Некоторые ресурсы не удалось загрузить, поэтому это окружение может быть неполным или устаревшим.",
  "environments.resourcesLoading": "Загрузка ресурсов…",
  "environments.assignmentTitle": "Проект",
  "environments.assignmentProject": "Проект",
  "environments.assignmentProjectNone": "Без проекта",
  "environments.assignmentEnvironment": "Окружение",
  "environments.assignmentEnvironmentNone": "Без окружения",
  "environments.assignmentSelectedLoading": "Загрузка…",
  "environments.assignmentSelectedUnavailable": "Выбрано (название недоступно)",
  "environments.assignmentReadError":
    "Не удалось загрузить проекты или окружения. Повторите попытку; сделанный вами выбор сохранён.",
  "environments.assignmentHint":
    "При создании ресурса выбор проекта отфильтровывает его окружения. Выберите окружение, чтобы добавить ресурс в этот проект. Если оставить «Без окружения», ресурс будет создан вне проектов. Если в проекте ещё нет окружений, сначала создайте одно на странице проекта.",
  "environments.protectedPlacementAdminOnly":
    "Только администратор может создавать ресурсы в защищённом окружении и перемещать их в него или из него.",
  "environments.moveLinkedEnvGroups":
    "Нельзя переместить сервис со связанными группами окружения. Вместо этого создайте новый сервис.",
  "environments.envGroupMoveLinkedServices":
    "Нельзя переместить группу окружения, так как в этом окружении есть связанные с ней сервисы. Вместо этого клонируйте группу окружения в нужное окружение.",
  "environments.protectedOptionAdminOnly":
    "{environment} (только для администраторов)",
  "environments.assignmentDescription":
    "После создания он попадёт в выбранные проект и окружение.",
  "environments.assignmentNoEnvironments":
    "В этом проекте пока нет окружений. Сначала создайте окружение на странице проекта.",
  "environments.assignmentPickEnvironment":
    "Выберите окружение, чтобы добавить ресурс в этот проект. С вариантом «Без окружения» он будет создан вне проектов.",
  "environments.assignmentEnvironmentPickProject": "Сначала выберите проект",
  "environments.protectedDescription": "Защищённое окружение",
  "environments.emptyTitle": "Окружение {name} пусто",
  "environments.emptyBodyCreate":
    "Начните работу с окружением: создайте новый сервис.",
  "environments.emptyBodyCreateOrMove":
    "Начните работу с окружением: создайте новый сервис или перенесите существующий.",
  "environments.createNewService": "Создать новый сервис",
  "environments.moveExistingServices": "Перенести существующие сервисы",
  "environments.noEnvGroups": "В этом окружении нет групп окружения.",
  "environments.settingsPageTitle": "Настройки окружения",
  "environments.settingsNavigation": "Разделы настроек окружения",
  "environments.settingsEdit": "Изменить",
  "environments.settingsCardSave": "Сохранить",
  "environments.settingsUpdateError":
    "При обновлении окружения произошла ошибка. Попробуйте ещё раз.",
  "environments.nameCardTitle": "Название",
  "environments.nameCardDescription": "Уникальное название вашего окружения",
  "environments.nameFieldLabel": "Название окружения",
  "environments.nameRequired": "Название окружения обязательно",
  "environments.nameInUse":
    "Это название уже используется другим окружением в этом проекте",
  "environments.permissionsCardTitle": "Разрешения",
  "environments.permissionsDefaultBody":
    "По умолчанию все участники команды могут удалять и приостанавливать ресурсы, перемещать сервисы и управлять сетью баз данных.",
  "environments.permissionsProtectedBody":
    "Если пометить окружение как {protectedEnvironment}, удалять и приостанавливать ресурсы, перемещать сервисы и управлять сетью баз данных смогут только администраторы.",
  "environments.permissionsProtectedLink": "защищённое окружение",
  "environments.permissionsLegend": "Разрешения окружения",
  "environments.permissionsDefault": "По умолчанию",
  "environments.permissionsDefaultHint": "Для staging и разработки",
  "environments.permissionsProtected": "Защищённое",
  "environments.permissionsProtectedHint": "Лучше всего для продакшена",
  "environments.removeRestrictionsTitle": "Снять ограничения",
  "environments.removeProtectionBody":
    "Если снять ограничения для окружения {name}, все участники команды смогут выполнять деструктивные действия. Вы уверены, что хотите это сделать?",
  "environments.removeRestrictionsConfirm": "Да, снять ограничения",
  "environments.connectionsNavLabel": "Подключения",
  "environments.connectionsCardTitle": "Подключения между окружениями",
  "environments.connectionsBody":
    "Запретите трафику частной сети пересекать границу окружения, сохранив трафик между сервисами этого окружения.",
  "environments.connectionsBodyOutside":
    "Сервисы в этом окружении не смогут взаимодействовать с сервисами bex за его пределами.",
  "environments.connectionsLegend": "Подключения между окружениями",
  "environments.connectionsAllowed": "Разрешены",
  "environments.connectionsAllowedHint": "По умолчанию для новых окружений",
  "environments.connectionsBlocked": "Заблокированы",
  "environments.connectionsBlockedHint":
    "Рекомендуется для продакшен-окружений",
  "environments.connectionsPaywall":
    "Перейдите на тариф {plan}, чтобы блокировать подключения между окружениями.",
  "environments.permissionsPaywall":
    "Защищённые окружения и командная работа доступны на тарифе {plan}.",
  "environments.upgrade": "Повысить тариф",
  "environments.isolateTitle": "Ограничить подключения",
  "environments.isolateDescription":
    "Подтвердите, что хотите изолировать подключения для {environment}",
  "environments.isolateRestrictBody":
    "Трафик частной сети между этим окружением и вашими сервисами bex за его пределами будет заблокирован. Это может нарушить работу сервисов, которые зависят от трафика между окружениями.",
  "environments.isolateRestrictRestart":
    "Уже открытые сетевые подключения не затрагиваются. Перезапустите сервисы в этом окружении, чтобы гарантированно закрыть все существующие подключения.",
  "environments.isolateRemoveBody":
    "Трафик частной сети между этим окружением и вашими сервисами bex за его пределами больше не будет блокироваться.",
  "environments.isolateQuestion": "Вы уверены, что хотите это сделать?",
  "environments.isolationBlockedToast":
    "Подключения между окружениями для {name} заблокированы.",
  "environments.isolationAllowedToast":
    "Подключения между окружениями для {name} разрешены.",
  "environments.menuBlockConnections":
    "Блокировать подключения между окружениями",
  "environments.menuBlockConnectionsHint":
    "Запретить трафику частной сети пересекать границу окружения.",
  "environments.menuUpgradeToUnlock":
    "{upgrade}, чтобы разблокировать эту функцию",
  "environments.envGroupsCardTitle": "Группы окружения",
  "environments.envGroupsNew": "Новая группа окружения",
  "environments.envGroupsSearch": "Поиск групп окружения",
  "environments.envGroupsNone": "Группы окружения не найдены",
  "environments.networkingCardTitle": "Сеть",
  "environments.ipAllowListMoveUp": "Переместить {cidr} вверх",
  "environments.ipAllowListMoveDown": "Переместить {cidr} вниз",
  "environments.ipAllowListAllowsAll": "Открыто для всех исходных IP",
  "environments.ipAllowListSaved": "Правила входящих IP для {name} сохранены.",
  "environments.deleteCardTitle": "Удалить окружение",
  "environments.deleteCardDescription":
    "Это окружение вместе с его сервисами будет удалено навсегда. Это действие нельзя отменить.",
  "environments.deleteLastEnvironment":
    "Это окружение нельзя удалить: в проекте должно быть хотя бы одно окружение. Вместо этого можно удалить {project}.",
  "environments.deleteLastEnvironmentProject": "проект",
  "environments.deleteButton": "Удалить окружение",
  "environments.deleteDialogBody":
    "Это окружение будет удалено навсегда вместе со всеми его сервисами. Чтобы сохранить какие-либо сервисы, сначала перенесите их из окружения.",
  "environments.deleteDialogEnvGroupsKept":
    "Его группы окружения сохранятся, но станут неназначенными: они больше не относятся к этому окружению или проекту и останутся в разделе «Группы окружения».",
  "environments.deleteFailed":
    "Не удалось удалить окружение. Попробуйте ещё раз чуть позже. Извините!",
  "environments.deleteLastEnvironmentRefused":
    "Нельзя удалить последнее окружение проекта. Удалить весь проект по-прежнему можно.",
  "environments.deleteDefaultSandboxGroupRefused":
    "Это окружение содержит группу песочниц по умолчанию. Сначала сделайте группой по умолчанию другую группу.",
  "environments.deleteCardDenied": "Удаление окружения",
  "environments.protectedDeleteAdminOnly":
    "Только администратор может удалить защищённое окружение или окружение с изоляцией сети или правилами входящих IP.",
  "environments.newMenuTrigger": "Создать",
  "environments.newMenuCreateNew": "Создать",
  "environments.newMenuEnvGroup": "Группа окружения",
  "environments.serviceLimitTitle": "Больше сервисов с тарифом Pro",
  "environments.serviceLimitBody":
    "Повысьте тариф, чтобы создавать неограниченное число сервисов и получить все возможности тарифа Pro.",
  "environments.noEnvGroupsBody":
    "Группы окружения — это наборы переменных окружения и секретных файлов, которые можно использовать в нескольких сервисах внутри {name}.",
  "environments.chooserTitle": "Создать {type}",
  "environments.chooserTypeService": "сервис",
  "environments.chooserDescription":
    "Выберите тип сервиса, который хотите создать",
  "environments.chooserPageTitle": "Добавить новый сервис",
  "environments.chooserCard.static_site.title": "Static Sites",
  "environments.chooserCard.static_site.description":
    "Статический контент, раздаваемый через глобальную CDN. Подходит для фронтенда, блогов и контентных сайтов.",
  "environments.chooserCard.web_service.title": "Web Services",
  "environments.chooserCard.web_service.description":
    "Динамическое веб-приложение. Подходит для full-stack-приложений, API-серверов и мобильных бэкендов.",
  "environments.chooserCard.private_service.title": "Private Services",
  "environments.chooserCard.private_service.description":
    "Веб-приложение в частной сети, доступное только из других ваших сервисов bex.",
  "environments.chooserCard.background_worker.title": "Background Workers",
  "environments.chooserCard.background_worker.description":
    "Долгоживущие сервисы, обрабатывающие асинхронные задачи, обычно из очереди заданий.",
  "environments.chooserCard.background_worker.link": "Новый Worker",
  "environments.chooserCard.background_worker.type": "Worker",
  "environments.chooserCard.cron_job.title": "Cron Jobs",
  "environments.chooserCard.cron_job.description":
    "Кратковременные задачи, запускаемые по периодическому расписанию.",
  "environments.chooserCard.postgres.title": "Postgres",
  "environments.chooserCard.postgres.description":
    "Реляционное хранилище данных. Поддерживает восстановление на момент времени, реплики для чтения и высокую доступность.",
  "environments.chooserCard.keyvalue.title": "Key Value",
  "environments.chooserCard.keyvalue.description":
    "Управляемое хранилище, совместимое с Redis®. Подходит в качестве общего кэша, брокера сообщений или очереди заданий.",
  "environments.chooserCard.keyvalue.link": "Новый инстанс Key Value",
  "environments.chooserCard.keyvalue.type": "инстанс Key Value",
  "environments.chooserCard.sandbox-group.title": "Группа песочниц",
  "environments.chooserCard.sandbox-group.description":
    "Изолированные временные вычислительные среды для запуска недоверенного кода.",
  "environments.movedServiceUngrouped": "{name} перемещён в несгруппированные.",
  "environments.movedServicesUngrouped_one":
    "{count} сервис перемещён в несгруппированные.",
  "environments.movedServicesUngrouped_few":
    "{count} сервиса перемещены в несгруппированные.",
  "environments.movedServicesUngrouped_many":
    "{count} сервисов перемещены в несгруппированные.",
  "environments.movedServicesUngrouped_other":
    "{count} сервиса перемещены в несгруппированные.",
  "environments.movedServiceIntoNewProject":
    "{name} перемещён в новый проект {project}.",
  "environments.movedServicesIntoNewProject_one":
    "{count} сервис перемещён в новый проект {project}.",
  "environments.movedServicesIntoNewProject_few":
    "{count} сервиса перемещены в новый проект {project}.",
  "environments.movedServicesIntoNewProject_many":
    "{count} сервисов перемещены в новый проект {project}.",
  "environments.movedServicesIntoNewProject_other":
    "{count} сервиса перемещены в новый проект {project}.",
  "environments.movedServiceIntoNewEnvironment":
    "{name} перемещён в новое окружение {environment}.",
  "environments.movedServicesIntoNewEnvironment_one":
    "{count} сервис перемещён в новое окружение {environment}.",
  "environments.movedServicesIntoNewEnvironment_few":
    "{count} сервиса перемещены в новое окружение {environment}.",
  "environments.movedServicesIntoNewEnvironment_many":
    "{count} сервисов перемещены в новое окружение {environment}.",
  "environments.movedServicesIntoNewEnvironment_other":
    "{count} сервиса перемещены в новое окружение {environment}.",
};

export default ruEnvironments;

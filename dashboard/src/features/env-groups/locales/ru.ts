const ruEnvGroups: Record<string, string> = {
  "envGroups.resourceType": "Группа окружения",
  "envGroups.pageTitle": "Группы окружения",
  "envGroups.pageDescription":
    "Делитесь переменными окружения и секретными файлами между сервисами.",
  "envGroups.newButton": "Новая группа окружения",
  "envGroups.createVarsTitle": "Переменные окружения",
  "envGroups.createVarsDescription":
    "Задайте значения вручную или сгенерируйте надёжные секреты при создании.",
  "envGroups.varKeyLabel": "Ключ",
  "envGroups.varKeyPlaceholder": "API_TOKEN",
  "envGroups.varValueLabel": "Значение",
  "envGroups.varValuePlaceholder": "Секретное значение",
  "envGroups.generateValue": "Сгенерировать",
  "envGroups.addInitialVar": "Добавить переменную окружения",
  "envGroups.importEnv": "Импорт из .env",
  "envGroups.createFilesTitle": "Секретные файлы",
  "envGroups.createFilesDescription":
    "Файлы шифруются и монтируются в /etc/secrets.",
  "envGroups.fileNameLabel": "Имя файла",
  "envGroups.fileNamePlaceholder": "credentials.json",
  "envGroups.fileContentLabel": "Содержимое",
  "envGroups.fileContentPlaceholder": "Содержимое файла",
  "envGroups.addInitialFile": "Добавить секретный файл",
  "envGroups.servicesLoading": "Загрузка сервисов рабочего пространства…",
  "envGroups.invalidInitialContents":
    "Исправьте отмеченные выше переменные и файлы, прежде чем создавать группу.",
  "envGroups.nameLabel": "Название группы",
  "envGroups.namePlaceholder": "shared-production",
  "envGroups.invalidName": "Введите название группы.",
  "envGroups.cancel": "Отмена",
  "envGroups.createSubmit": "Создать группу окружения",
  "envGroups.emptyTitle": "У вас нет групп окружения.",
  "envGroups.emptyBody":
    "Создайте группу, чтобы управлять общей конфигурацией, прежде чем связывать её с сервисом.",
  "envGroups.serviceCount_one": "{count} связанный сервис",
  "envGroups.serviceCount_few": "{count} связанных сервиса",
  "envGroups.serviceCount_many": "{count} связанных сервисов",
  "envGroups.serviceCount_other": "{count} связанных сервиса",
  "envGroups.metadataTitle": "Метаданные группы",
  "envGroups.ownerLabel": "Владелец",
  "envGroups.environmentLabel": "Окружение",
  "envGroups.workspaceLabel": "Рабочее пространство",
  "envGroups.workspaceScope": "Рабочее пространство (без окружения)",
  "envGroups.environmentLookupLoading": "Загрузка окружения…",
  "envGroups.environmentLookupFailed": "Не удалось загрузить окружение",
  "envGroups.unknownEnvironment": "Неизвестное окружение ({id})",
  "envGroups.createdAtLabel": "Создана",
  "envGroups.updatedAtLabel": "Обновлена",
  "envGroups.availabilityLabel": "Статус",
  "envGroups.availabilityBusy": "Идёт сохранение — повторите чуть позже",
  "envGroups.availabilityRepairRequired":
    "Требуется восстановление — если проблема сохранится, {support}",
  "envGroups.unavailableTitle": "Группы окружения недоступны",
  "envGroups.unavailableBody":
    "Хранилище секретов не настроено для этой установки.",
  "envGroups.forbiddenTitle": "Нет доступа",
  "envGroups.forbiddenBody":
    "У вас нет прав на просмотр или управление группами окружения.",
  "envGroups.genericTitle": "Не удалось загрузить группы окружения",
  "envGroups.genericBody": "Что-то пошло не так. Попробуйте ещё раз.",
  "envGroups.errorTitle": "Не удалось загрузить содержимое группы",
  "envGroups.errorBody": "Что-то пошло не так. Попробуйте ещё раз.",
  "envGroups.backToList": "Назад к группам окружения",
  "envGroups.renameButton": "Переименовать",
  "envGroups.manageButton": "Управление",
  "envGroups.moveButton": "Переместить группу",
  "envGroups.moveTitle": "Переместить группу окружения",
  "envGroups.moveDescription":
    "Выберите подходящее окружение или верните эту группу на уровень рабочего пространства.",
  "envGroups.moveSubmit": "Переместить группу",
  "envGroups.moveSuccess": "Группа окружения перемещена",
  "envGroups.moveSuccessEnvironment":
    "Группа {name} перемещена в окружение {environment} проекта {project}.",
  "envGroups.moveSuccessWorkspace": "Группа {name} перемещена в {workspace}.",
  "envGroups.moveError": "Не удалось переместить группу",
  "envGroups.cloneButton": "Клонировать группу",
  "envGroups.cloneEnvGroupButton": "Клонировать группу окружения",
  "envGroups.cloneTitle": "Клонировать группу окружения",
  "envGroups.cloneDescription":
    "Скопируйте переменные и файлы в новую группу. Связи с сервисами не копируются.",
  "envGroups.cloneSubmit": "Клонировать группу",
  "envGroups.cloneSuccess": "Клонировано: {name}",
  "envGroups.cloneSuccessEnvironment":
    "Группа {name} клонирована в окружение {environment} проекта {project} как {cloneName}.",
  "envGroups.cloneSuccessWorkspace":
    "Группа {name} клонирована в {workspace} как {cloneName}.",
  "envGroups.cloneError": "Не удалось клонировать группу",
  "envGroups.environmentPlaceholder": "Выберите окружение",
  "envGroups.renameTitle": "Переименовать группу окружения",
  "envGroups.renameDescription":
    "При переименовании переменные, файлы и связи с сервисами сохраняются.",
  "envGroups.renameSubmit": "Сохранить название",
  "envGroups.deleteButton": "Удалить группу",
  "envGroups.deleteTitle": "Удалить группу окружения",
  "envGroups.deleteDescription":
    "Это действие нельзя отменить. Вы уверены, что хотите удалить эту группу окружения?",
  "envGroups.deleteDescriptionLinked":
    "Это действие нельзя отменить. После удаления группы все привязанные сервисы потеряют к ней доступ. Для привязанных сервисов с включенным автодеплоем также будет запущено развертывание. Вы уверены, что хотите удалить эту группу окружения?",
  "envGroups.deletePrompt": "Введите {phrase} ниже для подтверждения.",
  "envGroups.deleteConfirm": "Удалить группу окружения",
  "envGroups.varsTitle": "Переменные окружения",
  "envGroups.varsDescription":
    "Значения шифруются и применяются ко всем связанным сервисам.",
  "envGroups.varsEmptyTitle": "Переменных окружения нет",
  "envGroups.varsEmptyBody":
    "Добавьте переменную сейчас; группу не нужно сначала связывать с сервисом.",
  "envGroups.varDeleteConfirmBody":
    "Связанные сервисы будут повторно развёрнуты без этой переменной, кроме сервиса из репозитория с отключённым автодеплоем: он продолжит работать на текущем релизе и применит изменение при следующем деплое.",
  "envGroups.filesTitle": "Секретные файлы",
  "envGroups.filesDescription":
    "Зашифрованные файлы монтируются в каждый связанный сервис в /etc/secrets.",
  "envGroups.varsHiddenTitle": "Переменные окружения скрыты",
  "envGroups.filesHiddenTitle": "Секретные файлы скрыты",
  "envGroups.contentsHidden": "Переменные и секретные файлы скрыты.",
  "envGroups.countHidden": "Скрыто",
  "envGroups.filesEmptyTitle": "Секретных файлов нет",
  "envGroups.filesEmptyBody":
    "Добавьте файл сейчас; группу не нужно сначала связывать с сервисом.",
  "envGroups.fileDeleteConfirmBody":
    "Связанные сервисы будут повторно развёрнуты без этого файла, кроме сервиса из репозитория с отключённым автодеплоем: он продолжит работать на текущем релизе и применит изменение при следующем деплое.",
  "envGroups.servicesTitle": "Связанные сервисы",
  "envGroups.servicesDescription":
    "Привязка или отвязка меняет конфигурацию сервиса: сервис из репозитория с отключённым автодеплоем применит изменение при следующем деплое; остальные сервисы развернутся сейчас.",
  "envGroups.selectService": "Выберите сервис",
  "envGroups.linkButton": "Связать сервис",
  "envGroups.unlinkButton": "Отвязать",
  "envGroups.unlinkServiceAria": "Отвязать {name}",
  "envGroups.noLinkedServices":
    "Эта группа пока не связана ни с одним сервисом. Её по-прежнему можно полностью редактировать.",
  "envGroups.servicesLoadError":
    "Не удалось загрузить сервисы рабочего пространства. Существующие связи по-прежнему доступны ниже.",
  "envGroups.incompatibleLink": "Связана вне окружения этой группы",
  "envGroups.searchPlaceholder": "Поиск групп окружения",
  "envGroups.searchLabel": "Поиск групп окружения по названию или ID",
  "envGroups.resetSearch": "Сбросить поиск",
  "envGroups.noMatchesTitle": "Подходящих групп окружения нет",
  "envGroups.noMatchesBody":
    "Попробуйте другое название или ID или сбросьте поиск.",
  "envGroups.colName": "Название группы",
  "envGroups.colEnvironment": "Окружение",
  "envGroups.colEnvVars": "Переменные",
  "envGroups.colSecretFiles": "Секретные файлы",
  "envGroups.colUpdated": "Обновлена",
  "envGroups.rolloutNote":
    "Связанные сервисы повторно развёртываются для применения изменения, кроме сервиса из репозитория с отключённым автодеплоем: он применит его при следующем деплое.",
  "envGroups.linkChangeNote":
    "Конфигурация сервиса изменена. Сервис из репозитория с отключённым автодеплоем применит её при следующем деплое; любой другой сервис развернётся сейчас.",
  "envGroups.unlinkChangeNote":
    "Конфигурация сервиса изменена. Сервис из репозитория с отключённым автодеплоем применит её при следующем деплое; любой другой сервис развернётся сейчас.",
  "envGroups.createSuccess": "Создано: {name}",
  "envGroups.createError": "Не удалось создать {name}",
  "envGroups.renameSuccess": "Переименовано в {name}",
  "envGroups.renameError": "Не удалось переименовать группу",
  "envGroups.deleteSuccess": "Удалена группа {name}.",
  "envGroups.deleteError": "Не удалось удалить группу",
  "envGroups.linkSuccess": "Сервис связан",
  "envGroups.linkError": "Не удалось связать сервис",
  "envGroups.unlinkSuccess": "Сервис отвязан",
  "envGroups.unlinkError": "Не удалось отвязать сервис",
  "envGroups.linkedToService": "{name} привязана к этому сервису.",
  "envGroups.linkedToWebService": "{name} привязана к этому Web Service.",
  "envGroups.linkedToPrivateService":
    "{name} привязана к этому Private Service.",
  "envGroups.linkedToBackgroundWorker":
    "{name} привязана к этому Background Worker.",
  "envGroups.linkedToCronJob": "{name} привязана к этому Cron Job.",
  "envGroups.linkedToStaticSite": "{name} привязана к этому Static Site.",
  "envGroups.linkedToBuildSource": "{name} привязана к этому источнику сборки.",
  "envGroups.unlinkedFromService": "{name} отвязана от этого сервиса.",
  "envGroups.unlinkedFromWebService": "{name} отвязана от этого Web Service.",
  "envGroups.unlinkedFromPrivateService":
    "{name} отвязана от этого Private Service.",
  "envGroups.unlinkedFromBackgroundWorker":
    "{name} отвязана от этого Background Worker.",
  "envGroups.unlinkedFromCronJob": "{name} отвязана от этого Cron Job.",
  "envGroups.unlinkedFromStaticSite": "{name} отвязана от этого Static Site.",
  "envGroups.unlinkedFromBuildSource":
    "{name} отвязана от этого источника сборки.",
  "envGroups.triggeringDeploy": "Запускаем развертывание.",
  "envGroups.triggeringBuild": "Запускаем сборку.",
  "envGroups.triggeringLinkedDeploys":
    "Запускаем развертывание для каждого привязанного ресурса.",
  "envGroups.linkRefused":
    "Не удалось привязать {name} к {service}. Обновите страницу и попробуйте ещё раз.",
  "envGroups.unlinkRefused":
    "Не удалось отвязать {name} от {service}. Обновите страницу и попробуйте ещё раз.",
  "envGroups.deployNotTriggered":
    "Не удалось запустить развертывание. {reason}",
  "envGroups.buildNotTriggered": "Не удалось запустить сборку. {reason}",
  "envGroups.linkedDeploysNotTriggered":
    "Не удалось запустить одно или несколько развертываний. {reason}",
  "envGroups.varSaveSuccess": "Сохранено: {key}",
  "envGroups.varsSaveSuccess": "Переменные окружения сохранены",
  "envGroups.varsSaveError": "Не удалось сохранить переменные окружения",
  "envGroups.varSaveError": "Не удалось сохранить {key}",
  "envGroups.varDeleteSuccess": "Удалено: {key}",
  "envGroups.varDeleteError": "Не удалось удалить {key}",
};

export default ruEnvGroups;

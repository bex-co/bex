const ruRegistryCredentials: Record<string, string> = {
  "registryCredentials.title": "Учётные данные реестра",
  "registryCredentials.description":
    "Учётные данные для приватных внешних реестров образов (Docker Hub, GHCR, GitLab Container Registry, ECR и др.), чтобы сервис с готовым образом мог загружать их из реестра.",
  "registryCredentials.colName": "Название",
  "registryCredentials.rowCount_one": "Всего {count} строка",
  "registryCredentials.rowCount_few": "Всего {count} строки",
  "registryCredentials.rowCount_many": "Всего {count} строк",
  "registryCredentials.rowCount_other": "Всего {count} строки",
  "registryCredentials.colCreatedBy": "Создал(а)",
  "registryCredentials.colCreated": "Создано",
  "registryCredentials.colRegistry": "Реестр",
  "registryCredentials.colUpdated": "Обновлено",
  "registryCredentials.actions": "Действия с {name}",
  "registryCredentials.remove": "Удалить",
  "registryCredentials.removeTitle": "Удалить учётные данные",
  "registryCredentials.removeBody":
    "Вы уверены, что хотите удалить {name} из учётных данных реестра?",
  "registryCredentials.removeWarning":
    "Вы больше не сможете использовать их для доступа к приватным образам. Это действие нельзя отменить.",
  "registryCredentials.removeConfirm": "Удалить учётные данные",
  "registryCredentials.removeSuccess": "{name} удалены",
  "registryCredentials.removeError": "Не удалось удалить {name}",
  "registryCredentials.replaceTitle": "Заменить и удалить учётные данные",
  "registryCredentials.replaceBody_one":
    "Эти данные использует {count} сервис. Перед удалением назначьте ему другие данные.",
  "registryCredentials.replaceBody_few":
    "Эти данные используют {count} сервиса. Перед удалением назначьте им другие данные.",
  "registryCredentials.replaceBody_many":
    "Эти данные используют {count} сервисов. Перед удалением назначьте им другие данные.",
  "registryCredentials.replaceBody_other":
    "Эти данные используют {count} сервиса. Перед удалением назначьте им другие данные.",
  "registryCredentials.replaceChoice": "Учётные данные для замены",
  "registryCredentials.replaceSelect": "Выберите учётные данные",
  "registryCredentials.replaceNew": "Добавить учётные данные",
  "registryCredentials.replaceValidate": "Проверить замену",
  "registryCredentials.replaceConfirm": "Заменить и удалить",
  "registryCredentials.replaceInvalidServices":
    "С новыми данными не удаётся загрузить образы для {services}.",
  "registryCredentials.replaceError":
    "Не удалось заменить данные доступа к реестру.",
  "registryCredentials.replaceLoadError":
    "Не удалось проверить, какие сервисы используют эти данные.",
  "registryCredentials.replaceRetry": "Повторить",
  "registryCredentials.replaceChange": "Изменить замену",
  "registryCredentials.replaceSuccess_one":
    "Данные {name} удалены. Обновлён {count} сервис.",
  "registryCredentials.replaceSuccess_few":
    "Данные {name} удалены. Обновлено {count} сервиса.",
  "registryCredentials.replaceSuccess_many":
    "Данные {name} удалены. Обновлено {count} сервисов.",
  "registryCredentials.replaceSuccess_other":
    "Данные {name} удалены. Обновлено {count} сервиса.",
  "registryCredentials.emptyTitle": "Нет учётных данных реестра",
  "registryCredentials.emptyBody":
    "Добавьте учётные данные, чтобы сервис мог загружать образ из приватного реестра.",
  "registryCredentials.forbiddenTitle": "Нет доступа",
  "registryCredentials.forbiddenBody":
    "У вас нет прав управлять учётными данными реестра этого рабочего пространства.",
  "registryCredentials.errorTitle":
    "Не удалось загрузить учётные данные реестра",
  "registryCredentials.errorBody": "Что-то пошло не так. Попробуйте ещё раз.",
  "registryCredentials.create": "Добавить учётные данные",
  "registryCredentials.createTitle": "Добавить учётные данные",
  "registryCredentials.createDescription":
    "Подробнее о хранении внешних {link}.",
  "registryCredentials.fieldUsername": "Имя пользователя",
  "registryCredentials.fieldAuthToken": "Персональный токен доступа",
  "registryCredentials.usernameControl":
    "Не должно содержать управляющих символов",
  "registryCredentials.usernameTooLong": "Не более 253 байт",
  "registryCredentials.authTokenTooLong": "Не более 64 KiB",
  "registryCredentials.fieldName": "Название",
  "registryCredentials.createCancel": "Отменить",
  "registryCredentials.createSubmit": "Добавить учётные данные",
  "registryCredentials.createSuccess": "Учётные данные для {host} добавлены",
  "registryCredentials.createError":
    "Не удалось добавить учётные данные реестра",
  "registryCredentials.edit": "Изменить",
  "registryCredentials.editTitle": "Изменить учётные данные реестра",
  "registryCredentials.editDescription":
    "Переименуйте учётные данные, измените имя пользователя или смените токен. Реестр изменить нельзя.",
  "registryCredentials.editSubmit": "Сохранить изменения",
  "registryCredentials.fieldAuthTokenKeep":
    "Оставьте пустым, чтобы сохранить текущий токен",
  "registryCredentials.fieldAuthTokenKeepHint":
    "Сохранённый токен не показывается. Введите новое значение, только чтобы сменить токен.",
  "registryCredentials.updateSuccess": "Учётные данные реестра обновлены.",
  "registryCredentials.updateError":
    "Не удалось обновить учётные данные реестра.",
  "registryCredentials.createDescriptionLink": "учётных данных реестров",
  "registryCredentials.fieldNamePlaceholder": "Мои учётные данные",
  "registryCredentials.fieldRegistry": "Реестр",
  "registryCredentials.fieldRegistryPlaceholder": "Выберите реестр",
  "registryCredentials.fieldAuthTokenOrPassword":
    "Персональный токен доступа или пароль",
  "registryCredentials.helpGithub":
    "Создайте персональный токен доступа с разрешением {permission} в {link} {path}.",
  "registryCredentials.helpGitlab":
    "Создайте персональный токен доступа с разрешением {permission} в {link}: откройте {path}.",
  "registryCredentials.helpDocker":
    "Введите имя пользователя и пароль Docker Hub или создайте токен доступа с разрешением {permission}, чтобы использовать его вместо пароля: {link} {path}.",
  "registryCredentials.helpGoogle":
    "Создайте сервисный аккаунт с разрешением {permission} в {link}.",
  "registryCredentials.helpEcr":
    "Имя пользователя — это ID аккаунта AWS, которому принадлежит репозиторий ECR. Персональный токен доступа — это вывод команды {command}. Подробнее — в {link}.",
  "registryCredentials.helpEcrLink": "документации AWS",
  "registryCredentials.fieldRegistryImmutable":
    "Реестр нельзя изменить после создания.",
};

export default ruRegistryCredentials;

const ruSSHKeys: Record<string, string> = {
  "sshKeys.title": "Публичные SSH-ключи",
  "sshKeys.description":
    "Публичные ключи, зарегистрированные для вашей учётной записи. Приватные ключи никогда не покидают ваше устройство.",
  "sshKeys.add": "Добавить SSH-ключ",
  "sshKeys.addTitle": "Добавить публичный SSH-ключ",
  "sshKeys.addDescription":
    "Вставьте один публичный ключ OpenSSH. При сохранении комментарии удаляются.",
  "sshKeys.name": "Название",
  "sshKeys.publicKey": "Публичный ключ",
  "sshKeys.invalid":
    "Введите один поддерживаемый публичный ключ OpenSSH (для RSA — не менее 2048 бит).",
  "sshKeys.cancel": "Отмена",
  "sshKeys.save": "Добавить ключ",
  "sshKeys.fingerprint": "Отпечаток",
  "sshKeys.created": "Создан",
  "sshKeys.actions": "Действия",
  "sshKeys.emptyTitle": "Нет SSH-ключей",
  "sshKeys.emptyBody":
    "Добавьте публичный ключ, прежде чем подключаться к работающему сервису.",
  "sshKeys.errorTitle": "Не удалось загрузить SSH-ключи",
  "sshKeys.errorBody":
    "Повторите попытку или обратитесь к администратору рабочего пространства, если доступ запрещён.",
  "sshKeys.createSuccess": "Добавлен ключ {name}",
  "sshKeys.createError":
    "Не удалось добавить этот SSH-ключ. Проверьте формат и используйте RSA от 2048 бит или более стойкий ключ.",
  "sshKeys.duplicateError": "Этот публичный ключ уже зарегистрирован",
  "sshKeys.delete": "Удалить",
  "sshKeys.deleteNamed": "Удалить SSH-ключ {name}",
  "sshKeys.deleteTitle": "Удалить {name}?",
  "sshKeys.deleteBody":
    "Новые SSH-подключения с этим ключом будут немедленно отклоняться.",
  "sshKeys.deleteSuccess": "Удалён ключ {name}",
  "sshKeys.deleteError": "Не удалось удалить этот SSH-ключ",
  "sshKeys.gateTitle": "Добавьте SSH-ключ для подключения",
  "sshKeys.gateBody":
    "Подключение выполняется по SSH с вашим собственным ключом. Добавьте публичный ключ один раз, затем вернитесь и подключитесь.",
  "sshKeys.gateAddKey": "Добавить SSH-ключ",
};

export default ruSSHKeys;
